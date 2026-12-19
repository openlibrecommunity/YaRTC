// Package proxy multiplexes SOCKS5 traffic over an authenticated stream.
package proxy

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/xtaci/smux"
)

func Session(conn io.ReadWriteCloser, client bool) (*smux.Session, error) {
	cfg := smux.DefaultConfig()
	cfg.Version = 2
	cfg.MaxReceiveBuffer = 1024 * 1024
	cfg.MaxStreamBuffer = 64 * 1024
	cfg.KeepAliveInterval = 10 * time.Second
	cfg.KeepAliveTimeout = 30 * time.Second
	if client {
		return smux.Client(conn, cfg)
	}
	return smux.Server(conn, cfg)
}

// Credentials are the SOCKS5 username and password (RFC 1929) the local
// proxy demands. Both are 1..255 bytes.
type Credentials struct {
	User, Pass string
}

// Valid reports whether both fields fit RFC 1929.
func (c Credentials) Valid() bool {
	return len(c.User) > 0 && len(c.User) < 256 && len(c.Pass) > 0 && len(c.Pass) < 256
}

// ServeSOCKS listens only on loopback and accepts clients without
// authentication.
func ServeSOCKS(ctx context.Context, l net.Listener, s *smux.Session) error {
	return ServeSOCKSAuth(ctx, l, s, nil)
}

// ServeSOCKSAuth is ServeSOCKS that, when auth is not nil, admits only clients
// presenting these credentials. On Android this keeps apps that the VPN does
// not route from reaching the tunnel through 127.0.0.1.
func ServeSOCKSAuth(ctx context.Context, l net.Listener, s *smux.Session, auth *Credentials) error {
	if auth != nil && !auth.Valid() {
		return errors.New("invalid SOCKS credentials")
	}
	host, _, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return errors.New("SOCKS listener must be bound to a loopback IP")
	}
	go func() {
		select {
		case <-ctx.Done():
			_ = l.Close()
			_ = s.Close()
		case <-s.CloseChan():
			_ = l.Close()
		}
	}()
	sem := make(chan struct{}, 64)
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil || s.IsClosed() {
				return nil
			}
			return err
		}
		select {
		case sem <- struct{}{}:
		default:
			_ = c.Close()
			continue
		}
		wg.Add(1)
		go func() { defer wg.Done(); defer func() { <-sem }(); defer c.Close(); handleSOCKS(ctx, c, s, auth) }()
	}
}

func handleSOCKS(ctx context.Context, c net.Conn, session *smux.Session, auth *Credentials) {
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	var h [2]byte
	if _, err := io.ReadFull(c, h[:]); err != nil || h[0] != 5 || h[1] == 0 {
		return
	}
	methods := make([]byte, int(h[1]))
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	want := byte(0)
	if auth != nil {
		want = 2
	}
	accepted := false
	for _, m := range methods {
		if m == want {
			accepted = true
		}
	}
	if !accepted {
		_, _ = c.Write([]byte{5, 255})
		return
	}
	if _, err := c.Write([]byte{5, want}); err != nil {
		return
	}
	if auth != nil && !checkPassword(c, *auth) {
		return
	}
	var requestHeader [4]byte
	if _, err := io.ReadFull(c, requestHeader[:]); err != nil {
		return
	}
	if requestHeader[0] == 5 && requestHeader[1] == 3 && requestHeader[2] == 0 {
		handleUDPAssociate(ctx, c, session, requestHeader[3])
		return
	}
	target, rep := readRequestHeader(c, requestHeader)
	if rep != 0 {
		reply(c, rep)
		return
	}
	stream, err := session.OpenStream()
	if err != nil {
		reply(c, 1)
		return
	}
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(15 * time.Second))
	var length [2]byte
	binary.BigEndian.PutUint16(length[:], uint16(len(target)))
	if writeAll(stream, append(length[:], []byte(target)...)) != nil {
		reply(c, 1)
		return
	}
	var status [1]byte
	if _, err = io.ReadFull(stream, status[:]); err != nil {
		reply(c, 1)
		return
	}
	if status[0] != 0 {
		reply(c, status[0])
		return
	}
	if reply(c, 0) != nil {
		return
	}
	_ = c.SetDeadline(time.Time{})
	_ = stream.SetDeadline(time.Time{})
	relay(ctx, c, &framedConn{Conn: stream})
}

// checkPassword runs the RFC 1929 username/password exchange.
func checkPassword(c net.Conn, auth Credentials) bool {
	var ver [2]byte
	if _, err := io.ReadFull(c, ver[:]); err != nil || ver[0] != 1 || ver[1] == 0 {
		return false
	}
	user := make([]byte, int(ver[1]))
	if _, err := io.ReadFull(c, user); err != nil {
		return false
	}
	var n [1]byte
	if _, err := io.ReadFull(c, n[:]); err != nil || n[0] == 0 {
		return false
	}
	pass := make([]byte, int(n[0]))
	if _, err := io.ReadFull(c, pass); err != nil {
		return false
	}
	ok := subtle.ConstantTimeCompare(user, []byte(auth.User))&subtle.ConstantTimeCompare(pass, []byte(auth.Pass)) == 1
	status := byte(1)
	if ok {
		status = 0
	}
	if _, err := c.Write([]byte{1, status}); err != nil {
		return false
	}
	return ok
}

func readRequest(r io.Reader) (string, byte) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return "", 1
	}
	return readRequestHeader(r, h)
}
func readRequestHeader(r io.Reader, h [4]byte) (string, byte) {
	if h[0] != 5 || h[2] != 0 {
		return "", 1
	}
	if h[1] != 1 {
		return "", 7
	}
	var host string
	switch h[3] {
	case 1, 4:
		n := 4
		if h[3] == 4 {
			n = 16
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(r, b); err != nil {
			return "", 1
		}
		host = net.IP(b).String()
	case 3:
		var length [1]byte
		if _, err := io.ReadFull(r, length[:]); err != nil || length[0] == 0 {
			return "", 8
		}
		b := make([]byte, int(length[0]))
		if _, err := io.ReadFull(r, b); err != nil {
			return "", 1
		}
		for _, c := range b {
			if c <= 32 || c >= 127 || c == ':' || c == '/' || c == '\\' {
				return "", 8
			}
		}
		host = string(b)
	default:
		return "", 8
	}
	var port [2]byte
	if _, err := io.ReadFull(r, port[:]); err != nil {
		return "", 1
	}
	n := binary.BigEndian.Uint16(port[:])
	if n == 0 {
		return "", 1
	}
	return net.JoinHostPort(host, strconv.Itoa(int(n))), 0
}

func reply(w io.Writer, status byte) error {
	return writeAll(w, []byte{5, status, 0, 1, 0, 0, 0, 0, 0, 0})
}

func writeAll(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, err := w.Write(b)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}

// ServeExit resolves names on the exit and acknowledges CONNECT after dialing.
func ServeExit(ctx context.Context, s *smux.Session) error {
	return ServeExitWith(ctx, s, ExitConfig{})
}

func ServeExitWith(ctx context.Context, s *smux.Session, outbound ExitConfig) error {
	if err := outbound.Validate(); err != nil {
		return err
	}
	go func() {
		select {
		case <-ctx.Done():
			_ = s.Close()
		case <-s.CloseChan():
		}
	}()
	sem := make(chan struct{}, 64)
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		stream, err := s.AcceptStream()
		if err != nil {
			if ctx.Err() != nil || s.IsClosed() {
				return nil
			}
			return err
		}
		select {
		case sem <- struct{}{}:
		default:
			_ = stream.Close()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			defer stream.Close()
			handleExitWith(ctx, stream, outbound)
		}()
	}
}

func handleExit(ctx context.Context, s *smux.Stream) { handleExitWith(ctx, s, ExitConfig{}) }
func handleExitWith(ctx context.Context, s *smux.Stream, outbound ExitConfig) {
	_ = s.SetDeadline(time.Now().Add(15 * time.Second))
	var size [2]byte
	if _, err := io.ReadFull(s, size[:]); err != nil {
		return
	}
	n := int(binary.BigEndian.Uint16(size[:]))
	if n == 0 {
		if outbound.Mode == "" || outbound.Mode == "direct" {
			handleUDPExit(ctx, s)
		} else {
			handleUDPUpstream(ctx, s, outbound)
		}
		return
	}
	if n < 3 || n > 512 {
		return
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(s, b); err != nil {
		return
	}
	host, port, err := net.SplitHostPort(string(b))
	if err != nil || host == "" {
		return
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return
	}
	dest, err := outbound.dial(ctx, string(b))
	if err != nil {
		_ = writeAll(s, []byte{4})
		return
	}
	defer dest.Close()
	if writeAll(s, []byte{0}) != nil {
		return
	}
	_ = s.SetDeadline(time.Time{})
	relay(ctx, dest, &framedConn{Conn: s})
}

var relayBuffers = sync.Pool{New: func() any { return make([]byte, 8192) }}

func relay(ctx context.Context, a, b net.Conn) {
	completed := make(chan struct{}, 2)
	stop := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = a.Close()
			_ = b.Close()
		case <-stop:
		}
	}()
	copyOne := func(dst, src net.Conn) {
		buffer := relayBuffers.Get().([]byte)
		defer relayBuffers.Put(buffer)
		_, err := io.CopyBuffer(struct{ io.Writer }{dst}, struct{ io.Reader }{src}, buffer)
		if err != nil {
			_ = a.Close()
			_ = b.Close()
			completed <- struct{}{}
			return
		}
		if c, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = c.CloseWrite()
		} else {
			_ = dst.Close()
		}
		completed <- struct{}{}
	}
	go copyOne(a, b)
	go copyOne(b, a)
	<-completed
	<-completed
	close(stop)
}

func Describe() string {
	return fmt.Sprintf("smux v%d: u16be address length, UTF-8 host:port; reply byte 0=connected, 4=failed; then u16be length-prefixed data records (max 16384), length 0=write EOF", 2)
}

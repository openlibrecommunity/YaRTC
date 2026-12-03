// Package callmedia carries an authenticated stream over SRTP.
package callmedia

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/srtp/v3"
	kcp "github.com/xtaci/kcp-go/v5"
	"golang.org/x/crypto/chacha20poly1305"
)

const profile = "AES_CM_128_HMAC_SHA1_80"

var prefix = []byte{'A', 'R', 1}

type Remote struct {
	Address   *net.UDPAddr
	Key       []byte
	CryptoTag int
	RTCPMux   bool
}

func ParseSDP(s string) (Remote, error) {
	var r Remote
	var ip net.IP
	port := 0
	audio := false
	audioCount := 0
	if len(s) > 65536 {
		return r, errors.New("SDP exceeds limit")
	}
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if strings.HasPrefix(line, "m=") {
			audio = f[0] == "m=audio"
			if audio {
				audioCount++
				if len(f) < 4 || f[2] != "RTP/SAVP" {
					return r, errors.New("unsupported media profile")
				}
				port, _ = strconv.Atoi(f[1])
			}
		}
		if f[0] == "c=IN" && len(f) == 3 && (audio || ip == nil) {
			ip = net.ParseIP(f[2])
		}
		if audio && line == "a=rtcp-mux" {
			r.RTCPMux = true
		}
		if audio && strings.HasPrefix(line, "a=crypto:") && len(f) >= 3 && f[1] == profile {
			r.CryptoTag, _ = strconv.Atoi(strings.TrimPrefix(f[0], "a=crypto:"))
			v := strings.Split(strings.TrimPrefix(f[2], "inline:"), "|")[0]
			r.Key, _ = base64.StdEncoding.DecodeString(v)
		}
	}
	if audioCount != 1 || ip == nil || ip.IsUnspecified() || port < 1 || port > 65535 || len(r.Key) != 30 || r.CryptoTag < 1 {
		return r, errors.New("unsupported SRTP SDP")
	}
	r.Address = &net.UDPAddr{IP: ip, Port: port}
	return r, nil
}

type Endpoint struct {
	socket                          *net.UDPConn
	ip                              string
	key                             []byte
	out, in                         *srtp.Context
	seal, open                      cipher.AEAD
	remote                          *net.UDPAddr
	writeMu                         sync.Mutex
	noncePrefix                     [16]byte
	nonceCounter                    uint64
	seq                             uint16
	timestamp, ssrc                 uint32
	lastWrite                       time.Time
	closeOnce                       sync.Once
	done                            chan struct{}
	configured                      bool
	Tx, Rx, Authenticated, Rejected atomic.Uint64
}

func New(localIP string) (*Endpoint, error) {
	if net.ParseIP(localIP) == nil {
		return nil, errors.New("local SDP address must be an IP")
	}
	socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		return nil, err
	}
	e := &Endpoint{socket: socket, ip: localIP, key: make([]byte, 30), done: make(chan struct{})}
	var random [26]byte
	if _, err = rand.Read(e.key); err == nil {
		_, err = rand.Read(random[:])
	}
	if err != nil {
		socket.Close()
		return nil, err
	}
	copy(e.noncePrefix[:], random[:16])
	e.ssrc = binary.BigEndian.Uint32(random[16:20])
	e.timestamp = binary.BigEndian.Uint32(random[20:24])
	e.seq = binary.BigEndian.Uint16(random[24:])
	e.out, err = srtp.CreateContext(e.key[:16], e.key[16:], srtp.ProtectionProfileAes128CmHmacSha1_80)
	if err != nil {
		socket.Close()
		return nil, err
	}
	return e, nil
}
func (e *Endpoint) SDP(tag int, mux bool) string {
	m := ""
	if mux {
		m = "a=rtcp-mux\r\n"
	}
	return fmt.Sprintf("v=0\r\no=- %d 1 IN IP4 %s\r\ns=AliceRTC\r\nc=IN IP4 %s\r\nt=0 0\r\nm=audio %d RTP/SAVP 96\r\na=rtpmap:96 opus/48000/2\r\na=fmtp:96 useinbandfec=1\r\na=sendrecv\r\na=crypto:%d %s inline:%s\r\n%s", time.Now().Unix(), e.ip, e.ip, e.socket.LocalAddr().(*net.UDPAddr).Port, tag, profile, base64.StdEncoding.EncodeToString(e.key), m)
}
func derive(key []byte, session, label string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte("AliceRTC-SRTP-v1\x00" + session + "\x00" + label))
	return h.Sum(nil)
}

// Stream requires a fresh server call ID and a separate pairing key.
func (e *Endpoint) Stream(ctx context.Context, remote Remote, key []byte, sessionID string, caller bool) (net.Conn, error) {
	if e.configured || remote.Address == nil || len(remote.Key) != 30 || len(key) != 32 || len(sessionID) < 16 || len(sessionID) > 128 {
		return nil, errors.New("invalid call transport configuration")
	}
	e.configured = true
	e.remote = remote.Address
	var err error
	e.in, err = srtp.CreateContext(remote.Key[:16], remote.Key[16:], srtp.ProtectionProfileAes128CmHmacSha1_80, srtp.SRTPReplayProtection(1024))
	if err != nil {
		return nil, err
	}
	outgoing, incoming := "caller-to-callee", "callee-to-caller"
	if !caller {
		outgoing, incoming = incoming, outgoing
	}
	e.seal, err = chacha20poly1305.NewX(derive(key, sessionID, outgoing))
	if err != nil {
		return nil, err
	}
	e.open, err = chacha20poly1305.NewX(derive(key, sessionID, incoming))
	if err != nil {
		return nil, err
	}
	conv := binary.LittleEndian.Uint32(derive(key, sessionID, "conversation")[:4])
	if conv == 0 {
		conv = 1
	}
	conn, err := kcp.NewConn4(conv, e.remote, nil, 0, 0, true, e)
	if err != nil {
		return nil, err
	}
	conn.SetStreamMode(true)
	conn.SetNoDelay(1, 20, 2, 1)
	conn.SetWindowSize(64, 64)
	conn.SetACKNoDelay(true)
	conn.SetMtu(900)
	go func() {
		select {
		case <-ctx.Done():
			e.Close()
		case <-e.done:
		}
	}()
	go e.keepalive()
	deadline := time.Now().Add(20 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetDeadline(deadline)
	var challenge [32]byte
	if caller {
		copy(challenge[:16], []byte("ALICE-CALL-v1"))
		if _, err = rand.Read(challenge[16:]); err == nil {
			err = writeFull(conn, challenge[:])
		}
		var answer [32]byte
		if err == nil {
			_, err = io.ReadFull(conn, answer[:])
		}
		if err == nil && !bytes.Equal(answer[:], challenge[:]) {
			err = errors.New("peer confirmation mismatch")
		}
	} else {
		_, err = io.ReadFull(conn, challenge[:])
		if err == nil && !bytes.Equal(challenge[:16], append([]byte("ALICE-CALL-v1"), 0, 0, 0)) {
			err = errors.New("peer protocol mismatch")
		}
		if err == nil {
			err = writeFull(conn, challenge[:])
		}
	}
	if err != nil {
		conn.Close()
		return nil, errors.New("authenticated call handshake failed")
	}
	conn.SetDeadline(time.Time{})
	return conn, nil
}
func writeFull(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, e := w.Write(b)
		if e != nil {
			return e
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}
func (e *Endpoint) keepalive() {
	t := time.NewTicker(40 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-e.done:
			return
		case <-t.C:
			e.writeMu.Lock()
			if time.Since(e.lastWrite) > 60*time.Millisecond {
				_ = e.sendLocked([]byte{0xf8, 0xff, 0xfe})
			}
			e.writeMu.Unlock()
		}
	}
}
func (e *Endpoint) sendLocked(payload []byte) error {
	if elapsed := time.Since(e.lastWrite); elapsed < 10*time.Millisecond {
		t := time.NewTimer(10*time.Millisecond - elapsed)
		select {
		case <-e.done:
			t.Stop()
			return net.ErrClosed
		case <-t.C:
		}
	}
	packet := rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: 96, SequenceNumber: e.seq, Timestamp: e.timestamp, SSRC: e.ssrc}, Payload: payload}
	e.seq++
	e.timestamp += 960
	raw, err := packet.Marshal()
	if err != nil {
		return err
	}
	encrypted, err := e.out.EncryptRTP(nil, raw, nil)
	if err != nil {
		return err
	}
	_, err = e.socket.WriteToUDP(encrypted, e.remote)
	if err == nil {
		e.Tx.Add(1)
		e.lastWrite = time.Now()
	}
	return err
}
func (e *Endpoint) WriteTo(p []byte, addr net.Addr) (int, error) {
	if len(p) > 1100 || e.remote == nil || addr.String() != e.remote.String() {
		return 0, errors.New("invalid call packet destination or size")
	}
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	var nonce [24]byte
	copy(nonce[:16], e.noncePrefix[:])
	binary.BigEndian.PutUint64(nonce[16:], e.nonceCounter)
	e.nonceCounter++
	payload := append(append([]byte{}, prefix...), nonce[:]...)
	payload = e.seal.Seal(payload, nonce[:], p, prefix)
	if err := e.sendLocked(payload); err != nil {
		return 0, err
	}
	return len(p), nil
}
func (e *Endpoint) ReadFrom(p []byte) (int, net.Addr, error) {
	buffer := make([]byte, 4096)
	for {
		n, source, err := e.socket.ReadFromUDP(buffer)
		if err != nil {
			return 0, nil, err
		}
		if !source.IP.Equal(e.remote.IP) {
			continue
		}
		e.Rx.Add(1)
		raw, err := e.in.DecryptRTP(nil, buffer[:n], nil)
		if err != nil {
			continue
		}
		var packet rtp.Packet
		if packet.Unmarshal(raw) != nil {
			continue
		}
		b := packet.Payload
		if len(b) < 3+24+16 || !bytes.Equal(b[:3], prefix) {
			continue
		}
		plain, err := e.open.Open(nil, b[3:27], b[27:], prefix)
		if err != nil {
			e.Rejected.Add(1)
			continue
		}
		if len(plain) > len(p) {
			return 0, nil, io.ErrShortBuffer
		}
		copy(p, plain)
		e.Authenticated.Add(1)
		return len(plain), e.remote, nil
	}
}
func (e *Endpoint) Close() error {
	var err error
	e.closeOnce.Do(func() { close(e.done); err = e.socket.Close() })
	return err
}
func (e *Endpoint) LocalAddr() net.Addr                { return e.socket.LocalAddr() }
func (e *Endpoint) SetDeadline(t time.Time) error      { return e.socket.SetDeadline(t) }
func (e *Endpoint) SetReadDeadline(t time.Time) error  { return e.socket.SetReadDeadline(t) }
func (e *Endpoint) SetWriteDeadline(t time.Time) error { return e.socket.SetWriteDeadline(t) }

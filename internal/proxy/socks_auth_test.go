package proxy

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	xproxy "golang.org/x/net/proxy"
)

// startSOCKS serves a loopback SOCKS5 port whose exit side refuses every
// stream, so a client that gets past authentication sees a general failure.
func startSOCKS(t *testing.T, auth *Credentials) string {
	t.Helper()
	a, b := net.Pipe()
	client, err := Session(a, true)
	if err != nil {
		t.Fatal(err)
	}
	server, err := Session(b, false)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			s, err := server.AcceptStream()
			if err != nil {
				return
			}
			_, _ = s.Write([]byte{1})
			s.Close()
		}
	}()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = ServeSOCKSAuth(ctx, l, client, auth); close(done) }()
	t.Cleanup(func() {
		cancel()
		server.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	})
	return l.Addr().String()
}

func dialVia(addr string, auth *xproxy.Auth) error {
	d, err := xproxy.SOCKS5("tcp", addr, auth, &net.Dialer{Timeout: 5 * time.Second})
	if err != nil {
		return err
	}
	c, err := d.Dial("tcp", "example.com:443")
	if err == nil {
		c.Close()
	}
	return err
}

func TestSOCKSAuth(t *testing.T) {
	creds := &Credentials{User: "u1", Pass: "secret"}
	addr := startSOCKS(t, creds)

	if err := dialVia(addr, nil); err == nil || !strings.Contains(err.Error(), "authentication") {
		t.Fatalf("no credentials: %v", err)
	}
	if err := dialVia(addr, &xproxy.Auth{User: "u1", Password: "wrong"}); err == nil || !strings.Contains(err.Error(), "authentication") {
		t.Fatalf("wrong password: %v", err)
	}
	// Past authentication the request reaches the (refusing) exit.
	if err := dialVia(addr, &xproxy.Auth{User: "u1", Password: "secret"}); err == nil || strings.Contains(err.Error(), "authentication") {
		t.Fatalf("right password: %v", err)
	}
}

func TestSOCKSWithoutAuth(t *testing.T) {
	addr := startSOCKS(t, nil)
	if err := dialVia(addr, nil); err == nil || strings.Contains(err.Error(), "authentication") {
		t.Fatalf("open proxy: %v", err)
	}
}

func TestCredentialsValid(t *testing.T) {
	if (Credentials{}).Valid() || (Credentials{User: "a"}).Valid() || !(Credentials{User: "a", Pass: "b"}).Valid() {
		t.Fatal("Valid")
	}
	if (Credentials{User: strings.Repeat("a", 256), Pass: "b"}).Valid() {
		t.Fatal("long user")
	}
}

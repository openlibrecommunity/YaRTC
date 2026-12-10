package proxy

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestPoolBalancesAndFailsOver(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// echo target server
	echoLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echoLn.Close()
	go func() {
		for {
			c, err := echoLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()

	// two independent smux v2 tunnels simulating two parallel calls
	c1, s1 := net.Pipe()
	c2, s2 := net.Pipe()
	client1, err := Session(c1, true)
	if err != nil {
		t.Fatal(err)
	}
	server1, err := Session(s1, false)
	if err != nil {
		t.Fatal(err)
	}
	client2, err := Session(c2, true)
	if err != nil {
		t.Fatal(err)
	}
	server2, err := Session(s2, false)
	if err != nil {
		t.Fatal(err)
	}

	var count1, count2 atomic.Int32
	serveCounting := func(srv interface{ AcceptStream() (*net.Conn, error) }) {}
	_ = serveCounting

	go func() {
		for {
			st, err := server1.AcceptStream()
			if err != nil {
				return
			}
			count1.Add(1)
			go func() { defer st.Close(); handleExit(ctx, st) }()
		}
	}()
	go func() {
		for {
			st, err := server2.AcceptStream()
			if err != nil {
				return
			}
			count2.Add(1)
			go func() { defer st.Close(); handleExit(ctx, st) }()
		}
	}()

	pool := NewPool()
	defer pool.Close()
	pool.Add(client1)
	pool.Add(client2)
	if pool.Count() != 2 {
		t.Fatalf("expected 2 sessions, got %d", pool.Count())
	}

	socksLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socksLn.Close()
	go func() { _ = ServeSOCKSPool(ctx, socksLn, pool) }()

	dialSOCKS := func(msg string) string {
		t.Helper()
		conn, err := net.DialTimeout("tcp", socksLn.Addr().String(), 3*time.Second)
		if err != nil {
			t.Fatalf("dial socks: %v", err)
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		// greeting
		if _, err := conn.Write([]byte{5, 1, 0}); err != nil {
			t.Fatal(err)
		}
		var g [2]byte
		if _, err := io.ReadFull(conn, g[:]); err != nil || g != [2]byte{5, 0} {
			t.Fatalf("greeting failed: %v %v", g, err)
		}
		addr := echoLn.Addr().(*net.TCPAddr)
		req := []byte{5, 1, 0, 1, 127, 0, 0, 1, 0, 0}
		binary.BigEndian.PutUint16(req[8:10], uint16(addr.Port))
		if _, err := conn.Write(req); err != nil {
			t.Fatal(err)
		}
		var rep [10]byte
		if _, err := io.ReadFull(conn, rep[:]); err != nil || rep[1] != 0 {
			t.Fatalf("connect failed: %v %v", rep, err)
		}
		if _, err := conn.Write([]byte(msg)); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, len(msg))
		if _, err := io.ReadFull(conn, buf); err != nil {
			t.Fatal(err)
		}
		return string(buf)
	}

	for i := 0; i < 6; i++ {
		if got := dialSOCKS("ping"); got != "ping" {
			t.Fatalf("unexpected echo: %q", got)
		}
	}
	if count1.Load() == 0 || count2.Load() == 0 {
		t.Fatalf("expected streams balanced across both smux sessions, got s1=%d s2=%d", count1.Load(), count2.Load())
	}

	// simulate first call dropping; second call must keep serving seamlessly
	_ = client1.Close()
	_ = server1.Close()
	time.Sleep(50 * time.Millisecond)

	if got := dialSOCKS("failover"); got != "failover" {
		t.Fatalf("failover echo failed: %q", got)
	}
	if pool.Count() != 1 {
		t.Fatalf("expected 1 active session after drop, got %d", pool.Count())
	}
}

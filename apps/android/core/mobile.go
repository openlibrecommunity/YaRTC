// Package mobile is the Go core of the Android app. gomobile binds it into an
// AAR (go tool mage android:core); the app calls it in-process through the
// generated Java class mobile.Mobile.
//
// The core runs one session at a time: StartVPN or StartProxy launches it in
// the background and reports progress as lines through Listener.OnEvent, the
// same lines the standalone core printed:
//
//	SIP_REGISTERED, OWN_CALL_ROUTE_READY, OWN_CALL_ESTABLISHED,
//	SOCKS_PROXY_READY <addr>, CALL_RECONNECTING, ERROR <text>, CORE_STOPPED
//
// CORE_STOPPED is always the last event of a session.
package mobile

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"yartc/internal/callapp"
	"yartc/internal/netprofile"
	"yartc/internal/proxy"
)

// Listener receives the events of the running session. It is called from a
// Go thread, never the Android main thread.
type Listener interface {
	OnEvent(line string)
}

var (
	mu      sync.Mutex
	cancel  context.CancelFunc
	stopped chan struct{}
	// socksAuth guards the local SOCKS5 port of a VPN session: apps the VPN
	// does not route could otherwise reach the tunnel through 127.0.0.1.
	socksAuth *proxy.Credentials
)

// SetPlatform passes what only the app can know: the Android SDK level, the
// DNS servers of the active network (comma-separated), the addresses of the
// Yandex call hosts resolved by Android (JSON object host -> IP list), and the
// memory limit for the Go heap in MiB (0 keeps the default).
func SetPlatform(sdk int, dnsServers, hostAddresses string, memoryLimitMiB int) {
	callapp.ConfigureAndroid(sdk, dnsServers)
	netprofile.SetHostAddresses(hostAddresses)
	if memoryLimitMiB > 0 {
		debug.SetMemoryLimit(int64(memoryLimitMiB) << 20)
	}
	debug.SetGCPercent(70)
}

// StartProxy runs the call and exposes the tunnel as a SOCKS5 proxy on the
// "listen" address of config (127.0.0.1:1088 by default).
func StartProxy(config string, l Listener) error {
	return start(config, -1, l)
}

// StartVPN runs the call and routes the TUN device tunFd through it. The core
// takes a duplicate of the descriptor; the caller keeps its own. The local
// SOCKS5 port then demands a random username and password that only the core
// knows, so apps the VPN does not route cannot use it.
func StartVPN(config string, tunFd int, l Listener) error {
	if tunFd < 0 {
		return errors.New("TUN descriptor unavailable")
	}
	return start(config, tunFd, l)
}

// Stop ends the session and waits up to eight seconds for it to wind down.
func Stop() {
	mu.Lock()
	c, done := cancel, stopped
	mu.Unlock()
	if c == nil {
		return
	}
	c()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
	}
}

// Running reports whether a session is active.
func Running() bool {
	mu.Lock()
	defer mu.Unlock()
	return cancel != nil
}

func start(config string, tunFd int, l Listener) error {
	if l == nil {
		return errors.New("no listener")
	}
	if len(config) == 0 || len(config) > 65536 {
		return errors.New("private configuration unavailable")
	}
	mu.Lock()
	defer mu.Unlock()
	if cancel != nil {
		return errors.New("already running")
	}
	var auth *proxy.Credentials
	if tunFd >= 0 {
		var err error
		if config, auth, err = withSOCKSAuth(config); err != nil {
			return err
		}
	}
	socksAuth = auth
	ctx, c := context.WithCancel(context.Background())
	done := make(chan struct{})
	cancel, stopped = c, done
	ctx = callapp.WithConfig(ctx, []byte(config))
	ctx = callapp.WithReporter(ctx, l.OnEvent)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				l.OnEvent(fmt.Sprint("ERROR core panic: ", r))
			}
			mu.Lock()
			cancel, stopped, socksAuth = nil, nil, nil
			mu.Unlock()
			close(done)
			l.OnEvent("CORE_STOPPED")
		}()
		var stopTunnel func()
		if tunFd >= 0 {
			var err error
			if stopTunnel, err = startTunnel(tunFd, config, auth); err != nil {
				l.OnEvent("ERROR " + err.Error())
				return
			}
			defer stopTunnel()
		}
		// The config is passed in memory; the flag only has to be present.
		args := []string{"--role", "caller", "--config", "in-memory", "--seconds", "3600"}
		for ctx.Err() == nil {
			if err := callapp.Run(ctx, args); err != nil && ctx.Err() == nil {
				l.OnEvent("ERROR " + err.Error())
				l.OnEvent("CALL_RECONNECTING")
			}
			select {
			case <-ctx.Done():
			case <-time.After(3 * time.Second):
			}
		}
	}()
	return nil
}

// withSOCKSAuth puts fresh random socks_user and socks_pass into config.
func withSOCKSAuth(config string) (string, *proxy.Credentials, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(config), &m); err != nil {
		return "", nil, errors.New("invalid private configuration")
	}
	auth := &proxy.Credentials{User: randomHex(8), Pass: randomHex(24)}
	m["socks_user"], m["socks_pass"] = auth.User, auth.Pass
	out, err := json.Marshal(m)
	if err != nil {
		return "", nil, err
	}
	return string(out), auth, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// currentSOCKSAuth gives the credentials of the running VPN session, or nil.
func currentSOCKSAuth() *proxy.Credentials {
	mu.Lock()
	defer mu.Unlock()
	return socksAuth
}

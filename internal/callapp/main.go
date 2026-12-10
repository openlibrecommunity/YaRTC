package callapp

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
	"yartc/internal/callauth"
	"yartc/internal/callmedia"
	"yartc/internal/callsip"
	"yartc/internal/proxy"
)

const maxParallelCalls = 8

type config struct {
	SIP        callsip.Credentials `json:"sip"`
	PairingKey string              `json:"pairing_key"`
	CAFile     string              `json:"ca_file,omitempty"`
	Listen     string              `json:"listen,omitempty"`
	ReplayFile string              `json:"replay_file,omitempty"`
	Outbound   proxy.ExitConfig    `json:"outbound,omitempty"`
	Cloud      json.RawMessage     `json:"cloud,omitempty"`
	Calls      int                 `json:"calls,omitempty"`
	Speaker    string              `json:"speaker,omitempty"`
}

func Run(parent context.Context, args []string) error {
	fs := flag.NewFlagSet("yartc", flag.ContinueOnError)
	role := fs.String("role", "caller", "caller or exit")
	file := fs.String("config", "", "private local configuration")
	routeFile := fs.String("route-file", "", "private fresh ATS directive for an existing own call")
	expectedFile := fs.String("expected-call-file", "", "lab only: accept only this pre-agreed own call ID")
	seconds := fs.Int("seconds", 600, "bounded execution lifetime")
	once := fs.Bool("once", false, "exit after the first authorized call")
	dropUID := fs.Int("drop-uid", 0, "root manager only: drop to a dedicated UID before opening sockets")
	readyFile := fs.String("ready-file", "", "optional readiness marker")
	callsFlag := fs.Int("calls", 0, "parallel calls to multiplex over smux v2 (1..8)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" || (*role != "caller" && *role != "exit") || *seconds < 1 || *seconds > 86400 {
		return errors.New("invalid call parameters")
	}
	b, err := os.ReadFile(*file)
	if cached, ok := parent.Value(configKey{}).([]byte); ok {
		b = cached
		err = nil
	}
	if err != nil || len(b) > 65536 {
		return errors.New("private configuration unavailable")
	}
	var cfg config
	if json.Unmarshal(b, &cfg) != nil {
		return errors.New("invalid private configuration")
	}
	key, err := base64.StdEncoding.DecodeString(cfg.PairingKey)
	if err != nil || len(key) != 32 {
		return errors.New("invalid pairing key")
	}
	if cfg.Listen == "" {
		cfg.Listen = "127.0.0.1:1088"
	}
	if cfg.ReplayFile == "" {
		cfg.ReplayFile = filepath.Join(filepath.Dir(*file), "accepted-calls.private.json")
	}
	if *callsFlag > 0 {
		cfg.Calls = *callsFlag
	}
	if cfg.Calls < 1 {
		cfg.Calls = 1
	}
	if cfg.Calls > maxParallelCalls {
		cfg.Calls = maxParallelCalls
	}
	if *dropUID != 0 {
		if *role != "exit" {
			return errors.New("privilege drop is restricted to the exit")
		}
		if err = DropPrivileges(*dropUID); err != nil {
			return err
		}
	}
	var tlsConfig *tls.Config
	if cfg.CAFile != "" {
		b, err = os.ReadFile(cfg.CAFile)
		if err != nil {
			return errors.New("local CA bundle unavailable")
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(b) {
			return errors.New("local CA bundle invalid")
		}
		tlsConfig = &tls.Config{RootCAs: pool}
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(*seconds)*time.Second)
	defer cancel()
	client, err := callsip.Dial(ctx, cfg.SIP, tlsConfig)
	if err != nil {
		return err
	}
	defer client.Shutdown()
	emit(parent, "SIP_REGISTERED")

	if *role == "caller" {
		if *routeFile == "" && cfg.Calls > 1 {
			return runMultiCaller(ctx, parent, client, cfg, key, *readyFile)
		}
		var route callsip.Route
		if *routeFile != "" {
			b, err = os.ReadFile(*routeFile)
			if err != nil || len(b) > 16384 || json.Unmarshal(b, &route) != nil {
				return errors.New("fresh own call route unavailable")
			}
		} else {
			route, err = createOwnRoute(ctx, cfg, key)
			if err != nil {
				return err
			}
			emit(parent, "OWN_CALL_ROUTE_READY")
		}
		ep, err := newEndpoint()
		if err != nil {
			return err
		}
		defer ep.Close()
		dialog, answer, err := client.Invite(ctx, route, []byte(ep.SDP(1, true)))
		if err != nil {
			return err
		}
		remote, err := callmedia.ParseSDP(string(answer))
		if err != nil {
			return err
		}
		emit(parent, "OWN_CALL_ESTABLISHED")
		return serveMedia(ctx, client, dialog, ep, remote, key, route.CallID, true, cfg.Listen, *readyFile, cfg.Outbound)
	}

	if *readyFile != "" {
		if err = os.WriteFile(*readyFile, []byte("registered"), 0600); err != nil {
			return err
		}
		defer os.Remove(*readyFile)
	}
	guard := callauth.ReplayGuard{Path: cfg.ReplayFile}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	emit(ctx, "EXIT_READY")

	exitSem := make(chan struct{}, maxParallelCalls)
	var exitWG sync.WaitGroup
	defer exitWG.Wait()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-client.Done():
			return errors.New("SIP connection closed")
		case <-ticker.C:
			if err = client.RefreshRegister(ctx, 60); err != nil {
				return err
			}
		case message := <-client.Requests():
			if message.Method == "OPTIONS" {
				_ = client.Response(message, 200, "OK", "", nil)
				continue
			}
			if message.Method != "INVITE" {
				continue
			}
			id := message.Header("x-call-id")
			allowed := false
			if *expectedFile != "" {
				var route callsip.Route
				b, e := os.ReadFile(*expectedFile)
				allowed = e == nil && len(b) < 16384 && json.Unmarshal(b, &route) == nil && id == route.CallID && id != ""
			} else {
				allowed = guard.Accept(key, id, time.Now())
			}
			if !allowed {
				_ = client.Response(message, 486, "Busy Here", "", nil)
				continue
			}
			remote, e := callmedia.ParseSDP(string(message.Body))
			if e != nil {
				_ = client.Response(message, 488, "Not Acceptable Here", "", nil)
				continue
			}
			select {
			case exitSem <- struct{}{}:
			default:
				_ = client.Response(message, 486, "Busy Here", "", nil)
				continue
			}
			ep, e := newEndpoint()
			if e != nil {
				<-exitSem
				return e
			}
			dialog, e := client.Accept(message, []byte(ep.SDP(remote.CryptoTag, remote.RTCPMux)))
			if e != nil {
				ep.Close()
				<-exitSem
				return e
			}
			emit(ctx, "OWN_PROXY_CALL_ACCEPTED")
			if *once {
				e = serveMedia(ctx, client, dialog, ep, remote, key, id, false, cfg.Listen, "", cfg.Outbound)
				ep.Close()
				<-exitSem
				if e != nil && ctx.Err() == nil {
					emit(ctx, "CALL_SESSION_ENDED")
				}
				return nil
			}
			exitWG.Add(1)
			go func(d *callsip.Dialog, endpoint *callmedia.Endpoint, rem callmedia.Remote, callID string) {
				defer exitWG.Done()
				defer func() { <-exitSem }()
				defer endpoint.Close()
				if err := serveMedia(ctx, client, d, endpoint, rem, key, callID, false, cfg.Listen, "", cfg.Outbound); err != nil && ctx.Err() == nil {
					emit(ctx, "CALL_SESSION_ENDED")
				}
			}(dialog, ep, remote, id)
		}
	}
}

func runMultiCaller(ctx, reporterCtx context.Context, client *callsip.Client, cfg config, key []byte, ready string) error {
	host, _, err := net.SplitHostPort(cfg.Listen)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return errors.New("SOCKS must listen on loopback")
	}
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	if ready != "" {
		if err = os.WriteFile(ready, []byte(listener.Addr().String()), 0600); err != nil {
			return err
		}
		defer os.Remove(ready)
	}

	poolCtx, cancelPool := context.WithCancel(ctx)
	defer cancelPool()

	go func() {
		select {
		case <-client.Done():
			cancelPool()
		case <-poolCtx.Done():
		}
	}()

	pool := proxy.NewPool()
	defer pool.Close()

	var readyOnce sync.Once
	var wg sync.WaitGroup
	target := cfg.Calls

	for i := 0; i < target; i++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			if slot > 0 {
				select {
				case <-poolCtx.Done():
					return
				case <-time.After(time.Duration(slot) * 450 * time.Millisecond):
				}
			}
			for poolCtx.Err() == nil {
				runPoolCallOnce(poolCtx, reporterCtx, client, cfg, key, pool, target, listener.Addr().String(), &readyOnce)
				if poolCtx.Err() != nil {
					return
				}
				select {
				case <-poolCtx.Done():
					return
				case <-time.After(2 * time.Second):
				}
			}
		}(i)
	}

	err = proxy.ServeSOCKSPool(poolCtx, listener, pool)
	cancelPool()
	wg.Wait()
	if err == nil && ctx.Err() == nil {
		return errors.New("SIP connection closed")
	}
	return err
}

func runPoolCallOnce(ctx, reporterCtx context.Context, client *callsip.Client, cfg config, key []byte, pool *proxy.Pool, target int, listenAddr string, readyOnce *sync.Once) {
	route, err := createOwnRoute(ctx, cfg, key)
	if err != nil {
		return
	}
	emit(reporterCtx, "OWN_CALL_ROUTE_READY")
	ep, err := newEndpoint()
	if err != nil {
		return
	}
	defer ep.Close()
	dialog, answer, err := client.Invite(ctx, route, []byte(ep.SDP(1, true)))
	if err != nil {
		return
	}
	remote, err := callmedia.ParseSDP(string(answer))
	if err != nil {
		cleanup, stop := context.WithTimeout(context.Background(), 3*time.Second)
		_ = dialog.Hangup(cleanup)
		stop()
		return
	}
	emit(reporterCtx, "OWN_CALL_ESTABLISHED")

	callCtx, cancelCall := context.WithCancel(ctx)
	defer cancelCall()
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 4*time.Second)
		defer stop()
		if e := dialog.Hangup(cleanup); e == nil {
			emit(reporterCtx, "CALL_CLOSED")
		}
		ep.Close()
	}()
	go func() {
		_ = dialog.Serve(callCtx)
		cancelCall()
	}()

	stream, err := ep.Stream(callCtx, remote, key, route.CallID, true)
	if err != nil {
		return
	}
	defer stream.Close()
	session, err := proxy.Session(stream, true)
	if err != nil {
		return
	}
	defer session.Close()

	emit(reporterCtx, "CALL_TRANSPORT_AUTHENTICATED")
	active := pool.Add(session)
	defer func() {
		rem := pool.Remove(session)
		emit(reporterCtx, "CALL_POOL_ACTIVE", fmt.Sprintf("%d/%d", rem, target))
	}()
	emit(reporterCtx, "CALL_POOL_ACTIVE", fmt.Sprintf("%d/%d", active, target))
	readyOnce.Do(func() {
		emit(reporterCtx, "SOCKS_PROXY_READY", listenAddr)
	})

	select {
	case <-callCtx.Done():
	case <-session.CloseChan():
	}
}

func newEndpoint() (*callmedia.Endpoint, error) {
	route, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return nil, errors.New("local route unavailable")
	}
	ip := route.LocalAddr().(*net.UDPAddr).IP.String()
	route.Close()
	return callmedia.New(ip)
}

func serveMedia(parent context.Context, client *callsip.Client, dialog *callsip.Dialog, ep *callmedia.Endpoint, remote callmedia.Remote, key []byte, id string, caller bool, listen, ready string, outbound proxy.ExitConfig) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 4*time.Second)
		defer stop()
		if e := dialog.Hangup(cleanup); e == nil {
			emit(ctx, "CALL_CLOSED")
		}
		ep.Close()
	}()
	go func() { _ = dialog.Serve(ctx); cancel() }()
	stream, err := ep.Stream(ctx, remote, key, id, caller)
	if err != nil {
		return err
	}
	defer stream.Close()
	session, err := proxy.Session(stream, caller)
	if err != nil {
		return err
	}
	defer session.Close()
	emit(ctx, "CALL_TRANSPORT_AUTHENTICATED")
	if !caller {
		return proxy.ServeExitWith(ctx, session, outbound)
	}
	host, _, err := net.SplitHostPort(listen)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return errors.New("SOCKS must listen on loopback")
	}
	listener, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	if ready != "" {
		if err = os.WriteFile(ready, []byte(listener.Addr().String()), 0600); err != nil {
			return err
		}
		defer os.Remove(ready)
	}
	emit(ctx, "SOCKS_PROXY_READY", listener.Addr().String())
	return proxy.ServeSOCKS(ctx, listener, session)
}

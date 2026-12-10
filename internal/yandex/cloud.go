//go:build !station_only

package yandex

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protowire"
	"net/http"
	"strings"
	"time"
	"yartc/internal/callsip"
	"yartc/internal/netprofile"
)

type CloudConfig struct {
	Headers map[string]string `json:"headers"`
	Sync    []byte            `json:"sync"`
	Request []byte            `json:"request"`
	Speaker string            `json:"speaker,omitempty"`
}

func callPhrase(speaker string) string {
	s := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, speaker))
	if r := []rune(s); len(r) > 128 {
		s = string(r[:128])
	}
	if s == "" {
		return "Позвони на мою колонку"
	}
	return "Позвони на колонку " + s
}

func uuid() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}
func wireValues(b []byte, field protowire.Number) ([][]byte, error) {
	var values [][]byte
	for len(b) > 0 {
		n, t, z := protowire.ConsumeTag(b)
		if z < 0 {
			return nil, errors.New("invalid protocol tag")
		}
		b = b[z:]
		k := protowire.ConsumeFieldValue(n, t, b)
		if k < 0 || k > len(b) {
			return nil, errors.New("invalid protocol field")
		}
		if n == field {
			if t != protowire.BytesType {
				return nil, errors.New("unexpected protocol type")
			}
			v, size := protowire.ConsumeBytes(b)
			if size < 0 {
				return nil, errors.New("invalid protocol length")
			}
			values = append(values, v)
		}
		b = b[k:]
	}
	return values, nil
}
func wireBytes(b []byte, field protowire.Number) ([]byte, error) {
	v, e := wireValues(b, field)
	if e != nil || len(v) != 1 {
		return nil, errors.New("required protocol field missing or repeated")
	}
	return v[0], nil
}
func fieldBytes(n protowire.Number, b []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, n, protowire.BytesType), b)
}

// preserve unknown wire fields when replacing a field
func rewrite(b []byte, field protowire.Number, value []byte) ([]byte, error) {
	out := make([]byte, 0, len(b)+len(value)+8)
	for len(b) > 0 {
		n, t, z := protowire.ConsumeTag(b)
		if z < 0 {
			return nil, errors.New("invalid profile tag")
		}
		k := protowire.ConsumeFieldValue(n, t, b[z:])
		if k < 0 || z+k > len(b) {
			return nil, errors.New("invalid profile length")
		}
		if n != field {
			out = append(out, b[:z+k]...)
		}
		b = b[z+k:]
	}
	if value != nil {
		out = append(out, fieldBytes(field, value)...)
	}
	return out, nil
}
func patch(b []byte, path []protowire.Number, fn func([]byte) ([]byte, error)) ([]byte, error) {
	if len(path) == 0 {
		return fn(b)
	}
	child, e := wireBytes(b, path[0])
	if e != nil {
		return nil, e
	}
	child, e = patch(child, path[1:], fn)
	if e != nil {
		return nil, e
	}
	return rewrite(b, path[0], child)
}
func patchOptional(b []byte, path []protowire.Number, fn func([]byte) ([]byte, error)) ([]byte, error) {
	if len(path) == 0 {
		return fn(b)
	}
	v, e := wireValues(b, path[0])
	if e != nil || len(v) != 1 {
		return b, nil
	}
	child, e := patchOptional(v[0], path[1:], fn)
	if e != nil {
		return nil, e
	}
	return rewrite(b, path[0], child)
}
func rewriteAuthBlock(token string) func([]byte) ([]byte, error) {
	return func(b []byte) ([]byte, error) {
		b, e := rewrite(b, 1, []byte(token))
		if e != nil {
			return nil, e
		}
		return rewrite(b, 2, nil)
	}
}
func prepareProfiles(cfg CloudConfig, token, requestID, syncID, textID string) ([]byte, []byte, error) {
	sync := bytes.TrimPrefix(cfg.Sync, []byte("AAPI"))
	request := bytes.TrimPrefix(cfg.Request, []byte("AAPI"))
	if len(sync) == 0 || len(request) == 0 || len(sync) > 131072 || len(request) > 131072 {
		return nil, nil, errors.New("invalid cloud profile size")
	}
	header := func(id string) func([]byte) ([]byte, error) {
		return func(b []byte) ([]byte, error) {
			b, e := rewrite(b, 1, []byte(id))
			if e != nil {
				return nil, e
			}
			return rewrite(b, 8, []byte(uuid()))
		}
	}
	var e error
	sync, e = patch(sync, []protowire.Number{1, 1}, header(syncID))
	if e != nil {
		return nil, nil, e
	}
	sync, e = patch(sync, []protowire.Number{1, 5}, func(b []byte) ([]byte, error) {
		b, e := rewrite(b, 1, []byte(token))
		if e != nil {
			return nil, e
		}
		return patchOptional(b, []protowire.Number{8}, rewriteAuthBlock(token))
	})
	if e != nil {
		return nil, nil, e
	}
	request, e = patch(request, []protowire.Number{1, 1}, header(textID))
	if e != nil {
		return nil, nil, e
	}
	request, e = patch(request, []protowire.Number{1, 2, 1}, func(b []byte) ([]byte, error) {
		b, e := rewrite(b, 1, []byte(requestID))
		if e != nil {
			return nil, e
		}
		return rewrite(b, 2, nil)
	})
	if e != nil {
		return nil, nil, e
	}
	event := append(protowire.AppendVarint(protowire.AppendTag(nil, 1, protowire.VarintType), 2), fieldBytes(5, []byte(callPhrase(cfg.Speaker)))...)
	request, e = patch(request, []protowire.Number{1, 2, 3}, func(b []byte) ([]byte, error) {
		b, e := rewrite(b, 1, event)
		if e != nil {
			return nil, e
		}
		return patchOptional(b, []protowire.Number{5}, func(opts []byte) ([]byte, error) {
			if v, err := wireValues(opts, 1); err == nil && len(v) == 1 {
				opts, err = rewrite(opts, 1, []byte(token))
				if err != nil {
					return nil, err
				}
			}
			return patchOptional(opts, []protowire.Number{28}, rewriteAuthBlock(token))
		})
	})
	if e != nil {
		return nil, nil, e
	}
	request, e = patch(request, []protowire.Number{1, 2, 2}, func(b []byte) ([]byte, error) {
		b, e := rewrite(b, 8, []byte(time.Now().UTC().Format(time.RFC3339)))
		if e != nil {
			return nil, e
		}
		return rewrite(b, 9, []byte("UTC"))
	})
	return sync, request, e
}
func CreateOwnCall(ctx context.Context, cfg CloudConfig, token, login, requestID string) (callsip.Route, error) {
	var zero callsip.Route
	if token == "" || strings.ContainsAny(token, " \r\n\t") || !sipLogin.MatchString(login) || len(requestID) != 36 {
		return zero, errors.New("invalid cloud session")
	}
	syncID, textID := uuid(), uuid()
	sync, request, e := prepareProfiles(cfg, token, requestID, syncID, textID)
	if e != nil {
		return zero, e
	}
	headers := http.Header{}
	for k, v := range cfg.Headers {
		if (strings.HasPrefix(strings.ToUpper(k), "X-UPRX-") || k == "Accept") && !strings.ContainsAny(v, "\r\n") && len(v) < 16384 {
			headers.Set(k, v)
		}
	}
	headers.Del("X-UPRX-AUTH-TOKEN")
	headers.Set("X-UPRX-OAUTH-TOKEN", token)
	headers.Set("X-UPRX-UID", login)
	headers.Set("X-UPRX-SSID", uuid())
	headers.Set("X-UPRX-RETRY-COUNT", "0")
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	transport := &http.Transport{Proxy: nil, DialContext: netprofile.DialContext, TLSHandshakeTimeout: 10 * time.Second}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	conn, _, e := websocket.Dial(ctx, "wss://uniproxy.alice.yandex.net/uni.ws", &websocket.DialOptions{HTTPClient: client, HTTPHeader: headers})
	if e != nil {
		return zero, errors.New("Yandex cloud TLS/WebSocket failed")
	}
	defer conn.CloseNow()
	conn.SetReadLimit(512 * 1024)
	write := func(b []byte) error { return conn.Write(ctx, websocket.MessageBinary, append([]byte("AAPI"), b...)) }
	if write(sync) != nil {
		return zero, errors.New("cloud sync send failed")
	}
	sent := false
	for i := 0; i < 32; i++ {
		_, b, e := conn.Read(ctx)
		if e != nil {
			return zero, errors.New("cloud response unavailable")
		}
		event, e := wireBytes(bytes.TrimPrefix(b, []byte("AAPI")), 1)
		if e != nil {
			continue
		}
		if v, _ := wireValues(event, 17); len(v) > 0 {
			return zero, errors.New("cloud session expired")
		}
		if v, _ := wireValues(event, 9); len(v) > 0 {
			return zero, errors.New("cloud request rejected")
		}
		header, _ := wireBytes(event, 1)
		ref, _ := wireBytes(header, 2)
		if v, _ := wireValues(event, 24); !sent && len(v) > 0 && string(ref) == syncID {
			if write(request) != nil {
				return zero, errors.New("call send failed")
			}
			sent = true
			continue
		}
		if !sent || string(ref) != textID {
			continue
		}
		answer, e := wireBytes(event, 2)
		if e != nil {
			continue
		}
		response, e := wireBytes(answer, 3)
		if e != nil {
			continue
		}
		directives, e := wireValues(response, 2)
		if e != nil {
			return zero, e
		}
		for _, directive := range directives {
			name, _ := wireBytes(directive, 2)
			if string(name) != "phone_calls_make_call" {
				continue
			}
			payload, e := wireBytes(directive, 15)
			if e != nil {
				return zero, e
			}
			route, e := decodeRoute(payload)
			if e != nil {
				return zero, e
			}
			if route.CallID != requestID {
				return zero, errors.New("cloud changed paired call ID")
			}
			return route, nil
		}
	}
	if strings.TrimSpace(cfg.Speaker) == "" {
		return zero, errors.New("cloud response limit exceeded (specify speaker name if account has multiple speakers)")
	}
	return zero, errors.New("cloud response limit exceeded")
}
func decodeRoute(b []byte) (callsip.Route, error) {
	var r callsip.Route
	provider, e := wireBytes(b, 3)
	if e != nil {
		return r, e
	}
	ats, e := wireBytes(provider, 4)
	if e != nil {
		return r, e
	}
	login, e := wireBytes(ats, 1)
	if e != nil {
		return r, e
	}
	id, e := wireBytes(ats, 2)
	if e != nil {
		return r, e
	}
	domain, e := wireBytes(ats, 3)
	if e != nil {
		return r, e
	}
	r = callsip.Route{Login: string(login), CallID: string(id), Domain: string(domain)}
	if !sipLogin.MatchString(r.Login) || r.Domain != callsip.Realm || len(r.CallID) > 128 || strings.ContainsAny(r.CallID, "\r\n") {
		return callsip.Route{}, errors.New("unexpected own call route")
	}
	return r, nil
}

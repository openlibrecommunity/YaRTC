package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/proxy"
	"rsc.io/qr"
)

// ExitIP asks a public echo service for the address the tunnel exits from,
// through the local SOCKS5 proxy on socksPort.
func ExitIP(socksPort int) (string, error) {
	body, err := getVia(socksPort, "https://api.ipify.org?format=json")
	if err != nil {
		return "", err
	}
	var out struct {
		IP string `json:"ip"`
	}
	if json.Unmarshal(body, &out) != nil || net.ParseIP(out.IP) == nil {
		return "", errors.New("unexpected answer from api.ipify.org")
	}
	return out.IP, nil
}

// getVia fetches url through the SOCKS5 proxy on socksPort, or directly when
// socksPort is 0.
func getVia(socksPort int, url string) ([]byte, error) {
	transport := &http.Transport{TLSHandshakeTimeout: 10 * time.Second}
	if socksPort > 0 {
		var auth *proxy.Auth
		if a := currentSOCKSAuth(); a != nil {
			auth = &proxy.Auth{User: a.User, Password: a.Pass}
		}
		dialer, err := proxy.SOCKS5("tcp", "127.0.0.1:"+strconv.Itoa(socksPort), auth, proxy.Direct)
		if err != nil {
			return nil, err
		}
		contextDialer, ok := dialer.(proxy.ContextDialer)
		if !ok {
			return nil, errors.New("SOCKS5 dialer without context")
		}
		transport.DialContext = contextDialer.DialContext
	}
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "YaRTC")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 64<<10))
}

// QR encodes text as a QR code with low error correction. Each row of the
// result is a line of '1' (dark) and '0' (light) modules, without the quiet
// zone.
func QR(text string) (string, error) {
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for y := 0; y < code.Size; y++ {
		if y > 0 {
			b.WriteByte('\n')
		}
		for x := 0; x < code.Size; x++ {
			if code.Black(x, y) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
	}
	return b.String(), nil
}

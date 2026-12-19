//go:build !android && !linux

package mobile

import (
	"errors"

	"yartc/internal/proxy"
)

func startTunnel(int, string, *proxy.Credentials) (func(), error) {
	return nil, errors.New("VPN requires Android")
}

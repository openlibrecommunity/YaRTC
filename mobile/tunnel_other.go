//go:build !android && !linux

package mobile

import "errors"

func startTunnel(int, string) (func(), error) { return nil, errors.New("VPN requires Android") }

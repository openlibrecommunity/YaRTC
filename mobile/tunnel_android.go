//go:build android || linux

package mobile

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/xjasonlyu/tun2socks/v2/engine"
	"golang.org/x/sys/unix"
)

// startTunnel routes the TUN device into the local SOCKS5 proxy of the call.
// The engine closes its duplicate of the descriptor when it stops.
func startTunnel(fd int, config string) (stop func(), err error) {
	dup, err := unix.Dup(fd)
	if err != nil {
		return nil, err
	}
	listen := "127.0.0.1:1088"
	var meta struct {
		Listen string `json:"listen"`
	}
	if json.Unmarshal([]byte(config), &meta) == nil && meta.Listen != "" {
		listen = meta.Listen
	}
	engine.Insert(&engine.Key{
		Device: "fd://" + strconv.Itoa(dup), Proxy: "socks5://" + listen,
		MTU: 1400, LogLevel: "silent", UDPTimeout: 45 * time.Second,
	})
	engine.Start()
	return engine.Stop, nil
}

//go:build android

package callapp

import (
	"context"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/wlynxg/anet"
)

// A standalone Android binary gets the platform data from its environment.
func init() {
	sdk, _ := strconv.Atoi(os.Getenv("ALICE_ANDROID_SDK"))
	ConfigureAndroid(sdk, os.Getenv("ALICE_DNS_SERVERS"))
}

// ConfigureAndroid tells the core what the app knows about the platform:
// Android has no resolv.conf, so DNS comes from ConnectivityManager, and
// Android 11+ needs a different way to list network interfaces. dnsServers is
// a comma-separated list; the first usable address wins.
func ConfigureAndroid(sdk int, dnsServers string) {
	if sdk >= 30 {
		anet.SetAndroidVersion(11)
	}
	for _, address := range strings.Split(dnsServers, ",") {
		if net.ParseIP(strings.SplitN(address, "%", 2)[0]) == nil {
			continue
		}
		endpoint := net.JoinHostPort(address, "53")
		net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, endpoint)
		}}
		return
	}
}

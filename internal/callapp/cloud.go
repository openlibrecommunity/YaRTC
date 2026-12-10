//go:build !station_only

package callapp

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"yartc/internal/callauth"
	"yartc/internal/callsip"
	"yartc/internal/yandex"
)

func createOwnRoute(ctx context.Context, cfg config, key []byte) (callsip.Route, error) {
	var profile yandex.CloudConfig
	if len(cfg.Cloud) == 0 || len(cfg.Cloud) > 65536 || json.Unmarshal(cfg.Cloud, &profile) != nil {
		return callsip.Route{}, errors.New("private cloud session profile unavailable")
	}
	if profile.Speaker == "" && cfg.Speaker != "" {
		profile.Speaker = cfg.Speaker
	}
	id, err := callauth.NewID(key, time.Now())
	if err != nil {
		return callsip.Route{}, err
	}
	return yandex.CreateOwnCall(ctx, profile, cfg.SIP.Token, cfg.SIP.Login, id)
}

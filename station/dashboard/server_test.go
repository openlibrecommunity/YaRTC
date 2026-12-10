package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestAPIOnlyNoDashboardUI(t *testing.T) {
	dir := t.TempDir()
	pass, err := Setup(dir, Config{Label: "Test Station"})
	if err != nil {
		t.Fatalf("Setup failed: %v", err)
	}
	srv, err := New(dir)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	h := srv.Handler()

	// root UI must not be served
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusNotFound {
		t.Fatalf("expected 401 or 404 for /, got %d", rec.Code)
	}

	// login succeeds
	body, _ := json.Marshal(map[string]string{"password": pass})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:12345"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
	}
	var loginResp struct {
		CSRF string `json:"csrf"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loginResp); err != nil || loginResp.CSRF == "" {
		t.Fatalf("missing csrf token")
	}
	cookies := rec.Result().Cookies()

	// /api/pair works
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/pair", nil)
	req.Header.Set("X-CSRF-Token", loginResp.CSRF)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pair failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestControlSocketCLI(t *testing.T) {
	dir := t.TempDir()
	if _, err := Setup(dir, Config{Label: "Mini 3"}); err != nil {
		t.Fatalf("Setup failed: %v", err)
	}
	srv, err := New(dir)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.serveControl(ctx) }()

	// wait for ctl.sock
	var resp map[string]any
	for range 30 {
		resp, err = ControlRequest(dir, http.MethodGet, "/ctl/status", nil)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("ctl status failed: %v", err)
	}
	if resp["label"] != "Mini 3" {
		t.Fatalf("unexpected label: %v", resp["label"])
	}

	// update vpn + label + outbound
	if _, err := ControlRequest(dir, http.MethodPost, "/ctl/settings", map[string]any{
		"enabled": true,
		"label":   "Living Room",
		"outbound": map[string]string{
			"mode":    "socks5",
			"address": "127.0.0.1:1080",
		},
	}); err != nil {
		t.Fatalf("ctl settings failed: %v", err)
	}

	// generate pair uri
	pairResp, err := ControlRequest(dir, http.MethodPost, "/ctl/pair", map[string]string{"host": "192.168.1.50:8789"})
	if err != nil {
		t.Fatalf("ctl pair failed: %v", err)
	}
	if pairResp["code"] == "" || pairResp["uri"] == "" {
		t.Fatalf("missing pair code/uri: %v", pairResp)
	}

	// save cloud.json
	if _, err := ControlRequest(dir, http.MethodPost, "/ctl/cloud", map[string]any{
		"cloud": map[string]any{"headers": map[string]string{}, "sync": "QUFQSQ==", "request": "QUFQSQ=="},
	}); err != nil {
		t.Fatalf("ctl cloud failed: %v", err)
	}

	// verify offline status reads persisted values
	cancel()
	cfg, err := OfflineStatus(dir)
	if err != nil || cfg.Label != "Living Room" || !cfg.Enabled || cfg.Outbound.Mode != "socks5" {
		t.Fatalf("unexpected persisted config: %+v err=%v", cfg, err)
	}
	_ = filepath.Join(dir, "dashboard.json")
}

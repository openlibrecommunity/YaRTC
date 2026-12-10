package dashboard

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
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

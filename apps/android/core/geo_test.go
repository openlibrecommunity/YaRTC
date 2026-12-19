package mobile

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStripAS(t *testing.T) {
	if got := stripAS("AS13238 YANDEX LLC"); got != "YANDEX LLC" {
		t.Fatal(got)
	}
	if got := stripAS("Rostelecom"); got != "Rostelecom" {
		t.Fatal(got)
	}
}

func TestGeoValid(t *testing.T) {
	if (geo{IP: "95.108.0.1", CountryCode: "RU"}).valid() != true || (geo{IP: "x", CountryCode: "RU"}).valid() {
		t.Fatal("validation")
	}
	if countryName("RU") != "Россия" || countryName("ZZ") != "ZZ" {
		t.Fatal("names")
	}
}

func TestGetViaDirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"ip": "1.2.3.4"})
	}))
	defer srv.Close()
	body, err := getVia(0, srv.URL)
	if err != nil || len(body) == 0 {
		t.Fatal(err)
	}
}

func TestQR(t *testing.T) {
	rows, err := QR("yartc://pair?url=https://192.168.1.10:8789")
	if err != nil || len(rows) < 21*21 {
		t.Fatal(err, len(rows))
	}
}

func TestWithSOCKSAuth(t *testing.T) {
	cfg, auth, err := withSOCKSAuth(`{"listen":"127.0.0.1:1088","pairing_key":"k"}`)
	if err != nil || auth == nil || !auth.Valid() {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(cfg), &m); err != nil {
		t.Fatal(err)
	}
	if m["socks_user"] != auth.User || m["socks_pass"] != auth.Pass || m["listen"] != "127.0.0.1:1088" {
		t.Fatal(cfg)
	}
	_, again, _ := withSOCKSAuth(`{}`)
	if again.Pass == auth.Pass {
		t.Fatal("credentials repeat")
	}
	if _, _, err := withSOCKSAuth(`not json`); err == nil {
		t.Fatal("accepted bad config")
	}
}

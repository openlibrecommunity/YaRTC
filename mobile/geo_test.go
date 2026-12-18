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

package mobile

import (
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
)

// GeoIP describes where the traffic leaves to the internet. When socksPort is
// above 0 the lookup goes through the tunnel's SOCKS5 proxy, so it shows the
// exit of the station, not the phone's own network.
//
// The answer is JSON: {"ip","country","countryCode","region","city","org"}.
// ipinfo.io is asked first and ipwho.is second; both are open APIs without a
// key, over HTTPS.
func GeoIP(socksPort int) (string, error) {
	var errs []error
	for _, lookup := range []func(int) (geo, error){ipinfo, ipwhois} {
		g, err := lookup(socksPort)
		if err == nil {
			out, _ := json.Marshal(g)
			return string(out), nil
		}
		errs = append(errs, err)
	}
	return "", errors.Join(errs...)
}

type geo struct {
	IP          string  `json:"ip"`
	Country     string  `json:"country"`
	CountryCode string  `json:"countryCode"`
	Region      string  `json:"region"`
	City        string  `json:"city"`
	Org         string  `json:"org"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
}

func (g geo) valid() bool { return net.ParseIP(g.IP) != nil && len(g.CountryCode) == 2 }

func ipinfo(socksPort int) (geo, error) {
	body, err := getVia(socksPort, "https://ipinfo.io/json")
	if err != nil {
		return geo{}, err
	}
	var r struct {
		IP, City, Region, Country, Org, Loc string
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return geo{}, err
	}
	g := geo{IP: r.IP, CountryCode: strings.ToUpper(r.Country), Region: r.Region, City: r.City, Org: stripAS(r.Org)}
	g.Country = countryName(g.CountryCode)
	if lat, lon, ok := strings.Cut(r.Loc, ","); ok {
		g.Lat, _ = strconv.ParseFloat(lat, 64)
		g.Lon, _ = strconv.ParseFloat(lon, 64)
	}
	if !g.valid() {
		return geo{}, errors.New("ipinfo.io: incomplete answer")
	}
	return g, nil
}

func ipwhois(socksPort int) (geo, error) {
	body, err := getVia(socksPort, "https://ipwho.is/?lang=ru")
	if err != nil {
		return geo{}, err
	}
	var r struct {
		Success     bool    `json:"success"`
		IP          string  `json:"ip"`
		Country     string  `json:"country"`
		CountryCode string  `json:"country_code"`
		Region      string  `json:"region"`
		City        string  `json:"city"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
		Connection  struct {
			Org string `json:"org"`
			ISP string `json:"isp"`
		} `json:"connection"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return geo{}, err
	}
	org := r.Connection.Org
	if org == "" {
		org = r.Connection.ISP
	}
	g := geo{IP: r.IP, Country: r.Country, CountryCode: strings.ToUpper(r.CountryCode), Region: r.Region, City: r.City, Org: org, Lat: r.Latitude, Lon: r.Longitude}
	if n := countryName(g.CountryCode); n != g.CountryCode {
		g.Country = n
	}
	if !r.Success || !g.valid() {
		return geo{}, errors.New("ipwho.is: incomplete answer")
	}
	return g, nil
}

// stripAS removes the "AS12345 " prefix ipinfo puts before the network name.
func stripAS(org string) string {
	if strings.HasPrefix(org, "AS") {
		if _, rest, ok := strings.Cut(org, " "); ok {
			return rest
		}
	}
	return org
}

// countryName gives the Russian name of the countries a station is likely to
// exit from; others keep their ISO code, which the app shows with a flag.
func countryName(code string) string {
	names := map[string]string{
		"RU": "Россия", "BY": "Беларусь", "KZ": "Казахстан", "UZ": "Узбекистан", "AM": "Армения",
		"GE": "Грузия", "AZ": "Азербайджан", "KG": "Киргизия", "TR": "Турция", "RS": "Сербия",
		"DE": "Германия", "NL": "Нидерланды", "FI": "Финляндия", "SE": "Швеция", "US": "США",
		"GB": "Великобритания", "FR": "Франция", "PL": "Польша", "LV": "Латвия", "LT": "Литва",
		"EE": "Эстония", "IL": "Израиль", "AE": "ОАЭ", "CY": "Кипр", "UA": "Украина",
	}
	if name, ok := names[code]; ok {
		return name
	}
	return code
}

// Package stationprobe identifies a Yandex speaker and finds the OAuth client
// its call service (ATS/SIP) accepts, over an already-open root shell (ADB or
// SSH). It turns the model-specific, manual setup behind issues #5 (SIP 401: no
// oauth-client found) and #6 (platform target hardcoded to bergamot) into one
// detection the installer can drive for any model.
//
// Detection reads /proc/device-tree and uname; the YAM platform is the
// `yandex,<name>` entry in the device tree's compatible list, and the build
// arch follows uname. OAuth discovery scans every known on-device location and
// parses the three shapes a client can take (a flat client, a station
// dashboard.json, and the Yandex quasar/quark config), skipping the built-in
// passport client that ATS/SIP rejects.
package stationprobe

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"yartc/internal/yandex"
)

// Runner is a root shell on the speaker. Both the installer's ADB and SSH
// remotes satisfy it. Run returns combined output; a non-zero exit is an error.
type Runner interface {
	Run(ctx context.Context, command string) (string, error)
}

// builtinClientID is the passport OAuth client baked into yartc-prepare. ATS/SIP
// rejects it (the 401 in issue #5), so OAuth discovery must never return it.
const builtinClientID = "c0ebe342af7d48fbbbfcf2d2eedb8f9e"

// tokenValue matches a 32-char OAuth client id or secret.
var tokenValue = regexp.MustCompile(`^[A-Za-z0-9]{32}$`)

// Platform is a YAM build target and how to build the station core for it.
type Platform struct {
	ID     string // YAM platform id (the `pack --platform` value)
	Label  string // default human label if the device tree gives none
	GOARCH string // Go build arch for the core binary
	GOARM  string // GOARM when GOARCH is "arm"; empty otherwise
	Triple string // musl target triple, for a YAM profile
}

// known maps a YAM platform id to its build settings. bergamot keeps the armv7
// core that ships today even though the SoC is 64-bit; the others follow uname.
// An unknown platform is still usable: Detect fills GOARCH/GOARM from uname.
var known = map[string]Platform{
	"bergamot":        {"bergamot", "Yandex Station Mini 3", "arm", "7", "arm-unknown-linux-musleabihf"},
	"cucumber":        {"cucumber", "Yandex Station Midi", "arm64", "", "aarch64-unknown-linux-musl"},
	"yandexmidi":      {"yandexmidi", "Yandex Station 2", "arm64", "", "aarch64-unknown-linux-musl"},
	"yandexstation_2": {"yandexstation_2", "Yandex Station Max", "arm64", "", "aarch64-unknown-linux-musl"},
}

// Detection is what Detect learned about the speaker.
type Detection struct {
	Platform   Platform // resolved target; GOARCH/GOARM always set
	Known      bool     // whether Platform came from the known table
	Compatible []string // /proc/device-tree/compatible entries
	DTID       string   // amlogic-dt-id, when present
	Model      string   // device-tree model string, the nicest label source
	Uname      string   // uname -m
}

// yandexCompatible pulls the platform name out of a `yandex,<name>` entry, e.g.
// "yandex,bergamot-evt1" -> "bergamot" (the -evtN board revision is dropped).
// The name may contain hyphens: retail Station 2 reports "yandex,station-midi".
var yandexCompatible = regexp.MustCompile(`^yandex,([a-z0-9_-]+?)(?:-evt[0-9]+)?$`)

// dtAlias maps a device-tree `yandex,<name>` to its YAM platform id when the two
// differ. Retail Yandex Station 2 reports "station-midi" in the device tree but
// packs as the "yandexmidi" platform (issue #6).
var dtAlias = map[string]string{
	"station-midi": "yandexmidi",
}

// Detect reads the speaker's identity over the shell and resolves a build
// target. It never fails on a missing file; fields it cannot read stay empty.
func Detect(ctx context.Context, r Runner) (Detection, error) {
	// One round trip: each line is "key\tvalue"; device-tree NULs become spaces.
	const script = `dt=/proc/device-tree
printf 'compatible\t'; tr '\0' '|' < "$dt/compatible" 2>/dev/null; echo
printf 'dtid\t'; { tr -d '\0' < "$dt/amlogic-dt-id" 2>/dev/null; }; echo
printf 'model\t'; { tr -d '\0' < "$dt/model" 2>/dev/null; }; echo
printf 'uname\t'; uname -m 2>/dev/null`
	out, err := r.Run(ctx, script)
	if err != nil {
		return Detection{}, fmt.Errorf("probe device: %w", err)
	}
	var d Detection
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(strings.TrimRight(line, "\r"), "\t")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch key {
		case "compatible":
			for _, c := range strings.Split(value, "|") {
				if c = strings.TrimSpace(c); c != "" {
					d.Compatible = append(d.Compatible, c)
				}
			}
		case "dtid":
			d.DTID = value
		case "model":
			d.Model = value
		case "uname":
			d.Uname = value
		}
	}
	d.resolvePlatform()
	return d, nil
}

// resolvePlatform picks the YAM target from the device tree and fills the build
// arch. A known platform keeps its table arch; anything else follows uname.
func (d *Detection) resolvePlatform() {
	name := ""
	for _, c := range d.Compatible {
		if m := yandexCompatible.FindStringSubmatch(c); m != nil {
			name = m[1]
			break
		}
	}
	if yam, ok := dtAlias[name]; ok {
		name = yam
	}
	if p, ok := known[name]; ok {
		d.Platform, d.Known = p, true
		return
	}
	// Unknown (or unreadable) platform: still build something sensible.
	p := Platform{ID: name, Label: d.Model}
	p.GOARCH, p.GOARM = archFromUname(d.Uname)
	d.Platform = p
}

// archFromUname maps a `uname -m` string to a Go build arch.
func archFromUname(m string) (goarch, goarm string) {
	switch normUname(m) {
	case "aarch64", "arm64", "armv8", "armv8l":
		return "arm64", ""
	case "armv7l", "armv7", "arm":
		return "arm", "7"
	case "x86_64", "amd64":
		return "amd64", ""
	case "i686", "i386", "x86":
		return "386", ""
	default:
		return "arm64", "" // most current speakers are 64-bit ARM
	}
}

func normUname(m string) string { return strings.ToLower(strings.TrimSpace(m)) }

// Lookup returns the build settings for a known YAM platform id.
func Lookup(id string) (Platform, bool) {
	p, ok := known[id]
	return p, ok
}

// KnownPlatforms returns every known platform, sorted by id. The installer
// prebuilds one station package per entry so it can serve any model it detects
// without a toolchain on the user's machine.
func KnownPlatforms() []Platform {
	out := make([]Platform, 0, len(known))
	for _, p := range known {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// BuildPlan is everything needed to build and pack the station for a speaker:
// the core's Go build arch, and the YAM profile describing the device (whose
// arch/triple follow uname, independent of the core's arch — bergamot ships an
// armv7 core on a 64-bit device, so the two differ).
type BuildPlan struct {
	Platform      string // YAM platform id (pack --platform, yam.yaml targets)
	Label         string // human label for the station
	CoreGOARCH    string // GOARCH for the station core binary
	CoreGOARM     string // GOARM when CoreGOARCH is "arm"
	ProfileArch   string // YAM profile arch (device arch, e.g. aarch64)
	ProfileTriple string // YAM profile target triple
}

// profileArchTriple maps a device uname to the YAM profile arch and triple.
func profileArchTriple(uname string) (arch, triple string) {
	switch normUname(uname) {
	case "aarch64", "arm64", "armv8", "armv8l":
		return "aarch64", "aarch64-unknown-linux-musl"
	case "armv7l", "armv7", "arm":
		return "armv7", "armv7-unknown-linux-musleabihf"
	case "x86_64", "amd64":
		return "x86_64", "x86_64-unknown-linux-musl"
	default:
		return "aarch64", "aarch64-unknown-linux-musl"
	}
}

// Plan derives a BuildPlan from a detection. The core arch comes from the
// platform table (a deliberate build choice) and falls back to uname; the
// profile always follows the device's real arch.
func (d Detection) Plan() BuildPlan {
	label := d.Platform.Label
	if label == "" {
		label = d.Model
	}
	arch, triple := profileArchTriple(d.Uname)
	return BuildPlan{
		Platform:      d.Platform.ID,
		Label:         label,
		CoreGOARCH:    d.Platform.GOARCH,
		CoreGOARM:     d.Platform.GOARM,
		ProfileArch:   arch,
		ProfileTriple: triple,
	}
}

// ProfileYAML is the YAM platform profile (deploy/station/platforms/<id>.yaml)
// for this plan. It matches the hand-written bergamot.yaml for that platform.
func (p BuildPlan) ProfileYAML() string {
	return fmt.Sprintf(`id: %s
arch: %s
triple: %s
paths:
  root: /data/yam
  etc: /data/yam/etc
  var: /data/yam/var
  run: /tmp/yam
`, p.Platform, p.ProfileArch, p.ProfileTriple)
}

// OAuthClient is a discovered client plus where it came from.
type OAuthClient struct {
	yandex.AppCredentials
	Source string // the on-device path it was read from
}

// oauthPaths are every known on-device location of a usable OAuth client, most
// specific first. The glob covers prior Alice-call and YaRTC installs; the
// quasar/quark configs are the stock Yandex client the station itself uses.
var oauthPaths = []string{
	"/data/yam/var/local.*/dashboard.json",
	"/system/vendor/quasar/quasar.cfg",
	"/data/quasar/quasar.cfg",
	"/data/quasar/quark.cfg",
	"/opt/quasar/quark.cfg",
	"/data/quasar/data/quasar.cfg",
}

// FindOAuthClient scans the speaker for an OAuth client ATS/SIP will accept,
// returning the first valid one. A missing file or a failed scan is not an
// error; only "nothing found anywhere" is. The secret is returned for use, not
// for display — callers must not print it.
func FindOAuthClient(ctx context.Context, r Runner, extra ...string) (OAuthClient, error) {
	paths := append(append([]string{}, oauthPaths...), extra...)
	// Emit each candidate as "PATH\n<base64 of contents>" so one round trip
	// carries several files and binary-ish configs survive the shell.
	var b strings.Builder
	b.WriteString("for f in")
	for _, p := range paths {
		b.WriteString(" " + p)
	}
	b.WriteString(`; do [ -f "$f" ] || continue; printf '@@%s\n' "$f"; base64 "$f" 2>/dev/null || openssl base64 -in "$f" 2>/dev/null; done`)
	out, err := r.Run(ctx, b.String())
	if err != nil {
		return OAuthClient{}, fmt.Errorf("scan for oauth client: %w", err)
	}
	for _, chunk := range splitChunks(out) {
		creds, ok := parseOAuth(chunk.data)
		if !ok {
			continue
		}
		return OAuthClient{AppCredentials: creds, Source: chunk.path}, nil
	}
	return OAuthClient{}, errors.New("no usable OAuth client on the speaker (looked in quasar.cfg, quark.cfg and prior installs' dashboard.json)")
}

type fileChunk struct {
	path string
	data []byte
}

// splitChunks turns the scan output ("@@path\n<base64>...") back into files.
func splitChunks(out string) []fileChunk {
	var chunks []fileChunk
	var cur *fileChunk
	var b strings.Builder
	flush := func() {
		if cur == nil {
			return
		}
		if data, err := decodeBase64(b.String()); err == nil {
			cur.data = data
			chunks = append(chunks, *cur)
		}
		cur, b = nil, strings.Builder{}
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if path, ok := strings.CutPrefix(line, "@@"); ok {
			flush()
			cur = &fileChunk{path: path}
			continue
		}
		if cur != nil {
			b.WriteString(strings.TrimSpace(line))
		}
	}
	flush()
	return chunks
}

// decodeBase64 accepts both standard and whitespace-laden base64.
func decodeBase64(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
}

// parseOAuth accepts the three client shapes and rejects the built-in client.
// Order: a flat {client_id, client_secret}; a station dashboard.json with an
// "oauth_client" object; the Yandex quasar/quark config, whose authd client is
// the one ATS/SIP needs.
func parseOAuth(raw []byte) (yandex.AppCredentials, bool) {
	if len(raw) == 0 || len(raw) > 1<<20 {
		return yandex.AppCredentials{}, false
	}
	var flat yandex.AppCredentials
	if json.Unmarshal(raw, &flat) == nil && valid(flat) {
		return flat, true
	}
	var doc struct {
		OAuthClient *yandex.AppCredentials `json:"oauth_client"`
		Authd       *struct {
			ClientID     string `json:"authTokenClientId"`
			ClientSecret string `json:"authTokenClientSecret"`
		} `json:"authd"`
	}
	if json.Unmarshal(raw, &doc) == nil {
		if c := doc.OAuthClient; c != nil && valid(*c) {
			return *c, true
		}
		if a := doc.Authd; a != nil {
			c := yandex.AppCredentials{ClientID: a.ClientID, ClientSecret: a.ClientSecret}
			if valid(c) {
				return c, true
			}
		}
	}
	return yandex.AppCredentials{}, false
}

// valid accepts a well-formed client that is not the built-in passport one.
func valid(c yandex.AppCredentials) bool {
	return c.ClientID != builtinClientID &&
		tokenValue.MatchString(c.ClientID) && tokenValue.MatchString(c.ClientSecret)
}

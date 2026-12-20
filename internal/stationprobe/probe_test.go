package stationprobe

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
)

// fakeRunner returns a canned output for the first command whose substring key
// it matches, so a test can stand in for a speaker shell.
type fakeRunner struct {
	detect string // output for the device-tree probe
	files  map[string]string // path -> contents, for the OAuth scan
}

func (f fakeRunner) Run(_ context.Context, command string) (string, error) {
	if strings.Contains(command, "device-tree") {
		return f.detect, nil
	}
	// The OAuth scan iterates the paths in the command; emit a chunk per file
	// present, exactly as the on-device shell would.
	var b strings.Builder
	for path, body := range f.files {
		if strings.Contains(command, path) {
			b.WriteString("@@" + path + "\n")
			b.WriteString(base64.StdEncoding.EncodeToString([]byte(body)) + "\n")
		}
	}
	return b.String(), nil
}

func detectOut(compatible, dtid, model, uname string) string {
	return "compatible\t" + compatible + "\n" +
		"dtid\t" + dtid + "\n" +
		"model\t" + model + "\n" +
		"uname\t" + uname + "\n"
}

func TestDetectKnownBergamot(t *testing.T) {
	r := fakeRunner{detect: detectOut("yandex,bergamot-evt1|yandex,bergamot|amlogic, axg",
		"axg_bergamot_evt1", "Yandex Bergamot EVT1", "aarch64")}
	d, err := Detect(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Known || d.Platform.ID != "bergamot" {
		t.Fatalf("platform = %q known=%v, want bergamot/true", d.Platform.ID, d.Known)
	}
	if d.Platform.GOARCH != "arm" || d.Platform.GOARM != "7" {
		t.Fatalf("core arch = %s/%s, want arm/7", d.Platform.GOARCH, d.Platform.GOARM)
	}
	p := d.Plan()
	if p.ProfileArch != "aarch64" || p.ProfileTriple != "aarch64-unknown-linux-musl" {
		t.Fatalf("profile = %s/%s, want aarch64 triple", p.ProfileArch, p.ProfileTriple)
	}
	if p.Label != "Yandex Station Mini 3" {
		t.Fatalf("label = %q", p.Label)
	}
}

func TestDetectStation2Midi(t *testing.T) {
	// Retail Station 2 reports the hyphenated "yandex,station-midi" in the device
	// tree, which must resolve to the "yandexmidi" YAM platform (issue #6).
	r := fakeRunner{detect: detectOut("yandex,station-midi|amlogic, axg",
		"axg_midi_default", "Yandex Station 2", "aarch64")}
	d, err := Detect(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Known || d.Platform.ID != "yandexmidi" {
		t.Fatalf("platform = %q known=%v, want yandexmidi/true", d.Platform.ID, d.Known)
	}
	if d.Platform.GOARCH != "arm64" {
		t.Fatalf("GOARCH = %q, want arm64", d.Platform.GOARCH)
	}
	if p := d.Plan(); p.Label != "Yandex Station 2" {
		t.Fatalf("label = %q, want Yandex Station 2", p.Label)
	}
}

func TestDetectUnknownFallsBackToUname(t *testing.T) {
	// A model not in the table still resolves to a buildable target (issue #6).
	r := fakeRunner{detect: detectOut("yandex,newspeaker|amlogic, axg", "", "Yandex New Speaker", "aarch64")}
	d, err := Detect(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if d.Known {
		t.Fatal("unknown platform reported as known")
	}
	if d.Platform.ID != "newspeaker" {
		t.Fatalf("platform id = %q, want newspeaker", d.Platform.ID)
	}
	if d.Platform.GOARCH != "arm64" {
		t.Fatalf("GOARCH = %q, want arm64 (from uname)", d.Platform.GOARCH)
	}
	if p := d.Plan(); p.Label != "Yandex New Speaker" {
		t.Fatalf("label = %q, want the model string", p.Label)
	}
}

func TestFindOAuthFromQuasar(t *testing.T) {
	const quasar = `{"authd":{"authTokenClientId":"d275e8816b50455bb89640981dd76e07",` +
		`"authTokenClientSecret":"abcdef0123456789abcdef0123456789"}}`
	r := fakeRunner{files: map[string]string{"/system/vendor/quasar/quasar.cfg": quasar}}
	c, err := FindOAuthClient(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if c.ClientID != "d275e8816b50455bb89640981dd76e07" {
		t.Fatalf("client id = %q", c.ClientID)
	}
	if c.Source != "/system/vendor/quasar/quasar.cfg" {
		t.Fatalf("source = %q", c.Source)
	}
}

func TestFindOAuthSkipsBuiltin(t *testing.T) {
	// A dashboard.json carrying only the built-in passport client is ignored;
	// ATS/SIP rejects it (issue #5), so it must not be returned.
	builtin := `{"oauth_client":{"client_id":"` + builtinClientID +
		`","client_secret":"abcdef0123456789abcdef0123456789"}}`
	good := `{"client_id":"d275e8816b50455bb89640981dd76e07","client_secret":"0123456789abcdef0123456789abcdef"}`
	r := fakeRunner{files: map[string]string{
		"/data/yam/var/local.*/dashboard.json": builtin,
		"/data/quasar/quark.cfg":               good,
	}}
	c, err := FindOAuthClient(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if c.ClientID == builtinClientID {
		t.Fatal("returned the built-in client ATS/SIP rejects")
	}
	if c.ClientID != "d275e8816b50455bb89640981dd76e07" {
		t.Fatalf("client id = %q, want the quark.cfg client", c.ClientID)
	}
}

func TestFindOAuthNoneFound(t *testing.T) {
	r := fakeRunner{files: map[string]string{"/system/vendor/quasar/quasar.cfg": `{"not":"a client"}`}}
	if _, err := FindOAuthClient(context.Background(), r); err == nil {
		t.Fatal("expected an error when no usable client is present")
	}
}

// Command yartc-gen is the station-setup generator's core, exercised on its
// own: it detects a connected speaker's model, build target and arch, and finds
// the OAuth client its call service accepts — the groundwork for a one-command
// install across models (issues #5 and #6). It prints what it found; it never
// prints the client secret.
//
// Usage:
//
//	yartc-gen [-adb path] [-s serial]
//
// It talks to the speaker over ADB (default). SSH is wired into the installer,
// which shares internal/stationprobe.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"yartc/internal/stationprobe"
)

func main() {
	adb := flag.String("adb", "adb", "path to adb")
	serial := flag.String("s", "", "adb device serial (default: the only device)")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	r := &adbRunner{adb: *adb, serial: *serial}
	if uid, err := r.Run(ctx, "id -u"); err != nil {
		fail("connect over adb: %v", err)
	} else if strings.TrimSpace(uid) != "0" {
		fail("need root on the speaker, got uid %s", strings.TrimSpace(uid))
	}

	det, err := stationprobe.Detect(ctx, r)
	if err != nil {
		fail("%v", err)
	}
	fmt.Println("Speaker")
	fmt.Printf("  model       %s\n", orDash(det.Model))
	fmt.Printf("  compatible  %s\n", orDash(strings.Join(det.Compatible, ", ")))
	fmt.Printf("  dt-id       %s\n", orDash(det.DTID))
	fmt.Printf("  uname -m    %s\n", orDash(det.Uname))
	fmt.Println("Build target")
	label := det.Platform.Label
	if label == "" {
		label = det.Model
	}
	fmt.Printf("  platform    %s%s\n", orDash(det.Platform.ID), knownNote(det.Known))
	fmt.Printf("  label       %s\n", orDash(label))
	fmt.Printf("  GOARCH      %s%s\n", orDash(det.Platform.GOARCH), goarmNote(det.Platform.GOARM))
	if det.Platform.Triple != "" {
		fmt.Printf("  triple      %s\n", det.Platform.Triple)
	}

	client, err := stationprobe.FindOAuthClient(ctx, r)
	fmt.Println("OAuth client (ATS/SIP)")
	if err != nil {
		fmt.Printf("  not found   %v\n", err)
		os.Exit(2)
	}
	fmt.Printf("  found at    %s\n", client.Source)
	fmt.Printf("  client_id   %s\n", client.ClientID)
	fmt.Printf("  secret      [%d chars, hidden]\n", len(client.ClientSecret))
}

func knownNote(known bool) string {
	if known {
		return " (known)"
	}
	return " (not in table — arch from uname)"
}

func goarmNote(goarm string) string {
	if goarm != "" {
		return " GOARM=" + goarm
	}
	return ""
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "yartc-gen: "+format+"\n", args...)
	os.Exit(1)
}

// adbRunner runs a root shell on the speaker over adb. It satisfies
// stationprobe.Runner.
type adbRunner struct{ adb, serial string }

func (a *adbRunner) Run(ctx context.Context, command string) (string, error) {
	args := []string{}
	if a.serial != "" {
		args = append(args, "-s", a.serial)
	}
	args = append(args, "shell", command)
	out, err := exec.CommandContext(ctx, a.adb, args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("adb shell: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

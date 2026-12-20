//go:build mage

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
	"yartc/internal/buildutil"
	"yartc/internal/stationprobe"
)

// Station builds the receiver that runs on the speaker.
type Station mg.Namespace

// stationBuild is a build target for the speaker core, derived from the device
// detection (internal/stationprobe). The defaults reproduce the Mini 3 build
// that ships today, so an unset environment behaves exactly as before.
type stationBuild struct {
	platform      string // YAM platform id (yam.yaml targets, pack --platform)
	label         string // human label baked into the package description
	goarch, goarm string // core cross-compile target
	profileArch   string // YAM profile arch (device arch)
	profileTriple string // YAM profile target triple
}

// stationTarget reads the build target from the environment. yartc-gen / the
// installer set these from the detected speaker; unset means Mini 3 (bergamot).
func stationTarget() stationBuild {
	b := stationBuild{
		platform:      env("YARTC_STATION_PLATFORM", "bergamot"),
		label:         env("YARTC_STATION_LABEL", "Yandex Station Mini 3"),
		goarch:        env("YARTC_STATION_GOARCH", "arm"),
		goarm:         env("YARTC_STATION_GOARM", "7"),
		profileArch:   env("YARTC_STATION_PROFILE_ARCH", "aarch64"),
		profileTriple: env("YARTC_STATION_PROFILE_TRIPLE", "aarch64-unknown-linux-musl"),
	}
	return b
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// coreName is the core binary file name for this target. The armv7 Mini 3 core
// keeps its historical name so existing references still resolve.
func (b stationBuild) coreName() string {
	if b.goarch == "arm" && b.goarm == "7" {
		return "yartc-station-armv7"
	}
	return "yartc-station-" + b.goarch
}

// Build cross-compiles the receiver core for the detected speaker (Mini 3 ARMv7
// by default).
func (Station) Build() error { return buildStationCore(stationTarget()) }

func buildStationCore(b stationBuild) error {
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	cenv := map[string]string{"GOOS": "linux", "GOARCH": b.goarch, "CGO_ENABLED": "0"}
	if b.goarch == "arm" {
		cenv["GOARM"] = b.goarm
	}
	return sh.RunWithV(cenv, "go", "build", "-tags", "station_only", "-trimpath", "-ldflags=-s -w",
		"-o", filepath.Join("dist", b.coreName()), "./cmd/yartc-exit")
}

// Package builds and packs the receiver with yam-publish for the detected
// platform. It stages deploy/station, rewriting yam.yaml's target and core path
// and writing the platform profile, so one template serves every model.
func (Station) Package() error {
	b := stationTarget()
	if err := buildStationCore(b); err != nil {
		return err
	}
	return packStation(b, stationPackage)
}

// PackageAll builds and packs the receiver for every known platform, writing
// dist/YARTC-station-<platform>.yampkg. The installer embeds all of them and
// picks the one matching the speaker it detects (issue #6), so it serves any
// model without a Go toolchain on the user's machine.
func (Station) PackageAll() error {
	for _, p := range stationprobe.KnownPlatforms() {
		b := platformBuild(p)
		if err := buildStationCore(b); err != nil {
			return err
		}
		out := filepath.Join("dist", "YARTC-station-"+b.platform+".yampkg")
		if err := packStation(b, out); err != nil {
			return err
		}
	}
	return nil
}

// platformBuild turns a known platform into a build target. The YAM profile is
// aarch64 for every current speaker (the SoC is 64-bit even on the armv7 Mini 3
// core), so packages prebuild without the device's uname.
func platformBuild(p stationprobe.Platform) stationBuild {
	return stationBuild{
		platform:      p.ID,
		label:         p.Label,
		goarch:        p.GOARCH,
		goarm:         p.GOARM,
		profileArch:   "aarch64",
		profileTriple: "aarch64-unknown-linux-musl",
	}
}

// packStation stages deploy/station for b and packs it into output.
func packStation(b stationBuild, output string) error {
	publisher, err := yamPublisher()
	if err != nil {
		return err
	}
	src := filepath.Join("deploy", "station")
	stage := filepath.Join("dist", "station-stage")
	if err := stageStation(src, stage, b); err != nil {
		return err
	}
	if err := sh.RunV(publisher, "pack", "--source", stage, "--platform", b.platform,
		"--profiles", filepath.Join(stage, "platforms"), "--output", output); err != nil {
		return err
	}
	return buildutil.WriteChecksum(output)
}

// stageStation copies the station template into stage and rewrites the parts
// that depend on the build target: yam.yaml (name/description/targets and the
// core binary path) and the platform profile.
func stageStation(src, stage string, b stationBuild) error {
	if err := os.RemoveAll(stage); err != nil {
		return err
	}
	if err := copyTree(src, stage); err != nil {
		return err
	}
	// Drop template profiles; write only the one for this platform.
	profiles := filepath.Join(stage, "platforms")
	if err := os.RemoveAll(profiles); err != nil {
		return err
	}
	if err := os.MkdirAll(profiles, 0755); err != nil {
		return err
	}
	profile := fmt.Sprintf(`id: %s
arch: %s
triple: %s
paths:
  root: /data/yam
  etc: /data/yam/etc
  var: /data/yam/var
  run: /tmp/yam
`, b.platform, b.profileArch, b.profileTriple)
	if err := os.WriteFile(filepath.Join(profiles, b.platform+".yaml"), []byte(profile), 0644); err != nil {
		return err
	}
	// The staged yam.yaml lives in dist/station-stage, so the core in dist is
	// one directory up.
	yaml := fmt.Sprintf(`name: local/yartc-station
version: 0.1.0
license: MIT
description: YARTC receiver for %s
targets: [%s]
files:
  bin/yartc-station: yartc-station
  bin/yartc-station-core: ../%s
  share/local.yartc-station/service.sh: service.sh
services:
  yartc-station:
    exec: [bin/yartc-station, start]
    restart: on-failure
    after: [network]
    oneshot: false
`, b.label, b.platform, b.coreName())
	return os.WriteFile(filepath.Join(stage, "yam.yaml"), []byte(yaml), 0644)
}

// copyTree copies a directory tree, preserving the regular files the station
// template is made of.
func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		return sh.Copy(target, path)
	})
}

// stationPackage is where Station.Package writes the package.
var stationPackage = filepath.Join("dist", "YARTC-station.yampkg")

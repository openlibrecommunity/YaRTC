//go:build mage

package main

import (
	"os"
	"path/filepath"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
	"yartc/internal/buildutil"
)

// Station builds the receiver that runs on the speaker.
type Station mg.Namespace

// Build cross-compiles the Mini 3 receiver for Linux ARMv7.
func (Station) Build() error {
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	return sh.RunWithV(map[string]string{
		"GOOS": "linux", "GOARCH": "arm", "GOARM": "7", "CGO_ENABLED": "0",
	}, "go", "build", "-tags", "station_only", "-trimpath", "-ldflags=-s -w",
		"-o", filepath.Join("dist", "yartc-station-armv7"), "./cmd/yartc-station")
}

// Package builds and packs the receiver with yam-publish.
func (Station) Package() error {
	mg.Deps(Station.Build)
	publisher, err := yamPublisher()
	if err != nil {
		return err
	}
	yam := filepath.Join("packaging", "yam")
	if err := sh.RunV(publisher, "pack", "--source", yam, "--platform", "bergamot",
		"--profiles", filepath.Join(yam, "platforms"), "--output", stationPackage); err != nil {
		return err
	}
	return buildutil.WriteChecksum(stationPackage)
}

// stationPackage is where Station.Package writes the package.
var stationPackage = filepath.Join("dist", "YARTC-station.yampkg")

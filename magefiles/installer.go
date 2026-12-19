//go:build mage

package main

import (
	"os"
	"path/filepath"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
	"yartc/internal/buildutil"
)

// Installer builds the interactive installer.
type Installer mg.Namespace

// installerDir holds the installer sources; its bundle directory is filled
// for each target and embedded with the "bundle" build tag.
var installerDir = filepath.Join("cmd", "yartc-installer")

// Build makes self-contained installers for Windows and Linux. Each one embeds
// the station package, the server packages and the helper programs, so it needs neither Go nor the
// repository.
func (Installer) Build() error {
	mg.Deps(Station.Package, Vds.Package)
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	// The license of the font embedded in the Windows binary travels with it.
	if err := sh.Copy(filepath.Join("dist", "JetBrainsMono-OFL.txt"), filepath.Join(installerDir, "fonts", "OFL.txt")); err != nil {
		return err
	}
	bundle := filepath.Join(installerDir, "bundle")
	defer os.RemoveAll(bundle)
	for _, target := range []struct{ os, arch, suffix string }{
		{"windows", "amd64", ".exe"},
		{"linux", "amd64", ""},
		{"linux", "arm64", ""},
	} {
		if err := buildInstaller(bundle, target.os, target.arch, target.suffix); err != nil {
			return err
		}
	}
	return nil
}

func buildInstaller(bundle, goos, goarch, suffix string) error {
	if err := os.RemoveAll(bundle); err != nil {
		return err
	}
	if err := os.MkdirAll(bundle, 0755); err != nil {
		return err
	}
	if err := sh.Copy(filepath.Join(bundle, filepath.Base(stationPackage)), stationPackage); err != nil {
		return err
	}
	for _, arch := range vdsArches {
		name := "YARTC-vds-linux-" + arch + ".tar.gz"
		if err := sh.Copy(filepath.Join(bundle, name), filepath.Join("dist", name)); err != nil {
			return err
		}
	}
	env := map[string]string{"GOOS": goos, "GOARCH": goarch, "CGO_ENABLED": "0"}
	compile := func(out string, args ...string) error {
		args = append([]string{"build", "-trimpath", "-ldflags=-s -w", "-o", out}, args...)
		return sh.RunWithV(env, "go", args...)
	}
	if err := compile(filepath.Join(bundle, "yartc-prepare"+suffix), "./cmd/yartc-prepare"); err != nil {
		return err
	}
	if err := compile(filepath.Join(bundle, "yartc-cloud"+suffix), "./cmd/yartc-cloud"); err != nil {
		return err
	}
	out := filepath.Join("dist", "YARTC-installer-"+goos+"-"+goarch+suffix)
	if err := compile(out, "-tags", "bundle", "./"+filepath.ToSlash(installerDir)); err != nil {
		return err
	}
	return buildutil.WriteChecksum(out)
}

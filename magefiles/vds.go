//go:build mage

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"time"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
	"yartc/internal/buildutil"
)

// Vds builds the receiver for a Linux server (VDS) instead of a speaker.
type Vds mg.Namespace

// vdsArches are the server architectures there are packages for.
var vdsArches = []string{"amd64", "arm64"}

// Build cross-compiles the receiver for Linux amd64 and arm64.
func (Vds) Build() error {
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	for _, arch := range vdsArches {
		if err := sh.RunWithV(map[string]string{"GOOS": "linux", "GOARCH": arch, "CGO_ENABLED": "0"},
			"go", "build", "-tags", "station_only", "-trimpath", "-ldflags=-s -w",
			"-o", vdsBinary(arch), "./cmd/yartc-exit"); err != nil {
			return err
		}
	}
	return nil
}

// Package makes dist/YARTC-vds-linux-<arch>.tar.gz: the receiver, its
// systemd unit, the yartc-exit command and install.sh.
func (Vds) Package() error {
	mg.Deps(Vds.Build)
	for _, arch := range vdsArches {
		out := filepath.Join("dist", "YARTC-vds-linux-"+arch+".tar.gz")
		if err := writeVDSArchive(out, "YARTC-vds-linux-"+arch, []archiveFile{
			{"yartc-exit-core", vdsBinary(arch), 0755, false},
			{"yartc-exit", filepath.Join("deploy", "vds", "yartc-exit"), 0755, true},
			{"install.sh", filepath.Join("deploy", "vds", "install.sh"), 0755, true},
			{"yartc-exit.service", filepath.Join("deploy", "vds", "yartc-exit.service"), 0644, true},
		}); err != nil {
			return err
		}
		if err := buildutil.WriteChecksum(out); err != nil {
			return err
		}
	}
	return nil
}

func vdsBinary(arch string) string { return filepath.Join("dist", "yartc-exit-linux-"+arch) }

type archiveFile struct {
	name, path string
	mode       int64
	text       bool // scripts and the unit: LF line ends
}

// writeVDSArchive packs files under dir/ with fixed modes, owners and times,
// so the archive does not depend on the build host. Scripts get LF line ends
// even when the checkout has CRLF.
func writeVDSArchive(out, dir string, files []archiveFile) error {
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	stamp := time.Unix(0, 0)
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: dir + "/", Mode: 0755, ModTime: stamp, Format: tar.FormatPAX}); err != nil {
		return err
	}
	for _, file := range files {
		b, err := os.ReadFile(file.path)
		if err != nil {
			return err
		}
		if file.text {
			b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
		}
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: dir + "/" + file.name, Mode: file.mode, Size: int64(len(b)), ModTime: stamp, Format: tar.FormatPAX}); err != nil {
			return err
		}
		if _, err := tw.Write(b); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	return f.Close()
}

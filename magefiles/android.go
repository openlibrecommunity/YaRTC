//go:build mage

package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
	"yartc/internal/buildutil"
)

// Android builds the phone client.
type Android mg.Namespace

// androidDir holds the client sources, manifest and resources.
var androidDir = filepath.Join("clients", "android")

// Build creates a debug-signed Android arm64 APK.
func (Android) Build() error {
	sdk := os.Getenv("ANDROID_HOME")
	if sdk == "" {
		sdk = os.Getenv("ANDROID_SDK_ROOT")
	}
	kotlin, zxing, private := os.Getenv("KOTLIN_HOME"), os.Getenv("ZXING_JAR"), os.Getenv("YARTC_SIGNING_DIR")
	if sdk == "" || kotlin == "" || zxing == "" || private == "" {
		return errors.New("set ANDROID_HOME, KOTLIN_HOME, ZXING_JAR and YARTC_SIGNING_DIR")
	}
	out := os.Getenv("YARTC_APK")
	if out == "" {
		out = filepath.Join("dist", "YARTC-android-arm64.apk")
	}
	if err := os.MkdirAll(filepath.Dir(out), 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(private, 0700); err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "yartc-android-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	tools := filepath.Join(sdk, "build-tools", "34.0.0")
	platform := filepath.Join(sdk, "platforms", "android-34", "android.jar")
	java, keytool := executable("java"), executable("keytool")
	if home := os.Getenv("JAVA_HOME"); home != "" {
		java = filepath.Join(home, "bin", java)
		keytool = filepath.Join(home, "bin", keytool)
	}
	core := filepath.Join(work, "libyartc.so")
	if err := sh.RunWithV(map[string]string{
		"GOOS": "android", "GOARCH": "arm64", "CGO_ENABLED": "0",
	}, "go", "build", "-trimpath", "-ldflags=-checklinkname=0 -s -w", "-o", core, "./cmd/yartc-android"); err != nil {
		return err
	}
	classes, dex := filepath.Join(work, "classes"), filepath.Join(work, "dex")
	for _, dir := range []string{classes, dex} {
		if err := os.Mkdir(dir, 0755); err != nil {
			return err
		}
	}
	stdlib := filepath.Join(kotlin, "lib", "kotlin-stdlib.jar")
	annotations := filepath.Join(kotlin, "lib", "annotations-13.0.jar")
	args := []string{"-cp", filepath.Join(kotlin, "lib") + string(os.PathSeparator) + "*",
		"org.jetbrains.kotlin.cli.jvm.K2JVMCompiler", "-no-stdlib", "-no-reflect", "-classpath",
		strings.Join([]string{platform, stdlib, zxing}, string(os.PathListSeparator)),
		"-jvm-target", "1.8", "-Xlambdas=class", "-Xsam-conversions=class", "-d", classes}
	if err := walkFiles(filepath.Join(androidDir, "src"), ".kt", func(path string) error {
		args = append(args, path)
		return nil
	}); err != nil {
		return err
	}
	if err := sh.RunV(java, args...); err != nil {
		return err
	}
	classjar := filepath.Join(work, "classes.jar")
	if err := writeZIP(classjar, func(w *zip.Writer) error {
		return walkFiles(classes, ".class", func(path string) error {
			name, err := filepath.Rel(classes, path)
			if err != nil {
				return err
			}
			return addFile(w, filepath.ToSlash(name), path, zip.Deflate)
		})
	}); err != nil {
		return err
	}
	if err := sh.RunV(java, "-Xmx768m", "-cp", filepath.Join(tools, "lib", "d8.jar"), "com.android.tools.r8.R8",
		"--release", "--min-api", "29", "--lib", platform, "--pg-conf", filepath.Join(androidDir, "r8.pro"), "--output", dex,
		classjar, stdlib, annotations, zxing); err != nil {
		return err
	}

	aapt := filepath.Join(tools, executable("aapt2"))
	resources := filepath.Join(work, "resources.zip")
	if err := sh.RunV(aapt, "compile", "--dir", filepath.Join(androidDir, "res"), "-o", resources); err != nil {
		return err
	}
	manifest := filepath.Join(work, "manifest.apk")
	if err := sh.RunV(aapt, "link", "-I", platform, "--manifest", filepath.Join(androidDir, "AndroidManifest.xml"),
		"--min-sdk-version", "29", "--target-sdk-version", "34", "-o", manifest, resources); err != nil {
		return err
	}
	unsigned := filepath.Join(work, "unsigned.apk")
	if err := assembleAPK(unsigned, manifest, dex, core); err != nil {
		return err
	}
	aligned := filepath.Join(work, "aligned.apk")
	if err := sh.RunV(filepath.Join(tools, executable("zipalign")), "-f", "-p", "4", unsigned, aligned); err != nil {
		return err
	}
	key := filepath.Join(private, "android-debug.keystore")
	if _, err := os.Stat(key); errors.Is(err, os.ErrNotExist) {
		if err := sh.RunV(keytool, "-genkeypair", "-keystore", key, "-storepass", "android", "-keypass", "android",
			"-alias", "androiddebugkey", "-dname", "CN=YARTC Debug", "-validity", "3650", "-keyalg", "RSA", "-keysize", "2048"); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	signer := filepath.Join(tools, "lib", "apksigner.jar")
	if err := sh.RunV(java, "-jar", signer, "sign", "--ks", key, "--ks-pass", "pass:android",
		"--key-pass", "pass:android", "--out", out, aligned); err != nil {
		return err
	}
	if err := sh.RunV(java, "-jar", signer, "verify", "--verbose", out); err != nil {
		return err
	}
	return buildutil.WriteChecksum(out)
}

func executable(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func walkFiles(root, ext string, add func(string) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == ext {
			return add(path)
		}
		return err
	})
}

func writeZIP(path string, populate func(*zip.Writer) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	return errors.Join(populate(w), w.Close(), f.Close())
}

func addFile(w *zip.Writer, name, path string, method uint16) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return addEntry(w, name, f, method)
}

func addEntry(w *zip.Writer, name string, src io.Reader, method uint16) error {
	entry, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: method})
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, src)
	return err
}

func assembleAPK(out, manifest, dex, core string) error {
	src, err := zip.OpenReader(manifest)
	if err != nil {
		return fmt.Errorf("open linked APK: %w", err)
	}
	defer src.Close()
	return writeZIP(out, func(w *zip.Writer) error {
		for _, entry := range src.File {
			if err := w.Copy(entry); err != nil {
				return err
			}
		}
		if err := walkFiles(dex, ".dex", func(path string) error {
			return addFile(w, filepath.Base(path), path, zip.Deflate)
		}); err != nil {
			return err
		}
		return addFile(w, "lib/arm64-v8a/libyartc.so", core, zip.Store)
	})
}

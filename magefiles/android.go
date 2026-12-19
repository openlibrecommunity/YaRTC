//go:build mage

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
	"yartc/internal/buildutil"
)

// Android builds the phone client: a Flutter app over the Go core in apps/android/core.
type Android mg.Namespace

// appDir is the Flutter project.
var appDir = filepath.Join("apps", "android")

// Core binds the Go core (apps/android/core) into the AAR the app links against. It
// needs ANDROID_HOME and an NDK (ANDROID_NDK_HOME or the newest one in the SDK).
func (Android) Core() error {
	sdk, ndk, err := androidSDK()
	if err != nil {
		return err
	}
	// gomobile runs gobind from PATH; both come from go.mod's tool directives.
	bin, err := filepath.Abs(filepath.Join(".cache", "bin"))
	if err != nil {
		return err
	}
	for _, tool := range []string{"gomobile", "gobind"} {
		if err := sh.Run("go", "build", "-o", filepath.Join(bin, executable(tool)), "golang.org/x/mobile/cmd/"+tool); err != nil {
			return err
		}
	}
	out := filepath.Join(appDir, "android", "app", "libs", "yartc-core.aar")
	if err := os.MkdirAll(filepath.Dir(out), 0755); err != nil {
		return err
	}
	env := map[string]string{
		"ANDROID_HOME": sdk, "ANDROID_NDK_HOME": ndk,
		"PATH": bin + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
	return sh.RunWithV(env, filepath.Join(bin, executable("gomobile")), "bind",
		"-target=android/arm64", "-androidapi", "29", "-javapkg=cc.schizoware.alicertc.core",
		"-trimpath", "-ldflags=-checklinkname=0 -s -w", "-o", out, "./apps/android/core")
}

// Build creates the release APK for arm64 in dist. It is signed with
// android-debug.keystore from YARTC_SIGNING_DIR (default private/signing),
// which is created on first use; keep it to update installed apps in place.
func (Android) Build() error {
	mg.Deps(Android.Core)
	signing := os.Getenv("YARTC_SIGNING_DIR")
	if signing == "" {
		signing = filepath.Join("private", "signing")
	}
	signing, err := filepath.Abs(signing)
	if err != nil {
		return err
	}
	if err := ensureKeystore(signing); err != nil {
		return err
	}
	sdk, ndk, err := androidSDK()
	if err != nil {
		return err
	}
	flutter := executable("flutter")
	if runtime.GOOS == "windows" {
		flutter = "flutter.bat"
	}
	build := exec.Command(flutter, "build", "apk", "--release", "--target-platform", "android-arm64")
	build.Dir = appDir
	build.Env = append(os.Environ(), "YARTC_SIGNING_DIR="+signing, "ANDROID_HOME="+sdk, "ANDROID_NDK_VERSION="+filepath.Base(ndk))
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("flutter build apk: %w", err)
	}
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	out := filepath.Join("dist", "YARTC-android-arm64.apk")
	if err := sh.Copy(out, filepath.Join(appDir, "build", "app", "outputs", "flutter-apk", "app-release.apk")); err != nil {
		return err
	}
	return buildutil.WriteChecksum(out)
}

// androidSDK finds the SDK (ANDROID_HOME) and the NDK (ANDROID_NDK_HOME, or the
// newest one installed in the SDK).
func androidSDK() (sdk, ndk string, err error) {
	sdk = os.Getenv("ANDROID_HOME")
	if sdk == "" {
		sdk = os.Getenv("ANDROID_SDK_ROOT")
	}
	if sdk == "" {
		return "", "", errors.New("set ANDROID_HOME to the Android SDK")
	}
	ndk = os.Getenv("ANDROID_NDK_HOME")
	if ndk == "" {
		versions, _ := filepath.Glob(filepath.Join(sdk, "ndk", "*"))
		if len(versions) == 0 {
			return "", "", errors.New("no NDK: install one with sdkmanager \"ndk;<version>\" or set ANDROID_NDK_HOME")
		}
		sort.Strings(versions)
		ndk = versions[len(versions)-1]
	}
	return sdk, ndk, nil
}

func ensureKeystore(dir string) error {
	key := filepath.Join(dir, "android-debug.keystore")
	if _, err := os.Stat(key); err == nil || !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	keytool := executable("keytool")
	if home := os.Getenv("JAVA_HOME"); home != "" {
		keytool = filepath.Join(home, "bin", keytool)
	}
	return sh.RunV(keytool, "-genkeypair", "-keystore", key, "-storepass", "android", "-keypass", "android",
		"-alias", "androiddebugkey", "-dname", "CN=YARTC Debug", "-validity", "3650", "-keyalg", "RSA", "-keysize", "2048")
}

func executable(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

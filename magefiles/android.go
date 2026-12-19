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

// androidABI is what the APK is built for. YARTC_ANDROID_ABI=x86_64 builds for the
// emulator on a PC; the default is arm64 for phones.
type androidABI struct{ gomobile, flutter, gradle, name string }

func targetABI() (androidABI, error) {
	switch abi := os.Getenv("YARTC_ANDROID_ABI"); abi {
	case "", "arm64", "arm64-v8a":
		return androidABI{"android/arm64", "android-arm64", "arm64-v8a", "arm64"}, nil
	case "x86_64", "amd64", "x64":
		return androidABI{"android/amd64", "android-x64", "x86_64", "x86_64"}, nil
	default:
		return androidABI{}, fmt.Errorf("YARTC_ANDROID_ABI=%q: want arm64 or x86_64", abi)
	}
}

// Core binds the Go core (apps/android/core) into the AAR the app links against. It
// needs ANDROID_HOME and an NDK (ANDROID_NDK_HOME or the newest one in the SDK).
func (Android) Core() error {
	abi, err := targetABI()
	if err != nil {
		return err
	}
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
		"-target="+abi.gomobile, "-androidapi", "29", "-javapkg=cc.schizoware.alicertc.core",
		"-trimpath", "-ldflags=-checklinkname=0 -s -w", "-o", out, "./apps/android/core")
}

// Build creates the release APK in dist (arm64 unless YARTC_ANDROID_ABI says
// otherwise). It is signed with android-debug.keystore from YARTC_SIGNING_DIR
// (default private/signing), which is created on first use; keep it to update
// installed apps in place.
func (Android) Build() error {
	mg.Deps(Android.Core)
	abi, abiErr := targetABI()
	if abiErr != nil {
		return abiErr
	}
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
	build := exec.Command(flutter, "build", "apk", "--release", "--target-platform", abi.flutter)
	build.Dir = appDir
	build.Env = append(os.Environ(), "YARTC_SIGNING_DIR="+signing, "ANDROID_HOME="+sdk,
		"ANDROID_NDK_VERSION="+filepath.Base(ndk), "YARTC_ANDROID_ABI="+abi.gradle)
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("flutter build apk: %w", err)
	}
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	out := filepath.Join("dist", "YARTC-android-"+abi.name+".apk")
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

<div align="center">

# YARTC

android VPN that sends traffic through a Yandex call to a Station Mini 3.

<a href="https://count.owenewans.org/uzbekAI/YaRTC?theme=moebooru-h&notitle"><img src="https://count.owenewans.org/uzbekAI/YaRTC?theme=moebooru-h&notitle" alt="repository views"></a>

`go` `kotlin` `android` `bergamot`

</div>

## install

### station mini 3

The speaker needs yam and root access. On your PC, install Go 1.27.3+ and put `yam-publish` on `PATH`. From the repo root:

```sh
go tool mage -d station package
```

Copy `station/dist/YARTC-station-bergamot.yampkg` to the speaker. For the first install, also copy two private JSON files to the speaker:

- `exit.json`: `sip` (`login`, `token`, `terminal_id`) and `pairing_key`.
- `dashboard-setup.json`: `owner_login` (the owner's ATS login), `oauth_client` (`client_id`, `client_secret`), `phone_profile` (`cloud`, `pairing_key`) and `outbound` (`{"mode":"direct"}`).

Use the same key in both files (`openssl rand -base64 32`). The package does not come with Yandex credentials or a Cloud API profile.

On the speaker, run as root from the directory with the package:

```sh
/data/yam/bin/yam-run install --yes YARTC-station-bergamot.yampkg
/data/yam/bin/yartc-station setup /private/dashboard-setup.json /private/exit.json
/data/yam/bin/yartc-station enable
```

### android

Android 10+ on arm64. To build, use Go 1.27.3+, JDK 21, SDK Platform 34, Build Tools 34.0.0, Kotlin 2.4.21 and ZXing Core 3.5.3. Set these paths and run from the repo root:

```sh
export ANDROID_HOME=/path/to/android-sdk
export KOTLIN_HOME=/path/to/kotlinc
export ZXING_JAR=/path/to/core-3.5.3.jar
export YARTC_SIGNING_DIR=/path/to/private/signing
go tool mage -d phone/android build
adb install -r phone/android/dist/YARTC-android-arm64.apk
```

Enable USB debugging for `adb`. Keep the signing directory for future updates.

## usage

Open `https://<station-ip>:8789/`. The panel password is in `/data/yam/var/local.yartc-station/admin-password.txt`. Check the browser's certificate fingerprint against `tls.crt` in the same directory before entering it.

Enable VPN calls in settings and pick direct, SOCKS5 or HTTP CONNECT. Scan the QR code or paste the link into YARTC. Sign in with the speaker owner's Yandex account, finish pairing and start the VPN. If the QR expires, generate a new one.

Turn off VPN calls in the panel to restore ordinary calls to the speaker.

## license

[MIT](license)

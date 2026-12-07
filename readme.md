<div align="center">

# YARTC

VPN over a Yandex Station.

<a href="https://count.owenewans.org/openlibrecommunity/YaRTC?theme=moebooru-h&notitle"><img src="https://count.owenewans.org/openlibrecommunity/YaRTC?theme=moebooru-h&notitle" alt="repository views"></a>

`go` `kotlin` `android` `bergamot`

</div>

## install

### station mini 3

```sh
go tool mage -d station package
```

The `package` target downloads `yam-publish` from [YAM 0.2.5](https://github.com/nyakokitsu/yam/releases/tag/yam-v0.2.5) for the build host and verifies its SHA-256 checksum. Set `YAM_PUBLISH` to use a local executable instead.

Copy station/dist/YARTC-station-bergamot.yampkg to the speaker, also copy exit.json and dashboard-setup.json files to the speaker.

Run as root from the directory with the package:

```sh
/data/yam/bin/yam-run install --yes YARTC-station-bergamot.yampkg
/data/yam/bin/yartc-station setup /private/dashboard-setup.json /private/exit.json
/data/yam/bin/yartc-station enable
```

### android

Android 10+ on arm64, use Go 1.27.3+, JDK 21, SDK Platform 34, Build Tools 34.0.0, Kotlin 2.4.21, ZXing Core 3.5.3:

```sh
export ANDROID_HOME=/path/to/android-sdk
export KOTLIN_HOME=/path/to/kotlinc
export ZXING_JAR=/path/to/core-3.5.3.jar
export YARTC_SIGNING_DIR=/path/to/private/signing
go tool mage -d phone/android build
adb install -r phone/android/dist/YARTC-android-arm64.apk
```

Pull or push `cloud.json` over ADB through the Android app:

```sh
go run ./phone/cmd/yartc-cloud pull --out cloud.json
go run ./phone/cmd/yartc-cloud push cloud.json
```

## usage

Open `https://<station-ip>:8789/`
Password is in `/data/yam/var/local.yartc-station/admin-password.txt`

Enable VPN calls in settings and pick direct, SOCKS5 or HTTP CONNECT. Scan the QR code or paste the link into YARTC. Sign in with the speaker owner's Yandex account. finish pairing and start the VPN. If the QR expires, generate a new one. Turn off VPN calls in the panel to restore ordinary calls to the speaker.

## license

[MIT](license)

<div align="center">

<img src="docs/logo.jpg" alt="logo" width="300">

VPN over a Yandex Station.

<a href="https://count.owenewans.org/openlibrecommunity/YaRTC?theme=moebooru-h&notitle"><img src="https://count.owenewans.org/openlibrecommunity/YaRTC?theme=moebooru&notitle" alt="repository views"></a>

`go` `flutter` `android`

</div>

## install

The interactive installer does everything below, over ADB or SSH. It is a full-screen terminal UI (arrows, Enter, PgUp/PgDn for the log, Ctrl+C to quit) that runs in whatever terminal starts it; on the classic Windows console it switches to UTF-8 and loads the bundled JetBrains Mono for the session, and falls back to ASCII glyphs if the font cannot be loaded. Take `YARTC-installer-*` from the releases (no Go needed), or run it from the repository:

```sh
go run ./cmd/yartc-installer -station 192.168.1.10:5555
go tool mage installer:build   # self-contained Windows and Linux binaries in dist
```

It keeps account tokens in `private/` inside the current directory. Manual installation:

```sh
go tool mage station:package
```

The `package` target downloads `yam-publish` from [YAM 0.2.5](https://github.com/nyakokitsu/yam/releases/tag/yam-v0.2.5) for the build host and verifies its SHA-256 checksum. Set `YAM_PUBLISH` to use a local executable instead.

Generate `dashboard-setup.json` and `exit.json` (uses built-in anonymized cloud template by default, or pass `-cloud cloud.json`):

```sh
go run ./cmd/yartc-prepare -out private -oauth-client oauth-client.json
```

Copy dist/YARTC-station.yampkg to the speaker, also copy exit.json and dashboard-setup.json files to the speaker.

Run as root from the directory with the package:

```sh
/data/yam/bin/yam-run install --yes YARTC-station.yampkg
/data/yam/bin/yartc-station setup /private/dashboard-setup.json /private/exit.json
/data/yam/bin/yartc-station enable
```

### server (VDS)

The receiver also runs on a Linux server with systemd (amd64 or arm64), for example a VDS. Choose "Свой сервер" in the installer, or by hand:

```sh
go tool mage vds:package    # dist/YARTC-vds-linux-{amd64,arm64}.tar.gz
```

On the server, as root:

```sh
tar xzf YARTC-vds-linux-amd64.tar.gz && ./YARTC-vds-linux-amd64/install.sh
yartc-exit setup dashboard-setup.json exit.json
yartc-exit cloud cloud.json
yartc-exit enable
yartc-exit pair <public-ip>:8789
```

`yartc-exit` has the same subcommands as `yartc-station` below, and `logs` reads the journal. The service runs as the `yartc` user without capabilities and keeps its data in `/var/lib/yartc-exit`; `install.sh --remove` takes the program away, `--purge` the data too. Open TCP 8789 for the app; the media port is random and opened by the outgoing packets of the call.

Things to know:

- The app still asks Alice to call a speaker by its name, so the account needs a real speaker. That such a call reaches a receiver on a server instead of the speaker is not confirmed yet.
- Traffic leaves from the server's IP. Many sites treat data-centre addresses with suspicion, and Yandex may refuse calls from some of them (registration 403).
- The dashboard on 8789 is reachable from the internet. It is protected by the pinned certificate, a password and short pairing codes, but keep the password strong.

### android

The client is a Flutter app (Material 3) over a Go core: the call and the tunnel run in the app process, bound with gomobile from [apps/android/core](apps/android/core). Android 10+ on arm64. Build with Go 1.27.3+, JDK 21, Flutter 3.50+, Android SDK Platform 36 and an NDK:

```sh
export ANDROID_HOME=/path/to/android-sdk          # with ndk/<version> inside, or set ANDROID_NDK_HOME
export YARTC_SIGNING_DIR=/path/to/private/signing  # optional, default private/signing
go tool mage android:build                         # gomobile bind, then flutter build apk
adb install -r dist/YARTC-android-arm64.apk
```

Keep the keystore in `YARTC_SIGNING_DIR`: installed apps only update in place from APKs signed with the same key. `go tool mage android:core` rebuilds only the Go AAR, for working on the app with `flutter run` in [apps/android](apps/android).

While connected, the notification shows the state, the exit country and city with its flag, the exit IP and its network, and a Disconnect button. The location is looked up through the tunnel itself, from ipinfo.io or, if that fails, ipwho.is; both are open APIs with no key. The **YaRTC** Quick Settings tile shows the same state and location and toggles the connection; add it from the shade's edit menu.

In VPN mode the local SOCKS5 port asks for a username and password that the core generates for each session and keeps in memory, so apps left outside the VPN cannot use the tunnel through 127.0.0.1. In PROXY mode the port is open to every app on the phone, by design. The ADB bridge for `yartc-cloud` only answers `adb shell`, which holds `android.permission.DUMP`. The copy of `cloud.json` on external storage is written only when you pull, and deleted right after.

Pull or push `cloud.json` over ADB through the Android app:

```sh
go run ./cmd/yartc-cloud pull --out cloud.json
go run ./cmd/yartc-cloud push cloud.json
```

## layout

```text
cmd/
  yartc-exit/        receiver: answers the call and lets the traffic out
  yartc-prepare/     generates dashboard-setup.json and exit.json
  yartc-installer/   interactive installer (ADB or SSH)
  yartc-cloud/       pulls and pushes cloud.json through the Android app
internal/            shared Go packages (SIP, media, proxy, dashboard, ...)
apps/android/        Flutter app and its Android host
  core/              Go core of the app (gomobile)
deploy/station/      YAM package for the speaker
tools/mapdata/       scripts that pack the map assets of the app
magefiles/           build targets: go tool mage -l
docs/                images used by this readme
dist/                build output (not tracked)
```

## verified on

- bergamot (mini 3)
- tulip (mini 1)

## usage

Manage the station directly via CLI on the speaker:

```sh
/data/yam/bin/yartc-station status
/data/yam/bin/yartc-station vpn on
/data/yam/bin/yartc-station vpn off
/data/yam/bin/yartc-station outbound direct
/data/yam/bin/yartc-station outbound socks5 <host:port> [user] [password]
/data/yam/bin/yartc-station outbound http <host:port> [user] [password]
/data/yam/bin/yartc-station label "Mini 3"
/data/yam/bin/yartc-station pair [station-ip:8789]
/data/yam/bin/yartc-station cloud /path/to/cloud.json
/data/yam/bin/yartc-station password <new-password>
/data/yam/bin/yartc-station logs
```

## license

[MIT](license)

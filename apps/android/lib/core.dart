import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart' show AppLifecycleListener, Color, FileImage;

import 'demo.dart';

/// The accent the system UI uses: a seed colour and the palette style the
/// system derives its scheme with (Android's ThemeStyle names).
class SystemPalette {
  const SystemPalette(this.seed, this.style);
  final Color seed;
  final String style;

  @override
  bool operator ==(Object other) => other is SystemPalette && other.seed == seed && other.style == style;

  @override
  int get hashCode => Object.hash(seed, style);
}

/// Where the tunnel exits, as ipinfo.io or ipwho.is see it through the core.
class GeoInfo {
  const GeoInfo({
    required this.ip,
    this.country = '',
    this.countryCode = '',
    this.city = '',
    this.org = '',
    this.lat = 0,
    this.lon = 0,
  });

  factory GeoInfo.fromMap(Map<Object?, Object?> m) => GeoInfo(
    ip: m['ip'] as String? ?? '',
    country: m['country'] as String? ?? '',
    countryCode: m['countryCode'] as String? ?? '',
    city: m['city'] as String? ?? '',
    org: m['org'] as String? ?? '',
    lat: (m['lat'] as num?)?.toDouble() ?? 0,
    lon: (m['lon'] as num?)?.toDouble() ?? 0,
  );

  final String ip;
  final String country;
  final String countryCode;
  final String city;
  final String org;
  final double lat;
  final double lon;

  /// Whether the lookup placed it on the map.
  bool get located => lat != 0 || lon != 0;

  /// Regional-indicator emoji for the country code: "DE" → 🇩🇪.
  String get flag {
    final code = countryCode.toUpperCase();
    if (!RegExp(r'^[A-Z]{2}$').hasMatch(code)) return '';
    return String.fromCharCodes(code.codeUnits.map((u) => 0x1F1E6 + u - 0x41));
  }

  /// "Германия, Берлин", or the IP when nothing else is known.
  String get place {
    final parts = [country, if (city != country) city].where((p) => p.isNotEmpty);
    return parts.isEmpty ? ip : parts.join(', ');
  }
}

/// A pairing link checked by the app: station address, fingerprint, and
/// whether the address is on the local network.
class PairLinkInfo {
  const PairLinkInfo(this.url, this.pin, this.local);
  final String url;
  final String pin;
  final bool local;
}

/// State of the tunnel as the Android service reports it.
class ConnState {
  const ConnState({
    this.running = false,
    this.connected = false,
    this.status = 'Отключено',
    this.since = 0,
    this.mode = 'vpn',
    this.activeId = '',
    this.exitIp = '',
    this.geo,
  });

  factory ConnState.fromMap(Map<Object?, Object?> m) => ConnState(
    running: m['running'] as bool? ?? false,
    connected: m['connected'] as bool? ?? false,
    status: m['status'] as String? ?? '',
    since: (m['since'] as num?)?.toInt() ?? 0,
    mode: m['mode'] as String? ?? 'vpn',
    activeId: m['activeId'] as String? ?? '',
    exitIp: m['exitIp'] as String? ?? '',
    geo: m['geo'] is Map ? GeoInfo.fromMap(m['geo'] as Map<Object?, Object?>) : null,
  );

  final bool running;
  final bool connected;
  final String status;

  /// Milliseconds since the epoch when the tunnel came up, 0 while it is down.
  final int since;
  final String mode;
  final String activeId;
  final String exitIp;

  /// Exit country and city of the running tunnel, null until looked up.
  final GeoInfo? geo;

  bool get connecting => running && !connected;
  bool get proxy => mode == 'proxy';
}

class Station {
  const Station(this.id, this.label, this.exitIp, this.speaker, this.url, [this.geo, this.kind = 'station']);

  factory Station.fromMap(Map<Object?, Object?> m) => Station(
    m['id'] as String? ?? '',
    m['label'] as String? ?? 'Колонка',
    m['exitIp'] as String? ?? '',
    m['speaker'] as String? ?? '',
    m['url'] as String? ?? '',
    m['geo'] is Map ? GeoInfo.fromMap(m['geo'] as Map<Object?, Object?>) : null,
    m['kind'] as String? ?? 'station',
  );

  final String id;
  final String label;
  final String exitIp;
  final String speaker;
  final String url;

  /// Where its tunnel came out last time, for the map before connecting.
  final GeoInfo? geo;

  /// Where the receiver runs: 'station' (a speaker) or 'server' (a VDS).
  final String kind;

  bool get isServer => kind == 'server';

  /// The name the model is guessed from.
  String get modelName => '$label $speaker';
}

class Account {
  const Account(this.login, this.displayName, this.hasPlus, this.avatar, this.cloudSent, [this.avatarStamp = 0]);

  factory Account.fromMap(Map<Object?, Object?> m) => Account(
    m['login'] as String? ?? '',
    m['displayName'] as String? ?? 'Аккаунт',
    m['hasPlus'] as bool? ?? false,
    m['avatar'] as String?,
    m['cloudSent'] as bool? ?? false,
    (m['avatarStamp'] as num?)?.toInt() ?? 0,
  );

  final String login;
  final String displayName;
  final bool hasPlus;
  final String? avatar;
  final bool cloudSent;

  /// Modification time of the avatar file; changes when a new one is saved.
  final int avatarStamp;
}

class Settings {
  const Settings({
    this.mode = 'vpn',
    this.socksPort = 1088,
    this.bypassLan = true,
    this.perAppMode = 'all',
    this.perAppPackages = const {},
    this.keepLog = false,
  });

  factory Settings.fromMap(Map<Object?, Object?> m) => Settings(
    mode: m['mode'] as String? ?? 'vpn',
    socksPort: (m['socksPort'] as num?)?.toInt() ?? 1088,
    bypassLan: m['bypassLan'] as bool? ?? true,
    perAppMode: m['perAppMode'] as String? ?? 'all',
    perAppPackages: {...?(m['perAppPackages'] as List?)?.cast<String>()},
    keepLog: m['keepLog'] as bool? ?? false,
  );

  final String mode;
  final int socksPort;
  final bool bypassLan;
  final String perAppMode;
  final Set<String> perAppPackages;
  final bool keepLog;
}

class LogLine {
  const LogLine(this.time, this.level, this.message);
  final String time;
  final String level;
  final String message;
}

class AppInfo {
  const AppInfo(this.package, this.label, this.icon);
  final String package;
  final String label;
  final Uint8List? icon;
}

class Release {
  const Release(this.version, this.url, this.notes);
  final String version;
  final String url;
  final String notes;
}

/// The Android side of the app: the tunnel service, stored stations, the
/// Yandex account and settings. One instance lives for the whole app.
class Core extends ChangeNotifier {
  Core() {
    _events.receiveBroadcastStream().listen(_onEvent);
    // The accent may have been changed in the system settings meanwhile.
    AppLifecycleListener(
      onResume: () {
        _loadSystemColors();
        loadLocalGeo();
      },
    );
    refresh();
  }

  static const _methods = MethodChannel('yartc/core');
  static const _events = EventChannel('yartc/events');

  ConnState state = const ConnState();
  List<Station> stations = const [];
  String activeStation = '';
  Account? account;
  Settings settings = const Settings();
  String version = '';
  bool loaded = false;

  final _pairLinks = StreamController<String>.broadcast();
  final _toasts = StreamController<String>.broadcast();

  /// yartc://pair links opened from the station's QR code.
  Stream<String> get pairLinks => _pairLinks.stream;

  /// Messages from Android that the UI should show.
  Stream<String> get toasts => _toasts.stream;

  Station? get active {
    for (final s in stations) {
      if (s.id == activeStation) return s;
    }
    return stations.isEmpty ? null : stations.first;
  }

  void _onEvent(Object? raw) {
    final event = raw as Map<Object?, Object?>;
    switch (event['type']) {
      case 'state' when demo:
        break;
      case 'state':
        final next = ConnState.fromMap(event['data'] as Map<Object?, Object?>);
        final ipChanged = next.exitIp != state.exitIp;
        final stopped = state.running && !next.running;
        state = next;
        notifyListeners();
        if (ipChanged) _loadStations();
        if (stopped) loadLocalGeo(force: true);
      case 'pair':
        _pairLinks.add(event['data'] as String);
      case 'toast':
        _toasts.add(event['data'] as String);
      case 'account':
        _loadAccount();
    }
  }

  Future<T?> _call<T>(String method, [Map<String, Object?>? args]) => _methods.invokeMethod<T>(method, args);

  /// The system accent (Android 12+), null for the brand colour.
  final systemPalette = ValueNotifier<SystemPalette?>(null);

  Future<void> _loadSystemColors() async {
    final m = await _call<Map<Object?, Object?>>('systemColors');
    final seed = (m?['seed'] as num?)?.toInt();
    systemPalette.value = seed == null ? null : SystemPalette(Color(seed), m?['style'] as String? ?? 'TONAL_SPOT');
  }

  /// Where the phone itself goes out to the internet, for the map while the
  /// tunnel is down. Looked up at most every two minutes.
  GeoInfo? localGeo;
  DateTime _localGeoAt = DateTime.fromMillisecondsSinceEpoch(0);

  Future<void> loadLocalGeo({bool force = false}) async {
    if (state.running) return;
    final now = DateTime.now();
    if (!force && now.difference(_localGeoAt) < const Duration(minutes: 2)) return;
    _localGeoAt = now;
    try {
      final m = await _call<Map<Object?, Object?>>('localGeo');
      if (m != null) {
        localGeo = GeoInfo.fromMap(m);
        notifyListeners();
      }
    } catch (_) {
      _localGeoAt = DateTime.fromMillisecondsSinceEpoch(0);
    }
  }

  Future<void> refresh() async {
    await Future.wait([_loadStations(), _loadAccount(), _loadSettings(), _loadSystemColors()]);
    version = await _call<String>('version') ?? '';
    loaded = true;
    notifyListeners();
    loadLocalGeo();
  }

  Future<void> _loadStations() async {
    if (demo) return;
    final m = await _call<Map<Object?, Object?>>('profiles') ?? const {};
    stations = [for (final i in (m['items'] as List? ?? const [])) Station.fromMap(i as Map<Object?, Object?>)];
    activeStation = m['active'] as String? ?? '';
    notifyListeners();
  }

  Future<void> _loadAccount() async {
    final m = await _call<Map<Object?, Object?>>('account');
    final next = m == null ? null : Account.fromMap(m);
    final path = next?.avatar;
    // The file keeps its path when replaced; drop the decoded copy.
    if (path != null && next!.avatarStamp != account?.avatarStamp) {
      await FileImage(File(path)).evict();
    }
    account = next;
    notifyListeners();
  }

  Future<void> _loadSettings() async {
    settings = Settings.fromMap(await _call<Map<Object?, Object?>>('settings') ?? const {});
    notifyListeners();
  }

  // Connection

  /// Starts the tunnel. Returns false when Android first asks for VPN consent;
  /// the service then starts once the user agrees.
  Future<bool> connect() async {
    if (demo) {
      _demoConnect();
      return true;
    }
    return await _call<bool>('connect') ?? false;
  }

  Future<void> disconnect() async {
    if (demo) {
      _demoRun++;
      state = ConnState(status: 'Отключено', mode: settings.mode);
      notifyListeners();
      return;
    }
    await _call('disconnect');
  }

  void _requireReal() {
    if (demo) throw StateError('В демо-режиме колонки не меняются');
  }

  // Demo mode: see DemoClient.

  /// Whether the fake client stands in for the Android side.
  bool demo = false;
  DemoClient? _demo;
  int _demoRun = 0;

  Future<void> setDemo(bool on) async {
    if (on == demo) return;
    if (on && state.running) throw StateError('Сначала отключите соединение');
    _demoRun++;
    demo = on;
    if (on) {
      _demo = DemoClient();
      stations = _demo!.list();
      activeStation = stations.first.id;
      state = ConnState(status: 'Отключено', mode: settings.mode);
      notifyListeners();
    } else {
      _demo = null;
      state = const ConnState();
      await refresh();
      state = ConnState.fromMap(await _call<Map<Object?, Object?>>('state') ?? const {});
      notifyListeners();
    }
  }

  /// Walks through the stages of a real connect, a little faster.
  Future<void> _demoConnect() async {
    final run = ++_demoRun;
    final id = active?.id ?? '';
    final mode = settings.mode;
    Future<bool> step(Duration wait, ConnState next) async {
      await Future<void>.delayed(wait);
      if (run != _demoRun || !demo) return false;
      state = next;
      notifyListeners();
      return true;
    }

    final ms = Duration(milliseconds: 900);
    ConnState stage(String status) => ConnState(running: true, status: status, mode: mode, activeId: id);
    if (!await step(Duration.zero, stage('Создаю защищённый канал…'))) return;
    if (!await step(ms, stage('Сессия зарегистрирована…'))) return;
    if (!await step(ms, stage('Соединяюсь с колонкой…'))) return;
    final since = DateTime.now().millisecondsSinceEpoch + ms.inMilliseconds;
    ConnState up([GeoInfo? geo]) => ConnState(
      running: true,
      connected: true,
      status: 'Подключено',
      since: since,
      mode: mode,
      activeId: id,
      exitIp: geo?.ip ?? '',
      geo: geo,
    );
    if (!await step(ms, up())) return;
    await step(const Duration(milliseconds: 1200), up(_demo!.exitOf(id)));
  }

  Future<void> toggle() => state.running ? disconnect() : connect();

  Future<List<LogLine>> logs() async {
    final list = await _call<List<Object?>>('logs') ?? const [];
    return [
      for (final e in list.cast<Map<Object?, Object?>>())
        LogLine(e['time'] as String, e['level'] as String, e['message'] as String),
    ];
  }

  Future<void> clearLogs() => _call('clearLogs');

  // Stations

  Future<void> select(String id) async {
    if (demo) {
      activeStation = id;
      notifyListeners();
      return;
    }
    await _call('setActive', {'id': id});
    await _loadStations();
  }

  Future<void> rename(String id, String label) async {
    _requireReal();
    await _call('rename', {'id': id, 'label': label});
    await _loadStations();
  }

  /// Names of the account's speakers that can take a call.
  Future<List<String>> speakers() async {
    if (demo) return const ['Станция Мини 3', 'Станция Миди', 'Станция Макс'];
    final list = await _call<List<Object?>>('speakers') ?? const [];
    return [
      for (final s in list)
        if (s is String) s,
    ];
  }

  Future<void> setSpeaker(String id, String speaker) async {
    _requireReal();
    await _call('setSpeaker', {'id': id, 'speaker': speaker});
    await _loadStations();
  }

  Future<void> remove(String id) async {
    _requireReal();
    await _call('removeProfile', {'id': id});
    await _loadStations();
  }

  /// Checks a pairing link with the station; returns whether the account is
  /// already signed in, so that [pairFinish] can run right away.
  /// Checks a pairing link without contacting the station.
  Future<PairLinkInfo> pairInspect(String link) async {
    final m = await _call<Map<Object?, Object?>>('pairInspect', {'link': link}) ?? const {};
    return PairLinkInfo(m['url'] as String? ?? '', m['pin'] as String? ?? '', m['local'] as bool? ?? false);
  }

  /// [external]: the link came from another app; it may then only point at
  /// the local network.
  Future<bool> pairPrepare(String link, {bool external = false}) async {
    final m = await _call<Map<Object?, Object?>>('pairPrepare', {'link': link, 'external': external}) ?? const {};
    return m['loggedIn'] as bool? ?? false;
  }

  /// Claims the station with the account's token; returns its name.
  Future<String> pairFinish() async {
    final label = await _call<String>('pairFinish') ?? 'Колонка';
    await refresh();
    return label;
  }

  /// Opens the file picker and imports a station config or cloud.json.
  /// Returns a message, or null if the user picked nothing.
  Future<String?> importFile() async {
    final message = await _call<String>('pickFile');
    if (message != null) await refresh();
    return message;
  }

  Future<String> exportCloud() async {
    final path = await _call<String>('exportCloud') ?? '';
    await _loadAccount();
    return path;
  }

  // Account

  Future<String> loginStart() async => await _call<String>('loginStart') ?? '';

  Future<bool> loginPoll() async => await _call<bool>('loginPoll') ?? false;

  Future<void> loginCancel() => _call('loginCancel');

  Future<void> logout() async {
    await _call('logout');
    await _loadAccount();
  }

  // Settings

  Future<void> set(String key, Object value) async {
    settings = Settings.fromMap(
      await _call<Map<Object?, Object?>>('setSetting', {'key': key, 'value': value}) ?? const {},
    );
    notifyListeners();
  }

  Future<List<AppInfo>> apps() async {
    final list = await _call<List<Object?>>('apps') ?? const [];
    return [
      for (final e in list.cast<Map<Object?, Object?>>())
        AppInfo(e['package'] as String, e['label'] as String, e['icon'] as Uint8List?),
    ];
  }

  // Misc

  Future<Release?> checkUpdate() async {
    final m = await _call<Map<Object?, Object?>>('checkUpdate');
    if (m == null) return null;
    return Release(m['version'] as String, m['url'] as String, m['notes'] as String? ?? '');
  }

  Future<bool> openUrl(String url) async => await _call<bool>('openUrl', {'url': url}) ?? false;

  /// QR modules of [text] as rows of booleans (true is dark), from the Go core.
  Future<List<List<bool>>> qr(String text) async {
    final rows = (await _call<String>('qr', {'text': text}) ?? '').split('\n');
    return [
      for (final r in rows) [for (final c in r.codeUnits) c == 0x31],
    ];
  }
}

/// The message of an error from the platform side, for a snackbar.
String errorText(Object e) {
  if (e is PlatformException) return e.message ?? e.code;
  if (e is StateError) return e.message;
  return e.toString();
}

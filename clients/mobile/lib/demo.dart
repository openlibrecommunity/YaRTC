import 'core.dart';

/// A fake client for trying the map and the panel without a paired station:
/// a few made-up stations, each with exits in different cities, and a
/// connection that goes through the same stages as the real one. Nothing
/// reaches Android: no VPN starts and no traffic moves.
///
/// Every connect takes the station's next exit, so the camera has somewhere
/// to fly. Addresses come from the documentation ranges (RFC 5737).
class DemoClient {
  static const stations = [
    _DemoStation('demo-mini3', 'Мини 3 на кухне', 'Станция Мини 3', [
      GeoInfo(
        ip: '203.0.113.17',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Москва',
        org: 'Демо · Ростелеком',
        lat: 55.7558,
        lon: 37.6173,
      ),
      GeoInfo(
        ip: '203.0.113.44',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Санкт-Петербург',
        org: 'Демо · Ростелеком',
        lat: 59.9386,
        lon: 30.3141,
      ),
      GeoInfo(
        ip: '203.0.113.91',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Калининград',
        org: 'Демо · Ростелеком',
        lat: 54.7104,
        lon: 20.4522,
      ),
    ]),
    _DemoStation('demo-max', 'Макс в гостиной', 'Станция Макс', [
      GeoInfo(
        ip: '198.51.100.23',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Новосибирск',
        org: 'Демо · МТС',
        lat: 55.0302,
        lon: 82.9204,
      ),
      GeoInfo(
        ip: '198.51.100.58',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Екатеринбург',
        org: 'Демо · МТС',
        lat: 56.8389,
        lon: 60.6057,
      ),
    ]),
    _DemoStation('demo-lite2', 'Лайт 2 на даче', 'Станция Лайт 2', [
      GeoInfo(
        ip: '192.0.2.120',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Владивосток',
        org: 'Демо · Билайн',
        lat: 43.1155,
        lon: 131.8855,
      ),
      GeoInfo(
        ip: '192.0.2.77',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Сочи',
        org: 'Демо · Билайн',
        lat: 43.5855,
        lon: 39.7231,
      ),
    ]),
  ];

  final _next = <String, int>{};

  /// The stations as the UI sees them, each with the exit it will use next.
  List<Station> list() => [
    for (final s in stations) Station(s.id, '${s.label} · демо', '', s.speaker, '', s.exits[_index(s)]),
  ];

  /// The exit for this connect; the following connect takes the next one.
  GeoInfo take(String id) {
    final s = stations.firstWhere((s) => s.id == id, orElse: () => stations.first);
    final exit = s.exits[_index(s)];
    _next[s.id] = (_index(s) + 1) % s.exits.length;
    return exit;
  }

  int _index(_DemoStation s) => _next[s.id] ?? 0;
}

class _DemoStation {
  const _DemoStation(this.id, this.label, this.speaker, this.exits);
  final String id;
  final String label;
  final String speaker;
  final List<GeoInfo> exits;
}

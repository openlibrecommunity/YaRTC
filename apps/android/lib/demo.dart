import 'core.dart';

/// A fake client for trying the map and the panel without a paired station:
/// made-up stations in different regions and a connection that goes through
/// the same stages as the real one. Nothing reaches Android: no VPN starts
/// and no traffic moves. Addresses come from the documentation ranges
/// (RFC 5737).
class DemoClient {
  static const _stations = [
    _DemoStation(
      'demo-mini3',
      'Мини 3 на кухне',
      'Станция Мини 3',
      GeoInfo(
        ip: '203.0.113.17',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Москва',
        org: 'Демо · Ростелеком',
        lat: 55.7558,
        lon: 37.6173,
      ),
    ),
    _DemoStation(
      'demo-midi',
      'Миди у мамы',
      'Станция Миди',
      GeoInfo(
        ip: '203.0.113.44',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Санкт-Петербург',
        org: 'Демо · Ростелеком',
        lat: 59.9386,
        lon: 30.3141,
      ),
    ),
    _DemoStation(
      'demo-max',
      'Макс в гостиной',
      'Станция Макс',
      GeoInfo(
        ip: '198.51.100.23',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Новосибирск',
        org: 'Демо · МТС',
        lat: 55.0302,
        lon: 82.9204,
      ),
    ),
    _DemoStation(
      'demo-station2',
      'Станция 2 в офисе',
      'Станция 2',
      GeoInfo(
        ip: '198.51.100.58',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Екатеринбург',
        org: 'Демо · МТС',
        lat: 56.8389,
        lon: 60.6057,
      ),
    ),
    _DemoStation(
      'demo-street',
      'Стрит на даче',
      'Станция Стрит',
      GeoInfo(
        ip: '192.0.2.77',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Сочи',
        org: 'Демо · Билайн',
        lat: 43.5855,
        lon: 39.7231,
      ),
    ),
    _DemoStation(
      'demo-lite2',
      'Лайт 2 у брата',
      'Станция Лайт 2',
      GeoInfo(
        ip: '192.0.2.120',
        country: 'Россия',
        countryCode: 'RU',
        city: 'Владивосток',
        org: 'Демо · Билайн',
        lat: 43.1155,
        lon: 131.8855,
      ),
    ),
    _DemoStation(
      'demo-mini2',
      'Мини 2 в Алматы',
      'Станция Мини 2',
      GeoInfo(
        ip: '192.0.2.200',
        country: 'Казахстан',
        countryCode: 'KZ',
        city: 'Алматы',
        org: 'Демо · Kazakhtelecom',
        lat: 43.2389,
        lon: 76.8897,
      ),
    ),
    _DemoStation(
      'demo-vds',
      'VDS во Франкфурте',
      'Станция Мини 3',
      GeoInfo(
        ip: '198.51.100.200',
        country: 'Германия',
        countryCode: 'DE',
        city: 'Франкфурт-на-Майне',
        org: 'Демо · дата-центр',
        lat: 50.1109,
        lon: 8.6821,
      ),
      server: true,
    ),
  ];

  /// The stations as the UI sees them, each with where it comes out.
  List<Station> list() => [
    for (final s in _stations)
      Station(s.id, '${s.label} · демо', '', s.speaker, '', s.exit, s.server ? 'server' : 'station'),
  ];

  /// Where a connect through this station comes out.
  GeoInfo exitOf(String id) => _stations.firstWhere((s) => s.id == id, orElse: () => _stations.first).exit;
}

class _DemoStation {
  const _DemoStation(this.id, this.label, this.speaker, this.exit, {this.server = false});
  final bool server;
  final String id;
  final String label;
  final String speaker;
  final GeoInfo exit;
}

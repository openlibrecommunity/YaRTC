// Renders the main screens against a fake Android side. Run
//   flutter test --update-goldens
// to refresh the screenshots in test/goldens after a design change.
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:yartc/core.dart';
import 'package:yartc/main.dart';
import 'package:yartc/widgets/world_map.dart';

const core = MethodChannel('yartc/core');
const events = MethodChannel('yartc/events');

Map<String, Object?> state = {};

Future<void> loadFonts() async {
  final dir = '${Platform.environment['FLUTTER_ROOT'] ?? ''}/bin/cache/artifacts/material_fonts';
  Future<void> load(String family, List<String> files) async {
    final loader = FontLoader(family);
    for (final f in files) {
      final file = File('$dir/$f');
      if (file.existsSync()) loader.addFont(Future.value(ByteData.sublistView(file.readAsBytesSync())));
    }
    await loader.load();
  }

  await load('Roboto', ['roboto-regular.ttf', 'roboto-medium.ttf', 'roboto-bold.ttf']);
  await load('MaterialIcons', ['materialicons-regular.otf']);
}

void fakeAndroid(WidgetTester tester, {bool stations = true}) {
  final messenger = tester.binding.defaultBinaryMessenger;
  messenger.setMockMethodCallHandler(core, (call) async {
    switch (call.method) {
      case 'state':
        return state;
      case 'profiles':
        return {
          'active': stations ? 'a' : '',
          'items': stations
              ? [
                  {'id': 'a', 'label': 'Мини 3 на кухне', 'exitIp': '95.108.0.17', 'speaker': '', 'url': ''},
                  {'id': 'b', 'label': 'Лайт у родителей', 'exitIp': '', 'speaker': 'Станция Лайт', 'url': ''},
                ]
              : [],
        };
      case 'account':
        return {'login': 'owner', 'displayName': 'Владелец', 'hasPlus': true, 'avatar': null, 'cloudSent': true};
      case 'settings':
        return {
          'mode': 'vpn',
          'socksPort': 1088,
          'bypassLan': true,
          'perAppMode': 'exclude',
          'perAppPackages': ['com.bank'],
          'keepLog': false,
        };
      case 'version':
        return '0.1.0';
      case 'checkUpdate':
        return null;
      case 'localGeo':
        return {
          'ip': '152.233.51.78',
          'country': 'Германия',
          'countryCode': 'DE',
          'city': 'Берлин',
          'org': 'Datacamp Limited',
          'lat': 52.52,
          'lon': 13.41,
        };
    }
    return null;
  });
  // The event stream: send the current state once it is listened to.
  messenger.setMockMethodCallHandler(events, (call) async {
    if (call.method == 'listen') {
      await messenger.handlePlatformMessage(
        'yartc/events',
        const StandardMethodCodec().encodeSuccessEnvelope({'type': 'state', 'data': state}),
        (_) {},
      );
    }
    return null;
  });
}

Future<void> shoot(
  WidgetTester tester,
  String name, {
  Brightness brightness = Brightness.dark,
  int tab = 0,
  bool picker = false,
}) async {
  tester.view.physicalSize = const Size(1080, 2340);
  tester.view.devicePixelRatio = 2.75;
  tester.platformDispatcher.platformBrightnessTestValue = brightness;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(YartcApp(core: Core()));
  await tester.pump(const Duration(milliseconds: 500));
  if (tab > 0) {
    await tester.tap(find.byType(NavigationDestination).at(tab));
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }
  if (picker) {
    await tester.tap(find.byIcon(Icons.unfold_more));
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }
  await expectLater(find.byType(YartcApp), matchesGoldenFile('goldens/$name.png'));
  // Unmount, so that no periodic timer outlives the test.
  await tester.pumpWidget(const SizedBox());
}

void main() {
  setUpAll(loadFonts);

  testWidgets('home, connected, dark', (tester) async {
    state = {
      'running': true,
      'connected': true,
      'status': 'Подключено',
      'since': DateTime.now().millisecondsSinceEpoch - 754000,
      'mode': 'vpn',
      'activeId': 'a',
      'exitIp': '95.108.0.17',
      'geo': {
        'ip': '95.108.0.17',
        'country': 'Россия',
        'countryCode': 'RU',
        'city': 'Москва',
        'org': 'YANDEX LLC',
        'lat': 55.7522,
        'lon': 37.6156,
      },
    };
    fakeAndroid(tester);
    await shoot(tester, 'home_connected_dark');
  });

  testWidgets('home, disconnected, light', (tester) async {
    state = {'running': false, 'connected': false, 'status': 'Отключено', 'since': 0, 'mode': 'vpn'};
    fakeAndroid(tester);
    await shoot(tester, 'home_disconnected_light', brightness: Brightness.light);
  });

  testWidgets('onboarding', (tester) async {
    state = {'running': false, 'connected': false, 'status': 'Отключено'};
    fakeAndroid(tester, stations: false);
    await shoot(tester, 'onboarding_dark');
  });

  testWidgets('stations', (tester) async {
    state = {'running': false, 'connected': false, 'status': 'Отключено'};
    fakeAndroid(tester);
    await shoot(tester, 'station_picker_dark', picker: true);
  });

  testWidgets('demo client flies to its exit', (tester) async {
    state = {'running': false, 'connected': false, 'status': 'Отключено'};
    fakeAndroid(tester);
    tester.view.physicalSize = const Size(1080, 2340);
    tester.view.devicePixelRatio = 2.75;
    addTearDown(tester.view.reset);
    final core = Core();
    await tester.pumpWidget(YartcApp(core: core));
    await tester.pump(const Duration(milliseconds: 500));
    await core.setDemo(true);
    await tester.pump();
    expect(core.stations.first.label, contains('демо'));
    await core.connect();
    // Channel, session, station, connected, then the exit lookup.
    await tester.pump(const Duration(seconds: 5));
    expect(core.state.connected, isTrue);
    expect(core.state.geo?.city, 'Москва');
    for (var i = 0; i < 15; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    await expectLater(find.byType(YartcApp), matchesGoldenFile('goldens/demo_connected_dark.png'));
    await core.disconnect();
    await core.select('demo-max');
    await core.connect();
    await tester.pump(const Duration(seconds: 5));
    expect(core.state.geo?.city, 'Новосибирск');
    await core.disconnect();
    for (var i = 0; i < 30; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    final map = MapData.loaded;
    expect(map, isNotNull, reason: 'loaded by the map on screen');
    expect(
      map!.regionAt(const MapPoint(55.7558, 37.6173))?.name,
      'Москва',
      reason: 'the city, not the oblast around it',
    );
    expect(map.regionAt(const MapPoint(55.0302, 82.9204))?.name, contains('Новосибирск'));
    // Small countries are not split.
    expect(map.regionAt(const MapPoint(59.437, 24.7536))?.name, 'Эстония');
    expect(map.regionAt(const MapPoint(59.437, 24.7536))?.isCountry, isTrue);
    await expectLater(find.byType(YartcApp), matchesGoldenFile('goldens/demo_map_dark.png'));
    // A receiver on a server shows up as one, with its exit in the data centre.
    final vds = core.stations.singleWhere((s) => s.isServer);
    expect(vds.id, 'demo-vds');
    await core.select(vds.id);
    await core.connect();
    await tester.pump(const Duration(seconds: 5));
    expect(core.state.geo?.countryCode, 'DE');
    for (var i = 0; i < 30; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.textContaining('Сервер'), findsOneWidget);
    expect(find.byType(SvgPicture), findsWidgets);
    await expectLater(find.byType(YartcApp), matchesGoldenFile('goldens/demo_server_dark.png'));
    await core.disconnect();
    for (var i = 0; i < 30; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    await core.setDemo(false);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('settings', (tester) async {
    state = {'running': false, 'connected': false, 'status': 'Отключено'};
    fakeAndroid(tester);
    await shoot(tester, 'settings_light', brightness: Brightness.light, tab: 1);
  });
}

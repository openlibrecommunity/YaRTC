import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../core.dart';
import '../main.dart';
import '../theme.dart';
import '../widgets/flag.dart';
import '../widgets/station_image.dart';
import '../widgets/world_map.dart';
import 'account.dart';
import 'stations.dart';

/// The connection screen, in the manner of Mullvad: a map with a dot where
/// the traffic comes out, and a panel with the state, the location, the
/// station and the one big button.
///
/// The dot is the phone's own exit while unprotected, the station's last known
/// exit while connecting, and the tunnel's exit once connected.
class HomePage extends StatelessWidget {
  const HomePage({super.key});

  @override
  Widget build(BuildContext context) {
    final core = CoreScope.of(context);
    if (!core.loaded) return const Scaffold(body: Center(child: CircularProgressIndicator()));
    if (core.stations.isEmpty) {
      return Scaffold(
        appBar: AppBar(actions: const [AccountButton(), SizedBox(width: 8)]),
        body: const _Onboarding(),
      );
    }
    final scheme = Theme.of(context).colorScheme;
    final s = core.state;
    final colors = StatusColors.of(context, connected: s.connected, connecting: s.connecting);
    final place = _placeOf(core);
    return Scaffold(
      extendBodyBehindAppBar: true,
      appBar: AppBar(
        backgroundColor: Colors.transparent,
        surfaceTintColor: Colors.transparent,
        actions: const [AccountButton(), SizedBox(width: 8)],
      ),
      body: Stack(
        children: [
          Positioned.fill(
            child: WorldMap(
              target: place != null && place.located ? MapPoint(place.lat, place.lon) : null,
              dotColor: s.running ? colors.color : scheme.error,
              // While disconnected the map is for looking around and picking a station.
              interactive: !s.running,
              markers: [
                for (final st in core.stations)
                  if (st.geo?.located ?? false)
                    MapMarker(st.id, MapPoint(st.geo!.lat, st.geo!.lon), selected: st.id == core.active?.id),
              ],
              onTapRegion: (region) => _pickIn(context, core, region),
              onTapMarker: (id) => _pick(context, core, core.stations.firstWhere((s) => s.id == id)),
            ),
          ),
          // Keeps the status bar and the avatar readable over the map.
          Positioned(
            left: 0,
            right: 0,
            top: 0,
            height: 140,
            child: IgnorePointer(
              child: DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.topCenter,
                    end: Alignment.bottomCenter,
                    colors: [scheme.surface.withValues(alpha: 0.85), scheme.surface.withValues(alpha: 0)],
                  ),
                ),
              ),
            ),
          ),
          Align(
            alignment: Alignment.bottomCenter,
            child: SafeArea(
              top: false,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
                child: _Panel(state: s, place: place, station: core.active),
              ),
            ),
          ),
        ],
      ),
    );
  }

  /// Picks the station in a region tapped on the map, or asks which one when
  /// there are several.
  static void _pickIn(BuildContext context, Core core, MapRegion? region) {
    final map = MapData.loaded;
    if (region == null || map == null) return;
    final here = [
      for (final s in core.stations)
        if ((s.geo?.located ?? false) && map.regionAt(MapPoint(s.geo!.lat, s.geo!.lon)) == region) s,
    ];
    if (here.isEmpty) {
      // Nothing to pick there; the tap only shades the region.
      return;
    } else if (here.length == 1) {
      _pick(context, core, here.single);
    } else {
      chooseStation(context, only: here, title: region.name);
    }
  }

  static void _pick(BuildContext context, Core core, Station s) {
    if (s.id == core.active?.id) return;
    runWithMessage(context, () async {
      await core.select(s.id);
      return 'Выбрана «${s.label}»';
    });
  }

  /// What the map and the panel show: see [HomePage].
  static GeoInfo? _placeOf(Core core) {
    final s = core.state;
    if (s.connected) return s.geo;
    if (s.running) return core.active?.geo;
    return core.localGeo;
  }
}

class _Panel extends StatefulWidget {
  const _Panel({required this.state, required this.place, required this.station});
  final ConnState state;
  final GeoInfo? place;
  final Station? station;

  @override
  State<_Panel> createState() => _PanelState();
}

class _PanelState extends State<_Panel> {
  Timer? ticker;

  @override
  void initState() {
    super.initState();
    ticker = Timer.periodic(const Duration(seconds: 1), (_) {
      if (widget.state.connected && mounted) setState(() {});
    });
  }

  @override
  void dispose() {
    ticker?.cancel();
    super.dispose();
  }

  String get uptime {
    final seconds = ((DateTime.now().millisecondsSinceEpoch - widget.state.since) / 1000).floor().clamp(0, 1 << 31);
    String two(int v) => v.toString().padLeft(2, '0');
    return '${two(seconds ~/ 3600)}:${two(seconds % 3600 ~/ 60)}:${two(seconds % 60)}';
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.state;
    final place = widget.place;
    final scheme = Theme.of(context).colorScheme;
    final text = Theme.of(context).textTheme;
    final colors = StatusColors.of(context, connected: s.connected, connecting: s.connecting);
    // Only a running tunnel has a state to tell; disconnected, the map says enough.
    final (label, labelColor) = s.connected
        ? (s.proxy ? 'Прокси работает' : 'Соединение защищено', colors.color)
        : ('Подключение', colors.color);
    final title = place == null
        ? (s.connected ? 'Определяю местоположение…' : (s.running ? s.status : 'Ваше местоположение'))
        : place.place;
    final flag = place?.countryCode ?? '';
    final details = [
      if (place != null && place.ip.isNotEmpty) place.ip,
      if (place != null && place.org.isNotEmpty) place.org,
    ].join(' · ');
    return Card.filled(
      color: scheme.surfaceContainer,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(28)),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 20, 20, 16),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (s.running) ...[
              Row(
                children: [
                  AnimatedSwitcher(
                    duration: const Duration(milliseconds: 250),
                    child: s.connecting
                        ? SizedBox.square(
                            key: const ValueKey('spin'),
                            dimension: 14,
                            child: CircularProgressIndicator(strokeWidth: 2, color: labelColor),
                          )
                        : Icon(
                            s.connected ? Icons.lock : Icons.lock_open,
                            key: ValueKey(s.connected),
                            size: 16,
                            color: labelColor,
                          ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      label.toUpperCase(),
                      style: text.labelLarge?.copyWith(color: labelColor, letterSpacing: 1.2),
                      maxLines: 1,
                      overflow: TextOverflow.fade,
                      softWrap: false,
                    ),
                  ),
                  const SizedBox(width: 12),
                  if (s.connected)
                    Text(
                      uptime,
                      style: text.labelLarge?.copyWith(
                        color: scheme.onSurfaceVariant,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                ],
              ),
              const SizedBox(height: 10),
            ],
            AnimatedSwitcher(
              duration: const Duration(milliseconds: 300),
              layoutBuilder: (current, previous) =>
                  Stack(alignment: Alignment.centerLeft, children: [...previous, ?current]),
              child: Row(
                key: ValueKey('$flag $title'),
                children: [
                  if (flag.isNotEmpty) ...[Flag(flag, size: 30), const SizedBox(width: 12)],
                  Expanded(
                    child: Text(title, style: text.headlineSmall, maxLines: 2, overflow: TextOverflow.ellipsis),
                  ),
                ],
              ),
            ),
            if (details.isNotEmpty) ...[
              const SizedBox(height: 4),
              Text(
                details,
                style: text.bodyMedium?.copyWith(
                  color: scheme.onSurfaceVariant,
                  fontFeatures: const [FontFeature.tabularFigures()],
                ),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ],
            const SizedBox(height: 12),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                _InfoChip(
                  icon: s.proxy ? Icons.lan_outlined : Icons.vpn_lock_outlined,
                  label: s.proxy ? 'SOCKS5 :${CoreScope.of(context).settings.socksPort}' : 'VPN',
                ),
                if (s.connected && !s.proxy) const _InfoChip(icon: Icons.key_outlined, label: 'Порт под паролем'),
                if (CoreScope.of(context).demo) const _InfoChip(icon: Icons.science_outlined, label: 'Демо'),
              ],
            ),
            const SizedBox(height: 16),
            _StationButton(station: widget.station, state: s),
            const SizedBox(height: 12),
            _ConnectButton(state: s),
          ],
        ),
      ),
    );
  }
}

class _InfoChip extends StatelessWidget {
  const _InfoChip({required this.icon, required this.label});
  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
      decoration: BoxDecoration(
        border: Border.all(color: scheme.outlineVariant),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 16, color: scheme.onSurfaceVariant),
          const SizedBox(width: 6),
          Text(label, style: Theme.of(context).textTheme.labelLarge?.copyWith(color: scheme.onSurfaceVariant)),
        ],
      ),
    );
  }
}

/// The station the tunnel goes through, with its picture; opens the picker.
class _StationButton extends StatelessWidget {
  const _StationButton({required this.station, required this.state});
  final Station? station;
  final ConnState state;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final text = Theme.of(context).textTheme;
    final s = station;
    return Material(
      color: scheme.surfaceContainerHighest,
      shape: const StadiumBorder(),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: state.running
            ? () => showMessage(context, 'Сначала отключите соединение')
            : () => chooseStation(context),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(8, 6, 16, 6),
          child: Row(
            children: [
              StationImage(name: s?.modelName ?? '', server: s?.isServer ?? false, size: 44),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(s?.label ?? 'Колонка не выбрана', style: text.titleMedium, overflow: TextOverflow.ellipsis),
                    if (s != null && (s.isServer || s.speaker.isNotEmpty || _regionOf(s) != null))
                      Text(
                        [
                          if (s.isServer) 'Сервер',
                          ?_regionOf(s),
                          if (s.speaker.isNotEmpty) 'звонок на «${s.speaker}»',
                        ].join(' · '),
                        style: text.bodySmall?.copyWith(color: scheme.onSurfaceVariant),
                        overflow: TextOverflow.ellipsis,
                      ),
                  ],
                ),
              ),
              Icon(Icons.unfold_more, color: scheme.onSurfaceVariant),
            ],
          ),
        ),
      ),
    );
  }
}

String? _regionOf(Station s) {
  final geo = s.geo;
  if (geo == null || !geo.located) return null;
  return MapData.loaded?.regionAt(MapPoint(geo.lat, geo.lon))?.name;
}

class _ConnectButton extends StatelessWidget {
  const _ConnectButton({required this.state});
  final ConnState state;

  @override
  Widget build(BuildContext context) {
    final core = CoreScope.read(context);
    final scheme = Theme.of(context).colorScheme;
    final label = state.connected
        ? 'Отключить'
        : state.connecting
        ? 'Отменить'
        : 'Подключить';
    final style = FilledButton.styleFrom(
      minimumSize: const Size.fromHeight(56),
      shape: const StadiumBorder(),
      textStyle: Theme.of(context).textTheme.titleMedium,
      backgroundColor: state.running ? scheme.errorContainer : scheme.primary,
      foregroundColor: state.running ? scheme.onErrorContainer : scheme.onPrimary,
    );
    return FilledButton.icon(
      style: style,
      onPressed: () => runWithMessage(context, () async {
        await core.toggle();
        return null;
      }),
      icon: Icon(state.running ? Icons.power_settings_new : Icons.bolt),
      label: Text(label),
    );
  }
}

class _Onboarding extends StatelessWidget {
  const _Onboarding();

  @override
  Widget build(BuildContext context) {
    final core = CoreScope.of(context);
    final text = Theme.of(context).textTheme;
    final scheme = Theme.of(context).colorScheme;
    return ListView(
      padding: const EdgeInsets.all(24),
      children: [
        const SizedBox(height: 8),
        Center(
          child: Container(
            width: 168,
            height: 168,
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(color: scheme.surfaceContainerHigh, shape: BoxShape.circle),
            child: const StationImage(name: 'Мини 3', size: 144),
          ),
        ),
        const SizedBox(height: 24),
        Text('VPN через Яндекс Станцию', style: text.headlineSmall, textAlign: TextAlign.center),
        const SizedBox(height: 12),
        Text(
          'Установите YaRTC на колонку установщиком, затем отсканируйте камерой QR-код из него — '
          'колонка добавится сюда. Для привязки нужен вход в аккаунт владельца колонки.',
          style: text.bodyLarge?.copyWith(color: scheme.onSurfaceVariant),
          textAlign: TextAlign.center,
        ),
        const SizedBox(height: 32),
        if (core.account == null)
          FilledButton.icon(
            onPressed: () => signInFromHome(context),
            icon: const Icon(Icons.login),
            label: const Text('Войти в Яндекс'),
          ),
        const SizedBox(height: 8),
        (core.account == null ? OutlinedButton.icon : FilledButton.icon)(
          onPressed: () => addStation(context),
          icon: const Icon(Icons.add),
          label: const Text('Добавить колонку'),
        ),
      ],
    );
  }
}

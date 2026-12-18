import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../core.dart';
import '../main.dart';
import '../theme.dart';
import 'account.dart';
import 'stations.dart';

/// The connection screen: state of the tunnel, the station it goes through
/// and the one big button.
class HomePage extends StatelessWidget {
  const HomePage({super.key});

  @override
  Widget build(BuildContext context) {
    final core = CoreScope.of(context);
    return Scaffold(
      appBar: AppBar(title: const Text('YaRTC'), actions: const [AccountButton(), SizedBox(width: 8)]),
      body: !core.loaded
          ? const Center(child: CircularProgressIndicator())
          : core.stations.isEmpty
          ? const _Onboarding()
          : ListView(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
              children: [
                _StatusCard(state: core.state),
                const SizedBox(height: 12),
                _StationCard(station: core.active, state: core.state),
                const SizedBox(height: 24),
                _ConnectButton(state: core.state),
              ],
            ),
    );
  }
}

class _StatusCard extends StatefulWidget {
  const _StatusCard({required this.state});
  final ConnState state;

  @override
  State<_StatusCard> createState() => _StatusCardState();
}

class _StatusCardState extends State<_StatusCard> {
  Timer? ticker;

  @override
  void initState() {
    super.initState();
    ticker = Timer.periodic(const Duration(seconds: 1), (_) {
      if (widget.state.connected) setState(() {});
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
    final colors = StatusColors.of(context, connected: s.connected, connecting: s.connecting);
    final text = Theme.of(context).textTheme;
    final (icon, title) = s.connected
        ? (Icons.verified_user, s.proxy ? 'Прокси работает' : 'Защищено')
        : s.connecting
        ? (Icons.sync, 'Подключение')
        : (Icons.gpp_maybe_outlined, 'Не защищено');
    final accent = s.running ? colors.onContainer : colors.color;
    return AnimatedContainer(
      duration: const Duration(milliseconds: 400),
      curve: standard,
      padding: const EdgeInsets.all(20),
      decoration: BoxDecoration(color: colors.container, borderRadius: BorderRadius.circular(28)),
      child: DefaultTextStyle.merge(
        style: TextStyle(color: colors.onContainer),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                AnimatedSwitcher(
                  duration: const Duration(milliseconds: 300),
                  child: s.connecting
                      ? SizedBox.square(
                          key: const ValueKey('spin'),
                          dimension: 28,
                          child: CircularProgressIndicator(strokeWidth: 3, color: colors.onContainer),
                        )
                      : Icon(icon, key: ValueKey(icon), size: 28, color: accent),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Text(title, style: text.headlineSmall?.copyWith(color: accent)),
                ),
                if (s.connected)
                  Text(
                    uptime,
                    style: text.titleMedium?.copyWith(
                      color: colors.onContainer,
                      fontFeatures: const [FontFeature.tabularFigures()],
                    ),
                  ),
              ],
            ),
            const SizedBox(height: 12),
            Text(s.status, style: text.bodyMedium?.copyWith(color: colors.onContainer)),
            if (s.connected && s.geo != null) ...[
              const SizedBox(height: 16),
              _Location(geo: s.geo!, color: colors.onContainer),
            ] else if (s.connected && s.exitIp.isNotEmpty) ...[
              const SizedBox(height: 16),
              _Fact(icon: Icons.public, label: 'Выходной IP', value: s.exitIp, color: colors.onContainer),
            ],
            const SizedBox(height: 8),
            _Fact(
              icon: s.proxy ? Icons.lan_outlined : Icons.vpn_lock_outlined,
              label: 'Режим',
              value: s.proxy ? 'SOCKS5 на 127.0.0.1:${CoreScope.of(context).settings.socksPort}' : 'VPN для устройства',
              color: colors.onContainer,
            ),
          ],
        ),
      ),
    );
  }
}

/// Exit location in the status card: flag, country and city, then IP and network.
class _Location extends StatelessWidget {
  const _Location({required this.geo, required this.color});
  final GeoInfo geo;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final text = Theme.of(context).textTheme;
    final flag = geo.flag;
    return Row(
      children: [
        SizedBox(
          width: 36,
          child: flag.isEmpty
              ? Icon(Icons.public, size: 28, color: color.withValues(alpha: 0.8))
              : Text(flag, style: const TextStyle(fontSize: 28)),
        ),
        const SizedBox(width: 8),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                geo.place,
                style: text.titleMedium?.copyWith(color: color),
                overflow: TextOverflow.ellipsis,
              ),
              Text(
                [geo.ip, geo.org].where((p) => p.isNotEmpty).join(' · '),
                style: text.bodySmall?.copyWith(
                  color: color.withValues(alpha: 0.8),
                  fontFeatures: const [FontFeature.tabularFigures()],
                ),
                overflow: TextOverflow.ellipsis,
              ),
            ],
          ),
        ),
      ],
    );
  }
}

class _Fact extends StatelessWidget {
  const _Fact({required this.icon, required this.label, required this.value, required this.color});
  final IconData icon;
  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final text = Theme.of(context).textTheme;
    return Row(
      children: [
        Icon(icon, size: 18, color: color.withValues(alpha: 0.8)),
        const SizedBox(width: 8),
        Text('$label  ', style: text.labelLarge?.copyWith(color: color.withValues(alpha: 0.8))),
        Expanded(
          child: Text(
            value,
            style: text.bodyMedium?.copyWith(color: color),
            overflow: TextOverflow.ellipsis,
          ),
        ),
      ],
    );
  }
}

class _StationCard extends StatelessWidget {
  const _StationCard({required this.station, required this.state});
  final Station? station;
  final ConnState state;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final s = station;
    return Card.filled(
      color: scheme.surfaceContainerHigh,
      clipBehavior: Clip.antiAlias,
      child: ListTile(
        contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
        leading: CircleAvatar(
          backgroundColor: scheme.secondaryContainer,
          foregroundColor: scheme.onSecondaryContainer,
          child: const Icon(Icons.speaker),
        ),
        title: Text(s?.label ?? 'Колонка не выбрана'),
        subtitle: Text(
          s == null
              ? ''
              : [
                  if (s.speaker.isNotEmpty) 'звонок на «${s.speaker}»',
                  if (s.exitIp.isNotEmpty) 'IP ${s.exitIp}',
                ].join(' · ').ifEmpty('Через эту колонку пойдёт трафик'),
        ),
        trailing: const Icon(Icons.unfold_more),
        onTap: state.running
            ? () => showMessage(context, 'Сначала отключите соединение')
            : () => chooseStation(context),
      ),
    );
  }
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
      minimumSize: const Size.fromHeight(64),
      shape: const StadiumBorder(),
      textStyle: Theme.of(context).textTheme.titleMedium,
      backgroundColor: state.running ? scheme.surfaceContainerHighest : scheme.primary,
      foregroundColor: state.running ? scheme.onSurface : scheme.onPrimary,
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
        const SizedBox(height: 24),
        Center(
          child: Container(
            width: 96,
            height: 96,
            decoration: BoxDecoration(color: scheme.primaryContainer, borderRadius: BorderRadius.circular(32)),
            child: Icon(Icons.speaker, size: 48, color: scheme.onPrimaryContainer),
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

extension on String {
  String ifEmpty(String other) => isEmpty ? other : this;
}

import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import '../core.dart';
import '../main.dart';
import 'stations.dart';

class SettingsPage extends StatelessWidget {
  const SettingsPage({super.key});

  @override
  Widget build(BuildContext context) {
    final core = CoreScope.of(context);
    final s = core.settings;
    final perApp = switch (s.perAppMode) {
      'exclude' => 'Кроме выбранных: ${s.perAppPackages.length}',
      'include' => 'Только выбранные: ${s.perAppPackages.length}',
      _ => 'Все приложения',
    };
    Future<void> set(String key, Object value) => runWithMessage(context, () async {
      await core.set(key, value);
      return null;
    });
    return Scaffold(
      appBar: AppBar(title: const Text('Настройки')),
      body: ListView(
        padding: const EdgeInsets.only(bottom: 24),
        children: [
          const _Header('Режим'),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
            child: SegmentedButton<String>(
              segments: const [
                ButtonSegment(value: 'vpn', icon: Icon(Icons.vpn_lock_outlined), label: Text('VPN')),
                ButtonSegment(value: 'proxy', icon: Icon(Icons.lan_outlined), label: Text('Прокси')),
              ],
              selected: {s.mode},
              onSelectionChanged: (v) => set('mode', v.first),
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
            child: Text(
              s.mode == 'vpn'
                  ? 'Весь трафик выбранных приложений идёт через колонку.'
                  : 'Только SOCKS5-прокси на 127.0.0.1:${s.socksPort} — для приложений, где его можно указать.',
              style: Theme.of(context).textTheme.bodySmall
                  ?.copyWith(color: Theme.of(context).colorScheme.onSurfaceVariant),
            ),
          ),
          const _Header('Маршрутизация'),
          ListTile(
            leading: const Icon(Icons.apps),
            title: const Text('Приложения'),
            subtitle: Text(perApp),
            trailing: const Icon(Icons.chevron_right),
            enabled: s.mode == 'vpn',
            onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const AppsPage())),
          ),
          SwitchListTile(
            secondary: const Icon(Icons.router_outlined),
            title: const Text('Обход локальной сети'),
            subtitle: const Text('Адреса 10/8, 172.16/12, 192.168/16 идут напрямую'),
            value: s.bypassLan,
            onChanged: s.mode == 'vpn' ? (v) => set('bypassLan', v) : null,
          ),
          ListTile(
            leading: const Icon(Icons.numbers),
            title: const Text('Порт SOCKS5'),
            subtitle: Text('${s.socksPort}'),
            onTap: () async {
              final value = await askText(context, title: 'Порт SOCKS5', initial: '${s.socksPort}', hint: '1024–65535');
              final port = int.tryParse(value ?? '');
              if (value == null || !context.mounted) return;
              if (port == null || port < 1024 || port > 65535) {
                showMessage(context, 'Порт от 1024 до 65535');
                return;
              }
              await set('socksPort', port);
            },
          ),
          const _Header('Журнал'),
          ListTile(
            leading: const Icon(Icons.receipt_long_outlined),
            title: const Text('Логи'),
            trailing: const Icon(Icons.chevron_right),
            onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const LogsPage())),
          ),
          SwitchListTile(
            secondary: const Icon(Icons.history),
            title: const Text('Сохранять лог после отключения'),
            value: s.keepLog,
            onChanged: (v) => set('keepLog', v),
          ),
          const _Header('Для разработчиков'),
          SwitchListTile(
            secondary: const Icon(Icons.map_outlined),
            title: const Text('Демо-режим'),
            subtitle: const Text('Фейковые колонки и подключение для проверки карты. VPN не запускается'),
            value: core.demo,
            onChanged: (v) => runWithMessage(context, () async {
              await core.setDemo(v);
              return v ? 'Демо-режим: подключайтесь на главном экране' : 'Демо-режим выключен';
            }),
          ),
          const _Header('О приложении'),
          ListTile(
            leading: const Icon(Icons.system_update_outlined),
            title: const Text('YaRTC'),
            subtitle: Text('Версия ${core.version} · проверить обновления'),
            onTap: () => checkForUpdate(context),
          ),
          ListTile(
            leading: const Icon(Icons.code),
            title: const Text('GitHub'),
            subtitle: const Text('openlibrecommunity/YaRTC'),
            onTap: () => core.openUrl('https://github.com/openlibrecommunity/YaRTC'),
          ),
          const ListTile(
            leading: Icon(Icons.public),
            title: Text('Карта и флаги'),
            subtitle: Text('Natural Earth (общественное достояние) · флаги Twemoji, © Twitter и авторы, CC BY 4.0'),
          ),
          ListTile(
            leading: const Icon(Icons.send_outlined),
            title: const Text('Telegram'),
            subtitle: const Text('@openlibrecommunity'),
            onTap: () => core.openUrl('https://t.me/openlibrecommunity'),
          ),
        ],
      ),
    );
  }
}

class _Header extends StatelessWidget {
  const _Header(this.text);
  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(16, 20, 16, 4),
    child: Text(
      text,
      style: Theme.of(context).textTheme.titleSmall?.copyWith(color: Theme.of(context).colorScheme.primary),
    ),
  );
}

/// Per-app routing: all apps, all except the chosen ones, or only them.
class AppsPage extends StatefulWidget {
  const AppsPage({super.key});

  @override
  State<AppsPage> createState() => _AppsPageState();
}

class _AppsPageState extends State<AppsPage> {
  Future<List<AppInfo>>? apps;
  String query = '';

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    apps ??= CoreScope.read(context).apps();
  }

  @override
  Widget build(BuildContext context) {
    final core = CoreScope.of(context);
    final s = core.settings;
    Future<void> set(String key, Object value) => runWithMessage(context, () async {
      await core.set(key, value);
      return null;
    });
    return Scaffold(
      appBar: AppBar(title: const Text('Приложения')),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
            child: SegmentedButton<String>(
              segments: const [
                ButtonSegment(value: 'all', label: Text('Все')),
                ButtonSegment(value: 'exclude', label: Text('Кроме')),
                ButtonSegment(value: 'include', label: Text('Только')),
              ],
              selected: {s.perAppMode},
              onSelectionChanged: (v) => set('perAppMode', v.first),
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
            child: SearchBar(
              hintText: 'Поиск',
              leading: const Icon(Icons.search),
              elevation: const WidgetStatePropertyAll(0),
              onChanged: (v) => setState(() => query = v.trim().toLowerCase()),
            ),
          ),
          Expanded(
            child: FutureBuilder(
              future: apps,
              builder: (context, snapshot) {
                final list = snapshot.data;
                if (list == null) return const Center(child: CircularProgressIndicator());
                final shown = [
                  for (final a in list)
                    if (query.isEmpty || a.label.toLowerCase().contains(query) || a.package.contains(query)) a,
                ];
                final enabled = s.perAppMode != 'all';
                return ListView.builder(
                  itemCount: shown.length,
                  itemBuilder: (context, i) {
                    final a = shown[i];
                    final checked = s.perAppPackages.contains(a.package);
                    return CheckboxListTile(
                      enabled: enabled,
                      secondary: a.icon == null
                          ? const Icon(Icons.android)
                          : Image.memory(a.icon!, width: 40, height: 40, gaplessPlayback: true),
                      title: Text(a.label),
                      subtitle: Text(a.package, maxLines: 1, overflow: TextOverflow.ellipsis),
                      value: checked,
                      onChanged: (v) {
                        final next = {...s.perAppPackages};
                        v == true ? next.add(a.package) : next.remove(a.package);
                        set('perAppPackages', next.toList());
                      },
                    );
                  },
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

/// The connection log, refreshed every second while open.
class LogsPage extends StatefulWidget {
  const LogsPage({super.key});

  @override
  State<LogsPage> createState() => _LogsPageState();
}

class _LogsPageState extends State<LogsPage> {
  List<LogLine> lines = const [];
  Timer? timer;

  @override
  void initState() {
    super.initState();
    timer = Timer.periodic(const Duration(seconds: 1), (_) => load());
    WidgetsBinding.instance.addPostFrameCallback((_) => load());
  }

  @override
  void dispose() {
    timer?.cancel();
    super.dispose();
  }

  Future<void> load() async {
    final next = await CoreScope.read(context).logs();
    if (mounted) setState(() => lines = next);
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    Color colorOf(String level) => switch (level) {
      'ERR' => scheme.error,
      'WARN' => scheme.tertiary,
      'CORE' => scheme.onSurfaceVariant,
      _ => scheme.onSurface,
    };
    return Scaffold(
      appBar: AppBar(
        title: const Text('Логи'),
        actions: [
          IconButton(
            tooltip: 'Копировать',
            icon: const Icon(Icons.copy),
            onPressed: () async {
              await Clipboard.setData(
                ClipboardData(text: lines.map((l) => '${l.time} [${l.level}] ${l.message}').join('\n')),
              );
              if (context.mounted) showMessage(context, 'Скопировано');
            },
          ),
          IconButton(
            tooltip: 'Очистить',
            icon: const Icon(Icons.delete_sweep_outlined),
            onPressed: () async {
              await CoreScope.read(context).clearLogs();
              await load();
            },
          ),
        ],
      ),
      body: lines.isEmpty
          ? Center(
              child: Text('Пусто', style: TextStyle(color: scheme.onSurfaceVariant)),
            )
          : ListView.builder(
              reverse: true,
              padding: const EdgeInsets.all(16),
              itemCount: lines.length,
              itemBuilder: (context, i) {
                final l = lines[lines.length - 1 - i];
                return Padding(
                  padding: const EdgeInsets.symmetric(vertical: 2),
                  child: SelectableText.rich(
                    TextSpan(
                      style: const TextStyle(fontFamily: 'monospace', fontSize: 12.5, height: 1.4),
                      children: [
                        TextSpan(
                          text: '${l.time} ',
                          style: TextStyle(color: scheme.outline),
                        ),
                        TextSpan(
                          text: l.message,
                          style: TextStyle(color: colorOf(l.level)),
                        ),
                      ],
                    ),
                  ),
                );
              },
            ),
    );
  }
}

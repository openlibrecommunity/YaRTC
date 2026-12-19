import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import 'core.dart';
import 'screens/home.dart';
import 'screens/login.dart';
import 'screens/settings.dart';
import 'theme.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
  runApp(YartcApp(core: Core()));
}

/// Gives the widgets below access to the one [Core].
class CoreScope extends InheritedNotifier<Core> {
  const CoreScope({super.key, required Core core, required super.child}) : super(notifier: core);

  static Core of(BuildContext context) => context.dependOnInheritedWidgetOfExactType<CoreScope>()!.notifier!;

  /// The core without subscribing to its changes, for callbacks.
  static Core read(BuildContext context) => context.getInheritedWidgetOfExactType<CoreScope>()!.notifier!;
}

class YartcApp extends StatelessWidget {
  const YartcApp({super.key, required this.core});
  final Core core;

  @override
  Widget build(BuildContext context) {
    return CoreScope(
      core: core,
      child: ValueListenableBuilder<SystemPalette?>(
        valueListenable: core.systemPalette,
        builder: (context, system, _) => MaterialApp(
          title: 'YaRTC',
          debugShowCheckedModeBanner: false,
          theme: buildTheme(Brightness.light, system: system),
          darkTheme: buildTheme(Brightness.dark, system: system),
          home: const Shell(),
        ),
      ),
    );
  }
}

class Shell extends StatefulWidget {
  const Shell({super.key});

  @override
  State<Shell> createState() => _ShellState();
}

class _ShellState extends State<Shell> {
  int tab = 0;
  final subscriptions = <StreamSubscription<Object?>>[];
  bool updateChecked = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (subscriptions.isNotEmpty) return;
    final core = CoreScope.read(context);
    subscriptions
      ..add(
        core.pairLinks.listen((link) {
          if (mounted) pairStation(context, link, external: true);
        }),
      )
      ..add(
        core.toasts.listen((text) {
          if (mounted) showMessage(context, text);
        }),
      );
    if (!updateChecked) {
      updateChecked = true;
      checkForUpdate(context, quiet: true);
    }
  }

  @override
  void dispose() {
    for (final s in subscriptions) {
      s.cancel();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    const pages = [HomePage(), SettingsPage()];
    return PopScope(
      canPop: tab == 0,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) setState(() => tab = 0);
      },
      child: Scaffold(
        body: AnimatedSwitcher(
          duration: const Duration(milliseconds: 300),
          switchInCurve: enter,
          transitionBuilder: (child, animation) => FadeTransition(opacity: animation, child: child),
          child: KeyedSubtree(key: ValueKey(tab), child: pages[tab]),
        ),
        bottomNavigationBar: NavigationBar(
          selectedIndex: tab,
          onDestinationSelected: (i) => setState(() => tab = i),
          destinations: const [
            NavigationDestination(
              icon: Icon(Icons.shield_outlined),
              selectedIcon: Icon(Icons.shield),
              label: 'Подключение',
            ),
            NavigationDestination(
              icon: Icon(Icons.settings_outlined),
              selectedIcon: Icon(Icons.settings),
              label: 'Настройки',
            ),
          ],
        ),
      ),
    );
  }
}

void showMessage(BuildContext context, String text) {
  final messenger = ScaffoldMessenger.maybeOf(context);
  messenger?.hideCurrentSnackBar();
  messenger?.showSnackBar(SnackBar(content: Text(text)));
}

/// Runs [action] and shows its result or error as a snackbar.
Future<void> runWithMessage(BuildContext context, Future<String?> Function() action) async {
  try {
    final message = await action();
    if (message != null && context.mounted) showMessage(context, message);
  } catch (e) {
    if (context.mounted) showMessage(context, errorText(e));
  }
}

/// Confirms the station's fingerprint, claims it, and signs in first when needed.
/// Pairs a station from a yartc://pair link. [external] links came from
/// another app (a QR scanner, a browser) and may only point at the local
/// network; a link typed or pasted in the app may point anywhere, after a
/// warning that shows the full address.
Future<void> pairStation(BuildContext context, String link, {bool external = false}) async {
  final core = CoreScope.read(context);
  if (core.state.running) {
    showMessage(context, 'Сначала отключите соединение');
    return;
  }
  final PairLinkInfo info;
  try {
    info = await core.pairInspect(link.trim());
  } catch (e) {
    if (context.mounted) showMessage(context, errorText(e));
    return;
  }
  if (!context.mounted) return;
  if (external && !info.local) {
    showMessage(
      context,
      'Ссылка из другого приложения ведёт на внешний адрес. Добавьте колонку вручную, если доверяете ей.',
    );
    return;
  }
  final pin = info.pin;
  final groups = [for (var i = 0; i < pin.length; i += 8) pin.substring(i, (i + 8).clamp(0, pin.length))];
  final ok = await showDialog<bool>(
    context: context,
    builder: (context) => AlertDialog(
      icon: Icon(info.local ? Icons.link : Icons.warning_amber),
      title: Text(info.local ? 'Привязать колонку?' : 'Привязать сервер?'),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SelectableText(info.url, style: Theme.of(context).textTheme.titleSmall),
          if (!info.local) ...[
            const SizedBox(height: 8),
            Text(
              'Это адрес не из локальной сети, так выглядит свой сервер (VDS). Привязывайте, '
              'только если он ваш: ему уйдёт токен аккаунта Яндекса.',
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          ],
          const SizedBox(height: 12),
          Text('Сверьте отпечаток с тем, что показывает ${info.local ? 'панель станции' : 'команда yartc-exit pair'}:'),
          const SizedBox(height: 12),
          SelectableText(groups.join(' '), style: const TextStyle(fontFamily: 'monospace', height: 1.5)),
        ],
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('Отмена')),
        FilledButton(onPressed: () => Navigator.pop(context, true), child: const Text('Привязать')),
      ],
    ),
  );
  if (ok != true || !context.mounted) return;
  try {
    final loggedIn = await core.pairPrepare(link.trim(), external: external);
    if (!context.mounted) return;
    if (!loggedIn) {
      showMessage(context, 'Войдите в аккаунт Яндекса, чтобы завершить привязку');
      if (!await signIn(context) || !context.mounted) return;
    }
    final label = await core.pairFinish();
    if (context.mounted) showMessage(context, 'Добавлена: $label');
  } catch (e) {
    if (context.mounted) showMessage(context, errorText(e));
  }
}

Future<void> checkForUpdate(BuildContext context, {bool quiet = false}) async {
  final core = CoreScope.read(context);
  try {
    final release = await core.checkUpdate();
    if (!context.mounted) return;
    if (release == null) {
      if (!quiet) showMessage(context, 'Установлена актуальная версия');
      return;
    }
    final download = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        icon: const Icon(Icons.system_update),
        title: Text('Доступна версия ${release.version}'),
        content: release.notes.isEmpty ? null : SingleChildScrollView(child: Text(release.notes)),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('Позже')),
          FilledButton(onPressed: () => Navigator.pop(context, true), child: const Text('Скачать')),
        ],
      ),
    );
    if (download == true) await core.openUrl(release.url);
  } catch (_) {
    if (!quiet && context.mounted) showMessage(context, 'Не удалось проверить обновления');
  }
}

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import '../core.dart';
import '../main.dart';
import '../widgets/station_image.dart';

/// Paired stations: pick the active one, rename, choose the speaker to call,
/// remove; add new ones from a link or a file.
class _StationMenu extends StatelessWidget {
  const _StationMenu({required this.station});
  final Station station;

  @override
  Widget build(BuildContext context) {
    final core = CoreScope.read(context);
    return PopupMenuButton<String>(
      onSelected: (action) async {
        switch (action) {
          case 'rename':
            final label = await askText(
              context,
              title: 'Название',
              initial: station.label,
              hint: 'Например, Мини 3 на кухне',
            );
            if (label != null && label.trim().isNotEmpty && context.mounted) {
              await runWithMessage(context, () async {
                await core.rename(station.id, label.trim());
                return null;
              });
            }
          case 'speaker':
            final speaker = await chooseSpeaker(context, station.speaker);
            if (speaker != null && context.mounted) {
              await runWithMessage(context, () async {
                await core.setSpeaker(station.id, speaker.trim());
                return speaker.trim().isEmpty ? 'Колонка будет выбрана автоматически' : 'Колонка: ${speaker.trim()}';
              });
            }
          case 'copy':
            await Clipboard.setData(ClipboardData(text: station.exitIp));
            if (context.mounted) showMessage(context, 'Скопировано');
          case 'remove':
            final ok = await showDialog<bool>(
              context: context,
              builder: (context) => AlertDialog(
                icon: const Icon(Icons.delete_outline),
                title: Text('Удалить «${station.label}»?'),
                content: const Text('Чтобы вернуть колонку, её придётся привязать заново.'),
                actions: [
                  TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('Отмена')),
                  FilledButton.tonal(onPressed: () => Navigator.pop(context, true), child: const Text('Удалить')),
                ],
              ),
            );
            if (ok == true && context.mounted) {
              await runWithMessage(context, () async {
                await core.remove(station.id);
                return 'Удалено';
              });
            }
        }
      },
      itemBuilder: (_) => [
        const PopupMenuItem(
          value: 'rename',
          child: ListTile(leading: Icon(Icons.edit_outlined), title: Text('Переименовать')),
        ),
        const PopupMenuItem(
          value: 'speaker',
          child: ListTile(leading: Icon(Icons.speaker_group_outlined), title: Text('Колонка для звонка')),
        ),
        if (station.exitIp.isNotEmpty)
          const PopupMenuItem(
            value: 'copy',
            child: ListTile(leading: Icon(Icons.copy), title: Text('Копировать IP')),
          ),
        const PopupMenuItem(
          value: 'remove',
          child: ListTile(leading: Icon(Icons.delete_outline), title: Text('Удалить')),
        ),
      ],
    );
  }
}

/// A one-field dialog; returns the text, or null when cancelled.
Future<String?> askText(
  BuildContext context, {
  required String title,
  String initial = '',
  String? hint,
  String? help,
}) {
  final controller = TextEditingController(text: initial);
  return showDialog<String>(
    context: context,
    builder: (context) => AlertDialog(
      title: Text(title),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (help != null) ...[Text(help), const SizedBox(height: 16)],
          TextField(
            controller: controller,
            autofocus: true,
            decoration: InputDecoration(hintText: hint),
            onSubmitted: (v) => Navigator.pop(context, v),
          ),
        ],
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: const Text('Отмена')),
        FilledButton(onPressed: () => Navigator.pop(context, controller.text), child: const Text('Сохранить')),
      ],
    ),
  );
}

/// Bottom sheet that lists the paired stations to choose the active one;
/// [only] narrows it to some of them (those in a region tapped on the map).
Future<void> chooseStation(BuildContext context, {List<Station>? only, String? title}) {
  return showModalBottomSheet<void>(
    context: context,
    builder: (sheetContext) {
      final core = CoreScope.of(sheetContext);
      return SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Text(title ?? 'Через что выходить', style: Theme.of(sheetContext).textTheme.titleLarge),
            ),
            for (final s in only ?? core.stations)
              ListTile(
                contentPadding: const EdgeInsets.fromLTRB(16, 0, 4, 0),
                leading: Stack(
                  clipBehavior: Clip.none,
                  children: [
                    StationImage(name: s.modelName, server: s.isServer, size: 44),
                    if (s.id == core.active?.id)
                      Positioned(
                        right: -2,
                        bottom: -2,
                        child: Icon(Icons.check_circle, size: 18, color: Theme.of(sheetContext).colorScheme.primary),
                      ),
                  ],
                ),
                title: Text(s.label),
                subtitle: _details(s).isEmpty ? null : Text(_details(s)),
                trailing: _StationMenu(station: s),
                onTap: () async {
                  Navigator.pop(sheetContext);
                  await runWithMessage(context, () async {
                    await core.select(s.id);
                    return null;
                  });
                },
              ),
            if (only == null)
              ListTile(
                leading: const Icon(Icons.add),
                title: const Text('Добавить колонку'),
                onTap: () {
                  Navigator.pop(sheetContext);
                  addStation(context);
                },
              ),
            const SizedBox(height: 8),
          ],
        ),
      );
    },
  );
}

/// Ways to add a station: the yartc:// link (usually opened by the camera from
/// the installer's QR code) or a config file.
Future<void> addStation(BuildContext context) {
  final core = CoreScope.read(context);
  return showModalBottomSheet<void>(
    context: context,
    builder: (sheetContext) => SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text('Добавить колонку', style: Theme.of(sheetContext).textTheme.titleLarge),
          const Padding(
            padding: EdgeInsets.fromLTRB(24, 8, 24, 8),
            child: Text('Проще всего — отсканировать камерой телефона QR-код, который показывает установщик в конце.'),
          ),
          ListTile(
            leading: const Icon(Icons.link),
            title: const Text('Вставить ссылку подключения'),
            subtitle: const Text('yartc://pair?…'),
            onTap: () async {
              Navigator.pop(sheetContext);
              final clip = await Clipboard.getData(Clipboard.kTextPlain);
              if (!context.mounted) return;
              final initial = (clip?.text ?? '').startsWith('yartc://') ? clip!.text! : '';
              final link = await askText(
                context,
                title: 'Ссылка подключения',
                initial: initial,
                hint: 'yartc://pair?url=…',
              );
              if (link != null && link.trim().isNotEmpty && context.mounted) await pairStation(context, link.trim());
            },
          ),
          ListTile(
            leading: const Icon(Icons.file_open_outlined),
            title: const Text('Импорт файла'),
            subtitle: const Text('Конфигурация колонки или cloud.json'),
            onTap: () {
              Navigator.pop(sheetContext);
              runWithMessage(context, core.importFile);
            },
          ),
          const SizedBox(height: 8),
        ],
      ),
    ),
  );
}

String _details(Station s) => [
  if (s.isServer) 'Сервер',
  if (s.exitIp.isNotEmpty) 'IP ${s.exitIp}',
  if (s.speaker.isNotEmpty) 'звонок на «${s.speaker}»',
].join(' · ');

/// Asks which speaker Alice should call: one of the account's, picked from
/// the list, or a name typed by hand. Returns '' for automatic, null if the
/// user backed out.
Future<String?> chooseSpeaker(BuildContext context, String current) async {
  final core = CoreScope.read(context);
  const manual = '\u0000manual';
  final picked = await showModalBottomSheet<String>(
    context: context,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (sheetContext) => SafeArea(
      child: FutureBuilder<List<String>>(
        future: core.speakers(),
        builder: (context, snap) {
          final scheme = Theme.of(context).colorScheme;
          final names = snap.data ?? const <String>[];
          Widget tile(String value, String title, {String? subtitle, IconData? icon}) => ListTile(
            leading: icon != null ? Icon(icon) : StationImage(name: value, size: 40),
            title: Text(title),
            subtitle: subtitle == null ? null : Text(subtitle),
            trailing: value == current ? Icon(Icons.check, color: scheme.primary) : null,
            onTap: () => Navigator.pop(sheetContext, value),
          );
          return Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(24, 0, 24, 8),
                child: Text('Колонка для звонка', style: Theme.of(context).textTheme.titleLarge),
              ),
              if (snap.connectionState != ConnectionState.done)
                const Padding(
                  padding: EdgeInsets.all(24),
                  child: Center(child: CircularProgressIndicator()),
                )
              else if (snap.hasError)
                Padding(
                  padding: const EdgeInsets.fromLTRB(24, 0, 24, 8),
                  child: Text(
                    'Не удалось получить колонки аккаунта: ${errorText(snap.error!)}',
                    style: TextStyle(color: scheme.error),
                  ),
                )
              else if (names.isEmpty)
                const Padding(
                  padding: EdgeInsets.fromLTRB(24, 0, 24, 8),
                  child: Text('На аккаунте нет колонок, которые умеют звонить.'),
                ),
              for (final n in names) tile(n, n),
              if (current.isNotEmpty && !names.contains(current))
                tile(current, current, subtitle: 'Указана вручную, на аккаунте не найдена', icon: Icons.help_outline),
              tile('', 'Автоматически', subtitle: 'Если на аккаунте одна колонка', icon: Icons.auto_awesome_outlined),
              tile(manual, 'Вписать имя', icon: Icons.edit_outlined),
            ],
          );
        },
      ),
    ),
  );
  if (picked != manual || !context.mounted) return picked;
  return askText(context, title: 'Колонка для звонка', initial: current, hint: 'Точное имя в Доме с Алисой');
}

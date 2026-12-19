import 'dart:io';

import 'package:flutter_svg/flutter_svg.dart';
import 'package:material_ui/material_ui.dart';

import '../core.dart';
import '../main.dart';
import 'login.dart';

Future<void> signInFromHome(BuildContext context) => signIn(context);

/// The account avatar in the app bar; opens the account sheet.
class AccountButton extends StatelessWidget {
  const AccountButton({super.key});

  @override
  Widget build(BuildContext context) {
    final account = CoreScope.of(context).account;
    return IconButton(
      tooltip: account == null ? 'Войти в Яндекс' : 'Аккаунт',
      onPressed: () => account == null ? signIn(context) : showAccount(context),
      icon: account == null ? const Icon(Icons.account_circle_outlined) : Avatar(account: account, radius: 16),
    );
  }
}

/// The Yandex avatar, with the Plus ring when the account has a subscription.
class Avatar extends StatelessWidget {
  const Avatar({super.key, required this.account, this.radius = 20});
  final Account account;
  final double radius;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final path = account.avatar;
    final file = path == null ? null : File(path);
    final hasImage = file != null && file.existsSync();
    final initial = account.displayName.isEmpty ? '?' : account.displayName.characters.first.toUpperCase();
    final avatar = CircleAvatar(
      key: ValueKey(account.avatarStamp),
      radius: radius,
      backgroundColor: scheme.primaryContainer,
      foregroundColor: scheme.onPrimaryContainer,
      backgroundImage: hasImage ? FileImage(file) : null,
      onBackgroundImageError: hasImage ? (_, _) {} : null,
      child: hasImage ? null : Text(initial, style: TextStyle(fontSize: radius * 0.9)),
    );
    if (!account.hasPlus) return avatar;
    return Container(
      padding: EdgeInsets.all(radius / 8),
      decoration: const BoxDecoration(
        shape: BoxShape.circle,
        // The colours of the Plus mark.
        gradient: SweepGradient(colors: [Color(0xFFFF5C4D), Color(0xFFEB469F), Color(0xFF8341EF), Color(0xFFFF5C4D)]),
      ),
      child: avatar,
    );
  }
}

Future<void> showAccount(BuildContext context) {
  return showModalBottomSheet<void>(
    context: context,
    builder: (sheetContext) {
      final core = CoreScope.of(sheetContext);
      final account = core.account;
      final text = Theme.of(sheetContext).textTheme;
      if (account == null) return const SizedBox(height: 120);
      return SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Avatar(account: account, radius: 36),
            const SizedBox(height: 12),
            Text(account.displayName, style: text.titleLarge),
            if (account.login.isNotEmpty && account.login != account.displayName)
              Text(account.login, style: text.bodyMedium),
            if (account.hasPlus) ...[
              const SizedBox(height: 8),
              Chip(
                avatar: SvgPicture.asset('assets/plus.svg', width: 18, height: 18),
                label: const Text('Яндекс Плюс'),
              ),
            ],
            const SizedBox(height: 8),
            ListTile(
              leading: const Icon(Icons.cloud_upload_outlined),
              title: const Text('Экспорт cloud.json'),
              subtitle: Text(
                account.cloudSent
                    ? 'Сохранён; установщик заберёт его по ADB'
                    : 'Подготовить профиль для установщика (go run ./cmd/yartc-cloud pull)',
              ),
              onTap: () =>
                  runWithMessage(sheetContext, () async => 'Сохранено: ${(await core.exportCloud()).split('/').last}'),
            ),
            ListTile(
              leading: const Icon(Icons.file_open_outlined),
              title: const Text('Импорт файла'),
              subtitle: const Text('cloud.json или конфигурация колонки'),
              onTap: () => runWithMessage(sheetContext, core.importFile),
            ),
            ListTile(
              leading: Icon(Icons.logout, color: Theme.of(sheetContext).colorScheme.error),
              title: const Text('Выйти'),
              onTap: () async {
                Navigator.pop(sheetContext);
                await runWithMessage(context, () async {
                  await core.logout();
                  return 'Вы вышли из аккаунта';
                });
              },
            ),
            const SizedBox(height: 8),
          ],
        ),
      );
    },
  );
}

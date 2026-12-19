import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../core.dart';
import '../main.dart';
import '../widgets/qr.dart';

/// Signs in to Yandex with a magic link: the sheet shows it as a QR code for
/// another device and as a button for this one, and polls until Yandex
/// confirms. Returns whether the account is signed in.
Future<bool> signIn(BuildContext context) async {
  // A second tap while the link is being fetched or the sheet is open would
  // stack another sheet and replace the login session of the first.
  if (_signingIn) return false;
  _signingIn = true;
  try {
    return await _signIn(context);
  } finally {
    _signingIn = false;
  }
}

bool _signingIn = false;

Future<bool> _signIn(BuildContext context) async {
  final core = CoreScope.read(context);
  if (core.state.running) {
    showMessage(context, 'Сначала отключите соединение');
    return false;
  }
  final String link;
  try {
    link = await core.loginStart();
  } catch (e) {
    if (context.mounted) showMessage(context, errorText(e));
    return false;
  }
  if (!context.mounted) return false;
  final ok = await showModalBottomSheet<bool>(
    context: context,
    isScrollControlled: true,
    builder: (_) => _LoginSheet(core: core, link: link),
  );
  if (ok != true) {
    await core.loginCancel();
    return false;
  }
  await core.refresh();
  if (context.mounted) showMessage(context, 'Вход выполнен');
  return true;
}

class _LoginSheet extends StatefulWidget {
  const _LoginSheet({required this.core, required this.link});
  final Core core;
  final String link;

  @override
  State<_LoginSheet> createState() => _LoginSheetState();
}

class _LoginSheetState extends State<_LoginSheet> {
  Timer? timer;
  String? error;
  bool polling = false;
  int attempts = 0;

  @override
  void initState() {
    super.initState();
    timer = Timer.periodic(const Duration(milliseconds: 2500), (_) => poll());
  }

  @override
  void dispose() {
    timer?.cancel();
    super.dispose();
  }

  Future<void> poll() async {
    if (polling) return;
    if (++attempts > 100) {
      timer?.cancel();
      setState(() => error = 'Время ожидания истекло');
      return;
    }
    polling = true;
    try {
      if (await widget.core.loginPoll() && mounted) Navigator.pop(context, true);
    } catch (e) {
      timer?.cancel();
      if (mounted) setState(() => error = errorText(e));
    } finally {
      polling = false;
    }
  }

  bool get yandexLink {
    final uri = Uri.tryParse(widget.link);
    final host = uri?.host.toLowerCase() ?? '';
    return uri?.scheme == 'https' &&
        (host == 'yandex.ru' || host.endsWith('.yandex.ru') || host == 'yandex.com' || host.endsWith('.yandex.com'));
  }

  @override
  Widget build(BuildContext context) {
    final text = Theme.of(context).textTheme;
    final scheme = Theme.of(context).colorScheme;
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(24, 0, 24, 24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text('Вход в Яндекс', style: text.headlineSmall),
            const SizedBox(height: 8),
            Text(
              'Отсканируйте код телефоном, где выполнен вход в Яндекс, или откройте ссылку на этом устройстве.',
              textAlign: TextAlign.center,
              style: text.bodyMedium?.copyWith(color: scheme.onSurfaceVariant),
            ),
            const SizedBox(height: 20),
            QrView(data: widget.link, size: 216),
            const SizedBox(height: 20),
            if (error != null) ...[
              Text(
                error!,
                style: text.bodyMedium?.copyWith(color: scheme.error),
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: 12),
            ] else
              Padding(
                padding: const EdgeInsets.only(bottom: 12),
                child: Row(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    const SizedBox.square(dimension: 16, child: CircularProgressIndicator(strokeWidth: 2)),
                    const SizedBox(width: 12),
                    Text('Жду подтверждения…', style: text.bodyMedium),
                  ],
                ),
              ),
            SizedBox(
              width: double.infinity,
              child: FilledButton.icon(
                onPressed: yandexLink ? () => widget.core.openUrl(widget.link) : null,
                icon: const Icon(Icons.open_in_browser),
                label: const Text('Открыть в браузере'),
              ),
            ),
            const SizedBox(height: 8),
            SizedBox(
              width: double.infinity,
              child: OutlinedButton(onPressed: () => Navigator.pop(context, false), child: const Text('Отмена')),
            ),
          ],
        ),
      ),
    );
  }
}

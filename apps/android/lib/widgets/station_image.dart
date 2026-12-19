import 'package:material_ui/material_ui.dart';

/// Renders of the Yandex Station models, as the Дом с Алисой app shows them.
/// The model is guessed from the station's or speaker's name; the Мини 3
/// stands in when nothing matches.
String stationAsset(String name) {
  final n = name.toLowerCase().replaceAll('ё', 'е');
  bool has(List<String> words) => words.any(n.contains);
  final model = switch (n) {
    _ when has(['мини 3 про', 'мини 3 pro', 'mini 3 pro', 'мини3 про']) => 'mini3_pro',
    _ when has(['мини 3', 'мини3', 'mini 3', 'mini3']) => 'mini3',
    _ when has(['мини 2', 'мини2', 'mini 2', 'mini2']) => 'mini2',
    _ when has(['мини', 'mini']) => 'mini',
    _ when has(['лайт 2', 'лайт2', 'lite 2', 'lite2']) => 'lite2',
    _ when has(['лайт', 'lite', 'light']) => 'lite',
    _ when has(['миди', 'midi']) => 'midi',
    _ when has(['макс', 'max']) => 'max',
    _ when has(['стрит', 'street']) => 'street',
    _ when has(['станция 2', 'station 2', 'станция2']) => 'station2',
    _ => 'mini3',
  };
  return 'assets/stations/$model.webp';
}

/// A station render, or a server glyph when the receiver runs on a VDS.
class StationImage extends StatelessWidget {
  const StationImage({super.key, required this.name, this.size = 48, this.server = false});
  final String name;
  final double size;
  final bool server;

  @override
  Widget build(BuildContext context) {
    if (server) {
      final scheme = Theme.of(context).colorScheme;
      return SizedBox.square(
        dimension: size,
        child: Center(
          child: Container(
            width: size * 0.84,
            height: size * 0.84,
            decoration: BoxDecoration(
              color: scheme.secondaryContainer,
              borderRadius: BorderRadius.circular(size * 0.26),
            ),
            child: Icon(Icons.dns_rounded, size: size * 0.5, color: scheme.onSecondaryContainer),
          ),
        ),
      );
    }
    return Image.asset(
      stationAsset(name),
      width: size,
      height: size,
      fit: BoxFit.contain,
      filterQuality: FilterQuality.medium,
    );
  }
}

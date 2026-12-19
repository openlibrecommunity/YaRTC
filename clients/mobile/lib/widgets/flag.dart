import 'package:flutter_svg/flutter_svg.dart';
import 'package:material_ui/material_ui.dart';

/// A country's flag drawn by Twemoji (CC BY 4.0), the same on every phone
/// rather than whatever the system emoji font has; nothing for an unknown code.
class Flag extends StatelessWidget {
  const Flag(this.countryCode, {super.key, this.size = 24});

  /// ISO 3166-1 alpha-2.
  final String countryCode;
  final double size;

  @override
  Widget build(BuildContext context) {
    final cc = countryCode.toLowerCase();
    if (!RegExp(r'^[a-z]{2}$').hasMatch(cc)) return const SizedBox.shrink();
    return SvgPicture.asset(
      'assets/flags/$cc.svg',
      width: size,
      height: size,
      errorBuilder: (_, _, _) => const SizedBox.shrink(),
    );
  }
}

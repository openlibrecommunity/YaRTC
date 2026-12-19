import 'package:material_ui/material_ui.dart';

import 'core.dart';

/// Brand seed: the violet of Alice, used where the system has no Material You
/// palette (Android 10–11). Everything else is derived by Material 3.
const seed = Color(0xFF6C47FF);

/// [system] is the accent of the system UI on Android 12+; the scheme is then
/// built with the same style the system uses, so the app matches the shade,
/// the launcher and other Material You apps (a white accent stays white).
ThemeData buildTheme(Brightness brightness, {SystemPalette? system}) {
  final scheme = ColorScheme.fromSeed(
    seedColor: system?.seed ?? seed,
    brightness: brightness,
    dynamicSchemeVariant: system == null ? DynamicSchemeVariant.tonalSpot : variantOf(system.style),
  );
  final base = ThemeData(colorScheme: scheme, useMaterial3: true, brightness: brightness);
  return base.copyWith(
    scaffoldBackgroundColor: scheme.surface,
    appBarTheme: AppBarTheme(
      backgroundColor: scheme.surface,
      surfaceTintColor: Colors.transparent,
      centerTitle: false,
      titleTextStyle: base.textTheme.titleLarge?.copyWith(color: scheme.onSurface),
    ),
    cardTheme: const CardThemeData(
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.all(Radius.circular(12))),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(minimumSize: const Size(64, 48), textStyle: base.textTheme.labelLarge),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(style: OutlinedButton.styleFrom(minimumSize: const Size(64, 48))),
    listTileTheme: const ListTileThemeData(contentPadding: EdgeInsets.symmetric(horizontal: 16)),
    bottomSheetTheme: const BottomSheetThemeData(showDragHandle: true),
    snackBarTheme: const SnackBarThemeData(behavior: SnackBarBehavior.floating),
    inputDecorationTheme: const InputDecorationTheme(border: OutlineInputBorder()),
    pageTransitionsTheme: const PageTransitionsTheme(
      builders: {TargetPlatform.android: PredictiveBackPageTransitionsBuilder()},
    ),
  );
}

/// Android's ThemeStyle names mapped to Material's scheme variants.
DynamicSchemeVariant variantOf(String style) => switch (style.toUpperCase()) {
  'CONTENT' => DynamicSchemeVariant.content,
  'FIDELITY' => DynamicSchemeVariant.fidelity,
  'VIBRANT' => DynamicSchemeVariant.vibrant,
  'EXPRESSIVE' => DynamicSchemeVariant.expressive,
  'SPRITZ' => DynamicSchemeVariant.neutral,
  'RAINBOW' => DynamicSchemeVariant.rainbow,
  'FRUIT_SALAD' => DynamicSchemeVariant.fruitSalad,
  'MONOCHROMATIC' => DynamicSchemeVariant.monochrome,
  _ => DynamicSchemeVariant.tonalSpot,
};

/// Colors of the tunnel state, in the spirit of VPN apps: green when traffic
/// is protected, amber while connecting, the error color while unprotected.
/// [color] is the accent for the icon and title.
class StatusColors {
  const StatusColors(this.color, this.container, this.onContainer);
  final Color color;
  final Color container;
  final Color onContainer;

  static StatusColors of(BuildContext context, {required bool connected, required bool connecting}) {
    final scheme = Theme.of(context).colorScheme;
    final dark = scheme.brightness == Brightness.dark;
    if (connected) {
      final green = ColorScheme.fromSeed(seedColor: const Color(0xFF2E9D5B), brightness: scheme.brightness);
      return StatusColors(
        dark ? green.primary : const Color(0xFF1E7A43),
        green.primaryContainer,
        green.onPrimaryContainer,
      );
    }
    if (connecting) {
      final amber = ColorScheme.fromSeed(seedColor: const Color(0xFFE0A100), brightness: scheme.brightness);
      return StatusColors(amber.primary, amber.primaryContainer, amber.onPrimaryContainer);
    }
    // Unprotected is the normal resting state: a neutral card with the error
    // color only on the icon and title, not an alarm across the screen.
    return StatusColors(scheme.error, scheme.surfaceContainerHighest, scheme.onSurface);
  }
}

/// Emphasized decelerate easing for elements that enter the screen.
const enter = Cubic(0.05, 0.7, 0.1, 1);
const standard = Cubic(0.2, 0, 0, 1);

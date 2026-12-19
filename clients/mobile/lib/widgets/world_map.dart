import 'dart:math' as math;
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

/// A point on the map: latitude and longitude in degrees.
class MapPoint {
  const MapPoint(this.lat, this.lon);
  final double lat;
  final double lon;

  @override
  bool operator ==(Object other) => other is MapPoint && other.lat == lat && other.lon == lon;

  @override
  int get hashCode => Object.hash(lat, lon);
}

/// Country shapes from Natural Earth 1:50m (public domain), packed by
/// tools in the repository: uint32 rings, then per ring uint16 points and
/// int16 lon×100, lat×100 pairs. Projected once to Web Mercator in [0, 1].

Future<ui.Path> _loadWorld() async {
  final data = await rootBundle.load('assets/world.bin');
  final path = ui.Path();
  var o = 0;
  final rings = data.getUint32(o, Endian.little);
  o += 4;
  for (var r = 0; r < rings; r++) {
    final n = data.getUint16(o, Endian.little);
    o += 2;
    for (var i = 0; i < n; i++) {
      final lon = data.getInt16(o, Endian.little) / 100;
      final lat = data.getInt16(o + 2, Endian.little) / 100;
      o += 4;
      final p = _project(lat, lon);
      i == 0 ? path.moveTo(p.dx, p.dy) : path.lineTo(p.dx, p.dy);
    }
    path.close();
  }
  return path;
}

Offset _project(double lat, double lon) {
  final l = lat.clamp(-85.0, 85.0) * math.pi / 180;
  final y = (1 - math.log(math.tan(math.pi / 4 + l / 2)) / math.pi) / 2;
  return Offset((lon + 180) / 360, y);
}

/// The world in the colours of the theme with a pulsing dot at [target], the
/// way VPN apps show where the traffic comes out. The camera glides between
/// targets; without one it shows the whole world.
class WorldMap extends StatefulWidget {
  const WorldMap({super.key, required this.target, required this.dotColor, this.focusY = 0.32});

  final MapPoint? target;
  final Color dotColor;

  /// Where the dot sits, as a fraction of the height (the panel covers the rest).
  final double focusY;

  @override
  State<WorldMap> createState() => _WorldMapState();
}

class _Camera {
  const _Camera(this.center, this.span);

  /// Centre in projected [0, 1] coordinates.
  final Offset center;

  /// Projected width visible across the screen.
  final double span;

  static _Camera lerp(_Camera a, _Camera b, double t) {
    // Zoom out and back in on long jumps, like a map app would.
    final distance = (a.center - b.center).distance;
    final hop = math.sin(t * math.pi) * distance * 1.2;
    final span = ui.lerpDouble(a.span, b.span, t)! + hop;
    return _Camera(Offset.lerp(a.center, b.center, t)!, span);
  }
}

class _WorldMapState extends State<WorldMap> with TickerProviderStateMixin {
  late final AnimationController pulse = AnimationController(vsync: this, duration: const Duration(milliseconds: 1800))
    ..repeat();
  late final AnimationController move = AnimationController(vsync: this, duration: const Duration(milliseconds: 1200));
  late _Camera from = _cameraFor(widget.target);
  late _Camera to = from;
  ui.Path? world;

  static const _wholeWorld = _Camera(Offset(0.5, 0.42), 1.0);

  _Camera _cameraFor(MapPoint? p) => p == null ? _wholeWorld : _Camera(_project(p.lat, p.lon), 0.075);

  _Camera get camera => _Camera.lerp(from, to, Curves.easeInOutCubic.transform(move.value));

  @override
  void initState() {
    super.initState();
    (_worldFuture ??= _loadWorld()).then((p) {
      if (mounted) setState(() => world = p);
    });
  }

  @override
  void didUpdateWidget(WorldMap old) {
    super.didUpdateWidget(old);
    if (old.target != widget.target) {
      from = camera;
      to = _cameraFor(widget.target);
      move.forward(from: 0);
    }
  }

  @override
  void dispose() {
    pulse.dispose();
    move.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return RepaintBoundary(
      child: AnimatedBuilder(
        animation: Listenable.merge([pulse, move]),
        builder: (context, _) => CustomPaint(
          size: Size.infinite,
          painter: _MapPainter(
            world: world,
            camera: camera,
            target: widget.target,
            pulse: pulse.value,
            focusY: widget.focusY,
            sea: scheme.surfaceContainerLowest,
            land: scheme.surfaceContainerHighest,
            border: scheme.outlineVariant,
            dot: widget.dotColor,
          ),
        ),
      ),
    );
  }
}

Future<ui.Path>? _worldFuture;

class _MapPainter extends CustomPainter {
  _MapPainter({
    required this.world,
    required this.camera,
    required this.target,
    required this.pulse,
    required this.focusY,
    required this.sea,
    required this.land,
    required this.border,
    required this.dot,
  });

  final ui.Path? world;
  final _Camera camera;
  final MapPoint? target;
  final double pulse;
  final double focusY;
  final Color sea;
  final Color land;
  final Color border;
  final Color dot;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.drawRect(Offset.zero & size, Paint()..color = sea);
    final scale = size.width / camera.span;
    final origin = Offset(size.width / 2 - camera.center.dx * scale, size.height * focusY - camera.center.dy * scale);
    final path = world;
    if (path != null) {
      final fill = Paint()..color = land;
      final stroke = Paint()
        ..color = border
        ..style = PaintingStyle.stroke
        ..strokeJoin = StrokeJoin.round
        ..strokeWidth = 1 / scale;
      // The world repeats sideways when zoomed out or near the date line.
      for (final dx in const [-1.0, 0.0, 1.0]) {
        final left = origin.dx + dx * scale;
        if (left > size.width || left + scale < 0) continue;
        canvas.save();
        canvas.translate(left, origin.dy);
        canvas.scale(scale);
        canvas.drawPath(path, fill);
        canvas.drawPath(path, stroke);
        canvas.restore();
      }
    }
    final p = target;
    if (p == null) return;
    final at = origin + _project(p.lat, p.lon) * scale;
    final ring = Paint()..color = dot.withValues(alpha: 0.35 * (1 - pulse));
    canvas.drawCircle(at, 14 + 30 * pulse, ring);
    canvas.drawCircle(at, 22, Paint()..color = dot.withValues(alpha: 0.22));
    canvas.drawCircle(at, 9, Paint()..color = Colors.white);
    canvas.drawCircle(at, 7, Paint()..color = dot);
  }

  @override
  bool shouldRepaint(_MapPainter old) =>
      old.world != world ||
      old.camera.center != camera.center ||
      old.camera.span != camera.span ||
      old.target != target ||
      old.pulse != pulse ||
      old.sea != sea ||
      old.land != land ||
      old.dot != dot;
}

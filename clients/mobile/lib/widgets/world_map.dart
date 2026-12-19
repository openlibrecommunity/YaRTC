import 'dart:convert';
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

/// A first-level region of a country: an oblast, a state, a province.
class MapRegion {
  MapRegion._(this.name, this.countryCode, this._rings, this.bounds, this.path);

  /// In Russian where Natural Earth has it.
  final String name;
  final String countryCode;

  /// Projected rings, x and y interleaved.
  final List<Float32List> _rings;

  /// In projected [0, 1] coordinates.
  final Rect bounds;
  final ui.Path path;

  bool _contains(Offset p) {
    if (!bounds.contains(p)) return false;
    var inside = false;
    for (final r in _rings) {
      for (var i = 0, j = r.length - 2; i < r.length; j = i, i += 2) {
        final yi = r[i + 1], yj = r[j + 1];
        if ((yi > p.dy) != (yj > p.dy) && p.dx < (r[j] - r[i]) * (p.dy - yi) / (yj - yi) + r[i]) inside = !inside;
      }
    }
    return inside;
  }
}

/// Countries and regions, loaded once from the assets:
/// - world.bin: Natural Earth 1:50m countries (tools/pack-world.js);
/// - regions.bin: Natural Earth 1:10m admin-1 regions (tools/pack-regions.js).
/// Both public domain, projected here to Web Mercator in [0, 1].
class MapData {
  MapData._(this.world, this.regions);

  final ui.Path world;
  final List<MapRegion> regions;

  static MapData? loaded;
  static Future<MapData>? _loading;

  static Future<MapData> load() => _loading ??= _load().then((d) => loaded = d);

  /// The smallest region around [p]; Moscow rather than Moscow Oblast.
  MapRegion? regionAt(MapPoint p) => regionAtProjected(project(p.lat, p.lon));

  MapRegion? regionAtProjected(Offset p) {
    final at = Offset(p.dx - p.dx.floorToDouble(), p.dy);
    MapRegion? best;
    for (final r in regions) {
      if (!r._contains(at)) continue;
      if (best == null || r.bounds.width * r.bounds.height < best.bounds.width * best.bounds.height) best = r;
    }
    return best;
  }

  static Future<MapData> _load() async {
    final world = await rootBundle.load('assets/world.bin');
    final regions = await rootBundle.load('assets/regions.bin');
    return MapData._(_readWorld(world), _readRegions(regions));
  }

  static ui.Path _readWorld(ByteData data) {
    final path = ui.Path();
    var o = 0;
    final rings = data.getUint32(o, Endian.little);
    o += 4;
    for (var r = 0; r < rings; r++) {
      final n = data.getUint16(o, Endian.little);
      o += 2;
      for (var i = 0; i < n; i++) {
        final p = project(data.getInt16(o + 2, Endian.little) / 100, data.getInt16(o, Endian.little) / 100);
        o += 4;
        i == 0 ? path.moveTo(p.dx, p.dy) : path.lineTo(p.dx, p.dy);
      }
      path.close();
    }
    return path;
  }

  static List<MapRegion> _readRegions(ByteData data) {
    final bytes = data.buffer.asUint8List(data.offsetInBytes, data.lengthInBytes);
    final out = <MapRegion>[];
    var o = 0;
    final count = data.getUint32(o, Endian.little);
    o += 4;
    for (var k = 0; k < count; k++) {
      final nameLength = data.getUint8(o);
      o += 1;
      final name = utf8.decode(bytes.sublist(o, o + nameLength), allowMalformed: true);
      o += nameLength;
      final cc = String.fromCharCodes(bytes.sublist(o, o + 2));
      o += 2;
      final ringCount = data.getUint16(o, Endian.little);
      o += 2;
      final rings = <Float32List>[];
      final path = ui.Path();
      var left = double.infinity, top = double.infinity, right = -double.infinity, bottom = -double.infinity;
      for (var r = 0; r < ringCount; r++) {
        final n = data.getUint16(o, Endian.little);
        o += 2;
        final ring = Float32List(n * 2);
        for (var i = 0; i < n; i++) {
          final p = project(data.getInt16(o + 2, Endian.little) / 100, data.getInt16(o, Endian.little) / 100);
          o += 4;
          ring[i * 2] = p.dx;
          ring[i * 2 + 1] = p.dy;
          left = math.min(left, p.dx);
          right = math.max(right, p.dx);
          top = math.min(top, p.dy);
          bottom = math.max(bottom, p.dy);
          i == 0 ? path.moveTo(p.dx, p.dy) : path.lineTo(p.dx, p.dy);
        }
        path.close();
        rings.add(ring);
      }
      out.add(MapRegion._(name, cc, rings, Rect.fromLTRB(left, top, right, bottom), path));
    }
    return out;
  }
}

/// Web Mercator in [0, 1].
Offset project(double lat, double lon) {
  final l = lat.clamp(-85.0, 85.0) * math.pi / 180;
  final y = (1 - math.log(math.tan(math.pi / 4 + l / 2)) / math.pi) / 2;
  return Offset((lon + 180) / 360, y);
}

/// A station on the map.
class MapMarker {
  const MapMarker(this.id, this.point, {this.selected = false});
  final String id;
  final MapPoint point;
  final bool selected;

  @override
  bool operator ==(Object other) =>
      other is MapMarker && other.id == id && other.point == point && other.selected == selected;

  @override
  int get hashCode => Object.hash(id, point, selected);
}

/// The world in the colours of the theme with a pulsing dot at [target], the
/// way VPN apps show where the traffic comes out. The camera glides between
/// targets; without one it shows the whole world.
///
/// When [interactive], the map pans and zooms, the regions of the [markers]
/// are tinted, and a tap reports the region under the finger.
class WorldMap extends StatefulWidget {
  const WorldMap({
    super.key,
    required this.target,
    required this.dotColor,
    this.focusY = 0.32,
    this.markers = const [],
    this.interactive = false,
    this.onTapRegion,
    this.onTapMarker,
  });

  final MapPoint? target;
  final Color dotColor;

  /// Where the dot sits, as a fraction of the height (the panel covers the rest).
  final double focusY;

  final List<MapMarker> markers;
  final bool interactive;
  final void Function(MapRegion? region)? onTapRegion;

  /// A tap near a marker picks it, whatever region is under the finger:
  /// cities like Moscow are regions of their own and too small to hit.
  final void Function(String id)? onTapMarker;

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
  MapData? data = MapData.loaded;

  /// Set while the user has moved the map away from the target.
  bool moved = false;
  MapRegion? pressed;

  _Camera? _gestureStart;
  Offset _gestureWorld = Offset.zero;

  static const _wholeWorld = _Camera(Offset(0.5, 0.42), 1.0);
  static const _minSpan = 0.004, _maxSpan = 1.2;

  _Camera _cameraFor(MapPoint? p) => p == null ? _wholeWorld : _Camera(project(p.lat, p.lon), 0.075);

  _Camera get camera => _Camera.lerp(from, to, Curves.easeInOutCubic.transform(move.value));

  @override
  void initState() {
    super.initState();
    if (data == null) {
      MapData.load().then((d) {
        if (mounted) setState(() => data = d);
      });
    }
  }

  @override
  void didUpdateWidget(WorldMap old) {
    super.didUpdateWidget(old);
    if (old.target != widget.target || (old.interactive && !widget.interactive && moved)) recenter();
  }

  void recenter() {
    from = camera;
    to = _cameraFor(widget.target);
    moved = false;
    move.forward(from: 0);
    setState(() {});
  }

  @override
  void dispose() {
    pulse.dispose();
    move.dispose();
    super.dispose();
  }

  Offset _anchor(Size size) => Offset(size.width / 2, size.height * widget.focusY);

  Offset _toWorld(Offset local, Size size, _Camera c) => c.center + (local - _anchor(size)) / (size.width / c.span);

  void _onScaleStart(ScaleStartDetails d, Size size) {
    final c = camera;
    move.stop();
    from = to = c;
    _gestureStart = c;
    _gestureWorld = _toWorld(d.localFocalPoint, size, c);
  }

  void _onScaleUpdate(ScaleUpdateDetails d, Size size) {
    final start = _gestureStart;
    if (start == null) return;
    final span = (start.span / d.scale).clamp(_minSpan, _maxSpan);
    var center = _gestureWorld - (d.localFocalPoint - _anchor(size)) / (size.width / span);
    center = Offset(center.dx - center.dx.floorToDouble(), center.dy.clamp(0.0, 1.0));
    setState(() {
      from = to = _Camera(center, span);
      moved = true;
    });
  }

  void _onTap(TapUpDetails d, Size size) {
    final c = camera;
    final scale = size.width / c.span;
    final origin = _anchor(size) - c.center * scale;
    String? hit;
    var best = 28.0;
    for (final m in widget.markers) {
      final at = _MapPainter._wrap(origin + project(m.point.lat, m.point.lon) * scale, scale, size);
      final d2 = (at - d.localPosition).distance;
      if (d2 < best) {
        best = d2;
        hit = m.id;
      }
    }
    if (hit != null && widget.onTapMarker != null) {
      setState(() => pressed = null);
      widget.onTapMarker!(hit);
      return;
    }
    final map = data;
    if (map == null) return;
    final region = map.regionAtProjected(_toWorld(d.localPosition, size, camera));
    setState(() => pressed = region);
    widget.onTapRegion?.call(region);
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final map = data;
    final tinted = <MapRegion>{};
    MapRegion? selected;
    if (map != null && widget.interactive) {
      for (final m in widget.markers) {
        final r = map.regionAt(m.point);
        if (r == null) continue;
        tinted.add(r);
        if (m.selected) selected = r;
      }
    }
    return LayoutBuilder(
      builder: (context, constraints) {
        final size = constraints.biggest;
        final painted = RepaintBoundary(
          child: AnimatedBuilder(
            animation: Listenable.merge([pulse, move]),
            builder: (context, _) => CustomPaint(
              size: Size.infinite,
              painter: _MapPainter(
                data: map,
                camera: camera,
                target: widget.target,
                markers: widget.interactive ? widget.markers : const [],
                tinted: tinted,
                selected: selected,
                pressed: widget.interactive ? pressed : null,
                pulse: pulse.value,
                focusY: widget.focusY,
                sea: scheme.surfaceContainerLowest,
                land: scheme.surfaceContainerHighest,
                border: scheme.outlineVariant,
                accent: scheme.primary,
                onAccent: scheme.onPrimary,
                dot: widget.dotColor,
              ),
            ),
          ),
        );
        if (!widget.interactive) return painted;
        return Stack(
          children: [
            Positioned.fill(
              child: GestureDetector(
                behavior: HitTestBehavior.opaque,
                onScaleStart: (d) => _onScaleStart(d, size),
                onScaleUpdate: (d) => _onScaleUpdate(d, size),
                onScaleEnd: (_) => _gestureStart = null,
                onTapUp: (d) => _onTap(d, size),
                onDoubleTapDown: (d) {
                  final c = camera;
                  final span = (c.span / 2).clamp(_minSpan, _maxSpan);
                  final world = _toWorld(d.localPosition, size, c);
                  setState(() {
                    from = c;
                    to = _Camera(Offset.lerp(c.center, world, 0.5)!, span);
                    moved = true;
                  });
                  move.forward(from: 0);
                },
                child: painted,
              ),
            ),
            if (moved)
              Positioned(
                left: 12,
                top: MediaQuery.paddingOf(context).top + 8,
                child: IconButton.filledTonal(
                  tooltip: 'Вернуть карту',
                  onPressed: recenter,
                  icon: const Icon(Icons.my_location),
                ),
              ),
          ],
        );
      },
    );
  }
}

class _MapPainter extends CustomPainter {
  _MapPainter({
    required this.data,
    required this.camera,
    required this.target,
    required this.markers,
    required this.tinted,
    required this.selected,
    required this.pressed,
    required this.pulse,
    required this.focusY,
    required this.sea,
    required this.land,
    required this.border,
    required this.accent,
    required this.onAccent,
    required this.dot,
  });

  final MapData? data;
  final _Camera camera;
  final MapPoint? target;
  final List<MapMarker> markers;
  final Set<MapRegion> tinted;
  final MapRegion? selected;
  final MapRegion? pressed;
  final double pulse;
  final double focusY;
  final Color sea;
  final Color land;
  final Color border;
  final Color accent;
  final Color onAccent;
  final Color dot;

  /// Region borders fade in between these spans.
  static const _bordersFrom = 0.16, _bordersFull = 0.09;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.drawRect(Offset.zero & size, Paint()..color = sea);
    final scale = size.width / camera.span;
    final origin = Offset(size.width / 2 - camera.center.dx * scale, size.height * focusY - camera.center.dy * scale);
    final map = data;
    if (map != null) {
      final view = Rect.fromLTWH(-origin.dx / scale, -origin.dy / scale, size.width / scale, size.height / scale);
      final borderAlpha = ((_bordersFrom - camera.span) / (_bordersFrom - _bordersFull)).clamp(0.0, 1.0);
      final fill = Paint()..color = land;
      final stroke = Paint()
        ..color = border
        ..style = PaintingStyle.stroke
        ..strokeJoin = StrokeJoin.round
        ..strokeWidth = 1 / scale;
      final regionStroke = Paint()
        ..color = border.withValues(alpha: border.a * 0.6 * borderAlpha)
        ..style = PaintingStyle.stroke
        ..strokeJoin = StrokeJoin.round
        ..strokeWidth = 0.7 / scale;
      final tint = Paint()..color = accent.withValues(alpha: 0.18);
      final strong = Paint()..color = accent.withValues(alpha: 0.38);
      final outline = Paint()
        ..color = accent
        ..style = PaintingStyle.stroke
        ..strokeJoin = StrokeJoin.round
        ..strokeWidth = 1.5 / scale;
      final press = Paint()..color = border.withValues(alpha: 0.35);
      // The world repeats sideways when zoomed out or near the date line.
      for (final dx in const [-1.0, 0.0, 1.0]) {
        final left = origin.dx + dx * scale;
        if (left > size.width || left + scale < 0) continue;
        canvas.save();
        canvas.translate(left, origin.dy);
        canvas.scale(scale);
        canvas.drawPath(map.world, fill);
        final shifted = view.shift(Offset(-dx, 0));
        if (pressed != null && pressed!.bounds.overlaps(shifted)) canvas.drawPath(pressed!.path, press);
        for (final r in tinted) {
          if (r.bounds.overlaps(shifted)) canvas.drawPath(r.path, r == selected ? strong : tint);
        }
        if (borderAlpha > 0) {
          for (final r in map.regions) {
            if (r.bounds.overlaps(shifted)) canvas.drawPath(r.path, regionStroke);
          }
        }
        canvas.drawPath(map.world, stroke);
        if (selected != null && selected!.bounds.overlaps(shifted)) canvas.drawPath(selected!.path, outline);
        canvas.restore();
      }
    }
    for (final m in markers) {
      final at = _wrap(origin + project(m.point.lat, m.point.lon) * scale, scale, size);
      final r = m.selected ? 9.0 : 6.0;
      canvas.drawCircle(at, r + 2.5, Paint()..color = onAccent);
      canvas.drawCircle(at, r, Paint()..color = accent);
    }
    final p = target;
    if (p == null) return;
    final at = _wrap(origin + project(p.lat, p.lon) * scale, scale, size);
    final ring = Paint()..color = dot.withValues(alpha: 0.35 * (1 - pulse));
    canvas.drawCircle(at, 14 + 30 * pulse, ring);
    canvas.drawCircle(at, 22, Paint()..color = dot.withValues(alpha: 0.22));
    canvas.drawCircle(at, 9, Paint()..color = Colors.white);
    canvas.drawCircle(at, 7, Paint()..color = dot);
  }

  /// The copy of a point that lands on screen, when the world repeats.
  static Offset _wrap(Offset at, double scale, Size size) {
    for (final dx in const [0.0, -1.0, 1.0]) {
      final x = at.dx + dx * scale;
      if (x >= -40 && x <= size.width + 40) return Offset(x, at.dy);
    }
    return at;
  }

  @override
  bool shouldRepaint(_MapPainter old) => true;
}

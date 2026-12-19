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

/// A place a tap on the map can pick: an oblast, a state or a province of a
/// big country, or a whole smaller country.
class MapRegion {
  MapRegion._(this.name, this.countryCode, this.isCountry, this._rings, this.bounds);

  /// In Russian where Natural Earth has it.
  final String name;
  final String countryCode;

  /// Small countries are one region; big ones (Russia, the USA, Kazakhstan…)
  /// are split into theirs.
  final bool isCountry;

  /// Longitude and latitude in degrees, interleaved.
  final List<Float32List> _rings;

  /// Longitude across, latitude down, in degrees.
  final Rect bounds;

  bool _contains(double lon, double lat) {
    if (!bounds.contains(Offset(lon, lat))) return false;
    var inside = false;
    for (final r in _rings) {
      for (var i = 0, j = r.length - 2; i < r.length; j = i, i += 2) {
        final yi = r[i + 1], yj = r[j + 1];
        if ((yi > lat) != (yj > lat) && lon < (r[j] - r[i]) * (lat - yi) / (yj - yi) + r[i]) inside = !inside;
      }
    }
    return inside;
  }
}

/// Countries and regions, loaded once from the assets:
/// - world.bin: Natural Earth 1:50m countries (tools/mapdata/pack-world.js);
/// - regions.bin: Natural Earth 1:10m admin-1 regions of big countries and
///   the other countries whole (tools/mapdata/pack-regions.js).
/// Both public domain.
class MapData {
  MapData._(this.world, this.regions);

  /// Land: longitude and latitude in degrees, interleaved.
  final List<Float32List> world;
  final List<MapRegion> regions;

  static MapData? loaded;
  static Future<MapData>? _loading;

  static Future<MapData> load() => _loading ??= _load().then((d) => loaded = d);

  /// The smallest region around [p]; Moscow rather than Moscow Oblast.
  MapRegion? regionAt(MapPoint p) {
    final lon = (p.lon + 180) % 360 - 180;
    MapRegion? best;
    for (final r in regions) {
      if (!r._contains(lon, p.lat)) continue;
      if (best == null || r.bounds.width * r.bounds.height < best.bounds.width * best.bounds.height) best = r;
    }
    return best;
  }

  static Future<MapData> _load() async {
    final world = await rootBundle.load('assets/world.bin');
    final regions = await rootBundle.load('assets/regions.bin');
    return MapData._(_readWorld(world), _readRegions(regions));
  }

  static Float32List _ring(ByteData data, int o, int n) {
    final ring = Float32List(n * 2);
    for (var i = 0; i < n * 2; i++) {
      ring[i] = data.getInt16(o + i * 2, Endian.little) / 100;
    }
    return ring;
  }

  static List<Float32List> _readWorld(ByteData data) {
    final out = <Float32List>[];
    var o = 0;
    final rings = data.getUint32(o, Endian.little);
    o += 4;
    for (var r = 0; r < rings; r++) {
      final n = data.getUint16(o, Endian.little);
      o += 2;
      out.add(_ring(data, o, n));
      o += n * 4;
    }
    return out;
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
      final isCountry = data.getUint8(o) == 0;
      o += 1;
      final ringCount = data.getUint16(o, Endian.little);
      o += 2;
      final rings = <Float32List>[];
      var left = double.infinity, top = double.infinity, right = -double.infinity, bottom = -double.infinity;
      for (var r = 0; r < ringCount; r++) {
        final n = data.getUint16(o, Endian.little);
        o += 2;
        final ring = _ring(data, o, n);
        o += n * 4;
        for (var i = 0; i < ring.length; i += 2) {
          left = math.min(left, ring[i]);
          right = math.max(right, ring[i]);
          top = math.min(top, ring[i + 1]);
          bottom = math.max(bottom, ring[i + 1]);
        }
        rings.add(ring);
      }
      out.add(MapRegion._(name, cc, isCountry, rings, Rect.fromLTRB(left, top, right, bottom)));
    }
    return out;
  }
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

/// The Earth as a globe in the colours of the theme, as Mullvad draws it,
/// with a pulsing dot at [target] where the traffic comes out and the
/// stations as small dots. A finger turns the globe, a pinch zooms from the
/// whole planet down to a region; the camera flies between targets.
///
/// When [interactive], a tap reports the station or the region under it.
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

/// What the globe shows: its centre and its radius as a fraction of the width.
class _Camera {
  const _Camera(this.lat, this.lon, this.zoom);
  final double lat;
  final double lon;
  final double zoom;

  static const min = 0.38, max = 14.0;

  static _Camera lerp(_Camera a, _Camera b, double t) {
    var dLon = (b.lon - a.lon) % 360;
    if (dLon > 180) dLon -= 360;
    if (dLon < -180) dLon += 360;
    // Pull back and come in again on long jumps, like a map app would.
    final rad = math.pi / 180;
    final cosD =
        math.sin(a.lat * rad) * math.sin(b.lat * rad) +
        math.cos(a.lat * rad) * math.cos(b.lat * rad) * math.cos(dLon * rad);
    final distance = math.acos(cosD.clamp(-1.0, 1.0));
    final zoom = ui.lerpDouble(a.zoom, b.zoom, t)! / (1 + math.sin(t * math.pi) * distance * 2.5);
    return _Camera(ui.lerpDouble(a.lat, b.lat, t)!, a.lon + dLon * t, zoom);
  }

  @override
  bool operator ==(Object other) => other is _Camera && other.lat == lat && other.lon == lon && other.zoom == zoom;

  @override
  int get hashCode => Object.hash(lat, lon, zoom);
}

/// Orthographic projection of the globe onto the screen.
class _Projection {
  _Projection(_Camera c, Size size, double focusY)
    : radius = c.zoom * size.width,
      anchor = Offset(size.width / 2, size.height * focusY),
      _lon0 = c.lon * math.pi / 180,
      _sin0 = math.sin(c.lat * math.pi / 180),
      _cos0 = math.cos(c.lat * math.pi / 180);

  final double radius;
  final Offset anchor;
  final double _lon0, _sin0, _cos0;

  static const _rad = math.pi / 180;

  /// On screen, or null on the far side.
  Offset? point(double lat, double lon) {
    final phi = lat * _rad, dl = lon * _rad - _lon0;
    final cp = math.cos(phi), sp = math.sin(phi), cdl = math.cos(dl);
    if (_sin0 * sp + _cos0 * cp * cdl < 0) return null;
    return Offset(anchor.dx + radius * cp * math.sin(dl), anchor.dy - radius * (_cos0 * sp - _sin0 * cp * cdl));
  }

  /// Adds a ring to [path]. Filled shapes have their far side pressed onto
  /// the rim; outlines lift the pen there instead. Returns whether any of it
  /// is on the near side.
  bool ring(ui.Path path, Float32List r, {required bool fill, int stride = 1}) {
    var any = false, down = false;
    // The rim angle of the last point pressed onto the rim, if it was one:
    // runs on the far side follow the rim as an arc, not as chords across.
    double? rim;
    final disc = Rect.fromCircle(center: anchor, radius: radius);
    final n = r.length ~/ 2;
    void visit(int k) {
      final i = k * 2;
      final phi = r[i + 1] * _rad, dl = r[i] * _rad - _lon0;
      final cp = math.cos(phi), sp = math.sin(phi), cdl = math.cos(dl);
      var x = cp * math.sin(dl), y = _cos0 * sp - _sin0 * cp * cdl;
      if (_sin0 * sp + _cos0 * cp * cdl < 0) {
        if (!fill) {
          down = false;
          return;
        }
        final angle = math.atan2(-y, x);
        if (down && rim != null) {
          var sweep = angle - rim!;
          if (sweep > math.pi) sweep -= 2 * math.pi;
          if (sweep < -math.pi) sweep += 2 * math.pi;
          path.arcTo(disc, rim!, sweep, false);
          rim = angle;
          return;
        }
        rim = angle;
        x = math.cos(angle);
        y = -math.sin(angle);
      } else {
        any = true;
        rim = null;
      }
      final sx = anchor.dx + radius * x, sy = anchor.dy - radius * y;
      if (down) {
        path.lineTo(sx, sy);
      } else {
        path.moveTo(sx, sy);
        down = true;
      }
    }

    for (var k = 0; k < n; k += stride) {
      visit(k);
    }
    visit(0);
    if (fill) path.close();
    return any;
  }

  /// The point under a screen position, or null off the globe.
  MapPoint? unproject(Offset at) {
    final x = (at.dx - anchor.dx) / radius, y = (anchor.dy - at.dy) / radius;
    final rho = math.sqrt(x * x + y * y);
    if (rho > 1) return null;
    if (rho == 0) return MapPoint(math.asin(_sin0) / _rad, _lon0 / _rad);
    final c = math.asin(rho), sc = math.sin(c), cc = math.cos(c);
    final lat = math.asin(cc * _sin0 + y * sc * _cos0 / rho);
    final lon = _lon0 + math.atan2(x * sc, rho * _cos0 * cc - y * _sin0 * sc);
    return MapPoint(lat / _rad, (lon / _rad + 540) % 360 - 180);
  }
}

class _WorldMapState extends State<WorldMap> with TickerProviderStateMixin {
  late final AnimationController pulse = AnimationController(vsync: this, duration: const Duration(milliseconds: 1800))
    ..repeat();
  late final AnimationController move = AnimationController(vsync: this, duration: const Duration(milliseconds: 1400));
  late _Camera from = _cameraFor(widget.target);
  late _Camera to = from;
  MapData? data = MapData.loaded;
  final cache = _GlobeCache();

  /// Set while the user has moved the globe away from the target.
  bool moved = false;
  MapRegion? pressed;
  double _startZoom = 1;

  /// The whole planet, tilted towards the north where most people live.
  static const _planet = _Camera(30, 30, 0.42);

  /// How close a place is shown: a country and its neighbours.
  static const _place = 1.6;

  _Camera _cameraFor(MapPoint? p) => p == null ? _planet : _Camera(p.lat, p.lon, _place);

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
    if (old.target != widget.target) recenter();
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
    cache.dispose();
    super.dispose();
  }

  void _onScaleStart(ScaleStartDetails d) {
    final c = camera;
    move.stop();
    from = to = c;
    _startZoom = c.zoom;
  }

  void _onScaleUpdate(ScaleUpdateDetails d, Size size) {
    final c = to;
    final zoom = (_startZoom * d.scale).clamp(_Camera.min, _Camera.max);
    final radius = zoom * size.width;
    // A drag turns the globe under the finger.
    final lon = c.lon - d.focalPointDelta.dx / radius * 180 / math.pi / math.max(math.cos(c.lat * math.pi / 180), 0.2);
    final lat = (c.lat + d.focalPointDelta.dy / radius * 180 / math.pi).clamp(-80.0, 80.0);
    setState(() {
      from = to = _Camera(lat, (lon + 540) % 360 - 180, zoom);
      moved = true;
    });
  }

  void _onTap(TapUpDetails d, Size size) {
    if (!widget.interactive) return;
    final p = _Projection(camera, size, widget.focusY);
    String? hit;
    var best = 28.0;
    for (final m in widget.markers) {
      final at = p.point(m.point.lat, m.point.lon);
      if (at == null) continue;
      final distance = (at - d.localPosition).distance;
      if (distance < best) {
        best = distance;
        hit = m.id;
      }
    }
    if (hit != null && widget.onTapMarker != null) {
      setState(() => pressed = null);
      widget.onTapMarker!(hit);
      return;
    }
    final map = data;
    final at = p.unproject(d.localPosition);
    if (map == null || at == null) return;
    final region = map.regionAt(at);
    setState(() => pressed = region);
    widget.onTapRegion?.call(region);
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final map = data;
    final tinted = <MapRegion>{};
    MapRegion? selected;
    if (map != null) {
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
        return Stack(
          children: [
            Positioned.fill(
              child: GestureDetector(
                behavior: HitTestBehavior.opaque,
                onScaleStart: _onScaleStart,
                onScaleUpdate: (d) => _onScaleUpdate(d, size),
                onTapUp: (d) => _onTap(d, size),
                child: RepaintBoundary(
                  child: AnimatedBuilder(
                    animation: Listenable.merge([pulse, move]),
                    builder: (context, _) => CustomPaint(
                      size: Size.infinite,
                      painter: _GlobePainter(
                        cache: cache,
                        data: map,
                        camera: camera,
                        target: widget.target,
                        markers: widget.markers,
                        tinted: tinted,
                        selected: selected,
                        pressed: widget.interactive ? pressed : null,
                        pulse: pulse.value,
                        focusY: widget.focusY,
                        space: scheme.surface,
                        sea: scheme.surfaceContainerLow,
                        land: scheme.surfaceContainerHighest,
                        border: scheme.outlineVariant,
                        accent: scheme.primary,
                        onAccent: scheme.onPrimary,
                        dot: widget.dotColor,
                      ),
                    ),
                  ),
                ),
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

/// The globe without the dots, kept while only the dots move: projecting the
/// whole world again for every frame of the pulse would be wasted work.
class _GlobeCache {
  Object? key;
  ui.Picture? picture;

  ui.Picture get(Object key, ui.Picture Function() draw) {
    if (key != this.key || picture == null) {
      picture?.dispose();
      picture = draw();
      this.key = key;
    }
    return picture!;
  }

  void dispose() => picture?.dispose();
}

class _GlobePainter extends CustomPainter {
  _GlobePainter({
    required this.cache,
    required this.data,
    required this.camera,
    required this.target,
    required this.markers,
    required this.tinted,
    required this.selected,
    required this.pressed,
    required this.pulse,
    required this.focusY,
    required this.space,
    required this.sea,
    required this.land,
    required this.border,
    required this.accent,
    required this.onAccent,
    required this.dot,
  });

  final _GlobeCache cache;
  final MapData? data;
  final _Camera camera;
  final MapPoint? target;
  final List<MapMarker> markers;
  final Set<MapRegion> tinted;
  final MapRegion? selected;
  final MapRegion? pressed;
  final double pulse;
  final double focusY;
  final Color space;
  final Color sea;
  final Color land;
  final Color border;
  final Color accent;
  final Color onAccent;
  final Color dot;

  /// Region borders fade in between these zooms.
  static const _bordersFrom = 0.8, _bordersFull = 1.4;

  @override
  void paint(Canvas canvas, Size size) {
    final p = _Projection(camera, size, focusY);
    final key = Object.hash(
      camera,
      size,
      focusY,
      data,
      Object.hashAll(tinted),
      selected,
      pressed,
      space,
      sea,
      land,
      border,
      accent,
    );
    canvas.drawPicture(
      cache.get(key, () {
        final recorder = ui.PictureRecorder();
        _drawGlobe(Canvas(recorder), size, p);
        return recorder.endRecording();
      }),
    );
    _drawDots(canvas, p);
  }

  void _drawGlobe(Canvas canvas, Size size, _Projection p) {
    canvas.drawRect(Offset.zero & size, Paint()..color = space);
    final disc = Rect.fromCircle(center: p.anchor, radius: p.radius);
    // A soft glow around the planet.
    canvas.drawCircle(
      p.anchor,
      p.radius + 18,
      Paint()
        ..shader = ui.Gradient.radial(
          p.anchor,
          p.radius + 18,
          [sea.withValues(alpha: 0.6), sea.withValues(alpha: 0)],
          [p.radius / (p.radius + 18), 1],
        ),
    );
    canvas.drawCircle(p.anchor, p.radius, Paint()..color = sea);
    final map = data;
    if (map == null) return;
    canvas.save();
    canvas.clipPath(ui.Path()..addOval(disc));
    // Fewer points when the planet is small: they'd fall on the same pixel.
    final stride = camera.zoom < 0.6 ? 4 : (camera.zoom < 1.2 ? 2 : 1);
    final landPath = ui.Path()..fillType = PathFillType.nonZero;
    final coast = ui.Path();
    for (final r in map.world) {
      final part = ui.Path();
      if (p.ring(part, r, fill: true, stride: stride)) landPath.addPath(part, Offset.zero);
      p.ring(coast, r, fill: false, stride: stride);
    }
    canvas.drawPath(landPath, Paint()..color = land);
    void fillRegion(MapRegion r, Paint paint) {
      final path = ui.Path();
      var any = false;
      for (final ring in r._rings) {
        any = p.ring(path, ring, fill: true) || any;
      }
      if (any) canvas.drawPath(path, paint);
    }

    void outlineRegion(MapRegion r, Paint paint) {
      final path = ui.Path();
      for (final ring in r._rings) {
        p.ring(path, ring, fill: false);
      }
      canvas.drawPath(path, paint);
    }

    if (pressed != null) fillRegion(pressed!, Paint()..color = border.withValues(alpha: 0.35));
    for (final r in tinted) {
      fillRegion(r, Paint()..color = accent.withValues(alpha: r == selected ? 0.38 : 0.18));
    }
    final borderAlpha = ((camera.zoom - _bordersFrom) / (_bordersFull - _bordersFrom)).clamp(0.0, 1.0);
    if (borderAlpha > 0) {
      final regions = ui.Path();
      for (final r in map.regions) {
        if (r.isCountry) continue;
        for (final ring in r._rings) {
          p.ring(regions, ring, fill: false, stride: stride);
        }
      }
      canvas.drawPath(
        regions,
        Paint()
          ..color = border.withValues(alpha: border.a * 0.55 * borderAlpha)
          ..style = PaintingStyle.stroke
          ..strokeJoin = StrokeJoin.round
          ..strokeWidth = 0.7,
      );
    }
    canvas.drawPath(
      coast,
      Paint()
        ..color = border
        ..style = PaintingStyle.stroke
        ..strokeJoin = StrokeJoin.round
        ..strokeWidth = 1,
    );
    if (selected != null) {
      outlineRegion(
        selected!,
        Paint()
          ..color = accent
          ..style = PaintingStyle.stroke
          ..strokeJoin = StrokeJoin.round
          ..strokeWidth = 1.5,
      );
    }
    canvas.restore();
  }

  void _drawDots(Canvas canvas, _Projection p) {
    // Dots shrink with the planet, as in Mullvad.
    final small = camera.zoom < 1.0;
    for (final m in markers) {
      final at = p.point(m.point.lat, m.point.lon);
      if (at == null) continue;
      final r = (m.selected ? 8.0 : 5.0) * (small ? 0.7 : 1);
      canvas.drawCircle(at, r + 2, Paint()..color = onAccent);
      canvas.drawCircle(at, r, Paint()..color = accent);
    }
    final t = target;
    if (t == null) return;
    final at = p.point(t.lat, t.lon);
    if (at == null) return;
    final s = small ? 0.7 : 1.0;
    final ring = Paint()..color = dot.withValues(alpha: 0.35 * (1 - pulse));
    canvas.drawCircle(at, (14 + 30 * pulse) * s, ring);
    canvas.drawCircle(at, 22 * s, Paint()..color = dot.withValues(alpha: 0.22));
    canvas.drawCircle(at, 9 * s, Paint()..color = Colors.white);
    canvas.drawCircle(at, 7 * s, Paint()..color = dot);
  }

  @override
  bool shouldRepaint(_GlobePainter old) => true;
}

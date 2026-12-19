import 'package:material_ui/material_ui.dart';

import '../main.dart';

/// A QR code drawn from the modules the Go core computes, on a white card so
/// that it scans in dark mode too.
class QrView extends StatefulWidget {
  const QrView({super.key, required this.data, this.size = 200});
  final String data;
  final double size;

  @override
  State<QrView> createState() => _QrViewState();
}

class _QrViewState extends State<QrView> {
  Future<List<List<bool>>>? modules;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    modules ??= CoreScope.read(context).qr(widget.data);
  }

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(16)),
      child: SizedBox.square(
        dimension: widget.size,
        child: FutureBuilder(
          future: modules,
          builder: (context, snapshot) {
            final data = snapshot.data;
            if (data == null) return const Center(child: CircularProgressIndicator());
            return CustomPaint(painter: _QrPainter(data));
          },
        ),
      ),
    );
  }
}

class _QrPainter extends CustomPainter {
  _QrPainter(this.modules);
  final List<List<bool>> modules;

  @override
  void paint(Canvas canvas, Size size) {
    if (modules.isEmpty) return;
    final cell = size.width / modules.length;
    final paint = Paint()
      ..color = Colors.black
      ..isAntiAlias = false;
    for (var y = 0; y < modules.length; y++) {
      for (var x = 0; x < modules[y].length; x++) {
        if (modules[y][x]) canvas.drawRect(Rect.fromLTWH(x * cell, y * cell, cell + 0.5, cell + 0.5), paint);
      }
    }
  }

  @override
  bool shouldRepaint(_QrPainter old) => old.modules != modules;
}

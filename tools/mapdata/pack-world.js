// Packs Natural Earth country polygons into a compact little-endian file:
// uint32 rings; per ring: uint16 points, then int16 lon*100, int16 lat*100.
const fs = require('fs');
const [src, out, epsArg] = process.argv.slice(2);
const eps = Number(epsArg || 0.02);
const gj = JSON.parse(fs.readFileSync(src, 'utf8'));
function dp(pts) {
  if (pts.length < 3) return pts;
  const keep = new Uint8Array(pts.length); keep[0] = keep[pts.length - 1] = 1;
  const stack = [[0, pts.length - 1]];
  while (stack.length) {
    const [a, b] = stack.pop(); let idx = -1, max = 0;
    const [x1, y1] = pts[a], [x2, y2] = pts[b], dx = x2 - x1, dy = y2 - y1, len = Math.hypot(dx, dy);
    for (let i = a + 1; i < b; i++) {
      const [x, y] = pts[i];
      const d = len === 0 ? Math.hypot(x - x1, y - y1) : Math.abs(dy * x - dx * y + x2 * y1 - y2 * x1) / len;
      if (d > max) { max = d; idx = i; }
    }
    if (max > eps && idx > 0) { keep[idx] = 1; stack.push([a, idx], [idx, b]); }
  }
  return pts.filter((_, i) => keep[i]);
}
const rings = [];
for (const f of gj.features) {
  const g = f.geometry; if (!g) continue;
  const polys = g.type === 'Polygon' ? [g.coordinates] : g.type === 'MultiPolygon' ? g.coordinates : [];
  for (const poly of polys) for (const ring of poly.slice(0, 1)) {
    const s = dp(ring);
    if (s.length >= 4) rings.push(s);
  }
}
let size = 4; for (const r of rings) size += 2 + r.length * 4;
const buf = Buffer.alloc(size); let o = 0;
buf.writeUInt32LE(rings.length, o); o += 4;
for (const r of rings) {
  buf.writeUInt16LE(r.length, o); o += 2;
  for (const [x, y] of r) { buf.writeInt16LE(Math.round(x * 100), o); buf.writeInt16LE(Math.round(y * 100), o + 2); o += 4; }
}
fs.writeFileSync(out, buf);
console.log(rings.length, 'rings,', rings.reduce((a, r) => a + r.length, 0), 'points,', size, 'bytes');

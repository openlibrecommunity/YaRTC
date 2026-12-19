// Packs the places a tap on the Android map can pick: the admin-1 regions
// (oblasts, states, provinces) of big countries such as Russia, and every
// other country whole. Little-endian:
//   uint32 regions; per region:
//     uint8 name bytes, UTF-8 name (Russian where Natural Earth has it),
//     2 bytes ISO 3166-1 alpha-2 country code,
//     uint8 kind: 1 for a region of a big country, 0 for a whole country,
//     uint16 rings; per ring: uint16 points, then int16 lon*100, int16 lat*100.
// Only outer rings are kept: the app draws borders and finds the smallest
// region around a point, so holes (Moscow inside Moscow Oblast) don't matter.
//
//   node tools/mapdata/pack-regions.js ne_10m_admin_1_states_provinces.geojson \
//     ne_50m_admin_0_countries.geojson regions.bin 0.03 2500000
// The last number is the area, in km², from which a country is split.
const fs = require('fs');
const [src, countriesSrc, out, epsArg, bigArg] = process.argv.slice(2);
const eps = Number(epsArg || 0.03);
const big = Number(bigArg || 2.5e6);
const gj = JSON.parse(fs.readFileSync(src, 'utf8'));
const countries = JSON.parse(fs.readFileSync(countriesSrc, 'utf8'));

function polygonsOf(g) {
  return !g ? [] : g.type === 'Polygon' ? [g.coordinates] : g.type === 'MultiPolygon' ? g.coordinates : [];
}
// Area on a sphere, km², of the outer rings.
function area(polys) {
  const R = 6371, rad = Math.PI / 180;
  let total = 0;
  for (const poly of polys) {
    const r = poly[0]; let s = 0;
    for (let i = 0; i < r.length - 1; i++) {
      s += (r[i + 1][0] - r[i][0]) * rad * (2 + Math.sin(r[i][1] * rad) + Math.sin(r[i + 1][1] * rad));
    }
    total += Math.abs(s * R * R / 2);
  }
  return total;
}
const code = (p) => [p.ISO_A2, p.ISO_A2_EH].find((c) => c && c !== '-99') || '--';
const bigCodes = new Set(countries.features.filter((f) => area(polygonsOf(f.geometry)) >= big).map((f) => code(f.properties)));
console.log('split:', [...bigCodes].join(' '));
function dp(pts, eps) {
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
const regions = [];
let points = 0;
const items = [
  ...gj.features.filter((f) => bigCodes.has(f.properties.iso_a2)).map((f) => ({
    polys: polygonsOf(f.geometry), name: f.properties.name_ru || f.properties.name || f.properties.name_en, cc: f.properties.iso_a2, kind: 1,
  })),
  ...countries.features.filter((f) => !bigCodes.has(code(f.properties))).map((f) => ({
    polys: polygonsOf(f.geometry), name: f.properties.NAME_RU || f.properties.NAME, cc: code(f.properties), kind: 0,
  })),
];
for (const { polys, name: rawName, cc: rawCc, kind } of items) {
  const rings = [];
  for (const poly of polys) {
    // Small islands and city regions get a finer tolerance rather than vanish.
    for (const e of [eps, eps / 4, eps / 16]) {
      const s = dp(poly[0], e).map(([x, y]) => [Math.round(x * 100), Math.round(y * 100)]);
      // Drop repeats left by rounding.
      const r = s.filter((q, i) => i === 0 || q[0] !== s[i - 1][0] || q[1] !== s[i - 1][1]);
      if (r.length >= 4) { rings.push(r); break; }
    }
  }
  if (!rings.length) continue;
  const name = Buffer.from(String(rawName || '').slice(0, 80));
  const cc = String(rawCc && rawCc !== '-1' ? rawCc : '--').slice(0, 2).padEnd(2, '-');
  regions.push({ name: name.subarray(0, 255), cc, kind, rings });
  points += rings.reduce((a, r) => a + r.length, 0);
}
let size = 4;
for (const r of regions) size += 1 + r.name.length + 2 + 1 + 2 + r.rings.reduce((a, q) => a + 2 + q.length * 4, 0);
const buf = Buffer.alloc(size); let o = 0;
buf.writeUInt32LE(regions.length, o); o += 4;
for (const r of regions) {
  buf.writeUInt8(r.name.length, o); o += 1;
  r.name.copy(buf, o); o += r.name.length;
  buf.write(r.cc, o, 'latin1'); o += 2;
  buf.writeUInt8(r.kind, o); o += 1;
  buf.writeUInt16LE(r.rings.length, o); o += 2;
  for (const q of r.rings) {
    buf.writeUInt16LE(q.length, o); o += 2;
    for (const [x, y] of q) { buf.writeInt16LE(x, o); buf.writeInt16LE(y, o + 2); o += 4; }
  }
}
fs.writeFileSync(out, buf);
console.log(regions.length, 'regions,', points, 'points,', size, 'bytes');

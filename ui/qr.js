// A QR code for one address, for the phone's camera. Bytes, low error correction, up to version 6: 134 characters, more than an address on Tailscale can have.
const SIZES = [[19, 7, 1], [34, 10, 1], [55, 15, 1], [80, 20, 1], [108, 26, 1], [68, 18, 2]] // per version: data and correction bytes in a block, and how many blocks
const EXP = [], LOG = []
for (let i = 0, x = 1; i < 255; i++) { EXP[i] = x; LOG[x] = i; x = x << 1 ^ (x > 127 ? 0x11d : 0) }
const mul = (a, b) => a && b ? EXP[(LOG[a] + LOG[b]) % 255] : 0
function correct(data, n) {
  let gen = [1]
  for (let i = 0; i < n; i++) gen = [...gen, 0].map((c, j) => c ^ mul(gen[j - 1], EXP[i]))
  const rest = [...data, ...Array(n).fill(0)]
  data.forEach((_, i) => { const f = rest[i]; if (f) gen.forEach((c, j) => { rest[i + j] ^= mul(c, f) }) })
  return rest.slice(data.length)
}
export function qr(text) { // rows of true (dark) and false
  const bytes = [...new TextEncoder().encode(text)], v = SIZES.findIndex(([d, , b]) => d * b >= bytes.length + 2) + 1
  if (!v) throw new Error('too long for a QR code')
  const [d, e, b] = SIZES[v - 1], N = 17 + 4 * v, m = Array.from({ length: N }, () => Array(N))
  const bits = [4, bytes.length >> 4, bytes.length & 15, ...bytes.flatMap(x => [x >> 4, x & 15]), 0] // half bytes: kind, length, text, end
  const data = Array.from({ length: d * b }, (_, i) => i * 2 < bits.length ? bits[i * 2] << 4 | bits[i * 2 + 1] : (i - bits.length / 2) % 2 ? 0x11 : 0xec)
  const blocks = Array.from({ length: b }, (_, i) => data.slice(i * d, i * d + d)), fix = blocks.map(x => correct(x, e))
  const all = [...blocks[0].flatMap((_, i) => blocks.map(x => x[i])), ...fix[0].flatMap((_, i) => fix.map(x => x[i]))]
  const eye = (r, c) => { for (let y = -1; y < 8; y++) for (let x = -1; x < 8; x++) if (m[r + y] && c + x >= 0 && c + x < N) { const far = Math.max(Math.abs(y - 3), Math.abs(x - 3)); m[r + y][c + x] = far !== 2 && far < 4 } }
  eye(0, 0); eye(0, N - 7); eye(N - 7, 0)
  if (v > 1) for (let y = -2; y < 3; y++) for (let x = -2; x < 3; x++) m[N - 7 + y][N - 7 + x] = Math.max(Math.abs(y), Math.abs(x)) !== 1
  for (let i = 8; i < N - 8; i++) m[6][i] = m[i][6] = i % 2 === 0
  const says = 0x77c4 // low correction, mask 0
  for (let i = 0; i < 15; i++) {
    const on = !!(says >> i & 1)
    m[i < 6 ? i : i < 8 ? i + 1 : N - 15 + i][8] = on
    m[8][i < 8 ? N - 1 - i : i < 9 ? 7 : 14 - i] = on
  }
  m[N - 8][8] = true
  let i = 0
  for (let c = N - 1; c > 0; c -= 2) {
    if (c === 6) c--
    for (let k = 0; k < N; k++) for (const x of [c, c - 1]) {
      const y = (c + 1 & 2) === 0 ? N - 1 - k : k
      if (m[y][x] === undefined) { m[y][x] = !!(all[i >> 3] >> 7 - (i & 7) & 1) !== ((y + x) % 2 === 0); i++ }
    }
  }
  return m
}

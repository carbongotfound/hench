// The crew: pixel blobs on a 24 by 24 grid. Bodies are drawn by hand, row by row. Outline, light and shade are worked out
// after the pose, so a blob can squash, lean and stick out an arm and still look drawn. Moves run at 9 frames a second, by the frame.
export const COLORS = ['#f25d50', '#3fbf7f', '#f59a45', '#5593f5', '#a884f3', '#f083b4', '#35bcc6', '#f0c03f', '#98a2b3', '#ece7dc']
export const NAMES = ['Bun', 'Bean', 'Loaf', 'Pear', 'Drip', 'Lumpy', 'Puff', 'Marsh', 'Wonk', 'Dumpling']
export const COUNT = { shape: NAMES.length, face: 4, top: 7 }
const G = 24, FLOOR = 20

// Each row from the top: how far in it starts and how wide it is. w is the full width. eye: how many rows up the face sits,
// where its middle is, and how far each eye is from it. hat: where a hat sits.
const SHAPES = [
  { w: 16, rows: [[5, 6], [3, 10], [2, 12], [1, 14], [1, 14], [0, 16], [0, 16], [0, 16], [0, 16], [1, 14]], eye: [4, 0, 4], hat: 0 },
  { w: 11, rows: [[3, 5], [2, 7], [1, 9], [1, 9], [0, 10], [0, 10], [0, 10], [0, 11], [0, 11], [0, 11], [0, 11], [1, 10], [1, 9]], eye: [7, 0, 3], hat: 0 },
  { w: 16, rows: [[4, 7], [2, 12], [1, 14], [0, 16], [0, 16], [0, 16], [0, 16], [1, 14]], eye: [3, 0, 4], hat: 0 },
  { w: 14, rows: [[5, 4], [4, 6], [3, 8], [3, 8], [3, 8], [2, 10], [1, 12], [0, 14], [0, 14], [0, 14], [0, 14], [1, 12]], eye: [6, 0, 3], hat: 0 },
  { w: 14, rows: [[8, 2], [7, 4], [6, 4], [5, 5], [4, 7], [3, 9], [2, 11], [1, 12], [0, 14], [0, 14], [0, 14], [0, 14], [1, 12]], eye: [3, 0, 4], hat: 0 },
  { w: 16, rows: [[10, 3], [3, 4, 9, 5], [2, 13], [1, 14], [1, 14], [0, 16], [0, 16], [0, 16], [0, 16], [0, 16], [1, 14]], eye: [4, 0, 4], hat: 1 },
  { w: 16, rows: [[5, 5], [4, 8], [3, 10], [1, 13], [0, 15], [0, 16], [0, 16], [0, 16], [0, 16], [1, 5, 8, 6]], eye: [4, 0, 4], hat: 0 },
  { w: 13, rows: [[1, 11], [0, 13], [0, 13], [0, 13], [0, 13], [0, 13], [0, 13], [0, 13], [0, 13], [0, 13], [1, 11]], eye: [5, 0, 4], hat: 0 },
  { w: 15, rows: [[8, 5], [7, 7], [6, 8], [5, 9], [4, 10], [3, 12], [2, 13], [1, 14], [0, 15], [0, 15], [0, 15], [1, 13]], eye: [4, 1, 4], hat: 2 },
  { w: 16, rows: [[7, 2], [6, 4], [5, 6], [4, 8], [3, 10], [2, 12], [1, 14], [0, 16], [0, 16], [0, 16], [1, 14]], eye: [3, 0, 4], hat: 0 },
]

// ---- colours ----
const rgb = h => [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16))
const mix = (a, b, t) => a.map((v, i) => Math.round(v * (1 - t) + b[i] * t))
// letters used in the little pictures below
// i is for things in the air (!, sparkles, Zs): white, or dark in light mode. h is black at night, or a black hat is gone against the sky
const INK = { i: '#ffffff', k: '#1d1218', w: '#ffffff', s: '#c9ccd3', g: '#8b8f99', d: '#4a4d57', b: '#2c2d34', h: '#5d6178', r: '#e4505f', p: '#ff9db0', y: '#f6c945', o: '#d99a2b', c: '#bfe6ff', e: '#6fd06a', E: '#3f9f55' }
const FIX = Object.fromEntries(Object.entries(INK).map(([k, v]) => [k, rgb(v)]))
const shades = hex => { const c = rgb(hex); return { O: mix(c, [30, 14, 30], .6), B: c, L: mix(c, [255, 250, 235], .45), D: mix(c, [70, 20, 80], .26), F: mix(c, [255, 70, 110], .5) } }

// ---- small pictures ----
const pic = s => s.trim().split('\n').map(r => r.trim())
const HATS = [null,
  { y: 2, p: pic(`...yyyy...
                  ..ywyyyy..
                  .yywyyyyo.
                  oooooooooo`) },
  { y: 2, p: pic(`....ss....
                  ..dddddd..
                  .dddddddd.
                  .wswswsws.`) },
  { y: 0, p: pic(`.ee..EE
                  eeEeEE.
                  .eeE...
                  ...e...`), thin: true },
  { y: 1, side: 3, p: pic(`rr.rr
                           rrprr
                           rr.rr`) },
  { y: 1, p: pic(`y..yy..y
                  yy.yy.yy
                  yyryyryy
                  oooooooo`) },
  { y: 1, p: pic(`...bbbb...
                  ..bbbbbb..
                  ..yyyyyy..
                  bbbbbbbbbb`) },
]
const LAPTOP = pic(`.gggggggggg.
                    .gddddddddg.
                    .gdddwwdddg.
                    .gddddddddg.
                    ssssssssssss`)
const LENS = pic(`.ssss.
                  sccwcs
                  scccws
                  sccccs
                  .ssssg
                  .....g`)
const PENCIL = pic(`..p
                    .y.
                    k..`)
const PAPER = pic(`wwwwwwwww
                   wwwwwwwww
                   wwwwwwwww
                   wwwwwwwww`)
const BANG = pic(`ii
                  ii
                  ii
                  ..
                  ii`)
const ZED = pic(`iiii
                 ..i.
                 .i..
                 iiii`)
const ZEDLET = pic(`iii
                    .i.
                    iii`)
const TICK = pic(`.....w
                  ....ww
                  w..ww.
                  wwww..
                  .ww...`)
const STAR = pic(`.i.
                  iii
                  .i.`)

// ---- drawing one frame ----
// pose: up (rows off the floor), h and w (rows taller, columns wider per side), lean, L and R (arms), eye, gx, gy, mouth, step (feet), fx (pictures)
export function frame(look, p) {
  const s = SHAPES[look.shape], H = s.rows.length + (p.h || 0), W = s.w + 2 * (p.w || 0), base = FLOOR - (p.up || 0), left = Math.floor((G - W) / 2) + (p.x || 0)
  const on = Array.from({ length: G }, () => new Uint8Array(G)), out = Array.from({ length: G }, () => Array(G).fill(null))
  const lean = y => Math.round((p.lean || 0) * (base - y) / H) // rows higher up move further
  let cut = 0
  const set = (y, x, v = 1) => { if (y < 1 || y > G - 2 || x < 1 || x > G - 2) cut++; if (y >= 0 && y < G && x >= 0 && x < G) on[y][x] = v }
  for (let i = 0; i < H; i++) {
    const row = s.rows[Math.min(s.rows.length - 1, Math.floor((i + .5) * s.rows.length / H))], y = base - H + 1 + i
    for (let k = 0; k < row.length; k += 2) {
      const a = Math.round(row[k] / s.w * W), b = Math.round((row[k] + row[k + 1]) / s.w * W)
      for (let x = a; x < b; x++) set(y, left + x + lean(y))
    }
  }
  const mid = left + Math.floor(W / 2) + s.eye[1], up = Math.round(s.eye[0] * H / s.rows.length), ey = base - up
  // arms grow out of the edge of the body, so they can never float
    for (const [side, how] of [[-1, p.L], [1, p.R]]) {
    if (!how) continue // at rest it's just a blob
    const y0 = ey - 1 // level with the eyes, so a raised arm is clearly up
    let e = side < 0 ? 0 : G - 1
    while (e >= 0 && e < G && !on[y0][e]) e -= side
    for (const [dx, dy] of { out: [[1, 0], [2, 0]], up: [[1, 0], [2, -1], [2, -2]], high: [[1, 0], [1, -1], [2, -2], [2, -3]], mid: [[1, 0], [2, -1]] }[how]) set(y0 + dy, e + dx * side)
  }
  // feet
  const f = p.step || [0, 0]
  for (const [i, x] of [[0, Math.round(-W * .25) - 1], [1, Math.round(W * .25) - 1]]) if (!f[i]) { set(base + 1, 12 + (p.x || 0) + x, 2); set(base + 1, 13 + (p.x || 0) + x, 2) }

  const at = (y, x) => y >= 0 && y < G && x >= 0 && x < G ? on[y][x] : 0
  for (let y = 0; y < G; y++) for (let x = 0; x < G; x++) {
    if (!at(y, x)) { if (at(y - 1, x) || at(y + 1, x) || at(y, x - 1) || at(y, x + 1)) out[y][x] = 'O'; continue }
    const body = at(y, x) === 1
    out[y][x] = !body ? 'D' : at(y + 1, x) !== 1 || !at(y, x + 1) && at(y - 1, x) ? 'D' : (!at(y - 1, x) || !at(y - 1, x - 1)) && x < mid + 1 ? 'L' : 'B'
  }
  const put = (y, x, c) => { if (y >= 0 && y < G && x >= 0 && x < G) out[y][x] = c }
  const stamp = (rows, y, x) => rows.forEach((r, i) => [...r].forEach((c, j) => c !== '.' && put(y + i, x + j, c)))

  // face. It leans with the row it's on
  const fx = mid + lean(ey) + (p.gx || 0), fy = ey + (p.gy || 0), gap = s.eye[2], odd = s.w % 2 // odd bodies have a middle column, even ones have two
  const l = fx - gap, r = fx + gap - (odd ? 0 : 1), style = p.eye || 'open'
  for (const [x, dir] of [[l, -1], [r, 1]]) {
    if (style === 'happy') { put(fy, x - 1, 'k'); put(fy - 1, x, 'k'); put(fy, x + 1, 'k') }
    else if (style === 'shut') { put(fy - 1, x - 1, 'k'); put(fy, x, 'k'); put(fy - 1, x + 1, 'k') }
    else if (style === 'blink') { put(fy, x, 'k'); put(fy, x - dir, 'k') }
    else if (style === 'sad') { put(fy - 1, x, 'k'); put(fy, x, 'k'); put(fy - 2, x - dir, 'O') }
    else if (look.face === 0) { put(fy - 1, x, 'k'); put(fy, x, 'k') }
    else if (look.face === 1) { const a = Math.min(x, x - dir); put(fy - 1, a, 'w'); put(fy - 1, a + 1, 'k'); put(fy, a, 'k'); put(fy, a + 1, 'k') }
    else if (look.face === 2) { put(fy, x, 'k') }
    else { put(fy - 1, x, 'O'); put(fy - 1, x - dir, 'O'); put(fy, x, 'k'); put(fy, x - dir, 'k') }
    const bx = x + dir * 2
    if (at(fy + 1, bx) === 1) put(fy + 1, bx, 'F')
    if (at(fy + 1, bx - dir) === 1) put(fy + 1, bx - dir, 'F')
  }
  const m = Math.floor((l + r) / 2), wide = (l + r) % 2 // the mouth is two wide on even bodies and three on odd ones
  const lip = (y, a, b, c) => { for (let x = a; x <= b; x++) put(y, x, c) }
  switch (p.mouth || 'smile') {
    case 'smile': if (r - l < 7 || style === 'happy' || style === 'shut') { lip(fy + 1, m, m + wide, 'k'); break } put(fy + 1, m - 1, 'k'); put(fy + 1, m + 1 + wide, 'k'); lip(fy + 2, m, m + wide, 'k'); break
    case 'open': { const g = r - l < 7 || style === 'happy' ? 0 : 1; lip(fy + 1, m - g, m + g + wide, 'k'); lip(fy + 2, m, m + wide, 'r'); break }
    case 'o': lip(fy + 1, m, m + wide, 'k'); lip(fy + 2, m, m + wide, 'k'); break
    case 'small': lip(fy + 1, m, m + wide, 'k'); break
    case 'sad': lip(fy + 2, m, m + wide, 'k'); put(fy + 3, m - 1, 'k'); put(fy + 3, m + 1 + wide, 'k'); break
  }

  const hat = HATS[look.top], topRow = base - H + 1
  if (hat) {
    const wide = hat.p[0].length, need = hat.thin ? 1 : hat.side ? 5 : 6
    let y = topRow
    while (y < base && on[y].reduce((n, v) => n + v, 0) < need) y++
    const row = on[y], a = row.indexOf(1), b = row.lastIndexOf(1), cx = hat.side || s.hat === 0 || y > topRow ? Math.floor((a + b + 1) / 2) : 12 + s.hat + (p.x || 0) + lean(y)
    if (y + hat.y - hat.p.length < 0) cut++
    stamp(hat.p, y + hat.y - hat.p.length + (hat.side ? 1 : 0), cx - Math.floor(wide / 2) + (hat.side || 0))
  }
  for (const [rows, y, x] of p.fx || []) { if (y < 0 || x < 0 || y + rows.length > G || x + rows[0].length > G) cut++; stamp(rows, y, x) }
  return { out, cut }
}

// ---- moves ----
// Each one gets the frame number and gives a pose. seq holds poses for a number of frames, like a flip book.
const seq = (n, ...parts) => { let total = 0; for (const [k] of parts) total += k; n = ((n % total) + total) % total; for (const [k, v] of parts) { if (n < k) return v; n -= k } }
const once = (n, ...parts) => { for (const [k, v] of parts) { if (n < k) return v; n -= k } return parts.at(-1)[1] }
const hash = n => { const x = Math.sin(n * 127.1) * 43758.5; return x - Math.floor(x) }
const tall = look => SHAPES[look.shape].rows.length + (look.top ? 2 : 0)

export const ACTS = {
  idle: n => seq(n, [9, {}], [8, { h: -1 }]),
  thinking(n, look) { // a hand on its chin, and one more dot each beat
    const dots = Math.floor(n / 4) % 4, fx = [], y = Math.max(1, FLOOR - tall(look) - 1)
    if (dots > 0) fx.push([['i'], y + 2, 18]); if (dots > 1) fx.push([['i'], y + 1, 20]); if (dots > 2) fx.push([['i'], y, 22])
    return { ...seq(n, [12, { lean: 0 }], [12, { h: -1 }]), gx: 1, gy: -1, mouth: 'small', R: 'mid', fx }
  },
  talking(n) {
    const v = hash(Math.floor(n / 1.6)), arm = Math.floor(n / 11), g = hash(arm + 2)
    return { mouth: v < .25 ? 'smile' : v < .55 ? 'small' : v < .82 ? 'open' : 'o', h: v > .55 ? 1 : 0, R: g > .6 ? 'out' : g > .35 ? 'mid' : '', L: g < .3 ? 'out' : '', gx: seq(n, [23, 0], [9, 1], [18, 0], [9, -1]) }
  },
  typing(n) { // peeks over the laptop, one hand then the other
    const k = seq(n, [1, 0], [1, 1], [1, 0], [1, 2]), pop = seq(n, [19, 0], [3, 1])
    return { h: k ? 0 : 1, gy: -1, gx: seq(n, [7, -1], [7, 0], [7, 1]), mouth: 'small', eye: pop ? 'blink' : 'open',
      fx: [[LAPTOP, 17, 6], [['OO', 'BB', 'OO'], k === 1 ? 18 : 19, 4], [['OO', 'BB', 'OO'], k === 2 ? 18 : 19, 18]] }
  },
  lens(n, look) { // walks to and fro with a magnifying glass; the eye behind it looks huge
    const x = seq(n, [3, -2], [3, -1], [3, 0], [3, 1], [6, 2], [3, 1], [3, 0], [3, -1], [6, -2]), odd = n % 6 < 3
    const s = SHAPES[look.shape], ey = FLOOR - s.eye[0], ex = Math.floor((G - s.w) / 2) + Math.floor(s.w / 2) + s.eye[1] + x + s.eye[2] - (s.w % 2 ? 0 : 1)
    return { x, step: odd ? [1, 0] : [0, 1], up: 0, mouth: 'small', fx: [[LENS, ey - 3, ex - 2], [['kk', 'kk'], ey - 1 , ex]] }
  },
  pencil(n) { // fills a page, then takes a new one
    const line = Math.floor(n / 9) % 3, k = n % 9, rows = PAPER.map(r => [...r])
    for (let i = 0; i <= line; i++) for (let j = 1; j < (i < line ? 8 - i % 2 : Math.min(8, k)); j++) if (j !== 4 + i % 2) rows[i][j] = 'g'
    return { gy: -1, gx: k < 4 ? -1 : 0, mouth: 'small', h: k === 0 ? 2 : 1,
      fx: [[rows.map(r => r.join('')), 18, 7], [PENCIL, 16 + line, 8 + Math.min(7, k)]] }
  },
  waiting(n, look) { // hops and waves until you look
    const y = Math.max(0, FLOOR - tall(look) - 3), p = seq(n, [2, { h: -1 }], [1, { up: 1, h: 1 }], [2, { up: 2 }], [1, { up: 1 }], [2, { h: -1, w: look.shape === 0 ? 0 : 0 }], [10, {}])
    return { ...p, R: n % 4 < 2 ? 'high' : 'up', mouth: 'open', step: p.up ? [0, 0] : undefined, fx: n % 18 < 12 ? [[BANG, Math.min(y, 5), 1]] : [] }
  },
  cheer(n, look) {
    const p = once(n, [2, { h: -2, w: 0 }], [1, { up: 2, h: 1, L: 'high', R: 'high' }], [3, { up: 3, L: 'high', R: 'high' }], [1, { up: 1, L: 'up', R: 'up' }], [1, { h: -2 }], [1, { h: -1 }], [1, { up: 1, L: 'up', R: 'up' }], [2, { up: 2, L: 'high', R: 'high' }], [1, { h: -1, L: 'up', R: 'up' }], [9, { L: 'up', R: 'up' }])
    const fx = n > 2 ? [[STAR, 2 + n % 3, 0], [['i'], 7 + n % 2, 2], [['i'], 3 + n % 4, 22], [STAR, 7 - n % 3, 20]].filter((_, i) => (n + i) % 3) : []
    return { ...p, eye: 'happy', mouth: 'open', fx }
  },
  sad(n) {
    const drop = n % 6
    return { h: -2, w: 0, x: n < 5 ? [-1, 0, 1, 0, 0][n] : 0, eye: 'sad', mouth: 'sad', fx: n > 3 ? [[['c'], 15 + drop, 5]] : [] }
  },
  asleep(n, look) {
    const k = n % 34, y = Math.max(4, FLOOR - tall(look) + 1), fx = []
    if (k > 6 && k < 26) fx.push([k < 14 ? ZEDLET : ZED, y - Math.floor(k / 7) - 1, 18 + (Math.floor(k / 5) % 2)])
    return { ...seq(n, [17, { h: -2 }], [17, { h: -3 }]), eye: 'shut', mouth: 'small', fx }
  },
}
// Little things it does by itself, and what it does when you poke it.
export const BITS = {
  look: [18, n => ({ gx: n < 7 ? -1 : n < 14 ? 1 : 0 })],
  hop: [9, n => once(n, [2, { h: -1 }], [1, { up: 1, h: 1 }], [2, { up: 2, eye: 'happy' }], [1, { up: 1 }], [2, { h: -1 }], [1, {}])],
  wave: [16, n => ({ R: n > 13 ? 'out' : n % 4 < 2 ? 'high' : 'up', mouth: 'open', h: n % 8 < 4 ? 0 : 1 })],
  dance: [24, n => ({ lean: n % 6 < 3 ? 1.4 : -1.4, L: n % 6 < 3 ? '' : 'up', R: n % 6 < 3 ? 'up' : '', step: n % 6 < 3 ? [1, 0] : [0, 1], eye: 'happy', h: n % 3 ? 0 : -1 })],
  stretch: [14, n => once(n, [2, { h: -1 }], [7, { h: 2, eye: 'shut', L: 'up', R: 'up', mouth: 'o' }], [2, { h: -1 }], [3, {}])],
  shuffle: [16, n => ({ x: once(n, [3, 1], [6, 2], [3, 1], [4, 0]), step: n % 4 < 2 ? [1, 0] : [0, 1], gx: n < 9 ? 1 : -1 })],
  poke: [11, n => once(n, [2, { h: -3, w: 0, eye: 'blink', mouth: 'small' }], [1, { up: 1, h: 2 }], [3, { up: 3, eye: 'happy', mouth: 'open', L: 'high', R: 'high' }], [1, { up: 1, eye: 'happy' }], [2, { h: -2, eye: 'happy' }], [2, { eye: 'happy' }])],
}

const still = matchMedia('(prefers-reduced-motion: reduce)')
const wrap = (v, n) => Math.abs(v | 0) % n // a bot file can hold any number
const pets = new Set(), byKey = new Map()
let mouse
export class Pet {
  constructor(a) { this.views = new Set(); this.act = 'idle'; this.n = Math.random() * 17 | 0; this.set(a) }
  set(a) {
    this.look = { shape: wrap(a.shape, COUNT.shape), face: wrap(a.face, COUNT.face), top: wrap(a.top, COUNT.top) }
    this.ink = { ...FIX, ...shades(/^#[0-9a-f]{6}$/i.test(a.color || '') ? a.color : COLORS[0]) }
    this.shown = ''
  }
  play(bit) { this.bit = bit; this.at = 0 }
  // pose for right now. Gaze only moves the eyes of one that isn't busy.
  pose(moving) {
    if (this.act !== 'idle') return ACTS[this.act](this.n, this.look)
    const p = this.bit ? { ...BITS[this.bit][1](this.at) } : moving ? { ...ACTS.idle(this.n) } : {}
    if (!this.bit && mouse) { const g = this.gaze(); if (g) { p.gx = g[0]; p.gy = g[1] } }
    if (this.blink > 0 && !p.eye) p.eye = 'blink'
    return p
  }
  gaze() {
    let best
    for (const c of this.views) if (c.isConnected && (!best || c.clientWidth > best.clientWidth)) best = c
    const q = best?.getBoundingClientRect()
    if (!q?.width) return
    const dx = mouse[0] - q.x - q.width / 2, dy = mouse[1] - q.y - q.height * .65
    return [Math.abs(dx) < q.width * .4 ? 0 : Math.sign(dx), dy < -q.height * .6 ? -1 : 0]
  }
  draw(moving) {
    const p = this.pose(moving), light = document.documentElement.classList.contains('light'), key = light + JSON.stringify(p)
    if (key !== this.shown) {
      this.shown = key
      this.data ||= new ImageData(G, G)
      const { out } = frame(this.look, p), d = this.data.data
      for (let i = 0; i < G * G; i++) { const c = out[i / G | 0][i % G], v = c && this.ink[light && c === 'i' ? 'k' : !light && c === 'b' ? 'h' : c]; if (v) { d[i * 4] = v[0]; d[i * 4 + 1] = v[1]; d[i * 4 + 2] = v[2] } d[i * 4 + 3] = v ? 255 : 0 }
      this.rev = (this.rev || 0) + 1
    }
    for (const c of this.views) if (c.rev !== this.rev) { c.rev = this.rev; c.getContext('2d').putImageData(this.data, 0, 0) }
  }
}

let timer
export function kick() { if (!timer) timer = setInterval(tick, 110) }
const actOf = c => /\b(thinking|talking|typing|lens|pencil|waiting|cheer|sad|asleep)\b/.exec(c.parentElement?.className || '')?.[1] || 'idle'
let quiet = 0
function tick() {
  let on = false
  for (const s of pets) {
    for (const c of s.views) if (!c.isConnected) s.views.delete(c)
    if (!s.views.size) { if ((s.gone = (s.gone || 0) + 1) > 40) { pets.delete(s); byKey.delete(s.key) } else on = true; continue } // lists get rebuilt all the time; it waits for its new spot
    s.gone = 0
    let act = 'idle', big = false
    for (const c of s.views) { const a = actOf(c); if (a !== 'idle') act = a; big ||= c.clientWidth > 90 }
    if (act !== s.act) { s.act = act; s.n = 0; s.bit = null } else s.n++
    if (still.matches) { s.n = 0; s.bit = null; s.draw(false); continue }
    if (s.bit && ++s.at >= BITS[s.bit][0]) s.bit = null
    if (s.blink > 0) s.blink--
    const moving = big && document.hasFocus() // the big one keeps breathing while you're here
    s.draw(moving)
    on ||= moving || act !== 'idle' || !!s.bit || s.blink > 0
  }
  if (!on || document.hidden) { if (++quiet > 3) { clearInterval(timer); timer = quiet = 0 } } else quiet = 0
}
// Now and then one of them does something. In between nothing runs.
setInterval(() => {
  if (document.hidden || still.matches) return
  const calm = [...pets].filter(s => s.views.size && s.act === 'idle' && !s.bit), s = calm[Math.random() * calm.length | 0]
  if (!s) return
  if (document.hasFocus() && Math.random() < .3) s.play(['look', 'look', 'hop', 'stretch', 'shuffle', 'dance'][Math.random() * 6 | 0])
  else s.blink = 1
  kick()
}, 1400)
addEventListener('pointermove', e => { mouse = [e.clientX, e.clientY]; kick() }, { passive: true })
document.documentElement.addEventListener('pointerleave', () => { mouse = null; kick() })
addEventListener('focus', kick)
document.addEventListener('visibilitychange', kick)

// Every pixel of the blob covers the same whole number of screen pixels, or the grid looks uneven.
const fit = new ResizeObserver(es => { for (const { target: e } of es) { const c = e.querySelector('canvas'), r = devicePixelRatio || 1; if (c && e.clientWidth) c.style.width = c.style.height = Math.max(1, Math.round(e.clientWidth * r * 1.12 / G)) * G / r + 'px' } })

// ---- what the rest of the app uses ----
// key ties every picture of one bot together, so its tile, its chat and its panel move as one.
export function avatar(a, cls = '', key) {
  const e = document.createElement('span')
  e.className = 'av ' + cls
  const blob = () => {
    const look = JSON.stringify([a.shape, a.color, a.face, a.top])
    let s = key && byKey.get(key)
    if (!s) { s = new Pet(a); if (key) byKey.set(s.key = key, s) } else if (s.is !== look) s.set(a)
    s.is = look
    s.gone = 0
    pets.add(s)
    const c = document.createElement('canvas')
    c.width = c.height = G
    s.views.add(c)
    s.draw(false)
    e.pet = s
    fit.observe(e)
    kick()
    return c
  }
  if (a.img) {
    const i = new Image()
    i.className = 'av-photo'
    i.src = '/file?avatar=' + encodeURIComponent(a.img)
    i.alt = ''
    i.onerror = () => i.replaceWith(blob())
    e.append(i)
  } else e.append(blob())
  return e
}
export const move = (av, bit) => { if (av?.pet && !still.matches) { av.pet.play(bit); kick() } }

const any = n => Math.random() * n | 0
export const roll = () => ({ shape: any(COUNT.shape), face: any(COUNT.face), top: Math.random() < .55 ? 0 : any(COUNT.top), color: COLORS[any(COLORS.length)] })

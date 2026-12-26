// What stands next to the pointer while a bot uses a screen: the bot itself, on its own bit of the hill. Drawn here once, from
// the same art as everywhere else, and kept as one strip of cells that screen_windows.go and mac/screen.swift cut up:
// an empty cell, a strip of snow for the box, then the bot (see acts in screen.go for which cell is what).
import { Pet, frame, ACTS, BITS } from './avatar.js'
import { GROUND, WINTER } from './scene.js'

const W = 24, H = 28
const chance = n => { const x = Math.sin(n * 127.1) * 43758.5453; return x - Math.floor(x) }
const poses = look => [
  ACTS.idle(0), ACTS.idle(9),
  ...[0, 1, 2, 3].map(n => ACTS.typing(n)),
  ...[0, 4, 8, 11, 14, 19, 23, 27].map(n => ACTS.lens(n, look)),
  ...[0, 2, 3, 4, 5, 6, 7, 9].map(n => BITS.poke[1](n)),
  { step: [1, 0], up: 1, lean: .8 }, { step: [0, 1], lean: .8 },
  ...[0, 2, 4, 6].map(n => BITS.wave[1](n)),
]

export const sheetOf = a => JSON.stringify([1, WINTER, a.shape, a.color, a.face, a.top])
export function sheet(a) {
  const { look, ink } = new Pet(a), all = poses(look), c = document.createElement('canvas'), g = c.getContext('2d')
  const px = (x, y, k, w = 1, h = 1) => { g.fillStyle = k; g.fillRect(x, y, w, h) }, put = (x, y, q) => q && ink[q] && px(x, y, `rgb(${ink[q].slice(0, 3).join()})`)
  c.width = W * (all.length + 2); c.height = H
  if (WINTER) for (let x = 0; x < W; x++) { const h = 1 + Math.round(chance(x * .7 + 5) * 1.6); px(W + x, H - 1 - h, '#fff', 1, h); chance(x + 9) > .4 && px(W + x, H - 1, '#c3d3f2') }
  all.forEach((p, i) => {
    const x0 = W * (i + 2)
    for (const [y, k, from, to] of [[21, GROUND.edge, 2, 22], [22, GROUND.grass, 1, 23], [23, GROUND.grass, 2, 22], [24, GROUND.dirt, 3, 21], [25, GROUND.dirt, 5, 18], [26, GROUND.deep, 8, 15]]) px(x0 + from, y, k, to - from)
    for (let x = 3; x < 21; x++) { if (chance(x + 70) > .7) px(x0 + x, 20, GROUND.edge); if (chance(x + 270) > .6) px(x0 + x, 24, GROUND.grass) }
    frame(look, p).out.forEach((r, y) => r.forEach((q, x) => put(x0 + x, y, q)))
  })
  return c.toDataURL('image/png').split(',')[1]
}

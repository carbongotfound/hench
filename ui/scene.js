// The hill the crew stands on, drawn in big pixels: night in dark mode, day in light mode. One still picture, redrawn only when its size or the mode changes.
const C = 3 // one pixel of the picture on screen
const NIGHT = { sky: ['#0b1130', '#101a42', '#172455', '#213166', '#2f4177'], far: '#1c2a59', mid: '#16214a', near: '#111a3a', edge: '#2f6d50', grass: '#20503f', dirt: '#163a31', deep: '#122e29' }
const DAY = { sky: ['#8fd0f4', '#a3daf7', '#b8e4f9', '#cdeefb', '#e2f6fc'], far: '#b5dcd9', mid: '#96cdb4', near: '#79bd93', edge: '#7cc76d', grass: '#5fae63', dirt: '#4f9756', deep: '#458a4f' }
// Snow lies on the hill from December to February.
export const WINTER = [11, 0, 1].includes(new Date().getMonth())
const NIGHTSNOW = { sky: ['#0d1533', '#152047', '#1e2d5c', '#2b3e72', '#3d5288'], far: '#2b3c70', mid: '#202e5c', near: '#17224a', cap: ['#5f76b3', '#5067a6', '#8ea5dc'], edge: '#f2f7ff', grass: '#c3d3f2', dirt: '#51659d', deep: '#42558a' }
const DAYSNOW = { sky: ['#a9cdea', '#b9d8ef', '#c9e2f4', '#d9ebf8', '#e8f3fb'], far: '#c3d8ea', mid: '#a5c3dd', near: '#7fa5c4', cap: ['#f3f9fe', '#fff', '#fff'], edge: '#fff', grass: '#e9f2fb', dirt: '#4f70a1', deep: '#466593' }
export const GROUND = WINTER ? NIGHTSNOW : DAY
const MOON = ['..####..', '.#####..', '####....', '###.....', '###.....', '####....', '.#####..', '..####..']
const SUN = ['..#####..', '.#######.', '#########', '#########', '#########', '#########', '#########', '.#######.', '..#####..']
const CLOUD = ['.....####......', '...#########...', '..###########..', '.##############', '###############']
const TREE = ['...#...', '..###..', '..###..', '.#####.', '.#####.', '#######', '...#...']
const CAPS = ['...#...', '..#....', '..##...', '.#.....', '.###...', '#..#...'] // the snow on a tree
const chance = n => { const x = Math.sin(n * 127.1) * 43758.5453; return x - Math.floor(x) } // the same hill every time
const ridge = (x, wide, tall, up, from) => up + Math.sin(x / wide + from) * tall + Math.sin(x / (wide * .43) + from * 2.7) * tall * .45

function draw(e, ground) {
  const day = document.documentElement.classList.contains('light'), P = WINTER ? day ? DAYSNOW : NIGHTSNOW : day ? DAY : NIGHT, clock = parseFloat(getComputedStyle(e).getPropertyValue('--top')) || 0, W = Math.ceil(e.clientWidth / C), H = Math.ceil((e.clientHeight - clock) / C), key = [W, H, day].join()
  if (!W || !H || e.dataset.scene === key) return
  e.dataset.scene = key
  document.documentElement.style.setProperty('--sky', P.sky[0]) // plain behind a phone's clock
  const c = document.createElement('canvas'), g = c.getContext('2d'), px = (x, y, k, w = 1, h = 1) => { g.fillStyle = k; g.fillRect(x | 0, y | 0, w, h) }
  const stamp = (rows, x, y, k) => rows.forEach((r, j) => [...r].forEach((q, i) => q === '#' && px((x | 0) + i, (y | 0) + j, k)))
  c.width = W; c.height = H
  const G = H - Math.round(ground / C), band = G / P.sky.length, big = Math.max(1, G / 45) // G: where the grass starts. big: a taller sky gets taller hills
  P.sky.forEach((k, b) => {
    px(0, b * band, k, W, Math.ceil(band))
    if (b) for (let y = Math.ceil((b - .3) * band); y < b * band; y++) for (let x = y % 2; x < W; x += 2) px(x, y, k)
  })
  if (day) { for (let i = 0; i < 4; i++) stamp(CLOUD, W * (.2 + i * .235), G * (.1 + chance(i + 3) * .2), '#fff'); stamp(SUN, W * .56, G * .16, '#ffe27a') } else {
    for (let i = 0; i < W * Math.min(big, 2) / 5; i++) px(chance(i) * W, chance(i + 500) * G * (big > 1.5 ? .34 : .62), chance(i + 900) > .75 ? '#fff' : '#7d8fd0')
    stamp(MOON, W * (W < 160 ? .5 : .66), G * .2, '#f6efcf')
  }
  const thin = WINTER ? 2 : 4 // snow stays above the names
  const near = x => G - ridge(x, 19, 2.4, 4, 2) * big
  for (let x = 0; x < W; x++) for (const [y, k] of [[G - ridge(x, 41, 5, 15, 1) * big, P.far], [G - ridge(x, 27, 4, 9, 4) * big, P.mid], [near(x), P.near]]) px(x, y, k, 1, G - (y | 0))
  if (WINTER) for (let x = 0; x < W; x++) [G - ridge(x, 41, 5, 15, 1) * big, G - ridge(x, 27, 4, 9, 4) * big, near(x)].forEach((y, i) => px(x, y, P.cap[i], 1, chance(x * 3 + i) > .5 ? 2 : 1))
  for (let i = 0; i < W / 34; i++) { const x = i * 34 + chance(i + 40) * 26; stamp(TREE, x, near(x + 3) - 6, P.near); WINTER && stamp(CAPS, x, near(x + 3) - 6, P.cap[2]) }
  for (const [y, k, h] of [[0, P.edge, 1], [1, P.grass, 3], [thin, P.dirt, 4], [thin + 4, P.deep, H]]) px(0, G + y, k, W, h)
  for (let x = 0; x < W; x++) { if (chance(x + 70) > .7) px(x, G - 1, P.edge); if (chance(x + 170) > .55) px(x, G + thin, P.grass); if (chance(x + 270) > .6) px(x, G + thin + 4, P.dirt) }
  e.style.background = `url(${c.toDataURL()}) 0 100% / ${W * C}px ${H * C}px no-repeat, ${P.sky[0]}`
}
const all = new Map(), sized = new ResizeObserver(es => es.forEach(({ target: e }) => draw(e, all.get(e))))
export function hill(e, ground) { all.set(e, ground); sized.observe(e) } // ground: how much of it is grass, in screen pixels
export const redrawHills = () => { for (const [e, ground] of all) e.isConnected ? draw(e, ground) : e.dataset.scene && (sized.unobserve(e), all.delete(e)) }

// Falling flakes. Moved by hand a few times a second, and only while the window can be seen: a CSS animation cost 9% of a core.
const falling = []
let fell = 0
export function snow() {
  if (!WINTER) return ''
  const e = document.createElement('div'), c = document.createElement('canvas'), g = c.getContext('2d')
  const tile = (n, seed, k) => { c.width = 100; c.height = 80; g.fillStyle = k; for (let i = 0; i < n; i++) { const s = chance(i + seed) > .8 ? 2 : 1; g.fillRect(chance(i + seed + 50) * 98 | 0, chance(i + seed + 90) * 78 | 0, s, s) } return `url(${c.toDataURL()})` }
  e.className = 'snow'
  e.style.backgroundImage = tile(9, 11, '#ffffffe0') + ',' + tile(14, 300, '#ffffff70')
  falling.push(e)
  return e
}
if (WINTER) {
  document.documentElement.classList.add('winter')
  if (!matchMedia('(prefers-reduced-motion: reduce)').matches) setInterval(() => {
    if (document.hidden) return
    fell++
    for (const e of falling) if (e.isConnected) e.style.backgroundPosition = `${fell * C % 300}px ${fell * C * 2 % 240}px, 0 ${fell * C % 240}px`
  }, 260)
}

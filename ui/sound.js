// Real recordings: feet in the snow and knocks on wood from Kenney, marimba, harp and plucked strings from VSCO 2, all CC0.
// They're only for the first run, and for when a bot is done or needs you. The volume belongs to this computer, not to the crew.
const LEVEL = { off: 0, quiet: .4 }
// Where each one sits in sounds.mp3: start and length in seconds.
const CLIPS = { step0: [0, 0.26], step1: [0.32, 0.26], step2: [0.64, 0.26], step3: [0.96, 0.26], talk0: [1.28, 0.45], talk1: [1.79, 0.45], talk2: [2.3, 0.45], come: [2.81, 1.015], hire: [3.885, 1.07], drop: [5.015, 1.112], leave: [6.187, 1.055], move: [7.302, 2.282], done: [9.645, 1.483], ask: [11.188, 1.678] }
const FIRST = 0.0004 // when the first sound starts. MP3 readers add a different bit of silence each, and this finds it back
const VOICE = [-5, 7, 0, 5, -7, 12, 2, 9] // how high each of the crew talks, in semitones, so together they stay in tune
let ctx, out, tape, lag = 0, rest

const load = () => tape ||= fetch('/sounds.mp3').then(r => r.arrayBuffer()).then(b => ctx.decodeAudioData(b)).then(b => { lag = b.getChannelData(0).findIndex(v => Math.abs(v) > .02) / b.sampleRate - FIRST; return b })
function clip(tape, name, { after = 0, up = 0, loud = 1, side = 0 } = {}) {
  const s = ctx.createBufferSource(), g = ctx.createGain(), p = ctx.createStereoPanner(), [at, long] = CLIPS[name]
  s.buffer = tape
  s.playbackRate.value = 2 ** (up / 12)
  g.gain.value = loud
  p.pan.value = side
  s.connect(g).connect(p).connect(out)
  s.start(ctx.currentTime + after, Math.max(0, at + lag), long)
}
const any = (name, n) => name + Math.floor(Math.random() * n), side = i => (i - 3.5) / 7
const SOUNDS = {
  talk: (t, i) => clip(t, any('talk', 3), { up: VOICE[i], side: side(i) }),
  walk: (t, i) => [0, .17, .33, .5, .66].forEach((after, k) => clip(t, any('step', 4), { after, side: Math.max(-1, 1 - k * .2 + side(i) * .3), loud: .35 + k * .14, up: Math.random() * 3 })),
  come: (t, i) => clip(t, 'come', { up: [0, 2, 4, 7, 9, 12, 14, 16][i] - 5, side: side(i) }),
  hire: (t, i) => clip(t, 'hire', { up: [0, 2, 4, -5, -3, 7, -1, 5][i], side: side(i) }),
  drop: (t, i) => clip(t, 'drop', { side: side(i) }),
}
export function play(...what) { try { sing(...what) } catch {} } // no sound card is no reason to stop anything
function sing(name, i = 0) {
  const level = LEVEL[localStorage.sound] ?? 1, asked = Date.now(), late = tape ? 300 : 1200
  if (!level) return
  if (!ctx) {
    ctx = new AudioContext()
    out = ctx.createGain()
    out.connect(ctx.destination)
  }
  out.gain.value = .32 * level
  // A page that may not make noise yet waits for the first click. Whatever was due before that is dropped, not played in one go.
  Promise.all([load(), ctx.resume()]).then(([tape]) => { if (Date.now() - asked < late && name in SOUNDS) SOUNDS[name](tape, i); else if (Date.now() - asked < late && name in CLIPS) clip(tape, name) }).catch(() => {})
  clearTimeout(rest)
  rest = setTimeout(() => ctx.suspend(), 4000) // an open sound line keeps a laptop awake
}

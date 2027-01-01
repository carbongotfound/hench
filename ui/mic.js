// Talking on a phone. It records here and the main computer turns it into text, so nothing heavy runs on the phone.
import { api } from './lib.js'

const LONGEST = 600e3

// Starts to record. level() is how loud it is right now, 0 to 1. Whoever started it calls text() or drop() once.
export async function record(ended) {
  const mic = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true } }).catch(x => {
    throw new Error(x.name === 'NotAllowedError' ? "Your phone didn't let Hench use the microphone. Allow it when it asks, or in your phone's settings." : "Couldn't open the microphone. Is something else using it?")
  })
  const rec = new MediaRecorder(mic), bits = [], ctx = new AudioContext(), ear = ctx.createAnalyser(), wave = new Uint8Array(ear.fftSize = 512)
  ctx.createMediaStreamSource(mic).connect(ear)
  ctx.resume().catch(() => {})
  rec.ondataavailable = e => bits.push(e.data)
  const stopped = new Promise(ok => { rec.onstop = ok }), since = Date.now()
  const close = async () => { clearTimeout(limit); mic.getTracks().forEach(t => { t.onended = null; t.stop() }); if (rec.state !== 'inactive') rec.stop(); await stopped; ctx.close() }
  const limit = setTimeout(ended, LONGEST)
  mic.getTracks()[0].onended = ended // a call came in, or the phone took the mic away
  rec.start(1000)
  return {
    since,
    level() { ear.getByteTimeDomainData(wave); return Math.min(1, Math.max(...wave.map(v => Math.abs(v - 128))) / 80) },
    drop: close,
    async text() {
      await close()
      const pcm = (await new OfflineAudioContext(1, 1, 16000).decodeAudioData(await new Blob(bits, { type: rec.mimeType }).arrayBuffer())).getChannelData(0)
      return (await api('hear', wav(pcm))).text
    },
  }
}

function wav(pcm) {
  const v = new DataView(new ArrayBuffer(44 + pcm.length * 2)), word = (at, s) => [...s].forEach((c, i) => v.setUint8(at + i, c.charCodeAt()))
  word(0, 'RIFF'); v.setUint32(4, 36 + pcm.length * 2, true); word(8, 'WAVEfmt '); v.setUint32(16, 16, true); v.setUint16(20, 1, true); v.setUint16(22, 1, true)
  v.setUint32(24, 16000, true); v.setUint32(28, 32000, true); v.setUint16(32, 2, true); v.setUint16(34, 16, true); word(36, 'data'); v.setUint32(40, pcm.length * 2, true)
  pcm.forEach((s, i) => v.setInt16(44 + i * 2, Math.max(-1, Math.min(1, s)) * 32767, true))
  return new Blob([v], { type: 'audio/wav' })
}

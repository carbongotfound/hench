// What's new, told by the crew. Add a version only when people would notice the change: most updates say nothing.
// Newest first. Each line is [who from CREW says it, what].
import { $, api, btn, dialog, REPO } from './lib.js'
import { st } from './app.js'
import { avatar, move } from './avatar.js'
import { hill, snow } from './scene.js'
import { CREW } from './crew.js'

export const NEWS = [
  ['0.2.0', [
    [0, "Ask us something while we're busy. You get your answer right away and the job keeps going."],
    [4, 'Tired of saying yes? Settings, Permissions. On Full we just do it, and only ask before the scary stuff, like buying.'],
    [1, 'You can watch us use your screen now. Click the picture to make it bigger, or press Esc twice there to stop us.'],
    [2, 'When a site wants a login, you type the password and we never see it. Pictures, videos and PDFs open right in here too.'],
    [6, 'Bring what another AI knows about you. Settings, Bot, and no more explaining yourself from scratch.'],
  ]],
  ['0.1.0', [
    [0, 'It snowed on the hill. Nobody shovelled.'],
    [7, "We make little sounds now, when we're done or need you. Too much? Settings, General."],
    [2, 'Give us something slow, like an upload, and we stay on it and tell you when it\'s finished.'],
    [1, 'Files, Knows and Setup moved in together, under Bot settings. Routines got a tab of their own.'],
  ]],
]
const PAUSE = 3 * 864e5 // updates can come daily, news shouldn't
const cut = v => [v.split('-')[0], v.includes('-') ? 0 : 1, v] // a beta comes before the finished one
export const older = (a, b) => { const x = cut(a), y = cut(b), by = (p, q) => p.localeCompare(q, undefined, { numeric: true }); return (by(x[0], y[0]) || x[1] - y[1] || by(a, b)) < 0 }

// Which news to show now. Anything held back because the last one was too recent comes along next time.
export function due(version, seen, last, now = Date.now(), all = NEWS) {
  if (now - last < PAUSE) return []
  return all.filter(([v]) => older(seen, v) && !older(version, v)).flatMap(([, lines]) => lines).slice(0, 5)
}
export function tellNews(lines = NEWS[0][1], version = NEWS[0][0]) {
  const who = [...new Set(lines.map(l => l[0]))], faces = who.map(i => avatar(CREW[i].avatar)), top = $('div', { cls: 'newstop' }, snow(), faces)
  const d = dialog('news', top, $('div', { cls: 'pad' }, $('h2', {}, "What's new", $('small', {}, version)),
    lines.map(([i, text]) => $('div', { cls: 'said' }, avatar(CREW[i].avatar), $('p', {}, $('b', {}, CREW[i].name), text))),
    $('div', { cls: 'end' }, // a beta has no page of its own that everyone can open
      btn('Check out the full changelog', () => api('open', { text: REPO + '/releases' + (st.version.includes('-') ? '' : '/tag/v' + version) }), 'quiet'),
      btn("Don't show these", () => { localStorage.noNews = '1'; d.close() }, 'quiet'), btn('Nice', () => d.close(), 'go'))))
  hill(top, 30)
  setTimeout(() => faces.forEach(f => move(f, 'wave')), 350)
  return d
}
// After an update, once the window is up.
export function afterUpdate(version, isNew) {
  // Read means closed by hand. The window goes away twice in an update, once for the main computer's and once for its own, and took the news along.
  const read = () => { localStorage.newsRead = version; localStorage.newsReadAt = Date.now() } // not newsSeen, which counted what nobody got to read
  if (isNew || localStorage.noNews || !localStorage.newsRead && !localStorage.newsSeen) return read() // a computer that was only just linked missed nothing
  if (older(st.here.version, version)) return // this computer still has its own restart coming
  const lines = due(version, localStorage.newsRead || '0', +localStorage.newsReadAt || 0)
  if (lines.length) tellNews(lines, version).addEventListener('close', read)
}

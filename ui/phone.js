// How a phone gets in. An iPhone keeps the storage of a home screen app apart from Safari's, so the code is used by the app and not here in Safari.
import { $, icon } from './lib.js'
import { avatar, move } from './avatar.js'
import { hill, snow } from './scene.js'
import { CREW } from './crew.js'

const code = new URLSearchParams(location.search).get('c') || '', apple = /iPhone|iPad|iPod/.test(navigator.userAgent) || navigator.maxTouchPoints > 1 && /Mac/.test(navigator.userAgent)
const app = navigator.standalone || matchMedia('(display-mode: standalone)').matches
document.documentElement.classList.add('phone')
document.documentElement.classList.toggle('light', matchMedia('(prefers-color-scheme: light)').matches)
const guv = avatar(CREW[0].avatar), line = $('p', { cls: 'line', role: 'status' }), under = $('div', { cls: 'floor' }), sky = $('div', { cls: 'sky' }, snow())
document.body.append($('div', { cls: 'start door' }, $('div', { cls: 'stage' }, sky, $('div', { cls: 'talk' }, line), $('div', { cls: 'gang' }, $('div', { cls: 'one hired' }, guv, $('b', {}, 'Guv')))), under))
hill(sky, 48)
setTimeout(() => move(guv, 'wave'), 400)

async function enter(c) {
  const r = await fetch('/phone/in', { method: 'POST', body: JSON.stringify({ code: c }) })
  if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || "That didn't work. Try again.")
  location.replace('/')
}
function typed(says) {
  const box = $('input', { cls: 'name', placeholder: 'ABCD-EFGH', maxLength: 9, 'aria-label': 'Code', autocomplete: 'off', autocapitalize: 'characters', spellcheck: false }), err = $('p', { cls: 'hint', role: 'alert' })
  line.textContent = says
  under.replaceChildren($('form', { onsubmit: async e => { e.preventDefault(); err.textContent = ''; try { await enter(box.value) } catch (x) { err.textContent = x.message } } }, box, $('button', { cls: 'btn go' }, 'Let me in')), err,
    $('p', { cls: 'hint' }, 'On your computer: Hench, Settings, Devices, Add a phone. The code is under the picture.'))
}
if (!app && apple) {
  line.textContent = 'Put us on your home screen, then open us from there.'
  under.replaceChildren($('ol', { cls: 'steps3' },
    $('li', {}, $('span', {}, 'Tap ', $('b', {}, 'Share'), icon('share')), $('small', {}, "Don't see it? It's behind the three dots.")),
    $('li', {}, $('span', {}, 'Pick ', $('b', {}, 'Add to Home Screen'))),
    $('li', {}, $('span', {}, 'Open ', $('b', {}, 'Hench'), ' from there'))),
    $('p', { cls: 'hint' }, 'It has to be the icon. Notifications only work from there.'))
} else if (!code) typed('Who goes there? I need a code.')
else if (app) {
  line.textContent = 'One second, checking the list.'
  enter(code).catch(x => typed(navigator.onLine === false ? "I can't reach home. Is Tailscale on?" : 'That code is used up. Got a new one?'))
} else {
  line.textContent = "There you are. Come on in."
  const err = $('p', { cls: 'hint', role: 'alert' })
  under.replaceChildren($('button', { cls: 'btn go', onclick: () => enter(code).catch(x => { typed(x.message) }) }, 'Open Hench'), err, $('p', { cls: 'hint' }, "After that, add it to your home screen from your browser's menu."))
}

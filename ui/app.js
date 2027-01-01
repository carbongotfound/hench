import { ver, $, api, go, icon, ib, btn, day, when, size, md, dialog, confirmBox, askText, menu, note, copy, download, pickFile, gr, bx, ln, act, chips, find, sw } from './lib.js'
import { avatar, move } from './avatar.js'
import { sheet, sheetOf } from './stand.js'
import { newBot, editGroup, newGroup, editSection, settings, start, nearLimit, macRows } from './forms.js'
import { botPage } from './page.js'
import { hill, redrawHills, snow } from './scene.js'
import { play } from './sound.js'
import { afterUpdate, older as oldVersion } from './news.js'
import { apps } from './apps.js'
import { canRing, ringOn, keepRinging } from './ring.js'
import { CREW } from './crew.js'
import { record } from './mic.js'

export const st = { cur: '', msgs: [], more: false, live: {}, runs: {}, open: {}, page: '' }
export const bot = id => st.bots.find(b => b.id === id)
export const visible = () => st.bots.filter(b => !b.hidden)
const body = document.body
const people = () => st.bots.filter(b => !b.group)

export async function load() {
  const [s, here] = await Promise.all([api('state'), api('here')])
  st.here = here
  document.documentElement.classList.toggle('phone', !!here.phone)
  for (const k of ['bots', 'routines', 'skills', 'facts', 'vault', 'runs', 'phones']) s[k] ||= [] // Go sends an empty list as null
  for (const k of ['providers', 'apps', 'rules']) s.config[k] ||= []
  s.days ||= {}
  Object.assign(st, s, { runs: Object.fromEntries(s.runs.map(r => [r.chat + '|' + r.bot, r])) })
  theme()
  for (const b of st.bots) if (!b.group && !b.avatar.img && b.stand !== sheetOf(b.avatar)) api('stand', { id: b.id, do: sheetOf(b.avatar), text: sheet(b.avatar) }).catch(() => {}) // for when it uses a screen
}
export function theme() {
  const t = st.config.theme || 'dark'
  document.documentElement.classList.toggle('light', t === 'light' || (t === 'system' && matchMedia('(prefers-color-scheme: light)').matches))
  redrawHills()
}
matchMedia('(prefers-color-scheme: light)').addEventListener('change', () => st.config && theme())

// text on a coloured bubble: whichever of dark or white is easier to read
const onColor = hex => {
  const [r, g, b] = [1, 3, 5].map(i => { const c = parseInt(hex.slice(i, i + 2), 16) / 255; return c <= .04 ? c / 12.92 : ((c + .055) / 1.055) ** 2.4 })
  return .2126 * r + .7152 * g + .0722 * b > .3 ? '#16130f' : '#fff'
}
export const host = () => st.computers[0] // where the bots live
export const mine = () => st.computers.find(c => c.id === st.me) || host() // the one you're sitting at
export const safe = () => host().os === 'darwin' ? `${host().name}'s keychain` : host().os === 'windows' ? `your Windows account on ${host().name}` : host().name
const dim = hex => '#' + [1, 3, 5].map(i => Math.round(parseInt(hex.slice(i, i + 2), 16) * .88).toString(16).padStart(2, '0')).join('') // bubbles sit a touch darker than the character
function paint(b) {
  const hex = st.config.accent === 'plain' ? (document.documentElement.classList.contains('light') ? '#1b1b1b' : '#e9e9e9') : dim(b?.group ? '#4b8df8' : b?.avatar.color || '#f25d50')
  document.documentElement.style.setProperty('--me', hex)
  document.documentElement.style.setProperty('--on-me', onColor(hex))
}

export function face(b, cls = '') {
  if (!b) return $('span', { cls: 'av ' + cls })
  if (!b.group) { return avatar(b.avatar, cls, b.id) }
  return $('span', { cls: 'av duo' + (cls.includes('big') ? ' big' : '') }, (b.members || []).slice(0, 2).map(m => bot(m) && avatar(bot(m).avatar, mood(bot(m)), m)))
}
const runsIn = chat => Object.values(st.runs).filter(r => r.chat === chat)
// What a bot is up to, as the class that makes its character act it out.
const poseOf = r => r.state === 'thinking' ? 'thinking' : r.state === 'waiting for you' ? 'waiting' : /^(web|read|find|recall|routine)$/.test(r.tool) ? 'lens' : /^(write|edit|remember|show|image)$/.test(r.tool) ? 'pencil' : 'typing'
const moments = {} // a short cheer or a sad shake once the work is over
const moment = (id, what) => { moments[id] = what; setTimeout(() => { delete moments[id]; drawRail(); if (bot(st.cur)) { drawPill(); drawPage() } }, 2400) }
export const mood = b => {
  if (st.lost) return 'asleep'
  const r = b.group ? runsIn(b.id)[0] : runsIn(b.id).concat(Object.values(st.runs).filter(r => r.bot === b.id))[0]
  if (!r) return moments[b.id] || ''
  return Object.values(st.live).some(l => l.bot === r.bot) && r.chat === st.cur ? 'talking' : poseOf(r)
}
export const sub = b => b.group ? (b.members || []).map(m => bot(m)?.name).filter(Boolean).join(', ') : b.role

// ---- the lineup: the crew stands on the hill across the top ----
const rail = $('nav', { cls: 'rail', 'aria-label': 'Bots' })
hill(rail, 39)
const flakes = snow()
export const sections = () => [...new Set(st.bots.map(b => b.section).filter(Boolean))]
const shut = s => !!localStorage['shut:' + s]
const order = () => {
  const v = visible(), rest = v.filter(b => !b.pinned)
  return [...v.filter(b => b.pinned), ...['', ...sections()].flatMap(s => rest.filter(b => (b.section || '') === s))]
}
export const title = b => [b.name, sub(b)].filter(Boolean).join(' · ')
let drawnHere = ''
// A bot at work redraws the lineup all the time. Between press and release that would take the button away from under the mouse, and the click with it.
let press = false, missed = false
rail.addEventListener('pointerdown', e => { press = e.button === 0 })
const lift = () => setTimeout(() => { press = false; if (missed) { missed = false; drawRail() } }) // after the click
for (const e of ['pointerup', 'dragend', 'blur']) addEventListener(e, lift)
addEventListener('pointercancel', () => dragged || lift()) // a drag starts with one
export function drawRail() {
  if (press) { missed = true; return }
  const at = rail.querySelector('.bots')?.scrollLeft || 0, list = order(), hid = st.bots.filter(b => b.hidden)
  const tile = b => $('button', { cls: 'tile' + (b.id === st.cur ? ' on' : '') + (b.pinned ? ' big' : ''), 'data-id': b.id, 'aria-label': b.name + (b.unread ? `, ${b.unread} new` : ''), 'aria-current': b.id === st.cur && 'true',
    onclick: () => { hideCard(); show(b.id) }, oncontextmenu: e => { e.preventDefault(); hideCard(); botMenu(b, e.clientX, e.clientY) },
    onmouseenter: e => hoverCard(b, e.currentTarget), onmouseleave: hideCard,
    draggable: String(!st.here.phone), ondragstart: e => { hideCard(); dragged = b.id; e.dataTransfer.setData('text/plain', b.name); e.dataTransfer.effectAllowed = 'move' }, ondragend: () => { dragged = ''; mark() }, ondragover: e => mark(e, b), ondrop: go(e => { e.preventDefault(); const id = dragged, after = below(e); mark(); return id && id !== b.id && moveBot(id, b.id, after) }) },
    face(b, mood(b)), $('b', {}, b.name), b.unread > 0 && $('span', { cls: 'dot' }, b.unread > 9 ? '9+' : b.unread))
  const pins = list.filter(b => b.pinned), others = list.filter(b => !b.pinned)
  let sec = ''
  const box = $('div', { cls: 'bots', onwheel: e => { if (!e.deltaX) box.scrollLeft += e.deltaY } }, pins.map(tile), others.map(b => {
    const s = b.section || '', head = s !== sec && s ? secHead(s, others.filter(x => x.section === s)) : null
    sec = s
    return [head, (!s || !shut(s) || b.id === st.cur) && tile(b)]
  }), $('button', { cls: 'spot', title: 'New bot or group', 'aria-label': 'New bot or group', onclick: e => { const r = e.currentTarget.getBoundingClientRect(); newMenu(r.left, r.bottom + 6) } }, $('i', {}, icon('plus')), $('b', {}, 'New')),
    hid.length > 0 && $('button', { cls: 'away-now', onclick: e => { const r = e.currentTarget.getBoundingClientRect(); menu(r.left, r.bottom, hid.map(b => ['eye', b.name, () => show(b.id)])) } }, `${hid.length} hidden`))
  const pc = mine(), away = pc.id && host().name, me = $('button', { cls: 'who-am-i', title: `${pc.name}${away ? ', on ' + away : ''}\nYour computers, right-click to rename`, 'aria-label': 'Your computers, on ' + pc.name, onclick: () => settings('devices'), oncontextmenu: e => { e.preventDefault(); renamePC() } },
    $('span', { cls: 'pc' }, icon(pc.kind || 'desktop'), away && $('i', { cls: st.lost ? 'off' : '' })), $('span', { cls: 'x' }, $('b', {}, pc.name), $('small', {}, away ? (st.lost ? 'Looking for ' : 'On ') + away : 'This computer')))
  drawnHere = JSON.stringify([st.here, st.next]) // load() changes both without drawing
  rail.replaceChildren(flakes, box, $('div', { cls: 'booth' }, behind() && (st.here.update || st.next?.ready || !/key|Applications/.test(st.here.updateErr)) ? $('button', { cls: 'btn go upd', title: 'Install ' + ver(behind()), 'aria-label': 'Install the update', onclick: go(updateNow) }, 'Update') : /key|Applications/.test(st.here.updateErr) ? $('button', { cls: 'btn upd', title: st.here.updateErr, onclick: () => settings('updates') }, 'Can\'t update') : $('span', { cls: 'word' }, 'hench', st.here.version.includes('-beta') && $('small', {}, 'BETA')),
    $('div', { cls: 'foot' }, me, ib('search', 'Search (Ctrl+K)', () => palette()), ib('plug', 'Connect apps (Ctrl+Shift+M)', () => apps()), ib('gear', 'Settings (Ctrl+,)', () => settings()))))
  box.scrollLeft = at
  if (seen !== st.cur) { seen = st.cur; box.querySelector('.on')?.scrollIntoView({ inline: 'nearest', block: 'nearest' }) }
}
let seen = ''
let dragged = ''
const below = e => { const r = e.currentTarget.getBoundingClientRect(); return e.clientX > r.left + r.width / 2 }
function mark(e) { // the line that shows where a dragged bot will land
  rail.querySelectorAll('.above, .under').forEach(x => x.classList.remove('above', 'under'))
  if (e && dragged && e.currentTarget.dataset.id !== dragged) { e.preventDefault(); e.currentTarget.classList.add(e.currentTarget.dataset.id && !below(e) ? 'above' : 'under') }
}
const moveBot = async (id, to, after) => { await api('bot/do', { id, do: 'move', text: to, on: after }); await load(); redraw() }
const secHead = (s, bs) => { // click folds it, right-click or the dots edit it, and bots can be dropped on it
  const off = shut(s), n = off ? bs.filter(b => b.id !== st.cur).reduce((a, b) => a + b.unread, 0) : 0, more = e => { e.preventDefault(); e.stopPropagation(); secMenu(s, e.clientX || e.currentTarget.getBoundingClientRect().left, e.clientY || e.currentTarget.getBoundingClientRect().bottom) }
  return $('div', { cls: 'sec' + (off ? ' off' : ''), oncontextmenu: more, ondragover: e => mark(e), ondrop: go(e => { e.preventDefault(); const id = dragged; mark(); return id && id !== bs[0].id && moveBot(id, bs[0].id, false) }) },
    $('button', { cls: 'x', 'aria-expanded': String(!off), title: (off ? 'Show ' : 'Fold ') + s + '. Right-click to edit', onclick: () => { off ? delete localStorage['shut:' + s] : localStorage['shut:' + s] = '1'; drawRail() } }, $('b', {}, s), off && $('i', {}, n ? `${n} new` : bs.filter(b => b.id !== st.cur).length)),
    $('button', { cls: 'm', title: 'Edit section', 'aria-label': 'Edit ' + s, onclick: more }, icon('more')))
}
const secMenu = (s, x, y) => menu(x, y, [['edit', 'Edit section', () => editSection(s)], ['x', 'Remove section', () => putIn('', st.bots.filter(b => b.section === s))]])
export async function putIn(section, bots) { for (const b of bots) await api('bot', { id: b.id, set: { section, pinned: false } }); await load(); redraw() }
// The version to offer: one this computer has waiting, one its main computer has waiting, or the newer one that already runs there.
export const behind = () => [st.here.update, mainNext(), st.here.hostVersion].filter(v => v && oldVersion(st.here.version, v)).sort((a, b) => oldVersion(a, b) ? 1 : -1)[0] || mainNext()
// What the main computer has waiting. The page can still hold what it said before it started again, so its version decides.
const mainNext = () => { const v = st.next?.ready || '', has = st.here.host ? st.here.hostVersion : st.here.version; return v && has && !oldVersion(has, v) ? '' : v }
// One yes is for all computers. The main one goes first, and the linked ones follow it by themselves (follow in update.go).
const mainOld = v => !!(st.here.host && (mainNext() || st.here.hostVersion && oldVersion(st.here.hostVersion, v)))
export const updateNow = async () => {
  const v = behind()
  if (!v) return
  if (mainOld(v) && !mainNext()) { // this one heard of it first
    note(`Getting it for ${host().name} too…`)
    try { await api('update/main', { do: 'check' }) } catch (x) { note(`${host().name} couldn't get it: ${x.message}`) }
    await load()
  }
  if (st.here.host && mainNext()) await api('update/main', { do: 'now' })
  else if (oldVersion(st.here.version, v)) {
    if (!st.here.update) { note('Getting the update…'); await api('update', { do: 'check' }) }
    await api('update', { do: 'now' })
  }
  await load(); await freshHere(); drawUpdate()
}
const nudge = $('div', { cls: 'nudge', role: 'status' })
let told = '', waved = '' // the version whose "Installing" was closed. It still installs
function drawUpdate() {
  const v = behind(), mine = oldVersion(st.here.version, v), main = mainNext(), old = mainOld(v), auto = v && st.here.host && mine && !old, err = st.next?.err, why = err || st.here.updateErr
  const going = st.here.updating || main && st.next?.yes || auto && !st.here.updateErr
  if (auto && !st.here.follows && st.here.update && told !== v && !Object.keys(st.runs).length) { told = v; api('update', { do: 'now' }).then(freshHere, x => note(x.message)) } // up to 0.2.0-beta.8 it needs its window for that
  if (!v || !st.config?.ready || (going ? waved : localStorage.updateLater) === v) return nudge.remove()
  const key = v + going + auto + mine + why + Object.values(st.runs).map(r => r.bot)
  if (nudge.isConnected && nudge.dataset.key === key) return
  nudge.dataset.key = key
  const busy = [...new Set(Object.values(st.runs).map(r => bot(r.bot)?.name).filter(Boolean))]
  const guv = $('span', { cls: 'who' }, avatar(CREW[0].avatar))
  nudge.replaceChildren(guv, going
    ? $('div', {}, $('b', {}, 'Installing Hench ' + ver(v)), $('p', {}, busy.length ? `As soon as ${busy.length > 1 ? 'the bots are' : busy[0] + ' is'} done. It starts again by itself.` : 'Back in a few seconds.'), ib('x', 'Close. It still installs', () => { waved = v; drawUpdate() }, 'shut'))
    : $('div', {}, $('b', {}, auto ? `${st.here.name} still has ${ver(st.here.version)}` : st.here.host && !mine ? `${host().name} can get ${ver(v)}` : `Hench ${ver(v)} is out`),
      $('p', {}, why ? 'Last try: ' + why : (!mine ? `${st.here.name} already has it.` : st.computers.length > 1 ? 'Want to install it on all your computers?' : 'Want to install it?') + ' If a bot is busy it waits, then it starts again by itself.'),
      $('div', { cls: 'end' }, btn('Later', () => { localStorage.updateLater = v; drawUpdate() }, 'quiet'), btn('Install', go(updateNow), 'go'))))
  body.append(nudge)
}
export const freshHere = async () => {
  st.here = await api('here')
  if (JSON.stringify([st.here, st.next]) !== drawnHere) { drawRail(); document.dispatchEvent(new Event('fresh')) }
  drawUpdate()
}
// A linked computer's window only hears its main computer's events, so it has to ask its own Hench about updates.
// It fetches an update when its main computer has a newer version, and then the window asks about it.
let waitTill = 0
const askHere = async () => {
  try {
    await freshHere()
    if (st.here.phone || !st.config?.ready || !behind() || Date.now() < waitTill) return
    if (!st.here.update && oldVersion(st.here.version, behind())) { waitTill = Date.now() + 6e5; await api('update', { do: 'check' }); await freshHere() }
  } catch {} // the button on top says what's wrong when it's pressed
}
setInterval(askHere, 6e4)
addEventListener('focus', askHere)
export async function renamePC() { const n = await askText('Name this computer', mine().name, 'Bots use this name when they work on it.'); if (n) { await api('here', { set: { name: n } }); st.here.name = n; mine().name = n; drawRail(); document.dispatchEvent(new Event('fresh')) } }
const preview = (b, l) => (l.from === 'me' ? 'You: ' : b.group || l.from !== b.id ? who(l.from) + ': ' : '') + l.text.replace(/\[([^\]]*)\]\([^)]*\)?/g, '$1').replace(/\*\*|`|^#+ /gm, '')
const rename = async b => { const n = await askText('Rename ' + b.name, b.name); if (n) await botSet(b.id, { name: n }) }
const runsLine = b => { const r = runsIn(b.id)[0] || Object.values(st.runs).find(r => r.bot === b.id); return r ? r.state + '…' : '' }
const newMenu = (x, y) => menu(x, y, [['plus', 'New bot', () => newBot()], ['people', 'New group chat', newGroup], ['folder', 'New section', () => editSection('')], ['save', 'Add a bot from a file', importBot]])
export async function importBot() {
  const [f] = await pickFile('.json')
  if (f) { const id = await api('import', { text: await f.text() }); await load(); show(id); note('Added. Its routines are paused until you turn them on.') }
}
let card, cardT
function hoverCard(b, tile) {
  if (st.here.phone) return
  hideCard() // the tile may have been redrawn under the mouse, and then nobody left the old one
  cardT = setTimeout(() => {
    if (!tile.isConnected) return
    const l = st.last[b.id], m = mood(b), r = tile.getBoundingClientRect()
    card = $('div', { cls: 'hover' }, $('b', {}, b.name), $('small', {}, sub(b)), runsLine(b) ? $('p', {}, runsLine(b)) : l && $('p', {}, preview(b, l)))
    body.append(card)
    card.style.left = Math.max(8, Math.min(r.left, innerWidth - card.offsetWidth - 8)) + 'px'
    card.style.top = r.bottom + 10 + 'px'
  }, 350)
}
function hideCard() { clearTimeout(cardT); card?.remove() }

export async function botDo(id, what) { const r = await api('bot/do', { id, do: what }); await load(); redraw(); return r }
export async function botSet(id, set) { await api('bot', { id, set }); await load(); redraw() }
export async function shareBot(b) {
  const t = await api('export/' + b.id)
  if (await confirmBox('Save ' + b.name + ' as a file?', `The file has its instructions, ${t.routines?.length || 0} routines and your ${t.skills?.length || 0} skills. Chats, memory and passwords stay out. Read it before you send it to anyone.`, 'Save file', false)) download(b.name + '.json', JSON.stringify(t, null, 2))
}
export function botMenu(b, x, y) {
  menu(x, y, [
    b.group ? ['edit', 'Edit', () => editGroup(b)] : ['gear', 'Bot settings', async () => { await show(b.id); openPage('settings') }],
    ['edit', 'Rename', () => rename(b)],
    ['pin', b.pinned ? 'Unpin' : 'Pin', () => botSet(b.id, { pinned: !b.pinned })],
    [b.muted ? 'bell' : 'mute', b.muted ? 'Turn notifications on' : 'Mute notifications', () => botSet(b.id, { muted: !b.muted })],
    ['mail', 'Mark as unread', async () => { if (st.cur === b.id) await show(order().find(o => o.id !== b.id)?.id || ''); return botDo(b.id, 'unread') }],
['folder', 'Move to section', () => menu(x, y, [...sections().filter(s => s !== b.section).map(s => ['folder', s, () => putIn(s, [b])]), ['plus', 'New section', () => editSection('', b)], b.section && '-', b.section && ['x', 'Take out of ' + b.section, () => putIn('', [b])]])],
    ['left', 'Move left', () => botDo(b.id, 'up')], ['right', 'Move right', () => botDo(b.id, 'down')], '-',
    !b.group && ['dup', 'Duplicate', async () => show(await botDo(b.id, 'duplicate'))],
    !b.group && ['save', 'Save as a file', () => shareBot(b)],
    ['eye', b.hidden ? 'Unhide' : 'Hide', async () => { await botSet(b.id, { hidden: !b.hidden }); if (!b.hidden) note('Hidden. It waits at the end of the lineup.') }],
    '-',
    ['reset', 'Clear this chat', async () => { if (await confirmBox('Clear the chat with ' + b.name + '?', 'Every message goes away for good. Memory, routines and files stay.', 'Clear')) await botDo(b.id, 'reset') }],
    ['trash', 'Delete', async () => { if (await confirmBox('Delete ' + b.name + '?', b.group ? 'The group and its chat go away for good. The bots stay.' : 'Its chat, memory, routines and own files go away for good.', 'Delete')) { await botDo(b.id, 'delete'); if (st.cur === b.id) show(order()[0]?.id || '') } }, 'bad'],
  ])
}

// ---- chat ----
const main = $('main'), scroll = $('div', { cls: 'scroll', tabIndex: -1 }), log = $('div', { cls: 'log' }), pill = $('header', { cls: 'pill' }), comp = $('div', { cls: 'comp' }), page = $('section', { cls: 'page' })
scroll.append(log)
main.append(pill, scroll, comp)
const down = $('div', { cls: 'down' }, ib('down', 'Newest message', () => toEnd(true), 'ring'))
let stick = true, lastTop = 0, held = false, hand = 0 // hand: when the person last scrolled by themselves
for (const e of ['wheel', 'touchmove', 'keydown']) scroll.addEventListener(e, () => { hand = Date.now() }, { passive: true })
scroll.addEventListener('pointerdown', () => { held = true })
addEventListener('pointerup', () => { held = false })
scroll.addEventListener('scroll', () => {
  const top = scroll.scrollTop, end = scroll.scrollHeight - top - scroll.clientHeight < 60
  if (end) stick = true
  else if (top < lastTop - 2 && (held || Date.now() - hand < 700)) stick = false // only the person scrolling up lets go, not a message that went away
  lastTop = top
  stick ? down.remove() : comp.append(down)
  if (scroll.scrollTop < 200 && st.more && !st.loading) older()
}, { passive: true })
const toEnd = smooth => scroll.scrollTo({ top: scroll.scrollHeight, behavior: smooth ? 'smooth' : 'instant' })
const settle = new ResizeObserver(() => stick && toEnd())
settle.observe(log)
settle.observe(scroll) // the message box growing pushes it up

// Switching shows right away, with the chat as it was last time. What the main computer has comes after, it can be far away.
// All chats are fetched ahead and kept up to date, so a click never waits for the line to it.
const kept = {}
let came = null // what arrives while a chat is still on its way
async function ahead() {
  for (const b of order()) if (b.id !== st.cur && !kept[b.id]) {
    const r = await api('chat/' + b.id).catch(() => null)
    if (r && b.id !== st.cur) kept[b.id] ||= r.msgs || []
  }
}
export async function show(id, around, stay) {
  const b = bot(id), same = st.cur === id
  if (b && !stay && trail[spot] !== id) { trail = [...trail.slice(0, spot + 1), id].slice(-50); spot = trail.length - 1 }
  if (drafts[st.cur]) drafts[st.cur].quote = st.quote
  if (!same && !came) kept[st.cur] = st.msgs.slice(-60)
  st.cur = b ? id : ''
  st.page = ''
  st.live = {}
  st.quote = drafts[st.cur]?.quote || null
  localStorage.last = st.cur
  if (!b) { came = null; st.msgs = []; drawRail(); drawPill(); log.replaceChildren(); comp.replaceChildren(); page.remove(); return }
  paint(b)
  const mine = came = [], old = !around && kept[id]
  b.unread = 0
  stick = !around
  if (!same) {
    st.msgs = old || []; st.more = false
    if (old) drawLog()
    else { log.replaceChildren(); drawBusy() }
  }
  drawRail(); drawPill(); drawComp(); drawPage()
  if (!around) { toEnd(); st.here.phone || comp.querySelector('textarea')?.focus() } // on a phone the keyboard would jump up
  tellView()
  const r = await api('chat/' + id + (around ? '?around=' + around : ''))
  if (came !== mine) return // another click since
  came = null
  st.more = r.more
  if (same || !old || JSON.stringify(st.msgs) !== JSON.stringify(r.msgs || [])) { st.msgs = r.msgs || []; drawLog() }
  for (const msg of mine) on.msg({ chat: id, msg })
  if (around) {
    const m = log.querySelector(`[data-id="${around}"]`)
    m?.scrollIntoView({ block: 'center' })
    m?.classList.add('found')
  } else if (stick) toEnd()
}
async function older() {
  st.loading = true
  try {
    const id = st.cur, r = await api(`chat/${id}?before=${st.msgs[0].id}`)
    if (st.cur !== id) return
    const h = scroll.scrollHeight, t = scroll.scrollTop
    st.msgs = [...r.msgs, ...st.msgs]
    st.more = r.more
    drawLog()
    scroll.scrollTop = t + scroll.scrollHeight - h
  } catch (x) { note(x.message) } finally { st.loading = false }
}
export function redraw() {
  if (st.cur && !bot(st.cur)) return show(order()[0]?.id || '')
  drawRail(); drawPill(); drawPage(); paint(bot(st.cur)); drawLimit()
}
const PAGE_OF = { setup: 'settings', knows: 'knowledge', files: 'files', routines: 'routines', usage: 'usage' }, APPS_OF = { apps: 'all', skills: 'mine', templates: 'templates' }
document.addEventListener('place', e => { const k = e.detail; PAGE_OF[k] ? openPage(PAGE_OF[k]) : APPS_OF[k] ? apps(APPS_OF[k]) : settings(k) }) // a link in a bot's message, see help.go
export function openPage(tab) { st.page = tab; drawPill(); drawPage(); page.scrollTop = 0 }
const TABS = [['', 'Chat'], ['routines', 'Routines'], ['settings', 'Bot settings'], ['usage', 'Usage']], PAGES = [['settings', 'Setup'], ['knowledge', 'Knows'], ['files', 'Files']]
const tabs = (list, on, cls) => $('div', { cls: 'tabs ' + cls, role: 'tablist' }, list.map(([k, t]) => $('button', { role: 'tab', 'aria-selected': String(on === k), cls: on === k ? 'on' : '', onclick: () => openPage(k) }, t)))
function drawPill() {
  const b = bot(st.cur)
  pill.style.display = b ? '' : 'none'
  if (!b) return
  pill.replaceChildren($('h1', {}, b.name), $('small', {}, sub(b)),
    b.group ? tabs([TABS[0], PAGES[2], TABS[3]], st.page, '') : tabs(TABS, PAGES.some(([k]) => k === st.page) ? 'settings' : st.page, ''),
    st.here.phone ? ib('more', 'More for ' + b.name, e => { const r = e.currentTarget.getBoundingClientRect(); botMenu(b, r.right, r.bottom + 4) }) : '')
}
let width = innerWidth, trail = [], spot = -1
addEventListener('resize', () => { if ((width > 760) !== (innerWidth > 760)) { drawRail(); drawPill() } width = innerWidth })
pill.addEventListener('contextmenu', e => { e.preventDefault(); botMenu(bot(st.cur), e.clientX, e.clientY) })

// An app's values come as JSON. People get a form instead, and what they change goes back the same way.
const fields = c => { try { const v = JSON.parse(c.detail); if (v && typeof v === 'object' && !Array.isArray(v)) return v } catch {} }
const rank = ([k, v]) => /^(to|recipient|channel|item|product)/i.test(k) ? 0 : /total|price|amount/i.test(k) ? 3 : String(v).length > 60 ? 4 : /subject|title/i.test(k) ? 1 : 2 // who first, long text last
const YES = { send: 'Send', buy: 'Buy', delete: 'Delete', danger: 'Run it', self: 'Save', ask: 'Go ahead' }
const nice = k => { k = k.replace(/([a-z])([A-Z])/g, '$1 $2').replace(/[_-]+/g, ' ').toLowerCase(); return k[0]?.toUpperCase() + k.slice(1) }
const cards = { denied: 'You said no', expired: 'Skipped', answered: 'Answered' }
function cardView(m) {
  const c = m.card, open = c.state === 'open', send = (what, text) => api('card', { chat: st.cur, id: m.id, do: what, text })
  if (c.kind === 'approve') {
    if (c.state === 'allowed') return $('details', { cls: 'steps' }, $('summary', {}, 'You said yes: ' + c.title.replace(/\?$/, '')), $('div', {}, $('span', { cls: 'mono', style: 'white-space:pre-wrap' }, c.detail || c.title)))
    const vals = !c.say && fields(c), boxes = {}, [words, ...over] = (c.say || '').split('\n\n'), shows = over.join('\n\n'), [says, doing] = words.split('\n') // shows: what's on the screen it answers
    const form = vals && $('div', { cls: 'fields' }, Object.entries(vals).filter(([, v]) => v !== '' && v != null).sort((a, b) => rank(a) - rank(b)).map(([k, v]) => {
      const text = typeof v === 'string' ? v : JSON.stringify(v), long = text.length > 60 || text.includes('\n')
      const i = open && typeof v === 'string' ? boxes[k] = $(long ? 'textarea' : 'input', { value: v, spellcheck: false, 'aria-label': nice(k), ...(long ? { rows: Math.min(7, Math.ceil(text.length / 58) + text.split('\n').length) } : {}) }) : $('span', {}, text)
      return $('label', {}, $('small', {}, nice(k)), i)
    }))
    const value = () => { if (!vals) return c.edit ? box.value : ''; const out = { ...vals }; for (const k in boxes) out[k] = boxes[k].value; return Object.keys(boxes).some(k => out[k] !== vals[k]) ? JSON.stringify(out, null, 2) : c.detail }
    const box = form || (c.edit && open ? $('textarea', { value: c.detail, rows: Math.min(9, c.detail.split('\n').reduce((n, l) => n + Math.ceil((l.length || 1) / 52), 0)), 'aria-label': 'Edit before you allow it', spellcheck: false }) : c.detail && $('pre', { cls: /^(self|screen)$/.test(c.sort) ? 'plain' : '' }, c.detail))
    return $('div', { cls: 'card' + (open ? ' open' : '') }, $('h3', {}, c.title), c.say ? $('p', { cls: 'says' }, says) : box, shows && $('pre', {}, shows), open && c.warn && c.warn !== says && $('div', { cls: 'w' }, c.warn), doing && $('div', { cls: 'w' }, doing),
      open ? $('div', { cls: 'row' }, btn(YES[c.sort] || 'Allow', () => send('allow', value()), 'go'), c.rule && $('button', { cls: 'btn', title: 'Never ask again for: ' + c.rule, onclick: go(() => send('always', value())) }, 'Always allow'), btn('No', () => send('deny'), 'quiet'), c.sort !== 'buy' && c.sort !== 'ask' && btn('Ask me less', () => settings('rules'), 'quiet'))
        : $('div', { cls: 'done' }, cards[c.state]),
      c.say && $('details', { cls: 'raw' }, $('summary', {}, 'Show the command'), box))
  }
  if (c.kind === 'mac') {
    const name = st.computers.find(x => x.id === (c.rule || ''))?.name || 'that Mac'
    return $('div', { cls: 'card mac' + (open ? ' open' : '') }, $('h3', {}, c.title), open ? [$('p', { cls: 'w' }, `macOS wants you to flip these yourself. Open shows the switch on ${name}, and I carry on once both are on.`), macRows(c.rule || '', name, c.options || []), $('div', { cls: 'row' }, btn('Go on without', () => send('deny'), 'quiet'))]
      : $('div', { cls: 'done' }, c.state === 'allowed' ? 'Switched on' : 'Went on without'))
  }
  if (c.kind === 'login') { // Hench types it into that website, the bot never gets it
    if (!open) return $('div', { cls: 'card ask' }, $('h3', {}, c.title), $('div', { cls: 'done' }, { answered: 'Filled in', denied: 'Not now' }[c.state] || cards[c.state]))
    const code = c.sort === 'code', u = $('input', { cls: 'in', value: c.detail || '', placeholder: 'Email or username', 'aria-label': 'Email or username', autocomplete: 'off', spellcheck: false, autocapitalize: 'off' })
    const p = $('input', { cls: 'in', type: code ? 'text' : 'password', placeholder: code ? 'Code' : 'Password', 'aria-label': code ? 'Code' : 'Password', autocomplete: 'off', spellcheck: false, required: true, ...(code ? { inputMode: 'numeric' } : {}) })
    let keep = true
    const eye = ib('eye', 'Show what you typed', () => { p.type = p.type === 'password' ? 'text' : 'password'; eye.classList.toggle('on', p.type === 'text') }, 's'), hint = $('p', { cls: 'hint' })
    const says = () => hint.textContent = code ? 'Used once and not kept.' : keep ? `Hench types it in, the AI never sees it. Kept in the vault for this website only, locked with ${safe()}.` : 'Hench types it in, the AI never sees it. Forgotten when this job is done.'
    says()
    return $('form', { cls: 'card ask open login', onsubmit: go(e => { e.preventDefault(); return send('login', JSON.stringify({ user: u.value, pass: p.value, save: keep })) }) }, $('h3', {}, c.title), $('div', { cls: 'w' }, c.say), c.warn && $('div', { cls: 'w' }, c.warn),
      $('div', { cls: 'two' }, !code && u, code ? p : $('div', { cls: 'eyed' }, p, eye)), !code && $('label', { cls: 'keep' }, $('span', {}, 'Save it in the vault'), sw('Save it in the vault', keep, v => { keep = v; says() })),
      $('div', { cls: 'row' }, $('button', { cls: 'btn go' }, code ? 'Enter it' : 'Sign in'), btn('Not now', () => send('deny'), 'quiet')), hint)
  }
  if (c.kind === 'secret') {
    const i = $('input', { cls: 'in', type: 'password', placeholder: 'Paste it here', 'aria-label': c.title, autocomplete: 'off' })
    return $('form', { cls: 'card ask' + (open ? ' open' : ''), onsubmit: go(e => { e.preventDefault(); return send('save', i.value) }) }, $('h3', {}, c.title),
      open ? [$('div', { cls: 'row' }, i, $('button', { cls: 'btn go' }, 'Save'), btn('Skip', () => send('deny'), 'quiet')), $('p', { cls: 'hint' }, `Goes into the vault, locked with ${safe()}. The AI never sees it.`)] : $('div', { cls: 'done' }, c.state === 'answered' ? 'Saved in the vault' : 'Skipped'))
  }
  const i = $('input', { cls: 'in', placeholder: 'Something else…' })
  const q = c.title.trim(), long = q.length > 110 || /\n|\*\*|`/.test(q) // a list to agree to reads like a message, not like a headline
  return $('form', { cls: 'card ask' + (open ? ' open' : ''), onsubmit: go(e => { e.preventDefault(); return i.value.trim() && send('', i.value) }) }, long ? $('div', { cls: 'bub' }, md(q)) : $('h3', {}, q),
    open && c.options?.length > 0 && [$('div', { cls: 'row' }, c.options.map(o => btn(o, () => send('', o)))), $('div', { cls: 'row' }, i, $('button', { cls: 'btn' }, 'Send'))])
}
const src = (m, n) => `/file?chat=${st.cur}&id=${m.id || m}&n=${n}`
// What opens inside Hench. The rest, like Word and zip, opens in its own program.
const KINDS = { image: 'png jpg jpeg gif webp bmp avif svg', video: 'mp4 m4v mov webm', audio: 'mp3 wav m4a ogg flac', pdf: 'pdf', text: 'txt md csv tsv json jsonl log xml yaml yml toml ini srt vtt js ts jsx tsx css py go sh ps1 bat sql swift java c h cpp cs rb php lua luau rs' }
const kindOf = name => { const x = /\.([a-z0-9]+)$/i.exec(name)?.[1].toLowerCase(); return x && Object.keys(KINDS).find(k => KINDS[k].split(' ').includes(x)) }
const openFile = (f, id, n) => f.page ? viewer(f.page, id, n, true) : kindOf(f.name) ? viewer(f.name, id, n) : api('open', { chat: st.cur, id, n })
const READ = 512 << 10 // enough to read, and a huge log doesn't choke the window
function inside(kind, title, url, open) {
  const cant = why => box.replaceChildren($('div', { cls: 'cant' }, $('p', {}, why), btn(st.here.phone ? 'Save or share' : 'Open it in its own app', open)))
  const box = $('div', { cls: kind === 'text' ? 'read' : 'imgbox' })
  if (kind === 'video' || kind === 'audio') box.append($(kind, { src: url, controls: true, autoplay: true, onerror: () => cant("This one doesn't play in here.") }))
  else if (kind === 'pdf' && st.here.phone) cant('A PDF only shows its first page in here.') // iPhones do that in any page
  else if (kind === 'pdf') box.append($('iframe', { src: url, title }))
  else if (kind === 'text') fetch(url, { headers: { Range: `bytes=0-${READ - 1}` } }).then(async r => {
    if (!r.ok && r.status !== 416) throw 0 // 416: the file is empty
    const t = r.ok ? await r.text() : '', more = +/\/(\d+)$/.exec(r.headers.get('Content-Range') || '')?.[1] > READ
    box.replaceChildren(more ? $('p', { cls: 'hint' }, 'This is only the start, the file is long.') : '', /\.md$/i.test(title) ? $('div', { cls: 'bub' }, md(t)) : $('pre', {}, t || 'This file is empty.'))
  }).catch(() => cant("Couldn't read this one. It may be gone."))
  else box.append($('img', { src: url, alt: title, onerror: () => cant("Couldn't show this one. It may be gone.") }))
  return box
}
export function viewer(title, id, n, page) {
  const chat = st.cur, url = src(id, n)
  const here = st.here.host ? 'Save to Downloads' : 'Show in folder', frame = page && $('iframe', { src: url, title }), d = dialog('view', $('header', {}, $('span', {}, title),
    st.here.phone ? ib('share', 'Save or share', () => api('open', { chat, id, n })) : [ib('out', page ? 'Open in your browser' : 'Open in its own app', () => api('open', { chat, id, n })), ib('folder', here, () => api('open', { chat, id, n, on: true }))], ib('x', 'Close', () => d.close())),
    frame ? (frame.setAttribute('sandbox', 'allow-scripts allow-forms'), frame) : inside(kindOf(title), title, url, go(() => api('open', { chat, id, n }))))
  if (!page) return
  const hear = go(async e => { // a page may only ask for a routine by name, and the person confirms
    if (e.source !== frame.contentWindow || typeof e.data?.run !== 'string') return
    const r = st.routines.find(r => r.name.toLowerCase() === e.data.run.toLowerCase() && (r.bot === chat || bot(chat)?.members?.includes(r.bot)))
    if (!r) return note('No routine called ' + e.data.run.slice(0, 60))
    if (await confirmBox('Run ' + r.name + '?', r.do, 'Run', false)) { await api('routine', { id: r.id, do: 'test' }); note('Started') }
  })
  addEventListener('message', hear)
  d.addEventListener('close', () => removeEventListener('message', hear))
}
function fileView(m, f, n) {
  const kind = kindOf(f.name), at = { title: f.name, onclick: go(() => openFile(f, m.id, n)), oncontextmenu: e => { e.preventDefault(); menu(e.clientX, e.clientY, st.here.phone ? [['share', 'Save or share', () => api('open', { chat: st.cur, id: m.id, n })]] : [['out', f.page ? 'Open in your browser' : 'Open in its own app', () => api('open', { chat: st.cur, id: m.id, n })], ['folder', st.here.host ? 'Save to Downloads' : 'Show in folder', () => api('open', { chat: st.cur, id: m.id, n, on: true })]]) } }
  if (kind === 'image' && !/\.svg$/i.test(f.name)) return $('button', { cls: 'pic', ...at }, $('img', { src: src(m, n), alt: f.name, loading: 'lazy' }))
  if (kind === 'video') return $('button', { cls: 'pic vid', 'aria-label': 'Play ' + f.name, ...at }, $('video', { src: src(m, n) + '#t=0.1', preload: 'metadata', muted: true, tabIndex: -1 }), icon('play'))
  return $('button', { cls: 'file', ...at },
    icon(f.page ? 'page' : 'file'), $('span', {}, $('b', {}, f.page || f.name), $('small', {}, f.page ? 'Page' : size(f.size))))
}
const who = id => id === 'me' ? 'You' : bot(id)?.name || 'Deleted bot'
function msgView(m, prev) {
  const g = bot(st.cur)?.group && m.from !== 'me', first = !prev || prev.from !== m.from || m.t - prev.t > 6e5 || !!m.routine !== !!prev.routine
  const q = m.reply && st.msgs.find(x => x.id === m.reply), by = !g && m.from !== 'me' && m.from !== st.cur // another bot asks this one, so it stands where you would
  const e = $('div', { cls: 'msg' + (m.from === 'me' ? ' me' : by ? ' me by' : '') + (first ? ' first' : '') + (g ? ' ing' : ''), 'data-id': m.id },
    g && first && [face(bot(m.from)), $('div', { cls: 'who' }, who(m.from))],
    by && first && $('div', { cls: 'who' }, face(bot(m.from), 'xs'), who(m.from)),
    m.routine && first && $('div', { cls: 'who' }, 'Routine: ' + m.routine),
    m.reply && $('span', { cls: 'quote', onclick: () => q ? jump(m.reply) : show(st.cur, m.reply) }, q ? who(q.from) + ': ' + (q.text || q.files?.[0]?.name || '') : 'An older message'),
    m.steps?.filter(s => s.bot && bot(s.bot)).map(s => $('div', {}, $('button', { cls: 'sent', title: s.what, onclick: () => show(s.bot) }, face(bot(s.bot), 'xs'), (s.ok ? 'Asked ' : 'No answer from ') + bot(s.bot).name, icon('right')))),
    own(m.steps).length > 0 && !m.text && !m.files && !m.card && $('details', { cls: 'steps', open: st.open[m.id], ontoggle: e => { st.open[m.id] = e.target.open } }, $('summary', {}, stepsLine(own(m.steps))), stepRows(m)),
    m.files?.length > 0 && $('div', { cls: 'files' }, m.files.map((f, n) => fileView(m, f, n))),
    m.card && cardView(m),
    m.text && $('div', { cls: 'bub' + (m.err ? ' err' : '') + (/^Stopped\.( Esc was pressed twice on |$)/.test(m.text) ? ' quietly' : '') }, md(m.text)),
    m.err && st.config.providers.length === 0 && btn('Connect an AI', () => settings('models'), 'go'),
    m.react && $('span', { cls: 'react' }, m.react),
    (m.text || m.files) && $('div', { cls: 'side' }, $('div', { cls: 'tools' }, m.from === 'me' && m.text && ib('copy', 'Copy', () => copy(m.text), 's'), m.from !== 'me' && ib('smile', 'React', e => { const r = e.currentTarget.getBoundingClientRect(); const mm = menu(r.left, r.bottom + 4, [$('div', { cls: 'em' }, ['👍', '👎', '❤️', '😂', '🔥', '👀'].map(x => $('button', { onclick: go(() => { mm.hidePopover(); return api('react', { chat: st.cur, id: m.id, text: x }) }) }, x)))]) }, 's'),
      ib('reply', 'Reply', () => { st.quote = m; drawComp() }, 's'),
      ib('more', 'More', e => { const r = e.currentTarget.getBoundingClientRect(); menu(r.left, r.bottom + 4, [m.text && m.from !== 'me' && ['copy', 'Copy', () => copy(m.text)], own(m.steps).length > 0 && ['list', 'What it did', () => dialog('', $('div', { cls: 'pad did' }, $('h2', {}, 'What it did'), $('div', { cls: 'steps' }, stepRows(m))))], $('p', { cls: 'hint', style: 'margin:4px 11px 6px' }, new Date(m.t).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' }))]) }, 's'))))
  e.querySelectorAll('.bub a[data-file]').forEach(a => { a.onclick = go(x => { x.preventDefault(); return openFile(m.files[a.dataset.file], m.id, +a.dataset.file) }) })
  return e
}
const stepRows = m => own(m.steps).map(s => $('div', { cls: s.ok ? '' : 'no' }, $('span', {}, s.what + (s.ok ? '' : ' (not done)'))))
const own = s => (s || []).filter(x => !(x.bot && bot(x.bot))) // handoffs get a button of their own
const stepsLine = s => { const bad = s.filter(x => !x.ok).length; return (s.length === 1 ? s[0].what.split('\n')[0].slice(0, 90) : s.length + ' steps') + (bad ? s.length > 1 ? `, ${bad} failed` : ' (not done)' : '') }
function drawLog() {
  const b = bot(st.cur), out = []
  let prev
  if (!st.msgs.length) out.push(intro(b))
  for (const m of st.msgs) {
    if (m.err && prev?.text === m.text) continue // before 2.5 a limit was said twice
    if (gap(prev, m)) prev = null
    out.push(msgView(m, prev))
    prev = m
  }
  log.replaceChildren(...out)
  for (const id in st.live) drawLive(id)
  drawBusy(); stand()
}
// One small copy of the bot walks down the margin and stops at its newest reply.
let guy = null
function stand() {
  const b = bot(st.cur), at = b && !b.group && !busy.isConnected && [...log.querySelectorAll('.msg:not(.me, .intro)')].at(-1)
  if (!at) return guy?.remove()
  if (guy?.dataset.of !== b.id + JSON.stringify(b.avatar)) { guy?.remove(); guy = face(b); guy.dataset.of = b.id + JSON.stringify(b.avatar) }
  guy.className = 'av guy ' + mood(b)
  if (guy.parentNode !== at) at.prepend(guy)
}
const gap = (a, b) => !a || b.t - a.t > 36e5 || day(a.t) !== day(b.t)
// Drawn here, never sent to the AI, so saying hello costs nothing.
function hello(b) {
  const h = new Date().getHours(), name = st.config.user, hi = (h < 5 ? "You're up late" : h < 12 ? 'Morning' : h < 18 ? 'Afternoon' : 'Evening') + (name ? ', ' + name : ''), c = CREW.find(c => c.role === b.role)
  const list = a => a.length > 1 ? a.slice(0, -1).join(', ') + ' and ' + a.at(-1) : a[0] || ''
  if (b.group) return { say: [`${hi}. All here: ${list(b.members.map(m => bot(m)?.name).filter(Boolean))}.`, 'Write @ and a name to pick who answers, or @everyone if you want all of us talking at once.'], ask: [] }
  const mates = list(st.bots.filter(o => o.id !== b.id && !o.group && !o.hidden).slice(0, 3).map(o => o.name)), pcs = list(st.computers.map(c => c.name)), knows = st.facts.filter(f => f.bot === b.id && !f.shared).length
  if (knows) return { say: [`${hi}. Fresh chat, same **${b.name}**.`, `I still know ${knows === 1 ? 'the one thing' : `the ${knows} things`} you taught me. What are we doing?`], ask: (c?.ask || []).slice(0, 2) }
  if (c === CREW[0] && localStorage.eats) { // straight after the first run, he heard what you said
    const eats = localStorage.eats.toLowerCase().split('|').map(e => e.replace(/^a /, 'your ')), them = st.bots.filter(o => o.id !== b.id && !o.group)
    return { say: [`Right${name ? ', ' + name : ''}, everyone's in.${them.length ? ` That's ${them.length === 1 ? them[0].name : 'them'} next to me up there. Click a face to talk to ${them.length === 1 ? 'them' : 'one'}, or just tell me and I'll pass it on.` : ''}`,
      eats.length > 1 ? `You said ${list(eats)} eat your time. Which one is the worst this week?` : `You said ${eats[0]} ${/s$/.test(eats[0]) ? 'eat' : 'eats'} your time. What's the worst part of it right now?`], ask: eats.slice(0, 3).map(e => (e[0].toUpperCase() + e.slice(1)).replace(/^Your/, 'My') + ', because ') }
  }
  if (c) return { say: c.hello({ hi, me: b.name, name, mates, pcs }), ask: c.ask }
  return b.about || b.role ? { say: [`${hi}. I'm **${b.name}**${b.role ? ', your new ' + b.role.toLowerCase() : ''}, and it's my first day.`, "Tell me how you like things done. I'll get it wrong once, you correct me, and it sticks."], ask: ["Here's how I like things done: ", 'What can you do for me?'] }
    : { say: [`${hi}. I'm **${b.name}**. New here, no job yet.`, "What should I be good at? Tell me like you'd tell a new person on their first day, and I'll write it down."], ask: ['Your job is to '] }
}
function intro(b) {
  const { say, ask } = hello(b), key = 'met:' + b.id, met = localStorage[key] || matchMedia('(prefers-reduced-motion: reduce)').matches, big = !b.group && face(b, 'big')
  const e = $('div', { cls: 'msg first intro' + (met ? '' : ' fresh') }, big, say.map(t => $('div', { cls: 'bub' }, md(t))),
    $('div', { cls: 'ask' }, ask.map(t => $('button', { onclick: () => { const x = comp.querySelector('textarea'); x.value = t; x.dispatchEvent(new Event('input', { bubbles: true })); x.focus() } }, t.trim().replace(/:$/, '') + (/\?\s*$/.test(t) ? '' : '…')))))
  if (big) setTimeout(() => move(big, 'wave'), 350)
  localStorage[key] = '1'
  return e
}
const jump = id => { stick = false; const e = log.querySelector(`[data-id="${id}"]`); e?.scrollIntoView({ block: 'center', behavior: 'smooth' }); e?.classList.remove('found'); void e?.offsetWidth; e?.classList.add('found') }

// the reply being typed; redrawn at most once a frame
const queued = new Set()
function drawLive(id) {
  const l = st.live[id]
  if (!l) return
  if (!l.el?.isConnected) {
    log.querySelector('.intro')?.remove()
    l.el = msgView({ id, from: l.bot, text: '', t: Date.now() }, st.msgs.at(-1))
    l.bub = $('div', { cls: 'bub live' })
    l.el.append(l.bub)
    log.insertBefore(l.el, tail())
    drawBusy(); drawPill(); drawPage()
  }
  l.bub.replaceChildren(...md(l.text))
  stand()
}
const busy = $('div', { cls: 'busy', role: 'status' })
const tail = () => eye.isConnected ? eye : busy.isConnected ? busy : null // new messages go above these
function drawBusy() { busyLine(); drawEye(); stand() }

// Watching a bot use a screen. The window asks for each picture, so none is taken when this isn't open and in sight.
const eye = $('div', { cls: 'eye' })
let looking = false
// A click on the picture makes the same card big, over the chat. Another one, Esc or a click next to it makes it small again.
const wide = $('div', { cls: 'wide', onclick: e => { if (e.target === wide || e.target.closest('.glass')) wide.remove() } })
function widen(b, r) {
  const out = btn('Close', () => wide.remove(), 'quiet'), was = eye.querySelector('.glass').cloneNode(false), img = eye.querySelector('.glass img')
  was.title = 'Click to make it small again'
  was.style.setProperty('--wide', img.naturalWidth / img.naturalHeight || 1.6)
  was.append($('img', { src: img.src, alt: img.alt }), face(b), pointer()) // the small one until the sharp one is there
  was.children[1].hidden = was.children[2].hidden = true
  wide.replaceChildren($('div', { cls: 'eye' }, $('header', {}, $('span', {}, `${b.name} on ${r.screen}`), out, btn('Stop', () => api('stop', { chat: r.chat }), 'bad')), was))
  body.append(wide)
  out.focus()
}
const pointer = () => { const s = $('span', { cls: 'ptr' }); s.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 2.5v17l4.3-4 2.8 6.3 3-1.3-2.8-6.2h6z"/></svg>'; return s }
addEventListener('keydown', e => { if (e.key === 'Escape' && wide.isConnected) { e.stopPropagation(); wide.remove() } }, true) // not on to the message box, where Esc stops the bot
function drawEye() {
  const r = runsIn(st.cur).find(r => r.screen), b = r && bot(r.bot)
  if (!b) { wide.remove(); return eye.remove() }
  const shut = !!localStorage.noWatch, key = [r.chat, r.bot, r.screen, shut].join('|')
  if (eye.dataset.key !== key) {
    eye.dataset.key = key
    wide.remove() // it was another bot or computer
    const box = $('div', { cls: 'glass', title: 'Click to make it bigger', onclick: () => box.querySelector('img') && widen(b, r) }, $('p', {}, 'Looking…'))
    eye.replaceChildren($('header', {}, $('span', {}, `${b.name} on ${r.screen}`),
      btn(shut ? 'Watch' : 'Hide', () => { shut ? delete localStorage.noWatch : localStorage.noWatch = '1'; drawEye() }, 'quiet'), btn('Stop', () => api('stop', { chat: r.chat }), 'bad')), ...shut ? [] : [box])
  }
  if (!eye.isConnected) log.insertBefore(eye, busy.isConnected ? busy : null)
  look()
}
async function look() {
  if (looking) return
  looking = true
  while (eye.isConnected && !document.hidden && !localStorage.noWatch) {
    const t = Date.now(), key = eye.dataset.key, [chat, id] = key.split('|'), s = await api('watch', { chat, id, n: wide.isConnected ? Math.round(innerWidth * devicePixelRatio) : 0 }).catch(() => null)
    if (key === eye.dataset.key && eye.isConnected) glimpse(bot(id), s)
    await new Promise(ok => setTimeout(ok, s ? Math.max(50, 500 - (Date.now() - t)) : 1500))
  }
  looking = false
}
function glimpse(b, s) {
  const big = wide.isConnected, box = (big ? wide : eye).querySelector('.glass')
  if (!box || !b) return
  if (!s) return box.querySelector('img') || box.replaceChildren($('p', {}, "There's no window to show right now"))
  if (!box.querySelector('img')) box.replaceChildren($('img', { alt: `The app ${b.name} is using`, onload: e => box.style.setProperty('--wide', e.target.naturalWidth / e.target.naturalHeight) }), face(b), pointer())
  const [img, me, tip] = box.children, inside = s.x >= 0 && s.x <= 1 && s.y >= 0 && s.y <= 1
  img.src = 'data:image/jpeg;base64,' + s.pic
  me.className = 'av ' + mood(b)
  me.hidden = tip.hidden = !inside
  if (!inside) return
  tip.style.cssText = `left:${s.x * 100}%;top:${s.y * 100}%`
  const w = big ? 78 : 50, right = s.x * box.clientWidth + 16 + w > box.clientWidth // it stands next to the pointer, on the side where there's room, and stays whole
  me.style.cssText = `left:${right ? `calc(${s.x * 100}% - ${w + 4}px)` : `calc(${s.x * 100}% + 14px)`};top:clamp(${big ? 14 : 8}px, calc(${s.y * 100}% + 10px), 100% - ${big ? 80 : 48}px)`
}
document.addEventListener('visibilitychange', () => { if (eye.isConnected) look() })
function busyLine() {
  const rs = runsIn(st.cur)
  if (!rs.length) return busy.remove()
  const r = rs[0], b = bot(r.bot), cls = mood(b), text = r.state === 'thinking' ? '' : r.state
  if (r.state === 'waiting for you' || !text && cls === 'talking') return busy.remove() // the card already asks
  const key = r.bot + '|' + text
  if (busy.dataset.key !== key || !busy.firstChild) { // three dots until it says what it's doing
    busy.dataset.key = key
    busy.replaceChildren(...[face(b), text ? $('span', { cls: 'sweep' }, text) : $('span', { cls: 'dots', 'aria-label': 'Thinking' }, $('i'), $('i'), $('i'))].filter(Boolean))
  }
  const av = busy.querySelector('.av')
  if (av) av.className = 'av ' + cls
  if (log.lastChild !== busy) log.append(busy)
}

// ---- composer ----
// What's typed and attached but not sent yet, for every bot. It's saved with the bot, so it's still there after a restart and on the other computer.
const drafts = {}
function draft(b) {
  const d = drafts[b.id], had = b.attached || []
  if (d && (d.wait || d.files.some(f => !f.path) || d.text === (b.draft || '') && d.files.length === had.length)) return d // otherwise it changed elsewhere
  return drafts[b.id] = { text: b.draft || '', files: had.map((f, n) => ({ ...f, url: /^image\//.test(f.mime) ? thumb(b.id, f, n) : '' })) }
}
const thumb = (id, f, n) => `/file?chat=${id}&id=draft&n=${n}&f=${encodeURIComponent(f.path)}`
const plain = files => files.filter(f => f.path).map(({ name, path, size, mime }) => ({ name, path, size, mime }))
function keepDraft(id) {
  const d = drafts[id]
  clearTimeout(d.wait)
  const w = d.wait = setTimeout(async () => {
    const text = d.text, files = plain(d.files)
    try { await api('draft', { chat: id, text, files }) } catch { return } // still only here, so this one counts
    if (d.wait !== w) return
    d.wait = 0
    d.files.filter(f => f.path).forEach((f, n) => { if (f.url.startsWith('/file')) f.url = thumb(id, f, n) }) // one before it may be gone
    if (bot(id)) Object.assign(bot(id), { draft: text, attached: files })
  }, 700)
}
function drawComp() {
  const b = bot(st.cur)
  const was = comp.querySelector('textarea'), keep = was?.dataset.chat === b.id, typing = keep && was === document.activeElement, d = draft(b)
  const t = $('textarea', { placeholder: 'Tell ' + b.name + ' what to do', spellcheck: !localStorage.nospell, value: d.text, rows: 1, 'aria-label': 'Message ' + b.name })
  t.dataset.chat = b.id
  const grow = () => {
    const box = t.closest('.box'), top = scroll.scrollTop
    box.classList.remove('tall'); t.style.height = '32px'
    box.classList.toggle('tall', t.scrollHeight > 34 || d.files.length > 0) // text on top and buttons below once it needs the room
    t.style.height = Math.min(264, t.scrollHeight) + 'px'
    scroll.scrollTop = top // the chat slid down while the box was small for a moment
    act()
  }
  const act = () => {
    const idle = !t.value.trim() && !d.files.length, run = runsIn(b.id).length > 0
    end.replaceChildren(run && idle ? $('button', { cls: 'send', title: 'Stop (Esc)', 'aria-label': 'Stop', onclick: go(() => api('stop', { chat: b.id })) }, icon('stop')) : $('button', { cls: 'send', title: run ? 'Send now, it reads this while working' : 'Send', 'aria-label': 'Send', disabled: idle, onclick: send }, icon('up')))
  }
  const end = $('span', { cls: 'end' })
  if (talking?.chat === b.id) return comp.replaceChildren($('div', { cls: 'box' }, talking.row)) // the message is still there, it's drawn again after
  const send = go(async () => {
    const text = t.value.trim(), up = d.files, reply = st.quote?.id
    if (!text && !up.length) return
    if (!up.every(f => f.path)) return note('Still copying a file, one second')
    if (st.here.phone) t.blur() // the keyboard goes, so you see the answer
    const open = st.msgs.filter(m => m.card?.kind === 'approve' && m.card.state === 'open'), say = !up.length && /^(yes|yep|yeah|ok|okay|sure|do it|go ahead|allow|no|nope|don'?t)[.!]*$/i.exec(text)
    const no = /^(n|d)(?!o it)/i.test(text)
    if (say && !no && open.length === 1 && (open[0].card.warn || !/^(send|ask)$/.test(open[0].card.sort))) return note('This one needs the ' + (YES[open[0].card.sort] || 'Allow') + ' button') // a stray ok must never buy or delete
    if (say && open.length === 1) { // a plain yes or no answers the one open card
      t.value = d.text = ''; grow(); keepDraft(b.id)
      return api('card', { chat: b.id, id: open[0].id, do: no ? 'deny' : 'allow', text: open[0].card.edit ? open[0].card.detail : '' })
    }
    clearTimeout(d.wait)
    const next = drafts[b.id] = { text: '', files: [], wait: -1 }
    st.quote = null; stick = true
    drawComp()
    try { await api('send', { chat: b.id, text, reply, files: plain(up) }) } catch (x) {
      next.text = text + (next.text && '\n' + next.text); next.files = [...up, ...next.files]; keepDraft(b.id) // back where it was, whatever chat is open by now
      if (st.cur === b.id) drawComp()
      throw x
    }
    if (bot(b.id)) Object.assign(bot(b.id), { draft: '', attached: [] })
    if (next.wait === -1) next.wait = 0
  })
  t.addEventListener('input', () => {
    d.text = t.value; keepDraft(b.id)
    grow()
    suggest(t, b)
  })
  t.addEventListener('keydown', e => {
    if (sug.isConnected && pickKey(e)) return
    if (e.key === 'Enter' && !e.shiftKey && !st.here.phone && !e.isComposing && (e.ctrlKey || !localStorage.ctrlSend)) { e.preventDefault(); send() }
    if (e.key === 'Escape') { if (st.quote) { st.quote = null; drawComp() } else if (runsIn(b.id).length) api('stop', { chat: b.id }) }
    if (e.key === 'ArrowUp' && !t.value && st.msgs.length) { const m = st.msgs.findLast(m => m.from === 'me'); if (m) { e.preventDefault(); t.value = d.text = m.text; grow(); keepDraft(b.id) } }
  })
  t.addEventListener('paste', e => { if (e.clipboardData.files.length) { e.preventDefault(); attach([...e.clipboardData.files]) } })
  comp.replaceChildren($('div', { cls: 'box' },
    st.quote && $('div', { cls: 'top' }, icon('reply'), $('span', {}, who(st.quote.from) + ': ' + (st.quote.text || st.quote.files?.[0]?.name || '')), ib('x', 'Cancel reply', () => { st.quote = null; drawComp() }, 's')),
    d.files.length > 0 && $('div', { cls: 'up' }, d.files.map(f => $('div', { cls: 'chip' + (f.url ? ' img' : ''), title: f.name }, f.url && $('img', { src: f.url, alt: '' }), $('span', {}, f.name), ib('x', 'Remove', () => { d.files = d.files.filter(x => x !== f); keepDraft(b.id); drawComp() }, 's')))),
    $('div', { cls: 'line' }, ib('plus', 'Add files', async () => attach(await pickFile('', true)), 'add'), t, st.here.phone && ib('mic', 'Talk', () => talk(b.id), 'add'), end)))
  drawLimit()
  if (!stick) comp.append(down)
  requestAnimationFrame(grow)
  if (st.here.phone ? typing : keep || document.activeElement === body) t.focus()
  comp.act = act
  act()
}
// Talking instead of typing, on a phone. What was said goes behind what's typed already, to read before it's sent.
let talking = null // the chat it's for and what stands in place of the message box
async function talk(chat) {
  if (talking) return
  const me = talking = { chat, row: null }, over = () => { if (talking === me) talking = null; cancelAnimationFrame(me.frame); if (st.cur === chat) drawComp() }
  const bars = $('span', { cls: 'bars', 'aria-hidden': 'true' }, Array.from({ length: 28 }, () => $('i'))), time = $('span', { cls: 'pct' }, '0:00')
  me.row = $('div', { cls: 'line' }, ib('x', 'Cancel', () => { over(); me.rec?.drop() }, 'add'), bars, time, $('span', { cls: 'end' }, $('button', { cls: 'send', 'aria-label': 'Done talking', title: 'Done talking', onclick: () => done() }, icon('check'))))
  drawComp()
  const wrong = x => { over(); note(x.message); if (/Settings, Dictation/.test(x.message)) settings('dictation') }
  me.stop = () => done() // a phone stops listening once Hench is out of sight, so that's the end of it
  const ready = api('voice', { do: 'warm' }) // so the model loads while you talk
  ready.catch(() => {})
  const done = async () => {
    if (!me.rec || me.done) return
    me.done = true
    cancelAnimationFrame(me.frame)
    bars.replaceWith($('span', { cls: 'sweep', role: 'status' }, 'Writing it down')); time.remove(); me.row.querySelector('.end').remove()
    try {
      const text = await me.rec.text(), d = drafts[chat]
      if (talking !== me) return // cancelled meanwhile
      if (!text) note("Didn't catch anything. Try again a bit closer")
      else { d.text = (d.text.trimEnd() + ' ' + text).trimStart(); keepDraft(chat) }
      over()
    } catch (x) { if (talking === me) wrong(x) }
  }
  try {
    const rec = await record(done)
    if (talking !== me) return rec.drop()
    me.rec = rec
    ready.catch(x => { if (talking === me && !me.done) { rec.drop(); wrong(x) } })
  } catch (x) { return talking === me && wrong(x) }
  let last = 0
  const tick = t => {
    me.frame = requestAnimationFrame(tick)
    if (t - last < 70) return
    last = t
    const s = Math.floor((Date.now() - me.rec.since) / 1000), first = bars.firstChild
    first.style.height = 3 + me.rec.level() * 23 + 'px'
    bars.append(first)
    time.textContent = Math.floor(s / 60) + ':' + String(s % 60).padStart(2, '0')
  }
  me.frame = requestAnimationFrame(tick)
}
document.addEventListener('visibilitychange', () => { if (document.hidden && talking?.rec) talking.stop?.() })
// A warning right above the message box once a limit of the Claude plan is nearly used up. Closed, it only comes back when it gets worse.
const limit = $('div', { cls: 'limit', role: 'status' })
let limitT
function drawLimit() {
  clearTimeout(limitT)
  const b = bot(st.cur), claude = b && (b.group ? b.members.map(bot) : [b]).some(x => x && st.config.providers.find(p => p.id === (x.provider || st.config.default))?.kind === 'claude-cli')
  const [name, w] = claude && nearLimit() || [], key = w && [name, Math.round(w.resets / 36e5), w.used >= 1 ? 3 : w.used >= .95 ? 2 : 1].join()
  if (!w || localStorage.limitSeen === key) return limit.remove()
  limitT = setTimeout(drawLimit, Math.min(w.resets - Date.now() + 1000, 2e9))
  limit.replaceChildren(icon('gauge'), $('span', {}, $('b', {}, w.used >= 1 ? `Your ${name} is used up.` : `${Math.round(w.used * 100)}% of your ${name} is used.`), ' Starts over ' + when(w.resets) + '.'), act('See limits', () => openPage('usage')), ib('x', 'Hide this', () => { localStorage.limitSeen = key; drawLimit() }, 's'))
  comp.prepend(limit)
}
async function attach(list) {
  const chat = st.cur
  if (!chat) return
  const d = draft(bot(chat)), draw = () => st.cur === chat && drawComp() // you may be with another bot before it's copied
  for (const f of list) {
    const x = { name: f.name || 'pasted.png', url: f.type.startsWith('image/') ? URL.createObjectURL(f) : '' }
    if (x.name === 'image.png') x.name = 'screenshot-' + new Date().toISOString().slice(0, 19).replace(/\D/g, '') + '.png'
    d.files.push(x)
    draw()
    try { Object.assign(x, await api(`upload?chat=${chat}&name=${encodeURIComponent(x.name)}`, f)) } catch (e) { d.files = d.files.filter(y => y !== x); note(e.message); draw() }
    keepDraft(chat)
  }
}
let over
addEventListener('dragover', e => { if (!st.cur || !e.dataTransfer.types.includes('Files')) return; e.preventDefault(); if (!over) main.append(over = $('div', { cls: 'drop' }, 'Drop to give it to ' + bot(st.cur).name)) })
addEventListener('dragleave', e => { if (!e.relatedTarget) { over?.remove(); over = null } })
addEventListener('drop', e => { if (!e.dataTransfer.files.length) return; e.preventDefault(); over?.remove(); over = null; attach([...e.dataTransfer.files]) })

// @names and /skills
const sug = $('div', { cls: 'sug' })
let sugs = [], sugAt = 0
function suggest(t, b) {
  const m = /(^|\s)([@/])([^\s@/]*)$/.exec(t.value.slice(0, t.selectionStart)), q = m?.[3].toLowerCase()
  sugs = !m ? [] : m[2] === '@' ? [...(b.group ? [...b.members.map(bot), { name: 'everyone', role: 'All of them' }] : people().filter(x => x.id !== b.id))].filter(x => x?.name.toLowerCase().startsWith(q)).map(x => ({ b: x, name: x.name, sub: x.role, put: '@' + x.name + ' ' }))
    : m[1] || m.index ? [] : st.skills.filter(k => (!k.bot || k.bot === st.cur) && k.name.toLowerCase().includes(q)).map(k => ({ name: k.name, sub: k.desc, put: `Use the skill "${k.name}": ` }))
  sugs = sugs.slice(0, 8).map(x => ({ ...x, pick: () => { const at = t.selectionStart - q.length - 1; t.setRangeText(x.put, at, t.selectionStart, 'end'); sug.remove(); t.focus(); t.dispatchEvent(new Event('input')) } }))
  sugAt = 0
  sugs.length ? (drawSug(), comp.append(sug)) : sug.remove()
}
const drawSug = () => sug.replaceChildren(...sugs.map((x, i) => $('button', { cls: 'pick' + (i === sugAt ? ' on' : ''), onmousedown: e => { e.preventDefault(); x.pick() } }, x.b ? x.b.avatar ? face(x.b) : icon('people') : icon('book'), $('span', { cls: 'x' }, $('b', {}, x.name), $('small', {}, x.sub)))))
function pickKey(e) {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') sugAt = (sugAt + (e.key === 'ArrowDown' ? 1 : sugs.length - 1)) % sugs.length
  else if (e.key === 'Enter' || e.key === 'Tab') sugs[sugAt].pick()
  else if (e.key === 'Escape') sug.remove()
  else return false
  e.preventDefault()
  if (sug.isConnected) drawSug()
  return true
}

// ---- the bot's own pages ----
export function drawPage() {
  const b = bot(st.cur)
  if (!st.page || !b) return page.remove()
  const at = page.scrollTop
  page.replaceChildren(!b.group && PAGES.some(([k]) => k === st.page) ? tabs(PAGES, st.page, 'subs') : '', st.page === 'files' ? $('div', { cls: 'in-page' }, libraryBox(b)) : botPage(b))
  if (!page.isConnected) main.append(page)
  page.scrollTop = at
}
function libraryBox(b) {
  const list = $('div'), kinds = [['', 'All'], ['page', 'Pages'], ['image', 'Media'], ['file', 'Files'], ['link', 'Links']]
  let all = [], kind = '', q = ''
  const name = x => x.kind === 'link' ? x.name.replace(/^https?:\/\/(www\.)?/, '') : x.page || x.name
  const draw = () => {
    const now = new Date().setHours(0, 0, 0, 0), groups = { Today: [], 'This week': [], Older: [] }
    for (const x of all) if ((!kind || x.kind === kind || kind === 'image' && x.kind === 'video') && name(x).toLowerCase().includes(q)) groups[x.t >= now ? 'Today' : x.t >= now - 6 * 864e5 ? 'This week' : 'Older'].push(x)
    const some = Object.entries(groups).filter(([, l]) => l.length)
    list.replaceChildren(...some.length ? some.map(([g, l]) => gr(g, null, bx(l.map(x => $('button', { cls: 'ln', title: x.name + ', ' + when(x.t), onclick: go(() => x.kind === 'link' ? api('open', { text: x.name }) : openFile(x, x.id, x.n)) },
      x.kind === 'image' ? $('img', { cls: 'th', src: src(x.id, x.n), alt: '', loading: 'lazy' }) : $('span', { cls: 'th' }, icon(x.kind === 'video' ? 'play' : x.kind)), $('span', { cls: 'x' }, $('b', {}, name(x)))))))) : [$('p', { cls: 'hint none' }, all.length ? 'Nothing here matches.' : 'Pages, pictures, files and links from this chat show up here.')])
  }
  api('library/' + b.id).then(l => { all = l || []; draw() }, x => note(x.message))
  return $('div', { cls: 'lib' }, find('Search ' + b.name + "'s files", v => { q = v; draw() }), chips(kinds, '', k => { kind = k; draw() }), list)
}

export const factRow = f => ln(f.text, (f.mine ? 'You added this, ' : 'Learned ') + new Date(f.t).toLocaleDateString([], { day: 'numeric', month: 'short' }), ib('edit', 'Edit', () => addFact(bot(f.bot), f), 's'), ib('trash', 'Forget', async () => { await api('fact', { id: f.id, do: 'delete' }); await load(); redraw(); document.dispatchEvent(new Event('fresh')) }, 's'))
export async function addFact(b, f) {
  const text = await askText(f ? 'Edit fact' : b ? 'Remember this' : 'Every bot should know', f?.text || '', f ? '' : 'One plain sentence works best.')
  if (text) { await api('fact', { id: f?.id, do: 'save', text, chat: b?.id || '', on: f ? f.shared : !b }); await load(); redraw(); document.dispatchEvent(new Event('fresh')) }
}

// ---- search ----
export function palette(only) {
  if (document.querySelector('.pal')) return
  const input = $('input', { placeholder: only ? 'Find in this chat' : 'Find a bot, a message or an action', 'aria-label': 'Search' }), list = $('div', { cls: 'list' })
  let items = [], at = 0, t, seq = 0
  const acts = [['New bot', 'plus', () => newBot(), 'Ctrl+N'], ['New group chat', 'people', newGroup, 'Ctrl+Shift+N'], ['Check for updates', 'down', () => settings('updates')], ['Settings', 'gear', () => settings(), 'Ctrl+,'], ['Connect an AI', 'cpu', () => settings('models')], ['Usage', 'gauge', () => openPage('usage')], ['Report a bug', 'edit', () => settings('bug')], ['Connect apps', 'grid', () => apps(), 'Ctrl+Shift+M'], ['Bot templates', 'people', () => apps('templates')], ['Skills', 'book', () => apps('mine')], ['Memory', 'brain', () => settings('bot')], ['Shortcuts', 'keys', () => settings('keys'), 'Ctrl+/']]
  const draw = () => {
    list.replaceChildren(...items.length ? items.map((x, i) => $('button', { cls: 'pick' + (i === at ? ' on' : ''), onclick: () => run(x), onmousemove: () => { if (at !== i) { at = i; mark() } } }, x.icon, $('span', { cls: 'x' }, $('b', {}, x.name), x.sub && $('small', {}, x.sub)), x.key && $('kbd', {}, x.key))) : [$('div', { cls: 'none' }, input.value ? 'Nothing found.' : 'Type to search.')])
  }
  const mark = () => [...list.children].forEach((e, i) => e.classList.toggle('on', i === at))
  const run = x => { d.close(); go(x.run)() }
  const find = async () => {
    const q = input.value.trim().toLowerCase(), n = ++seq
    items = only ? [] : [...order(), ...st.bots.filter(b => b.hidden)].filter(b => (b.name + ' ' + b.role).toLowerCase().includes(q)).slice(0, q ? 6 : 9).map(b => ({ icon: face(b), name: b.name, sub: sub(b) + (b.hidden ? ' · hidden' : ''), run: () => show(b.id) }))
    if (!only) items.push(...acts.filter(a => a[0].toLowerCase().includes(q)).slice(0, q ? 9 : 3).map(a => ({ icon: icon(a[1]), name: a[0], run: a[2], key: a[3] })))
    at = 0
    draw()
    if (q.length < 2) return
    const r = await api('search?q=' + encodeURIComponent(q) + (only ? '&chat=' + only : ''))
    if (n !== seq) return
    items.push(...r.slice(0, 40).map(m => ({ icon: face(bot(m.chat)), name: m.text, sub: `${who(m.from)}${only ? '' : ' in ' + (bot(m.chat)?.name || '')} · ${when(m.t)}`, run: () => show(m.chat, m.id) })))
    draw()
  }
  input.addEventListener('input', () => { clearTimeout(t); t = setTimeout(go(find), 90) })
  input.addEventListener('keydown', e => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); at = (at + (e.key === 'ArrowDown' ? 1 : items.length - 1)) % (items.length || 1); mark(); list.children[at]?.scrollIntoView({ block: 'nearest' }) }
    if (e.key === 'Enter' && items[at]) { e.preventDefault(); run(items[at]) }
  })
  const d = dialog('pal', input, list)
  go(find)()
}

// ---- live updates ----
const looks = () => !document.hidden && (st.here?.phone || document.hasFocus())
let toldAt = 0
const tellView = () => {
  if (!st.cur) return
  toldAt = Date.now()
  if (st.here.phone && document.hidden) return navigator.sendBeacon('/api/view', JSON.stringify({ chat: st.cur, on: false })) // the phone is about to freeze this page
  return api('view', { chat: st.cur, on: looks() }).catch(() => {})
}
for (const e of ['focus', 'blur']) addEventListener(e, tellView)
// So it knows whether somebody's really here. If not, notifications go to the phone, also when a window was left open somewhere.
for (const e of ['pointerdown', 'pointermove', 'keydown']) addEventListener(e, () => { if (looks() && Date.now() - toldAt > 2e4) tellView() }, { passive: true })
setInterval(() => st.here?.phone && !document.hidden && tellView(), 15e3)
document.addEventListener('visibilitychange', tellView)
let later
const refresh = () => { clearTimeout(later); later = setTimeout(async () => { try { await load(); redraw(); document.dispatchEvent(new Event('fresh')) } catch {} }, 60) }

const on = {
  msg({ chat, msg }) {
    if (msg.text || msg.card || msg.files) { st.last[chat] = { text: (msg.text || msg.card?.title || msg.files?.[0]?.name || '').slice(0, 160), t: msg.t, from: msg.from }
      const b = bot(chat); if (b && msg.from !== 'me' && !st.seen?.[msg.id] && (chat !== st.cur || !looks())) { b.unread++ } }
    ;(st.seen ||= {})[msg.id] = 1
    if (msg.err) (st.failed ||= {})[msg.from] = 1
    drawRail()
    if (chat !== st.cur) {
      const ms = kept[chat], at = ms?.findIndex(m => m.id === msg.id)
      if (msg.gone) at >= 0 && ms.splice(at, 1)
      else if (at >= 0) ms[at] = msg
      else if (ms?.push(msg) > 60) ms.shift()
      return
    }
    came?.push(msg)
    const live = st.live[msg.id]
    delete st.live[msg.id]
    live?.el?.remove()
    const i = st.msgs.findIndex(m => m.id === msg.id)
    if (msg.gone) { if (i >= 0) st.msgs.splice(i, 1); return drawLog() }
    if (i >= 0) {
      st.msgs[i] = msg
      log.querySelector(`[data-id="${msg.id}"]`)?.replaceWith(msgView(msg, st.msgs[i - 1]))
      stand()
    } else {
      const prev = st.msgs.at(-1)
      st.msgs.push(msg)
      if (gap(prev, msg)) return drawLog()
      log.insertBefore(msgView(msg, prev), tail())
      stand(); drawPage()
    }
  },
  delta({ chat, bot: b, id, text }) {
    if (chat !== st.cur) return
    ;(st.live[id] ||= { bot: b, text: '' }).text += text
    if (!queued.has(id)) { queued.add(id); requestAnimationFrame(() => { queued.delete(id); drawLive(id) }) }
  },
  drop({ id }) { st.live[id]?.el?.remove(); delete st.live[id] },
  run({ chat, bot: b, state, tool, screen }) {
    const k = chat + '|' + b, was = !!st.runs[k]
    if (state) {
      st.runs[k] = { chat, bot: b, state, tool, screen }
    } else {
      delete st.runs[k]
      if (was) moment(b, st.failed?.[b] ? 'sad' : 'cheer')
      if (st.failed) delete st.failed[b]
    }
    drawRail()
    if (bot(st.cur)) { drawPill(); if (b === st.cur || bot(st.cur).members?.includes(b)) drawPage() }
    if (chat === st.cur) { drawBusy(); if (was !== !!state) comp.act?.() }
    if (!state) refresh()
    drawUpdate()
  },
  update: async () => { await load(); await freshHere() },
  sound: ({ what }) => { if (!localStorage[what === 'ask' ? 'noAskSound' : 'noDoneSound']) play(what) },
  read({ chat }) { const b = bot(chat); if (b) b.unread = 0; drawRail() },
  reset({ chat }) { delete kept[chat]; if (chat === st.cur) show(chat) },
  goto({ chat }) { if (chat && bot(chat)) show(chat) },
  bots: refresh, facts: refresh, routines: refresh, config: refresh,
}
let es, slept = 0
function listen() {
  es?.close()
  es = new EventSource('/api/events')
  es.onmessage = e => { const v = JSON.parse(e.data); on[v.type]?.(v) }
  es.onerror = () => { st.here.phone ? soon() : gone(true); if (es.readyState === 2) setTimeout(listen, 2500) } // a refused stream never tries again by itself
  es.onopen = async () => { clearTimeout(soonT); soonT = 0; if (st.lost || slept) { slept = 0; const v = st.version; gone(false); await load(); if (st.version !== v) return location.reload(); for (const k in kept) delete kept[k]; st.cur ? show(st.cur) : redraw(); freshHere(); ahead() } } // missed updates: read everything again
}

// A phone cuts the line whenever it's put away. Coming back it only takes a moment, so nothing is said about that.
let soonT = 0
const soon = () => { soonT ||= setTimeout(() => { soonT = 0; api('here').catch(() => gone(true)) }, 3000) }
document.addEventListener('visibilitychange', () => {
  if (!st.here?.phone) return
  if (document.hidden) slept = Date.now()
  else if (slept && Date.now() - slept > 3000) listen() // the old line can look fine and be dead
  else slept = 0
})
const lostBar = $('div', { cls: 'lost', role: 'status' })
function gone(is) {
  if (!!st.lost === is) return
  st.lost = is
  if (is) { lostBar.textContent = st.me ? `Can't reach ${host().name}. The crew naps until it's back.` : 'Hench stopped. Trying again…'; main.append(lostBar); if (st.me) netSays(st.here?.name || 'this computer', host().name).then(n => { if (st.lost && n.off) lostBar.replaceChildren($('span', {}, `Can't reach ${host().name}. ${n.say}`), ...starters(n.start, () => { gone(false); gone(true) })) }) } else lostBar.remove()
  drawRail()
  if (bot(st.cur)) { drawPill(); drawPage() }
}

addEventListener('keydown', e => {
  if (!st.config?.ready || !e.ctrlKey && !e.metaKey && !e.altKey) return
  const k = e.key.toLowerCase(), step = d => { const l = order(), i = l.findIndex(b => b.id === st.cur); if (l.length) show(l[(i + d + l.length) % l.length].id) }
  const act = e.altKey ? { arrowup: () => step(-1), arrowdown: () => step(1), arrowleft: () => step(-1), arrowright: () => step(1) }[k] : e.shiftKey ? { n: newGroup, m: () => apps(), f: () => palette(), ',': () => openPage(st.page ? '' : 'settings'), '<': () => openPage(st.page ? '' : 'settings'), tab: () => step(-1) }[k] : {
    k: () => palette(), f: () => palette(st.cur), n: () => newBot(), ',': () => settings(), '/': () => settings('keys'), i: () => comp.querySelector('textarea')?.focus(), tab: () => step(1), '[': () => back(-1), ']': () => back(1),
    l: () => { const q = getSelection().toString().trim(), t = comp.querySelector('textarea'); if (q) { t.value = '> ' + q.replace(/\n/g, '\n> ') + '\n\n' + t.value; t.dispatchEvent(new Event('input')) } t?.focus() },
    ...Object.fromEntries([1, 2, 3, 4, 5, 6, 7, 8, 9].map(n => [n, () => order()[n - 1] && show(order()[n - 1].id)])),
  }[k]
  if (!act) return
  e.preventDefault()
  if (!document.querySelector('dialog[open]')) act()
})
// where you've been, for Ctrl+[ and Ctrl+]
const back = d => { const id = trail[spot + d]; if (bot(id)) { spot += d; show(id, null, true) } }
addEventListener('keydown', e => { if (e.key === 'Escape' && st.page && !document.querySelector('dialog[open]')) openPage('') })
addEventListener('contextmenu', e => {
  if (e.defaultPrevented) return
  const pop = (...items) => { e.preventDefault(); menu(e.clientX, e.clientY, items) }
  const url = e.target.closest('a[href^="http"], a[href^="mailto:"]')?.getAttribute('href'), box = e.target.closest('input, textarea'), text = String(getSelection())
  if (url) return pop(['out', 'Open', () => api('open', { text: url })], ['link', 'Copy link', () => copy(url.replace(/^mailto:/, ''))])
  if (!e.target.closest('input, textarea, .bub, pre, a, iframe')) return e.preventDefault()
  if (!window.henchWin || window.henchMac) return // only the Windows window has no menu of its own
  const edit = what => () => { box.focus(); document.execCommand(what) }, some = box && box.selectionStart !== box.selectionEnd && box.type !== 'password'
  if (box) pop(some && ['x', 'Cut', edit('cut')], some && ['copy', 'Copy', edit('copy')], ['page', 'Paste', async () => {
    const t = await navigator.clipboard.readText()
    box.focus()
    t ? document.execCommand('insertText', false, t) : note('No text to paste. For a picture press Ctrl+V.')
  }])
  else if (text) pop(['copy', 'Copy', () => copy(text)])
})
addEventListener('hashchange', () => { const id = location.hash.slice(1); if (bot(id)) show(id); history.replaceState(null, '', '/') })

// In the Windows app the page draws its own title bar. The real one goes away only after this has loaded, so a failure leaves a normal window.
if (window.henchWin) {
  const w = window.henchWin
  body.classList.add(window.henchMac ? 'mac' : 'framed')
  window.henchMac || body.append($('div', { cls: 'win' }, [['min', 'Minimize'], ['max', 'Maximize'], ['x', 'Close']].map(([k, t]) => $('button', { title: t, 'aria-label': t, tabIndex: -1, onclick: () => w(k) }, icon(k)))))
  const bar = e => e.button === 0 && (e.clientY < 52 || e.target.closest('.rail')) && !e.target.closest('button, a, input, textarea, select, dialog, [popover], .bub, .card')
  addEventListener('mousedown', e => { if (e.button === 0 && e.clientY < 5 && !document.fullscreenElement) { e.preventDefault(); w('top') } else if (bar(e)) { e.preventDefault(); w(e.detail === 2 ? 'max' : 'drag') } })
  window.henchMac || addEventListener('fullscreenchange', () => w(document.fullscreenElement ? 'full' : 'back')) // the page only fills the window by itself
  w('ready')
}
// Says what's wrong with the way to the host, with a button for what can be started here. This computer's half of it Hench can see by itself.
async function netSays(name, host) {
  if (st.here?.phone) return { say: `Is Tailscale on here, and is ${host} awake?`, off: true, start: [] }
  const r = await api('mesh', {}).catch(() => null)
  if (!r) return { say: 'Check that Tailscale or NordVPN Meshnet is running on both computers.', off: false, start: [] }
  const on = [r.tailscale.length && 'Tailscale', r.meshnet.length && 'NordVPN Meshnet'].filter(Boolean)
  const say = !on.length ? `Tailscale and NordVPN Meshnet are both off on ${name}. ${r.has.length ? 'Turn on the one you use.' : 'Neither seems to be installed here.'}` : `${on.join(' and ')} ${on.length > 1 ? 'are' : 'is'} running on ${name}, so check ${host}: is it awake, and is ${on.length > 1 ? 'the same one' : on[0]} running there too?`
  return { say, off: !on.length, start: r.has.filter(k => !r[k].length) }
}
const starters = (keys, done) => keys.map(k => {
  const b = btn(k === 'tailscale' ? 'Start Tailscale' : 'Open NordVPN', async () => {
    b.disabled = true; b.textContent = 'Starting…'
    try { const r = await api('mesh', { do: 'start', text: k }); note(r.say) } catch (e) { note(e.message) }
    done()
  })
  return b
})
// The host is off. The page comes from this computer, so there's still something to say.
async function asleep() {
  const h = await api('here'), net = $('p', { cls: 'net', role: 'status' }), row = $('div', { cls: 'starts' }), box = $('div', { cls: 'away' }, avatar({ shape: 1, face: 0, top: 0, color: '#5593f5' }, 'big asleep'), $('h1', {}, h.host + ' is out cold'), $('p', { cls: 'hint' }, `Your bots live there, so ${h.name} is waiting. This page comes back by itself.`), net, row,
    btn('Use ' + h.name + ' on its own', async () => { if (await confirmBox('Disconnect from ' + h.host + '?', 'This computer goes back to its own bots. Nothing on ' + h.host + ' changes.', 'Disconnect')) { await api('leave', {}); location.reload() } }, 'quiet'))
  body.querySelectorAll(':scope > :not(.win)').forEach(e => e.remove())
  body.append(box)
  let had = ''
  const look = async again => {
    const n = await netSays(h.name, h.host), now = n.start.join()
    net.textContent = n.say
    if (again === true || now !== had) { had = now; row.replaceChildren(...starters(n.start, () => look(true))) } // not while one is starting
  }
  look(); setInterval(look, 5000)
  setInterval(async () => { try { await api('state'); location.reload() } catch {} }, 3000)
}
// ---- on a phone ----
function thumbs() {
  document.head.append($('meta', { name: 'theme-color', content: '#0d1533' }))
  // Holding a finger on something is its right click. iPhones don't say so by themselves.
  let t, at, long = false
  const off = () => clearTimeout(t)
  addEventListener('touchstart', e => {
    off(); long = false
    const p = e.touches[0], on = e.target
    at = [p.clientX, p.clientY]
    if (e.touches.length > 1 || !on.closest('.tile, .sec, .pill, .file, .pic')) return
    t = setTimeout(() => {
      long = true
      on.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: at[0], clientY: at[1] + 12 }))
    }, 420)
  }, { passive: true })
  addEventListener('touchmove', e => { const p = e.touches[0]; if (Math.hypot(p.clientX - at[0], p.clientY - at[1]) > 9) off() }, { passive: true })
  addEventListener('touchend', e => { off(); if (long) e.preventDefault() }, { passive: false }) // letting go of it isn't a tap
  addEventListener('touchcancel', off)
  // A tap on a message shows what you can do with it.
  log.addEventListener('click', e => {
    const m = e.target.closest('.msg'), had = m?.classList.contains('tap')
    if (e.target.closest('button, a, input, textarea, summary, .card') || String(getSelection())) return
    log.querySelector('.tap')?.classList.remove('tap')
    if (m && !had) m.classList.add('tap')
  })
  // The keyboard lies over the page and shoves it up, so the page becomes as tall as what's left and goes to where the phone looks.
  // On the home screen innerHeight shrinks along with it, so it's compared with the tallest it ever was.
  const v = visualViewport, root = document.documentElement, tall = {}
  const fit = () => {
    const full = tall[innerWidth] = Math.max(tall[innerWidth] || 0, v.height), was = root.classList.contains('kb')
    const up = v.height < full - 120 && !!document.activeElement?.matches('input, textarea')
    root.classList.toggle('kb', up)
    for (const [k, px] of [['--vh', v.height], ['--vt', v.pageTop], ['--vo', v.offsetTop]]) up ? root.style.setProperty(k, Math.round(px) + 'px') : root.style.removeProperty(k)
    if (was && !up) { scrollTo(0, 0); setTimeout(settle, 400) }
  }
  const settle = () => { // afterwards it can stay short until the page is laid out anew
    if (root.classList.contains('kb')) return
    if (v.pageTop > 0) scrollTo(0, 0) // or shoved up a little
    if (v.height > tall[innerWidth] - 20 && v.pageTop < 1) return
    const at = [...document.querySelectorAll('.scroll, .page, .bots, .set > section')].map(e => [e, e.scrollTop, e.scrollLeft])
    document.body.style.display = 'none'; document.body.offsetHeight; document.body.style.display = ''
    for (const [e, y, x] of at) { e.scrollTop = y; e.scrollLeft = x }
  }
  for (const e of ['resize', 'scroll']) v.addEventListener(e, fit)
  for (const e of ['focusin', 'focusout']) addEventListener(e, () => setTimeout(fit, 60)) // later, because sending swaps the box for a new one
  fit()
  navigator.serviceWorker?.register('/sw.js').then(keepRinging).catch(() => {})
  navigator.serviceWorker?.addEventListener('message', e => bot(e.data.chat) && show(e.data.chat))
}
function askRing() { // once, by Guv
  if (!canRing() || Notification.permission !== 'default' || localStorage.noRing) return
  const box = $('div', { cls: 'nudge', role: 'status' }, $('span', { cls: 'who' }, avatar(CREW[0].avatar)), $('div', {}, $('b', {}, 'Want a ping?'), $('p', {}, "When we're done or need you, also with your phone locked."),
    $('div', { cls: 'end' }, btn('Not now', () => { localStorage.noRing = '1'; box.remove() }, 'quiet'), btn('Turn on', async () => { try { await ringOn(); note("Done. I'll ping you.") } finally { box.remove() } }, 'go'))))
  body.append(box)
}
body.append(rail, main)
try {
  await load()
  if (st.here.phone) thumbs()
  listen()
  const arrive = !st.config.ready && await start() // the first run hands over once the app is drawn under it
  drawRail()
  const want = location.hash.slice(1)
  history.replaceState(null, '', '/')
  await show([want, localStorage.last, order()[0]?.id].find(id => bot(id)) || '')
  ahead()
  askHere()
  drawUpdate()
  if (st.here.phone) setTimeout(askRing, 1200)
  setTimeout(() => document.querySelector('dialog[open]') || afterUpdate(st.version, !!arrive), arrive ? 0 : 900)
  if (arrive) requestAnimationFrame(() => requestAnimationFrame(arrive)) // a bot rounds its size to whole pixels one frame after it's drawn
} catch (x) { x.away ? await asleep() : body.replaceChildren($('p', { style: 'margin:auto;grid-area:1/1/-1/-1' }, 'Hench could not start: ' + x.message)) }


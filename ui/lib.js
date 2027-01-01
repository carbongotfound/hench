// Small helpers: DOM, server calls, icons, markdown, popups.
export const $ = (tag, props = {}, ...kids) => {
  const e = document.createElement(tag)
  for (const [k, v] of Object.entries(props)) {
    if (v === undefined || v === null || v === false) continue
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v)
    else if (k === 'cls') e.className = v
    else if (k in e && k !== 'list' && k !== 'style') e[k] = v
    else e.setAttribute(k, v === true ? '' : v)
  }
  e.append(...kids.flat(9).filter(k => k !== null && k !== undefined && k !== false))
  return e
}

export const phone = () => document.documentElement.classList.contains('phone')
export async function api(path, body) {
  if (path === 'open' && phone()) return body.text ? void open(body.text, '_blank') : hand(`/file?chat=${body.chat}&id=${body.id}&n=${body.n}&save=1`)
  const r = await fetch('/api/' + path, body === undefined ? {} : { method: 'POST', body: body instanceof Blob ? body : JSON.stringify(body) })
  const v = await r.json().catch(() => ({ error: 'Hench stopped answering. Open it again.' }))
  if (r.status === 401 && v.out) location.replace('/phone') // this phone was removed
  if (!r.ok) throw Object.assign(new Error(v?.error || 'that failed'), { away: v?.away })
  return v
}
// A phone has no folders to show a file in, so it goes to the sheet where you save it or send it on.
async function hand(url) {
  note('Getting it…')
  const r = await fetch(url)
  if (!r.ok) throw new Error("Couldn't get this one. It may be gone.")
  const b = await r.blob(), f = new File([b], decodeURIComponent((r.headers.get('X-Name') || 'file').replaceAll('+', ' ')), { type: b.type.split(';')[0] })
  if (!navigator.canShare?.({ files: [f] })) return download(f.name, f)
  const share = () => navigator.share({ files: [f] }).catch(x => { if (x.name !== 'AbortError') throw x })
  try { await share() } catch { // a big one takes longer than a tap counts for
    const d = dialog('', $('div', { cls: 'pad' }, $('h2', {}, 'Got it'), $('p', { cls: 'hint' }, f.name), $('div', { cls: 'end' }, btn('Cancel', () => d.close(), 'quiet'), btn('Save or share', () => { d.close(); return share() }, 'go'))))
  }
}
// run an action from a click and say so when it fails
export const go = fn => async e => { try { return await fn(e) } catch (x) { note(x.message) } }

const P = {
  list: 'M9 7h10M9 12h10M9 17h10M5 7h.01M5 12h.01M5 17h.01', plus: 'M12 5v14M5 12h14', search: 'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14ZM20 20l-4-4', x: 'M6 6l12 12M18 6L6 18', check: 'M5 12.5l4.5 4.5L19 7.5',
  sound: 'M4 10v4h3l5 4V6l-5 4zM15.5 9.5a3.5 3.5 0 0 1 0 5M18 7a7 7 0 0 1 0 10', silent: 'M4 10v4h3l5 4V6l-5 4zM16 10l4 4M20 10l-4 4',
  gauge: 'M4 18a9 9 0 1 1 16 0M12 15l4.5-5.5', gear: 'M10.2 5.6L10.4 2.7L13.6 2.7L13.8 5.6L15.3 6.3L17.4 4.3L19.7 6.6L17.7 8.7L18.4 10.2L21.3 10.4L21.3 13.6L18.4 13.8L17.7 15.3L19.7 17.4L17.4 19.7L15.3 17.7L13.8 18.4L13.6 21.3L10.4 21.3L10.2 18.4L8.7 17.7L6.6 19.7L4.3 17.4L6.3 15.3L5.6 13.8L2.7 13.6L2.7 10.4L5.6 10.2L6.3 8.7L4.3 6.6L6.6 4.3L8.7 6.3ZM12 14.8a2.8 2.8 0 1 0 0-5.6 2.8 2.8 0 0 0 0 5.6Z', side: 'M4 5.5h16v13H4zM9.5 5.5v13',
  up: 'M12 19V6M6 11.5L12 5.5l6 6', down: 'M12 5v13M6 12.5l6 6 6-6', stop: 'M8 8h8v8H8z', clip: 'M20 11.5l-8 8a5 5 0 0 1-7-7l8.5-8.5a3.3 3.3 0 0 1 4.7 4.7L10 17a1.6 1.6 0 0 1-2.3-2.3L15 7.5',
  copy: 'M9 9h10v10H9zM15 9V5H5v10h4', reply: 'M9 7L4 12l5 5M4 12h10a6 6 0 0 1 6 6', smile: 'M12 20a8 8 0 1 0 0-16 8 8 0 0 0 0 16ZM9 10v.5M15 10v.5M8.5 14a4.3 4.3 0 0 0 7 0', more: 'M5 12h.01M12 12h.01M19 12h.01',
  edit: 'M4 20h4L19 9l-4-4L4 16zM13 7l4 4', pin: 'M9 4h6l-1 7 3 3H7l3-3zM12 14v6', mute: 'M5 5l14 14M17 16H5l2-3v-3M9 5.7A5 5 0 0 1 17 10v2', bell: 'M7 16V10a5 5 0 0 1 10 0v6l2 1H5zM10.5 19.5h3', eye: 'M3 12s3.5-6 9-6 9 6 9 6-3.5 6-9 6-9-6-9-6ZM12 14.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5Z',
  star: 'M12 4l2.4 5 5.6.7-4 3.9 1 5.4-5-2.7L7 19l1-5.4-4-3.9 5.6-.7z', dup: 'M8 8h11v11H8zM5 15V5h10', trash: 'M5 7h14M10 7V4.5h4V7M7 7l1 12.5h8L17 7M10.5 10.5v6M13.5 10.5v6', reset: 'M5 12a7 7 0 1 0 2.5-5.4M5 4.5V8h3.5', save: 'M12 4v10M7.5 10L12 14.5 16.5 10M5 19h14', mail: 'M4 6h16v12H4zM4 7l8 6 8-6',
  play: 'M8 5.5v13l10-6.5z', pause: 'M9 6v12M15 6v12', clock: 'M12 20a8 8 0 1 0 0-16 8 8 0 0 0 0 16ZM12 8v4.5l3 2', page: 'M6 4h8l4 4v12H6zM14 4v4h4M9 12h6M9 15.5h6', file: 'M6 4h8l4 4v12H6zM14 4v4h4', link: 'M10 14a4 4 0 0 0 6 .4l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-6-.4l-3 3a4 4 0 0 0 5.7 5.7l1-1',
  folder: 'M4 7h6l2 2h8v10H4z', key: 'M8 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM12 12h8v3M16.5 12v2.5', shield: 'M12 4l7 2.5V12c0 4-3 6.700-7 8-4-1.300-7-4-7-8V6.500z', brain: 'M5 5h14v11H12l-4 4v-4H5zM9 9.500h6M9 12.500h4', plug: 'M9 4v5M15 4v5M6 9h12v2a6 6 0 0 1-12 0zM12 17v3.500', chart: 'M5 20V11M12 20V4M19 20v-6', keys: 'M3 7h18v10H3zM7 10.500h.01M10.500 10.500h.01M14 10.500h.01M17 10.500h.01M8 14h8', book: 'M5 5h6a2 2 0 0 1 1 1 2 2 0 0 1 1-1h6v13h-6l-1 1-1-1H5zM12 6v12', cpu: 'M7 7h10v10H7zM10 4v3M14 4v3M10 17v3M14 17v3M4 10h3M4 14h3M17 10h3M17 14h3', people: 'M9 11.500a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM3.500 19a5.500 5.500 0 0 1 11 0M15.500 6a3 3 0 0 1 0 5.500M17 14.500a5 5 0 0 1 3.500 4.500', dice: 'M5 5h14v14H5zM9 9h.01M15 15h.01M12 12h.01', out: 'M13 5h6v6M19 5l-8 8M17 14v5H5V7h5', grid: 'M4.500 4.500h6v6h-6zM13.500 4.500h6v6h-6zM4.500 13.500h6v6h-6zM16.500 13.500v6M13.500 16.500h6', user: 'M12 11.500a3.500 3.500 0 1 0 0-7 3.500 3.500 0 0 0 0 7ZM5 20a7 7 0 0 1 14 0', lock: 'M6.500 11h11v8.500h-11zM9 11V8a3 3 0 0 1 6 0v3', bot: 'M5 9h14v10H5zM12 5.500V9M9.500 13v1.500M14.500 13v1.500M2.500 13v2.500M21.500 13v2.500', min: 'M5 12h14', max: 'M5.500 5.500h13v13h-13z',
  mini: 'M5.500 8.500h13a1.500 1.500 0 0 1 1.500 1.500v5a1.500 1.500 0 0 1-1.500 1.500h-13A1.500 1.500 0 0 1 4 15v-5a1.500 1.500 0 0 1 1.500-1.500ZM16.500 12.500h.01M8 16.500v1.500M16 16.500v1.500', laptop: 'M6 6h12v9H6zM3 18.500h18M4 18.500L6 15M20 18.500L18 15', desktop: 'M4 5h16v10.500H4zM12 15.500V19M8.500 19.500h7', link2: 'M9 8H7a4 4 0 0 0 0 8h2M15 8h2a4 4 0 0 1 0 8h-2M8.500 12h7',
  phone: 'M8 3.500h8A1.500 1.500 0 0 1 17.500 5v14a1.500 1.500 0 0 1-1.500 1.500H8A1.500 1.500 0 0 1 6.500 19V5A1.500 1.500 0 0 1 8 3.500ZM11 17.500h2', share: 'M12 14V4M8.500 7L12 3.500 15.500 7M7.500 10.500H6V20h12v-9.500h-1.500',
  mic: 'M12 14.500a3 3 0 0 0 3-3v-5a3 3 0 0 0-6 0v5a3 3 0 0 0 3 3ZM6 11.500a6 6 0 0 0 12 0M12 17.500V20.500',
  left: 'M14.500 6l-6 6 6 6', right: 'M9.500 6l6 6-6 6',
}
export function icon(name) {
  const e = document.createElementNS('http://www.w3.org/2000/svg', 'svg'), p = document.createElementNS('http://www.w3.org/2000/svg', 'path')
  e.setAttribute('viewBox', '0 0 24 24'); e.setAttribute('class', 'i'); e.setAttribute('aria-hidden', 'true'); p.setAttribute('d', P[name])
  if (name === 'more' || name === 'list' || name === 'dice' || name === 'keys') p.setAttribute('stroke-width', '2.2')
  e.append(p)
  return e
}
export const ib = (name, label, onclick, cls = '') => $('button', { cls: 'ico ' + cls, title: label, 'aria-label': label, type: 'button', onclick: go(onclick) }, icon(name))
export const REPO = 'https://github.com/carbongotfound/hench'
export const btn = (text, onclick, cls = '') => $('button', { cls: 'btn ' + cls, type: 'button', onclick: go(onclick) }, text)

// ---- time ----
export const hm = t => new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
export function day(t) {
  const d = new Date(t), n = new Date(), k = Math.round((new Date(n).setHours(0, 0, 0, 0) - new Date(d).setHours(0, 0, 0, 0)) / 864e5)
  return k === 0 ? 'Today' : k === 1 ? 'Yesterday' : k === -1 ? 'Tomorrow' : d.toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short', year: d.getFullYear() === n.getFullYear() ? undefined : 'numeric' })
}
export const when = t => day(t) === 'Today' ? hm(t) : day(t) + ' ' + hm(t)
export const num = n => n < 1000 ? String(n) : n < 1e6 ? (n / 1e3).toFixed(n < 1e4 ? 1 : 0) + 'k' : (n / 1e6).toFixed(1) + 'M'
export const ver = v => v.replace('-beta.', ' BETA ')
export const size = n => n < 1024 ? n + ' B' : n < 1048576 ? Math.round(n / 1024) + ' KB' : (n / 1048576).toFixed(1) + ' MB'

// ---- markdown, straight to DOM nodes so nothing a bot writes can become live HTML ----
const openLink = href => go(e => { e.preventDefault(); return api('open', { text: href }) })
const withIcon = (u, text) => { const i = site(u), [first] = text.split(' ', 1); return i ? [$('span', { cls: 'nb' }, i, first), text.slice(first.length)] : [text] } // the icon never ends up alone on a line
const site = u => { const h = /^https?:\/\/([a-z0-9.-]+)(?=[/?#]|$)/i.exec(u)?.[1]; return h && $('img', { cls: 'site', alt: '', loading: 'lazy', onerror: e => e.target.remove(), src: '/api/icon?d=' + h.toLowerCase() }) }
function inline(s) {
  const out = [], re = /(`+)([\s\S]+?)\1|\*\*([\s\S]+?)\*\*|__(?=\S)([\s\S]+?)__(?!\w)|~~([\s\S]+?)~~|(?<![\w*])\*(?=[^\s*])([^*\n]*[^\s*])\*(?!\w)|(?<![\w_])_(?=[^\s_])([^_\n]*[^\s_])_(?!\w)|\[([^\]\n]+)\]\((https?:[^)\s]+|mailto:[^)\s]+|hench:[a-z]+)\)|(https?:\/\/[^\s<>"')\]]*[^\s<>"')\].,;:!?])|\[([^\]\n]+)\]\((<[^>\n]+>|(?:file:|~?\/|[A-Za-z]:[\\/])[^)\n]*)\)/
  while (s) {
    const m = re.exec(s)
    if (!m) { out.push(s); break }
    if (m.index) out.push(s.slice(0, m.index))
    if (m[2]) out.push($('code', {}, m[2]))
    else if (m[3] || m[4]) out.push($('strong', {}, inline(m[3] || m[4])))
    else if (m[5]) out.push($('s', {}, inline(m[5])))
    else if (m[6] || m[7]) out.push($('em', {}, inline(m[6] || m[7])))
    else if (m[8] && m[9].startsWith('hench:')) out.push($('a', { cls: 'place', href: '#', onclick: go(e => { e.preventDefault(); document.dispatchEvent(new CustomEvent('place', { detail: m[9].slice(6) })) }) }, $('span', { cls: 'nb' }, icon('gear'), m[8].split(' ', 1)[0]), m[8].slice(m[8].split(' ', 1)[0].length))) // a place in Hench itself
    else if (m[8]) out.push($('a', { href: m[9], title: m[9], onclick: openLink(m[9]) }, ...withIcon(m[9], m[8])))
    else if (/^<(https?|mailto):\S+>$/.test(m[12])) out.push($('a', { href: m[12].slice(1, -1), title: m[12].slice(1, -1), onclick: openLink(m[12].slice(1, -1)) }, ...withIcon(m[12].slice(1, -1), m[11])))
    else if (/^file:\d+$/.test(m[12])) out.push($('a', { href: '#', 'data-file': m[12].slice(5) }, m[11])) // a file under this message, msgView opens it
    else if (m[12]) out.push($('span', { title: m[12].replace(/^<|>$/g, '') }, m[11])) // a file that's gone, or on another computer
    else out.push($('a', { href: m[10], onclick: openLink(m[10]) }, m[10].replace(/^https?:\/\/(www\.)?/, '')))
    s = s.slice(m.index + m[0].length)
  }
  return out
}
const lines = a => a.flatMap((l, i) => i ? [$('br'), ...inline(l)] : inline(l))
const cells = l => l.trim().replace(/^\||\|$/g, '').split(/(?<!\\)\|/).map(c => c.trim().replaceAll('\\|', '|'))
const LI = /^(\s*)([-*+•]|\d+[.)])\s+(.*)$/
function list(ls) {
  const base = LI.exec(ls[0])[1].length, box = $(/^\s*\d/.test(ls[0]) ? 'ol' : 'ul')
  if (box.tagName === 'OL') box.start = parseInt(ls[0])
  let li = null, sub = []
  const flush = () => { if (sub.length) li.append(...(LI.test(sub[0]) ? [list(sub)] : lines(sub.map(s => s.trim())))); sub = [] }
  for (const l of ls) {
    const m = LI.exec(l)
    if (m && m[1].length <= base + 1) {
      if (li) flush()
      const t = /^\[([ xX])\]\s+(.*)$/.exec(m[3])
      box.append(li = $('li', {}, t ? [t[1] === ' ' ? '☐ ' : '☑ ', ...inline(t[2])] : inline(m[3])))
    } else sub.push(sub.length || m ? l : l.trim() && ' ' + l.trim())
  }
  if (li) flush()
  return box
}
export function md(text) {
  const out = [], ls = text.replace(/\r/g, '').split('\n')
  let i = 0, para = []
  const end = () => { if (para.length) out.push($('p', {}, lines(para))); para = [] }
  while (i < ls.length) {
    const l = ls[i]
    let m
    if ((m = /^\s*(```+|~~~+)/.exec(l))) {
      end()
      const body = []
      for (i++; i < ls.length && !ls[i].trim().startsWith(m[1]); i++) body.push(ls[i])
      i++
      const code = body.join('\n')
      out.push($('div', { cls: 'pre' }, $('pre', {}, $('code', {}, code)), ib('copy', 'Copy', () => copy(code), 's')))
    } else if ((m = /^#{1,6}\s+(.*?)\s*#*$/.exec(l))) { end(); out.push($('h3', {}, inline(m[1]))); i++ }
    else if (/^\s*([-*_])(\s*\1){2,}\s*$/.test(l)) { end(); out.push($('hr')); i++ }
    else if (/^\s*>/.test(l)) {
      end()
      const body = []
      for (; i < ls.length && /^\s*>/.test(ls[i]); i++) body.push(ls[i].replace(/^\s*>\s?/, ''))
      out.push($('blockquote', {}, md(body.join('\n'))))
    } else if (l.includes('|') && /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/.test(ls[i + 1] || '') && ls[i + 1].includes('-')) {
      end()
      const head = cells(l), rows = []
      for (i += 2; i < ls.length && ls[i].includes('|'); i++) rows.push(cells(ls[i]))
      out.push($('div', { cls: 'tbl' }, $('table', {}, $('tr', {}, head.map(c => $('th', {}, inline(c)))), rows.map(r => $('tr', {}, r.map(c => $('td', {}, inline(c))))))))
    } else if (LI.test(l)) {
      end()
      const body = [l]
      for (i++; i < ls.length && (LI.test(ls[i]) || (/^\s+\S/.test(ls[i])) || (!ls[i].trim() && LI.test(ls[i + 1] || ''))); i++) if (ls[i].trim()) body.push(ls[i])
      out.push(list(body))
    } else if (!l.trim()) { end(); i++ }
    else { para.push(l); i++ }
  }
  end()
  return out
}

// ---- popups ----
export function dialog(cls, ...kids) {
  const d = $('dialog', { cls }, ...kids)
  let from = null // only a press that starts and ends on the backdrop closes it, so selecting text can't
  d.addEventListener('mousedown', e => { from = e.target })
  d.addEventListener('click', e => { if (e.target === d && from === d) d.close() })
  d.addEventListener('close', () => d.remove())
  document.body.append(d)
  d.tabIndex = -1
  d.showModal()
  if (document.activeElement?.tagName === 'BUTTON') { d.focus(); d.scrollTop = 0 } // no ring around the close button, and not scrolled down to one
  return d
}
export const confirmBox = (title, text, yes, bad = true) => new Promise(ok => {
  const d = dialog('', $('div', { cls: 'pad', style: 'width:400px' }, $('h2', {}, title), $('p', { cls: 'hint', style: 'font-size:14.5px' }, text),
    $('div', { cls: 'end' }, btn('Cancel', () => d.close(), 'quiet'), btn(yes, () => { ok(true); d.close() }, bad ? 'bad' : 'go'))))
  d.addEventListener('close', () => ok(false))
})
export const askText = (title, value, hint = '', yes = 'Save') => new Promise(ok => {
  const i = $('input', { cls: 'in', value, maxLength: 200 })
  const d = dialog('', $('form', { cls: 'pad', style: 'width:400px', onsubmit: e => { e.preventDefault(); ok(i.value.trim()); d.close() } }, $('h2', { style: 'margin-bottom:12px' }, title), i, hint && $('small', { cls: 'hint' }, hint),
    $('div', { cls: 'end' }, btn('Cancel', () => d.close(), 'quiet'), $('button', { cls: 'btn go' }, yes))))
  d.addEventListener('close', () => ok(null))
  i.select()
})
export function menu(x, y, items) {
  document.querySelector('.menu')?.remove()
  const m = $('div', { cls: 'menu', popover: 'manual', role: 'menu' }, items.filter(Boolean).map(i => i === '-' ? $('hr') : i instanceof Node ? i :
    $('button', { cls: i[3] || '', role: 'menuitem', onclick: go(() => { m.hidePopover(); return i[2]() }) }, icon(i[0]), i[1])))
  m.addEventListener('toggle', e => { if (e.newState === 'closed') m.remove() })
  // Not popover: 'auto', which on a Mac counts letting go of the right button as a click outside.
  const shut = e => { if (e.type === 'blur' || !m.contains(e.target)) { m.remove(); removeEventListener('pointerdown', shut, true); removeEventListener('blur', shut) } }
  addEventListener('pointerdown', shut, true)
  addEventListener('blur', shut)
  m.addEventListener('keydown', e => {
    const b = [...m.querySelectorAll('button')], at = b.indexOf(document.activeElement)
    if (e.key === 'ArrowDown') b[(at + 1) % b.length].focus()
    else if (e.key === 'ArrowUp') b.at(at - 1).focus()
    else if (e.key === 'Escape' || e.key === 'Tab') { e.stopPropagation(); m.remove() }
    else return
    e.preventDefault()
  })
  ;(document.querySelector('dialog[open]:last-of-type') || document.body).append(m)
  m.showPopover()
  const r = m.getBoundingClientRect()
  m.style.left = Math.max(8, Math.min(x, innerWidth - r.width - 8)) + 'px'
  m.style.top = Math.max(8, Math.min(y, innerHeight - r.height - 8)) + 'px'
  m.querySelector('button')?.focus({ focusVisible: false })
  return m
}
let noteT
export function note(text) {
  document.querySelector('.note')?.remove()
  const n = $('div', { cls: 'note', role: 'status', popover: 'manual' }, text)
  document.body.append(n)
  n.showPopover() // the top layer, so an open dialog can't hide it
  clearTimeout(noteT)
  noteT = setTimeout(() => n.remove(), 2500 + text.length * 35)
}
export const copy = async t => { await navigator.clipboard.writeText(t); note('Copied') }

export const field = (label, input, hint) => $('label', { cls: 'f' }, $('span', {}, label), input, hint && $('small', {}, hint))
export const seg = (opts, value, set) => {
  const e = $('div', { cls: 'seg', role: 'radiogroup' }, opts.map(([v, t]) => $('button', { type: 'button', role: 'radio', 'aria-checked': String(v === value), cls: v === value ? 'on' : '', onclick: go(ev => {
    for (const b of e.children) { b.className = b === ev.currentTarget ? 'on' : ''; b.setAttribute('aria-checked', String(b === ev.currentTarget)) }
    return set(v)
  }) }, t)))
  return e
}
// rows in a card: the building block of the bot page and settings
export const gr = (title, act, ...kids) => $('section', { cls: 'gr' }, $('header', {}, $('h3', {}, title), act), kids)
export const bx = (...kids) => $('div', { cls: 'bx' }, kids)
export const ln = (title, sub, ...ctl) => $('div', { cls: 'ln' }, $('span', { cls: 'x' }, $('b', {}, title), sub && $('small', {}, sub)), ctl)
export const act = (text, fn) => $('button', { cls: 'act', type: 'button', onclick: go(fn) }, text)
export const sw = (label, on, set) => {
  const b = $('button', { cls: 'switch', type: 'button', role: 'switch', 'aria-label': label, 'aria-checked': String(!!on), onclick: async () => {
    on = !on
    b.setAttribute('aria-checked', String(on))
    try { await set(on) } catch (x) { on = !on; b.setAttribute('aria-checked', String(on)); note(x.message) }
  } })
  return b
}
export const sel = (label, opts, value, set) => { const e = select(opts, value, set); e.className = 'sel'; e.setAttribute('aria-label', label); return e }
export const chips = (opts, value, set) => { const e = seg(opts, value, set); e.className = 'chips'; return e }
export const find = (label, oninput) => $('label', { cls: 'find' }, icon('search'), $('input', { placeholder: label, 'aria-label': label, oninput: e => oninput(e.target.value.trim().toLowerCase()) }))
export const select = (opts, value, onchange) => $('select', { cls: 'in', onchange: go(e => onchange(e.target.value)) }, opts.map(([v, t]) => $('option', { value: v, selected: v === value }, t)))
let picking // a phone forgets a box nobody holds on to
export const pickFile = (accept, many) => new Promise(ok => { const i = picking = $('input', { type: 'file', accept, multiple: many, onchange: () => ok([...i.files]) }); i.click() })
export function download(name, text) {
  const a = $('a', { href: URL.createObjectURL(new Blob([text])), download: name })
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 1000)
}

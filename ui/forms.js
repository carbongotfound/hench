import { ver, $, api, go, icon, ib, btn, when, dialog, confirmBox, askText, menu, note, copy, field, seg, select, pickFile, gr, bx, ln, act, sw, sel, find, REPO } from './lib.js'
import { avatar, move, roll, COLORS, COUNT, NAMES } from './avatar.js'
import { CREW } from './crew.js'
import { st, bot, host, mine, safe, load, show, redraw, renamePC, face, factRow, addFact, botSet, freshHere, sections, putIn, updateNow, behind, openPage } from './app.js'
import { hill, snow } from './scene.js'
import { play } from './sound.js'
import { tellNews } from './news.js'
import { apps } from './apps.js'
import { canRing, rings, ringOn, ringOff } from './ring.js'
import { qr } from './qr.js'

export const CLAUDE = [['haiku', 'Haiku, lightest'], ['sonnet', 'Sonnet, everyday'], ['opus', 'Opus, strong'], ['fable', 'Fable, strongest']]
export const EFFORTS = [['', 'Normal'], ['low', 'Low'], ['medium', 'Medium'], ['high', 'High'], ['xhigh', 'Extra high'], ['max', 'Max']]
export const endRow = (d, yes, extra) => { const err = $('span', { cls: 'err', role: 'alert' }); return { err, row: $('div', { cls: 'end' }, extra, err, btn('Cancel', () => d().close(), 'quiet'), $('button', { cls: 'btn go' }, yes)) } }
export const form = (cls, end, onsave, ...kids) => $('form', { cls, onsubmit: async e => {
  e.preventDefault()
  const b = e.submitter; if (b) b.disabled = true
  end.err.textContent = ''
  try { await onsave() } catch (x) { end.err.textContent = x.message } finally { if (b) b.disabled = false }
} }, kids)

// ---- bots ----
// New bot, or the look of one that exists. Everything else is on its page or said in the chat.
export function newBot(b, from) {
  let av = b ? { ...b.avatar } : from ? { ...from.avatar } : roll()
  const pic = $('button', { cls: 'face', type: 'button', title: 'Surprise me', onclick: () => { av = roll(); draw(); move(pic.firstChild, 'hop') } })
  const name = $('input', { cls: 'in', value: from && !st.bots.some(x => x.name === from.name) ? from.name : '', maxLength: 40, placeholder: 'Name your bot', required: true, 'aria-label': 'Name', oninput: () => { yes.disabled = !name.value.trim() } }), box = $('div', { cls: 'bx' }), err = $('span', { cls: 'err', role: 'alert' }), yes = $('button', { cls: 'btn go' }, b ? 'Save' : 'Create')
  const draw = () => {
    pic.replaceChildren(avatar(av))
    const turn = (k, d) => { av[k] = (av[k] + d + COUNT[k]) % COUNT[k]; draw() }
    box.replaceChildren(...(av.img ? [$('div', { style: 'text-align:center' }, btn('Use a character instead', () => { delete av.img; draw() }))] : [
      $('div', { cls: 'kinds' }, NAMES.map((n, i) => $('button', { type: 'button', cls: i === av.shape ? 'on' : '', title: n, 'aria-label': n, onclick: () => { av.shape = i; draw() } }, avatar({ shape: i, color: av.color })))),
      $('div', { cls: 'turns' }, [['face', 'Eyes'], ['top', 'Hat']].map(([k, t]) => $('div', { cls: 'step' }, ib('left', t + ': previous', () => turn(k, -1), 's'), t, ib('right', t + ': next', () => turn(k, 1), 's'))),
        $('button', { type: 'button', cls: 'step', onclick: go(async () => { const [f] = await pickFile('image/*'); if (f) { av.img = await upload(f); draw() } }) }, 'Use a picture')),
      $('div', { cls: 'dots' }, COLORS.map(c => $('button', { type: 'button', cls: c === av.color ? 'on' : '', style: 'background:' + c, 'aria-label': 'Colour ' + c, onclick: () => { av.color = c; draw() } })))]))
  }
  const d = dialog('', form('maker', { err }, async () => {
    const r = await api('bot', { id: b?.id, set: { ...(b ? {} : { name: name.value.trim(), role: from?.role || '', about: from?.about || '' }), avatar: { img: '', ...av } } })
    await load(); d.close(); b ? redraw() : show(r.id)
  }, ib('x', 'Close', () => d.close()), $('h2', {}, b ? b.name + "'s look" : from ? 'Create ' + from.role.toLowerCase() + ' bot' : 'Create new bot'), pic, !b && [$('span', { cls: 'lab' }, 'Name'), name], $('span', { cls: 'lab' }, 'Avatar'), box, err,
    $('div', { cls: 'half' }, btn('Cancel', () => d.close()), yes), !b && !from && $('p', { style: 'text-align:center;margin-top:12px' }, act('Or start from a template', () => { d.close(); apps('templates') }))))
  yes.disabled = !b && !name.value
  draw(); b || name.focus()
}
const upload = async f => (await api('upload?avatar=1&name=' + Date.now() + '.jpg', await square(f))).name
// crop to a small square, since a face at 128px doesn't need a 12 MB photo
async function square(f) {
  const i = await createImageBitmap(f), n = Math.min(i.width, i.height), c = $('canvas', { width: 256, height: 256 })
  const x = c.getContext('2d'); x.fillStyle = '#fff'; x.fillRect(0, 0, 256, 256)
  x.drawImage(i, (i.width - n) / 2, (i.height - n) / 2, n, n, 0, 0, 256, 256)
  return new Promise(ok => c.toBlob(ok, 'image/jpeg', .88))
}
// the grid to pick bots from; on is the set of ids picked
const cast = (all, on) => $('div', { cls: 'cast' }, all.map(b => $('button', { type: 'button', cls: on.has(b.id) ? 'on' : '', 'aria-pressed': String(on.has(b.id)), onclick: ev => { on.has(b.id) ? on.delete(b.id) : on.add(b.id); ev.currentTarget.setAttribute('aria-pressed', String(ev.currentTarget.classList.toggle('on'))) } }, face(b), $('span', { cls: 'tick' }, icon('check')), $('b', {}, b.name), $('small', {}, b.role))))
export const newGroup = () => editGroup()
export function editGroup(g) {
  const all = st.bots.filter(b => !b.group)
  if (all.length < 2) return note('Make at least two bots first')
  const on = new Set(g?.members || []), name = $('input', { cls: 'in', value: g?.name || '', maxLength: 40, required: true, placeholder: 'Launch team' }), e = endRow(() => d, g ? 'Save' : 'Create')
  const d = dialog('', form('pad', e, async () => {
    if (on.size < 2 || on.size > 6) throw new Error('Pick 2 to 6 bots')
    const r = await api('bot', { id: g?.id, set: { group: true, name: name.value.trim(), members: [...on] } })
    await load(); d.close(); show(r.id)
  }, $('h2', {}, g ? 'Edit group' : 'New group chat'), field('Name', name), $('p', { cls: 'hint', style: 'margin:14px 0 8px' }, 'The first one you pick answers when you name nobody.'),
    cast(all, on), e.row))
  d.style.width = '560px'
}

export function editSection(old, first) {
  const all = st.bots.filter(b => !b.hidden), on = new Set(old ? all.filter(b => b.section === old).map(b => b.id) : first ? [first.id] : [])
  const name = $('input', { cls: 'in', value: old, maxLength: 30, required: true, placeholder: 'School' }), e = endRow(() => d, old ? 'Save' : 'Create')
  const d = dialog('', form('pad', e, async () => {
    const n = name.value.trim(), out = all.filter(b => old && b.section === old && !on.has(b.id))
    if (!n || !on.size) throw new Error(n ? 'Pick at least one bot' : 'Give it a name')
    if (n !== old && sections().includes(n)) throw new Error('There is a ' + n + ' already')
    if (out.length) await putIn('', out)
    await putIn(n, all.filter(b => on.has(b.id)))
    d.close()
  }, $('h2', {}, old ? 'Edit section' : 'New section'), field('Name', name), $('p', { cls: 'hint', style: 'margin:14px 0 8px' }, 'Who goes in it? You can drag bots around in the lineup later.'), cast(all, on), e.row))
  d.style.width = '560px'
}

// ---- routines ----
const DAYS = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun']
function readWhen(w) {
  let m
  const v = { kind: 'days', n: 30, unit: 'm', at: '09:00', days: DAYS.slice(0, 5), once: '', what: '', every: '15m' }
  if (!w) return v
  if ((m = /^every (\d+)\s*(m|h)\w*$/i.exec(w))) return { ...v, kind: 'every', n: +m[1], unit: m[2] }
  if ((m = /^watch (.+) every (\d+[mh])\w*$/i.exec(w))) return { ...v, kind: 'watch', what: m[1], every: m[2] }
  if (/^webhook$/i.test(w)) return { ...v, kind: 'webhook' }
  if ((m = /^(\d{4}-\d\d-\d\d) (\d\d:\d\d)$/.exec(w))) return { ...v, kind: 'once', once: m[1] + 'T' + m[2] }
  if ((m = /^(daily|weekdays|weekends|[a-z,]+) (\d\d:\d\d)$/i.exec(w))) { const k = m[1].toLowerCase(), days = { daily: DAYS, weekdays: DAYS.slice(0, 5), weekends: DAYS.slice(5) }[k] || k.split(',').map(x => x.slice(0, 3)); if (days.every(x => DAYS.includes(x))) return { ...v, days, at: m[2] } }
  return { ...v, kind: 'text', text: w }
}
function writeWhen(v) {
  if (v.kind === 'every') return `every ${v.n}${v.unit}`
  if (v.kind === 'watch') return `watch ${v.what.trim()} every ${v.every}`
  if (v.kind === 'webhook') return 'webhook'
  if (v.kind === 'once') return v.once.replace('T', ' ')
  if (v.kind === 'text') return v.text
  const k = DAYS.filter(x => v.days.includes(x)).join()
  return ({ [DAYS.join()]: 'daily', 'mon,tue,wed,thu,fri': 'weekdays', 'sat,sun': 'weekends' }[k] || k) + ' ' + v.at
}
export function editRoutine(b, r) {
  const v = readWhen(r?.when), name = $('input', { cls: 'in', value: r?.name || '', required: true, maxLength: 80, placeholder: 'Morning brief' }), what = $('textarea', { cls: 'in', value: r?.do || '', required: true, rows: 4, placeholder: 'What to do each time, and what to tell you.' }), opts = $('div', { style: 'margin-top:10px' })
  const set = k => e => { v[k] = e.target.value }
  const draw = () => opts.replaceChildren(...{
    days: () => [$('div', { cls: 'days' }, DAYS.map(x => $('button', { type: 'button', cls: v.days.includes(x) ? 'on' : '', 'aria-pressed': String(v.days.includes(x)), onclick: () => { v.days = v.days.includes(x) ? v.days.filter(y => y !== x) : [...v.days, x]; draw() } }, x[0].toUpperCase() + x.slice(1)))), field('At', $('input', { cls: 'in', type: 'time', value: v.at, required: true, onchange: set('at') }))],
    every: () => [$('div', { cls: 'two' }, $('input', { cls: 'in', type: 'number', min: 1, value: v.n, 'aria-label': 'How many', onchange: set('n') }), select([['m', 'minutes'], ['h', 'hours']], v.unit, x => { v.unit = x })), $('p', { cls: 'hint' }, 'It really works each time, so 5 minutes is the least. "On change" only wakes it when there is something new.')],
    watch: () => [$('input', { cls: 'in', value: v.what, required: true, placeholder: 'https://… or C:\\folder\\file.xlsx', 'aria-label': 'Page or file', oninput: set('what') }), field('Look every', select([['5m', '5 minutes'], ['15m', '15 minutes'], ['1h', 'hour'], ['6h', '6 hours'], ['24h', 'day']], v.every, x => { v.every = x }), 'Hench does the looking. The bot only wakes up when something changed.')],
    once: () => [$('input', { cls: 'in', type: 'datetime-local', value: v.once, required: true, 'aria-label': 'Date and time', onchange: set('once') })],
    webhook: () => [$('p', { cls: 'hint' }, `Another program on ${host().name} starts it with a web request. You get the address and key after saving.`)],
    text: () => [$('input', { cls: 'in', value: v.text || '', 'aria-label': 'When', oninput: set('text') })],
  }[v.kind]())
  const kinds = [['days', 'Days'], ['every', 'Every'], ['once', 'Once'], ['watch', 'On change'], ['webhook', 'Webhook']]
  if (v.kind === 'text') kinds.push(['text', 'Custom'])
  const e = endRow(() => d, 'Save', r?.id && btn('Delete', async () => { if (await confirmBox('Delete ' + r.name + '?', 'It stops running for good.', 'Delete')) { await api('routine', { id: r.id, do: 'delete' }); d.close() } }, 'bad'))
  const d = dialog('', form('pad', e, async () => {
    if (v.kind === 'days' && !v.days.length) throw new Error('Pick at least one day')
    await api('routine', { id: r?.id, chat: b.id, do: 'save', set: { name: name.value.trim(), do: what.value.trim(), when: writeWhen(v) } })
    d.close(); note('Saved')
  }, $('h2', {}, r?.id ? 'Edit routine' : 'New routine for ' + b.name), field('Name', name), field('Do', what), $('label', { cls: 'f' }, $('span', {}, 'When')), seg(kinds, v.kind, k => { v.kind = k; draw() }), opts,
    r?.when === 'webhook' && hookBox(r), r?.runs?.length > 0 && $('details', { style: 'margin-top:18px' }, $('summary', { style: 'cursor:pointer;font-size:14px;color:var(--dim)' }, 'Last runs'), runsBox(r)), e.row))
  d.style.width = '520px'
  draw(); name.focus()
}
const hookBox = r => {
  const at = `http://127.0.0.1:${st.port}/hook/${r.id}`, cmd = host().os === 'windows' ? `Invoke-RestMethod -Method Post ${at} -Headers @{Authorization='Bearer ${r.key}'} -Body 'anything'` : `curl -X POST ${at} -H 'Authorization: Bearer ${r.key}' -d 'anything'`
  return $('div', { cls: 'bub', style: 'background:none;border:0;padding:0' }, $('div', { cls: 'pre' }, $('pre', { style: 'white-space:pre-wrap' }, cmd), ib('copy', 'Copy', () => copy(cmd), 's')))
}
const KEYPAGE = 'https://github.com/settings/personal-access-tokens/new?name=Hench+updates&description=Lets+Hench+download+its+own+updates&contents=read&expires_in=365'
const gitHubRow = re => ln('GitHub key', st.here.gitKey ? 'Saved on this computer. Only used to download updates' : `The code is private, so GitHub wants proof it's you. Run gh auth login on ${st.here.host ? host().name : 'this computer'}, or paste a key`, !st.here.gitKey && btn('Get one', () => api('open', { text: KEYPAGE }), 'quiet'),
  $('input', { cls: 'in', style: 'width:32%', type: 'password', placeholder: st.here.gitKey ? 'Paste a new one' : 'Paste it here', autocomplete: 'off', 'aria-label': 'GitHub key', onchange: go(async e => { await api('here', { set: { gitKey: e.target.value.trim() } }); note('Saved. Checking…'); try { const r = await api('update', { do: 'check' }); note(r.ready ? ver(r.ready) + ' is ready' : 'It works, and you have the newest version') } finally { await freshHere(); re() } }) }))
const runsBox = r => $('div', {}, r.runs.map(x => $('div', { cls: 'item' }, $('span', { cls: 'x' }, $('b', {}, when(x.t) + (x.state && x.state !== 'ok' ? ' · ' + x.state : '')), x.note && $('small', { title: x.note }, x.note)))), r.skips > 0 && $('p', { cls: 'hint' }, `${r.skips} checks found nothing new.`))
export function routineMenu(b, r, e) {
  const q = e.currentTarget.getBoundingClientRect()
  menu(q.right - 200, q.bottom + 4, [
    ['play', 'Run it now', async () => { await api('routine', { id: r.id, do: 'test' }); note('Started') }],
    [r.paused ? 'play' : 'pause', r.paused ? 'Turn on' : 'Pause', () => api('routine', { id: r.id, do: r.paused ? 'resume' : 'pause' })],
    ['clock', 'Last runs', () => dialog('', $('div', { cls: 'pad', style: 'width:440px' }, $('h2', { style: 'margin-bottom:10px' }, r.name), r.runs?.length ? runsBox(r) : $('p', { cls: 'hint' }, 'It has not run yet.')))],
    ['edit', 'Edit', () => editRoutine(b, r)],
    ['trash', 'Delete', async () => { if (await confirmBox('Delete ' + r.name + '?', 'It stops running for good.', 'Delete')) await api('routine', { id: r.id, do: 'delete' }) }, 'bad'],
  ])
}

// ---- connecting an AI ----
const KINDS = [
  { name: 'Claude CLI', kind: 'claude-cli', cheap: 'haiku', cli: 'claude', sub: 'Claude Code, on the Claude plan you already pay for. No key.', get: 'irm https://claude.ai/install.ps1 | iex', mac: 'curl -fsSL https://claude.ai/install.sh | bash' },
  { name: 'Codex CLI', kind: 'codex-cli', cli: 'codex', sub: 'Codex, on your ChatGPT plan. No key.', get: 'npm install -g @openai/codex' },
  { name: 'Anthropic', kind: 'anthropic', url: 'https://api.anthropic.com/v1', sub: 'API key', keys: 'https://platform.claude.com/settings/keys' },
  { name: 'OpenAI', kind: 'openai', url: 'https://api.openai.com/v1', sub: 'API key', keys: 'https://platform.openai.com/api-keys' },
  { name: 'xAI', kind: 'openai', url: 'https://api.x.ai/v1', sub: 'API key', keys: 'https://console.x.ai' },
  { name: 'Gemini', kind: 'openai', url: 'https://generativelanguage.googleapis.com/v1beta/openai', sub: 'API key', keys: 'https://aistudio.google.com/apikey' },
  { name: 'OpenRouter', kind: 'openai', url: 'https://openrouter.ai/api/v1', sub: 'One key, many models', keys: 'https://openrouter.ai/keys' },
  { name: 'NVIDIA NIM', kind: 'openai', url: 'https://integrate.api.nvidia.com/v1', sub: 'API key', keys: 'https://build.nvidia.com/settings/api-keys' },
  { name: 'Ollama', kind: 'openai', url: 'http://localhost:11434/v1', sub: 'Runs at home, free', local: true },
  { name: 'Something else', kind: 'openai', url: '', sub: 'Any OpenAI-style address' },
]
const test = async p => { note('Asking it to say hi…'); await api('provider', { do: 'test', provider: p }); note('It works') }
export async function connect(k, done) {
  if (k.cli) {
    if (!st.clis[k.cli]) await load() // maybe installed a moment ago
    if (!st.clis[k.cli]) return install(k, done)
    const p = { name: k.name, kind: k.kind, cheap: k.cheap || '', model: k.cli === 'claude' ? 'sonnet' : '' }
    await test(p)
    const id = await api('provider', { do: 'save', provider: p })
    await load(); done?.(id)
    return
  }
  editProvider({ name: k.name === 'Something else' ? '' : k.name, kind: k.kind, url: k.url }, k, done)
}
function install(k, done) {
  const line = t => $('div', { cls: 'rowbox', style: 'margin:8px 0 14px' }, $('code', { cls: 'x' }, t), ib('copy', 'Copy', () => copy(t), 's'))
  const d = dialog('', $('div', { cls: 'pad', style: 'width:480px' }, $('h2', {}, `${k.name} isn't on ${host().name} yet`), $('p', { cls: 'hint', style: 'margin:14px 0 0' }, `1. Open ${host().os === 'windows' ? 'PowerShell' : 'Terminal'}${st.me ? ' on ' + host().name : ''} and paste this:`), line(host().os !== 'windows' && k.mac || k.get), $('p', { cls: 'hint' }, '2. Run it once and sign in:'), line(k.cli),
    $('div', { cls: 'end' }, btn('Cancel', () => d.close(), 'quiet'), btn('Check again', async () => { await load(); if (!st.clis[k.cli]) return note(`Still not there. If you just installed it, quit Hench on ${host().name} and open it again.`); d.close(); await connect(k, done) }, 'go'))))
}
function editProvider(p, k = {}, done) {
  const cli = p.kind.endsWith('-cli'), v = x => $('input', { cls: 'in', value: p[x] || '', autocomplete: 'off', spellcheck: false }), name = v('name'), url = v('url'), key = $('input', { cls: 'in', type: 'password', value: p.key || '', autocomplete: 'off', placeholder: k.local ? 'Not needed' : '' })
  const list = $('datalist', { id: 'models' }), claude = p.kind === 'claude-cli', pick = (x, none) => select([['', none], ...CLAUDE], p[x] || '', () => {}), model = claude ? pick('model', 'Whatever Claude picks') : v('model'), cheap = claude ? pick('cheap', 'Same as above') : v('cheap'), image = v('image'), e = endRow(() => d, 'Save', [p.id && btn('Remove', async () => { if (await confirmBox('Remove ' + p.name + '?', 'Bots that use it fall back to the default.', 'Remove')) { await api('provider', { do: 'delete', provider: { id: p.id } }); await load(); d.close(); done?.() } }, 'bad'), btn('Test it', () => test(read()))])
  for (const i of [model, cheap, image]) i.setAttribute('list', 'models')
  const read = () => ({ id: p.id, kind: p.kind, name: name.value.trim() || p.name || 'AI', url: url.value.trim().replace(/\/+$/, ''), key: key.value.trim(), model: model.value.trim(), cheap: cheap.value.trim(), image: image.value.trim() })
  const models = async () => { try { const l = await api('provider', { do: 'models', provider: read() }) || []; list.replaceChildren(...l.map(m => $('option', { value: m }))); hint.textContent = l.length ? `${l.length} models found. Click the box to pick one.` : '' } catch (x) { hint.textContent = "Couldn't list models: " + x.message } }
  const hint = $('small', { cls: 'hint' })
  key.addEventListener('change', models)
  const d = dialog('', form('pad', e, async () => {
    const n = read()
    if (!cli && !n.model) throw new Error('Pick a model')
    const id = await api('provider', { do: 'save', provider: n })
    await load(); d.close(); done?.(id)
  }, $('h2', {}, p.id ? p.name : 'Connect ' + (k.name === 'Something else' ? 'an AI' : p.name)), field('Name', name),
    !cli && field('Address', url), !cli && field('Key', key), !cli && $('small', { cls: 'hint' }, `Stays on ${host().name}, locked with ${safe()}. `, k.keys && $('a', { href: k.keys, style: 'color:inherit', onclick: go(ev => { ev.preventDefault(); return api('open', { text: k.keys }) }) }, 'Get a key')),
    list, field('Model', model, claude ? 'Each bot can use its own. Smaller ones use up your plan slower.' : cli ? 'Empty uses whatever Codex is set to.' : ''), hint,
    $('div', { cls: 'two' }, field('Cheap model', cheap, 'Writes the chat summaries that keep long chats small, and checks risky steps with full autonomy.'), !cli && p.kind === 'openai' && field('Image model', image, 'Optional. Lets bots make pictures.')),
    e.row))
  d.style.width = '520px'
  if (!claude && (p.id || k.local)) models()
  ;(cli ? model : k.url === '' ? name : k.local ? model : key).focus()
}
const kindGrid = done => $('div', { cls: 'cast' }, KINDS.filter(k => !k.cli || !st.config.providers.some(p => p.kind === k.kind)).map(k => $('button', { type: 'button', cls: k.cli === 'claude' ? 'star' : '', onclick: go(() => connect(k, done)) }, k.cli === 'claude' && icon('star'), $('span', {}, $('b', { style: 'margin:0' }, k.name), $('small', {}, k.cli ? (st.clis[k.cli] ? `Found on ${host().name}. ` : `Not on ${host().name} yet, click for how. `) + k.sub : k.sub)))))

// ---- first run ----
// Guv walks out alone, asks who you are and calls the others in. What you say eats your time decides who gets hired.
const EATS = [['School', 6], ['Code', 2], ['Making things', 7], ['Writing', 3], ['Money', 5], ['A messy computer', 4], ['Looking things up', 1]]
export const start = () => new Promise(finish => {
  const calm = matchMedia('(prefers-reduced-motion: reduce)').matches, later = (ms, f) => setTimeout(f, calm ? 0 : ms)
  const line = $('p', { cls: 'line', 'aria-hidden': 'true' }), heard = $('p', { cls: 'heard', role: 'status' }), gang = $('div', { cls: 'gang' }), under = $('div', { cls: 'floor' }), sky = $('div', { cls: 'sky' }, snow()), stage = $('div', { cls: 'stage' }, sky, $('div', { cls: 'talk' }, line), gang), wrap = $('div', { cls: 'start' }, stage, heard, under)
  const on = new Set(), eats = new Set(), faces = CREW.map(c => avatar(c.avatar)), stands = CREW.map((c, i) => $('button', { cls: 'one', type: 'button', disabled: true, onclick: () => i && pick(i), onmouseenter: () => ready && i && speak(c.blurb, i) }, faces[i], $('b', {}, c.name)))
  let typing, name = st.config.user || '', ready = false, go2
  const speak = (text, i = 0) => {
    clearInterval(typing)
    faces.forEach(f => f.classList.remove('talking'))
    heard.textContent = CREW[i].name + ': ' + text
    line.style.setProperty('--who', i)
    stands.forEach((s, k) => s.classList.toggle('says', k === i))
    if (calm) { line.textContent = text; return }
    let n = 0
    faces[i].classList.add('talking')
    typing = setInterval(() => { line.textContent = text.slice(0, ++n); if (n % 5 === 1) play('talk', i); if (n >= text.length) { clearInterval(typing); faces[i].classList.remove('talking') } }, 22)
  }
  const show2 = (...kids) => { under.replaceChildren(...kids.filter(Boolean)); under.classList.remove('up'); void under.offsetWidth; under.classList.add('up') }
  // Whoever stays walks from where they stood to where they end up, instead of jumping there.
  const ease = 'cubic-bezier(.6, 0, .2, 1)', mid = r => r.x + r.width / 2
  const glide = change => {
    const old = faces.filter(f => f.isConnected).map(f => [f, f.getBoundingClientRect()])
    change()
    if (!calm) for (const [f, a] of old) { const b = f.getBoundingClientRect(); f.animate({ transform: [`translateX(${mid(a) - mid(b)}px) scale(${a.width / b.width})`, 'none'] }, { duration: 800, easing: ease }); f.nextSibling.animate({ transform: [`translateX(${mid(a) - mid(b)}px)`, 'none'] }, { duration: 800, easing: ease }) }
  }
  // The app is ready underneath. The hill slides up into its place and everyone walks to their own spot on it.
  const arrive = () => {
    const end = () => { wrap.remove(); document.body.classList.remove('arriving') }, rail = document.querySelector('.rail'), up = rail.getBoundingClientRect().bottom - stage.getBoundingClientRect().bottom, time = { duration: 1300, easing: ease, fill: 'both' }
    if (calm) return end()
    wrap.classList.add('leave')
    play('move')
    const walks = faces.filter(f => f.isConnected).map((f, i) => {
      const to = rail.querySelector(`[data-id="${st.bots.find(b => b.name === f.nextSibling.textContent)?.id}"] canvas`)?.getBoundingClientRect(), a = f.getBoundingClientRect(), c = f.querySelector('canvas').getBoundingClientRect(), k = to ? to.width / c.width : 1
      return f.animate({ transformOrigin: ['0 0', '0 0'], transform: ['none', to ? `translate(${to.x - a.x - (c.x - a.x) * k}px, ${to.y - a.y - (c.y - a.y) * k - up}px) scale(${k})` : 'none'] }, { ...time, delay: i * 40 })
    })
    stage.animate({ transform: ['none', `translateY(${up}px)`] }, time)
    sky.animate([{ opacity: 1 }, { opacity: 1, offset: .96 }, { opacity: 0 }], time) // only once both hills line up
    for (const e of document.querySelectorAll('main, .booth, .tile > b, .spot, .sec')) e.animate({ opacity: [0, 1] }, { duration: 500, delay: 850, fill: 'backwards' })
    walks.at(-1).finished.then(end, end)
  }
  const pick = i => { on.has(i) ? on.delete(i) : on.add(i); play(on.has(i) ? 'hire' : 'drop', i); stands[i].classList.toggle('hired', on.has(i)); if (on.has(i)) move(faces[i], 'poke'); go2.textContent = on.size ? `Hire ${on.size === 1 ? CREW[[...on][0]].name : 'these ' + on.size}` : 'Just Guv for now' }

  const one = () => {
    const box = $('input', { cls: 'name', value: name, placeholder: 'Your name', maxLength: 40, 'aria-label': 'Your name', autocomplete: 'off', spellcheck: false })
    show2($('form', { onsubmit: go(async e => { e.preventDefault(); name = box.value.trim(); await api('config', { set: { user: name } }); st.config.user = name; two() }) }, box, $('button', { cls: 'btn go' }, "That's me")),
      $('button', { cls: 'other', type: 'button', onclick: go(joinHost) }, 'My bots already live on another computer'))
    box.focus()
    speak("Oh good, you're here. I'm Guv, I run the crew. What do we call you?")
  }
  const two = () => {
    later(400, () => play('walk', 6))
    speak(name ? `${name}. Good name for a boss. Everyone, get out here, ${name} is hiring.` : 'Keeping it secret? Boss it is. Everyone, get out here.')
    show2()
    later(500, () => glide(() => stands.forEach((s, i) => { if (i) { s.style.animationDelay = i * 130 + 'ms'; s.classList.add('walks'); gang.append(s); later(i * 130 + 420, () => play('come', i)) } })))
    later(3700, () => {
      ready = true
      stands.forEach((s, i) => { s.disabled = !i; s.classList.remove('walks') })
      stands[0].classList.add('hired')
      go2 = $('button', { cls: 'btn go', type: 'button', onclick: go(three) }, 'Just Guv for now')
      show2($('div', { cls: 'eats' }, EATS.map(([t, i]) => $('button', { type: 'button', 'aria-pressed': 'false', onclick: e => { const x = e.currentTarget, yes = !eats.has(t); yes ? eats.add(t) : eats.delete(t); x.classList.toggle('on', yes); x.setAttribute('aria-pressed', String(yes)); if (yes !== on.has(i)) pick(i); if (yes) speak(CREW[i].blurb, i) } }, t))),
        go2, $('p', { cls: 'hint' }, 'Or click whoever you like. You can hire and fire later.'))
      speak(`So${name ? ', ' + name : ''}. What eats most of your time?`)
    })
  }
  const three = async () => {
    ready = false
    stands.forEach(s => { s.disabled = true })
    const out = stands.filter((s, i) => i && !on.has(i)), at = out.map(s => s.offsetLeft)
    glide(() => out.forEach((s, i) => { s.style.left = at[i] + 'px'; s.classList.add('leaves') }))
    if (out.length) play('leave')
    later(900, () => out.forEach(s => s.remove()))
    for (const i of [0, ...[...on].sort()]) { const { name, role, about, avatar } = CREW[i]; if (!st.bots.some(b => b.name === name)) await api('bot', { set: { name, role, about, avatar } }) }
    if (eats.size) { localStorage.eats = [...eats].join('|'); await api('fact', { do: 'save', text: `${name || 'The user'} says these eat most of their time: ${[...eats].join(', ').toLowerCase()}.`, chat: '', on: true }) }
    const got = KINDS.find(k => k.cli && st.clis[k.cli]), plan = got?.cli === 'codex' ? 'ChatGPT' : 'Claude', all = () => show2(kindGrid(done), btn('Later', done, 'quiet'))
    if (st.config.providers.length) return done()
    if (!got) { speak('Last thing. We need something to think with. Claude and ChatGPT plans both work.'); return all() }
    speak(`Last thing. I found ${plan} on ${host().name}. Shall we think with that?`)
    show2(btn('Use ' + plan, () => connect(got, done), 'go'), $('div', { cls: 'more' }, btn('Something else', all, 'quiet'), btn('Later', done, 'quiet')))
  }
  const done = async () => {
    speak(name ? `That's everything. After you, ${name}.` : "That's everything. After you, boss.")
    show2()
    faces.forEach(f => f.isConnected && move(f, 'poke'))
    await api('config', { set: { ready: true } })
    await load()
    later(1700, () => { document.body.classList.add('arriving'); finish(arrive) })
  }
  const hush = () => ib(localStorage.sound === 'off' ? 'silent' : 'sound', localStorage.sound === 'off' ? 'Turn sounds on' : 'Turn sounds off', e => { localStorage.sound = localStorage.sound === 'off' ? '' : 'off'; e.currentTarget.replaceWith(hush()) }, 'hush')
  wrap.append(hush())
  document.body.append(wrap)
  hill(sky, 48)
  gang.append(stands[0])
  stands[0].classList.add('walks')
  play('walk')
  later(1150, () => { stands[0].classList.remove('walks'); move(faces[0], 'wave'); one() })
})

// ---- linking computers ----
const here = async set => { await api('here', { set }); await load(); redraw() }
const STEPS = 'Put both computers on the same Tailscale or NordVPN Meshnet. One of the two is enough, and they can clash when both are on.'
// Says which of the two is on here, and where to find each one's own switch.
function network() {
  const win = st.here.os === 'windows', box = bx(ln('Tailscale', 'Checking…'), ln('NordVPN Meshnet', 'Checking…'))
  const row = (name, addrs, where) => ln(name, addrs.length ? 'On. This computer is ' + addrs.join(', ') : 'Off, or not installed. ' + where, addrs.length > 0 && btn('Copy address', async () => { await navigator.clipboard.writeText(addrs[0]); note('Copied') }))
  api('mesh', {}).then(r => box.replaceChildren(row('Tailscale', r.tailscale, win ? 'Its icon sits by the clock, bottom right.' : 'Its icon sits in the menu bar, top right.'), row('NordVPN Meshnet', r.meshnet, 'Open NordVPN and pick Meshnet on the left.'))).catch(() => {})
  return gr('Network', null, box)
}
async function showCode(done) {
  const box = $('div'), d = dialog('', $('div', { cls: 'pad', style: 'width:460px' }, $('h2', {}, 'Link a computer'), box)), had = st.computers.length
  const draw = async () => {
    const r = await api('code', {})
    box.replaceChildren(...!r.addrs.length ? [$('p', { cls: 'hint' }, STEPS), $('p', { cls: 'hint' }, `Neither is on at ${host().name} right now. Turn one on, then try again.`), $('div', { cls: 'end' }, btn('Close', () => d.close(), 'quiet'), btn('Try again', draw, 'go'))]
      : [$('p', { cls: 'hint' }, 'On the other computer, open Hench and pick "My bots live on another computer". It\'s also in Settings, Devices. Then type this:'),
        $('div', { cls: 'code' }, $('small', {}, 'Address'), ...r.addrs.map(a => $('b', {}, a)), $('small', {}, 'Code'), $('b', { cls: 'big' }, r.code)),
        $('p', { cls: 'hint' }, 'Works once, for ten minutes. On Meshnet, let that computer access this one remotely. If a firewall asks about Hench, allow it.'), $('div', { cls: 'end' }, btn('New code', draw, 'quiet'), btn('Close', () => d.close()))])
  }
  const fresh = () => { if (st.computers.length > had) { const c = st.computers.at(-1); d.close(); note(c.name + ' is linked') } }
  document.addEventListener('fresh', fresh)
  d.addEventListener('close', () => { document.removeEventListener('fresh', fresh); done?.() })
  await draw()
}
// A phone comes in with a picture for its camera. Tailscale carries it, and wants a click on its own page the first time.
async function addPhone(done) {
  const box = $('div'), d = dialog('', $('div', { cls: 'pad', style: 'width:460px' }, $('h2', {}, 'Add a phone'), box)), had = st.phones.length
  const end = (...b) => $('div', { cls: 'end' }, btn('Close', () => d.close(), 'quiet'), b)
  const draw = async () => {
    box.replaceChildren($('p', { cls: 'hint', role: 'status' }, 'Asking Tailscale for an address. Takes a few seconds.'))
    let r
    try { r = await api('phone', { do: 'add' }) } catch (x) { return box.replaceChildren($('p', { cls: 'hint', role: 'alert' }, x.message + '.'), end(btn('Try again', draw, 'go'))) }
    if (r.visit) return box.replaceChildren($('p', { cls: 'hint' }, `Tailscale wants your OK once, so ${host().name} may have an address for your phone. It stays private to your own devices. Allow it on its page, then come back.`),
      end(btn('Try again', draw), btn('Open the page', () => api('open', { text: r.visit }), 'go')))
    const m = qr(r.url), n = m.length + 8, path = m.flatMap((row, y) => row.map((on, x) => on ? `M${x + 4} ${y + 4}h1v1h-1z` : '')).join(''), pic = document.createElementNS('http://www.w3.org/2000/svg', 'svg'), p = document.createElementNS('http://www.w3.org/2000/svg', 'path')
    pic.setAttribute('viewBox', `0 0 ${n} ${n}`); pic.setAttribute('class', 'qr'); pic.setAttribute('role', 'img'); pic.setAttribute('aria-label', 'Code for the camera of your phone'); pic.setAttribute('shape-rendering', 'crispEdges'); p.setAttribute('d', path); pic.append(p)
    box.replaceChildren($('ol', { cls: 'how' }, $('li', {}, 'On your phone, get the Tailscale app, sign in with the same account and switch it on.'), $('li', {}, 'Point its camera at this and open the link.')), pic,
      $('p', { cls: 'hint', style: 'text-align:center' }, 'If it asks for a code: ', $('b', { cls: 'mono' }, r.code)), $('p', { cls: 'hint' }, 'Works for one phone, for 20 minutes.'), end())
  }
  const fresh = () => { if (st.phones.length > had) { d.close(); note(st.phones.at(-1).name + ' is in') } }
  document.addEventListener('fresh', fresh)
  d.addEventListener('close', () => { document.removeEventListener('fresh', fresh); done?.() })
  await draw()
}
async function joinHost() {
  const addr = $('input', { cls: 'in', required: true, placeholder: '100.101.102.103', autocomplete: 'off', spellcheck: false }), code = $('input', { cls: 'in mono', required: true, placeholder: 'ABCD-EFGH', autocomplete: 'off', spellcheck: false, maxLength: 9, style: 'text-transform:uppercase;letter-spacing:.08em' })
  const bring = st.bots.length > 0 && $('input', { type: 'checkbox', checked: true }), near = $('div', { cls: 'near' }), e = endRow(() => d, 'Connect')
  const d = dialog('', form('pad', e, async () => {
    note('Connecting…')
    const r = await api('join', { text: addr.value, id: code.value, on: !!bring?.checked })
    if (r.note) await confirmBox('Linked', r.note, 'OK', false)
    location.reload()
  }, $('h2', {}, 'Connect to your main computer'), $('p', { cls: 'hint' }, STEPS + ' Then, over there: Settings, Devices, Get a code.'), near, field('Address', addr), field('Code', code),
    bring && $('label', { cls: 'bring' }, bring, $('span', {}, `Bring my ${st.bots.length === 1 ? 'bot' : st.bots.length + ' bots'} along`, $('small', {}, 'With chats, memory, routines and files. Keys and passwords stay here, and nothing here gets deleted.'))), e.row))
  d.style.width = '480px'
  addr.focus()
  const found = await api('find', {}).catch(() => [])
  if (!found.length || !d.open) return
  near.replaceChildren(...found.map(f => $('button', { type: 'button', cls: 'ln', onclick: () => { addr.value = f.addr; code.focus() } }, $('span', { cls: 'pc' }, icon('mini')), $('span', { cls: 'x' }, $('b', {}, f.name), $('small', {}, 'Waiting for a computer at ' + f.addr)))))
  if (!addr.value) { addr.value = found[0].addr; code.focus() }
}

// ---- settings ----
const cfg = async set => { await api('config', { set }); await load(); redraw() }
const local = (k, on) => { localStorage[k] = on ? '1' : ''; redraw() }
const keyTile = k => { const t = $('span', { cls: 'tileof' }, k.label.slice(0, 1).toUpperCase()); if (k.site) t.append($('img', { alt: '', src: '/api/icon?d=' + encodeURIComponent(k.site), onerror: e => e.target.remove() })); return t }
const since = t => { const d = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(t).setHours(0, 0, 0, 0)) / 864e5); return d < 1 ? 'today' : d === 1 ? 'yesterday' : d < 30 ? d + ' days ago' : new Date(t).toLocaleDateString([], { day: 'numeric', month: 'short', year: 'numeric' }) }
function vaultItem(k, done) {
  const n = $('input', { cls: 'in', value: k?.label || '', required: true, maxLength: 60, placeholder: 'GitHub' }), u = $('input', { cls: 'in', value: k?.user || '', maxLength: 120, autocomplete: 'off', spellcheck: false, placeholder: 'Optional' }), w = $('input', { cls: 'in', value: k?.site || '', maxLength: 200, spellcheck: false, placeholder: 'Optional, like github.com' })
  const v = $('input', { cls: 'in', type: 'password', required: !k, autocomplete: 'new-password', spellcheck: false, placeholder: k ? 'Leave empty to keep the one you have' : '' })
  const eye = ib('eye', 'Show what you typed', () => { v.type = v.type === 'password' ? 'text' : 'password'; eye.classList.toggle('on', v.type === 'text') }, 's')
  const e = endRow(() => d, k ? 'Save' : 'Add', k && btn('Delete', async () => { if (await confirmBox('Delete ' + k.label + '?', 'Bots that use it stop working until you add it again.', 'Delete')) { await api('vault', { id: k.id, do: 'delete' }); await load(); d.close(); done() } }, 'bad'))
  const d = dialog('', form('pad', e, async () => { await api('vault', { id: k?.id || '', text: v.value, set: { label: n.value.trim(), user: u.value.trim(), site: w.value.trim() } }); await load(); d.close(); done(); note(k ? 'Saved' : 'Locked away. Your bots can use it now') },
    $('h2', {}, k ? k.label : 'Add to the vault'), field('What is it for?', n), field('Username or email', u), field(k ? 'New password or key' : 'Password or key', $('div', { cls: 'eyed' }, v, eye)), field('Website', w), e.row))
  d.style.width = '460px'
}
// What another AI remembers, for one bot or for all of them. None of them has a way in, so the user carries it over: a message there, the answer here.
export function bringMemory(b, then) {
  const ask = b ? `Write down everything in your memory, older months too, so I can move it to another app. Give me two lists, one thing per line, nothing else. First the line RULES, then how you work: your job, how you talk, what you always or never do. Then the line FACTS, then all you know about me, my projects and my people, with dates where they matter. No passwords or keys. If that's too long for one message, send it as a file called memory.md.`
    : 'List everything you remember about me as plain facts, one per line, no headings. Include my preferences, projects, people and how I like answers.'
  const box = $('textarea', { cls: 'in', rows: 8, placeholder: 'Paste its answer here', 'aria-label': 'Its answer', oninput: () => { yes.disabled = !box.value.trim() } })
  const file = btn('Or pick the file it sent', async () => { const fs = await pickFile('.md,.txt,.markdown,text/*', true); if (!fs.length) return; box.value = [box.value.trim(), ...await Promise.all(fs.map(f => f.text()))].filter(Boolean).join('\n'); box.dispatchEvent(new Event('input')) }, 'quiet')
  const e = endRow(() => d, 'Add to memory', file), yes = e.row.querySelector('.go')
  const d = dialog('', form('pad', e, async () => {
    const n = await api('fact', { do: 'import', text: box.value, chat: b?.id || '' })
    if (!n.facts && !n.rules) throw new Error('Nothing new in there.')
    await load(); d.close(); then()
    note([n.facts && n.facts + (n.facts === 1 ? ' fact' : ' facts'), n.rules && n.rules + (n.rules === 1 ? ' rule' : ' rules')].filter(Boolean).join(' and ') + ' added' + (n.left ? `. ${n.left} more didn't fit` : ''))
  }, $('h2', {}, b ? `Bring a memory to ${b.name}` : 'Bring your memory along'), $('p', { cls: 'hint', style: 'margin:12px 0 8px' }, b ? 'Send this to the bot it comes from, in its own chat:' : 'Send this to the other AI:'),
    $('div', { cls: 'rowbox', style: 'margin-bottom:12px' }, $('span', { cls: 'x', style: 'font-size:14px' }, ask), ib('copy', 'Copy', () => copy(ask), 's')), box,
    b && $('p', { cls: 'hint', style: 'margin-top:8px' }, `Its rules go into ${b.name}'s instructions, the rest is what ${b.name} knows. Only ${b.name} gets it.`), e.row))
  d.style.width = '560px'
  yes.disabled = true
}

const KEYS = [['Ctrl+K', 'Search everything'], ['Ctrl+F', 'Find in this chat'], ['Ctrl+N', 'New bot'], ['Ctrl+Shift+N', 'New group chat'], ['Ctrl+Shift+M', 'Connect apps'], ['Ctrl+1 to 9', 'Jump to a bot'], ['Alt+← / Alt+→', 'Previous or next bot'], ['Ctrl+[ / Ctrl+]', 'Back or forward'], ['Ctrl+I', 'Jump to the message box'], ['Ctrl+L', 'Quote the selected text'], ['Ctrl+Shift+,', 'Bot setup'], ['Ctrl+,', 'Settings'], ['Ctrl+/', 'This list'], ['Shift+Enter', 'New line'], ['Esc', 'Stop the bot'], ['↑ in an empty box', 'Bring back your last message'], ['Ctrl and + or −', 'Bigger or smaller']]
// macOS's own two switches, for a bot's card and for Settings, Permissions. left: the ones that are still off.
const macRow = (id, name, on, first, k, title, pane) => ln(title, on ? '' : `Switch on Hench under ${pane}`, on ? allOn() : btn('Open', async () => { await api('screens', { id, do: 'allow', text: k }); if (id !== st.me) note('Opened on ' + name) }, first ? 'go' : ''))
export const macRows = (id, name, left) => [['hands', 'Click and type in apps', 'Accessibility'], ['eyes', 'Look at the screen', 'Screen & System Audio Recording']].map(([k, ...t]) => macRow(id, name, !left.includes(k), left[0] === k, k, ...t))
// How much bots do before they ask. The Go side is permit in tools.go.
export const LEVELS = [
  ['Careful', 'Asks before sending, deleting for good, risky commands and buying'],
  ['Relaxed', 'Sends by itself. Asks before deleting for good, risky commands and buying'],
  ['Full', 'Just does it, sending too. A small AI stops what could wreck your files or your computer. You only get asked before buying, wiping a drive or letting someone into your computer'],
]
export const sureFree = who => confirmBox('Full autonomy?', `Then ${who} can send, delete for good and run risky commands without asking you. A small AI looks at the deleting and the risky commands first and stops what could do real harm. Nothing checks what gets sent. It can miss something, and some things can't be undone.`, 'Turn on', false)
const allOn = () => $('span', { cls: 'yes' }, icon('check'), 'On')
const macSays = {} // what each Mac said last, so nothing jumps when the page is drawn again. Words instead of its switches when it's off or something went wrong
function macs() {
  const l = st.computers.filter(c => c.os === 'darwin')
  if (!l.length || st.config.screen === 'off') return
  return gr(l.length > 1 ? 'What macOS allows on your Macs' : 'What macOS allows', null, l.map(c => {
    const box = $('div', { cls: 'bx' }), draw = () => { const v = macSays[c.id], left = v?.trim ? null : v && ['hands', 'eyes'].filter(k => !v[k]); box.replaceChildren(...[l.length > 1 && $('div', { cls: 'ln' }, $('span', { cls: 'pc' }, icon(c.kind || 'desktop')), $('span', { cls: 'x' }, $('b', {}, c.name), !left?.length && $('small', {}, left ? 'Bots can use the apps on it' : v || 'Checking…')), left?.length === 0 && allOn()), left?.length ? macRows(c.id, c.name, left) : l.length < 2 && ln(c.name, left ? 'Bots can use the apps on it' : v || 'Checking…', left && allOn())].flat().filter(Boolean)) }
    const look = async () => {
      const on = st.computers.find(x => x.id === c.id)?.online // it can come and go while this is open
      macSays[c.id] = on ? await api('screens', { id: c.id }).catch(e => e.message) : 'Not connected right now'
      const v = macSays[c.id]
      if (box.isConnected) { draw(); if (!(v.hands && v.eyes)) setTimeout(() => box.isConnected && look(), 2500) }
    }
    draw(); setTimeout(look)
    return box
  }), $('p', { cls: 'hint' }, 'macOS asks you, and only you can flip these. Press Open System Settings in its popup. Once they\'re on they stay on, also after an update.'))
}
export const CAPS = [[100000, 'Low'], [400000, 'Normal'], [1500000, 'High'], [0, 'No limit']]
const TABS = {
  general: ['gear', 'General', (re, ready = st.here.update || st.next?.ready) => [
    gr('You', null, bx(
      ln('Your name', 'Only your bots see it', $('input', { cls: 'in', value: st.config.user, maxLength: 40, 'aria-label': 'Your name', placeholder: 'What bots call you', onchange: go(e => cfg({ user: e.target.value.trim() })) })))),
    gr('Appearance', null, bx(
      ln('Theme', '', sel('Theme', [['dark', 'Dark'], ['light', 'Light'], ['system', 'Follow system']], st.config.theme || 'dark', v => cfg({ theme: v }))),
      ln('Accent', '', sel('Accent', [['', 'Bot colour'], ['plain', 'Black and white']], st.config.accent === 'plain' ? 'plain' : '', v => cfg({ accent: v }))))),
    gr('Input', null, bx(
      ln('Check spelling while typing', '', sw('Check spelling', !localStorage.nospell, on => local('nospell', !on))),
      !st.here.phone && ln('Send message with Ctrl+Enter', 'Enter alone then makes a new line', sw('Send with Ctrl+Enter', localStorage.ctrlSend, on => local('ctrlSend', on))),
      !st.here.phone && ln('Keyboard shortcuts', '', btn('Show', () => settings('keys'))))),
    gr('Sounds', null, bx(
      ln('Volume', st.here.phone ? 'On this phone, while Hench is open.' : 'On this computer. Never loud.', sel('Volume', [['off', 'Off'], ['quiet', 'Quiet'], ['', 'Normal']], localStorage.sound || '', v => { localStorage.sound = v; play('done') })),
      ln('When a bot finishes', "Not for quick answers you're already looking at", sw('Sound when a bot finishes', !localStorage.noDoneSound, on => { local('noDoneSound', !on); if (on) play('done') })),
      ln('When a bot needs you', 'A question, or something to say yes to', sw('Sound when a bot needs you', !localStorage.noAskSound, on => { local('noAskSound', !on); if (on) play('ask') })))),
    st.here.phone && gr('This phone', null, bx(
      canRing() ? ln('Notifications here', rings() ? "Also with the phone locked, unless you're at a computer with Hench open" : 'So you hear from us with the phone locked', sw('Notifications here', rings(), async on => { on ? await ringOn() : await ringOff(); re() }))
        : ln('Notifications here', !st.here.pushKey ? `${host().name} couldn't open its key for them. Start Hench there again.` : 'Only from the icon on your home screen. In your browser: Share, Add to Home Screen'),
      rings() && ln('Try it', 'Press it, then lock your phone. It comes after five seconds.', btn('Send one', () => { note('Lock it now'); return api('phone', { do: 'test', n: 5 }) })))),
    gr('System', null, bx(
      ln('Notifications', (st.here.phone ? 'On all your devices. ' : '') + "When a bot finishes or needs you, unless you're looking at that chat", sw('Notifications', st.config.notify, v => cfg({ notify: v }))),
      !st.here.phone && ln(st.here.os === 'windows' ? 'Start with Windows' : 'Open at login', st.here.host ? 'So your bots can reach this computer without the window open' : 'So routines run without the window open', sw('Open at login', st.here.autostart, v => here({ autostart: v }))))),
    gr('Application', null, bx(
      ln('Version ' + ver(st.here.version), ready ? ver(behind()) + ' is ready' : /key/.test(st.here.updateErr) ? `GitHub won't let ${st.here.host ? host().name : 'this computer'} in yet` : st.here.updateErr ? 'Last check: ' + st.here.updateErr : 'You get asked before a new one is installed', (ready || !st.here.phone) && btn(ready ? 'Install' : 'Check now', async e => { const b = e.currentTarget; b.disabled = true; try { if (ready) await updateNow(); else { b.textContent = 'Checking…'; const r = await api('update', { do: 'check' }); note(r.ready ? ver(r.ready) + ' is ready' : 'You have the newest version') } } finally { await freshHere().catch(() => {}); re() } }, ready ? 'go' : '')), (st.here.gitKey || /key/.test(st.here.updateErr)) && gitHubRow(re),
      st.here.hostVersion && !st.here.phone && ln(host().name + ' has version ' + ver(st.here.hostVersion), 'Install updates all your computers'),
      st.config.beta && ln('Beta versions', st.config.beta === 'on' ? `From your private GitHub, for ${st.computers.length > 1 ? 'all your computers' : 'this computer'}. Switch it off and you stay on this one until the finished one is out.` : 'Off. You only get finished versions.', sw('Beta versions', st.config.beta === 'on', async v => { await cfg({ beta: v ? 'on' : 'off' }); re() })),
      ln("Tell me what's new", 'After an update worth talking about, every few days at most', btn('Show the last one', () => tellNews(), 'quiet'), sw("Tell me what's new", !localStorage.noNews, on => local('noNews', !on))),
      !st.here.phone && ln('Quit', st.here.host ? `Only on ${mine().name}. Your bots keep going on ${host().name}.` : 'Closing the window keeps routines running. Quitting stops them.', btn('Quit Hench', async () => { if (await confirmBox('Quit Hench?', st.here.host ? 'Bots can\'t reach this computer until you open it again.' : 'Routines stop until you open it again.', 'Quit')) await api('quit', {}) }, 'bad'))))]],
  devices: ['desktop', 'Devices', re => {
    const me = mine(), others = st.computers.filter(c => c.id !== st.me), row = c => $('div', { cls: 'ln' }, $('span', { cls: 'pc' }, icon(c.kind || 'desktop'), $('i', { cls: c.online ? '' : 'off' })), $('span', { cls: 'x' }, $('b', {}, c.name), $('small', {}, c.host ? 'Runs your bots and talks to the AI' : c.online ? 'Connected, bots can use it' : 'Last seen ' + when(c.seen))),
      !c.host && !st.here.host && ib('x', 'Remove ' + c.name, async () => { if (await confirmBox('Remove ' + c.name + '?', 'It gets cut off right away and needs a new code to come back.', 'Remove')) { await api('drop', { id: c.id }); await load(); redraw(); re() } }, 's'))
    const phones = st.phones.map(p => $('div', { cls: 'ln' }, $('span', { cls: 'pc' }, icon('phone')), $('span', { cls: 'x' }, $('b', {}, p.name), $('small', {}, 'phone:' + p.id === st.me ? 'This one' : (p.push ? 'Gets notifications' : 'Notifications are off on it') + '. Last here ' + when(p.seen))),
      (!st.here.phone || 'phone:' + p.id === st.me) && ib('x', 'Remove ' + p.name, async () => { if (await confirmBox('Remove ' + p.name + '?', 'It gets cut off right away and needs a new code to come back.', 'Remove')) { await api('phone', { do: 'drop', id: p.id }); if (st.here.phone) return location.replace('/phone'); await load(); redraw(); re() } }, 's')))
    if (st.here.phone) return [gr('Your phones', null, bx(phones)), gr('Your computers', null, bx(st.computers.map(row))), $('p', { cls: 'hint' }, `Everything happens on ${host().name}. Add phones and computers there.`)]
    return [
      gr('This computer', null, bx(
        $('div', { cls: 'ln' }, $('span', { cls: 'pc' }, icon(me.kind || 'desktop')), $('span', { cls: 'x' }, $('b', {}, me.name), $('small', {}, st.here.host ? 'Connected to ' + host().name : others.length ? 'Runs your bots and talks to the AI' : 'Your bots live here')), btn('Rename', async () => { await renamePC(); re() })),
        ln('Icon', '', sel('Icon', [['mini', 'Mini'], ['laptop', 'Laptop'], ['desktop', 'Desktop']], me.kind || 'desktop', async v => { await here({ kind: v }); re() })),
        st.here.host && ln('Bots can use this computer', 'Files and commands here, with the same OK cards as always', sw('Bots can use this computer', !st.here.noBots, v => here({ noBots: !v }))),
        st.here.host && ln('Connection', st.here.hostVersion && st.here.hostVersion !== st.here.version ? `${host().name} has version ${ver(st.here.hostVersion)}, this one has ${ver(st.here.version)}. Update both.` : 'Over Tailscale or Meshnet, encrypted', btn('Disconnect', async () => { if (await confirmBox('Disconnect from ' + host().name + '?', 'This computer goes back to its own bots. Nothing on ' + host().name + ' changes.', 'Disconnect')) { await api('leave', {}); location.reload() } }, 'bad')))),
      network(),
      others.length > 0 && gr('Your other computers', null, bx(others.map(row))),
      gr('Phones', null, bx(phones, ln('Add a phone', 'The same Hench, on your home screen. Needs Tailscale.', btn('Add', () => addPhone(re))))),
      !st.here.host && gr('Link', null, bx(
        ln('Add a computer', `Its Hench window shows these bots, and they can work on it too. ${me.name} stays the brain.`, btn('Get a code', () => showCode(re), others.length ? '' : 'go')),
        !others.length && ln('Connect to a main computer', 'For when the bots live somewhere else, like a Mac mini that is always on.', btn('Connect', joinHost)))),
    ]
  }],
  dictation: ['mic', 'Dictation', re => {
    const v = voice, on = v?.on, said = (what, to = {}) => api('voice', { do: what, ...to }).then(x => { voice = x; re() }), picked = v?.models?.find(m => m.id === v.model)
    const mark = $('i', { hidden: true })
    follow(mark, re)
    if (!v?.models) return [mark, v ? bx(ln('Dictation', v.error)) : $('p', { cls: 'hint' }, 'One second…')]
    const keys = t => t.split('+').map(k => $('kbd', {}, k)), open = (text, what) => btn(text, () => said('open', { text: what }))
    const pick = gr('Speech model', null, bx(v.models.map(m => ln(m.name, m.note + (m.id === v.best ? '. The one to start with' : ''),
      m.progress != null ? $('span', { cls: 'pct' }, Math.floor(m.progress * 100) + '%') : m.id === v.model && m.ready ? $('span', { style: 'color:var(--dim)' }, 'In use') : btn(m.ready ? 'Use' : `Get, ${m.megabytes} MB`, () => said('model', { text: m.id }))))),
      $('p', { cls: 'hint' }, `Downloads once. What you say never leaves ${st.here.phone ? 'your own devices' : 'this computer'}.`))
    if (st.here.phone) return [mark, bx(ln('Talk instead of type', picked?.ready ? `Tap the microphone next to the message box. ${host().name} turns it into text.` : `Get a model below first. It goes on ${host().name}, not on your phone.`, icon('mic'))), pick]
    return [mark,
      gr('Talk instead of type', null, bx(
        ln('Dictation', on ? 'Hold the two keys and talk, or tap them for hands-free. The text lands where your cursor is, in any app' : picked?.ready ? 'In any app, not only in here' : `In any app, not only in here. Downloads ${picked?.name} first, ${picked?.megabytes} MB`, sw('Dictation', on, x => said('on', { on: x }))),
        on && !v.can_type && ln('Your Mac has to allow it', 'Hench needs Accessibility to hear the two keys and to type', btn('Allow', () => said('allow'), 'go')),
        on && v.status.state !== 'ready' && ln(v.status.text, v.status.state === 'error' ? 'Pick the model again to try once more' : 'You can go on meanwhile'))),
      on && gr('Keys', null, bx(
        ln('Talk', 'Only types', $('span', { cls: 'keys' }, keys(v.hotkey_text)), open('Change', 'hotkey')),
        ln('Talk and send', 'Also presses Enter when you end with "send it"', $('span', { cls: 'keys' }, keys(v.send_hotkey_text)), open('Change', 'hotkey-send')))),
      on && gr('Without keys', null, bx(
        ln(`Listen for "${v.wake_phrase}"`, v.wake_progress != null ? `Getting a small model for it, ${Math.floor(v.wake_progress * 100)}%` : v.wake_problem || (v.wake ? 'The microphone stays on and waits. Nothing before those words is kept' : 'Off, so the microphone is closed until you talk'), open('Change', 'wake'), sw('Listen for the wake words', v.wake, x => said('wake', { on: x }))))),
      pick,
      on && gr('More', null, bx(
        ln('Microphone', '', sel('Microphone', [['', 'System default'], ...v.mics.map(m => [m.id, m.name])], v.mic || '', x => said('mic', { text: x }))),
        ln('Words it should know', 'Names, and what it keeps getting wrong', open('Edit', 'words')),
        ln('What you said', 'The last 20, to copy again. They stay on this computer', open('Show', 'recent'))), $('p', { cls: 'hint' }, 'The thin line at the top of your screen is dictation too. Rest the mouse on it to open it, or drag it anywhere.')),
    ]
  }],
  models: ['cpu', 'AI models', re => [
    st.config.providers.length > 0 && gr('Connected', null, bx(st.config.providers.map(p => ln(p.name, [CLAUDE.find(m => m[0] === p.model)?.[1].split(',')[0] || p.model || 'its default model', p.cheap && 'summaries by ' + p.cheap, p.image && 'pictures by ' + p.image].filter(Boolean).join(' · '), p.id === st.config.default ? $('span', { style: 'color:var(--dim)' }, 'Default') : btn('Make default', async () => { await cfg({ default: p.id }); re() }, 'quiet'), ib('edit', 'Edit', () => editProvider(p, KINDS.find(k => k.url && k.url === p.url), re), 's'))))),
    gr(st.config.providers.length ? 'Connect another' : 'Connect one', null, kindGrid(re)),
    gr('Web search', null, bx(ln('Brave Search key', 'Optional. Without it bots use DuckDuckGo, which sometimes blocks automated searches.', $('input', { cls: 'in', style: 'width:40%', type: 'password', value: st.config.searchKey, placeholder: 'Paste a key', autocomplete: 'off', 'aria-label': 'Brave Search key', onchange: go(async e => { await cfg({ searchKey: e.target.value.trim() }); note('Saved') }) }))))]],
  bot: ['bot', 'Bot', re => [
    gr('Memory every bot shares', act('Add', () => addFact()), bx(st.facts.some(f => f.shared) ? st.facts.filter(f => f.shared).reverse().map(factRow) : ln('Empty so far', 'Bots save what they learn about you here.')), $('p', { cls: 'hint' }, 'What a bot learns about its own job stays with that bot: open it and pick Knows.')),
    gr('Import', null, bx(ln('Import memory from another AI', 'ChatGPT, Claude, Grok or anything else', btn('Start import', () => bringMemory(null, re))))),
    gr('Skills', null, bx(ln('Skills', st.skills.length ? `${st.skills.length} saved` : 'None yet', btn('Manage', () => { document.querySelector('.set').closest('dialog').close(); apps('mine') }))))]],
  rules: ['shield', 'Permissions', re => {
    const rules = st.config.rules, del = r => ib('x', 'Remove rule', async () => { await cfg({ rules: rules.filter(x => x !== r) }); re() }, 's')
    const lvl = st.config.free ? 2 : st.config.review ? 0 : 1, odd = st.bots.filter(b => !b.group && !b.hidden && ['careful', 'auto', 'free'].includes(b.access))
    const add = (kind, title, hint, make) => $('button', { cls: 'ln add', onclick: go(async () => { const t = await askText(title, '', hint, 'Add'); if (t) { await cfg({ rules: [...rules, { text: make(t), do: kind }] }); re() } }) }, icon('plus'), 'Add rule')
    return [
      gr('Autonomy', null, bx(
        ln('How much bots do alone', LEVELS[lvl][1], sel('How much bots do alone', LEVELS.map((l, i) => [i, l[0]]), lvl, async v => { if (+v === 2 && !await sureFree('your bots')) return re(); await cfg({ review: +v === 0, free: +v === 2 }); re() })),
        odd.length > 0 && ln(odd.map(b => b.name).join(', ') + (odd.length > 1 ? ' have their own level' : ' has its own level'), 'Set in Bot settings, Setup', btn('Same for all', async () => { for (const b of odd) await botSet(b.id, { access: 'ask' }); re() })),
        ln('Using the screen', { on: 'Bots can see your windows, click and type in your apps. Press Esc twice on that computer to stop them', off: 'Bots can\'t see or touch your apps' }[st.config.screen] || (lvl === 2 ? 'Goes on by itself the first time a bot needs it' : 'Asks you once, the first time a bot wants to'), sel('Using the screen', [['on', 'On'], ['', 'Ask once'], ['off', 'Off']], st.config.screen || '', async v => { await cfg({ screen: v }); re() }))), $('p', { cls: 'hint' }, 'Already told a bot to send or buy something? Then it doesn\'t ask again. Files a bot changes keep their old version for two weeks.')),
      macs(),
      gr('Exceptions', null, bx(ln('Ask first', 'Even for things you allowed before'), rules.filter(r => r.do !== 'allow').map(r => ln(r.text, '', del(r))), add('ask', 'Always ask when it mentions', 'Any word or folder, like "taxes" or "git push".', t => t)),
        $('div', { style: 'height:12px' }), bx(ln('Never ask before sending', '"Always allow" on a card adds a rule here'), rules.filter(r => r.do === 'allow').map(r => ln(r.text, '', del(r))), add('allow', 'Never ask for commands that start with', 'For example "git push". Commands that chain or redirect still ask.', t => 'run: ' + t.replace(/\*+$/, '').trim() + ' *'))),
    ]
  }],
  vault: ['key', 'Vault', re => {
    const add = () => vaultItem(null, re), lock = $('p', { cls: 'hint vnote' }, icon('shield'), `Locked with ${safe()}. Bots can use these but never see them.`)
    if (!st.vault.length) return [$('div', { cls: 'vempty' }, $('span', { cls: 'tileof' }, icon('key')), $('b', {}, 'Nothing locked away yet'), $('p', {}, 'Add a password or key once and your bots can sign in with it, without ever seeing it.'), btn('Add one', add, 'go')), lock]
    const list = $('div', { cls: 'bx' }), draw = q => { const l = st.vault.filter(k => (k.label + ' ' + k.user + ' ' + k.site).toLowerCase().includes(q)); list.replaceChildren(...(l.length ? l.map(k => $('button', { cls: 'ln', onclick: () => vaultItem(k, re) }, keyTile(k), $('span', { cls: 'x' }, $('b', {}, k.label), $('small', {}, [k.user, k.used ? `${bot(k.by)?.name || 'A bot'} used it ${since(k.used)}` : 'Not used yet'].filter(Boolean).join(' · '))), $('span', { cls: 'hid', 'aria-label': 'Hidden' }, '••••••••'), icon('right'))) : [ln('Nothing called that')])) }
    draw('')
    return [$('div', { style: 'display:flex;gap:10px;margin:22px 0 16px' }, $('div', { style: 'flex:1' }, find('Search the vault', draw)), btn('Add', add, 'go')), list, lock]
  }],
  bug: ['edit', 'Report a bug', () => {
    const os = { windows: 'Windows', darwin: 'Mac', phone: 'a phone' }, about = `Hench ${st.here.version}, ${os[st.here.os] || st.here.os}` + (st.here.host ? `, linked to a ${os[host().os] || 'computer'} with ${st.version}` : ''), b = bot(st.cur)?.group === false ? bot(st.cur) : st.bots.find(x => !x.group && !x.hidden)
    const t = $('textarea', { cls: 'in', rows: 6, value: bugText, maxLength: 3000, 'aria-label': 'What went wrong', placeholder: 'What did you do, what happened, and what should have happened?', oninput: e => { bugText = e.target.value } })
    const said = () => { const s = t.value.trim(); if (!s) { t.focus(); throw new Error('Say what went wrong first') } return s }, done = () => { bugText = ''; document.querySelector('.set').closest('dialog').close() }
    return [
      gr('What went wrong?', null, t, $('p', { cls: 'hint' }, `Goes along with it: ${about}. Everyone can read a report on GitHub, so leave out names and passwords.`)),
      gr('Send it', null, bx(
        ln('Do it yourself', 'Opens GitHub with all of this filled in. You need an account there.', btn('Open GitHub', async () => { const s = said(); await api('open', { text: REPO + '/issues/new?' + new URLSearchParams({ title: s.split('\n')[0].slice(0, 80), body: s + '\n\n' + about }) }); done() }, 'go')),
        b && st.config.providers.length > 0 && ln(`Let ${b.name} do it`, 'Looks into it, writes the report and shows it to you before it goes out.', btn('Ask ' + b.name, async () => { const s = said(); await show(b.id); openPage(''); await api('send', { chat: b.id, text: `Report this bug in Hench on GitHub, and show me the report before you post it:\n\n${s}\n\n(${about})` }); done() })),
        ln('See what others reported', '', btn('Look', () => api('open', { text: REPO + '/issues' }), 'quiet'))))]
  }],
}
let voice // what dictation on this computer last said about itself
// Keeps Settings, Dictation up to date for as long as it's in sight.
async function follow(mark, re) {
  await new Promise(ok => setTimeout(ok, voice ? 900 : 0)) // by then it's on the page
  while (mark.isConnected) {
    const v = await api('voice', { do: 'view' }).catch(x => ({ error: x.message }))
    if (!mark.isConnected) return
    if (JSON.stringify(v) !== JSON.stringify(voice) && document.activeElement?.tagName !== 'SELECT') { voice = v; return re() }
    await new Promise(ok => setTimeout(ok, 900))
  }
}
let bugText = '' // kept while the window is open, so nothing typed gets lost
const pct = w => w.resets <= Date.now() ? 0 : Math.round(w.used * 100)
export const planSays = () => [st.plan.session && pct(st.plan.session) + '% of your 5-hour limit used', st.plan.week && pct(st.plan.week) + '% of your weekly limit'].filter(Boolean).join(', ')
// The limit worth a warning above the message box, or nothing: the fullest one from 80% on, and the one that takes longest when both are used up.
export const nearLimit = () => [['5-hour limit', st.plan.session], ['weekly limit', st.plan.week]].filter(([, w]) => w && w.resets > Date.now() && w.used >= .8).sort(([, a], [, b]) => b.used - a.used || b.resets - a.resets)[0]
export function planRow(name, sub, w) {
  const over = w && w.resets <= Date.now(), used = w ? pct(w) : 0
  return ln(name, !w ? sub : over ? 'Just started over' : (used >= 100 ? 'All used up. ' : used >= 85 ? 'Almost full. ' : '') + 'Starts over ' + when(w.resets),
    $('span', { cls: 'fill', role: 'meter', 'aria-label': name, 'aria-valuemin': 0, 'aria-valuemax': 100, 'aria-valuenow': used }, $('i', { style: `width:${used}%` })), $('span', { cls: 'pct' }, w ? used + '%' : ''))
}
const OLD = { updates: 'Application', account: 'You' } // tabs that live in General now
export function settings(tab = 'general') {
  const part = OLD[tab]
  if (tab !== 'keys' && !TABS[tab]) tab = 'general'
  if (tab === 'keys') { const d = dialog('', $('div', { cls: 'pad', style: 'width:520px;position:relative' }, ib('x', 'Close', () => d.close(), 'closer'), $('h2', { style: 'margin-bottom:16px' }, 'Keyboard shortcuts'), bx(KEYS.map(([k, t]) => $('div', { cls: 'ln', style: 'min-height:42px;padding:4px 0' }, $('span', { cls: 'x' }, t), $('span', { style: 'color:var(--dim)' }, k)))))); return }
  const nav = $('nav'), body = $('section'), d = dialog('', $('div', { cls: 'set' }, nav, body), ib('x', 'Close', () => d.close(), 'closer'))
  const draw = () => {
    const at = body.scrollTop, [, title, make] = TABS[tab]
    nav.replaceChildren(...Object.entries(TABS).map(([k, [, t]]) => $('button', { cls: k === tab ? 'on' : '', onclick: () => { tab = k; body.scrollTop = 0; draw() } }, t)))
    body.replaceChildren($('h2', {}, title), ...[make(draw)].flat(9).filter(Boolean))
    body.scrollTop = at
    nav.querySelector('.on').scrollIntoView({ inline: 'center', block: 'nearest' })
  }
  const fresh = () => { if (!body.contains(document.activeElement) || !/INPUT|TEXTAREA|SELECT/.test(document.activeElement.tagName)) draw() }
  document.addEventListener('fresh', fresh)
  d.addEventListener('close', () => document.removeEventListener('fresh', fresh))
  draw()
  if (part) [...body.querySelectorAll('.gr')].find(e => e.querySelector('h3').textContent === part)?.scrollIntoView()
}

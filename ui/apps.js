// The Connect apps window: apps, bot templates and your own skills.
import { $, api, go, icon, ib, btn, dialog, confirmBox, menu, note, field, seg, gr, bx, ln, act, find } from './lib.js'
import { avatar } from './avatar.js'
import { CREW } from './crew.js'
import { LOGOS } from './logos.js'
import { st, bot, host, load, redraw, importBot } from './app.js'
import { newBot, form, endRow } from './forms.js'

// name, address, what it does. All of these are run by the company itself.
const APPS = [
  ['GitHub', 'https://api.githubcopilot.com/mcp/', 'Repos, issues and pull requests'],
  ['Gmail', 'https://gmailmcp.googleapis.com/mcp/v1self', 'Read, sort and draft mail. You press send'],
  ['Google Calendar', 'https://calendarmcp.googleapis.com/mcp/v1self', 'See your week and add things to it'],
  ['Google Drive', 'https://drivemcp.googleapis.com/mcp/v1self', 'Find and read your files'],
  ['Google Sheets', 'https://sheetsmcp.googleapis.com/mcp/v1self', 'Read and fill in spreadsheets'],
  ['Notion', 'https://mcp.notion.com/mcp', 'Search, read and write pages'],
  ['Zapier', '', 'Slack and thousands of other apps', 'https://mcp.zapier.com'],
  ['Airtable', 'https://mcp.airtable.com/mcp', 'Bases, tables and records'],
  ['Linear', 'https://mcp.linear.app/mcp', 'Issues, projects and cycles'],
  ['Supabase', 'https://mcp.supabase.com/mcp', 'Tables, queries and projects'],
  ['Atlassian', 'https://mcp.atlassian.com/v2/mcp', 'Jira and Confluence'],
  ['Hugging Face', 'https://huggingface.co/mcp', 'Models, datasets and papers'],
  ['Stripe', 'https://mcp.stripe.com', 'Payments, customers and invoices'],
  ['Sentry', 'https://mcp.sentry.dev/mcp', 'Errors and what caused them'],
  ['GitLab', 'https://gitlab.com/api/v4/mcp', 'Projects, issues and merge requests'],
  ['Vercel', 'https://mcp.vercel.com', 'Projects and logs, if it lets us in'],
  ['Context7', 'https://mcp.context7.com/mcp', 'Current docs for code libraries'],
]
const isGoogle = url => /^https:\/\/[a-z]+mcp\.googleapis\.com\//.test(url || '')
const known = a => APPS.find(x => x[1] && x[1] === a.url)
export function logoOf(a) {
  const name = Array.isArray(a) ? a[0] : known(a)?.[0] || a.name, e = $('span', { cls: 'logo', 'aria-hidden': 'true' })
  if (!LOGOS[name]) { e.textContent = name[0].toUpperCase(); return e }
  const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'), p = document.createElementNS('http://www.w3.org/2000/svg', 'path')
  s.setAttribute('viewBox', '0 0 24 24'); p.setAttribute('d', LOGOS[name]); s.append(p); e.append(s)
  return e
}
// 'ok', 'signin', 'off', '' when nobody tried yet, or 'bad'
export const appState = a => a.off ? 'off' : ['ok', 'signin', ''].includes(a.state || '') ? a.state || '' : 'bad'
const says = a => ({ ok: a.tools ? `Works, ${a.tools} ${a.tools === 1 ? 'tool' : 'tools'}` : 'Works', signin: 'Not signed in yet', off: 'Switched off', '': 'Checking…' })[appState(a)] || a.state

// The browser opens on the computer you're at, wherever the bots live. Services that turn new apps away get a key instead.
async function signIn(a, redo) {
  if (isGoogle(a.url) && !st.config.googleID) return googleKey(() => signIn(a, redo))
  let r
  try { r = await api('app', { do: 'signin', app: { id: a.id } }) } catch (x) { return pasteKey(a, x.message, redo) }
  await api('open', { text: r.open })
  note('Carry on in your browser')
}
async function check(id, redo) {
  const a = () => st.config.apps.find(x => x.id === id)
  let r, bad
  try { r = await api('app', { do: 'test', app: { id } }) } catch (x) { bad = x.message }
  await load(); redraw(); redo()
  if (bad) return note(bad)
  if (r.signin) await signIn(a(), redo)
  else note(`${a().name} works, ${r.tools.length} tools`)
}
async function connect(a, redo) {
  if (!a[1]) { await api('open', { text: a[3] }); return editApp({ name: a[0] }, redo, 'Zapier opens in your browser. Pick your apps there, copy the address it gives you and paste it here.') }
  if (isGoogle(a[1]) && !st.config.googleID) return googleKey(() => connect(a, redo))
  const id = await api('app', { do: 'save', app: { name: a[0], url: a[1] } })
  await load(); redo()
  await check(id, redo)
}
const TOKENS = { 'api.githubcopilot.com': 'https://github.com/settings/personal-access-tokens/new', 'gitlab.com': 'https://gitlab.com/-/user_settings/personal_access_tokens', 'huggingface.co': 'https://huggingface.co/settings/tokens', 'mcp.stripe.com': 'https://dashboard.stripe.com/apikeys', 'mcp.airtable.com': 'https://airtable.com/create/tokens', 'mcp.supabase.com': 'https://supabase.com/dashboard/account/tokens' }
function pasteKey(a, why, redo) {
  const git = /githubcopilot/.test(a.url), at = TOKENS[new URL(a.url).hostname], key = $('input', { cls: 'in', type: 'password', required: true, autocomplete: 'off', placeholder: 'Paste it here' }), e = endRow(() => d, 'Connect')
  const d = dialog('', form('pad', e, async () => { await api('app', { do: 'save', app: { id: a.id, name: a.name, url: a.url, token: key.value.trim() } }); await load(); d.close(); await check(a.id, redo) },
    $('h2', {}, a.name + ' needs a key'),
    git ? $('p', { cls: 'say' }, 'Easiest: open Terminal on ' + host().name + ', run ', $('code', {}, 'gh auth login'), ', then check it again from its menu. Or make a key and paste it.') : $('p', { cls: 'say' }, "Hench can't sign in there by itself. The reason: " + why),
    field('Key', key, `Stays on ${host().name}, locked.`), at && $('p', { style: 'margin-top:12px' }, act('Make a key', () => api('open', { text: at }))), e.row))
  d.style.width = '460px'
}
// Google only lets your own client in. It takes a few minutes, once, for all of its apps.
function googleKey(then) {
  const id = $('input', { cls: 'in', required: true, autocomplete: 'off', spellcheck: false, placeholder: '….apps.googleusercontent.com' }), key = $('input', { cls: 'in', type: 'password', required: true, autocomplete: 'off', placeholder: 'GOCSPX-…' }), e = endRow(() => d, 'Continue')
  const d = dialog('', form('pad', e, async () => { await api('app', { do: 'google', app: { client: id.value.trim(), secret: key.value.trim() } }); await load(); d.close(); await then() },
    $('h2', {}, 'Google, once'), $('p', { cls: 'say' }, 'Google makes everybody bring their own key. You do this one time, and Gmail, Calendar, Drive and Sheets all work with it.'),
    $('ol', { cls: 'how' }, $('li', {}, act('Open the Google page', () => api('open', { text: 'https://console.cloud.google.com/auth/overview/personal?apis=ws,wsmcp,tasksmcp&clientType=desktop&isAgent=true' })), ' and sign in with the account you want to use.'),
      $('li', {}, 'Create a new project, call the client Hench, keep "Desktop" and "AI-powered agent" picked, agree and press Continue.'), $('li', {}, 'Copy the client ID and the client secret into these boxes.')),
    field('Client ID', id), field('Client secret', key, `Stays on ${host().name}, locked.`), e.row))
  d.style.width = '520px'
}
const remove = async (a, redo) => { if (await confirmBox('Remove ' + a.name + '?', 'Bots lose access to it. Nothing changes in the app itself.', 'Remove')) { await api('app', { do: 'delete', app: { id: a.id } }); await load(); redraw(); redo() } }
const appMenu = (a, redo) => ib('more', 'Options for ' + a.name, e => { const q = e.currentTarget.getBoundingClientRect(); menu(q.right - 200, q.bottom + 4, [
  ['play', 'Check it', () => check(a.id, redo)], ['key', 'Sign in again', () => signIn(a, redo)], ['edit', 'Edit', () => editApp(a, redo)],
  [a.off ? 'play' : 'pause', a.off ? 'Turn on' : 'Turn off', async () => { await api('app', { do: 'toggle', app: { id: a.id } }); await load(); redraw(); redo() }], ['trash', 'Remove', () => remove(a, redo), 'bad']]) }, 's')

export function apps(view = 'all') {
  let q = ''
  const body = $('div', { cls: 'apps' }), d = dialog('', body), list = $('div')
  const mine = a => { const s = appState(a); return $('div', { cls: 'app ' + s }, logoOf(a), $('span', { cls: 'x' }, $('b', {}, a.name), $('small', { title: says(a) }, $('i', { cls: 'st' }), says(a))),
    s === 'signin' && btn('Sign in', () => signIn(a, draw), 'go'), s === 'bad' && btn('Try again', () => check(a.id, draw)), appMenu(a, draw)) }
  const free = a => $('div', { cls: 'app' }, logoOf(a), $('span', { cls: 'x' }, $('b', {}, a[0]), $('small', {}, a[2])), btn('Connect', () => connect(a, added)))
  const added = () => { draw(); body.scrollTop = 0 } // so you see what happened to it
  const fill = () => {
    const has = a => a[1] && st.config.apps.some(x => x.url === a[1]), hit = APPS.filter(a => !has(a) && (a[0] + a[2]).toLowerCase().includes(q)), own = st.config.apps.filter(a => a.name.toLowerCase().includes(q))
    list.replaceChildren(...[own.length > 0 && gr('Yours', null, $('div', { cls: 'grid2' }, own.map(mine))), hit.length > 0 && gr(own.length ? 'Add more' : 'Pick one', null, $('div', { cls: 'grid2' }, hit.map(free))),
      !own.length && !hit.length && $('p', { cls: 'say' }, 'Nothing called that. If it has an MCP server, you can still add it below.'),
      gr('Something else', null, $('div', { cls: 'grid2' }, $('div', { cls: 'app' }, $('span', { cls: 'logo' }, '+'), $('span', { cls: 'x' }, $('b', {}, 'Any MCP server'), $('small', {}, 'A web address or a command')), btn('Add', () => editApp({}, added)))))].filter(Boolean))
  }
  const top = t => $('header', { cls: 't' }, $('h2', {}, t), $('div', { cls: 'tabs' }, [['all', 'Apps'], ['mine', 'Skills'], ['templates', 'Bot templates']].map(([k, n]) => $('button', { cls: view === k ? 'on' : '', onclick: () => { view = k; q = ''; body.replaceChildren(); draw() } }, n))), ib('x', 'Close', () => d.close(), 'closer'))
  const draw = () => {
    if (view === 'templates') return body.replaceChildren(top('Hire someone'), $('p', { cls: 'say' }, 'Ready-made bots. Change anything about them later. ', act('Or add one from a file', async () => { await importBot(); d.close() })),
      $('div', { cls: 'cast' }, CREW.map(c => $('button', { onclick: () => { d.close(); newBot(null, c) } }, avatar(c.avatar), $('b', {}, c.name), $('small', {}, c.blurb)))))
    if (view === 'mine') return body.replaceChildren(top('Skills'), $('p', { cls: 'say' }, 'Steps a bot looks up only when it needs them. Tell a bot "save that as a skill", or type / in a chat to use one. ', act('Write one', () => skill())),
      bx(st.skills.length ? st.skills.map(k => ln(k.name, [k.bot && 'Only ' + (bot(k.bot)?.name || 'a deleted bot'), k.desc].filter(Boolean).join('. '), ib('edit', 'Edit', () => skill(k), 's'), ib('trash', 'Delete', () => dropSkill(k), 's'))) : ln('No skills yet', 'The first one is usually something you explained twice.')))
    if (!list.isConnected) body.replaceChildren(top('Connect apps'), find('Search apps', v => { q = v; fill() }), list)
    fill()
  }
  document.addEventListener('fresh', draw)
  d.addEventListener('close', () => document.removeEventListener('fresh', draw))
  draw()
  for (const a of st.config.apps) if (!a.off && !a.state) api('app', { do: 'test', app: { id: a.id } }).catch(() => {}) // the answer comes back as a change to the list
}

export const dropSkill = async k => { if (await confirmBox('Delete ' + k.name + '?', k.bot ? 'Only ' + (bot(k.bot)?.name || 'one bot') + ' had it.' : 'Every bot loses it.', 'Delete')) { await api('skill', { id: k.name, chat: k.bot || '', do: 'delete' }); await refresh() } }
const refresh = async () => { await load(); redraw(); document.dispatchEvent(new Event('fresh')) }
export function skill(k, b) { // b: whose new skill it is, or every bot's
  const own = k ? k.bot || '' : b?.id || ''
  const n = $('input', { cls: 'in', value: k?.name || '', required: true, maxLength: 60 }), u = $('input', { cls: 'in', value: k?.desc || '', maxLength: 160, placeholder: 'When someone asks for a weekly report' }), s = $('textarea', { cls: 'in', value: k?.body || '', required: true, rows: 10 }), e = endRow(() => d, 'Save')
  const d = dialog('', form('pad', e, async () => { await api('skill', { id: k?.name, chat: own, skill: { name: n.value.trim(), desc: u.value.trim(), body: s.value.trim(), bot: own } }); d.close(); await refresh() }, $('h2', {}, k ? 'Edit skill' : 'New skill'), field('Name', n), field('Use it when', u), field('Steps', s), e.row))
  d.style.width = '560px'
}
function editApp(a, redo, how) {
  let web = !a.cmd
  const name = $('input', { cls: 'in', value: a.name || '', required: true }), url = $('input', { cls: 'in', value: a.url || '', placeholder: 'https://…/mcp' }), token = $('input', { cls: 'in', type: 'password', value: a.token || '', autocomplete: 'off' }), cmd = $('input', { cls: 'in', value: a.cmd || '', placeholder: 'npx -y some-mcp-server', spellcheck: false }), env = $('textarea', { cls: 'in', rows: 3, value: Object.entries(a.env || {}).map(([k, v]) => k + '=' + v).join('\n'), placeholder: 'API_KEY=…', spellcheck: false }), box = $('div'), e = endRow(() => d, 'Save')
  const draw = () => box.replaceChildren(...(web ? [field('Address', url), field('Token', token, 'Leave it empty if the app signs you in through the browser.')] : [field('Command', cmd, `Runs on ${host().name} with your rights, so only use ones you trust.`), field('Settings, one per line', env)]))
  const d = dialog('', form('pad', e, async () => {
    const id = await api('app', { do: 'save', app: { id: a.id, name: name.value.trim(), ...(web ? { url: url.value.trim(), token: token.value.trim() } : { cmd: cmd.value.trim(), env: Object.fromEntries(env.value.split('\n').filter(l => l.includes('=')).map(l => [l.slice(0, l.indexOf('=')).trim(), l.slice(l.indexOf('=') + 1).trim()])) }) } })
    await load(); d.close(); redo(); redraw()
    await check(id || a.id, redo)
  }, $('h2', {}, a.id ? 'Edit ' + a.name : 'Connect ' + (a.name || 'an app')), how ? $('p', { cls: 'say' }, how) : $('div', { style: 'margin-top:14px' }, seg([[true, 'Web address'], [false, 'Command']], web, v => { web = v; draw() })), field('Name', name), box, e.row))
  d.style.width = '500px'
  draw()
}

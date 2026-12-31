// The full page of one bot: everything about how it works and what it knows.
import { $, api, go, when, icon, ib, btn, askText, confirmBox, menu, gr, bx, ln, act, sw, sel, note, pickFile } from './lib.js'
import { st, bot, host, load, face, factRow, addFact, botSet, botMenu, openPage, shareBot, drawPage } from './app.js'
import { settings as openSettings, planSays, planRow, CAPS, newBot, editRoutine, routineMenu, EFFORTS, CLAUDE, LEVELS, sureFree, bringMemory } from './forms.js'
import { apps, skill, dropSkill } from './apps.js'
import { CREW } from './crew.js'

const text = (label, value, set, more) => $('input', { cls: 'in', value: value || '', 'aria-label': label, spellcheck: false, onchange: go(e => set(e.target.value.trim())), ...more })

const DAY = { daily: 'Every day', weekdays: 'Weekdays', mon: 'Mondays', fri: 'Fridays', sun: 'Sundays' }
const spoken = w => { const [d, t] = w.split(' '); return `${DAY[d] || d} at ${t}` }
const models = {}
export function botPage(b) {
  const prov = st.config.providers.find(p => p.id === (b.provider || st.config.default)), def = st.config.providers.find(p => p.id === st.config.default)
  const set = v => botSet(b.id, v), tab = st.page
  const list = $('datalist', { id: 'bot-models' })
  if (prov && prov.kind !== 'claude-cli' && tab === 'settings') (models[prov.id] ||= api('provider', { do: 'models', provider: prov })).then(l => list.replaceChildren(...(l || []).map(m => $('option', { value: m }))), () => { delete models[prov.id] })
  const own = prov?.model ? `Default (${prov.model})` : 'Default'
  const settings = () => [
    gr('Profile', null, bx(
      ln('Name', '', text('Name', b.name, v => set({ name: v }), { maxLength: 40 })),
      ln('Label', '', text('Label', b.role, v => set({ role: v }), { maxLength: 80, placeholder: 'Add a label' })),
      ln('Look', 'Character, eyes, hat, colour or your own picture', btn('Change', () => newBot(b))))),
    gr('Instructions', b.wasAbout && act('Undo its last change', async () => { if (await confirmBox('Put the old instructions back?', b.wasAbout, 'Put back', false)) await set({ about: b.wasAbout, wasAbout: '' }) }), bx($('textarea', { cls: 'in', value: b.about || '', maxLength: 8000, 'aria-label': 'Instructions', placeholder: 'What it does, how it should talk, what it must never do.', onchange: go(e => set({ about: e.target.value.trim() })) })),
      $('p', { cls: 'hint' }, 'It reads this before every answer. Short beats long.')),
    gr('AI', null, bx(
      ln('Runs on', '', sel('Runs on', [['', `Default (${def?.name || 'none yet'})`], ...st.config.providers.map(p => [p.id, p.name])], b.provider, v => set({ provider: v, model: '' }))),
      ln('Model', prov?.kind === 'claude-cli' ? 'Smaller models use up your plan slower.' : '', prov?.kind === 'claude-cli' ? sel('Model', [['', own], ...CLAUDE], b.model, v => set({ model: v })) : [text('Model', b.model, v => set({ model: v }), { placeholder: own, list: 'bot-models' }), list]),
      ln('Effort', 'How long it thinks before answering. More effort uses up your plan faster.', sel('Effort', EFFORTS, b.effort, v => set({ effort: v }))),
      prov?.kind === 'claude-cli' && st.plan.week && ln('Your plan', planSays(), btn('Limits', () => openPage('usage'))))),
    gr('Apps', act('Connect apps', () => apps()), bx($('button', { cls: 'ln', onclick: () => apps('mine') }, icon('plug'), $('span', { cls: 'x' }, $('b', {}, st.config.apps.length ? st.config.apps.filter(a => !a.off).map(a => a.name).join(', ') || 'All switched off' : 'Nothing connected yet'), $('small', {}, 'Your bots share the same apps'))))),
    gr('Your computers', act('Add folder', async () => { const p = await askText('Folder', '', 'Paste the full path, like C:\\Users\\you\\Documents\\school', 'Add'); if (p) await set({ folders: [...(b.folders || []), p.replace(/^"|"$/g, '')] }) }), bx(
      ln('Autonomy', { careful: LEVELS[0][1], auto: LEVELS[1][1], free: LEVELS[2][1], off: 'No access to your computers outside its own folder.' }[b.access] || 'Set for all bots in Settings, Permissions', sel('Autonomy', [['ask', 'Like the others'], ['careful', 'Careful'], ['auto', 'Relaxed'], ['free', 'Full'], ['off', 'Own folder only']], b.access, async v => { if (v === 'free' && !await sureFree(b.name)) return drawPage(); await set({ access: v }) })),
      (b.folders || []).map(f => ln(f, 'Can read and change files here', ib('x', 'Remove folder', () => set({ folders: b.folders.filter(x => x !== f) }), 's'))))),
    gr('Notifications', null, bx(ln('Notify me', 'When it finishes or needs you', sw('Notify me', !b.muted, on => set({ muted: !on }))))),
  ]
  const facts = st.facts.filter(f => !f.shared && f.bot === b.id).reverse(), skills = st.skills.filter(k => !k.bot || k.bot === b.id)
  const knowledge = () => {
    const shelf = $('div', { cls: 'bx' })
    const add = async () => { const fs = await pickFile('', true); try { for (const f of fs) { note('Reading ' + f.name); await api(`upload?library=1&chat=${b.id}&name=${encodeURIComponent(f.name)}`, f) } if (fs.length) note(b.name + ' can use ' + (fs.length === 1 ? 'it' : 'them') + ' now') } finally { fill() } }
    const fill = async () => { const fs = await api('library', { chat: b.id }); shelf.replaceChildren(...(fs?.length ? fs.map(f => ln(f, 'Only ' + b.name + ' reads this', ib('trash', 'Remove', async () => { await api('library', { chat: b.id, do: 'delete', text: f }); fill() }, 's'))) : [ln('No files yet', `Give ${b.name} notes, a PDF or a Word file and it can look things up in them.`)])) }
    fill()
    return [
      gr('What ' + b.name + ' knows', act('Add', () => addFact(b)), bx(!facts.length && ln('Nothing yet', 'It learns as you work together. Correct it once and it remembers.'), ln('Bring a memory along', 'From one bot in Grok Bot, or from ChatGPT, Claude or another AI', btn('Bring', () => bringMemory(b, drawPage))), facts.map(factRow)), $('p', { cls: 'hint' }, 'It only looks up the facts that fit what you ask.')),
      gr('Files it learned from', act('Add files', add), shelf),
      gr('Skills', act('New skill', () => skill(null, b)), bx(skills.length ? skills.map(k => ln(k.name, [!k.bot && 'Every bot', k.desc].filter(Boolean).join('. '), ib('edit', 'Edit', () => skill(k), 's'), ib('trash', 'Delete', () => dropSkill(k), 's'))) : ln('No skills yet', 'Teach it steps once, say "save that as a skill", and it does them your way from then on.'))),
      gr('Learning', null, bx(ln('Learn from chats', 'Looks back once a chat goes quiet and keeps what helps next time. Uses the small model.', sw('Learn from chats', !b.noLearn, on => set({ noLearn: !on }))))),
    ]
  }
  const routines = () => {
    const rs = st.routines.filter(r => r.bot === b.id), tries = (CREW.find(c => c.role === b.role)?.runs || [['Morning brief', 'weekdays 08:00', 'Tell me what matters today. Three lines at most.']]).filter(t => !rs.some(r => r.name === t[0]))
    return [
      gr('Routines', act('Add', () => editRoutine(b)), bx(rs.length ? rs.map(r => ln(r.name, r.paused ? 'Paused' : r.next ? 'Next: ' + when(r.next) : r.when, sw(r.name, !r.paused, on => api('routine', { id: r.id, do: on ? 'resume' : 'pause' })), ib('edit', 'Edit ' + r.name, () => editRoutine(b, r), 's'), ib('more', 'More for ' + r.name, e => routineMenu(b, r, e), 's'))) : ln('Nothing yet', `Things ${b.name} does by itself, at a time or when something changes. You can also just ask for one in the chat.`))),
      tries.length > 0 && gr('Ideas', null, bx(tries.map(([name, w, what]) => ln(name, spoken(w), btn('Set up', () => editRoutine(b, { name, when: w, do: what })))))),
    ]
  }
  const usage = () => [
    gr('Your Claude plan', null, bx(planRow('5-hour limit', '', st.plan.session), planRow('Weekly limit', '', st.plan.week)),
      $('p', { cls: 'hint' }, st.plan.t ? `As of ${when(st.plan.t)}. Everything you do with this plan counts, not only Hench.` : st.config.providers.some(p => p.kind === 'claude-cli') ? `Shows up after a bot's next answer. Still empty? Update Claude Code on ${host().name}.` : 'Only for bots that run on Claude Code. Other AIs show it on their own website.')),
    gr('Routines', null, bx(ln('Daily limit for routines', st.config.dayCap ? 'They use your AI plan while you\'re away. Past this they pause until tomorrow, so there\'s some left for you. Your chats don\'t count, and one-time routines always run.' : 'They use your AI plan while you\'re away, and nothing stops them.', sel('Daily limit for routines', CAPS.some(c => c[0] === st.config.dayCap) ? CAPS : [...CAPS, [st.config.dayCap, 'Custom']], st.config.dayCap, v => api('config', { set: { dayCap: +v } }).then(load)))))]
  return $('div', { cls: 'in-page' }, tab === 'usage' ? usage() : tab === 'knowledge' ? knowledge() : tab === 'routines' ? routines() : settings())
}

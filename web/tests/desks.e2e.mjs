// The parts are in suites at the end of this file, which CI runs side by side (desks-tabs, -panes, -starts and -bars).
// The Desks tab (/desks): the list, the last desk opened, a desk's tabs (rename, colour, reorder, close) and autosave;
// a tab split into panes (splits, separators, presets, zoom, keys, the shared toolbar, swap and move, the phone's chips).
// Synthetic API answers and a fake terminal socket; nothing is started or ended on a machine.
// Run against `npm --prefix web run preview -- --host 127.0.0.1 --port 4173` after `npm --prefix web run build`.
// REET_UI_SCREENSHOTS=<dir> also saves the list and a desk in both themes and at phone width, and a 2 + 1 tab and a grid
// of four at 1440 px in both themes, and three panes receiving Type in all panes at 1440 px in both themes.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { OTHER_CODE, serveStarts, stepsAt } from './helpers/starts.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const context = await browser.newContext({ viewport: { width: 1360, height: 860 } })
const page = await context.newPage(), errors = []
page.on('pageerror', error => errors.push(error.message))

const now = Date.now(), agent = 'connector-studio00000001'
const machines = [{ agentId: agent, host: 'studio', ready: true, serverEnabled: true, capabilities: { osUser: 'dev', terminalEnabled: true, terminalControl: true, readiness: 'ready', browse: true } }]
const running = (id, title, dir = '/home/dev/PROD_reet') => ({ id, agentId: agent, title, state: 'running', createdAt: now, updatedAt: now, exitCode: null, dir })
const paneOf = (id, name, session, dir) => ({ id, name, colour: '', host: agent, session, kind: 'shell', dir, dirAt: 0, start: '' })
const tabOf = (id, name, colour, p) => ({ id, name, colour, root: { pane: p.id }, zoomed: '', active: p.id, panes: { [p.id]: p } })
const deskOf = (id, name, tabs, over = {}) => ({ id, name, colour: 'red', template: false, position: 0, version: 1, schema: 1, doc: { tabs, active: tabs[0]?.id ?? '' }, ...over })
const summary = d => ({ id: d.id, name: d.name, colour: d.colour, template: d.template, position: d.position, version: d.version, tabs: d.doc.tabs.length,
  panes: d.doc.tabs.reduce((n, t) => n + Object.keys(t.panes).length, 0), sessions: d.doc.tabs.flatMap(t => Object.values(t.panes).map(p => p.session)).filter(Boolean),
  hosts: [...new Set(d.doc.tabs.flatMap(t => Object.values(t.panes).map(p => p.host)))] })

// A desk of split tabs: a 2 + 1 (alpha and beta side by side over gamma), four side by side, and nine.
const leaf = id => ({ pane: id })
const twoPlusOne = { split: 'down', ratio: 0.5, a: { split: 'right', ratio: 0.5, a: leaf('pane-a'), b: leaf('pane-b') }, b: leaf('pane-c') }
const sideOf = ids => ids.length === 1 ? leaf(ids[0]) : { split: 'right', ratio: 1 / ids.length, a: leaf(ids[0]), b: sideOf(ids.slice(1)) }
const nine = Array.from({ length: 9 }, (_, i) => `pane-n${i + 1}`)
function splitDesk() {
  const p = (id, name, session, colour = '') => ({ ...paneOf(id, name, session, '/home/dev/PROD_reet'), colour })
  return deskOf('desk-split', 'split desk', [
    { id: 'tab-three', name: 'deploy', colour: 'red', root: twoPlusOne, zoomed: '', active: 'pane-a', panes: { 'pane-a': p('pane-a', 'alpha', 'sess-a', 'red'), 'pane-b': p('pane-b', 'beta', 'sess-b', 'blue'), 'pane-c': p('pane-c', 'gamma', 'sess-c', 'green') } },
    { id: 'tab-four', name: 'four', colour: 'violet', root: sideOf(['pane-d1', 'pane-d2', 'pane-d3', 'pane-d4']), zoomed: '', active: 'pane-d1', panes: Object.fromEntries(['d1', 'd2', 'd3', 'd4'].map(x => [`pane-${x}`, p(`pane-${x}`, x, `sess-${x}`)])) },
    { id: 'tab-nine', name: 'nine', colour: '', root: { split: 'down', ratio: 1 / 3, a: sideOf(nine.slice(0, 3)), b: { split: 'down', ratio: 0.5, a: sideOf(nine.slice(3, 6)), b: sideOf(nine.slice(6)) } }, zoomed: '', active: 'pane-n1', panes: Object.fromEntries(nine.map(id => [id, p(id, id.slice(5), '')])) },
  ], { position: 2 })
}

// What each session's command history answers (by session id), when the machine reads it; how many earlier-output
// snapshots were read.
let histories = new Map()
let historyReads = 0
// The fixture's state: reset() before each part.
let profileTheme = 'light'
let fleetVMs = [], cloneReads = [], clones = [], unlisted = false
let desks, sessions, patches, patched, ends, creates, staleNext, hidden, sockets, failing, ticketDelay, promptDelay, attachingNow, attachingMost
// Sessions marked seen from a desk, and a read that holds the seen answer so the test can catch the word before it clears.
let seenPosts, holdSeen
// Reopens: what each sent, the answers some panes get instead, how many desks moved on first, and how many were in flight.
let reopens, reopenFail, staleReopens, reopenDelay, reopenNow, reopenMost, conflicted
// Session renames, the account's folder projects, creates answered with a refusal (in order), desks whose writes fail and
// whether a desk read fails.
let renames, folderProjects, createFail, patchFail, deskReadFail
// Set, a create is answered as the controller answers a refusal the machine made after the session was reserved: the closed row, 200.
let createClosed
// Whether the folder projects read and a session rename fail, and how many times the projects were read.
let projectsFail, renameFail, projectReads, resourceMachines
// The person's End setting (Account › Profile); desk deletes as sent, and the sessions a delete cannot end; ends that
// fail (by session); a refusal for the next desk create and for each desk's document saves; and what the controller
// does to a saved document (it keeps a folder a machine reported, say) before it answers.
let profileRemove, deletes, deleteLeft, endFail, createDeskFail, docRefuse, adjustDoc
// The desks read since the last reset. Versions start again at 1 there, which no controller does, so a save still on its
// way from the page before would fit the fresh desk and write the old one over it: a desk nobody has read takes none.
let desksRead
function reset({ empty = false } = {}) {
  sessions = [running('sess-deploy', 'deploy'), running('sess-logs', 'logs'), running('sess-db', 'db'),
    ...['a', 'b', 'c', 'd1', 'd2', 'd3', 'd4'].map(x => running(`sess-${x}`, x))]
  desks = new Map()
  if (!empty) {
    const d = deskOf('desk-prod', 'prod deploy', [
      tabOf('tab-deploy', 'deploy', 'red', paneOf('pane-deploy', 'reet', 'sess-deploy', '/home/dev/PROD_reet')),
      tabOf('tab-logs', 'logs', 'blue', paneOf('pane-logs', 'platform logs', 'sess-logs', '/home/dev/PROD_platform')),
      tabOf('tab-db', 'db', '', paneOf('pane-db', 'db', 'sess-db', '/home/dev')),
    ])
    desks.set(d.id, d)
    desks.set('desk-dev', deskOf('desk-dev', 'zoomies dev', [], { colour: 'green', position: 1 }))
    desks.set('desk-split', splitDesk())
  }
  patches = []; patched = []; ends = []; creates = []; staleNext = null; hidden = false; seenPosts = []; holdSeen = null
  sockets = new Map(); failing = new Set(); ticketDelay = 0; promptDelay = 0; attachingNow = 0; attachingMost = 0
  reopens = []; reopenFail = new Map(); staleReopens = 0; reopenDelay = 0; reopenNow = 0; reopenMost = 0; conflicted = new Set()
  posts = []; bracketed = new Set(); savedList = null; folders = null; histories = new Map(); historyReads = 0; delete machines[0].capabilities.commandHistory; delete machines[0].capabilities.resume
  renames = []; folderProjects = []; createFail = []; createClosed = false; patchFail = new Set(); deskReadFail = false
  projectsFail = false; renameFail = false; projectReads = 0; resourceMachines = []
  profileRemove = false; deletes = []; deleteLeft = new Set(); endFail = new Set(); createDeskFail = null; docRefuse = new Map(); adjustDoc = null; desksRead = new Set()
  gafferBySession = new Map(); gafferReply = ''
  machines.splice(1)
  for (const k of ['launch', 'tools', 'agentsV2', 'paneLog', 'acp', 'acpAgents']) delete machines[0].capabilities[k]
  logs = new Map(); logCalls = []; fleetVMs = []; cloneReads = []; clones = []; unlisted = false
}
let posts = []
// A read of the desk list waits on this until the test lets its answer go: it carries the desks as they were when it left.
let holdList = null
// Each session's output log as its machine would report it (by session id), and every log request as sent.
let logs = new Map(), logCalls = []
// The sessions whose shell turns bracketed paste on.
let bracketed = new Set()
// The command bar's reads: the account's saved commands and each folder's folders (by path), when a part sets them;
// until then both are unmocked, as before.
let savedList = null, folders = null
// Inline Gaffer answers: one conversation per session and the text each turn answers with.
let gafferBySession = new Map(), gafferReply = ''
/** As the controller copies a desk (`from`): the same tabs and panes under fresh ids, and no sessions. */
let copies = 0
function copyDoc(doc) {
  const tabs = doc.tabs.map(t => {
    const ids = new Map(Object.keys(t.panes).map(id => [id, `pane-copy-${++copies}-${id}`]))
    const node = n => !n ? null : 'split' in n ? { ...n, a: node(n.a), b: node(n.b) } : { pane: ids.get(n.pane) }
    const id = `tab-copy-${++copies}`
    return { ...t, id, root: node(t.root), zoomed: '', active: ids.get(t.active) ?? '', panes: Object.fromEntries(Object.entries(t.panes).map(([pid, p]) => [ids.get(pid), { ...p, id: ids.get(pid), session: '' }])), from: t.id }
  })
  const active = tabs.find(t => t.from === doc.active)?.id ?? tabs[0]?.id ?? ''
  return { tabs: tabs.map(({ from: _from, ...t }) => t), active }
}
reset()

const api = async route => {
  const request = route.request(), url = new URL(request.url()), path = url.pathname, method = request.method()
  let data = {}
  if (path === '/api/v2/auth/status') data = { mode: 'accounts', user: { id: 1, name: 'Desk tester', email: 'test@example.test', role: 'owner' } }
  else if (path === '/api/v2/profile') data = { profile: { theme: profileTheme, shelfView: 'list', cardsExpanded: false, terminalRemoveOnClose: profileRemove } }
  else if (path === '/api/skills') data = { skills: [], counts: { all: 0, liked: 0, active: 0, archived: 0 } }
  else if (path === '/api/environments') data = { environments: [], machines: [] }
  else if (path === '/api/tags') data = { tags: [] }
  else if (path === '/api/v2/lists') data = { lists: [], linkEnabled: false }
  else if (path === '/api/v2/sync') data = { environments: [], machines: [], targets: [], agents: [], jobs: [] }
  else if (path === '/api/v2/notifications/count') data = { unread: 0 }
  else if (path === '/api/version') data = { version: 'fixture', commit: 'fixture' }
  else if (path === '/api/v2/machines/health') data = { serverNow: Date.now(), machines: resourceMachines, history: [] }
  else if (path === '/api/v2/terminal/machines') data = { machines, vms: fleetVMs }
  else if (path === '/api/v2/terminal/status') data = { available: true, configured: true, reason: '' }
  else if (path === '/api/v2/folder-projects') {
    projectReads++
    if (projectsFail) return route.fulfill({ status: 500, json: { error: "reet couldn't do that just now. Try again." } })
    data = { projects: folderProjects, savedWaiting: 0 }
  }
  else if (path === '/api/v2/folder-projects/from-github' && method === 'POST') { clones.push(request.postDataJSON()); return route.fulfill({ status: 202, json: { cloneId: 'c1'.repeat(16), dir: '~/reet/repos/acme/site' } }) }
  else if (path === '/api/v2/folder-projects/clones/' + 'c1'.repeat(16)) data = cloneReads.shift() ?? { state: 'cloning', stage: 'clone' }
  else if (path.startsWith('/api/v2/folder-projects/') && method === 'GET') {
    const found = folderProjects.find(p => p.id === decodeURIComponent(path.split('/').at(-1)))
    if (!found) return route.fulfill({ status: 404, json: { error: 'not found', code: 'project_not_found' } })
    data = found
  }
  else if (path === '/api/v2/project-groups') data = { groups: [] }
  else if (/^\/api\/v2\/terminal\/sessions\/[^/]+\/seen$/.test(path) && method === 'POST') {
    const id = decodeURIComponent(path.split('/').at(-2))
    seenPosts.push(id)
    if (holdSeen) { const gate = holdSeen; holdSeen = null; await gate }
    // As the controller: a seen bell with nothing held open stops waiting; an approval or question keeps it waiting.
    sessions = sessions.map(s => s.id === id ? { ...s, changedSinceSeen: false, attention: s.attention === 'waiting' && !(s.pendingPermission?.permissionId || s.pendingQuestion?.questionId || s.terminalQuestion?.fingerprint) ? 'working' : s.attention } : s)
    data = sessions.find(x => x.id === id) ?? {}
  }
  else if (/^\/api\/v2\/terminal\/sessions\/[^/]+$/.test(path) && method === 'PATCH') {
    const id = decodeURIComponent(path.split('/').at(-1)), body = request.postDataJSON()
    renames.push({ id, ...body })
    if (renameFail) return route.fulfill({ status: 503, json: { error: 'terminal machine is reconnecting; retry after it reconnects' } })
    sessions = sessions.map(x => x.id === id ? { ...x, title: body.title } : x)
    data = sessions.find(x => x.id === id) ?? {}
  }
  else if (path === '/api/v2/terminal/sessions') {
    if (method === 'GET') data = { sessions: unlisted ? sessions.filter(x => !x.id.startsWith('sess-new-') || x.id === url.searchParams.get('session')) : sessions }
    else {
      const body = request.postDataJSON()
      creates.push(body)
      if (createFail.length) return route.fulfill(createFail.shift())
      if (createClosed) return route.fulfill({ status: 200, json: { ...running(`sess-closed-${creates.length}`, body.title), dir: body.dir || '/home/dev', state: 'lost', tool: body.tool, ...(body.structured ? { structured: true } : {}) } })
      const created = { ...running(`sess-new-${creates.length}`, body.title), agentId: body.agentId, dir: body.dir || '/home/dev', ...(body.tool ? { tool: body.tool } : {}), ...(body.structured ? { structured: true } : {}) }
      sessions = [created, ...sessions]
      return route.fulfill({ status: 201, json: created })
    }
  }
  else if (/^\/api\/v2\/terminal\/sessions\/[^/]+\/end$/.test(path)) {
    const id = path.split('/').at(-2)
    ends.push({ id, ...request.postDataJSON() })
    if (endFail.has(id)) return route.fulfill({ status: 503, json: { error: 'terminal machine is reconnecting; retry after it reconnects' } })
    // An end of a session that has already ended changes nothing in Sessions (the machine forgets the pane's history).
    sessions = sessions.map(s => s.id === id && !['ended', 'exited', 'lost'].includes(s.state) ? { ...s, state: 'ended' } : s)
  }
  else if (path.endsWith('/log') && method === 'POST') {
    // As the machine: on starts a file it names itself, off stops it, status only reads.
    const id = path.split('/').at(-2), { action } = request.postDataJSON()
    logCalls.push({ id, action })
    if (action === 'on') logs.set(id, { on: true, path: `/home/dev/.reet/desks/logs/${id}-20261129T100000Z.log` })
    else if (action === 'off' && logs.has(id)) logs.set(id, { ...logs.get(id), on: false })
    data = logs.get(id) ?? { on: false }
  }
  else if (path.endsWith('/history')) {
    historyReads++
    return route.fulfill({ body: Array.from({ length: 400 }, (_, i) => `earlier output ${i}`).join('\n') })
  }
  else if (path.endsWith('/command-history')) {
    const id = path.split('/').at(-2)
    data = histories.get(id) ?? { entries: [], sources: [], truncated: false, skipped: 0 }
  }
  else if (path.endsWith('/attachments')) {
    // Each session's ticket names it, so the socket stub can tell the panes' sockets apart.
    const id = path.split('/').at(-2)
    // Open in another window: the attach is refused as a conflict.
    if (conflicted.has(id)) return route.fulfill({ status: 409, json: { error: 'terminal operation conflicts with current state' } })
    attachingNow++; attachingMost = Math.max(attachingMost, attachingNow)
    if (ticketDelay) await new Promise(resolve => setTimeout(resolve, ticketDelay))
    attachingNow--
    data = { ticket: `ticket-${id}` }
  }
  else if (path === '/api/v2/desks' && method === 'GET') {
    data = { desks: [...desks.values()].map(summary) }
    if (holdList) { const gate = holdList; holdList = null; await gate }
    // A desk from a newer reet: the controller never lists one, and the browser does not show one either.
    if (hidden) data.desks.push({ ...summary(deskOf('desk-new', 'from the future', [])), schema: 2 })
  }
  else if (path === '/api/v2/skills/new' && method === 'GET') data = { newOnMachines: [] }
  else if (path === '/api/v2/desks' && method === 'POST') {
    const body = request.postDataJSON()
    posts.push(body)
    if (createDeskFail) { const refusal = createDeskFail; createDeskFail = null; return route.fulfill(refusal) }
    const d = deskOf(`desk-${desks.size + 1}`, body.name, [], { colour: body.colour ?? '', template: !!body.template })
    if (body.from) d.doc = copyDoc(desks.get(body.from).doc)
    desks.set(d.id, d)
    return route.fulfill({ status: 201, json: d })
  }
  else if (/^\/api\/v2\/desks\/[^/]+\/panes\/[^/]+\/reopen$/.test(path) && method === 'POST') {
    // As the controller does: the version is checked as the request arrives and again as the new session is bound.
    const parts = path.split('/'), id = decodeURIComponent(parts[4]), pid = decodeURIComponent(parts[6]), body = request.postDataJSON()
    reopens.push({ pane: pid, ...body })
    const stale = () => route.fulfill({ status: 409, json: { error: 'desk_stale', code: 'desk_stale', desk: desks.get(id) } })
    if (staleReopens) { staleReopens--; const d = desks.get(id); desks.set(id, { ...d, version: d.version + 1 }); return stale() }
    if (body.expect !== desks.get(id).version) return stale()
    reopenNow++; reopenMost = Math.max(reopenMost, reopenNow)
    if (reopenDelay) await new Promise(resolve => setTimeout(resolve, reopenDelay))
    reopenNow--
    if (!body.home && reopenFail.has(pid)) return route.fulfill(reopenFail.get(pid))
    const d = desks.get(id)
    if (body.expect !== d.version) return stale()
    const t = d.doc.tabs.find(x => x.panes[pid]), p = t.panes[pid]
    const created = running(`sess-re-${reopens.length}`, p.name, body.home ? '/home/dev' : p.dir)
    sessions = [created, ...sessions]
    const next = { ...d, version: d.version + 1, doc: { ...d.doc, tabs: d.doc.tabs.map(x => x !== t ? x : { ...x, panes: { ...x.panes, [pid]: { ...p, session: created.id, ...(body.home ? { dir: '/home/dev' } : {}) } } }) } }
    desks.set(id, next)
    return route.fulfill({ json: { desk: next, session: created } })
  }
  else if (path.startsWith('/api/v2/desks/')) {
    const id = decodeURIComponent(path.split('/')[4]), d = desks.get(id)
    if (!d) return route.fulfill({ status: 404, json: { error: "That desk isn't on this account.", code: 'desk_missing' } })
    if (method === 'GET') {
      if (deskReadFail) return route.fulfill({ status: 500, json: { error: 'reet couldn\'t do that just now. Try again.' } })
      desksRead.add(id)
      data = d
    } else if (method === 'PATCH') {
      const body = request.postDataJSON()
      if (body.doc && !desksRead.has(id)) return route.abort()
      patches.push(body); patched.push(id)
      if (patchFail.has(id)) return route.fulfill({ status: 500, json: { error: "reet couldn't do that just now. Try again." } })
      // As the controller: a session is in one pane across the account's desks.
      const elsewhere = sid => [...desks.values()].some(o => o.id !== id && o.doc.tabs.some(t => Object.values(t.panes).some(p => p.session === sid)))
      if (body.doc?.tabs.some(t => Object.values(t.panes).some(p => p.session && elsewhere(p.session)))) return route.fulfill({ status: 409, json: { error: 'A session can be in only one pane.', code: 'desk_session_taken' } })
      if (staleNext) { const newer = staleNext; staleNext = null; desks.set(id, newer); return route.fulfill({ status: 409, json: { error: 'desk_stale', code: 'desk_stale', desk: newer } }) }
      if (body.expect !== d.version) return route.fulfill({ status: 409, json: { error: 'desk_stale', code: 'desk_stale', desk: d } })
      // As the controller: names are unique on an account, ignoring case; a document that breaks a rule is refused.
      if (body.name !== undefined && [...desks.values()].some(o => o.id !== id && o.name.toLowerCase() === body.name.toLowerCase())) return route.fulfill({ status: 409, json: { error: 'Another desk already has that name.', code: 'desk_name_taken', field: 'name' } })
      if (body.doc && docRefuse.has(id)) return route.fulfill(docRefuse.get(id))
      const doc = body.doc && adjustDoc ? adjustDoc(structuredClone(body.doc)) : body.doc
      const next = { ...d, ...(body.name !== undefined ? { name: body.name } : {}), ...(body.colour !== undefined ? { colour: body.colour } : {}), ...(doc ? { doc } : {}), version: d.version + 1 }
      desks.set(id, next)
      data = next
    } else if (method === 'DELETE') {
      // As the controller: the version is checked, the desk goes first, then (when asked) its running shells are ended;
      // any that will not end are listed.
      const body = request.postDataJSON()
      deletes.push({ id, ...body })
      if (body.expect !== d.version) return route.fulfill({ status: 409, json: { error: 'desk_stale', code: 'desk_stale', desk: d } })
      desks.delete(id)
      const left = []
      if (body.endSessions) {
        for (const sid of d.doc.tabs.flatMap(t => Object.values(t.panes).map(p => p.session)).filter(Boolean)) {
          const s = sessions.find(x => x.id === sid)
          if (!s || !['creating', 'running'].includes(s.state)) continue
          if (deleteLeft.has(sid)) { left.push(sid); continue }
          sessions = sessions.filter(x => x.id !== sid)
        }
      }
      data = { ok: true, left }
    }
  }
  else if (path === '/api/v2/terminal/commands' && method === 'GET') data = { commands: savedList ?? [] }
  else if (folders && /^\/api\/v2\/machines\/[^/]+\/browse$/.test(path)) {
    const at = url.searchParams.get('path')
    data = { path: at, home: '/home/dev', parent: at.replace(/\/[^/]+$/, '') || '/', repo: {}, repoTop: '', more: false, partial: false, scanned: 0, omitted: 0,
      entries: (folders.get(at) ?? []).map(name => ({ name, dir: true, hidden: name.startsWith('.') })) }
  }
  else if (path === '/api/v2/skill-buddy/recommendations' && method === 'POST') data = { skills: [], stage: '', editable: true, scope: 'session:sess-a' }
  else if (path === '/api/v2/gaffer/conversations' && method === 'GET') {
    const row = gafferBySession.get(url.searchParams.get('sessionId') || '')
    if (!row) return route.fulfill({ status: 404, json: { error: 'none' } })
    data = { conversation: row.conversation, turns: row.turns }
  }
  else if (path === '/api/v2/gaffer/conversations' && method === 'POST') {
    const sid = request.postDataJSON().sessionId || ''
    let row = gafferBySession.get(sid)
    if (!row) {
      row = { conversation: { id: (gafferBySession.size + 1).toString(16).padStart(32, '0'), sessionId: sid, providerId: 'p', model: '', revision: 1, createdAt: Date.now(), updatedAt: Date.now() }, turns: [] }
      gafferBySession.set(sid, row)
    }
    data = { conversation: row.conversation, turns: row.turns }
  }
  else if (/^\/api\/v2\/gaffer\/conversations\/[^/]+\/turns$/.test(path) && method === 'POST') {
    const cid = path.split('/').at(-2), body = request.postDataJSON(), now = Date.now()
    const row = [...gafferBySession.values()].find(item => item.conversation.id === cid)
    const turn = { id: body.id, conversationId: cid, requestRevision: body.revision, prompt: body.text, answer: gafferReply, state: 'completed', providerId: 'p', providerName: 'Fake', model: 'fake', inputTokens: 0, outputTokens: 0, usageReported: false, cut: false, startedAt: now, updatedAt: now, finishedAt: now }
    row?.turns.push(turn); data = turn
  }
  // Start an agent: no skills there, and a project without variables.
  else if (/^\/api\/v2\/machines\/[^/]+\/skills$/.test(path)) data = { skills: [], machineSeen: 1, host: '' }
  else return route.fulfill({ status: 404, json: { error: `Unmocked ${path}` } })
  await route.fulfill({ json: data })
}
// Each pane's socket, by session: what it was sent (input and resizes) and whether it has closed.
const socketStub = socket => {
  let record
  socket.onMessage(async message => {
    if (typeof message !== 'string') { record?.input.push(Buffer.from(message).toString()); return }
    const data = JSON.parse(message)
    if (data.ticket) {
      const id = String(data.ticket).replace(/^ticket-/, '')
      record = { input: [], resizes: [], closed: false, socket }
      sockets.set(id, record)
      socket.onClose(() => { record.closed = true })
      // A session whose machine cannot be reached: the socket closes before it is ready.
      if (failing.has(id)) { socket.close({ code: 1011, reason: 'machine unreachable' }); return }
      const session = sessions.find(s => s.id === id)
      const host = machines.find(m => m.agentId === session?.agentId)?.host ?? 'studio'
      const dir = session?.dir?.replace(/^\/home\/dev/, '~') || '~/PROD_reet'
      socket.send('{"type":"ready"}')
      if (promptDelay) await new Promise(resolve => setTimeout(resolve, promptDelay))
      socket.send(Buffer.from(`\x1b[2J\x1b[Hdev@${host}:${dir}$ `))
      // A shell that turned bracketed paste on takes a pasted block as one.
      if (bracketed.has(id)) socket.send(Buffer.from('\x1b[?2004h'))
    } else if (data.type === 'resize') record?.resizes.push([data.cols, data.rows])
  })
}
const starts = await serveStarts(page, { sessions: null, machines: () => [...machines, ...fleetVMs], projects: () => folderProjects })
/** The session of the start `id`, the last one unless named, is there, on machine `on`: the listing has it from now. */
let thereNow = 0
const startThere = (on, id = starts.seen.posts.at(-1).requestId) => {
  const { title, tool, structured, launch } = starts.step(id, {}), created = { ...running(`sess-new-${++thereNow}`, title), agentId: on, dir: launch.dir || '/home/dev', tool, structured }
  sessions = [created, ...sessions]
  starts.step(id, { state: 'started', session: { id: created.id, agentId: on, title } })
  return created.id
}
await page.route('**/api/**', route => new URL(route.request().url()).pathname.startsWith('/api/v2/terminal/starts') ? route.fallback() : api(route))
await page.routeWebSocket('**/api/v2/terminal/socket', socketStub)

const nav = page.getByRole('navigation', { name: 'Main navigation' })
// The tab list claims its tabs with aria-owns; they sit in the bar beside it, with each tab's ⋮ button.
const tablist = page.locator('.bar .tabs')
const tab = name => tablist.getByRole('tab', { name, exact: true })
const tabNames = () => tablist.getByRole('tab').evaluateAll(els => els.map(el => el.querySelector('.name')?.textContent))
const quiet = () => page.waitForTimeout(700)
const sent = id => sockets.get(id).input.join('')
const newWindow = () => page.evaluate(() => { try { sessionStorage.clear() } catch { /* no page yet */ } })
async function openDesk() {
  // A window keeps its own tab for a desk; this opens the desk as a new window would.
  await newWindow()
  await page.goto(`${base}/desks/desk-prod`)
  await expect(page.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
  await expect(tab('deploy')).toHaveAttribute('aria-selected', 'true')
}
const lastDoc = () => patches.at(-1)?.doc
const pane = id => page.locator(`.desk-pane[data-pane="${id}"]`)
const chord = key => page.keyboard.press(`Alt+Shift+${key}`)
const attached = ids => expect.poll(() => ids.every(id => sockets.get(id) && !sockets.get(id).closed), { timeout: 10_000 }).toBe(true)
/** Opens the split desk on a tab (the 2 + 1 unless named). */
async function openSplit(tabId = 'tab-three') {
  desks.get('desk-split').doc.active = tabId
  await newWindow()
  await page.goto(`${base}/desks/desk-split`)
  await expect(page.getByRole('heading', { name: 'split desk', level: 1 })).toBeVisible()
  await expect(page.locator(`[data-tab="${tabId}"] [role=tab]`)).toHaveAttribute('aria-selected', 'true')
}
const tabDoc = id => lastDoc().tabs.find(t => t.id === id)
/** The row's ⋯ menu, opened, and one of its items by its words. */
const moreMenu = async (at = page) => { await at.getByRole('button', { name: 'More actions' }).click(); return at.getByRole('menu', { name: 'More actions' }) }
const inMore = (menu, name) => menu.locator('[role^=menuitem]').filter({ hasText: new RegExp(`^✓?${name}$`) })
const pickMore = async (name, at = page) => inMore(await moreMenu(at), name).click()

// A desk whose one tab shows a pane in each state that needs no press: lost, ended, an ended agent, never started, a
// removed machine, open elsewhere and offline; and two lost shells whose reopen finds the folder gone or unavailable.
const statePanes = ['pane-lost', 'pane-ended', 'pane-agent', 'pane-empty', 'pane-removed', 'pane-elsewhere', 'pane-offline', 'pane-folder', 'pane-unavail']
function resetStates() {
  reset()
  const gone = (id, state, over = {}) => ({ ...running(id, id.slice(5)), state, exitCode: state === 'exited' ? 0 : null, ...over })
  sessions.push(gone('sess-lost', 'lost'), gone('sess-ended', 'exited'), gone('sess-agent', 'exited', { tool: 'claude', dir: '/home/dev/app' }), gone('sess-removed', 'lost'),
    running('sess-elsewhere', 'elsewhere'), running('sess-offline', 'offline'), gone('sess-folder', 'lost'), gone('sess-unavail', 'lost'))
  const p = (id, name, session, over = {}) => ({ ...paneOf(id, name, session, '/home/dev/PROD_reet'), ...over })
  const panes = {
    'pane-lost': p('pane-lost', 'lost one', 'sess-lost'), 'pane-ended': p('pane-ended', 'ended one', 'sess-ended'),
    'pane-agent': p('pane-agent', 'agent', 'sess-agent', { kind: 'agent', dir: '/home/dev/app' }), 'pane-empty': p('pane-empty', 'empty', ''),
    'pane-removed': p('pane-removed', 'removed', 'sess-removed', { host: 'connector-removed0000001' }), 'pane-elsewhere': p('pane-elsewhere', 'elsewhere', 'sess-elsewhere'),
    'pane-offline': p('pane-offline', 'offline', 'sess-offline'), 'pane-folder': p('pane-folder', 'old build', 'sess-folder', { dir: '/home/dev/old' }),
    'pane-unavail': p('pane-unavail', 'locked', 'sess-unavail', { dir: '/home/dev/locked' }),
  }
  const root = { split: 'down', ratio: 1 / 3, a: sideOf(statePanes.slice(0, 3)), b: { split: 'down', ratio: 0.5, a: sideOf(statePanes.slice(3, 6)), b: sideOf(statePanes.slice(6)) } }
  desks.set('desk-states', deskOf('desk-states', 'after reboot', [{ id: 'tab-states', name: 'states', colour: '', root, zoomed: '', active: 'pane-lost', panes }], { position: 3 }))
  conflicted.add('sess-elsewhere'); failing.add('sess-offline')
  reopenFail.set('pane-folder', { status: 409, json: { error: 'That folder no longer exists on studio.', code: 'folder_gone' } })
  reopenFail.set('pane-unavail', { status: 409, json: { error: "reet couldn't open a shell in that folder.", code: 'folder_unavailable' } })
}
async function openStates() {
  await page.goto(`${base}/desks/desk-states`)
  await expect(page.getByRole('heading', { name: 'after reboot', level: 1 })).toBeVisible()
}
/** A pane's card: its state, its tag, its heading (a real heading) and its main action. */
async function expectCard(id, state, tag, heading, primary) {
  await expect(pane(id)).toHaveAttribute('data-state', state)
  await expect(pane(id).locator('.tag')).toHaveText(tag)
  await expect(pane(id).getByRole('heading', { name: heading, exact: true })).toBeVisible()
  await expect(pane(id).locator('.btn.primary')).toHaveText(primary)
}

async function paneLogPart() {
  // ── Log output to a file: the pane's switch, its first-time confirmation, the header's word, and an old machine ──
  const logOf = id => logCalls.filter(c => c.id === id).map(c => c.action)
  const menuButton = page.getByRole('button', { name: 'Actions for reet' })
  const item = page.getByRole('menuitemcheckbox', { name: 'Log output to a file' })
  const word = pane('pane-deploy').locator('.ph .log')
  const dialog = page.getByRole('dialog', { name: 'Log this pane’s output?' })
  const shot = async name => { if (shots) { await mkdir(shots, { recursive: true }); await page.waitForTimeout(300); await page.screenshot({ path: `${shots}/${name}.png` }) } }
  reset()
  machines[0].capabilities.paneLog = true
  if (shots) await page.setViewportSize({ width: 1440, height: 900 })
  await openDesk()
  await page.evaluate(() => localStorage.removeItem('reet-desk-log-confirmed'))
  await attached(['sess-deploy'])
  // The page asks once whether a log runs; nothing is switched on by opening a desk.
  await expect.poll(() => logOf('sess-deploy')).toEqual(['status'])
  await expect(word).toHaveCount(0)
  await menuButton.click()
  await expect(item).toBeEnabled()
  await expect(item).toHaveAttribute('aria-checked', 'false')
  await expect(page.locator('.menu-hint')).toHaveCount(0)
  await shot('desk-log-menu-light')
  // The first time, a dialog says what is written and where; Cancel switches nothing on and is not remembered.
  await item.click()
  await expect(dialog).toBeVisible()
  await expect(dialog.locator('.say')).toHaveText('Everything printed in this pane, secrets included, is written to a file in ~/.reet/desks/logs on studio, until you switch it off, the shell ends or the file reaches 64 MiB.')
  await shot('desk-log-confirm-light')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(menuButton).toBeFocused()
  await menuButton.click()
  await item.click()
  await expect(dialog).toBeVisible()
  expect(logOf('sess-deploy')).toEqual(['status'])
  await dialog.getByRole('button', { name: 'Start logging' }).click()
  await expect.poll(() => logOf('sess-deploy')).toEqual(['status', 'on'])
  // The header says it is logging, beside the status, and names the file on hover.
  await expect(word).toHaveText('Logging')
  await expect(word).toHaveAttribute('title', '/home/dev/.reet/desks/logs/sess-deploy-20261129T100000Z.log')
  await shot('desk-log-header-light')
  await menuButton.click()
  await expect(item).toHaveAttribute('aria-checked', 'true')
  await expect(page.locator('.menu-hint')).toHaveText('Writing to ~/.reet/desks/logs/sess-deploy-20261129T100000Z.log on studio.')
  await shot('desk-log-menu-on-light')
  // Switching it off asks nothing; switching it on again does not ask a second time.
  await item.click()
  await expect.poll(() => logOf('sess-deploy')).toEqual(['status', 'on', 'off'])
  await expect(word).toHaveCount(0)
  await menuButton.click()
  await item.click()
  await expect.poll(() => logOf('sess-deploy')).toEqual(['status', 'on', 'off', 'on'])
  await expect(dialog).toHaveCount(0)
  await expect(word).toHaveText('Logging')
  // A refusal is said in the pane, and the word stays as the machine last said.
  await page.route('**/api/v2/terminal/sessions/sess-deploy/log', route => route.fulfill({ status: 409, json: { error: 'That machine could not log this pane’s output.', code: 'pane_log_failed' } }), { times: 1 })
  await menuButton.click()
  await item.click()
  await expect(pane('pane-deploy').locator('.note[role=status]')).toHaveText('That machine could not log this pane’s output.')
  await expect(word).toHaveText('Logging')
  // A log that stopped at its cap is said in the header and in the pane.
  logs.set('sess-deploy', { on: false, full: true, path: '/home/dev/.reet/desks/logs/sess-deploy-20261129T100000Z.log', bytes: 64 * 1024 * 1024 })
  await openDesk()
  await expect(word).toHaveText('Log full')
  await expect(pane('pane-deploy').locator('.note[role=status]')).toHaveText('Logging stopped: the file reached 64 MiB. Switch it on again to start a new file.')
  await shot('desk-log-full-light')
  console.log('ok - Log output to a file asks the first time, shows Logging in the header, and says when it stops')

  // An older machine: the switch is there, disabled, with a sentence saying why, and the machine is never asked.
  reset()
  await openDesk()
  await attached(['sess-deploy'])
  await menuButton.click()
  await expect(item).toBeDisabled()
  // It is drawn as switched off for good: not in the colour of an item that can be pressed.
  const inkOf = locator => locator.evaluate(el => getComputedStyle(el).color)
  expect(await inkOf(item)).not.toBe(await inkOf(page.getByRole('menuitem', { name: 'Rename' })))
  await expect(page.locator('.menu-hint')).toHaveText('reet on studio is too old to log output. Update it there.')
  await shot('desk-log-old-machine-light')
  await page.keyboard.press('Escape')
  await quiet()
  expect(logCalls).toEqual([])
  console.log('ok - a machine too old to log shows the switch disabled and says why')
  if (shots) await page.setViewportSize({ width: 1360, height: 860 })

  // A phone, dark: the word is in view in the header, and the switch is a 44 px target.
  {
    reset()
    machines[0].capabilities.paneLog = true
    logs.set('sess-deploy', { on: true, path: '/home/dev/.reet/desks/logs/sess-deploy-20261129T100000Z.log' })
    profileTheme = 'dark'
    const pc = await browser.newContext({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true, colorScheme: 'dark' })
    const pp = await pc.newPage()
    pp.on('pageerror', error => errors.push(error.message))
    await pp.route('**/api/**', api)
    await pp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
    await pp.goto(`${base}/desks/desk-prod`)
    const phoneWord = pp.locator('.desk-pane[data-pane="pane-deploy"] .ph .log')
    await expect(phoneWord).toHaveText('Logging')
    const box = await phoneWord.boundingBox()
    expect(box.x >= 0 && box.x + box.width <= 390).toBe(true)
    expect(await pp.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    if (shots) { await pp.waitForTimeout(300); await pp.screenshot({ path: `${shots}/desk-log-header-phone-dark.png` }) }
    await pp.getByRole('button', { name: 'Actions for reet' }).click()
    const phoneItem = pp.getByRole('menuitemcheckbox', { name: 'Log output to a file' })
    await expect(phoneItem).toHaveAttribute('aria-checked', 'true')
    expect((await phoneItem.boundingBox()).height).toBeGreaterThanOrEqual(44)
    if (shots) { await pp.waitForTimeout(300); await pp.screenshot({ path: `${shots}/desk-log-menu-phone-dark.png` }) }
    await pc.close()
    profileTheme = 'light'
    console.log('ok - on a phone the header says Logging and the switch is a 44 px target')
  }
}

async function seenPart() {
  // ── A waiting shell on the tab in view is marked seen: the word stops saying Waiting and does not stick ──
  reset()
  sessions = sessions.map(s => s.id === 'sess-deploy' ? { ...s, attention: 'waiting', changedSinceSeen: true, bellAt: now } : s)
  let release
  holdSeen = new Promise(resolve => { release = resolve })
  await newWindow()
  await page.goto(`${base}/desks/desk-prod`)
  await expect(page.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
  const word = pane('pane-deploy').locator('.ph .word')
  // The bell is rung and the tab is in view: the word says Waiting while the seen mark is in flight.
  await expect(word).toHaveText('Waiting')
  await expect.poll(() => seenPosts).toContain('sess-deploy')
  release()
  // Seen: the word follows the session on the refresh the mark asks for, not the 15 second poll.
  await expect(word).toHaveText('Running')
  expect(seenPosts.filter(id => id === 'sess-deploy')).toHaveLength(1)
  await quiet()
  // A desk that loads in a background browser tab marks nothing; brought to the front, it clears the bell.
  sessions = sessions.map(s => s.id === 'sess-deploy' ? { ...s, attention: 'waiting', changedSinceSeen: true, bellAt: now } : s)
  seenPosts = []
  const hidden = await context.newPage()
  hidden.on('pageerror', error => errors.push(error.message))
  await hidden.addInitScript(() => {
    let state = 'hidden'
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => state === 'hidden' })
    window.showPage = () => { state = 'visible'; document.dispatchEvent(new Event('visibilitychange')) }
  })
  await hidden.route('**/api/**', api)
  await hidden.routeWebSocket('**/api/v2/terminal/socket', socketStub)
  await hidden.goto(`${base}/desks/desk-prod`)
  await expect(hidden.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
  await hidden.waitForTimeout(700)
  expect(seenPosts).toHaveLength(0)
  await hidden.evaluate(() => window.showPage())
  await expect.poll(() => seenPosts).toContain('sess-deploy')
  await hidden.close()
  console.log('ok - a waiting shell on the tab in view is marked seen and its word stops saying Waiting')
}

async function commandBarPart() {
  // ── the command bar: the next actions, completion, and Run in the focused pane's shell ──
  reset()
  machines[0].capabilities.commandHistory = true
  histories.set('sess-deploy', { entries: [{ command: 'git status', source: 'bash' }, { command: 'go test ./...', source: 'bash' }], sources: [], truncated: false, skipped: 0 })
  savedList = [{ id: 'c1', name: 'Disk', command: 'df -h', description: '', revision: 1 }]
  folders = new Map([['/home/dev/PROD_reet', ['.git', 'cmd', 'web']], ['/home/dev/PROD_reet/web', ['src', 'tests']]])
  await openDesk()
  const bar = page.getByRole('form', { name: 'Command bar for reet' })
  const field = bar.getByRole('combobox'), labels = bar.locator('[role=option] .command')
  // The bar is drawn inside the focused pane's terminal area, not under the panes as a whole.
  expect(await bar.evaluate(el => el.closest('.desk-pane')?.getAttribute('data-pane'))).toBe('pane-deploy')
  expect(await page.locator('.desk-screen > form[aria-label^="Command bar"]').count()).toBe(0)
  await expect(field).toHaveAttribute('aria-expanded', 'false')
  // Off until the terminal connects: a focus before that is lost.
  await expect(field).toBeEnabled()
  await field.focus()
  // Empty: the folders of the shell's folder to cd into, then the commands run lately and saved.
  await expect(labels).toHaveText(['cd cmd/', 'cd web/', 'cd ..', 'git status', 'go test ./...', 'df -h'])
  // Alt+Shift+K moves from the terminal to the bar; Tab takes the suggestion and runs nothing.
  await pane('pane-deploy').locator('textarea').focus()
  await page.keyboard.press('Alt+Shift+K')
  await expect(field).toBeFocused()
  await field.fill('git s')
  await expect(labels).toHaveText(['git status'])
  await field.press('Escape')
  await expect(field).toBeFocused()
  await expect(field).toHaveAttribute('aria-expanded', 'false')
  await field.press('ArrowDown')
  await expect(labels).toHaveText(['git status'])
  expect(sent('sess-deploy')).toBe('')
  // Arrow Down chooses the row, and Enter takes it rather than running a line that is not finished.
  await field.press('ArrowDown')
  await field.press('Enter')
  await expect(field).toHaveValue('git status')
  await expect(field).toHaveAttribute('aria-expanded', 'false')
  expect(sent('sess-deploy')).toBe('')
  // A plain-English line the shell cannot complete is offered to Gaffer instead. Asking Gaffer answers above the bar
  // without opening its chat panel; the line leaves the bar only once accepted and nothing is run.
  gafferReply = 'Try this:\n```sh\nclear\n```'
  await field.fill('clear some space')
  await expect(labels).toHaveText(['Ask Gaffer to do this'])
  const gaffer = bar.getByRole('button', { name: 'Gaffer' })
  await expect(gaffer).toBeEnabled()
  await gaffer.click()
  const reply = bar.getByRole('region', { name: "Gaffer's reply" })
  await expect(reply).toContainText('Try this:')
  await expect(page.getByRole('textbox', { name: 'Message Gaffer' })).toHaveCount(0)
  await expect(field).toHaveValue('')
  expect(sent('sess-deploy')).toBe('')
  await page.getByRole('button', { name: 'Close Gaffer reply' }).click()
  await expect(field).toBeFocused()
  await field.fill('')
  await field.pressSequentially('cd w')
  await expect(labels).toHaveText(['web/'])
  await page.keyboard.press('Tab')
  await expect(field).toHaveValue('cd web/')
  // The folder just named offers its own folders.
  await expect(labels).toHaveText(['src/', 'tests/'])
  expect(sent('sess-deploy')).toBe('')
  if (shots) {
    await page.screenshot({ path: `${shots}/desk-command-bar-light.png` })
    await page.evaluate(() => { document.documentElement.dataset.theme = 'dark' })
    await page.screenshot({ path: `${shots}/desk-command-bar-dark.png` })
    await page.evaluate(() => { document.documentElement.dataset.theme = 'light' })
  }
  // Enter types the line and Enter into the focused pane's shell, once, and the bar keeps the keyboard.
  await page.keyboard.press('Enter')
  await expect.poll(() => sent('sess-deploy')).toBe('cd web/\r')
  await expect(field).toHaveValue('')
  await expect(field).toBeFocused()
  // What the bar ran is the first command offered; a press on a suggestion fills the field and runs nothing.
  await expect(labels).toHaveText(['cd cmd/', 'cd web/', 'cd ..', 'cd web/', 'git status', 'go test ./...', 'df -h'].filter((x, i, all) => all.indexOf(x) === i))
  await labels.filter({ hasText: 'git status' }).click()
  await expect(field).toHaveValue('git status')
  await expect(field).toBeFocused()
  await quiet()
  expect(sent('sess-deploy')).toBe('cd web/\r')
  if (shots) {
    await field.fill('')
    await page.screenshot({ path: `${shots}/desk-command-bar-next-light.png` })
    await field.fill('git status')
  }
  // Once the suggestions are closed, Esc gives the keyboard back to the terminal.
  await expect(field).toHaveAttribute('aria-expanded', 'false')
  await page.keyboard.press('Escape')
  await expect(pane('pane-deploy').locator('textarea')).toBeFocused()
  // The bar is rebuilt when the focus moves pane, so a line is not kept from one shell to the next.
  await tab('logs').click()
  await expect(page.getByRole('form', { name: 'Command bar for platform logs' }).getByRole('combobox')).toHaveValue('')
  await tab('deploy').click()
  await expect(field).toHaveValue('')
  // With nothing typed the button opens the chat rather than handing a line over.
  await expect(bar.getByRole('button', { name: 'Gaffer' })).toBeEnabled()
  await expect(bar.getByRole('button', { name: 'Gaffer' })).toHaveAttribute('title', 'Type what you want Gaffer to do first')
  // A touch phone gets a tap-sized list inside the pane, not hardware keyboard hints.
  {
    const desk = desks.get('desk-prod'), mobileDesk = structuredClone(desk)
    mobileDesk.id = 'desk-phone-command'
    mobileDesk.doc.tabs[0].panes['pane-deploy'].session = 'sess-phone-command'
    desks.set(mobileDesk.id, mobileDesk)
    sessions.push(running('sess-phone-command', 'reet'))
    histories.set('sess-phone-command', histories.get('sess-deploy'))
    const phone = await browser.newContext({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true })
    const pp = await phone.newPage()
    pp.on('pageerror', error => errors.push(error.message))
    await pp.route('**/api/**', api)
    await pp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
    await pp.goto(`${base}/desks/desk-phone-command`)
    const phoneField = pp.getByRole('combobox', { name: 'Command to run in reet' })
    await expect(phoneField).toBeEnabled()
    await phoneField.tap()
    await phoneField.fill('git s')
    const match = pp.getByRole('option', { name: 'git status Recent' })
    await expect(match).toBeVisible()
    const matchBox = await match.boundingBox()
    expect(matchBox.height).toBeGreaterThanOrEqual(44)
    expect(matchBox.x >= 0 && matchBox.x + matchBox.width <= 390).toBe(true)
    await expect(pp.locator('.popup .keys')).not.toBeVisible()
    if (shots) await pp.screenshot({ path: `${shots}/desk-command-bar-phone.png` })
    await match.tap()
    await expect(phoneField).toHaveValue('git status')
    await expect(phoneField).toBeFocused()
    expect(sent('sess-phone-command')).toBe('')
    await phone.close()
  }
  // A pane with no shell running has a bar that says so and takes nothing.
  sessions = sessions.map(x => x.id === 'sess-logs' ? { ...x, state: 'exited', exitCode: 0 } : x)
  await tab('logs').click()
  const logsBar = page.getByRole('form', { name: 'Command bar for platform logs' })
  await expect(logsBar.getByRole('combobox')).toBeDisabled()
  expect(await logsBar.evaluate(el => el.closest('.desk-pane')?.getAttribute('data-pane'))).toBe('pane-logs')
  // Only the focused pane of a split draws a bar: it moves with the focus and leaves no copy behind.
  reset()
  await openSplit()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  await quiet()
  await pane('pane-a').locator('.xterm').click()
  await expect(page.locator('form.cbar')).toHaveCount(1)
  await expect(pane('pane-a').locator('form.cbar')).toHaveCount(1)
  await expect(pane('pane-b').locator('form.cbar')).toHaveCount(0)
  await pane('pane-b').locator('.xterm').click()
  await expect(page.locator('form.cbar')).toHaveCount(1)
  await expect(pane('pane-b').locator('form.cbar')).toHaveCount(1)
  await expect(pane('pane-a').locator('form.cbar')).toHaveCount(0)
  // A narrow split wraps the bar inside its pane rather than clipping its Run button off the end.
  await page.setViewportSize({ width: 800, height: 860 })
  await openSplit('tab-four')
  await quiet()
  const box = await pane('pane-d1').boundingBox(), run = await pane('pane-d1').getByRole('button', { name: 'Run' }).boundingBox()
  expect(run.x + run.width).toBeLessThanOrEqual(box.x + box.width + 1)
  await page.setViewportSize({ width: 1360, height: 860 })
  await quiet()
  expect(errors).toEqual([])
  console.log('ok - the command bar offers the next actions, completes a folder and runs only on Enter')
}


async function gafferDraftPart() {
  // ── Gaffer answers inline from the Desk command bar, and a chosen command is pasted without Enter ──
  reset()
  const lab = 'connector-lab0000000001'
  machines.push({ agentId: lab, host: 'lab', ready: true, serverEnabled: true, capabilities: { ...machines[0].capabilities } })
  sessions = sessions.map(s => s.id === 'sess-logs' ? { ...s, agentId: lab } : s)
  desks.get('desk-prod').doc.tabs[1].panes['pane-logs'].host = lab
  gafferReply = 'Try these:\n```bash\ndu -sh /var/log/* | sort -h\n: > app.log\n```'
  await openDesk()
  const barOf = name => page.getByRole('form', { name: `Command bar for ${name}` })
  const field = barOf('reet').getByRole('combobox')
  await field.fill('clear log disk space')
  await barOf('reet').getByRole('button', { name: 'Gaffer', exact: true }).click()
  await expect(page.getByRole('textbox', { name: 'Message Gaffer' })).toHaveCount(0)
  const reply = barOf('reet').getByRole('region', { name: "Gaffer's reply" })
  await expect(reply).toBeVisible()
  await expect(reply).toContainText('Try these:')
  await expect(field).toHaveValue('')
  const command = reply.getByRole('button', { name: 'Paste du -sh /var/log/* | sort -h into the terminal' })
  await expect(command).toBeVisible()
  await command.click()
  await expect.poll(() => sent('sess-deploy')).toBe('du -sh /var/log/* | sort -h')
  await expect(reply).toHaveCount(0)
  await expect(pane('pane-deploy').locator('textarea')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect.poll(() => sent('sess-deploy')).toBe('du -sh /var/log/* | sort -h\r')
  // Another shell asks its own conversation and never opens the chat panel.
  await tab('logs').click()
  const logsBar = barOf('platform logs')
  await logsBar.getByRole('combobox').fill('tail the api log')
  await logsBar.getByRole('button', { name: 'Gaffer', exact: true }).click()
  const logsReply = logsBar.getByRole('region', { name: "Gaffer's reply" })
  await expect(logsReply).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Message Gaffer' })).toHaveCount(0)
  await logsReply.getByRole('button', { name: 'Close Gaffer reply' }).click()
  await expect(logsReply).toHaveCount(0)
  // Touch phone: the reply and its commands take a tap.
  {
    reset()
    gafferReply = 'Try this:\n```sh\nclear\n```'
    const phone = await browser.newContext({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true })
    const pp = await phone.newPage()
    pp.on('pageerror', error => errors.push(error.message))
    await pp.route('**/api/**', api)
    await pp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
    await pp.goto(`${base}/desks/desk-prod`)
    await expect(pp.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
    await pp.getByRole('tab', { name: 'deploy', exact: true }).click()
    const phoneBar = pp.getByRole('form', { name: 'Command bar for reet' })
    await expect(phoneBar.getByRole('combobox')).toBeEnabled()
    await phoneBar.getByRole('combobox').fill('clear the log')
    await phoneBar.getByRole('button', { name: 'Gaffer', exact: true }).tap()
    const phoneReply = phoneBar.getByRole('region', { name: "Gaffer's reply" })
    await expect(phoneReply).toBeVisible()
    const phoneCommand = phoneReply.getByRole('button', { name: 'Paste clear into the terminal' })
    const box = await phoneCommand.boundingBox()
    expect(box.height).toBeGreaterThanOrEqual(44)
    expect(box.x >= 0 && box.x + box.width <= 390).toBe(true)
    await phoneCommand.tap()
    await expect.poll(() => sent('sess-deploy')).toBe('clear')
    await phone.close()
  }
  machines.splice(1)
  expect(errors).toEqual([])
  console.log('ok - Gaffer answers inline and pastes a chosen command into the terminal without running it')
}

async function terminalTargetsPart() {
  reset()
  const other = 'b'.repeat(agent.length)
  machines.push({ ...machines[0], agentId: other, host: 'db-prod' })
  const sample = (agentId, host, cpu, fresh) => ({
    agentId, host, state: 'online',
    storage: [{ pressure: 'low', bytes: { availableBytes: { value: 2 ** 30 } } }],
    connection: { connected: true, reportFresh: fresh, reportAt: Date.now() - (fresh ? 0 : 120_000),
      report: { cpuPercent: { value: cpu }, memory: { totalBytes: { value: 100 }, availableBytes: { value: 25 } },
        disk: { totalBytes: { value: 100 }, availableBytes: { value: 40 } }, scope: 'host' } },
  })
  resourceMachines = [sample(agent, 'studio', 24, true), sample(other, 'db-prod', 83, false)]
  const old = desks.get('desk-prod').doc.tabs[1].panes['pane-logs']
  old.host = other; old.dir = '/home/dev/remote-logs'; old.dirAt = Date.now()
  await openDesk()
  const local = page.getByRole('region', { name: 'Terminal target and resources for studio' })
  await expect(local).toContainText('24%')
  await expect(local).toContainText('75%')
  await expect(local).toContainText('60%')
  await expect(local).toHaveAttribute('data-state', 'Normal usage')
  await pickMore('Split on another machine…')
  const dialog = page.getByRole('dialog', { name: 'Split on another machine' })
  await expect(dialog.getByLabel('Machine')).toHaveValue(other)
  await expect(dialog.getByLabel('Machine').getByRole('option')).toHaveCount(1)
  await expect(dialog.getByRole('textbox', { name: 'Folder' })).toHaveValue('')
  await dialog.getByRole('button', { name: 'Use last folder: /home/dev/remote-logs' }).click()
  await expect(dialog.getByRole('textbox', { name: 'Folder' })).toHaveValue('/home/dev/remote-logs')
  await dialog.getByRole('radio', { name: 'Below' }).check()
  createFail.push({ status: 503, json: { error: 'Not reporting' } })
  await dialog.getByRole('button', { name: 'Open pane' }).click()
  await expect(dialog.getByRole('alert')).toHaveText('db-prod is not reporting. Try again once it is back.')
  await expect(dialog.getByRole('textbox', { name: 'Folder' })).toHaveValue('/home/dev/remote-logs')
  if (shots) await page.screenshot({ path: `${shots}/desk-cross-host-split.png` })
  await dialog.getByRole('button', { name: 'Try again' }).click()
  await expect(dialog).toHaveCount(0)
  await expect.poll(() => lastDoc()?.tabs.find(t => t.id === 'tab-deploy')?.root.split).toBe('down')
  expect(creates.at(-1)).toMatchObject({ agentId: other, dir: '/home/dev/remote-logs' })
  expect(creates).toHaveLength(2)
  expect(creates[0].requestId).toBe(creates[1].requestId)
  const remote = page.getByRole('region', { name: 'Terminal target and resources for db-prod' })
  await expect(remote).toContainText('~/remote-logs')
  await expect(remote).toContainText('83%')
  await expect(remote).toContainText('Last known')
  await expect(remote).not.toContainText('24%')
  await expect(page.locator('.desk-pane .machine[title="Machine: studio"]')).toBeVisible()
  await expect(page.locator('.desk-pane .machine[title="Machine: db-prod"]')).toBeVisible()

  // Polling changes the data without a page refresh. Samples stay scoped to the focused machine.
  const livePage = await context.newPage()
  livePage.on('pageerror', error => errors.push(error.message))
  await livePage.route('**/api/**', api)
  await livePage.routeWebSocket('**/api/v2/terminal/socket', socketStub)
  await livePage.clock.install()
  await livePage.goto(`${base}/desks/desk-prod`)
  const liveBand = livePage.getByRole('region', { name: 'Terminal target and resources for db-prod' })
  await expect(liveBand).toHaveAttribute('data-state', 'Last known')
  await expect(liveBand.getByRole('link', { name: /Check disk space/ })).toHaveCount(0)
  resourceMachines[1] = sample(other, 'db-prod', 86, true)
  await livePage.clock.fastForward(11_000)
  await expect(liveBand).toHaveAttribute('data-state', 'High usage')
  await expect(liveBand.locator('[data-level="High"] dd')).toContainText('86%')
  await expect(liveBand.getByRole('link', { name: /Check disk space/ })).toContainText('1.0 GiB free')
  resourceMachines[1] = sample(other, 'db-prod', 96, true)
  resourceMachines[1].storage[0].inodes = { totalBytes: { value: 100 }, availableBytes: { value: 2 } }
  await livePage.clock.fastForward(11_000)
  await expect(liveBand).toContainText('2 inodes free')
  await expect(liveBand).toHaveAttribute('data-state', 'Critical usage')
  await expect(liveBand.locator('[data-level="Critical"] dd')).toContainText('96%')
  await livePage.emulateMedia({ reducedMotion: 'reduce' })
  expect(await liveBand.locator('.meter > span').first().evaluate(el => getComputedStyle(el).transitionDuration)).toBe('0s')
  await livePage.emulateMedia({ reducedMotion: null })
  if (shots) {
    await livePage.screenshot({ path: `${shots}/desk-target-light.png` })
    await livePage.evaluate(() => { document.documentElement.dataset.theme = 'dark' })
    await livePage.screenshot({ path: `${shots}/desk-target-dark.png` })
    await livePage.evaluate(() => { document.documentElement.dataset.theme = 'light' })
  }
  await livePage.close()
  expect(errors).toEqual([])
  console.log('ok - split on another host uses a per-host folder and follows the correct resource sample')
}

// ── the desk in one row, with a status bar ──
const ROW_PAGE = { viewport: { width: 1440, height: 900 } }
async function rowPage(options) {
  const context = await browser.newContext(options)
  const p = await context.newPage()
  p.on('pageerror', error => errors.push(error.message))
  await p.route('**/api/**', api)
  await p.routeWebSocket('**/api/v2/terminal/socket', socketStub)
  return { context, p }
}
const TOP = p => p.locator('.desk-pane:visible .xterm-screen').first().evaluate(el => Math.round(el.getBoundingClientRect().top))
// ── The side panel: machines, running sessions and saved commands beside a desk ──
async function panelPart() {
  const other = 'b'.repeat(agent.length)
  const panelOf = p => p.getByRole('complementary', { name: 'Machines, sessions and commands' })
  const withPi = () => { machines.push({ ...machines[0], agentId: 'agent-pi', host: 'pi-rack', ready: false }, { ...machines[0], agentId: other, host: 'hetzner-01' }) }

  // Machines: a click opens a shell in the folder last used there, once, however fast it is pressed.
  {
    reset(); withPi()
    resourceMachines = [{ agentId: agent, host: 'studio', state: 'online', connection: { connected: true, reportFresh: true, reportAt: Date.now(), missedProbes: 0, reconnects: 0, path: '', report: { cpuPercent: { value: 61 }, memory: { totalBytes: { value: 1 }, availableBytes: { value: 1 } }, disk: { totalBytes: { value: 1 }, availableBytes: { value: 1 } }, hostUptimeSeconds: { value: 1 }, scope: 'host' } } }]
    const { context, p } = await rowPage(ROW_PAGE)
    await p.goto(`${base}/desks/desk-split`)
    const side = panelOf(p)
    await expect(side.getByRole('button', { name: /^New shell on / })).toHaveText([/studio.*61%/, /hetzner-01/, /pi-rack.*offline/])
    await side.getByRole('button', { name: 'New shell on studio' }).dblclick()
    await expect(p.locator('.bar').getByRole('tab')).toHaveCount(4)
    expect(creates).toHaveLength(1)
    expect(creates[0]).toMatchObject({ agentId: agent, dir: '/home/dev/PROD_reet' })
    await expect(p.locator('.desk-pane:visible .xterm-screen')).toHaveCount(1)
    // No folder used there from this desk: the home folder, which is no folder sent.
    await side.getByRole('button', { name: 'New shell on hetzner-01' }).click()
    await expect.poll(() => creates.length).toBe(2)
    expect(creates[1].agentId).toBe(other)
    expect(creates[1].dir ?? '').toBe('')
    // A machine that is not reporting says so, and nothing is sent.
    await side.getByRole('button', { name: 'New shell on pi-rack' }).click()
    await expect(p.locator('.notice.bad')).toContainText('pi-rack is not reporting. Try again once it is back.')
    expect(creates).toHaveLength(2)
    await context.close()
  }
  console.log('ok - a machine in the panel opens one shell, and one that is offline says so')

  // The new shell takes the keyboard, so what is typed next goes to it and Space does not press the machine again.
  {
    reset(); withPi()
    const { context, p } = await rowPage(ROW_PAGE)
    await p.goto(`${base}/desks/desk-split`)
    const side = panelOf(p)
    await expect(p.locator('.desk-pane')).toHaveCount(3)
    await side.getByRole('button', { name: 'New shell on studio' }).click()
    await expect(p.locator('.desk-pane:visible')).toHaveCount(1)
    await expect(p.locator('.desk-pane.focused:visible textarea')).toBeFocused()
    await p.keyboard.type('ls ')
    await side.getByRole('button', { name: 'New shell on hetzner-01' }).hover()
    await side.getByRole('button', { name: 'Split with a shell on hetzner-01' }).click()
    await expect(p.locator('.desk-pane:visible')).toHaveCount(2)
    await expect(p.locator('.desk-pane.focused:visible textarea')).toBeFocused()
    await expect(p.locator('.desk-pane.focused:visible')).toContainText('hetzner-01')
    await p.keyboard.type(' ')
    expect(creates).toHaveLength(2)
    await context.close()
  }
  console.log('ok - a shell started from the panel takes the keyboard')

  // A machine that gave no answer is asked about the same start again, whatever was started or cancelled since.
  {
    reset(); withPi()
    const { context, p } = await rowPage(ROW_PAGE)
    await p.goto(`${base}/desks/desk-split`)
    const side = panelOf(p)
    createFail.push({ status: 504, json: { error: 'No answer' } })
    await side.getByRole('button', { name: 'New shell on studio' }).click()
    await expect(p.locator('.notice.bad')).toContainText('reet will not start a second shell')
    await side.getByRole('button', { name: 'New shell on hetzner-01' }).click()
    await expect.poll(() => creates.length).toBe(2)
    await side.getByRole('button', { name: 'New shell on hetzner-01' }).hover()
    await side.getByRole('button', { name: 'More for hetzner-01' }).click()
    await p.getByRole('menu', { name: 'hetzner-01' }).getByRole('menuitem', { name: 'In a folder…' }).click()
    await expect(p.getByRole('dialog', { name: 'New shell' })).toBeVisible()
    await p.keyboard.press('Escape')
    await expect(p.getByRole('dialog', { name: 'New shell' })).toHaveCount(0)
    await side.getByRole('button', { name: 'New shell on studio' }).click()
    await expect.poll(() => creates.length).toBe(3)
    expect(creates[2]).toMatchObject({ agentId: agent, requestId: creates[0].requestId, deskPane: creates[0].deskPane })
    await context.close()
  }
  console.log('ok - a machine pressed again after no answer starts no second shell')

  // A desk left with a question open leaves it behind, and the machine New shell was opened for.
  {
    reset(); withPi()
    const { context, p } = await rowPage(ROW_PAGE)
    await p.goto(`${base}/desks/desk-prod`)
    const toSplit = async () => {
      await p.getByRole('button', { name: 'prod deploy, switch desk' }).click()
      await p.getByRole('menuitem', { name: 'split desk' }).click()
      await expect(p.getByRole('heading', { name: 'split desk', level: 1 })).toBeAttached()
    }
    const back = async () => { await p.goBack(); await expect(p.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeAttached() }
    await toSplit()
    await panelOf(p).getByRole('region', { name: 'Running elsewhere' }).getByRole('button', { name: /logs/ }).click()
    await expect(p.getByRole('dialog', { name: 'Move “logs” here?' })).toBeVisible()
    await back()
    await expect(p.getByRole('dialog', { name: 'Move “logs” here?' })).toHaveCount(0)
    await toSplit()
    await panelOf(p).getByRole('button', { name: 'New shell on hetzner-01' }).hover()
    await panelOf(p).getByRole('button', { name: 'More for hetzner-01' }).click()
    await p.getByRole('menu', { name: 'hetzner-01' }).getByRole('menuitem', { name: 'In a folder…' }).click()
    await expect(p.getByRole('dialog', { name: 'New shell' }).getByLabel('Machine')).toHaveValue(other)
    await back()
    await p.getByRole('button', { name: 'New tab' }).click()
    await p.getByRole('menu', { name: 'New tab' }).getByRole('menuitem', { name: 'New shell…' }).click()
    await expect(p.getByRole('dialog', { name: 'New shell' }).getByLabel('Machine')).toHaveValue(agent)
    await context.close()
  }
  console.log('ok - a desk that is left keeps no question open')

  // The folder has gone: once more, in the home folder, and it says so. So does a machine too old to choose a folder.
  for (const [status, code] of [[422, 'folder_unavailable'], [409, 'shell_dir_unsupported']]) {
    reset()
    const { context, p } = await rowPage(ROW_PAGE)
    await p.goto(`${base}/desks/desk-split`)
    // What the server says for a folder that is gone or outside the home folder (terminal_launch_test.go).
    createFail.push({ status, json: { error: "That folder isn't available on that machine.", code } })
    await panelOf(p).getByRole('button', { name: 'New shell on studio' }).click()
    await expect(p.locator('.notice', { hasText: 'That folder could not be opened, so this shell is in the home folder.' })).toBeVisible()
    expect(creates).toHaveLength(2)
    expect(creates[0].dir).toBe('/home/dev/PROD_reet')
    expect(creates[1].dir ?? '').toBe('')
    expect(creates[1].requestId).not.toBe(creates[0].requestId)
    await expect(p.locator('.bar').getByRole('tab')).toHaveCount(4)
    await context.close()
  }
  console.log('ok - a folder that has gone falls back to the home folder and says so')

  // Split, and the row's menu.
  {
    reset(); withPi()
    const { context, p } = await rowPage(ROW_PAGE)
    await p.goto(`${base}/desks/desk-split`)
    const side = panelOf(p)
    await expect(p.locator('.desk-pane')).toHaveCount(3)
    await side.getByRole('button', { name: 'New shell on hetzner-01' }).hover()
    await side.getByRole('button', { name: 'Split with a shell on hetzner-01' }).click()
    await expect(p.locator('.desk-pane')).toHaveCount(4)
    expect(creates).toHaveLength(1)
    expect(creates[0].agentId).toBe(other)
    await side.getByRole('button', { name: 'More for hetzner-01' }).click()
    const menu = p.getByRole('menu', { name: 'hetzner-01' })
    await expect(menu.getByRole('menuitem')).toHaveText(['In a folder…', 'Start an agent…', 'Open machine page'])
    await menu.getByRole('menuitem', { name: 'In a folder…' }).click()
    const dialog = p.getByRole('dialog', { name: 'New shell' })
    await expect(dialog.getByLabel('Machine')).toHaveValue(other)
    await p.keyboard.press('Escape')
    await expect(side.getByRole('button', { name: 'More for hetzner-01' })).toBeFocused()
    await context.close()
  }
  console.log('ok - a machine in the panel splits the pane and has a menu')

  // Running elsewhere: what needs the person first, a session on another desk asks before it moves.
  {
    reset()
    sessions.push({ ...running('sess-loose', 'loose shell'), updatedAt: now + 5 }, { ...running('sess-refactor', 'Refactor the queue'), tool: 'claude', updatedAt: now + 4 },
      { ...running('sess-pay', 'Make payment retries safe'), tool: 'claude', attention: 'waiting', pendingPermission: { permissionId: 'p1' }, updatedAt: now }, { ...running('sess-chat', 'A chat'), structured: true, tool: 'claude' })
    const { context, p } = await rowPage(ROW_PAGE)
    await p.goto(`${base}/desks/desk-split`)
    const elsewhere = panelOf(p).getByRole('region', { name: 'Running elsewhere' })
    await expect(elsewhere.getByRole('button').first()).toContainText('Make payment retries safe')
    await expect(elsewhere.getByRole('button').first()).toContainText('Needs you')
    await expect(elsewhere.getByText('A chat')).toHaveCount(0)
    // A plain shell stands under its machine, and is not said twice.
    await expect(elsewhere.getByText('loose shell')).toHaveCount(0)
    await expect(panelOf(p).getByRole('region', { name: 'Machines' }).getByRole('button', { name: 'Open loose shell' })).toBeVisible()
    await panelOf(p).getByRole('button', { name: 'Open loose shell' }).click()
    await expect(p.getByRole('tab', { name: 'loose shell' })).toHaveAttribute('aria-selected', 'true')
    expect(creates).toEqual([])
    if (shots) for (const theme of ['light', 'dark']) { await p.evaluate(t => { document.documentElement.dataset.theme = t }, theme); await p.waitForTimeout(400); await p.screenshot({ path: `${shots}/desk-panel-1440-${theme}.png` }) }
    // One that is on another desk names it, and asks.
    const logs = elsewhere.getByRole('button', { name: /logs/ })
    await expect(logs).toContainText('on “prod deploy”')
    await logs.click()
    const ask = p.getByRole('dialog', { name: 'Move “logs” here?' })
    await ask.getByRole('button', { name: 'Cancel' }).click()
    await expect(p.getByRole('tab', { name: 'logs' })).toHaveCount(0)
    await logs.click()
    await ask.getByRole('button', { name: 'Move here' }).click()
    await expect(p.getByRole('tab', { name: 'logs' })).toHaveAttribute('aria-selected', 'true')
    expect(desks.get('desk-prod').doc.tabs.flatMap(t => Object.values(t.panes)).some(x => x.session === 'sess-logs')).toBe(false)
    await context.close()
  }
  console.log('ok - sessions running elsewhere are added from the panel, and one on another desk asks first')

  // Saved commands are put on the line and not run; opening and closing the panel keeps the shell and sends one size.
  {
    reset(); savedList = [{ id: 'c1', name: 'Tail the app log', command: 'tail -f app.log', description: '', version: 1, createdAt: 1, updatedAt: 1 }]
    const { context, p } = await rowPage(ROW_PAGE)
    await p.goto(`${base}/desks/desk-split`)
    await expect(p.locator('.desk-pane .xterm-screen')).toHaveCount(3)
    await attached(['sess-a', 'sess-b', 'sess-c'])
    await panelOf(p).getByRole('button', { name: 'Tail the app log' }).click()
    await expect.poll(() => sent('sess-a')).toContain('tail -f app.log')
    expect(sent('sess-a')).not.toMatch(/[\r\n]/)
    await expect(p.locator('.desk-pane[data-pane="pane-a"] textarea')).toBeFocused()
    await p.waitForTimeout(700)
    const record = sockets.get('sess-a')
    record.resizes.length = 0
    const toggle = p.getByRole('button', { name: 'Side panel' })
    await toggle.click()
    await expect(panelOf(p)).toHaveCount(0)
    await expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await p.waitForTimeout(700)
    expect(record.resizes).toHaveLength(1)
    await toggle.click()
    await expect(panelOf(p)).toBeVisible()
    await p.waitForTimeout(700)
    expect(record.resizes).toHaveLength(2)
    expect(record.closed).toBe(false)
    expect(sockets.get('sess-a')).toBe(record)
    // Closed stays closed on the next visit, here and on Sessions: one saved layout.
    await toggle.click()
    await p.reload()
    await expect(p.locator('.desk-pane .xterm-screen')).toHaveCount(3)
    await expect(panelOf(p)).toHaveCount(0)
    expect(await p.evaluate(() => JSON.parse(localStorage.getItem('reet-terminal-layout:1')).mode)).toBe('closed')
    await context.close()
  }
  console.log('ok - a saved command waits on the line, and the panel opens and closes without touching the shells')

  // The mini rail, and a template, which starts nothing.
  {
    reset(); withPi()
    const { context, p } = await rowPage(ROW_PAGE)
    await p.addInitScript(() => localStorage.setItem('reet-terminal-layout:1', '{"open":false,"mode":"mini","width":248}'))
    await p.goto(`${base}/desks/desk-split`)
    await expect(panelOf(p)).toBeVisible()
    expect(Math.round((await panelOf(p).boundingBox()).width)).toBe(64)
    await expect(panelOf(p).getByRole('button', { name: 'New shell on studio' })).toBeVisible()
    await panelOf(p).getByRole('button', { name: 'Expand the panel' }).click()
    await expect.poll(async () => Math.round((await panelOf(p).boundingBox()).width)).toBe(248)
    desks.set('desk-split', { ...desks.get('desk-split'), template: true })
    await p.reload()
    await expect(panelOf(p).getByRole('button', { name: 'New shell on studio' })).toBeDisabled()
    await context.close()
  }
  console.log('ok - the panel shrinks to a rail, and a template starts nothing from it')
}

async function rowPart() {
  // Opening a desk settles in one go: a shell being restored does not move the text, and nothing is listed in the panel
  // before it is known where it belongs.
  {
    reset(); promptDelay = 250
    const { context, p } = await rowPage(ROW_PAGE)
    await p.addInitScript(() => {
      window.__seen = { tops: [], loose: [] }
      const look = () => {
        const x = document.querySelector('.desk-pane[data-pane="pane-a"] .xterm-screen'), top = x && Math.round(x.getBoundingClientRect().top)
        if (top && !window.__seen.tops.includes(top)) window.__seen.tops.push(top)
        for (const b of document.querySelectorAll('.shells button')) if (!window.__seen.loose.includes(b.textContent)) window.__seen.loose.push(b.textContent)
        requestAnimationFrame(look)
      }
      requestAnimationFrame(look)
    })
    holdList = new Promise(resolve => setTimeout(resolve, 600))
    await p.goto(`${base}/desks/desk-split`)
    await expect(p.getByRole('region', { name: 'Running elsewhere' })).toBeVisible()
    await expect(p.locator('.desk-pane[data-pane="pane-a"]')).toContainText('dev@studio')
    await quiet()
    holdList = null
    const seen = await p.evaluate(() => window.__seen)
    expect(seen.tops, 'the terminal text stays where it first was').toHaveLength(1)
    expect(seen.loose, 'a shell on another desk is never offered as a loose one').toEqual([])
    await context.close()
  }
  console.log('ok - a desk opens without its text moving or its panel changing its mind')

  // Terminal text starts high on the page, under one row and the pane's own header.
  {
    reset()
    const { context, p } = await rowPage(ROW_PAGE)
    await p.goto(`${base}/desks/desk-split`)
    await expect(p.locator('.desk-pane .xterm-screen')).toHaveCount(3)
    expect(await TOP(p), 'terminal text starts at').toBeLessThanOrEqual(140)
    await expect(p.getByRole('toolbar')).toHaveCount(1)
    const bar = p.getByRole('toolbar', { name: 'Terminal tools for alpha' })
    for (const name of ['Search', 'Compose', 'Saved commands', 'Recent history', 'Split right', 'Split down', 'Zoom', 'Layout', 'More actions'])
      await expect(bar.getByRole('button', { name, exact: true }), name).toBeVisible()
    // The status bar at the foot of the page: the machine, the save state and Type in all panes.
    const status = p.locator('.status-bar')
    expect(await status.evaluate(el => Math.round(innerHeight - el.getBoundingClientRect().bottom))).toBe(0)
    await expect(status.getByRole('region', { name: 'Terminal target and resources for studio' })).toBeVisible()
    await expect(status.locator('.save')).toHaveText('Saved')
    const all = status.getByRole('button', { name: 'Type in all panes' })
    await expect(all).toHaveAttribute('aria-pressed', 'false')
    // Its question opens above it, whole.
    await all.click()
    const ask = p.getByRole('dialog', { name: 'Type in all panes?' })
    await expect(ask).toBeInViewport({ ratio: 1 })
    expect((await ask.boundingBox()).y + (await ask.boundingBox()).height).toBeLessThanOrEqual((await status.boundingBox()).y)
    await ask.getByRole('button', { name: 'Cancel' }).click()
    await expect(all).toBeFocused()
    // Everything else is in words behind More actions, whole on the screen.
    await bar.getByRole('button', { name: 'More actions' }).click()
    const menu = p.getByRole('menu', { name: 'More actions' })
    await expect(menu).toBeInViewport({ ratio: 1 })
    for (const [group, names] of [
      ['This pane', ['Earlier output', 'Copy', 'Copy the screen', 'Select text', 'Paste', 'Attach', 'Interrupt', 'Prompts', 'Skills', 'Suggested skills']],
      ['View', ['Theatre view', 'Appearance', 'Keyboard shortcuts']],
      ['This desk', ['Rename', 'Duplicate', 'Save as template', 'Delete']],
    ]) for (const name of names) await expect(inMore(menu.getByRole('group', { name: group }), name), name).toBeVisible()
    await expect(menu.getByRole('menuitemcheckbox', { name: 'Earlier output' })).toHaveAttribute('aria-checked', 'false')
    await expect(menu.getByRole('menuitemcheckbox', { name: 'Type in all panes' })).toHaveAttribute('aria-checked', 'false')
    await expect(menu.getByRole('menuitemradio', { name: 'Red' })).toBeVisible()
    if (shots) for (const theme of ['light', 'dark']) { await p.evaluate(t => { document.documentElement.dataset.theme = t }, theme); await p.waitForTimeout(400); await p.screenshot({ path: `${shots}/desk-more-1440-${theme}.png` }) }
    // With room for it, what the row draws is not repeated.
    await expect(menu.getByRole('menuitem', { name: 'Compose' })).toHaveCount(0)
    // One that cannot be used says why.
    await expect(menu.getByRole('menuitem', { name: 'Skills', exact: true })).toHaveAttribute('title', 'Skills are for an agent’s pane.')
    await p.keyboard.press('Escape')
    await expect(bar.getByRole('button', { name: 'More actions' })).toBeFocused()
    // From the menu's last words, Type in all panes asks the same question, and focus goes back to where it came from.
    await p.keyboard.press('Enter')
    await menu.getByRole('menuitemcheckbox', { name: 'Type in all panes' }).click()
    await expect(ask).toBeVisible()
    await p.keyboard.press('Escape')
    await expect(bar.getByRole('button', { name: 'More actions' })).toBeFocused()
    if (shots) for (const theme of ['light', 'dark']) { await p.evaluate(t => { document.documentElement.dataset.theme = t }, theme); await p.waitForTimeout(400); await p.screenshot({ path: `${shots}/desk-row-1440-${theme}.png` }) }
    // Theatre leaves the row, with the way out in it.
    await bar.getByRole('button', { name: 'More actions' }).click()
    await menu.getByRole('menuitem', { name: 'Theatre view' }).click()
    await expect(p.locator('.site-header')).toBeHidden()
    await expect(status).toHaveCount(0)
    await bar.getByRole('button', { name: 'Exit theatre view' }).click()
    await expect(p.locator('.site-header')).toBeVisible()
    await expect(status).toBeVisible()
    await context.close()
  }
  console.log('ok - a desk is one row and a status bar, and everything else is in More actions')

  // A pane says its state only when it is not running.
  {
    reset()
    const { context, p } = await rowPage(ROW_PAGE)
    desks.get('desk-split').doc.active = 'tab-three'
    sessions = sessions.map(s => s.id === 'sess-b' ? { ...s, state: 'lost' } : s)
    await p.goto(`${base}/desks/desk-split`)
    const running = p.locator('.desk-pane[data-pane="pane-a"] .ph'), lost = p.locator('.desk-pane[data-pane="pane-b"] .ph')
    await expect(lost.locator('.word')).toHaveText('Lost')
    expect((await lost.locator('.word').boundingBox()).width).toBeGreaterThan(10)
    await expect(running.locator('.word')).toHaveText('Running')
    expect((await running.locator('.word').boundingBox()).width).toBeLessThanOrEqual(1)
    expect(Math.round((await running.boundingBox()).height)).toBe(32)
    await context.close()
  }
  console.log('ok - a pane that is not running says so in its header')

  // Eight tabs at 1024 px: Compose and Recent history give way first, then the tabs scroll, and the name stays readable.
  {
    reset()
    const { context, p } = await rowPage({ viewport: { width: 1024, height: 768 } })
    const crowded = desks.get('desk-split')
    crowded.name = 'Checkout and payments deploy'
    for (const name of ['agent', 'database', 'background workers', 'search index', 'load balancer']) crowded.doc.tabs.push({ id: `tab-${name}`, name, colour: '', root: leaf(`pane-${name}`), zoomed: '', active: `pane-${name}`, panes: { [`pane-${name}`]: paneOf(`pane-${name}`, name, '') } })
    await p.goto(`${base}/desks/desk-split`)
    const bar = p.getByRole('toolbar', { name: 'Terminal tools for alpha' })
    await expect(bar.getByRole('button', { name: 'Search', exact: true })).toBeVisible()
    await expect(bar.getByRole('button', { name: 'Compose', exact: true })).toHaveCount(0)
    await expect(bar.getByRole('button', { name: 'Recent history', exact: true })).toHaveCount(0)
    expect((await p.getByRole('button', { name: 'Checkout and payments deploy, switch desk' }).boundingBox()).width).toBeGreaterThanOrEqual(120)
    expect(await p.locator('.bar .tabs').evaluate(el => el.scrollWidth > el.clientWidth)).toBe(true)
    await expect(bar.getByRole('button', { name: 'More actions' })).toBeInViewport({ ratio: 1 })
    await bar.getByRole('button', { name: 'More actions' }).click()
    const menu = p.getByRole('menu', { name: 'More actions' })
    await expect(menu.getByRole('menuitem', { name: 'Recent history' })).toBeVisible()
    await menu.getByRole('menuitem', { name: 'Compose' }).click()
    await expect(p.getByRole('dialog', { name: 'Compose' })).toBeVisible()
    await p.keyboard.press('Escape')
    // The tab in use is scrolled into the strip.
    await p.keyboard.press('Alt+Shift+Digit8')
    await expect(p.getByRole('tab', { name: 'load balancer' })).toBeInViewport({ ratio: 0.9 })
    // Wider, they come back.
    await p.setViewportSize({ width: 1960, height: 900 })
    await expect(p.getByRole('toolbar').getByRole('button', { name: 'Compose', exact: true })).toBeVisible()
    await context.close()
  }
  console.log('ok - with many tabs the tools give way first and the name stays readable')

  // Several stopped shells are offered on a line of their own.
  {
    reset()
    const { context, p } = await rowPage(ROW_PAGE)
    sessions = sessions.map(s => ['sess-a', 'sess-b'].includes(s.id) ? { ...s, state: 'lost' } : s)
    await p.goto(`${base}/desks/desk-split`)
    const line = p.locator('.notice', { hasText: '2 shells on this desk have stopped.' })
    await expect(line.getByRole('button', { name: 'Reopen all (2)' })).toBeVisible()
    await context.close()
  }
  console.log('ok - stopped shells are offered on a line of their own')
}

// ── Type in all panes, in more than one part ──
const allButton = () => page.getByRole('button', { name: 'Type in all panes' })
const stripe = () => page.locator('.stripe')
const ask = () => page.getByRole('dialog', { name: 'Type in all panes?' })
/** Turns it on with the question answered (it is asked once a page). */
async function typeInAll(n = 3) {
  await allButton().click()
  await ask().getByRole('button', { name: `Type in all ${n}` }).click()
  await expect(stripe()).toHaveText(`Typing in ${n} panes on this tab. Turns off when you change tab.`)
}
/** Opens the 2 + 1 tab with its three shells attached and the input so far forgotten. */
async function openThree() {
  await openSplit()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  await expect(allButton()).toBeEnabled()
  for (const x of ['a', 'b', 'c']) sockets.get(`sess-${x}`).input.length = 0
}

/** The list, the last desk, tabs, touch targets and the keyboard on a phone. */
async function tabsPart() {
  // ── Desks is in the top bar ──
  reset({ empty: true })
  await page.goto(`${base}/desks`)
  const links = await nav.getByRole('link').allTextContents()
  const at = links.map(t => t.trim()).indexOf('Desks')
  expect(at).toBeGreaterThan(0)
  // After Factory and before Machines (the owner's order: Home, Sessions, Factory, Desks, Machines).
  expect(links[at - 1].trim()).toBe('Factory')
  expect(links[at + 1].trim()).toBe('Machines')
  await expect(nav.getByRole('link', { name: 'Desks' })).toHaveAttribute('aria-current', 'page')
  await expect(page).toHaveTitle(/^Desks · reet\.sh/)
  console.log('ok - Desks is in the top bar')

  // ── empty list offers New desk ──
  await expect(page.getByRole('heading', { name: 'Desks', level: 1 })).toBeVisible()
  await expect(page.getByText('A desk is a saved set of terminals. Open one to carry on where you left it.')).toBeVisible()
  await expect(page.getByText('No desks yet.')).toBeVisible()
  await expect(page.getByText('A desk keeps a set of terminals together: their tabs, their folders and their history.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'From a template ▾' })).toBeDisabled()
  if (shots) { await mkdir(shots, { recursive: true }); await page.screenshot({ path: `${shots}/desks-empty-light.png` }) }
  await page.locator('.empty').getByRole('button', { name: 'New desk' }).click()
  await expect(page).toHaveURL(/\/desks\/desk-1$/)
  await expect(page.getByRole('heading', { name: 'Desk', level: 1 })).toBeVisible()
  await expect(page.getByText('Nowt on this desk yet.')).toBeVisible()
  expect(creates).toEqual([])
  console.log('ok - empty list offers New desk')

  // ── opens the last desk ──
  reset()
  await page.goto(`${base}/desks/desk-prod`)
  await expect(page.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
  expect(await page.evaluate(() => localStorage.getItem('reet.desks.last.1'))).toBe('desk-prod')
  await page.goto(`${base}/desks`)
  await expect(page).toHaveURL(/\/desks\/desk-prod$/)
  await expect(page.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
  // Only the active tab's pane is mounted, and it is the terminal (opening a desk starts nothing).
  await expect(page.locator('.desk-pane')).toHaveCount(1)
  await expect(page.locator('.desk-pane .xterm')).toHaveCount(1)
  await expect(page.locator('.desk-pane .ph .nm')).toHaveText('reet')
  expect(creates).toEqual([])
  // Nothing of a desk but its id is kept in this browser.
  expect(await page.evaluate(() => Object.keys(localStorage).filter(k => k.startsWith('reet.desks')))).toEqual(['reet.desks.last.1'])
  // The switcher lists the other desks and All desks, which goes back to the list.
  await page.getByRole('button', { name: 'prod deploy, switch desk' }).click()
  await expect(page.getByRole('menu', { name: 'Switch desk' }).getByRole('menuitem', { name: 'zoomies dev' })).toBeVisible()
  await page.getByRole('menuitem', { name: 'All desks' }).click()
  await expect(page).toHaveURL(/\/desks$/)
  await expect(page.getByRole('link', { name: 'prod deploy' })).toBeVisible()
  await expect(page.locator('.row').filter({ hasText: 'prod deploy' })).toContainText('3 tabs · 3 panes')
  await expect(page.locator('.row').filter({ hasText: 'prod deploy' })).toContainText('3 shells live')
  // The whole card opens the desk, not only its name, and its ⋮ is still a button of its own.
  await page.getByRole('button', { name: 'Actions for prod deploy' }).click()
  await expect(page.getByRole('menuitem', { name: 'Duplicate' })).toBeVisible()
  await page.keyboard.press('Escape')
  const whole = await page.locator('.row').filter({ hasText: 'prod deploy' }).boundingBox()
  await page.mouse.click(whole.x + whole.width * 0.6, whole.y + whole.height - 6)
  await expect(page).toHaveURL(/\/desks\/desk-prod$/)
  await page.goBack()
  await expect(page.getByRole('heading', { name: 'Desks', level: 1 })).toBeVisible()
  if (shots) await page.screenshot({ path: `${shots}/desks-list-light.png` })
  // A desk that has gone is forgotten: /desks shows the list.
  await page.evaluate(() => localStorage.setItem('reet.desks.last.1', 'desk-gone'))
  await page.goto(`${base}/desks`)
  await expect(page).toHaveURL(/\/desks$/)
  await expect(page.getByRole('link', { name: 'zoomies dev' })).toBeVisible()
  console.log('ok - opens the last desk')

  // ── moves a desk to a tab of its own ──
  reset()
  await page.goto(`${base}/desks/desk-prod`)
  await expect(page.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
  await page.getByRole('button', { name: 'prod deploy, switch desk' }).click()
  const ownItem = page.getByRole('menu', { name: 'Switch desk' }).getByRole('menuitem', { name: 'Move to its own tab' })
  await expect(ownItem).toBeVisible()
  // The keyboard reaches it like any other item, and Enter opens its list.
  await ownItem.focus()
  await page.keyboard.press('Enter')
  const ownMenu = page.getByRole('menu', { name: 'Move to its own tab' })
  await expect(ownMenu.getByRole('menuitem', { name: 'prod deploy' })).toBeDisabled()
  const ownTab = ownMenu.getByRole('menuitem', { name: 'zoomies dev' })
  await expect(ownTab).toHaveAttribute('href', '/desks/desk-dev')
  await expect(ownTab).toHaveAttribute('target', '_blank')
  await expect(ownTab).toHaveAttribute('rel', 'noopener noreferrer')
  await page.keyboard.press('Escape')
  await expect(ownMenu).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'prod deploy, switch desk' })).toBeFocused()
  // The list's card menu offers the same; choosing it opens the desk in its own browser tab, and a reload keeps it there.
  await page.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
  await page.goto(`${base}/desks`)
  const card = page.locator('.row').filter({ hasText: 'zoomies dev' })
  await card.getByRole('button', { name: 'Actions for zoomies dev' }).click()
  const cardItem = page.getByRole('menu', { name: 'Actions for zoomies dev' }).getByRole('menuitem', { name: 'Move to its own tab' })
  await expect(cardItem).toHaveAttribute('href', '/desks/desk-dev')
  const spawned = context.waitForEvent('page')
  await cardItem.click()
  const ownWindow = await spawned
  await ownWindow.route('**/api/**', api)
  await ownWindow.routeWebSocket('**/api/v2/terminal/socket', socketStub)
  await ownWindow.reload()
  await expect(ownWindow.getByRole('heading', { name: 'zoomies dev', level: 1 })).toBeVisible()
  await ownWindow.reload()
  await expect(ownWindow.getByRole('heading', { name: 'zoomies dev', level: 1 })).toBeVisible()
  await ownWindow.close()
  console.log('ok - moves a desk to a tab of its own')

  // ── renames a tab with F2 and saves once ──
  reset()
  await openDesk()
  await tab('logs').click()
  await expect(tab('logs')).toHaveAttribute('aria-selected', 'true')
  await quiet()
  patches = []
  await tab('logs').focus()
  await page.keyboard.press('F2')
  const field = tablist.getByRole('textbox', { name: 'Tab name' })
  await expect(field).toBeFocused()
  await field.fill('platform logs')
  await field.press('Enter')
  await expect(tab('platform logs')).toBeFocused()
  await expect(page.locator('.save')).toHaveText(/Not saved yet|Saving…|Saved/)
  await quiet()
  expect(patches.length).toBe(1)
  expect(lastDoc().tabs.find(t => t.id === 'tab-logs').name).toBe('platform logs')
  await expect(page.locator('.save')).toHaveText('Saved')
  // Double-click renames too; Escape keeps the name.
  await tab('db').dblclick()
  await tablist.getByRole('textbox', { name: 'Tab name' }).fill('nope')
  await tablist.getByRole('textbox', { name: 'Tab name' }).press('Escape')
  await expect(tab('db')).toBeVisible()
  console.log('ok - renames a tab with F2 and saves once')

  // ── reorders tabs by drag ──
  reset()
  await openDesk()
  await quiet(); patches = []
  const from = await tab('db').boundingBox(), to = await tab('deploy').boundingBox()
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2)
  await page.mouse.down()
  await page.mouse.move(from.x - 20, from.y + from.height / 2, { steps: 5 })
  await page.mouse.move(to.x + 4, to.y + to.height / 2, { steps: 8 })
  await page.mouse.up()
  await expect.poll(tabNames).toEqual(['db', 'deploy', 'logs'])
  await quiet()
  expect(patches.length).toBe(1)
  expect(lastDoc().tabs.map(t => t.id)).toEqual(['tab-db', 'tab-deploy', 'tab-logs'])
  // The drag did not switch tabs.
  await expect(tab('deploy')).toHaveAttribute('aria-selected', 'true')
  console.log('ok - reorders tabs by drag')

  // ── colours a tab ──
  await quiet(); patches = []
  await tab('db').click({ button: 'right' })
  const tabMenu = page.getByRole('menu', { name: 'Actions for tab db' })
  await expect(tabMenu.getByRole('menuitem', { name: 'Rename' })).toBeFocused()
  await tabMenu.getByRole('menuitemradio', { name: 'Violet' }).click()
  await expect(page.locator('[data-tab="tab-db"]')).toHaveAttribute('data-colour', 'violet')
  await quiet()
  expect(patches.length).toBe(1)
  expect(lastDoc().tabs.find(t => t.id === 'tab-db').colour).toBe('violet')
  // Shift+F10 opens the same menu from the keyboard.
  await tab('deploy').focus()
  await page.keyboard.press('Shift+F10')
  await expect(page.getByRole('menu', { name: 'Actions for tab deploy' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('menu')).toHaveCount(0)
  await expect(tab('deploy')).toBeFocused()
  console.log('ok - colours a tab')

  // ── the tab shown is this window's own ──
  reset()
  await openDesk()
  await quiet(); patches = []
  await tab('logs').click()
  await expect(tab('logs')).toHaveAttribute('aria-selected', 'true')
  await quiet()
  // Switching tab saves nothing, so no other window is moved.
  expect(patches).toEqual([])
  expect(desks.get('desk-prod').doc.active).toBe('tab-deploy')
  // The window keeps its tab across a reload; a new window opens on the tab the desk was last worked in.
  await page.reload()
  await expect(tab('logs')).toHaveAttribute('aria-selected', 'true')
  // Working in the tab (its one pane was already its focused pane) records it as the tab the desk was last worked in.
  await pane('pane-logs').locator('.xterm').click()
  await expect.poll(() => desks.get('desk-prod').doc.active).toBe('tab-logs')
  // A new window now opens on it.
  await newWindow()
  await page.reload()
  await expect(tab('logs')).toHaveAttribute('aria-selected', 'true')
  await quiet()
  reset()
  await openDesk()
  // Work in another tab in a second window does not move this one, which opened on deploy.
  {
    const other = await context.newPage()
    other.on('pageerror', error => errors.push(error.message))
    await other.route('**/api/**', api)
    await other.routeWebSocket('**/api/v2/terminal/socket', socketStub)
    await other.goto(`${base}/desks/desk-prod`)
    await other.locator('.bar .tabs').getByRole('tab', { name: 'logs', exact: true }).click()
    await other.locator('.desk-pane[data-pane="pane-logs"] .xterm').click()
    await expect.poll(() => desks.get('desk-prod').doc.active).toBe('tab-logs')
    await expect.poll(() => page.evaluate(() => sessionStorage.getItem('reet-desk-tab:desk-prod'))).toBe('tab-deploy')
    await page.reload()
    await expect(tab('deploy')).toHaveAttribute('aria-selected', 'true')
    await other.close()
    await quiet()
    reset()
    await openDesk()
  }
  // The tab list holds the tabs and nothing else: each tab's ⋮ button sits outside it.
  const owned = await page.getByRole('tablist', { name: 'Tabs' }).getAttribute('aria-owns')
  expect(owned.split(' ')).toEqual(['desk-tab-tab-deploy', 'desk-tab-tab-logs', 'desk-tab-tab-db'])
  expect(await page.getByRole('tablist', { name: 'Tabs' }).locator('button').count()).toBe(0)
  const tree = await page.locator('.bar').ariaSnapshot()
  expect(tree).toMatch(/- tablist "Tabs":\n\s+- tab "deploy" \[selected\]\n\s+- tab "logs"\n\s+- tab "db"\n/)
  // Nothing floats over a terminal: the Gaffer button is not on an open desk.
  await expect(page.getByRole('button', { name: 'Ask Gaffer' })).toHaveCount(0)
  console.log("ok - the tab shown is the window's own, the tab list owns only tabs")

  // ── Layout on a tab of one pane combines tabs: all of them, or the ones chosen ──
  reset()
  await openDesk()
  await quiet(); patches = []
  await page.getByRole('button', { name: 'Layout' }).click()
  const layMenu = page.getByRole('menu', { name: 'Layout' })
  await expect(layMenu.getByRole('menuitem')).toHaveText(['Show all tabs side by side', 'Show all tabs stacked', 'Show all tabs as a grid', 'Combine tabs…'])
  await layMenu.getByRole('menuitem', { name: 'Combine tabs…' }).click()
  const combine = page.getByRole('dialog', { name: 'Combine tabs into “deploy”' })
  await expect(combine.getByRole('checkbox', { name: 'All tabs' })).toBeChecked()
  await expect(combine.getByRole('checkbox', { name: /^logs/ })).toBeChecked()
  await expect(combine.getByText('3 of 9 panes in this tab.')).toBeVisible()
  await combine.getByRole('checkbox', { name: /^db/ }).uncheck()
  if (shots) await page.screenshot({ path: `${shots}/desk-combine-tabs.png` })
  await combine.getByRole('radio', { name: 'Stacked' }).check()
  await combine.getByRole('button', { name: 'Combine 1 tab' }).click()
  await expect(combine).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Layout' })).toBeFocused()
  expect(await tabNames()).toEqual(['deploy', 'db'])
  await expect(page.locator('.desk-pane')).toHaveCount(2)
  await quiet()
  expect(lastDoc().tabs.map(t => t.id)).toEqual(['tab-deploy', 'tab-db'])
  expect(lastDoc().tabs[0].root).toEqual({ split: 'down', ratio: 0.5, a: { pane: 'pane-deploy' }, b: { pane: 'pane-logs' } })
  await attached(['sess-deploy', 'sess-logs'])
  // With two panes the menu is the layouts again, and still offers the tab that is left.
  await page.getByRole('button', { name: 'Layout' }).click()
  await expect(layMenu.getByRole('menuitem')).toHaveText(['Side by side', 'Stacked', 'Grid', 'Main and stack', 'Even out', 'Combine tabs…'])
  await page.keyboard.press('Escape')
  // All at once from the menu.
  reset()
  await openDesk()
  await quiet(); patches = []
  await page.getByRole('button', { name: 'Layout' }).click()
  await layMenu.getByRole('menuitem', { name: 'Show all tabs side by side' }).click()
  expect(await tabNames()).toEqual(['deploy'])
  await expect(page.locator('.desk-pane')).toHaveCount(3)
  await quiet()
  expect(Object.keys(lastDoc().tabs[0].panes).sort()).toEqual(['pane-db', 'pane-deploy', 'pane-logs'])
  console.log('ok - Layout combines tabs, all or chosen')

  // ── closing a live pane asks and Enter ends the shell ──
  reset()
  await openDesk()
  await quiet(); patches = []
  await page.getByRole('button', { name: 'Actions for tab deploy' }).click()
  await page.getByRole('menuitem', { name: 'Close tab' }).click()
  const dialog = page.getByRole('dialog', { name: 'Close “deploy”?' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('Its shell is still running on studio.')
  await expect(dialog.getByRole('radio', { name: /End the shell/ })).toHaveAttribute('aria-checked', 'true')
  // The person keeps ended sessions in Sessions (their Profile setting, as the Sessions End dialog follows it).
  await expect(dialog.getByText("Stops what is running in it. The session stays in Sessions as ended, and this pane's command history is removed.")).toBeVisible()
  await expect(dialog.getByText('It keeps running, and stays in Sessions.')).toBeVisible()
  if (shots) await page.screenshot({ path: `${shots}/desks-close-light.png` })
  await page.keyboard.press('Enter')
  await expect(dialog).toHaveCount(0)
  await expect.poll(() => ends.length).toBe(1)
  expect(ends[0]).toMatchObject({ id: 'sess-deploy', removeHistory: false, forgetDesk: true })
  await expect.poll(tabNames).toEqual(['logs', 'db'])
  await quiet()
  expect(lastDoc().tabs.map(t => t.id)).toEqual(['tab-logs', 'tab-db'])
  // With the setting that removes an ended session, the dialog says the session leaves Sessions, and so it does.
  reset()
  profileRemove = true
  await openDesk()
  await page.getByRole('button', { name: 'Actions for reet' }).click()
  await page.getByRole('menuitem', { name: 'Close' }).click()
  await expect(page.getByRole('dialog', { name: 'Close “reet”?' }).getByText("Stops what is running in it. The session leaves Sessions, and this pane's command history is removed.")).toBeVisible()
  await page.keyboard.press('Enter')
  await expect.poll(() => ends.length).toBe(1)
  expect(ends[0]).toMatchObject({ id: 'sess-deploy', removeHistory: true, forgetDesk: true })
  console.log('ok - closing a live pane asks and Enter ends the shell')

  // ── Take off this desk sends no end ──
  reset()
  await openDesk()
  await quiet(); patches = []
  await page.getByRole('button', { name: 'Actions for reet' }).click()
  await page.getByRole('menuitem', { name: 'Close' }).click()
  const takeOff = page.getByRole('dialog', { name: 'Close “reet”?' })
  await takeOff.getByRole('radio', { name: /Take off this desk/ }).click()
  await takeOff.getByRole('button', { name: 'Take off this desk' }).click()
  await expect.poll(tabNames).toEqual(['logs', 'db'])
  await quiet()
  expect(ends).toEqual([])
  expect(lastDoc().tabs.map(t => t.id)).toEqual(['tab-logs', 'tab-db'])
  // Cancel changes nothing.
  await page.getByRole('button', { name: 'Actions for tab logs' }).click()
  await page.getByRole('menuitem', { name: 'Close tab' }).click()
  await page.getByRole('dialog', { name: 'Close “logs”?' }).getByRole('button', { name: 'Cancel' }).click()
  await expect.poll(tabNames).toEqual(['logs', 'db'])
  expect(ends).toEqual([])
  console.log('ok - Take off this desk sends no end')

  // ── a stale save shows the notice ──
  reset()
  await openDesk()
  await quiet(); patches = []
  // Another window closed the db tab: renaming it here can no longer apply, so the newer desk is shown and said so.
  const current = desks.get('desk-prod')
  staleNext = { ...current, version: current.version + 1, doc: { ...current.doc, tabs: current.doc.tabs.filter(t => t.id !== 'tab-db') } }
  await tab('db').dblclick()
  await tablist.getByRole('textbox', { name: 'Tab name' }).fill('database')
  await tablist.getByRole('textbox', { name: 'Tab name' }).press('Enter')
  await expect(page.getByText('This desk was changed in another window. Showing the latest.')).toBeVisible()
  await expect.poll(tabNames).toEqual(['deploy', 'logs'])
  expect(patches.length).toBe(1)
  console.log('ok - a stale save shows the notice')

  // ── a higher-schema desk is not listed ──
  reset()
  hidden = true
  await page.evaluate(() => localStorage.setItem('reet.desks.last.1', 'desk-new'))
  await page.goto(`${base}/desks`)
  await expect(page).toHaveURL(/\/desks$/)
  await expect(page.getByRole('link', { name: 'prod deploy' })).toBeVisible()
  await expect(page.getByText('from the future')).toHaveCount(0)
  console.log('ok - a higher-schema desk is not listed')

  // ── New tab starts a plain shell and adds a tab for it ──
  reset()
  await openDesk()
  await quiet(); patches = []
  await page.getByRole('button', { name: 'New tab' }).click()
  await page.getByRole('menu', { name: 'New tab' }).getByRole('menuitem', { name: 'New shell…' }).click()
  const newTab = page.getByRole('dialog', { name: 'New shell' })
  await expect(newTab.getByLabel('Machine')).toHaveValue(agent)
  await expect(newTab.getByLabel('Folder')).toHaveValue('/home/dev/PROD_reet')
  await newTab.getByLabel('Folder').fill('/home/dev/site')
  await newTab.getByRole('button', { name: 'Open tab' }).click()
  await expect(newTab).toHaveCount(0)
  expect(creates).toHaveLength(1)
  expect(creates[0]).toMatchObject({ agentId: agent, title: 'site', dir: '/home/dev/site' })
  await expect(tab('site')).toHaveAttribute('aria-selected', 'true')
  await quiet()
  const added = lastDoc().tabs.at(-1)
  expect(added.name).toBe('site')
  expect(Object.values(added.panes)[0]).toMatchObject({ session: 'sess-new-1', host: agent, kind: 'shell', dir: '/home/dev/site' })
  expect(lastDoc().active).toBe(added.id)
  console.log('ok - New tab starts a plain shell and adds a tab for it')

  // ── New shell: a bad folder is a field error, and a failed start keeps the values for Try again ──
  {
    reset()
    await openDesk()
    await quiet(); creates = []
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'New shell…' }).click()
    const dialog = page.getByRole('dialog', { name: 'New shell' })
    const folder = dialog.getByLabel('Folder')
    await folder.fill('docs')
    await dialog.getByRole('button', { name: 'Open tab' }).click()
    await expect(folder).toBeFocused()
    await expect(folder).toHaveAttribute('aria-invalid', 'true')
    const describedBy = await folder.getAttribute('aria-describedby')
    await expect(dialog.locator(`#${describedBy}`)).toHaveText('Use a full path that starts with /.')
    expect(creates).toEqual([])
    await folder.fill('/home/dev/site')
    createFail.push({ status: 503, json: { error: 'terminal machine is reconnecting; retry after it reconnects' } })
    await dialog.getByRole('button', { name: 'Open tab' }).click()
    await expect(dialog.getByRole('alert')).toHaveText('studio is not reporting. Try again once it is back.')
    await expect(folder).toHaveValue('/home/dev/site')
    await expect(dialog.getByLabel('Machine')).toHaveValue(agent)
    await expect(dialog.getByRole('button', { name: 'Try again' })).toBeVisible()
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    // An answer that never came back is not a refusal: the same details would start only one shell.
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'New shell…' }).click()
    createFail.push({ status: 500, json: { error: 'The terminal connection is unavailable.' } })
    await dialog.getByRole('button', { name: 'Open tab' }).click()
    await expect(dialog.getByRole('alert')).toHaveText('No answer came back. Try again with the same details; reet will not start a second shell.')
    await expect(dialog.getByRole('button', { name: 'Try again' })).toBeVisible()
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    console.log('ok - New shell checks the folder locally and keeps a failed start for Try again')
  }

  // ── New shell with no machine that can open a terminal sends nothing and points at Connect a machine ──
  {
    reset()
    machines[0].capabilities.terminalEnabled = false
    try {
      await openDesk()
      await quiet(); creates = []
      await page.getByRole('button', { name: 'New tab' }).click()
      await page.getByRole('menuitem', { name: 'New shell…' }).click()
      const dialog = page.getByRole('dialog', { name: 'New shell' })
      await expect(dialog.getByRole('alert')).toHaveText('No machine can open a terminal yet.')
      await expect(dialog.getByRole('link', { name: 'Connect a machine' })).toHaveAttribute('href', '/machines#connect-machine')
      await expect(dialog.getByRole('button', { name: 'Open tab' })).toHaveCount(0)
      expect(creates).toEqual([])
      await dialog.getByRole('button', { name: 'Cancel' }).click()
    } finally { machines[0].capabilities.terminalEnabled = true }
    console.log('ok - New shell with no machine offers Connect a machine and starts nothing')
  }

  // ── switching desk at once still saves the change on the first desk ──
  reset()
  await openDesk()
  await quiet(); patches = []; patched = []
  await tab('db').focus()
  await page.keyboard.press('F2')
  await tablist.getByRole('textbox', { name: 'Tab name' }).fill('database')
  await tablist.getByRole('textbox', { name: 'Tab name' }).press('Enter')
  // Within autosave's pause, before any save is sent.
  await page.getByRole('button', { name: 'prod deploy, switch desk' }).click()
  await page.getByRole('menu', { name: 'Switch desk' }).getByRole('menuitem', { name: 'zoomies dev' }).click()
  await expect(page.getByRole('heading', { name: 'zoomies dev', level: 1 })).toBeVisible()
  await expect.poll(() => patched.length).toBe(1)
  await quiet()
  expect(patched).toEqual(['desk-prod'])
  expect(desks.get('desk-prod').doc.tabs.find(t => t.id === 'tab-db').name).toBe('database')
  console.log('ok - switching desk at once still saves the change on the first desk')

  // ── moves a tab with the menu ──
  reset()
  await openDesk()
  await quiet(); patches = []
  await tab('deploy').focus()
  await page.keyboard.press('Shift+F10')
  const moveMenu = page.getByRole('menu', { name: 'Actions for tab deploy' })
  await expect(moveMenu.getByRole('menuitem', { name: 'Move left' })).toBeDisabled()
  await moveMenu.getByRole('menuitem', { name: 'Move right' }).click()
  await expect.poll(tabNames).toEqual(['logs', 'deploy', 'db'])
  await expect(tab('deploy')).toBeFocused()
  await page.keyboard.press('Shift+F10')
  await expect(page.getByRole('menu', { name: 'Actions for tab deploy' }).getByRole('menuitem', { name: 'Move left' })).toBeEnabled()
  await page.keyboard.press('Escape')
  await quiet()
  expect(patches.length).toBe(1)
  expect(lastDoc().tabs.map(t => t.id)).toEqual(['tab-logs', 'tab-deploy', 'tab-db'])
  await tab('db').click({ button: 'right' })
  await expect(page.getByRole('menu', { name: 'Actions for tab db' }).getByRole('menuitem', { name: 'Move right' })).toBeDisabled()
  await page.keyboard.press('Escape')
  console.log('ok - moves a tab with the menu')

  // ── touch targets are 44 px on a touch screen ──
  {
    reset()
    const touch = await browser.newContext({ viewport: { width: 834, height: 1000 }, hasTouch: true, isMobile: true })
    const tp = await touch.newPage()
    tp.on('pageerror', error => errors.push(error.message))
    await tp.route('**/api/**', api)
    await tp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
    Object.assign(machines[0].capabilities, { launch: true, tools: ['claude'], agentsV2: true })
    const touched = await serveStarts(tp, { sessions: null, machines: () => machines })
    await tp.goto(`${base}/desks/desk-prod`)
    const ttabs = tp.locator('.bar .tabs')
    await expect(ttabs.getByRole('tab', { name: 'deploy', exact: true })).toBeVisible()
    const heights = async locator => (await locator.boundingBox()).height
    for (const [what, locator] of [
      ['tab', ttabs.getByRole('tab', { name: 'deploy', exact: true })],
      ['tab menu', tp.getByRole('button', { name: 'Actions for tab deploy' })],
      ['new tab', tp.getByRole('button', { name: 'New tab' })],
      ['desk name', tp.getByRole('button', { name: 'prod deploy, switch desk' })],
      ['more actions', tp.getByRole('button', { name: 'More actions' })],
      ['search', tp.getByRole('button', { name: 'Search', exact: true })],
      ['type in all', tp.getByRole('button', { name: 'Type in all panes' })],
    ]) expect(await heights(locator), what).toBeGreaterThanOrEqual(44)
    // A short tab name still makes a tab at least 44 px wide.
    expect((await ttabs.getByRole('tab', { name: 'db', exact: true }).boundingBox()).width, 'short tab').toBeGreaterThanOrEqual(44)
    // A start that runs, on its card and once that is left, with the way to its page.
    await tp.getByRole('button', { name: 'New tab' }).click()
    await tp.getByRole('menuitem', { name: 'Start an agent…' }).click()
    const form = tp.getByRole('region', { name: 'Start an agent', exact: true })
    await form.getByLabel('Project').selectOption({ label: 'No project: start in a folder' })
    await form.getByRole('button', { name: 'Start', exact: true }).click()
    await expect.poll(() => touched.seen.posts.length).toBe(1)
    touched.step(touched.seen.posts[0].requestId, { steps: stepsAt('machine', { names: ['machine', 'agent'] }) })
    expect(await heights(form.getByRole('button', { name: 'Stop', exact: true })), 'Stop').toBeGreaterThanOrEqual(44)
    await form.getByRole('button', { name: '← Back' }).click()
    const way = await tp.getByRole('status').getByRole('link', { name: 'Open it' }).boundingBox()
    expect(Math.min(way.width, way.height), 'Open it').toBeGreaterThanOrEqual(44)
    await tp.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
    await tp.goto(`${base}/desks`)
    const title = tp.getByRole('link', { name: 'prod deploy' })
    await expect(title).toBeVisible()
    expect(await heights(title), 'card title').toBeGreaterThanOrEqual(44)
    await touch.close()
  }
  console.log('ok - touch targets are 44 px on a touch screen')

  // ── an on-screen keyboard that overlays the page ──
  {
    reset()
    const touch = await browser.newContext({ viewport: { width: 834, height: 1000 }, hasTouch: true, isMobile: true })
    const tp = await touch.newPage()
    tp.on('pageerror', error => errors.push(error.message))
    // The keyboard is stood in for by a visual viewport the test can shrink: the window keeps its height.
    await tp.addInitScript(() => {
      const fake = new EventTarget()
      Object.assign(fake, { height: innerHeight, width: innerWidth, offsetTop: 0, offsetLeft: 0, pageTop: 0, pageLeft: 0, scale: 1 })
      Object.defineProperty(window, 'visualViewport', { value: fake, configurable: true })
      window.__keyboard = height => { fake.height = height; fake.dispatchEvent(new Event('resize')) }
    })
    await tp.route('**/api/**', api)
    await tp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
    await tp.goto(`${base}/desks/desk-prod`)
    await expect(tp.locator('.bar .tabs').getByRole('tab', { name: 'deploy', exact: true })).toBeVisible()
    const bottom = () => tp.evaluate(() => Math.round(document.querySelector('.desk-screen').getBoundingClientRect().bottom))
    expect(await bottom(), 'the desk fills the window').toBe(1000)
    await tp.evaluate(() => window.__keyboard(560))
    await expect.poll(bottom, 'the desk ends above the keyboard').toBeLessThanOrEqual(560)
    expect(await tp.evaluate(() => document.querySelector('.area').getBoundingClientRect().height), 'the panes keep some room').toBeGreaterThan(120)
    // The focused pane has the keyboard, so only the tab bar stays above it.
    const areaHeight = () => tp.evaluate(() => Math.round(document.querySelector('.area').getBoundingClientRect().height))
    await expect(tp.locator('.site-header')).toBeHidden()
    await expect(tp.getByRole('button', { name: 'prod deploy, switch desk' })).toBeHidden()
    await expect(tp.getByRole('toolbar')).toBeHidden()
    await expect(tp.locator('.status-bar')).toHaveCount(0)
    await expect(tp.locator('.bar .tabs').getByRole('tab', { name: 'deploy', exact: true })).toBeVisible()
    expect(await areaHeight(), 'the panes get most of the room above the keyboard').toBeGreaterThan(440)
    expect(await bottom(), 'still above the keyboard').toBeLessThanOrEqual(560)
    if (shots) await tp.screenshot({ path: `${shots}/desks-keyboard-834.png` })
    await tp.evaluate(() => window.__keyboard(innerHeight))
    await expect.poll(bottom, 'the desk fills the window again').toBe(1000)
    await expect(tp.locator('.site-header')).toBeVisible()
    await expect(tp.getByRole('button', { name: 'prod deploy, switch desk' })).toBeVisible()
    // A keyboard opened by a field outside the panes moves nothing aside: the desk's own name stays where it is typed.
    await tp.getByRole('button', { name: 'prod deploy, switch desk' }).focus()
    await tp.evaluate(() => window.__keyboard(560))
    await expect.poll(bottom).toBeLessThanOrEqual(560)
    await expect(tp.getByRole('button', { name: 'prod deploy, switch desk' })).toBeVisible()
    await expect(tp.locator('.site-header')).toBeVisible()
    await touch.close()
  }
  console.log('ok - the desk is fitted above an on-screen keyboard')

  // ── a browser that resizes the page for the keyboard ──
  // The desk asks for it (interactive-widget=resizes-content) and trusts the page's height over a visual viewport that
  // still subtracts a hidden toolbar, so no blank band is left above the keyboard.
  {
    reset()
    const phone = await browser.newContext({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true })
    const pp = await phone.newPage()
    pp.on('pageerror', error => errors.push(error.message))
    await pp.addInitScript(() => {
      const fake = new EventTarget()
      Object.assign(fake, { height: innerHeight, width: innerWidth, offsetTop: 0, offsetLeft: 0, pageTop: 0, pageLeft: 0, scale: 1 })
      Object.defineProperty(window, 'visualViewport', { value: fake, configurable: true })
      window.__keyboard = height => { fake.height = height; fake.dispatchEvent(new Event('resize')) }
    })
    await pp.route('**/api/**', api)
    await pp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
    await pp.goto(`${base}/desks/desk-prod`)
    await expect(pp.locator('.bar .tabs').getByRole('tab', { name: 'deploy', exact: true })).toBeVisible()
    await expect(pp.locator('meta[name="viewport"]')).toHaveAttribute('content', /interactive-widget=resizes-content/)
    await pp.locator('.area textarea').first().focus()
    // The page itself shrinks to 480 px while the visual viewport reports 60 px less.
    await pp.setViewportSize({ width: 390, height: 480 })
    await pp.evaluate(() => window.__keyboard(420))
    await expect(pp.getByRole('button', { name: 'prod deploy, switch desk' })).toBeHidden()
    await expect(pp.locator('.site-header')).toBeHidden()
    const ends = () => pp.evaluate(() => ({ desk: Math.round(document.querySelector('.desk-screen').getBoundingClientRect().bottom), area: Math.round(document.querySelector('.area').getBoundingClientRect().bottom) }))
    expect(await ends(), 'the desk reaches the keyboard, with no band above it').toEqual({ desk: 480, area: 480 })
    // Forgotten, or /desks opens the last desk again once its list is read, and that asks for it once more.
    await pp.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
    await pp.goto(`${base}/desks`)
    await expect(pp.getByRole('link', { name: 'prod deploy' })).toBeVisible()
    await expect(pp.locator('meta[name="viewport"]')).not.toHaveAttribute('content', /interactive-widget/)
    await phone.close()
  }
  console.log('ok - the desk asks the browser to resize for the keyboard and fills the page it is given')

  // ── loading another page reads only the desk list, never a desk ──
  // Home (and the bell on every other page) reads the list to keep desk sessions off Home and to mark one that waits;
  // with nothing waiting on a desk, no desk itself is read.
  {
    reset()
    const reads = []
    const note = request => { if (new URL(request.url()).pathname.startsWith('/api/v2/desks')) reads.push(request.url()) }
    page.on('request', note)
    await page.goto(`${base}/`)
    await expect(nav.getByRole('link', { name: 'Home' })).toHaveAttribute('aria-current', 'page')
    await page.waitForLoadState('networkidle')
    expect(reads.length).toBeGreaterThan(0)
    expect(reads.map(url => new URL(url).pathname).filter(path => path !== '/api/v2/desks')).toEqual([])
    reads.length = 0
    // Jump reads them once it is opened, to offer each desk.
    await page.getByRole('combobox', { name: 'Jump to a session, project, skill or machine' }).fill('prod')
    await expect(page.getByRole('listbox', { name: 'Jump results' }).getByRole('option', { name: /prod deploy/ })).toHaveAttribute('href', '/desks/desk-prod')
    expect(reads.length).toBeGreaterThan(0)
    page.off('request', note)
  }
  console.log('ok - loading another page reads only the desk list, never a desk')
}

/** Splits, separators, presets, zoom, the toolbar, focus, theatre, moves and the phone. */
async function splitsPart() {
  // ── splits right by key and saves the tree ──
  reset()
  // The shell has moved since the pane was opened: the split opens where it is now.
  sessions = sessions.map(x => x.id === 'sess-deploy' ? { ...x, liveDir: '/home/dev/PROD_reet/web' } : x)
  await openDesk()
  await attached(['sess-deploy'])
  await quiet(); patches = []
  await pane('pane-deploy').locator('.xterm').click()
  const typed = sockets.get('sess-deploy').input.length
  await chord('KeyD')
  await expect(page.locator('.desk-pane')).toHaveCount(2)
  expect(creates).toHaveLength(1)
  expect(creates[0]).toMatchObject({ agentId: agent, title: 'web', dir: '/home/dev/PROD_reet/web' })
  await quiet()
  {
    const t = tabDoc('tab-deploy'), added = Object.keys(t.panes).find(id => id !== 'pane-deploy')
    expect(t.root).toEqual({ split: 'right', ratio: 0.5, a: leaf('pane-deploy'), b: leaf(added) })
    expect(t.panes[added]).toMatchObject({ session: 'sess-new-1', host: agent, kind: 'shell', dir: '/home/dev/PROD_reet/web' })
    expect(t.active).toBe(added)
    await expect(pane(added)).toHaveClass(/focused/)
    // The chord never reached the shell.
    expect(sockets.get('sess-deploy').input.slice(typed)).toEqual([])
    // Alt+Shift+E splits the new pane down, with another fresh id.
    await attached(['sess-new-1'])
    await chord('KeyE')
    await expect(page.locator('.desk-pane')).toHaveCount(3)
    await quiet()
    const t2 = tabDoc('tab-deploy'), third = Object.keys(t2.panes).find(id => id !== 'pane-deploy' && id !== added)
    expect(t2.root).toEqual({ split: 'right', ratio: 0.5, a: leaf('pane-deploy'), b: { split: 'down', ratio: 0.5, a: leaf(added), b: leaf(third) } })
    expect(new Set(lastDoc().tabs.flatMap(x => Object.keys(x.panes))).size).toBe(5)
  }
  console.log('ok - splits right by key and saves the tree')

  // ── the tenth pane is refused ──
  reset()
  await openSplit('tab-nine')
  await quiet(); patches = []
  await pane('pane-n5').click()
  await chord('KeyD')
  await expect(page.locator('.notice.bad')).toContainText('A tab holds at most nine panes.')
  await expect(page.locator('.desk-pane')).toHaveCount(9)
  // Four side by side: halving one would leave it under 20 columns, so that is refused too; splitting it down has room.
  await tab('four').click()
  await pane('pane-d2').locator('.ph .nm').click()
  await page.getByRole('button', { name: 'Split right' }).click()
  await expect(page.locator('.notice.bad')).toContainText("There isn't room to split this pane.")
  expect(creates).toEqual([])
  await page.getByRole('button', { name: 'Split down' }).click()
  await expect(page.locator('.desk-pane')).toHaveCount(5)
  expect(creates).toHaveLength(1)
  // The split's save lands on this desk, not on the fresh one the next part opens.
  await quiet()
  console.log('ok - the tenth pane is refused')

  // ── drags a separator and sends one resize ──
  reset()
  await openSplit()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  await quiet(); patches = []
  for (const r of sockets.values()) r.resizes.length = 0
  {
    const sep = page.locator('[role=separator][data-split][aria-orientation=vertical]')
    await expect(sep).toHaveAttribute('aria-valuenow', '50')
    await expect(sep).toHaveAccessibleName('Resize alpha and beta')
    await expect(page.locator('[role=separator][aria-orientation=horizontal]')).toHaveAccessibleName('Resize alpha and gamma')
    const box = await sep.boundingBox(), y = box.y + box.height / 2
    await page.mouse.move(box.x + box.width / 2, y)
    await page.mouse.down()
    for (let i = 1; i <= 4; i++) { await page.mouse.move(box.x + box.width / 2 + i * 40, y, { steps: 3 }); await page.waitForTimeout(250) }
    // Nothing reaches the machines while the separator is held, however long the pauses.
    expect(sockets.get('sess-a').resizes).toEqual([])
    expect(sockets.get('sess-b').resizes).toEqual([])
    await page.mouse.up()
    await quiet()
    expect(sockets.get('sess-a').resizes).toHaveLength(1)
    expect(sockets.get('sess-b').resizes).toHaveLength(1)
    expect(sockets.get('sess-c').resizes).toEqual([])
    expect(sockets.get('sess-a').resizes[0][0]).toBeGreaterThan(sockets.get('sess-b').resizes[0][0])
    expect(patches.length).toBe(1)
    const ratio = tabDoc('tab-three').root.a.ratio
    expect(ratio).toBeGreaterThan(0.6)
    await expect(sep).toHaveAttribute('aria-valuenow', String(Math.round(ratio * 100)))
  }
  console.log('ok - drags a separator and sends one resize')

  // ── arrow keys move a separator by 2 % ──
  reset()
  await openSplit()
  await quiet(); patches = []
  {
    const sep = page.locator('[role=separator][data-split][aria-orientation=vertical]')
    await sep.focus()
    await page.keyboard.press('ArrowRight')
    await expect(sep).toHaveAttribute('aria-valuenow', '52')
    await page.keyboard.press('ArrowLeft')
    await page.keyboard.press('ArrowLeft')
    await expect(sep).toHaveAttribute('aria-valuenow', '48')
    await quiet()
    expect(tabDoc('tab-three').root.a.ratio).toBeCloseTo(0.48, 5)
    // Up and down move the one between rows; End goes as far as the panes allow, a double-click halves it again.
    const rows = page.locator('[role=separator][aria-orientation=horizontal]')
    await rows.focus()
    await page.keyboard.press('ArrowDown')
    await expect(rows).toHaveAttribute('aria-valuenow', '52')
    await page.keyboard.press('End')
    // End heads for 90 % but stops where the pane below would drop under 8 rows.
    await expect.poll(async () => Number(await rows.getAttribute('aria-valuenow'))).toBeGreaterThan(60)
    expect(Number(await rows.getAttribute('aria-valuenow'))).toBeLessThan(90)
    await rows.dblclick()
    await expect(rows).toHaveAttribute('aria-valuenow', '50')
    await quiet()
    expect(tabDoc('tab-three').root.ratio).toBe(0.5)
  }
  console.log('ok - arrow keys move a separator by 2 %')

  // ── grid preset of four ──
  reset()
  ticketDelay = 400
  await openSplit('tab-four')
  await attached(['sess-d1', 'sess-d2', 'sess-d3', 'sess-d4'])
  // Attaches start at most three at a time.
  expect(attachingMost).toBe(3)
  await quiet(); patches = []
  await page.getByRole('button', { name: 'Layout' }).click()
  await page.getByRole('menu', { name: 'Layout' }).getByRole('menuitem', { name: 'Grid' }).click()
  await quiet()
  expect(tabDoc('tab-four').root).toEqual({ split: 'right', ratio: 0.5, a: { split: 'down', ratio: 0.5, a: leaf('pane-d1'), b: leaf('pane-d2') }, b: { split: 'down', ratio: 0.5, a: leaf('pane-d3'), b: leaf('pane-d4') } })
  expect((await pane('pane-d2').boundingBox()).y).toBeGreaterThan((await pane('pane-d1').boundingBox()).y + 100)
  // The panes moved; their terminals did not reconnect.
  expect([...sockets.values()].every(r => !r.closed)).toBe(true)
  expect(sockets.size).toBe(4)
  console.log('ok - grid preset of four')

  // ── zoom hides siblings without unmounting them ──
  reset()
  await openSplit()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  await quiet(); patches = []
  await pane('pane-b').locator('.ph .nm').click()
  await chord('KeyZ')
  await expect(pane('pane-a')).toBeHidden()
  await expect(pane('pane-c')).toBeHidden()
  await expect(pane('pane-b')).toBeVisible()
  await expect(page.locator('.desk-pane .xterm')).toHaveCount(3)
  expect(['a', 'b', 'c'].every(x => !sockets.get(`sess-${x}`).closed)).toBe(true)
  await expect(page.getByRole('button', { name: 'Show all panes' })).toHaveAttribute('aria-pressed', 'true')
  await quiet()
  expect(tabDoc('tab-three').zoomed).toBe('pane-b')
  await chord('KeyZ')
  await expect(pane('pane-a')).toBeVisible()
  await expect(pane('pane-c')).toBeVisible()
  expect(sockets.size).toBe(3)
  await quiet()
  expect(tabDoc('tab-three').zoomed).toBe('')
  console.log('ok - zoom hides siblings without unmounting them')

  // ── the toolbar acts on the focused pane ──
  reset()
  await openSplit()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  await pane('pane-b').locator('.xterm').click()
  await expect(page.getByRole('toolbar', { name: 'Terminal tools for beta' })).toBeVisible()
  {
    const sentA = sockets.get('sess-a').input.length
    await pickMore('Interrupt')
    await expect.poll(() => sockets.get('sess-b').input).toContain('\x03')
    expect(sockets.get('sess-a').input.length).toBe(sentA)
    await pane('pane-a').locator('.xterm').click()
    await expect(page.getByRole('toolbar', { name: 'Terminal tools for alpha' })).toBeVisible()
    await pickMore('Interrupt')
    await expect.poll(() => sockets.get('sess-a').input).toContain('\x03')
  }
  // One toolbar for the tab: no pane carries its own toolbar, header or footer.
  await expect(page.getByRole('toolbar')).toHaveCount(1)
  await expect(page.locator('.desk-pane .terminal-toolbar, .desk-pane .pane > header, .desk-pane .pane > footer')).toHaveCount(0)
  console.log('ok - the toolbar acts on the focused pane')

  // ── Suggested skills is in ⋯ for an agent's pane, and off for a shell ──
  reset()
  sessions = sessions.map(x => x.id === 'sess-a' ? { ...x, tool: 'claude' } : x)
  await openSplit()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  {
    await pane('pane-b').locator('.xterm').click()
    await expect(page.getByRole('toolbar', { name: 'Terminal tools for beta' })).toBeVisible()
    await expect(inMore(await moreMenu(), 'Suggested skills')).toBeDisabled()
    await page.keyboard.press('Escape')
    await pane('pane-a').locator('.xterm').click()
    await expect(page.getByRole('toolbar', { name: 'Terminal tools for alpha' })).toBeVisible()
    await pickMore('Suggested skills')
    const dialog = page.getByRole('dialog', { name: 'Suggested skills', exact: true })
    await expect(dialog).toBeVisible()
    await expect(dialog.getByLabel('What are you working on?')).toBeVisible()
    await dialog.getByRole('button', { name: 'Close Suggested skills', exact: true }).click()
    await expect(dialog).toHaveCount(0)
  }
  console.log('ok - Suggested skills opens from More actions for an agent pane only')

  // ── the toolbar stays where it is whichever pane is focused ──
  // A long pane name is not in the row, so nothing shifts as the focus moves from pane to pane.
  // The page before this one saves the pane it was last in; a save that lands after the reset would undo the name below.
  await expect(page.locator('.save')).toHaveText('Saved')
  reset()
  desks.get('desk-split').doc.tabs[0].panes['pane-b'].name = 'a pane with a long name of forty characters'
  for (const width of [1024, 1360, 1920]) {
    await page.setViewportSize({ width, height: 860 })
    await openSplit()
    await attached(['sess-a', 'sess-b', 'sess-c'])
    const place = () => page.getByRole('toolbar').getByRole('button').evaluateAll(els => els.map(el => { const r = el.getBoundingClientRect(); return [el.getAttribute('aria-label'), Math.round(r.left), Math.round(r.width)] }))
    await pane('pane-a').locator('.xterm').click()
    await expect(page.getByRole('toolbar', { name: 'Terminal tools for alpha' })).toBeVisible()
    const short = await place()
    await pane('pane-b').locator('.xterm').click()
    await expect(page.getByRole('toolbar', { name: 'Terminal tools for a pane with a long name of forty characters' })).toBeVisible()
    expect(await place(), `the tools at ${width}`).toEqual(short)
    await expect(page.getByRole('button', { name: 'More actions' })).toBeInViewport({ ratio: 1 })
  }
  await page.setViewportSize({ width: 1360, height: 860 })
  console.log('ok - the tools do not move with the pane name')

  // ── Earlier output toggles on the focused pane, and only on it ──
  reset()
  await openSplit()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  await pane('pane-a').locator('.xterm').click()
  await expect(page.getByRole('toolbar', { name: 'Terminal tools for alpha' })).toBeVisible()
  {
    const snapshot = pane('pane-a').getByRole('region', { name: 'Earlier terminal output', exact: true })
    const before = ['a', 'b', 'c'].map(x => sockets.get(`sess-${x}`).input.length)
    await pickMore('Earlier output')
    await expect(pane('pane-a').getByRole('region', { name: 'Scrollable terminal output' })).toContainText('earlier output 399')
    // The pane beside it keeps its live screen: the toggle is the focused pane's own.
    await expect(pane('pane-b').getByRole('region', { name: 'Earlier terminal output' })).toHaveCount(0)
    await expect((await moreMenu()).getByRole('menuitemcheckbox', { name: 'Earlier output' })).toHaveAttribute('aria-checked', 'true')
    await inMore(page.getByRole('menu', { name: 'More actions' }), 'Earlier output').click()
    await expect(snapshot).toHaveCount(0)
    await expect(pane('pane-a').locator('.xterm')).toBeVisible()
    // A third press opens it again cleanly: one read per opening, and one copy of the buffer.
    const reads = historyReads
    await pickMore('Earlier output')
    await expect(snapshot).toContainText('earlier output 0')
    await expect(snapshot.locator('pre')).toHaveCount(1)
    expect(historyReads).toBe(reads + 1)
    await pickMore('Earlier output')
    await expect(snapshot).toHaveCount(0)
    // No pane's shell was typed into while the snapshot was open or closed.
    expect(['a', 'b', 'c'].map(x => sockets.get(`sess-${x}`).input.length)).toEqual(before)
  }
  console.log('ok - Earlier output toggles on the focused pane only')

  // ── live search from the keyboard, the actions menu from the keyboard, and Escape from earlier output ──
  reset()
  await openSplit()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  await pane('pane-a').locator('.xterm').click()
  {
    sockets.get('sess-a').socket.send(Buffer.from('\x1b[2J\x1b[Hneedle one needle two needle three\r\n'))
    await expect(pane('pane-a')).toContainText('needle one')
    // Let xterm finish the write and its 200 ms re-highlight so it cannot re-find after the search opens.
    await page.waitForTimeout(800)
    const sentBefore = ['a', 'b', 'c'].map(x => sockets.get(`sess-${x}`).input.length)
    // Ctrl+Shift+F opens the search from the terminal, with its field focused.
    await page.keyboard.press('Control+Shift+F')
    const find = page.getByLabel('Find in terminal')
    await expect(find).toBeFocused()
    // The search form makes the pane shorter, and xterm's deferred resize re-highlights and moves the
    // selected match. Let that settle before the first search, or it fires after the query and resets the
    // position while Enter is trying to advance it.
    await page.waitForTimeout(400)
    await find.fill('needle')
    await expect(pane('pane-a').getByText('1 / 3', { exact: true })).toBeVisible()
    // The whole bar is in view in a narrow pane.
    await expect(page.getByRole('button', { name: 'Close search', exact: true })).toBeInViewport({ ratio: 1 })
    expect(await page.locator('form.find').evaluate(el => el.scrollWidth <= el.clientWidth && el.offsetHeight <= 44)).toBe(true)
    await find.press('Enter')
    await expect(pane('pane-a').getByText('2 / 3', { exact: true })).toBeVisible()
    await find.press('Shift+Enter')
    await expect(pane('pane-a').getByText('1 / 3', { exact: true })).toBeVisible()
    // The keyboard toggle closes search too, and drops the query and its highlights the way Escape does.
    await pane('pane-a').locator('textarea').focus()
    await page.keyboard.press('Control+Shift+F')
    await expect(find).toHaveCount(0)
    await page.keyboard.press('Control+Shift+F')
    await expect(find).toBeFocused()
    await expect(find).toHaveValue('')
    // An empty query clears the status and the decorations; no match says so and turns the arrows off.
    await find.fill('')
    await expect(pane('pane-a').getByText('1 / 3', { exact: true })).toHaveCount(0)
    await find.fill('absent')
    await expect(pane('pane-a').getByText('No matches', { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Next match', exact: true })).toBeDisabled()
    await expect(page.getByRole('button', { name: 'Previous match', exact: true })).toBeDisabled()
    // Escape closes the search and puts the keyboard back in the terminal; no search key reached a shell.
    await find.press('Escape')
    await expect(find).toHaveCount(0)
    await expect(pane('pane-a').locator('textarea')).toBeFocused()
    expect(['a', 'b', 'c'].map(x => sockets.get(`sess-${x}`).input.length)).toEqual(sentBefore)

    // Above xterm's highlight limit the status keeps the count and drops the position.
    sockets.get('sess-a').socket.send(Buffer.from('\x1b[2J\x1b[H' + 'needle\r\n'.repeat(1001) + 'end-of-many\r\n'))
    await expect(pane('pane-a')).toContainText('end-of-many')
    await page.waitForTimeout(800)
    await page.keyboard.press('Control+Shift+F')
    await expect(find).toBeFocused()
    await page.waitForTimeout(400)
    await find.fill('needle')
    await expect(pane('pane-a').getByText('1 / 1000+', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Previous match', exact: true }).click()
    await expect(pane('pane-a').getByText('1000+ matches', { exact: true })).toBeVisible()
    // Escape works from the search controls, not only from its field.
    await page.keyboard.press('Escape')
    await expect(find).toHaveCount(0)
    await expect(pane('pane-a').locator('textarea')).toBeFocused()

    // Shift+F10 and the ContextMenu key open the actions menu, with its first enabled item focused.
    await page.keyboard.press('Shift+F10')
    const menu = page.getByRole('menu', { name: 'Terminal actions' })
    await expect(menu).toBeVisible()
    await expect(menu.locator('button:not(:disabled)').first()).toBeFocused()
    const box = await menu.boundingBox()
    expect(box.x).toBeGreaterThanOrEqual(0)
    expect(box.x + box.width).toBeLessThanOrEqual(await page.evaluate(() => innerWidth) + 1)
    expect(box.y).toBeGreaterThanOrEqual(0)
    expect(box.y + box.height).toBeLessThanOrEqual(await page.evaluate(() => innerHeight) + 1)
    await page.keyboard.press('Escape')
    await expect(menu).toHaveCount(0)
    await expect(pane('pane-a').locator('textarea')).toBeFocused()
    await page.keyboard.press('ContextMenu')
    await expect(menu).toBeVisible()
    await expect(menu.locator('button:not(:disabled)').first()).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(menu).toHaveCount(0)
    // A selection that clears while the menu is open disables Copy selection under the focus; the keyboard stays in
    // the menu, so Escape still closes it. (A double click selects a word; the alternate screen clears the selection.)
    const word = await pane('pane-a').locator('.xterm-rows').getByText('end-of-many').boundingBox()
    await page.mouse.dblclick(word.x + 12, word.y + word.height / 2)
    await expect(pane('pane-a').locator('textarea')).toBeFocused()
    await page.keyboard.press('Shift+F10')
    const copySelection = menu.getByRole('menuitem', { name: 'Copy selection' })
    await expect(copySelection).toBeFocused()
    sockets.get('sess-a').socket.send(Buffer.from('\x1b[?1049h'))
    await expect(copySelection).toBeDisabled()
    await expect(menu.locator('button:not(:disabled)').first()).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(menu).toHaveCount(0)
    sockets.get('sess-a').socket.send(Buffer.from('\x1b[?1049l'))

    // Earlier output closes on Escape from its search field and from the output region.
    const snapshot = pane('pane-a').getByRole('region', { name: 'Earlier terminal output', exact: true })
    await pickMore('Earlier output')
    await expect(snapshot).toBeVisible()
    await page.getByLabel('Find in earlier output').focus()
    await page.keyboard.press('Escape')
    await expect(snapshot).toHaveCount(0)
    await expect(pane('pane-a').locator('textarea')).toBeFocused()
    await page.keyboard.press('Shift+PageUp')
    await expect(snapshot).toBeVisible()
    await pane('pane-a').getByRole('region', { name: 'Scrollable terminal output' }).focus()
    await page.keyboard.press('Escape')
    await expect(snapshot).toHaveCount(0)
    await expect(pane('pane-a').locator('textarea')).toBeFocused()
    expect(['a', 'b', 'c'].map(x => sockets.get(`sess-${x}`).input.length)).toEqual(sentBefore)
    // A snapshot left open in another pane does not swallow Escape from the terminal being typed in.
    await pane('pane-a').locator('.xterm').click()
    await page.keyboard.press('Shift+PageUp')
    await expect(snapshot).toBeVisible()
    await pane('pane-b').locator('.xterm').click()
    await page.keyboard.press('Escape')
    await expect(snapshot).toBeVisible()
    await pane('pane-a').getByRole('region', { name: 'Scrollable terminal output' }).focus()
    await page.keyboard.press('Escape')
    await expect(snapshot).toHaveCount(0)
  }
  console.log('ok - live search, the actions menu and earlier output all work from the keyboard')

  // ── Alt+Shift+arrow moves focus ──
  reset()
  await openSplit()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  await quiet(); patches = []
  await pane('pane-a').locator('.xterm').click()
  {
    const sent = ['a', 'b', 'c'].map(x => sockets.get(`sess-${x}`).input.length)
    await chord('ArrowRight')
    await expect(pane('pane-b')).toHaveClass(/focused/)
    await expect(pane('pane-b').locator('textarea')).toBeFocused()
    await chord('ArrowDown')
    await expect(pane('pane-c')).toHaveClass(/focused/)
    await chord('ArrowUp')
    await expect(pane('pane-a')).toHaveClass(/focused/)
    await expect(pane('pane-a').locator('textarea')).toBeFocused()
    // No arrow reached a shell.
    expect(['a', 'b', 'c'].map(x => sockets.get(`sess-${x}`).input.length)).toEqual(sent)
    await chord('ArrowRight')
    await quiet()
    expect(tabDoc('tab-three').active).toBe('pane-b')
    // Alt+Shift+] and [ change tab; Alt+Shift+2 picks the second. Focus follows into the chosen tab.
    await chord('BracketRight')
    await expect(tab('four')).toHaveAttribute('aria-selected', 'true')
    await expect(pane('pane-d1').locator('textarea')).toBeFocused()
    await chord('BracketLeft')
    await expect(tab('deploy')).toHaveAttribute('aria-selected', 'true')
    await expect(pane('pane-b').locator('textarea')).toBeFocused()
    await chord('Digit3')
    await expect(tab('nine')).toHaveAttribute('aria-selected', 'true')
    await expect(pane('pane-n1').getByRole('button', { name: 'Actions for n1' })).toBeFocused()
  }
  // Keyboard shortcuts in ⋯ lists them, and the terminal's own keys after them.
  await pickMore('Keyboard shortcuts')
  {
    const keys = page.getByRole('dialog', { name: 'Keyboard shortcuts' })
    for (const words of ['Alt+Shift+D', 'Split right', 'Ctrl+Shift+F', 'Shift+PageUp', 'Shift+F10']) await expect(keys).toContainText(words)
    await expect(keys.getByRole('heading', { name: 'Terminal' })).toBeVisible()
    await keys.getByRole('button', { name: 'Close Keyboard shortcuts' }).click()
    await expect(keys).toHaveCount(0)
  }
  console.log('ok - Alt+Shift+arrow moves focus')

  // ── chords stay out of text fields ──
  reset()
  await openDesk()
  await attached(['sess-deploy'])
  await quiet(); patches = []
  // One pane: nothing to zoom between.
  await expect(page.getByRole('button', { name: 'Zoom' })).toBeDisabled()
  await expect(pane('pane-deploy')).toHaveAttribute('aria-current', 'true')
  await tab('db').focus()
  await page.keyboard.press('F2')
  {
    const field = tablist.getByRole('textbox', { name: 'Tab name' })
    await expect(field).toBeFocused()
    await chord('KeyW')
    await chord('KeyD')
    await page.waitForTimeout(300)
    await expect(page.getByRole('dialog')).toHaveCount(0)
    expect(creates).toEqual([])
    await expect(field).toBeFocused()
    await field.press('Escape')
  }
  // Held down, Alt+Shift+D starts one shell, not one per repeat.
  await pane('pane-deploy').locator('.xterm').click()
  await page.keyboard.down('Alt'); await page.keyboard.down('Shift')
  await page.keyboard.down('KeyD'); await page.keyboard.down('KeyD'); await page.keyboard.down('KeyD')
  await page.keyboard.up('KeyD'); await page.keyboard.up('Shift'); await page.keyboard.up('Alt')
  await expect(page.locator('.desk-pane')).toHaveCount(2)
  await page.waitForTimeout(500)
  expect(creates).toHaveLength(1)
  console.log('ok - chords stay out of text fields')

  // ── a pane's failure leaves its neighbours live ──
  reset()
  failing.add('sess-b')
  await openSplit()
  await expect.poll(() => sockets.get('sess-b')?.closed).toBe(true)
  await expect(pane('pane-b')).toHaveAttribute('data-state', 'reconnecting')
  await expect(pane('pane-b')).toContainText('The connection to this shell was interrupted.')
  await expect(pane('pane-a')).toHaveAttribute('data-state', 'live')
  await expect(pane('pane-c')).toHaveAttribute('data-state', 'live')
  await expect(pane('pane-a').locator('.word')).toHaveText('Running')
  expect(sockets.get('sess-a').closed).toBe(false)
  expect(sockets.get('sess-c').closed).toBe(false)
  await pane('pane-c').locator('.xterm').click()
  await pickMore('Interrupt')
  await expect.poll(() => sockets.get('sess-c').input).toContain('\x03')
  // A pane that comes back to the shell it lost says so; one that never dropped says nothing.
  await expect(pane('pane-b').getByText('Reconnected to the same shell.')).toHaveCount(0)
  failing.delete('sess-b')
  await pane('pane-b').getByRole('button', { name: 'Retry now' }).click()
  await expect(pane('pane-b')).toHaveAttribute('data-state', 'live')
  await expect(pane('pane-b').getByRole('status').filter({ hasText: 'Reconnected to the same shell.' })).toBeVisible()
  await expect(pane('pane-a').getByText('Reconnected to the same shell.')).toHaveCount(0)
  console.log("ok - a pane's failure leaves its neighbours live")

  // ── a pane whose machine is not reporting keeps its terminal and says so ──
  {
    reset()
    machines[0].ready = false
    try {
      await page.goto(`${base}/desks/desk-prod`)
      await expect(pane('pane-deploy')).toHaveAttribute('data-state', 'machineOffline')
      await expect(pane('pane-deploy').locator('.tag')).toHaveText('Machine offline')
      await expect(pane('pane-deploy').getByRole('heading', { name: 'studio is not reporting.' })).toBeVisible()
      await expect(pane('pane-deploy')).toContainText('The shell may still be running there. Nothing you typed is resent.')
      await expect(pane('pane-deploy').locator('.xterm')).toBeVisible()
      await expect(pane('pane-deploy').getByRole('button', { name: 'Retry now' })).toBeVisible()
      expect(creates).toEqual([])
    } finally { machines[0].ready = true }
    console.log('ok - a pane whose machine is not reporting keeps its terminal and says so')
  }

  // ── a pane whose agent ended its turn with work still running ──
  reset()
  sessions = sessions.map(x => x.id === 'sess-a' ? { ...x, tool: 'claude', attention: 'working', attentionSource: 'chat', chatStatus: 'background' } : x)
  await openSplit()
  await expect(pane('pane-a')).toHaveAttribute('data-state', 'live')
  await expect(pane('pane-a').locator('.word')).toHaveText(/^In background\./)
  await expect(pane('pane-a').locator('.word')).toHaveAttribute('data-held', '')
  await expect(pane('pane-a').locator('.word .status-ring')).toBeVisible()
  await expect(pane('pane-a').locator('.word .vh')).toHaveText('. Turn ended; work it started is still running.')
  // The word is in the status text colour and keeps AA on the pane's tinted header (pane-a is red).
  const pair = await pane('pane-a').locator('.word').evaluate(el => {
    const parse = c => { const n = c.match(/[\d.]+/g).map(Number); return c.startsWith('color(') ? [n[0] * 255, n[1] * 255, n[2] * 255, n[3] ?? 1] : [n[0], n[1], n[2], n[3] ?? 1] }
    let bg = [0, 0, 0, 0]
    for (let node = el; node && bg[3] < 1; node = node.parentElement) {
      const c = parse(getComputedStyle(node).backgroundColor)
      if (c[3] === 0) continue
      const a = bg[3] + c[3] * (1 - bg[3])
      bg = [0, 1, 2].map(i => (bg[i] * bg[3] + c[i] * c[3] * (1 - bg[3])) / a).concat(a)
    }
    return [parse(getComputedStyle(el).color), bg]
  })
  const lum = c => { const [r, g, b] = c.slice(0, 3).map(v => { v /= 255; return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4 }); return 0.2126 * r + 0.7152 * g + 0.0722 * b }
  const [hi, lo] = [lum(pair[0]), lum(pair[1])].sort((a, b) => b - a)
  expect((hi + 0.05) / (lo + 0.05), `held word on the tinted pane header: ${JSON.stringify(pair)}`).toBeGreaterThanOrEqual(4.5)
  if (process.env.REET_BACKGROUND_SHOTS) { await mkdir(process.env.REET_BACKGROUND_SHOTS, { recursive: true }); await pane('pane-a').locator('header').screenshot({ path: `${process.env.REET_BACKGROUND_SHOTS}/desk-pane.png` }) }
  console.log('ok - a held pane says In background with the hollow ring')

  // ── theatre leaves the row and the panes ──
  reset()
  await openSplit()
  await pickMore('Theatre view')
  await expect(page.locator('.site-header')).toBeHidden()
  await expect(page.locator('.status-bar')).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'split desk', level: 1 })).toBeVisible()
  await expect(tablist).toBeVisible()
  await expect(page.locator('.desk-pane:visible')).toHaveCount(3)
  await page.getByRole('button', { name: 'Exit theatre view' }).click()
  await expect(page.getByRole('button', { name: 'More actions' })).toBeFocused()
  await expect(page.locator('.site-header')).toBeVisible()
  await expect(page.locator('.status-bar')).toBeVisible()
  console.log('ok - theatre leaves the row and the panes')

  // ── the pane header follows the session's folder ──
  reset()
  await openDesk()
  {
    const dir = pane('pane-deploy').locator('.ph .dir')
    await expect(dir).toHaveText('~/PROD_reet')
    const deep = '/home/dev/PROD_reet/web/src/lib/desks/fixtures/a-rather-long-folder-name'
    sessions = sessions.map(x => x.id === 'sess-deploy' ? { ...x, liveDir: deep } : x)
    // The page reads the sessions again when it comes back into view (and every 15 s).
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await expect(dir).toHaveAttribute('title', deep)
    await expect(dir).toHaveText(/^~\/PROD_re.*….*a-rather-long-folder-name$/)
    expect([...(await dir.textContent())].length).toBe(48)
    sessions = sessions.map(x => x.id === 'sess-deploy' ? { ...x, liveDir: '/home/dev' } : x)
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await expect(dir).toHaveText('~')
  }
  console.log("ok - the pane header follows the session's folder")

  // ── swap, move to tab and drag to an edge ──
  reset()
  await openSplit()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  await quiet(); patches = []
  await page.getByRole('button', { name: 'Actions for alpha' }).click()
  await page.getByRole('menuitem', { name: 'Swap with…' }).click()
  await page.getByRole('menu', { name: 'Swap alpha with' }).getByRole('menuitem', { name: 'gamma' }).click()
  await quiet()
  expect(tabDoc('tab-three').root).toEqual({ split: 'down', ratio: 0.5, a: { split: 'right', ratio: 0.5, a: leaf('pane-c'), b: leaf('pane-b') }, b: leaf('pane-a') })
  expect(['a', 'b', 'c'].every(x => !sockets.get(`sess-${x}`).closed)).toBe(true)
  expect((await pane('pane-a').boundingBox()).y).toBeGreaterThan((await pane('pane-c').boundingBox()).y + 100)
  await page.getByRole('button', { name: 'Actions for beta' }).click()
  await page.getByRole('menuitem', { name: 'Move to tab…' }).click()
  await page.getByRole('menu', { name: 'Move beta to tab' }).getByRole('menuitem', { name: 'four' }).click()
  await expect(tab('four')).toHaveAttribute('aria-selected', 'true')
  await quiet()
  expect(tabDoc('tab-three').panes['pane-b']).toBeUndefined()
  expect(tabDoc('tab-four').panes['pane-b']).toMatchObject({ session: 'sess-b' })
  expect(tabDoc('tab-four').root.a).toEqual({ split: 'right', ratio: 0.5, a: leaf('pane-d1'), b: leaf('pane-b') })
  expect(lastDoc().active).toBe('tab-four')
  // Dragging d4's header onto d1's left edge puts it there, with a preview while it is over the edge.
  {
    const target = await pane('pane-d1').boundingBox()
    await pane('pane-d4').locator('.ph .nm').dragTo(pane('pane-d1'), { targetPosition: { x: 6, y: target.height / 2 } })
    await quiet()
    const root = tabDoc('tab-four').root
    expect(root.a).toEqual({ split: 'right', ratio: 0.5, a: { split: 'right', ratio: 0.5, a: leaf('pane-d4'), b: leaf('pane-d1') }, b: leaf('pane-b') })
  }
  console.log('ok - swap, move to tab and drag to an edge')

  // ── a phone shows one pane, with the names as chips ──
  {
    reset()
    const phoneContext = await browser.newContext({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true })
    const pp = await phoneContext.newPage()
    pp.on('pageerror', error => errors.push(error.message))
    await pp.route('**/api/**', api)
    await pp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
    await pp.goto(`${base}/desks/desk-split`)
    const chips = pp.getByRole('group', { name: 'Panes on this tab' })
    await expect(chips.locator('.chip-name')).toHaveText(['alpha', 'beta', 'gamma'])
    await expect(chips.locator('.chip-host')).toHaveText(['studio', 'studio', 'studio'])
    await expect(chips.getByRole('button', { name: 'alpha' })).toHaveAttribute('aria-pressed', 'true')
    await expect(pp.locator('.desk-pane:visible')).toHaveCount(1)
    await expect(pp.locator('.desk-pane[data-pane="pane-a"]')).toBeVisible()
    await chips.getByRole('button', { name: 'beta' }).tap()
    await expect(pp.locator('.desk-pane[data-pane="pane-b"]')).toBeVisible()
    await expect(pp.locator('.desk-pane[data-pane="pane-a"]')).toBeHidden()
    expect((await chips.getByRole('button', { name: 'beta' }).boundingBox()).height).toBeGreaterThanOrEqual(44)
    // No splits, presets or zoom on a phone, and the saved tree is left as it was.
    await expect(pp.getByRole('button', { name: 'Layout' })).toHaveCount(0)
    await expect(pp.getByRole('button', { name: 'Split right' })).toHaveCount(0)
    await expect(pp.getByRole('button', { name: 'Zoom' })).toHaveCount(0)
    await expect(pp.getByRole('separator')).toHaveCount(0)
    await pp.waitForTimeout(700)
    expect(desks.get('desk-split').doc.tabs[0].root).toEqual(twoPlusOne)
    expect(await pp.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    if (shots) await pp.screenshot({ path: `${shots}/desk-split-phone.png` })
    await phoneContext.close()
  }
  console.log('ok - a phone shows one pane, with the names as chips')
}

/** What each state of a pane offers: Reopen, history, Continue, the start-up command and templates. */
async function statesPart() {
  // ── each pane state shows its action ──
  {
    resetStates()
    await openStates()
    const cases = [
      ['pane-lost', 'lost', 'Lost', 'studio restarted, so this shell was lost.', 'Reopen in ~/PROD_reet'],
      ['pane-ended', 'ended', 'Ended', 'This shell ended.', 'Reopen in ~/PROD_reet'],
      ['pane-agent', 'agentEnded', 'Agent ended', 'Claude Code finished in this pane.', 'Start a shell here'],
      ['pane-empty', 'empty', 'Not started', 'studio · ~/PROD_reet', 'Start'],
      ['pane-removed', 'machineGone', 'Machine removed', 'This machine was removed from reet.', 'Choose a machine'],
      ['pane-elsewhere', 'elsewhere', 'Open elsewhere', 'This terminal is open in another window.', 'Use it here'],
      ['pane-offline', 'reconnecting', 'Reconnecting', 'The connection to this shell was interrupted.', 'Retry now'],
    ]
    for (const [id, state, tag, heading, primary] of cases) await expectCard(id, state, tag, heading, primary)
    await expect(pane('pane-lost')).toContainText("It was in ~/PROD_reet. A new shell opens there with this pane's command history.")
    await expect(pane('pane-lost').getByRole('button', { name: 'Close pane' })).toBeVisible()
    // Where the agent's own resume is not on offer the card offers only the plain shell.
    await expect(pane('pane-agent')).toContainText('Start a plain shell in ~/app.')
    await expect(pane('pane-agent')).not.toContainText('Continue the same conversation')
    await expect(pane('pane-agent').getByRole('button', { name: 'Continue' })).toHaveCount(0)
    await expect(pane('pane-elsewhere')).toContainText('A terminal has one keyboard at a time.')
    // Folder gone and folder unavailable are what a reopen finds.
    await pane('pane-folder').getByRole('button', { name: 'Reopen in ~/old' }).click()
    await expectCard('pane-folder', 'folderGone', 'Folder gone', '~/old no longer exists on studio.', 'Choose a folder')
    await expect(pane('pane-folder')).toContainText("reet won't quietly open somewhere else.")
    await expect(pane('pane-folder').getByRole('button', { name: 'Reopen in home' })).toBeVisible()
    await pane('pane-unavail').getByRole('button', { name: 'Reopen in ~/locked' }).click()
    await expectCard('pane-unavail', 'folderUnavailable', 'Folder unavailable', "reet couldn't open a shell in ~/locked on studio.", 'Choose a folder')
    // The change is said once, politely; the cards drawn on opening are not read out.
    await expect(pane('pane-unavail').locator('[role=status]')).toHaveText("Folder unavailable. reet couldn't open a shell in ~/locked on studio.")
    await expect(pane('pane-lost').locator('[role=status]')).toHaveText('')
    // Every action is reachable by keyboard.
    await pane('pane-lost').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).focus()
    await page.keyboard.press('Tab')
    await expect(pane('pane-lost').getByRole('button', { name: 'Close pane' })).toBeFocused()
    // A keyboard focus into another pane makes it the focused one, as a press does.
    await page.keyboard.press('Tab')
    await expect(pane('pane-offline').getByRole('button', { name: 'Actions for offline' })).toBeFocused()
    await expect(pane('pane-offline')).toHaveClass(/focused/)
    await expect(pane('pane-offline')).toHaveAttribute('aria-current', 'true')
    await expect(pane('pane-lost')).not.toHaveClass(/focused/)
    if (shots) await page.screenshot({ path: `${shots}/desk-states-light.png` })
    console.log('ok - each pane state shows its action')
  }

  // ── opening a desk with lost panes sends no reopen ──
  resetStates()
  await openStates()
  await quiet()
  expect(reopens).toEqual([])
  expect(creates).toEqual([])
  await expect(page.getByRole('button', { name: /^Reopen all/ })).toHaveText('Reopen all (4)')
  console.log('ok - opening a desk with lost panes sends no reopen')

  // ── Reopen calls the route once and mounts the new session ──
  {
    resetStates()
    await openStates()
    const before = desks.get('desk-states').version
    await pane('pane-lost').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
    await expect(pane('pane-lost')).toHaveAttribute('data-state', 'live')
    expect(reopens).toEqual([{ pane: 'pane-lost', expect: before }])
    await attached(['sess-re-1'])
    // A reopen is a new shell, and the desk says so rather than calling it a reconnection.
    await expect(page.getByRole('status').filter({ hasText: 'Opened a new shell in ~/PROD_reet.' })).toBeVisible()
    await expect(page.getByText('Reconnected to the same shell.')).toHaveCount(0)
    // The desk the route answered with is the one autosave now holds: the next edit saves on its version.
    await pane('pane-lost').getByRole('button', { name: 'Actions for lost one' }).click()
    await page.getByRole('menuitem', { name: 'Rename' }).click()
    await page.getByRole('textbox', { name: 'Pane name' }).fill('found one')
    await page.keyboard.press('Enter')
    await expect.poll(() => patches.length).toBe(1)
    expect(patches[0].expect).toBe(before + 1)
    expect(patches[0].doc.tabs[0].panes['pane-lost'].session).toBe('sess-re-1')
    await quiet()
    expect(reopens.length).toBe(1)
    console.log('ok - Reopen calls the route once and mounts the new session')
  }

  // ── Reopen in home sends home true ──
  resetStates()
  await openStates()
  await pane('pane-folder').getByRole('button', { name: 'Reopen in ~/old' }).click()
  await pane('pane-folder').getByRole('button', { name: 'Reopen in home' }).click()
  await expect(pane('pane-folder')).toHaveAttribute('data-state', 'live')
  expect(reopens.map(r => r.home ?? false)).toEqual([false, true])
  console.log('ok - Reopen in home sends home true')

  // ── a stale reopen re-reads the desk and retries once ──
  {
    resetStates()
    await openStates()
    staleReopens = 1
    const before = desks.get('desk-states').version
    await pane('pane-ended').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
    await expect(pane('pane-ended')).toHaveAttribute('data-state', 'live')
    // Pressing the card makes its pane the focused one, which is saved first: the version sent is the saved one.
    expect(patches.map(p => p.expect)).toEqual([before])
    expect(reopens.map(r => r.expect)).toEqual([before + 1, before + 2])
    // Twice stale: it gives up and says so in the card.
    staleReopens = 2
    await pane('pane-lost').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
    await expect(pane('pane-lost').getByRole('alert')).toHaveText('This desk changed in another window. Try again.')
    expect(reopens.length).toBe(4)
    console.log('ok - a stale reopen re-reads the desk and retries once')
  }

  // ── a reopen slower than the desk's save is asked for once: the press's own focus is saved before it, not during ──
  {
    resetStates()
    await openStates()
    reopenDelay = 600
    await pane('pane-ended').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
    await expect(pane('pane-ended')).toHaveAttribute('data-state', 'live')
    expect(reopens).toEqual([{ pane: 'pane-ended', expect: 2 }])
    reopenDelay = 0
    console.log('ok - a slow reopen is asked for once')
  }

  // ── Reopen all reopens one at a time and reports the one that failed ──
  {
    resetStates()
    const p = (id, name) => ({ ...paneOf(id, name, `sess-${id}`, '/home/dev/PROD_reet') })
    const names = ['web', 'api', 'db', 'logs', 'jobs', 'cache']
    for (const n of names) sessions.push({ ...running(`sess-${n}`, n), state: 'lost' })
    desks.set('desk-many', deskOf('desk-many', 'after reboot', [
      { id: 'tab-m1', name: 'one', colour: '', root: sideOf(['web', 'api', 'db']), zoomed: '', active: 'web', panes: Object.fromEntries(names.slice(0, 3).map(n => [n, p(n, n)])) },
      { id: 'tab-m2', name: 'two', colour: '', root: sideOf(['logs', 'jobs', 'cache']), zoomed: '', active: 'logs', panes: Object.fromEntries(names.slice(3).map(n => [n, p(n, n)])) },
    ]))
    reopenFail.set('db', { status: 409, json: { error: 'That folder no longer exists on studio.', code: 'folder_gone' } })
    reopenDelay = 400
    await page.goto(`${base}/desks/desk-many`)
    await expect(page.getByRole('heading', { name: 'after reboot', level: 1 })).toBeVisible()
    await quiet()
    expect(reopens).toEqual([])
    await page.getByRole('button', { name: 'Reopen all (6)' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'new shells' })).toContainText('Opened 5 new shells. 1 could not be opened: db (folder gone).', { timeout: 20_000 })
    expect(reopenMost).toBe(1)
    expect(new Set(reopens.map(r => r.pane))).toEqual(new Set(names))
    expect(sessions.filter(s => s.id.startsWith('sess-re-')).length).toBe(5)
    await expect(pane('db')).toHaveAttribute('data-state', 'folderGone')
    await expect(pane('web')).toHaveAttribute('data-state', 'live')
    await expect(page.getByRole('button', { name: /^Reopen all/ })).toHaveCount(0)
    console.log('ok - Reopen all reopens one at a time and reports the one that failed')
  }

  // ── the limit is checked in the browser and no request is sent ──
  resetStates()
  sessions = [...sessions, ...Array.from({ length: 24 - sessions.filter(s => s.state === 'running').length }, (_, i) => running(`sess-fill-${i}`, `fill ${i}`))]
  await openStates()
  await pane('pane-lost').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
  await expectCard('pane-lost', 'limit', 'At the limit', 'studio already has 24 sessions running.', 'Try again')
  await pane('pane-lost').getByRole('button', { name: 'Try again' }).click()
  await quiet()
  expect(reopens).toEqual([])
  expect(creates).toEqual([])
  console.log('ok - the limit is checked in the browser and no request is sent')

  // ── Choose a folder writes the folder, then reopens there ──
  resetStates()
  await openStates()
  await pane('pane-folder').getByRole('button', { name: 'Reopen in ~/old' }).click()
  await pane('pane-folder').getByRole('button', { name: 'Choose a folder' }).click()
  {
    const dialog = page.getByRole('dialog', { name: 'Choose a folder' })
    await expect(dialog.getByRole('combobox', { name: 'Machine' })).toBeDisabled()
    await dialog.getByRole('textbox', { name: 'Folder', exact: true }).fill('/home/dev/new')
    reopenFail.delete('pane-folder')
    await dialog.getByRole('button', { name: 'Reopen' }).click()
    await expect(dialog).toHaveCount(0)
  }
  await expect(pane('pane-folder')).toHaveAttribute('data-state', 'live')
  expect(patches.at(-1).doc.tabs[0].panes['pane-folder'].dir).toBe('/home/dev/new')
  expect(reopens.at(-1)).toEqual({ pane: 'pane-folder', expect: desks.get('desk-states').version - 1 })
  console.log('ok - Choose a folder writes the folder, then reopens there')

  // ── New tab and Split send the pane id with the create ──
  {
    reset()
    await openDesk()
    await quiet(); patches = []
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'New shell…' }).click()
    await page.getByRole('dialog', { name: 'New shell' }).getByRole('button', { name: 'Open tab' }).click()
    await expect.poll(() => creates.length).toBe(1)
    await quiet()
    const added = lastDoc().tabs.at(-1)
    expect(creates[0].deskPane).toMatch(/^[0-9a-f]{16}$/)
    expect(Object.keys(added.panes)).toEqual([creates[0].deskPane])
    await openSplit()
    await attached(['sess-a', 'sess-b', 'sess-c'])
    await quiet(); patches = []
    await pane('pane-a').locator('.xterm').click()
    await page.getByRole('toolbar', { name: 'Terminal tools for alpha' }).getByRole('button', { name: 'Split right' }).click()
    await expect.poll(() => creates.length).toBe(2)
    await quiet()
    const fresh = Object.keys(tabDoc('tab-three').panes).filter(id => !['pane-a', 'pane-b', 'pane-c'].includes(id))
    expect(fresh).toEqual([creates[1].deskPane])
    // Pane ids are unique across the whole desk.
    expect(lastDoc().tabs.flatMap(t => Object.keys(t.panes)).filter(id => id === creates[1].deskPane)).toHaveLength(1)
    console.log('ok - New tab and Split send the pane id with the create')
  }

  // ── End the shell asks the machine to forget the pane's history ──
  reset()
  await openDesk()
  await page.getByRole('button', { name: 'Actions for reet' }).click()
  await page.getByRole('menuitem', { name: 'Close' }).click()
  await page.getByRole('dialog', { name: 'Close “reet”?' }).getByRole('button', { name: 'End the shell' }).click()
  await expect.poll(() => ends.length).toBe(1)
  expect(ends[0]).toMatchObject({ id: 'sess-deploy', removeHistory: false, forgetDesk: true })
  // A tab's close covers its panes the same way.
  await page.getByRole('button', { name: 'Actions for tab logs' }).click()
  await page.getByRole('menuitem', { name: 'Close tab' }).click()
  await page.keyboard.press('Enter')
  await expect.poll(() => ends.length).toBe(2)
  expect(ends[1]).toMatchObject({ id: 'sess-logs', forgetDesk: true })
  console.log("ok - End the shell asks the machine to forget the pane's history")

  // ── Take off this desk does not ──
  reset()
  await openDesk()
  await page.getByRole('button', { name: 'Actions for reet' }).click()
  await page.getByRole('menuitem', { name: 'Close' }).click()
  {
    const d = page.getByRole('dialog', { name: 'Close “reet”?' })
    await d.getByRole('radio', { name: /Take off this desk/ }).click()
    await d.getByRole('button', { name: 'Take off this desk' }).click()
  }
  await expect.poll(tabNames).toEqual(['logs', 'db'])
  await quiet()
  expect(ends).toEqual([])
  console.log('ok - Take off this desk does not')

  // ── History lists this pane first ──
  {
    reset()
    machines[0].capabilities.commandHistory = true
    histories.set('sess-a', { entries: [{ command: 'make deploy', source: 'pane' }, { command: 'ls -la', source: 'bash' }], sources: [{ source: 'pane', available: true }, { source: 'bash', available: true }], truncated: false, skipped: 0 })
    histories.set('sess-b', { entries: [{ command: 'git status', source: 'bash' }], sources: [{ source: 'pane', available: false, reason: 'This shell started before reet kept a history for its pane.' }, { source: 'bash', available: true }], truncated: false, skipped: 0 })
    await openSplit()
    await attached(['sess-a', 'sess-b', 'sess-c'])
    await pane('pane-a').locator('.xterm').click()
    await page.getByRole('toolbar', { name: 'Terminal tools for alpha' }).getByRole('button', { name: 'Recent history' }).click()
    const drawer = page.getByRole('dialog', { name: 'Command history' })
    await expect(drawer.locator('.group h3')).toHaveText(['This pane', 'This machine'])
    await expect(drawer.getByRole('region', { name: 'This pane' })).toContainText('make deploy')
    await expect(drawer.getByRole('region', { name: 'This machine' })).toContainText('ls -la')
    await expect(drawer.getByRole('region', { name: 'This pane' })).not.toContainText('ls -la')
    await drawer.getByRole('button', { name: 'Close Command history' }).click()
    await expect(drawer).toHaveCount(0)
    await pane('pane-b').locator('.xterm').click()
    await page.getByRole('toolbar', { name: 'Terminal tools for beta' }).getByRole('button', { name: 'Recent history' }).click()
    await expect(drawer.locator('.group h3')).toHaveText(['This pane', 'This machine'])
    await expect(drawer.getByRole('region', { name: 'This pane' })).toContainText('This shell started before reet kept a history for its pane.')
    await expect(drawer.getByRole('region', { name: 'This machine' })).toContainText('git status')
    await drawer.getByRole('button', { name: 'Close Command history' }).click()
    console.log('ok - History lists this pane first')
  }

  // ── Continue on an ended agent pane binds the new session ──
  {
    resetStates()
    machines[0].capabilities.resume = true
    // A lost agent says it was lost, and still offers the agent's own resume.
    sessions = sessions.map(x => x.id === 'sess-agent' ? { ...x, state: 'lost' } : x)
    await openStates()
    await expectCard('pane-agent', 'agentLost', 'Lost', 'studio restarted, so this shell was lost.', 'Continue')
    await expect(pane('pane-agent')).toContainText('Continue the same conversation, or start a plain shell in ~/app.')
    await expect(pane('pane-agent').getByRole('button', { name: 'Start a shell here' })).toBeVisible()
    await quiet(); patches = []
    await pane('pane-agent').getByRole('button', { name: 'Continue' }).click()
    await expect(pane('pane-agent')).toHaveAttribute('data-state', 'live')
    expect(creates).toHaveLength(1)
    expect(creates[0]).toMatchObject({ agentId: agent, tool: 'claude', resume: true, dir: '/home/dev/app' })
    expect(reopens).toEqual([])
    await expect.poll(() => patches.length).toBeGreaterThan(0)
    const bound = patches.at(-1).doc.tabs[0].panes['pane-agent']
    expect(bound).toMatchObject({ session: 'sess-new-1', kind: 'agent' })
    console.log('ok - Continue on an ended agent pane binds the new session')
  }

  // ── A chat that ended in its TUI, in a pane, continues as a chat in Sessions and is not bound into the pane ──
  {
    resetStates()
    // Cline has no terminal resume, so only its chat history can continue it; Claude's chat is not on this machine.
    machines[0].capabilities.acp = true
    machines[0].capabilities.acpAgents = [{ tool: 'cline', adapter: 'cline', state: 'available', history: true }]
    sessions = sessions.map(x => x.id === 'sess-agent' ? { ...x, tool: 'cline', acpSessionId: '1764950000000_abcde_cli' } : x)
    await openStates()
    await expectCard('pane-agent', 'agentEnded', 'Agent ended', 'Cline finished in this pane.', 'Continue with history')
    await expect(pane('pane-agent')).toContainText('Continue the same conversation in Sessions, or start a plain shell in ~/app.')
    await quiet(); patches = []
    await pane('pane-agent').getByRole('button', { name: 'Continue with history' }).click()
    await expect.poll(() => creates.length).toBe(1)
    expect(creates[0]).toMatchObject({ agentId: agent, tool: 'cline', structured: true, resumeAcp: '1764950000000_abcde_cli', dir: '/home/dev/app' })
    expect(creates[0].resume).toBeUndefined()
    await expect(page.getByRole('alert').filter({ hasText: 'continued as a chat' })).toContainText('“agent” continued as a chat, which a desk pane can\'t show. It is in Sessions.')
    // The pane keeps its card and its old session: a pane cannot show a chat, so nothing is bound into it.
    await expect(pane('pane-agent')).toHaveAttribute('data-state', 'agentEnded')
    await quiet()
    expect(patches.filter(x => x.doc.tabs[0].panes['pane-agent'].session !== 'sess-agent')).toEqual([])
    // Claude's chat is not on this machine and it has a terminal resume: the pane keeps offering that, bound as before.
    machines[0].capabilities.resume = true
    sessions = sessions.map(x => x.id === 'sess-agent' ? { ...x, tool: 'claude' } : x)
    await openStates()
    await expectCard('pane-agent', 'agentEnded', 'Agent ended', 'Claude Code finished in this pane.', 'Continue')
    await expect(pane('pane-agent')).toContainText('Continue the same conversation, or start a plain shell in ~/app.')
    await expect(pane('pane-agent').getByRole('button', { name: 'Continue with history' })).toHaveCount(0)
    console.log('ok - a chat that ended in its TUI continues as a chat in Sessions and is not bound into the pane')
  }

  // ── A session switched back to its chat, in a pane: the pane says so, offers the chat and attaches nothing ──
  {
    resetStates()
    machines[0].capabilities.acp = true
    const chatNow = on => { sessions = sessions.map(x => x.id === 'sess-agent' ? { ...x, state: 'running', exitCode: null, tool: 'opencode', structured: on, acpSessionId: 'ses_chat000000000000000000001' } : x) }
    chatNow(true)
    await openStates()
    await expectCard('pane-agent', 'chat', 'Chat', 'OpenCode is a chat now.', 'Open the chat')
    await expect(pane('pane-agent')).toContainText('A desk pane shows a terminal. Open the chat in Sessions, or switch it back to its terminal there.')
    await expect(pane('pane-agent').locator('.ph .word')).toHaveText('Chat')
    await expect(pane('pane-agent').locator('.xterm')).toHaveCount(0)
    await expect(pane('pane-agent').getByRole('button', { name: 'Close pane' })).toBeVisible()
    await quiet()
    expect(sockets.get('sess-agent')).toBeUndefined()
    // The action opens the chat in Sessions (the page is stood in for, so only the address is read).
    const sessionsAt = url => url.pathname === '/sessions'
    await page.route(sessionsAt, route => route.fulfill({ contentType: 'text/html', body: '<title>Sessions</title>' }))
    const opened = page.waitForRequest(request => request.isNavigationRequest() && request.url().includes('/sessions?agent=') && request.url().includes('session=sess-agent'))
    await pane('pane-agent').getByRole('button', { name: 'Open the chat' }).click()
    await opened
    await page.unroute(sessionsAt)
    // Switched back to its terminal, the same pane is a terminal again and attaches.
    chatNow(false)
    await openStates()
    await expect(pane('pane-agent')).toHaveAttribute('data-state', 'live')
    await attached(['sess-agent'])
    console.log('ok - a session switched back to its chat says so in its pane and offers the chat, and attaches nothing')
  }

  // ── A chat continuation in a pane: a refused one shows the refusal, a stated refusal starts afresh, a project list that fails does not stop it ──
  {
    const clineChat = () => {
      resetStates()
      machines[0].capabilities.acp = true
      machines[0].capabilities.acpAgents = [{ tool: 'cline', adapter: 'cline', state: 'available', history: true }]
      sessions = sessions.map(x => x.id === 'sess-agent' ? { ...x, tool: 'cline', acpSessionId: '1764950000000_abcde_cli', projectId: 'fp-app' } : x)
    }
    const press = () => pane('pane-agent').getByRole('button', { name: 'Continue with history' }).click()
    const sentNotice = page.getByRole('alert').filter({ hasText: 'continued as a chat' })
    // The machine refuses a conversation that is already open as a chat after the controller has reserved the row: the
    // controller answers the closed row with 200, and nothing started, so the desk must not say it is in Sessions.
    clineChat(); createClosed = true
    await openStates()
    await press()
    await expect(pane('pane-agent').getByRole('alert')).toHaveText('That conversation is already open as a chat.')
    await expect(sentNotice).toHaveCount(0)
    await expect(pane('pane-agent')).toHaveAttribute('data-state', 'agentEnded')
    expect(creates).toHaveLength(1)
    // Pressed again once it is closed, it asks afresh instead of replaying the refused request.
    createClosed = false
    await press()
    await expect(sentNotice).toContainText('continued as a chat')
    expect(creates).toHaveLength(2)
    expect(creates[1].requestId).not.toBe(creates[0].requestId)
    console.log('ok - a chat continuation the machine refused shows the refusal and asks afresh next time')

    // An answer nobody could trust is asked again under the same request id; a stated refusal starts nothing, so the next press is a new request.
    clineChat()
    createFail = [{ status: 503, json: { error: 'terminal machine is reconnecting; retry after it reconnects' } }, { status: 422, json: { error: 'Saved history is unavailable.' } }]
    await openStates()
    await press()
    await expect(pane('pane-agent').getByRole('alert')).toHaveText('terminal machine is reconnecting; retry after it reconnects')
    await press()
    await expect(pane('pane-agent').getByRole('alert')).toHaveText('Saved history is unavailable.')
    await press()
    await expect(sentNotice).toContainText('continued as a chat')
    expect(creates).toHaveLength(3)
    for (const c of creates) expect(c).toMatchObject({ tool: 'cline', structured: true, resumeAcp: '1764950000000_abcde_cli' })
    expect(creates[1].requestId).toBe(creates[0].requestId)
    expect(creates[2].requestId).not.toBe(creates[0].requestId)
    console.log('ok - a chat continuation repeats an uncertain request id and drops a refused one')

    // The chat launch carries the project itself, so a project list that cannot be read does not stop it (a terminal resume it would).
    clineChat(); projectsFail = true
    await openStates()
    await press()
    await expect(sentNotice).toContainText('It is in Sessions.')
    await expect(pane('pane-agent')).toHaveAttribute('data-state', 'agentEnded')
    expect(creates).toHaveLength(1)
    expect(creates[0]).toMatchObject({ tool: 'cline', structured: true, resumeAcp: '1764950000000_abcde_cli', projectId: 'fp-app' })
    console.log('ok - a chat continuation starts when the project list cannot be read')
  }

  // ── Start-up command… saves the command on the pane ──
  {
    resetStates()
    await openStates()
    await quiet(); patches = []
    await pane('pane-lost').getByRole('button', { name: 'Actions for lost one' }).click()
    await page.getByRole('menuitem', { name: 'Start-up command…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Start-up command' })
    const field = dialog.getByRole('textbox', { name: 'Command to offer when this pane is reopened' })
    await expect(field).toBeFocused()
    await expect(field).toHaveAttribute('maxlength', '2000')
    await expect(dialog.getByRole('button', { name: 'Remove' })).toHaveCount(0)
    await field.fill('npm run dev')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toHaveCount(0)
    await expect.poll(() => patches.length).toBe(1)
    expect(lastDoc().tabs[0].panes['pane-lost'].start).toBe('npm run dev')
    // Saving it runs nothing and offers nothing: the pane has no shell.
    await expect(page.locator('.sbar')).toHaveCount(0)
    await pane('pane-lost').getByRole('button', { name: 'Actions for lost one' }).click()
    await page.getByRole('menuitem', { name: 'Start-up command…' }).click()
    await expect(field).toHaveValue('npm run dev')
    await dialog.getByRole('button', { name: 'Remove' }).click()
    await expect.poll(() => patches.length).toBe(2)
    expect(lastDoc().tabs[0].panes['pane-lost'].start).toBe('')
    console.log('ok - Start-up command… saves the command on the pane')
  }

  // ── the start-up bar appears after Reopen and Run types the command once ──
  {
    resetStates()
    desks.get('desk-states').doc.tabs[0].panes['pane-lost'].start = 'npm run dev'
    await openStates()
    await expect(page.locator('.sbar')).toHaveCount(0)
    await pane('pane-lost').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
    await expect(pane('pane-lost')).toHaveAttribute('data-state', 'live')
    const bar = pane('pane-lost').getByRole('group', { name: 'Start-up command' })
    await expect(bar).toBeVisible()
    await expect(bar.locator('.lbl')).toHaveText('Start-up command')
    await expect(bar.locator('code')).toHaveText('npm run dev')
    await attached(['sess-re-1'])
    // Nothing is typed before the press.
    await quiet()
    expect(sockets.get('sess-re-1').input.join('')).not.toContain('npm run dev')
    if (shots) {
      // The bar at 1440 px, light and dark.
      await page.setViewportSize({ width: 1440, height: 900 })
      for (const theme of ['light', 'dark']) {
        await page.emulateMedia({ colorScheme: theme })
        await page.evaluate(t => document.documentElement.setAttribute('data-theme', t), theme)
        await page.waitForTimeout(300)
        await page.screenshot({ path: `${shots}/desk-startup-${theme}.png` })
      }
      await page.emulateMedia({ colorScheme: 'light' })
      await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'light'))
      await page.setViewportSize({ width: 1360, height: 860 })
    }
    await bar.getByRole('button', { name: 'Run' }).click()
    await expect(bar).toHaveCount(0)
    await expect.poll(() => sockets.get('sess-re-1').input.join('')).toContain('npm run dev\r')
    await quiet()
    expect(sockets.get('sess-re-1').input.join('').split('npm run dev').length - 1).toBe(1)
    console.log('ok - the start-up bar appears after Reopen and Run types the command once')
  }

  // ── Dismiss sends nothing ──
  {
    resetStates()
    desks.get('desk-states').doc.tabs[0].panes['pane-ended'].start = 'npm run dev'
    await openStates()
    await pane('pane-ended').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
    const bar = pane('pane-ended').getByRole('group', { name: 'Start-up command' })
    await expect(bar).toBeVisible()
    await attached(['sess-re-1'])
    await bar.getByRole('button', { name: 'Dismiss' }).click()
    await expect(bar).toHaveCount(0)
    await quiet()
    expect(sockets.get('sess-re-1').input.join('')).not.toContain('npm run dev')
    console.log('ok - Dismiss sends nothing')
  }

  // ── a live pane shows no start-up bar on load ──
  reset()
  desks.get('desk-prod').doc.tabs[0].panes['pane-deploy'].start = 'make watch'
  await openDesk()
  await attached(['sess-deploy'])
  await quiet()
  await expect(page.locator('.sbar')).toHaveCount(0)
  expect(sockets.get('sess-deploy').input.join('')).not.toContain('make watch')
  console.log('ok - a live pane shows no start-up bar on load')

  // ── Duplicate copies tabs without sessions ──
  {
    reset()
    await page.goto(`${base}/desks`)
    await page.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
    await page.goto(`${base}/desks`)
    await page.getByRole('button', { name: 'Actions for prod deploy' }).click()
    await page.getByRole('menuitem', { name: 'Duplicate' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Sorted.' })).toHaveText('Sorted. “prod deploy copy” added.')
    expect(posts).toEqual([{ name: 'prod deploy copy', colour: 'red', from: 'desk-prod', template: false }])
    await expect(page.getByRole('link', { name: 'prod deploy copy' })).toBeVisible()
    const copy = [...desks.values()].find(d => d.name === 'prod deploy copy')
    expect(copy.template).toBe(false)
    expect(copy.doc.tabs.map(t => t.name)).toEqual(['deploy', 'logs', 'db'])
    expect(copy.doc.tabs.flatMap(t => Object.values(t.panes).map(p => p.session))).toEqual(['', '', ''])
    await page.getByRole('link', { name: 'prod deploy copy' }).click()
    await expect(page.getByRole('heading', { name: 'prod deploy copy', level: 1 })).toBeVisible()
    await expect(page.locator('.desk-pane')).toHaveAttribute('data-state', 'empty')
    await quiet()
    expect(creates).toEqual([])
    expect(reopens).toEqual([])
    console.log('ok - Duplicate copies tabs without sessions')
  }

  // ── a desk from a template starts with Start in every pane ──
  {
    reset()
    // The db pane has no folder of its own: its Start opens in the home folder.
    desks.get('desk-prod').doc.tabs[2].panes['pane-db'].dir = ''
    await page.goto(`${base}/desks`)
    await page.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
    await page.goto(`${base}/desks`)
    await page.getByRole('button', { name: 'Actions for prod deploy' }).click()
    await page.getByRole('menuitem', { name: 'Save as template' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Sorted.' })).toHaveText('Sorted. “prod deploy template” is saved as a template.')
    expect(posts).toEqual([{ name: 'prod deploy template', colour: 'red', from: 'desk-prod', template: true }])
    // A template is not a desk card: it is under Templates, and offered under From a template.
    await expect(page.locator('.row:not(.tpl)').getByRole('link', { name: 'prod deploy template' })).toHaveCount(0)
    await expect(page.getByRole('region', { name: 'Templates' }).getByRole('link', { name: 'prod deploy template' })).toBeVisible()
    await page.getByRole('button', { name: 'From a template ▾' }).click()
    await page.getByRole('menu', { name: 'From a template' }).getByRole('menuitem', { name: 'prod deploy template' }).click()
    await expect(page.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
    expect(posts.at(-1)).toMatchObject({ from: [...desks.values()].find(d => d.template).id })
    const made = [...desks.values()].at(-1)
    expect(made.template).toBe(false)
    if (shots) {
      for (const theme of ['light', 'dark']) {
        const wide = await browser.newContext({ viewport: { width: 1440, height: 900 }, colorScheme: theme })
        const wp = await wide.newPage()
        await wp.route('**/api/**', api)
        await wp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
        await wp.goto(`${base}/desks/${made.id}`)
        await wp.evaluate(t => document.documentElement.setAttribute('data-theme', t), theme)
        await expect(wp.locator('.desk-pane')).toHaveAttribute('data-state', 'empty')
        await wp.screenshot({ path: `${shots}/desk-from-template-${theme}.png` })
        await wp.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
        await wp.goto(`${base}/desks`)
        await wp.evaluate(t => document.documentElement.setAttribute('data-theme', t), theme)
        await wp.getByRole('button', { name: 'From a template ▾' }).click()
        await expect(wp.getByRole('menu', { name: 'From a template' })).toBeVisible()
        await wp.screenshot({ path: `${shots}/desks-templates-${theme}.png` })
        await wide.close()
      }
    }
    for (const name of ['deploy', 'logs', 'db']) {
      await tab(name).click()
      await expect(tab(name)).toHaveAttribute('aria-selected', 'true')
      await expectCard(await page.locator('.desk-pane').getAttribute('data-pane'), 'empty', 'Not started', name === 'db' ? 'studio · ~' : `studio · ${name === 'deploy' ? '~/PROD_reet' : '~/PROD_platform'}`, 'Start')
    }
    await quiet()
    expect(creates).toEqual([])
    expect(reopens).toEqual([])
    await page.locator('.desk-pane').getByRole('button', { name: 'Start' }).click()
    await expect(page.locator('.desk-pane')).toHaveAttribute('data-state', 'live')
    expect(reopens.at(-1)).toMatchObject({ home: true })
    await tab('deploy').click()
    await page.locator('.desk-pane').getByRole('button', { name: 'Start' }).click()
    await expect(page.locator('.desk-pane')).toHaveAttribute('data-state', 'live')
    expect(reopens.at(-1).home).toBeUndefined()
    console.log('ok - a desk from a template starts with Start in every pane')
  }

  // ── Reopen all counts each started shell once against the limits ──
  {
    resetStates()
    // 22 of studio's 24 are running (the ten of the fixture, the two of the states desk, ten more).
    sessions.push(...Array.from({ length: 10 }, (_, i) => running(`sess-fill-${i}`, `fill ${i}`)))
    const names = ['w1', 'w2', 'w3', 'w4']
    for (const n of names) sessions.push({ ...running(`sess-${n}`, n), state: 'lost' })
    expect(sessions.filter(x => x.state === 'running' && x.agentId === agent).length).toBe(22)
    desks.set('desk-four', deskOf('desk-four', 'four lost', [
      { id: 'tab-w', name: 'w', colour: '', root: sideOf(names), zoomed: '', active: 'w1', panes: Object.fromEntries(names.map(n => [n, paneOf(n, n, `sess-${n}`, '/home/dev/PROD_reet')])) },
    ]))
    await page.goto(`${base}/desks/desk-four`)
    await expect(page.getByRole('heading', { name: 'four lost', level: 1 })).toBeVisible()
    await page.getByRole('button', { name: 'Reopen all (4)' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'new shells' })).toContainText('Opened 2 new shells. 2 could not be opened: w3 (at the limit), w4 (at the limit).', { timeout: 20_000 })
    expect(reopens.map(r => r.pane)).toEqual(['w1', 'w2'])
    await expect(pane('w3')).toHaveAttribute('data-state', 'limit')
    await expect(pane('w4')).toHaveAttribute('data-state', 'limit')
    console.log('ok - Reopen all counts each started shell once against the limits')
  }

  // ── the account limit is checked in the browser too ──
  resetStates()
  // 64 running across the account, only 12 of them on studio.
  sessions.push(...Array.from({ length: 52 }, (_, i) => ({ ...running(`sess-away-${i}`, `away ${i}`), agentId: 'connector-elsewhere00001' })))
  await openStates()
  await pane('pane-lost').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
  await expectCard('pane-lost', 'limit', 'At the limit', 'You already have 64 sessions running.', 'Try again')
  await quiet()
  expect(reopens).toEqual([])
  console.log('ok - the account limit is checked in the browser too')

  // ── a double press on Reopen sends one request ──
  resetStates()
  reopenDelay = 300
  await openStates()
  await quiet()
  await pane('pane-lost').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).evaluate(button => { button.click(); button.click() })
  // Every action on the card waits while it reopens.
  await expect(pane('pane-lost').getByRole('button', { name: 'Close pane' })).toBeDisabled()
  await expect(pane('pane-lost')).toHaveAttribute('data-state', 'live')
  await quiet()
  expect(reopens.length).toBe(1)
  console.log('ok - a double press on Reopen sends one request')

  // ── a tab rename made just before Reopen survives it ──
  resetStates()
  await openStates()
  await quiet(); patches = []
  await tab('states').dblclick()
  await tablist.getByRole('textbox', { name: 'Tab name' }).fill('after')
  await tablist.getByRole('textbox', { name: 'Tab name' }).press('Enter')
  await pane('pane-lost').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
  await expect(pane('pane-lost')).toHaveAttribute('data-state', 'live')
  await quiet()
  expect(desks.get('desk-states').doc.tabs[0].name).toBe('after')
  expect(desks.get('desk-states').doc.tabs[0].panes['pane-lost'].session).toBe('sess-re-1')
  await expect(tab('after')).toBeVisible()
  console.log('ok - a tab rename made just before Reopen survives it')
}

/** Type in all panes. */
async function typingPart() {
  // ── turning it on asks once ──
  reset()
  await openThree()
  await expect(allButton()).toHaveAttribute('aria-pressed', 'false')
  await expect(stripe()).toHaveCount(0)
  await allButton().click()
  await expect(ask()).toBeVisible()
  await expect(ask()).toContainText('Everything you type, paste or send from Compose goes to all 3 live panes on this tab until you turn it off or change tab.')
  await expect(ask().getByRole('button', { name: 'Cancel' })).toBeFocused()
  await ask().getByRole('button', { name: 'Cancel' }).click()
  await expect(ask()).toHaveCount(0)
  await expect(allButton()).toHaveAttribute('aria-pressed', 'false')
  await expect(stripe()).toHaveCount(0)
  await typeInAll()
  await expect(allButton()).toHaveAttribute('aria-pressed', 'true')
  await expect(page.locator('.desk-pane .rcv')).toHaveCount(3)
  await expect(pane('pane-a').locator('.rcv')).toHaveText('Receiving')
  // Off, and on again without the question: it is asked once in a page's lifetime.
  await allButton().click()
  await expect(stripe()).toHaveCount(0)
  await expect(page.locator('.desk-pane .rcv')).toHaveCount(0)
  await allButton().click()
  await expect(ask()).toHaveCount(0)
  await expect(stripe()).toBeVisible()
  await expect(allButton()).toHaveAttribute('aria-pressed', 'true')
  console.log('ok - turning it on asks once')

  // ── typing reaches three panes ──
  reset()
  await openThree()
  await typeInAll()
  await expect(pane('pane-a').locator('textarea')).toBeFocused()
  await page.keyboard.type('uptime')
  await page.keyboard.press('Enter')
  for (const x of ['a', 'b', 'c']) await expect.poll(() => sent(`sess-${x}`)).toBe('uptime\r')
  // Focus is never sent: moving to another pane makes it the one typed in, and the others still get each key once.
  await pane('pane-c').locator('.xterm').click()
  await page.keyboard.type('w')
  for (const x of ['a', 'b', 'c']) await expect.poll(() => sent(`sess-${x}`)).toBe('uptime\rw')
  await quiet()
  for (const x of ['a', 'b', 'c']) expect(sent(`sess-${x}`)).toBe('uptime\rw')
  // Nothing of it is saved with the desk.
  expect(JSON.stringify(patches)).not.toMatch(/typeAll|receiving/i)
  console.log('ok - typing reaches three panes')

  // ── paste reaches all panes ──
  reset()
  await openThree()
  await typeInAll()
  await pane('pane-b').locator('.xterm').click()
  await pane('pane-b').locator('textarea').evaluate(el => {
    const data = new DataTransfer(); data.setData('text/plain', 'echo pasted')
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
  })
  for (const x of ['a', 'b', 'c']) await expect.poll(() => sent(`sess-${x}`)).toBe('echo pasted')
  console.log('ok - paste reaches all panes')

  // ── a multi-line paste is not broadcast when one pane lacks bracketed paste ──
  reset()
  bracketed.add('sess-a'); bracketed.add('sess-b')
  await openThree()
  await typeInAll()
  await pane('pane-a').locator('textarea').evaluate(el => {
    const data = new DataTransfer(); data.setData('text/plain', 'one\ntwo\nthree')
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
  })
  // alpha takes the block as one (its own rule); gamma would run it line by line, so neither other pane gets it.
  await expect.poll(() => sent('sess-a')).toBe('\x1b[200~one\rtwo\rthree\x1b[201~')
  await expect(page.getByRole('alert')).toContainText('Stopped typing in all panes: gamma would run this paste line by line.')
  await expect(stripe()).toHaveCount(0)
  await quiet()
  expect(sent('sess-b')).toBe('')
  expect(sent('sess-c')).toBe('')
  console.log('ok - a multi-line paste is not broadcast when one pane lacks bracketed paste')

  // ── Compose's send reaches all panes ──
  reset()
  await openThree()
  await typeInAll()
  await page.getByRole('button', { name: 'Compose' }).click()
  {
    const compose = page.getByRole('dialog').filter({ has: page.getByLabel(/Message for/) })
    await compose.getByLabel(/Message for/).fill('git pull')
    await compose.getByRole('button', { name: 'Send' }).click()
  }
  for (const x of ['a', 'b', 'c']) await expect.poll(() => sent(`sess-${x}`)).toBe('git pull\r')
  // Interrupt stays with the focused pane.
  await pickMore('Interrupt')
  await expect.poll(() => sent('sess-a')).toBe('git pull\r\x03')
  await quiet()
  expect(sent('sess-b')).toBe('git pull\r')
  expect(sent('sess-c')).toBe('git pull\r')
  console.log("ok - Compose's send reaches all panes")

  // ── the start-up command's Run reaches only its own pane ──
  reset()
  sessions = sessions.map(x => x.id === 'sess-c' ? { ...x, state: 'exited', exitCode: 0 } : x)
  desks.get('desk-split').doc.tabs[0].panes['pane-c'].start = 'make watch'
  await openSplit()
  await attached(['sess-a', 'sess-b'])
  await pane('pane-c').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
  await attached(['sess-re-1'])
  {
    const bar = pane('pane-c').getByRole('group', { name: 'Start-up command' })
    await expect(bar).toBeVisible()
    await pane('pane-a').locator('.xterm').click()
    await expect(allButton()).toBeEnabled()
    for (const id of ['sess-a', 'sess-b', 'sess-re-1']) sockets.get(id).input.length = 0
    await typeInAll()
    await bar.getByRole('button', { name: 'Run' }).click()
    await expect.poll(() => sent('sess-re-1')).toContain('make watch\r')
    await quiet()
    expect(sent('sess-a')).not.toContain('make watch')
    expect(sent('sess-b')).not.toContain('make watch')
  }
  console.log("ok - the start-up command's Run reaches only its own pane")

  // ── a zoomed-away pane does not receive ──
  reset()
  await openThree()
  await typeInAll()
  // Zooming changes the panes typed in: it stops at once, and the hidden panes get nothing.
  await chord('KeyZ')
  await expect(pane('pane-b')).toBeHidden()
  await expect(page.getByRole('alert')).toContainText('Stopped typing in all panes: the panes on this tab changed.')
  await expect(stripe()).toHaveCount(0)
  await expect(allButton()).toBeDisabled()
  await expect(allButton()).toHaveAttribute('title', 'Needs two or more live panes on this tab.')
  await pane('pane-a').locator('textarea').focus()
  await page.keyboard.type('ls')
  await expect.poll(() => sent('sess-a')).toBe('ls')
  await quiet()
  expect(sent('sess-b')).toBe('')
  expect(sent('sess-c')).toBe('')
  console.log('ok - a zoomed-away pane does not receive')

  // ── changing tab turns it off ──
  reset()
  await openThree()
  await typeInAll()
  await tab('four').click()
  await expect(stripe()).toHaveCount(0)
  await tab('deploy').click()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  await expect(allButton()).toHaveAttribute('aria-pressed', 'false')
  await expect(stripe()).toHaveCount(0)
  await expect(page.locator('.desk-pane .rcv')).toHaveCount(0)
  for (const x of ['a', 'b', 'c']) sockets.get(`sess-${x}`).input.length = 0
  await pane('pane-a').locator('.xterm').click()
  await page.keyboard.type('pwd')
  await expect.poll(() => sent('sess-a')).toBe('pwd')
  await quiet()
  expect(sent('sess-b')).toBe('')
  expect(sent('sess-c')).toBe('')
  console.log('ok - changing tab turns it off')

  // ── type in all stops when a pane drops ──
  reset()
  await openThree()
  await typeInAll()
  // beta's socket closes, and its machine does not answer the retry.
  failing.add('sess-b')
  {
    const dropped = sockets.get('sess-b')
    await dropped.socket.close({ code: 1011, reason: 'gone' })
    await expect(pane('pane-b')).toHaveAttribute('data-state', 'reconnecting')
    await page.keyboard.type('x')
    await expect.poll(() => sent('sess-a')).toBe('x')
    await expect(page.getByRole('alert')).toContainText('Stopped typing in all panes: beta is no longer connected.')
    await expect(stripe()).toHaveCount(0)
    await quiet()
    expect(sent('sess-c')).toBe('')
    expect(dropped.input.join('')).toBe('')
  }
  console.log('ok - type in all stops when a pane drops')

  // ── a pane taken over elsewhere stops the mode before the next key is sent ──
  reset()
  await openThree()
  await typeInAll()
  {
    // Another window takes gamma: its socket closes and every attach from here is refused as a conflict.
    conflicted.add('sess-c')
    const taken = sockets.get('sess-c')
    await taken.socket.close({ code: 1000, reason: 'taken over' })
    await expect.poll(() => taken.closed).toBe(true)
    // Once this window has seen the socket go, and before anything else is done, the next key is typed.
    await expect(pane('pane-c')).not.toHaveAttribute('data-state', 'live')
    await page.keyboard.type('y')
    await expect.poll(() => sent('sess-a')).toBe('y')
    await expect(page.getByRole('alert')).toContainText('Stopped typing in all panes: gamma is no longer connected.')
    await expect(pane('pane-c')).toHaveAttribute('data-state', 'elsewhere')
    await quiet()
    expect(sent('sess-b')).toBe('')
    expect(taken.input.join('')).toBe('')
  }
  console.log('ok - a pane taken over elsewhere stops the mode before the next key is sent')

  // ── a desk change from another window stops the mode ──
  reset()
  await openThree()
  await typeInAll()
  {
    // Another window closes gamma: the newer desk arrives when this one reads it again.
    const d = desks.get('desk-split'), t = d.doc.tabs[0]
    const { 'pane-c': _gone, ...panes } = t.panes
    desks.set(d.id, { ...d, version: d.version + 1, doc: { ...d.doc, tabs: [{ ...t, root: twoPlusOne.a, panes }, ...d.doc.tabs.slice(1)] } })
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await expect(pane('pane-c')).toHaveCount(0)
    await expect(page.getByRole('alert')).toContainText('Stopped typing in all panes: the panes on this tab changed.')
    await expect(stripe()).toHaveCount(0)
    await pane('pane-a').locator('textarea').focus()
    await page.keyboard.type('z')
    await expect.poll(() => sent('sess-a')).toBe('z')
    await quiet()
    expect(sent('sess-b')).toBe('')
  }
  console.log('ok - a desk change from another window stops the mode')

  // ── the mode is off after a reload ──
  reset()
  await openThree()
  await typeInAll()
  await page.reload()
  await expect(page.getByRole('heading', { name: 'split desk', level: 1 })).toBeVisible()
  await attached(['sess-a', 'sess-b', 'sess-c'])
  await expect(allButton()).toBeEnabled()
  await expect(allButton()).toHaveAttribute('aria-pressed', 'false')
  await expect(stripe()).toHaveCount(0)
  expect(await page.evaluate(() => Object.keys(localStorage).filter(k => k.startsWith('reet.desks')))).toEqual(['reet.desks.last.1'])
  // A new page asks again.
  await allButton().click()
  await expect(ask()).toBeVisible()
  await ask().getByRole('button', { name: 'Cancel' }).click()
  console.log('ok - the mode is off after a reload')
}

/** A template by its address, refusals, names, and putting a running session on a desk. */
async function sessionsPart() {
  // ── a start-up command with a line break is not run ──
  {
    resetStates()
    desks.get('desk-states').doc.tabs[0].panes['pane-lost'].start = 'echo safe\nrm -rf ~/work'
    await openStates()
    await pane('pane-lost').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
    await expect(pane('pane-lost')).toHaveAttribute('data-state', 'live')
    const bar = pane('pane-lost').getByRole('group', { name: 'Start-up command' })
    const hiddenSentence = "This command has hidden characters, so reet won't run it. Edit it first."
    await expect(bar.getByRole('alert')).toHaveText(hiddenSentence)
    // The whole command is shown, wrapped, so what would run is what is on screen.
    await expect(bar.locator('code')).toContainText('rm -rf ~/work')
    expect(await bar.locator('code').evaluate(el => getComputedStyle(el).whiteSpace)).toBe('pre-wrap')
    await attached(['sess-re-1'])
    await expect(bar.getByRole('button', { name: 'Run' })).toBeDisabled()
    await bar.getByRole('button', { name: 'Run' }).click({ force: true })
    await quiet()
    expect(sockets.get('sess-re-1').input.join('')).not.toContain('echo safe')
    // The dialog refuses the same characters with the same sentence, and saves nothing.
    patches = []
    await pane('pane-lost').getByRole('button', { name: 'Actions for lost one' }).click()
    await page.getByRole('menuitem', { name: 'Start-up command…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Start-up command' })
    const field = dialog.getByRole('textbox', { name: 'Command to offer when this pane is reopened' })
    for (const bad of ['ls ‮-la', 'ls​ -la', 'ls\u0007', 'ls ⁦x']) {
      await field.fill(bad)
      await dialog.getByRole('button', { name: 'Save' }).click()
      await expect(dialog.getByRole('alert')).toHaveText(hiddenSentence)
    }
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await quiet()
    expect(patches.filter(p => p.doc?.tabs[0].panes['pane-lost'].start !== 'echo safe\nrm -rf ~/work')).toEqual([])
    console.log('ok - a start-up command with a line break is not run')
  }

  // ── a template opened by its address starts nothing ──
  {
    reset()
    const tp = (id, name) => paneOf(id, name, '', '/home/dev/PROD_reet')
    desks.set('desk-tpl', deskOf('desk-tpl', 'deploy template', [
      { id: 'tab-t1', name: 'deploy', colour: '', root: { split: 'right', ratio: 0.5, a: leaf('pane-t1'), b: leaf('pane-t2') }, zoomed: '', active: 'pane-t1', panes: { 'pane-t1': tp('pane-t1', 'web'), 'pane-t2': tp('pane-t2', 'api') } },
    ], { template: true, position: 4 }))
    await page.goto(`${base}/desks/desk-tpl`)
    await expect(page.getByRole('heading', { name: 'deploy template', level: 1 })).toBeVisible()
    await expect(page.getByText('This is a template. Make a desk from it to start shells.')).toBeVisible()
    await expect(pane('pane-t1')).toHaveAttribute('data-state', 'empty')
    for (const name of ['Start', 'New tab', 'Split right', 'Split down', 'Type in all panes']) await expect(page.getByRole('button', { name, exact: true })).toHaveCount(0)
    await expect(page.getByRole('button', { name: /^Reopen all/ })).toHaveCount(0)
    await pane('pane-t1').getByRole('button', { name: 'Actions for web' }).click()
    await expect(page.getByRole('menu', { name: 'Actions for web' }).getByRole('menuitem', { name: 'Rename' })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: 'Split right' })).toHaveCount(0)
    await page.keyboard.press('Escape')
    await chord('D')
    await chord('T')
    await quiet()
    expect(creates).toEqual([])
    expect(reopens).toEqual([])
    await expect(page.locator('dialog[open]')).toHaveCount(0)
    await page.getByRole('button', { name: 'New desk from this template' }).click()
    await expect(page.getByRole('heading', { name: 'deploy', level: 1 })).toBeVisible()
    expect(posts.at(-1)).toMatchObject({ name: 'deploy', from: 'desk-tpl' })
    expect(posts.at(-1).template).toBeUndefined()
    console.log('ok - a template opened by its address starts nothing')
  }

  // ── Continue keeps the project, repeats an uncertain request id, and its limit card's Try again continues ──
  {
    resetStates()
    machines[0].capabilities.resume = true
    folderProjects = [{ id: 'fp-app', host: agent, machine: 'studio', dir: '/home/dev/app', name: 'app', isRepo: false, baseBranch: '', worktreeDefault: 'inherit', defaultTool: '', defaultModel: '', hasStarterPrompt: false, note: '', position: 0, createdAt: 1, updatedAt: 1, version: 1 }]
    sessions = sessions.map(x => x.id === 'sess-agent' ? { ...x, projectId: 'fp-app' } : x)
    // The first create gets no answer it can trust; the second is refused at the machine's limit.
    createFail = [{ status: 503, json: { error: 'terminal machine is reconnecting; retry after it reconnects' } }, { status: 409, json: { error: 'terminal session limit reached' } }]
    await openStates()
    await pane('pane-agent').getByRole('button', { name: 'Continue' }).click()
    await expect(pane('pane-agent').getByRole('alert')).toHaveText('terminal machine is reconnecting; retry after it reconnects')
    await pane('pane-agent').getByRole('button', { name: 'Continue' }).click()
    await expectCard('pane-agent', 'limit', 'At the limit', 'studio already has 24 sessions running.', 'Try again')
    await pane('pane-agent').getByRole('button', { name: 'Try again' }).click()
    await expect(pane('pane-agent')).toHaveAttribute('data-state', 'live')
    expect(creates).toHaveLength(3)
    for (const c of creates) expect(c).toMatchObject({ agentId: agent, tool: 'claude', resume: true, dir: '/home/dev/app', projectId: 'fp-app' })
    // The answer nobody could trust is asked again under the same request id; a stated refusal started nothing, so the next try is a new request.
    expect(creates[1].requestId).toBe(creates[0].requestId)
    expect(creates[2].requestId).not.toBe(creates[0].requestId)
    expect(reopens).toEqual([])
    await expect.poll(() => patches.at(-1)?.doc.tabs[0].panes['pane-agent'].session).toBe('sess-new-3')
    console.log('ok - Continue keeps the project, repeats an uncertain request id, and its limit card’s Try again continues')
  }

  // ── a pane already live is not counted as reopened ──
  {
    resetStates()
    reopenFail.set('pane-ended', { status: 409, json: { error: 'That pane already has a running shell.', code: 'pane_live' } })
    await openStates()
    await page.getByRole('button', { name: 'Reopen all (4)' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'new shell' })).toContainText('Opened 1 new shell. 2 could not be opened: old build (folder gone), locked (folder unavailable).', { timeout: 20_000 })
    console.log('ok - a pane already live is not counted as reopened')
  }

  // ── the pane stays busy while the desk cannot be read after a reopen ──
  {
    resetStates()
    await openStates()
    await quiet()
    deskReadFail = true
    await pane('pane-lost').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).click()
    await expect.poll(() => reopens.length).toBe(1)
    const waitingButton = pane('pane-lost').getByRole('button', { name: 'Reopening…' })
    await expect(waitingButton).toBeDisabled()
    await page.waitForTimeout(2000)
    await expect(waitingButton).toBeDisabled()
    await expect(page.getByRole('button', { name: /^Reopen all/ })).toHaveText('Reopen all (3)')
    expect(reopens.length).toBe(1)
    deskReadFail = false
    await expect(pane('pane-lost')).toHaveAttribute('data-state', 'live', { timeout: 15_000 })
    expect(reopens.length).toBe(1)
    console.log('ok - the pane stays busy while the desk cannot be read after a reopen')
  }

  // ── Choose a folder on a machine that cannot open a terminal says so ──
  {
    resetStates()
    machines.push({ agentId: 'connector-oldbox0000000001', host: 'old-box', ready: true, serverEnabled: true, capabilities: { osUser: 'dev', terminalEnabled: false, readiness: 'ready' } })
    desks.get('desk-states').doc.tabs[0].panes['pane-folder'].host = 'connector-oldbox0000000001'
    await openStates()
    await pane('pane-folder').getByRole('button', { name: 'Reopen in ~/old' }).click()
    await pane('pane-folder').getByRole('button', { name: 'Choose a folder' }).click()
    const dialog = page.getByRole('dialog', { name: 'Choose a folder' })
    await expect(dialog.getByRole('alert')).toHaveText('This pane’s machine can’t open a terminal just now.')
    await expect(dialog.getByRole('combobox', { name: 'Machine' })).toHaveCount(0)
    await expect(dialog.getByRole('button', { name: 'Reopen' })).toBeDisabled()
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).toHaveCount(0)
    expect(reopens.length).toBe(1)
    console.log('ok - Choose a folder on a machine that cannot open a terminal says so')
  }

  // ── a stored failure goes once the pane holds another session ──
  {
    resetStates()
    await openStates()
    await pane('pane-folder').getByRole('button', { name: 'Reopen in ~/old' }).click()
    await expect(pane('pane-folder')).toHaveAttribute('data-state', 'folderGone')
    // Another window put a session in the pane, which has since ended.
    sessions = [{ ...running('sess-other', 'old build', '/home/dev/old'), state: 'exited', exitCode: 0 }, ...sessions]
    const d = desks.get('desk-states'), t = d.doc.tabs[0]
    desks.set(d.id, { ...d, version: d.version + 1, doc: { ...d.doc, tabs: [{ ...t, panes: { ...t.panes, 'pane-folder': { ...t.panes['pane-folder'], session: 'sess-other' } } }] } })
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await expect(pane('pane-folder')).toHaveAttribute('data-state', 'ended')
    console.log('ok - a stored failure goes once the pane holds another session')
  }

  // ── Continue does not drop the project when the projects cannot be read ──
  {
    resetStates()
    machines[0].capabilities.resume = true
    const app = { id: 'fp-app', host: agent, machine: 'studio', dir: '/home/dev/app', name: 'app', isRepo: false, baseBranch: '', worktreeDefault: 'inherit', defaultTool: '', defaultModel: '', hasStarterPrompt: false, note: '', position: 0, createdAt: 1, updatedAt: 1, version: 1 }
    sessions = sessions.map(x => x.id === 'sess-agent' ? { ...x, projectId: 'fp-app' } : x)
    projectsFail = true
    await openStates()
    await pane('pane-agent').getByRole('button', { name: 'Continue' }).click()
    await expectCard('pane-agent', 'projectsUnread', 'Not continued', "reet couldn't read your projects just now, so this conversation was not continued.", 'Try again')
    await quiet()
    expect(creates).toEqual([])
    // Try again reads the projects afresh and continues, with the project.
    projectsFail = false
    folderProjects = [app]
    const readsBefore = projectReads
    await pane('pane-agent').getByRole('button', { name: 'Try again' }).click()
    await expect(pane('pane-agent')).toHaveAttribute('data-state', 'live')
    expect(projectReads).toBe(readsBefore + 1)
    expect(creates).toHaveLength(1)
    expect(creates[0]).toMatchObject({ tool: 'claude', resume: true, dir: '/home/dev/app', projectId: 'fp-app' })
    expect(reopens).toEqual([])
    console.log('ok - Continue does not drop the project when the projects cannot be read')
  }

  // ── a limit refusal says which limit ──
  {
    resetStates()
    machines[0].capabilities.resume = true
    // The account is nearly full on another machine; studio has room. The server refuses at the account's limit.
    sessions = [...sessions, ...Array.from({ length: 48 }, (_, i) => ({ ...running(`sess-elsewhere-${i}`, `other ${i}`), agentId: 'connector-other000000001' }))]
    createFail = [{ status: 409, json: { error: 'terminal session limit reached' } }]
    await openStates()
    await pane('pane-agent').getByRole('button', { name: 'Continue' }).click()
    await expectCard('pane-agent', 'limit', 'At the limit', 'You already have 64 sessions running.', 'Try again')
    // The browser's own count was under both limits: the refusal came from the server.
    expect(creates).toHaveLength(1)
    console.log('ok - a limit refusal says which limit')
  }

  // ── a session rename that fails puts the pane's name back ──
  {
    reset()
    await openDesk()
    await quiet(); patches = []
    renameFail = true
    await pane('pane-deploy').getByRole('button', { name: 'Actions for reet' }).click()
    await page.getByRole('menuitem', { name: 'Rename' }).click()
    await page.getByRole('textbox', { name: 'Pane name' }).fill('web box')
    await page.keyboard.press('Enter')
    await expect(page.getByRole('alert').filter({ hasText: 'The pane was renamed' })).toContainText('The pane was renamed, but its session could not be. Try again.')
    await expect(pane('pane-deploy').locator('.nm')).toHaveText('deploy')
    await expect.poll(() => desks.get('desk-prod').doc.tabs[0].panes['pane-deploy'].name).toBe('deploy')
    expect(renames).toEqual([{ id: 'sess-deploy', title: 'web box' }])
    console.log('ok - a session rename that fails puts the pane’s name back')
  }

  // ── renaming a pane renames the session; hidden characters never reach a name ──
  {
    reset()
    await openDesk()
    await quiet(); patches = []
    await pane('pane-deploy').getByRole('button', { name: 'Actions for reet' }).click()
    await page.getByRole('menuitem', { name: 'Rename' }).click()
    const field = page.getByRole('textbox', { name: 'Pane name' })
    await field.fill('web​ box‮')
    await expect(field).toHaveValue('web box')
    await field.press('Enter')
    await expect.poll(() => renames).toEqual([{ id: 'sess-deploy', title: 'web box' }])
    await expect.poll(() => lastDoc()?.tabs[0].panes['pane-deploy'].name).toBe('web box')
    // A tab's name too.
    await tab('db').focus()
    await page.keyboard.press('F2')
    const tabField = tablist.getByRole('textbox', { name: 'Tab name' })
    await tabField.fill('data⁦base\u0007')
    await expect(tabField).toHaveValue('database')
    await tabField.press('Enter')
    await expect.poll(() => lastDoc()?.tabs.find(t => t.id === 'tab-db')?.name).toBe('database')
    // A pane with no session keeps the name on the desk only.
    await openSplit('tab-nine')
    await quiet(); renames = []
    await pane('pane-n1').getByRole('button', { name: 'Actions for n1' }).click()
    await page.getByRole('menuitem', { name: 'Rename' }).click()
    await page.getByRole('textbox', { name: 'Pane name' }).fill('spare')
    await page.keyboard.press('Enter')
    await expect.poll(() => lastDoc()?.tabs.find(t => t.id === 'tab-nine')?.panes['pane-n1'].name).toBe('spare')
    await quiet()
    expect(renames).toEqual([])
    console.log('ok - renaming a pane renames the session')
  }

  // ── Add to a desk puts a running session in a new pane ──
  {
    reset()
    sessions = [running('sess-free', 'free'), ...sessions]
    await page.goto(`${base}/sessions?view=list`)
    const row = title => page.locator('.session-row').filter({ has: page.locator('.title', { hasText: new RegExp(`^${title}$`) }) })
    await row('free').getByRole('button', { name: 'Actions for free' }).click()
    await page.getByRole('menuitem', { name: 'Add to a desk…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add to a desk' })
    await expect(dialog.getByRole('combobox', { name: 'Desk' })).toHaveValue('desk-prod')
    await expect(dialog.getByRole('radio', { name: 'deploy' })).toBeChecked()
    await dialog.getByRole('radio', { name: 'logs' }).check()
    patches = []; patched = []
    if (shots) {
      for (const theme of ['light', 'dark']) {
        await page.setViewportSize({ width: 1440, height: 900 })
        await page.emulateMedia({ colorScheme: theme })
        await page.evaluate(t => document.documentElement.setAttribute('data-theme', t), theme)
        await page.waitForTimeout(300)
        await page.screenshot({ path: `${shots}/add-to-desk-${theme}.png` })
      }
      await page.emulateMedia({ colorScheme: 'light' })
      await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'light'))
      await page.setViewportSize({ width: 1360, height: 860 })
    }
    await dialog.getByRole('button', { name: 'Add', exact: true }).click()
    await expect(dialog).toHaveCount(0)
    await expect(page.getByText('Sorted. “free” is on “prod deploy”.')).toBeVisible()
    expect(patched).toEqual(['desk-prod'])
    const logs = desks.get('desk-prod').doc.tabs.find(t => t.id === 'tab-logs')
    const added = Object.values(logs.panes).find(p => p.session === 'sess-free')
    expect(added).toMatchObject({ host: agent, kind: 'shell', name: 'free', dir: '/home/dev/PROD_reet', start: '' })
    expect(logs.root).toEqual({ split: 'right', ratio: 0.5, a: { pane: 'pane-logs' }, b: { pane: added.id } })
    expect(logs.active).toBe(added.id)
    // It is on a desk and does not need anyone, so Sessions no longer lists it.
    await expect(row('free')).toHaveCount(0)

    console.log('ok - Add to a desk puts a running session in a new pane')
  }

  // ── Sessions lists no session that is on a desk, whatever its state ──
  {
    reset()
    sessions = [running('sess-free', 'free'), ...sessions]
    // The desk session that needs you is not listed either: the desk is where it is seen.
    sessions = sessions.map(s => s.id === 'sess-logs' ? { ...s, attention: 'waiting', attentionSource: 'terminal', changedSinceSeen: true, bellAt: now } : s)
    const reads = []
    const note = request => { const p = new URL(request.url()).pathname; if (p.startsWith('/api/v2/desks')) reads.push(p) }
    page.on('request', note)
    await page.goto(`${base}/sessions?view=list`)
    const row = title => page.locator('.session-row').filter({ has: page.locator('.title', { hasText: new RegExp(`^${title}$`) }) })
    await expect(row('free')).toBeVisible()
    for (const title of ['logs', 'a', 'b']) await expect(row(title)).toHaveCount(0)
    await expect(page.getByRole('link', { name: /^On the desk/ })).toHaveCount(0)
    await page.waitForLoadState('networkidle')
    // The desk list is all it reads: no desk is opened to place a session on it.
    expect(reads).toContain('/api/v2/desks')
    expect(reads.filter(p => p !== '/api/v2/desks')).toEqual([])
    page.off('request', note)
    console.log('ok - Sessions lists no session that is on a desk')
  }

  // ── Add a running session… puts one in a new tab, and moves one from another desk ──
  {
    reset()
    sessions = [running('sess-free', 'free'), ...sessions]
    await openDesk()
    await quiet()
    await page.getByRole('button', { name: 'New tab' }).click()
    await expect(page.getByRole('menu', { name: 'New tab' }).getByRole('menuitem')).toHaveText(['New shell…', 'Start an agent…', 'Add a running session…'])
    await page.getByRole('menuitem', { name: 'Add a running session…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add a running session' })
    // Those already on this desk are not offered.
    await expect(dialog.getByRole('radio')).toHaveCount(8)
    await expect(dialog.getByRole('radio', { name: /^deploy/ })).toHaveCount(0)
    await dialog.getByRole('radio', { name: /^free studio/ }).check()
    patched = []
    await dialog.getByRole('button', { name: 'Add', exact: true }).click()
    await expect(dialog).toHaveCount(0)
    await expect(tab('free')).toHaveAttribute('aria-selected', 'true')
    expect(patched).toEqual(['desk-prod'])
    await attached(['sess-free'])
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'Add a running session…' }).click()
    await dialog.getByRole('radio', { name: /^a studio · on “split desk”/ }).check()
    await expect(dialog).toContainText('It is on “split desk” now.')
    patched = []
    await dialog.getByRole('button', { name: 'Move here' }).click()
    await expect(dialog).toHaveCount(0)
    await expect(tab('a')).toHaveAttribute('aria-selected', 'true')
    expect(patched).toEqual(['desk-split', 'desk-prod'])
    // The pane it left is closed and its neighbour takes the space: a move leaves no hole.
    expect(desks.get('desk-split').doc.tabs[0].panes['pane-a']).toBeUndefined()
    expect(desks.get('desk-split').doc.tabs[0].root).toEqual({ split: 'down', ratio: 0.5, a: leaf('pane-b'), b: leaf('pane-c') })
    // When the add fails after the old pane let go, it says so; nothing is guessed.
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'Add a running session…' }).click()
    await dialog.getByRole('radio', { name: /^b studio · on “split desk”/ }).check()
    patchFail.add('desk-prod'); patched = []
    await dialog.getByRole('button', { name: 'Move here' }).click()
    await expect(dialog.getByRole('alert')).toContainText('It was taken off “split desk” but could not be added to “prod deploy”, so it is on neither desk.')
    expect(patched).toEqual(['desk-split', 'desk-prod'])
    expect(desks.get('desk-split').doc.tabs[0].panes['pane-b']).toBeUndefined()
    patchFail.delete('desk-prod')
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    expect(creates).toEqual([])
    console.log('ok - Add a running session puts one in a new tab, and moves one from another desk')
  }

  // ── Add a running session: Find narrows by title, machine and desk, and recovers from no match ──
  {
    reset()
    sessions = [running('sess-search-free', 'free'), ...sessions]
    await openDesk()
    await quiet()
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'Add a running session…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add a running session' })
    const find = dialog.getByLabel('Find a running session')
    await expect(find).toBeVisible()
    await expect(dialog.getByRole('radio')).toHaveCount(8)
    // A search that hides the chosen session picks the first one still shown.
    await find.fill('SPLIT DESK')
    await expect(dialog.getByRole('radio')).toHaveCount(7)
    await expect(dialog.getByRole('radio', { name: /^a studio · on “split desk”/ })).toBeChecked()
    await find.fill('free')
    await expect(dialog.getByRole('radio')).toHaveCount(1)
    await expect(dialog.getByRole('radio', { name: /^free/ })).toBeChecked()
    await find.fill('nothing here')
    await expect(dialog.getByRole('status')).toHaveText('No running session matches “nothing here”.')
    await expect(dialog.getByRole('button', { name: 'Add', exact: true })).toBeDisabled()
    await dialog.getByRole('button', { name: 'Clear search' }).click()
    await expect(dialog.getByRole('radio')).toHaveCount(8)
    await expect(dialog.getByRole('button', { name: 'Add', exact: true })).toBeEnabled()
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    console.log('ok - Add a running session: Find narrows by title, machine and desk')
  }
}

/** Start an agent from a desk. */
async function startsPart() {
  // ── Start an agent from a desk: its steps have the form's place until it has started, and then it has a tab ──
  const agentPage = page.getByRole('region', { name: 'Start an agent', exact: true }), startForm = agentPage.locator('form'), startCard = agentPage.locator('.start-steps')
  const onCard = name => startCard.getByRole('button', { name, exact: true })
  const openForm = async () => {
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'Start an agent…' }).click()
  }
  const send = async () => {
    const before = starts.seen.posts.length, trust = startForm.getByRole('checkbox', { name: /^I trust this folder/ })
    if (await trust.count()) await trust.check()
    await startForm.getByRole('button', { name: 'Start', exact: true }).click()
    await expect(startForm).toHaveCount(0)
    expect(starts.seen.posts).toHaveLength(before + 1)
    return starts.seen.posts.at(-1).requestId
  }
  /** The agent that has a chat is started as one. */
  const begin = async words => {
    await openForm()
    await startForm.getByRole('textbox', { name: /Opening prompt/ }).fill(words)
    if (await startForm.getByRole('combobox', { name: 'Agent', exact: true }).inputValue() === 'opencode') await startForm.getByRole('combobox', { name: 'Session', exact: true }).selectOption('reet')
    return send()
  }
  /** What a desk says of the starts that were pressed on one. */
  const startLines = page.locator('.notice:has(a[href^="/sessions?"])'), startLine = title => page.locator('.notice').filter({ hasText: `“${title}”` })
  const three = ['machine', 'code', 'agent'], noFolder = { code: 'folder_unavailable', sentence: "That folder isn't available on that machine." }
  const failStart = (id, over) => starts.step(id, { state: 'failed', steps: stepsAt('code', { state: 'failed', names: three }), ...noFolder, ...over })
  const savedTabs = () => desks.get('desk-prod').doc.tabs.length
  /** `happens` while nobody looks at the page, which is for longer than a minute. */
  const unseen = async happens => {
    await page.evaluate(() => Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'hidden' }))
    await page.waitForTimeout(300) // a read that was on its way has come
    happens()
    await page.evaluate(() => { const now = Date.now; Date.now = () => now() + 61_000; delete document.visibilityState; document.dispatchEvent(new Event('visibilitychange')) })
  }
  const goTo = async (from, to) => {
    await page.getByRole('button', { name: `${from}, switch desk` }).click()
    await page.getByRole('menuitem', { name: to }).click()
    await expect(page.getByRole('heading', { name: to, level: 1 })).toBeVisible()
  }
  const reetProject = { id: 'fp-reet', host: agent, machine: 'studio', dir: '/home/dev/PROD_reet', name: 'reet', isRepo: false, baseBranch: '', worktreeDefault: 'inherit', defaultTool: 'claude', defaultModel: '', hasStarterPrompt: false, note: '', position: 0, createdAt: 1, updatedAt: 1, version: 1 }
  /** The desk, on a machine that starts agents; one of them is an agent with a chat. */
  const agentDesk = async () => {
    reset()
    Object.assign(machines[0].capabilities, { launch: true, tools: ['claude', 'opencode'], agentsV2: true, acp: true, acpAgents: [{ tool: 'opencode', adapter: 'opencode', state: 'available', model: true }] })
    folderProjects = [reetProject]
    await openDesk()
    await quiet()
  }
  // Reviewing a work order in Factory takes the desk down and Back builds it again: its shells run on, on the same
  // sessions, and the desk stands as it did, with the form over it.
  {
    await agentDesk()
    await tab('logs').click()
    await attached(['sess-logs'])
    const before = structuredClone(desks.get('desk-prod').doc), saves = patches.length
    await openForm()
    await startForm.getByRole('textbox', { name: /Opening prompt/ }).fill('---\nreet: work-order/1\ntitle: Retry test\n---\nFix the failing retry test.')
    await startForm.getByRole('button', { name: 'Review the work order', exact: true }).click()
    await expect(page.getByRole('region', { name: 'New Factory outcome', exact: true })).toBeVisible()
    await expect.poll(() => sockets.get('sess-logs').closed).toBe(true)
    await page.goBack()
    await expect(startForm.getByRole('textbox', { name: /Opening prompt/ })).toHaveValue(/^---\nreet: work-order/)
    await startForm.getByRole('button', { name: 'Cancel', exact: true }).click()
    expect(await tabNames()).toEqual(['deploy', 'logs', 'db'])
    await expect(tab('logs')).toHaveAttribute('aria-selected', 'true')
    await attached(['sess-logs'])
    await quiet()
    await pane('pane-logs').locator('.xterm-screen').click()
    await page.keyboard.type('uptime')
    await expect.poll(() => sent('sess-logs')).toBe('uptime')
    expect({ ends, creates, reopens, saves: patches.length }).toEqual({ ends: [], creates: [], reopens: [], saves })
    expect(desks.get('desk-prod').doc).toEqual(before)
    console.log('ok - Back from Factory brings the desk as it was, on the same running shells')
  }
  {
    await agentDesk()
    await openForm()
    await expect(startForm.getByLabel('Project')).toHaveValue('fp-reet')
    // A desk shows terminals, so that is what the form begins on, for an agent with a chat too. The chat can be chosen.
    const kind = startForm.getByRole('combobox', { name: 'Session', exact: true }), agentOf = startForm.getByRole('combobox', { name: 'Agent', exact: true })
    await agentOf.selectOption('opencode')
    await expect(kind).toHaveValue('terminal')
    await kind.selectOption('reet')
    await expect(startForm.getByRole('checkbox', { name: /^I trust this folder/ })).toBeVisible()
    await agentOf.selectOption('claude')
    await agentOf.selectOption('opencode')
    await expect(kind).toHaveValue('terminal')
    await agentOf.selectOption('claude')
    const requestId = await send()
    expect(creates).toHaveLength(0)
    const { title, deskPane, ...posted } = starts.seen.posts.at(-1)
    expect(posted).toMatchObject({ where: 'machine', agentId: agent, tool: 'claude', projectId: 'fp-reet', dir: '/home/dev/PROD_reet' })
    expect(deskPane).toBeUndefined()
    // The same card as on Sessions, on the form's own page.
    await expect(agentPage.getByRole('heading', { name: 'Start an agent', level: 1 })).toBeFocused()
    await expect(startCard.getByRole('heading')).toHaveText('Getting Claude Code ready')
    await expect(startCard.getByRole('listitem')).toContainText(['studio is connected', 'Opening reet…', 'Start Claude Code'])
    await expect(onCard('Stop')).toBeEnabled()
    await expect(page.locator('.desk-screen')).toBeHidden()
    // The desk's keys are the desk's, which is not on the page.
    await chord('D'); await chord('T')
    await expect(page.getByRole('dialog')).toHaveCount(0)
    expect(creates).toHaveLength(0)
    const its = startThere(agent)
    await expect(agentPage).toHaveCount(0)
    await expect(startLines).toHaveCount(0)
    await expect(page.locator('.desk-pane')).toHaveAttribute('data-state', 'live')
    await expect(tab(title)).toHaveAttribute('aria-selected', 'true')
    await expect.poll(() => lastDoc()?.tabs.length).toBe(4)
    const added = lastDoc().tabs.at(-1)
    expect(Object.values(added.panes)[0]).toMatchObject({ session: its, kind: 'agent', host: agent })
    expect(lastDoc().active).toBe(added.id)
    expect(starts.seen.stops).not.toContain(requestId)
    console.log('ok - Start an agent from a desk shows its steps on the page of the form, and then fills a new tab')
  }

  // Leaving the steps stops nothing and leaves the desk as it was: the agent will be in Sessions, and gets no tab.
  {
    await agentDesk()
    for (const leave of [() => agentPage.getByRole('button', { name: '← Back' }).click(), () => page.keyboard.press('Escape')]) {
      const id = await begin('Tidy the readme'), stops = starts.seen.stops.length
      await expect(startCard).toBeVisible()
      await leave()
      await expect(agentPage).toHaveCount(0)
      await expect(startLine('Tidy the readme')).toHaveText(/^“Tidy the readme” is still starting\. It will be in Sessions\. Open it/)
      await expect(startLine('Tidy the readme')).toHaveRole('status')
      await expect(startLines.getByRole('link', { name: 'Open it' })).toHaveAttribute('href', `/sessions?view=terminal&agent=${agent}&start=${id}`)
      await expect(page.getByRole('button', { name: 'New tab' })).toBeFocused()
      startThere(agent)
      await expect(startLines).toHaveCount(0)
      await quiet()
      expect(await tabNames()).toEqual(['deploy', 'logs', 'db'])
      expect([savedTabs(), starts.seen.stops.length]).toEqual([3, stops])
    }
    // Left while its session is read, just as well.
    await begin('Tidy the readme')
    let release
    const until = new Promise(done => { release = done }), held = async route => { await until; await route.fallback() }
    await page.route(/\/terminal\/sessions\?session=/, held)
    const read = page.waitForRequest(/\/terminal\/sessions\?session=/)
    startThere(agent)
    await read
    await page.keyboard.press('Escape')
    await expect(startLine('Tidy the readme')).toHaveText(/^“Tidy the readme” has started\. It is in Sessions\. Open it/)
    release()
    await expect(startLines).toHaveCount(0)
    await quiet()
    expect(await tabNames()).toEqual(['deploy', 'logs', 'db'])
    await page.unroute(/\/terminal\/sessions\?session=/, held)
    console.log('ok - Back during the steps leaves the desk as it was, and says where the agent will be')
  }

  // A failure has the card's own box. Change the setup opens the form as it was filled in, and the start that it makes is this desk's.
  {
    await agentDesk()
    const first = await begin('Sweep the logs')
    failStart(first)
    await expect(startCard.getByRole('heading')).toHaveText('Claude Code did not start')
    await expect(startCard.locator('li.failed')).toContainText("That folder isn't available on that machine.")
    await expect(startCard.getByRole('button')).toHaveText(['Try again', 'Change the setup', 'Dismiss'])
    // The projects are read with the start, before the form opens.
    folderProjects = [{ ...reetProject, name: 'reet, renamed' }]
    await onCard('Change the setup').click()
    await expect(startForm.getByRole('textbox', { name: /Opening prompt/ })).toHaveValue('Sweep the logs')
    await expect(startForm.getByLabel('Project')).toHaveValue('fp-reet')
    await expect(startForm.getByLabel('Project').locator('option:checked')).toHaveText(/^reet, renamed/)
    await expect(startCard).toHaveCount(0)
    // Closed, it leaves the card as it was, with the keyboard on it.
    await startForm.getByRole('button', { name: 'Cancel' }).click()
    await expect(startCard.getByRole('button')).toHaveText(['Try again', 'Change the setup', 'Dismiss'])
    expect(await agentPage.evaluate(node => node.contains(document.activeElement))).toBe(true)
    await onCard('Change the setup').click()
    await startForm.getByRole('textbox', { name: /Opening prompt/ }).fill('Sweep the old logs')
    const second = await send()
    await expect(startCard.getByRole('heading')).toHaveText('Getting Claude Code ready')
    expect(starts.seen.dismissed).toContain(first)
    // Try again is one press. Its answer is lost, and the page goes on with the new start all the same.
    failStart(second)
    starts.lose('retry')
    await onCard('Try again').click()
    await expect(startCard.getByRole('heading')).toHaveText('Getting Claude Code ready')
    const third = starts.seen.retries.at(-1)
    expect(third).toMatchObject({ id: second })
    startThere(agent, third.requestId)
    await expect(tab('Sweep the old logs')).toHaveAttribute('aria-selected', 'true')
    await expect(startLines).toHaveCount(0)
    await quiet()
    expect(await tabNames()).toEqual(['deploy', 'logs', 'db', 'Sweep the old logs'])
    console.log('ok - A start from a desk that fails is tried again or set up anew there, and is still the desk’s')
  }

  // A yes to YOLO or trust goes to no other code: copying asks for it on the form, and trying again can be refused.
  {
    await agentDesk()
    const site = { ...reetProject, isRepo: true, baseBranch: 'main', origin: 'acme/reet' }, code = { where: 'vm', from: 'github', repo: 'acme/reet', askedProjectId: site.id, askedDir: site.dir, projectId: undefined, canCopy: true }
    Object.assign(machines[0].capabilities, { worktree: true, repoClone: true, vmMake: true, vmEnd: true, vmHost: { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20, copy: true, signIns: ['GH_TOKEN'] } })
    folderProjects = [site]
    try {
      await openDesk() // which reads what the machine can do
      const id = await begin('Sweep the logs'), { launch } = failStart(id, code), tries = starts.seen.retries.length
      failStart(id, { launch: { ...launch, yolo: true, trust: true } })
      await expect(onCard('Copy my folder instead')).toBeVisible()
      await onCard('Copy my folder instead').click()
      await expect(startForm.getByRole('radio', { name: 'Copy my folder' })).toBeChecked()
      await expect(startForm.getByRole('radio', { name: 'Ask me', exact: true })).toBeChecked()
      expect(starts.seen.retries).toHaveLength(tries)
      await startForm.getByRole('button', { name: 'Cancel' }).click()
      // The project has other code by now.
      folderProjects = [{ ...site, origin: 'acme/other' }]
      await onCard('Try again').click()
      await expect(agentPage.getByRole('alert')).toHaveText(OTHER_CODE)
      await expect(onCard('Try again')).toBeEnabled()
      folderProjects = [site]
      await onCard('Dismiss').click()
      // Without a yes, copying is one press.
      const plain = await begin('Sweep the logs')
      failStart(plain, code)
      await onCard('Copy my folder instead').click()
      await expect(startCard.getByRole('heading')).toHaveText('Getting Claude Code ready')
      expect(starts.seen.retries.at(-1)).toMatchObject({ id: plain, from: 'folder' })
      // A microVM that has the code is named on the form, though a desk starts no agent on one otherwise.
      const vm = { agentId: 'vmagent00000000000003', host: 'vm-42e0.studio' }
      fleetVMs = [{ ...machines[0], ...vm, parentId: agent, capabilities: { ...machines[0].capabilities, vmHost: undefined, vmMake: undefined, vmEnd: undefined } }]
      folderProjects = [site, { ...site, id: 'fp-there', host: vm.agentId, machine: vm.host, dir: '/home/ubuntu/reet/repos/acme/reet', cloned: true, temporary: true }]
      await openDesk()
      const other = await begin('Sweep the logs')
      failStart(other, { ...code, vm, projectId: 'fp-there', steps: stepsAt('agent', { state: 'failed', names: three }), code: 'tool_not_installed', sentence: 'The microVM is ready, but it has no Claude Code.' })
      await onCard('Change the setup').click()
      await expect(startForm).toContainText('Starts in vm-42e0, which has the code.')
      await startForm.getByRole('button', { name: 'Cancel' }).click()
      await onCard('Dismiss').click()
      await expect(agentPage).toHaveCount(0)
    } finally { for (const k of ['worktree', 'repoClone', 'vmMake', 'vmEnd', 'vmHost']) delete machines[0].capabilities[k] }
    console.log('ok - A start from a desk takes no yes to other code')
  }

  // A question is answered on the card, and Stop and Dismiss are there too. A stopped start leaves nothing on the desk.
  {
    await agentDesk()
    const id = await begin('Sweep the logs'), names = ['machine', 'code', 'skills', 'agent']
    starts.step(id, { state: 'paused', steps: stepsAt('skills', { state: 'paused', names }), pause: { kind: 'skills', sentence: 'Its skills had not arrived.', until: now + 7200000 } })
    await onCard('Start without them').click()
    await expect(startCard.getByRole('heading')).toHaveText('Getting Claude Code ready')
    expect(starts.seen.answers.at(-1)).toEqual({ id, pause: 'skills' })
    starts.step(id, { state: 'starting', steps: stepsAt('code', { names }) })
    await onCard('Stop').click()
    await expect(startCard.getByRole('heading')).toHaveText('Stopped before Claude Code started')
    expect(starts.seen.stops.at(-1)).toBe(id)
    await onCard('Dismiss').click()
    await expect(agentPage).toHaveCount(0)
    expect(starts.seen.dismissed.at(-1)).toBe(id)
    const other = await begin('Sweep the logs')
    await onCard('Stop').click()
    await expect(startCard.getByRole('heading')).toHaveText('Stopped before Claude Code started')
    await page.keyboard.press('Escape')
    await expect(agentPage).toHaveCount(0)
    await expect(startLines).toHaveCount(0)
    // One that has lost touch leads to its place in Sessions.
    const lost = await begin('Sweep the logs')
    failStart(lost, { uncertain: true, code: undefined, sentence: 'reet lost touch with that machine.', steps: stepsAt('agent', { state: 'failed', names: three }) })
    await onCard('Sessions').click()
    await expect(page).toHaveURL(`${base}/sessions?view=terminal&agent=${agent}&start=${lost}`)
    expect(starts.seen.stops).not.toContain(lost)
    expect(starts.seen.dismissed).not.toContain(other)
    console.log('ok - A start from a desk is answered, stopped and dismissed on its card')
  }

  // Two at once: the one whose steps are open gets the tab, and what becomes of each has a line of its own.
  {
    await agentDesk()
    const first = await begin('Sweep the logs')
    await page.keyboard.press('Escape')
    const second = await begin('Tidy the readme')
    const told = page.waitForResponse(async response => response.url().endsWith(`/starts/${first}`) && (await response.json()).state === 'started')
    startThere(agent, first)
    await told
    await quiet()
    await expect(startCard).toBeVisible()
    startThere(agent, second)
    await expect(tab('Tidy the readme')).toHaveAttribute('aria-selected', 'true')
    expect(await tabNames()).toEqual(['deploy', 'logs', 'db', 'Tidy the readme'])
    await expect(startLines).toHaveCount(0)
    const failed = []
    for (const words of ['Read the docs', 'Write the notes']) { failed.push(await begin(words)); await page.keyboard.press('Escape') }
    await expect(startLines).toHaveCount(2)
    for (const id of failed) failStart(id)
    await expect(startLines).toHaveText(['Read the docs', 'Write the notes'].map(title => new RegExp(`^“${title}”: Claude Code did not start\\. That folder isn't available on that machine\\. It is in Sessions\\. Open it`)))
    await expect(startLines.first()).toHaveRole('alert')
    await startLines.first().getByRole('button', { name: 'Dismiss' }).click()
    await expect(startLines).toHaveText([/^“Write the notes”/])
    // Its line is gone from the desk, and the start is still in Sessions.
    expect(starts.seen.dismissed).not.toContain(failed[0])
    // One that is left on its card once it has failed says the same.
    failStart(await begin('Sort the shelf'))
    await expect(onCard('Try again')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(startLine('Sort the shelf')).toContainText('It is in Sessions.')
    await expect(startLines).toHaveCount(2)
    console.log('ok - Two starts from a desk keep apart, and so do their failures')
  }

  // How a start ends that gets no tab, each in its own words.
  {
    await agentDesk()
    // No longer held: its session is known, and is where the line leads and nowhere else. Or a restart of reet ended it, and it can be
    // set up again. Or it was let go of while nobody looked, and either may be so.
    for (const [how, offers] of Object.entries({ asked: ['Open it', 'Dismiss'], seen: ['Change the setup', 'Dismiss'], unseen: ['Sessions(opens in a new tab)', 'Change the setup', 'Dismiss'] })) {
      const id = await begin('Read the docs'), line = startLine('Read the docs')
      if (how === 'asked') {
        starts.step(id, { session: { id: 'sess-new-asked', agentId: agent, title: 'Read the docs' }, steps: stepsAt('agent', { names: three }) })
        await expect(startCard.getByRole('listitem').last()).toContainText('Starting Claude Code…')
      }
      if (how === 'unseen') await unseen(() => starts.drop(id))
      else starts.drop(id)
      await expect(agentPage).toHaveCount(0)
      await expect(line).toContainText('reet no longer holds the start of “Read the docs”. If its session began, it is in Sessions.')
      await expect(line.locator('a, button'), how).toHaveText(offers)
      if (how === 'asked') await expect(line.getByRole('link')).toHaveAttribute('href', `/sessions?agent=${agent}&session=sess-new-asked`)
      else {
        if (how === 'unseen') await expect(line.getByRole('link')).toHaveAttribute('href', '/sessions')
        await line.getByRole('button', { name: 'Change the setup' }).click()
        await expect(startForm.getByRole('textbox', { name: /Opening prompt/ })).toHaveValue('Read the docs')
        await startForm.getByRole('button', { name: 'Cancel' }).click()
      }
      await line.getByRole('button', { name: 'Dismiss' }).click()
      await expect(line).toHaveCount(0)
    }
    const unread = route => route.fulfill({ status: 502, json: { error: 'bad gateway' } })
    await begin('Read the docs')
    await page.route(/\/terminal\/sessions\?session=/, unread)
    const there = startThere(agent)
    await expect(startLine('Read the docs')).toHaveText(/^“Read the docs” started, but it could not be read just now\. It is in Sessions\. Open it/)
    await expect(startLine('Read the docs').getByRole('link')).toHaveAttribute('href', `/sessions?agent=${agent}&session=${there}`)
    await page.unroute(/\/terminal\/sessions\?session=/, unread)
    expect(await tabNames()).toEqual(['deploy', 'logs', 'db'])
    // The other ends stand beside it: a chat, and a desk that is full.
    folderProjects = [{ ...reetProject, defaultTool: 'opencode' }]
    await begin('Tidy the readme')
    expect(starts.seen.posts.at(-1)).toMatchObject({ tool: 'opencode', structured: true })
    startThere(agent)
    await expect(startLine('Tidy the readme')).toHaveText(/^“Tidy the readme” started as a chat, which a desk pane can't show\. It is in Sessions\. Open it/)
    await expect(startLine('Read the docs')).toHaveCount(1)
    expect(await tabNames()).toEqual(['deploy', 'logs', 'db'])
    await quiet()
    // The desk fills from another window while the agent starts.
    const full = desks.get('desk-prod'), more = n => tabOf(`tab-more-${n}`, `more ${n}`, '', paneOf(`pane-more-${n}`, `more ${n}`, '', '/home/dev'))
    full.doc.tabs = [...full.doc.tabs, ...Array.from({ length: 16 }, (_, n) => more(n))]
    folderProjects = [reetProject]
    await openDesk()
    await begin('Sort the shelf')
    desks.set(full.id, { ...full, version: full.version + 1, doc: { ...full.doc, tabs: [...full.doc.tabs, more(16)] } })
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange'))) // which reads the desks again
    await expect(page.locator('.bar .tabs [role=tab]')).toHaveCount(20)
    startThere(agent)
    await expect(startLine('Sort the shelf')).toHaveText(/^“Sort the shelf” started, but there was no room for a tab\. It is in Sessions\. Open it/)
    await expect(tablist.getByRole('tab')).toHaveCount(20)
    console.log('ok - A start from a desk that gets no tab says why')
  }

  // Another desk is opened while one start waits for an answer and one goes on: they are read no more, so that reet tells the
  // person what becomes of them, and the desk that is opened says how each stood. Neither desk gets a tab for them.
  {
    await agentDesk()
    await goTo('prod deploy', 'split desk')
    await goTo('split desk', 'prod deploy')
    const theirs = [await begin('Sweep the logs')]
    await page.keyboard.press('Escape')
    starts.step(theirs[0], { state: 'paused', steps: stepsAt('code', { state: 'paused', names: three }), pause: { kind: 'skills', sentence: 'Its skills had not arrived.', until: now + 7200000 } })
    await expect(startLine('Sweep the logs')).toContainText('“Sweep the logs” needs an answer before it goes on.')
    theirs.push(await begin('Tidy the readme'))
    const reads = [], read = request => { if (request.method() === 'GET' && theirs.some(id => request.url().endsWith(`/starts/${id}`))) reads.push(request.url()) }
    // Its steps are open when the browser goes back to the desk before.
    await expect(startCard).toBeVisible()
    await page.goBack()
    await expect(page.getByRole('heading', { name: 'split desk', level: 1 })).toBeVisible()
    await expect(agentPage).toHaveCount(0)
    page.on('request', read)
    await expect(startLines).toHaveText([/^“Sweep the logs” needs an answer before it goes on\. Open it/, /^“Tidy the readme” is still starting\. It will be in Sessions\. Open it/])
    expect(await startLines.getByRole('link', { name: 'Open it' }).evaluateAll(all => all.map(link => link.getAttribute('href')))).toEqual(theirs.map(id => `/sessions?view=terminal&agent=${agent}&start=${id}`))
    await startLines.first().getByRole('button', { name: 'Dismiss' }).click()
    await expect(startLines).toHaveCount(1)
    startThere(agent)
    await page.waitForTimeout(2500) // two of the reads there would have been
    expect(reads, 'a start of a desk that was left is read no more').toEqual([])
    await goTo('split desk', 'prod deploy')
    await expect(startLines).toHaveCount(0)
    await quiet()
    expect(reads).toEqual([])
    page.off('request', read)
    expect(savedTabs(), 'the desk it was pressed on').toBe(3)
    expect(desks.get('desk-split').doc.tabs).toHaveLength(splitDesk().doc.tabs.length)
    console.log('ok - A start that is left with its desk is read no more, and the next desk says where it will be')
  }

  // What a start still held for its chat, and the chat of the next one does not take for certain, is in the box of that chat. The desk
  // shows it meanwhile, and all the longer where the browser keeps no drafts.
  const held = ['Also the docs', 'And the changelog', 'And the tests'].map((text, n) => ({ id: `message-${n + 1}-0000000`, text })), rest = 'And the changelog\n\nAnd the tests'
  const full = route => route.request().postDataJSON().id === held[1].id ? route.fulfill({ status: 409, json: { error: 'Ten messages are waiting already.', code: 'messages_full' } }) : route.fallback()
  const kept = () => page.evaluate(() => JSON.parse(localStorage['reet.drafts.v1'] ?? '[]').map(one => [one.s, one.chat]))
  const chatDesk = async () => {
    await agentDesk()
    folderProjects = [{ ...reetProject, defaultTool: 'opencode' }]
    await page.evaluate(() => localStorage.removeItem('reet.drafts.v1'))
  }
  /** A start whose chat did not take all that the one before it held. */
  const handOver = async () => {
    const before = await begin('Sweep the logs')
    failStart(before, { messages: held })
    await onCard('Change the setup').click()
    await page.route(/\/messages$/, full)
    const id = await send()
    await page.unroute(/\/messages$/, full)
    return id
  }
  /** The text on the card or on a line, under the sentence that says what becomes of it. */
  const shows = async (where, sentence) => {
    await expect(where.locator('.unsent p').first()).toHaveText(sentence)
    expect(await where.locator('.unsent .text').innerText()).toBe(rest)
  }
  /** What can be done from the line, beside which the sentence has to be true. */
  const offers = names => expect(sweep.locator('a, button')).toHaveText(names)
  const onItsWay = 'Not sent yet. It goes into the chat’s box once the chat has started.', again = 'Not sent. It goes along when you start again.', opened = 'Not sent yet. Open it to send it.'
  const notKept = 'This was not sent, and this browser cannot keep it. Copy it before you leave.', over = 'This was not sent. Copy it if you still need it.'
  const box = page.getByRole('textbox', { name: 'Message OpenCode', exact: true }), sweep = startLine('Sweep the logs')
  for (const keeps of [true, false]) {
    await chatDesk()
    if (!keeps) await page.evaluate(() => { Storage.prototype.setItem = () => { throw new DOMException('off', 'QuotaExceededError') } })
    const second = await handOver()
    await expect(startCard).toBeVisible()
    expect(starts.seen.messages.filter(({ id }) => id === second).map(({ message }) => message.text)).toEqual(['Also the docs'])
    await shows(agentPage, keeps ? onItsWay : notKept)
    expect(await kept()).toEqual(keeps ? [[second, rest]] : [])
    // The new one fails too: the text goes along with the next Change the setup.
    failStart(second, { messages: [] })
    await expect(onCard('Try again')).toBeVisible()
    await shows(agentPage, keeps ? again : notKept)
    await onCard('Change the setup').click()
    const third = await send()
    await shows(agentPage, keeps ? onItsWay : notKept)
    expect(await kept()).toEqual(keeps ? [[third, rest]] : [])
    // And with another try of the same.
    failStart(third)
    await onCard('Try again').click()
    await expect(startCard.getByRole('heading')).toHaveText('Getting OpenCode ready')
    await shows(agentPage, keeps ? onItsWay : notKept)
    const its = startThere(agent, starts.seen.retries.at(-1).requestId)
    await expect(sweep).toContainText("“Sweep the logs” started as a chat, which a desk pane can't show. It is in Sessions.")
    if (keeps) {
      await expect(sweep.locator('.unsent')).toHaveCount(0)
      await expect.poll(kept).toEqual([[its, rest]])
      await sweep.getByRole('link', { name: 'Open it' }).click()
      await expect(page).toHaveURL(new RegExp(`&session=${its}$`))
      await expect(box).toHaveValue(rest)
    } else {
      await shows(sweep, notKept)
      await sweep.getByRole('button', { name: 'Dismiss' }).click()
      // It has a line to be read on, also when its steps were left.
      await handOver()
      await page.keyboard.press('Escape')
      await shows(sweep, notKept)
      startThere(agent)
      await expect(sweep).toContainText('“Sweep the logs” has started. It is in Sessions.')
      await shows(sweep, notKept)
    }
  }
  console.log('ok - What the chat of a start from a desk did not take is in its box')

  // It never goes without a word, and what is said over it is so, wherever its start is by then.
  {
    // No longer held, when its session is known: nothing starts it again, and the text goes to its chat with the way there. The next desk
    // says the same.
    await chatDesk()
    const id = await handOver()
    await page.keyboard.press('Escape')
    await shows(sweep, onItsWay)
    await offers(['Open it', 'Dismiss'])
    const asked = page.waitForResponse(async response => response.url().endsWith(`/starts/${id}`) && !!(await response.json()).session)
    starts.step(id, { session: { id: 'sess-new-asked', agentId: agent, title: 'Sweep the logs' }, steps: stepsAt('agent', { names: three }) })
    await asked
    starts.drop(id)
    for (const next of [true, false]) {
      await expect(sweep).toContainText('reet no longer holds the start of “Sweep the logs”. If its session began, it is in Sessions.')
      await shows(sweep, opened)
      await offers(['Open it', 'Dismiss'])
      if (next) await goTo('prod deploy', 'split desk')
    }
    sessions = [{ ...running('sess-new-asked', 'Sweep the logs'), tool: 'opencode', structured: true }, ...sessions]
    await sweep.getByRole('link', { name: 'Open it' }).click()
    await expect(page).toHaveURL(/[?&]session=sess-new-asked$/)
    await expect(box).toHaveValue(rest)
  }
  // Let go of while nobody looked, on its way or as it was being stopped: its session may be there, and it can be set up again.
  for (const state of ['starting', 'stopping']) {
    await chatDesk()
    const id = await handOver()
    if (state === 'stopping') {
      starts.step(id, { state })
      await expect(startCard.getByRole('heading')).toHaveText('Stopping…')
    }
    await unseen(() => starts.drop(id))
    for (const next of [true, false]) {
      await expect(sweep).toContainText('reet no longer holds the start of “Sweep the logs”. If its session began, it is in Sessions.')
      await shows(sweep, again)
      await offers(['Sessions(opens in a new tab)', 'Change the setup', 'Dismiss'])
      await expect(sweep.getByRole('link', { name: 'Sessions' })).toHaveAttribute('target', '_blank') // its choices are only here
      if (next) await goTo('prod deploy', 'split desk')
    }
    await sweep.getByRole('button', { name: 'Change the setup' }).click()
    await send()
    await shows(agentPage, onItsWay)
  }
  {
    // Ended by a restart: it goes along with Change the setup.
    await chatDesk()
    starts.drop(await handOver())
    await expect(sweep).toContainText('reet no longer holds the start of “Sweep the logs”.')
    await shows(sweep, again)
    await offers(['Change the setup', 'Dismiss'])
    await sweep.getByRole('button', { name: 'Change the setup' }).click()
    const id = await send()
    await shows(agentPage, onItsWay)
    // Stopped, on the card and once that is left.
    starts.step(id, { state: 'stopping' })
    await expect(startCard.getByRole('heading')).toHaveText('Stopping…')
    await shows(agentPage, again)
    await page.keyboard.press('Escape')
    await expect(sweep).toContainText('“Sweep the logs” is being stopped.')
    await shows(sweep, again)
    await offers(['Open it', 'Dismiss']) // until the stop has ended, as on the card
    starts.step(id, { state: 'stopped', steps: stepsAt('code', { state: 'stopped', names: three }) })
    await expect(sweep).toContainText('“Sweep the logs” was stopped.')
    await shows(sweep, again)
    await offers(['Change the setup', 'Dismiss'])
    const size = page.viewportSize()
    await page.setViewportSize({ width: 1600, height: 900 }) // with room for it beside the line
    const [text, press] = await Promise.all([sweep.locator('.unsent'), sweep.getByRole('button', { name: 'Dismiss' })].map(one => one.boundingBox()))
    expect(text.y, 'the text is under its line').toBeGreaterThanOrEqual(press.y + press.height)
    await page.setViewportSize(size)
    await sweep.getByRole('button', { name: 'Change the setup' }).click()
    const next = await send()
    await shows(agentPage, onItsWay)
    // The next desk is not told when a stop has ended, so it offers that at once: the press reads the start first.
    starts.step(next, { state: 'stopping' })
    await expect(startCard.getByRole('heading')).toHaveText('Stopping…')
    await page.keyboard.press('Escape')
    await goTo('prod deploy', 'split desk')
    await expect(sweep).toContainText('“Sweep the logs” is being stopped.')
    await shows(sweep, again)
    await offers(['Change the setup', 'Dismiss'])
  }
  {
    // Failed, then let go of, and tried again after that: nothing on this desk does anything more with it, also once its session turns
    // out to run.
    await chatDesk()
    const id = await handOver()
    failStart(id, { session: { id: 'sess-new-lost', agentId: agent, title: 'Sweep the logs' } })
    await shows(agentPage, again)
    starts.drop(id)
    await onCard('Try again').click()
    await expect(sweep).toContainText('reet no longer holds the start of “Sweep the logs”. If its session began, it is in Sessions.')
    await offers(['Dismiss'])
    await shows(sweep, over)
    sessions = [{ ...running('sess-new-lost', 'Sweep the logs'), tool: 'opencode', structured: true }, ...sessions]
    const listed = page.waitForResponse(async response => /\/terminal\/sessions(\?|$)/.test(response.url()) && (await response.text()).includes('sess-new-lost'))
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange'))) // which reads the sessions again
    await listed
    await quiet()
    await shows(sweep, over)
  }
  {
    // Failed, and tried again on its own page: its line has no button for that.
    await chatDesk()
    failStart(await handOver())
    await expect(onCard('Try again')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(sweep).toHaveRole('alert')
    await shows(sweep, opened)
    await offers(['Open it', 'Dismiss'])
    await sweep.getByRole('link', { name: 'Open it' }).click()
    await expect(box).toHaveValue(rest)
    await page.getByRole('button', { name: 'Try again', exact: true }).click()
    await expect(box).toBeEditable()
    await expect(box).toHaveValue(rest)
  }
  // One that lost touch and cannot be tried again, until its session turns out to run: on its card, and on its line.
  for (const line of [false, true]) {
    await chatDesk()
    failStart(await handOver(), { uncertain: true, canRetry: false, code: undefined, sentence: 'reet lost touch with that machine.', steps: stepsAt('agent', { state: 'failed', names: three }), session: { id: 'sess-new-lost', agentId: agent, title: 'Sweep the logs' } })
    await expect(onCard('Sessions')).toBeVisible()
    await shows(agentPage, over)
    if (line) {
      await page.keyboard.press('Escape')
      await shows(sweep, over)
      await offers(['Open it', 'Dismiss'])
    }
    sessions = [{ ...running('sess-new-lost', 'Sweep the logs'), tool: 'opencode', structured: true }, ...sessions]
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange'))) // which reads the sessions again
    await shows(line ? sweep : agentPage, opened)
    if (line) await sweep.getByRole('link', { name: 'Open it' }).click()
    await page.getByRole('button', { name: 'Open session', exact: true }).click()
    await expect(page).toHaveURL(/[?&]session=sess-new-lost$/)
    await expect(box).toHaveValue(rest)
  }
  {
    // On the next desk, which does not watch it: it is in the box where Open it leads, whether it still starts or has started since.
    for (const since of [false, true]) {
      await chatDesk()
      const id = await handOver()
      await page.keyboard.press('Escape')
      await goTo('prod deploy', 'split desk')
      await expect(sweep).toContainText('“Sweep the logs” is still starting. It will be in Sessions.')
      await shows(sweep, opened)
      await offers(['Open it', 'Dismiss'])
      if (since) startThere(agent, id)
      await sweep.getByRole('link', { name: 'Open it' }).click()
      if (since) await expect(page).toHaveURL(/[?&]session=sess-new-/)
      await expect(box).toHaveValue(rest)
      await expect(box).toBeEditable()
    }
    console.log('ok - Text that a chat did not take is shown with what becomes of it')
  }

  // Answers that come late change nothing that has moved on.
  let release
  const waits = () => new Promise(done => { release = done })
  {
    await chatDesk()
    // Stop, just as it starts: the line that says why there is no tab stays.
    await begin('Tidy the readme')
    const until = waits(), late = async route => { await until; await route.fulfill({ status: 409, json: { error: 'This start has already ended.', code: 'start_ended' } }) }
    await page.route(/\/stop$/, late)
    await onCard('Stop').click()
    startThere(agent)
    await expect(startLine('Tidy the readme')).toContainText('started as a chat')
    const answered = page.waitForResponse(/\/stop$/)
    release()
    await answered
    await page.waitForTimeout(1500) // longer than a read of it takes
    await expect(startLine('Tidy the readme')).toContainText('started as a chat')
    await page.unroute(/\/stop$/, late)
  }
  {
    // Try again, whose start was dismissed from the desk meanwhile: the text is the new start's all the same.
    await chatDesk()
    const third = await handOver(), retried = page.waitForResponse(/\/retry$/)
    failStart(third)
    starts.hold('retry', waits())
    await onCard('Try again').click()
    await page.keyboard.press('Escape')
    await sweep.getByRole('button', { name: 'Dismiss' }).click()
    release()
    await retried
    await expect.poll(kept).toEqual([[starts.seen.retries.at(-1).requestId, rest]])
  }
  {
    // Start an agent…, whose projects take long to read: a form that was opened meanwhile stays.
    await agentDesk()
    starts.drop(await begin('Read the docs'))
    const slow = waits(), first = async route => { await slow; await route.fallback() }
    await page.route('**/api/v2/folder-projects', first, { times: 1 })
    const asks = page.waitForRequest('**/api/v2/folder-projects')
    await startLine('Read the docs').getByRole('button', { name: 'Change the setup' }).waitFor()
    await openForm()
    await asks
    await startLine('Read the docs').getByRole('button', { name: 'Change the setup' }).click()
    await expect(startForm.getByRole('textbox', { name: /Opening prompt/ })).toHaveValue('Read the docs')
    const read = page.waitForResponse('**/api/v2/folder-projects')
    release()
    await read
    await page.waitForTimeout(200)
    await send()
    await page.keyboard.press('Escape')
    // The new start has the old one's place, which it has only from the form that was opened from there.
    await expect(startLine('Read the docs')).toHaveCount(1)
    await expect(startLine('Read the docs')).toContainText('is still starting')
    console.log('ok - An answer that comes late to a desk changes nothing that has moved on')
  }
}

/** microVMs, templates, deletes, and changes from another browser. */
async function machinesPart() {
  // ── A VM session started from a desk is on the desk, named for its host ──
  {
    reset()
    const vm = 'vmagent00000000000001'
    const vmProject = { id: 'fp-vm', host: vm, machine: 'vm-a41f.studio', dir: '/home/ubuntu/reet/repos/acme/site', name: 'site', isRepo: true, baseBranch: 'main', worktreeDefault: 'inherit', defaultTool: '', defaultModel: '', hasStarterPrompt: false, note: '', position: 1, createdAt: 1, updatedAt: 1, version: 1, origin: 'acme/site', cloned: true, temporary: true }
    Object.assign(machines[0].capabilities, { launch: true, tools: ['claude'], agentsV2: true, repoClone: true, vmMake: true, vmEnd: true, vmHost: { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20, signIns: ['GH_TOKEN'] } })
    // The sessions read does not list the new session yet: its pane is named from the desk's own record of it.
    unlisted = true
    try {
      await openDesk()
      await quiet()
      await page.getByRole('button', { name: 'New tab' }).click()
      await page.getByRole('menuitem', { name: 'Start an agent…' }).click()
      const dialog = page.getByRole('region', { name: 'Start an agent', exact: true })
      await dialog.getByLabel('Project').selectOption({ label: 'A repository from GitHub…' })
      await expect(dialog.getByRole('radiogroup', { name: 'Runs', exact: true }).getByRole('radio', { name: 'In a reet microVM', exact: true })).toBeChecked()
      await dialog.getByLabel('Repository', { exact: true }).fill('acme/site')
      // The controller lists the VM once its agent has connected.
      folderProjects = [vmProject]
      fleetVMs = [{ ...machines[0], agentId: vm, host: 'vm-a41f.studio', parentId: agent, capabilities: { ...machines[0].capabilities, vmHost: undefined, vmMake: undefined, vmEnd: undefined } }]
      await dialog.getByRole('button', { name: 'Start', exact: true }).click()
      await expect(dialog.locator('.start-steps')).toBeVisible()
      expect(clones).toEqual([])
      expect(starts.seen.posts.at(-1)).toMatchObject({ where: 'vm', agentId: agent, repo: 'acme/site' })
      startThere(vm)
      await expect(dialog).toHaveCount(0)
      await expect(page.locator('.desk-pane')).toHaveAttribute('aria-label', /on studio · reet microVM$/)
      unlisted = false
      // New tab does not list the VM as a machine.
      await page.getByRole('button', { name: 'New tab' }).click()
      await page.getByRole('menuitem', { name: 'New shell…' }).click()
      await expect(page.getByRole('dialog', { name: 'New shell' })).toBeVisible()
      await expect(page.getByRole('dialog', { name: 'New shell' }).getByLabel('Machine').locator('option')).toHaveText(['studio'])
      await page.keyboard.press('Escape')
      // The desk saves a moment after a change: a save still to come would land on the next part's fresh desk.
      await expect.poll(() => lastDoc()?.tabs.length).toBe(4)
    } finally { for (const k of ['repoClone', 'vmMake', 'vmEnd', 'vmHost']) delete machines[0].capabilities[k] }
    console.log('ok - a VM session started from a desk is on the desk, named for its host')
  }

  // ── New shell can start in a reet microVM: empty for the home folder, with a project's code for its folder ──
  {
    reset()
    const vm = 'vmagent00000000000002'
    const site = { id: 'fp-site', host: agent, machine: 'studio', dir: '/home/dev/site', name: 'site', isRepo: true, baseBranch: 'main', worktreeDefault: 'inherit', defaultTool: '', defaultModel: '', hasStarterPrompt: false, note: '', position: 0, createdAt: 1, updatedAt: 1, version: 1, origin: 'acme/site' }
    const empty = { ...site, id: 'fp-empty', host: vm, machine: 'vm-b52e.studio', dir: '/home/ubuntu', name: 'ubuntu', isRepo: false, origin: '', temporary: true }
    Object.assign(machines[0].capabilities, { vmMake: true, vmEnd: true, vmHost: { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20, signIns: ['GH_TOKEN'] } })
    folderProjects = [site]
    cloneReads = [{ state: 'cloning', stage: 'vm' }, { state: 'done', project: empty }]
    try {
      await openDesk()
      await quiet()
      await page.getByRole('button', { name: 'New tab' }).click()
      await page.getByRole('menuitem', { name: 'New shell…' }).click()
      const dialog = page.getByRole('dialog', { name: 'New shell' })
      const runs = dialog.getByRole('radiogroup', { name: 'Runs', exact: true })
      // The focused pane's folder is no project: nothing is offered for it.
      await expect(dialog.getByRole('textbox', { name: 'Folder' })).toHaveValue('/home/dev/PROD_reet')
      await expect(runs).toHaveCount(0)
      await dialog.getByRole('textbox', { name: 'Folder' }).fill('/home/dev/site')
      await expect(runs.getByRole('radio', { name: 'In a reet microVM', exact: true })).toBeChecked()
      await dialog.getByRole('textbox', { name: 'Folder' }).fill('')
      await expect(runs.getByRole('radio', { name: 'On the machine', exact: true })).toBeChecked()
      await runs.getByRole('radio', { name: 'In a reet microVM', exact: true }).check()
      folderProjects = [site, empty]
      fleetVMs = [{ ...machines[0], agentId: vm, host: 'vm-b52e.studio', parentId: agent, capabilities: { ...machines[0].capabilities, vmHost: undefined, vmMake: undefined, vmEnd: undefined } }]
      await dialog.getByRole('button', { name: 'Open tab' }).click()
      await expect(dialog).toHaveCount(0, { timeout: 15000 })
      expect(clones).toEqual([{ host: agent, repo: '', name: '', temporary: true, vm: true, empty: true }])
      expect(creates).toHaveLength(1)
      expect(creates[0]).toMatchObject({ agentId: vm, dir: '/home/ubuntu', projectId: 'fp-empty' })
      expect(creates[0].tool).toBeUndefined()
      await quiet()
      expect(Object.values(lastDoc().tabs.at(-1).panes)[0]).toMatchObject({ host: vm, kind: 'shell', dir: '/home/ubuntu' })
    } finally { for (const k of ['vmMake', 'vmEnd', 'vmHost']) delete machines[0].capabilities[k] }
    console.log('ok - New shell can start in a reet microVM')
  }

  // ── Split on another machine offers the same choice, and a VM start opens the pane on the VM ──
  {
    reset()
    const other = 'b'.repeat(agent.length), vm = 'vmagent00000000000003'
    const empty = { id: 'fp-empty3', host: vm, machine: 'vm-c63f.db-prod', dir: '/home/ubuntu', name: 'ubuntu', isRepo: false, baseBranch: '', worktreeDefault: 'inherit', defaultTool: '', defaultModel: '', hasStarterPrompt: false, note: '', position: 0, createdAt: 1, updatedAt: 1, version: 1, origin: '', temporary: true }
    machines.push({ ...machines[0], agentId: other, host: 'db-prod', capabilities: { ...machines[0].capabilities, vmMake: true, vmEnd: true, vmHost: { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20, signIns: ['GH_TOKEN'] } } })
    cloneReads = [{ state: 'done', project: empty }]
    try {
      await openDesk()
      await quiet()
      await pickMore('Split on another machine…')
      const dialog = page.getByRole('dialog', { name: 'Split on another machine' })
      await expect(dialog.getByRole('combobox', { name: 'Machine' })).toHaveValue(other)
      const runs = dialog.getByRole('radiogroup', { name: 'Runs', exact: true })
      await expect(runs.getByRole('radio', { name: 'On the machine', exact: true })).toBeChecked()
      await runs.getByRole('radio', { name: 'In a reet microVM', exact: true }).check()
      folderProjects = [empty]
      fleetVMs = [{ ...machines[1], agentId: vm, host: 'vm-c63f.db-prod', parentId: other, capabilities: { ...machines[1].capabilities, vmHost: undefined, vmMake: undefined, vmEnd: undefined } }]
      await dialog.getByRole('button', { name: 'Open pane' }).click()
      await expect(dialog).toHaveCount(0, { timeout: 15000 })
      expect(clones).toEqual([{ host: other, repo: '', name: '', temporary: true, vm: true, empty: true }])
      expect(creates).toHaveLength(1)
      expect(creates[0]).toMatchObject({ agentId: vm, dir: '/home/ubuntu', projectId: 'fp-empty3' })
      await expect.poll(() => lastDoc()?.tabs.find(t => t.id === 'tab-deploy')?.root.split).toBeTruthy()
    } finally { machines.splice(1) }
    console.log('ok - Split on another machine can start in a reet microVM')
  }

  // ── Templates are listed under their own heading, with Open, Rename and Delete ──
  {
    reset()
    const tp = (id, name) => paneOf(id, name, '', '/home/dev/PROD_reet')
    desks.set('desk-tpl', deskOf('desk-tpl', 'deploy template', [
      { id: 'tab-t1', name: 'deploy', colour: '', root: { split: 'right', ratio: 0.5, a: leaf('pane-t1'), b: leaf('pane-t2') }, zoomed: '', active: 'pane-t1', panes: { 'pane-t1': tp('pane-t1', 'web'), 'pane-t2': tp('pane-t2', 'api') } },
    ], { template: true, colour: 'blue', position: 4 }))
    await page.goto(`${base}/desks`)
    await page.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
    await page.goto(`${base}/desks`)
    const group = page.getByRole('region', { name: 'Templates' })
    await expect(group.getByRole('heading', { name: 'Templates', level: 2 })).toBeVisible()
    await expect(group.getByRole('link')).toHaveText(['deploy template'])
    await expect(group.locator('.row .meta')).toContainText('1 tab · 2 panes')
    // Not among the desks.
    await expect(page.locator('.row:not(.tpl)').getByRole('link', { name: 'deploy template' })).toHaveCount(0)
    await group.getByRole('button', { name: 'Actions for deploy template' }).click()
    const menu = page.getByRole('menu', { name: 'Actions for deploy template' })
    await expect(menu.getByRole('menuitem')).toHaveText(['Open', 'New desk from this template', 'Rename', 'Delete'])
    // Rename.
    await menu.getByRole('menuitem', { name: 'Rename' }).click()
    const rename = page.getByRole('dialog', { name: 'Rename “deploy template”' })
    await rename.getByLabel('Name').fill('web template')
    await rename.getByRole('button', { name: 'Rename' }).click()
    await expect(group.getByRole('link')).toHaveText(['web template'])
    expect(patches.at(-1)).toEqual({ expect: 1, name: 'web template' })
    // Open: the template's own page, which starts nothing.
    await group.getByRole('button', { name: 'Actions for web template' }).click()
    await page.getByRole('menuitem', { name: 'Open' }).click()
    await expect(page).toHaveURL(/\/desks\/desk-tpl$/)
    await expect(page.getByText('This is a template. Make a desk from it to start shells.')).toBeVisible()
    await page.getByRole('button', { name: 'web template, switch desk' }).click()
    await page.getByRole('menuitem', { name: 'All desks' }).click()
    // New desk from this template.
    await group.getByRole('button', { name: 'Actions for web template' }).click()
    await page.getByRole('menuitem', { name: 'New desk from this template' }).click()
    await expect(page.getByRole('heading', { name: 'web', level: 1 })).toBeVisible()
    expect(posts.at(-1)).toMatchObject({ name: 'web', colour: 'blue', from: 'desk-tpl' })
    // Delete: nothing runs in a template.
    await page.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
    await page.goto(`${base}/desks`)
    await group.getByRole('button', { name: 'Actions for web template' }).click()
    await page.getByRole('menuitem', { name: 'Delete' }).click()
    const del = page.getByRole('dialog', { name: 'Delete “web template”?' })
    await expect(del).toContainText('Its tabs and panes are removed. Nothing is running in it.')
    await del.getByRole('button', { name: 'Delete' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Sorted.' })).toHaveText('Sorted. “web template” is deleted.')
    await expect(group).toHaveCount(0)
    expect(deletes).toEqual([{ id: 'desk-tpl', expect: 2, endSessions: false }])
    console.log('ok - templates are listed under their own heading, with Open, Rename and Delete')
  }

  // ── an older read of the list that lands after a delete does not list the deleted desk again ──
  {
    reset()
    await page.goto(`${base}/desks`)
    await page.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
    await page.goto(`${base}/desks`)
    await expect(page.getByRole('link', { name: 'zoomies dev' })).toBeVisible()
    // A poll's read leaves with the desks as they are, and its answer is held.
    let release
    holdList = new Promise(resolve => { release = resolve })
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await expect.poll(() => holdList === null).toBe(true)
    await page.getByRole('button', { name: 'Actions for zoomies dev' }).click()
    await page.getByRole('menuitem', { name: 'Delete' }).click()
    await page.getByRole('dialog', { name: 'Delete “zoomies dev”?' }).getByRole('button', { name: 'Delete' }).click()
    await expect(page.getByRole('link', { name: 'zoomies dev' })).toHaveCount(0)
    // The older answer, which still has the desk, lands last and is not shown.
    const landed = page.waitForResponse(response => new URL(response.url()).pathname === '/api/v2/desks' && response.request().method() === 'GET')
    release()
    await landed
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
    await expect(page.getByRole('link', { name: 'zoomies dev' })).toHaveCount(0)
    await expect(page.getByRole('link', { name: 'prod deploy' })).toBeVisible()
    console.log('ok - an older read of the list that lands after a delete does not list the deleted desk again')
  }

  // ── a pane whose shell already ended closes at once, and its machine forgets the pane's history ──
  {
    reset()
    sessions = sessions.map(x => x.id === 'sess-deploy' ? { ...x, state: 'exited', exitCode: 0 } : x.id === 'sess-c' ? { ...x, state: 'lost' } : x)
    await openDesk()
    await expect(pane('pane-deploy')).toHaveAttribute('data-state', 'ended')
    await page.getByRole('button', { name: 'Actions for reet' }).click()
    await page.getByRole('menuitem', { name: 'Close' }).click()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect.poll(tabNames).toEqual(['logs', 'db'])
    await expect.poll(() => ends.length).toBe(1)
    expect(ends[0]).toMatchObject({ id: 'sess-deploy', removeHistory: false, forgetDesk: true })
    // Nothing leaves Sessions.
    expect(sessions.find(x => x.id === 'sess-deploy')).toMatchObject({ state: 'exited' })
    // A tab with a live pane and a lost one: End the shell ends the live one as the setting says and forgets the lost one.
    await openSplit()
    await attached(['sess-a', 'sess-b'])
    ends = []
    await page.getByRole('button', { name: 'Actions for tab deploy' }).click()
    await page.getByRole('menuitem', { name: 'Close tab' }).click()
    const both = page.getByRole('dialog', { name: 'Close “deploy”?' })
    await expect(both).toContainText('2 of its shells are still running on studio.')
    await expect(both).toContainText("Stops what is running in them. The sessions stay in Sessions as ended, and these panes' command history is removed.")
    await both.getByRole('radio', { name: /Take off this desk/ }).click()
    await both.getByRole('button', { name: 'Take off this desk' }).click()
    // Take off leaves the running shells as they are; the lost one's pane is gone for good all the same.
    await expect.poll(() => ends.length).toBe(1)
    expect(ends[0]).toMatchObject({ id: 'sess-c', removeHistory: false, forgetDesk: true })
    await quiet()
    expect(ends.length).toBe(1)
    // An end that fails still closes the pane, and says nothing.
    reset()
    sessions = sessions.map(x => x.id === 'sess-logs' ? { ...x, state: 'lost' } : x)
    endFail.add('sess-logs')
    await openDesk()
    await page.getByRole('button', { name: 'Actions for tab logs' }).click()
    await page.getByRole('menuitem', { name: 'Close tab' }).click()
    await expect.poll(tabNames).toEqual(['deploy', 'db'])
    await expect.poll(() => ends.length).toBe(1)
    await quiet()
    await expect(page.getByRole('alert')).toHaveCount(0)
    console.log("ok - a pane whose shell already ended closes at once, and its machine forgets the pane's history")
  }

  // ── deleting a desk says what happens to its shells, and which could not be ended ──
  {
    reset()
    await page.goto(`${base}/desks`)
    await page.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
    await page.goto(`${base}/desks`)
    await expect(page.getByRole('link', { name: 'prod deploy' })).toBeVisible()
    // Another window moved the desk on since the list was read; logs' machine will not end it.
    { const d = desks.get('desk-prod'); desks.set(d.id, { ...d, version: 2 }) }
    deleteLeft.add('sess-logs')
    await page.getByRole('button', { name: 'Actions for prod deploy' }).click()
    await page.getByRole('menuitem', { name: 'Delete' }).click()
    const del = page.getByRole('dialog', { name: 'Delete “prod deploy”?' })
    await expect(del).toContainText('3 of its shells are still running. End them, or leave them running in Sessions.')
    await expect(del).toContainText("End its shells: Its shells are ended and leave Sessions, and their panes' command history is removed.")
    await del.getByRole('button', { name: 'End its shells' }).click()
    await expect(page.getByRole('alert')).toHaveText('Sorted. “prod deploy” is deleted. One of its shells could not be ended. It is still in Sessions.')
    expect(deletes).toEqual([{ id: 'desk-prod', expect: 1, endSessions: true }, { id: 'desk-prod', expect: 2, endSessions: true }])
    expect(sessions.map(x => x.id)).not.toContain('sess-deploy')
    expect(sessions.find(x => x.id === 'sess-logs')).toMatchObject({ state: 'running' })
    // The controller forgets the ended panes' history itself when it ends the shells: the browser sends no end.
    await quiet()
    expect(ends).toEqual([])
    // Leave them running: nothing running is ended; a pane whose shell had ended has its history forgotten.
    reset()
    sessions = sessions.map(x => x.id === 'sess-db' ? { ...x, state: 'exited', exitCode: 0 } : x)
    await page.goto(`${base}/desks`)
    await page.getByRole('button', { name: 'Actions for prod deploy' }).click()
    await page.getByRole('menuitem', { name: 'Delete' }).click()
    await expect(del).toContainText('2 of its shells are still running.')
    await del.getByRole('button', { name: 'Leave them running in Sessions' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Sorted.' })).toHaveText('Sorted. “prod deploy” is deleted.')
    expect(deletes).toEqual([{ id: 'desk-prod', expect: 1, endSessions: false }])
    await expect.poll(() => ends.length).toBe(1)
    expect(ends[0]).toMatchObject({ id: 'sess-db', removeHistory: false, forgetDesk: true })
    expect(sessions.find(x => x.id === 'sess-deploy')).toMatchObject({ state: 'running' })
    console.log('ok - deleting a desk says what happens to its shells, and which could not be ended')
  }

  // ── a session removed from history elsewhere leaves its pane Not started ──
  {
    reset()
    sessions = sessions.map(x => x.id === 'sess-deploy' ? { ...x, state: 'exited', exitCode: 0 } : x)
    await openDesk()
    await expect(pane('pane-deploy')).toHaveAttribute('data-state', 'ended')
    // Removing the session from history (or revoking its machine) clears it from its pane, and the desk moves on.
    sessions = sessions.filter(x => x.id !== 'sess-deploy')
    const d = desks.get('desk-prod')
    desks.set(d.id, { ...d, version: d.version + 1, doc: { ...d.doc, tabs: d.doc.tabs.map(t => t.id === 'tab-deploy' ? { ...t, panes: { 'pane-deploy': { ...t.panes['pane-deploy'], session: '' } } } : t) } })
    // The desk list, read every 15 seconds, brings it in.
    await expect(pane('pane-deploy')).toHaveAttribute('data-state', 'empty', { timeout: 20_000 })
    await expectCard('pane-deploy', 'empty', 'Not started', 'studio · ~/PROD_reet', 'Start')
    expect(reopens).toEqual([])
    console.log('ok - a session removed from history elsewhere leaves its pane Not started')
  }

  // ── a desk card counts only shells that ended or were lost as to reopen ──
  {
    reset()
    sessions = sessions.map(x => x.id === 'sess-logs' ? { ...x, state: 'lost' } : x)
    await page.goto(`${base}/desks`)
    await page.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
    await page.goto(`${base}/desks`)
    const card = name => page.locator('.row').filter({ has: page.getByRole('link', { name, exact: true }) })
    await expect(card('prod deploy').locator('.pill')).toHaveText(['2 shells live', '1 shell to reopen'])
    // The split desk's nine-pane tab was never started: nothing there is to reopen.
    await expect(card('split desk').locator('.pill')).toHaveText(['7 shells live'])
    console.log('ok - a desk card counts only shells that ended or were lost as to reopen')
  }

  // ── a change made in another browser appears without a reload or a save ──
  {
    reset()
    await openDesk()
    await quiet(); patches = []
    await page.evaluate(() => { window.__sameDocument = true })
    const d = desks.get('desk-prod')
    desks.set(d.id, { ...d, version: d.version + 1, doc: { ...d.doc, tabs: d.doc.tabs.map(t => t.id === 'tab-logs' ? { ...t, name: 'logs (moved)' } : t) } })
    // The desk list is read every 15 seconds; it lists the newer version, and the desk is read again.
    await expect(tab('logs (moved)')).toBeVisible({ timeout: 20_000 })
    expect(await page.evaluate(() => window.__sameDocument)).toBe(true)
    expect(patches).toEqual([])
    await expect(page.getByText('This desk was changed in another window.')).toHaveCount(0)
    console.log('ok - a change made in another browser appears without a reload or a save')
  }

  // ── a save the controller refuses is not retried, and says why ──
  {
    reset()
    await openDesk()
    await quiet(); patches = []
    docRefuse.set('desk-prod', { status: 400, json: { error: "That desk can't be saved: a pane names a session twice.", code: 'desk_invalid' } })
    await tab('db').dblclick()
    await tablist.getByRole('textbox', { name: 'Tab name' }).fill('database')
    await tablist.getByRole('textbox', { name: 'Tab name' }).press('Enter')
    await expect(page.getByRole('alert')).toContainText("reet couldn't save your last change: That desk can't be saved: a pane names a session twice. Showing the desk as it is saved.")
    await expect.poll(tabNames).toEqual(['deploy', 'logs', 'db'])
    await expect(page.locator('.save')).toHaveText('Last change not saved')
    await page.waitForTimeout(2500)
    expect(patches.length).toBe(1)
    // The next change saves as usual.
    docRefuse.delete('desk-prod')
    await tab('logs').dblclick()
    await tablist.getByRole('textbox', { name: 'Tab name' }).fill('platform')
    await tablist.getByRole('textbox', { name: 'Tab name' }).press('Enter')
    await expect(page.locator('.save')).toHaveText('Saved')
    expect(desks.get('desk-prod').doc.tabs.map(t => t.name)).toEqual(['deploy', 'platform', 'db'])
    console.log('ok - a save the controller refuses is not retried, and says why')
  }

  // ── the controller's other refusals are shown in its words ──
  {
    reset()
    await page.goto(`${base}/desks`)
    await page.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
    await page.goto(`${base}/desks`)
    createDeskFail = { status: 409, json: { error: 'An account holds at most 50 desks. Remove one first.', code: 'desk_full' } }
    await page.locator('.head').getByRole('button', { name: 'New desk' }).click()
    await expect(page.getByRole('alert')).toHaveText('An account holds at most 50 desks. Remove one first.')
    await expect(page).toHaveURL(/\/desks$/)
    await page.getByRole('button', { name: 'Actions for zoomies dev' }).click()
    await page.getByRole('menuitem', { name: 'Rename' }).click()
    const rename = page.getByRole('dialog', { name: 'Rename “zoomies dev”' })
    await rename.getByLabel('Name').fill('Prod Deploy')
    await rename.getByRole('button', { name: 'Rename' }).click()
    await expect(rename.getByRole('alert')).toHaveText('Another desk already has that name.')
    await expect(rename).toBeVisible()
    expect(desks.get('desk-dev').name).toBe('zoomies dev')
    console.log("ok - the controller's other refusals are shown in its words")
  }

  // ── a save the controller adjusted is merged, not overwritten ──
  {
    reset()
    // The controller keeps the folder deploy's machine reported, newer than the one the browser sent.
    adjustDoc = doc => {
      const p = doc.tabs.find(t => t.id === 'tab-deploy')?.panes['pane-deploy']
      if (p && p.dirAt < 9e12) { p.dir = '/home/dev/PROD_reet/web'; p.dirAt = 9e12 }
      return doc
    }
    await openDesk()
    await quiet(); patches = []
    await tab('logs').dblclick()
    await tablist.getByRole('textbox', { name: 'Tab name' }).fill('platform')
    await tablist.getByRole('textbox', { name: 'Tab name' }).press('Enter')
    await expect.poll(() => patches.length).toBe(1)
    await quiet()
    await tab('db').dblclick()
    await tablist.getByRole('textbox', { name: 'Tab name' }).fill('database')
    await tablist.getByRole('textbox', { name: 'Tab name' }).press('Enter')
    await expect.poll(() => patches.length).toBe(2)
    expect(patches[1].expect).toBe(2)
    expect(patches[1].doc.tabs[0].panes['pane-deploy']).toMatchObject({ dir: '/home/dev/PROD_reet/web', dirAt: 9e12 })
    expect(patches[1].doc.tabs.map(t => t.name)).toEqual(['deploy', 'platform', 'database'])
    await quiet()
    await expect(page.getByText('This desk was changed in another window.')).toHaveCount(0)
    console.log('ok - a save the controller adjusted is merged, not overwritten')
  }

  // ── a change made just before the page goes is still saved ──
  {
    reset()
    // A page of its own that notes each request sent with keepalive (one that may finish after the page has gone).
    const kp = await context.newPage()
    kp.on('pageerror', error => errors.push(error.message))
    await kp.addInitScript(() => {
      const send = window.fetch
      window.__keepalive = []
      window.fetch = (input, init) => { if (init?.keepalive) window.__keepalive.push(`${init.method} ${String(input)}`); return send(input, init) }
    })
    await kp.route('**/api/**', api)
    await kp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
    await kp.goto(`${base}/desks/desk-prod`)
    await expect(kp.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
    await kp.waitForTimeout(700); patches = []
    await kp.locator('.bar .tabs').getByRole('tab', { name: 'db', exact: true }).focus()
    await kp.keyboard.press('F2')
    await kp.getByRole('textbox', { name: 'Tab name' }).fill('database')
    // Enter and the page going, within autosave's pause: the save is sent at once, with keepalive.
    await kp.evaluate(() => {
      document.querySelector('input[aria-label="Tab name"]').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
      window.dispatchEvent(new PageTransitionEvent('pagehide'))
    })
    await expect.poll(() => kp.evaluate(() => window.__keepalive)).toEqual(['PATCH /api/v2/desks/desk-prod'])
    await expect.poll(() => patches.length).toBe(1)
    expect(desks.get('desk-prod').doc.tabs.find(t => t.id === 'tab-db').name).toBe('database')
    await kp.close()
    console.log('ok - a change made just before the page goes is still saved')
  }
}

/** New tab and Split, what is still waiting to be saved, and the terminal's own answers. */
async function savesPart() {
  // ── A shell beside the focused pane on another machine, from the one dialog; and tab chords with no tab go to the shell ──
  {
    reset()
    const other = 'b'.repeat(agent.length)
    machines.push({ ...machines[0], agentId: other, host: 'db-prod' })
    try {
      await openDesk()
      await quiet(); patches = []
      const before = creates.length, tabsBefore = (await page.getByRole('tab').count())
      await page.getByRole('button', { name: 'New tab' }).click()
      await page.getByRole('menuitem', { name: 'New shell…' }).click()
      const dialog = page.getByRole('dialog', { name: 'New shell' })
      await expect(dialog.getByRole('radio', { name: 'In a new tab' })).toBeChecked()
      await dialog.getByLabel('Machine').selectOption({ label: 'db-prod' })
      await dialog.getByRole('radio', { name: 'Beside the focused pane' }).check()
      if (shots) await page.screenshot({ path: `${shots}/desk-new-shell-beside.png` })
      await dialog.getByRole('button', { name: 'Open pane' }).click()
      await expect(dialog).toHaveCount(0)
      await quiet()
      if (shots) await page.screenshot({ path: `${shots}/desk-two-machines.png` })
      expect(creates.length).toBe(before + 1)
      const made = creates.at(-1).deskPane, tab = lastDoc().tabs.find(t => t.panes[made])
      // On the tab that was open, beside what was there, and on the machine chosen: no tab of its own.
      expect(Object.keys(tab.panes).length).toBeGreaterThan(1)
      expect(tab.panes[made].host).toBe(other)
      expect(await page.getByRole('tab').count()).toBe(tabsBefore)
      // Alt+Shift+9 with no ninth tab is the shell's key (readline's M-(), so the desk leaves it alone; Alt+Shift+1 is taken.
      const reaches = async key => {
        await page.evaluate(() => { document.activeElement?.blur?.(); window.__desk = 'taken'; const seen = e => { if (!e.code.startsWith('Digit')) return; window.__desk = e.defaultPrevented ? 'prevented' : 'left' }; window.addEventListener('keydown', seen); setTimeout(() => window.removeEventListener('keydown', seen), 2000) })
        await page.keyboard.press(key)
        return page.evaluate(() => window.__desk)
      }
      expect(await reaches('Alt+Shift+9')).toBe('left')
      expect(await reaches('Alt+Shift+1')).toBe('taken')
    } finally { machines.pop() }
  }

  // ── New tab and Split: one start per press, the limits first, and plain sentences ──
  {
    reset()
    sessions = sessions.map(x => x.id === 'sess-deploy' ? { ...x, liveDir: '/home/dev/PROD_reet/web' } : x)
    await openDesk()
    await quiet(); patches = []
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'New shell…' }).click()
    const dialog = page.getByRole('dialog', { name: 'New shell' })
    // The folder the focused pane's shell is in now.
    await expect(dialog.getByLabel('Folder')).toHaveValue('/home/dev/PROD_reet/web')
    // The first create gets no answer it can trust: the second press asks about the same start.
    createFail.push({ status: 503, json: { error: 'terminal machine is reconnecting; retry after it reconnects' } })
    await dialog.getByRole('button', { name: 'Open tab' }).click()
    await expect(dialog.getByRole('alert')).toHaveText('studio is not reporting. Try again once it is back.')
    await dialog.getByRole('button', { name: 'Try again' }).click()
    await expect(dialog).toHaveCount(0)
    expect(creates).toHaveLength(2)
    expect(creates[1].requestId).toBe(creates[0].requestId)
    expect(creates[1].deskPane).toBe(creates[0].deskPane)
    await quiet()
    expect(Object.keys(lastDoc().tabs.at(-1).panes)).toEqual([creates[0].deskPane])
    // The next New tab is a new start.
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'New shell…' }).click()
    await dialog.getByRole('button', { name: 'Open tab' }).click()
    await expect(dialog).toHaveCount(0)
    expect(creates[2].requestId).not.toBe(creates[0].requestId)
    // A New tab that failed and was then cancelled is over: the next one is a new start too.
    createFail.push({ status: 503, json: { error: 'terminal machine is reconnecting; retry after it reconnects' } })
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'New shell…' }).click()
    await dialog.getByRole('button', { name: 'Open tab' }).click()
    await expect(dialog.getByRole('alert')).toBeVisible()
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'New shell…' }).click()
    await dialog.getByRole('button', { name: 'Open tab' }).click()
    await expect(dialog).toHaveCount(0)
    expect(creates).toHaveLength(5)
    expect(creates[4].requestId).not.toBe(creates[3].requestId)
    // At the machine's limit nothing is sent, and the dialog says so as the pane card does.
    reset()
    sessions.push(...Array.from({ length: 14 }, (_, i) => running(`sess-fill-${i}`, `fill ${i}`)))
    await openDesk()
    await page.getByRole('button', { name: 'New tab' }).click()
    await page.getByRole('menuitem', { name: 'New shell…' }).click()
    await dialog.getByRole('button', { name: 'Open tab' }).click()
    await expect(dialog.getByRole('alert')).toHaveText('studio already has 24 sessions running.')
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await openSplit()
    await attached(['sess-a', 'sess-b', 'sess-c'])
    await pane('pane-a').locator('.xterm').click()
    await page.getByRole('toolbar', { name: 'Terminal tools for alpha' }).getByRole('button', { name: 'Split right' }).click()
    await expect(page.getByRole('alert')).toContainText('studio already has 24 sessions running.')
    expect(creates).toEqual([])
    // A refusal the browser could not see coming (another window filled the machine) is said the same way.
    sessions = sessions.filter(x => !x.id.startsWith('sess-fill-'))
    await page.reload()
    await attached(['sess-a', 'sess-b', 'sess-c'])
    createFail.push({ status: 409, json: { error: 'terminal session limit reached' } })
    await pane('pane-a').locator('.xterm').click()
    await page.getByRole('toolbar', { name: 'Terminal tools for alpha' }).getByRole('button', { name: 'Split right' }).click()
    await expect(page.getByRole('alert')).toContainText('studio already has 24 sessions running.')
    await expect(page.getByRole('alert')).not.toContainText('terminal session limit reached')
    console.log('ok - New tab and Split: one start per press, the limits first, and plain sentences')
  }

  // ── nothing of a desk carries over to the next one ──
  {
    reset()
    await page.goto(`${base}/desks/desk-dev`)
    await expect(page.getByRole('heading', { name: 'zoomies dev', level: 1 })).toBeVisible()
    await page.getByRole('button', { name: 'zoomies dev, switch desk' }).click()
    await page.getByRole('menuitem', { name: 'prod deploy' }).click()
    await expect(page.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
    await page.getByRole('button', { name: 'Actions for reet' }).click()
    await page.getByRole('menuitem', { name: 'Close' }).click()
    await expect(page.getByRole('dialog', { name: 'Close “reet”?' })).toBeVisible()
    // Back while the dialog is open: the dialog goes with its desk, and nothing is ended.
    await page.goBack()
    await expect(page.getByRole('heading', { name: 'zoomies dev', level: 1 })).toBeVisible()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await quiet()
    expect(ends).toEqual([])
    console.log('ok - nothing of a desk carries over to the next one')
  }

  // ── a desk that could not be read offers Try again, and comes in once it can be ──
  {
    reset()
    deskReadFail = true
    await page.goto(`${base}/desks/desk-prod`)
    await expect(page.getByRole('alert')).toHaveText('This desk could not be read just now. Try again in a moment.')
    deskReadFail = false
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
    // A later read that works (the page coming back into view) clears the failure too.
    deskReadFail = true
    await page.reload()
    await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
    deskReadFail = false
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await expect(page.getByRole('heading', { name: 'prod deploy', level: 1 })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Try again' })).toHaveCount(0)
    console.log('ok - a desk that could not be read offers Try again, and comes in once it can be')
  }

  // ── a change still waiting when the desk is left is retried until it is saved ──
  {
    reset()
    await openDesk()
    await quiet(); patched = []
    patchFail.add('desk-prod')
    await tab('db').focus()
    await page.keyboard.press('F2')
    await tablist.getByRole('textbox', { name: 'Tab name' }).fill('database')
    await tablist.getByRole('textbox', { name: 'Tab name' }).press('Enter')
    await page.getByRole('button', { name: 'prod deploy, switch desk' }).click()
    await page.getByRole('menu', { name: 'Switch desk' }).getByRole('menuitem', { name: 'zoomies dev' }).click()
    await expect(page.getByRole('heading', { name: 'zoomies dev', level: 1 })).toBeVisible()
    await expect.poll(() => patched.length).toBe(1)
    patchFail.delete('desk-prod')
    await expect.poll(() => desks.get('desk-prod').doc.tabs.find(t => t.id === 'tab-db').name, { timeout: 10_000 }).toBe('database')
    expect(patched).toEqual(['desk-prod', 'desk-prod'])
    console.log('ok - a change still waiting when the desk is left is retried until it is saved')
  }

  // ── small things: one instruction on a pane open elsewhere, Zoom focuses its pane, Type in all says why it is off ──
  {
    resetStates()
    await openStates()
    await expect(pane('pane-elsewhere')).toHaveAttribute('data-state', 'elsewhere')
    await expect(pane('pane-elsewhere')).toContainText('This terminal is open in another window.')
    await expect(pane('pane-elsewhere')).not.toContainText('Choose Continue here')
    reset()
    await openSplit()
    await attached(['sess-a', 'sess-b', 'sess-c'])
    await page.getByRole('button', { name: 'Actions for beta' }).click()
    await page.getByRole('menuitem', { name: 'Zoom' }).click()
    await expect(pane('pane-a')).toBeHidden()
    await expect(page.getByRole('toolbar', { name: 'Terminal tools for beta' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Type in all panes' })).toBeDisabled()
    await expect(page.getByRole('button', { name: 'Type in all panes' })).toHaveAccessibleDescription('Needs two or more live panes on this tab.')
    console.log('ok - one instruction on a pane open elsewhere, Zoom focuses its pane, Type in all says why it is off')
  }

  // ── the terminal's own answers to a program's queries reach only its own shell ──
  {
    reset()
    await openThree()
    await typeInAll()
    await expect(pane('pane-a').locator('textarea')).toBeFocused()
    // A program in the focused pane asks for the device attributes and the cursor position; xterm answers each itself.
    sockets.get('sess-a').socket.send(Buffer.from('\x1b[c'))
    sockets.get('sess-a').socket.send(Buffer.from('\x1b[6n'))
    await expect.poll(() => sent('sess-a')).toMatch(/\x1b\[\?[\d;]*c/)
    await expect.poll(() => sent('sess-a')).toMatch(/\x1b\[\d+;\d+R/)
    await quiet()
    expect(sent('sess-b')).toBe('')
    expect(sent('sess-c')).toBe('')
    // The mode is still on, and typing still reaches every pane.
    await expect(stripe()).toBeVisible()
    await page.keyboard.type('k')
    for (const x of ['b', 'c']) await expect.poll(() => sent(`sess-${x}`)).toBe('k')
    console.log("ok - the terminal's own answers to a program's queries reach only its own shell")
  }

  // ── a paste held for review before the mode was on stays in its own pane ──
  {
    reset()
    bracketed.add('sess-b'); bracketed.add('sess-c')
    await openThree()
    await typeInAll()
    await allButton().click()
    await expect(stripe()).toHaveCount(0)
    // alpha takes a paste line by line, so it asks first; beta and gamma would take the block as one.
    await pane('pane-a').locator('textarea').evaluate(el => {
      const data = new DataTransfer(); data.setData('text/plain', 'one\ntwo')
      el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
    })
    const review = page.getByRole('dialog', { name: 'Paste into the remote shell?' })
    await expect(review).toBeVisible()
    // While it asks, the mode is turned on (asked once already in this page, so it turns on at once).
    await page.evaluate(() => document.querySelector('button.all').click())
    await expect(stripe()).toBeVisible()
    await review.getByRole('button', { name: 'Paste text' }).click()
    await expect.poll(() => sent('sess-a')).toBe('one\rtwo')
    await quiet()
    expect(sent('sess-b')).toBe('')
    expect(sent('sess-c')).toBe('')
    await expect(stripe()).toBeVisible()
    console.log('ok - a paste held for review before the mode was on stays in its own pane')
  }

  // ── input from a pane that is not the focused one is not sent on ──
  {
    reset()
    await openThree()
    await typeInAll()
    await expect(pane('pane-a').locator('textarea')).toBeFocused()
    // A paste lands in beta without beta taking the focus: it goes into beta's own shell only.
    await pane('pane-b').locator('textarea').evaluate(el => {
      const data = new DataTransfer(); data.setData('text/plain', 'echo beta')
      el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
    })
    await expect.poll(() => sent('sess-b')).toBe('echo beta')
    await quiet()
    expect(sent('sess-a')).toBe('')
    expect(sent('sess-c')).toBe('')
    await expect(stripe()).toBeVisible()
    console.log('ok - input from a pane that is not the focused one is not sent on')
  }

  // ── a lower pane's menu stays inside the viewport, and scrolls when the window is shorter than it ──
  {
    reset()
    desks.get('desk-split').doc.tabs[0].root = { split: 'down', ratio: 0.65, a: leaf('pane-a'), b: leaf('pane-b') }
    await openSplit()
    await pane('pane-b').getByRole('button', { name: 'Actions for beta' }).click()
    const menu = page.getByRole('menu', { name: 'Actions for beta' })
    await expect(menu).toBeVisible()
    await expect.poll(() => menu.evaluate(el => {
      const r = el.getBoundingClientRect()
      return r.top >= 8 && r.bottom <= innerHeight - 8
    })).toBe(true)
    await expect(menu.getByRole('menuitem', { name: 'Close' })).toBeInViewport()
    await expect(menu.getByRole('menuitemradio', { name: 'No colour' })).toBeInViewport()
    await page.setViewportSize({ width: 1360, height: 180 })
    await expect.poll(() => menu.evaluate(el => {
      const r = el.getBoundingClientRect()
      return r.top >= 8 && r.bottom <= innerHeight - 8 && el.scrollHeight > el.clientHeight
    })).toBe(true)
    await menu.getByRole('menuitem', { name: 'Close' }).scrollIntoViewIfNeeded()
    await expect(menu.getByRole('menuitem', { name: 'Close' })).toBeInViewport()
    await page.setViewportSize({ width: 1360, height: 860 })
    await page.keyboard.press('Escape')
    // The focus's save lands on this desk, not on the fresh one the next part opens.
    await quiet()
    console.log('ok - a lower pane menu stays inside the viewport and scrolls when the window is shorter')
  }
}

/** The look, in both themes and on a phone, when pictures are asked for. */
async function looksPart() {
  // ── the look, in both themes and on a phone ──
  if (shots) {
    // Three states side by side (lost, folder gone, an ended agent) at 1440 px in both themes, and one card on a phone.
    for (const theme of ['light', 'dark']) {
      resetStates()
      profileTheme = theme
      const d = desks.get('desk-states'), t = d.doc.tabs[0]
      t.root = sideOf(['pane-lost', 'pane-folder', 'pane-agent'])
      const wide = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2, colorScheme: theme })
      const wp = await wide.newPage()
      wp.on('pageerror', error => errors.push(error.message))
      await wp.route('**/api/**', api)
      await wp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
      await wp.goto(`${base}/desks/desk-states`)
      await wp.locator('.desk-pane[data-pane="pane-folder"]').getByRole('button', { name: 'Reopen in ~/old' }).click()
      await expect(wp.locator('.desk-pane[data-pane="pane-folder"]')).toHaveAttribute('data-state', 'folderGone')
      await wp.locator('.desk-pane[data-pane="pane-lost"] .more').focus()
      await expect(wp.locator('.save')).toHaveText('Saved')
      await wp.screenshot({ path: `${shots}/desk-pane-states-${theme}.png` })
      await wide.close()
    }
    profileTheme = 'light'
    {
      resetStates()
      const pc = await browser.newContext({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true, colorScheme: 'dark' })
      const pp = await pc.newPage()
      pp.on('pageerror', error => errors.push(error.message))
      await pp.route('**/api/**', api)
      await pp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
      await pp.goto(`${base}/desks/desk-states`)
      const reopenButton = pp.locator('.desk-pane[data-pane="pane-lost"]').getByRole('button', { name: 'Reopen in ~/PROD_reet' })
      await expect(reopenButton).toBeVisible()
      expect((await reopenButton.boundingBox()).height).toBeGreaterThanOrEqual(44)
      expect(await pp.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
      await pp.screenshot({ path: `${shots}/desk-pane-states-phone.png` })
      await pc.close()
    }
    // Three panes receiving Type in all panes at 1440 px, light and dark at twice the pixels.
    for (const theme of ['light', 'dark']) {
      reset()
      profileTheme = theme
      desks.get('desk-split').doc.active = 'tab-three'
      const wide = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2, colorScheme: theme })
      const wp = await wide.newPage()
      wp.on('pageerror', error => errors.push(error.message))
      await wp.route('**/api/**', api)
      await wp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
      await wp.goto(`${base}/desks/desk-split`)
      await expect(wp.locator('.desk-pane .xterm-screen')).toHaveCount(3)
      await expect(wp.getByRole('button', { name: 'Type in all panes' })).toBeEnabled()
      await wp.getByRole('button', { name: 'Type in all panes' }).click()
      await wp.getByRole('button', { name: 'Type in all 3' }).click()
      await expect(wp.locator('.stripe')).toBeVisible()
      await wp.keyboard.type('uptime')
      await wp.waitForTimeout(600)
      await wp.screenshot({ path: `${shots}/desk-type-in-all-${theme}.png` })
      await wide.close()
    }
    profileTheme = 'light'
    // A 2 + 1 tab and a grid of four at 1440 px, light and dark; the dark 2 + 1 again at twice the pixels.
    reset()
    const wide = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2 })
    const wp = await wide.newPage()
    await wp.route('**/api/**', api)
    await wp.routeWebSocket('**/api/v2/terminal/socket', socketStub)
    for (const theme of ['light', 'dark']) {
      await wp.emulateMedia({ colorScheme: theme })
      profileTheme = theme
      for (const [tabId, name] of [['tab-three', '2plus1'], ['tab-four', 'grid4']]) {
        desks.get('desk-split').doc.active = tabId
        if (tabId === 'tab-four') desks.get('desk-split').doc.tabs[1].root = { split: 'right', ratio: 0.5, a: { split: 'down', ratio: 0.5, a: leaf('pane-d1'), b: leaf('pane-d2') }, b: { split: 'down', ratio: 0.5, a: leaf('pane-d3'), b: leaf('pane-d4') } }
        // A window keeps its own tab for a desk; each shot opens the desk as a new window would.
        await wp.evaluate(() => { try { sessionStorage.clear() } catch { /* no page yet */ } })
        await wp.goto(`${base}/desks/desk-split`)
        await wp.evaluate(t => document.documentElement.setAttribute('data-theme', t), theme)
        await expect(wp.locator('.desk-pane .xterm-screen')).toHaveCount(tabId === 'tab-three' ? 3 : 4)
        await wp.waitForTimeout(800)
        await wp.screenshot({ path: `${shots}/desk-${name}-${theme}.png` })
      }
    }
    await wide.close()
    profileTheme = 'light'
    reset()
    await openDesk()
    await page.screenshot({ path: `${shots}/desk-light.png` })
    await page.emulateMedia({ colorScheme: 'dark' })
    await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'dark'))
    await page.screenshot({ path: `${shots}/desk-dark.png` })
    await page.goto(`${base}/desks`)
    await page.evaluate(() => localStorage.removeItem('reet.desks.last.1'))
    await page.goto(`${base}/desks`)
    await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'dark'))
    await expect(page.getByRole('link', { name: 'prod deploy' })).toBeVisible()
    await page.screenshot({ path: `${shots}/desks-list-dark.png` })
    await page.setViewportSize({ width: 390, height: 780 })
    await page.screenshot({ path: `${shots}/desks-list-phone.png` })
    await openDesk()
    await page.screenshot({ path: `${shots}/desk-phone-dark.png` })
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  }
}

// Every part, in the suites that CI runs side by side. desks-<suite>.e2e.mjs runs one of them, and REET_DESKS_ONLY a suite or a
// single part by name. With neither, everything runs. A new part goes into a suite here, or nothing runs it.
const suites = {
  tabs: { tabs: tabsPart, splits: splitsPart },
  panes: { states: statesPart, typing: typingPart, sessions: sessionsPart },
  starts: { 'agent-starts': startsPart, machines: machinesPart },
  bars: { 'terminal-targets': terminalTargetsPart, saves: savesPart, row: rowPart, panel: panelPart, 'command-bar': commandBarPart, 'gaffer-inline': gafferDraftPart, 'pane-log': paneLogPart, seen: seenPart, looks: looksPart },
}
const parts = Object.assign({}, ...Object.values(suites)), only = process.env.REET_DESKS_ONLY
const chosen = !only ? parts : suites[only] ?? (parts[only] && { [only]: parts[only] })
if (!chosen) throw new Error(`REET_DESKS_ONLY=${only} is neither a suite (${Object.keys(suites).join(', ')}) nor a part (${Object.keys(parts).join(', ')})`)

try {
  for (const part of Object.values(chosen)) {
    await part()
    // A part opens fresh desks: the page of the one before must not go on saving to them, nor its
    // window's tab be kept, which only a page of the site can forget.
    await newWindow()
    await page.goto('about:blank')
  }
  expect(errors).toEqual([])
  console.log(`Desks passed: ${Object.keys(chosen).join(', ')}.`)
} catch (error) {
  console.error('Browser errors:', errors)
  if (shots) { await mkdir(shots, { recursive: true }); await page.screenshot({ path: `${shots}/desks-failure.png`, fullPage: true }) }
  throw error
} finally { await browser.close() }

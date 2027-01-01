// The Sessions page (/sessions): every session across machines, grouped by Project, Machine or State as on Home, with search,
// filters, the actions menu, and the projects below. Synthetic API answers; nothing is started or ended on a machine.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { openWorkspace } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})
// REET_E2E_ONLY=<section> runs one section; REET_E2E_FROM=<section> resumes from a known failing section.
const only = process.env.REET_E2E_ONLY
const from = process.env.REET_E2E_FROM
let reached = !from
const run = name => { if (name === from) reached = true; return reached && (!only || only === name) }
const shots = process.env.REET_UI_SCREENSHOTS

const MIN = 60_000, HOUR = 60 * MIN
const report = cpu => ({cpuPercent:{value:cpu},memory:{totalBytes:{value:4},availableBytes:{value:2}},disk:{totalBytes:{value:4},availableBytes:{value:2}},hostUptimeSeconds:{value:1},scope:'host'})
const caps = os => ({protocolVersion:1,os,osUser:'dev',terminalEnabled:true,terminalControl:true,healthEnabled:true,readiness:'ready',launch:true,tools:['claude','codex'],worktree:true,browse:true,branches:true,agentsV2:true})
// studio and server report now; desk does not.
const health = () => ({serverNow:Date.now(),machines:[
 {agentId:'a1',host:'studio',state:'connected',capabilities:{...caps('linux'),vmHost:{maxVMs:3,cpus:2,memoryMiB:4096,diskGiB:20,running:2}},connection:{connected:true,reportFresh:true,reportAt:Date.now(),missedProbes:0,reconnects:0,path:'direct',report:report(38)}},
 {agentId:'a2',host:'server',state:'connected',capabilities:caps('linux'),connection:{connected:true,reportFresh:true,reportAt:Date.now(),missedProbes:0,reconnects:0,path:'direct',report:report(12)}},
 {agentId:'a3',host:'desk',state:'unreachable',capabilities:caps('darwin'),connection:{connected:false,reportFresh:false,missedProbes:4,reconnects:2,path:'direct'}},
]})
const tmachines = [
 {agentId:'a1',host:'studio',ready:true,serverEnabled:true,capabilities:caps('linux')},
 {agentId:'a2',host:'server',ready:true,serverEnabled:true,capabilities:caps('linux')},
 {agentId:'a3',host:'desk',ready:false,serverEnabled:true,capabilities:caps('darwin')},
]
const project = (id, name, host, machine, colour, position) => ({id,host,machine,dir:`/home/dev/${name}`,name,isRepo:true,baseBranch:'main',worktreeDefault:'inherit',colour,defaultTool:'',defaultModel:'',hasStarterPrompt:false,note:'',position,createdAt:1,updatedAt:1,version:1})
const projects = () => [project('p1','reet','a1','studio','green',0), project('p2','site','a2','server','blue',1), project('p3','notes','a3','desk','',2)]
const session = (id, agentId, title, ago, over={}) => ({id,agentId,title,state:'running',createdAt:Date.now()-2*HOUR,updatedAt:Date.now()-ago,exitCode:null,...over})
// Shaped like the mock-up's Sessions screen: reet on studio with three, site on server with one, and a session on desk.
const sessions = () => [
 session('s1','a1','Refactor the store layer',12*MIN,{tool:'claude',model:'sonnet',projectId:'p1',worktreePath:'/home/dev/.reet/worktrees/reet/reet/a1b2c3d4e5f60718',worktreeRepo:'reet',worktreeBranch:'reet/reet-a1b2c3d4e5f60718'}),
 session('s2','a1','Add browse-v1 protocol',2*MIN,{tool:'claude',model:'sonnet',projectId:'p1',worktreePath:'/home/dev/.reet/worktrees/reet/reet/0f1e2d3c4b5a6978',worktreeRepo:'reet',worktreeBranch:'reet/reet-0f1e2d3c4b5a6978'}),
 session('s3','a1','Docs pass',HOUR,{tool:'codex',projectId:'p1',state:'exited',exitCode:0}),
 session('s4','a2','Speed up the runner pool',34*MIN,{tool:'claude',projectId:'p2',yolo:true}),
 session('s5','a3','Review code',9*MIN,{tool:'codex',projectId:'p3'}),
 session('s6','a1','Shell',3*HOUR,{state:'ended',worktreePath:'/home/dev/.reet/worktrees/reet/reet/1122334455667788',worktreeRepo:'reet',worktreeBranch:'reet/reet-1122334455667788'}),
]

// OpenCode on studio, for Gaffer | OpenCode TUI switch: one started in the OpenCode TUI (no OpenCode session id), one
// reet started as a chat and moved to the OpenCode TUI, and a live chat. studio has negotiated session-mode-v1.
const opencodeSessions = () => [
 session('s7','a1','OpenCode in its own TUI',4*MIN,{tool:'opencode',dir:'/home/dev/reet'}),
 session('s8','a1','Chat moved to the OpenCode TUI',5*MIN,{tool:'opencode',dir:'/home/dev/reet',acpSessionId:'ses_moved00000000000000000001'}),
 session('s9','a1','Chat about the store',6*MIN,{tool:'opencode',dir:'/home/dev/reet',structured:true,acpSessionId:'ses_chat000000000000000000001'}),
]
const switchMachines = () => tmachines.map(m => m.agentId === 'a1' ? {...m, capabilities:{...m.capabilities, tools:['claude','codex','opencode'], acp:true, acpHistory:true, acpApproval:true, sessionMode:true}} : m)
// The skills line's record: studio's one target was last checked three minutes ago and found nothing to change.
const sync = () => ({environments:[],machines:[],agents:[{id:'a1',host:'studio',version:'test',lastSeen:Date.now(),paused:false,autoUpdate:false}],
 targets:[{target:{id:'t1',host:'studio'},revision:'r1',sourceId:'',sourceName:'',desired:[],missing:[],extra:[],updatedAt:1}],
 jobs:[{id:'j1',agentId:'a1',targetId:'t1',kind:'apply',status:'succeeded',revision:'r1',hash:'',plan:{actions:[]},message:'',createdAt:1,updatedAt:Date.now()-3*MIN}],runs:[],updateJobs:[]})
// What the worktree status read answers: 23 uncommitted changes, the paths the machine listed.
const changedPaths = Array.from({length:23}, (_, i) => i < 3 ? ['internal/terminalproto/browse.go','internal/terminalhost/browse.go','docs/terminal-launch.md'][i] : `web/src/file${i}.ts`)

async function open(options={}) {
 const box = {sessions:options.sessions ?? sessions(), projects:options.projects ?? projects(), fail:false, writes:[], commands:[], hold:null, status:[], sockets:[], lists:0, creates:[], starting:null, refuse:null, elsewhere:new Set(),
  desks:options.desks ?? [], desksFail:!!options.desksFail}
 const routes = {
  '/api/v2/sync/skills': {active:1,activity:[],work:{},machines:[{agentId:'a1',host:'studio',state:'ok',lastSeen:Date.now()-3*MIN,failed:[],waiting:[]}]},
  '/api/v2/desks': () => box.desksFail ? {status:503,json:{error:'unavailable'}} : {desks:box.desks},
  '/api/v2/gaffer/outcomes': () => ({outcomes: options.outcomes ?? []}),
  '/api/v2/machines/health': () => box.fail ? {status:500,json:{error:'down'}} : health(),
  '/api/v2/terminal/machines': () => box.fail ? {status:500,json:{error:'down'}} : {machines:options.machines ?? tmachines},
  '/api/v2/terminal/sessions': async request => {
   // A shell asked for: refused as `box.refuse` says, held while `box.starting` is unsettled, else it joins the list.
   if (request.method() === 'POST') {
    const body = request.postDataJSON()
    box.creates.push(body)
    if (box.starting) await box.starting
    const refused = box.refuse?.(body)
    if (refused) return refused
    const made = session(`made${box.creates.length}`, body.agentId, body.title, 0, {createdAt:Date.now(),updatedAt:Date.now(),...(body.dir ? {dir:body.dir} : {})})
    box.sessions = [made, ...box.sessions]
    return made
   }
   box.lists++; if (box.hold) await box.hold; return box.fail ? {status:500,json:{error:'down'}} : {sessions:box.sessions} },
  '/api/v2/terminal/commands': request => {
   if (request.method() === 'GET') return {commands:box.commands}
   const item = {...request.postDataJSON(), id:`c${box.commands.length + 1}`, revision:1}
   box.commands.push(item)
   return item
  },
  '/api/v2/folder-projects': () => box.fail ? {status:500,json:{error:'down'}} : {projects:box.projects,savedWaiting:0},
  '/api/v2/projects': {projects:[]},
  '/api/v2/terminal/status': {configured:true,available:true,reason:''},
  '/api/v2/terminal/worktrees/status': request => { box.status.push(request.postDataJSON()); return {path:'/home/dev/.reet/worktrees/reet/reet/0f1e2d3c4b5a6978',branch:'reet/reet-0f1e2d3c4b5a6978',changed:options.changed ?? changedPaths.length,unpushed:0,paths:changedPaths.slice(0, options.changed ?? changedPaths.length),unreferenced:0,hidden:0,nested:false,incomplete:false} },
 }
 // The wide fixture keeps room for the docked details panel and Gaffer's saved
 // corner. Explicit tablet/phone widths below still exercise the drawer layout.
 const opened = await openWorkspace(browser, {width:options.width ?? 1536, height:options.height ?? 900, touch:options.touch, sessionFocus:options.sessionFocus === 'default' ? undefined : options.sessionFocus ?? (options.touch ? false : undefined), theme:options.theme ?? 'light', scale:options.scale, routes, sync:options.sync ?? sync()})
 // These legacy context tests explicitly keep Details open; the unset default
 // and saved-preference behavior are exercised by calm-session.e2e.mjs.
 await opened.page.addInitScript(() => {
  if (location.search.includes('session=')) localStorage.setItem('reet-terminal-layout:1:context', JSON.stringify({open:true,width:320}))
 })
 // An open session's terminal: a ticket, then a socket that says it is ready.
 await opened.context.routeWebSocket('**/api/v2/terminal/socket', socket => {
  box.sockets.push(socket)
  socket.sizes = []
  socket.typed = ''
  socket.onMessage(message => {
   if (typeof message !== 'string') { socket.typed += Buffer.from(message).toString(); return }
   const {ticket, type, cols, rows} = JSON.parse(message)
   if (type === 'resize') socket.sizes.push(`${cols}x${rows}`)
   if (ticket) { socket.session = ticket.replace('sessions-fixture-', ''); socket.send('{"type":"ready"}'); socket.send(Buffer.from('ready> ')) }
  })
 })
 // A Gaffer chat's stream: window.__chatStream.emit(type, data) plays the controller's events into the open chat. With
 // chatHold the stream stays connecting until window.__chatStream.start(...events) opens it and replays those events.
 if (options.chat) await opened.page.addInitScript(hold => {
  class FakeEventSource {
   constructor(url) { this.url = url; this.listeners = {}; window.__chatStream = this; if (!hold) setTimeout(() => this.start(), 0) }
   start(...events) { this.onopen?.({}); this.emit('reset', {truncated:false}); for (const event of events) this.emit('chat', event) }
   addEventListener(type, fn) { (this.listeners[type] ??= []).push(fn) }
   close() { if (window.__chatStream === this) window.__chatStream = null }
   emit(type, data) { for (const fn of this.listeners[type] ?? []) fn({data:JSON.stringify(data)}) }
  }
  window.EventSource = FakeEventSource
 }, !!options.chatHold)
 // The sessions panel's saved colours, as the workspace keeps them in this browser.
 // These checks were written against the machine grouping; Project is the default now, so the panel is seeded with Machine.
 if (!options.defaultGroup) await opened.page.addInitScript(colors => localStorage.setItem('reet-terminal-layout:1:sessions', JSON.stringify({group:'machine',...(colors?{colors}:{})})), options.colours)
 else if (options.colours) await opened.page.addInitScript(colors => localStorage.setItem('reet-terminal-layout:1:sessions', JSON.stringify({colors})), options.colours)
 // A session's own writes: rename (PATCH), end and remove from history (POST).
 await opened.page.route('**/api/v2/terminal/sessions/*', async route => {
  const request = route.request(), id = decodeURIComponent(new URL(request.url()).pathname.split('/').pop())
  box.writes.push({kind:'rename',id,body:request.postDataJSON()})
  const s = box.sessions.find(x => x.id === id)
  if (s) s.title = request.postDataJSON().title
  return route.fulfill({json:s ?? {}})
 })
 await opened.page.route('**/api/v2/terminal/sessions/*/*', async route => {
  const request = route.request(), parts = new URL(request.url()).pathname.split('/'), id = decodeURIComponent(parts.at(-2)), kind = parts.at(-1)
  if (kind === 'attachments') {
   if (box.elsewhere.has(id) && !request.postDataJSON().takeover) return route.fulfill({status:409, json:{error:'attached elsewhere'}})
   box.elsewhere.delete(id)
   return route.fulfill({json:{ticket:`sessions-fixture-${id}`}})
  }
  box.writes.push({kind,id,body:request.postDataJSON()})
  // A switch between Gaffer and the OpenCode TUI: the test's own answer (box.mode), else done (204) and the row follows.
  if (kind === 'mode') {
   const answer = box.mode ? await box.mode(request.postDataJSON(), s => box.sessions.find(x => x.id === id)) : null
   if (answer) return route.fulfill(answer)
   const s = box.sessions.find(x => x.id === id)
   if (s) s.structured = request.postDataJSON().mode === 'chat'
   return route.fulfill({status:204, body:''})
  }
  const s = box.sessions.find(x => x.id === id)
  if (kind === 'end' && s) s.state = 'end_requested'
  if (kind === 'archive') box.sessions = box.sessions.filter(x => x.id !== id)
  return route.fulfill({json:{}})
 })
 return {...opened, box}
}
const rows = page => page.locator('main .session-row')
const filters = page => page.locator('main .filters-panel')
const titles = async page => (await rows(page).locator('.title').allInnerTexts()).map(t => t.trim())
const noSideScroll = page => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)

try {
 // The page itself: the heading, Group by shared with Home, the groups as the mock-up draws them, and the projects below.
 if (run('page')) {
  const {context,page,errors,state} = await open({defaultGroup:true})
  await page.goto(`${base}/sessions?view=list`)
  await expect(page.getByRole('heading',{name:'Sessions',level:1})).toBeVisible()
  expect(await page.title()).toBe('Sessions · reet.sh')
  await expect(page.getByRole('navigation',{name:'Main navigation'}).getByRole('link',{name:'Sessions',exact:true})).toHaveAttribute('aria-current','page')
  // New goes to Home with the launch prompt focused, as the session screen's +.
  await expect(page.locator('main').getByRole('link',{name:'New session',exact:true})).toHaveAttribute('href','/#launch')
  const group = page.getByRole('radiogroup',{name:'Group by'})
  await expect(group.getByRole('radio',{name:'Project'})).toBeChecked()
  // Home's grouping: projects by name, then the rest under their machine.
  await expect(page.locator('main .group h2 .name')).toHaveText(['notes','reet','site','Other on studio'])
  await expect(page.locator('main .group').nth(1).locator('.machine-pill')).toHaveText('studio')
  expect(await titles(page)).toEqual(['Review code','Add browse-v1 protocol','Refactor the store layer','Docs pass','Speed up the runner pool','Shell'])
  // A row: state in words as well as colour, agent · model · branch, badges, the age, and its link.
  const first = rows(page).nth(1)
  await expect(first.locator('.word')).toHaveText('Running')
  await expect(first.locator('.meta')).toHaveText('Claude Code · sonnet · reet/reet-0f1e2d3c4b5a6978')
  await expect(first.locator('.badge:not(.colour-name)')).toHaveText(['worktree'])
  await expect(first.locator('a.open')).toHaveAttribute('href','/sessions?agent=a1&session=s2')
  await expect(rows(page).filter({hasText:'Speed up the runner pool'}).locator('.badge:not(.colour-name)')).toHaveText(['YOLO'])
  // Group by Machine, then State; the choice is Home's.
  await group.getByText('Machine',{exact:true}).click()
  await expect(page.locator('main .group h2 .name')).toHaveText(['studio','server','desk'])
  expect(await page.evaluate(() => localStorage.getItem('reet.home.groupBy.1'))).toBe('machine')
  await group.getByText('State',{exact:true}).click()
  await expect(page.locator('main .group h2 .name')).toHaveText(['Running','Exited','Ended'])
  // Projects · N, with Add a project and a card per project that opens it on Home.
  await expect(page.getByText('Projects · 3',{exact:true})).toBeVisible()
  await expect(page.getByRole('button',{name:'Add a project'})).toBeVisible()
  // The project cards fold away under the sessions and open with the heading.
  const fold = page.getByRole('button',{name:'Projects · 3'})
  await expect(fold).toHaveAttribute('aria-expanded','false')
  await expect(page.getByRole('link',{name:/^reet,/})).toHaveCount(0)
  await fold.click()
  await expect(fold).toHaveAttribute('aria-expanded','true')
  await expect(page.getByRole('link',{name:/^reet,/})).toHaveAttribute('href','/?project=p1')
  await page.getByRole('button',{name:'Add a project'}).click()
  await expect(page.getByRole('dialog',{name:/Add a project/})).toBeVisible()
  await page.keyboard.press('Escape')
  // Nothing about the sessions or projects goes into browser storage: only the Group by choice, the theme and the
  // Factory-finished read state (empty here, as no pipeline has finished).
  const stored = await page.evaluate(() => Object.keys(localStorage))
  expect(stored.filter(k => !k.startsWith('reet.home.groupBy.') && !k.startsWith('reet.factory.finished.') && k !== 'reet-theme')).toEqual([])
  expect(errors).toEqual([])
  // Every read the page makes is answered (the Add project dialog's folder listing is its own test's).
  expect(state.unexpected.filter(p => !p.endsWith('/browse'))).toEqual([])
  await context.close()
 }

 // A session on a desk belongs to the desk: it leaves this page, as it leaves Home's lists, whatever its state (one that needs
 // the person too). The listing marks it, so a desk read that fails cannot let it back in.
 if (run('desk sessions')) {
  const now = Date.now()
  const waiting = session('d1','a1','Desk deploy check',MIN,{tool:'claude',projectId:'p1',onDesk:true,attention:'waiting',attentionSource:'chat',changedSinceSeen:true,bellAt:now-5*MIN,pendingPermission:{permissionId:'perm-desk0000001',title:'Run a command',command:'make deploy',path:'',truncated:false,queued:0}})
  const idle = session('d2','a1','Desk idle shell',2*MIN,{tool:'',projectId:'p1',onDesk:true,attention:'working'})
  const done = session('d3','a2','Desk finished run',3*MIN,{tool:'codex',projectId:'p2',onDesk:true,state:'exited',exitCode:0,attention:'finished',attentionSource:'terminal',changedSinceSeen:true})
  const plain = session('s1','a1','Keep me',4*MIN,{tool:'claude',projectId:'p1'})
  const desk = {id:'desk1',name:'Front',colour:'',template:false,position:0,version:2,tabs:1,panes:3,sessions:['d1','d2','d3'],hosts:['a1','a2']}
  let {context,page,errors} = await open({sessions:[waiting,idle,done,plain],desks:[desk]})
  await page.goto(`${base}/sessions?view=list`)
  // Not even the one that needs the person is listed: the desk is where all three are seen.
  await expect.poll(() => titles(page)).toEqual(['Keep me'])
  await expect(page.getByRole('link',{name:/^On the desk/})).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
  // A quiet desk session that starts needing the person stays off the page on the next read.
  let opened = await open({sessions:[idle,plain],desks:[desk]})
  ;({context,page,errors} = opened)
  await page.goto(`${base}/sessions?view=list`)
  await expect.poll(() => titles(page)).toEqual(['Keep me'])
  const read = opened.box.lists
  opened.box.sessions = opened.box.sessions.map(s => s.id === 'd2'
    ? {...s, attention:'waiting', attentionSource:'chat', changedSinceSeen:true, bellAt:Date.now(), pendingPermission:{permissionId:'perm-desk0000002',title:'Run a command',command:'make deploy',path:'',truncated:false,queued:0}}
    : s)
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await expect.poll(() => opened.box.lists).toBeGreaterThan(read)
  await expect.poll(() => titles(page)).toEqual(['Keep me'])
  expect(errors).toEqual([])
  await context.close()
  // A desk read that fails is not a problem line: the marks still keep desk sessions out, and every other session shows.
  ;({context,page,errors} = await open({sessions:[waiting,idle,done,plain],desks:[desk],desksFail:true}))
  await page.goto(`${base}/sessions?view=list`)
  await expect.poll(() => titles(page)).toEqual(['Keep me'])
  await expect(page.getByText("Couldn't read your sessions just now.",{exact:true})).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
 }

 // The Factory's finished stages leave this page, the workspace list and Home; the stage in hand stays.
 if (run('finished Factory stages')) {
  const live = session('factory-live00000001','a1','Ship the API · code',3*MIN,{tool:'opencode',projectId:'p1'})
  const plan = session('factory-plane00000001','a1','Ship the API · plan',40*MIN,{tool:'opencode',projectId:'p1',state:'ended'})
  const docs = session('factory-done000000001','a1','Ship the docs',50*MIN,{tool:'opencode',projectId:'p1',state:'ended'})
  const plain = session('factory-plain00000001','a1','Unrelated tidy-up',8*MIN,{tool:'claude',projectId:'p1',drivenBy:'Day agent',drivenByClient:'codex 0.9'})
  const outcomes = [{id:'f'.repeat(32),revision:1,controllerId:7,controllerName:'Night agent',controllerClient:'claude-code 2.1',objective:'Ship the API.',state:'settled',note:'',agentId:'a1',projectId:'p1',projectName:'reet',dir:'/home/dev/reet',tool:'opencode',providerId:'',maxReviews:12,hours:24,createdAt:1,updatedAt:1,sessions:[
   {key:'a',title:'API',prompt:'p',state:'following',sessionId:live.id,stage:1,stages:[{kind:'plan',tool:'opencode',state:'done',sessionId:plan.id},{kind:'code',tool:'opencode',state:'running',sessionId:live.id},{kind:'review',tool:'opencode',state:'pending'}]},
   {key:'b',title:'Docs',prompt:'p',state:'done',sessionId:docs.id,stage:0,stages:[{kind:'code',tool:'opencode',state:'done',sessionId:docs.id}]},
  ]}]
  const {context,page,errors} = await open({sessions:[...sessions(),live,plan,docs,plain],outcomes})
  const stays = where => Promise.all(['Ship the API · code','Unrelated tidy-up'].map(title => expect(where.getByText(title,{exact:false})).toBeVisible()))
  const leaves = where => Promise.all(['Ship the API · plan','Ship the docs'].map(title => expect(where.getByText(title,{exact:false})).toHaveCount(0)))
  try {
   // The Sessions page lists the stage in hand and the plain session, not the earlier stage or the finished pipeline.
   await page.goto(`${base}/sessions?view=list`)
   await expect(rows(page)).toHaveCount(8)
   await stays(page.locator('main'))
   await leaves(page.locator('main'))
   // An outside agent at work is named on the row: the Factory stage by its outcome's controller, the plain session by
   // the agent that last sent it an instruction. The tooltip says which app each connected as.
   const agentOn = (where, title) => where.locator('.row, .session-card, .session-row', {hasText: title}).locator('.agent-control')
   await expect(agentOn(page.locator('main'), 'Ship the API · code')).toContainText('Night agent')
   await expect(agentOn(page.locator('main'), 'Ship the API · code')).toHaveAttribute('title', /claude-code 2\.1/)
   await expect(agentOn(page.locator('main'), 'Unrelated tidy-up')).toContainText('Day agent')
   await expect(agentOn(page.locator('main'), 'Unrelated tidy-up')).toHaveAttribute('title', /codex 0\.9/)
   // The workspace's session list agrees, with the stage marked on the one in hand.
   await page.goto(`${base}/sessions?agent=a1&session=${live.id}`)
   await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
   const listed = page.getByRole('navigation',{name:'Terminal sessions'})
   await expect(listed.getByRole('button',{name:/^Ship the API · code on/})).toBeVisible()
   await expect(listed.getByRole('button',{name:/^Unrelated tidy-up on/})).toBeVisible()
   await expect(listed.getByRole('button',{name:/^Ship the API · code on.*, run by Night agent/})).toBeVisible()
   await expect(listed.getByRole('button',{name:/^Unrelated tidy-up on.*, run by Day agent/})).toBeVisible()
   // The open session's own header names its agent too.
   await expect(page.locator('.agent-control', {hasText: 'Night agent'}).first()).toBeVisible()
   await expect(listed.getByRole('button',{name:/^Ship the API · plan on/})).toHaveCount(0)
   await expect(listed.getByRole('button',{name:/^Ship the docs on/})).toHaveCount(0)
   // Home's Continue working and Planning board leave the same sessions out.
   await page.goto(`${base}/`)
   const views = page.getByRole('group',{name:'Home view',exact:true})
   await views.getByRole('button',{name:'List',exact:true}).click()
   await stays(page.getByRole('region',{name:'Continue working',exact:true}))
   await leaves(page.getByRole('region',{name:'Continue working',exact:true}))
   await views.getByRole('button',{name:'Board',exact:true}).click()
   for (const title of ['Ship the API · code','Unrelated tidy-up']) await expect(page.locator('.session-card',{hasText:title})).toBeVisible()
   await expect(page.locator('.session-card',{hasText:'Unrelated tidy-up'}).locator('.agent-control')).toContainText('Day agent')
   for (const title of ['Ship the API · plan','Ship the docs']) await expect(page.locator('.session-card',{hasText:title})).toHaveCount(0)
   // With REET_UI_SCREENSHOTS set, look at where the agents are named: the list, the workspace and the board.
   const shots = process.env.REET_UI_SCREENSHOTS
   if (shots) {
    await mkdir(shots,{recursive:true})
    for (const scheme of ['light','dark']) for (const [width,height] of [[390,844],[1440,900]]) {
     await page.emulateMedia({colorScheme:scheme}); await page.setViewportSize({width,height})
     await page.goto(`${base}/sessions?view=list`); await expect(rows(page).first()).toBeVisible()
     await page.screenshot({path:`${shots}/agents-list-${width}-${scheme}.png`})
     await page.goto(`${base}/sessions?agent=a1&session=${live.id}`); await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
     await page.screenshot({path:`${shots}/agents-workspace-${width}-${scheme}.png`})
     await page.goto(`${base}/`); await page.getByRole('group',{name:'Home view',exact:true}).getByRole('button',{name:'Board',exact:true}).click()
     await page.screenshot({path:`${shots}/agents-board-${width}-${scheme}.png`,fullPage:true})
    }
   }
   expect(errors).toEqual([])
  } finally { await context.close() }
 }

 if (run('search matches branch and machine')) {
  const {context,page,errors} = await open()
  await page.goto(`${base}/sessions?view=list`)
  const search = page.getByRole('searchbox',{name:'Search sessions'})
  await search.fill('reet/reet-a1b2')
  await expect.poll(() => titles(page)).toEqual(['Refactor the store layer'])
  await search.fill('desk')
  await expect.poll(() => titles(page)).toEqual(['Review code'])
  await search.fill('codex studio')
  await expect.poll(() => titles(page)).toEqual(['Docs pass'])
  await search.fill('nothing like it')
  await expect(page.getByText('No sessions match.',{exact:true})).toBeVisible()
  // The query stays on the page: never in the address.
  expect(new URL(page.url()).search).toBe('?view=list')
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('filters combine')) {
  const {context,page,errors} = await open()
  await page.goto(`${base}/sessions?view=list`)
  await page.getByRole('button',{name:/Filters & sort/}).click()
  await page.getByRole('button',{name:/^Running, /}).click()
  await expect.poll(() => titles(page)).toEqual(['Review code','Add browse-v1 protocol','Refactor the store layer','Speed up the runner pool'])
  await filters(page).getByLabel('Agent',{exact:true}).selectOption('claude')
  await expect.poll(() => titles(page)).toEqual(['Add browse-v1 protocol','Refactor the store layer','Speed up the runner pool'])
  await filters(page).getByLabel('Machine',{exact:true}).selectOption('a1')
  await expect.poll(() => titles(page)).toEqual(['Add browse-v1 protocol','Refactor the store layer'])
  await filters(page).getByText('More filters').click()
  await filters(page).getByLabel('YOLO only',{exact:true}).check()
  await expect(rows(page)).toHaveCount(0)
  await expect(page.getByText('No sessions match these filters.',{exact:true})).toBeVisible()
  await filters(page).getByLabel('YOLO only',{exact:true}).uncheck()
  await filters(page).getByLabel('Worktree only',{exact:true}).check()
  await expect.poll(() => titles(page)).toEqual(['Add browse-v1 protocol','Refactor the store layer'])
  // The count is the panel's own: the state is chosen with the chips, not in the panel.
  await expect(page.getByRole('button',{name:/Filters & sort/})).toContainText('3')
  await page.getByRole('button',{name:'Clear filters'}).click()
  await expect(rows(page)).toHaveCount(6)
  await expect(page.getByRole('button',{name:/^All, 6/})).toHaveAttribute('aria-pressed','true')
  // Sort: newest change, name, or the custom order the sessions panel saved in this browser.
  await filters(page).getByLabel('Sort',{exact:true}).selectOption('name')
  expect((await titles(page)).slice(1,4)).toEqual(['Add browse-v1 protocol','Docs pass','Refactor the store layer'])
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('actions menu by right-click and Shift+F10')) {
  const {context,page,errors,box} = await open()
  await page.goto(`${base}/sessions?view=list`)
  const row = rows(page).filter({hasText:'Refactor the store layer'})
  await row.locator('a.open').click({button:'right'})
  const menu = page.getByRole('menu',{name:'Actions for Refactor the store layer'})
  await expect(menu).toBeVisible()
  await expect(menu.getByRole('menuitem')).toHaveText(['Rename…','Open in theatre','Add to a desk…','Copy branch','End session…','Check and remove worktree…'])
  await expect(menu.getByRole('menuitem',{name:'Open in theatre'})).toHaveAttribute('href','/sessions?agent=a1&session=s1&theatre=1')
  // A live session's worktree is in use: removing it waits for the session to end.
  await expect(menu.getByRole('menuitem',{name:'Check and remove worktree…'})).toBeDisabled()
  await expect(menu.getByRole('menuitem',{name:'Rename…'})).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(menu.getByRole('menuitem',{name:'Open in theatre'})).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(menu).toBeHidden()
  await expect(row.locator('a.open')).toBeFocused()
  // Shift+F10 on the focused row opens the same menu: the row's own key handler (a synthetic key press, which the browser
  // does not turn into a contextmenu event), then the real key.
  await row.locator('a.open').dispatchEvent('keydown',{key:'F10',shiftKey:true})
  await expect(menu).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(menu).toBeHidden()
  await page.keyboard.press('Shift+F10')
  await expect(menu).toBeVisible()
  await expect(menu.getByRole('menuitem',{name:'Rename…'})).toBeFocused()
  await page.keyboard.press('Enter')
  const rename = page.getByRole('dialog',{name:'Rename session'})
  await expect(rename).toBeVisible()
  await rename.getByLabel('Session name').fill('Split the store layer')
  await rename.getByRole('button',{name:'Save name'}).click()
  await expect(rows(page).filter({hasText:'Split the store layer'})).toHaveCount(1)
  expect(box.writes.at(-1)).toEqual({kind:'rename',id:'s1',body:{title:'Split the store layer'}})
  // The ⋮ button opens it too; End session asks first.
  await rows(page).filter({hasText:'Add browse-v1 protocol'}).getByRole('button',{name:'Actions for Add browse-v1 protocol'}).click()
  await page.getByRole('menuitem',{name:'End session…'}).click()
  const end = page.getByRole('dialog',{name:'End Add browse-v1 protocol?'})
  await expect(end).toBeVisible()
  await end.getByRole('button',{name:'End session'}).click()
  await expect(rows(page).filter({hasText:'Add browse-v1 protocol'}).locator('.word')).toHaveText('Ending')
  expect(box.writes.at(-1)).toMatchObject({kind:'end',id:'s2',body:{removeHistory:false}})
  // An ended session: Remove from history (with a confirmation) instead of End, and its worktree can be checked.
  await rows(page).filter({hasText:'Shell'}).locator('a.open').click({button:'right'})
  const ended = page.getByRole('menu',{name:'Actions for Shell'})
  await expect(ended.getByRole('menuitem')).toHaveText(['Rename…','Open in theatre','Copy branch','Remove from history…','Check and remove worktree…'])
  await expect(ended.getByRole('menuitem',{name:'Check and remove worktree…'})).toBeEnabled()
  await ended.getByRole('menuitem',{name:'Remove from history…'}).click()
  await page.getByRole('dialog',{name:'Remove Shell from history?'}).getByRole('button',{name:'Remove from history'}).click()
  await expect(rows(page).filter({hasText:'Shell'})).toHaveCount(0)
  expect(box.writes.at(-1)).toMatchObject({kind:'archive',id:'s6'})
  // A plain session without a branch has no Copy branch.
  await rows(page).filter({hasText:'Docs pass'}).locator('a.open').click({button:'right'})
  await expect(page.getByRole('menu',{name:'Actions for Docs pass'}).getByRole('menuitem',{name:'Copy branch'})).toHaveCount(0)
  await page.keyboard.press('Escape')
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('summary line and state chips')) {
  const {context,page,errors} = await open()
  await page.goto(`${base}/sessions?view=list`)
  // One line says what is waiting and what is running; nothing here needs the person.
  await expect(page.locator('main .summary')).toHaveText('4 running')
  // Needs you is always offered; the other chips only while there is something in them, each with its count.
  const chip = name => page.getByRole('button',{name:new RegExp(`^${name}, `)})
  await expect(page.locator('main .chip')).toHaveText(['All6','Needs you0','Running4','Finished1','Ended1'])
  await expect(chip('All')).toHaveAttribute('aria-pressed','true')
  await chip('Finished').click()
  await expect.poll(() => titles(page)).toEqual(['Docs pass'])
  await expect(chip('Finished')).toHaveAttribute('aria-pressed','true')
  await expect(chip('All')).toHaveAttribute('aria-pressed','false')
  // The chips do not touch the panel's count; All shows everything again.
  await expect(page.getByRole('button',{name:'Filters & sort'})).toBeVisible()
  await chip('All').click()
  await expect(rows(page)).toHaveCount(6)
  // The panel keeps Agent, Machine and Sort; Colour and the two checkboxes are under More filters.
  await page.getByRole('button',{name:/Filters & sort/}).click()
  await expect(filters(page).getByLabel('State',{exact:true})).toHaveCount(0)
  await expect(filters(page).getByLabel('Colour',{exact:true})).toBeHidden()
  await filters(page).getByText('More filters').click()
  await expect(filters(page).getByLabel('Colour',{exact:true})).toBeVisible()
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('project cards have a right-click menu')) {
  const {context,page,errors} = await open()
  await page.goto(`${base}/sessions?view=list`)
  await page.getByRole('button',{name:'Projects · 3'}).click()
  const card = page.getByRole('link',{name:/^reet,/})
  await card.click({button:'right'})
  const menu = page.getByRole('menu',{name:'Actions for reet'})
  await expect(menu).toBeVisible()
  await expect(menu.getByRole('menuitem')).toHaveText(['Open on Home','New session here','Worktrees…'])
  await expect(menu.getByRole('menuitem',{name:'Open on Home'})).toHaveAttribute('href','/?project=p1')
  await expect(menu.getByRole('menuitem',{name:'New session here'})).toHaveAttribute('href','/?project=p1#launch')
  await expect(menu.getByRole('menuitem',{name:'Open on Home'})).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(menu).toBeHidden()
  await expect(card).toBeFocused()
  // Shift+F10 opens the same menu, and Worktrees opens the existing sheet for the folder.
  await card.dispatchEvent('keydown',{key:'F10',shiftKey:true})
  await page.getByRole('menuitem',{name:'Worktrees…'}).click()
  const worktrees = page.getByRole('dialog',{name:'Worktrees for reet'})
  await expect(worktrees).toBeVisible()
  await expect(worktrees).toContainText('In use by Refactor the store layer')
  await worktrees.getByRole('button',{name:'Close',exact:true}).click()
  await expect(worktrees).toBeHidden()
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('a long session title wraps in the remove confirmation')) {
  // A shell command can be one unbroken link: the confirmation must wrap it instead of scrolling sideways.
  const title = 'npx skills use "https://github.com/emilkowalski/skills/blob/main/very-long-unbroken-path-0123456789abcdef" --skill find-animation-opportunities'
  const {context,page,errors} = await open({sessions:sessions().map(s => s.id === 's6' ? {...s, title} : s)})
  await page.goto(`${base}/sessions?view=list`)
  await rows(page).filter({hasText:'find-animation-opportunities'}).locator('a.open').click({button:'right'})
  await page.getByRole('menuitem',{name:'Remove from history…'}).click()
  const dialog = page.getByRole('dialog',{name:`Remove ${title} from history?`})
  await expect(dialog).toBeVisible()
  expect(await dialog.evaluate(d => {
   const heading = d.querySelector('h2')
   return d.scrollWidth <= d.clientWidth + 1 && !!heading && heading.scrollWidth <= heading.clientWidth + 1
  })).toBe(true)
  await page.keyboard.press('Escape')
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('offline machine group sentence')) {
  const {context,page,errors} = await open()
  await page.goto(`${base}/sessions?view=list`)
  const notes = page.locator('main .group[aria-label="notes"]')
  await expect(notes.locator('.offline')).toHaveText('desk is offline')
  await expect(page.locator('main .group .offline')).toHaveCount(1)
  // Its sessions stay listed; what needs the machine is off.
  await expect(notes.locator('.session-row')).toHaveCount(1)
  await notes.locator('a.open').click({button:'right'})
  const menu = page.getByRole('menu',{name:'Actions for Review code'})
  await expect(menu.getByRole('menuitem',{name:'Open in theatre'})).toHaveAttribute('aria-disabled','true')
  await page.keyboard.press('Escape')
  await page.getByRole('radiogroup',{name:'Group by'}).getByText('Machine',{exact:true}).click()
  await expect(page.locator('main .group[aria-label="desk"] .offline')).toHaveText('desk is offline')
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('rows at least 44 px on touch')) {
  for (const [width,height] of [[390,844],[834,1112]]) {
   const {context,page,errors} = await open({width,height,touch:true})
   await page.goto(`${base}/sessions?view=list`)
   await expect(rows(page)).toHaveCount(6)
   const sizes = await page.locator('main .session-row a.open, main .session-row button, main .group-by label, main label.search, main button, main summary, main .project-card').evaluateAll(els => els.filter(e => e.getClientRects().length).map(e => [e.textContent.trim() || e.getAttribute('aria-label') || e.tagName, e.getBoundingClientRect().height]))
   for (const [name,h] of sizes) expect(h, `${name} at ${width}px`).toBeGreaterThanOrEqual(44)
   // Each row's ⋮ button is a 44 × 44 px target too.
   for (const w of await page.locator('main .session-row button.more').evaluateAll(els => els.map(e => e.getBoundingClientRect().width))) expect(w, `⋮ width at ${width}px`).toBeGreaterThanOrEqual(44)
   expect(await page.locator('main input[type=search]').evaluate(el => getComputedStyle(el).fontSize)).toBe('16px')
   expect(await noSideScroll(page), `no sideways scroll at ${width}px`).toBe(true)
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // A refresh that fails keeps the last list and says so, with Try again; the list comes back when the read does.
 if (run('a failed refresh keeps the list')) {
  const {context,page,errors,box} = await open()
  await page.goto(`${base}/sessions?view=list`)
  await expect(rows(page)).toHaveCount(6)
  box.fail = true
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await expect(page.getByText("Couldn't refresh. Showing what we last saw.",{exact:true})).toBeVisible()
  await expect(rows(page)).toHaveCount(6)
  box.fail = false
  await page.getByRole('button',{name:'Try again'}).click()
  await expect(page.getByText("Couldn't refresh. Showing what we last saw.",{exact:true})).toBeHidden()
  expect(errors).toEqual([])
  await context.close()
 }

 // Empty states: no projects, no sessions, no machines.
 if (run('empty states')) {
  let {context,page} = await open({projects:[],sessions:[]})
  await page.goto(`${base}/sessions?view=list`)
  await expect(page.getByText('Add a project to start an agent in one of your folders.',{exact:true})).toBeVisible()
  await expect(page.getByRole('heading',{name:'No sessions yet',exact:true})).toBeVisible()
  await expect(page.locator('main').getByRole('link',{name:'Start a session',exact:true})).toHaveAttribute('href','/#launch')
  await context.close()
  ;({context,page} = await open({projects:[],sessions:[],machines:[]}))
  await page.goto(`${base}/sessions?view=list`)
  await expect(page.getByRole('link',{name:'Connect a machine'})).toHaveAttribute('href','/machines#add-machine')
  await context.close()
 }

 // The sessions panel's colours show on the rows (with the colour's name, not colour alone) and can be filtered on.
 if (run('session colours')) {
  const {context,page,errors} = await open({colours:{s3:'red',s5:'violet'}})
  await page.goto(`${base}/sessions?view=list`)
  const row = name => rows(page).filter({hasText:name})
  // The panel's own choice, else the project's colour (reet is green); none draws nothing.
  await expect(row('Docs pass').locator('.colour-name')).toHaveText('Red')
  await expect(row('Refactor the store layer').locator('.colour-name')).toHaveText('Green')
  await expect(row('Review code').locator('.colour-name')).toHaveText('Violet')
  await expect(row('Shell').locator('.colour-name')).toHaveCount(0)
  // The strip is the colour itself: red's swatch on a red row, nothing on a row with no colour.
  const strip = name => row(name).evaluate(el => { const c = getComputedStyle(el); return c.borderLeftWidth !== '0px' && c.borderLeftStyle !== 'none' ? c.borderLeftColor : 'none' })
  expect(await strip('Docs pass')).toBe('rgb(217, 87, 87)')
  expect(await strip('Review code')).toBe('rgb(161, 126, 209)')
  expect(await strip('Shell')).toBe('rgba(0, 0, 0, 0)')
  await page.getByRole('button',{name:/Filters & sort/}).click()
  await filters(page).getByText('More filters').click()
  await filters(page).getByLabel('Colour',{exact:true}).selectOption('red')
  await expect.poll(() => titles(page)).toEqual(['Docs pass'])
  await filters(page).getByLabel('Colour',{exact:true}).selectOption('none')
  await expect.poll(() => titles(page)).toEqual(['Shell'])
  expect(errors).toEqual([])
  await context.close()
 }

 // A chat whose turn ended with work it started still running is not finished. Every surface says so in one vocabulary
 // ("In background" in a row, tab or pane; "Working in the background" where a sentence fits) with a hollow ring where
 // working has a solid dot: the list row (one line on a phone, the title still readable), the tab, the Overview and the
 // chat's status line. Nothing calls the person until the work ends.
 if (run('a turn that left work running')) {
  const after = process.env.REET_BACKGROUND_SHOTS
  const held = session('sb','a1','Run the test suite',MIN,{tool:'opencode',dir:'/home/dev/reet',structured:true,acpSessionId:'ses_held00000000000000000001',projectId:'p1',attention:'working',attentionSource:'chat',chatStatus:'background',heldSince:Date.now()-12*MIN,changedSinceSeen:true})
  // A waiting row whose title is as long, to compare the room a phone leaves each title; and a chat reet stopped waiting on.
  const asking = session('sq','a1','Run the test suitx',2*MIN,{tool:'claude',structured:true,projectId:'p1',attention:'waiting',attentionSource:'chat',changedSinceSeen:true,bellAt:Date.now()-2*MIN})
  const stopped = session('su','a1','Watch the deploy',4*MIN,{tool:'claude',structured:true,projectId:'p1',attention:'finished',attentionSource:'chat',chatStatus:'unwatched',completedAt:Date.now()-4*MIN,changedSinceSeen:true})
  const events = [{seq:1,kind:'user',text:'run the whole suite'},{seq:2,kind:'tool',toolCallId:'c1',title:'npm test',toolKind:'execute',status:'in_progress'},{seq:3,kind:'status',state:'idle',background:1}]
  const sentence = 'Turn ended; work it started is still running.'
  for (const [width,height,theme,touch] of [[1280,900,'light',false],[390,844,'dark',true]]) {
   const phone = width <= 650
   const {context,page,errors} = await open({width,height,theme,touch,scale:2,sessions:[...sessions(),{...session('sw','a1','Plain working chat',3*MIN,{tool:'claude',structured:true,projectId:'p1',attention:'working',attentionSource:'chat'})},held,asking,stopped],machines:switchMachines(),chat:true,chatHold:true,sessionFocus:'default'})
   await page.goto(`${base}/sessions?view=list`)
   const row = rows(page).filter({hasText:'Run the test suite'})
   const plain = rows(page).filter({hasText:'Plain working chat'})
   await expect(row).toHaveAttribute('data-held','')
   await expect(row).toHaveAttribute('data-status','working')
   await expect(plain).not.toHaveAttribute('data-held','')
   // The mark: a hollow ring here, the solid dot on the plain working row.
   await expect(row.locator('.status-ring')).toBeVisible()
   await expect(row.locator('.dot')).toHaveCount(0)
   await expect(plain.locator('.dot')).toBeVisible()
   const word = row.locator('.word')
   await expect(word).toHaveAttribute('title', sentence)
   await expect(word.locator('.vh')).toHaveText(`. ${sentence}`)
   await expect(word).toContainText('In background')
   // One line, nothing cut from the word, and the title still readable beside it.
   const box = await word.evaluate(el => ({h:el.getBoundingClientRect().height, cut:el.scrollWidth > el.clientWidth + 1}))
   // On a phone the row leaves the word to the ring and the tint: it stays in the page for a screen reader, one pixel wide.
   if (phone) expect((await word.boundingBox()).width, `word hidden from sight at ${width}px`).toBeLessThanOrEqual(1)
   else { expect(box.h, `word on one line at ${width}px`).toBeLessThan(30); expect(box.cut, `word not cut at ${width}px`).toBe(false) }
   const room = await row.evaluate(el => [el.querySelector('.title').clientWidth, el.querySelector('.title').scrollWidth, el.querySelector('.word').getBoundingClientRect().width])
   // The title keeps most of its width beside the short word, so it stays readable on a phone, and no less than a
   // "Waiting for you" row leaves its title of the same length.
   expect(room[0], `title readable at ${width}px (word ${room[2]} px)`).toBeGreaterThanOrEqual(0.8 * room[1])
   const waitingTitle = await rows(page).filter({hasText:'Run the test suitx'}).locator('.title').evaluate(el => el.clientWidth)
   expect(room[0], `a held row's title against a waiting row's at ${width}px`).toBeGreaterThanOrEqual(waitingTitle)
   // A chat reet stopped waiting on: its own word, no settled tick, and the line that the work may still run.
   const gaveUp = rows(page).filter({hasText:'Watch the deploy'})
   await expect(gaveUp.locator('.word')).toContainText('Stopped waiting')
   await expect(gaveUp.locator('.word')).toHaveAttribute('title','Work it started may still be running.')
   await expect(gaveUp.locator('.status-tick')).toHaveCount(0)
   // Its own mark in place of the dot, at every width: the "!" glyph, decorative, in the row's status colour. A plain row keeps its dot.
   const mark = gaveUp.locator('.status-mark')
   await expect(mark).toBeVisible()
   await expect(mark).toHaveAttribute('aria-hidden','true')
   await expect(gaveUp.locator('.dot, .status-ring')).toHaveCount(0)
   await expect(plain.locator('.status-mark')).toHaveCount(0)
   expect(await mark.evaluate(el => { const r = el.getBoundingClientRect(), c = getComputedStyle(el); return [Math.round(r.width), Math.round(r.height), c.color === c.borderTopColor, c.animationName] }), `mark at ${width}px`).toEqual([14,14,true,'none'])
   if (after) { await mkdir(after,{recursive:true}); await gaveUp.evaluate(el => el.scrollIntoView({block:'center'})); await gaveUp.screenshot({path:`${after}/stopped-row-${theme}-${width}.png`}) }
   // The bell says so too, not "Finished".
   await page.getByRole('button',{name:/^Needs you: \d+$/}).click()
   const bellItem = page.getByRole('region',{name:'Needs you',exact:true}).locator('li').filter({hasText:'Watch the deploy'})
   await expect(bellItem.locator('.kind')).toContainText('Stopped waiting')
   if (after) await bellItem.screenshot({path:`${after}/stopped-bell-${theme}-${width}.png`})
   await page.keyboard.press('Escape')
   // The neighbouring rows keep the one-line word they have on main, "last known" included.
   const known = rows(page).filter({hasText:'Review code'}).locator('.word')
   await expect(known).toContainText('last known')
   expect(await known.evaluate(el => [getComputedStyle(el).whiteSpace, el.getBoundingClientRect().height < 30])).toEqual(['nowrap', true])
   expect(await noSideScroll(page), `no sideways scroll at ${width}px`).toBe(true)
   if (after) {
    await mkdir(after,{recursive:true})
    const group = page.locator('main .group').filter({hasText:'Run the test suite'})
    await group.evaluate(el => el.scrollIntoView({block:'center'}))
    await group.screenshot({path:`${after}/group-${theme}-${width}.png`})
    await row.evaluate(el => el.scrollIntoView({block:'center'}))
    await row.screenshot({path:`${after}/row-${theme}-${width}.png`})
   }
   // Home's Continue working row says it the same way, with the ring.
   await page.goto(`${base}/`)
   await page.getByRole('group',{name:'Home view',exact:true}).getByRole('button',{name:'List',exact:true}).click()
   const flight = page.getByRole('region',{name:'Continue working',exact:true}).locator('li[data-status]').filter({hasText:'Run the test suite'})
   await expect(flight.locator('.status-ring')).toBeVisible()
   await expect(flight.locator('.dot')).toHaveCount(0)
   await expect(flight.locator('.word')).toContainText('In background')
   await expect(flight.locator('.word .vh')).toHaveText(`. ${sentence}`)
   await page.getByRole('region',{name:'Continue working',exact:true}).getByRole('button',{name:'Show 5 more'}).click()
   const flightStopped = page.getByRole('region',{name:'Continue working',exact:true}).locator('li[data-status]').filter({hasText:'Watch the deploy'})
   await expect(flightStopped.locator('.status-mark')).toBeVisible()
   await expect(flightStopped.locator('.dot, .status-ring, .status-tick')).toHaveCount(0)
   if (after) await flight.locator('xpath=ancestor::div[contains(@class,"group")][1]').screenshot({path:`${after}/home-${theme}-${width}.png`})
   await page.goto(`${base}/sessions?agent=a1&session=sb`)
   await page.waitForFunction(() => window.__chatStream)
   await page.evaluate(events => window.__chatStream.start(...events), events)
   const status = page.locator('.conversation-status')
   await expect(status.locator('.label')).toHaveText('Turn ended 12 min ago · 1 background task running')
   await expect(status).toHaveAttribute('data-phase','background')
   // The ring, not the turn's spinner.
   await expect(status.locator('.indicator .status-ring')).toBeVisible()
   await expect(status.locator('.indicator.spinning')).toHaveCount(0)
   // The line says the person may type, at every width, and no step counter can be read as background tasks done.
   await expect(status.locator('.detail')).toBeVisible()
   await expect(status.locator('.detail')).toHaveText('You can send your next instruction.')
   await expect(status.locator('.counts')).toHaveCount(0)
   await expect(page.getByRole('button',{name:'Stop',exact:true})).toHaveCount(0)
   expect(await noSideScroll(page), `no sideways scroll at ${width}px`).toBe(true)
   if (after) await status.screenshot({path:`${after}/chat-${theme}-${width}.png`})
   // The tab says the same, in its short label, with the full sentence read out.
   const tab = page.getByRole('navigation',{name:'Open sessions'}).locator('li').filter({hasText:'Run the test suite'})
   if (await tab.count()) {
    await expect(tab).toHaveAttribute('data-held','')
    await expect(tab.locator('.state')).toHaveText('In background')
    await expect(tab.locator('.vh')).toContainText(sentence)
    if (after) await tab.screenshot({path:`${after}/tab-${theme}-${width}.png`})
   } else expect(phone, 'the tabs show on a desktop').toBe(true)
   // The Overview's state pill agrees with the list.
   // The session header's pill and the workspace list say it too, with the ring.
   await expect(page.locator('.session-screen .pill')).toContainText('Working in the background')
   await expect(page.locator('.session-screen .pill .status-ring')).toBeVisible()
   if (!phone) {
    const side = page.getByRole('navigation',{name:'Terminal sessions'}).locator('button.session-row').filter({hasText:'Run the test suite'})
    await expect(side).toContainText('In background')
    await expect(side.locator('.status-ring')).toBeVisible()
    await page.getByRole('button',{name:'Session details panel',exact:true}).click()
   }
   const now = page.getByRole('complementary',{name:'Session context'}).locator('.now .state')
   if (await now.count() && await now.first().isVisible()) {
    await expect(now.first()).toHaveText('Working in the background')
    await expect(now.first()).toHaveAttribute('data-held','')
    await expect(page.getByRole('complementary',{name:'Session context'})).toContainText('Turn ended 12 min ago; work still running.')
    // Gaffer's card leads with the count, and does not cut it.
    const cardTitle = page.getByRole('complementary',{name:'Session context'}).locator('.gaffer-progress strong').first()
    await expect(cardTitle).toHaveText('1 background task running')
    expect(await cardTitle.evaluate(el => el.scrollWidth <= el.clientWidth + 1), 'the card title is not cut').toBe(true)
    if (after) await page.getByRole('complementary',{name:'Session context'}).screenshot({path:`${after}/overview-${theme}-${width}.png`})
    if (after) await page.getByRole('complementary',{name:'Session context'}).locator('.gaffer-progress').first().screenshot({path:`${after}/gaffer-card-${theme}-${width}.png`})
   } else expect(phone, 'the Overview shows on a desktop').toBe(true)
   await page.evaluate(() => { window.__chatStream.emit('chat',{seq:4,kind:'tool',toolCallId:'c1',status:'completed'}); window.__chatStream.emit('chat',{seq:5,kind:'status',state:'idle'}) })
   await expect(status.locator('.label')).toHaveText('Turn finished')
   // Had reet stopped waiting instead, the line says so, with no settled tick.
   await page.evaluate(() => { window.__chatStream.emit('chat',{seq:6,kind:'user',text:'again'}); window.__chatStream.emit('chat',{seq:7,kind:'status',state:'idle',code:'unwatched'}) })
   await expect(status.locator('.label')).toHaveText('Stopped waiting')
   await expect(status.locator('.detail')).toHaveText('Work it started may still be running.')
   await expect(status.locator('.indicator')).not.toContainText('✓')
   if (after) await status.screenshot({path:`${after}/stopped-chat-${theme}-${width}.png`})
   expect(errors).toEqual([])
   await context.close()
  }
 }


 // A chat reet stopped waiting on draws one mark, a "!" in the warning colour, in place of its dot on every surface that has
 // one; its word takes the same tone. It does not ring, does not count as "Waiting for you" and keeps its place in the
 // list. The word and the sentence still reach a screen reader beside it.
 if (run('the stopped-waiting mark on every surface')) {
  const shots = process.env.REET_MARK_SHOTS
  const stopped = session('su','a1','Watch the deploy',4*MIN,{tool:'claude',structured:true,projectId:'p1',attention:'finished',attentionSource:'chat',chatStatus:'unwatched',completedAt:Date.now()-4*MIN,changedSinceSeen:true})
  const line = 'Work it started may still be running.'
  for (const [width,height,theme,touch] of [[1280,900,'light',false],[390,844,'dark',true]]) {
   const phone = width <= 650
   const {context,page,errors} = await open({width,height,theme,touch,scale:2,sessions:[...sessions(),{...session('sw','a1','Plain working chat',3*MIN,{tool:'claude',structured:true,projectId:'p1',attention:'working',attentionSource:'chat'})},stopped],machines:switchMachines(),chat:true,chatHold:true,sessionFocus:'default'})
   if (shots) await mkdir(shots,{recursive:true})
   const shot = async (locator,name) => { if (shots) { await locator.evaluate(el => el.scrollIntoView({block:'center'})); await locator.screenshot({path:`${shots}/${name}-${theme}-${width}.png`}) } }
   // The warning colour is read beside the element, in the same frame, so a theme still settling cannot split the two.
   const probe = "const w = (() => { const e = document.createElement('i'); e.style.color = getComputedStyle(document.documentElement).getPropertyValue('--warn').trim(); el.parentElement.append(e); const c = getComputedStyle(e).color; e.remove(); return c })();"
   const tone = async mark => expect(await mark.evaluate(new Function('el', probe + " const c = getComputedStyle(el); return [c.color === w, c.borderTopColor === w, c.width, c.height, c.animationName]")), 'the mark is warning-coloured, 14px, still').toEqual([true,true,'14px','14px','none'])
   const warm = async word => expect(await word.evaluate(new Function('el', probe + " return getComputedStyle(el).color === w"))).toBe(true)
   await page.goto(`${base}/sessions?view=list`)
   const row = rows(page).filter({hasText:'Watch the deploy'})
   const plain = rows(page).filter({hasText:'Plain working chat'})
   await tone(row.locator('.status-mark'))
   await expect(row.locator('.dot, .status-ring, .status-tick')).toHaveCount(0)
   await warm(row.locator('.word'))
   // A screen reader hears the word and the sentence beside the mark, which is hidden from it.
   await expect(row.locator('.word')).toContainText('Stopped waiting')
   await expect(row.locator('.word .vh')).toHaveText(`. ${line}`)
   await expect(row.locator('.status-mark')).toHaveAttribute('aria-hidden','true')
   // Titles stay in line with a dot row's.
   const left = async r => (await r.locator('.title').boundingBox()).x
   expect(Math.abs(await left(row) - await left(plain)), 'the mark keeps the dot\'s slot').toBeLessThanOrEqual(1)
   // It is not "Waiting for you" and the list keeps its order.
   expect(await row.getAttribute('data-status')).toBe('finished')
   const order = await rows(page).evaluateAll(els => els.map(el => el.querySelector('.title').textContent.trim()))
   expect(order.indexOf('Watch the deploy'), 'sorted with the finished chats, not among those waiting').toBeGreaterThan(order.indexOf('Plain working chat'))
   await shot(page.locator('main .group').filter({hasText:'Watch the deploy'}),'sessions-group')
   // The bell draws no mark or dot for any kind of item (a word chip only), so there is none here; the chip takes the tone.
   await page.getByRole('button',{name:/^Needs you: \d+$/}).click()
   const bellItem = page.getByRole('region',{name:'Needs you',exact:true}).locator('li').filter({hasText:'Watch the deploy'})
   await expect(bellItem.locator('.kind')).toContainText('Stopped waiting')
   await expect(bellItem.locator('.dot, .status-ring, .status-tick, .status-mark')).toHaveCount(0)
   expect(await bellItem.locator('.kind').evaluate(el => getComputedStyle(el).color)).not.toBe('')
   await shot(bellItem,'bell-item')
   await page.keyboard.press('Escape')
   // Home: the Continue working row.
   await page.goto(`${base}/`)
   await page.getByRole('group',{name:'Home view',exact:true}).getByRole('button',{name:'List',exact:true}).click()
   const region = page.getByRole('region',{name:'Continue working',exact:true})
   const more = region.getByRole('button',{name:/^Show \d+ more$/})
   if (await more.count()) await more.click()
   const flight = region.locator('li[data-status]').filter({hasText:'Watch the deploy'})
   await tone(flight.locator('.status-mark'))
   await expect(flight.locator('.dot, .status-ring, .status-tick')).toHaveCount(0)
   await warm(flight.locator('.word'))
   await expect(flight.locator('.word')).toContainText('Stopped waiting')
   await expect(flight.locator('.word .vh')).toHaveText(`. ${line}`)
   await shot(flight.locator('xpath=ancestor::div[contains(@class,"group")][1]'),'home-rows')
   // Home's planning board: the pill carries the mark in its ink, which keeps 3:1 on its wash.
   await page.getByRole('group',{name:'Home view',exact:true}).getByRole('button',{name:'Board',exact:true}).click()
   const card = page.locator('article.session-card').filter({hasText:'Watch the deploy'})
   const pill = card.locator('.status')
   await expect(pill.locator('.status-mark')).toBeVisible()
   await expect(pill).toContainText('Stopped waiting')
   const ratio = await pill.evaluate(el => {
    const rgb = c => c.match(/[\d.]+/g).slice(0,4).map(Number), over = (top, under) => { const a = top[3] ?? 1; return [0,1,2].map(i => top[i] * a + under[i] * (1 - a)) }
    let ground = [255,255,255,1]; for (let n = el.parentElement; n; n = n.parentElement) { const c = rgb(getComputedStyle(n).backgroundColor); if (c.length === 4 && c[3] > 0 || c.length === 3) { ground = over(c.length === 3 ? [...c,1] : c, ground); if ((c[3] ?? 1) === 1) break } }
    const wash = over(rgb(getComputedStyle(el).backgroundColor), ground), ink = rgb(getComputedStyle(el.querySelector('.status-mark')).borderTopColor)
    const lum = c => { const l = c.map(v => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4 }); return 0.2126 * l[0] + 0.7152 * l[1] + 0.0722 * l[2] }
    const a = lum(ink), b = lum(wash); return (Math.max(a,b) + 0.05) / (Math.min(a,b) + 0.05)
   })
   expect(ratio, `the mark in the board pill at ${width}px`).toBeGreaterThanOrEqual(3)
   await shot(card,'home-board')
   // The resume list on the workspace screen with nothing chosen: the word, the sentence for a screen reader, the mark.
   await page.goto(`${base}/sessions?view=terminal`)
   const resume = page.getByLabel('Running sessions').getByRole('button').filter({hasText:'Watch the deploy'})
   await tone(resume.locator('.status-mark'))
   await expect(resume.locator('.status-ring, .dot')).toHaveCount(0)
   await expect(resume).toContainText('Stopped waiting')
   await expect(resume.locator('.vh')).toHaveText(`. ${line}`)
   await shot(page.getByLabel('Running sessions'),'resume-list')
   // The session itself: header pill, tab and workspace list on a desktop, the chat's status bar everywhere.
   await page.goto(`${base}/sessions?agent=a1&session=su`)
   await page.waitForFunction(() => window.__chatStream)
   await page.evaluate(() => window.__chatStream.start({seq:1,kind:'user',text:'deploy it'},{seq:2,kind:'status',state:'idle',code:'unwatched'}))
   const pillHeader = page.locator('.session-screen .pill')
   await tone(pillHeader.locator('.status-mark'))
   await expect(pillHeader).toContainText('Stopped waiting')
   await expect(pillHeader.locator('.vh')).toContainText(line)
   await shot(pillHeader,'header-pill')
   const bar = page.locator('.conversation-status')
   await expect(bar.locator('.label')).toHaveText('Stopped waiting')
   await tone(bar.locator('.indicator .status-mark'))
   await expect(bar.locator('.indicator .dot, .indicator .status-ring')).toHaveCount(0)
   await expect(bar).not.toHaveClass(/attention/)
   await shot(bar,'chat-status')
   const tab = page.getByRole('navigation',{name:'Open sessions'}).locator('li').filter({hasText:'Watch the deploy'})
   if (await tab.count()) {
    await tone(tab.locator('.status-mark'))
    const plainTab = await tab.locator('.name').boundingBox()
    expect(plainTab, 'the tab shows').toBeTruthy()
    await shot(tab,'tab')
   } else expect(phone, 'the tabs show on a desktop').toBe(true)
   if (!phone) {
    const side = page.getByRole('navigation',{name:'Terminal sessions'}).locator('button.session-row').filter({hasText:'Watch the deploy'})
    await tone(side.locator('.status-mark'))
    await expect(side.locator('.session-dot, .status-ring, .status-tick')).toHaveCount(0)
    await shot(side,'workspace-list')
   }
   expect(await noSideScroll(page), `no sideways scroll at ${width}px`).toBe(true)
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // Saved commands from the header, with no session needed (owner ruling): open, add one, close; focus goes back.
 if (run('saved commands without a session')) {
  const {context,page,errors,box} = await open({sessions:[]})
  await page.goto(`${base}/sessions?view=list`)
  await expect(page.getByRole('heading',{name:'No sessions yet',exact:true})).toBeVisible()
  await expect(page.locator('main').getByRole('link',{name:'Start a session',exact:true})).toHaveAttribute('href','/#launch')
  const button = page.getByRole('button',{name:'Saved commands',exact:true})
  await button.click()
  const library = page.getByRole('dialog',{name:'Saved commands'})
  await expect(library).toBeVisible()
  await library.getByRole('button',{name:'Save your first command'}).click()
  await page.getByLabel('Command name').fill('Disk check')
  await page.getByLabel('Saved command text').fill('df -h')
  await page.getByRole('button',{name:'Save command',exact:true}).click()
  await expect(page.getByRole('dialog')).toContainText('Saved to your account.')
  expect(box.commands.map(c => c.command)).toEqual(['df -h'])
  await page.getByRole('button',{name:/^Close /}).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(button).toBeFocused()
  expect(errors).toEqual([])
  await context.close()
 }

 // "· last known" on an offline machine's row: drawn on a tablet and desktop, visually hidden (clipped, still read out) on a
 // phone, as the mock-up's phone row has the word alone.
 if (run('last known on a phone')) {
  for (const [width,height,touch,hidden] of [[390,844,true,true],[600,900,true,true],[834,1112,true,false],[1440,900,false,false]]) {
   const {context,page,errors} = await open({width,height,touch})
   await page.goto(`${base}/sessions?view=list`)
   const word = rows(page).filter({hasText:'Review code'}).locator('.word')
   await expect(word).toHaveText('Running · last known')
   const box = await word.locator('.lk').evaluate(el => { const c = getComputedStyle(el), r = el.getBoundingClientRect(); return {display:c.display, position:c.position, clip:c.clipPath, w:r.width, h:r.height} })
   expect(box.display, `display at ${width}px`).not.toBe('none')
   if (hidden) { expect(box.position, `${width}px`).toBe('absolute'); expect(box.clip, `${width}px`).toBe('inset(50%)'); expect(box.w).toBeLessThanOrEqual(1) }
   else { expect(box.clip, `${width}px`).toBe('none'); expect(box.w, `${width}px`).toBeGreaterThan(20) }
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // The fix round's smaller points.
 if (run('menu focus, checking and words')) {
  const {context,page,errors,box} = await open()
  await page.goto(`${base}/sessions?view=list`)
  // Escape after the ⋮ button gives focus back to that button; Shift+F10 on it opens reet's menu.
  const more = page.getByRole('button',{name:'Actions for Docs pass'})
  await more.click()
  await expect(page.getByRole('menu',{name:'Actions for Docs pass'})).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(more).toBeFocused()
  await more.dispatchEvent('keydown',{key:'F10',shiftKey:true})
  await expect(page.getByRole('menu',{name:'Actions for Docs pass'})).toBeVisible()
  await page.keyboard.press('Escape')
  await page.keyboard.press('Shift+F10')
  await expect(page.getByRole('menu',{name:'Actions for Docs pass'})).toBeVisible()
  await page.keyboard.press('Escape')
  // An offline row reads "Running · last known", with its space.
  expect(await rows(page).filter({hasText:'Review code'}).locator('.word').textContent()).toBe('Running · last known')
  // A later read shows "Checking…" over the last known list.
  // The rows never move while it shows (a tap aimed at a row must land on it): its line is reserved.
  const rowTop = () => rows(page).first().evaluate(el => el.getBoundingClientRect().top)
  const before = await rowTop()
  let release
  box.hold = new Promise(r => { release = r })
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await expect(page.getByText('Checking…',{exact:true})).toBeVisible()
  await expect(rows(page)).toHaveCount(6)
  expect(Math.abs(await rowTop() - before), 'rows still while checking').toBeLessThanOrEqual(1)
  box.hold = null; release()
  await expect(page.getByText('Checking…',{exact:true})).toBeHidden()
  expect(Math.abs(await rowTop() - before), 'rows still after checking').toBeLessThanOrEqual(1)
  // Needs you: nothing raises it yet, and the page says so.
  await page.getByRole('button',{name:/^Needs you, 0/}).click()
  await expect(page.getByText('No session needs you right now.',{exact:true})).toBeVisible()
  expect(errors).toEqual([])
  await context.close()
 }

 // A viewer at /sessions gets the Machines page under its own name.
 if (run('viewer at /sessions')) {
  const opened = await openWorkspace(browser, {width:1440, status:{user:{id:2,name:'Pat',email:'pat@example.test',role:'viewer'}}})
  await opened.page.goto(`${base}/sessions?view=list`)
  await expect(opened.page.getByRole('heading',{level:1})).toHaveText('Machines')
  expect(await opened.page.title()).toBe('Machines · reet.sh')
  await expect(opened.page.getByRole('navigation',{name:'Main navigation'}).getByRole('link',{name:'Machines',exact:true})).toHaveAttribute('aria-current','page')
  // A session's own address too: the Machines page with its heading, never a headerless page called Sessions.
  await opened.page.goto(`${base}/sessions?agent=a1&session=s1`)
  await expect(opened.page.getByRole('heading',{level:1})).toHaveText('Machines')
  expect(await opened.page.title()).toBe('Machines · reet.sh')
  await expect(opened.page.getByRole('navigation',{name:'Main navigation'}).getByRole('link',{name:'Machines',exact:true})).toHaveAttribute('aria-current','page')
  await expect(opened.page.getByRole('region',{name:'Remote terminal workspace'})).toHaveCount(0)
  await opened.context.close()
 }

 // ---- The session screen (/sessions?agent=…&session=…): tabs, header, the terminal, and the context panel. ----
 const screen = page => page.locator('.session-screen')
 const tabs = page => page.getByRole('navigation',{name:'Open sessions'})
 const tabTitles = async page => (await tabs(page).locator('a.tab .name').allInnerTexts()).map(t => t.trim())
 const sidebarRow = (page, title) => page.getByRole('navigation',{name:'Terminal sessions'}).getByRole('button',{name:new RegExp(`^${title}`)}).first()
 const panel = page => page.getByRole('complementary',{name:'Session context'})
 const actions = page => page.getByRole('dialog',{name:'Session actions',exact:true})
 const openActions = async page => {
  if(await actions(page).count()) return
  const exit=screen(page).getByRole('button',{name:'Exit focus mode',exact:true})
  if(await exit.count()) await exit.click()
  await screen(page).getByRole('button',{name:'Session actions',exact:true}).click()
 }
 const closeActions = async page => { if(await actions(page).count()) await actions(page).getByRole('button',{name:'Close Session actions',exact:true}).click() }
 const tuiSelect = page => screen(page).locator('.tui-picker select')
 const tuiPill = page => screen(page).locator('.tui-pill')
 const fact = (page, name) => panel(page).locator('.where div').filter({has:page.locator('dt',{hasText:new RegExp(`^${name}$`)})}).locator('dd').first()

 if (run('opening a row adds a tab; closing a tab never ends the session')) {
  const {context,page,errors,box} = await open()
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  await expect(screen(page).getByRole('heading',{name:'Add browse-v1 protocol',level:1})).toBeVisible()
  expect(await tabTitles(page)).toEqual(['Add browse-v1 protocol'])
  await expect(tabs(page).getByRole('link',{name:/Add browse-v1 protocol/})).toHaveAttribute('aria-current','page')
  // Opening another session from the panel adds its tab and raises it; the page is not reloaded.
  await page.evaluate(() => { window.__same = true })
  await sidebarRow(page, 'Refactor the store layer').click()
  await expect(screen(page).getByRole('heading',{name:'Refactor the store layer',level:1})).toBeVisible()
  expect(await tabTitles(page)).toEqual(['Add browse-v1 protocol','Refactor the store layer'])
  await expect(tabs(page).getByRole('link',{name:/Refactor the store layer/})).toHaveAttribute('aria-current','page')
  // A tab is a link to its session; choosing it switches in place.
  await expect(tabs(page).getByRole('link',{name:/Add browse-v1 protocol/})).toHaveAttribute('href','/sessions?agent=a1&session=s2')
  await tabs(page).getByRole('link',{name:/Add browse-v1 protocol/}).click()
  await expect(screen(page).getByRole('heading',{name:'Add browse-v1 protocol',level:1})).toBeVisible()
  expect(await page.evaluate(() => window.__same)).toBe(true)
  // Closing a tab closes the view only: the session keeps running and nothing is sent to the machine.
  await tabs(page).getByRole('button',{name:'Close Refactor the store layer'}).click()
  expect(await tabTitles(page)).toEqual(['Add browse-v1 protocol'])
  await expect(sidebarRow(page, 'Refactor the store layer')).toBeVisible()
  // Middle-click closes the current tab too; the next tab is shown in its place.
  await sidebarRow(page, 'Speed up the runner pool').click()
  await expect(screen(page).getByRole('heading',{name:'Speed up the runner pool',level:1})).toBeVisible()
  await tabs(page).getByRole('link',{name:/Speed up the runner pool/}).click({button:'middle'})
  expect(await tabTitles(page)).toEqual(['Add browse-v1 protocol'])
  await expect(screen(page).getByRole('heading',{name:'Add browse-v1 protocol',level:1})).toBeVisible()
  expect(box.writes.filter(w => w.kind === 'end' || w.kind === 'archive')).toEqual([])
  expect(box.sessions.every(s => s.state !== 'end_requested')).toBe(true)
  // + asks what to start, the same choice as the New session button, rather than assuming an agent session.
  await tabs(page).getByRole('button',{name:'Open a new session',exact:true}).click()
  const newSession = page.getByRole('region',{name:'New session',exact:true})
  await expect(newSession).toBeVisible()
  await expect(newSession.getByRole('button',{name:'Agent session'})).toBeVisible()
  await expect(newSession.getByRole('button',{name:'Terminal session'})).toBeVisible()
  await newSession.getByRole('button',{name:'← Back',exact:true}).click()
  // Open tabs are kept for this browser tab as ids alone. Return markers store only time and sequence, with ids in their keys.
  const kept = await page.evaluate(() => Object.entries(sessionStorage).filter(([k]) => !k.startsWith('reet-session-visit:')))
  expect(kept.map(([k]) => k.split(':')[0])).toEqual(['reet-session-tabs'])
  for (const id of JSON.parse(kept[0][1])) expect(id).toMatch(/^s\d+$/)
  const stored = await page.evaluate(() => Object.entries(localStorage).map(([k,v]) => k + '=' + v).join('\n'))
  for (const word of ['s1','s2','s4','Refactor','browse','tabs']) expect(stored).not.toContain(word)
  expect(new URL(page.url()).searchParams.get('session')).toBe('s2')
  expect(errors).toEqual([])
  await context.close()
 }

 // Sessions in the terminal client's frame, as a desk is: the panel of machines from the top bar down to the status bar,
 // one row of open sessions, one for the session and its tools, then the terminal.
 const shell = (over={}) => session('sh1','a1','platform shell',5*MIN,{dir:'/home/dev/platform',...over})
 const bar = page => page.locator('.status-bar')
 const machinesOf = page => page.locator('#terminal-sessions').getByRole('region',{name:'Machines'})
 if (run('the terminal client frame')) {
  for (const theme of ['light','dark']) {
   const {context,page,errors} = await open({width:1440,height:900,theme,sessions:[shell(),...sessions()]})
   await page.goto(`${base}/sessions?agent=a1&session=s2`)
   await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
   const top = await page.locator('.pane .xterm-screen').evaluate(el => Math.round(el.getBoundingClientRect().top))
   expect(top, 'terminal text starts at').toBeLessThanOrEqual(150)
   // One toolbar, with the terminal's tools; the terminal draws no header, tools or footer of its own while it is live.
   await expect(page.getByRole('toolbar')).toHaveCount(1)
   const tools = page.getByRole('toolbar',{name:'Terminal tools for Add browse-v1 protocol'})
   for (const name of ['Search','Compose','Saved commands','Recent history']) await expect(tools.getByRole('button',{name,exact:true})).toBeEnabled()
   await expect(page.locator('.terminal-toolbar')).toHaveCount(0)
   await expect(page.locator('.pane > header, .pane > footer')).toHaveCount(0)
   await expect(screen(page).locator('.sub')).toHaveText('Claude Code on studio · sonnet · started 2 hours ago')
   // The status bar: where typing goes, that machine's readings, how approvals are answered, and the connection.
   await expect(bar(page).locator('.host')).toHaveText('studio')
   await expect(bar(page).locator('.folder')).toHaveText('~/.reet/worktrees/reet/reet/0f1e2d3c4b5a6978')
   for (const text of ['CPU 38%','Disk 50%','microVMs 2 of 3']) {
    await expect(bar(page)).toContainText(text)
    await expect(machinesOf(page)).toContainText(text)
   }
   await expect(bar(page)).toContainText('Approvals: Ask me')
   await expect(bar(page)).toContainText('Live')
   const [panelBox,rowBox,barBox] = [await page.locator('#terminal-sessions').boundingBox(), await page.locator('.workspace-toolbar').boundingBox(), await bar(page).boundingBox()]
   expect(Math.abs(panelBox.y-rowBox.y), 'the panel starts level with the row').toBeLessThanOrEqual(1)
   expect(Math.abs(panelBox.y+panelBox.height-barBox.y), 'the panel ends at the status bar').toBeLessThanOrEqual(1)
   expect(rowBox.x, 'the row stands beside the panel').toBeGreaterThanOrEqual(panelBox.x+panelBox.width)
   expect([Math.round(rowBox.height),Math.round((await screen(page).locator('.identity-row').boundingBox()).height),Math.round(barBox.height)]).toEqual([45,44,30])
   // The rest of the terminal's tools are in words in the session's menu, with what the terminal's own header held.
   await page.getByRole('button',{name:'Session actions',exact:true}).click()
   for (const name of ['Earlier output','Copy','Copy the screen','Select text','Paste','Interrupt','Prompts','Appearance','Maximise','Disconnect','Help & shortcuts']) await expect(actions(page).getByRole('button',{name,exact:true})).toBeVisible()
   await actions(page).getByRole('button',{name:'Interrupt',exact:true}).click()
   await expect(actions(page)).toHaveCount(0)
   await expect.poll(() => page.evaluate(() => document.activeElement?.className)).toContain('xterm-helper-textarea')
   // A plain shell has no agent, so nothing about approvals.
   await machinesOf(page).getByRole('button',{name:'Open platform shell'}).click()
   await expect(bar(page).locator('.folder')).toHaveText('~/platform')
   await expect(bar(page)).toContainText('Live')
   await expect(bar(page)).not.toContainText('Approvals')
   await expect(screen(page).locator('.sub')).toHaveText('Shell on studio · started 2 hours ago')
   if (shots) { await mkdir(shots,{recursive:true}); await page.screenshot({path:`${shots}/session-frame-${theme}.png`}) }
   expect(errors).toEqual([])
   await context.close()
  }
 }

 if (run('a terminal says why it stopped, and nothing moves while it reconnects')) {
  const {context,page,errors,box} = await open({width:1440,height:900,sessions:[shell(),...sessions()]})
  await page.goto(`${base}/sessions?agent=a1&session=sh1`)
  const pane = page.locator('.pane'), head = pane.locator(':scope > header')
  await expect(pane).toHaveAttribute('data-connection-state','live')
  const screenBox = () => pane.locator('.xterm-screen').evaluate(el => { const b = el.getBoundingClientRect(); return [Math.round(b.top),Math.round(b.height)] })
  const before = await screenBox()
  // A dropped connection: the word and Retry now stand over the corner, so the shell keeps its size, and it comes back alone.
  let release
  box.hold = new Promise(resolve => { release = resolve })
  await box.sockets.at(-1).close()
  await expect(head.getByRole('button',{name:'Retry now'})).toBeVisible()
  await expect(bar(page)).toContainText('Reconnecting')
  expect(await screenBox()).toEqual(before)
  box.hold = null; release()
  await expect(pane).toHaveAttribute('data-connection-state','live')
  await expect(head).toHaveCount(0)
  expect(await screenBox()).toEqual(before)
  // Coming back asks for one repaint, a row less and then the same size again. Any other size would be a shell resized.
  const rows = await pane.locator('.xterm-rows > div').count()
  await expect.poll(() => box.sockets.at(-1).sizes.map(size => Number(size.split('x')[1]))).toEqual([rows-1,rows])
  // Disconnect is in the menu; the header is back with the way to return.
  await page.getByRole('button',{name:'Session actions',exact:true}).click()
  await actions(page).getByRole('button',{name:'Disconnect',exact:true}).click()
  await expect(head).toContainText('Disconnected')
  // Taken over in another window: the header says so, and Continue here brings it back.
  box.elsewhere.add('sh1')
  await head.getByRole('button',{name:'Reconnect',exact:true}).click()
  await expect(head).toContainText('Open elsewhere')
  await expect(bar(page)).toContainText('Open elsewhere')
  await head.getByRole('button',{name:'Continue here'}).click()
  await expect(pane).toHaveAttribute('data-connection-state','live')
  await expect(head).toHaveCount(0)
  // Maximised it stands alone, so it has its own header and tools until it is put back.
  await pane.locator('.xterm-screen').click()
  await page.keyboard.press('Alt+Shift+M')
  await expect(pane).toHaveClass(/maximised/)
  await expect(head).toBeVisible()
  await expect(pane.locator('.terminal-toolbar')).toBeVisible()
  await page.keyboard.press('Alt+Shift+M')
  await expect(head).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('a machine in the panel opens a shell')) {
  const {context,page,errors,box} = await open({width:1440,height:900,sessions:[shell(),...sessions()]})
  await page.goto(`${base}/sessions?agent=a2&session=s4`)
  const machines = machinesOf(page)
  await expect(machines.getByRole('button',{name:/^New shell on /})).toHaveCount(3)
  // Two quick presses start one shell. With no folder used there yet it opens in the home folder.
  let let_go
  box.starting = new Promise(resolve => { let_go = resolve })
  const server = machines.getByRole('button',{name:'New shell on server'})
  await server.click()
  await expect(server).toHaveAttribute('aria-busy','true')
  await server.click()
  box.starting = null; let_go()
  await expect(page).toHaveURL(/session=made1/)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
  expect(box.creates.map(c => [c.agentId,c.dir ?? ''])).toEqual([['a2','']])
  // Its tab closed, the shell runs on and is found again under its machine.
  await page.getByRole('navigation',{name:'Open sessions'}).getByRole('button',{name:'Close Terminal',exact:true}).click()
  await expect(page).not.toHaveURL(/session=made1/)
  const again = machines.getByRole('list',{name:'Shells on server'}).getByRole('button',{name:'Open Terminal'})
  await again.click()
  await expect(page).toHaveURL(/session=made1/)
  expect(box.writes.filter(w => w.kind === 'end')).toEqual([])
  // A machine used before opens in the folder last used there; when that folder has gone, in the home folder, and says so.
  box.refuse = body => body.dir ? {status:422,json:{error:'That folder is not there any more.',code:'folder_gone'}} : null
  await machines.getByRole('button',{name:'New shell on studio'}).click()
  await expect(page).toHaveURL(/session=made3/)
  expect(box.creates.slice(1).map(c => [c.agentId,c.dir ?? ''])).toEqual([['a1','/home/dev/platform'],['a1','']])
  await expect(page.getByText('That folder could not be opened, so this shell is in the home folder.')).toBeVisible()
  // One that is not connected says why and starts nothing.
  await machines.getByRole('button',{name:'New shell on desk'}).click()
  await expect(page.getByRole('alert')).toContainText('desk')
  expect(box.creates).toHaveLength(3)
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('a panel row gives the title its whole width')) {
  const {context,page,errors} = await open({width:1440,height:900,defaultGroup:true})
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  const row = sidebarRow(page,'Refactor the store layer'), name = row.locator('strong')
  expect(await name.evaluate(el => el.scrollWidth <= el.clientWidth), 'the title is not cut').toBe(true)
  // Running is what the dot says; any other state is in words. The line is one line beside its Terminal mark.
  await expect(row.locator('small')).toHaveText('studio',{ignoreCase:true})
  await expect(row).toHaveAccessibleName(/Running/i)
  await expect(sidebarRow(page,'Docs pass').locator('small')).toContainText('studio · exited',{ignoreCase:true})
  expect((await row.locator('small').boundingBox()).height, 'one line').toBeLessThan(26)
  const [title,facts] = [await name.boundingBox(), await row.locator('small').boundingBox()]
  expect(facts.y, 'machine and state stand under the title').toBeGreaterThanOrEqual(title.y+title.height-1)
  // Where the panel is narrow the mark goes under the machine's name, which is never broken inside a word.
  await page.setViewportSize({width:800,height:1000})
  await expect.poll(async () => (await row.boundingBox()).width).toBeGreaterThan(0)
  await page.addStyleTag({content:'.session-row{max-width:150px}'})
  expect(await row.locator('small').evaluate(el => { const r = document.createRange(); r.selectNodeContents(el); return new Set([...r.getClientRects()].map(b => Math.round(b.top))).size }), 'the machine is on one line').toBe(1)
  // A state is read whole there: the machine gives way to it.
  expect(await sidebarRow(page,'Docs pass').locator('.word').evaluate(el => el.scrollWidth <= el.clientWidth), 'the state is not cut').toBe(true)
  // Its menu button waits for the pointer or the keyboard, and takes no room from the title.
  const menu = page.getByRole('button',{name:'Actions for Refactor the store layer'})
  await expect(menu).toHaveCSS('opacity','0')
  await row.hover()
  await expect(menu).toHaveCSS('opacity','1')
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('the row acts on the main terminal while one is open beside it')) {
  const {context,page,errors,box} = await open({width:1440,height:900,sessions:[shell(),...sessions()]})
  await context.grantPermissions(['clipboard-read','clipboard-write'])
  await page.goto(`${base}/sessions?agent=a1&session=sh1`)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
  await page.getByRole('button',{name:'Session actions',exact:true}).click()
  await actions(page).getByRole('button',{name:'Terminal beside'}).click()
  const beside = page.locator('.side-terminal .pane')
  await expect(beside).toHaveAttribute('data-connection-state','live')
  await expect(beside.locator('.terminal-toolbar')).toBeVisible()
  await beside.locator('.xterm-screen').click()
  await page.evaluate(() => navigator.clipboard.writeText('uptime'))
  await page.getByRole('button',{name:'Session actions',exact:true}).click()
  await actions(page).getByRole('button',{name:'Paste',exact:true}).click()
  const typed = id => box.sockets.filter(s => s.session === id).map(s => s.typed).join('')
  await expect.poll(() => typed('sh1')).toContain('uptime')
  expect(typed('made1')).not.toContain('uptime')
  await expect(bar(page).locator('.folder')).toHaveText('~/platform')
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('ninth tab drops the oldest')) {
  const nine = Array.from({length:9}, (_, i) => session(`n${i+1}`,'a1',`Task ${i+1}`,(i+1)*MIN,{tool:'claude'}))
  const {context,page,errors} = await open({sessions:nine})
  await page.goto(`${base}/sessions?agent=a1&session=n1`)
  await expect(screen(page).getByRole('heading',{name:'Task 1',level:1})).toBeVisible()
  for (let i = 2; i <= 9; i++) {
   await sidebarRow(page, `Task ${i}`).click()
   await expect(screen(page).getByRole('heading',{name:`Task ${i}`,level:1})).toBeVisible()
  }
  expect(await tabTitles(page)).toEqual(['Task 2','Task 3','Task 4','Task 5','Task 6','Task 7','Task 8','Task 9'])
  // Opening one that already has a tab raises it; it is not added twice.
  await sidebarRow(page, 'Task 4').click()
  expect(await tabTitles(page)).toHaveLength(8)
  await expect(tabs(page).getByRole('link',{name:/Task 4/})).toHaveAttribute('aria-current','page')
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('context panel shows machine, project, branch, worktree')) {
  const {context,page,errors} = await open({touch:true})
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  await expect(panel(page)).toBeVisible()
  await expect(panel(page).getByRole('heading',{name:"Where it's working"})).toBeVisible()
  await expect(fact(page,'Machine')).toHaveText(/^studio\s*●\s*online$/)
  await expect(fact(page,'Project')).toHaveText('reet')
  await expect(fact(page,'Branch').locator('.mono')).toHaveText('reet/reet-0f1e2d3c4b5a6978')
  await expect(fact(page,'Worktree')).toHaveText('Own worktree')
  // Skills on this machine: the fleet card's line, and Manage opens that machine's skills.
  await panel(page).getByText('Skills & session decisions',{exact:true}).click()
  await expect(panel(page).locator('.skills-line')).toHaveText(/skills in sync · connector seen 3 min ago/)
  await expect(panel(page).getByRole('link',{name:'Manage skills on studio'})).toHaveAttribute('href','/skills')
  // A session in the project's own checkout, on another machine, with no branch recorded.
  await sidebarRow(page, 'Speed up the runner pool').click()
  await expect(fact(page,'Machine')).toHaveText(/^server\s*●\s*online$/)
  await expect(fact(page,'Project')).toHaveText('site')
  await expect(fact(page,'Branch').locator('.mono')).toHaveText('Not recorded')
  await expect(fact(page,'Worktree')).toHaveText('Shared checkout')
  await panel(page).getByText('Skills & session decisions',{exact:true}).click()
  await expect(panel(page).locator('.skills-line')).toHaveText('Not checked')
  // An offline machine is named so, never as reporting.
  await sidebarRow(page, 'Review code').click()
  await expect(fact(page,'Machine')).toHaveText(/^desk\s*●\s*offline$/)
  await expect(panel(page)).not.toContainText(/verified|healthy/i)
  // Under 1100 px the panel waits behind Details (a 44 px target).
  await page.setViewportSize({width:834,height:1112})
  await expect(panel(page)).toBeHidden()
  const details = page.getByRole('button',{name:'Session details panel',exact:true})
  await expect(details).toHaveAttribute('aria-expanded','false')
  expect((await details.boundingBox()).height).toBeGreaterThanOrEqual(44)
  await details.click()
  await expect(panel(page)).toBeVisible()
  await expect(details).toHaveAttribute('aria-expanded','true')
  await page.keyboard.press('Escape')
  await expect(panel(page)).toBeHidden()
  await expect(details).toBeFocused()
  // Over the terminal the panel has its own Close details (it covers the header's Details).
  await details.click()
  await panel(page).getByRole('button',{name:'Close details'}).click()
  await expect(panel(page)).toBeHidden()
  await expect(details).toBeFocused()
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('changed files fetched once and on refresh')) {
  const {context,page,errors,box} = await open()
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  await panel(page).getByRole('tab',{name:'Changes',exact:true}).click()
  const files = panel(page).getByRole('region',{name:'Changed files'})
  await expect(files.locator('li')).toHaveCount(20)
  await expect(files.locator('li').first()).toHaveText('internal/terminalproto/browse.go')
  await expect(files.locator('.total')).toHaveText('23')
  await expect(files).toContainText('and 3 more not listed.')
  expect(box.status).toEqual([{agentId:'a1',project:'reet',repo:'reet',run:'0f1e2d3c4b5a6978'}])
  // The workspace reads the sessions again (as it does every 15 seconds); the changed files are not read again.
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await page.waitForTimeout(400)
  expect(box.status).toHaveLength(1)
  await files.getByRole('button',{name:'Refresh changed files'}).click()
  await expect.poll(() => box.status.length).toBe(2)
  // A session outside a worktree lists nothing and reads nothing.
  await sidebarRow(page, 'Speed up the runner pool').click()
  await panel(page).getByRole('tab',{name:'Changes',exact:true}).click()
  await expect(panel(page).getByRole('region',{name:'Changed files'})).toContainText('Update reet on this machine to inspect changes in the checkout.')
  await page.waitForTimeout(300)
  expect(box.status).toHaveLength(2)
  expect(errors).toEqual([])
  await context.close()
 }

 // The listing names a session's worktree only later (an older listing, or the connector catching up): the panel follows it,
 // reading the changed files once when the worktree can first be named, and not again on later listings.
 if (run('changed files follow a worktree named later')) {
  const early = sessions().map(x => x.id === 's2' ? {...x, worktreeRepo:'', worktreeBranch:''} : x)
  const {context,page,errors,box} = await open({sessions:early})
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  await panel(page).getByRole('tab',{name:'Changes',exact:true}).click()
  const files = panel(page).getByRole('region',{name:'Changed files'})
  await expect(files).toContainText("reet can't name this worktree")
  expect(box.status).toHaveLength(0)
  box.sessions = sessions()
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await expect(files.locator('li')).toHaveCount(20)
  expect(box.status).toEqual([{agentId:'a1',project:'reet',repo:'reet',run:'0f1e2d3c4b5a6978'}])
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await page.waitForTimeout(400)
  expect(box.status).toHaveLength(1)
  expect(errors).toEqual([])
  await context.close()
 }

 // A tab's close button says what closing it does: a live session keeps running, a finished one stays in its history.
 if (run('close tooltips follow the state')) {
  const {context,page,errors} = await open()
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  await sidebarRow(page, 'Docs pass').click()
  await expect(tabs(page).getByRole('button',{name:'Close Add browse-v1 protocol'})).toHaveAttribute('title','Close the tab (the session keeps running)')
  await expect(tabs(page).getByRole('button',{name:'Close Docs pass'})).toHaveAttribute('title','Close the tab (the session stays in its history)')
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('view switch says why it is disabled')) {
  const {context,page,errors} = await open({sessions:[...sessions(), ...opencodeSessions()], machines:switchMachines()})
  // An OpenCode session started in the OpenCode TUI has no conversation for Gaffer to load, so no switch is offered.
  await page.goto(`${base}/sessions?agent=a1&session=s7`)
  await openActions(page)
  await expect(tuiSelect(page)).toHaveCount(0)
  const label = tuiPill(page)
  await expect(label).toHaveText('OpenCode TUI')
  await expect(label).toHaveAttribute('title','This session started in the agent’s TUI, so a chat cannot pick up its conversation.')
  // One reet started and switched to the OpenCode TUI can go back.
  await closeActions(page)
  await sidebarRow(page, 'Chat moved to the OpenCode TUI').click()
  await openActions(page)
  await expect(tuiSelect(page)).toHaveValue('terminal')
  await expect(tuiSelect(page)).toBeEnabled()
  // A Claude Code session started in its TUI has no conversation for Gaffer to load.
  await closeActions(page)
  await sidebarRow(page, 'Add browse-v1 protocol').click()
  await openActions(page)
  await expect(tuiSelect(page)).toHaveCount(0)
  const other = tuiPill(page)
  await expect(other).toHaveText('Claude Code TUI')
  await expect(other).toHaveAttribute('title','This session started in the agent’s TUI, so a chat cannot pick up its conversation.')
  await expect(page.locator('.pane')).toBeVisible()
  // The header: agent · model · started, the state in words with its source, and no step count or progress bar (R10).
  await expect(screen(page).locator('.sub')).toHaveText('Claude Code on studio · sonnet · started 2 hours ago')
  const pill = screen(page).locator('.pill')
  await expect(pill).toContainText('Running')
  await expect(pill).toHaveAttribute('title',"From the session's state")
  await expect(screen(page).locator('progress, [role=progressbar]')).toHaveCount(0)
  await expect(screen(page)).not.toContainText(/Step \d/)
  await expect(screen(page).getByRole('group',{name:'Approvals'})).toHaveCount(0)
  await expect(bar(page).locator('.approvals')).toHaveText('Approvals: Ask me')
  await expect(panel(page).locator('.decisions')).toHaveText('Asked in the terminal.')
  // Management actions remain reachable in the named actions sheet.
  await expect(screen(page).getByRole('button',{name:'Rename…',exact:true})).toBeVisible()
  await expect(screen(page).getByRole('button',{name:'Copy branch',exact:true})).toBeVisible()
  await expect(screen(page).getByRole('button',{name:'End session…',exact:true})).toBeVisible()
  await expect(screen(page).getByRole('button',{name:'Check and remove worktree…',exact:true})).toBeDisabled()
  await screen(page).getByRole('button',{name:'Rename…',exact:true}).click()
  await expect(page.getByRole('dialog',{name:'Rename session'})).toBeVisible()
  await page.keyboard.press('Escape')
  expect(errors).toEqual([])
  await context.close()
 }

 // Phones use the same visible interface control, including the reason an action is unavailable.
 if (run('phone interface control says why switching is disabled')) {
  const {context,page,errors,box} = await open({width:390, height:844, touch:true, sessions:[...sessions(), ...opencodeSessions()], machines:switchMachines()})
  await page.goto(`${base}/sessions?agent=a1&session=s7`)
  await openActions(page)
  await expect(tuiSelect(page)).toHaveCount(0)
  const item = tuiPill(page)
  await expect(item).toBeVisible()
  await expect(item).toHaveText('OpenCode TUI')
  await expect(item).toHaveAttribute('title','This session started in the agent’s TUI, so a chat cannot pick up its conversation.')
  await page.goto(`${base}/sessions?agent=a1&session=s8`)
  await openActions(page)
  const offered = tuiSelect(page)
  await expect(offered).toBeVisible()
  await expect(offered).toBeEnabled()
  await expect(offered).toHaveValue('terminal')
  await offered.selectOption('chat')
  await expect(page.getByRole('alertdialog',{name:'Switch to the chat?'})).toBeVisible()
  expect(box.writes.filter(w => w.kind === 'mode')).toEqual([])
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('active session controls stay visible across devices')) {
  for (const theme of ['light','dark']) for (const [width,height,touch] of [[1360,900,false],[768,1024,true],[390,844,true],[320,740,true],[844,390,true]]) {
   const {context,page,errors} = await open({width,height,touch,theme,sessions:[...sessions(),...opencodeSessions()],machines:switchMachines(),chat:true,sessionFocus:'default'})
   await page.goto(`${base}/sessions?agent=a1&session=s9`)
   // A phone opens a Gaffer chat in super focus; the ordinary session controls wait behind Exit focus.
   if (width <= 650 || (height <= 500 && touch)) {
    await expect(screen(page)).toHaveClass(/focus/)
    const exitFocus = screen(page).getByRole('button',{name:'Exit focus mode',exact:true})
    await expect(exitFocus).toBeVisible()
    await exitFocus.click()
    await expect(screen(page)).not.toHaveClass(/focus/)
   }
   await openActions(page)
   const head = screen(page).locator('.head')
   const tools = actions(page)
   await expect(tools.getByRole('button',{name:'Theatre view',exact:true})).toBeVisible()
   await expect(page.getByRole('button',{name:'Theatre view',exact:true})).toHaveCount(1)
   await expect(tools.getByLabel('Session interface',{exact:true})).toBeVisible()
   await expect(tools.getByRole('group',{name:'Approvals'})).toBeVisible()
   await expect(tools.getByRole('button',{name:'Terminal here',exact:true})).toBeVisible()
   await page.waitForFunction(() => window.__chatStream)
   const original = await page.evaluate(() => {window.__originalChat=window.__chatStream;return !!window.__originalChat})
   expect(original).toBe(true)
   await tools.getByRole('button',{name:'Theatre view',exact:true}).click()
   await expect(head.getByRole('button',{name:'Session actions',exact:true})).toBeFocused()
   await openActions(page)
   const exit = tools.getByRole('button',{name:'Exit theatre view',exact:true})
   await expect(exit).toHaveAttribute('aria-pressed','true')
   expect(await page.evaluate(() => window.__originalChat === window.__chatStream)).toBe(true)
   // Management actions are direct toolbar buttons now.
   await expect(tools.getByRole('button',{name:'Rename…',exact:true})).toBeVisible()
   await expect(tools.getByRole('button',{name:'End session…',exact:true})).toBeVisible()
   await exit.click()
   await openActions(page)
   await expect(tools.getByRole('button',{name:'Theatre view',exact:true})).toHaveAttribute('aria-pressed','false')
   expect(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth)).toBe(false)
   for (const button of await head.getByRole('button').all()) {
    if (!await button.isVisible()) continue
    const bounds=await button.boundingBox()
    expect(bounds.x).toBeGreaterThanOrEqual(0)
    expect(bounds.x+bounds.width).toBeLessThanOrEqual(width+1)
    if (touch) expect(bounds.height).toBeGreaterThanOrEqual(44)
   }
   if (shots && [1360,390,768].includes(width)) {await mkdir(shots,{recursive:true});await page.screenshot({path:`${shots}/session-actions-${theme}-${width}.png`,fullPage:true})}
   expect(errors).toEqual([])
   await context.close()
  }
 }

 if (run('toggle switches a live chat to the OpenCode TUI and back')) {
  // The chat reports a finished turn; once in the OpenCode TUI the row's word comes from terminal activity.
  const {context,page,errors,box} = await open({sessions:[...sessions(), ...opencodeSessions().map(x => x.id === 's9' ? {...x, model:'gpt-5.5', attention:'quiet', attentionSource:'chat'} : x)], machines:switchMachines(), chat:true})
  // The switch is held until the test lets it finish, as the machine takes its time stopping one process and starting the other.
  let finish
  box.mode = () => new Promise(resolve => { finish = resolve })
  await page.goto(`${base}/sessions?agent=a1&session=s9`)
  await openActions(page)
  const tui = tuiSelect(page)
  await expect(tui).toHaveValue('chat')
  await expect(page.locator('.chat-pane')).toBeVisible()
  await expect(page.locator('.pane')).toHaveCount(0)
  await expect(screen(page).getByRole('group',{name:'Approvals'})).toBeVisible()
  const pill = screen(page).locator('.pill')
  await expect(pill).toHaveText(/^Finished\W*from the chat$/)
  // The session panel says the same: a quiet chat is a finished turn, though its session is open.
  const quietRow = page.locator('aside#terminal-sessions').getByRole('button',{name:/^Chat about the store on studio/})
  await expect(quietRow).toHaveAccessibleName(/, Finished$/)
  await expect(quietRow.locator('.status-tick')).toBeVisible()
  await expect(tui).toBeEnabled()
  await tui.selectOption('terminal')
  const dialog = page.getByRole('alertdialog',{name:'Switch to the OpenCode TUI?'})
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('reet stops the chat and starts the OpenCode TUI')
  await expect(dialog).toContainText('scrollback is not kept')
  await expect(dialog).toContainText('a few minutes')
  // Cancel sends nothing and gives focus back.
  await dialog.getByRole('button',{name:'Cancel'}).click()
  await expect(dialog).toBeHidden()
  await expect(tui).toBeFocused()
  expect(box.writes.filter(w => w.kind === 'mode')).toEqual([])
  await tui.selectOption('terminal')
  await dialog.getByRole('button',{name:'Switch to the OpenCode TUI'}).click()
  await expect(dialog).toBeHidden()
  // While the machine works, the switch says so and waits: another pick sends nothing.
  await expect(screen(page).getByRole('status').first()).toContainText('Switching to the OpenCode TUI…')
  await expect(tuiSelect(page)).toHaveAttribute('aria-disabled','true')
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  await expect.poll(() => box.writes.filter(w => w.kind === 'mode').length).toBe(1)
  expect(box.writes.find(w => w.kind === 'mode')).toEqual({kind:'mode',id:'s9',body:{mode:'terminal',trust:false}})
  box.sessions = box.sessions.map(x => x.id === 's9' ? {...x, structured:false, attention:'working', attentionSource:'terminal'} : x)
  finish({status:204, body:''})
  // The pane swaps to the OpenCode TUI's terminal and the switch follows.
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
  await expect(tuiSelect(page)).toHaveValue('terminal')
  await expect(tuiSelect(page)).toBeEnabled()
  // The status pill follows the row the switch read again: its word now comes from the terminal.
  await expect(pill).toHaveText(/^Working\W*from terminal activity$/)
  // The Approvals line and the decisions follow the new mode: the terminal's own line, asked in the terminal.
  await expect(screen(page).getByRole('group',{name:'Approvals'})).toHaveCount(0)
  await expect(bar(page).locator('.approvals')).toHaveText('Approvals: Ask me')
  await expect(panel(page).locator('.decisions')).toHaveText('Asked in the terminal.')
  // And back: Gaffer loads the conversation again.
  box.mode = null
  box.sessions = box.sessions.map(x => x.id === 's9' ? {...x, attention:'quiet', attentionSource:'chat'} : x)
  await tuiSelect(page).selectOption('chat')
  const back = page.getByRole('alertdialog',{name:'Switch to the chat?'})
  await expect(back).toContainText('scrollback is not kept')
  await expect(back).not.toContainText('ends if reet')
  await expect(back).toContainText('The chat opens on gpt-5.5')
  await back.getByRole('button',{name:'Switch to the chat'}).click()
  await expect(tuiSelect(page)).toHaveValue('chat')
  await expect(page.locator('.chat-pane')).toBeVisible()
  await expect(page.locator('.pane')).toHaveCount(0)
  await expect(panel(page).locator('.decisions')).toHaveText('Asked in the chat: Allow once or Deny.')
  await expect(screen(page).getByRole('group',{name:'Approvals'})).toBeVisible()
  await expect(pill).toHaveText(/^Finished\W*from the chat$/)
  expect(box.writes.filter(w => w.kind === 'mode').map(w => w.body)).toEqual([{mode:'terminal',trust:false},{mode:'chat',trust:false}])
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('a project that does not allow YOLO keeps a live chat from turning it on, never from turning it off')) {
  for (const [width, theme] of [[1536,'light'],[1536,'dark'],[390,'light'],[390,'dark']]) {
   const chats = opencodeSessions().map(s => ({...s, projectId:'p1'}))
   const {context,page,errors} = await open({width, theme, touch:width === 390, sessions:[...sessions(), ...chats], projects:projects().map(p => p.id === 'p1' ? {...p, noYolo:true} : p), chat:true,
    machines:switchMachines().map(m => m.agentId === 'a1' ? {...m, capabilities:{...m.capabilities, yolo:true}} : m)})
   const modes = []
   await page.route('**/api/v2/settings/yolo', route => route.fulfill({json:{allowed:true}}))
   await page.route('**/chat/approval-mode', route => { modes.push(route.request().postDataJSON().mode); return route.fulfill({status:204, body:''}) })
   await page.goto(`${base}/sessions?agent=a1&session=s9`)
   const approvals = screen(page).getByRole('group',{name:'Approvals'})
   await openActions(page)
   await approvals.getByRole('button',{name:'YOLO',exact:true}).click()
   const dialog = page.getByRole('alertdialog',{name:'Turn on YOLO for this session?'})
   await expect(dialog.locator('.gates li.bad')).toHaveText(/reet allows YOLO\s*reet does not allow YOLO\./)
   await expect(dialog.getByRole('button',{name:'Turn on YOLO',exact:true})).toBeDisabled()
   expect(await noSideScroll(page)).toBe(true)
   if (shots) { await mkdir(shots,{recursive:true}); await page.screenshot({path:`${shots}/no-yolo-session-${width}-${theme}.png`, animations:'disabled'}) }
   await dialog.getByRole('button',{name:'Keep asking me',exact:true}).click()
   expect(modes).toEqual([])
   // One already on YOLO when the project was changed can still be put on Ask me.
   chats[2].yolo = true
   await page.route('**/api/v2/terminal/sessions', route => route.fulfill({json:{sessions:chats}}))
   await page.reload()
   await openActions(page)
   await approvals.getByRole('button',{name:'Ask me',exact:true}).click()
   await expect.poll(() => modes).toEqual(['ask'])
   expect(errors).toEqual([])
   await context.close()
  }
 }

 if (run('a Codex chat on YOLO needs an explicit yes before its terminal runs without the sandbox')) {
  const codexChat = session('s10','a1','Codex chat on YOLO',6*MIN,{tool:'codex',dir:'/home/dev/reet',structured:true,yolo:true,acpSessionId:'0199a213-81c0-7800-8aa1-bbab2a035a53'})
  const machines = switchMachines().map(m => m.agentId === 'a1' ? {...m, capabilities:{...m.capabilities, sessionModeAgents:true, acpAgents:[{tool:'codex',adapter:'codex-acp',state:'available',history:true,approval:true,modes:['read-only','agent']}]}} : m)
  const {context,page,errors,box} = await open({sessions:[...sessions(), codexChat], machines, chat:true})
  box.mode = () => Promise.resolve({status:204, body:''})
  await page.goto(`${base}/sessions?agent=a1&session=s10`)
  await openActions(page)
  await tuiSelect(page).selectOption('terminal')
  const dialog = page.getByRole('alertdialog',{name:'Switch to the Codex TUI?'})
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('turns Codex’s sandbox off')
  const confirm = dialog.getByRole('button',{name:'Switch to the Codex TUI'})
  await expect(confirm).toBeDisabled()
  // Cancelling sends nothing.
  await dialog.getByRole('button',{name:'Cancel'}).click()
  await expect(dialog).toBeHidden()
  expect(box.writes.filter(w => w.kind === 'mode')).toEqual([])
  await tuiSelect(page).selectOption('terminal')
  await dialog.getByRole('checkbox',{name:'I understand Codex will run without its sandbox.'}).check()
  await expect(confirm).toBeEnabled()
  await confirm.click()
  await expect.poll(() => box.writes.filter(w => w.kind === 'mode').length).toBe(1)
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('a Codex chat that is not on YOLO switches without the sandbox warning')) {
  const codexChat = session('s10','a1','Codex chat',6*MIN,{tool:'codex',dir:'/home/dev/reet',structured:true,acpSessionId:'0199a213-81c0-7800-8aa1-bbab2a035a53'})
  const machines = switchMachines().map(m => m.agentId === 'a1' ? {...m, capabilities:{...m.capabilities, sessionModeAgents:true, acpAgents:[{tool:'codex',adapter:'codex-acp',state:'available',history:true,approval:true,modes:['read-only','agent']}]}} : m)
  const {context,page,errors} = await open({sessions:[...sessions(), codexChat], machines, chat:true})
  await page.goto(`${base}/sessions?agent=a1&session=s10`)
  await openActions(page)
  await tuiSelect(page).selectOption('terminal')
  const dialog = page.getByRole('alertdialog',{name:'Switch to the Codex TUI?'})
  await expect(dialog).toBeVisible()
  await expect(dialog).not.toContainText('sandbox')
  await expect(dialog.getByRole('button',{name:'Switch to the Codex TUI'})).toBeEnabled()
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('switch is disabled while an approval card waits')) {
  const {context,page,errors,box} = await open({sessions:[...sessions(), ...opencodeSessions()], machines:switchMachines(), chat:true})
  await page.goto(`${base}/sessions?agent=a1&session=s9`)
  await openActions(page)
  await expect(tuiSelect(page)).toBeEnabled()
  await page.waitForFunction(() => !!window.__chatStream)
  await page.evaluate(() => window.__chatStream.emit('chat', {seq:1, kind:'permission', permissionId:'p1', toolCallId:'c1', title:'Run the tests', toolKind:'execute', command:'go test ./...'}))
  await expect(page.getByRole('button',{name:'Allow once',exact:true})).toBeVisible()
  await expect(tuiSelect(page)).toHaveCount(0)
  await expect(tuiPill(page)).toHaveAttribute('title','Wait for the agent to finish or answer what it is asking.')
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  // Answered, the chat is idle again and the switch is offered.
  await page.evaluate(() => window.__chatStream.emit('chat', {seq:2, kind:'permission_resolved', permissionId:'p1', allow:false}))
  await expect(tuiSelect(page)).toBeEnabled()
  // A turn that is running holds it too.
  await page.evaluate(() => window.__chatStream.emit('chat', {seq:3, kind:'status', state:'working'}))
  await expect(tuiSelect(page)).toHaveCount(0)
  await page.evaluate(() => window.__chatStream.emit('chat', {seq:4, kind:'status', state:'idle'}))
  await expect(tuiSelect(page)).toBeEnabled()
  expect(box.writes.filter(w => w.kind === 'mode')).toEqual([])
  expect(errors).toEqual([])
  await context.close()
 }

 // D1: a chat whose stream has not replayed yet has not said whether it is busy: the row's word holds the switch until it has.
 if (run('switch waits for the chat stream before trusting its word')) {
  const BUSY = 'Wait for the agent to finish or answer what it is asking.'
  const {context,page,errors,box} = await open({sessions:[...sessions(), ...opencodeSessions().map(x => x.id === 's9' ? {...x, attention:'waiting', attentionSource:'chat'} : x)], machines:switchMachines(), chat:true, chatHold:true})
  await page.goto(`${base}/sessions?agent=a1&session=s9`)
  await openActions(page)
  await expect(page.locator('.chat-pane')).toBeVisible()
  await page.waitForFunction(() => !!window.__chatStream)
  await expect(tuiSelect(page)).toHaveCount(0)
  await expect(tuiPill(page)).toHaveAttribute('title', BUSY)
  // From here on, any moment the switch is offered is recorded: the replay of the waiting approval must never let it go.
  await screen(page).locator('.session-tools').evaluate(tools => {
   window.__offered = false
   new MutationObserver(() => { if (tools.querySelector('.tui-picker select')) window.__offered = true }).observe(tools, {subtree:true, childList:true, attributes:true})
  })
  await page.waitForTimeout(200)
  await page.evaluate(() => window.__chatStream.start({seq:1, kind:'permission', permissionId:'p1', toolCallId:'c1', title:'Run the tests', toolKind:'execute', command:'go test ./...'}))
  await expect(page.getByRole('button',{name:'Allow once',exact:true})).toBeVisible()
  await page.waitForTimeout(200)
  expect(await page.evaluate(() => window.__offered)).toBe(false)
  await expect(tuiSelect(page)).toHaveCount(0)
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  // Once the chat has replayed, its own word wins: answered, it is idle and the switch is offered.
  await page.evaluate(() => window.__chatStream.emit('chat', {seq:2, kind:'permission_resolved', permissionId:'p1', allow:false}))
  await expect(tuiSelect(page)).toBeEnabled()
  expect(box.writes.filter(w => w.kind === 'mode')).toEqual([])
  expect(errors).toEqual([])
  await context.close()
 }

 // A turn that ended with work it started still running does not hold the switch back: the dialog says how much will stop.
 if (run('a chat holding work can switch, and the dialog says what will stop')) {
  for (const [width,height,theme,touch] of [[1280,900,'light',false],[390,844,'dark',true]]) {
   const {context,page,errors,box} = await open({width,height,theme,touch,sessions:[...sessions(), ...opencodeSessions().map(x => x.id === 's9' ? {...x, attention:'working', attentionSource:'chat', chatStatus:'background', heldSince:Date.now()-5*MIN} : x)], machines:switchMachines(), chat:true, chatHold:true})
   const dialog = page.getByRole('alertdialog',{name:'Switch to the OpenCode TUI?'})
   const ask = async () => { await tuiSelect(page).selectOption('terminal'); await expect(dialog).toBeVisible() }
   const cancel = async () => { await dialog.getByRole('button',{name:'Cancel'}).click(); await expect(dialog).toBeHidden() }
   await page.goto(`${base}/sessions?agent=a1&session=s9`)
   await openActions(page)
   await page.waitForFunction(() => !!window.__chatStream)
   // Before the chat has replayed, only the list knows work is running: the switch is offered and says so, without a count.
   await expect(tuiSelect(page)).toBeEnabled()
   await ask()
   await expect(dialog.locator('li').first()).toHaveText('Work the agent started in the background is still running, and will stop.')
   await cancel()
   // The open chat has the count: one task, then three.
   await page.evaluate(() => window.__chatStream.start({seq:1, kind:'user', text:'run the suite'}, {seq:2, kind:'status', state:'idle', background:1}))
   await expect(page.locator('.conversation-status')).toHaveAttribute('data-phase', 'background')
   await expect(tuiSelect(page)).toBeEnabled()
   await ask()
   await expect(dialog.locator('li').first()).toHaveText('1 task the agent started in the background is still running, and will stop.')
   await cancel()
   await page.evaluate(() => window.__chatStream.emit('chat', {seq:3, kind:'status', state:'idle', background:3}))
   await ask()
   await expect(dialog.locator('li').first()).toHaveText('3 tasks the agent started in the background are still running, and will stop.')
   // The line is the first thing a person reads in the terms, and the dialog stays inside the screen.
   const bounds = await dialog.locator('.box').boundingBox()
   expect(bounds.x).toBeGreaterThanOrEqual(0)
   expect(bounds.x + bounds.width).toBeLessThanOrEqual(width + 1)
   expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), `the dialog at ${width}px does not scroll sideways`).toBe(true)
   await cancel()
   expect(box.writes.filter(w => w.kind === 'mode')).toEqual([])
   // Confirming sends the switch: nothing refuses it.
   await ask()
   await dialog.getByRole('button',{name:'Switch to the OpenCode TUI'}).click()
   await expect.poll(() => box.writes.filter(w => w.kind === 'mode').length).toBe(1)
   expect(box.writes.find(w => w.kind === 'mode')).toEqual({kind:'mode',id:'s9',body:{mode:'terminal',trust:false}})
   expect(errors).toEqual([])
   await context.close()
  }
  // A chat with nothing held gets the dialog it had: no line about background work.
  const {context,page,errors} = await open({sessions:[...sessions(), ...opencodeSessions().map(x => x.id === 's9' ? {...x, attention:'quiet', attentionSource:'chat'} : x)], machines:switchMachines(), chat:true, chatHold:true})
  await page.goto(`${base}/sessions?agent=a1&session=s9`)
  await openActions(page)
  await page.waitForFunction(() => !!window.__chatStream)
  await page.evaluate(() => window.__chatStream.start({seq:1, kind:'user', text:'run the suite'}, {seq:2, kind:'status', state:'idle'}))
  await tuiSelect(page).selectOption('terminal')
  const plain = page.getByRole('alertdialog',{name:'Switch to the OpenCode TUI?'})
  await expect(plain).toBeVisible()
  await expect(plain).not.toContainText('in the background')
  await expect(plain.locator('li').first()).toContainText('anything the agent was doing in the chat is stopped with it')
  expect(errors).toEqual([])
  await context.close()
 }

 // Which interface a session is in: one mark, the word Chat or Terminal, beside its name in the Sessions list, the workspace's
 // sessions panel and Home's list. A plain shell has none. It never moves the name off a row or the page sideways.
 if (run('every list says whether a session is a chat or a terminal')) {
  const LONG = 'Rework the whole session list so a very long title keeps its mark in view on a phone, and again on a desktop where the row is wide, so that the name has to clip with an ellipsis'
  for (const [width,height,theme,touch] of [[1280,900,'light',false],[390,844,'dark',true]]) {
   const phone = width <= 650
   const long = session('sl','a1',LONG,4*MIN,{tool:'opencode',structured:true,acpSessionId:'ses_long',attention:'quiet',attentionSource:'chat'})
   const {context,page,errors} = await open({width,height,theme,touch,sessions:[...sessions(), ...opencodeSessions(), long],machines:switchMachines(),chat:true,sessionFocus:phone ? false : 'default'})
   const noSideways = async where => expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), `${where} at ${width}px does not scroll sideways`).toBe(true)
   const TITLES = {Chat:'This session is a chat', Terminal:'This session is the agent’s own terminal'}
   const marked = async (row, word, where) => {
    await expect(row.locator('.iface'), `${where}: ${word} mark`).toHaveText(word)
    await expect(row.locator('.iface')).toBeVisible()
    await expect(row.locator('.iface')).toHaveAttribute('title', TITLES[word])
    const [mark, line] = [await row.locator('.iface').boundingBox(), await row.boundingBox()]
    expect(mark.x + mark.width, `${where}: mark inside the row at ${width}px`).toBeLessThanOrEqual(line.x + line.width + 1)
   }
   // A long title clips with an ellipsis; the mark sits beside or below the clipping element, whole and in view, never inside it.
   const besideName = async (row, name, where) => {
    const title = row.locator(name), mark = row.locator('.iface')
    if (phone && where === 'Home') {
     // Home gives the name two lines on phones before clipping it vertically.
     expect(await title.evaluate(el => el.scrollHeight > el.clientHeight && getComputedStyle(el).webkitLineClamp === '2')).toBe(true)
    } else {
     expect(await title.evaluate(el => el.scrollWidth > el.clientWidth), `${where}: the long title is clipped at ${width}px`).toBe(true)
    }
    expect(await mark.evaluate((el, name) => !el.closest(name), name), `${where}: the mark is not inside the clipped name`).toBe(true)
    const [t, m] = [await title.boundingBox(), await mark.boundingBox()]
    if (phone && where === 'Home') expect(m.y, 'Home: the mark sits below the two-line title').toBeGreaterThanOrEqual(t.y + t.height - 1)
    else expect(m.x, `${where}: the mark starts after the name's box at ${width}px`).toBeGreaterThanOrEqual(t.x + t.width - 1)
    expect(m.width, `${where}: the mark keeps its width at ${width}px`).toBeGreaterThan(30)
    const line = await row.boundingBox()
    expect(m.x + m.width, `${where}: the whole mark is inside the row at ${width}px`).toBeLessThanOrEqual(line.x + line.width + 1)
   }
   // The Sessions list.
   await page.goto(`${base}/sessions?view=list`)
   await expect(rows(page).first()).toBeVisible()
   await marked(rows(page).filter({hasText:'Chat about the store'}), 'Chat', 'Sessions list')
   await marked(rows(page).filter({hasText:'Chat moved to the OpenCode TUI'}), 'Terminal', 'Sessions list')
   await marked(rows(page).filter({hasText:'Refactor the store layer'}), 'Terminal', 'Sessions list')
   await expect(rows(page).filter({hasText:'Shell'}).locator('.iface')).toHaveCount(0)
   await expect(rows(page).filter({hasText:'Chat about the store'}).locator('.title')).toHaveText('Chat about the store')
   await noSideways('Sessions list')
   // Home's list.
   await page.goto(`${base}/`)
   await page.getByRole('group',{name:'Home view',exact:true}).getByRole('button',{name:'List',exact:true}).click()
   const flight = page.getByRole('region',{name:'Continue working',exact:true})
   const more = flight.getByRole('button',{name:/^Show \d+ more/})
   if (await more.count()) await more.click()
   await marked(flight.locator('li[data-status]').filter({hasText:'Chat about the store'}), 'Chat', 'Home')
   await marked(flight.locator('li[data-status]').filter({hasText:'Refactor the store layer'}), 'Terminal', 'Home')
   const longHome = flight.locator('li[data-status]').filter({hasText:LONG})
   await marked(longHome, 'Chat', 'Home')
   await besideName(longHome, '.title', 'Home')
   await expect(longHome.getByRole('link').first()).toHaveAccessibleName(new RegExp(`^${LONG}\\s+Chat\\s`))
   await noSideways('Home')
   // The card a Home row shows on hover says it too, in the line that names the agent.
   if (!phone) {
    await flight.locator('li[data-status]').filter({hasText:'Refactor the store layer'}).getByRole('link').hover()
    await expect(page.locator('.glance .agent .iface')).toHaveText('Terminal')
    await flight.locator('li[data-status]').filter({hasText:'Chat about the store'}).getByRole('link').hover()
    await expect(page.locator('.glance .agent .iface')).toHaveText('Chat')
    await page.mouse.move(0, 0)
   }
   // The workspace's sessions panel, docked on a desktop and a drawer on a phone; its row's name says it too.
   await page.goto(`${base}/sessions?agent=a1&session=s9`)
   if (phone) await page.getByRole('button',{name:'Sessions panel',exact:true}).click()
   const side = page.getByRole('navigation',{name:'Terminal sessions'})
   await marked(side.locator('button.session-row').filter({hasText:'Chat about the store'}), 'Chat', 'Sessions panel')
   await marked(side.locator('button.session-row').filter({hasText:'Refactor the store layer'}), 'Terminal', 'Sessions panel')
   await expect(side.locator('button.session-row').filter({hasText:'Chat about the store'})).toHaveAccessibleName(/, chat, /)
   await expect(side.locator('button.session-row strong').filter({hasText:'Chat about the store'})).toHaveText('Chat about the store')
   await noSideways('Sessions panel')
   // The resume list on the workspace screen with nothing chosen.
   await page.goto(`${base}/sessions?view=terminal`)
   const resume = page.getByLabel('Running sessions')
   await marked(resume.getByRole('button').filter({hasText:'Chat about the store'}), 'Chat', 'Resume list')
   await marked(resume.getByRole('button').filter({hasText:'Refactor the store layer'}), 'Terminal', 'Resume list')
   const longResume = resume.getByRole('button').filter({hasText:LONG})
   await marked(longResume, 'Chat', 'Resume list')
   await besideName(longResume, '.name', 'Resume list')
   await noSideways('Resume list')
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // D2: each session has its own switch in flight; one held on the machine never drops another's.
 if (run('a switch on one session does not hold another')) {
  const {context,page,errors,box} = await open({sessions:[...sessions(), ...opencodeSessions()], machines:switchMachines(), chat:true})
  let finish
  box.mode = (body, find) => find().id === 's9' ? new Promise(resolve => { finish = resolve }) : null
  await page.goto(`${base}/sessions?agent=a1&session=s9`)
  await openActions(page)
  await tuiSelect(page).selectOption('terminal')
  await page.getByRole('alertdialog',{name:'Switch to the OpenCode TUI?'}).getByRole('button',{name:'Switch to the OpenCode TUI'}).click()
  await expect.poll(() => box.writes.filter(w => w.kind === 'mode').length).toBe(1)
  // B, while A is still switching: its switch is offered and its request is sent.
  await closeActions(page)
  await sidebarRow(page, 'Chat moved to the OpenCode TUI').click()
  await openActions(page)
  await expect(tuiSelect(page)).toHaveValue('terminal')
  await expect(tuiSelect(page)).toBeEnabled()
  await tuiSelect(page).selectOption('chat')
  await page.getByRole('alertdialog',{name:'Switch to the chat?'}).getByRole('button',{name:'Switch to the chat'}).click()
  await expect.poll(() => box.writes.filter(w => w.kind === 'mode').map(w => [w.id, w.body.mode])).toEqual([['s9','terminal'],['s8','chat']])
  await expect(tuiSelect(page)).toHaveValue('chat')
  await expect(page.locator('.chat-pane')).toBeVisible()
  // A is still switching: back on it, its switch waits and says why.
  await closeActions(page)
  await sidebarRow(page, 'Chat about the store').click()
  await openActions(page)
  await expect(tuiSelect(page)).toHaveValue('chat')
  await expect(tuiSelect(page)).toHaveAttribute('aria-disabled','true')
  await expect(tuiSelect(page)).toHaveAttribute('title','Switching to the OpenCode TUI…')
  box.sessions = box.sessions.map(x => x.id === 's9' ? {...x, structured:false} : x)
  finish({status:204, body:''})
  await expect(tuiSelect(page)).toHaveValue('terminal')
  await expect(tuiSelect(page)).toBeEnabled()
  expect(errors).toEqual([])
  await context.close()
 }

 // D3 and D6: a switch the machine could not make, which ended the session: its sentence is shown and the list read again,
 // whether or not the person is still on that session.
 if (run('a failed switch reads the list again')) {
  const ENDED = 'The session could not be switched and has ended. Start a new session or continue it with history.'
  const {context,page,errors,box} = await open({sessions:[...sessions(), ...opencodeSessions()], machines:switchMachines(), chat:true})
  let finish
  box.mode = () => new Promise(resolve => { finish = resolve })
  await page.goto(`${base}/sessions?agent=a1&session=s9`)
  await openActions(page)
  await tuiSelect(page).selectOption('terminal')
  await page.getByRole('alertdialog',{name:'Switch to the OpenCode TUI?'}).getByRole('button',{name:'Switch to the OpenCode TUI'}).click()
  await expect.poll(() => box.writes.filter(w => w.kind === 'mode').length).toBe(1)
  // On this session: the controller's sentence, and the ended row read again (the list is otherwise read every 15 s).
  let lists = box.lists
  box.sessions = box.sessions.map(x => x.id === 's9' ? {...x, state:'ended'} : x)
  finish({status:409, json:{error:ENDED, code:'session_mode_ended'}})
  await expect(screen(page).getByRole('status').first()).toHaveText(ENDED)
  await expect.poll(() => box.lists).toBeGreaterThan(lists)
  await expect(screen(page).locator('.pill')).toContainText('Ended')
  await expect(page.locator('.ended-banner')).toContainText('This session has ended.')
  // Away from it: a failure for a session no longer shown still reads the list again, so its row is not stale.
  await closeActions(page)
  await sidebarRow(page, 'Chat moved to the OpenCode TUI').click()
  await openActions(page)
  box.mode = (body, find) => find().id === 's8' ? new Promise(resolve => { finish = resolve }) : null
  await tuiSelect(page).selectOption('chat')
  await page.getByRole('alertdialog',{name:'Switch to the chat?'}).getByRole('button',{name:'Switch to the chat'}).click()
  await expect.poll(() => box.writes.filter(w => w.kind === 'mode').length).toBe(2)
  await closeActions(page)
  await sidebarRow(page, 'Add browse-v1 protocol').click()
  await openActions(page)
  await expect(screen(page).getByRole('heading',{name:'Add browse-v1 protocol',level:1})).toBeVisible()
  await page.waitForTimeout(300)
  lists = box.lists
  finish({status:409, json:{error:ENDED, code:'session_mode_ended'}})
  await expect.poll(() => box.lists).toBeGreaterThan(lists)
  // The sentence belongs to the other session, so this screen does not show it.
  await expect(screen(page).getByRole('status').first()).not.toContainText(ENDED)
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('trust confirmation is required to return to Gaffer when the folder has plugins')) {
  const {context,page,errors,box} = await open({sessions:[...sessions(), ...opencodeSessions()], machines:switchMachines(), chat:true})
  const PLUGINS = 'This folder has agent extensions: .opencode/plugin/audit.ts. Start a chat only in a folder you trust.'
  box.mode = body => body.trust ? null : {status:409, json:{error:'This folder has agent plugins. Start only in a folder you trust.', code:'acp_trust_required', detail:PLUGINS}}
  await page.goto(`${base}/sessions?agent=a1&session=s8`)
  await openActions(page)
  await expect(tuiSelect(page)).toHaveValue('terminal')
  await tuiSelect(page).selectOption('chat')
  const dialog = page.getByRole('alertdialog',{name:'Switch to the chat?'})
  await dialog.getByRole('button',{name:'Switch to the chat'}).click()
  // The machine refuses: the dialog comes back with the plugin warning and asks for trust before sending again.
  await expect(dialog).toContainText(PLUGINS)
  const trust = dialog.getByRole('checkbox',{name:/I trust this folder/})
  await expect(trust).not.toBeChecked()
  await expect(dialog.getByRole('button',{name:'Switch to the chat'})).toBeDisabled()
  await expect(tuiSelect(page)).toHaveValue('terminal')
  // Cancel on the trust question closes it, sends nothing more, and leaves the switch usable: asked again, the dialog
  // starts without the question until the machine refuses once more.
  await dialog.getByRole('button',{name:'Cancel'}).click()
  await expect(dialog).toBeHidden()
  await expect(tuiSelect(page)).toBeFocused()
  await expect(tuiSelect(page)).toBeEnabled()
  await expect(screen(page).getByRole('status').first()).not.toContainText('Switching')
  await page.waitForTimeout(200)
  expect(box.writes.filter(w => w.kind === 'mode')).toHaveLength(1)
  await tuiSelect(page).selectOption('chat')
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole('checkbox')).toHaveCount(0)
  await dialog.getByRole('button',{name:'Switch to the chat'}).click()
  await expect(trust).toBeVisible()
  await expect(trust).not.toBeChecked()
  await trust.check()
  await dialog.getByRole('button',{name:'Switch to the chat'}).click()
  await expect(tuiSelect(page)).toHaveValue('chat')
  await expect(page.locator('.pane')).toHaveCount(0)
  expect(box.writes.filter(w => w.kind === 'mode').map(w => w.body)).toEqual([{mode:'chat',trust:false},{mode:'chat',trust:false},{mode:'chat',trust:true}])
  // In the dark theme and at phone width the same dialog reads and fits.
  for (const [width, height, theme] of [[1440, 900, 'dark'], [390, 844, 'light']]) {
   const next = await open({width, height, touch:width < 600, theme, sessions:[...sessions(), ...opencodeSessions()], machines:switchMachines(), chat:true})
   next.box.mode = box.mode
   await next.page.goto(`${base}/sessions?agent=a1&session=s8`)
   await openActions(next.page)
   await tuiSelect(next.page).selectOption('chat')
   const d = next.page.getByRole('alertdialog',{name:'Switch to the chat?'})
   await d.getByRole('button',{name:'Switch to the chat'}).click()
   await expect(d.getByRole('checkbox',{name:/I trust this folder/})).toBeVisible()
   expect(await next.page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
   const b = await d.getByRole('button',{name:'Switch to the chat'}).boundingBox()
   expect(b.x).toBeGreaterThanOrEqual(0)
   expect(b.x + b.width).toBeLessThanOrEqual(width)
   if (process.env.REET_SWITCH_SHOTS) { await next.page.waitForTimeout(400); await next.page.screenshot({path:`${process.env.REET_SWITCH_SHOTS}/switch-trust-${width}-${theme}.png`}) }
   expect(next.errors).toEqual([])
   await next.context.close()
  }
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('YOLO session shows its decisions line')) {
  const {context,page,errors} = await open()
  await page.goto(`${base}/sessions?agent=a2&session=s4`)
  await expect(screen(page).getByRole('heading',{name:'Speed up the runner pool',level:1})).toBeVisible()
  await openActions(page)
  await expect(screen(page).locator('.head .badge.yolo')).toHaveText('YOLO')
  await closeActions(page)
  await panel(page).getByText('Skills & session decisions',{exact:true}).click()
  await expect(panel(page).locator('.decisions')).toContainText('YOLO: the agent asked not to be prompted; the launch is audited.')
  await expect(panel(page).locator('.decisions').getByRole('link')).toHaveAttribute('href','/activity')
  await expect(bar(page).locator('.approvals')).toHaveText('Approvals: YOLO')
  // A session that is not YOLO says the terminal asks.
  await sidebarRow(page, 'Add browse-v1 protocol').click()
  await openActions(page)
  await expect(screen(page).locator('.head .badge.yolo')).toHaveCount(0)
  await closeActions(page)
  await panel(page).getByText('Skills & session decisions',{exact:true}).click()
  await expect(panel(page).locator('.decisions')).toHaveText('Asked in the terminal.')
  expect(errors).toEqual([])
  await context.close()
 }

 // Fix round 1: the context panel by keyboard alone, docked and as a sheet; the focused control is never covered.
 const focusedUncovered = page => page.evaluate(() => {
  const el = document.activeElement, r = el.getBoundingClientRect()
  const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)
  return !!hit && (hit === el || el.contains(hit))
 })
 const focusedName = page => page.evaluate(() => { const el = document.activeElement; return (el.getAttribute('aria-label') || el.textContent || '').trim() })
 // Tab until the focused control is named `name` (at most `limit` presses), checking it is never covered.
 async function tabTo(page, name, limit = 12) {
  for (let i = 0; i < limit; i++) {
   await page.keyboard.press('Tab')
   expect(await focusedUncovered(page), `focus on ${await focusedName(page)} is covered`).toBe(true)
   if (process.env.REET_TRACE) console.log("tab:", await focusedName(page))
   if (await focusedName(page) === name) return
  }
  throw new Error(`Tab never reached ${name}; ended on ${await focusedName(page)}`)
 }

 if (run('context panel by keyboard')) {
  // Docked at 1440: header, then the panel, then the terminal.
  let {context,page,errors} = await open()
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
  await screen(page).locator('.head :is(button,select):visible:not([disabled])').last().focus()
  await tabTo(page, 'Refresh session workspace')
  await tabTo(page, 'Skills & session decisions')
   await page.keyboard.press('Enter')
   await tabTo(page, 'Manage skills on studio')
  await sidebarRow(page, 'Speed up the runner pool').click()
  // The new terminal takes focus once it is live; start from the header after that.
  await expect(page.locator('.pane')).toHaveAttribute('aria-label',/^Speed up the runner pool/)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
  await screen(page).locator('.head :is(button,select):visible:not([disabled])').last().focus()
  await tabTo(page, 'Skills & session decisions')
  await page.keyboard.press('Enter')
  await tabTo(page, 'Activity')
  expect(errors).toEqual([])
  await context.close()
  // As a sheet at 834 and 390: Details moves focus into it, Tab stays inside, Escape and Close details give it back.
  for (const [width,height] of [[834,1112],[390,844]]) {
   ;({context,page,errors} = await open({width,height,touch:true}))
   await page.goto(`${base}/sessions?agent=a1&session=s2`)
   await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
   const details = page.getByRole('button',{name:'Session details panel',exact:true})
   await details.focus()
   await page.keyboard.press('Enter')
   await expect(panel(page)).toBeVisible()
   await expect(panel(page).getByRole('button',{name:'Close details'})).toBeFocused()
   expect(await focusedUncovered(page), `${width}px`).toBe(true)
   // The sheet never lies over the header's Details and ⋮.
   for (const target of [page.getByRole('button',{name:'Session details panel',exact:true}), screen(page).getByRole('button',{name:'Session actions',exact:true})]) {
    const b = await target.boundingBox()
    expect(await page.evaluate(([x,y]) => !document.elementFromPoint(x,y)?.closest('.context-panel'), [b.x+b.width/2, b.y+b.height/2]), `header control covered at ${width}px`).toBe(true)
   }
   await tabTo(page, 'Refresh session workspace')
   await tabTo(page, 'Skills & session decisions')
   await page.keyboard.press('Enter')
   await tabTo(page, 'Manage skills on studio')
   // Tab keeps going round the sheet: it never reaches the terminal behind it.
   for (let i = 0; i < 12; i++) { await page.keyboard.press('Tab'); expect(await page.evaluate(() => !!document.activeElement.closest('.context-panel')), `Tab left the sheet at ${width}px`).toBe(true) }
   await page.keyboard.press('Shift+Tab')
   expect(await page.evaluate(() => !!document.activeElement.closest('.context-panel'))).toBe(true)
   await page.keyboard.press('Escape')
   await expect(panel(page)).toBeHidden()
   await expect(details).toBeFocused()
   await page.keyboard.press('Enter')
   await expect(panel(page).getByRole('button',{name:'Close details'})).toBeFocused()
   await page.keyboard.press('Enter')
   await expect(panel(page)).toBeHidden()
   await expect(details).toBeFocused()
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // Fix round 2: a reconnect while the sheet is open does not pull focus into the terminal behind it.
 if (run('a reconnect keeps focus in the sheet')) {
  const {context,page,errors,box} = await open({width:834,height:1112,touch:true})
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  const pane = page.locator('.pane')
  await expect(pane).toHaveAttribute('data-connection-state','live')
  const details = page.getByRole('button',{name:'Session details panel',exact:true})
  await details.focus()
  await page.keyboard.press('Enter')
  const close = panel(page).getByRole('button',{name:'Close details'})
  await expect(close).toBeFocused()
  // The machine drops the connection; the pane reconnects and is live again.
  const before = box.sockets.length
  await box.sockets.at(-1).close()
  await expect(pane).not.toHaveAttribute('data-connection-state','live')
  await expect(pane).toHaveAttribute('data-connection-state','live',{timeout:10000})
  expect(box.sockets.length).toBeGreaterThan(before)
  await page.waitForTimeout(300)
  await expect(close).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(panel(page)).toBeHidden()
  await expect(details).toBeFocused()
  expect(errors).toEqual([])
  await context.close()
 }

 // Tab out of an actions menu goes on from what opened it (the menus are drawn after the page, so the browser's own Tab
 // would drop focus at the page's end or start); Shift+Tab goes back to the opener.
 if (run('Tab from a menu keeps its place')) {
  const {context,page,errors} = await open()
  const follows = (opener) => opener.evaluate(el => { const a = document.activeElement; return a !== document.body && !!(el.compareDocumentPosition(a) & Node.DOCUMENT_POSITION_FOLLOWING) && !a.closest('footer') && !a.closest('[role=menu]') })
  await page.goto(`${base}/sessions?view=list`)
  const more = page.getByRole('button',{name:'Actions for Docs pass'})
  await more.click()
  await expect(page.getByRole('menu',{name:'Actions for Docs pass'})).toBeVisible()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('menu')).toHaveCount(0)
  expect(await follows(more), 'Sessions page: Tab goes on after the ⋮ button').toBe(true)
  await more.click()
  await page.keyboard.press('Shift+Tab')
  await expect(more).toBeFocused()
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('an empty listing for a moment keeps the tabs')) {
  const {context,page,errors,box} = await open()
  await page.goto(`${base}/sessions?agent=a1&session=s1`)
  await sidebarRow(page, 'Add browse-v1 protocol').click()
  await sidebarRow(page, 'Refactor the store layer').click()
  expect(await tabTitles(page)).toEqual(['Refactor the store layer','Add browse-v1 protocol'])
  const all = box.sessions
  box.sessions = []
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await expect(screen(page)).toHaveCount(0)
  box.sessions = all
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await expect.poll(() => tabTitles(page)).toEqual(['Refactor the store layer','Add browse-v1 protocol'])
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('a tab whose session left the listing')) {
  const {context,page,errors,box} = await open()
  await page.goto(`${base}/sessions?agent=a1&session=s1`)
  await sidebarRow(page, 'Add browse-v1 protocol').click()
  await sidebarRow(page, 'Speed up the runner pool').click()
  expect(await tabTitles(page)).toEqual(['Refactor the store layer','Add browse-v1 protocol','Speed up the runner pool'])
  // s2 is removed elsewhere; the next read drops its tab, and it no longer counts.
  box.sessions = box.sessions.filter(s => s.id !== 's2')
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await expect.poll(() => tabTitles(page)).toEqual(['Refactor the store layer','Speed up the runner pool'])
  await tabs(page).getByRole('button',{name:'Close Speed up the runner pool'}).click()
  await expect(screen(page).getByRole('heading',{name:'Refactor the store layer',level:1})).toBeVisible()
  expect(new URL(page.url()).searchParams.get('session')).toBe('s1')
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('tab strip on touch')) {
  const many = Array.from({length:8}, (_, i) => session(`n${i+1}`,'a1',`Long task number ${i+1}`,(i+1)*MIN,{tool:'claude'}))
  const {context,page,errors} = await open({sessions:many, width:834, height:1112, touch:true})
  await page.goto(`${base}/sessions?agent=a1&session=n1`)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
  for (let i = 2; i <= 8; i++) await page.evaluate(t => [...document.querySelectorAll('nav[aria-label="Terminal sessions"] button')].find(b => b.textContent.trim().startsWith(t))?.click(), `Long task number ${i}`)
  await expect(tabs(page).locator('a.tab')).toHaveCount(8)
  // Every tab link and close button is a 44 px target.
  for (const h of await tabs(page).locator('a.tab, button.close, a.new').evaluateAll(els => els.map(e => e.getBoundingClientRect().height))) expect(h).toBeGreaterThanOrEqual(44)
  // Tabs that do not fit fade at the edge that hides them, and the current tab is scrolled into view.
  const strip = tabs(page).locator('ul')
  await expect(strip).toHaveClass(/more-start|more-end/)
  const current = await tabs(page).locator('a.tab[aria-current=page]').boundingBox(), area = await strip.boundingBox()
  expect(current.x).toBeGreaterThanOrEqual(area.x - 1); expect(current.x + current.width).toBeLessThanOrEqual(area.x + area.width + 1)
  // A tab out of view comes into view when it takes focus.
  await tabs(page).locator('a.tab').first().focus()
  const first = await tabs(page).locator('a.tab').first().boundingBox()
  expect(first.x).toBeGreaterThanOrEqual(area.x - 1)
  expect(await noSideScroll(page)).toBe(true)
  expect(errors).toEqual([])
  await context.close()
 }

 // A tablet (834 px, touch): Details opens the context panel as a side sheet along the terminal's right edge, from under the
 // header to the foot of the screen, and every target on the screen and in the sheet is at least 44 px.
 if (run('tablet details side sheet')) {
  const {context,page,errors} = await open({width:834, height:1112, touch:true, changed:3})
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
  const screen = page.locator('.session-screen')
  const targets = async scope => (await scope.evaluateAll(els => els.filter(e => e.getClientRects().length && getComputedStyle(e).visibility !== 'hidden' && !e.closest('.vh, .xterm'))
   .map(e => { const r = e.getBoundingClientRect(); return [(e.getAttribute('aria-label') || e.textContent).trim().replace(/\s+/g,' ').slice(0,30), Math.round(r.width), Math.round(r.height)] })))
  // The workspace toolbar, the tab strip and the session's header (the pane keeps its own 40 px terminal controls, as the spec allows).
  for (const [name,w,h] of await targets(page.locator('.workspace-toolbar a, .workspace-toolbar button, .session-screen .head a, .session-screen .head button')))
   expect(Math.min(w,h), `"${name}" is ${w}×${h}`).toBeGreaterThanOrEqual(44)
  await page.getByRole('button',{name:'Session details panel',exact:true}).click()
  const sheet = screen.locator('.context-panel')
  await expect(sheet).toBeVisible()
  const s = await sheet.boundingBox(), head = await screen.locator('.head').boundingBox(), stage = await screen.locator('.stage').boundingBox(), whole = await screen.boundingBox()
  expect(Math.round(s.width)).toBe(340)
  expect(Math.abs(s.x + s.width - (whole.x + whole.width)), 'along the right edge').toBeLessThanOrEqual(1)
  expect(s.y, 'below the header').toBeGreaterThanOrEqual(head.y + head.height - 1)
  expect(Math.abs(s.y + s.height - (stage.y + stage.height)), 'down to the foot of the screen').toBeLessThanOrEqual(1)
  for (const [name,w,h] of await targets(sheet.locator('a, button')))
   expect(Math.min(w,h), `sheet "${name}" is ${w}×${h}`).toBeGreaterThanOrEqual(44)
  expect(await noSideScroll(page)).toBe(true)
  expect(errors).toEqual([])
  await context.close()
 }

 // A touch tablet (834 px): every control in the workspace, the docked sessions panel included, is at least 44 px; the
 // terminal's own keys (the pane's toolbar and extra keys) are the one exception, at 40 px (spec: Accessibility).
 if (run('tablet targets are 44 px')) {
  const {context,page,errors} = await open({width:834, height:1112, touch:true})
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
  await expect(page.locator('aside#terminal-sessions')).toBeVisible()
  const sizes = await page.locator('.workspace :is(a[href], button, select, input, summary, [role=button], [tabindex="0"])').evaluateAll(els => els
   // Shown controls only: not inside a closed <details> (its summary aside), not visually hidden, not the xterm's own.
   // The separator's track is 24 px; its 44 × 88 px grip is checked by hit-testing in "tablet separator never covers a control".
   .filter(e => e.getClientRects().length && getComputedStyle(e).visibility !== 'hidden' && !e.closest('.vh, .xterm, dialog') && !(e.closest('details:not([open])') && !e.matches('summary')) && !e.matches('.panel-separator'))
   .map(e => { const r = e.getBoundingClientRect(); return {name:(e.getAttribute('aria-label') || e.textContent || e.tagName).trim().replace(/\s+/g,' ').slice(0,30), w:Math.round(r.width), h:Math.round(r.height), keys:!!e.closest('.terminal-toolbar, .mobile-keys')} }))
  expect(sizes.filter(t => !t.keys).length).toBeGreaterThan(20)
  const small = sizes.filter(t => Math.min(t.w, t.h) < (t.keys ? 40 : 44)).map(t => `${t.name} ${t.w}×${t.h}`)
  expect(small, 'targets under 44 px (40 px for the terminal keys)').toEqual([])
  // A row's menu in the panel, and a project row's menu: their items and colour swatches too.
  for (const opener of ['Actions for Docs pass', 'Actions for machine studio', 'Actions for reet']) {
   await page.locator('aside#terminal-sessions').getByRole('button',{name:opener,exact:true}).click()
   const items = await page.locator('.session-context[role=menu] :is(button, a[href])').evaluateAll(els => els.filter(e => e.getClientRects().length).map(e => { const r = e.getBoundingClientRect(); return `${(e.getAttribute('aria-label') || e.textContent).trim().slice(0,24)} ${Math.round(r.width)}×${Math.round(r.height)}` }))
   expect(items.length, opener).toBeGreaterThan(1)
   expect(items.filter(t => Math.min(...t.split(' ').pop().split('×').map(Number)) < 44), `${opener} menu`).toEqual([])
   // Every colour swatch lies wholly inside its menu (they wrap rather than run past its edge).
   const outside = await page.locator('.session-context[role=menu]').evaluate(menu => { const m = menu.getBoundingClientRect(); return [...menu.querySelectorAll('.colours button')].map(b => [b.getAttribute('aria-label'), b.getBoundingClientRect()]).filter(([, r]) => r.left < m.left || r.right > m.right || r.top < m.top || r.bottom > m.bottom || Math.min(r.width, r.height) < 44).map(([n, r]) => `${n} ${Math.round(r.left)}–${Math.round(r.right)} in ${Math.round(m.left)}–${Math.round(m.right)}`) })
   expect(outside, `${opener} swatches`).toEqual([])
   await page.keyboard.press('Escape')
  }
  expect(errors).toEqual([])
  await context.close()
 }

 // The panel's separator on a touch tablet: a 44 px grab area that never covers a control beside it. Every control within
 // 24 px of it (the panel's right-hand controls, the pane's left edge, the panel's scroll bar) answers a press at its centre
 // and at each edge, not the separator.
 if (run('tablet separator never covers a control')) {
  const {context,page,errors} = await open({width:834, height:1112, touch:true})
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
  const sep = page.getByRole('separator',{name:'Resize session navigation'})
  const track = await sep.boundingBox()
  // The grip: a 44 px wide area at the middle of the track that reaches into the panel's padding, from 34 px left of the
  // track's centre to 3 px right of it, and no further than the track itself over the terminal: a press 10 px inside the
  // terminal's left edge at mid-height reaches the terminal, not the separator.
  const mid = [track.x + track.width / 2, track.y + track.height / 2]
  const role = (x, y) => page.evaluate(([x, y]) => document.elementFromPoint(x, y)?.getAttribute('role'), [x, y])
  for (const dx of [-34, -21, -11, 0, 3]) expect(await role(mid[0] + dx, mid[1]), `grip at ${dx} px`).toBe('separator')
  const paneLeft = await page.locator('.terminal-stage').evaluate(el => el.getBoundingClientRect().left)
  for (const dy of [-40, 0, 40]) expect(await role(paneLeft + 10, mid[1] + dy), `10 px into the terminal at ${dy} px`).not.toBe('separator')
  const covered = await page.evaluate(() => {
   const sep = document.querySelector('.panel-separator'), g = sep.getBoundingClientRect(), out = []
   const side = document.querySelector('#terminal-sessions').getBoundingClientRect()
   const near = r => r.right >= g.left - 24 - 22 && r.left <= g.right + 24 + 22
   for (const el of document.querySelectorAll('.workspace :is(a[href], button, select, input, summary, [role=button], [tabindex="0"]):not(.panel-separator)')) {
    if (!el.getClientRects().length || el.closest('.xterm, .vh') || (el.closest('details:not([open])') && !el.matches('summary'))) continue
    const r = el.getBoundingClientRect()
    // A control scrolled below or beside the panel's own box is not on screen to be covered; the panel scrolls it into
    // view. The separator spans the workspace, not that hidden part of the panel's scroll area.
    // A row clipped by a pixel or two at the panel's edge is scrolled into view to be used, not covered by the separator.
    if ((r.left + r.right) / 2 < side.left + 2 || (r.left + r.right) / 2 > side.right - 2 || (r.top + r.bottom) / 2 < side.top + 2 || (r.top + r.bottom) / 2 > side.bottom - 2) continue
    if (!near(r) || r.width === 0 || r.bottom < 0 || r.top > innerHeight) continue
    // Nor is one the panel's scroll area clips: what lies past the clip is not the panel's to cover, and scrolling brings it whole.
    const clip = el.closest('.panel-scroll')?.getBoundingClientRect()
    if (clip && (r.top < clip.top - 0.5 || r.bottom > clip.bottom + 0.5)) continue
    const pts = [[(r.left + r.right) / 2, (r.top + r.bottom) / 2], [r.left + 1, (r.top + r.bottom) / 2], [r.right - 1, (r.top + r.bottom) / 2], [(r.left + r.right) / 2, r.top + 1], [(r.left + r.right) / 2, r.bottom - 1]]
    for (const [x, y] of pts) { const hit = document.elementFromPoint(x, y); if (hit && hit !== el && !el.contains(hit)) out.push(`${(el.getAttribute('aria-label') || el.textContent).trim().slice(0, 30)} at ${Math.round(x)},${Math.round(y)} → ${hit.className || hit.tagName}`) }
   }
   return out
  })
  expect(covered, 'controls the separator covers').toEqual([])
  expect(errors).toEqual([])
  await context.close()
 }
 // The same beside the mini rail (the panel shrunk to its 64 px rail of 44 px buttons): the grip does not reach into the
 // rail, so every rail button answers a press across its width, and the 24 px track is still there to drag.
 if (run('tablet separator by the mini rail')) {
  const {context,page,errors} = await open({width:834, height:1112, touch:true})
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
  await page.locator('aside#terminal-sessions').getByRole('button',{name:'Shrink sessions to a mini rail',exact:true}).click()
  const rail = page.getByRole('complementary',{name:'Session rail',exact:true})
  await expect(rail).toBeVisible()
  const sep = page.getByRole('separator',{name:'Resize session navigation'})
  await expect(sep).toHaveAttribute('aria-valuetext','Mini rail')
  const track = await sep.boundingBox(), mid = [track.x + track.width / 2, track.y + track.height / 2]
  const role = (x, y) => page.evaluate(([x, y]) => document.elementFromPoint(x, y)?.getAttribute('role'), [x, y])
  for (const dx of [-11, 0, 11]) expect(await role(mid[0] + dx, mid[1]), `track at ${dx} px`).toBe('separator')
  const covered = await rail.evaluate(r => {
   const out = []
   for (const el of r.querySelectorAll('button, a[href]')) {
    if (!el.getClientRects().length) continue
    const b = el.getBoundingClientRect()
    if (b.bottom < 0 || b.top > innerHeight) continue
    for (const [x, y] of [[(b.left + b.right) / 2, (b.top + b.bottom) / 2], [b.left + 1, (b.top + b.bottom) / 2], [b.right - 1, (b.top + b.bottom) / 2], [(b.left + b.right) / 2, b.top + 1], [(b.left + b.right) / 2, b.bottom - 1]]) {
     const hit = document.elementFromPoint(x, y)
     if (hit && hit !== el && !el.contains(hit)) out.push(`${(el.getAttribute('aria-label') || el.textContent).trim().slice(0, 30)} at ${Math.round(x)},${Math.round(y)} → ${hit.className || hit.tagName}`)
    }
   }
   return out
  })
  expect(covered, 'rail buttons the separator covers').toEqual([])
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('copy branch is announced')) {
  const {context,page,errors} = await open()
  await context.grantPermissions(['clipboard-read','clipboard-write'])
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  // The live region is there before anything is said, so the first message is announced.
  const live = screen(page).getByRole('status').first()
  await expect(live).toBeAttached()
  expect(await live.evaluate(el => getComputedStyle(el).display)).not.toBe('none')
  await openActions(page)
  await screen(page).getByRole('button',{name:'Copy branch',exact:true}).click()
  await expect(live).toHaveText('Copied reet/reet-0f1e2d3c4b5a6978.')
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('a paused machine is not shown as online')) {
  const paused = {...sync(), agents:[{id:'a1',host:'studio',version:'test',lastSeen:Date.now(),paused:true,autoUpdate:false}]}
  const {context,page,errors} = await open({sync:paused})
  await page.goto(`${base}/sessions?agent=a1&session=s2`)
  await expect(fact(page,'Machine')).toHaveText(/^studio\s*●\s*paused$/)
  const state = fact(page,'Machine').locator('.state')
  await expect(state).toHaveClass(/warn/)
  await expect(state).not.toHaveClass(/good/)
  expect(errors).toEqual([])
  await context.close()
 }

 // The mock-up's sizes, light and dark, for the fidelity check (REET_UI_SCREENSHOTS=<folder>).
 if (shots && run('screens')) {
  await mkdir(shots, {recursive:true})
  for (const [width,height,touch] of [[1440,900,false],[834,1112,true],[390,844,true],[320,700,true]]) for (const theme of ['light','dark']) {
   // Three changed files, as the mock-up lists.
   const {context,page} = await open({width,height,touch,theme,changed:3})
   await page.goto(`${base}/sessions?view=list`)
   await expect(rows(page)).toHaveCount(6)
   await page.screenshot({path:`${shots}/sessions-${width}-${theme}.png`})
   // The phone rail, scrolled into view under the groups.
   if (width < 1100) { await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight)); await page.waitForTimeout(150); await page.screenshot({path:`${shots}/sessions-${width}-${theme}-rail.png`}); await page.evaluate(() => scrollTo(0, 0)) }
   // The session screen, shaped like the mock-up: four open tabs, the second raised.
   // A phone has no strip (H3 lays it out), so it opens the one session.
   await page.goto(`${base}/sessions?agent=a1&session=${width > 650 ? 's1' : 's2'}`)
   await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
   if (width > 650) {
    for (const title of ['Add browse-v1 protocol','Review code','Speed up the runner pool']) await page.evaluate(t => [...document.querySelectorAll('nav[aria-label="Terminal sessions"] button')].find(b => b.textContent.trim().startsWith(t))?.click(), title)
    await page.locator('nav[aria-label="Open sessions"] a.tab').nth(1).click()
   }
   await expect(page.locator('.session-screen h1')).toHaveText('Add browse-v1 protocol')
   await page.waitForTimeout(300)
   await page.screenshot({path:`${shots}/session-${width}-${theme}.png`})
   // REET_AXE=<path to axe.min.js> (kept outside the repository) checks the screen, with Details open where it is collapsed
   // and with the actions menu open, and prints the counts for docs/ui-verification.md.
   if (process.env.REET_AXE) {
    const audit = async state => {
     await page.addScriptTag({path:process.env.REET_AXE})
     const r = await page.evaluate(() => window.axe.run(document, {runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21a','wcag21aa','wcag22aa']}}))
     console.log(`axe ${width} ${theme} ${state}: ${r.violations.length} violations ${JSON.stringify(r.violations.map(v => [v.id, v.nodes.map(n => n.target.join(' '))]))}, ${r.incomplete.length} incomplete ${JSON.stringify(r.incomplete.map(v => [v.id, v.nodes.length, process.env.REET_AXE_NODES ? v.nodes.map(n => n.target.join(' ') + ' ' + (n.any[0]?.message ?? '')) : []]))}`)
    }
    await audit('screen')
    const details = page.getByRole('button',{name:'Session details panel',exact:true})
    if (await details.isVisible()) { await details.click(); await page.screenshot({path:`${shots}/session-${width}-${theme}-details.png`}); await audit('details open'); await page.keyboard.press('Escape') }
   }
   await context.close()
  }
 }
 if (!reached) throw new Error(`Unknown starting section: ${from}`)
 console.log('Sessions: groups shared with Home, search by branch and machine, filters together, the actions menu by right-click, Shift+F10 and its button, the offline sentence, 44 px rows on touch, a failed refresh keeping the list, the empty states, session colours, saved commands without a session, menu focus, Checking… on later reads, the Needs you sentence, a viewer at /sessions, finished Factory stages leaving Sessions, the workspace list and Home while the stage in hand stays, and the session screen: tabs held in memory (eight at most, closing one never ends its session), the context panel, changed files read once and on refresh, Gaffer | OpenCode TUI switch (its disabled reasons, the confirmation, the busy state while a switch runs, the panes swapping both ways, held while an approval waits, and the folder-trust confirmation to return to Gaffer) and the YOLO decisions line.')
} finally { await browser.close() }

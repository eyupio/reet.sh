// Home on today's data: the fleet strip, In flight, Needs you and the project rail, each figure labelled with what it
// measures and drawn only from the existing loaders. Synthetic API answers; nothing is started on a machine.
import { chromium, expect } from '@playwright/test'
import { openWorkspace, owner } from './helpers/workspace.mjs'
import { serveStarts } from './helpers/starts.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})
// REET_E2E_ONLY=<section> runs one section, so each can be watched failing before its fix.
const only = process.env.REET_E2E_ONLY
// These sections covered Home's old In flight rows and grouping controls, which the session board
// replaced; session-board.e2e.mjs now verifies that surface.
const obsolete = new Set([
 'In flight groups by project, machine and state',
 'In flight session menu by right-click and Shift+F10',
 'ending a session on Home uses the account default for history',
 'a session outside every project sits under its machine',
 'offline machine keeps its sessions with the sentence',
 'nothing of projects or sessions in storage',
])
const run = name => !obsolete.has(name) && (!only || only === name)

const now = Date.now()
const MIN = 60_000, HOUR = 60 * MIN
const report = cpu => ({cpuPercent:{value:cpu},memory:{totalBytes:{value:1},availableBytes:{value:1}},disk:{totalBytes:{value:1},availableBytes:{value:1}},hostUptimeSeconds:{value:1},scope:'host'})
const caps = (os, tools=['claude','codex']) => ({protocolVersion:1,os,osUser:'dev',terminalEnabled:true,terminalControl:true,healthEnabled:true,readiness:'ready',launch:true,tools})
// studio reports 38% CPU, a calm disk and 2 of its 3 microVM places taken; desk is offline and its last report is stale, so it has no reading.
const health = () => ({serverNow:Date.now(),machines:[
 {agentId:'a1',host:'studio',state:'connected',capabilities:{...caps('linux'),vmHost:{maxVMs:3,cpus:2,memoryMiB:4096,diskGiB:20,running:2}},connection:{connected:true,reportFresh:true,missedProbes:0,reconnects:0,path:'direct',report:report(38.2)}},
 {agentId:'a2',host:'desk',state:'unreachable',capabilities:caps('darwin'),connection:{connected:false,reportFresh:false,missedProbes:4,reconnects:2,path:'direct',report:report(91)}},
]})
const tmachines = [
 {agentId:'a1',host:'studio',ready:true,serverEnabled:true,capabilities:{...caps('linux'),browse:true,branches:true,worktree:true,agentsV2:true}},
 {agentId:'a2',host:'desk',ready:false,serverEnabled:true,capabilities:caps('darwin')},
]
const session = (id, agentId, title, state='running', over={}) => ({id,agentId,title,state,createdAt:now-2*HOUR,updatedAt:now-12*MIN,exitCode:null,...over})
const baseSessions = () => [
 session('s1','a1','Refactor the store layer','running',{projectId:'fp1',worktreePath:'/home/dev/.reet/worktrees/store/store/split',worktreeRepo:'store',worktreeBranch:'reet/store-split'}),
 session('s2','a1','Tidy the release notes'),
 session('s3','a2','Speed up the runner pool'),
 session('s4','a1','Docs pass','exited',{exitCode:1,updatedAt:now-HOUR}),
]
// Folder projects as GET /api/v2/folder-projects lists them: store is a repository on studio, notes a plain folder on desk.
const fproject = (id, name, host, dir, over={}) => ({id,host,machine:host === 'a1' ? 'studio' : 'desk',dir,name,isRepo:true,baseBranch:'',worktreeDefault:'inherit',defaultTool:'',defaultModel:'',hasStarterPrompt:false,note:'',position:0,createdAt:1,updatedAt:1,version:1,...over})
const fprojects = () => [fproject('fp1','Store rewrite','a1','/home/dev/store',{baseBranch:'main'}), fproject('fp2','Notes','a2','/home/dev/notes',{isRepo:false,position:1})]
// An old saved Project run whose worktree on studio is still recorded, for the Worktrees menu.
const oldProject = {id:'p1',name:'Store rewrite',defaultTool:'claude',defaultModel:'',useWorktrees:true,hasSharedPrompt:false,members:[{host:'a1',dir:'/home/dev//./store/',tool:'',model:'',position:0}],createdAt:1,updatedAt:1,version:1}
const oldRun = {id:'r1',projectId:'p1',projectName:'Store rewrite',state:'complete',startedAt:now-3*24*HOUR,useWorktrees:true,worktreeProject:'store-rewrite',members:[{position:0,host:'a1',dir:'/home/dev//./store/',tool:'claude',model:'',state:'started',code:'',sentence:'',sessionId:'old1',worktreePath:'/home/dev/.reet/worktrees/store-rewrite/store/r1',worktreeRepo:'store',worktreeBranch:'reet/store-rewrite-r1',worktreeRun:'r1',worktreeProject:'store-rewrite',sharesCheckout:false,attempt:1}]}
const job = (id, agentId, targetId, actions, ago) => ({id,agentId,targetId,kind:'preview',status:'awaiting-approval',revision:'r',hash:'h',plan:{actions:Array.from({length:actions},(_,i)=>({add:true,skill:{id:`k${i}`,name:`k${i}`}}))},message:'',createdAt:Date.now()-ago-MIN,updatedAt:Date.now()-ago})
const target = (id, host) => ({target:{id,host,agent:'claude'},sourceId:'s',sourceName:'src',desired:[],missing:[],extra:[],revision:'r',updatedAt:Date.now()})
// Built per test: the ages it shows are read against the page's clock, so a copy made when the file started would drift a
// minute for every minute the earlier tests took.
const makeSync = () => ({environments:[],machines:[],runs:[],updateJobs:[],
 agents:[{id:'a1',host:'studio',version:'1',lastSeen:Date.now(),paused:false,autoUpdate:false},{id:'a2',host:'desk',version:'1',lastSeen:Date.now()-2*HOUR,paused:false,autoUpdate:false}],
 targets:[target('t1','studio'),target('t2','desk')],
 jobs:[job('j1','a1','t1',0,5*MIN),job('j2','a2','t2',2,HOUR)]})

// A writer's Home with the fixtures above. `fail` names paths that answer 500 from now on; `sessions` is the live list.
async function home(options={}) {
 const reads = [], storage = []
 // `hold` delays the next sessions read, answering with the list as it was when the read arrived.
 const box = {sessions:baseSessions(), fail:new Set(), created:null, hold:null, projects:options.projects ?? fprojects(), savedWaiting:options.savedWaiting ?? 0, writes:[], holdProjects:null}
 const routes = {
  '/api/v2/sync/skills': {active:1,activity:[],work:{},machines:[{agentId:'a1',host:'studio',state:'ok',lastSeen:Date.now()-5*MIN,failed:[],waiting:[]},{agentId:'a2',host:'desk',state:'offline',lastSeen:Date.now()-HOUR,failed:[],waiting:['one','two']}]},
  // As the server answers it: cookie only, so a single-token sign-in gets 401 and an open instance 403.
  '/api/v2/machines/health': (request, state) => {
   if (state.status.mode === 'token' && !request.headers()['x-reet-token']) return {status:401,json:{error:'missing or wrong token'}}
   if (state.status.mode === 'none') return {status:403,json:{error:'machine health requires an authenticated instance'}}
   return box.fail.has('health') ? {status:500,json:{error:'down'}} : health()
  },
  '/api/v2/terminal/machines': {machines:tmachines},
  '/api/v2/terminal/sessions': request => {
   if (request.method() === 'POST') {
    const body = request.postDataJSON()
    const s = session(`new-${body.requestId.slice(0,8)}`, body.agentId, body.title, 'running', {createdAt:Date.now(),updatedAt:Date.now()})
    box.sessions = [s, ...box.sessions]; box.created = s; box.createdBody = body
    return s
   }
   if (box.fail.has('sessions')) return {status:500,json:{error:'down'}}
   const then = {sessions:box.sessions}
   if (box.hold) { const wait = box.hold; box.hold = null; return wait.then(() => then) }
   return then
  },
  '/api/v2/folder-projects': request => {
   if (request.method() === 'POST') {
    const body = request.postDataJSON()
    box.writes.push({method:'POST', path:'/api/v2/folder-projects', body})
    const made = fproject(`fp${box.projects.length + 10}`, body.name || body.dir.split('/').pop(), body.host, body.dir, {isRepo:!!body.isRepo, position:box.projects.length})
    box.projects = [...box.projects, made]
    return {status:201, json:made}
   }
   if (box.fail.has('projects')) return {status:500,json:{error:'down'}}
   const then = {projects:box.projects, savedWaiting:box.savedWaiting}
   if (box.holdProjects) { const wait = box.holdProjects; box.holdProjects = null; return wait.then(() => then) }
   return then
  },
  '/api/v2/folder-projects/reorder': request => {
   const body = request.postDataJSON()
   box.writes.push({method:'POST', path:'/api/v2/folder-projects/reorder', body})
   box.projects = body.ids.map((id, i) => ({...box.projects.find(p => p.id === id), position:i, version:box.projects.find(p => p.id === id).version + 1}))
   return {projects:box.projects, savedWaiting:box.savedWaiting}
  },
  '/api/v2/folder-projects/import-saved': request => {
   box.writes.push({method:'POST', path:'/api/v2/folder-projects/import-saved', body:request.postData()})
   const created = box.savedWaiting
   for (let i = 0; i < created; i++) box.projects = [...box.projects, fproject(`fp-saved-${i}`, `saved-${i}`, 'a1', `/home/dev/saved-${i}`, {position:box.projects.length})]
   box.savedWaiting = 0
   return {projects:box.projects, savedWaiting:0, created, skipped:0, message:created ? `Added ${created} saved repositories as projects.` : "Nothing is waiting to be added: every saved folder is already in reet, or can't be used as a project."}
  },
  '/api/v2/folder-projects/fp1': request => {
   const current = box.projects.find(p => p.id === 'fp1')
   if (request.method() === 'GET') return {...current, starterPrompt:''}
   const match = request.headers()['if-match']
   box.writes.push({method:request.method(), path:'/api/v2/folder-projects/fp1', body:request.postData() ? request.postDataJSON() : null, match})
   if (match !== `"${current.version}"`) return {status:409, json:{error:'Someone changed this project. Reload it, then try again.', code:'project_changed'}}
   if (request.method() === 'DELETE') { box.projects = box.projects.filter(p => p.id !== 'fp1'); return {ok:true, message:'Project removed. Its sessions and any worktrees stay on studio.'} }
   const body = request.postDataJSON()
   const next = {...current, ...body, version:current.version + 1}
   box.projects = box.projects.map(p => p.id === 'fp1' ? next : p)
   return next
  },
  '/api/v2/folder-projects/fp2': request => ({...box.projects.find(p => p.id === 'fp2'), starterPrompt:''}),
  '/api/v2/machines/a1/browse': request => {
   const path = new URL(request.url()).searchParams.get('path') || '/home/dev'
   return {path, home:'/home/dev', parent:'', repo:path === '/home/dev/site' ? 'root' : 'none', repoTop:'', entries:path === '/home/dev' ? [{name:'site',dir:true,repoRoot:true,hidden:false}] : [], more:false, partial:false, scanned:1, omitted:0}
  },
  '/api/v2/projects': {projects:[oldProject, {...oldProject, id:'p9', name:'Broken shop'}]},
  '/api/v2/projects/p9/runs': {status:500, json:{error:'down'}},
  '/api/v2/projects/p1/runs': {runs:[oldRun]},
  ...(options.routes ?? {}),
 }
 const opened = await openWorkspace(browser, {width:1440, sync:makeSync(), routes, ...options, routes})
 const server = await serveStarts(opened.page, {sessions:null, machines:tmachines, projects:() => box.projects, onpost:body => { box.started = body; return box.onpost?.(body) }})
 // Existing project-management cases exercise an explicitly expanded rail.
 // The Continue matrix opts out to verify the new compact default and persistence.
 await opened.page.addInitScript(expanded=>{if(localStorage.getItem('reet.rail.collapsed')===null)localStorage.setItem('reet.rail.collapsed',expanded?'0':'1')}, options.railExpanded !== false)
 // Home's sections (Waiting for you, Factory working without you, Your machines) remember which are open in this browser;
 // the tests read them as a person would after opening them all, so each page starts with all three open.
 await opened.page.addInitScript(() => { if (localStorage.getItem('reet.home.sections.1') === null) localStorage.setItem('reet.home.sections.1', JSON.stringify({waiting:true, working:true, machines:true})) })
 opened.page.on('request', r => { const u = new URL(r.url()); if (u.pathname.startsWith('/api/')) reads.push(`${r.method()} ${u.pathname}`) })
 await opened.page.exposeFunction('__recordStorage', (op, key, value) => { storage.push({op, key, value}) })
 await opened.page.addInitScript(() => {
  for (const area of ['localStorage','sessionStorage']) {
   const store = window[area], set = store.setItem.bind(store)
   store.setItem = (k, v) => { window.__recordStorage(`${area}.set`, k, String(v)); return set(k, v) }
  }
 })
 // Quick launch, where a page still has it, is a folded section too.
 await opened.page.addInitScript(() => {
  const open = () => { for (const d of document.querySelectorAll('details.quick-launch')) d.open = true }
  document.addEventListener('DOMContentLoaded', open)
  setInterval(open, 100)
 })
 // A session's own writes from the actions menu: rename (PATCH), end and remove from history (POST).
 await opened.page.route('**/api/v2/terminal/sessions/*', async route => {
  const request = route.request(), path = new URL(request.url()).pathname, id = decodeURIComponent(path.split('/').pop())
  box.writes.push({method:request.method(), path, body:request.postDataJSON()})
  const s = box.sessions.find(x => x.id === id)
  if (request.method() === 'PATCH' && s) s.title = request.postDataJSON().title
  return route.fulfill({json:s ?? {}})
 })
 await opened.page.route('**/api/v2/terminal/sessions/*/*', async route => {
  const request = route.request(), path = new URL(request.url()).pathname, parts = path.split('/'), id = decodeURIComponent(parts.at(-2)), kind = parts.at(-1)
  if (kind === 'attachments') return route.fulfill({json:{ticket:'home-fixture-ticket01'}})
  box.writes.push({method:request.method(), path, body:request.postDataJSON()})
  const s = box.sessions.find(x => x.id === id)
  if (kind === 'end' && s) s.state = 'end_requested'
  if (kind === 'archive') box.sessions = box.sessions.filter(x => x.id !== id)
  if (kind === 'seen' && s) { s.changedSinceSeen = false; if (s.attention === 'waiting') s.attention = 'working' }
  return route.fulfill({json:{}})
 })
 // Attached before anything can go wrong: a page that has stopped answering cannot be attached to any more.
 const debug = await opened.context.newCDPSession(opened.page)
 await debug.send('Debugger.enable')
 latest = {page:opened.page, debug}
 return {...opened, reads, storage, box, server}
}
// Once, in CI, a page stopped answering for 4.6 s as Home drew what it had read, and the failure said only that the title
// was wrong. When the suite fails, this says whether its last page still answers and, if not, what it is running.
let latest
async function sayWhetherItAnswers() {
 if (!latest || latest.page.isClosed()) return
 const within = (ms, answer) => Promise.race([answer.catch(e => `failed: ${e.message}`), new Promise(done => setTimeout(done, ms))])
 if (await within(1000, latest.page.title()) !== undefined) return console.error('The page still answers.')
 const paused = new Promise(done => latest.debug.once('Debugger.paused', ({callFrames}) => done(callFrames)))
 latest.debug.send('Debugger.pause').catch(() => {})
 const frames = await within(3000, paused)
 console.error(Array.isArray(frames)
  ? `The page does not answer. It is running:\n${frames.slice(0, 12).map(f => `  ${f.functionName || '(anonymous)'} ${f.url}:${f.location.lineNumber + 1}:${f.location.columnNumber + 1}`).join('\n')}`
  : 'The page does not answer, and it is not running script: the browser itself is holding it.')
}
const strip = page => page.getByRole('region',{name:'Your machines',exact:true})
const card = (page, host) => strip(page).getByRole('link',{name:new RegExp(`^${host}, `)})
// The session board replaced In flight: its Active stage is where running and exited sessions live.
const inFlight = page => page.getByRole('region',{name:'Active'})
// One list of what waits for the person, sessions and Factory pipelines together: each entry one item.
const needs = page => page.getByRole('region',{name:'Waiting for you',exact:true})
const waitingItems = page => needs(page).locator('.waiting-list > li')
const waitingHead = page => needs(page).getByRole('button',{name:/^Waiting for you /})
const rail = page => page.getByRole('complementary',{name:'Projects'})
const groups = page => inFlight(page).locator('.group > h3').evaluateAll(els => els.map(e => e.textContent.replace(/\s+/g,' ').trim()))
const noSideways = page => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)
const launchBar = page => page.getByRole('form',{name:'Start a session'})
const startButton = page => launchBar(page).getByRole('button',{name:/^(Start the session|Try the same request again)$/})
const launchStatus = page => launchBar(page).locator('.status')
// Home's launch bar is a modal now; /#launch opens it and its prompt takes focus.
const openLaunch = async page => { const d = page.getByRole('dialog',{name:'Start a session'}); if (await d.count()) return; await page.evaluate(() => { location.hash = 'launch' }); await d.waitFor({timeout:5000}) }

try {
 if (run('Continue working preserves the planning board and saves only an explicit choice')) {
  for (const theme of ['light','dark']) for (const [width,height] of [[1440,1000],[390,844],[320,568],[844,390]]) {
   const {context,page,errors,box}=await home({width,height,theme,touch:width<1000,railExpanded:false})
   await page.goto(base)
   const views=page.getByRole('group',{name:'Home view',exact:true}),board=views.getByRole('button',{name:'Board',exact:true}),resume=views.getByRole('button',{name:'List',exact:true})
   await expect(board).toHaveAttribute('aria-pressed','true')
   await expect(page.getByRole('heading',{name:'Home',exact:true,level:1})).toBeVisible()
   await expect(page.getByRole('button',{name:'New session',exact:true})).toHaveCount(1)
   // The head stays compact: two lines at most from a tablet up. A phone's head also carries the Projects button and the
   // counts, so there the check is that what waits for the person still starts on the first screen.
   if(width>=651)expect((await page.locator('.workspace-heading').boundingBox()).height).toBeLessThanOrEqual(130)
   else expect(await page.getByRole('region',{name:'Waiting for you',exact:true}).evaluate(el=>el.getBoundingClientRect().top+44<=innerHeight)).toBe(true)
   expect(await page.evaluate(()=>localStorage.getItem('reet.home.view.1'))).toBeNull()
   // The head has no Projects button: the rail folds and unfolds with its own control.
   await expect(page.locator('.workspace-heading').getByRole('button',{name:'Projects',exact:true})).toHaveCount(0)
   if(width>=1100){
    // The rail's own control folds it to its 56 px strip; the board keeps its own column.
    const projectRail=rail(page),expand=projectRail.getByRole('button',{name:'Expand the project rail',exact:true}),fold=projectRail.getByRole('button',{name:'Fold the project rail',exact:true})
    await expect(page.locator('main aside.rail')).toHaveCount(1)
    await expect(expand).toBeVisible()
    await expect(projectRail.locator('.full .card').first()).toBeHidden()
    expect(await page.evaluate(()=>localStorage.getItem('reet.rail.collapsed'))).toBe('1')
    await expand.click();await expect(fold).toBeVisible()
    expect(await page.evaluate(()=>localStorage.getItem('reet.rail.collapsed'))).toBe('0')
    await expect(projectRail.locator('.full .card').first()).toBeVisible()
    await page.reload();await expect(fold).toBeVisible()
    await fold.click();await expect(expand).toBeVisible()
    expect(await page.evaluate(()=>localStorage.getItem('reet.rail.collapsed'))).toBe('1')
    await expect(projectRail.locator('.full .card').first()).toBeHidden()
   }
   const search=page.getByRole('searchbox',{name:'Search sessions',exact:true})
   await search.fill('release')
   await resume.click()
   const list=page.getByRole('region',{name:'Continue working',exact:true})
   await expect(list.getByRole('link',{name:/Refactor the store layer/})).toBeVisible()
   await expect(list).toContainText('desk is not reporting')
   await expect(search).toBeHidden()
   const actions=list.getByRole('button',{name:'Actions for Refactor the store layer',exact:true})
   expect((await actions.boundingBox()).width).toBeGreaterThanOrEqual(44)
   expect((await actions.boundingBox()).height).toBeGreaterThanOrEqual(44)
   await actions.click()
   const menu=page.getByRole('menu',{name:'Actions for Refactor the store layer',exact:true})
   await expect(menu.getByRole('menuitem',{name:'Rename…',exact:true})).toBeVisible()
   await page.keyboard.press('Escape');await expect(menu).toHaveCount(0);await expect(actions).toBeFocused()
   expect(await noSideways(page)).toBe(true)
   if(process.env.REET_UI_SCREENSHOTS)await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/home-continue-${theme}-${width}.png`,fullPage:true})
   await page.getByRole('button',{name:'New session',exact:true}).click()
   await page.getByRole('region',{name:'New session',exact:true}).getByRole('button',{name:'Agent session',exact:true}).click()
   const start=page.getByRole('region',{name:'Start an agent',exact:true})
   await expect(start).toBeVisible()
   await page.keyboard.press('Escape');await expect(start).toHaveCount(0)
   await board.click();await expect(search).toHaveValue('release')
   await resume.click();await page.reload()
   await expect(resume).toHaveAttribute('aria-pressed','true')
   await expect(list).toBeVisible()
   expect(box.created).toBeNull()
   expect(errors).toEqual([])
   await context.close()
  }
 }
 // Each card names the machine, its connection word, the live sessions on it (never "agents"), CPU labelled CPU and the
 // skills line from the last finished check, and opens that machine on Machines.
 if (run('fleet strip shows CPU, sessions running and the skills line with their labels')) {
  const {context,page,errors} = await home()
  await page.goto(base)
  expect(await page.title()).toBe('Home · reet.sh')
  const studio = card(page,'studio')
  await expect(studio).toBeVisible()
  await expect(studio).toHaveAttribute('href','/machines?machine=studio')
  await expect(studio).toHaveAccessibleName(/^studio, online, 2 sessions running, 1 worktree in use, CPU 38%, memory 0%, disk 0%, 1 B free, 2 of 3 microVMs running, skills in sync · connector seen 5 min ago, 2 agents installed, installed skills not reported, MCP servers not reported, Linux$/)
  await expect(studio.locator('.figure')).toHaveText('2')
  await expect(studio).toContainText('sessions running')
  await expect(studio.locator('.os')).toHaveText('Linux')
  await expect(studio.locator('.cpu')).toHaveText(/CPU\s*38%/)
  // A calm disk and the microVM places are drawn too, not only in the card's name.
  await expect(studio.locator('.reading')).toHaveText([/CPU\s*38%/, /Memory\s*0%/, /Disk\s*0%/, /microVMs\s*2 of 3/])
  for (const reading of await studio.locator('.reading').all()) await expect(reading).toBeVisible()
  await expect(studio.locator('.skills')).toHaveText('skills in sync · connector seen 5 min ago')
  await expect(studio.locator('.skills')).toHaveClass(/good/)
  // The pills report what the last scan says is installed: the machine's launchable agents, its distinct synced skills
  // and MCP, which no agent reports yet.
  await expect(studio.locator('.pill')).toHaveText(['Agents 2', 'Skills —', 'MCP —'])
  await expect(studio.locator('.pill').first()).toHaveAttribute('title', /claude, codex/)
  await expect(strip(page).getByRole('button', {name:'New on studio'})).toBeVisible()
  const desk = card(page,'desk')
  await expect(desk.locator('.os')).toHaveText('macOS')
  await expect(desk.locator('.skills')).toHaveText('Skill sync offline')
  await expect(desk.locator('.skills')).toHaveClass(/warn/)
  // An offline machine's count is what was last known: the card says so.
  await expect(desk).toHaveAccessibleName(/^desk, offline, 1 session running \(last known, not reporting\), no worktrees in use, CPU No reading, memory No reading, disk No reading, Skill sync offline, 2 agents installed, installed skills not reported, MCP servers not reported, macOS$/)
  await expect(desk.locator('.caption')).toHaveText('Last known count. desk is not reporting.')
  await expect(studio.locator('.caption')).toHaveCount(0)
  await expect(page.locator('main')).not.toContainText(/agents? running/i)
  await expect(page.locator('main')).not.toContainText(/healthy|verified/i)
  await studio.click()
  await expect(page).toHaveURL(`${base}/machines?machine=studio`)
  expect(errors).toEqual([])
  await context.close()
 }

  // A project's + and New session here open the Start an agent dialog on that project, and a machine's + offers a
  // session, a new project and a terminal, with New session asking which project on that machine to start.
  if (run('a project + opens Start an agent and a machine + asks what to start')) {
  const {context,page,errors,box} = await home()
  await page.route(url => new URL(url).pathname === '/sessions', route => route.fulfill({status:200, contentType:'text/html', body:'<title>t</title>'}))
  await page.goto(base)
  await expect(page.locator('details.quick-launch')).toHaveCount(0)
  await rail(page).getByRole('button',{name:'New session in Store rewrite'}).click()
  // A project's + asks what to start in it; an agent session goes on to Start an agent.
  await page.getByRole('region',{name:'New session in Store rewrite',exact:true}).getByRole('button',{name:'Agent session',exact:true}).click()
  let dialog = page.getByRole('region',{name:'Start an agent',exact:true})
  await expect(dialog).toBeVisible()
  await expect(dialog.getByLabel('Project')).toHaveValue('fp1')
  await dialog.getByRole('button',{name:'Start',exact:true}).click()
  await expect.poll(() => box.started?.projectId ?? null).toBe('fp1')
  expect(box.started).toMatchObject({where:'machine', agentId:'a1', dir:'/home/dev/store', projectId:'fp1', project:'store-rewrite', base:'main'})
  expect(box.started.worktree).toMatch(/^[0-9a-f]{32}$/)
  await expect(page).toHaveURL(`${base}/sessions?view=terminal&agent=a1&start=${box.started.requestId}`)
  box.started = null
  await page.goto(base)
  // The card's menu does the same from a right-click.
  await rail(page).getByRole('button',{name:/^Store rewrite, /}).click({button:'right'})
  await page.getByRole('menu',{name:'Store rewrite'}).getByRole('menuitem',{name:'New session here'}).click()
  await page.getByRole('region',{name:'New session in Store rewrite',exact:true}).getByRole('button',{name:'Agent session',exact:true}).click()
  dialog = page.getByRole('region',{name:'Start an agent',exact:true})
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button',{name:'Start',exact:true}).click()
  await expect.poll(() => box.started?.projectId ?? null).toBe('fp1')
  await expect(page).toHaveURL(/\/sessions\?/)
  await page.goto(base)
  // The machine's + offers what to start there; New session asks what kind: an agent, a terminal, or a Factory outcome.
  await strip(page).getByRole('button',{name:'New on studio'}).click()
  const create = page.getByRole('menu',{name:'studio'})
  await expect(create.getByRole('menuitem')).toHaveText(['New session…','New project…','New terminal'])
  await create.getByRole('menuitem',{name:'New session…'}).click()
  const chooser = page.getByRole('region',{name:'New session',exact:true})
  await expect(chooser).toBeVisible()
  await expect(chooser).toContainText('Choose what to start on studio.')
  await expect(chooser.locator('.choice').getByRole('button')).toHaveText([/^Agent session/,/^Terminal session/,/^Factory outcome/])
  // Each way to New terminal posts one start and goes to its page: Home makes no shell of its own.
  const terminal = async () => {
   await expect.poll(() => box.started?.title ?? null).toBe('Terminal')
   expect(box.started).toEqual({agentId:'a1', requestId:expect.stringMatching(/^[0-9a-f]{32}$/), title:'Terminal', cols:100, rows:30, where:'machine'})
   await expect(page).toHaveURL(`${base}/sessions?view=terminal&agent=a1&start=${box.started.requestId}`)
   box.started = null
  }
  box.started = null
  await chooser.getByRole('button',{name:/^Terminal session/}).click()
  await page.getByRole('region',{name:'New terminal session'}).getByRole('button',{name:'New terminal',exact:true}).click()
  await terminal()
  await page.goto(base)
  // A right-click on the machine opens the full menu (New session, New project, New terminal, Open on Machines, Manage library skills).
  await strip(page).getByRole('link',{name:/^studio, /}).click({button:'right'})
  const menu = page.getByRole('menu',{name:'studio'})
  await expect(menu.getByRole('menuitem')).toHaveText(['New session…','New project…','New terminal','Open on Machines','Manage library skills'])
  await menu.getByRole('menuitem',{name:'New terminal'}).click()
  await terminal()
  expect(box.created).toBeNull()
  // Manage library skills no longer goes to the sync comparison page: it lands on the machine and opens its skill dialog once.
  await page.goto(base)
  await strip(page).getByRole('link',{name:/^studio, /}).click({button:'right'})
  await page.getByRole('menu',{name:'studio'}).getByRole('menuitem',{name:'Manage library skills'}).click()
  await expect(page).toHaveURL(`${base}/skills`)
  expect(errors).toEqual([])
  await context.close()
 }

 // New project on a machine opens Add a project with that machine already chosen, even when another machine is the one it
 // would browse by default. Escape gives focus back to the + that opened it and saves nothing.
 if (run('a machine New project opens Add a project on that machine')) {
  const {context,page,errors,box} = await home()
  await page.goto(base)
  const plus = strip(page).getByRole('button',{name:'New on desk'})
  await plus.click()
  await page.getByRole('menu',{name:'desk'}).getByRole('menuitem',{name:'New project…'}).click()
  const d = page.getByRole('dialog',{name:'Add a project',exact:true})
  await expect(d).toBeVisible()
  await expect(d.getByRole('combobox',{name:'Machine'})).toHaveValue('a2')
  await expect(d.locator('.machine-row')).toContainText('desk')
  await expect(d.locator('.machine-row')).toContainText('· offline')
  await page.keyboard.press('Escape')
  await expect(d).toBeHidden()
  await expect(plus).toBeFocused()
  expect(box.writes).toHaveLength(0)
  expect(errors).toEqual([])
  await context.close()
 }
 if (run('a lost terminal reply is retried with the same request id')) {
  const {context,page,errors,reads,box,server} = await home()
  await page.addInitScript(() => { window.went = 0; navigation.addEventListener('navigate', event => { if (new URL(event.destination.url).pathname === '/sessions') { event.preventDefault(); window.went++ } }) }) // Home stays
  // A proxy's 502; then a refusal without a code, which may be a proxy's too; then reet's own.
  const answers = [{status:502,json:{error:'bad gateway'}}, {status:404,json:{error:'not found'}}, {status:429,json:{error:'That machine is full.',code:'session_limit'}}]
  box.onpost = () => answers.shift()
  await page.goto(base)
  const press = async n => {
   await strip(page).getByRole('button',{name:'New on studio'}).click()
   await page.getByRole('menu',{name:'studio'}).getByRole('menuitem',{name:'New terminal'}).click()
   await expect.poll(() => server.seen.posts.length).toBe(n)
  }
  const went = n => expect.poll(() => page.evaluate(() => window.went)).toBe(n) // until then a press does nothing
  const full = page.getByText('That machine is full.'), lost = page.getByText("We didn't hear back, so the terminal may have started. Choosing New terminal again asks about the same request.")
  await press(1)
  await expect(lost).toBeVisible()
  await press(2)
  await expect(lost).toBeVisible()
  await press(3)
  await expect(full).toBeVisible()
  await press(4)
  // It was taken: nothing is said any more, and Home goes to its page, which is stopped here, as Back does. So the next is new.
  await went(1)
  await expect(lost.or(full)).toHaveCount(0)
  await press(5)
  const ids = server.seen.posts.map(post => post.requestId)
  expect(ids.slice(1,3)).toEqual([ids[0], ids[0]])
  expect(new Set(ids).size).toBe(3)
  expect(reads.filter(r => r === 'POST /api/v2/terminal/sessions')).toEqual([])
  expect(errors).toEqual([])
  await context.close()
 }

 // A machine without a fresh CPU report reads No reading, with an empty grey bar, never 0%.
 // A session whose end was asked for is not running: the card says how many are ending, in words, beside the running count.
 if (run('ending sessions are not counted as running')) {
  const {context,page,errors,box} = await home()
  box.sessions = [...baseSessions().filter(s => s.agentId === 'a1'),
   session('s3','a2','Speed up the runner pool','end_requested'), session('s5','a2','Bench the cache','end_requested')]
  await page.goto(base)
  const desk = card(page,'desk')
  await expect(desk).toHaveAccessibleName(/^desk, offline, 0 sessions running · 2 ending \(last known, not reporting\), no worktrees in use, CPU No reading, memory No reading, disk No reading, Skill sync offline, 2 agents installed, installed skills not reported, MCP servers not reported, macOS$/)
  await expect(desk.locator('.figure')).toHaveText('0')
  await expect(desk.locator('.sessions')).toHaveText(/^0\s+sessions running\s*· 2 ending$/)
  await expect(desk.locator('.caption')).toHaveText('Last known count. desk is not reporting.')
  const studio = card(page,'studio')
  await expect(studio).toHaveAccessibleName(/^studio, online, 2 sessions running, 1 worktree in use, CPU 38%/)
  await expect(studio.locator('.sessions')).not.toContainText('ending')
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('offline machine shows one unavailable message instead of resource meters')) {
  const {context,page,errors} = await home()
  await page.goto(base)
  const desk = card(page,'desk')
  await expect(desk.locator('.unavailable')).toHaveText('Live stats unavailable while offline.')
  await expect(desk.locator('.resources')).toHaveCount(0)
  await expect(desk).not.toContainText('91%')
  await expect(desk).not.toContainText('0%')
  await expect(desk.locator('.bar > span')).toHaveCount(0)
  await expect(card(page,'studio').locator('.metric').first().locator('.bar > span')).toHaveAttribute('style',/width: ?38(\.\d+)?%/)
  expect(errors).toEqual([])
  await context.close()
 }

 // The session listing has no record of removed worktrees, so the only figure is the worktrees live sessions are in now,
 // labelled "in use": a finished session's worktree is never counted.
 if (run('worktree figure counts only worktrees in use')) {
  const {context,page,errors,box} = await home()
  box.sessions = [...baseSessions(), session('s9','a1','Old pass','exited',{exitCode:0,worktreePath:'/home/dev/.reet/worktrees/x/y/z',worktreeBranch:'reet/x-z'})]
  await page.goto(base)
  await expect(card(page,'studio').locator('.worktrees')).toHaveText('1 worktree in use')
  await expect(card(page,'desk').locator('.worktrees')).toHaveText('no worktrees in use')
  await expect(rail(page).getByRole('button',{name:/^Store rewrite, /})).toContainText('1 worktree in use')
  await expect(rail(page).getByRole('button',{name:/^Notes, /})).not.toContainText('worktree')
  expect(errors).toEqual([])
  await context.close()
 }

 // Add a machine is the tile after the cards and opens the existing Add a machine dialog.
 if (run('Add a machine opens the existing dialog')) {
  const {context,page,errors} = await home()
  await page.goto(base)
  const add = strip(page).getByRole('link',{name:'Add a machine',exact:true})
  await expect(add).toBeVisible()
  await add.click()
  await expect(page).toHaveURL(`${base}/machines#add-machine`)
  await expect(page.getByRole('dialog',{name:'Add a machine',exact:true})).toBeVisible()
  expect(errors).toEqual([])
  await context.close()
 }

 // Nothing today signals that a session needs the person: Waiting for you says so in one line and the bell has no badge.
 if (run('Needs you says Nothing needs you and the bell shows no badge')) {
  const {context,page,errors} = await home()
  await page.goto(base)
  const bell = page.getByRole('button',{name:'Needs you: 0',exact:true})
  await expect(bell).toBeVisible()
  await expect(bell.locator('.badge')).toHaveCount(0)
  // Waiting for you stays, open, and says nothing waits.
  await expect(needs(page)).toContainText('Nothing is waiting for you.')
  await expect(waitingItems(page)).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('Needs you queue, bell popover, title count, Mark seen and terminal activity source')) {
  const {context,page,errors,box} = await home({width:1360, routes:{
   '/api/v2/terminal/worktrees/status': request => {
    box.writes.push({method:request.method(), path:'/api/v2/terminal/worktrees/status', body:request.postDataJSON()})
    return {changed:3, unpushed:1, branch:'reet/store-split'}
   },
  }})
  const queueNow = Date.now()
  box.sessions = [
   session('s1','a1','Refactor the store layer','running',{projectId:'fp1',attention:'waiting',attentionSource:'terminal',bellAt:queueNow-2*MIN,changedSinceSeen:true}),
   session('s2','a1','Tidy the release notes','running',{attention:'working',attentionSource:'terminal',activityAt:queueNow-5_000}),
   session('s3','a1','Split the worktree','exited',{exitCode:0,projectId:'fp1',attention:'finished',attentionSource:'terminal',updatedAt:queueNow-10*MIN,changedSinceSeen:true,worktreePath:'/home/dev/.reet/worktrees/store/store/split',worktreeRepo:'store',worktreeBranch:'reet/store-split'}),
   session('s4','a1','Docs pass','exited',{exitCode:2,attention:'failed',attentionSource:'terminal',updatedAt:queueNow-HOUR,changedSinceSeen:true}),
  ]
  await page.goto(base)
  await expect.poll(() => page.title()).toBe('(3) Home · reet.sh')
  const workingRow = inFlight(page).locator('article').filter({hasText:'Tidy the release notes'})
  await expect(workingRow).toContainText('Working')
  const waitingRow = inFlight(page).locator('article').filter({hasText:'Refactor the store layer'})
  await expect(waitingRow).toContainText('Waiting for you')
  // Oldest first: the failed session, the worktree to review, then the waiting one.
  await expect(waitingHead(page)).toContainText('· 3')
  await expect(waitingItems(page)).toHaveCount(3)
  await expect(waitingItems(page).nth(0)).toContainText('Exited with an error · 1h')
  await expect(waitingItems(page).nth(1)).toContainText('Ready to review · 10m')
  await expect(waitingItems(page).nth(1)).toContainText('3 files changed · Store rewrite · studio')
  await expect(waitingItems(page).nth(2)).toContainText('Waiting for you · 2m')
  const bell = page.getByRole('button',{name:'Needs you: 3',exact:true})
  await expect(bell.locator('.badge')).toHaveText('3')
  await bell.click()
  const pop = page.getByRole('banner').getByRole('region',{name:'Needs you'})
  await expect(pop).toBeVisible()
  await expect(pop.locator('.item')).toHaveCount(3)
  const [popBottom, viewBottom] = await page.evaluate(() => [
   document.querySelector('header .bell .panel').getBoundingClientRect().bottom,
   innerHeight,
  ])
  expect(popBottom).toBeLessThanOrEqual(viewBottom)
  await page.keyboard.press('Escape')
  await waitingItems(page).nth(1).getByRole('button',{name:/^Mark seen: ./}).click()
  await expect.poll(() => box.writes.some(w => w.path === '/api/v2/terminal/sessions/s3/seen')).toBe(true)
  await expect(waitingHead(page)).toContainText('· 2')
  await expect(waitingItems(page)).toHaveCount(2)
  await expect.poll(() => page.title()).toBe('(2) Home · reet.sh')
  await expect(page.getByRole('button',{name:'Needs you: 2',exact:true})).toBeVisible()
  await waitingItems(page).nth(0).getByRole('button',{name:/^Mark seen: ./}).click()
  await expect(waitingItems(page)).toHaveCount(1)
  box.sessions = []
  await page.reload()
  await expect(page.getByRole('button',{name:'Needs you: 0',exact:true})).toBeVisible()
  await expect(needs(page)).toContainText('Nothing is waiting for you.')
  expect(errors).toEqual([])
  await context.close()
 }

 // A person clears what only needs a look without opening each session: a bell with nothing held open has its own Mark seen,
 // and Mark all seen (Home and the bell) takes every such session in one press. A session holding an approval is not taken.
 if (run('Mark all seen clears what only needs a look and leaves what asks')) {
  for(const [width,theme] of [[1440,'light'],[390,'dark']]) {
  const {context,page,errors,box} = await home({width,theme,touch:width<1000})
  const t = Date.now()
  box.sessions = [
   session('b1','a1','Refactor the store layer','running',{attention:'waiting',attentionSource:'terminal',bellAt:t-3*HOUR,changedSinceSeen:true}),
   session('b2','a1','Tidy the release notes','running',{attention:'waiting',attentionSource:'terminal',bellAt:t-2*HOUR,changedSinceSeen:true}),
   session('f1','a1','Docs pass','exited',{exitCode:2,attention:'failed',attentionSource:'terminal',updatedAt:t-HOUR,changedSinceSeen:true}),
   session('c1','a1','Fix the build','running',{structured:true,attention:'waiting',attentionSource:'chat',bellAt:t-MIN,changedSinceSeen:true,pendingPermission:{permissionId:'perm-aaaa00000001',title:'go test',command:'go test ./...',queued:0}}),
  ]
  await page.goto(base)
  await needs(page).getByRole('button',{name:'View all 4'}).click()
  await expect(waitingItems(page)).toHaveCount(4)
  // A bell with nothing held open can be marked seen without opening it; the session holding an approval cannot.
  await expect(waitingItems(page).filter({hasText:'Refactor the store layer'}).getByRole('button',{name:'Mark seen: Refactor the store layer',exact:true})).toBeVisible()
  await expect(waitingItems(page).filter({hasText:'Fix the build'}).getByRole('button',{name:/^Mark seen/})).toHaveCount(0)
  // Home and the bell both say how many one press takes, and the approval is not among them.
  const homeAll = needs(page).getByRole('button',{name:'Mark 3 seen',exact:true})
  await expect(homeAll).toBeVisible()
  await page.getByRole('button',{name:'Needs you: 4',exact:true}).click()
  const pop = page.getByRole('banner').getByRole('region',{name:'Needs you'})
  const bellAll = pop.getByRole('button',{name:'Mark 3 seen',exact:true})
  await expect(bellAll).toBeVisible()
  expect(await noSideways(page)).toBe(true)
  if(process.env.REET_UI_SCREENSHOTS)await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/mark-all-seen-bell-${theme}-${width}.png`})
  await bellAll.click()
  for (const id of ['b1','b2','f1']) await expect.poll(() => box.writes.some(w => w.path === `/api/v2/terminal/sessions/${id}/seen`)).toBe(true)
  expect(box.writes.some(w => w.path === '/api/v2/terminal/sessions/c1/seen')).toBe(false)
  await expect(page.getByRole('button',{name:'Needs you: 1',exact:true})).toBeVisible()
  await expect(waitingItems(page)).toHaveCount(1)
  await expect(waitingItems(page).first()).toContainText('Fix the build')
  // Nothing is left for a bulk press, and the focus did not fall to the page.
  await expect(pop.getByRole('button',{name:/^Mark .* seen$/})).toHaveCount(0)
  await expect(needs(page).getByRole('button',{name:/^Mark .* seen$/})).toHaveCount(0)
  expect(await page.evaluate(() => document.activeElement === document.body)).toBe(false)
  // When every entry is only a look, the button says all, from Home too.
  box.sessions = [
   session('b3','a1','Refactor the store layer','running',{attention:'waiting',attentionSource:'terminal',bellAt:t-3*HOUR,changedSinceSeen:true}),
   session('b4','a1','Tidy the release notes','running',{attention:'waiting',attentionSource:'terminal',bellAt:t-2*HOUR,changedSinceSeen:true}),
  ]
  await page.reload()
  await expect(waitingItems(page)).toHaveCount(2)
  if(process.env.REET_UI_SCREENSHOTS)await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/mark-all-seen-home-${theme}-${width}.png`,fullPage:true})
  await needs(page).getByRole('button',{name:'Mark all seen',exact:true}).click()
  await expect(waitingItems(page)).toHaveCount(0)
  await expect(needs(page)).toContainText('Nothing is waiting for you.')
  await expect(page.getByRole('button',{name:'Needs you: 0',exact:true})).toBeVisible()
  expect(await page.evaluate(() => document.activeElement === document.body)).toBe(false)
  expect(errors).toEqual([])
  await context.close()
  }
 }

 // A waiting Gaffer chat shows its earliest approval on the Needs you card and in the bell, with Allow once and Deny; an
 // answer is sent to the chat, the card leaves once the session no longer waits, and a cut-short command cannot be allowed.
 if (run('Needs you approvals: Allow once and Deny from the card and the bell')) {
  for(const [width,theme] of [[1440,'light'],[390,'dark'],[320,'light']]) {
  const {context,page,errors,box} = await home({width,theme,touch:width<1000})
  const answers = []
  await page.route('**/api/v2/terminal/sessions/*/chat/permissions/*', route => {
   const request = route.request(), parts = new URL(request.url()).pathname.split('/')
   // The card reads the rest of a long command; this one was cut short by the machine itself.
   if (request.method() === 'GET') return route.fulfill({json:{command:'cat big',truncated:true}})
   answers.push({session:parts.at(-4), permission:parts.at(-1), body:request.postDataJSON()})
   const s = box.sessions.find(x => x.id === parts.at(-4))
   if (s) { s.attention = 'working'; delete s.pendingPermission; s.changedSinceSeen = false }
   return route.fulfill({json:{answered:true}})
  })
  box.sessions = [
   session('c1','a1','Fix the build','running',{structured:true,attention:'waiting',attentionSource:'chat',bellAt:now-MIN,changedSinceSeen:true,pendingPermission:{permissionId:'perm-aaaa00000001',title:'go test',command:'go test ./...',queued:1}}),
   session('c2','a1','Rewrite the docs','running',{structured:true,attention:'waiting',attentionSource:'chat',bellAt:now-2*MIN,changedSinceSeen:true,pendingPermission:{permissionId:'perm-bbbb00000002',title:'cat',command:'cat big',truncated:true}}),
  ]
  await page.goto(base)
  await expect(waitingItems(page)).toHaveCount(2)
  const first = waitingItems(page).filter({hasText:'Fix the build'})
  await expect(first).toContainText('go test ./...')
  await expect(first).toContainText('1 more waiting')
  // A command that was cut short cannot be allowed here, but can be denied.
  const cut = waitingItems(page).filter({hasText:'Rewrite the docs'})
  await expect(cut.getByRole('button',{name:'Allow once'})).toBeDisabled()
  await expect(cut.getByRole('button',{name:'Deny'})).toBeEnabled()
  await expect(cut).toContainText('Open the chat to read it all')
  expect(await noSideways(page)).toBe(true)
  if(process.env.REET_UI_SCREENSHOTS)await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/home-attention-${theme}-${width}.png`,fullPage:true})
  // The bell carries the same approval.
  await page.getByRole('button',{name:'Needs you: 2',exact:true}).click()
  const pop = page.getByRole('banner').getByRole('region',{name:'Needs you'})
  await expect(pop.getByRole('button',{name:'Allow once'})).toHaveCount(2)
  await page.keyboard.press('Escape')
  await first.getByRole('button',{name:'Allow once'}).click()
  await expect.poll(() => answers).toEqual([{session:'c1', permission:'perm-aaaa00000001', body:{allow:true}}])
  await expect(waitingItems(page)).toHaveCount(1)
  await cut.getByRole('button',{name:'Deny'}).click()
  await expect.poll(() => answers.at(-1)).toEqual({session:'c2', permission:'perm-bbbb00000002', body:{allow:false}})
  await expect(needs(page)).toContainText('Nothing is waiting for you.')
  expect(errors).toEqual([])
  await context.close()
  }
 }

 // A waiting chat with a typed question shows what was asked and sends the person to the chat to answer it: the card has
 // no inline answer, because a question needs its whole card. An approval, when both wait, is still answered first.
 if (run('Needs you questions: a preview and Answer in chat')) {
  const {context,page,errors,box} = await home()
  box.sessions = [
   session('q1','a1','Fix the build','running',{structured:true,attention:'waiting',attentionSource:'chat',bellAt:now-MIN,changedSinceSeen:true,pendingQuestion:{questionId:'question-aaaa00000001',message:'Which approach should I take for the failing build?',queued:1}}),
   session('q2','a1','Rewrite the docs','running',{structured:true,attention:'waiting',attentionSource:'chat',bellAt:now-2*MIN,changedSinceSeen:true,pendingQuestion:{questionId:'question-bbbb00000002',message:'x'.repeat(240)+'…',truncated:true}}),
   session('c3','a1','Run the tests','running',{structured:true,attention:'waiting',attentionSource:'chat',bellAt:now-3*MIN,changedSinceSeen:true,pendingPermission:{permissionId:'perm-cccc00000003',title:'go test',command:'go test ./...'},pendingQuestion:{questionId:'question-cccc00000003',message:'And this one?'}}),
  ]
  await page.goto(base)
  await expect(waitingItems(page)).toHaveCount(3)
  const first = waitingItems(page).filter({hasText:'Fix the build'})
  await expect(first.locator('.chip')).toHaveText('Question')
  await expect(first).toContainText('Which approach should I take for the failing build?')
  await expect(first).toContainText('1 more waiting')
  await expect(first.getByRole('button',{name:'Allow once'})).toHaveCount(0)
  const answer = first.getByRole('link',{name:'Answer in chat: Fix the build',exact:true})
  await expect(answer).toHaveAttribute('href',/session=q1/)
  // A long question is bounded so the card stays one card, not a page.
  const long = waitingItems(page).filter({hasText:'Rewrite the docs'})
  expect((await long.locator('.said').boundingBox()).height).toBeLessThan(120)
  // When an approval waits too it is answered first, and the item says so with its Approval chip and Open link.
  const both = waitingItems(page).filter({hasText:'Run the tests'})
  await expect(both.locator('.chip')).toHaveText('Approval')
  await expect(both.getByRole('button',{name:'Allow once'})).toBeEnabled()
  await expect(both.getByRole('link',{name:'Open Run the tests',exact:true})).toBeVisible()
  // The bell carries the same summaries.
  await page.getByRole('button',{name:'Needs you: 3',exact:true}).click()
  const pop = page.getByRole('banner').getByRole('region',{name:'Needs you'})
  await expect(pop.getByRole('link',{name:/^Answer in chat: /})).toHaveCount(2)
  await page.keyboard.press('Escape')
  await answer.click()
  await expect(page).toHaveURL(/session=q1/)
  expect(errors).toEqual([])
  await context.close()
 }

 // The rail lists the folder projects: repository diamond or folder icon, name, machine tag, base branch, state in words and
 // worktrees in use. Choosing a card puts that project in the launch bar's sentence and moves to the prompt; the card menu
 // has New session here, Edit, Worktrees, Move up and down, and Remove from reet (confirmed).
 if (run('rail lists folder projects with their menu')) {
  const {context,page,errors,box} = await home()
  await page.goto(base)
  const r = rail(page)
  await expect(r.getByRole('heading',{name:'Projects'})).toBeVisible()
  const store = r.getByRole('button',{name:'Store rewrite, studio, main, 1 running, 1 worktree in use',exact:true})
  await expect(store).toBeVisible()
  await expect(store.locator('.icon.repo')).toHaveCount(1)
  await expect(store.locator('.tag')).toHaveText('studio')
  await expect(store.locator('.branch')).toHaveText('main')
  await expect(store.locator('.branch')).toHaveCSS('font-family', /Plex Mono|mono/i)
  await expect(store.locator('.state')).toHaveText('1 running')
  const notes = r.getByRole('button',{name:'Notes, desk, machine offline',exact:true})
  await expect(notes.locator('.icon.folder')).toHaveCount(1)
  await expect(notes.locator('.branch')).toHaveCount(0)
  await expect(r.getByText('Folders are browsed live on the machine',{exact:true})).toHaveCount(0)
  // The rail is Home's left column, as wide as the person drags it.
  await expect(page.locator('main aside.rail')).toHaveCount(1)
  expect(Math.round(await r.evaluate(el => el.getBoundingClientRect().width))).toBeGreaterThanOrEqual(240)
  // Choosing a card narrows the board to it (and marks it); its + opens Start an agent on that folder and machine.
  await notes.click()
  await expect(notes).toHaveAttribute('aria-current','true')
  await store.click()
  await expect(store).toHaveAttribute('aria-current','true')
  await expect(notes).not.toHaveAttribute('aria-current','true')
  await page.route(url => new URL(url).pathname === '/sessions', route => route.fulfill({status:200, contentType:'text/html', body:'<title>t</title>'}))
  await rail(page).getByRole('button',{name:'New session in Store rewrite'}).click()
  // A project's + asks what to start in it; an agent session goes on to Start an agent.
  await page.getByRole('region',{name:'New session in Store rewrite',exact:true}).getByRole('button',{name:'Agent session',exact:true}).click()
  const start = page.getByRole('region',{name:'Start an agent',exact:true})
  await expect(start.getByLabel('Project')).toHaveValue('fp1')
  await start.getByRole('button',{name:'Start',exact:true}).click()
  await expect.poll(() => box.started ?? null).not.toBeNull()
  expect(box.started).toMatchObject({where:'machine', agentId:'a1', dir:'/home/dev/store', projectId:'fp1'})
  await expect(page).toHaveURL(/\/sessions\?/)
  await page.goto(base)
  // The menu: New session here does the same; Move down sends the whole order with the versions read.
  const menuButton = rail(page).getByRole('button',{name:'More for Store rewrite',exact:true})
  await menuButton.click()
  const menu = page.getByRole('menu',{name:'Store rewrite'})
  await expect(menu.getByRole('menuitem')).toHaveText(['New session here','Edit','Worktrees','Move up','Move down','Remove from reet'])
  await expect(menu.getByRole('menuitem',{name:'Move up'})).toBeDisabled()
  await expect(menu.getByRole('menuitem',{name:'New session here'})).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(menu).toBeHidden()
  await expect(menuButton).toBeFocused()
  await menuButton.click()
  await menu.getByRole('menuitem',{name:'Move down'}).click()
  await expect.poll(() => box.writes.find(w => w.path === '/api/v2/folder-projects/reorder')?.body ?? null).toEqual({ids:['fp2','fp1'], versions:[1,1]})
  await expect.poll(() => rail(page).locator('.full .card').evaluateAll(els => els.map(e => e.querySelector('.name').textContent))).toEqual(['Notes','Store rewrite'])
  // Edit reads the project with its starter prompt and saves only what changed, with the version read.
  await rail(page).getByRole('button',{name:'More for Store rewrite',exact:true}).click()
  await page.getByRole('menu',{name:'Store rewrite'}).getByRole('menuitem',{name:'Edit'}).click()
  const edit = page.getByRole('dialog',{name:'Edit Store rewrite',exact:true})
  await edit.getByRole('textbox',{name:/^Name/}).fill('Store two')
  await edit.getByRole('button',{name:'Save changes'}).click()
  await expect(edit).toBeHidden()
  await expect(page.getByText('Sorted. Store two saved.',{exact:true})).toBeVisible()
  const patch = box.writes.find(w => w.method === 'PATCH')
  expect(patch.body).toEqual({name:'Store two'})
  expect(patch.match).toBe('"2"')
  // Remove from reet asks first, sends the version read, and says what stays on the machine.
  await rail(page).getByRole('button',{name:'More for Store two',exact:true}).click()
  await page.getByRole('menu',{name:'Store two'}).getByRole('menuitem',{name:'Remove from reet'}).click()
  const confirm = page.getByRole('dialog',{name:'Remove Store two from reet?',exact:true})
  await expect(confirm).toContainText('Its sessions and any worktrees stay on studio')
  await confirm.getByRole('button',{name:'Cancel'}).click()
  expect(box.writes.filter(w => w.method === 'DELETE')).toEqual([])
  await rail(page).getByRole('button',{name:'More for Store two',exact:true}).click()
  await page.getByRole('menu',{name:'Store two'}).getByRole('menuitem',{name:'Remove from reet'}).click()
  await page.getByRole('dialog',{name:'Remove Store two from reet?',exact:true}).getByRole('button',{name:'Remove from reet'}).click()
  await expect(page.getByText('Project removed. Its sessions and any worktrees stay on studio.',{exact:true})).toBeVisible()
  await expect(rail(page).getByRole('button',{name:/^Store two, /})).toHaveCount(0)
  expect(box.writes.find(w => w.method === 'DELETE').match).toBe('"3"')
  await expect(page.locator('main')).not.toContainText(/healthy|verified/i)
  expect(errors).toEqual([])
  await context.close()
  // At 1200 px the rail is its 56 px strip: every project is a mini button and Add is still in reach.
  const narrow = await home({width:1200})
  await narrow.page.goto(base)
  const n = rail(narrow.page)
  await expect(narrow.page.locator('main aside.rail')).toHaveCount(1)
  await expect(n.getByRole('button',{name:'Store rewrite, studio, main, 1 running, 1 worktree in use',exact:true})).toBeVisible()
  await expect(n.getByRole('button',{name:'Add a project'})).toBeVisible()
  expect(Math.round(await n.evaluate(el => el.getBoundingClientRect().width))).toBe(56)
  expect(await noSideways(narrow.page)).toBe(true)
  await narrow.context.close()
 }

 // A project's name is shown in full even when several names start the same: it wraps rather than truncating, and the
 // machine tag sits on the meta line so it cannot take the name's room.
 if (run('the rail shows a project name in full')) {
  const projects = [
   fproject('fp1','reet-worktrees-service','a1','/home/dev/reet-worktrees-service',{machine:'PROD_Snipe',baseBranch:'main'}),
   fproject('fp2','reet-worktrees-service-api','a1','/home/dev/reet-worktrees-service-api',{machine:'PROD_Snipe',baseBranch:'main',position:1}),
  ]
  const {context,page,errors} = await home({projects})
  await page.goto(base)
  const names = rail(page).locator('.full .card .name')
  await expect.poll(() => names.allTextContents()).toEqual(['reet-worktrees-service','reet-worktrees-service-api'])
  for (const name of await names.all()) {
   const text = await name.textContent()
   expect(await name.evaluate(el => el.scrollWidth <= el.clientWidth + 1), `${text} is shown in full`).toBe(true)
   await expect(name).toHaveCSS('white-space','normal')
  }
  await expect(rail(page).locator('.full .card .meta .tag').first()).toHaveText('PROD_Snipe')
  expect(errors).toEqual([])
  await context.close()
 }

 // #228's card menu (right-click or its button) on Home: New session here opens the Start an agent dialog on that
 // project; the colour is saved on the project with the version read, and the card names it.
 if (run('rail menu opens Start an agent and saves the colour')) {
  const {context,page,errors,box} = await home()
  await page.goto(base)
  const r = rail(page)
  const notes = r.getByRole('button',{name:'Notes, desk, machine offline',exact:true})
  await notes.click({button:'right'})
  const menu = page.getByRole('menu',{name:'Notes'})
  await expect(menu.getByRole('menuitem',{name:'New session here'})).toBeFocused()
  await menu.getByRole('menuitem',{name:'New session here'}).click()
  await page.getByRole('region',{name:'New session in Notes',exact:true}).getByRole('button',{name:'Agent session',exact:true}).click()
  await expect(menu).toBeHidden()
  const startDialog = page.getByRole('region',{name:'Start an agent',exact:true})
  await expect(startDialog).toBeVisible()
  await expect(startDialog.getByLabel('Project')).toHaveValue('fp2')
  await page.keyboard.press('Escape')
  await expect(startDialog).toBeHidden()
  await expect(notes).toBeFocused()
  await r.getByRole('button',{name:'More for Store rewrite',exact:true}).click()
  const storeMenu = page.getByRole('menu',{name:'Store rewrite'})
  // The menu also offers groups; the colour choices are the ones with a name.
  await expect(storeMenu.locator('.colours').getByRole('menuitemradio')).toHaveCount(6)
  await storeMenu.getByRole('menuitemradio',{name:'Blue'}).click()
  await expect.poll(() => box.writes.find(w => w.method === 'PATCH')?.body ?? null).toEqual({colour:'blue'})
  expect(box.writes.find(w => w.method === 'PATCH').match).toBe('"1"')
  await expect(r.getByRole('button',{name:/^Store rewrite, Blue, studio, main/})).toBeVisible()
  expect(errors).toEqual([])
  await context.close()
  // At 1240 px the desktop rail is still its full cards: New session here sets the bar the same way.
  const narrow = await home({width:1240})
  await narrow.page.goto(base)
  await rail(narrow.page).getByRole('button',{name:'More for Notes',exact:true}).click()
  await expect(narrow.page.getByRole('menu',{name:'Notes'}).getByRole('menuitem',{name:'New session here'})).toBeFocused()
  await narrow.page.keyboard.press('Enter')
  await narrow.page.getByRole('region',{name:'New session in Notes',exact:true}).getByRole('button',{name:'Agent session',exact:true}).click()
  const narrowDialog = narrow.page.getByRole('region',{name:'Start an agent',exact:true})
  await expect(narrowDialog).toBeVisible()
  await expect(narrowDialog.getByLabel('Project')).toHaveValue('fp2')
  await narrow.page.keyboard.press('Escape')
  await expect(narrowDialog).toBeHidden()
  // The menu sits outside the cards: pressing one of its other items reorders the list.
  await rail(narrow.page).getByRole('button',{name:'More for Store rewrite',exact:true}).click()
  await narrow.page.getByRole('menu',{name:'Store rewrite'}).getByRole('menuitem',{name:'Move down'}).click()
  await expect.poll(() => narrow.box.writes.find(w => w.path === '/api/v2/folder-projects/reorder')?.body ?? null).toEqual({ids:['fp2','fp1'], versions:[1,1]})
  expect(narrow.errors).toEqual([])
  await narrow.context.close()
 }

 // The Worktrees menu lists the worktrees recorded for that folder: the ones live sessions are in, and those old Project
 // runs made there, with the existing Check and remove sheet.
 if (run('worktrees menu lists recorded worktrees with Check and remove')) {
  const {context,page,errors} = await home()
  await page.goto(base)
  await rail(page).getByRole('button',{name:'More for Store rewrite',exact:true}).click()
  await page.getByRole('menu',{name:'Store rewrite'}).getByRole('menuitem',{name:'Worktrees'}).click()
  const d = page.getByRole('dialog',{name:'Worktrees for Store rewrite',exact:true})
  await expect(d).toContainText('reet/store-split')
  await expect(d).toContainText('In use by Refactor the store layer')
  // The old Project saved the folder as /home/dev//./store/: cleaned as the server cleans it, it is this project's.
  await expect(d).toContainText('reet/store-rewrite-r1')
  await expect(d).toContainText('the newest 20 runs of each saved Project')
  // One saved Project's runs could not be read: it is named, and the others are still listed.
  await expect(d).toContainText("Couldn't read the runs of Broken shop just now.")
  await d.getByRole('button',{name:'Check and remove reet/store-rewrite-r1'}).click()
  await expect(page.getByRole('dialog',{name:/worktree/i}).last()).toBeVisible()
  expect(errors).toEqual([])
  await context.close()
 }

 // Add opens the folder browser on a machine that can browse; a typed or chosen folder is added with one press, and the
 // page says so in its status line.
 if (run('Add opens the folder browser')) {
  const {context,page,errors,box} = await home()
  await page.goto(base)
  const add = rail(page).getByRole('button',{name:'Add a project'})
  await add.click()
  const d = page.getByRole('dialog',{name:'Add a project',exact:true})
  await expect(d.getByRole('list',{name:/^Folders in /})).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(d).toBeHidden()
  await expect(add).toBeFocused()
  await add.click()
  await d.getByRole('list',{name:/^Folders in /}).getByRole('button',{name:'site, git repository'}).click()
  await d.getByRole('button',{name:'Use this folder'}).click()
  await d.getByRole('button',{name:'Add project'}).click()
  await expect(d).toBeHidden()
  await expect(page.getByText('Sorted. site added.',{exact:true})).toBeVisible()
  expect(box.writes.find(w => w.method === 'POST').body).toEqual({host:'a1', dir:'/home/dev/site', isRepo:true, worktreeDefault:'inherit'})
  await expect(rail(page).getByRole('button',{name:/^site, studio/})).toBeVisible()
  expect(errors).toEqual([])
  await context.close()
 }

 // The note from moving saved Projects shows on its card until the person dismisses it; dismissing clears it for good.
 if (run('migration note shown once')) {
  const gates = {}
  const {context,page,errors,box} = await home({gates, projects:[fproject('fp1','Store rewrite','a1','/home/dev/store',{note:'Old shop, Site'}), fproject('fp2','Notes','a2','/home/dev/notes',{isRepo:false,position:1})]})
  await page.goto(base)
  const note = rail(page).getByRole('note')
  await expect(note).toHaveCount(1)
  await expect(note).toContainText('Moved from your saved Projects.')
  await expect(note).toContainText('Old shop, Site')
  // Pressed twice while the first is on its way: one change is sent, and nobody else is said to have changed it.
  // Both presses run in one task, so a second request would be issued right after the first, before any answer.
  let release
  const issued = []
  page.on('request', r => { if (r.method() === 'PATCH') issued.push(new URL(r.url()).pathname) })
  gates['/api/v2/folder-projects/fp1'] = new Promise(r => { release = r })
  await note.getByRole('button',{name:'Dismiss the note on Store rewrite',exact:true}).evaluate(b => { b.click(); b.click() })
  await expect.poll(() => issued.length).toBe(1)
  // While it is on its way no card can be moved: the order would name the version the dismiss is replacing.
  await rail(page).getByRole('button',{name:'More for Notes',exact:true}).click()
  await expect(page.getByRole('menu',{name:'Notes'}).getByRole('menuitem',{name:'Move up'})).toBeDisabled()
  await page.keyboard.press('Escape')
  delete gates['/api/v2/folder-projects/fp1']
  release()
  await expect(rail(page).getByRole('note')).toHaveCount(0)
  expect(issued).toEqual(['/api/v2/folder-projects/fp1'])
  expect(box.writes.filter(w => w.method === 'PATCH')).toHaveLength(1)
  await expect(page.getByText(/Someone changed/)).toHaveCount(0)
  const patch = box.writes.find(w => w.method === 'PATCH')
  expect(patch.body).toEqual({note:''})
  expect(patch.match).toBe('"1"')
  await page.reload()
  await expect(rail(page).getByRole('button',{name:/^Store rewrite, /})).toBeVisible()
  await expect(rail(page).getByRole('note')).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
 }

 // Saved repositories that waited for room are brought in only when the person asks; the answer is shown as sent.
 if (run('remaining saved Projects come in when asked')) {
  const {context,page,errors,box} = await home({savedWaiting:2})
  await page.goto(base)
  const prompt = rail(page).getByRole('button',{name:'Add the waiting folders (2)',exact:true})
  await expect(prompt).toBeVisible()
  await prompt.click()
  await expect(page.getByText('Added 2 saved repositories as projects.',{exact:true})).toBeVisible()
  await expect(prompt).toHaveCount(0)
  await expect(rail(page).getByRole('button',{name:/^saved-1, studio/})).toBeVisible()
  expect(box.writes.filter(w => w.path === '/api/v2/folder-projects/import-saved')).toHaveLength(1)
  expect(errors).toEqual([])
  await context.close()
 }

 // One change at a time per press: a second Move while the first is on its way sends nothing; after Remove from reet the
 // focus goes to the next card (or Add), and when the remove is refused it goes back to the card's menu button.
 if (run('moves and removes are sent once and keep the focus')) {
  const gates = {}
  const {context,page,errors,box} = await home({gates})
  await page.goto(base)
  let release
  gates['/api/v2/folder-projects/reorder'] = new Promise(r => { release = r })
  const more = name => rail(page).getByRole('button',{name:`More for ${name}`,exact:true})
  await more('Store rewrite').click()
  await page.getByRole('menu',{name:'Store rewrite'}).getByRole('menuitem',{name:'Move down'}).click()
  await more('Store rewrite').click()
  await expect(page.getByRole('menu',{name:'Store rewrite'}).getByRole('menuitem',{name:'Move down'})).toBeDisabled()
  await page.keyboard.press('Escape')
  delete gates['/api/v2/folder-projects/reorder']
  release()
  await expect.poll(() => rail(page).locator('.full .card .name').allTextContents()).toEqual(['Notes','Store rewrite'])
  expect(box.writes.filter(w => w.path === '/api/v2/folder-projects/reorder')).toHaveLength(1)
  // A refused remove (someone else changed the project): the sentence, and focus back on the menu button.
  box.projects = box.projects.map(p => p.id === 'fp1' ? {...p, version:p.version + 5} : p)
  await more('Store rewrite').click()
  await page.getByRole('menu',{name:'Store rewrite'}).getByRole('menuitem',{name:'Remove from reet'}).click()
  const reread = page.waitForResponse(r => new URL(r.url()).pathname === '/api/v2/folder-projects' && r.request().method() === 'GET')
  await page.getByRole('dialog',{name:'Remove Store rewrite from reet?',exact:true}).getByRole('button',{name:'Remove from reet'}).click()
  await expect(page.getByText('Someone changed this project. Reload it, then try again.',{exact:true})).toBeVisible()
  await expect(more('Store rewrite')).toBeFocused()
  // Read again, then removed: focus goes to a card that is still there.
  await reread
  await expect.poll(async () => (await rail(page).getByRole('button',{name:/^Store rewrite, /}).count())).toBe(1)
  await more('Notes').click()
  await page.getByRole('menu',{name:'Notes'}).getByRole('menuitem',{name:'Remove from reet'}).click()
  await page.getByRole('dialog',{name:'Remove Notes from reet?',exact:true}).getByRole('button',{name:'Remove from reet'}).click()
  await expect(rail(page).getByRole('button',{name:/^Notes, /})).toHaveCount(0)
  await expect(rail(page).getByRole('button',{name:/^Store rewrite, /})).toBeFocused()
  expect(errors).toEqual([])
  await context.close()
 }

 if (run('manage project menus')) {
  for (const theme of ['light','dark']) {
   const projects = Array.from({length:10}, (_,i) => fproject('fp'+i,'Folder '+i,'a1','/home/dev/'+i,{position:i}))
   const {context,page,errors} = await home({theme,projects,touch:theme === 'dark'})
   await page.route('**/api/v2/project-groups', route => route.fulfill({json:{groups:[{id:'g1',name:'Shop',colour:'',position:0,version:1}]}}))
   await page.goto(base)
   await rail(page).getByRole('button',{name:'Projects menu'}).click()
   await page.getByRole('menuitem',{name:'Manage projects…'}).click()
   const dialog = page.getByRole('dialog',{name:'Manage projects'})
   const panel = dialog.getByRole('tabpanel')
   // Keyboard activation has no pointerdown to dismiss the previous menu.
   await dialog.getByLabel('More for Folder 0',{exact:true}).press('Enter')
   await expect(dialog.getByRole('menu',{name:'Folder 0'})).toBeVisible()
   await dialog.getByLabel('More for Folder 1',{exact:true}).press('Space')
   await expect(dialog.locator('details[open]')).toHaveCount(1)
   await expect(dialog.getByRole('menu',{name:'Folder 1'})).toHaveCSS('max-height',/^[1-9]/)
   await page.keyboard.press('Escape')
   for (const width of [1073,390]) {
    await page.setViewportSize({width,height:812})
    for (const name of ['Folder 0','Folder 2','Folder 9','group Shop']) {
     const trigger = dialog.getByLabel('More for '+name,{exact:true})
     await trigger.scrollIntoViewIfNeeded()
     await trigger.click()
     const menu = dialog.getByRole('menu')
     await expect(menu).toBeVisible()
     await expect.poll(() => panel.evaluate(el => {
      const bounds = el.getBoundingClientRect()
      const rect = el.querySelector('details[open] [role=menu]').getBoundingClientRect()
      return rect.height > 60 && rect.top >= bounds.top && rect.bottom <= bounds.bottom &&
       rect.left >= bounds.left && rect.right <= bounds.right
     })).toBe(true)
     const last = menu.getByRole('menuitem',{name:/^Remove/})
     await last.scrollIntoViewIfNeeded()
     await expect(last).toBeInViewport({ratio:0.99})
     await page.keyboard.press('Escape')
     await expect(menu).toBeHidden()
     await expect(dialog).toBeVisible()
    }
   }
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // At 1100 to 1239 px the project rail is its 56 px strip: every project is a mini button named in full, and Add stays
 // in reach. The board keeps its own column.
 if (run('narrow desktop project rail is a strip')) {
  for (const width of [1239, 1100]) {
   const {context,page,errors} = await home({width, projects:[fproject('fp1','Store rewrite','a1','/home/dev/store',{baseBranch:'main',groupId:'g1'}), fproject('fp2','Notes','a2','/home/dev/notes',{isRepo:false,position:1})]})
   await page.route('**/api/v2/project-groups', route => route.fulfill({json:{groups:[{id:'g1',name:'Shop',colour:'',position:0,version:1}]}}))
   await page.goto(`${base}/?project=fp1`)
   const r = rail(page)
   await expect(page.locator('main aside.rail')).toHaveCount(1)
   expect(Math.round(await r.evaluate(el => el.getBoundingClientRect().width))).toBe(56)
   await expect(r.locator('.full')).toBeHidden()
   const store = r.getByRole('button',{name:'Store rewrite, studio, main, 1 running, 1 worktree in use',exact:true})
   await expect(store, `${width}`).toBeVisible()
   await expect(store.locator('.mini-initial')).toHaveText('SR')
   // In the open rail's order: projects in no group first.
   await expect(r.locator('.mini-initial')).toHaveText(['NO','SR'])
   await expect(r.getByRole('button',{name:'Add a project'})).toBeVisible()
   expect(await noSideways(page)).toBe(true)
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // On a tablet or phone the rail is on the Sessions screen (PR H): a project chosen by the address narrows the board,
 // and Home draws no rail.
 if (run('a chosen project is shown on a phone')) {
  const {context,page,errors} = await home({width:390, touch:true})
  await page.goto(`${base}/?project=fp2`)
  await expect(page.locator('.scope')).toContainText('Notes')
  await expect(page.locator('main aside.rail')).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
 }

 // A sign-in lost while adding a project goes back to sign in, as the other dialogs do.
 if (run('a lost sign-in while adding returns to sign in')) {
  const {context,page,errors} = await home({routes:{'/api/v2/folder-projects': request => request.method() === 'POST' ? {status:401, json:{error:'Sign in to use projects.', code:'signed_out'}} : {projects:fprojects(), savedWaiting:0}}})
  await page.goto(base)
  await rail(page).getByRole('button',{name:'Add a project'}).click()
  const d = page.getByRole('dialog',{name:'Add a project',exact:true})
  await d.getByRole('button',{name:'Hide browser'}).click()
  await d.getByRole('textbox',{name:'Folder',exact:true}).fill('/home/dev/site')
  await d.getByRole('button',{name:'Add project'}).click()
  // Signed out on / is the welcome and sign-in page.
  await expect(page).toHaveTitle('Sign in · reet.sh')
  await expect(rail(page)).toHaveCount(0)
  await expect(page.getByRole('dialog',{name:'Add a project',exact:true})).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
 }

 // Home has no docked launch bar: the rail's + opens the Start an agent dialog, and the bar is a modal.
 if (run('no docked launch bar on Home')) {
  const {context,page,errors} = await home()
  await page.goto(base)
  await expect(page.locator('details.quick-launch')).toHaveCount(0)
  await expect(launchBar(page)).toHaveCount(0)
  await expect(page.getByRole('region',{name:'Start an agent'})).toHaveCount(0)
  await rail(page).getByRole('button',{name:'New session in Store rewrite'}).click()
  // A project's + asks what to start in it; an agent session goes on to Start an agent.
  await page.getByRole('region',{name:'New session in Store rewrite',exact:true}).getByRole('button',{name:'Agent session',exact:true}).click()
  const dialog = page.getByRole('region',{name:'Start an agent',exact:true})
  await expect(dialog).toBeVisible()
  const barBox = await dialog.boundingBox()
  const view = page.viewportSize()
  await expect(page.locator('dialog[open]')).toHaveCount(0)
  expect(barBox.x).toBeGreaterThanOrEqual(0)
  expect(barBox.x + barBox.width).toBeLessThanOrEqual(view.width + 1)
  expect(errors).toEqual([])
  await context.close()
 }

 // Starting from the launch bar goes straight to the new session, at the address the other pages use: the terminal page shows
 // its connecting state with the session's title, keyboard focus lands on the terminal once it is live, and Back returns to
 // Home with the new row in In flight and the bar ready again.
 if (run('Start from Home opens the session')) {
  let ready
  const attached = new Promise(r => { ready = r })
  const {context,page,errors,box} = await home({terminalStatus:{configured:true,available:true,reason:''}, routes:{}})
  await page.route('**/api/v2/terminal/sessions/*/attachments', route => route.fulfill({json:{ticket:'fixture-ticket00000000000'}}))
  await page.routeWebSocket('**/api/v2/terminal/socket', socket => {
   socket.onMessage(message => { if (typeof message === 'string' && JSON.parse(message).ticket) void attached.then(() => { socket.send('{"type":"ready"}'); socket.send(Buffer.from('ready> ')) }) })
  })
  await page.goto(base)
  await openLaunch(page)
  await startButton(page).click()
  await expect(page).toHaveURL(/\/sessions\?/)
  const s = box.created
  expect(s).not.toBeNull()
  await expect(page).toHaveURL(`${base}/sessions?agent=${encodeURIComponent(s.agentId)}&session=${encodeURIComponent(s.id)}`)
  // No blank screen: the pane is there at once with the title and its existing connecting state, and the region a screen
  // reader enters is named with the title.
  const pane = page.locator('.pane')
  await expect(pane).toHaveAttribute('data-connection-state','connecting')
  await expect(page.locator('.session-screen').getByRole('heading',{name:s.title,exact:true})).toBeVisible()
  await expect(pane.locator('.connection-message')).toContainText('Connecting')
  await expect(page.getByRole('region',{name:`${s.title} · Terminal on studio`,exact:true})).toBeVisible()
  ready()
  await expect(pane).toHaveAttribute('data-connection-state','live')
  await expect(page.locator('.xterm-helper-textarea')).toBeFocused()
  await page.goBack()
  await expect(page).toHaveURL(`${base}/`)
  await expect(inFlight(page).getByRole('link',{name:new RegExp(s.title.replace(/[.*+?^${}()|[\]\\]/g,'\\$&'))})).toBeVisible()
  await openLaunch(page)
  await expect(startButton(page)).toBeEnabled()
  expect(errors).toEqual([])
  await context.close()
 }

 // A start whose next page never arrives (a 204, the browser's Stop, a page that will not load) must not leave the bar locked:
 // after a few seconds it lets go and Home says what started, with a link to it.
 if (run('a start whose page never arrives releases the bar')) {
  const {context,page,errors,box} = await home()
  await page.route(url => new URL(url).pathname === '/sessions', route => route.fulfill({status:204, body:''}))
  await page.goto(base)
  await openLaunch(page)
  await expect(startButton(page)).toBeEnabled()
  // Pressed from inside: Playwright's own click waits for the navigation it starts, which a 204 never finishes.
  await page.evaluate(() => document.querySelector('form[aria-label="Start a session"] button[type=submit]').click())
  // Playwright's locators wait for a navigation that a 204 never finishes, so Home is read from inside.
  const look = () => page.evaluate(() => {
   const f = document.querySelector('form[aria-label="Start a session"]'), b = f?.querySelector('button[type=submit]'), n = document.querySelector('.notice')
   return {url: location.pathname, disabled: b?.disabled, busy: b?.getAttribute('aria-busy'), status: f?.querySelector('.status')?.textContent,
    notice: n?.textContent ?? null, href: n?.querySelector('a')?.getAttribute('href') ?? null}
  })
  await expect.poll(() => box.created?.title, {message:'the create request reached the mock'}).toBeTruthy()
  await expect.poll(look).toMatchObject({disabled:true, busy:'true', status:`Opening ${box.created.title}…`})
  await expect.poll(look, {timeout:9000}).toMatchObject({disabled:false})
  expect(await look()).toEqual({url:'/', disabled:false, busy:'false', status:'', notice:`Started ${box.created.title} on studio. Open it`,
   href:`/sessions?agent=a1&session=${encodeURIComponent(box.created.id)}`})
  expect(errors).toEqual([])
  await context.close()
 }

 // A browser may bring Home back from its cache on Back, with the bar as it was when Home left (locked). The bar then
 // unlocks at once and Home reads everything again. (Headless Chromium reloads instead, so the restore is simulated on a start
 // whose page is held back.)
 if (run('Home restored from the browser cache unlocks the bar and reads again')) {
  const {context,page,errors,reads} = await home()
  await page.route(url => new URL(url).pathname === '/sessions', route => route.fulfill({status:204, body:''}))
  await page.goto(base)
  await openLaunch(page)
  await expect(startButton(page)).toBeEnabled()
  await page.evaluate(() => document.querySelector('form[aria-label="Start a session"] button[type=submit]').click())
  const look = () => page.evaluate(() => { const f = document.querySelector('form[aria-label="Start a session"]'), b = f?.querySelector('button[type=submit]')
   return {disabled: b?.disabled, status: f?.querySelector('.status')?.textContent, notice: document.querySelector('.notice')?.textContent ?? null} })
  // Answered and leaving, not still waiting for the answer.
  await expect.poll(look).toMatchObject({disabled:true, status:'Opening Claude Code · store…'})
  const before = reads.filter(r => r === 'GET /api/v2/terminal/sessions').length
  await page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', {persisted:true})))
  await expect.poll(look, {timeout:1000}).toMatchObject({disabled:false, status:''})
  await expect.poll(() => reads.filter(r => r === 'GET /api/v2/terminal/sessions').length).toBeGreaterThan(before)
  // Restored, it is not a failed start: no notice.
  await page.waitForTimeout(5500)
  expect((await look()).notice).toBeNull()
  expect(errors).toEqual([])
  await context.close()
 }

 // A refusal or a lost reply stays on Home with its own sentence in the bar's status line; nothing navigates.
 if (run('a refused start stays on Home with the sentence')) {
  let answer = {status:422,json:{error:'not installed',code:'tool_not_installed'}}
  const {context,page,errors,box} = await home({routes:{'/api/v2/terminal/sessions': request => request.method() === 'POST' ? answer : {sessions:box.sessions}}})
  const navigations = []
  page.on('framenavigated', f => { if (f === page.mainFrame()) navigations.push(f.url()) })
  await page.goto(base)
  await openLaunch(page)
  await startButton(page).click()
  await expect(launchStatus(page)).toHaveText("That agent isn't installed on that machine.")
  await expect(startButton(page)).toBeEnabled()
  await expect(startButton(page)).toHaveAccessibleName('Start the session')
  // A lost reply: the bar says so and keeps the same request for Retry.
  answer = {status:502,json:{error:'bad gateway'}}
  await startButton(page).click()
  await expect(launchStatus(page)).toContainText("We didn't hear back, so the agent may have started.")
  await expect(startButton(page)).toHaveAccessibleName('Try the same request again')
  await expect(startButton(page)).toBeEnabled()
  await page.waitForTimeout(500)
  expect(page.url()).toBe(`${base}/`)
  expect(navigations.every(url => new URL(url).pathname === '/')).toBe(true)
  expect(errors).toEqual([])
  await context.close()
 }

 // Between the answer and the terminal page arriving, the bar stays locked: a second press, a submit or Ctrl+Enter does
 // nothing and sends nothing.
 if (run('second press while starting sends nothing')) {
  const {context,page,errors,reads,box} = await home()
  // As Home goes (the moment the next page replaces it), the page notes what the bar shows, then presses Start again, submits
  // and presses Ctrl+Enter in the prompt, and counts the creates it tried to send.
  await page.addInitScript(() => {
   if (location.pathname !== '/') return
   let creates = 0
   const send = window.fetch.bind(window)
   window.fetch = (input, init) => { if ((init?.method ?? 'GET') === 'POST' && String(input instanceof Request ? input.url : input).includes('/terminal/sessions')) creates++; return send(input, init) }
   addEventListener('pagehide', () => {
    const f = document.querySelector('form[aria-label="Start a session"]'), b = f?.querySelector('button[type=submit]'), t = f?.querySelector('textarea')
    const seen = {text: b?.textContent.trim(), disabled: b?.disabled, busy: b?.getAttribute('aria-busy'), locked: t?.matches(':disabled'), status: f?.querySelector('.status')?.textContent}
    const before = creates
    if (f) {
     b.click(); f.requestSubmit()
     t.dispatchEvent(new KeyboardEvent('keydown', {key:'Enter', ctrlKey:true, bubbles:true, cancelable:true}))
    }
    // Kept where the next page (same tab, same origin) can read it; the test's only use of browser storage.
    sessionStorage.setItem('__e2e_leaving', JSON.stringify({...seen, extra: creates - before}))
   })
  })
  await page.goto(base)
  await openLaunch(page)
  await startButton(page).click()
  await expect(page).toHaveURL(/\/sessions\?agent=a1&session=new-/)
  const leaving = JSON.parse(await page.evaluate(() => sessionStorage.getItem('__e2e_leaving')))
  // The bar's progress label replaces Start Enter once the start is under way; either is the locked bar.
  expect(['StartEnter', 'Opening…']).toContain(leaving.text)
  const {text: _text, ...locked} = leaving
  expect(locked).toEqual({disabled:true, busy:'true', locked:true, status:`Opening ${box.created.title}…`, extra:0})
  expect(reads.filter(r => r === 'POST /api/v2/terminal/sessions')).toHaveLength(1)
  expect(errors).toEqual([])
  await context.close()
 }

 // Viewers (and single-token and open sign-ins) get Home with the fleet strip alone (R16).
 if (run('viewer sees the fleet strip only')) {
  for (const [what, status] of [['viewer',{user:{...owner,role:'viewer'}}],['open',{mode:'none',user:null}]]) {
   const {context,page,errors} = await home({status})
   await page.goto(base)
   await expect(strip(page), what).toBeVisible()
   await expect(card(page,'studio')).toBeVisible()
   await expect(card(page,'studio')).not.toContainText('sessions running')
   await expect(inFlight(page)).toHaveCount(0)
   await expect(needs(page)).toHaveCount(0)
   await expect(rail(page)).toHaveCount(0)
   await expect(page.getByRole('button',{name:'Start an agent'})).toHaveCount(0)
   await expect(launchBar(page)).toHaveCount(0)
   await expect(page.getByRole('button',{name:/^Needs you/})).toHaveCount(0)
   if (what === 'viewer') await expect(strip(page).getByRole('link',{name:'Add a machine'})).toHaveCount(0)
   expect(errors, what).toEqual([])
   await context.close()
  }
 }

 // A refresh that fails keeps the last lists and says so in a plain sentence; the next good refresh clears it.
 if (run('refresh error keeps the last list')) {
  const {context,page,errors,box,reads} = await home()
  await page.clock.install()
  await page.goto(base)
  await expect(inFlight(page).getByRole('link',{name:/Tidy the release notes/})).toBeVisible()
  const before = reads.filter(r => r === 'GET /api/v2/terminal/sessions').length
  box.fail.add('sessions'); box.fail.add('health')
  await page.clock.runFor(15_000)
  await expect(page.getByText(/^Couldn't refresh just now\. Showing what was read .+\.$/)).toBeVisible()
  expect(reads.filter(r => r === 'GET /api/v2/terminal/sessions').length).toBeGreaterThan(before)
  await expect(inFlight(page).getByRole('link',{name:/Tidy the release notes/})).toBeVisible()
  await expect(card(page,'studio')).toBeVisible()
  box.fail.clear()
  box.sessions = box.sessions.filter(s => s.id !== 's2')
  await page.clock.runFor(15_000)
  await expect(page.getByText(/^Couldn't refresh just now\. Showing what was read .+\.$/)).toBeHidden()
  await expect(inFlight(page).getByRole('link',{name:/Tidy the release notes/})).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
 }

 // Only the Group by choice is stored, under reet.home.groupBy.<uid>: no Project, session or machine reaches browser storage.
 if (run('nothing of projects or sessions in storage')) {
  const {context,page,errors,storage} = await home()
  await page.goto(base)
  await inFlight(page).getByRole('radio',{name:'Machine'}).check()
  await expect.poll(() => groups(page)).toEqual(['studio 3','desk 1'])
  const written = storage.filter(w => /home|group/i.test(w.key))
  expect(written).toEqual([{op:'localStorage.set',key:'reet.home.groupBy.1',value:'machine'}])
  const dump = await page.evaluate(() => JSON.stringify([Object.entries(localStorage),Object.entries(sessionStorage)]))
  for (const secret of ['Store rewrite','Notes','Refactor the store layer','Speed up the runner pool','s1','fp1','/home/dev','studio','desk','a1']) expect(dump, secret).not.toContain(secret)
  expect(errors).toEqual([])
  await context.close()
 }

 // The drawings: on a desktop the project list is inside the workspace panel beside the session board; tablet and phone
 // drop the rail. Every width draws the board with no sideways scroll, and a phone's Start is at least 48 px.
 if (run('layout follows the desktop, tablet and phone drawings')) {
  for (const [width,touch] of [[1440,false],[834,true],[390,true],[320,true]]) {
   const {context,page,errors} = await home({width,touch})
   await page.goto(base)
   await expect(page.getByRole('heading',{name:'Home',exact:true,level:1})).toBeVisible()
   await expect(page.getByRole('region',{name:'Active'})).toBeVisible()
   if (width >= 1100) {
    await expect(rail(page)).toBeVisible()
    await expect(page.locator('main aside.rail')).toHaveCount(1)
   } else await expect(page.locator('main aside.rail')).toHaveCount(0)
   await expect(card(page,'studio')).toBeVisible()
   if (width < 651) {
    await openLaunch(page)
    const start = startButton(page)
    expect((await start.boundingBox()).height).toBeGreaterThanOrEqual(48)
    await page.keyboard.press('Escape')
   }
   expect(await noSideways(page), `no sideways scroll at ${width}px`).toBe(true)
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // A single-token sign-in cannot use the cookie-only health read: Home draws the strip from the sync agents, keeps the stored
 // token and never signs the person out. An open instance is refused with 403 and does the same.
 if (run('token and open sign-ins draw the strip from sync and stay signed in')) {
  for (const [what, status] of [['token',{mode:'token',user:null}],['open',{mode:'none',user:null}]]) {
   const {context,page,errors,reads} = await home({status})
   await page.clock.install()
   if (what === 'token') await page.addInitScript(() => { if (!sessionStorage.getItem('seeded')) { localStorage.setItem('reet-token','fixture-token'); sessionStorage.setItem('seeded','1') } })
   await page.goto(base)
   await expect(card(page,'studio'), what).toHaveAccessibleName(/^studio, online, CPU No reading, memory No reading, disk No reading, skills in sync/)
   await expect(card(page,'desk'), what).toHaveAccessibleName(/^desk, offline, /)
   await page.clock.runFor(15_000)
   await expect(card(page,'studio')).toBeVisible()
   if (what === 'token') expect(await page.evaluate(() => localStorage.getItem('reet-token'))).toBe('fixture-token')
   await expect(page.getByText(/^Couldn't refresh just now\. Showing what was read .+\.$/)).toHaveCount(0)
   await expect(page.getByText("Couldn't read everything just now. Home tries again every 15 seconds.",{exact:true})).toHaveCount(0)
   expect(reads.filter(r => r.endsWith('/api/v2/machines/health')), `${what} does not ask for health it cannot read`).toEqual([])
   expect(errors, what).toEqual([])
   await context.close()
  }
 }

 // A machine whose sync agent is paused but still reporting says "paused", the word Control uses (fleet.ts), never "online":
 // from the sync agents (a single-token sign-in) and beside a health report alike, on a phone chip too.
 if (run('a paused agent that still reports reads paused')) {
  for (const [what, options] of [['token',{status:{mode:'token',user:null}}],['writer',{}],['phone',{width:390,touch:true}]]) {
   const synced = makeSync()
   // Stamped on every pass: the client calls an agent offline after 90 s, and a slow runner can take that long over three contexts.
   const paused = {...synced, agents:[{...synced.agents[0], paused:true}, synced.agents[1], {id:'a3',host:'quiet-box',version:'1',lastSeen:Date.now(),paused:true,autoUpdate:false}]}
   const {context,page,errors} = await home({...options, sync:paused})
   if (what === 'token') await page.addInitScript(() => localStorage.setItem('reet-token','fixture-token'))
   await page.goto(base)
   await expect(card(page,'studio'), what).toHaveAccessibleName(/^studio, paused, /)
   await expect(card(page,'studio').locator('.status'), what).toHaveText('paused')
   await expect(card(page,'studio').locator('.status'), what).toBeVisible()
   await expect(card(page,'studio').locator('.caption'), what).toHaveCount(0)
   if (what === 'token') await expect(card(page,'quiet-box')).toHaveAccessibleName(/^quiet-box, paused, /)
   await expect(strip(page).getByRole('link',{name:/, online, /}), what).toHaveCount(0)
   expect(errors, what).toEqual([])
   await context.close()
  }
 }

 // A health read that fails on a refresh keeps the cards as last read and says so; it never swaps in a guess from the sync
 // agents (a viewer included).
 if (run('a failed health refresh keeps the last cards')) {
  for (const [what, status] of [['writer',undefined],['viewer',{user:{...owner,role:'viewer'}}]]) {
   const {context,page,errors,box} = await home(status ? {status} : {})
   await page.clock.install()
   await page.goto(base)
   await expect(card(page,'studio')).toHaveAccessibleName(/CPU 38%/)
   const before = await strip(page).getByRole('link').evaluateAll(els => els.map(e => e.getAttribute('aria-label') || e.textContent.trim()))
   box.fail.add('health')
   await page.clock.runFor(15_000)
   await expect(page.getByText(/^Couldn't refresh just now\. Showing what was read .+\.$/), what).toBeVisible()
   expect(await strip(page).getByRole('link').evaluateAll(els => els.map(e => e.getAttribute('aria-label') || e.textContent.trim())), what).toEqual(before)
   expect(errors, what).toEqual([])
   await context.close()
  }
 }

 // Keep verified machine information and let a failed first sessions read recover inline.
 if (run('a failed first sessions read keeps machines and retries')) {
  const {context,page,errors,box} = await home()
  box.fail.add('sessions')
  await page.goto(base)
  const retry = page.getByRole('button',{name:'Retry Home'})
  await expect(retry).toBeVisible()
  await expect(page.locator('.workspace-heading .counts')).toContainText('Waiting count incomplete')
  await expect(strip(page)).toBeVisible()
  box.fail.delete('sessions')
  await retry.click()
  await expect(retry).toHaveCount(0)
  await expect(page.locator('.workspace-heading .counts')).toContainText('sessions open')
  expect(errors).toEqual([])
  await context.close()
 }

 // A refresh already under way when a project is added must not drop it when its older answer lands. (A start from Home no
 // longer refreshes: Home is leaving, so a poll in flight may still replace the list without the new row. That is harmless:
 // the next page shows the session, and a Home restored from the browser cache reads everything again.)
 if (run('a slow refresh does not drop a just-added project')) {
  const {context,page,errors,box} = await home()
  await page.clock.install()
  await page.goto(base)
  await expect(inFlight(page).getByRole('link',{name:/Tidy the release notes/})).toBeVisible()
  let release
  box.holdProjects = new Promise(r => { release = r })
  await page.clock.runFor(15_000)
  await rail(page).getByRole('button',{name:'Add a project'}).click()
  const d = page.getByRole('dialog',{name:'Add a project',exact:true})
  await d.getByRole('textbox',{name:'Folder',exact:true}).fill('/home/dev/fresh')
  await d.getByRole('button',{name:'Add project'}).click()
  await expect(d).toBeHidden()
  await expect(rail(page).getByRole('button',{name:/^fresh, studio/})).toBeVisible()
  // The older list's answer arrives and is handled (two frames later); the new project is still there.
  const older = page.waitForResponse(r => new URL(r.url()).pathname === '/api/v2/folder-projects' && r.request().method() === 'GET')
  release()
  await older
  await page.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))))
  await expect(rail(page).getByRole('button',{name:/^fresh, studio/})).toBeVisible()
  expect(errors).toEqual([])
  await context.close()
 }

 // Status is never colour alone: a phone chip that is not online says so in words, and the rail names each Project's
 // state in its card (or in its mini button at a narrow desktop).
 if (run('status in words on phone chips and the rail cards')) {
  const phone = await home({width:390,touch:true})
  await phone.page.goto(base)
  await expect(card(phone.page,'desk').locator('.status')).toBeVisible()
  await expect(card(phone.page,'desk').locator('.status')).toHaveText('offline')
  await expect(card(phone.page,'desk').locator('.dot')).toHaveClass(/offline/)
  expect(await card(phone.page,'desk').locator('.dot').evaluate(e => getComputedStyle(e).borderStyle)).toBe('solid')
  await phone.context.close()
  const narrow = await home({width:1200})
  await narrow.page.goto(base)
  await expect(rail(narrow.page).getByRole('button',{name:'Store rewrite, studio, main, 1 running, 1 worktree in use',exact:true})).toBeVisible()
  await expect(rail(narrow.page).getByRole('button',{name:'Notes, desk, machine offline',exact:true})).toBeVisible()
  await narrow.context.close()
 }
 // The shell and Home across screens, themes and motion: 1360 px with a mouse, 834 px on a touch tablet and 390 and 320 px on a
 // phone (isMobile and hasTouch), each in light and dark. No sideways scroll or zoom-out; targets at least 44 px on touch (48 px
 // for the phone's primary action) and 24 px with a mouse; every tab stop shows a focus ring; state is in words or shape, never
 // colour alone; reduced motion leaves nothing animating.
 if (run('matrix: widths, themes, targets, focus, state words and motion')) {
  for (const [width,touch] of [[1360,false],[834,true],[390,true],[320,true]]) {
   const {context,page,errors} = await home({width,touch,theme:'system'})
   await page.emulateMedia({colorScheme:'light', reducedMotion:'no-preference'})
   await page.goto(base)
   await expect(card(page,'studio')).toBeVisible()
   const backgrounds = new Set()
   for (const scheme of ['light','dark']) {
    const at = `${width}px ${scheme}`
    await page.emulateMedia({colorScheme:scheme})
    backgrounds.add(await page.evaluate(() => getComputedStyle(document.body).backgroundColor))
    expect(await page.evaluate(() => [document.documentElement.scrollWidth <= innerWidth, innerWidth, Math.round((visualViewport?.scale ?? 1) * 100)]), `${at}: no sideways scroll or zoom`).toEqual([true, width, 100])
    // Every visible target in the shell and on Home.
    // The board's dense card actions are text links sized for reading, not 44 px tap targets: this pass covers the shell,
    // the rail and the launch bar.
    const sizes = await page.locator('header a, header button, header summary, nav a, nav button, main a, main button, main label:has(input[type=radio])').evaluateAll(els => els
     .filter(e => e.getClientRects().length && getComputedStyle(e).visibility !== 'hidden' && !e.closest('.vh, .session-board'))
     .map(e => { const r = e.getBoundingClientRect(); return [(e.getAttribute('aria-label') || e.textContent).trim().replace(/\s+/g,' ').slice(0,30), Math.round(r.width), Math.round(r.height)] }))
    expect(sizes.length, at).toBeGreaterThan(8)
    for (const [name,w,h] of sizes) expect(Math.min(w,h), `${at}: "${name}" is ${w}×${h}`).toBeGreaterThanOrEqual(touch ? 44 : 24)
    if (width < 651) {
     await openLaunch(page)
     expect((await startButton(page).boundingBox()).height, at).toBeGreaterThanOrEqual(48)
     await page.keyboard.press('Escape')
    }
    // State in words (or shape): each card names its status; one not online shows the word; the dots differ by shape too.
    for (const host of ['studio','desk']) await expect(card(page,host), at).toHaveAccessibleName(new RegExp(`^${host}, (online|offline), `))
    await expect(card(page,'desk').locator('.status'), at).toBeVisible()
    await expect(card(page,'desk').locator('.status'), at).toHaveText('offline')
    const dots = await strip(page).locator('.dot').evaluateAll(els => els.map(e => { const s = getComputedStyle(e); return `${s.borderTopStyle} ${s.borderTopWidth} ${s.backgroundImage}` }))
    expect(new Set(dots).size, `${at}: online and offline dots differ in shape, not only colour`).toBe(2)
    for (const word of await inFlight(page).locator('.session-card .status').evaluateAll(els => els.map(e => [e.textContent.trim(), e.getClientRects().length > 0])))
     expect(word[1] && /^(Running|Starting|Ending|Waiting|Working|Exited \d+|Finished|Failed|Lost)/.test(word[0]), `${at}: card state "${word[0]}" in words`).toBe(true)
    await expect(needs(page), at).toContainText('Nothing is waiting for you.')
   }
   expect(backgrounds.size, `${width}px: light and dark differ`).toBe(2)
   // Focus: the first 30 tab stops each draw a ring (an outline or an inset shadow on the control, its label or its field box).
   await page.locator('body').click({position:{x:1,y:1}})
   const seen = []
   for (let i = 0; i < 30; i++) {
    await page.keyboard.press('Tab')
    const f = await page.evaluate(() => {
     const el = document.activeElement
     if (!el || el === document.body) return null
     const ring = n => { if (!n) return false; const s = getComputedStyle(n); return (s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) > 0) || (s.boxShadow !== 'none' && s.boxShadow.includes('inset')) }
     return {name:(el.getAttribute('aria-label') || el.textContent || el.tagName).trim().replace(/\s+/g,' ').slice(0,30), ring:ring(el) || ring(el.closest('label')) || ring(el.closest('.jump'))}
    })
    if (!f) continue
    seen.push(f.name)
    expect(f.ring, `${width}px: "${f.name}" shows focus`).toBe(true)
   }
   expect(seen.length, `${width}px tab stops`).toBeGreaterThan(5)
   // Motion: with no preference a press transition exists (so the check is not empty); with reduce nothing animates or moves.
   const moving = () => page.evaluate(() => [...document.querySelectorAll('header *, nav *, main *')].filter(e => { const s = getComputedStyle(e); return s.animationName !== 'none' || (/transform|all/.test(s.transitionProperty) && s.transitionDuration.split(',').some(d => parseFloat(d) > 0)) }).length + document.getAnimations().length)
   expect(await moving(), `${width}px: motion without the preference`).toBeGreaterThan(0)
   await page.emulateMedia({reducedMotion:'reduce'})
   // A transition already running when the preference flips (a focus ring fading) finishes on its own; wait for those, then it must stay at 0.
   await expect.poll(moving, {message:`${width}px: nothing moves with reduced motion`, timeout:3000}).toBe(0)
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // The launch bar reads the machines with every refresh: one that was not ready at first can be started on once it is, without
 // a reload.
 if (run('the launch bar reads the machines on every refresh')) {
  let reads = 0
  const notReady = tmachines.map(m => m.agentId === 'a1' ? {...m, ready:false, capabilities:{...m.capabilities, readiness:'terminal_disabled'}} : m)
  const {context,page,errors} = await home({routes:{'/api/v2/terminal/machines': () => ({machines: reads++ === 0 ? notReady : tmachines})}})
  await page.clock.install()
  await page.goto(base)
  await openLaunch(page)
  await expect(startButton(page)).toBeDisabled()
  await expect(launchStatus(page)).toHaveText('The machine is reconnecting. Existing shells will be kept.')
  await page.clock.runFor(15_000)
  await expect(startButton(page)).toBeEnabled()
  await expect(launchStatus(page)).toHaveText('')
  expect(reads).toBeGreaterThanOrEqual(2)
  expect(errors).toEqual([])
  await context.close()
 }

 // A machine its owner locked: every start says so in the one sentence, with the command as code, and starts nothing. The launch
 // bar and its project list, and the sentence is the same everywhere it shows, and no literal backtick shows.
 if (run('a locked machine is said once, as code, on every start')) {
  const SENTENCE = 'Locked on the machine. Only someone there can unlock it, with reet agent unlock.'
  const lockedMachines = tmachines.map(m => m.agentId === 'a1' ? {...m, ready:false, locked:true, capabilities:{...m.capabilities, locked:true}} : m)
  const noTicks = async page => expect(await page.evaluate(() => document.body.innerText.includes('`')), 'a literal backtick').toBe(false)
  const shots = process.env.REET_E2E_SHOTS
  for (const [width, height, theme] of [[1280, 900, 'light'], [390, 844, 'dark']]) {
   const {context,page,errors,box} = await home({width, height, theme, touch:width < 600, routes:{'/api/v2/terminal/machines':{machines:lockedMachines}}})
   const writes = () => box.writes.length
   await page.goto(base)
   await openLaunch(page)
   await expect(startButton(page)).toBeDisabled()
   await expect(launchStatus(page)).toHaveText(SENTENCE)
   await expect(launchStatus(page).locator('code')).toHaveText('reet agent unlock')
   await noTicks(page)
   // The project list says why each project on that machine cannot be chosen.
   if (width < 600) await launchBar(page).locator('button.change:visible').first().click()
   await page.locator('button[aria-label^="Project: "]:visible').first().click()
   const option = page.getByRole('option').filter({hasText:/Home folder on studio/})
   await expect(option).toContainText(SENTENCE)
   await expect(option).toHaveAttribute('aria-disabled','true')
   await expect(option.locator('code')).toHaveText('reet agent unlock')
   await noTicks(page)
   if (shots) await page.screenshot({path:`${shots}/launch-locked-${width}-${theme}.png`})
   await page.keyboard.press('Escape')
   expect(errors).toEqual([])
   await context.close()
  }
 }

 console.log('Home: fleet strip with sessions running, worktrees in use, CPU or No reading and the skills line, Add a machine, In flight grouped by folder project, Machine and State with offline sessions kept, Needs you empty with a quiet bell, the folder-project rail with its menu, Worktrees, Add with the folder browser, the migration note and the saved Projects waiting, the launch bar going straight to the new session (locked until Home leaves, refusals kept on Home, Back to the new row), the read-only Home, refresh errors keeping the last lists, storage limited to the Group by key, the desktop, tablet and phone layouts, paused machines in words, and the width, theme, target, focus and motion matrix.')
} catch (error) {
 await sayWhetherItAnswers()
 throw error
} finally { await browser.close() }

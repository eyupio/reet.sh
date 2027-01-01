// Start an agent, on the machine and in a reet microVM: the choice "In a reet microVM / On the machine", what is posted for
// a folder, a repository, a saved project and a microVM that is there, the page that opens, and what is refused in the form.
// A plain terminal in a microVM, from its own form and from Home, which post a start as well. Synthetic API answers and a
// fixture terminal socket.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace } from './helpers/workspace.mjs'
import { serveStarts, stepsAt } from './helpers/starts.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})

const A = 'm-studio', VM = 'vmagent1', CLONE = 'c1'.repeat(16)
const caps = {protocolVersion:1,os:'linux',osUser:'dev',terminalEnabled:true,terminalControl:true,healthEnabled:true,readiness:'ready',launch:true,tools:['claude','codex'],worktree:true,browse:true,branches:true,agentsV2:true,commandHistory:true,repoClone:true,repoList:true}
const limits = {maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20}
const now = Date.now()
const project = {id:'fp-vm',host:VM,machine:'vm-a41f.studio',dir:'/home/ubuntu/reet/repos/acme/site',name:'site',isRepo:true,baseBranch:'main',worktreeDefault:'inherit',colour:'',defaultTool:'',defaultModel:'',defaultEffort:'',defaultYolo:false,hasStarterPrompt:false,note:'',position:1,createdAt:now,updatedAt:now,version:1,origin:'acme/site',cloned:true,temporary:true}
const FRESH = "A fresh reet microVM from this machine's template. Nothing else on studio is visible to it."
const LOST = "We didn't hear back, so the agent may have started. Check your sessions before starting another. If you close this and start again, a second agent may start."
const LIMITED = {status:429, json:{error:'Too many images at once. Slow down a moment, then try again.', code:'upload_rate_limited', message:'Too many images at once. Slow down a moment, then try again.'}}
const picture = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==', 'base64')

// One dialog, opened on a machine with `extra` capabilities; `known` are the saved projects, `more` what else is listed as a
// machine. A start is taken by the helper's server, whose own `machines` and `account` a test can change.
async function open({width, height = 900, theme, extra, routes = {}, known = [], more = [], terminal = false, starts = {}, clock = false, scale}) {
 const seen = {clones:[], creates:[]}
 const machines = [{agentId:A,host:'studio',ready:true,serverEnabled:true,capabilities:{...caps,...extra}}, ...more]
 const opened = await openWorkspace(browser, {width, height, theme, scale, touch:width<=800, sessionFocus:false, terminalStatus:active, terminalMachines:[], routes:{
  '/api/v2/terminal/machines': () => ({machines, vms:[]}),
  '/api/v2/terminal/sessions': req => {
   if (req.method() !== 'POST') return {sessions:seen.creates.length ? [seen.session] : []}
   const body = req.postDataJSON(); seen.creates.push(body)
   seen.session = {id:'s-new',agentId:body.agentId,title:body.title||'site',state:'running',createdAt:now,updatedAt:now,exitCode:null,...(body.tool || body.launch?.tool ? {tool:'claude'} : {})}
   return seen.session
  },
  '/api/v2/folder-projects': () => ({projects:known,savedWaiting:0}),
  '/api/v2/folder-projects/fp-vm': project,
  '/api/v2/folder-projects/github-repos': {repos:[{name:'acme/site',private:false,pushedAt:0}],more:false},
  '/api/v2/folder-projects/from-github': req => { seen.clones.push(req.postDataJSON()); return {status:202, json:{cloneId:CLONE, dir:'~/reet/repos/acme/site'}} },
  '/api/v2/terminal/commands': {commands:[]},
  '/api/v2/settings/yolo': {allowed:true, changedBy:'Sam'},
  '/api/v2/terminal/worktrees/status': {path:'',branch:'',changed:0,unpushed:0,paths:[],unreferenced:0,hidden:0,nested:false,incomplete:false},
  '/api/v2/machines/health': {serverNow:Date.now(),machines:[{agentId:A,host:'studio',state:'connected',capabilities:{...caps,...extra},connection:{connected:true,reportFresh:true,missedProbes:0,reconnects:0,path:'direct'}}]},
  ...routes,
 }})
 const {page} = opened, account = {yolo:true}, theirs = structuredClone(machines)
 for (const item of known) if (!routes[`/api/v2/folder-projects/${item.id}`]) await page.route(`**/api/v2/folder-projects/${item.id}`, route => route.fulfill({json:item}))
 const server = await serveStarts(page, {machines:theirs, projects:known, account, ...starts})
 await page.route('**/api/v2/terminal/sessions/*/attachments', route => route.fulfill({json:{ticket:'vm-start-ticket-0001'}}))
 await opened.context.routeWebSocket('**/api/v2/terminal/socket', socket => { socket.onMessage(message => { if (typeof message === 'string' && JSON.parse(message).ticket) { socket.send('{"type":"ready"}'); socket.send(Buffer.from('ready> ')) } }) })
 if (clock) await page.clock.install()
 await page.goto(`${base}/sessions?agent=${A}`)
 // The navigation, where a new session is started, is folded away on a phone.
 const entry = page.getByRole('button', {name:'Start a new session', exact:true}).first()
 const toggle = page.locator('.workspace-toolbar [aria-controls="terminal-sessions"]')
 await expect(async () => { if (await toggle.getAttribute('aria-expanded') !== 'true') await toggle.click(); await expect(entry).toBeVisible({timeout:1000}) }).toPass()
 await entry.click()
 await page.getByRole('region', {name:'New session', exact:true}).getByRole('button', {name:terminal ? 'Terminal session' : 'Agent session', exact:true}).click()
 const dialog = page.getByRole('region', {name:terminal ? 'New terminal session' : 'Start an agent', exact:true})
 if (!terminal) await dialog.getByRole('combobox', {name:'Project', exact:true}).selectOption({label:'A repository from GitHub…'})
 return {...opened, dialog, server, posts:server.seen.posts, machines:theirs, listed:machines, account, seen}
}
const able = {uploads:true, vmMake:true, vmEnd:true, vmHost:{...limits, signIns:['GH_TOKEN']}}
const runs = dialog => dialog.getByRole('radiogroup', {name:'Runs', exact:true})
// What the form says Start will do, one text a step.
const plan = dialog => dialog.getByRole('list', {name:'What happens when you press Start', exact:true}).locator('.what')
const start = dialog => dialog.getByRole('button', {name:'Start', exact:true})
const again = dialog => dialog.getByRole('button', {name:'Try the same request again', exact:true})
const status = dialog => dialog.locator('.launch-foot').getByRole('status')
const pick = (dialog, id) => dialog.getByRole('combobox', {name:'Project', exact:true}).selectOption(id)
const agentIs = (dialog, tool) => dialog.getByRole('combobox', {name:'Agent', exact:true}).selectOption(tool)
const say = dialog => dialog.getByRole('textbox', {name:/Opening prompt/}).fill('tidy the readme')
const onMachine = dialog => runs(dialog).getByRole('radio', {name:'On the machine', exact:true}).check()
async function startOn(dialog, repo = 'acme/site') {
 await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill(repo)
 await say(dialog)
 await start(dialog).click()
}
async function yolo(page, dialog, words = 'a new reet microVM on studio') {
 await dialog.getByRole('radio', {name:'YOLO', exact:true}).click()
 await expect(page.getByRole('alertdialog')).toContainText(words)
 await page.getByRole('alertdialog').getByRole('button', {name:'Start with YOLO'}).click()
 await expect(dialog.getByRole('radio', {name:'YOLO', exact:true})).toBeChecked()
}
const hex = expect.stringMatching(/^[0-9a-f]{32}$/)
/** All that is posted for a start of Claude Code with the prompt of `say`, with `more` for where it starts. */
const post = more => ({agentId:A, requestId:hex, title:'Tidy the readme', cols:100, rows:30, tool:'claude', prompt:'tidy the readme', titleOrigin:'prompt', ...more})
const own = {worktree:hex, project:'site'} // the worktree that the form asks for in a saved repository on the machine
/** The page that opens is the one of the start that was posted last, and the form is gone. */
async function onItsPage(page, dialog, posts) {
 await expect(page.locator('.start-steps')).toBeVisible()
 await expect(dialog).toHaveCount(0)
 const at = new URL(page.url())
 expect([at.pathname, ...['view', 'agent', 'start'].map(name => at.searchParams.get(name))]).toEqual(['/sessions', 'terminal', posts.at(-1).agentId, posts.at(-1).requestId])
}
const chat = {acp:true, acpStartOptions:true, acpWorktree:true, acpAgents:[{tool:'opencode',adapter:'opencode',state:'available'}]}
const site = {...project, id:'fp-site', host:A, machine:'studio', dir:'/home/u/site', baseBranch:'develop', origin:undefined, cloned:undefined, temporary:undefined, remote:'acme/site'}
const notes = {...site, id:'fp-notes', dir:'/home/u/notes', name:'notes', remote:undefined}
const saved = {known:[site, notes]}
/** Wide and high enough for a finger, on a page that is touched. */
async function fingertip(target) {
 const {width, height} = await target.boundingBox()
 expect(Math.min(width, height), 'at least 44 px both ways').toBeGreaterThanOrEqual(44)
}
const image = name => ({name, mimeType:'image/png', buffer:picture})
const attach = (dialog, ...names) => dialog.locator('input[type=file]').setInputFiles(names.map(image))

try {
 if (shots) await mkdir(shots, {recursive:true})
 // A repository in a new reet microVM, which is the default: the steps are said, one start is posted, and its page opens.
 for (const [width, theme] of [[390,'light'],[390,'dark'],[1440,'light'],[1440,'dark']]) {
  const {page, context, dialog, posts, seen, errors} = await open({width, theme, extra:able})
  try {
   await expect(runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})).toBeChecked()
   await expect(runs(dialog).getByRole('radio', {name:'On the machine', exact:true})).not.toBeChecked()
   await expect(runs(dialog).getByText(FRESH, {exact:true})).toBeVisible()
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await expect(dialog.getByText("reet destroys the microVM once its sessions are done, with anything in it that isn't on GitHub.", {exact:true})).toBeVisible()
   await expect(plan(dialog)).toHaveText(['New reet microVM on studio', 'Clone acme/site', 'As set for studio', 'Claude Code, in a terminal'])
   expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), 'no sideways scroll').toBe(true)
   if (shots) await page.screenshot({path:`${shots}/vm-start-${width}-${theme}.png`})
   await startOn(dialog)
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({where:'vm', repo:'acme/site'})])
   await expect(page.locator('.start-steps')).toContainText('Getting Claude Code ready')
   if (shots) await page.screenshot({path:`${shots}/vm-start-page-${width}-${theme}.png`})
   expect([seen.clones, seen.creates]).toEqual([[], []]) // the server clones and creates
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // An OpenCode chat runs what its folder brings, so the person says they trust it before anything is posted.
 {
  const {page, context, dialog, posts, errors} = await open({width:1440, theme:'light', extra:{...able, ...chat, tools:['claude','opencode']}})
  try {
   await agentIs(dialog, 'opencode')
   // The most the form asks for in one start, and a laptop still shows the whole page.
   await page.setViewportSize({width:1440, height:780})
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await dialog.getByRole('textbox', {name:/Opening prompt/}).click()
   await expect(dialog.getByRole('listbox')).toHaveCount(0)
   await expect(dialog.getByRole('combobox', {name:'Effort', exact:true})).toBeVisible()
   await expect.poll(() => page.evaluate(() => document.documentElement.scrollHeight), 'the page fits').toBeLessThanOrEqual(780)
   await startOn(dialog)
   const trust = dialog.getByRole('checkbox', {name:/^I trust this folder/})
   await expect(trust).toBeFocused()
   expect(posts).toEqual([])
   await trust.check()
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({tool:'opencode', structured:true, trust:true, where:'vm', repo:'acme/site'})])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // A yes is for where it was given. Trust in a clone in a microVM is not trust in the folder on the machine, and YOLO
 // confirmed for a new microVM is not YOLO on the machine itself.
 {
  const {page, context, dialog, posts, errors} = await open({width:1440, theme:'light', extra:{...able, ...chat, tools:['claude','opencode'], yolo:true}})
  try {
   await agentIs(dialog, 'opencode')
   const trust = dialog.getByRole('checkbox', {name:/^I trust this folder/})
   await trust.check()
   await yolo(page, dialog)
   await expect(trust).toBeChecked()
   await onMachine(dialog)
   await expect(dialog.getByRole('radio', {name:'Ask me', exact:true})).toBeChecked()
   await expect(trust).not.toBeChecked()
   await startOn(dialog)
   await expect(trust).toBeFocused()
   await trust.check()
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({tool:'opencode', structured:true, trust:true, where:'machine', repo:'acme/site'})])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // On the machine, with nothing saved there: the machine clones it. Nothing about a microVM is sent, and no folder.
 {
  const {page, context, dialog, posts, errors} = await open({width:1440, theme:'light', extra:able})
  try {
   await onMachine(dialog)
   await expect(runs(dialog).getByText('Runs on studio itself.', {exact:true})).toBeVisible()
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await expect(dialog.getByText(/^reet clones it to ~\/reet\/repos\/acme\/site on studio/)).toBeVisible()
   await startOn(dialog, 'https://github.com/acme/site.git')
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({where:'machine', repo:'acme/site'})])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // A repository that has become a project there since the form opened is found by the press, and started in that project. One
 // that becomes one after the press is said on the start's page.
 for (const late of [false, true]) {
  const known = [], there = {...project, id:'fp-old', host:A, machine:'studio', dir:'/home/dev/reet/repos/acme/site', origin:'acme/site'}
  const {page, context, dialog, server, posts, errors} = await open({width:1440, theme:'light', extra:able, known, routes:{'/api/v2/folder-projects/fp-old': there}})
  try {
   await onMachine(dialog)
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await say(dialog)
   if (!late) known.push(there)
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post(late ? {where:'machine', repo:'acme/site'} : {...own, where:'machine', dir:there.dir, projectId:'fp-old', base:'main'})])
   if (late) {
    const sentence = 'studio already has a project for that folder.'
    server.step(posts[0].requestId, {state:'failed', steps:stepsAt('code', {state:'failed', names:['machine','code','agent']}), code:'project_exists', sentence})
    await expect(page.locator('.start-steps').getByText(sentence, {exact:true})).toBeVisible()
   }
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // A press waits while the form looks whether the repository is a project there by now, and the page may read its machines again
 // meanwhile. When that moves the agent, the kind of session or where it runs, nothing is posted: the form says what it is now,
 // with the keyboard on it, and the trust that another agent needs is asked for. The next press starts that.
 const waits = [
  [{...chat, tools:['claude','opencode']}, {tools:['opencode']}, 'The agent is now OpenCode: press Start again if that is right.', ['combobox', 'Agent'], {tool:'opencode', structured:true, trust:true, where:'machine'}],
  [{...chat, tools:['claude']}, {acpAgents:[{tool:'claude',adapter:'claude-agent-acp',state:'available'}]}, 'The session is now a chat: press Start again if that is right.', ['combobox', 'Session'], {structured:true, where:'machine'}],
  [{}, able, 'The session now runs in a new reet microVM on studio: press Start again if that is right.', ['radio', 'In a reet microVM'], {where:'vm'}],
  [{}, {launch:false}, '', ['combobox', 'Machine'], {where:'machine'}],
 ]
 for (const [extra, becomes, sentence, [role, name], then] of waits) {
  let held, answer
  const {page, context, dialog, listed, machines, posts, errors} = await open({width:1440, theme:'light', extra, routes:{'/api/v2/folder-projects': async () => { const until = held; held = undefined; await until; return {projects:[],savedWaiting:0} }}})
  try {
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await say(dialog)
   held = new Promise(resolve => { answer = resolve })
   await start(dialog).click()
   await expect(status(dialog)).toHaveText('Looking for acme/site on studio…')
   for (const machine of [listed[0], machines[0]]) Object.assign(machine.capabilities, becomes)
   const reads = page.waitForResponse(response => response.url().endsWith('/api/v2/terminal/machines'))
   await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
   await reads
   const it = dialog.getByRole(role, {name, exact:true}), old = dialog.getByText('Update reet on this machine to start agents.', {exact:true})
   // The page takes its machines in with its other reads. Until the form shows them, the press would still be for what it was.
   await expect(sentence ? it : old).toHaveCount(1)
   if (then.tool) await expect(it).toHaveValue(then.tool)
   answer()
   await expect(status(dialog)).toHaveText(sentence)
   await expect(it).toBeFocused()
   expect(posts, 'nothing is posted that was not pressed for').toEqual([])
   if (!sentence) {
    await expect(old).toBeVisible()
    for (const machine of [listed[0], machines[0]]) machine.capabilities.launch = true
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
   }
   await start(dialog).click()
   if (then.trust) {
    await expect(status(dialog)).toHaveText('Tick “I trust this folder” to start the chat.')
    expect(posts).toEqual([])
    await dialog.getByRole('checkbox', {name:/^I trust this folder/}).check()
    await start(dialog).click()
   }
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({...then, repo:'acme/site'})])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // A repository that is a project there already, whose own agent is another: that agent is not the one that was pressed for, so
 // the form says which it is now, and the YOLO that was confirmed for the first is gone. A chat asks for the trust that nobody gave.
 for (const asks of [false, true]) {
  const there = {...project, id:'fp-old', host:A, machine:'studio', dir:'/home/dev/reet/repos/acme/site', defaultTool:asks ? 'opencode' : 'codex', origin:'acme/site'}
  const {page, context, dialog, posts} = await open({width:1440, theme:'light', extra:{yolo:true, ...chat, tools:['claude','codex','opencode']}, known:[there]})
  try {
   await expect(dialog.getByRole('combobox', {name:'Agent', exact:true})).toHaveValue('claude')
   await yolo(page, dialog, 'studio')
   await startOn(dialog)
   await expect(status(dialog)).toHaveText(`The agent is now ${asks ? 'OpenCode' : 'Codex'}: press Start again if that is right.`)
   await expect(dialog.getByRole('combobox', {name:'Agent', exact:true})).toBeFocused()
   await expect(dialog.getByRole('combobox', {name:'Project', exact:true})).toHaveValue('fp-old')
   await expect(dialog.getByRole('radio', {name:'Ask me', exact:true})).toBeChecked()
   expect(posts).toEqual([])
   await start(dialog).click()
   if (asks) {
    await expect(status(dialog)).toHaveText('Tick “I trust this folder” to start the chat.')
    const trust = dialog.getByRole('checkbox', {name:/^I trust this folder/})
    await expect(trust).toBeFocused()
    expect(posts).toEqual([])
    await trust.check()
    await start(dialog).click()
   }
   await onItsPage(page, dialog, posts)
   const its = {where:'machine', dir:there.dir, projectId:'fp-old'}
   expect(posts).toEqual([asks ? post({...its, tool:'opencode', structured:true, trust:true}) : post({...its, ...own, tool:'codex', base:'main'})])
  } finally { await context.close() }
 }
 // A folder on the machine, and a microVM that is there, are started in as they are.
 {
  const vm = {agentId:VM,host:'vm-a41f.studio',parentId:A,ready:true,serverEnabled:true,capabilities:caps}
  const inside = {...project, dir:'/home/ubuntu/reet/repos/acme/site'}
  const {page, context, dialog, posts, errors} = await open({width:1440, theme:'light', extra:able, known:[inside], more:[vm]})
  try {
   await pick(dialog, {label:'No project: start in a folder'})
   await dialog.getByRole('combobox', {name:'Folder', exact:true}).selectOption({label:'Type a path…'})
   await dialog.getByRole('textbox', {name:'Folder path', exact:true}).fill('/home/dev/scratch')
   await say(dialog)
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({where:'machine', dir:'/home/dev/scratch'})])
   await page.goto(`${base}/sessions?agent=${VM}`)
   await page.getByRole('button', {name:'Start a new session', exact:true}).first().click()
   await page.getByRole('region', {name:'New session', exact:true}).getByRole('button', {name:'Agent session', exact:true}).click()
   await pick(dialog, 'fp-vm')
   await say(dialog)
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts[1]).toEqual(post({agentId:VM, where:'machine', dir:inside.dir, projectId:'fp-vm', ...own, base:'main'}))
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // The folder of a project that keeps its agents to microVMs is not started in on the machine, however it was named.
 {
  const {context, dialog, posts, errors} = await open({width:1440, theme:'light', extra:able, known:[{...site, isolation:'vm'}]})
  try {
   await pick(dialog, {label:'No project: start in a folder'})
   await dialog.getByRole('combobox', {name:'Folder', exact:true}).selectOption({label:'Type a path…'})
   await dialog.getByRole('textbox', {name:'Folder path', exact:true}).fill(site.dir)
   await say(dialog)
   await start(dialog).click()
   await expect(dialog.getByText(/^site only lets agents work in a microVM\./).first()).toBeVisible()
   expect(posts).toEqual([])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // The answer to Start is lost: the next press asks for the same start, word for word, YOLO, trust and pictures included, and
 // nothing can be changed in between. One start is held, and its page opens.
 {
  const {page, context, dialog, server, posts, errors} = await open({width:1440, theme:'light', extra:{...able, ...chat, tools:['claude','opencode'], yolo:true}})
  try {
   await agentIs(dialog, 'opencode')
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await say(dialog)
   await dialog.getByRole('checkbox', {name:/^I trust this folder/}).check()
   await yolo(page, dialog)
   await attach(dialog, 'one.png')
   server.lose('post')
   await start(dialog).click()
   await expect(status(dialog)).toHaveText(LOST)
   await expect(again(dialog)).toBeFocused()
   await expect(plan(dialog)).toHaveText(['New reet microVM on studio', 'Clone acme/site', 'As set for studio', 'OpenCode, in a chat'])
   await expect(dialog.getByRole('combobox', {name:'Agent', exact:true})).toBeDisabled()
   await expect(dialog.getByRole('radio', {name:'Ask me', exact:true})).toBeDisabled()
   await again(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toHaveLength(2)
   expect(posts[0]).toEqual(post({tool:'opencode', structured:true, trust:true, yolo:true, where:'vm', repo:'acme/site', images:1}))
   expect(posts[1]).toEqual(posts[0])
   expect(server.seen.images).toHaveLength(1)
   await expect(page.locator('#terminal-sessions nav[aria-label="Terminal sessions"] li')).toHaveCount(1)
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // The held request is refused, as the machine has lost its agent meanwhile. The form has the other agent then, with that agent's
 // own model, and the next press starts it so.
 {
  let answer = {status:502, json:{error:'bad gateway'}}
  const {page, context, dialog, listed, machines, posts, errors} = await open({width:1440, theme:'light', extra:{}, known:[{...site, defaultTool:'claude', defaultModel:'opus'}], starts:{onpost:() => answer}})
  try {
   await pick(dialog, 'fp-site')
   const model = dialog.getByRole('button', {name:/^Model:/})
   await expect(model).toHaveAccessibleName('Model: opus')
   await say(dialog)
   await start(dialog).click()
   await expect(again(dialog)).toBeFocused()
   for (const machine of [listed[0], machines[0]]) machine.capabilities.tools = ['codex']
   const reads = page.waitForResponse(response => response.url().endsWith('/api/v2/terminal/machines'))
   await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
   await reads
   await expect(model).toHaveAccessibleName('Model: opus')
   answer = undefined
   await again(dialog).click()
   await expect(status(dialog)).toHaveText("That agent isn't installed on that machine.")
   await expect(dialog.getByRole('combobox', {name:'Agent', exact:true})).toHaveValue('codex')
   await expect(model).toHaveAccessibleName('Model: Agent default')
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   const first = post({...own, where:'machine', dir:site.dir, projectId:'fp-site', base:'develop', model:'opus'})
   expect(posts).toEqual([first, first, {...first, tool:'codex', model:undefined}])
   expect(posts[1].requestId).toBe(posts[0].requestId)
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // reet let go of that start before the next press: it is said, with the way to Sessions. What is started after that is another
 // start, which the person asks for.
 {
  const {page, context, dialog, server, posts} = await open({width:390, theme:'light', extra:able})
  try {
   server.lose('post')
   await startOn(dialog)
   await expect(again(dialog)).toBeEnabled()
   server.drop(posts[0].requestId)
   await again(dialog).click()
   await expect(status(dialog)).toContainText('reet no longer holds this start. If its session began, it is under Sessions.')
   const sessions = status(dialog).getByRole('link', {name:'Open Sessions (opens in a new tab)', exact:true})
   await expect(sessions).toHaveAttribute('href', '/sessions?view=terminal')
   await fingertip(sessions)
   expect(posts[1]).toEqual(posts[0])
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts[2]).toEqual(post({where:'vm', repo:'acme/site'}))
   expect(posts[2].requestId).not.toBe(posts[0].requestId)
  } finally { await context.close() }
 }
 // reet took the start and its answer was lost. A refusal without a code after that is a proxy's, whose server is away: it says nothing
 // of that start, so the request is held and asks about it until reet answers. Before that such a refusal lets go of it, as any does.
 {
  const proxy = status => ({status, contentType:'text/html', body:'<h1>No server is available to handle this request</h1>'})
  let answer = proxy(404)
  const {page, context, dialog, server, posts, errors} = await open({width:1440, theme:'light', extra:able})
  // It stands before the server, which is not asked.
  const sent = []
  await page.route(/\/terminal\/starts$/, route => { sent.push(route.request().postDataJSON()); return answer ? route.fulfill(answer) : route.fallback() })
  try {
   await startOn(dialog)
   await expect(status(dialog)).toHaveText('Something changed. Check again.')
   await expect(start(dialog)).toBeFocused()
   answer = undefined
   server.lose('post')
   await start(dialog).click()
   await expect(status(dialog)).toHaveText(LOST)
   for (const [code, sentence] of [[404, LOST], [403, LOST], [429, LOST], [401, LOST.replace(/^.*?started\./, "You've been signed out. Sign in again to continue.")]]) {
    answer = proxy(code)
    const answered = page.waitForResponse(/\/terminal\/starts$/)
    await again(dialog).click()
    await answered
    await expect(status(dialog), `after a ${code}`).toHaveText(sentence)
    await expect(again(dialog)).toBeFocused()
    await expect(dialog.getByRole('textbox', {name:/Opening prompt/})).toBeDisabled()
   }
   answer = undefined
   await again(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(sent.slice(2)).toEqual(Array(5).fill(sent[1]))
   expect(sent[1].requestId).not.toBe(sent[0].requestId)
   expect(posts, 'reet was asked twice, for one start').toEqual([sent[1], sent[1]])
   await expect(page.locator('#terminal-sessions nav[aria-label="Terminal sessions"] li')).toHaveCount(1)
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // A refusal stays in the form, in the server's words, with the keyboard in the field it is about. What was chosen is still
 // chosen, nothing is held, and the next press is a new start.
 const LOCKED = 'Locked on the machine. Run reet agent unlock there.'
 const refusals = [
  ['machine_locked', LOCKED, dialog => dialog.getByRole('combobox', {name:'Machine', exact:true}), {folder:true}],
  ['clone_limit', 'Five repositories are already being cloned. Wait for one to finish.', start, {status:429}],
  ['yolo_not_allowed', 'An owner or admin can allow YOLO for this account in Settings.', dialog => dialog.getByRole('radio', {name:'YOLO', exact:true}), {}],
  ['project_limit', 'You have 100 projects, the most reet keeps. Remove one first.', start, {status:409}],
  ['invalid_repo', 'Write the repository as owner/name, or paste its github.com link.', dialog => dialog.getByRole('combobox', {name:'Repository', exact:true}), {status:422, field:'repo'}],
  ['prompt_too_long', 'The image paths push the opening prompt past 8,000 bytes. Shorten the prompt or remove an image.', dialog => dialog.getByRole('textbox', {name:/Opening prompt/}), {status:422, field:'prompt'}],
 ]
 for (const [code, sentence, focused, how] of refusals) {
  let refuse = true
  const {page, context, dialog, machines, account, server, posts, errors} = await open({width:how.folder ? 390 : 1440, theme:how.folder ? 'dark' : 'light', extra:{...able, yolo:true}, ...saved,
   starts:{onpost:() => how.status && refuse ? {status:how.status, json:{error:sentence, code, message:sentence, ...(how.field ? {field:how.field} : {})}} : undefined}})
  try {
   const sure = code === 'yolo_not_allowed'
   if (how.folder) { machines[0].capabilities.locked = true; await pick(dialog, 'fp-site'); await onMachine(dialog); await say(dialog) }
   else { if (sure) { account.yolo = false; await yolo(page, dialog) } await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site'); await say(dialog) }
   await start(dialog).click()
   await expect(status(dialog)).toHaveText(sentence)
   await expect(focused(dialog)).toBeFocused()
   await expect(dialog.getByRole('textbox', {name:/Opening prompt/})).toHaveValue('tidy the readme')
   if (shots && how.folder) await page.screenshot({path:`${shots}/vm-start-refused.png`})
   expect(new URL(page.url()).searchParams.has('start')).toBe(false)
   refuse = false; machines[0].capabilities.locked = false; account.yolo = true
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toHaveLength(2)
   const where = how.folder ? {where:'machine', dir:site.dir, projectId:'fp-site', ...own, base:'develop'} : {where:'vm', repo:'acme/site', ...(sure ? {yolo:true} : {})}
   expect(posts).toEqual([post(where), post(where)])
   expect(posts[1].requestId).not.toBe(posts[0].requestId)
   expect(server.seen.images).toEqual([])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // A machine that has just gone is a refusal like any other, for the server says so: nothing is held, so every choice is still
 // there and can be changed, and the next press is another request.
 {
  const {page, context, dialog, server, machines, posts, errors} = await open({width:1440, theme:'light', extra:{...able, ...chat, tools:['claude','opencode'], yolo:true}, ...saved})
  try {
   await pick(dialog, 'fp-site')
   await onMachine(dialog)
   await agentIs(dialog, 'opencode')
   const trust = dialog.getByRole('checkbox', {name:/^I trust this folder/}), words = dialog.getByRole('textbox', {name:/Opening prompt/})
   await trust.check()
   await yolo(page, dialog, 'studio')
   await say(dialog)
   await attach(dialog, 'one.png')
   machines[0].ready = false
   await start(dialog).click()
   await expect(status(dialog)).toHaveText('That machine is reconnecting. Try again in a moment.')
   await expect(dialog.getByRole('combobox', {name:'Machine', exact:true})).toBeFocused()
   for (const yes of [trust, dialog.getByRole('radio', {name:'YOLO', exact:true}), runs(dialog).getByRole('radio', {name:'On the machine', exact:true})]) await expect(yes).toBeChecked()
   await expect(dialog.getByRole('button', {name:'Remove one.png', exact:true})).toBeEnabled()
   await expect(words).toHaveValue('tidy the readme')
   await words.fill('tidy the tests')
   machines[0].ready = true
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   const first = post({tool:'opencode', structured:true, trust:true, yolo:true, where:'machine', dir:site.dir, projectId:'fp-site', images:1})
   expect(posts).toEqual([first, {...first, title:'Tidy the tests', prompt:'tidy the tests'}])
   expect(posts[1].requestId).not.toBe(posts[0].requestId)
   expect(server.seen.images.map(one => one.id)).toEqual(posts.map(body => body.requestId))
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // After a refusal of YOLO, Ask me is one press away, and another agent asks again: neither sends a yes that is not there.
 for (const other of [false, true]) {
  const {page, context, dialog, account, posts} = await open({width:1440, theme:'light', extra:{...able, yolo:true}})
  try {
   account.yolo = false
   await yolo(page, dialog)
   await startOn(dialog)
   await expect(status(dialog)).toHaveText('An owner or admin can allow YOLO for this account in Settings.')
   if (other) await agentIs(dialog, 'codex')
   else await dialog.getByRole('radio', {name:'Ask me', exact:true}).check()
   await expect(dialog.getByRole('radio', {name:'Ask me', exact:true})).toBeChecked()
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts.map(body => !!body.yolo)).toEqual([true, false])
   expect(posts[1]).toEqual(post({...(other ? {tool:'codex'} : {}), where:'vm', repo:'acme/site'}))
  } finally { await context.close() }
 }
 // Three pictures, of which the server takes the second late. The form says which one it is sending and waits 5 s between tries,
 // and posts one start, after them. Until that is posted the form can be left, and nothing starts.
 for (const leaves of [false, true]) {
  const {page, context, dialog, server, posts, errors} = await open({width:leaves ? 1440 : 390, theme:'light', extra:able, clock:true, starts:{onimage:({n, tries}) => n === 1 && tries <= 2 ? LIMITED : undefined}})
  try {
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await say(dialog)
   await attach(dialog, 'one.png', 'two.png', 'three.png')
   if (!leaves) await fingertip(dialog.getByRole('button', {name:'Remove one.png', exact:true}))
   await start(dialog).click()
   const sent = () => server.seen.images.map(one => one.n)
   await expect(status(dialog)).toHaveText('Sending picture 2 of 3…')
   // What cannot be changed meanwhile all looks it.
   for (const locked of [dialog.getByRole('combobox', {name:'Project', exact:true}), dialog.getByRole('combobox', {name:'Repository', exact:true}), dialog.getByRole('textbox', {name:/Opening prompt/}), dialog.locator('.attachments li').first(),
    ...['Runs', 'Approvals'].map(name => dialog.getByRole('radiogroup', {name, exact:true}).locator('label.on')), ...['Use a prompt', 'Use a skill'].map(name => dialog.getByRole('button', {name, exact:true}))]) await expect(locked).toHaveCSS('opacity', '0.7')
   await expect.poll(sent).toEqual([0, 1])
   if (shots && !leaves) await page.screenshot({path:`${shots}/vm-start-pictures.png`})
   await page.clock.runFor(4000)
   expect(sent()).toEqual([0, 1])
   if (leaves) {
    await dialog.getByRole('button', {name:'Cancel', exact:true}).click()
    await expect(dialog).toHaveCount(0)
    await page.clock.runFor(20000)
    expect([sent(), posts]).toEqual([[0, 1], []])
    continue
   }
   await page.clock.runFor(1500)
   await expect.poll(sent).toEqual([0, 1, 1])
   await expect(status(dialog)).toHaveText('Sending picture 2 of 3…')
   expect(posts).toEqual([])
   await page.clock.runFor(5500)
   await onItsPage(page, dialog, posts)
   expect(sent()).toEqual([0, 1, 1, 1, 2])
   expect(posts).toEqual([post({where:'vm', repo:'acme/site', images:3})])
   expect(server.seen.images.every(one => one.id === posts[0].requestId)).toBe(true)
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // It gives up after 90 s, in the server's words. The next press sends them all again, for another start.
 {
  let full = true
  const {page, context, dialog, server, posts} = await open({width:1440, theme:'light', extra:able, clock:true, starts:{onimage:({n}) => full && n === 1 ? LIMITED : undefined}})
  try {
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await say(dialog)
   await attach(dialog, 'one.png', 'two.png', 'three.png')
   await start(dialog).click()
   await expect(status(dialog)).toHaveText('Sending picture 2 of 3…')
   const tries = () => server.seen.images.filter(one => one.n === 1).length
   for (let waited = 0; waited < 80; waited += 5) {
    const before = tries()
    await page.clock.runFor(5000)
    await expect.poll(tries).toBeGreaterThan(before)
   }
   await expect(status(dialog)).toHaveText('Sending picture 2 of 3…')
   await page.clock.runFor(5000)
   await page.clock.runFor(5000)
   await expect(status(dialog)).toHaveText('Picture 2 (two.png) was not sent. Too many images at once. Slow down a moment, then try again.')
   await expect(start(dialog)).toBeFocused()
   expect(posts).toEqual([])
   const first = server.seen.images[0].id
   full = false
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({where:'vm', repo:'acme/site', images:3})])
   expect(posts[0].requestId).not.toBe(first)
  } finally { await context.close() }
 }
 // A picture that is refused is named, and can be taken off there. One that arrived and is not there any more is sent again.
 {
  const full = 'The images of your other starts leave no room for this one. Try again once one of them has started.'
  let answer
  const {page, context, dialog, server, posts} = await open({width:1440, theme:'light', extra:able, starts:{onimage:({n}) => n === 1 ? answer : undefined, onpost:() => answer}})
  try {
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await say(dialog)
   await attach(dialog, 'one.png', 'two.png')
   for (const [code, sentence] of [['images_full', full], ['upload_too_large', 'That image is larger than the 5 MiB limit.']]) {
    answer = {status:413, json:{error:sentence, code, message:sentence}}
    await start(dialog).click()
    await expect(status(dialog)).toHaveText(`Picture 2 (two.png) was not sent. ${sentence}`)
    await expect(dialog.getByRole('button', {name:'Remove two.png', exact:true})).toBeFocused()
   }
   expect(posts).toEqual([])
   answer = undefined
   await dialog.getByRole('button', {name:'Remove two.png', exact:true}).click()
   server.seen.images.length = 0
   answer = {status:409, json:{error:'Not every image arrived. Attach them again.', code:'images_missing', message:'Not every image arrived. Attach them again.'}}
   await start(dialog).click()
   await expect(status(dialog)).toHaveText('Not every image arrived. Attach them again.')
   answer = undefined
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({where:'vm', repo:'acme/site', images:1}), post({where:'vm', repo:'acme/site', images:1})])
   expect(server.seen.images.map(one => one.id)).toEqual(posts.map(body => body.requestId))
  } finally { await context.close() }
 }
 // A host that hands its VMs no GitHub sign-in says what that costs.
 {
  const {context, dialog} = await open({width:1440, theme:'light', extra:{...able, vmHost:{...limits}}})
  try { await expect(runs(dialog).getByText(`${FRESH} Its microVMs are handed no GitHub sign-in, so only a public repository can be cloned and nothing can be pushed.`, {exact:true})).toBeVisible() } finally { await context.close() }
 }
 // How many microVMs run is said with the choice, and a full machine warns; on the machine itself it says neither.
 for (const [running, line] of [[1, '1 of 2 reet microVMs running on studio.'], [2, 'studio is running 2 of 2 reet microVMs, so another cannot start. End one, or raise the limit on Machines.']]) {
  const {context, dialog} = await open({width:1440, theme:'light', extra:{...able, vmHost:{...able.vmHost, running}}})
  try {
   await expect(runs(dialog).getByText(line)).toBeVisible()
   await onMachine(dialog)
   await expect(runs(dialog).getByText(line)).toHaveCount(0)
  } finally { await context.close() }
 }
 // A machine set to VM only offers no start on itself, and says that it insists.
 for (const [width, theme] of [[1440,'light'],[390,'dark']]) {
  const {context, dialog} = await open({width, theme, extra:{...able, vmHost:{...able.vmHost, only:true}}})
  try {
   await expect(runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})).toBeChecked()
   await expect(runs(dialog).getByRole('radio', {name:'On the machine', exact:true})).toHaveCount(0)
   await expect(runs(dialog).getByText(`${FRESH} studio is set to VM only, so agents start there in a reet microVM and not on the machine itself.`, {exact:true})).toBeVisible()
  } finally { await context.close() }
 }
 // A machine that cannot run VMs yet says why in place of the choice, and starts on itself.
 {
  const {page, context, dialog, posts} = await open({width:390, theme:'light', extra:{...able, vmHost:{...limits, missing:['There is no template yet.']}}})
  try {
   await expect(dialog.getByText('studio cannot run reet microVMs yet. There is no template yet.', {exact:true})).toBeVisible()
   await expect(dialog.getByRole('radio', {name:'In a reet microVM', exact:true})).toHaveCount(0)
   await startOn(dialog)
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({where:'machine', repo:'acme/site'})])
  } finally { await context.close() }
 }
 // A machine that says nothing about VMs offers none, and says so.
 {
  const {context, dialog} = await open({width:1440, theme:'light', extra:{}})
  try {
   await expect(dialog.getByRole('combobox', {name:'Repository', exact:true})).toBeVisible()
   await expect(dialog.getByRole('radio', {name:'In a reet microVM', exact:true})).toHaveCount(0)
   await expect(dialog.getByText('studio cannot run a reet microVM from here. Turn VMs on there with reet agent vm on, and update its reet if it is older than this one.', {exact:true})).toBeVisible()
  } finally { await context.close() }
 }
 // YOLO confirmed for a start in a microVM goes with the start. A microVM that refuses it is asked about on the start's page.
 {
  const {page, context, dialog, posts, errors} = await open({width:1440, theme:'light', extra:{...able, yolo:true}})
  try {
   await yolo(page, dialog)
   await startOn(dialog)
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({where:'vm', repo:'acme/site', yolo:true})])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // What the person chose by hand goes with the start: the model, the thinking level and the agent's own terminal.
 {
  const {page, context, dialog, posts, errors} = await open({width:1440, theme:'light', extra:{...able, acp:true, acpAgents:[{tool:'claude',adapter:'claude-agent-acp',state:'available',minimumVersion:'0.99.1',approval:true}]}})
  try {
   await expect(dialog.getByLabel('Session', {exact:true})).toHaveValue('reet')
   await dialog.getByLabel('Session', {exact:true}).selectOption('terminal')
   await dialog.getByRole('button', {name:/^Model:/}).click()
   await page.getByRole('listbox', {name:'Model'}).getByRole('option', {name:'Other…', exact:true}).click()
   await page.getByRole('textbox', {name:'Model name', exact:true}).fill('by-hand-1')
   await page.getByRole('button', {name:'Use', exact:true}).click()
   await dialog.getByRole('combobox', {name:'Thinking', exact:true}).selectOption('high')
   await startOn(dialog)
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({where:'vm', repo:'acme/site', model:'by-hand-1', effort:'high'})])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // A saved project with a repository on GitHub is offered the microVM too, and it is the choice already made. The start names
 // the project, which is how its clone gets the project's settings, and the branch it starts from.
 const SAVED_LINE = "The agent works on a branch from develop. Work in /home/u/site that isn't on GitHub is not in the clone. reet destroys the microVM once its sessions are done, with anything in it that isn't on GitHub."
 for (const [width, theme] of [[390,'dark'],[1440,'light']]) {
  const {page, context, dialog, posts, errors} = await open({width, theme, extra:able, ...saved})
  try {
   await pick(dialog, 'fp-site')
   await expect(runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})).toBeChecked()
   await expect(runs(dialog).getByText(FRESH, {exact:true})).toBeVisible()
   await expect(dialog.getByText(SAVED_LINE, {exact:true})).toBeVisible()
   // Nothing says the agent starts in the folder on the machine, and the Project field is described by nothing that is gone.
   await expect(plan(dialog)).toHaveText(['New reet microVM on studio', 'Clone acme/site', 'As set for studio', 'Claude Code, in a terminal'])
   expect(await dialog.getByRole('combobox', {name:'Project', exact:true}).getAttribute('aria-describedby')).toBeNull()
   await expect(dialog.getByRole('combobox', {name:'Repository', exact:true})).toHaveCount(0)
   expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), 'no sideways scroll').toBe(true)
   // A laptop shows the whole page: nothing to scroll for before Start.
   if (width === 1440) {
    await page.setViewportSize({width, height:780})
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollHeight), 'the page fits').toBeLessThanOrEqual(780)
   }
   if (shots) await page.screenshot({path:`${shots}/vm-start-saved-${width}-${theme}.png`})
   await say(dialog)
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({where:'vm', projectId:'fp-site', from:'github', code:'acme/site', base:'develop'})])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 {
  // On the machine is the start it has always been: in the project's folder, and nothing is cloned.
  const {page, context, dialog, posts} = await open({width:1440, theme:'light', extra:{...able, with:true}, ...saved})
  try {
   await pick(dialog, 'fp-site')
   // What belongs to the folder on the machine is left out while the start is in a microVM, and is back on the machine.
   const others = dialog.getByRole('group', {name:/Also in this session/}), latest = dialog.getByRole('group', {name:'Code for this worktree', exact:true})
   await expect(dialog.getByText(SAVED_LINE, {exact:true})).toBeVisible()
   await expect(others).toHaveCount(0)
   await expect(latest).toHaveCount(0)
   await onMachine(dialog)
   await expect(runs(dialog).getByText('Runs on studio itself.', {exact:true})).toBeVisible()
   await expect(others).toBeVisible()
   await expect(latest).toBeVisible()
   await expect(plan(dialog)).toHaveText(['studio', 'New worktree of /home/u/site, from develop', 'Claude Code, in a terminal'])
   await others.locator('summary').click()
   await others.getByRole('checkbox', {name:'notes', exact:true}).check()
   await say(dialog)
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({where:'machine', dir:'/home/u/site', projectId:'fp-site', ...own, base:'develop', with:[{projectId:'fp-notes', label:'change'}]})])
  } finally { await context.close() }
 }
 {
  // A project with no repository on GitHub is offered no microVM, and the line says what one needs.
  const {context, dialog} = await open({width:1440, theme:'light', extra:able, ...saved})
  try {
   await pick(dialog, 'fp-notes')
   await expect(runs(dialog)).toHaveCount(0)
   await expect(dialog.getByText('Update reet on studio to copy folders into VMs.', {exact:true})).toBeVisible()
   await expect(plan(dialog).nth(1)).toHaveText('New worktree of /home/u/notes, from develop')
  } finally { await context.close() }
 }
 {
  // A mistake the dialog can already see is said before anything is posted.
  const {context, dialog, posts} = await open({width:1440, theme:'light', extra:able, ...saved})
  try {
   await pick(dialog, 'fp-site')
   await dialog.getByRole('textbox', {name:/Opening prompt/}).fill('go')
   await start(dialog).click()
   await expect(dialog.getByText('Write the opening prompt as at least two words.', {exact:true}).first()).toBeVisible()
   expect(posts).toEqual([])
  } finally { await context.close() }
 }
 // A machine with no VM report says why, in place of the choice.
 {
  const {context, dialog} = await open({width:1440, theme:'light', extra:{vmEnd:true}})
  try { await expect(dialog.getByText('VMs are off on studio. Turn them on there with reet agent vm on to start in a reet microVM.', {exact:true})).toBeVisible() } finally { await context.close() }
 }
 // Changing the machine or the project puts the choice back on the VM.
 {
  const other = {agentId:'m-other',host:'attic',ready:true,serverEnabled:true,capabilities:{...caps,...able}}
  const {context, dialog} = await open({width:1440, theme:'light', extra:able, ...saved, more:[other]})
  try {
   const vmRadio = runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})
   await onMachine(dialog)
   await dialog.getByRole('combobox', {name:'Machine', exact:true}).selectOption('m-other')
   await expect(vmRadio).toBeChecked()
   await onMachine(dialog)
   await pick(dialog, 'fp-site')
   await expect(vmRadio).toBeChecked()
  } finally { await context.close() }
 }
 // A saved project with a remote starts from GitHub by default, and copying its folder waits for the machine to say it can.
 {
  const {context, dialog} = await open({width:1440, theme:'light', extra:able, ...saved})
  try {
   await pick(dialog, 'fp-site')
   const code = dialog.getByRole('radiogroup', {name:'Code', exact:true})
   await expect(code.getByRole('radio', {name:'Latest from GitHub', exact:true})).toBeChecked()
   await expect(code.getByRole('radio', {name:'Copy my folder', exact:true})).toBeDisabled()
   await expect(code.getByText('Update reet on studio to copy folders into VMs.', {exact:true})).toBeVisible()
   await expect(dialog.getByText(/that isn't on GitHub is not in the clone/)).toBeVisible()
  } finally { await context.close() }
 }
 // A project with no remote starts in a reet microVM from its folder, on a machine that copies: GitHub is there, off
 // with why, and the copy is chosen. Its sessions work in the copy itself, so the start names no branch to start from.
 for (const [width, theme] of [[390,'dark'],[1440,'light']]) {
  const plain = {...site, remote:undefined}
  const {page, context, dialog, posts, errors} = await open({width, theme, extra:{...able, vmHost:{...able.vmHost, copy:true}}, known:[plain]})
  try {
   await pick(dialog, 'fp-site')
   const code = dialog.getByRole('radiogroup', {name:'Code', exact:true})
   await expect(runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})).toBeChecked()
   await expect(code.getByRole('radio', {name:'Latest from GitHub', exact:true})).toBeDisabled()
   await expect(code.getByText('site has no GitHub remote.', {exact:true})).toBeVisible()
   await expect(code.getByRole('radio', {name:'Copy my folder', exact:true})).toBeChecked()
   await expect(plan(dialog)).toHaveText(['New reet microVM on studio', 'Copy /home/u/site', 'As set for studio', 'Claude Code, in a terminal'])
   expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), 'no sideways scroll').toBe(true)
   if (shots) await page.screenshot({path:`${shots}/vm-start-copy-${width}-${theme}.png`})
   await say(dialog)
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([post({where:'vm', projectId:'fp-site', from:'folder', code:'/home/u/site'})])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // The project was edited seconds ago, which the page has not read yet. Its YOLO and trust were given for the code that the form
 // shows, and on its machine, so the press is refused: the form shows what the project has now, with no yes for it, and nothing
 // else is lost. What the page reads after that is newer again.
 const attic = {agentId:'b'.repeat(16), host:'attic', ready:true, serverEnabled:true, capabilities:{...caps, ...able, ...chat, tools:['claude','opencode'], yolo:true, vmHost:{...able.vmHost, copy:true}}}
 for (const [width, theme, from, edit, shown, now, why] of [
  [390,'dark','github',{remote:'acme/other'},'Clone acme/site','Clone acme/other','The code is now acme/other'],
  [1440,'light','folder',{dir:'/home/u/other'},'Copy /home/u/site','Copy /home/u/other','The code is now /home/u/other'],
  [390,'light','folder',{host:attic.agentId, machine:'attic'},'Copy /home/u/site','Copy /home/u/site','The project is now on attic']]) {
  const edited = {...site, ...edit}, known = [site, notes], codeOf = p => from === 'folder' ? p.dir : p.remote
  const {page, context, dialog, posts, errors} = await open({width, theme, extra:attic.capabilities, more:[attic], known,
   routes:{'/api/v2/folder-projects/fp-site':() => { known[0] = edited; return edited }}, starts:{projects:[edited, notes]}})
  try {
   await pick(dialog, 'fp-site')
   if (from === 'folder') await dialog.getByRole('radio', {name:'Copy my folder', exact:true}).check()
   await agentIs(dialog, 'opencode')
   await say(dialog)
   await attach(dialog, 'one.png')
   const trust = dialog.getByRole('checkbox', {name:/^I trust this folder/})
   await trust.check()
   await yolo(page, dialog)
   await expect(plan(dialog).nth(1)).toHaveText(shown)
   await start(dialog).click()
   await expect(status(dialog)).toHaveText(`${why}: press Start again if that is right.`)
   await expect(dialog.getByRole('combobox', {name:'Project', exact:true})).toBeFocused()
   await expect(plan(dialog).nth(1)).toHaveText(now)
   await expect(dialog.getByRole('radio', {name:'Ask me', exact:true})).toBeChecked()
   await expect(trust).not.toBeChecked()
   if (shots) await page.screenshot({path:`${shots}/vm-start-other-code-${width}-${theme}.png`, fullPage:true})
   await start(dialog).click()
   await expect(trust).toBeFocused()
   expect(posts).toHaveLength(1)
   for (const [then, says] of [[{...edited, dir:`${edited.dir}-2`, remote:'acme/third'}, from === 'folder' ? `${now}-2` : 'Clone acme/third'], [edited, now]]) {
    known[0] = then
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange'))) // the page reads its projects as it is looked at again
    await expect(plan(dialog).nth(1)).toHaveText(says)
   }
   await trust.check()
   await start(dialog).click()
   await onItsPage(page, dialog, posts)
   const asks = {tool:'opencode', structured:true, trust:true, where:'vm', projectId:'fp-site', from, images:1}
   expect(posts).toEqual([post({...asks, yolo:true, code:codeOf(site)}), post({...asks, agentId:edited.host, code:codeOf(edited)})])
   expect(posts[1].requestId).not.toBe(posts[0].requestId)
   expect(errors.filter(error => !error.includes('409'))).toEqual([])
  } finally { await context.close() }
 }

 // A plain terminal from the New terminal form: a home-folder shell starts on the machine unless the VM is chosen, and
 // then in an empty reet microVM; a project's folder starts in a reet microVM by default, with that project's code.
 const empty = {...project, id:'fp-empty', dir:'/home/ubuntu', name:'ubuntu', isRepo:false, baseBranch:'', origin:'', cloned:false}
 const siteProject = {...project, id:'fp-site', host:A, machine:'studio', dir:'/home/dev/site', cloned:false, temporary:false}
 const folder = dialog => dialog.getByRole('textbox', {name:'Folder', exact:true})
 const steps = page => page.locator('.start-steps.terminal li .name'), stop = page => page.locator('.start-steps').getByRole('button', {name:'Stop', exact:true})
 for (const [width, theme] of [[1440,'light'],[390,'dark']]) {
  const {page, context, dialog, posts, server, seen, errors} = await open({width, theme, extra:able, terminal:true, known:[siteProject]})
  try {
   await expect(runs(dialog).getByRole('radio', {name:'On the machine', exact:true})).toBeChecked()
   await expect(runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})).not.toBeChecked()
   await expect(runs(dialog).getByText('Runs on studio itself.', {exact:true})).toBeVisible()
   // A project's folder: the VM first, its code from GitHub, and the copy waits for the machine.
   await folder(dialog).fill(siteProject.dir)
   await expect(runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})).toBeChecked()
   await expect(dialog.getByRole('radiogroup', {name:'Code', exact:true}).getByRole('radio', {name:'Latest from GitHub', exact:true})).toBeChecked()
   await expect(dialog.getByText('Update reet on studio to copy folders into VMs.', {exact:true})).toBeVisible()
   // A folder that is no project offers no VM; the home folder offers it again, not chosen.
   await folder(dialog).fill('/home/dev/elsewhere')
   await expect(runs(dialog)).toHaveCount(0)
   await folder(dialog).fill('')
   await expect(runs(dialog).getByRole('radio', {name:'On the machine', exact:true})).toBeChecked()
   expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), 'no sideways scroll').toBe(true)
   await runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true}).check()
   await expect(runs(dialog).getByText(FRESH, {exact:true})).toBeVisible()
   if (shots) await page.screenshot({path:`${shots}/vm-terminal-${width}-${theme}.png`})
   await dialog.getByRole('button', {name:'New terminal', exact:true}).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([{agentId:A, requestId:hex, title:'Terminal', cols:100, rows:30, where:'vm', empty:true}])
   // Its microVM is made by the server, and it has no code to wait for. Once its shell starts it is too late to stop it.
   await expect(steps(page)).toHaveText(['Machine', 'Shell'])
   await expect(stop(page)).toBeVisible()
   server.step(posts[0].requestId, {vm:{agentId:VM, host:'vm-a41f.studio'}, steps:stepsAt('shell', {names:['machine', 'shell']})})
   await expect(stop(page)).toHaveCount(0)
   expect([seen.clones, seen.creates]).toEqual([[], []])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 {
  const known = [siteProject], {page, context, dialog, posts, server, seen, errors} = await open({width:1440, theme:'light', extra:able, terminal:true, known})
  try {
   await folder(dialog).fill(siteProject.dir)
   await dialog.getByRole('button', {name:'New terminal', exact:true}).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([{agentId:A, requestId:hex, title:'Terminal · site', cols:100, rows:30, where:'vm', projectId:'fp-site', from:'github'}])
   await expect(steps(page)).toHaveText(['Machine', 'Code', 'Shell'])
   // Stopped while its code comes: the server is told, and the page says that no shell was started.
   server.step(posts[0].requestId, {vm:{agentId:VM, host:'vm-a41f.studio'}, steps:stepsAt('code', {names:['machine', 'code', 'shell']})})
   await expect(page.locator('.start-steps')).toContainText('Cloning acme/site from GitHub…')
   await stop(page).click()
   await expect(page.getByRole('heading', {name:'Stopping…', exact:true})).toBeVisible()
   expect(server.seen.stops).toEqual([posts[0].requestId])
   server.step(posts[0].requestId, {state:'stopped', steps:stepsAt('code', {state:'stopped', names:['machine', 'code', 'shell']})})
   await expect(page.getByRole('heading', {name:'Stopped before the terminal started', exact:true})).toBeVisible()
   await expect(page.locator('.session-screen .pill')).toHaveText('Stopped')
   // The project's own + fills in its folder, and on the machine itself the shell is that project's as well.
   await page.locator('#terminal-sessions').getByRole('button', {name:'New session in site', exact:true}).click()
   await page.getByRole('region', {name:'New session in site', exact:true}).getByRole('button', {name:'Terminal session', exact:true}).click()
   await expect(folder(dialog)).toHaveValue(siteProject.dir)
   await onMachine(dialog)
   // Its folder is changed elsewhere before the press: the form goes with it.
   known[0] = {...siteProject, dir:'/home/dev/shop'}
   await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
   await expect(folder(dialog)).toHaveValue('/home/dev/shop')
   await dialog.getByRole('button', {name:'New terminal', exact:true}).click()
   await onItsPage(page, dialog, posts)
   expect(posts[1]).toEqual({agentId:A, requestId:hex, title:'Terminal · shop', cols:100, rows:30, where:'machine', dir:'/home/dev/shop', projectId:'fp-site'})
   expect([seen.clones, seen.creates]).toEqual([[], []])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // Home's New terminal asks where the terminal runs on a machine that offers a VM, with the same defaults.
 {
  const {page, context, posts, seen, errors} = await open({width:1440, theme:'light', extra:able, terminal:true, known:[siteProject]})
  try {
   await page.addInitScript(() => localStorage.setItem('reet.home.sections.1', JSON.stringify({waiting:true, working:true, machines:true})))
   await page.goto(base)
   await page.getByRole('region', {name:'Your machines', exact:true}).getByRole('button', {name:'New on studio'}).click()
   await page.getByRole('menu', {name:'studio'}).getByRole('menuitem', {name:'New terminal'}).click()
   const dialog = page.getByRole('region', {name:'New terminal session', exact:true})
   await expect(runs(dialog).getByRole('radio', {name:'On the machine', exact:true})).toBeChecked()
   await runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true}).check()
   await dialog.getByRole('button', {name:'New terminal', exact:true}).click()
   await onItsPage(page, dialog, posts)
   expect(posts).toEqual([{agentId:A, requestId:hex, title:'Terminal', cols:100, rows:30, where:'vm', empty:true}])
   expect([seen.clones, seen.creates]).toEqual([[], []])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // Home keeps a lost request by project and source: Copy my folder after an unclear GitHub start is a start of its own.
 {
  let over = {status:502, json:{error:'bad gateway'}}
  const {page, context, posts, seen, errors} = await open({width:1440, theme:'light', extra:{...able, vmHost:{...able.vmHost, copy:true}}, terminal:true, known:[siteProject], starts:{onpost:() => { const answer = over; over = undefined; return answer }}})
  try {
   await page.addInitScript(() => { window.went = 0; navigation.addEventListener('navigate', event => { if (new URL(event.destination.url).pathname === '/sessions') { event.preventDefault(); window.went++ } }) }) // Home stays
   await page.addInitScript(() => localStorage.setItem('reet.rail.collapsed', '0'))
   await page.goto(base)
   const press = async (n, source) => {
    await page.getByRole('complementary', {name:'Projects'}).getByRole('listitem').getByRole('button', {name:'New session in site'}).click()
    await page.getByRole('region', {name:'New session in site', exact:true}).getByRole('button', {name:'Terminal session', exact:true}).click()
    const dialog = page.getByRole('region', {name:'New terminal session', exact:true})
    await expect(runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})).toBeChecked()
    if (source) await dialog.getByRole('radiogroup', {name:'Code', exact:true}).getByRole('radio', {name:source, exact:true}).check()
    await dialog.getByRole('button', {name:'New terminal', exact:true}).click()
    await expect.poll(() => posts.length).toBe(n)
   }
   await press(1)
   await expect(page.getByText("We didn't hear back, so the terminal may have started.", {exact:false})).toBeVisible()
   await press(2, 'Copy my folder')
   await expect.poll(() => page.evaluate(() => window.went)).toBe(1) // until then a press does nothing
   await press(3)
   const its = from => ({agentId:A, requestId:hex, title:'Terminal · site', cols:100, rows:30, where:'vm', projectId:'fp-site', from})
   expect(posts).toEqual([its('github'), its('folder'), its('github')])
   expect(posts[1].requestId).not.toBe(posts[0].requestId)
   expect(posts[2].requestId).toBe(posts[0].requestId)
   expect([seen.clones, seen.creates]).toEqual([[], []])
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // What the start gets of its project's variables, before Start: names, or none with the reason, or why it would be refused.
 // The server is asked about the place that the start is sent with, and its answer for one place is never shown for another.
 for (const [width, theme] of [[390,'light'],[390,'dark'],[1440,'light'],[1440,'dark']]) {
  const many = ['ANALYTICS_KEY', 'CI_TOKEN', 'DATABASE_URL', 'DEPLOY_TOKEN', 'OWTON_TOKEN', 'S'.repeat(64)]
  const TOO_OLD = "studio's reet is too old to give this session notes's variables. Update it."
  const LACKS = 'This microVM may not have OWTON_TOKEN yet. Stop it and start it on Machines, or start in a new one.'
  const OLD = 'This microVM may still hold variables that were removed or replaced. Stop it if it runs, then start it on Machines to clear them.'
  let plain = 0
  const asked = [], answers = {
   '{"project":"fp-site","dir":"/home/u/site"}': {project:'site', names:['CI_TOKEN', 'OWTON_TOKEN']},
   '{"vm":"new","project":"fp-site"}': {project:'site', names:many},
   '{"vm":"new","repo":"acme/two"}': {why:'more than one project on studio is of acme/two'},
   '{"vm":"new","repo":"acme/both"}': {project:'site', names:['CI_TOKEN', 'OWTON_TOKEN'], doubt:`${LACKS} ${OLD}`},
   '{"vm":"new","repo":"acme/old"}': {doubt:OLD},
   '{"project":"fp-notes","dir":"/home/u/notes"}': {refused:TOO_OLD},
   '{"vm":"new","project":"fp-notes"}': {refused:TOO_OLD},
   '{}': {why:'it starts in the home folder, for no project'},
  }
  const routes = {[`/api/v2/machines/${A}/skills`]: req => {
   const q = Object.fromEntries(new URL(req.url()).searchParams), {start, ...place} = q
   if (place.vm) delete place.dir // the skills' folder, on the host
   if (!start) { plain++; return {skills:[], host:'studio', machineSeen:now} }
   asked.push(Object.fromEntries(['vm', 'project', 'repo', 'dir'].filter(key => place[key]).map(key => [key, place[key]])))
   if (place.repo === 'acme/fails') return {status:500, json:{error:'no'}}
   return {skills:[], host:'studio', machineSeen:now, variables:answers[JSON.stringify(asked.at(-1))]}
  }}
  const {page, context, dialog, posts, errors} = await open({width, theme, scale:shots ? 2 : undefined, extra:able, routes, ...saved})
  try {
   const gets = dialog.locator('[data-gets]'), doubt = dialog.locator('[data-doubt]'), last = want => expect.poll(() => asked.at(-1)).toEqual(want)
   const shot = async name => { if (shots) { await gets.or(doubt).last().scrollIntoViewIfNeeded(); await page.screenshot({path:`${shots}/sheet-${name}-${width}-${theme}.png`}) } }
   await expect(gets).toHaveCount(0)
   expect(asked).toEqual([]) // no repository yet
   await pick(dialog, 'fp-site')
   await last({vm:'new', project:'fp-site'})
   await expect(gets.locator('summary')).toHaveText('Gets 6 variables from site')
   await expect(gets.getByText('OWTON_TOKEN')).toBeHidden()
   if (width === 390) await fingertip(gets.locator('summary'))
   await gets.locator('summary').click()
   await expect(gets.locator('p')).toHaveText(many.join(', '))
   await shot('many')
   await onMachine(dialog)
   await expect(gets).toHaveText('Gets 2 variables from site: CI_TOKEN, OWTON_TOKEN')
   await last({project:'fp-site', dir:'/home/u/site'})
   await shot('two')
   await pick(dialog, 'fp-notes')
   await expect(gets).toHaveText(`! ${TOO_OLD}`)
   await shot('refused')
   await dialog.getByRole('combobox', {name:'Project', exact:true}).selectOption({label:'A repository from GitHub…'})
   await expect(gets).toHaveCount(0)
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/else')
   await last({vm:'new', repo:'acme/else'}) // a repository goes in a VM first
   const before = [asked.length, plain]
   await onMachine(dialog)
   await expect.poll(() => plain).toBe(before[1] + 1) // the skills alone: a clone on the machine is no project yet
   expect(asked.length).toBe(before[0])
   await runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true}).check()
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/two')
   await expect(gets).toHaveText('Gets no project variables: more than one project on studio is of acme/two.')
   await shot('none')
   await expect(doubt).toHaveCount(0)
   // What reet is not sure of is said beside what it gets, or alone, and so is an answer that failed. Start goes on.
   for (const [repo, line, said] of [['both', 'Gets 2 variables from site: CI_TOKEN, OWTON_TOKEN', `${LACKS} ${OLD}`], ['old', '', OLD], ['fails', '', 'reet could not read which variables this gets.']]) {
    await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill(`acme/${repo}`)
    await expect(doubt).toHaveText(`! ${said}`)
    await expect(dialog.getByRole('status').filter({hasText:said})).toHaveText(`${line ? `${line} ` : ''}! ${said}`) // one answer is said once
    if (line) await expect(gets).toHaveText(line); else await expect(gets).toHaveCount(0)
    await expect(start(dialog)).toBeEnabled()
    await shot(`doubt-${repo}`)
   }
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await last({vm:'new', repo:'acme/site'})
   await expect(gets).toHaveCount(0) // nothing to say of it
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).press('Tab') // closes its list, which moves what is under it
   await onMachine(dialog) // saved there, so it is started on and not cloned
   await expect(gets).toHaveText('Gets 2 variables from site: CI_TOKEN, OWTON_TOKEN')
   expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), 'no sideways scroll').toBe(true)
   expect([posts.length, errors]).toEqual([0, []])
  } finally { await context.close() }
 }
 console.log('vm-start: ok')
} finally { await browser.close() }

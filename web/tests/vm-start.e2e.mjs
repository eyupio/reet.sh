// Start an agent, From GitHub, on a machine that can run VMs: the choice "In a reet microVM / On the machine", the steps of a
// start in a VM, and the session started on the new VM. Synthetic API answers and a fixture terminal socket.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})

const A = 'm-studio', VM = 'vmagent1', CLONE = 'c1'.repeat(16)
const caps = {protocolVersion:1,os:'linux',osUser:'dev',terminalEnabled:true,terminalControl:true,healthEnabled:true,readiness:'ready',launch:true,tools:['claude','codex'],worktree:true,browse:true,branches:true,agentsV2:true,commandHistory:true,repoClone:true,repoList:true}
const limits = {maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20}
const now = Date.now()
const project = {id:'fp-vm',host:VM,machine:'vm-a41f.studio',dir:'/home/ubuntu/reet/repos/acme/site',name:'site',isRepo:true,baseBranch:'main',worktreeDefault:'inherit',colour:'',defaultTool:'',defaultModel:'',defaultEffort:'',defaultYolo:false,hasStarterPrompt:false,note:'',position:1,createdAt:now,updatedAt:now,version:1,origin:'acme/site',cloned:true,temporary:true}
const FRESH = "A fresh reet microVM from this machine's template. Nothing else on studio is visible to it."

// One dialog, opened on a machine with `extra` capabilities. `answers` are the clone's status reads, in order.
async function open({width, theme, extra, answers, routes = {}, known = [], vmExtra = {}, vmProject = project, terminal = false}) {
 const seen = {clones:[], creates:[], vms:[]}
 const reads = [...answers]
 const opened = await openWorkspace(browser, {width, height:900, theme, touch:width<=800, sessionFocus:false, terminalStatus:active, terminalMachines:[], routes:{
  '/api/v2/terminal/machines': () => seen.fleetDown && seen.vms.length ? {status:500, json:{error:'unavailable'}} : ({machines:[{agentId:A,host:'studio',ready:true,serverEnabled:true,capabilities:{...caps,...extra}}], vms:seen.vms}),
  '/api/v2/terminal/sessions': req => {
   if (req.method() !== 'POST') return {sessions:seen.creates.length ? [seen.session] : []}
   const body = req.postDataJSON(); seen.creates.push(body)
   seen.session = {id:'s-new',agentId:body.agentId,title:body.title||'site',state:'running',createdAt:now,updatedAt:now,exitCode:null,...(body.tool || body.launch?.tool ? {tool:'claude'} : {})}
   return seen.session
  },
  '/api/v2/folder-projects': () => ({projects:[...known, ...(seen.vms.length ? [vmProject] : [])],savedWaiting:0}),
  '/api/v2/folder-projects/fp-vm': project,
  '/api/v2/folder-projects/github-repos': {repos:[{name:'acme/site',private:false,pushedAt:0}],more:false},
  '/api/v2/folder-projects/from-github': req => { seen.clones.push(req.postDataJSON()); return {status:202, json:{cloneId:CLONE, dir:'~/reet/repos/acme/site'}} },
  [`/api/v2/folder-projects/clones/${CLONE}`]: () => {
   const answer = reads.shift() ?? {state:'cloning',stage:'clone'}
   // The controller lists the VM once its agent has connected.
   if (answer.state === 'done') seen.vms = [{agentId:VM,host:'vm-a41f.studio',parentId:A,ready:true,serverEnabled:true,capabilities:{...caps,...extra,vmHost:undefined,vmMake:undefined,vmEnd:undefined,...vmExtra}}]
   return answer
  },
  '/api/v2/terminal/commands': {commands:[]},
  '/api/v2/settings/yolo': {allowed:true, changedBy:'Sam'},
  '/api/v2/terminal/worktrees/status': {path:'',branch:'',changed:0,unpushed:0,paths:[],unreferenced:0,hidden:0,nested:false,incomplete:false},
  '/api/v2/machines/health': {serverNow:Date.now(),machines:[{agentId:A,host:'studio',state:'connected',capabilities:{...caps,...extra},connection:{connected:true,reportFresh:true,missedProbes:0,reconnects:0,path:'direct'}}]},
  ...routes,
 }})
 await opened.page.route('**/api/v2/terminal/sessions/*/attachments', route => route.fulfill({json:{ticket:'vm-start-ticket-0001'}}))
 await opened.context.routeWebSocket('**/api/v2/terminal/socket', socket => { socket.onMessage(message => { if (typeof message === 'string' && JSON.parse(message).ticket) { socket.send('{"type":"ready"}'); socket.send(Buffer.from('ready> ')) } }) })
 const {page} = opened
 await page.goto(`${base}/sessions?agent=${A}`)
 // The navigation, where a new session is started, is folded away on a phone.
 const entry = page.getByRole('button', {name:'Start a new session', exact:true}).first()
 const toggle = page.locator('.workspace-actions [aria-controls="terminal-sessions"]')
 await expect(async () => { if (await toggle.getAttribute('aria-expanded') !== 'true') await toggle.click(); await expect(entry).toBeVisible({timeout:1000}) }).toPass()
 await entry.click()
 await page.getByRole('region', {name:'New session', exact:true}).getByRole('button', {name:terminal ? 'Terminal session' : 'Agent session', exact:true}).click()
 if (terminal) return {...opened, dialog:page.getByRole('region', {name:'New terminal session', exact:true}), seen}
 const dialog = page.getByRole('region', {name:'Start an agent', exact:true})
 await dialog.getByRole('combobox', {name:'Project', exact:true}).selectOption({label:'A repository from GitHub…'})
 return {...opened, dialog, seen}
}
const able = {vmMake:true, vmEnd:true, vmHost:{...limits, signIns:['GH_TOKEN']}}
const runs = dialog => dialog.getByRole('radiogroup', {name:'Runs', exact:true})
// What the form says Start will do, one text a step.
const plan = dialog => dialog.getByRole('list', {name:'What happens when you press Start', exact:true}).locator('.what')
async function startOn(dialog, repo = 'acme/site') {
 await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill(repo)
 await dialog.getByRole('textbox', {name:/Opening prompt/}).fill('tidy the readme')
 await dialog.getByRole('button', {name:'Start', exact:true}).click()
}

try {
 if (shots) await mkdir(shots, {recursive:true})
 for (const [width, theme] of [[390,'light'],[390,'dark'],[1440,'light'],[1440,'dark']]) {
  // In a reet microVM is the default: the steps are said, the VM is made and the session starts on it.
  const {page, context, dialog, seen, errors} = await open({width, theme, extra:able, answers:[{state:'cloning',stage:'vm'},{state:'cloning',stage:'clone'},{state:'done',project}]})
  try {
   await expect(runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})).toBeChecked()
   await expect(runs(dialog).getByRole('radio', {name:'On the machine', exact:true})).not.toBeChecked()
   await expect(runs(dialog).getByText(FRESH, {exact:true})).toBeVisible()
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await expect(dialog.getByText("reet destroys the microVM once its sessions are done, unless its clone holds work that isn't on GitHub.", {exact:true})).toBeVisible()
   await expect(plan(dialog)).toHaveText(['New reet microVM on studio', 'Clone acme/site', 'As set for studio', 'Claude Code, in a terminal'])
   expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), 'no sideways scroll').toBe(true)
   if (shots) await page.screenshot({path:`${shots}/vm-start-${width}-${theme}.png`})
   await startOn(dialog)
   await expect(dialog.getByText('Starting a reet microVM on studio…', {exact:true})).toBeVisible()
   await expect(dialog.getByText('Cloning acme/site in the microVM…', {exact:true})).toBeVisible({timeout:10000})
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.clones).toEqual([{host:A, repo:'acme/site', name:'', temporary:true, vm:true, from:'github'}])
   expect(seen.creates[0].agentId).toBe(VM)
   expect(seen.creates[0].launch ?? seen.creates[0]).toMatchObject({tool:'claude', dir:project.dir, projectId:'fp-vm', prompt:'tidy the readme'})
   await expect(dialog).toHaveCount(0)
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // An OpenCode chat runs what its folder brings, so the person says they trust it: once, before a VM is made. The word
 // goes with the code into the VM, where the session starts without asking again.
 {
  const chat = {tools:['claude','opencode'], acp:true, acpStartOptions:true, acpAgents:[{tool:'opencode',adapter:'opencode',state:'available'}]}
  const {page, context, dialog, seen, errors} = await open({width:1440, theme:'light', extra:{...able, ...chat}, answers:[{state:'cloning',stage:'vm'},{state:'done',project}]})
  try {
   await dialog.getByRole('combobox', {name:'Agent', exact:true}).selectOption('opencode')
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
   expect(seen.clones).toEqual([])
   await trust.check()
   await dialog.getByRole('button', {name:'Start', exact:true}).click()
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.clones).toHaveLength(1)
   expect(seen.creates[0].agentId).toBe(VM)
   expect(seen.creates[0].launch ?? seen.creates[0]).toMatchObject({tool:'opencode', structured:true, trust:true, prompt:'tidy the readme'})
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // A yes is for where it was given. Trust in a clone in a microVM is not trust in the folder on the machine, and YOLO
 // confirmed for a new microVM is not YOLO on the machine itself.
 {
  const chat = {tools:['claude','opencode'], yolo:true, acp:true, acpStartOptions:true, acpAgents:[{tool:'opencode',adapter:'opencode',state:'available'}]}
  const {page, context, dialog, errors} = await open({width:1440, theme:'light', extra:{...able, ...chat}, answers:[]})
  try {
   await dialog.getByRole('combobox', {name:'Agent', exact:true}).selectOption('opencode')
   const trust = dialog.getByRole('checkbox', {name:/^I trust this folder/}), yolo = dialog.getByRole('radio', {name:'YOLO', exact:true})
   await trust.check()
   await yolo.click()
   await expect(page.getByRole('alertdialog')).toContainText('a new reet microVM on studio')
   await page.getByRole('alertdialog').getByRole('button', {name:'Start with YOLO'}).click()
   await expect(yolo).toBeChecked()
   await expect(trust).toBeChecked()
   await runs(dialog).getByRole('radio', {name:'On the machine', exact:true}).check()
   await expect(dialog.getByRole('radio', {name:'Ask me', exact:true})).toBeChecked()
   await expect(trust).not.toBeChecked()
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // The microVM brings a chat the machine has no adapter for: the plan says what is started there, also once its reply is lost.
 {
  const chat = {acp:true, acpAgents:[{tool:'claude',adapter:'claude-agent-acp',state:'available',minimumVersion:'0.99.1',approval:true}]}
  const creates = []
  const {context, dialog} = await open({width:1440, theme:'light', extra:able, vmExtra:chat, answers:[{state:'done',project}], routes:{
   '/api/v2/terminal/sessions': req => { if (req.method() !== 'POST') return {sessions:[]}; creates.push(req.postDataJSON()); return {status:502, json:{error:'Bad gateway'}} },
  }})
  try {
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await expect(plan(dialog)).toHaveText(['New reet microVM on studio', 'Clone acme/site', 'As set for studio', 'Claude Code, in a terminal'])
   await startOn(dialog)
   await expect(dialog.getByRole('button', {name:'Try the same request again', exact:true})).toBeVisible({timeout:15000})
   expect(creates[0].launch ?? creates[0]).toMatchObject({tool:'claude', structured:true})
   await expect(plan(dialog)).toHaveText(['New reet microVM on studio', 'Clone acme/site', 'As set for studio', 'Claude Code, in a chat'])
  } finally { await context.close() }
 }
 // On the machine: nothing about a VM is sent, and the line says where it runs.
 {
  const {context, dialog, seen, errors} = await open({width:1440, theme:'light', extra:able, answers:[{state:'done',project:{...project,host:A,machine:'studio',dir:'/home/dev/reet/repos/acme/site'}}]})
  try {
   await runs(dialog).getByRole('radio', {name:'On the machine', exact:true}).check()
   await expect(runs(dialog).getByText('Runs on studio itself.', {exact:true})).toBeVisible()
   await dialog.getByRole('combobox', {name:'Repository', exact:true}).fill('acme/site')
   await expect(dialog.getByText(/^reet clones it to ~\/reet\/repos\/acme\/site on studio/)).toBeVisible()
   await startOn(dialog)
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.clones).toEqual([{host:A, repo:'acme/site', name:'', temporary:true}])
   expect(seen.creates[0].agentId).toBe(A)
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // A host that hands its VMs no GitHub sign-in says what that costs.
 {
  const {context, dialog} = await open({width:1440, theme:'light', extra:{...able, vmHost:{...limits}}, answers:[]})
  try { await expect(runs(dialog).getByText(`${FRESH} Its microVMs are handed no GitHub sign-in, so only a public repository can be cloned and nothing can be pushed.`, {exact:true})).toBeVisible() } finally { await context.close() }
 }
 // A machine set to VM only offers no start on itself, and says that it insists.
 for (const [width, theme] of [[1440,'light'],[390,'dark']]) {
  const {context, dialog} = await open({width, theme, extra:{...able, vmHost:{...able.vmHost, only:true}}, answers:[]})
  try {
   await expect(runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})).toBeChecked()
   await expect(runs(dialog).getByRole('radio', {name:'On the machine', exact:true})).toHaveCount(0)
   await expect(runs(dialog).getByText(`${FRESH} studio is set to VM only, so agents start there in a reet microVM and not on the machine itself.`, {exact:true})).toBeVisible()
  } finally { await context.close() }
 }
 // A machine that cannot run VMs yet says why in place of the choice, and starts on itself.
 {
  const {context, dialog, seen} = await open({width:390, theme:'light', extra:{...able, vmHost:{...limits, missing:['There is no template yet.']}}, answers:[{state:'done',project:{...project,host:A,machine:'studio'}}]})
  try {
   await expect(dialog.getByText('studio cannot run reet microVMs yet. There is no template yet.', {exact:true})).toBeVisible()
   await expect(dialog.getByRole('radio', {name:'In a reet microVM', exact:true})).toHaveCount(0)
   await startOn(dialog)
   await expect.poll(() => seen.clones.length, {timeout:15000}).toBe(1)
   expect(seen.clones[0].vm).toBeUndefined()
  } finally { await context.close() }
 }
 // A machine that says nothing about VMs offers none, and says so.
 {
  const {context, dialog} = await open({width:1440, theme:'light', extra:{}, answers:[]})
  try {
   await expect(dialog.getByRole('combobox', {name:'Repository', exact:true})).toBeVisible()
   await expect(dialog.getByRole('radio', {name:'In a reet microVM', exact:true})).toHaveCount(0)
   await expect(dialog.getByText('studio cannot run a reet microVM from here. Turn VMs on there with reet agent vm on, and update its reet if it is older than this one.', {exact:true})).toBeVisible()
  } finally { await context.close() }
 }
 // A VM whose skills had not come: the start stops and says so, and the next Start uses the VM that was made.
 {
  const {context, dialog, seen, errors} = await open({width:1440, theme:'light', extra:able, answers:[{state:'done',project,withoutSkills:true}]})
  try {
   await startOn(dialog)
   await expect(dialog.getByText('The microVM is ready, but its skills had not arrived. Start again to carry on without them.', {exact:true})).toBeVisible({timeout:10000})
   expect(seen.creates).toEqual([])
   // The machine it will start on is the VM, by its host's name, and nothing else can be picked in its place by mistake.
   await expect(dialog.getByRole('combobox', {name:'Machine', exact:true}).locator('option:checked')).toHaveText('studio · reet microVM')
   await dialog.getByRole('button', {name:'Start', exact:true}).click()
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.creates[0].agentId).toBe(VM)
   expect(seen.clones.length).toBe(1)
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // YOLO confirmed for a start in a microVM names the new microVM, so the one yes carries into it and the session starts
 // with YOLO. A microVM that refuses YOLO stops the start and says why; the next Start asks.
 for (const refuses of [false, true]) {
  const {page, context, dialog, seen, errors} = await open({width:1440, theme:'light', extra:{...able, yolo:true}, vmExtra:refuses ? {yolo:false} : {}, answers:[{state:'done',project}]})
  try {
   await dialog.getByRole('radio', {name:'YOLO', exact:true}).click()
   const confirm = page.getByRole('alertdialog')
   await expect(confirm).toContainText('a new reet microVM on studio')
   await confirm.getByRole('button', {name:'Start with YOLO'}).click()
   await expect(dialog.getByRole('radio', {name:'YOLO', exact:true})).toBeChecked()
   await startOn(dialog)
   if (refuses) {
    await expect(dialog.getByText('The microVM is ready, but YOLO cannot be used there: studio · reet microVM doesn’t accept YOLO sessions. Start to be asked.', {exact:true})).toBeVisible({timeout:10000})
    expect(seen.creates).toEqual([])
    await expect(dialog.getByRole('radio', {name:'Ask me', exact:true})).toBeChecked()
    await dialog.getByRole('button', {name:'Start', exact:true}).click()
   }
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.creates[0].agentId).toBe(VM)
   const launch = seen.creates[0].launch ?? seen.creates[0]
   if (refuses) expect(launch).not.toHaveProperty('yolo')
   else expect(launch).toMatchObject({yolo:true})
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // What the person chose by hand is theirs: the model, the thinking level and the agent's own terminal go into the VM
 // with the start, though the machine the dialog names has changed under them.
 {
  const chat = {acp:true, acpAgents:[{tool:'claude',adapter:'claude-agent-acp',state:'available',minimumVersion:'0.99.1',approval:true}]}
  const {page, context, dialog, seen, errors} = await open({width:1440, theme:'light', extra:{...able, ...chat}, answers:[{state:'done',project}]})
  try {
   await expect(dialog.getByLabel('Session', {exact:true})).toHaveValue('reet')
   await dialog.getByLabel('Session', {exact:true}).selectOption('terminal')
   await dialog.getByRole('button', {name:/^Model:/}).click()
   await page.getByRole('listbox', {name:'Model'}).getByRole('option', {name:'Other…', exact:true}).click()
   await page.getByRole('textbox', {name:'Model name', exact:true}).fill('by-hand-1')
   await page.getByRole('button', {name:'Use', exact:true}).click()
   await dialog.getByRole('combobox', {name:'Thinking', exact:true}).selectOption('high')
   await startOn(dialog)
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.creates[0].agentId).toBe(VM)
   const launch = seen.creates[0].launch ?? seen.creates[0]
   expect(launch).toMatchObject({tool:'claude', model:'by-hand-1', effort:'high', projectId:'fp-vm'})
   expect(launch).not.toHaveProperty('structured')
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // The VM was made but its details could not be read: the next Start reads them again and uses that VM. It never makes
 // another one.
 {
  const {context, dialog, seen} = await open({width:1440, theme:'light', extra:able, answers:[{state:'done',project}]})
  try {
   seen.fleetDown = true
   await startOn(dialog)
   await expect(dialog.getByText('The microVM is ready, but its details could not be read. Start again to read them: reet uses the microVM it made.', {exact:true})).toBeVisible({timeout:10000})
   expect(seen.creates).toEqual([])
   seen.fleetDown = false
   await dialog.getByRole('button', {name:'Start', exact:true}).click()
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.creates[0].agentId).toBe(VM)
   expect(seen.clones.length).toBe(1)
  } finally { await context.close() }
 }
 // A machine that says nothing about VMs never speaks of one, whatever else moves: here the repository is already a
 // project whose own agent is another, which drops the YOLO confirmation as it always has.
 {
  const there = {...project, id:'fp-old', host:A, machine:'studio', dir:'/home/dev/reet/repos/acme/site', defaultTool:'codex', origin:'acme/site'}
  const {page, context, dialog, seen} = await open({width:1440, theme:'light', extra:{yolo:true}, answers:[], known:[there], routes:{'/api/v2/folder-projects/fp-old': there}})
  try {
   await dialog.getByRole('radio', {name:'YOLO', exact:true}).click()
   await page.getByRole('alertdialog').getByRole('button', {name:'Start with YOLO'}).click()
   await startOn(dialog)
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.creates[0].agentId).toBe(A)
   expect(seen.clones).toEqual([])
   await expect(dialog.getByRole('radio', {name:'In a reet microVM', exact:true})).toHaveCount(0)
  } finally { await context.close() }
 }
 // A saved project with a repository on GitHub is offered the microVM too, and it is the choice already made. The VM's
 // clone is asked for like the project, which is how it gets the project's base branch and settings.
 const site = {...project, id:'fp-site', host:A, machine:'studio', dir:'/home/u/site', baseBranch:'develop', origin:undefined, cloned:undefined, temporary:undefined, remote:'acme/site'}
 const notes = {...site, id:'fp-notes', dir:'/home/u/notes', name:'notes', remote:undefined}
 const saved = {known:[site, notes], routes:{'/api/v2/folder-projects/fp-site': site, '/api/v2/folder-projects/fp-notes': notes}}
 const SAVED_LINE = "The agent works on a branch from develop. Work in /home/u/site that isn't on GitHub is not in the clone. reet destroys the microVM once its sessions are done, unless the clone holds work that isn't on GitHub."
 const pick = (dialog, id) => dialog.getByRole('combobox', {name:'Project', exact:true}).selectOption(id)
 for (const [width, theme] of [[390,'dark'],[1440,'light']]) {
  const {page, context, dialog, seen, errors} = await open({width, theme, extra:able, answers:[{state:'cloning',stage:'vm'},{state:'done',project}], ...saved})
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
   await dialog.getByRole('textbox', {name:/Opening prompt/}).fill('tidy the readme')
   await dialog.getByRole('button', {name:'Start', exact:true}).click()
   await expect(dialog.getByText('Starting a reet microVM on studio…', {exact:true})).toBeVisible()
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.clones).toEqual([{host:A, repo:'acme/site', name:'', temporary:true, vm:true, like:'fp-site', from:'github'}])
   expect(seen.creates[0].agentId).toBe(VM)
   expect(seen.creates[0].launch ?? seen.creates[0]).toMatchObject({tool:'claude', dir:project.dir, projectId:'fp-vm', prompt:'tidy the readme'})
   await expect(dialog).toHaveCount(0)
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 {
  // On the machine is the start it has always been: in the project's folder, and nothing is cloned.
  const {context, dialog, seen} = await open({width:1440, theme:'light', extra:{...able, with:true}, answers:[], ...saved})
  try {
   await pick(dialog, 'fp-site')
   // What belongs to the folder on the machine is left out while the start is in a microVM, and is back on the machine.
   const others = dialog.getByRole('group', {name:/Also in this session/}), latest = dialog.getByRole('group', {name:'Code for this worktree', exact:true})
   await expect(dialog.getByText(SAVED_LINE, {exact:true})).toBeVisible()
   await expect(others).toHaveCount(0)
   await expect(latest).toHaveCount(0)
   await runs(dialog).getByRole('radio', {name:'On the machine', exact:true}).check()
   await expect(runs(dialog).getByText('Runs on studio itself.', {exact:true})).toBeVisible()
   await expect(others).toBeVisible()
   await expect(latest).toBeVisible()
   await expect(plan(dialog)).toHaveText(['studio', 'New worktree of /home/u/site, from develop', 'Claude Code, in a terminal'])
   await dialog.getByRole('textbox', {name:/Opening prompt/}).fill('tidy the readme')
   await dialog.getByRole('button', {name:'Start', exact:true}).click()
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.clones).toEqual([])
   expect(seen.creates[0].agentId).toBe(A)
   expect(seen.creates[0].launch ?? seen.creates[0]).toMatchObject({dir:'/home/u/site', projectId:'fp-site'})
  } finally { await context.close() }
 }
 {
  // A project with no repository on GitHub is offered no microVM, and the line says what one needs.
  const {context, dialog} = await open({width:1440, theme:'light', extra:able, answers:[], ...saved})
  try {
   await pick(dialog, 'fp-notes')
   await expect(runs(dialog)).toHaveCount(0)
   await expect(dialog.getByText('Update reet on studio to copy folders into VMs.', {exact:true})).toBeVisible()
   await expect(plan(dialog).nth(1)).toHaveText('New worktree of /home/u/notes, from develop')
  } finally { await context.close() }
 }
 {
  // A mistake the dialog can already see is said before anything is made.
  const {context, dialog, seen} = await open({width:1440, theme:'light', extra:able, answers:[], ...saved})
  try {
   await pick(dialog, 'fp-site')
   await dialog.getByRole('textbox', {name:/Opening prompt/}).fill('go')
   await dialog.getByRole('button', {name:'Start', exact:true}).click()
   await expect(dialog.getByText('Write the opening prompt as at least two words.', {exact:true}).first()).toBeVisible()
   expect(seen.clones).toEqual([])
  } finally { await context.close() }
 }
 {
  // A microVM without the agent that was chosen stops and says so: it never starts another in its place unasked.
  const {context, dialog, seen} = await open({width:1440, theme:'light', extra:able, vmExtra:{tools:['claude']}, answers:[{state:'done',project}], ...saved})
  try {
   await pick(dialog, 'fp-site')
   await dialog.getByRole('combobox', {name:'Agent', exact:true}).selectOption('codex')
   await dialog.getByRole('textbox', {name:/Opening prompt/}).fill('tidy the readme')
   await dialog.getByRole('button', {name:'Start', exact:true}).click()
   await expect(dialog.getByText('The microVM is ready, but it has no Codex. Start again to start Claude Code there, or choose another agent.', {exact:true})).toBeVisible({timeout:15000})
   expect(seen.creates).toEqual([])
   await dialog.getByRole('button', {name:'Start', exact:true}).click()
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.clones.length).toBe(1)
   expect(seen.creates[0].agentId).toBe(VM)
   expect(seen.creates[0].launch ?? seen.creates[0]).toMatchObject({tool:'claude', projectId:'fp-vm'})
  } finally { await context.close() }
 }
 // A machine with no VM report says why, in place of the choice.
 {
  const {context, dialog} = await open({width:1440, theme:'light', extra:{vmEnd:true}, answers:[]})
  try { await expect(dialog.getByText('VMs are off on studio. Turn them on there with reet agent vm on to start in a reet microVM.', {exact:true})).toBeVisible() } finally { await context.close() }
 }
 // Changing the machine or the project puts the choice back on the VM.
 {
  const other = {agentId:'m-other',host:'attic',ready:true,serverEnabled:true,capabilities:{...caps,...able}}
  const {context, dialog} = await open({width:1440, theme:'light', extra:able, answers:[], ...saved, routes:{...saved.routes, '/api/v2/terminal/machines': {machines:[{agentId:A,host:'studio',ready:true,serverEnabled:true,capabilities:{...caps,...able}}, other], vms:[]}}})
  try {
   const vmRadio = runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})
   await runs(dialog).getByRole('radio', {name:'On the machine', exact:true}).check()
   await dialog.getByRole('combobox', {name:'Machine', exact:true}).selectOption('m-other')
   await expect(vmRadio).toBeChecked()
   await runs(dialog).getByRole('radio', {name:'On the machine', exact:true}).check()
   await pick(dialog, 'fp-site')
   await expect(vmRadio).toBeChecked()
  } finally { await context.close() }
 }
 // A saved project with a remote starts from GitHub by default, and copying its folder waits for the machine to say it can.
 {
  const {context, dialog} = await open({width:1440, theme:'light', extra:able, answers:[], ...saved})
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
 // with why, and the copy is chosen. Its sessions work in the copy itself, so the start asks for no worktree.
 for (const [width, theme] of [[390,'dark'],[1440,'light']]) {
  const plain = {...site, remote:undefined}
  const copied = {...project, origin:undefined, cloned:undefined, dir:'/home/ubuntu/reet/repos/site', copiedFrom:'fp-site'}
  const copies = {vmMake:true, vmEnd:true, vmHost:{...limits, signIns:['GH_TOKEN'], copy:true}}
  const {page, context, dialog, seen, errors} = await open({width, theme, extra:copies, answers:[{state:'cloning',stage:'vm'},{state:'done',project:copied}], known:[plain], vmProject:copied,
   routes:{'/api/v2/folder-projects/fp-site': plain, '/api/v2/folder-projects/fp-vm': copied}})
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
   await dialog.getByRole('textbox', {name:/Opening prompt/}).fill('tidy the readme')
   await dialog.getByRole('button', {name:'Start', exact:true}).click()
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.clones).toEqual([{host:A, repo:'', name:'', temporary:true, vm:true, like:'fp-site', from:'folder'}])
   expect(seen.creates[0].agentId).toBe(VM)
   const launch = seen.creates[0].launch ?? seen.creates[0]
   expect(launch).toMatchObject({tool:'claude', dir:copied.dir, projectId:'fp-vm', prompt:'tidy the readme'})
   expect(launch.worktree).toBeUndefined()
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // A start passes its source on.
 {
  const {context, dialog, seen} = await open({width:1440, theme:'light', extra:able, answers:[{state:'done',project}]})
  try {
   await startOn(dialog)
   await expect.poll(() => seen.clones.length, {timeout:15000}).toBe(1)
   expect(seen.clones[0].from).toBe('github')
  } finally { await context.close() }
 }
 // A plain terminal from the New terminal form: a home-folder shell starts on the machine unless the VM is chosen, and
 // then in an empty reet microVM; a project's folder starts in a reet microVM by default, with that project's code.
 const empty = {...project, id:'fp-empty', dir:'/home/ubuntu', name:'ubuntu', isRepo:false, baseBranch:'', origin:'', cloned:false}
 const siteProject = {...project, id:'fp-site', host:A, machine:'studio', dir:'/home/dev/site', cloned:false, temporary:false}
 const folder = dialog => dialog.getByRole('textbox', {name:'Folder', exact:true})
 for (const [width, theme] of [[1440,'light'],[390,'dark']]) {
  const {page, context, dialog, seen, errors} = await open({width, theme, extra:able, terminal:true, known:[siteProject], vmProject:empty, answers:[{state:'cloning',stage:'vm'},{state:'done',project:empty}]})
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
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.clones).toEqual([{host:A, repo:'', name:'', temporary:true, vm:true, empty:true}])
   expect(seen.creates[0].agentId).toBe(VM)
   expect(seen.creates[0].launch ?? seen.creates[0]).toMatchObject({dir:'/home/ubuntu', projectId:'fp-empty'})
   expect((seen.creates[0].launch ?? seen.creates[0]).tool).toBeUndefined()
   await expect(dialog).toHaveCount(0)
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 {
  const {context, dialog, seen, errors} = await open({width:1440, theme:'light', extra:able, terminal:true, known:[siteProject], answers:[{state:'done',project}]})
  try {
   await folder(dialog).fill(siteProject.dir)
   await dialog.getByRole('button', {name:'New terminal', exact:true}).click()
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.clones).toEqual([{host:A, repo:'acme/site', name:'', temporary:true, vm:true, like:'fp-site', from:'github'}])
   expect(seen.creates[0].agentId).toBe(VM)
   expect(seen.creates[0].launch ?? seen.creates[0]).toMatchObject({dir:project.dir, projectId:'fp-vm'})
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // Home's New terminal asks where the terminal runs on a machine that offers a VM, with the same defaults.
 {
  const {page, context, seen, errors} = await open({width:1440, theme:'light', extra:able, terminal:true, known:[siteProject], vmProject:empty, answers:[{state:'done',project:empty}]})
  try {
   await page.route(url => new URL(url).pathname === '/sessions', route => route.fulfill({status:200, contentType:'text/html', body:'<title>t</title>'}))
   await page.addInitScript(() => localStorage.setItem('reet.home.sections.1', JSON.stringify({waiting:true, working:true, machines:true})))
   await page.goto(base)
   await page.getByRole('region', {name:'Your machines', exact:true}).getByRole('button', {name:'New on studio'}).click()
   await page.getByRole('menu', {name:'studio'}).getByRole('menuitem', {name:'New terminal'}).click()
   const dialog = page.getByRole('region', {name:'New terminal session', exact:true})
   await expect(runs(dialog).getByRole('radio', {name:'On the machine', exact:true})).toBeChecked()
   await runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true}).check()
   await dialog.getByRole('button', {name:'New terminal', exact:true}).click()
   await expect.poll(() => seen.creates.length, {timeout:15000}).toBe(1)
   expect(seen.clones).toEqual([{host:A, repo:'', name:'', temporary:true, vm:true, empty:true}])
   expect(seen.creates[0].agentId).toBe(VM)
   expect(seen.creates[0].launch ?? seen.creates[0]).toMatchObject({dir:'/home/ubuntu', projectId:'fp-empty'})
   await expect(page).toHaveURL(/\/sessions\?/)
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 // A microVM the controller says is gone is let go: the next press makes a new one instead of failing again.
 {
  const posts = []
  const sessions = req => {
   if (req.method() !== 'POST') return {sessions:[]}
   const body = req.postDataJSON(); posts.push(body)
   if (posts.length === 1) return {status:409, json:{error:'vm-a41f is gone.', code:'vm_destroyed'}}
   return {id:'s-new',agentId:body.agentId,title:body.title,state:'running',createdAt:now,updatedAt:now,exitCode:null}
  }
  const again = {...empty, id:'fp-empty2', host:'vmagent2'}
  const {context, dialog, seen} = await open({width:1440, theme:'light', extra:able, terminal:true, vmProject:empty, routes:{'/api/v2/terminal/sessions': sessions}, answers:[{state:'done',project:empty},{state:'done',project:again}]})
  try {
   await runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true}).check()
   await dialog.getByRole('button', {name:'New terminal', exact:true}).click()
   await expect(dialog.getByText('vm-a41f is gone.')).toBeVisible({timeout:15000})
   await dialog.getByRole('button', {name:/^(New terminal|Retry creation)$/}).click()
   await expect.poll(() => posts.length, {timeout:15000}).toBe(2)
   expect(seen.clones).toHaveLength(2)
   expect(posts[1].agentId).toBe('vmagent2')
  } finally { await context.close() }
 }
 // Home keeps a microVM for a retry by project and source: Copy my folder after an unclear GitHub start makes its own.
 {
  const posts = []
  const sessions = req => {
   if (req.method() !== 'POST') return {sessions:[]}
   const body = req.postDataJSON(); posts.push(body)
   if (posts.length === 1) return {status:500, json:{error:'down'}}
   return {id:'s-new',agentId:body.agentId,title:body.title,state:'running',createdAt:now,updatedAt:now,exitCode:null}
  }
  const copied = {...project, id:'fp-copy', host:'vmagent2', dir:'/home/ubuntu/reet/repos/site', origin:'', cloned:false, copiedFrom:'fp-site'}
  const {page, context, seen} = await open({width:1440, theme:'light', extra:{...able, vmHost:{...able.vmHost, copy:true}}, terminal:true, known:[siteProject], routes:{'/api/v2/terminal/sessions': sessions}, answers:[{state:'done',project},{state:'done',project:copied}]})
  try {
   await page.route(url => new URL(url).pathname === '/sessions', route => route.fulfill({status:200, contentType:'text/html', body:'<title>t</title>'}))
   await page.addInitScript(() => localStorage.setItem('reet.rail.collapsed', '0'))
   await page.goto(base)
   const terminalIn = async () => {
    await page.getByRole('complementary', {name:'Projects'}).getByRole('listitem').filter({hasNotText:'vm-a41f'}).getByRole('button', {name:'New session in site'}).click()
    await page.getByRole('region', {name:'New session in site', exact:true}).getByRole('button', {name:'Terminal session', exact:true}).click()
    return page.getByRole('region', {name:'New terminal session', exact:true})
   }
   let dialog = await terminalIn()
   await expect(runs(dialog).getByRole('radio', {name:'In a reet microVM', exact:true})).toBeChecked()
   await dialog.getByRole('button', {name:'New terminal', exact:true}).click()
   await expect.poll(() => posts.length, {timeout:15000}).toBe(1)
   await expect(page.getByText("We didn't hear back, so the terminal may have started.", {exact:false})).toBeVisible()
   dialog = await terminalIn()
   await dialog.getByRole('radiogroup', {name:'Code', exact:true}).getByRole('radio', {name:'Copy my folder', exact:true}).check()
   await dialog.getByRole('button', {name:'New terminal', exact:true}).click()
   await expect.poll(() => posts.length, {timeout:15000}).toBe(2)
   expect(seen.clones.map(c => c.from)).toEqual(['github', 'folder'])
   expect(posts[1].agentId).toBe('vmagent2')
  } finally { await context.close() }
 }
 console.log('vm-start: ok')
} finally { await browser.close() }

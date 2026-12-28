// A session on a VM says its host's name and "in a VM" wherever it is listed, a destroyed VM's says so too, and a VM
// is never one of the machines to start on. Synthetic API answers and a fixture terminal socket.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})

const caps = {protocolVersion:1,os:'linux',osUser:'dev',terminalEnabled:true,terminalControl:true,healthEnabled:true,readiness:'ready',launch:true,tools:['claude','codex'],worktree:true,browse:true,branches:true,agentsV2:true,commandHistory:true}
const studio = {agentId:'m-studio',host:'studio',ready:true,serverEnabled:true,capabilities:caps}
// The controller lists VMs apart from the machines. The second is a destroyed VM's record, kept for its session; the
// third has no session, so it is nobody's machine on these pages.
const vms = [
 {agentId:'vmagent1',host:'vm-a41f.studio',parentId:'m-studio',ready:true,serverEnabled:true,capabilities:caps},
 {agentId:'vmagent2',host:'vm-9c02.studio',parentId:'m-studio',ready:false,serverEnabled:true,gone:true},
 {agentId:'vmagent3',host:'vm-77d0.studio',parentId:'m-studio',ready:true,serverEnabled:true,capabilities:caps},
]
const IN_VM = 'studio · reet microVM', DESTROYED = 'studio · reet microVM, destroyed'
const health = () => ({serverNow:Date.now(),machines:[{agentId:studio.agentId,host:studio.host,state:'connected',capabilities:caps,connection:{connected:true,reportFresh:true,missedProbes:0,reconnects:0,path:'direct'}}]})
const session = (id, agentId, title, state) => ({id,agentId,title,state,createdAt:Date.now()-7_200_000,updatedAt:Date.now()-720_000,exitCode:null,tool:'claude'})
const sessions = [
 session('sv1','vmagent1','Fix the importer','running'),
 session('sv2','vmagent2','Tidy the docs','ended'),
 session('sh1','m-studio','Review the store','running'),
]

async function open({width, theme, path}) {
 const opened = await openWorkspace(browser, {width, height:900, theme, touch:width<=800, sessionFocus:false, terminalStatus:active, terminalMachines:[studio], routes:{
  '/api/v2/terminal/machines': {machines:[studio], vms},
  '/api/v2/machines/health': () => health(),
  '/api/v2/terminal/sessions': {sessions},
  '/api/v2/folder-projects': {projects:[],savedWaiting:0},
  '/api/v2/terminal/commands': {commands:[]},
  '/api/v2/terminal/worktrees/status': {path:'',branch:'',changed:0,unpushed:0,paths:[],unreferenced:0,hidden:0,nested:false,incomplete:false},
 }})
 await opened.page.route('**/api/v2/terminal/sessions/*/attachments', route => route.fulfill({json:{ticket:'vm-session-ticket-0001'}}))
 await opened.context.routeWebSocket('**/api/v2/terminal/socket', socket => { socket.onMessage(message => { if (typeof message === 'string' && JSON.parse(message).ticket) { socket.send('{"type":"ready"}'); socket.send(Buffer.from('ready> ')) } }) })
 await opened.page.goto(`${base}${path}`)
 return opened
}
// Nothing a person reads names a VM by its record or its id, or calls its machine unavailable. The navigation
// capitalises its lines, so the words are compared without their case.
async function noRawNames(page) {
 const text = (await page.locator('body').innerText()).toLowerCase()
 for (const raw of ['vm-a41f', 'vm-9c02', 'vm-77d0', 'vmagent', 'unavailable machine', 'choose an enrolled machine']) expect(text, raw).not.toContain(raw)
}

try {
 if (shots) await mkdir(shots, {recursive:true})
 for (const [width, theme] of [[390,'light'],[390,'dark'],[1440,'light'],[1440,'dark']]) {
  // The workspace with no session chosen: its list of sessions to pick up.
  {
   const {page, context, errors} = await open({width, theme, path:'/sessions'})
   try {
    // Wide, the navigation lists it as well.
    await expect(page.getByRole('button', {name:/Fix the importer.*studio · reet microVM/}).first()).toBeVisible()
    await noRawNames(page)
    expect(errors).toEqual([])
   } finally { await context.close() }
  }
  // The Sessions page. Its Machine filter names a VM once for each that a session is on, and no other.
  {
   const {page, context, errors} = await open({width, theme, path:'/sessions?view=list'})
   try {
    await expect(page.getByText('Fix the importer').first()).toBeVisible()
    await expect(page.locator('main').getByText(IN_VM).locator('visible=true').first()).toBeVisible()
    await expect(page.locator('main').getByText(DESTROYED).locator('visible=true').first()).toBeVisible()
    await page.getByRole('button', {name:'Filters & sort'}).click()
    await expect(page.locator('#sessions-filters').getByLabel('Machine', {exact:true})).toBeVisible()
    expect(await page.locator('#sessions-filters').getByLabel('Machine', {exact:true}).locator('option').allInnerTexts()).toEqual(['Any machine', 'studio', IN_VM, DESTROYED])
    await noRawNames(page)
    if (shots) await page.screenshot({path:`${shots}/vm-session-list-${width}-${theme}.png`})
    expect(errors).toEqual([])
   } finally { await context.close() }
  }
  // The session's own screen: its machine is known, so it is named and nothing says to choose one.
  {
   const {page, context, errors} = await open({width, theme, path:'/sessions?agent=vmagent1&session=sv1'})
   try {
    await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
    await expect(page.locator('.session-screen .head')).toContainText(IN_VM)
    // The session navigation, where it is shown beside the session, names the VM's session's machine too.
    // As drawn, too: a machine and the thing on it both keep their own letters.
    if (width > 800) await expect(page.locator('#terminal-sessions li').filter({hasText:'Fix the im'})).toContainText('studio · reet microVM', {useInnerText:true})
    // Health lists machines, never their VMs, so the panel goes by the VM's own record.
    if (width > 800) await expect(page.locator('.panel-top .connection')).toHaveText('Machine online')
    await noRawNames(page)
    if (shots) await page.screenshot({path:`${shots}/vm-session-screen-${width}-${theme}.png`})
    // Nothing offers to start on the VM: the chooser names no machine, and Start an agent lists the machines alone.
    await page.getByRole('button', {name:'New session'}).first().click()
    const chooser = page.getByRole('region', {name:'New session', exact:true})
    await expect(chooser.getByText('Agent session')).toBeVisible()
    await expect(chooser).not.toContainText('microVM')
    await chooser.getByText('Agent session').click()
    const start = page.getByRole('region',{name:'Start an agent',exact:true})
    await expect(start.getByLabel('Machine')).toBeVisible()
    expect(await start.getByLabel('Machine').locator('option').allInnerTexts()).toEqual(['Choose a machine', 'studio'])
    expect(errors).toEqual([])
   } finally { await context.close() }
  }
  // A destroyed VM's session is still there to read, and says what became of its VM.
  {
   const {page, context, errors} = await open({width, theme, path:'/sessions?agent=vmagent2&session=sv2'})
   try {
    await expect(page.locator('.session-screen .head')).toContainText(DESTROYED)
    await expect(page.locator('.session-screen .head')).not.toContainText('last known')
    if (shots) await page.screenshot({path:`${shots}/vm-session-destroyed-${width}-${theme}.png`})
    await noRawNames(page)
    // It says the session has ended, and nothing tells the person to set a machine up: there is none to set up.
    await expect(page.locator('.workspace-notice.ended-banner')).toBeVisible()
    await expect(page.locator('.workspace-notice:not(.ended-banner)')).toHaveCount(0)
    await expect(page.getByText(/background agent|reet agent/)).toHaveCount(0)
    expect(errors).toEqual([])
   } finally { await context.close() }
  }
  // Home.
  {
   const {page, context, errors} = await open({width, theme, path:'/'})
   try {
    await expect(page.getByText('Fix the importer').first()).toBeVisible()
    // A card folds its machine line away until its details are shown.
    await page.getByRole('button', {name:'Show details for Fix the importer'}).click()
    await expect(page.locator('.machine-line').filter({hasText:IN_VM}).locator('visible=true')).toHaveCount(1)
    await page.getByRole('button', {name:'Show details for Tidy the docs'}).click()
    await expect(page.locator('.machine-line').filter({hasText:DESTROYED}).locator('visible=true')).toHaveCount(1)
    // The list groups a session with no project under its machine.
    await page.getByRole('button', {name:'List', exact:true}).click()
    await expect(page.getByText(`No project · ${IN_VM}`).locator('visible=true').first()).toBeVisible()
    await expect(page.getByText(`No project · ${DESTROYED}`).locator('visible=true').first()).toBeVisible()
    await noRawNames(page)
    if (shots) await page.screenshot({path:`${shots}/vm-session-home-${width}-${theme}.png`})
    expect(errors).toEqual([])
   } finally { await context.close() }
  }
 }
 // A link opens the session it names whatever machine it says: a Factory link names the VM's host, and a Usage link none.
 for (const [path, id, agentId, title] of [
  ['/sessions?agent=m-studio&session=sv1', 'sv1', 'vmagent1', 'Fix the importer'],
  ['/sessions?session=sh1', 'sh1', 'm-studio', 'Review the store'],
 ]) {
  const {page, context, errors} = await open({width:1440, theme:'light', path})
  try {
   await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
   await expect(page.locator('.session-screen .head')).toContainText(title)
   await expect(page.getByText('This session has ended')).toHaveCount(0)
   await expect(page).toHaveURL(url => url.searchParams.get('agent') === agentId && url.searchParams.get('session') === id)
   expect(errors).toEqual([])
  } finally { await context.close() }
 }
 console.log('vm-session: ok')
} finally { await browser.close() }

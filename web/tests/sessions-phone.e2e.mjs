// Sessions on a phone and held sideways (PR H): the session screen's slim header and keyboard-open layout, the sideways
// layout, and the project rail on the Sessions screen. Synthetic API answers and a fixture terminal socket.
import { chromium, expect } from '@playwright/test'
import { active, machineWith, openWorkspace, terminalMachine } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})
// REET_E2E_ONLY=<section> runs one section, so each can be watched failing before its fix.
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name
// These sections are about the full session chrome on a phone, so each starts with focus mode off (terminal-focus.e2e.mjs covers it on).
const open = options => openWorkspace(browser, {sessionFocus:false, ...options})

// The agents fixture shaped like the mock-up: reet and site report, desk does not; a live terminal answers its socket.
const caps = os => ({protocolVersion:1,os,osUser:'dev',terminalEnabled:true,terminalControl:true,healthEnabled:true,readiness:'ready',launch:true,tools:['claude','codex'],worktree:true,browse:true,branches:true,agentsV2:true})
const tmachines = [['a1','studio'],['a2','server'],['a3','desk']].map(([agentId,host]) => ({agentId,host,ready:agentId !== 'a3',serverEnabled:true,capabilities:caps('linux')}))
const health = () => ({serverNow:Date.now(),machines:tmachines.map(m => ({agentId:m.agentId,host:m.host,state:m.agentId === 'a3' ? 'unreachable' : 'connected',capabilities:m.capabilities,connection:{connected:m.agentId !== 'a3',reportFresh:m.agentId !== 'a3',missedProbes:0,reconnects:0,path:'direct'}}))})
const fproject = (id, name, host, machine, colour, position) => ({id,host,machine,dir:`/home/dev/${name}`,name,isRepo:true,baseBranch:'main',worktreeDefault:'inherit',colour,defaultTool:'',defaultModel:'',hasStarterPrompt:false,note:'',position,createdAt:1,updatedAt:1,version:1})
const fprojects = [fproject('p1','reet','a1','studio','green',0), fproject('p2','site','a2','server','blue',1), fproject('p3','notes','a3','desk','',2)]
const fsessions = [
 {id:'s1',agentId:'a1',title:'Refactor the store layer',state:'running',createdAt:Date.now()-7_200_000,updatedAt:Date.now()-720_000,exitCode:null,tool:'claude',model:'sonnet',projectId:'p1',worktreePath:'/home/dev/.reet/worktrees/reet/reet/a1b2c3d4e5f60718',worktreeRepo:'reet',worktreeBranch:'reet/reet-a1b2c3d4e5f60718'},
 {id:'s2',agentId:'a2',title:'Speed up the runner pool',state:'running',createdAt:Date.now()-7_200_000,updatedAt:Date.now()-2_040_000,exitCode:null,tool:'claude',projectId:'p2',yolo:true},
 {id:'s3',agentId:'a3',title:'Review code',state:'running',createdAt:Date.now()-7_200_000,updatedAt:Date.now()-540_000,exitCode:null,tool:'codex',projectId:'p3'},
]
// A visual viewport whose height a test can shrink, as an on-screen keyboard does.
const keyboardHook = () => {
 const events=new EventTarget(),real=window.visualViewport
 let height=null
 const visual={get width(){return innerWidth},get height(){return height??innerHeight},offsetTop:0,offsetLeft:0,pageTop:0,pageLeft:0,scale:1,
  addEventListener:(...args)=>{events.addEventListener(...args);real?.addEventListener(...args)},removeEventListener:(...args)=>{events.removeEventListener(...args);real?.removeEventListener(...args)}}
 Object.defineProperty(window,'visualViewport',{configurable:true,get:()=>visual})
 window.__keyboard=value=>{height=value;events.dispatchEvent(new Event('resize'))}
}
// A phone (touch) on a session's screen, or on `path`.
async function openSession({width, height, path='/sessions?agent=a1&session=s1', gates={}, touch=true}) {
 const opened = await open({width, height, touch, gates, terminalStatus:active, terminalMachines:tmachines, routes:{
  '/api/v2/machines/health': () => health(),
  '/api/v2/terminal/sessions': {sessions:fsessions},
  '/api/v2/folder-projects': {projects:fprojects,savedWaiting:0},
  '/api/v2/terminal/commands': {commands:[]},
  '/api/v2/terminal/worktrees/status': {path:'',branch:'',changed:0,unpushed:0,paths:[],unreferenced:0,hidden:0,nested:false,incomplete:false},
 }})
 await opened.page.addInitScript(keyboardHook)
 await opened.page.route('**/api/v2/terminal/sessions/*/attachments', route => route.fulfill({json:{ticket:'phone-layout-ticket0001'}}))
 // `sockets.refuse` makes the machine unreachable: a new socket closes at once, so the pane stays reconnecting.
 const sockets = opened.sockets = []
 await opened.context.routeWebSocket('**/api/v2/terminal/socket', socket => { if (sockets.refuse) return socket.close(); sockets.push(socket); socket.onMessage(message => { if (typeof message === 'string' && JSON.parse(message).ticket) { socket.send('{"type":"ready"}'); socket.send(Buffer.from('ready> ')) } }) })
 await opened.page.goto(`${base}${path}`)
 if (path.includes('session=')) await expect(opened.page.locator('.pane')).toHaveAttribute('data-connection-state','live')
 return opened
}
// The rows once the fit has settled: two reads 250 ms apart agree.
async function settledRows(page) {
 let last = -1
 for (let i = 0; i < 20; i++) { const now = await visibleRows(page); if (now === last) return now; last = now; await page.waitForTimeout(250) }
 return last
}
// Whole rows the terminal's screen shows: its height over the rendered row height.
const visibleRows = page => page.evaluate(() => { const screen = document.querySelector('.screen'), rows = document.querySelectorAll('.xterm-rows>div').length, grid = document.querySelector('.xterm-screen').getBoundingClientRect().height; return Math.floor(screen.clientHeight / (grid / rows) + 0.01) })

try {
 // The session screen on a phone (PR H): the mock-up's slim header (back, title, project · machine, the state) and, with the
 // keyboard up for the terminal, the site chrome (top bar and tab bar) steps aside by the same usable-height rule
 // (keyboardChrome with the 'session' focus); the terminal's field stays inside the visual viewport, above the keyboard.
 if (run('session with keyboard open')) {
  for (const width of [320,390]) {
   const height = 844, keyboard = Math.round(height * .55)
   const {context,page,errors} = await openSession({width,height})
   const header = page.locator('.session-screen .head')
   await expect(header).toBeVisible()
   await expect(header.getByRole('link',{name:'Back to sessions'})).toHaveAttribute('href','/sessions')
   // One way back: the toolbar's arrow gives way to the header's.
   await expect(page.getByRole('link',{name:'Back to sessions'})).toHaveCount(1)
   await expect(header.locator('.where-phone')).toHaveText('Running · reet · studio')
   await expect(header.locator('.pill')).toContainText('Running')
   for (const target of await header.locator('a, button').all()) if (await target.isVisible()) {
    const b = await target.boundingBox()
    expect(Math.min(b.width, b.height), `${width}px header target`).toBeGreaterThanOrEqual(44)
   }
   await expect(page.locator('.site-header')).toBeVisible()
   await expect.poll(() => page.evaluate(() => {
    const launcher = document.querySelector('.gaffer-launcher')?.getBoundingClientRect()
    const docks = [...document.querySelectorAll('[data-floating-clearance]')].map(n => n.getBoundingClientRect()).filter(r => r.width && r.height)
    return !!launcher && docks.every(d => launcher.bottom <= d.top - 10 || launcher.top >= d.bottom + 10 || launcher.left >= d.right + 10 || launcher.right <= d.left - 10)
   })).toBe(true)
   await page.getByRole('button',{name:'Focus terminal',exact:true}).click()
   const field = page.locator('.xterm-helper-textarea')
   await expect(field).toBeFocused()
   await page.evaluate(k => window.__keyboard(k), keyboard)
   // The top bar and the tab bar step aside; the slim header stays, as drawn.
   await expect(page.locator('.site-header')).toBeHidden()
   await expect(page.getByRole('navigation',{name:'Main navigation'})).toBeHidden()
   await expect(page.locator('html')).toHaveAttribute('data-chrome-aside','')
   await expect(page.locator('.gaffer-launcher')).toHaveCount(0)
   await expect(page.locator('html')).toHaveAttribute('data-gaffer-editing','')
   await expect(header).toBeVisible()
   // The layout settles (the keyboard animates in): the pane's foot comes to rest at the keyboard.
   const paneFoot = async () => { const b = await page.locator('.pane').boundingBox(); return Math.round(b.y + b.height) }
   await expect.poll(paneFoot, `${width}px: the pane ends at the keyboard`).toBeLessThanOrEqual(keyboard + 1)
   await expect.poll(paneFoot, `${width}px: and uses the room down to it`).toBeGreaterThanOrEqual(keyboard - 10)
   const pane = await page.locator('.pane').boundingBox(), caret = await field.boundingBox(), head = await header.boundingBox()
   expect(head.y, `${width}px: the slim header starts at the top`).toBeLessThanOrEqual(12)
   expect(pane.y + pane.height, `${width}px: the pane ends above the keyboard`).toBeLessThanOrEqual(keyboard + 1)
   expect(pane.y + pane.height, `${width}px: and uses the room down to it`).toBeGreaterThanOrEqual(keyboard - 10)
   // The slim header staying costs at most its height over the pane header's (the pane header steps aside instead): the rows
   // are compared, in this browser and with its fonts, with the layout before PR H (slim header hidden, pane header shown),
   // each read once the terminal's fit has settled. (24 and 24 at 390 × 844 with DejaVu Sans Mono; the CI runner's fallback
   // monospace font has taller rows, so a fixed count does not hold there.)
   const rows = await settledRows(page)
   const head44 = (await header.boundingBox()).height
   await page.evaluate(() => { const style = document.createElement('style'); style.id = 'pre-h'; style.textContent = '.session-screen.keyboard .head{display:none!important}.session-screen.keyboard .stage .pane>header{display:flex!important}'; document.head.append(style) })
   const before = await settledRows(page)
   const paneHead = await page.locator('.pane>header').evaluate(e => e.getBoundingClientRect().height)
   // The injected layout really is the one before PR H: the slim header gone and the pane's header shown (a renamed class
   // would leave both as they are and make the comparison empty).
   await expect(header).toBeHidden()
   expect(paneHead, `${width}px: the pane header shows in the layout before PR H`).toBeGreaterThan(0)
   const rowHeight = await page.evaluate(() => { const g = document.querySelector('.xterm-screen').getBoundingClientRect().height; return g / document.querySelectorAll('.xterm-rows>div').length })
   await page.evaluate(() => document.getElementById('pre-h').remove())
   expect(await settledRows(page), `${width}px: the layout comes back`).toBe(rows)
   const allowed = Math.max(0, Math.ceil((head44 - paneHead) / rowHeight))
   console.log(`${width}px keyboard-open rows: ${rows} (before PR H ${before}; header ${Math.round(head44)} vs pane header ${Math.round(paneHead)} px, ${rowHeight.toFixed(1)} px rows)`)
   expect(rows, `${width}px: keyboard-open rows against the layout before PR H`).toBeGreaterThanOrEqual(before - allowed)
   // And it is no better than the layout before PR H by more than the same delta: the two layouts differ only by the headers.
   expect(before, `${width}px: rows before PR H against now`).toBeLessThanOrEqual(rows + allowed)
   expect(caret.y, `${width}px: the field is inside the visual viewport`).toBeGreaterThanOrEqual(0)
   expect(caret.y + caret.height, `${width}px: the field is above the keyboard`).toBeLessThanOrEqual(keyboard)
   expect(await page.evaluate(() => [document.documentElement.scrollWidth <= innerWidth, innerWidth]), `${width}px: no sideways scroll or zoom`).toEqual([true, width])
   if (process.env.REET_UI_SCREENSHOTS) await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/session-keyboard-${width}.png`})
   // REET_AXE=<axe.min.js> (outside the repository) checks the keyboard-up layout too.
   if (process.env.REET_AXE) {
    await page.addScriptTag({path:process.env.REET_AXE})
    const r = await page.evaluate(() => window.axe.run(document, {runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21a','wcag21aa','wcag22aa']}}))
    console.log(`axe ${width} keyboard up: ${r.violations.length} violations ${JSON.stringify(r.violations.map(v => [v.id, v.nodes.map(n => n.target.join(' '))]))}, ${r.incomplete.length} incomplete ${JSON.stringify(r.incomplete.map(v => [v.id, v.nodes.length]))}`)
   }
   // The keyboard goes: the chrome comes back.
   await page.evaluate(() => window.__keyboard(null))
   await expect(page.locator('.site-header')).toBeVisible()
   await expect(page.locator('html')).not.toHaveAttribute('data-chrome-aside','')
   await expect(page.locator('html')).not.toHaveAttribute('data-gaffer-editing','')
   await expect(page.getByRole('button',{name:'Ask Gaffer',exact:true})).toBeVisible()
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // A phone held sideways (844 × 390): the Sessions screen and the session screen fit without sideways scroll; the session
 // screen keeps a compact controls header and a terminal that fills its remaining rows, and with the
 // keyboard up the top bar steps aside too.
 if (run('sideways 844 × 390')) {
  const width = 844, height = 390
  const {context,page,errors} = await openSession({width,height,path:'/sessions?view=list'})
  await expect(page.locator('main .session-row')).toHaveCount(3)
  await expect(page.getByRole('navigation',{name:'Main navigation'})).toBeVisible()
  await expect(page.locator('main aside.rail')).toBeVisible()
  expect(await page.evaluate(() => [document.documentElement.scrollWidth <= innerWidth, innerWidth]), 'Sessions sideways').toEqual([true, width])
  await page.goto(`${base}/sessions?agent=a1&session=s1`)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
  await expect(page.locator('.session-screen .head')).toBeVisible()
  await expect(page.getByRole('navigation',{name:'Main navigation'})).toHaveCount(0)
  // Rows, never an absolute count (CI's fallback monospace font has taller rows): the terminal fills its screen, and it has
  // a bounded row cost for its visible controls, measured in this browser once each fit has settled.
  const rows = await settledRows(page)
  // The terminal's own grid (the rows xterm draws) against the room for it: the screen's height over one drawn row's height,
  // each measured on its own, within a row.
  const grid = await page.evaluate(() => { const lines = document.querySelectorAll('.xterm-rows>div'); return {rows:lines.length, capacity:Math.floor(document.querySelector('.screen').clientHeight / lines[0].getBoundingClientRect().height + 0.01)} })
  expect(Math.abs(grid.rows - grid.capacity), `sideways: the terminal fills its screen (${grid.rows} rows for room for ${grid.capacity})`).toBeLessThanOrEqual(1)
  const headerHeight = (await page.locator('.session-screen .head').boundingBox()).height
  await page.evaluate(() => { const style = document.createElement('style'); style.id = 'without-head'; style.textContent = '.session-screen .head{display:none!important}'; document.head.append(style) })
  await expect(page.locator('.session-screen .head')).toBeHidden()
  const withoutHead = await settledRows(page)
  await page.evaluate(() => document.getElementById('without-head').remove())
  expect(await settledRows(page), 'sideways: the rows come back').toBe(rows)
  console.log(`sideways rows: ${rows} (${withoutHead} without the ${headerHeight}px controls header)`)
  expect(headerHeight, 'sideways: compact controls header').toBeLessThanOrEqual(52)
  expect(rows, 'sideways: the controls header fits within its row budget').toBeGreaterThanOrEqual(withoutHead - Math.ceil(headerHeight / (await page.locator('.xterm-rows>div').first().boundingBox()).height) - 1)
  expect(await page.evaluate(() => [document.documentElement.scrollWidth <= innerWidth, innerWidth]), 'session sideways').toEqual([true, width])
  const top = Math.round(height * .44)
  await page.locator('.xterm-helper-textarea').focus()
  await page.evaluate(k => window.__keyboard(k), top)
  await expect(page.locator('.site-header')).toBeHidden()
  await expect(page.locator('html')).toHaveAttribute('data-chrome-aside','')
  await expect.poll(async () => { const b = await page.locator('.pane').boundingBox(); return Math.round(b.y + b.height) }, 'sideways: the pane ends above the keyboard').toBeLessThanOrEqual(top + 1)
  if (process.env.REET_UI_SCREENSHOTS) await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/session-sideways-keyboard.png`})
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  expect(errors).toEqual([])
  await context.close()
 }

 // The session panel no longer opens a card over the list: the row's native tooltip carries its project, branch and
 // agent/model instead, so nothing covers the neighbouring rows on hover or keyboard focus.
 if (run('session row details, no hover card')) {
  const touched = await openSession({width:390,height:844})
  await touched.page.locator('.terminal-toolbar').getByRole('button',{name:'Show sessions',exact:true}).click()
  const touchRow = touched.page.locator('aside#terminal-sessions').getByRole('button',{name:/^Refactor the store layer on studio/})
  await touchRow.focus()
  await touched.page.waitForTimeout(300)
  await expect(touched.page.locator('aside#terminal-sessions .session-card')).toHaveCount(0)
  expect(touched.errors).toEqual([])
  await touched.context.close()
  const {context,page,errors} = await openSession({width:390,height:844,touch:false})
  await page.locator('.terminal-toolbar').getByRole('button',{name:'Show sessions',exact:true}).click()
  const row = page.locator('aside#terminal-sessions').getByRole('button',{name:/^Refactor the store layer on studio/})
  await row.focus()
  await expect(page.locator('aside#terminal-sessions .session-card')).toHaveCount(0)
  const title = await row.getAttribute('title')
  expect(title).toContain('reet · studio · running')
  expect(title).toContain('Claude Code · sonnet')
  expect(title).toContain('reet/reet-a1b2c3d4e5f60718')
  expect(errors).toEqual([])
  await context.close()
 }

 // The phone rail on Sessions (moved from under In flight on Home): the full rail with its menu, Select and state words, under
 // the session groups as the mock-up's "Projects · N" with Add a project; phone Home has no rail any more.
 if (run('phone rail on Sessions')) {
  // The heading counts the projects only once they have been read: never a false 0 while reading.
  let release
  const gate = new Promise(r => { release = r })
  const {context,page,errors} = await openSession({width:390,height:844,path:'/sessions?view=list',gates:{'/api/v2/folder-projects':gate}})
  const rail = page.locator('main aside.rail')
  await expect(rail).toBeVisible()
  await expect(rail.getByRole('heading',{level:2}).first()).toHaveText('Projects')
  await expect(rail.getByText('Reading your projects…')).toBeVisible()
  release()
  await expect(rail.getByRole('heading',{name:'Projects · 3'})).toBeVisible()
  const add = rail.getByRole('button',{name:'Add a project'})
  await expect(add).toHaveText('Add a project')
  expect((await add.boundingBox()).height).toBeGreaterThanOrEqual(44)
  // Below the sessions, as drawn.
  expect((await rail.boundingBox()).y).toBeGreaterThan((await page.locator('main .session-row').last().boundingBox()).y)
  // Each card says its state in words.
  await expect(rail.getByRole('button',{name:'reet, Green, studio, main, 1 running, 1 worktree in use',exact:true})).toBeVisible()
  await expect(rail.getByRole('button',{name:'site, Blue, server, main, 1 running',exact:true})).toBeVisible()
  // The notes card's words for a project whose machine is not reporting are railState's (unchanged here, a ledger item for
  // the owner); this test only checks that the card names its project and machine.
  await expect(rail.getByRole('button',{name:/^notes, desk, /})).toBeVisible()
  for (const target of await rail.locator('button').all()) if (await target.isVisible()) expect((await target.boundingBox()).height).toBeGreaterThanOrEqual(44)
  // The card's menu.
  await rail.getByRole('button',{name:'More for reet',exact:true}).click()
  const menu = page.getByRole('menu',{name:'reet'})
  for (const item of ['New session here','Edit','Worktrees','Move up','Move down','Remove from reet']) await expect(menu.getByRole('menuitem',{name:item})).toBeVisible()
  await page.keyboard.press('Escape')
  // Select (the heading's menu, or a long press on touch), then the chosen projects go to Home's launch bar in the address (ids only).
  await rail.getByRole('button',{name:'Projects menu'}).click()
  await page.getByRole('menuitem',{name:'Select projects'}).click()
  await rail.getByRole('checkbox',{name:/^reet, /}).click()
  await expect(rail.getByRole('link',{name:'Start in these on Home'})).toHaveCount(0)
  await rail.getByRole('checkbox',{name:/^site, /}).click()
  await expect(rail.getByRole('link',{name:'Start in these on Home'})).toHaveAttribute('href','/?projects=p1,p2')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  // A card narrows Home's board to that project; Home on a phone shows no rail.
  await rail.getByRole('button',{name:'Done selecting'}).click()
  await rail.getByRole('button',{name:/^site, /}).click()
  await expect(page).toHaveURL(`${base}/?project=p2`)
  await expect(page.locator('.scope')).toContainText('site')
  await expect(page.locator('main aside.rail')).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
 }
 // With the keyboard up the pane's header steps aside, but not while the connection is down: its Retry now (or Reconnect,
 // Continue here) stays reachable above the keyboard, and the slim header's pill says the connection's state, not Running.
 if (run('connection lost with the keyboard up')) {
  const height = 844, keyboard = Math.round(height * .55)
  const {context,page,errors,sockets} = await openSession({width:390,height})
  const header = page.locator('.session-screen .head')
  await page.getByRole('button',{name:'Focus terminal',exact:true}).click()
  await page.evaluate(k => window.__keyboard(k), keyboard)
  await expect(page.locator('.pane>header')).toBeHidden()
  await expect(header.locator('.pill')).toContainText('Running')
  sockets.refuse = true
  await sockets.at(-1).close()
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','reconnecting')
  await expect(header.locator('.pill')).not.toContainText('Running')
  await expect(header.locator('.pill')).toContainText('Reconnecting')
  const retry = page.getByRole('button',{name:'Retry now',exact:true})
  await expect(retry).toBeVisible()
  await expect.poll(async () => { const b = await retry.boundingBox(); return b && b.y >= 0 && b.y + b.height <= keyboard }, 'Retry now above the keyboard').toBe(true)
  // The machine answers again: Retry now reconnects, and the header steps aside once more.
  sockets.refuse = false
  await retry.click()
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live',{timeout:10000})
  await expect(header.locator('.pill')).toContainText('Running')
  expect(errors).toEqual([])
  await context.close()
 }

 // A machine's card on the Machines page (where Control's machine cards went, R4): every control on it is a finger-sized
 // target on a touch screen (Control's cards were checked the same way before it was folded in).
 if (run('machine cards on touch')) {
  for (const width of [390, 834]) {
   const {context,page,errors} = await open({width, height:width === 390 ? 844 : 1112, touch:true, terminalStatus:active,
    terminalMachines:[terminalMachine('a1','dev-box',true)], inventory:machineWith('dev-box',[]),
    sync:{...machineWith('dev-box',[]), agents:[{id:'a1',host:'dev-box',version:'1',lastSeen:Date.now(),paused:false,autoUpdate:false}], targets:[], jobs:[], runs:[], updateJobs:[]}})
   await page.goto(`${base}/machines`)
   const card = page.locator('article.machine').filter({has:page.getByRole('heading',{name:'dev-box',exact:true})})
   await expect(card.getByRole('button',{name:'Start an agent'})).toBeVisible()
   const small = await card.evaluate(a => [...a.querySelectorAll('a.btn, button, summary, select')].filter(e => e.getClientRects().length && e.checkVisibility({visibilityProperty:true}))
    .map(e => [(e.getAttribute('aria-label') || e.textContent).trim().slice(0, 30), e.getBoundingClientRect()]).filter(([, r]) => Math.round(Math.min(r.width, r.height)) < 44).map(([n, r]) => `${n} ${Math.round(r.width)}×${Math.round(r.height)}`))
   expect(small, `${width}px: card controls under 44 px`).toEqual([])
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // The CI share of the H4 matrix (the full one is web/tests/matrix/agents-home.matrix.mjs, run locally): on phones, in the
 // dark theme with reduced motion, the Sessions screen and the session screen fit the width, the terminal's chrome (the
 // workspace toolbar, the pane's header, toolbar, keys and footer) is at least 40 × 40 px (docs/terminal-workspace.md,
 // Phones) and everything else on the screen at least 44 px; with reduced motion the terminal's cursor does not blink.
 if (run('phone matrix')) {
  for (const [width, height] of [[412,915],[360,800],[320,700],[844,390]]) {
   const {context,page,errors} = await openSession({width,height,path:'/sessions?view=list'})
   await page.emulateMedia({reducedMotion:'reduce', colorScheme:'dark'})
   const small = (need, scope) => page.evaluate(([need, scope]) => [...document.querySelectorAll(scope)].flatMap(root => [...root.querySelectorAll('a[href], button, select, summary, [role=button]')])
    .filter(el => { const r = el.getBoundingClientRect(); return r.width > 0 && r.bottom > 0 && el.checkVisibility({visibilityProperty:true}) && !el.closest('.xterm') && (el.tagName !== 'A' || !el.closest('p')) })
    .filter(el => { const r = el.getBoundingClientRect(); return Math.round(Math.min(r.width, r.height)) < need })
    .map(el => `${(el.getAttribute('aria-label') || el.textContent).trim().slice(0, 30)} ${Math.round(el.getBoundingClientRect().width)}×${Math.round(el.getBoundingClientRect().height)}`), [need, scope])
   const toolbarCut = () => page.evaluate(() => [...document.querySelectorAll('.workspace-toolbar a[href], .workspace-toolbar button')].filter(el => el.checkVisibility({visibilityProperty:true})).flatMap(el => { const r = el.getBoundingClientRect(); return r.left < -0.5 || r.right > innerWidth + 0.5 ? [`${(el.getAttribute('aria-label') || el.textContent).trim().slice(0, 30)} ${Math.round(r.left)}..${Math.round(r.right)}`] : [] }))
   await expect(page.locator('main .session-row')).toHaveCount(3)
   expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${width}: Sessions fits`).toBe(true)
   expect(await toolbarCut(), `${width}: Sessions toolbar controls inside the screen`).toEqual([])
   expect(await small(44, 'main'), `${width}: Sessions targets`).toEqual([])
   await page.goto(`${base}/sessions?agent=a1&session=s1`)
   await expect(page.locator('.pane')).toHaveAttribute('data-connection-state','live')
   expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${width}: session screen fits`).toBe(true)
   expect(await toolbarCut(), `${width}: session toolbar controls inside the screen`).toEqual([])
   expect(await small(40, '.workspace-toolbar, .pane'), `${width}: terminal chrome`).toEqual([])
   expect(await small(44, '.session-screen .head'), `${width}: slim header`).toEqual([])
   expect(await page.evaluate(() => document.getAnimations().filter(a => a.playState === 'running').map(a => a.animationName)), `${width}: nothing blinks with reduced motion`).toEqual([])
   expect(errors).toEqual([])
   await context.close()
  }
 }
 // On a phone the sessions panel is a drawer over the terminal: choosing a session in it opens that session and closes the
 // drawer (the spec's "drawer and sheet close on selection").
 if (run('drawer closes on selection')) {
  const {context,page,errors} = await openSession({width:390,height:844})
  const drawer = page.locator('aside#terminal-sessions.session-sidebar')
  await expect(drawer).toHaveCount(0)
  await page.locator('.terminal-toolbar').getByRole('button',{name:'Show sessions',exact:true}).click()
  await expect(drawer).toBeVisible()
  await drawer.getByRole('button',{name:/^Speed up the runner pool on server/}).click()
  await expect(drawer).toHaveCount(0)
  await expect(page.locator('.session-screen h2')).toHaveText('Speed up the runner pool')
  expect(errors).toEqual([])
  await context.close()
 }
 console.log('Sessions on a phone: the session screen with the keyboard open at 320 and 390 px, sideways 844 × 390, the phone rail on Sessions, the phone matrix, and the drawer closing on selection.')
} finally {await browser.close()}

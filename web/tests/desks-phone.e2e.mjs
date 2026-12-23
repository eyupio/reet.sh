// A desk on a phone: one pane at a time with the pane names as chips under a tab bar that scrolls, no splits, presets or
// Type in all panes, the saved tree left as it was, and every target at least 44 px. Synthetic API answers and a fake
// terminal socket; nothing is started or ended on a machine.
// Run against `npm --prefix web run preview -- --host 127.0.0.1 --port 4173` after `npm --prefix web run build`.
// REET_UI_SCREENSHOTS=<dir> also saves a split tab on a 390 px phone in the dark theme.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const errors = []

const now = Date.now(), agent = 'connector-studio00000001'
const machines = [{ agentId: agent, host: 'studio', ready: true, serverEnabled: true, capabilities: { osUser: 'dev', terminalEnabled: true, terminalControl: true, readiness: 'ready', browse: true } }]
const running = (id, title) => ({ id, agentId: agent, title, state: 'running', createdAt: now, updatedAt: now, exitCode: null, dir: '/home/dev/PROD_reet' })
const leaf = id => ({ pane: id })
const paneOf = (id, name, session, colour = '') => ({ id, name, colour, host: agent, session, kind: 'shell', dir: '/home/dev/PROD_reet', dirAt: 0, start: '' })
// A 2 + 1 tab (alpha and beta side by side over gamma), a lost shell, and enough other tabs that the tab bar scrolls.
const twoPlusOne = { split: 'down', ratio: 0.62, a: { split: 'right', ratio: 0.4, a: leaf('pane-a'), b: leaf('pane-b') }, b: leaf('pane-c') }
function deskDoc() {
  const tabs = [
    { id: 'tab-three', name: 'deploy', colour: 'red', root: twoPlusOne, zoomed: '', active: 'pane-a', panes: { 'pane-a': paneOf('pane-a', 'alpha', 'sess-a', 'red'), 'pane-b': paneOf('pane-b', 'beta', 'sess-b', 'blue'), 'pane-c': paneOf('pane-c', 'gamma', 'sess-c', 'green') } },
    { id: 'tab-lost', name: 'after reboot', colour: 'amber', root: { split: 'right', ratio: 0.5, a: leaf('pane-lost'), b: leaf('pane-l2') }, zoomed: 'pane-lost', active: 'pane-lost', panes: { 'pane-lost': paneOf('pane-lost', 'lost one', 'sess-lost'), 'pane-l2': paneOf('pane-l2', 'other', 'sess-l2') } },
    ...['logs', 'db migrations', 'workers', 'cache', 'search index', 'mail'].map((name, i) => ({ id: `tab-x${i}`, name, colour: '', root: leaf(`pane-x${i}`), zoomed: '', active: `pane-x${i}`, panes: { [`pane-x${i}`]: paneOf(`pane-x${i}`, name, '') } })),
  ]
  return { tabs, active: 'tab-three' }
}
let desk, patches, sessions, reopens, failSave
function reset() {
  desk = { id: 'desk-split', name: 'split desk', colour: 'violet', template: false, position: 0, version: 1, schema: 1, doc: deskDoc() }
  patches = []; reopens = []; failSave = false
  machines.splice(1)
  sessions = [running('sess-a', 'alpha'), running('sess-b', 'beta'), running('sess-c', 'gamma'), { ...running('sess-lost', 'lost one'), state: 'lost' }, running('sess-l2', 'other')]
}
reset()
const summary = d => ({ id: d.id, name: d.name, colour: d.colour, template: d.template, position: d.position, version: d.version, tabs: d.doc.tabs.length,
  panes: d.doc.tabs.reduce((n, t) => n + Object.keys(t.panes).length, 0), sessions: d.doc.tabs.flatMap(t => Object.values(t.panes).map(p => p.session)).filter(Boolean), hosts: [agent] })

const api = async route => {
  const request = route.request(), path = new URL(request.url()).pathname, method = request.method()
  let data = {}
  if (path === '/api/v2/auth/status') data = { mode: 'accounts', user: { id: 1, name: 'Desk tester', email: 'test@example.test', role: 'owner' } }
  else if (path === '/api/v2/profile') data = { profile: { theme: 'light', shelfView: 'list', cardsExpanded: false } }
  else if (path === '/api/skills') data = { skills: [], counts: { all: 0, liked: 0, active: 0, archived: 0 } }
  else if (path === '/api/environments') data = { environments: [], machines: [] }
  else if (path === '/api/tags') data = { tags: [] }
  else if (path === '/api/v2/lists') data = { lists: [], linkEnabled: false }
  else if (path === '/api/v2/sync') data = { environments: [], machines: [], targets: [], agents: [], jobs: [] }
  else if (path === '/api/v2/notifications/count') data = { unread: 0 }
  else if (path === '/api/version') data = { version: 'fixture', commit: 'fixture' }
  else if (path === '/api/v2/machines/health') data = { serverNow: Date.now(), machines: [], history: [] }
  else if (path === '/api/v2/terminal/machines') data = { machines }
  else if (path === '/api/v2/terminal/status') data = { available: true, configured: true, reason: '' }
  else if (path === '/api/v2/terminal/sessions' && method === 'GET') data = { sessions }
  else if (path.endsWith('/command-history')) data = { entries: [], sources: [], truncated: false, skipped: 0 }
  else if (path.endsWith('/attachments')) data = { ticket: `ticket-${path.split('/').at(-2)}` }
  else if (path === '/api/v2/desks' && method === 'GET') data = { desks: [summary(desk)] }
  else if (/^\/api\/v2\/terminal\/sessions\/[^/]+$/.test(path) && method === 'PATCH') {
    const id = decodeURIComponent(path.split('/').at(-1)), { title } = request.postDataJSON()
    sessions = sessions.map(s => s.id === id ? { ...s, title } : s)
    data = { ok: true }
  }
  else if (path === '/api/v2/terminal/commands') data = { commands: [{ id: 'c1', name: 'Tail the app log', command: 'tail -f app.log', description: '', version: 1, createdAt: 1, updatedAt: 1 }] }
  else if (path === '/api/v2/skills/new' && method === 'GET') data = { newOnMachines: [] }
  else if (/^\/api\/v2\/desks\/[^/]+\/panes\/[^/]+\/reopen$/.test(path) && method === 'POST') {
    const pid = decodeURIComponent(path.split('/')[6]), body = request.postDataJSON()
    reopens.push({ pane: pid, ...body })
    if (body.expect !== desk.version) return route.fulfill({ status: 409, json: { error: 'desk_stale', code: 'desk_stale', desk } })
    const created = running(`sess-re-${reopens.length}`, 'lost one')
    sessions = [created, ...sessions]
    desk = { ...desk, version: desk.version + 1, doc: { ...desk.doc, tabs: desk.doc.tabs.map(t => !t.panes[pid] ? t : { ...t, panes: { ...t.panes, [pid]: { ...t.panes[pid], session: created.id } } }) } }
    return route.fulfill({ json: { desk, session: created } })
  }
  else if (path === `/api/v2/desks/${desk.id}`) {
    if (method === 'GET') data = desk
    else if (method === 'PATCH') {
      const body = request.postDataJSON()
      patches.push(body)
      if (failSave) return route.fulfill({ status: 503, json: { error: "Save unavailable" } })
      if (body.expect !== desk.version) return route.fulfill({ status: 409, json: { error: 'desk_stale', code: 'desk_stale', desk } })
      desk = { ...desk, ...(body.doc ? { doc: body.doc } : {}), version: desk.version + 1 }
      data = desk
    }
  }
  else return route.fulfill({ status: 404, json: { error: `Unmocked ${path}` } })
  await route.fulfill({ json: data })
}
const socketStub = socket => {
  socket.onMessage(message => {
    if (typeof message !== 'string') return
    const data = JSON.parse(message)
    if (data.ticket) { socket.send('{"type":"ready"}'); socket.send(Buffer.from('\x1b[2J\x1b[Hdev@studio:~/PROD_reet$ ')) }
  })
}
async function phonePage(colorScheme = 'light') {
  const context = await browser.newContext({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true, colorScheme })
  const page = await context.newPage()
  page.on('pageerror', error => errors.push(error.message))
  await page.route('**/api/**', api)
  await page.routeWebSocket('**/api/v2/terminal/socket', socketStub)
  return { context, page }
}
const quiet = page => page.waitForTimeout(700)
/** The tree of each tab as saved: the splits, ratios and zoom, without which pane is focused. */
const trees = doc => doc.tabs.map(t => ({ id: t.id, root: t.root, zoomed: t.zoomed }))

let page, context
try {
  // ── a phone shows one pane and chips ──
  {
    reset()
    ;({ context, page } = await phonePage())
    await page.goto(`${base}/desks/desk-split`)
    await expect(page.getByRole('heading', { name: 'split desk', level: 1 })).toBeVisible()
    const chips = page.getByRole('group', { name: 'Panes on this tab' })
    await expect(chips.locator('.chip-name')).toHaveText(['alpha', 'beta', 'gamma'])
    await expect(chips.locator('.chip-host')).toHaveText(['studio', 'studio', 'studio'])
    await expect(chips.getByRole('button', { name: 'alpha' })).toHaveAttribute('aria-pressed', 'true')
    await expect(page.locator('.desk-pane:visible')).toHaveCount(1)
    // The pane fills the width, edge to edge.
    const box = await page.locator('.desk-pane[data-pane="pane-a"]').boundingBox()
    expect(box.width).toBeGreaterThanOrEqual(388)
    await chips.getByRole('button', { name: 'gamma' }).tap()
    await expect(page.locator('.desk-pane[data-pane="pane-c"]')).toBeVisible()
    await expect(page.locator('.desk-pane[data-pane="pane-a"]')).toBeHidden()
    await expect(chips.getByRole('button', { name: 'gamma' })).toHaveAttribute('aria-pressed', 'true')
    // Nothing that splits, lays out or types into every pane.
    for (const name of ['Layout', 'Type in all panes', 'Split right', 'Split down', 'Zoom']) await expect(page.getByRole('button', { name, exact: true })).toHaveCount(0)
    await expect(page.getByRole('separator')).toHaveCount(0)
    await page.getByRole('button', { name: 'More actions' }).tap()
    for (const name of ['Split on another machine…', 'Theatre view']) await expect(page.getByRole('menuitem', { name })).toHaveCount(0)
    await expect(page.getByRole('menuitemcheckbox', { name: 'Type in all panes' })).toHaveCount(0)
    await page.getByRole('menuitem', { name: 'Pane actions…' }).tap()
    const menu = page.getByRole('menu', { name: 'Actions for gamma' })
    await expect(menu.getByRole('menuitem', { name: 'Rename' })).toBeVisible()
    for (const name of ['Split right', 'Split down', 'Zoom', 'Swap with…', 'Move to tab…']) await expect(menu.getByRole('menuitem', { name })).toHaveCount(0)
    await page.keyboard.press('Escape')
    // The tab bar scrolls sideways; the page itself never does.
    const bar = page.locator('.bar .tabs')
    expect(await bar.evaluate(el => el.scrollWidth > el.clientWidth && getComputedStyle(el).overflowX === 'auto')).toBe(true)
    // A sideways touch drag pans the strip and leaves the tab and the order alone; a tap still selects.
    const activeId = () => bar.locator('[role="tab"][aria-selected="true"]').getAttribute('id')
    const order = () => bar.getByRole('tab').evaluateAll(els => els.map(el => el.querySelector('.name')?.textContent))
    const shown = await activeId(), before = await order()
    expect(await bar.getByRole('tab').first().evaluate(el => getComputedStyle(el).touchAction)).toBe('pan-x pan-y')
    const from = await bar.getByRole('tab', { name: 'after reboot', exact: true }).boundingBox()
    const touch = await context.newCDPSession(page)
    const x = from.x + from.width / 2, y = from.y + from.height / 2
    await touch.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y, id: 1 }] })
    for (let step = 1; step <= 8; step++) await touch.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x: x - step * 20, y, id: 1 }] })
    await touch.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    await expect.poll(() => bar.evaluate(el => el.scrollLeft)).toBeGreaterThan(0)
    expect(await activeId()).toBe(shown)
    expect(await order()).toEqual(before)
    await bar.getByRole('tab', { name: 'mail', exact: true }).tap()
    await expect(bar.getByRole('tab', { name: 'mail', exact: true })).toHaveAttribute('aria-selected', 'true')
    // A tab of one pane has no chips.
    await expect(chips).toHaveCount(0)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await context.close()
    console.log('ok - a phone shows one pane and chips')
  }

  // ── the drawer: the way out, the readings, machines, sessions and commands ──
  {
    reset()
    ;({ context, page } = await phonePage())
    sessions.push({ ...running('sess-pay', 'Make payment retries safe'), tool: 'claude', attention: 'waiting', pendingPermission: { permissionId: 'p1' } })
    await page.goto(`${base}/desks/desk-split`)
    const open = page.getByRole('button', { name: 'Side panel' }), panel = page.getByRole('complementary', { name: 'Machines, sessions and commands' })
    await expect(page.locator('.desk-pane:visible .xterm-screen')).toBeVisible()
    await expect(panel).toHaveCount(0)
    await open.tap()
    await expect(panel).toBeVisible()
    // It holds the focus, and the desk behind it cannot be reached.
    expect(await page.evaluate(() => !!document.activeElement?.closest('#desk-panel'))).toBe(true)
    await expect(panel.getByRole('navigation', { name: 'Pages' }).getByRole('link')).toHaveText(['Home', 'Sessions', 'Factory', 'Desks', 'Machines'])
    await expect(panel.getByRole('region', { name: /^Terminal target and resources for studio/ })).toBeVisible()
    await expect(panel.getByRole('button', { name: /Make payment retries safe/ })).toContainText('Needs you')
    // A finger cannot hover, so the row's own buttons are there; splitting is not.
    await expect(panel.getByRole('button', { name: 'More for studio' })).toBeVisible()
    await expect(panel.getByRole('button', { name: /^Split with a shell/ })).toHaveCount(0)
    for (const target of await panel.locator('a, button').all()) expect((await target.boundingBox()).height, await target.textContent()).toBeGreaterThanOrEqual(44)
    expect(await panel.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
    if (shots) for (const theme of ['light', 'dark']) { await page.evaluate(t => { document.documentElement.dataset.theme = t }, theme); await page.waitForTimeout(400); await page.screenshot({ path: `${shots}/desk-drawer-phone-${theme}.png` }) }
    await page.keyboard.press('Escape')
    await expect(panel).toHaveCount(0)
    await expect(open).toBeFocused()
    // A press beside it closes it too, and a page in it leads away.
    await open.tap()
    await page.touchscreen.tap(380, 500)
    await expect(panel).toHaveCount(0)
    await open.tap()
    await panel.getByRole('button', { name: /Make payment retries safe/ }).tap()
    await expect(panel).toHaveCount(0)
    await expect(page.locator('.bar').getByRole('tab', { name: /Make payment retries safe/ })).toHaveAttribute('aria-selected', 'true')
    await open.tap()
    await panel.getByRole('button', { name: 'All desks' }).tap()
    await expect(page).toHaveURL(/\/desks$/)
    await context.close()
    console.log('ok - the drawer on a phone has the way out, machines, sessions and commands')
  }

  // ── the terminal gets the height of a phone ──
  {
    reset()
    ;({ context, page } = await phonePage())
    await page.setViewportSize({ width: 390, height: 844 })
    sessions = sessions.map(s => s.id === 'sess-b' ? { ...s, tool: 'claude', attention: 'waiting', pendingPermission: { permissionId: 'p1' } } : s)
    await page.goto(`${base}/desks/desk-split`)
    const text = page.locator('.desk-pane[data-pane="pane-a"] .xterm-screen')
    await expect(text).toBeVisible()
    await expect.poll(() => text.evaluate(el => Math.round(el.getBoundingClientRect().top)), 'terminal text starts at').toBeLessThanOrEqual(160)
    // One row: the panel, the name, Search, Saved commands and the rest behind More actions. The site's bar is away.
    await expect(page.locator('.site-header')).toBeHidden()
    const bar = page.getByRole('toolbar', { name: 'Terminal tools for alpha' })
    await expect(bar.getByRole('button')).toHaveCount(3)
    for (const name of ['Search', 'Saved commands', 'More actions']) {
      const box = await bar.getByRole('button', { name, exact: true }).boundingBox()
      expect(box.height, name).toBeGreaterThanOrEqual(44)
      expect(box.width, name).toBeGreaterThanOrEqual(44)
    }
    // No header on the pane: what needs the person is on its chip.
    await expect(page.locator('.desk-pane:visible .ph')).toHaveCount(0)
    await expect(page.getByRole('group', { name: 'Panes on this tab' }).getByRole('button', { name: 'beta' })).toContainText('Waiting')
    // More actions holds the rest, each at least 44 px, and leads to the pane's own menu.
    await bar.getByRole('button', { name: 'More actions' }).tap()
    const menu = page.getByRole('menu', { name: 'More actions' })
    for (const name of ['Compose', 'Recent history', 'Paste', 'Appearance', 'Rename', 'Delete']) expect((await menu.getByRole('menuitem', { name, exact: true }).boundingBox()).height, name).toBeGreaterThanOrEqual(44)
    await expect(menu.getByRole('menuitemcheckbox', { name: 'Earlier output' })).toBeVisible()
    await menu.getByRole('menuitem', { name: 'Pane actions…' }).tap()
    const own = page.getByRole('menu', { name: 'Actions for alpha' })
    await own.getByRole('menuitem', { name: 'Rename' }).tap()
    // Renaming shows the pane's header for as long as it takes.
    const field = page.getByRole('textbox', { name: 'Pane name' })
    await expect(field).toBeFocused()
    await field.fill('api server')
    await field.press('Enter')
    await expect(page.locator('.desk-pane:visible .ph')).toHaveCount(0)
    await expect(page.getByRole('group', { name: 'Panes on this tab' }).getByRole('button', { name: 'api server' })).toBeVisible()
    if (shots) for (const theme of ['light', 'dark']) { await page.evaluate(t => { document.documentElement.dataset.theme = t }, theme); await page.waitForTimeout(400); await page.screenshot({ path: `${shots}/desk-row-phone-${theme}.png` }) }
    // A tab of one pane has no chips, so its header is what says it is waiting.
    desk.doc.tabs[0] = { ...desk.doc.tabs[0], root: leaf('pane-b'), active: 'pane-b', panes: { 'pane-b': paneOf('pane-b', 'beta', 'sess-b') } }
    await page.evaluate(() => sessionStorage.clear())
    await page.goto(`${base}/desks/desk-split`)
    await expect(page.locator('.desk-pane:visible .ph .word')).toContainText('Waiting')
    await context.close()
    console.log('ok - on a phone the terminal starts high and one row holds the tools')
  }

  // ── the saved tree is unchanged after a phone visit ──
  {
    reset()
    const before = trees(desk.doc)
    ;({ context, page } = await phonePage())
    await page.goto(`${base}/desks/desk-split`)
    const chips = page.getByRole('group', { name: 'Panes on this tab' })
    for (const name of ['beta', 'gamma', 'alpha']) await chips.getByRole('button', { name }).tap()
    // A zoomed tab shows its panes one at a time too, and keeps its zoom.
    await page.getByRole('tab', { name: 'after reboot', exact: true }).tap()
    await expect(chips.locator('.chip-name')).toHaveText(['lost one · Lost', 'other'])
    await chips.getByRole('button', { name: 'other' }).tap()
    await expect(page.locator('.desk-pane[data-pane="pane-l2"]')).toBeVisible()
    // A lost shell is reopened from its card, on the phone as anywhere.
    await chips.getByRole('button', { name: 'lost one' }).tap()
    await page.locator('.desk-pane[data-pane="pane-lost"]').getByRole('button', { name: 'Reopen in ~/PROD_reet' }).tap()
    await expect(page.locator('.desk-pane[data-pane="pane-lost"]')).toHaveAttribute('data-state', 'live')
    await quiet(page)
    await page.reload()
    await expect(page.getByRole('heading', { name: 'split desk', level: 1 })).toBeVisible()
    await quiet(page)
    expect(patches.length).toBeGreaterThan(0)
    for (const p of patches) expect(trees(p.doc)).toEqual(before)
    expect(trees(desk.doc)).toEqual(before)
    expect(reopens).toHaveLength(1)
    await context.close()
    console.log('ok - the saved tree is unchanged after a phone visit')
  }

  // ── targets are at least 44 px ──
  {
    reset()
    ;({ context, page } = await phonePage())
    await page.goto(`${base}/desks/desk-split`)
    const chips = page.getByRole('group', { name: 'Panes on this tab' })
    await expect(chips.getByRole('button', { name: 'alpha' })).toBeVisible()
    const height = async locator => (await locator.boundingBox()).height
    const targets = [
      ['side panel', page.getByRole('button', { name: 'Side panel' })],
      ['desk name', page.getByRole('button', { name: 'split desk, switch desk' })],
      ['more actions', page.getByRole('button', { name: 'More actions' })],
      ['tab', page.getByRole('tab', { name: 'deploy', exact: true })],
      ['tab menu', page.getByRole('button', { name: 'Actions for tab deploy' })],
      ['new tab', page.getByRole('button', { name: 'New tab' })],
      ['chip', chips.getByRole('button', { name: 'beta' })],
      ['search', page.getByRole('button', { name: 'Search', exact: true })],
      ['saved commands', page.getByRole('button', { name: 'Saved commands' })],
    ]
    for (const [what, locator] of targets) expect(await height(locator), what).toBeGreaterThanOrEqual(44)
    // The + menu, and a card's actions.
    await page.getByRole('button', { name: 'New tab' }).tap()
    for (const item of await page.getByRole('menu', { name: 'New tab' }).getByRole('menuitem').all()) expect(await height(item), 'new tab menu').toBeGreaterThanOrEqual(44)
    await page.keyboard.press('Escape')
    await page.getByRole('tab', { name: 'after reboot', exact: true }).tap()
    const card = page.locator('.desk-pane[data-pane="pane-lost"]')
    expect(await height(card.getByRole('button', { name: 'Reopen in ~/PROD_reet' })), 'reopen').toBeGreaterThanOrEqual(44)
    expect(await height(card.getByRole('button', { name: 'Close pane' })), 'close pane').toBeGreaterThanOrEqual(44)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await context.close()
    console.log('ok - targets are at least 44 px')
  }

  // A failed save remains visible at phone width, and All desks is first in the drawer.
  {
    reset()
    failSave = true
    ;({ context, page } = await phonePage())
    await page.goto(`${base}/desks/desk-split`)
    await page.getByRole('button', { name: 'Actions for tab deploy' }).tap()
    await page.getByRole('menuitem', { name: 'Rename' }).tap()
    const name = page.getByRole('textbox', { name: 'Tab name' })
    await name.fill('Staging')
    await name.press('Enter')
    await expect(page.getByText('Not saved yet', { exact: true }).filter({ visible: true })).toBeVisible()
    if (shots) { await mkdir(shots, { recursive: true }); await page.screenshot({ path: `${shots}/desk-phone-unsaved.png` }) }
    await page.getByRole('button', { name: 'Side panel' }).tap()
    await page.getByRole('button', { name: 'All desks' }).tap()
    await expect(page).toHaveURL(/\/desks$/)
    await context.close()
  }

  // ── a tablet keeps every control reachable ──
  {
    reset()
    context = await browser.newContext({ viewport: { width: 820, height: 1180 }, hasTouch: true })
    page = await context.newPage()
    page.on('pageerror', error => errors.push(error.message))
    await page.route('**/api/**', api)
    await page.routeWebSocket('**/api/v2/terminal/socket', socketStub)
    await page.goto(`${base}/desks/desk-split`)
    await expect(page.locator('.desk-pane .xterm-screen')).toHaveCount(3)
    // The panes share the width, so the panel waits to be asked for and opens over them; Sessions keeps its own choice.
    const side = page.getByRole('button', { name: 'Side panel' }), panel = page.getByRole('complementary', { name: 'Machines, sessions and commands' })
    await expect(panel).toHaveCount(0)
    const wide = (await page.locator('.desk-pane[data-pane="pane-c"]').boundingBox()).width
    await side.tap()
    await expect(panel).toBeVisible()
    expect((await page.locator('.desk-pane[data-pane="pane-c"]').boundingBox()).width).toBe(wide)
    await panel.getByRole('button', { name: 'Close the panel' }).tap()
    await expect(panel).toHaveCount(0)
    expect(await page.evaluate(() => localStorage.getItem('reet-terminal-layout:1'))).toBe(null)
    // Every tool is on screen at both widths: Compose and Recent history give way to the tabs, and nothing runs off the end.
    const theatre = page.getByRole('button', { name: 'Exit theatre view' })
    for (const width of [820, 1100]) {
      await page.setViewportSize({ width, height: 1180 })
      for (const name of ['Search', 'Saved commands', 'Split right', 'Split down', 'Zoom', 'Layout', 'More actions']) await expect(page.getByRole('toolbar').getByRole('button', { name, exact: true }), `${name} at ${width}`).toBeInViewport({ ratio: 0.95 })
      expect(await page.locator('.drow').evaluate(el => el.scrollWidth <= el.clientWidth), `the row at ${width}`).toBe(true)
    }
    await page.setViewportSize({ width: 820, height: 1180 })
    await page.getByRole('button', { name: 'More actions' }).tap()
    await page.getByRole('menuitem', { name: 'Theatre view' }).tap()
    await expect(theatre).toBeInViewport({ ratio: 0.95 })
    await theatre.tap()
    await expect(theatre).toHaveCount(0)
    // A half-width pane's key bar scrolls sideways within the pane, so every key can be reached.
    for (const id of ['pane-a', 'pane-b']) {
      const p = page.locator(`.desk-pane[data-pane="${id}"]`), keys = p.locator('.mobile-keys')
      expect(await keys.evaluate(el => getComputedStyle(el).overflowX), id).toBe('auto')
      expect(await keys.evaluate(el => el.scrollWidth > el.clientWidth), id).toBe(true)
      const pb = await p.boundingBox(), kb = await keys.boundingBox()
      expect(kb.x + kb.width, id).toBeLessThanOrEqual(pb.x + pb.width + 1)
      const last = keys.getByRole('button').last()
      await last.scrollIntoViewIfNeeded()
      const lb = await last.boundingBox()
      expect(lb.x + lb.width, id).toBeLessThanOrEqual(kb.x + kb.width + 1)
    }
    // The lower pane's menu stays inside the viewport so Close and the colour swatches are reachable, and scrolls if short.
    await page.locator('.desk-pane[data-pane="pane-c"] .more').tap()
    const paneMenu = page.getByRole('menu', { name: 'Actions for gamma' })
    await expect(paneMenu).toBeVisible()
    await expect.poll(() => paneMenu.evaluate(el => {
      const r = el.getBoundingClientRect()
      return r.top >= 8 && r.bottom <= innerHeight - 8
    })).toBe(true)
    await expect(paneMenu.getByRole('menuitem', { name: 'Close' })).toBeInViewport()
    await expect(paneMenu.getByRole('menuitemradio', { name: 'No colour' })).toBeInViewport()
    await page.setViewportSize({ width: 820, height: 220 })
    await expect.poll(() => paneMenu.evaluate(el => {
      const r = el.getBoundingClientRect()
      return r.top >= 8 && r.bottom <= innerHeight - 8 && el.scrollHeight > el.clientHeight
    })).toBe(true)
    await paneMenu.getByRole('menuitem', { name: 'Close' }).scrollIntoViewIfNeeded()
    await expect(paneMenu.getByRole('menuitem', { name: 'Close' })).toBeInViewport()
    await page.keyboard.press('Escape')
    await page.setViewportSize({ width: 820, height: 1180 })
    if (shots) { await mkdir(shots, { recursive: true }); await page.screenshot({ path: `${shots}/desk-tablet-split.png` }) }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await context.close()
    console.log('ok - a tablet keeps every control reachable')
  }

  if (shots) {
    reset()
    await mkdir(shots, { recursive: true })
    ;({ context, page } = await phonePage('dark'))
    await page.goto(`${base}/desks/desk-split`)
    await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'dark'))
    await expect(page.locator('.desk-pane[data-pane="pane-a"] .xterm-screen')).toBeVisible()
    await page.waitForTimeout(800)
    await page.screenshot({ path: `${shots}/desk-phone-split-dark.png` })
    await context.close()
  }
  expect(errors).toEqual([])
  console.log('Desks on a phone passed: one pane and chips, the tree kept, 44 px targets, a tablet\'s toolbar and key bars.')
} catch (error) {
  console.error('Browser errors:', errors)
  if (shots && page && !page.isClosed()) { await mkdir(shots, { recursive: true }); await page.screenshot({ path: `${shots}/desks-phone-failure.png`, fullPage: true }) }
  throw error
} finally { await browser.close() }

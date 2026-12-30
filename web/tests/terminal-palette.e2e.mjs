// The command palette of a desk and of a session: its key, the Jump box and the status bar open it; it runs what the
// page's own buttons run; what cannot be done says why; nothing typed in it reaches a shell. Elsewhere the Jump box is as
// it was. Synthetic API answers and a fixture socket.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace, skill, terminalMachine } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173', shots = process.env.REET_UI_SCREENSHOTS
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY, run = name => !only || only === name
const now = Date.now()
const machines = [terminalMachine('a1', 'studio', true), terminalMachine('a2', 'builder', true), { ...terminalMachine('a3', 'attic', true), ready: false }]
const shellOf = (id, title, over = {}) => ({ id, agentId: 'a1', title, state: 'running', createdAt: now, updatedAt: now, exitCode: null, dir: '/home/dev', ...over })
const pane = { id: 'pane-api', name: 'api server', colour: '', host: 'a1', session: 's-api', kind: 'shell', dir: '/home/dev', dirAt: 0, start: '' }
const command = (id, name, line) => ({ id, name, command: line, description: '', revision: 1, createdAt: now, updatedAt: now })

async function open({ width = 1360, height = 860, touch = false, path, theme = 'dark' }) {
  let sessions = [shellOf('s-api', 'api server', { onDesk: true }), shellOf('s-fix', 'Fix the split layout', { tool: 'claude', agentId: 'a2' }), shellOf('s-log', 'Tail the log')]
  let desk = { id: 'desk-one', name: 'Checkout deploy', colour: 'red', template: false, position: 0, version: 1, schema: 1, doc: { active: 'tab-one', tabs: [{ id: 'tab-one', name: 'deploy', colour: '', root: { pane: 'pane-api' }, zoomed: '', active: 'pane-api', panes: { 'pane-api': pane } }] } }
  const creates = [], inputs = []
  const opened = await openWorkspace(browser, { width, height, touch, theme, sessionFocus: false, terminalStatus: active, terminalMachines: machines, skills: [skill('splitter')], routes: {
    '/api/v2/terminal/sessions': request => {
      if (request.method() === 'GET') return { sessions }
      const body = request.postDataJSON()
      creates.push(body)
      const made = shellOf(`s-new-${creates.length}`, body.title, { agentId: body.agentId, dir: body.dir })
      sessions = [made, ...sessions]
      return made
    },
    '/api/v2/desks': () => ({ desks: [{ id: desk.id, name: desk.name, colour: desk.colour, template: false, position: 0, version: desk.version, tabs: 1, panes: Object.keys(desk.doc.tabs[0].panes).length, sessions: Object.values(desk.doc.tabs[0].panes).map(p => p.session), hosts: ['a1'] }] }),
    '/api/v2/desks/desk-one': request => {
      if (request.method() === 'PATCH') desk = { ...desk, ...(request.postDataJSON().doc ? { doc: request.postDataJSON().doc } : {}), version: desk.version + 1 }
      return desk
    },
    '/api/v2/terminal/commands': { commands: [command('c1', 'Disk space by folder', 'du -sh * | sort -h'), command('c2', 'Split the archive', 'split -b 1G archive.tar')] },
  } })
  const { page } = opened
  await page.route('**/attachments', route => route.fulfill({ json: { ticket: 'fixture-ticket00000000000' } }))
  await page.route('**/history', route => route.fulfill({ body: 'saved output\n' }))
  await page.routeWebSocket('**/api/v2/terminal/socket', socket => socket.onMessage(message => {
    if (typeof message !== 'string') { inputs.push(message.toString()); return }
    if (JSON.parse(message).ticket) { socket.send('{"type":"ready"}'); socket.send(Buffer.from('ready> ')) }
  }))
  await page.goto(base + path)
  return { ...opened, creates, inputs, desk: () => desk }
}
const DESK = '/desks/desk-one', SESSION = '/sessions?agent=a1&session=s-log'
const live = page => expect(page.locator('.pane').first()).toHaveAttribute('data-connection-state', 'live')
const inTerminal = page => expect.poll(() => page.evaluate(() => !!document.activeElement?.closest('.xterm'))).toBe(true)
const palette = page => page.getByRole('dialog', { name: 'Commands', exact: true })
const field = page => palette(page).getByRole('combobox', { name: 'Find a command, machine, desk, session, project or skill' })
const labels = page => palette(page).locator('[role=option] .label')
const option = (page, name) => palette(page).getByRole('option', { name })
async function summon(page) {
  await page.locator('.xterm-screen').first().click(); await inTerminal(page)
  await page.keyboard.press('Alt+Shift+KeyP')
  await expect(field(page)).toBeFocused()
}

try {
  if (shots) await mkdir(shots, { recursive: true })
  if (run('desk')) {
    const { page, context, errors, creates, inputs, desk } = await open({ path: DESK })
    await live(page); await summon(page)
    // Nothing typed: what is used most is first, and places to go are left to be found.
    await expect(option(page, /^Disk space by folder/)).toHaveCount(1)
    expect((await labels(page).allTextContents()).slice(0, 6)).toEqual(['Split right', 'Split down', 'New shell on studio', 'New shell on builder', 'New shell on attic', 'Search'])
    await expect(palette(page).locator('.group')).toHaveText(['Actions', 'Machines', 'More actions', 'Saved commands'])
    await expect(option(page, /^Split right/)).toHaveAttribute('aria-selected', 'true')
    await expect(option(page, /^Split right/)).toContainText('Alt+Shift+D')
    // Every group, the best match first. Fix the split layout is a session, splitter a skill.
    await page.keyboard.type('split')
    await expect(labels(page)).toHaveText(['Split right', 'Split down', 'Split on another machine…', 'Split the archive', 'splitter', 'Fix the split layout'])
    await expect(palette(page).locator('.group')).toHaveText(['Actions', 'Saved commands', 'Go to'])
    if (shots) for (const theme of ['dark', 'light']) { await page.evaluate(t => (document.documentElement.dataset.theme = t), theme); await page.waitForTimeout(400); await page.screenshot({ path: `${shots}/palette-${theme}.png` }) }
    // The arrows move the choice, round from the end, and Escape goes back to the terminal.
    await page.keyboard.press('ArrowUp')
    await expect(option(page, /^Fix the split layout/)).toHaveAttribute('aria-selected', 'true')
    await expect(field(page)).toHaveAttribute('aria-activedescendant', await option(page, /^Fix the split layout/).getAttribute('id'))
    await page.keyboard.press('Escape')
    await expect(palette(page)).toHaveCount(0); await inTerminal(page)
    expect(inputs.join('')).toBe('')
    // Its key pressed again as it closes opens it again, and is never left to the shell.
    await page.keyboard.press('Alt+Shift+KeyP'); await expect(field(page)).toBeFocused()
    await page.evaluate(async () => {
      for (let press = 0; press < 2; press++) {
        document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyP', key: 'P', altKey: true, shiftKey: true, bubbles: true, cancelable: true }))
        for (let turn = 0; turn < 5; turn++) await null
      }
    })
    await page.waitForTimeout(200)
    await expect(field(page)).toBeFocused(); expect(inputs.join('')).toBe('')
    await page.keyboard.press('Escape'); await expect(palette(page)).toHaveCount(0); await inTerminal(page)
    // What cannot be done says why, and does nothing.
    await page.keyboard.press('Alt+Shift+KeyP'); await page.keyboard.type('zoom')
    await expect(option(page, /^Zoom/)).toHaveAttribute('aria-disabled', 'true')
    await expect(option(page, /^Zoom/)).toContainText('This tab has one pane.')
    await page.keyboard.press('Enter')
    await expect(palette(page)).toBeVisible()
    await field(page).fill('shell attic')
    await expect(option(page, /^New shell on attic/)).toContainText('attic is not reporting. Try again once it is back.')
    await option(page, /^New shell on attic/).click({ force: true })
    await expect(palette(page)).toBeVisible()
    expect(creates).toHaveLength(0)
    // A saved command goes on the line and does not run.
    await field(page).fill('disk space')
    await page.keyboard.press('Enter')
    await expect(palette(page)).toHaveCount(0)
    await expect.poll(() => inputs.join('')).toContain('du -sh * | sort -h')
    expect(inputs.join('')).not.toMatch(/[\r\n]/)
    await inTerminal(page)
    // Enter runs the first match, as its button would.
    await page.keyboard.press('Alt+Shift+KeyP'); await page.keyboard.type('split r'); await page.keyboard.press('Enter')
    await expect(page.locator('.pane')).toHaveCount(2)
    expect(creates).toHaveLength(1)
    await expect.poll(() => Object.keys(desk().doc.tabs[0].panes).length).toBe(2)
    // The keys of the page wait while it is open, and its own key closes it.
    await page.keyboard.press('Alt+Shift+KeyP'); await expect(palette(page)).toBeVisible()
    await page.keyboard.press('Alt+Shift+KeyD')
    expect(creates).toHaveLength(1)
    await page.keyboard.press('Alt+Shift+KeyP'); await expect(palette(page)).toHaveCount(0)
    // The Jump box and the status bar open it here.
    await page.getByRole('button', { name: /^Jump or run anything/ }).click()
    await expect(field(page)).toBeFocused(); await page.keyboard.press('Escape'); await expect(palette(page)).toHaveCount(0)
    await page.locator('.status-bar').getByRole('button', { name: /^Commands/ }).click()
    await expect(field(page)).toBeFocused()
    await page.keyboard.type('nothing is called this'); await expect(palette(page).getByRole('status')).toHaveText('Nothing matches.')
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('session')) {
    const { page, context, errors, creates, inputs } = await open({ path: SESSION })
    await live(page); await summon(page)
    await expect(labels(page).first()).toHaveText('New shell on studio')
    // A session opens here, on the page it is on, without a new read of it.
    await page.evaluate(() => { window.__same = true })
    // Enter before the places are read is not lost: it opens what was typed once they are. Typing on takes it back.
    let answer
    const held = new Promise(resolve => { answer = resolve })
    await page.keyboard.press('Escape')
    await page.route('**/api/v2/terminal/commands', async route => { await held; await route.fallback() })
    await summon(page)
    await page.keyboard.type('split the arc'); await expect(palette(page).getByRole('status')).toHaveText('Looking…')
    await page.keyboard.press('Enter'); await page.keyboard.type('h')
    answer(); await expect(option(page, /^Split the archive/)).toBeVisible()
    await page.keyboard.press('Escape')
    let answerAgain
    const heldAgain = new Promise(resolve => { answerAgain = resolve })
    await page.route('**/api/v2/terminal/commands', async route => { await heldAgain; await route.fallback() })
    await summon(page)
    await page.keyboard.type('fix split'); await expect(palette(page).getByRole('status')).toHaveText('Looking…')
    await page.keyboard.press('Enter'); answerAgain()
    await expect(page.getByRole('heading', { name: 'Fix the split layout' })).toBeVisible()
    expect(await page.evaluate(() => window.__same)).toBe(true)
    await live(page); await summon(page)
    await page.keyboard.type('rename'); await page.keyboard.press('Enter')
    await expect(page.getByRole('dialog', { name: 'Rename session' })).toBeVisible()
    await page.keyboard.press('Escape')
    await summon(page)
    await page.keyboard.type('shell on builder'); await page.keyboard.press('Enter')
    await expect.poll(() => creates.length).toBe(1)
    expect(creates[0]).toMatchObject({ agentId: 'a2' })
    await live(page)
    expect(inputs.join('')).toBe('')
    // With nothing open it still offers a shell on each machine, and says so for a tool that needs a terminal.
    await page.goto(`${base}/sessions?view=terminal`)
    await page.locator('.status-bar').getByRole('button', { name: /^Commands/ }).click()
    await page.keyboard.type('search')
    await expect(option(page, /^Search/).first()).toHaveAttribute('aria-disabled', 'true')
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('late')) {
    // What is still being read when the choice is made comes in round it: Enter does what was chosen.
    const { page, context, errors, creates, inputs } = await open({ path: DESK })
    let release; const held = new Promise(done => (release = done))
    await page.route('**/api/v2/terminal/commands', async route => { await held; await route.fulfill({ json: { commands: [command('c3', 'Builder disks', 'df -h')] } }) })
    await live(page); await summon(page)
    await page.keyboard.type('builder')
    await expect(labels(page).first()).toHaveText('New shell on builder')
    release()
    await expect(labels(page).first()).toHaveText('Builder disks')
    await expect(option(page, /New shell on builder/)).toHaveAttribute('aria-selected', 'true')
    await page.keyboard.press('Enter')
    await expect.poll(() => creates.length).toBe(1)
    expect(creates[0]).toMatchObject({ agentId: 'a2' })
    expect(inputs.join('')).toBe(''); expect(errors).toEqual([])
    await context.close()
  }

  if (run('elsewhere')) {
    // On any other page the Jump box is the one it was, and the key does nothing. (Skills and Machines have a / of their own.)
    const { page, context, errors } = await open({ path: '/desks' })
    const jump = page.getByRole('combobox', { name: 'Jump to a session, project, skill or machine' })
    await expect(jump).toBeVisible()
    await page.keyboard.press('Alt+Shift+KeyP')
    await expect(palette(page)).toHaveCount(0)
    await page.keyboard.press('/'); await expect(jump).toBeFocused()
    await page.keyboard.type('split')
    await expect(page.getByRole('listbox', { name: 'Jump results' }).getByRole('option').first()).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('phone')) {
    // A phone has no such key: the menu of a desk and of a session has Commands, and it fits with 44 px rows.
    for (const [path, menu] of [[DESK, 'More actions'], [SESSION, 'Session actions']]) {
      const { page, context, errors } = await open({ width: 390, height: 844, touch: true, path })
      await live(page)
      await page.getByRole('button', { name: menu, exact: true }).click()
      await page.getByRole(path === DESK ? 'menuitem' : 'button', { name: 'Commands', exact: true }).click()
      await expect(field(page)).toBeFocused()
      // Splitting is for a screen with room for it; the sheet ends at the screen's foot and its list scrolls.
      await expect(option(page, /^Split (right|down)/)).toHaveCount(0)
      expect(await palette(page).locator('.box').evaluate(e => Math.round(e.getBoundingClientRect().height) === innerHeight)).toBe(true)
      for (const row of await palette(page).getByRole('option').all()) expect((await row.boundingBox()).height).toBeGreaterThanOrEqual(44)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
      if (shots) await page.screenshot({ path: `${shots}/palette-phone-${path === DESK ? 'desk' : 'session'}.png` })
      await palette(page).getByRole('button', { name: 'Close', exact: true }).click()
      await expect(palette(page)).toHaveCount(0)
      expect(errors).toEqual([])
      await context.close()
    }
  }
  console.log('Command palette passed: its key, the Jump box and the status bar; ranking, reasons, saved commands without a return, the page’s own actions and sessions, other pages unchanged, and a phone.')
} finally { await browser.close() }

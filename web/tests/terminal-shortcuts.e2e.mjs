// The desk's and the terminal's keys can be changed: a new one is taken by pressing it, works at once and is shown
// wherever the old one was; what another key holds, the shell needs or the browser keeps is refused with the reason.
// Synthetic API answers and a fixture socket.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace, terminalMachine } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173', shots = process.env.REET_UI_SCREENSHOTS
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY, run = name => !only || only === name
const now = Date.now()
const shell = (id, title, over = {}) => ({ id, agentId: 'a1', title, state: 'running', createdAt: now, updatedAt: now, exitCode: null, dir: '/home/dev', ...over })
const pane = (id, name) => ({ id: `p-${id}`, name, colour: '', host: 'a1', session: `s-${id}`, kind: 'shell', dir: '/home/dev', dirAt: 0, start: '' })

async function open(path, { width = 1360, height = 900, touch = false, theme = 'dark' } = {}) {
  const creates = [], inputs = []
  let sessions = [shell('s-one', 'api server', { onDesk: true }), shell('s-two', 'tests', { onDesk: true }), shell('s-log', 'Tail the log')]
  let desk = { id: 'desk-one', name: 'Two', colour: '', template: false, position: 0, version: 1, schema: 1, doc: { active: 't', tabs: [{ id: 't', name: 'one', colour: '', zoomed: '', root: { split: 'right', ratio: 0.5, a: { pane: 'p-one' }, b: { pane: 'p-two' } }, panes: { 'p-one': pane('one', 'api server'), 'p-two': pane('two', 'tests') } }] } }
  const opened = await openWorkspace(browser, { width, height, touch, theme, sessionFocus: false, terminalStatus: active, terminalMachines: [terminalMachine('a1', 'studio', true)], routes: {
    '/api/v2/terminal/sessions': request => {
      if (request.method() === 'GET') return { sessions }
      const body = request.postDataJSON()
      creates.push(body)
      const made = shell(`s-new-${creates.length}`, body.title, { onDesk: true })
      sessions = [made, ...sessions]
      return made
    },
    '/api/v2/desks': () => ({ desks: [{ id: desk.id, name: desk.name, colour: '', template: false, position: 0, version: desk.version, tabs: 1, panes: 2, sessions: ['s-one', 's-two'] }] }),
    '/api/v2/desks/desk-one': request => { if (request.method() === 'PATCH') desk = { ...desk, doc: request.postDataJSON().doc ?? desk.doc, version: desk.version + 1 }; return desk },
    '/api/v2/terminal/commands': { commands: [] },
  } })
  const { page, context } = opened
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.route('**/attachments', route => route.fulfill({ json: { ticket: 'fixture-ticket00000000000' } }))
  await page.routeWebSocket('**/api/v2/terminal/socket', socket => socket.onMessage(message => {
    if (typeof message !== 'string') { inputs.push(message.toString()); return }
    if (JSON.parse(message).ticket) { socket.send('{"type":"ready"}'); socket.send(Buffer.from('ready> ')) }
  }))
  await page.goto(base + path)
  await expect(page.locator('.pane[data-connection-state=live]').first()).toBeVisible()
  return { ...opened, creates, inputs }
}
const keys = page => page.getByRole('dialog', { name: 'Keyboard shortcuts' })
const row = (page, label) => keys(page).getByRole('listitem').filter({ has: page.locator('.label', { hasText: new RegExp(`^${label}$`) }) })
const inTerminal = page => expect.poll(() => page.evaluate(() => !!document.activeElement?.closest('.xterm'))).toBe(true)
async function change(page, label, chord) {
  await row(page, label).getByRole('button', { name: `Change ${label}` }).click()
  await expect(row(page, label)).toContainText('Press the new keys…')
  await page.keyboard.press(chord)
}
const close = async page => { await keys(page).getByRole('button', { name: 'Close Keyboard shortcuts' }).click(); await expect(keys(page)).toHaveCount(0) }

try {
  if (shots) await mkdir(shots, { recursive: true })
  if (run('desk')) {
    const { page, context, creates, inputs } = await open('/desks/desk-one')
    const terminal = page.getByRole('region', { name: /^api server · Terminal on / })
    await terminal.locator('.xterm-screen').click(); await inTerminal(page)
    inputs.length = 0
    // The list has a key of its own, and every key a desk has is in it.
    await page.keyboard.press('Alt+Shift+KeyH')
    await expect(keys(page)).toBeVisible()
    for (const name of ['Desks and sessions', 'Desks', 'Terminal']) await expect(keys(page).getByRole('heading', { name, exact: true })).toBeVisible()
    await expect(row(page, 'Move between panes')).toContainText('Fixed')

    // Refused, with the reason, and the row goes on listening. None of it reaches the shell.
    await change(page, 'Split right', 'Alt+Shift+KeyE')
    await expect(row(page, 'Split right').getByRole('alert')).toHaveText('Split down has Alt+Shift+E.')
    await page.keyboard.press('Control+KeyC')
    await expect(row(page, 'Split right').getByRole('alert')).toHaveText('Ctrl+C belongs to the shell. Hold Shift as well.')
    await page.keyboard.press('KeyX')
    await expect(row(page, 'Split right').getByRole('alert')).toHaveText('Hold Ctrl or Alt with it. On its own it types in the shell.')
    // AltGr types a character, and a press of it says so too.
    await page.evaluate(() => document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyE', key: '€', ctrlKey: true, altKey: true, modifierAltGraph: true, bubbles: true, cancelable: true })))
    await expect(row(page, 'Split right').getByRole('alert')).toHaveText('AltGr types a character. Hold Ctrl or Alt instead.')
    if (shots) await page.screenshot({ path: `${shots}/shortcuts-dark.png` })
    // Escape leaves the key as it was and keeps the list open.
    await page.keyboard.press('Escape')
    await expect(row(page, 'Split right')).toContainText('Alt+Shift+D')
    await expect(row(page, 'Split right').getByRole('button', { name: 'Change Split right' })).toBeFocused()
    await change(page, 'Split right', 'Control+Shift+KeyU')
    await expect(row(page, 'Split right').locator('kbd')).toHaveText('Ctrl+Shift+U')
    await expect(keys(page).getByRole('status')).toHaveText('Split right is now Ctrl+Shift+U.')
    // The key it left is free for something else, and then its own Reset says who has it.
    await change(page, 'Command bar', 'Alt+Shift+KeyD')
    await row(page, 'Split right').getByRole('button', { name: 'Reset Split right' }).click()
    await expect(keys(page).getByRole('status')).toHaveText('Command bar has Alt+Shift+D. Change that one first.')
    await row(page, 'Command bar').getByRole('button', { name: 'Reset Command bar' }).click()
    await expect(row(page, 'Command bar').locator('kbd')).toHaveText('Alt+Shift+K')
    expect(creates).toEqual([]); expect(inputs).toEqual([])
    await close(page)

    // The new key splits, the old one does not, and the row and the palette show it.
    await expect(page.getByRole('button', { name: 'Split right', exact: true })).toHaveAttribute('title', /Ctrl\+Shift\+U/)
    await terminal.locator('.xterm-screen').click(); await inTerminal(page)
    await page.keyboard.press('Alt+Shift+KeyD')
    await page.waitForTimeout(300)
    expect(creates).toEqual([])
    await page.keyboard.press('Alt+Shift+KeyP')
    const commands = page.getByRole('dialog', { name: 'Commands', exact: true })
    await expect(commands.getByRole('option', { name: /^Split right/ })).toContainText('Ctrl+Shift+U')
    await page.keyboard.press('Escape'); await inTerminal(page)
    await page.keyboard.press('Control+Shift+KeyU')
    await expect.poll(() => creates.length).toBe(1)

    // Type in all panes has a key now: it asks first, as its button does, and Cancel goes back to the terminal.
    await inTerminal(page)
    await page.keyboard.press('Alt+Shift+KeyA')
    const ask = page.getByRole('group', { name: 'Type in all panes' }).or(page.getByRole('dialog', { name: /Type in all panes/ })).or(page.getByRole('alertdialog'))
    await expect(ask.first()).toBeVisible()
    await page.getByRole('button', { name: 'Cancel', exact: true }).click(); await inTerminal(page)

    // It is still so after a reload, and Reset all brings every key back.
    await page.reload()
    await expect(page.getByRole('button', { name: 'Split right', exact: true })).toHaveAttribute('title', /Ctrl\+Shift\+U/)
    await page.getByRole('button', { name: 'More actions' }).click()
    await page.getByRole('menuitem', { name: 'Keyboard shortcuts' }).click()
    await change(page, 'Commands', 'Alt+Shift+KeyG')
    await expect(page.locator('header kbd').first()).toHaveText('Alt+Shift+G')
    await keys(page).getByRole('button', { name: 'Reset all' }).click()
    await expect(row(page, 'Split right').locator('kbd')).toHaveText('Alt+Shift+D')
    await expect(page.locator('header kbd').first()).toHaveText('Alt+Shift+P')
    await expect(keys(page).getByRole('button', { name: /^Reset/ })).toHaveCount(0)
    expect(await page.evaluate(() => localStorage.getItem('reet-terminal-shortcuts'))).toBeNull()
    await context.close()
  }
  if (run('session')) {
    const { page, context, inputs } = await open('/sessions?agent=a1&session=s-log')
    await page.locator('.xterm-screen').first().click(); await inTerminal(page)
    await page.keyboard.press('Alt+Shift+KeyH')
    await change(page, 'Copy the selection', 'Alt+Shift+KeyC')
    await change(page, 'Search the terminal', 'Alt+Shift+KeyS')
    await close(page)
    inputs.length = 0
    await page.evaluate(() => navigator.clipboard.writeText('before'))
    await page.locator('.xterm-screen').first().dblclick({ position: { x: 20, y: 9 } }); await inTerminal(page)
    await page.keyboard.press('Alt+Shift+KeyC')
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toMatch(/^ready/)
    await page.keyboard.press('Alt+Shift+KeyS')
    await expect(page.getByRole('textbox', { name: 'Find in terminal output' }).or(page.locator('.find input')).first()).toBeFocused()
    await page.keyboard.press('Escape'); await inTerminal(page)
    expect(inputs.filter(text => !text.startsWith('\x1b[<'))).toEqual([])
    // Appearance leads to the same list.
    await page.keyboard.press('Alt+Shift+KeyP')
    await page.getByRole('combobox').fill('appearance'); await page.keyboard.press('Enter')
    await page.getByRole('button', { name: 'Keyboard shortcuts…' }).click()
    await expect(row(page, 'Copy the selection').locator('kbd')).toHaveText('Alt+Shift+C')
    await context.close()
  }
  if (run('phone')) {
    const { page, context } = await open('/desks/desk-one', { width: 390, height: 844, touch: true, theme: 'light' })
    await page.getByRole('button', { name: 'More actions' }).click()
    await page.getByRole('menuitem', { name: 'Keyboard shortcuts' }).click()
    await expect(keys(page)).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
    for (const button of await keys(page).getByRole('button', { name: /^Change/ }).all()) expect((await button.boundingBox()).height).toBeGreaterThanOrEqual(44)
    if (shots) await page.screenshot({ path: `${shots}/shortcuts-phone.png` })
    await context.close()
  }
  console.log('Shortcuts passed: a key is changed by pressing it, refused with its reason, shown everywhere, kept after a reload and reset, on a desk, in a session and on a phone.')
} finally { await browser.close() }

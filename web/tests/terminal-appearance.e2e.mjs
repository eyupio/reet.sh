// How terminals look: a choice made from one pane shows in all of them at once, a theme can be kept for one machine, and
// none of it reconnects a shell. Synthetic API answers and a fixture socket.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace, terminalMachine } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173', shots = process.env.REET_UI_SCREENSHOTS
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const now = Date.now()
const names = { one: 'api server', two: 'tests', three: 'logs', four: 'database' }
const shells = Object.entries(names).map(([key, title]) => ({ id: `s-${key}`, agentId: key === 'four' ? 'a2' : 'a1', title, state: 'running', createdAt: now, updatedAt: now, exitCode: null, dir: '/home/dev', onDesk: true }))
const panes = Object.fromEntries(shells.map(s => [`p-${s.id}`, { id: `p-${s.id}`, name: s.title, colour: '', host: s.agentId, session: s.id, kind: 'shell', dir: '/home/dev', dirAt: 0, start: '' }]))
const split = (dir, a, b) => ({ split: dir, ratio: 0.5, a, b }), leaf = key => ({ pane: `p-s-${key}` })
const desk = { id: 'desk-one', name: 'Four', colour: '', template: false, position: 0, version: 1, schema: 1, doc: { active: 't', tabs: [{ id: 't', name: 'one', colour: '', zoomed: '', root: split('down', split('right', leaf('one'), leaf('two')), split('right', leaf('three'), leaf('four'))), panes }] } }
const BOX = '┌──────────┐\r\n│ W W W W  │\r\n│ g j p q  │\r\n└──────────┘\r\n'

async function open({ width = 1440, height = 900, touch = false, theme = 'dark', still = false } = {}) {
  const sockets = [], sizes = []
  const opened = await openWorkspace(browser, { width, height, touch, theme, sessionFocus: false, terminalStatus: active, terminalMachines: [terminalMachine('a1', 'studio', true), terminalMachine('a2', 'builder', true)], routes: {
    '/api/v2/terminal/sessions': () => ({ sessions: shells }),
    '/api/v2/desks': () => ({ desks: [{ id: desk.id, name: desk.name, colour: '', template: false, position: 0, version: 1, tabs: 1, panes: 4, sessions: shells.map(s => s.id) }] }),
    '/api/v2/desks/desk-one': () => desk,
  } })
  const { page } = opened
  if (still) await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.route('**/attachments', route => route.fulfill({ json: { ticket: 'fixture-ticket00000000000' } }))
  await page.routeWebSocket('**/api/v2/terminal/socket', socket => {
    const n = sockets.push('open') - 1
    socket.onClose(() => { sockets[n] = 'closed' })
    socket.onMessage(message => {
      if (typeof message !== 'string') return
      const said = JSON.parse(message)
      if (said.ticket) { socket.send('{"type":"ready"}'); socket.send(Buffer.from(BOX + 'ready> ')) }
      if (said.type === 'resize') sizes.push({ socket: n, rows: said.rows, cols: said.cols })
    })
  })
  await page.goto(base + '/desks/desk-one')
  await expect(page.locator('.pane[data-connection-state=live]')).toHaveCount(4)
  return { ...opened, sockets, sizes }
}
const look = page => page.getByRole('region', { name: 'Terminal appearance' })
async function openLook(page) {
  await pane(page, 'api server').locator('.xterm-screen').click()
  await page.keyboard.press('Alt+Shift+KeyP')
  const commands = page.getByRole('dialog', { name: 'Commands', exact: true })
  await commands.getByRole('combobox').fill('appearance')
  await commands.getByRole('option', { name: /^Appearance/ }).click()
  await expect(look(page)).toBeVisible()
}
const close = page => page.getByRole('button', { name: 'Close Terminal appearance' }).click()
const pane = (page, title) => page.getByRole('region', { name: new RegExp(`^${title} · Terminal on `) })
const colour = (page, title) => pane(page, title).locator('.xterm-screen').evaluate(el => { for (let at = el; at; at = at.parentElement) { const c = getComputedStyle(at).backgroundColor; if (c !== 'rgba(0, 0, 0, 0)') return c } })
const MOSS = 'rgb(25, 28, 24)', DUSK = 'rgb(31, 27, 46)', FJORD = 'rgb(34, 48, 60)'
/** Each drawn line's height, and how far the top border's ten dashes are from ten cells wide. */
const cells = (page, title) => pane(page, title).evaluate(el => {
  const screen = el.querySelector('.xterm-screen').getBoundingClientRect(), rows = el.querySelectorAll('.xterm-rows > div')
  const [top, text] = rows, right = row => Math.max(...[...row.querySelectorAll('span')].filter(s => s.textContent.trim()).map(s => s.getBoundingClientRect().right))
  return { row: rows[0].getBoundingClientRect().height, count: rows.length, apart: Math.abs(right(top) - right(text)), screen: screen.height }
})

try {
  if (shots) await mkdir(shots, { recursive: true })
  const { page, context, sockets, sizes } = await open()
  for (const title of Object.values(names)) expect(await colour(page, title)).toBe(MOSS)
  // A line spacing of 1.1 is what a new browser has, and the borders are as wide as the text between them.
  const normal = await cells(page, 'api server')
  await expect.poll(async () => (await cells(page, 'api server')).apart).toBeLessThan(0.6)

  await openLook(page)
  const scope = look(page).getByRole('combobox', { name: 'Use this theme on' })
  await expect(scope).toHaveValue('all')
  await look(page).getByRole('button', { name: 'Use Fjord theme' }).click()
  for (const title of Object.values(names)) await expect.poll(() => colour(page, title)).toBe(FJORD)
  // One machine: its three panes change, and the other machine's keeps the theme for all.
  await scope.selectOption({ label: 'studio only' })
  await expect(look(page).getByRole('button', { name: 'Use Fjord theme' })).toHaveAttribute('aria-pressed', 'true')
  await look(page).getByRole('button', { name: 'Use Dusk theme' }).click()
  for (const key of ['one', 'two', 'three']) await expect.poll(() => colour(page, names[key])).toBe(DUSK)
  expect(await colour(page, 'database')).toBe(FJORD)
  if (shots) await page.screenshot({ path: `${shots}/appearance-dark.png` })

  // Spacing reaches all four at once: each shell is told its new size once, and none reconnects.
  await expect(look(page).getByRole('button', { name: 'Normal', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await page.waitForTimeout(400)
  const before = sockets.length
  sizes.length = 0
  await look(page).getByRole('button', { name: 'Roomy', exact: true }).click()
  await expect.poll(() => sizes.length).toBe(4)
  await page.waitForTimeout(600)
  expect(sizes.map(s => s.socket).sort()).toEqual([0, 1, 2, 3])
  const roomy = await cells(page, 'api server')
  expect(roomy.row / normal.row).toBeGreaterThan(1.1)
  expect(roomy.count).toBeLessThan(normal.count)
  await expect.poll(async () => (await cells(page, 'api server')).apart).toBeLessThan(0.6)
  await look(page).getByRole('button', { name: 'Underline', exact: true }).click()
  await look(page).getByRole('button', { name: 'Increase terminal font' }).click()
  await expect(look(page).getByLabel('Terminal font size')).toHaveText('15')
  await expect.poll(() => sizes.length).toBe(8)
  expect(sockets.length).toBe(before); expect(sockets).not.toContain('closed')
  await close(page)
  if (shots) await page.screenshot({ path: `${shots}/appearance-roomy.png` })

  // It is all there after a reload, and going back to All machines forgets the machine's own.
  await page.reload()
  await expect(page.locator('.pane[data-connection-state=live]')).toHaveCount(4)
  for (const key of ['one', 'two', 'three']) await expect.poll(() => colour(page, names[key])).toBe(DUSK)
  expect(await colour(page, 'database')).toBe(FJORD)
  expect((await cells(page, 'api server')).row).toBeGreaterThan(roomy.row)
  await openLook(page)
  await expect(scope).toHaveValue('one')
  await expect(look(page).getByRole('button', { name: 'Underline', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await scope.selectOption({ label: 'All machines' })
  for (const title of Object.values(names)) await expect.poll(() => colour(page, title)).toBe(FJORD)
  expect(await page.evaluate(() => localStorage.getItem('reet-terminal-machine-palettes'))).toBe('{}')
  await context.close()

  const phone = await open({ width: 390, height: 844, touch: true, theme: 'light', still: true })
  await phone.page.locator('.xterm-screen:visible').click()
  await expect(phone.page.locator('.xterm-cursor')).not.toHaveCount(0)
  // With reduced motion the cursor stands still.
  await expect(phone.page.locator('.xterm-cursor-blink')).toHaveCount(0)
  await phone.page.getByRole('button', { name: 'More actions' }).click()
  await phone.page.getByRole('menuitem', { name: 'Appearance' }).click()
  await expect(look(phone.page)).toBeVisible()
  expect(await phone.page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
  for (const button of await look(phone.page).getByRole('button').all()) expect((await button.boundingBox()).height).toBeGreaterThanOrEqual(44)
  if (shots) await phone.page.screenshot({ path: `${shots}/appearance-phone.png` })
  await phone.context.close()
  console.log('Terminal appearance passed: one look for every pane at once, a theme for one machine, spacing that keeps borders whole, one resize for each shell and no reconnection, and a phone.')
} finally { await browser.close() }

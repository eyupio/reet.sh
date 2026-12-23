// Search finds text as it is typed, or a pattern once its switch is on, on the screen and in earlier output. A pattern
// that is not valid says so and changes nothing. Synthetic answers, fixture socket.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace, terminalMachine } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173', shots = process.env.REET_UI_SCREENSHOTS
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const now = Date.now()
const session = { id: 's-log', agentId: 'a1', title: 'Tail the log', state: 'running', createdAt: now, updatedAt: now, exitCode: null, dir: '/home/dev' }
const LINES = ['error: one', 'an error: two', '日本 port 1234', 'a[0] = b[1]', 'last error', `${'x'.repeat(400)}9999`, 'ready> ']

async function open(options) {
  const sent = [], live = { sizes: 0 }
  const { page, context, errors } = await openWorkspace(browser, { sessionFocus: false, terminalStatus: active, terminalMachines: [terminalMachine('a1', 'studio', true)], ...options, routes: { '/api/v2/terminal/sessions': () => ({ sessions: [session] }), '/api/v2/terminal/commands': { commands: [] } } })
  await page.route('**/attachments', route => route.fulfill({ json: { ticket: 'fixture-ticket00000000000' } }))
  await page.route('**/history*', route => route.fulfill({ body: LINES.join('\n') }))
  await page.routeWebSocket('**/api/v2/terminal/socket', socket => socket.onMessage(message => {
    if (typeof message !== 'string') { sent.push(message.toString()); return }
    if (JSON.parse(message).type === 'resize') live.sizes++
    if (JSON.parse(message).ticket) { live.socket = socket; socket.send('{"type":"ready"}'); socket.send(Buffer.from(LINES.join('\r\n'))) }
  }))
  await page.goto(`${base}/sessions?agent=a1&session=s-log`)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state', 'live')
  await expect(page.locator('.xterm-rows')).toContainText('ready>')
  return { page, context, errors, sent, live }
}

try {
  if (shots) await mkdir(shots, { recursive: true })
  const { page, context, errors, sent, live } = await open({ width: 1360, height: 860, theme: 'dark' })
  const form = page.locator('.find'), says = form.getByRole('status'), box = page.getByLabel('Find in terminal')
  const pattern = form.getByRole('button', { name: 'Search by pattern' })
  /** The text under each mark, read by the columns it covers. */
  const marked = () => page.evaluate(() => {
    const screen = document.querySelector('.xterm-screen').getBoundingClientRect(), rows = [...document.querySelectorAll('.xterm-rows > div')]
    return [...document.querySelectorAll('.xterm-decoration')].map(el => el.getBoundingClientRect()).filter(r => r.width && r.height).map(r => {
      const row = rows.find(x => Math.abs(x.getBoundingClientRect().top - r.top) < 4), range = document.createRange(), walk = document.createTreeWalker(row, NodeFilter.SHOW_TEXT)
      let text = ''
      for (let node; (node = walk.nextNode());) for (let n = 0; n < node.length; n++) { range.setStart(node, n); range.setEnd(node, n + 1); const c = range.getBoundingClientRect(), mid = c.left + c.width / 2; if (mid > r.left && mid < r.right) text += node.data[n] }
      return text
    })
  })

  // The bar takes a row. The terminal's own search looks again once after a new size, which can move the match it is on,
  // so this types once that size has been sent, as a person's hands would.
  const sizes = live.sizes
  await page.getByRole('button', { name: 'Search', exact: true }).click()
  await expect.poll(() => live.sizes).toBe(sizes + 1)
  await expect(pattern).toHaveAttribute('aria-pressed', 'false')
  await box.fill('error')
  await expect(says).toHaveText('1 / 3')
  await form.getByRole('button', { name: 'Next match' }).click()
  await expect(says).toHaveText('2 / 3')
  // Off, a bracket is a letter.
  await box.fill('[')
  await expect(says).toHaveText(/\/ 2$/)

  await pattern.click()
  await expect(says).toHaveText('That pattern is not valid.')
  await expect.poll(marked).toEqual([])
  await expect(page.locator('.xterm-rows')).toContainText('a[0] = b[1]')
  await expect(box).toBeFocused()
  await box.fill('^error:')
  await expect(says).toHaveText('1 / 1')
  await expect.poll(marked).toEqual(['error:'])

  // A run is one match, a wide character does not push the mark along, and one that runs over a row is marked on both.
  await box.fill('\\d{3,}|x{390,}')
  await expect(says).toHaveText('1 / 3')
  await expect.poll(async () => (await marked())[0]).toBe('1234')
  expect((await marked()).slice(1).join('')).toBe(`${'x'.repeat(400)}9999`)
  if (shots) await page.screenshot({ path: `${shots}/search-pattern.png` })
  await box.press('Enter')
  await expect(says).toHaveText('2 / 3')
  await box.press('Shift+Enter')
  await expect(says).toHaveText('1 / 3')
  await form.getByRole('button', { name: 'Previous match' }).click()
  await expect(says).toHaveText('3 / 3')

  // New output is looked through too, and the place is kept.
  live.socket.send(Buffer.from('\r\nport 5555\r\nready> '))
  await expect(says).toHaveText('3 / 4')

  // Turned off just as output arrives, the pattern does not come back over the plain search.
  await box.fill('^(err)(or):')
  await expect(says).toHaveText('1 / 1')
  live.socket.send(Buffer.from('\r\nmore\r\nready> '))
  await pattern.click()
  await expect(says).toHaveText('No matches')
  await page.waitForTimeout(400)
  await expect(says).toHaveText('No matches')
  await pattern.click()

  // A pattern that can match nothing marks what it found, and ends.
  await box.fill('5*')
  await expect(says).toHaveText('1 / 1')
  await expect.poll(marked).toEqual(['5555'])
  await box.fill('^')
  await expect(says).toHaveText('No matches')
  await box.press('Escape')
  await expect(form).toHaveCount(0)
  await expect.poll(marked).toEqual([])

  // Earlier output has its own switch.
  await page.locator('.xterm-helper-textarea').focus()
  await page.keyboard.press('Shift+PageUp')
  const earlier = page.locator('.scrollback'), marks = () => earlier.locator('mark').allTextContents()
  await expect(earlier).toContainText('an error: two')
  await earlier.getByLabel('Find in earlier output').fill('error')
  await expect(earlier.locator('form')).toContainText('1 / 3')
  await earlier.getByRole('button', { name: 'Next output match' }).click()
  await expect(earlier.locator('form')).toContainText('2 / 3')
  await expect(earlier.locator('mark.current')).toHaveCount(1)
  const other = earlier.getByRole('button', { name: 'Search by pattern' })
  await expect(other).toHaveAttribute('aria-pressed', 'false')
  await other.click()
  await earlier.getByLabel('Find in earlier output').fill('^(err)(or):')
  await expect(earlier.locator('form')).toContainText('1 / 1')
  expect(await marks()).toEqual(['error:'])
  if (shots) await page.screenshot({ path: `${shots}/search-earlier.png` })
  await earlier.getByLabel('Find in earlier output').fill('(')
  await expect(earlier.locator('form')).toContainText('That pattern is not valid.')
  await expect(earlier).toContainText('an error: two')
  expect(sent).toEqual([])
  expect(errors).toEqual([])
  await context.close()

  // On a phone the field keeps room to type in beside the longest thing the bar says.
  const phone = await open({ width: 390, height: 844, theme: 'light', touch: true })
  await phone.page.getByRole('button', { name: 'Search', exact: true }).click()
  const small = phone.page.locator('.find')
  await small.getByRole('button', { name: 'Search by pattern' }).click()
  await phone.page.getByLabel('Find in terminal').fill('[')
  await expect(small).toContainText('That pattern is not valid.')
  expect((await phone.page.getByLabel('Find in terminal').boundingBox()).width).toBeGreaterThan(140)
  const close = await small.getByRole('button', { name: 'Close search' }).boundingBox()
  expect(close.x + close.width).toBeLessThanOrEqual(390)
  if (shots) await phone.page.screenshot({ path: `${shots}/search-phone.png` })
  await phone.page.getByRole('button', { name: 'Earlier output' }).click()
  const above = phone.page.locator('.scrollback')
  await above.getByRole('button', { name: 'Search by pattern' }).click()
  await above.getByLabel('Find in earlier output').fill('[')
  await expect(above).toContainText('That pattern is not valid.')
  expect((await above.getByLabel('Find in earlier output').boundingBox()).width).toBeGreaterThan(100)
  expect(await phone.page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
  expect(phone.errors).toEqual([])
  await phone.context.close()
  console.log('Terminal search passed: text by default, a pattern by its switch, on the screen and in earlier output, runs counted once, and a bad pattern said and harmless.')
} finally { await browser.close() }

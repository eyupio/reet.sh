// A web address printed in a terminal opens only on purpose: a click with Ctrl held asks first, naming where it goes, and
// the new tab has no way back to reet. A link a program hides under other text is not one. Synthetic answers, fixture socket.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace, terminalMachine } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173', shots = process.env.REET_UI_SCREENSHOTS
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const now = Date.now()
const session = { id: 's-log', agentId: 'a1', title: 'Tail the log', state: 'running', createdAt: now, updatedAt: now, exitCode: null, dir: '/home/dev' }
const LONG = `https://docs.example.test/${'part/'.repeat(24)}end`
// With mouse reports on, as tmux has them.
const SCREEN = ['\x1b[?1000h\x1b[?1006h', 'docs: https://docs.example.test/a?b=1.', 'bank: https://bank.test@evil.test/login', '\x1b]8;;https://hidden.example.test/\x1b\\press here\x1b]8;;\x1b\\', LONG, 'ready> '].join('\r\n')
const inputs = [], opened = [], sizes = []
const { page, context, errors } = await openWorkspace(browser, { width: 1360, height: 860, theme: 'dark', sessionFocus: false, terminalStatus: active, terminalMachines: [terminalMachine('a1', 'studio', true)], routes: { '/api/v2/terminal/sessions': () => ({ sessions: [session] }), '/api/v2/terminal/commands': { commands: [] } } })
await page.route('**/attachments', route => route.fulfill({ json: { ticket: 'fixture-ticket00000000000' } }))
await page.route('**/history*', route => route.fulfill({ body: 'https://docs.example.test/a?b=1\n' }))
await page.routeWebSocket('**/api/v2/terminal/socket', socket => socket.onMessage(message => {
  if (typeof message !== 'string') { inputs.push(message.toString()); return }
  if (JSON.parse(message).cols) sizes.push(message)
  if (JSON.parse(message).ticket) { socket.send('{"type":"ready"}'); socket.send(Buffer.from(SCREEN)) }
}))
await context.route('https://*.example.test/**', route => route.fulfill({ contentType: 'text/html', body: `<script>document.title = 'opener ' + (window.opener === null) + ' referrer ' + (document.referrer === '')</script>` }))
context.on('page', other => opened.push(other))

const ask = page.getByRole('dialog', { name: 'Open this link?' })
const underlined = () => page.locator('.xterm-rows span').evaluateAll(all => all.filter(el => getComputedStyle(el).textDecorationLine.includes('underline')).map(el => el.textContent).join(''))
/** The middle of the row that holds `text`, at the column where it starts. */
async function at(text, over = 3) {
  return page.evaluate(([text, over]) => {
    const row = [...document.querySelectorAll('.xterm-rows > div')].find(r => r.textContent.includes(text)), box = row.getBoundingClientRect()
    const cols = document.querySelector('.xterm-screen').getBoundingClientRect().width / Math.round(document.querySelector('.xterm-screen').getBoundingClientRect().width / 8.43)
    const range = document.createRange(), walk = document.createTreeWalker(row, NodeFilter.SHOW_TEXT)
    let seen = 0, target = row.textContent.indexOf(text) + over
    for (let node; (node = walk.nextNode()); seen += node.length) if (target < seen + node.length) { range.setStart(node, target - seen); range.setEnd(node, target - seen + 1); const r = range.getBoundingClientRect(); return { x: r.left + r.width / 2, y: box.top + box.height / 2, cols } }
    return null
  }, [text, over])
}
async function hover(text, over) { const p = await at(text, over); await page.mouse.move(p.x + 20, p.y); await page.mouse.move(p.x, p.y); return p }

try {
  if (shots) await mkdir(shots, { recursive: true })
  await page.goto(`${base}/sessions?agent=a1&session=s-log`)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state', 'live')
  await expect(page.locator('.xterm-rows')).toContainText('ready>')

  // A plain click is the shell's, and nothing is marked until Ctrl is held.
  let p = await hover('https://docs.example.test/a')
  await expect.poll(() => page.locator('.xterm').evaluate(el => el.closest('[title]')?.title)).toBe('Ctrl+click to open')
  expect(await underlined()).toBe('')
  await page.mouse.click(p.x, p.y)
  await page.waitForTimeout(200)
  await expect(ask).toHaveCount(0)

  await page.keyboard.down('Control')
  await expect.poll(underlined).toBe('https://docs.example.test/a?b=1')
  if (shots) await page.screenshot({ path: `${shots}/link-hover.png` })
  await page.keyboard.up('Control')
  await expect.poll(underlined).toBe('')
  await page.keyboard.down('Control')
  await page.mouse.click(p.x, p.y)
  await page.keyboard.up('Control')
  const before = sizes.length
  await expect(ask).toContainText('It opens docs.example.test in a new tab.')
  await expect(ask.locator('code')).toHaveText('https://docs.example.test/a?b=1')
  if (shots) await page.screenshot({ path: `${shots}/link-ask.png` })
  // Asking changes nothing behind the question: the page has no scrollbar to make room for, so the shell keeps its size.
  expect(await page.evaluate(() => document.documentElement.clientWidth)).toBe(1360)
  await page.waitForTimeout(300)
  expect(sizes.length).toBe(before)
  await ask.getByRole('button', { name: 'Cancel' }).click()
  await expect(ask).toHaveCount(0)
  await expect(page.locator('.xterm-helper-textarea')).toBeFocused()
  expect(opened).toEqual([])

  const follow = async (text, over) => { const p = await hover(text, over); await page.keyboard.down('Control'); await page.mouse.click(p.x, p.y); await page.keyboard.up('Control') }
  await follow('https://docs.example.test/a')
  await ask.getByRole('button', { name: 'Open link' }).click()
  await expect.poll(() => opened.length).toBe(1)
  await expect.poll(() => opened[0].title()).toBe('opener true referrer true')
  expect(opened[0].url()).toBe('https://docs.example.test/a?b=1')
  await opened[0].close()

  // The part before @ is not the site: the question names the one it opens.
  await follow('https://bank.test@evil', 12)
  await expect(ask).toContainText('It opens evil.test in a new tab.')
  await ask.getByRole('button', { name: 'Cancel' }).click()

  // One that runs on to the next row is whole, from the row it ends on too.
  await follow('/end', 1)
  await expect(ask.locator('code')).toHaveText(LONG)
  await ask.getByRole('button', { name: 'Cancel' }).click()

  // A link a program hides under other text is plain text.
  await follow('press here', 3)
  await page.waitForTimeout(200)
  await expect(ask).toHaveCount(0)
  expect(await underlined()).toBe('')

  // Nor does anything open over earlier output.
  await page.locator('.xterm-helper-textarea').focus()
  await page.keyboard.press('Shift+PageUp')
  await expect(page.locator('.scrollback')).toContainText('https://docs.example.test/a?b=1')
  await page.keyboard.down('Control')
  await page.mouse.click(p.x, p.y)
  await page.keyboard.up('Control')
  await page.waitForTimeout(200)
  await expect(ask).toHaveCount(0)
  expect(opened.length).toBe(1)
  // The shell was sent mouse reports only: no letter of any of this.
  expect(inputs.filter(text => !/^(\x1b\[<[\d;]+[Mm])+$/.test(text))).toEqual([])
  expect(errors).toEqual([])
  console.log('Terminal links passed: Ctrl and a click ask, the question names the site, a new tab with no way back, two rows as one, and nothing for a plain click, a hidden link or earlier output.')
} finally { await browser.close() }

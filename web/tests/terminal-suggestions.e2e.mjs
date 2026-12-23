// Inline command suggestions in a shell pane: what was typed here, saved commands and shell history. The rest of the
// first command is drawn after the cursor and the list sits above the prompt line; Tab or Right accepts, Escape
// dismisses, Up and Down belong to the list only while it is open, and the Appearance setting turns it off.
import { chromium, expect } from '@playwright/test'
import { active, openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY, run = name => !only || only === name
const now = Date.now()
const machine = { agentId: 'a1', host: 'studio', ready: true, serverEnabled: true, capabilities: { protocolVersion: 1, os: 'linux', osUser: 'sam', terminalEnabled: true, terminalControl: true, healthEnabled: true, readiness: 'ready', commandHistory: true } }
const session = { id: 'sh1', agentId: 'a1', title: 'Plain shell', state: 'running', tool: '', createdAt: now, updatedAt: now, exitCode: null }
const commands = [{ id: 'c1', name: 'Status', command: 'git status', description: '', revision: 1, createdAt: now, updatedAt: now }]
const history = { entries: [{ source: 'bash', command: 'git log --oneline' }], sources: [{ source: 'bash', available: true }], truncated: false, skipped: 0 }

async function open({ width, height, touch }) {
  const sent = []
  const { page, context, errors } = await openWorkspace(browser, { width, height, touch, theme: 'dark', sessionFocus: touch ? undefined : false, terminalStatus: active, terminalMachines: [machine], routes: {
    '/api/v2/machines/health': () => ({ serverNow: Date.now(), machines: [machine].map(m => ({ ...m, state: 'connected', connection: { connected: true, reportFresh: true, missedProbes: 0, reconnects: 0, path: 'direct' } })) }),
    '/api/v2/terminal/sessions': { sessions: [session] }, '/api/v2/folder-projects': { projects: [], savedWaiting: 0 },
    '/api/v2/terminal/commands': { commands }, '/api/v2/terminal/sessions/sh1/command-history': history,
    '/api/v2/terminal/worktrees/status': { path: '', branch: '', changed: 0, unpushed: 0, paths: [], unreferenced: 0, hidden: 0, nested: false, incomplete: false },
    '/api/v2/settings/yolo': { allowed: false },
  } })
  await page.route('**/attachments', route => route.fulfill({ json: { ticket: 'fixture-ticket00000000000' } }))
  await page.routeWebSocket('**/api/v2/terminal/socket', ws => { ws.onMessage(message => {
    if (typeof message !== 'string') { sent.push(Buffer.from(message).toString()); ws.send(Buffer.from(message)); return }
    const data = JSON.parse(message)
    if (data.ticket) { ws.send('{"type":"ready"}'); // A real session is a tmux client, which switches the browser terminal to its alternate screen first.
    ws.send(Buffer.from('\x1b[?1049h\x1b[H\x1b[2J' + 'Last login: Thu Dec 10\r\n'.repeat(40) + 'sam@studio:~$ ')) }
  }) })
  await page.goto(`${base}/sessions?agent=a1&session=sh1`)
  await expect(page.locator('.pane')).toHaveAttribute('data-connection-state', 'live')
  return { page, context, errors, sent }
}

const list = page => page.getByRole('listbox', { name: 'Command suggestions' })
const ghost = page => page.locator('.ghost')
// The list is over the prompt line, its bold text starts where the typed command starts, and the ghost begins in the cursor's cell.
async function expectPlaced(page, width) {
  const cursor = await page.locator('.xterm-cursor').first().boundingBox(), box = await list(page).boundingBox()
  expect(box.y + box.height).toBeLessThanOrEqual(cursor.y)
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(width)
  const typed = await list(page).locator('b').first().boundingBox(), rest = await ghost(page).boundingBox()
  expect(Math.abs(typed.x + typed.width - cursor.x)).toBeLessThan(2)
  expect(Math.abs(rest.x - cursor.x)).toBeLessThan(2)
  expect(Math.abs(rest.y - cursor.y)).toBeLessThan(2)
}

async function typeLine(page, text) {
  await page.locator('.xterm-helper-textarea').focus()
  await page.keyboard.type(text)
}

try {
  if (run('desktop')) {
    const { page, context, errors, sent } = await open({ width: 1360, height: 900, touch: false })

    await typeLine(page, 'git')
    await expect(list(page)).toBeVisible()
    // Saved and shell history, in source order after this pane (which has nothing yet), then the built-in commands up to eight.
    await expect(list(page).getByRole('option')).toHaveCount(8)
    await expect(list(page).getByRole('option').nth(0)).toContainText('git status')
    await expect(list(page).getByRole('option').nth(1)).toContainText('git log --oneline')
    await expect(list(page).getByRole('option').nth(0)).toContainText('Saved')
    await expect(list(page).getByRole('option').nth(1)).toContainText('History')
    // What was typed is bold in every row, and the rest of the first command follows the cursor.
    await expect(list(page).locator('b')).toHaveText(Array(8).fill('git'))
    await expect(ghost(page)).toHaveText(' status')
    await expectPlaced(page, 1360)

    // An arrow moves through the open list without reaching the shell.
    await page.keyboard.press('ArrowDown')
    await expect(list(page).getByRole('option').nth(0)).toHaveAttribute('aria-selected', 'true')
    await page.keyboard.press('ArrowDown')
    await expect(ghost(page)).toHaveText(' log --oneline')
    await page.keyboard.press('ArrowUp')
    await expect(ghost(page)).toHaveText(' status')
    expect(sent).toEqual(['g', 'i', 't'])

    // Tab takes the highlighted command: it completes the line with no Enter.
    await page.keyboard.press('Tab')
    await expect(list(page)).toHaveCount(0)
    await expect.poll(() => sent.slice(3).join('')).toBe(' status')
    expect(sent).not.toContain('\r')

    // Escape dismisses without sending anything.
    await page.keyboard.press('Control+u')
    await expect.poll(() => sent.join('')).toContain('\x15')
    await typeLine(page, 'git')
    await expect(list(page)).toBeVisible()
    const beforeEscape = sent.length
    await page.keyboard.press('Escape')
    await expect(list(page)).toHaveCount(0)
    await expect(ghost(page)).toHaveCount(0)
    expect(sent.length).toBe(beforeEscape)
    expect(sent).not.toContain('\r')

    // Once the list is closed, the arrows go to the terminal again (Bash history).
    await page.keyboard.press('ArrowDown')
    await expect.poll(() => sent.join('')).toContain('\x1b[B')

    // Right takes the command after the cursor, as Tab does, and is not sent to the shell.
    await page.keyboard.press('Control+u')
    await typeLine(page, 'git')
    await expect(ghost(page)).toHaveText(' status')
    const beforeRight = sent.length
    await page.keyboard.press('ArrowRight')
    await expect(list(page)).toHaveCount(0)
    await expect.poll(() => sent.slice(beforeRight).join('')).toBe(' status')

    // Appearance can turn suggestions off, and the choice is remembered.
    await page.getByRole('button', { name: 'Session actions', exact: true }).click()
    await page.getByRole('dialog', { name: 'Session actions', exact: true }).getByRole('button', { name: 'Appearance', exact: true }).click()
    const toggle = page.getByRole('checkbox', { name: 'Suggest commands as I type' })
    await expect(toggle).toBeChecked()
    await toggle.uncheck()
    await page.getByRole('button', { name: 'Close Terminal appearance' }).click()
    await page.locator('.xterm-helper-textarea').focus()
    await page.keyboard.press('Control+u')
    await typeLine(page, 'git')
    await page.waitForTimeout(500)
    await expect(list(page)).toHaveCount(0)
    expect(await page.evaluate(() => localStorage.getItem('reet-terminal-suggest'))).toBe('0')
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('phone')) {
    const { page, context, errors } = await open({ width: 390, height: 844, touch: true })
    await typeLine(page, 'git')
    await expect(list(page)).toBeVisible()
    // On a touch screen the suggestions are a row of 44 px chips laid over the screen's edge away from the cursor: they
    // never cover the line being typed, with or without the on-screen keyboard shrinking the page, and no text trails the cursor.
    const apart = async () => {
      const cursor = await page.locator('.xterm-cursor').first().boundingBox(), box = await list(page).boundingBox()
      expect(box.x).toBeGreaterThanOrEqual(0)
      expect(box.x + box.width).toBeLessThanOrEqual(390)
      expect(box.y + box.height <= cursor.y || cursor.y + cursor.height <= box.y).toBe(true)
    }
    for (const option of await list(page).getByRole('option').all()) expect((await option.boundingBox()).height).toBeGreaterThanOrEqual(44)
    await expect(ghost(page)).toHaveCount(0)
    await apart()
    await page.setViewportSize({ width: 390, height: 500 })
    await expect(async () => { await apart() }).toPass()
    await page.keyboard.press('Tab')
    await expect(list(page)).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }
} finally {
  await browser.close()
}

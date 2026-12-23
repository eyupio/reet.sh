// The open session tabs come back after a reload, in order, and only the session in the address connects. What is kept is
// IDs, for this browser tab. Synthetic answers, fixture socket.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace, terminalMachine } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173', shots = process.env.REET_UI_SCREENSHOTS
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const now = Date.now()
const shell = (id, title) => ({ id, agentId: 'a1', title, state: 'running', createdAt: now, updatedAt: now, exitCode: null, dir: '/home/dev' })
let sessions = [shell('s-api', 'api server'), shell('s-log', 'Tail the log'), shell('s-db', 'database')], denied = false, tickets = []
const { page, errors } = await openWorkspace(browser, { width: 1360, height: 860, theme: 'dark', sessionFocus: false, terminalStatus: active, terminalMachines: [terminalMachine('a1', 'studio', true)], routes: { '/api/v2/terminal/commands': { commands: [] }, '/api/v2/terminal/sessions': () => denied ? { status: 403, json: { error: 'No terminal access.' } } : { sessions } } })
await page.route('**/attachments', route => { tickets.push(route.request().url().match(/sessions\/([^/]+)\//)[1]); return route.fulfill({ json: { ticket: 'fixture-ticket00000000000' } }) })
await page.routeWebSocket('**/api/v2/terminal/socket', socket => socket.onMessage(message => {
  if (typeof message === 'string' && JSON.parse(message).ticket) { socket.send('{"type":"ready"}'); socket.send(Buffer.from('ready> ')) }
}))
const strip = page.getByRole('navigation', { name: 'Open sessions' }), names = () => strip.locator('a.tab').evaluateAll(all => all.map(a => a.title))
const kept = () => page.evaluate(() => Object.entries(sessionStorage).filter(([key]) => key.startsWith('reet-session-tabs:')))
const live = () => expect(page.locator('.pane')).toHaveAttribute('data-connection-state', 'live')
const choose = async (machineRow) => { await page.getByRole('button', { name: `Open ${machineRow}`, exact: true }).click(); await live() }

try {
  if (shots) await mkdir(shots, { recursive: true })
  await page.goto(`${base}/sessions?agent=a1&session=s-log`)
  await live()
  await choose('database'); await choose('api server')
  await expect.poll(names).toEqual(['Tail the log', 'database', 'api server'])

  tickets = []
  await page.reload()
  await live()
  await expect.poll(names).toEqual(['Tail the log', 'database', 'api server'])
  await expect(strip.locator('a.tab[aria-current=page]')).toHaveAttribute('title', 'api server')
  await page.waitForTimeout(300)
  expect(tickets).toEqual(['s-api'])
  // IDs and nothing else, under this account.
  const [[key, value]] = await kept()
  expect(key).toMatch(/^reet-session-tabs:\d+$/)
  expect(JSON.parse(value)).toEqual(['s-log', 's-db', 's-api'])

  // With no session in the address the tabs are still there, and nothing connects until one is chosen.
  tickets = []
  await page.goto(`${base}/sessions`)
  await expect.poll(names).toEqual(['Tail the log', 'database', 'api server'])
  await expect(page.getByRole('heading', { name: 'Sessions', level: 1 })).toBeVisible()
  await page.waitForTimeout(300)
  expect(tickets).toEqual([])
  if (shots) await page.screenshot({ path: `${shots}/tabs-start.png` })
  await strip.locator('a.tab').nth(1).click()
  await live()
  expect(tickets).toEqual(['s-db'])

  // One that has gone is dropped, without a word.
  sessions = sessions.filter(s => s.id !== 's-log')
  await page.reload()
  await live()
  await expect.poll(names).toEqual(['database', 'api server'])
  await expect.poll(async () => JSON.parse((await kept())[0][1])).toEqual(['s-db', 's-api'])
  expect(errors).toEqual([])

  // An account that lost terminal access keeps nothing new.
  await page.evaluate(() => sessionStorage.clear())
  denied = true
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Terminal access unavailable' })).toBeVisible()
  expect(await kept()).toEqual([])
  console.log('Session tabs passed: back after a reload in order, one connection, IDs only, a gone session dropped, and nothing kept without access.')
} finally { await browser.close() }

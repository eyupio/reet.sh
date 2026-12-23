// Touch screens wider than a phone held upright: a phone held sideways (844 × 390), a tablet upright (820 × 1180) and a
// tablet held sideways (1180 × 820). The phone rules stop at 560 and 650 px and the tablet rules stopped at 1099 px, so
// these three fell between them: fields under 16 px (a touch browser zooms the page in to one the moment it takes focus)
// and controls under 44 px. Synthetic API answers; nothing is started on a machine.
// Run against `npm --prefix web run preview -- --host 127.0.0.1 --port 4173` after `npm --prefix web run build`.
// REET_E2E_ONLY=<section> runs one section, so each can be watched failing before its fix.
import { chromium, expect } from '@playwright/test'
import { installApi, LONGHOST } from './helpers/longtext.mjs'
import { openMachine, active, openWorkspace, terminalMachine } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name
const SIZES = [[844, 390], [820, 1180], [1180, 820]]
const signedOut = { mode: 'accounts', setupRequired: false, bootstrapRequired: false, signupEnabled: true, supportDesk: true, user: null }

async function touchPage(width, height, options = {}) {
  const context = await browser.newContext({ viewport: { width, height }, hasTouch: true, isMobile: true })
  const page = await context.newPage()
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  await installApi(page, options)
  return { context, page, errors }
}
const fontSize = field => field.evaluate(el => parseFloat(getComputedStyle(el).fontSize))
const height = async control => { await control.scrollIntoViewIfNeeded(); return (await control.boundingBox()).height }
const fits = page => page.evaluate(() => [document.documentElement.scrollWidth <= innerWidth, visualViewport.scale])

try {
  // Signing in: the two fields are 16 px, and Forgot password is a finger-sized target.
  if (run('sign in')) for (const [width, h] of SIZES) {
    const { context, page, errors } = await touchPage(width, h, { status: signedOut })
    await page.goto(`${base}/signin`)
    const what = `${width} × ${h} sign in`
    for (const field of [page.getByLabel('Email', { exact: true }), page.getByLabel('Password', { exact: true })]) {
      await expect(field).toBeVisible()
      expect(await fontSize(field), `${what}: a 16 px field`).toBeGreaterThanOrEqual(16)
      expect(await height(field), `${what}: a 44 px field`).toBeGreaterThanOrEqual(44)
    }
    expect(await height(page.locator('summary', { hasText: 'Forgot password?' })), `${what}: Forgot password`).toBeGreaterThanOrEqual(44)
    expect(await height(page.getByRole('button', { name: 'Sign in', exact: true })), `${what}: Sign in`).toBeGreaterThanOrEqual(44)
    expect(await fits(page), what).toEqual([true, 1])
    expect(errors).toEqual([])
    await context.close()
  }

  // Finding things: Home's board search and sort, the Machines search and Jump are 16 px, wherever Jump sits (in the top
  // bar on a tablet held sideways, under it when opened on the other two).
  if (run('fields')) for (const [width, h] of SIZES) {
    const { context, page, errors } = await touchPage(width, h)
    const what = `${width} × ${h}`
    await page.goto(`${base}/`)
    const board = page.getByRole('searchbox', { name: 'Search sessions' })
    await expect(board).toBeVisible()
    expect(await fontSize(board), `${what}: Home's board search`).toBeGreaterThanOrEqual(16)
    expect(await fontSize(page.getByRole('combobox', { name: 'Sort sessions' })), `${what}: Home's sort`).toBeGreaterThanOrEqual(16)
    const opener = page.getByRole('button', { name: 'Jump to a session, project, skill or machine' })
    if (await opener.isVisible()) await opener.click()
    const jump = page.getByRole('combobox', { name: 'Jump to a session, project, skill or machine' })
    await expect(jump).toBeVisible()
    expect(await fontSize(jump), `${what}: Jump`).toBeGreaterThanOrEqual(16)
    await page.goto(`${base}/machines`)
    const machines = page.getByPlaceholder('Search machines or skills')
    await expect(machines).toBeVisible()
    expect(await fontSize(machines), `${what}: the Machines search`).toBeGreaterThanOrEqual(16)
    // The folds on the Machines page open under a finger: a failed update's steps, the Projects fold and maintenance.
    const card = page.getByRole('article', { name: LONGHOST })
    await openMachine(card, 'Overview')
    for (const [name, fold] of [['Show the steps', card.locator('summary', { hasText: 'Show the steps' })], ['Projects', page.locator('summary', { hasText: /^Projects$/ })], ['Advanced machine maintenance', page.locator('summary', { hasText: 'Advanced machine maintenance' })]])
      expect(await height(fold), `${what}: ${name}`).toBeGreaterThanOrEqual(44)
    expect(await fits(page), what).toEqual([true, 1])
    expect(errors).toEqual([])
    await context.close()
  }

  // Activity's filters are finger-sized.
  if (run('activity')) for (const [width, h] of SIZES) {
    const { context, page, errors } = await touchPage(width, h)
    await page.goto(`${base}/activity`)
    const filters = page.getByRole('group', { name: 'Filter activity' }).getByRole('button')
    await expect(filters.first()).toBeVisible()
    for (const filter of await filters.all()) expect(await height(filter), `${width} × ${h}: Activity filter ${await filter.innerText()}`).toBeGreaterThanOrEqual(44)
    expect(errors).toEqual([])
    await context.close()
  }

  // A tablet held sideways is wider than 1099 px, where the session workspace's tablet rule used to stop: its toolbar and
  // the sessions panel beside the session keep 44 px targets up to 1366 px, as an upright tablet's do.
  if (run('workspace')) for (const [width, h] of [[820, 1180], [1180, 820], [1366, 1024]]) {
    const { context, page, errors } = await openWorkspace(browser, { width, height: h, touch: true, terminalStatus: active, terminalMachines: [terminalMachine('a1', 'studio', true)],
      routes: { '/api/v2/terminal/sessions': { sessions: [{ id: 'session-shell-0000001', agentId: 'a1', title: 'Shell', state: 'running', createdAt: 1, updatedAt: 1, exitCode: null }] } } })
    await page.goto(`${base}/sessions?agent=a1&session=session-shell-0000001`)
    const panel = page.locator('.session-sidebar')
    await expect(panel).toBeVisible()
    const what = `${width} × ${h} workspace`
    const toolbar = await page.locator('.workspace-toolbar button:visible').all()
    expect(toolbar.length, `${what}: toolbar buttons`).toBeGreaterThanOrEqual(3)
    for (const [name, control] of [['Refresh status', panel.getByRole('button', { name: 'Refresh status' })], ['Manage machines', panel.getByRole('link', { name: /^Manage machines/ })],
      ['Your sessions', panel.locator('button.fold').first()], ...toolbar.map((button, i) => [`toolbar button ${i + 1}`, button])]) {
      await expect(control, `${what}: ${name}`).toBeVisible()
      expect(await height(control), `${what}: ${name}`).toBeGreaterThanOrEqual(44)
    }
    expect(await fits(page), what).toEqual([true, 1])
    expect(errors).toEqual([])
    await context.close()
  }
  console.log('Tablet: on a phone held sideways and a tablet either way, sign-in, Home, Jump and Machines fields are 16 px, Forgot password, the Machines folds and Activity filters are 44 px, and the session workspace keeps 44 px targets up to 1366 px.')
} finally { await browser.close() }

// Account → MCP access: the connected clients in one panel, with a count,
// search, kind chips, the existing connection actions and the switch that
// lets a management connection approve Factory merges, and the one that lets
// it choose the crew for Factory work, and the one that lets it answer stage
// agents and decide deliveries.
import { chromium, expect } from '@playwright/test'
import { openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const now = Date.now()
const DAY = 86_400_000
const makeState = () => {
  let connections = [
    { id: 1, name: 'Claude Desktop', scope: 'write', enabled: true, kind: 'oauth', createdAt: now - 5 * DAY, expiresAt: now + 25 * DAY, lastUsedAt: now - 3_600_000, approveMerges: false, chooseCrew: false, factoryDecisions: false, controlFactory: false },
    { id: 2, name: 'Laptop scanner', scope: 'read', enabled: true, kind: 'bearer', createdAt: now - 2 * DAY, expiresAt: now + 28 * DAY, lastUsedAt: now - DAY, approveMerges: false, chooseCrew: false, factoryDecisions: false, controlFactory: false },
    { id: 3, name: 'Old phone', scope: 'read', enabled: false, kind: 'bearer', createdAt: now - 10 * DAY, expiresAt: now + 20 * DAY, lastUsedAt: now - 5 * DAY, approveMerges: false, chooseCrew: false, factoryDecisions: false, controlFactory: false },
  ]
  const state = { failing: false, sent: [] }
  const access = () => ({ enabled: true, browserEnabled: false, browserScope: 'read', canWrite: true, endpoint: 'https://reet.example.test/mcp', connections })
  return {
    routes: {
      '/api/v2/mcp': request => {
        if (request.method() === 'PATCH') return access()
        return access()
      },
      '/api/v2/mcp/connections/1': request => {
        const body = request.postDataJSON()
        state.sent.push(body)
        if (state.failing) return { status: 500, json: { error: 'could not save the connection' } }
        connections = connections.map((connection) => connection.id === 1 ? { ...connection, ...(body.enabled === undefined ? {} : { enabled: body.enabled }), ...(body.approveMerges === undefined ? {} : { approveMerges: body.approveMerges }), ...(body.chooseCrew === undefined ? {} : { chooseCrew: body.chooseCrew }), ...(body.factoryDecisions === undefined ? {} : { factoryDecisions: body.factoryDecisions }) } : connection)
        return access()
      },
    },
    state,
  }
}
const shots = process.env.REET_CREW_SHOTS
const open = async options => {
  const made = makeState()
  return { ...await openWorkspace(browser, { width: 1440, routes: made.routes, ...options }), api: made.state }
}
const panel = page => page.getByRole('region', { name: 'Connected clients' })
const count = page => panel(page).getByRole('status').first()
const scope = (page, name) => page.getByRole('group', { name: 'Show connections' }).getByRole('button', { name })

try {
  if (run('counts and search')) {
    const { context, page, errors } = await open({})
    await page.goto(`${base}/account/mcp`)
    await expect(count(page)).toHaveText('3 connections')
    await expect(scope(page, /^All/)).toHaveText(/All\s*3/)
    await expect(scope(page, /^OAuth/)).toHaveText(/OAuth\s*1/)
    await expect(scope(page, /^Bearer token/)).toHaveText(/Bearer token\s*2/)

    await page.getByLabel('Search connections').fill('laptop')
    await expect(count(page)).toHaveText('1 of 3 connections')
    await expect(scope(page, /^OAuth/)).toHaveText(/OAuth\s*0/)
    await expect(scope(page, /^Bearer token/)).toHaveText(/Bearer token\s*1/)
    await expect(page.getByText('Laptop scanner', { exact: true })).toBeVisible()
    await expect(page.getByText('Claude Desktop', { exact: true })).toHaveCount(0)

    await page.getByLabel('Search connections').fill('nowt')
    await expect(count(page)).toHaveText('0 of 3 connections')
    await expect(page.getByRole('heading', { name: 'No connection matches that search or kind.' })).toBeVisible()
    await page.getByRole('button', { name: 'Clear filters' }).click()
    await expect(count(page)).toHaveText('3 connections')

    await scope(page, /^OAuth/).click()
    await expect(count(page)).toHaveText('1 of 3 connections')
    await expect(page.getByText('Claude Desktop', { exact: true })).toBeVisible()
    await expect(page.getByText('Laptop scanner', { exact: true })).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('pause')) {
    const { context, page, errors } = await open({})
    await page.goto(`${base}/account/mcp`)
    const row = panel(page).getByRole('listitem').filter({ hasText: 'Claude Desktop' })
    await row.getByRole('button', { name: 'Pause' }).click()
    await expect(page.getByText('Connection paused.', { exact: true })).toBeVisible()
    await expect(row.getByRole('button', { name: 'Resume' })).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('merge approval')) {
    const { context, page, errors, api } = await open({})
    await page.goto(`${base}/account/mcp`)
    const row = panel(page).getByRole('listitem').filter({ hasText: 'Claude Desktop' })
    const box = row.getByRole('checkbox', { name: 'May approve Factory merges' })
    // Off until the person allows it, and only a management connection has the switch.
    await expect(box).not.toBeChecked()
    await expect(box).toHaveAccessibleDescription('Turn this on only for a client you trust: an agent using this connection could then approve its own work.')
    await expect(panel(page).getByRole('checkbox', { name: 'May approve Factory merges' })).toHaveCount(1)
    // The keyboard reaches it and switches it.
    await box.focus()
    await page.keyboard.press('Space')
    await expect(page.getByText('This connection may now approve Factory merges.', { exact: true })).toBeVisible()
    await expect(box).toBeChecked()
    expect(api.sent).toEqual([{ approveMerges: true }])
    // A change that was not saved is not left looking made.
    api.failing = true
    await box.click()
    await expect(page.getByRole('alert')).toContainText('could not save the connection')
    await expect(box).toBeChecked()
    api.failing = false
    await box.click()
    await expect(page.getByText('This connection may no longer approve Factory merges.', { exact: true })).toBeVisible()
    await expect(box).not.toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('crew choice')) {
    for (const [width, theme] of [[1440, 'light'], [390, 'dark']]) {
      const { context, page, errors, api } = await open({ width, height: width < 500 ? 844 : 1000, theme, touch: width < 500 })
      await page.goto(`${base}/account/mcp`)
      const row = panel(page).getByRole('listitem').filter({ hasText: 'Claude Desktop' })
      const box = row.getByRole('checkbox', { name: 'May choose the crew for Factory work' })
      // Off until the person allows it, beside the merge switch, and only a management connection has it.
      await expect(box).not.toBeChecked()
      await expect(box).toHaveAccessibleDescription('When this connection starts Factory work, the crew its work order names is applied. It can also change the agent, model and effort of a stage that has not started, and choose or remove a stage’s skills. Agents, models and efforts must be ones the project’s machine can run. Your saved crew is never changed.')
      await expect(panel(page).getByRole('checkbox', { name: 'May choose the crew for Factory work' })).toHaveCount(1)
      const merge = await row.getByRole('checkbox', { name: 'May approve Factory merges' }).boundingBox(), crew = await box.boundingBox()
      expect(crew.y).toBeGreaterThan(merge.y)
      if (width < 500) expect((await page.locator('label', { hasText: 'May choose the crew for Factory work' }).boundingBox()).height).toBeGreaterThanOrEqual(44)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
      await box.focus()
      await page.keyboard.press('Space')
      await expect(page.getByText('This connection may now choose the crew for Factory work.', { exact: true })).toBeVisible()
      await expect(box).toBeChecked()
      expect(api.sent).toEqual([{ chooseCrew: true }])
      // The merge switch is its own: turning this on leaves it off.
      await expect(row.getByRole('checkbox', { name: 'May approve Factory merges' })).not.toBeChecked()
      if (shots) { await box.scrollIntoViewIfNeeded(); await page.mouse.move(0, 0); await page.screenshot({ path: `${shots}/mcp-crew-switch-${width}-${theme}.png` }) }
      // A change that was not saved is not left looking made.
      api.failing = true
      await box.click()
      await expect(page.getByRole('alert')).toContainText('could not save the connection')
      await expect(box).toBeChecked()
      api.failing = false
      await box.click()
      await expect(page.getByText('This connection may no longer choose the crew for Factory work.', { exact: true })).toBeVisible()
      await expect(box).not.toBeChecked()
      expect(api.sent.at(-1)).toEqual({ chooseCrew: false })
      expect(errors).toEqual([])
      await context.close()
    }
  }

  if (run('factory decisions')) {
    const { context, page, errors, api } = await open({})
    await page.goto(`${base}/account/mcp`)
    const row = panel(page).getByRole('listitem').filter({ hasText: 'Claude Desktop' })
    const box = row.getByRole('checkbox', { name: 'May answer stage agents and decide deliveries' })
    // Off until the person allows it, beside the merge switch, and only on a management connection.
    await expect(box).not.toBeChecked()
    await expect(box).toHaveAccessibleDescription('Turn this on only for a client you trust: it could then allow what a stage agent asks to run on your machine, answer its questions and accept its work for you.')
    await expect(panel(page).getByRole('checkbox', { name: 'May answer stage agents and decide deliveries' })).toHaveCount(1)
    await box.focus()
    await page.keyboard.press('Space')
    await expect(page.getByText('This connection may now answer stage agents and decide deliveries.', { exact: true })).toBeVisible()
    await expect(box).toBeChecked()
    // It is its own permission: the merge switch stays as it was.
    await expect(row.getByRole('checkbox', { name: 'May approve Factory merges' })).not.toBeChecked()
    expect(api.sent).toEqual([{ factoryDecisions: true }])
    api.failing = true
    await box.click()
    await expect(page.getByRole('alert')).toContainText('could not save the connection')
    await expect(box).toBeChecked()
    api.failing = false
    await box.click()
    await expect(page.getByText('This connection may no longer answer stage agents or decide deliveries.', { exact: true })).toBeVisible()
    await expect(box).not.toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }

  // Pictures for a person to look at, when a folder is given for them.
  if (process.env.REET_E2E_SHOTS && run('shots')) {
    for (const [name, options] of [['desktop-light', { width: 1440, height: 900 }], ['phone-dark', { width: 390, height: 844, touch: true, theme: 'dark' }]]) {
      const { context, page } = await open(options)
      await page.goto(`${base}/account/mcp`)
      await panel(page).getByRole('checkbox', { name: 'May answer stage agents and decide deliveries' }).scrollIntoViewIfNeeded()
      await page.screenshot({ path: `${process.env.REET_E2E_SHOTS}/account-mcp-${name}.png` })
      await context.close()
    }
  }

  if (run('phone')) {
    for (const width of [390, 320]) {
      const { context, page, errors } = await open({ width, height: 812, touch: true })
      await page.goto(`${base}/account/mcp`)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `document width at ${width}px`).toBe(true)
      const search = await page.getByLabel('Search connections').boundingBox()
      expect(search.height, `search height at ${width}px`).toBeGreaterThanOrEqual(44)
      for (const name of [/^All/, /^OAuth/, /^Bearer token/]) {
        const box = await scope(page, name).boundingBox()
        expect(box.height, `scope height at ${width}px`).toBeGreaterThanOrEqual(44)
      }
      const merges = await page.locator('label', { hasText: 'May approve Factory merges' }).boundingBox()
      expect(merges.height, `merge approval height at ${width}px`).toBeGreaterThanOrEqual(44)
      const decisions = await page.locator('label', { hasText: 'May answer stage agents and decide deliveries' }).boundingBox()
      expect(decisions.height, `Factory decisions height at ${width}px`).toBeGreaterThanOrEqual(44)
      expect(errors).toEqual([])
      await context.close()
    }
  }
} finally {
  await browser.close()
}
console.log('Account MCP access: one client panel, honest kind counts, search, pause, merge approval, crew choice, Factory decisions and a phone layout.')

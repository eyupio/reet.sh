// Account → MCP access: the connected clients in one panel, with a count,
// search, kind chips, the existing connection actions and the switch that
// lets a management connection approve Factory merges, and the one that lets
// it choose the crew for Factory work, and the one that lets it answer stage
// agents and decide deliveries, and the one that lets it stop a Factory worker
// nothing follows.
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
    { id: 1, name: 'Claude Desktop', scope: 'write', enabled: true, kind: 'oauth', createdAt: now - 5 * DAY, expiresAt: now + 25 * DAY, lastUsedAt: now - 3_600_000, lastClient: 'Claude Desktop 0.9', approveMerges: false, chooseCrew: false, factoryDecisions: false, controlFactory: false, stopWorkers: false },
    { id: 2, name: 'Laptop scanner', scope: 'read', enabled: true, kind: 'bearer', createdAt: now - 2 * DAY, expiresAt: now + 28 * DAY, lastUsedAt: now - DAY, lastClient: '', approveMerges: false, chooseCrew: false, factoryDecisions: false, controlFactory: false, stopWorkers: false },
    { id: 3, name: 'Old phone', scope: 'read', enabled: false, kind: 'bearer', createdAt: now - 10 * DAY, expiresAt: now + 20 * DAY, lastUsedAt: now - 5 * DAY, lastClient: 'Cursor 0.50', approveMerges: false, chooseCrew: false, factoryDecisions: false, controlFactory: false, stopWorkers: false },
  ]
  const state = { failing: false, sent: [] }
  let factory = { approveMerges: false, chooseCrew: false, factoryDecisions: false, controlFactory: false, stopWorkers: false }
  const access = () => ({ factory, enabled: true, browserEnabled: false, browserScope: 'read', canWrite: true, endpoint: 'https://reet.example.test/mcp', connections })
  return {
    routes: {
      '/api/v2/mcp': request => {
        if (request.method() === 'PATCH') {
          const body = request.postDataJSON()
          state.sent.push(body)
          if (state.failing) return { status: 500, json: { error: 'could not save the connection' } }
          if (body.factory) factory = body.factory
        }
        return access()
      },
      '/api/v2/mcp/test': () => ({ ok: true, message: 'The MCP service is on and answering for your account. Your client still has to reach the URL above.' }),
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
    await expect(panel(page).getByText('Laptop scanner', { exact: true })).toBeVisible()
    await expect(panel(page).getByText('Claude Desktop', { exact: true })).toHaveCount(0)

    await page.getByLabel('Search connections').fill('nowt')
    await expect(count(page)).toHaveText('0 of 3 connections')
    await expect(page.getByRole('heading', { name: 'No connection matches that search or kind.' })).toBeVisible()
    await page.getByRole('button', { name: 'Clear filters' }).click()
    await expect(count(page)).toHaveText('3 connections')

    await scope(page, /^OAuth/).click()
    await expect(count(page)).toHaveText('1 of 3 connections')
    await expect(panel(page).getByText('Claude Desktop', { exact: true })).toBeVisible()
    await expect(panel(page).getByText('Laptop scanner', { exact: true })).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('YOLO permission')) {
    for (const [width, theme] of [[1440, 'light'], [390, 'dark']]) {
      const { context, page, api, errors } = await open({ width, theme, touch: width < 500 })
      await page.goto(`${base}/account/mcp`)
      await page.getByRole('button', { name: 'Manage', exact: true }).first().click()
      const edit = page.locator('.edit-form')
      const mode = edit.locator('select[aria-label="Connection YOLO permission"]')
      await expect(mode).toHaveValue('off')
      await mode.selectOption('full')
      await expect(edit).toContainText('stop and close')
      await expect(edit).toContainText('default to YOLO')
      await mode.selectOption('allow')
      await expect(edit).toContainText('without asking you again')
      await mode.selectOption('ask')
      await expect(edit).toContainText('Reet cannot verify that conversation')
      await edit.getByRole('button', { name: 'Save changes' }).click()
      await expect.poll(() => api.sent.at(-1)?.yoloPermission).toBe('ask')
      expect(errors).toEqual([])
      await context.close()
    }
  }

  if (run('connect card')) {
    for (const [width, theme] of [[1440, 'light'], [1440, 'dark'], [390, 'light'], [390, 'dark']]) {
      const { context, page, errors } = await open({ width, height: width < 500 ? 844 : 1000, theme, touch: width < 500 })
      await page.goto(`${base}/account/mcp`)
      const picker = page.getByRole('group', { name: 'Choose your MCP client' })
      for (const name of ['Claude Code', 'Claude Desktop', 'Cursor', 'VS Code', 'Generic JSON']) {
        await expect(picker.getByRole('button', { name })).toBeVisible()
        if (width < 500) expect((await picker.getByRole('button', { name }).boundingBox()).height).toBeGreaterThanOrEqual(44)
      }
      await picker.getByRole('button', { name: 'Cursor' }).click()
      await expect(page.locator('.config-block pre')).toContainText('https://reet.example.test/mcp')
      await expect(page.locator('.client-config')).toContainText('~/.cursor/mcp.json')
      const test = page.getByRole('button', { name: 'Test connection' })
      if (width < 500) expect((await test.boundingBox()).height).toBeGreaterThanOrEqual(44)
      await test.click()
      await expect(page.getByText('✓ The MCP service is on and answering for your account. Your client still has to reach the URL above.', { exact: true })).toBeVisible()
      await expect(page.getByText('Client: Claude Desktop 0.9', { exact: false })).toBeVisible()
      await page.getByRole('button', { name: 'Manage', exact: true }).first().click()
      const edit = page.locator('.edit-form')
      await expect(edit).toContainText('read their messages and send follow-ups')
      await expect(edit).toContainText('YOLO access')
      await expect(edit).toContainText('This client cannot turn on YOLO.')
      await expect(page.getByText('Client: not seen yet', { exact: false })).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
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

  if (run('factory access')) {
    for (const [width, theme] of [[1440, 'light'], [390, 'dark']]) {
      const { context, page, errors, api } = await open({ width, height: width < 500 ? 844 : 1000, theme, touch: width < 500 })
      await page.goto(`${base}/account/mcp`)
      const section = page.getByRole('region', { name: 'Factory access' })
      const names = ['May control Factory outcomes', 'May choose the crew for Factory work', 'May answer stage agents and decide deliveries', 'May approve Factory merges', 'May stop Factory workers']
      // The switches are the account's, once each, and not on any connection.
      for (const name of names) {
        await expect(section.getByRole('checkbox', { name })).not.toBeChecked()
        await expect(page.getByRole('checkbox', { name })).toHaveCount(1)
        await expect(panel(page).getByRole('checkbox', { name })).toHaveCount(0)
        if (width < 500) expect((await page.locator('label', { hasText: name }).boundingBox()).height).toBeGreaterThanOrEqual(44)
      }
      await expect(section.getByRole('checkbox', { name: 'May approve Factory merges' })).toHaveAccessibleDescription('Turn this on only for clients you trust: an agent could then approve its own work.')
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
      // The keyboard reaches one and saves it with the others as they were.
      const merges = section.getByRole('checkbox', { name: 'May approve Factory merges' })
      await merges.focus()
      await page.keyboard.press('Space')
      await expect(page.getByText('Connections may now approve Factory merges.', { exact: true })).toBeVisible()
      await expect(merges).toBeChecked()
      expect(api.sent).toEqual([{ factory: { approveMerges: true, chooseCrew: false, factoryDecisions: false, controlFactory: false, stopWorkers: false } }])
      await expect(section.getByRole('checkbox', { name: 'May control Factory outcomes' })).not.toBeChecked()
      // A change that was not saved is not left looking made.
      api.failing = true
      await merges.click()
      await expect(page.getByRole('alert')).toContainText('could not save the connection')
      await expect(merges).toBeChecked()
      api.failing = false
      await merges.click()
      await expect(page.getByText('Connections may no longer approve Factory merges.', { exact: true })).toBeVisible()
      await expect(merges).not.toBeChecked()
      // Stopping a worker has its own switch, saved with the others as they are.
      const stop = section.getByRole('checkbox', { name: 'May stop Factory workers' })
      await expect(stop).toHaveAccessibleDescription(/end the session of a pipeline nothing follows/)
      await stop.click()
      await expect(page.getByText('Connections may now stop Factory workers.', { exact: true })).toBeVisible()
      await expect(stop).toBeChecked()
      expect(api.sent.at(-1)).toEqual({ factory: { approveMerges: false, chooseCrew: false, factoryDecisions: false, controlFactory: false, stopWorkers: true } })
      await expect(merges).not.toBeChecked()
      expect(errors).toEqual([])
      await context.close()
    }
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

  // What a connection's agent gets, and what the connection itself can see and not do. Not for an account that only looks.
  if (run('project variables')) {
    const { context, page, errors } = await open({})
    await page.goto(`${base}/account/mcp`)
    const section = page.getByRole('region', { name: 'Project variables' })
    await expect(section).toContainText('An agent that a Read & manage connection starts gets its project’s variables')
    await expect(section).toContainText('No connection can add, replace or remove one, or ask reet for its value.')
    await expect(section).toContainText('Any connection can read a variable’s name and sites in Activity')
    expect(errors).toEqual([])
    await context.close()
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
      const stop = await page.locator('label', { hasText: 'May stop Factory workers' }).boundingBox()
      expect(stop.height, `stop workers height at ${width}px`).toBeGreaterThanOrEqual(44)
      expect(errors).toEqual([])
      await context.close()
    }
  }
} finally {
  await browser.close()
}
console.log('Account MCP access: one client panel, honest kind counts, search, pause, merge approval, crew choice, Factory decisions, stopping workers, project variables and a phone layout.')

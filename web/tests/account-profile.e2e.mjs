// Account → Profile: the preferences in one panel, grouped by identity,
// appearance, shelf/terminal and publishing.
import { chromium, expect } from '@playwright/test'
import { modelList, openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const now = Date.now()
const makeState = () => {
  let profile = {
    theme: 'system', timezone: 'Europe/London', dateFormat: 'locale', shelfView: 'list', cardsExpanded: false,
    hostedPrefix: 'reet-', terminalRemoveOnClose: false, gafferAnimations: true, updatedAt: now,
  }
  const patches = []
  return {
    patches,
    routes: {
      '/api/v2/profile': request => {
        if (request.method() === 'PATCH') {
          const body = request.postDataJSON()
          patches.push(body)
          profile = { ...profile, ...body, updatedAt: Date.now() }
        }
        return { user: { id: 1, name: 'Sam Taylor', email: 'sam@example.test', role: 'owner' }, profile, sessionCount: 1, accounts: true }
      },
    },
  }
}
const open = ({ routes = {}, ...options } = {}) => {
  const state = makeState()
  return openWorkspace(browser, { width: 1440, ...options, routes: { ...state.routes, ...routes } }).then((opened) => ({ ...opened, patches: state.patches }))
}
const panel = page => page.getByRole('region', { name: 'Your preferences' })
const count = page => panel(page).getByRole('status').first()

try {
  if (run('agent defaults')) {
    const { context, page, patches } = await open({ width: 390 })
    await page.goto(`${base}/account/agents`)
    const agent = page.locator('#agents-tool')
    await agent.selectOption('claude')
    await page.locator('#agents-effort').selectOption('max')
    await page.locator('#agents-model').click()
    await page.locator('[role=option][data-value="opus"]').click({ timeout: 3000 })
    await page.getByRole('button', { name: 'Save defaults' }).click()
    await expect(page.getByText('Session defaults saved.')).toBeVisible()
    await agent.selectOption('opencode')
    await page.getByRole('button', { name: 'Save defaults' }).click()
    await expect(page.getByText('Session defaults saved.')).toBeVisible()
    expect(patches.at(-1)).toMatchObject({ defaultTool: 'opencode', defaultModel: '', defaultEffort: '' })
    await page.reload()
    await expect(agent).toHaveValue('opencode')
    await context.close()
  }
  if (run('machine models')) {
    const machines = { machines: [{ ...modelList({ tool: 'opencode' }), agentId: 'a1', host: 'studio' }] }
    const { context, page, errors } = await open({ routes: { '/api/v2/models': machines } })
    await page.goto(`${base}/account/agents`)
    await page.locator('#agents-tool').selectOption('opencode')
    await page.locator('#agents-model').click()
    await expect(page.getByRole('status').filter({ hasText: 'Read from studio.' })).toBeVisible()
    await expect(page.locator('[role=option][data-value="anthropic/claude-sonnet-4-5"]')).toBeVisible()
    await page.locator('[role=option][data-value="openai/gpt-5"]').click()
    await expect(page.locator('#agents-model')).toContainText('openai/gpt-5')
    await page.locator('#agents-add-tool').selectOption('opencode')
    await page.locator('#agents-add-model').click()
    await expect(page.locator('[role=option][data-value="anthropic/claude-sonnet-4-5"]')).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
  }
  if (run('panel and save')) {
    const { context, page, errors, patches } = await open({})
    await page.goto(`${base}/account/profile`)
    await expect(count(page)).toHaveText('10 preferences')
    for (const name of ['Identity', 'Appearance', 'Terminal and Factory', 'Publishing']) {
      await expect(page.getByRole('group', { name })).toBeVisible()
    }
    // The Skills page has no board and no cards to expand: their defaults are gone from here.
    await expect(page.getByText('Default library layout')).toHaveCount(0)
    await expect(page.getByText('Default skill cards')).toHaveCount(0)

    await page.locator('#profile-form input[autocomplete="name"]').fill('Sam Taylor')
    const form = page.locator('#profile-form')
    await expect(form.getByLabel('Dates')).toHaveValue('locale')
    await form.getByLabel('Theme').selectOption('dark')
    await expect(form.getByLabel('Gaffer animation', { exact: true })).toContainText('On — occasional gestures and reactions')
    await form.getByLabel('Gaffer animation', { exact: true }).selectOption({ label: 'Off — keep Gaffer still' })
    await form.getByLabel('Time zone').fill('Europe/London')
    await form.getByLabel('Dates').selectOption('dmy')
    await form.getByLabel('Terminal history default').selectOption({ label: 'Remove from history after it ends' })
    await form.getByLabel('Factory session-end default').selectOption({ label: 'Leave the outcome alone' })
    await form.getByLabel('Your skill name prefix').fill('acme-')
    await panel(page).getByRole('button', { name: 'Save profile' }).click()
    await expect(page.getByText('Reet, defaults saved. Your preferences follow you to every browser you sign in from.', { exact: true })).toBeVisible()
    expect(patches).toHaveLength(1)
    expect(patches[0]).toMatchObject({
      name: 'Sam Taylor', theme: 'dark', timezone: 'Europe/London', dateFormat: 'dmy',
      terminalRemoveOnClose: true, factorySessionEndMode: 'leave', gafferAnimations: false, hostedPrefix: 'acme-',
    })
    await page.reload()
    await expect(page.getByLabel('Gaffer animation', { exact: true })).toHaveValue('false')
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('phone')) {
    for (const width of [390, 320]) {
      const { context, page, errors } = await open({ width, height: 812, touch: true })
      await page.goto(`${base}/account/profile`)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `document width at ${width}px`).toBe(true)
      await expect(panel(page).getByRole('button', { name: 'Save profile' })).toBeVisible()
      expect(errors).toEqual([])
      await context.close()
    }
  }
} finally {
  await browser.close()
}
console.log('Account profile: one grouped preferences panel, the save payload and a phone layout.')

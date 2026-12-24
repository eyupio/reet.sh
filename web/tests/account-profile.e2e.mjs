// Account → Profile: the preferences in one panel, grouped by identity,
// appearance, shelf/terminal and publishing.
import { chromium, expect } from '@playwright/test'
import { modelList, openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const now = Date.now()
const makeState = (saved = {}, user) => {
  let profile = {
    theme: 'system', timezone: 'Europe/London', dateFormat: 'locale', shelfView: 'list', cardsExpanded: false,
    hostedPrefix: 'reet-', terminalRemoveOnClose: false, gafferAnimations: true, updatedAt: now, ...saved,
  }
  const patches = []
  // The starred models as the server keeps them: one default model an agent, and each agent's own effort.
  const stars = { version: 1, favourites: [], efforts: {}, calls: [] }
  const answer = () => ({ version: stars.version, favourites: stars.favourites.map(f => ({ ...f, ...(f.agentDefault && stars.efforts[f.tool] ? { effort: stars.efforts[f.tool] } : {}) })), efforts: stars.efforts })
  const change = act => request => {
    const body = request.postDataJSON()
    stars.calls.push({ path: new URL(request.url()).pathname.split('/').pop(), ...body })
    act(body); stars.version++
    return answer()
  }
  return {
    patches, stars,
    routes: {
      '/api/v2/profile': request => {
        if (request.method() === 'PATCH') {
          const body = request.postDataJSON()
          patches.push(body)
          profile = { ...profile, ...body, updatedAt: Date.now() }
        }
        return { user, profile, sessionCount: 1, accounts: true }
      },
      '/api/v2/profile/model-favourites': request => request.method() === 'POST'
        ? change(({ tool, model }) => { stars.favourites.push({ tool, model, agentDefault: false }) })(request)
        : answer(),
      '/api/v2/profile/model-favourites/default': change(({ tool, model }) => {
        stars.favourites = stars.favourites.map(f => f.tool === tool ? { ...f, agentDefault: f.model === model } : f)
      }),
      '/api/v2/profile/model-favourites/default-effort': change(({ tool, effort }) => {
        if (effort) stars.efforts[tool] = effort; else delete stars.efforts[tool]
      }),
    },
  }
}
const open = ({ routes = {}, saved = {}, role = 'owner', ...options } = {}) => {
  const user = { id: 1, name: 'Sam Taylor', email: 'sam@example.test', role }
  const state = makeState(saved, user)
  return openWorkspace(browser, { width: 1440, status: { user }, ...options, routes: { ...state.routes, ...routes } }).then((opened) => ({ ...opened, patches: state.patches, stars: state.stars }))
}
const panel = page => page.getByRole('region', { name: 'Your preferences' })
const count = page => panel(page).getByRole('status').first()

try {
  if (run('agent defaults')) {
    // One row an agent: a model and an effort, each saved as it is chosen, and an effort needs no model.
    const { context, page, patches, stars, errors } = await open({ width: 390 })
    await page.goto(`${base}/account/agents`)
    await page.locator('#agents-effort-claude').selectOption('max')
    await expect(page.getByText('Claude Code starts on max effort.', { exact: false })).toBeVisible()
    expect(stars.calls).toEqual([{ path: 'default-effort', tool: 'claude', effort: 'max' }])
    await page.locator('#agents-model-claude').click()
    await page.locator('[role=option][data-value="opus"]').click({ timeout: 3000 })
    await expect(page.locator('#agents-model-claude')).toContainText('opus')
    await expect(page.getByText('Claude Code starts on opus.')).toBeVisible()
    expect(stars.calls.slice(1)).toEqual([{ path: 'model-favourites', tool: 'claude', model: 'opus' }, { path: 'default', tool: 'claude', model: 'opus' }])
    // The model it starred is in the list below, marked as the default; the effort stayed the agent's.
    await expect(page.locator('.favs li').filter({ hasText: 'opus' })).toContainText('Default')
    await expect(page.locator('#agents-effort-claude')).toHaveValue('max')
    // Handing the model back to the agent keeps the star and the effort.
    await page.locator('#agents-model-claude').click()
    await page.locator('[role=option][data-value=""]').click({ timeout: 3000 })
    await expect(page.locator('#agents-model-claude')).toContainText('The agent decides')
    await expect(page.locator('.favs li').filter({ hasText: 'opus' })).not.toContainText('Default')
    await expect(page.locator('#agents-effort-claude')).toHaveValue('max')
    // Cline's chat takes no effort and OpenCode's terminal takes none: each row says where its effort reaches.
    await expect(page.locator('[data-agent=cline]')).toContainText('Effort reaches terminals only.')
    await expect(page.locator('[data-agent=opencode]')).toContainText('Effort reaches chats only.')
    // How a session opens saves at once too, with no button.
    const agent = page.locator('#agents-tool')
    await agent.selectOption('opencode')
    await expect(page.getByText('New sessions open on OpenCode.')).toBeVisible()
    expect(patches.at(-1)).toEqual({ defaultTool: 'opencode' })
    await page.locator('#agents-worktrees').selectOption('yes')
    await expect(page.getByText('New sessions start in a fresh worktree.')).toBeVisible()
    expect(patches.at(-1)).toEqual({ worktreesByDefault: true })
    await expect(page.getByRole('button', { name: 'Save defaults' })).toHaveCount(0)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'document width at 390px').toBe(true)
    await page.reload()
    await expect(agent).toHaveValue('opencode')
    expect(errors).toEqual([])
    await context.close()
  }
  if (run('older default')) {
    // A model and effort saved on the account before each agent had its own: offered once, moved, then gone.
    const { context, page, patches, stars, errors } = await open({ saved: { defaultTool: 'claude', defaultModel: 'sonnet', defaultEffort: 'high' } })
    await page.goto(`${base}/account/agents`)
    const old = page.locator('[data-legacy]')
    await expect(old).toContainText('An older default is still saved: Claude Code on sonnet, high effort')
    await old.getByRole('button', { name: "Make it Claude Code's default" }).click()
    await expect(old).toHaveCount(0)
    await expect(page.locator('#agents-model-claude')).toContainText('sonnet')
    await expect(page.locator('#agents-effort-claude')).toHaveValue('high')
    expect(stars.calls.map(call => call.path)).toEqual(['model-favourites', 'default', 'default-effort'])
    expect(patches).toEqual([{ defaultModel: '', defaultEffort: '' }])
    expect(errors).toEqual([])
    await context.close()
  }
  if (run('machine models')) {
    const machines = { machines: [{ ...modelList({ tool: 'opencode' }), agentId: 'a1', host: 'studio' }] }
    const { context, page, errors } = await open({ routes: { '/api/v2/models': machines } })
    await page.goto(`${base}/account/agents`)
    await page.locator('#agents-model-opencode').click()
    await expect(page.getByRole('status').filter({ hasText: 'Read from studio.' })).toBeVisible()
    await expect(page.locator('[role=option][data-value="anthropic/claude-sonnet-4-5"]')).toBeVisible()
    await page.locator('[role=option][data-value="openai/gpt-5"]').click()
    await expect(page.locator('#agents-model-opencode')).toContainText('openai/gpt-5')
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

  if (run('read-only account')) {
    // It chooses how reet looks to it; the settings a writer's sessions go by are shown and stay as they are.
    const { context, page, errors, patches } = await open({ role: 'viewer', saved: { terminalRemoveOnClose: true } })
    await page.goto(`${base}/account/profile`)
    const form = page.locator('#profile-form')
    await expect(panel(page)).toContainText('This account is read-only, so only Appearance can be changed.')
    for (const label of ['Name', 'Terminal history default', 'Factory removal default', 'Factory session-end default', 'Prefix new and renamed skills', 'Your skill name prefix']) {
      await expect(form.getByLabel(label, { exact: label !== 'Name' }).first(), label).toBeDisabled()
    }
    await form.getByLabel('Theme').selectOption('dark')
    await panel(page).getByRole('button', { name: 'Save profile' }).click()
    await expect(page.getByText('Reet, defaults saved.', { exact: false })).toBeVisible()
    expect(patches).toHaveLength(1)
    expect(patches[0]).toMatchObject({ theme: 'dark', terminalRemoveOnClose: true, hostedPrefix: 'reet-' })
    expect(patches[0]).not.toHaveProperty('name')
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
console.log('Account profile: one grouped preferences panel, the save payload, each agent\'s default and a phone layout.')

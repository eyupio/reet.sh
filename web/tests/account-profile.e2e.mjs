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
  if (run('models by name, source and effort')) {
    const entry = (id, name, efforts, sources) => ({ id, provider: id.split('/')[0], name, efforts, sources })
    const many = Array.from({ length: 60 }, (_, i) => entry(`acme/model-${i}`, `Model ${i}`, ['low']))
    const row = (agentId, host, over) => ({ ...modelList({ models: [], ...over }), agentId, host })
    const refreshed = []
    const lists = {
      cline: [row('a1', 'studio', { models: [entry('deepseek/deepseek-v4.1-flash-1017', 'DeepSeek V4.1 Flash', ['high'], ['cline']), entry('cline-pass/deepseek-v4.1-flash-1017', 'DeepSeek V4.1 Flash', ['low', 'high'], ['cline-pass'])] })],
      opencode: [row('a1', 'studio', { models: [...many, entry('acme/plain', 'Plain', [])] }), row('a2', 'den', { state: 'offline', sentence: 'den is offline.' })],
      codex: [row('a1', 'studio', { state: 'failed', sentence: "That machine couldn't read its models." }), row('a2', 'den', { state: 'offline', sentence: 'den is offline.' })],
    }
    const { context, page, stars, errors } = await open({ height: 900, saved: { defaultClineSource: 'cline-pass' }, routes: {
      '/api/v2/models': request => ({ machines: lists[new URL(request.url()).searchParams.get('tool')] ?? [] }),
      '/api/v2/machines/a1/models/refresh': request => { refreshed.push(request.postDataJSON().tool); return modelList({ tool: 'codex', models: [entry('gpt-9', 'GPT-9', ['low'])] }) },
    } })
    stars.favourites.push({ tool: 'cline', model: 'deepseek/deepseek-v4.1-flash-1017', agentDefault: true }, { tool: 'opencode', model: 'acme/model-50', agentDefault: false })
    stars.efforts.cline = 'xhigh'
    await page.goto(`${base}/account/agents`)
    // A saved model is shown by name with its id; its source not offering it is said, with that source's own id for it.
    const cline = page.locator('[data-agent=cline]'), clineModel = page.locator('#agents-model-cline')
    await expect(clineModel).toHaveAccessibleName('Cline model: DeepSeek V4.1 Flash, deepseek/deepseek-v4.1-flash-1017')
    await expect(cline).toContainText('ClinePass does not offer deepseek/deepseek-v4.1-flash-1017.')
    // The effort offers what the model takes and keeps a saved level it does not.
    expect(await page.locator('#agents-effort-cline option').allTextContents()).toEqual(['The agent decides', 'High', 'Extra high (not offered by this model)'])
    await cline.getByRole('button', { name: 'Use cline-pass/deepseek-v4.1-flash-1017' }).click()
    await expect(clineModel).toContainText('cline-pass/deepseek-v4.1-flash-1017')
    await expect(cline).not.toContainText('does not offer')
    // Only the chosen source's models are listed, beside the star of the model that was the default.
    await clineModel.click()
    const list = page.getByRole('listbox', { name: 'Cline model' }), filter = page.getByLabel('Filter models')
    await expect(list.getByRole('option', { name: /not offered by ClinePass/ })).toHaveCount(1)
    // Enter on an untouched filter changes nothing: the first row is the agent's own choice.
    const before = stars.calls.length
    await page.keyboard.press('Enter')
    await expect(list).toBeHidden()
    expect(stars.calls).toHaveLength(before)

    // The list opens on the side with room, whole, for a button near the top of the window and one near its foot.
    const button = page.locator('#agents-model-opencode'), pop = page.locator('.pop')
    for (const [y, side] of [[70, 'below'], [820, 'above']]) {
      await button.evaluate((el, y) => { document.body.style.paddingBlock = '900px'; scrollBy(0, el.getBoundingClientRect().top - y) }, y)
      await button.click()
      await expect(page.getByRole('listbox', { name: 'OpenCode model' }).getByRole('option', { name: 'Model 50' })).toHaveCount(1) // the list is read when it first opens
      const box = await pop.boundingBox(), at = await button.boundingBox()
      expect(box.height, side).toBeGreaterThan(400)
      expect(box.y, side).toBeGreaterThanOrEqual(0)
      expect(box.y + box.height, side).toBeLessThanOrEqual(900)
      if (side === 'below') expect(box.y).toBeGreaterThan(at.y + at.height); else expect(box.y + box.height).toBeLessThan(at.y)
      // The field being typed in stays where it is while the list narrows, and the list follows the page.
      const field = await filter.boundingBox()
      await filter.fill('5 model')
      await expect(page.locator('.count')).toHaveText('15 of 62')
      expect((await filter.boundingBox()).y, side).toBe(field.y)
      await page.evaluate(() => scrollBy(0, 30))
      await expect.poll(async () => (await filter.boundingBox()).y).toBeCloseTo(field.y - 30, 0)
      await page.keyboard.press('Escape')
    }
    // A model that takes no effort says so.
    await button.click()
    await filter.fill('plain')
    await page.keyboard.press('Enter')
    await expect(page.locator('[data-agent=opencode]')).toContainText('No effort setting')

    // Without a list, each machine says why, and Refresh asks the one that can answer.
    await page.locator('#agents-model-codex').click()
    const status = page.locator('.pop').getByRole('status')
    await expect(status).toContainText("studio: That machine couldn't read its models. den is offline.")
    await status.getByRole('button', { name: 'Refresh' }).click()
    await expect(page.locator('[role=option][data-value="gpt-9"]')).toBeVisible()
    await expect(status).toContainText('Read from studio. den is offline.')
    expect(refreshed).toEqual(['codex'])
    expect(errors).toEqual([])
    await context.close()
  }
  if (run('finding a model')) {
    const entry = (id, name, efforts) => ({ id, provider: '', name, efforts })
    const row = (agentId, host, models) => ({ ...modelList({ tool: 'codex', models }), agentId, host })
    const names = [entry('gpt-5-codex', 'GPT-5 Codex', ['low']), entry('gpt-5-mini', 'GPT-5 Mini', ['low']), entry('gpt-5', 'GPT-5', ['low', 'high']), entry('zed', 'Zed', ['low']), ...Array.from({ length: 20 }, (_, i) => entry(`gpt-4-${i}`, `GPT-4 number ${i}`, ['low']))]
    for (const [width, height] of [[1440, 900], [390, 844], [1440, 420]]) {
      const { context, page, errors } = await open({ width, height, touch: width < 600, routes: { '/api/v2/models': { machines: [row('a1', 'studio', names), row('a2', 'den', [entry('gpt-5', 'GPT-5', ['low', 'max'])])] } } })
      await page.goto(`${base}/account/agents`)
      const button = page.locator('#agents-model-codex'), filter = page.getByLabel('Filter models'), list = page.getByRole('listbox', { name: 'Codex model' })
      await button.click()
      // A machine's whole list leaves no room for reet's own guesses.
      await expect(list).not.toContainText('Suggestions')
      // Several rows show, however short the window.
      if (width > 600) {
        const seen = await list.evaluate(el => [...el.querySelectorAll('[role=option]')].filter(o => { const r = o.getBoundingClientRect(), l = el.getBoundingClientRect(); return r.top >= l.top - 1 && r.bottom <= l.bottom + 1 }).length)
        expect(seen, `${height} px`).toBeGreaterThanOrEqual(3)
      }
      // The first letter typed can leave one model (and the row that takes the text as it is): the field stays where it was.
      const at = (await filter.boundingBox()).y
      await filter.pressSequentially('z')
      await expect(list.getByRole('option')).toHaveCount(2)
      expect((await filter.boundingBox()).y, `${width} x ${height}`).toBeCloseTo(at, 0)
      // A name typed in full is the one Enter takes, though others contain it.
      await filter.fill('gpt-5')
      await expect(list.getByRole('option').first()).toHaveAccessibleName(/^GPT-5(?! )/)
      if (width > 600) {
        // The keyboard reaches Refresh, and Shift+Tab comes back.
        await page.keyboard.press('Tab')
        await expect(page.locator('.pop').getByRole('button', { name: 'Refresh' })).toBeFocused()
        await page.keyboard.press('Shift+Tab')
        await expect(filter).toBeFocused()
      }
      await filter.press('Enter')
      await expect(button).toHaveAccessibleName('Codex model: GPT-5')
      // What either machine says the model takes is offered.
      expect(await page.locator('#agents-effort-codex option').allTextContents()).toEqual(['The agent decides', 'Low', 'High', 'Max'])
      expect(errors).toEqual([])
      await context.close()
    }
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
    await expect(form.getByLabel('Gaffer animation', { exact: true })).toContainText('On: occasional gestures and reactions')
    await form.getByLabel('Gaffer animation', { exact: true }).selectOption({ label: 'Off: keep Gaffer still' })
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

  if (run('unread profile')) {
    // Until the saved preferences are read there is no form: saving the page's own defaults would replace them.
    const { context, page, patches } = await open({ saved: { timezone: 'Asia/Tokyo', hostedPrefix: 'acme-', factorySessionEndMode: 'leave' } })
    let down = true, reads = 0, release
    const held = new Promise(done => { release = done })
    await page.route('**/api/v2/profile', async route => {
      if (!down) return route.fallback()
      // The shell's own read comes first and holds the whole page; only the form's is kept waiting.
      if (++reads > 1) await held
      return route.fulfill({ status: 500, json: { error: 'could not read your profile' } })
    })
    await page.goto(`${base}/account/profile`)
    const form = page.locator('#profile-form'), save = panel(page).getByRole('button', { name: 'Save profile' })
    await expect(panel(page)).toBeVisible()
    await expect(form).toHaveCount(0)
    await expect(save).toHaveCount(0)
    await expect(panel(page).getByRole('status', { name: 'Reading your preferences…' })).toBeVisible()
    release()
    await expect(panel(page).getByRole('heading', { name: 'Your preferences could not be read.' })).toBeVisible()
    await expect(form).toHaveCount(0)
    await expect(save).toHaveCount(0)
    down = false
    await panel(page).getByRole('button', { name: 'Try again' }).click()
    await expect(form.getByLabel('Time zone')).toHaveValue('Asia/Tokyo')
    await expect(page.getByText('could not read your profile')).toHaveCount(0)
    await form.getByLabel('Theme').selectOption('dark')
    await save.click()
    await expect(page.getByText('Reet, defaults saved.', { exact: false })).toBeVisible()
    expect(patches).toHaveLength(1)
    expect(patches[0]).toMatchObject({ theme: 'dark', timezone: 'Asia/Tokyo', hostedPrefix: 'acme-', factorySessionEndMode: 'leave' })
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

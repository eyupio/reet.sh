import { chromium, expect } from '@playwright/test'
import { openWorkspace, owner, skill } from './helpers/workspace.mjs'
import { mkdir } from 'node:fs/promises'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:5173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const now = Date.now(), minute = 60_000
const caps = { protocolVersion: 1, os: 'linux', osUser: 'sam', terminalEnabled: true, healthEnabled: true, readiness: 'ready', launch: true, tools: ['claude', 'codex', 'cline', 'opencode'], agentsV2: true, acp: true, yolo: true, uploads: true, browse: true, terminalControl: true }
const machines = [{ agentId: 'm1', host: 'Studio', ready: true, serverEnabled: true, capabilities: caps }, { agentId: 'm2', host: 'MacBook Pro', ready: false, serverEnabled: true, capabilities: caps }]
const project = (id, name, dir, host = 'm1') => ({ id, name, host, machine: host === 'm1' ? 'Studio' : 'MacBook Pro', dir, isRepo: true, baseBranch: 'main', worktreeDefault: 'inherit', defaultTool: 'claude', defaultModel: 'sonnet', defaultEffort: '', hasStarterPrompt: false, colour: 'blue', position: 0, createdAt: now, updatedAt: now, version: 1 })
const projects = [project('p1', 'Reet', '/home/sam/reet'), project('p2', 'Storefront', '/home/sam/storefront'), project('p3', 'Personal site', '/Users/sam/site', 'm2')]
const draft = (id, title, prompt, over = {}) => ({ id, title, prompt, agentId: 'm1', projectId: 'p1', dir: '/home/sam/reet', tool: 'claude', model: 'sonnet', effort: '', imageCount: 0, images: [], starting: false, version: 1, createdAt: now - 40 * minute, updatedAt: now - 20 * minute, ...over })
const session = (id, title, over = {}) => ({ id, title, agentId: 'm1', projectId: 'p1', dir: '/home/sam/reet', state: 'running', tool: 'codex', model: 'gpt-5-codex', attention: 'working', createdAt: now - 80 * minute, updatedAt: now - 5 * minute, exitCode: null, ...over })
const pixel = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII='
const referenceImages = [{ name: 'layout-reference.png', data: pixel }, { name: 'spacing-notes.png', data: pixel }]
// `extra` adds saved items and swaps the machine list, for a test about an item the shared fixtures do not have.
async function workspace(width = 1440, theme = 'light', touch = false, entry = '/', more = {}, extra = {}) {
  const list = extra.machines ?? machines
  const box = {
    drafts: [draft('draft-design', 'Give the settings page a proper polish', 'Refine the account settings layout. Focus on spacing, clear labels and a calmer visual hierarchy.', { imageCount: referenceImages.length, images: referenceImages }), draft('draft-tests', 'Cover the session recovery edge cases', 'Add focused coverage for a reconnect after the browser goes offline.', { tool: 'cline', model: 'anthropic/claude-sonnet', effort: 'high', projectId: 'p2', dir: '/home/sam/storefront' }), draft('draft-site', 'Bring the case studies up to date', 'Refresh the project stories and add the new screenshots.', { agentId: 'm2', projectId: 'p3', dir: '/Users/sam/site', tool: 'opencode', model: 'anthropic/claude-sonnet' }), ...(extra.drafts ?? [])],
    sessions: [session('s1', 'Build a faster project picker'), session('s2', 'Review the checkout changes', { attention: 'waiting', tool: 'claude', model: 'opus', projectId: 'p2', dir: '/home/sam/storefront' }), session('s3', 'Tidy up the keyboard shortcuts', { state: 'exited', attention: 'finished', exitCode: 0, updatedAt: now - 35 * minute }), session('s4', 'Document the new launch options', { state: 'ended', attention: 'finished', tool: 'claude', model: 'sonnet', updatedAt: now - 90 * minute })],
    starts: [], saves: [], updates: [], deletes: [], failList: false,
  }
  const routes = {
    '/api/v2/terminal/prompts': { prompts: [{ id: 'prompt-review', title: 'Review carefully', description: '', body: 'Review this change carefully.', category: '', tool: '', model: '', effort: '', revision: 1, createdAt: now, updatedAt: now }] },
    '/api/v2/machines/health': { serverNow: now, machines: list.map(m => ({ agentId: m.agentId, host: m.host, state: m.ready ? 'connected' : 'unreachable', capabilities: caps })) },
    '/api/v2/terminal/machines': { machines: list },
    '/api/v2/terminal/sessions': () => ({ sessions: box.sessions }),
    '/api/v2/folder-projects': { projects, savedWaiting: 0 },
    '/api/v2/machines/m1/models': { models: [{ id: 'sonnet', provider: '' }, { id: 'opus', provider: '' }], state: 'listed' },
    '/api/v2/model-favourites': { favourites: [] },
    '/api/v2/terminal/yolo': { allowed: false },
    '/api/v2/settings/yolo': { allowed: true },
    '/api/v2/machines/m1/uploads': () => ({ headers: { 'X-Reet-Upload-Path': encodeURIComponent('/tmp/reference.png'), 'X-Reet-Upload-Reference': encodeURIComponent('@/tmp/reference.png') } }),
    '/api/v2/machines/m2/uploads': () => ({ headers: { 'X-Reet-Upload-Path': encodeURIComponent('/tmp/reference.png'), 'X-Reet-Upload-Reference': encodeURIComponent('@/tmp/reference.png') } }),
    '/api/v2/session-backlog': request => {
      if (request.method() === 'POST') {
        const input = request.postDataJSON(); box.saves.push(input)
        const made = { ...input, id: `draft-new-${box.saves.length}`, imageCount: input.images.length, starting: false, version: 1, createdAt: now, updatedAt: now }
        box.drafts.push(made); register(made.id); return made
      }
      return box.failList ? { status: 500, json: { error: 'unavailable' } } : { drafts: box.drafts.map(d => ({ ...d, images: undefined })) }
    },
  }
  Object.assign(routes, more)
  let register = id => {
    routes[`/api/v2/session-backlog/${id}`] = request => {
      const found = box.drafts.find(d => d.id === id)
      if (request.method() === 'DELETE') { box.deletes.push(id); box.drafts = box.drafts.filter(d => d.id !== id); return { ok: true } }
      if (request.method() === 'PUT') { const input = request.postDataJSON(); box.updates.push(input); Object.assign(found, input, { version: found.version + 1, imageCount: input.images.length }); return found }
      return found
    }
    routes[`/api/v2/session-backlog/${id}/start`] = request => {
      box.starts.push({ id, ...request.postDataJSON() }); const found = box.drafts.find(d => d.id === id)
      const refused = box.startAnswer?.(box.starts.length); if (refused) return refused
      const started = session(`started-${id}`, found.title, { tool: found.tool, model: found.model, effort: found.effort })
      found.sessionId = started.id; box.sessions.unshift(started); return started
    }
  }
  box.drafts.forEach(d => register(d.id))
  const app = await openWorkspace(browser, { width, height: 1000, theme, touch, terminalMachines: list, terminalStatus: { configured: true, available: true, reason: '' }, routes,
    skills: [skill('brainstorm'), skill('polish'), { ...skill('brainwave'), status: 'archived' }] })
  // Retain coverage of the explicitly saved full-card presentation; compact defaults have their own large-list acceptance.
  await app.page.addInitScript(() => { if (!localStorage.getItem('reet.sessionBoard.1')) localStorage.setItem('reet.sessionBoard.1', JSON.stringify({compact:false})) })
  await app.page.goto(new URL(entry, base).href)
  await expect(app.page.getByRole('region', { name: 'Your work, in good order.' })).toBeVisible()
  // An address naming one project narrows the board to that project's sessions.
  await expect(app.page.locator('.session-card')).toHaveCount(entry.includes('?project=') ? 2 : 7 + (extra.drafts?.length ?? 0))
  return { ...app, box }
}
// The board's New session now starts now in the Start an agent dialog; backlog items are planned from the Backlog column.
async function openComposer(page) {
  const all = page.getByRole('button', { name: 'All', exact: true })
  if (await all.count() && await all.getAttribute('aria-pressed') !== 'true') await all.click()
  await page.getByRole('button', { name: 'Add session to backlog', exact: true }).click()
}

try {
  await mkdir('../work/screenshots', { recursive: true })
  // The prompt picker is independent of the skill picker and never starts or saves a session by inserting text.
  for (const width of [390, 1440]) {
    const { page, context, box, errors } = await workspace(width)
    await openComposer(page)
    const composer = page.getByRole('dialog')
    await composer.getByRole('button', { name: 'Use a prompt', exact: true }).click()
    const picker = page.getByRole('dialog', { name: 'Use a prompt', exact: true })
    await expect(picker).toBeVisible()
    await expect(page.getByRole('searchbox', { name: 'Search your skills' })).toHaveCount(0)
    await picker.getByRole('button', { name: 'Insert prompt', exact: true }).click()
    await expect(picker).toHaveCount(0)
    await expect(composer.getByRole('textbox', { name: /^Prompt/ })).toHaveValue('Review this change carefully.')
    // A backslash token in the field opens the same prompts inline: Escape shuts the menu until the token is gone, Enter inserts.
    const field = composer.getByRole('textbox', { name: /^Prompt/ }), inline = composer.getByRole('dialog', { name: 'Saved prompts' })
    await field.fill('')
    await field.pressSequentially('\\Rev')
    await expect(inline.getByRole('option', { name: /Review carefully/ })).toBeVisible()
    await field.press('Escape')
    await expect(inline).toHaveCount(0)
    await expect(composer).toBeVisible()
    await field.fill('')
    await field.pressSequentially('\\Rev')
    await field.press('Enter')
    await expect(inline).toHaveCount(0)
    await expect(field).toHaveValue('Review this change carefully.')
    expect(box.starts).toEqual([])
    expect(box.saves).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }
  // A sign-in the composer finds lost, when it reads the favourite models, goes back to sign in like every other read.
  {
    const { page, context } = await workspace(1440, 'light', false, '/', { '/api/v2/profile/model-favourites': () => ({ status: 401, json: { error: 'missing or wrong token' } }) })
    await openComposer(page)
    await expect(page).toHaveTitle('Sign in · reet.sh')
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await context.close()
  }
  // Any other failure of that read is a note in the model picker's status line, and nothing more.
  {
    const { page, context } = await workspace(1440, 'light', false, '/', { '/api/v2/profile/model-favourites': () => ({ status: 500, json: { error: 'down' } }) })
    await openComposer(page)
    await page.getByRole('dialog').getByRole('button', { name: /^Model:/ }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Couldn’t read your favourite models just now.' })).toBeVisible()
    await context.close()
  }
  // A favourite marked as an agent's default outranks the project's model, and an agent change re-resolves instead of blanking.
  {
    const favourites = { version: 1, favourites: [{ tool: 'codex', model: 'gpt-5.5', agentDefault: true, effort: 'high' }] }
    const { page, context } = await workspace(1440, 'light', false, '/', { '/api/v2/profile/model-favourites': favourites })
    await openComposer(page)
    const composer = page.getByRole('dialog')
    await composer.getByLabel('Project', { exact: true }).selectOption('p1')
    await expect(composer.getByRole('button', { name: 'Model: sonnet', exact: true })).toBeVisible()
    for (const agent of ['codex', 'claude', 'codex']) {
      await composer.getByLabel('Agent', { exact: true }).selectOption(agent)
      if (agent === 'codex') {
        await expect(composer.getByRole('button', { name: 'Model: gpt-5.5', exact: true })).toBeVisible()
        await expect(composer.getByRole('button', { name: 'Effort: High', exact: true })).toBeVisible()
      } else await expect(composer.getByRole('button', { name: 'Model: sonnet', exact: true })).toBeVisible()
    }
    await context.close()
  }
  // A favourite default that arrives after the composer has opened still sets a new item's agent, model and effort, unless the
  // person has already chosen one of them. What they typed is never hidden by it, and an agent they chose gets its own favourite.
  const lateFavourites = { version: 1, favourites: [{ tool: 'claude', model: 'opus', agentDefault: true, effort: 'high' }, { tool: 'codex', model: 'gpt-5.5', agentDefault: true, effort: 'high' }] }
  async function lateWorkspace(entry = '/') {
    let arrive
    const arrives = new Promise(resolve => { arrive = resolve })
    const app = await workspace(1440, 'light', false, '/', { '/api/v2/profile/model-favourites': async () => { await arrives; return lateFavourites } })
    if (entry !== '/') await app.page.goto(new URL(entry, base).href)
    await openComposer(app.page)
    return { ...app, arrive, composer: app.page.getByRole('dialog') }
  }
  for (const variant of ['untouched', 'model picked', 'prompt typed', 'agent chosen']) {
    const { page, context, composer, arrive } = await lateWorkspace()
    await expect(composer.getByLabel('Agent', { exact: true })).toHaveValue('claude')
    await expect(composer.getByRole('button', { name: 'Model: Agent default', exact: true })).toBeVisible()
    if (variant === 'model picked') {
      await composer.getByRole('button', { name: 'Model: Agent default', exact: true }).click()
      await page.getByRole('listbox', { name: 'Model' }).getByRole('option', { name: 'sonnet', exact: true }).click()
    }
    if (variant === 'prompt typed') await composer.getByRole('textbox', { name: /^Prompt/ }).fill('Keep this thought')
    if (variant === 'agent chosen') await composer.getByLabel('Agent', { exact: true }).selectOption('codex')
    arrive()
    if (variant === 'model picked') {
      // The list has landed once the picker shows opus starred; the person's own model and effort are still there.
      await composer.getByRole('button', { name: 'Model: sonnet', exact: true }).click()
      await expect(page.getByRole('button', { name: 'Unstar opus for Claude Code', exact: true })).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(composer.getByRole('button', { name: 'Model: sonnet', exact: true })).toBeVisible()
      await expect(composer.getByRole('button', { name: 'Effort: Agent default', exact: true })).toBeVisible()
    } else {
      const [model, effort] = variant === 'agent chosen' ? ['gpt-5.5', 'High'] : ['opus', 'High']
      await expect(composer.getByRole('button', { name: `Model: ${model}`, exact: true })).toBeVisible()
      await expect(composer.getByRole('button', { name: `Effort: ${effort}`, exact: true })).toBeVisible()
      await composer.getByRole('button', { name: 'Cancel', exact: true }).click()
      if (variant === 'prompt typed' || variant === 'agent chosen') {
        // A default the person never touched is not an unsaved change, but what they typed or chose still is.
        await expect(composer.getByRole('alert')).toContainText('Discard your unsaved changes?')
        await expect(composer).toBeVisible()
      } else await expect(composer).toHaveCount(0)
    }
    await context.close()
  }
  // A project the composer cannot find leaves it with no agent chosen; a favourite that arrives later must not pick one.
  {
    const { page, context, composer, arrive } = await lateWorkspace('/?project=gone')
    await expect(composer.getByRole('button', { name: 'Model: Agent default', exact: true })).toBeVisible()
    const landed = page.waitForResponse(response => response.url().includes('model-favourites'))
    arrive()
    await landed
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
    await expect(composer.getByRole('button', { name: 'Model: Agent default', exact: true })).toBeVisible()
    await expect(composer.getByRole('button', { name: 'Effort: Agent default', exact: true })).toBeVisible()
    await context.close()
  }
  // Editing a saved Cline chat keeps the billing source it was saved with, wherever the account default points now and
  // whether or not the machine's capabilities are known; a new Cline chat takes the account default.
  {
    const clineChat = { tool: 'cline', adapter: 'cline', state: 'available', minimumVersion: '3.0.74', history: true, images: true, model: true, approval: true, modes: ['act', 'plan'] }
    const known = [{ ...machines[0], capabilities: { ...caps, acpProvider: true, acpAgents: [clineChat] } }, machines[1]]
    const unknown = [{ ...machines[0], ready: false, capabilities: undefined }, machines[1]]
    const saved = () => draft('draft-cline', 'Trim the billing report', 'Make the billing report shorter.', { tool: 'cline', model: 'cline-pass/deepseek-v4', projectId: 'p2', dir: '/home/sam/storefront', chat: true, provider: 'cline-pass' })
    const profile = { '/api/v2/profile': () => ({ user: owner, sessionCount: 1, accounts: true, profile: { theme: 'light', timezone: 'Europe/London', dateFormat: '', shelfView: 'list', cardsExpanded: false, hostedPrefix: 'reet-', defaultClineSource: 'cline-free', updatedAt: now } }) }
    for (const [label, list] of [['a machine that offers sources', known], ['a machine whose capabilities are unknown', unknown]]) {
      const { page, context, box } = await workspace(1440, 'light', false, '/', profile, { drafts: [saved()], machines: list })
      await page.getByRole('button', { name: 'Edit Trim the billing report', exact: true }).click()
      const edit = page.getByRole('dialog')
      await edit.getByLabel('Session title', { exact: false }).fill('Trim the billing report a little')
      await edit.getByRole('button', { name: 'Save changes', exact: true }).click()
      await expect(edit).toHaveCount(0)
      expect(box.updates.at(-1), label).toMatchObject({ tool: 'cline', chat: true, provider: 'cline-pass', title: 'Trim the billing report a little' })
      if (list === known) {
        // Choosing the TUI is a change of how it opens: the source belongs to a chat, so none is sent.
        await page.getByRole('button', { name: 'Edit Trim the billing report a little', exact: true }).click()
        await edit.getByRole('button', { name: 'Cline TUI', exact: true }).click()
        await edit.getByRole('button', { name: 'Save changes', exact: true }).click()
        await expect(edit).toHaveCount(0)
        expect(box.updates.at(-1)).toMatchObject({ tool: 'cline', chat: false, provider: '' })
        await openComposer(page)
        await edit.getByLabel('Project', { exact: true }).selectOption('p1')
        await edit.getByLabel('Agent', { exact: true }).selectOption('cline')
        await edit.getByRole('textbox', { name: /^Prompt/ }).fill('Tidy the changelog')
        await edit.getByRole('button', { name: 'Chat', exact: true }).click()
        await edit.getByRole('button', { name: 'Add to backlog' }).click()
        await expect(edit).toHaveCount(0)
        expect(box.saves.at(-1)).toMatchObject({ tool: 'cline', chat: true, provider: 'cline-free' })
      }
      await context.close()
    }
    // The model reads by its name, and one the account's source does not offer is said, with that source's own id for it.
    {
      const entry = (id, source) => ({ id, provider: '', name: 'DeepSeek V4', efforts: ['low'], sources: [source] })
      const { page, context } = await workspace(1440, 'light', false, '/', { ...profile, '/api/v2/machines/m1/models': { tool: 'cline', state: 'listed', models: [entry('cline-pass/deepseek-v4', 'cline-pass'), entry('cline-free/deepseek-v4', 'cline-free')], more: false, fetchedAt: now, checkedAt: now, sentence: '' } }, { drafts: [], machines: known })
      await openComposer(page)
      const composer = page.getByRole('dialog')
      await composer.getByLabel('Project', { exact: true }).selectOption('p1')
      await composer.getByLabel('Agent', { exact: true }).selectOption('cline')
      await composer.getByRole('button', { name: 'Chat', exact: true }).click()
      const model = composer.getByRole('button', { name: /^Model: / })
      await model.click()
      await page.getByLabel('Filter models').fill('cline-pass/deepseek-v4')
      await page.keyboard.press('Enter')
      await expect(model).toHaveAccessibleName('Model: DeepSeek V4, cline-pass/deepseek-v4')
      await expect(composer.getByText('does not offer')).toBeVisible()
      await composer.getByRole('button', { name: 'Use cline-free/deepseek-v4' }).click()
      await expect(model).toHaveAccessibleName('Model: DeepSeek V4, cline-free/deepseek-v4')
      await expect(composer.getByText('does not offer')).toHaveCount(0)
      await context.close()
    }
    // Moving a saved Cline chat to another machine is a change of where it starts, so the source follows that machine: none
    // where it takes no source, and the account default where it does.
    for (const [label, offersSources, expected] of [['a machine that takes no source', false, ''], ['a machine that takes sources', true, 'cline-free']]) {
      const other = { ...machines[1], ready: true, capabilities: { ...caps, acpAgents: [clineChat], ...(offersSources ? { acpProvider: true } : {}) } }
      const { page, context, box } = await workspace(1440, 'light', false, '/', profile, { drafts: [saved()], machines: [known[0], other] })
      await page.getByRole('button', { name: 'Edit Trim the billing report', exact: true }).click()
      const edit = page.getByRole('dialog')
      await edit.getByLabel('Project', { exact: true }).selectOption('p3')
      await edit.getByLabel('Agent', { exact: true }).selectOption('cline')
      await edit.getByRole('button', { name: 'Save changes', exact: true }).click()
      await expect(edit).toHaveCount(0)
      expect(box.updates.at(-1), label).toMatchObject({ agentId: 'm2', tool: 'cline', chat: true, provider: expected })
      await context.close()
    }
  }
  // Existing Sessions links and project handoffs open the launch modal, while a normal Home visit keeps the board as the
  // primary view and a chosen project narrows it.
  for (const [entry, projectLabel, focused, width, launches] of [
    ['/', '', false, 1440, false],
    ['/#launch', '', true, 1440, true],
    ['/?project=p2', 'Storefront', false, 1440, false],
    ['/?projects=p1,p2', '2 projects', false, 1440, true],
    ['/?projects=p1,p2#launch', '2 projects', true, 1440, true],
    ['/#launch', '', true, 390, true],
  ]) {
    const app = await workspace(width, 'light', width === 390, entry)
    await expect(app.page.locator('details.quick-launch')).toHaveCount(0)
    if (entry === '/?project=p2') await expect(app.page.locator('.scope')).toContainText('Storefront')
    if (launches) {
      const launch = app.page.getByRole('form', { name: 'Start a session', exact: true })
      await expect(launch).toBeVisible()
      await expect(launch.getByRole('textbox', { name: 'Describe the job', exact: true })).toBeVisible()
      // The board keeps the second column beside the rail, and the modal stays in the viewport under a long board.
      const column = await app.page.locator('.column').boundingBox()
      // Home on a tablet or phone has no rail; it lives on the Sessions screen there.
      const railLocator = app.page.locator('aside.rail')
      const rail = (await railLocator.count()) ? await railLocator.boundingBox() : null
      if (rail) expect(column.x).toBeGreaterThanOrEqual(rail.x + rail.width - 1)
      const launchBox = await launch.boundingBox()
      const view = app.page.viewportSize()
      expect(launchBox.y).toBeGreaterThanOrEqual(0)
      expect(launchBox.y + launchBox.height).toBeLessThanOrEqual(view.height + 1)
      if (focused) {
        await expect(launch.getByRole('textbox', { name: 'Describe the job', exact: true })).toBeFocused()
        await expect.poll(() => new URL(app.page.url()).hash).toBe('')
      }
      if (projectLabel === '2 projects') await expect(launch.locator('.sentence').getByText('2 projects', { exact: true })).toBeVisible()
      else if (projectLabel) await expect(launch.getByRole('button', { name: `Project: ${projectLabel}`, exact: true })).toBeVisible()
    }
    expect(app.errors).toEqual([])
    await app.context.close()
  }
  const app = await workspace(), { page, box } = app
  page.setDefaultTimeout(7000)
  await page.screenshot({ path: '../work/screenshots/session-board-desktop.png', fullPage: true })
  // A card for a session in an agent's own terminal says so beside its project; a saved draft is not a session and says nothing.
  await expect(page.locator('.session-card').filter({ hasText: 'Build a faster project picker' }).locator('.card-top .iface')).toHaveText('Terminal')
  await expect(page.locator('.session-card').filter({ hasText: 'Give the settings page a proper polish' }).locator('.iface')).toHaveCount(0)
  // Cards open from their core details: the saved prompt or branch waits behind Details, and closes again.
  const detailCard = page.locator('.session-card').filter({ hasText: 'Give the settings page a proper polish' })
  const showDetails = detailCard.getByRole('button', { name: 'Show details for Give the settings page a proper polish', exact: true })
  const hideDetails = detailCard.getByRole('button', { name: 'Hide details for Give the settings page a proper polish', exact: true })
  await expect(showDetails).toHaveAttribute('aria-expanded', 'false')
  await expect(detailCard.locator('.details')).toHaveAttribute('inert', '')
  await showDetails.click()
  await expect(hideDetails).toHaveAttribute('aria-expanded', 'true')
  await expect(detailCard.locator('.details')).not.toHaveAttribute('inert', '')
  await hideDetails.click()
  await expect(showDetails).toHaveAttribute('aria-expanded', 'false')
  // A card with reference images previews them on hover or keyboard focus, and the icon opens them full size.
  const badge = detailCard.getByRole('button', { name: 'Preview 2 reference images', exact: true })
  await expect(badge).toHaveAttribute('aria-haspopup', 'dialog')
  await badge.hover()
  const imagePreview = page.getByRole('tooltip')
  await expect(imagePreview).toBeVisible()
  await expect(imagePreview.getByRole('img')).toHaveCount(2)
  await expect(imagePreview).toContainText('layout-reference.png')
  await expect(imagePreview).toContainText('spacing-notes.png')
  await expect(imagePreview).toContainText('Click the image icon to view full size')
  const previewBox = await imagePreview.boundingBox(), badgeBox = await badge.boundingBox()
  expect(previewBox.y).toBeGreaterThanOrEqual(badgeBox.y + badgeBox.height)
  expect(previewBox.x).toBeGreaterThanOrEqual(0)
  expect(previewBox.x + previewBox.width).toBeLessThanOrEqual(page.viewportSize().width)
  await page.screenshot({ path: '../work/screenshots/session-image-preview.png' })
  await badge.click()
  const imageLightbox = page.getByRole('dialog', { name: 'Image preview: layout-reference.png', exact: true })
  await expect(imageLightbox).toBeVisible()
  await expect(imageLightbox.getByRole('img')).toHaveAttribute('src', pixel)
  await page.keyboard.press('Escape')
  await expect(imageLightbox).toHaveCount(0)
  await badge.focus()
  await expect(imagePreview).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(imagePreview).toHaveCount(0)
  // The preview follows its badge or leaves with it, rather than hanging at the rectangle captured when it opened.
  await page.mouse.move(0, 0)
  await badge.hover()
  await expect(imagePreview).toBeVisible()
  await page.evaluate(() => window.scrollBy(0, 90))
  await page.waitForTimeout(60)
  const scrolledPreviewBox = await imagePreview.boundingBox(), scrolledBadgeBox = await badge.boundingBox()
  expect(Math.abs(scrolledPreviewBox.y - (scrolledBadgeBox.y + scrolledBadgeBox.height + 10))).toBeLessThanOrEqual(1)
  await page.evaluate(() => window.scrollTo(0, 0))
  await page.mouse.move(0, 0)
  await badge.hover()
  await expect(imagePreview).toBeVisible()
  // Changing a draft's attachments changes what the preview shows.
  await page.keyboard.press('Escape')
  await detailCard.getByRole('button', { name: 'Edit Give the settings page a proper polish', exact: true }).click()
  const attachmentEditor = page.getByRole('dialog')
  await attachmentEditor.getByRole('button', { name: 'Remove layout-reference.png', exact: true }).click()
  await attachmentEditor.getByRole('button', { name: 'Save changes', exact: true }).click()
  await expect(attachmentEditor).toHaveCount(0)
  const oneImageBadge = detailCard.getByRole('button', { name: 'Preview 1 reference image', exact: true })
  await oneImageBadge.hover()
  await expect(imagePreview.getByRole('img')).toHaveCount(1)
  await expect(imagePreview).toContainText('spacing-notes.png')
  await expect(imagePreview).not.toContainText('layout-reference.png')
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: /^Backlog/ }).click()
  await expect(page.locator('.stage')).toHaveCount(1); await expect(page.locator('.session-card')).toHaveCount(3)
  await page.screenshot({path:'../work/screenshots/session-backlog-focus.png',fullPage:true})
  await page.getByRole('button', { name: /^Active/ }).click(); await expect(page.locator('.session-card')).toHaveCount(2)
  await page.screenshot({path:'../work/screenshots/session-active-focus.png',fullPage:true})
  await page.reload(); await expect(page.getByRole('button',{name:/^Active/})).toHaveAttribute('aria-pressed','true'); await expect(page.locator('.session-card')).toHaveCount(2)
  await page.getByRole('button', { name: /^Finished/ }).click(); await expect(page.locator('.session-card')).toHaveCount(2)
  await page.screenshot({path:'../work/screenshots/session-finished-focus.png',fullPage:true})
  await page.getByRole('button', { name: 'All', exact: true }).click()
  await page.getByRole('searchbox', { name: 'Search sessions' }).fill('keyboard')
  await expect(page.locator('.session-card')).toHaveCount(1)
  await page.getByRole('button', { name: 'Clear search' }).click()
  await page.getByRole('button', { name: 'Filters', exact: true }).click()
  await page.locator('.filter-panel').getByLabel('Studio', { exact: true }).check()
  await page.locator('.filter-panel').getByLabel('Claude Code', { exact: true }).check()
  await expect(page.locator('.session-card')).toHaveCount(3)
  await page.screenshot({path:'../work/screenshots/session-board-filters.png',fullPage:true})
  await page.keyboard.press('Escape'); await expect(page.locator('.filter-panel')).toHaveCount(0)
  await page.getByRole('button', { name: 'Clear all', exact: true }).click()
  await openComposer(page)
  const composer = page.getByRole('dialog')
  await expect(composer).toBeVisible()
  // A new session asks which project before it can be saved; it does not pick the first one for you.
  await expect(composer.getByLabel('Project', { exact: true })).toHaveValue('')
  await page.screenshot({path:'../work/screenshots/session-composer-desktop.png',fullPage:false})
  const promptBox = composer.getByRole('textbox', { name: /^Prompt/ })
  await promptBox.fill('Make session filtering feel effortless')
  await composer.getByLabel('Agent', { exact: true }).selectOption('cline')
  await composer.getByRole('button', { name: 'Model: Agent default', exact: true }).click()
  const modelList = page.getByRole('listbox', { name: 'Model' })
  await expect(modelList.getByRole('option', { name: 'opus', exact: true })).toBeVisible()
  await modelList.getByRole('option', { name: 'opus', exact: true }).click()
  await expect(composer.getByRole('button', { name: 'Model: opus', exact: true })).toBeVisible()
  await composer.getByRole('button', { name: 'Effort: Agent default', exact: true }).click()
  const effortList = page.getByRole('listbox', { name: 'Effort' })
  await effortList.getByRole('option', { name: 'High', exact: true }).click()
  await expect(composer.getByRole('button', { name: 'Effort: High', exact: true })).toBeVisible()
  await composer.getByRole('button', { name: 'Machine & folder', exact: true }).click()
  await composer.getByLabel('Machine', { exact: true }).selectOption('m2')
  await composer.getByLabel('Folder', { exact: false }).fill('/Users/sam/notes')
  await expect(composer.getByText('This machine is offline.', { exact: false })).toBeVisible()
  await composer.getByRole('button', { name: /Use a skill/ }).click()
  const skillSearch = page.getByRole('searchbox', { name: 'Search your skills' })
  await expect(skillSearch).toBeVisible()
  await skillSearch.fill('brain')
  const skillList = page.getByRole('listbox', { name: 'Skill' })
  await expect(skillList.getByRole('option', { name: /brainstorm/ })).toBeVisible()
  // An Archived skill is off every machine, so it is not offered.
  await expect(skillList.getByRole('option', { name: /brainwave/ })).toHaveCount(0)
  await skillList.getByRole('option', { name: /brainstorm/ }).click()
  const withSkill = await promptBox.inputValue()
  // Every Active skill is on every machine from reet's copy: the prompt names it and never fetches its original link.
  expect(withSkill).toContain('Use the brainstorm skill: Example skill for UI verification.')
  expect(withSkill).not.toMatch(/npx skills|github\.com|skills\.sh/)
  await promptBox.fill(`${withSkill}\nKeep the tone calm.`)
  await composer.locator('input[type=file]').setInputFiles({name:'reference.png',mimeType:'image/png',buffer:Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=','base64')})
  await expect(composer.locator('.image')).toHaveCount(1)
  await composer.getByRole('button', { name: 'Add to backlog' }).click()
  await expect(composer).toHaveCount(0); await expect(page.locator('.session-card')).toHaveCount(8)
  expect(box.saves[0].images).toHaveLength(1)
  expect(box.saves[0]).toMatchObject({ agentId: 'm2', dir: '/Users/sam/notes', effort: 'high', model: 'opus', projectId: '', title: 'Make session filtering feel effortless' })
  expect(box.saves[0].prompt).toContain('Use the brainstorm skill: Example skill for UI verification.')
  expect(box.saves[0].prompt).toContain('Keep the tone calm.')
  await page.getByRole('button', { name: 'Edit Make session filtering feel effortless', exact: true }).click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.getByRole('dialog').getByLabel('Session title', { exact: false }).fill('Refine the session filters')
  await page.getByRole('button', { name: 'Save changes', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Refine the session filters', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Delete Refine the session filters', exact: true }).click()
  await page.getByRole('button', { name: 'Delete item', exact: true }).click()
  await expect(page.locator('.session-card')).toHaveCount(7)
  const startCard = page.locator('.session-card').filter({ hasText: 'Cover the session recovery edge cases' })
  await startCard.getByRole('button', { name: 'Start', exact: true }).click()
  await expect(page.locator('.active .session-card')).toHaveCount(3)
  await expect(page.locator('.backlog .session-card')).toHaveCount(2)
  expect(box.starts).toHaveLength(1)
  // Dragging a backlog card onto Active starts it; a card that cannot start says why and stays put.
  const dragCard = page.locator('.session-card').filter({ hasText: 'Give the settings page a proper polish' })
  const startsBeforeDrag = box.starts.length
  await dragCard.dragTo(page.locator('.stage.active'))
  await expect.poll(() => box.starts.length).toBe(startsBeforeDrag + 1)
  await expect(page.locator('.active .session-card').filter({ hasText: 'Give the settings page a proper polish' })).toHaveCount(1)
  const offlineDrag = page.locator('.session-card').filter({ hasText: 'Bring the case studies up to date' })
  const startsBeforeOfflineDrag = box.starts.length
  await offlineDrag.dragTo(page.locator('.stage.active'))
  await expect(page.locator('.notice')).toContainText('reconnecting')
  expect(box.starts).toHaveLength(startsBeforeOfflineDrag)
  await expect(page.locator('.backlog .session-card').filter({ hasText: 'Bring the case studies up to date' })).toHaveCount(1)
  // Launch options travel with a backlog item; YOLO is saved as intent and confirmed only at Start.
  await openComposer(page)
  const options = page.getByRole('dialog')
  await options.getByRole('textbox', { name: /^Prompt/ }).fill('Tighten the checkout copy')
  await options.getByLabel('Project', { exact: true }).selectOption('p1')
  await options.getByLabel('Agent', { exact: true }).selectOption('codex')
  await expect(options.getByRole('group', { name: 'Approvals' })).toBeVisible()
  await expect(options.getByLabel('Start in a fresh worktree')).toBeVisible()
  await options.getByLabel('Start in a fresh worktree').check()
  await options.getByLabel('Base branch').fill('develop')
  await options.getByRole('button', { name: 'YOLO', exact: true }).click()
  await expect(options.getByRole('note')).toContainText('confirm')
  await options.getByRole('button', { name: 'Add to backlog' }).click()
  await expect(options).toHaveCount(0)
  expect(box.saves.at(-1)).toMatchObject({ tool: 'codex', yolo: true, worktree: true, base: 'develop', chat: false })
  const startsBefore = box.starts.length
  const yoloCard = page.locator('.session-card').filter({ hasText: 'Tighten the checkout copy' })
  await yoloCard.getByRole('button', { name: 'Start', exact: true }).click()
  const confirm = page.getByRole('alertdialog')
  await expect(confirm).toContainText('Start this session on YOLO?')
  expect(box.starts).toHaveLength(startsBefore)
  await confirm.getByRole('button', { name: 'Keep asking me' }).click()
  expect(box.starts).toHaveLength(startsBefore)
  await yoloCard.getByRole('button', { name: 'Start', exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Start with YOLO' }).click()
  await expect.poll(() => box.starts.length).toBe(startsBefore + 1)
  // An idea is a placeholder, saved without a prompt. Start on it opens a dialog to refine it, then starts it.
  await openComposer(page)
  const ideaForm = page.getByRole('dialog')
  await ideaForm.getByLabel('Just capture an idea').check()
  await ideaForm.getByLabel('Project', { exact: true }).selectOption('p1')
  await ideaForm.getByRole('button', { name: 'Save idea' }).click()
  await expect(ideaForm.getByRole('alert')).toContainText('title or a note')
  await ideaForm.getByLabel('Session title', { exact: false }).fill('Rethink onboarding')
  await ideaForm.getByRole('button', { name: 'Save idea' }).click()
  await expect(ideaForm).toHaveCount(0)
  expect(box.saves.at(-1)).toMatchObject({ idea: true, prompt: '', title: 'Rethink onboarding' })
  const ideaCard = page.locator('.session-card').filter({ hasText: 'Rethink onboarding' })
  await expect(ideaCard.locator('.idea-badge')).toHaveText('Idea')
  await expect(ideaCard.getByRole('button', { name: 'Start', exact: true })).toBeEnabled()
  await expect(ideaCard.locator('.start-note')).toHaveCount(0)
  const startsAfterIdea = box.starts.length
  // Edit still promotes an idea without starting it.
  await page.getByRole('button', { name: 'Edit Rethink onboarding', exact: true }).click()
  const promote = page.getByRole('dialog')
  await promote.getByLabel('Just capture an idea').uncheck()
  await promote.getByRole('textbox', { name: /^Prompt/ }).fill('Sketch the onboarding flow')
  await promote.getByRole('button', { name: 'Save changes', exact: true }).click()
  await expect(promote).toHaveCount(0)
  expect(box.saves.length).toBeGreaterThan(0)
  await expect(ideaCard.locator('.idea-badge')).toHaveCount(0)
  await expect(ideaCard.getByRole('button', { name: 'Start', exact: true })).toBeEnabled()
  expect(box.starts).toHaveLength(startsAfterIdea)
  const captureIdea = async (title, projectId = 'p1') => {
    await openComposer(page)
    const form = page.getByRole('dialog')
    await form.getByLabel('Just capture an idea').check()
    if (projectId) await form.getByLabel('Project', { exact: true }).selectOption(projectId)
    await form.getByLabel('Session title', { exact: false }).fill(title)
    await form.getByRole('button', { name: 'Save idea' }).click()
    await expect(form).toHaveCount(0)
    return page.locator('.session-card').filter({ hasText: title })
  }
  // Cancel leaves the idea exactly as it was; refining then starting saves it as a normal item and starts it once.
  const notes = await captureIdea('Plan the release notes')
  await expect(notes.locator('.idea-badge')).toHaveText('Idea')
  const savesBeforeRefine = box.saves.length, updatesBeforeRefine = box.updates.length
  const startsBeforeRefine = box.starts.length
  await notes.getByRole('button', { name: 'Start', exact: true }).click()
  const refine = page.getByRole('dialog')
  await expect(refine.getByRole('heading', { name: 'Turn this idea into a session' })).toBeVisible()
  await expect(refine.getByLabel('Just capture an idea')).toHaveCount(0)
  await expect(refine.getByRole('textbox', { name: /^Prompt/ })).toHaveValue('')
  await expect(refine.getByRole('button', { name: 'Start session', exact: true })).toBeEnabled()
  expect(box.starts).toHaveLength(startsBeforeRefine)
  await refine.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(refine).toHaveCount(0)
  await expect(notes.locator('.idea-badge')).toHaveText('Idea')
  expect(box.saves).toHaveLength(savesBeforeRefine)
  expect(box.updates).toHaveLength(updatesBeforeRefine)
  expect(box.starts).toHaveLength(startsBeforeRefine)
  await notes.getByRole('button', { name: 'Start', exact: true }).click()
  await refine.getByRole('textbox', { name: /^Prompt/ }).fill('Draft the release notes for this week')
  await refine.getByRole('button', { name: 'Start session', exact: true }).click()
  await expect(refine).toHaveCount(0)
  await expect.poll(() => box.starts.length).toBe(startsBeforeRefine + 1)
  expect(box.updates.at(-1)).toMatchObject({ idea: false, title: 'Plan the release notes', prompt: 'Draft the release notes for this week' })
  expect(box.starts.at(-1)).toMatchObject({ prompt: 'Draft the release notes for this week' })
  await expect(page.locator('.active .session-card').filter({ hasText: 'Plan the release notes' })).toHaveCount(1)
  await expect(page.locator('.backlog .session-card').filter({ hasText: 'Plan the release notes' })).toHaveCount(0)
  // An idea on an offline machine can still be opened. The dialog says why it can't start yet, and starts once refined.
  const away = await captureIdea('Move the site to the new host', 'p3')
  const startsBeforeAway = box.starts.length
  await away.getByRole('button', { name: 'Start', exact: true }).click()
  const offline = page.getByRole('dialog')
  await offline.getByRole('textbox', { name: /^Prompt/ }).fill('Plan the move')
  await expect(offline.getByRole('note')).toContainText('reconnecting')
  await expect(offline.getByRole('button', { name: 'Start session', exact: true })).toBeDisabled()
  await offline.getByLabel('Project', { exact: true }).selectOption('p1')
  await expect(offline.getByRole('note')).toHaveCount(0)
  await offline.getByRole('button', { name: 'Start session', exact: true }).click()
  await expect(offline).toHaveCount(0)
  await expect.poll(() => box.starts.length).toBe(startsBeforeAway + 1)
  expect(box.updates.at(-1)).toMatchObject({ idea: false, agentId: 'm1', projectId: 'p1', prompt: 'Plan the move' })
  expect(app.errors).toEqual([])
  await app.context.close()
  for (const [width, theme, touch] of [[1440, 'dark', false], [390, 'light', true], [320, 'light', true], [768, 'light', true]]) {
    const app = await workspace(width, theme, touch)
    await app.page.screenshot({ path: `../work/screenshots/session-board-${width}-${theme}.png`, fullPage: true })
    expect(await app.page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    if(touch) expect(await app.page.evaluate(()=>innerWidth)).toBe(width)
    if(width===390) { expect(await app.page.getByRole('searchbox',{name:'Search sessions'}).evaluate(el=>parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(16); await app.page.getByRole('button',{name:/^Active/}).click(); await app.page.screenshot({path:'../work/screenshots/session-mobile-focus.png',fullPage:false}) }
    await openComposer(app.page)
    await expect(app.page.getByRole('dialog')).toBeVisible()
    expect(await app.page.getByRole('dialog').evaluate(el => el.getBoundingClientRect().right <= innerWidth)).toBe(true)
    if(width===390) expect(await app.page.getByRole('dialog').getByRole('textbox',{name:'Prompt',exact:true}).evaluate(el=>parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(16)
    await app.page.screenshot({ path: `../work/screenshots/session-composer-${width}-${theme}.png`, fullPage: false })
    expect(app.errors).toEqual([])
    await app.context.close()
  }
  // Existing persisted `chat` intent survives the new native-interface branding.
  const native = await workspace(390, 'dark', true)
  await openComposer(native.page)
  const form = native.page.getByRole('dialog')
  await form.getByLabel('Project', { exact: true }).selectOption('p1')
  await form.getByLabel('Agent', { exact: true }).selectOption('opencode')
  const opensIn = form.getByRole('group', { name: 'Opens in' })
  await expect(opensIn.getByRole('button', { name: 'OpenCode TUI', exact: true })).toBeVisible()
  const gaffer = opensIn.getByRole('button', { name: 'Chat', exact: true })
  await gaffer.tap()
  await expect(native.page.getByRole('tooltip')).toContainText("Reet's native AI agent control interface.")
  await expect(gaffer).toHaveAttribute('aria-pressed', 'true')
  await form.getByRole('textbox', { name: /^Prompt/ }).fill('Keep this native interface choice')
  await form.getByRole('button', { name: 'Add to backlog' }).click()
  expect(native.box.saves.at(-1)).toMatchObject({ tool: 'opencode', chat: true })
  await native.page.getByRole('button', { name: 'Edit Keep this native interface choice', exact: true }).click()
  await expect(native.page.getByRole('dialog').getByRole('button', { name: 'Chat', exact: true })).toHaveAttribute('aria-pressed', 'true')
  expect(native.errors).toEqual([])
  await native.context.close()
  // A backlog item for a VM saves where it runs, and Start makes the VM, sends the images to it and starts in its project.
  {
    const vmCaps = { ...caps, vmMake: true, vmEnd: true, vmHost: { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20, signIns: ['GH_TOKEN'] } }
    const vmMachines = [{ agentId: 'm1', host: 'Studio', ready: true, serverEnabled: true, capabilities: vmCaps }]
    const clones = [], uploads = []
    const vmProject = { ...project('vp1', 'Reet', '/home/ubuntu/reet/repos/reet', 'vm1'), origin: 'acme/reet', cloned: true, temporary: true }
    const more = {
      '/api/v2/folder-projects': { projects: [{ ...projects[0], remote: 'acme/reet' }, ...projects.slice(1)], savedWaiting: 0 },
      '/api/v2/folder-projects/from-github': request => { clones.push(request.postDataJSON()); return { status: 202, json: { cloneId: 'c'.repeat(32), dir: '~/reet/repos/acme/reet' } } },
      [`/api/v2/folder-projects/clones/${'c'.repeat(32)}`]: () => ({ state: 'done', project: vmProject }),
      '/api/v2/machines/vm1/uploads': () => { uploads.push('vm1'); return { headers: { 'X-Reet-Upload-Path': encodeURIComponent('/tmp/reference.png'), 'X-Reet-Upload-Reference': encodeURIComponent('@/tmp/reference.png') } } },
    }
    const { page, context, box, errors } = await workspace(1440, 'light', false, '/', more, { machines: vmMachines, drafts: [draft('draft-vm', 'Run it in a microVM', 'Try it somewhere safe.', { vm: true, vmFrom: 'github', imageCount: 1, images: [referenceImages[0]] })] })
    await openComposer(page)
    const composer = page.getByRole('dialog')
    await composer.getByLabel('Project', { exact: true }).selectOption('p1')
    await expect(composer.getByRole('radio', { name: 'In a reet microVM' })).toBeChecked()
    await composer.getByRole('textbox', { name: /^Prompt/ }).fill('Save this for a VM')
    await composer.getByRole('button', { name: 'Add to backlog' }).click()
    expect(box.saves.at(-1)).toMatchObject({ vm: true, vmFrom: 'github', projectId: 'p1' })
    await page.locator('.session-card').filter({ hasText: 'Run it in a microVM' }).getByRole('button', { name: 'Start', exact: true }).click()
    await expect.poll(() => box.starts.length).toBe(1)
    expect(clones).toEqual([expect.objectContaining({ vm: true, like: 'p1', from: 'github', repo: 'acme/reet' })])
    expect(uploads).toEqual(['vm1'])
    expect(box.starts[0]).toMatchObject({ id: 'draft-vm', vmProjectId: 'vp1' })
    expect(errors).toEqual([])
    await context.close()
  }
  // A project kept to microVMs: an item queued for the machine is not started there, and says what to do. One with no
  // repository on GitHub is saved to copy its folder, which is the source that can come on.
  {
    const more = { '/api/v2/folder-projects': { projects: [{ ...projects[0], isolation: 'vm' }, ...projects.slice(1)], savedWaiting: 0 } }
    const { page, context, box, errors } = await workspace(1440, 'light', false, '/', more, { drafts: [draft('draft-held', 'Queued for the machine', 'Fix it.')] })
    const card = page.locator('.session-card').filter({ hasText: 'Queued for the machine' })
    await expect(card.getByText('Reet only lets agents work in a microVM. Open this item and save it to start it in one.', { exact: true })).toBeVisible()
    await expect(card.getByRole('button', { name: 'Start', exact: true })).toBeDisabled()
    await page.getByRole('button', { name: 'Edit Queued for the machine', exact: true }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Save changes' }).click()
    await expect.poll(() => box.updates.length).toBe(1)
    expect(box.updates[0]).toMatchObject({ vm: true, vmFrom: 'folder' })
    expect(box.starts).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }
  // A project that does not allow YOLO: an item saved on it is not started, on the machine or in a microVM, and says what to
  // do. Its editor has Ask me chosen and saves that. A start already asked for is left to its answer, and once saved on Ask me it can start.
  for (const [width, theme, touch, vm] of [[1440, 'light', false, false], [390, 'dark', true, true]]) {
    const more = { '/api/v2/folder-projects': { projects: [{ ...projects[0], noYolo: true }, ...projects.slice(1)], savedWaiting: 0 } }
    const { page, context, box, errors } = await workspace(width, theme, touch, '/', more, { drafts: [
      draft('draft-yolo', 'Queued on YOLO', 'Fix it.', { yolo: true, ...(vm && { vm, vmFrom: 'github' }) }), draft('draft-asked', 'Asked for already', 'Fix it.', { yolo: true, starting: true, preparedPrompt: 'Fix it.' })] })
    const why = 'Reet does not allow YOLO. Open this item and save it on Ask me.'
    const card = title => page.locator('.session-card').filter({ has: page.getByRole('heading', { name: title, exact: true }) })
    if (touch) await page.getByRole('button', { name: /^Backlog/ }).first().click()
    await expect(card('Queued on YOLO').getByText(why, { exact: true })).toBeVisible()
    await expect(card('Queued on YOLO').getByRole('button', { name: 'Start', exact: true })).toBeDisabled()
    await expect(card('Asked for already').getByRole('button', { name: 'Retry start', exact: true })).toBeEnabled()
    await card('Queued on YOLO').scrollIntoViewIfNeeded()
    await page.screenshot({ path: `../work/screenshots/no-yolo-board-${width}-${theme}.png` })
    await page.getByRole('button', { name: 'Edit Queued on YOLO', exact: true }).click()
    const composer = page.getByRole('dialog'), approvals = composer.getByRole('group', { name: 'Approvals' })
    const yolo = approvals.getByRole('button', { name: 'YOLO', exact: true }), ask = approvals.getByRole('button', { name: 'Ask me', exact: true })
    await expect(yolo).toBeDisabled()
    await expect(yolo).toHaveAccessibleDescription('Reet does not allow YOLO.')
    await expect(ask).toBeEnabled()
    await expect(ask).toHaveAttribute('aria-pressed', 'true')
    await expect(composer.getByText(/YOLO is saved as a plan only/)).toHaveCount(0)
    await approvals.scrollIntoViewIfNeeded()
    await page.screenshot({ path: `../work/screenshots/no-yolo-composer-${width}-${theme}.png` })
    // Another project allows it, so the choice that was saved is there again.
    await composer.getByLabel('Project', { exact: true }).selectOption('p2')
    await expect(yolo).toHaveAttribute('aria-pressed', 'true')
    await composer.getByLabel('Project', { exact: true }).selectOption('p1')
    await composer.getByRole('button', { name: 'Save changes' }).click()
    await expect.poll(() => box.updates.length).toBe(1)
    expect(box.updates[0]).toMatchObject({ yolo: false, projectId: 'p1' })
    await expect(card('Queued on YOLO').getByRole('button', { name: 'Start', exact: true })).toBeEnabled()
    expect(box.starts).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }
  // Editing a VM item while its machine offers no VM keeps it a VM item; picking On the machine is what changes it.
  {
    const item = draft('draft-vm2', 'Keep me in a VM', 'Typo to fix.', { vm: true, vmFrom: 'folder' })
    const { page, context, box, errors } = await workspace(1440, 'light', false, '/', {}, { drafts: [item] })
    await page.getByRole('button', { name: 'Edit Keep me in a VM', exact: true }).click()
    const composer = page.getByRole('dialog')
    await composer.getByRole('textbox', { name: /^Prompt/ }).fill('Typo fixed.')
    await composer.getByRole('button', { name: 'Save changes' }).click()
    await expect.poll(() => box.updates.length).toBe(1)
    expect(box.updates[0]).toMatchObject({ vm: true, vmFrom: 'folder' })
    expect(errors).toEqual([])
    await context.close()
  }
  {
    const vmCaps = { ...caps, vmMake: true, vmEnd: true, vmHost: { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20, signIns: ['GH_TOKEN'] } }
    const more = { '/api/v2/folder-projects': { projects: [{ ...projects[0], remote: 'acme/reet' }, ...projects.slice(1)], savedWaiting: 0 } }
    const { page, context, box, errors } = await workspace(1440, 'light', false, '/', more, { machines: [{ agentId: 'm1', host: 'Studio', ready: true, serverEnabled: true, capabilities: vmCaps }], drafts: [draft('draft-vm3', 'Move me out', 'On the machine now.', { vm: true, vmFrom: 'github' })] })
    await page.getByRole('button', { name: 'Edit Move me out', exact: true }).click()
    const composer = page.getByRole('dialog')
    await composer.getByRole('radio', { name: 'On the machine' }).check()
    await composer.getByRole('button', { name: 'Save changes' }).click()
    await expect.poll(() => box.updates.length).toBe(1)
    expect(box.updates[0].vm).toBe(false)
    expect(errors).toEqual([])
    await context.close()
  }
  // A VM already made for an item is found again after a reload, whether its start failed or came back not started, and
  // is let go only once a session started in it.
  for (const first of ['refused', 'not started', 'started', 'moved out']) {
    const vmCaps = { ...caps, vmMake: true, vmEnd: true, vmHost: { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20, signIns: ['GH_TOKEN'] } }
    const clones = []
    const vmProject = { ...project('vp1', 'Reet', '/home/ubuntu/reet/repos/reet', 'vm1'), origin: 'acme/reet', cloned: true, temporary: true }
    const more = {
      '/api/v2/folder-projects': () => ({ projects: [{ ...projects[0], remote: 'acme/reet' }, ...projects.slice(1), ...(clones.length ? [vmProject] : [])], savedWaiting: 0 }),
      '/api/v2/folder-projects/from-github': request => { clones.push(request.postDataJSON()); return { status: 202, json: { cloneId: 'c'.repeat(32), dir: '~/reet/repos/acme/reet' } } },
      [`/api/v2/folder-projects/clones/${'c'.repeat(32)}`]: () => ({ state: 'done', project: vmProject }),
      '/api/v2/machines/vm1/uploads': () => ({ headers: { 'X-Reet-Upload-Path': encodeURIComponent('/tmp/reference.png'), 'X-Reet-Upload-Reference': encodeURIComponent('@/tmp/reference.png') } }),
    }
    const { page, context, box, errors } = await workspace(1440, 'light', false, '/', more, { machines: [{ agentId: 'm1', host: 'Studio', ready: true, serverEnabled: true, capabilities: vmCaps }], drafts: [draft('draft-vm', 'Reuse my VM', 'Try it again.', { vm: true, vmFrom: 'github' })] })
    box.startAnswer = n => n > 1 ? undefined : first === 'refused' || first === 'moved out' ? { status: 502, json: { error: 'bad gateway' } } : first === 'not started' ? { ...session('started-draft-vm', 'Reuse my VM'), state: 'ended' } : undefined
    const start = () => page.locator('.session-card').filter({ hasText: 'Reuse my VM' }).getByRole('button', { name: 'Start', exact: true }).click()
    await start()
    await expect.poll(() => box.starts.length).toBe(1)
    expect(clones).toHaveLength(1)
    // The item is back in the backlog, as when its session is gone.
    box.drafts.find(d => d.id === 'draft-vm').sessionId = ''; box.sessions = box.sessions.filter(x => x.id !== 'started-draft-vm')
    // Edited to run on the machine since its VM was made, so that VM is not used.
    if (first === 'moved out') box.drafts.find(d => d.id === 'draft-vm').vm = false
    await page.reload()
    await expect(page.locator('.session-card').filter({ hasText: 'Reuse my VM' })).toBeVisible()
    if (first === 'moved out') {
      await start(); await expect.poll(() => box.starts.length).toBe(2)
      expect(clones).toHaveLength(1)
      expect(box.starts[1].vmProjectId).toBeFalsy()
    } else if (first === 'started') {
      // Started, so the VM is the session's: a second start of the item would make its own.
      await start(); await expect.poll(() => box.starts.length).toBe(2)
      expect(clones).toHaveLength(2)
    } else {
      await start(); await expect.poll(() => box.starts.length).toBe(2)
      expect(clones).toHaveLength(1)
      expect(box.starts[1]).toMatchObject({ id: 'draft-vm', vmProjectId: 'vp1' })
    }
    expect(errors.filter(e => !/502/.test(e))).toEqual([])
    await context.close()
  }
  // A VM item is not saved as one for a folder copy with no project, nor for a machine that offers no VM.
  {
    const item = draft('draft-vm4', 'Copy with no project', 'Needs a project.', { vm: true, vmFrom: 'folder', projectId: '' })
    const { page, context, box, errors } = await workspace(1440, 'light', false, '/', {}, { drafts: [item] })
    await page.getByRole('button', { name: 'Edit Copy with no project', exact: true }).click()
    const composer = page.getByRole('dialog')
    await composer.getByRole('textbox', { name: /^Prompt/ }).fill('Needs a project, still.')
    await composer.getByRole('button', { name: 'Save changes' }).click()
    await expect(composer).toContainText('Copying a folder needs a project.')
    expect(box.updates).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }
  {
    const vmCaps = { ...caps, vmMake: true, vmEnd: true, vmHost: { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20, signIns: ['GH_TOKEN'] } }
    const two = [{ agentId: 'm1', host: 'Studio', ready: true, serverEnabled: true, capabilities: vmCaps }, { agentId: 'm2', host: 'MacBook Pro', ready: true, serverEnabled: true, capabilities: caps }]
    const { page, context, box, errors } = await workspace(1440, 'light', false, '/', {}, { machines: two, drafts: [draft('draft-vm5', 'Move to a machine without VMs', 'Run it somewhere else.', { vm: true, vmFrom: 'github' })] })
    await page.getByRole('button', { name: 'Edit Move to a machine without VMs', exact: true }).click()
    const composer = page.getByRole('dialog')
    await composer.getByLabel('Project', { exact: true }).selectOption('p3')
    await composer.getByRole('button', { name: 'Save changes' }).click()
    await expect.poll(() => box.updates.length).toBe(1)
    expect(box.updates[0]).toMatchObject({ agentId: 'm2', vm: false })
    expect(errors).toEqual([])
    await context.close()
  }
  console.log('Session board: launch links and project handoffs, stage views, combined filters, offline capture, edit, delete, start, light/dark and responsive checks passed.')
} finally { await browser.close() }

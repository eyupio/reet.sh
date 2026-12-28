import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { openWorkspace } from './helpers/workspace.mjs'
import { terminalStarts } from './helpers/starts.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS || `${process.env.RUNNER_TEMP || '/tmp'}/terminal-browser/workbench`
await mkdir(shots, { recursive: true })
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const now = Date.now()
const provider = { id: 'a'.repeat(32), revision: 1, name: 'Test Gaffer', kind: 'openai_compatible', baseUrl: 'https://example.test/v1', model: 'test', enabled: true, isDefault: true, allowSessions: true, allowCode: true, hasKey: true, createdAt: now, updatedAt: now }
const capabilities = { protocolVersion: 1, os: 'linux', osUser: 'dev', terminalEnabled: true, terminalControl: true, healthEnabled: true, readiness: 'ready', launch: true, agentsV2: true, acp: true, browse: true, tools: ['claude'], acpAgents: [{ tool: 'claude', adapter: 'claude-agent-acp', state: 'available' }] }
const machine = { agentId: 'm1', host: 'Workshop', ready: true, serverEnabled: true, capabilities }
const project = { id: 'p1', host: 'm1', machine: 'Workshop', dir: '/work/reet', name: 'Reet', isRepo: true, baseBranch: 'main', worktreeDefault: 'inherit', defaultTool: 'claude', defaultModel: '', defaultEffort: '', hasStarterPrompt: false, colour: '', position: 0, createdAt: now, updatedAt: now, version: 1 }

async function open({ width = 1440, theme = 'dark', routes = {}, status } = {}) {
  const w = await openWorkspace(browser, { width, height: 1100, theme, touch: width < 1000, status, terminalMachines: [machine], terminalStatus: { configured: true, available: true, reason: '' }, routes: {
    '/api/v2/machines/health': { serverNow: now, machines: [{ ...machine, state: 'connected' }] },
    '/api/v2/folder-projects': { projects: [project], savedWaiting: 0 },
    '/api/v2/gaffer/providers': { providers: [provider], presets: [], available: true, canUseLocal: true, maxProviders: 12 },
    '/api/v2/settings/yolo': { allowed: false },
    ...routes,
  } })
  const writes = []
  w.page.on('request', r => { if (new URL(r.url()).pathname.startsWith('/api/') && r.method() !== 'GET') writes.push({ path: new URL(r.url()).pathname, body: r.postDataJSON() }) })
  return { ...w, writes }
}

const workbench = page => page.getByRole('region', { name: 'Start work', exact: true })
const noSideways = page => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)

try {
  for (const theme of ['light', 'dark']) for (const width of [320, 390, 960, 1440]) {
    const w = await open({ width, theme })
    try {
      const { page } = w
      await page.goto(base)
      const start = workbench(page)
      await expect(start).toBeVisible()
      // Quick-start buttons and a single explanation of where Factory work goes.
      const guide = page.getByRole('region', { name: 'Your first session' })
      await expect(guide).toBeVisible()
      const waiting = page.getByRole('region', { name: 'Waiting for you', exact: true })
      await expect(waiting).toBeVisible()
      expect((await waiting.boundingBox()).y).toBeLessThan((await guide.boundingBox()).y)
      await expect(start.getByRole('article')).toHaveCount(0)
      await expect(start.getByRole('img')).toHaveCount(0)
      await expect(start.getByRole('heading')).toHaveText(['Start work'])
      // Keep direct work and reviewed delivery together, with secondary actions below.
      const buttons = start.locator('.btn')
      await expect(buttons).toHaveText(['Work with an agent', 'Deliver a change'])
      await expect(start.locator('.later')).toHaveText(['Open terminal', 'Save for later'])
      await expect(page.getByRole('button', { name: 'Deliver a change', exact: true })).toHaveCount(1)
      await expect(start).toContainText('let Factory run it')
      await expect(page.getByRole('button', { name: 'New session', exact: true })).toHaveCount(0)
      await expect(page.getByRole('button', { name: 'Work with an agent', exact: true })).toHaveCount(1)
      expect((await buttons.first().boundingBox()).height).toBeGreaterThanOrEqual(44)
      for (const name of ['Deliver a change', 'Open terminal', 'Save for later']) expect((await start.getByRole('button', { name, exact: true }).boundingBox()).height).toBeGreaterThanOrEqual(44)
      // The whole block is short: it is a prompt to start, not a page of its own.
      expect((await start.boundingBox()).height).toBeLessThanOrEqual(width < 500 ? 320 : 200)
      expect(await noSideways(page)).toBe(true)
      expect(await page.evaluate(() => localStorage.getItem('reet.home.view.1'))).toBeNull()
      expect(w.writes).toEqual([])
      await page.screenshot({ path: `${shots}/home-${width}-${theme}.png`, fullPage: true })

      // Factory starts directly from Home. Merely opening or dismissing the composer makes no model or session write.
      const factory = start.getByRole('button', { name: 'Deliver a change', exact: true })
      await expect(factory).toHaveAccessibleDescription('Review a plan, then let Factory run it.')
      await buttons.first().focus()
      await page.keyboard.press('Tab')
      await expect(factory).toBeFocused()
      await page.keyboard.press('Enter')
      const outcome = page.getByRole('region', { name: 'New Factory outcome', exact: true })
      await expect(outcome.getByRole('textbox', { name: 'Outcome', exact: true })).toBeVisible()
      expect(new URL(page.url()).pathname).toBe('/factory')
      expect(w.writes).toEqual([])
      await page.keyboard.press('Escape')
      await expect(outcome).toHaveCount(0)
      await expect(factory).toBeFocused()
      await page.goForward()
      await expect(outcome).toBeVisible()
      await expect(page.locator('dialog[open]')).toHaveCount(0)
      await page.goBack()
      await expect(factory).toBeFocused()

      await start.getByRole('button', { name: 'Work with an agent', exact: true }).click()
      await expect(page.getByRole('region', { name: 'Start an agent', exact: true })).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(page.getByRole('region', { name: 'Start an agent', exact: true })).toHaveCount(0)

      // Planning opens the real composer, and closing it returns focus to the now-visible planning tab.
      await start.getByRole('button', { name: 'Save for later', exact: true }).click()
      const plan = page.getByRole('dialog', { name: 'A little planning. Proper progress.', exact: true })
      await expect(plan).toBeVisible()
      await plan.getByRole('button', { name: 'Close session composer', exact: true }).click()
      const planning = page.getByRole('button', { name: 'Board', exact: true })
      await expect(planning).toHaveAttribute('aria-pressed', 'true')
      await expect(planning).toBeFocused()
      await page.reload()
      await expect(planning).toHaveAttribute('aria-pressed', 'true')
      await expect(workbench(page)).toHaveCount(0)
      await expect(page.getByRole('button', { name: 'New session', exact: true })).toBeVisible()
      // The board has one way to start something: New session, whose dialog also offers a Factory outcome.
      await expect(page.getByRole('button', { name: 'New Factory outcome', exact: true })).toHaveCount(0)
      await expect(page.getByRole('button', { name: 'Start a session', exact: true })).toHaveCount(0)
      expect(w.writes).toEqual([])

      await page.goto(`${base}/factory`)
      const welcome = page.getByRole('region', { name: 'No pipelines yet.', exact: true })
      await expect(welcome).toBeVisible()
      await expect(page.locator('.counts')).toHaveCount(0)
      // The empty Factory is one line and the button: no brief to fill in, no examples, no job sheet.
      await expect(welcome.getByRole('listitem')).toHaveCount(0)
      await expect(welcome.getByRole('textbox')).toHaveCount(0)
      await expect(welcome.getByRole('button')).toHaveCount(1)
      await expect(page.getByRole('navigation', { name: 'Filter the floor', exact: true })).toHaveCount(0)
      expect(await noSideways(page)).toBe(true)
      await page.screenshot({ path: `${shots}/factory-${width}-${theme}.png`, fullPage: true })
      expect(w.writes).toEqual([])
      await welcome.getByRole('button', { name: 'New Factory outcome', exact: true }).click()
      await expect(outcome.getByRole('textbox', { name: 'Outcome', exact: true })).toHaveValue('')
      await page.keyboard.press('Escape')
      await expect(outcome).toHaveCount(0)
      await expect(welcome.getByRole('button', { name: 'New Factory outcome', exact: true })).toBeFocused()
      expect(w.writes).toEqual([])
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }

  // Deliver a change uses the same accent as Work with an agent in both themes, including hover and focus.
  for (const theme of ['light', 'dark']) {
    const w = await open({ width: 1440, theme })
    try {
      const { page } = w
      await page.goto(base)
      const guide = page.getByRole('region', { name: 'Your first session', exact: true })
      await expect(guide).toBeVisible()
      await guide.getByRole('button', { name: 'Not now', exact: true }).click()
      await expect(guide).toHaveCount(0)
      const start = workbench(page)
      const agent = start.getByRole('button', { name: 'Work with an agent', exact: true })
      const factory = start.getByRole('button', { name: 'Deliver a change', exact: true })
      const paint = button => button.evaluate(el => { const s = getComputedStyle(el); return { background: s.backgroundColor, ink: s.color, outline: s.outlineColor } })
      // Dismissing the guide turns both buttons orange over a short transition, so wait for it to finish.
      await expect(agent).toHaveCSS('background-color', 'rgb(184, 66, 22)')
      await expect(factory).toHaveCSS('background-color', 'rgb(184, 66, 22)')
      const restAgent = await paint(agent), restFactory = await paint(factory)
      expect(restFactory.background).toBe(restAgent.background)
      expect(restFactory.background).toBe('rgb(184, 66, 22)')
      expect(restFactory.ink).toBe(restAgent.ink)
      expect(restFactory.ink).toBe('rgb(255, 255, 255)')
      await agent.hover()
      await page.waitForTimeout(250)
      const hoverAgent = (await paint(agent)).background
      expect(hoverAgent).not.toBe(restAgent.background)
      await factory.hover()
      await page.waitForTimeout(250)
      expect((await paint(factory)).background).toBe(hoverAgent)
      await agent.focus()
      await page.keyboard.press('Tab')
      await expect(factory).toBeFocused()
      const focusFactory = await factory.evaluate(el => ({ visible: el.matches(':focus-visible'), color: getComputedStyle(el).outlineColor, style: getComputedStyle(el).outlineStyle }))
      await page.keyboard.press('Shift+Tab')
      await expect(agent).toBeFocused()
      const focusAgent = await agent.evaluate(el => ({ visible: el.matches(':focus-visible'), color: getComputedStyle(el).outlineColor, style: getComputedStyle(el).outlineStyle }))
      expect(focusFactory.visible).toBe(true)
      expect(focusFactory.style).not.toBe('none')
      expect(focusFactory.color).toBe(focusAgent.color)
      expect(focusFactory.color).toBe(theme === 'light' ? 'rgb(184, 66, 22)' : 'rgb(237, 151, 110)')
      expect(w.writes).toEqual([])
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }

  // Words typed in Start an agent go on, with the project, to Save for later or to Factory; nothing starts and nothing is written.
  for (const [width, theme] of [[1440, 'light'], [390, 'dark']]) {
    const w = await open({ width, theme })
    try {
      const { page } = w
      await page.goto(base)
      const agent = page.getByRole('region', { name: 'Start an agent', exact: true })
      const fill = async text => {
        await workbench(page).getByRole('button', { name: 'Work with an agent', exact: true }).click()
        await agent.getByLabel('Project', { exact: true }).selectOption('p1')
        await agent.getByLabel('Opening prompt').fill(text)
      }
      await fill('Fix the failing retry test and run the suite.')
      await expect(agent.getByText('Not ready to start?')).toContainText('Your prompt and project go with it.')
      await agent.getByText('Not ready to start?').scrollIntoViewIfNeeded()
      await page.screenshot({ path: `${shots}/handoff-${width}-${theme}.png` })
      if (width < 1000) for (const name of ['Save for later', 'deliver it as a reviewed change']) expect((await agent.getByRole('button', { name, exact: true }).boundingBox()).height).toBeGreaterThanOrEqual(44)
      await agent.getByRole('button', { name: 'Save for later', exact: true }).click()
      await expect(agent).toHaveCount(0)
      const plan = page.getByRole('dialog', { name: 'A little planning. Proper progress.', exact: true })
      await expect(plan.getByRole('textbox', { name: 'Prompt', exact: true })).toHaveValue('Fix the failing retry test and run the suite.')
      await expect(plan.getByRole('combobox', { name: 'Project', exact: true })).toHaveValue('p1')
      // Carried words are the person's: closing asks before they are thrown away.
      await plan.getByRole('button', { name: 'Close session composer', exact: true }).click()
      await expect(plan.getByText('Discard your unsaved changes?')).toBeVisible()
      await plan.getByRole('button', { name: 'Discard changes', exact: true }).click()
      await expect(plan).toHaveCount(0)
      await page.getByRole('button', { name: 'List', exact: true }).click()

      await fill('Fix the failing retry test and run the suite.')
      await agent.getByRole('button', { name: 'deliver it as a reviewed change', exact: true }).click()
      const outcome = page.getByRole('region', { name: 'New Factory outcome', exact: true })
      await expect(outcome.getByRole('textbox', { name: 'Outcome', exact: true })).toHaveValue('Fix the failing retry test and run the suite.')
      await expect(outcome.getByRole('combobox', { name: 'Project', exact: true })).toHaveValue('p1')
      expect(new URL(page.url()).search).toBe('?outcome=1&project=p1')
      await page.keyboard.press('Escape')
      await expect(outcome).toHaveCount(0)

      // A work order pasted as the prompt is offered to Factory's review, word for word, instead of starting as a prompt.
      const order = '---\nreet: work-order/1\ntitle: Retry test\n---\nFix the failing retry test.'
      await fill(order)
      await expect(agent.getByText('This is a work order from another agent.')).toBeVisible()
      // It is said once, as where it goes, not also as a refused prompt; the field still points at that sentence.
      await expect(agent.getByText('Start the prompt with a word, not a dash.')).toHaveCount(0)
      await expect(agent.getByLabel('Opening prompt')).toHaveAccessibleDescription(/This is a work order from another agent/)
      await page.screenshot({ path: `${shots}/handoff-order-${width}-${theme}.png` })
      await agent.getByRole('button', { name: 'Review the work order', exact: true }).click()
      await expect(outcome.getByRole('textbox', { name: 'Outcome', exact: true })).toHaveValue(order)
      await expect(outcome.getByRole('button', { name: 'Read the work order', exact: true })).toBeVisible()
      await page.keyboard.press('Escape')
      expect(w.writes).toEqual([])
      expect(await noSideways(page)).toBe(true)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }

  // The launch bar and the backlog's composer offer a pasted work order to Factory's review too, and write nothing.
  for (const [width, theme] of [[1440, 'light'], [390, 'dark']]) {
    const order = '---\nreet: work-order/1\ntitle: Retry test\n---\nFix the failing retry test.'
    const saved = { id: 'd1', title: 'From another agent', prompt: `Here it is:\n${order}`, agentId: 'm1', projectId: 'p1', dir: '/work/reet', tool: 'claude', model: '', effort: '', imageCount: 0, images: [], starting: false, version: 1, createdAt: now, updatedAt: now }
    const w = await open({ width, theme, routes: { '/api/v2/folder-projects': { projects: [project, { ...project, id: 'p2', name: 'Other', dir: '/work/other' }], savedWaiting: 0 }, '/api/v2/session-backlog': { drafts: [saved] }, '/api/v2/session-backlog/d1': saved } })
    try {
      const { page } = w
      const outcome = page.getByRole('region', { name: 'New Factory outcome', exact: true })
      const review = async (form, text) => {
        const button = form.getByRole('button', { name: 'Review the work order', exact: true })
        await button.scrollIntoViewIfNeeded()
        if (width < 1000) expect((await button.boundingBox()).height).toBeGreaterThanOrEqual(44)
        // Nothing beside it covers its lower edge.
        expect(await button.evaluate(el => { const r = el.getBoundingClientRect(); return el.contains(document.elementFromPoint(r.x + r.width / 2, r.bottom - 2)) })).toBe(true)
        expect(await noSideways(page)).toBe(true)
        await button.click()
        await expect(form).toHaveCount(0)
        await expect(outcome.getByRole('textbox', { name: 'Outcome', exact: true })).toHaveValue(text)
        await expect(outcome.getByRole('combobox', { name: 'Project', exact: true })).toHaveValue('p1')
        await page.keyboard.press('Escape')
        await expect(outcome).toHaveCount(0)
      }

      await page.goto(`${base}/?projects=p1#launch`)
      const bar = page.getByRole('dialog', { name: 'Start a session', exact: true })
      const job = bar.getByRole('textbox', { name: 'Describe the job', exact: true })
      await job.fill('Fix the failing retry test.')
      await expect(bar.getByText('This is a work order from another agent.')).toHaveCount(0)
      await job.fill(order)
      await expect(bar.getByText('Start the prompt with a word, not a dash.')).toHaveCount(0)
      await expect(job).toHaveAccessibleDescription(/This is a work order from another agent/)
      await expect(bar.getByRole('button', { name: 'Start the session', exact: true })).toBeDisabled()
      await page.screenshot({ path: `${shots}/order-launch-${width}-${theme}.png` })
      await review(bar, order)

      await page.goto(base)
      await page.getByRole('button', { name: 'Board', exact: true }).click()
      const add = page.getByRole('button', { name: 'Add session to backlog', exact: true })
      await add.click()
      const plan = page.getByRole('dialog', { name: 'A little planning. Proper progress.', exact: true })
      await plan.getByRole('combobox', { name: 'Project', exact: true }).selectOption('p1')
      await plan.getByRole('textbox', { name: 'Prompt', exact: true }).fill(order)
      await expect(plan.getByText('The saved item stays in your backlog as it was.')).toHaveCount(0)
      await plan.getByRole('button', { name: 'Add to backlog', exact: true }).click()
      await expect(plan.getByRole('alert')).toHaveText('A work order is not a prompt, so it cannot be saved here. Choose Review the work order.')
      const prompt = plan.getByRole('textbox', { name: 'Prompt', exact: true })
      await prompt.fill('Fix the failing retry test.')
      await expect(plan.getByRole('alert')).toHaveCount(0)
      await prompt.fill(order)
      await page.screenshot({ path: `${shots}/order-composer-${width}-${theme}.png` })
      await review(plan, order)
      await expect(add).toBeFocused()

      // A saved item that holds one is offered the same way, and stays in the backlog.
      await page.getByRole('button', { name: 'Board', exact: true }).click()
      const change = page.getByRole('button', { name: 'Edit From another agent', exact: true })
      await change.click()
      const edit = page.getByRole('dialog', { name: 'Edit session', exact: true })
      await expect(edit.getByText('The saved item stays in your backlog as it was.')).toBeVisible()
      await review(edit, saved.prompt)
      await expect(change).toBeFocused()
      expect(w.writes).toEqual([])
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }

  // Direct work remains available without a Factory provider or project.
  {
    const w = await open({ routes: {
      '/api/v2/folder-projects': { projects: [], savedWaiting: 0 },
      '/api/v2/gaffer/providers': { providers: [], available: false },
    } })
    try {
      await w.page.goto(base)
      const start = workbench(w.page)
      await expect(start).toBeVisible()
      await expect(start.getByRole('button', { name: 'Deliver a change' })).toBeVisible()
      await start.getByRole('button', { name: 'Work with an agent' }).click()
      await expect(w.page.getByRole('region', { name: 'Start an agent', exact: true })).toBeVisible()
      expect(w.writes).toEqual([])
    } finally { await w.context.close() }
  }
  // Existing backlog work keeps the board as the initial view rather than being hidden by the empty-session launcher.
  {
    const w = await open({ routes: { '/api/v2/session-backlog': { drafts: [{ id: 'd1', title: 'Saved idea', prompt: '', idea: true, agentId: 'm1', projectId: 'p1', dir: '/work/reet', tool: 'claude', model: '', effort: '', imageCount: 0, starting: false, version: 1, createdAt: now, updatedAt: now }] } } })
    try {
      await w.page.goto(base)
      await expect(w.page.getByRole('button', { name: 'Board', exact: true })).toHaveAttribute('aria-pressed', 'true')
      await expect(w.page.getByText('Saved idea', { exact: true })).toBeVisible()
      await expect(workbench(w.page)).toHaveCount(0)
      expect(w.writes).toEqual([])
    } finally { await w.context.close() }
  }
  // With no machine connected the one next step is to connect one, not to start something that cannot run.
  {
    const w = await open({ routes: { '/api/v2/machines/health': { serverNow: now, machines: [] }, '/api/v2/terminal/machines': { machines: [] } } })
    try {
      await w.page.goto(base)
      const start = workbench(w.page)
      await expect(start).toBeVisible()
      await expect(start.getByRole('link', { name: 'Add a machine', exact: true })).toHaveAttribute('href', '/machines#add-machine')
      await expect(start.getByRole('button', { name: 'Work with an agent', exact: true })).toHaveCount(0)
      await expect(start.getByRole('button', { name: 'Open terminal', exact: true })).toHaveCount(0)
      await expect(start.getByRole('button', { name: 'Save for later', exact: true })).toBeVisible()
      expect(w.writes).toEqual([])
    } finally { await w.context.close() }
  }
  // Failed and loading reads are never advertised as an empty workspace, and a viewer receives no launch controls.
  for (const config of [
    { routes: { '/api/v2/terminal/sessions': { status: 503, json: { error: 'Unavailable' } } } },
    { status: { user: { id: 2, name: 'Reader', role: 'viewer' } } },
  ]) {
    const w = await open(config)
    try {
      await w.page.goto(base)
      if (!config.status) { await expect(w.page.getByRole('alert')).toBeVisible(); await expect(w.page.getByRole('button', { name: 'Reload page', exact: true })).toBeVisible() }
      else await expect(w.page.getByRole('heading', { name: 'Home', exact: true })).toBeVisible()
      await expect(workbench(w.page)).toHaveCount(0)
      expect(w.writes).toEqual([])
    } finally { await w.context.close() }
  }
  // The plain-terminal choice posts one start of a shell, not an agent's or a Factory request.
  {
    const w = await open()
    const posts = await terminalStarts(w.page, body => ({ id: 'created-shell', agentId: body.agentId, title: body.title, state: 'running', createdAt: now, updatedAt: now }))
    try {
      await w.page.route(url => new URL(url).pathname === '/sessions', route => route.fulfill({ contentType: 'text/html', body: '<title>Terminal opened</title>' }))
      await w.page.goto(base)
      await workbench(w.page).getByRole('button', { name: 'Open terminal', exact: true }).click()
      await w.page.getByRole('region', { name: 'New terminal session' }).getByRole('button', { name: 'New terminal', exact: true }).click()
      await expect(w.page).toHaveURL(/view=terminal&agent=m1&start=[0-9a-f]{32}$/)
      expect(posts).toEqual([expect.objectContaining({ agentId: 'm1', where: 'machine' })])
      expect(w.writes.map(write => write.path)).toEqual(['/api/v2/terminal/starts'])
      expect(w.writes[0].body.tool).toBeUndefined()
    } finally { await w.context.close() }
  }
  console.log('Workbench: direct session and reviewed delivery choices; direct Factory and planning flows; both themes at phone, tablet and desktop widths; read failures and read-only accounts preserved.')
} finally { await browser.close() }

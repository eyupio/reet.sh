import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace } from './helpers/workspace.mjs'

// The Usage page: every agent's plan left and the tokens its sessions reported in a period, Gaffer's own requests and the
// sessions behind the figures. Every agent always has a block that says what is known, or why nothing is. Runs against
// the built app with every API answer mocked; the controller's figures have their own Go tests.
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173', shots = process.env.REET_UI_SCREENSHOTS || '/tmp/reet-usage'
await mkdir(shots, { recursive: true })
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY ? new RegExp(process.env.REET_E2E_ONLY, 'i') : null
const run = name => !only || only.test(name)

const now = Date.now(), minute = 60_000, hour = 60 * minute, day = 24 * hour
const caps = { protocolVersion: 1, os: 'linux', osUser: 'sam', terminalEnabled: true, terminalControl: true, healthEnabled: true, readiness: 'ready', launch: true, acp: true, tools: ['claude', 'codex', 'opencode'] }
const machine = (agentId, host, reads = true, over = {}) => ({ agentId, host, ready: true, serverEnabled: true, capabilities: { ...caps, agentAccounts: reads, ...over } })
const accounts = list => ({ state: 'read', sentence: '', planLimits: true, checkedAt: now, accounts: list })
const claudePlan = { tool: 'claude', state: 'signed_in', method: 'subscription', account: 'sam@example.test', plan: 'max', limitsState: 'read', limitsAt: now - 3 * minute, limits: [{ kind: 'session', usedPercent: 19, resetsAt: now + 2 * hour + 10 * minute }, { kind: 'week', usedPercent: 90, resetsAt: now + 3 * day }] }
const codexKey = { tool: 'codex', state: 'signed_in', method: 'api_key', limitsState: 'unsupported' }
// Any agent a machine reads can carry windows: the blocks draw whatever arrives, scoped and monthly windows included.
const clinePlan = { tool: 'cline', state: 'signed_in', method: 'subscription', plan: 'ClinePass', limitsState: 'read', limitsAt: now, limits: [{ kind: 'week', usedPercent: 20 }] }
const opencodePlan = { tool: 'opencode', state: 'signed_in', method: 'subscription', account: 'sam-go', plan: 'go', limitsState: 'read', limitsAt: now - minute, limits: [{ kind: 'session', usedPercent: 10, resetsAt: now + 3 * hour }, { kind: 'week', usedPercent: 50 }, { kind: 'month', usedPercent: 25, resetsAt: now + 12 * day }] }
const copilotPlan = { tool: 'copilot', state: 'signed_in', method: 'subscription', account: 'sam-gh', plan: 'pro', limitsState: 'read', limitsAt: now - minute, limits: [{ kind: 'month', label: 'Premium', usedPercent: 30 }, { kind: 'month', label: 'Chat', usedPercent: 0 }, { kind: 'month', label: 'Completions', usedPercent: 95 }] }
const agyPlan = { tool: 'antigravity', state: 'signed_in', method: 'subscription', account: 'sam@example.test', plan: 'pro', limitsState: 'rate_limited', limitsAt: now - 12 * minute, limits: [{ kind: 'week', label: 'Other models', usedPercent: 40 }] }
const ollamaPlan = { tool: 'ollama', state: 'signed_in', method: 'subscription', account: 'sam@example.com', plan: 'pro', limitsState: 'read', limitsAt: now - minute, limits: [{ kind: 'month', label: 'Included credits', usedPercent: 100 }] }
const AGENTS = [['claude', 'Claude Code', 'chat'], ['codex', 'Codex', 'chat'], ['opencode', 'OpenCode', 'chat'], ['cline', 'Cline', 'chat'], ['antigravity', 'Google Antigravity (AGY)', 'chat'], ['copilot', 'GitHub Copilot', 'terminal_only']]
const zero = () => AGENTS.map(([tool, name, reports]) => ({ tool, name, reports, input: 0, output: 0, cached: 0, sessions: 0, factoryStages: 0 }))
const session = (id, over = {}) => ({ id, title: `Session ${id}`, tool: 'claude', model: 'made-up-large', agentId: 'a1', host: 'studio', projectId: null, structured: true, state: 'ended', archived: false, factory: false, input: 1000, output: 200, cached: 0, lastAt: now - 10 * minute, contextUsed: 0, contextSize: 0, ...over })
// Ollama Cloud's read: the instance account's totals for the range the page asked for.
const ollama = range => ({ state: 'ok', range, checkedAt: now - minute, sentence: 'Ollama Cloud usage for the instance account.', from: new Date(now - day).toISOString(), until: new Date(now).toISOString(), totals: { requestCount: 42, usageUsd: 0.42, inputTokens: 90_000, cachedInputTokens: 0, outputTokens: 10_000 } })
// opencode's local store: one day and one model, with one unreadable entry left out.
const opencodeTokens = { input: 1_000, output: 200, reasoning: 50, cacheRead: 300, cacheWrite: 10 }
const opencodeUsage = { directory: '/home/sam/.local/share/opencode', from: Date.UTC(2026, 10, 27, 10), to: Date.UTC(2026, 10, 27, 11), days: [{ date: '2026-11-27', tokens: opencodeTokens, cost: 0.12, messages: 2 }], models: [{ provider: 'anthropic', model: 'claude-sonnet-4-5', tokens: opencodeTokens, cost: 0.12, messages: 2 }], tokens: opencodeTokens, cost: 0.12, messages: 2, skipped: 1 }

// The figures for a range: today is smaller than seven days, so a period change shows in the totals.
function figures(from, to, { since = now - 20 * day, more = false } = {}) {
  const long = to - from > 2 * day
  const agents = zero()
  agents[0] = { ...agents[0], input: long ? 1_100_000 : 90_000, output: long ? 100_000 : 10_000, cached: long ? 900_000 : 0, sessions: long ? 14 : 2, factoryStages: long ? 3 : 1 }
  agents[2] = { ...agents[2], input: long ? 300_000 : 0, output: long ? 100_000 : 0, sessions: long ? 7 : 0 }
  return {
    from, to, since, more,
    agents,
    days: long ? [{ date: '2026-11-27', input: 0, output: 0, reports: 0 }, { date: '2026-11-28', input: 1_400_000, output: 200_000, reports: 5 }] : [],
    gaffer: [{ provider: 'Made-up provider', model: 'made-up-chat', input: 30_000, output: 4_000, replies: 12 }],
    sessions: [
      session('s1', { title: 'Export the billing API', factory: true, lastAt: now - 5 * minute, input: 80_000, output: 9_000, contextUsed: 90_000, contextSize: 200_000 }),
      session('s2', { title: 'Tidy the old importer', tool: 'opencode', model: 'made-up-small', host: 'laptop', agentId: 'a2', archived: true, state: '', lastAt: now - hour }),
      session('s3', { title: 'Read the logs', lastAt: now - 2 * hour }),
    ],
  }
}

async function open({ width = 1440, height = 900, touch = false, theme = 'light', machines = [machine('a1', 'studio'), machine('a2', 'laptop')], plans = { a1: accounts([claudePlan, codexKey, opencodePlan, copilotPlan, agyPlan, clinePlan, ollamaPlan]), a2: accounts([]) }, usage = (from, to) => figures(from, to), opencode = () => opencodeUsage, scale } = {}) {
  const asked = [], reads = [], sourceReads = []
  const opened = await openWorkspace(browser, { width, height, touch, theme, scale, terminalStatus: active, terminalMachines: machines, sessionFocus: false, routes: {
    '/api/v2/usage': request => { const q = new URL(request.url()).searchParams, from = Number(q.get('from')), to = Number(q.get('to')); const by = q.get('by'); asked.push({ from, to, by }); return usage(from, to, asked.length, by) },
    '/api/v2/ollama/usage': request => ollama(new URL(request.url()).searchParams.get('range')),
    '/api/v2/usage/opencode': request => { sourceReads.push({ tool: 'opencode', query: new URL(request.url()).search }); return opencode() },
    '/api/v2/usage/cline': request => {
      sourceReads.push({ tool: 'cline', query: new URL(request.url()).search })
      return { directories: ['/home/sam/.cline/data'], from: '2026-11-27', to: '2026-11-27', skipped: 0, tasks: 1, totals: { input: 100, output: 10, cacheRead: 0, cacheWrite: 0, total: 110 }, days: [], models: [] }
    },
    ...Object.fromEntries(Object.entries(plans).flatMap(([id, answer]) => [
      [`/api/v2/machines/${id}/accounts`, () => { reads.push(id); return answer }],
      [`/api/v2/machines/${id}/accounts/refresh`, request => { expect(request.method()).toBe('POST'); reads.push(`${id}:refresh`); return answer }],
    ])),
  } })
  await opened.page.addInitScript(() => { window.EventSource = class { addEventListener() {} close() {} } })
  return { ...opened, asked, reads, sourceReads }
}
const plan = (page, tool) => page.locator(`[data-usage-plan-agent=${tool}]`)
const block = (page, tool) => page.locator(`[data-usage-agent=${tool}]`)
const noSideways = page => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)

try {
  if (run('more item')) {
    for (const [width, touch] of [[1440, false], [390, true]]) {
      const { page, context, errors } = await open({ width, height: 860, touch })
      await page.goto(`${base}/`)
      await page.getByRole('button', { name: /^More/ }).first().click()
      const more = page.getByRole('navigation', { name: 'More pages' })
      const item = more.getByRole('link', { name: 'Usage', exact: true })
      await expect(item).toHaveAttribute('href', '/usage')
      await item.click()
      await expect(page).toHaveURL(`${base}/usage`)
      await expect(page.getByRole('heading', { level: 1, name: 'Usage' })).toBeVisible()
      await expect(page).toHaveTitle('Usage · reet.sh')
      expect(await page.getByRole('heading', { level: 1 }).count()).toBe(1)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  if (run('every agent')) {
    const { page, context, errors, state, reads, asked, sourceReads } = await open()
    await page.goto(`${base}/usage`)
    // Provider allowances load independently of whether any agent has recorded activity.
    await expect(page.locator('[data-usage-plan-agent]')).toHaveCount(AGENTS.length + 1) // and Ollama Cloud, an account that is not an agent
    await expect(page.getByRole('button', { name: 'Plan limits', exact: true })).toHaveAttribute('aria-pressed', 'true')
    expect(asked).toEqual([])
    // A plan: the account, the plan and each window, with when it was read and where.
    const claude = plan(page, 'claude')
    await expect(claude.locator('.account')).toHaveText('sam@example.test')
    await expect(claude.locator('.pill')).toHaveText('Max plan')
    await expect(claude.locator('.windows li .words').nth(0)).toHaveText(/^Session 81% left · resets in 2 h \d+ min$/)
    await expect(claude.locator('.windows li .words').nth(1)).toHaveText(/^Week 10% left · resets in (2|3) days$/)
    await expect(claude.locator('.windows li').nth(1)).toHaveClass(/low/)
    await expect(claude.getByRole('meter', { name: 'Session left' })).toHaveAttribute('aria-valuenow', '81')
    await expect(claude.locator('.source').first()).toHaveText('Provider reading via studio 3 min ago.')
    // An API key, an agent whose plan reet cannot read, and one that runs only in a terminal.
    await expect(plan(page, 'codex').locator('[data-plan-why]')).toHaveText('Signed in with an API key on studio: there is no plan allowance to read.')
    // OpenCode, Copilot and Antigravity plans are drawn like any other: session, week and month; scoped monthly windows;
    // a scoped window kept from a read the provider slowed down, dimmed, with that line.
    await expect(plan(page, 'opencode').locator('.windows .words')).toHaveText([/^Session 90% left · resets in 3 h$/, 'Week 50% left', /^Month 75% left · resets in 1[12] days$/])
    await expect(plan(page, 'copilot').locator('.windows .words')).toHaveText(['Premium this month 70% left', 'Chat this month 100% left', 'Completions this month 5% left'])
    await expect(plan(page, 'copilot').locator('.windows li').nth(2)).toHaveClass(/low/)
    await expect(plan(page, 'antigravity').locator('.windows .words')).toHaveText(['Other models this week 60% left'])
    await expect(plan(page, 'antigravity').locator('.plan')).toHaveClass(/stale/)
    await expect(plan(page, 'antigravity').locator('[data-plan-note]')).toHaveText("Google Antigravity (AGY)'s provider asked reet to slow down. Showing the figures read 12 min ago.")
    await expect(plan(page, 'cline').locator('.windows .words')).toHaveText(['Week 80% left'])
    // Ollama Cloud is read on the machine like the rest: a plan card, no server key.
    await expect(plan(page, 'ollama').getByRole('heading')).toHaveText('OOllama Cloud')
    await expect(plan(page, 'ollama').locator('.windows .words')).toHaveText(['Included credits this month 0% left'])
    await expect(plan(page, 'ollama').locator('.source').first()).toContainText('Provider reading via studio')
    await page.getByRole('button', { name: 'Check plan limits' }).click()
    await expect.poll(() => reads.toSorted()).toEqual(['a1', 'a1:refresh', 'a2', 'a2:refresh'])
    await page.getByRole('button', { name: 'Activity', exact: true }).click()
    await expect(block(page, 'claude').locator('[data-tokens] [data-figure]')).toHaveText('100k tokens')
    await expect(block(page, 'claude').locator('[data-tokens] .line')).toHaveText('2 sessions · 1 Factory stage')
    await expect(block(page, 'claude').locator('[data-tokens] .detail')).toHaveText('Input 90k · Output 10k')
    await page.getByText('Agents with no reported activity').click()
    await expect(block(page, 'copilot').locator('[data-tokens]')).toHaveText('GitHub Copilot runs only in a terminal here, which reports no token counts.')
    await expect(block(page, 'cline').locator('[data-tokens]')).toHaveText('No tokens reported in this period.')
    // Gaffer, per provider and model.
    await expect(page.locator('[data-usage-gaffer]')).toContainText('Made-up provider · made-up-chat')
    await expect(page.locator('[data-usage-gaffer]')).toContainText('34k tokens')
    await expect(page.locator('[data-usage-gaffer]')).toContainText('12 replies · Input 30k · Output 4,000')
    // Ollama Cloud's instance-account totals, drawn in their own card.
    await page.getByRole('button', { name: 'Sources', exact: true }).click()
    const cloud = page.locator('[data-ollama-cloud]')
    await expect(cloud.locator('[data-ollama-sentence]')).toHaveText('Ollama Cloud usage for the instance account.')
    await expect(cloud.locator('.figures dd')).toHaveText(['42', 'US$0.42', '90k (0 cached)', '10k'])
    // opencode's own local store, beside the agents' reports.
    const local = page.locator('[data-opencode-usage]')
    await expect(local).toContainText('1,560 tokens · $0.12 across one day, 27 Nov 2026')
    await expect(local).toContainText('Days use Europe/London.')
    await expect(local).toContainText('1 entry was unreadable and left out.')
    await expect(local).toContainText('anthropic · claude-sonnet-4-5')
    await expect(page.getByRole('heading', { name: 'Cline on the controller' })).toBeVisible()
    await expect.poll(() => sourceReads.length).toBe(2)
    expect(sourceReads.map(x => x.tool).toSorted()).toEqual(['cline', 'opencode'])
    for (const row of sourceReads) {
      const params = new URLSearchParams(row.query)
      expect(params.get('tz')).toBe('Europe/London')
      expect(Number(params.get('from'))).toBe(asked[0].from)
      expect(Number(params.get('to'))).toBe(asked[0].to)
    }
    await page.getByRole('button', { name: '7 days' }).click()
    await expect.poll(() => sourceReads.length).toBe(4)
    expect(state.unexpected).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('opencode store')) {
    // A store whose layout this version does not read is unreadable, with the reason; it is not shown as no usage.
    const { page, context } = await open({ opencode: () => ({ status: 500, json: { error: 'opencode usage could not be read: the store has no message table this version of reet reads', code: 'opencode_store_unreadable' } }) })
    await page.goto(`${base}/usage`)
    await page.getByRole('button', { name: 'Sources', exact: true }).click()
    const local = page.locator('[data-opencode-usage]')
    await expect(local.getByRole('alert').locator('p')).toHaveText('opencode usage could not be read: the store has no message table this version of reet reads.')
    await expect(local).not.toContainText('No OpenCode usage was found')
    await context.close()
    // Any other failure says what it always did.
    const other = await open({ opencode: () => ({ status: 500, json: { error: 'opencode usage could not be read' } }) })
    await other.page.goto(`${base}/usage`)
    await other.page.getByRole('button', { name: 'Sources', exact: true }).click()
    await expect(other.page.locator('[data-opencode-usage]').getByRole('alert').locator('p')).toHaveText('opencode usage could not be read.')
    await other.context.close()
  }

  if (run('sentences')) {
    // No sign-in, and a read that failed: each said in one sentence, from what the machines answered.
    const { page, context } = await open({ machines: [machine('a1', 'studio')], plans: { a1: accounts([{ ...claudePlan, limitsState: 'failed', limits: undefined, limitsAt: undefined }, { tool: 'codex', state: 'none', limitsState: 'not_asked' }, { ...opencodePlan, limitsState: 'renew', limits: undefined, limitsAt: undefined }]) } })
    await page.goto(`${base}/usage`)
    await expect(plan(page, 'claude').locator('[data-plan-why]')).toHaveText("Claude Code's provider could not be reached from studio just now.")
    await expect(plan(page, 'codex').locator('[data-plan-why]')).toHaveText('No sign-in found on studio.')
    // A sign-in that has run out, with no figures kept: say that the agent renews it when it next runs.
    await expect(plan(page, 'opencode').locator('[data-plan-why]')).toHaveText("OpenCode's sign-in on studio has run out; it renews itself the next time OpenCode runs there.")
    await context.close()
    // A machine with terminal access off, and an older reet.
    const off = await open({ machines: [machine('a1', 'studio', false, { terminalEnabled: false })], plans: {} })
    await off.page.goto(`${base}/usage`)
    await expect(plan(off.page, 'claude').locator('[data-plan-why]')).toHaveText("Terminal access is off on studio, so reet doesn't read its agents' sign-ins.")
    expect(off.reads).toEqual([])
    await off.context.close()
    const none = await open({ machines: [], plans: {} })
    await none.page.goto(`${base}/usage`)
    await expect(plan(none.page, 'codex').locator('[data-plan-why]')).toHaveText('No connected machine reports sign-ins.')
    await none.context.close()
  }

  if (run('period')) {
    const { page, context, asked } = await open()
    await page.goto(`${base}/usage?view=activity`)
    const totals = page.locator('[data-usage-totals]')
    await expect(totals).toHaveText('100k tokens across 2 sessions')
    await expect(totals).toHaveAttribute('aria-live', 'polite')
    const group = page.getByRole('group', { name: 'Period' })
    await expect(group.getByRole('button', { name: 'Today' })).toHaveAttribute('aria-pressed', 'true')
    expect(asked).toHaveLength(1)
    const today = asked[0]
    // Today starts at local midnight in the account's zone (the fixture's Europe/London) and is a day long or so.
    expect(today.to - today.from).toBeGreaterThanOrEqual(23 * hour); expect(today.to - today.from).toBeLessThanOrEqual(25 * hour)
    expect(today.from).toBeLessThanOrEqual(now); expect(today.to).toBeGreaterThan(now)
    await group.getByRole('button', { name: '7 days' }).click()
    await expect(group.getByRole('button', { name: '7 days' })).toHaveAttribute('aria-pressed', 'true')
    await expect(group.getByRole('button', { name: 'Today' })).toHaveAttribute('aria-pressed', 'false')
    await expect(totals).toHaveText('1.6M tokens across 21 sessions')
    await page.getByText('Reported tokens by day').click()
    await expect(page.getByRole('row').filter({ hasText: '27 Nov 2026' })).toContainText('No reports')
    expect(asked).toHaveLength(2)
    expect(asked[1].to).toBe(today.to)
    expect(asked[1].to - asked[1].from).toBeGreaterThanOrEqual(7 * day - hour); expect(asked[1].to - asked[1].from).toBeLessThanOrEqual(7 * day + hour)
    await expect(block(page, 'claude').locator('[data-tokens] [data-figure]')).toHaveText('1.2M tokens')
    await expect(block(page, 'claude').locator('[data-tokens] .line')).toHaveText('14 sessions · 3 Factory stages')
    // OpenCode, with no plan on this account's other fixture, still has its own figure for the period.
    await expect(block(page, 'opencode').locator('[data-tokens] [data-figure]')).toHaveText('400k tokens')
    await expect(block(page, 'claude').locator('[data-tokens] .detail')).toHaveText('Input 1.1M · Output 100k · Cached (read and written) 900k')
    // Remembered across a reload, per account.
    await page.reload()
    await expect(page.getByRole('group', { name: 'Period' }).getByRole('button', { name: '7 days' })).toHaveAttribute('aria-pressed', 'true')
    await expect(totals).toHaveText('1.6M tokens across 21 sessions')
    expect(await page.evaluate(() => localStorage.getItem('reet.usage.period.1'))).toBe('week')
    // A range that starts before the first count says since when.
    await group.getByRole('button', { name: '30 days' }).click()
    await expect(totals).toHaveText(/^1\.6M tokens across 21 sessions · counted since \d{1,2} [A-Z][a-z]{2}$/)
    await context.close()
  }

  if (run('group by')) {
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark']]) {
      const groups = { model: [{ key: 'default', name: 'default', input: 60_000, output: 5_000, cached: 2_000, turns: 4 }, { key: '', name: 'No model', input: 1_000, output: 0, cached: 0, turns: 1 }] }
      const { page, context, asked } = await open({ width, touch, theme, usage: (from, to, n, by) => ({ ...figures(from, to), by, groups: groups[by] ?? [] }) })
      await page.goto(`${base}/usage?view=activity`)
      const group = page.getByRole('group', { name: 'Group by' })
      await expect(group.getByRole('button', { name: 'Agent' })).toHaveAttribute('aria-pressed', 'true')
      await expect(block(page, 'claude')).toBeVisible()
      await group.getByRole('button', { name: 'Model' }).click()
      await expect(group.getByRole('button', { name: 'Model' })).toHaveAttribute('aria-pressed', 'true')
      const rows = page.locator('[data-usage-groups=model] [data-usage-group]')
      await expect(rows).toHaveCount(2)
      await expect(rows.first()).toContainText('Agent default')
      await expect(rows.first()).toContainText('65k tokens')
      await expect(rows.first()).toContainText('Cached (read and written) 2,000')
      await expect(rows.last()).toContainText('No model')
      await expect(block(page, 'claude')).toHaveCount(0)
      expect(asked.at(-1).by).toBe('model')
      await group.getByRole('button', { name: 'Project' }).click()
      await expect(page.locator('[data-usage-groups=project]')).toContainText('No tokens were reported in this period.')
      if (touch) expect(await group.getByRole('button', { name: 'Agent' }).evaluate(el => el.getBoundingClientRect().height)).toBeGreaterThanOrEqual(44)
      expect(await noSideways(page)).toBe(true)
      await page.screenshot({ path: `${shots}/group-by-${width}-${theme}.png` })
      await context.close()
    }
  }

  if (run('cost')) {
    // An agent that reports a cost shows it, labelled as the agent's own, one figure per currency; reasoning tokens have their
    // own label; and an agent that reports neither shows neither a figure nor a placeholder.
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark'], [390, true, 'light'], [1440, false, 'dark']]) {
      const priced = { thought: 1_500, costs: [{ currency: 'GBP', micros: 3_000 }, { currency: 'USD', micros: 41_200 }] }
      const groups = { model: [{ key: 'made-up-large', name: 'made-up-large', input: 60_000, output: 5_000, cached: 0, turns: 4, thought: 1_500, costs: priced.costs }, { key: '', name: 'No model', input: 1_000, output: 0, cached: 0, turns: 1 }] }
      const usage = (from, to, n, by) => {
        const answer = figures(from, to)
        answer.agents[2] = { ...answer.agents[2], input: 10_000, output: 2_000, sessions: 3, ...priced }
        return { ...answer, by, groups: groups[by] ?? [] }
      }
      const { page, context, errors } = await open({ width, touch, theme, usage })
      await page.goto(`${base}/usage?view=activity`)
      const opencode = block(page, 'opencode'), claude = block(page, 'claude')
      await expect(opencode.locator('[data-tokens] .detail').first()).toHaveText('Input 10k · Output 2,000 · Reasoning 1,500')
      await expect(opencode.locator('[data-cost]')).toHaveText('Cost £0.003 and US$0.04 as reported by the agent')
      await expect(page.locator('[data-usage-totals]')).toContainText('Reasoning 1,500 · Cost £0.003 and US$0.04 as reported by the agent')
      // The other agent reports neither: no cost line, no reasoning, no zero or dash standing in for them.
      await expect(claude.locator('[data-tokens] .detail')).toHaveText('Input 90k · Output 10k')
      await expect(claude.locator('[data-cost]')).toHaveCount(0)
      await expect(claude).not.toContainText(/Reasoning|Cost|reported by the agent/)
      const group = page.getByRole('group', { name: 'Group by' })
      await group.getByRole('button', { name: 'Model' }).click()
      const rows = page.locator('[data-usage-groups=model] [data-usage-group]')
      await expect(rows).toHaveCount(2)
      await expect(rows.first().locator('.detail').first()).toHaveText('4 reports · Input 60k · Output 5,000 · Reasoning 1,500')
      await expect(rows.first().locator('[data-cost]')).toHaveText('Cost £0.003 and US$0.04 as reported by the agent')
      await expect(rows.last().locator('[data-cost]')).toHaveCount(0)
      await expect(rows.last()).not.toContainText(/Reasoning|Cost|reported by the agent/)
      expect(await noSideways(page), `${width} ${theme}`).toBe(true)
      // The cost line is as readable as the figures around it: at least 14 px, and in the muted token colour the
      // other figure lines use (--muted resolved through a probe, as the computed colour is not the raw token).
      const line = await page.locator('[data-cost]').first().evaluate(el => {
        const probe = document.createElement('span')
        probe.style.color = 'var(--muted)'
        document.body.append(probe)
        const muted = getComputedStyle(probe).color
        probe.remove()
        return { size: parseFloat(getComputedStyle(el).fontSize), colour: getComputedStyle(el).color, muted }
      })
      expect(line.size).toBeGreaterThanOrEqual(14)
      expect(line.colour, `${width} ${theme}: the cost line is not in the --muted token`).toBe(line.muted)
      await page.screenshot({ path: `${shots}/cost-${width}-${theme}.png`, fullPage: true })
      expect(errors).toEqual([])
      await context.close()
    }
  }

  if (run('sessions')) {
    const { page, context } = await open({ usage: (from, to) => figures(from, to, { more: true }) })
    await page.goto(`${base}/usage?view=activity`)
    const section = page.locator('[data-usage-sessions]')
    await expect(section.getByRole('heading', { level: 2, name: 'Sessions in this period' })).toBeVisible()
    const table = section.getByRole('table')
    await expect(table.getByRole('columnheader')).toHaveText(['Session', 'Latest agent', 'Latest model', 'Machine', 'Tokens', 'Context left', 'Last activity'])
    const first = table.locator('tr[data-session=s1]')
    await expect(first.getByRole('link', { name: 'Export the billing API' })).toHaveAttribute('href', '/sessions?session=s1')
    await expect(first).toContainText('Factory')
    await expect(first.locator('td').nth(3)).toHaveText('89k')
    await expect(first.locator('td').nth(4)).toHaveText('55% left')
    // A session removed from the history has no link, and says so.
    const gone = table.locator('tr[data-session=s2]')
    await expect(gone.getByRole('link')).toHaveCount(0)
    await expect(gone).toContainText('Tidy the old importer')
    await expect(gone).toContainText('removed from history')
    // Numbers are right-aligned in tabular figures.
    expect(await first.locator('td.num').first().evaluate(el => [getComputedStyle(el).textAlign, getComputedStyle(el).fontVariantNumeric])).toEqual(['right', 'tabular-nums'])
    await expect(section.locator('.more')).toHaveText('Showing the latest 3 sessions; more reported tokens in this period.')
    await context.close()
    // On a phone, the same sessions are cards.
    const phone = await open({ width: 390, height: 844, touch: true })
    await phone.page.goto(`${base}/usage?view=activity`)
    const cards = phone.page.locator('[data-usage-sessions] li[data-session]')
    await expect(cards).toHaveCount(3)
    await expect(phone.page.locator('[data-usage-sessions] table')).toHaveCount(0)
    await expect(cards.nth(0).getByRole('link', { name: 'Export the billing API' })).toBeVisible()
    await expect(cards.nth(0)).toContainText('Factory')
    await expect(cards.nth(1).getByRole('link')).toHaveCount(0)
    await expect(cards.nth(1)).toContainText('Removed from history')
    const link = await cards.nth(0).getByRole('link').boundingBox()
    expect(link.height).toBeGreaterThanOrEqual(44)
    expect(await noSideways(phone.page)).toBe(true)
    await phone.context.close()
  }

  if (run('empty account')) {
    const { page, context } = await open({ machines: [], plans: {}, usage: (from, to) => ({ from, to, since: 0, agents: zero(), gaffer: [], sessions: [], more: false }) })
    await page.goto(`${base}/usage?view=activity`)
    await expect(page.locator('[data-usage-totals]')).toHaveText('Nothing has been counted yet. reet counts what your agents report from now on.')
    await expect(page.locator('[data-usage-agent]')).toHaveCount(AGENTS.length)
    for (const [tool] of AGENTS.filter(([, , reports]) => reports === 'chat')) await expect(block(page, tool).locator('[data-tokens]')).toHaveText('No tokens reported in this period.')
    await expect(page.locator('[data-usage-gaffer]')).toContainText('Gaffer made no model requests in this period.')
    await expect(page.locator('[data-usage-sessions]')).toContainText('No session reported tokens in this period.')
    await expect(page.locator('.closing')).toContainText('Activity covers reports received from reet sessions.')
    expect(await page.locator('.closing').evaluate(el => parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(14)
    await context.close()
  }

  if (run('failed read')) {
    let down = false
    const { page, context, asked } = await open({ usage: (from, to) => down ? { status: 503, json: { error: 'down' } } : figures(from, to) })
    await page.clock.install({ time: now })
    await page.goto(`${base}/usage?view=activity`)
    const totals = page.locator('[data-usage-totals]')
    await expect(totals).toHaveText('100k tokens across 2 sessions')
    // The minute's quiet refresh fails: the figures stay and the page says so, with a way to try again.
    down = true
    await page.clock.runFor(61_000)
    await expect(page.getByRole('alert')).toContainText('Usage could not be read.')
    expect(asked.length).toBe(2)
    await expect(totals).toHaveText('100k tokens across 2 sessions')
    await expect(block(page, 'claude').locator('[data-tokens] .line')).toHaveText('2 sessions · 1 Factory stage')
    down = false
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByRole('alert')).toHaveCount(0)
    expect(asked.length).toBe(3)
    await context.close()
    // A first read that fails has nothing to keep: the sentence and the button.
    const first = await open({ usage: () => ({ status: 500, json: { error: 'down' } }) })
    await first.page.goto(`${base}/usage?view=activity`)
    await expect(first.page.getByRole('alert')).toContainText('Usage could not be read.')
    await expect(first.page.getByRole('button', { name: 'Try again' })).toBeVisible()
    await first.context.close()
    // A refused session signs out.
    const signedOut = await open({ usage: () => ({ status: 401, json: { error: 'sign in' } }) })
    await signedOut.page.goto(`${base}/usage?view=activity`)
    await expect(signedOut.page.getByRole('heading', { name: /sign in/i }).first()).toBeVisible()
    await signedOut.context.close()
  }

  if (run('chips link')) {
    const { page, context } = await open()
    await page.goto(`${base}/`)
    const strip = page.locator('[data-plan-left] button.strip').first()
    await expect(strip).toBeVisible()
    await strip.click()
    const panel = page.getByRole('dialog', { name: 'Plan limits', exact: true })
    const link = panel.getByRole('link', { name: 'See all usage', exact: true })
    await expect(link).toHaveAttribute('href', '/usage')
    await link.click()
    await expect(page).toHaveURL(`${base}/usage`)
    await expect(page.getByRole('heading', { level: 1, name: 'Usage' })).toBeVisible()
    await context.close()
  }

  if (run('settings link')) {
    const { page, context } = await open()
    await page.goto(`${base}/account/profile#agents`)
    await expect(page.getByRole('heading', { name: 'Usage', exact: true })).toBeVisible()
    await expect(page.getByRole('checkbox', { name: "Show how much of each agent's plan is left" })).toHaveCount(0)
    await page.locator('[data-usage-note]').getByRole('link', { name: 'See all usage' }).click()
    await expect(page).toHaveURL(`${base}/usage`)
    await context.close()
  }

  if (run('sizes')) {
    for (const [width, touch] of [[320, true], [390, true], [834, true], [1440, false]]) {
      for (const theme of ['light', 'dark']) {
        const { page, context, errors } = await open({ width, height: 900, touch, theme, scale: 2 })
        await page.goto(`${base}/usage?view=activity`)
        await expect(page.locator('[data-usage-agent]')).toHaveCount(AGENTS.length)
        await expect(page.locator('[data-usage-sessions] [data-session]').first()).toBeVisible()
        expect(await noSideways(page), `${width} ${theme}`).toBe(true)
        // Nothing reads smaller than 14 px (an agent's mark is a decorative tile, hidden from assistive technology).
        const small = await page.locator('main').evaluate(main => [...main.querySelectorAll('*')].filter(el => el.childNodes.length && [...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim()) && el.getClientRects().length && !el.closest('[aria-hidden=true]') && parseFloat(getComputedStyle(el).fontSize) < 14).map(el => `${el.tagName}.${el.className}:${el.textContent.trim().slice(0, 20)}`))
        expect(small, `${width} ${theme}`).toEqual([])
        if (touch) {
          for (const button of await page.getByRole('group', { name: 'Period' }).getByRole('button').all()) expect((await button.boundingBox()).height).toBeGreaterThanOrEqual(44)
        }
        // A focused period button shows its ring.
        await page.getByRole('group', { name: 'Period' }).getByRole('button', { name: '7 days' }).focus()
        await page.keyboard.press('Shift+Tab'); await page.keyboard.press('Tab')
        expect(await page.evaluate(() => getComputedStyle(document.activeElement).outlineStyle)).not.toBe('none')
        await page.screenshot({ path: `${shots}/usage-${width}-${theme}.png`, fullPage: true })
        for (const [view, ready] of [['Plan limits', '[data-usage-plan-agent=ollama]'], ['Sources', '[data-opencode-usage]']]) {
          await page.getByRole('button', { name: view, exact: true }).click()
          await expect(page.locator(ready)).toBeVisible()
          expect(await noSideways(page), `${view} ${width} ${theme}`).toBe(true)
        }
        expect(errors).toEqual([])
        await context.close()
      }
    }
  }
  console.log('Usage page passed.')
} finally { await browser.close() }

import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace } from './helpers/workspace.mjs'

// The Usage page: what is running low, the tokens of a period and of its days, where they went, what each plan has left,
// the sessions behind the figures and what the controller reads for itself. Every agent is always there, with what is
// known or why nothing is. Runs against the built app with every API answer mocked; the controller's figures have their
// own Go tests.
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

const clineUsage = { directories: ['/home/sam/.cline/data'], from: '2026-11-27', to: '2026-11-27', skipped: 0, tasks: 1, totals: { input: 100, output: 10, cacheRead: 0, cacheWrite: 0, total: 110 }, days: [], models: [] }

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

// Seven or ninety days up to today, each with a thousand tokens more than the one before; the third has no reports.
function daily(from, to) {
  const count = Math.round((to - from) / day)
  return { ...figures(from, to), days: Array.from({ length: count }, (_, at) => ({ date: new Date(from + at * day + 12 * hour).toISOString().slice(0, 10), input: at === 2 ? 0 : (at + 1) * 1_000, output: 0, reports: at === 2 ? 0 : 3 })) }
}

// Factory pipelines that finished: the first is kept, sent back twice and priced; every other one in turn is kept.
const delivered = (n, over = {}) => ({ outcome: 'f'.repeat(32), pipeline: `p${n}`, title: `Pipeline ${n}`, finishedAt: now - n * hour, tookMs: n * 10 * minute, waitedMs: n === 1 ? 5 * minute : 0, waits: n === 1 ? 1 : 0, sentBack: { you: n === 1 ? 1 : 0, agent: 0, gaffer: 0, gate: n === 1 ? 1 : 0 },
  usage: { sessions: 3, tokensFrom: 3, inputTokens: 100_000, outputTokens: 20_000, cachedTokens: 0, thoughtTokens: 0, costFrom: n === 1 ? 2 : 0, costs: n === 1 ? [{ currency: 'USD', micros: 1_230_000 }] : [] }, kept: n % 2 === 1, ...over })
const deliveries = (count, over = {}) => (from, to) => ({ from, to, since: now - 200 * day, stopped: 0, deliveries: Array.from({ length: count }, (_, at) => delivered(at + 1)), ...over })

// This account reads its dates as day, month, year; the page must not take that from the browser, which is set to American.
async function open({ width = 1440, height = 900, touch = false, theme = 'light', dateFormat = 'dmy', machines = [machine('a1', 'studio'), machine('a2', 'laptop')], plans = { a1: accounts([claudePlan, codexKey, opencodePlan, copilotPlan, agyPlan, clinePlan, ollamaPlan]), a2: accounts([]) }, usage = (from, to) => figures(from, to), opencode = () => opencodeUsage, cline = () => clineUsage, cloud = ollama, factory = deliveries(0), routes = {}, path = '/usage', scale, status } = {}) {
  const asked = [], reads = [], sourceReads = [], factoryReads = []
  const opened = await openWorkspace(browser, { width, height, touch, theme, dateFormat, scale, status, terminalStatus: active, terminalMachines: machines, sessionFocus: false, routes: {
    '/api/v2/usage': request => { const q = new URL(request.url()).searchParams, from = Number(q.get('from')), to = Number(q.get('to')); const by = q.get('by'); asked.push({ from, to, by }); return usage(from, to, asked.length, by) },
    '/api/v2/usage/factory': request => { const q = new URL(request.url()).searchParams, from = Number(q.get('from')), to = Number(q.get('to')); factoryReads.push({ from, to }); return factory(from, to, factoryReads.length) },
    '/api/v2/ollama/usage': request => { sourceReads.push({ tool: 'ollama', query: new URL(request.url()).search }); return cloud(new URL(request.url()).searchParams.get('range')) },
    '/api/v2/usage/opencode': request => { sourceReads.push({ tool: 'opencode', query: new URL(request.url()).search }); return opencode() },
    '/api/v2/usage/cline': request => {
      sourceReads.push({ tool: 'cline', query: new URL(request.url()).search })
      return cline(new URL(request.url()).searchParams)
    },
    ...Object.fromEntries(Object.entries(plans).flatMap(([id, answer]) => [
      [`/api/v2/machines/${id}/accounts`, () => { reads.push(id); return answer }],
      [`/api/v2/machines/${id}/accounts/refresh`, request => { expect(request.method()).toBe('POST'); reads.push(`${id}:refresh`); return answer }],
    ])),
    ...routes,
  } })
  await opened.page.addInitScript(() => { window.EventSource = class { addEventListener() {} close() {} } })
  if (path) await opened.page.goto(`${base}${path}`)
  return { ...opened, asked, reads, sourceReads, factoryReads }
}
// A plan's own row, and the line an agent with no plan to read is on.
const plan = (page, tool) => page.locator(`[data-usage-plan-agent=${tool}]`)
const noPlan = (page, tool) => page.locator(`[data-plan-none~=${tool}]`)
// A row of the breakdown, by its key, and the line an agent that reported nothing is on.
const row = (page, key) => page.locator(`[data-usage-row="${key}"]`)
const quiet = (page, tool) => page.locator(`[data-usage-quiet~=${tool}]`)
const rowKeys = page => page.locator('[data-usage-row]').evaluateAll(all => all.map(el => el.dataset.usageRow))
const press = (page, group, name) => page.getByRole('group', { name: group }).getByRole('button', { name }).click()
// An answer that waits until the test lets it go.
const held = () => { let release; const answer = new Promise(resolve => { release = resolve }); return { answer, release } }
// What a screen reader is told as it happens: text that changes in a live region while the region is on. Each call gives what
// was told since the one before.
const listen = async page => {
  await page.evaluate(() => {
    window.told = []
    new MutationObserver(all => {
      for (const { target } of all) {
        const region = (target.nodeType === 1 ? target : target.parentElement)?.closest('[aria-live], [role=status], [role=alert]')
        if (region && region.getAttribute('aria-live') !== 'off') window.told.push(region.textContent.trim())
      }
    }).observe(document.body, { subtree: true, childList: true, characterData: true })
  })
  return () => page.evaluate(() => [...new Set(window.told.splice(0))])
}
// Pressed as a keyboard presses it, so that where the focus goes can be followed.
const enter = async button => { await button.focus(); await button.press('Enter') }
const noSideways = page => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)

try {
  if (run('more item')) {
    for (const [width, touch] of [[1440, false], [390, true]]) {
      const { page, context, errors } = await open({ width, height: 860, touch, path: '' })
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
    // Allowances and activity are read together, each machine once. This is the ordinary read: the controller answers from
    // what it kept, and has the machine read again only when that is more than five minutes old, a window in it has reset
    // since, or its limits were never asked for.
    await expect(page.locator('[data-usage-plan-agent]')).toHaveCount(6) // Ollama Cloud among them, an account that is not an agent
    await expect(row(page, 'claude')).toBeVisible()
    expect(reads.toSorted()).toEqual(['a1', 'a2'])
    expect(asked).toHaveLength(1)
    // A plan: the account, the plan and each window, with when it was read and where.
    const claude = plan(page, 'claude')
    await expect(claude.locator('.account')).toHaveText('sam@example.test')
    await expect(claude.locator('.pill')).toHaveText('Max plan')
    await expect(claude.locator('.windows li .words').nth(0)).toHaveText(/^Session 81% left · resets in 2 h \d+ min$/)
    await expect(claude.locator('.windows li .words').nth(1)).toHaveText(/^Week 10% left · resets in (2|3) days$/)
    await expect(claude.locator('.windows li').nth(1)).toHaveClass(/low/)
    await expect(claude.getByRole('meter', { name: 'Session left' })).toHaveAttribute('aria-valuenow', '81')
    await expect(claude.locator('.source')).toHaveText('Provider reading via studio 3 min ago.')
    // An API key: a line under the plans rather than a row of its own.
    await expect(noPlan(page, 'codex').locator('[data-plan-why]')).toHaveText('Signed in with an API key on studio: there is no plan allowance to read.')
    await expect(noPlan(page, 'codex')).toContainText('Codex')
    // OpenCode, Copilot and Antigravity plans are drawn like any other: session, week and month; scoped monthly windows;
    // a scoped window kept from a read the provider slowed down, dimmed, with that line.
    await expect(plan(page, 'opencode').locator('.windows .words')).toHaveText([/^Session 90% left · resets in 3 h$/, 'Week 50% left', /^Month 75% left · resets in 1[12] days$/])
    await expect(plan(page, 'copilot').locator('.windows .words')).toHaveText(['Premium this month 70% left', 'Chat this month 100% left', 'Completions this month 5% left'])
    await expect(plan(page, 'copilot').locator('.windows li').nth(2)).toHaveClass(/low/)
    await expect(plan(page, 'antigravity').locator('.windows .words')).toHaveText(['Other models this week 60% left'])
    await expect(plan(page, 'antigravity')).toHaveClass(/stale/)
    await expect(plan(page, 'antigravity').locator('[data-plan-note]')).toHaveText("Google Antigravity (AGY)'s provider asked reet to slow down. Showing the figures read 12 min ago.")
    await expect(plan(page, 'cline').locator('.windows .words')).toHaveText(['Week 80% left'])
    // Ollama Cloud is read on the machine like the rest: a plan row, no server key.
    await expect(plan(page, 'ollama').getByRole('heading')).toHaveText('OOllama Cloud')
    await expect(plan(page, 'ollama').locator('.windows .words')).toHaveText(['Included credits this month 0% left'])
    await expect(plan(page, 'ollama').locator('.source')).toContainText('Provider reading via studio')
    // A person's press has every machine read again, however new the kept answer is.
    await page.getByRole('button', { name: 'Check plan limits' }).click()
    await expect.poll(() => reads.toSorted()).toEqual(['a1', 'a1:refresh', 'a2', 'a2:refresh'])
    // What each agent used, and for the rest why there is nothing.
    await expect(row(page, 'claude').locator('[data-figure]')).toHaveText('100k')
    await expect(row(page, 'claude').locator('td').nth(2)).toHaveText('2')
    await expect(row(page, 'claude').locator('.detail')).toHaveText('1 Factory stage · Input 90k · Output 10k')
    await expect(quiet(page, 'copilot')).toHaveText('GitHub Copilot runs only in a terminal here, which reports no token counts.')
    await expect(quiet(page, 'cline')).toContainText('No tokens reported in this period.')
    for (const name of ['Codex', 'OpenCode', 'Cline', 'Google Antigravity (AGY)']) await expect(quiet(page, 'cline')).toContainText(name)
    // Gaffer, per provider and model.
    await expect(page.locator('[data-usage-gaffer]')).toContainText('Made-up provider · made-up-chat')
    await expect(page.locator('[data-usage-gaffer]')).toContainText('34k tokens')
    await expect(page.locator('[data-usage-gaffer]')).toContainText('12 replies · Input 30k · Output 4,000')
    // The controller's own sources go through files and ask a provider, so they are read when the page is scrolled to them.
    expect(sourceReads).toEqual([])
    await page.locator('[data-usage-sources]').scrollIntoViewIfNeeded()
    // Ollama Cloud's instance-account totals: the short of it in its row, the rest under Details.
    const cloud = page.locator('[data-ollama-cloud]')
    // For Today it is the provider's rolling 24 hours, so the window stands beside the figures without opening anything.
    await expect(cloud.locator('.summary p')).toHaveText(['42 requests · US$0.42', /^Provider window · \d+ \w+ \d\d:\d\d–\d+ \w+ \d\d:\d\d UTC$/])
    await cloud.getByRole('button', { name: 'Details of Ollama Cloud' }).click()
    await expect(cloud.locator('[data-ollama-sentence]')).toHaveText('Ollama Cloud usage for the instance account.')
    await expect(cloud.locator('.figures dd')).toHaveText(['42', 'US$0.42', '90k (0 cached)', '10k'])
    // opencode's own local store, beside the agents' reports.
    const local = page.locator('[data-opencode-usage]')
    await expect(local).toContainText('1,560 tokens · $0.12 across one day, 27 Nov 2026')
    await local.getByRole('button', { name: 'Details of OpenCode' }).click()
    await expect(local).toContainText('Days use Europe/London.')
    await expect(local).toContainText('1 entry was unreadable and left out.')
    await expect(local).toContainText('anthropic · claude-sonnet-4-5')
    await expect(page.locator('[data-cline-usage]')).toContainText('110 tokens across 1 task')
    await expect.poll(() => sourceReads.length).toBe(3)
    expect(sourceReads.map(x => x.tool).toSorted()).toEqual(['cline', 'ollama', 'opencode'])
    for (const read of sourceReads.filter(x => x.tool !== 'ollama')) {
      const params = new URLSearchParams(read.query)
      expect(params.get('tz')).toBe('Europe/London')
      expect(Number(params.get('from'))).toBe(asked[0].from)
      expect(Number(params.get('to'))).toBe(asked[0].to)
    }
    // Another period is read by each of them, with what was open left open.
    await press(page, 'Period', '7 days')
    await expect.poll(() => sourceReads.length).toBe(6)
    await expect(local).toContainText('Days use Europe/London.')
    expect(state.unexpected).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('running low')) {
    const at = (kind, usedPercent, over = {}) => ({ kind, usedPercent, ...over })
    const five = [claudePlan, { ...opencodePlan, limits: [at('month', 96)] }, copilotPlan, { ...clinePlan, limits: [at('week', 97)] }, ollamaPlan]
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark']]) {
      const { page, context } = await open({ width, touch, theme, plans: { a1: accounts([codexKey, ...five]), a2: accounts([]) } })
      const strip = page.locator('[data-running-low]')
      // At most three, the one with least left first, each saying whose it is.
      await expect(strip.locator('strong')).toHaveText(["! Ollama Cloud: 0% of this month's included credits left", '! Cline: 3% of the week left', "! OpenCode: 4% of this month's allowance left"])
      await expect(strip.locator('li').first()).toContainText('sam@example.com')
      await expect(strip.locator('li').nth(1)).toContainText('on studio')
      // It is there when the page is read, and does not speak up.
      expect(await strip.evaluate(el => !!el.closest('[aria-live], [role=status], [role=alert]'))).toBe(false)
      // One goes to its own plan, the keyboard with it.
      await strip.getByRole('button', { name: /Cline: 3%/ }).click()
      await expect(plan(page, 'cline')).toBeFocused()
      await expect(plan(page, 'cline')).toBeInViewport({ ratio: 1 })
      // The rest are counted, and are down in Plan limits.
      await strip.getByRole('button', { name: 'and 2 more' }).click()
      await expect(page.getByRole('heading', { name: 'Plan limits' })).toBeFocused()
      await expect(page.getByRole('heading', { name: 'Plan limits' })).toBeInViewport()
      expect(await noSideways(page)).toBe(true)
      await context.close()
    }
    // Two accounts of one agent on one machine are two plans, and each goes to its own.
    const two = await open({ plans: { a1: accounts([{ ...claudePlan, accountKey: 'one', account: 'one@example.test' }, { ...claudePlan, accountKey: 'two', account: 'two@example.test' }]), a2: accounts([]) } })
    await two.page.locator('[data-running-low]').getByRole('button', { name: /two@example\.test/ }).click()
    await expect(two.page.locator('[data-plan-key]:focus .account')).toHaveText('two@example.test')
    await two.context.close()
    // Nothing low, or only in a reading kept from before: no strip at all.
    const none = await open({ plans: { a1: accounts([{ ...claudePlan, limitsState: 'rate_limited' }, clinePlan]), a2: accounts([]) } })
    await expect(plan(none.page, 'claude')).toHaveClass(/stale/)
    await expect(plan(none.page, 'cline')).toBeVisible()
    await expect(none.page.locator('[data-running-low]')).toHaveCount(0)
    await none.context.close()
  }

  if (run('opencode store')) {
    // A store whose layout this version does not read is unreadable, with the reason; it is not shown as no usage.
    const { page, context } = await open({ path: '/usage?view=sources', opencode: () => ({ status: 500, json: { error: 'opencode usage could not be read: the store has no message table this version of reet reads', code: 'opencode_store_unreadable' } }) })
    const local = page.locator('[data-opencode-usage]')
    await expect(local.getByRole('alert').locator('p')).toHaveText('opencode usage could not be read: the store has no message table this version of reet reads.')
    await expect(local).not.toContainText('No OpenCode usage was found')
    await expect(local.getByRole('button', { name: 'Try again' })).toBeVisible()
    await context.close()
    // Any other failure says what it always did.
    const other = await open({ path: '/usage?view=sources', opencode: () => ({ status: 500, json: { error: 'opencode usage could not be read' } }) })
    await expect(other.page.locator('[data-opencode-usage]').getByRole('alert').locator('p')).toHaveText('opencode usage could not be read.')
    await other.context.close()
  }

  if (run('sentences')) {
    // No sign-in, and a read that failed: each said in one sentence, from what the machines answered.
    const { page, context } = await open({ machines: [machine('a1', 'studio')], plans: { a1: accounts([{ ...claudePlan, limitsState: 'failed', limits: undefined, limitsAt: undefined }, { tool: 'codex', state: 'none', limitsState: 'not_asked' }, { ...opencodePlan, limitsState: 'renew', limits: undefined, limitsAt: undefined }]) } })
    await expect(noPlan(page, 'claude').locator('[data-plan-why]')).toHaveText("Claude Code's provider could not be reached from studio just now.")
    await expect(noPlan(page, 'codex').locator('[data-plan-why]')).toHaveText('No sign-in found on studio.')
    // A sign-in that has run out, with no figures kept: say that the agent renews it when it next runs.
    await expect(noPlan(page, 'opencode').locator('[data-plan-why]')).toHaveText("OpenCode's sign-in on studio has run out; it renews itself the next time OpenCode runs there.")
    // Agents with the same reason share its line, and none is left out.
    await expect(noPlan(page, 'cline')).toHaveText("Cline, Google Antigravity (AGY), GitHub Copilot and Ollama Cloudreet can't read these agents' plans.")
    await context.close()
    // A machine with terminal access off, and an older reet.
    const off = await open({ machines: [machine('a1', 'studio', false, { terminalEnabled: false })], plans: {} })
    await expect(noPlan(off.page, 'claude').locator('[data-plan-why]')).toHaveText("Terminal access is off on studio, so reet doesn't read its agents' sign-ins.")
    expect(off.reads).toEqual([])
    await off.context.close()
    const none = await open({ machines: [], plans: {} })
    await expect(noPlan(none.page, 'codex').locator('[data-plan-why]')).toHaveText('No connected machine reports sign-ins.')
    await none.context.close()
  }

  if (run('period')) {
    const { page, context, asked } = await open()
    const totals = page.locator('[data-usage-totals]')
    await expect(totals).toHaveText('100k tokens across 2 sessions')
    await expect(totals).toHaveAttribute('aria-live', 'polite')
    await expect(page.locator('[data-total=tokens]')).toHaveText('100k')
    await expect(page.locator('[data-total=sessions]')).toHaveText('2')
    // No agent reported a cost or reasoning, so there is no figure standing in for either.
    await expect(page.locator('[data-total=cost], [data-total=reasoning]')).toHaveCount(0)
    const group = page.getByRole('group', { name: 'Period' })
    await expect(group.getByRole('button', { name: 'Today' })).toHaveAttribute('aria-pressed', 'true')
    expect(asked).toHaveLength(1)
    const today = asked[0]
    // Today starts at local midnight in the account's zone (the fixture's Europe/London) and is a day long or so.
    expect(today.to - today.from).toBeGreaterThanOrEqual(23 * hour); expect(today.to - today.from).toBeLessThanOrEqual(25 * hour)
    expect(today.from).toBeLessThanOrEqual(now); expect(today.to).toBeGreaterThan(now)
    // One day has nothing to draw a trend of.
    await expect(page.locator('[data-usage-trend] .plot')).toHaveCount(0)
    await group.getByRole('button', { name: '7 days' }).click()
    await expect(group.getByRole('button', { name: '7 days' })).toHaveAttribute('aria-pressed', 'true')
    await expect(group.getByRole('button', { name: 'Today' })).toHaveAttribute('aria-pressed', 'false')
    await expect(totals).toHaveText('1.6M tokens across 21 sessions')
    await page.getByRole('button', { name: 'Show as a table' }).click()
    await expect(page.getByRole('row').filter({ hasText: '27 Nov 2026' })).toContainText('No reports')
    // The period, and once the week before it, which ends no later than this one starts.
    await expect.poll(() => asked.length).toBe(3)
    expect(asked[1].to).toBe(today.to)
    expect(asked[1].to - asked[1].from).toBeGreaterThanOrEqual(7 * day - hour); expect(asked[1].to - asked[1].from).toBeLessThanOrEqual(7 * day + hour)
    expect(asked[1].from - asked[2].from).toBeGreaterThanOrEqual(7 * day - hour); expect(asked[1].from - asked[2].from).toBeLessThanOrEqual(7 * day + hour)
    expect(asked[2].to).toBeLessThanOrEqual(asked[1].from)
    await expect(row(page, 'claude').locator('[data-figure]')).toHaveText('1.2M')
    await expect(row(page, 'claude').locator('td').nth(2)).toHaveText('14')
    // OpenCode, with no plan on this account's other fixture, still has its own figure for the period.
    await expect(row(page, 'opencode').locator('[data-figure]')).toHaveText('400k')
    await expect(row(page, 'claude').locator('.detail')).toHaveText('3 Factory stages · Input 1.1M · Output 100k · Cached (read and written) 900k')
    await expect(row(page, 'claude').locator('.share')).toHaveText('75%')
    // Remembered across a reload, per account.
    await page.reload()
    await expect(page.getByRole('group', { name: 'Period' }).getByRole('button', { name: '7 days' })).toHaveAttribute('aria-pressed', 'true')
    await expect(totals).toHaveText('1.6M tokens across 21 sessions')
    expect(await page.evaluate(() => localStorage.getItem('reet.usage.period.1'))).toBe('week')
    // A range that starts before the first count says since when.
    await group.getByRole('button', { name: '30 days' }).click()
    await expect(totals).toHaveText(/^1\.6M tokens across 21 sessions · counted since \d{1,2} [A-Z][a-z]{2,3}$/)
    await expect(page.locator('[data-usage-dates]')).toHaveText(/^\d{1,2} [A-Z][a-z]{2,3} to \d{1,2} [A-Z][a-z]{2,3} · Europe\/London · counted since \d{1,2} [A-Z][a-z]{2,3}$/)
    await context.close()
  }

  if (run('trend')) {
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark']]) {
      const { page, context, errors } = await open({ width, touch, theme, usage: daily })
      await press(page, 'Period', '7 days')
      const chart = page.locator('[data-usage-trend]'), bars = chart.locator('.plot button'), shown = chart.locator('[data-usage-day]')
      // A bar for each day, one with no reports among them as a gap.
      await expect(bars).toHaveCount(7)
      await expect(chart.locator('.plot button > span')).toHaveCount(6)
      // The daily bars and the share bars are in the accent that stands out from the card in both themes.
      const [accent, ...filled] = await page.evaluate(() => {
        const probe = document.body.appendChild(document.createElement('i')), fill = el => getComputedStyle(document.querySelector(el)).backgroundColor
        probe.style.color = 'var(--accent-text)'
        const accent = getComputedStyle(probe).color
        probe.remove()
        return [accent, fill('[data-usage-trend] .plot button > span'), fill('[data-usage-where] .meter > span')]
      })
      expect(filled, theme).toEqual([accent, accent])
      const days = await bars.evaluateAll(all => all.map(el => el.getAttribute('aria-label')))
      expect(days[0]).toMatch(/^\d{1,2} [A-Z][a-z]{2,3} \d{4}: 1,000 tokens$/)
      // A day nothing reported, which can be from before reet was counting, does not read as one that used nothing.
      expect(days[2]).toMatch(/: no reports$/)
      // Before anything is chosen it says which day was the largest.
      await expect(shown).toHaveText(/^Most on \d{1,2} [A-Z][a-z]{2,3} \d{4} 7,000 tokens$/)
      const read = label => label.replace(': ', ' ')
      // Under the pointer, or a finger, the nearest day is read out, a day with nothing too.
      const plot = chart.locator('.plot'), wide = await plot.evaluate(el => el.clientWidth), at = (day, y) => ({ position: { x: wide * (day + .5) / 7, y } })
      if (touch) await plot.tap(at(2, 10))
      else await plot.hover(at(2, 10))
      await expect(shown).toHaveText(read(days[2]))
      if (!touch) {
        await plot.hover(at(4, 140))
        await expect(shown).toHaveText(read(days[4]))
        await page.getByRole('heading', { level: 1 }).hover()
        await expect(shown).toHaveText(/^Most on/)
      }
      // One stop for Tab, then the arrow keys, Home and End; the day with the focus is the one shown.
      await expect(chart.locator('.plot button[tabindex="0"]')).toHaveCount(1)
      await bars.last().focus()
      await expect(shown).toHaveText(read(days[6]))
      await page.keyboard.press('ArrowLeft')
      await expect(bars.nth(5)).toBeFocused()
      await expect(shown).toHaveText(read(days[5]))
      await page.keyboard.press('Home')
      await expect(bars.first()).toBeFocused()
      await page.keyboard.press('ArrowLeft')
      await expect(bars.first()).toBeFocused()
      await page.keyboard.press('End')
      await expect(bars.last()).toBeFocused()
      await page.keyboard.press('Tab')
      await expect(bars.last()).not.toBeFocused()
      expect(await page.evaluate(() => !!document.activeElement.closest('.plot'))).toBe(false)
      // The same days as a table, in full.
      await chart.getByRole('button', { name: 'Show as a table' }).click()
      const table = chart.getByRole('table', { name: 'Tokens a day' })
      await expect(table.locator('tbody tr')).toHaveCount(7)
      await expect(table.locator('tbody tr').nth(2)).toContainText('No reports')
      await expect(table.locator('tbody tr').nth(6)).toContainText('7,000')
      await chart.getByRole('button', { name: 'Show as a chart' }).click()
      // 90 days: as long as reports are kept, all in view, and nothing to compare with.
      await press(page, 'Period', '90 days')
      await expect(bars).toHaveCount(90)
      await expect(chart).toContainText('reet keeps reports for 90 days.')
      await expect(chart.locator('[data-usage-change]')).toHaveCount(0)
      expect(await noSideways(page)).toBe(true)
      expect(await chart.locator('.plot').evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
      await page.screenshot({ path: `${shots}/trend-${width}-${theme}.png` })
      expect(errors).toEqual([])
      await context.close()
    }
  }

  if (run('period before')) {
    // Compared with the same number of days before, in a second read the page does not wait for.
    let release
    const gate = new Promise(resolve => { release = resolve })
    const past = to => to < now - day
    const { page, context, asked } = await open({ usage: async (from, to, n, by) => { if (!past(to)) return { ...figures(from, to, { since: now - 90 * day }), by, groups: [] }; await gate; const then = figures(from, to, { since: now - 90 * day }); then.agents[0].input = 700_000; return then } })
    await press(page, 'Period', '7 days')
    await expect(page.locator('[data-usage-totals]')).toHaveText('1.6M tokens across 21 sessions')
    await expect.poll(() => asked.filter(q => past(q.to)).length).toBe(1)
    await expect(page.locator('[data-usage-change]')).toHaveCount(0)
    release()
    await expect(page.locator('[data-usage-change]')).toHaveText('Up 33% on the 7 days before')
    // Another grouping is the same period: nothing to read again.
    await press(page, 'Group by', 'Model')
    await expect.poll(() => asked.at(-1).by).toBe('model')
    await expect(page.locator('[data-usage-where]')).toContainText('No tokens were reported in this period.')
    expect(asked.filter(q => past(q.to))).toHaveLength(1)
    await expect(page.locator('[data-usage-change]')).toHaveText('Up 33% on the 7 days before')
    // Today is not compared.
    await press(page, 'Period', 'Today')
    await expect(page.locator('[data-total=tokens]')).toHaveText('100k')
    await expect(page.locator('[data-usage-change]')).toHaveCount(0)
    await context.close()
    // One that can't be read says nothing, and one for a period since left is let go.
    let slow
    const held = new Promise(resolve => { slow = resolve })
    const other = await open({ usage: async (from, to) => {
      if (!past(to)) return figures(from, to, { since: now - 90 * day })
      if (to - from > 8 * day) return { status: 500, json: { error: 'down' } }
      await held
      return { ...figures(from, to, { since: now - 90 * day }), agents: zero().map((agent, at) => at ? agent : { ...agent, input: 1, sessions: 1 }) }
    } })
    await press(other.page, 'Period', '7 days')
    await expect.poll(() => other.asked.filter(q => past(q.to)).length).toBe(1)
    const dropped = other.page.waitForEvent('requestfailed', request => request.url().includes('/api/v2/usage?') && past(Number(new URL(request.url()).searchParams.get('to'))))
    await press(other.page, 'Period', '30 days')
    await dropped
    await expect.poll(() => other.asked.filter(q => past(q.to)).length).toBe(2)
    slow()
    await expect(other.page.locator('[data-total=tokens]')).toHaveText('1.6M')
    await expect(other.page.locator('[data-usage-change]')).toHaveCount(0)
    await expect(other.page.getByRole('alert')).toHaveCount(0)
    await other.context.close()
  }

  if (run('long absence')) {
    // A tab that slept for hours reads the new figures while its comparison is as old as the sleep: that one is dropped,
    // and nothing is said until the period before has been read again.
    const noon = new Date(now).setUTCHours(12, 0, 0, 0)
    let befores = 0
    const { page, context, errors } = await open({ path: '', usage: (from, to) => {
      if (to < noon - day && ++befores > 1) return new Promise(() => {})
      const answer = figures(from, to, { since: noon - 90 * day })
      if (to < noon - day) answer.agents[0].input = 700_000
      return answer
    } })
    await page.clock.install({ time: noon })
    await page.goto(`${base}/usage`)
    await press(page, 'Period', '7 days')
    await expect(page.locator('[data-usage-change]')).toHaveText('Up 33% on the 7 days before')
    await page.clock.fastForward(10 * hour)
    await expect.poll(() => befores).toBe(2)
    await expect(page.locator('[data-usage-change]')).toHaveCount(0)
    await expect(page.locator('[data-total=tokens]')).toHaveText('1.6M')
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('growing figures')) {
    // The figures grow with each minute's refresh, and the comparison with them, from one read of the period before.
    // The clock starts at midday: at midnight the seven days move on, and the seven before them are read for that too.
    let input = 900_000, down = true
    const noon = new Date(now).setUTCHours(12, 0, 0, 0), past = to => to < noon - day
    const { page, context, asked } = await open({ path: '', usage: (from, to) => past(to) && down ? { status: 500, json: { error: 'down' } }
      : { ...figures(from, to, { since: noon - 90 * day }), agents: zero().map((agent, at) => at ? agent : { ...agent, input: past(to) ? 1_000_000 : input, sessions: 1 }) } })
    const before = () => asked.filter(q => past(q.to)).length, change = page.locator('[data-usage-change]')
    await page.clock.install({ time: noon })
    await page.goto(`${base}/usage`)
    await press(page, 'Period', '7 days')
    await expect(page.locator('[data-total=tokens]')).toHaveText('900k')
    await expect.poll(before).toBe(1)
    await expect(change).toHaveCount(0)
    // One that failed is tried again with the next refresh.
    down = false
    await page.clock.runFor(61_000)
    await expect(change).toHaveText('Down 10% on the 7 days before')
    input = 1_500_000
    await page.clock.runFor(61_000)
    await expect(page.locator('[data-total=tokens]')).toHaveText('1.5M')
    await expect(change).toHaveText('Up 50% on the 7 days before')
    expect(before()).toBe(2)
    // An hour on, what was left of the day then is part of the comparison too.
    await page.clock.runFor(60 * 61_000)
    await expect.poll(before).toBe(3)
    await context.close()
  }

  if (run('dates')) {
    // Every date on the page is in the person's own order: the one they chose, or the browser's when they chose none.
    const months = '(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sept?|Oct|Nov|Dec)'
    const dayFirst = new RegExp(`\\d ${months}\\b`), monthFirst = new RegExp(`${months} \\d{1,2}(?![\\d:])`)
    for (const [dateFormat, own, other] of [['', monthFirst, dayFirst], ['dmy', dayFirst, monthFirst]]) {
      const { page, context } = await open({ dateFormat, usage: daily })
      await press(page, 'Period', '7 days')
      await page.locator('[data-usage-sources]').scrollIntoViewIfNeeded()
      for (const name of ['Cline', 'OpenCode']) await page.getByRole('button', { name: `Details of ${name}` }).click()
      for (const place of ['[data-usage-day]', '[data-usage-dates]', '.axis span:first-child', '[data-session=s1]', '[data-cline-usage] .details > p:first-of-type', '[data-opencode-usage] .summary', '[data-opencode-usage] tbody th', '[data-ollama-cloud] .summary']) {
        await expect(page.locator(place).first(), `${place}, ${dateFormat || 'none chosen'}`).toContainText(own)
        await expect(page.locator(place).first(), `${place}, ${dateFormat || 'none chosen'}`).not.toContainText(other)
      }
      await expect(page.locator('.plot button').first()).toHaveAccessibleName(own)
      await context.close()
    }
  }

  if (run('waiting sources')) {
    // One machine that is slow to answer holds up what stands above the last section, so that section says it is waiting.
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark']]) {
      let answer
      const slow = new Promise(resolve => { answer = resolve })
      const { page, context, sourceReads } = await open({ width, touch, theme, routes: { '/api/v2/machines/a2/accounts': async () => { await slow; return accounts([]) } } })
      await expect(row(page, 'claude')).toBeVisible()
      const section = page.locator('[data-usage-sources]'), waiting = section.getByRole('status', { name: 'Reading from the controller…' })
      await section.scrollIntoViewIfNeeded()
      await expect(waiting).toBeInViewport()
      expect(sourceReads).toEqual([])
      await page.screenshot({ path: `${shots}/waiting-${width}-${theme}.png` })
      answer()
      await expect(page.locator('[data-usage-plan-agent]')).toHaveCount(6)
      await section.scrollIntoViewIfNeeded()
      await expect(section.locator('[data-cline-usage]')).toContainText('110 tokens across 1 task')
      await expect(waiting).toHaveCount(0)
      await context.close()
    }
  }

  if (run('group by')) {
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark']]) {
      const groups = { model: [{ key: 'default', name: 'default', input: 60_000, output: 5_000, cached: 2_000, turns: 4 }, { key: '', name: 'No model', input: 1_000, output: 0, cached: 0, turns: 1 }] }
      let hold = null
      const { page, context, asked } = await open({ width, touch, theme, usage: async (from, to, n, by) => { if (by === 'project') await hold; return { ...figures(from, to), by, groups: groups[by] ?? [] } } })
      const group = page.getByRole('group', { name: 'Group by' })
      await expect(group.getByRole('button', { name: 'Agent' })).toHaveAttribute('aria-pressed', 'true')
      await expect(row(page, 'claude')).toBeVisible()
      const entries = await page.evaluate(() => history.length)
      await group.getByRole('button', { name: 'Model' }).click()
      await expect(group.getByRole('button', { name: 'Model' })).toHaveAttribute('aria-pressed', 'true')
      const rows = page.locator('[data-usage-row]')
      await expect(rows).toHaveCount(2)
      await expect(rows.first()).toContainText('Agent default')
      await expect(rows.first().locator('[data-figure]')).toHaveText('65k')
      await expect(rows.first()).toContainText('Cached (read and written) 2,000')
      await expect(rows.first().locator('td, dd').nth(2)).toHaveText('4')
      await expect(rows.last().locator('td, dd').nth(2)).toHaveText('1')
      await expect(rows.last()).toContainText('No model')
      await expect(row(page, 'claude')).toHaveCount(0)
      expect(asked.at(-1).by).toBe('model')
      // The server counts reports for these, not sessions.
      await expect(page.locator('[data-usage-where]')).toContainText('Reports')
      // The address says which, without a new step for Back.
      await expect(page).toHaveURL(`${base}/usage?by=model`)
      expect(await page.evaluate(() => history.length)).toBe(entries)
      // While another grouping is read the page says it is reading, never that nothing was used.
      let release
      hold = new Promise(resolve => { release = resolve })
      await group.getByRole('button', { name: 'Project' }).click()
      await expect(page.getByRole('status', { name: 'Reading usage by project…' })).toBeVisible()
      await expect(page.locator('[data-usage-where]')).not.toContainText('No tokens were reported')
      release()
      await expect(page.locator('[data-usage-where]')).toContainText('No tokens were reported in this period.')
      if (touch) expect(await group.getByRole('button', { name: 'Agent' }).evaluate(el => el.getBoundingClientRect().height)).toBeGreaterThanOrEqual(44)
      expect(await noSideways(page)).toBe(true)
      await page.screenshot({ path: `${shots}/group-by-${width}-${theme}.png` })
      await group.getByRole('button', { name: 'Agent' }).click()
      await expect(page).toHaveURL(`${base}/usage`)
      await context.close()
    }
    // The address opens on its grouping, asked for once, and one it does not know is agents.
    const { page, context, asked } = await open({ path: '/usage?by=model', usage: (from, to, n, by) => ({ ...figures(from, to), by, groups: [{ key: 'm', name: 'made-up-large', input: 5, output: 5, cached: 0, turns: 1 }] }) })
    await expect(page.locator('[data-usage-row]')).toHaveCount(1)
    await expect(page.getByRole('group', { name: 'Group by' }).getByRole('button', { name: 'Model' })).toHaveAttribute('aria-pressed', 'true')
    expect(asked.map(q => q.by)).toEqual(['model'])
    await page.goto(`${base}/usage?by=colour`)
    await expect(row(page, 'claude')).toBeVisible()
    expect(asked.at(-1).by).toBe('agent')
    await context.close()
  }

  if (run('sorting')) {
    const cost = (currency, pounds) => [{ currency, micros: pounds * 1_000_000 }]
    const usage = second => (from, to) => {
      const answer = figures(from, to)
      const set = (at, over) => { answer.agents[at] = { ...answer.agents[at], cached: 0, factoryStages: 0, ...over } }
      set(0, { input: 900, sessions: 1, costs: cost('USD', 1) }); set(1, { input: 700, sessions: 9 }); set(2, { input: 500, sessions: 5, costs: cost(second, 3) })
      return answer
    }
    const { page, context } = await open({ usage: usage('USD') })
    const table = page.getByRole('table', { name: 'Where it went' })
    const head = name => table.getByRole('columnheader', { name })
    await expect(head('Tokens')).toHaveAttribute('aria-sort', 'descending')
    expect(await rowKeys(page)).toEqual(['claude', 'codex', 'opencode'])
    const sorted = async (name, direction, keys) => {
      await head(name).getByRole('button').click()
      await expect(head(name)).toHaveAttribute('aria-sort', direction)
      await expect(table.locator('[aria-sort]')).toHaveCount(1)
      expect(await rowKeys(page)).toEqual(keys)
    }
    await sorted('Tokens', 'ascending', ['opencode', 'codex', 'claude'])
    await sorted('Agent', 'ascending', ['claude', 'codex', 'opencode'])
    await sorted('Agent', 'descending', ['opencode', 'codex', 'claude'])
    await sorted('Share', 'descending', ['claude', 'codex', 'opencode'])
    await sorted('Sessions', 'descending', ['codex', 'opencode', 'claude'])
    // An agent that reported no cost comes after those that did, whichever way round.
    await sorted('Cost', 'descending', ['opencode', 'claude', 'codex'])
    await sorted('Cost', 'ascending', ['claude', 'opencode', 'codex'])
    await expect(row(page, 'codex')).toContainText('not reported')
    // The sessions sort the same way: the latest first until a header is pressed.
    const sessions = page.locator('[data-usage-sessions]'), ids = () => sessions.locator('[data-session]').evaluateAll(all => all.map(el => el.dataset.session))
    await expect(sessions.getByRole('columnheader', { name: 'Last activity' })).toHaveAttribute('aria-sort', 'descending')
    expect(await ids()).toEqual(['s1', 's2', 's3'])
    await sessions.getByRole('columnheader', { name: 'Session' }).getByRole('button').click()
    await expect(sessions.getByRole('columnheader', { name: 'Session' })).toHaveAttribute('aria-sort', 'ascending')
    expect(await ids()).toEqual(['s1', 's3', 's2'])
    await context.close()
    // Amounts in two currencies can't be put in order: they are shown, with nothing to press.
    const two = await open({ usage: usage('GBP') })
    const costs = two.page.getByRole('table', { name: 'Where it went' }).getByRole('columnheader', { name: 'Cost' })
    await expect(costs).toBeVisible()
    await expect(costs.getByRole('button')).toHaveCount(0)
    await expect(row(two.page, 'opencode').locator('[data-cost]')).toHaveText('£3.00')
    await two.context.close()
    // On a phone the rows are cards, and sorting is a menu above them.
    const phone = await open({ width: 390, height: 844, touch: true, usage: usage('USD') })
    await expect(row(phone.page, 'claude')).toBeVisible()
    await expect(phone.page.locator('[data-usage-where] table')).toHaveCount(0)
    expect(await rowKeys(phone.page)).toEqual(['claude', 'codex', 'opencode'])
    await phone.page.locator('[data-usage-where]').getByRole('button', { name: 'Sort' }).click()
    await phone.page.getByRole('radio', { name: 'Cost' }).check()
    await expect.poll(() => rowKeys(phone.page)).toEqual(['opencode', 'claude', 'codex'])
    await phone.page.getByRole('radio', { name: 'Least first' }).check()
    await expect.poll(() => rowKeys(phone.page)).toEqual(['claude', 'opencode', 'codex'])
    await phone.context.close()
  }

  if (run('chosen row')) {
    const model = (key, input) => ({ key, name: key, input, output: 0, cached: 0, turns: 2 })
    // The small model was used in the seven days, not today.
    const usage = (from, to, n, by) => ({ ...figures(from, to), by, groups: by === 'model' ? [model('made-up-large', 9_000), ...(to - from > 2 * day ? [model('made-up-small', 4_000)] : [])] : [] })
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark']]) {
      const { page, context } = await open({ width, touch, theme, path: '/usage?by=model', usage })
      await press(page, 'Period', '7 days')
      const sessions = page.locator('[data-usage-sessions]'), listed = sessions.locator('[data-session]')
      await expect(row(page, 'made-up-small')).toBeVisible()
      await expect(listed).toHaveCount(3)
      const small = row(page, 'made-up-small').getByRole('button')
      await expect(small).toHaveAttribute('aria-pressed', 'false')
      await small.click()
      await expect(small).toHaveAttribute('aria-pressed', 'true')
      await expect(listed).toHaveCount(1)
      await expect(listed).toContainText('Tidy the old importer')
      await expect(sessions.getByRole('heading', { name: 'Sessions in this period' })).toBeInViewport()
      const chip = sessions.getByRole('button', { name: 'Latest model: made-up-small, show every session' })
      await expect(chip).toContainText('✕')
      await expect(sessions).toContainText('A session that changed model counts under each one above, and only its last one here.')
      await page.screenshot({ path: `${shots}/chosen-${width}-${theme}.png` })
      // The chip shows them all again, and goes back to the row, the keyboard with it, so the next one is at hand.
      await chip.click()
      await expect(listed).toHaveCount(3)
      await expect(small).toHaveAttribute('aria-pressed', 'false')
      await expect(small).toBeFocused()
      await expect(small).toBeInViewport({ ratio: 1 })
      // A period without the model has no such row, so the choice goes with it rather than leaving an empty list.
      await small.click()
      await expect(listed).toHaveCount(1)
      await press(page, 'Period', 'Today')
      await expect(row(page, 'made-up-small')).toHaveCount(0)
      await expect(listed).toHaveCount(3)
      await expect(sessions.getByRole('button', { name: /^Latest model:/ })).toHaveCount(0)
      // So does another grouping.
      await row(page, 'made-up-large').getByRole('button').click()
      await expect(listed).toHaveCount(2)
      await press(page, 'Group by', 'Agent')
      await expect(row(page, 'claude')).toBeVisible()
      await expect(listed).toHaveCount(3)
      await context.close()
    }
  }

  if (run('addresses')) {
    // Each section the page once had as a view of its own is still where its address opens.
    for (const [width, touch] of [[1440, false], [390, true]]) {
      for (const [path, heading] of [['/usage?view=plans', 'Plan limits'], ['/usage?view=sources', 'Read from the controller'], ['/usage?view=activity', 'Where it went'], ['/usage?by=model&view=activity', 'Where it went']]) {
        const { page, context, asked, sourceReads } = await open({ width, touch, path })
        await expect(page.locator('[data-usage-plan-agent]')).toHaveCount(6)
        await expect(page.getByRole('heading', { name: heading })).toBeInViewport()
        // On a wide screen the breakdown shows without scrolling too, so being in view is not enough: the page went to it.
        if (heading === 'Where it went') await expect.poll(() => page.getByRole('heading', { name: heading }).evaluate(el => Math.round(el.getBoundingClientRect().top))).toBeLessThan(100)
        if (path.includes('sources')) await expect.poll(() => sourceReads.length).toBe(3)
        if (path.includes('by=')) expect(asked[0].by).toBe('model')
        await context.close()
      }
    }
    // A person who moves the page is left where they are, though more of it arrives.
    let release
    const gate = new Promise(resolve => { release = resolve })
    const moved = await open({ path: '/usage?view=sources', usage: async (from, to) => { await gate; return figures(from, to) } })
    await expect(moved.page.getByRole('heading', { name: 'Read from the controller' })).toBeInViewport()
    await expect(moved.page.locator('[data-usage-plan-agent]')).toHaveCount(6)
    await moved.page.keyboard.press('Home')
    await expect(moved.page.getByRole('heading', { level: 1 })).toBeInViewport()
    release()
    await expect(row(moved.page, 'claude')).toBeVisible()
    await expect(moved.page.getByRole('heading', { level: 1 })).toBeInViewport()
    await moved.context.close()
    // An address opened in a tab behind another is at its section when the person comes to it, minutes later. A browser does
    // not lay out a tab nobody sees, so nothing has measured the page, or moved it, by then.
    const behind = await open({ path: '' })
    await behind.page.addInitScript(() => {
      const unseen = []
      Object.defineProperty(document, 'visibilityState', { get: () => window.seen ? 'visible' : 'hidden' })
      window.ResizeObserver = class extends ResizeObserver {
        observe(el) { if (window.seen) super.observe(el); else unseen.push(() => this.gone || super.observe(el)) }
        disconnect() { this.gone = true; super.disconnect() }
      }
      document.addEventListener('visibilitychange', () => unseen.splice(0).forEach(measure => measure()))
    })
    await behind.page.clock.install({ time: now })
    await behind.page.goto(`${base}/usage?view=sources`)
    await expect(behind.page.locator('[data-cline-usage]')).toContainText('110 tokens')
    await expect(row(behind.page, 'claude')).toBeVisible()
    await behind.page.clock.runFor(121_000)
    await behind.page.evaluate(() => { window.seen = true; document.dispatchEvent(new Event('visibilitychange')) })
    await expect(behind.page.getByRole('heading', { name: 'Read from the controller' })).toBeInViewport()
    await behind.context.close()
  }

  if (run('cline')) {
    const every = { ...clineUsage, directories: ['/home/sam/.cline/data', '/srv/cline'], tasks: 12, skipped: 2, from: '2026-03-02', totals: { input: 1_000, output: 200, cacheRead: 30, cacheWrite: 4, total: 1_234 }, models: [{ model: 'made-up-large', input: 1_000, output: 200, cacheRead: 30, cacheWrite: 4, total: 1_234 }], days: [{ date: '2026-03-02', input: 1_000, output: 200, cacheRead: 30, cacheWrite: 4, total: 1_234 }] }
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark']]) {
      const { page, context, errors, sourceReads } = await open({ width, touch, theme, path: '/usage/cline', cline: params => params.has('from') ? clineUsage : every })
      const read = () => sourceReads.filter(x => x.tool === 'cline')
      // The page Cline's history had for itself: Usage, with Cline open on everything it has recorded.
      await expect(page.getByRole('heading', { level: 1, name: 'Usage' })).toHaveCount(1)
      await expect(page).toHaveTitle('Usage · reet.sh')
      const cline = page.locator('[data-cline-usage]')
      await expect(cline).toContainText('1,234 tokens across 12 tasks')
      await expect(cline).toBeInViewport()
      // The figure is not the period's, and the row says so whether it is open or closed.
      await expect(cline.getByRole('heading', { level: 3 })).toHaveText(/^Cline\s*All recorded days$/)
      await cline.getByRole('button', { name: 'Details of Cline' }).click()
      await expect(cline.locator('.details')).toHaveCount(0)
      await expect(cline.getByRole('heading', { level: 3 })).toHaveText(/^Cline\s*All recorded days$/)
      await page.screenshot({ path: `${shots}/cline-closed-${width}-${theme}.png` })
      await cline.getByRole('button', { name: 'Details of Cline' }).click()
      expect(read().map(x => x.query)).toEqual([''])
      await expect(cline.getByRole('button', { name: 'All recorded days' })).toHaveAttribute('aria-pressed', 'true')
      await expect(cline).toContainText('2 Mar 2026 to 27 Nov 2026')
      await expect(cline).toContainText('Input 1,000 · Output 200 · Cache write 4 · Cache read 30')
      await expect(cline).toContainText('2 malformed or incomplete records were skipped.')
      await expect(cline.locator('.dirs li')).toHaveText(['/home/sam/.cline/data', '/srv/cline'])
      await expect(cline.getByRole('table', { name: 'Cline by model' })).toContainText('made-up-large')
      await expect(cline.getByRole('table', { name: 'Cline by day' })).toContainText('2 Mar 2026')
      expect(await noSideways(page)).toBe(true)
      await page.screenshot({ path: `${shots}/cline-${width}-${theme}.png` })
      // A quiet button is a button: the list of agents with nothing to show does not lend it its style.
      const box = name => cline.getByRole('button', { name }).evaluate(el => { const style = getComputedStyle(el); return [style.paddingLeft, style.fontSize] })
      expect(await box('Refresh')).toEqual(await box('Details of Cline'))
      await cline.getByRole('button', { name: 'Refresh' }).click()
      await expect.poll(() => read().length).toBe(2)
      // The period the page is on, with the keyboard still where it was.
      const chosen = cline.getByRole('button', { name: 'This period' })
      await chosen.click()
      await expect(cline).toContainText('110 tokens across 1 task')
      await expect(chosen).toHaveAttribute('aria-pressed', 'true')
      await expect(cline.getByRole('heading', { level: 3 })).toHaveText('Cline')
      if (!touch) await expect(chosen).toBeFocused()
      expect(new URLSearchParams(read().at(-1).query).get('tz')).toBe('Europe/London')
      expect(errors).toEqual([])
      await context.close()
    }
    // It has no entry of its own in the menu.
    const { page, context } = await open({ path: '/usage/cline' })
    await page.getByRole('button', { name: /^More/ }).first().click()
    const more = page.getByRole('navigation', { name: 'More pages' })
    await expect(more.getByRole('link', { name: 'Usage', exact: true })).toHaveAttribute('aria-current', 'page')
    await expect(more.getByRole('link', { name: 'Cline usage' })).toHaveCount(0)
    await context.close()
  }

  if (run('ollama cloud')) {
    // The provider reports 30 days at most, so at 90 the row says what it covers.
    const { page, context, sourceReads } = await open({ path: '/usage?view=sources' })
    const cloud = page.locator('[data-ollama-cloud]')
    await expect(cloud).toContainText('42 requests')
    await expect(cloud).not.toContainText('Last 30 days')
    await press(page, 'Period', '90 days')
    await expect(cloud.getByRole('heading')).toHaveText(/^Ollama Cloud\s*Last 30 days$/)
    await expect(cloud).toContainText('42 requests')
    expect(new URLSearchParams(sourceReads.filter(x => x.tool === 'ollama').at(-1).query).get('range')).toBe('30d')
    await context.close()
    // A server with no key of its own has no row for it, and one the provider refused says so.
    const none = await open({ path: '/usage?view=sources', cloud: range => ({ state: 'no_key', range, checkedAt: now, sentence: 'No key.' }) })
    await expect(none.page.locator('[data-opencode-usage]')).toContainText('1,560 tokens')
    await expect(none.page.locator('[data-ollama-cloud]')).toHaveCount(0)
    await none.context.close()
    const slow = await open({ path: '/usage?view=sources', cloud: range => ({ state: 'rate_limited', range, checkedAt: now, sentence: 'Ollama Cloud asked reet to slow down.', retryAfter: 90 }) })
    await expect(slow.page.locator('[data-ollama-cloud] [data-ollama-sentence]')).toHaveText('Ollama Cloud asked reet to slow down. Try again in 2 minutes.')
    await slow.context.close()
    // Whatever kept its figures away, it can be asked again from its own row. Until there is an answer the reason stays.
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark']]) {
      const refused = range => ({ state: 'rate_limited', range, checkedAt: now, sentence: 'Ollama Cloud asked reet to slow down.', retryAfter: 90 })
      const answers = [refused, () => ({ status: 502, json: { error: 'down' } }), ollama], wait = held()
      let reads = 0
      const again = await open({ width, touch, theme, path: '/usage?view=sources', cloud: async range => { if (++reads === 3) await wait.answer; return answers[reads - 1](range) } })
      const cloudRow = again.page.locator('[data-ollama-cloud]'), retry = cloudRow.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      // As with every failed read here, both the first failure and a second one are told.
      const alert = cloudRow.getByRole('alert')
      await expect(alert.locator('p')).toHaveText('Ollama Cloud asked reet to slow down. Try again in 2 minutes.')
      await again.page.screenshot({ path: `${shots}/ollama-again-${width}-${theme}.png` })
      await enter(retry)
      await expect(alert.locator('p')).toContainText('could not be read just now')
      await expect(retry).toBeFocused()
      await retry.press('Enter')
      const trying = cloudRow.getByRole('button', { name: 'Trying…' })
      await expect(trying).toBeFocused()
      await expect(cloudRow.locator('[data-ollama-sentence]')).toBeVisible()
      // Pressed again while it waits, it asks for nothing more.
      await trying.press('Enter')
      wait.release()
      await expect(cloudRow).toContainText('42 requests')
      expect(reads).toBe(3)
      await expect(cloudRow.getByRole('button', { name: /Try/ })).toHaveCount(0)
      await expect(cloudRow.getByRole('heading', { name: 'Ollama Cloud' })).toBeFocused()
      await again.context.close()
    }
    // An account that has made no requests has answered.
    const unused = await open({ path: '/usage?view=sources', cloud: range => ({ ...ollama(range), sentence: 'No requests in this window.', totals: { requestCount: 0 } }) })
    await expect(unused.page.locator('[data-ollama-cloud]')).toContainText('No requests in this window.')
    await expect(unused.page.locator('[data-ollama-cloud]').getByRole('button')).toHaveCount(0)
    await unused.context.close()
  }

  if (run('cost')) {
    // An agent that reports a cost shows it, one figure per currency, under a heading and a line that say it is the agent's own;
    // reasoning tokens have their own label; and an agent that reports neither shows no figure for either.
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark'], [390, true, 'light'], [1440, false, 'dark']]) {
      const priced = { thought: 1_500, costs: [{ currency: 'GBP', micros: 3_000 }, { currency: 'USD', micros: 41_200 }] }
      const groups = { model: [{ key: 'made-up-large', name: 'made-up-large', input: 60_000, output: 5_000, cached: 0, turns: 4, thought: 1_500, costs: priced.costs }, { key: '', name: 'No model', input: 1_000, output: 0, cached: 0, turns: 1 }] }
      const usage = (from, to, n, by) => {
        const answer = figures(from, to)
        answer.agents[2] = { ...answer.agents[2], input: 10_000, output: 2_000, sessions: 3, ...priced }
        return { ...answer, by, groups: groups[by] ?? [] }
      }
      const { page, context, errors } = await open({ width, touch, theme, usage })
      const opencode = row(page, 'opencode'), claude = row(page, 'claude')
      await expect(opencode.locator('.detail')).toHaveText('Input 10k · Output 2,000 · Reasoning 1,500')
      await expect(opencode.locator('[data-cost]')).toHaveText('£0.003 and US$0.04')
      await expect(page.locator('[data-usage-where]')).toContainText('Cost is what each agent reported.')
      await expect(page.locator('[data-usage-totals]')).toContainText('Reasoning 1,500 · Cost £0.003 and US$0.04 as reported by the agent')
      await expect(page.locator('[data-total=reasoning]')).toHaveText('1,500')
      await expect(page.locator('[data-total=cost]')).toHaveText('£0.003 and US$0.04')
      await expect(page.locator('[data-usage-trend]')).toContainText('Cost agents reported')
      // The other agent reports neither: no reasoning, and in place of a cost the words, never a zero.
      await expect(claude.locator('.detail')).toHaveText('1 Factory stage · Input 90k · Output 10k')
      await expect(claude.locator('[data-cost]')).toHaveCount(0)
      await expect(claude).toContainText('not reported')
      await expect(claude).not.toContainText('Reasoning')
      await press(page, 'Group by', 'Model')
      const rows = page.locator('[data-usage-row]')
      await expect(rows).toHaveCount(2)
      await expect(rows.first().locator('.detail')).toHaveText('Input 60k · Output 5,000 · Reasoning 1,500')
      await expect(rows.first().locator('[data-cost]')).toHaveText('£0.003 and US$0.04')
      await expect(rows.last().locator('[data-cost]')).toHaveCount(0)
      await expect(rows.last()).toContainText('not reported')
      await expect(rows.last()).not.toContainText('Reasoning')
      expect(await noSideways(page), `${width} ${theme}`).toBe(true)
      // The cost is as readable as the figures beside it: the same size, at least 14 px, and the same ink.
      const read = el => { const style = getComputedStyle(el); return { size: parseFloat(style.fontSize), colour: style.color } }
      const line = await page.locator('[data-cost]').first().evaluate(read)
      expect(line.size).toBeGreaterThanOrEqual(14)
      expect(line, `${width} ${theme}`).toEqual(await page.locator('[data-figure]').first().evaluate(read))
      await page.screenshot({ path: `${shots}/cost-${width}-${theme}.png`, fullPage: true })
      expect(errors).toEqual([])
      await context.close()
    }
  }

  if (run('retired')) {
    // An agent reet no longer starts still counts, and its row says why it is there.
    const { page, context } = await open({ usage: (from, to) => { const answer = figures(from, to); answer.agents.push({ tool: 'gemini', name: 'Made-up agent', reports: 'retired', input: 5_000, output: 0, cached: 0, sessions: 1, factoryStages: 0 }); return answer } })
    await expect(row(page, 'gemini').locator('[data-figure]')).toHaveText('5,000')
    await expect(row(page, 'gemini').locator('[data-retired]')).toHaveText('reet no longer starts Made-up agent. These figures are from sessions it ran before.')
    await context.close()
  }

  if (run('sessions')) {
    const { page, context } = await open({ usage: (from, to) => figures(from, to, { more: true }) })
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
    // The server cut its list: the page says so, and again when a row's sessions are picked from it.
    await expect(section.locator('.more')).toHaveText('Showing the latest 3 sessions; more reported tokens in this period.')
    await row(page, 'claude').getByRole('button').click()
    await expect(section.locator('[data-session]')).toHaveCount(2)
    await expect(section.locator('.more')).toHaveText('These are from the latest 3 sessions; more reported tokens in this period.')
    await context.close()
    // A long list is folded, as another section follows it.
    const many = await open({ usage: (from, to) => ({ ...figures(from, to), sessions: Array.from({ length: 45 }, (_, at) => session(`n${at}`, { lastAt: now - at * minute })) }) })
    const listed = many.page.locator('[data-session]')
    await expect(listed).toHaveCount(20)
    await many.page.getByRole('button', { name: 'Show all 45 sessions' }).click()
    await expect(listed).toHaveCount(45)
    await many.page.getByRole('button', { name: 'Show 20 sessions' }).click()
    await expect(listed).toHaveCount(20)
    await many.context.close()
    // On a phone, the same sessions are cards.
    const phone = await open({ width: 390, height: 844, touch: true })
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
    // Nothing ever counted: one sentence and one button where the figures will be. The plans are there all the same.
    const { page, context } = await open({ machines: [], plans: {}, usage: (from, to) => ({ from, to, since: 0, agents: zero(), gaffer: [], sessions: [], more: false }) })
    const totals = page.locator('[data-usage-totals]')
    await expect(totals).toHaveText('Your agents have not reported anything yet. reet counts what they report from now on.')
    expect((await totals.boundingBox()).height).toBeGreaterThan(10)
    await expect(page.getByRole('link', { name: 'Open Sessions' })).toHaveAttribute('href', '/sessions')
    await expect(page.locator('[data-usage-trend], [data-usage-where], [data-usage-gaffer], [data-usage-sessions]')).toHaveCount(0)
    // What is below is for the period all the same, so its dates stand here.
    await expect(page.locator('[data-usage-dates]')).toHaveText(/^\d{1,2} [A-Z][a-z]{2,3} · Europe\/London$/)
    await expect(noPlan(page, 'claude')).toContainText('No connected machine reports sign-ins.')
    await context.close()
    // Gaffer's own requests are counted apart from the agents, so they show for an account whose agents reported nothing.
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark']]) {
      const gaffer = await open({ width, touch, theme, usage: (from, to) => ({ ...figures(from, to), since: 0, agents: zero(), sessions: [], gaffer: [{ provider: 'Made-up provider', model: 'made-up-chat', input: 900_000, output: 40_000, replies: 120 }] }) })
      await expect(gaffer.page.locator('[data-usage-gaffer]')).toContainText('940k tokens')
      await expect(gaffer.page.locator('[data-usage-gaffer]')).toContainText('120 replies')
      await expect(gaffer.page.locator('[data-usage-totals]')).toHaveText('Your agents have not reported anything yet. reet counts what they report from now on.')
      await expect(gaffer.page.locator('[data-usage-trend], [data-usage-where], [data-usage-sessions]')).toHaveCount(0)
      await press(gaffer.page, 'Period', '7 days')
      await expect(gaffer.page.locator('[data-usage-dates]')).toHaveText(/^\d{1,2} [A-Z][a-z]{2,3} to \d{1,2} [A-Z][a-z]{2,3} · Europe\/London$/)
      await gaffer.page.screenshot({ path: `${shots}/gaffer-alone-${width}-${theme}.png` })
      await gaffer.context.close()
    }
    // Nothing in this period, with a count from before it: each section says so in its own sentence, and Gaffer has none.
    const quietDay = await open({ usage: (from, to) => ({ from, to, since: now - 20 * day, agents: zero(), gaffer: [], sessions: [], more: false }) })
    await expect(quietDay.page.locator('[data-usage-totals]')).toHaveText('No tokens reported in this period')
    await expect(quietDay.page.locator('[data-usage-where]')).toContainText('No tokens were reported in this period.')
    for (const [tool, name, reports] of AGENTS) {
      await expect(quiet(quietDay.page, tool)).toContainText(name)
      await expect(quiet(quietDay.page, tool)).toContainText(reports === 'chat' ? 'No tokens reported in this period.' : 'runs only in a terminal here, which reports no token counts.')
    }
    await expect(quietDay.page.locator('[data-usage-sessions]')).toContainText('No session reported tokens in this period.')
    await expect(quietDay.page.locator('[data-usage-gaffer]')).toHaveCount(0)
    await expect(quietDay.page.locator('.closing')).toContainText('These figures cover reports received from reet sessions.')
    expect(await quietDay.page.locator('.closing').evaluate(el => parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(14)
    await quietDay.context.close()
  }

  if (run('failed read')) {
    let down = false
    const { page, context, asked } = await open({ path: '', usage: (from, to) => down ? { status: 503, json: { error: 'down' } } : figures(from, to) })
    await page.clock.install({ time: now })
    await page.goto(`${base}/usage`)
    const totals = page.locator('[data-usage-totals]')
    await expect(totals).toHaveText('100k tokens across 2 sessions')
    // The minute's quiet refresh fails: the figures stay and the page says so, with a way to try again.
    down = true
    await page.clock.runFor(61_000)
    await expect(page.getByRole('alert').locator('p')).toHaveText('Usage could not be read. The figures below are from the last read.')
    expect(asked.length).toBe(2)
    await expect(totals).toHaveText('100k tokens across 2 sessions')
    await expect(row(page, 'claude').locator('[data-figure]')).toHaveText('100k')
    await expect(row(page, 'claude').locator('.detail')).toContainText('1 Factory stage')
    // The next refresh takes the button away by itself: a keyboard that was on it is not sent to the top of the page.
    down = false
    await page.getByRole('button', { name: 'Try again' }).focus()
    await page.clock.runFor(61_000)
    await expect(page.getByRole('alert')).toHaveCount(0)
    await expect(page.getByRole('heading', { level: 1, name: 'Usage' })).toBeFocused()
    down = true
    await page.clock.runFor(61_000)
    await expect(page.getByRole('alert')).toHaveCount(1)
    down = false
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByRole('alert')).toHaveCount(0)
    expect(asked.length).toBe(5)
    // Another grouping that can't be read says so where its rows would be. The rest is for this period and stands.
    down = true
    await press(page, 'Group by', 'Machine')
    const where = page.locator('[data-usage-where]')
    await expect(where.getByRole('alert')).toContainText('Usage by machine could not be read.')
    await expect(page.getByRole('alert')).toHaveCount(1)
    await expect(where).not.toContainText('No tokens were reported')
    await expect(page.locator('[data-total=tokens]')).toHaveText('100k')
    await press(page, 'Group by', 'Agent')
    await expect(row(page, 'claude')).toBeVisible()
    await context.close()
    // A first read that fails has nothing to keep: the sentence and the button. The plans and the sources stand.
    const first = await open({ usage: () => ({ status: 500, json: { error: 'down' } }) })
    await expect(first.page.getByRole('alert')).toContainText('Usage could not be read.')
    await expect(first.page.getByRole('button', { name: 'Try again' })).toBeVisible()
    await expect(first.page.locator('[data-usage-dates]')).toHaveText(/^\d{1,2} [A-Z][a-z]{2,3} · Europe\/London$/)
    await first.page.screenshot({ path: `${shots}/first-read-failed.png` })
    await expect(first.page.locator('[data-usage-plan-agent]')).toHaveCount(6)
    await expect(first.page.locator('[data-running-low]')).toBeVisible()
    await first.page.locator('[data-usage-sources]').scrollIntoViewIfNeeded()
    await expect(first.page.locator('[data-cline-usage]')).toContainText('110 tokens')
    await first.context.close()
    // The machines can't be listed: the plans say so, and the rest stands.
    let listed = false
    const plans = await open({ routes: { '/api/v2/terminal/machines': () => listed ? { machines: [machine('a1', 'studio')] } : { status: 500, json: { error: 'down' } } } })
    const limits = plans.page.locator('[data-usage-plans]')
    await expect(limits.getByRole('alert')).toContainText('reet could not read your machines’ sign-ins.')
    await expect(row(plans.page, 'claude')).toBeVisible()
    await expect(plans.page.getByRole('alert')).toHaveCount(1)
    listed = true
    await limits.getByRole('button', { name: 'Try again' }).click()
    await expect(plan(plans.page, 'claude')).toBeVisible()
    await expect(plans.page.getByRole('alert')).toHaveCount(0)
    // Nobody pressed Check plan limits, so this was the ordinary read.
    expect(plans.reads).toEqual(['a1'])
    // A later read that fails keeps the rows, and says they are from before.
    listed = false
    await limits.getByRole('button', { name: 'Check plan limits' }).click()
    await expect(limits.getByRole('alert').locator('p')).toHaveText('reet could not read your machines’ sign-ins. What is below is from the last read.')
    await expect(plan(plans.page, 'claude')).toBeVisible()
    await plans.context.close()
    // One of the controller's sources fails alone.
    let broken = true
    const source = await open({ path: '/usage?view=sources', cline: () => broken ? { status: 500, json: { error: 'Cline usage could not be read.' } } : clineUsage })
    const cline = source.page.locator('[data-cline-usage]')
    await expect(cline.getByRole('alert')).toContainText('Cline usage could not be read.')
    await expect(source.page.locator('[data-opencode-usage]')).toContainText('1,560 tokens')
    await expect(source.page.getByRole('alert')).toHaveCount(1)
    broken = false
    await cline.getByRole('button', { name: 'Try again' }).click()
    await expect(cline).toContainText('110 tokens across 1 task')
    await source.context.close()
    // A refused session signs out.
    const signedOut = await open({ usage: () => ({ status: 401, json: { error: 'sign in' } }) })
    await expect(signedOut.page.getByRole('heading', { name: /sign in/i }).first()).toBeVisible()
    await signedOut.context.close()
  }

  if (run('grouping after a failure')) {
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark']]) {
      let down = false, wait = held()
      const { page, context } = await open({ width, touch, theme, path: '', usage: async (from, to, n, by) => {
        if (by === 'model') await wait.answer
        return down ? { status: 503, json: { error: 'down' } } : { ...figures(from, to), by, groups: [{ key: 'm', name: 'made-up-large', input: 5, output: 5, cached: 0, turns: 1 }] }
      } })
      await page.clock.install({ time: now })
      await page.goto(`${base}/usage`)
      await expect(row(page, 'claude')).toBeVisible()
      down = true
      await page.clock.runFor(61_000)
      await expect(page.getByRole('alert')).toContainText('Usage could not be read.')
      // That failure says nothing of the grouping pressed next: it is being read, until it has failed too.
      await press(page, 'Group by', 'Model')
      const where = page.locator('[data-usage-where]'), waiting = where.getByRole('status', { name: 'Reading usage by model…' })
      await expect(waiting).toBeVisible()
      await expect(page.getByRole('alert')).toHaveCount(0)
      await page.screenshot({ path: `${shots}/grouping-held-${width}-${theme}.png` })
      wait.release()
      await expect(where.getByRole('alert')).toContainText('Usage by model could not be read.')
      // A try is seen to be one, and the keyboard stays in the section when its button gives way.
      down = false
      wait = held()
      await enter(where.getByRole('button', { name: 'Try again' }))
      await expect(waiting).toBeVisible()
      await expect(where.getByRole('alert')).toHaveCount(0)
      await expect(where.getByRole('heading', { name: 'Where it went' })).toBeFocused()
      wait.release()
      await expect(row(page, 'm')).toBeVisible()
      await context.close()
    }
  }

  if (run('announcements')) {
    let input = 100_000
    const { page, context } = await open({ path: '', usage: (from, to) => { const answer = figures(from, to); answer.agents[0].input = input += 100_000; return answer } })
    await page.clock.install({ time: now })
    await page.goto(`${base}/usage`)
    const tokens = page.locator('[data-total=tokens]'), totals = page.locator('[data-usage-totals]')
    await expect(tokens).toHaveText('210k')
    await expect(page.locator('[data-usage-plan-agent]')).toHaveCount(6)
    const told = await listen(page)
    for (const figure of ['310k', '410k']) {
      await page.clock.runFor(61_000)
      await expect(tokens).toHaveText(figure)
      await expect(totals).toContainText(figure)
    }
    expect(await told()).toEqual([])
    // A period the person chose is told.
    await press(page, 'Period', '30 days')
    await expect(totals).toContainText('across 21 sessions')
    const period = await told()
    expect(period[0]).toBe('Reading usage for the last 30 days…')
    expect(period.at(-1)).toMatch(/^\S+ tokens across 21 sessions/)
    // And the minute after it is not.
    await page.clock.runFor(61_000)
    await expect(totals).toContainText(await tokens.textContent())
    expect(await told()).toEqual([])
    await context.close()
    // Who heard that usage could not be read hears the figures when the minute's refresh brings them.
    let down = true
    const again = await open({ path: '', usage: (from, to) => down ? { status: 503, json: { error: 'down' } } : figures(from, to) })
    await again.page.clock.install({ time: now })
    await again.page.goto(`${base}/usage`)
    const alert = again.page.getByRole('alert')
    await expect(alert).toContainText('Usage could not be read.')
    const heard = await listen(again.page)
    down = false
    await again.page.clock.runFor(61_000)
    await expect(alert).toHaveCount(0)
    expect(await heard(), 'after a first read that failed').toEqual(['100k tokens across 2 sessions'])
    down = true
    await press(again.page, 'Period', '7 days')
    await expect(alert).toContainText('The figures below are from the last read, for another period.')
    await heard()
    down = false
    await again.page.clock.runFor(61_000)
    await expect(alert).toHaveCount(0)
    expect(await heard(), 'after another period that failed').toEqual(['1.6M tokens across 21 sessions'])
    await again.page.clock.runFor(61_000)
    expect(await heard()).toEqual([])
    await again.context.close()
  }

  if (run('another period after a failure')) {
    for (const [width, touch, theme] of [[1440, false, 'light'], [390, true, 'dark']]) {
      let down = false, wait
      const { page, context } = await open({ width, touch, theme, path: '', usage: async (from, to) => { await wait?.answer; return down ? { status: 503, json: { error: 'down' } } : figures(from, to) } })
      await page.clock.install({ time: now })
      await page.goto(`${base}/usage`)
      const alert = page.getByRole('alert'), activity = page.locator('.activity').first(), dates = page.locator('[data-usage-dates]')
      await expect(row(page, 'claude')).toBeVisible()
      const today = await dates.textContent()
      down = true
      await page.clock.runFor(61_000)
      await expect(alert).toContainText('Usage could not be read.')
      // That failure says nothing of the period pressed next. Its figures are being read, and those of today, under today's
      // date, are dimmed until they are here.
      wait = held()
      await press(page, 'Period', '7 days')
      await expect(page.locator('[data-usage-totals]')).toHaveText('Reading usage for the last 7 days…')
      await expect(alert).toHaveCount(0)
      await expect(activity).toHaveAttribute('aria-busy', 'true')
      await expect(activity).toHaveCSS('opacity', '0.6')
      await expect(dates).toHaveText(today)
      await page.screenshot({ path: `${shots}/period-held-${width}-${theme}.png` })
      // When it fails too, that is said anew.
      wait.release()
      await expect(alert.locator('p')).toHaveText('Usage could not be read. The figures below are from the last read, for another period.')
      await expect(alert.getByRole('button', { name: 'Try again' })).toBeVisible()
      await expect(activity).toHaveCSS('opacity', '0.6')
      // And the next one starts clean again.
      down = false
      wait = held()
      await press(page, 'Period', '30 days')
      await expect(alert).toHaveCount(0)
      wait.release()
      await expect(page.locator('[data-total=tokens]')).toHaveText('1.6M')
      await expect(activity).toHaveCSS('opacity', '1')
      await context.close()
    }
  }

  if (run('keyboard focus')) {
    // A button that is busy keeps the focus, and one that goes hands it to the heading it stood under.
    let wait = held()
    const slow = async answer => { await wait.answer; return answer }
    const next = () => { wait = held() }
    let down = { usage: true, machines: true, cline: true, opencode: true }, first = true
    const failure = { status: 500, json: { error: 'down' } }
    const answers = (name, good) => async () => { const bad = down[name]; if (!first) await wait.answer; return bad ? failure : good }
    const { page, context } = await open({ path: '/usage?view=sources', usage: async (from, to) => answers('usage', figures(from, to))(), cline: answers('cline', clineUsage), opencode: answers('opencode', opencodeUsage),
      routes: { '/api/v2/terminal/machines': answers('machines', { machines: [machine('a1', 'studio')] }), '/api/v2/machines/a1/accounts/refresh': () => slow(accounts([claudePlan])) } })
    const main = page.locator('main'), places = {
      usage: [page.locator('.usage > .notice'), page.getByRole('heading', { level: 1, name: 'Usage' })],
      machines: [page.locator('[data-usage-plans] .notice'), page.getByRole('heading', { name: 'Plan limits' })],
      cline: [page.locator('[data-cline-usage]'), page.locator('[data-cline-usage]').getByRole('heading', { level: 3 })],
      opencode: [page.locator('[data-opencode-usage]'), page.locator('[data-opencode-usage]').getByRole('heading', { level: 3 })],
    }
    await expect(main.getByRole('button', { name: 'Try again' })).toHaveCount(4)
    first = false
    for (const [name, [place, heading]] of Object.entries(places)) {
      // Tried and failed again: the button is where it was, with the focus.
      const again = place.getByRole('button', { name: 'Try again' }), trying = place.getByRole('button', { name: 'Trying…' })
      await enter(again)
      await expect(trying, name).toBeFocused()
      wait.release(); next()
      await expect(again, name).toBeFocused()
      // Tried and answered: the button goes.
      down[name] = false
      await again.press('Enter')
      await expect(trying, name).toBeFocused()
      wait.release(); next()
      await expect(place.getByRole('button', { name: /^Try/ }), name).toHaveCount(0)
      await expect(heading, name).toBeFocused()
    }
    const check = page.getByRole('button', { name: /^Check/ })
    await enter(check)
    await expect(check).toHaveText('Checking…')
    await expect(check).toBeFocused()
    // Two requests, one after the other: the machines, then each one's plans.
    wait.release()
    await expect(check).toHaveText('Check plan limits')
    await expect(check).toBeFocused()
    next()
    const cline = page.locator('[data-cline-usage]'), refresh = cline.getByRole('button', { name: /^(Refresh|Reading…)$/ })
    await cline.getByRole('button', { name: 'Details of Cline' }).click()
    await enter(refresh)
    await expect(refresh).toHaveText('Reading…')
    await expect(refresh).toBeFocused()
    wait.release(); next()
    await expect(refresh).toHaveText('Refresh')
    await expect(refresh).toBeFocused()
    await context.close()
  }

  if (run('large text')) {
    // Text at twice its size, as a phone's own setting makes it: the choices wrap in their box and nothing goes off the side.
    const { page, context } = await open({ width: 390, touch: true })
    await page.locator('[data-usage-sources]').scrollIntoViewIfNeeded()
    await page.getByRole('button', { name: 'Details of Cline' }).click()
    const size = () => page.getByRole('group', { name: 'Period' }).getByRole('button', { name: 'Today' }).evaluate(el => el.getBoundingClientRect().width)
    const before = await size()
    await page.evaluate(() => { document.documentElement.style.webkitTextSizeAdjust = '200%' })
    await expect.poll(size).toBeGreaterThan(before * 1.3)
    // Not `innerWidth`: on a phone it grows with what sticks out.
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
    expect(await page.locator('.periods').evaluateAll(all => all.map(el => el.scrollWidth - el.clientWidth))).toEqual([0, 0])
    await page.evaluate(() => scrollTo(0, 0))
    await page.screenshot({ path: `${shots}/large-text-390.png` })
    await context.close()
  }

  if (run('who may see it')) {
    // A viewer and an instance without accounts are told why there is nothing here, at both addresses, and nothing is read.
    for (const path of ['/usage', '/usage/cline']) {
      const viewer = await open({ path, status: { user: { id: 2, name: 'Vi', email: 'vi@example.test', role: 'viewer' } } })
      await expect(viewer.page.getByRole('heading', { level: 1 })).toHaveText('Usage needs a writer account.')
      expect([viewer.asked, viewer.reads, viewer.sourceReads]).toEqual([[], [], []])
      await viewer.context.close()
      const nobody = await open({ path, status: { mode: 'none', user: null } })
      await expect(nobody.page.getByRole('heading', { level: 1 })).toHaveText('Usage needs an account.')
      expect([nobody.asked, nobody.reads, nobody.sourceReads]).toEqual([[], [], []])
      await nobody.context.close()
    }
    // With remote terminals off the figures are still read. The machines are listed, and refuse to say who is signed in.
    const off = await open({ plans: {}, routes: Object.fromEntries(['a1', 'a2'].map(id => [`/api/v2/machines/${id}/accounts`, { status: 403, json: { error: 'remote terminals are off' } }])) })
    await expect(row(off.page, 'claude')).toBeVisible()
    await expect(noPlan(off.page, 'claude')).toContainText("reet couldn't ask studio for its sign-ins just now.")
    await expect(off.page.getByRole('alert')).toHaveCount(0)
    await off.context.close()
  }

  if (run('chips link')) {
    const { page, context } = await open({ path: '' })
    await page.goto(`${base}/`)
    const strip = page.locator('[data-plan-left] button.strip').first()
    await expect(strip).toBeVisible()
    await strip.click()
    const panel = page.getByRole('dialog', { name: 'Plan limits', exact: true })
    const link = panel.getByRole('link', { name: 'See all usage', exact: true })
    // It is asked for among plans, so it lands at the plans.
    await expect(link).toHaveAttribute('href', '/usage?view=plans')
    await link.click()
    await expect(page.getByRole('heading', { level: 1, name: 'Usage' })).toBeAttached()
    await expect(plan(page, 'claude')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Plan limits' })).toBeInViewport()
    await context.close()
  }

  if (run('settings link')) {
    const { page, context } = await open({ path: '' })
    await page.goto(`${base}/account/profile#agents`)
    await expect(page.getByRole('heading', { name: 'Usage', exact: true })).toBeVisible()
    await expect(page.getByRole('checkbox', { name: "Show how much of each agent's plan is left" })).toHaveCount(0)
    await page.locator('[data-usage-note]').getByRole('link', { name: 'See all usage' }).click()
    await expect(page).toHaveURL(`${base}/usage?view=plans`)
    await expect(plan(page, 'claude')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Plan limits' })).toBeInViewport()
    await context.close()
  }

  if (run('factory')) {
    const section = page => page.locator('[data-usage-factory]'), cards = page => page.locator('[data-delivery]')
    for (const [width, touch, theme] of [[1440, false, 'light'], [1440, false, 'dark'], [390, true, 'light'], [390, true, 'dark']]) {
      const { page, context, errors, state } = await open({ width, touch, theme, scale: 2, factory: deliveries(6, { stopped: 1 }) })
      const figure = key => page.locator(`[data-factory-figure=${key}] dd`)
      await expect(section(page)).toContainText('6 Factory pipelines finished in this period.')
      await expect(figure('time')).toHaveText(['35 min', 'The middle one, from 6 of 6'])
      await expect(figure('waited')).toHaveText(['5 min', 'Of 3 h 30 min in all, from 6 of 6'])
      await expect(figure('first')).toHaveText(['5 of 6', 'Nothing sent back'])
      await expect(figure('back')).toHaveText(['Twice, 1 by you and 1 by the merge check', 'From 6 of 6'])
      await expect(figure('tokens')).toHaveText(['720k', 'From 6 of 6'])
      await expect(figure('cost')).toHaveText(['US$1.23', 'From 1 of 6, 1 of them not for every session'])
      await expect(section(page).locator('[data-factory-stopped]')).toHaveText('1 pipeline stopped or failed in this period and has not carried on. It is in no other figure.')
      // Newest first, in the server's order. One that reet still has opens in Factory; one that is gone is only named.
      await expect(cards(page).locator('.title')).toHaveText([1, 2, 3, 4, 5, 6].map(n => `Pipeline ${n}`))
      await expect(cards(page).first().getByRole('link', { name: 'Pipeline 1' })).toHaveAttribute('href', `/factory?pipeline=${'f'.repeat(32)}.p1`)
      await expect(cards(page).first().locator('dd')).toHaveText([/\d/, '10 min', '5 min', 'Twice, 1 by you and 1 by the merge check', 'US$1.23, from 2 of 3 sessions. No cost is held for the rest'])
      await expect(cards(page).nth(1).getByRole('link')).toHaveCount(0)
      await expect(cards(page).nth(1)).toContainText('No longer in Factory')
      expect(await noSideways(page), `${width} ${theme}`).toBe(true)
      await section(page).screenshot({ path: `${shots}/factory-${width}-${theme}.png` })
      expect(state.unexpected).toEqual([]); expect(errors).toEqual([])
      await context.close()
    }
    // Few are listed without figures over them; none is one line; what stopped is still said, and so is a short log.
    const few = await open({ factory: deliveries(3, { since: now - minute }) })
    await expect(section(few.page)).toContainText('3 Factory pipelines finished in this period. Figures over them all are shown from 5 on.')
    await expect(few.page.locator('[data-factory-figure]')).toHaveCount(0)
    await expect(cards(few.page)).toHaveCount(3)
    await expect(section(few.page)).toContainText('counted since')
    await few.context.close()
    // An account whose agents never reported a token has its pipelines all the same.
    const none = await open({ factory: deliveries(0, { stopped: 2 }), usage: (from, to) => ({ from, to, since: 0, agents: zero(), gaffer: [], sessions: [], more: false }) })
    await expect(section(none.page)).toContainText('No Factory pipeline finished in this period.')
    await expect(section(none.page)).toContainText('2 pipelines stopped or failed')
    await none.context.close()
    // Another period is read, another grouping is not. Past ten the list is folded.
    const many = await open({ factory: deliveries(21) })
    await expect(cards(many.page)).toHaveCount(10)
    await section(many.page).getByRole('button', { name: 'Show all 21 pipelines' }).click()
    await expect(cards(many.page)).toHaveCount(21)
    await section(many.page).getByRole('button', { name: 'Show 10 pipelines' }).click()
    await expect(cards(many.page)).toHaveCount(10)
    await press(many.page, 'Group by', 'Machine')
    await expect.poll(() => many.asked.some(a => a.by === 'machine')).toBe(true)
    expect(many.factoryReads).toHaveLength(1)
    await press(many.page, 'Period', '7 days')
    await expect.poll(() => many.factoryReads.length).toBe(2)
    expect(many.factoryReads[1].from).toBeLessThan(many.factoryReads[0].from)
    await many.context.close()
  }

  if (run('factory failed')) {
    // A read that fails leaves the rest of the page standing, first or later, and the keyboard keeps its place.
    let down = true
    const { page, context, factoryReads } = await open({ path: '', factory: (from, to) => down ? { status: 500, json: { error: 'down' } } : deliveries(6)(from, to) })
    await page.clock.install({ time: now })
    await page.goto(`${base}/usage`)
    const section = page.locator('[data-usage-factory]')
    await expect(section.getByRole('alert').locator('p')).toHaveText('The Factory figures could not be read.')
    await expect(page.locator('[data-usage-totals]')).toHaveText('100k tokens across 2 sessions')
    down = false
    await enter(section.getByRole('button', { name: 'Try again' }))
    await expect(section.locator('[data-delivery]')).toHaveCount(6)
    await expect(section.getByRole('heading', { name: 'Factory' })).toBeFocused()
    down = true
    await page.clock.runFor(61_000)
    await expect(section.getByRole('alert').locator('p')).toHaveText('The Factory figures could not be read. What is below is from the last read.')
    await expect(section.locator('[data-delivery]')).toHaveCount(6)
    await press(page, 'Period', '7 days')
    await expect(section.getByRole('alert').locator('p')).toHaveText('The Factory figures could not be read. What is below is from the last read, for another period.')
    expect(factoryReads.length).toBe(4)
    await context.close()
    // Hidden for a while, nothing is read; back in view it is read at once, as the figures above are.
    const away = await open({ path: '', factory: deliveries(6) })
    await away.page.clock.install({ time: now })
    await away.page.addInitScript(() => { Object.defineProperty(document, 'visibilityState', { get: () => window.away ? 'hidden' : 'visible' }) })
    await away.page.goto(`${base}/usage`)
    await expect(away.page.locator('[data-delivery]')).toHaveCount(6)
    await away.page.evaluate(() => { window.away = true })
    await away.page.clock.runFor(61_000)
    expect(away.factoryReads).toHaveLength(1)
    await away.page.evaluate(() => { window.away = false; document.dispatchEvent(new Event('visibilitychange')) })
    await expect.poll(() => away.factoryReads.length).toBe(2)
    await away.context.close()
  }

  if (run('sizes')) {
    for (const [width, touch] of [[320, true], [390, true], [834, true], [1024, false], [1440, false]]) {
      for (const theme of ['light', 'dark']) {
        const { page, context, errors } = await open({ width, height: 900, touch, theme, scale: 2, factory: deliveries(21, { stopped: 1 }) })
        await expect(page.locator('[data-usage-row]').first()).toBeVisible()
        await expect(page.locator('[data-delivery]').first()).toBeVisible()
        await expect(page.locator('[data-usage-sessions] [data-session]').first()).toBeVisible()
        await expect(page.locator('[data-usage-plan-agent=ollama]')).toBeVisible()
        // Every section, with what opens in place open.
        await page.locator('[data-usage-sources]').scrollIntoViewIfNeeded()
        await expect(page.locator('[data-opencode-usage]')).toContainText('1,560 tokens')
        for (const name of ['Cline', 'OpenCode', 'Ollama Cloud']) await page.getByRole('button', { name: `Details of ${name}` }).click()
        await expect(page.locator('[data-ollama-cloud] .figures')).toBeVisible()
        await press(page, 'Period', '7 days')
        await expect(page.locator('[data-usage-trend] .plot')).toBeVisible()
        await expect(page.locator('[data-opencode-usage]').getByRole('table')).toHaveCount(2)
        expect(await noSideways(page), `${width} ${theme}`).toBe(true)
        // Nor does the breakdown or the session list hide a column behind a scroll of its own.
        expect(await page.locator('.table-wrap:not(.boxed)').evaluateAll(all => all.map(el => el.scrollWidth - el.clientWidth).filter(over => over > 0)), `${width} ${theme}`).toEqual([])
        // Nothing reads smaller than 14 px (an agent's mark is a decorative tile, hidden from assistive technology).
        const small = await page.locator('main').evaluate(main => [...main.querySelectorAll('*')].filter(el => el.childNodes.length && [...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim()) && el.getClientRects().length && !el.closest('[aria-hidden=true]') && parseFloat(getComputedStyle(el).fontSize) < 14).map(el => `${el.tagName}.${el.className}:${el.textContent.trim().slice(0, 20)}`))
        expect(small, `${width} ${theme}`).toEqual([])
        if (touch) {
          // Everything to press is at least 44 px high, but a bar of the chart: there a finger picks the nearest day.
          const short = await page.locator('main').evaluate(main => [...main.querySelectorAll('button, a')].filter(el => el.getClientRects().length && !el.closest('.plot, nav') && el.getBoundingClientRect().height < 44 && !el.matches('.pick')).map(el => el.textContent.trim().slice(0, 30)))
          expect(short, `${width} ${theme}`).toEqual([])
        }
        // A focused period button shows its ring.
        await page.getByRole('group', { name: 'Period' }).getByRole('button', { name: '7 days' }).focus()
        await page.keyboard.press('Shift+Tab'); await page.keyboard.press('Tab')
        expect(await page.evaluate(() => getComputedStyle(document.activeElement).outlineStyle)).not.toBe('none')
        await page.screenshot({ path: `${shots}/usage-${width}-${theme}.png`, fullPage: true })
        expect(errors).toEqual([])
        await context.close()
      }
    }
  }
  console.log('Usage page passed.')
} finally { await browser.close() }

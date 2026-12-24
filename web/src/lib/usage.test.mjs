import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

// usage.ts takes its token formatter from gafferOutcome.ts, its plan wording from agentAccounts.ts and its model names
// from models.ts (which needs catalogue.ts alone) and its dates from time.ts, so each is compiled on its own and handed over in place of the import.
const compile = file => ts.transpileModule(readFileSync(new URL(file, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const url = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const models = url(compile('./models.ts').replace(`'./catalogue'`, `'${url(compile('./catalogue.ts'))}'`))
const source = compile('./usage.ts').replace(`'./models'`, `'${models}'`).replace(`'./gafferOutcome'`, `'${url(compile('./gafferOutcome.ts'))}'`).replace(`'./time'`, `'${url(compile('./time.ts'))}'`).replace(`'./agentAccounts'`, `'${url(compile('./agentAccounts.ts'))}'`)
const u = await import(url(source))

const minute = 60_000, hour = 60 * minute, day = 24 * hour
const now = Date.UTC(2026, 10, 18, 15, 30)

test('the three periods start at local midnight in the named zone and end at the next one', () => {
  // 18 November 2026, 15:30 UTC is 10:30 in New York (UTC-5) and 02:30 on the 19th in Tokyo (UTC+9).
  assert.deepEqual(u.periodRange('today', 'America/New_York', now), { from: Date.UTC(2026, 10, 18, 5), to: Date.UTC(2026, 10, 19, 5) })
  assert.deepEqual(u.periodRange('today', 'Asia/Tokyo', now), { from: Date.UTC(2026, 10, 18, 15), to: Date.UTC(2026, 10, 19, 15) })
  assert.deepEqual(u.periodRange('today', 'UTC', now), { from: Date.UTC(2026, 10, 18), to: Date.UTC(2026, 10, 19) })
  // 7 days is today and the six before it; 30 days likewise.
  assert.deepEqual(u.periodRange('week', 'UTC', now), { from: Date.UTC(2026, 10, 12), to: Date.UTC(2026, 10, 19) })
  assert.deepEqual(u.periodRange('month', 'UTC', now), { from: Date.UTC(2026, 9, 20), to: Date.UTC(2026, 10, 19) })
  // An unknown period is today; an unknown zone falls back to the browser's own and still gives a day-long range.
  assert.deepEqual(u.periodRange('nonsense', 'UTC', now), u.periodRange('today', 'UTC', now))
  const loose = u.periodRange('today', 'Not/AZone', now)
  assert.ok(loose.from <= now && loose.to > now && loose.to - loose.from >= 23 * hour && loose.to - loose.from <= 25 * hour)
})

test('a range across a change of clocks counts local days, not 24-hour blocks', () => {
  // London's clocks went back at 02:00 BST on 25 October 2026. On 26 October at noon, seven days back starts at local
  // midnight on 20 October, which is still summer time (23:00 UTC the day before).
  const at = Date.UTC(2026, 9, 26, 12)
  const week = u.periodRange('week', 'Europe/London', at)
  assert.equal(week.from, Date.UTC(2026, 9, 19, 23))
  assert.equal(week.to, Date.UTC(2026, 9, 27, 0))
  // That week holds a 25-hour day, so it is longer than seven times 24 hours.
  assert.equal(week.to - week.from, 7 * day + hour)
  // The day of the change itself is 25 hours long.
  const sunday = u.periodRange('today', 'Europe/London', Date.UTC(2026, 9, 25, 12))
  assert.equal(sunday.from, Date.UTC(2026, 9, 24, 23))
  assert.equal(sunday.to - sunday.from, 25 * hour)
  // New York springs forward on 8 March 2026: that day is 23 hours long.
  const spring = u.periodRange('today', 'America/New_York', Date.UTC(2026, 2, 8, 18))
  assert.equal(spring.from, Date.UTC(2026, 2, 8, 5))
  assert.equal(spring.to - spring.from, 23 * hour)
  // Every period stays inside what the controller accepts.
  for (const period of ['today', 'week', 'month', 'quarter']) {
    const r = u.periodRange(period, 'Pacific/Chatham', at)
    assert.ok(r.to > r.from && r.to - r.from <= 92 * day, period)
  }
})

test('totals are words a person reads, with the counted-since note only when the range starts before it', () => {
  const answer = (over = {}) => ({ from: Date.UTC(2026, 10, 12), to: Date.UTC(2026, 10, 19), since: Date.UTC(2026, 10, 14, 9), agents: [
    { tool: 'claude', name: 'Claude Code', reports: 'chat', input: 1_200_000, output: 100_000, cached: 0, sessions: 14, factoryStages: 3 },
    { tool: 'opencode', name: 'OpenCode', reports: 'chat', input: 250_000, output: 50_000, cached: 0, sessions: 7, factoryStages: 0 },
    { tool: 'copilot', name: 'GitHub Copilot', reports: 'terminal_only', input: 0, output: 0, cached: 0, sessions: 0, factoryStages: 0 },
  ], gaffer: [], sessions: [], more: false, ...over })
  assert.equal(u.totalsLine(answer(), 'UTC', 'dmy'), '1.6M tokens across 21 sessions · counted since 14 Nov')
  // The period's own session count, when the controller gives it, counts a session whose agent changed once.
  assert.equal(u.totalsLine(answer({ sessionCount: 20 }), 'UTC', 'dmy'), '1.6M tokens across 20 sessions · counted since 14 Nov')
  assert.equal(u.totalsLine(answer({ sessionCount: 0, agents: [] }), 'UTC', 'dmy'), 'No tokens reported in this period · counted since 14 Nov')
  // A range that starts after the first count does not say since when.
  assert.equal(u.totalsLine(answer({ since: Date.UTC(2026, 9, 1) }), 'UTC', 'dmy'), '1.6M tokens across 21 sessions')
  assert.equal(u.totalsLine(answer({ agents: [{ tool: 'claude', name: 'Claude Code', reports: 'chat', input: 900, output: 99, cached: 0, sessions: 1, factoryStages: 0 }] }), 'UTC', 'dmy'), '999 tokens across 1 session · counted since 14 Nov')
  // Counted before, but nothing in this range.
  assert.equal(u.totalsLine(answer({ agents: [] }), 'UTC', 'dmy'), 'No tokens reported in this period · counted since 14 Nov')
  // Nothing reported at all, ever. Gaffer's own requests are counted apart, so it speaks of the agents only.
  assert.equal(u.totalsLine(answer({ since: 0, agents: [] }), 'UTC', 'dmy'), 'Your agents have not reported anything yet. reet counts what they report from now on.')
  assert.equal(u.tokens(1_234_567), '1.2M')
  assert.equal(u.tokens(12_345), '12k')
  assert.equal(u.tokens(1_234), '1,234')
})

test('an agent with nothing to show says why, and one with any figure has a row', () => {
  const agent = (over = {}) => ({ tool: 'claude', name: 'Claude Code', reports: 'chat', input: 0, output: 0, cached: 0, sessions: 0, factoryStages: 0, ...over })
  assert.equal(u.whyNoTokens(agent()), 'No tokens reported in this period.')
  assert.equal(u.whyNoTokens(agent({ thought: 0, costs: [] })), 'No tokens reported in this period.')
  assert.equal(u.whyNoTokens(agent({ tool: 'copilot', name: 'GitHub Copilot', reports: 'terminal_only' })), 'GitHub Copilot runs only in a terminal here, which reports no token counts.')
  // An agent with only a cost (a turn that failed after the agent priced it) is still a report.
  for (const some of [{ input: 1 }, { output: 1 }, { cached: 1 }, { thought: 1 }, { sessions: 1 }, { costs: [{ currency: 'USD', micros: 0 }] }]) assert.equal(u.whyNoTokens(agent(some)), '', JSON.stringify(some))
})

test('a row has the figures behind its tokens, with reasoning and a cost only where the agent reported them', () => {
  const agent = (over = {}) => ({ tool: 'claude', name: 'Claude Code', reports: 'chat', input: 10_000, output: 2_000, cached: 0, sessions: 3, factoryStages: 0, ...over })
  const row = over => u.usageRows(report([agent(over)]), 'agent')[0]
  assert.equal(row({ input: 1_100_000, output: 100_000, cached: 900_000, factoryStages: 3 }).detail, '3 Factory stages · Input 1.1M · Output 100k · Cached (read and written) 900k')
  assert.equal(row({ input: 10, output: 5, factoryStages: 1 }).detail, '1 Factory stage · Input 10 · Output 5')
  // Reasoning is its own figure beside the others, not folded into the output.
  assert.deepEqual([row({ thought: 1_500 }).detail, row({ thought: 1_500 }).tokens], ['Input 10k · Output 2,000 · Reasoning 1,500', 12_000])
  // Each currency is on its own, in the order the controller sent them, and is never added to another.
  const cost = (...costs) => row({ costs: costs.map(([currency, micros]) => ({ currency, micros })) }).cost
  assert.equal(cost(['USD', 41_200]), 'US$0.04')
  assert.equal(cost(['GBP', 3_000], ['USD', 1_250_000]), '£0.003 and US$1.25')
  assert.equal(cost(['EUR', 5_000_000], ['GBP', 2_500_000], ['USD', 10_000_000]), '€5.00, £2.50 and US$10.00')
  // A cost the agent reported as nothing is still a cost it reported.
  assert.equal(cost(['USD', 0]), 'US$0.00')
  assert.deepEqual([row({ input: 0, output: 0, sessions: 0, costs: [{ currency: 'USD', micros: 5_000 }] }).cost, row({ input: 0, output: 0, sessions: 0, costs: [{ currency: 'USD', micros: 5_000 }] }).tokens], ['US$0.005', 0])
  for (const quiet of [{}, { thought: 0, costs: [] }, { costs: undefined }]) assert.deepEqual([row(quiet).detail, row(quiet).cost, row(quiet).micros], ['Input 10k · Output 2,000', '', null])
  // An agent reet no longer starts keeps its earlier figures, and says why it is still listed.
  assert.equal(row({ tool: 'old-agent', name: 'Old Agent', reports: 'retired' }).note, 'reet no longer starts Old Agent. These figures are from sessions it ran before.')
  assert.equal(row().note, undefined)
})

test('the period as a whole says cost and reasoning in the same words', () => {
  const answer = (agents, over = {}) => ({ from: Date.UTC(2026, 10, 12), to: Date.UTC(2026, 10, 19), since: Date.UTC(2026, 10, 14, 9), agents, gaffer: [], sessions: [], more: false, ...over })
  const a = (over = {}) => ({ tool: 'opencode', name: 'OpenCode', reports: 'chat', input: 900, output: 99, cached: 0, sessions: 1, factoryStages: 0, ...over })
  // Two agents priced in the same currency add; one in another currency stays apart. No cost, no clause.
  assert.equal(u.totalsLine(answer([a({ thought: 40, costs: [{ currency: 'USD', micros: 1_000_000 }] }), a({ tool: 'claude', thought: 2, costs: [{ currency: 'GBP', micros: 500_000 }, { currency: 'USD', micros: 250_000 }] })]), 'UTC', 'dmy'),
    '1,998 tokens across 2 sessions · Reasoning 42 · Cost £0.50 and US$1.25 as reported by the agent · counted since 14 Nov')
  assert.equal(u.totalsLine(answer([a()]), 'UTC', 'dmy'), '999 tokens across 1 session · counted since 14 Nov')
})

test('an agent without plan figures gets one sentence chosen from the answer, never from its name', () => {
  const machine = (host, over = {}) => ({ host, reads: true, terminalOff: false, answer: { state: 'read', sentence: '', planLimits: true, checkedAt: now, accounts: [] }, ...over })
  const withAccount = (host, ...list) => machine(host, { answer: { state: 'read', sentence: '', planLimits: true, checkedAt: now, accounts: list } })
  const plan = (tool, over) => ({ tool, state: 'signed_in', method: 'subscription', account: 'sam@example.test', plan: 'go', limitsState: 'read', ...over })

  // Any agent: what decides is the answer. OpenCode, Cline and Copilot are treated alike.
  for (const [tool, name] of [['opencode', 'OpenCode'], ['copilot', 'GitHub Copilot'], ['claude', 'Claude Code']]) {
    assert.equal(u.planSentence(tool, name, [withAccount('studio', { tool, state: 'none', limitsState: 'not_asked' })], now), 'No sign-in found on studio.')
    assert.equal(u.planSentence(tool, name, [withAccount('studio', plan(tool, { limitsState: 'renew' }))], now), `${name}'s sign-in on studio has run out; it renews itself the next time ${name} runs there.`)
  }
  assert.equal(u.planSentence('claude', 'Claude Code', [], now), 'No connected machine reports sign-ins.')
  assert.equal(u.planSentence('claude', 'Claude Code', [machine('old-box', { reads: false, answer: null })], now), 'Update reet on old-box to see which agents are signed in.')
  assert.equal(u.planSentence('claude', 'Claude Code', [machine('studio', { reads: false, terminalOff: true, answer: null })], now), "Terminal access is off on studio, so reet doesn't read its agents' sign-ins.")
  assert.equal(u.planSentence('codex', 'Codex', [machine('studio'), machine('laptop')], now), "reet can't read this agent's plan.")
  assert.equal(u.planSentence('cline', 'Cline', [withAccount('studio', plan('claude', {}))], now), "reet can't read this agent's plan.")
  assert.equal(u.planSentence('claude', 'Claude Code', [withAccount('studio', { tool: 'claude', state: 'none', limitsState: 'not_asked' }), withAccount('laptop', { tool: 'claude', state: 'none', limitsState: 'not_asked' })], now), 'No sign-in found on studio or laptop.')
  assert.equal(u.planSentence('codex', 'Codex', [withAccount('studio', { tool: 'codex', state: 'signed_in', method: 'api_key', limitsState: 'unsupported' })], now), 'Signed in with an API key on studio: there is no plan allowance to read.')
  assert.equal(u.planSentence('opencode', 'OpenCode', [withAccount('studio', plan('opencode', { plan: undefined, limitsState: 'unsupported' }))], now), 'Signed in on studio, but the account has no plan allowance to read.')
  assert.equal(u.planSentence('claude', 'Claude Code', [withAccount('studio', plan('claude', { limitsState: 'failed' }))], now), 'Claude Code\'s provider could not be reached from studio just now.')
  assert.equal(u.planSentence('antigravity', 'Google Antigravity (AGY)', [withAccount('studio', plan('antigravity', { limitsState: 'rate_limited' }))], now), "Google Antigravity (AGY)'s provider asked reet to slow down.")
  assert.equal(u.planSentence('claude', 'Claude Code', [withAccount('studio', { tool: 'claude', state: 'unreadable', limitsState: 'not_asked' })], now), "reet can't read Claude Code's sign-in on studio.")
  assert.equal(u.planSentence('claude', 'Claude Code', [withAccount('studio', plan('claude', { limitsState: 'not_asked' }))], now), 'studio has not read the plan yet. It reads it the next time it is asked.')
  // The machine's own answer says why it has nothing newer.
  assert.equal(u.planSentence('claude', 'Claude Code', [machine('studio', { answer: { state: 'offline', sentence: 'That machine is not connected.', planLimits: true, checkedAt: null, accounts: [] } })], now), 'studio: That machine is not connected.')
  assert.equal(u.planSentence('claude', 'Claude Code', [machine('studio', { answer: null, error: true })], now), "reet couldn't ask studio for its sign-ins just now.")
  // A sign-in to renew is said before a machine that simply has no sign-in.
  assert.equal(u.planSentence('claude', 'Claude Code', [withAccount('laptop', { tool: 'claude', state: 'none', limitsState: 'not_asked' }), withAccount('studio', plan('claude', { limitsState: 'renew' }))], now), "Claude Code's sign-in on studio has run out; it renews itself the next time Claude Code runs there.")
})

test('figures kept from a read that failed carry the reason and their age', () => {
  const entry = limitsState => ({ key: 'k', tool: 'opencode', host: 'studio', stale: limitsState !== 'read', plan: {}, account: { tool: 'opencode', state: 'signed_in', method: 'subscription', limitsState, limitsAt: now - 12 * minute, limits: [{ kind: 'month', usedPercent: 40 }] } })
  assert.equal(u.planNote(entry('read'), 'OpenCode', now), '')
  assert.equal(u.planNote(entry('rate_limited'), 'OpenCode', now), "OpenCode's provider asked reet to slow down. Showing the figures read 12 min ago.")
  assert.equal(u.planNote(entry('renew'), 'OpenCode', now), "OpenCode's sign-in on studio has run out; it renews itself the next time OpenCode runs there. Showing the figures read 12 min ago.")
})

test('the plans to draw for an agent come from every machine, one line per account', () => {
  const read = (host, limitsAt, usedPercent) => ({ host, reads: true, terminalOff: false, answer: { state: 'read', sentence: '', planLimits: true, checkedAt: now, accounts: [{ tool: 'claude', state: 'signed_in', method: 'subscription', account: 'sam@example.test', plan: 'max', limitsState: 'read', limitsAt, limits: [{ kind: 'session', usedPercent, resetsAt: now + 2 * hour + 10 * minute }] }] } })
  const plans = u.agentPlans('claude', [read('laptop', now - hour, 50), read('studio', now - minute, 19)], now)
  assert.equal(plans.length, 1)
  assert.equal(plans[0].host, 'studio')
  assert.deepEqual(u.planLines(plans[0], now).map(line => line.words), ['Session 81% left · resets in 2 h 10 min'])
  assert.deepEqual(u.agentPlans('codex', [read('studio', now, 19)], now), [])
  // Any agent with windows is drawn, scoped windows and month windows included.
  const copilot = { host: 'studio', reads: true, terminalOff: false, answer: { state: 'read', sentence: '', planLimits: true, checkedAt: now, accounts: [{ tool: 'copilot', state: 'signed_in', method: 'subscription', account: 'sam', plan: 'pro', limitsState: 'read', limitsAt: now, limits: [{ kind: 'month', label: 'Premium', usedPercent: 30 }, { kind: 'month', label: 'Chat', usedPercent: 0 }, { kind: 'day', usedPercent: 90 }] }] } }
  const drawn = u.agentPlans('copilot', [copilot], now)
  assert.equal(drawn.length, 1)
  assert.deepEqual(u.planLines(drawn[0], now).map(line => line.words), ['Premium this month 70% left', 'Chat this month 100% left', 'Day 10% left'])
})

test('a session row says how much context is left, and where a session cannot be opened', () => {
  assert.equal(u.contextLeftText({ contextUsed: 90_000, contextSize: 200_000 }), '55% left')
  assert.equal(u.contextLeftText({ contextUsed: 0, contextSize: 0 }), '')
  assert.equal(u.sessionHref({ id: 'abc', archived: false }), '/sessions?session=abc')
  assert.equal(u.sessionHref({ id: 'abc', archived: true }), '')
  assert.equal(u.sessionTitle({ title: '', tool: 'codex' }, 'Codex'), 'Codex session')
  assert.equal(u.sessionTitle({ title: 'Fix the login', tool: 'codex' }, 'Codex'), 'Fix the login')
})

test('the period is remembered per account and read back safely', () => {
  assert.equal(u.periodKey(7), 'reet.usage.period.7')
  assert.equal(u.readPeriod({ getItem: () => 'week' }, 7), 'week')
  assert.equal(u.readPeriod({ getItem: () => 'year' }, 7), 'today')
  assert.equal(u.readPeriod({ getItem: () => { throw new Error('blocked') } }, 7), 'today')
  assert.equal(u.readPeriod(undefined, 7), 'today')
  let kept = ''
  u.keepPeriod({ setItem: (key, value) => { kept = `${key}=${value}` } }, 7, 'month')
  assert.equal(kept, 'reet.usage.period.7=month')
  assert.doesNotThrow(() => u.keepPeriod({ setItem: () => { throw new Error('full') } }, 7, 'month'))
})

test('the period before ends this time last week and starts at a local midnight', () => {
  const week = u.periodBefore('week', 'UTC', now)
  assert.deepEqual(week, { from: Date.UTC(2026, 10, 5), to: now - 7 * day })
  assert.deepEqual(u.periodBefore('month', 'UTC', now), { from: Date.UTC(2026, 8, 20), to: now - 30 * day })
  // London's clocks went back on 25 October 2026, between the two weeks.
  const at = Date.UTC(2026, 9, 28, 12, 0, 0, 7)
  assert.deepEqual(u.periodBefore('week', 'Europe/London', at), { from: Date.UTC(2026, 9, 14, 23), to: at - 7 * day })
  // 00:30 the day after they went forward: seven days of hours ago is still the evening before, and the period before
  // still starts seven dates before this one does.
  const late = Date.UTC(2026, 2, 29, 23, 30)
  assert.deepEqual(u.periodBefore('week', 'Europe/London', late), { from: Date.UTC(2026, 2, 17), to: late - 7 * day })
  // 23:30 on the day they went back: that many hours ago is already inside this week, so the earlier one ends where this
  // one starts and the two never share a report.
  const autumn = Date.UTC(2026, 9, 25, 23, 30)
  assert.deepEqual(u.periodBefore('week', 'Europe/London', autumn), { from: Date.UTC(2026, 9, 11, 23), to: Date.UTC(2026, 9, 18, 23) })
  assert.equal(u.periodRange('week', 'Europe/London', autumn).from, Date.UTC(2026, 9, 18, 23))
  const loose = u.periodBefore('week', 'Not/AZone', now)
  assert.ok(loose.to === now - 7 * day && loose.from < loose.to && loose.to - loose.from <= 7 * day + hour)
  assert.equal(u.periodBefore('today', 'UTC', now), null)
  assert.equal(u.periodBefore('quarter', 'UTC', now), null)
})

test('90 days is a period: 90 local days, kept, and within what the controller accepts', () => {
  const range = u.periodRange('quarter', 'UTC', now)
  assert.deepEqual(range, { from: Date.UTC(2026, 7, 21), to: Date.UTC(2026, 10, 19) })
  assert.equal(u.readPeriod({ getItem: () => 'quarter' }, 7), 'quarter')
  assert.equal(u.PERIODS.at(-1).label, '90 days')
})

const used = (input, over = {}) => ({ tool: 'claude', name: 'Claude Code', reports: 'chat', input, output: 0, cached: 0, sessions: 4, factoryStages: 0, ...over })
const report = (agents, over = {}) => ({ from: now - 7 * day, to: now, since: 1, agents, gaffer: [], sessions: [], more: false, ...over })

test('the change from the period before is said only when there is a whole period to compare with', () => {
  const changed = (a, b, period = 'week', over = {}) => u.changeWords(report([used(a)]), report([used(b)], over), period)
  assert.equal(changed(118, 100), 'up 18% on the 7 days before')
  assert.equal(changed(82, 100), 'down 18% on the 7 days before')
  assert.equal(changed(0, 100), 'down 100% on the 7 days before')
  assert.equal(changed(100, 100), 'the same as the 7 days before')
  assert.equal(changed(1001, 1000), 'the same as the 7 days before')
  assert.equal(changed(118, 100, 'month'), 'up 18% on the 30 days before')
  assert.equal(u.changeWords(report([used(100, { output: 18 })]), report([used(60, { output: 40 })]), 'week'), 'up 18% on the 7 days before')
  assert.equal(u.changeWords(report([used(5)]), null, 'week'), '')
  assert.equal(changed(5, 0), '')
  // reet started recording part way through the earlier period, or has recorded nothing.
  assert.equal(changed(118, 100, 'week', { since: now - 6 * day }), '')
  assert.equal(changed(118, 100, 'week', { since: 0 }), '')
  assert.equal(changed(118, 100, 'today'), '')
  assert.equal(changed(118, 100, 'quarter'), '')
})

const planEntry = (tool, limits, over = {}) => ({ key: tool, tool, host: 'studio', stale: false, plan: {}, account: { tool, state: 'signed_in', limitsState: 'read', limitsAt: now, limits }, ...over })

test('low plans are listed least left first, each once, and never from a stale reading or an expired window', () => {
  const week = used => ({ kind: 'week', usedPercent: used, resetsAt: now + day })
  const claude = planEntry('claude', [{ kind: 'session', usedPercent: 88 }, week(90)], { key: 'claude:sam' })
  claude.account.account = 'sam@example.test'
  const rows = [
    { tool: 'claude', name: 'Claude Code', entries: [claude] },
    { tool: 'copilot', name: 'GitHub Copilot', entries: [planEntry('copilot', [{ kind: 'month', label: 'Completions', usedPercent: 95 }])] },
    { tool: 'codex', name: 'Codex', entries: [planEntry('codex', [week(99)], { stale: true }), planEntry('codex', [{ kind: 'week', usedPercent: 99, resetsAt: now - 1 }]), planEntry('codex', [week(50)])] },
  ]
  assert.deepEqual(u.lowPlans(rows, now), [
    // With no account named, the machine says whose plan it is.
    { key: 'copilot', name: 'GitHub Copilot', words: "5% of this month's allowance left for completions", left: 5, detail: 'on studio' },
    { key: 'claude:sam', name: 'Claude Code', words: '10% of the week left', left: 10, detail: 'sam@example.test · resets in 1 day' },
  ])
  assert.deepEqual(u.lowPlans([], now), [])
})

test('two accounts of one agent on one machine are two low plans that can be told apart', () => {
  const account = accountKey => ({ tool: 'claude', state: 'signed_in', method: 'subscription', account: 'Sam', accountKey, limitsState: 'read', limitsAt: now, limits: [{ kind: 'week', usedPercent: 95 }] })
  const read = [{ host: 'studio', reads: true, terminalOff: false, answer: { state: 'read', sentence: '', planLimits: true, checkedAt: now, accounts: [account('one'), account('two')] } }]
  const low = u.lowPlans([{ tool: 'claude', name: 'Claude Code', entries: u.agentPlans('claude', read, now) }], now)
  assert.equal(low.length, 2)
  assert.equal(new Set(low.map(plan => plan.key)).size, 2)
})

test('a low plan reads as an allowance, never as time, for every window and label a machine sends', () => {
  const said = (kind, label) => u.lowPlans([{ tool: 't', name: 'T', entries: [planEntry('t', [{ kind, label, usedPercent: 90 }])] }], now)[0].words
  assert.deepEqual(['session', 'day', 'week', 'month'].map(kind => said(kind)), [
    "10% of this session's allowance left", "10% of today's allowance left", '10% of the week left', "10% of this month's allowance left",
  ])
  // Claude Code's models, Codex's by slug, Antigravity's and Copilot's shares: a name keeps its capital, a plain word loses it.
  assert.equal(said('week', 'Opus'), "10% of this week's allowance left for Opus")
  assert.equal(said('day', 'gpt-5.3-codex-spark'), "10% of today's allowance left for gpt-5.3-codex-spark")
  assert.equal(said('session', 'Gemini'), "10% of this session's allowance left for Gemini")
  assert.equal(said('session', 'Other models'), "10% of this session's allowance left for other models")
  assert.equal(said('month', 'Premium'), "10% of this month's allowance left for premium requests")
  assert.equal(said('month', 'Chat'), "10% of this month's allowance left for chat")
  // Ollama Cloud's credits are the allowance itself.
  assert.equal(said('month', 'Included credits'), "10% of this month's included credits left")
  // A window this page does not know yet.
  assert.equal(said('year'), '10% of the allowance left')
})

test('where it went: agents that used something, largest first, with the figures the page shows', () => {
  const rows = u.usageRows(report([
    used(100, { tool: 'codex', name: 'Codex' }),
    used(250, { output: 50, factoryStages: 3, thought: 7, costs: [{ currency: 'USD', micros: 2_000_000 }] }),
    used(0, { tool: 'copilot', name: 'GitHub Copilot', reports: 'terminal_only', sessions: 0 }),
    used(0, { tool: 'opencode', name: 'OpenCode', sessions: 0 }),
    used(0, { tool: 'old', name: 'Old Agent', reports: 'retired', sessions: 1, costs: [{ currency: 'USD', micros: 5_000 }] }),
  ]), 'agent')
  assert.deepEqual(rows.map(r => r.key), ['claude', 'codex', 'old'])
  assert.deepEqual(rows[0], { key: 'claude', name: 'Claude Code', tokens: 300, share: 0.75, count: 4, detail: '3 Factory stages · Input 250 · Output 50 · Reasoning 7', cost: 'US$2.00', micros: 2_000_000 })
  assert.equal(rows.reduce((sum, r) => sum + r.share, 0), 1)
  assert.deepEqual([rows[1].cost, rows[1].micros], ['', null])
  assert.deepEqual([rows[2].count, rows[2].tokens, rows[2].share, rows[2].micros], [1, 0, 0, 5_000])
  assert.deepEqual(u.usageRows(report([]), 'agent'), [])
  assert.equal(u.usageRows(report([used(0)]), 'agent')[0].share, 0)
})

test('where it went: models, machines and projects count reports, and two currencies turn cost sorting off', async () => {
  const group = (key, name, input, over = {}) => ({ key, name, input, output: 0, cached: 0, turns: 4, ...over })
  const answer = report([], { by: 'model', groups: [
    group('', 'No model', 100),
    group('claude-opus-4-1', 'claude-opus-4-1', 300, { cached: 9, costs: [{ currency: 'GBP', micros: 500_000 }, { currency: 'USD', micros: 1_250_000 }] }),
    group('m', 'made-up', 0, { turns: 1, thought: 300, costs: [{ currency: 'USD', micros: 1 }] }),
  ] })
  const rows = u.usageRows(answer, 'model')
  assert.deepEqual(rows.map(r => r.key), ['claude-opus-4-1', '', 'm'])
  assert.equal(rows[1].name, 'No model')
  assert.equal(rows[0].name, (await import(models)).modelLabel('claude-opus-4-1'))
  assert.deepEqual([rows[0].count, rows[0].detail, rows[0].cost], [4, 'Input 300 · Output 0 · Cached (read and written) 9', '£0.50 and US$1.25'])
  assert.deepEqual([rows[2].count, rows[2].detail], [1, 'Input 0 · Output 0 · Reasoning 300'])
  assert.deepEqual(rows.map(r => r.micros), [null, null, null])
  assert.equal(u.usageRows(report([], { by: 'machine', groups: [group('a', 'studio', 1, { costs: [{ currency: 'USD', micros: 3 }] })] }), 'machine')[0].micros, 3)
  // An answer for another grouping, or none, has nothing to show under this one.
  assert.deepEqual(u.usageRows(answer, 'project'), [])
  assert.deepEqual(u.usageRows(report([]), 'machine'), [])
})

test('a chosen row lists the sessions whose latest agent, model, machine or project it is', () => {
  const sessions = [{ id: '1', tool: 'claude', model: 'm', agentId: 'a1', projectId: 'p' }, { id: '2', tool: 'codex', model: '', agentId: 'a2', projectId: null }]
  const ids = (by, key) => u.sessionsOf(sessions, by, key).map(s => s.id)
  assert.deepEqual(ids('agent', 'codex'), ['2'])
  assert.deepEqual(ids('model', 'm'), ['1'])
  assert.deepEqual(ids('model', ''), ['2'])
  assert.deepEqual(ids('machine', 'a1'), ['1'])
  assert.deepEqual(ids('project', ''), ['2'])
  assert.deepEqual(ids('project', 'gone'), [])
})

test('the period as figures: tokens, sessions, reasoning and each currency on its own', () => {
  const agents = [used(900, { output: 99, thought: 40, costs: [{ currency: 'USD', micros: 1_000_000 }] }), used(0, { sessions: 1, costs: [{ currency: 'GBP', micros: 500_000 }, { currency: 'USD', micros: 250_000 }] })]
  assert.deepEqual(u.totalsOf(report(agents)), { tokens: 999, sessions: 5, thought: 40, cost: '£0.50 and US$1.25' })
  // The controller's own count, where it gives one, has a session whose agent changed once.
  assert.equal(u.totalsOf(report(agents, { sessionCount: 4 })).sessions, 4)
  assert.deepEqual(u.totalsOf(report([])), { tokens: 0, sessions: 0, thought: 0, cost: '' })
})

test('sorting puts a row with nothing to sort by last, whichever way round, and leaves equal rows as they came', () => {
  const rows = [{ id: 'a', cost: 5 }, { id: 'b', cost: null }, { id: 'c', cost: 9 }, { id: 'd', cost: 5 }, { id: 'e', cost: 0 }]
  const ids = (list) => list.map(row => row.id).join('')
  assert.equal(ids(u.sortRows(rows, row => row.cost, true)), 'cadeb')
  assert.equal(ids(u.sortRows(rows, row => row.cost, false)), 'eadcb')
  assert.equal(ids(rows), 'abcde')
  const names = [{ id: 'Beta 10' }, { id: '' }, { id: 'alpha' }, { id: 'Beta 9' }]
  assert.deepEqual(u.sortRows(names, row => row.id, false).map(row => row.id), ['alpha', 'Beta 9', 'Beta 10', ''])
  assert.deepEqual(u.sortRows(names, row => row.id, true).map(row => row.id), ['Beta 10', 'Beta 9', 'alpha', ''])
})

test('agents with nothing to show for one reason share a line, in the order they came', () => {
  assert.deepEqual(u.sameWhy([
    { tool: 'codex', name: 'Codex', why: 'No sign-in found on studio.' },
    { tool: 'claude', name: 'Claude Code', why: "Claude Code's provider asked reet to slow down." },
    { tool: 'cline', name: 'Cline', why: 'No sign-in found on studio.' },
    { tool: 'ollama', name: 'Ollama Cloud', why: 'No sign-in found on studio.' },
  ]), [
    { tools: 'codex cline ollama', names: 'Codex, Cline and Ollama Cloud', why: 'No sign-in found on studio.' },
    // A sentence that names its agent needs no name before it.
    { tools: 'claude', names: '', why: "Claude Code's provider asked reet to slow down." },
  ])
  // The one sentence that speaks of "this agent" speaks of them all once it stands for several.
  const unread = tool => ({ tool, name: tool, why: u.planSentence(tool, tool, [{ host: 'studio', reads: true, terminalOff: false, answer: { state: 'read', accounts: [] } }], now) })
  assert.equal(u.sameWhy([unread('a')])[0].why, "reet can't read this agent's plan.")
  assert.equal(u.sameWhy([unread('a'), unread('b')])[0].why, "reet can't read these agents' plans.")
  assert.deepEqual(u.sameWhy([]), [])
})

test('the dates a period covers, in the person’s zone and order, with since when reet has counted when that is later', () => {
  const day = 24 * 60 * 60_000, from = Date.UTC(2026, 10, 12, 5), to = from + 7 * day
  assert.equal(u.coversLine({ from, to }, 'America/New_York', 'dmy'), '12 Nov to 18 Nov · America/New_York')
  assert.equal(u.coversLine({ from, to: from + day }, 'America/New_York', 'mdy'), 'Nov 12 · America/New_York')
  assert.equal(u.coversLine({ from, to, since: from + 2 * day }, 'America/New_York', 'dmy'), '12 Nov to 18 Nov · America/New_York · counted since 14 Nov')
  assert.equal(u.coversLine({ from, to, since: from - day }, 'America/New_York', 'dmy'), '12 Nov to 18 Nov · America/New_York')
})

test('a share of the whole is a whole percentage, and never 0% for something', () => {
  assert.deepEqual([0, 0.0004, 0.005, 0.054, 0.75, 1].map(u.shareText), ['0%', 'under 1%', '1%', '5%', '75%', '100%'])
})

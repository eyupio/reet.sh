import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const source = readFileSync(new URL('./agentAccounts.ts', import.meta.url), 'utf8')
const compiled = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const a = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`)

const now = Date.UTC(2026, 10, 14, 9, 0, 0)
const minute = 60_000, hour = 60 * minute, day = 24 * hour
const signedIn = (over = {}) => ({ tool: 'claude', state: 'signed_in', method: 'subscription', account: 'person@example.com', plan: 'max', limitsState: 'not_asked', ...over })
const limits = [{ kind: 'session', usedPercent: 19, resetsAt: now + 2 * hour + 10 * minute }, { kind: 'week', usedPercent: 60, resetsAt: now + 3 * day }, { kind: 'week', label: 'Opus', usedPercent: 92 }]

test('a plan in one line names the window with the least left, and says nothing without figures', () => {
  const read = a.planLeft(signedIn({ limitsState: 'read', limits, limitsAt: now }), now)
  // The tightest window is the one that stops the agent first.
  const tightest = a.limitLines(signedIn({ limits }), now).reduce((x, y) => y.left < x.left ? y : x)
  assert.equal(read.left, tightest.left)
  assert.equal(read.label, `Plan ${tightest.left}% left (${tightest.name.toLowerCase()})`)
  assert.equal(read.low, tightest.low)
  assert.ok(read.summary.startsWith('Session 81% left · Week 40% left'))
  assert.ok(read.detail.startsWith('Session 81% left, resets in 2 h 10 min. Week 40% left, resets in 3 days.'))
  assert.ok(!read.detail.includes('Read '))
  // One window needs no name beside it.
  assert.equal(a.planLeft(signedIn({ limitsState: 'read', limits: [limits[0]] }), now).label, 'Plan 81% left')
  // Figures kept from an earlier read say how old they are.
  assert.ok(a.planLeft(signedIn({ limitsState: 'failed', limits, limitsAt: now - 3 * hour }), now).detail.endsWith('Read 3 h ago.'))
  // No figures, no line: a plan not read yet, an API key, no sign-in, or an agent the machine said nothing about.
  assert.equal(a.planLeft(signedIn(), now), null)
  assert.equal(a.planLeft(signedIn({ method: 'api_key', limitsState: 'unsupported' }), now), null)
  assert.equal(a.planLeft({ tool: 'codex', state: 'none', limitsState: 'not_asked' }, now), null)
  assert.equal(a.planLeft(undefined, now), null)
})

test('plans across machines list each account once, from the machine that read it last', () => {
  const read = (over = {}) => signedIn({ limitsState: 'read', limits, limitsAt: now, ...over })
  const entries = a.planEntries([
    { host: 'studio', answer: { accounts: [read({ limitsAt: now - hour }), { tool: 'codex', state: 'signed_in', method: 'api_key', limitsState: 'unsupported' }] } },
    { host: 'laptop', answer: { accounts: [read(), read({ tool: 'codex', account: '', limitsState: 'failed', limits: [limits[0]] })] } },
    { host: 'offline', answer: null },
  ], now)
  // The same Claude account on two machines is one allowance; a Codex key has no plan; an unnamed account is its machine's.
  assert.deepEqual(entries.map(e => [e.key, e.host, e.stale]), [['claude:person@example.com', 'laptop', false], ['codex@laptop', 'laptop', true]])
  assert.equal(entries[0].plan.left, a.planLeft(read(), now).left)
  assert.deepEqual(a.planEntries([], now), [])
})

test('identified accounts prefer a current reading and never treat a passed reset as live', () => {
  const first = signedIn({ accountKey: 'one', limitsState: 'read', limitsAt: now - minute, limits })
  const offline = { host: 'offline', answer: { state: 'offline', sentence: 'Machine offline', accounts: [{ ...first, limitsAt: now }] } }
  const live = { host: 'studio', answer: { state: 'read', accounts: [first] } }
  const other = { host: 'laptop', answer: { state: 'read', accounts: [{ ...first, accountKey: 'two' }] } }
  assert.deepEqual(a.planEntries([offline, live, other], now).map(row => [row.host, row.stale]), [['studio', false], ['laptop', false]])
  const [cached] = a.planEntries([offline], now)
  assert.equal(cached.stale, true)
  assert.equal(cached.sourceNote, 'Machine offline')

  const expired = { ...first, limits: [{ kind: 'session', usedPercent: 99, resetsAt: now }] }
  const atReset = { ...live, answer: { state: 'read', accounts: [expired] } }
  assert.equal(a.planEntries([atReset], now)[0].stale, true)
  assert.equal(a.planLeft(expired, now).low, false)
  assert.equal(a.planLeft({ ...expired, limits: [...expired.limits, limits[1]] }, now).left, 40)
})

test('a legacy reading joins one identified account but not ambiguous workspaces', () => {
  const read = over => signedIn({ limitsState: 'read', limits, limitsAt: now, ...over })
  const legacy = { host: 'old', answer: { state: 'read', accounts: [read({ limitsAt: now - minute })] } }
  const keyed = { host: 'new', answer: { state: 'read', accounts: [read({ accountKey: 'one' })] } }
  assert.deepEqual(a.planEntries([legacy, keyed], now).map(row => [row.key, row.host]), [['claude:one', 'new']])

  const otherWorkspace = { host: 'work', answer: { state: 'read', accounts: [read({ accountKey: 'two' })] } }
  assert.deepEqual(a.planEntries([legacy, keyed, otherWorkspace], now).map(row => row.key), ['claude:person@example.com', 'claude:one', 'claude:two'])
})

test('the sign-in line says who is signed in and on which plan', () => {
  assert.equal(a.signInLine(signedIn()), 'Signed in as person@example.com · Max plan')
  assert.equal(a.signInLine(signedIn({ plan: '' })), 'Signed in as person@example.com')
  assert.equal(a.signInLine(signedIn({ account: '' })), 'Signed in · Max plan')
  assert.equal(a.signInLine(signedIn({ account: '', plan: '' })), 'Signed in')
  assert.equal(a.signInLine(signedIn({ method: 'api_key', account: '', plan: '', limitsState: 'unsupported' })), 'Signed in with an API key')
})

test('what was not found, and what could not be read, are said as that and no more', () => {
  assert.equal(a.signInLine({ tool: 'codex', state: 'none', limitsState: 'not_asked' }), 'No sign-in found on this machine')
  assert.equal(a.signInLine({ tool: 'claude', state: 'unreadable', limitsState: 'not_asked' }), "reet can't read this agent's sign-in on this machine")
  // An agent the machine said nothing about gets no line at all.
  assert.equal(a.signInLine(undefined), '')
  assert.equal(a.accountFor({ accounts: [signedIn()] }, 'codex'), undefined)
  assert.equal(a.accountFor({ accounts: [signedIn()] }, 'claude').account, 'person@example.com')
  assert.equal(a.accountFor(null, 'claude'), undefined)
})

test('limits read as what is left, plan-wide windows first, with the reset', () => {
  const lines = a.limitLines(signedIn({ limitsState: 'read', limits, limitsAt: now }), now)
  assert.deepEqual(lines, [
    { key: 'session#0', name: 'Session', left: 81, low: false, text: 'Session 81% left', resets: 'resets in 2 h 10 min' },
    { key: 'week#1', name: 'Week', left: 40, low: false, text: 'Week 40% left', resets: 'resets in 3 days' },
    { key: 'week:Opus#2', name: 'Opus this week', left: 8, low: true, text: 'Opus this week 8% left', resets: '' },
  ])
  assert.deepEqual(a.limitLines(signedIn(), now), [])
  assert.deepEqual(a.limitLines(undefined, now), [])
})

test('a window is low at 15% left and under, and its bounds are held', () => {
  const low = left => a.limitLines(signedIn({ limitsState: 'read', limitsAt: now, limits: [{ kind: 'day', usedPercent: 100 - left }] }), now)[0]
  assert.equal(low(15).low, true)
  assert.equal(low(16).low, false)
  assert.equal(low(0).text, 'Day 0% left')
  const odd = a.limitLines(signedIn({ limitsState: 'read', limitsAt: now, limits: [{ kind: 'month', usedPercent: 140 }, { kind: 'month', usedPercent: -3 }] }), now)
  assert.deepEqual(odd.map(line => line.left), [0, 100])
  assert.equal(odd[0].name, 'Month')
  // Two windows of the same kind (Codex's, when neither says its length) still get a key each, so a keyed each renders.
  assert.equal(new Set(odd.map(line => line.key)).size, 2)
})

test('a reset is worded by how far off it is', () => {
  assert.equal(a.resetsIn(now + 40 * 1000, now), 'resets in under a minute')
  assert.equal(a.resetsIn(now + 5 * minute, now), 'resets in 5 min')
  assert.equal(a.resetsIn(now + hour, now), 'resets in 1 h')
  // Rounded to the minute before it is split, so a window a few seconds short of a whole hour never reads 60 min.
  assert.equal(a.resetsIn(now + 3 * hour - 20 * 1000, now), 'resets in 3 h')
  assert.equal(a.resetsIn(now + hour - 20 * 1000, now), 'resets in 1 h')
  assert.equal(a.resetsIn(now + 26 * hour, now), 'resets in 1 day 2 h')
  assert.equal(a.resetsIn(now + 2 * day, now), 'resets in 2 days')
  // Rounded to the hour before it is split into days, so there is never a day of 24 h, nor a day fewer than the hours make.
  assert.equal(a.resetsIn(now + 48 * hour - 5 * minute, now), 'resets in 2 days')
  assert.equal(a.resetsIn(now + 3 * day - 5 * minute, now), 'resets in 3 days')
  assert.equal(a.resetsIn(now + day + 10 * minute, now), 'resets in 1 day')
  assert.equal(a.resetsIn(now + day - 20 * 1000, now), 'resets in 1 day')
  assert.equal(a.resetsIn(now + day - 5 * minute, now), 'resets in 23 h 55 min')
  assert.equal(a.resetsIn(now - minute, now), 'reset due')
  assert.equal(a.resetsIn(0, now), '')
  assert.equal(a.resetsIn(undefined, now), '')
})

test('why there are no new figures is said, with the age of the last ones', () => {
  const kept = { limits, limitsAt: now - 12 * minute }
  assert.equal(a.limitsNote(signedIn({ limitsState: 'read', ...kept }), 'Claude Code', now), '')
  assert.equal(a.limitsNote(signedIn(), 'Claude Code', now), '')
  assert.equal(a.limitsNote(signedIn({ limitsState: 'renew' }), 'Claude Code', now), "Claude Code's sign-in needs renewing before its limits can be read. Start Claude Code on this machine once.")
  assert.equal(a.limitsNote(signedIn({ limitsState: 'renew', ...kept }), 'Claude Code', now), "Claude Code's sign-in needs renewing before its limits can be read. Start Claude Code on this machine once. Showing the figures read 12 min ago.")
  assert.equal(a.limitsNote(signedIn({ limitsState: 'refused' }), 'Codex', now), "Codex's provider refused the sign-in when asked for its limits.")
  assert.equal(a.limitsNote(signedIn({ limitsState: 'rate_limited', ...kept }), 'Codex', now), "Codex's provider asked reet to slow down. Showing the figures read 12 min ago.")
  assert.equal(a.limitsNote(signedIn({ limitsState: 'failed' }), 'Codex', now), "This machine couldn't read Codex's limits just now.")
  assert.equal(a.limitsNote(signedIn({ method: 'api_key', limitsState: 'unsupported' }), 'Codex', now), 'An API key has no plan limits to read.')
  // A plan sign-in whose provider said there is no plan with limits on it (an OpenCode key without Go, no Copilot).
  assert.equal(a.limitsNote(signedIn({ tool: 'copilot', limitsState: 'unsupported' }), 'GitHub Copilot', now), "GitHub Copilot's provider says this account has no plan with limits for reet to read.")
  assert.equal(a.planLeft(signedIn({ tool: 'copilot', limitsState: 'unsupported' }), now), null)
})

test('windows kept for part of a plan are named by their scope and length', () => {
  const lines = a.limitLines(signedIn({ tool: 'copilot', limitsState: 'read', limitsAt: now, limits: [
    { kind: 'month', label: 'Premium', usedPercent: 60 }, { kind: 'month', label: 'Completions', usedPercent: 25 },
  ] }), now)
  assert.deepEqual(lines.map(line => [line.key, line.text]), [['month:Premium#0', 'Premium this month 40% left'], ['month:Completions#1', 'Completions this month 75% left']])
  const other = a.limitLines(signedIn({ tool: 'antigravity', limitsState: 'read', limitsAt: now, limits: [
    { kind: 'session', usedPercent: 25 }, { kind: 'session', label: 'Other models', usedPercent: 0 }, { kind: 'week', label: 'Other models', usedPercent: 100 },
  ] }), now)
  assert.deepEqual(other.map(line => line.text), ['Session 75% left', 'Other models this session 100% left', 'Other models this week 0% left'])
  // An OpenCode key has no account name: its plan is its machine's.
  const entries = a.planEntries([{ host: 'studio', answer: { accounts: [signedIn({ tool: 'opencode', account: '', plan: 'go', limitsState: 'read', limitsAt: now, limits: [{ kind: 'month', usedPercent: 3 }] })] } }], now)
  assert.deepEqual(entries.map(e => e.key), ['opencode@studio'])
  assert.equal(a.signInLine(entries[0].account), 'Signed in · Go plan')
})

test('the start hint speaks only when no sign-in was found', () => {
  assert.equal(a.startHint({ tool: 'codex', state: 'none', limitsState: 'not_asked' }, 'Codex', 'studio'), 'No Codex sign-in was found on studio. Sign in to Codex there first, or its first message may be refused.')
  assert.equal(a.startHint(signedIn(), 'Claude Code', 'studio'), '')
  assert.equal(a.startHint({ tool: 'claude', state: 'unreadable', limitsState: 'not_asked' }, 'Claude Code', 'studio'), '')
  assert.equal(a.startHint(undefined, 'Cline', 'studio'), '')
  const none = { tool: 'opencode', state: 'none', limitsState: 'not_asked' }
  assert.match(a.startHint(none, 'OpenCode', 'studio', 'opencode-go/deepseek-v4.1-flash'), /No OpenCode sign-in/)
  assert.equal(a.startHint(none, 'OpenCode', 'studio', 'ollama-cloud/deepseek-v4.1-flash:1214'), '')
})

test('the age of a read is short and plain', () => {
  assert.equal(a.readAgo(now - 20 * 1000, now), 'just now')
  assert.equal(a.readAgo(now - 3 * minute, now), '3 min ago')
  assert.equal(a.readAgo(now - 2 * hour, now), '2 h ago')
  assert.equal(a.readAgo(now - 3 * day, now), '3 days ago')
  assert.equal(a.readAgo(null, now), '')
})

// The Factory judges a stage's plan per model (planLeft in internal/gaffer/outcome_balance.go); a chat's chip says what it says.
// The cases below are that function's own (outcome_balance_test.go), so the two cannot drift apart unnoticed.
test('a chip for one model counts the windows the Factory counts for that model', () => {
  const read = (...windows) => signedIn({ limitsState: 'read', limitsAt: now, limits: windows })
  const left = (account, model) => a.planLeft(account, now, model).left
  const week = (usedPercent, label) => ({ kind: 'week', usedPercent, ...(label ? { label } : {}) })
  // A window for one model does not count against another model of the same agent.
  const claude = read(week(30), week(96, 'Opus'))
  assert.equal(left(claude, 'opus'), 4)
  assert.equal(left(claude, 'sonnet'), 70)
  // Asked about no model at all (the Home and Sessions chips), the tightest of every window is still the answer.
  assert.equal(a.planLeft(claude, now).left, 4)
  // An agent's default model names nothing: only plan-wide windows count, as for a Factory stage on the default.
  assert.equal(left(claude, ''), 70)
  // A plan with only labelled windows, none of them the model's, is judged by its tightest rather than read as no figures.
  const copilot = read({ kind: 'month', usedPercent: 95, label: 'Premium' }, { kind: 'month', usedPercent: 10, label: 'Chat' })
  assert.equal(left(copilot, 'made-up-large'), 5)
  // A plan-wide window still decides beside one for another model.
  assert.equal(left(read({ kind: 'month', usedPercent: 40 }, { kind: 'month', usedPercent: 99, label: 'Premium' }), 'made-up-large'), 60)
  // Other models counts only for a model no other labelled window names.
  const gemini = [{ kind: 'session', usedPercent: 10, label: 'Gemini' }, { kind: 'session', usedPercent: 95, label: 'Other models' }]
  assert.equal(left(read(...gemini), 'claude-sonnet-5'), 5)
  assert.equal(left(read(...gemini), 'gemini-3-pro'), 90)
  // A machine not yet updated sends its Gemini window unlabelled: nothing says it is Gemini's, so the tighter one decides.
  const older = [{ kind: 'session', usedPercent: 10 }, { kind: 'session', usedPercent: 95, label: 'Other models' }]
  assert.equal(left(read(...older), 'claude-sonnet-5'), 5)
  assert.equal(left(read(...older), 'gemini-3-pro'), 5)
  // The chip names the window it counted, and its summary says only the windows that count for the model.
  const sonnet = a.planLeft(claude, now, 'sonnet')
  assert.equal(sonnet.label, 'Plan 70% left (week)')
  assert.equal(sonnet.summary, 'Week 70% left')
  assert.equal(sonnet.low, false)
  assert.equal(a.planLeft(claude, now, 'opus').low, true)
  // A plan of one model: nothing is read as no figures just because the model is unknown to it.
  assert.equal(a.planLeft(null, now, 'opus'), null)
  // Entries carry the model on to the plan they draw.
  const entries = model => a.planEntries([{ host: 'studio', answer: { accounts: [claude] } }], now, model)
  assert.equal(entries('sonnet')[0].plan.left, 70)
  assert.equal(entries(undefined)[0].plan.left, 4)
})

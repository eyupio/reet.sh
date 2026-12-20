import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = path => ts.transpileModule(readFileSync(new URL(path, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const dataUrl = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const point = (code, from, url) => code.replace(new RegExp(`(['"])${from.replace(/[./]/g, c => `\\${c}`)}\\1`), JSON.stringify(url))
// The one rule imports the session model, the list model and the merged list: each is pointed at a compiled copy.
const attentionUrl = dataUrl(compile('../attention.ts'))
const homeUrl = dataUrl(point(point(compile('../home.ts'), './attention', attentionUrl), './time', dataUrl(compile('../time.ts'))))
const outcomeUrl = dataUrl(compile('../gafferOutcome.ts'))
const listUrl = dataUrl(point(compile('../factory/factoryList.ts'), '../gafferOutcome', outcomeUrl))
const waitingUrl = dataUrl(point(compile('./homeWaiting.ts'), '../factory/factoryList', listUrl))
let source = compile('./whatWaits.ts')
source = point(source, '../home', homeUrl)
source = point(source, '../factory/factoryList', listUrl)
source = point(source, './homeWaiting', waitingUrl)
source = point(source, './deskSessions', dataUrl(compile('./deskSessions.ts')))
source = point(source, '../factory/stops', dataUrl(point(compile('../factory/stops.ts'), '../time', dataUrl(compile('../time.ts')))))
const { whatWaits } = await import(dataUrl(source))

const NOW = 1_800_000_000_000
const MIN = 60_000
const session = (id, over = {}) => ({ id, agentId: 'a1', title: `Session ${id}`, state: 'running', createdAt: NOW - 60 * MIN, updatedAt: NOW - 5 * MIN, exitCode: null, ...over })
const waitingOn = (id, over = {}) => session(id, { attention: 'waiting', changedSinceSeen: true, ...over })
const goalRow = (conversationId, over = {}, goal = {}) => ({ goal: { conversationId, sessionId: '', state: 'active', note: '', updatedAt: NOW - 10 * MIN, ...goal }, available: true, attention: true, reason: 'Look at this.', ...over })
const outcome = (id, sessions, over = {}) => ({ id, revision: 1, objective: `Objective ${id}`, state: 'settled', note: '', agentId: 'a1', projectId: 'p', projectName: 'p', dir: '/d', tool: 'claude', providerId: '', maxReviews: 3, hours: 1, sessions, createdAt: 1, updatedAt: 1, ...over })
const piece = (key, over = {}) => ({ key, title: `Pipe ${key}`, prompt: '', state: 'following', note: '', updatedAt: NOW - 20 * MIN, stages: [{ kind: 'build', tool: 'claude', state: 'running' }], stage: 0, ...over })
const run = (sessions, outcomes, goals) => whatWaits(sessions, NOW, new Map(), [{ agentId: 'a1', host: 'studio' }], outcomes, goals)

test('a goal that names its session only in the goal is that session’s card’s second reason', () => {
  const { entries } = run([waitingOn('s1')], [], [goalRow('c1', {}, { sessionId: 's1' })])
  assert.deepEqual(entries.map(e => e.id), ['session:s1'])
  assert.ok(entries[0].card.reasons.includes('gaffer'))
})

test('a goal of an archived outcome’s pipeline is never a stray Gaffer entry', () => {
  const archived = outcome('o1', [piece('k', { conversationId: 'c1', sessionId: 's9' })], { archivedAt: NOW - MIN })
  const { entries } = run([], [archived], [goalRow('c1', { session: { id: 's9', agentId: 'a1', title: 'Old', state: 'running' } })])
  assert.deepEqual(entries, [])
})

test('the approval a pipeline’s session holds rides on its approval item', () => {
  const pendingPermission = { permissionId: 'perm1', title: 'Run a command', command: 'ls', path: '', truncated: false, queued: 0 }
  const record = outcome('o1', [piece('k', { conversationId: 'c1', sessionId: 's1' })])
  const { entries } = run([waitingOn('s1', { pendingPermission })], [record], [goalRow('c1', { session: { id: 's1', agentId: 'a1', title: 'Pipe', state: 'running' } }, { sessionId: 's1', waitingOnWorker: true })])
  assert.deepEqual(entries.map(e => e.id), ['o1.k'])
  assert.equal(entries[0].item.kind, 'approval')
  assert.equal(entries[0].approval?.permissionId, 'perm1')
})

const desk = (id, sessions, over = {}) => ({ id, name: `Front ${id}`, template: false, version: 1, sessions, ...over })
const runOn = (sessions, desks, outcomes = [], goals = []) => whatWaits(sessions, NOW, new Map(), [{ agentId: 'a1', host: 'studio' }], outcomes, goals, desks)

test('a desk session never waits, whatever it holds', () => {
  const pendingPermission = { permissionId: 'perm1', title: 'Run a command', command: 'ls', path: '', truncated: false, queued: 0 }
  const terminalQuestion = { fingerprint: 'f1', question: 'Overwrite config.yml?', options: [{ number: 1, label: 'Yes', selected: true }, { number: 2, label: 'No' }] }
  // Every desk session is left to the desk, an approval or a question included; only s4 is off a desk.
  const sessions = [waitingOn('s1', { pendingPermission, updatedAt: NOW - 9 * MIN, bellAt: NOW - 9 * MIN }), waitingOn('s2'), session('s3', { attention: 'finished', changedSinceSeen: true }), waitingOn('s4'), waitingOn('s5', { terminalQuestion, bellAt: NOW - 2 * MIN })]
  const { entries, cards } = runOn(sessions, [desk('d1', ['s1', 's2', 's3', 's5'])])
  assert.deepEqual(entries.map(e => e.id), ['session:s4'])
  assert.deepEqual(cards.map(c => c.sessionId), ['s4'])
})

test('a listing that marks a desk session keeps it out even with no desk list', () => {
  const { entries } = runOn([waitingOn('s1', { onDesk: true }), waitingOn('s2')], undefined)
  assert.deepEqual(entries.map(e => e.id), ['session:s2'])
})

test('a Gaffer goal on a desk session is not an entry either', () => {
  const { entries } = runOn([session('s1')], [desk('d1', ['s1'])], [], [goalRow('c1', { session: { id: 's1', agentId: 'a1', title: 'Desk work', state: 'running' } }, { sessionId: 's1' })])
  assert.deepEqual(entries, [])
})

test('a template desk hides nothing, and no desks read hides nothing', () => {
  const sessions = [waitingOn('s1'), waitingOn('s2')]
  assert.deepEqual(runOn(sessions, [desk('t', ['s1'], { template: true }), desk('d1', ['s2'])]).entries.map(e => e.id), ['session:s1'])
  assert.deepEqual(runOn(sessions, undefined).entries.map(e => e.id), ['session:s1', 'session:s2'])
})

test('a Factory pipeline’s session on a desk stays its Factory item', () => {
  const record = outcome('o1', [piece('k', { conversationId: 'c1', sessionId: 's1', state: 'ready_to_merge' })])
  const { entries } = runOn([waitingOn('s1')], [desk('d1', ['s1'])], [record], [])
  assert.deepEqual(entries.map(e => e.id), ['o1.k'])
})

const newSkill = (name, host = 'Elitebook', seenAt = NOW - 30 * MIN) => ({ name, copies: [{ agentId: `a-${host}`, host, folder: '~/.agents/skills', digest: 'd', seenAt }], digestsDiffer: false })

test('skills new on a machine are one entry that opens their review on the Skills page', () => {
  const { entries } = whatWaits([], NOW, new Map(), [], [], [], undefined, [newSkill('paseo-help', 'Elitebook', NOW - 40 * MIN), newSkill('cq')])
  assert.equal(entries.length, 1)
  assert.equal(entries[0].source, 'skills')
  assert.equal(entries[0].text, '2 new skills on Elitebook')
  assert.equal(entries[0].href, '/skills?review=new')
  assert.equal(entries[0].since, NOW - 40 * MIN)
})

test('the new-skills entry names one skill, or how many machines', () => {
  assert.equal(whatWaits([], NOW, new Map(), [], [], [], undefined, [newSkill('cq')]).entries[0].text, '1 new skill on Elitebook')
  const spread = [newSkill('cq', 'Elitebook'), newSkill('paseo-help', 'ThinkPad')]
  assert.equal(whatWaits([], NOW, new Map(), [], [], [], undefined, spread).entries[0].text, '2 new skills on 2 machines')
  assert.deepEqual(whatWaits([], NOW, new Map(), [], [], [], undefined, []).entries, [])
  assert.deepEqual(whatWaits([], NOW, new Map(), [], [], []).entries, [])
})

// A structured session whose last instruction to the worker has a receipt: only an unconfirmed, blocked or removed one
// needs the person, and then Home says which, what it rests on, and that nothing is sent again.
const receipt = (state, over = {}) => ({ id: 'd1', sessionId: 's1', queueId: 'q1', text: 'Raise the PR and fix its checks.', state, revision: 1, grantRevision: 1, createdAt: NOW - 12 * MIN, ...over })
const withReceipt = (state, over = {}) => goalRow('c1', { delivery: receipt(state), attention: state !== 'sent' && state !== 'queued', reason: '', session: { id: 's1', agentId: 'a1', title: 'Billing export', state: 'running' }, ...over }, { sessionId: 's1', state: 'active', pendingId: 'd1' })

test('an unconfirmed worker instruction is one Gaffer entry that says why, from the saved receipt', () => {
  const { entries } = run([session('s1')], [], [withReceipt('uncertain')])
  assert.deepEqual(entries.map(e => e.id), ['gaffer:c1'])
  assert.match(entries[0].goal.reason, /not confirmed/)
  assert.match(entries[0].goal.reason, /not be sent again/)
  assert.equal(entries[0].goal.chip, 'Unconfirmed')
  assert.equal(entries[0].goal.evidence, 'Evidence: the controller’s saved receipt, queued 12 min ago. The worker has not confirmed it.')
})

test('a blocked or removed instruction says it was not sent', () => {
  assert.match(run([session('s1')], [], [withReceipt('blocked')]).entries[0].goal.reason, /was not sent/)
  assert.match(run([session('s1')], [], [withReceipt('removed')]).entries[0].goal.reason, /removed before the worker took it/)
})

test('a queued or accepted instruction is not a stop, and accepted is not shown as done', () => {
  for (const state of ['queued', 'sent']) assert.deepEqual(run([session('s1')], [], [withReceipt(state)]).entries, [], state)
})

test('a reason the controller already gave is kept as it is', () => {
  const { entries } = run([session('s1')], [], [withReceipt('uncertain', { reason: 'The last instruction’s receipt is unavailable. Check the working conversation before continuing.' })])
  assert.equal(entries[0].goal.reason, 'The last instruction’s receipt is unavailable. Check the working conversation before continuing.')
  assert.equal(entries[0].goal.evidence, undefined)
})

test('a Factory stage at its usage limit is one item, whatever else names its session', () => {
  const stage = { kind: 'code', tool: 'opencode', state: 'running', nextUsageBackup: 'OpenCode (paid/backup)', nextUsageBackupState: 'available' }
  const record = outcome('o1', [piece('k', { conversationId: 'c1', sessionId: 's1', stages: [stage] })])
  const row = goalRow('c1', { workerUsageLimited: true, workerUsageLimitedAt: NOW - 7 * MIN, reason: 'The working model reached its usage or credit limit.', session: { id: 's1', agentId: 'a1', title: 'Pipe', state: 'running' } }, { sessionId: 's1', state: 'needs_user' })
  const sessions = [waitingOn('s1')]
  for (const desks of [undefined, [desk('d1', ['s1'])]]) {
    const { entries } = runOn(sessions, desks, [record], [row])
    assert.deepEqual(entries.map(e => e.id), ['o1.k'])
    assert.equal(entries[0].item.chip, 'Usage limit')
    assert.deepEqual(entries[0].item.need.choices.map(c => c.id), ['backup', 'replace-worker'])
  }
})

test('a project’s work waits for the person, oldest first, under its project', () => {
  const work = (id, createdAt) => ({ id, projectId: 'p1', projectName: 'billing', host: 'a1', machine: 'studio', dir: '/work/billing', vm: id, branch: `reet/vm-${id}`, patch: '', files: 2, names: ['a.go', 'b.go'], failure: '', createdAt })
  const { entries } = whatWaits([waitingOn('s1', { bellAt: NOW - 8 * MIN })], NOW, new Map(), [{ agentId: 'a1', host: 'studio' }], [], undefined, undefined, [], [work('late', NOW - MIN), work('early', NOW - 30 * MIN)])
  assert.deepEqual(entries.map(e => e.id), ['work:early', 'session:s1', 'work:late'])
  assert.equal(entries[0].source, 'work')
  assert.equal(entries[0].since, NOW - 30 * MIN)
  assert.equal(entries[0].work.branch, 'reet/vm-early')
})

test('a pipeline that failed on a machine that is not connected waits for that machine, with no retry', () => {
  const failed = piece('a', { state: 'failed', note: 'Not started: That machine is offline.', sessionId: '' })
  const at = state => whatWaits([], NOW, new Map(), [{ agentId: 'a1', host: 'studio', state }], [outcome('o1', [failed])], []).entries[0].item
  const away = at('disconnected')
  assert.equal(away.kind, 'unavailable')
  assert.equal(away.chip, 'Waiting for studio')
  assert.match(away.why, /^studio is not connected/)
  assert.equal(away.need, undefined)
  // Back, or never known to be away (a machine with no state), it is an ordinary failure to try again.
  assert.equal(at('connected').kind, 'failed')
  assert.equal(run([], [outcome('o1', [failed])], []).entries[0].item.kind, 'failed')
  // A pipeline whose microVM is ready starts there: only that VM being away holds it.
  const inVM = piece('b', { state: 'failed', sessionId: '', vm: { agentId: 'vm1', host: 'vm', state: 'ready' } })
  assert.equal(whatWaits([], NOW, new Map(), [{ agentId: 'a1', host: 'studio', state: 'disconnected' }], [outcome('o1', [inVM])], []).entries[0].item.kind, 'failed')
})

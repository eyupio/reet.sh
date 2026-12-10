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

test('a desk session waits only while it holds something to answer, once, at its pane on its desk', () => {
  const pendingPermission = { permissionId: 'perm1', title: 'Run a command', command: 'ls', path: '', truncated: false, queued: 0 }
  const terminalQuestion = { fingerprint: 'f1', question: 'Overwrite config.yml?', options: [{ number: 1, label: 'Yes', selected: true }, { number: 2, label: 'No' }] }
  // s2 only rang its bell and s3 finished: a desk recovers those itself, so neither is a reason to look.
  const sessions = [waitingOn('s1', { pendingPermission, updatedAt: NOW - 9 * MIN, bellAt: NOW - 9 * MIN }), waitingOn('s2'), session('s3', { attention: 'finished', changedSinceSeen: true }), waitingOn('s4'), waitingOn('s5', { terminalQuestion, bellAt: NOW - 2 * MIN })]
  const { entries, cards } = runOn(sessions, [desk('d1', ['s1', 's2', 's3', 's5'])])
  assert.deepEqual(entries.map(e => e.id), ['session:s1', 'session:s4', 'session:s5'])
  assert.deepEqual(cards.map(c => c.sessionId).sort(), ['s1', 's4', 's5'])
  const [s1, s4, s5] = entries.map(e => e.card)
  assert.equal(s1.href, '/desks/d1#s1')
  assert.equal(s5.href, '/desks/d1#s5')
  assert.match(s4.href, /^\/sessions\?/)
  assert.equal(s1.where, 'studio · Desk Front d1')
  assert.equal(s1.approval?.permissionId, 'perm1')
  // Looking does not clear what still waits for an answer.
  assert.equal(s1.markSeen, false)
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

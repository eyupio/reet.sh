import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

// Gaffer's stops, as the cards word them: a worker at its usage limit, and the receipt of its last instruction. Pure
// data in, sentences and choices out; what each claim rests on is checked here, the pages only draw it.
const compile = path => ts.transpileModule(readFileSync(new URL(path, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const dataUrl = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const point = (code, from, url) => code.replace(new RegExp(`(['"])${from.replace(/[./]/g, c => `\\${c}`)}\\1`), JSON.stringify(url))
const outcomeUrl = dataUrl(compile('../gafferOutcome.ts'))
const list = await import(dataUrl(point(compile('./factoryList.ts'), '../gafferOutcome', outcomeUrl)))
const stops = await import(dataUrl(point(compile('./stops.ts'), '../time', dataUrl(compile('../time.ts')))))
const outcome = await import(outcomeUrl)

const NOW = 1_800_000_000_000, MIN = 60_000
const stage = (over = {}) => ({ kind: 'code', tool: 'opencode', model: 'opencode/primary', state: 'running', ...over })
const piece = (over = {}, stageOver = {}) => ({ key: 'a', title: 'Export API', state: 'following', conversationId: 'c1', sessionId: 's1', sessionState: 'running', stage: 0, stages: [stage(stageOver), { kind: 'review', tool: 'claude', state: 'pending' }], updatedAt: NOW - 20 * MIN, note: '', ...over })
const limited = (over = {}, goal = {}) => ({ attention: true, workerUsageLimited: true, workerUsageLimitedAt: NOW - 7 * MIN, reason: 'The working model reached its usage or credit limit.', goal: { state: 'needs_user', note: '', updatedAt: NOW - 7 * MIN, ...goal }, ...over })
const decisionOf = (p, g) => outcome.waitingDecisions({ sessions: [p] }, new Map([['c1', g]]))[0]

test('a confirmed limit with a backup its machine lists offers that backup, and says what it knows', () => {
  const d = decisionOf(piece({}, { nextUsageBackup: 'OpenCode (paid/backup)', nextUsageBackupState: 'available' }), limited())
  assert.equal(d.kind, 'usage_limit')
  assert.deepEqual(d.need.choices.map(c => c.id), ['backup', 'replace-worker'])
  assert.equal(d.need.choices[0].primary, true)
  assert.match(d.need.why, /The backup is OpenCode \(paid\/backup\)\./)
  assert.deepEqual(d.need.evidence, { source: 'the worker’s own status report', at: NOW - 7 * MIN, backup: 'available' })
})

test('a backup the machine does not list is not offered or claimed, and nothing stands in for it', () => {
  const d = decisionOf(piece({}, { nextUsageBackup: 'Codex (gpt-backup)', nextUsageBackupState: 'unavailable' }), limited())
  assert.deepEqual(d.need.choices.map(c => c.id), ['replace-worker'])
  assert.equal(d.need.choices[0].primary, true)
  assert.doesNotMatch(d.need.why, /The backup is/)
  assert.match(d.need.why, /Codex \(gpt-backup\) is not set up on this stage’s machine/)
  assert.equal(d.need.evidence.backup, 'unavailable')
})

test('a backup that was not checked is named as saved, still left to the click to check, and marked not verified', () => {
  const d = decisionOf(piece({}, { nextUsageBackup: 'OpenCode (paid/backup)' }), limited())
  assert.deepEqual(d.need.choices.map(c => c.id), ['backup', 'replace-worker'])
  assert.doesNotMatch(d.need.why, /The backup is/)
  assert.match(d.need.why, /The saved backup is OpenCode \(paid\/backup\)/)
  assert.equal(d.need.evidence.backup, 'unverified')
})

test('no saved backup says so and offers only another model', () => {
  const d = decisionOf(piece(), limited())
  assert.deepEqual(d.need.choices.map(c => c.id), ['replace-worker'])
  assert.match(d.need.why, /No backup is saved for this stage/)
  assert.equal(d.need.evidence.backup, '')
})

test('a worker approval comes before a suggested recovery', () => {
  const d = decisionOf(piece({}, { nextUsageBackup: 'OpenCode (paid/backup)', nextUsageBackupState: 'available' }), limited({}, { waitingOnWorker: true }))
  assert.notEqual(d.kind, 'usage_limit')
  assert.deepEqual(d.need.choices.map(c => c.id), ['answer'])
  const record = { id: 'o1', objective: 'x', projectId: 'p', sessions: [piece()] }
  const [item] = list.factoryItems([record], new Map([['c1', limited({}, { waitingOnWorker: true })]]), new Set(['s1']))
  assert.equal(item.kind, 'approval')
})

test('the evidence line names its source and age, or says Not verified', () => {
  const at = NOW - 7 * MIN
  assert.equal(stops.evidenceLine({ source: 'the worker’s own status report', at, backup: '' }, NOW), 'Evidence: the worker’s own status report, 7 min ago.')
  assert.equal(stops.evidenceLine({ source: 'the worker’s own status report', at: 0, backup: '' }, NOW), 'Evidence: not verified, the report carries no time.')
  assert.equal(stops.evidenceLine({ source: 's', at, backup: 'available' }, NOW), 'Evidence: s, 7 min ago. The backup’s agent is set up on this stage’s machine.')
  assert.equal(stops.evidenceLine({ source: 's', at, backup: 'unverified' }, NOW), 'Evidence: s, 7 min ago. Backup availability not verified.')
  assert.equal(stops.evidenceLine({ source: 's', at, backup: 'unavailable' }, NOW), 'Evidence: s, 7 min ago. The backup’s agent is not set up on this stage’s machine.')
})

test('each receipt state keeps its own words, and an accepted one is never a finished one', () => {
  assert.equal(stops.deliveryLabel('queued'), 'Queued for next turn')
  assert.equal(stops.deliveryLabel('sent'), 'Accepted by the worker, not completed')
  assert.equal(stops.deliveryLabel('uncertain'), 'Delivery unconfirmed')
  assert.equal(stops.deliveryLabel('blocked'), 'Not sent: delivery blocked')
  for (const state of ['queued', 'sending', 'sent']) assert.equal(stops.deliveryStop({ state, createdAt: NOW - MIN }, NOW), null, state)
})

test('an unconfirmed receipt says the worker may not have it, that nothing resends, and what it rests on', () => {
  const stop = stops.deliveryStop({ state: 'uncertain', createdAt: NOW - 12 * MIN }, NOW)
  assert.match(stop.cause, /not confirmed/)
  assert.match(stop.cause, /not be sent again/)
  assert.match(stop.cause, /check the session/i)
  assert.equal(stop.evidence, 'Evidence: the controller’s saved receipt, queued 12 min ago. The worker has not confirmed it.')
  assert.doesNotMatch(stop.cause, /send it again|resend|retry/i)
})

test('a blocked or removed receipt says it was not sent', () => {
  const blocked = stops.deliveryStop({ state: 'blocked', createdAt: NOW - 3 * MIN }, NOW)
  assert.match(blocked.cause, /was not sent/)
  assert.equal(blocked.evidence, 'Evidence: the controller’s saved receipt, queued 3 min ago. Not sent.')
  assert.match(stops.deliveryStop({ state: 'removed', createdAt: 0 }, NOW).cause, /removed before the worker took it/)
  assert.equal(stops.deliveryStop({ state: 'removed', createdAt: 0 }, NOW).evidence, 'Evidence: the controller’s saved receipt, time not recorded. Not sent.')
})

test('a list chip is short enough for its column', () => {
  assert.equal(stops.deliveryChip('uncertain'), 'Unconfirmed')
  assert.equal(stops.deliveryChip('blocked'), 'Not sent')
  assert.equal(stops.deliveryChip('removed'), 'Not sent')
})

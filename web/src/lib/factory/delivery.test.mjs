import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const source = readFileSync(new URL('./delivery.ts', import.meta.url), 'utf8')
const compiled = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const d = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`)

const COMMIT = '9f2c1ab0d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8'
const criterion = (id, status) => ({ id, text: id, status })
const review = (statuses, extra = {}) => ({ title: 'Export API', commit: COMMIT, commitState: 'verified', next: 'ready_to_merge', criteria: statuses.map((s, n) => criterion(`c${n + 1}`, s)), ...extra })

test('the statuses are sent exactly as shown, by criterion', () => {
  assert.deepEqual(d.statusMap(review(['passed', 'needs_work', 'unverified'])), { c1: 'passed', c2: 'needs_work', c3: 'unverified' })
  assert.deepEqual(d.statusCount(review(['passed', 'needs_work', 'unverified', 'unverified'])), { passed: 1, needsWork: 1, unverified: 2, notPassed: 3, total: 4 })
  assert.equal(d.summaryLine(d.statusCount(review(['passed', 'needs_work', 'unverified']))), '1 of 3 criteria passed · 1 needs work · 1 unverified')
  assert.equal(d.summaryLine(d.statusCount(review(['passed']))), '1 of 1 criterion passed')
  assert.equal(d.summaryLine(d.statusCount(review([]))), 'No criteria are agreed for this pipeline.')
})

test('each status has a word and a shape, so none rests on colour', () => {
  assert.deepEqual(['passed', 'needs_work', 'unverified'].map(s => d.STATUS_WORD[s]), ['Passed', 'Needs work', 'Unverified'])
  assert.equal(new Set(Object.values(d.STATUS_MARK)).size, 3)
  assert.deepEqual(['note', 'artefact', 'check'].map(k => d.KIND_WORD[k]), ['Reviewer note', 'Artefact', 'GitHub check'])
})

test('a request ID is 32 lowercase hex characters and differs each time', () => {
  const a = d.newRequestId(), b = d.newRequestId()
  assert.match(a, /^[0-9a-f]{32}$/)
  assert.notEqual(a, b)
})

test('an attempt keeps its request ID for a retry and takes a new one when what is sent changes', () => {
  const ids = d.attemptIds()
  const first = ids.idFor('accept@9f2c')
  assert.equal(ids.idFor('accept@9f2c'), first)
  const other = ids.idFor('accept@aaaa')
  assert.notEqual(other, first)
  ids.clear()
  assert.notEqual(ids.idFor('accept@aaaa'), other)
})

test('only a failure that may have reached the server keeps the request ID', () => {
  assert.equal(d.mayHaveArrived(new TypeError('Failed to fetch')), true)
  assert.equal(d.mayHaveArrived({ status: 502 }), true)
  assert.equal(d.mayHaveArrived({ status: 408 }), true)
  assert.equal(d.mayHaveArrived({ status: 409 }), false)
  assert.equal(d.mayHaveArrived({ status: 400 }), false)
})

test('accepting names how many criteria are not Passed, and says it is not the merge approval', () => {
  const clean = d.acceptConfirm(review(['passed', 'passed']))
  assert.equal(clean.title, 'Accept this delivery?')
  assert.equal(clean.confirmLabel, 'Accept delivery')
  assert.match(clean.body, /commit 9f2c1ab of “Export API”\./)
  assert.doesNotMatch(clean.body, /not Passed/)
  assert.match(clean.body, /Accepting is not approving the merge/)
  const gap = d.acceptConfirm(review(['passed', 'needs_work', 'unverified']))
  assert.equal(gap.title, 'Accept with 2 not Passed?')
  assert.equal(gap.confirmLabel, 'Accept anyway')
  assert.match(gap.body, /2 of 3 criteria are not Passed \(1 needs work, 1 unverified\)\./)
  assert.match(d.acceptConfirm(review(['needs_work'])).body, /1 of 1 criterion is not Passed \(1 needs work\)\./)
  assert.match(d.acceptConfirm(review(['passed'], { commit: '', commitState: 'none' })).body, /which has no Git commit/)
})

test('what accepting leads to is said for each of the three outcomes', () => {
  assert.match(d.nextWords('ready_to_merge'), /waits at Ready to merge\. Accepting is not approving the merge: Approve the merge stays your separate decision\./)
  assert.match(d.nextWords('merge'), /merges by itself once its checks pass/)
  assert.match(d.nextWords('done'), /no merge stage/)
  assert.match(d.nextWords(undefined), /not approving the merge/)
})

test('a send-back needs notes unless a criterion needs work, and a stage', () => {
  assert.match(d.sendBackBlocker(review(['passed', 'unverified']), '   ', 'code'), /Say what is wrong/)
  assert.equal(d.sendBackBlocker(review(['passed', 'needs_work']), '', 'code'), '')
  assert.equal(d.sendBackBlocker(review(['passed']), 'The export leaks rows.', 'code'), '')
  assert.match(d.sendBackBlocker(review(['needs_work']), 'x', ''), /Choose the stage/)
})

test('a decision is refused while the commit cannot be verified, with the reason the machine gave', () => {
  assert.equal(d.commitBlocker({ commitState: 'verified' }), '')
  assert.equal(d.commitBlocker({ commitState: 'none' }), '')
  assert.match(d.commitBlocker({ commitState: 'unverified', commitNote: 'The machine is too old to report it.' }), /could not be verified: The machine is too old to report it\. A decision is not recorded/)
  assert.match(d.commitBlocker({ commitState: 'unreachable' }), /could not be verified\./)
  assert.deepEqual(['verified', 'none', 'unverified', 'unreachable'].map(d.commitStateWord), ['Verified on the machine', 'Not a Git repository', 'Could not be verified', 'Could not be verified'])
})

test('earlier evidence says whether the commit or the criteria moved on', () => {
  const now = { commit: COMMIT }
  assert.equal(d.earlierLabel({ historical: false, commit: COMMIT }, now), '')
  assert.equal(d.earlierLabel({ historical: true, commit: '1111111aaaa' }, now), 'Earlier commit')
  assert.equal(d.earlierLabel({ historical: true, commit: COMMIT }, now), 'Earlier criteria')
  assert.equal(d.earlierLabel({ historical: true, commit: '' }, now), 'Earlier evidence')
  assert.equal(d.earlierLabel({ historical: true, commit: COMMIT }, { commit: '' }), 'Earlier evidence')
})

test('each documented conflict code is said plainly; an unknown one is left to the server’s own sentence', () => {
  assert.equal(d.conflictWords('delivery_head_changed'), 'A new commit arrived since you looked.')
  assert.equal(d.conflictWords('delivery_closed'), 'This delivery was already decided, or is no longer waiting for a decision.')
  assert.equal(d.conflictWords('delivery_changed'), 'The evidence or a GitHub check changed since you looked.')
  assert.equal(d.conflictWords('delivery_policy_changed'), 'What the delivery policy holds against this delivery changed since you looked.')
  for (const code of ['delivery_criteria_changed', 'delivery_head_unverified', 'delivery_request_reused']) assert.notEqual(d.conflictWords(code), '', code)
  assert.equal(d.conflictWords('something_else'), '')
  assert.match(d.conflictAdvice, /What you typed is kept/)
})

test('a recorded decision reads as one line', () => {
  assert.equal(d.decisionLine({ decision: 'accept', commit: COMMIT, byName: 'Paul' }), 'Accepted on 9f2c1ab by Paul')
  assert.equal(d.decisionLine({ decision: 'send_back', commit: COMMIT, byName: 'Paul', stage: 'Code' }), 'Sent back to Code on 9f2c1ab by Paul')
  assert.equal(d.decisionLine({ decision: 'accept', commit: '' }), 'Accepted with no Git commit')
  assert.equal(d.shortCommit(COMMIT), '9f2c1ab')
  assert.equal(d.shortCommit(undefined), '')
})

test('a decision counts what was not Passed from the statuses it was shown, not from the list of failures', () => {
  assert.equal(d.notPassedThen({ statuses: { a: 'passed', b: 'needs_work', c: 'unverified' } }), 2)
  assert.equal(d.notPassedThen({ statuses: { a: 'passed' } }), 0)
  assert.equal(d.notPassedThen({}), 0)
})

test('what accepting leads to follows the merge setting as it is now', () => {
  assert.equal(d.nextNow('ready_to_merge', true), 'merge')
  assert.equal(d.nextNow('merge', false), 'ready_to_merge')
  assert.equal(d.nextNow('done', true), 'done')
  assert.equal(d.nextNow(undefined, true), undefined)
})

test('no checks are offered, and why, for no pull request, one on another commit, or none reported', () => {
  assert.match(d.noChecksWords({}), /no pull request yet/)
  assert.match(d.noChecksWords({ pull: { atHead: false } }), /not at the reviewed commit/)
  assert.match(d.noChecksWords({ pull: { atHead: true } }), /No GitHub checks were found/)
})

test('artefact and check evidence need a GitHub remote and a Git repository', () => {
  assert.deepEqual(d.evidenceKinds({ remote: 'acme/billing', commitState: 'verified' }), ['note', 'check', 'artefact'])
  assert.deepEqual(d.evidenceKinds({ remote: '', commitState: 'verified' }), ['note'])
  assert.deepEqual(d.evidenceKinds({ remote: 'acme/billing', commitState: 'none' }), ['note'])
})

test('an empty commit says why', () => {
  assert.equal(d.noCommitWords('none'), 'No commit: not a Git repository')
  assert.equal(d.noCommitWords('unreachable'), 'No commit could be read')
  assert.equal(d.noCommitWords('unverified'), 'No commit could be read')
})

test('criteria may be edited only where the server allows it', () => {
  for (const state of ['waiting', 'following', 'delivery_review', 'unfollowed', 'ready_to_merge']) assert.ok(d.EDITABLE_STATES.includes(state), state)
  for (const state of ['starting', 'advancing', 'done', 'failed', 'cancelled']) assert.ok(!d.EDITABLE_STATES.includes(state), state)
})

test('a delivery is accepted only with evidence for every criterion at this commit', () => {
  const ev = (historical = false) => ({ id: 'e', kind: 'note', at: 1, historical })
  const r = review(['passed', 'unverified', 'unverified'])
  r.criteria[0].evidence = [ev()]
  r.criteria[1].evidence = [ev(true)]
  assert.equal(d.acceptBlocker(r), 'Add evidence for criteria 2 and 3 before accepting: a note on what you checked is enough.')
  r.criteria[1].evidence.push(ev())
  assert.equal(d.acceptBlocker(r), 'Add evidence for criterion 3 before accepting: a note on what you checked is enough.')
  r.criteria[2].evidence = [ev()]
  assert.equal(d.acceptBlocker(r), '')
})

test('the verify stage stopping for the person, and Gaffer’s own decisions, are told apart', () => {
  assert.equal(d.verifyStopped('Delivery review. The verify stage could not check criterion 2. Nothing merges until you accept it.'), 'The verify stage could not check criterion 2. Nothing merges until you accept it.')
  assert.equal(d.verifyStopped('Delivery review. Every criterion passed in the verify stage, but GitHub’s checks of this commit are not all green yet.').startsWith('Every criterion'), true)
  assert.equal(d.verifyStopped('Waiting for the delivery review.'), '')
  // Every other reason a delivery comes back for is told by cameBackWhy, and each by one of the two.
  assert.equal(d.cameBackWhy('Delivery review. The check “locked” fails. Nothing merges until you accept the delivery again.'), 'The check “locked” fails. Nothing merges until you accept the delivery again.')
  // A send-back's own words may name the verify stage; the reason is still the gate's.
  const quoted = 'Delivery review. The check “locked” fails.\nSent back to code by you: The verify stage missed the export.'
  assert.equal(d.verifyStopped(quoted), '')
  assert.match(d.cameBackWhy(quoted), /^The check “locked” fails\./)
  for (const said of ['Delivery review. The work is ready for your decision against the criteria you agreed. Nothing merges until you accept it.', 'Delivery review. The work changed after you accepted it: a new commit arrived.', 'Delivery review. The verify stage could not check criterion 2.', 'The merge stage is under way.', undefined]) assert.equal(d.cameBackWhy(said), '')
  assert.equal(d.byGaffer({ byName: 'Gaffer' }), true)
  assert.equal(d.byGaffer({ by: 3, byName: 'Gaffer' }), false)
})

test('the delivery policy refuses accepting, or offers an override with a reason, and an override is named in the record', () => {
  const held = review(['passed'], { criteria: [{ id: 'c1', text: 'c1', status: 'passed', evidence: [{ id: 'e', kind: 'note', at: 1 }] }], policyAgainst: ['the check “test” fails on this commit', 'the pull request has a review thread open'] })
  assert.equal(d.policyHeld(held), 'the check “test” fails on this commit and the pull request has a review thread open')
  assert.equal(d.acceptBlocker(held), "The project's delivery policy holds this delivery back: the check “test” fails on this commit and the pull request has a review thread open. Put that right, or send the delivery back.")
  const allowed = { ...held, canOverride: true }
  assert.equal(d.acceptBlocker(allowed), '')
  assert.match(d.policyLine(allowed), /This project lets you override it, giving a reason\.$/)
  const ask = d.acceptConfirm(allowed)
  assert.equal(ask.title, 'Override the delivery policy?')
  assert.equal(ask.confirmLabel, 'Override and accept')
  assert.match(ask.body, /although the check “test” fails on this commit and the pull request has a review thread open\. Your reason is recorded/)
  assert.equal(d.acceptConfirm(review(['passed'])).title, 'Accept this delivery?')
  assert.equal(d.policyLine(review(['passed'])), '')
  assert.equal(d.decisionLine({ decision: 'accept', commit: COMMIT, byName: 'Ada', override: { reason: 'Flaky.' } }), 'Accepted over the delivery policy on 9f2c1ab by Ada')
})

test('accepting asks first only where there is something to weigh', () => {
  assert.equal(d.acceptAsks(review(['passed', 'passed'])), false)
  assert.equal(d.acceptAsks(review(['passed'], { next: 'done' })), false)
  assert.equal(d.acceptAsks(review(['passed', 'needs_work'])), true)
  assert.equal(d.acceptAsks(review(['passed', 'unverified'])), true)
  assert.equal(d.acceptAsks(review([])), true)
  assert.equal(d.acceptAsks(review(['passed'], { policyAgainst: ['the check “lint” fails'], canOverride: true })), true)
  assert.equal(d.acceptAsks(review(['passed'], { next: 'merge' })), true)
})

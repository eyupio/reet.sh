import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = path => ts.transpileModule(readFileSync(new URL(path, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const dataUrl = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
// The list model imports the outcome model, so that import is pointed at the compiled copy.
const outcomeUrl = dataUrl(compile('../gafferOutcome.ts'))
const f = await import(dataUrl(compile('./factoryList.ts').replace(/(['"])\.\.\/gafferOutcome\1/, JSON.stringify(outcomeUrl))))

const KINDS = ['plan', 'design', 'code', 'review', 'test', 'pr', 'babysit', 'merge']
const stages = (n, at) => KINDS.slice(0, n).map((kind, i) => ({ kind, tool: 'claude', state: i < at ? 'done' : 'pending' }))
const piece = (key, state, extra = {}) => ({ key, title: `T ${key}`, state, conversationId: `c-${key}`, sessionId: `s-${key}`, sessionState: 'running', stage: 0, stages: stages(3, 0), updatedAt: 1000, note: '', ...extra })
const goal = (extra = {}, attention = false) => ({ attention, reason: 'Gaffer brought this back to you.', goal: { state: 'active', note: '', updatedAt: 500, ...extra } })

test('each pipeline is in exactly one section', () => {
  const record = { id: 'o1', objective: 'Ship it', projectId: 'p1', sessions: [
    piece('a', 'following'), piece('b', 'ready_to_merge'), piece('c', 'following'), piece('d', 'waiting'), piece('e', 'done'), piece('f', 'cancelled'), piece('g', 'failed', { note: 'No machine' }),
  ] }
  const goals = new Map([['c-a', goal({}, true)]])
  const items = f.factoryItems([record], goals)
  assert.deepEqual(items.map(i => i.section), ['waiting', 'waiting', 'working', 'working', 'finished', 'finished', 'waiting'])
  assert.deepEqual(items.map(i => i.kind), ['decision', 'merge', 'running', 'queued', 'done', 'halted', 'failed'])
  assert.deepEqual(items.map(i => i.chip), ['Decision', 'Ready to merge', 'Running', 'Waiting its turn', 'Finished', 'Stopped', 'Failed'])
  assert.equal(items[0].id, 'o1.a')
  assert.equal(items[0].sessionId, 's-a')
  assert.equal(items[0].index, 1)
  assert.equal(items[6].of, 7)
  assert.ok(items[0].need && items[1].need)
  assert.equal(items[6].need, undefined)
  assert.equal(items[6].why, 'No machine')
  assert.equal(items[0].since, 500)
  assert.equal(items[1].since, 1000)
})

test('a failed review is marked as a problem and carries what its agent is doing', () => {
  const stage = { kind: 'code', tool: 'claude', state: 'running', agentState: 'working', agentActiveAt: 900 }
  const record = { id: 'o1', objective: 'x', projectId: 'p', sessions: [piece('a', 'following', { stages: [stage] }), piece('b', 'following', { stages: [stage] })] }
  const goals = new Map([['c-a', goal({ state: 'needs_user', reviewFailed: true, note: 'Gaffer’s review did not complete (failed): Overloaded. It will not be repeated automatically; resume the goal to try again.' }, true)], ['c-b', goal({}, true)]])
  const [failed, asked] = f.factoryItems([record], goals)
  assert.equal(failed.chip, 'Review failed')
  assert.equal(failed.need.problem, true)
  assert.deepEqual(failed.agent, { agentState: 'working', agentActiveAt: 900, agentHeldSince: undefined })
  // An ordinary decision keeps its chip and is not marked.
  assert.equal(asked.chip, 'Decision')
  assert.equal(asked.need.problem, undefined)
  // No agent line for a pipeline whose stage reports nothing.
  assert.equal(f.factoryItems([{ ...record, sessions: [piece('c', 'following')] }], new Map([['c-c', goal({}, true)]]))[0].agent, undefined)
})

test('a lost session is an agent stopped item', () => {
  const record = { id: 'o1', objective: 'x', projectId: 'p', sessions: [piece('a', 'following', { sessionState: 'ended' })] }
  const [item] = f.factoryItems([record], new Map())
  assert.equal(item.kind, 'stopped')
  assert.equal(item.chip, 'Agent stopped')
  assert.equal(item.section, 'waiting')
})

test('a goal waiting on the agent is an approval only when its session holds a permission', () => {
  const record = { id: 'o1', objective: 'x', projectId: 'p', sessions: [piece('a', 'following')] }
  const goals = new Map([['c-a', goal({ waitingOnWorker: true }, true)]])
  const [yes] = f.factoryItems([record], goals, new Set(['s-a']))
  assert.equal(yes.kind, 'approval')
  assert.equal(yes.chip, 'Approval')
  const [no] = f.factoryItems([record], goals)
  assert.equal(no.kind, 'decision')
  const [other] = f.factoryItems([record], goals, new Set(['s-other']))
  assert.equal(other.kind, 'decision')
})

test('waiting items come oldest first', () => {
  const sessions = [piece('a', 'ready_to_merge', { updatedAt: 300 }), piece('b', 'ready_to_merge', { updatedAt: 100 }), piece('c', 'ready_to_merge', { updatedAt: 200 }), piece('w', 'following', { conversationId: 'cw' })]
  const items = f.factoryItems([{ id: 'o', objective: 'x', projectId: 'p', sessions }], new Map())
  assert.deepEqual(f.inSection(items, 'waiting').map(i => i.key), ['b', 'c', 'a'])
  assert.deepEqual(f.inSection(items, 'working').map(i => i.key), ['w'])
})

test('the other sections keep record order', () => {
  const sessions = [piece('z', 'following', { updatedAt: 9 }), piece('y', 'following', { updatedAt: 1 })]
  const items = f.factoryItems([{ id: 'o', objective: 'x', projectId: 'p', sessions }], new Map())
  assert.deepEqual(f.inSection(items, 'working').map(i => i.key), ['z', 'y'])
})

test('a pipeline with no stages has at -1 and an empty caption', () => {
  const [item] = f.factoryItems([{ id: 'o', objective: 'x', projectId: 'p', sessions: [piece('a', 'following', { stages: undefined })] }], new Map())
  assert.equal(item.at, -1)
  assert.deepEqual(item.nodes, [])
  assert.equal(f.stageCaption(item.nodes, item.at, 'dots'), '')
  assert.equal(f.stageCaption(item.nodes, item.at, 'circles'), '')
})

test('at is clamped to the last stage', () => {
  const [item] = f.factoryItems([{ id: 'o', objective: 'x', projectId: 'p', sessions: [piece('a', 'following', { stage: 9 })] }], new Map())
  assert.equal(item.at, 2)
})

test('the caption names the stage in hand and the next', () => {
  const nodes = (n, at) => f.factoryItems([{ id: 'o', objective: 'x', projectId: 'p', sessions: [piece('a', 'following', { stages: stages(n, at), stage: at })] }], new Map())[0].nodes
  assert.equal(f.stageCaption(nodes(8, 2), 2, 'dots'), 'Code · 3 of 8 · next Review')
  assert.equal(f.stageCaption(nodes(8, 2), 2, 'circles'), 'Code in hand · Plan, Design done · next Review')
  assert.equal(f.stageCaption(nodes(8, 7), 7, 'dots'), 'Merge · 8 of 8 · the last')
  const six = ['code', 'review', 'test', 'pr', 'babysit', 'merge'].map(kind => ({ kind, tool: 'claude', state: 'pending' }))
  const first = f.factoryItems([{ id: 'o', objective: 'x', projectId: 'p', sessions: [piece('a', 'following', { stages: six })] }], new Map())[0]
  assert.equal(f.stageCaption(first.nodes, 0, 'circles'), 'Code in hand · the first stage · next Review')
})

test('a pipeline whose every stage is done says so, in both sizes', () => {
  const done = f.factoryItems([{ id: 'o', objective: 'x', projectId: 'p', sessions: [piece('a', 'done', { stages: stages(4, 4), stage: 3 })] }], new Map())[0]
  assert.equal(f.stageCaption(done.nodes, done.at, 'circles'), 'All 4 stages done')
  assert.equal(f.stageCaption(done.nodes, done.at, 'dots'), 'All 4 stages done')
  const one = f.factoryItems([{ id: 'o', objective: 'x', projectId: 'p', sessions: [piece('a', 'done', { stages: stages(1, 1), stage: 0 })] }], new Map())[0]
  assert.equal(f.stageCaption(one.nodes, one.at, 'circles'), 'Its one stage done')
  // The last stage in hand is still in hand, not done.
  const last = f.factoryItems([{ id: 'o', objective: 'x', projectId: 'p', sessions: [piece('a', 'following', { stages: stages(4, 3), stage: 3 })] }], new Map())[0]
  assert.equal(f.stageCaption(last.nodes, last.at, 'dots'), 'Review · 4 of 4 · the last')
})

test('a closed section still says what is in it', () => {
  const at = (n, extra) => Array.from({ length: n }, (_, i) => piece(String.fromCharCode(97 + i), 'following', { title: String.fromCharCode(65 + i), ...extra }))
  const make = sessions => f.factoryItems([{ id: 'o', objective: 'x', projectId: 'p', sessions }], new Map())
  assert.equal(f.sectionSummary(make(at(3)), 'working', 0), 'A, B, C')
  assert.equal(f.sectionSummary(make(at(5)), 'working', 0), 'A, B, C and 2 more')
  const now = 10 * 3600000
  assert.equal(f.sectionSummary(make([piece('a', 'ready_to_merge', { updatedAt: now - 3600000 }), piece('b', 'ready_to_merge', { updatedAt: now - 60000 })]), 'waiting', now), 'oldest 1 h')
  assert.equal(f.sectionSummary([], 'working', 0), '')
  assert.equal(f.sectionSummary(make(at(2)), 'finished', 0), '')
})

test('a stage whose agent has finished its turn says Gaffer is checking it, not that it runs', () => {
  const finished = stages(3, 0).map((s, i) => i === 0 ? { ...s, agentState: 'finished' } : s)
  const working = stages(3, 0).map((s, i) => i === 0 ? { ...s, agentState: 'working' } : s)
  const record = { id: 'o1', objective: 'x', projectId: 'p', sessions: [
    piece('a', 'following', { stages: finished, note: 'The plan stage is under way.' }),
    piece('b', 'following', { stages: working, note: 'The plan stage is under way.' }),
  ] }
  const [a, b] = f.factoryItems([record], new Map())
  assert.equal(a.kind, 'checking')
  assert.equal(a.section, 'working')
  assert.equal(a.chip, 'Checking')
  assert.match(a.why, /finished its turn/)
  assert.equal(b.kind, 'running')
  assert.equal(b.why, 'The plan stage is under way.')
})

test('a delivery Gaffer still decides is at work, not in Waiting for you, and says what it waits for', () => {
  const said = 'Gaffer is waiting for the check “ci” to finish on GitHub, and then decides. If that takes more than an hour from the verify stage, the delivery is yours to decide. You can accept the delivery or send it back now.'
  const waits = piece('a', 'delivery_review', { stage: 2, criteria: [{ id: 'c1' }], gafferUntil: 1, note: `Delivery review. ${said}` })
  const [item] = f.factoryItems([{ id: 'o1', objective: 'Ship it', projectId: 'p1', sessions: [waits] }], new Map())
  assert.deepEqual([item.section, item.kind, item.chip, item.why, item.need], ['working', 'checking', 'Waiting for checks', said, undefined])
  assert.equal(item.nodes[2].state, 'running')
  // With remote sessions switched off nobody waits for a check.
  const why = 'Remote sessions are disabled on this controller, so neither you nor Gaffer can decide this delivery until they are on again. Nothing merges meanwhile.'
  const [off] = f.factoryItems([{ id: 'o1', objective: 'Ship it', projectId: 'p1', sessions: [{ ...waits, note: `Delivery review. ${why}` }] }], new Map())
  assert.deepEqual([off.section, off.chip, off.why, off.nodes[2].state], ['working', 'Remote sessions off', why, 'waiting'])
  // It waits for the person from when it became theirs, not from when the verify stage's goal closed.
  const [theirs] = f.factoryItems([{ id: 'o1', objective: 'Ship it', projectId: 'p1', sessions: [{ ...waits, gafferUntil: undefined, conversationId: 'c', updatedAt: 9000 }] }], new Map([['c', { goal: { state: 'completed', updatedAt: 1000 }, attention: false }]]))
  assert.deepEqual([theirs.section, theirs.kind, theirs.chip, theirs.since], ['waiting', 'delivery', 'Delivery review', 9000])
})

test('a pipeline in delivery review is in Waiting for you, named Delivery review, with Review delivery as its filled choice', () => {
  const record = { id: 'o1', objective: 'Ship it', projectId: 'p1', sessions: [
    piece('a', 'delivery_review', { stage: 2, criteria: [{ id: 'c1' }, { id: 'c2' }, { id: 'c3' }], deliveries: [] }),
    piece('b', 'delivery_review', { stage: 2, criteria: [{ id: 'c1' }], deliveries: [{ decision: 'send_back' }] }),
  ] }
  const items = f.factoryItems([record], new Map())
  assert.deepEqual(items.map(i => [i.section, i.kind, i.chip]), [['waiting', 'delivery', 'Delivery review'], ['waiting', 'delivery', 'Delivery review']])
  assert.deepEqual(items.map(i => i.why), ['Delivery review · 3 criteria', 'Delivery review · 1 criterion · sent back once before'])
  assert.deepEqual(items[0].need.choices.filter(choice => choice.primary).map(choice => choice.label), ['Review delivery'])
  assert.equal(items[0].nodes[2].state, 'waiting')
  assert.equal(f.inSection(items, 'waiting').length, 2)
  // Ready to merge stays its own thing: accepting the delivery is not approving the merge.
  assert.equal(f.factoryItems([{ ...record, sessions: [piece('c', 'ready_to_merge')] }], new Map())[0].kind, 'merge')
})

test('a pipeline put away on its own reads as archived, the rest of its outcome does not', () => {
  const record = { id: 'o1', objective: 'x', projectId: 'p', sessions: [piece('a', 'done', { archivedAt: 5 }), piece('b', 'done')] }
  const items = f.factoryItems([record], new Map())
  assert.deepEqual(items.map(item => item.archived), [true, false])
})

test('each outcome has one YOLO switch, on its first waiting item or else its first working one', () => {
  const record = { id: 'o1', objective: 'x', projectId: 'p', sessions: [
    piece('a', 'following', { updatedAt: 100 }),
    piece('b', 'ready_to_merge', { updatedAt: 300 }),
    piece('c', 'ready_to_merge', { updatedAt: 200 }),
  ] }
  const items = f.factoryItems([record], new Map())
  assert.deepEqual([...f.yoloOwners(items)], [['o1', 'o1.c']])
  // With nothing waiting, the first working item carries it.
  const working = f.factoryItems([{ ...record, sessions: [piece('a', 'following'), piece('b', 'following')] }], new Map())
  assert.deepEqual([...f.yoloOwners(working)], [['o1', 'o1.a']])
  // Finished and archived items never carry it.
  assert.equal(f.yoloOwners(f.factoryItems([{ ...record, sessions: [piece('a', 'done')] }], new Map())).size, 0)
  assert.equal(f.yoloOwners(f.factoryItems([{ ...record, sessions: [piece('a', 'following', { archivedAt: 1 })] }], new Map())).size, 0)
})

test('a pipeline waiting on the controlling agent is working, with your agent, until the agent goes quiet', () => {
  const record = { id: 'o1', objective: 'x', projectId: 'p', controllerId: 7, controllerName: 'Night agent', sessions: [piece('a', 'following', { controllerWait: 900, controllerNote: 'Night agent is up: the stage has new progress.', stages: [{ kind: 'code', tool: 'claude', state: 'running' }, { kind: 'review', tool: 'claude', state: 'pending' }] })] }
  const waiting = new Map([['c-a', goal({ state: 'active', note: 'Night agent is up: the stage has new progress.' })]])
  const [item] = f.factoryItems([record], waiting)
  assert.equal(f.withController(record.sessions[0], waiting.get('c-a')), true)
  assert.equal(item.section, 'working')
  assert.equal(item.chip, 'With your agent')
  assert.equal(item.controller, 'Night agent')
  assert.equal(item.orchestrator, 'Night agent')
  assert.equal(item.caption, 'Code · waiting on Night agent')
  assert.equal(item.why, 'Night agent is up: the stage has new progress.')
  // Quiet for 30 minutes: an ordinary Waiting for you item, with Take control filled and the controller prompt beside it.
  const quiet = new Map([['c-a', goal({ state: 'needs_user', note: 'Night agent has not acted for 30 minutes. Take control, or wake your agent with the controller prompt.' }, true)]])
  const [late] = f.factoryItems([record], quiet)
  assert.equal(f.withController(record.sessions[0], quiet.get('c-a')), false)
  assert.equal(late.section, 'waiting')
  assert.equal(late.controller, 'Night agent')
  assert.deepEqual(late.need.choices.map(c => [c.id, !!c.primary]), [['control', true], ['controller-prompt', false]])
  // A pipeline that is not waiting on the agent reads as before.
  assert.equal(f.factoryItems([{ ...record, sessions: [piece('b', 'following')] }], new Map())[0].chip, 'Running')
})

test('an outside agent that controls the outcome is named on every pipeline, whatever the pipeline is doing', () => {
  const running = piece('a', 'following', { stages: [{ kind: 'code', tool: 'claude', state: 'running' }] })
  const [mine] = f.factoryItems([{ id: 'o1', objective: 'x', projectId: 'p', controllerId: 7, controllerName: 'Night agent', sessions: [running] }], new Map())
  assert.equal(mine.kind, 'running')
  assert.equal(mine.controller, undefined)
  assert.equal(mine.orchestrator, 'Night agent')
  assert.equal(mine.orchestratorClient, undefined)
  assert.equal(f.factoryItems([{ id: 'o3', objective: 'x', projectId: 'p', controllerId: 7, controllerName: 'Night agent', controllerClient: 'claude-code 2.1', sessions: [running] }], new Map())[0].orchestratorClient, 'claude-code 2.1')
  const [own] = f.factoryItems([{ id: 'o2', objective: 'x', projectId: 'p', sessions: [running] }], new Map())
  assert.equal('orchestrator' in own, false)
})

test('a launch reet cannot confirm waits as not sure it started, not as failed', () => {
  const record = { id: 'o1', objective: 'x', projectId: 'p', sessions: [
    piece('a', 'failed', { sessionId: '', unsureRequest: 'r1', note: 'The session was asked for, and reet cannot tell whether it started.' }),
    piece('b', 'unfollowed', { stage: 1, stages: stages(3, 1), unsureRequest: 'r2' }),
    piece('c', 'failed', { sessionId: '' }),
    piece('d', 'unfollowed', { sessionState: 'ended' }),
    piece('e', 'starting', { unsureRequest: 'r3' }),
  ] }
  const items = f.factoryItems([record], new Map())
  assert.deepEqual(items.map(i => i.kind), ['uncertain', 'uncertain', 'failed', 'halted', 'running'])
  assert.deepEqual(items.map(i => i.section), ['waiting', 'waiting', 'waiting', 'finished', 'working'])
  assert.equal(items[0].chip, 'Not sure it started')
  assert.match(items[0].why, /cannot tell/)
})

test('an uncertain launch’s stage waits on the person instead of showing as failed', () => {
  const record = { id: 'o1', objective: 'x', projectId: 'p', sessions: [piece('a', 'failed', { unsureRequest: 'r1' }), piece('b', 'failed')] }
  const [unsure, failed] = f.factoryItems([record], new Map())
  assert.equal(unsure.nodes[0].state, 'waiting')
  assert.equal(failed.nodes[0].state, 'failed')
})

test('a pipeline nothing follows whose worker still runs waits for the person, with both ways on', () => {
  const record = { id: 'o1', objective: 'x', projectId: 'p', sessions: [
    piece('a', 'unfollowed', { note: 'You stopped following this pipeline. Its session, if it still exists, keeps running.' }),
    piece('b', 'unfollowed', { sessionState: 'ended' }),
    piece('c', 'unfollowed', { sessionState: 'gone' }),
    piece('d', 'unfollowed', { sessionId: '', sessionState: undefined }),
  ] }
  const items = f.factoryItems([record], new Map())
  assert.deepEqual(items.map(i => i.kind), ['unwatched', 'halted', 'halted', 'failed'])
  assert.deepEqual(items.map(i => i.section), ['waiting', 'finished', 'finished', 'waiting'])
  assert.equal(items[0].chip, 'Not followed')
  assert.match(items[0].why, /still running/)
  assert.deepEqual(items[0].need.choices.map(c => [c.id, !!c.primary]), [['follow-again', true], ['stop-worker', false]])
  assert.equal(items[0].nodes[0].state, 'waiting')
  assert.equal(items[1].nodes[0].state, 'failed')
  // Its agent may be waiting for an approval as well: that is said too, on the card and in the detail.
  const [asks] = f.factoryItems([record], new Map(), new Set([record.sessions[0].sessionId]))
  assert.match(asks.why, /^Its agent is waiting for your approval\. .*nothing is following it/)
  assert.equal(asks.need.why, asks.why)
})

test('a pipeline is blocked only once the one it starts after has stopped short or gone', () => {
  const after = { after: 'a', place: 'after', note: 'Why.' }
  for (const [state, kind] of [['following', 'queued'], ['ready_to_merge', 'queued'], ['done', 'queued'], ['failed', 'blocked'], ['unfollowed', 'blocked'], ['cancelled', 'blocked']]) {
    const [, item] = f.factoryItems([{ id: 'o1', objective: 'x', projectId: 'p', sessions: [piece('a', state), piece('b', 'waiting', after)] }], new Map())
    assert.equal(item.kind, kind, state)
    assert.equal(item.section, kind === 'blocked' ? 'waiting' : 'working')
  }
  const [gone] = f.factoryItems([{ id: 'o1', objective: 'x', projectId: 'p', sessions: [piece('b', 'waiting', after)] }], new Map())
  assert.equal(gone.chip, 'Blocked')
  assert.equal(gone.why, 'Why.')
  assert.deepEqual(gone.need.choices.map(choice => choice.id), ['start-anyway', 'stop-waiting'])
})

test('a pipeline in line for a machine that is away names it, and asks nothing of the person', () => {
  const record = { id: 'o1', objective: 'x', projectId: 'p', agentId: 'm1', sessions: [piece('a', 'waiting', { place: 'waiting' }), piece('b', 'waiting', { place: 'after', after: 'a' })] }
  const items = f.factoryItems([record], new Map(), new Set(), new Map([['m1', 'Workshop']]))
  assert.deepEqual(items.map(i => i.chip), ['Waiting for Workshop', 'Waiting its turn'])
  assert.deepEqual(items.map(i => i.section), ['working', 'working'])
  assert.equal(f.factoryItems([record], new Map())[0].chip, 'Waiting its turn')
})

test('a pipeline whose plan is used up says when it resets, and asks nothing of the person', () => {
  const at = Date.now() + 20 * 86400_000, day = new Date(at).toLocaleString([], { day: 'numeric' }), note = 'Claude Code’s plan is used up on this machine. This starts by itself when it resets.'
  const of = extra => f.factoryItems([{ id: 'o1', objective: 'x', projectId: 'p', sessions: [piece('a', 'waiting', { place: 'plan', note, ...extra })] }], new Map())[0]
  const known = of({ planResets: at })
  assert.deepEqual([known.kind, known.section, known.chip], ['queued', 'working', 'Waiting for its plan'])
  assert.ok(known.why.startsWith(`${note} That is due `) && known.why.slice(note.length).includes(day), known.why)
  // No time from the machine, or one that has passed, is not written.
  for (const planResets of [undefined, Date.now() - 1000]) assert.equal(of({ planResets }).why, note)
})

test('a pipeline is starting while its first session is asked for or its microVM is made, and queued while it only waits', () => {
  const of = (state, vm, extra = {}) => f.factoryItems([{ id: 'o1', objective: 'x', projectId: 'p', sessions: [piece('a', state, { sessionId: '', vm: vm && { host: 'm1', ...vm }, ...extra })] }], new Map())[0]
  const at = (...states) => states.map(state => ({ state })), made = at('done', 'done', 'done', 'running')
  for (const item of [of('starting'), of('starting', { state: 'ready', steps: made }), of('waiting', { state: 'preparing' }), of('waiting', { state: 'preparing', steps: at('running', 'waiting') }), of('waiting', { state: 'ready', steps: made })])
    assert.deepEqual([item.kind, item.section, item.chip], ['starting', 'working', 'Starting'])
  // Nothing is at work on it: no microVM yet, or one that is to be made, failed or stands ready.
  for (const vm of [undefined, { state: 'waiting' }, { state: 'failed', steps: at('done', 'failed') }, { state: 'ready' }, { state: 'ready', steps: at('done', 'waiting') }])
    assert.equal(of('waiting', vm).kind, 'queued', JSON.stringify(vm))
  // Put back in line with its microVM ready, or while it was made, it says why.
  for (const [note, vm] of [['Paused: you paused the Factory queue.', { state: 'ready', steps: at('done', 'done', 'done', 'waiting') }], ['Waiting for Workshop, which is not connected.', { state: 'waiting', name: 'vm-1' }]]) {
    const item = of('waiting', vm, { place: 'waiting', note })
    assert.deepEqual([item.kind, item.chip, item.why], ['queued', 'Waiting its turn', note])
  }
  // Its microVM is reused by the later stages, and once there is a session the stage is under way.
  assert.equal(of('starting', { state: 'ready', steps: made }, { stage: 1 }).kind, 'running')
  assert.equal(of('waiting', { state: 'ready', steps: made }, { stage: 1 }).kind, 'queued')
  assert.equal(of('starting', { state: 'ready', steps: made }, { sessionId: 's1' }).kind, 'running')
})

test('a pipeline that waits for its machine does not end by offering Try again', () => {
  const record = { id: 'o1', objective: 'x', projectId: 'p', agentId: 'm1', sessions: [piece('a', 'failed', { sessionId: '', note: 'Not started: the machine started no session from that launch. Try again to start it.' })] }
  const [away] = f.factoryItems([record], new Map(), new Set(), new Map([['m1', 'Workshop']]))
  assert.equal(away.why, 'Workshop is not connected, so nothing can start there. Try again is offered once it is back. Not started: the machine started no session from that launch.')
  const [back] = f.factoryItems([record], new Map())
  assert.match(back.why, /Try again to start it\.$/)
})

test('a later stage that could not start waits for the person with its reason, or for its machine while that is away', () => {
  const note = 'The review stage was not started: That agent isn’t installed on that machine.'
  const refused = (extra = {}) => piece('a', 'unfollowed', { sessionId: '', sessionState: undefined, stage: 1, stages: stages(3, 1), note, ...extra })
  const of = (one, away) => f.factoryItems([{ id: 'o1', objective: 'x', projectId: 'p', agentId: 'm1', sessions: [one] }], new Map(), new Set(), away)[0]
  const item = of(refused())
  assert.deepEqual([item.kind, item.section, item.chip, item.why], ['failed', 'waiting', 'Failed', note])
  assert.equal(item.nodes[1].state, 'failed')
  // Sent back, it can be refused at its first stage again.
  assert.equal(of(refused({ stage: 0 })).kind, 'failed')
  const away = of(refused(), new Map([['m1', 'Workshop']]))
  assert.deepEqual([away.kind, away.section, away.chip], ['unavailable', 'waiting', 'Waiting for Workshop'])
  // What the person stopped, a launch in doubt and a stage that did start are told apart from it.
  assert.deepEqual([refused({ state: 'cancelled' }), refused({ unsureRequest: 'r1' }), refused({ sessionId: 's1', sessionState: 'ended' }), refused({ sessionId: 's1', sessionState: 'running' })].map(one => of(one).kind), ['halted', 'uncertain', 'halted', 'unwatched'])
})

test('a stage its project refused on YOLO is offered on Ask me, never while its launch or its worker is in doubt', () => {
  const stage = { kind: 'code', tool: 'claude', state: 'pending' }, no = { noYolo: true }, run = { yolo: true }
  const stopped = (extra = {}) => piece('a', 'failed', { sessionId: '', stages: [stage], ...extra })
  assert.equal(f.askMeInstead(run, stopped(), no), true)
  assert.equal(f.askMeInstead(run, stopped({ state: 'unfollowed' }), no), true)
  assert.equal(f.askMeInstead({}, stopped({ stages: [{ ...stage, stageMode: 'yolo' }] }), no), true)
  assert.equal(f.askMeInstead(run, stopped({ stages: [] }), no), true)
  for (const [record, one, project] of [
    [run, stopped(), {}], [run, stopped(), undefined], [{}, stopped(), no], [run, stopped({ stages: [{ ...stage, stageMode: 'ask' }] }), no],
    [run, stopped({ unsureRequest: 'r1' }), no], [run, stopped({ state: 'unfollowed', sessionId: 's1' }), no], [run, stopped({ state: 'cancelled' }), no],
    [run, stopped({ state: 'following' }), no], [run, stopped({ stages: [{ ...stage, state: 'done' }] }), no], [{ ...run, archivedAt: 1 }, stopped(), no], [run, stopped({ archivedAt: 1 }), no],
  ]) assert.equal(f.askMeInstead(record, one, project), false)
  // Settings counts as the project does, but only once it is known to be off.
  assert.equal(f.askMeInstead(run, stopped(), {}, false), true)
  assert.equal(f.askMeInstead(run, stopped(), undefined, false), true)
  assert.equal(f.askMeInstead({}, stopped(), {}, false), false)
  assert.equal(f.askMeInstead(run, stopped(), {}, true), false)
  assert.equal(f.askMeInstead(run, stopped(), {}, undefined), false)
  assert.equal(f.askMeInstead(run, stopped(), no, true), true)
})

test('Continue on Ask me says when it changes more than the stage', () => {
  const stages = [{ kind: 'code' }, { kind: 'merge' }]
  assert.equal(f.askMeNote({ stages }), '')
  assert.equal(f.askMeNote({ stage: 1, stages }), 'The merge then waits for you.')
  assert.equal(f.askMeNote({ stages: [] }), 'This puts the whole run on Ask me first.')
  assert.equal(f.askMeNote({}), 'This puts the whole run on Ask me first.')
})

test('nothing is added to a run on YOLO in a project that does not allow it', () => {
  assert.equal(f.addOnYoloWhy({ yolo: true }, 'Site does not allow YOLO.'), 'Site does not allow YOLO, and this run is on it. Put the run on Ask me, then add them.')
  assert.equal(f.addOnYoloWhy({}, 'Site does not allow YOLO.'), '')
  assert.equal(f.addOnYoloWhy({ yolo: true }, ''), '')
  // Nor while Settings has YOLO off, which is only known when the list said so.
  assert.equal(f.addOnYoloWhy({ yolo: true }, '', false), 'YOLO is turned off in Settings, and this run is on it. Put the run on Ask me, then add them.')
  assert.equal(f.addOnYoloWhy({ yolo: true }, 'Site does not allow YOLO.', false), 'Site does not allow YOLO, and this run is on it. Put the run on Ask me, then add them.')
  for (const [record, allowed] of [[{}, false], [{ yolo: true }, true], [{ yolo: true }, undefined]]) assert.equal(f.addOnYoloWhy(record, '', allowed), '')
})

test('a merge held for over an hour waits for the person, says why, and offers no filled button', () => {
  const note = 'Ready to merge. Waiting for the check “deploy” to finish on the commit you accepted.'
  const held = piece('a', 'starting', { stage: 1, stages: [{ kind: 'code', tool: 'claude', state: 'done' }, { kind: 'merge', tool: 'claude', state: 'pending' }], note, updatedAt: 900 })
  const read = extra => f.factoryItems([{ id: 'o1', objective: 'x', projectId: 'p', state: 'starting', sessions: [{ ...held, sessionId: '', ...extra }] }], new Map())[0]
  assert.equal(read({}).section, 'working')
  const item = read({ mergeHeldSince: 100 })
  assert.deepEqual([item.kind, item.chip, item.section, item.since, item.need], ['held', 'Merge waiting', 'waiting', 100, undefined])
  assert.equal(item.nodes[1].state, 'waiting')
  assert.equal(item.why, 'Waiting for the check “deploy” to finish on the commit you accepted. It has waited for more than an hour. It still merges by itself if the wait ends, or you can send the work back.')
})

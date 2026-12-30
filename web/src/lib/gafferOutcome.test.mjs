import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const source = readFileSync(new URL('./gafferOutcome.ts', import.meta.url), 'utf8')
const compiled = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const o = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`)
// A goal as the controller writes it: the outcome line, this session's part, then its standing instruction.
const outcomeGoal = (objective, title) => `Outcome: ${objective.replace(/\s+/g, ' ').trim()}\nThis session’s part: ${title}\nKeep this session moving. Do not merge.`
const row = (text, state = 'active', attention = false) => ({ goal: { text, state }, attention })
const plan = (...titles) => titles.map((title, n) => ({ key: `k${n}`, title, prompt: `Do ${title}. Do not merge.` }))

test('only a goal that starts with the outcome line belongs to an outcome', () => {
  assert.equal(o.outcomeOf('Outcome: Ship it\nThis session’s part: A'), 'Ship it')
  assert.equal(o.outcomeOf('Raise the PR. Outcome: no'), '')
  assert.equal(o.outcomeOf('  Outcome: indented'), '')
  assert.equal(o.outcomeOf(''), '')
  assert.equal(o.outcomePart(outcomeGoal('Ship it', 'Export API')), 'Export API')
  assert.equal(o.outcomePart('Outcome: Ship it'), '')
  assert.equal(o.outcomePart('Ordinary goal\nThis session’s part: no'), '')
})

test('a stray stage goal is left out of Other sessions unless it needs the person', () => {
  assert.equal(o.strayStageGoal(row(outcomeGoal('Ship it', 'Export API'), 'stopped')), true)
  assert.equal(o.strayStageGoal(row(outcomeGoal('Ship it', 'Export API'), 'stopped', true)), false)
  assert.equal(o.strayStageGoal(row('Outcome: Ship it', 'stopped')), true)
  assert.equal(o.strayStageGoal(row('Ensure the PR is raised.', 'stopped')), false)
})

test('followed sessions group by outcome with honest counts', () => {
  const a = outcomeGoal('Ship export', 'API'), b = outcomeGoal('Ship export', 'UI'), c = outcomeGoal('Fix login', 'Tokens')
  const groups = o.outcomeGroups([row(a), row('Ordinary goal. Do not merge.'), row(b, 'needs_user', true), row(c, 'completed'), row(outcomeGoal('Ship export', 'Docs'), 'paused')])
  assert.deepEqual(groups.map(g => [g.objective, g.rows.length, g.needsReview, g.following, g.finished]), [['Ship export', 3, 1, 1, 0], ['Fix login', 1, 0, 0, 1]])
  assert.equal(o.outcomeProgress(groups[0]), '3 sessions · 1 needs review · 1 following · 1 paused')
  assert.equal(o.outcomeProgress(groups[1]), '1 session · 1 finished')
})

test('the objective says what is missing before a plan is asked for', () => {
  const ready = { objective: 'Ship it', project: true, machineReady: true, agent: true, room: 4 }
  assert.equal(o.objectiveBlocker(ready), '')
  assert.match(o.objectiveBlocker({ ...ready, objective: ' ' }), /Write the outcome/)
  assert.match(o.objectiveBlocker({ ...ready, objective: 'é'.repeat(2001) }), /within 4,000 bytes/)
  assert.match(o.objectiveBlocker({ ...ready, project: false }), /Choose the project/)
  assert.match(o.objectiveBlocker({ ...ready, machineReady: false }), /not connected/)
  assert.match(o.objectiveBlocker({ ...ready, agent: false }), /no agent/)
  assert.match(o.objectiveBlocker({ ...ready, room: 0 }), /already following ten/)
})

test('a plan is approved only when every session can start and be followed', () => {
  assert.equal(o.planBlocker(plan('A', 'B'), 5), '')
  assert.match(o.planBlocker([], 5), /at least one session/)
  assert.match(o.planBlocker(plan('A', 'B', 'C', 'D', 'E', 'F'), 9), /at most 5 sessions/)
  assert.match(o.planBlocker(plan('A', 'B', 'C'), 2), /room to follow 2 more sessions\. Remove 1\./)
  assert.match(o.planBlocker(plan('A'), 0), /already following ten/)
  assert.match(o.planBlocker(plan('A', ' '), 5), /Give session 2 a title/)
  assert.match(o.planBlocker(plan('x'.repeat(81)), 5), /Shorten the title of session 1/)
  assert.match(o.planBlocker(plan('A', ' A '), 5), /both called “A”/)
  assert.match(o.planBlocker([{ key: 'k', title: 'A', prompt: '  ' }], 5), /Write the prompt for “A”/)
  assert.match(o.planBlocker([{ key: 'k', title: 'A', prompt: 'é'.repeat(4001) }], 5), /over 8,000 bytes/)
})

test('the result never claims a session that was not started or not followed', () => {
  const r = (state) => ({ key: state, title: state, state, note: '' })
  assert.equal(o.outcomeSummary([r('following'), r('following')]), 'Reet. Gaffer owns this outcome: 2 started and followed.')
  assert.equal(o.outcomeSummary([r('following'), r('unfollowed'), r('failed'), r('cancelled')]), '1 started and followed, 1 started but not followed yet, 2 not started.')
  assert.equal(o.outcomeSummary([r('failed')]), '1 not started.')
  assert.equal(o.outcomeSummary([]), 'Nothing was started.')
  assert.equal(o.startingProgress([r('following'), r('starting'), r('waiting')]), 'Starting session 2 of 3. The controller carries on if you close this.')
  assert.equal(o.startingProgress([r('following'), r('failed')]), 'Starting session 2 of 2. The controller carries on if you close this.')
})

test('a prompt the launch would refuse is caught before anything starts', () => {
  assert.equal(o.cleanPrompt('  a\r\nb\tc\rd  '), 'a\nb    c\nd')
  assert.equal(o.planBlocker([{ key: 'k', title: 'A', prompt: 'Line one\r\n\tindented' }], 5), '')
  assert.match(o.planBlocker([{ key: 'k', title: 'A', prompt: '- Add the endpoint' }], 5), /with a word, not a dash/)
  assert.match(o.planBlocker([{ key: 'k', title: 'A', prompt: 'Do it\u0000now' }], 5), /cannot be sent/)
  assert.match(o.planBlocker([{ key: 'k', title: 'A\u200Db', prompt: 'Do it' }], 5), /title of session 1/)
})

test('a limit must be a whole number in range', () => {
  assert.equal(o.wholeBetween(12, 1, 48), true)
  for (const bad of [1.5, 0, 49, NaN, '12', null, undefined]) assert.equal(o.wholeBetween(bad, 1, 48), false, String(bad))
})

test('the floor groups by the controller record first, then by goals that only name an outcome', () => {
  const g = (sessionId, text, state = 'active', attention = false) => ({ goal: { sessionId, text, state }, attention })
  const record = { id: 'o1', objective: 'Ship export', state: 'starting', sessions: [
    { key: 'a', title: 'API', state: 'following', note: '', sessionId: 's1' },
    { key: 'b', title: 'UI', state: 'unfollowed', note: '', sessionId: 's2' },
    { key: 'c', title: 'Docs', state: 'waiting', note: '' },
  ] }
  const rows = [g('s1', outcomeGoal('Ship export', 'API')), g('s9', outcomeGoal('Old outcome', 'Part'), 'needs_user', true), g('s8', 'Ordinary goal')]
  const groups = o.floorOutcomes([record], rows)
  assert.deepEqual(groups.map(x => [x.id, x.objective, x.rows.length]), [['o1', 'Ship export', 1], ['text:Old outcome', 'Old outcome', 1]])
  assert.equal(o.floorOutcomeLine(groups[0]), '3 sessions planned · starting · 1 following · 1 not followed')
  assert.equal(o.floorOutcomeLine(groups[1]), '1 session · 1 needs review')
  const settled = o.floorOutcomes([{ ...record, state: 'stopped', sessions: [record.sessions[0], { ...record.sessions[2], state: 'cancelled' }] }], rows)
  assert.equal(o.floorOutcomeLine(settled[0]), '2 sessions planned · 1 following · 1 not started')
})

test('a pipeline with criteria sends its verify stage on the heavy worker, where the server would put it', () => {
  const crew = { heavy: { tool: 'claude', model: 'opus' }, standard: { tool: 'codex', model: '' }, light: { tool: 'claude', model: 'haiku' } }
  assert.deepEqual(o.withVerify(['code', 'review', 'merge'], true), ['code', 'review', 'merge', 'verify'])
  assert.deepEqual(o.stagePlan(o.withVerify(['code', 'review', 'merge'], true), crew).map(stage => [stage.kind, stage.tier, stage.tool, stage.model]),
    [['code', 'standard', 'codex', ''], ['review', 'heavy', 'claude', 'opus'], ['verify', 'heavy', 'claude', 'opus'], ['merge', 'light', 'claude', 'haiku']])
  // None without criteria, none added twice, and none for a pipeline that only merges or has no stages, as the server does.
  assert.deepEqual(o.withVerify(['code'], false), ['code'])
  assert.deepEqual(o.withVerify(['verify', 'code'], true), ['verify', 'code'])
  assert.deepEqual(o.withVerify(['merge'], true), ['merge'])
  assert.deepEqual(o.withVerify([], true), [])
})

test('stages keep pipeline order and take the agent and model of their tier', () => {
  const crew = { heavy: { tool: 'claude', model: ' opus ' }, standard: { tool: 'codex', model: '' }, light: { tool: 'claude', model: 'haiku' } }
  assert.deepEqual(o.orderStages(['merge', 'code', 'bogus', 'plan']), ['plan', 'code', 'merge'])
  assert.deepEqual(o.stagePlan(['review', 'code', 'pr'], crew), [
    { kind: 'code', tool: 'codex', model: '', tier: 'standard' }, { kind: 'review', tool: 'claude', model: 'opus', tier: 'heavy' }, { kind: 'pr', tool: 'claude', model: 'haiku', tier: 'light' },
  ])
  // Each kind has a default tier: thinking stages heavy, building ones standard, shipping ones light.
  assert.deepEqual(o.STAGES.map(stage => [stage.kind, o.defaultTier(stage.kind)]), [['plan', 'heavy'], ['design', 'heavy'], ['code', 'standard'], ['review', 'heavy'], ['test', 'standard'], ['pr', 'light'], ['babysit', 'light'], ['verify', 'heavy'], ['merge', 'light']])
  // Gaffer's assessment puts a stage on another tier: it is done by that tier's agent, and the reason goes with it.
  const ratings = o.planRatings([{ kind: 'code', tier: 'heavy', tierWhy: ' Touches the ledger. ' }, { kind: 'review', tier: 'standard' }, { kind: 'pr', tier: 'enormous', tierWhy: 'ignored' }, { kind: 'test' }])
  assert.deepEqual(ratings, { tiers: { code: 'heavy', review: 'standard' }, whys: { code: 'Touches the ledger.', review: '' }, parts: {} })
  assert.deepEqual(o.stagePlan(['code', 'review', 'pr'], crew, true, ratings), [
    { kind: 'code', tool: 'claude', model: 'opus', tier: 'heavy', tierWhy: 'Touches the ledger.' }, { kind: 'review', tool: 'codex', model: '', tier: 'standard' }, { kind: 'pr', tool: 'claude', model: 'haiku', tier: 'light' },
  ])
  // An agent, model and effort a work order names for a stage, or a part of one, replace the tier's crew.
  const named = o.planRatings([{ kind: 'code', tier: 'heavy', tool: 'opencode', model: 'ollama-cloud/deepseek-v4.1-flash', effort: 'turbo' }, { kind: 'review', part: 'A', brief: 'x', tool: 'claude', model: '', effort: 'max' }, { kind: 'review', part: 'B', brief: 'y' }])
  assert.deepEqual(named.workers, { code: { tool: 'opencode', model: 'ollama-cloud/deepseek-v4.1-flash', effort: 'turbo' } })
  assert.deepEqual(named.parts.review.map(part => part.worker), [{ tool: 'claude', model: '', effort: 'max' }, undefined])
  assert.deepEqual(o.stagePlan(['code'], crew, true, named).map(stage => [stage.tool, stage.model, stage.effort]), [['opencode', 'ollama-cloud/deepseek-v4.1-flash', 'turbo']])
  // What the dialog says about one stage: the tier in force, its default, whether they differ, and Gaffer's reason.
  assert.deepEqual(o.stageTier('code', ratings), { tier: 'heavy', standard: 'standard', changed: true, by: 'gaffer', why: 'Touches the ledger.' })
  assert.deepEqual(o.stageTier('review', ratings), { tier: 'standard', standard: 'heavy', changed: true, by: 'gaffer', why: '' })
  assert.deepEqual(o.stageTier('pr', ratings), { tier: 'light', standard: 'light', changed: false, by: 'default', why: '' })
  assert.deepEqual(o.stageTier('merge', undefined), { tier: 'light', standard: 'light', changed: false, by: 'default', why: '' })
  // The person's own choice replaces Gaffer's and its reason; choosing the default puts the stage back.
  const mine = o.withTier(ratings, 'code', 'light')
  assert.deepEqual(mine, { tiers: { code: 'light', review: 'standard' }, whys: { review: '' }, parts: {} })
  assert.deepEqual(o.stageTier('code', mine), { tier: 'light', standard: 'standard', changed: true, by: 'you', why: '' })
  assert.deepEqual(o.withTier(mine, 'code', 'standard'), { tiers: { review: 'standard' }, whys: { review: '' }, parts: {} })
  assert.deepEqual(o.withTier(undefined, 'pr', 'bogus'), { tiers: {}, whys: {}, parts: {} })
  // What is sent keeps the person's tier and drops a reason that was for another.
  assert.equal(o.tierLabel('heavy'), 'Heavy')
  assert.deepEqual(o.CREW_TIERS.map(item => item.tier), ['heavy', 'standard', 'light'])
  // Every stage is a session of its own, whether or not the crew changes between them.
  assert.equal(o.sessionCount(o.stagePlan(o.DEFAULT_STAGES, crew)), o.DEFAULT_STAGES.length)
  const one = { tool: 'claude', model: '' }
  assert.equal(o.sessionCount(o.stagePlan(o.DEFAULT_STAGES, { heavy: one, standard: one, light: one })), o.DEFAULT_STAGES.length)
  assert.equal(o.sessionCount([]), 0)
  assert.equal(o.stageLabel('babysit'), 'Babysit')
})

test('a custom stage is shown by its name and identified by it', () => {
  assert.equal(o.stageName({ kind: 'custom', name: 'Audit' }), 'Audit')
  assert.equal(o.stageName({ kind: 'pr' }), 'PR')
  assert.equal(o.stageName({ kind: 'custom' }), 'custom')
  assert.equal(o.stageKey({ kind: 'custom', name: 'Audit' }), 'Audit')
  assert.equal(o.stageKey({ kind: 'pr' }), 'pr')
  assert.equal(o.stageKey({ kind: 'custom' }), 'custom')
  // A label the server returns as a plain string shows as itself.
  assert.equal(o.stageLabel('Audit'), 'Audit')
  // In a sentence a built-in stage is lower case and a custom name stays as written.
  assert.equal(o.stageInSentence({ kind: 'custom', name: 'API audit' }), 'API audit')
  assert.equal(o.stageInSentence({ kind: 'pr' }), 'pr')
  assert.equal(o.stageInSentence('API audit'), 'API audit')
  assert.equal(o.stageInSentence('merge'), 'merge')
  assert.equal(o.stageInSentence('Review'), 'review')
})

test('a pipeline track shows what is done, in hand, waiting on the person or failed', () => {
  const stages = [{ kind: 'code', tool: 'codex', state: 'done', summary: 'Committed.' }, { kind: 'review', tool: 'claude', model: 'opus', state: 'running' }, { kind: 'merge', tool: 'claude', state: 'pending' }]
  assert.deepEqual(o.track({ state: 'following', stage: 1, stages }).map(n => n.state), ['done', 'running', 'pending'])
  assert.deepEqual(o.track({ state: 'ready_to_merge', stage: 2, stages: [stages[0], { ...stages[1], state: 'done' }, stages[2]] }).map(n => n.state), ['done', 'done', 'waiting'])
  assert.deepEqual(o.track({ state: 'unfollowed', stage: 1, stages }).map(n => n.state), ['done', 'failed', 'pending'])
  assert.deepEqual(o.track({ state: 'done', stage: 2, stages: stages.map(s => ({ ...s, state: 'done' })) }).map(n => n.state), ['done', 'done', 'done'])
  assert.equal(o.track({ state: 'following', stage: 1, stages })[1].model, 'opus')
  // The tier that chose a stage's agent is on the track, with Gaffer's reason where the tier was its assessment.
  const rated = o.track({ state: 'following', stage: 0, stages: [{ kind: 'code', tool: 'claude', state: 'running', tier: 'heavy', tierWhy: 'Touches the ledger.' }, { kind: 'pr', tool: 'claude', state: 'pending', tier: 'light' }, { kind: 'merge', tool: 'claude', state: 'pending' }] })
  assert.deepEqual(rated.map(n => [n.tier, n.tierWhy]), [['Heavy', 'Touches the ledger.'], ['Light', ''], ['', '']])
  // Whether the choice was applied is said only for a stage that was checked, and a difference is never called confirmed.
  assert.equal(o.stageChoice(undefined), null)
  assert.equal(o.stageChoice({ tool: 'claude', model: 'opus', effort: 'high' }), null)
  assert.deepEqual(o.stageChoice({ tool: 'claude', model: 'opus', effort: 'high', choiceCheck: 'applied', appliedModel: 'opus', appliedEffort: 'high' }), { tone: 'good', label: 'Confirmed', text: 'The session is on opus · high effort, as chosen.' })
  assert.equal(o.stageChoice({ tool: 'claude', choiceCheck: 'applied', appliedModel: 'sonnet', appliedEffort: 'medium' }).text, 'The session is on sonnet · medium effort. The model and effort were left to the agent.')
  assert.equal(o.stageChoice({ tool: 'claude', effort: 'high', choiceCheck: 'applied', appliedModel: 'sonnet', appliedEffort: 'high' }).text, 'The session is on sonnet · high effort. The model was left to the agent.')
  const off = o.stageChoice({ tool: 'claude', model: 'opus', effort: 'high', choiceCheck: 'mismatch', appliedModel: 'opus', appliedEffort: 'low', choiceNote: 'You chose the effort high; the session is on low.' })
  assert.deepEqual([off.tone, off.label, off.text], ['bad', 'Not as chosen', 'You chose the effort high; the session is on low.'])
  assert.equal(o.stageChoice({ tool: 'claude', choiceCheck: 'unchecked', choiceNote: 'reet could not read back what this session is running: offline' }).label, 'Not checked')
  assert.equal(o.track({ state: 'following', stage: 1, stages: stages.map((s, i) => i === 1 ? { ...s, effort: 'high', choiceCheck: 'mismatch', choiceNote: 'x' } : s) })[1].choice.tone, 'bad')
  assert.equal(o.track({ state: 'following', stage: 1, stages })[1].choice, null)
  // An effort the agent does not offer was dropped before the start: the stage is confirmed, with the reason, and never shown as not applied.
  const reason = "You chose the effort high; Claude Code does not offer it for this model here, so the session was started on the agent's default effort."
  const dropped = { tool: 'claude', model: 'opus', effortNotOffered: 'high', choiceCheck: 'applied', appliedModel: 'opus', appliedEffort: 'medium', choiceNote: reason }
  assert.deepEqual(o.stageChoice(dropped), { tone: 'good', label: 'Confirmed', text: `${reason} The session reports opus · medium effort.` })
  assert.equal(o.stageChoice({ ...dropped, appliedEffort: undefined, choiceNote: undefined }).text, "You chose the effort high; the agent does not offer it for this model here, so the session was started on the agent's default effort. The session reports opus.")
  // A model left to the agent is still said to be; a model the session did not report is not named as one.
  assert.equal(o.stageChoice({ ...dropped, model: undefined }).text, `${reason} The session reports opus · medium effort. The model was left to the agent.`)
  assert.equal(o.stageChoice({ ...dropped, model: undefined, appliedModel: undefined }).text, `${reason} The session reports medium effort. The model was left to the agent.`)
  assert.equal(o.stageChoice({ ...dropped, appliedModel: undefined, appliedEffort: undefined }).text, reason)
  const node = o.track({ state: 'following', stage: 1, stages: stages.map((s, i) => i === 1 ? { ...s, ...dropped } : s) })[1]
  assert.deepEqual([node.effort, node.effortNotOffered, node.choice.tone, node.choice.text.startsWith(reason)], ['', 'high', 'good', true])
  assert.equal(o.track({ state: 'following', stage: 1, stages })[1].effortNotOffered, '')
  // Put on the nearest lower level offered, the stage says so without a note from the controller.
  const nearer = o.stageChoice({ tool: 'claude', model: 'opus', effort: 'high', effortNotOffered: 'max', choiceCheck: 'applied', appliedModel: 'opus', appliedEffort: 'high' })
  assert.equal(nearer.tone, 'good')
  assert.match(nearer.text, /started on high, the nearest level it offers/)
  assert.deepEqual(o.track({ state: 'following' }), [])
})

test('a pipeline badge says who has to act', () => {
  assert.deepEqual(o.pipelineStatus({ state: 'ready_to_merge' }, false), { label: 'Ready to merge', tone: 'you' })
  assert.deepEqual(o.pipelineStatus({ state: 'following' }, true), { label: 'Needs you', tone: 'you' })
  assert.deepEqual(o.pipelineStatus({ state: 'following' }, false), { label: 'Running', tone: 'busy' })
  assert.deepEqual(o.pipelineStatus({ state: 'done' }, true), { label: 'Done', tone: 'good' })
  assert.equal(o.pipelineStatus({ state: 'failed' }, false).tone, 'bad')
})

test('usage counts what Gaffer used, stage by stage, and says when a count is missing', () => {
  const done = (reviews, i, o, reported = true) => ({ state: 'done', reviews, inputTokens: i, outputTokens: o, usageReported: reported })
  const goal = { usedReviews: 2, inputTokens: 500, outputTokens: 100, usageReported: true }
  assert.deepEqual(o.pipelineUsage({ stages: [done(3, 1000, 200), { state: 'running' }] }, goal), { tokens: 1800, reviews: 5, reported: true })
  assert.deepEqual(o.pipelineUsage({ stages: [done(1, 0, 0, false)] }, goal), { tokens: 600, reviews: 3, reported: false })
  assert.deepEqual(o.pipelineUsage({ stages: [] }), { tokens: 0, reviews: 0, reported: false })
  assert.deepEqual(o.pipelineUsage({}, { ...goal, usedReviews: 0 }), { tokens: 0, reviews: 0, reported: false })
  const a = o.pipelineUsage({ stages: [done(3, 1000, 200)] }), b = o.pipelineUsage({})
  assert.deepEqual(o.outcomeUsage([a, b]), { tokens: 1200, reviews: 3, reported: true })
  assert.deepEqual(o.outcomeUsage([a], { inputTokens: 300, outputTokens: 80, usageReported: true }), { tokens: 1580, reviews: 3, reported: true })
  assert.deepEqual(o.outcomeUsage([b]), { tokens: 0, reviews: 0, reported: false })
  assert.equal(o.tokensText(a), '1,200')
  assert.equal(o.tokensText(b), 'None yet')
  assert.equal(o.tokensText({ tokens: 600, reviews: 3, reported: false }), '600+ (not all reported)')
  assert.equal(o.tokensText({ tokens: 0, reviews: 2, reported: false }), 'Not reported')
})

test('time left reads in words', () => {
  const now = 1_000_000_000
  assert.equal(o.timeLeft(now - 1, now), 'Ended')
  assert.equal(o.timeLeft(now + 45 * 60000, now), '45 min')
  assert.equal(o.timeLeft(now + (5 * 60 + 12) * 60000, now), '5 h 12 min')
  assert.equal(o.timeLeft(now + 72 * 3600000, now), '3 days')
})

test('sessions of a pipeline are marked with the stage they are doing', () => {
  const records = [{ id: 'o1', objective: 'Ship export', sessions: [
    { title: 'API', sessionId: 's2', stage: 1, stages: [{ kind: 'plan', sessionId: 's1' }, { kind: 'code', sessionId: 's2' }, { kind: 'review' }] },
    { title: 'Docs', sessionId: 's9' },
    { title: 'One agent', sessionId: 's5', stage: 1, stages: [{ kind: 'code', sessionId: 's5' }, { kind: 'test', sessionId: 's5' }] },
  ] }]
  const members = o.factoryMembers(records)
  assert.equal(o.factoryBadge(members.get('s1')), 'Factory · Plan 1 of 3')
  assert.equal(members.get('s1').current, false)
  assert.equal(o.factoryBadge(members.get('s2')), 'Factory · Code 2 of 3')
  assert.equal(members.get('s2').current, true)
  assert.equal(o.factoryBadge(members.get('s9')), 'Factory')
  assert.equal(o.factoryBadge(members.get('s5')), 'Factory · Test 2 of 2')
  assert.equal(members.get('unknown'), undefined)
  assert.equal(members.get('s2').pipeline, 'API')
})

test('the stages the Factory has finished with leave the session lists, while the pipeline in hand stays', () => {
  const records = [{ id: 'o1', objective: 'Ship export', sessions: [
    { key: 'a', title: 'API', state: 'following', sessionId: 's2', stage: 1, stages: [{ kind: 'plan', sessionId: 's1', state: 'done' }, { kind: 'code', sessionId: 's2', state: 'running' }, { kind: 'review', state: 'pending' }] },
    { key: 'b', title: 'Docs', state: 'done', sessionId: 's3', stage: 0, stages: [{ kind: 'code', sessionId: 's3', state: 'done' }] },
  ] }]
  const members = o.factoryMembers(records)
  const sessions = [{ id: 's1' }, { id: 's2' }, { id: 's3' }, { id: 'plain' }]
  assert.deepEqual(o.offFinishedFactory(sessions, members).map(s => s.id), ['s2', 'plain'])
  assert.deepEqual(o.offFinishedFactory(sessions, new Map()).map(s => s.id), ['s1', 's2', 's3', 'plain'], 'nothing read of the Factory keeps every session')
})

test('a tier\'s effort is sent with its stages', () => {
  const one = { tool: 'claude', model: 'opus' }
  const crew = { heavy: { ...one, effort: 'high' }, standard: { ...one, effort: '' }, light: { ...one, effort: 'low' } }
  assert.deepEqual(o.stagePlan(['design', 'code', 'merge'], crew), [
    { kind: 'design', tool: 'claude', model: 'opus', effort: 'high', tier: 'heavy' },
    { kind: 'code', tool: 'claude', model: 'opus', tier: 'standard' },
    { kind: 'merge', tool: 'claude', model: 'opus', effort: 'low', tier: 'light' },
  ])
  assert.equal(o.sessionCount(o.stagePlan(['design', 'code', 'merge'], crew)), 3)
  assert.equal(o.sessionCount(o.stagePlan(['plan', 'design', 'review'], crew)), 3)
})

test('a stage never carries an effort its machine does not report', () => {
  const efforts = tool => tool === 'claude' ? ['', 'low', 'high'] : ['']
  const plan = [
    { kind: 'code', tool: 'claude', model: '', effort: 'high' },
    { kind: 'review', tool: 'claude', model: '', effort: 'medium' },
    { kind: 'pr', tool: 'opencode', model: '', effort: 'low' },
    { kind: 'merge', tool: 'claude', model: '' },
  ]
  assert.deepEqual(o.withReportedEfforts(plan, efforts), [
    { kind: 'code', tool: 'claude', model: '', effort: 'high' },
    { kind: 'review', tool: 'claude', model: '' },
    { kind: 'pr', tool: 'opencode', model: '' },
    { kind: 'merge', tool: 'claude', model: '' },
  ])
  // A plan with nothing to drop is left as it is.
  const clean = [{ kind: 'code', tool: 'claude', model: '', effort: 'low' }]
  assert.equal(o.withReportedEfforts(clean, efforts)[0], clean[0])
})

test('every backup of a stage, not only the first, drops an effort its machine does not report', () => {
  const efforts = tool => tool === 'claude' ? ['', 'low', 'high'] : ['']
  const plan = [{
    kind: 'code', tool: 'claude', model: '', effort: 'high',
    backup: { tool: 'opencode', model: 'm1', effort: 'high' },
    moreBackups: [{ tool: 'claude', effort: 'medium' }, { tool: 'claude', effort: 'low' }, { tool: 'codex', model: 'm2', effort: 'high' }],
  }]
  assert.deepEqual(o.withReportedEfforts(plan, efforts), [{
    kind: 'code', tool: 'claude', model: '', effort: 'high',
    backup: { tool: 'opencode', model: 'm1' },
    moreBackups: [{ tool: 'claude' }, { tool: 'claude', effort: 'low' }, { tool: 'codex', model: 'm2' }],
  }])
  // Backups with nothing to drop leave the stage as it is.
  const clean = [{ kind: 'code', tool: 'claude', model: '', backup: { tool: 'claude', effort: 'low' }, moreBackups: [{ tool: 'opencode' }] }]
  assert.equal(o.withReportedEfforts(clean, efforts)[0], clean[0])
})

test('when what the machine offers is not known, every effort is sent as chosen, backups included', () => {
  const plan = [{
    kind: 'code', tool: 'claude', model: '', effort: 'high',
    backup: { tool: 'opencode', model: 'm1', effort: 'high' },
    moreBackups: [{ tool: 'codex', effort: 'medium' }],
  }]
  // The machine was not read, its read failed or it is gone: the controller drops an unoffered effort itself, so
  // nothing is stripped here on a guess.
  assert.equal(o.withReportedEfforts(plan, null), plan)
  assert.deepEqual(o.withReportedEfforts(plan, null), [{
    kind: 'code', tool: 'claude', model: '', effort: 'high',
    backup: { tool: 'opencode', model: 'm1', effort: 'high' },
    moreBackups: [{ tool: 'codex', effort: 'medium' }],
  }])
})

test('a Cline tier carries its billing source', () => {
  const crew = { heavy: { tool: 'cline', model: 'cline-pass/deepseek-v4', source: 'cline-pass' }, standard: { tool: 'cline', model: '' }, light: { tool: 'codex', model: '' } }
  assert.deepEqual(o.stagePlan(['review', 'code', 'pr'], crew), [
    { kind: 'code', tool: 'cline', model: '', tier: 'standard' }, { kind: 'review', tool: 'cline', model: 'cline-pass/deepseek-v4', provider: 'cline-pass', tier: 'heavy' }, { kind: 'pr', tool: 'codex', model: '', tier: 'light' },
  ])
  assert.equal(o.sessionCount(o.stagePlan(['plan', 'review'], crew)), 2)
  // A machine that did not negotiate a Cline source setting never has one sent for it.
  assert.deepEqual(o.stagePlan(['review'], crew, false), [{ kind: 'review', tool: 'cline', model: 'cline-pass/deepseek-v4', tier: 'heavy' }])
  const switched = { heavy: { tool: 'cline', model: 'cline-pass/deepseek-v4', source: 'cline-pass' }, standard: { tool: 'cline', model: 'cline-pass/deepseek-v4', source: 'cline' }, light: { tool: 'codex', model: '' } }
  assert.equal(o.sessionCount(o.stagePlan(['review', 'test'], switched)), 2)
})

test('agent usage is what agents reported, split by agent, and never a made-up zero', () => {
  const pieces = [
    { stages: [{ tool: 'claude', state: 'done', agentInputTokens: 1000, agentOutputTokens: 200, agentCachedTokens: 5000, agentUsageReported: true }, { tool: 'codex', state: 'running', agentInputTokens: 300, agentOutputTokens: 50, agentUsageReported: true, contextUsed: 170000, contextSize: 200000 }] },
    { stages: [{ tool: 'claude', state: 'running' }] },
  ]
  assert.deepEqual(o.pipelineAgentUsage(pieces[0]), { tokens: 1550, cached: 5000, reported: true })
  assert.equal(o.agentTokensText(o.pipelineAgentUsage(pieces[0])), '1,550 · 5,000 cached')
  assert.equal(o.agentTokensText(o.pipelineAgentUsage(pieces[1])), 'Not reported')
  const all = o.outcomeAgentUsage(pieces)
  assert.deepEqual(all.total, { tokens: 1550, cached: 5000, reported: true })
  assert.deepEqual(all.byAgent, [{ tool: 'claude', tokens: 1200 }, { tool: 'codex', tokens: 350 }])
  assert.equal(o.agentTokensText({ tokens: 2_400_000, cached: 0, reported: true }), '2.4M')
  assert.equal(o.agentTokensText({ tokens: 84_600, cached: 0, reported: true }), '85k')
  assert.deepEqual(o.contextLeft(pieces[0].stages[1]), { text: '15% · 30k of 200k', low: true })
  assert.deepEqual(o.contextLeft({ tool: 'claude', contextUsed: 20000, contextSize: 200000 }), { text: '90% · 180k of 200k', low: false })
  assert.deepEqual(o.contextLeft({ tool: 'claude', contextUsed: 500000, contextSize: 200000 }), { text: '0% · 0 of 200k', low: true })
  assert.deepEqual(o.contextLeft(pieces[1].stages[0]), { text: '', low: false })
  assert.deepEqual(o.contextLeft(undefined), { text: '', low: false })
})

test('a stage done again adds its earlier tokens to the totals and keeps them out of the agent rows', () => {
  const again = { tool: 'codex', state: 'running', agentInputTokens: 300, agentOutputTokens: 50, earlierInputTokens: 1000, earlierOutputTokens: 200, earlierCachedTokens: 40, agentUsageReported: true }
  assert.deepEqual(o.pipelineAgentUsage({ stages: [again] }), { tokens: 1550, cached: 40, reported: true })
  const all = o.outcomeAgentUsage([{ stages: [again, { tool: 'claude', state: 'done', agentInputTokens: 10, agentOutputTokens: 5, agentUsageReported: true }] }])
  assert.deepEqual(all.total, { tokens: 1565, cached: 40, reported: true })
  assert.deepEqual(all.byAgent, [{ tool: 'codex', tokens: 350 }, { tool: 'claude', tokens: 15 }, { tool: '', name: 'Earlier attempts', tokens: 1200 }])
  assert.ok(!o.outcomeAgentUsage([{ stages: [{ tool: 'claude', state: 'done', agentInputTokens: 10, agentUsageReported: true }] }]).byAgent.some(row => row.name))
})

test('a stage the person moved on is marked, and the agent line says how long it has been quiet', () => {
  const nodes = o.track({ state: 'following', stage: 2, stages: [
    { kind: 'plan', tool: 'opencode', state: 'done', closedBy: 'gaffer' },
    { kind: 'design', tool: 'opencode', state: 'done', closedBy: 'chat' },
    { kind: 'code', tool: 'opencode', state: 'running' },
  ] })
  assert.deepEqual(nodes.map(node => node.moved), [false, true, false])
  const now = 10 * 3600_000
  assert.equal(o.ago(now - 30_000, now), 'under a minute')
  assert.equal(o.ago(now - 7 * 60_000, now), '7 min')
  assert.equal(o.ago(now - 95 * 60_000, now), '1 h 35 min')
  assert.equal(o.ago(undefined, now), '')
  assert.deepEqual(o.agentActivity({ agentState: 'working', agentActiveAt: now - 2 * 60_000 }, now), { text: 'Working · last active 2 min ago', quiet: false })
  assert.deepEqual(o.agentActivity({ agentState: 'working', agentActiveAt: now - 20 * 60_000 }, now), { text: 'Working · last active 20 min ago', quiet: true })
  assert.deepEqual(o.agentActivity({ agentState: 'idle', agentActiveAt: now - 60_000 }, now), { text: 'Idle · last active 1 min ago', quiet: true })
  assert.deepEqual(o.agentActivity({ agentState: 'background', agentActiveAt: now - 60_000, agentHeldSince: now - 20 * 60_000 }, now), { text: 'Working in the background · stops waiting in 10 min', quiet: false })
  assert.deepEqual(o.agentActivity({ agentState: 'background', agentActiveAt: now - 31 * 60_000 }, now), { text: 'Working in the background · stops waiting soon', quiet: false })
  assert.deepEqual(o.agentActivity({ agentState: 'unwatched', agentActiveAt: now - 60_000 }, now), { text: 'Stopped waiting · work may still be running', quiet: true })
  assert.equal(o.heldStops('Claude Code', now - 12 * 60_000, now), 'Claude Code still has work running (turn ended 12 min ago); moving on stops it.')
  assert.equal(o.heldStops('Codex', undefined, now), 'Codex still has work running; moving on stops it.')
  assert.deepEqual(o.agentActivity(undefined, now), { text: '', quiet: false })
})

test('sending back starts on the stage in hand, or on the code when that stage does no work again', () => {
  const stages = kinds => kinds.map(kind => ({ kind }))
  assert.equal(o.sendBackStage(stages(['plan', 'code', 'review'])), 'review')
  assert.equal(o.sendBackStage(stages(['plan', 'code', 'pr', 'verify', 'merge'])), 'code')
  assert.equal(o.sendBackStage(stages(['code', 'verify'])), 'code')
  assert.equal(o.sendBackStage([{ kind: 'custom', name: 'Translate' }, { kind: 'merge' }]), 'Translate')
  assert.equal(o.sendBackStage(stages(['merge'])), 'merge')
  assert.equal(o.sendBackStage([]), '')
})

test('a pipeline that needs the person says why and offers what they can do, the likeliest first', () => {
  const ids = need => need.choices.map(choice => choice.id)
  const waiting = o.needsYou({ state: 'needs_user', note: 'n', waitingOnWorker: true }, undefined, false)
  assert.deepEqual(ids(waiting), ['answer']); assert.match(waiting.why, /waiting for your answer/)
  const failed = o.needsYou({ state: 'needs_user', note: 'Gaffer’s review did not complete (failed): Overloaded. It will not be repeated automatically; resume the goal to try again.', reviewFailed: true }, undefined, false)
  assert.deepEqual(ids(failed), ['retry', 'tell', 'move', 'restart', 'open']); assert.equal(failed.problem, true)
  // The card says what went wrong and that nothing retries by itself, without the note's own "resume the goal".
  assert.equal(failed.why, 'Gaffer’s review of this stage did not finish: Overloaded. It will not run again by itself.')
  assert.equal(o.needsYou({ state: 'needs_user', note: 'The Gaffer review was interrupted, cancelled or failed. It will not be repeated automatically.', reviewFailed: true }, undefined, false).why, 'The Gaffer review was interrupted, cancelled or failed. It will not be repeated automatically.')
  assert.deepEqual(ids(o.needsYou({ state: 'limit', note: 'The review budget is used.' }, undefined, false)), ['budget', 'move'])
  // An expired request's note names the button that is there, not "resume the goal", which no button says.
  assert.equal(o.needsYou({ state: 'needs_user', note: 'The working model’s request was closed before you answered it, and its turn stopped. Read what it asked in its session, then resume the goal: Gaffer reviews where it stopped and can set it going again.' }, undefined, false).why,
    'The working model’s request was closed before you answered it, and its turn stopped. Read what it asked in its session, then have Gaffer look again: Gaffer reviews where it stopped and can set it going again.')
  const idle = o.needsYou({ state: 'needs_user', note: 'long note', noStep: true }, undefined, true)
  assert.deepEqual(ids(idle), ['again', 'tell', 'move', 'restart', 'open']); assert.equal(idle.choices[2].label, 'Finish this stage'); assert.match(idle.why, /chose no next step/)
  const refused = o.needsYou({ state: 'needs_user', note: 'The provider declined to answer (a refusal, or its content filter), so Gaffer chose no next step and has stopped here. Tell the agent what to do next, resume the goal to have Gaffer look again, or choose another model in Gaffer settings.', noStep: true }, undefined, true)
  assert.deepEqual(ids(refused), ids(idle)); assert.match(refused.why, /^The provider declined to answer .* do next, have Gaffer look again, or choose/)
  const asked = o.needsYou({ state: 'needs_user', note: 'Gaffer needs your decision. Read its latest review.' }, 'Gaffer brought a question back to you.', false)
  assert.equal(asked.why, 'Gaffer brought a question back to you.'); assert.equal(asked.choices[0].primary, true); assert.equal(asked.choices[2].label, 'Move to next stage')
})
test('a reply to Gaffer is plain text within the byte limit', () => {
  assert.match(o.replyBlocker(''), /Write a reply/)
  assert.match(o.replyBlocker('   '), /Write a reply/)
  assert.equal(o.replyBlocker('Keep the export in one session.'), '')
  assert.equal(o.replyBlocker('Line one\n\tLine two'), '')
  assert.match(o.replyBlocker('é'.repeat(1001)), /within 2,000 bytes/)
  assert.match(o.replyBlocker('Do it\u0000now'), /cannot be sent/)
})

test('a reply carries only the summary, titles and stages of the proposal it answers', () => {
  const previous = o.previousPlan('  Two independent halves.  ', [
    { key: 'a', title: ' Export API ', prompt: 'Build it.', stages: ['code', 'pr'] },
    { key: 'b', title: ' ', prompt: 'Build the button.', stages: [] },
    { key: 'c', title: 'x'.repeat(81), prompt: 'Too long.', stages: ['test'] },
  ])
  assert.equal(previous.summary, 'Two independent halves.')
  assert.deepEqual(previous.sessions, [
    { title: 'Export API', stages: ['code', 'pr'] },
    { title: 'Session 2', stages: [] },
    { title: 'Session 3', stages: ['test'] },
  ])
})

test('a pipeline whose session was ended needs the person, with choices that do not need a live agent', () => {
  const ended = { key: 'a', title: 'Export API', state: 'following', sessionState: 'ended', sessionId: 's1', conversationId: 'c1', stage: 1, stages: [{ kind: 'plan', sessionId: 's0' }, { kind: 'code', sessionId: 's1' }] }
  assert.equal(o.sessionLost(ended), true)
  assert.equal(o.sessionLost({ ...ended, sessionState: 'running' }), false)
  assert.equal(o.sessionLost({ ...ended, sessionState: undefined }), false, 'a controller that does not say is not read as ended')
  assert.equal(o.sessionLost({ ...ended, state: 'done' }), false)
  assert.deepEqual(o.pipelineStatus(ended, false), { label: 'Needs you', tone: 'you' })
  const choices = o.sessionEndedChoices(false, false)
  assert.deepEqual(choices.choices.map(item => item.id), ['restart', 'move', 'stop', 'open']); assert.equal(choices.choices[0].primary, true)
  assert.deepEqual(o.sessionEndedChoices(true, true).choices.map(item => item.id), ['restart', 'move', 'stop'], 'a removed session cannot be read')
  assert.equal(o.sessionEndedChoices(true, true).choices[1].label, 'Finish this stage')
})
test('ending a session warns only while its pipeline still works in it, and its badge leads to that pipeline', () => {
  const record = { id: 'o1', objective: 'Ship it.', sessions: [
    { key: 'a', title: 'Export API', state: 'following', sessionId: 's1', stage: 1, stages: [{ kind: 'plan', sessionId: 's0' }, { kind: 'code', sessionId: 's1' }] },
    { key: 'b', title: 'Docs', state: 'done', sessionId: 's2', stage: 0, stages: [{ kind: 'code', sessionId: 's2' }] },
  ] }
  const members = o.factoryMembers([record])
  assert.equal(members.get('s1').working, true); assert.equal(members.get('s1').key, 'a')
  assert.equal(members.get('s0').working, false, 'an earlier stage’s own session is finished with')
  assert.equal(members.get('s2').working, false, 'a finished pipeline loses nothing')
  assert.match(o.factoryEndWarning(members.get('s1')), /doing the code stage of the Factory pipeline “Export API”\. Ending it leaves that pipeline with nothing working on it/)
  assert.match(o.factoryEndWarning(members.get('s1')), /choose below what happens to the outcome/)
  assert.match(o.factoryEndWarning(members.get('s1'), true), /^This session.*Removing it leaves that pipeline/)
  assert.match(o.factoryEndWarning(members.get('s1'), true), /worktree/)
  assert.equal(o.factoryEndWarning(members.get('s0')), ''); assert.equal(o.factoryEndWarning(members.get('s2')), ''); assert.equal(o.factoryEndWarning(undefined), '')
})
test('stopping a pipeline’s session defaults to deleting its outcome, and a saved choice overrides it', () => {
  assert.equal(o.FACTORY_SESSION_END_DEFAULT, 'delete')
  assert.equal(o.factorySessionEndModeOf(undefined), 'delete')
  assert.equal(o.factorySessionEndModeOf('anything else'), 'delete')
  for (const mode of ['leave', 'archive', 'delete']) assert.equal(o.factorySessionEndModeOf(mode), mode)
  assert.equal(o.factorySessionEndRequest('leave'), '')
  assert.equal(o.factorySessionEndRequest('archive'), 'archive')
  assert.equal(o.factorySessionEndRequest('delete'), 'delete')
})
test('token counts round up into millions instead of reading 1000k', () => {
  assert.equal(o.agentTokensText({ tokens: 999_700, cached: 0, reported: true }), '1.0M')
  assert.equal(o.agentTokensText({ tokens: 998_000, cached: 0, reported: true }), '998k')
})

test('the first choice is the recommended one, and Gaffer says which and why when its review advised', () => {
  // With no advice the fixed default leads and is the recommendation.
  const plain = o.needsYou({ state: 'needs_user', note: 'Gaffer needs your decision.' }, undefined, false)
  assert.deepEqual(plain.choices.map(c => [c.id, !!c.recommended, !!c.primary]), [['again', true, true], ['tell', false, false], ['move', false, false], ['restart', false, false], ['open', false, false]])
  // A stage whose agent is stuck can be run again in a new session; it is never the recommendation.
  assert.equal(plain.choices[3].label, 'Restart stage…')
  assert.equal(plain.recommend.by, 'default')
  // Gaffer's advice moves its choice to the front, with its reason and the instruction it would give.
  const advised = o.needsYou({ state: 'needs_user', note: 'n', advice: { choice: 'tell', why: 'The endpoint is untested.', text: 'Add tests for the export endpoint.' } }, undefined, false)
  assert.deepEqual(advised.choices.map(c => c.id), ['tell', 'again', 'move', 'restart', 'open'])
  assert.deepEqual(advised.choices.map(c => !!c.recommended), [true, false, false, false, false])
  assert.deepEqual(advised.choices.map(c => !!c.primary), [true, false, false, false, false])
  assert.deepEqual(advised.recommend, { by: 'gaffer', label: 'Tell the agent…', why: 'The endpoint is untested.', text: 'Add tests for the export endpoint.' })
  // Advice for a choice the person does not have here is ignored.
  assert.equal(o.needsYou({ state: 'limit', note: 'n', advice: { choice: 'tell', why: 'x', text: 'y' } }, undefined, false).recommend.by, 'default')
  // One choice is not a recommendation.
  assert.equal(o.needsYou({ state: 'needs_user', note: 'n', waitingOnWorker: true }, undefined, false).recommend, undefined)
  assert.equal(o.sessionEndedChoices(false, false).choices[0].recommended, true)
})

test('an outcome lists every decision waiting for the person, the merge included', () => {
  const stages = [{ kind: 'code', tool: 'claude', state: 'running' }, { kind: 'merge', tool: 'claude', state: 'pending' }]
  const record = { id: 'o1', sessions: [
    { key: 'a', title: 'API', state: 'following', conversationId: 'c1', sessionId: 's1', stage: 0, stages },
    { key: 'b', title: 'Button', state: 'following', conversationId: 'c2', sessionId: 's2', stage: 0, stages },
    { key: 'c', title: 'Docs', state: 'ready_to_merge', conversationId: 'c3', sessionId: 's3', stage: 1, stages },
    { key: 'd', title: 'Notes', state: 'following', conversationId: 'c4', sessionId: 's4', sessionState: 'ended', stage: 0, stages },
  ] }
  const goals = new Map([['c1', { attention: true, goal: { state: 'needs_user', note: 'Gaffer needs your decision.' } }], ['c2', { attention: false, goal: { state: 'active', note: '' } }]])
  const waiting = o.waitingDecisions(record, goals)
  assert.deepEqual(waiting.map(w => [w.piece.key, w.stage, w.need.choices[0].id]), [['a', 'Code', 'again'], ['c', 'Merge', 'merge'], ['d', 'Code', 'restart']])
  assert.match(waiting[1].need.why, /Nothing merges until you approve/)
  // A merge the gate held on a failing check says which.
  const held = 'Merge held. The check “lint” fails on commit 0123456789ab. Approve the merge again once that is put right, or send the pipeline back.'
  assert.equal(o.waitingDecisions({ sessions: [{ ...record.sessions[2], note: held }] }, goals)[0].need.why, held)
})

test('what Gaffer decided reads as a sentence, and a stage says when it has used its decisions', () => {
  assert.deepEqual(o.decisionText({ about: 'question', choice: 'move', why: 'w' }), { about: 'Gaffer’s review brought the stage back', did: 'Moved to the next stage' })
  assert.deepEqual(o.decisionText({ about: 'session_ended', choice: 'restart', why: 'w' }), { about: 'The stage’s session had ended', did: 'Ran the stage again in a new session' })
  assert.deepEqual(o.decisionText({ about: 'limit', choice: '', failed: true, why: 'w' }), { about: 'The stage had used its budget', did: 'Left to you' })
  assert.deepEqual(o.decisionText({ about: 'agent_question', choice: 'answer', why: 'w' }), { about: 'The agent asked a multiple-choice question', did: 'Answered it' })
  assert.equal(o.MAX_STAGE_DECISIONS, 3)
  // A stage Gaffer closed itself is told apart from one it handed over after a review and one the person moved on.
  const closed = o.track({ state: 'following', stage: 2, stages: [{ kind: 'code', tool: 'claude', state: 'done', closedBy: 'auto' }, { kind: 'review', tool: 'claude', state: 'done', closedBy: 'person' }, { kind: 'pr', tool: 'claude', state: 'running' }] })
  assert.deepEqual(closed.map(n => [n.auto, n.moved]), [[true, false], [false, true], [false, false]])
  // A merge GitHub already had was nobody's move.
  const [merged] = o.track({ state: 'done', stage: 0, stages: [{ kind: 'merge', tool: 'claude', state: 'done', closedBy: 'github' }] })
  assert.deepEqual([merged.merged, merged.controller, merged.moved], [true, false, false])
})

test('a tier’s backup goes with each of its stages, and one that is the first choice again is left out', () => {
  const one = { tool: 'claude', model: 'opus', effort: 'high' }
  const crew = { heavy: { ...one, backup: { tool: 'codex', model: ' gpt-strong ', effort: '' } }, standard: { tool: 'claude', model: '', backup: { tool: 'claude', model: '' } }, light: { tool: 'claude', model: '', backup: { tool: '', model: '' } } }
  const plan = o.stagePlan(['review', 'code', 'pr'], crew)
  assert.deepEqual(plan.map(stage => stage.backup), [undefined, { tool: 'codex', model: 'gpt-strong' }, undefined])
  assert.equal(o.BALANCE_LOW_PERCENT, 20)
  // The share is the person's to set, within bounds; anything that is not a number is the default.
  assert.deepEqual([35, '50', 2, 400, '', null, 'x', 19.6].map(o.balancePercent), [35, 50, 5, 90, 20, 20, 20, 20])
  assert.equal(o.track({ state: 'following', stage: 0, stages: [{ kind: 'code', tool: 'codex', state: 'running', balanced: 'Claude Code’s plan had 12% left.' }] })[0].balanced, 'Claude Code’s plan had 12% left.')
})

test('the crew saved in Gaffer settings is shown at open, tier by tier, or nothing when there is none', () => {
  const saved = { heavy: { tool: 'claude', model: ' opus ' }, standard: { tool: 'opencode', model: '' }, light: { tool: 'cline', model: 'deepseek/deepseek-v4' } }
  assert.deepEqual(o.savedCrewRows(saved), [
    { tier: 'heavy', label: 'Heavy', tool: 'claude', model: 'opus' },
    { tier: 'standard', label: 'Standard', tool: 'opencode', model: '' },
    { tier: 'light', label: 'Light', tool: 'cline', model: 'deepseek/deepseek-v4' },
  ])
  // A tier with no agent is not a saved setting, and no saved crew has nothing to show.
  assert.deepEqual(o.savedCrewRows({ heavy: { model: 'opus' }, standard: {}, light: { tool: ' ', model: 'x' } }), [])
  assert.deepEqual(o.savedCrewRows({}), [])
  assert.deepEqual(o.savedCrewRows(null), [])
  assert.deepEqual(o.savedCrewRows(undefined), [])
})

test('a split stage is sent as one entry for each part, on that part’s own tier', () => {
  const crew = { heavy: { tool: 'claude', model: 'opus' }, standard: { tool: 'claude', model: '' }, light: { tool: 'codex', model: 'small' } }
  const ratings = o.planRatings([
    { kind: 'code', part: 'Ledger query', brief: 'Write the query.', tier: 'heavy', tierWhy: 'Touches the ledger.' },
    { kind: 'code', part: 'Download button', brief: 'Add the button.', tier: 'light' },
    { kind: 'review' }, { kind: 'pr', tier: 'standard', tierWhy: 'A long description.' },
  ])
  assert.deepEqual(Object.keys(ratings.parts), ['code'])
  assert.deepEqual(ratings.tiers, { pr: 'standard' })
  const plan = o.stagePlan(['code', 'review', 'pr'], crew, true, ratings)
  assert.deepEqual(plan.map(s => [s.kind, s.part ?? '', s.tier, s.tool, s.tierWhy ?? '']), [
    ['code', 'Ledger query', 'heavy', 'claude', 'Touches the ledger.'], ['code', 'Download button', 'light', 'codex', ''], ['review', '', 'heavy', 'claude', ''], ['pr', '', 'standard', 'claude', 'A long description.'],
  ])
  assert.equal(plan[0].brief, 'Write the query.')
  assert.equal(o.sessionCount(plan), 4)
  // The person can change a part, which drops Gaffer's reason for its tier, and removing down to one part ends the split.
  const edited = o.withPart(ratings, 'code', 0, { tier: 'standard' })
  assert.deepEqual([edited.code[0].tier, edited.code[0].why], ['standard', undefined])
  assert.deepEqual(o.withPart(ratings, 'code', 1, null), {})
  assert.deepEqual(o.withoutParts(ratings, 'code'), {})
  // On the card each part is its own step, named, with a key of its own.
  const nodes = o.track({ state: 'following', stage: 1, stages: [{ kind: 'code', part: 'Ledger query', tool: 'claude', state: 'done' }, { kind: 'code', part: 'Download button', tool: 'codex', state: 'running' }, { kind: 'review', tool: 'claude', state: 'pending' }] })
  assert.deepEqual(nodes.map(n => [n.key, n.label, n.state]), [['code:0', 'Code: Ledger query', 'done'], ['code:1', 'Code: Download button', 'running'], ['review:2', 'Review', 'pending']])
})

test('a stage can be split by hand, and its parts need names and briefs before they are sent', () => {
  const two = o.withNewPart({ tiers: { code: 'heavy' } }, 'code')
  assert.deepEqual(two.code, [{ title: 'Part 1', brief: '', tier: 'heavy' }, { title: 'Part 2', brief: '', tier: 'heavy' }])
  const three = o.withNewPart({ parts: two }, 'code')
  assert.equal(three.code.length, 3)
  // At most four, and never the pull request, babysitting or merge.
  assert.equal(o.withNewPart({ parts: { code: [1, 2, 3, 4].map(n => ({ title: `P${n}`, brief: 'b', tier: 'standard' })) } }, 'code').code.length, 4)
  assert.deepEqual(o.withNewPart(undefined, 'merge'), {})
  assert.equal(o.stageTakesParts('review'), true)
  const item = { title: 'Export', stages: ['code', 'pr'], parts: two }
  assert.match(o.partsBlocker([item]), /Give every part of the code stage of “Export” a name and a brief/)
  const filled = { ...item, parts: { code: two.code.map((part, n) => ({ ...part, brief: `Do ${n}.` })) } }
  assert.equal(o.partsBlocker([filled]), '')
  assert.match(o.partsBlocker([{ ...filled, parts: { code: filled.parts.code.map(part => ({ ...part, title: 'Same' })) } }]), /have the same name/)
})

test('a tier’s backups are sent in order, without repeats, and a Cline backup carries its source', () => {
  const crew = { heavy: { tool: 'claude', model: 'opus', backup: { tool: 'codex', model: 'big' }, more: [{ tool: 'cline', model: '', source: 'openrouter' }, { tool: 'codex', model: 'big' }, { tool: 'claude', model: 'opus' }] }, standard: { tool: 'claude', model: '' }, light: { tool: 'claude', model: '', backup: { tool: '', model: '' }, more: [{ tool: 'codex', model: '' }] } }
  const plan = o.stagePlan(['review', 'pr'], crew)
  assert.deepEqual(plan[0].backup, { tool: 'codex', model: 'big' })
  assert.deepEqual(plan[0].moreBackups, [{ tool: 'cline', provider: 'openrouter' }])
  // A first backup left empty does not hide the one after it.
  assert.deepEqual([plan[1].backup, plan[1].moreBackups], [{ tool: 'codex' }, undefined])
  assert.equal(o.MAX_BACKUPS, 3)
})

test('an objective of paragraphs is named in one short line', () => {
  assert.equal(o.short('Ship CSV export.'), 'Ship CSV export.')
  const long = o.short(`First paragraph ${'word '.repeat(30)}\n\nSecond paragraph.`)
  assert.equal(long.length, 80)
  assert.ok(long.endsWith('…'))
  assert.ok(!long.includes('\n'))
})

test('a worker usage limit offers the configured backup and ignores older review advice', () => {
  const piece = { key: 'a', title: 'Code', state: 'following', sessionId: 's', conversationId: 'c', stages: [{ kind: 'code', nextUsageBackup: 'OpenCode (paid/backup)' }] }
  const goal = { state: 'needs_user', note: 'Gaffer needs your decision.', advice: { choice: 'again', why: 'Nothing to decide.' } }
  const goals = new Map([['c', { goal, attention: true, workerUsageLimited: true, reason: 'The working model reached its usage or credit limit.' }]])
  const [waiting] = o.waitingDecisions({ sessions: [piece] }, goals)
  assert.equal(waiting.kind, 'usage_limit')
  assert.match(waiting.need.why, /usage limit/)
  assert.equal(waiting.need.recommend.by, 'default')
  assert.deepEqual(waiting.need.choices.map(({ id, label }) => [id, label]), [
    ['backup', 'Continue with the backup'],
    ['replace-worker', 'Choose another model…'],
  ])
  delete piece.stages[0].nextUsageBackup
  assert.deepEqual(o.waitingDecisions({ sessions: [piece] }, goals)[0].need.choices.map(choice => choice.id), ['replace-worker'])
})

test('a usage limit says which agent ran out and what happened before, and leaves what the buttons do to the buttons', () => {
  const stage = { kind: 'code', tool: 'claude', model: 'opus', nextUsageBackup: 'OpenCode (paid/backup)', nextUsageBackupState: 'available' }
  const piece = { key: 'a', title: 'Code', state: 'following', sessionId: 's', conversationId: 'c', stages: [stage] }
  const goals = new Map([['c', { goal: { state: 'needs_user', note: 'n' }, attention: true, workerUsageLimited: true }]])
  const why = () => o.waitingDecisions({ sessions: [piece] }, goals)[0].need.why
  assert.equal(why(), 'Claude Code (opus) reached its usage limit on the code stage. The backup is OpenCode (paid/backup). Either choice carries on in the same folder and branch.')
  // Backups the machine lacks are named, so the one offered in their place is chosen knowingly.
  stage.nextUsageBackupLacks = ['Codex (gpt)', 'Cline']
  assert.equal(why(), 'Claude Code (opus) reached its usage limit on the code stage. Codex (gpt) and Cline are not set up on this stage’s machine, so the next backup is OpenCode (paid/backup). Either choice carries on in the same folder and branch.')
  delete stage.nextUsageBackupLacks
  // A backup whose machine was not asked is only the saved one: it is not called the backup.
  delete stage.nextUsageBackupState
  assert.equal(why(), 'Claude Code (opus) reached its usage limit on the code stage. The saved backup is OpenCode (paid/backup). Either choice carries on in the same folder and branch.')
  stage.nextUsageBackupState = 'available'
  // No backup configured: it says so and names the one action.
  delete stage.nextUsageBackup
  assert.equal(why(), 'Claude Code (opus) reached its usage limit on the code stage. No backup is saved for this stage; choose another model to carry on in the same folder and branch.')
  stage.backup = { tool: 'opencode' }
  assert.match(why(), /No backup is left for this stage; choose another model/)
  // Another model already took over (a backup or the person's choice): say only that, and where the stage started.
  Object.assign(stage, { tool: 'opencode', model: 'paid/backup', usageFailover: true, first: { tool: 'claude', model: 'opus' } })
  assert.equal(why(), 'OpenCode (paid/backup) reached its usage limit on the code stage. Another model already took over on this stage after a usage limit; it started on Claude Code (opus). No backup is left for this stage; choose another model to carry on in the same folder and branch.')
  // An agent that is not known is the worker.
  const bare = { key: 'b', title: 'B', state: 'following', sessionId: 's', conversationId: 'c', stages: [{ kind: 'review', nextUsageBackup: 'Codex', nextUsageBackupState: 'available' }] }
  assert.equal(o.waitingDecisions({ sessions: [bare] }, goals)[0].need.why, 'The worker reached its usage limit on the review stage. The backup is Codex. Either choice carries on in the same folder and branch.')
})

test('acceptance criteria: empty rows are dropped, each is one line, and the limits are the contract’s', () => {
  assert.deepEqual(o.cleanCriteria(['  The export\n downloads  as CSV. ', '', '   ']), ['The export downloads as CSV.'])
  assert.deepEqual(o.cleanCriteria(undefined), [])
  assert.equal(o.criteriaBlocker(['One', '', 'Two']), '')
  assert.equal(o.criteriaBlocker(Array.from({ length: 10 }, (_, n) => `c${n}`)), '')
  // Blank rows are never counted against the ten.
  assert.equal(o.criteriaBlocker([...Array.from({ length: 10 }, (_, n) => `c${n}`), '', '']), '')
  assert.match(o.criteriaBlocker(Array.from({ length: 11 }, (_, n) => `c${n}`), '“Export”'), /Keep the acceptance criteria for “Export” to 10 or fewer\./)
  assert.equal(o.criteriaBlocker(['é'.repeat(120)]), '')
  assert.equal(o.criteriaBlocker(['é'.repeat(121)]), 'Shorten criterion 1 to 240 bytes.')
  assert.equal(o.criteriaBlocker(['ok', 'x'.repeat(241)], '“A”'), 'Shorten criterion 2 for “A” to 240 bytes.')
})

test('a plan with a criterion over the limit cannot be approved, and one with criteria or none can', () => {
  const base = { key: 'a', title: 'Export', prompt: 'Do it. Do not merge.' }
  assert.equal(o.planBlocker([{ ...base, criteria: ['Passes the tests.'] }], 5), '')
  assert.equal(o.planBlocker([{ ...base }], 5), '')
  assert.match(o.planBlocker([{ ...base, criteria: ['x'.repeat(241)] }], 5), /Shorten criterion 1 for “Export” to 240 bytes/)
})

test('a pipeline in delivery review waits for the person, with its own word, tone and stage mark', () => {
  assert.deepEqual(o.pipelineStatus({ state: 'delivery_review' }, false), { label: 'Delivery review', tone: 'you' })
  assert.deepEqual(o.pipelineStatus({ state: 'delivery_review', gafferUntil: 1 }, true), { label: 'Waiting for checks', tone: 'busy' })
  // Remote sessions off: nobody decides it, within Gaffer's hour or after it. The words are the controller's own.
  const off = readFileSync(new URL('../../../internal/gaffer/outcome_verify.go', import.meta.url), 'utf8').match(/const gafferOffNote = "(.+)"/)[1]
  for (const gafferUntil of [1, undefined]) assert.deepEqual(o.pipelineStatus({ state: 'delivery_review', gafferUntil, note: off }, true), { label: 'Remote sessions off', tone: 'idle' })
  assert.deepEqual(o.pipelineStatus({ state: 'ready_to_merge' }, false), { label: 'Ready to merge', tone: 'you' })
  const piece = { key: 'a', title: 'A', state: 'delivery_review', stage: 1, stages: [{ kind: 'code', tool: 'claude', state: 'done' }, { kind: 'review', tool: 'claude', state: 'running' }] }
  assert.deepEqual(o.track(piece).map(node => node.state), ['done', 'waiting'])
  assert.equal(o.outcomeFinished({ state: 'settled', sessions: [piece] }), false)
  assert.equal(o.outcomeSummary([{ state: 'delivery_review' }, { state: 'following' }]), 'Reet. Gaffer owns this outcome: 2 started and followed.')
  const members = o.factoryMembers([{ id: 'o', objective: 'x', sessions: [{ key: 'a', state: 'delivery_review', title: 'A', sessionId: 's', stage: 0, stages: [{ kind: 'code', sessionId: 's' }] }] }])
  assert.equal(members.get('s').working, true)
})

test('a delivery review says its status from the outcome list alone, and offers to review it', () => {
  assert.equal(o.deliveryWhy({ criteria: [{}, {}, {}] }), 'Delivery review · 3 criteria')
  assert.equal(o.deliveryWhy({ criteria: [{}] }), 'Delivery review · 1 criterion')
  assert.equal(o.deliveryWhy({ criteria: [{}, {}], deliveries: [{ decision: 'send_back' }] }), 'Delivery review · 2 criteria · sent back once before')
  assert.equal(o.deliveryWhy({ criteria: [{}], deliveries: [{ decision: 'send_back' }, { decision: 'send_back' }, { decision: 'accept' }] }), 'Delivery review · 1 criterion · sent back twice before')
  assert.equal(o.deliveryWhy({ criteria: [{}], deliveries: [{ decision: 'accept' }] }), 'Delivery review · 1 criterion')
  const piece = { key: 'a', title: 'Export API', state: 'delivery_review', stage: 2, criteria: [{ id: '1' }, { id: '2' }, { id: '3' }], stages: [{ kind: 'code' }, { kind: 'review' }, { kind: 'test' }] }
  const [decision] = o.waitingDecisions({ sessions: [piece] }, new Map())
  assert.equal(decision.kind, 'delivery')
  assert.equal(decision.need.why, 'Delivery review · 3 criteria')
  assert.deepEqual(decision.need.choices.map(choice => [choice.id, choice.label, !!choice.primary]), [['review', 'Review delivery', true], ['open', 'Open the session', false]])
  assert.equal(o.deliveryHref('oo', 'a'), '/factory?pipeline=oo.a&review=1')
  assert.equal(o.deliveryAnchor('oo', 'a'), 'delivery-oo-a')
})

test('a pipeline that came back to review after acceptance says so, and what it is waiting for', () => {
  const note = 'Delivery review. The work changed after you accepted it: a new commit arrived, the criteria were reworded, or the commit could not be read. Nothing merges until you accept what is there now.'
  assert.equal(o.changedAfterAccept(note), true)
  assert.equal(o.changedAfterAccept('Waiting for your delivery review.'), false)
  assert.equal(o.changedAfterAccept(undefined), false)
  assert.equal(o.deliveryWhy({ criteria: [{}, {}, {}], note }), 'Delivery review · changed after you accepted it · 3 criteria')
  const piece = { key: 'a', title: 'A', state: 'delivery_review', note, criteria: [{}, {}, {}], stages: [{ kind: 'code' }] }
  assert.equal(o.waitingDecisions({ sessions: [piece] }, new Map())[0].need.why, 'Delivery review · changed after you accepted it · 3 criteria')
})

test('a revised plan keeps the criteria typed for its pipelines, by title and then by place', () => {
  const typed = [{ title: 'Export API', criteria: ['Downloads as CSV.'] }, { title: 'Docs' }, { title: 'Importer', criteria: ['Retries twice.'] }]
  assert.deepEqual(o.carryCriteria(typed, ' Importer ', 0), { criteria: ['Retries twice.'] })
  assert.deepEqual(o.carryCriteria(typed, 'Export, end to end', 0), { criteria: ['Downloads as CSV.'] })
  assert.deepEqual(o.carryCriteria(typed, 'Something new', 1), {})
  // Reordered: a pipeline that had no criteria keeps none, whatever now sits where it was.
  assert.deepEqual(o.carryCriteria(typed, 'Docs', 0), {})
  assert.deepEqual(o.carryCriteria(typed, 'Docs', 2), {})
  assert.deepEqual(o.carryCriteria(typed, 'Something new', 7), {})
  const copy = o.carryCriteria(typed, 'Export API', 0)
  copy.criteria.push('x')
  assert.deepEqual(typed[0].criteria, ['Downloads as CSV.'])
})

test('per-stage worker and skill overrides shape stagePlan without leaking tier backups or altering untouched stages', () => {
  const crew = {
    heavy: { tool: 'claude', model: 'opus', effort: 'high', backup: { tool: 'codex', model: 'gpt' } },
    standard: { tool: 'codex', model: 'gpt', effort: 'medium', backup: { tool: 'opencode', model: '' } },
    light: { tool: 'opencode', model: 'fast' },
  }
  const workers = o.withStageWorker(undefined, 'code', { tool: 'claude', model: 'sonnet', effort: 'high' })
  const skills = o.withStageSkills({ skills: o.withStageSkills(undefined, 'code', ['lib:a']) }, 'review', [])
  const plan = o.stagePlan(['code', 'review', 'pr'], crew, true, { workers, skills })
  assert.deepEqual(plan[0], { kind: 'code', tool: 'claude', model: 'sonnet', effort: 'high', tier: 'standard', skills: ['lib:a'] })
  assert.deepEqual(plan[1], { kind: 'review', tool: 'claude', model: 'opus', effort: 'high', tier: 'heavy', backup: { tool: 'codex', model: 'gpt' }, skills: [] })
  assert.equal('skills' in plan[2], false)
  // Clearing returns to tier and automatic skills.
  const cleared = o.stagePlan(['code'], crew, true, { workers: o.withStageWorker({ workers }, 'code', null), skills: o.withStageSkills({ skills }, 'code', null) })
  assert.equal(cleared[0].tool, 'codex')
  assert.equal('skills' in cleared[0], false)
  // Split stage parts can each hold their own worker and explicit skills.
  const parts = {
    code: [
      { title: 'API', brief: 'Build API.', tier: 'standard', worker: { tool: 'claude', model: 'sonnet', effort: 'high' }, skills: ['lib:a'] },
      { title: 'UI', brief: 'Build UI.', tier: 'standard' },
    ],
  }
  const split = o.stagePlan(['code'], crew, true, { parts })
  assert.equal(split[0].tool, 'claude')
  assert.equal(split[0].backup, undefined)
  assert.deepEqual(split[0].skills, ['lib:a'])
  assert.equal(split[1].tool, 'codex')
  assert.equal('skills' in split[1], false)
})

test('pathwayStageOverridesPayload scopes overrides by pathway and stage identity across switches and reorders', () => {
  const pwA = { id: 'pw-a', stages: [{ kind: 'code' }, { kind: 'review' }, { kind: 'custom', name: 'Audit' }] }
  const pwB = { id: 'pw-b', stages: [{ kind: 'review' }, { kind: 'code' }] }
  const pwAReordered = { id: 'pw-a', stages: [{ kind: 'custom', name: 'Audit' }, { kind: 'code' }, { kind: 'review' }] }
  assert.equal(o.pathwayStageOverridesPayload(undefined, pwA, true, null), undefined)
  let ov = o.withPathwayOverride(undefined, o.pathwayStageKey('pw-a', { kind: 'code' }), { worker: { tool: 'claude', model: 'opus', effort: 'max' }, skills: [] })
  ov = o.withPathwayOverride(ov, o.pathwayStageKey('pw-a', { kind: 'custom', name: 'Audit' }), { skills: ['lib:a'] })
  const sent = o.pathwayStageOverridesPayload(ov, pwA, true, tool => tool === 'claude' ? ['', 'low', 'high'] : [''])
  assert.deepEqual(sent, [
    { index: 0, tool: 'claude', model: 'opus', skills: [] },
    { index: 2, skills: ['lib:a'] },
  ])
  // Switching to pathway B does not leak pathway A's overrides.
  assert.equal(o.pathwayStageOverridesPayload(ov, pwB, true, null), undefined)
  // Reordering stages inside pathway A follows stage identity, not bare index.
  assert.deepEqual(o.pathwayStageOverridesPayload(ov, pwAReordered, true, tool => tool === 'claude' ? ['', 'low', 'high'] : ['']), [
    { index: 0, skills: ['lib:a'] },
    { index: 1, tool: 'claude', model: 'opus', skills: [] },
  ])
  ov = o.withPathwayOverride(ov, o.pathwayStageKey('pw-a', { kind: 'code' }), { worker: null, skills: null })
  ov = o.withPathwayOverride(ov, o.pathwayStageKey('pw-a', { kind: 'custom', name: 'Audit' }), { skills: null })
  assert.equal(o.pathwayStageOverridesPayload(ov, pwA, true, null), undefined)
})

test('matchedStageSkills matches standard, custom and split stage parts from checkGafferOutcome', () => {
  const checked = {
    pipelines: [{
      title: 'Export',
      stages: [
        { stage: 'code', part: 'API', skills: [{ id: 'a', name: 'A' }] },
        { stage: 'code', part: 'UI', skills: [] },
        { stage: 'review', skills: [{ id: 'b', name: 'B' }] },
      ],
    }],
  }
  assert.deepEqual(o.matchedStageSkills(checked, 0, 'code', 'API'), [{ id: 'a', name: 'A' }])
  assert.deepEqual(o.matchedStageSkills(checked, 0, 'code', 'UI'), [])
  assert.deepEqual(o.matchedStageSkills(checked, 0, 'review'), [{ id: 'b', name: 'B' }])
})

test('what still comes to the person leaves out what the run does by itself', () => {
  assert.equal(o.stillYours(false, false), 'Merges, approvals and questions that need your own words still come to you.')
  assert.equal(o.stillYours(true, false), 'Merges and questions that need your own words still come to you.')
  assert.equal(o.stillYours(true, true), 'Questions that need your own words still come to you.')
})

test('a run is on YOLO only with both switches, and a stage’s own mode wins', () => {
  assert.equal(o.runMode({ yolo: true, automation: true }), 'yolo')
  assert.equal(o.runMode({}), 'ask')
  assert.equal(o.runModeLabel({ yolo: true }), 'Partly YOLO')
  assert.equal(o.stageOnYolo({ yolo: true, automation: true }, {}), true)
  assert.equal(o.stageOnYolo({ yolo: true, automation: true }, { stageMode: 'ask' }), false)
  assert.equal(o.stageOnYolo({}, { stageMode: 'yolo' }), true)
  assert.equal(o.stageOnYolo({ yolo: true }, undefined), true)
  assert.equal(o.stageOnYolo({ automation: true }, undefined), false)
})

test('a session of a pipeline an outside agent controls carries that agent\'s name, and others carry none', () => {
  const piece = { key: 'a', state: 'following', title: 'A', sessionId: 's', stage: 0, stages: [{ kind: 'code', sessionId: 's' }] }
  assert.equal(o.factoryMembers([{ id: 'o', objective: 'x', controllerId: 7, controllerName: 'Night agent', sessions: [piece] }]).get('s').controller, 'Night agent')
  assert.equal(o.factoryMembers([{ id: 'o', objective: 'x', controllerId: 7, sessions: [piece] }]).get('s').controller, 'Your agent')
  assert.equal('controller' in o.factoryMembers([{ id: 'o', objective: 'x', sessions: [piece] }]).get('s'), false)
})

test('a session names the outside agent at work in it: its outcome\'s controller, else the one that last sent it an instruction', () => {
  const piece = { key: 'a', state: 'following', title: 'A', sessionId: 's', stage: 0, stages: [{ kind: 'code', sessionId: 's' }] }
  const member = o.factoryMembers([{ id: 'o', objective: 'x', controllerId: 7, controllerName: 'Night agent', controllerClient: 'claude-code 2.1', sessions: [piece] }]).get('s')
  assert.equal(member.controllerClient, 'claude-code 2.1')
  assert.deepEqual(o.sessionAgent(member, { drivenBy: 'Day agent' }), { name: 'Night agent', client: 'claude-code 2.1' })
  assert.deepEqual(o.sessionAgent(undefined, { drivenBy: 'Day agent', drivenByClient: 'codex 0.9' }), { name: 'Day agent', client: 'codex 0.9' })
  assert.equal(o.sessionAgent(undefined, {}), undefined)
  const own = o.factoryMembers([{ id: 'o', objective: 'x', sessions: [piece] }]).get('s')
  assert.equal(o.sessionAgent(own, {}), undefined)
})

test('startsOn shows what a stage starts on and says when the check answers a choice differently', () => {
  const checked = { stage: 'code', skills: [], agent: 'opencode', model: 'cheap/coder', effort: 'high' }
  // A blank model and effort show the starred defaults the controller fills in.
  assert.deepEqual(o.startsOn({ tool: 'opencode', model: '' }, checked), { tool: 'opencode', model: 'cheap/coder', effort: 'high', filled: { tool: false, model: true, effort: true }, changed: '' })
  // The same choice is no change.
  assert.equal(o.startsOn({ tool: 'opencode', model: 'cheap/coder', effort: 'high' }, checked).changed, '')
  // A choice the check answers differently is said, and what starts is shown.
  const moved = o.startsOn({ tool: 'opencode', model: 'deep/reviewer', effort: 'low' }, checked)
  assert.equal(moved.model, 'cheap/coder')
  assert.equal(moved.changed, 'Starts on cheap/coder instead of deep/reviewer, high instead of low.')
  assert.equal(o.startsOn({ tool: 'opencode', effort: 'low' }, { ...checked, effort: undefined }).changed, 'Starts on its default instead of low.')
  // No check, or a check from a controller that names no agent, leaves the choice alone.
  assert.deepEqual(o.startsOn({ tool: 'claude', model: '' }, undefined), { tool: 'claude', model: '', effort: '', filled: { tool: false, model: false, effort: false }, changed: '' })
  assert.equal(o.startsOn({ tool: 'claude' }, { stage: 'code', skills: [] }).tool, 'claude')
  assert.equal(o.checkedStage({ pipelines: [{ title: 'A', stages: [checked] }] }, 0, 'code'), checked)
})

test('a pipeline starts after one above it, or one already in the outcome', () => {
  const rows = [{ key: 'k1', title: ' Export ', prompt: '' }, { key: 'k2', title: 'Docs', prompt: '', after: 'k1' }, { key: 'k3', title: 'Help', prompt: '', after: 'k4' }, { key: 'k4', title: '', prompt: '' }]
  assert.deepEqual(o.afterChoices(rows, 0), [])
  assert.deepEqual(o.afterChoices(rows, 1, [{ key: 'a', title: 'Import' }]), [{ id: 'in:a', title: 'Import' }, { id: 'k1', title: 'Export' }])
  assert.equal(o.afterTitle(rows, 1), 'Export')
  // One below it, or one removed since, holds nothing back.
  assert.equal(o.afterTitle(rows, 2), '')
  assert.equal(o.afterTitle(rows.slice(1), 0), '')
})

test('a reply’s plan keeps what starts after what, where both titles are still there', () => {
  const old = [{ key: 'k1', title: 'Export', prompt: '' }, { key: 'k2', title: 'Docs', prompt: '', after: 'k1' }]
  const next = titles => titles.map((title, at) => ({ key: `n${at}`, title, prompt: '' }))
  assert.deepEqual(o.carryAfter(old, next(['Export', 'New', 'Docs'])).map(row => row.after), [undefined, undefined, 'n0'])
  assert.deepEqual(o.carryAfter(old, next(['Docs', 'Export'])).map(row => row.after), [undefined, undefined])
  assert.deepEqual(o.carryAfter(old, next(['Docs'])).map(row => row.after), [undefined])
})

test('a launch phase reads the controller state and note, and colours it from the shared status palette', () => {
  const at = (state, note = '', vm) => ({ state, note, ...(vm ? { vm: { state: vm } } : {}) })
  assert.equal(o.outcomeLaunchPhase(at('waiting')), 'queued')
  assert.equal(o.outcomeLaunchPhase(at('starting', 'Waiting for a microVM place: this machine holds no more.')), 'vm-wait')
  assert.equal(o.outcomeLaunchPhase(at('starting', "Making this pipeline's microVM…")), 'vm')
  assert.equal(o.outcomeLaunchPhase(at('starting', 'Starting the session…', 'ready')), 'session')
  assert.equal(o.outcomeLaunchPhase(at('starting', 'Preparing', 'preparing')), 'vm')
  assert.equal(o.outcomeLaunchPhase(at('following', 'The code stage is under way.')), 'stage')
  assert.equal(o.outcomeLaunchPhase(at('done', 'Every stage is done.')), 'done')
  assert.equal(o.outcomeLaunchPhase(at('failed', 'Not started.')), 'failed')
  assert.equal(o.outcomeLaunchPhase(at('cancelled', 'Not started: stopped.')), 'failed')
  assert.equal(o.outcomeLaunchPhase(at('unfollowed', 'Started, but not followed.')), 'unfollowed')
  // The tone follows the phase, and a queued or not-followed pipeline waits in amber.
  assert.equal(o.outcomeLaunchTone(at('waiting')), 'waiting')
  assert.equal(o.outcomeLaunchTone(at('starting', 'Making this pipeline’s microVM…')), 'starting')
  assert.equal(o.outcomeLaunchTone(at('following', 'The code stage is under way.')), 'working')
  assert.equal(o.outcomeLaunchTone(at('done', 'Every stage is done.')), 'finished')
  assert.equal(o.outcomeLaunchTone(at('failed', 'Not started.')), 'failed')
  assert.equal(o.outcomeLaunchTone(at('unfollowed', 'Started, but not followed.')), 'waiting')
})

test('the launch trail marks the microVM step only when the outcome uses microVMs', () => {
  const at = (state, note = '', vm) => ({ state, note, ...(vm ? { vm: { state: vm } } : {}) })
  assert.deepEqual(o.outcomeLaunchTrail([at('waiting')], 'starting', false), { vm: 'skip', start: 'active' })
  assert.deepEqual(o.outcomeLaunchTrail([at('waiting')], 'starting', true), { vm: 'waiting', start: 'active' })
  assert.deepEqual(o.outcomeLaunchTrail([at('starting', "Making this pipeline's microVM…", 'preparing')], 'starting', true), { vm: 'active', start: 'active' })
  assert.deepEqual(o.outcomeLaunchTrail([at('starting', 'Starting the session…', 'ready')], 'starting', true), { vm: 'done', start: 'active' })
  assert.deepEqual(o.outcomeLaunchTrail([at('failed', 'Not started.', 'failed')], 'settled', true), { vm: 'failed', start: 'failed' })
  assert.deepEqual(o.outcomeLaunchTrail([at('following', 'The code stage is under way.', 'ready')], 'settled', true), { vm: 'done', start: 'done' })
})

test('a merge is held only at its merge stage with nothing asked for', () => {
  const piece = { state: 'waiting', stage: 1, stages: [{ kind: 'code' }, { kind: 'merge' }] }
  assert.equal(o.mergeHeld({ state: 'starting' }, piece), true)
  assert.equal(o.mergeHeld({ state: 'starting' }, { ...piece, state: 'starting' }), true)
  assert.equal(o.mergeHeld({ state: 'stopped' }, piece), false)
  for (const other of [{ stage: 0 }, { sessionId: 's' }, { unsureRequest: 'r' }, { state: 'following' }, { state: 'advancing' }]) assert.equal(o.mergeHeld({ state: 'starting' }, { ...piece, ...other }), false, JSON.stringify(other))
  assert.deepEqual(o.pipelineStatus({ state: 'starting', mergeHeldSince: 1 }, false), { label: 'Merge waiting', tone: 'you' })
})

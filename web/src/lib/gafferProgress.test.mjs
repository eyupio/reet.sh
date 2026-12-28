import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { applyChatEvent, initialChat } from './chat.ts'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
}).outputText
const asURL = text => `data:text/javascript;base64,${Buffer.from(text).toString('base64')}`
const source = compile('./gafferProgress.ts').replace("from './chat'", `from '${asURL(compile('./chat.ts'))}'`).replace("from './sessionStatus'", `from '${asURL(compile('./sessionStatus.ts'))}'`)
const { gafferProgress, gafferQuote, observedTime, chatLine } = await import(asURL(source))
const summarySource = compile('./gafferSummary.ts').replace("from './chat'", `from '${asURL(compile('./chat.ts'))}'`)
const { gafferSummary } = await import(asURL(summarySource))
const state = (...events) => events.reduce((chat, event, i) => applyChatEvent(chat, { seq: i + 1, ...event }), { ...initialChat(), connection: 'open' })
const prompt = { kind: 'user', text: 'Make the page accessible' }
const working = { kind: 'status', state: 'working' }
const tool = (id, status = 'in_progress', extra = {}) => ({ kind: 'tool', toolCallId: id, toolKind: 'read', status, path: '/project/src/app.ts', ...extra })

test('new chat and unsettled replay never claim work or a completed turn', () => {
  assert.equal(gafferProgress(initialChat()).visible, false)
  const chat = state(prompt, working, tool('one'))
  assert.equal(gafferProgress(chat, '', false).phase, 'connecting')
  assert.equal(gafferProgress(chat, '', false).visible, false)
})

test('tool updates count once, parallel calls are preserved, and the latest active target is relative', () => {
  const chat = state(prompt, working, tool('one'), tool('one', 'completed'), tool('two'), tool('three', 'in_progress', { toolKind: 'edit', path: '/project/src/theme.ts' }))
  const progress = gafferProgress(chat, '/project')
  assert.equal(progress.completed, 1)
  assert.equal(progress.running, 2)
  assert.equal(progress.phase, 'editing')
  assert.equal(progress.target, 'src/theme.ts')
  assert.equal(progress.recent.length, 3)
})

test('an approval or question takes precedence over a running tool', () => {
  let chat = state(prompt, working, tool('one'), { kind: 'permission', permissionId: 'p', title: 'Run checks', command: 'npm test' })
  assert.equal(gafferProgress(chat).phase, 'approval')
  assert.equal(gafferProgress(chat).active, false)
  assert.equal(gafferProgress(chat).target, 'npm test')
  chat = state(prompt, working, tool('one'), { kind: 'question', questionId: 'q', question: { message: 'Which theme?', fields: [{ key: 'theme', kind: 'text' }] } })
  assert.equal(gafferProgress(chat).phase, 'question')
})

test('reconnect, error and session end override stale work and approvals', () => {
  const chat = state(prompt, working, tool('one'), { kind: 'permission', permissionId: 'p', title: 'Allow?' })
  assert.equal(gafferProgress({ ...chat, connection: 'reconnecting' }).phase, 'reconnecting')
  assert.equal(gafferProgress({ ...chat, status: { state: 'error', detail: 'No credits' } }).phase, 'error')
  assert.equal(gafferProgress(chat, '', true, true).phase, 'ended')
})

test('current turn excludes earlier tools and reasoning, and never treats failed tools as success', () => {
  const chat = state(prompt, tool('old', 'completed'), { ...prompt, text: 'Next turn' }, working,
    tool('thought', 'in_progress', { toolKind: 'think' }), tool('bad', 'failed'), { kind: 'status', state: 'idle' })
  const progress = gafferProgress(chat)
  assert.equal(progress.completed, 0)
  assert.equal(progress.failed, 1)
  assert.equal(progress.running, 0)
  assert.equal(progress.recent.length, 1)
  assert.equal(progress.label, 'Turn finished')
  assert.equal(gafferProgress({ ...chat, truncated: true }).partial, true)
})

test('pending, thinking, response and generic waiting do not invent a running command', () => {
  assert.equal(gafferProgress(state(prompt, working, tool('one', 'pending')), '', true, false, 'OpenCode').label, 'OpenCode preparing a tool')
  assert.equal(gafferProgress(state(prompt, working, tool('one', 'pending'))).label, 'Agent preparing a tool')
  assert.equal(gafferProgress(state(prompt, working, tool('thought', 'in_progress', { toolKind: 'think' }))).phase, 'planning')
  assert.equal(gafferProgress(state(prompt, working, { kind: 'agent', messageId: 'm', text: 'Here is what changed' })).phase, 'responding')
  assert.equal(gafferProgress(state(prompt, { kind: 'status', state: 'waiting' })).active, false)
  assert.equal(gafferProgress(state(prompt, { kind: 'status', state: 'cancelled' })).phase, 'cancelled')
})

test('quotes are contextual, name the agent, do not immediately repeat, across every phase', () => {
  for (const phase of ['starting', 'planning', 'reading', 'searching', 'editing', 'running', 'fetching', 'working', 'responding', 'approval', 'question', 'waiting', 'connecting', 'reconnecting', 'error', 'cancelled', 'ended', 'idle']) {
    const first = gafferQuote(phase, 'Claude Code', '', () => 0)
    const next = gafferQuote(phase, 'Claude Code', first, () => 0)
    assert.equal(typeof first, 'string')
    assert.notEqual(first, next)
    assert.match(first, /Claude Code/)
    assert.doesNotMatch(first, /worker/i)
  }
  const ended = gafferQuote('ended')
  assert.notEqual(gafferQuote('ended', 'Agent', ended), ended)
  assert.equal(observedTime(0), '0s')
  assert.equal(observedTime(83), '1m 23s')
  assert.equal(observedTime(3601), '60m 01s')
})

test('progress and quotes fall back to Agent when the name is empty', () => {
  const chat = state(prompt, working, tool('one', 'pending'))
  assert.equal(gafferProgress(chat, '', true, false, '').label, 'Agent preparing a tool')
  assert.match(gafferQuote('planning', '  ', '', () => 0), /Agent/)
})

test('executive summaries wait for a settled stopped turn and never summarize live or reconnecting work', () => {
  const chat = state(prompt, working, tool('one'))
  const idle = state(prompt, { kind: 'agent', messageId: 'done', text: 'Here is the answer.' }, { kind: 'status', state: 'idle' })
  assert.equal(gafferSummary(initialChat()), null)
  assert.equal(gafferSummary(chat), null)
  assert.equal(gafferSummary(idle, '', false), null)
  assert.equal(gafferSummary({ ...idle, connection: 'reconnecting' }), null)
  assert.equal(gafferSummary(state(prompt, { kind: 'status', state: 'waiting' })), null)
  assert.equal(gafferSummary(state(prompt, { kind: 'permission', permissionId: 'p', title: 'Allow?' })), null)
  assert.equal(gafferSummary(idle).handover, 'Here is the answer.')
  assert.equal(gafferSummary(chat, '', false, true), null)
})

test('a closed session summarizes all retained turns, counts tool updates once and lists only completed file work', () => {
  const chat = state(prompt, tool('old', 'completed', { toolKind: 'edit', path: '/project/src/old.ts' }),
    { kind: 'agent', messageId: 'old', text: 'Previous handover.' }, { ...prompt, text: 'Now polish the page' }, working,
    tool('thought', 'in_progress', { toolKind: 'think' }),
    tool('edit', 'in_progress', { toolKind: 'edit' }), tool('edit', 'completed', { toolKind: 'edit' }),
    tool('repeat', 'completed', { toolKind: 'edit', locations: ['/project/src/app.ts', '/project/src/theme.ts'] }),
    tool('bad-edit', 'failed', { toolKind: 'edit', path: '/project/src/failed.ts' }),
    tool('check', 'completed', { toolKind: 'execute', command: 'npm test' }),
    tool('bad-check', 'failed', { toolKind: 'execute', command: 'npm run lint' }),
    { kind: 'agent', messageId: 'done', text: 'Updated the page. Lint still needs attention.' }, { kind: 'status', state: 'idle' })
  const turn = gafferSummary(chat, '/project')
  assert.equal(turn.scope, 'turn')
  assert.equal(turn.completed, 3)
  assert.equal(turn.failed, 2)
  assert.equal(turn.stopped, 0)
  assert.deepEqual(turn.files, ['src/app.ts', 'src/theme.ts'])
  assert.deepEqual(turn.commands.map(c => [c.target, c.status]), [['npm test', 'completed'], ['npm run lint', 'failed']])
  assert.match(turn.attention.join(' '), /2 tool calls reported failure/)
  const session = gafferSummary(chat, '/project', true, true)
  assert.equal(session.scope, 'session')
  assert.equal(session.completed, 4)
  assert.deepEqual(session.files, ['src/old.ts', 'src/app.ts', 'src/theme.ts'])
  assert.equal(session.handover, 'Updated the page. Lint still needs attention.')
  assert.match(session.next, /new session/)
  assert.equal(gafferSummary(state(prompt, { kind: 'status', state: 'ended' })).scope, 'session')
})

test('errors and interruptions retain snags and never mistake an opening plan or previous reply for a handover', () => {
  const chat = state(prompt, { kind: 'agent', messageId: 'old', text: 'All done in the previous turn.' },
    { ...prompt, text: 'Start a new job' }, working, { kind: 'agent', messageId: 'plan', text: 'I will check the page.' },
    tool('unfinished'), { kind: 'status', state: 'error', detail: 'Provider quota exhausted' })
  const summary = gafferSummary(chat)
  assert.equal(summary.handover, '')
  assert.equal(summary.completed, 0)
  assert.equal(summary.stopped, 1)
  assert.match(summary.attention.join(' '), /Provider quota exhausted/)
  assert.match(summary.next, /partial work/)
  const cancelled = gafferSummary(state(prompt, working, tool('one'), { kind: 'status', state: 'cancelled' }))
  assert.equal(cancelled.stopped, 1)
  assert.match(cancelled.attention.join(' '), /stopped before/)
  const ended = gafferSummary(state(prompt, working, tool('one')), '', true, true)
  assert.equal(ended.stopped, 1)
  assert.equal(ended.completed, 0)
  const unfinishedCommand = gafferSummary(state(prompt, working, tool('command', 'in_progress', { toolKind: 'execute', command: 'npm test' })), '', true, true)
  assert.equal(unfinishedCommand.commands[0].status, 'cancelled')
})

test('summaries disclose truncated history, bound the handover, omit code blocks and preserve filename underscores', () => {
  const chat = state(prompt, { kind: 'agent', messageId: 'done', text: '# Handover\n- Updated `my_file.ts`.\n```sh\nrm -rf example\n```\n' + 'More detail. '.repeat(100) }, { kind: 'status', state: 'idle' })
  const summary = gafferSummary({ ...chat, truncated: true, items: chat.items.slice(1) })
  assert.equal(summary.partial, true)
  assert.ok(summary.handover.length <= 540)
  assert.match(summary.handover, /Updated my_file.ts/)
  assert.doesNotMatch(summary.handover, /rm -rf|```|# Handover/)
  assert.match(summary.handover, /…$/)
  assert.equal(gafferProgress({ ...chat, truncated: true, items: chat.items.slice(1) }).visible, true)
  assert.equal(gafferProgress({ ...chat, items: chat.items.slice(1) }, '', true, true).visible, true)
})

const { gafferPose, gafferGesture, gafferAside, gafferClickRun, gafferPoke, gafferClickAside, gafferMayPerform, gafferPerformance, gafferPerformanceGap } = await import(asURL(compile('./gafferPersonality.ts')))

test('the foreground repertoire includes a brew by its second performance and avoids its last three gestures', () => {
  for (const random of [() => 0, () => .25, () => .5, () => .99]) {
    const recent = []
    for (let i = 0; i < 40; i++) {
      const phase = ['editing', 'reading', 'running', 'searching'][i % 4]
      const next = gafferPerformance(phase, recent, random)
      assert.ok(next)
      assert.ok(!recent.slice(0, 3).includes(next))
      assert.notEqual(next, 'rest-head')
      recent.unshift(next)
      if (i >= 1) assert.ok(recent.indexOf('sip') <= 5)
      recent.length = Math.min(recent.length, 10)
    }
  }
})

test('questions, approvals, connection trouble and errors interrupt decoration rather than making tea', () => {
  for (const phase of ['starting', 'approval', 'question', 'connecting', 'reconnecting', 'error', 'cancelled']) {
    assert.equal(gafferMayPerform(phase), false)
    assert.equal(gafferPerformance(phase, ['biscuit'], () => 0), gafferGesture(phase))
  }
})

test('resting the head belongs to a stopped job and its intervals are quieter', () => {
  for (const phase of ['idle', 'ended']) {
    assert.equal(gafferPerformance(phase, [], () => 0), 'rest-head')
    assert.equal(gafferPerformanceGap(phase, () => 0), 22_000)
    assert.ok(gafferPerformanceGap(phase, () => .999) < 30_000)
  }
  assert.equal(gafferPerformanceGap('editing', () => 0), 12_000)
  assert.ok(gafferPerformanceGap('editing', () => .999) < 20_000)
  const history = ['nod', 'look-around', 'scratch-ear']
  gafferPerformance('working', history, () => NaN)
  assert.deepEqual(history, ['nod', 'look-around', 'scratch-ear'])
})

test('returning to work means tea, returning to a stopped session means sleep, and problems or decisions always win', () => {
  for (const phase of ['planning', 'reading', 'searching', 'editing', 'running', 'responding']) assert.equal(gafferPose(phase, true), 'tea')
  for (const phase of ['idle', 'ended']) assert.equal(gafferPose(phase, true), 'asleep')
  for (const phase of ['error', 'cancelled', 'connecting', 'reconnecting']) assert.equal(gafferPose(phase, true), 'concerned')
  for (const phase of ['approval', 'question']) assert.equal(gafferPose(phase, true), 'attention')
  assert.equal(gafferPose('editing'), 'duty')
  assert.equal(gafferGesture('error'), 'shake')
  assert.notEqual(gafferGesture('reading'), gafferGesture('editing'))
  assert.notEqual(gafferGesture('planning'), gafferGesture('running'))
})

test('a failed closed session keeps its error view instead of sleeping or implying success', () => {
  const chat = state(prompt, working, tool('one'), { kind: 'status', state: 'error', detail: 'Provider failed' })
  assert.equal(gafferProgress(chat, '', true, true).phase, 'error')
  assert.equal(gafferProgress(state(prompt, { kind: 'status', state: 'ended' }), '', true, true, 'OpenCode', true).phase, 'error')
  assert.equal(gafferSummary(chat, '', true, true).scope, 'session')
})

test('click and return banter stays contextual, names the agent, and avoids immediate repeats', () => {
  for (const kind of ['click', 'return']) for (const pose of ['duty', 'tea', 'asleep', 'attention', 'concerned']) {
    const first = gafferAside(kind, pose, 'Claude Code', '', () => 0)
    assert.match(first, /Claude Code/)
    if (pose !== 'duty' || kind !== 'return') assert.notEqual(gafferAside(kind, pose, 'Claude Code', first, () => 0), first)
  }
  assert.match(gafferAside('return', 'concerned', 'Agent'), /snag|needs a look/)
})

test('deliberate nudges build a short streak, accidental doubles are ignored, and a quiet spell resets it', () => {
  const first = gafferClickRun({ count: 0, at: -Infinity }, 1_000)
  assert.equal(first.count, 1)
  assert.equal(gafferClickRun(first, 1_100), null)
  const second = gafferClickRun(first, 1_700)
  assert.equal(second.count, 2)
  assert.equal(gafferClickRun(second, 22_000).count, 1)
  assert.equal(gafferClickRun(second, 500).count, 1)
})

test('a nudge is a physical acknowledgement that cycles and never names a new scene', () => {
  const seen = []
  for (let count = 1; count <= 7; count++) seen.push(gafferPoke(count))
  assert.deepEqual(seen.slice(0, 3), ['flinch', 'bob', 'sway'])
  assert.deepEqual(seen.slice(3, 6), seen.slice(0, 3))
  for (let i = 1; i < seen.length; i++) assert.notEqual(seen[i], seen[i - 1], 'no immediate repeat')
  assert.equal(gafferPoke(0), 'flinch')
  assert.equal(gafferPoke(999), seen[(999 - 1) % 3])
})

test('repeated-poke quips name the real agent, avoid repeats and keep decisions and errors in context', () => {
  for (const pose of ['duty', 'tea', 'asleep', 'attention', 'concerned']) {
    let previous = ''
    for (let count = 1; count <= 12; count++) {
      const quote = gafferClickAside(pose, 'Claude Code', count, previous, () => 0)
      assert.match(quote, /Claude Code/)
      assert.notEqual(quote, previous)
      assert.doesNotMatch(quote, /\{agent\}/)
      previous = quote
    }
  }
  assert.match(gafferClickAside('duty', '', 5, '', () => 0), /Agent/)
  assert.match(gafferClickAside('attention', 'OpenCode', 20, '', () => 0), /answer/)
  assert.match(gafferClickAside('concerned', 'OpenCode', 20, '', () => 0), /snag/)
})

test('sprite performances have enough time for anticipation and settling, and the tea lifecycle uses its own duration', async () => {
  const { gafferGestureMs } = await import('./gafferMotion.ts')
  for (const reaction of ['tip-cap', 'scan', 'sip', 'biscuit', 'shrug', 'huff']) {
    assert.ok(gafferGestureMs(reaction) >= 2_400)
    assert.ok(gafferGestureMs(reaction) <= 3_800)
  }
  assert.ok(gafferGestureMs('sip') > gafferGestureMs('tip-cap'))
  assert.ok(gafferGestureMs('biscuit') > gafferGestureMs('nod'))
})

test('a chat reconnecting in place reads as reconnecting, never as ended; a failed reconnect is ended again', () => {
  let chat = applyChatEvent(initialChat(), { seq: 1, kind: 'user', text: 'Fix it' })
  chat = { ...chat, connection: 'open' }
  const pending = gafferProgress(chat, '', true, true, 'OpenCode', false, true)
  assert.equal(pending.phase, 'reconnecting')
  assert.equal(pending.visible, true)
  assert.doesNotMatch(`${pending.label} ${pending.target}`, /ended|problem|shift|clocked/i)
  // A lost session counted as failed is still shown as reconnecting while the attempt runs.
  assert.equal(gafferProgress(chat, '', true, true, 'OpenCode', true, true).phase, 'reconnecting')
  // Not pending (idle or failed): unchanged.
  assert.equal(gafferProgress(chat, '', true, true, 'OpenCode').phase, 'ended')
  assert.equal(gafferProgress(chat, '', true, true, 'OpenCode', false, false).phase, 'ended')
  assert.equal(gafferProgress(chat, '', true, true, 'OpenCode', true, false).phase, 'error')
  // Only a closed chat can be reconnecting in place; a live one ignores the flag.
  assert.equal(gafferProgress(chat, '', true, false, 'OpenCode', false, true).phase, 'idle')
})

test('Gaffer starts minimised unless the person has chosen the full card', async () => {
  const { gafferCompact } = await import('./gafferMotion.ts')
  const { get } = await import('svelte/store')
  assert.equal(get(gafferCompact), true)
})

test('a turn that ended with work still running says so and keeps the spinner', () => {
  let chat = { ...initialChat(), connection: 'open' }
  chat = applyChatEvent(chat, { seq: 1, kind: 'user', text: 'run the tests' })
  chat = applyChatEvent(chat, { seq: 2, kind: 'tool', toolCallId: 'c1', title: 'npm test', toolKind: 'execute', status: 'in_progress' })
  chat = applyChatEvent(chat, { seq: 3, kind: 'status', state: 'idle', background: 1 })
  let view = gafferProgress(chat)
  assert.equal(view.phase, 'background')
  // The count leads, so a narrow title never cuts it; the chat line adds when the turn ended.
  assert.equal(view.label, '1 background task running')
  assert.equal(view.target, 'You can send your next instruction.')
  assert.equal(chatLine(view), 'Turn ended · 1 background task running')
  assert.equal(chatLine(view, 1_000_000 - 12 * 60_000, 1_000_000), 'Turn ended 12 min ago · 1 background task running')
  assert.equal(chatLine(view, 1_000_000 - 20_000, 1_000_000), 'Turn ended just now · 1 background task running')
  assert.equal(view.active, true)
  assert.equal(chat.items.find(item => item.toolCallId === 'c1').status, 'in_progress', 'a held tool is not marked stopped')
  chat = applyChatEvent(chat, { seq: 4, kind: 'status', state: 'idle', background: 3 })
  assert.equal(gafferProgress(chat).label, '3 background tasks running')
  chat = applyChatEvent(chat, { seq: 5, kind: 'tool', toolCallId: 'c1', status: 'completed' })
  chat = applyChatEvent(chat, { seq: 6, kind: 'status', state: 'idle' })
  view = gafferProgress(chat)
  assert.equal(view.phase, 'idle')
  assert.equal(view.label, 'Turn finished')
})

test('a turn that ended with work still running does not count that work as stopped', () => {
  const held = state(prompt, tool('run', 'in_progress', { toolKind: 'execute', command: 'npm test' }), tool('done', 'completed'), { kind: 'status', state: 'idle', background: 1 })
  const summary = gafferSummary(held)
  assert.equal(summary.stopped, 0)
  assert.deepEqual(summary.attention, [])
  assert.deepEqual(summary.commands.map(c => c.status), ['in_progress'])
  // Nor once reet stopped waiting for it: it may still be running.
  assert.equal(gafferSummary(state(prompt, tool('run', 'in_progress', { toolKind: 'execute' }), { kind: 'status', state: 'idle', code: 'unwatched' })).stopped, 0)
  // Once the turn is not holding work, an unfinished call is a stopped one again.
  const ended = state(prompt, tool('run', 'in_progress', { toolKind: 'execute' }), { kind: 'status', state: 'cancelled' })
  assert.equal(gafferSummary(ended).stopped, 1)
})

test('a turn reet stopped waiting on says so, not that it finished', () => {
  let chat = { ...initialChat(), connection: 'open' }
  chat = applyChatEvent(chat, { seq: 1, kind: 'user', text: 'run the tests' })
  chat = applyChatEvent(chat, { seq: 2, kind: 'status', state: 'idle', code: 'unwatched' })
  const view = gafferProgress(chat)
  assert.equal(view.label, 'Stopped waiting')
  assert.equal(view.target, 'Work it started may still be running.')
  assert.equal(chatLine(view), 'Stopped waiting')
})

test('an idle chat whose prompt has left the kept history still says the turn finished', () => {
  const chat = state(prompt, working, tool('one', 'completed'), { kind: 'status', state: 'idle' })
  assert.equal(gafferProgress({ ...chat, truncated: true, items: chat.items.slice(1) }).label, 'Turn finished')
  assert.equal(gafferProgress(state({ kind: 'status', state: 'idle' })).label, 'Ready for a job')
})

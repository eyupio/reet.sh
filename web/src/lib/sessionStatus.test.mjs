import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const await_module = await import(`data:text/javascript;base64,${Buffer.from(compile('./sessionStatus.ts')).toString('base64')}`)
const { sessionStatus, stateStatus, statusLabel, needStatus, resultLine } = await_module

const session = (over = {}) => ({ state: 'running', exitCode: null, attention: undefined, attentionSource: undefined, ...over })

test('attention outranks the lifecycle state', () => {
  assert.equal(sessionStatus(session({ attention: 'waiting' })), 'waiting')
  assert.equal(sessionStatus(session({ attention: 'working' })), 'working')
  assert.equal(sessionStatus(session({ attention: 'starting' })), 'starting')
  assert.equal(sessionStatus(session({ attention: 'finished' })), 'finished')
  assert.equal(sessionStatus(session({ attention: 'failed' })), 'failed')
  assert.equal(sessionStatus(session({ attention: 'quiet', attentionSource: 'chat' })), 'finished')
  assert.equal(sessionStatus(session({ attention: 'quiet', attentionSource: 'terminal' })), 'quiet')
})

test('the lifecycle state fills in when the agent has no attention signal', () => {
  assert.equal(sessionStatus(session({ state: 'creating' })), 'starting')
  assert.equal(sessionStatus(session({ state: 'running' })), 'working')
  assert.equal(sessionStatus(session({ state: 'end_requested' })), 'ending')
  assert.equal(sessionStatus(session({ state: 'ended' })), 'ended')
  assert.equal(sessionStatus(session({ state: 'exited', exitCode: 0 })), 'finished')
  assert.equal(sessionStatus(session({ state: 'exited', exitCode: 2 })), 'failed')
  assert.equal(sessionStatus(session({ state: 'exited', exitCode: null })), 'ended')
  assert.equal(sessionStatus(session({ state: 'lost' })), 'failed')
})

test('every status has one colour class in the stylesheet', () => {
  const css = readFileSync(new URL('../app.css', import.meta.url), 'utf8')
  for (const status of ['working', 'waiting', 'starting', 'ending', 'finished', 'failed', 'ended', 'quiet'])
    assert.match(css, new RegExp(`data-status='${status}'`), status)
})

test('compact labels and need-card colours stay in step with the families', () => {
  assert.deepEqual(['working', 'waiting', 'starting', 'ending', 'finished', 'failed', 'ended', 'quiet'].map(statusLabel), ['Working', 'Waiting', 'Starting', 'Ending', 'Finished', 'Failed', 'Ended', 'Quiet'])
  assert.equal(needStatus('waiting'), 'waiting')
  assert.equal(needStatus('failed'), 'failed')
  assert.equal(needStatus('review'), 'finished')
  assert.equal(needStatus('finished'), 'finished')
})

test('stateStatus is the lifecycle-only form', () => {
  assert.equal(stateStatus('creating'), 'starting')
  assert.equal(stateStatus('running'), 'working')
  assert.equal(stateStatus('lost'), 'failed')
})

test('a chat whose turn ended with work still running keeps the working colour, with its own held label', () => {
  const { heldWork } = await_module
  const held = session({ attention: 'working', attentionSource: 'chat', chatStatus: 'background' })
  assert.equal(sessionStatus(held), 'working')
  assert.equal(heldWork(held), true)
  assert.equal(heldWork(session({ attention: 'working', attentionSource: 'chat', chatStatus: 'working' })), false)
  assert.equal(heldWork(session({ attention: 'quiet', attentionSource: 'chat', chatStatus: 'background' })), false)
  assert.equal(statusLabel('working', true), 'In background')
  assert.equal(statusLabel('working'), 'Working')
  assert.equal(statusLabel('waiting', true), 'Waiting')
})

test('the switch dialog names the held work, by count when the chat has it', () => {
  const { heldLine } = await_module
  assert.equal(heldLine(1), '1 task the agent started in the background is still running, and will stop.')
  assert.equal(heldLine(3), '3 tasks the agent started in the background are still running, and will stop.')
  assert.equal(heldLine(true), 'Work the agent started in the background is still running, and will stop.')
})

test('reet stopping waiting reads as its own outcome, with how long ago the turn ended and when the wait stops', () => {
  const { stoppedWaiting, turnEndedAgo, stopsWaitingIn } = await_module
  assert.equal(stoppedWaiting(session({ attention: 'finished', attentionSource: 'chat', chatStatus: 'unwatched' })), true)
  assert.equal(stoppedWaiting(session({ attention: 'quiet', attentionSource: 'chat', chatStatus: 'unwatched' })), true)
  assert.equal(stoppedWaiting(session({ attention: 'finished', attentionSource: 'chat', chatStatus: 'finished' })), false)
  assert.equal(statusLabel('finished', false, true), 'Stopped waiting')
  const now = 10_000_000
  assert.equal(turnEndedAgo(now - 12 * 60_000, now), 'Turn ended 12 min ago')
  assert.equal(turnEndedAgo(now - 59_000, now), 'Turn ended just now')
  assert.equal(turnEndedAgo(undefined, now), 'Turn ended')
  assert.equal(stopsWaitingIn(now - 20 * 60_000, now), 'stops waiting in 10 min')
  assert.equal(stopsWaitingIn(now - 29.5 * 60_000, now), 'stops waiting soon')
})

test('the interface a session is open in: Chat or Terminal for an agent, nothing for a plain shell', () => {
  const { interfaceWord } = await_module
  assert.equal(interfaceWord({ tool: 'opencode', structured: true }), 'Chat')
  assert.equal(interfaceWord({ tool: 'opencode', structured: false }), 'Terminal')
  assert.equal(interfaceWord({ tool: 'claude' }), 'Terminal')
  assert.equal(interfaceWord({ tool: undefined, structured: undefined }), '')
  assert.equal(interfaceWord({ structured: true }), 'Chat')
})

test('a session that stops is never called a checked result; Factory work points to its review', () => {
  for (const status of ['working', 'waiting', 'starting', 'ending', 'quiet']) assert.equal(resultLine(status, false), '')
  assert.match(resultLine('finished', false), /has not checked the result/)
  assert.match(resultLine('finished', true), /Factory reviews the result before it is accepted, and merging is a separate approval/)
  assert.match(resultLine('failed', false), /stopped before it finished/)
  assert.match(resultLine('ended', false), /session history/)
  assert.match(resultLine('finished', false, true), /may still be running/)
  assert.doesNotMatch(resultLine('finished', false), /verified|succeeded|success/i)
})

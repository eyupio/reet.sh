import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const code = ts.transpileModule(readFileSync(new URL('./firstRun.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { guideShown, guideBack, nameList, replyOf, FIRST_PROMPT, NEXT_TASKS } = await import(`data:text/javascript;base64,${Buffer.from(code).toString('base64')}`)

test('the guide shows for a connected machine with no sessions, and not before sessions are read', () => {
  assert.equal(guideShown('', true, [], []), true)
  assert.equal(guideShown('', true, undefined, []), false)
  assert.equal(guideShown('', false, [], []), false)
})

test('someone who already has sessions never sees it; the guide’s own session keeps it until the reply', () => {
  assert.equal(guideShown('', true, [{ id: 'a' }], []), false)
  assert.equal(guideShown('', true, [{ id: 'a' }], ['a']), true)
  assert.equal(guideShown('', true, [{ id: 'a' }, { id: 'b' }], ['a', 'b']), true)
  assert.equal(guideShown('', true, [{ id: 'a' }, { id: 'b' }], ['a']), false)
})

test('a dismissal or a finished guide sticks', () => {
  assert.equal(guideShown('dismissed', true, [], []), false)
  assert.equal(guideShown('done', true, [], []), false)
})

test('a reply is a chat turn that finished or waits with nothing to approve; an ended session has not replied', () => {
  const chat = { structured: true }
  assert.equal(replyOf(undefined), 'none')
  assert.equal(replyOf({ ...chat, state: 'running', attention: 'working' }), 'asking')
  assert.equal(replyOf({ ...chat, state: 'running', attention: 'waiting' }), 'replied')
  assert.equal(replyOf({ ...chat, state: 'running', attention: 'finished' }), 'replied')
  assert.equal(replyOf({ ...chat, state: 'running', attention: 'waiting', pendingPermission: { id: 'p' } }), 'asking')
  assert.equal(replyOf({ ...chat, state: 'exited', attention: 'working' }), 'ended')
  assert.equal(replyOf({ ...chat, state: 'running', attention: 'failed' }), 'ended')
})

test('a finished turn that was then seen reports quiet, and still counts as the reply through its completion time', () => {
  const chat = { structured: true, state: 'running', attention: 'quiet' }
  assert.equal(replyOf({ ...chat, completedAt: 1700000000000 }), 'replied')
  // Never answered: a cancelled or idle chat carries no completion time.
  assert.equal(replyOf(chat), 'asking')
  assert.equal(replyOf({ ...chat, completedAt: 0 }), 'asking')
  assert.equal(replyOf({ ...chat, completedAt: 1, structured: false }), 'asking')
})

test('a terminal session never counts as a reply, because reet cannot see its turn end', () => {
  assert.equal(replyOf({ state: 'running', attention: 'finished' }), 'asking')
  assert.equal(replyOf({ state: 'running', attention: 'waiting', structured: false }), 'asking')
  assert.equal(replyOf({ state: 'exited', attention: 'finished', structured: false }), 'ended')
})

test('the way back shows only after Not now, while the guide would otherwise still be due', () => {
  assert.equal(guideBack('dismissed', true, [], []), true)
  assert.equal(guideBack('dismissed', true, [{ id: 'a' }], ['a']), true)
  assert.equal(guideBack('dismissed', true, [{ id: 'a' }], []), false)
  assert.equal(guideBack('dismissed', false, [], []), false)
  assert.equal(guideBack('dismissed', true, undefined, []), false)
  assert.equal(guideBack('done', true, [], []), false)
  assert.equal(guideBack('', true, [], []), false)
})

test('names read as a sentence', () => {
  assert.equal(nameList([]), '')
  assert.equal(nameList(['Codex']), 'Codex')
  assert.equal(nameList(['Codex', 'Cline']), 'Codex and Cline')
  assert.equal(nameList(['Claude Code', 'Codex', 'Pi'], 'or'), 'Claude Code, Codex or Pi')
})

test('the suggested prompt asks for a look and says nothing may change', () => {
  assert.match(FIRST_PROMPT, /Do not change, create or delete anything/)
  assert.ok(!FIRST_PROMPT.startsWith('-') && /[ \n]/.test(FIRST_PROMPT))
})

test('a first reply whose turn left work running is still awaited', () => {
  assert.equal(replyOf({ structured: true, state: 'running', attention: 'working', chatStatus: 'background', completedAt: 0 }), 'asking')
})

test('the suggested next tasks are read-only and distinct', () => {
  assert.equal(NEXT_TASKS.length, 3)
  assert.equal(new Set(NEXT_TASKS.map(task => task.label)).size, 3)
  for (const task of NEXT_TASKS) assert.match(task.prompt, /Do not change any files\.$/)
})

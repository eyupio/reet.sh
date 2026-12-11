import test from 'node:test'
import assert from 'node:assert/strict'
import { gafferScope } from './gafferScope.ts'

test('a session page carries its own identity into the chat', () => {
  assert.equal(gafferScope('s1', null), 's1')
})

test('the reported path: a session action after general chat on another session carries that session', () => {
  assert.equal(gafferScope('session-b', 'session-a'), 'session-b')
})

test('a deliberate general-chat choice stays general only on the session it was made on', () => {
  assert.equal(gafferScope('session-a', 'session-a'), '')
})

test('no rendered session means general chat', () => {
  assert.equal(gafferScope(null, null), '')
  assert.equal(gafferScope(null, 's1'), '')
})

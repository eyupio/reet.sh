import test from 'node:test'
import assert from 'node:assert/strict'
import { gafferScope } from './gafferScope.ts'

test('a session page carries its own identity into the chat', () => {
  assert.equal(gafferScope('s1', null), 's1')
})

test('general chat is only general for the session it was chosen on', () => {
  assert.equal(gafferScope('s1', 's1'), '')
  assert.equal(gafferScope('s2', 's1'), 's2')
})

test('no rendered session means general chat', () => {
  assert.equal(gafferScope(null, null), '')
  assert.equal(gafferScope(null, 's1'), '')
})

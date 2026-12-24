import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
const code = ts.transpileModule(readFileSync(new URL('./followLibrary.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext } }).outputText
const { followBlocked, followLines } = await import(`data:text/javascript;base64,${Buffer.from(code).toString('base64')}`)
const library = (over = {}) => ({ state: 'compared', reportedAt: 1, add: [], replace: [], remove: [], leave: 0, ...over })
const look = (state, access = 'legacy') => ({ library: library({ state }), preview: { access } })

test('each change has its line, with the names of what is replaced or taken off', () => {
  assert.deepEqual(followLines(library({ add: ['a', 'b'], replace: ['c'], remove: [{ name: 'd', reason: 'archived' }, { name: 'e', reason: 'deleted' }], leave: 4 })), [
    { text: 'Adds 2 skills', names: [] },
    { text: 'Replaces 1', names: ['c'] },
    { text: 'Takes off 2', names: ['d (Archived)', 'e (Deleted)'] },
    { text: 'Leaves 4 alone', names: [] },
  ])
  assert.equal(followLines(library({ add: ['a'] }))[0].text, 'Adds 1 skill')
})
test('a line that would say 0 is left out, and no change at all is said in one line', () => {
  assert.deepEqual(followLines(library({ replace: ['c'] })).map(line => line.text), ['Replaces 1'])
  assert.deepEqual(followLines(library({ leave: 2 })).map(line => line.text), ['No skill there changes now.', 'Leaves 2 alone'])
  assert.deepEqual(followLines(library()).map(line => line.text), ['No skill there changes now.'])
})
test('a machine can follow only from a comparison that is not old', () => {
  assert.equal(followBlocked('laptop', look('compared'), false), undefined)
  assert.match(followBlocked('laptop', look('compared'), true).why, /out of date/)
  assert.deepEqual(followBlocked('laptop', look('compared'), true), followBlocked('laptop', look('stale'), false))
})
test('looking again is offered for what a later scan can mend', () => {
  for (const state of ['not_reported', 'incomplete', 'stale']) assert.equal(followBlocked('laptop', look(state), false).again, true, state)
  assert.equal(followBlocked('laptop', look('paused', 'paused'), false).again, false)
  for (const state of ['compared', 'not_reported']) {
    const old = followBlocked('laptop', look(state, 'needs-update'), false)
    assert.equal(old.again, false)
    assert.equal(old.why, "Update reet on laptop first. This version can't follow a library.", state)
  }
})

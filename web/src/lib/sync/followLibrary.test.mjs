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
  assert.match(followBlocked('laptop', look('compared'), true), /out of date/)
  assert.equal(followBlocked('laptop', look('compared'), true), followBlocked('laptop', look('stale'), false))
})
test('a state this page does not know, from a newer server, is never saved', () => {
  for (const old of [false, true]) assert.equal(followBlocked('laptop', look('invented'), old), "reet can't say what would change on laptop. Reload this page.")
})
test('each reason it cannot be saved is said in words, a reet too old or too new before the scan', () => {
  assert.equal(followBlocked('laptop', look('too_many'), false), "reet can compare up to 512 skills across the folders on laptop, and it has more. It can't say what would change, so this can't be saved.")
  for (const state of ['not_reported', 'incomplete', 'paused']) assert.match(followBlocked('laptop', look(state), false), /laptop/, state)
  for (const state of ['compared', 'not_reported']) {
    assert.equal(followBlocked('laptop', look(state, 'needs-update'), false), "Update reet on laptop first. This version can't follow a library.", state)
    assert.equal(followBlocked('laptop', look(state, 'needs-newer-controller'), false), 'This reet server is older than reet on laptop. Update the server first.', state)
  }
})

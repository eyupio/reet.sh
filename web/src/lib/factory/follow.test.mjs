import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compiled = ts.transpileModule(readFileSync(new URL('./follow.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const f = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`)

const member = (outcomeId, key, step, working = true) => ({ outcomeId, key, step, working })
const rows = ids => ids.map(id => ({ id, title: `T ${id}` }))

test('offers the next stage of the same pipeline when it is running', () => {
  const members = new Map([['a', member('o', 'p', 1, false)], ['b', member('o', 'p', 2)], ['c', member('o', 'q', 1)]])
  assert.deepEqual(f.followTarget('a', members, rows(['a', 'b', 'c']), id => id !== 'a'), { id: 'b', title: 'T b', why: 'next' })
})
test('falls back to a working session, this outcome first', () => {
  const members = new Map([['a', member('o', 'p', 1, false)], ['x', member('z', 'p', 1)], ['c', member('o', 'q', 1)]])
  assert.equal(f.followTarget('a', members, rows(['a', 'x', 'c']), id => id !== 'a').id, 'c')
})
test('offers nothing while the open session is live, or when nothing else works', () => {
  const members = new Map([['a', member('o', 'p', 1)], ['b', member('o', 'q', 1, false)]])
  assert.equal(f.followTarget('a', members, rows(['a', 'b']), () => true), undefined)
  assert.equal(f.followTarget('a', members, rows(['a', 'b']), id => id === 'b'), undefined)
  assert.equal(f.followTarget('nope', members, rows(['a']), () => false), undefined)
})
test('auto-follow is off unless saved', () => {
  assert.equal(f.readFollow(undefined), false)
  assert.equal(f.readFollow({ getItem: () => '1' }), true)
  assert.equal(f.readFollow({ getItem: () => { throw new Error('x') } }), false)
})

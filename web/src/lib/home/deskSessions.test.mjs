import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = path => ts.transpileModule(readFileSync(new URL(path, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const dataUrl = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const { offDesks } = await import(dataUrl(compile('./deskSessions.ts')))

const desk = (id, sessions, over = {}) => ({ id, name: `Desk ${id}`, template: false, version: 1, sessions, ...over })

test('desk sessions are split out by the listing mark and by the desk list', () => {
  // The listing marks a desk session, so a failed desk read cannot let one back in.
  assert.deepEqual(offDesks([{ id: 'm1', onDesk: true }, { id: 's1' }], undefined).map(s => s.id), ['s1'])
  // A server too old to mark them is still covered by the desk list.
  const sessions = [{ id: 's1' }, { id: 's2' }, { id: 's3' }]
  const desks = [desk('d1', ['s1']), desk('t', ['s2'], { template: true })]
  assert.deepEqual(offDesks(sessions, desks).map(s => s.id), ['s2', 's3'])
  assert.deepEqual(offDesks(sessions, undefined).map(s => s.id), ['s1', 's2', 's3'])
  assert.deepEqual(offDesks(sessions, []).map(s => s.id), ['s1', 's2', 's3'])
})

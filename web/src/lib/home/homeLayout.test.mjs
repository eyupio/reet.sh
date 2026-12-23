import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const js = ts.transpileModule(readFileSync(new URL('./homeLayout.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { readLayout, writeLayout, movePanel, showPanel, standardLayout, isStandard } = await import(`data:text/javascript;base64,${Buffer.from(js).toString('base64')}`)
const store = initial => { const data = new Map(initial === undefined ? [] : [['k', initial]]); return { getItem: k => data.get(k) ?? null, setItem: (k, v) => data.set(k, v) } }

test('a choice is read back as it was written', () => {
  const storage = store(), layout = { order: ['desks', 'machines', 'working', 'plans'], hidden: ['plans'], compact: true }
  writeLayout(storage, 'k', layout)
  assert.deepEqual(readLayout(storage, 'k'), layout)
})

test('nothing saved, nonsense and a storage that refuses all give the standard layout', () => {
  for (const raw of [undefined, '', 'null', '[]', '7', '{', '{"order":"machines","hidden":3,"compact":"yes"}'])
    assert.deepEqual(readLayout(store(raw), 'k'), standardLayout(), String(raw))
  assert.deepEqual(readLayout({ getItem() { throw new Error('blocked') } }, 'k'), standardLayout())
  assert.deepEqual(readLayout(undefined, 'k'), standardLayout())
  assert.doesNotThrow(() => writeLayout({ setItem() { throw new Error('full') } }, 'k', standardLayout()))
})

test('a panel the saved order lacks goes last, and an unknown or repeated one is dropped', () => {
  const layout = readLayout(store('{"order":["plans","weather","plans","machines"],"hidden":["weather","desks"],"compact":false}'), 'k')
  assert.deepEqual(layout, { order: ['plans', 'machines', 'working', 'desks'], hidden: ['desks'], compact: false })
})

test('a panel moves one place and stops at either end', () => {
  const first = standardLayout()
  assert.deepEqual(movePanel(first, 'plans', -1).order, ['machines', 'plans', 'working', 'desks'])
  assert.deepEqual(movePanel(first, 'machines', 1).order, ['working', 'machines', 'plans', 'desks'])
  assert.equal(movePanel(first, 'machines', -1), first)
  assert.equal(movePanel(first, 'desks', 1), first)
  assert.deepEqual(first, standardLayout())
})

test('hiding twice holds one entry, and showing it brings the standard layout back', () => {
  const hidden = showPanel(showPanel(standardLayout(), 'desks', false), 'desks', false)
  assert.deepEqual(hidden.hidden, ['desks'])
  assert.equal(isStandard(hidden), false)
  assert.equal(isStandard(showPanel(hidden, 'desks', true)), true)
})

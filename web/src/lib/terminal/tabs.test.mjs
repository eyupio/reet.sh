import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./tabs.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText.replace("'../sessions'", JSON.stringify('data:text/javascript,export const MAX_TABS = 8'))
const { readTabs, tabsKey } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

test('the tabs come back in order', () => {
  assert.deepEqual(readTabs('["b","a","c"]'), ['b', 'a', 'c'])
  assert.equal(tabsKey(7), 'reet-session-tabs:7')
})

test('what cannot be read is no tabs', () => {
  for (const raw of [null, '', 'junk', '{}', '"a"', '7', 'null', '[1,null,{},""]']) assert.deepEqual(readTabs(raw), [], String(raw))
  assert.deepEqual(readTabs(JSON.stringify(['a', 3, 'x'.repeat(200), 'b'])), ['a', 'b'])
})

test('one of each, and the last eight', () => {
  assert.deepEqual(readTabs('["a","b","a"]'), ['a', 'b'])
  assert.deepEqual(readTabs(JSON.stringify([...'123456789'])), [...'23456789'])
})

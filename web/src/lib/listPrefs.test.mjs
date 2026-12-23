import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const dataUrl = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const { readListPrefs, keepListPrefs } = await import(dataUrl(compile('./listPrefs.ts').replace(/(['"])\.\/lists\1/, JSON.stringify(dataUrl(compile('./lists.ts'))))))

const plain = { scope: 'all', sort: 'updated', layout: 'rows' }
const store = (data = {}) => ({ data, getItem: key => data[key] ?? null, setItem: (key, value) => { data[key] = value } })

test('a choice comes back for the account that made it, and for no other', () => {
  const storage = store()
  const chosen = { scope: 'mine', sort: 'skills', layout: 'cards' }
  keepListPrefs(storage, 1, chosen)
  assert.deepEqual(Object.keys(storage.data), ['reet.lists.1'])
  assert.deepEqual(readListPrefs(storage, 1), chosen)
  assert.deepEqual(readListPrefs(storage, 2), plain)
})

test('storage that is missing, blocked or holds something else gives the plain page', () => {
  assert.deepEqual(readListPrefs(undefined, 1), plain)
  assert.deepEqual(readListPrefs(store(), 1), plain)
  for (const saved of ['{"sort":"nope","scope":7}', 'not json', 'null', '[]']) assert.deepEqual(readListPrefs(store({ 'reet.lists.1': saved }), 1), plain, saved)
  assert.deepEqual(readListPrefs({ getItem() { throw new Error('blocked') } }, 1), plain)
  assert.doesNotThrow(() => keepListPrefs({ setItem() { throw new Error('full') } }, 1, plain))
  assert.doesNotThrow(() => keepListPrefs(undefined, 1, plain))
})

test('one unknown choice does not lose the others', () => {
  assert.deepEqual(readListPrefs(store({ 'reet.lists.1': '{"scope":"team","sort":"nope","layout":"cards"}' }), 1), { scope: 'team', sort: 'updated', layout: 'cards' })
})

test('the layout this browser kept before is used until the account has a choice of its own', () => {
  const storage = store({ 'reet-lists-layout': 'cards' })
  assert.deepEqual(readListPrefs(storage, 1), { ...plain, layout: 'cards' })
  keepListPrefs(storage, 1, plain)
  assert.equal(readListPrefs(storage, 1).layout, 'rows')
  assert.equal(storage.data['reet-lists-layout'], 'cards', 'the old choice is left alone')
})

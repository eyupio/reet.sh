import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./listView.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { keptView, readKept, readView, viewKeeper, viewSearch, writeKept } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

const first = { q: '', sort: 'name', tag: '' }
const allowed = { sort: ['name', 'new'] }

test('with nothing named or kept the view is the first-visit one', () => {
  assert.deepEqual(readView(first, allowed, ''), first)
  assert.deepEqual(readView(first, allowed, '?machine=studio', null), first)
})
test('what was kept comes back', () => {
  assert.deepEqual(readView(first, allowed, '', '{"sort":"new","tag":"seo"}'), { q: '', sort: 'new', tag: 'seo' })
})
test('an address that names a choice is the whole view: what was kept is not mixed in', () => {
  assert.deepEqual(readView(first, allowed, '?tag=ops', '{"sort":"new"}'), { q: '', sort: 'name', tag: 'ops' })
})
test('a value the page does not offer, or one that is no text, falls back', () => {
  assert.deepEqual(readView(first, allowed, '?sort=sideways'), first)
  assert.deepEqual(readView(first, allowed, `?tag=${'x'.repeat(201)}`), first)
  for (const bad of ['{nope', '7', 'null', '[]', '{"sort":7,"tag":{}}', '{"constructor":"x"}']) assert.deepEqual(readView(first, allowed, '', bad), first)
})
test('the address leaves the first-visit choices out and keeps what is not its own', () => {
  assert.equal(viewSearch(first, { q: 'a b', sort: 'name', tag: 'seo' }, '?machine=studio&sort=new'), '?machine=studio&q=a+b&tag=seo')
  assert.equal(viewSearch(first, first, '?sort=new'), '')
})
test('only what differs is kept, and never what is to be forgotten', () => {
  assert.equal(keptView(first, { q: 'pdf', sort: 'new', tag: '' }, ['q']), '{"sort":"new"}')
  assert.equal(keptView(first, { ...first, q: 'pdf' }, ['q']), null)
})
test('a browser that keeps nothing does no harm', () => {
  globalThis.localStorage = { getItem() { throw new Error('blocked') }, setItem() { throw new Error('full') }, removeItem() { throw new Error('blocked') } }
  assert.equal(readKept('k'), null)
  writeKept('k', 'v')
  writeKept('k', null)
  delete globalThis.localStorage
})
test('a view is kept from the first change on, so a shared address does not replace what was kept', () => {
  const kept = new Map([['k', '{"sort":"new"}']])
  globalThis.localStorage = { getItem: key => kept.get(key) ?? null, setItem: (key, value) => kept.set(key, value), removeItem: key => kept.delete(key) }
  const keep = viewKeeper('k', first, ['q'])
  keep({ ...first, tag: 'ops' })
  keep({ q: 'pdf', sort: 'name', tag: 'ops' })
  assert.equal(kept.get('k'), '{"sort":"new"}')
  keep({ ...first, tag: 'seo' })
  assert.equal(kept.get('k'), '{"tag":"seo"}')
  keep(first)
  assert.equal(kept.has('k'), false)
  delete globalThis.localStorage
})

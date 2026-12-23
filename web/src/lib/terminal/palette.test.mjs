import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./palette.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { goItems, paletteMatches, toolItems } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

const item = (label, over = {}) => ({ id: label, group: 'Actions', label, run() {}, ...over })
const labels = found => found.map(i => i.label)

test('every word must be there, in any order, in the label or the detail', () => {
  const items = [item('New shell on studio', { group: 'Machines' }), item('Deploy', { detail: 'docker compose up' }), item('Studio lights')]
  assert.deepEqual(labels(paletteMatches(items, 'studio shell')), ['New shell on studio'])
  assert.deepEqual(labels(paletteMatches(items, 'COMPOSE deploy')), ['Deploy'])
  assert.deepEqual(labels(paletteMatches(items, 'studio deploy')), [])
})

test('a label that starts with the query is first, then a word that does, then the rest, each as given', () => {
  const items = [item('Unzip'), item('Copy', { detail: 'zip' }), item('Make a zip'), item('Zip it'), item('Zoom'), item('Zip up')]
  assert.deepEqual(labels(paletteMatches(items, 'zip')), ['Zip it', 'Zip up', 'Make a zip', 'Unzip', 'Copy'])
})

test('what is found is kept in its group, the group of the best match first', () => {
  const items = [item('Copy the log'), item('Tail the log', { group: 'Saved commands' }), item('Log in again', { group: 'Saved commands' }), item('Clear the log')]
  assert.deepEqual(labels(paletteMatches(items, 'log')), ['Log in again', 'Tail the log', 'Copy the log', 'Clear the log'])
})

test('nothing typed keeps the given order, and leaves out what is only for finding', () => {
  const items = [item('Split right'), item('Search'), item('Copy'), item('checkout-api', { group: 'Go to' })]
  assert.deepEqual(labels(paletteMatches(items, '  ')), ['Split right', 'Search', 'Copy'])
  assert.deepEqual(labels(paletteMatches(items, 'check')), ['checkout-api'])
})

test('what cannot be done is still listed, with its reason', () => {
  const found = paletteMatches([item('Zoom', { off: 'This tab has one pane.' })], 'zoom')
  assert.equal(found[0].off, 'This tab has one pane.')
})

test('no more than the limit is listed', () => {
  assert.equal(paletteMatches(Array.from({ length: 90 }, (_, i) => item(`Shell ${i}`)), 'shell').length, 60)
  assert.equal(paletteMatches(Array.from({ length: 90 }, (_, i) => item(`Shell ${i}`)), 'shell', 5).length, 5)
})

test('a tool keeps its name, icon, reason and key', () => {
  let ran = 0
  const tools = [{ id: 'search', name: 'Search', label: 'Search', icon: 'search', hint: 'Search terminal output', off: '', run: () => ran++ },
    { id: 'earlier', name: 'Earlier output', label: 'Earlier output', hint: 'Read earlier terminal output', off: 'This pane has no terminal running.', run() {} }]
  const [search, earlier] = toolItems(tools, { search: 'Ctrl+Shift+F' })
  assert.deepEqual([search.group, search.label, search.icon, search.key, search.off], ['Actions', 'Search', 'search', 'Ctrl+Shift+F', ''])
  assert.deepEqual([earlier.key, earlier.off], [undefined, 'This pane has no terminal running.'])
  search.run(); assert.equal(ran, 1)
})

test('what the Jump box finds goes where it goes there, unless the page can open it itself', () => {
  const rows = [{ kind: 'session', label: 'Fix the build', detail: 'Session · studio', href: '/sessions?session=s1' }, { kind: 'machine', label: 'studio', detail: 'Machine', href: '/machines?machine=studio' }]
  const went = [], opened = []
  const items = goItems(rows, href => went.push(href), row => row.kind === 'session' && !!opened.push(row.label))
  assert.deepEqual(items.map(i => [i.group, i.label, i.detail]), [['Go to', 'Fix the build', 'Session · studio'], ['Go to', 'studio', 'Machine']])
  for (const i of items) i.run()
  assert.deepEqual([went, opened], [['/machines?machine=studio'], ['Fix the build']])
  assert.equal(new Set(items.map(i => i.id)).size, 2)
})

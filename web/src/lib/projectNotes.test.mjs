import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { compileModule } from 'svelte/compiler'

// What the tab keeps about projects' variables: whose it is, and that damaged storage is not trusted. Compiled as the app
// builds it, and loaded afresh for each test, as a reload would.
const dataUrl = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const source = ts.transpileModule(readFileSync(new URL('./projectNotes.svelte.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const compiled = compileModule(source, { generate: 'client', filename: 'projectNotes.svelte.js' }).js.code
  .replace(/'(svelte\/[a-z/]+)'/g, (_, name) => JSON.stringify(import.meta.resolve(name)))
let loads = 0
async function load(stored = {}) {
  const all = new Map(Object.entries(stored))
  globalThis.sessionStorage = { getItem: key => all.get(key) ?? null, setItem: (key, value) => all.set(key, value), removeItem: key => all.delete(key) }
  return { all, notes: await import(dataUrl(`${compiled}\n// ${++loads}`)) }
}
const texts = notes => notes.keptNotes().map(n => n.text)
const DOUBTS = 'reet.variable-doubts', KEPT = 'reet.kept-notes'
const doubt = { name: 'ONE', kind: 'save', was: null, answered: false, at: 1, routes: ['owton.io'], real: false }

test('a note names its project, and is told apart by the project and not by its name', async () => {
  const { notes } = await load()
  notes.setNotesOwner(1)
  notes.keepNote({ id: 'p1', name: 'Example' }, 'Enter ONE again.')
  notes.keepNote({ id: 'p2', name: 'Other' }, 'Enter ONE again.')
  notes.keepNote({ id: 'p3', name: 'Other' }, 'Enter ONE again.')
  // The newest first. The same said again of one project is not a second note, but is the newest.
  assert.deepEqual(texts(notes), ['Other: Enter ONE again.', 'Other: Enter ONE again.', 'Example: Enter ONE again.'])
  notes.keepNote({ id: 'p1', name: 'Example' }, 'Enter ONE again.')
  assert.deepEqual(texts(notes), ['Example: Enter ONE again.', 'Other: Enter ONE again.', 'Other: Enter ONE again.'])
})

test('a note dismissed twice takes no other with it', async () => {
  const { notes } = await load()
  notes.setNotesOwner(1)
  for (const id of ['p1', 'p2', 'p3']) notes.keepNote({ id, name: id }, 'Enter ONE again.')
  const [first] = notes.keptNotes()
  notes.dismissNote(first)
  notes.dismissNote(first)
  assert.deepEqual(texts(notes), ['p2: Enter ONE again.', 'p1: Enter ONE again.'])
})

test('stored entries without what they should hold are dropped', async () => {
  const note = { user: 1, project: 'p1', text: 'Example: Enter ONE again.' }
  const bad = [1, null, 'x', [], ['p1/ONE'], ['p1/ONE', null], ['p1/ONE', {}], [1, doubt], ...Object.keys(doubt).filter(k => k !== 'was').map(k => ['p1/ONE', { ...doubt, [k]: undefined }]),
    ['p1/ONE', { ...doubt, was: 'x' }], ['p1/ONE', { ...doubt, kind: 'x' }], ['p1/ONE', { ...doubt, routes: [1] }]]
  const { notes } = await load({
    [DOUBTS]: JSON.stringify([...bad, ['p1/GOOD', doubt], ['p1/LATER', { ...doubt, was: undefined }]]),
    [KEPT]: JSON.stringify([1, null, 'x', [], {}, { ...note, user: '1' }, { ...note, project: undefined }, { ...note, text: 7 }, note]),
  })
  assert.deepEqual([...notes.doubts.keys()], ['p1/GOOD', 'p1/LATER'])
  notes.setNotesOwner(1)
  assert.deepEqual(texts(notes), [note.text])
  for (const text of ['{', '{"a":1}', 'null', '7']) assert.equal((await load({ [DOUBTS]: text, [KEPT]: text })).notes.doubts.size, 0)
})

test('a change that ends after sign-out, or for another account, writes nothing', async () => {
  const { all, notes } = await load()
  notes.setNotesOwner(1)
  const write = notes.doubtsOfOwner()
  write('p1/ONE', doubt)
  assert.ok(all.has(DOUBTS))
  // From the moment of signing out, before the server has answered it.
  notes.forgetProjectNotes()
  write('p1/ONE', doubt)
  assert.equal(all.has(DOUBTS), false)
  notes.setNotesOwner(2)
  write('p1/ONE', doubt)
  assert.equal(all.has(DOUBTS), false)
  notes.setNotesOwner(1)
  write('p1/ONE', doubt)
  assert.ok(all.has(DOUBTS))
})

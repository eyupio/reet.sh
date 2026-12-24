import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

// The words of Community's Save and a list's Add all, which add skills Active (preselected) or Archived.
const source = ts.transpileModule(readFileSync(new URL('./addStatus.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const a = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

test('Add all says how many skills and machines before it sends', () => {
  assert.equal(a.addAllTitle(12, 3, 'active'), 'Put 12 skills on the 3 machines that follow your library?')
  assert.equal(a.addAllTitle(1, 3, 'active'), 'Put 1 skill on the 3 machines that follow your library?')
  assert.equal(a.addAllTitle(12, 1, 'active'), 'Put 12 skills on the machine that follows your library?')
  assert.equal(a.addAllTitle(12, 0, 'active'), 'Add 12 skills to your library?')
  assert.equal(a.addAllTitle(12, null, 'active'), 'Put 12 skills on machines that follow your library?')
  assert.equal(a.addAllTitle(12, 3, 'archived'), 'Add 12 skills to your library as Archived?')
})

test('Save and Add all say where the skills went', () => {
  assert.equal(a.savedNotice('pdf', 'active'), 'Saved pdf to your library as Active · going on machines that follow your library')
  assert.equal(a.savedNotice('pdf', 'archived'), 'Saved pdf to your library as Archived · kept off your machines')
  assert.equal(a.addedNotice(2, 'active'), 'Added 2 skills to your library as Active · going on machines that follow your library')
  assert.equal(a.addedNotice(1, 'archived'), 'Added 1 skill to your library as Archived · kept off your machines')
  assert.equal(a.addedNotice(0, 'active'), 'Every skill was already in your library. Nothing changed.')
  assert.equal(a.addAllBody, 'Active puts them on machines that follow your library. Archived keeps them in your library, off your machines.')
  assert.deepEqual(a.statusHint, { active: 'On machines that follow your library', archived: 'In your library, off your machines' })
})

test('A list added from an address says what went on the shelf and what was left alone', () => {
  assert.equal(a.importSummary(7, 5, 2), '7 skills · 5 new · 2 already in your library')
  assert.equal(a.importSummary(1, 1, 0), '1 skill · 1 new · 0 already in your library')
  assert.equal(a.importedNotice(5, 0), 'Added 5 skills.')
  assert.equal(a.importedNotice(1, 0), 'Added 1 skill.')
  assert.equal(a.importedNotice(5, 1), 'Added 5 skills. Left 1 alone: your library already has a skill of that name.')
  assert.equal(a.importedNotice(5, 2), 'Added 5 skills. Left 2 alone: your library already has skills of those names.')
  assert.equal(a.importedNotice(0, 2), 'Nothing was added. Left 2 alone: your library already has skills of those names.')
})

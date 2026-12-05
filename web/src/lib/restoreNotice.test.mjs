import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const { outputText } = ts.transpileModule(readFileSync(new URL('./restoreNotice.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { restoreNotice } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

test('a restore with nothing left out says only how many came back', () => {
  assert.equal(restoreNotice({ restored: 1 }), 'Restored 1 skill')
  assert.equal(restoreNotice({ restored: 2, skipped: [] }), 'Restored 2 skills')
})

test('a restore names the skills left out for a name the library already has', () => {
  assert.equal(
    restoreNotice({ restored: 3, skipped: ['beta/skills/review', 'x/y/z'] }),
    'Restored 3 skills. Left out 2 with a name your library already has: beta/skills/review, x/y/z.',
  )
})

test('an archive import says how many came back with their files', () => {
  assert.equal(restoreNotice({ restored: 3, withFiles: 2, skipped: [] }), 'Restored 3 skills, 2 with their files')
  assert.equal(restoreNotice({ restored: 1, withFiles: 1 }), 'Restored 1 skill, 1 with its files')
  assert.equal(restoreNotice({ restored: 2, withFiles: 0 }), 'Restored 2 skills, none with their files')
})

test('an archive import names each skill whose files reet would not hold, and why', () => {
  assert.equal(
    restoreNotice({ restored: 1, withFiles: 1, skipped: ['beta'], refused: [{ name: 'leaky', reason: 'reet will not hold its file .env (credential or configuration path)' }] }),
    'Restored 1 skill, 1 with its files. Left out 1 with a name your library already has: beta. Left out leaky: reet will not hold its file .env (credential or configuration path).',
  )
})

test('the export says what each way out holds', () => {
  const page = readFileSync(new URL('./Tools.svelte', import.meta.url), 'utf8')
  assert.match(page, /JSON \(list of skills, no files\)/)
  assert.match(page, /Archive with files \(\.tar\.gz\)/)
  assert.match(page, /JSON does not hold the skills' files/)
  assert.match(page, /The archive holds each skill's current files/)
  assert.match(page, /Restore from an archive/)
  assert.doesNotMatch(page, /—/)
})

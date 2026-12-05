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

test('the export says what the JSON backup leaves out', () => {
  const page = readFileSync(new URL('./Tools.svelte', import.meta.url), 'utf8')
  assert.match(page, /JSON \(list of skills, no files\)/)
  assert.match(page, /does not hold the skills' files/)
})

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./themes.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const t = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

test('search highlights follow the terminal palette, not the application theme', () => {
  for (const palette of t.terminalPalettes) assert.equal(t.themeIsDark(palette.colors), palette.id !== 'paper', palette.name)
  // A missing palette falls back to a dark or light background with the application theme.
  assert.equal(t.themeIsDark(t.paletteFor('nope', true)), true)
  assert.equal(t.themeIsDark(t.paletteFor('nope', false)), false)
})

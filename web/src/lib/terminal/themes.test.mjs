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

test('following the app gives Moss in the dark and Paper in the light, and Ember is still there for who chose it', () => {
  const moss = t.paletteFor('system', true)
  assert.equal(moss.background, '#191c18')
  assert.equal(moss.foreground, '#e6e8dd')
  assert.equal(t.paletteFor('system', false).background, '#fbf9f5')
  assert.equal(t.paletteFor('ember', true).background, '#211b17')
})

const light = hex => { const [r, g, b] = [1, 3, 5].map(at => parseInt(hex.slice(at, at + 2), 16) / 255).map(c => c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4); return 0.2126 * r + 0.7152 * g + 0.0722 * b }
const contrast = (a, b) => { const [x, y] = [light(a), light(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05) }

test('every theme is there to choose, and is read easily on its own background', () => {
  assert.deepEqual(t.terminalPalettes.map(p => p.name), ['Moss', 'Midnight', 'Dusk', 'Fjord', 'Graphite', 'Ember', 'Paper', 'High contrast'])
  const hues = ['red', 'green', 'yellow', 'blue', 'magenta', 'cyan']
  for (const { name, colors } of t.terminalPalettes) {
    const least = name === 'High contrast' ? 7 : 4.5
    for (const key of ['foreground', ...hues, ...hues.map(h => `bright${h[0].toUpperCase()}${h.slice(1)}`)])
      assert.ok(contrast(colors[key], colors.background) >= least, `${name} ${key} ${contrast(colors[key], colors.background).toFixed(2)}`)
    // Text stays readable where it is selected.
    assert.ok(contrast(colors.foreground, colors.selectionBackground) >= 4.5, `${name} selection`)
  }
})

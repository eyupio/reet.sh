import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const js = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const url = text => `data:text/javascript;base64,${Buffer.from(text).toString('base64')}`
const themes = url(js('./themes.ts')), sizing = url(js('./sizing.ts'))
const kept = new Map()
globalThis.localStorage = { getItem: key => kept.get(key) ?? null, setItem: (key, value) => kept.set(key, value), removeItem: key => kept.delete(key) }
const { fontFor, look, LINE_HEIGHT, paletteOn, readLook, setLook, terminalPaint } = await import(url(js('./appearance.ts').replaceAll("'./themes'", JSON.stringify(themes)).replaceAll("'./sizing'", JSON.stringify(sizing)).replaceAll("'svelte/store'", JSON.stringify(import.meta.resolve('svelte/store')))))
const now = () => { let value; look.subscribe(v => (value = v))(); return value }
const read = saved => readLook(key => saved[key] ?? null)
const defaults = { palette: 'system', font: null, cursor: 'bar', spacing: 'normal', copyOnSelect: false, suggest: true, machines: {} }

test('nothing saved gives the defaults', () => {
  assert.deepEqual(read({}), defaults)
  assert.deepEqual(LINE_HEIGHT, { tight: 1, normal: 1.1, roomy: 1.3 })
})

test('what was saved before this page knew spacing is still read', () => {
  assert.deepEqual(read({ 'reet-terminal-palette': 'ember', 'reet-terminal-font': '16', 'reet-terminal-cursor': 'block', 'reet-terminal-copy-on-select': '1', 'reet-terminal-suggest': '0' }),
    { ...defaults, palette: 'ember', font: 16, cursor: 'block', copyOnSelect: true, suggest: false })
})

test('a value that cannot be read gives the default for that setting alone', () => {
  assert.deepEqual(read({ 'reet-terminal-palette': 'gone', 'reet-terminal-font': '400', 'reet-terminal-cursor': 'beam', 'reet-terminal-spacing': 'roomy', 'reet-terminal-machine-palettes': '{not json' }), { ...defaults, spacing: 'roomy' })
  assert.deepEqual(read({ 'reet-terminal-spacing': 'wide', 'reet-terminal-machine-palettes': JSON.stringify({ a1: 'dusk', a2: 'gone', a3: 7 }) }), { ...defaults, machines: { a1: 'dusk' } })
  for (const odd of ['[]', '"dusk"', 'null', '3']) assert.deepEqual(read({ 'reet-terminal-machine-palettes': odd }).machines, {}, odd)
  // Reading that throws, as in a browser that keeps nothing for this site, gives them all.
  assert.deepEqual(readLook(() => { throw new Error('denied') }), defaults)
})

test('a machine with a theme of its own has it, and any other has the one for all', () => {
  const l = { ...defaults, palette: 'midnight', machines: { a1: 'dusk' } }
  assert.equal(paletteOn(l, 'a1'), 'dusk')
  assert.equal(paletteOn(l, 'a2'), 'midnight')
  assert.equal(paletteOn(l, 'constructor'), 'midnight')
})

test('what stands in a terminal has the colours of its theme, light and dark', () => {
  const l = { ...defaults, machines: { a1: 'dusk' } }
  assert.match(terminalPaint(l, 'a1'), /^--card:light-dark\(#1f1b2e, #1f1b2e\);--ink:light-dark\(#e4def5, #e4def5\);/)
  assert.match(terminalPaint(l, 'a2'), /^--card:light-dark\(#fbf9f5, #191c18\);--ink:light-dark\(#292621, #e6e8dd\);/)
})

test('a change is told to every pane and saved, and only what changed is written', () => {
  kept.clear()
  setLook({ spacing: 'tight' })
  assert.equal(now().spacing, 'tight')
  assert.deepEqual([...kept], [['reet-terminal-spacing', 'tight']])
  setLook({ machines: { a1: 'fjord' } }); setLook({ font: 18, cursor: 'underline', copyOnSelect: true, suggest: false, palette: 'dusk' })
  assert.deepEqual(readLook(key => kept.get(key) ?? null), now())
  // Back to the theme for all machines: the machine has no entry.
  setLook({ machines: {} })
  assert.deepEqual(read(Object.fromEntries(kept)).machines, {})
})

test('a wider line has its own font for the borders programs draw, and a tight one needs none', () => {
  assert.doesNotMatch(fontFor('tight'), /reet box/)
  assert.match(fontFor('normal'), /^"reet box normal", /)
  assert.match(fontFor('roomy'), /^"reet box roomy", /)
  const css = readFileSync(new URL('../../app.css', import.meta.url), 'utf8')
  for (const [name, adjust] of [['reet box normal', '114%'], ['reet box roomy', '136%']]) assert.match(css, new RegExp(`font-family: '${name}';[^}]*size-adjust: ${adjust};[^}]*unicode-range: U\\+2500-2590`), name)
})

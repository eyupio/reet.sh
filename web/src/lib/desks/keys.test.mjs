import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const js = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const url = text => `data:text/javascript;base64,${Buffer.from(text).toString('base64')}`
const shortcuts = url(js('../terminal/shortcuts.ts').replaceAll("'svelte/store'", JSON.stringify(import.meta.resolve('svelte/store'))))
const own = (await import(shortcuts)).defaults(false)
const desk = await import(url(js('./keys.ts').replaceAll("'../terminal/shortcuts'", JSON.stringify(shortcuts))))
const k = { deskKey: (e, now = own) => desk.deskKey(e, now) }

const chord = (code, over = {}) => ({ altKey: true, shiftKey: true, ctrlKey: false, metaKey: false, code, ...over })

test('each Alt+Shift chord names its action', () => {
  const want = {
    KeyD: 'splitRight', KeyE: 'splitDown', ArrowLeft: 'focusLeft', ArrowRight: 'focusRight', ArrowUp: 'focusUp', ArrowDown: 'focusDown',
    KeyZ: 'zoom', KeyW: 'closePane', KeyT: 'newTab', BracketLeft: 'prevTab', BracketRight: 'nextTab', KeyK: 'commandBar', KeyP: 'palette', KeyA: 'typeAll', KeyH: 'keys',
  }
  for (const [code, action] of Object.entries(want)) assert.equal(k.deskKey(chord(code)), action, code)
})

test('Alt+Shift+1 to 9 pick a tab by number, from 1', () => {
  for (let n = 1; n <= 9; n++) assert.deepEqual(k.deskKey(chord(`Digit${n}`)), { tab: n })
  assert.equal(k.deskKey(chord('Digit0')), null)
})

test('anything that is not exactly Alt+Shift is left to the shell', () => {
  assert.equal(k.deskKey({ altKey: false, shiftKey: false, ctrlKey: false, metaKey: false, code: 'KeyD' }), null, 'plain d')
  assert.equal(k.deskKey(chord('KeyD', { altKey: false, ctrlKey: true })), null, 'Ctrl+Shift+D')
  assert.equal(k.deskKey(chord('KeyD', { shiftKey: false })), null, 'Alt+D')
  assert.equal(k.deskKey(chord('KeyD', { ctrlKey: true })), null, 'Ctrl+Alt+Shift+D')
  assert.equal(k.deskKey(chord('KeyD', { metaKey: true })), null, 'Meta+Alt+Shift+D')
  assert.equal(k.deskKey(chord('KeyM')), null, 'Maximise is the terminal’s')
  assert.equal(k.deskKey(chord('KeyF', { altKey: false, ctrlKey: true })), null, 'Search is the terminal’s')
  assert.equal(k.deskKey(chord('KeyQ')), null)
})

test('a key that has been changed works in its new place and no longer in the old', () => {
  const now = { ...own, splitRight: { ctrl: true, alt: false, shift: true, meta: false, code: 'KeyU' } }
  assert.equal(k.deskKey(chord('KeyU', { altKey: false, ctrlKey: true }), now), 'splitRight')
  assert.equal(k.deskKey(chord('KeyD'), now), null)
  assert.equal(k.deskKey(chord('ArrowLeft'), now), 'focusLeft')
})

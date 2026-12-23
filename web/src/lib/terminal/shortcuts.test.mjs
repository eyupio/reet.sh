import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./shortcuts.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText.replaceAll("'svelte/store'", JSON.stringify(import.meta.resolve('svelte/store')))
const k = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

const chord = (held, code) => ({ ctrl: held.includes('C'), alt: held.includes('A'), shift: held.includes('S'), meta: held.includes('M'), code })
const press = (held, code, over = {}) => ({ ctrlKey: held.includes('C'), altKey: held.includes('A'), shiftKey: held.includes('S'), metaKey: held.includes('M'), code, getModifierState: () => false, ...over })
const pc = k.defaults(false), mac = k.defaults(true)
const why = (held, code, id = 'zoom', now = pc, onMac = false) => k.refusal(chord(held, code), id, now, onMac)

test('the keys a desk and a terminal had are where they were', () => {
  const want = { splitRight: 'KeyD', splitDown: 'KeyE', zoom: 'KeyZ', typeAll: 'KeyA', closePane: 'KeyW', newTab: 'KeyT', prevTab: 'BracketLeft', nextTab: 'BracketRight', commandBar: 'KeyK', keys: 'KeyH', palette: 'KeyP', maximise: 'KeyM' }
  for (const [id, code] of Object.entries(want)) for (const all of [pc, mac]) assert.deepEqual(all[id], chord('AS', code), id)
  assert.deepEqual([pc.copy, pc.search, mac.copy, mac.search], [chord('CS', 'KeyC'), chord('CS', 'KeyF'), chord('M', 'KeyC'), chord('MS', 'KeyF')])
  assert.deepEqual(Object.keys(pc).sort(), k.SHORTCUTS.map(s => s.id).sort())
  // No default is a key that this same page would refuse, except a Mac's own Copy.
  for (const [now, onMac] of [[pc, false], [mac, true]]) for (const id of Object.keys(now)) assert.equal(k.refusal(now[id], id, now, onMac), '', id)
})

test('a key that belongs to something else is refused, and says to what', () => {
  assert.equal(why('', 'KeyX'), 'Hold Ctrl or Alt with it. On its own it types in the shell.')
  assert.equal(why('S', 'KeyX'), 'Hold Ctrl or Alt with it. On its own it types in the shell.')
  assert.equal(why('', 'KeyX', 'zoom', mac, true), 'Hold Cmd, Option or Ctrl with it. On its own it types in the shell.')
  for (const code of ['KeyC', 'KeyD', 'KeyX', 'BracketLeft', 'Space']) for (const onMac of [false, true]) assert.equal(why('C', code, 'zoom', onMac ? mac : pc, onMac), `Ctrl+${k.chordLabel(chord('', code), false)} belongs to the shell. Hold Shift as well.`)
  for (const code of ['KeyT', 'KeyN', 'KeyW', 'Tab']) assert.equal(why('CS', code), `The browser keeps Ctrl+Shift+${code.replace('Key', '')}.`)
  for (const code of ['KeyT', 'KeyN', 'KeyW', 'KeyQ', 'Tab', 'KeyL', 'KeyR', 'Digit3']) assert.equal(why('M', code, 'zoom', mac, true), `The browser or your Mac keeps Cmd+${code.replace(/Key|Digit/, '')}.`)
  assert.equal(why('MS', 'KeyT', 'zoom', mac, true), 'The browser or your Mac keeps Cmd+Shift+T.')
  assert.match(why('M', 'KeyC', 'zoom', { ...mac, copy: chord('MS', 'KeyU') }, true), /keeps Cmd\+C/, 'copying stays where a Mac has it')
  assert.equal(why('M', 'KeyX'), 'Your computer keeps that key for itself.')
  assert.equal(why('A', 'F4'), 'Your computer keeps that key for itself.')
  for (const code of ['ArrowLeft', 'Digit1', 'Digit9']) assert.match(why('AS', code), /^Alt\+Shift\+(arrows|1 to 9) .* and cannot be changed\.$/)
  assert.equal(why('CS', 'KeyV'), 'Ctrl+Shift+V pastes and cannot be changed.')
  assert.equal(why('M', 'KeyV', 'zoom', mac, true), 'Cmd+V pastes and cannot be changed.')
  assert.equal(why('AS', 'KeyD'), 'Split right has Alt+Shift+D.')
  assert.equal(why('AS', 'KeyZ'), '', 'its own key')
  for (const [held, code] of [['AS', 'KeyG'], ['CS', 'KeyU'], ['A', 'Enter'], ['C', 'F9'], ['CS', 'Digit1']]) assert.equal(why(held, code), '', held + code)
  assert.equal(why('MA', 'KeyX', 'zoom', mac, true), '')
})

test('AltGr types a character, so it is never a shortcut', () => {
  assert.equal(k.pressed(press('CA', 'KeyQ', { getModifierState: name => name === 'AltGraph' })), null)
  assert.equal(why('CA', 'KeyQ'), 'Ctrl+Alt types a character on many keyboards.')
  assert.equal(why('CA', 'KeyQ', 'zoom', mac, true), '')
})

test('a modifier alone, or a key the browser cannot name, is not a press', () => {
  for (const code of ['ShiftLeft', 'ControlRight', 'AltLeft', 'AltRight', 'MetaLeft', 'OSLeft', 'CapsLock', 'Fn', '', 'Unidentified']) assert.equal(k.pressed(press('A', code)), null, code)
  assert.deepEqual(k.pressed(press('AS', 'KeyD')), chord('AS', 'KeyD'))
  // The browser on some systems sends a press without a way to ask about AltGr.
  assert.deepEqual(k.pressed(press('AS', 'KeyD', { getModifierState: undefined })), chord('AS', 'KeyD'))
})

test('a press finds the action that has it now', () => {
  const now = { ...pc, zoom: chord('CS', 'KeyU') }
  assert.equal(k.shortcutFor(press('AS', 'KeyD'), now), 'splitRight')
  assert.equal(k.shortcutFor(press('CS', 'KeyU'), now), 'zoom')
  assert.equal(k.shortcutFor(press('AS', 'KeyZ'), now), null)
  assert.equal(k.shortcutFor(press('ASC', 'KeyD'), now), null)
})

test('keys are read the way they are written on the keyboard', () => {
  const label = (held, code, onMac = false) => k.chordLabel(chord(held, code), onMac)
  assert.equal(label('AS', 'KeyD'), 'Alt+Shift+D')
  assert.equal(label('AS', 'BracketLeft'), 'Alt+Shift+[')
  assert.equal(label('CS', 'Digit4'), 'Ctrl+Shift+4')
  assert.equal(label('MS', 'KeyF', true), 'Cmd+Shift+F')
  assert.equal(label('AS', 'KeyD', true), 'Option+Shift+D')
  assert.equal(label('A', 'ArrowUp'), 'Alt+Up')
  assert.equal(label('A', 'Backquote'), 'Alt+`')
  assert.equal(label('C', 'F9'), 'Ctrl+F9')
})

test('what was saved is read back, and anything damaged gives the defaults', () => {
  const saved = { zoom: chord('CS', 'KeyU'), splitRight: chord('AS', 'KeyE'), splitDown: chord('AS', 'KeyD') }
  assert.deepEqual(k.readShortcuts(JSON.stringify(saved), false), { ...pc, ...saved }, 'two that swapped')
  for (const raw of [null, '', '{not json', '[]', 'null', '7', '"zoom"']) assert.deepEqual(k.readShortcuts(raw, false), pc, String(raw))
  // Only the damaged one, or one this page does not know, is left out.
  assert.deepEqual(k.readShortcuts(JSON.stringify({ zoom: chord('CS', 'KeyU'), splitDown: { code: 4 }, newTab: null, constructor: chord('CS', 'KeyU'), gone: chord('CS', 'KeyU') }), false), { ...pc, zoom: chord('CS', 'KeyU') })
  // Two on one key, or a key that is refused: which one was meant cannot be known.
  assert.deepEqual(k.readShortcuts(JSON.stringify({ zoom: chord('CS', 'KeyU'), newTab: chord('CS', 'KeyU') }), false), pc)
  assert.deepEqual(k.readShortcuts(JSON.stringify({ zoom: chord('C', 'KeyC') }), false), pc)
})

test('only what differs from the defaults is saved, and Reset forgets it', () => {
  const kept = new Map()
  globalThis.localStorage = { getItem: key => kept.get(key) ?? null, setItem: (key, value) => kept.set(key, value), removeItem: key => kept.delete(key) }
  let now; k.shortcuts.subscribe(v => (now = v))
  k.setShortcut('zoom', chord('CS', 'KeyU'))
  assert.deepEqual(now.zoom, chord('CS', 'KeyU'))
  assert.deepEqual(JSON.parse(kept.get('reet-terminal-shortcuts')), { zoom: chord('CS', 'KeyU') })
  k.setShortcut('newTab', chord('CS', 'KeyY')); k.setShortcut('zoom', null)
  assert.deepEqual(JSON.parse(kept.get('reet-terminal-shortcuts')), { newTab: chord('CS', 'KeyY') })
  k.resetShortcuts()
  assert.deepEqual(now, pc); assert.equal(kept.size, 0)
})

test('AltGr types a character, but on a Mac Option is a key like any other, whatever the browser calls it', () => {
  const press = { ctrlKey: false, altKey: true, shiftKey: true, metaKey: false, code: 'KeyD', getModifierState: name => name === 'AltGraph' }
  assert.equal(k.pressed(press, false), null)
  assert.deepEqual(k.pressed(press, true), chord('AS', 'KeyD'))
})

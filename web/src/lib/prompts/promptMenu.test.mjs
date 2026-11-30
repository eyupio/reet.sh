import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { compileModule } from 'svelte/compiler'

// The saved-prompts menu a backslash token opens, shared by the four prompt fields. The state is compiled as the app builds it
// (a .svelte.ts module); the library read is stood in for and waits until the test answers it.
const dataUrl = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const transpile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const library = dataUrl('export const readPromptLibrary = signal => globalThis.__promptRead(signal)')
const prompts = dataUrl(transpile('../terminal/prompts.ts'))
const compiled = compileModule(transpile('./promptMenu.svelte.ts'), { generate: 'client', filename: 'promptMenu.svelte.js' }).js.code
  .replace("'svelte/internal/client'", JSON.stringify(import.meta.resolve('svelte/internal/client')))
  .replace("'./library'", JSON.stringify(library))
  .replace("'../terminal/prompts'", JSON.stringify(prompts))
const { PromptMenu } = await import(dataUrl(compiled))

const settle = () => new Promise(resolve => setImmediate(resolve))
const stored = { prompts: [{ id: 'p1', title: 'Review' }], skills: {} }
function reads() {
  const calls = []
  globalThis.__promptRead = signal => new Promise((resolve, reject) => calls.push({ signal, resolve, reject }))
  return calls
}
const keyEvent = (key, over = {}) => ({ key, shiftKey: false, isComposing: false, preventDefault() { this.prevented = true }, stopPropagation() { this.stopped = true }, ...over })

test('a token opens the menu and reads the library once, however often the menu opens', async () => {
  const calls = reads()
  const menu = new PromptMenu(() => false)
  menu.typed('Please \\rev')
  assert.deepEqual({ ...menu.trigger }, { start: 7, query: 'rev' })
  assert.equal(menu.loading, true)
  calls[0].resolve(stored)
  await settle()
  assert.equal(menu.loading, false)
  assert.deepEqual(menu.library, stored)
  menu.typed('Please \\revi')
  menu.close(false)
  menu.typed('Please \\rev')
  assert.equal(calls.length, 1)
})

test('a page that is blocked never opens the menu or reads the library', () => {
  const calls = reads()
  let blocked = true
  const menu = new PromptMenu(() => blocked)
  menu.typed('\\rev')
  assert.equal(menu.trigger, null)
  assert.equal(calls.length, 0)
  blocked = false
  menu.typed('\\rev')
  assert.equal(menu.trigger?.query, 'rev')
})

test('a read that fails says why, or says the plain sentence, and is tried again when the menu next opens', async () => {
  const calls = reads()
  const menu = new PromptMenu(() => false)
  menu.typed('\\a')
  calls[0].reject(new Error('The saved prompts are not available.'))
  await settle()
  assert.equal(menu.error, 'The saved prompts are not available.')
  assert.equal(menu.loading, false)
  menu.close(false)
  menu.typed('\\a')
  assert.equal(menu.loading, true)
  assert.equal(menu.error, '')
  calls[1].reject(new Error(''))
  await settle()
  assert.equal(menu.error, 'Prompts could not be read. Try again.')
})

test('Escape shuts the menu until its token is gone', () => {
  reads()
  const menu = new PromptMenu(() => false)
  menu.typed('\\a')
  const escape = keyEvent('Escape')
  assert.equal(menu.keys(escape), true)
  assert.equal(escape.prevented && escape.stopped, true)
  assert.equal(menu.trigger, null)
  menu.typed('\\ab')
  assert.equal(menu.trigger, null, 'still shut while the same token is being typed')
  menu.typed('done')
  menu.typed('\\a')
  assert.equal(menu.trigger?.query, 'a', 'a new token opens it again')
})

test('a picked prompt goes where the token was and shuts the menu, and one that is too long leaves it open', () => {
  reads()
  const menu = new PromptMenu(() => false)
  assert.equal(menu.insert('abc', 'x', 100), null, 'nothing to insert into while it is shut')
  menu.typed('Hi \\re')
  const out = menu.insert('Hi \\re', 'Review this.', 100)
  assert.deepEqual({ ...out }, { draft: 'Hi Review this.', caret: 15 })
  assert.equal(menu.trigger, null)
  menu.typed('Hi \\re')
  assert.equal(menu.trigger, null, 'a picked prompt keeps the menu shut for that token')
  menu.typed('')
  menu.typed('\\re')
  const tooLong = menu.insert('\\re', 'x'.repeat(50), 10)
  assert.ok('error' in tooLong)
  assert.equal(menu.trigger?.query, 're')
})

test('the arrow keys and Enter go to the menu, Tab lets go of it, and other keys are left to the page', () => {
  reads()
  const menu = new PromptMenu(() => false)
  const moves = []
  menu.el = { move: step => moves.push(step), choose: () => moves.push('choose') }
  assert.equal(menu.keys(keyEvent('ArrowDown')), false, 'a shut menu takes no keys')
  menu.typed('\\a')
  assert.equal(menu.keys(keyEvent('ArrowDown')), true)
  assert.equal(menu.keys(keyEvent('ArrowUp')), true)
  assert.equal(menu.keys(keyEvent('Enter', { shiftKey: true })), false)
  assert.equal(menu.keys(keyEvent('Enter', { isComposing: true })), false)
  assert.equal(menu.keys(keyEvent('Enter')), true)
  assert.deepEqual(moves, [1, -1, 'choose'])
  assert.equal(menu.keys(keyEvent('a')), false)
  assert.equal(menu.keys(keyEvent('Tab')), false)
  assert.equal(menu.trigger, null)
  menu.typed('\\ab')
  assert.equal(menu.trigger?.query, 'ab', 'Tab did not dismiss it for good')
})

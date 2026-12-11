import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { replacementFor, terminalReplacement } = await import(`data:text/javascript;base64,${Buffer.from(compile('./inputReplacement.ts')).toString('base64')}`)

const bridge = value => {
  const textarea = { value }
  const sent = []
  return { textarea, sent, ...terminalReplacement({ textarea, send: bytes => sent.push(bytes) }) }
}

const apply = (line, bytes) => {
  const out = Array.from(line)
  for (const ch of Array.from(bytes)) ch === '\x7f' ? out.pop() : out.push(ch)
  return out.join('')
}

test('a composition that replaces a word backspaces the old word and sends the new one once', () => {
  const input = bridge('teh')
  input.compositionstart()
  input.textarea.value = 'the'
  input.input({ inputType: 'insertCompositionText', isComposing: true })
  assert.deepEqual(input.sent, [])
  input.input({ inputType: 'insertFromComposition', isComposing: false })
  assert.deepEqual(input.sent, ['\x7f\x7fhe'])
  assert.equal(apply('teh', input.sent.join('')), 'the')
})

test('a composition that ends without a final input is still corrected', async () => {
  const input = bridge('teh')
  input.compositionstart()
  input.textarea.value = 'the'
  input.compositionend()
  await new Promise(resolve => setTimeout(resolve, 0))
  assert.deepEqual(input.sent, ['\x7f\x7fhe'])
})

test('the composition-end fallback accounts for the longer word xterm sends first', async () => {
  const input = bridge('teh')
  input.compositionstart()
  input.textarea.value = 'their'
  input.compositionend()
  await new Promise(resolve => setTimeout(resolve, 0))
  const xtermTail = 'their'.slice('teh'.length)
  assert.equal(apply('teh', xtermTail + input.sent.join('')), 'their')
})

test('a length-changing composition leaves only the corrected word', () => {
  const input = bridge('teh')
  input.compositionstart()
  input.textarea.value = 'their'
  input.input({ inputType: 'insertFromComposition', isComposing: false })
  assert.deepEqual(input.sent, ['\x7f\x7fhe'])
  assert.equal(apply('teh', input.sent.join('') + 'ir'), 'their')
})

test('a composition that only appends leaves the new text to xterm', () => {
  const input = bridge('abc')
  input.compositionstart()
  input.textarea.value = 'abc漢'
  input.input({ inputType: 'insertFromComposition', isComposing: false })
  assert.deepEqual(input.sent, [])
})

test('insertReplacementText replaces the typed word', () => {
  const input = bridge('teh')
  input.beforeinput({ isComposing: false })
  input.textarea.value = 'the'
  input.input({ inputType: 'insertReplacementText', isComposing: false })
  assert.deepEqual(input.sent, ['\x7f\x7fhe'])
})

test('a phone correction that deletes a word backspaces it', () => {
  const input = bridge('hello world')
  input.beforeinput({ isComposing: false })
  input.textarea.value = 'hello '
  input.input({ inputType: 'deleteContentBackward', isComposing: false })
  assert.deepEqual(input.sent, ['\x7f\x7f\x7f\x7f\x7f'])
})

test('a word deletion on a phone counts the DEL xterm sends on keydown 229', () => {
  const input = bridge('hello world')
  input.keydown({ keyCode: 229 })
  input.beforeinput({ isComposing: false })
  input.textarea.value = 'hello '
  input.input({ inputType: 'deleteContentBackward', isComposing: false })
  assert.deepEqual(input.sent, ['\x7f\x7f\x7f\x7f'])
  assert.equal(apply('hello world', '\x7f' + input.sent.join('')), 'hello ')
})

test('one Backspace is left to xterm, which already sent it', () => {
  const input = bridge('hello')
  input.beforeinput({ isComposing: false })
  input.textarea.value = 'hell'
  input.input({ inputType: 'deleteContentBackward', isComposing: false })
  assert.deepEqual(input.sent, [])
})

test('normal typing and an unchanged value send nothing', () => {
  const input = bridge('ab')
  input.beforeinput({ isComposing: false })
  input.textarea.value = 'abc'
  input.input({ inputType: 'insertText', isComposing: false })
  assert.deepEqual(input.sent, [])
  input.input({ inputType: 'insertReplacementText', isComposing: false })
  assert.deepEqual(input.sent, [])
  assert.equal(replacementFor('ab', 'abc'), 'c')
})

test('an emoji is one code point, not two', () => {
  const input = bridge('a😀')
  input.beforeinput({ isComposing: false })
  input.textarea.value = 'a😎'
  input.input({ inputType: 'insertReplacementText', isComposing: false })
  assert.deepEqual(input.sent, ['\x7f😎'])
})

test('typing a word then correcting it replaces the word once', () => {
  const input = bridge('')
  input.compositionstart()
  input.textarea.value = 'teh'
  input.input({ inputType: 'insertFromComposition', isComposing: false })
  assert.deepEqual(input.sent, [])
  input.compositionstart()
  input.textarea.value = 'the'
  input.input({ inputType: 'insertCompositionText', isComposing: true })
  assert.deepEqual(input.sent, [])
  input.input({ inputType: 'insertFromComposition', isComposing: false })
  assert.deepEqual(input.sent, ['\x7f\x7fhe'])
  assert.equal(apply('teh', input.sent.join('')), 'the')
})

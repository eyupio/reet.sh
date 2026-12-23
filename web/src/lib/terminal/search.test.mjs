import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./search.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText.replace("'./linkify'", JSON.stringify('data:text/javascript,export const rowText = () => {}'))
const { patternError, matches, segments, MOST } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

const hits = (text, query, pattern) => segments(text, query, pattern).filter(s => s.hit).map(s => s.text)

test('a pattern is read a line at a time', () => {
  assert.deepEqual(hits('error: one\n an error: two\nError: three', '^error:', true), ['error:', 'Error:'])
  assert.deepEqual(hits('one\ntwo', 'e\\st', true), [])
  assert.deepEqual(hits('one\ntwo', 'o$', true), ['o'])
})

test('a run is one match, and a group does not split it', () => {
  assert.deepEqual(hits('port 1234 and 56', '\\d+', true), ['1234', '56'])
  assert.deepEqual(segments('xaby', '(a)(b)', true), [{ text: 'x', hit: false }, { text: 'ab', hit: true }, { text: 'y', hit: false }])
})

test('what can match nothing marks only what it found, and ends', () => {
  assert.deepEqual(hits('baab', 'a*', true), ['aa'])
  assert.deepEqual(segments('one\ntwo', '^', true), [{ text: 'one\ntwo', hit: false }])
  assert.deepEqual(segments('one', '', true), [{ text: 'one', hit: false }])
})

test('a bracket is a letter until the switch is on, and then an error', () => {
  assert.deepEqual(hits('a[0] = b[1]', '[', false), ['[', '['])
  assert.equal(patternError('[', false), '')
  assert.equal(patternError('[', true), 'That pattern is not valid.')
  assert.equal(patternError('^ok$', true), '')
  assert.deepEqual(hits('a[0]', '[', true), [])
  assert.deepEqual(hits('Ab aB', 'ab', false), ['Ab', 'aB'])
})

test('nothing of the text is lost, and the marks stop at the most', () => {
  const text = 'one 1\r\n\n two 22 \n'
  assert.equal(segments(text, '\\d+', true).map(s => s.text).join(''), text)
  const long = `${'.'.repeat(80)}\n`.repeat(100)
  assert.equal(hits(long, '.', true).length, MOST)
  assert.equal(segments(long, '.', true).map(s => s.text).join(''), long)
})

test('matches say where they stand in a line', () => {
  assert.deepEqual(matches('a 12 b 3', '\\d+', true), [{ at: 2, length: 2 }, { at: 7, length: 1 }])
})

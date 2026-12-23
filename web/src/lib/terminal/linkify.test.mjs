import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./linkify.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { linksIn, rowText } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

const row = (text, wrapped = false) => ({ text, wrapped })
const urls = text => linksIn([row(text)], 0).map(l => l.url)

test('an address is found whole, and where it stands', () => {
  assert.deepEqual(linksIn([row('see https://example.test/a?b=1 now')], 0), [{ url: 'https://example.test/a?b=1', from: { row: 0, col: 4 }, to: { row: 0, col: 29 } }])
  assert.deepEqual(urls('http://127.0.0.1:8080/ HTTPS://Example.test/A#b,c%20d'), ['http://127.0.0.1:8080/', 'HTTPS://Example.test/A#b,c%20d'])
  assert.deepEqual(urls('https://fr.example.test/wiki/Café'), ['https://fr.example.test/wiki/Café'])
})

test('what stands round an address is not part of it', () => {
  const same = 'https://example.test/a'
  for (const text of [`${same}.`, `${same},`, `${same}...`, `(${same})`, `[${same}]`, `<${same}>`, `"${same}"`, `'${same}'`, `**${same}**`, `│${same}│`, `(see ${same}).`, `${same}:`, `\`${same}\``]) assert.deepEqual(urls(text), [same], text)
  assert.deepEqual(urls('https://example.test/Moss_(plant)'), ['https://example.test/Moss_(plant)'])
  assert.deepEqual(urls('(https://example.test/Moss_(plant))'), ['https://example.test/Moss_(plant)'])
})

test('only http and https, and only with a host', () => {
  for (const text of ['ftp://example.test/a', 'javascript:alert(1)', 'example.test/a', 'www.example.test', 'file:///etc/passwd', 'https://', 'https://.', 'xhttps://example.test']) assert.deepEqual(urls(text), [], text)
})

test('an address that runs on to the next row is one, from either row', () => {
  const rows = [row('  open https://exam'), row('ple.test/path end   ', true)]
  const want = [{ url: 'https://example.test/path', from: { row: 0, col: 7 }, to: { row: 1, col: 12 } }]
  assert.deepEqual(linksIn(rows, 0), want)
  assert.deepEqual(linksIn(rows, 1), want)
  // A program that breaks its own lines leaves no mark, so one that ends at the edge with more under it may be cut short.
  assert.deepEqual(linksIn([rows[0], row('ple.test/path')], 0), [])
  for (const under of [row(' next'), undefined]) assert.deepEqual(linksIn([rows[0], under].filter(Boolean), 0).map(l => l.url), ['https://exam'])
  assert.deepEqual(linksIn([rows[0], row('ple.test/path')], 1), [])
})

test('one over three rows is no link: a cut address would open the wrong page', () => {
  const rows = [row('https://example.test'), row('/aaaaaaaaaaaaaaaaaaa', true), row('/bbbb               ', true)]
  for (const y of [0, 1, 2]) assert.deepEqual(linksIn(rows, y), [], `row ${y}`)
})

test('only the links that touch the row asked about', () => {
  const rows = [row('https://one.test    '), row('https://two.test    '), row('https://three.test')]
  assert.deepEqual(linksIn(rows, 1).map(l => l.url), ['https://two.test'])
})

test('a wide character is there once, and what follows it keeps its column', () => {
  const cell = (chars, width = 1) => ({ getChars: () => chars, getWidth: () => width })
  const cells = [cell('日', 2), cell('', 0), cell('x'), cell('')]
  assert.deepEqual(rowText({ getCell: x => cells[x] }, 4), { text: '日x ', at: [0, 2, 3] })
})

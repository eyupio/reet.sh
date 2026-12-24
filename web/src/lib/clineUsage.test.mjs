import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

// clineUsage.ts takes its dates from time.ts, which has no imports, so each is compiled on its own.
const compile = file => ts.transpileModule(readFileSync(new URL(file, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const url = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const c = await import(url(compile('./clineUsage.ts').replace(`'./time'`, `'${url(compile('./time.ts'))}'`)))

const report = (over = {}) => ({
  directories: ['/home/me/.cline/data'],
  tasks: 2,
  skipped: 0,
  from: '2026-11-05',
  to: '2026-11-07',
  totals: { input: 900, output: 100, cacheWrite: 40, cacheRead: 60, total: 1000 },
  days: [],
  models: [],
  ...over,
})

test('the range reads as dates, or as one date when the range is one day', () => {
  assert.equal(c.rangeSentence(report(), 'dmy'), '5 Nov 2026 to 7 Nov 2026')
  assert.equal(c.rangeSentence(report(), 'mdy'), 'Nov 5, 2026 to Nov 7, 2026')
  assert.equal(c.rangeSentence(report({ from: '2026-11-05', to: '2026-11-05' }), 'dmy'), '5 Nov 2026')
  assert.equal(c.rangeSentence(report({ from: undefined, to: undefined }), 'dmy'), '')
})

test('the totals line counts tokens and tasks, with the token breakdown beside it', () => {
  assert.equal(c.totalsLine(report()), '1,000 tokens across 2 tasks')
  assert.equal(c.totalsLine(report({ tasks: 1 })), '1,000 tokens across 1 task')
  assert.equal(c.totalsLine(report({ totals: { input: 0, output: 0, cacheWrite: 0, cacheRead: 0, total: 0 }, tasks: 0 })), '')
  assert.equal(c.totalsDetail(report()), 'Input 900 · Output 100 · Cache write 40 · Cache read 60')
})

test('an unrecorded model has its own label', () => {
  assert.equal(c.modelLabel('anthropic/claude-sonnet'), 'anthropic/claude-sonnet')
  assert.equal(c.modelLabel(''), 'Unknown model')
  assert.equal(c.modelLabel(undefined), 'Unknown model')
})

test('an empty history says whether any folder was read', () => {
  assert.equal(c.emptySentence(report({ directories: ['/data'] })), 'No Cline usage found in the history reet read.')
  assert.equal(c.emptySentence(report({ directories: [] })), 'No Cline history found on this machine.')
})

test('skipped records are counted in words, or not mentioned', () => {
  assert.equal(c.skippedSentence(0), '')
  assert.equal(c.skippedSentence(1), '1 malformed or incomplete record was skipped.')
  assert.equal(c.skippedSentence(3), '3 malformed or incomplete records were skipped.')
})

import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = file => ts.transpileModule(readFileSync(new URL(file, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const url = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
// opencodeUsage.ts takes its dates from time.ts, which has no imports.
const u = await import(url(compile('./opencodeUsage.ts').replace("'./time'", JSON.stringify(url(compile('./time.ts'))))))

const tokens = (over = {}) => ({ input: 0, output: 0, reasoning: 0, cacheRead: 0, cacheWrite: 0, ...over })

test('every token bucket counts towards the total', () => {
  assert.equal(u.tokenTotal(tokens({ input: 1, output: 2, reasoning: 3, cacheRead: 4, cacheWrite: 5 })), 15)
  assert.equal(u.tokenTotal(null), 0)
  assert.equal(u.tokenTotal(tokens({ input: -1, output: 2 })), 2)
})

test('small costs keep their decimals and empty costs are zero', () => {
  assert.equal(u.money(0.001234), '$0.001234')
  assert.equal(u.money(1.5), '$1.50')
  assert.equal(u.money(null), '$0.00')
})

test('a range names its first and last day, in the person’s zone and order', () => {
  assert.equal(u.rangeLabel(Date.UTC(2026, 10, 27), Date.UTC(2026, 10, 28), 'UTC', 'dmy'), '27 Nov 2026 to 28 Nov 2026')
  assert.equal(u.rangeLabel(Date.UTC(2026, 10, 27), Date.UTC(2026, 10, 28), 'America/New_York', 'mdy'), 'Nov 26, 2026 to Nov 27, 2026')
  assert.equal(u.rangeLabel(Date.UTC(2026, 10, 27), Date.UTC(2026, 10, 27, 23), 'UTC', 'dmy'), '27 Nov 2026')
  assert.equal(u.rangeLabel(0, 0), '')
})

test('the summary line gives the tokens, the stored cost and the days covered', () => {
  const usage = {
    directory: '/tmp/opencode', from: Date.UTC(2026, 10, 27), to: Date.UTC(2026, 10, 28),
    days: [{ date: '2026-11-27' }, { date: '2026-11-28' }], models: [],
    tokens: tokens({ input: 15, output: 8, reasoning: 2, cacheRead: 3, cacheWrite: 1 }), cost: 1.5, messages: 3, skipped: 0,
  }
  assert.equal(u.summaryLine(usage, 'UTC', 'dmy'), '29 tokens · $1.50 across 2 days, 27 Nov 2026 to 28 Nov 2026')
  assert.equal(u.summaryLine({ ...usage, messages: 0 }), '')
})

test('an unknown model is named plainly', () => {
  assert.equal(u.modelName({ provider: 'unknown', model: 'unknown' }), 'Unknown model')
  assert.equal(u.modelName({ provider: 'ollama-cloud', model: 'deepseek-v4.1-flash' }), 'ollama-cloud · deepseek-v4.1-flash')
})

import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

// ollamaCloudUsage.ts borrows its token formatter from gafferOutcome.ts, and its dates from time.ts. Both are
// self-contained, so each is compiled on its own and handed over in place of the relative import.
const compile = file => ts.transpileModule(readFileSync(new URL(file, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const url = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const source = compile('./ollamaCloudUsage.ts').replace(`'./gafferOutcome'`, `'${url(compile('./gafferOutcome.ts'))}'`).replace(`'./time'`, `'${url(compile('./time.ts'))}'`)
const o = await import(url(source))

const ok = (over = {}) => ({
  state: 'ok', range: '24h', checkedAt: 1_700_000_000_000, sentence: 'These are Ollama Cloud\'s own totals for this window.',
  from: '2026-11-27T00:00:00Z', until: '2026-11-28T00:30:00Z',
  totals: { requestCount: 12, usageUsd: 0.0142, inputTokens: 90000, cachedInputTokens: 30000, outputTokens: 12000 }, ...over,
})

test('each period asks for its provider range, and an unknown one asks for the day', () => {
  assert.equal(o.rangeForPeriod('today'), '24h')
  assert.equal(o.rangeForPeriod('week'), '7d')
  assert.equal(o.rangeForPeriod('month'), '30d')
  // 30 days is the most Ollama Cloud reports.
  assert.equal(o.rangeForPeriod('quarter'), '30d')
  assert.equal(o.rangeForPeriod('nonsense'), '24h')
})

test('a complete answer is read as it is, keeping omitted optional fields out', () => {
  assert.deepEqual(o.readAnswer(ok()), ok())
  assert.deepEqual(o.readAnswer(ok({ state: 'rate_limited', retryAfter: 15, from: undefined, until: undefined, totals: undefined })), { state: 'rate_limited', range: '24h', checkedAt: 1_700_000_000_000, sentence: ok().sentence, retryAfter: 15 })
  const sparse = o.readAnswer(ok({ totals: { requestCount: 0 } }))
  assert.deepEqual(sparse.totals, { requestCount: 0 })
  assert.equal('usageUsd' in sparse.totals, false)
})

test('a malformed or out-of-contract answer is refused, never guessed at', () => {
  const bad = [
    null, {}, [], 'ok',
    ok({ state: 'weird' }), ok({ range: '1y' }), ok({ checkedAt: 'now' }), ok({ sentence: ' ' }),
    ok({ from: 'yesterday' }), ok({ until: undefined }),
    ok({ totals: undefined }), ok({ totals: { usageUsd: 1 } }), ok({ totals: { requestCount: -1 } }),
    ok({ totals: { requestCount: 1.5 } }), ok({ totals: { requestCount: '12' } }),
    ok({ totals: { requestCount: 1, usageUsd: -1 } }), ok({ totals: { requestCount: 1, inputTokens: null } }),
    ok({ state: 'rate_limited', retryAfter: 0 }), ok({ state: 'rate_limited', retryAfter: 1.5 }), ok({ state: 'rate_limited', retryAfter: '15' }),
  ]
  for (const value of bad) assert.equal(o.readAnswer(value), null, JSON.stringify(value))
})

test('a local unavailable answer has no figures and says so', () => {
  assert.deepEqual(o.localUnavailable('7d', 42), { state: 'unavailable', range: '7d', checkedAt: 42, sentence: 'Ollama Cloud usage could not be read just now; reet shows no figures rather than guessing.' })
})

test('the window is the provider\'s own, in UTC', () => {
  assert.equal(o.windowLabel(ok(), 'dmy'), '27 Nov 00:00–28 Nov 00:30 UTC')
  assert.equal(o.windowLabel(ok(), 'mdy'), 'Nov 27 00:00–Nov 28 00:30 UTC')
  assert.equal(o.windowLabel(ok({ from: undefined })), '')
})

test('spend is US dollars with two to four decimals, and tokens use the page formatter', () => {
  assert.equal(o.spendText(12), 'US$12.00')
  assert.equal(o.spendText(0.5), 'US$0.50')
  assert.equal(o.spendText(0.0142), 'US$0.0142')
  assert.equal(o.spendText(0.0031), 'US$0.0031')
  assert.equal(o.spendText(0), 'US$0.00')
  assert.equal(o.tokenText(90000), '90k')
  assert.equal(o.tokenText(30000), '30k')
  assert.equal(o.tokenText(1234), '1,234')
})

test('a retry delay is words, in seconds or whole minutes', () => {
  assert.equal(o.retryText(1), 'Try again in 1 second.')
  assert.equal(o.retryText(45), 'Try again in 45 seconds.')
  assert.equal(o.retryText(60), 'Try again in 1 minute.')
  assert.equal(o.retryText(90), 'Try again in 2 minutes.')
})

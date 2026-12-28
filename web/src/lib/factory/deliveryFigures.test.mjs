import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

// took and costList are the real ones, each cut from a module that borrows from many others.
const js = code => ts.transpileModule(code, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const read = file => readFileSync(new URL(file, import.meta.url), 'utf8')
const url = code => `data:text/javascript;base64,${Buffer.from(js(code)).toString('base64')}`
const starts = read('../terminal/starts.ts'), usage = read('../usage.ts')
const took = starts.match(/const seconds = .*\n/)[0] + starts.match(/export function took[\s\S]*?\n}\n/)[0]
const cost = 'type UsageCost = { currency: string; micros: number }\n' + usage.match(/function costText[\s\S]*?\n}\n/)[0] + usage.match(/export const costList = .*\n/)[0]
const words = await import(url(read('./deliveryFigures.ts').replace("'../terminal/starts'", `'${url(took)}'`).replace("'../usage'", `'${url(cost)}'`)))

const minute = 60_000
const delivery = (more = {}, usage = {}) => ({ outcome: 'o', pipeline: 'a', finishedAt: 1, tookMs: 100 * minute, waitedMs: 0, waits: 0, sentBack: { you: 0, agent: 0, gaffer: 0, gate: 0 }, ...more,
  usage: { sessions: 3, tokensFrom: 3, inputTokens: 1, outputTokens: 1, cachedTokens: 0, costFrom: 0, costs: [], ...usage } })

test('the time and the waits are in words, and a log without the start says so', () => {
  assert.equal(words.tookText(delivery()), '1 h 40 min')
  assert.equal(words.waitedText(delivery()), 'None')
  assert.equal(words.waitedText(delivery({ waitedMs: 5 * minute, waits: 1 })), '5 min')
  assert.equal(words.waitedText(delivery({ waitedMs: 35 * minute, waits: 3 })), '35 min, over 3 waits')
  const partial = { tookMs: undefined }
  assert.match(words.tookText(delivery(partial)), /^Not known/)
  assert.equal(words.waitedText(delivery(partial)), 'Not known')
  assert.equal(words.waitedText(delivery({ ...partial, waitedMs: 5 * minute, waits: 1 })), 'At least 5 min')
  assert.equal(words.sentBackText(delivery(partial)), 'Not known')
  assert.equal(words.sentBackText(delivery({ ...partial, sentBack: { you: 1, agent: 0, gaffer: 0, gate: 0 } })), 'At least once, by you')
  assert.equal(words.reportedCost(delivery(partial, { costFrom: 3, costs: [{ currency: 'USD', micros: 1_230_000 }] })), 'At least US$1.23')
})

test('what was sent back says by whom', () => {
  const back = sentBack => words.sentBackText(delivery({ sentBack: { you: 0, agent: 0, gaffer: 0, gate: 0, ...sentBack } }))
  assert.equal(back({}), 'Never')
  assert.equal(back({ you: 1 }), 'Once, by you')
  assert.equal(back({ gaffer: 2 }), 'Twice, by the verify stage')
  assert.equal(back({ you: 2, gate: 1 }), '3 times, 2 by you and 1 by the merge check')
})

test('a cost nobody reported is not a cost of nothing', () => {
  assert.equal(words.reportedCost(delivery()), 'None held')
  assert.equal(words.reportedCost(delivery({}, { costFrom: 3, costs: [{ currency: 'USD', micros: 0 }] })), 'US$0.00')
  assert.equal(words.reportedCost(delivery({}, { costFrom: 2, costs: [{ currency: 'GBP', micros: 500_000 }, { currency: 'USD', micros: 1_230_000 }] })), '£0.50 and US$1.23, from 2 of 3 sessions. No cost is held for the rest')
})

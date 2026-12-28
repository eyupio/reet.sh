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
  + read('../gafferOutcome.ts').match(/export const compactTokens = .*\n/)[0] + 'export const tokens = compactTokens\n'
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

const taking = (...minutes) => minutes.map(n => delivery({ tookMs: n * minute }))
const figure = (all, key) => { const f = words.periodFigures(all).find(f => f.key === key); return `${f.value} | ${f.detail}` }

test('a few finished pipelines are listed without figures over them all', () => {
  assert.deepEqual(words.periodFigures(taking(1, 2, 3, 400)), [])
  assert.equal(words.finishedLine(0), 'No Factory pipeline finished in this period.')
  assert.equal(words.finishedLine(1), '1 Factory pipeline finished in this period. Figures over them all are shown from 5 on.')
  assert.equal(words.finishedLine(4), '4 Factory pipelines finished in this period. Figures over them all are shown from 5 on.')
  assert.equal(words.finishedLine(5), '5 Factory pipelines finished in this period.')
  assert.equal(words.stoppedLine(0), '')
  assert.match(words.stoppedLine(1), /^1 pipeline stopped or failed .* has not carried on\. It is/)
  assert.match(words.stoppedLine(2), /^2 pipelines stopped or failed .* have not carried on\. They are/)
})

test('the usual time is the middle one, from the pipelines whose start is known', () => {
  assert.equal(figure(taking(40, 10, 600, 20, 30), 'time'), '30 min | The middle one, from 5 of 5')
  assert.equal(figure(taking(40, 10, 600, 20, 30, 50), 'time'), '35 min | The middle one, from 6 of 6')
  const unknown = delivery({ tookMs: undefined, waits: 1, waitedMs: 5 * minute, sentBack: { you: 1, agent: 0, gaffer: 0, gate: 0 } })
  assert.equal(figure([...taking(10, 20, 30, 40), unknown], 'time'), 'Not known | It needs 5 with a known start: 4 of 5 have one')
  assert.equal(figure([...taking(10), unknown, unknown, unknown, unknown], 'time'), 'Not known | It needs 5 with a known start: 1 of 5 has one')
  // What such a pipeline does show may be a part, so it is in none of these.
  assert.equal(figure([...taking(10, 20, 30, 40), unknown], 'waited'), 'None | Of 1 h 40 min in all, from 4 of 5')
  assert.equal(figure([...taking(10, 20, 30, 40), unknown], 'back'), 'Never | From 4 of 5')
  const none = Array(5).fill(unknown)
  assert.equal(figure(none, 'time'), 'Not known | It needs 5 with a known start: none of 5 have one')
  assert.equal(figure(none, 'waited'), 'Not known | From none of 5')
  assert.equal(figure(none, 'first'), 'Not known | Nothing sent back')
  assert.equal(figure(none, 'back'), 'Not known | From none of 5')
  assert.equal(words.unknownLine(taking(1, 2, 3, 4, 5)), '')
  assert.equal(words.unknownLine([...taking(1, 2, 3, 4), unknown]), 'The activity log does not hold the start of 1 pipeline, so its time, waits and send-backs are not counted. Its tokens and cost may be short.')
  assert.match(words.unknownLine(none), /start of 5 pipelines, so their time, .* Their tokens and cost may be short\.$/)
})

test('waits, send-backs, tokens and costs are added up, each with how many it rests on', () => {
  const all = [
    delivery({ waits: 2, waitedMs: 20 * minute, sentBack: { you: 2, agent: 0, gaffer: 0, gate: 0 } }, { inputTokens: 1_000_000, outputTokens: 200_000, costFrom: 3, costs: [{ currency: 'USD', micros: 1_000_000 }] }),
    delivery({ waits: 1, waitedMs: 10 * minute, sentBack: { you: 0, agent: 0, gaffer: 0, gate: 1 } }, { costFrom: 1, costs: [{ currency: 'USD', micros: 2_000_000 }] }),
    delivery({}, { costFrom: 3, costs: [{ currency: 'GBP', micros: 500_000 }] }), delivery(), delivery({}, { tokensFrom: 0, inputTokens: 0, outputTokens: 0 }),
  ]
  assert.equal(figure(all, 'waited'), '30 min | Of 8 h 20 min in all, from 5 of 5')
  assert.equal(figure(all, 'first'), '3 of 5 | Nothing sent back')
  assert.equal(figure(all, 'back'), '3 times, 2 by you and 1 by the merge check | From 5 of 5')
  assert.equal(figure(all, 'tokens'), '1.2M | From 4 of 5')
  assert.equal(figure(all, 'cost'), '£0.50 and US$3.00 | From 3 of 5, 1 of them not for every session')
  assert.equal(figure(taking(1, 2, 3, 4, 5), 'cost'), 'None held | From none of 5')
})

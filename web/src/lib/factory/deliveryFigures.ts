// The words for what one delivery took. A figure that nobody reported or recorded is said to be missing, never shown as none.
import type { DeliveryFigures } from '../api'
import { took } from '../terminal/starts'
import { costList, tokens } from '../usage'

const times = (n: number) => n === 1 ? 'once' : n === 2 ? 'twice' : `${n} times`
// A log without the start may lack whatever else came before it.
const atLeast = (d: Pick<DeliveryFigures, 'tookMs'>, text: string) => d.tookMs === undefined ? `At least ${text}` : text[0].toUpperCase() + text.slice(1)

export const tookText = (d: DeliveryFigures): string => d.tookMs === undefined ? 'Not known: the activity log does not hold its start' : took(d.tookMs)

export function waitedText(d: DeliveryFigures): string {
  if (!d.waits) return d.tookMs === undefined ? 'Not known' : 'None'
  return atLeast(d, `${took(d.waitedMs)}${d.waits > 1 ? `, over ${d.waits} waits` : ''}`)
}

export function sentBackText(d: Pick<DeliveryFigures, 'sentBack' | 'tookMs'>): string {
  const { you, agent, gaffer, gate } = d.sentBack
  const by = ([[you, 'you'], [agent, 'your agent'], [gaffer, 'the verify stage'], [gate, 'the merge check']] as const).filter(([n]) => n > 0)
  const all = you + agent + gaffer + gate
  if (!all) return d.tookMs === undefined ? 'Not known' : 'Never'
  return atLeast(d, `${times(all)}, ${by.length === 1 ? `by ${by[0][1]}` : new Intl.ListFormat('en-GB').format(by.map(([n, who]) => `${n} by ${who}`))}`)
}

/** The cost the agents gave, and how many sessions it leaves out: those reported none, or reet no longer holds what they reported. */
export function reportedCost(d: DeliveryFigures): string {
  const { sessions, costFrom, costs } = d.usage
  if (!costFrom) return 'None held'
  return atLeast(d, `${costList(costs)}${costFrom < sessions ? `, from ${costFrom} of ${sessions} sessions. No cost is held for the rest` : ''}`)
}

/** Under this many, one long pipeline would be most of any figure over them all, so only the list is shown. */
const ENOUGH = 5

/** How many pipelines finished in the period, and why there are no figures over them all when there are few. */
export function finishedLine(n: number): string {
  if (!n) return 'No Factory pipeline finished in this period.'
  return `${n} Factory ${n === 1 ? 'pipeline' : 'pipelines'} finished in this period.${n < ENOUGH ? ` Figures over them all are shown from ${ENOUGH} on.` : ''}`
}

/** Those that stopped or failed, which are in no other figure. '' for none. */
export const stoppedLine = (n: number): string => !n ? '' : n === 1 ? '1 pipeline stopped or failed in this period and has not carried on. It is in no other figure.' : `${n} pipelines stopped or failed in this period and have not carried on. They are in no other figure.`

/** The figures over a period's finished pipelines, each with how many of them it rests on. What is missing is left out of the sum and named. */
export function periodFigures(all: DeliveryFigures[]): { key: string; label: string; value: string; detail: string }[] {
  const n = all.length
  if (n < ENOUGH) return []
  // Without its start, the log may lack a pipeline's earlier waits and send-backs too.
  const known = all.filter(d => d.tookMs !== undefined), from = `from ${known.length || 'none'} of ${n}`
  const times = known.map(d => d.tookMs!).sort((a, b) => a - b), half = times.length >> 1
  const add = (of: (d: DeliveryFigures) => number, list = known) => list.reduce((sum, d) => sum + of(d), 0)
  const sentBack = { you: add(d => d.sentBack.you), agent: add(d => d.sentBack.agent), gaffer: add(d => d.sentBack.gaffer), gate: add(d => d.sentBack.gate) }
  const held = (count: (d: DeliveryFigures) => number) => {
    const some = all.filter(d => count(d) > 0), partly = some.filter(d => count(d) < d.usage.sessions).length
    return { any: some.length > 0, detail: `From ${some.length || 'none'} of ${n}${partly ? `, ${partly} of them not for every session` : ''}` }
  }
  const used = held(d => d.usage.tokensFrom), priced = held(d => d.usage.costFrom)
  const costs = new Map<string, number>()
  for (const { currency, micros } of all.flatMap(d => d.usage.costs)) costs.set(currency, (costs.get(currency) ?? 0) + micros)
  return [
    { key: 'time', label: 'Usual time to finish', ...(known.length < ENOUGH
      ? { value: 'Not known', detail: `It needs ${ENOUGH} with a known start: ${known.length || 'none'} of ${n} ${known.length === 1 ? 'has' : 'have'} one` }
      : { value: took(times.length % 2 ? times[half] : (times[half - 1] + times[half]) / 2), detail: `The middle one, ${from}` }) },
    { key: 'waited', label: 'Waiting for you', value: !known.length ? 'Not known' : add(d => d.waits) ? took(add(d => d.waitedMs)) : 'None', detail: known.length ? `Of ${took(add(d => d.tookMs!))} in all, ${from}` : `F${from.slice(1)}` },
    { key: 'first', label: 'Done first time', value: known.length ? `${known.filter(d => !Object.values(d.sentBack).some(Boolean)).length} of ${known.length}` : 'Not known', detail: known.length ? 'Nothing sent back' : `F${from.slice(1)}` },
    { key: 'back', label: 'Sent back', value: sentBackText({ sentBack, tookMs: known.length ? 0 : undefined }), detail: `F${from.slice(1)}` },
    { key: 'tokens', label: 'Reported tokens', value: used.any ? tokens(add(d => d.usage.inputTokens + d.usage.outputTokens, all)) : 'None held', detail: used.detail },
    { key: 'cost', label: 'Reported cost', value: priced.any ? costList([...costs].sort(([a], [b]) => a < b ? -1 : 1).map(([currency, micros]) => ({ currency, micros }))) : 'None held', detail: priced.detail },
  ]
}

/** Why some figures rest on fewer. '' when the log holds every start. */
export function unknownLine(all: DeliveryFigures[]): string {
  const n = all.length < ENOUGH ? 0 : all.filter(d => d.tookMs === undefined).length
  return n ? `The activity log does not hold the start of ${n} ${n === 1 ? 'pipeline, so its' : 'pipelines, so their'} time, waits and send-backs are not counted. ${n === 1 ? 'Its' : 'Their'} tokens and cost may be short.` : ''
}

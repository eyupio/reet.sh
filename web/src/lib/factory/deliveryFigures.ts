// The words for what one delivery took. A figure that nobody reported or recorded is said to be missing, never shown as none.
import type { DeliveryFigures } from '../api'
import { took } from '../terminal/starts'
import { costList } from '../usage'

const times = (n: number) => n === 1 ? 'once' : n === 2 ? 'twice' : `${n} times`
// A log without the start may lack whatever else came before it.
const atLeast = (d: DeliveryFigures, text: string) => d.tookMs === undefined ? `At least ${text}` : text[0].toUpperCase() + text.slice(1)

export const tookText = (d: DeliveryFigures): string => d.tookMs === undefined ? 'Not known: the activity log does not hold its start' : took(d.tookMs)

export function waitedText(d: DeliveryFigures): string {
  if (!d.waits) return d.tookMs === undefined ? 'Not known' : 'None'
  return atLeast(d, `${took(d.waitedMs)}${d.waits > 1 ? `, over ${d.waits} waits` : ''}`)
}

export function sentBackText(d: DeliveryFigures): string {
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

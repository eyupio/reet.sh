// The words for what one delivery took. A figure that nobody reported or recorded is said to be missing, never shown as none.
import type { DeliveryFigures } from '../api'
import { took } from '../terminal/starts'
import { costList } from '../usage'

const times = (n: number) => n === 1 ? 'Once' : n === 2 ? 'Twice' : `${n} times`

export const tookText = (d: DeliveryFigures): string => d.tookMs === undefined ? 'Not known: the activity log does not hold its start' : took(d.tookMs)

export function waitedText(d: DeliveryFigures): string {
  // Without its start, the log may lack earlier waits too.
  const whole = d.tookMs !== undefined
  if (!d.waits) return whole ? 'None' : 'Not known'
  return `${whole ? '' : 'At least '}${took(d.waitedMs)}${d.waits > 1 ? `, over ${d.waits} waits` : ''}`
}

export function sentBackText(d: DeliveryFigures): string {
  const { you, agent, gaffer, gate } = d.sentBack
  const by = ([[you, 'you'], [agent, 'your agent'], [gaffer, 'the verify stage'], [gate, 'the merge check']] as const).filter(([n]) => n > 0)
  const all = you + agent + gaffer + gate
  // As with waits, a log that begins part-way may lack some.
  if (!all) return d.tookMs === undefined ? 'Not known' : 'Never'
  return `${times(all)}, ${by.length === 1 ? `by ${by[0][1]}` : new Intl.ListFormat('en-GB').format(by.map(([n, who]) => `${n} by ${who}`))}`
}

/** The cost the agents gave, and how many sessions it leaves out. */
export function reportedCost(d: DeliveryFigures): string {
  const { sessions, costFrom, costs } = d.usage
  if (!costFrom) return 'Not reported'
  return `${costList(costs)}${costFrom < sessions ? `, from ${costFrom} of ${sessions} sessions. The rest did not report one` : ''}`
}

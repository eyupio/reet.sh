// What each of Gaffer's stops rests on, in words: the evidence behind a worker's usage limit, and the receipt of the
// last instruction Gaffer gave a worker. Pure, so Home, the bell, the Factory and the session say the same thing.
import { agoLabel } from '../time'

/** Where a usage limit was read from and when, and what is known of the backup: "unverified" when the machine could not be asked. */
export type NeedEvidence = { source: string; at: number; backup: '' | 'available' | 'unavailable' | 'unverified' }

const BACKUP = {
  available: ' The backup’s agent is set up on this stage’s machine.',
  unavailable: ' The backup’s agent is not set up on this stage’s machine.',
  unverified: ' Backup availability not verified.',
  '': '',
} as const

/** "Evidence: the worker’s own status report, 7 min ago." with what is known of the backup; unknown stays unknown. */
export const evidenceLine = (evidence: NeedEvidence, now: number): string =>
  `Evidence: ${evidence.at > 0 ? `${evidence.source}, ${agoLabel(evidence.at, now)}.` : 'not verified, the report carries no time.'}${BACKUP[evidence.backup]}`

const LABELS: Record<string, string> = {
  queued: 'Queued for next turn',
  sending: 'Handoff in progress',
  sent: 'Accepted by the worker, not completed',
  uncertain: 'Delivery unconfirmed',
  blocked: 'Not sent: delivery blocked',
  removed: 'Instruction removed',
}
/** A receipt's state in words that keep queued, accepted, blocked and unconfirmed apart. Accepted is never finished. */
export const deliveryLabel = (state: string): string => LABELS[state] ?? 'Receipt needs review'

/** The one or two words for a chip in a list row, whose column is narrow; the card carries the full label. */
export const deliveryChip = (state: string): string => (state === 'uncertain' ? 'Unconfirmed' : 'Not sent')

const CAUSES: Record<string, string> = {
  uncertain: 'Gaffer’s last instruction to the worker is not confirmed: the worker may or may not have it. It will not be sent again by itself, so check the session first.',
  blocked: 'Gaffer’s last instruction was not sent: the worker could not take it, for example while it waits for an approval or its channel is unavailable. Check the session.',
  removed: 'Gaffer’s last instruction was removed before the worker took it.',
}
const TAILS: Record<string, string> = { uncertain: 'The worker has not confirmed it.', blocked: 'Not sent.', removed: 'Not sent.' }

/** Why a receipt needs the person, and what that rests on, or null for one that does not (queued, handing off, accepted). */
export function deliveryStop(delivery: { state: string; createdAt?: number }, now: number): { cause: string; evidence: string } | null {
  const cause = CAUSES[delivery.state]
  if (!cause) return null
  const when = (delivery.createdAt ?? 0) > 0 ? `queued ${agoLabel(delivery.createdAt!, now)}` : 'time not recorded'
  return { cause, evidence: `Evidence: the controller’s saved receipt, ${when}. ${TAILS[delivery.state]}` }
}

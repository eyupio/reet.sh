// What the Factory and the sessions are each waiting for, as one list on Home. Pure, so the page only draws it.
import { inSection, sectionSummary, waited } from '../factory/factoryList'
import type { FactoryItem } from '../factory/factoryList'
import type { NeedCard } from '../home'
import type { ProjectWork } from '../terminal/api'

/** A Gaffer goal that needs review on a session, as the list shows it: the session's title and place, and Gaffer's reason. */
/** `evidence` is what the reason rests on, when the controller's own reason did not say. */
export type GoalNeed = { id: string; sessionId: string; title: string; where: string; href: string; reason: string; since: number; evidence?: string; chip?: string }

export type WaitingEntry =
  | { source: 'factory'; id: string; since: number; item: FactoryItem; approval?: NeedCard['approval']; question?: NeedCard['question'] }
  | { source: 'session'; id: string; since: number; card: NeedCard }
  | { source: 'gaffer'; id: string; since: number; goal: GoalNeed }
  // Skills New on a machine, all in one entry: how many, where, and the Skills page's review of them.
  | { source: 'skills'; id: string; since: number; count: number; text: string; href: string }
  // Work a reet microVM brought back beside a project's folder, for the person to merge, keep or discard.
  | { source: 'work'; id: string; since: number; work: ProjectWork }

/** Pipelines waiting for the person, sessions needing them and Gaffer's goals that need review, oldest first. A finished
 *  session is not waiting. A session's card gives way to its pipeline's item only while that item waits and shows what
 *  the card asks: an approval the item does not carry keeps the card, and so does a question the item does not offer to
 *  answer (only a decision whose choices include answering it does; a card that also holds the approval its item
 *  shows gives way, since the approval is answered first). A goal shows only on a session that has no card
 *  in the list and no pipeline (a card already says the goal needs the person; a pipeline's goal is its item). */
export function homeWaiting(items: FactoryItem[], cards: NeedCard[], goals: GoalNeed[] = []): WaitingEntry[] {
  const waiting = inSection(items, 'waiting').filter(item => !item.archived)
  const waitingBySession = new Map(waiting.filter(item => item.sessionId).map(item => [item.sessionId, item]))
  const answers = (item: FactoryItem) => item.kind === 'decision' && !!item.need?.choices.some(choice => choice.id === 'answer')
  const shownByItem = (card: NeedCard) => {
    const item = waitingBySession.get(card.sessionId)
    return !!item && !(card.approval && item.kind !== 'approval') && !(card.question && !card.approval && !answers(item))
  }
  const pipelineSessions = new Set(items.map(item => item.sessionId).filter(Boolean))
  // Only a card that is in the list can speak for its goal: a finished session's card is not.
  const carded = new Set(cards.filter(card => card.kind !== 'finished').map(card => card.sessionId))
  const questions = new Map(cards.filter(card => card.kind !== 'finished' && card.question && !card.approval && shownByItem(card))
    .map(card => [card.sessionId, card.question]))
  const entries: WaitingEntry[] = [
    ...waiting.map((item): WaitingEntry => {
      const question = questions.get(item.sessionId)
      return { source: 'factory', id: item.id, since: item.since, item, ...(question && answers(item) ? { question } : {}) }
    }),
    ...cards.filter(card => card.kind !== 'finished' && !shownByItem(card)).map((card): WaitingEntry => ({ source: 'session', id: `session:${card.sessionId}`, since: card.at, card })),
    ...goals.filter(goal => !carded.has(goal.sessionId) && !pipelineSessions.has(goal.sessionId)).map((goal): WaitingEntry => ({ source: 'gaffer', id: `gaffer:${goal.id}`, since: goal.since, goal })),
  ]
  return entries.sort((a, b) => a.since - b.since || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0))
}

/** The sessions among `entries` that a look clears: nothing is held open for the person (a bell, a failure, a stop, a finish
 *  to review). A Factory decision, a Gaffer goal and new skills have no seen state, and a session holding an approval or a
 *  question stays until it is answered, so none of those is in it. */
export const seenable = (entries: readonly WaitingEntry[]): string[] =>
  entries.flatMap(entry => entry.source === 'session' && entry.card.markSeen ? [entry.card.sessionId] : [])

type Label = 'decision' | 'approval' | 'delivery' | 'merge' | 'held' | 'question' | 'waiting' | 'stopped' | 'failed' | 'uncertain' | 'unwatched' | 'unavailable' | 'blocked' | 'review' | 'gaffer' | 'skills' | 'work'
const ORDER: Label[] = ['decision', 'approval', 'delivery', 'merge', 'held', 'question', 'waiting', 'stopped', 'failed', 'uncertain', 'unwatched', 'unavailable', 'blocked', 'review', 'gaffer', 'skills', 'work']
const WORDS: Record<Label, [string, string]> = {
  decision: ['decision', 'decisions'], approval: ['approval', 'approvals'], delivery: ['delivery review', 'delivery reviews'], merge: ['merge', 'merges'], held: ['merge waiting', 'merges waiting'], question: ['question', 'questions'], waiting: ['waiting', 'waiting'],
  stopped: ['stopped', 'stopped'], failed: ['failed', 'failed'], uncertain: ['not sure it started', 'not sure they started'], unwatched: ['not followed', 'not followed'], unavailable: ['waiting for a machine', 'waiting for a machine'], blocked: ['blocked', 'blocked'], review: ['to review', 'to review'], gaffer: ['Gaffer goal', 'Gaffer goals'],
  skills: ['new skill', 'new skills'], work: ['change ready', 'changes ready'],
}

// Compare only actionable deadlines. An approval takes precedence over a queued question.
export function urgentDeadline(entry: WaitingEntry, now: number): number | undefined {
  const request = entry.source === 'factory' ? entry.approval ?? entry.question
    : entry.source === 'session' ? entry.card.approval ?? entry.card.question : undefined
  const end = request?.closesAt ?? (entry.source === 'session' ? entry.card.answerUntil : undefined)
  return end && end > now && end - now <= 10 * 60_000 ? end : undefined
}

// Deadlines outrank decision requests, then failures, reviews and informational notices.
// The age and stable ID tie-breakers are shared by Home and the bell.
const priority: Record<Label, number> = {
  decision: 1, approval: 1, question: 1, blocked: 1, gaffer: 1,
  failed: 2, stopped: 2, uncertain: 2, unwatched: 2, unavailable: 2,
  review: 3, merge: 3, delivery: 3, held: 3, work: 3,
  skills: 4, waiting: 4,
}
export function compareWaiting(a: WaitingEntry, b: WaitingEntry, now: number): number {
  const deadline = (urgentDeadline(a, now) ?? Number.MAX_SAFE_INTEGER) - (urgentDeadline(b, now) ?? Number.MAX_SAFE_INTEGER)
  return deadline || priority[labelOf(a)] - priority[labelOf(b)] || a.since - b.since || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0)
}

export function deadlineSummary(entries: WaitingEntry[], now: number): string {
  const next = entries.reduce((first, entry) => Math.min(first, urgentDeadline(entry, now) ?? Infinity), Infinity)
  if (!Number.isFinite(next)) return ''
  const minutes = Math.floor((next - now) / 60_000)
  return 'Next deadline in ' + (minutes ? `${minutes} minute${minutes === 1 ? '' : 's'}` : 'under a minute')
}

function labelOf(entry: WaitingEntry): Label {
  if (entry.source === 'skills') return 'skills'
  if (entry.source === 'work') return 'work'
  if (entry.source === 'gaffer') return 'gaffer'
  if (entry.source === 'factory') {
    const kind = entry.item.kind
    return kind === 'approval' || kind === 'delivery' || kind === 'merge' || kind === 'held' || kind === 'stopped' || kind === 'failed' || kind === 'uncertain' || kind === 'unwatched' || kind === 'unavailable' || kind === 'blocked' ? kind : 'decision'
  }
  const { card } = entry
  if (card.kind === 'failed') return 'failed'
  if (card.kind === 'review') return 'review'
  // As the chip names it: an approval, else a question, else only waiting.
  if (card.approval || card.reasons.includes('approval')) return 'approval'
  return card.question || card.reasons.includes('question') ? 'question' : 'waiting'
}

/** "1 decision, 2 approvals · oldest 1 h": how many of each kind wait, and for how long the oldest has. */
export function waitingSummary(entries: WaitingEntry[], now: number): string {
  if (!entries.length) return ''
  const deadline = deadlineSummary(entries, now)
  if (deadline) return deadline
  const counts = new Map<Label, number>()
  // The new-skills entry counts each skill it holds.
  for (const entry of entries) counts.set(labelOf(entry), (counts.get(labelOf(entry)) ?? 0) + (entry.source === 'skills' ? entry.count : 1))
  const parts = ORDER.filter(label => counts.has(label)).map(label => `${counts.get(label)} ${WORDS[label][counts.get(label) === 1 ? 0 : 1]}`)
  return `${parts.join(', ')} · oldest ${waited(now - Math.min(...entries.map(entry => entry.since)))}`
}

/** The pipelines that are working, named as the Factory page names them. */
export function workingSummary(items: FactoryItem[]): string {
  return sectionSummary(items, 'working', 0)
}

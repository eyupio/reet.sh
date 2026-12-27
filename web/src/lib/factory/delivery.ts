// The words and rules of a pipeline's delivery review, kept apart from the card that draws them so they can be tested.
// Nothing here reads the network or the page. Types come from the API client; the server's contract is
// docs/handoffs/factory-delivery-review-design.md.
import type { DeliveryDecision, DeliveryEvidence, DeliveryReview, DeliveryStatus } from '../api'

export const STATUS_WORD: Record<DeliveryStatus, string> = { passed: 'Passed', needs_work: 'Needs work', unverified: 'Unverified' }
/** A shape for each status, so it never rests on colour alone: a tick, a cross, a question mark. */
export const STATUS_MARK: Record<DeliveryStatus, string> = { passed: '✓', needs_work: '✕', unverified: '?' }
export const KIND_WORD: Record<DeliveryEvidence['kind'], string> = { note: 'Reviewer note', artefact: 'Artefact', check: 'GitHub check' }

/** The commit in a few characters; the full one belongs in a title and the clipboard. */
export const shortCommit = (sha: string | undefined): string => (sha ?? '').slice(0, 7)

/** A fresh request ID: 32 lowercase hex characters. It makes a decision or a piece of evidence idempotent. */
export const newRequestId = (): string => Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')

/** The statuses exactly as the reviewer was shown them, by criterion ID. */
export const statusMap = (review: Pick<DeliveryReview, 'criteria'>): Record<string, DeliveryStatus> => Object.fromEntries(review.criteria.map(item => [item.id, item.status]))

export type StatusCount = { passed: number; needsWork: number; unverified: number; notPassed: number; total: number }
export function statusCount(review: Pick<DeliveryReview, 'criteria'>): StatusCount {
  const count = (status: DeliveryStatus) => review.criteria.filter(item => item.status === status).length
  const passed = count('passed'), needsWork = count('needs_work'), unverified = count('unverified')
  return { passed, needsWork, unverified, notPassed: needsWork + unverified, total: review.criteria.length }
}
/** "2 of 3 criteria passed · 1 needs work", the line over the list. */
export function summaryLine(count: StatusCount): string {
  if (!count.total) return 'No criteria are agreed for this pipeline.'
  const parts = [`${count.passed} of ${count.total} ${count.total === 1 ? 'criterion' : 'criteria'} passed`]
  if (count.needsWork) parts.push(`${count.needsWork} needs work`)
  if (count.unverified) parts.push(`${count.unverified} unverified`)
  return parts.join(' · ')
}

/** Whether a decision can be recorded: the commit under review has to be known, or known to be absent. */
export function commitBlocker(review: Pick<DeliveryReview, 'commitState' | 'commitNote'>): string {
  if (review.commitState === 'verified' || review.commitState === 'none') return ''
  return `The reviewed commit could not be verified${review.commitNote ? `: ${review.commitNote}` : '.'} A decision is not recorded until it can.`
}
/** What the commit state says, in a few words. */
export function commitStateWord(state: DeliveryReview['commitState']): string {
  return state === 'verified' ? 'Verified on the machine' : state === 'none' ? 'Not a Git repository' : 'Could not be verified'
}

/** What accepting leads to, in a sentence. It always says that accepting is not the merge approval. */
export function nextWords(next: DeliveryReview['next']): string {
  if (next === 'ready_to_merge') return 'The pipeline then waits at Ready to merge. Accepting is not approving the merge: Approve the merge stays your separate decision.'
  if (next === 'merge') return 'The pipeline then goes on to its merge stage and merges by itself once its checks pass, because you set it to. Accepting is not the merge approval.'
  if (next === 'done') return 'The pipeline then finishes: it has no merge stage. Accepting is not approving any merge.'
  return 'Accepting is not approving the merge: that stays a separate decision of yours.'
}

/** The confirmation for Accept: it names how many criteria are not Passed when any are. */
export function acceptConfirm(review: Pick<DeliveryReview, 'criteria' | 'commit' | 'title' | 'next' | 'policyAgainst' | 'canOverride'>): { title: string; body: string; confirmLabel: string } {
  const count = statusCount(review)
  const held = policyHeld(review)
  const commit = review.commit ? `commit ${shortCommit(review.commit)} of “${review.title}”` : `the work of “${review.title}”, which has no Git commit`
  const parts: string[] = []
  if (count.needsWork) parts.push(`${count.needsWork} ${count.needsWork === 1 ? 'needs' : 'need'} work`)
  if (count.unverified) parts.push(`${count.unverified} unverified`)
  const gap = count.notPassed ? ` ${count.notPassed} of ${count.total} ${count.total === 1 ? 'criterion is' : 'criteria are'} not Passed (${parts.join(', ')}).` : ''
  if (held && review.canOverride) {
    return {
      title: 'Override the delivery policy?',
      body: `You are accepting ${commit} although ${held}.${gap} Your reason is recorded with the decision, and the merge is held back again if anything else stands against it. ${nextWords(review.next)}`,
      confirmLabel: 'Override and accept',
    }
  }
  return {
    title: count.notPassed ? `Accept with ${count.notPassed} not Passed?` : 'Accept this delivery?',
    body: `You are accepting ${commit}.${gap} ${nextWords(review.next)}`,
    confirmLabel: count.notPassed ? 'Accept anyway' : 'Accept delivery',
  }
}

/** Whether Accept asks before it records anything: a criterion that is not Passed, a policy to override, or a merge that
 *  then goes ahead by itself. With none of those, one press accepts. */
export const acceptAsks = (review: Pick<DeliveryReview, 'criteria' | 'next' | 'policyAgainst'>): boolean =>
  !review.criteria.length || statusCount(review).notPassed > 0 || !!policyHeld(review) || review.next === 'merge'

/** What the project's delivery policy holds against accepting, as one phrase, or ''. */
export function policyHeld(review: Pick<DeliveryReview, 'policyAgainst'>): string {
  const items = review.policyAgainst ?? []
  return items.length < 2 ? items.join('') : `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`
}

/** What the card says about the project's delivery policy before accepting, or '': why accepting is refused, or that the
 *  person may override it. */
export function policyLine(review: Pick<DeliveryReview, 'policyAgainst' | 'canOverride'>): string {
  const held = policyHeld(review)
  if (!held) return ''
  const said = `The project's delivery policy holds this delivery back: ${held}.`
  return review.canOverride ? `${said} This project lets you override it, giving a reason.` : `${said} Put that right, or send the delivery back.`
}

/** Why a send-back cannot be sent yet, or ''. Notes are required when no criterion needs work. */
export function sendBackBlocker(review: Pick<DeliveryReview, 'criteria'>, notes: string, stage: string): string {
  if (!stage) return 'Choose the stage to send it back to.'
  if (!notes.trim() && !review.criteria.some(item => item.status === 'needs_work')) return 'Say what is wrong. No criterion is marked Needs work, so the agent has nothing else to go on.'
  return ''
}

/** Which kind of earlier evidence this is: one from an earlier commit, from earlier criteria, or neither is known. */
export function earlierLabel(evidence: Pick<DeliveryEvidence, 'historical' | 'commit'>, review: Pick<DeliveryReview, 'commit'>): string {
  if (!evidence.historical) return ''
  if (evidence.commit && review.commit && evidence.commit !== review.commit) return 'Earlier commit'
  if (evidence.commit && review.commit && evidence.commit === review.commit) return 'Earlier criteria'
  return 'Earlier evidence'
}

/** What a 409's code says changed. An unknown code gives ''. */
const CONFLICTS: Record<string, string> = {
  delivery_closed: 'This delivery was already decided, or is no longer waiting for a decision.',
  delivery_changed: 'The evidence or a GitHub check changed since you looked.',
  delivery_criteria_changed: 'The criteria were changed while you were looking at them.',
  delivery_head_changed: 'A new commit arrived since you looked.',
  delivery_policy_changed: 'What the delivery policy holds against this delivery changed since you looked.',
  delivery_head_unverified: 'The commit could not be verified just now, so nothing was recorded.',
  delivery_request_reused: 'That request was already used for a different decision, so nothing was recorded.',
}
export const conflictWords = (code: string): string => CONFLICTS[code] ?? ''
/** What the card says after a conflict, once the review has been read again. */
export const conflictAdvice = 'The review below is as it is now. What you typed is kept. Look again, then decide on what is shown.'

/** Whether a failed request may have reached the server, so retrying it must carry the same request ID: a network
 *  failure or a server error. A refusal that names a problem (a 4xx) was answered, so the next attempt is a new one. */
export const mayHaveArrived = (error: unknown): boolean => {
  const status = typeof error === 'object' && error !== null && 'status' in error ? Number((error as { status: unknown }).status) : 0
  return !status || status >= 500 || status === 408
}

/** How many criteria a recorded decision found not Passed, from the statuses it was shown. */
export const notPassedThen = (d: { statuses?: Record<string, string> }): number => Object.values(d.statuses ?? {}).filter(status => status !== 'passed').length

/** What accepting leads to now: the merge setting can change while the review is open, so it is worked out here from the
 *  pipeline as it is, keeping the server's word only for a pipeline with no merge stage ahead. */
export function nextNow(serverNext: DeliveryReview['next'], mergesNow: boolean): DeliveryReview['next'] {
  return serverNext === 'done' || serverNext === undefined ? serverNext : mergesNow ? 'merge' : 'ready_to_merge'
}

/** Why there are no GitHub checks to choose from. */
export function noChecksWords(review: Pick<DeliveryReview, 'pull'>): string {
  if (!review.pull) return 'There is no pull request yet, so there are no GitHub checks to choose from.'
  if (review.pull.atHead === false) return 'The pull request is not at the reviewed commit, so its checks are not offered.'
  return 'No GitHub checks were found for this pull request.'
}

/** The kinds of evidence that can be added: a note always; an artefact link or a GitHub check only for a pipeline in a
 *  Git repository with a GitHub remote. */
export function evidenceKinds(review: Pick<DeliveryReview, 'remote' | 'commitState'>): ('note' | 'check' | 'artefact')[] {
  return review.remote && review.commitState !== 'none' ? ['note', 'check', 'artefact'] : ['note']
}

/** What stands where a commit would be, when there is none. */
export function noCommitWords(state: DeliveryReview['commitState']): string {
  return state === 'none' ? 'No commit: not a Git repository' : state === 'verified' ? 'No commit' : 'No commit could be read'
}

/** The statuses of pipelines whose criteria the person may still edit; the server refuses the others. */
export const EDITABLE_STATES = ['waiting', 'following', 'delivery_review', 'unfollowed', 'ready_to_merge']

/** One decision as the history reads: "Accepted on 9f2c1ab by Paul" with the notes beside it. */
export function decisionLine(d: { decision: string; commit?: string; byName?: string; stage?: string; override?: unknown }): string {
  const who = d.byName ? ` by ${d.byName}` : ''
  const commit = d.commit ? ` on ${shortCommit(d.commit)}` : ' with no Git commit'
  return d.decision === 'accept' ? `${d.override ? 'Accepted over the delivery policy' : 'Accepted'}${commit}${who}` : `Sent back${d.stage ? ` to ${d.stage}` : ''}${commit}${who}`
}

/** The request ID of one attempt, kept while the same attempt is tried again. A request that may have arrived (a lost
 *  answer) is sent again with the ID it had, so the server records it once; a changed request gets a new one. */
export function attemptIds(): { idFor: (signature: string) => string; clear: () => void } {
  let held: { signature: string; id: string } | null = null
  return {
    idFor(signature) { if (held?.signature !== signature) held = { signature, id: newRequestId() }; return held.id },
    clear() { held = null },
  }
}

/** "criterion 2" or "criteria 1, 3 and 4", as the server writes them. */
function criteriaNamed(numbers: number[]): string {
  if (numbers.length === 1) return `criterion ${numbers[0]}`
  return `criteria ${numbers.slice(0, -1).join(', ')} and ${numbers[numbers.length - 1]}`
}

/** Why the delivery cannot be accepted yet, or '': a criterion with no evidence for the commit in hand is not accepted,
 *  as the server refuses it too. Evidence of an earlier commit does not count. */
export function acceptBlocker(review: Pick<DeliveryReview, 'criteria' | 'policyAgainst' | 'canOverride'>): string {
  const bare = review.criteria.flatMap((item, at) => (item.evidence ?? []).some(ev => !ev.historical) ? [] : [at + 1])
  if (bare.length) return `Add evidence for ${criteriaNamed(bare)} before accepting: a note on what you checked is enough.`
  return review.canOverride ? '' : policyLine(review)
}

/** Why Gaffer left the decision to the person after the verify stage, from the pipeline's note, or ''. */
export function verifyStopped(note: string | undefined): string {
  const text = (note ?? '').trim()
  return /^Delivery review\. (The|Every criterion passed in the) verify stage/.test(text) ? text.slice('Delivery review. '.length) : ''
}
/** Why a delivery came back for review, from the pipeline's note, or '' when it only waits for its first decision or the
 *  page says it elsewhere (work changed after it was accepted, the verify stage's own reasons). */
export function cameBackWhy(note: string | undefined): string {
  const text = (note ?? '').trim()
  return text.startsWith('Delivery review. ') && !/^Delivery review\. The work (is ready|changed after)/.test(text) && !verifyStopped(text) ? text.slice('Delivery review. '.length) : ''
}

/** Whether a recorded decision was Gaffer's own, taken on its verify stage's evidence. */
export const byGaffer = (d: Pick<DeliveryDecision, 'by' | 'byName'>): boolean => !d.by && d.byName === 'Gaffer'

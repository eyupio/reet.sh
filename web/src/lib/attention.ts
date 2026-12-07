import type { TerminalSession } from './terminal/api'

/** An unseen finished or failed session needs the person this long after its last state change, then stops. */
export const ATTENTION_WINDOW_MS = 24 * 60 * 60_000

/** The agent holds a typed approval or question, or a terminal dialog, open for the person. */
export function hasPending(s: Pick<TerminalSession, 'pendingPermission' | 'pendingQuestion' | 'terminalQuestion'>): boolean {
  return !!s.pendingPermission?.permissionId || !!s.pendingQuestion?.questionId || !!s.terminalQuestion?.fingerprint
}

/** A waiting terminal with nothing held open clears its bell once its tab is in view; an approval or question stays, and
 *  a chat stays waiting because a desk pane shows only its "Chat" card, not the conversation. */
export function clearedOnView(s: Pick<TerminalSession, 'attention' | 'structured' | 'pendingPermission' | 'pendingQuestion' | 'terminalQuestion'>): boolean {
  return s.attention === 'waiting' && !s.structured && !hasPending(s)
}

/** Waiting on the person: newly waiting and unseen, or still holding an approval or question. */
export function isBlocked(s: Pick<TerminalSession, 'attention' | 'changedSinceSeen' | 'pendingPermission' | 'pendingQuestion' | 'terminalQuestion'>): boolean {
  return s.attention === 'waiting' && (!!s.changedSinceSeen || hasPending(s))
}

export type AttentionRule = 'waiting' | 'failed' | 'finished'

/** The one answer to "does this session need the person", and why; null when it does not. */
export function attentionRuleOf(s: Pick<TerminalSession, 'attention' | 'changedSinceSeen' | 'updatedAt' | 'pendingPermission' | 'pendingQuestion' | 'terminalQuestion'>, now: number): AttentionRule | null {
  if (isBlocked(s)) return 'waiting'
  if (s.changedSinceSeen && now - s.updatedAt <= ATTENTION_WINDOW_MS) {
    if (s.attention === 'failed') return 'failed'
    if (s.attention === 'finished') return 'finished'
  }
  return null
}

/** A dialog that offers a yes-style and a no-style option is an approval, as Home chips and counts its other approvals. */
export const isApproval = (q: Pick<NonNullable<TerminalSession['terminalQuestion']>, 'options'>): boolean =>
  q.options.some(o => /^\s*(yes|allow|approve)\b/i.test(o.label)) && q.options.some(o => /^\s*(no|deny|reject)\b/i.test(o.label))


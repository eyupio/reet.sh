import type { GafferTurn, GafferTurnTool } from './api'

export type PendingGafferSend = { conversationId: string; id: string; revision: number; text?: string;relay?:boolean }
const receiptKey = (user: number, scope: string) => `reet-gaffer-pending:${user}:${scope}`
const idShape = /^[a-f0-9]{32}$/

// Only receipt metadata survives a reload. Drafts and messages are never
// copied into browser storage, and account/scope keys cannot share a receipt.
export function readGafferReceipt(user: number, scope: string): PendingGafferSend | null {
  try {
    const raw = sessionStorage.getItem(receiptKey(user, scope))
    if (!raw || raw.length > 512) return null
    const value = JSON.parse(raw)
    if (idShape.test(value.conversationId) && idShape.test(value.id) && Number.isSafeInteger(value.revision) && value.revision > 0)
      return { conversationId: value.conversationId, id: value.id, revision: value.revision,...(value.relay===true?{relay:true}:{}) }
  } catch { /* Storage is optional; the server still owns every admitted turn. */ }
  return null
}
export function writeGafferReceipt(user: number, scope: string, pending: PendingGafferSend | null): void {
  try {
    if (pending) sessionStorage.setItem(receiptKey(user, scope), JSON.stringify({ conversationId: pending.conversationId, id: pending.id, revision: pending.revision,...(pending.relay?{relay:true}:{}) }))
    else sessionStorage.removeItem(receiptKey(user, scope))
  } catch { /* Never persist message text as a fallback. */ }
}
export function gafferMessageId(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  return Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('')
}
export const gafferMessageBytes = (text: string): number => new TextEncoder().encode(text).length
// Enter sends the message; Shift+Enter (or Alt+Enter) adds a line. A composing
// IME candidate never sends, so choosing a word cannot post half a sentence.
export function gafferSendKey(e: Pick<KeyboardEvent, 'key' | 'shiftKey' | 'altKey' | 'isComposing'>): boolean {
  return e.key === 'Enter' && !e.isComposing && !e.shiftKey && !e.altKey
}
export function newerGafferTurn(old: GafferTurn | undefined, next: GafferTurn): GafferTurn {
  if (!old) return next
  if (old.state !== 'running' && next.state === 'running') return old
  if (old.updatedAt > next.updatedAt) return old
  return next
}
export function gafferTurnLabel(turn: GafferTurn): string {
  switch (turn.state) {
    case 'running': return 'Gaffer is thinking'
    case 'completed': return turn.cut ? 'Reply limit reached' : 'Answered'
    case 'cancelled': return 'Answer cancelled'
    case 'interrupted': return 'Answer interrupted'
    default: return 'Answer needs attention'
  }
}
export function parseGafferTurn(raw: string, conversation: string, id: string): GafferTurn {
  if (raw.length > 600_000) throw new Error('Gaffer’s reply update was too large. Reload the saved conversation.')
  const t = JSON.parse(raw)
  if (t?.id !== id || t.conversationId !== conversation || typeof t.answer !== 'string' || typeof t.prompt !== 'string' ||
      !['running','completed','cancelled','interrupted','failed'].includes(t.state) || !Number.isFinite(t.updatedAt))
    throw new Error('Gaffer’s reply update did not match this conversation. Reload the saved conversation.')
  return t as GafferTurn
}

/** An agent session Gaffer started for the person, read from its tool's answer; anything else is null. */
export type GafferStartedSession = { id: string; agentId: string; title: string; machine: string; tool: string; href: string }
export function gafferStartedSession(tool: Pick<GafferTurnTool, 'name' | 'state' | 'result'>): GafferStartedSession | null {
  if (tool.name !== 'reet_start_agent_session' || tool.state !== 'ran' || !tool.result) return null
  try {
    // A start answers `starting` first; only a started one has its session. The answer's link is absolute, so the in-app link is made here.
    const { state, session: s } = JSON.parse(tool.result)
    if (state !== 'started' || typeof s?.id !== 'string' || typeof s.agent_id !== 'string') return null
    return { id: s.id, agentId: s.agent_id, title: String(s.title || 'Agent session'), machine: String(s.machine ?? ''), tool: String(s.agent ?? ''), href: `/sessions?agent=${encodeURIComponent(s.agent_id)}&session=${encodeURIComponent(s.id)}` }
  } catch { return null }
}

/** How many pieces of work Gaffer started in these turns: each started session once, however often a later turn reads it back, and each outcome. A failed or still-starting answer is not one. */
export function gafferStartedCount(turns: { tools?: Pick<GafferTurnTool, 'name' | 'state' | 'result'>[] }[]): number {
  const sessions = new Set<string>()
  let outcomes = 0
  for (const t of turns) for (const tool of t.tools ?? []) {
    if (tool.state !== 'ran') continue
    if (tool.name === 'reet_start_outcome') outcomes++
    else { const started = gafferStartedSession(tool); if (started) sessions.add(started.agentId + '/' + started.id) }
  }
  return outcomes + sessions.size
}

/** The reasoning efforts a Gaffer provider kind takes, as [value, label]; '' is the default. The server checks the same
 *  lists (internal/gaffer/settings.go): Anthropic has no None and goes up to Max, OpenAI-compatible stops at High. */
export function gafferEfforts(kind: string, defaultLabel = 'Provider default'): [string, string][] {
  return [['', defaultLabel], ...(kind === 'anthropic'
    ? [['low', 'Low'], ['medium', 'Medium'], ['high', 'High'], ['xhigh', 'Extra high'], ['max', 'Max']]
    : [['none', 'None'], ['low', 'Low'], ['medium', 'Medium'], ['high', 'High']]) as [string, string][]]
}

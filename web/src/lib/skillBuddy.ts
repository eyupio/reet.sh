import { terminalRequest } from './terminal/api'

export type BuddySkill = { id: string; name: string; description: string; source: 'builtin' | 'personal' | 'community' | 'curated'; revision: string; reason: string; state?: string; instructions?: string; url?: string; cannotLoad?: string; /** The sentence that asks a session's agent to use the skill by name, set when the session's machine holds a copy the agent loads. */ reference?: string; /** How many files its saved copy has, SKILL.md included. */ files?: number; /** 'installed' when a Factory stage uses it through the machine's installed copy, not pasted guidance. */ mode?: 'installed' }
export type BuddyContext = { sessionId?: string; outcomeId?: string; pipeline?: string; stage?: number; task?: string }
// nextStart: the stage is the one in hand and has started or is about to, so a choice reaches its next start only. live: it is running with a session a skill can be sent to. refusal: why a stage that cannot be changed cannot.
export type BuddyAnswer = { skills: BuddySkill[]; stage: string; editable: boolean; nextStart?: boolean; live?: boolean; refusal?: string; scope: string; warnings?: string[]; usedDefault?: boolean }
export type BuddyRecord = { scope: string; sessionId: string; stage: string; skill: BuddySkill; at: number }
export async function recommendSkills(context: BuddyContext, signal?: AbortSignal): Promise<BuddyAnswer> {
  return (await terminalRequest('/api/v2/skill-buddy/recommendations', { method: 'POST', body: JSON.stringify(context), signal })).json()
}
export async function chooseSkill(context: BuddyContext, skillId: string, action: string, revision = '', requestId = '', reference = false): Promise<{ text: string; skill: BuddySkill; tooLong?: boolean; changed?: boolean; sent?: boolean }> {
  return (await terminalRequest('/api/v2/skill-buddy/choose', { method: 'POST', body: JSON.stringify({ ...context, skillId, action, revision, ...(requestId ? { requestId } : {}), ...(reference ? { reference } : {}) }), signal: AbortSignal.timeout(15000) })).json()
}
export async function skillInsights(signal?: AbortSignal): Promise<{ records: BuddyRecord[]; limit: number; retentionDays: number; sessionUsage?: Record<string, {inputTokens: number; outputTokens: number; cachedTokens: number; reported: boolean}> }> {
  return (await terminalRequest('/api/v2/skill-buddy/insights', { signal })).json()
}
export const sourceName = (source: string) => source === 'builtin' ? 'Reet built-in' : source === 'personal' ? 'Your library' : source === 'curated' ? 'Curated source' : 'Community'
export const receiptName = (state?: string) => state === 'selected' ? 'Selected for stage' : state === 'drafted' ? 'Chosen for draft' : state === 'prepared' ? 'Opening prompt prepared' : state === 'sent' ? 'Sent to the running session' : state === 'dismissed' ? 'Dismissed' : 'Suggested'

export function buddyTotals(records: BuddyRecord[]) {
  return { suggested: records.length, chosen: records.filter(r => ['selected', 'drafted', 'prepared', 'sent'].includes(r.skill.state ?? '')).length, prepared: records.filter(r => r.skill.state === 'prepared').length, sessions: new Set(records.map(r => r.sessionId).filter(Boolean)).size }
}

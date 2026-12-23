// The open session tabs, kept for this browser tab so a reload brings them back. Session IDs only, for each account.
import { MAX_TABS } from '../sessions'

export const tabsKey = (userId: number) => `reet-session-tabs:${userId}`

/** The kept IDs, in order: one of each, the last eight; none when what was kept cannot be read. */
export function readTabs(raw: string | null): string[] {
  try {
    const kept: unknown = JSON.parse(raw ?? '')
    return Array.isArray(kept) ? [...new Set(kept.filter((id): id is string => typeof id === 'string' && !!id && id.length <= 100))].slice(-MAX_TABS) : []
  } catch { return [] }
}

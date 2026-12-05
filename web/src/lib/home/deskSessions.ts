// Sessions on a desk, for the pages that leave them out: Home, the Sessions list and the session sidebar. A desk holds its
// own sessions and recovers them itself, so Home's lists, Waiting for you and the bell never show one, whatever its
// state. A template desk holds no sessions of its own. Pure.
import type { DeskSummary } from '../desks/api'

/** What the pages need of a desk from the desk list. */
export type DeskRef = Pick<DeskSummary, 'id' | 'name' | 'template' | 'sessions' | 'version'>

/** The sessions that are on no desk. `keep` are sessions that stay listed anyway (the Sessions page keeps ones that need
 *  the person; Home keeps a pipeline's session), so they are not taken out. With no desks read (undefined), no session
 *  counts as a desk session. */
export function offDesks<T extends { id: string }>(sessions: readonly T[], desks: readonly DeskRef[] | undefined, keep: ReadonlySet<string> = new Set()): T[] {
  const held = new Set((desks ?? []).flatMap(d => d.template ? [] : d.sessions))
  return held.size ? sessions.filter(s => keep.has(s.id) || !held.has(s.id)) : [...sessions]
}

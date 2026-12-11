// Sessions on a desk, for the pages that leave them out: Home, the Sessions list and the session sidebar. A desk holds its
// own sessions and recovers them itself, so none of those pages, Waiting for you or the bell ever shows one, whatever its
// state. A template desk holds no sessions of its own. Pure.
import type { DeskSummary } from '../desks/api'

/** What the pages need of a desk from the desk list. */
export type DeskRef = Pick<DeskSummary, 'id' | 'name' | 'template' | 'sessions' | 'version'>

/** The sessions that are on no desk. The listing marks each desk session (`onDesk`), so a desk list that could not be read
 *  cannot let one back in; the desk list still covers a server too old to mark them. A template desk holds no sessions.
 *  With no desks read and no mark (undefined), no session counts as a desk session. */
export function offDesks<T extends { id: string; onDesk?: boolean }>(sessions: readonly T[], desks: readonly DeskRef[] | undefined): T[] {
  const held = new Set((desks ?? []).flatMap(d => d.template ? [] : d.sessions))
  return sessions.filter(s => !s.onDesk && !held.has(s.id))
}

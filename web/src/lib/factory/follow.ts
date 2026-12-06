// When the Factory session you have open ends, where to offer to go next: the pipeline's next stage if it is running,
// else a Factory session that is working now (this outcome's first). Pure, so it is tested without a browser.
type Member = { outcomeId: string; key: string; step: number; working: boolean }
type Row = { id: string; title: string }

export type FollowTarget = { id: string; title: string; why: 'next' | 'active' }

export function followTarget(selectedId: string, members: ReadonlyMap<string, Member>, sessions: readonly Row[], live: (id: string) => boolean): FollowTarget | undefined {
  const from = members.get(selectedId)
  if (!from || live(selectedId)) return undefined
  const rows = new Map(sessions.map(row => [row.id, row]))
  const open = [...members].filter(([id]) => id !== selectedId && rows.has(id) && live(id))
  const next = open.find(([, m]) => m.outcomeId === from.outcomeId && m.key === from.key && m.step === from.step + 1)
  if (next) return { id: next[0], title: rows.get(next[0])!.title, why: 'next' }
  const active = open.filter(([, m]) => m.working).sort((a, b) => Number(b[1].outcomeId === from.outcomeId) - Number(a[1].outcomeId === from.outcomeId))[0]
  return active ? { id: active[0], title: rows.get(active[0])!.title, why: 'active' } : undefined
}

export const FOLLOW_KEY = 'reet.factory.follow'
/** Auto-follow is a per-browser choice, off until turned on. */
export function readFollow(storage: { getItem(key: string): string | null } | undefined): boolean {
  try { return storage?.getItem(FOLLOW_KEY) === '1' } catch { return false }
}

import { LIST_SCOPES, LIST_SORTS, type ListScope, type ListSort } from './lists'

// How a person last looked at their lists, kept in this browser for each account. The search is not kept. Storage can be
// missing, blocked or written by another version, so a read takes only what it knows.
export type ListPrefs = { scope: ListScope; sort: ListSort; layout: 'rows' | 'cards' }

const key = (userId: number) => `reet.lists.${userId}`

export function readListPrefs(storage: Pick<Storage, 'getItem'> | undefined, userId: number): ListPrefs {
  try {
    const kept = storage?.getItem(key(userId))
    // Before there was a choice for each account, the browser kept one layout for everybody.
    const saved = JSON.parse(kept ?? 'null') ?? { layout: storage?.getItem('reet-lists-layout') }
    return {
      scope: LIST_SCOPES.find((item) => item.id === saved.scope)?.id ?? 'all',
      sort: LIST_SORTS.find((item) => item.id === saved.sort)?.id ?? 'updated',
      layout: saved.layout === 'cards' ? 'cards' : 'rows',
    }
  } catch {
    return { scope: 'all', sort: 'updated', layout: 'rows' }
  }
}

export function keepListPrefs(storage: Pick<Storage, 'setItem'> | undefined, userId: number, prefs: ListPrefs): void {
  try { storage?.setItem(key(userId), JSON.stringify(prefs)) } catch { /* the choice still holds for this visit */ }
}

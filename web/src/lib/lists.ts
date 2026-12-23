import type { ListSkill, SharedList, Skill } from './api'

/** The scopes a person can choose from above a list of lists, in the order they are offered. */
export type ListScope = 'all' | 'mine' | 'people' | 'team' | 'legacy'

export const LIST_SCOPES: { id: ListScope; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'mine', label: 'Mine' },
  { id: 'people', label: 'Shared with me' },
  { id: 'team', label: 'Teams' },
  { id: 'legacy', label: 'Legacy' },
]

export function matchesListScope(list: SharedList, scope: string, ownerId: number): boolean {
  if (scope === 'all') return true
  if (scope === 'mine') return list.ownerId === ownerId
  if (scope === 'team') return list.visibility === 'team'
  if (scope === 'people') return list.sharedWithMe ?? (list.ownerId !== ownerId && ['viewer', 'editor'].includes(list.role ?? '') && ['private', 'link'].includes(list.visibility))
  return list.visibility === 'members'
}

/** Every word of the search must appear, in any order. */
const hasEveryWord = (text: string, query: string) => query.trim().toLowerCase().split(/\s+/).every((word) => text.toLowerCase().includes(word))

/** A search reads names, descriptions and owners. */
export function matchesListSearch(list: SharedList, query: string): boolean {
  return hasEveryWord(`${list.name} ${list.description} ${list.ownerName ?? ''}`, query)
}

/** The lists a scope and a search leave, without changing the order the API sent. */
export function filterLists(lists: SharedList[], scope: string, ownerId: number, query = ''): SharedList[] {
  return lists.filter((list) => matchesListScope(list, scope, ownerId) && matchesListSearch(list, query))
}

export type ListSort = 'updated' | 'name' | 'skills'

export const LIST_SORTS: { id: ListSort; label: string }[] = [
  { id: 'updated', label: 'Recently updated' },
  { id: 'name', label: 'Name' },
  { id: 'skills', label: 'Most skills' },
]

/** The lists in the chosen order, as a new array. A tie goes by name. */
export function sortLists(lists: SharedList[], sort: ListSort): SharedList[] {
  const byName = (a: SharedList, b: SharedList) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base', numeric: true })
  return [...lists].sort((a, b) => (sort === 'updated' ? b.updatedAt - a.updatedAt : sort === 'skills' ? b.skillCount - a.skillCount : 0) || byName(a, b))
}

export type SkillSort = 'list' | 'name' | 'used' | 'added'

export const SKILL_SORTS: { id: SkillSort; label: string }[] = [
  { id: 'list', label: 'List order' },
  { id: 'name', label: 'Name' },
  { id: 'used', label: 'Most used' },
  { id: 'added', label: 'Recently added' },
]

/** The skills of one list that a search and the library filter leave, in the chosen order. A tie keeps the list's own. */
export function shownSkills(skills: ListSkill[], view: { query: string; only: 'all' | 'new'; sort: SkillSort }, has: (skill: ListSkill) => boolean): ListSkill[] {
  const kept = skills.filter((s) => (view.only === 'all' || !has(s)) && hasEveryWord(`${s.name} ${s.source} ${s.description} ${s.note ?? ''}`, view.query))
  if (view.sort === 'name') return kept.sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base', numeric: true }))
  if (view.sort === 'used') return kept.sort((a, b) => b.useCount - a.useCount)
  if (view.sort === 'added') return kept.sort((a, b) => (b.addedAt ?? 0) - (a.addedAt ?? 0))
  return kept
}

/** Which of a list's skills the server leaves out when they are added to this library: one it has, and one whose name it
 *  has from somewhere else. A name counts whatever its case. One only seen on a machine joins its namesake, so it is added. */
export function heldBy(library: Skill[]): (skill: ListSkill) => boolean {
  const key = (skill: Skill) => (skill.slug || skill.name).normalize('NFC').toLowerCase()
  const ids = new Set(library.map((s) => s.id)), names = new Set(library.map(key))
  return (skill) => ids.has(skill.id) || (skill.sourceType !== 'local' && names.has(key(skill)))
}

/** The ids with one of them moved to a place, or the same array when it is there already or the place is off either end. */
export function movedIds(ids: string[], id: string, to: number): string[] {
  const from = ids.indexOf(id)
  if (from < 0 || to === from || to < 0 || to >= ids.length) return ids
  const rest = ids.filter((other) => other !== id)
  return [...rest.slice(0, to), id, ...rest.slice(to)]
}

/** What is still chosen once a search or a filter has hidden some: what a person can't see is let go. */
export function stillChosen(chosen: string[], shown: ListSkill[]): string[] {
  return chosen.filter((id) => shown.some((skill) => skill.id === id))
}

/** How many lists each scope holds. Search first, so a chip never promises more than pressing it shows. */
export function listScopeCounts(lists: SharedList[], ownerId: number): Record<ListScope, number> {
  const counts: Record<ListScope, number> = { all: 0, mine: 0, people: 0, team: 0, legacy: 0 }
  for (const list of lists) {
    for (const scope of LIST_SCOPES) {
      if (matchesListScope(list, scope.id, ownerId)) counts[scope.id]++
    }
  }
  return counts
}

/** The one sentence that says whose list it is and what the person may do with it. */
export function listAccessLabel(list: SharedList, ownerId: number): string {
  const access = list.role === 'admin' ? 'admin access' : list.role === 'editor' ? 'can edit' : list.role === 'viewer' ? 'can view' : ''
  const owner = list.ownerId === ownerId ? 'Owned by you' : list.ownerName || 'Shared with you'
  return [owner, access].filter(Boolean).join(', ')
}

/** "5 lists", or "2 of 5 lists" while a filter narrows the set. */
export function listCountLabel(shown: number, total: number): string {
  if (total === 0) return 'No lists'
  if (shown === total) return `${total} ${total === 1 ? 'list' : 'lists'}`
  return `${shown} of ${total} lists`
}

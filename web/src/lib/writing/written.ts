import type { HostedSkill, SkillRow } from '../api'
import { hasEveryWord } from '../lists'
import { healthLine, type Tone } from '../skills/skillsPage'

export type WrittenScope = 'all' | 'published' | 'draft'
export const WRITTEN_SCOPES: { id: WrittenScope; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'published', label: 'Published' },
  { id: 'draft', label: 'Drafts' },
]

export type WrittenSort = 'updated' | 'name'
export const WRITTEN_SORTS: { id: WrittenSort; label: string }[] = [
  { id: 'updated', label: 'Recently updated' },
  { id: 'name', label: 'Name' },
]

const inScope = (skill: HostedSkill, scope: WrittenScope) => scope === 'all' || skill.published === (scope === 'published')
const found = (skills: HostedSkill[], query: string) => skills.filter(skill => hasEveryWord(`${skill.slug} ${skill.description}`, query))

/** The skills a search and a scope leave, in the chosen order, as a new array. A tie goes by name. */
export function shownWritten(skills: HostedSkill[], view: { query: string; scope: WrittenScope; sort: WrittenSort }): HostedSkill[] {
  return found(skills, view.query)
    .filter(skill => inScope(skill, view.scope))
    .sort((a, b) => (view.sort === 'updated' && b.updatedAt - a.updatedAt) || a.slug.localeCompare(b.slug, undefined, { numeric: true }))
}

/** How many skills each scope holds, after the search. */
export function writtenCounts(skills: HostedSkill[], query: string): Record<WrittenScope, number> {
  const all = found(skills, query), published = all.filter(skill => skill.published).length
  return { all: all.length, published, draft: all.length - published }
}

export const MARKS: Record<Tone, string> = { ok: '✓', work: '…', bad: '!', off: '·' }

/** Where a skill stands on the person's machines, as the Skills page says it, or null when that is not known: `row` was not
 *  read, or before the last switch. The text is empty for one that is simply off: each place has its own words for that. */
export function machineLine(skill: HostedSkill, row?: SkillRow): { text: string; tone: Tone; retry: boolean } | null {
  if (!row || row.status !== skill.status) return null
  if (row.status === 'archived' && row.health.state === 'off') return { text: '', tone: 'off', retry: false }
  return healthLine(row.health, row.status)
}

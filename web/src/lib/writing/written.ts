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

let last: Promise<unknown> = Promise.resolve()
/** The page's changes go to reet one at a time, so each is made with what the one before it was answered. */
export function inTurn<T>(change: () => Promise<T>): Promise<T> {
  const turn = last.then(change)
  last = turn.catch(() => {})
  return turn
}

/** Why something was refused. By name, as the class is in a module this one only takes types from. */
export const reason = (e: unknown) => (!(e instanceof Error) ? String(e) : e.name === 'UnauthorizedError' ? "You've been signed out. Sign in again in another tab, then try again." : e.message)

/** Whether a change may have been made although it failed: no answer came, or a server on the way gave one. */
export const answerLost = (e: unknown) => !(e instanceof Error) || (e.name !== 'UnauthorizedError' && (e.name !== 'ApiError' || (e as Error & { status: number }).status >= 500))

/** A change whose answer was lost, when reet could not be read to see whether it was made. */
export class Unsure extends Error {}
/** What to say of a change that failed: why it was refused, or that nobody knows. */
export const outcome = (e: unknown, refused: string, unknown: string) => (e instanceof Unsure ? `reet could not be reached, so ${unknown}` : `${refused}: ${reason(e)}`)

/** How the Publish dialog's switch starts for a skill that reet holds: on for a first publish, and as it is now for one that was
 *  public before. That one has a public place on the shelf for good. Without a shelfId, as its row was not read, nobody knows, and
 *  it starts as it is now. One that came from somewhere else can't be told either, and starts on. */
export const publishesOn = (status: SkillRow['status'], shelfId = 'hosted/') => status === 'active' || !shelfId.startsWith('hosted/')

/** What a skill says, under which name, and who gets it. */
export type Version = Pick<HostedSkill, 'slug' | 'content' | 'files' | 'published' | 'status'>
export const sameFiles = (a: HostedSkill['files'], b: HostedSkill['files']) => a === b || (Object.keys(a).length === Object.keys(b).length && Object.entries(a).every(([name, data]) => b[name] === data))
// A rename writes the name's line, and that line's end.
const nameless = (content: string) => content.replaceAll('\r\n', '\n').replace(/^name[ \t]*:.*$/m, '')
/** Whether a version in reet is one this page had or sent. Being off the machines by now makes it no other version. */
export const isOurs = (found: Version, known: Version[]) => known.some(had =>
  had.slug === found.slug && had.published === found.published && (had.status === 'active' || found.status !== 'active') && nameless(had.content) === nameless(found.content) && sameFiles(had.files, found.files))
/** What reet may have once a change was sent whose answer was lost: each version it may have had, and each one changed. */
export const perhaps = (known: Version[], to: Partial<Version>) => known.reduce((all, had) => (isOurs({ ...had, ...to }, all) ? all : [...all, { ...had, ...to }]), known)

export const MARKS: Record<Tone, string> = { ok: '✓', work: '…', bad: '!', off: '·' }

/** Where a skill stands on the person's machines, as the Skills page says it, or null when that is not known: `row` was not
 *  read, or before the last switch. The text is empty for one that is simply off: each place has its own words for that. */
export function machineLine(skill: HostedSkill, row?: SkillRow): { text: string; tone: Tone; retry: boolean } | null {
  if (!row || row.status !== skill.status) return null
  if (row.status === 'archived' && row.health.state === 'off') return { text: '', tone: 'off', retry: false }
  return healthLine(row.health, row.status)
}

import type { ProjectVariable, ProjectVariables, StartVariables, VariableHolder } from './terminal/api'

// What the Variables section says (home/ProjectVariables.svelte). No function here takes a value, but for the two that say
// what is wrong with one and never repeat it.

/** Fewer characters than this are not hidden in chats (minHidden in internal/terminalagent/hide.go). */
export const HIDDEN_FROM = 8
/** How many sites one variable takes (maxRoutes in internal/projectvars/names.go). */
export const MOST_SITES = 4
const NAME = /^[A-Z][A-Z0-9_]{0,63}$/

/** Why a name cannot be used, as it is typed; '' when it can. A name that is refused never leaves the page, as somebody may
 *  have typed a value there and the name goes in the address. What a project may not set comes from the server. */
export function nameProblem(name: string, refused: ProjectVariables['refused']): string {
  if (!NAME.test(name)) return 'A name is 1 to 64 capital letters, digits and _, starting with a letter. The value goes in its own field.'
  const why = refused.names[name] ?? Object.entries(refused.starts).find(([start]) => name.startsWith(start))?.[1]
  return why ? `A project cannot set ${name}: ${why}.` : ''
}

/** What is said of text pasted as a value; '' where there is nothing to say. A line break at the very end comes with many
 *  copied tokens, and the field leaves it out by itself. A space at either end cannot be seen there, and may belong. */
export function pasteProblem(text: string): { refuse: boolean; say: string } {
  const one = text.replace(/(\r\n|\r|\n)$/, ''), lines = one.split(/\r\n|\r|\n/).length
  if (lines > 1) return { refuse: true, say: `A value is one line. That has ${lines} lines, so nothing was pasted. A key with line breaks cannot be kept here yet.` }
  return { refuse: false, say: [one !== text && 'The line break at the end was left out.', one.trim() !== one && 'It starts or ends with a space, which is kept.'].filter(Boolean).join(' ') }
}

export const shortValue = (value: string): boolean => value !== '' && Array.from(value).length < HIDDEN_FROM

/** The sites typed, one on a line or parted by spaces or commas, each once. Only the host is made lower case: a path and
 *  the names after `?` are compared letter by letter where the value is swapped in. */
export const sitesOf = (text: string): string[] => [...new Set(text.split(/[\s,]+/).filter(Boolean).map(site => site.replace(/^[^/?]+/, host => host.toLowerCase())))]

const and = (items: string[]): string => items.length > 1 ? `${items.slice(0, -1).join(', ')} and ${items.at(-1)}` : items.join('')

/** Where a variable's value may go. Sites limit nothing outside a fenced microVM, and reet is not told which are fenced, so
 *  the line always says so. */
export function whereLine(v: Pick<ProjectVariable, 'real' | 'routes'>): string {
  return v.real ? 'Real value, in a fenced microVM too' : `In a fenced microVM, only sent to ${and(v.routes)}`
}

/** A change whose answer was lost. It holds a name and sites, never a value. */
export type Doubt = {
  name: string
  kind: 'save' | 'remove'
  /** When the variable had been set, and null where the project had none of that name. Of one that reet answered it is not
   *  known until the list is read after it: another tab may have changed the variable since this one read it. */
  was?: number | null
  /** reet answered that it does not know, and so recorded nothing. Otherwise it may have, or may still be at it. */
  answered: boolean
  at: number
  routes: string[]
  real: boolean
}
// Longer than the controller takes over one change (ProjectVarsCallTimeout, 30 s, with one more waiting before it).
const ENDED_AFTER = 90_000

/** What is left of a doubt once the server has listed `variables`; null when that settles it. */
export function judge(doubt: Doubt, variables: ProjectVariable[], now = Date.now()): Doubt | null {
  const row = variables.find(v => v.name === doubt.name)
  // A removal is recorded before the machine is asked.
  if (doubt.kind === 'remove') return !row || row.removing ? null : doubt
  if (!row) return doubt.answered || now - doubt.at > ENDED_AFTER ? null : doubt
  // A date cannot say whose save it was. One that was there is being removed only because somebody asked, and one that was
  // not, because its first save was lost.
  if (!doubt.answered) return row.removing && doubt.was !== null ? null : doubt
  const set = row.removing ? null : row.setAt
  if (doubt.was === undefined) return { ...doubt, was: set }
  return doubt.was === set ? doubt : null
}

/** `live`: whether the project has a variable of that name now. */
export function doubtLine(doubt: Doubt, live: boolean): string {
  if (doubt.kind === 'remove') return 'It is not known whether it was removed. Remove it again.'
  if (!live) return 'It is not known whether it was saved. Save it again to use it.'
  return 'It is not known whether the new value was saved. Replace it again to be sure. Until then a session with the old value may not be listed here.'
}

export const REMOVING_LINE = 'Being removed. The machine keeps its value until reet can delete it there.'

/** What a failed change comes to. `lost`: whether it was made is not known. `answered`: reet says so itself. `again`: the
 *  person can try the same again, so what they typed stays in its field. */
export function outcome(error: unknown): { lost: boolean; answered: boolean; again: boolean } {
  const { status = 0, code = '' } = (error ?? {}) as { status?: number; code?: string }
  // `variable_not_sent` is a refusal: reet says that the value did not leave it.
  return { lost: (!status || status >= 500) && code !== 'variable_not_sent', answered: code === 'variable_unknown', again: ![401, 403, 404].includes(status) }
}

export const lostSentence = (name: string, kind: Doubt['kind']): string => `reet did not confirm whether ${name} was ${kind === 'remove' ? 'removed. Removing' : 'saved. Saving'} it again is safe.`

/** What may still hold an old value, as the section lists it: where it opens, and what to do. */
export type Held = { key: string; kind: VariableHolder['kind']; name: string; href: string; host: string }
export function heldRows(heldBy: VariableHolder[], machines: { agentId: string; host: string; parentId?: string }[], machine: string): Held[] {
  const hostOf = (id?: string) => machines.find(m => m.agentId === id)?.host
  return heldBy.map(h => {
    if (h.kind === 'session') return { key: `session:${h.id}`, kind: h.kind, name: h.name || 'A session', href: `/sessions?session=${encodeURIComponent(h.id)}`, host: '' }
    // Its id is its agent's or, while it has none yet, its host's with its name.
    const host = hostOf(machines.find(m => m.agentId === h.id)?.parentId) ?? hostOf(h.id.split('/')[0]) ?? machine
    return { key: `vm:${h.id}`, kind: h.kind, name: h.name, href: host ? `/machines?machine=${encodeURIComponent(host)}` : '/machines', host }
  })
}

/** The sentence under a name that the project has already. */
export const replacesLine = (name: string): string => `This project already has ${name}. Saving this replaces its value and its sites.`

export function removeBody(name: string, machine: string, ready: boolean): string {
  return `New sessions stop getting it. One that runs now can keep it until it ends, and a microVM until it stops. If ${name} has leaked, revoke it at its own service: removing it here is not enough.${ready ? '' : ` ${machine} keeps the value until reet can delete it there.`}`
}

/** In each confirmation that removes a project, which does not know whether it has any. */
export const projectRemovalLine = (machine: string): string => `Any variables it has are deleted from ${machine} once reet reaches it. Sessions and microVMs that run now may keep them.`
/** Beside the machine, while an edit moves the project to another. A microVM (it has a parent) can keep none. */
export const moveLine = (machine: { host: string; parentId?: string }): string => `Variables do not move with a project.${machine.parentId ? '' : ` Enter any that it has again on ${machine.host}.`}`

/** What a start got, or will get: "2 variables from Example", or "no project variables". */
export const givenLine = (v: StartVariables): string => v.names?.length ? `${v.names.length} variable${v.names.length === 1 ? '' : 's'} from ${v.project}` : 'no project variables'

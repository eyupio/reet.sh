// Community's Save and a list's Add all to my library add skills as Active, preselected, or Archived. Active goes on
// the machines that follow the library; Archived stays in the library, off the machines.
export type AddStatus = 'active' | 'archived'

export const skills = (n: number) => `${n} skill${n === 1 ? '' : 's'}`
const where = (status: AddStatus) => (status === 'active' ? 'as Active · going on machines that follow your library' : 'as Archived · kept off your machines')

/** What Add all asks before it sends: how many skills, and on how many machines. `machines` is null when unknown. */
export function addAllTitle(count: number, machines: number | null, status: AddStatus): string {
  if (status === 'archived') return `Add ${skills(count)} to your library as Archived?`
  if (machines === null) return `Put ${skills(count)} on machines that follow your library?`
  if (machines === 0) return `Add ${skills(count)} to your library?`
  if (machines === 1) return `Put ${skills(count)} on the machine that follows your library?`
  return `Put ${skills(count)} on the ${machines} machines that follow your library?`
}

/** What Add all says under its title. */
export const addAllBody = 'Active puts them on machines that follow your library. Archived keeps them in your library, off your machines.'

/** What a choice of status means, under the choice. */
export const statusHint: Record<AddStatus, string> = { active: 'On machines that follow your library', archived: 'In your library, off your machines' }

export function savedNotice(name: string, status: AddStatus): string {
  return `Saved ${name} to your library ${where(status)}`
}

export function addedNotice(count: number, status: AddStatus): string {
  if (count === 0) return 'Every skill was already in your library. Nothing changed.'
  return `Added ${skills(count)} to your library ${where(status)}`
}

/** The line under a list's preview from another reet's address: how many skills, how many are new, how many the library has. */
export function importSummary(total: number, fresh: number, have: number): string {
  return `${skills(total)} · ${fresh} new · ${have} already in your library`
}

/** What adding such a list did: what went on the shelf, and what was left alone for sharing a name with a skill the library has. */
export function importedNotice(added: number, skipped: number): string {
  const head = added === 0 ? 'Nothing was added.' : `Added ${skills(added)}.`
  if (skipped === 0) return head
  return `${head} Left ${skipped} alone: your library already has ${skipped === 1 ? 'a skill of that name' : 'skills of those names'}.`
}

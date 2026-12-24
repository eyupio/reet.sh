import type { LibraryFollow } from '../api'

/** The part of a machine's comparison that says what following the library would do there. */
export type FollowLook = { library: LibraryFollow; preview: { access: string } }

/**
 * Why `host` can't be set to follow the library, or nothing when it can. `old`: the page has shown this comparison for
 * longer than the server takes one. `again`: a later scan can mend it, so looking again is offered.
 */
export function followBlocked(host: string, { library, preview }: FollowLook, old: boolean): { why: string; again: boolean } | undefined {
  if (preview.access === 'needs-update') return { why: `Update reet on ${host} first. This version can't follow a library.`, again: false }
  switch (library.state === 'compared' && old ? 'stale' : library.state) {
    case 'paused': return { why: `Sync is paused on ${host}. Turn it back on first.`, again: false }
    case 'not_reported': return { why: `reet hasn't had a full scan of ${host} yet, so it can't say what would change. It scans every minute while it is connected.`, again: true }
    case 'incomplete': return { why: `reet couldn't read every skills folder on ${host}, so it can't say what would change. Look for Incomplete scan under What Reet saw.`, again: true }
    case 'stale': return { why: `The last scan of ${host} is out of date. This can be saved once it reports again.`, again: true }
  }
}

/** What following would do, a line for each kind of change, with the names of what it would replace or take off. */
export function followLines({ add, replace, remove, leave }: LibraryFollow): { text: string; names: string[] }[] {
  const lines: { text: string; names: string[] }[] = []
  if (add.length) lines.push({ text: `Adds ${add.length} ${add.length === 1 ? 'skill' : 'skills'}`, names: [] })
  if (replace.length) lines.push({ text: `Replaces ${replace.length}`, names: replace })
  if (remove.length) lines.push({ text: `Takes off ${remove.length}`, names: remove.map(skill => `${skill.name} (${skill.reason === 'archived' ? 'Archived' : 'Deleted'})`) })
  if (!lines.length) lines.push({ text: 'No skill there changes now.', names: [] })
  if (leave) lines.push({ text: `Leaves ${leave} alone`, names: [] })
  return lines
}

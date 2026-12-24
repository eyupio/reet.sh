import type { LibraryFollow } from '../api'

/** The part of a machine's comparison that says what following the library would do there. */
export type FollowLook = { library: LibraryFollow; preview: { access: string } }

/**
 * Why `host` can't be set to follow the library, or nothing when it can. `old`: the page has shown this comparison for
 * longer than the server takes one.
 */
export function followBlocked(host: string, { library, preview }: FollowLook, old: boolean): string | undefined {
  if (preview.access === 'needs-update') return `Update reet on ${host} first. This version can't follow a library.`
  if (preview.access === 'needs-newer-controller') return `This reet server is older than reet on ${host}. Update the server first.`
  switch (library.state === 'compared' && old ? 'stale' : library.state) {
    case 'compared': return
    case 'paused': return `Sync is paused on ${host}. Turn it back on first.`
    case 'not_reported': return `reet hasn't had a full scan of ${host} yet, so it can't say what would change. It scans every minute while it is connected.`
    case 'incomplete': return `reet couldn't read every skills folder on ${host}, so it can't say what would change. Look for Incomplete scan under What Reet saw.`
    case 'too_many': return `reet can compare up to 512 skills across the folders on ${host}, and it has more. It can't say what would change, so this can't be saved.`
    case 'stale': return `The last scan of ${host} is out of date. This can be saved once it reports again.`
    // A newer server may send a state this page does not know.
    default: return `reet can't say what would change on ${host}. Reload this page.`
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

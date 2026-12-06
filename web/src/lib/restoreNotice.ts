/** What the Tools page says after a restore: how many skills came back (and, from an archive, how many with their
 *  files), which were left out for a name the library already has, and which reet would not hold and why. */
export function restoreNotice(r: { restored: number; withFiles?: number; skipped?: string[]; refused?: { name: string; reason: string }[] }): string {
  let said = `Restored ${r.restored} ${r.restored === 1 ? 'skill' : 'skills'}`
  if (r.withFiles !== undefined) {
    said += r.withFiles === 0 ? ', none with their files' : `, ${r.withFiles} with ${r.withFiles === 1 ? 'its' : 'their'} files`
  }
  const left = r.skipped ?? [], rest: string[] = []
  if (left.length) rest.push(`Left out ${left.length} with a name your library already has: ${left.join(', ')}.`)
  for (const x of r.refused ?? []) rest.push(`Left out ${x.name}: ${x.reason}.`)
  return rest.length ? `${said}. ${rest.join(' ')}` : said
}

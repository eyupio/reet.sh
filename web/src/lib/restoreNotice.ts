/** What the Tools page says after a JSON restore: how many skills came back, and which were left out and why. */
export function restoreNotice(r: { restored: number; skipped?: string[] }): string {
  const said = `Restored ${r.restored} ${r.restored === 1 ? 'skill' : 'skills'}`
  const left = r.skipped ?? []
  return left.length ? `${said}. Left out ${left.length} with a name your library already has: ${left.join(', ')}.` : said
}

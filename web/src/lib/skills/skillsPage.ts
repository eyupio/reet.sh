import type { Skill, SkillHealth, SkillRow } from '../api'
import { copyPrompt, installCommand } from '../install'

export type Tone = 'ok' | 'work' | 'bad' | 'off'

const machines = (n: number) => `${n} machine${n === 1 ? '' : 's'}`

/**
 * One line saying where a skill stands on the person's machines. Every state has one. `status` is the row's: a machine
 * that is offline is waiting to install an Active skill, and to remove an Archived one.
 */
export function healthLine(h: SkillHealth, status?: SkillRow['status']): { text: string; tone: Tone; retry: boolean } {
  const hosts = h.hosts ?? []
  const where = hosts.length === 1 ? hosts[0] : machines(hosts.length)
  const line = (text: string, tone: Tone, retry = false) => ({ text, tone, retry })
  switch (h.state) {
    case 'ok':
      return line(h.total === 1 ? 'On 1 machine' : `On ${h.total} machines`, 'ok')
    case 'installing':
      return line(`Installing on ${h.pending} of ${h.total}`, 'work')
    case 'removing':
      return line(hosts.length === 1 ? `Coming off ${hosts[0]}` : `Coming off ${machines(h.pending)}`, 'work')
    case 'failed':
      // Retry asks the machines it failed on to try it again on their next poll.
      return line(`Failed on ${where}`, 'bad', true)
    case 'offline':
      if (status === 'active') return line(`Installing on ${where} when ${hosts.length > 1 ? "they're" : "it's"} back online`, 'work')
      return line(`Removing from ${where} when ${hosts.length > 1 ? "they're" : "it's"} back online`, 'work')
    case 'blocked':
      return line(`Can't write skills on ${where}`, 'bad')
    case 'copying':
      return line(`Copying into reet from ${where}`, 'work')
    case 'copy-failed':
      return line(`Couldn't copy into reet: ${h.reason ?? 'unknown reason'}. It stays on ${where} until you delete it.`, 'bad', true)
    case 'getting':
      return line(hosts.length === 0 ? 'Getting the files' : `Getting a copy from ${where}`, 'work')
    case 'fetch-failed':
      return line(h.reason || "Couldn't fetch the files", 'bad', !h.noRetry)
    case 'off':
      // An Active skill is off every machine only when none installs skills by itself now.
      return line(status === 'active' ? 'No machine installs it by itself' : 'Kept in reet', 'off')
    case 'untouched':
      return line(`Saved in reet, not installed. Still on ${where}.`, 'off')
    default:
      return line('Checking', 'work')
  }
}

/**
 * How many machines install Active skills by themselves now, or null when none does but one would: its sync is paused, or it
 * or reet needs an update. That one follows already, so nothing sends the person to choose it.
 */
export const followers = ({ machines, work }: { machines: number; work: MachineWork }): number | null =>
  machines || (work.paused || work.needsUpdate || work.needsNewerController ? null : 0)

/** Where a skill came from, in a few words. A link is a reference only; reet installs its own copy. */
export function sourceLabel(row: SkillRow): string {
  if (row.originKind === 'written') return 'written by you'
  if (row.originKind === 'kept') return row.origin ? `kept from ${row.origin}` : 'kept from a machine'
  try { return new URL(row.origin).hostname.replace(/^www\./, '') } catch { return row.origin }
}
/** The same as a heading or a choice: a sentence takes a capital, a site's name does not. */
export const sourceTitle = (label: string) => label.replace(/^(written|kept) /, word => word[0].toUpperCase() + word.slice(1))

export type SkillGrouping = 'none' | 'tag' | 'list' | 'source'
export type SkillGroup = { key: string; title: string; rows: SkillRow[] }
/** The rows under a heading each, in their own order. A skill with two tags is under both; the ones with none come last. */
export function groupRows(rows: SkillRow[], by: SkillGrouping): SkillGroup[] {
  if (by === 'none') return rows.length ? [{ key: '', title: '', rows }] : []
  const none = by === 'tag' ? 'No tag' : by === 'list' ? 'On no list' : 'Elsewhere'
  const groups = new Map<string, SkillGroup>()
  for (const row of rows) {
    const under = by === 'tag' ? row.tags.map(t => [t.name, t.name]) : by === 'list' ? row.lists.map(l => [String(l.id), l.name]) : [[sourceLabel(row), sourceTitle(sourceLabel(row))]]
    for (const [key, title] of under.length ? under : [['', '']]) {
      const group = groups.get(key) ?? { key, title: title || none, rows: [] }
      group.rows.push(row)
      groups.set(key, group)
    }
  }
  return [...groups.values()].sort((a, b) => Number(!a.key) - Number(!b.key) || a.title.localeCompare(b.title, undefined, { sensitivity: 'base' }))
}

/** Whether a skill's Retry has Copy without it beside it: a file reet will not hold stopped its copy. */
export function canCopyWithout(h: SkillHealth): boolean {
  return (h.state === 'fetch-failed' || h.state === 'copy-failed') && h.canSkipFile === true
}

/** What the page says once Retry asked the machines a skill failed on to try it again. */
export function retryText(name: string, hosts: string[]): string {
  const where = hosts.length === 1 ? hosts[0] : hosts.length === 2 ? `${hosts[0]} and ${hosts[1]}` : machines(hosts.length)
  return `Trying ${name} again on ${where}.`
}

const skillsLabel = (names: string[]) => (names.length === 1 ? names[0] : `${names.length} skills`)

export function toastText(action: 'archived' | 'deleted' | 'restored' | 'kept', names: string[], machineCount: number): string {
  const what = skillsLabel(names)
  switch (action) {
    case 'archived':
      return `Archived ${what} · coming off ${machines(machineCount)}`
    case 'deleted':
      return `Deleted ${what} · coming off ${machines(machineCount)}`
    case 'restored':
      return `Restored ${what} · going back on ${machines(machineCount)}`
    case 'kept':
      return `Kept ${what} · going to machines that follow your library`
  }
}

/** The skill to focus once `removed` leave the list: the next one, else the one before, else nothing. */
export function focusAfterRemoval(order: string[], removed: string[]): string | null {
  const gone = new Set(removed)
  const first = order.findIndex(id => gone.has(id))
  if (first < 0) return null
  for (let i = first + 1; i < order.length; i++) if (!gone.has(order[i])) return order[i]
  for (let i = first - 1; i >= 0; i--) if (!gone.has(order[i])) return order[i]
  return null
}

/**
 * Whether a skill is on, or on its way to, a machine that follows the library, where a delete takes it off and leaves a
 * backup. None is when no machine follows (`total` is 0), whatever its state: an Active one with no copy is never `off`.
 * Otherwise an Active one is unless it is `off`, and so is an Archived one still coming off, or one reet is getting or
 * copying or could not copy, which stays on its machine until it is deleted. A written one that is left alone, or that
 * reet is still getting, was never on them: the copy there is a skill of the machine's own by the same name, which a
 * delete leaves too.
 */
export function onMachines(r: Pick<SkillRow, 'status' | 'health' | 'yours'>): boolean {
  if (!r.health?.total) return false
  // A written skill whose newer text could not be copied says so before how the older one is coming off.
  const stuck = r.health.state === 'fetch-failed' && r.health.machines.some(m => m.state !== 'off')
  return stuck || (r.status !== 'archived' && r.health.state !== 'off') || (['untouched', 'getting'].includes(r.health.state) ? !r.yours : ['removing', 'offline', 'failed', 'blocked', 'copying', 'copy-failed'].includes(r.health.state))
}

function nameList(names: string[]): string {
  if (names.length <= 3) return names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}` : names[0]
  return `${names.slice(0, 3).join(', ')} and ${names.length - 3} more`
}

/**
 * The one dialog before a delete, or null when none is needed. writtenConfirmed and noCopyConfirmed are the flags
 * the page sends with the delete: the server refuses without them (409 'written' and 'no-copy').
 */
export function deleteConfirm(rows: SkillRow[]): { title: string; body: string; writtenConfirmed: boolean; noCopyConfirmed: boolean } | null {
  const written = rows.filter(r => r.yours)
  const noCopy = rows.filter(r => !r.hasCopy)
  if (!written.length && !noCopy.length) return null
  const title = rows.length === 1 ? `Delete ${rows[0].name}?` : `Delete ${rows.length} skills?`
  const links = written.filter(r => r.published)
  const following = 'machines that follow your library'
  const backup = 'each machine keeps a backup for 30 days'
  const parts: string[] = []
  if (rows.length === 1) {
    if (written.length) parts.push('You wrote this one.')
    if (noCopy.length) parts.push('reet has no copy of this skill.')
    const writing = links.length ? 'your writing and its public link' : 'your writing'
    const fromMachines = onMachines(rows[0]) ? `${links.length ? ',' : ''} and the skill from ${following}; ${backup}` : ''
    if (written.length && noCopy.length) parts.push(`Deleting removes ${writing}${fromMachines}.`)
    else if (written.length) parts.push(`Deleting it removes ${writing}${fromMachines}.`)
    else if (onMachines(rows[0])) parts.push(`Deleting removes it from ${following}; ${backup}.`)
    else parts.push('Deleting removes it.')
  } else {
    if (written.length) parts.push(`You wrote ${nameList(written.map(r => r.name))}.`)
    if (noCopy.length) parts.push(`reet has no copy of ${nameList(noCopy.map(r => r.name))}.`)
    // Only the skills on a machine come off one, and only those leave a backup there.
    const on = rows.filter(onMachines)
    const along = !written.length ? '' : links.length ? `, along with your writing and the public links of ${nameList(links.map(r => r.name))}` : ', along with your writing'
    if (on.length === rows.length) parts.push(`Deleting removes them from ${following}${along}; ${backup}.`)
    else if (on.length) parts.push(`Deleting removes them${along}. ${nameList(on.map(r => r.name))} ${on.length === 1 ? 'comes' : 'come'} off ${following}; ${backup}.`)
    else parts.push(`Deleting removes them${along}.`)
  }
  return { title, body: parts.join(' '), writtenConfirmed: written.length > 0, noCopyConfirmed: noCopy.length > 0 }
}

/** Words to paste into a prompt to use a skill: the session prompt pickers use the same words. */
export { copyPrompt }

/** The command to install a published skill from its public page; null for one that is not published. */
export function installCommandFor(row: SkillRow): string | null {
  if (!row.published || !row.publicUrl) return null
  return installCommand({ sourceType: 'hosted', url: row.publicUrl, name: row.name, slug: row.name } as unknown as Skill)
}

export type MachineWork = { failed: number; installing: number; removing: number; updating?: number; needsUpdate?: number; needsUpdateHost?: string; needsNewerController?: number; needsNewerControllerHost?: string; paused?: number; pausedHost?: string }

/** The paused machines, which reet leaves alone: the one named, or how many; '' when none is paused. */
export function pausedSentence(m: MachineWork): string {
  const n = m.paused ?? 0
  if (n === 0) return ''
  return `Sync is paused on ${n === 1 ? m.pausedHost || '1 machine' : machines(n)}.`
}

/**
 * One sentence for the machines: those that need a look come first, then what the rest are doing. `installing` and
 * `removing` count machines; `updating` is how many machines do either, each once, which is what the sentence counts
 * when installs and removals mix (without it, the two are added). Machines below the skills protocol (`needsUpdate`)
 * come next after failures: they get no skill work until reet on them is updated. Then machines above it
 * (`needsNewerController`), whose reet is newer than this controller: they get none until the controller is updated.
 * The server counts them all (SkillsPageData.work).
 */
export function syncSentence(m: MachineWork): string {
  if (m.failed > 0) return `${machines(m.failed)} ${m.failed === 1 ? 'needs' : 'need'} a look.`
  const old = m.needsUpdate ?? 0
  if (old === 1) return `Update reet on ${m.needsUpdateHost || '1 machine'} to keep its skills in sync`
  if (old > 1) return `Update reet on ${machines(old)} to keep their skills in sync`
  const newer = m.needsNewerController ?? 0
  if (newer === 1) return `${m.needsNewerControllerHost || '1 machine'} runs a newer reet than this controller; update the controller to keep its skills in sync`
  if (newer > 1) return `${machines(newer)} run a newer reet than this controller; update the controller to keep their skills in sync`
  if (m.installing > 0 && m.removing > 0) return `Updating ${machines(m.updating ?? m.installing + m.removing)}…`
  if (m.installing > 0) return `Installing on ${machines(m.installing)}…`
  if (m.removing > 0) return `Coming off ${machines(m.removing)}…`
  return 'Everything is in sync.'
}


/** A search split as the server splits it (store.go splitQuery): tag:x and tag:"x y" apart from the other words. */
export function splitSearch(q: string): { term: string; tags: string[] } {
  const words: string[] = [], tags: string[] = []
  let i = 0
  while (i < q.length) {
    while (i < q.length && q[i] === ' ') i++
    if (i >= q.length) break
    if (q.startsWith('tag:"', i)) {
      const end = q.indexOf('"', i + 5)
      if (end >= 0) {
        const name = q.slice(i + 5, end).trim()
        if (name) tags.push(name.toLowerCase())
        i = end + 1
        continue
      }
    }
    let j = i
    while (j < q.length && q[j] !== ' ') j++
    const word = q.slice(i, j)
    if (word.startsWith('tag:') && word.length > 4) tags.push(word.slice(4).toLowerCase())
    else words.push(word)
    i = j
  }
  return { term: words.join(' '), tags }
}

/**
 * Whether a row matches a search as Markdown and CSV export match it (store ListFor), so an export holds the rows the
 * page shows: the words, as one phrase, in the name, the shelf id, the description or the notes; and every tag:x.
 */
export function matchesSearch(row: Pick<SkillRow, 'name' | 'shelfId' | 'description' | 'notes' | 'tags'>, q: string): boolean {
  const { term, tags } = splitSearch(q)
  const own = new Set(row.tags.map(t => t.name.toLowerCase()))
  if (!tags.every(t => own.has(t))) return false
  if (!term) return true
  const needle = term.toLowerCase()
  return [row.name, row.shelfId, row.description, row.notes].some(field => (field ?? '').toLowerCase().includes(needle))
}

/** When a skill came into the library, as the opened skill shows it beside where it came from: "12 Nov", with the year
 *  when it is not this year's; '' without a date. */
export function arrivedOn(ts: number | undefined, now = Date.now()): string {
  if (!ts) return ''
  const when = new Date(ts)
  const sameYear = when.getFullYear() === new Date(now).getFullYear()
  return when.toLocaleDateString('en-GB', sameYear ? { day: 'numeric', month: 'short' } : { day: 'numeric', month: 'short', year: 'numeric' })
}

/** How one saved version of a skill came about, in plain words. oldest says it is the skill's first version. */
export function historyWhat(e: { kind: string; machine?: string }, oldest: boolean): string {
  switch (e.kind) {
    case 'edit': return 'Edited'
    case 'original': return oldest ? 'Imported' : 'Updated from original'
    case 'capture': case 'import': return `Kept from ${e.machine || 'a machine'}`
    case 'use-version': return `Took the version on ${e.machine || 'a machine'}`
    case 'restore': return 'Put back'
    case 'user': return 'Written in reet'
    case 'fork': return 'Copied into reet'
    default: return 'Saved'
  }
}

/** One line of a skill's history: "Edited 12 Nov", "Kept from Elitebook 1 Nov". when overrides the day, as versionDay
 *  words it. */
export function historyLine(e: { kind: string; machine?: string; savedAt: number }, oldest: boolean, now = Date.now(), when = arrivedOn(e.savedAt, now)): string {
  return `${historyWhat(e, oldest)} ${when}`
}

/** When a version was saved: its day ("3 Nov"), with the time ("3 Nov, 14:05") when another of all shares that day. */
export function versionDay(v: { savedAt: number }, all: { savedAt: number }[], now = Date.now()): string {
  const day = arrivedOn(v.savedAt, now)
  if (all.filter(o => arrivedOn(o.savedAt, now) === day).length < 2) return day
  return `${day}, ${new Date(v.savedAt).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })}`
}

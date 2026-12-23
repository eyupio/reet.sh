// What the command palette lists and in which order. Pure: a page gives its actions, with the code its buttons run.
import type { JumpItem } from '../shell/tabs'
import type { TerminalIconName } from './icons'
import type { Tool } from './paneTools'

export type PaletteItem = {
  id: string
  group: 'Actions' | 'Machines' | 'Saved commands' | 'Go to'
  label: string
  detail?: string
  icon?: TerminalIconName
  /** Its key, as the Keys list writes it. */
  key?: string
  /** Why it cannot be done now, as a sentence: it is listed, says so and does nothing. */
  off?: string
  run: () => void
}

/** The items every word of the query is in. A label that starts with it is first, then a word that does, then the rest,
 *  each in the order given and beside others of its group. With nothing typed, everything there is to do: places to go are only for finding. */
export function paletteMatches(items: PaletteItem[], query: string, limit = 60): PaletteItem[] {
  const q = query.trim().toLowerCase()
  if (!q) return items.filter(i => i.group !== 'Go to').slice(0, limit)
  const words = q.split(/\s+/)
  const rank = (i: PaletteItem) => { const label = i.label.toLowerCase(); return label.startsWith(q) ? 0 : ` ${label}`.includes(` ${q}`) ? 1 : 2 }
  const found = items.filter(i => { const text = `${i.label} ${i.detail ?? ''}`.toLowerCase(); return words.every(w => text.includes(w)) })
    .map(i => ({ i, r: rank(i) })).sort((a, b) => a.r - b.r).map(({ i }) => i).slice(0, limit)
  const groups = [...new Set(found.map(i => i.group))]
  return groups.flatMap(g => found.filter(i => i.group === g))
}

/** The terminal's own keys, by tool. */
export const toolKeys = (labels: { search: string; copy: string }, mac: boolean): Record<string, string> => ({ search: labels.search, copy: labels.copy, earlier: 'Shift+PageUp', paste: mac ? 'Cmd+V' : 'Ctrl+V' })

export function toolItems(tools: readonly Tool[], keys: Readonly<Record<string, string>>): PaletteItem[] {
  return tools.map(t => ({ id: t.id, group: 'Actions', label: t.label, icon: t.icon, key: keys[t.id], off: t.off, run: () => t.run() }))
}

/** What the Jump box finds. `own` opens a row on this page and says whether it did; any other goes to its address. */
export function goItems(rows: readonly JumpItem[], go: (href: string) => void, own: (row: JumpItem) => boolean = () => false): PaletteItem[] {
  return rows.map(row => ({ id: `${row.kind} ${row.href}`, group: 'Go to', label: row.label, detail: row.detail, run: () => { if (!own(row)) go(row.href) } }))
}

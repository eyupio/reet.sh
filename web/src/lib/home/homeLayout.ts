// How a person has arranged Home's side panels, kept in this browser for each account. Storage can be missing, blocked or
// written by another version, so a read takes only what it knows and puts a panel it was not told about at the end.
export const PANELS = ['machines', 'working', 'plans', 'desks'] as const
export type PanelId = typeof PANELS[number]
export const PANEL_NAMES: Record<PanelId, string> = { machines: 'Machines', working: 'Factory working', plans: 'Plans', desks: 'Desks' }
export interface HomeLayout { order: PanelId[]; hidden: PanelId[]; compact: boolean }

export const standardLayout = (): HomeLayout => ({ order: [...PANELS], hidden: [], compact: false })
export const isStandard = (layout: HomeLayout) => !layout.compact && !layout.hidden.length && layout.order.every((id, i) => id === PANELS[i])

const known = (value: unknown): PanelId[] => Array.isArray(value) ? PANELS.filter(id => value.includes(id)).sort((a, b) => value.indexOf(a) - value.indexOf(b)) : []

export function readLayout(storage: Pick<Storage, 'getItem'> | undefined, key: string): HomeLayout {
  try {
    const saved = JSON.parse(storage?.getItem(key) ?? '') as Partial<Record<keyof HomeLayout, unknown>>
    const order = known(saved.order)
    return { order: [...order, ...PANELS.filter(id => !order.includes(id))], hidden: known(saved.hidden), compact: saved.compact === true }
  } catch { return standardLayout() }
}

export function writeLayout(storage: Pick<Storage, 'setItem'> | undefined, key: string, layout: HomeLayout): void {
  try { storage?.setItem(key, JSON.stringify(layout)) } catch { /* The choice still holds for this visit. */ }
}

/** The panel one place up (-1) or down (1); at either end nothing changes. */
export function movePanel(layout: HomeLayout, id: PanelId, by: -1 | 1): HomeLayout {
  const from = layout.order.indexOf(id), to = from + by
  if (from < 0 || to < 0 || to >= layout.order.length) return layout
  const order = [...layout.order]
  ;[order[from], order[to]] = [order[to], order[from]]
  return { ...layout, order }
}

export const showPanel = (layout: HomeLayout, id: PanelId, shown: boolean): HomeLayout =>
  ({ ...layout, hidden: shown ? layout.hidden.filter(other => other !== id) : [...layout.hidden.filter(other => other !== id), id] })

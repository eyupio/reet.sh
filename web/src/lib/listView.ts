// A list page's choices (search, filters, sort, grouping, row size). The address carries them, so a view can be shared or
// reloaded; this browser keeps them, so they are there on return. Storage can be missing, full or blocked, and either
// place can hold a value the page no longer offers, so every read is checked and falls back to the first-visit view.
type View = Record<string, string>
type Allowed<V extends View> = { [K in keyof V]?: readonly string[] }
const MAX = 200

/** The view the address names, else the one kept here, else `first`. An address that names any choice is the whole view. */
export function readView<V extends View>(first: V, allowed: Allowed<V>, search: string, kept: string | null = null): V {
  const params = new URLSearchParams(search)
  let from: View = {}
  if (Object.keys(first).some(name => params.has(name))) from = Object.fromEntries(params)
  else {
    try {
      const saved: unknown = JSON.parse(kept ?? '')
      if (saved && typeof saved === 'object') from = saved as View
    } catch { /* nothing usable is kept */ }
  }
  const view: View = { ...first }
  for (const name of Object.keys(first)) {
    const value: unknown = Object.hasOwn(from, name) ? from[name] : undefined
    if (typeof value === 'string' && value.length <= MAX && (allowed[name]?.includes(value) ?? true)) view[name] = value
  }
  return view as V
}

/** `search` with the view's choices in it: the first-visit ones are left out, and what is not the view's is kept. */
export function viewSearch<V extends View>(first: V, view: V, search: string): string {
  const params = new URLSearchParams(search)
  for (const name of Object.keys(first)) {
    if (view[name] === first[name]) params.delete(name)
    else params.set(name, view[name])
  }
  const text = params.toString()
  return text ? `?${text}` : ''
}

/** What to keep of a view: only what differs from `first`, and never the choices `forget` names. Null when that is nothing. */
export function keptView<V extends View>(first: V, view: V, forget: readonly (keyof V)[] = []): string | null {
  const kept = Object.entries(view).filter(([name, value]) => value !== first[name] && !forget.includes(name))
  return kept.length ? JSON.stringify(Object.fromEntries(kept)) : null
}

export function readKept(key: string): string | null {
  try { return localStorage.getItem(key) } catch { return null }
}
export function writeKept(key: string, value: string | null) {
  try {
    if (value === null) localStorage.removeItem(key)
    else localStorage.setItem(key, value)
  } catch { /* the page starts from its first-visit view next time */ }
}
/** Keeps the view here from the person's first change on: one that somebody else's address brought is not taken for theirs. */
export function viewKeeper<V extends View>(key: string, first: V, forget: readonly (keyof V)[] = []) {
  let opened: string | null | undefined
  let changed = false
  return (view: V) => {
    const now = keptView(first, view, forget)
    if (opened === undefined) opened = now
    changed ||= now !== opened
    if (changed) writeKept(key, now)
  }
}
/** Puts the view in the address without a new history entry. */
export function showInAddress<V extends View>(first: V, view: V) {
  const search = viewSearch(first, view, location.search)
  if (search !== location.search) history.replaceState(history.state, '', `${location.pathname}${search}${location.hash}`)
}

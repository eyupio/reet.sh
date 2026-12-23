// The desk's and the terminal's keys, which a person can change in this browser. A press is read by its physical key
// (`code`), so a keyboard layout or Shift's symbol does not change it.
import { derived, writable } from 'svelte/store'

export type ShortcutId = 'splitRight' | 'splitDown' | 'zoom' | 'typeAll' | 'closePane' | 'newTab' | 'prevTab' | 'nextTab' | 'commandBar' | 'keys' | 'palette' | 'copy' | 'search' | 'maximise'
export type Chord = { ctrl: boolean; alt: boolean; shift: boolean; meta: boolean; code: string }
type Keys = Record<ShortcutId, Chord>
type Press = Pick<KeyboardEvent, 'ctrlKey' | 'altKey' | 'shiftKey' | 'metaKey' | 'code'> & Partial<Pick<KeyboardEvent, 'getModifierState'>>

export const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad|iPod/.test(navigator.platform)

/** Every key that can be changed, in the order the list shows them. */
export const SHORTCUTS: readonly { id: ShortcutId; label: string; where: 'Desks and sessions' | 'Desks' | 'Terminal' }[] = [
  { id: 'palette', label: 'Commands', where: 'Desks and sessions' },
  { id: 'keys', label: 'Keyboard shortcuts', where: 'Desks and sessions' },
  { id: 'splitRight', label: 'Split right', where: 'Desks' },
  { id: 'splitDown', label: 'Split down', where: 'Desks' },
  { id: 'zoom', label: 'Zoom the pane, or show them all', where: 'Desks' },
  { id: 'typeAll', label: 'Type in all panes', where: 'Desks' },
  { id: 'closePane', label: 'Close the pane', where: 'Desks' },
  { id: 'newTab', label: 'New tab', where: 'Desks' },
  { id: 'prevTab', label: 'Previous tab', where: 'Desks' },
  { id: 'nextTab', label: 'Next tab', where: 'Desks' },
  { id: 'commandBar', label: 'Command bar', where: 'Desks' },
  { id: 'copy', label: 'Copy the selection', where: 'Terminal' },
  { id: 'search', label: 'Search the terminal', where: 'Terminal' },
  { id: 'maximise', label: 'Maximise the terminal, in a session', where: 'Terminal' },
]

const chord = (held: string, code: string): Chord => ({ ctrl: held.includes('C'), alt: held.includes('A'), shift: held.includes('S'), meta: held.includes('M'), code })
/** Alt+Shift with a letter shadows no shell key: a shell sees Esc and a capital, which nothing binds by default. The tab
 *  brackets are readline keys (M-{ and M-}), so a desk takes them only when there is a tab to go to. */
export const defaults = (mac: boolean): Keys => ({
  splitRight: chord('AS', 'KeyD'), splitDown: chord('AS', 'KeyE'), zoom: chord('AS', 'KeyZ'), typeAll: chord('AS', 'KeyA'), closePane: chord('AS', 'KeyW'),
  newTab: chord('AS', 'KeyT'), prevTab: chord('AS', 'BracketLeft'), nextTab: chord('AS', 'BracketRight'), commandBar: chord('AS', 'KeyK'),
  keys: chord('AS', 'KeyH'), palette: chord('AS', 'KeyP'), maximise: chord('AS', 'KeyM'),
  copy: mac ? chord('M', 'KeyC') : chord('CS', 'KeyC'), search: mac ? chord('MS', 'KeyF') : chord('CS', 'KeyF'),
})
export const sameChord = (a: Chord, b: Chord): boolean => a.code === b.code && a.ctrl === b.ctrl && a.alt === b.alt && a.shift === b.shift && a.meta === b.meta

const NAMES: Record<string, string> = { BracketLeft: '[', BracketRight: ']', Backquote: '`', Minus: '-', Equal: '=', Semicolon: ';', Quote: "'", Comma: ',', Period: '.', Slash: '/', Backslash: '\\' }
const keyName = (code: string) => NAMES[code] ?? code.replace(/^(Key|Digit|Arrow)(?=.)/, '')
export function chordLabel(c: Chord, mac: boolean): string {
  return [c.ctrl && 'Ctrl', c.meta && (mac ? 'Cmd' : 'Meta'), c.alt && (mac ? 'Option' : 'Alt'), c.shift && 'Shift', keyName(c.code)].filter(Boolean).join('+')
}

/** AltGr types a character. A Mac has none: Option is a key there, though some browsers call it AltGr. */
export const altGr = (e: Press, mac = isMac): boolean => !mac && !!e.getModifierState?.('AltGraph')
/** The keys held in a press, or null for a modifier alone and for AltGr. */
export function pressed(e: Press, mac = isMac): Chord | null {
  if (!e.code || /^(Shift|Control|Alt|Meta|OS)(Left|Right)$|^(CapsLock|NumLock|ScrollLock|Fn|FnLock|Unidentified)$/.test(e.code) || altGr(e, mac)) return null
  return { ctrl: e.ctrlKey, alt: e.altKey, shift: e.shiftKey, meta: e.metaKey, code: e.code }
}
export function shortcutFor(e: Press, now: Keys, mac = isMac): ShortcutId | null {
  const press = pressed(e, mac)
  return press && (SHORTCUTS.find(s => sameChord(now[s.id], press))?.id ?? null)
}

/** Why a press cannot be this action's key, as a sentence, or '' when it can. */
export function refusal(c: Chord, id: ShortcutId, now: Keys, mac: boolean): string {
  const label = chordLabel(c, mac), only = (held: string) => sameChord(c, chord(held, c.code)), is = (...codes: string[]) => codes.includes(c.code.replace(/^Digit\d$/, 'Digit'))
  if (!c.ctrl && !c.alt && !c.meta) return `Hold ${mac ? 'Cmd, Option or Ctrl' : 'Ctrl or Alt'} with it. On its own it types in the shell.`
  if (only('C') && !/^F\d+$/.test(c.code)) return `${label} belongs to the shell. Hold Shift as well.`
  if (!mac && (c.meta || only('A') && is('F4', 'Tab', 'Space'))) return 'Your computer keeps that key for itself.'
  if (!mac && c.ctrl && c.alt) return 'Ctrl+Alt types a character on many keyboards.'
  const main = mac ? 'M' : 'C'
  if (only(main) && is('KeyT', 'KeyN', 'KeyW', 'KeyQ', 'Tab', 'KeyL', 'KeyR', 'KeyH', 'KeyM', 'Space', 'Digit', ...(id === 'copy' ? [] : ['KeyC'])) || only(`${main}S`) && is('KeyT', 'KeyN', 'KeyW', 'Tab')) return `The browser${mac ? ' or your Mac' : ''} keeps ${label}.`
  if ((only('C') || only('M') || only('CS') || only('MS')) && is('KeyV')) return `${label} pastes and cannot be changed.`
  if (only('AS') && c.code.startsWith('Arrow')) return `${chordLabel(chord('AS', ''), mac)}+arrows move between panes and cannot be changed.`
  if (only('AS') && /^Digit[1-9]$/.test(c.code)) return `${chordLabel(chord('AS', ''), mac)}+1 to 9 choose a tab and cannot be changed.`
  const holder = SHORTCUTS.find(s => s.id !== id && sameChord(now[s.id], c))
  return holder ? `${holder.label} has ${label}.` : ''
}

const KEY = 'reet-terminal-shortcuts'
const isChord = (v: unknown): v is Chord => { const c = v as Chord | null; return !!c && typeof c.code === 'string' && !!c.code && [c.ctrl, c.alt, c.shift, c.meta].every(held => typeof held === 'boolean') }

/** The saved keys over the defaults. If two are on one key, or one is refused, which was meant cannot be known: the defaults. */
export function readShortcuts(raw: string | null, mac: boolean): Keys {
  const own = defaults(mac)
  let saved: unknown
  try { saved = JSON.parse(raw || '{}') } catch { return own }
  const next = { ...own }, all = (saved ?? {}) as Record<string, unknown>
  for (const { id } of SHORTCUTS) if (Object.hasOwn(all, id) && isChord(all[id])) { const { ctrl, alt, shift, meta, code } = all[id]; next[id] = { ctrl, alt, shift, meta, code } }
  return SHORTCUTS.some(({ id }) => !sameChord(next[id], own[id]) && refusal(next[id], id, next, mac)) ? own : next
}

const read = () => { try { return localStorage.getItem(KEY) } catch { return null } }
export const shortcuts = writable<Keys>(readShortcuts(read(), isMac))
/** Each action's key in words, for a title, a menu or the palette. */
export const keyLabels = derived(shortcuts, now => Object.fromEntries(SHORTCUTS.map(({ id }) => [id, chordLabel(now[id], isMac)])) as Record<ShortcutId, string>)

/** null puts the default back. */
export function setShortcut(id: ShortcutId, to: Chord | null): void {
  const own = defaults(isMac)
  shortcuts.update(now => {
    const next = { ...now, [id]: to ?? own[id] }, changed = Object.fromEntries(Object.entries(next).filter(([name, c]) => !sameChord(c, own[name as ShortcutId])))
    try { if (Object.keys(changed).length) localStorage.setItem(KEY, JSON.stringify(changed)); else localStorage.removeItem(KEY) } catch { /* it holds until the page goes */ }
    return next
  })
}
export function resetShortcuts(): void {
  try { localStorage.removeItem(KEY) } catch { /* as above */ }
  shortcuts.set(defaults(isMac))
}

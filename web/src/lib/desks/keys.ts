// The desk's keys: Alt+Shift chords only, read by physical key (`code`) so a keyboard layout or Shift's symbol does not
// change them. The letter chords shadow no shell key: a shell sees Alt+Shift+letter as Esc and a capital, which nothing
// binds by default, and Ctrl or Meta with them is left alone. The tab chords (digits and brackets) are readline keys
// (M-! … M-*, M-{, M-}), so the desk takes them only when there is a tab to go to. Alt+Shift+M (the Sessions terminal's maximise) is not a desk key;
// a desk pane zooms instead.

export type DeskKey = 'splitRight' | 'splitDown' | 'focusLeft' | 'focusRight' | 'focusUp' | 'focusDown' | 'zoom' | 'closePane' | 'newTab' | 'prevTab' | 'nextTab' | 'commandBar' | 'palette' | { tab: number }

const CODES: Record<string, Exclude<DeskKey, { tab: number }>> = {
  KeyD: 'splitRight', KeyE: 'splitDown',
  ArrowLeft: 'focusLeft', ArrowRight: 'focusRight', ArrowUp: 'focusUp', ArrowDown: 'focusDown',
  KeyZ: 'zoom', KeyW: 'closePane', KeyT: 'newTab', BracketLeft: 'prevTab', BracketRight: 'nextTab', KeyK: 'commandBar', KeyP: 'palette',
}

/** The desk action for a key press, or null for anything that is not exactly Alt+Shift and one of the chords. */
export function deskKey(e: { altKey: boolean; shiftKey: boolean; ctrlKey: boolean; metaKey: boolean; code: string }): DeskKey | null {
  if (!e.altKey || !e.shiftKey || e.ctrlKey || e.metaKey) return null
  const digit = /^Digit([1-9])$/.exec(e.code)
  if (digit) return { tab: Number(digit[1]) }
  return CODES[e.code] ?? null
}

/** What the desk menu's Keys entry lists, in this order. */
export const DESK_KEYS: { keys: string; label: string }[] = [
  { keys: 'Alt+Shift+P', label: 'Commands: find and run anything' },
  { keys: 'Alt+Shift+D', label: 'Split right' },
  { keys: 'Alt+Shift+E', label: 'Split down' },
  { keys: 'Alt+Shift+arrows', label: 'Move focus to the next pane' },
  { keys: 'Alt+Shift+Z', label: 'Zoom the pane, or show them all' },
  { keys: 'Alt+Shift+W', label: 'Close the pane' },
  { keys: 'Alt+Shift+T', label: 'New tab' },
  { keys: 'Alt+Shift+[ and ]', label: 'Previous and next tab' },
  { keys: 'Alt+Shift+1…9', label: 'Tab by number' },
  { keys: 'Alt+Shift+K', label: 'Command bar' },
]

/** The terminal's own keys, listed after the desk's in the Keys dialog. */
export const TERMINAL_KEYS: { keys: string; label: string }[] = [
  { keys: 'Ctrl+Shift+F / Cmd+Shift+F', label: 'Search the terminal' },
  { keys: 'Enter / Shift+Enter', label: 'Next and previous search match' },
  { keys: 'Escape', label: 'Close search, or earlier output' },
  { keys: 'Shift+PageUp', label: 'Open earlier output' },
  { keys: 'ContextMenu / Shift+F10', label: 'Open the terminal actions menu' },
  { keys: 'Ctrl+Shift+C / Cmd+C', label: 'Copy the selection; Ctrl+C without one interrupts' },
  { keys: 'Ctrl+V / Cmd+V', label: 'Paste into the terminal' },
]

// The desk's keys: those a person can change (terminal/shortcuts.ts), and two sets that are fixed: Alt+Shift with an arrow
// moves between panes, and with a digit goes to a tab. The digits are readline keys (M-! … M-*), so the desk takes one only
// when there is a tab to go to. Copy, Search and Maximise belong to the terminal, not to the desk.
import { shortcutFor, type Chord, type ShortcutId } from '../terminal/shortcuts'

export type DeskKey = Exclude<ShortcutId, 'copy' | 'search' | 'maximise'> | 'focusLeft' | 'focusRight' | 'focusUp' | 'focusDown' | { tab: number }

const ARROWS = { ArrowLeft: 'focusLeft', ArrowRight: 'focusRight', ArrowUp: 'focusUp', ArrowDown: 'focusDown' } as const

/** The desk action for a key press, or null for one that is not the desk's. */
export function deskKey(e: Pick<KeyboardEvent, 'altKey' | 'shiftKey' | 'ctrlKey' | 'metaKey' | 'code'>, now: Record<ShortcutId, Chord>): DeskKey | null {
  const own = shortcutFor(e, now)
  if (own) return own === 'copy' || own === 'search' || own === 'maximise' ? null : own
  if (!e.altKey || !e.shiftKey || e.ctrlKey || e.metaKey) return null
  const digit = /^Digit([1-9])$/.exec(e.code)
  return digit ? { tab: Number(digit[1]) } : Object.hasOwn(ARROWS, e.code) ? ARROWS[e.code as keyof typeof ARROWS] : null
}

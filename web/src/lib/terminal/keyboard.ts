import { sameChord, defaults, shortcutFor, type Chord, type ShortcutId } from './shortcuts'

export type Shortcut = 'copy' | 'native-paste' | 'search' | 'context-menu' | 'terminal'

// Used only by xterm, never editable app fields. Native paste is left to the
// browser's paste event so a single shortcut cannot send clipboard text twice.
// Copy and Search are read by letter while they are where they come (both Ctrl and Cmd, on any keyboard layout); one that
// has been changed (shortcuts.ts) is on its own key and no longer there. Ctrl+C with text selected, and Cmd+C, go on copying.
export function terminalShortcut(event: Pick<KeyboardEvent,'type'|'key'|'code'|'ctrlKey'|'metaKey'|'shiftKey'|'altKey'>, selected: boolean, mac: boolean, now: Record<ShortcutId, Chord> = defaults(mac)): Shortcut {
  if (event.type !== 'keydown') return 'terminal'
  const own = defaults(mac), moved = (id: 'copy' | 'search') => !sameChord(now[id], own[id]), pressed = shortcutFor(event, now, mac)
  if ((pressed === 'copy' || pressed === 'search') && moved(pressed)) return pressed
  if (event.altKey) return 'terminal'
  // The keyboard's own context-menu key and Shift+F10, when no command modifier joins them.
  if (!event.ctrlKey && !event.metaKey && (event.key === 'ContextMenu' && !event.shiftKey || event.key === 'F10' && event.shiftKey)) return 'context-menu'
  const key = event.key.toLowerCase()
  if ((event.ctrlKey || event.metaKey) && event.shiftKey && key === 'f' && !moved('search')) return 'search'
  if ((event.ctrlKey || event.metaKey) && key === 'v') return 'native-paste'
  if (key === 'c' && (event.metaKey && !event.ctrlKey || event.ctrlKey && (event.shiftKey ? !moved('copy') : selected && !mac))) return 'copy'
  return 'terminal'
}

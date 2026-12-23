// The command palette belongs to the page that has the actions (a desk, Sessions). While one of them is open it says so
// here, and Jump, its `/` key and the status bar open the palette instead of the plain Jump box. The app gives it what
// Jump searches.
import type { JumpItem } from './tabs'

export const paletteHost = $state<{ open: (() => void) | null; jump: () => Promise<JumpItem[]>; live: JumpItem[] }>({ open: null, jump: async () => [], live: [] })
/** As the Keys list writes it. */
export const PALETTE_KEYS = 'Alt+Shift+P'

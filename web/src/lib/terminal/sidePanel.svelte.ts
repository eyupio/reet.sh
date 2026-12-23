import {
  ALWAYS_DOCKED, changeMode, chevronNext, clampPanelWidth, defaultLayout, defaultPanelWidth, isPhone, keepOpen, layoutRecord, panelDocks, panelMode,
  readLayout, screenShortSide, SNAP_TO_MINI, widestPanel, type PanelMode,
} from './panelLayout'

/** The separator's 8 px track sits between the panel and the terminal; the panel takes at most 40 % of what is left. */
const SEPARATOR_TRACK = 8
const readScreen = () => screenShortSide(window.screen, innerWidth, innerHeight)

/**
 * The side panel beside a terminal, the same on Sessions and on a desk (see panelLayout.ts): full, the 64 px mini rail, or
 * closed. Full is a docked column from 600 px (below 960 px while Keep open is on, by default from 768 px); on a phone, or
 * a tablet whose person turned Keep open off, it is a drawer over the terminal. A phone is told by its screen's shorter
 * side, not the window's height. One saved layout serves both pages, but a desk (`desk`) shares its width between panes, so
 * under 960 px its panel is a drawer whatever Keep open says, and what is done with it there is not saved.
 */
export class SidePanel {
  readonly key: string
  readonly desk: boolean
  mode = $state<PanelMode>('closed')
  pinned = $state<boolean | undefined>()
  /** The width of the row the panel shares with the terminal, bound by the page. */
  bodyWidth = $state(0)
  resizing = $state(false)
  viewport = $state(innerWidth)
  #screen = $state(readScreen())
  /** The width asked for; `width` is what the row has room for. */
  wanted = $state(0)

  readonly phone = $derived.by(() => isPhone(this.viewport, this.#screen))
  /** Keep open as shown: the person's choice, or on by default from 768 px. */
  readonly keptOpen = $derived.by(() => keepOpen(this.pinned, this.viewport))
  readonly #pin = $derived.by(() => this.desk ? false : this.pinned)
  readonly view = $derived.by<'docked' | 'drawer' | 'mini' | 'closed'>(() => {
    if (this.phone) return this.mode === 'full' ? 'drawer' : 'closed'
    return this.mode !== 'full' ? this.mode : panelDocks(this.viewport, this.#pin) ? 'docked' : 'drawer'
  })
  readonly open = $derived.by(() => this.view === 'docked' || this.view === 'drawer')
  readonly #room = $derived.by(() => Math.max(0, this.bodyWidth - SEPARATOR_TRACK))
  readonly width = $derived.by(() => clampPanelWidth(this.wanted, this.#room))
  readonly max = $derived.by(() => widestPanel(this.#room))

  /** Read before the first paint, so the waiting skeleton and the real page agree on every width. */
  constructor(key: string, desk = false) {
    this.key = key
    this.desk = desk
    const saved = (() => { try { return readLayout(localStorage.getItem(key)) } catch { return readLayout(null) } })()
    this.pinned = saved.pinned
    this.mode = panelMode(innerWidth, saved.mode, desk ? false : saved.pinned, isPhone(innerWidth, readScreen()))
    this.wanted = saved.width ?? defaultPanelWidth(innerWidth)
    // The skeleton reads the same record, so the panel never changes width as the real workspace takes over.
    if (!desk) try { localStorage.setItem('reet.workspace.panel', JSON.stringify(layoutRecord(this.mode, this.wanted, this.pinned))) } catch { /* optional browser preference */ }
  }

  /** Saved only when a person changes the layout on a tablet or desktop: never on load, never the untouched defaults, never
   *  a phone's drawer opening and closing (so a phone visit leaves the wider screen's choice as it was). */
  save() {
    if (this.phone || (this.desk && this.viewport < ALWAYS_DOCKED)) return
    const record = JSON.stringify(layoutRecord(this.mode, this.wanted, this.pinned))
    try {
      localStorage.setItem('reet.workspace.panel', record)
      const stored = localStorage.getItem(this.key)
      if (stored === record || (stored === null && record === JSON.stringify(defaultLayout(this.viewport)))) return
      localStorage.setItem(this.key, record)
    } catch { /* optional browser preference */ }
  }

  /** Every change of mode goes through here: expanding the rail on a tablet or desktop turns Keep open on, so it docks. */
  setMode(next: PanelMode) {
    const changed = changeMode(this.mode, next, this.pinned, this.phone)
    this.mode = changed.mode
    this.pinned = changed.pinned
  }

  toggle() { this.setMode(this.open ? 'closed' : 'full'); this.save() }
  /** The panel's chevron; says which mode it went to, so the page can put the focus on the control that undoes it. */
  chevron(): PanelMode { const next = chevronNext(this.mode, this.phone); this.setMode(next); this.save(); return next }
  expand() { this.setMode('full'); this.save() }
  togglePin() { this.pinned = !this.keptOpen; this.save() }
  closeDrawer() { if (this.view === 'drawer') this.mode = 'closed' }

  /** A width below SNAP_TO_MINI is the mini rail; widening a key from there restores the full panel at PANEL_MIN. */
  setWidth(px: number) {
    if (px < SNAP_TO_MINI) { this.setMode('mini'); return }
    this.setMode('full')
    this.wanted = clampPanelWidth(px, this.#room)
  }
  commitWidth(px: number) { this.setWidth(px); this.save() }

  /** Call when the window changes size. A docked panel that would become a drawer closes rather than cover the terminal. */
  measure() {
    const docked = this.view === 'docked'
    this.viewport = innerWidth
    this.#screen = readScreen()
    if (docked && !panelDocks(this.viewport, this.#pin, this.phone)) this.mode = 'closed'
  }
}

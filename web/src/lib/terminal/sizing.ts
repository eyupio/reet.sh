// Terminal sizing rules that do not need a browser: the font default, the size
// sent to the host, resize hygiene, and how a phone keyboard is detected.

export type Size = { cols: number; rows: number }

export const FONT_MIN = 10, FONT_MAX = 22, DESKTOP_FONT = 14, PHONE_FONT = 11
// Below this the agent re-lays out for a grid it cannot use, and a full-screen
// app may truncate what it later has to repaint. The protocol allows 2×1.
export const MIN_COLS = 20, MIN_ROWS = 8, MAX_COLS = 500, MAX_ROWS = 300

/** The stored preference wins when it is in range; otherwise phones start smaller so agent layouts fit. */
export function initialFontSize(stored: string | null | undefined, phone: boolean): number {
  const size = stored ? Number(stored) : NaN
  return size >= FONT_MIN && size <= FONT_MAX ? size : phone ? PHONE_FONT : DESKTOP_FONT
}

export function hostSize(cols: number, rows: number): Size {
  return { cols: Math.min(MAX_COLS, Math.max(MIN_COLS, cols)), rows: Math.min(MAX_ROWS, Math.max(MIN_ROWS, rows)) }
}

const same = (a: Size | null, b: Size | null) => !!a && !!b && a.cols === b.cols && a.rows === b.rows

type Timer = ReturnType<typeof setTimeout>
export type ResizeSenderOptions = { delay?: number; gap?: number; setTimer?: (fn: () => void, ms: number) => Timer; clearTimer?: (timer: Timer) => void }

/**
 * Sends the host its terminal size: only after a burst of layout changes has
 * settled, never a size the host already has, and, on request, a one-row nudge
 * that makes a full-screen app repaint (tmux forwards a real size change).
 * `send` returns false when the connection could not deliver the frame.
 */
export class ResizeSender {
  private sent: Size | null = null
  private wanted: Size | null = null
  private timer: Timer | null = null
  private nudging = false
  private held = false
  private readonly send: (size: Size) => boolean
  private readonly delay: number
  private readonly gap: number
  private readonly setTimer: (fn: () => void, ms: number) => Timer
  private readonly clearTimer: (timer: Timer) => void

  constructor(send: (size: Size) => boolean, options: ResizeSenderOptions = {}) {
    this.send = send
    this.delay = options.delay ?? 150
    this.gap = options.gap ?? 300
    this.setTimer = options.setTimer ?? ((fn, ms) => setTimeout(fn, ms))
    this.clearTimer = options.clearTimer ?? (timer => clearTimeout(timer))
  }
  /** The host already has this size, e.g. from the attachment ticket. */
  known(size: Size) { this.cancel(); this.sent = { ...size }; this.wanted = { ...size } }
  request(size: Size) {
    this.wanted = { ...size }
    // A nudge in progress already ends on the wanted size, after its full gap.
    if (this.nudging) return
    this.cancel()
    // Held (the sessions panel is being dragged): the size waits for the release, however long the pauses.
    if (!this.held) this.timer = this.setTimer(() => this.flush(), this.delay)
  }
  /** Holds sizes back while true; releasing sends the latest wanted size once, after the usual delay. */
  hold(on: boolean) {
    if (on === this.held) return
    this.held = on
    if (!on && this.wanted && !same(this.wanted, this.sent) && !this.nudging) { this.cancel(); this.timer = this.setTimer(() => this.flush(), this.delay) }
  }
  nudge() {
    const target = this.wanted ?? this.sent
    if (!target) return
    this.cancel()
    // One row shorter, or one taller at the floor, so the nudge never goes below MIN_ROWS.
    const step = { cols: target.cols, rows: target.rows - 1 >= MIN_ROWS ? target.rows - 1 : target.rows + 1 }
    if (!this.send(step)) return
    this.sent = step
    this.nudging = true
    this.timer = this.setTimer(() => this.flush(), this.gap)
  }
  dispose() { this.cancel() }
  private flush() {
    this.timer = null; this.nudging = false
    if (!this.wanted || same(this.wanted, this.sent)) return
    if (this.send({ ...this.wanted })) this.sent = { ...this.wanted }
  }
  private cancel() { if (this.timer !== null) this.clearTimer(this.timer); this.timer = null; this.nudging = false }
}

export const REPAINT_AFTER_HIDDEN = 30_000, REPAINT_COOLDOWN = 5_000

/**
 * Whether a return to the page sends the repaint nudge. Phones freeze background
 * tabs, so a touch screen always repaints; elsewhere only after a long absence.
 * Never twice within the cooldown (a reattach also counts as a repaint).
 */
export function repaintOnReturn(context: { hiddenFor: number; coarse: boolean; sinceRepaint: number }): boolean {
  return context.sinceRepaint >= REPAINT_COOLDOWN && (context.coarse || context.hiddenFor >= REPAINT_AFTER_HIDDEN)
}

export type ViewportReading = { innerWidth: number; innerHeight: number; visual?: { height: number; offsetTop: number; scale: number } | null }
export type UsableViewport = { height: number; top: number; shrink: number }

// A layout viewport this much shorter than its tallest at the same width means
// the browser resized the page for the keyboard (interactive-widget=resizes-content).
const LAYOUT_RESIZE = 0.15

/**
 * The height the terminal can use. Normally the visual viewport (iOS, and
 * Android when the keyboard overlays the page). When the browser resized the
 * layout viewport itself, innerHeight is the visible page; a visual viewport
 * that reports less (one browser subtracts a bottom toolbar it has already
 * hidden) would otherwise leave a blank band above the keyboard.
 */
export class ViewportTracker {
  private width = -1
  private tallestInner = 0
  private tallestUsable = 0
  read(reading: ViewportReading): UsableViewport {
    if (reading.innerWidth !== this.width) { this.width = reading.innerWidth; this.tallestInner = 0; this.tallestUsable = 0 }
    this.tallestInner = Math.max(this.tallestInner, reading.innerHeight)
    const layoutResized = this.tallestInner - reading.innerHeight > this.tallestInner * LAYOUT_RESIZE
    const visual = reading.visual
    const usable = !visual || layoutResized ? { height: reading.innerHeight, top: 0 } : { height: visual.height, top: visual.offsetTop }
    this.tallestUsable = Math.max(this.tallestUsable, usable.height)
    return { ...usable, shrink: this.tallestUsable ? 1 - usable.height / this.tallestUsable : 0 }
  }
}

/**
 * The height, in CSS pixels, a page that fills the window should take instead, or null to leave it filling the window.
 * A browser whose keyboard overlays the page (Android Chrome's default, and iOS) keeps the window's height and only
 * shrinks the visual viewport, so a page sized to the window ends under the keyboard. Pinch zoom shrinks the visual
 * viewport as well and is left alone.
 */
export function fittedHeight(usable: UsableViewport, reading: ViewportReading): number | null {
  const visual = reading.visual
  if (!visual || visual.scale > 1.05) return null
  return reading.innerHeight - usable.height > 1 ? Math.round(usable.height) : null
}

/** An on-screen keyboard is open over the terminal: a narrow touch screen lost a quarter of its height while typing in the terminal, without zooming. */
export function keyboardLikelyOpen(shrink: number, context: { coarse: boolean; narrow: boolean; editing: boolean; scale: number }): boolean {
  return context.coarse && context.narrow && context.editing && context.scale <= 1.05 && shrink >= 0.25
}

/** Which ends of a sideways-scrolling row hide controls. */
export function overflowEdges(scrollLeft: number, scrollWidth: number, clientWidth: number): { start: boolean; end: boolean } {
  return { start: scrollLeft > 1, end: scrollLeft + clientWidth < scrollWidth - 1 }
}

/** The current browser viewport, read for ViewportTracker. */
export function browserViewport(): ViewportReading {
  const visual = window.visualViewport
  return { innerWidth, innerHeight, visual: visual ? { height: visual.height, offsetTop: visual.offsetTop, scale: visual.scale } : null }
}
/**
 * Asks Android browsers to resize the page for the keyboard while a full-height screen is mounted; other pages keep the
 * default. Returns what restores the previous value. Without it one Android browser's visual viewport still subtracts a
 * bottom toolbar it hides while typing, which leaves a blank band about 90 px tall above the keyboard.
 */
export function resizeForKeyboard(): () => void {
  const meta = document.querySelector<HTMLMetaElement>('meta[name="viewport"]'), content = meta?.getAttribute('content') ?? null
  if (meta && content !== null && !/interactive-widget/.test(content)) meta.setAttribute('content', `${content}, interactive-widget=resizes-content`)
  return () => { if (meta && content !== null) meta.setAttribute('content', content) }
}
// One tracker per page, so the workspace and a maximised pane agree on the tallest height seen.
export const pageViewport = new ViewportTracker()

// Phone rules apply to a narrow window, or to a short touch screen held sideways.
// Orientation keeps a portrait phone whose page shrank for the keyboard out of the landscape layout.
export const LANDSCAPE_PHONE = '(max-height:500px) and (pointer:coarse) and (orientation:landscape)'
export const PHONE_SCREEN = `(max-width:650px), ${LANDSCAPE_PHONE}`
/** A touch tablet: its on-screen keyboard takes as much of the screen as a phone's, so typing in a session gets the same room back. */
export const TOUCH_TABLET = '(pointer:coarse) and (max-width:1366px)'
export const PHONE_TOUCH = `(max-width:650px) and (pointer:coarse), ${LANDSCAPE_PHONE}`

/**
 * The fields whose on-screen keyboard makes the phone chrome step aside: the Jump search, the launch bar's prompt and the
 * session screen's terminal (`session`).
 */
export type ChromeFocus = 'search' | 'launch' | 'session'
/**
 * Whether the phone's site chrome (the top bar and the bottom tab bar) steps aside: only while one of those fields has
 * focus and the keyboard is open (keyboardLikelyOpen, the terminal's usable-height rule), so the field and what it shows
 * keep the room above the keyboard. A keyboard opened by any other field leaves the chrome where it is.
 */
export function keyboardChrome(focus: ChromeFocus | null, open: boolean): boolean {
  return focus !== null && open
}

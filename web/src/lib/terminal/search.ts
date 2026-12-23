// Looking for text, or for a pattern, in a terminal's screen and in its earlier output.
import type { IDecoration, Terminal } from '@xterm/xterm'
import { rowText } from './linkify'
import type { searchDecorations } from './themes'

/** The most places marked at once, as on the terminal's own search. */
export const MOST = 1000

export function patternError(query: string, pattern: boolean): string {
  if (pattern) try { new RegExp(query) } catch { return 'That pattern is not valid.' }
  return ''
}

/** Where the query is in one line. A match of nothing (`a*`, `^`) is left out.
 *  shortcut: a pattern that backtracks without end, such as (a+)+$, holds the page; look in a worker if anyone meets it. */
export function matches(line: string, query: string, pattern: boolean): { at: number; length: number }[] {
  if (!query || patternError(query, pattern)) return []
  const found = line.matchAll(new RegExp(pattern ? query : query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'gi'))
  return [...found].filter(m => m[0]).map(m => ({ at: m.index, length: m[0].length }))
}

/** The whole text in pieces, those that match marked. A pattern is read a line at a time. */
export function segments(text: string, query: string, pattern: boolean): { text: string; hit: boolean }[] {
  const out: { text: string; hit: boolean }[] = []
  let done = 0, start = 0, hits = 0
  for (const line of text.split('\n')) {
    for (const { at, length } of matches(line.replace(/\r$/, ''), query, pattern)) {
      if (hits++ === MOST) return [...out, { text: text.slice(done), hit: false }]
      if (start + at > done) out.push({ text: text.slice(done, start + at), hit: false })
      done = start + at + length
      out.push({ text: text.slice(start + at, done), hit: true })
    }
    start += line.length + 1
  }
  if (done < text.length) out.push({ text: text.slice(done), hit: false })
  return out
}

/** Looks for a pattern in an open terminal. Its own search starts again one character on from each match, so it counts
 *  `\d+` once for every digit; plain text stays with it. */
export class PatternFinder {
  private hits: { start: number; end: number }[] = []
  private marks: IDecoration[] = []
  private index = -1
  constructor(private term: Terminal, private colours: () => ReturnType<typeof searchDecorations>) {}

  /** Marks every match, and selects the first, the next or the one before. With no `step` the selection stays. */
  find(query: string, step?: 'first' | 'next' | 'previous'): { resultIndex: number; resultCount: number } {
    this.clear()
    const { term } = this, { buffer: { active }, cols } = term
    for (let y = 0; y < active.length;) {
      let text = ''
      const cells: number[] = []
      do { const row = rowText(active.getLine(y)!, cols); text += row.text; for (const x of row.at) cells.push(y * cols + x) } while (active.getLine(++y)?.isWrapped)
      for (const { at, length } of matches(text.trimEnd(), query, true)) this.hits.push({ start: cells[at], end: cells[at + length] ?? y * cols })
    }
    this.hits.length = Math.min(this.hits.length, MOST)
    const count = this.hits.length, colours = this.colours()
    this.index = !count ? -1 : step === 'next' ? (this.index + 1) % count : step === 'previous' ? (this.index - 1 + count) % count : step === 'first' ? 0 : Math.min(this.index, count - 1)
    // The one looked at is drawn over the selection, or the selection's plain colour would make it the faintest of them.
    this.hits.forEach(({ start, end }, n) => {
      const look = n === this.index ? { backgroundColor: colours.activeMatchBackground, layer: 'top' as const, overviewRulerOptions: { color: colours.activeMatchColorOverviewRuler } }
        : { backgroundColor: colours.matchBackground, overviewRulerOptions: { color: colours.matchOverviewRuler } }
      for (let from = start, to; from < end; from = to) {
        const row = Math.floor(from / cols)
        to = Math.min(end, (row + 1) * cols)
        const mark = term.registerDecoration({ marker: term.registerMarker(row - active.baseY - active.cursorY), x: from % cols, width: to - from, ...look })
        if (mark) this.marks.push(mark)
      }
    })
    const hit = step && this.hits[this.index]
    if (hit) {
      const row = Math.floor(hit.start / cols)
      term.select(hit.start % cols, row, hit.end - hit.start)
      if (row < active.viewportY || row >= active.viewportY + term.rows) term.scrollToLine(Math.max(0, row - (term.rows >> 1)))
    } else if (step) term.clearSelection()
    return { resultIndex: this.index, resultCount: count }
  }
  clear(): void {
    for (const mark of this.marks) { mark.marker.dispose(); mark.dispose() }
    this.marks = []
    this.hits = []
  }
}

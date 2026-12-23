// Web addresses printed in a terminal. The text is whatever a program wrote, so only http and https with a host count,
// and an address is never offered cut short.
import type { IBufferLine } from '@xterm/xterm'

type Place = { row: number; col: number }
export type FoundLink = { url: string; from: Place; to: Place }

// Letters and digits of any script and the marks an address may hold; not quotes, angle brackets or box drawing.
const MARK = String.raw`[\p{L}\p{N}\-._~:/?#[\]@!$&()*+,;=%]`
const ADDRESS = new RegExp(String.raw`(?<![\p{L}\p{N}])https?:\/\/${MARK}+`, 'giu'), GOES_ON = new RegExp(`^${MARK}`, 'u')

/** Without the full stop, comma or bracket that belongs to the sentence round it. A bracket opened inside is its own. */
function trimmed(url: string): string {
  for (;;) {
    const last = url.at(-1)!, opener = { ')': '(', ']': '[' }[last]
    if (!/[.,;:!?*]/.test(last) && !(opener && url.split(last).length > url.split(opener).length)) return url
    url = url.slice(0, -1)
  }
}
function valid(url: string): boolean {
  try { return !!new URL(url).hostname.replaceAll('.', '') } catch { return false }
}

/** A row's text, and the column each character of it stands in: a character two cells wide is there once. */
export function rowText(line: IBufferLine, width: number): { text: string; at: number[] } {
  let text = ''
  const at: number[] = []
  for (let x = 0; x < width; x++) {
    const cell = line.getCell(x)
    if (!cell?.getWidth()) continue
    const chars = cell.getChars() || ' '
    text += chars
    for (let n = 0; n < chars.length; n++) at.push(x)
  }
  return { text, at }
}

/** The links that touch row `y`; `col` counts characters. `wrapped` says a row goes on from the one above. A link over
 *  more than two rows is left out. */
export function linksIn(rows: readonly { text: string; wrapped: boolean }[], y: number): FoundLink[] {
  let first = y, last = y
  while (first > 0 && rows[first].wrapped) first--
  while (rows[last + 1]?.wrapped) last++
  const line = rows.slice(first, last + 1)
  // A program that breaks its own lines marks nothing: an address that ends at the edge with more under it may be cut short.
  const more = GOES_ON.test(rows[last + 1]?.text ?? '')
  const place = (at: number): Place => { let row = 0; while (at >= line[row].text.length) at -= line[row++].text.length; return { row: first + row, col: at } }
  const text = line.map(r => r.text).join('')
  return [...text.matchAll(ADDRESS)].flatMap(m => {
    const url = trimmed(m[0])
    if (!valid(url) || more && m.index + m[0].length === text.length) return []
    const from = place(m.index), to = place(m.index + url.length - 1)
    return from.row <= y && y <= to.row && to.row - from.row < 2 ? [{ url, from, to }] : []
  })
}

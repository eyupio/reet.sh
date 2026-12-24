
const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR
const WEEK = 7 * DAY
const MONTH = 30 * DAY
const YEAR = 365 * DAY

function unit(ms: number): { n: number; unit: string } {
  if (ms < HOUR) return { n: Math.floor(ms / MINUTE), unit: 'minute' }
  if (ms < DAY) return { n: Math.floor(ms / HOUR), unit: 'hour' }
  if (ms < 2 * WEEK) return { n: Math.floor(ms / DAY), unit: 'day' }
  if (ms < 2 * MONTH) return { n: Math.floor(ms / WEEK), unit: 'week' }
  if (ms < YEAR) return { n: Math.floor(ms / MONTH), unit: 'month' }
  return { n: Math.floor(ms / YEAR), unit: 'year' }
}

export function elapsed(ts: number): string {
  const ms = Math.max(0, Date.now() - ts)
  if (ms < MINUTE) return 'just now'
  const { n, unit: name } = unit(ms)
  return `${n} ${name}${n === 1 ? '' : 's'}`
}



// The person's own date order (Personal settings), and the device's when they chose none. "Year, month, day" is written
// in figures (see `figures`), and in English words where there is no year: no locale gives both.
const orderOf = (dateFormat: string) => dateFormat === 'dmy' ? 'en-GB' : dateFormat === 'mdy' || dateFormat === 'ymd' ? 'en-US' : undefined

/** "2026-11-03 14:05" in the zone, or in the device's when the zone is unknown. */
function figures(at: Date, timeZone: string): string {
  const options: Intl.DateTimeFormatOptions = { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }
  let parts: Intl.DateTimeFormatPart[]
  try { parts = new Intl.DateTimeFormat('en-GB', { ...options, timeZone: timeZone || undefined }).formatToParts(at) } catch { parts = new Intl.DateTimeFormat('en-GB', options).formatToParts(at) }
  const part = (type: string) => parts.find(p => p.type === type)?.value
  return `${part('year')}-${part('month')}-${part('day')} ${part('hour')}:${part('minute')}`
}

/** One absolute timestamp for a title: the person's date order and time zone, without seconds. */
export function formatWhen(ts: number, timeZone = '', dateFormat = 'locale'): string {
  if (!ts) return ''
  // An impossible date falls through, and reads as it does in the other orders.
  if (dateFormat === 'ymd' && !Number.isNaN(new Date(ts).getTime())) return figures(new Date(ts), timeZone)
  const options: Intl.DateTimeFormatOptions = { dateStyle: 'medium', timeStyle: 'short' }
  if (timeZone) options.timeZone = timeZone
  try {
    return new Date(ts).toLocaleString(orderOf(dateFormat), options)
  } catch {
    return new Date(ts).toLocaleString()
  }
}

/** A day in the same order: "18 Nov", or "18 Nov 2026" with `year`; `long` is a heading's "Wednesday 18 November".
 *  A date the controller has already put in a zone ("2026-11-18") goes with the zone 'UTC'. */
export function dayLabel(day: number | string, timeZone = '', dateFormat = 'locale', year = false, long = false): string {
  const at = new Date(day)
  if (Number.isNaN(at.getTime())) return String(day)
  if (dateFormat === 'ymd' && year) {
    const date = figures(at, timeZone).slice(0, 10)
    if (!long) return date
    const weekday: Intl.DateTimeFormatOptions = { weekday: 'long' }
    try { return `${at.toLocaleDateString('en-US', { ...weekday, timeZone: timeZone || undefined })} ${date}` } catch { return `${at.toLocaleDateString('en-US', weekday)} ${date}` }
  }
  const month = long ? 'long' : 'short'
  const options: Intl.DateTimeFormatOptions = { day: 'numeric', month, ...(month === 'long' ? { weekday: 'long' } : {}), ...(year ? { year: 'numeric' } : {}) }
  try { return at.toLocaleDateString(orderOf(dateFormat), { ...options, timeZone: timeZone || undefined }) } catch { return at.toLocaleDateString(orderOf(dateFormat), options) }
}

/** How long ago, in words: 5 min ago, 2 hr ago, 3 days ago. `short` is the home page's form: 2 h ago, 3 d ago. */
export function agoLabel(at: number, now = Date.now(), short = false): string {
  if (!at) return 'never'
  const ms = Math.max(0, now - at)
  if (ms < MINUTE) return 'just now'
  if (ms < HOUR) return `${Math.floor(ms / MINUTE)} min ago`
  if (ms < DAY) return `${Math.floor(ms / HOUR)} ${short ? 'h' : 'hr'} ago`
  const days = Math.floor(ms / DAY)
  return short ? `${days} d ago` : `${days} ${days === 1 ? 'day' : 'days'} ago`
}

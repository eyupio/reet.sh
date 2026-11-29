// The opencode store's usage, as the controller reads it. opencode stores one
// cost and five token buckets per assistant message; this page adds them up per
// UTC day and per provider/model. Pure on purpose: the unit test loads it alone.

export type OpencodeTokens = { input: number; output: number; reasoning: number; cacheRead: number; cacheWrite: number }
export type OpencodeDay = { date: string; tokens: OpencodeTokens; cost: number; messages: number }
export type OpencodeModel = { provider: string; model: string; tokens: OpencodeTokens; cost: number; messages: number }
export type OpencodeUsage = {
  directory: string
  from: number
  to: number
  days: OpencodeDay[]
  models: OpencodeModel[]
  tokens: OpencodeTokens
  cost: number
  messages: number
  skipped: number
}

const zero = (n: unknown) => typeof n === 'number' && Number.isFinite(n) && n > 0 ? n : 0

/** Every bucket added up, as opencode's own message total does. */
export function tokenTotal(tokens: OpencodeTokens | null | undefined): number {
  return zero(tokens?.input) + zero(tokens?.output) + zero(tokens?.reasoning) + zero(tokens?.cacheRead) + zero(tokens?.cacheWrite)
}

export function compactTokens(n: number): string {
  return n >= 999_500 ? `${(n / 1_000_000).toFixed(n >= 10_000_000 ? 0 : 1)}M` : n >= 10_000 ? `${Math.round(n / 1000)}k` : n.toLocaleString('en-GB')
}

/** A stored cost, with enough decimals for small per-message figures. */
export function money(n: number): string {
  return `$${(Number.isFinite(n) && n > 0 ? n : 0).toLocaleString('en-GB', { minimumFractionDigits: 2, maximumFractionDigits: 6 })}`
}

/** A YYYY-MM-DD day as "27 Nov 2026". */
export function dayLabel(date: string): string {
  const [y, m, d] = date.split('-').map(Number)
  if (!y || !m || !d) return date
  return new Date(Date.UTC(y, m - 1, d)).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })
}

/** The range the counted messages cover, in words; '' when nothing was counted. */
export function rangeLabel(from: number, to: number): string {
  if (!from || !to) return ''
  const first = dayLabel(new Date(from).toISOString().slice(0, 10))
  const last = dayLabel(new Date(to).toISOString().slice(0, 10))
  return first === last ? first : `${first} to ${last}`
}

/** The heading line under the section title. */
export function summaryLine(usage: OpencodeUsage): string {
  if (!usage.messages) return ''
  const days = usage.days.length === 1 ? 'one day' : `${usage.days.length} days`
  return `${compactTokens(tokenTotal(usage.tokens))} ${tokenTotal(usage.tokens) === 1 ? 'token' : 'tokens'} · ${money(usage.cost)} across ${days}, ${rangeLabel(usage.from, usage.to)}`
}

/** The provider and model as one label, naming an unknown model plainly. */
export function modelName(entry: OpencodeModel): string {
  if (entry.provider === 'unknown' && entry.model === 'unknown') return 'Unknown model'
  return `${entry.provider} · ${entry.model}`
}

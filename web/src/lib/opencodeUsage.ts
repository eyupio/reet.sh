// The opencode store's usage, as the controller reads it. opencode stores one
// cost and five token buckets per assistant message; this page adds them up per
// UTC day and per provider/model. Pure on purpose: its one import is pure too.
import { dayLabel } from './time'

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

/** The range the counted messages cover, in words; '' when nothing was counted. */
export function rangeLabel(from: number, to: number, timeZone = 'UTC', dateFormat?: string): string {
  if (!from || !to) return ''
  const first = dayLabel(from, timeZone, dateFormat, true), last = dayLabel(to, timeZone, dateFormat, true)
  return first === last ? first : `${first} to ${last}`
}

/** The heading line under the section title. */
export function summaryLine(usage: OpencodeUsage, timeZone?: string, dateFormat?: string): string {
  if (!usage.messages) return ''
  const days = usage.days.length === 1 ? 'one day' : `${usage.days.length} days`
  return `${compactTokens(tokenTotal(usage.tokens))} ${tokenTotal(usage.tokens) === 1 ? 'token' : 'tokens'} · ${money(usage.cost)} across ${days}, ${rangeLabel(usage.from, usage.to, timeZone, dateFormat)}`
}

/** The provider and model as one label, naming an unknown model plainly. */
export function modelName(entry: OpencodeModel): string {
  if (entry.provider === 'unknown' && entry.model === 'unknown') return 'Unknown model'
  return `${entry.provider} · ${entry.model}`
}

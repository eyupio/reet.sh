// Ollama Cloud usage: which provider range a Usage-page period asks for, what a
// server answer is allowed to carry, and the words for its figures. Pure on
// purpose, so the unit test loads this file with the one module it borrows from.
import { compactTokens } from './gafferOutcome'

export type OllamaCloudState = 'ok' | 'no_key' | 'unauthorised' | 'rate_limited' | 'unavailable'
export type OllamaCloudRange = '24h' | '7d' | '30d'
export type OllamaCloudTotals = { requestCount: number; usageUsd?: number; inputTokens?: number; cachedInputTokens?: number; outputTokens?: number }
export type OllamaCloudAnswer = {
  state: OllamaCloudState; range: OllamaCloudRange; checkedAt: number; sentence: string
  /** Only for `ok`: the provider's own UTC window. */ from?: string; until?: string; totals?: OllamaCloudTotals
  /** Only for `rate_limited`, in seconds, when the provider said a positive integer. */ retryAfter?: number
}

const STATES: OllamaCloudState[] = ['ok', 'no_key', 'unauthorised', 'rate_limited', 'unavailable']
const RANGES: OllamaCloudRange[] = ['24h', '7d', '30d']
const UNAVAILABLE_SENTENCE = 'Ollama Cloud usage could not be read just now; reet shows no figures rather than guessing.'

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null && !Array.isArray(value)
const isCount = (value: unknown): value is number => typeof value === 'number' && Number.isInteger(value) && value >= 0
const isAmount = (value: unknown): value is number => typeof value === 'number' && Number.isFinite(value) && value >= 0

/** The provider range a Usage-page period asks for; an unknown period asks for the day, as the page's own default does. */
export function rangeForPeriod(period: string): OllamaCloudRange {
  if (period === 'week') return '7d'
  // 30 days is the most the provider reports, so 90 days asks for that.
  if (period === 'month' || period === 'quarter') return '30d'
  return '24h'
}

/** Reads a server answer strictly. Anything malformed or outside the contract is null, and the caller says unavailable. */
export function readAnswer(raw: unknown): OllamaCloudAnswer | null {
  if (!isRecord(raw)) return null
  const state = raw.state as OllamaCloudState
  if (!STATES.includes(state)) return null
  if (!RANGES.includes(raw.range as OllamaCloudRange)) return null
  if (typeof raw.checkedAt !== 'number' || !Number.isFinite(raw.checkedAt)) return null
  if (typeof raw.sentence !== 'string' || !raw.sentence.trim()) return null
  const answer: OllamaCloudAnswer = { state, range: raw.range as OllamaCloudRange, checkedAt: raw.checkedAt, sentence: raw.sentence }
  if (state === 'ok') {
    if (typeof raw.from !== 'string' || Number.isNaN(Date.parse(raw.from)) || typeof raw.until !== 'string' || Number.isNaN(Date.parse(raw.until))) return null
    if (!isRecord(raw.totals) || !isCount(raw.totals.requestCount)) return null
    const totals: OllamaCloudTotals = { requestCount: raw.totals.requestCount }
    for (const key of ['usageUsd', 'inputTokens', 'cachedInputTokens', 'outputTokens'] as const) {
      const value = raw.totals[key]
      if (value === undefined) continue
      if (!isAmount(value)) return null
      totals[key] = value
    }
    answer.from = raw.from
    answer.until = raw.until
    answer.totals = totals
  }
  if (state === 'rate_limited' && raw.retryAfter !== undefined) {
    if (!isCount(raw.retryAfter) || raw.retryAfter <= 0) return null
    answer.retryAfter = raw.retryAfter
  }
  return answer
}

/** The local unavailable answer for a failed or malformed read; never a fabricated figure. */
export function localUnavailable(range: OllamaCloudRange, checkedAt = Date.now()): OllamaCloudAnswer {
  return { state: 'unavailable', range, checkedAt, sentence: UNAVAILABLE_SENTENCE }
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const two = (n: number) => String(n).padStart(2, '0')

/** The provider's own window in UTC, from the answer's from/until; '' when there is no readable window. */
export function windowLabel(answer: OllamaCloudAnswer): string {
  if (!answer.from || !answer.until) return ''
  const stamp = (iso: string) => {
    const at = new Date(iso)
    if (Number.isNaN(at.getTime())) return ''
    return `${at.getUTCDate()} ${MONTHS[at.getUTCMonth()]} ${two(at.getUTCHours())}:${two(at.getUTCMinutes())}`
  }
  const from = stamp(answer.from), until = stamp(answer.until)
  return from && until ? `${from}–${until} UTC` : ''
}

/** A spend in US dollars: two decimals from one dollar up, two to four below it. */
export function spendText(usd: number): string {
  if (usd >= 1) return `US$${usd.toFixed(2)}`
  const [whole, fraction = ''] = usd.toFixed(4).replace(/0+$/, '').replace(/\.$/, '').split('.')
  return `US$${whole}.${fraction.padEnd(2, '0')}`
}

/** Token counts as the rest of the Usage page writes them. */
export const tokenText = compactTokens

/** How long the provider asked reet to wait, in words. */
export function retryText(seconds: number): string {
  if (seconds < 60) return `Try again in ${seconds} ${seconds === 1 ? 'second' : 'seconds'}.`
  const minutes = Math.ceil(seconds / 60)
  return `Try again in ${minutes} ${minutes === 1 ? 'minute' : 'minutes'}.`
}

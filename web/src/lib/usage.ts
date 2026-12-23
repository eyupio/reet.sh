// The Usage page's words and numbers: which range a period covers in the person's time zone, the totals in words, what
// each agent used, and, for an agent with no plan figures, the one sentence that says why. Pure on purpose: the unit test
// loads this file with the modules it borrows from.
import { compactTokens } from './gafferOutcome'
import { limitLines, planEntries, readAgo, type AccountLimit, type AgentAccount, type MachineAccounts, type PlanEntry } from './agentAccounts'
import { modelLabel } from './models'

export type UsagePeriod = 'today' | 'week' | 'month' | 'quarter'
export type UsageRange = { from: number; to: number; tz: string }
/** The section each `?view=` names: the page was three views once, and those addresses are still about. */
export const VIEW_SECTIONS: Record<string, string> = { activity: 'usage-where', plans: 'usage-plans', sources: 'usage-sources' }

export const PERIODS: { id: UsagePeriod; label: string; days: number }[] = [
  { id: 'today', label: 'Today', days: 1 }, { id: 'week', label: '7 days', days: 7 }, { id: 'month', label: '30 days', days: 30 },
  // As long as the controller keeps reports.
  { id: 'quarter', label: '90 days', days: 90 },
]

/** What reet can count for an agent: "chat" reports tokens in a chat; "terminal_only" has no chat here; "retired" is an
 *  agent reet no longer starts whose earlier figures still count. The controller decides, from its own catalogue. */
export type UsageAgent = { tool: string; name: string; reports: 'chat' | 'terminal_only' | 'retired'; input: number; output: number; cached: number; /** Reasoning tokens the agent reported, apart from its output; absent when none did. */ thought?: number; /** What agents reported spending, one entry per currency (millionths); absent when none reported a cost. */ costs?: UsageCost[]; sessions: number; factoryStages: number; firstAt?: number }
export type UsageCost = { currency: string; micros: number }
export type UsageGaffer = { provider: string; model: string; input: number; output: number; replies: number }
export type UsageDay = { date: string; input: number; output: number; reports: number }
export type UsageSession = { id: string; title: string; tool: string; model: string; agentId: string; host: string; projectId: string | null; structured: boolean; state: string; archived: boolean; factory: boolean; input: number; output: number; cached: number; lastAt: number; contextUsed: number; contextSize: number }
export type UsageGroupBy = 'agent' | 'model' | 'machine' | 'project'
export const GROUPINGS: { id: UsageGroupBy; label: string }[] = [
  { id: 'agent', label: 'Agent' }, { id: 'model', label: 'Model' }, { id: 'machine', label: 'Machine' }, { id: 'project', label: 'Project' },
]
/** What the reports in the range add up to under one model, machine or project (`key` is empty for none). */
export type UsageGroup = { key: string; name: string; input: number; output: number; cached: number; thought?: number; costs?: UsageCost[]; turns: number }
export type UsageAnswer = { from: number; by?: UsageGroupBy; groups?: UsageGroup[]; to: number; since: number; /** Each session that reported in the range, once (a session whose agent changed is under each agent in `agents`). */ sessionCount?: number; agents: UsageAgent[]; gaffer: UsageGaffer[]; sessions: UsageSession[]; days?: UsageDay[]; more: boolean }

/** One machine as the page knows it: whether it reads sign-ins, whether terminal access is off, and its last answer. */
export type MachinePlanRead = { agentId?: string; host: string; reads: boolean; terminalOff: boolean; answer: MachineAccounts | null; error?: boolean }

export const tokens = compactTokens
const plural = (n: number, one: string, many = `${one}s`) => `${n.toLocaleString('en-GB')} ${n === 1 ? one : many}`

// The offset of a time zone from UTC at an instant, in milliseconds. An unknown zone is the browser's own.
function zoneParts(at: number, timeZone: string): { y: number; m: number; d: number; h: number; min: number; s: number } {
  const options: Intl.DateTimeFormatOptions = { year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric', hourCycle: 'h23' }
  let format: Intl.DateTimeFormat
  try { format = new Intl.DateTimeFormat('en-US', { ...options, timeZone: timeZone || undefined }) } catch { format = new Intl.DateTimeFormat('en-US', options) }
  const part = (type: string) => Number(format.formatToParts(new Date(at)).find(p => p.type === type)?.value ?? 0)
  return { y: part('year'), m: part('month'), d: part('day'), h: part('hour') % 24, min: part('minute'), s: part('second') }
}
function zoneOffset(at: number, timeZone: string): number {
  const p = zoneParts(at, timeZone)
  return Date.UTC(p.y, p.m - 1, p.d, p.h, p.min, p.s) - Math.floor(at / 1000) * 1000
}
/** The instant a local date's midnight falls on in the zone. A midnight the clocks skip is the first moment after it. */
function localMidnight(y: number, m: number, d: number, timeZone: string): number {
  const wall = Date.UTC(y, m - 1, d)
  let at = wall - zoneOffset(wall, timeZone)
  // Once more with the offset at the guess, which differs from the one at the wall time across a change of clocks.
  at = wall - zoneOffset(at, timeZone)
  const back = zoneParts(at, timeZone)
  if (back.d !== new Date(wall).getUTCDate()) at += 60 * 60_000
  return at
}

/** The range a period covers: from local midnight `days - 1` days before today to the next local midnight. */
export function periodRange(period: string, timeZone: string, now: number): { from: number; to: number } {
  const days = PERIODS.find(p => p.id === period)?.days ?? 1
  const today = zoneParts(now, timeZone)
  const start = new Date(Date.UTC(today.y, today.m - 1, today.d - (days - 1)))
  const next = new Date(Date.UTC(today.y, today.m - 1, today.d + 1))
  return {
    from: localMidnight(start.getUTCFullYear(), start.getUTCMonth() + 1, start.getUTCDate(), timeZone),
    to: localMidnight(next.getUTCFullYear(), next.getUTCMonth() + 1, next.getUTCDate(), timeZone),
  }
}

/** The period of the same length before this one, up to this moment that many days ago, so a part day is compared with a
 *  part day. It ends where this one starts at the latest: just before midnight in a week the clocks went back, that many
 *  days ago is already inside this one. Only 7 and 30 days have one: today is not compared, and reet keeps nothing before
 *  90 days. */
export function periodBefore(period: UsagePeriod, timeZone: string, now: number): { from: number; to: number } | null {
  if (period !== 'week' && period !== 'month') return null
  const start = periodRange(period, timeZone, now).from
  // The first date of the period that ends the day before this one starts.
  const { from } = periodRange(period, timeZone, start - 1)
  return { from, to: Math.min(start, now - PERIODS.find(p => p.id === period)!.days * 24 * 60 * 60_000) }
}

export function sourceRangeQuery(range?: UsageRange): string {
  if (!range) return ''
  return `?${new URLSearchParams({ from: String(range.from), to: String(range.to), tz: range.tz })}`
}

/** A day in the person's own order and zone, short: "18 Nov". */
export function dayLabel(at: number, timeZone: string, dateFormat = 'locale', year = false): string {
  const locale = dateFormat === 'mdy' ? 'en-US' : dateFormat === 'ymd' ? 'sv-SE' : 'en-GB'
  const options: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short', ...(year ? { year: 'numeric' } : {}) }
  try { return new Date(at).toLocaleDateString(locale, { ...options, timeZone: timeZone || undefined }) } catch { return new Date(at).toLocaleDateString(locale, options) }
}
/** The same for a day the controller has already put in the person's zone ("2026-11-27"). */
export const dateLabel = (date: string, dateFormat = 'locale', year = false) => dayLabel(Date.parse(date), 'UTC', dateFormat, year)

const spent = (a: { input: number; output: number }) => (a.input || 0) + (a.output || 0)

/** An amount an agent reported, in the currency it reported it in. The figures are millionths, so a cost under a penny keeps its
 *  digits; only this display goes through a float, and amounts of two currencies are never added. */
export function costText(cost: UsageCost): string {
  const amount = cost.micros / 1_000_000
  try { return new Intl.NumberFormat('en-GB', { style: 'currency', currency: cost.currency, minimumFractionDigits: 2, maximumFractionDigits: amount > 0 && amount < 0.01 ? 6 : 2 }).format(amount) } catch { return `${amount.toFixed(2)} ${cost.currency}` }
}
const costList = (costs: UsageCost[]) => new Intl.ListFormat('en-GB', { style: 'long', type: 'conjunction' }).format(costs.map(costText))
/** "Cost US$1.25 and £0.50 as reported by the agent": each currency on its own, and nothing at all when no agent reported one. */
function costLine(costs?: UsageCost[]): string {
  return costs?.length ? `Cost ${costList(costs)} as reported by the agent` : ''
}
/** The figures of one row after its tokens: Reasoning where the agent reported it, and the cost where it reported one. */
const tokenDetail = (row: { input: number; output: number; cached: number; thought?: number }) =>
  [`Input ${tokens(row.input || 0)}`, `Output ${tokens(row.output || 0)}`, ...(row.thought ? [`Reasoning ${tokens(row.thought)}`] : []), ...(row.cached ? [`Cached (read and written) ${tokens(row.cached)}`] : [])].join(' · ')
const stages = (count: number) => count ? plural(count, 'Factory stage') : ''

/** How the period's tokens compare with the period before's. '' when there is nothing fair to compare with: no earlier
 *  read, reet not yet recording when it began, or no tokens then to take a percentage of. */
export function changeWords(now: UsageAnswer, before: UsageAnswer | null, period: UsagePeriod): string {
  if (!before || (period !== 'week' && period !== 'month') || !before.since || before.since > before.from) return ''
  const total = (answer: UsageAnswer) => answer.agents.reduce((sum, a) => sum + spent(a), 0)
  const then = total(before)
  if (!then) return ''
  const change = total(now) - then, percent = Math.round(Math.abs(change) / then * 100)
  const earlier = `the ${PERIODS.find(p => p.id === period)!.label} before`
  return percent ? `${change > 0 ? 'up' : 'down'} ${percent}% on ${earlier}` : `the same as ${earlier}`
}

/** The period as figures. The sessions are the controller's own count: adding up the agents' would count a session whose
 *  agent changed once for each. Reasoning adds up; a cost adds up within its own currency only. */
export function totalsOf(answer: UsageAnswer): { tokens: number; sessions: number; thought: number; cost: string } {
  const priced = new Map<string, number>()
  for (const agent of answer.agents) for (const cost of agent.costs ?? []) priced.set(cost.currency, (priced.get(cost.currency) ?? 0) + cost.micros)
  return {
    tokens: answer.agents.reduce((sum, a) => sum + spent(a), 0),
    sessions: typeof answer.sessionCount === 'number' ? answer.sessionCount : answer.agents.reduce((sum, a) => sum + (a.sessions || 0), 0),
    thought: answer.agents.reduce((sum, a) => sum + (a.thought || 0), 0),
    cost: costList([...priced].sort(([a], [b]) => a < b ? -1 : 1).map(([currency, micros]) => ({ currency, micros }))),
  }
}

/** The period in one sentence, with since when reet has counted when the period starts before. */
export function totalsLine(answer: UsageAnswer, timeZone: string, dateFormat = 'locale'): string {
  if (!answer.since) return 'Nothing has been counted yet. reet counts what your agents report from now on.'
  const { tokens: total, sessions, thought, cost } = totalsOf(answer)
  const since = answer.since > answer.from ? ` · counted since ${dayLabel(answer.since, timeZone, dateFormat)}` : ''
  if (!total && !sessions) return `No tokens reported in this period${since}`
  return `${tokens(total)} ${total === 1 ? 'token' : 'tokens'} across ${plural(sessions, 'session')}${thought ? ` · Reasoning ${tokens(thought)}` : ''}${cost ? ` · Cost ${cost} as reported by the agent` : ''}${since}`
}

/** What one agent used in the period: the figure itself (the most prominent thing for an agent with no plan to read),
 *  the sessions behind it, and a quieter detail; or, with no figure, the sentence that says why. An agent reet no
 *  longer starts also has a note saying why it is still listed. */
export function agentTokens(agent: UsageAgent): { figure: string; line: string; detail: string; cost?: string; note?: string } {
  if (agent.reports === 'terminal_only') return { figure: '', line: `${agent.name} runs only in a terminal here, which reports no token counts.`, detail: '' }
  const total = spent(agent)
  if (!total && !agent.cached && !agent.thought && !agent.costs?.length && !agent.sessions) return { figure: '', line: 'No tokens reported in this period.', detail: '' }
  const factory = agent.factoryStages ? ` · ${stages(agent.factoryStages)}` : ''
  const detail = tokenDetail(agent)
  const cost = costLine(agent.costs)
  const used = { figure: `${tokens(total)} ${total === 1 ? 'token' : 'tokens'}`, line: `${plural(agent.sessions, 'session')}${factory}`, detail, ...(cost ? { cost } : {}) }
  return agent.reports === 'retired' ? { ...used, note: `reet no longer starts ${agent.name}. These figures are from sessions it ran before.` } : used
}

export type UsageRow = { key: string; name: string; tokens: number; share: number; count: number; detail: string; cost: string; micros: number | null }

/** Where the period's tokens went, the largest first. By agent, only those with something to show: one that runs only in
 *  a terminal, or used nothing, has no row. `micros` is what cost sorts by: null for a row with no cost, and for every
 *  row when more than one currency was reported, since amounts of two can't be put in order.
 *  [] also means "not read yet": with models, machines or projects asked for and an answer still grouped by something else
 *  (`answer.by`), there is nothing to say of them. The page says it is reading then, never that nothing was used. */
export function usageRows(answer: UsageAnswer, by: UsageGroupBy): UsageRow[] {
  const found = by === 'agent'
    ? answer.agents.filter(agent => agentTokens(agent).figure).map(agent => ({ key: agent.tool, name: agent.name, from: agent, count: agent.sessions, detail: [stages(agent.factoryStages), tokenDetail(agent)].filter(Boolean).join(' · ') }))
    // Groups for another grouping are the last answer's, still on screen while the new one is read.
    : (answer.by === by ? answer.groups ?? [] : []).map(group => ({ key: group.key, name: by === 'model' && group.key ? modelLabel(group.name) : group.name, from: group, count: group.turns, detail: tokenDetail(group) }))
  const total = found.reduce((sum, row) => sum + spent(row.from), 0)
  const oneCurrency = new Set(found.flatMap(row => (row.from.costs ?? []).map(cost => cost.currency))).size === 1
  return found.map(({ from, ...row }) => ({
    ...row, tokens: spent(from), share: total ? spent(from) / total : 0,
    cost: from.costs?.length ? costList(from.costs) : '',
    micros: oneCurrency && from.costs?.length ? from.costs[0].micros : null,
  })).sort((a, b) => b.tokens - a.tokens)
}

/** A row's share of the period, for beside its bar: something is never shown as 0%. */
export const shareText = (share: number) => share > 0 && share < 0.005 ? 'under 1%' : `${Math.round(share * 100)}%`

export type UsageSort = { key: string; desc: boolean }
/** A column that sorts. `kind` says which way round is asked for first, and what the two ways are called. */
export type UsageColumn = { key: string; label: string; kind: 'text' | 'number' | 'date' }
export const SORT_ORDERS: Record<UsageColumn['kind'], { first: string; other: string }> = {
  text: { first: 'A to Z', other: 'Z to A' }, number: { first: 'Most first', other: 'Least first' }, date: { first: 'Latest first', other: 'Oldest first' },
}
/** A copy of the rows in order of one value. A row without one comes last whichever way round it is, and equal rows stay as
 *  they came. */
export function sortRows<T>(rows: T[], value: (row: T) => string | number | null, desc: boolean): T[] {
  const none = (v: string | number | null) => v === null || v === ''
  return [...rows].sort((a, b) => {
    const x = value(a), y = value(b)
    if (none(x) || none(y)) return Number(none(x)) - Number(none(y))
    const order = typeof x === 'number' && typeof y === 'number' ? x - y : String(x).localeCompare(String(y), 'en-GB', { numeric: true, sensitivity: 'base' })
    return desc ? -order : order
  })
}

/** Agents with nothing to show, those with the same reason on one line. `names` is '' when the reason names the agent. */
export function sameWhy(agents: { tool: string; name: string; why: string }[]): { tools: string; names: string; why: string }[] {
  const lines = new Map<string, typeof agents>()
  for (const agent of agents) lines.set(agent.why, [...(lines.get(agent.why) ?? []), agent])
  return [...lines].map(([why, those]) => ({
    tools: those.map(agent => agent.tool).join(' '),
    names: why.includes(those[0].name) ? '' : new Intl.ListFormat('en-GB', { style: 'long', type: 'conjunction' }).format(those.map(agent => agent.name)),
    why: those.length > 1 ? why.replace("this agent's plan", "these agents' plans") : why,
  }))
}

/** The sessions a row stands for: those whose latest agent, model, machine or project it is, which is all a session records. */
export function sessionsOf(sessions: UsageSession[], by: UsageGroupBy, key: string): UsageSession[] {
  return sessions.filter(s => ({ agent: s.tool, model: s.model, machine: s.agentId, project: s.projectId ?? '' })[by] === key)
}

const WHOSE: Record<string, string> = { session: "this session's", day: "today's", week: "this week's", month: "this month's" }
// The labels a machine sends that are words rather than names, as they read inside a sentence.
const LABEL_WORDS: Record<string, string> = { 'Other models': 'other models', Premium: 'premium requests', Chat: 'chat', Completions: 'completions' }

/** What is left of one window, as an allowance: "10% of today's allowance left" can't be read as time left. */
function lowWords({ kind, label }: AccountLimit, left: number): string {
  if (kind === 'week' && !label) return `${left}% of the week left`
  const whose = WHOSE[kind] ?? 'the'
  if (label === 'Included credits') return `${left}% of ${whose} included credits left`
  return `${left}% of ${whose} allowance left${label ? ` for ${LABEL_WORDS[label] ?? label}` : ''}`
}

export type LowPlan = { /** The plan's own key: two accounts of one agent on one machine differ in it. */ key: string; name: string; words: string; left: number; /** Whose plan it is and when it starts again. */ detail: string }
/** The plans with a window marked low, the one with least left first, each named by its tightest window. A reading kept
 *  from before is never called low, and neither is a window whose reset time has passed. */
export function lowPlans(rows: { name: string; entries: PlanEntry[] }[], now: number): LowPlan[] {
  return rows.flatMap(row => row.entries.filter(entry => !entry.stale).flatMap(entry => {
    const low = limitLines(entry.account, now).map((line, at) => ({ ...line, limit: entry.account.limits![at] })).filter(line => line.low).sort((a, b) => a.left - b.left)[0]
    if (!low) return []
    return [{ key: entry.key, name: row.name, words: lowWords(low.limit, low.left), left: low.left, detail: [entry.account.account || `on ${entry.host}`, low.resets].filter(Boolean).join(' · ') }]
  })).sort((a, b) => a.left - b.left)
}

/** The plans signed in for an agent across the machines, one per account (the freshest read wins, as the chips do). */
export function agentPlans(tool: string, machines: MachinePlanRead[], now: number): PlanEntry[] {
  return planEntries(machines.filter(m => m.reads).map(m => ({ host: m.host, answer: m.answer })), now).filter(entry => entry.tool === tool)
}

/** Each window of a plan in words: "Session 81% left · resets in 2 h 10 min". */
export function planLines(entry: PlanEntry, now: number) {
  return limitLines(entry.account, now).map(line => ({ ...line, words: `${line.expired && !entry.stale ? 'Last known · ' : ''}${line.text}${line.resets ? ` · ${line.resets}` : ''}` }))
}

const orList = (hosts: string[]) => hosts.length <= 1 ? hosts.join('') : `${hosts.slice(0, -1).join(', ')} or ${hosts[hosts.length - 1]}`

/** Why the latest read of a signed-in plan has no new figures, in the page's words; '' when it has. Figures kept from
 *  before are still shown, dimmed, under this line. */
function readProblem(account: AgentAccount, name: string, host: string): string {
  switch (account.limitsState) {
    // reet could not renew it, or does not renew this agent's; the agent renews its own when it next runs.
    case 'renew': return `${name}'s sign-in on ${host} has run out; it renews itself the next time ${name} runs there.`
    case 'refused': return `${name}'s provider refused the sign-in on ${host} when asked for the plan.`
    case 'rate_limited': return `${name}'s provider asked reet to slow down.`
    case 'failed': return `${name}'s provider could not be reached from ${host} just now.`
  }
  return ''
}

/** The line under a plan whose latest read failed, with how old the figures shown are; '' when they are current. */
export function planNote(entry: PlanEntry, name: string, now: number): string {
  const problem = readProblem(entry.account, name, entry.host)
  if (!problem) return entry.sourceNote || ''
  const age = readAgo(entry.account.limitsAt, now)
  return age ? `${problem} Showing the figures read ${age}.` : problem
}

/** Why an agent has no plan figure, in one sentence chosen from what the machines answered for it. Nothing here
 *  depends on which agent it is: any agent a machine reads appears in its answer, and one no machine answers for is one
 *  reet cannot read there (the machine's reet is too old for it, or reet has no reader for it). */
export function planSentence(tool: string, name: string, machines: MachinePlanRead[], now: number): string {
  void now
  if (!machines.length) return 'No connected machine reports sign-ins.'
  const reading = machines.filter(m => m.reads)
  if (!reading.length) {
    const off = machines.filter(m => m.terminalOff)
    if (off.length) return `Terminal access is off on ${orList(off.map(m => m.host))}, so reet doesn't read its agents' sign-ins.`
    return `Update reet on ${orList(machines.map(m => m.host))} to see which agents are signed in.`
  }
  const found = reading.map(m => ({ machine: m, account: m.answer?.accounts?.find(a => a.tool === tool) as AgentAccount | undefined }))
  const signedIn = found.filter(f => f.account?.state === 'signed_in')
  // A sign-in to renew first, then a read that failed: they are what the person may be able to fix.
  const renew = signedIn.find(f => f.account!.limitsState === 'renew')
  if (renew) return readProblem(renew.account!, name, renew.machine.host)
  const problem = signedIn.find(f => readProblem(f.account!, name, f.machine.host))
  if (problem) return readProblem(problem.account!, name, problem.machine.host)
  const noPlan = signedIn.find(f => f.account!.method === 'api_key' || f.account!.limitsState === 'unsupported')
  if (noPlan) return noPlan.account!.method === 'api_key'
    ? `Signed in with an API key on ${noPlan.machine.host}: there is no plan allowance to read.`
    : `Signed in on ${noPlan.machine.host}, but the account has no plan allowance to read.`
  const unreadable = found.filter(f => f.account?.state === 'unreadable')
  if (unreadable.length) return `reet can't read ${name}'s sign-in on ${orList(unreadable.map(f => f.machine.host))}.`
  const waiting = signedIn[0]
  if (waiting) return `${waiting.machine.host} has not read the plan yet. It reads it the next time it is asked.`
  const none = found.filter(f => f.account?.state === 'none')
  if (none.length) return `No ${tool === 'cline' ? 'ClinePass ' : ''}sign-in found on ${orList(none.map(f => f.machine.host))}.`
  const failed = found.find(f => f.machine.error)
  if (failed) return `reet couldn't ask ${failed.machine.host} for its sign-ins just now.`
  const said = found.find(f => f.machine.answer && f.machine.answer.state !== 'read' && f.machine.answer.sentence && !f.machine.answer.accounts?.length)
  if (said) return `${said.machine.host}: ${said.machine.answer!.sentence}`
  // Every machine answered, and none said anything of this agent.
  return "reet can't read this agent's plan."
}

/** How much of a session's context window was left at its last report. '' when the agent never said. */
export function contextLeftText(session: { contextUsed: number; contextSize: number }): string {
  if (!session.contextSize || session.contextSize <= 0) return ''
  const left = Math.max(0, session.contextSize - Math.min(session.contextSize, session.contextUsed || 0))
  return `${Math.round(left / session.contextSize * 100)}% left`
}

/** Where a session opens; '' for one that has been removed from the history, which cannot be opened. */
export function sessionHref(session: { id: string; archived: boolean }): string {
  return session.archived ? '' : `/sessions?session=${encodeURIComponent(session.id)}`
}
export function sessionTitle(session: { title: string; tool: string }, agent: string): string {
  return session.title.trim() || `${agent} session`
}

export const periodKey = (userId: number) => `reet.usage.period.${userId}`
/** The period this browser last showed for the account. Storage can be missing or refuse; then it is today. */
export function readPeriod(storage: Pick<Storage, 'getItem'> | undefined, userId: number): UsagePeriod {
  try {
    const kept = storage?.getItem(periodKey(userId))
    return PERIODS.some(p => p.id === kept) ? kept as UsagePeriod : 'today'
  } catch { return 'today' }
}
export function keepPeriod(storage: Pick<Storage, 'setItem'> | undefined, userId: number, period: UsagePeriod): void {
  try { storage?.setItem(periodKey(userId), period) } catch { /* a remembered period is a convenience */ }
}

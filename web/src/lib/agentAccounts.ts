// What a machine says of its agents' sign-ins, in words. The machine reads each agent's own sign-in files and asks the
// agent's provider, from the machine with that sign-in, how much of the plan is left; no credential reaches reet.
// These helpers only word the answer. Self-contained on purpose: the unit test loads this file alone.
export type AccountLimit = { kind: 'session' | 'day' | 'week' | 'month'; label?: string; usedPercent: number; resetsAt?: number }
export type AgentAccount = {
  tool: string; state: 'signed_in' | 'none' | 'unreadable'; method?: 'subscription' | 'api_key'; account?: string; accountKey?: string; plan?: string
  limitsState: 'read' | 'not_asked' | 'unsupported' | 'renew' | 'refused' | 'rate_limited' | 'failed'; limits?: AccountLimit[]; limitsAt?: number
}
/** A machine's answer as the controller serves it. `state` is "read", or why there is nothing newer. `planLimits` is
 *  always true now that plan limits are read for every account; it is kept for the shape of older answers. */
export type MachineAccounts = { state: 'read' | 'offline' | 'update' | 'off' | 'busy' | 'failed'; sentence: string; planLimits: boolean; checkedAt: number | null; accounts: AgentAccount[] }
export type LimitLine = { key: string; name: string; left: number; low: boolean; text: string; resets: string; expired?: boolean }

/** What reet reads of each agent's plan, said once for Settings > Agents and the Usage page. */
export const PLAN_LIMITS_HELP = "Each of your machines with terminal access on uses an agent's own sign-in to ask that agent's provider how much of your plan is left. The sign-in stays on the machine; the controller is sent the account's name, the plan and percentages. This is done for the agents reet can read a plan for."

/** At or under this share of a window left, the figure is marked low. */
export const LOW_LIMIT_PERCENT = 15

const MINUTE = 60_000, HOUR = 60 * MINUTE, DAY = 24 * HOUR
const PLAN_SNAPSHOT_MAX_AGE = 10 * MINUTE
const WINDOWS: Record<AccountLimit['kind'], [string, string]> = { session: ['Session', 'this session'], day: ['Day', 'today'], week: ['Week', 'this week'], month: ['Month', 'this month'] }
const capital = (word: string) => word ? word[0].toUpperCase() + word.slice(1) : ''

/** The machine's entry for one agent; undefined for an agent it said nothing about, which reet cannot tell about. */
export function accountFor(answer: Pick<MachineAccounts, 'accounts'> | null | undefined, tool: string): AgentAccount | undefined {
  return answer?.accounts?.find(account => account.tool === tool)
}

/** Who is signed in, or that no sign-in was found, or that it could not be read. '' for an agent with no entry. */
export function signInLine(account: AgentAccount | undefined): string {
  if (!account) return ''
  if (account.state === 'none') return account.tool === 'cline' ? 'No ClinePass sign-in found on this machine' : 'No sign-in found on this machine'
  if (account.state === 'unreadable') return "reet can't read this agent's sign-in on this machine"
  if (account.method === 'api_key') return 'Signed in with an API key'
  return `Signed in${account.account ? ` as ${account.account}` : ''}${account.plan ? ` · ${capital(account.plan)} plan` : ''}`
}

/** How long until a window starts again, from `now`. '' when the provider did not say. */
export function resetsIn(at: number | undefined, now: number): string {
  if (!at || at <= 0) return ''
  const left = at - now
  if (left <= 0) return 'reset due'
  if (left < MINUTE) return 'resets in under a minute'
  if (Math.round(left / MINUTE) < 60) return `resets in ${Math.round(left / MINUTE)} min`
  // Rounded to the minute first, so 2 h 59.6 min reads 3 h, never 2 h 60 min.
  const minutes = Math.round(left / MINUTE)
  if (minutes < 24 * 60) { const h = Math.floor(minutes / 60), m = minutes % 60; return `resets in ${h} h${m ? ` ${m} min` : ''}` }
  // And to the hour before the days, so 47 h 55 min reads 2 days, never 1 day 24 h.
  const hours = Math.round(left / HOUR), d = Math.floor(hours / 24), h = hours % 24
  return `resets in ${d} ${d === 1 ? 'day' : 'days'}${d === 1 && h ? ` ${h} h` : ''}`
}

/** Each allowance window as what is left of it, in the order the machine gave them (plan-wide windows first). The key
 *  includes the position: a provider may send two windows of the same kind and label (Codex's two windows when neither
 *  says its length), and a keyed `each` must never see the same key twice. */
export function limitLines(account: AgentAccount | undefined, now: number): LimitLine[] {
  return (account?.limits ?? []).map((limit, at) => {
    const [name, phrase] = WINDOWS[limit.kind] ?? ['Limit', '']
    const left = 100 - Math.max(0, Math.min(100, Math.round(limit.usedPercent)))
    const title = limit.label ? `${limit.label} ${phrase}`.trim() : name
    const expired = !!limit.resetsAt && limit.resetsAt <= now
    return { key: `${limit.label ? `${limit.kind}:${limit.label}` : limit.kind}#${at}`, name: title, left, low: !expired && left <= LOW_LIMIT_PERCENT, text: `${title} ${left}% left`, resets: expired ? 'reset time passed' : resetsIn(limit.resetsAt, now), ...(expired ? { expired: true } : {}) }
  })
}

/** A plan's allowance in one short line, for places with little room: beside a chat's status and on a Factory card. */
export type PlanLeft = { label: string; left: number; summary: string; detail: string; low: boolean }
/** The window that counts for `model`, by the rule the Factory judges a stage's plan by (planLeft in
 *  internal/gaffer/outcome_balance.go): a plan-wide window always counts, a labelled one only for a model whose name holds
 *  its label, and "Other models" only for a model no other labelled window names. With no model named (''), only plan-wide
 *  windows count. */
function windowsFor(limits: AccountLimit[], model: string): (limit: AccountLimit) => boolean {
  const name = model.toLowerCase(), other = 'other models'
  const named = !!name && limits.some(limit => { const label = (limit.label ?? '').toLowerCase(); return label !== '' && label !== other && name.includes(label) })
  return limit => { const label = (limit.label ?? '').toLowerCase(); return label === '' || (!!name && (name.includes(label) || (label === other && !named))) }
}
/** The window with the least left is the one that will stop the agent first, so it is the one named. `summary` lists
 *  every window that counts and `detail` adds when each starts again and, when the latest read failed, how old the figures are.
 *  Given a `model`, only the windows that count for that model decide (and fall back to the tightest of all when none do,
 *  as the Factory does); without one, every window counts, as on the pages that are not about one model.
 *  Null when there are no figures: the agent is not signed in to a plan, the plan has not been read yet, or it is not one reet reads. */
export function planLeft(account: AgentAccount | undefined, now: number, model?: string): PlanLeft | null {
  const lines = limitLines(account, now)
  if (!lines.length) return null
  const current = lines.filter(line => !line.expired), eligible = current.length ? current : lines
  const limits = account?.limits ?? [], counts = model === undefined ? undefined : windowsFor(limits, model)
  const own = counts ? eligible.filter(line => counts(limits[lines.indexOf(line)])) : eligible, decisive = own.length ? own : eligible
  const tight = decisive.reduce((least, line) => line.left < least.left ? line : least)
  const stale = account!.limitsState !== 'read' && account!.limitsAt ? ` Read ${readAgo(account!.limitsAt, now)}.` : ''
  return {
    label: `Plan ${tight.left}% left${lines.length > 1 ? ` (${tight.name.toLowerCase()})` : ''}`, left: tight.left,
    summary: decisive.map(line => line.text).join(' · '),
    detail: lines.map(line => `${line.text}${line.resets ? `, ${line.resets}` : ''}.`).join(' ') + stale,
    low: tight.low,
  }
}

/** One plan to draw: an agent's account on a machine that has figures for it. */
export type PlanEntry = { key: string; tool: string; host: string; account: AgentAccount; plan: PlanLeft; stale: boolean; sourceNote?: string }
/** The plans across a set of machines, one per account. The same account signed in on two machines is one allowance,
 *  so it is listed once, from whichever machine read it last. An account with no figures (an API key, no sign-in, a plan
 *  not read yet) is left out. `stale` marks figures kept from a read that has since failed. `model` is passed to `planLeft`. */
export function planEntries(machines: { host: string; answer: Pick<MachineAccounts, 'accounts'> & Partial<Pick<MachineAccounts, 'state' | 'sentence'>> | null | undefined }[], now: number, model?: string): PlanEntry[] {
  const out = new Map<string, PlanEntry>()
  // During a rolling connector upgrade, an older connector has only the provider's display name while a newer one also
  // has the opaque account key. Join the old reading to that key only when the name identifies exactly one keyed account.
  // Two workspaces can deliberately have the same display name, in which case the legacy reading stays separate.
  const keyedByLegacy = new Map<string, Set<string>>()
  for (const machine of machines) for (const account of machine.answer?.accounts ?? []) {
    if (!account.accountKey || !account.account) continue
    const legacy = `${account.tool}:${account.account}`
    const keys = keyedByLegacy.get(legacy) ?? new Set<string>()
    keys.add(`${account.tool}:${account.accountKey}`)
    keyedByLegacy.set(legacy, keys)
  }
  for (const machine of machines) for (const account of machine.answer?.accounts ?? []) {
    const plan = planLeft(account, now, model)
    if (!plan) continue
    const legacy = account.account ? `${account.tool}:${account.account}` : ''
    const matches = legacy ? keyedByLegacy.get(legacy) : undefined
    const key = account.accountKey ? `${account.tool}:${account.accountKey}` : matches?.size === 1 ? [...matches][0] : legacy || `${account.tool}@${machine.host}`
    const machineStale = !!machine.answer?.state && machine.answer.state !== 'read'
    const expired = limitLines(account, now).every(line => line.expired)
    const old = !account.limitsAt || now - account.limitsAt > PLAN_SNAPSHOT_MAX_AGE
    const stale = machineStale || account.limitsState !== 'read' || expired || old
    const sourceNote = machineStale ? machine.answer?.sentence || 'The connector could not refresh this reading.' : expired ? 'The reset time passed. Waiting for the provider to confirm the new allowance.' : old && account.limitsState === 'read' ? 'Waiting for a fresh provider reading.' : undefined
    const have = out.get(key)
    if (have && ((!have.stale && stale) || (have.stale === stale && (have.account.limitsAt ?? 0) >= (account.limitsAt ?? 0)))) continue
    out.set(key, { key, tool: account.tool, host: machine.host, account, plan, stale, sourceNote })
  }
  return [...out.values()]
}

/** How long ago something was read. '' when it never was. */
export function readAgo(at: number | null | undefined, now: number): string {
  if (!at || at <= 0) return ''
  const age = Math.max(0, now - at)
  if (age < MINUTE) return 'just now'
  if (age < HOUR) return `${Math.floor(age / MINUTE)} min ago`
  if (age < DAY) return `${Math.floor(age / HOUR)} h ago`
  const days = Math.floor(age / DAY)
  return `${days} ${days === 1 ? 'day' : 'days'} ago`
}

/** Why there are no new figures, with the age of the last ones still shown. '' when the figures are current or were never asked for. */
export function limitsNote(account: AgentAccount | undefined, agent: string, now: number): string {
  if (!account) return ''
  const why: Record<string, string> = {
    renew: `${agent}'s sign-in needs renewing before its limits can be read. Start ${agent} on this machine once.`,
    refused: `${agent}'s provider refused the sign-in when asked for its limits.`,
    rate_limited: `${agent}'s provider asked reet to slow down.`,
    failed: `This machine couldn't read ${agent}'s limits just now.`,
    // An API key never has a plan; a sign-in that might have one was asked, and its provider said it has none with a limit.
    unsupported: account.method === 'api_key' ? 'An API key has no plan limits to read.' : `${agent}'s provider says this account has no plan with limits for reet to read.`,
  }
  const reason = why[account.limitsState]
  if (!reason) return ''
  return account.limits?.length ? `${reason} Showing the figures read ${readAgo(account.limitsAt, now)}.` : reason
}

/** What the Start dialog says before a start that will likely be refused. '' unless the machine looked and found no sign-in. */
export function startHint(account: AgentAccount | undefined, agent: string, host: string, model = ''): string {
  // An OpenCode model named provider/model, such as ollama-cloud/..., signs in with that provider's own key, which the machine's read does not cover.
  const own = account?.tool !== 'opencode' || !model.includes('/') || ['opencode', 'opencode-go'].includes(model.split('/')[0])
  return own && account?.state === 'none' && account.tool !== 'cline' ? `No ${agent} sign-in was found on ${host}. Sign in to ${agent} there first, or its first message may be refused.` : ''
}

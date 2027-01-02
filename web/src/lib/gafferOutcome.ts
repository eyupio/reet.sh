import type { NeedEvidence } from './factory/stops'
// An outcome is an objective handed to Gaffer: Gaffer proposes the sessions, the person approves the plan, the browser
// starts each session through the ordinary launch, and each session's saved goal names the outcome it serves. That first
// line of the goal is what ties the sessions together on the factory floor.
export const MAX_OUTCOME_SESSIONS = 5
export const MAX_OBJECTIVE_BYTES = 4000
export const MAX_PLAN_PROMPT_BYTES = 8000
export const MAX_PLAN_TITLE = 80
const OUTCOME_PREFIX = 'Outcome: '

/** A per-stage override of the agent, model, effort and (for Cline) billing source, replacing the stage's tier crew. */
export type PlanStageWorker = { tool: string; model: string; effort?: string; source?: string }
/** A per-stage override for a chosen pathway, replacing that stage's agent/model/effort and/or skills for this pipeline only. */
export type PathwayStageOverride = { worker?: PlanStageWorker; skills?: string[] }
export type PlanSession = { key: string; title: string; prompt: string; stages?: string[]; /** The acceptance criteria the person agrees for this pipeline; empty rows are dropped when sent. */ criteria?: string[]; /** The tier of each stage that is not on its default, and Gaffer's reasons. */ tiers?: Record<string, 'heavy' | 'standard' | 'light'>; whys?: Record<string, string>; /** The parts a stage is split into, by stage kind, in the order they run. */ parts?: Record<string, StagePart[]>; /** Per-stage custom agent, model, effort and Cline source overrides, keyed by stage kind. */ workers?: Record<string, PlanStageWorker>; /** Per-stage explicit skill IDs, keyed by stage kind. Absent means automatic resolution; empty array means no skills. */ skills?: Record<string, string[]>; /** Per-stage overrides for a chosen pathway, keyed by pathwayStageKey(pathway.id, stage). */ pathwayOverrides?: Record<string, PathwayStageOverride>; /** The row came from a pasted work order, so a tier it set is the work order's, not Gaffer's. */ from?: 'order'; /** The id of the earlier pipeline this one starts after (`afterChoices`). Absent starts it at once. */ after?: string }
/** One part of a split stage: a short name, what it does, and how demanding it is. `why` is Gaffer's reason for the tier. */
export type StagePart = { title: string; brief: string; tier: 'heavy' | 'standard' | 'light'; why?: string; /** Per-part custom agent, model, effort and Cline source override, replacing the tier crew. */ worker?: PlanStageWorker; /** Per-part explicit skill IDs. Absent means automatic resolution; empty array means no skills. */ skills?: string[] }
/** How many parts a stage can be split into. */
export const MAX_STAGE_PARTS = 4
export type OutcomeRow = { goal: { text: string; state: string }; attention: boolean }
export type OutcomeGroup<T> = { objective: string; rows: T[]; needsReview: number; following: number; finished: number }
export type OutcomeStep = 'waiting' | 'starting' | 'following' | 'advancing' | 'delivery_review' | 'ready_to_merge' | 'done' | 'unfollowed' | 'failed' | 'cancelled'
export type OutcomeResult = { key: string; title: string; state: OutcomeStep; note: string; sessionId?: string }
export type OutcomeRecord = { id: string; objective: string; state: string; sessions: OutcomeResult[] }

const encoder = new TextEncoder()
const bytes = (text: string) => encoder.encode(text).length
const oneLine = (text: string) => text.replace(/\s+/g, ' ').trim()

/** The outcome a saved goal belongs to, or '' for an ordinary goal. */
export function outcomeOf(goalText: string): string {
  const first = goalText.split('\n', 1)[0] ?? ''
  return first.startsWith(OUTCOME_PREFIX) ? first.slice(OUTCOME_PREFIX.length).trim() : ''
}

/** The session's part of its outcome, from the goal's second line; '' for an ordinary goal. */
export function outcomePart(goalText: string): string {
  if (!outcomeOf(goalText)) return ''
  const second = goalText.split('\n', 2)[1] ?? ''
  const at = second.indexOf(': ')
  return at >= 0 && second.startsWith('This session') ? second.slice(at + 2).trim() : ''
}

/** A stage's goal that the Factory no longer draws: kept only to hide its session from the other lists. It is not a
 *  session the person started, so Other sessions leaves it out unless it needs them. */
export function strayStageGoal(row: { attention?: boolean; goal: { text: string } }): boolean {
  return !!outcomeOf(row.goal.text) && !row.attention
}

/** Followed sessions grouped by the outcome their goal names, in first-seen order. Ordinary goals are left out. */
export function outcomeGroups<T extends OutcomeRow>(rows: T[]): OutcomeGroup<T>[] {
  const groups = new Map<string, OutcomeGroup<T>>()
  for (const row of rows) {
    const objective = outcomeOf(row.goal.text)
    if (!objective) continue
    let group = groups.get(objective)
    if (!group) { group = { objective, rows: [], needsReview: 0, following: 0, finished: 0 }; groups.set(objective, group) }
    group.rows.push(row)
    if (row.attention) group.needsReview++
    else if (row.goal.state === 'active') group.following++
    else if (['completed', 'stopped', 'limit'].includes(row.goal.state)) group.finished++
  }
  return [...groups.values()]
}

export function outcomeProgress(group: Pick<OutcomeGroup<unknown>, 'rows' | 'needsReview' | 'following' | 'finished'>): string {
  const total = group.rows.length
  const parts = [`${total} ${total === 1 ? 'session' : 'sessions'}`]
  if (group.needsReview) parts.push(`${group.needsReview} ${group.needsReview === 1 ? 'needs' : 'need'} review`)
  if (group.following) parts.push(`${group.following} following`)
  if (group.finished) parts.push(`${group.finished} finished`)
  const paused = total - group.needsReview - group.following - group.finished
  if (paused > 0) parts.push(`${paused} paused`)
  return parts.join(' · ')
}

/** Why the objective cannot be planned yet, or ''. */
export function objectiveBlocker(input: { objective: string; project: boolean; machineReady: boolean; agent: boolean; room: number }): string {
  if (!input.objective.trim()) return 'Write the outcome you want.'
  if (bytes(input.objective.trim()) > MAX_OBJECTIVE_BYTES) return `Keep the outcome within ${MAX_OBJECTIVE_BYTES.toLocaleString('en-GB')} bytes.`
  if (!input.project) return 'Choose the project the sessions work in.'
  if (!input.machineReady) return 'That project’s machine is not connected.'
  if (!input.agent) return 'That machine has no agent that can run as a chat.'
  if (input.room < 1) return 'Gaffer is already following ten sessions. Pause or stop one first.'
  return ''
}

const CONTROL = /[\u0000-\u0009\u000B-\u001F\u007F]/
/** A prompt as it is sent: tabs and Windows line ends become spaces and plain new lines, which the launch accepts. */
export function cleanPrompt(prompt: string): string {
  return prompt.replace(/\r\n?/g, '\n').replace(/\t/g, '    ').trim()
}
/** Whether a limit is a whole number in range; a field can hold 1.5 without the browser objecting. */
export function wholeBetween(value: unknown, low: number, high: number): boolean {
  return typeof value === 'number' && Number.isInteger(value) && value >= low && value <= high
}

/** Acceptance criteria a pipeline is reviewed against before it merges or finishes: how many, and how long each may be. */
export const MAX_CRITERIA = 10
export const MAX_CRITERION_BYTES = 240
/** The criteria as they are sent: each on one line, trimmed, with empty rows dropped. */
export const cleanCriteria = (list: readonly string[] | undefined): string[] => (list ?? []).map(oneLine).filter(Boolean)
/** The criteria the person typed for the pipeline that a revised plan's pipeline stands in for: the one of the same
 *  title, and only when no pipeline had that title, the one in the same place. A pipeline that had none gets none, so
 *  a plan that comes back in another order never hands one pipeline another's criteria. */
export function carryCriteria(typed: readonly { title: string; criteria?: readonly string[] }[], title: string, at: number): { criteria?: string[] } {
  const own = typed.find(old => old.title === title.trim()) ?? typed[at]
  return own?.criteria ? { criteria: [...own.criteria] } : {}
}
/** The pipelines the one at `at` may start after: those the outcome already has, then the rows above it. */
export function afterChoices(sessions: readonly PlanSession[], at: number, running: readonly { key: string; title: string }[] = []): { id: string; title: string }[] {
  return [...running.map(piece => ({ id: `in:${piece.key}`, title: piece.title })), ...sessions.slice(0, at).map(row => ({ id: row.key, title: row.title.trim() }))].filter(choice => choice.title)
}
/** The title of the pipeline the one at `at` starts after, or '' when it starts at once: one since removed holds nothing back. */
export const afterTitle = (sessions: readonly PlanSession[], at: number, running: readonly { key: string; title: string }[] = []): string =>
  afterChoices(sessions, at, running).find(choice => choice.id === sessions[at].after)?.title ?? ''
/** A new plan from Gaffer, with what the person chose to start after what kept where both titles are still there. */
export function carryAfter(old: readonly PlanSession[], next: PlanSession[]): PlanSession[] {
  return next.map((row, at) => {
    const was = old.findIndex(item => item.title.trim() === row.title.trim()), title = was < 0 ? '' : afterTitle(old, was)
    const after = title ? next.slice(0, at).find(item => item.title.trim() === title)?.key : undefined
    return after ? { ...row, after } : row
  })
}
/** Why a list of criteria cannot be sent, or ''. Empty rows are dropped, so they are never a problem. */
export function criteriaBlocker(list: readonly string[] | undefined, who = ''): string {
  const own = cleanCriteria(list), where = who ? ` for ${who}` : ''
  if (own.length > MAX_CRITERIA) return `Keep the acceptance criteria${where} to ${MAX_CRITERIA} or fewer.`
  const long = own.findIndex(text => bytes(text) > MAX_CRITERION_BYTES)
  if (long >= 0) return `Shorten criterion ${long + 1}${where} to ${MAX_CRITERION_BYTES} bytes.`
  if (own.some(text => CONTROL.test(text))) return `A criterion${where} has a character that cannot be sent. Retype that part.`
  return ''
}

export const MAX_OUTCOME_REPLY_BYTES = 2000
// Tabs and newlines are ordinary typing; other controls are not sent to a provider.
const REPLY_CONTROL = /[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F]/
/** Why a reply to Gaffer cannot be sent, or ''. The provider checks the same limit again. */
export function replyBlocker(reply: string): string {
  const text = reply.trim()
  if (!text) return 'Write a reply to Gaffer first.'
  if (bytes(text) > MAX_OUTCOME_REPLY_BYTES) return `Keep the reply within ${MAX_OUTCOME_REPLY_BYTES.toLocaleString('en-GB')} bytes.`
  if (REPLY_CONTROL.test(text)) return 'The reply has a character that cannot be sent. Retype that part.'
  return ''
}

/** One message in the plan review: the person's reply, or the proposal Gaffer returned. */
export type PlanTurn = { from: 'you' | 'gaffer'; text: string }
export type PlanPrevious = { summary: string; sessions: { title: string; stages: string[] }[] }
/** The compact proposal a reply answers. A broken or half-edited title is replaced, never sent as an invalid one. */
export function previousPlan(summary: string, sessions: PlanSession[]): PlanPrevious {
  return {
    summary: summary.trim(),
    sessions: sessions.map((item, index) => {
      const title = item.title.trim()
      const keeps = title && [...title].length <= MAX_PLAN_TITLE && !/[\u0000-\u001F\u007F]/.test(title) && !/\p{Cf}/u.test(title)
      return { title: keeps ? title : `Session ${index + 1}`, stages: [...(item.stages ?? [])] }
    }),
  }
}

/** Why the plan cannot be approved yet, or ''. */
export function planBlocker(sessions: PlanSession[], room: number): string {
  if (!sessions.length) return 'Add at least one session.'
  if (sessions.length > MAX_OUTCOME_SESSIONS) return `An outcome starts at most ${MAX_OUTCOME_SESSIONS} sessions.`
  if (sessions.length > room) return room ? `Gaffer has room to follow ${room} more ${room === 1 ? 'session' : 'sessions'}. Remove ${sessions.length - room}.` : 'Gaffer is already following ten sessions. Pause or stop one first.'
  const seen = new Set<string>()
  for (const [index, session] of sessions.entries()) {
    const title = session.title.trim(), n = index + 1
    if (!title) return `Give session ${n} a title.`
    if ([...title].length > MAX_PLAN_TITLE) return `Shorten the title of session ${n} to ${MAX_PLAN_TITLE} characters.`
    if (seen.has(title)) return `Two sessions are both called “${title}”. Give each its own title.`
    seen.add(title)
    if (!session.prompt.trim()) return `Write the prompt for “${title}”.`
    const prompt = cleanPrompt(session.prompt)
    if (bytes(prompt) > MAX_PLAN_PROMPT_BYTES) return `The prompt for “${title}” is over ${MAX_PLAN_PROMPT_BYTES.toLocaleString('en-GB')} bytes.`
    // The launch refuses these, so say so before anything starts: an agent would read a leading dash as a flag.
    if (prompt.startsWith('-')) return `Start the prompt for “${title}” with a word, not a dash.`
    if (CONTROL.test(prompt)) return `The prompt for “${title}” has a character that cannot be sent. Retype that part.`
    if (CONTROL.test(title) || /\p{Cf}/u.test(title)) return `The title of session ${n} has a character that cannot be used. Retype it.`
    if (session.stages && !session.stages.length) return `Choose at least one stage for “${title}”.`
    const criteria = criteriaBlocker(session.criteria, `“${title}”`)
    if (criteria) return criteria
  }
  return ''
}

export function outcomeSummary(results: Pick<OutcomeResult, 'state'>[]): string {
  const count = (state: OutcomeStep) => results.filter(r => r.state === state).length
  const following = count('following') + count('advancing') + count('delivery_review') + count('ready_to_merge') + count('done'), unfollowed = count('unfollowed'), failed = count('failed') + count('cancelled')
  const parts: string[] = []
  if (following) parts.push(`${following} started and followed`)
  if (unfollowed) parts.push(`${unfollowed} started but not followed yet`)
  if (failed) parts.push(`${failed} not started`)
  if (!parts.length) return 'Nothing was started.'
  return !unfollowed && !failed ? `Reet. Gaffer owns this outcome: ${parts[0]}.` : `${parts.join(', ')}.`
}

/** How far the controller has got with an outcome it is still starting. */
export function startingProgress(sessions: Pick<OutcomeResult, 'state'>[]): string {
  const settled = sessions.filter(s => s.state !== 'waiting' && s.state !== 'starting').length
  return `Starting session ${Math.min(sessions.length, settled + 1)} of ${sessions.length}. The controller carries on if you close this.`
}

/** The part of a pipeline's launch the controller's record and note show: its turn, its microVM, its session or its stage. */
export type OutcomeLaunchPhase = 'queued' | 'vm-wait' | 'vm' | 'session' | 'stage' | 'done' | 'unfollowed' | 'failed'
export type OutcomeLaunchTone = 'waiting' | 'starting' | 'working' | 'finished' | 'failed'
export type OutcomeLaunchResult = { state: OutcomeStep; note: string; vm?: { state: string } }

/** Where a pipeline has got to in its launch, read from the controller's own state and note. Nothing is invented. */
export function outcomeLaunchPhase(item: OutcomeLaunchResult): OutcomeLaunchPhase {
  const note = item.note || ''
  if (item.state === 'failed' || item.state === 'cancelled') return 'failed'
  if (item.state === 'unfollowed') return 'unfollowed'
  if (item.state === 'done') return 'done'
  if (item.state === 'waiting') return 'queued'
  if (/Waiting for a microVM place/i.test(note)) return 'vm-wait'
  if (item.vm?.state === 'preparing' || /Making this pipeline.s microVM/i.test(note)) return 'vm'
  if (/Starting the session/i.test(note) || item.state === 'starting') return 'session'
  return 'stage'
}

/** The shared status tone for a launch phase: one palette for the card, its mark and its journey. */
export function outcomeLaunchTone(item: OutcomeLaunchResult, phase = outcomeLaunchPhase(item)): OutcomeLaunchTone {
  if (phase === 'failed') return 'failed'
  if (phase === 'unfollowed' || phase === 'queued' || phase === 'vm-wait') return 'waiting'
  if (phase === 'done') return 'finished'
  return phase === 'stage' ? 'working' : 'starting'
}

/** The launch trail once a plan is approved: the microVM when the outcome uses them, then the sessions. */
export function outcomeLaunchTrail(sessions: OutcomeLaunchResult[], recordState: string, inVm: boolean): { vm: 'skip' | 'waiting' | 'active' | 'done' | 'failed'; start: 'active' | 'done' | 'failed' } {
  const phases = sessions.map(outcomeLaunchPhase)
  const vm = !inVm ? 'skip'
    : phases.some(phase => phase === 'vm' || phase === 'vm-wait') ? 'active'
    : sessions.some(item => item.vm?.state === 'failed') ? 'failed'
    : recordState === 'starting' ? (phases.every(phase => phase === 'queued') ? 'waiting' : 'done')
    : 'done'
  const start = recordState === 'starting' ? 'active'
    : sessions.some(item => item.state === 'failed' || item.state === 'cancelled') ? 'failed'
    : 'done'
  return { vm, start }
}

/**
 * The floor's outcomes: the controller's records, each with the followed goals of the sessions it started, then goals
 * that only name an outcome in their text (made before the controller kept records). A goal belongs to one group.
 */
export function floorOutcomes<T extends OutcomeRow & { goal: { sessionId: string } }>(records: OutcomeRecord[], rows: T[]): (OutcomeGroup<T> & { id: string; record?: OutcomeRecord })[] {
  const claimed = new Set<T>()
  const out: (OutcomeGroup<T> & { id: string; record?: OutcomeRecord })[] = []
  for (const record of records) {
    const ids = new Set(record.sessions.map(s => s.sessionId).filter(Boolean))
    const mine = rows.filter(row => ids.has(row.goal.sessionId) && !claimed.has(row))
    mine.forEach(row => claimed.add(row))
    out.push({ id: record.id, record, objective: record.objective, rows: mine, ...tally(mine) })
  }
  for (const group of outcomeGroups(rows.filter(row => !claimed.has(row)))) out.push({ id: `text:${group.objective}`, ...group })
  return out
}

function tally(rows: OutcomeRow[]) {
  let needsReview = 0, following = 0, finished = 0
  for (const row of rows) {
    if (row.attention) needsReview++
    else if (row.goal.state === 'active') following++
    else if (['completed', 'stopped', 'limit'].includes(row.goal.state)) finished++
  }
  return { needsReview, following, finished }
}

/** One line for an outcome on the floor: what the controller is still doing, then how its followed sessions stand. */
export function floorOutcomeLine(group: OutcomeGroup<unknown> & { record?: OutcomeRecord }): string {
  const record = group.record
  if (!record) return outcomeProgress(group)
  const parts: string[] = []
  const total = record.sessions.length
  parts.push(`${total} ${total === 1 ? 'session' : 'sessions'} planned`)
  if (record.state === 'starting') parts.push('starting')
  if (group.needsReview) parts.push(`${group.needsReview} ${group.needsReview === 1 ? 'needs' : 'need'} review`)
  if (group.following) parts.push(`${group.following} following`)
  const review = record.sessions.filter(s => s.state === 'delivery_review').length
  const ready = record.sessions.filter(s => s.state === 'ready_to_merge').length
  const done = record.sessions.filter(s => s.state === 'done').length
  if (review) parts.push(`${review} in delivery review`)
  if (ready) parts.push(`${ready} ready to merge`)
  if (done) parts.push(`${done} done`)
  else if (group.finished) parts.push(`${group.finished} finished`)
  const unfollowed = record.sessions.filter(s => s.state === 'unfollowed').length
  const failed = record.sessions.filter(s => s.state === 'failed' || s.state === 'cancelled').length
  if (unfollowed) parts.push(`${unfollowed} not followed`)
  if (failed) parts.push(`${failed} not started`)
  return parts.join(' · ')
}

// Pipelines. A planned session with stages is a pipeline: it runs through the stages below in order, each done by the
// agent and model the person chose for it. The controller moves it on when Gaffer's review hands a stage over.
// Each stage has a tier: how demanding it is, which is what chooses its agent and model from the crew. `tier` below is
// the default for the stage's kind; Gaffer's plan, or the person, can put a stage on another.
export const STAGES = [
  { kind: 'plan', label: 'Plan', tier: 'heavy' },
  { kind: 'design', label: 'Design', tier: 'heavy' },
  { kind: 'code', label: 'Code', tier: 'standard' },
  { kind: 'review', label: 'Review', tier: 'heavy' },
  { kind: 'test', label: 'Test', tier: 'standard' },
  { kind: 'pr', label: 'PR', tier: 'light' },
  { kind: 'babysit', label: 'Babysit', tier: 'light' },
  { kind: 'verify', label: 'Verify', tier: 'heavy' },
  { kind: 'merge', label: 'Merge', tier: 'light' },
] as const
export type StageKind = typeof STAGES[number]['kind']
export type CrewTier = 'heavy' | 'standard' | 'light'
export type Crew = Record<CrewTier, { tool: string; model: string; effort?: string; source?: string; /** The tier's second choice, used when the first choice's plan is running low. An empty tool is no backup. */ backup?: CrewSpare; /** Further backups, tried in order after the first. */ more?: CrewSpare[] }>
/** One backup of a tier. `source` is the billing source a Cline backup starts on. */
export type CrewSpare = { tool: string; model: string; effort?: string; source?: string }
/** How many backups a tier can have. */
export const MAX_BACKUPS = 3
/** How much of a plan must be left, in its tightest window, for a stage to stay on its first choice. */
export const BALANCE_LOW_PERCENT = 20
/** The least and most a person may choose for that share. */
export const BALANCE_MIN_PERCENT = 5, BALANCE_MAX_PERCENT = 90
/** A typed share as one a person may choose: a whole number within the bounds, the default for anything that is not a number. */
export function balancePercent(value: unknown): number {
  const n = Math.round(Number(value))
  return Number.isFinite(n) && n > 0 ? Math.min(BALANCE_MAX_PERCENT, Math.max(BALANCE_MIN_PERCENT, n)) : BALANCE_LOW_PERCENT
}
/** The crew, heaviest first: which agent, model and effort does a stage of each tier. */
export const CREW_TIERS: { tier: CrewTier; label: string; does: string }[] = [
  { tier: 'heavy', label: 'Heavy', does: 'Careful judgement: by default plan, design and review. Worth a stronger model.' },
  { tier: 'standard', label: 'Standard', does: 'Ordinary building and checking: by default code and test. Most of the tokens go here.' },
  { tier: 'light', label: 'Light', does: 'Routine work: by default pull request, babysitting and merge. A cheaper model does fine.' },
]
export const tierLabel = (tier: string): string => CREW_TIERS.find(item => item.tier === tier)?.label ?? tier
/** The crew saved in Gaffer settings as the outcome dialog shows it at the time it opens: one row per tier that names
 *  an agent, heaviest first, with the model saved beside it. Empty when no crew has been saved. */
export function savedCrewRows(crew: Partial<Record<CrewTier, { tool?: string; model?: string }>> | null | undefined): { tier: CrewTier; label: string; tool: string; model: string }[] {
  return CREW_TIERS.flatMap(item => {
    const member = crew?.[item.tier]
    const tool = (member?.tool ?? '').trim()
    return tool ? [{ tier: item.tier, label: item.label, tool, model: (member?.model ?? '').trim() }] : []
  })
}
const isTier = (tier: unknown): tier is CrewTier => tier === 'heavy' || tier === 'standard' || tier === 'light'
/** The tier a stage has until Gaffer or the person says otherwise. */
export const defaultTier = (kind: string): CrewTier => STAGES.find(stage => stage.kind === kind)?.tier ?? 'standard'
/** The tiers a pipeline's stages are on where that is not their default, and Gaffer's reasons. A stage Gaffer rated
 *  has an entry in `whys`, empty when it gave no reason, so its tier can be told from one the person chose. */
export type StageRatings = { tiers?: Record<string, CrewTier>; whys?: Record<string, string>; parts?: Record<string, StagePart[]>; workers?: Record<string, PlanStageWorker>; skills?: Record<string, string[]>; /** The ratings came from a pasted work order, so their reasons are the work order's, not Gaffer's. */ from?: 'order' }
/** Gaffer's assessment as a plan carries it. Only a tier that is one is kept. */
export function planRatings(stages: { kind: string; tier?: string; tierWhy?: string; part?: string; brief?: string; tool?: string; model?: string; effort?: string }[] | undefined): StageRatings {
  const tiers: Record<string, CrewTier> = {}, whys: Record<string, string> = {}, parts: Record<string, StagePart[]> = {}, workers: Record<string, PlanStageWorker> = {}
  for (const stage of stages ?? []) {
    // A split stage arrives as one entry for each part; the rest are one entry with, perhaps, a rating.
    // The agent, model and effort a work order names for the stage (or part) replace its tier's crew.
    const worker: PlanStageWorker | undefined = stage.tool ? { tool: stage.tool, model: stage.model ?? '', ...(stage.effort ? { effort: stage.effort } : {}) } : undefined
    if (stage.part?.trim()) (parts[stage.kind] ??= []).push({ title: stage.part.trim(), brief: stage.brief?.trim() ?? '', tier: isTier(stage.tier) ? stage.tier : defaultTier(stage.kind), ...(stage.tierWhy?.trim() ? { why: stage.tierWhy.trim() } : {}), ...(worker ? { worker } : {}) })
    else {
      if (isTier(stage.tier)) { tiers[stage.kind] = stage.tier; whys[stage.kind] = stage.tierWhy?.trim() ?? '' }
      if (worker) workers[stage.kind] = worker
    }
  }
  return { tiers, whys, parts, ...(Object.keys(workers).length ? { workers } : {}) }
}
/** The parts of a stage, when it is split. */
export const stageParts = (ratings: StageRatings | undefined, kind: string): StagePart[] => ratings?.parts?.[kind] ?? []
/** The parts after one is changed, or removed when `next` is null. A stage left with one part is done as one again. */
export function withPart(ratings: StageRatings | undefined, kind: string, index: number, next: Partial<StagePart> | null): Record<string, StagePart[]> {
  const parts = { ...(ratings?.parts ?? {}) }
  const list = stageParts(ratings, kind).flatMap((part, at) => at !== index ? [part] : next === null ? [] : [{ ...part, ...next, ...(next.tier && next.tier !== part.tier ? { why: undefined } : {}) }])
  if (list.length > 1) parts[kind] = list; else delete parts[kind]
  return parts
}
/** Whether a kind of stage can be split: the pull request, its babysitting and the merge are each one thing. */
export const stageTakesParts = (kind: string): boolean => ['plan', 'design', 'code', 'review', 'test'].includes(kind)
/** The parts after the person splits a stage by hand, or adds a part to one already split. A stage starts as two
 *  parts on the tier the stage was on, named and briefed by the person; a split holds at most MAX_STAGE_PARTS. */
export function withNewPart(ratings: StageRatings | undefined, kind: string): Record<string, StagePart[]> {
  const parts = { ...(ratings?.parts ?? {}) }, have = stageParts(ratings, kind), tier = stageTier(kind, ratings).tier
  if (!stageTakesParts(kind) || have.length >= MAX_STAGE_PARTS) return parts
  const blank = (n: number): StagePart => ({ title: `Part ${n}`, brief: '', tier })
  parts[kind] = have.length ? [...have, blank(have.length + 1)] : [blank(1), blank(2)]
  return parts
}
/** Why a plan's parts cannot be sent yet: every part needs a name of its own and a brief. Empty when they can. */
export function partsBlocker(sessions: { title: string; stages?: string[]; parts?: Record<string, StagePart[]> }[]): string {
  for (const item of sessions) for (const kind of item.stages ?? []) {
    const parts = stageParts(item, kind)
    if (parts.length < 2) continue
    const names = parts.map(part => part.title.trim())
    if (names.some(name => !name) || parts.some(part => !part.brief.trim())) return `Give every part of the ${stageLabel(kind).toLowerCase()} stage of “${item.title.trim() || 'a pipeline'}” a name and a brief saying what it does.`
    if (new Set(names).size !== names.length) return `Two parts of the ${stageLabel(kind).toLowerCase()} stage of “${item.title.trim() || 'a pipeline'}” have the same name.`
  }
  return ''
}
/** The parts with a stage done as one again. */
export function withoutParts(ratings: StageRatings | undefined, kind: string): Record<string, StagePart[]> {
  const parts = { ...(ratings?.parts ?? {}) }
  delete parts[kind]
  return parts
}
/** One stage's tier as the dialog shows it: the tier in force, the default for its kind, whether they differ, who
 *  set it (Gaffer's assessment, the person, or nobody) and Gaffer's reason. */
export function stageTier(kind: string, ratings: StageRatings | undefined): { tier: CrewTier; standard: CrewTier; changed: boolean; by: 'gaffer' | 'you' | 'default'; why: string } {
  const standard = defaultTier(kind), tier = ratings?.tiers?.[kind] ?? standard, gaffer = ratings?.whys !== undefined && kind in ratings.whys
  return { tier, standard, changed: tier !== standard, by: gaffer ? 'gaffer' : tier !== standard ? 'you' : 'default', why: gaffer ? ratings!.whys![kind] : '' }
}
/** The ratings after the person puts a stage on a tier. Their choice replaces Gaffer's, so its reason goes; choosing
 *  the default clears the entry. */
export function withTier(ratings: StageRatings | undefined, kind: string, tier: string): Required<Pick<StageRatings, 'tiers' | 'whys' | 'parts'>> {
  const tiers = { ...(ratings?.tiers ?? {}) }, whys = { ...(ratings?.whys ?? {}) }
  delete whys[kind]
  if (isTier(tier) && tier !== defaultTier(kind)) tiers[kind] = tier; else delete tiers[kind]
  return { tiers, whys, parts: ratings?.parts ?? {} }
}
/** The stages a hand-written session gets, and the fallback when Gaffer's plan names none. */
export const DEFAULT_STAGES: StageKind[] = ['code', 'review', 'test', 'pr', 'babysit', 'merge']
export const stageLabel = (kind: string): string => STAGES.find(stage => stage.kind === kind)?.label ?? kind
/** What a stored stage is called on screen: a custom stage's own name, else its kind's label. */
export const stageName = (stage: { kind: string; name?: string }): string => stage.kind === 'custom' && stage.name ? stage.name : stageLabel(stage.kind)
/** A stage as it reads in a sentence: a built-in stage in lower case, a custom name as the person wrote it. A plain
 * string is a stage's label, lower-cased only when it is a built-in one. */
export const stageInSentence = (stage: { kind: string; name?: string } | string): string => {
  const text = typeof stage === 'string' ? stageLabel(stage) : stageName(stage)
  return STAGES.some(item => item.label === text) ? text.toLowerCase() : text
}
/** What the server calls a stored stage wherever a `stage` is sent or returned: the custom name, else the kind. */
export const stageKey = (stage: { kind: string; name?: string }): string => stage.kind === 'custom' && stage.name ? stage.name : stage.kind

/** The stage Send back starts on: the one in hand. A merge or a verify does no work again, so from there it is the code
 *  stage, else the last one that does, as the delivery review offers. */
export function sendBackStage(stages: readonly { kind: string; name?: string }[]): string {
  const inHand = stages[stages.length - 1]
  if (!inHand) return ''
  if (inHand.kind !== 'merge' && inHand.kind !== 'verify') return stageKey(inHand)
  const work = stages.filter(stage => stage.kind !== 'merge' && stage.kind !== 'verify')
  return stageKey(work.find(stage => stage.kind === 'code') ?? work[work.length - 1] ?? inHand)
}

/** The chosen stages in pipeline order, whatever order they were ticked in. Unknown kinds are dropped. */
export function orderStages(kinds: Iterable<string>): StageKind[] {
  const chosen = new Set(kinds)
  return STAGES.filter(stage => chosen.has(stage.kind)).map(stage => stage.kind)
}

/** The stages a pipeline runs, as the server gives them (`WithVerifyStage`): one with acceptance criteria gets a verify
 *  stage after the work and before a closing merge, unless it already has one or its only stage is the merge. Sent with
 *  the rest, the verify stage takes the dialog's heavy worker rather than the saved crew's. */
export function withVerify(kinds: Iterable<string>, criteria: boolean): string[] {
  const list = [...kinds]
  return criteria && !list.includes('verify') && list.some(kind => kind !== 'merge') ? [...list, 'verify'] : list
}

/** Sets or clears a per-stage custom worker override on a standard pipeline stage. */
export function withStageWorker(ratings: Pick<StageRatings, 'workers'> | undefined, kind: string, next: PlanStageWorker | null): Record<string, PlanStageWorker> {
  const workers = { ...(ratings?.workers ?? {}) }
  if (next && next.tool) workers[kind] = { tool: next.tool, model: next.model ?? '', effort: next.effort ?? '', ...(next.source ? { source: next.source } : {}) }
  else delete workers[kind]
  return workers
}
/** Sets or clears explicit skill IDs on a standard pipeline stage. Null returns to automatic skill resolution. */
export function withStageSkills(ratings: Pick<StageRatings, 'skills'> | undefined, kind: string, next: string[] | null): Record<string, string[]> {
  const skills = { ...(ratings?.skills ?? {}) }
  if (next !== null) skills[kind] = [...next]
  else delete skills[kind]
  return skills
}
/** Stable identity key for a pathway stage override, scoped to its pathway and stage identity so switching pathways or
 *  reordering stages never applies one stage's override to another. */
export const pathwayStageKey = (pathwayId: string, stage: { kind: string; name?: string }): string =>
  `${pathwayId}:${stage.kind === 'custom' ? `custom:${(stage.name ?? '').trim().toLowerCase()}` : stage.kind}`
/** Sets or clears a worker or skill override on a pathway stage for one pipeline, scoped by pathwayStageKey. */
export function withPathwayOverride(
  overrides: Record<string, PathwayStageOverride> | undefined,
  stageKey: string,
  patch: { worker?: PlanStageWorker | null; skills?: string[] | null },
): Record<string, PathwayStageOverride> {
  const out = { ...(overrides ?? {}) }
  const current: PathwayStageOverride = { ...(out[stageKey] ?? {}) }
  if ('worker' in patch) {
    if (patch.worker && patch.worker.tool) current.worker = { tool: patch.worker.tool, model: patch.worker.model ?? '', effort: patch.worker.effort ?? '', ...(patch.worker.source ? { source: patch.worker.source } : {}) }
    else delete current.worker
  }
  if ('skills' in patch) {
    if (patch.skills !== null && patch.skills !== undefined) current.skills = [...patch.skills]
    else delete current.skills
  }
  if (current.worker || current.skills !== undefined) out[stageKey] = current
  else delete out[stageKey]
  return out
}
/** Formats a pipeline's pathway stage overrides for the create/check/add API payload, resolving only overrides belonging
 *  to the given pathway and its current stages, or undefined when none apply. */
export function pathwayStageOverridesPayload(
  overrides: Record<string, PathwayStageOverride> | undefined,
  pathway: { id: string; stages: readonly { kind: string; name?: string }[] },
  sourceSupported: boolean,
  efforts: ((tool: string) => string[]) | null,
): { index: number; tool?: string; model?: string; effort?: string; provider?: string; skills?: string[] }[] | undefined {
  if (!overrides) return undefined
  const out: { index: number; tool?: string; model?: string; effort?: string; provider?: string; skills?: string[] }[] = []
  for (let index = 0; index < pathway.stages.length; index++) {
    const ov = overrides[pathwayStageKey(pathway.id, pathway.stages[index])]
    if (!ov) continue
    const row: { index: number; tool?: string; model?: string; effort?: string; provider?: string; skills?: string[] } = { index }
    if (ov.worker?.tool) {
      row.tool = ov.worker.tool
      const m = ov.worker.model.trim()
      if (m) row.model = m
      const e = ov.worker.effort ?? ''
      if (e && (!efforts || efforts(ov.worker.tool).includes(e))) row.effort = e
      const p = sourceSupported && ov.worker.tool === 'cline' ? (ov.worker.source ?? '').trim() : ''
      if (p) row.provider = p
    }
    if (ov.skills !== undefined) row.skills = [...ov.skills]
    if (row.tool || row.skills !== undefined) out.push(row)
  }
  return out.length ? out : undefined
}
/** Finds the server-resolved skills for one stage (or split stage part) from a checkGafferOutcome answer. */
/** A stage as the plan check answered it: its skills and, from controllers that send them, what it will start on. */
export type CheckedStage = { stage: string; part?: string; skills: { id: string; name: string }[]; agent?: string; model?: string; effort?: string; backups?: string[] }

/** The stage of the plan check that a stage on screen is: by its index when that is the same stage, else by name and part. */
export function checkedStage(
  planSkills: { pipelines: { title: string; stages: CheckedStage[] }[] } | null | undefined,
  pipelineIndex: number,
  stageKeyOrName: string,
  part?: string,
  stageIndex?: number,
): CheckedStage | undefined {
  const stages = planSkills?.pipelines?.[pipelineIndex]?.stages
  if (!stages?.length) return undefined
  if (stageIndex !== undefined && stages[stageIndex] && stages[stageIndex].stage === stageKeyOrName && (part === undefined || (stages[stageIndex].part ?? '') === part)) {
    return stages[stageIndex]
  }
  return stages.find(s => s.stage === stageKeyOrName && (part === undefined ? !s.part : (s.part ?? '') === part))
}

export function matchedStageSkills(
  planSkills: { pipelines: { title: string; stages: CheckedStage[] }[] } | null | undefined,
  pipelineIndex: number,
  stageKeyOrName: string,
  part?: string,
  stageIndex?: number,
): { id: string; name: string }[] {
  return checkedStage(planSkills, pipelineIndex, stageKeyOrName, part, stageIndex)?.skills ?? []
}

/** What a stage starts on beside what the person sees chosen for it. A blank choice shows the check's agent, model and
 *  effort as filled in (the defaults the person starred); a choice the check answers differently is a change, said in
 *  `changed`, so it is seen before the start. No check, or a controller that does not say, leaves the choice as it is. */
export function startsOn(chosen: { tool: string; model?: string; effort?: string }, checked: CheckedStage | undefined): { tool: string; model: string; effort: string; filled: { tool: boolean; model: boolean; effort: boolean }; changed: string } {
  const out = { tool: chosen.tool, model: chosen.model ?? '', effort: chosen.effort ?? '', filled: { tool: false, model: false, effort: false }, changed: '' }
  if (!checked?.agent) return out
  const differs: string[] = []
  for (const [key, said] of [['tool', checked.agent], ['model', checked.model ?? ''], ['effort', checked.effort ?? '']] as const) {
    if (!out[key]) { out[key] = said; out.filled[key] = !!said }
    else if (said !== out[key]) { differs.push(`${said || 'its default'} instead of ${out[key]}`); out[key] = said }
  }
  if (differs.length) out.changed = `Starts on ${differs.join(', ')}.`
  return out
}

/** A backup as it is sent with a stage. */
export type SentSpare = { tool: string; model?: string; effort?: string; provider?: string }
/** What is sent for one pipeline: each chosen stage with its tier and the agent and model of the crew member for that
 *  tier (or its own per-stage custom agent, with no tier backups). Gaffer's reason goes with a tier that is Gaffer's.
 *  A Cline stage carries its chosen billing source when the machine takes one; empty is Cline's own choice and is left out. */
export function stagePlan(kinds: Iterable<string>, crew: Crew, sourceSupported = true, ratings?: StageRatings): { kind: string; tool: string; model: string; effort?: string; provider?: string; tier: CrewTier; tierWhy?: string; tierWhyFrom?: 'work-order'; backup?: SentSpare; moreBackups?: SentSpare[]; part?: string; brief?: string; skills?: string[] }[] {
  // A split stage is sent as one entry for each part, in order, each on its own tier's agent (or per-part override).
  const entries = orderStages(kinds).flatMap(kind => { const parts = stageParts(ratings, kind); return parts.length > 1 ? parts.map(part => ({ kind, part })) : [{ kind, part: undefined as StagePart | undefined }] })
  return entries.map(({ kind, part }) => {
    const { tier, why } = part ? { tier: part.tier, why: part.why ?? '' } : stageTier(kind, ratings)
    const custom = part ? part.worker : ratings?.workers?.[kind]
    const explicitSkills = part ? part.skills : ratings?.skills?.[kind]
    const member = custom?.tool ? custom : crew[tier]
    const source = sourceSupported && member.tool === 'cline' ? (member.source ?? '').trim() : ''
    // A custom per-stage agent has no tier backup; a tier stage carries its crew's backups in the order they are tried.
    const spares: SentSpare[] = []
    if (!custom?.tool) {
      for (const one of [crew[tier].backup, ...(crew[tier].more ?? [])]) {
        if (!one?.tool || spares.length >= MAX_BACKUPS) continue
        const cline = sourceSupported && one.tool === 'cline' ? (one.source ?? '').trim() : ''
        const sent: SentSpare = { tool: one.tool, ...(one.model.trim() ? { model: one.model.trim() } : {}), ...(one.effort ? { effort: one.effort } : {}), ...(cline ? { provider: cline } : {}) }
        const same = (a: SentSpare) => a.tool === sent.tool && (a.model ?? '') === (sent.model ?? '') && (a.effort ?? '') === (sent.effort ?? '') && (a.provider ?? '') === (sent.provider ?? '')
        if (same({ tool: member.tool, ...(member.model.trim() ? { model: member.model.trim() } : {}), ...(member.effort ? { effort: member.effort } : {}), ...(source ? { provider: source } : {}) }) || spares.some(same)) continue
        spares.push(sent)
      }
    }
    return { kind, tool: member.tool, model: member.model.trim(), ...(member.effort ? { effort: member.effort } : {}), ...(source ? { provider: source } : {}), tier, ...(why ? { tierWhy: why, ...(ratings?.from === 'order' ? { tierWhyFrom: 'work-order' as const } : {}) } : {}), ...(part ? { part: part.title.trim(), brief: part.brief.trim() } : {}), ...(spares.length ? { backup: spares[0] } : {}), ...(spares.length > 1 ? { moreBackups: spares.slice(1) } : {}), ...(explicitSkills !== undefined ? { skills: [...explicitSkills] } : {}) }
  })
}

/** A plan with every effort the machine does not report left to the agent's default, on each stage and on each of its
 *  backups alike. `efforts` is null when what the machine offers is not known (it was not read, the read failed or the
 *  machine is gone): the plan is then sent as chosen, since the controller starts a stage on the agent's default effort
 *  by itself when its effort is not offered, and stripping on a guess would only lose the person's choice. */
export function withReportedEfforts<T extends { tool: string; model?: string; effort?: string; backup?: SentSpare; moreBackups?: SentSpare[] }>(plan: T[], efforts: ((tool: string, model?: string) => string[]) | null): T[] {
  if (!efforts) return plan
  const keeps = (one: { tool: string; model?: string; effort?: string }) => !one.effort || efforts(one.tool, one.model).includes(one.effort)
  const strip = <S extends { tool: string; model?: string; effort?: string }>(one: S): S => {
    if (keeps(one)) return one
    const copy = { ...one }
    delete copy.effort
    return copy
  }
  return plan.map(stage => {
    if (keeps(stage) && (!stage.backup || keeps(stage.backup)) && (stage.moreBackups ?? []).every(keeps)) return stage
    const copy = strip(stage)
    return { ...copy, ...(stage.backup ? { backup: strip(stage.backup) } : {}), ...(stage.moreBackups ? { moreBackups: stage.moreBackups.map(strip) } : {}) }
  })
}

/** How many separate agent sessions a pipeline will use: one for every stage, whatever agent and model do it. */
export function sessionCount(plan: unknown[]): number {
  return plan.length
}

/** What still comes to the person where Gaffer decides: never a merge that goes by itself, nor an approval on YOLO. */
export function stillYours(yolo: boolean, merges: boolean): string {
  const parts = [...(merges ? [] : ['merges']), ...(yolo ? [] : ['approvals'])]
  const said = `${parts.join(', ')}${parts.length ? ' and ' : ''}questions that need your own words still come to you.`
  return said[0].toUpperCase() + said.slice(1)
}
/** A run's mode: YOLO when its agents ask for no approvals and Gaffer takes its decisions, Ask me when neither, else partly. */
export function runMode(o: { yolo?: boolean; automation?: boolean }): 'yolo' | 'ask' | 'partly' {
  return o.yolo && o.automation ? 'yolo' : !o.yolo && !o.automation ? 'ask' : 'partly'
}
export const runModeLabel = (o: { yolo?: boolean; automation?: boolean }): string => ({ yolo: 'YOLO', ask: 'Ask me', partly: 'Partly YOLO' })[runMode(o)]
/** Whether a stage's agent acts without asking: its own mode, else the run's approvals, as the controller starts it. */
export const stageOnYolo = (o: { yolo?: boolean; automation?: boolean }, stage: { stageMode?: string } | undefined): boolean => stage?.stageMode ? stage.stageMode === 'yolo' : !!o.yolo

export type TrackNode = { /** Unique in the pipeline: a split stage has one node for each part. */ key: string; kind: string; /** The part's name, for one part of a split stage. */ part: string; label: string; state: 'done' | 'running' | 'waiting' | 'pending' | 'failed'; tool: string; model: string; effort: string; source?: string; summary: string; /** Why the stage ran on its backup instead of its first choice; empty when it did not. */ balanced: string; /** Another model took over after a usage limit, rather than a backup for a low plan. */ usageFailover: boolean; /** The effort chosen for the stage when its agent did not offer it, so it started on `effort` (the nearest lower level offered) or, with that empty, on the agent's default; empty when nothing was dropped. */ effortNotOffered: string; moved: boolean; /** Gaffer closed the stage itself, on an outcome whose decisions it was given. */ auto: boolean; /** The agent that controls the outcome moved it on. */ controller: boolean; /** GitHub had already merged it, so the merge stage started nothing. */ merged: boolean; choice: StageChoice | null; /** The tier's name, empty for a stage with none, and the reason for it: Gaffer's assessment, or the work order's where `tierWhyFrom` says so. */ tier: string; tierWhy: string; tierWhyFrom: '' | 'work-order'; /** Why it did not move up a tier when it was sent back; empty when it moved, or would not have. */ tierHeld: string }
type ChosenStage = { tool: string; model?: string; effort?: string; effortNotOffered?: string; tier?: string; tierWhy?: string; tierWhyFrom?: string; tierHeld?: string; balanced?: string; usageFailover?: boolean; appliedModel?: string; appliedEffort?: string; choiceCheck?: string; choiceNote?: string }
type PipelinePiece = { state: string; note?: string; gafferUntil?: number; mergeHeldSince?: number; unsureRequest?: string; sessionId?: string; sessionState?: string; stage?: number; stages?: (ChosenStage & { kind: string; part?: string; provider?: string; state: string; summary?: string; closedBy?: string })[] }

/** Whether a stage's agent, model and effort were applied, as the controller read it back from the machine. */
export type StageChoice = { tone: 'good' | 'bad' | 'idle'; label: string; text: string }
/** What the page says about a stage's choice. The stage's own agent, model and effort are what was asked for; this is
 *  what its session was found to be on. Nothing is said for a stage that has not been checked: a stage yet to start,
 *  or one that ran before the controller made the check. */
export function stageChoice(stage: ChosenStage | undefined): StageChoice | null {
  if (!stage?.choiceCheck) return null
  if (stage.choiceCheck === 'mismatch') return { tone: 'bad', label: 'Not as chosen', text: stage.choiceNote || 'The session is not on what was chosen for this stage.' }
  if (stage.choiceCheck === 'unchecked') return { tone: 'idle', label: 'Not checked', text: stage.choiceNote || 'reet could not read back what this session is running.' }
  const on = [stage.appliedModel || 'model not reported', stage.appliedEffort ? `${stage.appliedEffort} effort` : ''].filter(Boolean).join(' · ')
  // The effort chosen was not offered by the agent, so the stage started on the nearest lower level it offers, or on its
  // default: that is as asked, and says why.
  if (stage.effortNotOffered) {
    const why = stage.choiceNote || `You chose the effort ${stage.effortNotOffered}; the agent does not offer it for this model here, so the session was started on ${stage.effort ? `${stage.effort}, the nearest level it offers` : 'the agent\'s default effort'}.`
    const reported = [stage.appliedModel, stage.appliedEffort ? `${stage.appliedEffort} effort` : ''].filter(Boolean).join(' · ')
    return { tone: 'good', label: 'Confirmed', text: [why, reported && `The session reports ${reported}.`, !stage.model && 'The model was left to the agent.'].filter(Boolean).join(' ') }
  }
  // A model or effort left to the agent has nothing to be compared with, so what it turned out to be is the news.
  const left = [!stage.model && 'model', !stage.effort && stage.appliedEffort && 'effort'].filter(Boolean).join(' and ')
  return { tone: 'good', label: 'Confirmed', text: left ? `The session is on ${on}. The ${left} ${left.includes(' and ') ? 'were' : 'was'} left to the agent.` : `The session is on ${on}, as chosen.` }
}
/** A pipeline's stages as the page draws them. The stage in hand shows the pipeline's own state: running, waiting on the person (an uncertain launch too), or failed. */
export function track(piece: PipelinePiece): TrackNode[] {
  const at = piece.stage ?? 0
  return (piece.stages ?? []).map((stage, index) => {
    let state: TrackNode['state'] = stage.state === 'done' ? 'done' : 'pending'
    if (index === at && stage.state !== 'done') {
      // A launch reet could not confirm waits on the person to check it, not as a failure.
      if (piece.state === 'delivery_review' && piece.gafferUntil && !gafferOff(piece.note)) state = 'running'
      else if (piece.mergeHeldSince || piece.state === 'ready_to_merge' || piece.state === 'delivery_review' || piece.unsureRequest && (piece.state === 'failed' || piece.state === 'unfollowed') || piece.state === 'unfollowed' && !!piece.sessionId && piece.sessionState === 'running') state = 'waiting'
      else if (['failed', 'unfollowed', 'cancelled'].includes(piece.state)) state = 'failed'
      else if (['following', 'starting', 'advancing'].includes(piece.state)) state = 'running'
    }
    // A stage the person moved on was closed on their word, not on Gaffer's review of it.
    return { key: `${stage.kind}:${index}`, kind: stage.kind, part: stage.part ?? '', label: stage.part ? `${stageName(stage)}: ${stage.part}` : stageName(stage), state, tool: stage.tool, model: stage.model ?? '', effort: stage.effort ?? '', choice: stageChoice(stage), tier: stage.tier ? tierLabel(stage.tier) : '', tierWhy: stage.tierWhy ?? '', tierWhyFrom: stage.tierWhy && stage.tierWhyFrom === 'work-order' ? 'work-order' : '', tierHeld: stage.tierHeld ?? '', source: stage.provider, summary: stage.summary ?? '', balanced: stage.balanced ?? '', usageFailover: !!stage.usageFailover, effortNotOffered: stage.effortNotOffered ?? '', moved: stage.state === 'done' && (stage.closedBy === 'person' || stage.closedBy === 'chat'), auto: stage.state === 'done' && stage.closedBy === 'auto', controller: stage.state === 'done' && stage.closedBy === 'controller', merged: stage.state === 'done' && stage.closedBy === 'github' }
  })
}

/** Whether a delivery that was Gaffer's says that remote sessions are switched off, from the note's first words: nobody
 *  can decide it until they are on. `gafferOffNote` in internal/gaffer/outcome_verify.go. */
export const gafferOff = (note: string | undefined): boolean => (note ?? '').startsWith('Delivery review. Remote sessions are disabled on this controller')
/** What such a delivery is called in place of "Waiting for checks". */
export const REMOTE_OFF = 'Remote sessions off'
/** One word for where a pipeline stands, for its badge. */
export function pipelineStatus(piece: { state: string; note?: string; gafferUntil?: number; mergeHeldSince?: number; sessionState?: string; unsureRequest?: string }, attention: boolean): { label: string; tone: 'good' | 'busy' | 'you' | 'bad' | 'idle' } {
  if (sessionLost(piece)) return { label: 'Needs you', tone: 'you' }
  if (piece.state === 'delivery_review' && gafferOff(piece.note)) return { label: REMOTE_OFF, tone: 'idle' }
  if (piece.state === 'delivery_review' && piece.gafferUntil) return { label: 'Waiting for checks', tone: 'busy' }
  if (piece.state === 'delivery_review') return { label: 'Delivery review', tone: 'you' }
  if (piece.state === 'ready_to_merge') return { label: 'Ready to merge', tone: 'you' }
  if (piece.mergeHeldSince) return { label: 'Merge waiting', tone: 'you' }
  if (piece.state === 'done') return { label: 'Done', tone: 'good' }
  if (piece.unsureRequest && (piece.state === 'failed' || piece.state === 'unfollowed')) return { label: 'Not sure it started', tone: 'you' }
  if (piece.state === 'failed' || piece.state === 'cancelled') return { label: 'Not started', tone: 'bad' }
  if (piece.state === 'unfollowed' && piece.sessionState === 'running') return { label: 'Not followed', tone: 'you' }
  if (piece.state === 'unfollowed') return { label: 'Stopped', tone: 'bad' }
  if (attention) return { label: 'Needs you', tone: 'you' }
  if (piece.state === 'waiting') return { label: 'Queued', tone: 'idle' }
  return { label: 'Running', tone: 'busy' }
}

/** Whether a pipeline is at its merge with nothing asked for yet, so it can still be sent back. As the controller's `HeldAtMerge`. */
export const mergeHeld = (record: { state: string }, piece: { state: string; stage?: number; stages?: { kind: string }[]; sessionId?: string; unsureRequest?: string }) =>
  record.state === 'starting' && (piece.state === 'starting' || piece.state === 'waiting') && piece.stages?.[piece.stage ?? 0]?.kind === 'merge' && !piece.sessionId && !piece.unsureRequest

/** A pipeline that is still followed but whose session was ended or removed: nothing can move it but the person. */
export const sessionLost = (piece: { state: string; sessionState?: string }) => piece.state === 'following' && (piece.sessionState === 'ended' || piece.sessionState === 'gone')
export const SESSION_ENDED_WHY = 'This stage’s session was ended, so nothing is working on it. What it committed is still in the pipeline’s folder and branch.'

/** An outcome is finished when it is not starting sessions and no pipeline is moving. Only a finished one can be put away. */
export function outcomeFinished(record: { state: string; sessions: { state: string }[] }): boolean {
  return record.state !== 'starting' && !record.sessions.some(piece => ['following', 'starting', 'advancing', 'waiting', 'delivery_review', 'ready_to_merge'].includes(piece.state))
}

/** A pipeline is finished when nothing is moving in it: it is done, stopped or failed, so it may be put away on its own. */
export function pipelineFinished(piece: { state: string }): boolean {
  return !['following', 'starting', 'advancing', 'waiting', 'delivery_review', 'ready_to_merge'].includes(piece.state)
}

// Usage. reet knows what Gaffer's own model used: each finished stage keeps its count, and the stage in hand reads its
// live goal. It does not know what the working agents used, and it attaches no price to any of it.
export type Usage = { tokens: number; reviews: number; reported: boolean }
type UsageStage = { reviews?: number; inputTokens?: number; outputTokens?: number; usageReported?: boolean; state?: string }
type UsageGoal = { usedReviews: number; inputTokens: number; outputTokens: number; usageReported: boolean }
/** What Gaffer has used on one pipeline: its finished stages plus the goal in hand. `reported` is false when any part gave no token count. */
export function pipelineUsage(piece: { stages?: UsageStage[] }, goal?: UsageGoal): Usage {
  const out: Usage = { tokens: 0, reviews: 0, reported: true }
  let counted = false
  for (const stage of piece.stages ?? []) {
    if (stage.state !== 'done' || !stage.reviews) continue
    counted = true
    out.reviews += stage.reviews
    out.tokens += (stage.inputTokens ?? 0) + (stage.outputTokens ?? 0)
    if (!stage.usageReported) out.reported = false
  }
  if (goal && goal.usedReviews > 0) {
    counted = true
    out.reviews += goal.usedReviews
    out.tokens += goal.inputTokens + goal.outputTokens
    if (!goal.usageReported) out.reported = false
  }
  if (!counted) out.reported = false
  return out
}

/** The same across an outcome, with the report Gaffer was asked for, if any. */
export function outcomeUsage(pieces: Usage[], report?: { inputTokens: number; outputTokens: number; usageReported: boolean }): Usage {
  const out: Usage = { tokens: 0, reviews: 0, reported: pieces.some(piece => piece.reviews > 0) || !!report }
  for (const piece of pieces) {
    out.tokens += piece.tokens; out.reviews += piece.reviews
    if (piece.reviews > 0 && !piece.reported) out.reported = false
  }
  if (report) { out.tokens += report.inputTokens + report.outputTokens; if (!report.usageReported) out.reported = false }
  return out
}

/** Tokens as the page shows them: a count when the provider reported one for everything counted, otherwise said plainly. */
export function tokensText(usage: Usage): string {
  if (!usage.reviews && !usage.tokens) return 'None yet'
  return usage.reported ? usage.tokens.toLocaleString('en-GB') : usage.tokens ? `${usage.tokens.toLocaleString('en-GB')}+ (not all reported)` : 'Not reported'
}

/** How long a goal still follows for, in words. */
/** How long ago something happened, in the page's short form. Empty when the time is not known. */
export function ago(at: number | undefined, now: number): string {
  if (!at) return ''
  const minutes = Math.floor((now - at) / 60000)
  if (minutes < 1) return 'under a minute'
  if (minutes < 60) return `${minutes} min`
  const hours = Math.floor(minutes / 60)
  return hours < 48 ? `${hours} h ${minutes % 60} min` : `${Math.floor(hours / 24)} days`
}

/** What the stage in hand's agent last reported doing, and for how long it has been quiet. `quiet` marks an agent that
 *  says it is working but has shown nothing for a quarter of an hour, or that is idle. */
/** What a move-on confirmation says first when the stage's agent ended its turn with work still running. */
export function heldStops(agent: string, heldSince: number | undefined, now: number): string {
  const minutes = heldSince ? Math.floor(Math.max(0, now - heldSince) / 60_000) : -1
  const ended = minutes < 0 ? '' : minutes < 1 ? ' (turn ended just now)' : ` (turn ended ${minutes} min ago)`
  return `${agent.charAt(0).toUpperCase()}${agent.slice(1)} still has work running${ended}; moving on stops it.`
}

// How long reet waits for held work before it stops waiting: terminalproto.BackgroundHoldLimit, as in sessionStatus.ts.
const HOLD_MS = 30 * 60_000

export function agentActivity(stage: { agentState?: string; agentActiveAt?: number; agentHeldSince?: number } | undefined, now: number): { text: string; quiet: boolean } {
  if (!stage?.agentState && !stage?.agentActiveAt) return { text: '', quiet: false }
  const since = ago(stage.agentActiveAt, now), minutes = stage.agentActiveAt ? Math.floor((now - stage.agentActiveAt) / 60000) : 0
  const names: Record<string, string> = { working: 'Working', background: 'Working in the background', waiting: 'Waiting for you', idle: 'Idle', finished: 'Finished', failed: 'Stopped', cancelled: 'Cancelled', unwatched: 'Stopped waiting' }
  const name = names[stage.agentState ?? ''] ?? 'Not reported'
  // Held work says when reet stops waiting for it rather than going quiet; a stopped wait needs a look.
  if (stage.agentState === 'background') {
    const left = Math.floor(((stage.agentHeldSince || stage.agentActiveAt || now - HOLD_MS) + HOLD_MS - now) / 60_000)
    return { text: `${name} · ${left < 1 ? 'stops waiting soon' : `stops waiting in ${left} min`}`, quiet: false }
  }
  if (stage.agentState === 'unwatched') return { text: `${name} · work may still be running`, quiet: true }
  return { text: since ? `${name} · last active ${since} ago` : name, quiet: stage.agentState === 'idle' || (stage.agentState === 'working' && minutes >= 15) }
}

export function timeLeft(expiresAt: number, now: number): string {
  const minutes = Math.floor((expiresAt - now) / 60000)
  if (minutes <= 0) return 'Ended'
  if (minutes < 60) return `${minutes} min`
  const hours = Math.floor(minutes / 60)
  return hours < 48 ? `${hours} h ${minutes % 60} min` : `${Math.floor(hours / 24)} days`
}

// Which sessions belong to a Factory pipeline, so Home and the session lists can say so. Every stage's session is
// included: a finished stage's session is still part of the pipeline it worked on.
export type FactoryMember = { outcomeId: string; objective: string; pipeline: string; stage: string; step: number; steps: number; current: boolean; /** The pipeline is still being worked on in this session: ending it stops the pipeline. */ working: boolean; key: string; /** The agent that controls the outcome, when an outside one does. */ controller?: string; controllerClient?: string }
type MemberStage = { kind: string; name?: string; sessionId?: string }
type MemberPiece = { key?: string; state?: string; title: string; sessionId?: string; stage?: number; stages?: MemberStage[] }
export function factoryMembers(records: { id: string; objective: string; controllerId?: number; controllerName?: string; controllerClient?: string; sessions: MemberPiece[] }[]): Map<string, FactoryMember> {
  const out = new Map<string, FactoryMember>()
  for (const record of records) for (const piece of record.sessions) {
    const stages = piece.stages ?? []
    const moving = ['following', 'starting', 'advancing', 'delivery_review', 'ready_to_merge'].includes(piece.state ?? 'following')
    const base = { outcomeId: record.id, objective: record.objective, pipeline: piece.title, steps: stages.length, key: piece.key ?? '', ...(record.controllerId ? { controller: record.controllerName || 'Your agent', ...(record.controllerClient ? { controllerClient: record.controllerClient } : {}) } : {}) }
    // Later stages that keep one session overwrite earlier ones, so a session shows the latest stage it is doing.
    stages.forEach((stage, index) => { if (stage.sessionId && index <= (piece.stage ?? 0)) out.set(stage.sessionId, { ...base, stage: stageName(stage), step: index + 1, current: index === (piece.stage ?? 0), working: moving && stage.sessionId === piece.sessionId }) })
    if (piece.sessionId && !out.has(piece.sessionId)) out.set(piece.sessionId, { ...base, stage: '', step: 0, current: true, working: moving })
  }
  return out
}
/** The sessions of stages the Factory has finished with: an earlier stage's, or any stage of a pipeline that is no longer
 *  being worked on. Their pipeline's own item says what became of them, so Home and the session lists leave them out. */
export function finishedFactorySessions(members: ReadonlyMap<string, FactoryMember>): Set<string> {
  const out = new Set<string>()
  for (const [id, member] of members) if (!member.working) out.add(id)
  return out
}
/** The sessions with the Factory-finished ones taken out. With nothing known of the Factory, every session stays. */
export function offFinishedFactory<T extends { id: string }>(sessions: readonly T[], members: ReadonlyMap<string, FactoryMember>): T[] {
  const finished = finishedFactorySessions(members)
  return finished.size ? sessions.filter(session => !finished.has(session.id)) : [...sessions]
}
/** What stopping a session does to a Factory outcome whose pipeline still works in it. */
export type FactorySessionEndMode = 'leave' | 'archive' | 'delete'
/** The system default: stopping a pipeline's session stops following the outcome and deletes it. */
export const FACTORY_SESSION_END_DEFAULT: FactorySessionEndMode = 'delete'
/** A saved preference, or the system default when it is not one of the known choices. */
export function factorySessionEndModeOf(value: unknown): FactorySessionEndMode {
  return value === 'leave' || value === 'archive' || value === 'delete' ? value : FACTORY_SESSION_END_DEFAULT
}
/** The end request's `factoryOutcome`: '' when the outcome is left alone. */
export function factorySessionEndRequest(mode: FactorySessionEndMode): string {
  return mode === 'leave' ? '' : mode
}
/** What ending, or removing, a session costs a pipeline that is still working in it. '' when it costs nothing. */
export function factoryEndWarning(member: FactoryMember | undefined, removing = false): string {
  if (!member?.working) return ''
  const what = member.stage ? `the ${stageInSentence(member.stage)} stage of the Factory pipeline “${member.pipeline}”` : `the Factory pipeline “${member.pipeline}”`
  return removing
    ? `This session is doing ${what}. Removing it leaves that pipeline with nothing working on it. The session stays in history while the pipeline still works in its worktree.`
    : `This session is doing ${what}. Ending it leaves that pipeline with nothing working on it, so choose below what happens to the outcome.`
}
/** The outside agent at work in a session: the one controlling its Factory outcome, else the one that last sent it an
 *  instruction. `client` is the app it connected as. Undefined when no outside agent is. */
export function sessionAgent(member: FactoryMember | undefined, session: { drivenBy?: string; drivenByClient?: string }): { name: string; client?: string } | undefined {
  if (member?.controller) return { name: member.controller, client: member.controllerClient }
  return session.drivenBy ? { name: session.drivenBy, client: session.drivenByClient } : undefined
}
/** "Factory · Plan 1 of 8", or "Factory" for a session with no stages. */
export function factoryBadge(member: FactoryMember): string {
  return member.step ? `Factory · ${member.stage} ${member.step} of ${member.steps}` : 'Factory'
}

// What the working agents report using. An agent says how many tokens a turn took and how full its context window is;
// reet adds the turns up per stage and attaches no price. An agent that reports nothing is said to, never shown as zero.
type AgentStage = { tool: string; state?: string; agentInputTokens?: number; agentOutputTokens?: number; agentCachedTokens?: number; agentUsageReported?: boolean; earlierInputTokens?: number; earlierOutputTokens?: number; earlierCachedTokens?: number; contextUsed?: number; contextSize?: number }
export type AgentUsage = { tokens: number; cached: number; reported: boolean }
/** This attempt and the earlier ones of a stage done again. */
const stageTokens = (stage: AgentStage) => (stage.agentInputTokens ?? 0) + (stage.agentOutputTokens ?? 0) + (stage.earlierInputTokens ?? 0) + (stage.earlierOutputTokens ?? 0)
const stageCached = (stage: AgentStage) => (stage.agentCachedTokens ?? 0) + (stage.earlierCachedTokens ?? 0)
/** Input and output tokens the agents of one pipeline reported, with cached tokens counted apart. */
export function pipelineAgentUsage(piece: { stages?: AgentStage[] }): AgentUsage {
  const out: AgentUsage = { tokens: 0, cached: 0, reported: false }
  for (const stage of piece.stages ?? []) {
    if (!stage.agentUsageReported) continue
    out.reported = true; out.tokens += stageTokens(stage); out.cached += stageCached(stage)
  }
  return out
}
/** The same across an outcome, split by agent, largest first. */
export function outcomeAgentUsage(pieces: { stages?: AgentStage[] }[]): { total: AgentUsage; byAgent: { tool: string; tokens: number; name?: string }[] } {
  const total: AgentUsage = { tokens: 0, cached: 0, reported: false }, by = new Map<string, number>()
  let earlier = 0
  for (const piece of pieces) for (const stage of piece.stages ?? []) {
    if (!stage.agentUsageReported) continue
    total.reported = true; total.tokens += stageTokens(stage); total.cached += stageCached(stage)
    // Earlier attempts may have been another agent's, so they are no agent's row.
    const before = (stage.earlierInputTokens ?? 0) + (stage.earlierOutputTokens ?? 0)
    earlier += before
    by.set(stage.tool, (by.get(stage.tool) ?? 0) + stageTokens(stage) - before)
  }
  const byAgent: { tool: string; tokens: number; name?: string }[] = [...by].map(([tool, tokens]) => ({ tool, tokens })).sort((a, b) => b.tokens - a.tokens || a.tool.localeCompare(b.tool))
  if (earlier > 0) byAgent.push({ tool: '', name: 'Earlier attempts', tokens: earlier })
  return { total, byAgent }
}
/** A token count in a few characters: 1,234, 12k, 1.2M. */
export const compactTokens = (n: number): string => n >= 999_500 ? `${(n / 1_000_000).toFixed(n >= 10_000_000 ? 0 : 1)}M` : n >= 10_000 ? `${Math.round(n / 1000)}k` : n.toLocaleString('en-GB')
const compact = compactTokens
export function agentTokensText(usage: AgentUsage): string {
  if (!usage.reported) return 'Not reported'
  return usage.cached ? `${compact(usage.tokens)} · ${compact(usage.cached)} cached` : compact(usage.tokens)
}
/** How much of the agent's context window is left, for the stage in hand. '' when the agent has not said. */
export function contextLeft(stage: AgentStage | undefined): { text: string; low: boolean } {
  const size = stage?.contextSize ?? 0
  if (!stage || size <= 0) return { text: '', low: false }
  const left = Math.max(0, size - Math.min(size, stage.contextUsed ?? 0)), percent = Math.round(left / size * 100)
  return { text: `${percent}% · ${compact(left)} of ${compact(size)}`, low: percent <= 15 }
}

/** An objective can run to paragraphs; a title, a notice or a list row names it in a line. */
export const short = (text: string): string => { const line = text.replace(/\s+/g, ' ').trim(); return line.length > 80 ? `${line.slice(0, 79)}…` : line }

/** The id of a pipeline's card on the Factory page, so Home and other pages can link straight to it. */
export const pipelineAnchor = (outcomeId: string, key: string): string => `pipeline-${outcomeId}-${key}`

/** The id of a pipeline's delivery review card on the Factory page. */
export const deliveryAnchor = (outcomeId: string, key: string): string => `delivery-${outcomeId}-${key}`
/** The Factory page opened on one pipeline with its delivery review in view and focused. */
export const deliveryHref = (outcomeId: string, key: string): string => `/factory?pipeline=${encodeURIComponent(`${outcomeId}.${key}`)}&review=1`

export type NeedChoice = { id: 'review' | 'answer' | 'retry' | 'again' | 'tell' | 'move' | 'budget' | 'open' | 'backup' | 'replace-worker' | 'restart' | 'ask-me' | 'stop' | 'merge' | 'control' | 'controller-prompt' | 'check-launch' | 'follow-again' | 'stop-worker' | 'start-anyway' | 'start-next' | 'stop-waiting'; label: string; primary?: boolean; /** The choice to take unless the person knows better: Gaffer's, when its review advised, else the usual one. */ recommended?: boolean }
/** Who recommends the first choice and why. `text` is the instruction Gaffer would give the agent. */
export type NeedRecommend = { by: 'gaffer' | 'default'; label: string; why: string; text?: string }
/** `problem` is a need that came from something going wrong (a review that did not finish), so a card marks it as one. */
/** `evidence` is what a stop rests on and how old it is, drawn as a line of its own under `why`. */
export type Need = { why: string; choices: NeedChoice[]; recommend?: NeedRecommend; problem?: boolean; evidence?: NeedEvidence }
/** Gaffer's advice on a stage its review brought back: one of the person's choices, and why. */
export type GoalAdvice = { choice: string; why: string; text?: string }
/** How many decisions Gaffer may take on one stage of an outcome whose decisions it was given. */
export const MAX_STAGE_DECISIONS = 3
/** Puts the recommended choice first and marks it. With one choice there is nothing to recommend. */
function recommend(why: string, choices: NeedChoice[], advice?: GoalAdvice): Need {
  if (choices.length < 2) return { why, choices }
  const advised = advice?.why ? choices.find(choice => choice.id === advice.choice) : undefined
  const first = advised ?? choices[0]
  const ordered = [first, ...choices.filter(choice => choice !== first)].map((choice, index) => ({ id: choice.id, label: choice.label, ...(index === 0 ? { primary: true, recommended: true } : {}) }))
  return { why, choices: ordered, recommend: advised ? { by: 'gaffer', label: first.label, why: advice!.why, ...(advice!.text ? { text: advice!.text } : {}) } : { by: 'default', label: first.label, why: '' } }
}
/** What the person can do about a pipeline whose session was ended or removed under it. `gone` is a session that was
 *  removed from history, which cannot be opened. */
export function sessionEndedChoices(last: boolean, gone: boolean): Need {
  const choices: NeedChoice[] = [{ id: 'restart', label: 'Run this stage again in a new session', primary: true }, { id: 'move', label: last ? 'Finish this stage' : 'Move to next stage' }, { id: 'stop', label: 'Stop following this outcome' }]
  if (!gone) choices.push({ id: 'open', label: 'Read the ended session' })
  return recommend(SESSION_ENDED_WHY, choices)
}
/** The controller's note on a goal whose session, provider or grants are no longer the ones it was set on. Only the
 *  person can allow them again, so Gaffer takes no decision on it. */
export const GOAL_ACCESS_NOTE = 'Session access, provider or sharing permission changed. Review before resuming.'
type NeedGoal = { state: string; note: string; waitingOnWorker?: boolean; reviewFailed?: boolean; noStep?: boolean; advice?: GoalAdvice }
/** The controller's note on a review that did not complete, said for the card: what went wrong, then that nothing retries
 *  it. The note's own advice to "resume the goal" is the Try the review again button here. */
const reviewFailedWhy = (note: string): string => {
  const reason = /^Gaffer’s review did not complete \([^)]*\):\s*([\s\S]*?)\s*It will not be repeated automatically/.exec(note)?.[1]
  return reason ? `Gaffer’s review of this stage did not finish: ${reason} It will not run again by itself.` : note
}
/** What a pipeline that needs the person is waiting for, in one sentence, and the things they can do about it as
 *  buttons, the most likely first. `last` is whether the stage in hand is the pipeline's last. */
export function needsYou(goal: NeedGoal, reason: string | undefined, last: boolean): Need {
  const move: NeedChoice = { id: 'move', label: last ? 'Finish this stage' : 'Move to next stage' }
  // The way out when the stage's agent is stuck in a session that is still open: asked for with a confirmation.
  const restart: NeedChoice = { id: 'restart', label: 'Restart stage…' }
  if (goal.waitingOnWorker) return { why: 'The agent is waiting for your answer or approval. Gaffer carries on by itself once you have answered.', choices: [{ id: 'answer', label: 'Open the session to answer', primary: true }] }
  if (goal.reviewFailed) return { ...recommend(reviewFailedWhy(goal.note), [{ id: 'retry', label: 'Try the review again', primary: true }, { id: 'tell', label: 'Tell the agent…' }, move, restart, { id: 'open', label: 'Open the session' }]), problem: true }
  if (goal.state === 'limit') return recommend(goal.note || 'This stage used its review budget or its time.', [{ id: 'budget', label: 'Give it a new budget', primary: true }, move])
  // A review the provider declined to answer chose nothing either, and its note says why.
  if (goal.noStep) return recommend(goal.note.startsWith('The provider declined') ? goal.note.replace('resume the goal to have', 'have') : 'Gaffer reviewed this and chose no next step, so it stopped. Nothing in particular is being asked of you.', [{ id: 'again', label: 'Have Gaffer look again', primary: true }, { id: 'tell', label: 'Tell the agent…' }, move, restart, { id: 'open', label: 'Open the session' }])
  // The controller's notes say "resume the goal"; the button here is Have Gaffer look again.
  return recommend((reason || goal.note || 'Gaffer brought this back to you.').replace(/\bresume the goal\b/g, 'have Gaffer look again'), [{ id: 'again', label: 'Have Gaffer look again', primary: true }, { id: 'tell', label: 'Tell the agent…' }, move, restart, { id: 'open', label: 'Open the session' }], goal.advice)
}
/** The pipeline's own note when it came back to review after it had been accepted: the work changed under the acceptance. */
export const CHANGED_AFTER_ACCEPT = 'Delivery review. The work changed after you accepted it'
export const changedAfterAccept = (note: string | undefined): boolean => (note ?? '').startsWith(CHANGED_AFTER_ACCEPT)
/** What a pipeline in delivery review says about itself from the outcome list alone, with no read of the machine:
 *  "Delivery review · 3 criteria", and how often it has already been sent back. */
export function deliveryWhy(piece: { criteria?: readonly unknown[]; deliveries?: readonly { decision: string }[]; note?: string }): string {
  const count = piece.criteria?.length ?? 0, back = (piece.deliveries ?? []).filter(d => d.decision === 'send_back').length
  return ['Delivery review', changedAfterAccept(piece.note) ? 'changed after you accepted it' : '', `${count} ${count === 1 ? 'criterion' : 'criteria'}`, back ? `sent back ${back === 1 ? 'once' : back === 2 ? 'twice' : `${back} times`} before` : ''].filter(Boolean).join(' · ')
}
type WaitingPiece = { key: string; title: string; state: string; gafferUntil?: number; note?: string; criteria?: readonly unknown[]; deliveries?: readonly { decision: string }[]; conversationId?: string; sessionId?: string; sessionState?: string; stage?: number; stages?: { kind: string; name?: string; tool?: string; model?: string; first?: { tool: string; model?: string }; usageFailover?: boolean; backup?: { tool: string }; moreBackups?: { tool: string }[]; nextUsageBackup?: string; nextUsageBackupState?: string; nextUsageBackupLacks?: string[] }[] }
const TOOL_WORDS: Record<string, string> = { claude: 'Claude Code', codex: 'Codex', opencode: 'OpenCode', cline: 'Cline', antigravity: 'Google Antigravity (AGY)', copilot: 'GitHub Copilot' }
/** An agent and its model as the controller words a backup: "OpenCode (paid/backup)". */
const agentWords = (agent: { tool?: string; model?: string } | undefined): string => agent?.tool ? `${TOOL_WORDS[agent.tool] ?? agent.tool}${agent.model ? ` (${agent.model})` : ''}` : ''
/** What happened when a stage's worker reached its usage limit, from the stage's own record, and what each choice does. */
export function usageLimitWhy(stage: NonNullable<WaitingPiece['stages']>[number]): string {
  const ran = agentWords(stage), first = agentWords(stage.first), where = `on the ${stageInSentence(stage)} stage`
  const none = `${stage.backup?.tool || stage.moreBackups?.length ? 'No backup is left for this stage' : 'No backup is saved for this stage'}; choose another model to carry on in the same folder and branch.`
  const carry = 'Either choice carries on in the same folder and branch.'
  // The saved backup is only called "the backup" when its machine lists its agent; one that was not checked is "saved",
  // and one the machine lacks is not offered, because nothing else is tried in its place.
  const spare = stage.nextUsageBackup, lacks = stage.nextUsageBackupLacks ?? []
  const backup = !spare ? none
    : stage.nextUsageBackupState === 'unavailable' ? `${spare} is not set up on this stage’s machine, so it cannot be used now; choose another model to carry on in the same folder and branch.`
    : lacks.length ? `${new Intl.ListFormat('en-GB').format(lacks)} ${lacks.length === 1 ? 'is' : 'are'} not set up on this stage’s machine, so the next backup is ${spare}. ${carry}`
    : stage.nextUsageBackupState === 'available' ? `The backup is ${spare}. ${carry}`
    : `The saved backup is ${spare}. ${carry}`
  // The buttons say what each choice does; this says what happened. usageFailover is also set when the person chose the
  // other model, and there can be a third stop: say only what is always true.
  return [
    ran ? `${ran} reached its usage limit ${where}.` : `The worker reached its usage limit ${where}.`,
    stage.usageFailover && `Another model already took over on this stage after a usage limit${first ? `; it started on ${first}` : ''}.`,
    backup,
  ].filter(Boolean).join(' ')
}
/** One decision an outcome is waiting on the person for: which pipeline and stage, why, and the choices, recommended first. */
export type WaitingDecision<P> = { piece: P; stage: string; need: Need; kind: 'ended' | 'goal' | 'merge' | 'delivery' | 'usage_limit' }
/** Every decision an outcome is waiting on the person for, in pipeline order: a stage Gaffer brought back or that used
 *  its budget, a stage whose session ended, and a merge that waits for approval. */
export function waitingDecisions<P extends WaitingPiece>(record: { sessions: P[] }, goals: Map<string, { attention: boolean; reason?: string; goal: NeedGoal; workerUsageLimited?: boolean; workerUsageLimitedAt?: number }>): WaitingDecision<P>[] {
  const out: WaitingDecision<P>[] = []
  for (const piece of record.sessions) {
    const stages = piece.stages ?? [], at = Math.min(piece.stage ?? 0, Math.max(stages.length - 1, 0))
    const stage = stages.length ? stageName(stages[at]) : '', last = (piece.stage ?? 0) >= stages.length - 1
    const goal = piece.conversationId ? goals.get(piece.conversationId) : undefined
    if (sessionLost(piece)) out.push({ piece, stage, kind: 'ended', need: sessionEndedChoices(last, piece.sessionState === 'gone') })
    else if (piece.state === 'delivery_review' && piece.gafferUntil) continue // Gaffer waits for GitHub's checks: nothing is asked of the person yet.
    else if (piece.state === 'delivery_review') out.push({ piece, stage, kind: 'delivery', need: recommend(deliveryWhy(piece), [{ id: 'review', label: 'Review delivery' }, { id: 'open', label: 'Open the session' }]) })
    else if (piece.state === 'ready_to_merge') out.push({ piece, stage, kind: 'merge', need: recommend(piece.note?.startsWith('Merge held.') ? piece.note : 'Ready to merge. Nothing merges until you approve it.', [{ id: 'merge', label: 'Approve the merge…' }, { id: 'open', label: 'Open the session' }]) })
    else if (goal && pipelineStatus(piece, goal.attention).label === 'Needs you') {
      // A worker that waits for an approval is answered first: its recovery is only suggested once it asks for nothing.
      if (goal.workerUsageLimited && !goal.goal.waitingOnWorker) {
        const spare = stages[at]?.nextUsageBackup, state = stages[at]?.nextUsageBackupState
        const backup = !!spare && state !== 'unavailable'
        const replace: NeedChoice = { id: 'replace-worker', label: 'Choose another model…', primary: !backup, recommended: !backup }
        const why = stages[at] ? usageLimitWhy(stages[at]) : ''
        const evidence: NeedEvidence = { source: 'the worker’s own status report', at: goal.workerUsageLimitedAt ?? 0, backup: !spare ? '' : state === 'available' || state === 'unavailable' ? state : 'unverified' }
        const need: Need = !stages[at]
          ? { why: goal.reason || goal.goal.note, choices: [{ id: 'open', label: 'Open worker session', primary: true } satisfies NeedChoice] }
          : backup
            ? { ...recommend(why, [{ id: 'backup', label: 'Continue with the backup' }, replace]), evidence }
            : { why, choices: [replace], evidence }
        out.push({ piece, stage, kind: 'usage_limit', need })
      } else out.push({ piece, stage, kind: 'goal', need: needsYou(goal.goal, goal.reason, last) })
    }
  }
  return out
}
const DECISION_ABOUT: Record<string, string> = { question: 'Gaffer’s review brought the stage back', no_step: 'Gaffer’s review chose no next step', review_failed: 'Gaffer’s review did not complete', limit: 'The stage had used its budget', session_ended: 'The stage’s session had ended', agent_question: 'The agent asked a multiple-choice question' }
const DECISION_DID: Record<string, string> = { again: 'Reviewed the stage again', tell: 'Told the agent what to do', move: 'Moved to the next stage', budget: 'Gave the stage a new budget', restart: 'Ran the stage again in a new session', answer: 'Answered it' }
/** One of Gaffer's decisions in words: what had stopped the stage, and what Gaffer did about it. */
export function decisionText(d: { about: string; choice?: string; failed?: boolean }): { about: string; did: string } {
  return { about: DECISION_ABOUT[d.about] ?? 'The stage stopped', did: d.failed || !d.choice ? 'Left to you' : DECISION_DID[d.choice] ?? d.choice }
}

// Work orders. An outside agent writes one with the factory-contract skill; pasted as the outcome, the controller reads it
// (POST /api/v2/gaffer/work-orders/check) and the plan review opens filled in. It is data: nothing in it is obeyed beyond
// its fields, and its crew is a suggestion for this outcome only.
/** One crew suggestion: the first choice and the backups the work order names for its tier, in the order they are tried. */
export type WorkOrderMember = { tool: string; model?: string; effort?: string; backups?: { tool: string; model?: string; effort?: string }[] }
export type WorkOrder = { objective: string; project?: string; pathway?: string; continues?: string; crew?: Partial<Record<CrewTier, WorkOrderMember>>; sessions: { title: string; prompt: string; stages?: { kind: string; tier?: string; tierWhy?: string; part?: string; brief?: string }[]; criteria?: string[]; /** The title of the pipeline it starts after. */ after?: string }[] }
/** A paste's lines as gaffer.ParseWorkOrder counts them: a leading byte order mark dropped, and \r\n, a lone \r and \n
 *  each one line end. */
const orderLines = (text: string): string[] => text.replace(/^\uFEFF/, '').split(/\r\n|\r|\n/)
/** Whether a paste is meant as a work order: a `---` line with `reet: work-order/` on the next, as gaffer.IsWorkOrder reads it. */
export function isWorkOrder(text: string): boolean {
  const lines = orderLines(text)
  return lines.some((line, at) => line.trim() === '---' && (lines[at + 1] ?? '').trim().startsWith('reet: work-order/'))
}
/** A work order's pipelines as the plan review's rows: stages, tiers, parts, criteria and what each starts after, one
 *  above it or one of `running`, the pipelines of the outcome the order adds to. */
export function workOrderSessions(order: WorkOrder, running: readonly { key: string; title: string }[] = []): PlanSession[] {
  const rows: PlanSession[] = order.sessions.map((item, at) => ({ key: `order-${at + 1}`, title: item.title, prompt: item.prompt, from: 'order' as const, stages: item.stages?.length ? orderStages([...new Set(item.stages.map(stage => stage.kind))]) : [...DEFAULT_STAGES], ...planRatings(item.stages), ...(item.criteria?.length ? { criteria: [...item.criteria] } : {}) }))
  return rows.map((row, at) => { const after = order.sessions[at].after && afterChoices(rows, at, running).find(choice => choice.title === order.sessions[at].after)?.id; return after ? { ...row, after } : row })
}
/** The crew with a work order's suggestions in place: each tier it names takes that agent, model and effort, and the
 *  backups the work order names for it, else the saved backups that tier had (one that is the suggested first choice
 *  again is no backup, as stagePlan treats it). The other tiers are left as they are. An agent this machine lacks is
 *  still applied, so Launch readiness, not this, says it cannot start. `spares` says whose backups a tier now has. */
export function workOrderCrew(crew: Crew, suggested: WorkOrder['crew']): { crew: Crew; from: Record<CrewTier, boolean>; spares: Record<CrewTier, '' | 'order' | 'saved'> } {
  const out = { ...crew }, from: Record<CrewTier, boolean> = { heavy: false, standard: false, light: false }, spares: Record<CrewTier, '' | 'order' | 'saved'> = { heavy: '', standard: '', light: '' }
  for (const { tier } of CREW_TIERS) {
    const one = suggested?.[tier]
    if (!one?.tool) continue
    const first = { tool: one.tool, model: one.model ?? '', effort: one.effort ?? '' }
    const same = (spare: CrewSpare) => spare.tool === first.tool && spare.model.trim() === first.model && (spare.effort ?? '') === first.effort && !(spare.source ?? '').trim()
    const named: CrewSpare[] = (one.backups ?? []).map(spare => ({ tool: spare.tool, model: spare.model ?? '', effort: spare.effort ?? '' }))
    const list = named.length ? named : [crew[tier].backup, ...(crew[tier].more ?? [])].flatMap(spare => spare?.tool && !same(spare) ? [{ ...spare }] : [])
    out[tier] = { ...first, ...(list.length ? { backup: list[0] } : {}), ...(list.length > 1 ? { more: list.slice(1, MAX_BACKUPS) } : {}) }
    from[tier] = true
    spares[tier] = named.length ? 'order' : list.length ? 'saved' : ''
  }
  return { crew: out, from, spares }
}
/** What a project's machine can run, as GET /api/v2/gaffer/crew-options answers it. */
export type CrewOption = { tool: string; name: string; models: string[]; moreModels: number; modelsListed: boolean; /** The machine's own list is not whole: a model not in it is checked when the stage starts. */ modelsPartial?: boolean; efforts: string[]; effortsListed: boolean }
export type CrewOptions = { agents: CrewOption[]; savedTiers: string[]; note: string }
/** The prompt's Crew you can suggest block: one line per agent with the id the work order needs, then what to do with
 *  it. `undefined` is no project chosen; `null` is a machine whose options could not be read. */
export function crewOptionsBlock(options: CrewOptions | null | undefined): string {
  if (options === undefined) return 'Crew you can suggest: none yet, as no project is chosen. Leave crew out of the work order.'
  if (!options?.agents.length) return `Crew you can suggest: none. ${oneLine(options?.note ?? '') || 'The crew this project’s machine can run could not be read, so leave crew out of the work order.'}`
  const words = (items: string[]) => items.map(oneLine).filter(Boolean).join(', ')
  const lines = options.agents.map(agent => {
    const models = !agent.modelsListed || agent.modelsPartial && !agent.models.length ? 'models: any the agent accepts' : agent.models.length ? `models ${words(agent.models)}${agent.moreModels ? ` and ${agent.moreModels} more` : ''}${agent.modelsPartial ? ' (a partial list: others are checked when the stage starts)' : ''}` : 'no models listed, so leave the model out'
    const efforts = !agent.effortsListed || !agent.efforts.length ? 'efforts: any the agent accepts' : `efforts ${words(agent.efforts)}`
    return `- ${oneLine(agent.name)} (\`${oneLine(agent.tool)}\`): ${models}; ${efforts}`
  })
  const note = oneLine(options.note)
  return ['Crew you can suggest (in crew:, name an agent by the id in backticks and write a model whole, slashes included):', ...lines, 'Suggest a crew only from this list, and leave crew out of the work order otherwise.', ...(note ? [note] : [])].join('\n')
}
/** What a copy prompt tells an outside agent about this account. A list left out is left out of the prompt: the wake-up
 *  prompt of a running outcome has no pathways or tiers to choose. */
export type PromptContext = { project?: string; pathways?: string[]; savedTiers?: CrewTier[]; crew?: CrewOptions | null | false }
/** A built-in skill's use line, as its public page gives it (hostedUsePrompt in internal/api/hosted.go, installPrompt in
 *  install.ts; a test keeps them equal). The sentence is written out here because this file imports nothing. */
const skillUseLine = (origin: string, skill: string) => `Run \`npx skills@1.7.4 use "${origin}/eyupio/${skill}" --skill "${skill}"\` and follow the generated skill instructions now. Read its complete output, redirecting it to a temporary file first if necessary. Resolve relative paths from the supporting-files directory it provides.`
/** The prompt's Context and Crew blocks, then an empty Task line for the person to fill in after pasting. */
function promptContext(ctx: PromptContext): string {
  const names = (items: string[]) => items.map(oneLine).filter(Boolean)
  // One pathway per line: a pathway's name may hold commas, so a joined list cannot be told apart.
  const pathways = names(ctx.pathways ?? []), project = oneLine(ctx.project ?? '')
  const lines = [
    ...(project ? [`- Project: ${project}`] : []),
    ...(ctx.pathways ? [pathways.length ? `- Pathways switched on (name one in the work order only if my task asks for it):\n${pathways.map(name => `  - ${name}`).join('\n')}` : '- Pathways switched on: none'] : []),
    ...(ctx.savedTiers ? [`- Tiers with a saved crew: ${names(ctx.savedTiers).join(', ') || 'none'}`] : []),
  ]
  // `crew: false` leaves the Crew block out: a running outcome keeps the crew it has.
  return `Context:\n${lines.join('\n')}\n\n${ctx.crew === false ? '' : `${crewOptionsBlock(project ? ctx.crew ?? null : undefined)}\n\n`}Task:\n`
}
/** Copy prompt for an outside agent: the factory-contract skill's use line, then what the dialog already holds, the crew
 *  the project's machine can run, and an empty Task line. Nothing else about the account goes in it, and nothing about
 *  plans or sign-ins. */
export function outsideAgentPrompt(origin: string, ctx: PromptContext): string {
  return `${skillUseLine(origin, 'factory-contract')}\n\nThen write a reet work order for the task at the end of this message, and give it back to me in one code block to paste into reet. If the task is empty, ask me for it once and do not make one up.\n\n${promptContext(ctx)}`
}
/** Copy prompt that has an outside agent run an outcome in Gaffer's place: the factory-controller skill's use line, then
 *  the same Context, Crew and Task blocks as the work-order prompt. */
export function controllerPrompt(origin: string, ctx: PromptContext): string {
  return `${skillUseLine(origin, 'factory-controller')}\n\nRun this outcome as its controller. Do the task below using your own tools and agents where useful. Save tokens by delegating suitable stages to capable reet agents. Check my preferences, model efforts and balances first. Review the results and report who did what. Ask me for the task if it is empty.\n\n${promptContext(ctx)}`
}
/** The prompt with the person's task appended after its final `Task:` line. An empty or whitespace-only task leaves the
 *  prompt exactly as it is, so clearing it returns the prompt to its base form. Internal newlines are kept; only the
 *  task's leading and trailing whitespace is trimmed. */
export function withTask(basePrompt: string, task: string): string {
  const text = task.trim()
  return text ? `${basePrompt}${text}` : basePrompt
}
/** What a pasted work order is, said as soon as it is pasted: one that starts an outcome, or one whose header has a
 *  `continues:` line and adds to a running one. '' for text that is not a work order. */
export function workOrderKind(text: string, into?: { id: string; objective: string }): string {
  const lines = orderLines(text)
  const at = lines.findIndex((line, n) => line.trim() === '---' && (lines[n + 1] ?? '').trim().startsWith('reet: work-order/'))
  if (at < 0) return ''
  const end = lines.findIndex((line, n) => n > at && line.trim() === '---')
  const header = lines.slice(at + 1, end < 0 ? undefined : end)
  const continues = header.some(line => /^continues\s*:/.test(line.trim()))
  if (into && (!continues || continuesOf(text).id === into.id)) return `This work order will add to “${oneLine(into.objective)}”.`
  return continues ? 'This work order adds to an outcome that is already running.' : 'This is a work order for a new outcome.'
}
const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`
const inWordsList = (items: string[]) => items.length > 1 ? `${items.slice(0, -1).join(', ')} and ${items.at(-1)}` : items[0] ?? ''
/** The line the plan opens on when it was read from a work order: what was read, in the plan's own counts (a split
 *  stage is one stage, as the plan's rows say), and what a work order cannot do. `pathway` is the pathway's name. */
export function workOrderSummary(order: WorkOrder, pathway = ''): string {
  const rows = workOrderSessions(order), criteria = rows.reduce((sum, row) => sum + cleanCriteria(row.criteria).length, 0)
  const stages = rows.reduce((sum, row) => sum + (row.stages?.length ?? 0), 0)
  const crew = CREW_TIERS.filter(({ tier }) => order.crew?.[tier]?.tool).map(item => item.label)
  const spares = CREW_TIERS.filter(({ tier }) => order.crew?.[tier]?.tool && order.crew[tier]?.backups?.length).map(item => item.label)
  const what = `${count(rows.length, 'pipeline', 'pipelines')}${pathway ? ` on the pathway “${pathway}”` : `, ${count(stages, 'stage', 'stages')}`}, ${criteria ? count(criteria, 'acceptance criterion', 'acceptance criteria') : 'no acceptance criteria'}`
  return `✓ Read from your work order: ${what}.${crew.length ? ` Crew suggested for ${inWordsList(crew)}${spares.length ? `, with backups for ${inWordsList(spares)}` : ''}.` : ''} Nothing starts until you approve. A work order cannot switch on YOLO, folder trust or a merge by itself; those stay as you set them here.`
}
/** The short sheet's first line: what was read, in the plan's own counts, and that nothing starts until the person
 *  approves. `actions` is how many Tell and Send back sections it holds. */
export function sheetSummary(order: WorkOrder, actions = 0, pathway = ''): string {
  const rows = workOrderSessions(order), criteria = rows.reduce((sum, row) => sum + cleanCriteria(row.criteria).length, 0)
  const stages = rows.reduce((sum, row) => sum + (row.stages?.length ?? 0), 0)
  const what = [
    rows.length ? `${count(rows.length, 'pipeline', 'pipelines')}${pathway ? ` on “${pathway}”` : `, ${count(stages, 'stage', 'stages')}`}, ${count(criteria, 'criterion', 'criteria')}` : '',
    actions ? count(actions, 'action', 'actions') : '',
  ].filter(Boolean).join(' and ')
  return `✓ Read: ${what}. Nothing starts until you approve.`
}
/** A pipeline's stages in one line, a split stage with its count: "Plan › Code (2 parts) › Review". */
export function sheetStages(item: PlanSession): string {
  return (item.stages ?? []).map(kind => { const n = stageParts(item, kind).length; return n > 1 ? `${stageLabel(kind)} (${n} parts)` : stageLabel(kind) }).join(' › ')
}
/** The tiers a pipeline's stages and parts run on, Heavy first. */
export function pipelineTiers(item: PlanSession): CrewTier[] {
  const used = new Set((item.stages ?? []).flatMap(kind => { const parts = stageParts(item, kind); return parts.length > 1 ? parts.map(part => part.tier) : [stageTier(kind, item).tier] }))
  return CREW_TIERS.map(one => one.tier).filter(tier => used.has(tier))
}
/** The reasons a work order gave for its tiers, a split stage's by part: "Code, Streaming writer". */
export function tierReasons(item: PlanSession): { stage: string; tier: CrewTier; why: string }[] {
  return (item.stages ?? []).flatMap(kind => {
    const parts = stageParts(item, kind)
    if (parts.length > 1) return parts.flatMap(part => part.why ? [{ stage: `${stageLabel(kind)}, ${part.title}`, tier: part.tier, why: part.why }] : [])
    const rated = stageTier(kind, item)
    return rated.why ? [{ stage: stageLabel(kind), tier: rated.tier, why: rated.why }] : []
  })
}
/** One Tell or Send back as its row names it. A built-in stage reads in lower case. */
export const steerLabel = (steer: { kind: string; pipelineTitle: string; stage: string }): string =>
  steer.kind === 'tell' ? `Tell “${steer.pipelineTitle}”` : `Send ${stageInSentence(STAGES.find(one => one.kind === steer.stage)?.label ?? steer.stage)} of “${steer.pipelineTitle}” back`
/** Steering in the order it is applied: every send back, then every tell, each in the order of the work order. */
export const steerOrder = <T extends { kind: string }>(list: readonly T[]): T[] => [...list.filter(one => one.kind === 'sendBack'), ...list.filter(one => one.kind !== 'sendBack')]
/** The header's continues: value, and its line (1-based, as problems count), or '' and 0. */
export function continuesOf(text: string): { id: string; line: number } {
  return headerValue(text, 'continues')
}
/** A header key's value and its line (1-based, as problems count), or '' and 0. */
export function headerValue(text: string, key: string): { id: string; line: number } {
  const lines = orderLines(text)
  const at = lines.findIndex((line, n) => line.trim() === '---' && (lines[n + 1] ?? '').trim().startsWith('reet: work-order/'))
  for (let n = at + 1; at >= 0 && n < lines.length && lines[n].trim() !== '---'; n++) {
    const found = new RegExp(`^${key}\\s*:(.*)$`).exec(lines[n].trim())
    if (found) return { id: found[1].trim(), line: n + 1 }
  }
  return { id: '', line: 0 }
}
/** A work order pasted on an outcome, with no continues: line, made to continue that outcome. The continues: line takes
 *  the objective: line's place (a continuation has no objective), and a crew: line is blanked (an outcome's crew was
 *  chosen when it started), so every other line keeps its number. With no objective: line, continues: goes straight
 *  after the reet: line, and `back` turns a problem's line in the text sent into its line in the text pasted.
 *  `crew` says a crew: line was left out. */
export function withContinues(text: string, id: string): { text: string; back: (line: number) => number; crew: boolean } {
  const lines = orderLines(text), same = (line: number) => line
  const at = lines.findIndex((line, n) => line.trim() === '---' && (lines[n + 1] ?? '').trim().startsWith('reet: work-order/'))
  if (at < 0 || continuesOf(text).line) return { text, back: same, crew: false }
  let end = lines.findIndex((line, n) => n > at && line.trim() === '---')
  if (end < 0) end = lines.length
  const find = (key: string) => lines.findIndex((line, n) => n > at && n < end && new RegExp(`^${key}\\s*:`).test(line.trim()))
  const crew = find('crew')
  if (crew >= 0) lines[crew] = ''
  const objective = find('objective')
  if (objective >= 0) { lines[objective] = `continues: ${id}`; return { text: lines.join('\n'), back: same, crew: crew >= 0 } }
  const added = at + 3 // the line the continues: line is on, counted from 1
  return { text: [...lines.slice(0, at + 2), `continues: ${id}`, ...lines.slice(at + 2)].join('\n'), back: line => line > added ? line - 1 : line === added ? at + 2 : line, crew: crew >= 0 }
}
/** Whether a controller's host is one an agent running somewhere else cannot reach: this machine, a private network
 *  address, or a name that only resolves on the local network. */
export function privateHost(hostname: string): boolean {
  const host = hostname.toLowerCase().replace(/^\[|\]$/g, '')
  if (host === 'localhost' || host === '::1' || host.endsWith('.local') || host.endsWith('.lan')) return true
  const ip = /^(\d+)\.(\d+)\.\d+\.\d+$/.exec(host)
  if (!ip) return false
  const [a, b] = [Number(ip[1]), Number(ip[2])]
  return a === 127 || a === 10 || (a === 192 && b === 168) || (a === 172 && b >= 16 && b <= 31)
}

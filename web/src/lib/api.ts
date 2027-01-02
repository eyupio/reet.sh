import { inflight } from './inflight'
import type { ModelFavourite } from './models'
import type { CrewOptions, CrewTier, WorkOrder } from './gafferOutcome'
import type { Fence, FenceMachine } from './controllerMove'

export type Skill = {
  id: string
  source: string
  slug: string
  sourceType: 'github' | 'well-known' | 'hosted' | 'local'
  url: string
  name: string
  description: string
  notes: string
  installs: number
  installsWeek: number
  trend: number[]
  liked: boolean
  bookmarked: boolean
  used: boolean
  /** The library skill's state, Active or Archived, when the row stands for one. */
  status?: 'active' | 'archived'
  createdAt: number
  updatedAt: number
  tags?: Tag[]
  environments?: Environment[]
  lists?: ListRef[]
}
export type ListRef = { id: number; name: string }
export type SharedList = {
  id: number
  ownerId: number
  ownerName?: string
  sharedWithMe?: boolean
  name: string
  description: string
  visibility: 'personal' | 'private' | 'team' | 'public' | 'members' | 'link'
  slug?: string
  role?: string
  skillCount: number
  memberCount: number
  createdAt: number
  updatedAt: number
}
export type ListSkill = Skill & {
  note?: string
  addedBy?: number
  addedByName?: string
  /** When it joined the list. The public answer leaves it out, as it does who added it. */
  addedAt?: number
  useCount: number
  memberCount: number
  /** How many public lists hold it; only the Community answer carries it. */
  listCount?: number
  builtin?: boolean
}
export type ListMember = { id: number; name: string; email: string; role: string }
export type ListDetail = SharedList & {
  skills: ListSkill[]
  members?: ListMember[]
  linkEnabled: boolean
  canEdit: boolean
  canManage: boolean
  canTransfer: boolean
  audience?: Audience
  /** How many of the list's skills its address installs with one command; 0 when it is not public or link. */
  installable?: number
}
export type RollupMember = { id: number; name: string; email: string; role: string; used: number; installed: number }
export type RollupMemberUse = { id: number; name: string; used: boolean; environments?: string[] }
export type RollupSkill = {
  id: string
  name: string
  source: string
  tags?: string[]
  lists?: ListRef[]
  usedBy: number
  onShelf: number
  installedBy: number
  environmentLinks: number
  members?: RollupMemberUse[]
}
export type RollupUnused = { listId: number; listName: string; skillId: string; name: string; source: string }
export type Rollup = {
  generatedAt: number
  individual: boolean
  teamSize: number
  nothingInstalled: number
  members: RollupMember[]
  lists: ListRef[]
  skills: RollupSkill[]
  drift: { unlisted: string[]; unused: RollupUnused[] }
}
export type Counts = { all: number; liked: number; active: number; archived: number }
export type Tab = 'all' | 'liked' | 'active' | 'archived'
export type Sort = 'recent' | 'name' | 'installs'
export type Flags = { liked?: boolean; notes?: string; status?: 'active' | 'archived' }
export type AddResult = Skill & { created: boolean }

export type User = { id: number; email: string; name: string; role: string }
export type AuthStatus = {
  mode: 'accounts' | 'token' | 'none'
  setupRequired: boolean
  bootstrapRequired: boolean
  signupEnabled?: boolean
  supportDesk?: boolean
  contactEmail?: string
  passwordReset?: boolean
  sso?: import('./sso').SsoStatus
  user: User | null
}
export type APIToken = { id: number; name: string; createdAt: number; lastUsedAt?: number }
export type OperatorToken = { id: number; name: string; createdAt: number; expiresAt?: number; lastUsedAt?: number }
export type MCPYoloPermission = 'off' | 'ask' | 'allow' | 'full'
export type MCPConnection = { yoloPermission?: MCPYoloPermission; id: number; name: string; scope: 'read' | 'write'; enabled: boolean; kind: 'bearer' | 'oauth'; createdAt: number; expiresAt: number; lastUsedAt: number; lastClient: string; approveMerges: boolean; /** reet_start_outcome may apply the crew a work order names, and reet_set_pipeline_stage may change a stage's agent, within what the project's machine can run, and reet_choose_stage_skill may choose a stage's skills. */ chooseCrew: boolean; factoryDecisions: boolean; controlFactory: boolean; stopWorkers: boolean }
/** What every management connection of the account may do in the Factory. */
export type FactoryAccess = { approveMerges: boolean; chooseCrew: boolean; factoryDecisions: boolean; controlFactory: boolean; stopWorkers: boolean }
export type MCPAccess = { factory: FactoryAccess; enabled: boolean; browserEnabled: boolean; browserScope: 'read' | 'write'; canWrite: boolean; endpoint: string; connections: MCPConnection[] }
export type MCPTool = { name: string; title?: string; description: string; inputSchema: Record<string, unknown>; annotations: { readOnlyHint: boolean; destructiveHint?: boolean } }
export type MCPConsent = { clientName: string; callbackHost: string; scope: 'read' | 'write'; enabled: boolean; canWrite: boolean; account: string }
export type UserMeta = User & { createdAt: number; disabledAt?: number; lastActive?: number; tokens: number }
export type Invite = { email: string; role: string; expiresAt: number }
export type Tag = { id: number; name: string; source?: 'topic' | 'user'; hidden?: boolean; count?: number }
export type Environment = {
  id: string
  name: string
  kind: string
  agent: string
  host: string
  path?: string
  firstSeen?: number
  lastSeen: number
  sourcePath?: string
  skillCount?: number
}
export type Event = {
  id: number
  at: number
  actor?: string
  source: string
  action: string
  skillId?: string
  skillName?: string
  detail?: string
}
export type Ignored = { id: string; name: string; reason?: string; at: number }
export type SkillQuery = { tab: Tab; q: string; sort: Sort; tags?: number[]; env?: string; machine?: string; only?: string; stage?: string; library?: boolean }
export type Backup = { version?: number; exportedAt?: number; skills: Skill[]; ignored?: Ignored[]; events?: Event[] }

const KEY = 'reet-token'

/** The instance refused the request; the UI shows the sign-in card instead of an error. */
export class UnauthorizedError extends Error {
  constructor(message = 'missing or wrong token') {
    super(message)
    this.name = 'UnauthorizedError'
  }
}

/** The request never got an answer: offline, the server down, or the connection dropped. */
export class NetworkError extends TypeError {
  constructor() {
    super("Couldn't reach reet. Check your connection and try again.")
    this.name = 'NetworkError'
  }
}

/**
 * The server refused the request. The message is its own text (or the status line when it sent none), exactly as
 * before, so callers that read e.message are unchanged; status lets a caller tell one refusal from another.
 * A 401 is an UnauthorizedError instead.
 */
export class ApiError extends Error {
  status: number
  /** The refusal's stable name, when the server gave it one; a caller branches on this, never on the sentence. */
  code: string
  /** The name of the field a refusal is about, when the server gave one. */
  field: string
  /** The skills a refusal names, when the server gave them (for example a Delete refused with 'no-copy' or 'written'). */
  names: string[]
  /** The whole refusal as the server sent it, for a refusal that carries more than a sentence. */
  body: Record<string, unknown>
  constructor(message: string, status: number, code = '', field = '', names: string[] = [], body: Record<string, unknown> = {}) {
    super(message)
    this.field = field
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.names = names
    this.body = body
  }
}

/**
 * A page that has no sign-in of its own hands a lapsed sign-in to the shell, which shows the sign-in card. True when it
 * did, so the caller shows nothing of its own.
 */
export function signInEnded(e: unknown): boolean {
  if (!(e instanceof UnauthorizedError)) return false
  window.dispatchEvent(new Event('reet-signed-out'))
  return true
}

let refusalListener: ((status: number, body: unknown) => void) | null = null
/**
 * Lets the shell hear every refusal with its body, whichever page made the request. A write refused because the
 * controller has moved is how anyone but an admin learns of the fence, and no page should have to pass that on.
 */
export function onRefusal(fn: ((status: number, body: unknown) => void) | null) {
  refusalListener = fn
}

export function getToken(): string {
  try {
    return localStorage.getItem(KEY) ?? ''
  } catch {
    return ''
  }
}

export function setToken(t: string) {
  try {
    localStorage.setItem(KEY, t)
  } catch {
    /* storage unavailable: token lasts until reload */
  }
}

export function clearToken() {
  try {
    localStorage.removeItem(KEY)
  } catch {
    /* storage unavailable: nothing was stored */
  }
}

export async function getMachineHealth(signal?:AbortSignal):Promise<import('./terminal/api').HealthResponse> { return (await req('/api/v2/machines/health',{signal,cache:'no-store'})).json() }
/** `quiet` keeps a background read (the bell's poll) off the shell's progress bar, as the terminal reads are. */
export async function req(path: string, init: RequestInit = {}, quiet = false): Promise<Response> {
  const headers = new Headers(init.headers)
  // A form sets its own Content-Type, boundary included.
  if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json')
  const token = getToken()
  if (token) headers.set('X-Reet-Token', token)
  // The shell's progress bar watches this: every request counts from the moment it leaves until the headers are back,
  // whatever the answer. The body is read by the caller and is not waited on here.
  const end = quiet ? () => {} : inflight.begin()
  let res: Response
  try {
    res = await fetch(path, { ...init, headers })
  } catch (e) {
    // The browser's own wording differs by engine ("Failed to fetch", "Load failed", "NetworkError when attempting to fetch
    // resource") and reads as a fault in reet. Still a TypeError, so callers that tell "never arrived" apart keep working.
    throw e instanceof TypeError ? new NetworkError() : e
  } finally {
    end()
  }
  if (res.status === 401) {
    let msg = 'missing or wrong token'
    try {
      msg = (await res.json()).error ?? msg
    } catch {
      /* keep the generic message */
    }
    throw new UnauthorizedError(msg)
  }
  if (!res.ok) {
    let msg = `${res.status} ${res.statusText}`
    let code = ''
    let field = ''
    let names: string[] = []
    let body: Record<string, unknown> = {}
    try {
      body = await res.json()
      msg = (body.error as string | undefined) ?? msg
      if (typeof body.code === 'string') code = body.code
      if (typeof body.field === 'string') field = body.field
      if (Array.isArray(body.names)) names = body.names.filter((n: unknown): n is string => typeof n === 'string')
      refusalListener?.(res.status, body)
    } catch {
      /* keep status text */
    }
    throw new ApiError(msg, res.status, code, field, names, body && typeof body === 'object' ? body : {})
  }
  return res
}

const json = (v: unknown) => JSON.stringify(v)

export type GafferCheck = { at: number; ok: boolean; model: string; latencyMs: number; usageReported: boolean; error?: string }
export type GafferProvider = {
  id: string; revision: number; name: string; kind: string; baseUrl: string; model: string; reasoningEffort: string
  enabled: boolean; isDefault: boolean; localOnly: boolean; allowStatus: boolean; allowSessions: boolean; allowCode: boolean
  hasKey: boolean; lastCheck?: GafferCheck; createdAt: number; updatedAt: number
}
export type GafferPreset = { id: string; name: string; kind: string; baseUrl: string; help: string; localOnly: boolean }
export type GafferSettings = { providers: GafferProvider[]; presets: GafferPreset[]; available: boolean; canUseLocal: boolean; maxProviders: number }
export type GafferInput = {
  id?: string; revision?: number; name: string; kind: string; baseUrl: string; model: string; reasoningEffort: string
  enabled: boolean; localOnly: boolean; allowStatus: boolean; allowSessions: boolean; allowCode: boolean
  apiKey?: string; clearKey?: boolean; makeDefault?: boolean
}
/** The account's crew: which agent, model and effort does a light, a standard and a heavy stage. An empty tool is a tier not set. */
/** An agent, model and effort a stage can run on. */
export type GafferStageAgent = { tool: string; model?: string; effort?: string; provider?: string }
export type GafferCrewTier = { tool?: string; model?: string; effort?: string; provider?: string; /** Who does the tier's stages when the first choice's plan is running low and the backup's has more left. */ backup?: GafferStageAgent; /** Further backups, tried in order after `backup`. */ moreBackups?: GafferStageAgent[] }
export type GafferCrew = { light: GafferCrewTier; standard: GafferCrewTier; heavy: GafferCrewTier; /** The share of a plan, in percent, under which a tier's stages start on its backup. Absent is reet's default. */ balanceBelow?: number; /** Where the outcome dialog starts for who decides when a stage stops. It gives no outcome to Gaffer by itself. */ gafferDecides?: boolean; /** Skill ids a verify stage runs with when neither its pipeline nor its pathway chose any. */ verifySkills?: string[]; /** Gaffer never accepts a delivery for this person; it still sends work back. */ acceptDeliveriesMyself?: boolean; /** How many pipelines may work at once on one machine; absent is no limit. The others wait for their turn. */ pipelinesAtOnce?: number; updatedAt?: number }
export type GafferCrewAnswer = { crew: GafferCrew; saved: boolean; tiers: string[]; defaults: Record<string, string>; /** What a person may choose for `balanceBelow`, and what applies until they do. */ balance?: { default: number; min: number; max: number } }
export async function getGafferCrew(signal?: AbortSignal): Promise<GafferCrewAnswer> { return (await req('/api/v2/gaffer/crew', { signal })).json() }
export async function saveGafferCrew(crew: Pick<GafferCrew, 'light' | 'standard' | 'heavy' | 'balanceBelow' | 'gafferDecides' | 'verifySkills' | 'acceptDeliveriesMyself' | 'pipelinesAtOnce'>): Promise<GafferCrewAnswer> {
  return (await req('/api/v2/gaffer/crew', { method: 'PUT', body: json(crew) })).json()
}
export async function getGafferSettings(signal?: AbortSignal): Promise<GafferSettings> {
  return (await req('/api/v2/gaffer/providers', { signal, cache: 'no-store' })).json()
}
export async function saveGafferProvider(input: GafferInput, signal?: AbortSignal): Promise<GafferSettings> {
  const path = input.id ? `/api/v2/gaffer/providers/${encodeURIComponent(input.id)}` : '/api/v2/gaffer/providers'
  return (await req(path, { method: input.id ? 'PUT' : 'POST', body: json(input), signal })).json()
}
export async function getGafferModels(input: GafferInput, signal?: AbortSignal): Promise<{ models: string[] }> {
  return (await req('/api/v2/gaffer/providers/models', { method: 'POST', body: json(input), signal })).json()
}
export async function actOnGafferProvider(p: GafferProvider, action: 'test' | 'default' | 'enabled' | 'delete', enabled?: boolean, signal?: AbortSignal): Promise<GafferSettings> {
  const path = `/api/v2/gaffer/providers/${encodeURIComponent(p.id)}${action === 'delete' ? '' : `/${action}`}`
  return (await req(path, { method: action === 'delete' ? 'DELETE' : 'POST', body: json({ revision: p.revision, ...(enabled === undefined ? {} : { enabled }) }), signal })).json()
}

export type GafferOutcomePlan = { summary: string; sessions: { title: string; prompt: string; stages?: { kind: string; tier?: string; tierWhy?: string; /** One part of a split stage: its name and what it does. */ part?: string; brief?: string }[] }[]; model: string; usageReported: boolean; inputTokens: number; outputTokens: number
  /** The pathway Gaffer suggests for the work, with why (plain text, at most 200 bytes) when it gave a reason. */
  pathway?: { id: string; name: string; why?: string } }
export type GafferOutcomePlanInput = {
  objective: string; project: string; sessions: number
  /** The person's answer to the proposal in `previous`; omitted for the first plan. */
  reply?: string
  /** What the reply answers: the summary and titles are enough to identify it without replaying every prompt. */
  previous?: { summary: string; sessions: { title: string; stages?: string[] }[] }
}
/** Asks the provider to propose the sessions for an objective. It reads no reet data and starts nothing. */
/** The steps of a plan, in order, as the controller reports them. */
export type GafferPlanPhase = 'sending' | 'writing' | 'checking'
export async function planGafferOutcome(p: GafferProvider, input: GafferOutcomePlanInput, signal?: AbortSignal, onPhase?: (phase: GafferPlanPhase) => void): Promise<GafferOutcomePlan> {
  const path = `/api/v2/gaffer/providers/${encodeURIComponent(p.id)}/plan`
  // The start is not tied to the signal: a start abandoned on its way back would leave a job nobody can stop.
  const started = await (await req(path, { method: 'POST', body: json({ revision: p.revision, ...input }) })).json()
  const job = String(started?.id ?? '')
  if (!job) throw new Error('Gaffer could not start planning this outcome. Try again.')
  try {
    signal?.throwIfAborted()
    onPhase?.('sending')
    for (let attempt = 0; attempt < 120; attempt++) {
      const answer = await (await req(`${path}/${encodeURIComponent(job)}`, { signal, cache: 'no-store' })).json()
      if (answer?.state !== 'running') return answer as GafferOutcomePlan
      if (answer.phase) onPhase?.(answer.phase)
      await pause(1000, signal)
    }
  } catch (e) {
    // Stopped or closed: tell the controller, so the provider request ends and its place is free for the next ask.
    if (signal?.aborted) void req(`${path}/${encodeURIComponent(job)}`, { method: 'DELETE' }).catch(() => {})
    throw e
  }
  throw new Error('Gaffer is taking too long to plan this outcome. Try again, or write the plan yourself.')
}
const pause = (ms: number, signal?: AbortSignal) => new Promise<void>((resolve, reject) => {
  if (signal?.aborted) return reject(signal.reason)
  const done = () => { signal?.removeEventListener('abort', stop); resolve() }
  const stop = () => { clearTimeout(timer); reject(signal?.reason) }
  const timer = setTimeout(done, ms)
  signal?.addEventListener('abort', stop, { once: true })
  if (signal?.aborted) stop()
})
export type GafferOutcomeStage = { kind: string; /** The person's own mode for this stage; absent follows the outcome. */ stageMode?: 'yolo' | 'ask'; /** A custom stage's own name, which is also what a `stage` value names it by. */ name?: string; /** For one part of a split stage: the part's name and what it does. */ part?: string; brief?: string; tool: string; model?: string; effort?: string; provider?: string; /** The person's second choice for the stage. When the stage was moved to it, `first` is what it would otherwise have run on and `balanced` says why. */ backup?: GafferStageAgent; moreBackups?: GafferStageAgent[]; first?: GafferStageAgent; balanced?: string; /** A backup already took over once after the worker reached its usage limit. */ usageFailover?: boolean; nextUsageBackup?: string; /** Whether the stage's machine lists the backup's agent; absent when it could not be read. */ nextUsageBackupState?: 'available' | 'unavailable'; /** The backups before that one, passed over because the machine cannot run them. */ nextUsageBackupLacks?: string[]; /** How many decisions Gaffer has taken on this stage for the person. */ decided?: number; /** How demanding the stage was judged to be, which chose its agent from the crew; tierWhy is the reason: Gaffer's assessment, or the work order's when tierWhyFrom is 'work-order'. */ tier?: 'light' | 'standard' | 'heavy'; tierWhy?: string; tierWhyFrom?: 'work-order'; /** Why it did not move up a tier when it was sent back: its machine could not run that tier's agent. */ tierHeld?: string; appliedTool?: string; appliedModel?: string; appliedEffort?: string; appliedAt?: number; choiceCheck?: 'applied' | 'mismatch' | 'unchecked'; choiceNote?: string; /** The effort chosen for the stage when its agent did not offer it for the model on that machine: the stage started on `effort`, the nearest lower level offered, or on the agent's default when `effort` is empty. */ effortNotOffered?: string; agentInputTokens?: number; agentOutputTokens?: number; agentCachedTokens?: number; agentUsageReported?: boolean; earlierInputTokens?: number; earlierOutputTokens?: number; earlierCachedTokens?: number; contextUsed?: number; contextSize?: number; state: 'pending' | 'running' | 'done'; sessionId?: string; conversationId?: string; summary?: string; closedBy?: 'gaffer' | 'person' | 'chat' | 'auto' | 'controller' | 'github'; agentState?: string; agentActiveAt?: number; agentHeldSince?: number; startedAt?: number; endedAt?: number; reviews?: number; inputTokens?: number; outputTokens?: number; usageReported?: boolean }
/** Gaffer's account of a whole outcome, with pipelines it suggests adding. A proposal is nothing until the person approves it. */
export type GafferOutcomeReport = { text: string; at: number; model: string; inputTokens: number; outputTokens: number; usageReported: boolean; auto?: boolean; proposals?: { title: string; prompt: string; stages?: string[]; why?: string }[] }
export type GafferOutcomeSession = { key: string; /** The key of the pipeline that must be done before this one starts. `place` is 'after' while it waits for it. */ after?: string; place?: 'held' | 'waiting' | 'after' | 'plan'; /** When `place` is 'plan': when the used-up plan it waits for starts again, epoch ms. Absent when the machine did not say. */ planResets?: number; /** The pathway this pipeline was started from, when it was. */ pathwayId?: string; pathwayName?: string; title: string; prompt: string; state: 'waiting' | 'starting' | 'following' | 'advancing' | 'delivery_review' | 'ready_to_merge' | 'done' | 'unfollowed' | 'failed' | 'cancelled'; note: string; /** The microVM this pipeline works in, once the controller starts making one: state 'waiting' while nothing is at work on it, 'preparing', 'ready', or 'failed'. `host` is the id of the machine that makes it, `repo` the owner/name it clones, and `steps` how far the pipeline's start is. */ vm?: { host: string; name?: string; agentId?: string; projectId?: string; dir?: string; state: string; note?: string; repo?: string; steps?: import('./terminal/api').StartStep[] }; /** The request of a launch that was not answered: reet cannot tell whether its session started. */ unsureRequest?: string; sessionId?: string; conversationId?: string; updatedAt: number; stages?: GafferOutcomeStage[]; /** The acceptance criteria the person agreed. A pipeline with none is not delivery-reviewed. */ criteria?: { id: string; text: string; revision: number }[]; criteriaRevision?: number; reviewRevision?: number; /** The recorded delivery decisions, newest last. */ deliveries?: DeliveryDecision[]; deliveryAccepted?: boolean; /** Until when a delivery in review is Gaffer's to decide, epoch ms: it waits for GitHub's checks. Absent when it is the person's. */ gafferUntil?: number; /** Since when an approved merge has waited for what GitHub says, epoch ms. Given only once that has taken over an hour. */ mergeHeldSince?: number; /** The pipeline's pull request, once GitHub has reported it. */ pullUrl?: string; stage?: number; workDir?: string; autoMerge?: boolean; yoloMergeOk?: boolean; mergeApproved?: boolean; /** For a pipeline with no stages: what its session was read back to be running, against the outcome's own agent and model. */ applied?: { tool: string; model?: string; appliedTool?: string; appliedModel?: string; appliedEffort?: string; appliedAt?: number; choiceCheck?: string; choiceNote?: string }; /** Whether the session in hand is still there. Absent from a controller that does not say. */ sessionState?: 'running' | 'ended' | 'gone'; /** Gaffer conversations of sessions this pipeline has left behind. */ retired?: string[]; /** When the person put this finished pipeline away; absent means it is on the floor. */ archivedAt?: number; /** When the pipeline began waiting on the outcome's controlling agent, epoch ms; absent is not waiting. `controllerNote` is what it waits for. */ controllerWait?: number; controllerNote?: string }
/** An approved plan the controller starts and follows. `state` is "starting" while it still has sessions to start. */
export type GafferOutcome = { id: string; revision: number; objective: string; state: 'starting' | 'settled' | 'stopped'; note: string; agentId: string; /** The GitHub issue it was started from. */ issue?: { repo: string; number: number; title: string }; projectId: string; projectName: string; dir: string; tool: string; model?: string; provider?: string; trust?: boolean; yolo?: boolean; pullLatest?: 'yes' | 'no'; autoReport?: boolean; providerId: string; /** Each pipeline works in a reet microVM of its own, made when its first stage starts. */ eachInVm?: boolean; /** The uploaded machine paths the person attached to the outcome. Older outcomes have none. */ images?: string[]; maxReviews: number; hours: number; sessions: GafferOutcomeSession[]; report?: GafferOutcomeReport; /** The share of a plan, in percent, under which a stage of this outcome starts on its backup. Absent is reet's default. */ balanceBelow?: number; /** Gaffer takes this outcome's decisions when a stage stops. Never a merge or an agent's approval. */ automation?: boolean; /** What Gaffer decided for the person and why, newest last. */ decisions?: GafferOutcomeDecision[]; /** The MCP connection that runs this outcome in Gaffer's place, its name, and when it last called, epoch ms. Absent when none does. */ controllerId?: number; controllerName?: string; controllerClient?: string; controllerSeenAt?: number; /** What the controlling agent asked you to approve, until you answer. */ approvalAsk?: { kind: 'yolo'; reason: string; at: number }; archivedAt?: number; /** The private template this outcome was started from, its version, and its name then. Absent for any other outcome; older ones have no name. */ templateId?: string; templateVersion?: number; templateName?: string; createdAt: number; updatedAt: number }
/** One decision Gaffer took on an outcome whose decisions it was given. `failed` is a stop it could not decide, left with the person. */
export type GafferOutcomeDecision = { at: number; key: string; title: string; stage: string; about: string; choice?: string; why: string; text?: string; failed?: boolean; model?: string }
export type GafferStageOverride = { index: number; tool?: string; model?: string; effort?: string; provider?: string; skills?: string[] }
export type GafferOutcomeInput = { managerReview?: { connection: number; nonce: string; revision?: string }; /** The GitHub issue it was started from, of the project's own repository. `revision` is its wording as it was read, so a later edit is noticed. */ issue?: { repo: string; number: number; title: string; revision?: string }; objective: string; /** Each pipeline works in a reet microVM of its own, made when its first stage starts. */ eachInVm?: boolean; /** A saved pathway every pipeline takes its stages from, in place of each session's own `stages`. */ pathway?: string; projectId: string; tool: string; model: string; /** The outcome's own agent's effort, for stages no crew tier covers. */ effort?: string; provider?: string; trust: boolean; yolo?: boolean; /** For the first worktree of each pipeline: 'yes' starts from GitHub's latest commit for the base, 'no' from this machine's copy; absent uses the project's setting, then the account's. */ pullLatest?: 'yes' | 'no'; autoReport?: boolean; /** Gaffer takes the decisions when a stage stops. */ automation?: boolean; /** The share of a plan, in percent, under which a stage starts on its backup. */ balanceBelow?: number; autoMerge: boolean; /** The person's YOLO confirmation covered merging; without it a YOLO pipeline stops at Ready to merge. */ yoloMerge?: true; /** The uploaded machine paths attached to the outcome. */ images?: string[]; sessions: { title: string; prompt: string; /** The title of an earlier pipeline of this outcome that must be done first. */ after?: string; criteria?: string[]; stages?: { kind: string; tool: string; model: string; effort?: string; provider?: string; tier?: string; tierWhy?: string; tierWhyFrom?: 'work-order'; backup?: GafferStageAgent; moreBackups?: GafferStageAgent[]; part?: string; brief?: string; skills?: string[] }[]; stageOverrides?: GafferStageOverride[] }[]; maxReviews: number; hours: number; confirmed: true; /** 32 lowercase hex characters: a second attempt with the same ID returns the outcome the first one started. */ requestId?: string }
export type DeliveryStatus = 'passed' | 'needs_work' | 'unverified'
export type DeliveryEvidence = { id: string; kind: 'note' | 'artefact' | 'check'; verdict?: 'passed' | 'needs_work' | 'unverified' | ''; text?: string; url?: string; name?: string; state?: string; commit?: string; criteriaRevision?: number; byName?: string; at: number; historical?: boolean; unverified?: boolean }
export type DeliveryCriterion = { id: string; text: string; status: DeliveryStatus; evidence?: DeliveryEvidence[] }
/** A recorded decision: `accept` or `send_back`, on the commit and criteria revision the reviewer saw. */
export type DeliveryDecision = { requestId?: string; decision: 'accept' | 'send_back'; commit?: string; criteriaRevision?: number; by?: number | string; byName?: string; at: number; notes?: string; stage?: string; statuses?: Record<string, DeliveryStatus>; failed?: string[]
  /** On an acceptance the person made against the project's delivery policy: why, and what it overrode. */
  override?: { reason: string; checks?: string[]; threads?: number; changesRequested?: boolean } }
export type DeliveryReview = {
  outcomeId: string; key: string; title: string; state: string; open: boolean
  criteriaRevision: number; reviewRevision: number
  commit: string; commitState: 'verified' | 'none' | 'unverified' | 'unreachable'; commitNote?: string
  branch?: string; remote?: string
  pull?: { number: number; url: string; state: string; headCommit?: string; atHead: boolean }
  checks?: { name: string; state: string; tone?: string; url?: string }[]
  criteria: DeliveryCriterion[]
  decisions?: DeliveryDecision[]
  accepted?: boolean; acceptedCommit?: string; acceptedCurrent?: boolean
  stages?: string[]; defaultStage?: string
  /** What accepting leads to: the merge approval, a merge by itself, or the end. */
  next?: 'ready_to_merge' | 'merge' | 'done'
  /** What the project's delivery policy holds against accepting now, each a phrase; `canOverride` says the person may
   *  accept anyway, giving a reason. */
  policyAgainst?: string[]; canOverride?: boolean
}
export type DeliveryEvidenceInput = { requestId: string; reviewRevision: number; criterionId: string; kind: 'note' | 'artefact' | 'check'; verdict?: 'passed' | 'needs_work'; text?: string; url?: string; name?: string }
export type DeliveryDecisionInput = { requestId: string; decision: 'accept' | 'send_back'; criteriaRevision: number; reviewRevision: number; commit: string; statuses: Record<string, DeliveryStatus>; notes?: string; stage?: string; confirmed: true; /** The person's reason for overriding the delivery policy, and what the review overridden said it held against the delivery. */ override?: string; overriding?: string[] }
const outcomePath = (id: string) => `/api/v2/gaffer/outcomes/${encodeURIComponent(id)}`
/** Tries a stopped pipeline again. A step that never started is asked for afresh; a session that did start is kept. */
/** The person moving a pipeline on from the stage in hand. Their decision: it does not wait for Gaffer's review. */
/** `part` is the part in hand of a split stage, whose parts share the stage's name: a move sent twice then leaves the next part alone. */
export async function moveGafferPipelineOn(o: Pick<GafferOutcome, 'id'>, key: string, stage = '', part = '', signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/advance`, { method: 'POST', body: json({ confirmed: true, ...(stage ? { stage } : {}), ...(part ? { part } : {}) }), signal })).json() }
/** The person sending a pipeline back to the stage in hand or an earlier one, with their reason. That stage and the later ones are done again. */
/** The stage in hand a pasted work order showed the person: the server refuses the action once the pipeline has moved on. */
export type StageSeen = { stageInHand: string; stageIndex?: number; /** The stage in hand is a merge that has not started: it is refused once it has. */ heldMerge?: true }
export async function sendGafferPipelineBack(o: Pick<GafferOutcome, 'id'>, key: string, stage: string, reason: string, signal?: AbortSignal, seen?: StageSeen | { heldMerge: true }): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/back`, { method: 'POST', body: json({ stage, reason, confirmed: true, ...seen }), signal })).json() }
/** The person's own instruction for the working agent of a pipeline's stage in hand. Accepted is not completed. */
export async function tellGafferPipelineAgent(o: Pick<GafferOutcome, 'id'>, key: string, requestId: string, text: string, signal?: AbortSignal, seen?: StageSeen): Promise<{ message: { id: string; state: string; note?: string } }> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/tell`, { method: 'POST', body: json({ requestId, text, ...seen }), signal })).json() }
/** Whether one pipeline merges by itself at its merge stage, or waits for the person's approval. */
export async function setGafferPipelineAutoMerge(o: Pick<GafferOutcome, 'id'>, key: string, on: boolean, yoloConfirmed = false, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/automerge`, { method: 'POST', body: json(on && yoloConfirmed ? { on, yoloConfirmed } : { on }), signal })).json() }
/** Asks what became of a launch reet could not confirm. It starts nothing new: a session the launch started is taken up. */
/** Settles a pipeline that waits: start it without the one it waits for, have it start next, or stop it before it begins. */
export async function queueGafferPipeline(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, choice: 'start' | 'next' | 'stop', signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/queue`, { method: 'POST', body: json({ revision: o.revision, choice }), signal })).json() }
export async function checkGafferPipelineLaunch(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/check`, { method: 'POST', body: json({ revision: o.revision }), signal })).json() }
export async function retryGafferPipeline(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/retry`, { method: 'POST', body: json({ revision: o.revision }), signal })).json() }
/** Runs the stage in hand again in a new session and ends `session`, the stuck one that is still open. */
export async function restartGafferPipeline(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, session: string, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/retry`, { method: 'POST', body: json({ revision: o.revision, endSession: session }), signal })).json() }
export async function recoverGafferPipeline(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, stoppedSession: string, choice: { worker: { tool: string; model: string; effort?: string } } | { /** The backup the card named, in its words: that one is started or nothing is. */ backup?: string }, signal?: AbortSignal): Promise<GafferOutcome> {
  return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/retry`, { method: 'POST', body: json({ revision: o.revision, stoppedSession, ...choice }), signal })).json()
}
/** The agent, model, effort and billing source the person chooses for a stage. */
export type StageWorker = { tool: string; model?: string; effort?: string; provider?: string }
/** Changes the agent, model and effort of one stage. A stage still to come takes it when it starts; the stage in hand takes it when it next starts. */
export async function changeGafferPipelineStage(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, index: number, worker: StageWorker, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/stages/${index}`, { method: 'POST', body: json({ revision: o.revision, worker }), signal })).json() }
/** Adds a stage the pipeline does not have, in pipeline order. */
export async function addGafferPipelineStage(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, kind: string, worker: StageWorker, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/stages`, { method: 'POST', body: json({ revision: o.revision, kind, worker }), signal })).json() }
/** Removes a stage that has not started. The stage in hand and done stages are kept. */
export async function removeGafferPipelineStage(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, index: number, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/stages/${index}`, { method: 'DELETE', body: json({ revision: o.revision }), signal })).json() }
const deliveryPath = (o: Pick<GafferOutcome, 'id'>, key: string) => `${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/delivery`
/** A pipeline's delivery review. The read asks the pipeline's machine for the folder's commit and can take several seconds. */
export async function getGafferDelivery(o: Pick<GafferOutcome, 'id'>, key: string, signal?: AbortSignal): Promise<DeliveryReview> { return (await req(deliveryPath(o, key), { signal, cache: 'no-store' })).json() }
/** Replaces the criteria a pipeline is reviewed against. An item with an `id` keeps it. */
export async function setGafferDeliveryCriteria(o: Pick<GafferOutcome, 'id'>, key: string, criteriaRevision: number, criteria: { id?: string; text: string }[], signal?: AbortSignal): Promise<DeliveryReview> { return (await req(`${deliveryPath(o, key)}/criteria`, { method: 'PUT', body: json({ criteriaRevision, criteria }), signal })).json() }
export async function addGafferDeliveryEvidence(o: Pick<GafferOutcome, 'id'>, key: string, input: DeliveryEvidenceInput, signal?: AbortSignal): Promise<DeliveryReview> { return (await req(`${deliveryPath(o, key)}/evidence`, { method: 'POST', body: json(input), signal })).json() }
/** Accepts the delivery or sends it back, naming what the person was shown. The same `requestId` again returns the recorded decision. */
export async function decideGafferDelivery(o: Pick<GafferOutcome, 'id'>, key: string, input: DeliveryDecisionInput, signal?: AbortSignal): Promise<{ outcome: GafferOutcome; review: DeliveryReview; decision: DeliveryDecision }> { return (await req(`${deliveryPath(o, key)}/decision`, { method: 'POST', body: json(input), signal })).json() }
/** Adds pipelines the person approved to an outcome. A stage with no agent takes the outcome's own. With a `pathway`, each session's stages come from it and its own `stages` may be left out. */
export async function addGafferPipelines(o: Pick<GafferOutcome, 'id' | 'revision'>, sessions: { title: string; prompt: string; /** The title of an earlier pipeline of this outcome that must be done first. */ after?: string; criteria?: string[]; stages?: { kind: string; tool?: string; model?: string; effort?: string; provider?: string; skills?: string[] }[]; stageOverrides?: GafferStageOverride[] }[], signal?: AbortSignal, pathway?: string): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/sessions`, { method: 'POST', body: json({ revision: o.revision, confirmed: true, sessions, ...(pathway ? { pathway } : {}) }), signal })).json() }
/** Asks Gaffer's provider for one report across the outcome's pipelines. One model request; it starts nothing. */
export async function reviewGafferOutcome(o: Pick<GafferOutcome, 'id' | 'revision'>, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`${outcomePath(o.id)}/review`, { method: 'POST', body: json({ revision: o.revision }), signal })).json() }
/** The person approving the merge of a pipeline that is ready. Nothing merges without this or the pipeline's own auto-merge. */
/** Approves a pipeline's merge. The same `requestId` again, after a lost answer, returns the approval already recorded. */
export async function approveGafferMerge(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, requestId?: string, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}/sessions/${encodeURIComponent(key)}/merge`, { method: 'POST', body: json({ revision: o.revision, confirmed: true, ...(requestId ? { requestId } : {}) }), signal })).json() }
export async function listGafferOutcomes(signal?: AbortSignal, quiet = false): Promise<GafferOutcome[]> { return (await readGafferFactory(signal, quiet)).outcomes }
/** The GitHub issues that wait on the Factory page, absent when no project shows any. `problem` is why the last read got none; the ones listed before stay. */
export type FactoryIssue = { number: number; title: string; author: string; /** Unix seconds. */ updatedAt: number; hidden?: boolean }
export type FactoryIssues = { projectId: string; projectName: string; repo: string; label: string; readAt: number; problem?: string; more?: boolean; issues: FactoryIssue[]; /** Issues that changed on GitHub while an outcome started from them is at work. */ changed?: IssueChange[] }
export type IssueChange = { outcomeId: string; number: number; what: ('edited' | 'unlabelled' | 'closed')[] }
/** One issue whole, as it is on GitHub now. A closed one, one of another repository than the project shows now, or one without the label any more, is refused. */
export async function readGafferIssue(repo: string, number: number, signal?: AbortSignal): Promise<{ projectId: string; repo: string; number: number; title: string; author: string; text: string; cut: boolean; revision: string }> { return (await req(`/api/v2/gaffer/issues/${number}?repo=${encodeURIComponent(repo)}`, { signal, cache: 'no-store' })).json() }
export async function hideGafferIssue(repo: string, number: number, hidden: boolean): Promise<void> { await req(`/api/v2/gaffer/issues/${number}/hide`, { method: 'POST', body: json({ repo, hidden }) }) }
/** The account's outcomes, whether its queue is paused (nothing new starts until it is resumed), and whether Settings allows YOLO: absent when that is not known, which is not off. */
export async function readGafferFactory(signal?: AbortSignal, quiet = false): Promise<{ outcomes: GafferOutcome[]; queuePaused?: boolean; yoloAllowed?: boolean; issues?: FactoryIssues }> { return (await req('/api/v2/gaffer/outcomes', { signal, cache: 'no-store' }, quiet)).json() }
export async function pauseGafferQueue(paused: boolean): Promise<void> { await req('/api/v2/gaffer/queue', { method: 'PUT', body: json({ paused }) }) }
/** What the person, Gaffer and the controller did to an outcome's pipelines, newest first, from the activity log. */
export async function listGafferOutcomeHistory(id: string, signal?: AbortSignal): Promise<Event[]> { return (await (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(id)}/history`, { signal, cache: 'no-store' })).json()).events }
/** What one finished pipeline took, worked out from the activity log. `tookMs` is absent when the log does not hold its start. The usage says how many of its sessions reported tokens and a cost. */
export type DeliveryFigures = { outcome: string; pipeline: string; title?: string; finishedAt: number; tookMs?: number; waitedMs: number; waits: number; sentBack: { you: number; agent: number; gaffer: number; gate: number }; usage: { sessions: number; tokensFrom: number; inputTokens: number; outputTokens: number; cachedTokens: number; thoughtTokens: number; costFrom: number; costs: { currency: string; micros: number }[] } }
export async function listOutcomeDeliveries(id: string, signal?: AbortSignal): Promise<DeliveryFigures[]> { return (await (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(id)}/deliveries`, { signal, cache: 'no-store' })).json()).deliveries }
/** The pipelines that finished in [from, to), newest first, with whether reet still has each. `since` is the oldest entry of the account's activity log. */
export type PeriodDeliveries = { from: number; to: number; since: number; stopped: number; deliveries: (DeliveryFigures & { kept: boolean })[] }
export async function readPeriodDeliveries(from: number, to: number, signal?: AbortSignal, quiet = false): Promise<PeriodDeliveries> { return (await req(`/api/v2/usage/factory?from=${from}&to=${to}`, { signal, cache: 'no-store' }, quiet)).json() }
export async function getGafferOutcome(id: string, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(id)}`, { signal, cache: 'no-store' })).json() }
/** Saves the approved plan; the controller then starts and follows each session, with or without this browser. */
export async function createGafferOutcome(input: GafferOutcomeInput, signal?: AbortSignal): Promise<GafferOutcome> { return (await req('/api/v2/gaffer/outcomes', { method: 'POST', body: json(input), signal })).json() }
/** What the plan step shows before approval: for each pipeline, the skills each stage would carry. Nothing is saved. */
export type GafferPlanSkills = { reviewRevision?: string; pipelines: { title: string; stages: { stage: string; part?: string; skills: { id: string; name: string }[]; agent?: string; model?: string; effort?: string; backups?: string[] }[] }[]; limits?: { maxReviews: number; hours: number }; environment?: { project: string; folder: string; inVm: boolean; yolo: boolean; trust: boolean } }
/** The plan as it would start, short of saving: the skills each stage will carry, or the create route's own refusal. */
export async function checkGafferOutcome(input: Omit<GafferOutcomeInput, 'requestId'>, signal?: AbortSignal): Promise<GafferPlanSkills> { return (await req('/api/v2/gaffer/outcomes/check', { method: 'POST', body: json(input), signal })).json() }
/** What a pasted work order would do: the order, or the problems with their line numbers (line 0 is the whole text).
 *  It starts nothing and makes no model request. `order` is null whenever there are problems. */
/** A Tell or Send back read from a continuation, resolved against the outcome as it stood: `stage` is '' for a tell,
 *  and `stageInHand` and `stageIndex` are sent back with the action so the server refuses it once the pipeline moves. */
export type WorkOrderSteer = { kind: 'tell' | 'sendBack'; pipelineKey: string; pipelineTitle: string; stage: string; stageInHand: string; stageIndex?: number; /** The stage in hand is a merge that has not started. */ heldMerge?: true; text: string; line: number }
export type WorkOrderCheck = { order: WorkOrder | null; problems: { line: number; text: string }[]; projectId: string; pathwayId: string; notes: string[]; steering?: WorkOrderSteer[] }
/** The agents, models and efforts a project's machine can run, as an outside agent may suggest them. Nothing about plans or sign-ins. */
export async function getGafferCrewOptions(projectId: string, signal?: AbortSignal): Promise<CrewOptions> { return (await req(`/api/v2/gaffer/crew-options?project=${encodeURIComponent(projectId)}`, { signal, cache: 'no-store' })).json() }
export async function checkWorkOrder(text: string, signal?: AbortSignal): Promise<WorkOrderCheck> { return (await req('/api/v2/gaffer/work-orders/check', { method: 'POST', body: json({ text }), signal })).json() }
/** An outcome as the Markdown work report an outside agent reads. */
export async function getWorkReport(id: string, signal?: AbortSignal): Promise<string> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(id)}/work-report`, { signal, cache: 'no-store' })).text() }
export async function stopGafferOutcome(o: Pick<GafferOutcome, 'id' | 'revision'>, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}/stop`, { method: 'POST', body: json({ revision: o.revision }), signal })).json() }
export async function stopFollowingGafferOutcome(o: Pick<GafferOutcome, 'id' | 'revision'>, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}/stop-following`, { method: 'POST', body: json({ revision: o.revision }), signal })).json() }
/** Puts a finished outcome away. Its record and report are kept, and it can be restored. */
/** Gives Gaffer an outcome's decisions, or takes them back. */
export async function setGafferOutcomeAutomation(o: Pick<GafferOutcome, 'id' | 'revision'>, on: boolean, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}/automation`, { method: 'POST', body: json({ revision: o.revision, on }), signal })).json() }
/** Gives one stage its own mode ('yolo' or 'ask'), or '' to follow the outcome. `notSwitched` says its running session still has the old one. */
export async function setGafferStageMode(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, at: number, mode: '' | 'yolo' | 'ask', signal?: AbortSignal): Promise<{ outcome: GafferOutcome; notSwitched: boolean }> { return (await req(`${outcomePath(o.id)}/sessions/${encodeURIComponent(key)}/stages/${at}/mode`, { method: 'POST', body: json(mode === 'yolo' ? { revision: o.revision, mode, confirmed: true } : { revision: o.revision, mode }), signal })).json() }
/** Puts a started outcome on YOLO, or takes it off. `notSwitched` names pipelines whose session in hand still asks. */
export async function answerGafferApproval(o: Pick<GafferOutcome, 'id' | 'revision'>, approve: boolean, signal?: AbortSignal): Promise<{ outcome: GafferOutcome; notSwitched: string[] }> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}/approval`, { method: 'POST', body: json({ revision: o.revision, approve }), signal })).json() }
/** On with `merge`, the confirmation covered merging too: every pipeline then merges by itself once it is green. */
export async function setGafferOutcomeYolo(o: Pick<GafferOutcome, 'id' | 'revision'>, on: boolean, merge = false, signal?: AbortSignal): Promise<{ outcome: GafferOutcome; notSwitched: string[] }> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}/yolo`, { method: 'POST', body: json(on ? { revision: o.revision, on, confirmed: true, ...(merge ? { merge } : {}) } : { revision: o.revision, on }), signal })).json() }
export async function archiveGafferOutcome(o: Pick<GafferOutcome, 'id' | 'revision'>, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}/archive`, { method: 'POST', body: json({ revision: o.revision }), signal })).json() }
export async function restoreGafferOutcome(o: Pick<GafferOutcome, 'id' | 'revision'>, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}/restore`, { method: 'POST', body: json({ revision: o.revision }), signal })).json() }
/** Erases a finished outcome's record for good. Its sessions and pull requests are left alone. */
export async function deleteGafferOutcome(o: Pick<GafferOutcome, 'id' | 'revision'>, signal?: AbortSignal): Promise<void> { await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}?revision=${o.revision}`, { method: 'DELETE', signal }) }
/** Puts one finished pipeline away, or brings it back, without touching the rest of its outcome. */
export async function archiveGafferPipeline(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}/sessions/${encodeURIComponent(key)}/archive`, { method: 'POST', body: json({ revision: o.revision }), signal })).json() }
export async function restoreGafferPipeline(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}/sessions/${encodeURIComponent(key)}/restore`, { method: 'POST', body: json({ revision: o.revision }), signal })).json() }
/** Removes one finished pipeline from its outcome for good. Its session and pull request are left alone. */
export async function deleteGafferPipeline(o: Pick<GafferOutcome, 'id' | 'revision'>, key: string, signal?: AbortSignal): Promise<void> { await req(`/api/v2/gaffer/outcomes/${encodeURIComponent(o.id)}/sessions/${encodeURIComponent(key)}?revision=${o.revision}`, { method: 'DELETE', signal }) }
// Private Factory templates: a plan saved from a finished outcome, versioned, with the machine and sign-ins left to the launch.
export type TemplateSkill = { id: string; name: string; source: string; revision: string }
export type TemplateStage = { kind: string; part?: string; brief?: string; tier: string; tierWhy?: string; /** Left out when the stage holds none. */ skills?: TemplateSkill[] }
export type TemplatePipeline = { title: string; prompt: string; autoMerge: boolean; stages: TemplateStage[]; criteria: { id: string; text: string }[]; /** The title of the pipeline it starts after. */ after?: string }
export type TemplateContent = { name: string; description: string; objective: string; maxReviews: number; hours: number; pipelines: TemplatePipeline[] }
export type TemplateSummary = { id: string; version: number; name: string; description: string; pipelines: number; createdAt: number; updatedAt: number; lastUsedVersion?: number; /** When the newest outcome started from it was made; 0 when none is kept. */ lastUsedAt?: number }
/** A skill the template names that is no longer approved at its revision. `key` is what a launch sends to start without it. */
export type TemplateSkillGap = { pipeline: number; stage: number; id: string; name: string; revision: string; status: 'changed' | 'unavailable'; key: string; /** The revision approved now, for a `changed` gap. */ current?: string }
export type Template = { id: string; version: number; latest: number; versions: number[]; requestId: string; outcomeId: string; createdAt: number; lastUsedVersion?: number; lastUsedAt?: number; content: TemplateContent; skillGaps?: TemplateSkillGap[] }
export type TemplateDiff = {
  from: number; to: number; changed: boolean; nameChanged: boolean; descriptionChanged: boolean; objectiveChanged: boolean; limitsChanged: boolean
  /** The pipelines both versions have run in another order. */ orderChanged?: boolean
  /** The version last used is no longer kept, so `from` is the oldest kept and older changes are not shown. */ olderNotShown?: boolean
  pipelines: { title: string; change: 'added' | 'removed' | 'changed' | 'same'; promptChanged: boolean; autoMergeChanged: boolean; /** It starts after another pipeline than before: `after`, or at once when that is absent. */ afterChanged?: boolean; after?: string; stagesChanged: boolean; stagesBefore: string[]; stagesAfter: string[]
    criteria: { added: string[]; removed: string[]; reworded: { id: string; from: string; to: string }[] }; skills: { stage: string; id: string; name: string; from: string; to: string }[]
    /** Stages kept in their place whose part, brief or tier changed. */ stageEdits: { stage: string; field: 'part' | 'brief' | 'tier'; from: string; to: string }[] }[]
}
export type TemplateLaunchInput = { requestId: string; version: number; projectId: string; tool: string; model?: string; effort?: string; provider?: string; trust: boolean; yolo: boolean; pullLatest?: 'yes' | 'no'; autoReport: boolean; automation: boolean; balanceBelow?: number; /** The merge choice for every pipeline of this start. Absent keeps what each was saved with. */ autoMerge?: boolean; /** As in GafferOutcomeInput. */ yoloMerge?: true; /** Who does each tier's stages, as the crew editor shows it. Absent takes the saved crew. */ crew?: { light: GafferCrewTier; standard: GafferCrewTier; heavy: GafferCrewTier }; skippedSkills?: string[]; confirmed: true }
/** The server leaves out a pipeline's criteria and a stage's skills when there are none; every reader expects a list. */
export function wholeTemplate(template: Template): Template {
  for (const pipeline of template.content?.pipelines ?? []) {
    pipeline.criteria ??= []
    for (const stage of pipeline.stages ??= []) stage.skills ??= []
  }
  return template
}
const templatePath = (id: string) => `/api/v2/gaffer/templates/${encodeURIComponent(id)}`
export async function listGafferTemplates(signal?: AbortSignal): Promise<TemplateSummary[]> { return (await (await req('/api/v2/gaffer/templates', { signal, cache: 'no-store' })).json()).templates }
/** The latest version, or the one asked for. */
export async function getGafferTemplate(id: string, version = 0, signal?: AbortSignal): Promise<Template> { return wholeTemplate(await (await req(version ? `${templatePath(id)}/versions/${version}` : templatePath(id), { signal, cache: 'no-store' })).json()) }
export async function saveGafferTemplate(input: { requestId: string; outcomeId: string; name: string; description?: string; templateId?: string; baseVersion?: number }, signal?: AbortSignal): Promise<Template> { return wholeTemplate(await (await req('/api/v2/gaffer/templates', { method: 'POST', body: json(input), signal })).json()) }
/** A new version of the template: its content, with whatever the person changed. */
export async function editGafferTemplate(id: string, input: { requestId: string; baseVersion: number; content: TemplateContent }, signal?: AbortSignal): Promise<Template> { return wholeTemplate(await (await req(templatePath(id), { method: 'PUT', body: json(input), signal })).json()) }
/** `from` 0 is the version last used (or, when that is no longer kept, the oldest kept); `to` 0 is the latest. */
export async function diffGafferTemplate(id: string, from: number, to: number, signal?: AbortSignal): Promise<TemplateDiff> { return (await req(`${templatePath(id)}/diff?${new URLSearchParams({ ...(from ? { from: String(from) } : {}), ...(to ? { to: String(to) } : {}) })}`, { signal, cache: 'no-store' })).json() }
export async function launchGafferTemplate(id: string, input: TemplateLaunchInput, signal?: AbortSignal): Promise<GafferOutcome> { return (await req(`${templatePath(id)}/launch`, { method: 'POST', body: json(input), signal })).json() }
/** Removes the template and every version; `latest` is the newest version the person saw. Outcomes already started are untouched. */
export async function deleteGafferTemplate(id: string, latest: number, signal?: AbortSignal): Promise<void> { await req(`${templatePath(id)}?version=${latest}`, { method: 'DELETE', signal }) }
export type PathwayAgent = { tool: string; model?: string; effort?: string; provider?: string }
export type PathwayStage = { kind: string; name?: string; prompt?: string; tier?: CrewTier; agent?: PathwayAgent; skills?: string[]; /** Each skill's name when the pathway was last saved; the server sets it. */ skillNames?: Record<string, string> }
/** A person's saved line of stages. `problems` is what would refuse a start on it now; the server sends it and ignores it on a save. */
export type Pathway = { id: string; name: string; description: string; enabled: boolean; stages: PathwayStage[]; createdAt: number; updatedAt: number; problems?: string[] }
export type PathwaySkill = { id: string; name: string; description: string; bytes: number }
const pathwayPath = (id: string) => `/api/v2/gaffer/pathways/${encodeURIComponent(id)}`
const pathwayBody = ({ problems: _, ...pathway }: Partial<Pathway>) => json(pathway)
export async function listGafferPathways(signal?: AbortSignal): Promise<Pathway[]> { return (await (await req('/api/v2/gaffer/pathways', { signal, cache: 'no-store' })).json()).pathways }
export async function getGafferPathway(id: string, signal?: AbortSignal): Promise<Pathway> { return (await req(pathwayPath(id), { signal, cache: 'no-store' })).json() }
export async function createGafferPathway(input: Pick<Pathway, 'name' | 'description' | 'enabled' | 'stages'>, signal?: AbortSignal): Promise<Pathway> { return (await req('/api/v2/gaffer/pathways', { method: 'POST', body: pathwayBody(input), signal })).json() }
/** Replaces the pathway if it is still as it was at its `updatedAt`; otherwise the server answers `pathway_changed`. */
export async function saveGafferPathway(pathway: Pathway, signal?: AbortSignal): Promise<Pathway> { return (await req(pathwayPath(pathway.id), { method: 'PUT', body: pathwayBody(pathway), signal })).json() }
export async function deleteGafferPathway(id: string, signal?: AbortSignal): Promise<void> { await req(pathwayPath(id), { method: 'DELETE', signal }) }
/** The approved skills a stage can take, with the size of the guidance each adds. */
export async function listGafferPathwaySkills(signal?: AbortSignal): Promise<PathwaySkill[]> { return (await (await req('/api/v2/gaffer/pathways/skills', { signal, cache: 'no-store' })).json()).skills }
export type GafferConversation = { id: string; sessionId: string; providerId: string; model: string; /** Overrides the provider's reasoning effort; empty keeps it. */ effort?: string; revision: number; createdAt: number; updatedAt: number }
/** One call of a reet tool by Gaffer in a chat turn. `pending` waits for the person's approval. */
export type TerminalPermissionMode = 'read' | 'propose' | 'update'
/** The in-memory grant for one terminal session. A restart makes every session read again. */
export type TerminalPermission = { sessionId: string; mode: TerminalPermissionMode; revision: number; updatedAt?: number }
export type TerminalAction =
  | { kind: 'output'; sessionId: string; lines: number }
  | { kind: 'inspect'; sessionId: string; view: 'status' | 'files' | 'file' | 'diff'; path?: string }
  | { kind: 'command'; sessionId: string; command: string }
export type TerminalPolicyDecision = { allowed: boolean; requiresConfirmation: boolean; code?: string }
export type GafferTurnTool = { id: string; name: string; args: string; mode: 'ask' | 'allow'; state: 'ran' | 'failed' | 'pending' | 'approved' | 'declined' | 'denied'; result?: string; at: number; terminalAction?: TerminalAction; grantRevision?: number; code?: string }
export type GafferToolMode = 'off' | 'ask' | 'allow'
/** A reet tool Gaffer can be given, with the account's choice for it. */
export type GafferToolChoice = { name: string; title: string; description: string; readOnly: boolean; destructive: boolean; group: string; mode: GafferToolMode }
export async function getGafferTools(signal?: AbortSignal): Promise<GafferToolChoice[]> { return (await (await req('/api/v2/gaffer/tools', { signal, cache: 'no-store' })).json()).tools }
/** Replaces the whole choice: a tool left out is off. */
export async function saveGafferTools(modes: Record<string, string>, signal?: AbortSignal): Promise<GafferToolChoice[]> { return (await (await req('/api/v2/gaffer/tools', { method: 'PUT', body: JSON.stringify({ modes }), signal })).json()).tools }
/** The person's answer to a call Gaffer asked to make: approve runs exactly that call once; decline runs nothing. `forSession` raises a terminal grant from propose to update. */
export async function answerGafferTool(conversation: string, turn: string, tool: string, approve: boolean, forSession = false, signal?: AbortSignal): Promise<GafferTurn> { return (await req(`/api/v2/gaffer/conversations/${encodeURIComponent(conversation)}/turns/${encodeURIComponent(turn)}/tools/${encodeURIComponent(tool)}`, { method: 'POST', body: JSON.stringify({ approve, forSession }), signal })).json() }
const terminalPermissionPath = (session: string) => `/api/v2/gaffer/terminal/sessions/${encodeURIComponent(session)}/permission`
export async function getTerminalPermission(session: string, signal?: AbortSignal): Promise<TerminalPermission> { return (await req(terminalPermissionPath(session), { signal, cache: 'no-store' })).json() }
/** Save a new mode on the revision shown; a stale revision answers `permission_changed`. */
export async function saveTerminalPermission(session: string, mode: TerminalPermissionMode, revision: number, signal?: AbortSignal): Promise<TerminalPermission> { return (await req(terminalPermissionPath(session), { method: 'PUT', body: JSON.stringify({ mode, revision }), signal })).json() }
export type GafferTurn = {
 tools?: GafferTurnTool[]
 goalId?:string;goalRevision?:number;goalNeedsUser?:boolean
  workerGrantRevision?:number
  context?: ContextUse
  id: string; conversationId: string; requestRevision: number; prompt: string; answer: string
  state: 'running' | 'completed' | 'failed' | 'cancelled' | 'interrupted'; providerId: string; providerName: string; model: string
  error?: string; inputTokens: number; outputTokens: number; usageReported: boolean; cut: boolean; startedAt: number; updatedAt: number; finishedAt: number
}
export type ContextFlags = { status:boolean; history:boolean; text:boolean }
export type ContextGrant = ContextFlags & { sessionId:string;revision:number;providerId?:string;providerRevision?:number;model?:string;updatedAt:number }
export type ContextState = { grant:ContextGrant;allowed:ContextFlags;needsReview:boolean;reason?:string;providerId?:string;providerName?:string;providerRevision?:number;model?:string }
export type ContextUse = ContextFlags & { version:number;grantRevision:number;readAt:number;firstSeq?:number;lastSeq?:number;lastEventAt?:number;truncated:boolean;digest:string }
export type ContextSnapshot = {
  version:number;sessionId:string;readAt:number;source:string;shared:ContextFlags;notRead:string[]
  fleet?:{machines:number;sessions:Record<string,number>;lastReportedAt:number}
  session?:{id:string;state?:string;worker?:string;updatedAt?:number;title?:string;goalExcerpt?:string;goalTruncated?:boolean}
  history?:{events:{seq:number;at:number;kind:string;state?:string;toolKind?:string;status?:string;text?:string;truncated?:boolean}[];firstRetainedSeq:number;lastRetainedSeq:number;retainedCount:number;unavailable:boolean;truncated:boolean}
}
export type SessionChoice = { id:string;title:string;state?:string }
/** A session in a grant dialog: its title, and its state once it is not running (an ended session cannot take a message). */
export const sessionChoiceLabel = (s:SessionChoice) => (s.title||s.id)+(s.state&&s.state!=='running'?` (${s.state==='exited'?'ended':s.state})`:'')
export type ContextSettingsResponse = { context:ContextState;scopes?:ContextGrant[];sessions?:SessionChoice[] }
export type WorkerGrant = {sessionId:string;enabled:boolean;revision:number;providerId?:string;providerRevision?:number;model?:string}
export type WorkerMessage = {id:string;sessionId:string;queueId:string;turnId?:string;text:string;state:string;note?:string;revision:number;grantRevision:number;createdAt:number}
export type WorkerSettings = {grant:WorkerGrant;allowed:boolean;needsReview:boolean;reason?:string;providerId?:string;providerRevision?:number;model?:string}
export type WorkerSettingsResponse = {worker:WorkerSettings;messages:WorkerMessage[];sessions?:SessionChoice[];scopes?:WorkerGrant[]}
export async function getWorkerSettings(path:string,signal?:AbortSignal):Promise<WorkerSettingsResponse>{return(await req(path,{signal,cache:'no-store'})).json()}
export async function saveWorkerSettings(path:string,view:WorkerSettings,enabled:boolean,signal?:AbortSignal):Promise<{worker:WorkerSettings}>{return(await req(path,{method:'PUT',body:JSON.stringify({sessionId:view.grant.sessionId,revision:view.grant.revision,enabled,providerId:view.providerId??'',providerRevision:view.providerRevision??0,model:view.model??''}),signal})).json()}
export async function interruptWorkerMessage(path:string,message:WorkerMessage,signal?:AbortSignal):Promise<{message:WorkerMessage}>{const url=new URL(path,location.origin);url.pathname+=`/messages/${encodeURIComponent(message.id)}/interrupt`;return(await req(url.pathname+url.search,{method:'POST',body:JSON.stringify({revision:message.revision,confirm:true}),signal})).json()}
export type GoalPins={providerId:string;providerRevision:number;model:string;contextRevision:number;workerRevision:number}
export type GafferGoal=GoalPins&{id:string;conversationId:string;sessionId:string;revision:number;text:string;state:string;note:string;maxReviews:number;usedReviews:number;waitingOnWorker?:boolean;reviewFailed?:boolean;noStep?:boolean;/** What Gaffer would do about a stage its review brought back, and why. Advice only. */advice?:{choice:string;why:string;text?:string};expiresAt:number;createdAt:number;updatedAt:number;nextAt:number;lastSeq:number;lastObservedAt?:number;lastReviewedAt?:number;activeTurnId?:string;pendingId?:string;summary?:string;inputTokens:number;outputTokens:number;usageReported:boolean}
export type GafferGoalView={goal:GafferGoal|null;pins:GoalPins;allowed:boolean;reason?:string;setupAllowed?:boolean;providerName?:string;requiresProviderAccess?:boolean;conversationRevision?:number}
export async function setupGafferGoal(id:string,input:GoalPins&{revision:number;conversationRevision:number;confirmed:true;action:'start'|'resume';text?:string;maxReviews?:number;hours?:number},signal?:AbortSignal):Promise<GafferGoalView>{return(await req(goalPath(id)+'/setup',{method:'POST',body:JSON.stringify(input),signal})).json()}
export type GafferGoalOverview={goal:GafferGoal;session?:{id:string;agentId:string;title:string;state:string};available:boolean;attention:boolean;reason?:string;workerUsageLimited?:boolean;workerUsageLimitedAt?:number;delivery?:WorkerMessage}
export type GafferGoalOverviewView={goals:GafferGoalOverview[];readAt:number}
export async function listGafferGoals(signal?:AbortSignal,quiet=false):Promise<GafferGoalOverviewView>{return(await req('/api/v2/gaffer/goals',{signal,cache:'no-store'},quiet)).json()}
const goalPath=(id:string)=>`/api/v2/gaffer/conversations/${encodeURIComponent(id)}/goal`
export async function getGafferGoal(id:string,signal?:AbortSignal):Promise<GafferGoalView>{return(await req(goalPath(id),{signal,cache:'no-store'})).json()}
export async function controlGafferGoal(id:string,revision:number,action:string,pins:GoalPins,confirmed:boolean,signal?:AbortSignal):Promise<GafferGoalView>{return(await req(goalPath(id)+'/control',{method:'POST',body:JSON.stringify({revision,action,pins,confirmed}),signal})).json()}
export type GafferConversationView = { conversation: GafferConversation; turns: GafferTurn[]; context?:ContextState;messages?:WorkerMessage[];goal?:GafferGoal }
export async function getContextSettings(path:string,signal?:AbortSignal):Promise<ContextSettingsResponse>{
  return (await req(path,{signal,cache:'no-store'})).json()
}
export async function previewContext(path:string,flags:ContextFlags,signal?:AbortSignal):Promise<{context:ContextSnapshot}>{
  const url=new URL(path,location.origin);url.pathname+='/preview'
  return (await req(url.pathname+url.search,{method:'POST',body:JSON.stringify(flags),signal,cache:'no-store'})).json()
}
export async function saveContext(path:string,view:ContextState,flags:ContextFlags,signal?:AbortSignal):Promise<ContextSettingsResponse>{
  return (await req(path,{method:'PUT',body:JSON.stringify({...flags,revision:view.grant.revision,providerId:view.providerId??'',providerRevision:view.providerRevision??0,model:view.model??''}),signal})).json()
}
const gafferConversationPath = (id: string) => `/api/v2/gaffer/conversations/${encodeURIComponent(id)}`
const gafferSignal = (signal?: AbortSignal) => signal ? AbortSignal.any([signal, AbortSignal.timeout(20_000)]) : AbortSignal.timeout(20_000)
export async function listGafferConversations(signal?: AbortSignal): Promise<{conversations:GafferConversation[]}> {
  return (await req('/api/v2/gaffer/conversations?all=true', {signal:gafferSignal(signal),cache:'no-store'})).json()
}
export async function getGafferConversation(sessionId: string, signal?: AbortSignal): Promise<GafferConversationView> {
  return (await req(`/api/v2/gaffer/conversations?${new URLSearchParams({sessionId})}`, {signal: gafferSignal(signal), cache: 'no-store'})).json()
}
export async function createGafferConversation(sessionId: string, providerId: string, model: string, signal?: AbortSignal, effort = ''): Promise<GafferConversationView> {
  return (await req('/api/v2/gaffer/conversations', {method:'POST',body:json({sessionId,providerId,model,effort}),signal:gafferSignal(signal)})).json()
}
export async function configureGafferConversation(c: GafferConversation, providerId: string, model: string, signal?: AbortSignal, effort = ''): Promise<GafferConversationView> {
  return (await req(gafferConversationPath(c.id), {method:'PATCH',body:json({revision:c.revision,sessionId:c.sessionId,providerId,model,effort}),signal:gafferSignal(signal)})).json()
}
export async function sendGafferMessage(c: GafferConversation, id: string, text: string, signal?: AbortSignal,relay=false): Promise<GafferTurn> {
  return (await req(`${gafferConversationPath(c.id)}/turns`, {method:'POST',body:json({id,revision:c.revision,text,...(relay?{relay:true}:{})}),signal:gafferSignal(signal)})).json()
}
export async function cancelGafferAnswer(c: GafferConversation, id: string, signal?: AbortSignal): Promise<void> {
  await req(`${gafferConversationPath(c.id)}/turns/${encodeURIComponent(id)}/cancel`, {method:'POST',body:'{}',signal:gafferSignal(signal)})
}
export async function removeGafferConversation(c: GafferConversation, signal?: AbortSignal): Promise<void> {
  await req(gafferConversationPath(c.id), {method:'DELETE',body:json({revision:c.revision}),signal:gafferSignal(signal)})
}
export function gafferTurnEventsURL(conversation: string, id: string): string {
  return `${gafferConversationPath(conversation)}/turns/${encodeURIComponent(id)}/events`
}

export async function getAuthStatus(): Promise<AuthStatus> {
  return (await req('/api/v2/auth/status')).json()
}
export async function setupAccount(data: { name: string; email: string; password: string }, bootstrapToken = ''): Promise<User> {
  const headers: Record<string, string> = {}
  if (bootstrapToken) headers['X-Reet-Token'] = bootstrapToken
  return (await req('/api/v2/auth/setup', { method: 'POST', body: json(data), headers })).json()
}
export async function signUpAccount(data: { name: string; email: string; password: string }): Promise<User> {
  return (await req('/api/v2/auth/signup', { method: 'POST', body: json(data) })).json()
}
export async function signInAccount(email: string, password: string): Promise<User> {
  return (await req('/api/v2/auth/sign-in', { method: 'POST', body: json({ email, password }) })).json()
}
export async function getSsoIdentity(): Promise<import('./sso').SsoIdentity> {
  return (await req('/api/v2/auth/oidc/identity')).json()
}
export async function unlinkSsoIdentity(): Promise<void> {
  await req('/api/v2/auth/oidc/identity', { method: 'DELETE' })
}
export async function getAdminSso(): Promise<import('./sso').AdminSso> {
  return (await req('/api/v2/admin/sso')).json()
}
/** The owner saves the whole set of single sign-on switches; a refusal's `field` says which one. */
export async function saveAdminSso(settings: import('./sso').SsoSettings): Promise<import('./sso').AdminSso> {
  return (await req('/api/v2/admin/sso', { method: 'PATCH', body: json(settings) })).json()
}
export async function signOutAccount(): Promise<void> {
  await req('/api/v2/auth/sign-out', { method: 'POST', body: json({}) })
}
export async function listSkills({ tab, q, sort, tags, env, machine, only, library }: SkillQuery): Promise<{ skills: Skill[]; counts: Counts }> {
  const p = new URLSearchParams({ tab, q, sort })
  if (tags?.length) p.set('tag', tags.join(','))
  if (env) p.set('env', env)
  if (machine) p.set('machine', machine)
  if (only) p.set('only', only)
  if (library) p.set('library', '1')
  return (await req(`/api/skills?${p}`)).json()
}
export async function addSkill(input: string, flags: Flags = {}): Promise<AddResult> {
  return (await req('/api/skills', { method: 'POST', body: json({ input, ...flags }) })).json()
}
export async function patchSkill(id: string, flags: Flags): Promise<Skill> {
  return (await req('/api/skill', { method: 'PATCH', body: json({ id, ...flags }) })).json()
}
export async function tagSkills(ids: string[], add: string[], remove: number[]): Promise<{ tagged: number }> {
  return (await req('/api/skills/tags', { method: 'POST', body: json({ ids, add, remove }) })).json()
}

// The Skills page: one API keyed by library item. Likes, notes, tags and lists keep their endpoints, keyed by each
// row's shelfId.
export type HealthState = 'ok' | 'installing' | 'removing' | 'failed' | 'offline' | 'blocked' | 'copying' | 'copy-failed' | 'getting' | 'fetch-failed' | 'off' | 'untouched'
/** canSkipFile: a file reet will not hold stopped the copy, so it can be copied without it. noRetry: it has to change first. */
export type SkillHealth = { state: HealthState; pending: number; total: number; hosts: string[]; reason?: string; canSkipFile?: boolean; noRetry?: boolean; machines: { host: string; agentId?: string; state: string; detail?: string }[] }
export type SkillRow = {
  id: string
  shelfId: string
  name: string
  description: string
  status: 'active' | 'archived'
  originKind: 'written' | 'imported' | 'kept'
  origin: string
  yours: boolean
  published: boolean
  publicUrl?: string
  hasCopy: boolean
  liked: boolean
  notes: string
  tags: Tag[]
  lists: ListRef[]
  health: SkillHealth
  upgradedFrom?: 'parked' | 'removed'
  editedOn?: { agentId: string; host: string }
  /** When the skill came into the library, in Unix milliseconds. */
  createdAt?: number
  /** Why a published skill's public page no longer follows it: it keeps the version before. */
  publicProblem?: string
  /** Why Use this version could not take editedOn's copy, when it tried: for example a file reet won't copy. */
  editedOnProblem?: string
}
export type NewSkill = { name: string; copies: { agentId: string; host: string; folder: string; digest?: string; seenAt?: number }[]; digestsDiffer: boolean }
/** What the machines are doing over every skill (deleted ones still coming off included), each machine counted once. */
export type SkillWork = { failed: number; installing: number; removing: number; updating: number; needsUpdate?: number; needsUpdateHost?: string; needsNewerController?: number; needsNewerControllerHost?: string; paused?: number; pausedHost?: string }
export type BuiltinSkill = Pick<Skill, 'id' | 'name' | 'url' | 'description' | 'source'>
export type SkillsPageData = { builtins?: BuiltinSkill[]; skills: SkillRow[]; counts: { active: number; archived: number }; newOnMachines: NewSkill[]; machines: number; notice: { parked: number; removed: number } | null; work: SkillWork }

/** One tab of the Skills page, with both tabs' counts. */
export async function loadSkillsPage(status: 'active' | 'archived', builtins = false): Promise<SkillsPageData> {
  return (await req(`/api/v2/skills?status=${encodeURIComponent(status)}${builtins ? '&builtins=1' : ''}`)).json()
}
/**
 * Archive or Restore. The answer is the page for tab, the tab the person is on, so pruning never switches tabs.
 * Without tab it is the tab the skills went to, which is where an Undo puts them back in their places.
 */
export async function setSkillStatus(ids: string[], status: 'active' | 'archived', tab?: 'active' | 'archived'): Promise<SkillsPageData> {
  return (await req('/api/v2/skills/status', { method: 'POST', body: json(tab ? { ids, status, tab } : { ids, status }) })).json()
}
/**
 * Delete. It throws an ApiError naming the skills in `names`, and deletes nothing, when one of them is a skill you
 * wrote (code 'written') unless writtenConfirmed, or one reet has no copy of (code 'no-copy') unless noCopyConfirmed.
 */
export async function deleteSkills(ids: string[], opts: { noCopyConfirmed?: boolean; writtenConfirmed?: boolean } = {}): Promise<void> {
  await req('/api/v2/skills/delete', { method: 'POST', body: json({ ids, noCopyConfirmed: opts.noCopyConfirmed ?? false, writtenConfirmed: opts.writtenConfirmed ?? false }) })
}
export async function undeleteSkills(ids: string[]): Promise<void> {
  await req('/api/v2/skills/undelete', { method: 'POST', body: json({ ids }) })
}
/**
 * Retry a skill reet could not fetch or copy; resolves to how many skills the server cleared to try again. With
 * withoutBlocked it is Copy without it: the skill is copied, now and later, without the files reet will not hold.
 */
export async function retrySkill(id: string, withoutBlocked = false): Promise<number> {
  const body = withoutBlocked ? { items: [id], withoutBlocked: true } : { items: [id] }
  const r = await (await req('/api/v2/skills/retry', { method: 'POST', body: json(body) })).json() as { retried?: number }
  return r.retried ?? 0
}
/** The Sync page: each machine and what it is doing, and what the machines did, newest first (GET /api/v2/sync/skills). */
export type SkillPolicy = 'legacy' | 'scan-only' | 'backup-only' | 'follow-core'
/** What following the library would change on one machine, from its last full scan. The lists are empty unless `compared`. */
export type LibraryFollow = { state: 'compared' | 'not_reported' | 'incomplete' | 'too_many' | 'stale' | 'paused'; /** The server's clock, in unix milliseconds. */ reportedAt?: number; add: string[]; replace: string[]; remove: { name: string; reason: 'archived' | 'deleted' }[]; /** How many skills reet does not know. */ leave: number }
export type SyncMachineState = Exclude<SkillPolicy, 'legacy'> | 'ok' | 'installing' | 'removing' | 'updating' | 'failed' | 'offline' | 'blocked' | 'paused' | 'needs-update' | 'needs-newer-controller'
/** Whether one agent reads the skills a machine holds; note says why when it is not plainly reached. */
export type SkillReach = { tool: string; label: string; state: 'reached' | 'partly' | 'not'; note: string }
export type SyncFailure = { name: string; detail: string; folder?: string; digest?: string; reason?: string }
export type SyncMachine = { agentId: string; host: string; paused: boolean; online: boolean; protocol: number; skillPolicy?: SkillPolicy; state: SyncMachineState; failed: SyncFailure[]; /** own-folder failures dismissed until their copy digest changes */ dismissed?: SyncFailure[]; waiting: string[]; lastSeen: number; /** false when it is enrolled but has no card on Machines */ listed?: boolean; /** which agents read this machine's skills; empty when it holds none */ reach?: SkillReach[]; /** why a blocked machine leaves skills alone */ blocked?: 'allow-apply' | 'locked' | 'other-enrolment' | '' }
export type SkillActivity = { at: number; host: string; name: string; action: string; detail: string }
export type SyncSkills = { machines: SyncMachine[]; activity: SkillActivity[]; work: SkillWork; active: number }
export async function loadSyncSkills(signal?: AbortSignal): Promise<SyncSkills> {
  return (await req('/api/v2/sync/skills', { signal })).json()
}
/** Retry: ask a machine to try skills that failed there again on its next poll. Resolves to the names it was asked. */
export async function retryMachineSkills(agentId: string, names: string[]): Promise<string[]> {
  const r = await (await req('/api/v2/sync/skills/retry', { method: 'POST', body: json({ agentId, names }) })).json() as { names?: string[] }
  return r.names ?? []
}
/** Remove copy: ask a machine to remove one skill's copy from one agent's own skills folder. The machine refuses a
 *  copy that differs from the library's unless force is set. */
export async function removeMachineCopy(agentId: string, folder: string, name: string, force = false): Promise<void> {
  await req('/api/v2/sync/skills/remove-copy', { method: 'POST', body: json(force ? { agentId, folder, name, force: true } : { agentId, folder, name }) })
}
/** Compare copy: ask a machine for the files of one own-folder copy. */
export async function compareMachineCopy(agentId: string, folder: string, name: string): Promise<void> {
  await req('/api/v2/sync/skills/compare-copy', { method: 'POST', body: json({ agentId, folder, name }) })
}
export type OwnCopyChange = { path: string; kind: 'added' | 'removed' | 'modified'; binary?: boolean; diff?: string }
export type OwnCopyComparison = { state: 'waiting' | 'compared' | 'error'; error?: string; folder: string; name: string; copyDigest?: string; libraryRevision?: string; libraryDigest?: string; changes: OwnCopyChange[] }
/** The last comparison of one own-folder copy with the library's skill. */
export async function machineCopyComparison(agentId: string, folder: string, name: string, signal?: AbortSignal): Promise<OwnCopyComparison> {
  const q = new URLSearchParams({ agentId, folder, name })
  return (await req(`/api/v2/sync/skills/compare-copy?${q}`, { signal }, true)).json()
}
/** Use the compared copy as the library skill, after confirmation. */
export async function useMachineCopyAsLibrary(agentId: string, folder: string, name: string, digest: string, revision: string): Promise<{ updated?: boolean }> {
  return (await req('/api/v2/sync/skills/use-copy', { method: 'POST', body: json({ agentId, folder, name, digest, revision }) })).json()
}
/** Dismiss one own-folder copy until its copy digest changes. */
export async function dismissMachineCopy(agentId: string, folder: string, name: string, digest: string): Promise<void> {
  await req('/api/v2/sync/skills/dismiss-copy', { method: 'POST', body: json({ agentId, folder, name, digest }) })
}
/** Show a dismissed own-folder copy again. */
export async function undoDismissMachineCopy(agentId: string, folder: string, name: string): Promise<void> {
  await req('/api/v2/sync/skills/undo-dismiss-copy', { method: 'POST', body: json({ agentId, folder, name }) })
}
/** The skills New on a machine, for Home's Waiting for you and the bell, without the whole Skills page. A background
 *  read: it does not drive the progress bar. */
export async function loadNewSkills(signal?: AbortSignal): Promise<NewSkill[]> {
  return ((await (await req('/api/v2/skills/new', signal ? { signal } : {}, true)).json()) as { newOnMachines?: NewSkill[] }).newOnMachines ?? []
}
/** Keep or Archive skills new on a machine; from is the agent whose copy to take, needed when the copies differ. */
export async function decideNewSkills(names: string[], action: 'keep' | 'archive', from?: string): Promise<void> {
  await req('/api/v2/skills/new', { method: 'POST', body: json(from ? { names, action, from } : { names, action }) })
}
export async function skillNotice(action: 'dismiss' | 'restore-parked'): Promise<void> {
  await req('/api/v2/skills/notice', { method: 'POST', body: json({ action }) })
}
/** Use this version: take the machine's backup of its edit as the skill's next revision. */
export async function useMachineVersion(id: string, agentId: string): Promise<{ publicProblem?: string }> {
  return (await req(`/api/v2/skills/${encodeURIComponent(id)}/use-version`, { method: 'POST', body: json({ agentId }) })).json()
}
/** What changed at an imported skill's original, against reet's copy: GET /api/v2/skills/{id}/original. revision is
 *  what the confirmation names: "" for a skill reet has no copy of yet. */
export type OriginalChanges = { changes: { path: string; kind: 'added' | 'removed' | 'modified' }[]; state: 'equal' | 'changed' | 'unknown'; digest: string; revision: string; edited: boolean }
export async function originalChanges(id: string): Promise<OriginalChanges> {
  return (await req(`/api/v2/skills/${encodeURIComponent(id)}/original`)).json()
}
/** Update from original, confirmed: the digest and revision the changes were shown for. It refuses with 409 when either
 *  moved on since. updated is false when the original matched reet's copy after all. */
export async function updateFromOriginal(id: string, digest: string, revision: string): Promise<{ updated: boolean; edited: boolean; publicProblem?: string }> {
  return (await req(`/api/v2/skills/${encodeURIComponent(id)}/original`, { method: 'POST', body: json({ digest, revision }) })).json()
}
/** Publish or Unpublish a library skill. It throws an ApiError with the reason when it can't: code 'username-needed'
 *  while the person has no publishing username, else 'not-publishable'. A written skill becomes the version `updatedAt`, with
 *  the text of the version `before`. */
export async function publishSkill(id: string, isPublic: boolean): Promise<{ published: boolean; publicUrl: string; before: number; updatedAt: number }> {
  return (await req(`/api/v2/skills/${encodeURIComponent(id)}/publish`, { method: 'POST', body: json({ public: isPublic }) })).json()
}
/** A library skill's files at its head revision, for Write a skill. data is base64. */
export type SkillContentFile = { path: string; data: string; executable: boolean }
export type SkillContent = { id: string; name: string; revision: string; published?: boolean; files: SkillContentFile[] }
export async function getSkillContent(id: string): Promise<SkillContent> {
  return (await req(`/api/v2/skills/${encodeURIComponent(id)}/content`)).json()
}
/** Saves an edit as the skill's next revision; revision is the one it edits. publicProblem says why a public page
 *  could not follow. */
export async function saveSkillContent(id: string, revision: string, files: SkillContentFile[]): Promise<{ revision: string; publicProblem?: string }> {
  return (await req(`/api/v2/skills/${encodeURIComponent(id)}/content`, { method: 'PUT', body: json({ revision, files }) })).json()
}
/** imported counts every skill named; created the ones that were not in the library before. */
export async function importText(text: string): Promise<{ imported: number; created?: number; errors: string[] }> {
  return (await req('/api/import', { method: 'POST', body: json({ text }) })).json()
}
export async function exportAll(includeEvents = true, format: 'json' | 'md' | 'csv' = 'json', filters?: SkillQuery): Promise<Blob> {
  const p = new URLSearchParams()
  if (format === 'json') {
    if (!includeEvents) p.set('events', '0')
  } else {
    p.set('format', format)
    if (filters) {
      p.set('tab', filters.tab)
      p.set('q', filters.q)
      p.set('sort', filters.sort)
      if (filters.stage) p.set('stage', filters.stage)
      if (filters.tags?.length) p.set('tag', filters.tags.join(','))
      if (filters.env) p.set('env', filters.env)
      if (filters.machine) p.set('machine', filters.machine)
      if (filters.only) p.set('only', filters.only)
    }
  }
  const qs = p.toString()
  return (await req(`/api/export${qs ? `?${qs}` : ''}`)).blob()
}
export async function restoreAll(data: unknown): Promise<{ restored: number; skipped?: string[] }> {
  return (await req('/api/restore', { method: 'POST', body: json(data) })).json()
}
/** The library with each skill's current files, as the .tar.gz an import on another reet takes. */
export async function exportLibraryArchive(): Promise<Blob> {
  return (await req('/api/v2/skills/export')).blob()
}
/** What an archive import brought back: skills restored, how many with their files, names left out because the
 *  library already has them, and skills whose files reet would not hold, each with why. */
export type LibraryImport = { restored: number; withFiles: number; skipped: string[]; refused: { name: string; reason: string }[] }
/** Sends the archive as it is. The marker header is what a form from another website cannot add. */
export async function importLibraryArchive(file: Blob): Promise<LibraryImport> {
  return (await req('/api/v2/skills/import', { method: 'POST', body: file, headers: { 'Content-Type': 'application/gzip', 'X-Reet-Import': '1' } })).json()
}
export async function listTokens(): Promise<{ tokens: APIToken[] }> {
  return (await req('/api/v2/tokens')).json()
}
export async function getMCPAccess(): Promise<MCPAccess> {
  return (await req('/api/v2/mcp')).json()
}
export async function saveMCPAccess(settings: Partial<Pick<MCPAccess, 'enabled' | 'browserEnabled' | 'browserScope' | 'factory'>>): Promise<MCPAccess> {
  return (await req('/api/v2/mcp', { method: 'PATCH', body: json(settings) })).json()
}
export async function createMCPConnection(name: string, scope: string, expiresInDays: number, yoloPermission: MCPYoloPermission = 'off'): Promise<{ connection: MCPConnection; token: string }> {
  return (await req('/api/v2/mcp/connections', { method: 'POST', body: json({ name, scope, expiresInDays, yoloPermission }) })).json()
}
export async function updateMCPConnection(id: number, data: { yoloPermission?: MCPYoloPermission; name?: string; scope?: string; enabled?: boolean; expiresInDays?: number }): Promise<MCPAccess> {
  return (await req(`/api/v2/mcp/connections/${id}`, { method: 'PATCH', body: json(data) })).json()
}
export async function rotateMCPConnection(id: number): Promise<{ connection: MCPConnection; token: string }> {
  return (await req(`/api/v2/mcp/connections/${id}/rotate`, { method: 'POST', body: '{}' })).json()
}
/** The page's test button: the server's own answer for this account, not a stored client secret. */
export type MCPTestResult = { ok: boolean; message: string }
export async function testMCPConnection(): Promise<MCPTestResult> {
  return (await req('/api/v2/mcp/test', { method: 'POST', body: '{}' })).json()
}
export async function revokeMCPConnection(id?: number): Promise<void> {
  await req(`/api/v2/mcp/connections${id === undefined ? '' : `/${id}`}`, { method: 'DELETE' })
}
export async function getMCPConsent(query: string): Promise<MCPConsent> {
  return (await req(`/api/v2/mcp/authorization?${query}`)).json()
}
export async function answerMCPConsent(query: string, approve: boolean, scope: string, yoloPermission: MCPYoloPermission = 'off'): Promise<{ redirect: string }> {
  return (await req('/api/v2/mcp/authorization', { method: 'POST', body: json({ query, approve, scope, yoloPermission }) })).json()
}
export async function getBrowserMCPTools(): Promise<{ tools: MCPTool[] }> {
  return (await req('/api/v2/mcp/browser/tools')).json()
}
export async function callBrowserMCP(name: string, args: Record<string, unknown>): Promise<Record<string, unknown>> {
  return (await req('/api/v2/mcp/browser/call', { method: 'POST', body: json({ name, arguments: args }) })).json()
}
/** A code for one machine to enrol with: `expiresAt` is unix seconds. Shown once; the server keeps no copy to read back. */
export async function createEnrolCode(): Promise<{ code: string; expiresAt: number }> {
  return (await req('/api/v2/sync/enrol-codes', { method: 'POST', body: json({}) })).json()
}
export async function createToken(name: string): Promise<{ id: number; name: string; token: string; createdAt: number }> {
  return (await req('/api/v2/tokens', { method: 'POST', body: json({ name }) })).json()
}
export async function revokeToken(id: number): Promise<void> {
  await req(`/api/v2/tokens?id=${id}`, { method: 'DELETE' })
}
export async function listOperatorTokens(): Promise<{ tokens: OperatorToken[] }> {
  return (await req('/api/v2/admin/operator-tokens')).json()
}
export async function createOperatorToken(name: string, expiresInDays: number): Promise<OperatorToken & { token: string }> {
  return (await req('/api/v2/admin/operator-tokens', { method: 'POST', body: json({ name, expiresInDays }) })).json()
}
export async function revokeOperatorToken(id: number): Promise<void> {
  await req(`/api/v2/admin/operator-tokens?id=${id}`, { method: 'DELETE' })
}
export async function listAdminUsers(): Promise<{ users: UserMeta[] }> {
  return (await req('/api/v2/admin/users')).json()
}
export async function updateAdminUser(data: { id: number; role?: string; disabled?: boolean }): Promise<{ users: UserMeta[] }> {
  return (await req('/api/v2/admin/users', { method: 'PATCH', body: json(data) })).json()
}
/** Deletes the account. The answer is what is left to do by hand on its machines, "" for nothing. */
export async function deleteAdminUser(id: number): Promise<string> {
  const res = await req(`/api/v2/admin/users?id=${id}`, { method: 'DELETE' })
  return res.status === 204 ? '' : ((await res.json()).message ?? '')
}
export async function resetUserPassword(id: number): Promise<{ password?: string; emailed?: boolean; email?: string }> {
  return (await req('/api/v2/admin/users/reset', { method: 'POST', body: json({ id }) })).json()
}
export async function revokeUserTokens(id: number): Promise<void> {
  await req('/api/v2/admin/users/revoke', { method: 'POST', body: json({ id }) })
}
export async function transferOwner(id: number): Promise<{ users: UserMeta[] }> {
  return (await req('/api/v2/admin/users/transfer', { method: 'POST', body: json({ id }) })).json()
}
export async function createInvite(email: string, role: string): Promise<{ url: string; token: string; email: string; role: string; expiresAt: number; emailed?: boolean }> {
  return (await req('/api/v2/admin/invites', { method: 'POST', body: json({ email, role }) })).json()
}
export async function getInvite(token: string): Promise<Invite> {
  return (await req(`/api/v2/auth/invite?token=${encodeURIComponent(token)}`)).json()
}
export async function joinAccount(data: { token: string; name: string; password: string }): Promise<User> {
  return (await req('/api/v2/auth/join', { method: 'POST', body: json(data) })).json()
}
export async function listEnvironments(): Promise<{ environments: Environment[]; machines: Machine[] }> {
  return (await req('/api/environments')).json()
}
export async function listTags(): Promise<{ tags: Tag[] }> {
  return (await req('/api/tags')).json()
}
export async function addSkillTags(id: string, add: string[], remove: number[]): Promise<Skill> {
  return (await req('/api/skill/tags', { method: 'POST', body: json({ id, add, remove }) })).json()
}
export async function renameTag(id: number, name: string): Promise<void> {
  await req('/api/tag', { method: 'PATCH', body: json({ id, name }) })
}
export async function mergeTags(from: number, into: number): Promise<void> {
  await req('/api/tags/merge', { method: 'POST', body: json({ from, into }) })
}
export type EventPage = {
  events: Event[]
  has_more?: boolean
  next_before?: number | null
  next_after?: number | null
}
export async function listEvents(limit = 20, skill?: string, options: { before?: number; after?: number; action?: string; source?: string } = {}): Promise<EventPage> {
  const p = new URLSearchParams({ limit: String(limit) })
  if (skill) p.set('skill', skill)
  if (options.before) p.set('before', String(options.before))
  if (options.after) p.set('after', String(options.after))
  if (options.action) p.set('action', options.action)
  if (options.source) p.set('source', options.source)
  return (await req(`/api/events?${p}`)).json()
}
export type AdminStatus = {
  version: string
  commit: string
  db: { path: string; size: number }
  counts: Counts
  environments: Environment[]
  events: Event[]
  skillsSh: boolean
  metaLastOK: string
  metaLastError: string
  topics: { lastSynced: string; lastError: string }
  settings: { refreshEnabled: boolean; topicsEnabled: boolean; linkListsEnabled: boolean; rollupIndividual: boolean; pruneServerEnvironmentsDays: number; instanceName: string }
}
export async function getAdminStatus(): Promise<AdminStatus> {
  return (await req('/api/admin/status')).json()
}
export async function saveAdminSettings(settings: { refreshEnabled?: boolean; topicsEnabled?: boolean; linkListsEnabled?: boolean; rollupIndividual?: boolean; pruneServerEnvironmentsDays?: number; instanceName?: string }): Promise<void> {
  await req('/api/admin/settings', { method: 'PATCH', body: json(settings) })
}
export type SoftwareMirrorStatus = { enabled: boolean; preferred?: boolean; cached: boolean; size?: number; digest?: string; version?: string; changedBy?: string; changedAt?: number }
export async function getSoftwareMirror(): Promise<SoftwareMirrorStatus> {
  return (await req('/api/v2/settings/software-mirror')).json()
}
// preferred has machines try this controller before the registry; it needs the mirror on.
export async function setSoftwareMirror(change: { enabled?: boolean; preferred?: boolean }): Promise<SoftwareMirrorStatus> {
  return (await req('/api/v2/settings/software-mirror', { method: 'PUT', body: json(change) })).json()
}
export async function cacheSoftwareMirror(): Promise<SoftwareMirrorStatus> {
  return (await req('/api/v2/settings/software-mirror/cache', { method: 'POST', body: json({}) })).json()
}

export type YoloSetting = { allowed: boolean; changedBy?: string; changedAt?: number }
export async function getYoloSetting(): Promise<YoloSetting> {
  return (await req('/api/v2/settings/yolo')).json()
}
export async function setYoloSetting(allowed: boolean): Promise<YoloSetting> {
  return (await req('/api/v2/settings/yolo', { method: 'PUT', body: json({ allowed }) })).json()
}

export type BranchPruneSetting = { afterWorktree: boolean; changedBy?: string; changedAt?: number }
export async function getBranchPruneSetting(): Promise<BranchPruneSetting> {
  return (await req('/api/v2/settings/branch-prune')).json()
}
export async function setBranchPruneSetting(afterWorktree: boolean): Promise<BranchPruneSetting> {
  return (await req('/api/v2/settings/branch-prune', { method: 'PUT', body: json({ afterWorktree }) })).json()
}
export async function getBuildInfo(): Promise<{ version: string; commit: string; features?: string[] }> {
  return (await req('/api/version')).json()
}
export async function listLists(): Promise<{ lists: SharedList[]; linkEnabled: boolean; userId?: number }> {
  return (await req('/api/v2/lists')).json()
}
export async function getList(id: number): Promise<ListDetail> {
  return (await req(`/api/v2/lists/${id}`)).json()
}
export async function getPublicList(slug: string): Promise<ListDetail> {
  return (await req(`/api/v2/public/lists/${encodeURIComponent(slug)}`)).json()
}
export async function createList(data: { name: string; description: string; visibility: string; audience?: Audience }): Promise<ListDetail> {
  return (await req('/api/v2/lists', { method: 'POST', body: json(data) })).json()
}
export async function updateList(id: number, data: { name?: string; description?: string; visibility?: string; audience?: Audience }): Promise<ListDetail> {
  return (await req(`/api/v2/lists/${id}`, { method: 'PATCH', body: json(data) })).json()
}
export async function deleteList(id: number): Promise<void> {
  await req(`/api/v2/lists/${id}`, { method: 'DELETE' })
}
export async function addListSkill(id: number, data: { id?: string; input?: string; note?: string }): Promise<ListDetail> {
  return (await req(`/api/v2/lists/${id}/skills`, { method: 'POST', body: json(data) })).json()
}
/** Several skills at once (100 at most); each is answered for, so one that is refused does not stop the rest. */
export async function addListSkills(id: number, ids: string[]): Promise<{ results: { ok: boolean; id: string; name?: string; message?: string }[] }> {
  return (await req(`/api/v2/lists/${id}/skills/bulk`, { method: 'POST', body: json({ inputs: ids.map(id => ({ id })) }) })).json()
}
export async function updateListSkill(id: number, skillId: string, note: string): Promise<ListDetail> {
  return (await req(`/api/v2/lists/${id}/skills`, { method: 'PATCH', body: json({ id: skillId, note }) })).json()
}
/** Takes skills off a list, 100 at most: all of them, or none when one is not on it. */
export async function removeListSkill(id: number, ...skills: string[]): Promise<ListDetail> {
  return (await req(`/api/v2/lists/${id}/skills?${new URLSearchParams(skills.map(skill => ['id', skill]))}`, { method: 'DELETE' })).json()
}
/** `ids` is every skill of the list, in the new order. A set that is not the list as it stands is a 409, `list_changed`. */
export async function setListOrder(id: number, ids: string[]): Promise<ListDetail> {
  return (await req(`/api/v2/lists/${id}/order`, { method: 'PUT', body: json({ ids }) })).json()
}
export async function addListMember(id: number, email: string, role: string): Promise<ListDetail> {
  return (await req(`/api/v2/lists/${id}/members`, { method: 'POST', body: json({ email, role }) })).json()
}
export async function updateListMember(id: number, userId: number, role: string): Promise<ListDetail> {
  return (await req(`/api/v2/lists/${id}/members`, { method: 'PATCH', body: json({ userId, role }) })).json()
}
export async function removeListMember(id: number, userId: number): Promise<ListDetail> {
  return (await req(`/api/v2/lists/${id}/members?userId=${userId}`, { method: 'DELETE' })).json()
}
export async function transferList(id: number, userId: number): Promise<ListDetail> {
  return (await req(`/api/v2/lists/${id}/transfer`, { method: 'POST', body: json({ userId }) })).json()
}
/** Adds every skill of the list to the library, or the ones `ids` names (100 at most). */
export async function addListToShelf(id: number, status: 'active' | 'archived' = 'active', ids?: string[]): Promise<{ added: number }> {
  return (await req(`/api/v2/lists/${id}/add-to-shelf`, { method: 'POST', body: json({ status, ids }) })).json()
}
/** What adding the list at another reet's address would add; `kind` is where this reet will store each skill from. */
export interface ListImportPreview { name: string; description: string; origin: string; skills: { name: string; kind: 'GitHub' | 'another reet' | 'web index' | 'this reet'; source: string; onShelf: boolean }[]; rejected: string[]; newCount: number; hash: string }
export async function previewListImport(address: string): Promise<ListImportPreview> {
  return (await req('/api/v2/lists/import/preview', { method: 'POST', body: json({ address }) })).json()
}
/** Adds what the preview showed; the server refuses it (409) when the list has changed since `hash` was made. */
export async function importList(address: string, status: 'active' | 'archived', hash: string): Promise<{ added: number; skipped: number }> {
  return (await req('/api/v2/lists/import', { method: 'POST', body: json({ address, status, hash }) })).json()
}
export async function getRollup(): Promise<Rollup> {
  return (await req('/api/admin/rollup')).json()
}

export type ContentInventory = { state: string; schemaVersion?: number; observedAt?: number; receivedAt?: number; skills: { name: string; complete: boolean; digest?: string; files: number; bytes: number; issues?: string[] }[] }
export type SyncEnvironment = Environment & { content?: ContentInventory; error?: string; project?: string; scannedAt: number; complete: boolean; os: string; arch: string; version: string; skills: SyncSkill[] }
export type SyncSkill = Pick<Skill, 'id' | 'name' | 'slug' | 'source'> & { /** The canonical library item this installs, for library targets. */ itemId?: string; sourceType: Skill['sourceType'] | 'private'; /** Why an owned draft cannot be synced right now; such a candidate is listed but not installable. */ problem?: string }
export type SetupProfileSummary = { name: string; revision: number; snapshotId: string; snapshotDigest: string; updatedAt: number }
export type SetupProfileComponent = {
  kind: string; source: string; scope: string; state?: string
  format?: string; observed?: string; selection?: string
  declarations?: number; selected_declarations?: number; declaration_names?: string[]
  included_fields?: string[]; encrypted_fields?: string[]; reference_fields?: string[]
  excluded_fields?: string[]; unknown_fields?: number; digest?: string
}
export type SetupProfilePreview = {
  os?: string
  architecture?: string
  schema_version?: number
  agents?: { id: string; name: string; state?: string; components?: SetupProfileComponent[]; omitted?: { kind: string; reason: string; count?: number }[] }[]
  skills?: { name: string; agent_id: string; scope: string; source: string; origin?: string; origin_type?: string; files: number; bytes: number; digest: string }[]
  memories?: { name: string; agent_id: string; scope: string; source: string; bytes: number; digest: string }[]
  classes?: { kind: string; selection: string; handling: string; reason: string }[]
  credentials_included?: boolean
  limitations?: string[]
}
export type SetupProfileOverrides = {
  exclude_kinds?: string[]; exclude_sources?: string[]
  machines?: Record<string, { exclude_kinds?: string[]; exclude_sources?: string[] }>
  projects?: Record<string, { exclude_kinds?: string[]; exclude_sources?: string[] }>
}
export type SetupProfileRevision = {
  revision: number
  created_at: string
  snapshot_id: string
  snapshot_digest: string
  snapshot_taken_at: string
  preview?: SetupProfilePreview
  software?: { agent_id: string; name: string; application_version?: string; installation_package?: string }[]
  overrides?: SetupProfileOverrides
}
export type SetupProfileRecord = { schema_version: number; name: string; revisions: SetupProfileRevision[] }
export type Machine = { aliases?: string[]; host: string; groups: SyncEnvironment[]; skillCount: number }
export type ReleaseChannel = { version?: string; commit?: string; checkedAt?: number; error?: string }
export type ReleaseInfo = { dev?: ReleaseChannel; latest?: ReleaseChannel }
export type SyncState = { skillReports?: SyncSkills | null; agents?: SyncAgent[]; /** VMs, apart from the machines: Machines folds each under its host. */ vms?: SyncAgent[]; jobs?: SyncJob[]; updateJobs?: SyncJob[]; machines?: Machine[]; environments: SyncEnvironment[]; releases?: ReleaseInfo; /** What a removal just made may have left on the machine, with the command that deletes it. */ message?: string }
export async function getSyncState(signal?: AbortSignal): Promise<SyncState> { return (await req('/api/v2/sync', { signal })).json() }
/** Inventory and reconcile health are separate reads. Missing health is never replaced with inventory as proof of sync. */
export async function loadMachineState(signal?: AbortSignal): Promise<SyncState> {
  const [state, skillReports] = await Promise.all([getSyncState(signal), loadSyncSkills(signal).catch(() => null)])
  return { ...state, skillReports }
}

export async function mergeMachines(from: string, to: string): Promise<SyncState> { return (await req('/api/v2/machines/merge', { method: 'POST', body: json({ from, to }) })).json() }
export async function forgetMachine(host: string, discardWork = false): Promise<SyncState> { return (await req(`/api/v2/machines?host=${encodeURIComponent(host)}${discardWork ? '&discard_work=1' : ''}`, { method: 'DELETE' })).json() }
export async function forgetEnvironment(id: string): Promise<SyncState> { return (await req(`/api/v2/environments?id=${encodeURIComponent(id)}`, { method: 'DELETE' })).json() }

export type Audience = { groupId?: number; groupRole?: string; people: { email: string; role: string }[]; excluded: string[] }
export type GroupMember = { id: number; name: string; email: string; role: string }
export type Group = { id: number; name: string; kind: 'team' | 'organisation'; parentId?: number; ownerId: number; role: string; members?: GroupMember[] }
export async function getGroups(): Promise<{ groups: Group[] }> { return (await req('/api/v2/groups')).json() }
export async function createGroup(data: { name: string; kind: string; parentId?: number }): Promise<{ groups: Group[] }> { return (await req('/api/v2/groups', { method: 'POST', body: json(data) })).json() }
export async function setGroupMember(id: number, email: string, role: string, remove = false): Promise<{ groups: Group[] }> { return (await req(`/api/v2/groups/${id}/members`, { method: 'POST', body: json({ email, role, remove }) })).json() }
export async function getCommunity(): Promise<{ lists: SharedList[]; skills: ListSkill[] }> { return (await req('/api/community')).json() }
export function audienceLabel(visibility: string): string { return ({ personal: 'Personal', private: 'Selected people', team: 'Team / organisation', public: 'Public community', members: 'Legacy instance audience', link: 'Unlisted link' } as Record<string, string>)[visibility] ?? visibility }

export async function updateGroup(id: number, name: string, remove = false): Promise<{ groups: Group[] }> { return (await req(`/api/v2/groups/${id}`, { method: 'PATCH', body: json({ name, remove }) })).json() }

// --- backups ---------------------------------------------------------------

export type BackupRemote = {
  name: string
  source: 'environment' | 'database'
  endpoint: string
  region: string
  bucket: string
  prefix: string
  accessKey: string
  pathStyle: boolean | null
  keep: number
  disabled: boolean
  hasSecret: boolean
  where: string
  problem?: string
  uploading: boolean
  lastUploadAt?: number
  lastError?: string
  lastErrorAt?: number
}
export type BackupItem = {
  id: string
  kind: 'instance' | 'user'
  target: string
  takenAt: number
  bytes: number
  version?: string
  local: boolean
  remotes: string[]
  /** What opens the copy: 'key' or 'password'. Absent for a copy listed from a destination. */
  protection?: string
  /** Whether the controller was fenced as the copy was taken; absent when the copy does not say. */
  fenced?: boolean
}
export type BackupRun = {
  id: number
  scope: string
  trigger: string
  state: 'running' | 'succeeded' | 'failed'
  startedAt: number
  finishedAt: number
  bytes: number
  object: string
  offsite: string
  error: string
}
export type BackupFinding = { severity: 'error' | 'warning' | 'info'; code: string; message: string }
export type Notification = {
  id: number
  kind: string
  teamId?: number
  title: string
  body?: string
  link?: string
  tone?: 'warning' | 'danger' | ''
  readAt?: number
  emailedAt?: number
  createdAt: number
  updatedAt: number
}
export type NotificationPreference = {
  key: string
  audience: 'staff' | 'user'
  group: string
  label: string
  description: string
  locked?: string
  security?: boolean
  ownerDefault?: boolean
  adminDefault?: boolean
  tone?: string
  enabled: boolean
  mode: 'immediate' | 'none'
  source: string
}
export type NotificationDefault = {
  key: string
  audience: 'staff' | 'user'
  group: string
  label: string
  description: string
  locked?: string
  security?: boolean
  ownerDefault?: boolean
  adminDefault?: boolean
  tone?: string
  default: { enabled: boolean; mode: 'immediate' | 'none'; owner: boolean; admin: boolean; updatedAt?: number; updatedBy?: string }
}
export type TicketStatus = 'open' | 'waiting' | 'closed'
export type Ticket = {
  id: number
  userId?: number
  opener: string
  groupId?: number
  groupName?: string
  subject: string
  status: TicketStatus
  assigneeId?: number
  assignee?: string
  messages: number
  createdAt: number
  updatedAt: number
}
export type TicketMessage = {
  id: number
  ticketId: number
  authorId?: number
  authorKind: 'user' | 'team' | 'admin'
  author: string
  body: string
  internal?: boolean
  createdAt: number
}
export type TicketQueue = { tickets: Ticket[]; counts: Record<TicketStatus, number> }
export type TicketDetail = { ticket: Ticket; messages: TicketMessage[] }
export type MailSettingsView = {
  source: 'database' | 'none'
  mode: 'smtp' | 'outbox' | 'held' | 'off'
  summary: string
  problem?: string
  host: string
  port: number
  tls: 'starttls' | 'implicit' | 'none'
  user: string
  passwordSet: boolean
  from: string
  fromName: string
  replyTo: string
  baseUrl: string
  baseUrlInUse: string
  dkimSelector: string
  updatedAt?: number
  updatedBy?: string
}
export type MailMessage = {
  id: string
  template: string
  to: string
  subject: string
  state: string
  attempts: number
  lastError?: string
  via?: string
  createdAt: number
  nextAttemptAt?: number
  deliveredAt?: number
  secret: boolean
  resendable: boolean
}
export type MailOutbox = {
  mode: string
  summary: string
  warning?: string
  messages: MailMessage[]
  counts: Record<string, number>
}
export type MailCheck = { ok: boolean; message: string; transcript: string[] }
export type MailDNSRecord = { state: 'found' | 'missing' | 'unknown'; record?: string; advice: string }
export type MailDNS = { domain: string; spf: MailDNSRecord; dkim: MailDNSRecord; dmarc: MailDNSRecord; bimi: MailDNSRecord }
export type TeamNotify = {
  groupId: number
  enabled: boolean
  events: string[]
  recipients: 'managers' | 'members'
  extraEmails: string[]
  updatedAt?: number
  updatedBy?: number
}
export type TeamNotifyEvent = { key: string; label: string; description: string }
export type TeamNotifyView = { notify: TeamNotify; events: TeamNotifyEvent[]; mailReady: boolean; mailMode: string; groupName: string }
export type BackupStatus = {
  scope: 'instance' | 'user'
  enabled: boolean
  dir: string
  key: { fingerprint: string; source: string; path?: string }
  settings: { everySeconds: number; keep: number; destination: BackupDestination; compression: BackupCompression; hasPassword: boolean; nextAt: number; lastAt: number; lastState: string; lastError: string; updatedAt: number }
  defaults: { everySeconds: number; keep: number; userEverySeconds: number; userKeep: number; destination: BackupDestination; compression: BackupCompression }
  remotes: BackupRemote[]
  runs: BackupRun[]
  items: BackupItem[]
  unreachable?: string[]
  findings: BackupFinding[]
  /** The largest copy this build takes, in bytes. */
  maxCopyBytes?: number
}
export type BackupRemoteInput = {
  name?: string
  originalName?: string
  endpoint?: string
  region?: string
  bucket?: string
  prefix?: string
  accessKey?: string
  secretKey?: string
  pathStyle?: boolean | null
  keep?: number
  enabled?: boolean
}
export type BackupCheck = { name: string; ok: boolean; error?: string; steps: { step: string; ok: boolean; detail: string }[] }
export type BackupDestination = 'local' | 'remote' | 'both'
export type BackupCompression = 'gzip' | 'none'

const bpath = (admin: boolean) => (admin ? '/api/v2/admin/backups' : '/api/v2/backups')

export async function listNotifications(unreadOnly = false, limit = 50): Promise<{ notifications: Notification[]; unread: number }> {
  const p = new URLSearchParams({ limit: String(limit) })
  if (unreadOnly) p.set('unread', '1')
  return (await req(`/api/v2/notifications?${p}`)).json()
}
export async function getNotificationCount(): Promise<{ unread: number }> {
  return (await req('/api/v2/notifications/count')).json()
}
export async function markNotificationsRead(ids: number[] = [], read = true): Promise<{ unread: number }> {
  return (await req('/api/v2/notifications/read', { method: 'POST', body: json({ ids, read }) })).json()
}
export async function getNotificationPreferences(): Promise<{ preferences: NotificationPreference[] }> {
  return (await req('/api/v2/notifications/preferences')).json()
}
export async function saveNotificationPreferences(preferences: { key: string; enabled: boolean; mode: string }[]): Promise<{ preferences: NotificationPreference[]; done: string }> {
  return (await req('/api/v2/notifications/preferences', { method: 'PATCH', body: json({ preferences }) })).json()
}
/** One browser that is told when a session needs its person. */
/** `deadAt` is when the push service said it no longer knows this device's subscription; 0 while it works. */
export type PushDevice = { id: number; label: string; waiting: boolean; ended: boolean; createdAt: number; lastOkAt: number; deadAt?: number }
/** `available` is false on an instance without accounts. */
export type PushStatus = { available: boolean; publicKey?: string; devices: PushDevice[]; current?: number }
/** With this browser's push address, the answer says which listed device it is (`current`). */
export async function getPush(endpoint = ''): Promise<PushStatus> {
  return (await req('/api/v2/push', endpoint ? { headers: { 'X-Reet-Push-Endpoint': endpoint } } : {})).json()
}
/** With `replace` (a device's id) the device is moved to this subscription, keeping its name and choices. */
export async function savePushDevice(input: { endpoint: string; label: string; waiting: boolean; ended: boolean; replace?: number }): Promise<PushDevice> {
  return (await req('/api/v2/push/subscriptions', { method: 'POST', body: json(input) })).json()
}
export async function removePushDevice(input: { endpoint?: string; id?: number }): Promise<{ removed: boolean }> {
  return (await req('/api/v2/push/subscriptions', { method: 'DELETE', body: json(input) })).json()
}
export async function testPush(): Promise<{ sent: number; devices: number }> {
  return (await req('/api/v2/push/test', { method: 'POST', body: json({}) })).json()
}
export async function getNotificationDefaults(): Promise<{ defaults: NotificationDefault[] }> {
  return (await req('/api/v2/admin/notifications/defaults')).json()
}
export async function saveNotificationDefaults(defaults: { kind: string; enabled: boolean; mode: string; owner: boolean; admin: boolean }[]): Promise<{ defaults: NotificationDefault[]; done: string }> {
  return (await req('/api/v2/admin/notifications/defaults', { method: 'PATCH', body: json({ defaults }) })).json()
}
export async function listTickets(status = ''): Promise<{ tickets: Ticket[] }> {
  return (await req(`/api/v2/tickets${status ? `?status=${encodeURIComponent(status)}` : ''}`)).json()
}
export async function openTicket(data: { subject: string; body: string; groupId?: number }): Promise<{ ticket: Ticket }> {
  return (await req('/api/v2/tickets', { method: 'POST', body: json(data) })).json()
}
export async function getTicket(id: number): Promise<TicketDetail> { return (await req(`/api/v2/tickets/${id}`)).json() }
export async function replyTicket(id: number, body: string): Promise<{ ticket: Ticket; message: TicketMessage }> {
  return (await req(`/api/v2/tickets/${id}/reply`, { method: 'POST', body: json({ body }) })).json()
}
export async function closeTicket(id: number): Promise<{ ticket: Ticket }> {
  return (await req(`/api/v2/tickets/${id}/close`, { method: 'POST', body: json({}) })).json()
}
export async function adminListTickets(status = '', assignee = 0): Promise<TicketQueue> {
  const p = new URLSearchParams()
  if (status) p.set('status', status)
  if (assignee) p.set('assignee', String(assignee))
  const qs = p.toString()
  return (await req(`/api/v2/admin/tickets${qs ? `?${qs}` : ''}`)).json()
}
export async function adminGetTicket(id: number): Promise<TicketDetail> { return (await req(`/api/v2/admin/tickets/${id}`)).json() }
export async function adminReplyTicket(id: number, body: string, status = 'waiting'): Promise<{ ticket: Ticket; message: TicketMessage }> {
  return (await req(`/api/v2/admin/tickets/${id}/reply`, { method: 'POST', body: json({ body, status }) })).json()
}
export async function adminNoteTicket(id: number, body: string): Promise<{ ticket: Ticket; message: TicketMessage }> {
  return (await req(`/api/v2/admin/tickets/${id}/note`, { method: 'POST', body: json({ body }) })).json()
}
export async function adminSetTicketStatus(id: number, status: TicketStatus): Promise<{ ticket: Ticket }> {
  return (await req(`/api/v2/admin/tickets/${id}/status`, { method: 'POST', body: json({ status }) })).json()
}
export async function adminAssignTicket(id: number, assigneeId: number): Promise<{ ticket: Ticket }> {
  return (await req(`/api/v2/admin/tickets/${id}/assign`, { method: 'POST', body: json({ assigneeId }) })).json()
}
export async function getMailSettings(): Promise<{ settings: MailSettingsView }> { return (await req('/api/v2/admin/mail')).json() }
export async function saveMailSettings(settings: {
  host: string; port: number; tls: string; user: string; password?: string; passwordAction: string;
  from: string; fromName: string; replyTo: string; baseUrl: string; dkimSelector: string
}): Promise<{ settings: MailSettingsView; done: string }> { return (await req('/api/v2/admin/mail', { method: 'PATCH', body: json(settings) })).json() }
export async function checkMailSettings(settings: {
  host: string; port: number; tls: string; user: string; password?: string; passwordAction: string;
  from: string; fromName: string; replyTo: string; baseUrl: string; dkimSelector: string
}): Promise<MailCheck> { return (await req('/api/v2/admin/mail/check', { method: 'POST', body: json(settings) })).json() }
export async function sendTestMail(): Promise<MailCheck> { return (await req('/api/v2/admin/mail/test', { method: 'POST', body: json({}) })).json() }
export async function getMailDNS(from: string, selector: string): Promise<MailDNS> {
  const p = new URLSearchParams({ from, selector })
  return (await req(`/api/v2/admin/mail/dns?${p}`)).json()
}
export async function listMailOutbox(state = ''): Promise<MailOutbox> {
  return (await req(`/api/v2/admin/mail/outbox${state ? `?state=${encodeURIComponent(state)}` : ''}`)).json()
}
export async function resendMail(id: string): Promise<{ message: MailMessage; done: string }> {
  return (await req('/api/v2/admin/mail/outbox/resend', { method: 'POST', body: json({ id }) })).json()
}
export async function forgotPassword(email: string): Promise<{ message: string }> {
  return (await req('/api/v2/auth/forgot', { method: 'POST', body: json({ email }) })).json()
}
export async function resetPassword(token: string, password: string): Promise<{ ok: boolean; message: string }> {
  return (await req('/api/v2/auth/reset', { method: 'POST', body: json({ token, password }) })).json()
}
export async function getTeamNotifications(id: number): Promise<TeamNotifyView> { return (await req(`/api/v2/groups/${id}/notifications`)).json() }
export async function saveTeamNotifications(id: number, notify: Partial<TeamNotify>): Promise<TeamNotifyView> {
  return (await req(`/api/v2/groups/${id}/notifications`, { method: 'PATCH', body: json(notify) })).json()
}
export async function getBackupStatus(admin = false): Promise<BackupStatus> {
  return (await req(bpath(admin))).json()
}
export async function saveBackupSettings(
  admin: boolean, everySeconds: number, keep: number, destination: BackupDestination,
  compression: BackupCompression, password?: string,
): Promise<void> {
  const body: Record<string, unknown> = { everySeconds, keep, destination, compression }
  if (password !== undefined) body.password = password
  await req(bpath(admin), { method: 'PATCH', body: json(body) })
}
/** Takes a copy now. A password seals this one copy with it and is not kept; only the instance route accepts one. */
export async function runBackupNow(admin = false, password?: string): Promise<BackupItem> {
  return (await req(`${bpath(admin)}/run`, { method: 'POST', body: json(admin && password !== undefined ? { password } : {}) })).json()
}
export async function getFence(): Promise<Fence> { return (await req('/api/v2/admin/fence')).json() }
export async function raiseFence(movedTo: string): Promise<Fence> {
  return (await req('/api/v2/admin/fence', { method: 'POST', body: json(movedTo ? { movedTo } : {}) })).json()
}
export async function liftFence(): Promise<Fence> { return (await req('/api/v2/admin/fence', { method: 'DELETE' })).json() }
/** Gives or changes the new address while the fence stands; machines follow the new one on their own. */
export async function setFenceAddress(movedTo: string): Promise<Fence> {
  return (await req('/api/v2/admin/fence', { method: 'PATCH', body: json({ movedTo }) })).json()
}
export async function getFenceMachines(): Promise<{ fenced: boolean; since: number; now: number; machines: FenceMachine[] }> {
  return (await req('/api/v2/admin/fence/machines')).json()
}
export async function createBackupRemote(admin: boolean, input: BackupRemoteInput): Promise<BackupRemote> {
  return (await req(`${bpath(admin)}/remotes`, { method: 'POST', body: json(input) })).json()
}
export async function updateBackupRemote(admin: boolean, name: string, input: BackupRemoteInput): Promise<BackupRemote> {
  return (await req(`${bpath(admin)}/remotes/${encodeURIComponent(name)}`, { method: 'PATCH', body: json(input) })).json()
}
export async function deleteBackupRemote(admin: boolean, name: string): Promise<void> {
  await req(`${bpath(admin)}/remotes/${encodeURIComponent(name)}`, { method: 'DELETE' })
}
export async function testBackupRemoteDraft(admin: boolean, input: BackupRemoteInput): Promise<BackupCheck> {
  return (await req(`${bpath(admin)}/remotes/test`, { method: 'POST', body: json(input) })).json()
}
export async function testBackupRemote(admin: boolean, name: string): Promise<BackupCheck> {
  return (await req(`${bpath(admin)}/remotes/${encodeURIComponent(name)}/test`, { method: 'POST', body: json({}) })).json()
}
export async function listBackupRemoteCopies(admin: boolean, name: string): Promise<{ items: BackupItem[] }> {
  return (await req(`${bpath(admin)}/remotes/${encodeURIComponent(name)}/copies`)).json()
}
export type BackupShipment = { sent: { remote: string; id: string; bytes: number }[]; errors: Record<string, string> }
export type BackupPrune = { removed: string[]; remotes: { name: string; removed: string[]; error?: string }[] }
export async function shipBackupCopies(admin: boolean): Promise<BackupShipment> {
  return (await req(`${bpath(admin)}/offsite`, { method: 'POST', body: json({}) })).json()
}
export async function pruneBackupCopies(admin: boolean): Promise<BackupPrune> {
  return (await req(`${bpath(admin)}/prune`, { method: 'POST', body: json({}) })).json()
}
export async function deleteBackupRemoteCopy(admin: boolean, name: string, id: string): Promise<void> {
  await req(`${bpath(admin)}/remotes/${encodeURIComponent(name)}/copies/${encodeURIComponent(id)}`, { method: 'DELETE' })
}
export async function verifyBackup(admin: boolean, id: string, password?: string): Promise<{ ok: boolean; problems: string[] }> {
  const body = password ? { password } : {}
  return (await req(`${bpath(admin)}/items/${encodeURIComponent(id)}/verify`, { method: 'POST', body: json(body) })).json()
}
export async function deleteBackup(admin: boolean, id: string): Promise<void> {
  await req(`${bpath(admin)}/items/${encodeURIComponent(id)}`, { method: 'DELETE' })
}
export async function restoreUserBackup(id: string, password?: string): Promise<{ restored: number }> {
  const body = password ? { password } : {}
  return (await req(`/api/v2/backups/items/${encodeURIComponent(id)}/restore`, { method: 'POST', body: json(body) })).json()
}
export type RestoreReport = {
  libraryItems?: number; privateBundles?: number
  id: string; release?: string; takenAt: number; schemaVersion: number
  users: number; usersByRole: Record<string, number>; shelves: number; skills: number; lists: number; tags: number; environments: number
  machines: number; destinations: number
  sessionsKept: number; sessionsEnded: number; tokensRevoked: number; mcpConnectionsRevoked: number; tokensKept: boolean; identityDropped: boolean
  safetyCopy?: string
  unreadable: string[]
  publicUrl?: string; mailBaseRewritten?: boolean; syncOriginsRewritten?: number; mcpGrantsStale?: number
  /** Work held back so the controller the copy lands on does not repeat it by itself. */
  paused?: string[]
}
/** Something a controller depends on that a copy cannot carry, to set by hand on the new machine. */
export type NotInCopy = { names: string[]; say: string }
export type StagedImport = { report: RestoreReport; notInCopy: NotInCopy[] }
export async function getPendingImport(): Promise<StagedImport | null> {
  const out = (await (await req('/api/v2/admin/backups/import')).json()) as { pending: RestoreReport | null; notInCopy?: NotInCopy[] }
  return out.pending ? { report: out.pending, notInCopy: out.notInCopy ?? [] } : null
}
/**
 * Stages a sealed instance copy; it replaces the database at the controller's next start, not now.
 * The password and the options travel in the form body, before the file, never in the address or a header.
 */
export async function stageImport(file: File, opts: { password?: string; dropSessions?: boolean; dropTokens?: boolean; ownerEmail?: string; replace?: boolean; publicUrl?: string; allowLiveSource?: boolean }): Promise<StagedImport> {
  const form = new FormData()
  if (opts.password) form.append('password', opts.password)
  if (opts.ownerEmail?.trim()) form.append('ownerEmail', opts.ownerEmail.trim())
  form.append('dropSessions', opts.dropSessions ? '1' : '0')
  form.append('dropTokens', opts.dropTokens ? '1' : '0')
  form.append('replace', opts.replace ? '1' : '0')
  // Sent only when chosen: a controller that does not know a field would ignore it, and the page must not look as if
  // it had acted on one.
  if (opts.publicUrl) form.append('publicUrl', opts.publicUrl)
  if (opts.allowLiveSource) form.append('allowLiveSource', '1')
  form.append('file', file)
  const res = await req('/api/v2/admin/backups/import', { method: 'POST', headers: { 'X-Reet-Import': '1' }, body: form })
  const out = (await res.json()) as { report: RestoreReport; notInCopy?: NotInCopy[] }
  return { report: out.report, notInCopy: out.notInCopy ?? [] }
}
export async function cancelPendingImport(): Promise<void> {
  await req('/api/v2/admin/backups/import', { method: 'DELETE' })
}
export function backupDownloadUrl(admin: boolean, id: string): string {
  return `${bpath(admin)}/items/${encodeURIComponent(id)}/download?format=zip`
}

// --- profile ---------------------------------------------------------------

export type Profile = { theme: 'system' | 'light' | 'dark'; timezone: string; dateFormat: string; shelfView: 'list' | 'board'; cardsExpanded: boolean; terminalRemoveOnClose?: boolean; factoryRemoveMode?: 'archive' | 'delete'; factorySessionEndMode?: 'leave' | 'archive' | 'delete'; gafferAnimations?: boolean; gafferCompact?: boolean; gafferStanding?: boolean; gafferAutoMerge?: boolean; hostedPrefix: string; updatedAt: number
  /** Launch defaults: the base branch for fresh worktrees ('' for none), whether sessions get a worktree by default, and
   *  whether those fresh worktrees start from GitHub's latest code by default. */
  defaultBaseBranch?: string; worktreesByDefault?: boolean; pullLatestByDefault?: boolean
  /** New sessions without a project: the agent, its model and its thinking level; '' is the agent's own default. */
  defaultTool?: string; defaultModel?: string; defaultEffort?: string; defaultClineSource?: string
  /** Whether this account's machines read how much of each agent's plan allowance is left. Off until turned on. */
  planLimits?: boolean }
/** chatEnabled is the effective on or off state of each gated chat (Claude Code, Codex); profile.chatAgents holds only the explicit choices. */
export type ProfileInfo = { user: User; profile: Profile; chatEnabled?: Record<string, boolean>; sessionCount: number; accounts: boolean }
export type ProfileSession = { id: string; device: string; createdAt: number; lastSeen: number; expiresAt: number; current: boolean }

// Sent on window whenever the page theme changes, so a mounted form holding the theme follows instead of saving a stale one.
export const THEME_EVENT = 'reet:theme'
// The inline script in index.html reads this before the first paint, so the key
// is shared with it and a stale copy is corrected here once the profile arrives.
const THEME_KEY = 'reet-theme'
// A choice made while signed out (on the landing or sign-in page) has no account to save it to yet, so it waits here
// until the next sign-in can write it to the profile. Without it the profile's saved theme would silently replace the
// visitor's choice the moment they sign in.
const PENDING_THEME_KEY = 'reet-theme-pending'

export function rememberThemeChoice(theme: string) {
  if (theme !== 'light' && theme !== 'dark' && theme !== 'system') return
  try {
    localStorage.setItem(PENDING_THEME_KEY, theme)
  } catch {
    /* storage blocked: the choice still applies for this visit */
  }
}

export function takeThemeChoice(): string | null {
  try {
    const theme = localStorage.getItem(PENDING_THEME_KEY)
    localStorage.removeItem(PENDING_THEME_KEY)
    return theme === 'light' || theme === 'dark' || theme === 'system' ? theme : null
  } catch {
    return null
  }
}

export function clearThemeChoice() {
  try {
    localStorage.removeItem(PENDING_THEME_KEY)
  } catch {
    /* storage blocked: nothing was stored to clear */
  }
}

export function applyTheme(theme: string) {
  const root = document.documentElement
  if (theme === 'light' || theme === 'dark') root.dataset.theme = theme
  else delete root.dataset.theme
  // The browser's own bar follows the chosen theme, not only the system's (index.html does the same before first paint).
  for (const meta of document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]'))
    meta.media = theme !== 'light' && theme !== 'dark' ? `(prefers-color-scheme: ${meta.dataset.for})` : meta.dataset.for === theme ? 'all' : 'not all'
  try {
    localStorage.setItem(THEME_KEY, theme === 'light' || theme === 'dark' ? theme : 'system')
  } catch {
    /* storage blocked: the theme still applies for this visit */
  }
  window.dispatchEvent(new CustomEvent<string>(THEME_EVENT, { detail: theme }))
}
export async function getProfile(): Promise<ProfileInfo> {
  return (await req('/api/v2/profile')).json()
}
export async function saveProfile(input: { name?: string; theme?: string; timezone?: string; dateFormat?: string; shelfView?: 'list' | 'board'; cardsExpanded?: boolean; terminalRemoveOnClose?: boolean; factoryRemoveMode?: 'archive' | 'delete'; factorySessionEndMode?: 'leave' | 'archive' | 'delete'; gafferAnimations?: boolean; gafferCompact?: boolean; gafferStanding?: boolean; gafferAutoMerge?: boolean; hostedPrefix?: string; defaultBaseBranch?: string; worktreesByDefault?: boolean; pullLatestByDefault?: boolean; defaultTool?: string; defaultModel?: string; defaultEffort?: string; defaultClineSource?: string; chatAgents?: Record<string, boolean>; planLimits?: boolean }): Promise<ProfileInfo> {
  return (await req('/api/v2/profile', { method: 'PATCH', body: json(input) })).json()
}

export type ModelFavourites = { version: number; favourites: ModelFavourite[]; efforts?: Record<string, string> }
const modelFavouritesPath = '/api/v2/profile/model-favourites'
export async function listModelFavourites(signal?: AbortSignal): Promise<ModelFavourites> {
  return (await req(modelFavouritesPath, { signal })).json()
}
export async function addModelFavourite(tool: string, model: string): Promise<ModelFavourites> {
  return (await req(modelFavouritesPath, { method: 'POST', body: json({ tool, model }) })).json()
}
export async function removeModelFavourite(tool: string, model: string): Promise<void> {
  await req(`${modelFavouritesPath}?${new URLSearchParams({ tool, model })}`, { method: 'DELETE' })
}
export async function reorderModelFavourites(version: number, items: { tool: string; model: string }[]): Promise<ModelFavourites> {
  return (await req(`${modelFavouritesPath}/order`, { method: 'PUT', body: json({ version, items }) })).json()
}
export async function setModelFavouriteDefaultEffort(tool: string, effort: string): Promise<ModelFavourites> {
  return (await req(`${modelFavouritesPath}/default-effort`, { method: 'PUT', body: json({ tool, effort }) })).json()
}
export async function setModelFavouriteDefault(tool: string, model: string): Promise<ModelFavourites> {
  return (await req(`${modelFavouritesPath}/default`, { method: 'PUT', body: json({ tool, model }) })).json()
}
export async function changePassword(current: string, password: string): Promise<void> {
  await req('/api/v2/profile/password', { method: 'POST', body: json({ current, password }) })
}
export async function listProfileSessions(): Promise<{ sessions: ProfileSession[] }> {
  return (await req('/api/v2/profile/sessions')).json()
}
export async function endProfileSession(id: string): Promise<void> {
  await req(`/api/v2/profile/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' })
}
export async function endOtherProfileSessions(): Promise<{ ended: number }> {
  return (await req('/api/v2/profile/sessions/end-others', { method: 'POST', body: json({}) })).json()
}

export type HostedSkill = { slug: string; description: string; content: string; files: Record<string, string>; published: boolean; createdAt: number; updatedAt: number; /** Its library entry. In a save, status is what a new skill starts with, active when left out. For one that exists it is what the page shows: one shown off the machines is not saved when it is on them. */ status?: 'active' | 'archived'; itemId?: string; /** Said by a save of a skill that was never saved. */ new?: boolean }
export type Hosting = { username: string; prefix: string; skills: HostedSkill[] }
export async function getHosting(): Promise<Hosting> { return (await req('/api/v2/hosting')).json() }
export async function claimPublishingUsername(username: string): Promise<Hosting> {
  return (await req('/api/v2/hosting/username', { method: 'POST', body: json({ username }) })).json()
}
/** Saves the skill if it is still the version of its `updatedAt`; otherwise the server answers `hosted_skill_changed`. A new
 *  one is refused with `hosted_name_taken` when there is a skill of that name. */
export async function saveHostedSkill(skill: HostedSkill): Promise<HostedSkill> {
  return (await req(`/api/v2/hosting/skills/${encodeURIComponent(skill.slug)}`, { method: 'PUT', body: json(skill) })).json()
}
export async function renameHostedSkill(slug: string, name: string, updatedAt: number): Promise<HostedSkill> {
  return (await req(`/api/v2/hosting/skills/${encodeURIComponent(slug)}/rename`, { method: 'POST', body: json({ name, updatedAt }) })).json()
}
export async function deleteHostedSkill(slug: string): Promise<void> {
  await req(`/api/v2/hosting/skills/${encodeURIComponent(slug)}`, { method: 'DELETE' })
}

export type SyncAgent = { id: string; host: string; /** Set on a VM: the id of the machine that hosts it. */ parentId?: string; /** Set on a VM that was shut down with its disk because it holds work: when (unix milliseconds), why, and the disk's size in bytes. */ keptAt?: number; keptBecause?: string; keptBytes?: number; version: string; commit?: string; lastSeen: number; paused: boolean; skillPolicy?: SkillPolicy; /** Locked by its owner on the machine (reet agent lock). */ locked: boolean; /** When it was locked, in unix seconds. */ lockedAt?: number; autoUpdate: boolean; /** True when the machine last connected with a personal API token (enrolled the old way). */ legacyToken?: boolean; /** How the machine enrolled. Not shown. */ enrolledVia?: 'code' | 'session' | 'token' | 'open' }
export type UpdateStage = { key: string; label: string; status: 'pending' | 'running' | 'done' | 'failed' | 'skipped'; detail?: string }
export type SyncJob = { id: string; agentId: string; targetId: string; kind: string; status: string; revision: string; hash: string; plan?: unknown; message: string; stage?: string; stages?: UpdateStage[]; createdAt: number; updatedAt: number }





export async function controlSyncJob(id: string, action: string, hash = ''): Promise<SyncState> { return (await req('/api/v2/sync/jobs', { method: 'PATCH', body: json({ id, action, hash }) })).json() }
/** discardWork, for a Destroy only, is the person's choice to lose a copied VM's work after a bring of it failed (409 copy_bring_failed). */
export async function controlSyncAgent(id: string, action: string, discardWork = false): Promise<SyncState> { return (await req('/api/v2/sync/agents', { method: 'PATCH', body: json(discardWork ? { id, action, discard_work: true } : { id, action }) })).json() }





/** Asks a machine to change its VM limits; one left out stays as it is. */
export async function setVMLimits(id: string, limits: { maxVMs?: number; cpus?: number; memoryMiB?: number; diskGiB?: number }): Promise<SyncState> { return (await req('/api/v2/sync/agents', { method: 'PATCH', body: json({ id, action: 'limits', limits }) })).json() }

export async function updateSyncAgent(id: string, version = 'latest'): Promise<SyncState> { return (await req('/api/v2/sync/agents/update', { method: 'POST', body: json({ id, version }) })).json() }

export async function listSetupProfiles(): Promise<{ profiles: SetupProfileSummary[] }> {
  return (await req('/api/v2/setup/profiles')).json()
}
export async function getSetupProfile(name: string): Promise<SetupProfileRecord> {
  return (await req(`/api/v2/setup/profiles/${encodeURIComponent(name)}`)).json()
}
export async function renameSetupProfile(name: string, newName: string, baseRevision?: number): Promise<SetupProfileRecord> {
  return (await req(`/api/v2/setup/profiles/${encodeURIComponent(name)}`, { method: 'PATCH', body: json({ name: newName, base_revision: baseRevision }) })).json()
}
export async function updateSetupProfileOverrides(name: string, overrides: SetupProfileOverrides, baseRevision?: number): Promise<SetupProfileRecord> {
  return (await req(`/api/v2/setup/profiles/${encodeURIComponent(name)}`, { method: 'PATCH', body: json({ overrides, base_revision: baseRevision }) })).json()
}
export async function deleteSetupProfile(name: string): Promise<void> {
  await req(`/api/v2/setup/profiles/${encodeURIComponent(name)}`, { method: 'DELETE' })
}

export type ImportPreviewFile = { path: string; bytes: number; digest: string; executable: boolean; blocked?: string }
export type ImportRequest = {
 syncSkillId?: string; destinationId?: string; syncRunId?: string; syncError?: string;
 /** The transfer to its destination ended for good, with syncError saying why (that machine now follows the library). */
 syncEnded?: boolean;
 id: string; requestKey: string; agentId: string; environmentId: string; host: string; agent: string; project: string; name: string
 state: string; bundleId: string; expectedBase: string; createdAt: number; updatedAt: number; expiresAt: number
 previewHash?: string; digest?: string; excluded: string[]; error?: string
 preview?: { schemaVersion: number; sourceDigest: string; skillValid: boolean; files: ImportPreviewFile[] }
 receipt?: { bundle: { id: string; name: string; head: string }; revision: { id: string; manifestDigest: string } }
}
export type PrivateBundle = { id: string; name: string; head: string; createdAt: number }
export type PrivateRevision = { id: string; parent?: string; manifestDigest: string; createdAt: number; origin: { kind: string; reference?: string } }
export type ImportState = { requests: ImportRequest[]; capabilities: { agentId: string; ready: boolean; observedAt: number }[] }
export async function getImports(signal?: AbortSignal): Promise<ImportState> { return (await req('/api/v2/skill-imports', { signal })).json() }
export async function getImport(id: string, signal?: AbortSignal): Promise<ImportRequest> { return (await req(`/api/v2/skill-imports/${encodeURIComponent(id)}`, { signal })).json() }
export async function requestImport(input: { requestKey: string; agentId: string; environmentId: string; name: string; bundleId: string; expectedBase: string }): Promise<ImportRequest> { return (await req('/api/v2/skill-imports', { method: 'POST', body: json(input) })).json() }
export async function approveImport(id: string, previewHash: string, excluded: string[]): Promise<ImportRequest> { return (await req(`/api/v2/skill-imports/${encodeURIComponent(id)}/approve`, { method: 'POST', body: json({ previewHash, excluded }) })).json() }
export async function cancelImport(id: string): Promise<void> { await req(`/api/v2/skill-imports/${encodeURIComponent(id)}`, { method: 'DELETE' }) }
export async function getPrivateBundles(signal?: AbortSignal): Promise<{ bundles: PrivateBundle[] }> { return (await req('/api/v2/skill-bundles', { signal })).json() }
export async function getPrivateRevisions(id: string, signal?: AbortSignal): Promise<{ revisions: PrivateRevision[] }> { return (await req(`/api/v2/skill-bundles/${encodeURIComponent(id)}/revisions`, { signal })).json() }

export async function stopImport(id: string): Promise<ImportRequest> { return (await req(`/api/v2/skill-imports/${encodeURIComponent(id)}/cancel`, { method: 'POST', body: json({}) })).json() }

/** One saved version of a library skill. kind is how it was saved: user or fork (written in reet), edit, original
 *  (fetched from its link), capture or import (kept from a machine, named by machine), use-version, or restore (put back). */
/** Download only the named archived revision; this never changes library or machine state. */
export async function downloadSkillRecovery(item: string, revision: string): Promise<Blob> {
  return (await req(`/api/v2/library-history/${encodeURIComponent(item)}/${encodeURIComponent(revision)}/recovery`)).blob()
}

export type SkillVersion = { revision: string; kind: string; reference?: string; machine?: string; derivedFrom?: string; digest: string; files: number; savedAt: number; current: boolean }
/** A skill's saved versions, newest first, the current one marked. */
export async function getSkillHistory(item: string): Promise<SkillVersion[]> {
  return ((await (await req(`/api/v2/library-history/${encodeURIComponent(item)}`)).json()) as { revisions: SkillVersion[] }).revisions
}
/** Put back: revision's files become the skill's new current version. head is the current version the person saw; 409 when it moved. */
export async function putBackSkillVersion(item: string, revision: string, head: string): Promise<{ revision: string; publicProblem?: string }> {
  return (await req(`/api/v2/library-history/${encodeURIComponent(item)}/restore`, { method: 'POST', body: json({ revision, head }) })).json()
}

/** One explicit skill preference: a stage or taxonomy field left empty is broader. */
export type SkillPin = { skillId: string; stage?: string; scenario?: string; designType?: string; testType?: string }
export type SkillPreferences = { version: number; pins: SkillPin[] }
export async function getSkillPreferences(): Promise<SkillPreferences> {
  return (await req('/api/v2/profile/skill-preferences')).json()
}
/** Replaces the whole pin set. A 409 means the form was opened against an older version. */
export async function saveSkillPreferences(prefs: SkillPreferences): Promise<SkillPreferences> {
  return (await req('/api/v2/profile/skill-preferences', { method: 'PUT', body: json(prefs) })).json()
}

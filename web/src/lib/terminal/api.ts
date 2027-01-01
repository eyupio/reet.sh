import type { BaseState } from '../baseNotice'
import type { CloneStatus } from '../githubRepo'
import type { InsightView, SessionInsight } from '../sessionInsights'
import type { Project, ProjectRun, WorktreeStatus, WorktreeTarget } from '../projects'
import type { MachineModels } from '../models'
import type { ChatCommand, SessionSkills } from './skills'
import type { MachineAccounts } from '../agentAccounts'
import type { UsageAnswer } from '../usage'
import type { ChatUsage } from '../chatUsage'

/** Live sessions the workspace allows on one machine and across one account (a desk tab can hold nine panes on a machine): the browser's own check before a shell is started. The controller and the machine keep their own limits and answer a refusal past them. */
export const SESSIONS_PER_MACHINE = 24
export const SESSIONS_PER_ACCOUNT = 64
export type SessionState = 'creating' | 'running' | 'end_requested' | 'ended' | 'exited' | 'lost'
export type AttentionState = 'starting' | 'working' | 'quiet' | 'waiting' | 'finished' | 'failed'
export type AttentionSource = 'terminal' | 'chat'
/** A waiting typed question, as a preview: Home shows what was asked and sends the person to the chat to answer it. */
/** `closesAt` (Unix ms) is when the machine closes a request nobody answered and stops the agent. */
export type PendingQuestion = { questionId: string; message: string; truncated?: boolean; queued?: number; closesAt?: number }
export type PendingPermission = { permissionId: string; title?: string; toolKind?: string; command?: string; path?: string; truncated?: boolean; queued?: number; closesAt?: number }
export type SoftwareOperation = 'plan_install' | 'plan_update' | 'plan_remove'
export type SoftwareEntry = { tool: string; state: 'installed' | 'missing' | 'unknown' | 'unsupported'; version?: string; manager?: string; package?: string; path?: string; platform?: string; arch?: string; source?: string; evidence?: string; managed?: boolean; previous?: string; operations?: SoftwareOperation[]; reason?: string; checkedAt: number }
export type SoftwarePlan = { host: string; tool: string; action: 'install' | 'update' | 'rollback' | 'remove'; state: 'ready' | 'noop'; package: string; current: string; target: string; source: string; command: string; steps: string[]; effects: string[]; executes: boolean; sentence: string; checkedAt: number }
export type SoftwareApplyResult = { tool: string; action: 'install' | 'update' | 'rollback' | 'remove'; state: 'applied' | 'refused' | 'failed'; version?: string; previous?: string; reason?: string; entry?: SoftwareEntry }
export type FleetSoftwareRow = { agentId: string; host: string; state: 'update' | 'install' | 'none' | 'unknown'; action?: 'install' | 'update'; version?: string; previous?: string; managed?: boolean; target?: string; source?: string; sessionsRunning: number; canApply: boolean; sentence: string; reason?: 'agent_too_old' | 'no_opencode_evidence' | 'unreadable_install' | 'no_plan' | 'read_failed'; evidence?: { reason?: string; manager?: string; path?: string } }
export type SoftwareBatchState = 'pending' | 'running' | 'stopped' | 'done' | 'abandoned'
export type SoftwareBatchMemberState = 'pending' | 'running' | 'applied' | 'failed' | 'skipped' | 'excluded'
export type SoftwareBatchMember = { position: number; agentId: string; host: string; action?: 'install' | 'update' | 'rollback' | 'remove'; target?: string; state: SoftwareBatchMemberState; code?: string; reason?: string; version?: string }
export type SoftwareBatchAction = 'update' | 'rollback' | 'remove'
export type SoftwareBatch = { id: string; tool: string; state: SoftwareBatchState; action?: SoftwareBatchAction; createdAt: number; updatedAt: number; members: SoftwareBatchMember[] }
export type TerminalQuestion = { question: string; truncated?: boolean; options: { index: number; label: string; selected?: boolean; truncated?: boolean }[]; fingerprint: string }
export type TerminalAnswerResult = { kind: 'answered' | 'alreadyAnswered' | 'changed' | 'updateRequired' | 'busy' | 'readOnly' | 'offline' | 'noReply' | 'failed'; sentence?: string }
export type TerminalSession = { id: string; agentId: string; title: string; state: SessionState; createdAt: number; updatedAt: number; exitCode: number | null; removeHistory?:boolean; tool?: string; model?: string; effort?: string; /** A Cline session's source (its provider), kept with the session: a chat's, or a terminal session started on one. */ provider?: string; yolo?: boolean; projectId?: string | null; /** The session sits in a desk pane: only the Desk page shows it. */ onDesk?: boolean; /** The MCP connection that last sent this session an instruction, and the app it connected as. */ drivenBy?: string; drivenByClient?: string; dir?: string; worktreePath?: string; worktreeRepo?: string; worktreeBranch?: string;
  /** What the session's worktree started from, when the machine reported it: the branch (`baseName`), how it stood
   *  against GitHub (`baseRelation`, one of baseNotice's relations) and the commit it was cut at (`baseStart`). */
  baseName?: string; baseRelation?: string; baseStart?: string; structured?: boolean; agentMode?: string; acpSessionId?: string; activityAt?: number; bellAt?: number; attention?: AttentionState; attentionSource?: AttentionSource; changedSinceSeen?: boolean; pendingPermission?: PendingPermission; pendingQuestion?: PendingQuestion; /** The dialog a terminal agent is waiting on (absent: none; older machines never send one). Text read off a terminal screen: untrusted. */ terminalQuestion?: TerminalQuestion; promptExcerpt?: string; promptMore?: boolean; completedAt?: number; /** What the chat last reported: 'background' is a turn that ended with work it started still running. */ chatStatus?: string; /** When the chat began holding work its ended turn left running. */ heldSince?: number; /** The session's live working folder, as its machine last reported it (desk-shell-v1). */ liveDir?: string }
/** `missing` is why it cannot host VMs yet, in the machine's words; `templateAt` is unix seconds; `signIns` are names only. */
export type VMHost = { missing?: string[]; templateAt?: number; maxVMs: number; cpus: number; memoryMiB: number; diskGiB: number; /** How many VMs take a place under maxVMs now; absent from an older reet (vm-limits-v1). */ running?: number; signIns?: string[]; /** The machine starts no agent on itself (reet agent vm only on). */ only?: boolean; /** The machine can copy a project's folder into a VM (vm-copy-v1). */ copy?: boolean;
  /** The agents in its template, and those the machine has that the template lacks, by tool id; whether it is making the template again now, and why that last failed (vm-agents-v1). */
  agents?: string[]; lacks?: string[]; rebuilding?: boolean; rebuildFailed?: string }
export type Capabilities = { /** The machine can make a VM, and end one, when the controller asks (vm-make-v1, vm-end-v1). */ vmMake?: boolean; vmEnd?: boolean; /** The machine makes its template again when asked (vm-agents-v1). */ vmTemplate?: boolean; /** The machine changes its VM limits when asked (vm-limits-v1). */ vmLimits?: boolean; diskCleanup?: boolean; /** The machine can say which agents are signed in (agent-accounts-v1, with terminal access on). */ agentAccounts?: boolean; nativeView?: boolean; acpPreviews?: boolean; /** The machine reports what a chat's agent used (acp-usage-v2). Absent on a reet too old to. */ acpUsage?: boolean; acpStartOptions?: boolean; /** Terminal launches may carry levels beyond high (effort-levels-v1). */ effortLevels?: boolean; /** A Cline terminal launch may carry a billing source (terminal-provider-v1). */ terminalProvider?: boolean; acpProvider?: boolean; acpLiveControls?: boolean; chatReattach?: boolean; agentsV2?: boolean; osVersion?: string; yolo?: boolean; commandHistory?:boolean; /** The machine can copy a terminal's output to a file of its own (pane-log-v1, with terminal access on). */ paneLog?: boolean; launch?: boolean; resume?: boolean; worktree?: boolean; tools?: string[]; browse?: boolean; browseOff?: boolean; branches?: boolean; /** The machine can send its setup to be saved or copied (setup-read-v1). Left out when it can't. */ setupRead?: boolean; uploads?: boolean; uploadsOff?: boolean; models?: boolean; modelsOff?: boolean; acp?: boolean; acpAgents?: StructuredAgent[]; acpModel?: boolean; acpAgentMode?: boolean; acpAgentOptions?: boolean; acpHistory?: boolean; acpImages?: boolean; acpApproval?: boolean; shellDir?: boolean; /** The machine can start an agent with other projects beside its own (with-dirs-v1). */ with?: boolean; /** The machine reports each running session's live folder (desk-shell-v1). */ deskShell?: boolean; attention?: boolean; sessionMode?: boolean; sessionModeAgents?: boolean; inspect?: boolean; /** The machine can type one literal command and Enter into a running session (terminal-command-v1). */ terminalCommand?: boolean; software?: SoftwareEntry[]; softwareApply?: boolean; repoClone?: boolean; /** The machine can list the GitHub repositories its gh sign-in reaches (repo-list-v1). */ repoList?: boolean; protocolVersion: number; os: string; osUser: string; terminalEnabled: boolean; terminalControl?: boolean; healthEnabled: boolean; readiness: string; locked?: boolean; lockedAt?: number; /** What a machine with VMs on says about hosting them (vm-host-v1); absent while VMs are off. */ vmHost?: VMHost; /** The machine can land work a VM brings back from a copied folder (project-work-v1). */ projectWork?: boolean }
export type TerminalMachine = { agentId: string; host: string; ready: boolean; /** A VM's host; absent on a machine. */ parentId?: string; /** A destroyed VM's record, kept while it has sessions to read. */ gone?: boolean; /** A destroyed VM's repository (owner/name), what a new VM is made from for a session that ran there. */ origin?: string; /** A VM shut down with its disk because it holds work: a session started there starts it again first. */ kept?: boolean; serverEnabled?:boolean; /** Locked by its owner with reet agent lock: reet starts nothing there until they unlock it on the machine. */ locked?: boolean; /** When it was locked, in unix seconds; only when locked and the machine said. */ lockedAt?: number; capabilities?: Capabilities }
export type Reading = { value: number | null; reason?: string }
export type Capacity = { totalBytes: Reading; availableBytes: Reading }
export type HealthReport = { cpuPercent: Reading; memory: Capacity; disk?: Capacity; hostUptimeSeconds: Reading; scope: 'host' | 'container' }
export type ConnectionHealth = { connected: boolean; lastKnown?: boolean; reportFresh: boolean; contactAt?: number; reportAt?: number; rttMillis?: number; rttP50Millis?: number; rttP95Millis?: number; rttVariabilityMillis?: number; missedProbes: number; reconnects: number; path: string; report?: HealthReport }
export type FilesystemStatus = { id: string; path?: string; home?: boolean; data?: boolean; projects?: boolean; worktrees?: boolean; bytes: Capacity; inodes?: Capacity; pressure: 'normal' | 'low' | 'critical' | 'unknown'; growthBytes?: number; growthSince?: number }
export type ControllerStorage = { at: number; scope: 'host' | 'container'; filesystems: FilesystemStatus[] }
export type MachineHealth = { storage?: FilesystemStatus[]; agentId: string; host: string; state: string; connection?: ConnectionHealth; capabilities?: Capabilities }
export type HealthResponse = { serverNow: number; machines: MachineHealth[]; controllerStorage?: ControllerStorage }

export type UnsavedWorktree = { changed: number; unpushed: number; paths: string[]; fingerprint: string }
export class TerminalError extends Error {
  status: number
  /** The server's machine-readable reason, sent only for some refusals (for example `folder_unavailable`). */
  code?: string
  /** Git's own first line, sent with some worktree refusals. Plain text, shown as detail under the sentence. */
  detail?: string
  /** The field a Projects refusal is about ("name", "members.2.dir"), so a form can move focus there. */
  field?: string
  /** The worktree a refused session removal would delete (code `worktree_unsaved`): the counts and fingerprint a confirmation repeats. */
  worktree?: UnsavedWorktree
  /** The folder a copied VM's work did not come back to (code `copy_bring_failed`). */
  folder?: string
  constructor(status: number, message: string, code?: string, detail?: string, field?: string, worktree?: UnsavedWorktree) { super(message); this.status = status; if (code) this.code = code; if (detail) this.detail = detail; if (field) this.field = field; if (worktree) this.worktree = worktree }
}
/** What to start instead of a plain shell. Only the fields that are set are sent; the machine decides the program and flags. */
export type LaunchRequest = { tool?: string; model?: string; dir?: string; prompt?: string; base?: string; effort?: string; provider?: string; yolo?: boolean; resume?: boolean; worktree?: string; project?: string; structured?: boolean; trust?: boolean; resumeAcp?: string
  /** Other saved projects on the same machine to start the agent with, each used as `change` or `reference` (with-dirs-v1). */
  with?: { projectId: string; label: 'change' | 'reference' }[]
  /** The folder project the session belongs to (checked by the controller, never sent to the machine). */
  projectId?: string
  /** The desk pane a plain shell is opened for (New tab, Split). A desk-shell-v1 machine keeps that pane's own command history; an older one ignores it. */
  deskPane?: string
  /** For an isolated session, whether to start from GitHub's latest commit for the base (true) or this machine's copy
   *  (false). Absent uses the project's setting, then the account's. */
  pullLatest?: boolean
  /** Who named the session, sent only with a tool launch: `prompt` when the title comes from the task, `fallback` when it is the generic agent and folder name. */
  titleOrigin?: 'prompt' | 'fallback' }
/** Characters that make what is shown differ from what is sent or stored: control and format characters (\p{Cf}: the
 *  zero-width ones, the direction marks and the bidirectional overrides and isolates) and the two Unicode line separators.
 *  Names, titles and a desk pane's start-up command never hold one. */
export function hasHiddenChars(text: string): boolean { return /[\p{Cc}\p{Cf}\u2028\u2029]/u.test(text) }
/** The text without any of those characters (for a field as it is typed or pasted). */
export function stripHiddenChars(text: string): string { return text.replace(/[\p{Cc}\p{Cf}\u2028\u2029]/gu, '') }
export function validTerminalTitle(title:string):boolean {return !!title.trim()&&Array.from(title).length<=80&&!hasHiddenChars(title)}
/** The message of a refusal that came without the server's own sentence, as a proxy's does. */
export const NO_SENTENCE = 'The terminal connection is unavailable.'
// Interactive terminals intentionally use only the browser cookie, never the
// generic API helper's localStorage API token or a capability in a URL.
export async function terminalRequest(path: string, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers)
  if (init.body) headers.set('Content-Type', 'application/json')
  const response = await fetch(path, { ...init, headers, credentials: 'same-origin', cache: 'no-store' })
  if (!response.ok) {
    let message = NO_SENTENCE, code: string | undefined, detail: string | undefined, field: string | undefined, worktree: UnsavedWorktree | undefined, folder: string | undefined
    try {
      const body = await response.json()
      if (typeof body?.error === 'string' && body.error) message = body.error
      if (typeof body?.code === 'string' && body.code) code = body.code
      if (typeof body?.detail === 'string' && body.detail) detail = body.detail
      if (typeof body?.field === 'string' && body.field) field = body.field
      if (code === 'worktree_unsaved' && typeof body?.worktree?.fingerprint === 'string') worktree = { changed: Number(body.worktree.changed) || 0, unpushed: Number(body.worktree.unpushed) || 0, paths: Array.isArray(body.worktree.paths) ? body.worktree.paths.map(String) : [], fingerprint: body.worktree.fingerprint }
      if (typeof body?.folder === 'string' && body.folder) folder = body.folder
    } catch { /* fixed fallback */ }
    const error = new TerminalError(response.status, message, code, detail, field, worktree)
    if (folder) error.folder = folder
    throw error
  }
  return response
}
async function uploadRefusal(response: Response): Promise<TerminalError> {
  let message = NO_SENTENCE, code: string | undefined, detail: string | undefined, field: string | undefined
  try {
    const body = await response.json()
    if (typeof body?.error === 'string' && body.error) message = body.error
    if (typeof body?.code === 'string' && body.code) code = body.code
    if (typeof body?.detail === 'string' && body.detail) detail = body.detail
    if (typeof body?.field === 'string' && body.field) field = body.field
  } catch { /* fixed fallback */ }
  return new TerminalError(response.status, message, code, detail, field)
}
/** Upload one image body as sent by the browser. It never goes through
 *  terminalRequest, which forces a JSON Content-Type on every body. */
export async function terminalUpload(session: string, image: Blob, signal?: AbortSignal): Promise<{ path: string; reference: string }> {
  const response = await fetch(`/api/v2/terminal/sessions/${encodeURIComponent(session)}/uploads`, {
    method: 'POST',
    body: image,
    headers: new Headers({ 'Content-Type': image.type }),
    credentials: 'same-origin',
    cache: 'no-store',
    signal,
  })
  if (!response.ok) throw await uploadRefusal(response)
  const path = decodeURIComponent(response.headers.get('X-Reet-Upload-Path') ?? '')
  const reference = decodeURIComponent(response.headers.get('X-Reet-Upload-Reference') ?? '')
  if (!reference) throw new TerminalError(response.status, 'The upload did not return a path.')
  return { path, reference }
}
/** Upload one image for a session that is about to start on a machine. The
 *  reply is the path the opening prompt should name. Same body and headers as
 *  a session upload; there is no session yet. */
export async function launchUpload(agentId: string, image: Blob, signal?: AbortSignal): Promise<{ path: string; reference: string }> {
  const response = await fetch(`/api/v2/machines/${encodeURIComponent(agentId)}/uploads`, {
    method: 'POST',
    body: image,
    headers: new Headers({ 'Content-Type': image.type }),
    credentials: 'same-origin',
    cache: 'no-store',
    signal,
  })
  if (!response.ok) throw await uploadRefusal(response)
  const reference = decodeURIComponent(response.headers.get('X-Reet-Upload-Reference') ?? '')
  if (!reference) throw new TerminalError(response.status, 'The upload did not return a path.')
  return { path: decodeURIComponent(response.headers.get('X-Reet-Upload-Path') ?? ''), reference }
}
export async function terminalMachines(signal?: AbortSignal): Promise<TerminalMachine[]> { return (await (await terminalRequest('/api/v2/terminal/machines', { signal })).json()).machines }
/** The machines and, apart, their VMs. A VM is never offered to start on: it is only the machine of a session that
 *  exists (`sessionMachines` in vmHost.ts joins the two for that). An older controller names no VMs. */
export async function terminalFleet(signal?: AbortSignal): Promise<{ machines: TerminalMachine[]; vms: TerminalMachine[] }> {
  const body = await (await terminalRequest('/api/v2/terminal/machines', { signal })).json()
  return { machines: body.machines, vms: body.vms ?? [] }
}
/** Work a reet microVM brought back beside a project's folder, waiting for the person. `createdAt` is unix milliseconds.
 *  An item with neither branch nor patch is a failure: `failure` says what happened, and only Dismiss applies. */
export type ProjectWork = { id: string; projectId: string; projectName: string; host: string; machine: string; dir: string; vm: string; branch: string; patch: string; files: number; names: string[]; failure: string; createdAt: number }
export async function listProjectWork(signal?: AbortSignal): Promise<ProjectWork[]> { return (await (await terminalRequest('/api/v2/project-work', { signal })).json()).items ?? [] }
/** Merge, keep or discard one item; answers the items still waiting. A refusal from the machine throws a TerminalError with its sentence. The id holds a slash (HOST/VM), so it is escaped. */
export async function actOnProjectWork(id: string, action: 'merge' | 'keep' | 'discard'): Promise<ProjectWork[]> {
  return (await (await terminalRequest(`/api/v2/project-work/${encodeURIComponent(id)}/${action}`, { method: 'POST' })).json()).items ?? []
}
const modelsQuery = (tool: string): string => new URLSearchParams({ tool }).toString()
export async function machineModels(agentId: string, tool: string, signal?: AbortSignal): Promise<MachineModels> {
  return (await terminalRequest(`/api/v2/machines/${encodeURIComponent(agentId)}/models?${modelsQuery(tool)}`, { signal })).json()
}
export async function refreshMachineModels(agentId: string, tool: string, signal?: AbortSignal): Promise<MachineModels> {
  return (await terminalRequest(`/api/v2/machines/${encodeURIComponent(agentId)}/models/refresh`, { method: 'POST', signal, body: JSON.stringify({ tool }) })).json()
}
/** Which of a machine's agents are signed in and how much of each plan is left. The
 *  controller answers what it kept while that is recent, and otherwise asks the machine once. */
export async function machineAccounts(agentId: string, signal?: AbortSignal): Promise<MachineAccounts> {
  return (await terminalRequest(`/api/v2/machines/${encodeURIComponent(agentId)}/accounts`, { signal })).json()
}
/** What the agents reported using in [from, to), for the Usage page. The controller answers from its own record. */
export async function usageFor(from: number, to: number, signal?: AbortSignal, tz?: string, by = 'agent'): Promise<UsageAnswer> {
  const params = new URLSearchParams({ from: String(from), to: String(to), by })
  if (tz) params.set('tz', tz)
  return (await terminalRequest(`/api/v2/usage?${params}`, { signal })).json()
}
/** A person asking now: the machine reads its agents' sign-ins and fresh plan limits again. */
export async function refreshMachineAccounts(agentId: string, signal?: AbortSignal): Promise<MachineAccounts> {
  return (await terminalRequest(`/api/v2/machines/${encodeURIComponent(agentId)}/accounts/refresh`, { method: 'POST', signal })).json()
}
export type AllModels = { machines: (Omit<MachineModels, 'tool'> & { agentId: string; host: string; tool?: string })[] }
export async function allModels(tool: string, signal?: AbortSignal): Promise<AllModels> {
  return (await terminalRequest(`/api/v2/models?${modelsQuery(tool)}`, { signal })).json()
}
/** A reviewable OpenCode maintenance plan from stored evidence. Nothing runs. */
export async function machineSoftwarePlan(agentId: string, tool: string, action: 'install' | 'update' | 'rollback' | 'remove', signal?: AbortSignal): Promise<SoftwarePlan> {
  const query = new URLSearchParams({ tool, action }).toString()
  return (await terminalRequest(`/api/v2/machines/${encodeURIComponent(agentId)}/software/plan?${query}`, { signal })).json()
}
/** Apply one reviewed install or update. The controller re-checks the evidence and the connector verifies the artifact. */
export async function applyMachineSoftware(agentId: string, tool: string, action: 'install' | 'update' | 'rollback' | 'remove', signal?: AbortSignal): Promise<{ plan: SoftwarePlan; result: SoftwareApplyResult }> {
  return (await terminalRequest(`/api/v2/machines/${encodeURIComponent(agentId)}/software/apply`, { method: 'POST', body: JSON.stringify({ tool, action }), signal })).json()
}
/** The plan-only fleet review: one stored-evidence row per machine, no machine reads. */
export async function fleetSoftwarePlans(signal?: AbortSignal): Promise<FleetSoftwareRow[]> {
  return (await (await terminalRequest('/api/v2/software/plans', { signal })).json()).machines
}
/**
 * Create an ordered batch from the chosen machines. The controller rebuilds and freezes each plan. A rollback or remove
 * carries the word the person typed; the default batch sends neither key, so its request is unchanged.
 */
export async function createSoftwareBatch(requestId: string, tool: string, agents: string[], destructive?: { action: 'rollback' | 'remove'; confirm: string }, signal?: AbortSignal): Promise<SoftwareBatch> {
  return (await terminalRequest('/api/v2/software/batches', { method: 'POST', body: JSON.stringify({ requestId, tool, agents, ...destructive }), signal })).json()
}
/** The batch still holding this person's place, or null. */
export async function activeSoftwareBatch(signal?: AbortSignal): Promise<SoftwareBatch | null> {
  return (await terminalRequest('/api/v2/software/batches/active', { signal })).json()
}
/** Read one batch as it is now. */
export async function softwareBatch(batchId: string, signal?: AbortSignal): Promise<SoftwareBatch> {
  return (await terminalRequest(`/api/v2/software/batches/${encodeURIComponent(batchId)}`, { signal })).json()
}
export async function retrySoftwareBatchMember(batchId: string, position: number, signal?: AbortSignal): Promise<SoftwareBatch> {
  return (await terminalRequest(`/api/v2/software/batches/${encodeURIComponent(batchId)}/members/${position}/retry`, { method: 'POST', body: JSON.stringify({}), signal })).json()
}
export async function skipSoftwareBatchMember(batchId: string, position: number, signal?: AbortSignal): Promise<SoftwareBatch> {
  return (await terminalRequest(`/api/v2/software/batches/${encodeURIComponent(batchId)}/members/${position}/skip`, { method: 'POST', body: JSON.stringify({}), signal })).json()
}
export async function abandonSoftwareBatch(batchId: string, signal?: AbortSignal): Promise<SoftwareBatch> {
  return (await terminalRequest(`/api/v2/software/batches/${encodeURIComponent(batchId)}/abandon`, { method: 'POST', body: JSON.stringify({}), signal })).json()
}
/** Fleet setup copy: one machine's global agent instructions and portable settings, copied to others. See docs/fleet-setup.md. */
export type FleetSetupItem = { agent: string; kind: string; name: string; format: string; label?: string; bytes: number }
export type FleetSetupFile = { agent: string; kind: string; name: string; destination?: string; state: 'create' | 'merge' | 'unchanged' | 'blocked'; reason?: string; fields?: string[]; widens?: string[]; added?: string[]; removed?: string[]; truncated?: boolean; holdsCredential?: boolean }
export type FleetSetupMachine = { agentId: string; host: string; state: 'ready' | 'unchanged' | 'excluded'; code?: string; reason?: string; widens: boolean; fingerprint?: string; files: FleetSetupFile[] }
/** A file the source machine had but did not send. `reason` is symlink, unreadable or too_large. */
export type FleetSetupLeftOut = { agent: string; kind: string; name: string; reason: string }
export type FleetSetupReview = { readId: string; expiresAt: number; source: { agentId: string; host: string; readAt: number; savedId?: string; savedName?: string }; items: FleetSetupItem[]; leftOut?: FleetSetupLeftOut[]; machines: FleetSetupMachine[] }
export type FleetSetupBatchState = 'pending' | 'running' | 'stopped' | 'done' | 'abandoned'
export type FleetSetupMember = { position: number; agentId: string; host: string; fingerprint?: string; widens: boolean; files: Pick<FleetSetupFile, 'agent' | 'kind' | 'name' | 'state' | 'reason' | 'fields' | 'widens'>[]; state: 'pending' | 'running' | 'applied' | 'failed' | 'skipped' | 'excluded'; code?: string; reason?: string; journal?: string; undoneAt?: number }
export type FleetSetupBatch = { id: string; sourceAgentId: string; sourceHost: string; readAt: number; state: FleetSetupBatchState; widens: boolean; contentHeld: boolean; createdAt: number; updatedAt: number; members: FleetSetupMember[] }
/** Read the source machine and review every other machine (or just `targets`). `items`, when given, names the only files to copy. Nothing is written. */
export async function readFleetSetup(agentId: string, targets?: string[], signal?: AbortSignal, items?: { agent: string; kind: string; name: string }[]): Promise<FleetSetupReview> {
  return (await terminalRequest('/api/v2/setup/fleet/source', { method: 'POST', body: JSON.stringify({ agentId, ...(targets ? { targets } : {}), ...(items ? { items } : {}) }), signal })).json()
}
/** Review a saved setup against every machine (or just `targets`) without reading any source machine. Nothing is written. */
export async function reviewSavedFleetSetup(savedId: string, targets?: string[], signal?: AbortSignal, items?: { agent: string; kind: string; name: string }[]): Promise<FleetSetupReview> {
  return (await terminalRequest('/api/v2/setup/fleet/source', { method: 'POST', body: JSON.stringify({ savedId, ...(targets ? { targets } : {}), ...(items ? { items } : {}) }), signal })).json()
}
/** Asks every machine how it stands against a saved setup, which the controller remembers. No review is held, so the one a
 *  person has open in the copy dialog stays good. */
export async function compareSavedFleetSetup(savedId: string): Promise<void> {
  await terminalRequest('/api/v2/setup/fleet/source', { method: 'POST', body: JSON.stringify({ savedId, compare: true }) })
}
/** Start a batch from the review, machines in the order given. `confirm` is sent only when a machine would widen what agents may do. */
export async function createFleetSetupBatch(requestId: string, readId: string, agents: string[], confirm?: string, signal?: AbortSignal): Promise<FleetSetupBatch> {
  return (await terminalRequest('/api/v2/setup/fleet/batches', { method: 'POST', body: JSON.stringify({ requestId, readId, agents, ...(confirm ? { confirm } : {}) }), signal })).json()
}
export async function activeFleetSetupBatch(signal?: AbortSignal): Promise<FleetSetupBatch | null> {
  return (await terminalRequest('/api/v2/setup/fleet/batches/active', { signal })).json()
}
/** The person's recent copies, newest first and at most 20, finished ones included, so any browser can open and undo one. */
export async function fleetSetupBatches(signal?: AbortSignal): Promise<FleetSetupBatch[]> {
  return (await (await terminalRequest('/api/v2/setup/fleet/batches', { signal })).json()).batches ?? []
}
export async function fleetSetupBatch(batchId: string, signal?: AbortSignal): Promise<FleetSetupBatch> {
  return (await terminalRequest(`/api/v2/setup/fleet/batches/${encodeURIComponent(batchId)}`, { signal })).json()
}
/** Steer a batch: retry or skip a failed machine, abandon between machines, or undo one applied machine from its journal. */
export async function steerFleetSetupBatch(batchId: string, step: 'abandon' | `members/${number}/${'retry' | 'skip' | 'undo'}`, signal?: AbortSignal): Promise<FleetSetupBatch> {
  return (await terminalRequest(`/api/v2/setup/fleet/batches/${encodeURIComponent(batchId)}/${step}`, { method: 'POST', body: JSON.stringify({}), signal })).json()
}
/** A reviewed setup kept on the controller under a name; its text never comes back, only the names and sizes of its files. */
/** How one machine stood the last time it was compared with a saved setup. `left_out` carries the code that says why it was not checked. */
export type SavedFleetSetupMachine = { agentId: string; host: string; state: 'same' | 'differs' | 'left_out'; code: string; checkedAt?: number }
export type SavedFleetSetup = { id: string; name: string; sourceHost: string; readAt: number; items: FleetSetupItem[]; forNewMachines: boolean; createdAt: number; updatedAt: number; machines: SavedFleetSetupMachine[]; newMachines?: { agentId: string; host: string }[] }
/** Keep a held review under a name. A name already in use is a 409 `setup_saved_exists` unless `replace` is true. */
export async function saveFleetSetup(readId: string, name: string, replace = false, signal?: AbortSignal): Promise<SavedFleetSetup> {
  return (await terminalRequest('/api/v2/setup/saved', { method: 'POST', body: JSON.stringify({ readId, name, ...(replace ? { replace: true } : {}) }), signal })).json()
}
export async function savedFleetSetups(signal?: AbortSignal): Promise<SavedFleetSetup[]> {
  return (await (await terminalRequest('/api/v2/setup/saved', { signal })).json()).saved ?? []
}
/** Offer a saved setup to each machine as it is added. Turning one on turns the others off. */
export async function offerSavedFleetSetup(id: string, forNewMachines: boolean, signal?: AbortSignal): Promise<SavedFleetSetup> {
  return (await terminalRequest(`/api/v2/setup/saved/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify({ forNewMachines }), signal })).json()
}
/** Rename a saved setup. The same name rules and errors as saving under a name. */
export async function renameSavedFleetSetup(id: string, name: string, signal?: AbortSignal): Promise<SavedFleetSetup> {
  return (await terminalRequest(`/api/v2/setup/saved/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify({ name }), signal })).json()
}
export async function deleteSavedFleetSetup(id: string, signal?: AbortSignal): Promise<void> {
  await terminalRequest(`/api/v2/setup/saved/${encodeURIComponent(id)}`, { method: 'DELETE', signal })
}
export type TerminalControllerStatus={configured:boolean;available:boolean;reason:string}
export async function terminalControllerStatus(signal?:AbortSignal):Promise<TerminalControllerStatus>{return (await terminalRequest('/api/v2/terminal/status',{signal})).json()}
export async function terminalInventory(signal?: AbortSignal, include?: string): Promise<{ sessions: TerminalSession[]; starts: SessionStart[] }> {
  const body = await (await terminalRequest(`/api/v2/terminal/sessions${include ? `?session=${encodeURIComponent(include)}` : ''}`, { signal })).json()
  return { sessions: body.sessions, starts: body.starts ?? [] }
}
export async function terminalSessions(signal?: AbortSignal, include?: string): Promise<TerminalSession[]> { return (await terminalInventory(signal, include)).sessions }
// A plain create stays byte-identical to before: the launch keys are added only when they have a value.
function launchBody(launch: LaunchRequest | undefined): Record<string, unknown> {
  const body: Record<string, unknown> = {}
  for (const key of ['tool', 'model', 'dir', 'prompt', 'projectId', 'base', 'effort', 'provider', 'worktree', 'project'] as const) if (launch?.[key]) body[key] = launch[key]
  if (launch?.pullLatest !== undefined) body.pullLatest = launch.pullLatest
  if (launch?.with?.length) body.with = launch.with
  if (launch?.yolo) body.yolo = true
  if (launch?.resume) body.resume = true
  if (launch?.structured) body.structured = true
  if (launch?.trust) body.trust = true
  if (launch?.resumeAcp) body.resumeAcp = launch.resumeAcp
  if (launch?.tool && launch.titleOrigin) body.titleOrigin = launch.titleOrigin
  if (launch?.deskPane) body.deskPane = launch.deskPane
  return body
}
export async function createTerminal(agentId: string, requestId: string, title: string, cols = 100, rows = 30, signal?: AbortSignal, launch?: LaunchRequest): Promise<TerminalSession> {
  const body: Record<string, unknown> = { agentId, requestId, title, cols, rows, ...launchBody(launch) }
  return (await terminalRequest('/api/v2/terminal/sessions', { method: 'POST', signal, body: JSON.stringify(body) })).json()
}
export async function terminalTicket(session: string, cols: number, rows: number, takeover: boolean, signal?: AbortSignal, nativeView = false): Promise<string> { return (await (await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(session)}/attachments`, { method: 'POST', body: JSON.stringify({ cols, rows, takeover, ...(nativeView ? { nativeView: true } : {}) }), signal })).json()).ticket }
/** The launch stages a machine has reported for a create still running; empty when it reports none (an older machine). */
export async function launchProgress(agentId: string, requestId: string, signal?: AbortSignal): Promise<{ stage: string; at: number }[]> {
  return (await (await terminalRequest(`/api/v2/machines/${encodeURIComponent(agentId)}/launch-progress/${encodeURIComponent(requestId)}`, { signal })).json()).stages ?? []
}
export async function machineHealth(signal?: AbortSignal): Promise<HealthResponse> { return (await terminalRequest('/api/v2/machines/health', { signal })).json() }
export async function renameTerminal(id: string, title: string): Promise<void> { await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}`, { method:'PATCH', body:JSON.stringify({title}) }) }
/** `forgetDesk` is End the shell on a desk pane: the pane is gone for good, so a desk-shell-v1 machine also removes that pane's own command history. Take off this desk does not send it. */
export async function endTerminal(id: string, requestId: string, removeHistory=false, factoryOutcome='', forgetDesk=false): Promise<void> { await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/end`, { method:'POST', body:JSON.stringify(forgetDesk?{requestId,removeHistory,factoryOutcome,forgetDesk}:{requestId,removeHistory,factoryOutcome}) }) }
// A start is everything between the press and the session, which the server carries by itself (docs/terminal-launch.md).
export type StartStep = { name: 'machine' | 'code' | 'skills' | 'agent' | 'shell'; state: 'waiting' | 'running' | 'paused' | 'done' | 'skipped' | 'failed' | 'stopped'; stage?: string; began?: number; ended?: number }
export type StartPause = { kind: 'skills' | 'yolo'; sentence: string; until: number }
export type StartMessage = { id: string; text: string; failed?: boolean }
export type StartImage = { mime: string; size: number }
export type StartMachine = { agentId: string; host: string }
/** What a start was asked with, as the server holds it: every key is there, empty when it was not set. */
export type StartLaunch = { agentId: string; requestId: string; title: string; cols: number; rows: number; tool: string; base: string; pullLatest: boolean | null; effort: string; provider: string; yolo: boolean; resume: boolean; model: string; dir: string; prompt: string; worktree: string; project: string; projectId: string; structured: boolean; trust: boolean; resumeAcp: string; titleOrigin: string; deskPane: string; with: { projectId: string; label: string }[] | null }
export type SessionStart = { requestId: string; state: 'starting' | 'paused' | 'stopping' | 'started' | 'failed' | 'stopped'; by: 'mcp' | 'gaffer' | 'machine' | 'browser'; title: string; tool: string; where: 'vm' | 'machine'; from?: 'github' | 'folder'; repo?: string; structured: boolean; machine: StartMachine; vm?: StartMachine; projectId?: string; askedProjectId?: string; steps: StartStep[]
  code?: string; field?: string; sentence?: string; detail?: string; pause?: StartPause; canStop: boolean; canRetry: boolean; canCopy: boolean; uncertain?: boolean; vmRemade?: boolean; seen?: boolean; session?: { id: string; agentId: string; title: string }
  /** Unix ms, as every time of a start; `now` is the server's clock, which the steps' times are read against. */
  createdAt: number; endedAt?: number; now: number
  /** Only `readStart` gives these five. `images` are those that the server still holds, of the `askedImages` it was posted with, and
   *  `askedDir` is the folder that its saved project had then, for one in a new microVM. */
  launch?: StartLaunch; images?: StartImage[]; askedImages?: number; askedDir?: string; messages?: StartMessage[] }
/** `code` is what the form showed that a saved project's new microVM gets: its repository, or the folder that is copied. */
export type StartAsk = LaunchRequest & { agentId: string; requestId: string; title: string; where: 'vm' | 'machine'; repo?: string; from?: 'github' | 'folder'; empty?: boolean; code?: string; images?: number }
const startPath = (id: string): string => `/api/v2/terminal/starts/${encodeURIComponent(id)}`
// The server takes only a JSON POST, so one with nothing to say sends {}.
async function startPost(path: string, body: unknown = {}, signal?: AbortSignal): Promise<Response> { return terminalRequest(path, { method: 'POST', body: JSON.stringify(body), signal }) }
export async function postStart(ask: StartAsk, signal?: AbortSignal): Promise<SessionStart> {
  const { agentId, requestId, title, where, repo, from, empty, code, images } = ask
  return (await startPost('/api/v2/terminal/starts', { agentId, requestId, title, cols: 100, rows: 30, ...launchBody(ask), where, ...(repo ? { repo } : {}), ...(from ? { from } : {}), ...(empty ? { empty } : {}), ...(code ? { code } : {}), ...(images ? { images } : {}) }, signal)).json()
}
export async function readStart(id: string, signal?: AbortSignal): Promise<SessionStart> { return (await terminalRequest(startPath(id), { signal })).json() }
export async function stopStart(id: string): Promise<SessionStart> { return (await startPost(`${startPath(id)}/stop`)).json() }
export async function answerStart(id: string, pause: 'skills' | 'yolo'): Promise<SessionStart> { return (await startPost(`${startPath(id)}/answer`, { pause })).json() }
export async function retryStart(id: string, requestId: string, from?: 'folder'): Promise<SessionStart> { return (await startPost(`${startPath(id)}/retry`, { requestId, from })).json() }
export async function dismissStart(id: string, signal?: AbortSignal): Promise<void> { await startPost(`${startPath(id)}/dismiss`, {}, signal) }
export async function messageStart(id: string, messageId: string, text: string): Promise<SessionStart> { return (await startPost(`${startPath(id)}/messages`, { id: messageId, text }, AbortSignal.timeout(15000))).json() }
/** Picture `n` of a start that is about to be posted. Its bytes go as `launchUpload` sends them. */
export async function putStartImage(id: string, n: number, image: Blob, signal?: AbortSignal): Promise<void> {
  const response = await fetch(`${startPath(id)}/images/${n}`, { method: 'PUT', body: image, headers: new Headers({ 'Content-Type': image.type }), credentials: 'same-origin', cache: 'no-store', signal })
  if (!response.ok) throw await uploadRefusal(response)
}
export async function startImage(id: string, n: number, signal?: AbortSignal): Promise<Blob> { return (await terminalRequest(`${startPath(id)}/images/${n}`, { signal })).blob() }
export const startHref = (start: Pick<SessionStart, 'machine' | 'requestId'>): string => `/sessions?view=terminal&agent=${encodeURIComponent(start.machine.agentId)}&start=${encodeURIComponent(start.requestId)}`
/** 32 lower-case hex characters, the only id a start takes. */
export const newStartId = (): string => Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2, '0')).join('')
/** The address that opens one session (R17). Only ids go in the address. */
export const sessionHref = (session: Pick<TerminalSession, 'agentId' | 'id'>): string => `/sessions?agent=${encodeURIComponent(session.agentId)}&session=${encodeURIComponent(session.id)}`
export function terminalClosed(state: SessionState): boolean { return ['ended','exited','lost'].includes(state) }
/** Visibility is independent of termination: pending ends still reserve quota. */
export function terminalArchivable(state: SessionState): boolean { return state === 'end_requested' || terminalClosed(state) }
export function terminalArchiveBody(state: SessionState): string {
  return state === 'end_requested'
    ? 'This hides the session from your history without confirming that it has stopped. The end request stays queued until the machine reconnects, and the session still counts towards its limit until closure is confirmed. Files on the machine are kept. You cannot restore it from the web interface.'
    : 'This removes the closed session from your history. Files on the machine are kept. You cannot restore it from the web interface.'
}
/** The question asked before deleting uncommitted work: the session's worktree goes with it, and only the person's yes removes unsaved changes. */
export function discardWorktreeBody(w: UnsavedWorktree): string {
  return `This session's worktree has ${w.changed} uncommitted change${w.changed === 1 ? '' : 's'}${w.unpushed ? ` and ${w.unpushed} unpushed commit${w.unpushed === 1 ? '' : 's'} (the branch is kept)` : ''}. Removing the session deletes those uncommitted changes.`
}
/** The question asked when a session's worktree cannot be reached: the person can still remove the session and leave its worktree behind. */
export function unreachableWorktreeBody(message: string): string {
  return `${message} Remove the session from history anyway? Its worktree stays on the machine, and its branch is kept.`
}
/** Remove a session from history. Its worktree is removed with it; uncommitted changes need `confirmUnsaved` to say yes, and a worktree that cannot be reached needs `confirmUnreachable`, which leaves it behind. */
export async function archiveTerminal(id: string, confirmUnsaved?: (w: UnsavedWorktree) => boolean | Promise<boolean>, confirmUnreachable?: (message: string) => boolean | Promise<boolean>): Promise<void> {
  const path = `/api/v2/terminal/sessions/${encodeURIComponent(id)}/archive`
  try { await terminalRequest(path, { method: 'POST', body: '{}' }) } catch (e) {
    if (!(e instanceof TerminalError)) throw e
    if (e.code === 'worktree_unsaved' && e.worktree && confirmUnsaved && (await confirmUnsaved(e.worktree))) {
      const w = e.worktree
      await terminalRequest(path, { method: 'POST', body: JSON.stringify({ discard: true, changed: w.changed, unpushed: w.unpushed, fingerprint: w.fingerprint }) })
      return
    }
    if (e.code === 'worktree_unreachable' && confirmUnreachable && (await confirmUnreachable(e.message))) {
      await terminalRequest(path, { method: 'POST', body: JSON.stringify({ discard: true }) })
      return
    }
    throw e
  }
}
/** Choose one option of the dialog a terminal agent waits on. Never throws: the result says what happened, and `sentence` is the server's own words. */
export async function answerTerminalQuestion(id: string, fingerprint: string, option: number): Promise<TerminalAnswerResult> {
  try {
    const done = await (await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/answer`, { method: 'POST', body: JSON.stringify({ fingerprint, option }), signal: AbortSignal.timeout(20000) })).json()
    return { kind: done?.alreadyAnswered ? 'alreadyAnswered' : 'answered' }
  } catch (error) {
    if (!(error instanceof TerminalError)) return { kind: (error as Error)?.name === 'TimeoutError' ? 'noReply' : 'failed' }
    const sentence = error.message
    if (error.status === 409) return { kind: error.code === 'question_changed' ? 'changed' : error.code === 'update_required' ? 'updateRequired' : error.code === 'answer_busy' ? 'busy' : 'failed', sentence }
    return { kind: error.status === 403 ? 'readOnly' : error.status === 503 ? 'offline' : 'failed', sentence }
  }
}
/** A pane's log as its machine sees it: whether it runs, the file there, its size, and `full` once it stopped at the cap. */
export type PaneLogState = { on: boolean; path?: string; bytes?: number; full?: boolean }
/** Where one log file stops (the machine's cap, pane-log-v1). */
export const PANE_LOG_CAP = '64 MiB'
/** Turns the log of a terminal session's output on or off on its machine, or reads its state. The log never comes here. */
export async function paneLog(id: string, action: 'on' | 'off' | 'status', signal?: AbortSignal): Promise<PaneLogState> { return (await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/log`, { method: 'POST', body: JSON.stringify({ action }), signal: within(signal) })).json() }
export async function markSessionSeen(id: string, signal?: AbortSignal): Promise<void> { await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/seen`, { method: 'POST', body: '{}', signal: within(signal) }) }
export async function terminalHistory(id: string, signal?: AbortSignal): Promise<string> { return (await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/history?lines=2000`, {signal})).text() }

/** The server's own sentence for a locked machine (its 409 `machine_locked` says the same). */
export const LOCKED_SENTENCE = 'Locked on the machine. Only someone there can unlock it, with `reet agent unlock`.'
export function readiness(machine?: TerminalMachine): string {
  if (!machine) return 'Choose an enrolled machine.'
  if (machine.gone) return 'This microVM was destroyed.'
  if (machine.locked || machine.capabilities?.locked) return LOCKED_SENTENCE
  if (machine.serverEnabled===false) return 'Remote terminals are disabled on this server. Run reet terminal start on the controller, with accounts mode and an HTTPS public URL configured. Monitoring and local shells remain available.'
  const caps = machine.capabilities
  if (!caps) return 'Start the background agent on this machine to connect.'
  if (!caps.terminalControl) return 'Update the reet agent to enable terminal support.'
  if (!caps.terminalEnabled) return 'Enable terminal access locally on this machine.'
  if (caps.readiness === 'tmux_unavailable') return 'Run reet agent terminal setup on this machine to install or repair tmux 3.2+.'
  if (caps.readiness === 'supervisor_unavailable') return 'Install or start the independent terminal service on this machine.'
  if (machine.kept && !machine.ready) return KEPT_SENTENCE
  if (!machine.ready) return 'The machine is reconnecting. Existing shells will be kept.'
  return ''
}
const KEPT_SENTENCE = 'This microVM is shut down, with its work kept. A session started in it starts it again first.'
/** Why one session cannot be started there; '' when it can. A kept microVM is started again for it, within KEPT_START_MS. */
export function startReadiness(machine?: TerminalMachine): string {
  const why = readiness(machine)
  return why === KEPT_SENTENCE ? '' : why
}
/** How long a start waits when its microVM has to start first: the controller waits three minutes for a busy host and about five for the VM. */
export const KEPT_START_MS = 510000

/** A machine card's sentence: an enrolled machine the terminal list does not know yet has not connected for terminals. */
export function cardReadiness(machine?: TerminalMachine): string {
  return machine ? readiness(machine) : "This machine hasn't connected for terminals yet."
}

export type TerminalCommand={id:string;name:string;command:string;description:string;revision:number;createdAt:number;updatedAt:number}
export async function savedCommands(signal?:AbortSignal):Promise<TerminalCommand[]>{return(await(await terminalRequest('/api/v2/terminal/commands',{signal:signal?AbortSignal.any([signal,AbortSignal.timeout(15000)]):AbortSignal.timeout(15000)})).json()).commands}
export async function saveCommand(item:Pick<TerminalCommand,'name'|'command'|'description'>,current?:TerminalCommand):Promise<TerminalCommand>{return(await terminalRequest('/api/v2/terminal/commands'+(current?`/${encodeURIComponent(current.id)}`:''),{method:current?'PATCH':'POST',signal:AbortSignal.timeout(15000),body:JSON.stringify({...item,revision:current?.revision||0})})).json()}
export async function removeCommand(item:TerminalCommand):Promise<void>{await terminalRequest(`/api/v2/terminal/commands/${encodeURIComponent(item.id)}`,{method:'DELETE',signal:AbortSignal.timeout(15000),body:JSON.stringify({revision:item.revision})})}

export type TerminalPrompt={id:string;title:string;description:string;body:string;category:string;tool:string;model:string;effort:string;revision:number;createdAt:number;updatedAt:number}
export type TerminalPromptWrite=Pick<TerminalPrompt,'title'|'description'|'body'|'category'|'tool'|'model'|'effort'>
const promptSignal=(signal?:AbortSignal)=>signal?AbortSignal.any([signal,AbortSignal.timeout(15000)]):AbortSignal.timeout(15000)
export async function savedPrompts(signal?:AbortSignal):Promise<TerminalPrompt[]>{return(await(await terminalRequest('/api/v2/terminal/prompts',{signal:promptSignal(signal)})).json()).prompts}
export async function savePrompt(item:TerminalPromptWrite,current?:TerminalPrompt):Promise<TerminalPrompt>{return(await terminalRequest('/api/v2/terminal/prompts'+(current?`/${encodeURIComponent(current.id)}`:''),{method:current?'PATCH':'POST',signal:AbortSignal.timeout(15000),body:JSON.stringify({...item,revision:current?.revision||0})})).json()}
export async function removePrompt(item:Pick<TerminalPrompt,'id'|'revision'>):Promise<void>{await terminalRequest(`/api/v2/terminal/prompts/${encodeURIComponent(item.id)}`,{method:'DELETE',signal:AbortSignal.timeout(15000),body:JSON.stringify({revision:item.revision})})}

/** `pane` is a desk pane's own history (desk-shell-v1): listed first, or a source marked unavailable when that pane's shell keeps none. */
export type CommandHistorySource='bash'|'zsh'|'pane'
export type CommandHistoryEntry={command:string;source:CommandHistorySource;timestamp?:number}
export type CommandHistorySnapshot={entries:CommandHistoryEntry[];sources:{source:CommandHistorySource;available:boolean;reason?:string}[];truncated:boolean;skipped:number}
export async function commandHistory(id:string,signal?:AbortSignal):Promise<CommandHistorySnapshot>{return(await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/command-history`,{signal:signal?AbortSignal.any([signal,AbortSignal.timeout(15000)]):AbortSignal.timeout(15000)})).json()}

const withTimeout = (signal?: AbortSignal) => signal ? AbortSignal.any([signal, AbortSignal.timeout(15000)]) : AbortSignal.timeout(15000)
/** Records that a skill row of the session's list was inserted, so the session and its project remember it. */
export async function skillUsed(sessionId: string, skillId: string): Promise<void> { await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(sessionId)}/skills/used`, { method: 'POST', body: JSON.stringify({ skillId }), signal: AbortSignal.timeout(15000) }) }
export async function getSessionSkills(sessionId: string, signal?: AbortSignal): Promise<SessionSkills> { return (await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(sessionId)}/skills`, { signal: signal ? AbortSignal.any([signal, AbortSignal.timeout(15000)]) : AbortSignal.timeout(15000) })).json() }
/** What a start gets of its project's variables, by name only; or none, and why where reet knows; or why it would be refused.
 *  `doubt` is what reet cannot be sure of, beside that or alone. */
export type StartVariables = { project?: string; names?: string[]; why?: string; refused?: string; doubt?: string }
/** Where a start works, for what it gets: a folder (`dir`) for a project, a kept microVM's id, or a 'new' one for a project or repository. */
export type StartPlace = { project?: string; repo?: string; vm?: string }
/** The skills an agent would load on a machine before any session exists, for the start dialog. `chat` is a chat, not a terminal.
 *  With `start`, also what that start gets of its project's variables. */
export async function machineSkills(agentId: string, tool: string, chat: boolean, signal?: AbortSignal, dir = '', start?: StartPlace): Promise<SessionSkills & { variables?: StartVariables }> {
  const p = new URLSearchParams({ tool })
  if (chat) p.set('chat', '1')
  if (dir) p.set('dir', dir)
  if (start) { p.set('start', '1'); for (const [key, value] of Object.entries(start)) if (value) p.set(key, value) }
  return (await terminalRequest(`/api/v2/machines/${encodeURIComponent(agentId)}/skills?${p}`, { signal: withTimeout(signal) })).json()
}

// Saved Projects, kept to read: the list, their runs and a run, and the worktree status and remove a run's worktree
// takes. Same cookie-only requests as terminals; every call gives up after 15 seconds. Nothing here changes a Project.
const within = (signal?: AbortSignal, ms = 15000): AbortSignal => (signal ? AbortSignal.any([signal, AbortSignal.timeout(ms)]) : AbortSignal.timeout(ms))
const projectPath = (id: string): string => `/api/v2/projects/${encodeURIComponent(id)}`
const ifMatch = (version: number): Record<string, string> => ({ 'If-Match': `"${version}"` })

export async function listProjects(signal?: AbortSignal): Promise<Project[]> { return (await (await terminalRequest('/api/v2/projects', { signal: within(signal) })).json()).projects }
export async function projectRuns(projectId: string, signal?: AbortSignal): Promise<ProjectRun[]> { return (await (await terminalRequest(`${projectPath(projectId)}/runs`, { signal: within(signal) })).json()).runs }
export async function getRun(runId: string, signal?: AbortSignal): Promise<ProjectRun> { return (await terminalRequest(`/api/v2/project-runs/${encodeURIComponent(runId)}`, { signal: within(signal) })).json() }
// Start in several projects: one run of the folder projects chosen in the rail (POST /api/v2/folder-projects/runs), read and
// retried under the folder projects' routes. The start is idempotent by its request id; a member's retry asks the controller,
// which keeps the same request id while the earlier create may have started an agent.
export type SelectionRunBody = { requestId: string; projectIds: string[]; tool: string; model: string; effort: string; prompt: string; worktree: boolean; yolo?: boolean }
const selectionRunPath = (runId: string): string => `/api/v2/folder-projects/runs/${encodeURIComponent(runId)}`
export async function startSelectionRun(body: SelectionRunBody, signal?: AbortSignal): Promise<ProjectRun> {
  return (await terminalRequest('/api/v2/folder-projects/runs', { method: 'POST', signal: within(signal), body: JSON.stringify(body) })).json()
}
export async function getSelectionRun(runId: string, signal?: AbortSignal): Promise<ProjectRun> { return (await terminalRequest(selectionRunPath(runId), { signal: within(signal) })).json() }
export async function retrySelectionMember(runId: string, position: number, signal?: AbortSignal): Promise<ProjectRun> {
  return (await terminalRequest(`${selectionRunPath(runId)}/members/${position}/retry`, { method: 'POST', signal: within(signal), body: '{}' })).json()
}
export async function worktreeStatus(target: WorktreeTarget, signal?: AbortSignal): Promise<WorktreeStatus> {
  return (await terminalRequest('/api/v2/terminal/worktrees/status', { method: 'POST', signal: within(signal), body: JSON.stringify(target) })).json()
}
export type RemovedWorktree = { ok: boolean; path?: string; branch: string; confirmedBy?: string }
/** Removes a worktree only if the machine's counts still equal the ones shown; the branch is kept. */
export async function removeWorktree(target: WorktreeTarget, shown: { changed: number; unpushed: number }, signal?: AbortSignal, discard?: { fingerprint: string }): Promise<RemovedWorktree> {
  // discard is sent only when the person confirmed deleting the uncommitted changes they were shown.
  return (await terminalRequest('/api/v2/terminal/worktrees/remove', { method: 'POST', signal: within(signal), body: JSON.stringify({ ...target, changed: shown.changed, unpushed: shown.unpushed, ...(discard ? { discard: true, fingerprint: discard.fingerprint } : {}) }) })).json()
}

// Folder projects: one folder on one machine (GET/POST /api/v2/folder-projects, GET/PATCH/DELETE …/{id}, POST …/reorder).
// The same cookie-only requests as terminals and Projects; an update or delete names the version it read (If-Match), and
// a project changed since answers 409 `project_changed`. The single read and every write give the version (the ETag).
export type WorktreeDefault = 'inherit' | 'yes' | 'no'
export type ProjectIsolation = '' | 'worktree' | 'vm'
/** Whether an isolated session starts from GitHub's latest commit for its base: 'inherit' (the account's setting), 'yes'
 *  or 'no'. The controller turns 'yes' into GitHub's own branch (origin/<base>), which the machine fetches as it makes the
 *  worktree. */
export type PullLatest = WorktreeDefault
export type FolderProject = {
  id: string
  /** The machine's enrollment id: pass it as it is as the agentId of `browseFolder`, `listBranches` and `createTerminal`. */
  host: string
  /** The machine's current name for display; "" once the machine is no longer enrolled. */
  machine: string
  /** True when the project is on a reet microVM: Start an agent and a Factory outcome do not offer it. */
  onVm?: boolean
  /** What a move to another machine left behind, in the answer to that change alone. */
  message?: string
  dir: string; name: string; isRepo: boolean; baseBranch: string; worktreeDefault: WorktreeDefault
  /** Whether a fresh worktree starts from GitHub's latest code: 'inherit' uses the account's setting. */
  pullLatest: PullLatest
  /** Reet cloned this repository on the machine itself (From GitHub), so where a session starts needs no confirmation
   *  (`needsConfirm`). Absent when false. */
  cloned?: boolean
  /** The folder a copied project's code was copied in from, as the project's name for it; absent for any other. */
  copiedFrom?: string
  /** The GitHub repository the project was added from, as `owner/name`; absent for a folder added from a machine. */
  origin?: string
  /** reet cloned it for one start (A repository from GitHub… in Start an agent or a Factory outcome) and removes it once
   *  nothing uses it: a clone on a machine only when nothing in it would be lost, a microVM with what is in it. Absent when false. */
  temporary?: boolean
  /** Why reet last left a temporary project and its clone in place, as a sentence; absent when it has not had to. */
  keptBecause?: string
  /** The GitHub repository (`owner/name`) a folder added by path pushes to, as its machine reported its origin; absent
   *  when it has none on github.com or has not been asked yet. A project added From GitHub has `origin` instead. */
  remote?: string
  /** The rail colour's id from projectColour.ts, "" when none. */
  colour: string
  /** The group that holds the project; absent or "" when ungrouped. */
  groupId?: string
  defaultTool: string; defaultModel: string; defaultEffort: string
  /** Sessions in this project open with YOLO selected; each start still confirms. */
  defaultYolo: boolean
  hasStarterPrompt: boolean
  /** Only in the single read (`getFolderProject`), for the edit form. */
  starterPrompt?: string
  /** What a Factory delivery here is held to (deliveryPolicy.ts); absent from an older controller, which means the default. */
  deliveryPolicy?: { requiredChecks?: string; allowOpenThreads?: boolean; allowChangesRequested?: boolean; allowSameReviewer?: boolean; allowOverride?: boolean }
  /** The GitHub label whose open issues wait on the Factory page; absent when off, or from an older controller. */
  issueLabel?: string
  /** Where agents may work: absent for anywhere (or from an older controller), else only in a worktree or a microVM. */
  isolation?: ProjectIsolation
  /** No agent starts or continues on reet's YOLO here: absent when off, or from an older controller. */
  noYolo?: boolean
  /** The one-time notice from moving saved Projects here: the names of the other Projects with this folder whose shared
   * prompts were not kept ("A, B"), or "". Show it once; an update with `note: ''` clears it. */
  note: string
  position: number; createdAt: number; updatedAt: number; version: number
}
/** A create sends host (the machine's enrollment id) and dir at least; an update sends only what changed (absent keeps, "" clears a text field).
 * `note` can only be cleared (anything else is 422 `invalid_note`). */
export type FolderProjectInput = Partial<Pick<FolderProject, 'host' | 'dir' | 'name' | 'isRepo' | 'baseBranch' | 'worktreeDefault' | 'pullLatest' | 'colour' | 'defaultTool' | 'defaultModel' | 'defaultEffort' | 'defaultYolo' | 'starterPrompt' | 'deliveryPolicy' | 'issueLabel' | 'isolation' | 'noYolo'>> & { note?: '' }
/** `warn`: the message says what is left to do, such as sessions that still hold its variables. */
export type RemovedFolderProject = { ok: boolean; message: string; cloneDeleted?: boolean; warn?: boolean }
/** One of a project's variables. Its value is on the project's machine and never comes back. */
export type ProjectVariable = { name: string; routes: string[]; real: boolean; setAt: number; removing: boolean }
/** A session that runs with a value the project no longer has, or a microVM that may (its id is its agent's, or host/name). */
export type VariableHolder = { kind: 'session' | 'vm'; id: string; name: string }
/** `state` is whether they can be changed now; `reason` says why not, as a refused save would. `refused` is the names a
 *  project may not set and the starts of more, each with why; `most` is how many it may have. */
export type ProjectVariables = { variables: ProjectVariable[]; state: 'ready' | 'offline' | 'locked' | 'off' | 'old' | 'vm'; reason: string; heldBy: VariableHolder[]
  refused: { names: Record<string, string>; starts: Record<string, string> }; most: number; message?: string }
/** The rail's list; `savedWaiting` counts saved Project repositories still waiting for room (offer `importSavedProjects`). */
export type FolderProjectList = { projects: FolderProject[]; savedWaiting: number }
/** What bringing in the waiting saved repositories did, with the list as it now is and one sentence to show. */
export type ImportedSavedProjects = FolderProjectList & { created: number; skipped: number; message: string }

export type BrowseRepo = 'root' | 'inside' | 'none'
export type BrowseEntry = { name: string; dir: boolean; repoRoot: boolean; hidden: boolean }
export type BrowseResult = { path: string; home: string; parent: string; repo: BrowseRepo; repoTop: string; entries: BrowseEntry[]; more: boolean; partial: boolean; scanned: number; omitted: number }
/** The machine's reasons for not listing a folder; `off` (folder browsing switched off there) reaches the page as `browse_off`. */
export type BrowseReason = 'not_found' | 'not_dir' | 'outside_home' | 'denied' | 'unreadable' | 'conflict' | 'off'
/** `session` names one opened browser (a fresh id per dialog), so its pages share one audit row. */
export type BrowseQuery = { path?: string; after?: string; filter?: string; hidden?: boolean; session: string }
export type BranchesResult = { current: string; default: string; branches: string[]; more: boolean }

export const FOLDER_PROJECT_ERROR_CODES = ['project_exists', 'project_limit', 'project_changed', 'project_rate_limited', 'name_taken', 'unknown_machine', 'project_not_found', 'invalid_version', 'invalid_order'] as const
export const BROWSE_ERROR_CODES = ['browse_unsupported', 'browse_off', 'browse_busy', 'browse_rate_limited', 'not_found', 'not_dir', 'outside_home', 'denied', 'unreadable', 'machine_timeout', 'machine_error', 'machine_unavailable'] as const
export const BRANCHES_ERROR_CODES = ['branches_unsupported', 'branches_denied', 'branches_busy', 'branches_rate_limited', 'not_repo_root', 'outside_home', 'git_failed', 'machine_timeout', 'machine_error', 'machine_unavailable'] as const
export type FolderProjectErrorCode = typeof FOLDER_PROJECT_ERROR_CODES[number]
export type BrowseErrorCode = typeof BROWSE_ERROR_CODES[number]
export type BranchesErrorCode = typeof BRANCHES_ERROR_CODES[number]
/** The refusal's code when it is one the caller handles, else undefined (show the sentence, `error.message`, as it is). */
export function refusalCode<C extends string>(error: unknown, codes: readonly C[]): C | undefined {
  return error instanceof TerminalError && error.code && (codes as readonly string[]).includes(error.code) ? error.code as C : undefined
}

/** The sentence to show for a failed request: the server's own refusal as sent, or one plain sentence when no answer came. */
export function refusalSentence(error: unknown): string {
  if (error instanceof TerminalError) return error.message
  if (error instanceof Error && error.name === 'TimeoutError') return "reet didn't answer in time, so it may still be doing that. Look again in a moment."
  return "That didn't reach reet. Check your connection, then try again."
}

export const folderProjectPath = (id: string): string => `/api/v2/folder-projects/${encodeURIComponent(id)}`
function versionHeader(version: number): Record<string, string> {
  if (!Number.isSafeInteger(version) || version < 1) throw new Error('A change needs the version of the project it was made from.')
  return ifMatch(version)
}
/** The version a response names: its ETag when it has one, else the body's. */
async function withVersion(response: Response): Promise<FolderProject> {
  const project: FolderProject = await response.json()
  const tag = /^"(\d+)"$/.exec(response.headers.get('ETag') ?? '')
  if (tag) project.version = Number(tag[1])
  return project
}

export async function listFolderProjects(signal?: AbortSignal): Promise<FolderProject[]> { return (await (await terminalRequest('/api/v2/folder-projects', { signal: within(signal) })).json()).projects }
export async function folderProjectList(signal?: AbortSignal): Promise<FolderProjectList> { return (await terminalRequest('/api/v2/folder-projects', { signal: within(signal) })).json() }
/** Brings in the saved Project repositories that waited for room; with nothing waiting it changes nothing. */
export async function importSavedProjects(signal?: AbortSignal): Promise<ImportedSavedProjects> {
  return (await terminalRequest('/api/v2/folder-projects/import-saved', { method: 'POST', signal: within(signal), body: '{}' })).json()
}
/** The folder project made from a saved Project (for an old /projects/<id> address), or null when none was. */
export async function folderProjectForLegacy(projectId: string, signal?: AbortSignal): Promise<string | null> {
  try {
    const answer = await (await terminalRequest(`/api/v2/folder-projects?${new URLSearchParams({ legacy: projectId })}`, { signal: within(signal) })).json()
    return typeof answer?.id === 'string' ? answer.id : null
  } catch (e) {
    if (e instanceof TerminalError && e.status === 404) return null
    throw e
  }
}
export async function getFolderProject(id: string, signal?: AbortSignal): Promise<FolderProject> { return withVersion(await terminalRequest(folderProjectPath(id), { signal: within(signal) })) }
export async function createFolderProject(input: FolderProjectInput, signal?: AbortSignal): Promise<FolderProject> {
  return withVersion(await terminalRequest('/api/v2/folder-projects', { method: 'POST', signal: within(signal), body: JSON.stringify(input) }))
}
export async function updateFolderProject(id: string, input: FolderProjectInput, version: number, signal?: AbortSignal): Promise<FolderProject> {
  const headers = versionHeader(version)
  return withVersion(await terminalRequest(folderProjectPath(id), { method: 'PATCH', signal: within(signal), body: JSON.stringify(input), headers }))
}
/** Removes a project from reet. With `clone` (the fingerprint `projectClone` gave for a removable clone) the machine first
 *  deletes the clone reet made, and the project goes only when the machine confirms that: 409 `clone_changed` when the
 *  clone is no longer what was shown, 409 `clone_kept` with why, 409 `clone_unconfirmed` when reet cannot say whether the
 *  folder went. The machine answers a delete within a minute, so that request waits longer than the others. */
/** With `discardWork`, the person chose to lose a copied VM's work after a bring of it failed (409 copy_bring_failed): its VM
 *  is destroyed, which the controller gives the machine 2m15s for. */
/** With `bringsWork`, the project is a copy in a VM: its work comes back first, which the controller gives the machine 4m15s for. */
export async function deleteFolderProject(id: string, version: number, signal?: AbortSignal, clone?: { fingerprint: string } | { discardWork: true } | { bringsWork: true }): Promise<RemovedFolderProject> {
  const headers = versionHeader(version)
  if (clone && 'discardWork' in clone) return (await terminalRequest(folderProjectPath(id), { method: 'DELETE', signal: within(signal, 150000), headers, body: JSON.stringify({ discard_work: true }) })).json()
  if (!clone || 'bringsWork' in clone) return (await terminalRequest(folderProjectPath(id), { method: 'DELETE', signal: within(signal, clone ? 270000 : undefined), headers })).json()
  const body = JSON.stringify({ deleteClone: true, fingerprint: clone.fingerprint })
  return (await terminalRequest(folderProjectPath(id), { method: 'DELETE', signal: within(signal, CLONE_REMOVE_MS), headers, body })).json()
}
// The controller gives the machine 30 seconds for one change, after any other change to the project that is under way.
const VARIABLE_MS = 75000
const variablesPath = (id: string, name = ''): string => `${folderProjectPath(id)}/variables${name ? `/${encodeURIComponent(name)}` : ''}`
/** Counts as a write: read once as the section opens, never on a timer. */
export async function projectVariables(id: string, signal?: AbortSignal): Promise<ProjectVariables> { return (await terminalRequest(variablesPath(id), { signal: within(signal) })).json() }
/** Sends a value to the project's machine. The name goes in the address, so it must be one that `nameProblem` takes. */
export async function saveProjectVariable(id: string, name: string, input: { value: string; routes: string[]; real: boolean }): Promise<ProjectVariables> {
  return (await terminalRequest(variablesPath(id, name), { method: 'PUT', signal: within(undefined, VARIABLE_MS), body: JSON.stringify(input) })).json()
}
export async function removeProjectVariable(id: string, name: string): Promise<ProjectVariables> { return (await terminalRequest(variablesPath(id, name), { method: 'DELETE', signal: within(undefined, VARIABLE_MS) })).json() }
/** How long a delete that also removes the clone waits: the controller gives the machine 60 seconds. */
export const CLONE_REMOVE_MS = 75000
/** What the clone of a project reet cloned holds, as its machine sees it now (GET …/{id}/clone). `removable` comes with
 *  the `fingerprint` a delete must repeat; otherwise `sentence` says why the clone stays. 404 `not_cloned` for a project
 *  reet did not clone. The machine answers within 15 seconds. */
export type ProjectClone = { removable: boolean; worktrees: number; changed: number; stashes: number; unpushed: number; fingerprint?: string; sentence: string }
export async function projectClone(id: string, signal?: AbortSignal): Promise<ProjectClone> {
  return (await terminalRequest(`${folderProjectPath(id)}/clone`, { signal: within(signal, 20000) })).json()
}
/** The codes a delete that also removes the clone is refused with while the project stays. */
export const CLONE_REMOVE_CODES = ['clone_changed', 'clone_kept', 'clone_unconfirmed'] as const
/** Starts cloning a GitHub repository (`owner/name` or its github.com link) on a machine that reports `repoClone`, to be
 *  saved as a project when it is done (202). Read the clone with `cloneStatus`; asking again while it runs answers the
 *  same id. `name` "" names the project after the repository. */
export async function addFromGitHub(host: string, repo: string, name: string, signal?: AbortSignal, { temporary = false, vm = false, like = '', from, empty = false }: { temporary?: boolean; vm?: boolean; like?: string; from?: 'github' | 'folder'; empty?: boolean } = {}): Promise<{ cloneId: string; dir: string }> {
  // `vm`: the machine makes a new VM and the clone lands there; the project's machine is then the VM. `like`: the saved
  // project the VM's clone stands in for. The controller takes the machine and the repository from that project, and
  // gives the VM's project its base branch and settings. `empty`: a VM with no code at all, for a plain terminal.
  const body = { host, repo, name, ...(temporary ? { temporary } : {}), ...(vm ? { vm } : {}), ...(like ? { like } : {}), ...(from ? { from } : {}), ...(empty ? { empty } : {}) }
  return (await terminalRequest('/api/v2/folder-projects/from-github', { method: 'POST', signal: within(signal), body: JSON.stringify(body) })).json()
}
/** Keeps a temporary project: it becomes an ordinary project, which reet never removes. */
export async function keepFolderProject(id: string, signal?: AbortSignal): Promise<FolderProject> {
  return withVersion(await terminalRequest(`${folderProjectPath(id)}/keep`, { method: 'POST', signal: within(signal), body: '{}' }))
}
/** One repository a machine's GitHub sign-in reaches: `owner/name`, and when it was last pushed to (Unix seconds, 0 when
 *  GitHub gave none). */
export type GitHubRepo = { name: string; private: boolean; pushedAt: number }
/** The repositories a machine can clone with its own gh sign-in (its own, its organizations' and those shared with it),
 *  most recently pushed first, at most 200; `more` when GitHub had more. Refused 409 `repo_list_unsupported` by an
 *  older reet there, 409 `not_signed_in` without a sign-in, each with a sentence to show. */
export async function githubRepos(host: string, signal?: AbortSignal): Promise<{ repos: GitHubRepo[]; more: boolean }> {
  return (await terminalRequest(`/api/v2/folder-projects/github-repos?host=${encodeURIComponent(host)}`, { signal: within(signal, 45_000) })).json()
}
/** A clone's state: cloning, done with the saved project, or failed with the controller's sentence; 404 `clone_not_found`
 *  once the controller no longer knows it. */
export async function cloneStatus(id: string, signal?: AbortSignal): Promise<CloneStatus> {
  return (await terminalRequest(`/api/v2/folder-projects/clones/${encodeURIComponent(id)}`, { signal: within(signal) })).json()
}
/** Every project once, each with the version read; answers the list in its new order with the new versions.
 *  `groupIds`, when given, also settles each project's group ("" for ungrouped). */
export async function reorderFolderProjects(ids: string[], versions: number[], groupIds?: string[], signal?: AbortSignal): Promise<FolderProject[]> {
  if (ids.length !== versions.length || (groupIds && groupIds.length !== ids.length)) throw new Error('Every project needs the version that was read.')
  const body = groupIds ? { ids, versions, groupIds } : { ids, versions }
  return (await (await terminalRequest('/api/v2/folder-projects/reorder', { method: 'POST', signal: within(signal), body: JSON.stringify(body) })).json()).projects
}

// Project groups: named, coloured collections that arrange the rail. A project
// belongs to at most one group; removing a group leaves its projects ungrouped.
export type ProjectGroup = { id: string; name: string; colour: string; position: number; createdAt: number; updatedAt: number; version: number }
export type ProjectGroupInput = Partial<Pick<ProjectGroup, 'name' | 'colour'>>
export type ProjectGroupList = { groups: ProjectGroup[] }
export const PROJECT_GROUP_ERROR_CODES = ['group_not_found', 'group_changed', 'group_name_taken', 'group_limit', 'invalid_group', 'invalid_name', 'invalid_colour'] as const
export type ProjectGroupErrorCode = typeof PROJECT_GROUP_ERROR_CODES[number]
export const projectGroupPath = (id: string): string => `/api/v2/project-groups/${encodeURIComponent(id)}`
export async function listProjectGroups(signal?: AbortSignal): Promise<ProjectGroup[]> { return (await (await terminalRequest('/api/v2/project-groups', { signal: within(signal) })).json()).groups }
async function withGroupVersion(response: Response): Promise<ProjectGroup> {
  const group: ProjectGroup = await response.json()
  const tag = /^"(\d+)"$/.exec(response.headers.get('ETag') ?? '')
  if (tag) group.version = Number(tag[1])
  return group
}
export async function createProjectGroup(input: ProjectGroupInput, signal?: AbortSignal): Promise<ProjectGroup> {
  return withGroupVersion(await terminalRequest('/api/v2/project-groups', { method: 'POST', signal: within(signal), body: JSON.stringify(input) }))
}
export async function updateProjectGroup(id: string, input: ProjectGroupInput, version: number, signal?: AbortSignal): Promise<ProjectGroup> {
  const headers = versionHeader(version)
  return withGroupVersion(await terminalRequest(projectGroupPath(id), { method: 'PATCH', signal: within(signal), body: JSON.stringify(input), headers }))
}
export async function deleteProjectGroup(id: string, version: number, signal?: AbortSignal): Promise<ProjectGroup[]> {
  const headers = versionHeader(version)
  return (await (await terminalRequest(projectGroupPath(id), { method: 'DELETE', signal: within(signal), headers })).json()).groups
}
export async function reorderProjectGroups(ids: string[], versions: number[], signal?: AbortSignal): Promise<ProjectGroup[]> {
  if (ids.length !== versions.length) throw new Error('Every group needs the version that was read.')
  return (await (await terminalRequest('/api/v2/project-groups/reorder', { method: 'POST', signal: within(signal), body: JSON.stringify({ ids, versions }) })).json()).groups
}
/** Moves one project into a group, or out of every group when groupId is "". */
export async function setFolderProjectGroup(id: string, groupId: string, signal?: AbortSignal): Promise<void> {
  await terminalRequest(`${folderProjectPath(id)}/group`, { method: 'POST', signal: within(signal), body: JSON.stringify({ groupId }) })
}

/** Only the parameters that are set, each once; `hidden` only when true. */
export function browseURL(agentId: string, query: BrowseQuery): string {
  const params = new URLSearchParams()
  for (const key of ['path', 'after', 'filter'] as const) if (query[key]) params.set(key, query[key] as string)
  if (query.hidden) params.set('hidden', 'true')
  params.set('session', query.session)
  return `/api/v2/machines/${encodeURIComponent(agentId)}/browse?${params}`
}
export function branchesURL(agentId: string, dir: string, filter?: string): string {
  const params = new URLSearchParams({ dir })
  if (filter) params.set('filter', filter)
  return `/api/v2/machines/${encodeURIComponent(agentId)}/branches?${params}`
}
export async function browseFolder(agentId: string, query: BrowseQuery, signal?: AbortSignal): Promise<BrowseResult> { return (await terminalRequest(browseURL(agentId, query), { signal: within(signal) })).json() }
export async function listBranches(agentId: string, dir: string, filter?: string, signal?: AbortSignal): Promise<BranchesResult> { return (await terminalRequest(branchesURL(agentId, dir, filter), { signal: within(signal) })).json() }

// Branch pruning (GET/POST /api/v2/machines/{agentId}/branches/prune): a plan of the local branches whose work is already in
// the base, then a prune of exactly the ones the person agreed to. A branch that moved since the plan is skipped, not forced.
export type BranchPruneBranch = { name: string; oid: string; skip: '' | BranchPruneSkip }
export type BranchPruneSkip = 'not_merged' | 'unpushed' | 'checked_out' | 'current' | 'default' | 'base' | 'moved' | 'git_failed'
export type BranchPrunePlan = { current: string; default: string; base: string; branches: BranchPruneBranch[]; more: boolean }
export type BranchPruneTarget = { name: string; oid: string }
export type BranchPruneResult = { deleted: string[]; skipped: { name: string; skip: BranchPruneSkip }[] }
export function branchPruneURL(agentId: string, dir: string, base?: string): string {
  const params = new URLSearchParams({ dir })
  if (base) params.set('base', base)
  return `/api/v2/machines/${encodeURIComponent(agentId)}/branches/prune?${params}`
}
/** Reads the plan; `base` empty asks the machine to use the repository's default branch. */
export async function branchPrunePlan(agentId: string, dir: string, base?: string, signal?: AbortSignal): Promise<BranchPrunePlan> {
  return (await terminalRequest(branchPruneURL(agentId, dir, base), { signal: within(signal) })).json()
}
/** Deletes the branches in `branches`, each only if it still points at the tip named and is still safe. */
export async function pruneBranches(agentId: string, dir: string, base: string, branches: BranchPruneTarget[], signal?: AbortSignal): Promise<BranchPruneResult> {
  return (await terminalRequest(`/api/v2/machines/${encodeURIComponent(agentId)}/branches/prune`, { method: 'POST', signal: within(signal), body: JSON.stringify({ dir, base, branches }) })).json()
}
// Where an isolated session would start (GET /api/v2/machines/{agentId}/base-check): one read-only question, asked
// before anything is started. The machine fetches the base from GitHub and says how its own branch stood against it;
// nothing is made and nothing is kept. Every refusal (an older machine, a busy or rate-limited machine, no answer at
// all) is the caller's to ignore: a start is never held up for it, so the request gives up after 10 seconds.
export const BASE_CHECK_TIMEOUT_MS = 10000
export function baseCheckURL(agentId: string, dir: string, base?: string): string {
  const params = new URLSearchParams({ dir })
  if (base) params.set('base', base)
  return `/api/v2/machines/${encodeURIComponent(agentId)}/base-check?${params}`
}
/** Reads the base check; `base` empty asks about the project's own saved base. Throws on any refusal, and on the
 *  deadline, which is `BASE_CHECK_TIMEOUT_MS` unless `timeoutMs` shortens it (only a test does). */
export async function checkBase(agentId: string, dir: string, base?: string, signal?: AbortSignal, timeoutMs = BASE_CHECK_TIMEOUT_MS): Promise<BaseState> {
  const deadline = AbortSignal.timeout(timeoutMs)
  return (await terminalRequest(baseCheckURL(agentId, dir, base), { signal: signal ? AbortSignal.any([signal, deadline]) : deadline })).json()
}
// Two surfaces can ask the same question while the other's answer is still on its way: the latest-code control's
// "Check GitHub", and Start as it begins. One read answers both while it is in flight; once it has answered, the next
// question is a fresh one, because the branch may have moved. The shared read carries its own deadline and is not tied
// to a caller that may unmount.
const baseReads = new Map<string, Promise<BaseState>>()
export function checkBaseShared(agentId: string, dir: string, base?: string): Promise<BaseState> {
  const key = [agentId, dir, base ?? ''].join('\u0000')
  const existing = baseReads.get(key)
  if (existing) return existing
  const read = checkBase(agentId, dir, base).finally(() => { if (baseReads.get(key) === read) baseReads.delete(key) })
  baseReads.set(key, read)
  return read
}

export function chatURL(id: string): string { return `/api/v2/terminal/sessions/${encodeURIComponent(id)}/chat` }
// A chat action the person waits on gives up after this, so a stalled connection never leaves Send or Allow disabled.
// The server's own wait on the machine is shorter (chatCallTimeout), so a live answer always arrives first.
const CHAT_CALL_MS = 30000
export async function chatPrompt(id: string, text: string, images: string[] = []): Promise<void> { await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/chat/prompt`, { method: 'POST', signal: AbortSignal.timeout(CHAT_CALL_MS), body: JSON.stringify(images.length ? { text, images } : { text }) }) }
/** Reconnects a lost chat in place. `trust` confirms the person trusts the chat's folder (it has OpenCode plugins) and is
 *  sent only when it is exactly true, from the person's explicit Trust this folder and reconnect; otherwise the request
 *  is the earlier one, with no trust. */
export async function reattachChat(sessionId: string, opts: { trust?: boolean } = {}, signal?: AbortSignal): Promise<void> {
  await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(sessionId)}/reattach`, { method: 'POST', body: opts?.trust === true ? '{"trust":true}' : '{}', signal })
}
export async function chatCancel(id: string): Promise<void> { await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/chat/cancel`, { method: 'POST', signal: AbortSignal.timeout(CHAT_CALL_MS), body: '{}' }) }
/** The whole command an approval asks to run, where the session list holds only its start. */
export async function chatApproval(id: string, permissionId: string, signal?: AbortSignal): Promise<{ command: string; path?: string; diff?: string; truncated: boolean }> {
 return (await terminalRequest(`${chatURL(id)}/permissions/${encodeURIComponent(permissionId)}`, { signal })).json()
}
export async function chatAnswer(id: string, permissionId: string, allow: boolean, forSession = false): Promise<void> { await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/chat/permissions/${encodeURIComponent(permissionId)}`, { method: 'POST', signal: AbortSignal.timeout(CHAT_CALL_MS), body: JSON.stringify(forSession ? { allow, forSession: true } : { allow }) }) }
/** accept sends answers; decline skips the question and lets the agent continue; cancel stops the agent's tool call. */
export type QuestionAction = 'accept' | 'decline' | 'cancel'
export async function chatQuestionAnswer(id: string, questionId: string, action: QuestionAction, answers?: Record<string, string | string[]>): Promise<void> {
  await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/chat/questions/${encodeURIComponent(questionId)}`, { method: 'POST', signal: AbortSignal.timeout(CHAT_CALL_MS), body: JSON.stringify(action === 'accept' ? { action, answers: answers ?? {} } : { action }) })
}
export type ApprovalMode = 'ask' | 'yolo'
export async function setApprovalMode(id: string, mode: ApprovalMode): Promise<void> { await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/chat/approval-mode`, { method: 'POST', body: JSON.stringify({ mode }) }) }

/** Switch a running OpenCode session between Gaffer ('chat') and the OpenCode TUI ('terminal'); 204 when done, or
 *  when it is already in that mode. The machine stops one process and starts the other, which can take a few minutes, so
 *  no client deadline is set. `trust` answers an `acp_trust_required` refusal (the folder has OpenCode plugins). */
export async function setSessionMode(id: string, mode: 'terminal' | 'chat', trust = false): Promise<void> { await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/mode`, { method: 'POST', body: JSON.stringify({ mode, trust }) }) }

/** Moves a live chat to one of the modes its agent offers; resolves only once the machine has confirmed the mode with the agent. */
export async function setAgentMode(id: string, mode: string): Promise<string> { return (await (await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/chat/agent-mode`, { method: 'POST', signal: AbortSignal.timeout(CHAT_CALL_MS), body: JSON.stringify({ mode }) })).json()).mode }
export async function chatModel(id: string, model: string): Promise<void> { await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/chat/model`, { method: 'POST', signal: AbortSignal.timeout(CHAT_CALL_MS), body: JSON.stringify({ model }) }) }

/** Local adapter evidence; available still checks --version and identity at launch. */
export type StructuredAgentOption = { id: string; category: 'thought_level' | 'model_config' | 'collaboration_mode'; values: string[] }
export type StructuredAgent = { tool: string; adapter: string; state: 'available' | 'missing' | 'unverified' | 'incompatible'; version?: string; minimumVersion?: string; history?: boolean; images?: boolean; model?: boolean; approval?: boolean; questions?: boolean; modes?: string[]; options?: StructuredAgentOption[]; reattach?: boolean }

/** The adapter each reviewed chat tool must report; a descriptor for any other adapter never makes a tool chat-capable. */
const CHAT_ADAPTERS: Record<string, string> = { opencode: 'opencode', claude: 'claude-agent-acp', codex: 'codex-acp', cline: 'cline', antigravity: 'agy' }
export function isChatTool(tool: string | undefined): boolean { return !!tool && tool in CHAT_ADAPTERS }
/** The product name shown for a chat tool, and for an agent's plan (Copilot has a plan but no chat). */
const TOOL_NAMES: Record<string, string> = { claude: 'Claude Code', codex: 'Codex', opencode: 'OpenCode', pi: 'Pi', cursor: 'Cursor Agent', cline: 'Cline', antigravity: 'Google Antigravity (AGY)', copilot: 'GitHub Copilot', ollama: 'Ollama Cloud' }
export function chatToolName(tool: string | undefined): string { return tool ? TOOL_NAMES[tool] ?? tool : 'The agent' }

export function chatNeedsTrust(tool: string | undefined): boolean { return tool === 'opencode' || tool === 'antigravity' }
export function chatTrustText(tool: string | undefined): string {
 return tool === 'antigravity' ? 'I trust this folder; AGY workspace hooks and customizations may run.' : 'I trust this folder; OpenCode plugins in .opencode may run.'
}

/** Explicit descriptors override legacy booleans; only reviewed tools may start. */
export function structuredAgent(caps: Capabilities | undefined, tool: string | undefined): StructuredAgent | null {
 if (!caps?.acp || !tool || !isChatTool(tool)) return null
 if (caps.acpAgents !== undefined) {
  if (!Array.isArray(caps.acpAgents)) return null
  return caps.acpAgents.find(a => a.tool === tool && a.adapter === CHAT_ADAPTERS[tool] && a.state === 'available') ?? null
 }
 // A machine that sent no descriptors predates every adapter but OpenCode.
 if (tool !== 'opencode') return null
 return { tool, adapter: 'opencode', state: 'available', history: caps.acpHistory === true, images: caps.acpImages === true, model: caps.acpModel === true, approval: caps.acpApproval === true }
}

const INSPECT_BUSY_TRIES = 3
const INSPECT_BUSY_WAIT_MS = 250
function waitForInspectRetry(signal?: AbortSignal): Promise<void> {
  return new Promise(resolve => {
    if (signal?.aborted) { resolve(); return }
    const timer = setTimeout(done, INSPECT_BUSY_WAIT_MS)
    function done() { clearTimeout(timer); signal?.removeEventListener('abort', done); resolve() }
    signal?.addEventListener('abort', done, { once: true })
  })
}
/** A busy answer means another read holds the machine's inspect slot; ask again a couple of times before showing it. */
export async function inspectSession(id: string, view: InsightView = 'status', path = '', signal?: AbortSignal): Promise<SessionInsight> {
  const params = new URLSearchParams({ view }); if (path) params.set('path', path)
  const url = `/api/v2/terminal/sessions/${encodeURIComponent(id)}/inspect?${params}`
  for (let attempt = 1; ; attempt++) {
    const answer = await (await terminalRequest(url, { signal })).json() as SessionInsight
    if (answer?.reason !== 'busy' || attempt >= INSPECT_BUSY_TRIES || signal?.aborted) return answer
    await waitForInspectRetry(signal)
    if (signal?.aborted) return answer
  }
}

/** Runtime selectors and delivery capabilities reported by this exact session. */
export type ChatSetting = { id: string; category: 'model' | 'thought_level' | 'provider'; current: string; values: string[] }
export type ChatControls = { configuring: boolean; working: boolean; waiting: boolean; compacting: boolean; steering: boolean; model: string; options: ChatSetting[] }
export type ChatControlAnswer = { controls: ChatControls; error?: string }
export async function chatControls(id: string, signal?: AbortSignal): Promise<ChatControlAnswer> {
 return (await terminalRequest(`${chatURL(id)}/controls`, { signal: within(signal) })).json()
}
/** What this chat's agent has reported using, from the controller's own record: no machine is asked. */
export async function chatUsage(id: string, signal?: AbortSignal): Promise<ChatUsage> {
 return (await terminalRequest(`${chatURL(id)}/usage`, { signal })).json()
}
/** The agent's slash commands for Chat. `unsupported` is the server's sentence when the machine is too old to report them. */
export async function chatCommands(id: string, signal?: AbortSignal): Promise<{ commands: ChatCommand[]; unsupported: string }> {
 const body = await (await terminalRequest(`${chatURL(id)}/commands`, { signal })).json()
 const text = (v: unknown) => typeof v === 'string' ? v : ''
 // The agent's description and hint: one line, no control characters. A bidi override is left to the row's CSS isolation.
 const line = (v: unknown) => text(v).replace(/[\r\n\t]+/g, ' ').replace(/[\u0000-\u001F\u007F-\u009F]/g, '').trim()
 const commands = (Array.isArray(body?.commands) ? body.commands : []).filter((c: unknown) => c && typeof c === 'object').map((c: Record<string, unknown>) => ({ name: text(c.name), description: line(c.description), hint: line(c.hint) }))
 return { commands, unsupported: body?.code ? text(body.error) || 'Update reet on this machine to see the agent\'s commands.' : '' }
}
export async function chatSetting(id: string, configId: string, value: string): Promise<ChatControlAnswer> {
 return (await terminalRequest(`${chatURL(id)}/controls`, { method: 'POST', signal: AbortSignal.timeout(CHAT_CALL_MS), body: JSON.stringify({ action: 'set', configId, value }) })).json()
}
export type ServerQueuedMessage = { origin?:string;id: string; text: string; images: string[]; state: 'queued' | 'sending' | 'uncertain' | 'failed'; intent: string; note: string; revision: number }
export async function chatQueue(id: string, signal?: AbortSignal): Promise<ServerQueuedMessage[]> {
 return (await (await terminalRequest(`${chatURL(id)}/queue`, { signal: within(signal) })).json()).queue
}
export async function chatEnqueue(id: string, requestId: string, text: string, images: string[]): Promise<void> {
 await terminalRequest(`${chatURL(id)}/queue`, { method: 'POST', signal: AbortSignal.timeout(CHAT_CALL_MS), body: JSON.stringify({ id: requestId, text, images }) })
}
export async function chatQueueChange(id: string, item: ServerQueuedMessage, action: string, text = '', acknowledge = false): Promise<ServerQueuedMessage[]> {
 return (await (await terminalRequest(`${chatURL(id)}/queue`, { method: 'PATCH', signal: AbortSignal.timeout(CHAT_CALL_MS), body: JSON.stringify({ id: item.id, revision: item.revision, action, text, acknowledge }) })).json()).queue
}

export async function chatPreview(session: string, id: string, signal?: AbortSignal): Promise<Blob> {
 const response = await terminalRequest(`${chatURL(session)}/previews/${encodeURIComponent(id)}`, { signal })
 const blob = await response.blob()
 if (!['image/png', 'image/jpeg', 'image/gif', 'image/webp'].includes(blob.type) || blob.size > 5 * 1024 * 1024 || !blob.size) throw new Error('This image preview could not be verified.')
 return blob
}

// Machine maintenance (Account → Maintenance). A scan reads finished sessions' worktrees; a clean removes the ones picked
// from a scan, and only when the machine still finds nothing unsaved in them. The microVMs are listed from what the
// controller knows, and destroyed as on Machines.
export type SweepStatus = 'safe' | 'review' | 'blocked' | 'unreachable' | 'gone'
export type SweepItem = {
  sessionId: string; agentId: string; host: string; title: string; project: string; repo: string; run: string
  path: string; branch: string; endedAt: number; status: SweepStatus; changed: number; unpushed: number; reason?: string; removed?: boolean
}
export type MaintenanceTask = { enabled: boolean; intervalHours: number; minAgeDays: number; changedBy?: string }
export type MaintenanceRun = { at: number; removed: number; review: number; unreachable: number; failed: number; /** Found by the first run, and left for the next. */ due?: number }
export type MaintenanceState = { worktrees: MaintenanceTask; lastRun: MaintenanceRun | null; vms: MaintenanceTask; vmsLastRun: MaintenanceRun | null }
/** A microVM that exists. `usedBy` is what uses it now, and `because` why it is still there when nothing does; `automatic` ones are the scheduled clean-up's to destroy in time. */
export type MaintenanceVM = { id: string; name: string; host: string; hostId: string; state: 'running' | 'off' | 'away'; project: string; usedBy: string; because: string; lastUsed: number; diskBytes: number; automatic: boolean }
export async function maintenanceState(signal?: AbortSignal): Promise<MaintenanceState> {
  return (await terminalRequest('/api/v2/maintenance', { signal: within(signal) })).json()
}
export async function maintenanceVMs(signal?: AbortSignal): Promise<MaintenanceVM[]> {
  return (await (await terminalRequest('/api/v2/maintenance/vms', { signal: within(signal) })).json()).items
}
/** Destroys a microVM only while nothing uses it: one that came into use is refused with a 409 that says so. No limit of its own, as a copied folder's work is brought back first. */
export async function destroyUnusedVM(id: string): Promise<void> {
  await terminalRequest('/api/v2/sync/agents', { method: 'PATCH', body: JSON.stringify({ id, action: 'destroy', unused: true }) })
}
export async function setMaintenance(task: 'worktrees' | 'vms', change: Partial<Pick<MaintenanceTask, 'enabled' | 'intervalHours' | 'minAgeDays'>>, signal?: AbortSignal): Promise<MaintenanceState> {
  return (await terminalRequest(`/api/v2/maintenance/${task}`, { method: 'PUT', signal: within(signal), body: JSON.stringify(change) })).json()
}
export async function scanWorktrees(minAgeDays: number, signal?: AbortSignal): Promise<{ items: SweepItem[]; more: boolean; minAgeDays: number }> {
  return (await terminalRequest('/api/v2/maintenance/worktrees/scan', { method: 'POST', signal, body: JSON.stringify({ minAgeDays }) })).json()
}
export async function cleanWorktrees(items: Pick<SweepItem, 'agentId' | 'project' | 'repo' | 'run'>[], signal?: AbortSignal): Promise<{ items: SweepItem[] }> {
  return (await terminalRequest('/api/v2/maintenance/worktrees/clean', { method: 'POST', signal, body: JSON.stringify({ items: items.map(({ agentId, project, repo, run }) => ({ agentId, project, repo, run })) }) })).json()
}

/** The whole opening prompt of a session; the list carries only its first 300 characters. An empty string means the server kept none. */
export async function sessionPrompt(id: string, signal?: AbortSignal): Promise<string> {
  const body: { prompt?: unknown } = await (await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/prompt`, { signal })).json()
  return typeof body.prompt === 'string' ? body.prompt : ''
}

/** What a session was given of its project's variables at its start. Null: nothing is on record, which is not that it had none. */
export async function sessionVariables(id: string, signal?: AbortSignal): Promise<StartVariables | null> {
  return (await (await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(id)}/variables`, { signal: withTimeout(signal) })).json()).variables ?? null
}

export type NativeViewInfo = { available: boolean; reason?: string }
export async function nativeTerminalView(session: string, signal?: AbortSignal): Promise<NativeViewInfo> {
 return await (await terminalRequest(`/api/v2/terminal/sessions/${encodeURIComponent(session)}/native-view`, { signal })).json()
}

export type DiskCleanupResult = {
  goCaches?: { kind: 'build' | 'modules'; path?: string; state: 'measured' | 'partial' | 'missing' | 'unavailable' | 'disabled'; bytes?: number }[]
  state: 'preview' | 'applied' | 'partial' | 'expired' | 'changed' | 'busy' | 'denied' | 'unavailable' | 'unsupported'
  token?: string; candidates?: { name: string; bytes: number; modifiedAt: number }[]
  retainedBytes?: number; more?: boolean; removed?: number; removedBytes?: number; freeBefore?: number; freeAfter?: number
}
export async function reviewDiskCleanup(agentId: string, signal?: AbortSignal): Promise<DiskCleanupResult> {
  return (await terminalRequest(`/api/v2/machines/${encodeURIComponent(agentId)}/disk-cleanup`, { signal, cache: 'no-store' })).json()
}
export async function applyDiskCleanup(agentId: string, token: string): Promise<DiskCleanupResult> {
  return (await terminalRequest(`/api/v2/machines/${encodeURIComponent(agentId)}/disk-cleanup`, { method: 'POST', body: JSON.stringify({token}) })).json()
}

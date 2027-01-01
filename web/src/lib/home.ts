import type { FolderProject, MachineHealth, TerminalMachine, TerminalSession, SessionState, VMHost } from './terminal/api'
import type { GafferGoalOverview, SyncState } from './api'
import { ATTENTION_WINDOW_MS, attentionRuleOf, hasPending, isApproval, isBlocked } from './attention'
import { agoLabel } from './time'

// Pure logic for Home on today's data: the fleet strip's cards, the In flight groups and the Needs you list.
// No DOM, no fetch. Every figure is labelled with what it measures and comes from a record that exists today:
// the CPU reading from the health report, the session's own state or exit code, a finished sync check.
// Nothing here describes a step or a progress bar. The only worktree figure is the worktrees live sessions are working in
// now, labelled "in use": the listing has no record of which worktrees were removed, so it cannot count the rest.

export type Tone = 'good' | 'warn' | 'bad' | 'muted'
export type FleetCard = {
  /** 'paused' is a connected machine whose sync agent is paused: the word Control gives it (fleet.ts), never "online". */
  agentId: string; name: string; os: string; osVersion?: string; status: 'online' | 'paused' | 'offline' | 'reconnecting'
  /** Running and starting sessions of any kind on that machine: the listing cannot say which ones run an agent. A session
   *  whose end was asked for is not running; it is counted in sessionsEnding. */
  sessionsRunning: number
  /** Sessions on that machine whose end was asked for and is not yet confirmed. */
  sessionsEnding: number
  cpu: { label: 'CPU'; percent: number | null; text: string }
  /** Memory in use and space left on the home filesystem, from the same fresh report as the CPU; "No reading" when stale. */
  memory: { label: 'Memory'; percent: number | null; text: string }
  disk: { label: 'Disk'; percent: number | null; availableBytes: number | null }
  /** What the machine says of hosting microVMs, for how many places are taken; absent when it cannot host any. */
  vmHost?: VMHost
  /** The distinct worktrees that live sessions on that machine are working in now ("in use"). The listing has no removal
   *  record, so a finished session's worktree is not counted: it may have been removed. */
  worktrees: number
  skills: { text: string; tone: 'good' | 'warn' | 'muted' }
  /** What the machine is known to have installed. null means no scan has reported it, not that there is none. */
  installed: InstalledTools
}
export type InstalledTools = {
  /** The agents the machine can start or that reported a skill scope, or null when nothing has reported. */
  agents: string[] | null
  /** The distinct skills installed across the machine's agent scopes, or null when no scan has reported. */
  skills: number | null
  /** MCP servers are not in the machine's sync report yet; null says so rather than claiming there are none. */
  mcp: number | null
}
export type SessionOwner = { id: string; name: string }
/** What the listing carries: the worktree fields only for a session started in its own worktree, and the folder project
 *  it was started in (`projectId`, null for one started outside a project). */
export type HomeSession = TerminalSession
export type GroupBy = 'project' | 'machine' | 'state' | 'attention'
/** Every grouping, in the order the choice offers them. */
export const GROUP_CHOICES: { value: GroupBy; label: string }[] = [{ value: 'attention', label: 'Priority' }, { value: 'project', label: 'Project' }, { value: 'machine', label: 'Machine' }, { value: 'state', label: 'State' }]
export type Group = { key: string; label: string; count: number; sessions: HomeSession[] }
export type NeedKind = 'waiting' | 'failed' | 'review' | 'finished' | 'stopped'
/** Why a card needs the person: what the session holds open for them, or how it ended. */
export type NeedReason = 'approval' | 'question' | 'failed' | 'finished' | 'review' | 'gaffer'
export type NeedCard = {
  kind: NeedKind
  reasons: NeedReason[]
  label: string
  tone: Tone
  sessionId: string
  /** It is a session that has not started (whatWaits.ts): `sessionId` names no session, so nothing is marked seen. */
  start?: boolean
  agentId: string
  title: string
  where: string
  href: string
  at: number
  age: string
  markSeen: boolean
  worktreeTarget: { agentId: string; project: string; repo: string; run: string } | null
  /** A paused start can have a deadline even though it has no chat question. */
  answerUntil?: number
  /** The earliest unanswered tool approval of a waiting Gaffer chat: answered from the card without opening it. */
  approval?: { permissionId: string; title: string; command: string; path: string; truncated: boolean; queued: number; closesAt?: number }
  /** The earliest unanswered typed question: shown as a preview, answered in the chat where its whole card is. */
  question?: { questionId: string; message: string; truncated: boolean; queued: number; closesAt?: number }
  /** The dialog a terminal agent waits on: answered from the card with its own options. */
  terminal?: NonNullable<TerminalSession['terminalQuestion']>
  /** The session's agent, named in that dialog's heading. */
  tool?: string
}

const MINUTE = 60_000, HOUR = 60 * MINUTE, DAY = 24 * HOUR
const LIVE: ReadonlySet<SessionState> = new Set(['creating', 'running', 'end_requested'])
/** A finished session stays in In flight this long after its last state change, then only Sessions lists it. */
export const FINISHED_KEPT_MS = ATTENTION_WINDOW_MS

const live = (s: Pick<TerminalSession, 'state'>): boolean => LIVE.has(s.state)
// reet stopped waiting for work this chat's turn left running (sessionStatus.ts has the same test for components).
const stoppedWaitingChat = (s: Pick<TerminalSession, 'attention' | 'attentionSource' | 'chatStatus'>): boolean =>
  (s.attention === 'finished' || s.attention === 'quiet') && s.attentionSource === 'chat' && s.chatStatus === 'unwatched'

const reading = (percent: number | null, text: string) => percent == null ? { percent: null, text: 'No reading' } : { percent, text }

function memoryOf(m: MachineHealth): FleetCard['memory'] {
  const memory = freshReport(m)?.memory
  const total = memory?.totalBytes?.value, available = memory?.availableBytes?.value
  if (typeof total !== 'number' || typeof available !== 'number' || !(total > 0) || available < 0 || available > total) return { label: 'Memory', ...reading(null, 'No reading') }
  const used = (total - available) / total * 100
  return { label: 'Memory', ...reading(used, `${Math.round(used)}%`) }
}

function diskOf(m: MachineHealth): FleetCard['disk'] {
  const disk = freshReport(m)?.disk
  const total = disk?.totalBytes?.value, available = disk?.availableBytes?.value
  if (typeof available !== 'number') return { label: 'Disk', percent: null, availableBytes: null }
  const used = typeof total === 'number' && total > 0 && available >= 0 && available <= total ? (total - available) / total * 100 : null
  return { label: 'Disk', percent: used, availableBytes: available }
}

/** Whether the machine is reporting now, so its figures are current rather than last known. */
export const reporting = (card: Pick<FleetCard, 'status'>): boolean => card.status === 'online' || card.status === 'paused'

function statusOf(m: MachineHealth, paused: boolean): FleetCard['status'] {
  // A paused agent still reporting is paused, as Control says; one that stopped reporting is offline, the more pressing fact.
  if (m.state === 'connected') return paused ? 'paused' : 'online'
  // The controller has a connection record that is neither connected nor given up on: it is between attempts.
  if (m.state === 'unknown' && m.connection && !m.connection.connected) return 'reconnecting'
  return 'offline'
}

/** A machine with no health record of its own, as a reet microVM never has: what the list of machines says. Nothing when it
 *  is not ready for a reason other than being away. */
export function unreportedStatus(m: Pick<TerminalMachine, 'ready' | 'locked' | 'serverEnabled' | 'capabilities'> | undefined): FleetCard['status'] | undefined {
  if (!m || m.ready) return m && 'online'
  return m.locked || m.serverEnabled === false || m.capabilities?.terminalEnabled === false || m.capabilities?.readiness?.endsWith('_unavailable') ? undefined : 'offline'
}

// One fresh report feeds all three: a stale one would draw load the machine may no longer have.
function freshReport(m: MachineHealth) { const c = m.connection; return c?.reportFresh ? c.report : undefined }

function cpuOf(m: MachineHealth): FleetCard['cpu'] {
  const c = m.connection
  // Only a fresh report is a reading; an old one would show load the machine may no longer have.
  const value = c?.reportFresh ? c.report?.cpuPercent?.value : null
  if (typeof value !== 'number' || !Number.isFinite(value)) return { label: 'CPU', percent: null, text: 'No reading' }
  return { label: 'CPU', percent: value, text: `${Math.round(value)}%` }
}

function skillsOf(agentId: string, sync: SyncState, now: number): FleetCard['skills'] {
  const report = sync.skillReports?.machines.find(m => m.agentId === agentId)
  if (!report) return { text: 'Not checked', tone: 'muted' }
  if (report.state === 'ok') return { text: `skills in sync · connector seen ${agoLabel(report.lastSeen, now, true)}`, tone: 'good' }
  if (report.state === 'scan-only') return { text: 'Scan only', tone: 'muted' }
  if (report.state === 'backup-only') return { text: 'Backup only', tone: 'muted' }
  if (report.state === 'follow-core') return { text: 'Core set not configured', tone: 'muted' }
  const labels = {installing:'Installing skills',removing:'Removing skills',updating:'Updating skills',paused:'Skill sync paused',offline:'Skill sync offline',blocked:"Can't write skills",failed:'Skill sync failed','needs-update':'Update connector for skills','needs-newer-controller':'Update controller for skills'}
  return { text: labels[report.state] ?? 'Not checked', tone: 'warn' }
}

/** What one machine's last scan and terminal report say is installed. Nothing is inferred from another machine. */
export function machineInstalled(agentId: string, host: string, sync: SyncState, terminals: Pick<TerminalMachine, 'agentId' | 'host' | 'capabilities'>[] = [],
  capabilities?: { tools?: string[] }): InstalledTools {
  const wanted = host.toLowerCase()
  const groups = (sync.environments ?? []).filter(group => group.host.toLowerCase() === wanted)
  const reported = groups.map(group => group.agent).filter(Boolean)
  const tools = terminals.find(machine => machine.agentId === agentId)?.capabilities?.tools ?? capabilities?.tools
  // Shared agents and Codex are one installed agent under two names; count it once.
  const agents = tools !== undefined || reported.length
    ? [...new Set([...(tools ?? []), ...reported].map(id => id === 'agents' ? 'codex' : id))]
    : null
  const skills = (sync.machines ?? []).find(machine => machine.host.toLowerCase() === wanted)?.skillCount
    ?? (groups.length ? new Set(groups.flatMap(group => (group.skills ?? []).map(skill => skill.id))).size : null)
  return { agents, skills, mcp: null }
}

export function fleetCards(machines: MachineHealth[], sessions: TerminalSession[], sync: SyncState, now: number,
  terminals: Pick<TerminalMachine, 'agentId' | 'host' | 'capabilities'>[] = []): FleetCard[] {
  return machines.map(m => ({
    agentId: m.agentId,
    name: m.host,
    os: m.capabilities?.os ?? '',
    osVersion: m.capabilities?.osVersion ?? '',
    status: statusOf(m, (sync.agents ?? []).some(a => a.id === m.agentId && a.paused)),
    sessionsRunning: sessions.filter(s => s.agentId === m.agentId && (s.state === 'running' || s.state === 'creating')).length,
    sessionsEnding: sessions.filter(s => s.agentId === m.agentId && s.state === 'end_requested').length,
    cpu: cpuOf(m),
    memory: memoryOf(m),
    disk: diskOf(m),
    vmHost: m.capabilities?.vmHost,
    worktrees: inUse(sessions.filter(s => s.agentId === m.agentId)),
    skills: skillsOf(m.agentId, sync, now),
    installed: machineInstalled(m.agentId, m.host, sync, terminals, m.capabilities),
  }))
}

/** The distinct worktrees live sessions are working in. */
function inUse(sessions: TerminalSession[]): number {
  return new Set(sessions.filter(s => live(s) && s.worktreePath).map(s => `${s.agentId}\u0000${s.worktreePath}`)).size
}

/** "no worktrees in use", "1 worktree in use", "3 worktrees in use". */
export function worktreesInUse(n: number): string {
  return n === 0 ? 'no worktrees in use' : `${n} ${n === 1 ? 'worktree' : 'worktrees'} in use`
}

/** A session belongs to the folder project it was started in: its own projectId, when that project is still on the account. */
export function sessionOwners(sessions: TerminalSession[], projects: Pick<FolderProject, 'id' | 'name'>[]): Map<string, SessionOwner> {
  const byId = new Map(projects.map(p => [p.id, p]))
  const owners = new Map<string, SessionOwner>()
  for (const s of sessions) {
    const project = s.projectId ? byId.get(s.projectId) : undefined
    if (project) owners.set(s.id, { id: project.id, name: project.name })
  }
  return owners
}

const machineName = (agentId: string, machines: Pick<MachineHealth, 'agentId' | 'host'>[]): string => machines.find(m => m.agentId === agentId)?.host || agentId

const exitLabel = (code: number) => code === 0 ? 'Exited 0' : `Exited with an error · code ${code}`

export function stateWord(session: Pick<TerminalSession, 'state' | 'exitCode' | 'attention' | 'attentionSource' | 'chatStatus'>): { word: string; source: string; tone: Tone } {
  const fromState = "from the session's state"
  const fromActivity = session.attentionSource === 'chat' ? 'from the chat' : 'from terminal activity'
  switch (session.attention) {
    case 'waiting':
      return { word: 'Waiting for you', source: fromActivity, tone: 'warn' }
    case 'working':
      // The turn is over but work it started still runs: not finished, and nobody is called for it yet.
      if (session.attentionSource === 'chat' && session.chatStatus === 'background') return { word: 'Working in the background', source: 'from the chat', tone: 'good' }
      return { word: 'Working', source: fromActivity, tone: 'good' }
    case 'quiet':
      if (stoppedWaitingChat(session)) return { word: 'Stopped waiting', source: 'from the chat', tone: 'warn' }
      // A quiet chat is a finished turn in a session kept open for the next instruction, so every surface calls it
      // Finished; only an idle terminal, where the shell is still sitting there, reads Quiet.
      return session.attentionSource === 'chat'
        ? { word: 'Finished', source: 'from the chat', tone: 'muted' }
        : { word: 'Quiet', source: fromActivity, tone: 'muted' }
    case 'starting':
      return { word: 'Starting', source: session.attentionSource === 'chat' ? 'from the chat' : fromState, tone: 'muted' }
    case 'finished':
      if (stoppedWaitingChat(session)) return { word: 'Stopped waiting', source: 'from the chat', tone: 'warn' }
      if (session.attentionSource === 'chat') return { word: 'Finished', source: 'from the chat', tone: 'muted' }
      if (typeof session.exitCode === 'number') return { word: exitLabel(session.exitCode), source: 'from the exit code', tone: 'muted' }
      return { word: 'Finished', source: fromState, tone: 'muted' }
    case 'failed':
      if (session.state === 'lost') return { word: 'Connection lost', source: fromState, tone: 'warn' }
      if (typeof session.exitCode === 'number') return { word: exitLabel(session.exitCode), source: 'from the exit code', tone: 'bad' }
      return { word: 'Failed', source: session.attentionSource === 'chat' ? 'from the chat' : fromState, tone: 'bad' }
  }
  switch (session.state) {
    case 'creating': return { word: 'Starting', source: fromState, tone: 'muted' }
    case 'running': return { word: 'Running', source: fromState, tone: 'good' }
    case 'end_requested': return { word: 'Ending', source: fromState, tone: 'muted' }
    case 'ended': return { word: 'Ended', source: fromState, tone: 'muted' }
    case 'exited':
      if (typeof session.exitCode === 'number') return { word: exitLabel(session.exitCode), source: 'from the exit code', tone: session.exitCode === 0 ? 'muted' : 'bad' }
      return { word: 'Exited', source: fromState, tone: 'muted' }
    case 'lost': return { word: 'Connection lost', source: fromState, tone: 'warn' }
    default: return { word: String(session.state), source: fromState, tone: 'muted' }
  }
}

const STATE_ORDER = ['Running', 'Starting', 'Ending', 'Connection lost', 'Exited', 'Ended']
const stateGroup = (s: HomeSession): string => stateWord({ state: s.state, exitCode: null }).word

/** The triage order: what is waiting for the person, what went wrong, what is done, then what is still going. */
const ATTENTION_ORDER = ['Needs you', 'Stopped with a problem', 'Finished', 'Working', 'Starting', 'Quiet', 'Ending', 'Ended']
/**
 * Where a session sits in that order. A chat that has finished its turn and waits for the next message is Finished,
 * as the session colours have it; a terminal that has gone quiet is Quiet, since nothing says its work is done.
 */
export function attentionGroup(s: HomeSession): string {
  if (isBlocked(s)) return 'Needs you'
  const failedExit = s.state === 'exited' && typeof s.exitCode === 'number' && s.exitCode !== 0
  if (s.attention === 'failed' || s.state === 'lost' || failedExit) return 'Stopped with a problem'
  if (s.attention === 'finished' || (s.attention === 'quiet' && s.attentionSource === 'chat') || (s.state === 'exited' && s.exitCode === 0)) return 'Finished'
  if (s.state === 'creating' || s.attention === 'starting') return 'Starting'
  if (s.state === 'end_requested') return 'Ending'
  if (s.state !== 'running') return 'Ended'
  return s.attention === 'quiet' ? 'Quiet' : 'Working'
}

/**
 * In flight: live sessions, and finished ones for a day after their last state change. Grouped by project (the folder
 * project each session was started in, by name, then the rest under their machine), by machine (the person's machine
 * order), by state, or by attention (what needs the person first).
 */
export function inFlight(sessions: HomeSession[], owners: Map<string, SessionOwner>, machines: Pick<MachineHealth, 'agentId' | 'host'>[], groupBy: GroupBy, now: number): Group[] {
  return groupSessions(sessions.filter(s => live(s) || now - s.updatedAt <= FINISHED_KEPT_MS), owners, machines, groupBy)
}

/**
 * The grouping In flight and the Sessions page share: by project (the folder project each session was started in, by
 * name, then the rest under their machine with the key `machine:<agentId>`), by machine (the person's machine order) or by
 * state. Newest change first within a group.
 */
export function groupSessions(shown: HomeSession[], owners: Map<string, SessionOwner>, machines: Pick<MachineHealth, 'agentId' | 'host'>[], groupBy: GroupBy): Group[] {
  const groups = new Map<string, Group>()
  const add = (key: string, label: string, s: HomeSession) => {
    let g = groups.get(key)
    if (!g) groups.set(key, g = { key, label, count: 0, sessions: [] })
    g.sessions.push(s)
    g.count++
  }
  for (const s of shown) {
    const owner = owners.get(s.id)
    if (groupBy === 'project' && owner) add(`project:${owner.id}`, owner.name, s)
    else if (groupBy === 'project') add(`machine:${s.agentId}`, `No project · ${machineName(s.agentId, machines)}`, s)
    else if (groupBy === 'machine') add(`machine:${s.agentId}`, machineName(s.agentId, machines), s)
    else if (groupBy === 'attention') { const word = attentionGroup(s); add(`attention:${word}`, word, s) }
    else { const word = stateGroup(s); add(`state:${word}`, word, s) }
  }
  const machineRank = (key: string): number => {
    const i = machines.findIndex(m => `machine:${m.agentId}` === key)
    return i < 0 ? machines.length : i
  }
  const rank = (g: Group): [number, number, string] => {
    if (g.key.startsWith('project:')) return [0, 0, g.label.toLowerCase()]
    if (g.key.startsWith('machine:')) return [1, machineRank(g.key), g.label.toLowerCase()]
    const order = g.key.startsWith('attention:') ? ATTENTION_ORDER : STATE_ORDER
    const i = order.indexOf(g.label)
    return [2, i < 0 ? order.length : i, g.label.toLowerCase()]
  }
  const out = [...groups.values()]
  for (const g of out) g.sessions.sort((a, b) => b.updatedAt - a.updatedAt || a.id.localeCompare(b.id))
  return out.sort((a, b) => {
    const [x1, x2, x3] = rank(a), [y1, y2, y3] = rank(b)
    return x1 - y1 || x2 - y2 || x3.localeCompare(y3)
  })
}

/** `project · machine · branch`: the project only when the session was started in one, the branch (its worktree's)
 *  only when the listing carries one. */
export function rowSubtitle(session: HomeSession, owner: SessionOwner | undefined, machine: MachineHealth | undefined): string {
  return [owner?.name, machine?.host || session.agentId, session.worktreeBranch].filter(Boolean).join(' · ')
}

export function approvalOf(p: NonNullable<TerminalSession['pendingPermission']>): NonNullable<NeedCard['approval']> {
  return { permissionId: p.permissionId, title: p.title || 'A tool call', command: p.command ?? '', path: p.path ?? '', truncated: !!p.truncated, queued: p.queued ?? 0, ...(p.closesAt ? { closesAt: p.closesAt } : {}) }
}

function questionOf(q: NonNullable<TerminalSession['pendingQuestion']>): NonNullable<NeedCard['question']> {
  return { questionId: q.questionId, message: q.message || 'The agent asked a question', truncated: !!q.truncated, queued: q.queued ?? 0, ...(q.closesAt ? { closesAt: q.closesAt } : {}) }
}

/** How long a waiting approval or question has left, and what happens then. Whole minutes, never more than there are. */
export function closesWords(closesAt: number, now: number): string {
  const left = closesAt - now
  if (left <= 0) return 'The time to answer is up, so the agent stops.'
  const minutes = Math.floor(left / 60_000)
  return `Closes in ${minutes < 1 ? 'under a minute' : `${minutes} ${minutes === 1 ? 'minute' : 'minutes'}`}. If nobody answers, the agent stops.`
}

function needWorktreeTarget(s: Pick<TerminalSession, 'agentId' | 'worktreePath' | 'worktreeRepo' | 'worktreeBranch'>): NeedCard['worktreeTarget'] {
  if (!s.worktreePath || !s.worktreeRepo) return null
  const parts = s.worktreePath.split('/').filter(Boolean)
  if (parts.length < 5) return null
  const [run, repo, project, folder, dot] = parts.slice(-5).reverse()
  if (folder !== 'worktrees' || dot !== '.reet' || repo !== s.worktreeRepo || !run || !project) return null
  if (s.worktreeBranch && s.worktreeBranch !== `reet/${project}-${run}`) return null
  return { agentId: s.agentId, project, repo, run }
}

/**
 * Needs you cards: sessions waiting for the person (terminal bell or structured chat approval), sessions that exited
 * with an error or lost their connection, and sessions that finished since the person last saw them (titled "Ready to
 * review" when started in a worktree). Ordered newest first.
 */
export function needsYou(
  sessions: TerminalSession[],
  now: number,
  owners: ReadonlyMap<string, SessionOwner> = new Map(),
  machines: readonly Pick<MachineHealth, 'agentId' | 'host'>[] = [],
): NeedCard[] {
  const out: NeedCard[] = []
  for (const s of sessions) {
    const rule = attentionRuleOf(s, now)
    if (!rule) continue
    const owner = owners.get(s.id)
    const host = machineName(s.agentId, [...machines])
    const where = [owner?.name, host].filter(Boolean).join(' · ')
    const href = `/sessions?agent=${encodeURIComponent(s.agentId)}&session=${encodeURIComponent(s.id)}`
    if (rule === 'waiting') {
      const at = s.bellAt && s.bellAt > 0 ? s.bellAt : s.updatedAt
      // A question is answered in the chat, where its whole card is; an approval, when both wait, is answered first.
      const asking = !s.pendingPermission?.permissionId && !!s.pendingQuestion?.questionId
      out.push({
        kind: 'waiting',
        reasons: [...(s.pendingPermission?.permissionId ? ['approval' as const] : []), ...(s.pendingQuestion?.questionId ? ['question' as const] : []), ...(s.terminalQuestion?.fingerprint ? [isApproval(s.terminalQuestion) ? 'approval' as const : 'question' as const] : [])],
        label: asking ? 'Question for you' : 'Waiting for you',
        tone: 'warn',
        sessionId: s.id,
        agentId: s.agentId,
        title: s.title,
        where,
        href,
        at,
        age: shortAge(Math.max(0, now - at)),
        // A bell with nothing held open has nothing to answer, so a look clears it; an approval, a question or a dialog
        // stays until it is answered (the attention contract), so marking it seen would only bring it back.
        markSeen: !hasPending(s),
        worktreeTarget: null,
        ...(s.pendingPermission?.permissionId ? { approval: approvalOf(s.pendingPermission) } : {}),
        ...(s.pendingQuestion?.questionId ? { question: questionOf(s.pendingQuestion) } : {}),
        ...(s.terminalQuestion?.fingerprint ? { terminal: s.terminalQuestion, ...(s.tool ? { tool: s.tool } : {}) } : {}),
      })
      continue
    }
    if (rule === 'failed') {
      const at = s.updatedAt
      out.push({
        kind: 'failed',
        reasons: ['failed'],
        label: s.state === 'lost' ? 'Connection lost' : 'Exited with an error',
        tone: 'bad',
        sessionId: s.id,
        agentId: s.agentId,
        title: s.title,
        where,
        href,
        at,
        age: shortAge(Math.max(0, now - at)),
        markSeen: true,
        worktreeTarget: null,
      })
    } else {
      const at = s.updatedAt
      // Work reet stopped waiting for may still be running: not a finish to review.
      const stopped = stoppedWaitingChat(s)
      const review = !!s.worktreePath && !stopped
      out.push({
        // A stopped wait needs a look: it is listed with what waits, unlike a plain finish.
        kind: stopped ? 'stopped' : review ? 'review' : 'finished',
        reasons: [review ? 'review' : 'finished'],
        label: stopped ? 'Stopped waiting' : review ? 'Ready to review' : 'Finished',
        tone: stopped ? 'warn' : review ? 'good' : 'muted',
        sessionId: s.id,
        agentId: s.agentId,
        title: s.title,
        where,
        href,
        at,
        age: shortAge(Math.max(0, now - at)),
        markSeen: true,
        worktreeTarget: stopped ? null : needWorktreeTarget(s),
      })
    }
  }
  return out.sort((a, b) => b.at - a.at || a.sessionId.localeCompare(b.sessionId))
}

/** The sessions that need the person, as the bell and Home's Waiting for you count them: a session that only finished is
 *  not one (it keeps its Finished state). Pages that filter by "Needs you" use this. */
export function needingIds(cards: readonly Pick<NeedCard, 'kind' | 'sessionId'>[]): Set<string> {
  return new Set(cards.filter(card => card.kind !== 'finished').map(card => card.sessionId))
}

export function attentionCount(cards: NeedCard[]): number {
  return cards.length
}

/**
 * A Gaffer goal that needs review on a session which already has a card is a second reason on that card, not a second thing
 * to count. Every other goal that needs review is returned as `unfolded`. The cards passed in are not changed.
 */
export function foldGafferGoals(cards: NeedCard[], goals: readonly GafferGoalOverview[] | undefined): { cards: NeedCard[]; unfolded: number } {
  if (!goals) return { cards, unfolded: 0 }
  const carded = new Set(cards.map(c => c.sessionId))
  const folded = new Set<string>()
  let unfolded = 0
  for (const row of goals) {
    if (!row.attention) continue
    // A goal names its session in the overview, or only in the goal when the session was not read with it.
    const id = row.session?.id || row.goal.sessionId
    if (id && carded.has(id)) folded.add(id)
    else unfolded++
  }
  if (!folded.size) return { cards, unfolded }
  return { cards: cards.map(c => folded.has(c.sessionId) && !c.reasons.includes('gaffer') ? { ...c, reasons: [...c.reasons, 'gaffer'] } : c), unfolded }
}

/**
 * Announces transitions into "Waiting for you" at most once per session per minute.
 */
export function announceWaiting(
  cards: readonly Pick<NeedCard, 'kind' | 'sessionId' | 'title' | 'where'>[],
  previousWaiting: ReadonlySet<string>,
  lastAnnounced: Map<string, number>,
  now: number,
): string {
  for (const card of cards) {
    if (card.kind !== 'waiting' || previousWaiting.has(card.sessionId)) continue
    const last = lastAnnounced.get(card.sessionId)
    if (last !== undefined && now - last < MINUTE) continue
    lastAnnounced.set(card.sessionId, now)
    return `${card.title} is waiting for you${card.where ? ` (${card.where})` : ''}.`
  }
  return ''
}

/** Running and starting sessions per folder project, from each session's own projectId (an ending one is not running,
 *  as on the fleet card). */
export function projectRunning(sessions: TerminalSession[]): Map<string, number> {
  const counts = new Map<string, number>()
  for (const s of sessions) if (s.projectId && (s.state === 'running' || s.state === 'creating')) counts.set(s.projectId, (counts.get(s.projectId) ?? 0) + 1)
  return counts
}

/** Worktrees in use per folder project: the distinct worktrees its live sessions are working in. */
export function projectWorktrees(sessions: TerminalSession[]): Map<string, number> {
  const by = new Map<string, TerminalSession[]>()
  for (const s of sessions) if (s.projectId) by.set(s.projectId, [...(by.get(s.projectId) ?? []), s])
  const counts = new Map<string, number>()
  for (const [id, list] of by) { const n = inUse(list); if (n > 0) counts.set(id, n) }
  return counts
}

/**
 * The rail's state words for a project: its live sessions, else "machine offline" when its machine is known not to be
 * reporting, else "idle"; nothing when the sessions were not read. (The spec's "waiting" needs the attention signal, which
 * a later release brings.)
 */
export function railState(running: number | null, reporting: boolean | undefined): { text: string; tone: Tone } | null {
  if (running !== null && running > 0) return { text: `${running} running`, tone: 'good' }
  if (reporting === false) return { text: 'machine offline', tone: 'warn' }
  // `running` is null when the sessions were not read: nothing is known, so nothing is said (never a false "idle").
  return running === null ? null : { text: 'idle', tone: 'muted' }
}

/** Two letters that tell a project from its neighbours on the folded rail: the first of its first and last words
 *  ("reet-cloud" RC, "reet.sh (2)" R2), or the first two of a one-word name. */
export function monogram(name: string): string {
  const words = name.match(/[\p{L}\p{N}]+/gu) ?? ['?']
  const letters = words.length > 1 ? [words[0], words[words.length - 1]].map(word => Array.from(word)[0]) : Array.from(words[0]).slice(0, 2)
  return letters.join('').toUpperCase()
}

/**
 * The Sessions tab's title: the session the person is in, then its project (or its machine when the session has no
 * project), then reet. Two reet tabs are told apart by the work they hold. With no session it is the page's name.
 */
export function sessionTabTitle(session: Pick<TerminalSession, 'title' | 'projectId'> | undefined, projectName?: string, machineName?: string): string {
  if (!session) return 'Sessions · reet.sh'
  return [session.title, projectName || machineName].filter(Boolean).join(' · ') + ' · reet.sh'
}

/** Prefix a page title with the attention count when non-zero. */
export function titleWithAttention(title: string, attention: number): string {
  return attention > 0 ? `(${attention}) ${title}` : title
}

/** Age since the last state change, short: "now", "12m", "3h", "2d". */
export function shortAge(ms: number): string {
  if (ms < MINUTE) return 'now'
  if (ms < HOUR) return `${Math.floor(ms / MINUTE)}m`
  if (ms < DAY) return `${Math.floor(ms / HOUR)}h`
  return `${Math.floor(ms / DAY)}d`
}

/**
 * The projects the Sessions screen's rail hands to Home's launch bar in the address (`?projects=<id>,<id>`): only ids that
 * name a project in the list, each once, in rail order, at most 12 (the most one start takes). Anything else is ignored.
 */
export function handedProjects(param: string | null, projects: readonly { id: string }[]): string[] {
  const wanted = new Set((param ?? '').split(',').filter(Boolean))
  return projects.filter(p => wanted.has(p.id)).map(p => p.id).slice(0, 12)
}

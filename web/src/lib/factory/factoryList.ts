// The Factory page's list: every pipeline of every outcome, sorted into what waits for the person, what is working and
// what is finished. Pure, so the page only draws it.
import { gafferOff, REMOTE_OFF, stageKey, stageOnYolo, track, waitingDecisions } from '../gafferOutcome'
import type { Need, TrackNode } from '../gafferOutcome'

export type FactorySection = 'waiting' | 'working' | 'finished'
export type ItemKind = 'decision' | 'approval' | 'delivery' | 'merge' | 'held' | 'stopped' | 'failed' | 'uncertain' | 'unwatched' | 'unavailable' | 'blocked' | 'starting' | 'running' | 'checking' | 'controller' | 'queued' | 'done' | 'halted'
export type FactoryItem = {
  id: string
  /** The session the pipeline has in hand, '' when none. */
  sessionId: string
  outcomeId: string; key: string; title: string; objective: string; projectId: string
  index: number; of: number
  section: FactorySection; kind: ItemKind; chip: string
  why: string
  need?: Need
  /** The agent that controls the outcome, named when this pipeline waits on it: working while it acts, waiting for the person once it has gone quiet. */
  controller?: string
  /** The agent that controls the outcome, whatever the pipeline is doing: the badge that says an outside agent runs it. */
  orchestrator?: string
  /** The app that agent connected as, for its tooltip. */
  orchestratorClient?: string
  /** Said under the stages in place of where the pipeline stands. */
  caption?: string
  /** What the stage's agent reports of itself, for a decision: the card says what it is doing before the person opens the session. */
  agent?: { agentState?: string; agentActiveAt?: number; agentHeldSince?: number }
  since: number
  nodes: TrackNode[]; at: number
  archived: boolean
}

/** The parts of an outcome record the list reads. A `GafferOutcome` is one. */
export type ListRecord = {
  id: string; objective: string; projectId: string; agentId?: string; archivedAt?: number; controllerId?: number; controllerName?: string; controllerClient?: string
  sessions: {
    key: string; title: string; state: string; sessionState?: string; sessionId?: string; conversationId?: string
    stage?: number; updatedAt: number; note?: string; unsureRequest?: string; after?: string; place?: string; planResets?: number; vm?: { agentId?: string; host?: string; state: string; steps?: readonly { state: string }[] }; archivedAt?: number; controllerWait?: number; controllerNote?: string
    /** What the outcome list carries of a pipeline's delivery review, enough to say its status without reading the machine. */
    criteria?: readonly unknown[]; deliveries?: readonly { decision: string }[]; gafferUntil?: number; mergeHeldSince?: number
    stages?: { kind: string; part?: string; tool: string; model?: string; effort?: string; effortNotOffered?: string; provider?: string; tier?: string; tierWhy?: string; balanced?: string; nextUsageBackup?: string; nextUsageBackupState?: string; appliedModel?: string; agentState?: string; appliedEffort?: string; agentActiveAt?: number; agentHeldSince?: number; choiceCheck?: string; choiceNote?: string; state: string; summary?: string; closedBy?: string }[]
  }[]
}
/** The parts of a goal overview the list reads. A `GafferGoalOverview` is one. */
export type ListGoal = {
  attention: boolean; reason?: string; workerUsageLimited?: boolean; workerUsageLimitedAt?: number
  goal: { state: string; note: string; waitingOnWorker?: boolean; reviewFailed?: boolean; noStep?: boolean; advice?: { choice: string; why: string; text?: string }; updatedAt: number }
}

const CHIPS: Record<ItemKind, string> = { decision: 'Decision', approval: 'Approval', delivery: 'Delivery review', merge: 'Ready to merge', held: 'Merge waiting', stopped: 'Agent stopped', failed: 'Failed', uncertain: 'Not sure it started', unwatched: 'Not followed', unavailable: 'Waiting for its machine', blocked: 'Blocked', starting: 'Starting', running: 'Running', checking: 'Checking', controller: 'With your agent', queued: 'Waiting its turn', done: 'Finished', halted: 'Stopped' }
const SECTIONS: Record<ItemKind, FactorySection> = { decision: 'waiting', approval: 'waiting', delivery: 'waiting', merge: 'waiting', held: 'waiting', stopped: 'waiting', failed: 'waiting', uncertain: 'waiting', unwatched: 'waiting', unavailable: 'waiting', blocked: 'waiting', starting: 'working', running: 'working', checking: 'working', controller: 'working', queued: 'working', done: 'finished', halted: 'finished' }

/** Whether a pipeline waits on its outcome's controlling agent, which is still acting: once the agent has gone quiet the
 *  goal is the person's (`needs_user`) and the pipeline waits for them instead. */
export function withController(piece: { controllerWait?: number }, goal?: ListGoal): boolean {
  return (piece.controllerWait ?? 0) > 0 && goal?.goal.state !== 'needs_user'
}
// A quiet agent's pipeline is the person's to take back, or to wake the agent for.
const QUIET_CHOICES: Need['choices'] = [{ id: 'control', label: 'Take control…', primary: true }, { id: 'controller-prompt', label: 'Copy controller prompt' }]

/** Whether reet cannot tell if a pipeline's last launch started its session. As the controller's `Uncertain`. */
export const uncertain = (piece: { state: string; unsureRequest?: string }) => !!piece.unsureRequest && (piece.state === 'failed' || piece.state === 'unfollowed')

/** Whether a pipeline's stage in hand was refused before any session of it started. As the controller's `CouldNotStart`. */
export const couldNotStart = (piece: { state: string; sessionId?: string; unsureRequest?: string }) =>
  !uncertain(piece) && (piece.state === 'failed' || piece.state === 'unfollowed' && !piece.sessionId)

/** The machine a pipeline's next stage starts on: its microVM's once that is ready, else its outcome's. As the controller's `MachineFor`. */
export const machineOf = (record: { agentId?: string }, piece: { vm?: { agentId?: string; state: string } }) => piece.vm?.state === 'ready' && piece.vm.agentId ? piece.vm.agentId : record.agentId ?? ''

/** Whether nothing follows a pipeline whose worker's session is still running. */
export const unwatched = (piece: { state: string; sessionId?: string; sessionState?: string; unsureRequest?: string }) => piece.state === 'unfollowed' && !!piece.sessionId && piece.sessionState === 'running' && !piece.unsureRequest
const UNWATCHED: Need = { why: 'Its worker is still running, and nothing is following it. Follow it again to have Gaffer check its work, or stop the worker.', choices: [{ id: 'follow-again', label: 'Follow again', primary: true }, { id: 'stop-worker', label: 'Stop the worker…' }] }

/** Whether a pipeline that stopped would only be refused again: its stage in hand is on YOLO, and its project or
 *  Settings does not allow that (`yoloAllowed`, absent when not known). It can go on asking the person instead. Never while a launch is uncertain or its worker still runs. */
export const askMeInstead = (record: { yolo?: boolean; archivedAt?: number }, piece: { state: string; stage?: number; stages?: { state: string; stageMode?: string }[]; unsureRequest?: string; sessionId?: string; sessionState?: string; archivedAt?: number }, project: { noYolo?: boolean } | undefined, yoloAllowed?: boolean): boolean => {
  const stage = piece.stages?.[piece.stage ?? 0]
  return (!!project?.noYolo || yoloAllowed === false) && !record.archivedAt && !piece.archivedAt && (piece.state === 'failed' || piece.state === 'unfollowed')
    && !uncertain(piece) && !unwatched(piece) && stage?.state !== 'done' && stageOnYolo(record, stage)
}

/** What Continue on Ask me does besides the stage itself, said beside the button before it is pressed; '' when nothing. */
export const askMeNote = (piece: { stage?: number; stages?: { kind?: string }[] }): string => {
  const stage = piece.stages?.[piece.stage ?? 0]
  return !stage ? 'This puts the whole run on Ask me first.' : stage.kind === 'merge' ? 'The merge then waits for you.' : ''
}

/** Why no pipeline can be added to an outcome on YOLO, from what its project's setting says (`yoloRule`) and Allow YOLO in Settings (absent when not known); '' when one can. */
export const addOnYoloWhy = (record: { yolo?: boolean }, project: string, yoloAllowed?: boolean): string => {
  const rule = project || (yoloAllowed === false ? 'YOLO is turned off in Settings.' : '')
  return record.yolo && rule ? `${rule.slice(0, -1)}, and this run is on it. Put the run on Ask me, then add them.` : ''
}

/** Whether a pipeline waits for one of its outcome that stopped short, or is gone: it will not start by itself. */
export const blocked = (record: { sessions: { key: string; state: string }[] }, piece: { state: string; after?: string; place?: string }) =>
  piece.state === 'waiting' && piece.place === 'after' && ['failed', 'unfollowed', 'cancelled', undefined].includes(record.sessions.find(other => other.key === piece.after)?.state)
const BLOCKED: Need['choices'] = [{ id: 'start-anyway', label: 'Start it anyway', primary: true }, { id: 'stop-waiting', label: 'Stop it' }]

/** Whether a pipeline's first session is asked for, or its microVM is being made, which its saved state calls `waiting` as well. */
export const starting = (piece: ListRecord['sessions'][number]) => !piece.stage && !piece.sessionId
  && (piece.state === 'starting' || piece.state === 'waiting' && (piece.vm?.state === 'preparing' || !!piece.vm?.steps?.some(step => step.state === 'running')))

/** Every pipeline as one item, in record order. `permissions` is the set of session ids that hold a pending permission.
 *  `away` names the machines known not to be connected now, by agent id: a pipeline that failed on one waits for it. */
export function factoryItems(records: ListRecord[], goals: ReadonlyMap<string, ListGoal>, permissions: ReadonlySet<string> = new Set(), away: ReadonlyMap<string, string> = new Map()): FactoryItem[] {
  const items: FactoryItem[] = []
  for (const record of records) {
    const decisions = new Map(waitingDecisions(record, goals as Map<string, ListGoal>).map(d => [d.piece.key, d]))
    record.sessions.forEach((piece, index) => {
      const goal = piece.conversationId ? goals.get(piece.conversationId) : undefined
      const decision = decisions.get(piece.key)
      let kind: ItemKind
      if (decision) kind = decision.kind === 'merge' ? 'merge' : decision.kind === 'delivery' ? 'delivery' : decision.kind === 'ended' ? 'stopped' : goal?.goal.waitingOnWorker && piece.sessionId && permissions.has(piece.sessionId) ? 'approval' : 'decision'
      // An approved merge that GitHub has held for over an hour: it still merges by itself, and the person can send it back.
      else if (piece.mergeHeldSince) kind = 'held'
      else if (record.controllerId && withController(piece, goal)) kind = 'controller'
      // A launch that was not answered may have started its session: it is checked, not tried again.
      else if (uncertain(piece)) kind = 'uncertain'
      // Supervision stopped while the worker runs on: the person decides whether it is followed again or stopped.
      else if (unwatched(piece)) kind = 'unwatched'
      // A failure on a machine that is not connected cannot be tried again yet: it waits for that machine.
      else if (couldNotStart(piece) && away.has(machineOf(record, piece))) kind = 'unavailable'
      else if (couldNotStart(piece)) kind = 'failed'
      else if (piece.state === 'done') kind = 'done'
      else if (piece.state === 'cancelled' || piece.state === 'unfollowed') kind = 'halted'
      else if (blocked(record, piece)) kind = 'blocked'
      else if (starting(piece)) kind = 'starting'
      else if (piece.state === 'waiting') kind = 'queued'
      else kind = 'running'
      const stages = piece.stages ?? []
      // The pipeline stays "following" between the agent ending its turn and Gaffer reviewing that turn, so its note
      // still says the stage is under way. The session itself already reads Finished everywhere else; say what is
      // actually happening instead of Running.
      const inHand = stages[Math.min(piece.stage ?? 0, stages.length - 1)]
      const forChecks = kind === 'running' && piece.state === 'delivery_review'
      if (forChecks || kind === 'running' && piece.state === 'following' && inHand?.agentState === 'finished') kind = 'checking'
      const nodes = track(piece), at = stages.length ? Math.min(piece.stage ?? 0, stages.length - 1) : -1
      const controller = record.controllerId && (piece.controllerWait ?? 0) > 0 && (kind === 'controller' || kind === 'decision') ? record.controllerName || 'Your agent' : ''
      // One in line for a machine that is not connected waits for that machine too, but needs nothing from the person.
      const forMachine = kind === 'unavailable' || kind === 'queued' && piece.place === 'waiting' && away.has(machineOf(record, piece))
      const host = forMachine ? away.get(machineOf(record, piece)) || 'its machine' : ''
      const waits = kind === 'unwatched' && piece.sessionId && permissions.has(piece.sessionId) ? 'Its agent is waiting for your approval. ' : ''
      const why = decision ? decision.need.why
        : kind === 'unwatched' ? waits + UNWATCHED.why
        : kind === 'unavailable' ? `${host} is not connected, so nothing can start there. Try again is offered once it is back.${piece.note ? ` ${piece.note.replace(/ Try again to (start it( afresh)?|make its VM)\.$/, '')}` : ''}`
        : forChecks ? (piece.note ?? '').replace(/^Delivery review\. /, '')
        : kind === 'held' ? `${(piece.note ?? '').replace(/^Ready to merge\. /, '')} It has waited for more than an hour. It still merges by itself if the wait ends, or you can send the work back.`
        : kind === 'checking' ? `The ${inHand.part ? `“${inHand.part}” part of the ` : ''}${stageKey(inHand)} stage’s agent finished its turn. Gaffer is checking the work before it moves on.`
        : kind === 'controller' ? piece.controllerNote || piece.note || ''
        : kind === 'queued' && piece.place === 'plan' && (piece.planResets ?? 0) > Date.now() ? `${piece.note ?? ''} That is due ${new Date(piece.planResets!).toLocaleString([], { weekday: 'long', day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit' })}.`
        : piece.note ?? ''
      items.push({
        id: `${record.id}.${piece.key}`, sessionId: piece.sessionId ?? '', outcomeId: record.id, key: piece.key, title: piece.title, objective: record.objective, projectId: record.projectId,
        index: index + 1, of: record.sessions.length, section: SECTIONS[kind], kind, chip: decision?.kind === 'usage_limit' ? 'Usage limit' : decision?.need.problem ? 'Review failed' : forMachine ? `Waiting for ${host}` : kind === 'queued' && piece.place === 'plan' ? 'Waiting for its plan' : forChecks ? gafferOff(piece.note) ? REMOTE_OFF : 'Waiting for checks' : CHIPS[kind],
        why,
        ...(decision ? { need: controller ? { why: decision.need.why, choices: QUIET_CHOICES } : decision.need } : kind === 'unwatched' ? { need: { ...UNWATCHED, why } } : kind === 'blocked' ? { need: { why, choices: BLOCKED } } : {}),
        ...(controller ? { controller } : {}),
        ...(record.controllerId ? { orchestrator: record.controllerName || 'Your agent', ...(record.controllerClient ? { orchestratorClient: record.controllerClient } : {}) } : {}),
        ...(kind === 'controller' ? { caption: `${nodes[at]?.label ?? 'Its stage'} · waiting on ${controller}` } : {}),
        ...(kind === 'decision' && (inHand?.agentState || inHand?.agentActiveAt) ? { agent: { agentState: inHand.agentState, agentActiveAt: inHand.agentActiveAt, agentHeldSince: inHand.agentHeldSince } } : {}),
        // A delivery can be Gaffer's for an hour after its goal closed; the pipeline says since when it is the person's.
        since: kind === 'held' && piece.mergeHeldSince || kind !== 'delivery' && goal?.goal.updatedAt || piece.updatedAt,
        nodes, at,
        archived: !!record.archivedAt || !!piece.archivedAt,
      })
    })
  }
  return items
}

/** The items of one section. What waits comes oldest first; the others stay in record order. */
export function inSection(items: FactoryItem[], section: FactorySection): FactoryItem[] {
  const own = items.filter(item => item.section === section)
  return section === 'waiting' ? own.map((item, i) => ({ item, i })).sort((a, b) => a.item.since - b.item.since || a.i - b.i).map(x => x.item) : own
}

/** The one item of each outcome that carries the list's YOLO switch: its first waiting item, else its first working one. */
export function yoloOwners(items: FactoryItem[]): Map<string, string> {
  const owners = new Map<string, string>()
  for (const section of ['waiting', 'working'] as const) {
    for (const item of inSection(items, section)) {
      if (!item.archived && !owners.has(item.outcomeId)) owners.set(item.outcomeId, item.id)
    }
  }
  return owners
}

/** The stage in hand and the next, in words. `dots` is the short form for a row of dots, `circles` the longer one. */
export function stageCaption(nodes: TrackNode[], at: number, size: 'dots' | 'circles'): string {
  if (at < 0 || at >= nodes.length) return ''
  // A pipeline with every stage done has none in hand.
  if (nodes.every(node => node.state === 'done')) return nodes.length === 1 ? 'Its one stage done' : `All ${nodes.length} stages done`
  const here = nodes[at].label, last = at === nodes.length - 1
  if (size === 'dots') return `${here} · ${at + 1} of ${nodes.length} · ${last ? 'the last' : `next ${nodes[at + 1].label}`}`
  const done = nodes.slice(0, at).map(node => node.label)
  const place = at === 0 ? (last ? 'the only stage' : 'the first stage') : ''
  return [`${here} in hand`, done.length ? `${done.join(', ')} done` : place, last && nodes.length > 1 ? 'the last stage' : `next ${nodes[at + 1]?.label ?? ''}`].filter(part => part && part !== 'next ').join(' · ')
}

export const waited = (ms: number): string => {
  const minutes = Math.max(0, Math.floor(ms / 60000))
  if (minutes < 1) return 'under a minute'
  if (minutes < 60) return `${minutes} min`
  const hours = Math.floor(minutes / 60)
  return hours < 48 ? `${hours} h` : `${Math.floor(hours / 24)} days`
}

/** What a closed section says about what is in it: the oldest wait for what needs the person, else the titles. */
export function sectionSummary(items: FactoryItem[], section: FactorySection, now: number): string {
  const own = items.filter(item => item.section === section)
  if (!own.length) return ''
  if (section === 'waiting') return `oldest ${waited(now - Math.min(...own.map(item => item.since)))}`
  const titles = own.slice(0, 3).map(item => item.title).join(', ')
  return own.length > 3 ? `${titles} and ${own.length - 3} more` : titles
}

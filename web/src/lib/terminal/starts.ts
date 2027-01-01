import { refusalText, titleFor, toolName } from '../agentLaunch'
import { refusalSentence, TerminalError, type FolderProject, type SessionStart, type StartAsk, type StartMessage, type StartStep, type TerminalMachine, type TerminalSession } from './api'

// The words and rules of a start's page and its row in the sidebar. Pure: no DOM, no fetch.

export type StartAction = 'retry' | 'copy' | 'change' | 'answer' | 'stop' | 'dismiss' | 'sessions' | 'open'

export type StartPicture = { url: string; name: string; file?: Blob }

/** What is written to a start and has not reached it. */
export type StartWriting = {
  text: string
  /** Why it was not taken. */
  problem: string
  /** The message it was last sent as. Its id is kept until the start is known to have it: sent again, it is the same one. */
  message?: StartMessage
  /** The answer to that is still out, and until it has come it is not known where the text belongs. */
  out?: Promise<void>
  /** That answer was lost, so the start may have the message. */
  unsure?: boolean
}
/** The id that the text was sent under, while the start is not known to have it. */
export const sentAs = ({ text, message }: StartWriting): string | undefined => message?.text === text.trim() ? message.id : undefined
/** The start has its message. */
export function reached(writing: StartWriting) {
  if (sentAs(writing)) writing.text = ''
  writing.message = undefined; writing.unsure = false; writing.problem = ''
}
/** Under what is in a box already, neither of which may be lost. */
export const addedTo = (draft: string, text: string): string => draft && text ? `${draft}\n\n${text}` : draft || text

/** What the page of a start leaves to the chat that takes its place: what was written, and where everything stood. */
export type StartLeft = {
  text: string
  /** The id that `text` was sent under, while it is not known whether that came through. */
  sentAs?: string
  cursor: [start: number, end: number, direction: 'forward' | 'backward' | 'none']
  /** How far its text was scrolled, and whether it had the focus. */
  scroll: number; focused: boolean
  /** How far the page was scrolled, and whether that was near its end, as a chat has it. */
  top: number; atEnd: boolean
  /** Those of the prompt, in order; the chat lets go of them. */
  pictures: (StartPicture | null)[]
}

// A start with no tool ends at a plain shell.
const tool = (start: SessionStart): string => (start.tool ? toolName(start.tool) : 'the terminal')
const capital = (start: SessionStart): string => (start.tool ? toolName(start.tool) : 'The terminal')
export const vmName = (start: SessionStart): string => start.vm?.host.split('.')[0] || 'A reet microVM'
/** What its project is called: its own once that is listed, before that the one it was asked for, or its repository without the owner. */
export const projectName = (start: SessionStart, projects: { id: string; name: string }[] = []): string =>
  [start.projectId, start.askedProjectId, start.launch?.projectId].map(id => projects.find(p => p.id === id)).find(Boolean)?.name ?? start.repo?.split('/')[1] ?? ''

/** The step at work, or the one that failed or asks. */
export const stepAt = (start: SessionStart) => start.steps.find(step => step.state === 'running' || step.state === 'failed' || step.state === 'paused')

export function stepText(start: SessionStart, step: StartStep, project?: string): string {
  if (step.state === 'failed' && start.sentence) return start.sentence
  if (step.state === 'paused' && start.pause) return start.pause.sentence
  if (step.state === 'skipped') return 'Started without your skills'
  const running = step.state === 'running', done = step.state === 'done'
  const host = start.machine.host
  switch (step.name) {
    case 'machine':
      if (start.where !== 'vm') return done ? `${host} is connected` : running ? `Reaching ${host}…` : host
      // The microVM of a start that failed or was stopped is removed, some at once and some later.
      if (done) return `${vmName(start)} ${start.state === 'failed' || start.state === 'stopped' ? 'started' : 'is running'} on ${host}`
      if (running) return step.stage === 'connect' ? 'Waiting for the microVM to connect…' : `Starting a reet microVM on ${host}…`
      return `A new reet microVM on ${host}`
    case 'code': {
      if (start.repo) return done ? `${start.repo} is cloned` : running ? `Cloning ${start.repo} from GitHub…` : `Clone ${start.repo}`
      const name = project || 'the folder', subject = project || 'The folder'
      if (start.from === 'folder') return done ? `${subject} is copied` : running ? `Copying ${name}…` : `Copy ${name}`
      if (done) return `${subject} is ready`
      if (running) return step.stage === 'worktree' ? 'Making a worktree…' : `Opening ${name}…`
      return `Open ${name}`
    }
    case 'skills':
      return done ? 'Your skills are there' : running ? 'Fetching your skills…' : 'Fetch your skills'
    default:
      if (done) return `${capital(start)} is running`
      if (running) return step.stage === 'confirming' ? `Waiting for ${tool(start)} to answer…` : `Starting ${tool(start)}…`
      return `Start ${tool(start)}${start.launch?.prompt ? ' and send your prompt' : ''}`
  }
}

export function startHeading(start: SessionStart): string {
  switch (start.state) {
    case 'stopping': return 'Stopping…'
    case 'failed': return start.uncertain ? `reet does not know whether ${tool(start)} started` : `${capital(start)} did not start`
    case 'stopped': return `Stopped before ${tool(start)} started`
    case 'started': return readyLine(start)
    default: return `Getting ${tool(start)} ready`
  }
}

/** The pill. A started one has it until its session is opened. */
export function startWord(start: SessionStart): string {
  // Its agent may be running, so it is not said to have not started.
  if (start.state === 'failed' && start.uncertain) return 'May have started'
  return { starting: 'Starting', paused: 'Needs an answer', stopping: 'Stopping', failed: 'Not started', stopped: 'Stopped', started: 'Starting' }[start.state]
}

/** The colour of its pill and its row, as a session's status. */
export const startTone = (start: SessionStart) => (({ starting: 'starting', paused: 'waiting', stopping: 'starting', started: 'starting', failed: 'failed', stopped: 'ended' }) as const)[start.state]

// A page that is looked at reads a start every second. One that was last seen longer ago than this may have begun its session since.
const KEPT_MS = 60_000
/** A start that the server let go of, as it is shown, last seen `ago` ms before. One that was under way then may have
 *  begun its session since, unless it was seen a moment ago (KEPT_MS): that one a restart ended. */
export function letGo(last: SessionStart, ago: number): SessionStart {
  if (last.endedAt !== undefined) return last
  const uncertain = !!last.session || ago >= KEPT_MS
  return { ...last, state: 'failed', uncertain, code: uncertain ? undefined : 'start_restarted' }
}

export function startLine(start: SessionStart): string {
  if (start.state === 'stopped') return '' // not listed
  if (start.state !== 'starting') return startWord(start)
  const step = start.steps.find(item => item.state === 'running')
  if (!step) return 'Starting'
  const doing = {
    machine: start.where === 'vm' ? 'microVM' : 'machine',
    code: start.repo ? 'cloning' : start.from === 'folder' ? 'copying' : 'code',
    skills: 'skills', agent: 'agent', shell: 'terminal',
  }[step.name]
  return `Starting · ${doing}`
}

const two = (n: number): string => String(n).padStart(2, '0')
const seconds = (ms: number): number => Math.max(0, Math.floor(ms / 1000))

export function clock(ms: number): string {
  const all = seconds(ms), h = Math.floor(all / 3600), m = Math.floor(all / 60) % 60
  return h ? `${h}:${two(m)}:${two(all % 60)}` : `${m}:${two(all % 60)}`
}

export function took(ms: number): string {
  const all = seconds(ms), h = Math.floor(all / 3600), m = Math.floor(all / 60) % 60, s = all % 60
  if (h) return m ? `${h} h ${m} min` : `${h} h`
  if (m) return s ? `${m} min ${s} s` : `${m} min`
  return `${s} s`
}

/** How long a finished step took, or the clock of one that has not ended; `now` is the server's. */
export function stepTime(step: StartStep, now: number): string {
  if (!step.began) return ''
  return step.ended ? took(step.ended - step.began) : clock(now - step.began)
}

export function readyLine(start: SessionStart): string {
  // A machine that was there was not made, and skills that were skipped are not there.
  const made = start.steps.filter(step => step.state !== 'skipped' && (step.name !== 'machine' || start.where === 'vm'))
    .map(step => ({ machine: 'microVM', code: 'code', skills: 'skills', agent: tool(start), shell: tool(start) })[step.name])
  const last = made.pop() ?? tool(start)
  const all = made.length ? `${made.join(', ')} and ${last}` : capital(start)
  return `Ready in ${took((start.endedAt ?? start.createdAt) - start.createdAt)}. ${all.replace(/^[cs]/, first => first.toUpperCase())}.` // "microVM" keeps its small letter
}

/** Whether a start's steps stay over the terminal that it opened. Where that is on a machine with no code, nothing was waited for. */
export const showsSteps = (start: SessionStart): boolean => !start.structured && (start.where === 'vm' || start.steps.some(step => step.name === 'code'))

/** The most a message to a start may have, which is more than a chat's own message box takes. */
export const START_MESSAGE_BYTES = 8000

/** Whether a start takes messages. One that has just started does until its session is on the page: the text goes on with it. */
export const takesMessages = (start: SessionStart): boolean => ['starting', 'paused', 'started'].includes(start.state)

/** What is said under its message box. */
export function messageNote(start: SessionStart): string {
  if (takesMessages(start)) return `Approvals: ${start.launch?.yolo ? 'YOLO' : 'Ask me'} · queued until it starts`
  return startActions(start).includes('retry') ? 'Off until you try again.' : 'Nothing more can be sent to this start.'
}

export const lostLine = (start: SessionStart, n: number): string => `${n} ${n === 1 ? 'message' : 'messages'} did not reach ${tool(start)}.`

// Failures that the same choices would only meet again.
const NEEDS_CHANGE = new Set(['project_exists', 'tool_not_installed', 'acp_trust_required', 'prompt_too_long', 'yolo_not_allowed', 'yolo_refused', 'project_no_yolo', 'tool_unavailable', 'no_chat_for_tool', 'launch_option_unsupported', 'launch_option_needs_update'])

/** Whether the session that a failed start names turned out to run, or to have run. A lost one still may, by Try again. */
export function sessionRuns(start: SessionStart, sessions: TerminalSession[]): boolean {
  const theirs = sessions.find(session => session.id === start.session?.id)
  return !!theirs && theirs.state !== 'creating' && theirs.state !== 'lost'
}

/** What can be done with a start; `runs` is `sessionRuns`. */
export function startActions(start: SessionStart, runs = false): StartAction[] {
  switch (start.state) {
    case 'starting': return start.canStop ? ['stop'] : []
    case 'paused': return start.canStop ? ['answer', 'stop'] : ['answer']
    case 'stopped': return start.by === 'browser' ? ['change', 'dismiss'] : ['dismiss']
    case 'failed': {
      // Tried again, an uncertain one finds that session; any other would make a second agent.
      if (runs) return start.uncertain && start.canRetry ? ['open', 'retry', 'dismiss'] : ['open', 'dismiss']
      if (start.by !== 'browser') return ['dismiss']
      // Its agent may be running: only the same create again, never another setup.
      if (start.uncertain) return start.canRetry ? ['retry', 'sessions', 'dismiss'] : ['sessions', 'dismiss']
      if (!start.canRetry || NEEDS_CHANGE.has(start.code ?? '')) return ['change', 'dismiss']
      return start.canCopy ? ['retry', 'copy', 'change', 'dismiss'] : ['retry', 'change', 'dismiss']
    }
    default: return []
  }
}

// A listing has its sessions some moments before its starts, and never takes longer than the page waits for it.
const LISTING_MS = 10_000

/**
 * A start and the session it names are one row: the start's until it has started and the session is listed, then the
 * session's. A failed one gives way once its session turns out to have begun, and a started one whose session has gone
 * again has none.
 */
export function startRows(starts: SessionStart[], sessions: TerminalSession[]): { starts: SessionStart[]; sessions: TerminalSession[] } {
  const shown = starts.flatMap(start => {
    if (start.state === 'stopped' || (start.state === 'failed' && sessionRuns(start, sessions))) return []
    if (start.state !== 'started') return [start]
    const listed = sessions.some(session => session.id === start.session?.id)
    return listed || start.now - (start.endedAt ?? start.now) > LISTING_MS ? [] : [{ ...start, state: 'starting' as const }]
  })
  const named = new Set(shown.map(start => start.session?.id))
  return { starts: shown, sessions: sessions.filter(session => !named.has(session.id)) }
}

/** What only `readStart` says of a start: what it was asked with, and what is held for it. */
export const wholeOf = ({ launch, images, askedImages, askedDir, messages }: Partial<SessionStart> = {}) => ({ launch, images, askedImages, askedDir, messages })
/** The newer of two views of one start. An answer that does not say all of it leaves that as it was. */
export function newerView(held: SessionStart | undefined, view: SessionStart): SessionStart {
  if (!held) return view
  const [before, after] = view.now < held.now ? [view, held] : [held, view]
  return !after.launch && before.launch ? { ...after, ...wholeOf(before) } : after
}

/** What the start form was filled in with for a start. */
export type StartForm = {
  /** '' for the name that a terminal without one gets by its folder. */
  title: string
  agentId: string; projectId: string
  /** The code it was asked for: a saved project's as well, as it was then, or '' where that is not known. */
  repo: string; dir: string; inVM: boolean; from?: 'github' | 'folder'
  /** The microVM that its code reached, with the project that the code is there. */
  keptVM?: { agentId: string; host: string; projectId: string }
  tool: string; structured: boolean; model: string; effort: string; provider: string; pullLatest?: boolean
  with: { projectId: string; label: 'change' | 'reference' }[]; prompt: string; yolo: boolean; trust: boolean
}
export function formOf({ launch, machine, vm, projectId, ...start }: SessionStart): StartForm {
  const dir = (start.where === 'vm' ? start.askedDir : launch?.dir) ?? ''
  return {
    title: start.title === titleFor('', dir) ? '' : start.title,
    agentId: launch?.agentId || machine.agentId, projectId: launch?.projectId ?? '',
    repo: start.repo ?? '', dir, inVM: start.where === 'vm', from: start.from, keptVM: vm && projectId ? { ...vm, projectId } : undefined,
    tool: launch?.tool || start.tool, structured: launch?.structured ?? start.structured, model: launch?.model ?? '', effort: launch?.effort ?? '', provider: launch?.provider ?? '',
    pullLatest: launch?.pullLatest ?? undefined, with: (launch?.with ?? []) as StartForm['with'],
    prompt: launch?.prompt ?? '', yolo: !!launch?.yolo, trust: !!launch?.trust,
  }
}

/** What a plain terminal's form asks for. In a new microVM the server gets the code of its project, or none where it has no project;
 *  one from before, `kept`, has that already, in a project of its own. */
export function terminalAsk({ agentId, title, dir, project, vm, from, kept }: { agentId: string; title: string; dir: string; project?: FolderProject; vm: boolean; from: 'github' | 'folder'; kept?: { agentId: string; project: FolderProject } }, requestId: string): StartAsk {
  if (kept) return { agentId: kept.agentId, requestId, title, where: 'machine', projectId: kept.project.id, dir: kept.project.dir }
  const ask = { agentId, requestId, title }
  if (vm) return project ? { ...ask, where: 'vm', projectId: project.id, from } : { ...ask, where: 'vm', empty: true }
  return { ...ask, where: 'machine', ...(dir.trim() ? { dir: dir.trim() } : {}), ...(project ? { projectId: project.id } : {}) }
}

/** What the session page draws from while there is no session yet. */
export function standIn(start: SessionStart): TerminalSession {
  const { launch } = start, id = `start:${start.requestId}`
  return {
    id, agentId: start.vm?.agentId ?? (start.where === 'vm' ? id : start.machine.agentId), title: start.title, state: 'creating',
    createdAt: start.createdAt, updatedAt: start.endedAt ?? start.createdAt, exitCode: null, tool: start.tool, structured: start.structured,
    projectId: start.projectId, model: launch?.model, effort: launch?.effort, provider: launch?.provider, yolo: launch?.yolo,
  }
}

/** The microVMs of starts, for the names of their machines: also of one that is not made yet, so that the name never changes. */
export const startVMs = (starts: SessionStart[]): TerminalMachine[] => starts.filter(start => start.where === 'vm')
  .map(start => ({ agentId: standIn(start).agentId, host: start.vm?.host ?? `.${start.machine.host}`, ready: false, parentId: start.machine.agentId }))

/** A refusal that the server gave for certain: nothing started. One without a code may be a proxy's, which does not know what the server did. */
export const definite = (e: unknown): e is TerminalError => e instanceof TerminalError && (e.status < 500 || !!e.code)
/** Whether a start in the microVM from before was refused because that, or its project, is not there any more. */
export const keptGone = (e: unknown): boolean => definite(e) && ['project_not_found', 'project_folder_mismatch', 'project_machine_mismatch', 'vm_destroyed'].includes(e.code ?? '')
/** What a form says where it was to start in that microVM. */
export const VM_GONE = "The microVM from before can't be used, so reet makes another."
/** The answer to a plain terminal's start was lost. */
export const LOST_TERMINAL = "We didn't hear back, so the terminal may have started. Choosing New terminal again asks about the same request."
/** What a plain terminal's post that threw means: what to say, and whether the ask is `lost`, to be posted again as it is.
 *  `again` is that it was lost before: a refusal without a code may then be a proxy's, which says nothing of the first. */
export function terminalFailure(e: unknown, again: boolean): { lost: boolean; say: string } {
  return definite(e) && (e.code || !again) ? { lost: false, say: startRefusal(e) } : { lost: true, say: LOST_TERMINAL }
}

// The codes of a start and of its clone whose sentence is the server's; project_limit is here as refusalText's is about Projects.
const SERVER_WORDS = new Set(`machine_locked start_restarted start_not_held start_ended start_too_late start_running start_limit pause_over pause_expired
  retry_unavailable other_code chat_only messages_full images_missing images_gone images_taken images_too_large images_full images_unkept
  upload_slow upload_too_large upload_type upload_busy upload_rate_limited uploads_off upload_unsupported
  where_unknown not_in_a_new_place empty_for_terminal empty_needs_vm from_unknown copy_needs_project like_needs_vm no_github invalid_repo
  unknown_machine machine_unavailable machine_offline session_limit server_closing clone_limit project_limit project_not_found
  project_machine_mismatch project_folder_mismatch with_invalid with_unsupported desk_invalid yolo_not_allowed yolo_refused project_no_yolo project_no_yolo_unread project_variables
  vm_destroyed vm_locked vm_unsupported vm_copy_unsupported repo_clone_unsupported acp_worktree_unsupported chat_off prompt_too_long`.split(/\s+/))

export function startRefusal(e: unknown): string {
  const { status, code, message } = (e ?? {}) as { status?: number; code?: string; message?: string }
  if (status === undefined) return refusalSentence(e)
  if (status !== 401 && code && SERVER_WORDS.has(code) && message) return message
  // Whoever may not use terminals is told so in the server's words, which come without a code and as a clause.
  if (status === 403 && !code && message && !message.includes('disabled by the server')) return `${message[0].toUpperCase()}${message.slice(1).replace(/\.$/, '')}.`
  return refusalText(status, code, message)
}

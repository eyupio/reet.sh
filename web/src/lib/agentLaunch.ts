import type { Machine } from './api'
import { CATALOGUE, agentChoices, agentDisplayName } from './catalogue'
import { sourceLabel } from './clineSource'
import type { TerminalMachine } from './terminal/api'

// What the "Start an agent" dialog checks before it asks a machine to start an agent CLI, and the exact sentences it
// shows when the machine or the controller refuses. Pure: no DOM, no fetch. The limits match the controller and the
// connector (docs/terminal-launch.md), which both check again; nothing here says an agent is signed in or working.

export const MAX_PROMPT_BYTES = 8000
// These take the prompt as an operand and could read a one-word prompt as a subcommand.
const NEEDS_TWO_WORDS = new Set(['claude', 'codex', 'cline'])
const MODEL = /^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,99}$/
const SOMETHING_CHANGED = 'Something changed. Check again.'

const nameOf = (tool: string): string => agentDisplayName(tool)

/** The display name for a tool id; an unknown id is shown as given, and a missing one as "an agent". */
export const toolName = (tool: string | undefined): string => (tool ? nameOf(tool) : 'an agent')

const UPDATE_TO_LAUNCH = 'Update reet on this machine to start agents.'
export type ToolChoice = { id: string; name: string; available: boolean; reason: string }
/** Every catalogue agent, offered only when the machine takes launch requests and reports it installed. The catalogue and
 *  the machine's own gate decide: an old connector keeps the three original agents, an agents-v2 one may offer newer agents too. */
export function toolChoices(machine: TerminalMachine | undefined): ToolChoice[] {
  if (!machine) return CATALOGUE.map(agent => ({ id: agent.id, name: agent.name, available: false, reason: UPDATE_TO_LAUNCH }))
  return agentChoices(machine).map(choice => ({
    id: choice.agent.id, name: choice.agent.name, available: choice.available, reason: choice.reason ?? '',
  }))
}

/** The Activity line for a `terminal-launch` audit event (machine, host, tool, model, dir; the prompt is never recorded). */
export function launchActivity(d: { tool?: string; model?: string; dir?: string; host?: string }): string {
  const model = d.model ? ` with ${d.model}` : ''
  return `Started ${toolName(d.tool)}${model} in ${d.dir || 'the home folder'} on ${d.host || 'a machine'}`
}

/** Hints only: the machine's agent decides whether a model name exists. */
export function modelSuggestions(tool: string): string[] { return [...(CATALOGUE.find(agent => agent.id === tool)?.models ?? [])] }

/** An empty model is fine (the agent picks its own). */
/** The value to send: validateModel looks at the trimmed text, so the caller must send this, not the raw input. */
export const cleanModel = (model: string): string => String(model ?? '').trim()

export function validateModel(model: string): string | null {
  const s = cleanModel(model)
  if (s === '') return null
  return MODEL.test(s) ? null : "That model name isn't one reet can pass on. Use letters, digits and . _ : / @ + -, up to 100 characters, starting with a letter or digit."
}

// C0 other than newline, DEL, C1, and the two Unicode line separators.
const badControl = (n: number): boolean => (n <= 0x1f && n !== 0x0a) || (n >= 0x7f && n <= 0x9f) || n === 0x2028 || n === 0x2029

/** An empty prompt is fine. The text is sent exactly as typed, so it is not trimmed. */
export function validatePrompt(tool: string, prompt: string): string | null {
  const s = String(prompt ?? '')
  if (s === '') return null
  for (const c of s) { const n = c.codePointAt(0)!; if (n >= 0xd800 && n <= 0xdfff) return 'Use a prompt that is valid text.' }
  if (new TextEncoder().encode(s).length > MAX_PROMPT_BYTES) return `That prompt is too long. Use at most ${MAX_PROMPT_BYTES.toLocaleString('en-GB')} bytes; accented letters and emoji take more than one.`
  if ([...s].some(c => badControl(c.codePointAt(0)!))) return 'Use a prompt without control characters other than line breaks.'
  if (s.startsWith('-')) return 'Start the prompt with a word, not a dash.'
  if (NEEDS_TWO_WORDS.has(tool) && !/[ \n]/.test(s)) return 'Write the opening prompt as at least two words.'
  return null
}

// Control and format characters (Go's ValidTitle rejects both) and the two Unicode line separators.
const INVISIBLE = new RegExp('[\\p{Cc}\\p{Cf}\\u2028\\u2029]', 'u')
const hasLoneSurrogate = (s: string): boolean => [...s].some(c => { const n = c.codePointAt(0)!; return n >= 0xd800 && n <= 0xdfff })
export const MAX_DIR_BYTES = 4096

/** A folder to start in: absolute, at most 4,096 bytes, valid text, nothing invisible. Empty is not valid here: it means the home folder. */
export function validateDir(dir: string): string | null {
  const s = String(dir ?? '')
  if (!s.startsWith('/')) return 'Use a full path that starts with /.'
  if (hasLoneSurrogate(s)) return 'Use a folder path that is valid text.'
  if (new TextEncoder().encode(s).length > MAX_DIR_BYTES) return `That folder path is too long. Use at most ${MAX_DIR_BYTES} bytes; accented letters and emoji take more than one.`
  if (INVISIBLE.test(s)) return 'Use a folder path without control or invisible characters.'
  return null
}

export type FolderChoice = { path: string; label: string }
/** Home first (an empty path means the enrolled home), then the project folders the machine has reported, once each. Odd paths are left out, not rewritten. */
export function folderChoices(machine: { host: string } | undefined, snapshot: Machine[] | undefined): FolderChoice[] {
  const out: FolderChoice[] = [{ path: '', label: 'Home folder' }]
  if (!machine || !Array.isArray(snapshot)) return out
  const host = String(machine.host).toLowerCase()
  const seen = new Set<string>()
  for (const m of snapshot) {
    if (!m || typeof m.host !== 'string' || m.host.toLowerCase() !== host || !Array.isArray(m.groups)) continue
    for (const g of m.groups) {
      const raw = typeof g?.project === 'string' ? g.project : ''
      const path = raw.length > 1 ? raw.replace(/\/+$/, '') : raw
      if (path === '' || path === '/' || seen.has(path) || validateDir(path) !== null) continue
      if (path.split('/').slice(1).some(part => part === '' || part === '.' || part === '..')) continue
      seen.add(path)
      out.push({ path, label: path })
    }
  }
  return out
}

/** What Start will do, in the steps the setup then goes through. A fact nobody has chosen yet says so. A new VM takes its
 *  host's skill mode, which may be to get none, so that step names the setting and promises nothing. */
export type PlanStep = { name: 'Machine' | 'Code' | 'Skills' | 'Agent'; text: string }
export function startPlan({ host, newVM, code, tool, chat, source = '' }: { host: string; newVM: boolean; code: string; tool: string; chat: boolean; source?: string }): PlanStep[] {
  const open = 'Not chosen yet'
  return [
    { name: 'Machine', text: !host ? open : newVM ? `New reet microVM on ${host}` : host },
    { name: 'Code', text: code || open },
    ...(newVM ? [{ name: 'Skills' as const, text: `As set for ${host}` }] : []),
    { name: 'Agent', text: tool ? `${nameOf(tool)}${source ? ` using ${sourceLabel(source)}` : ''}, in a ${chat ? 'chat' : 'terminal'}` : open },
  ]
}

/** What is kept of a start, whose settings apply in its chat, and who else can see a terminal's prompt. */
export function keptLine(tool: string, chat: boolean, hasPrompt: boolean): string {
  if (!chat) return hasPrompt ? 'The prompt is kept with the session record and is visible to other users of that machine in its process list.' : ''
  const own = tool === 'claude' ? "Only your own Claude settings apply; this folder's repository settings and hooks are ignored. " : tool === 'cline' ? 'Its own settings and hooks apply. ' : ''
  return `${own}The transcript is kept with the session${tool === 'cline' || tool === 'opencode' ? ', which can be restored after reet restarts on the machine' : ''}.`
}

// Automatic session names. The controller names a session that was started without a title
// (internal/terminalproto/autotitle.go); these are the same rules, so the title the dialog suggests is the one the
// controller would choose. Both are checked against internal/terminalproto/testdata/autotitle.json.
const TITLE_CAP = 60 // longest name made from a prompt before it is cut at a word; the protocol allows 80
const TITLE_MIN_WORD = 20 // the earliest space a cut may fall on: a name cut at "ab" says nothing
const SENTENCE_MIN_HEAD = 8 // the shortest start of a prompt that a full stop, ? or ! may end
const TITLE_TRAIL = /[ ,:;.!?\-–—]+$/
// Leading words that ask rather than say: greetings, "please", "can you", "I'd like you to", "help me", "let's".
// English only; any other language passes through untouched.
const TITLE_FILLER = [
  /^(?:hi|hey|hello|hiya|yo)\b(?: (?:claude|codex|opencode|cline|agy|antigravity|copilot|there|team|all|everyone))?[ ,!.:;-]*/i,
  /^(?:please|pls|kindly)\b[ ,:-]*/i,
  /^(?:can|could|would|will) you(?: please| kindly)?\b[ ,:-]*/i,
  /^i(?:['’]d| would)? (?:like|love|want|need) (?:you )?to\b[ ,:-]*/i,
  /^help me(?: (?:to|with))?\b[ ,:-]*/i,
  /^let['’]?s\b[ ,:-]*/i,
]
const TITLE_SKILL_LINE = /^use the .+ skill\.?$/i // the line the skills picker puts in a prompt: not what the work is
const TITLE_MARKER = /^(?:[#>*-]+ )+/ // a heading, quote or list marker at the start of a line
const TITLE_IMAGE_LEAD = /^images?: /i // the Image: / Images: line the Start dialog appends for uploads (tested after cleanTitleLine)
const TITLE_IMAGE_TOKEN = /(?:\\'|[^ ']|'[^']*')+/g // one upload reference: bare, or POSIX single-quoted (may contain spaces)
const TITLE_IMAGE_EXT = /\.(?:png|jpe?g|gif|webp)'?$/i
const isImageLine = (line: string): boolean => {
  const lead = TITLE_IMAGE_LEAD.exec(line)
  if (!lead) return false
  const rest = line.slice(lead[0].length)
  const tokens = rest.match(TITLE_IMAGE_TOKEN) ?? []
  return tokens.length > 0 && tokens.join(' ') === rest && tokens.every((t) => TITLE_IMAGE_EXT.test(t))
}
const INVISIBLE_ALL = new RegExp(INVISIBLE.source, 'gu')

const cleanTitleLine = (line: string): string => line.replace(/\t/g, ' ').replace(INVISIBLE_ALL, '').replace(/ {2,}/g, ' ').replace(/^ +| +$/g, '')
const skipTitleLine = (line: string): boolean => line === '' || line.startsWith('```') || line.startsWith('~~~') || TITLE_SKILL_LINE.test(line) || !/[\p{L}\p{N}]/u.test(line)
const trimTitleEnd = (text: string): string => text.replace(TITLE_TRAIL, '')

function stripTitleFiller(line: string): string {
  for (let round = 0; round < 8; round++) {
    let changed = false
    for (const filler of TITLE_FILLER) {
      const hit = filler.exec(line)
      if (hit && hit[0].length > 0) { line = line.slice(hit[0].length); changed = true }
    }
    if (!changed) break
  }
  return line
}

/** The first sentence. A full stop only ends one after a word of three or more characters with no full stop in it ("e.g." does not), and no sentence is shorter than SENTENCE_MIN_HEAD. */
function cutSentence(chars: string[]): string[] {
  let tokenStart = 0
  for (let i = 0; i < chars.length; i++) {
    const c = chars[i]
    if (c === ' ') { tokenStart = i + 1; continue }
    if (c !== '.' && c !== '!' && c !== '?') continue
    if ((i + 1 < chars.length && chars[i + 1] !== ' ') || i < SENTENCE_MIN_HEAD) continue
    if (c === '.') { const token = chars.slice(tokenStart, i); if (token.length < 3 || token.includes('.')) continue }
    return chars.slice(0, i)
  }
  return chars
}

/** Keeps a name to TITLE_CAP characters: cut at the last space (not earlier than TITLE_MIN_WORD) with an ellipsis, or at TITLE_CAP when there is none. */
function capTitle(text: string): string {
  const chars = Array.from(text)
  if (chars.length <= TITLE_CAP) return text
  let cut = TITLE_CAP
  for (let i = TITLE_CAP; i >= TITLE_MIN_WORD; i--) if (chars[i] === ' ') { cut = i; break }
  return trimTitleEnd(chars.slice(0, cut).join('')) + '…'
}

/**
 * A short name for the work a prompt asks for, or '' when it says nothing a name could be made from: the first line
 * with something to say, without greetings or "please", up to the end of its first sentence, at most 60 characters.
 * An ASCII first letter is capitalised; other scripts are left alone so this and the controller agree to the character.
 * A final `Image:` / `Images:` line of image paths (the Start dialog's uploads) is not task text and is ignored.
 */
export function promptTitle(prompt: string): string {
  const lines = String(prompt ?? '').split('\n')
  // Only the last non-empty line counts, so an Image line at the top or in the middle of a prompt is never dropped.
  for (let i = lines.length - 1; i >= 0; i--) {
    const last = cleanTitleLine(lines[i])
    if (last === '') continue
    if (isImageLine(last)) lines.length = i
    break
  }
  for (const raw of lines) {
    const line = cleanTitleLine(raw)
    if (skipTitleLine(line)) continue
    const text = trimTitleEnd(cutSentence(Array.from(stripTitleFiller(line.replace(TITLE_MARKER, '')))).join(''))
    if (text === '') continue
    return capTitle(text.replace(/^[a-z]/, first => first.toUpperCase()))
  }
  return ''
}

/** Who named a session started from this prompt: the task (`prompt`) when `promptTitle` finds a name in it, else the generic folder name (`fallback`). Sent with the launch so the controller can replace a fallback once, from the first real task. */
export function titleOriginFor(prompt: string): 'prompt' | 'fallback' {
  return promptTitle(prompt) ? 'prompt' : 'fallback'
}

/** The session title when the prompt gives none: the agent ("Terminal" for a plain shell), and the last part of the folder when one is chosen. At most 80 characters, no control or format characters. */
export function titleFor(tool: string, dir: string): string {
  const name = tool ? nameOf(tool) : 'Terminal'
  const last = String(dir ?? '').split('/').filter(Boolean).pop() ?? ''
  if (last === '' || INVISIBLE.test(last) || hasLoneSurrogate(last)) return name
  const title = `${name} \u00b7 ${last}`
  return Array.from(title).length <= 80 ? title : Array.from(title).slice(0, 80).join('')
}

const RUN_SENTENCES: Record<string, string> = {
  // The machine's owner locked it (reet agent lock); the same sentence readiness() gives.
  machine_locked: 'Locked on the machine. Only someone there can unlock it, with `reet agent unlock`.',
  isolation_required: 'This project does not let agents work where this one would have. Start it again in a worktree, or in a microVM if the project asks for one.',
  project_no_yolo: 'This project does not allow YOLO. Start a new session in it on Ask me.',
  project_no_yolo_unread: 'reet could not read whether this project allows YOLO, so nothing was started. Try again.',
  project_variables: "reet could not give this session its project's variables, so nothing was started. Start it on its own to see why.",
  unknown_position: 'Choose repositories that are in this Project, each once.',
  not_failed: 'Only a repository that failed can be tried again.',
  terminals_disabled: "Remote terminals are switched off on this server, so agents can't be started.",
  unknown_outcome: "We didn't hear back, so the agent may have started. Check your sessions before retrying.",
  paused_by_restore: 'This controller was restored from a copy, so this was held back. Retry it to start it here.',
  session_lost: 'That machine lost the session before it started. Start it again.',
  machine_refused: 'That machine refused to start the agent. Check the machine, then try again.',
  invalid_launch: "reet couldn't send that start request. Check the Project's settings and try again.",
  request_changed: 'That request changed. Start it again.',
  request_id_required: 'Starting a run needs a request id: 16 to 128 letters, digits, hyphens or underscores.',
  run_in_progress: 'This Project is still starting. Wait for it to finish, then start again.',
  internal_error: 'Something went wrong on our side. Check your sessions, then retry.',
  project_changed: 'Someone changed this Project. Reload it and try again.',
  run_not_found: "That run isn't on this account.",
  name_taken: 'Another Project on this account already has that name.',
  project_limit: 'This account already has 50 Projects, the most it can have. Delete one first.',
  member_limit: 'A Project can have at most 12 repositories.',
  duplicate_member: 'Each machine and folder can be in a Project only once.',
  no_members: 'Choose at least one repository to start.',
  member_not_pending: "That repository isn't waiting to start, or is already being started.",
  invalid_name: 'Give the Project a name of 1 to 80 characters, without line breaks or control characters.',
  worktree_busy: 'That machine is already working on a worktree. Try again in a minute.',
  worktree_unavailable: "That machine couldn't do that just now. Try again in a moment.",
  worktree_mismatch: "That machine's answer did not match the request. Check again.",
  worktree_unsupported: 'Update reet on that machine to start agents with worktrees.',
  worktree_changed: 'That worktree changed since you looked. Check again.',
  worktree_refused: 'That machine refused to make a worktree for this request. Start it again to see why.',
  // The reasons a machine gives for refusing a worktree create, status or remove.
  not_repo_root: "That folder isn't the top of a git repository.",
  repo_busy: 'That repository is in the middle of a merge, rebase or similar. Finish or abort it first.',
  worktree_exists: "A worktree or branch with this run's name is already on that machine, so nothing was started.",
  outside_home: 'The folder ~/.reet/worktrees on that machine is a link, belongs to another user or can be changed by others. Fix it, then try again.',
  not_registered: "Git doesn't list that folder as this run's worktree, so reet won't touch it.",
  has_changes: "This worktree has changes you haven't saved. Commit, stash or discard them in the worktree, then check again.",
  unreferenced_commits: 'Some commits in this worktree are not on any branch. Put them on a branch first, then check again.',
  nested_repository: 'This worktree contains another git repository. Move or remove it first.',
  hidden_changes: 'Git is not tracking some edits in this worktree. Review them before removing.',
  check_incomplete: "reet couldn't check all of this worktree. Remove it yourself.",
  // Refusals any Projects request can meet.
  invalid_version: "reet couldn't tell which version of this Project you're changing. Reload it and try again.",
  invalid_request: "reet couldn't read that request. Reload the page and try again.",
  too_large: 'That request is too large for a Project. Shorten the shared prompt or the folder paths.',
  invalid_project: "Something in that Project can't be saved. Check each field and try again.",
  member_state: "That repository can't do that in the state it is in now. Reload the run.",
  member_stale: SOMETHING_CHANGED,
  server_error: "reet couldn't do that just now. Try again.",
  accounts_required: 'Projects need an account signed in through the browser.',
  read_only: "This account is read-only, so it can't use Projects.",
  origin_refused: "That request didn't come from this reet's own address. Open reet from its usual address and try again.",
}

/** The plain sentence for a code only Projects, runs and worktrees answer with; '' for any other code. */
export const codeSentence = (code: string | undefined): string => (code && Object.hasOwn(RUN_SENTENCES, code) ? RUN_SENTENCES[code] : '')

/**
 * The sentence for a refused start. The server sends {error, message} and, for launch refusals only, a `code`. `message`
 * is the server's own text, used to tell apart refusals that share a status.
 */
export function refusalText(status: number, code?: string, message?: string): string {
  const c = code ?? ''
  const msg = (message ?? '').toLowerCase()
  if (status === 401) return "You've been signed out. Sign in again to continue."
  if (c === 'git_failed') return msg.startsWith("git couldn't") ? (message ?? '') : "Git couldn't make a worktree there."
  if (status === 404 && c === 'not_found') return msg.includes('worktree') ? "That worktree isn't on that machine. It may have been removed already." : "That Project isn't on this account."
  // The server names the project and what to do; a run's member has only the code, and gets the sentence below.
  if (['isolation_required', 'project_no_yolo', 'project_no_yolo_unread', 'project_variables'].includes(c) && message) return message
  const known = codeSentence(c)
  if (known) return known
  if (status === 409 && c === 'launch_unsupported') return 'Update reet on that machine to start agents.'
  // The server words these: the update sentence when the machine lacks agents-v2, else that the agent has no such option.
  if (c === 'launch_option_unsupported') return msg.startsWith('update reet') ? 'Update reet on that machine to use that option.' : "That agent doesn't take that option."
  if (c === 'launch_option_needs_update') return 'Update reet on that machine to use that option.'
  // The server names the agent, so its sentence is shown as it is.
  if (c === 'launch_tool_too_old') return message || 'Update the agent on that machine to use that option.'
  if (c === 'resume_unsupported') return 'Update reet on that machine to continue sessions.'
  if (c === 'tool_unavailable') return "reet doesn't start this agent yet."
  if (status === 422 && c === 'tool_not_installed') return "That agent isn't installed on that machine."
  if (status === 422 && c === 'folder_unavailable') return "That folder isn't available on that machine."
  if (status === 422 && c === 'prompt_unsupported') return 'Write the opening prompt as at least two words.'
  if (c === 'no_chat_for_tool') return message || 'That agent cannot run as a chat here. Start it in its TUI.'
  if (c === 'acp_version') return message || 'Gaffer needs a newer agent on that machine.'
  if (c === 'acp_unavailable') return message || 'A chat is not available on that machine.'
  if (c === 'acp_trust_required') return message || 'This folder has agent plugins. Start Gaffer only in a folder you trust.'
  if (c === 'acp_resume_not_found') return message || "That reet session's history is no longer available."
  if (c === 'shell_dir_unsupported') return message || 'Update reet on that machine to open a terminal in that folder.'
  if (c === 'acp_history_unsupported') return message || 'Update reet on that machine to reopen reet sessions with their history.'
  if (status === 409 && c === '' && msg.includes('session limit')) return 'That machine is at its limit of live terminals and chats. End one and try again.'
  if (status === 409 && c === '') return 'That request changed. Start it again.'
  if (status === 503) return 'That machine is reconnecting. Try again in a moment.'
  if (status === 403 && msg.includes('disabled by the server')) return 'Browser terminals are switched off on this server.'
  return SOMETHING_CHANGED
}

/**
 * A create can answer 200 with a session the machine did not start: the broker records it as lost when the machine refused it
 * (local terminal consent switched off between the readiness read and the create, for instance). That is a definite outcome:
 * nothing is running, so the person may start again. An exited session did start, and is landed on so its exit status shows.
 */
export function notStartedText(state: string): string {
  return state === 'lost' || state === 'ended' ? "That machine didn't start the agent. Check its terminal settings on that machine and try again." : ''
}

/**
 * The machine the dialog opens on: only the one an action named. Nothing is chosen for a person who opened the dialog
 * from somewhere without a machine, so the machine is a deliberate choice every time; a named machine stays selected
 * even when it is not ready, so its own readiness sentence is shown.
 */
export function preselect(machines: { agentId: string }[], initial: string): { agentId: string; note: string } {
  return { agentId: machines.some(x => x.agentId === initial) ? initial : '', note: '' }
}

export type LaunchChoices = { key: string; model: string; folder: string; effort?: string }
/** A new machine or agent (the key) re-resolves the model and effort to the given defaults and clears the folder; the same
 *  key keeps every choice exactly. */
export function rekey(prev: LaunchChoices, key: string, defaults: { model?: string; folder?: string; effort?: string } = {}): LaunchChoices {
  return prev.key === key ? prev : { key, model: defaults.model ?? '', folder: defaults.folder ?? '', effort: defaults.effort ?? '' }
}

/** A thinking level the chat cannot take is set aside rather than lost, and comes back when the terminal is chosen again,
 *  unless another was chosen meanwhile. offered is what the chosen mode offers; held is the level set aside. */
export function holdEffort(held: string, effort: string, chat: boolean, offered: string[]): { effort: string; held: string } {
  if (chat) return effort && !offered.includes(effort) ? { effort: '', held: effort } : { effort, held }
  return { effort: effort || (offered.includes(held) ? held : ''), held: '' }
}

/**
 * Whether this launch will be isolated into a worktree of its own, which is when where it starts from is worth checking
 * first (`checkBase`). The controller's rule (internal/api/session_isolation.go): an agent start, in a folder, that is
 * not a continuation, in a saved git repository or already naming its own worktree, and not already inside one reet
 * made. A plain shell, a folder that is not a repository and the home folder are never isolated.
 */
export function isolatedLaunch(launch: { tool?: string; dir?: string; resume?: boolean; resumeAcp?: string; worktree?: string }, project: { isRepo?: boolean } | null | undefined): boolean {
  if (!launch.tool || !launch.dir || launch.resume || launch.resumeAcp) return false
  if (launch.dir.includes('/.reet/worktrees/')) return false
  return !!launch.worktree || project?.isRepo === true
}

type RefusedField = 'project' | 'machine' | 'repo' | 'folder' | 'tool' | 'prompt' | 'yolo'
const REFUSED_FIELDS: Record<string, RefusedField> = {
  projectId: 'project', like: 'project', agentId: 'machine', host: 'machine', repo: 'repo', dir: 'folder', tool: 'tool', prompt: 'prompt',
}
const REFUSED_CODES: Record<string, RefusedField> = {
  machine_locked: 'machine', vm_locked: 'machine', machine_offline: 'machine', machine_unavailable: 'machine', launch_unsupported: 'machine', vm_unsupported: 'machine',
  vm_copy_unsupported: 'machine', repo_clone_unsupported: 'machine', uploads_off: 'machine', upload_unsupported: 'machine', yolo_not_allowed: 'yolo', yolo_refused: 'yolo', project_no_yolo: 'yolo', other_code: 'project',
}
/** Which field of the form a definite refusal is about, so focus can go there: the one the server names, else its code's. */
export function refusalField(code = '', field = ''): '' | RefusedField {
  return REFUSED_FIELDS[field] ?? REFUSED_CODES[code] ?? ''
}

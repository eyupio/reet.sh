import type { Profile, YoloSetting } from './api'
import type { BranchesResult, Capabilities, FolderProject, LaunchRequest, TerminalMachine, TerminalSession } from './terminal/api'
import { chatNeedsTrust, isChatTool, startReadiness, structuredAgent } from './terminal/api'
import { CATALOGUE, agentChoices, effortWord } from './catalogue'
import { launchEfforts, launchSource } from './terminal/launchOptions'
import { effortChoices, modelEfforts, modelNamed, resolveLaunchDefaults, type MachineModels, type ModelFavourite } from './models'
import { MAX_PROMPT_BYTES, cleanModel, codeSentence, promptTitle, refusalText, titleFor, titleOriginFor, toolName, validateModel, validatePrompt } from './agentLaunch'
import { hostLabel } from './projects'
import { isolationRule, vmChoice, yoloRule, type RunsSource } from './vmHost'

// The launch bar's logic: what the sentence says, what it starts from, whether Start may be pressed, and the one create
// request per session. Pure: no DOM, no fetch, no storage. The controller and the machine check everything again.

export type Effort = string
export type LaunchChoice = {
  agent: string
  /** '' is the agent's own default and sends nothing. */
  model: string
  projectIds: string[]
  /** The machine's enrollment id for *Home folder on…*, used only when no project is chosen. */
  homeMachine?: string
  /** The base branch for one project's fresh worktree, only when the person chose it or the project or profile sets one.
   * '' means "use the default": nothing is sent and the worktree starts from the checkout's current commit. A branch
   * suggested from the machine's own list (`baseBranchFor`) is shown, never put here unless the person picks it. */
  branch: string
  worktree: boolean
  effort: Effort
  prompt: string
  /** The project's default, chosen in its settings, else Ask me. Never stored in the browser and confirmed before a launch. */
  approvals: 'ask' | 'yolo'
  /** OpenCode on an acp machine starts as a native chat by default; false or absent is the terminal UI. */
  chat?: boolean
  /** The person confirmed this folder's OpenCode plugins may run. Reset on a folder change. */
  trust?: boolean
  /** The person chose the machine itself where a reet microVM is offered (`microVMProjects`); absent is the microVM. */
  onMachine?: boolean
  /** Where one project's microVM gets its code; absent, or a source that is off, is the project's own first choice (`vmFrom`). */
  from?: RunsSource
}
/** The person's launch defaults from the profile (`defaultBaseBranch`, `worktreesByDefault`, which is true when absent,
 *  and `pullLatestByDefault`, which is false when absent). */
export type LaunchDefaults = Partial<Pick<Profile, 'defaultBaseBranch' | 'worktreesByDefault' | 'pullLatestByDefault' | 'defaultTool' | 'defaultModel' | 'defaultEffort' | 'defaultClineSource'>>
export type LaunchProject = Pick<FolderProject, 'id' | 'name' | 'host' | 'machine' | 'dir' | 'isRepo' | 'baseBranch' | 'worktreeDefault' | 'pullLatest' | 'defaultTool' | 'defaultModel' | 'defaultEffort' | 'defaultYolo' | 'origin' | 'remote' | 'copiedFrom' | 'isolation' | 'noYolo'>
export type LaunchMachine = Pick<TerminalMachine, 'agentId' | 'host' | 'ready' | 'kept' | 'capabilities'>
/** One piece of the sentence: a named slot is a button; slot '' is a plain word between them. */
export type SentencePart = { slot: '' | 'agent' | 'chat' | 'model' | 'project' | 'machine' | 'runs' | 'from' | 'branch' | 'worktree' | 'checkout' | 'effort'; text: string; /** A model shown by its name: its id. */ id?: string }
/** What `createTerminal(agentId, requestId, title, cols, rows, signal, launch)` takes for one session. */
export type LaunchCreate = { agentId: string; requestId: string; title: string; launch: LaunchRequest }
/** How a launch choice is resolved from the project, account and favourite defaults. */
export type LaunchResolveOptions = { machines?: LaunchMachine[]; favourites?: ModelFavourite[]; availableAgents?: string[]; explicitModel?: boolean; explicitEffort?: boolean }

/** Whether this agent on this machine can run a native chat. */
const supportsChat = (agent: string, host: string | undefined, machines: LaunchMachine[] | undefined): boolean =>
  !!structuredAgent(machines?.find(m => m.agentId === host)?.capabilities, agent)

const UPDATE_FOR_OPTION = 'Update reet on that machine to use that option.'
const NO_OPTION = "That agent doesn't take that option."
const MAX_SLUG = 40

const agentOf = (id: string) => CATALOGUE.find(agent => agent.id === id)
const takesEffort = (id: string): boolean => agentOf(id)?.effort === true
/** The effort values this launch can choose: the machine's advertised values for Gaffer; the agent's own for a terminal,
 *  with the levels beyond high only when every machine it starts on takes them. `list` is the machine's model list, which
 *  narrows them to what the chosen model takes. */
export function effortsFor(choice: LaunchChoice, hosts: (string | undefined)[], machines: LaunchMachine[], list: MachineModels | null = null): string[] {
  const caps = (host: string | undefined) => machines.find(m => m.agentId === host)?.capabilities
  return modelEfforts(choice.chat === true ? launchEfforts(choice.agent, caps(hosts[0]), true)
    : effortChoices(choice.agent, hosts.length > 0 && hosts.every(host => caps(host)?.effortLevels === true)), list, cleanModel(choice.model), choice.chat === true)
}
/**
 * The effort a choice can carry. A chat sends one only when its own descriptor offers that value, so a project or
 * account default for the agent's terminal thinking (Cline's `--thinking`) is dropped when the same agent runs in
 * Gaffer, which offers none for it (the catalogue's chatEffort). The other way round, an agent whose chat alone takes one
 * (OpenCode) loses it in a terminal. An empty effort is the agent default and is always allowed.
 */
export function chatEffort(choice: LaunchChoice, host: string | undefined, machines: LaunchMachine[] | undefined, list: MachineModels | null = null): Effort {
  const levels = choice.chat === true ? effortsFor(choice, [host], machines ?? [], list) : modelEfforts(effortChoices(choice.agent, true), list, cleanModel(choice.model))
  return levels.includes(choice.effort) ? choice.effort : ''
}
const chosen = (choice: LaunchChoice, projects: LaunchProject[]): LaunchProject[] =>
  choice.projectIds.map(id => projects.find(p => p.id === id)).filter((p): p is LaunchProject => !!p)

/** The approvals a launch on these projects opens with: YOLO only when every one of them asks for it and none refuses it. */
function approvalsFor(projects: LaunchProject[]): LaunchChoice['approvals'] {
  return projects.length > 0 && projects.every(p => p.defaultYolo && !p.noYolo) ? 'yolo' : 'ask'
}

/** Whether a fresh worktree in this project starts from GitHub's latest commit for its base: the project's own answer,
 *  else the account's (yes when absent). The controller applies it by naming GitHub's own branch to the machine; a
 *  launch can still override it for one start. */
export function startsFromLatest(project: Pick<FolderProject, 'pullLatest'> | null | undefined, profile: LaunchDefaults = {}): boolean {
  if (project?.pullLatest === 'yes') return true
  if (project?.pullLatest === 'no') return false
  return profile.pullLatestByDefault === true
}

/** The first of these projects that lets agents work only in a worktree or a microVM: the checkout is no choice for them. */
export function keepsToWorktree<P extends Pick<FolderProject, 'isolation'>>(projects: (P | null | undefined)[]): P | undefined {
  return projects.find(p => p?.isolation) ?? undefined
}

function worktreeFor(project: LaunchProject | undefined, profile: LaunchDefaults): boolean {
  if (keepsToWorktree([project])) return true
  if (project?.worktreeDefault === 'yes') return true
  if (project?.worktreeDefault === 'no') return false
  return profile.worktreesByDefault !== false
}

/** The branch the picker suggests for a project's fresh worktree: the project's own, else the account's, else the repository's
 * default, else its current branch. For display only: the default and current branches are never sent as `base` (see `baseFor`). */
export function baseBranchFor(project: Pick<FolderProject, 'baseBranch'> | null | undefined, profile: LaunchDefaults, branches: BranchesResult | null | undefined): string {
  return project?.baseBranch || profile.defaultBaseBranch || branches?.default || branches?.current || ''
}

/**
 * The base a project's create sends ('' for none). One project: the branch in the choice. Several: each project's own
 * `baseBranch`, else the account's default, never the single choice's branch. Only a repository with a fresh worktree has one.
 */
export function baseFor(choice: LaunchChoice, project: Pick<LaunchProject, 'isRepo' | 'baseBranch'> | null | undefined, profile: LaunchDefaults = {}): string {
  if (!project?.isRepo || !choice.worktree) return ''
  return choice.projectIds.length > 1 ? project.baseBranch || profile.defaultBaseBranch || '' : choice.branch
}

/** The agents the first project's machine offers; every enabled agent when that machine is not known yet. */
function agentsAvailable(project: LaunchProject | null | undefined, machines: LaunchMachine[] = []): string[] {
  const machine = project ? machines.find(m => m.agentId === project.host) : undefined
  if (machine) return agentChoices(machine as TerminalMachine).filter(o => o.available).map(o => o.agent.id)
  return CATALOGUE.filter(agent => agent.enabled).map(agent => agent.id)
}

const favouriteFor = (agent: string, favourites: ModelFavourite[] = []): ModelFavourite | null =>
  favourites.find(f => f.agentDefault && f.tool === agent) ?? null

function resolved(agent: string, project: LaunchProject | null, profile: LaunchDefaults, options: LaunchResolveOptions) {
  const availableAgents = options.availableAgents ?? agentsAvailable(project, options.machines)
  const base = resolveLaunchDefaults({ explicitAgent: agent, project, account: profile, availableAgents })
  const favourite = favouriteFor(base.agent, options.favourites)
  return favourite ? resolveLaunchDefaults({ explicitAgent: agent, project, account: profile, favouriteDefault: favourite, availableAgents }) : base
}

/**
 * The choice the bar opens with: the resolved defaults for the first project and the account (D1), never the last launch.
 * The prompt starts empty and Approvals on *Ask me*.
 */
export function initialChoice(projects: LaunchProject[], profile: LaunchDefaults, options: LaunchResolveOptions = {}): LaunchChoice {
  const first = projects[0] ?? null
  const availableAgents = agentsAvailable(first, options.machines)
  const base = resolveLaunchDefaults({ project: first, account: profile, availableAgents })
  const favourite = favouriteFor(base.agent, options.favourites)
  const next = favourite ? resolveLaunchDefaults({ project: first, account: profile, favouriteDefault: favourite, availableAgents }) : base
  const out: LaunchChoice = {
    agent: next.agent, model: next.model, projectIds: first ? [first.id] : [],
    branch: first?.baseBranch || profile.defaultBaseBranch || '', worktree: worktreeFor(first ?? undefined, profile),
    effort: next.effort as Effort, prompt: '', approvals: first ? approvalsFor([first]) : 'ask',
    ...(supportsChat(next.agent, first?.host, options.machines) ? { chat: true } : {}),
  }
  out.effort = chatEffort(out, first?.host, options.machines)
  return out
}


/**
 * The last launch, read from the sessions list (the newest session that names an agent): its agent, model, effort and
 * project, with a worktree when it ran in one, or the home folder on its machine when it belonged to no project. Never from
 * browser storage. null when no session names an agent. A project since removed gives no project (`initialChoice` then
 * takes the first one).
 */
export function lastChoice(sessions: Pick<TerminalSession, 'agentId' | 'createdAt' | 'tool' | 'model' | 'effort' | 'projectId' | 'worktreePath'>[], projects: LaunchProject[], profile: LaunchDefaults): LaunchChoice | null {
  const newest = sessions.filter(s => s.tool).reduce<typeof sessions[number] | null>((a, s) => (!a || s.createdAt > a.createdAt ? s : a), null)
  if (!newest?.tool) return null
  const project = newest.projectId ? projects.find(p => p.id === newest.projectId) : undefined
  const effort = newest.effort && effortChoices(newest.tool, true).includes(newest.effort) ? newest.effort as Effort : ''
  const out: LaunchChoice = {
    agent: newest.tool, model: newest.model ?? '', projectIds: project ? [project.id] : [],
    branch: project?.baseBranch || profile.defaultBaseBranch || '', worktree: project?.isRepo && !keepsToWorktree([project]) ? !!newest.worktreePath : worktreeFor(project, profile),
    effort, prompt: '', approvals: 'ask',
  }
  if (!newest.projectId) out.homeMachine = newest.agentId
  return out
}

/** The choice with one project in it: its agent/model/effort defaults are resolved again from the project, the account and
 * the favourite marked for the agent. An explicit model choice in the bar survives a project change for the same agent. */
export function withProject(choice: LaunchChoice, project: LaunchProject, profile: LaunchDefaults, options: LaunchResolveOptions = {}): LaunchChoice {
  const agent = project.defaultTool || choice.agent
  const next = resolved(agent, project, profile, options)
  const sameAgent = next.agent === choice.agent
  const keepModel = !!options.explicitModel && sameAgent
  const keepEffort = !!options.explicitEffort && sameAgent
  const { homeMachine: _home, chat: _chat, trust: _trust, onMachine: _onMachine, ...rest } = choice
  const chat = supportsChat(next.agent, project.host, options.machines) && choice.chat !== false
  const out: LaunchChoice = {
    ...rest, agent: next.agent, model: keepModel ? choice.model : next.model, projectIds: [project.id],
    branch: project.baseBranch || profile.defaultBaseBranch || '', worktree: worktreeFor(project, profile), effort: (keepEffort ? choice.effort : next.effort) as Effort,
    approvals: approvalsFor([project]),
  }
  if (chat) out.chat = true
  else if (isChatTool(next.agent) && choice.chat === false) out.chat = false
  out.effort = chatEffort(out, project.host, options.machines)
  return out
}

/** The choice for an agent the person picked: the model and effort are resolved for that agent, never kept from the old one. */
export function withAgent(choice: LaunchChoice, agent: string, project: LaunchProject | null, profile: LaunchDefaults, options: LaunchResolveOptions = {}): LaunchChoice {
  const next = resolved(agent, project, profile, options)
  const host = project?.host ?? choice.homeMachine
  const chat = supportsChat(next.agent, host, options.machines) && choice.chat !== false
  const out: LaunchChoice = { ...choice, agent: next.agent, model: next.model, effort: next.effort as Effort }
  if (chat) out.chat = true
  else if (isChatTool(next.agent) && choice.chat === false) out.chat = false
  else delete out.chat
  out.effort = chatEffort(out, host, options.machines)
  return out
}

/**
 * The choice for the rail's selection (in rail order): two or more projects keep the agent, model, worktree and prompt and
 * name them all; one project is that project as its card would choose it; none goes back to the first project the
 * sentence named.
 */
export function withSelection(choice: LaunchChoice, ids: string[], projects: LaunchProject[], profile: LaunchDefaults, options: LaunchResolveOptions = {}): LaunchChoice {
  const known = ids.filter(id => projects.some(p => p.id === id))
  if (known.length > 1) {
    const { homeMachine: _, ...rest } = choice
    const chosen = projects.filter(p => known.includes(p.id))
    return { ...rest, projectIds: known, worktree: choice.worktree || !!keepsToWorktree(chosen), approvals: approvalsFor(chosen) }
  }
  const one = projects.find(p => p.id === (known[0] ?? choice.projectIds[0]))
  if (!one) return choice
  if (known.length === 0 && choice.projectIds.length <= 1) return choice
  return withProject(choice, one, profile, options)
}

/** The choice for *Home folder on* a machine: no project, so no branch; its model is resolved from the account and favourites. */
export function withHome(choice: LaunchChoice, agentId: string, profile: LaunchDefaults = {}, options: LaunchResolveOptions = {}): LaunchChoice {
  const next = resolved(choice.agent, null, profile, options)
  const keepModel = !!options.explicitModel
  const keepEffort = !!options.explicitEffort
  const chat = supportsChat(next.agent, agentId, options.machines) && choice.chat !== false
  const out: LaunchChoice = { ...choice, projectIds: [], homeMachine: agentId, branch: '', model: keepModel ? choice.model : next.model, effort: (keepEffort ? choice.effort : next.effort) as Effort, approvals: 'ask' }
  delete out.trust
  if (chat) out.chat = true
  else if (isChatTool(next.agent) && choice.chat === false) out.chat = false
  else delete out.chat
  out.effort = chatEffort(out, agentId, options.machines)
  return out
}

const repoOf = (p: LaunchProject): string => p.origin || p.remote || ''
export const vmFor = (p: LaunchProject, machines: LaunchMachine[]) => vmChoice(machines.find(m => m.agentId === p.host), { repo: repoOf(p), folder: true, project: p.name, agentIn: p })

/**
 * The projects that would each start in a reet microVM of their own: the picked ones when every one of them is offered a
 * VM (its GitHub remote, or its folder copied in, at a machine that can run VMs now), and none otherwise. A home folder
 * has no project, so it never has one.
 */
export function microVMProjects(choice: LaunchChoice, projects: LaunchProject[], machines: LaunchMachine[]): LaunchProject[] {
  const picked = chosen(choice, projects)
  return picked.length > 0 && picked.every(p => vmFor(p, machines)?.offer) ? picked : []
}

/** Whether this launch starts in reet microVMs: they are offered and the person did not choose the machine itself. */
export function inMicroVM(choice: LaunchChoice, projects: LaunchProject[], machines: LaunchMachine[]): boolean {
  return microVMProjects(choice, projects, machines).length > 0 && (!choice.onMachine || vmOnly(choice, projects, machines))
}

/** Whether a machine this launch is for is set to VM only, or a project keeps its agents to microVMs: the machine itself is then not a choice. */
export function vmOnly(choice: LaunchChoice, projects: LaunchProject[], machines: LaunchMachine[]): boolean {
  return chosen(choice, projects).some(p => !!vmFor(p, machines)?.only)
}

/** Where a project's microVM gets its code: the person's pick for one project while that source is on, else its own first choice. */
export function vmFrom(choice: LaunchChoice, project: LaunchProject, machines: LaunchMachine[]): RunsSource {
  const own = vmFor(project, machines)
  const wanted = choice.projectIds.length === 1 ? choice.from : undefined
  return wanted && own?.sources.some(s => s.id === wanted && !s.off) ? wanted : own?.from ?? 'github'
}

/** The phone's one summary line: "Claude Code on reet at studio · main · fresh worktree" (the model is in the Change sheet). */
export function summary(parts: SentencePart[]): string {
  const text = (slot: SentencePart['slot']) => parts.find(p => p.slot === slot)?.text ?? ''
  const out = [`${text('agent')} on ${text('project')} at ${text('machine')}`]
  const chat = parts.some(p => p.slot === 'chat' && p.text === 'Chat')
  const worktree = text('worktree')
  if (text('runs').startsWith('a reet microVM')) out.push(...(text('branch') ? [text('branch')] : []), 'reet microVM')
  else if (!chat && worktree === 'a fresh worktree') out.push(text('branch'), 'fresh worktree')
  else if (!chat && worktree) out.push(worktree)
  if (parts.some(p => p.slot === 'effort')) out.push(`thinking ${text('effort')}`)
  return out.join(' · ')
}

/** What is left to start after some projects started in their own VMs and the rest did not: the rest, still waiting for the person's say-so. */
export function withoutStarted(choice: LaunchChoice, started: string[]): LaunchChoice {
  return { ...choice, projectIds: choice.projectIds.filter(id => !started.includes(id)) }
}

/** After a launch: the same slots for a second session, the prompt cleared and Approvals back on *Ask me*. */
export function afterLaunch(choice: LaunchChoice): LaunchChoice {
  return { ...choice, prompt: '', approvals: 'ask' }
}

/**
 * The launch sentence: "Run [agent] with [model] on [project] at [machine] from [branch] in [a fresh worktree] · thinking
 * [effort]". `current` is the checkout's branch from `listBranches`, when known: an unset branch reads as it (the worktree
 * starts there), and a checkout has no branch slot and ends "Works in the checkout on main."; a folder that isn't a repository (and the home folder) has neither branch nor worktree.
 * Where a reet microVM is offered the machine is followed by "in [a reet microVM]" or "on [the machine itself]". A
 * microVM works in its own fresh clone, so it has a branch and no worktree, and ends by saying what is cloned.
 */
export function sentence(choice: LaunchChoice, projects: LaunchProject[], machines: LaunchMachine[], current = '', list: MachineModels | null = null): SentencePart[] {
  const picked = chosen(choice, projects)
  const word = (text: string): SentencePart => ({ slot: '', text })
  // The sentence says "a machine" where the machine has no name yet, not its id.
  const hostOf = (agentId: string | undefined, saved = ''): string => hostLabel(agentId ?? '', machines, saved || 'a machine')
  let project: string, machine: string
  if (picked.length > 1) {
    project = `${picked.length} projects`
    const hosts = new Set(picked.map(p => p.host))
    machine = hosts.size === 1 ? hostOf(picked[0].host, picked[0].machine) : "each project's machine"
  } else if (picked.length === 1) {
    project = picked[0].name
    machine = hostOf(picked[0].host, picked[0].machine)
  } else if (choice.homeMachine) {
    project = 'the home folder'
    machine = hostOf(choice.homeMachine)
  } else {
    project = 'a project'
    machine = 'a machine'
  }
  const chatHost = picked.length === 1 ? picked[0].host : picked.length === 0 ? choice.homeMachine : undefined
  const supports = choice.chat === true || supportsChat(choice.agent, chatHost, machines)
  const chat = supports && choice.chat === true
  const opening: SentencePart[] = []
  if (supports) opening.push(word('in'), { slot: 'chat', text: chat ? 'Chat' : `${toolName(choice.agent)} TUI` })
  const model = modelNamed(list, cleanModel(choice.model))
  opening.push(word('with'), { slot: 'model', text: model.name || 'default', ...(model.id ? { id: model.id } : {}) })
  const parts: SentencePart[] = [
    word('Run'), { slot: 'agent', text: toolName(choice.agent || undefined) },
    ...opening,
    word('on'), { slot: 'project', text: project },
    word('at'), { slot: 'machine', text: machine },
  ]
  const vmProjects = microVMProjects(choice, projects, machines)
  const vm = inMicroVM(choice, projects, machines)
  if (vmProjects.length) parts.push(word(vm ? 'in' : 'on'), { slot: 'runs', text: vm ? (vmProjects.length > 1 ? 'a reet microVM each' : 'a reet microVM') : 'the machine itself' })
  if (vm) {
    const one = vmProjects.length === 1 ? vmProjects[0] : undefined
    const from = one ? vmFrom(choice, one, machines) : 'github'
    // Where the folder can be copied the person chooses the source.
    if (one && vmFor(one, machines)?.sources.some(s => s.id === 'folder' && !s.off)) parts.push(word('with'), { slot: 'from', text: from === 'folder' ? 'Copy my folder' : 'Latest from GitHub' })
    // No branch chosen is the repository's default on GitHub, not the branch the machine's folder is on. A copy has the folder's own branch.
    if (!chat && one && from === 'github') parts.push(word('from'), { slot: 'branch', text: choice.branch || 'the default branch' })
    if (!one) parts.push({ slot: 'checkout', text: 'Each project starts in a reet microVM of its own, from its own code.' })
    else if (from === 'folder') parts.push({ slot: 'checkout', text: `Copies ${one.name} from ${machine} into it. What it changes comes back as a branch for you to review.` })
    else parts.push({ slot: 'checkout', text: `Clones ${repoOf(one)} from GitHub. Work on ${machine} that isn't on GitHub is not in it.` })
  } else if (!chat && picked.some(p => p.isRepo)) {
    if (choice.worktree) {
      const branch = picked.length > 1 ? "each project's default" : choice.branch || current || 'the current branch'
      parts.push(word('from'), { slot: 'branch', text: branch }, word('in'), { slot: 'worktree', text: 'a fresh worktree' })
    } else {
      parts.push(word('in'), { slot: 'worktree', text: 'the checkout' })
      if (picked.length === 1) parts.push({ slot: 'checkout', text: current ? `Works in the checkout on ${current}.` : 'Works in the checkout.' })
    }
  }
  if (effortsFor(choice, picked.length > 1 ? picked.map(p => p.host) : [chatHost], machines, list).length > 1) parts.push(word('·'), word('thinking'), { slot: 'effort', text: effortWord(choice.effort) || 'default' })
  return parts
}

/** Why Start can't be pressed yet, as the one sentence to show; null when it can. The first reason wins. */
export function startable(choice: LaunchChoice, projects: LaunchProject[], machines: LaunchMachine[], profile: LaunchDefaults = {}): string | null {
  if (!choice.agent) return 'Choose an agent.'
  const picked = chosen(choice, projects)
  if (picked.length === 0 && !choice.homeMachine) return 'Choose a project or a home folder.'
  const agent = agentOf(choice.agent)
  if (!agent?.enabled) return agent?.disabledReason ?? "reet doesn't start this agent yet."
  const prompt = validatePrompt(choice.agent, choice.prompt)
  if (prompt) return prompt
  const held = picked.find(p => p.isolation === 'vm')
  if (held && !inMicroVM(choice, projects, machines)) {
    const unready = picked.map(p => startReadiness(machines.find(m => m.agentId === p.host) as TerminalMachine | undefined)).find(Boolean)
    if (unready) return unready
    // One project that must have a microVM puts every project of this start in one.
    const rule = isolationRule(held), why = picked.map(p => vmFor(p, machines)).find(v => v && !v.offer)?.why ?? ''
    return why.startsWith(rule) ? why : `${rule} ${why}`.trim()
  }
  if (choice.chat === true) {
    if (picked.length > 1) return 'Gaffer starts in one folder at a time. Choose one project, or switch to the agent TUI.'
    if (chatNeedsTrust(choice.agent) && choice.trust !== true) return 'Confirm you trust this folder before starting Gaffer.'
    const model = validateModel(choice.model)
    if (model) return model
    const target = machines.find(x => x.agentId === (picked[0]?.host ?? choice.homeMachine ?? ''))
    if (startReadiness(target)) return startReadiness(target)
    if (!target?.capabilities || !structuredAgent(target.capabilities, choice.agent)) return 'This machine does not offer a chat for that agent.'
    if (choice.effort && !target.capabilities.acpStartOptions) return 'Update reet on this machine to choose Gaffer effort before starting.'
    if (choice.approvals === 'yolo' && !target.capabilities.yolo) return `${target.host} doesn't accept YOLO sessions.`
    return null
  }
  const model = validateModel(choice.model)
  if (model) return model
  if (choice.approvals === 'yolo' && !agent.yolo) return NO_OPTION
  if (choice.effort && !effortChoices(choice.agent, true).includes(choice.effort)) return NO_OPTION
  const targets: { agentId: string; repo: boolean; base: boolean }[] = picked.length > 0
    ? picked.map(p => ({ agentId: p.host, repo: p.isRepo, base: !!baseFor(choice, p, profile) }))
    : [{ agentId: choice.homeMachine ?? '', repo: false, base: false }]
  for (const target of targets) {
    const m = machines.find(x => x.agentId === target.agentId)
    const ready = startReadiness(m as TerminalMachine | undefined)
    if (ready) return ready
    const caps = m!.capabilities!
    const offer = agentChoices(m as TerminalMachine).find(c => c.agent.id === choice.agent)
    if (offer && !offer.available) return offer.reason ?? "reet doesn't start this agent yet."
    if (target.repo && choice.worktree && !caps.worktree) return codeSentence('worktree_unsupported')
    if ((choice.effort || target.base || choice.approvals === 'yolo') && !caps.agentsV2) return UPDATE_FOR_OPTION
    if (choice.effort && !effortChoices(choice.agent, caps.effortLevels === true).includes(choice.effort)) return UPDATE_FOR_OPTION
    if (choice.approvals === 'yolo' && !caps.yolo) return `${m!.host} doesn't accept YOLO sessions.`
  }
  return null
}

/** A folder- and branch-safe name for the worktree (the controller's Slug rule, without its hash suffix): a-z, 0-9 and single hyphens, at most 40 bytes. */
export function projectSlug(name: string): string {
  const s = String(name ?? '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '')
  const cut = s.slice(0, MAX_SLUG).replace(/-+$/, '')
  return cut || 'project'
}

/** The session title from the prompt (see `promptTitle`: the work it asks for, without greetings or "please", at most 60 characters); `fallback` when it says nothing. */
export function defaultTitle(prompt: string, fallback = ''): string {
  return promptTitle(prompt) || fallback
}

/**
 * One session's create request. `base` only as `baseFor` gives it (pass the profile for several projects), `effort` only for an agent that
 * takes it, `yolo` only when chosen; nothing else is added. The project folder is sent as it is, whatever its name.
 */
export function toCreate(choice: LaunchChoice, project: LaunchProject | null, requestId: string, runToken: string, profile: LaunchDefaults = {}, caps?: Capabilities): LaunchCreate {
  const chat = choice.chat === true && isChatTool(choice.agent)
  const launch: LaunchRequest = { tool: choice.agent }
  if (chat) { launch.structured = true; if (choice.trust === true && chatNeedsTrust(choice.agent)) launch.trust = true }
  const model = cleanModel(choice.model)
  if (model) launch.model = model
  if (project) launch.dir = project.dir
  if (choice.prompt) launch.prompt = choice.prompt
  if (project) launch.projectId = project.id
  if (!chat && project?.isRepo && choice.worktree && !project.copiedFrom) {
    launch.worktree = runToken
    launch.project = projectSlug(project.name)
    const base = baseFor(choice, project, profile)
    if (base) launch.base = base
  }
  if (choice.effort && (chat || takesEffort(choice.agent))) launch.effort = choice.effort
  const provider = launchSource(choice.agent, chat, caps, profile.defaultClineSource ?? '')
  if (provider) launch.provider = provider
  if (choice.approvals === 'yolo') launch.yolo = true
  if (launch.tool) launch.titleOrigin = titleOriginFor(choice.prompt)
  return {
    agentId: project ? project.host : choice.homeMachine ?? '',
    requestId,
    title: defaultTitle(choice.prompt, titleFor(choice.agent, project?.dir ?? '')),
    launch,
  }
}

/** One line of the YOLO dialog's checklist. A warning is a recommendation, not a gate. */
export type YoloGate = { label: string; ok: boolean; detail: string; warning?: boolean }

/** The gates the confirmation dialog states, each with its source. */
export function yoloGates(choice: LaunchChoice, setting: YoloSetting | null | undefined, projects: LaunchProject[], machines: LaunchMachine[]): YoloGate[] {
  const gates: YoloGate[] = []
  const account = setting?.allowed === true
  gates.push({
    label: 'Your account allows YOLO',
    ok: account,
    detail: account ? (setting?.changedBy ? `set by ${setting.changedBy}` : 'set by an owner') : setting ? 'An owner or admin can allow YOLO for this account in Settings.' : 'Reading the account setting…',
  })
  const picked = chosen(choice, projects)
  const refuses = picked.find(p => p.noYolo)
  if (refuses) gates.push({ label: `${refuses.name} allows YOLO`, ok: false, detail: yoloRule(refuses) })
  const hosts = picked.length > 0 ? [...new Set(picked.map(p => p.host))] : [choice.homeMachine ?? '']
  for (const host of hosts) {
    const machine = machines.find(m => m.agentId === host)
    const name = machine?.host || 'That machine'
    const ok = !!machine?.capabilities?.yolo
    gates.push({
      label: `${name} accepts YOLO sessions`,
      ok,
      detail: ok ? 'checked a moment ago' : `${name} doesn't accept YOLO sessions.`,
    })
  }
  const agent = agentOf(choice.agent)
  gates.push({
    label: 'This agent has an option reet can use',
    ok: !!agent?.yolo,
    detail: agent?.yolo ? 'the option is recorded with the launch' : 'This agent has no option reet can use for that.',
  })
  if (picked.some(p => p.isRepo)) {
    gates.push({
      label: choice.worktree ? 'New worktree and branch for this session' : 'Works in the checkout on main',
      ok: true,
      warning: !choice.worktree,
      detail: choice.worktree ? 'a throwaway worktree is safer' : 'Secrets in that folder are readable to the agent. Use a throwaway worktree if unsure.',
    })
  }
  return gates
}

/** Whether the dialog's Start with YOLO may be pressed: warnings are recommendations. */
export function yoloCanStart(gates: YoloGate[]): boolean {
  return gates.every(g => g.warning || g.ok)
}

/** What a start in several projects sends: one request for a run (POST /api/v2/folder-projects/runs). Each project's base is
 * the controller's to settle (`baseFor`'s rule). */
export type SelectionRunRequest = { requestId: string; projectIds: string[]; tool: string; model: string; effort: Effort; prompt: string; worktree: boolean; yolo?: boolean }
export function toSelectionRun(choice: LaunchChoice, requestId: string): SelectionRunRequest {
  return {
    requestId, projectIds: [...choice.projectIds], tool: choice.agent, model: cleanModel(choice.model),
    effort: takesEffort(choice.agent) ? choice.effort : '', prompt: choice.prompt, worktree: choice.worktree,
    ...(choice.approvals === 'yolo' ? { yolo: true } : {}),
  }
}

// The controller's own sentences for refusing a start in several projects (internal/api/project_runs.go), so the bar never
// falls back to a Project's words or a vague line.
const RUN_REFUSALS: Record<string, string> = {
  run_in_progress: 'One of those projects is still starting. Wait for it to finish, then start again.',
  invalid_selection: 'Choose 2 to 12 different projects.',
  yolo_not_allowed: 'An owner or admin can allow YOLO for this account in Settings.',
  yolo_refused: "That machine doesn't accept YOLO sessions.",
  invalid_effort: "Choose a thinking level the agent offers, or the agent's default.",
  invalid_model: "That model name isn't one reet can pass on. Use letters, digits and . _ : / @ + -, up to 100 characters, starting with a letter or digit.",
  request_id_required: 'Starting needs a request id: 16 to 128 letters, digits, hyphens or underscores.',
  invalid_prompt: `The prompt must be valid text of at most ${MAX_PROMPT_BYTES.toLocaleString('en-GB')} bytes, without control characters other than line breaks, and must not start with a dash.`,
  project_not_found: "That project isn't on this account.",
  project_rate_limited: 'Slow down a moment, then try again.',
}
const SOMETHING_CHANGED = 'Something changed. Check again.'
const PLAIN = /^[^\p{Cc}\p{Cf}\u2028\u2029]{1,300}$/u

/** The sentence for a refused start in several projects: its own words, then a launch's, then the server's sentence as sent. */
export function runRefusalText(status: number, code?: string, message?: string): string {
  if (status !== 401 && code && Object.hasOwn(RUN_REFUSALS, code)) return RUN_REFUSALS[code]
  const known = refusalText(status, code, message)
  const msg = String(message ?? '').trim()
  return known === SOMETHING_CHANGED && PLAIN.test(msg) ? msg : known
}

/** The status sheet's line: how many members the controller says started (a removed worktree's member did start), of all. */
export function startedLine(run: { members: { state: string }[] }): string {
  const started = run.members.filter(m => m.state === 'started' || m.state === 'removed').length
  return `${started} of ${run.members.length} started`
}

/** On touch the Start button is the only way to send, whatever the key. On a hardware keyboard Enter (and Ctrl+Enter or
 * Cmd+Enter) sends; Shift+Enter and Alt+Enter add a line. */
export function sendKey(e: Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'shiftKey' | 'altKey' | 'isComposing'>, touch: boolean): boolean {
  if (touch) return false
  return e.key === 'Enter' && !e.isComposing && !e.shiftKey && !e.altKey
}

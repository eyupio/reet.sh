<script lang="ts">
  import Sentence from '../Sentence.svelte'
  import { gafferTooltip } from '../gafferTooltip'
 import { chatNeedsTrust, chatTrustText, isChatTool, structuredAgent } from '../terminal/api'
  import { onMount, tick, untrack } from 'svelte'
  import { SvelteMap } from 'svelte/reactivity'
  import { shell } from '../dialogShell'
  import { UnauthorizedError, getYoloSetting, type YoloSetting } from '../api'
  import { CATALOGUE, agentChoices, effortLabel } from '../catalogue'
  import ClineMismatch from '../ClineMismatch.svelte'
  import { sourceLabel } from '../clineSource'
  import { launchSource } from '../terminal/launchOptions'
  import { createFavouriteModels } from '../favouriteModels'
  import { agentDefaults, defaultLabel, modelEfforts, modelOptions, modelStatus, recentModels, starLabel, type MachineModels, type ModelFavourite } from '../models'
  import { MAX_PROMPT_BYTES, cleanModel, holdEffort, modelSuggestions, notStartedText, refusalText, toolName, validateModel, validatePrompt } from '../agentLaunch'
  import { isWorkOrder } from '../gafferOutcome'
  import WorkOrderOffer from '../WorkOrderOffer.svelte'
  import { baseKey, baseQuestion, type BaseLaunch } from '../baseGate'
  import { afterLaunch, withoutStarted, vmFor, baseFor, inMicroVM, vmFrom, vmOnly, chatEffort, defaultTitle, effortsFor, initialChoice, keepsToWorktree, runRefusalText, sentence, startable, startedLine, summary, toCreate, toSelectionRun, withAgent, withHome, withProject, withSelection, sendKey, yoloCanStart, yoloGates,
    type LaunchChoice, type LaunchCreate, type LaunchDefaults, type SelectionRunRequest, type SentencePart } from '../launchBar'
  import { createTerminal, getFolderProject, getSelectionRun, launchProgress, KEPT_START_MS, launchUpload, listBranches, machineModels, readiness, startReadiness, refreshMachineModels, refusalSentence, retrySelectionMember, sessionHref, startSelectionRun, TerminalError,
    type BranchesResult, type FolderProject, type TerminalMachine, type TerminalPrompt, type TerminalSession } from '../terminal/api'
  import { formatImageSize, imageFiles, imagePrompt, MAX_IMAGES, MAX_IMAGE_TOTAL_BYTES, validateImage } from '../terminal/upload'
  import { rememberUpload } from '../terminal/thumbs'
  import { hostLabel, memberLine, runPending, STARTED_MEANS, type ProjectRun } from '../projects'
  import { keyboardLikelyOpen, PHONE_SCREEN, ViewportTracker, browserViewport } from '../terminal/sizing'
  import { chromeFocus } from '../shell/chrome.svelte'
  import { cloneForStart, vmGone } from '../cloneForStart'
  import { isolationRule, vmChoice, vmFullLine, yoloRule, type RunsSource } from '../vmHost'
  import SlotPicker, { type SlotOption } from './SlotPicker.svelte'
 import InlinePromptMenu from '../prompts/InlinePromptMenu.svelte'
 import PromptPicker from '../prompts/PromptPicker.svelte'
 import { PromptMenu } from '../prompts/promptMenu.svelte'
 import { suggestedAgent, suggestedOptions } from '../terminal/prompts'
 import { insertSkillPrompt } from '../skillPrompt'
  import YoloDialog from './YoloDialog.svelte'
  import LaunchRepoDialog from './LaunchRepoDialog.svelte'
  import BaseConfirm from '../home/BaseConfirm.svelte'

  // The launch bar docked at the foot of Home: "Describe the job" and a sentence whose bold words are the choices (spec: The
  // launch bar). It opens on the resolved project, account and favourite defaults (D1), never the last launch; Start sends one
  // create through the idempotent create path and opens the new session. While the request is out the bar is locked; a reply
  // that never came keeps the same request for Retry. On a phone the sentence folds into one summary line with Change, and the
  // tab bar steps aside while the prompt has the keyboard up. The prompt lives only here.
  let { projects, projectsFailed = false, machines, sessions, profile, ready, initialProject = '', selection = [], onproject, onstarted, onleavefailed, onsignedout, onaddproject, onprojectadded, onrun, onrundone, onworkchange, onworkorder }: {
    projects: FolderProject[] | undefined
    /** The projects could not be read (and none were read before): the bar says so instead of waiting silently. */
    projectsFailed?: boolean
    /** The terminal machines, with readiness and launch capabilities; undefined until read. */
    machines: TerminalMachine[] | undefined
    sessions: TerminalSession[] | undefined
    profile: LaunchDefaults
    /** The projects, sessions and profile have been read (or failed): the first choice can be made. */
    ready: boolean
    /** The project an address chose (`/?project=<id>`). */
    initialProject?: string
    /** The rail's Select choice, in rail order ([] when Select is off): two or more are the bar's projects. */
    selection?: string[]
    /** The project the sentence names now ('' for none, or several), so the rail can mark it. */
    onproject?: (id: string) => void
    /** Hands over the started session; 'leaving' when the page is opening it at another address. */
    onstarted: (session: TerminalSession) => void | 'leaving'
    /** The next page never arrived (a few seconds after 'leaving'): the page may say what started. */
    onleavefailed?: (session: TerminalSession) => void
    onsignedout?: (e: unknown) => void
    /** The project slot's *Add a project…*. */
    onaddproject?: (opener: HTMLElement) => void
    /** The project slot's *A repository from GitHub…* made or found this project: the page adds it to its list. The choice
     *  is offered only when this is given and a machine can clone from GitHub. */
    onprojectadded?: (project: FolderProject) => void | Promise<void>
    /** A start in several projects moved on (a member started): the page may read its sessions again. */
    onrun?: () => void
    /** The status sheet of a start in several projects was closed: the rail leaves Select. */
    onrundone?: () => void
    /** Whether a start is under way, so a modal holding the bar can refuse to close and forget it. */
    onworkchange?: (working: boolean) => void
    /** A pasted work order goes to Factory's review, with the one project chosen; without this it is not offered. */
    onworkorder?: (prompt: string, projectId: string) => void
  } = $props()

  const id = $props.id()
  const ADD = '\u0000add', HOME = '\u0000home:', GITHUB = '\u0000github'
  const LABELS: Record<string, string> = { agent: 'Agent', chat: 'TUI', model: 'Model', project: 'Project', machine: 'Machine', runs: 'Runs', branch: 'Branch', worktree: 'Worktree', effort: 'Thinking' }
  const LOST_TAIL = 'Check your sessions before starting another. If you discard it and start again, a second agent may start.'
  const LOST = `We didn't hear back, so the agent may have started. ${LOST_TAIL}`
  const LOST_RUN = "We didn't hear back, so the agents may have started. Check your sessions before starting again. If you discard it and start again, more agents may start."

  let choice = $state<LaunchChoice | null>(null)
  // Whether the person picked the model in this bar: an explicit model survives a project change for the same agent.
  let explicitModel = $state(false)
  let explicitEffort = $state(false)
  // The agent the person picked in the bar (a project's own default is not a pick): a saved prompt's suggested agent leaves it alone.
  let pickedAgent = ''
  // A thinking level the chat could not take, set aside so a switch back to the terminal can restore it.
  let heldEffort = ''
  // What the held level belongs to: the same agent in the same projects and machine. Any other change forgets it, whichever
  // way the project changed (the rail, an address, a removed project, a pick).
  let heldFor = ''
  // An agent picked belongs to the projects and machine it was picked for, as the held level does.
  let pickedFor = ''
  $effect(() => {
    const where = choice ? `${choice.projectIds.join('\u0000')}\u0001${choice.homeMachine}` : ''
    const key = choice ? `${where}\u0001${choice.agent}` : ''
    if (key !== heldFor) { heldFor = key; heldEffort = '' }
    if (where !== pickedFor) { pickedFor = where; pickedAgent = '' }
  })
  let busy = $state(false), leaving = $state(false), message = $state(''), failed = $state(false)
  // How long the current start has been going, so a slow machine reads as working rather than stuck.
  const working = $derived(busy || leaving)
  $effect(() => { onworkchange?.(working) })
  // The step a start is at, for the stepper. The machine reports no finer progress, so each step is one the page really observes.
  type Phase = 'prepare' | 'vm' | 'upload' | 'start' | 'open'
  let phase = $state<Phase>('prepare'), hadImages = $state(false), vmOn = $state('')
  $effect(() => { if (!working) { phase = 'prepare'; hadImages = false; vmOn = '' } })
  const steps = $derived.by(() => {
    const list: { key: Phase; label: string }[] = [{ key: 'prepare', label: 'Preparing your request' }]
    if (vmOn) list.push({ key: 'vm', label: `Starting a reet microVM on ${vmOn}` })
    if (hadImages) list.push({ key: 'upload', label: 'Sending attachments to the machine' })
    list.push({ key: 'start', label: picked.length > 1 ? 'Starting agents on your machines' : `Starting ${choice ? toolName(choice.agent) : 'the agent'} on ${operation?.kind === 'one' ? operation.host : pickedHosts[0] ?? 'your machine'}` })
    list.push({ key: 'open', label: 'Opening your session' })
    return list
  })
  // The stages the machine itself reports while it starts the agent (newer machines only; an older one reports none and
  // the step stays a single line). Read about once a second, and only a hint: the start's outcome never depends on it.
  const STAGES: Record<string, string> = { resolving: 'Checking the folder and agent', worktree: 'Preparing a git worktree', starting: 'Launching the agent', confirming: 'Confirming it is running' }
  let stages = $state<{ stage: string; at: number }[]>([])
  $effect(() => {
    if (phase !== 'start' || operation?.kind !== 'one') { stages = []; return }
    const { agentId, requestId } = operation
    const poll = new AbortController()
    const read = async () => { try { const next = await launchProgress(agentId, requestId, poll.signal); if (!poll.signal.aborted && next.length >= stages.length) stages = next } catch { /* a hint only */ } }
    void read()
    const timer = setInterval(() => void read(), 1000)
    return () => { clearInterval(timer); poll.abort() }
  })
  const stepAt = $derived(Math.max(0, steps.findIndex(step => step.key === phase)))
  let waited = $state(0)
  $effect(() => {
    if (!working) { waited = 0; return }
    const began = Date.now()
    const timer = setInterval(() => (waited = Math.floor((Date.now() - began) / 1000)), 1000)
    return () => clearInterval(timer)
  })
  const patience = $derived(waited >= 20 ? 'Still working. Slow machines can take a little longer.' : waited >= 5 ? 'This can take up to 30 seconds. Please keep this page open.' : '')
  // The one line under the headline: what the machine reports, else the patience note once a start is slow, else the step's own reassurance.
  const launchSub = $derived(phase === 'start' && stages.length ? `${STAGES[stages[stages.length - 1].stage] ?? stages[stages.length - 1].stage}…` : (phase === 'vm' ? (message && message !== `Starting a reet microVM on ${vmOn}…` ? message : 'This can take a few minutes. Please keep this page open.') : '') || patience || (phase === 'open' ? 'Nearly there.' : phase === 'upload' ? 'Large images take a moment.' : 'Hold on, this takes a few seconds.'))
  // One attempt: the request id, the run token and every field, kept while its outcome is unknown so Retry asks about the same
  // start and a lost reply can never start a second agent. Dropped only when the server has definitely answered.
  // A start in several projects keeps its one run request (request id and every field) the same way.
  let operation = $state<({ kind: 'one' } & LaunchCreate & { host: string }) | { kind: 'run'; body: SelectionRunRequest } | null>(null)
  // The account's Allow YOLO setting and the open confirmation. YOLO is never remembered by the browser.
  // Choosing YOLO in the bar enables it for the next Start; only Start starts. A project's own default is
  // preselected and confirmed when Start is pressed.
  let yoloSetting = $state<YoloSetting | null>(null), yoloOpen = $state(false), yoloFailed = $state(false)
  let yoloIntent = $state<'enable' | 'start'>('enable'), yoloConfirmed = $state(false)
  // Where a session in a saved repository would start. A launch isolated into a worktree asks its machine first; when the
  // repository's base and GitHub's differ, the sentence is shown and Start waits for a yes. A check that cannot be
  // answered (an older machine, a busy one, no reply at all) never holds the start up and is never mentioned.
  // `baseAsked` is what the open question is about and `baseYes` what was confirmed, both as `baseKey` (machine, folder,
  // base and agent): a yes is spent by the press that read it, and a start whose own key differs is asked again, so a
  // confirmation can never follow the person to another project, machine, folder or base.
  let baseOpen = $state(false), baseText = $state(''), baseHost = $state(''), baseAsked = '', baseYes = ''
  const life = new AbortController()
  let form = $state<HTMLFormElement>(), field = $state<HTMLTextAreaElement>(), startButton = $state<HTMLButtonElement>()
  // Your saved prompts: a backslash token opens them above the bar; the Prompts button opens the full picker.
  const promptMenu = new PromptMenu(() => locked || !choice)
  let promptButton = $state<HTMLButtonElement>(), promptPickerOpen = $state(false)
  function promptText(next: string, title: string, unresolved: string[], caret: number) {
    if (!choice) return
    choice = { ...choice, prompt: next }
    message = unresolved.length ? `Inserted “${title}”. ${unresolved.join(', ')} ${unresolved.length === 1 ? 'was' : 'were'} not known here, so ${unresolved.length === 1 ? 'it stays' : 'they stay'} as written.` : ''
    failed = false
    void tick().then(() => { field?.focus(); field?.setSelectionRange(caret, caret) })
  }
  // A saved prompt's suggested agent, model and effort are set as the person's own picks are, by the Start dialog's rule.
  function applyPromptSuggestions(item: TerminalPrompt) {
    if (!choice || locked) return
    const agent = suggestedAgent(item, { agent: pickedAgent === choice.agent, model: explicitModel, effort: explicitEffort }, optionsFor('agent').filter(o => !o.disabled).map(o => o.value))
    if (agent) set('agent', agent)
    const next = suggestedOptions(item, choice.agent, { model: explicitModel, effort: explicitEffort }, optionsFor('effort').map(o => o.value))
    if (next.model) set('model', next.model)
    if (next.effort) set('effort', next.effort)
  }
  function pickPrompt(result: { prompt: TerminalPrompt; text: string; unresolved: string[] }) {
    if (!choice) return
    const out = promptMenu.insert(choice.prompt, result.text, MAX_PROMPT_BYTES)
    if (!out) return
    if ('error' in out) { failed = true; message = out.error; return }
    applyPromptSuggestions(result.prompt)
    promptText(out.draft, result.prompt.title, result.unresolved, out.caret)
  }
  function usePromptFromPicker(result: { prompt: TerminalPrompt; text: string; unresolved: string[] }) {
    if (!choice) return
    const at = field?.selectionStart ?? choice.prompt.length, end = field?.selectionEnd ?? at
    const inserted = insertSkillPrompt(choice.prompt, result.text, at, end)
    if (new TextEncoder().encode(inserted.text).length > MAX_PROMPT_BYTES) { failed = true; message = `That prompt is too long for this bar. Keep it under ${MAX_PROMPT_BYTES.toLocaleString('en-GB')} bytes.`; return }
    applyPromptSuggestions(result.prompt)
    promptText(inserted.text, result.prompt.title, result.unresolved, inserted.caret)
  }
  function typedPrompt(event: Event) {
    if (!choice) return
    const input = event.currentTarget as HTMLTextAreaElement
    choice = { ...choice, prompt: input.value }; message = ''
    promptMenu.typed(input.value, input.selectionStart ?? input.value.length)
  }
  // The Sessions page's New session arrives at /#launch: the prompt takes focus once the bar is ready, and the address forgets it.
  let launchFocus = location.hash === '#launch'
  $effect(() => {
    if (!launchFocus || !choice || !field) return
    launchFocus = false
    void tick().then(() => { field?.focus(); history.replaceState(history.state, '', location.pathname + location.search) })
  })

  // The first choice: the resolved defaults (D1), then the project an address named.
  let named = ''
  $effect(() => {
    if (choice || !ready || !projects) return
    untrack(() => {
      explicitModel = false; explicitEffort = false
      const options = { machines: machines ?? [], favourites: defaults }
      let next = initialChoice(projects!, profile, options)
      const p = initialProject && projects!.find(x => x.id === initialProject)
      if (p) { next = withProject(next, p, profile, options); named = p.id }
      yoloConfirmed = false
      choice = next
    })
  })
  // If the machine list arrives after the first choice, a chat-capable choice not yet
  // toggled to a terminal becomes a chat. An explicit terminal (chat === false) stays.
  $effect(() => {
    const current = choice, all = machines
    if (!current || locked || !isChatTool(current.agent) || current.chat !== undefined) return
    const host = current.projectIds.length === 1 ? projects?.find(p => p.id === current.projectIds[0])?.host : current.homeMachine
    if (structuredAgent(all?.find(m => m.agentId === host)?.capabilities, current.agent)) {
      const next: LaunchChoice = { ...current, chat: true }
      // A default effort only the chat takes was left out while the bar could not say it would be one.
      const project = projects?.find(p => p.id === current.projectIds[0]) ?? null
      const effort = current.effort || (explicitEffort ? '' : withAgent(next, current.agent, project, profile, { machines: all, favourites: defaults }).effort)
      choice = { ...next, effort: chatEffort({ ...next, effort }, host, all) }
    }
  })
  // Favourites are a help, not a prerequisite: the bar waits for no read, and never overwrites a model the person chose.
  // The agent's own default (Account, Agents) arrives with them: a late read applies its model and effort where the
  // project names none for this agent (a chat keeps an effort only where the agent offers that level).
  $effect(() => {
    const current = choice
    if (!favouritesRead || !current || locked) return
    const favourite = defaults.find(f => f.tool === current.agent)
    if (!favourite) return
    const project = current.projectIds.length === 1 ? projects?.find(p => p.id === current.projectIds[0]) : undefined
    const host = project ? project.host : current.homeMachine
    const named = project?.defaultTool === current.agent ? project : undefined
    const model = !explicitModel && !named?.defaultModel && favourite.model ? favourite.model : current.model
    const effort = !explicitEffort && !named?.defaultEffort && favourite.effort ? chatEffort({ ...current, model, effort: favourite.effort }, host, machines ?? [], modelMachine) : current.effort
    if (model !== current.model || effort !== current.effort) choice = { ...current, model, effort }
  })
  // An effort the chosen model does not take goes back to the agent's default, once the machine's list says so.
  $effect(() => {
    const current = choice
    if (!current?.effort || locked || modelEfforts([current.effort], modelMachine, cleanModel(current.model)).length) return
    explicitEffort = false
    choice = { ...current, effort: '' }
  })
  // An address that names a project later (an old /projects/<id> link, looked up after the bar opened) chooses it once.
  $effect(() => {
    const want = initialProject
    if (!want || !choice || want === named) return
    untrack(() => {
      const p = projects?.find(x => x.id === want)
      if (!p || locked) return
      named = want
      const next = withProject(choice!, p, profile, { machines: machines ?? [], favourites: defaults, explicitModel, explicitEffort })
      if (next.agent !== choice!.agent) { explicitModel = false; explicitEffort = false }
      yoloConfirmed = false
      choice = next
    })
  })
  // A project removed while chosen: the bar falls back as a fresh open would, keeping the prompt. Not while a request is out
  // or kept: the sentence then names what that request starts (from the projects as they were), until it is answered or
  // discarded.
  $effect(() => {
    const list = projects
    if (!choice || !list || locked) return
    untrack(() => {
      if (choice!.projectIds.every(pid => list.some(p => p.id === pid))) return
      explicitModel = false; explicitEffort = false; yoloConfirmed = false
      choice = { ...initialChoice(list, profile, { machines: machines ?? [], favourites: defaults }), prompt: choice!.prompt }
    })
  })

  // Only once the bar has a choice: before that the page keeps marking the project its address named.
  $effect(() => {
    if (!choice) return
    const ids = choice.projectIds
    const named = ids.length === 1 ? ids[0] : ''
    untrack(() => onproject?.(named))
  })

  /** The rail's card (or New session here): this project in the sentence, then the prompt. */
  export function choose(project: FolderProject) {
    // Nothing changes while a start is out or kept, or before the bar's first choice: the status line says why.
    if (!choice) { hint = 'The bar is still opening. Choose the project again in a moment.'; return }
    if (locked) { hint = busy || leaving ? 'Wait for the current start to finish.' : 'Finish or discard the current start first.'; return }
    const next = withProject(choice, project, profile, { machines: machines ?? [], favourites: defaults, explicitModel, explicitEffort })
    if (next.agent !== choice.agent) { explicitModel = false; explicitEffort = false }
    yoloConfirmed = false
    choice = next
    message = ''
    void tick().then(() => field?.focus({ preventScroll: phone }))
  }
  export function focusPrompt() { field?.focus() }

  // The project slot's *A repository from GitHub…*: the machines that can clone now, and the small dialog that names one.
  // A VM is the machine of a project that is on it, never one to choose: no picker here lists one.
  const cloners = $derived((machines ?? []).filter(m => !m.parentId && !readiness(m) && !!m.capabilities?.repoClone))
  let repoOpen = $state(false)
  let repoOpener: HTMLElement | null = null
  function closeRepo() { repoOpen = false; repoOpener?.focus(); repoOpener = null }
  // The project the repository dialog made last, and what it said of it. The line stays while that project is the one
  // chosen (typing does not clear it); a start on it, or another choice, ends it.
  let made = $state<{ id: string; host: string; note: string } | undefined>()
  $effect(() => { if (made && choice && !locked && !(choice.projectIds.length === 1 && choice.projectIds[0] === made.id)) untrack(() => { made = undefined }) })
  // A new VM whose details the page could not read: there is no machine to choose, so the bar says that and no more.
  const unread = $derived(!!made && !machines?.some(m => m.agentId === made?.host))
  async function repoChosen(project: FolderProject, note = '') {
    repoOpen = false; repoOpener = null
    // A project in a new VM is chosen once the page knows its machine, so the bar names it properly and takes its agents.
    const reading = onprojectadded?.(project)
    if (reading) { hint = 'The microVM is ready. Reading its details…'; await reading }
    await tick()
    choose(project)
    if (choice?.projectIds.length === 1 && choice.projectIds[0] === project.id) made = { id: project.id, host: project.host, note }
    // The dialog asked where it runs: a repository put on the machine there is not moved into a microVM by Start.
    if (made && choice) choice = { ...choice, onMachine: true }
  }
  /**
   * Start a session in one project at once, with that project's own defaults and the prompt as it is (often empty). A
   * rail card's + and its New session here use this instead of only moving the sentence: there is no dialog and no wait
   * for a prompt.
   * A locked bar, or one that has not opened yet, says why in the bar's own status line, and the project stays in the
   * sentence so Start can be pressed by hand.
   */
  export async function startProject(project: FolderProject): Promise<boolean> {
    if (!choice) { hint = 'The bar is still opening. Choose the project again in a moment.'; return false }
    if (locked) { hint = busy || leaving ? 'Wait for the current start to finish.' : 'Finish or discard the current start first.'; return false }
    yoloConfirmed = false
    choice = withProject(choice, project, profile)
    message = ''; hint = ''
    await tick()
    if (reason !== null) { hint = reason; return false }
    await start()
    return true
  }
  // The rail's selection, in rail order: two or more projects start together; one is that project; none goes back to one.
  // It is applied whenever it changes and the bar is free, so a change made while the bar was locked (a kept request) or
  // before its first choice is applied as soon as it can be: the rail and the bar never name different projects.
  let appliedSelection = ''
  $effect(() => {
    const ids = selection, key = ids.join('\u0000')
    if (!choice || !projects || locked || key === appliedSelection) return
    untrack(() => {
      appliedSelection = key
      // The same projects (a card chosen in Select that the bar already names): nothing changes, so a refusal the bar shows
      // after a kept request stays. Only a different project set is a new start.
      const next = withSelection(choice!, ids, projects!, profile, { machines: machines ?? [], favourites: defaults, explicitModel, explicitEffort })
      if (sameProjects(next, choice!)) return
      if (next.agent !== choice!.agent) { explicitModel = false; explicitEffort = false }
      yoloConfirmed = false
      choice = next
      message = ''
    })
  })

  const sameProjects = (a: LaunchChoice, b: LaunchChoice) => a.projectIds.join('\u0000') === b.projectIds.join('\u0000') && a.homeMachine === b.homeMachine

  // The projects as they were when the current request was made, while it is out or kept.
  let keptProjects = $state<FolderProject[] | null>(null)
  const shownProjects = $derived(operation && keptProjects ? keptProjects : projects)
  const picked = $derived(choice ? choice.projectIds.map(pid => shownProjects?.find(p => p.id === pid)).filter((p): p is FolderProject => !!p) : [])
  const one = $derived(picked.length === 1 ? picked[0] : null)
  const targetId = $derived(one ? one.host : choice?.homeMachine ?? '')
  const target = $derived(machines?.find(m => m.agentId === targetId))
  // Before the machines are read, a project's saved machine name stands in for the host.
  const hostOf = (agentId: string) => hostLabel(agentId, machines, projects?.find(p => p.host === agentId)?.machine || agentId)

  // --- the machine's model list (D5) -------------------------------------------------------------------------------------
  // Favourites come from the account once; the machine list is read whenever the single target machine or agent changes. A read
  // failure only changes the picker's status line: Start and `startable` never look at a list.
  let favourites = $state<ModelFavourite[]>([])
  let efforts = $state<Record<string, string>>({})
  const defaults = $derived(agentDefaults(favourites, efforts))
  let favouritesRead = $state(false)
  let favouriteNote = $state('')
  const favs = createFavouriteModels({ signal: life.signal, list: () => favourites, setList: next => { favourites = next }, setNote: note => { favouriteNote = note }, onsignedout: e => onsignedout?.(e), apply: answer => { favourites = answer.favourites ?? []; efforts = answer.efforts ?? efforts } })
  type ModelRead = { key: string; loading: boolean; machine: MachineModels | null; error: string }
  let modelList = $state<ModelRead>({ key: '', loading: false, machine: null, error: '' })
  const pickedHosts = $derived([...new Set(picked.map(p => p.host))])
  const multiMachine = $derived(picked.length > 1 && pickedHosts.length > 1)
  const modelTargetId = $derived(picked.length > 0 ? (pickedHosts.length === 1 ? pickedHosts[0] : '') : (choice?.homeMachine ?? ''))
  const modelTarget = $derived(machines?.find(m => m.agentId === modelTargetId))
  const modelHost = $derived(modelTarget?.host ?? hostOf(modelTargetId))
  const modelKey = $derived(choice && modelTargetId ? `${modelTargetId}\u0000${choice.agent}` : '')
  const modelMachine = $derived(modelList.key === modelKey ? modelList.machine : null)
  const modelLoading = $derived(!!modelKey && modelList.key === modelKey && modelList.loading)
  const modelError = $derived(modelList.key === modelKey ? modelList.error : '')
  const modelCapable = $derived(!!modelTarget?.ready && !!modelTarget?.capabilities?.models && !modelTarget?.capabilities?.modelsOff)
  const modelStatusInfo = $derived.by(() => {
    if (!modelMachine) return modelStatus(null, modelHost)
    // The API caches the last good list; overlay the machine's current fact so an offline/off/old machine
    // does not look freshly read.
    if (modelTarget && !modelTarget.ready) return modelStatus({ ...modelMachine, state: 'offline', sentence: '' }, modelHost)
    if (modelTarget?.capabilities?.modelsOff) return modelStatus({ ...modelMachine, state: 'off', sentence: '' }, modelHost)
    if (modelTarget?.capabilities && !modelTarget.capabilities.models) return modelStatus({ ...modelMachine, state: 'update', sentence: '' }, modelHost)
    return modelStatus(modelMachine, modelHost)
  })
  const modelStatusLine = $derived.by(() => {
    if (multiMachine) return 'Models differ per machine.'
    if (!modelKey) return ''
    if (modelLoading) return `Reading ${modelHost || 'the machine'}’s models…`
    const ageWord = modelMachine?.state === 'failed' ? 'Checked' : 'Read'
    const line = [modelError || modelStatusInfo.sentence, !modelError && modelStatusInfo.age ? `${ageWord} ${modelStatusInfo.age}.` : ''].filter(Boolean).join(' ')
    return [line, favouriteNote].filter(Boolean).join(' ')
  })
  const modelStatusAction = $derived.by(() => {
    if (!modelKey || multiMachine || !modelStatusInfo.canRefresh || !modelCapable) return undefined
    return { label: 'Refresh', onclick: () => void refreshModels(), disabled: modelLoading }
  })

  function failedModels(tool: string, sentence: string, previous: MachineModels | null): MachineModels {
    return previous
      ? { ...previous, state: 'failed', sentence, checkedAt: Date.now() }
      : { tool, state: 'failed', models: [], more: false, source: '', version: '', fetchedAt: null, checkedAt: Date.now(), reason: '', sentence }
  }
  async function readModels(agentId: string, tool: string, key: string) {
    modelList = { key, loading: true, machine: modelList.key === key ? modelList.machine : null, error: '' }
    try {
      const next = await machineModels(agentId, tool, life.signal)
      if (life.signal.aborted || modelList.key !== key) return
      modelList = { key, loading: false, machine: next, error: '' }
    } catch (e) {
      if (life.signal.aborted || modelList.key !== key) return
      if (e instanceof TerminalError && e.status === 401) { onsignedout?.(new UnauthorizedError()); return }
      const sentence = `Couldn’t read ${modelHost || 'the machine'}’s models just now. Favourites and suggestions still work.`
      modelList = { key, loading: false, machine: failedModels(tool, sentence, modelList.machine), error: sentence }
    }
  }
  $effect(() => {
    const key = modelKey, agentId = modelTargetId, tool = choice?.agent ?? ''
    if (!key || !agentId || !tool) return
    if (untrack(() => modelList.key === key && (modelList.loading || modelList.machine))) return
    untrack(() => { void readModels(agentId, tool, key) })
  })
  // A machine that reconnects becomes capable again: read once on that transition, so an offline read does not
  // leave the picker stuck until the page is reloaded. A failed read still needs the person's Refresh.
  let modelWasCapable = false
  $effect(() => {
    const capable = modelCapable
    if (!capable) { modelWasCapable = false; return }
    if (modelWasCapable) return
    modelWasCapable = true
    const key = modelKey, agentId = modelTargetId, tool = choice?.agent ?? ''
    if (!key || !agentId || !tool) return
    untrack(() => {
      if (modelList.loading) return
      const current = modelList.key === key ? modelList.machine : null
      if (current && !['offline', 'update', 'off'].includes(current.state)) return
      void readModels(agentId, tool, key)
    })
  })
  async function refreshModels() {
    const key = modelKey, agentId = modelTargetId, tool = choice?.agent ?? ''
    if (!key || !agentId || !tool || modelList.loading) return
    const before = modelList.key === key ? modelList.machine : null
    modelList = { key, loading: true, machine: before, error: '' }
    try {
      const next = await refreshMachineModels(agentId, tool, life.signal)
      if (life.signal.aborted || modelList.key !== key) return
      // An offline answer keeps the last list on screen; the status line says the machine is offline.
      if (next.state === 'offline' && before) modelList = { key, loading: false, machine: { ...next, models: before.models, fetchedAt: before.fetchedAt }, error: '' }
      else modelList = { key, loading: false, machine: next, error: '' }
    } catch (e) {
      if (life.signal.aborted || modelList.key !== key) return
      if (e instanceof TerminalError && e.status === 401) { onsignedout?.(new UnauthorizedError()); return }
      const sentence = e instanceof TerminalError && e.status === 429 ? 'Slow down a moment, then try again. The last list is still here.'
        : e instanceof TerminalError && e.status === 409 ? 'Another read is already running. Try again in a moment. The last list is still here.'
        : `Couldn’t refresh ${modelHost || 'the machine'}’s models. The last list is still here.`
      modelList = { key, loading: false, machine: before, error: sentence }
    }
  }
  // The billing source this start sends (Cline): the picker offers the models it has.
  const modelSource = $derived(choice ? launchSource(choice.agent, choice.chat === true, modelTarget?.capabilities, profile.defaultClineSource ?? '') : '')
  function modelOptionsFor(): SlotOption[] {
    if (!choice) return []
    const tool = choice.agent
    return modelOptions({
      tool, current: multiMachine ? '' : cleanModel(choice.model), machine: multiMachine ? null : modelMachine,
      favourites, recent: multiMachine ? [] : recentModels(sessions ?? [], tool), suggestions: modelSuggestions(tool),
      selectedModel: multiMachine ? '' : choice.model,
      host: multiMachine ? '' : modelHost, agentName: toolName(tool), source: modelSource, sourceName: sourceLabel(modelSource),
    }).map(o => o.value === '' ? o : {
      ...o, starLabel: starLabel(tool, o.value, !!o.starred), onstar: () => { void favs.star(tool, o.value, !!o.starred) },
      defaultLabel: defaultLabel(tool, o.value, !!o.isDefault), ondefault: () => { void favs.setDefault(tool, o.value, !!o.isDefault) },
    })
  }

  // The checkout's branches, read once per folder from the machine (only for a repository on a machine that lists them).
  // 'loading' while the read is out; 'failed' after a read that failed, read again when the Branch list is next opened.
  const branchReads = new SvelteMap<string, BranchesResult | 'loading' | 'failed'>()
  const branchKey = $derived(one?.isRepo && target?.capabilities?.branches ? `${one.host}\u0000${one.dir}` : '')
  function readBranches(key: string, p: FolderProject) {
    branchReads.set(key, 'loading')
    listBranches(p.host, p.dir, undefined, life.signal).then(r => branchReads.set(key, r), e => { branchReads.set(key, 'failed'); branchError = refusalSentence(e) })
  }
  $effect(() => {
    const key = branchKey, p = one
    if (!key || !p || untrack(() => branchReads.has(key))) return
    readBranches(key, p)
  })
  const branchesRead = $derived(branchKey ? branchReads.get(branchKey) : undefined)
  const branches = $derived(branchesRead === 'loading' ? undefined : branchesRead)
  const current = $derived(branches && branches !== 'failed' ? branches.current : '')

  const parts = $derived(choice && shownProjects ? sentence(choice, shownProjects, machines ?? [], current, modelMachine) : [])
  const words = $derived(parts.filter(p => p.slot !== 'checkout'))
  // Whether Start makes a reet microVM for the one saved project chosen, and starts the session there.
  const vm = $derived(!!choice && !!shownProjects && inMicroVM(choice, shownProjects, machines ?? []))
  const vmOf = (p: FolderProject | null | undefined) => p ? vmFor(p, machines ?? []) : undefined
  // Said without opening anything: a start the machine will refuse is known before Start is pressed.
  const vmsFull = $derived(vm ? [...new Set(picked.map(p => p.host))].map(id => {
    const m = machines?.find(x => x.agentId === id)
    return m ? vmFullLine(m.host, m.capabilities?.vmHost, picked.filter(p => p.host === id).length) : ''
  }).filter(Boolean).join(' ') : '')
  const checkout = $derived(parts.find(p => p.slot === 'checkout')?.text ?? '')
  // The phone's summary line, with the project in bold as the mock-up draws it.
  const summaryParts = $derived.by(() => {
    const line = summary(words), project = words.find(p => p.slot === 'project')?.text ?? ''
    const at = project ? line.indexOf(` on ${project} at `) : -1
    return at < 0 ? { before: line, bold: '', after: '' } : { before: line.slice(0, at + 4), bold: project, after: line.slice(at + 4 + project.length) }
  })
  // A tablet's sentence is the drawing's: the model and worktree slots (with the word before each) are in the Change sheet.
  const tabletHidden = $derived(new Set(words.flatMap((p, i) => p.slot === 'model' || p.slot === 'worktree' ? [i - 1, i] : [])))
  // Why Start can't be pressed yet. Until the machines have been read nothing is checked, so nothing is sent.
  const reason = $derived(!choice || !projects ? '' : !machines ? 'Start waits until your machines have been read.' : startable(choice, projects, machines, profile))
  const locked = $derived(busy || leaving || operation !== null)
  // The trust box is the one choice that stops a Gaffer start: say so beside the box, not only in the status line.
  const trustMissing = $derived(!!choice?.chat && chatNeedsTrust(choice.agent) && choice.trust !== true)
  // Why YOLO cannot even open the dialog. A machine that refuses it is shown in the dialog instead.
  const yoloWhy = $derived.by(() => {
    if (!yoloSetting) return yoloFailed ? 'Couldn’t read the account setting. Choose YOLO to try again.' : 'Reading the account setting…'
    if (!yoloSetting.allowed) return 'An owner or admin can allow YOLO for this account in Settings.'
    const rule = yoloRule(picked.find(p => p.noYolo))
    if (rule) return rule
    const agent = choice?.agent ?? ''
    if (!agent || !CATALOGUE.find(a => a.id === agent)?.yolo) return 'This agent has no option reet can use for that.'
    return ''
  })
  const yoloGateList = $derived(choice ? yoloGates(choice, yoloSetting, projects ?? [], machines ?? []) : [])
  // Images pasted, dropped or chosen before a start. They live only in this page: each is uploaded to the
  // machine as it starts, and its path joins the opening prompt. Nothing is stored by the controller.
  type Attachment = { id: number; file: File; preview: string }
  let attachments = $state<Attachment[]>([])
  let attachmentSeq = 0
  const attachmentBytes = $derived(attachments.reduce((total, item) => total + item.file.size, 0))
  // Images need one project and a machine that accepts uploads; the reason is shown and Start waits, as for a missing default.
  const imagesReason = $derived.by(() => {
    if (!attachments.length) return ''
    if (picked.length > 1) return 'Attach images to one project at a time.'
    const m = machines?.find(x => x.agentId === targetId)
    if (!m?.capabilities) return ''
    if (!m.capabilities.uploads) return m.capabilities.uploadsOff ? 'Image uploads are off on this machine.' : 'Update reet on that machine to attach images.'
    return ''
  })
  // Why a rail card or New session here changed nothing (the bar was busy or not open yet); it goes once the bar is free.
  let hint = $state('')
  $effect(() => { if (!locked && choice) untrack(() => { hint = '' }) })
  const UNREAD = "Couldn't read your projects just now. Start waits until they have been read; Home tries again every 15 seconds."
  const VM_UNREAD = 'The microVM is ready, but its details could not be read yet. Home tries again every 15 seconds.'
  // A microVM just made that does not have the agent chosen: a whole sentence in place of "Not installed on …".
  const lacking = $derived(made && choice && target?.parentId && agentChoices(target).some(o => o.agent.id === choice!.agent && o.agent.enabled && !o.available)
    ? `The microVM is ready, but it has no ${toolName(choice.agent)}. Choose another agent to start there.` : '')
  // Images would not go with it, so none may be attached. The offer stands in for what is wrong with it as a prompt.
  const offerOrder = $derived(!!onworkorder && !!choice && !locked && !attachments.length && isWorkOrder(choice.prompt))
  const promptReason = $derived(offerOrder && choice && reason === validatePrompt(choice.agent, choice.prompt) ? '' : reason ?? '')
  const shownStatus = $derived([imagesReason, message || (!choice && projectsFailed ? UNREAD : '') || (!locked ? (unread ? VM_UNREAD : lacking || promptReason || (choice?.approvals === 'yolo' && yoloSetting ? yoloWhy : '')) : ''), !locked && !reason && vmsFull, hint, !locked && !unread && made?.note].filter(Boolean).join(' '))
  // The session's title, shown before sending (the prompt's first line).
  const titled = $derived(choice?.prompt ? defaultTitle(choice.prompt) : '')
  const promptContext = $derived({ project: one?.name, branch: choice?.branch || one?.baseBranch || '', folder: one?.dir || '', sessionTitle: titled })
  const starter = $derived(!!choice && choice.prompt === '' && !!one?.hasStarterPrompt && !locked)

  // Touch gets sheets and never sends on a key; a phone gets the one-line layout and the keyboard rule.
  let touch = $state(false), phone = $state(false), mac = $state(false)

  // --- slots -------------------------------------------------------------------------------------------------------------
  let open = $state<{ slot: string; opener: HTMLElement } | null>(null)
  let branchFilter = $state<{ text: string; result: BranchesResult | 'failed' | null } | null>(null)
  const machineFor = (agentId: string) => machines?.find(m => m.agentId === agentId)

  function optionsFor(slot: string): SlotOption[] {
    if (!choice) return []
    if (slot === 'agent') {
      const offers = target ? agentChoices(target) : CATALOGUE.map(agent => ({ agent, available: agent.enabled, reason: agent.enabled ? undefined : agent.disabledReason }))
      return offers.map(o => ({ value: o.agent.id, label: o.agent.name, disabled: !o.available, reason: o.available ? undefined : o.reason }))
    }
    if (slot === 'chat') return [{ value: 'chat', label: 'Chat' }, { value: 'terminal', label: `${toolName(choice.agent)} TUI` }]
    if (slot === 'model') return modelOptionsFor()
    if (slot === 'project') {
      const out: SlotOption[] = (projects ?? []).map(p => {
        const why = startReadiness(machineFor(p.host))
        return { value: p.id, label: p.name, detail: p.dir, group: hostLabel(p.host, machines, p.machine) || 'Machine not enrolled', disabled: !!why, reason: why || undefined }
      })
      for (const m of machines ?? []) {
        if (m.parentId) continue
        const why = readiness(m)
        out.push({ value: HOME + m.agentId, label: `Home folder on ${m.host}`, group: 'Home folder', disabled: !!why, reason: why || undefined })
      }
      if (onprojectadded && cloners.length) out.push({ value: GITHUB, label: 'A repository from GitHub…', group: ' ' })
      if (onaddproject) out.push({ value: ADD, label: 'Add a project…', group: ' ' })
      return out
    }
    if (slot === 'machine') return (machines ?? []).filter(m => !m.parentId).map(m => { const why = readiness(m); return { value: m.agentId, label: m.host, disabled: !!why, reason: why || undefined } })
    if (slot === 'runs') {
      // A machine set to VM only starts no agent on itself: the choice is shown, and why it cannot be made.
      const only = !!choice && vmOnly(choice, shownProjects ?? [], machines ?? [])
      return [{ value: 'vm', label: 'a reet microVM' }, { value: 'machine', label: 'the machine itself', disabled: only, reason: only ? isolationRule(picked.find(p => p.isolation === 'vm')) || 'This machine is set to VM only.' : undefined }]
    }
    if (slot === 'from') return vmOf(one)?.sources.map(x => ({ value: x.id, label: x.label, disabled: !!x.off, reason: x.off })) ?? []
    if (slot === 'branch') {
      const read = branchFilter?.result ?? branches
      const names = read && read !== 'failed' ? read.branches : []
      const listed = choice.branch && !names.includes(choice.branch) ? [choice.branch, ...names] : names
      return [{ value: '', label: vm ? 'the default branch' : current ? `the current branch (${current})` : 'the current branch' }, ...listed.map(b => ({ value: b, label: b }))]
    }
    if (slot === 'worktree') {
      const held = keepsToWorktree(picked)
      return [{ value: 'yes', label: 'a fresh worktree' }, { value: 'no', label: 'the checkout', disabled: !!held, reason: held && isolationRule(held) }]
    }
    if (slot === 'effort') return effortsFor(choice, picked.length > 1 ? picked.map(p => p.host) : [targetId], machines ?? [], modelMachine).map(value => ({ value, label: effortLabel(value) || 'Agent default' }))
    return []
  }
  function valueOf(slot: string): string {
    if (!choice) return ''
    if (slot === 'agent') return choice.agent
    if (slot === 'chat') return choice.chat ? 'chat' : 'terminal'
    if (slot === 'model') return cleanModel(choice.model)
    if (slot === 'project') return choice.projectIds[0] ?? (choice.homeMachine ? HOME + choice.homeMachine : '')
    if (slot === 'machine') return choice.homeMachine ?? ''
    if (slot === 'runs') return vm ? 'vm' : 'machine'
    if (slot === 'from') return one ? vmFrom(choice, one, machines ?? []) : ''
    if (slot === 'branch') return choice.branch
    if (slot === 'worktree') return choice.worktree ? 'yes' : 'no'
    if (slot === 'effort') return choice.effort
    return ''
  }
  function set(slot: string, value: string) {
    if (!choice || locked) return
    message = ''
    // A YOLO yes was given for one agent, in a chat or its terminal, in a worktree or the checkout: Start asks again.
    // Nor is one given for the machine a yes for its microVM, or the other way round.
    if (slot === 'agent' || slot === 'chat' || slot === 'worktree' || slot === 'runs' || slot === 'from') yoloConfirmed = false
    if (slot === 'agent' || slot === 'project' || slot === 'machine' || slot === 'effort') heldEffort = ''
    if (slot === 'agent') {
      const project = picked.length === 1 ? picked[0] : null
      explicitModel = false; explicitEffort = false
      choice = withAgent(choice, value, project, profile, { machines: machines ?? [], favourites: defaults })
      pickedAgent = choice.agent
    } else if (slot === 'chat') {
      const next: LaunchChoice = { ...choice, chat: value === 'chat' }
      const host = picked.length === 1 ? picked[0].host : choice.homeMachine
      // A level the chat cannot take is held, and the terminal gets it back.
      const kept = holdEffort(heldEffort, choice.effort, next.chat === true, effortsFor(next, [host], machines ?? [], modelMachine))
      heldEffort = kept.held
      choice = { ...next, effort: kept.effort }
    }
    else if (slot === 'model') { explicitModel = true; choice = { ...choice, model: value } }
    else if (slot === 'project') {
      if (value === ADD) { const opener = open?.opener; if (opener) onaddproject?.(opener); return }
      if (value === GITHUB) { repoOpener = open?.opener ?? null; repoOpen = true; return }
      if (value.startsWith(HOME)) { yoloConfirmed = false; choice = withHome(choice, value.slice(HOME.length), profile, { machines: machines ?? [], favourites: defaults, explicitModel, explicitEffort }); return }
      const p = projects?.find(x => x.id === value)
      if (p) {
        const next = withProject(choice, p, profile, { machines: machines ?? [], favourites: defaults, explicitModel, explicitEffort })
        if (next.agent !== choice.agent) { explicitModel = false; explicitEffort = false }
        yoloConfirmed = false
        choice = next
      }
    } else if (slot === 'machine') { yoloConfirmed = false; choice = withHome(choice, value, profile, { machines: machines ?? [], favourites: defaults, explicitModel, explicitEffort }) }
    else if (slot === 'runs') choice = { ...choice, onMachine: value === 'machine' }
    else if (slot === 'from') choice = { ...choice, from: value as RunsSource }
    else if (slot === 'branch') choice = { ...choice, branch: value }
    else if (slot === 'worktree') choice = { ...choice, worktree: value === 'yes' }
    else if (slot === 'effort') { explicitEffort = true; choice = { ...choice, effort: value as LaunchChoice['effort'] } }
  }
  function openSlot(slot: string, opener: HTMLElement) {
    if (locked) return
    branchFilter = null
    if (slot === 'branch' && branchKey && one && branchReads.get(branchKey) === 'failed') readBranches(branchKey, one)
    open = open?.slot === slot ? null : { slot, opener }
  }
  // The branch list is filtered by the machine (it lists at most 200).
  function filterBranches(text: string) {
    const p = one
    if (!p) return
    if (!text) { branchFilter = null; return }
    branchFilter = { text, result: null }
    listBranches(p.host, p.dir, text, life.signal).then(r => { if (branchFilter?.text === text) branchFilter = { text, result: r } },
      e => { if (branchFilter?.text === text) { branchFilter = { text, result: 'failed' }; branchError = refusalSentence(e) } })
  }
  let branchError = $state('')
  const pickerStatus = $derived(open?.slot === 'runs' ? (vm ? `${(one ? vmOf(one)?.line : vmChoice(target, { repo: 'github', folder: true })?.line) ?? ''} Once its sessions are done reet destroys it, with anything in it that isn't on GitHub.` : `Runs on ${target?.host ?? 'the machine'} itself.`)
    : open?.slot !== 'branch' ? '' : (branchFilter ? branchFilter.result === null : branchesRead === 'loading') ? 'Reading branches…'
    : (branchFilter?.result ?? branches) === 'failed' ? branchError || "Couldn't read the branches just now." : !target?.capabilities?.branches ? 'Update reet on that machine to list its branches.' : '')
  // The machine follows its project (R18); with several projects the projects come from the rail and each keeps its own base.
  const slotButton = (part: SentencePart) => part.slot !== '' && part.slot !== 'checkout' && (part.slot !== 'machine' || !!choice?.homeMachine && picked.length === 0)
    && (picked.length < 2 || (part.slot !== 'project' && part.slot !== 'branch'))

  // A finger-sized slot (44 px on touch) keeps the sentence's spacing: the extra width hangs into the gaps beside the word
  // (negative side margins), so short words are not pushed apart.
  function hit(node: HTMLElement) {
    const word = node.firstElementChild as HTMLElement | null
    const fit = () => {
      if (!word) return
      const extra = Math.min(0, (word.getBoundingClientRect().width - (parseFloat(getComputedStyle(node).minWidth) || 0)) / 2)
      node.style.marginInline = extra ? `${extra}px` : ''
    }
    const watch = new ResizeObserver(fit)
    if (word) watch.observe(word)
    watch.observe(node)
    fit()
    return { destroy() { watch.disconnect() } }
  }

  // --- the phone's Change sheet ------------------------------------------------------------------------------------------
  let changing = $state(false), changeButton: HTMLElement | null = null, changeDialog = $state<HTMLDialogElement>()
  async function openChange(opener: HTMLElement) {
    if (locked) return
    changeButton = opener
    changing = true
    await tick()
    changeDialog?.showModal()
    changeDialog?.querySelector<HTMLElement>('.row')?.focus()
  }
  // Escape, Close and Done always close it, and a list opened from it with it.
  function closeChange() {
    open = null; branchFilter = null
    changeDialog?.close()
    changing = false
    changeButton?.focus()
  }

  // --- prompt ------------------------------------------------------------------------------------------------------------
  function imageRefusal(reason: 'type' | 'size' | 'empty'): string {
    if (reason === 'empty') return 'That image is empty.'
    if (reason === 'size') return 'That image is larger than 5 MiB.'
    return 'Attach a PNG, JPEG, GIF or WebP image.'
  }
  function addImages(files: File[]) {
    if (locked || !files.length) return
    const accepted: Attachment[] = [], reasons: string[] = []
    let count = attachments.length, bytes = attachmentBytes
    for (const file of files) {
      if (count >= MAX_IMAGES) { reasons.push(`Attach at most ${MAX_IMAGES} images.`); break }
      if (bytes + file.size > MAX_IMAGE_TOTAL_BYTES) { reasons.push('Those images are larger than 50 MiB together.'); break }
      const check = validateImage({ type: file.type, size: file.size })
      if (!check.ok) { reasons.push(imageRefusal(check.reason)); continue }
      accepted.push({ id: ++attachmentSeq, file, preview: URL.createObjectURL(file) })
      count++
      bytes += file.size
    }
    if (accepted.length) attachments = [...attachments, ...accepted]
    message = reasons.length === 1 ? reasons[0] : reasons.length ? `${reasons.length} images were refused. ${reasons[0]}` : ''
    failed = reasons.length > 0
  }
  function removeImage(id: number) {
    const item = attachments.find(x => x.id === id)
    if (item) URL.revokeObjectURL(item.preview)
    attachments = attachments.filter(x => x.id !== id)
    message = ''
  }
  function clearImages() {
    for (const item of attachments) URL.revokeObjectURL(item.preview)
    attachments = []
  }
  function pasted(event: ClipboardEvent) {
    const files = imageFiles(event.clipboardData?.items)
    if (!files.length) return
    event.preventDefault()
    addImages(files)
  }
  function dropped(event: DragEvent) {
    const files = imageFiles(event.dataTransfer?.items)
    if (!files.length) return
    event.preventDefault()
    addImages(files)
  }
  function dragOver(event: DragEvent) {
    const types = Array.from(event.dataTransfer?.types ?? [])
    if (!types.includes('Files')) return
    event.preventDefault()
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy'
  }
  async function useStarter() {
    const p = one
    if (!p || !choice) return
    try {
      const full = await getFolderProject(p.id, life.signal)
      if (!choice || choice.projectIds[0] !== p.id || choice.prompt !== '') return
      choice = { ...choice, prompt: full.starterPrompt ?? '' }
      message = ''
      await tick()
      field?.focus()
    } catch (e) {
      if (e instanceof TerminalError && e.status === 401) { onsignedout?.(new UnauthorizedError()); return }
      failed = true; message = refusalSentence(e)
    }
  }
  function keydown(event: KeyboardEvent) {
    if (promptMenu.keys(event)) return
    if (!sendKey(event, touch)) return
    event.preventDefault()
    void start()
  }

  // --- start -------------------------------------------------------------------------------------------------------------
  // A refusal the server gave for certain: nothing started, so the person may change the choices and start again.
  const definite = (e: unknown) => e instanceof TerminalError && [400, 401, 403, 404, 409, 422].includes(e.status)
  async function start(): Promise<void> {
    if (busy || leaving || !choice || !projects || life.signal.aborted) return
    if (!operation && choice.approvals === 'yolo' && yoloWhy) {
      if (yoloFailed) void loadYolo()
      // A rail card's + can reach Start without the button, so the reason is said here too.
      failed = true; message = yoloWhy
      return
    }
    // A microVM is made first and the session starts in its clone, so nothing here is asked of the machine's folder, and
    // a YOLO yes is taken first, for the new microVM, and kept as the bar moves to it.
    if (!operation && vm && picked.length) {
      if (reason !== null) return
      if (imagesReason) { failed = true; message = imagesReason; return }
      if (choice.approvals === 'yolo' && !yoloConfirmed) { yoloIntent = 'start'; yoloOpen = true; return }
      if (one) return startInVM(one)
      return startEachInVM(picked)
    }
    if (!operation && choice.approvals === 'yolo' && !yoloConfirmed) {
      // A project's default YOLO still needs this launch's confirmation; the dialog's button starts it.
      yoloIntent = 'start'
      yoloOpen = true
      return
    }
    if (!operation) {
      // The yes belongs to this press: it is taken and let go here, before anything can bail, so nothing that happens
      // next (a machine that stopped taking sessions, a project list that reloaded) can spend it on another start.
      const yes = baseYes; baseYes = ''
      if (reason !== null) return
      if (imagesReason) { failed = true; message = imagesReason; return }
      if (one) {
        const asking: BaseLaunch = { tool: choice.agent, dir: one.dir, base: baseFor(choice, one, profile) }
        if (yes !== baseKey(one.host, asking)) {
          // Asked before anything is built or uploaded, so a no leaves nothing behind. The dialog's button starts it.
          const asked = await askWhereItStarts(one, asking)
          if (life.signal.aborted || asked || !choice || !projects) return
        }
      }
      keptProjects = [...projects]
      if (picked.length > 1) operation = { kind: 'run', body: toSelectionRun(choice, crypto.randomUUID()) }
      else {
        const held = madeFor(one!.id)
        const req = toCreate(choice, one, held?.requestId ?? crypto.randomUUID(), held?.token ?? crypto.randomUUID().replaceAll('-', ''), profile, machines?.find(m => m.agentId === one!.host)?.capabilities)
        if (attachments.length) {
          // The image goes to the machine before the session exists; its path joins the opening prompt.
          busy = true; phase = 'upload'; hadImages = true; failed = false
          const files = attachments.map(item => item.file)
          const references: string[] = []
          try {
            for (let i = 0; i < files.length; i++) {
              message = files.length === 1 ? 'Attaching the image…' : `Attaching image ${i + 1} of ${files.length}…`
              const uploaded = await launchUpload(req.agentId, files[i], life.signal)
              rememberUpload(files[i], files[i].name, uploaded.path, uploaded.reference)
              references.push(uploaded.reference)
            }
          } catch (e) {
            busy = false
            if (life.signal.aborted) return
            if (e instanceof TerminalError && e.status === 401) { onsignedout?.(new UnauthorizedError()); return }
            failed = true
            message = `Couldn't attach that image. ${refusalSentence(e)}`
            return
          }
          if (life.signal.aborted) return
          req.launch.prompt = imagePrompt(req.launch.prompt ?? '', references)
        }
        operation = { kind: 'one', ...req, host: hostOf(req.agentId) }
      }
    }
    if (operation.kind === 'run') return startRun(operation.body)
    const op = operation
    busy = true; phase = 'start'; failed = false
    const asleep = !!machineFor(op.agentId)?.kept
    message = asleep ? `Starting ${op.host} again, then ${toolName(op.launch.tool)}… This can take a few minutes.` : `Starting ${toolName(op.launch.tool)} on ${op.host}…`
    try {
      const session = await createTerminal(op.agentId, op.requestId, op.title, 100, 30, AbortSignal.any([life.signal, AbortSignal.timeout(asleep ? KEPT_START_MS : op.launch.structured ? 60000 : 15000)]), op.launch)
      if (life.signal.aborted) return
      // Answered, but the machine did not start it: nothing is running, so this request is done and the next Start is a new one.
      const notStarted = notStartedText(session.state)
      // Answered and recorded as ended, so that request is done: the next Start is a new one, in the same microVM.
      if (notStarted) { redraw(op.launch.projectId ?? ''); operation = null; failed = true; message = notStarted; return }
      operation = null
      forgetMade(op.launch.projectId ?? '')
      clearImages()
      // A later start in one project: the older run's Show run status goes.
      lastRun = null; clearTimeout(lastPoll)
      const next = afterLaunch(choice!)
      made = undefined
      if (onstarted(session) === 'leaving') {
        // The page is going to the session: stay locked so nothing is pressed again before the next page arrives.
        phase = 'open'; leaving = true
        message = `Opening ${session.title}…`
        leave(session, next)
        return
      }
      choice = next; yoloConfirmed = false; message = ''
    } catch (e) {
      if (life.signal.aborted) return
      failed = true
      if (definite(e)) {
        const err = e as TerminalError
        // A microVM that is gone is not asked for again: the next Start makes a fresh one.
        if (vmGone(err)) forgetMade(op.launch.projectId ?? '')
        else redraw(op.launch.projectId ?? '')
        operation = null
        message = refusalText(err.status, err.code, err.message)
        if (err.status === 401) onsignedout?.(new UnauthorizedError())
      } else {
        message = e instanceof TerminalError && e.status === 503 ? `${refusalText(503)} ${LOST_TAIL}` : LOST
      }
    } finally {
      busy = false
      if (!leaving && !life.signal.aborted) void tick().then(() => (operation ? startButton : field)?.focus())
    }
  }
  // The microVM made for each saved project (by its id), with the request its session is started by: a Start after a failure
  // reuses both, so it makes no second microVM and asks the machine about the same session. Gone once that session starts.
  const vmMade = new Map<string, { project: FolderProject; requestId: string; token: string }>()
  // The machine says the microVM or its project is gone (destroyed, cannot wake, project unknown). A 403 is not: it is also sent
  // for refusals the user can fix (YOLO not allowed, remote terminals off), and forgetting would make a second microVM.
  const redraw = (vmProjectId: string) => { const m = madeFor(vmProjectId); if (m) { m.requestId = crypto.randomUUID(); m.token = crypto.randomUUID().replaceAll('-', '') } }
  const forgetMade = (vmProjectId: string) => { for (const [saved, m] of vmMade) if (m.project.id === vmProjectId) vmMade.delete(saved) }
  const madeFor = (vmProjectId: string) => [...vmMade.values()].find(m => m.project.id === vmProjectId)
  async function vmProjectFor(p: FolderProject, was: LaunchChoice, onwaiting: (line: string) => void): Promise<{ made: NonNullable<ReturnType<typeof madeFor>>; withoutSkills?: boolean } | Exclude<Awaited<ReturnType<typeof cloneForStart>>, { project: FolderProject }>> {
    const held = vmMade.get(p.id)
    if (held) return { made: held }
    const ready = await cloneForStart(p.host, hostOf(p.host), p.origin || p.remote || '', projects ?? [], life.signal, { vm: true, like: p.id, from: vmFrom(was, p, machines ?? []), onwaiting })
    if (!('project' in ready)) return ready
    const made = { project: ready.project, requestId: crypto.randomUUID(), token: crypto.randomUUID().replaceAll('-', '') }
    vmMade.set(p.id, made)
    return { made, ...(ready.withoutSkills ? { withoutSkills: true } : {}) }
  }
  /**
   * Start in a reet microVM: the machine makes one and clones the saved project's repository there, with that project's
   * settings, and the session starts in that clone with what the sentence said. The bar stays busy from the press until
   * the microVM's project is the one chosen, so a second press cannot make a second microVM.
   */
  async function startInVM(saved: FolderProject): Promise<void> {
    const was = choice!, host = hostOf(saved.host)
    busy = true; vmOn = host; phase = 'vm'; failed = false; made = undefined
    message = `Starting a reet microVM on ${host}…`
    const got = await vmProjectFor(saved, was, line => { if (!life.signal.aborted) message = line })
    if (life.signal.aborted) return
    if (!('made' in got)) {
      busy = false
      if ('signedout' in got) { onsignedout?.(new UnauthorizedError()); return }
      failed = true; message = got.sentence
      void tick().then(() => field?.focus())
      return
    }
    const ready = { project: got.made.project, withoutSkills: got.withoutSkills }
    // The microVM is chosen once the page knows its machine, so the bar names it and takes its agents.
    const reading = onprojectadded?.(ready.project)
    if (reading) { message = 'The microVM is ready. Reading its details…'; await reading }
    await tick()
    if (life.signal.aborted) return
    busy = false; message = ''
    const byHand = { model: explicitModel, effort: explicitEffort }, yes = yoloConfirmed
    choose(ready.project)
    if (!(choice?.projectIds.length === 1 && choice.projectIds[0] === ready.project.id)) return
    // What the sentence said is what starts: the agent, its model and thinking (a favourite never replaces one picked by
    // hand), and the branch, where none is the repository's own default. A YOLO yes was given for this microVM.
    explicitModel = byHand.model; explicitEffort = byHand.effort
    choice = { ...choice, agent: was.agent, model: was.model, effort: was.effort, chat: was.chat, branch: was.branch, worktree: true, approvals: was.approvals }
    yoloConfirmed = yes && was.approvals === 'yolo'
    made = { id: ready.project.id, host: ready.project.host, note: ready.withoutSkills ? 'The microVM is ready, but its skills had not arrived. Start to carry on without them.' : '' }
    // A microVM the page cannot read yet, one without that agent (`lacking` says so; never another agent), or one without
    // its skills: the bar says so and waits.
    if (unread || reason !== null || ready.withoutSkills) return
    return start()
  }
  /**
   * Start each chosen project in a reet microVM of its own, one after another: the machine makes the VM, gets the project's
   * code there, and the session starts in it with what the sentence said. A project that fails is named with its sentence
   * and the rest go on; the bar's choice keeps only the projects that did not start, or is cleared as a launch when all did.
   */
  async function startEachInVM(saved: FolderProject[]): Promise<void> {
    const was = choice!
    const failures: string[] = []
    const startedIds: string[] = []
    busy = true; phase = 'vm'; failed = false; made = undefined
    for (const [i, p] of saved.entries()) {
      const host = hostOf(p.host)
      vmOn = host; message = `Starting a reet microVM for ${p.name} (${i + 1} of ${saved.length})…`
      const got = await vmProjectFor(p, was, line => { if (!life.signal.aborted) message = `${p.name} (${i + 1} of ${saved.length}): ${line}` })
      if (life.signal.aborted) return
      if ('signedout' in got) { busy = false; onsignedout?.(new UnauthorizedError()); return }
      if (!('made' in got)) { failures.push(`${p.name}: ${got.sentence}`); continue }
      const held = got.made, ready = { project: held.project }
      try {
        await onprojectadded?.(ready.project)
        // Each project starts from its own default branch, and a copy has no worktree (toCreate sends none for it).
        const req = toCreate({ ...was, projectIds: [ready.project.id], branch: '', worktree: true }, ready.project, held.requestId, held.token, profile)
        const session = await createTerminal(req.agentId, req.requestId, req.title, 100, 30, AbortSignal.any([life.signal, AbortSignal.timeout(15000)]), req.launch)
        if (life.signal.aborted) return
        // Answered, but the machine did not start it: that request is done, and the next Start tries again in the same microVM.
        const notStarted = notStartedText(session.state)
        if (notStarted) { redraw(held.project.id); failures.push(`${p.name}: ${notStarted}`); continue }
        startedIds.push(p.id); vmMade.delete(p.id)
      } catch (e) {
        if (life.signal.aborted) return
        if (e instanceof TerminalError && e.status === 401) { busy = false; onsignedout?.(new UnauthorizedError()); return }
        // A refusal for certain ends that request; a lost reply keeps it, as the session may have started.
        if (definite(e)) { if (vmGone(e)) vmMade.delete(p.id); else redraw(held.project.id) }
        failures.push(`${p.name}: ${refusalSentence(e)}`)
      }
    }
    busy = false
    const started = startedIds.length
    if (started) onrun?.()
    // What started is not started again: the next Start is for the rest, and asks again before YOLO.
    if (failures.length) { choice = withoutStarted(was, startedIds); yoloConfirmed = false; failed = true; message = `${started ? `Started ${started} of ${saved.length} sessions. ` : ''}${failures.join(' ')}`; return }
    choice = afterLaunch(was); yoloConfirmed = false
    message = `Started ${started} ${started === 1 ? 'session' : 'sessions'}.`
  }
  // --- start in several projects ------------------------------------------------------------------------------------------
  // One request makes the run; the controller starts its members (2 at a time, 1 per machine) and the sheet reads the run
  // until none is waiting. "Started" counts only what the controller says started.
  let run = $state<ProjectRun | null>(null), runDialog = $state<HTMLDialogElement>(), runNote = $state('')
  const retrying = new SvelteMap<number, string>()
  // The last run, kept after its sheet closes while a member waits or failed, so Show run status brings it back.
  let lastRun = $state<ProjectRun | null>(null)
  const runOpen = $derived(!run && !!lastRun && lastRun.members.some(m => m.state === 'pending' || m.state === 'failed'))
  async function reopenRun() {
    const id = lastRun?.id
    if (!id) return
    let next = lastRun!
    try { next = await getSelectionRun(id, life.signal) } catch (e) {
      if (e instanceof TerminalError && e.status === 401) { onsignedout?.(new UnauthorizedError()); return }
    }
    if (life.signal.aborted) return
    await showRun(next)
  }
  let poll: ReturnType<typeof setTimeout> | undefined, startedSeen = 0
  async function startRun(body: SelectionRunRequest) {
    busy = true; phase = 'start'; failed = false
    message = `Starting ${toolName(body.tool)} in ${body.projectIds.length} projects…`
    try {
      const answer = await startSelectionRun(body, AbortSignal.any([life.signal, AbortSignal.timeout(15000)]))
      if (life.signal.aborted) return
      operation = null
      choice = afterLaunch(choice!)
      message = ''
      await showRun(answer)
    } catch (e) {
      if (life.signal.aborted) return
      failed = true
      if (e instanceof TerminalError && e.status === 429) {
        // Refused for speed before anything was made: nothing started, and the same request is kept for the retry.
        message = runRefusalText(e.status, e.code, e.message)
      } else if (definite(e)) {
        const err = e as TerminalError
        operation = null
        message = runRefusalText(err.status, err.code, err.message)
        if (err.status === 401) onsignedout?.(new UnauthorizedError())
      } else message = LOST_RUN
    } finally {
      busy = false
      if (!run && !life.signal.aborted) void tick().then(() => (operation ? startButton : field)?.focus())
    }
  }
  async function showRun(next: ProjectRun) {
    clearTimeout(lastPoll)
    run = next; runNote = ''; startedSeen = 0
    noteStarted(next)
    await tick()
    runDialog?.showModal()
    runDialog?.querySelector<HTMLElement>('[data-shell-close]')?.focus()
    follow()
  }
  function noteStarted(next: ProjectRun) {
    const n = next.members.filter(m => m.state === 'started').length
    if (n > startedSeen) onrun?.()
    startedSeen = n
  }
  const RUN_GONE = "reet no longer has this start, so it can't say more. Your sessions list shows what started."
  // The run is read again every 1.5 seconds while a member waits to start; a read that fails is tried again, except when the
  // server no longer has the run.
  function follow() {
    clearTimeout(poll)
    if (!run || !runPending(run)) return
    const id = run.id
    poll = setTimeout(async () => {
      try {
        const next = await getSelectionRun(id, life.signal)
        if (run?.id !== id) return
        run = next; runNote = ''
        noteStarted(next)
      } catch (e) {
        if (life.signal.aborted || run?.id !== id) return
        if (e instanceof TerminalError && e.status === 401) { onsignedout?.(new UnauthorizedError()); return }
        // The server no longer has this start: reading it again cannot help.
        if (e instanceof TerminalError && e.status === 404) { runNote = RUN_GONE; return }
        runNote = "Couldn't read the start just now. Trying again."
      }
      follow()
    }, 1500)
  }
  async function retryMember(position: number) {
    if (!run || retrying.has(position)) return
    const id = run.id
    retrying.set(position, '')
    try {
      const next = await retrySelectionMember(id, position, life.signal)
      if (run?.id !== id) return
      run = next
      retrying.delete(position)
    } catch (e) {
      if (life.signal.aborted || run?.id !== id) return
      // Another retry (or the controller) already moved it on (409 not_failed): read the run as it is. Any other refusal is
      // said beside the member.
      if (e instanceof TerminalError && e.status === 409 && e.code === 'not_failed') { retrying.delete(position); try { run = await getSelectionRun(id, life.signal) } catch { /* the next read says */ } }
      else retrying.set(position, refusalSentence(e))
    }
    follow()
  }
  // A run closed while a member waits is still read (every 3 seconds) so Show run status goes once every member has started.
  let lastPoll: ReturnType<typeof setTimeout> | undefined
  function followLast() {
    clearTimeout(lastPoll)
    if (!lastRun || run || !runPending(lastRun)) return
    const id = lastRun.id
    lastPoll = setTimeout(async () => {
      try {
        const next = await getSelectionRun(id, life.signal)
        if (lastRun?.id !== id || run) return
        lastRun = next
        noteStarted(next)
      } catch (e) {
        if (life.signal.aborted || lastRun?.id !== id) return
        if (e instanceof TerminalError && e.status === 401) { onsignedout?.(new UnauthorizedError()); return }
        if (e instanceof TerminalError && e.status === 404) { lastRun = null; return }
      }
      followLast()
    }, 3000)
  }
  function closeRun() {
    clearTimeout(poll)
    runDialog?.close()
    lastRun = run
    run = null; retrying.clear()
    followLast()
    onrundone?.()
    void tick().then(() => field?.focus())
  }

  function discard() {
    if (busy) return
    operation = null; message = ''; failed = false
    void tick().then(() => field?.focus())
  }

  // While the page is leaving: if it never goes, let go after a few seconds and say what started; if the browser brings the
  // page back from its cache on Back, unlock at once. Once the page has gone (pagehide), the timer stops.
  const LEAVE_MS = 5000
  let stopLeaving = () => {}
  function leave(session: TerminalSession, next: LaunchChoice) {
    const failedLeave = onleavefailed
    const done = () => { clearTimeout(timer); removeEventListener('pagehide', gone); removeEventListener('pageshow', back); stopLeaving = () => {} }
    const unlock = () => { leaving = false; choice = next; message = '' }
    const letGo = () => { done(); unlock(); failedLeave?.(session) }
    const gone = () => clearTimeout(timer)
    const back = (e: PageTransitionEvent) => { if (!e.persisted) return; done(); unlock() }
    const timer = setTimeout(letGo, LEAVE_MS)
    addEventListener('pagehide', gone)
    addEventListener('pageshow', back)
    stopLeaving = done
  }

  // --- the phone keyboard ------------------------------------------------------------------------------------------------
  // While the prompt has the keyboard up on a phone, the bar sits on the keyboard's top edge (the tab bar has stepped aside).
  let focused = $state(false), lift = $state(0)
  const tracker = new ViewportTracker()
  let frame = 0
  function measureKeyboard() {
    cancelAnimationFrame(frame)
    frame = requestAnimationFrame(() => {
      const reading = browserViewport()
      const usable = tracker.read(reading)
      const open = keyboardLikelyOpen(usable.shrink, { coarse: touch, narrow: phone, editing: focused, scale: reading.visual?.scale ?? 1 })
      lift = open && reading.visual ? Math.max(0, reading.innerHeight - reading.visual.offsetTop - reading.visual.height) : 0
    })
  }
  $effect(() => {
    const on = focused && phone
    chromeFocus.launch = on
    measureKeyboard()
    return () => { chromeFocus.launch = false }
  })

  // The docked bar must never hide the control that has focus (WCAG 2.4.11): the page keeps that much room at its foot when it
  // scrolls something into view. Only while the bar is on the page.
  $effect(() => {
    const bar = form
    if (!bar) return
    // The docked thing may be the bar itself, or the sticky Quick launch section that holds it.
    // That section exists before it is opened, so it is watched from the start, not looked up once.
    const details = bar.closest<HTMLDetailsElement>('details.quick-launch')
    const root = document.documentElement
    const fit = () => {
      const dock = details && details.open ? details : bar
      if (dock.getClientRects().length === 0) { root.style.removeProperty('scroll-padding-bottom'); return }
      const below = parseFloat(getComputedStyle(dock).bottom) || 0
      root.style.scrollPaddingBottom = `${Math.ceil(dock.getBoundingClientRect().height + below + 8)}px`
    }
    const watch = new ResizeObserver(fit)
    watch.observe(bar)
    if (details) { watch.observe(details); details.addEventListener('toggle', fit) }
    addEventListener('resize', fit)
    fit()
    return () => {
      watch.disconnect(); removeEventListener('resize', fit)
      if (details) details.removeEventListener('toggle', fit)
      root.style.removeProperty('scroll-padding-bottom')
    }
  })

  async function loadYolo() {
    yoloFailed = false
    try { yoloSetting = await getYoloSetting() } catch { yoloSetting = null; yoloFailed = true }
  }

  /**
   * Asks the machine where a worktree for this project would start and, when that is worth saying, opens the
   * confirmation. True means the person has been asked, so nothing is started yet. A machine that cannot answer (an
   * older one, a busy one, a refusal, no reply within ten seconds) is never mentioned and never holds the start up.
   */
  async function askWhereItStarts(project: FolderProject, launch: BaseLaunch): Promise<boolean> {
    const host = hostOf(project.host)
    busy = true; phase = 'prepare'; failed = false
    message = `Checking where this starts on ${host}…`
    try {
      const say = await baseQuestion(project.host, host, launch, project, life.signal)
      if (life.signal.aborted) return true
      if (say) { baseText = say; baseHost = host; baseAsked = baseKey(project.host, launch); baseOpen = true; return true }
    } finally { busy = false; message = '' }
    return false
  }
  function cancelBase() {
    baseOpen = false; baseText = ''; baseAsked = ''
    void tick().then(() => startButton?.focus())
  }
  async function confirmBase() {
    // The yes is for exactly what was asked about, and for the press that follows it.
    baseOpen = false; baseText = ''; baseYes = baseAsked; baseAsked = ''
    await tick()
    await start()
  }
  function openYolo() {
    if (yoloFailed) { void loadYolo(); return }
    if (!choice || locked || yoloWhy) return
    // The dialog decides; the radio stays on Ask me until the person confirms they want YOLO enabled.
    yoloIntent = 'enable'
    choice = { ...choice, approvals: 'ask' }
    yoloOpen = true
  }
  function cancelYolo() {
    yoloOpen = false
    if (yoloIntent === 'enable' && choice) choice = { ...choice, approvals: 'ask' }
  }
  async function confirmYolo() {
    if (!choice || !yoloCanStart(yoloGateList)) return
    const starting = yoloIntent === 'start'
    choice = { ...choice, approvals: 'yolo' }
    yoloConfirmed = true
    yoloOpen = false
    await tick()
    if (starting) await start()
    else field?.focus()
  }

  onMount(() => {
    void favs.load().then(read => { if (read) favouritesRead = true })
    void loadYolo()
    const coarse = matchMedia('(pointer: coarse)'), narrow = matchMedia(PHONE_SCREEN)
    const read = () => { touch = coarse.matches; phone = narrow.matches; measureKeyboard() }
    read()
    mac = /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent)
    coarse.addEventListener('change', read); narrow.addEventListener('change', read)
    const vv = window.visualViewport
    addEventListener('resize', measureKeyboard)
    vv?.addEventListener('resize', measureKeyboard)
    vv?.addEventListener('scroll', measureKeyboard)
    return () => {
      for (const item of attachments) URL.revokeObjectURL(item.preview)
      stopLeaving(); life.abort(); cancelAnimationFrame(frame); clearTimeout(poll); clearTimeout(lastPoll)
      coarse.removeEventListener('change', read); narrow.removeEventListener('change', read)
      removeEventListener('resize', measureKeyboard); vv?.removeEventListener('resize', measureKeyboard); vv?.removeEventListener('scroll', measureKeyboard)
      chromeFocus.launch = false
    }
  })
</script>

{#snippet mismatch()}
  {#if choice && !multiMachine}<ClineMismatch list={modelMachine} source={modelSource} model={cleanModel(choice.model)} disabled={locked} onuse={model => set('model', model)} />{/if}
{/snippet}

<!-- YOLO's reason: a tooltip in the bar, where the line has no room, and a visible line in the Change sheet. -->
{#snippet approvals(name: string, shown = false)}
  <div class="approvals" role="radiogroup" aria-label="Approvals">
    <span class="lead" aria-hidden="true">Approvals</span>
    <span class="segments">
      <label class:on={choice?.approvals !== 'yolo'}><input type="radio" name={name} value="ask" checked={choice?.approvals !== 'yolo'} onchange={() => { if (choice) { yoloConfirmed = false; choice = { ...choice, approvals: 'ask' } } }} />Ask me</label>
      <label class:on={choice?.approvals === 'yolo'} class:off={!!yoloWhy} title={yoloWhy || 'Start only after a confirmation.'}>
        <input type="radio" name={name} value="yolo" checked={choice?.approvals === 'yolo'} disabled={locked || (!!yoloWhy && !yoloFailed)} onclick={(event) => { event.preventDefault(); openYolo() }} onchange={(event) => { (event.currentTarget as HTMLInputElement).checked = false; openYolo() }} aria-describedby={`${id}-${name}-why`} />YOLO
      </label>
    </span>
    <span class={shown ? 'why' : 'vh'} id={`${id}-${name}-why`}>{yoloWhy || 'Starts only after a confirmation. Each use is audited.'}</span>
  </div>
{/snippet}

<form class="launch" aria-label="Start a session" bind:this={form} style:--lift={`${lift}px`} class:lifted={lift > 0} class:working aria-busy={working}
  onsubmit={(event) => { event.preventDefault(); void start() }} ondragover={dragOver} ondrop={dropped}>
  <fieldset disabled={locked || !choice}>
    <div class="ask">
      <label class="vh" for={`${id}-prompt`}>Describe the job</label>
      <textarea id={`${id}-prompt`} bind:this={field} rows="1" placeholder={phone ? 'Describe the job…' : 'Describe the job. Say what done looks like.'}
        value={choice?.prompt ?? ''} oninput={typedPrompt}
        onkeydown={keydown} onpaste={pasted} onfocus={() => { focused = true }} onblur={() => { focused = false; promptMenu.close(false) }}
        aria-describedby={[offerOrder ? `${id}-order` : '', choice?.prompt ? `${id}-secrets` : '', shownStatus ? `${id}-status` : ''].filter(Boolean).join(' ') || undefined}
        autocomplete="off" spellcheck="true"></textarea>
      {#if promptMenu.trigger}
        <InlinePromptMenu bind:this={promptMenu.el} prompts={promptMenu.library?.prompts ?? []} skills={promptMenu.library?.skills ?? {}} query={promptMenu.trigger.query} context={promptContext} loading={promptMenu.loading} error={promptMenu.error} oninsert={pickPrompt} onclose={() => promptMenu.close(false)} />
      {/if}
    </div>
    {#if choice?.chat && chatNeedsTrust(choice.agent)}
      <label class="trust" class:missing={trustMissing}>
        <input type="checkbox" bind:checked={choice.trust} disabled={locked} aria-invalid={trustMissing} aria-describedby={trustMissing ? `${id}-trust-why` : undefined} />
        <span>{chatTrustText(choice.agent)}
          {#if trustMissing}<span class="trust-why" id={`${id}-trust-why`} role="alert">Tick this box to start the chat.</span>{/if}
        </span>
      </label>
    {/if}
    {#if starter || choice?.prompt || runOpen || attachments.length}
      <div class="under">
        {#if runOpen}<button type="button" class="chip" onclick={reopenRun}>Show run status</button>{/if}
        {#if starter}<button type="button" class="chip" onclick={useStarter}>Use the starter prompt</button>{/if}
        {#if attachments.length}
          <ul class="attachments" aria-label="Images to attach">
            {#each attachments as item (item.id)}
              <li class="attachment">
                <img src={item.preview} alt="" />
                <span class="attachment-name" title={item.file.name}>{item.file.name || 'image'}</span>
                <span class="attachment-size">{formatImageSize(item.file.size)}</span>
                <button type="button" class="attachment-remove" aria-label={`Remove ${item.file.name || 'image'}`} onclick={() => removeImage(item.id)}>×</button>
              </li>
            {/each}
          </ul>
        {/if}
        {#if offerOrder && choice}<WorkOrderOffer id={`${id}-order`} onreview={() => onworkorder?.(choice!.prompt, choice!.projectIds.length === 1 ? choice!.projectIds[0] : '')} />{:else if titled}<p class="titled">Titled “{titled}”</p>{/if}
        {#if choice?.prompt}<p class="secrets" id={`${id}-secrets`}>Secrets don't belong here. The prompt is visible in the machine's process list.</p>{/if}
      </div>
    {/if}
    <div class="line">
      <p class="sentence">
        {#each words as part, i (i)}
          {#if slotButton(part)}
            <button use:gafferTooltip={part.slot === 'chat' && part.text === 'Chat'} type="button" class="part slot" class:tablet-hide={tabletHidden.has(i)} aria-label={`${LABELS[part.slot]}: ${part.text}${part.id ? `, ${part.id}` : ''}`} aria-haspopup="listbox" aria-expanded={open?.slot === part.slot} title={part.id}
              use:hit onclick={(e) => openSlot(part.slot, e.currentTarget)}><span>{part.text}</span></button>
          {:else if part.slot}
            <b class="part fixed" class:tablet-hide={tabletHidden.has(i)}>{part.text}</b>
          {:else}
            <span class="part" class:tablet-hide={tabletHidden.has(i)}>{part.text}</span>
          {/if}
        {/each}
      </p>
      <button type="button" class="change tablet-change" aria-haspopup="dialog" onclick={(e) => openChange(e.currentTarget)}>Change</button>
      {@render approvals(`${id}-approvals`)}
    </div>
    {#if checkout}<p class="checkout">{checkout}</p>{/if}
    <div class="mismatched">{@render mismatch()}</div>
    <div class="summary">
      <p class="summary-text">{#if summaryParts.bold}{summaryParts.before}<b>{summaryParts.bold}</b>{summaryParts.after}{:else}{summaryParts.before}{/if}</p>
      <button type="button" class="change" aria-haspopup="dialog" onclick={(e) => openChange(e.currentTarget)}>Change</button>
    </div>
  </fieldset>
  {#if working}
    <!-- One place says where a start is: the bar is covered by this panel for the whole start, so the person watches a single thing. -->
    <div class="launching" role="status" aria-live="polite" aria-label="Start progress">
      <div class="orbit" aria-hidden="true"><span class="ring"></span><span class="core"></span></div>
      <div class="launch-copy">
        <p class="launch-now">{steps[stepAt]?.label ?? 'Starting'}…</p>
        <p class="launch-sub">{#key launchSub}<span>{launchSub}</span>{/key}</p>
      </div>
      <p class="launch-count" aria-hidden="true">Step {stepAt + 1} of {steps.length}</p>
      <ol class="track" aria-label="Steps">
        {#each steps as step, i (step.key)}
          <li class:done={i < stepAt} class:now={i === stepAt} aria-current={i === stepAt ? 'step' : undefined}><span class="sr">{step.label}{i < stepAt ? ' done' : ''}</span></li>
        {/each}
      </ol>
    </div>
  {/if}
  <div class="go">
    <button type="button" class="prompts" bind:this={promptButton} disabled={locked || !choice} aria-haspopup="dialog" title="Use one of your saved prompts · or type \ in the prompt" onclick={() => (promptPickerOpen = true)}><span class="prompts-word">Prompts</span><span class="prompts-mark" aria-hidden="true">\</span></button>
    {#if operation && !busy}<button type="button" class="discard" onclick={discard}>Discard this request</button>{/if}
    <button type="submit" class="start" bind:this={startButton} disabled={busy || leaving || !choice || (!operation && (reason !== null || !!imagesReason || (choice?.approvals === 'yolo' && !!yoloWhy)))} aria-busy={busy || leaving}
      aria-label={operation ? 'Try the same request again' : 'Start the session'} aria-describedby={[offerOrder ? `${id}-order` : '', shownStatus ? `${id}-status` : ''].filter(Boolean).join(' ') || undefined}>
      {#if working}<span class="word working-word">{leaving ? 'Opening…' : 'Starting…'}</span>{:else}
      <svg class="arrow" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4"><path d="M12 19V5M5 12l7-7 7 7" /></svg>
      <span class="word">{operation ? 'Try the same request again' : 'Start'}</span>{/if}{#if !operation && !working}<kbd aria-hidden="true">{mac ? '↵' : 'Enter'}</kbd>{/if}
    </button>
  </div>
  <p class="status" class:bad={failed} id={`${id}-status`} role="status" aria-live="polite" aria-atomic="true"><Sentence text={shownStatus} /></p>
</form>

{#if open && choice}
  {@const slot = open?.slot ?? ''}
  <SlotPicker label={LABELS[slot]} options={optionsFor(slot)} value={valueOf(slot)} sheet={touch || changing} opener={open?.opener ?? null}
    filter={slot === 'project' ? 'Find a project' : slot === 'model' ? 'Filter models' : slot === 'branch' && target?.capabilities?.branches ? 'Filter branches' : undefined}
    onfilter={slot === 'branch' ? filterBranches : undefined} status={slot === 'model' ? modelStatusLine : pickerStatus}
    statusAction={slot === 'model' ? modelStatusAction : undefined}
    other={slot === 'model' ? { label: 'Other…', field: 'Model name', validate: validateModel } : undefined}
    onpick={(value) => set(slot, value)} onclose={() => { open = null; branchFilter = null }} />
{/if}

{#if promptPickerOpen && choice}
  <PromptPicker opener={promptButton ?? null} sheet={touch}
    context={promptContext} oninsert={usePromptFromPicker} onclose={() => { promptPickerOpen = false }} />
{/if}

{#if changing && choice}
  <dialog class="change-sheet" bind:this={changeDialog} use:shell={{ sheet: 'bottom' }} aria-labelledby={`${id}-change-title`}
    oncancel={(event) => { event.preventDefault(); closeChange() }} onclick={(event) => { if (event.target === changeDialog) closeChange() }}>
    <div class="sheet" data-shell-card>
      <header data-shell-head>
        <h2 id={`${id}-change-title`}>Change the launch</h2>
        <button type="button" class="close" data-shell-close aria-label="Close" onclick={closeChange}>
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M6 6l12 12M18 6L6 18" /></svg>
        </button>
      </header>
      <div class="rows" data-shell-body>
        {#each words.filter(p => p.slot) as part (part.slot)}
          {#if slotButton(part)}
            <button use:gafferTooltip={part.slot === 'chat' && part.text === 'Chat'} type="button" class="row" aria-label={`${LABELS[part.slot]}: ${part.text}${part.id ? `, ${part.id}` : ''}`} aria-haspopup="listbox" onclick={(e) => openSlot(part.slot, e.currentTarget)}>
              <span class="row-label">{LABELS[part.slot]}</span><span class="row-value">{part.text}{#if part.id}<small>{part.id}</small>{/if}</span><span class="chev" aria-hidden="true">›</span>
            </button>
          {:else}
            <p class="row fixed"><span class="row-label">{LABELS[part.slot]}</span><span class="row-value">{part.text}</span></p>
          {/if}
        {/each}
        <div class="mismatched">{@render mismatch()}</div>
        {#if checkout}<p class="checkout">{checkout}</p>{/if}
        {@render approvals(`${id}-sheet-approvals`, true)}
      </div>
      <footer data-shell-foot>
        <button type="button" class="done" onclick={closeChange}>Done</button>
      </footer>
    </div>
  </dialog>
{/if}

{#if baseOpen}
  <BaseConfirm sentence={baseText} host={baseHost} oncancel={cancelBase} onstart={() => void confirmBase()} />
{/if}

{#if repoOpen}
  <LaunchRepoDialog machines={cloners} projects={projects ?? []} {onsignedout} oncancel={closeRepo} onchosen={repoChosen} />
{/if}

{#if yoloOpen && choice}
  <YoloDialog gates={yoloGateList} tool={choice.agent} structured={choice.chat === true} machine={vm && picked.length > 1 ? 'the new reet microVM of each project' : vm && picked.length ? `a new reet microVM on ${hostOf(picked[0].host)}` : hostOf(choice.projectIds.length === 0 ? (choice.homeMachine ?? '') : (picked[0]?.host ?? '')) || 'the machine'}
    enabling={yoloIntent === 'enable'} oncancel={cancelYolo} onstart={() => void confirmYolo()} />
{/if}

{#if run}
  {@const shown = run}
  <dialog class="run-sheet" bind:this={runDialog} use:shell={{ sheet: 'bottom' }} aria-labelledby={`${id}-run-title`}
    oncancel={(event) => { event.preventDefault(); closeRun() }}>
    <div class="sheet" data-shell-card>
      <header data-shell-head>
        <h2 id={`${id}-run-title`}>Start in several projects</h2>
        <button type="button" class="close" data-shell-close aria-label="Close" onclick={closeRun}>
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M6 6l12 12M18 6L6 18" /></svg>
        </button>
      </header>
      <div class="run-body" data-shell-body>
        <p class="started" role="status" aria-live="polite" aria-atomic="true">{startedLine(shown)}</p>
        <p class="means" data-shell-aside>{STARTED_MEANS}</p>
        <ul class="members">
          {#each shown.members as m (m.position)}
            {@const name = m.name || m.dir}
            {@const why = retrying.get(m.position)}
            <li class="member {m.state}">
              <span class="member-head"><b class="member-name">{name}</b><span class="member-machine">{hostOf(m.host)}</span></span>
              <span class="member-line">{memberLine(m)}</span>
              {#if why}<span class="member-line bad">{why}</span>{/if}
              {#if (m.state === 'started' || m.state === 'removed') && m.sessionId}
                <a class="member-act" href={sessionHref({ agentId: m.host, id: m.sessionId })} aria-label={`Open ${name}`}>Open</a>
              {:else if m.state === 'failed'}
                <button type="button" class="member-act" aria-label={`Retry ${name}`} disabled={retrying.has(m.position) && !why} onclick={() => retryMember(m.position)}>Retry</button>
              {/if}
            </li>
          {/each}
        </ul>
        {#if runNote}<p class="member-line">{runNote}</p>{/if}
      </div>
      <footer data-shell-foot>
        <button type="button" class="done" onclick={closeRun}>Done</button>
      </footer>
    </div>
  </dialog>
{/if}

<style>
  /* The mock-up's docked bar: a raised card with a 16 px radius; the prompt row above the sentence row. */
  .launch {
    position: sticky; bottom: calc(var(--bottom-chrome, 0px) + 18px + var(--lift, 0px)); z-index: 2; margin: auto 0 18px;
    display: grid; grid-template-columns: minmax(0, 1fr) auto;
    border: 1px solid var(--line-strong); border-radius: 16px; background: var(--card-raised); box-shadow: var(--shadow-dock);
    line-height: 1.5;
  }
  fieldset { display: contents; margin: 0; padding: 0; border: 0; min-width: 0; }
  .ask { position: relative; grid-column: 1; grid-row: 1; padding: 14px 0 8px 18px; min-width: 0; display: flex; }
  .go { grid-column: 2; grid-row: 1; display: flex; align-items: flex-start; gap: 8px; padding: 14px 18px 8px 12px; }
  .prompts { display: inline-flex; align-items: center; gap: 6px; min-height: 36px; padding: 0 10px; border: 1px solid var(--line); border-radius: 9px; background: transparent; color: var(--ink-soft); font: inherit; font-size: 14px; cursor: pointer; }
  .prompts:hover { background: var(--tint); color: var(--ink); }
  .prompts:disabled { opacity: .55; cursor: default; }
  .prompts-mark { font: 600 14px var(--mono); color: var(--muted); }
  .under { grid-column: 1 / -1; grid-row: 2; display: flex; align-items: center; flex-wrap: wrap; gap: 6px 12px; padding: 0 18px 8px; }
  .line { grid-column: 1 / -1; grid-row: 3; display: flex; align-items: center; gap: 8px 16px; flex-wrap: wrap; padding: 8px 18px 14px; border-top: 1px solid var(--line-soft); }
  .checkout { grid-column: 1 / -1; grid-row: 4; margin: -8px 0 0; padding: 0 18px 12px; font-size: 14px; color: var(--muted); }
  .mismatched:not(:empty) { grid-column: 1 / -1; grid-row: 6; padding: 0 18px 12px; }
  .summary, .tablet-change { display: none; }
  .trust { display: flex; align-items: flex-start; gap: 8px; margin: 8px 0 0; font-size: 0.875rem; line-height: 1.4; color: var(--ink-soft); }
  .trust input { margin-top: 2px; }
  .trust.missing { color: var(--bad); }
  .trust-why { display: block; margin-top: 2px; font-weight: 600; }
  .titled { margin: 0; max-width: 100%; font-size: 14px; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .status { grid-column: 1 / -1; grid-row: 5; margin: 0; padding: 0 18px 12px; font-size: 14px; color: var(--muted); overflow-wrap: anywhere; }
  .status:empty { display: none; }
  /* While a start runs the panel above says it; the line stays for screen readers only so nothing reads twice. */
  .launch.working .status { position: absolute; width: 1px; height: 1px; padding: 0; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .status.bad { color: var(--bad); }

  textarea {
    flex: 1; min-width: 0; min-height: 24px; max-height: 168px; padding: 0; border: 0; outline: none; resize: none; background: transparent;
    color: var(--ink); font: 400 16px/1.5 var(--sans); field-sizing: content; overflow-y: auto;
  }
  textarea::placeholder { color: var(--faint); opacity: 1; }
  /* The prompt has no box of its own (the bar is its frame): focus draws a line under the field. */
  textarea:focus-visible { box-shadow: inset 0 -2px 0 var(--accent-text); }
  textarea:hover { border: 0; }
  .attachments { display: flex; flex-wrap: wrap; gap: 6px; min-width: 0; margin: 0; padding: 0; list-style: none; }
  .attachment { display: flex; align-items: center; gap: 6px; min-height: 30px; padding: 2px 2px 2px 4px; border: 1px solid var(--line-mid); border-radius: 8px; background: var(--card); font-size: 14px; }
  .attachment img { width: 24px; height: 24px; flex: none; border-radius: 4px; object-fit: cover; }
  .attachment-name { max-width: 180px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .attachment-size { flex: none; color: var(--muted); font-variant-numeric: tabular-nums; }
  .attachment-remove { display: grid; place-items: center; width: 24px; height: 24px; padding: 0; border: 0; border-radius: 6px; background: none; color: var(--muted); font: 16px/1 var(--sans); cursor: pointer; }
  .attachment-remove:hover { background: var(--line-soft); color: var(--ink); }
  .chip { min-height: 30px; padding: 2px 12px; border: 1px solid var(--line-mid); border-radius: 6px; background: transparent; color: var(--ink); font: inherit; font-size: 14px; font-weight: 500; cursor: pointer; }
  .chip:hover { border-color: var(--muted); }
  .secrets { margin: 0; font-size: 14px; color: var(--muted); }

  .start {
    display: flex; align-items: center; gap: 8px; height: 40px; padding: 0 18px; border: 0; border-radius: 10px;
    background: var(--accent); color: var(--accent-ink); font: inherit; font-weight: 600; cursor: pointer; white-space: nowrap;
  }
  .start:disabled { opacity: 0.55; cursor: default; }
  .launch.working .start:disabled { opacity: 1; cursor: progress; }
  .launch.working .ask, .launch.working .under { opacity: 0.6; transition: opacity 0.2s; }
  .launch.working { min-height: 128px; }
  .launching {
    position: absolute; inset: 0; z-index: 3; display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; align-content: center; gap: 4px 16px; padding: 18px 22px 22px;
    border-radius: 16px; background: var(--card-raised); animation: launch-in 0.22s var(--ease-out);
  }
  .orbit { position: relative; width: 44px; height: 44px; flex: none; }
  .orbit .ring { position: absolute; inset: 0; border-radius: 50%; background: conic-gradient(from 0deg, transparent 0 25%, var(--accent) 100%); -webkit-mask: radial-gradient(farthest-side, transparent calc(100% - 4px), var(--ink) calc(100% - 3px)); mask: radial-gradient(farthest-side, transparent calc(100% - 4px), var(--ink) calc(100% - 3px)); animation: launch-spin 1.1s linear infinite; }
  .orbit .core { position: absolute; inset: 14px; border-radius: 50%; background: var(--accent); animation: launch-breathe 1.8s ease-in-out infinite; }
  .launch-copy { min-width: 0; }
  .launch-now { margin: 0; font: 600 17px/1.3 var(--serif, var(--sans)); color: var(--ink); overflow-wrap: anywhere; }
  .launch-sub { margin: 2px 0 0; min-height: 1.5em; font-size: 14px; color: var(--muted); overflow-wrap: anywhere; }
  .launch-sub span { display: inline-block; animation: launch-in 0.25s var(--ease-out); }
  .launch-count { margin: 0; font: 500 14px var(--sans); letter-spacing: .04em; color: var(--faint); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .track { grid-column: 1 / -1; list-style: none; margin: 10px 0 0; padding: 0; display: flex; gap: 6px; }
  .track li { display: block; flex: 1 1 0; min-width: 0; min-height: 0; margin: 0; padding: 0; height: 4px; border-radius: 4px; background: var(--line-soft); overflow: hidden; position: relative; }
  .track li.done { background: var(--accent); transition: background 0.3s; }
  .track li.now::after { content: ''; position: absolute; inset: 0; width: 45%; border-radius: 4px; background: var(--accent); animation: launch-slide 1.3s ease-in-out infinite; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  @keyframes launch-in { from { opacity: 0; transform: translateY(4px); } to { opacity: 1; transform: none; } }
  @keyframes launch-breathe { 50% { transform: scale(0.7); opacity: 0.7; } }
  @media (max-width: 560px) { .launching { grid-template-columns: auto minmax(0, 1fr); padding: 16px; } .launch-count { display: none; } .orbit { width: 36px; height: 36px; } .orbit .core { inset: 11px; } }
  @keyframes launch-spin { to { transform: rotate(360deg); } }
  @keyframes launch-slide { from { transform: translateX(-100%); } to { transform: translateX(230%); } }
  @media (prefers-reduced-motion: reduce) {
    .orbit .ring { animation-duration: 3s; }
    .orbit .core, .launching, .launch-sub span { animation: none; }
    .track li.now::after { width: 100%; animation: none; opacity: 0.55; }
  }
  /* The press the other buttons give (app.css .btn), only when motion is welcome. */
  @media (prefers-reduced-motion: no-preference) {
    .start, .chip, .discard { transition: background-color 0.15s, border-color 0.15s, transform 160ms var(--ease-out); }
    .start:active:not(:disabled), .chip:active, .discard:active { transform: scale(0.97); }
  }
  /* The mock-up dims the hint to 80%; it stays at full strength so it keeps AA contrast on the accent. */
  .start kbd { font: 14px var(--mono); }
  .start .arrow { display: none; width: 20px; height: 20px; }
  .discard { height: 40px; padding: 0 12px; border: 1px solid var(--line-strong); border-radius: 10px; background: transparent; color: var(--ink); font: inherit; cursor: pointer; }

  .sentence { flex: 0 1 auto; display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 8px; min-width: 0; margin: 0; font-size: 14px; color: var(--muted); }
  .part { overflow-wrap: anywhere; }
  /* A slot is a button drawn as a bold word with a dashed underline (the mock-up's border-bottom, kept on the text so a
     finger-sized button on touch does not move it). The machine that follows its project is bold without the underline. */
  .slot, .fixed {
    padding: 0; border: 0; background: none; color: var(--ink); font: inherit; font-weight: 600; cursor: pointer; text-align: left;
    text-decoration: underline dashed var(--line-deep) 1px; text-underline-offset: 5px;
  }
  /* At least 24 px to click (WCAG 2.5.8) without moving the line. */
  .slot { display: inline-flex; align-items: center; min-height: 24px; margin-block: -2px; }
  .fixed { text-decoration: none; cursor: default; }
  .slot:hover:not(:disabled) { text-decoration-color: var(--ink); }
  .slot[aria-expanded='true'] { text-decoration-style: solid; text-decoration-color: var(--accent-text); }
  .slot:disabled { cursor: default; }

  .approvals { display: flex; align-items: center; gap: 10px; margin-left: auto; font-size: 14px; }
  .lead { color: var(--muted); }
  .segments { display: flex; border: 1px solid var(--line-strong); border-radius: 9px; overflow: hidden; font-size: 14px; line-height: 1.3; }
  .segments label { position: relative; display: flex; align-items: center; padding: 6px 12px; color: var(--muted); cursor: pointer; }
  .segments label.on { background: var(--line-soft); color: var(--ink); font-weight: 600; }
  .segments label.off { cursor: default; }
  .segments label:has(:focus-visible) { outline: 2px solid var(--focus); outline-offset: -2px; }
  .segments input { position: absolute; inset: 0; opacity: 0; margin: 0; cursor: inherit; }

  .vh { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }

  /* The Change sheet: the slots as large rows, then Approvals and Done. */
  dialog { width: min(420px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); padding: 0; border: 0; overflow: auto; background: transparent; color: var(--ink); }
  dialog::backdrop { background: var(--scrim); }
  .sheet { display: flex; flex-direction: column; min-height: 0; padding: 8px 8px 12px; border: 1px solid var(--line); border-radius: 16px; background: var(--card-raised); }
  .sheet header { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 4px 4px 4px 12px; }
  .sheet h2 { margin: 0; font: 600 1.15rem/1.3 var(--serif); }
  .close { display: grid; place-items: center; width: 44px; height: 44px; padding: 0; border: 0; border-radius: 10px; background: none; color: var(--muted); cursor: pointer; }
  .close svg { width: 20px; height: 20px; }
  .rows { display: flex; flex-direction: column; gap: 2px; padding: 4px; overflow: auto; }
  .row { display: flex; align-items: center; gap: 12px; min-height: 52px; margin: 0; padding: 6px 12px; border: 0; border-radius: 10px; background: none; color: var(--ink); font: inherit; font-size: 15px; text-align: left; cursor: pointer; }
  button.row:hover { background: var(--line-soft); }
  .row.fixed { cursor: default; }
  .row-label { flex: none; width: 84px; color: var(--muted); font-size: 14px; }
  .row-value { flex: 1; min-width: 0; font-weight: 600; overflow-wrap: anywhere; }
  .row-value small { display: block; color: var(--muted); font-size: 14px; font-weight: 400; }
  .chev { color: var(--muted); font-size: 20px; }
  /* Shown in the sheet on a phone too, where the bar's own copy is hidden. */
  .rows .checkout { display: block; margin: 0; padding: 4px 12px; }
  .rows .approvals { margin: 8px 12px 0; flex-wrap: wrap; row-gap: 4px; }
  .why { flex-basis: 100%; font-size: 14px; color: var(--muted); }
  .rows .approvals .lead { display: inline; width: 72px; font-size: 14px; }
  .rows .segments label { min-height: 44px; padding: 0 16px; }
  .sheet footer { display: flex; justify-content: flex-end; padding: 8px 4px 0; }
  /* The status sheet of a start in several projects: no drawing, so the Change sheet's card, type and spacing. */
  .run-body { display: flex; flex-direction: column; gap: 8px; padding: 4px 12px; overflow: auto; }
  .started { margin: 0; font: 600 15px/1.4 var(--sans); }
  .means { margin: 0; font-size: 14px; color: var(--muted); }
  .members { list-style: none; margin: 4px 0 0; padding: 0; display: flex; flex-direction: column; gap: 2px; }
  .member { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: 2px 12px; min-height: 52px; padding: 6px 0; border-top: 1px solid var(--line-soft); }
  .member-head { display: flex; align-items: baseline; gap: 8px; min-width: 0; }
  .member-name { min-width: 0; overflow-wrap: anywhere; font-weight: 600; }
  .member-machine { flex: none; font-size: 14px; color: var(--muted); }
  .member-line { grid-column: 1; margin: 0; font-size: 14px; color: var(--muted); overflow-wrap: anywhere; }
  .member.failed .member-line { color: var(--bad); }
  .member.started .member-line { color: var(--good); }
  .member-act { grid-column: 2; grid-row: 1 / span 2; display: inline-flex; align-items: center; justify-content: center; min-height: 44px; min-width: 64px; padding: 0 14px;
    border: 1px solid var(--line-strong); border-radius: 10px; background: transparent; color: var(--ink); font: inherit; font-size: 14px; font-weight: 500; text-decoration: none; cursor: pointer; }
  .member-act:disabled { opacity: 0.55; cursor: default; }
  .done { min-height: 48px; padding: 0 24px; border: 0; border-radius: 10px; background: var(--accent); color: var(--accent-ink); font: inherit; font-weight: 600; cursor: pointer; }

  @media (pointer: coarse) {
    .start kbd { display: none; }
    .start, .discard { height: 44px; }
    .chip { min-height: 44px; }
    .segments label { min-height: 44px; padding: 0 14px; }
    /* Finger-sized slots that keep the sentence's line spacing: the extra height overlaps the gap between lines. */
    .slot { display: inline-flex; align-items: center; justify-content: center; min-height: 44px; min-width: 44px; margin-block: -10px; }
    .sentence { row-gap: 14px; }
    .attachment { min-height: 44px; }
    .attachment-remove { width: 44px; height: 44px; }
  }
  /* Tablet: the mock-up's 44 px Start without the key hint, the same two rows. */
  @media (max-width: 1099px) {
    .start { height: 44px; padding: 0 22px; }
    .line { padding-bottom: 12px; }
    .approvals .lead { display: none; }
  }
  /* Tablet only: the drawing's shorter sentence, with Change for the rest (owner ruling, 27 Oct). */
  @media (min-width: 651px) and (max-width: 1099px) {
    .sentence .tablet-hide { display: none; }
    .tablet-change { display: inline-flex; align-items: center; min-height: 44px; padding: 0 8px; border: 0; background: none; color: var(--ink-soft); font: inherit; font-weight: 500; cursor: pointer; }
  }
  /* Phone: a one-line prompt with a round 48 px Start, and the sentence folded into one summary line with Change. */
  @media (max-width: 650px), (max-height: 500px) and (pointer: coarse) and (orientation: landscape) {
    .launch { margin: auto -4px 8px; bottom: calc(var(--bottom-chrome, 0px) + 8px + var(--lift, 0px)); box-shadow: 0 -6px 24px var(--scrim); }
    .launch.lifted { bottom: calc(var(--lift, 0px) + 4px); }
    /* The prompt's own box is the 44 px touch target: the row's padding moves inside the field, so the bar keeps its height. */
    .ask { padding: 2px 0 2px 16px; align-items: center; }
    textarea { min-height: 44px; max-height: 116px; padding: 10px 0; }
    .go { padding: 6px 6px 6px 8px; align-items: center; }
    .start { width: 48px; height: 48px; padding: 0; justify-content: center; border-radius: 50%; }
    .prompts { width: 44px; min-height: 44px; justify-content: center; padding: 0; }
    .prompts-word { display: none; }
    .start .word, .start kbd { display: none; }
    .start .arrow { display: block; }
    .discard { height: 48px; }
    .line, .checkout { display: none; }
    .under { padding: 0 16px 8px; }
    .summary { grid-column: 1 / -1; grid-row: 4; display: flex; align-items: center; gap: 8px; min-height: 44px; padding: 4px 8px 4px 16px; border-top: 1px solid var(--line-soft); font-size: 14px; color: var(--muted); }
    .summary-text { flex: 1; min-width: 0; margin: 0; overflow-wrap: anywhere; }
    .summary-text b { color: var(--ink); font-weight: 600; }
    .change { flex: none; min-height: 44px; min-width: 44px; padding: 0 8px; border: 0; background: none; color: var(--ink-soft); font: inherit; font-weight: 500; cursor: pointer; }
    .status { padding: 0 16px 10px; }
  }
</style>

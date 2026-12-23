<script lang="ts">
  import { gafferTooltip } from './gafferTooltip'
 import { onMount, tick, untrack } from 'svelte'
 import LaunchPage from './LaunchPage.svelte'
 import { UnauthorizedError, getProfile, getYoloSetting, type Machine, type Skill, type YoloSetting } from './api'
 import { useSkillPrompt } from './install'
 import { insertSkillPrompt } from './skillPrompt'
 import SkillPromptPicker from './home/SkillPromptPicker.svelte'
 import PromptPicker from './prompts/PromptPicker.svelte'
 import InlinePromptMenu from './prompts/InlinePromptMenu.svelte'
 import { PromptMenu } from './prompts/promptMenu.svelte'
 import type { TerminalPrompt } from './terminal/api'
 import { suggestedAgent, suggestedOptions } from './terminal/prompts'
 import { CATALOGUE } from './catalogue'
 import { launchEfforts, effortHelp, launchSource, terminalSource } from './terminal/launchOptions'
 import { chatAdapterHint, chatAdapterInstall, HINTED_TOOLS } from './chatAdapter'
 import { accountFor, startHint, type MachineAccounts } from './agentAccounts'
 import { machineAccounts, machineSkills } from './terminal/api'
 import { missingSkills } from './terminal/skills'
 import { resolveStartSource, sourceOptions } from './clineSource'
 import Sentence from './Sentence.svelte'
 import ClineSourceSelect from './ClineSourceSelect.svelte'
 import { createFavouriteModels } from './favouriteModels'
 import { agentDefaults, defaultLabel, modelOptions, modelStatus, resolveLaunchDefaults, starLabel, type MachineModels, type ModelFavourite } from './models'
 import { createTerminal, getFolderProject, launchUpload, machineModels, readiness, refreshMachineModels, refusalSentence, terminalFleet, TerminalError, type FolderProject, type LaunchRequest, type TerminalMachine, type TerminalSession } from './terminal/api'
 import { formatImageSize, imageFiles, imagePrompt, MAX_IMAGES, MAX_IMAGE_TOTAL_BYTES, validateImage } from './terminal/upload'
 import { rememberUpload } from './terminal/thumbs'
 import { MAX_PROMPT_BYTES, cleanModel, holdEffort, notStartedText, folderChoices, keptLine, modelSuggestions, preselect, refusalField, refusalText, rekey, startPlan, type PlanStep, promptTitle, titleOriginFor, titleFor, toolChoices, toolName, validateDir, validateModel, validatePrompt } from './agentLaunch'
 import { projectSlug } from './launchBar'
 import { isWorkOrder } from './gafferOutcome'
 import { chatNeedsTrust, chatToolName, chatTrustText, structuredAgent } from './terminal/api'
 import { approvalsLine } from './launch/yoloWording'
 import StartPlan from './StartPlan.svelte'
 import SlotPicker, { type SlotOption } from './launch/SlotPicker.svelte'
 import YoloDialog from './launch/YoloDialog.svelte'
 import BaseConfirm from './home/BaseConfirm.svelte'
 import FolderBrowser from './home/FolderBrowser.svelte'
 import { baseKey, baseQuestion, repoProjectAt } from './baseGate'
 import type { BaseState } from './baseNotice'
 import LatestCodeChoice, { type LatestChoice } from './launch/LatestCodeChoice.svelte'
 import { startsFromLatest } from './launchBar'
 import RepoField from './home/RepoField.svelte'
 import { cloneForStart } from './cloneForStart'
 import { sessionMachines, vmChoice, type RunsSource } from './vmHost'
 import RunsChoice from './RunsChoice.svelte'
 import { cloneFolder, parseGitHubRepo, repoProject } from './githubRepo'
 import { yoloCanStart, type YoloGate } from './launchBar'

 // Start an agent CLI in a new terminal session on one machine. One screen, one press. The page names a tool id, a model, a
 // folder and a prompt; the machine decides the program and its flags. Nothing here is kept in browser storage or the URL, and
 // the prompt lives only in this component: it is cleared when the dialog closes.
 // opener is the element the person pressed to open this, which gets focus back on close.
 let { machines, snapshot, projects = [], initialAgent = '', projectId = '', initialPrompt = '', opener = null, vms = true, delivery = false, onhandoff, onstarted, onleavefailed, onaddmachine, onsignedout, onclose }: {
  /** The machines from /api/v2/terminal/machines, with their readiness and launch capabilities. */
  machines: TerminalMachine[]
  /** The machines' reported folders (from the sync state), or undefined while they are unknown: the home folder and a typed path still work. */
  snapshot: Machine[] | undefined
  /** The folder projects the person can choose. A project fills in its machine and supplies the folder, so the folder
   *  fields only appear under the explicit "No project" choice. */
  projects?: FolderProject[]
  /** The machine an action named, preselected as given (even when it is not ready, so its own sentence shows). Empty when
   *  the dialog was opened without naming a machine: the choice is then the person's. */
  initialAgent?: string
  /** The folder project the folder belongs to: sent with the start while the machine and folder are still that project's,
   *  so the session is listed under it. */
  projectId?: string
  /** An opening prompt to start from, such as a task the first-session guide suggests: editable, and sent only by Start. */
  initialPrompt?: string
  /** Whether this account can hand work to Factory, for Deliver it as a reviewed change and a pasted work order. */
  delivery?: boolean
  /** Takes the prompt and project elsewhere instead of starting: to Save for later, or to Factory. The dialog closes
   *  first. Without it the dialog offers neither. */
  onhandoff?: (to: 'later' | 'factory', prompt: string, projectId: string) => void
  opener?: HTMLElement | null
  /** Whether a start may be in a VM. A page that shows sessions on its machines only (a desk) says no. */
  vms?: boolean
  /** Hands over the started session. A page that answers 'leaving' is opening it at another address: the dialog then stays in
   *  its Starting… state, with nothing left to press, until the page unloads. */
  onstarted: (session: TerminalSession) => void | 'leaving'
  /** After 'leaving', the next page did not arrive within a few seconds (a 204, the browser's Stop, a page that will not
   *  load). The dialog has closed; the page may say what started. */
  onleavefailed?: (session: TerminalSession) => void
  /** Opens the add-a-machine flow. The dialog closes first. */
  onaddmachine?: () => void
  /** Hands a lost sign-in to the page, as the other dialogs do. Without it the dialog only says so. */
  onsignedout?: (e: unknown) => void
  onclose: () => void
 } = $props()

 const id = $props.id()
 const OTHER = '\u0000other', TYPED = '\u0000typed', NO_PROJECT = '\u0000folder', GITHUB = '\u0000github'
 let form = $state<HTMLFormElement>(), projectSelect = $state<HTMLSelectElement>(), machineSelect = $state<HTMLSelectElement>(), modelButton = $state<HTMLButtonElement>(), effortSelect = $state<HTMLSelectElement>()
 let startButton = $state<HTMLButtonElement>()
 // The project is a required choice. An action that starts from a project opens with it already chosen; every other
 // opening starts on the placeholder, and "No project" is an explicit choice that reveals the folder fields.
 // svelte-ignore state_referenced_locally
 const openingProject = projectId ? projects.find(p => p.id === projectId) : undefined
 // svelte-ignore state_referenced_locally
 let projectSel = $state(projectId)
 // A repository picked From GitHub becomes a project as the agent starts (the machine clones it, or the project is
 // there already); the dialog keeps it here so the start that follows is an ordinary start on a project.
 let added = $state<FolderProject[]>([])
 const allProjects = $derived([...projects, ...added.filter(a => !projects.some(p => p.id === a.id))])
 const pickedProject = $derived(allProjects.find(p => p.id === projectSel))
 // svelte-ignore state_referenced_locally
 const opening = preselect(machines, openingProject?.host || initialAgent || '')
 let agentId = $state(opening.agentId)
 const usingProject = $derived(!!pickedProject)
 const folderVisible = $derived(projectSel === NO_PROJECT)
 const githubVisible = $derived(projectSel === GITHUB)
 let ghRepo = $state(''), ghLeft = $state(false), cloning = $state(false)
 const ghParsed = $derived(parseGitHubRepo(ghRepo))
 const ghProblem = $derived(githubVisible && ghLeft && ghRepo.trim() !== '' && !ghParsed ? 'Write the repository as owner/name, or paste its github.com link.' : '')
 // svelte-ignore state_referenced_locally
 let tool = $state(''), modelChoice = $state(''), modelOther = $state(''), effort = $state(''), folderChoice = $state(''), typedDir = $state(''), prompt = $state(initialPrompt), structured = $state(false), sessionTouched = $state(false)
 // The machine's live folder browser, opened from the Folder field. It is one browse session per dialog (the machine
 // answers a second request at once otherwise), and nothing about it is kept once the dialog closes.
 let browseOpen = $state(false)
 const browseSession = crypto.randomUUID()
 // Images pasted or picked before a start live only in this dialog; each is uploaded to the machine as the
 // session starts and its path joins the opening prompt.
 type Attachment = { id: number; file: File; preview: string }
 let attachments = $state<Attachment[]>([]), attachmentSeq = 0
 // An agent, model or thinking level the person chose survives a late project/profile/favourite read for the same agent.
 // svelte-ignore state_referenced_locally
 let explicitTool = $state(CATALOGUE.some(agent => agent.id === initialAgent) ? initialAgent : '')
 let explicitModel = $state(false), explicitEffort = $state(false)
 // A thinking level the chat could not take, set aside so a switch back to the TUI can restore it.
 let heldEffort = ''
 // The Cline billing source: the person's own choice (an empty one is Cline's own), kept apart from the saved default.
 let sourceChoice = $state(''), explicitSource = $state(false)
 let attempted = $state(false), busy = $state(false), message = $state(''), failed = $state(false)
 // The status line holds an attempt's validation message only until the person edits a field: it never outlives the mistake it named.
 let invalidMessage = false
 // One attempt: the request id and the exact parameters. Kept while its outcome is unknown, so Retry asks about the same start
 // and a lost reply can never start a second agent. Dropped only when the server has definitely refused it.
 type Operation = { agentId: string; host: string; requestId: string; title: string; launch: LaunchRequest & { tool: string }; plan: PlanStep[] }
 let operation = $state<Operation | null>(null)
 // Where a session in a saved repository would start: asked of the machine before anything is sent, and shown when the
 // repository's base and GitHub's differ. `checking` is its own guard, so a second press cannot ask twice, and a check
 // that cannot be answered never holds the start up or says anything. `baseAsked` is what the open question is about and
 // `baseYes` what was confirmed, both as `baseKey` (machine, folder, base and agent): the yes is spent by the press that
 // read it, and a start whose own key differs is asked again, so it can never follow the person to another repository.
 let baseOpen = $state(false), baseText = $state(''), baseHost = $state(''), checking = $state(false)
 let baseAsked = '', baseYes = ''
 const life = new AbortController()

 // The project's own defaults (read once) and the account's: resolved with the catalogue's agent gate, never as a list read.
 let projectData = $state<FolderProject | null>(null)
 let accountDefaults = $state<{ defaultTool?: string; defaultModel?: string; defaultEffort?: string; defaultClineSource?: string; defaultBaseBranch?: string; worktreesByDefault?: boolean; pullLatestByDefault?: boolean } | null>(null)
 // The person's answer for this one start, or null to use the project's setting, then the account's.
 let latestOverride = $state<boolean | null>(null)
 // What the latest-code control last read, so the start's own question reuses it instead of fetching twice.
 let latestState = $state<BaseState | null>(null), latestStateKey = $state('')
 // Favourites and the chosen machine's list are helpers only: a failed read changes the status line and nothing else.
 let favourites = $state<ModelFavourite[]>([])
 let favouriteNote = $state('')
 let efforts = $state<Record<string, string>>({})
 const favs = createFavouriteModels({ signal: life.signal, list: () => favourites, setList: next => { favourites = next }, setNote: note => { favouriteNote = note }, onsignedout: e => onsignedout?.(e), apply: answer => { favourites = answer.favourites ?? []; efforts = answer.efforts ?? efforts } })
 type ModelRead = { key: string; loading: boolean; machine: MachineModels | null; error: string }
 let modelList = $state<ModelRead>({ key: '', loading: false, machine: null, error: '' })
 let touch = $state(false), pickerOpen = $state(false)

 // A VM made for this start is the machine of the project cloned into it. It is never one of the machines to choose.
 let vmMachine = $state<TerminalMachine | undefined>()
 // A VM that was made for a start whose details the fleet did not give: the next Start on the same machine and repository
 // reads them again, and never makes another VM.
 let vmUnread: { host: string; repo: string; like: string; ready: { project: FolderProject; withoutSkills?: boolean } } | undefined
 const machine = $derived(machines.find(m => m.agentId === agentId) ?? (vmMachine?.agentId === agentId ? vmMachine : undefined))
 // Where the session runs: in a fresh VM unless the person says otherwise, wherever the machine offers one.
 let onMachine = $state(false)
 // The repository on GitHub of a saved project, which a VM clones for itself: where reet cloned it from, or what its
 // machine reported of the folder.
 const projectRepo = $derived(pickedProject?.origin || pickedProject?.remote || '')
 // The VM a start here made is a machine to go on with, not one that makes VMs: it has no such choice to offer or refuse.
 const runs = $derived(vms && !(vmMachine && machine === vmMachine) ? vmChoice(machine, { repo: githubVisible ? 'github' : projectRepo, folder: !!pickedProject && !githubVisible, project: pickedProject?.name }) : undefined)
 // Where the VM's code comes from; it goes back to the choice's own pick when the machine or project changes.
 let from = $state<RunsSource>('github')
 $effect(() => { void agentId; void projectSel; untrack(() => { if (!locked) { onMachine = false; from = runs?.from ?? 'github' } }) })
 // A pick that is off, as when the machine reports late that it can copy, or no longer can, moves to the choice's own:
 // a start never sends a source that is off.
 const pickOff = $derived(!!runs?.sources.some(s => s.id === from && s.off))
 $effect(() => { if (pickOff) untrack(() => { if (!locked && runs) from = runs.from }) })
 const inVM = $derived(!!runs?.offer && (!onMachine || !!runs.only))
 // A saved project started in a VM is cloned afresh there, so nothing about its folder on the machine applies.
 const savedInVM = $derived(inVM && !githubVisible)
 const choices = $derived(toolChoices(machine))
 // While a request is held or its outcome unknown, the tool is the one it asked for: a machine-list refresh can't change it.
 const chosenTool = $derived(operation ? operation.launch.tool : choices.find(c => c.id === tool && c.available)?.id ?? choices.find(c => c.available)?.id ?? '')
 // What the chosen machine last said of its agents' sign-ins, so a start that the agent would refuse for want of one can
 // be said first. It is a hint: the read is never waited for and never holds a start up, and a machine that cannot say
 // shows nothing.
 let signIns = $state<{ agentId: string; answer: MachineAccounts } | null>(null)
 $effect(() => {
  const target = machine
  if (!target?.ready || target.capabilities?.agentAccounts !== true) return
  const id = target.agentId, abort = new AbortController()
  machineAccounts(id, abort.signal).then(answer => { if (!abort.signal.aborted) signIns = { agentId: id, answer } }).catch(() => {})
  return () => abort.abort()
 })
 const availableAgents = $derived(choices.filter(c => c.available).map(c => c.id))
 // A Cline chat on a machine that negotiated acp-provider-v1, or its TUI on one that negotiated terminal-provider-v1, can
 // start on a chosen billing source. The default model follows the saved default source, so the chosen source feeds the
 // defaults below.
 const sourceShown = $derived(chosenTool === 'cline' && !!(structured ? machine?.capabilities?.acpProvider : machine?.capabilities?.terminalProvider))
 // A source reet has no label for still applies: a chat's star saves whatever id Cline reports, and this dialog cannot know
 // what the machine's Cline offers, so a saved id is shown as given. Cline's own refusal at launch is the one that says no.
 const sourceOffered = $derived(sourceOptions({ saved: accountDefaults?.defaultClineSource ?? '' }))
 const startSource = $derived(resolveStartSource({ explicit: explicitSource ? sourceChoice : undefined, saved: accountDefaults?.defaultClineSource, offered: sourceOffered.map(choice => choice.id) }))
 const chosenSource = $derived(startSource.source)
 // The agent: explicit > project > account > the first available. Its model and effort: the project's for that agent,
 // then the agent's own default (Account, Agents), then the older account default. A model and an
 // effort only come with the agent they belong to; a project/account model needs no static hint or machine list.
 const resolvedDefaults = $derived.by(() => {
  const chosen = sourceShown ? chosenSource : undefined
  const base = resolveLaunchDefaults({ explicitAgent: explicitTool, project: projectData, account: accountDefaults, availableAgents, chosenSource: chosen })
  const agent = base.agent && availableAgents.includes(base.agent) ? base.agent : availableAgents[0] ?? ''
  const next = agent === '' ? { agent: '', model: '', effort: '' }
   : agent === base.agent ? base
   : resolveLaunchDefaults({ explicitAgent: agent, project: projectData, account: accountDefaults, availableAgents, chosenSource: chosen })
  const favourite = agentDefaults(favourites, efforts).find(f => f.tool === next.agent)
  return favourite
   ? resolveLaunchDefaults({ explicitAgent: next.agent, project: projectData, account: accountDefaults, favouriteDefault: favourite, availableAgents, chosenSource: chosen })
   : next
 })
 // A new machine or agent re-resolves the model and thinking to the defaults, and starts the folder afresh: no blank select
 // and no earlier choice coming back for the wrong agent.
 let choiceKey = ''
 // The resolved agent (not the raw radio) is what re-resolves: a late project or profile read that names a different
 // agent must move the choice too, not only its model.
 const desiredKey = $derived(agentId + '\u0000' + resolvedDefaults.agent)
 $effect.pre(() => {
  const key = desiredKey
  const defaults = resolvedDefaults
  untrack(() => {
   // Nothing that would change the held request is reset while it is held.
   if (operation) return
   const next = rekey({ key: choiceKey, model: modelChoice, folder: folderChoice, effort }, key, { model: defaults.model, effort: defaults.effort })
   if (next.key === choiceKey) return
   choiceKey = next.key
   explicitModel = false; explicitEffort = false; explicitSource = false; sourceChoice = ''; heldEffort = ''
 modelChoice = next.model; effort = next.effort ?? ''; folderChoice = next.folder; modelOther = ''; typedDir = ''; browseOpen = false
   tool = defaults.agent
  })
 })
 // A late project, profile or favourites read fills the defaults only while the person has not chosen that field.
 $effect(() => {
  const key = desiredKey
  const defaults = resolvedDefaults
  if (!machine || operation) return
  untrack(() => {
   if (key !== choiceKey) return
   if (!explicitModel && modelChoice !== OTHER && modelChoice !== defaults.model) modelChoice = defaults.model
   if (!explicitEffort && effort !== defaults.effort) effort = defaults.effort
  })
 })
 // Any model value the picker gives is sent as chosen; a project/account default needs no static hint.
 const model = $derived(modelChoice === OTHER ? cleanModel(modelOther) : cleanModel(modelChoice))
 const signInHint = $derived(machine && signIns?.agentId === machine.agentId && chosenTool ? startHint(accountFor(signIns.answer, chosenTool), toolName(chosenTool), machine.host, model) : '')
 const effortOptions = $derived(launchEfforts(chosenTool, machine?.capabilities, structured))
 const effortError = $derived(effort && !effortOptions.includes(effort) ? 'Choose an effort offered by this machine, or Agent default.' : '')
 // Said when there is something to say: an effort was chosen, or none can be.
 const effortWhy = $derived(structured && (effort || effortOptions.length === 1) ? effortHelp(chosenTool, machine?.capabilities, true) : '')
 // A chat takes an effort only when this agent's descriptor offers it. Cline's chat offers no effort, so switching to Gaffer
 // clears its terminal thinking choice rather than blocking Start with an option the chat does not have. The level is held
 // aside, and comes back when the person switches to the TUI again, unless they chose another effort or agent meanwhile.
 $effect(() => {
  const next = holdEffort(heldEffort, effort, structured, effortOptions)
  heldEffort = next.held
  if (next.effort !== effort) effort = next.effort
 })
 // An agent whose chat alone takes an effort (OpenCode) has none in the resolved defaults, which follow the terminal.
 // Its own default effort fills here once the chat offers that level, and goes again when the start is not a chat.
 $effect(() => {
  if (explicitEffort || operation || CATALOGUE.find(agent => agent.id === chosenTool)?.effort) return
  const own = agentDefaults(favourites, efforts).find(f => f.tool === chosenTool)?.effort ?? ''
  if (!own) return
  const offered = structured && effortOptions.includes(own)
  if (offered && !effort) effort = own
  else if (!offered && effort === own) { effort = ''; heldEffort = '' }
 })
 const chatCapable = $derived(!!structuredAgent(machine?.capabilities, chosenTool))
 // OpenCode is a chat by default when the machine offers ACP; the checkbox is
 // the explicit terminal escape hatch. A machine or agent change starts over.
 let chatKey = ''
 $effect(() => {
  const key = agentId + '\u0000' + chosenTool
  if (key !== chatKey) { chatKey = key; sessionTouched = false }
  if (!chatCapable) { sessionTouched = false; structured = false; return }
  if (!sessionTouched) structured = true
 })
 const modelLabel = $derived(modelChoice === OTHER ? cleanModel(modelOther) || 'Other…' : modelChoice || (structured ? `${chatToolName(chosenTool)}’s configured model` : 'Agent default'))
 const modelKey = $derived(machine && chosenTool ? `${machine.agentId}\u0000${chosenTool}` : '')
 const modelMachine = $derived(modelList.key === modelKey ? modelList.machine : null)
 const modelLoading = $derived(!!modelKey && modelList.key === modelKey && modelList.loading)
 const modelReadError = $derived(modelList.key === modelKey ? modelList.error : '')
 const modelCapable = $derived(!!machine?.ready && !!machine?.capabilities?.models && !machine?.capabilities?.modelsOff)
 const blankModels = (state: MachineModels['state']): MachineModels => ({ tool: chosenTool, state, models: [], more: false, source: '', version: '', fetchedAt: null, checkedAt: null, reason: '', sentence: '' })
 const modelStatusInfo = $derived.by(() => {
  const host = machine?.host ?? ''
  if (!machine) return modelStatus(null, host)
  // The machine's current facts win over a cached list: offline, off and old do not look freshly read.
  if (!machine.ready) return modelStatus(modelMachine ? { ...modelMachine, state: 'offline', sentence: '' } : blankModels('offline'), host)
  if (machine.capabilities?.modelsOff) return modelStatus(modelMachine ? { ...modelMachine, state: 'off', sentence: '' } : blankModels('off'), host)
  if (machine.capabilities && !machine.capabilities.models) return modelStatus(modelMachine ? { ...modelMachine, state: 'update', sentence: '' } : blankModels('update'), host)
  if (!modelMachine) return modelStatus(null, host)
  return modelStatus(modelMachine, host)
 })
 const modelStatusLine = $derived.by(() => {
  if (!modelKey) return ''
  if (modelLoading) return `Reading ${machine?.host || 'the machine'}’s models…`
  const ageWord = modelMachine?.state === 'failed' ? 'Checked' : 'Read'
  const line = [modelReadError || modelStatusInfo.sentence, !modelReadError && modelStatusInfo.age ? `${ageWord} ${modelStatusInfo.age}.` : ''].filter(Boolean).join(' ')
  return [line, favouriteNote].filter(Boolean).join(' ')
 })
 const modelStatusAction = $derived.by(() => {
  if (!modelKey || !modelStatusInfo.canRefresh || !modelCapable) return undefined
  return { label: 'Refresh', onclick: () => void refreshModels(), disabled: modelLoading }
 })
 const folders = $derived(folderChoices(machine, snapshot))
 // A folder picked in the live browser is not one the machine reported, so it is offered as its own option in the select.
 const folderOptions = $derived(folderChoice && folderChoice !== TYPED && !folders.some(f => f.path === folderChoice)
   ? [...folders, { path: folderChoice, label: folderChoice }]
   : folders)
 const canBrowse = $derived(!!machine?.ready && !!machine.capabilities?.browse && !machine.capabilities.browseOff)
 const adHocDir = $derived(folderChoice === TYPED ? typedDir : folderChoice === '' ? '' : folderChoice)
 const dir = $derived(usingProject ? pickedProject!.dir : folderVisible ? adHocDir : '')
 const promptBytes = $derived(new TextEncoder().encode(prompt).length)
 // Why nothing can start, in the order the choices are made: the project first, then the machine it runs on.
 const projectBlocked = $derived(!projectSel ? 'Choose a project, or choose No project to start in a folder.' : projectSel !== NO_PROJECT && projectSel !== GITHUB && !pickedProject ? 'Choose a project.' : '')
 const blocked = $derived.by(() => {
  if (!machine) return machines.some(m => m.ready) ? 'Choose a machine.' : 'No machine is ready for terminals right now.'
  const why = readiness(machine)
  if (why) return why
  if (!machine.capabilities?.launch) return 'Update reet on this machine to start agents.'
  if (githubVisible && !machine.capabilities?.repoClone) return `${machine.host} can't clone from GitHub. It needs a current reet, git and the GitHub CLI.`
  if (!chosenTool) return 'None of the agents reet can start is installed on this machine.'
  return ''
 })
 const modelError = $derived(modelChoice === OTHER ? (cleanModel(modelOther) === '' ? (attempted ? 'Type a model name, or choose Agent default.' : '') : validateModel(modelOther) ?? '') : '')
 const dirError = $derived(folderVisible && folderChoice === TYPED && (attempted || typedDir !== '') ? validateDir(typedDir) ?? '' : '')
 const promptError = $derived(chosenTool ? validatePrompt(chosenTool, prompt) ?? '' : '')
 const locked = $derived(busy || cloning || checking || operation !== null)
 // Why attached images cannot be sent: the machine has to accept uploads. A machine with none listed is an older reet.
 const imageReason = $derived.by(() => {
  if (!attachments.length) return ''
  if (!machine?.capabilities) return ''
  if (!machine.capabilities.uploads) return machine.capabilities.uploadsOff ? 'Image uploads are off on this machine.' : 'Update reet on that machine to attach images.'
  return ''
 })
 function addImages(files: File[]) {
  if (locked || !files.length) return
  const accepted: Attachment[] = [], reasons: string[] = []
  let count = attachments.length, bytes = attachments.reduce((total, item) => total + item.file.size, 0)
  for (const file of files) {
   if (count >= MAX_IMAGES) { reasons.push(`Attach at most ${MAX_IMAGES} images.`); break }
   if (bytes + file.size > MAX_IMAGE_TOTAL_BYTES) { reasons.push('Those images are larger than 50 MiB together.'); break }
   const check = validateImage({ type: file.type, size: file.size })
   if (!check.ok) { reasons.push(check.reason === 'empty' ? 'That image is empty.' : check.reason === 'size' ? 'That image is larger than 5 MiB.' : 'Attach a PNG, JPEG, GIF or WebP image.'); continue }
   accepted.push({ id: ++attachmentSeq, file, preview: URL.createObjectURL(file) })
   count++; bytes += file.size
  }
  if (accepted.length) attachments = [...attachments, ...accepted]
  message = reasons.length === 1 ? reasons[0] : reasons.length ? `${reasons.length} images were refused. ${reasons[0]}` : ''
 }
 function removeImage(id: number) {
  const item = attachments.find(a => a.id === id)
  if (item) URL.revokeObjectURL(item.preview)
  attachments = attachments.filter(a => a.id !== id)
  message = ''
 }
 function pasted(event: ClipboardEvent) {
  const files = imageFiles(event.clipboardData?.items)
  if (!files.length) return
  event.preventDefault(); addImages(files)
 }
 // YOLO: the account setting, the confirmation, and whether this start was confirmed. It is never remembered; changing the
 // machine or the agent drops it, because the confirmation named them. A start in a new microVM is confirmed for that
 // microVM, so the yes is kept as the machine becomes it.
 let yoloSetting = $state<YoloSetting | null>(null), yoloOpen = $state(false), yoloChosen = $state(false), yoloPending = $state(false), yoloFailed = $state(false)
 let yoloRadio = $state<HTMLInputElement>()
 const yoloSelected = $derived(operation ? !!operation.launch.yolo : yoloChosen || yoloPending)
 // Why YOLO cannot even be offered. A machine that refuses it is named here too, since this dialog has one machine in view.
 const yoloWhy = $derived.by(() => {
  if (!yoloSetting) return yoloFailed ? 'Couldn’t read the account setting. Choose YOLO to try again.' : 'Reading the account setting…'
  if (!yoloSetting.allowed) return 'An owner or admin can allow YOLO for this account in Settings.'
  if (!machine) return ''
  if (!chosenTool || !CATALOGUE.find(a => a.id === chosenTool)?.yolo) return 'This agent has no option reet can use for that.'
  if (!machine.capabilities?.yolo) return `${machine.host} doesn’t accept YOLO sessions.`
  return ''
 })
 const yoloGateList = $derived.by((): YoloGate[] => {
  const account = yoloSetting?.allowed === true
  const name = machine?.host || 'That machine'
  const agentOk = !!CATALOGUE.find(a => a.id === chosenTool)?.yolo
  const machineOk = !!machine?.capabilities?.yolo
  return [
   { label: 'Your account allows YOLO', ok: account, detail: account ? (yoloSetting?.changedBy ? `set by ${yoloSetting.changedBy}` : 'set by an owner') : yoloSetting ? 'An owner or admin can allow YOLO for this account in Settings.' : yoloFailed ? 'Couldn’t read the account setting.' : 'Reading the account setting…' },
   { label: `${name} accepts YOLO sessions`, ok: machineOk, detail: machineOk ? 'checked a moment ago' : `${name} doesn’t accept YOLO sessions.` },
   { label: 'This agent has an option reet can use', ok: agentOk, detail: agentOk ? 'the option is recorded with the launch' : 'This agent has no option reet can use for that.' },
   { label: 'Works in the folder you chose', ok: true, warning: true, detail: 'Secrets in that folder are readable to the agent. Use a throwaway worktree if unsure.' },
  ]
 })
 // The yes named the machine or its new VM, the agent and the kind of session: another of any of them asks again.
 $effect(() => { agentId; chosenTool; structured; inVM; untrack(() => { yoloChosen = false }) })
 $effect(() => { if (yoloWhy) untrack(() => { yoloChosen = false; yoloPending = false }) })
 // YOLO picked before a machine and agent are named waits for them, then asks for its confirmation.
 $effect(() => {
  if (!yoloPending || yoloOpen || locked || yoloWhy || !machine || !chosenTool) return
  untrack(() => { yoloOpen = true })
 })
 async function loadYolo() { yoloFailed = false; try { yoloSetting = await getYoloSetting() } catch { yoloSetting = null; yoloFailed = true } }
 function openYolo(): boolean {
  if (yoloChosen || yoloPending) return true
  if (yoloFailed) { void loadYolo(); return false }
  if (locked || yoloWhy) return false
  if (!machine || !chosenTool) { yoloPending = true; edited(); return true }
  yoloOpen = true
  return false
 }
 function cancelBase() { baseOpen = false; baseText = ''; baseAsked = ''; void focusAfter(() => startButton) }
 // The yes is for exactly what was asked about, and for the press that follows it.
 async function confirmBase() { baseOpen = false; baseText = ''; baseYes = baseAsked; baseAsked = ''; await tick(); await start() }
 function cancelYolo() { yoloOpen = false; yoloChosen = false; yoloPending = false; void focusAfter(() => yoloRadio) }
 function startYolo() { if (!yoloCanStart(yoloGateList)) return; yoloChosen = true; yoloPending = false; yoloOpen = false; edited() }
 const launchProvider = $derived(launchSource(chosenTool, structured, machine?.capabilities, chosenSource) || terminalSource(chosenTool, structured, machine?.capabilities, chosenSource))
 // A chat that runs what the folder brings with it needs the person's word for that folder. The word is held with
 // everything it was given for, so another machine, agent, project or folder asks again, and so does leaving the VM.
 const trustKey = $derived(JSON.stringify([agentId, chosenTool, projectSel, dir, githubVisible ? ghRepo.trim() : '', inVM, from]))
 let trustedFor = $state('')
 // What the notes below the prompt are about: a held request is what was asked for, whatever the machine offers since.
 const asked = $derived(operation ? { tool: operation.launch.tool, chat: !!operation.launch.structured, yolo: !!operation.launch.yolo, trust: !!operation.launch.trust }
  : { tool: chosenTool, chat: structured, yolo: yoloChosen, trust: trustedFor === trustKey })
 const trustNeeded = $derived(asked.chat && chatNeedsTrust(asked.tool))
 // A YOLO that still waits for its confirmation has changed nothing yet.
 const approvals = $derived(!operation && yoloPending ? 'Starts only after a confirmation.' : approvalsLine(asked.tool, toolName(asked.tool), asked.chat, asked.yolo, structuredAgent(machine?.capabilities, asked.tool)?.modes))
 const kept = $derived(asked.tool ? keptLine(asked.tool, asked.chat, prompt !== '') : '')

 // The machine's list follows the machine and agent. A read failure is a status line: suggestions, Other and Start stay.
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
   if (e instanceof UnauthorizedError || e instanceof TerminalError && e.status === 401) { onsignedout?.(new UnauthorizedError()); return }
   const sentence = `Couldn’t read ${machine?.host || 'the machine'}’s models just now. Favourites and suggestions still work.`
   modelList = { key, loading: false, machine: failedModels(tool, sentence, modelList.machine), error: sentence }
  }
 }
 $effect(() => {
  const key = modelKey, agentId = machine?.agentId ?? '', tool = chosenTool
  if (!key || !agentId || !tool) return
  if (untrack(() => modelList.key === key && (modelList.loading || modelList.machine))) return
  untrack(() => { void readModels(agentId, tool, key) })
 })
 async function refreshModels() {
  const key = modelKey, agentId = machine?.agentId ?? '', tool = chosenTool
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
   if (e instanceof UnauthorizedError || e instanceof TerminalError && e.status === 401) { onsignedout?.(new UnauthorizedError()); return }
   const sentence = e instanceof TerminalError && e.status === 429 ? 'Slow down a moment, then try again. The last list is still here.'
    : e instanceof TerminalError && e.status === 409 ? 'Another read is already running. Try again in a moment. The last list is still here.'
    : `Couldn’t refresh ${machine?.host || 'the machine'}’s models. The last list is still here.`
   modelList = { key, loading: false, machine: before, error: sentence }
  }
 }
 function modelOptionsFor(): SlotOption[] {
  if (!chosenTool) return []
  return modelOptions({
   tool: chosenTool, current: model, machine: modelMachine, favourites, recent: [], suggestions: modelSuggestions(chosenTool),
   selectedModel: model, host: machine?.host ?? '', agentName: toolName(chosenTool),
  }).map(o => o.value === '' ? o : {
   ...o, starLabel: starLabel(chosenTool, o.value, !!o.starred), onstar: () => { void favs.star(chosenTool, o.value, !!o.starred) },
   defaultLabel: defaultLabel(chosenTool, o.value, !!o.isDefault), ondefault: () => { void favs.setDefault(chosenTool, o.value, !!o.isDefault) },
  })
 }
 function openPicker() { if (locked || !chosenTool) return; pickerOpen = true }
 function pickModel(value: string) { explicitModel = true; modelChoice = value; modelOther = ''; edited() }
 // Choosing a project moves to its machine and borrows its defaults. "No project" is an explicit choice that keeps the
 // machine as it is and reveals the folder fields. A machine change leaves a project that belongs elsewhere, so the
 // project is chosen again rather than silently starting on the wrong one.
 const projectReady = (item: FolderProject) => machines.some(m => m.agentId === item.host && m.ready)
 function pickProject(next: string) {
  if (locked) return
  projectSel = next
  latestOverride = null
  folderChoice = ''; typedDir = ''
  browseOpen = false
  if (next === NO_PROJECT || next === GITHUB) { void loadProject(''); edited(); return }
  const item = allProjects.find(p => p.id === next)
  void loadProject(next)
  if (!item) { edited(); return }
  if (!projectReady(item)) { projectSel = ''; void loadProject(''); edited(); return }
  agentId = item.host
  edited()
 }
 function pickMachine(next: string) {
  if (locked) return
  agentId = next
  browseOpen = false
  if (pickedProject && pickedProject.host !== next) {
   projectSel = ''
   projectReadSeq++
   projectData = null
  }
  edited()
 }
 // A folder picked in the live browser fills the Folder choice, with the home kept as the empty "Home folder" value.
 function useBrowsedFolder(picked: { path: string; home: string }) {
  if (locked) return
  folderChoice = picked.path && picked.path !== picked.home ? picked.path : ''
  browseOpen = false
  edited()
 }
 // Browse requests one at a time for this dialog: the machine answers a second at once with "already listing".
 let browseQueue: Promise<unknown> = Promise.resolve()
 function browseSerial<T>(job: () => Promise<T>): Promise<T> {
  const next = browseQueue.then(job, job)
  browseQueue = next.catch(() => undefined)
  return next
 }
 // The skills this agent cannot load on the chosen machine. A failed read leaves it empty and blocks nothing.
 let lacking = $state<string[]>([])
 $effect(() => {
  const target = machine?.agentId, agent = chosenTool, chat = structured, folder = dir
  if (!target || !agent || operation) { lacking = []; return }
  const stop = new AbortController()
  const timer = setTimeout(() => {
   machineSkills(target, agent, chat, stop.signal, folder).then(answer => { if (!stop.signal.aborted) lacking = answer.missing ?? [] }, () => { if (!stop.signal.aborted) lacking = [] })
  }, 250)
  return () => { clearTimeout(timer); stop.abort() }
 })
 const lackingNamed = $derived(missingSkills(prompt, lacking))
 const lackingWhere = $derived(machine && chosenTool ? `${machine.host} for ${toolName(chosenTool)}` : '')
 let skillOpen = $state(false), skillButton = $state<HTMLButtonElement>(), promptInput = $state<HTMLTextAreaElement>()
 let promptOpen = $state(false), promptButton = $state<HTMLButtonElement>()
 function useSkill(skill: Skill) {
  const text = useSkillPrompt(skill)
  if (!text) { failed = true; message = 'That skill has no name to use it by.'; invalidMessage = true; return }
  const at = promptInput?.selectionStart ?? prompt.length, end = promptInput?.selectionEnd ?? at
  const inserted = insertSkillPrompt(prompt, text, at, end)
  prompt = inserted.text
  edited()
  void tick().then(() => { promptInput?.focus(); promptInput?.setSelectionRange(inserted.caret, inserted.caret) })
 }
 // The optional agent, model and effort a prompt suggests. Preselected only where the person has
 // not chosen those fields here, and only for the agent the suggestion was written for.
 async function applyPromptSuggestions(item: TerminalPrompt, unresolved: string[]) {
  // A model or effort the person chose also belongs to their current agent.
  // Switching it implicitly would let the rekey erase those explicit choices.
  const wanted = suggestedAgent(item, { agent: !!explicitTool, model: explicitModel, effort: explicitEffort }, availableAgents)
  if (wanted) {
   explicitTool = wanted
   // The agent rekey resets its dependent defaults. Apply template defaults
   // after that reset, using the resolved agent rather than the previous one.
   await tick()
  }
  if (locked) return
  const next = suggestedOptions(item, chosenTool, { model: explicitModel, effort: explicitEffort }, effortOptions)
  if (next.model) { explicitModel = true; modelChoice = next.model; modelOther = '' }
  if (next.effort) { explicitEffort = true; effort = next.effort }
  if (unresolved.length) {
   failed = false
   message = `Inserted “${item.title}”. ${unresolved.join(', ')} ${unresolved.length === 1 ? 'was' : 'were'} not known here, so ${unresolved.length === 1 ? 'it stays' : 'they stay'} as written.`
  }
 }
 // A saved prompt fills the opening prompt as editable text. Nothing is sent.
 function usePrompt(result: { prompt: TerminalPrompt; text: string; unresolved: string[] }) {
  const { prompt: item, text, unresolved } = result
  const at = promptInput?.selectionStart ?? prompt.length, end = promptInput?.selectionEnd ?? at
  const inserted = insertSkillPrompt(prompt, text, at, end)
  if (new TextEncoder().encode(inserted.text).length > MAX_PROMPT_BYTES) {
   failed = true; invalidMessage = true
   message = `That prompt is too long for this field. Keep it under ${MAX_PROMPT_BYTES.toLocaleString('en-GB')} bytes.`
   return
  }
  prompt = inserted.text
  edited(); void applyPromptSuggestions(item, unresolved)
  void tick().then(() => { promptInput?.focus(); promptInput?.setSelectionRange(inserted.caret, inserted.caret) })
 }
 // Typing a backslash token in the opening prompt opens the same prompts inline.
 const promptMenu = new PromptMenu(() => locked || !chosenTool)
 // A start that will get its own worktree in a saved repository: the only one a "latest code" choice means anything for.
 // The controller isolates every agent start whose folder is a saved repository, whatever the project's worktree
 // setting says, so the choice must be offered for any repository on a machine that can make a worktree.
 const launchBranch = $derived(pickedProject?.baseBranch || accountDefaults?.defaultBaseBranch || '')
 const launchesInWorktree = $derived.by(() => {
  const p = pickedProject
  if (!p || !machine || p.host !== machine.agentId || dir !== p.dir || !p.isRepo) return false
  return !!machine.capabilities?.worktree
 })
 // What Start will do, for the page's footer. An agent in a saved repository gets a worktree of its own, however its
 // folder was named: the controller sees to it (isolateWorktree). Only a terminal on a chosen project is sent the
 // account's base branch; any other start has the project's own, or the one the repository's remote calls its default.
 function workFolder(p: (typeof allProjects)[number], accountBase: boolean): string {
  if (!p.isRepo || p.copiedFrom || !machine?.capabilities?.worktree) return p.dir
  const base = p.baseBranch || (accountBase && !structured ? accountDefaults?.defaultBaseBranch : '')
  return `New worktree of ${p.dir}${base ? `, from ${base}` : ''}`
 }
 const code = $derived.by(() => {
  if (githubVisible) {
   const known = machine && ghParsed && !inVM ? repoProject(allProjects, { host: machine.agentId, repo: `${ghParsed.owner}/${ghParsed.repo}` }) : undefined
   return known ? workFolder(known, true) : ghParsed ? `Clone ${ghParsed.owner}/${ghParsed.repo}` : ''
  }
  if (folderVisible) {
   if (folderChoice === TYPED && !dir) return ''
   const saved = repoProjectAt(allProjects, agentId, dir)
   return saved ? workFolder(saved, false) : dir || 'Home folder'
  }
  if (!pickedProject) return ''
  if (savedInVM) return from === 'folder' ? `Copy ${pickedProject.dir}` : `Clone ${projectRepo}`
  return workFolder(pickedProject, true)
 })
 // The steps a press was made on stay while that start runs, since its machine becomes the VM and its code the clone. Who
 // works there is read again: the project or the VM may bring another agent, or a chat. A held request keeps its own.
 let pressed = $state<PlanStep[] | null>(null)
 const current = $derived(startPlan({ host: machine?.host ?? '', newVM: inVM, code, tool: chosenTool, chat: structured, source: launchProvider }))
 const asPressed = $derived(pressed ? [...pressed.slice(0, -1), current[current.length - 1]] : current)
 const plan = $derived(operation ? operation.plan : locked ? asPressed : current)
 // Other projects on this machine the agent may also work in or read (with-dirs-v1). Terminal agents only: a chat has one folder.
 // A pick for a project that no longer fits (another machine, another main project) is simply not in withChosen, so nothing resets it.
 const MAX_WITH = 4
 let withPicks = $state<Record<string, 'change' | 'reference' | undefined>>({})
 const withOffered = $derived(usingProject && !savedInVM && !structured && machine?.capabilities?.with ? allProjects.filter(p => p.id !== pickedProject?.id && p.host === machine.agentId) : [])
 const withChosen = $derived(withOffered.filter(p => withPicks[p.id]).slice(0, MAX_WITH))
 function toggleWith(id: string, on: boolean) { withPicks = { ...withPicks, [id]: on ? 'change' : undefined } }
 const latestChoice = $derived<LatestChoice>(latestOverride === null ? (startsFromLatest(pickedProject, accountDefaults ?? {}) ? 'github' : 'machine') : latestOverride ? 'github' : 'machine')
 const promptContext = $derived({ project: pickedProject?.name, branch: pickedProject?.baseBranch || '', folder: pickedProject?.dir || typedDir || '', sessionTitle: promptTitle(prompt) })
 function typedPrompt(event: Event) {
  const input = event.currentTarget as HTMLTextAreaElement
  prompt = input.value
  promptMenu.typed(input.value, input.selectionStart ?? input.value.length)
 }
 function pickPrompt(result: { prompt: TerminalPrompt; text: string; unresolved: string[] }) {
  const out = promptMenu.insert(prompt, result.text, MAX_PROMPT_BYTES)
  if (!out) return
  if ('error' in out) { failed = true; message = out.error; return }
  prompt = out.draft
  edited(); void applyPromptSuggestions(result.prompt, result.unresolved)
  void tick().then(() => { promptInput?.focus(); promptInput?.setSelectionRange(out.caret, out.caret) })
 }
 function selectTool(next: string) { if (locked) return; explicitTool = next; tool = next; edited() }

 // The project is read once for its own defaults; a failure falls back to the account and favourites.
 let projectReadSeq = 0
 async function loadProject(id: string) {
  // The newest selection owns projectData: an earlier read that finishes late, or after "No project", is ignored.
  const seq = ++projectReadSeq
  projectData = null
  if (!id) return
  try {
   const next = await getFolderProject(id, life.signal)
   if (seq === projectReadSeq) projectData = next
  } catch (e) {
   if (seq !== projectReadSeq) return
   if (!life.signal.aborted && (e instanceof UnauthorizedError || e instanceof TerminalError && e.status === 401)) onsignedout?.(new UnauthorizedError())
   else if (!life.signal.aborted) projectData = null
  }
 }
 async function loadAccount() {
  try {
   const answer = await getProfile()
   if (life.signal.aborted) return
   accountDefaults = { defaultTool: answer.profile.defaultTool, defaultModel: answer.profile.defaultModel, defaultEffort: answer.profile.defaultEffort, defaultClineSource: answer.profile.defaultClineSource, defaultBaseBranch: answer.profile.defaultBaseBranch, worktreesByDefault: answer.profile.worktreesByDefault, pullLatestByDefault: answer.profile.pullLatestByDefault }
  } catch (e) {
   if (!life.signal.aborted && e instanceof UnauthorizedError) onsignedout?.(e)
   else if (!life.signal.aborted) accountDefaults = null
  }
 }

 function shutdown(returnFocus: boolean) {
  life.abort()
  pickerOpen = false
  prompt = ''
  operation = null
  for (const item of attachments) URL.revokeObjectURL(item.preview)
  attachments = []
  const target = opener
  if (returnFocus && target?.isConnected) void tick().then(() => target.focus())
 }
 // While a request is in flight the dialog stays: closing would forget a start that may still happen. The 15-second abort ends the wait.
 function close() { if (busy) return; shutdown(true); onclose() }
 // The person's words and project go on to another way of working; shutdown clears the prompt, so they are read first.
 function handoff(to: 'later' | 'factory') {
  if (busy || !onhandoff) return
  const text = prompt, project = pickedProject?.id ?? '', hand = onhandoff
  shutdown(false); hand(to, text, project); onclose()
 }
 // Another agent's work order pasted here would start as an ordinary prompt; Factory reads it and opens its plan instead.
 const workOrder = $derived(delivery && isWorkOrder(prompt))
 // Offered, the work order line stands in for the prompt's own error (a work order starts with a dash), saying where it goes instead.
 const offerOrder = $derived(workOrder && !!onhandoff && !attachments.length && !locked)
 // The hand-off is read before onclose: a parent may derive it from the state that onclose clears.
 function addMachine() { if (busy) return; const add = onaddmachine; shutdown(false); onclose(); add?.() }

 const LOST_TAIL = 'Check your sessions before starting another. If you close this and start again, a second agent may start.'
 const LOST = `We didn't hear back, so the agent may have started. ${LOST_TAIL}`
 // A refusal the server gave for certain: nothing started, so the person may change the fields and start again.
 const definite = (e: unknown) => e instanceof TerminalError && [400, 401, 403, 404, 409, 422].includes(e.status)
 const field = (name: string) => form?.querySelector<HTMLElement>(`#${CSS.escape(`${id}-${name}`)}`)
 // Focus after the fieldset and button are enabled again, so it never drops to the page.
 async function focusAfter(target: () => HTMLElement | null | undefined) { await tick(); if (!life.signal.aborted) (target() ?? startButton)?.focus() }
 function focusFor(where: string) {
  if (where === 'project') return projectSelect
  if (where === 'machine') return field('machine')
  if (where === 'tool') return field('tool')
  if (where === 'model') return modelButton
  if (where === 'effort') return effortSelect
  if (where === 'folder') return folderChoice === TYPED ? field('dir') : field('folder')
  if (where === 'prompt') return field('prompt')
  return startButton
 }
 // The shared source control saves the default through the account profile; this dialog only keeps its copy.
 function rememberSourceDefault(saved: string) {
  accountDefaults = { ...(accountDefaults ?? {}), defaultClineSource: saved }
 }
 // A mistake the dialog already shows stops a start where it stands, with the field it is in.
 function mistaken(): boolean {
  const invalid = modelError ? ['model', modelError] : effortError ? ['effort', effortError] : dirError ? ['dir', dirError] : promptError ? ['prompt', promptError] : null
  if (invalid) { failed = true; message = invalid[1]!; invalidMessage = true; field(invalid[0]!)?.focus(); return true }
  if (imageReason) { failed = true; field('prompt')?.focus(); return true }
  if (trustNeeded && !asked.trust) { failed = true; invalidMessage = true; message = 'Tick “I trust this folder” to start the chat.'; field('trust')?.focus(); return true }
  return false
 }
 // chained: the VM or clone this press asked for is ready, and the same press goes on to the session.
 async function start(chained = false) {
  if (busy || cloning || checking || life.signal.aborted) return
  pickerOpen = false
  attempted = true
  if (!chained) pressed = null
  if (!operation && yoloPending && !yoloChosen && !yoloWhy && machine && chosenTool) { yoloOpen = true; return }
  if (!operation && (githubVisible || inVM)) {
   // A repository From GitHub: make it a project first (its clone, or the project already there), then start on it as
   // on any project, worktree and base branch included. The dialog can be closed while it clones; the clone carries on.
   // A saved project started in a VM is the same start: the VM clones its repository, like the project.
   if (projectBlocked || blocked || !machine) return
   const like = githubVisible ? '' : pickedProject?.id ?? ''
   const repo = like ? projectRepo : ghRepo
   if (!like && !ghParsed) { ghLeft = true; failed = true; invalidMessage = true; message = ghRepo.trim() ? 'Write the repository as owner/name, or paste its github.com link.' : 'Choose a repository, or type owner/name.'; field('gh-repo')?.focus(); return }
   // Said before a VM is made or anything is cloned for a start that would then be refused.
   if (mistaken()) return
   const host = machine.agentId, name = machine.host, vm = inVM, yolo = yoloChosen, trusted = asked.trust, wanted = chosenTool
   pressed = current
   cloning = true; failed = false; invalidMessage = false
   message = vm ? `Starting a reet microVM on ${name}…` : `Getting ${ghParsed!.owner}/${ghParsed!.repo} ready on ${name}…`
   const unread = vm && vmUnread?.host === host && vmUnread.repo === repo && vmUnread.like === like ? vmUnread.ready : undefined
   vmUnread = undefined
   const ready = unread ?? await cloneForStart(host, name, repo, allProjects, life.signal, { vm, like, from, onwaiting: line => { if (!life.signal.aborted) message = line } })
   cloning = false
   if (life.signal.aborted) return
   if ('signedout' in ready) { if (onsignedout) onsignedout(ready.signedout); else { failed = true; message = 'You were signed out. Sign in again, then start.' } return }
   if ('sentence' in ready) { failed = true; message = ready.sentence; void focusAfter(() => ready.field === 'repo' ? field('gh-repo') : ready.field === 'host' ? field('machine') : startButton); return }
   if (!added.some(a => a.id === ready.project.id)) added = [...added, ready.project]
   if (vm) {
    // The project's machine is the new VM, which no list of machines names: the fleet does.
    cloning = true
    const made = await terminalFleet(life.signal).then(fleet => sessionMachines([], fleet.vms, [{ agentId: ready.project.host }])[0], () => undefined)
    cloning = false
    if (life.signal.aborted) return
    if (!made) { vmUnread = { host, repo, like, ready }; failed = true; message = 'The microVM is ready, but its details could not be read. Start again to read them: reet uses the microVM it made.'; void focusAfter(() => startButton); return }
    vmMachine = made
   }
   // The machine becomes its VM, and a change of machine puts the model, thinking, source and session kind back to
   // their defaults. What the person chose by hand for this start is put back once the VM's project has been read.
   const byHand = vm ? { explicitModel, modelChoice, modelOther, explicitEffort, effort, explicitSource, sourceChoice, sessionTouched, structured } : undefined
   projectSel = ready.project.id
   agentId = ready.project.host
   // The project's own agent, model and thinking apply, as when it is chosen by hand: wait for them before starting.
   message = `Reading ${ready.project.name}…`
   cloning = true
   await loadProject(ready.project.id)
   cloning = false
   if (life.signal.aborted) return
   message = ''
   await tick()
   if (byHand) {
    if (byHand.explicitModel) { explicitModel = true; modelChoice = byHand.modelChoice; modelOther = byHand.modelOther }
    if (byHand.explicitEffort) { explicitEffort = true; effort = byHand.effort }
    if (byHand.explicitSource) { explicitSource = true; sourceChoice = byHand.sourceChoice }
    if (byHand.sessionTouched) { sessionTouched = true; structured = byHand.structured }
    await tick()
   }
   // The word given for this code goes with it to where it was cloned.
   if (trusted && chosenTool === wanted) trustedFor = trustKey
   // The yes named the new microVM: it stands, unless the agent changed or the microVM refuses YOLO.
   if (vm && yolo && chosenTool === wanted && !yoloWhy) yoloChosen = true
   // A start in a VM that is not the one the person asked for stops and says so: one without the agent that was chosen, one without the skills its host's
   // library gives it, or one where YOLO, confirmed for it, cannot be used.
   const lacks = !!wanted && chosenTool !== wanted
   const pause = !vm ? '' : [lacks ? `The microVM is ready, but it has no ${toolName(wanted)}. ${chosenTool ? `Start again to start ${toolName(chosenTool)} there, or choose another agent.` : 'Choose another agent.'}` : '',
    ready.withoutSkills ? 'The microVM is ready, but its skills had not arrived. Start again to carry on without them.' : '',
    yolo && !yoloChosen && !lacks ? `${ready.withoutSkills ? 'YOLO' : 'The microVM is ready, but YOLO'} cannot be used there: ${yoloWhy.replace(/\.$/, '')}. Start to be asked.` : ''].filter(Boolean).join(' ')
   if (pause) { message = pause; void focusAfter(() => startButton); return }
   return start(true)
  }
  if (!operation) {
   // The yes belongs to this press: it is taken and let go here, before anything can bail, so nothing that happens next
   // (a machine that stopped taking sessions, a project list that reloaded) can spend it on another start.
   const yes = baseYes; baseYes = ''
   if (projectBlocked || blocked || !machine) return
   // The errors are derived, so they already count this attempt; no await here, or a second press could slip past the busy guard.
   if (mistaken()) return
   const launch: LaunchRequest & { tool: string } = { tool: chosenTool }
   if (structured) { launch.structured = true; if (chatNeedsTrust(chosenTool)) launch.trust = true }
   if (model) launch.model = model
   if (effort) launch.effort = effort as NonNullable<LaunchRequest['effort']>
   if (launchProvider) launch.provider = launchProvider
   if (dir) launch.dir = dir
   if (prompt) launch.prompt = prompt
   if (yoloChosen && !yoloWhy) launch.yolo = true
   const chosenProject = pickedProject
   const onProject = !!chosenProject && machine.agentId === chosenProject.host && dir === chosenProject.dir
   if (onProject) launch.projectId = chosenProject.id
   if (onProject && withChosen.length) launch.with = withChosen.map(p => ({ projectId: p.id, label: withPicks[p.id]! }))
   // A chosen project that is a repository always starts in a worktree of its own, from its own base branch: the
   // controller isolates such a start whatever the project's worktree setting says, so the dialog asks for it too. A
   // chat leaves that to the controller, and the latest-code choice travels with either. A project that is not a
   // repository keeps its own folder, and so does a copy of a project's folder in a VM: its work is what comes back.
   if (onProject && !structured && chosenProject?.isRepo && !chosenProject.copiedFrom && machine.capabilities?.worktree) {
    launch.worktree = crypto.randomUUID().replaceAll('-', '')
    launch.project = projectSlug(chosenProject.name)
    const base = chosenProject.baseBranch || accountDefaults?.defaultBaseBranch || ''
    if (base) launch.base = base
   }
   if (launchesInWorktree && latestOverride !== null) launch.pullLatest = latestOverride
   const host = machine.host, agent = machine.agentId
   // Starting from GitHub's latest means the base check has nothing to warn about: the worktree is cut from GitHub's
   // commit, whatever the machine's own branch holds.
   const startsLatest = latestOverride === null ? startsFromLatest(chosenProject, accountDefaults ?? {}) : latestOverride
   if (!startsLatest && yes !== baseKey(agent, launch)) {
    // Before the images and before the create: a no leaves nothing behind. The confirmation's button starts it.
    checking = true; failed = false; invalidMessage = false
    message = `Checking where this starts on ${host}…`
    // The saved repository this folder is, as the controller finds it; the chosen project is the fallback when the
    // page was handed no list to look in.
    const repo = repoProjectAt(allProjects, agent, dir) ?? (onProject && chosenProject?.isRepo ? chosenProject : null)
    const say = await baseQuestion(agent, host, launch, repo, life.signal, undefined, true)
    checking = false; message = ''
    if (life.signal.aborted) return
    if (say) { baseText = say; baseHost = host; baseAsked = baseKey(agent, launch); baseOpen = true; return }
   }
   const taskTitle = promptTitle(prompt) || titleFor(chosenTool, dir)
   // Who named the session comes from the typed task, never from the image paths appended to it below.
   launch.titleOrigin = titleOriginFor(prompt)
   if (attachments.length) {
    // The images go to the machine before the session exists; their paths join the opening prompt.
    busy = true
    const references: string[] = []
    try {
     for (let i = 0; i < attachments.length; i++) {
      message = attachments.length === 1 ? 'Attaching the image…' : `Attaching image ${i + 1} of ${attachments.length}…`
      const uploaded = await launchUpload(machine.agentId, attachments[i].file, life.signal)
      rememberUpload(attachments[i].file, attachments[i].file.name, uploaded.path, uploaded.reference)
      references.push(uploaded.reference)
     }
    } catch (e) {
     busy = false
     if (life.signal.aborted) return
     if (e instanceof UnauthorizedError || e instanceof TerminalError && e.status === 401) { onsignedout?.(new UnauthorizedError()); return }
     failed = true
     message = `Couldn't attach that image. ${refusalSentence(e)}`
     void focusAfter(() => startButton)
     return
    }
    if (life.signal.aborted) return
    launch.prompt = imagePrompt(launch.prompt ?? '', references)
    if (new TextEncoder().encode(launch.prompt).length > MAX_PROMPT_BYTES) {
     // The machine rejects a prompt over the limit, so catch the paths' extra bytes before it is asked to start.
     busy = false; failed = true; invalidMessage = true
     message = `The image paths push the opening prompt past ${MAX_PROMPT_BYTES.toLocaleString('en-GB')} bytes. Shorten the prompt or remove an image.`
     void focusAfter(() => field('prompt'))
     return
    }
   }
   operation = { agentId: machine.agentId, host: machine.host, requestId: crypto.randomUUID(), title: taskTitle, launch, plan: asPressed }
  }
  const op = operation
  busy = true; failed = false; invalidMessage = false
  message = `Starting ${toolName(op.launch.tool)} on ${op.host}… this can take a few seconds.`
  try {
   const session = await createTerminal(op.agentId, op.requestId, op.title, 100, 30, AbortSignal.any([life.signal, AbortSignal.timeout(structured ? 60000 : 15000)]), op.launch)
   if (life.signal.aborted) return
   for (const item of attachments) URL.revokeObjectURL(item.preview)
   attachments = []
   // Answered, but the machine did not start it: nothing is running, so this request is done and the next Start is a new one.
   const notStarted = notStartedText(session.state)
   if (notStarted) {
    operation = null; failed = true; message = notStarted; busy = false
    void focusAfter(() => startButton)
    return
   }
   const started = onstarted
   // The request is done, so nothing of it is kept, and the dialog's own work stops before the page takes the session.
   life.abort(); prompt = ''; operation = null
   if (started(session) === 'leaving') {
    // The page is going to the session. Stay Starting… so a second press, Close or Escape does nothing in the moment before
    // the next page arrives.
    message = `Opening ${session.title}…`
    leave(session)
    return
   }
   shutdown(false)
   onclose()
  } catch (e) {
   if (life.signal.aborted) return
   failed = true
   if (definite(e)) {
    const err = e as TerminalError
    operation = null
    message = refusalText(err.status, err.code, err.message)
    busy = false
    if (err.status === 401 && onsignedout) { const signedOut = onsignedout; shutdown(false); onclose(); signedOut(new UnauthorizedError()); return }
    void focusAfter(() => focusFor(refusalField(err.status, err.code)))
   } else {
    message = e instanceof TerminalError && e.status === 503 ? `${refusalText(503)} ${LOST_TAIL}` : LOST
    busy = false
    void focusAfter(() => startButton)
   }
  } finally {
   if (!life.signal.aborted) busy = false
  }
 }

 // While the page is leaving: if it never goes, let go after a few seconds and hand the session back, so a modal never stays
 // with no way out; if the browser brings the page back from its cache on Back, close at once. Once the page has gone
 // (pagehide), the timer stops: a page restored later is not a failed start.
 const LEAVE_MS = 5000
 let stopLeaving = () => {}
 function leave(session: TerminalSession) {
  const failed = onleavefailed
  const done = () => { clearTimeout(timer); removeEventListener('pagehide', gone); removeEventListener('pageshow', back); stopLeaving = () => {} }
  const letGo = () => { done(); shutdown(true); onclose(); failed?.(session) }
  const gone = () => clearTimeout(timer)
  const back = (e: PageTransitionEvent) => { if (!e.persisted) return; done(); shutdown(true); onclose() }
  const timer = setTimeout(letGo, LEAVE_MS)
  addEventListener('pagehide', gone)
  addEventListener('pageshow', back)
  stopLeaving = done
 }

 function edited() { if (invalidMessage) { invalidMessage = false; message = ''; failed = false } }

 onMount(() => {
  void tick().then(() => projectSelect?.focus({ preventScroll: true }))
  // A phone opens the picker as the shared bottom sheet; a mouse gets the popover.
  const coarse = matchMedia('(pointer: coarse)')
  const readPointer = () => { touch = coarse.matches }
  readPointer()
  coarse.addEventListener?.('change', readPointer)
  // The profile is read even without a project, so a machine card or the workspace gets the account defaults.
  void favs.load()
  void loadAccount()
  void loadYolo()
  if (projectId) void loadProject(projectId)
  return () => { stopLeaving(); life.abort(); prompt = ''; for (const item of attachments) URL.revokeObjectURL(item.preview); coarse.removeEventListener?.('change', readPointer) }
 })
</script>

<LaunchPage title="Start an agent" onback={close} {busy}>
 <form class="sheet" bind:this={form} oninput={edited} onsubmit={(event) => { event.preventDefault(); void start() }}>
  <!-- While everything is locked there is nothing to tab to in here, so the scrolling part takes focus itself and can be read. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="body" tabindex={locked ? 0 : undefined} role={locked ? 'region' : undefined} aria-label={locked ? 'Your choices' : undefined}>
  <fieldset disabled={locked} class="agent-grid">
   <div class="agent-config">
   <div class="group" role="group" aria-labelledby={`${id}-where`}>
    <div class="group-head"><h2 id={`${id}-where`}>Where it works</h2>{#if onaddmachine}<button type="button" class="linklike add-machine" onclick={addMachine}>Add a machine</button>{/if}</div>
   <div class="field">
    <label for={`${id}-project`}>Project</label>
    <select id={`${id}-project`} bind:this={projectSelect} value={projectSel} aria-required="true" aria-describedby={projectBlocked ? `${id}-project-error` : undefined} onchange={(event) => pickProject((event.currentTarget as HTMLSelectElement).value)}>
     <option value="" disabled>Choose a project</option>
     {#each allProjects as item (item.id)}<option value={item.id} disabled={item.id !== projectSel && !projectReady(item)}>{item.name}{item.machine ? ` · ${item.machine}` : ''}{projectReady(item) ? '' : ' · machine not ready'}</option>{/each}
     <option value={GITHUB}>A repository from GitHub…</option>
     <option value={NO_PROJECT}>No project — start in a folder</option>
    </select>
    {#if projectBlocked}<p class="reason" class:hint={!projectSel} id={`${id}-project-error`}>{projectBlocked}</p>{/if}
   </div>
   <div class="field">
    <label for={`${id}-machine`}>Machine</label>
    <select id={`${id}-machine`} bind:this={machineSelect} value={agentId} aria-required="true" aria-describedby={blocked ? `${id}-blocked` : undefined} onchange={(event) => pickMachine((event.currentTarget as HTMLSelectElement).value)}>
     {#if !machine}<option value="" disabled>Choose a machine</option>{/if}
     {#each machines as item (item.agentId)}<option value={item.agentId} disabled={!item.ready}>{item.host}{item.ready ? '' : ' · not ready'}</option>{/each}
     {#if vmMachine && machine === vmMachine}<option value={vmMachine.agentId}>{vmMachine.host}</option>{/if}
    </select>
    {#if blocked}<p class="reason" class:hint={blocked === 'Choose a machine.'} id={`${id}-blocked`}><Sentence text={blocked} /></p>
    {/if}
   </div>
   {#if githubVisible}
    {@const known = machine && ghParsed ? repoProject(allProjects, { host: machine.agentId, repo: `${ghParsed.owner}/${ghParsed.repo}` }) : undefined}
    <div class="field">
     <label for={`${id}-gh-repo`}>Repository</label>
     <RepoField id={`${id}-gh-repo`} {machine} bind:value={ghRepo} problem={ghProblem} disabled={locked} onleave={() => (ghLeft = true)} onsignedout={(e) => onsignedout?.(e)} />
     {#if inVM && ghParsed && machine}<p class="hint">reet destroys the microVM once its sessions are done, unless its clone holds work that isn't on GitHub.</p>
     {:else if known}<p class="hint">Starts in your project {known.name}, {known.dir}.</p>
     {:else if ghParsed && machine}<p class="hint">reet clones it to {cloneFolder(ghParsed)} on {machine.host} and starts the agent there. Once its sessions are done reet removes the clone, unless that would lose work.</p>{/if}
    </div>
   {/if}
   {#if folderVisible}
    <div class="field">
     <label for={`${id}-folder`}>Folder</label>
     <div class="folder-row">
      <select id={`${id}-folder`} bind:value={folderChoice}>
       {#each folderOptions as folder (folder.path)}<option value={folder.path}>{folder.label}</option>{/each}
       <option value={TYPED}>Type a path…</option>
      </select>
      {#if canBrowse && machine}
       <button type="button" class="btn browse" aria-expanded={browseOpen} aria-controls={browseOpen ? `${id}-browser` : undefined} onclick={() => { if (!locked) browseOpen = !browseOpen }}>{browseOpen ? 'Hide browser' : 'Browse…'}</button>
      {/if}
     </div>
     {#if folderChoice === TYPED}
      <label for={`${id}-dir`} class="sub">Folder path</label>
      <input id={`${id}-dir`} bind:value={typedDir} autocomplete="off" spellcheck="false" placeholder="/home/you/work/site" aria-invalid={dirError ? 'true' : undefined} aria-describedby={dirError ? `${id}-dir-error ${id}-dir-hint` : `${id}-dir-hint`} />
      {#if dirError}<p class="reason" id={`${id}-dir-error`}>{dirError}</p>{/if}
      <p class="hint" id={`${id}-dir-hint`}>The machine decides whether it can start there. It must be inside the home folder it was enrolled with.</p>
     {/if}
     {#if browseOpen && canBrowse && machine}
      <div id={`${id}-browser`} class="browser-slot">
       <FolderBrowser agentId={machine.agentId} host={machine.host} session={browseSession} start={adHocDir} chosen={adHocDir} serial={browseSerial} onuse={useBrowsedFolder} />
      </div>
     {/if}
    </div>
   {/if}
   <RunsChoice {id} choice={blocked && !runs?.offer ? undefined : runs} describedby={savedInVM && from === 'github' ? `${id}-clone-hint` : ''} host={machine?.host ?? ''} {onMachine} {from} disabled={locked} onchange={next => { onMachine = next.onMachine; from = next.from; edited() }} />
   {#if savedInVM && pickedProject && from === 'github'}<p class="hint" id={`${id}-clone-hint`}>{pickedProject.baseBranch ? `The agent works on a branch from ${pickedProject.baseBranch}. ` : ''}Work in {pickedProject.dir} that isn't on GitHub is not in the clone. reet destroys the microVM once its sessions are done, unless the clone holds work that isn't on GitHub.</p>{/if}
   {#if launchesInWorktree && !savedInVM}
    <LatestCodeChoice agentId={machine!.agentId} host={machine!.host} dir={pickedProject!.dir} base={launchBranch}
      value={latestChoice} disabled={locked}
      onstate={(state, key) => { latestState = state; latestStateKey = key }}
      onchange={(choice) => { latestOverride = choice === 'github'; baseYes = ''; baseAsked = ''; baseOpen = false; edited() }} />
   {/if}
   {#if withOffered.length}
    <details class="with" aria-labelledby={`${id}-with-label`} aria-describedby={`${id}-with-why`}>
     <summary><span id={`${id}-with-label`}>Also in this session <span class="optional">(optional)</span></span>{#if withChosen.length}<span class="with-count">{withChosen.map(p => p.name).join(', ')}</span>{/if}</summary>
     <div class="field">
     {#each withOffered as item (item.id)}
      {@const on = withChosen.some(p => p.id === item.id)}
      <div class="with-row" class:on>
       <label><input type="checkbox" checked={on} disabled={!on && withChosen.length >= MAX_WITH} onchange={(event) => toggleWith(item.id, (event.currentTarget as HTMLInputElement).checked)} />{item.name}</label>
       {#if on}
        <select aria-label={`${item.name}: how this session uses it`} value={withPicks[item.id]} onchange={(event) => { withPicks = { ...withPicks, [item.id]: (event.currentTarget as HTMLSelectElement).value as 'change' | 'reference' } }}>
         <option value="change">Change</option>
         <option value="reference">Reference</option>
        </select>
       {/if}
      </div>
     {/each}
     <p class="hint" id={`${id}-with-why`}>{withChosen.length >= MAX_WITH ? `Up to ${MAX_WITH} projects. ` : ''}{launchesInWorktree ? 'Each repository gets its own worktree, like this one. ' : 'This session does not use a worktree, so these projects are used where they are. '}Reference tells the agent to leave a project as it is. It is a request, not a lock.</p>
     </div>
    </details>
   {/if}
   </div>
   <div class="group" role="group" aria-labelledby={`${id}-who`}>
    <div class="group-head"><h2 id={`${id}-who`}>Who does it</h2></div>
   <div class="field">
    <label for={`${id}-tool`}>Agent</label>
    <select id={`${id}-tool`} value={chosenTool} disabled={!choices.some(c => c.available)} onchange={(event) => selectTool((event.currentTarget as HTMLSelectElement).value)}>
     {#if !chosenTool}<option value="" disabled>No agent available</option>{/if}
     {#each choices as choice (choice.id)}<option value={choice.id} disabled={!choice.available}>{choice.name}{choice.available ? '' : ` · ${choice.reason}`}</option>{/each}
    </select>
   </div>

   {#if chatCapable}
    <div class="field chat-choice">
     <label for={`${id}-session`}>Session</label>
     <select use:gafferTooltip={structured} id={`${id}-session`} value={structured ? 'reet' : 'terminal'} onchange={(event) => { structured = (event.currentTarget as HTMLSelectElement).value === 'reet'; sessionTouched = true; edited() }}>
      <option value="reet">Chat</option>
      <option value="terminal">{toolName(chosenTool)} TUI</option>
     </select>

    </div>
   {/if}

   {#if chosenTool === 'opencode' && machine && !chatCapable}
    <p class="hint">This machine does not currently offer a chat for OpenCode. This starts the OpenCode TUI instead.</p>
   {/if}

   {#if signInHint}<p class="hint sign-in-hint" data-sign-in-hint>{signInHint}</p>{/if}

   {#if HINTED_TOOLS.includes(chosenTool)}
    {@const adapterHint = chatAdapterHint(chosenTool, machine)}
    {#if adapterHint}<p class="hint chat-adapter">{adapterHint.split(chatAdapterInstall(chosenTool))[0]}<code>{chatAdapterInstall(chosenTool)}</code></p>{/if}
   {/if}

   {#if sourceShown}
    <div class="field">
     <ClineSourceSelect label="Source" value={chosenSource} saved={accountDefaults?.defaultClineSource ?? ''} offered={sourceOffered.map(choice => choice.id)} note={startSource.note} disabled={locked} onsignedout={onsignedout}
      onchange={next => { sourceChoice = next; explicitSource = true; edited() }} onsaved={rememberSourceDefault} />
    </div>
   {/if}

   <div class="field">
    <label for={`${id}-model`}>Model</label>
    <button id={`${id}-model`} type="button" class="picker" bind:this={modelButton} disabled={!chosenTool}
      aria-haspopup="dialog" aria-label={`Model: ${modelLabel}`} onclick={openPicker}>
     <span class="value">{modelLabel}</span><svg class="chev" aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6" /></svg>
    </button>
    {#if modelChoice === OTHER && modelError}<p class="reason" id={`${id}-model-error`}>{modelError}</p>{/if}
   </div>

   {#if structured || effortOptions.length > 1 || effort}
    <div class="field">
     <label for={`${id}-effort`}>{structured ? 'Effort' : 'Thinking'}</label>
     <select id={`${id}-effort`} aria-describedby={effortWhy ? `${id}-effort-why` : undefined} bind:this={effortSelect} bind:value={effort} onchange={() => { explicitEffort = true; heldEffort = ''; edited() }} disabled={!chosenTool || effortOptions.length < 2 && !effort}>
      {#if effortError}<option value={effort} disabled>{effort} — unavailable</option>{/if}
      {#each effortOptions as value (value || 'default')}<option value={value}>{value || 'Agent default'}</option>{/each}
     </select>
     {#if effortError}<p class="reason" role="alert">{effortError}</p>{/if}
    </div>
    {#if effortWhy}<p class="hint" id={`${id}-effort-why`}>{effortWhy}</p>{/if}
   {/if}

   </div>
   </div>
   <div class="brief">
   <div class="field">
    <div class="label-row">
     <label for={`${id}-prompt`}>Opening prompt <span class="optional">optional</span></label>
     <span class="prompt-links">
      <button type="button" class="linklike skill-add" bind:this={promptButton} disabled={!chosenTool || locked} aria-haspopup="dialog" aria-expanded={promptOpen} onclick={() => { promptMenu.close(false); promptOpen = true }}>Use a prompt</button>
      <button type="button" class="linklike skill-add" bind:this={skillButton} disabled={!chosenTool} aria-haspopup="listbox" aria-expanded={skillOpen} onclick={() => skillOpen = !skillOpen}>Use a skill</button>
     </span>
    </div>
    <textarea id={`${id}-prompt`} bind:this={promptInput} bind:value={prompt} rows="3" disabled={locked} oninput={typedPrompt} onkeydown={event => promptMenu.keys(event)} onpaste={pasted} onblur={() => promptMenu.close(false)} aria-invalid={promptError ? 'true' : undefined} aria-describedby={`${id}-prompt-count${promptError ? ` ${id}-prompt-error` : ''}`}></textarea>
    {#if promptMenu.trigger}
     <InlinePromptMenu inline bind:this={promptMenu.el} prompts={promptMenu.library?.prompts ?? []} skills={promptMenu.library?.skills ?? {}} query={promptMenu.trigger.query} context={promptContext} loading={promptMenu.loading} error={promptMenu.error} oninsert={pickPrompt} onclose={() => promptMenu.close(false)} />
    {/if}
    <div class="prompt-tools">
     <label class="attach">Attach images<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" multiple disabled={locked || !chosenTool} onchange={(event) => { addImages(Array.from(event.currentTarget.files ?? [])); event.currentTarget.value = '' }} /></label>
     <p class="hint count" id={`${id}-prompt-count`} class:over={promptBytes > MAX_PROMPT_BYTES}>{promptBytes.toLocaleString('en-GB')} of {MAX_PROMPT_BYTES.toLocaleString('en-GB')} bytes. Secrets don't belong here.</p>
    </div>
    {#if attachments.length}
     <ul class="attachments" aria-label="Images to attach">
      {#each attachments as item (item.id)}
       <li><img src={item.preview} alt="" /><span>{item.file.name || 'image'} · {formatImageSize(item.file.size)}</span><button type="button" aria-label={`Remove ${item.file.name || 'image'}`} disabled={locked} onclick={() => removeImage(item.id)}><svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18" /></svg></button></li>
      {/each}
     </ul>
    {/if}
    {#if imageReason}<p class="reason" id={`${id}-image-error`}>{imageReason}</p>{/if}
    {#if promptError && !offerOrder}<p class="reason" id={`${id}-prompt-error`}>{promptError}</p>{/if}
    {#if lackingNamed.length && machine && chosenTool}<p class="hint missing-skills" role="status" data-missing-skills><span aria-hidden="true">!</span> {machine.host} does not have these skills for {toolName(chosenTool)} yet: {lackingNamed.join(', ')}. The agent will not find them.</p>{/if}
    {#if onhandoff && !attachments.length && !locked}
     {#if offerOrder}<p class="hint handoff" role="status" id={promptError ? `${id}-prompt-error` : undefined}><span aria-hidden="true">!</span> This is a work order from another agent. Factory reads it as pasted and opens its plan for you to review. <button type="button" class="linklike" onclick={() => handoff('factory')}>Review the work order</button></p>
     {:else}<p class="hint handoff">Not ready to start? <button type="button" class="linklike" onclick={() => handoff('later')}>Save for later</button>{#if delivery}{' '}or <button type="button" class="linklike" onclick={() => handoff('factory')}>deliver it as a reviewed change</button>{/if}. Your prompt and project go with it.</p>{/if}
    {/if}
   </div>

   <!-- Approvals: Ask me is the default. YOLO opens a confirmation first and is never remembered. -->
   <div class="approvals" role="radiogroup" aria-labelledby={`${id}-approvals-label`} aria-describedby={`${id}-approvals-why`}>
    <span class="legend" id={`${id}-approvals-label`}>Approvals</span>
    <div class="segmented">
     <label class:on={!yoloSelected}><input type="radio" name={`${id}-approvals`} value="ask" checked={!yoloSelected} disabled={locked} onchange={() => { yoloChosen = false; yoloPending = false; edited() }} />Ask me</label>
     <label class:on={yoloSelected} class:off={!!yoloWhy} title={yoloWhy || 'Starts only after a confirmation.'}>
      <input type="radio" name={`${id}-approvals`} value="yolo" bind:this={yoloRadio} checked={yoloSelected} disabled={locked || (!!yoloWhy && !yoloFailed)} onclick={(event) => { if (!yoloSelected && !openYolo()) event.preventDefault() }} onchange={(event) => { if (!yoloSelected && !openYolo()) (event.currentTarget as HTMLInputElement).checked = false }} />YOLO
     </label>
    </div>
    <div class="approvals-why" id={`${id}-approvals-why`}>
     {#if approvals}<p class="hint" class:yolo={asked.yolo}>{approvals}</p>{/if}
     {#if yoloWhy && (yoloSetting || yoloFailed)}<p class="hint">{yoloWhy}</p>{/if}
    </div>
   </div>
   {#if trustNeeded}
    <label class="trust"><input id={`${id}-trust`} type="checkbox" checked={asked.trust} disabled={locked} aria-invalid={attempted && !asked.trust ? 'true' : undefined} onchange={(event) => { trustedFor = event.currentTarget.checked ? trustKey : '' }} /><span>{chatTrustText(asked.tool)}</span></label>
   {/if}
   {#if kept}<p class="hint">{kept}</p>{/if}
   </div>
  </fieldset>

  </div>
  <footer class="launch-foot">
   <div class="launch-say"><StartPlan steps={plan} /></div>
   <div class="launch-actions">
   <p class="status" class:bad={failed} role="status" aria-live="polite" aria-atomic="true">{message}</p>
   <button type="button" class="btn quiet" disabled={busy} onclick={close}>Cancel</button>
   <button class="btn primary" type="submit" disabled={busy || cloning || (!operation && (!!projectBlocked || !!blocked || !!imageReason))} aria-busy={busy || cloning} bind:this={startButton}>{cloning ? 'Cloning…' : busy ? 'Starting…' : operation ? 'Try the same request again' : 'Start'}</button>
   </div>
  </footer>
 </form>
 {#if baseOpen}
  <BaseConfirm sentence={baseText} host={baseHost} oncancel={cancelBase} onstart={() => void confirmBase()} />
 {/if}
 {#if yoloOpen && machine}
  <YoloDialog gates={yoloGateList} tool={chosenTool} {structured} machine={inVM ? `a new reet microVM on ${machine.host}` : machine.host} oncancel={cancelYolo} onstart={startYolo} />
 {/if}
 {#if skillOpen}
  <SkillPromptPicker opener={skillButton ?? null} sheet={touch} missing={lacking} where={lackingWhere} oninsert={useSkill} onclose={() => { skillOpen = false }} />
 {/if}
 {#if promptOpen}
  <PromptPicker opener={promptButton ?? null} sheet={touch}
   context={{ project: pickedProject?.name, branch: pickedProject?.baseBranch || '', folder: pickedProject?.dir || typedDir || '', sessionTitle: promptTitle(prompt) }}
   oninsert={usePrompt} onclose={() => { promptOpen = false; void tick().then(() => promptInput?.focus()) }} />
 {/if}
 {#if pickerOpen}
  <SlotPicker label="Model" options={modelOptionsFor()} value={model} sheet={touch} opener={modelButton ?? null}
   filter="Filter models" status={modelStatusLine} statusAction={modelStatusAction}
   other={{ label: 'Other…', field: 'Model name', validate: validateModel }}
   onpick={pickModel} onclose={() => { pickerOpen = false }} />
 {/if}
</LaunchPage>

<style>
 .sheet { flex:1; display:flex; flex-direction:column; gap:14px; min-width:0 }
 .body, .brief { display:grid; min-width:0; align-content:start; gap:14px }
 .agent-config { --legend:100px; display:grid; min-width:0; align-content:start; padding:18px 20px 20px; border:1px solid var(--line); border-radius:14px; background:var(--card) }
 .group { display:grid; min-width:0; gap:8px }
 .group + .group { margin-top:14px; padding-top:14px; border-top:1px solid var(--line-soft) }
 .group-head { display:flex; align-items:baseline; justify-content:space-between; gap:12px }
 .agent-config h2,.brief .label-row label { margin:0; font:600 1.125rem/1.4 var(--sans) }
 .agent-grid { margin:0; padding:0; border:0; min-width:0; display:grid; align-items:start; gap:20px; grid-template-columns:minmax(0,1fr) }
 .brief textarea { background:var(--card); padding:16px; min-height:clamp(180px,27dvh,400px); font:1rem/1.55 var(--sans); field-sizing:content }
 /* One choice to a row, its label beside it; what is said about a choice has the row under it to itself. */
 .group .field { grid-template-columns:var(--legend) minmax(0,1fr); column-gap:12px; align-items:start }
 .group .field > :global(*) { grid-column:2 }
 .group .field > label { grid-column:1; margin:0; padding-top:9px; line-height:1.5 }
 .group .field > :is(.hint,.reason,.browser-slot) { grid-column:1/-1 }
 /* The press area reaches 44px without moving anything, and stops short of the field under it. */
 .linklike.add-machine { position:relative; min-height:0; padding:0; line-height:inherit }
 .add-machine::after { content:''; position:absolute; inset:-18px 0 -5px }
 .agent-config :is(select,button.picker) { min-height:40px }
 .agent-config button.picker { padding-inline:16px 12px }
 .brief .label-row { flex-wrap:wrap }
 .brief .label-row button { min-height:44px }
 @media(pointer:fine) { .agent-config :global(.segmented label) { min-height:32px } }
 @media(min-width:900px) {
   .agent-grid { grid-template-columns:minmax(0,1fr) clamp(400px,33vw,470px); gap:clamp(16px,2.5vw,36px) }
   .brief { grid-area:1/1 }
   .agent-config { grid-area:1/2 }
 }
 /* A laptop's window shows the whole page, with nothing to scroll for before Start. */
 @media(min-width:900px) and (max-height:860px) {
   .agent-config { padding:10px 18px }
   .group { gap:6px }
   .group + .group { margin-top:8px; padding-top:8px }
   .agent-config h2 { font-size:1rem }
 }
 @media(min-width:900px) and (max-height:860px) and (pointer:fine) {
   .agent-config :is(select,button.picker) { min-height:36px; padding-block:5px }
   .agent-config :global(.segmented label) { min-height:28px }
   .group .field > label { padding-top:7px }
 }
 @media(max-width:500px) { .agent-config { --legend:84px; padding:14px 14px 16px } }
 .field { display: grid; gap: 6px; min-width: 0; }
 .folder-row { display: flex; gap: 8px; align-items: stretch; min-width: 0; }
 .folder-row select { flex: 1 1 auto; }
 .folder-row .browse { flex: none; white-space: nowrap; min-height: 42px; }
 .browser-slot { display: flex; flex-direction: column; min-height: 0; margin-top: 4px; }
 label { font-size: 0.875rem; font-weight: 600; }
 .label-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
 .prompt-links { display: flex; align-items: center; gap: 12px; flex: none; }
 .label-row .skill-add { min-height: 28px; padding: 0; }
 label.sub { font-weight: 500; margin-top: 4px; }
 .optional { color: var(--muted); font-weight: 400; font-size: 0.875rem; }
 select, input:not([type=radio],[type=checkbox]), textarea { min-width: 0; width: 100%; min-height: 42px; padding: 8px 12px; font: inherit; color: var(--ink); background: var(--bg); border: 1px solid var(--line); border-radius: 8px; }
 .picker { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-width: 0; width: 100%; min-height: 42px; padding: 8px 12px; font: inherit; color: var(--ink); text-align: left; background: var(--bg); border: 1px solid var(--line); border-radius: 8px; cursor: pointer; }
 .picker:disabled { opacity: .55; cursor: default; }
 .picker .value { min-width: 0; overflow-wrap: anywhere; }
 .picker .chev { flex: none; color: var(--muted); }
 /* A phone zooms into a field under 16 px when it is focused; `font: inherit` above would otherwise beat app.css's rule. */
 @media (max-width: 560px) { select, input:not([type=radio],[type=checkbox]), textarea, .picker { font-size: 16px; } }
 textarea { resize: vertical; min-height: 80px; }
 [aria-invalid='true'] { border-color: var(--bad); }
 .approvals { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 14px; margin-top: 4px; }
 .approvals .legend { font-size: 0.875rem; font-weight: 600; }
 .approvals .segmented { flex: 0 1 200px; }
 .approvals-why { flex: 1 1 260px; min-width: 0; }
 .hint.yolo { color: var(--warn); }
 .trust { display: flex; align-items: flex-start; gap: 8px; min-width: 0; font-weight: 400; line-height: 1.5; cursor: pointer; }
 .trust input { flex: none; width: 18px; height: 18px; margin: 2px 0 0; accent-color: var(--accent); }
 .trust input[aria-invalid='true'] { outline: 2px solid var(--bad); outline-offset: 2px; }
 .with summary { min-height: 36px; align-content: center; cursor: pointer; font-size: 0.875rem; font-weight: 600; }
 .with-count { margin-left: 8px; color: var(--accent-text); overflow-wrap: anywhere; }
 .with input { width: 18px; height: 18px; margin: 0; flex: none; accent-color: var(--accent); }
 .with-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-width: 0; padding: 4px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); }
 .with-row.on { border-color: var(--accent); background: var(--tint); }
 .with-row label { display: inline-flex; align-items: center; gap: 8px; flex: 1 1 auto; min-width: 0; min-height: 36px; font-weight: 500; cursor: pointer; }
 .with-row select { flex: none; width: auto; min-height: 36px; padding: 4px 8px; }
 .with-row:has(input:focus-visible) { outline: 2px solid var(--accent); outline-offset: 2px; }
 @media (pointer: coarse) { .with summary, .with-row label, .with-row select, .trust, .agent-config :is(select, button.picker) { min-height: 44px; } .group .field > label { padding-top: 11px; } }
 @media (pointer: coarse) { .handoff .linklike { min-height: 44px; } }
 .hint { margin: 0; color: var(--muted); font-size: 0.875rem; line-height: 1.5; }
 .prompt-tools { display: flex; align-items: center; gap: 16px; flex-wrap: wrap; }
 .attach { position: relative; align-self: start; padding: 4px 0; color: var(--accent-text); font-size: 0.875rem; font-weight: 600; cursor: pointer; }
 .attach input { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer; }
 .attach:focus-within { outline: 2px solid var(--accent); outline-offset: 3px; }
 .attach:has(input:disabled) { opacity: .55; cursor: default; }
 .attachments { display: flex; flex-wrap: wrap; gap: 6px; margin: 0; padding: 0; list-style: none; }
 .attachments li { display: flex; align-items: center; gap: 8px; max-width: 100%; padding: 4px 6px; border: 1px solid var(--line); border-radius: 8px; font-size: 0.875rem; }
 .attachments img { width: 32px; height: 32px; object-fit: cover; border-radius: 4px; }
 .attachments span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
 .attachments button { min-width: 28px; display: inline-grid; place-items: center; border: 0; background: none; color: var(--muted); cursor: pointer; font-size: 18px; }
 .attachments button:disabled { cursor: default; opacity: .55; }
 .count { font-variant-numeric: tabular-nums; }
 .count.over { color: var(--bad); }
 .reason { margin: 0; color: var(--bad); font-size: 0.875rem; line-height: 1.5; }
 /* A choice not made yet is the next step, not a mistake: it reads as guidance until something is actually wrong. */
 .reason.hint { color: var(--muted); }
 .missing-skills { color: var(--warn); }
 /* What is happening gets the row of its buttons, under the plan. */
 .launch-foot:has(.status:not(:empty)) .launch-say { flex-basis: 100%; }
 .status.bad { color: var(--bad); }
 .linklike { justify-self: start; padding: 4px 0; min-height: 32px; font: inherit; font-size: 0.875rem; color: var(--accent-text); background: none; border: 0; text-decoration: underline; cursor: pointer; text-align: left; }
 footer .btn { min-height:44px }
</style>

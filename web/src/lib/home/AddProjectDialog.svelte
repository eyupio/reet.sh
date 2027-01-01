<script lang="ts">
  import Sentence from '../Sentence.svelte'
  import { onMount, tick, untrack } from 'svelte'
  import { SvelteMap } from 'svelte/reactivity'
  import { shell } from '../dialogShell'
  import { canAutoFocus } from '../focus'
  import { MAX_PROMPT_BYTES, cleanModel, modelSuggestions, toolChoices, toolName, validateModel, validatePrompt } from '../agentLaunch'
  import { createFavouriteModels } from '../favouriteModels'
  import { defaultEfforts, defaultLabel, effortReach, modelNamed, modelOptions, modelSaid, modelStatus, starLabel, type MachineModels, type ModelFavourite } from '../models'
  import { effortLabel } from '../catalogue'
  import { getProfile } from '../api'
  import { sourceLabel } from '../clineSource'
  import ClineMismatch from '../ClineMismatch.svelte'
  import ModelValue from '../ModelValue.svelte'
  import SlotPicker, { type SlotOption } from '../launch/SlotPicker.svelte'
  import { repoMessage, topFolder, validateFolderInput } from '../folderBrowser'
  import { browseFolder, createFolderProject, getFolderProject, listBranches, machineModels, readiness, refreshMachineModels, refusalSentence, updateFolderProject, TerminalError,
    type BrowseRepo, type BrowseResult, type FolderProject, type FolderProjectInput, type ProjectIsolation, type PullLatest, type TerminalMachine, type WorktreeDefault } from '../terminal/api'
  import { cleanPath } from '../projects'
  import { vmChoice } from '../vmHost'
  import { cleanPolicy, policyFields, policyProblem, policyWords, samePolicy, MAX_REQUIRED_CHECKS, type PolicyFields } from '../deliveryPolicy'
  import { moveLine } from '../projectVariables'
  import ProjectVariables from './ProjectVariables.svelte'
  import FolderBrowser from './FolderBrowser.svelte'
  import AddFromGitHub from './AddFromGitHub.svelte'
  import type { CloneEnd, OutstandingClone } from '../githubRepo'

  // Add a project (one folder on one machine), or change one. The folder is typed or picked by browsing the machine's folders
  // live; leaving the typed field asks the machine once whether it exists and is a repository. A machine that cannot browse
  // (offline, an older reet, browsing switched off) still takes a typed path, checked again at launch. One save per press; a
  // change names the version it was read at. The starter prompt lives only in this component while it is open: never in
  // browser storage, the URL or a log.
  let { machines, project, initialHost, opener = null, clone = null, onclone, onadded, onsignedout, onclose }: {
    machines: TerminalMachine[]
    /** The project to change, read with its starter prompt (the single read); absent adds a new one. */
    project?: FolderProject
    /** The machine a machine card's New project named, chosen before the usual browseable one; absent when adding elsewhere. */
    initialHost?: string
    opener?: HTMLElement | null
    /** The page's outstanding clone from GitHub, shown on From GitHub while it runs. */
    clone?: OutstandingClone | null
    /** A clone from GitHub has started: the page reads it until it ends. Without it there is no From GitHub choice. */
    onclone?: (clone: OutstandingClone) => void
    /** After a save: the project as the server answered it. The dialog then closes; the page shows the success line. */
    onadded: (project: FolderProject) => void
    /** Hands a lost sign-in (401) to the page, as the other dialogs do; the dialog closes. */
    onsignedout?: (e: unknown) => void
    onclose: () => void
  } = $props()

  const id = $props.id()
  // The Machines page opens Add a machine when it arrives with this fragment (as Home builds the link).
  const machinesAt = (fragment: string) => `/machines#${fragment}`
  // The project as opened (the fields start from it), and the project being changed as last read: replaced by the latest
  // version when a save meets someone else's change.
  // svelte-ignore state_referenced_locally
  const initial = project
  let editing = $state(initial)
  // The variables are read each time their fold is opened, and not before.
  let variablesOpen = $state(false), variablesChanged = $state(false)
  const session = crypto.randomUUID()
  const life = new AbortController()

  const machineFor = (agentId: string) => machines.find(m => m.agentId === agentId)
  /** Why this machine's folders cannot be listed now, or '' when they can. */
  function browseBlock(m: TerminalMachine | undefined): string {
    if (!m) return editing ? 'That machine is no longer on this account.' : 'Choose a machine.'
    const r = readiness(m)
    if (r) return r
    if (m.capabilities?.browseOff) return 'That machine has folder browsing switched off.'
    if (!m.capabilities?.browse) return 'Update reet on that machine to browse its folders.'
    return ''
  }
  // svelte-ignore state_referenced_locally
  let host = $state(initial?.host ?? (initialHost && machineFor(initialHost) ? initialHost : (machines.find(m => !browseBlock(m)) ?? machines[0])?.agentId) ?? '')
  let dir = $state(initial?.dir ?? '')
  let name = $state(initial?.name ?? '')
  let worktreeDefault = $state<WorktreeDefault>(initial?.worktreeDefault ?? 'inherit')
  let pullLatest = $state<PullLatest>(initial?.pullLatest ?? 'inherit')
  let starterPrompt = $state(initial?.starterPrompt ?? '')
  let baseBranch = $state(initial?.baseBranch ?? '')
  let defaultTool = $state(initial?.defaultTool ?? '')
  let defaultModel = $state(initial?.defaultModel ?? '')
  let defaultEffort = $state(initial?.defaultEffort ?? '')
  let defaultYolo = $state(initial?.defaultYolo ?? false)
  let policy = $state<PolicyFields>(policyFields(initial?.deliveryPolicy))
  let issueLabel = $state(initial?.issueLabel ?? '')
  // Where agents may work here: anywhere ('') or only in a worktree or a microVM. Kept on a folder that is no repository until
  // the person turns it off, so a move never does that for them.
  let isolation = $state<ProjectIsolation>(initial?.isolation ?? '')
  // No agent here on reet's YOLO. The default is Ask me while it is on; turning it off again before a save brings the choice back.
  let noYolo = $state(initial?.noYolo ?? false)
  const opensOnYolo = $derived(defaultYolo && !noYolo)
  // The machine's own agents: Cline only where the connector takes agents-v2 and reports it installed. A saved agent
  // that the machine no longer offers stays visible, so an edit elsewhere never drops it by itself.
  const agentOptions = $derived.by(() => {
    const available = toolChoices(machine).filter(c => c.available).map(c => ({ id: c.id, name: c.name, current: false }))
    if (defaultTool && !available.some(c => c.id === defaultTool)) {
      return [{ id: defaultTool, name: toolName(defaultTool), current: true }, ...available]
    }
    return available
  })
  const takesEffort = $derived(defaultEfforts(defaultTool, null, '').length > 1)
  // The levels the default model takes, where the machine says which.
  const effortOptions = $derived.by(() => defaultEfforts(defaultTool, modelMachine, defaultModel.trim()))
  // A project read without its prompt (only the single read carries it) keeps its saved prompt as it is.
  const promptKnown = $derived(!editing || editing.starterPrompt !== undefined || !editing.hasStarterPrompt)
  const machine = $derived(machineFor(host))
  // Why the machine cannot start a microVM for this project now, when its agents may work nowhere else.
  const noVM = $derived(isolation === 'vm' ? vmChoice(machine, { repo: editing?.origin || editing?.remote || '', folder: true, project: name.trim() })?.why ?? '' : '')
  const block = $derived(browseBlock(machine))
  // svelte-ignore state_referenced_locally
  let browsing = $state(!initial && !browseBlock(machineFor(host)))
  // What the machine said about each folder this dialog has seen: whether it is a repository, and the note it gave. Typing
  // a folder already asked about shows its note again without asking the machine a second time.
  type FieldNote = { text: string; kind: 'repo' | 'plain' | 'bad'; top?: string }
  const known = new SvelteMap<string, BrowseRepo>()
  const notes = new Map<string, FieldNote>()
  let fieldNote = $state<FieldNote | null>(null)
  let checkSeq = 0
  function knowSaved(p: FolderProject | undefined) {
    if (p?.isRepo) { known.set(p.dir, 'root'); notes.set(p.dir, { text: 'A git repository.', kind: 'repo' }) }
  }
  knowSaved(initial)

  let dialog = $state<HTMLDialogElement>(), folderInput = $state<HTMLInputElement>(), submitButton = $state<HTMLButtonElement>(), modelButton = $state<HTMLButtonElement>()
  let promptFold = $state<HTMLDetailsElement>(), moreFold = $state<HTMLDetailsElement>(), policyFold = $state<HTMLDetailsElement>(), issuesFold = $state<HTMLDetailsElement>()
  let busy = $state(false), message = $state(''), failed = $state(false)
  // A save met someone else's change: Save waits until the latest version is loaded, so the stale one is never sent again.
  let stale = $state(false), reloadButton = $state<HTMLButtonElement>()
  // What this person had changed when the latest version was loaded, to use again on top of it.
  type Mine = Partial<{ host: string; dir: string; name: string; worktreeDefault: WorktreeDefault; pullLatest: PullLatest; starterPrompt: string; baseBranch: string; defaultTool: string; defaultModel: string; defaultEffort: string; defaultYolo: boolean; deliveryPolicy: PolicyFields; issueLabel: string; isolation: ProjectIsolation; noYolo: boolean }>
  let mine = $state<Mine | null>(null)
  let branches = $state<string[]>([]), branchNote = $state('')
  // The project's model list and this account's favourites are suggestions only: a failed read changes the status line,
  // never Save, and Other… still takes any name the agent accepts.
  let favourites = $state<ModelFavourite[]>([]), favouriteNote = $state('')
  const favs = createFavouriteModels({ signal: life.signal, list: () => favourites, setList: next => { favourites = next }, setNote: note => { favouriteNote = note }, onsignedout: e => onsignedout?.(e) })
  type ModelRead = { key: string; loading: boolean; machine: MachineModels | null; error: string }
  let modelList = $state<ModelRead>({ key: '', loading: false, machine: null, error: '' })
  let pickerOpen = $state(false), touch = $state(false)
  // One save: exactly what is sent, kept while its outcome is unknown so Try again sends the same thing.
  let operation = $state<{ input: FolderProjectInput; lost: boolean } | null>(null)

  const folderProblem = $derived(validateFolderInput(dir))
  const ready = $derived(host !== '' && folderProblem === null)
  const promptBytes = $derived(new TextEncoder().encode(starterPrompt).length)
  const chosenRepo = $derived(known.get(dir))
  // The machine's model list follows the machine and the default agent; a read is only tried where that machine says it
  // can read models. A failure is a status line: the picker's suggestions, Other and Save stay.
  const modelKey = $derived(host && defaultTool ? `${host}\u0000${defaultTool}` : '')
  const modelMachine = $derived(modelList.key === modelKey ? modelList.machine : null)
  const modelLoading = $derived(!!modelKey && modelList.key === modelKey && modelList.loading)
  const modelReadError = $derived(modelList.key === modelKey ? modelList.error : '')
  const modelCapable = $derived(!!machine?.ready && !!machine.capabilities?.models && !machine.capabilities?.modelsOff)
  const modelShown = $derived(defaultModel ? modelNamed(modelMachine, defaultModel) : { name: 'Agent default', id: '' })
  // The billing source new Cline sessions start on (Account, Agents): the models offered are the ones it has. Read once Cline
  // is the default agent; a failed read marks nothing.
  let savedSource = $state(''), sourceRead = false
  const modelSource = $derived(defaultTool === 'cline' ? savedSource : '')
  $effect(() => {
    if (defaultTool !== 'cline' || sourceRead) return
    sourceRead = true
    void getProfile().then(answer => { savedSource = answer.profile.defaultClineSource ?? '' }).catch(() => { /* a helper only */ })
  })
  const modelStatusLine = $derived.by(() => {
    if (!defaultTool) return ''
    const parts: string[] = []
    if (modelLoading) parts.push(`Reading ${machine?.host || 'the machine'}’s models…`)
    else if (modelReadError) parts.push(modelReadError)
    else if (!machine) parts.push('That machine is no longer on this account.')
    else if (!machine.ready) parts.push(`${machine.host} is offline.`)
    else if (machine.capabilities?.modelsOff) parts.push('Models are switched off on that machine.')
    else if (machine.capabilities && !machine.capabilities.models) parts.push('Update reet on that machine to read its models.')
    else if (modelMachine) {
      const status = modelStatus(modelMachine, machine.host)
      parts.push(status.sentence, status.age ? `Read ${status.age}.` : '')
    }
    if (favouriteNote) parts.push(favouriteNote)
    return parts.filter(Boolean).join(' ')
  })

  // Browse requests one at a time for this dialog: the machine answers a second at once with "already listing".
  let queue: Promise<unknown> = Promise.resolve()
  function serial<T>(job: () => Promise<T>): Promise<T> {
    const next = queue.then(job, job)
    queue = next.catch(() => undefined)
    return next
  }

  function noteFor(r: Pick<BrowseResult, 'repo' | 'repoTop' | 'home'>): FieldNote {
    if (r.repo === 'root') return { text: 'A git repository.', kind: 'repo' }
    return { text: repoMessage(r) ?? '', kind: 'plain', top: topFolder(r) ?? undefined }
  }
  // Leaving the field: one browse of the typed folder, only when it changed and the machine can be asked.
  // The folder check in flight (one serialised browse), so a save can wait for its answer.
  let checking: { dir: string; host: string; done: Promise<void> } | null = null
  function checkFolder(): Promise<void> {
    const done = askFolder()
    checking = { dir, host, done }
    return done
  }
  async function askFolder() {
    const v = dir
    if (v === '') { fieldNote = null; return }
    const problem = validateFolderInput(v)
    if (problem) { fieldNote = { text: problem, kind: 'bad' }; return }
    const seen = notes.get(v)
    if (seen) { fieldNote = seen; void readBranches(); return }
    if (block) return
    const ask = ++checkSeq
    try {
      const r = await serial(() => browseFolder(host, { path: v, session }, life.signal))
      if (ask !== checkSeq || dir !== v || life.signal.aborted) return
      known.set(v, r.repo)
      notes.set(v, fieldNote = noteFor(r))
      void readBranches()
    } catch (e) {
      if (ask !== checkSeq || dir !== v || life.signal.aborted) return
      fieldNote = { text: refusalSentence(e), kind: 'bad' }
    }
  }
  // A save waits for the typed folder's check (it may still be on its way, or not asked yet), so what is saved about it
  // (a repository or not) is what the machine said, not a guess. A folder that cannot be checked stays unknown.
  async function folderSettled() {
    if (block || dir === '' || validateFolderInput(dir) || known.has(dir)) return
    if (checking && checking.dir === dir && checking.host === host) await checking.done
    else await checkFolder()
  }
  // Typing drops what was said about the folder, unless it is one already asked about: then its note and branch
  // suggestions come back without asking the machine again (no change event fires when the value ends where it began).
  function typed() {
    checkSeq++
    clearBranches()
    fieldNote = notes.get(dir) ?? null
    if (fieldNote) void readBranches()
  }
  function use(picked: Pick<BrowseResult, 'path' | 'home' | 'repo' | 'repoTop'>) {
    dir = picked.path
    checkSeq++
    known.set(picked.path, picked.repo)
    clearBranches()
    void readBranches()
    notes.set(picked.path, fieldNote = noteFor(picked))
    browsing = false
    edited()
    void tick().then(() => folderInput?.focus())
  }
  function machineChanged() {
    known.clear(); notes.clear(); checkSeq++; fieldNote = null; clearBranches()
    if (block) browsing = false
    else if (!editing) browsing = true
    edited()
  }
  // The base branch suggestions belong to one folder on one machine: dropped whenever the folder or machine changes, and
  // read while More defaults is open on a repository's top folder (when it opens, or when the folder becomes one). An
  // answer for a folder no longer chosen is dropped.
  let branchesFor = '', branchSeq = 0
  function clearBranches() { branchSeq++; branchesFor = ''; branches = []; branchNote = '' }
  async function readBranches() {
    const key = `${host}\u0000${dir}`
    if (!moreFold?.open || branchesFor === key || !machine?.capabilities?.branches || known.get(dir) !== 'root' || block) return
    const ask = ++branchSeq
    branchesFor = key
    try {
      const r = await listBranches(host, dir, undefined, life.signal)
      if (ask === branchSeq) { branches = r.branches; branchNote = '' }
    } catch (e) {
      if (ask === branchSeq && !life.signal.aborted) { branches = []; branchNote = refusalSentence(e) }
    }
  }

  // Opening More defaults again tries a read that failed once more.
  function foldToggled() {
    if (moreFold?.open && branchNote) branchesFor = ''
    void readBranches()
  }

  // The model and level chosen for the agent before mean nothing to a new one. The saved value loaded with an edit is left
  // for the save check to refuse, rather than changed unseen.
  function toolChanged() {
    defaultModel = ''; defaultEffort = ''
  }

  async function readModels(agentId: string, tool: string, key: string, refresh = false) {
    const before = modelList.key === key ? modelList.machine : null
    modelList = { key, loading: true, machine: before, error: '' }
    try {
      const next = await (refresh ? refreshMachineModels : machineModels)(agentId, tool, life.signal)
      if (life.signal.aborted || modelList.key !== key) return
      // An offline answer keeps the last list on screen; the status line says the machine is offline.
      modelList = { key, loading: false, machine: next.state === 'offline' && before ? { ...next, models: before.models, fetchedAt: before.fetchedAt } : next, error: '' }
    } catch (e) {
      if (life.signal.aborted || modelList.key !== key) return
      if (e instanceof TerminalError && e.status === 401) { onsignedout?.(e); return }
      const sentence = !refresh ? `Couldn’t read ${machine?.host || 'the machine'}’s models just now. Favourites, suggestions and Other still work.`
        : e instanceof TerminalError && e.status === 429 ? 'Slow down a moment, then try again. The last list is still here.'
        : e instanceof TerminalError && e.status === 409 ? 'Another read is already running. Try again in a moment. The last list is still here.'
        : `Couldn’t refresh ${machine?.host || 'the machine'}’s models. The last list is still here.`
      modelList = { key, loading: false, machine: before, error: sentence }
    }
  }
  $effect(() => {
    const key = modelKey, agentId = machine?.agentId ?? '', tool = defaultTool
    if (!key || !agentId || !tool) return
    if (untrack(() => modelList.key === key && (modelList.loading || modelList.machine))) return
    untrack(() => { void readModels(agentId, tool, key) })
  })
  function modelOptionsFor(): SlotOption[] {
    if (!defaultTool) return []
    return modelOptions({
      tool: defaultTool, current: defaultModel, machine: modelMachine, favourites, recent: [],
      suggestions: modelSuggestions(defaultTool), selectedModel: defaultModel,
      host: machine?.host ?? '', agentName: toolName(defaultTool), source: modelSource, sourceName: sourceLabel(modelSource),
    }).map(o => o.value === '' ? o : {
      ...o, starLabel: starLabel(defaultTool, o.value, !!o.starred),
      onstar: () => { if (!busy) void favs.star(defaultTool, o.value, !!o.starred) },
      defaultLabel: defaultLabel(defaultTool, o.value, !!o.isDefault), ondefault: () => { void favs.setDefault(defaultTool, o.value, !!o.isDefault) },
    })
  }
  const modelStatusAction = $derived(modelKey && modelCapable && (modelReadError || modelStatus(modelMachine, '').canRefresh)
    ? { label: 'Refresh', onclick: () => { if (machine && !modelLoading) void readModels(machine.agentId, defaultTool, modelKey, true) }, disabled: modelLoading } : undefined)
  function openPicker() { if (busy || !defaultTool) return; pickerOpen = true }
  function pickModel(value: string) { defaultModel = value; if (!effortOptions.includes(defaultEffort)) defaultEffort = ''; edited() }

  // Adding offers two ways in: a folder on a machine (the default) or a repository from GitHub that a machine clones.
  type Way = 'folder' | 'github'
  const ways = $derived(!editing && !!onclone)
  let way = $state<Way>('folder')
  let github = $state<AddFromGitHub>()
  // A From GitHub start on its way: the tabs wait for its answer, so focus is never left in a panel being hidden.
  const starting = $derived(!!github?.busy())
  function chooseWay(next: Way, focus = false) {
    way = next
    if (focus) void tick().then(() => dialog?.querySelector<HTMLElement>(`#${CSS.escape(`${id}-tab-${next}`)}`)?.focus())
  }
  function wayKeys(event: KeyboardEvent) {
    const order: Way[] = ['folder', 'github']
    const at = order.indexOf(way)
    // Two choices: either arrow moves to the other one.
    const next = event.key === 'ArrowRight' || event.key === 'ArrowLeft' ? order[1 - at] : event.key === 'Home' ? order[0] : event.key === 'End' ? order[1] : null
    if (!next) return
    event.preventDefault()
    chooseWay(next, true)
  }
  /** The page's clone ended while this dialog is open. On From GitHub the dialog closes when it is done, and a failure's
   *  sentence goes in its error slot; the answer says whether the dialog showed it, so the page need not. */
  export function cloneEnded(end: CloneEnd): boolean {
    if (life.signal.aborted || way !== 'github') return false
    if (end.state === 'done') { shutdown(true); onclose(); return true }
    return github?.ended(end) ?? false
  }
  function githubSignedOut(e: unknown) {
    if (!onsignedout) { close(); return }
    const out = onsignedout
    shutdown(false); onclose(); out(e)
  }

  // True once this component has closed its dialog, so a close the browser makes on its own can be told apart.
  let shut = false
  function shutdown(returnFocus: boolean) {
    shut = true
    life.abort()
    starterPrompt = ''
    pickerOpen = false
    operation = null
    dialog?.close()
    if (returnFocus && opener?.isConnected) opener.focus()
  }
  // While a save is in flight the dialog stays: the 15-second limit ends the wait. A From GitHub start on its way holds it
  // the same way, so a clone the controller began is always followed: once it answers, the status line and Close appear.
  function close() { if (busy || starting) return; shutdown(true); onclose() }
  // A browser closes a dialog on a second Escape even when the first was refused, without asking again. While a save or
  // a From GitHub start is on its way that close is undone, so the dialog is there when the answer comes; at any other
  // time it is a Close.
  function closedByBrowser() {
    if (shut) return
    if (busy || starting) { dialog?.showModal(); return }
    close()
  }
  // A change clears a refusal. After a lost reply the fields are locked, so Try again sends exactly what was sent.
  function edited() { if (!busy && !operation && message) { message = ''; failed = false } }

  function inputFor(): FolderProjectInput {
    const repo = known.get(dir)
    const isRepo = repo === undefined ? undefined : repo === 'root'
    const n = name.trim(), model = cleanModel(defaultModel), effort = defaultEffort, branch = baseBranch.trim()
    if (!editing) {
      const input: FolderProjectInput = { host, dir }
      if (isRepo !== undefined) input.isRepo = isRepo
      if (n) input.name = n
      input.worktreeDefault = worktreeDefault
      if (pullLatest !== 'inherit') input.pullLatest = pullLatest
      if (starterPrompt) input.starterPrompt = starterPrompt
      if (branch) input.baseBranch = branch
      if (defaultTool) input.defaultTool = defaultTool
      if (model) input.defaultModel = model
      if (effort) input.defaultEffort = effort
      if (opensOnYolo) input.defaultYolo = true
      if (noYolo) input.noYolo = true
      if (!samePolicy(policy, policyFields())) input.deliveryPolicy = cleanPolicy(policy)
      return input
    }
    // A change sends only what changed: absent keeps, "" clears.
    const input: FolderProjectInput = {}
    if (host !== editing.host) input.host = host
    if (dir !== editing.dir) input.dir = dir
    // Another folder (or machine) that is not known to be a repository is saved as not one, without the old folder's base
    // branch, unless the person set one again: the saved flag and branch belonged to the folder left behind.
    const moved = host !== editing.host || dir !== editing.dir
    if (isRepo !== undefined && isRepo !== editing.isRepo) input.isRepo = isRepo
    else if (isRepo === undefined && moved && editing.isRepo) input.isRepo = false
    // An emptied Name is sent as "": the server then names the project after its folder. It is no change when the
    // project already has that name (for the folder it will have after this save).
    const folderName = cleanPath(dir).split('/').pop() || '/'
    if (n !== editing.name && !(n === '' && editing.name === folderName)) input.name = n
    if (worktreeDefault !== editing.worktreeDefault) input.worktreeDefault = worktreeDefault
    // A project read from an older controller (or a fixture) has no pullLatest: it means inherit.
    if (pullLatest !== (editing.pullLatest ?? 'inherit')) input.pullLatest = pullLatest
    if (promptKnown && starterPrompt !== (editing.starterPrompt ?? '')) input.starterPrompt = starterPrompt
    if (branch !== editing.baseBranch) input.baseBranch = branch
    else if (moved && branch && isRepo !== true) input.baseBranch = ''
    if (defaultTool !== (editing.defaultTool ?? '')) input.defaultTool = defaultTool
    if (model !== (editing.defaultModel ?? '')) input.defaultModel = model
    if (effort !== (editing.defaultEffort ?? '')) input.defaultEffort = effort
    if (opensOnYolo !== (editing.defaultYolo ?? false)) input.defaultYolo = opensOnYolo
    if (!samePolicy(policy, policyFields(editing.deliveryPolicy))) input.deliveryPolicy = cleanPolicy(policy)
    if (issueLabel.trim() !== (editing.issueLabel ?? '')) input.issueLabel = issueLabel.trim()
    if (isolation !== (editing.isolation ?? '')) input.isolation = isolation
    if (noYolo !== (editing.noYolo ?? false)) input.noYolo = noYolo
    return input
  }

  const definite = (e: unknown) => e instanceof TerminalError && [400, 401, 403, 404, 409, 410, 413, 422, 429].includes(e.status)
  // The field a refusal names, so focus goes there (opening its fold first).
  async function focusField(field: string) {
    const fold = field === 'starterPrompt' ? promptFold : field === 'deliveryPolicy' ? policyFold : field === 'issueLabel' ? issuesFold : ['baseBranch', 'pullLatest', 'defaultTool', 'defaultModel', 'defaultEffort', 'defaultYolo'].includes(field) ? moreFold : undefined
    if (fold) fold.open = true
    await tick()
    if (life.signal.aborted) return
    const target = ({ host: 'machine', dir: 'folder', name: 'name', worktreeDefault: 'worktree', isolation: 'isolation', noYolo: 'no-yolo', starterPrompt: 'prompt', baseBranch: 'branch', pullLatest: 'latest', defaultTool: 'tool', defaultModel: 'model', defaultEffort: 'effort', defaultYolo: 'approvals', deliveryPolicy: 'checks', issueLabel: 'issues' } as Record<string, string>)[field]
    let el = target ? dialog?.querySelector<HTMLElement>(`#${CSS.escape(`${id}-${target}`)}`) : null
    // A disabled model picker has no agent to pick for: the agent select is the field to fix.
    if (el instanceof HTMLButtonElement && el.disabled) el = dialog?.querySelector<HTMLElement>(`#${CSS.escape(`${id}-tool`)}`) ?? null
    ;(el ?? submitButton)?.focus()
  }
  // Control and format characters and the two Unicode line separators, as the server refuses them.
  const NAME_BAD = new RegExp('[\\p{Cc}\\p{Cf}\\u2028\\u2029]', 'u')
  function nameProblem(): string {
    const n = name.trim()
    if (n === '') return ''
    if (Array.from(n).length > 80 || NAME_BAD.test(n)) return 'Give the project a name of 1 to 80 characters, without line breaks or control characters.'
    return ''
  }
  function modelProblem(): string {
    if (cleanModel(defaultModel) !== '' && defaultTool === '') return 'Choose a default agent before setting a default model.'
    return validateModel(defaultModel) ?? ''
  }
  function effortProblem(): string {
    if (defaultEffort === '') return ''
    if (!takesEffort) return 'A default effort needs a default agent that takes one.'
    if (!effortOptions.includes(defaultEffort)) return "Choose a thinking level the agent offers, or the agent's default."
    return ''
  }

  // The fields as they read now, by the name a change sends.
  const fields = (): Required<Mine> => ({ host, dir, name: name.trim(), worktreeDefault, pullLatest, starterPrompt, baseBranch: baseBranch.trim(), defaultTool, defaultModel: cleanModel(defaultModel), defaultEffort, defaultYolo: opensOnYolo, deliveryPolicy: { ...policy }, issueLabel: issueLabel.trim(), isolation, noYolo })
  function fill(p: Mine) {
    if (p.host !== undefined) host = p.host
    if (p.dir !== undefined) dir = p.dir
    if (p.name !== undefined) name = p.name
    if (p.worktreeDefault !== undefined) worktreeDefault = p.worktreeDefault
    if (p.pullLatest !== undefined) pullLatest = p.pullLatest
    if (p.starterPrompt !== undefined) starterPrompt = p.starterPrompt
    if (p.baseBranch !== undefined) baseBranch = p.baseBranch
    if (p.defaultTool !== undefined) defaultTool = p.defaultTool
    if (p.defaultModel !== undefined) defaultModel = p.defaultModel
    if (p.defaultEffort !== undefined) defaultEffort = p.defaultEffort
    if (p.defaultYolo !== undefined) defaultYolo = p.defaultYolo
    if (p.deliveryPolicy !== undefined) policy = { ...p.deliveryPolicy }
    if (p.issueLabel !== undefined) issueLabel = p.issueLabel
    if (p.isolation !== undefined) isolation = p.isolation
    if (p.noYolo !== undefined) noYolo = p.noYolo
  }
  // Someone else saved first: read the latest version (with its starter prompt), put it in the fields, and keep what this
  // person had changed in a list they can use again with one press. Nothing is saved until they press Save.
  async function reload() {
    if (!editing || busy || life.signal.aborted) return
    const changed = Object.keys(inputFor()).filter(k => k !== 'isRepo') as (keyof Mine)[]
    const now = fields()
    busy = true; failed = false; message = 'Loading the latest version…'
    try {
      const latest = await getFolderProject(editing.id, AbortSignal.any([life.signal, AbortSignal.timeout(15000)]))
      if (life.signal.aborted) return
      editing = latest
      fill({ host: latest.host, dir: latest.dir, name: latest.name, worktreeDefault: latest.worktreeDefault, pullLatest: latest.pullLatest, starterPrompt: latest.starterPrompt ?? '',
        baseBranch: latest.baseBranch, defaultTool: latest.defaultTool ?? '', defaultModel: latest.defaultModel ?? '', defaultEffort: latest.defaultEffort ?? '', defaultYolo: latest.defaultYolo ?? false, deliveryPolicy: policyFields(latest.deliveryPolicy), issueLabel: latest.issueLabel ?? '', isolation: latest.isolation ?? '', noYolo: latest.noYolo ?? false })
      known.clear(); notes.clear(); knowSaved(latest); checkSeq++; clearBranches()
      fieldNote = null
      mine = changed.length ? Object.fromEntries(changed.map(k => [k, now[k]])) as Mine : null
      stale = false; operation = null
      message = mine ? 'This is the latest version. Your changes are listed above it.' : 'This is the latest version.'
    } catch (e) {
      if (life.signal.aborted) return
      failed = true
      message = refusalSentence(e)
    } finally {
      if (!life.signal.aborted) busy = false
    }
  }
  function useMine() {
    if (!mine) return
    fill(mine)
    if (mine.dir !== undefined || mine.host !== undefined) { fieldNote = notes.get(dir) ?? null; clearBranches() }
    mine = null
    message = ''
    void tick().then(() => submitButton?.focus())
  }
  const WORKTREE_WORDS: Record<WorktreeDefault, string> = { inherit: 'Use the account default', yes: 'Yes', no: 'No' }
  const ISOLATION_WORDS: Record<ProjectIsolation, string> = { '': "Anywhere, the project's folder included", worktree: 'Only in a worktree or a microVM', vm: 'Only in a microVM' }
  const LATEST_WORDS: Record<PullLatest, string> = { inherit: 'Use the account default', yes: "GitHub's latest", no: "This machine's copy" }
  function mineLines(m: Mine): { label: string; value: string }[] {
    const out: { label: string; value: string }[] = []
    const shown = (v: string) => v === '' ? 'cleared' : v
    if (m.host !== undefined) out.push({ label: 'Machine', value: machineFor(m.host)?.host ?? m.host })
    if (m.dir !== undefined) out.push({ label: 'Folder', value: m.dir })
    if (m.name !== undefined) out.push({ label: 'Name', value: m.name })
    if (m.worktreeDefault !== undefined) out.push({ label: 'Worktree for each session', value: WORKTREE_WORDS[m.worktreeDefault] })
    if (m.pullLatest !== undefined) out.push({ label: 'Latest code from GitHub', value: LATEST_WORDS[m.pullLatest] })
    if (m.starterPrompt !== undefined) out.push({ label: 'Starter prompt', value: shown(m.starterPrompt) })
    if (m.baseBranch !== undefined) out.push({ label: 'Default base branch', value: shown(m.baseBranch) })
    if (m.defaultTool !== undefined) out.push({ label: 'Default agent', value: m.defaultTool ? toolName(m.defaultTool) : "The launch bar's choice" })
    if (m.defaultModel !== undefined) out.push({ label: 'Default model', value: shown(m.defaultModel) })
    if (m.defaultEffort !== undefined) out.push({ label: 'Default thinking', value: shown(effortLabel(m.defaultEffort)) })
    if (m.defaultYolo !== undefined) out.push({ label: 'Approvals', value: m.defaultYolo ? 'YOLO' : 'Ask me' })
    if (m.deliveryPolicy !== undefined) out.push({ label: 'Delivery policy', value: policyWords(m.deliveryPolicy) })
    if (m.issueLabel !== undefined) out.push({ label: 'GitHub issues with the label', value: shown(m.issueLabel) })
    if (m.isolation !== undefined) out.push({ label: 'Where agents may work', value: ISOLATION_WORDS[m.isolation] })
    if (m.noYolo !== undefined) out.push({ label: 'No YOLO in this project', value: m.noYolo ? 'On' : 'Off' })
    return out
  }

  async function save() {
    if (busy || stale || life.signal.aborted || !ready) return
    if (!operation) {
      busy = true; failed = false; message = 'Checking the folder…'
      try { await folderSettled() } finally { if (!life.signal.aborted) busy = false }
      if (life.signal.aborted || stale) return
      message = ''
      const invalid: [string, string] | null = nameProblem() ? ['name', nameProblem()]
        : promptKnown && validatePrompt(defaultTool, starterPrompt) ? ['starterPrompt', validatePrompt(defaultTool, starterPrompt)!]
        : modelProblem() ? ['defaultModel', modelProblem()]
        : effortProblem() ? ['defaultEffort', effortProblem()]
        : policyProblem(policy) ? ['deliveryPolicy', policyProblem(policy)] : null
      if (invalid) { failed = true; message = invalid[1]; void focusField(invalid[0]); return }
      const input = inputFor()
      if (editing && isolation && input.isRepo === false && !known.has(dir)) {
        failed = true; message = 'reet could not check that this folder is a git repository, so it cannot limit where agents work there. Try again when the machine is online.'
        void focusField('dir'); return
      }
      if (editing && Object.keys(input).length === 0) { failed = false; message = 'Nothing has changed.'; return }
      operation = { input, lost: false }
    }
    const op = operation
    busy = true; failed = false
    message = editing ? 'Saving your changes…' : 'Adding the project…'
    try {
      const signal = AbortSignal.any([life.signal, AbortSignal.timeout(15000)])
      const saved = editing ? await updateFolderProject(editing.id, op.input, editing.version, signal) : await createFolderProject(op.input, signal)
      if (life.signal.aborted) return
      const done = onadded
      shutdown(true)
      done(saved)
      onclose()
    } catch (e) {
      if (life.signal.aborted) return
      if (e instanceof TerminalError && e.status === 401 && onsignedout) { const out = onsignedout; shutdown(false); onclose(); out(e); return }
      failed = true
      busy = false
      if (definite(e)) {
        const err = e as TerminalError
        const wasLost = op.lost
        operation = null
        if (wasLost && !editing && err.code === 'project_exists') message = `${err.message} Your earlier request may have gone through: close this and look for it in your projects.`
        else if (wasLost && editing && err.code === 'project_changed') message = 'This project changed since it was read. Your earlier save may have gone through: load the latest version to see.'
        else message = err.message
        if (editing && err.code === 'project_changed') { stale = true; void tick().then(() => reloadButton?.focus()) }
        else void focusField(err.field ?? '')
      } else {
        op.lost = true
        message = editing
          ? "We didn't hear back, so your changes may have been saved. Try again: if they were, reet says the project changed."
          : "We didn't hear back, so the project may have been added. Try again: if it was, reet says that folder already has a project."
        void tick().then(() => submitButton?.focus())
      }
    } finally {
      if (!life.signal.aborted) busy = false
    }
  }

  onMount(() => {
    dialog?.showModal()
    if (canAutoFocus()) folderInput?.focus()
    // A phone opens the model list as the shared bottom sheet; a mouse gets the popover.
    const coarse = matchMedia('(pointer: coarse)')
    const readPointer = () => { touch = coarse.matches }
    readPointer()
    coarse.addEventListener?.('change', readPointer)
    void favs.load()
    return () => {
      shut = true
      life.abort(); starterPrompt = ''
      coarse.removeEventListener?.('change', readPointer)
    }
  })
</script>

<dialog bind:this={dialog} use:shell={{ sheet: 'full' }} class:browsing={browsing && way === 'folder'} class:ways aria-labelledby={`${id}-title`} oncancel={(event) => { event.preventDefault(); close() }} onclose={closedByBrowser}>
  <header data-shell-head>
    <div class="titles">
      <p class="eyebrow" data-shell-aside>Projects</p>
      <h2 id={`${id}-title`}>{editing ? `Edit ${editing.name}` : 'Add a project'}</h2>
    </div>
    <button type="button" class="close" onclick={close} disabled={busy || starting} aria-label="Close" data-shell-close>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
    </button>
  </header>
  {#if ways}
    <div class="ways" role="tablist" aria-label="How to add the project" tabindex="-1" onkeydown={wayKeys}>
      <button type="button" id={`${id}-tab-folder`} role="tab" aria-selected={way === 'folder'} aria-controls={`${id}-panel-folder`} tabindex={way === 'folder' ? 0 : -1}
        disabled={busy || starting} onclick={() => chooseWay('folder')}>Folder on a machine</button>
      <button type="button" id={`${id}-tab-github`} role="tab" aria-selected={way === 'github'} aria-controls={`${id}-panel-github`} tabindex={way === 'github' ? 0 : -1}
        disabled={busy || starting} onclick={() => chooseWay('github')}>From GitHub</button>
    </div>
  {/if}
  <form id={`${id}-panel-folder`} role={ways ? 'tabpanel' : undefined} aria-labelledby={ways ? `${id}-tab-folder` : undefined} hidden={ways && way !== 'folder'}
    onsubmit={(event) => { event.preventDefault(); void save() }} oninput={edited}>
    <div class="body" data-shell-body>
      {#if mine}
        <section class="mine" aria-labelledby={`${id}-mine`}>
          <h3 id={`${id}-mine`}>Your changes</h3>
          <ul>{#each mineLines(mine) as l (l.label)}<li><span class="mine-label">{l.label}:</span> <span class="mine-value">{l.value}</span></li>{/each}</ul>
          <button type="button" class="ghost" onclick={useMine} disabled={busy}>Use my changes again</button>
        </section>
      {/if}
      <fieldset disabled={busy || !!operation || stale}>
        <div class="field">
          <label class="label machine-label" for={`${id}-machine`}>Machine</label>
          <div class="machine-row">
            <span class="dot" class:on={machine?.ready} aria-hidden="true"></span>
            <span class="machine-name">{machine?.host ?? (host ? 'A machine no longer on this account' : 'Choose a machine')}{#if machine}{' '}<span class="state">· {machine.ready ? 'online' : 'offline'}</span>{/if}</span>
            <svg class="chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
            <select id={`${id}-machine`} bind:value={host} onchange={machineChanged} aria-describedby={block ? `${id}-machine-note` : undefined}>
              {#if host === ''}<option value="" disabled>Choose a machine</option>{/if}
              {#if host && !machine}<option value={host}>A machine no longer on this account</option>{/if}
              {#each machines as m (m.agentId)}<option value={m.agentId}>{m.host} · {m.ready ? 'online' : 'offline'}</option>{/each}
            </select>
          </div>
          {#if block && machine}<p class="machine-note" id={`${id}-machine-note`}><Sentence text={block} /></p>{/if}
          {#if editing && machine && host !== editing.host}<p class="hint warn" role="status">{moveLine(machine.host)}</p>{/if}
          {#if machines.length === 0}<p class="hint">No machine is enrolled yet. <a href={machinesAt('add-machine')}>Add a machine</a> first.</p>{/if}
        </div>

        <div class="field">
          <label class="label" for={`${id}-folder`}>Folder</label>
          <div class="folder-row">
            <input id={`${id}-folder`} bind:this={folderInput} bind:value={dir} onchange={checkFolder} oninput={typed}
              placeholder="/path/to/repo" autocomplete="off" autocapitalize="off" spellcheck="false"
              aria-invalid={fieldNote?.kind === 'bad' ? 'true' : undefined} aria-describedby={fieldNote ? `${id}-folder-note` : undefined} />
            <button type="button" class="toggle" aria-expanded={browsing} aria-controls={browsing ? `${id}-browser` : undefined} disabled={!!block}
              onclick={() => { browsing = !browsing }}>{browsing ? 'Hide browser' : 'Browse'}</button>
          </div>
          {#if fieldNote}
            <div class="note-row" id={`${id}-folder-note`}>
              <p class="field-note" class:repo={fieldNote.kind === 'repo'} class:bad={fieldNote.kind === 'bad'}>{fieldNote.text}</p>
              {#if fieldNote.top}<button type="button" class="ghost" onclick={() => fieldNote?.top && use({ path: fieldNote.top, home: '', repo: 'root', repoTop: '' })}>Use the top folder</button>{/if}
            </div>
          {/if}
        </div>

        {#if browsing && !block && machine}
          <div id={`${id}-browser`} class="browser-slot">
            {#key host}
              <FolderBrowser agentId={host} host={machine.host} {session} start={folderProblem === null ? dir : ''} chosen={dir} {serial} onuse={use} />
            {/key}
          </div>
        {/if}

        <div class="pair">
          <div class="field">
            <label class="label" for={`${id}-name`}>Name <span class="optional">optional</span></label>
            <input id={`${id}-name`} bind:value={name} placeholder="Defaults to the folder name" autocomplete="off" maxlength="200" />
          </div>
          <div class="field">
            <label class="label" for={`${id}-worktree`}>Worktree for each session</label>
            <div class="select-wrap">
              <select id={`${id}-worktree`} bind:value={worktreeDefault}>
                <option value="inherit">Use the account default</option>
                <option value="yes">Yes</option>
                <option value="no">No</option>
              </select>
              <svg class="chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
            </div>
          </div>
        </div>

        {#if editing && (editing.isRepo || isolation)}
          <div class="field">
            <label class="label" for={`${id}-isolation`}>Where agents may work</label>
            <div class="select-wrap">
              <select id={`${id}-isolation`} bind:value={isolation} onchange={edited} aria-describedby={`${id}-isolation-hint`}>
                {#each Object.entries(ISOLATION_WORDS) as [value, words]}<option {value}>{words}</option>{/each}
              </select>
              <svg class="chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
            </div>
            <p class="hint" id={`${id}-isolation-hint`}>{isolation === 'vm' ? 'No agent starts on the machine itself, in a worktree or not, and one that worked there cannot be continued.' : 'A worktree is a separate copy of the code. It keeps this folder as you left it, but is not a security boundary.'} Agents already running carry on, and you can still open a terminal here.</p>
            {#if noVM}<p class="hint warn" role="status"><span aria-hidden="true">!</span> No agent can start in this project yet. {noVM}</p>{/if}
          </div>
        {/if}

        <div class="field">
          <label class="check"><input id={`${id}-no-yolo`} type="checkbox" bind:checked={noYolo} aria-describedby={`${id}-no-yolo-hint`} />No YOLO in this project</label>
          <p class="hint" id={`${id}-no-yolo-hint`}>No agent starts or continues on reet's YOLO here, in its worktrees and microVMs too. An agent already on YOLO carries on until it stops; its next stage or reconnect on YOLO is refused. Codex's own Let Codex decide mode, and an agent you start by hand in a terminal, are not covered.</p>
        </div>

        <div class="field">
          <label class="label" for={`${id}-latest`}>Latest code from GitHub</label>
          <div class="select-wrap">
            <select id={`${id}-latest`} bind:value={pullLatest}>
              <option value="inherit">Use the account default</option>
              <option value="yes">Start from GitHub's latest</option>
              <option value="no">Use this machine's copy</option>
            </select>
            <svg class="chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
          </div>
          <p class="hint">Only a repository with a fresh worktree uses it. Each start can still choose.</p>
        </div>

        <details class="fold" bind:this={promptFold}>
          <summary>Starter prompt <span class="optional">optional</span></summary>
          <div class="fold-body">
            <label class="label" for={`${id}-prompt`}>Starter prompt</label>
            <textarea id={`${id}-prompt`} bind:value={starterPrompt} rows="3" disabled={!promptKnown} aria-describedby={`${id}-prompt-hint`}></textarea>
            <p class="hint" id={`${id}-prompt-hint`}><span class:over={promptBytes > MAX_PROMPT_BYTES}>{promptBytes.toLocaleString('en-GB')} of {MAX_PROMPT_BYTES.toLocaleString('en-GB')} bytes.</span> It is kept with the project; starting from the rail doesn't use it yet, and reet never sends it by itself. Secrets don't belong here.</p>
            {#if !promptKnown}<p class="hint">The saved starter prompt wasn't read with this project, so it is kept exactly as it is.</p>{/if}
          </div>
        </details>

        <details class="fold" bind:this={moreFold} ontoggle={foldToggled}>
          <summary>More defaults</summary>
          <div class="fold-body defaults">
            <p class="hint defaults-hint">Used when you start a session in this project. You can still change it.</p>
            <div class="field">
              <label class="label" for={`${id}-branch`}>Default base branch</label>
              <input id={`${id}-branch`} bind:value={baseBranch} data-combo-list={`${id}-branches`} placeholder="The repository's default" autocomplete="off" spellcheck="false" maxlength="255" />
              <datalist id={`${id}-branches`}>{#each branches as b (b)}<option value={b}></option>{/each}</datalist>
              {#if branchNote}<p class="hint branch-note">{branchNote}</p>{/if}
            </div>
            <div class="field">
              <label class="label" for={`${id}-tool`}>Default agent</label>
              <div class="select-wrap">
                <select id={`${id}-tool`} bind:value={defaultTool} onchange={toolChanged}>
                  <option value="">The launch bar's choice</option>
                  {#each agentOptions as t (t.id)}<option value={t.id} disabled={t.current}>{t.current ? `${t.name} · not available on this machine` : t.name}</option>{/each}
                </select>
                <svg class="chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
              </div>
            </div>
            <div class="field">
              <span class="label">Default model</span>
              <button id={`${id}-model`} type="button" class="picker" bind:this={modelButton} disabled={!defaultTool}
                aria-haspopup="dialog" aria-label={`Default model: ${modelSaid(modelShown)}`} onclick={openPicker}>
                <ModelValue {...modelShown} /><span class="chev" aria-hidden="true">⌄</span>
              </button>
              {#if !defaultTool}<p class="hint">Choose a default agent before setting a default model.</p>{/if}
              <ClineMismatch list={modelMachine} source={modelSource} model={defaultModel} disabled={busy} onuse={pickModel} />
              {#if modelStatusLine}<p class="hint model-status">{modelStatusLine}</p>{/if}
            </div>
            {#if takesEffort}
              <div class="field">
                <label class="label" for={`${id}-effort`}>Default thinking</label>
                <div class="select-wrap">
                  <select id={`${id}-effort`} bind:value={defaultEffort}>
                    {#each effortOptions as value (value || 'default')}<option value={value}>{effortLabel(value) || 'Agent default'}</option>{/each}
                    {#if !effortOptions.includes(defaultEffort)}<option value={defaultEffort}>{effortLabel(defaultEffort)} (not taken by this model)</option>{/if}
                  </select>
                  <svg class="chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
                </div>
                {#if effortReach(defaultTool)}<p class="hint">{effortReach(defaultTool)}</p>{/if}
              </div>
            {/if}
            <div class="field">
              <label class="label" for={`${id}-approvals`}>Approvals</label>
              <div class="select-wrap">
                <select id={`${id}-approvals`} bind:value={() => opensOnYolo, v => { defaultYolo = v }} onchange={edited} aria-describedby={noYolo ? `${id}-approvals-off` : undefined}>
                  <option value={false}>Ask me before each command or edit</option>
                  <option value={true} disabled={noYolo}>YOLO: run without asking</option>
                </select>
                <svg class="chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
              </div>
              {#if noYolo}<p class="hint" id={`${id}-approvals-off`}>YOLO is off while No YOLO in this project is on.</p>{/if}
              {#if opensOnYolo}<p class="hint yolo-hint">Sessions in this project open with YOLO selected. Each start still asks you to confirm, and every launch is audited.</p>{/if}
            </div>
          </div>
        </details>

        <details class="fold" bind:this={policyFold}>
          <summary>Delivery policy</summary>
          <div class="fold-body">
            <p class="hint">What a Factory delivery in this project must meet before it is accepted or merged. Every change is audited.</p>
            <label class="label" for={`${id}-checks`}>Required checks</label>
            <textarea id={`${id}-checks`} bind:value={policy.requiredChecks} oninput={edited} rows="3" placeholder="Every check on the pull request" spellcheck="false" aria-describedby={`${id}-checks-hint`}></textarea>
            <p class="hint" id={`${id}-checks-hint`}>One check name per line, up to {MAX_REQUIRED_CHECKS}. Leave it empty to require every check. A named check that has not reported yet is waited for.</p>
            <label class="check"><input type="checkbox" bind:checked={policy.allowOpenThreads} onchange={edited} />Accept and merge with review threads open</label>
            <label class="check"><input type="checkbox" bind:checked={policy.allowChangesRequested} onchange={edited} />Accept and merge when a reviewer asked for changes</label>
            <label class="check"><input type="checkbox" bind:checked={policy.allowSameReviewer} onchange={edited} />Let Gaffer accept a verify that ran on the same agent and model as the work</label>
            <label class="check"><input type="checkbox" bind:checked={policy.allowOverride} onchange={edited} />Let me accept a delivery the policy holds back, giving a reason</label>
            {#if policy.allowOpenThreads || policy.allowChangesRequested || policy.allowSameReviewer || policy.allowOverride}<p class="hint yolo-hint">This loosens what a delivery is held to in this project. A merge still waits for your approval unless the pipeline merges by itself.</p>{/if}
          </div>
        </details>

        {#if editing}<details class="fold" bind:this={issuesFold}>
          <summary>GitHub issues</summary>
          <div class="fold-body">
            <label class="label" for={`${id}-issues`}>Show issues with this label</label>
            <input id={`${id}-issues`} type="text" bind:value={issueLabel} oninput={edited} maxlength="50" placeholder="None" autocomplete="off" spellcheck="false" aria-describedby={`${id}-issues-hint`} />
            <p class="hint" id={`${id}-issues-hint`}>Open issues in this project's GitHub repository with this label wait on the Factory page, where you start the ones you want. The machine reads them with its own GitHub sign-in, and reet writes nothing on them. Leave it empty to show none. One project can show issues at a time.</p>
          </div>
        </details>{/if}
      </fieldset>
      <!-- Outside the fieldset: a variable is saved by itself, at once, and not with the fields above. -->
      {#if editing}<details class="fold variables" bind:open={variablesOpen}>
        <summary>Variables</summary>
        {#if variablesOpen}<div class="fold-body"><ProjectVariables project={editing} {machines} {onsignedout} onchanged={() => (variablesChanged = true)} /></div>{/if}
      </details>{/if}
    </div>
    <footer data-shell-foot>
      <p class="chosen">{#if dir && !folderProblem}<span class="path">{dir}</span>{#if chosenRepo === 'root'}<span class="kind"><span class="vh">{' · '}</span>git repository</span>{/if}{:else}<span class="none">No folder chosen yet</span>{/if}</p>
      <p class="status" class:bad={failed} class:quiet={!message} role="status" aria-live="polite" aria-atomic="true">{message || 'The machine decides whether it can open each folder.'}</p>
      <div class="actions">
        {#if stale}<button type="button" class="ghost reload" bind:this={reloadButton} onclick={reload} disabled={busy}>Load the latest version</button>{/if}
        <button type="button" class="cancel" onclick={close} disabled={busy}>{variablesChanged ? 'Close' : 'Cancel'}</button>
        <button type="submit" class="submit" bind:this={submitButton} disabled={busy || stale || !ready} aria-busy={busy}>
          {#if busy}{editing ? 'Saving…' : 'Adding…'}{:else if operation?.lost}Try again{:else if editing}Save changes{:else}<span class="wide">Add project</span><span class="narrow">Add this project</span>{/if}
        </button>
      </div>
    </footer>
  </form>
  {#if ways && onclone}
    <AddFromGitHub bind:this={github} {machines} {clone} {initialHost} {id} hidden={way !== 'github'}
      onstart={onclone} onsignedout={githubSignedOut} onclose={close} />
  {/if}
  {#if pickerOpen}
    <SlotPicker label="Default model" options={modelOptionsFor()} value={defaultModel} sheet={touch} opener={modelButton}
      filter="Filter models" status={modelStatusLine} statusAction={modelStatusAction}
      other={{ label: 'Other…', field: 'Model name', validate: validateModel }}
      onpick={pickModel} onclose={() => { pickerOpen = false }} />
  {/if}
</dialog>

<style>
  dialog { width: min(640px, calc(100vw - 28px)); max-height: calc(100dvh - 56px); padding: 0; color: var(--ink); background: var(--card); border: 1px solid var(--line); border-radius: 14px; box-shadow: 0 24px 60px var(--scrim); line-height: 1.3; }
  dialog.browsing { height: min(844px, calc(100dvh - 56px)); }
  dialog[open] { display: grid; grid-template-rows: auto minmax(0, 1fr); }
  dialog.ways[open] { grid-template-rows: auto auto minmax(0, 1fr); }
  /* The two ways in, as the house's tabs: the chosen one is underlined and in full ink, not told by colour alone. */
  .ways { display: flex; gap: 4px; padding: 0 24px; border-bottom: 1px solid var(--line-soft); }
  .ways button { min-height: 44px; padding: 0 14px 2px; border: 0; border-bottom: 2px solid transparent; background: none; color: var(--muted); font: 600 14px var(--sans); cursor: pointer; }
  .ways button:hover:not(:disabled) { color: var(--ink); }
  .ways button[aria-selected='true'] { color: var(--ink); border-bottom-color: var(--accent); }
  .ways button:disabled { cursor: default; }
  form[hidden] { display: none; }
  dialog.ways .body { padding-top: 16px; }
  dialog::backdrop { background: var(--scrim); }
  header { display: flex; align-items: center; gap: 12px; padding: 20px 24px 12px; }
  .titles { flex-grow: 1; min-width: 0; }
  .eyebrow { margin: 0; font: 600 14px var(--sans); letter-spacing: .08em; text-transform: uppercase; color: var(--accent-text); }
  h2 { margin: 2px 0 0; font: 600 24px/1.25 var(--serif); overflow-wrap: anywhere; }
  .close { flex: none; width: 44px; height: 44px; display: grid; place-items: center; padding: 0; border: 1px solid var(--line); border-radius: 8px; background: transparent; color: var(--ink-soft); cursor: pointer; }
  .close svg { width: 18px; height: 18px; }
  .close:hover:not(:disabled) { border-color: var(--line-strong); color: var(--ink); }
  form { display: grid; grid-template-rows: minmax(0, 1fr) auto; min-height: 0; min-width: 0; }
  .body { min-height: 0; overflow: auto; padding: 0 24px 16px; }
  .body:focus-visible { outline-offset: -2px; }
  fieldset { margin: 0; padding: 0; border: 0; min-width: 0; display: flex; flex-direction: column; gap: 14px; min-height: 100%; }
  dialog.browsing fieldset { height: 100%; }
  .field { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .label { color: var(--muted); font-size: 14px; }
  .optional { color: var(--faint); }
  input:not([type=checkbox]), select, textarea { width: 100%; min-width: 0; height: 42px; min-height: 42px; padding: 0 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); color: var(--ink); font: 14px var(--sans); }
  input::placeholder, textarea::placeholder { color: var(--faint); }
  textarea { height: auto; min-height: 84px; padding: 10px 12px; resize: vertical; line-height: 1.45; }
  .folder-row { display: flex; gap: 8px; }
  .folder-row input { flex-grow: 1; font: 14px var(--mono); }
  .folder-row input::placeholder { color: var(--muted); }
  .toggle { flex: none; height: 42px; padding: 0 16px; border: 1px solid var(--line); border-radius: 8px; background: transparent; color: var(--ink); font-weight: 500; cursor: pointer; }
  .toggle:disabled { opacity: .5; cursor: default; }
  .toggle:hover:not(:disabled), .cancel:hover:not(:disabled), .ghost:hover { border-color: var(--line-strong); }
  /* The machine: the drawn row is what shows; the real select lies over it, so it is what is clicked, focused and read. */
  .machine-row { position: relative; display: flex; align-items: center; gap: 10px; height: 42px; padding: 0 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); }
  .machine-row:focus-within { outline: 2px solid var(--focus); outline-offset: 0; }
  .machine-row:hover { border-color: var(--muted); }
  .machine-row select { position: absolute; inset: 0; height: 100%; opacity: 0; cursor: pointer; font-size: 16px; }
  .dot { width: 8px; height: 8px; flex: none; border-radius: 50%; background: var(--muted); }
  .dot.on { background: var(--good); }
  .machine-name { flex-grow: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .state { color: var(--muted); }
  .chev { width: 14px; height: 14px; flex: none; color: var(--muted); }
  .select-wrap { position: relative; }
  .select-wrap select { appearance: none; padding-right: 34px; cursor: pointer; }
  .select-wrap .chev { position: absolute; right: 12px; top: 14px; pointer-events: none; }
  .machine-note, .hint, .field-note { margin: 0; font-size: 14px; line-height: 1.45; color: var(--muted); overflow-wrap: anywhere; }
  .hint a { color: var(--accent-text); }
  .hint.warn { color: var(--warn); }
  .note-row { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .field-note { flex: 1 1 14em; min-width: 0; }
  .field-note.repo { color: var(--repo); }
  .field-note.bad { color: var(--bad); }
  .ghost { flex: none; height: 36px; padding: 0 14px; border: 1px solid var(--line); border-radius: 8px; background: transparent; color: var(--ink); font-weight: 500; cursor: pointer; }
  .browser-slot { display: flex; flex-direction: column; min-height: 0; flex: none; }
  .pair { display: flex; gap: 12px; }
  .pair > .field { flex: 1; }
  .fold { border-top: 1px solid var(--line-soft); padding-top: 12px; }
  .variables { margin-top: 14px; }
  summary { cursor: pointer; color: var(--muted); font-size: 14px; width: fit-content; }
  summary:hover { color: var(--ink); }
  .fold-body { display: flex; flex-direction: column; gap: 6px; margin-top: 10px; }
  .fold-body.defaults { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
  .defaults-hint { grid-column: 1 / -1; }
  .yolo-hint { color: var(--warn); }
  .check { display: flex; align-items: center; gap: 8px; color: var(--ink); font-size: 14px; line-height: 1.45; cursor: pointer; }
  .check input { flex: none; min-height: 0; margin: 0; }
  .picker { display: flex; align-items: center; justify-content: space-between; gap: 10px; width: 100%; min-width: 0; height: 42px; padding: 0 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); color: var(--ink); font: 14px var(--sans); text-align: left; white-space: nowrap; cursor: pointer; }
  .picker:disabled { opacity: .55; cursor: default; }
  .picker .chev { flex: none; color: var(--muted); }
  .model-status { overflow-wrap: anywhere; }
  .over { color: var(--bad); }
  footer { display: flex; align-items: center; gap: 10px; padding: 16px 24px; border-top: 1px solid var(--line-soft); }
  .chosen { display: none; }
  .status { flex-grow: 1; min-width: 0; margin: 0; font-size: 14px; color: var(--ink); overflow-wrap: anywhere; }
  .status.quiet { color: var(--muted); }
  .status.bad { color: var(--bad); }
  .actions { display: flex; gap: 10px; flex: none; }
  .cancel, .submit { height: 44px; border-radius: 8px; cursor: pointer; font: inherit; }
  .cancel { padding: 0 20px; border: 1px solid var(--line); background: transparent; color: var(--ink); font-weight: 500; }
  .submit { padding: 0 24px; border: 1px solid var(--accent); background: var(--accent); color: var(--accent-ink); font-weight: 600; }
  .submit:hover:not(:disabled) { background: color-mix(in srgb, var(--accent) 90%, var(--ink)); }
  .submit:disabled, .cancel:disabled { opacity: .5; cursor: default; }
  .narrow { display: none; }
  .mine { display: flex; flex-direction: column; gap: 8px; margin-bottom: 14px; padding: 12px 14px; border: 1px solid var(--line-strong); border-radius: 10px; background: var(--bg); }
  .mine h3 { margin: 0; font-size: 14px; font-weight: 600; color: var(--ink); }
  .mine ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 4px; font-size: 14px; }
  .mine-label { color: var(--muted); }
  .mine-value { overflow-wrap: anywhere; white-space: pre-wrap; }
  .mine .ghost { align-self: flex-start; }
  .reload { height: 44px; }
  /* Touch: every control is at least 44 px (a tablet's fields are 42 px with a mouse); the folds' headings too. */
  @media (pointer: coarse) {
    .ghost, .toggle, .machine-row, .picker { height: 44px; }
    input:not([type=checkbox]), select { height: 44px; min-height: 44px; }
    .select-wrap .chev { top: 15px; }
    summary { padding: 12px 0; line-height: 20px; }
    .check { min-height: 44px; }
  }

  /* Phone: a full-screen sheet (the shell's `full`). The machine, folder, browser and fields scroll; the chosen folder and
     the buttons stay pinned at the foot. Every field is 16 px so focusing it never zooms the page. */
  @media (max-width: 650px), (max-height: 500px) and (pointer: coarse) and (orientation: landscape) {
    dialog.browsing { height: auto; }
    header, form { background: var(--bg); }
    header { height: 60px; flex: none; padding: 0 8px 0 16px; border-bottom: 1px solid var(--line-soft); }
    /* A short screen (a phone held sideways, or the keyboard open): the eyebrow is gone (data-shell-aside), so the header
       is one row around the 44 px Close, leaving the tabs and the focused field room above the footer. */
    dialog:global([data-shell-short]) header { height: 48px; }
    dialog:global([data-shell-short]) .cancel, dialog:global([data-shell-short]) .submit { height: 44px; }
    .ways { padding: 0 16px; background: var(--bg); }
    .eyebrow { font-size: 14px; letter-spacing: .09em; }
    h2 { margin: 0; font-size: 21px; }
    .close { border: 0; }
    .close svg { width: 20px; height: 20px; }
    .body { padding: 14px 16px 16px; font-size: 15px; }
    dialog.ways .body { padding-top: 14px; }
    fieldset { gap: 12px; }
    dialog.browsing fieldset { height: auto; }
    .machine-label { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
    .machine-row { height: 48px; padding: 0 14px; border-radius: 10px; background: var(--card); }
    input:not([type=checkbox]), select, textarea { height: 48px; min-height: 48px; border-radius: 10px; background: var(--card); font-size: 16px; }
    textarea { height: auto; min-height: 96px; }
    .folder-row input { font-size: 16px; }
    .toggle { height: 48px; border-radius: 10px; }
    .select-wrap .chev { top: 17px; }
    .pair { flex-direction: column; }
    .fold-body.defaults { grid-template-columns: minmax(0, 1fr); }
    .picker { height: 48px; border-radius: 10px; font-size: 16px; }
    footer { flex-direction: column; align-items: stretch; gap: 10px; padding: 12px 16px 16px; background: var(--bg-sunk); }
    .chosen { display: flex; align-items: baseline; gap: 8px; margin: 0; font-size: 14px; min-width: 0; }
    .chosen .path { flex-grow: 1; min-width: 0; font-family: var(--mono); color: var(--ink); overflow-wrap: anywhere; }
    .chosen .kind { flex: none; color: var(--repo); }
    .chosen .none { color: var(--muted); }
    .status.quiet { display: none; }
    .actions { gap: 10px; }
    .cancel { width: 110px; height: 48px; padding: 0; border-color: var(--line-strong); border-radius: 10px; }
    .submit { flex: 1; height: 48px; border-radius: 10px; padding: 0 12px; }
    .wide { display: none; }
    .narrow { display: inline; }
  }
</style>

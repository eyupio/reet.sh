<script lang="ts">
  // The Factory: every pipeline of every outcome Gaffer owns, in a list of what waits for the person, what is working
  // and what is finished, beside the detail of the one chosen (on a narrow screen, the detail is a screen of its own).
  // Reading the page starts nothing; the only things that act are the buttons, and each says what it does.
  import { onMount, tick } from 'svelte'
  import { addGafferPipelines, pauseGafferQueue, readGafferFactory, readGafferIssue, hideGafferIssue, type FactoryIssue, type FactoryIssues, getWorkReport, listGafferOutcomeHistory, type Event as ActivityEvent, sendGafferPipelineBack, setGafferPipelineAutoMerge, getGafferSettings, getProfile, getYoloSetting, archiveGafferOutcome, restoreGafferOutcome, deleteGafferOutcome, archiveGafferPipeline, restoreGafferPipeline, deleteGafferPipeline, listGafferGoals, reviewGafferOutcome, setGafferOutcomeAutomation, setGafferOutcomeYolo, answerGafferApproval, stopGafferOutcome, type GafferGoalOverview, type GafferOutcome as Outcome, type GafferOutcomeSession, type YoloSetting } from '../api'
  import { CATALOGUE, effortWord } from '../catalogue'
  import { chatAnswer, chatToolName, folderProjectList, listFolderProjects, listProjectGroups, machineHealth, terminalFleet, terminalMachines, terminalSessions, TerminalError, type FolderProject, type ProjectGroup, type SessionStart, type TerminalSession } from '../terminal/api'
  import { UnauthorizedError } from '../api'
  import { approvalOf, projectRunning, projectWorktrees } from '../home'
  import { clampRailWidth, RAIL_DEFAULT, readWidth } from '../shell/workspaceLayout'
  import KeptNotes from '../home/KeptNotes.svelte'
  import ProjectRailHost from '../home/ProjectRailHost.svelte'
  import { GAFFER_GOALS_CHANGED } from '../gafferContext'
  import { onAttentionChanged, signalAttentionChanged } from '../attentionSignal'
  import { deliveryAnchor, pipelineAnchor, stageInSentence, stageKey, stageName, outcomeFinished, pipelineFinished, strayStageGoal, runMode, stillYours, sendBackStage, mergeHeld, type NeedChoice } from '../gafferOutcome'
  import { sourceLabel } from '../clineSource'
  import { planEntries, type MachineAccounts } from '../agentAccounts'
  import { machinePlans, PLAN_REFRESH } from '../planLimits'
  import { floorCandidates, floorRoom } from '../gafferFloor'
  import { formatWhen } from '../time'
  import GafferCompanionAvatar from '../GafferCompanionAvatar.svelte'
  import GafferOutcome from '../GafferOutcome.svelte'
  import Templates from './Templates.svelte'
  import TemplateSave from './TemplateSave.svelte'
  import GafferFollowedSessions from '../GafferFollowedSessions.svelte'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import CopyByHand from '../CopyByHand.svelte'
  import { copyLater } from '../clipboard'
  import AddPipelines, { type AddedPipeline } from './AddPipelines.svelte'
  import PipelineNote from './PipelineNote.svelte'
  import ProjectPicker from './ProjectPicker.svelte'
  import FactoryWelcome from './FactoryWelcome.svelte'
  import ListSection from './ListSection.svelte'
  import IssueList from './IssueList.svelte'
  import { issueObjective } from './issues'
  import WaitingItem from './WaitingItem.svelte'
  import PipelineDetail, { type DetailActions, type DetailHelpers } from './PipelineDetail.svelte'
  import StagePanel from './StagePanel.svelte'
  import PipelineChoices, { mergesByItself, sessionHref, short, usable } from './PipelineChoices.svelte'
  import { addOnYoloWhy, askMeInstead, askMeNote, couldNotStart, factoryItems, inSection, machineOf, uncertain, unwatched, sectionSummary, yoloOwners as yoloOwnersOf, type FactoryItem, type FactorySection } from './factoryList'
  import { yoloRule } from '../vmHost'
  import { pipelineStart } from './pipelineStart'
  import { dropForm } from '../startBack.svelte'
  import { readSections, writeSections } from './sectionMemory'

  // onread hands each fresh read to the app shell, whose bell would otherwise read the same outcomes and goals again.
  let { userId = 0, timeZone = '', dateFormat = 'locale', onsignedout, onread, initialObjective = '' }: { initialObjective?: string; userId?: number; timeZone?: string; dateFormat?: string; onsignedout?: (e: unknown) => void; onread?: (outcomes: Outcome[], goals: GafferGoalOverview[], startedAt: number) => void } = $props()
  let records = $state<Outcome[]>([]), goals = $state<GafferGoalOverview[]>([]), loading = $state(true), error = $state(''), readAt = $state(0)
  // What a new installation still needs before a pipeline can run. Each is read once and again after an outcome dialog closes.
  let setup = $state<{ provider: boolean; machine: boolean; project: boolean } | null>(null)
  let wizard = $state<GafferOutcome>()
  let openedHere = false, leavingHome = false
  let outcomeOpen = $state(false), outcomeButton = $state<HTMLButtonElement>(), outcomeObjective = $state(''), outcomeIssue = $state<{ projectId: string; repo: string; number: number; title: string; revision: string; shortened: boolean } | undefined>()
  // The GitHub issues that wait to be started, when a project shows them.
  let issues = $state<FactoryIssues | undefined>(), issueBusy = $state(false)
  // Private templates: the list (opened on one when an address or an outcome names it), the template an outcome is being
  // started from, and the finished outcome whose plan is being saved.
  let templatesOpen = $state(false), templateWanted = $state(''), outcomeTemplate = $state<{ id: string; version: number } | undefined>(), savingTemplate = $state<Outcome | null>(null), templatesButton = $state<HTMLButtonElement>()
  let welcome = $state<FactoryWelcome>()
  // Carries out a pipeline's choice, and holds the dialogs those choices open.
  let choices = $state<PipelineChoices>()
  let queuePaused = $state(false), pausing = $state(false)
  let busy = $state(false), notice = $state(''), bad = $state(false), floorKey = $state(0)
  // The template just saved, linked from its notice while that notice is the one shown.
  let savedTemplate = $state<{ id: string; notice: string } | null>(null)
  // Why a dialog's last attempt was refused, shown inside that dialog rather than behind it.
  let dialogError = $state('')
  // What went wrong is said where the person is, in the colour of a problem, and announced.
  const fail = (e: unknown, fallback: string) => { notice = e instanceof Error ? e.message : fallback; bad = true }
  // The press may have been far down the page: what failed is brought into view, and the focus stays where it is.
  let noticeBox = $state<HTMLElement>()
  $effect(() => { if (notice && bad) noticeBox?.scrollIntoView({ block: 'nearest' }) })
  // Asking Gaffer for a report on an outcome, and approving pipelines it proposed. `picked` holds the ticked proposals per outcome.
  let reporting = $state(''), picked = $state<Record<string, string[]>>({}), adding = $state<Outcome | null>(null), clock = $state(Date.now())
  let controller: AbortController | undefined, epoch = 0
  // An approval answered on this page signals, and the signal reads the sessions again; the item's own refresh is then not needed.
  // `heard` holds only for the instant between an answer's signal and its `onanswered`, so a later answer that sent no
  // signal (it failed) still reads the sessions again. A signal that arrives during one of the page's own actions is
  // remembered and acted on when the action ends.
  let heard = false, missed = false
  const answered = async () => { if (!heard) await loadRail(true) }
  $effect(() => { if (!busy && missed) { missed = false; void loadRail(true) } })

  // Gaffer marks a goal as waiting only when it next looks, up to half a minute later: a request the session holds is enough.
  const byConversation = $derived(new Map(goals.map(row => [row.goal.conversationId, held.has(row.goal.sessionId) ? { ...row, attention: true, goal: { ...row.goal, waitingOnWorker: true } } : row])))
  // Outcomes put away leave the floor and the tallies; they stay in the record and can be shown and restored.
  const floor = $derived(records.filter(record => !record.archivedAt))
  const shelved = $derived(records.filter(record => record.archivedAt))
  // Finished pipelines put away on their own, in outcomes still on the floor.
  const shelvedPipelines = $derived(floor.reduce((n, record) => n + record.sessions.filter(piece => piece.archivedAt).length, 0))
  const archivedCount = $derived(shelved.length + shelvedPipelines)
  let showArchived = $state(false), removeMode = $state<'archive' | 'delete'>('archive'), deleting = $state<Outcome | null>(null), deletingPipeline = $state<{ record: Outcome; piece: GafferOutcomeSession } | null>(null)
  // The project rail, as on Home: the same projects and groups, the same fold and width (kept in this browser). Choosing a
  // project or group narrows the page to its outcomes, and a project is also where the next outcome starts.
  let projects = $state<FolderProject[] | undefined>(), groups = $state<ProjectGroup[] | undefined>(), sessions = $state<TerminalSession[] | undefined>()
  let projectsFailed = $state(false), sessionsFailed = $state(false), savedWaiting = $state(0), machineReporting = $state(new Map<string, boolean>()), machinesAway = $state(new Map<string, string>()), machineHosts = $state(new Map<string, string>())
  let scope = $state<{ kind: 'project' | 'group'; id: string } | null>(null), outcomeProject = $state('')
  const stored = (key: string) => { try { return localStorage.getItem(key) } catch { return null } }
  let railCollapsed = $state(stored('reet.rail.collapsed') === '1')
  let railWidth = $state(readWidth(stored('reet.rail.width'), RAIL_DEFAULT, width => clampRailWidth(width, innerWidth)))
  const NARROW = '(max-width: 1099px)'
  let narrow = $state(typeof matchMedia === 'function' && matchMedia(NARROW).matches)
  // Below 600 px an item's stages are circles with a caption; from 600 px each stage is named.
  const PHONE = '(max-width: 599px)'
  let phone = $state(typeof matchMedia === 'function' && matchMedia(PHONE).matches)
  const life = new AbortController()
  const bounded = () => AbortSignal.any([life.signal, AbortSignal.timeout(15_000)])
  const running = $derived(projectRunning(sessions ?? [])), worktrees = $derived(projectWorktrees(sessions ?? []))
  const scopedIds = $derived.by(() => {
    if (!scope) return undefined
    if (scope.kind === 'project') return [scope.id]
    const id = scope.id
    return (projects ?? []).filter(p => (p.groupId ?? '') === id).map(p => p.id)
  })
  const issuesShown = $derived(issues && (scopedIds === undefined || scopedIds.includes(issues.projectId)) ? issues : undefined)
  const issuesWaiting = $derived(issuesShown?.issues.filter(issue => !issue.hidden).length ?? 0)
  const scopeName = $derived(scope ? (scope.kind === 'project' ? (projects ?? []).find(p => p.id === scope?.id)?.name : (groups ?? []).find(g => g.id === scope?.id)?.name) ?? 'Selection' : '')
  const inScope = (record: Outcome) => scopedIds === undefined || scopedIds.includes(record.projectId)
  // A removal or a fresh read that no longer names the chosen project or group ends the scope.
  $effect(() => {
    if (!scope || !projects) return
    if (scope.kind === 'project' && !projects.some(p => p.id === scope?.id)) scope = null
    else if (scope.kind === 'group' && groups && !groups.some(g => g.id === scope?.id)) scope = null
  })
  // An address that names a project (/factory?project=<id>) opens the page on it, once the list is read.
  let wanted = new URLSearchParams(location.search).get('project') ?? ''
  $effect(() => {
    if (!wanted || !projects) return
    if (projects.some(p => p.id === wanted)) scope = { kind: 'project', id: wanted }
    wanted = ''
  })
  const signedOut = (e: unknown) => e instanceof UnauthorizedError || (e instanceof TerminalError && e.status === 401)
  // The rail's reads have a generation, so a write's answer (`settle`) is never overwritten by a read already on its way.
  let railGeneration = 0, railLoading = false
  async function loadRail(explicit = false) {
    if (life.signal.aborted || (railLoading && !explicit)) return
    const mine = ++railGeneration
    railLoading = true
    try {
      const [p, g, s, h, m] = await Promise.allSettled([folderProjectList(bounded()), listProjectGroups(bounded()), terminalSessions(bounded()), machineHealth(bounded()), terminalFleet(bounded())])
      if (life.signal.aborted || mine !== railGeneration) return
      if ([p, g, s, h, m].some(r => r.status === 'rejected' && signedOut(r.reason))) { life.abort(); onsignedout?.(new UnauthorizedError()); return }
      if (p.status === 'fulfilled') { projects = p.value.projects; savedWaiting = p.value.savedWaiting ?? 0; projectsFailed = false } else projectsFailed = projects === undefined
      if (g.status === 'fulfilled') groups = g.value
      if (s.status === 'fulfilled') { sessions = s.value; sessionsFailed = false } else sessionsFailed = sessions === undefined
      // Connected machines come from the health report; where this sign-in cannot read it, from the machines that are ready.
      if (h.status === 'fulfilled') machineReporting = new Map((h.value.machines ?? []).map(item => [item.agentId, item.state === 'connected']))
      // Only the health report says a machine is not connected: without it nothing is taken to be away.
      if (h.status === 'fulfilled') machinesAway = new Map((h.value.machines ?? []).filter(item => item.state !== 'connected').map(item => [item.agentId, item.host]))
      else if (m.status === 'fulfilled') machineReporting = new Map(m.value.machines.map(item => [item.agentId, item.ready]))
      if (m.status === 'fulfilled') machineHosts = new Map(m.value.machines.map(item => [item.agentId, item.host]))
      if (m.status === 'fulfilled') planMachines = new Map([...m.value.machines, ...m.value.vms.filter(vm => !vm.gone)].filter(item => item.capabilities?.agentAccounts === true).map(item => [item.agentId, item.host]))
    } finally { if (mine === railGeneration) railLoading = false }
  }
  function settle(next: FolderProject[]) { railGeneration++; railLoading = false; projects = next; void loadSetup() }
  function settleGroups(next: ProjectGroup[]) { railGeneration++; railLoading = false; groups = next }
  function setRailCollapsed(next: boolean) {
    railCollapsed = next
    try { localStorage.setItem('reet.rail.collapsed', next ? '1' : '0') } catch { /* The rail still folds. */ }
  }
  const setRailWidth = (width: number) => { railWidth = clampRailWidth(width, innerWidth) }
  function commitRailWidth(width: number) {
    setRailWidth(width)
    try { localStorage.setItem('reet.rail.width', String(railWidth)) } catch { /* The rail keeps its width for this page. */ }
  }
  // Open the composer in the project the page is narrowed to, or the one whose + was pressed.
  function openOutcome(project = scope?.kind === 'project' ? scope.id : '', objective = '', issue: typeof outcomeIssue = undefined) {
    outcomeProject = project; outcomeObjective = objective; outcomeIssue = issue; outcomeAddTo = undefined; outcomeOpener = null
    openedHere = new URLSearchParams(location.search).get('outcome') !== '1'
    if (openedHere) history.pushState({ ...history.state, outcomeTemplate: $state.snapshot(outcomeTemplate) }, '', addressed({ outcome: '1', project: project || null }))
    else outcomeTemplate = history.state?.outcomeTemplate
    outcomeOpen = true
  }
  // Paste a work order, from an outcome: the same dialog, on that outcome, and the focus goes back to the button after.
  let outcomeAddTo = $state<Outcome | undefined>(), outcomeOpener: HTMLElement | null = null
  function pasteOrder(record: Outcome, opener?: HTMLElement) { outcomeProject = record.projectId; outcomeObjective = ''; outcomeIssue = undefined; outcomeAddTo = latest(record); outcomeOpener = opener ?? null; outcomeOpen = true }
  const listed = $derived((showArchived ? records : floor).filter(inScope))
  // Goals the page draws inside a pipeline are left out of the list of other sessions below.
  const drawn = $derived(records.flatMap(record => record.sessions.flatMap(piece => [piece.conversationId, ...(piece.stages ?? []).map(stage => stage.conversationId), ...(piece.retired ?? [])])).filter((id): id is string => !!id))
  // A pipeline's own sessions are not offered again below, except one that was started and is not followed. One whose
  // worker still runs is not offered either: its pipeline waits in the list with Follow again.
  const drawnSessions = $derived(records.flatMap(record => record.sessions.filter(piece => piece.state !== 'unfollowed' || unwatched(piece)).flatMap(piece => [piece.sessionId, ...(piece.stages ?? []).map(stage => stage.sessionId)])).filter((id): id is string => !!id))
  const ready = $derived(!!setup && setup.provider && setup.machine && setup.project)
  const live = $derived(records.some(record => record.state === 'starting'))
  // The list and the detail are drawn once there is a pipeline to show.
  const board = $derived(!loading && listed.length > 0)

  // When the read in hand began, 0 when none is: the timer leaves a read that is still under way alone, since starting
  // another aborts it and a controller slower than the timer would then never be read at all.
  let reading = 0
  async function load(quiet = false) {
    controller?.abort(); controller = new AbortController()
    const current = controller, mine = ++epoch, startedAt = Date.now()
    reading = startedAt
    try {
      // The sessions hold the requests to allow, so they are read with the pipelines that wait on them. Without them the last ones stay.
      const [{ outcomes: owned, queuePaused: paused, yoloAllowed: allowed, issues: listed }, view, live] = await Promise.all([readGafferFactory(current.signal, quiet), listGafferGoals(current.signal, quiet).then(view => ({ ...view, ahead: view.readAt - Date.now() })), terminalSessions(current.signal).catch(() => undefined)])
      if (mine !== epoch) return
      // The server's time came with the goals, and has gone on while the slowest of the three was waited for.
      records = owned; issues = listed; queuePaused = !!paused; yoloAllowed = allowed; goals = view.goals; readAt = Date.now() + view.ahead; error = ''
      if (live) { sessions = live; sessionsFailed = false }
      onread?.(owned, view.goals, startedAt)
    } catch (e) { if (mine === epoch && !current.signal.aborted) error = e instanceof Error ? e.message : 'The factory could not be read.' }
    finally { if (mine === epoch) { loading = false; reading = 0 } }
  }
  // What the timers do: nothing while the page is out of sight, or while something on it would be lost by a read.
  const refresh = (quiet = false) => { if (!document.hidden && !outcomeOpen && !choices?.holdsRefresh() && !adding && !reporting && !(reading && Date.now() - reading < 30000)) void load(quiet) }
  // Start on an issue reads it whole, as it is on GitHub now, and opens the outcome form filled in with it. Nothing runs yet.
  async function issueAct(act: () => Promise<void>, failed: string) {
    if (issueBusy) return
    issueBusy = true; notice = ''; bad = false
    try { await act() }
    catch (e) {
      if (life.signal.aborted) return
      if (signedOut(e)) { life.abort(); onsignedout?.(new UnauthorizedError()); return }
      notice = e instanceof Error ? e.message : failed; bad = true
      void load()
    } finally { issueBusy = false }
  }
  const startIssue = (issue: FactoryIssue) => issueAct(async () => {
    // The server gives the machine 40 s to answer, and then says why there is none.
    const whole = await readGafferIssue(issues?.repo ?? '', issue.number, AbortSignal.any([life.signal, AbortSignal.timeout(45_000)]))
    if (life.signal.aborted || outcomeOpen) return
    const { objective, shortened } = issueObjective(whole)
    openOutcome(whole.projectId, objective, { projectId: whole.projectId, repo: whole.repo, number: whole.number, title: whole.title || `Issue #${whole.number}`, revision: whole.revision, shortened })
  }, 'The issue could not be read.')
  const hideIssue = (issue: FactoryIssue, hidden: boolean) => issueAct(async () => { await hideGafferIssue(issues?.repo ?? '', issue.number, hidden); await load() }, 'The issue was not changed.')
  // A pause starts no new session, not even a next stage; the sessions at work go on.
  async function pauseQueue(paused: boolean) {
    if (pausing) return
    pausing = true; notice = ''; bad = false
    try { await pauseGafferQueue(paused); queuePaused = paused; if (!paused) notice = 'The queue is resumed. Waiting work starts by itself.' }
    catch (e) {
      if (signedOut(e)) { life.abort(); onsignedout?.(new UnauthorizedError()); return }
      notice = e instanceof Error ? e.message : paused ? 'The queue was not paused.' : 'The queue was not resumed.'; bad = true
    } finally { pausing = false }
    await load()
  }
  async function loadSetup() {
    try {
      const [settings, machines, projects] = await Promise.all([getGafferSettings(), terminalMachines().catch(() => []), listFolderProjects().catch(() => [])])
      setup = { provider: settings.available && settings.providers.some(p => p.isDefault && p.enabled), machine: machines.some(m => m.ready), project: projects.length > 0 }
    } catch { setup = null }
  }
  onMount(() => {
    void load(); void loadSetup(); void loadRail()
    const query = matchMedia(NARROW), small = matchMedia(PHONE), resized = () => { narrow = query.matches; phone = small.matches }
    query.addEventListener('change', resized); small.addEventListener('change', resized)
    const railTimer = setInterval(() => { if (!document.hidden && !outcomeOpen) void loadRail() }, 15_000)
    void getProfile().then(p => { removeMode = p.profile.factoryRemoveMode === 'delete' ? 'delete' : 'archive' }).catch(() => { /* archiving is the safe default */ })
    void getYoloSetting().then(found => { yoloSetting = found }).catch(() => { yoloSetting = { allowed: false } })
    // A page opened to give Gaffer an outcome (from Home or the chat) starts in the workspace.
    if (new URLSearchParams(location.search).get('outcome') === '1') openOutcome(wanted, initialObjective)
    const named = new URLSearchParams(location.search).get('template')
    if (named) { templateWanted = named; templatesOpen = true }
    const timer = setInterval(() => { clock = Date.now(); refresh() }, 5000)
    const changed = () => void load()
    window.addEventListener(GAFFER_GOALS_CHANGED, changed)
    // A tab left in the background read nothing, so what it shows is old: it is read again as soon as it is looked at.
    const shown = () => { if (!document.hidden) { clock = Date.now(); refresh(); void loadRail() } }
    document.addEventListener('visibilitychange', shown)
    // Something was answered or done elsewhere (the bell, another surface): the list and the sessions' approvals are read
    // again at once. A signal this page sent itself while busy is skipped: the action reads again when it ends.
    const offAttention = onAttentionChanged(() => { if (busy) { missed = true; return } heard = true; queueMicrotask(() => { heard = false }); void load(); void loadRail(true) })
    return () => { offAttention(); epoch++; controller?.abort(); life.abort(); clearInterval(timer); clearInterval(railTimer); query.removeEventListener('change', resized); small.removeEventListener('change', resized); window.removeEventListener(GAFFER_GOALS_CHANGED, changed); document.removeEventListener('visibilitychange', shown) }
  })
  function leaveWizard(cancel = false) {
    if (cancel && history.state?.fromHome && !outcomeAddTo) {
      leavingHome = true
      openedHere = false
      history.back()
      return
    }
    if (openedHere && !outcomeAddTo && new URLSearchParams(location.search).get('outcome') === '1') {
      openedHere = false
      history.back()
    } else void closeOutcome()
  }
  // The form goes, and its entry in the history is the page's own from here on.
  function dropOutcomeForm() {
    dropForm()
    openedHere = false
    outcomeOpen = false; outcomeTemplate = undefined; outcomeAddTo = undefined; outcomeOpener = null; floorKey++
    const state = { ...history.state }
    delete state.fromHome
    delete state.outcomeTemplate
    history.replaceState(state, '', addressed({ outcome: null, project: null }))
  }
  const readAgain = () => Promise.all([load(), loadSetup(), loadRail(true)])
  // Start in the form opens the page on the first pipeline it started, from the answer: the read that follows may be slow.
  // `problem` is what could not go with it.
  function openStarted(record: Outcome, key: string, problem: string) {
    const id = `${record.id}.${key}`
    // The form's own entry in the history becomes the pipeline's. Where the list is what is under it, ‹ Factory goes back to it.
    if (openedHere) pushed = !new URLSearchParams(location.search).get('pipeline')
    dropOutcomeForm()
    records = records.some(item => item.id === record.id) ? records.map(item => item.id === record.id ? record : item) : [record, ...records]
    loading = false; wanted = ''
    // Narrowed to where it is not, the page would hide it. A project that the page has not read yet ends the scope.
    if (!inScope(record)) scope = { kind: 'project', id: record.projectId }
    select(id); showInList(id); focusTitle()
    notice = problem; bad = !!problem
    void readAgain()
  }
  async function closeOutcome() {
    const opener = outcomeOpener
    dropOutcomeForm()
    await readAgain(); await tick()
    if (opener?.isConnected) opener.focus({ preventScroll: true }); else if (outcomeButton?.isConnected) outcomeButton.focus({ preventScroll: true }); else welcome?.focus()
  }
  async function stop(record: Outcome) {
    if (busy) return
    busy = true; notice = ''; bad = false
    try { await stopGafferOutcome(latest(record)); signalAttentionChanged(); notice = 'Stopped. Sessions not yet started stay unstarted; the ones already started keep running.' }
    catch (e) { fail(e, 'The outcome was not stopped.') }
    busy = false
    await load()
  }
  async function putAway(record: Outcome, mode: 'archive' | 'delete' | 'restore') {
    if (busy) return
    // On a narrow screen a detail whose outcome goes away closes: back to the list, the address cleared, and the focus on
    // the list's first item.
    const leaving = mode !== 'restore' && narrow && chosenId.startsWith(`${record.id}.`)
    busy = true; notice = ''; bad = false; deleting = null
    try {
      const current = latest(record)
      if (mode === 'delete') { await deleteGafferOutcome(current); notice = `Deleted “${short(record.objective)}”. Its sessions and pull requests were not touched.` }
      else if (mode === 'archive') { await archiveGafferOutcome(current); notice = `Archived “${short(record.objective)}”. Show archived outcomes to bring it back.` }
      else { await restoreGafferOutcome(current); notice = `Restored “${short(record.objective)}”.` }
      signalAttentionChanged()
    } catch (e) { fail(e, 'That outcome was not changed.') }
    busy = false
    await load()
    if (leaving && !byId.has(chosenId)) {
      // The detail was opened by a history entry: take that entry back, so one Back press leaves the page afterwards.
      if (pushed) { addEventListener('popstate', () => void tick().then(focusFirst), { once: true }); history.back() }
      else { chosenId = ''; address({ pipeline: null }, ''); void tick().then(focusFirst) }
    }
  }
  // One finished pipeline put away on its own, leaving the rest of its outcome on the floor.
  async function putPipelineAway(record: Outcome, piece: GafferOutcomeSession, mode: 'archive' | 'delete' | 'restore') {
    if (busy) return
    const leaving = mode === 'delete' && narrow && chosenId === `${record.id}.${piece.key}`
    busy = true; notice = ''; bad = false; deletingPipeline = null
    try {
      const current = latest(record)
      if (mode === 'delete') { await deleteGafferPipeline(current, piece.key); notice = `Deleted “${short(piece.title)}”. Its session and pull request were not touched.` }
      else if (mode === 'archive') { await archiveGafferPipeline(current, piece.key); notice = `Archived “${short(piece.title)}”. Show archived pipelines to bring it back.` }
      else { await restoreGafferPipeline(current, piece.key); notice = `Restored “${short(piece.title)}”.` }
      signalAttentionChanged()
    } catch (e) { fail(e, 'That pipeline was not changed.') }
    busy = false
    await load()
    if (leaving && !byId.has(chosenId)) {
      if (pushed) { addEventListener('popstate', () => void tick().then(focusFirst), { once: true }); history.back() }
      else { chosenId = ''; address({ pipeline: null }, ''); void tick().then(focusFirst) }
    }
  }
  // Every finished outcome in view, archived in turn: there is no request that takes several. One with a pipeline that
  // could not start waits for the person, so it is left out.
  const clearable = $derived(listed.filter(record => !record.archivedAt && outcomeFinished(record) && !record.sessions.some(piece => unwatched(piece) || uncertain(piece) || !piece.archivedAt && couldNotStart(piece))))
  async function archiveFinished() {
    if (busy) return
    busy = true; notice = ''; bad = false
    const all = clearable; let done = 0
    try {
      for (const record of all) { await archiveGafferOutcome(latest(record)); done++ }
      notice = `Archived ${done} finished outcomes. Show archived outcomes to bring one back.`
    } catch (e) { fail(e, 'The outcomes were not archived.'); if (done) notice = `Archived ${done} of ${all.length}, then stopped: ${notice}` }
    if (done) signalAttentionChanged()
    busy = false
    await load()
  }
  // What a card in the list offers: the account's way of putting a finished outcome away, or a finished pipeline of
  // an outcome still on the line. An archived card keeps to its Details.
  const putawayFor = (record: Outcome, piece: GafferOutcomeSession) => {
    if (record.archivedAt || piece.archivedAt) return undefined
    if (outcomeFinished(record)) {
      const many = record.sessions.length > 1 ? ` (${record.sessions.length} pipelines)` : ''
      return removeMode === 'delete' ? { label: `Delete outcome${many}…`, run: () => { deleting = record } } : { label: `Archive outcome${many}`, run: () => void putAway(record, 'archive') }
    }
    if (!pipelineFinished(piece)) return undefined
    return removeMode === 'delete' ? { label: 'Delete pipeline…', run: () => { deletingPipeline = { record, piece } } } : { label: 'Archive pipeline', run: () => void putPipelineAway(record, piece, 'archive') }
  }
  const sessionWord = (piece: GafferOutcomeSession) => !piece.sessionId || piece.sessionState === 'gone' ? '' : piece.sessionState === 'ended' ? 'Read the ended session' : 'Open the session'
  const latest = (record: Outcome) => records.find(item => item.id === record.id) ?? record
  // What happened to an outcome's pipelines, read from the activity log when asked for. Each ask reads it again, so a
  // read that failed can be tried again by opening the row once more.
  let timeline = $state<Record<string, { events: ActivityEvent[]; error: string; loading: boolean }>>({})
  async function loadHistory(record: Outcome) {
    timeline = { ...timeline, [record.id]: { events: timeline[record.id]?.events ?? [], error: '', loading: true } }
    try { timeline = { ...timeline, [record.id]: { events: await listGafferOutcomeHistory(record.id), error: '', loading: false } } }
    catch (e) { timeline = { ...timeline, [record.id]: { events: [], error: e instanceof Error ? e.message : 'The history could not be read.', loading: false } } }
  }
  let expanded = $state<Record<string, boolean>>({})
  // A started outcome's run mode: YOLO is its agents acting without asking, Gaffer taking its decisions and its
  // pipelines merging by themselves, all switched together. Turning it on is confirmed first.
  let yoloAsk = $state<Outcome | null>(null)
  // The Allow YOLO setting: a hint before the click; the server's refusal is still always shown. It comes with every read
  // of the outcomes, absent when not known. The one read as the page opens stands in for that, and counts a failed read
  // as off, so it never decides what a refused stage is offered.
  let yoloAllowed = $state<boolean | undefined>()
  let yoloSetting = $state<YoloSetting | null>(null)
  const outcomeTools = (record: Outcome) => [...new Set([record.tool, ...record.sessions.flatMap(piece => (piece.stages ?? []).map(stage => stage.tool))].filter(Boolean))]
  const projectOf = (record: Outcome) => projects?.find(p => p.id === record.projectId)
  function yoloFor(record: Outcome) {
    const account = yoloAllowed ?? yoloSetting?.allowed, rule = yoloRule(projectOf(record))
    const without = outcomeTools(record).filter(id => !CATALOGUE.find(agent => agent.id === id)?.yolo)
    const why = !account
      ? account === false ? 'An owner or admin can allow YOLO for this account in Settings.' : 'Reading whether your account allows YOLO…'
      : rule ? rule
      : without.length ? `${without.map(chatToolName).join(' and ')} ${without.length === 1 ? 'has' : 'have'} no YOLO option reet can use for that.` : ''
    const on = runMode(record) === 'yolo'
    return { on, partly: runMode(record) === 'partly', canTurnOn: !why, why, run: (next: boolean) => void setYolo(record, next) }
  }
  // The approval prompt the switch was made from: once on YOLO, its waiting command is allowed so it is not asked twice.
  let yoloAllow = $state<{ sessionId: string; permissionId: string } | null>(null)
  const unswitched = (titles: string[]) => titles.length ? ` The session in hand for ${titles.map(title => `“${title}”`).join(', ')} could not be switched and keeps its own setting; change it in that session, or it changes with the next stage.` : ''
  async function setYolo(record: Outcome, on: boolean, confirmed = false, allow: { sessionId: string; permissionId: string } | null = null) {
    if (busy || runMode(record) === (on ? 'yolo' : 'ask')) return
    if (on && !confirmed) { yoloAsk = record; yoloAllow = allow; return }
    yoloAsk = null; yoloAllow = null
    busy = true; notice = ''; bad = false
    try {
      let next = latest(record), notSwitched: string[] = []
      // YOLO is refused while an agent controls the run: taking the decisions takes control back first.
      if (on && next.controllerId) next = await setGafferOutcomeAutomation(next, true)
      if (on || next.yolo) ({ outcome: next, notSwitched } = await setGafferOutcomeYolo(next, on, on))
      if (!!next.automation !== on) await setGafferOutcomeAutomation(next, on)
      // The switch may already have let the command through, so a refusal here is not a failure.
      if (allow) await chatAnswer(allow.sessionId, allow.permissionId, true).catch(() => {})
      signalAttentionChanged()
      notice = (on ? 'This run is on YOLO: its agents act without asking you, Gaffer takes the decisions when a stage stops, and each pipeline merges once every check passes, no review thread is open and there are no conflicts. A stage you set to Ask me keeps asking.' : 'This run asks you again: its agents ask before they act, you take the decisions when a stage stops, and a merge YOLO allowed waits for you. A stage you set to YOLO keeps its own mode.') + unswitched(notSwitched)
    }
    catch (e) { fail(e, 'That was not changed.') }
    busy = false
    await load()
  }
  // Approvals: YOLO is the whole run's, so it runs to merged. Ask me takes back only the approvals, and the merges YOLO allowed.
  async function setApprovals(record: Outcome, on: boolean) {
    if (on) return setYolo(record, true)
    if (busy || !record.yolo) return
    busy = true; notice = ''; bad = false
    try {
      const { notSwitched } = await setGafferOutcomeYolo(latest(record), false)
      signalAttentionChanged()
      notice = 'This run’s agents ask before they act, and a merge YOLO allowed waits for you. A stage you set to YOLO keeps its own mode.' + unswitched(notSwitched)
    }
    catch (e) { fail(e, 'That was not changed.') }
    busy = false
    await load()
  }
  // The controlling agent asked for YOLO: yes keeps the agent in control, now on YOLO.
  async function answerApproval(record: Outcome, approve: boolean) {
    if (busy) return
    busy = true; notice = ''; bad = false
    try {
      await answerGafferApproval(latest(record), approve)
      signalAttentionChanged()
      notice = approve ? `✓ This run is on YOLO. ${record.controllerName || 'Your agent'} still decides when a stage stops.` : `✓ Declined. ${record.controllerName || 'Your agent'} is told.`
    }
    catch (e) { fail(e, 'Your answer was not recorded.') }
    busy = false
    await load()
  }
  // Who takes an outcome's decisions when a stage stops: the person, or Gaffer for them.
  async function setDecisions(record: Outcome, on: boolean) {
    if (busy || !!record.automation === on) return
    busy = true; notice = ''; bad = false
    try { await setGafferOutcomeAutomation(latest(record), on); signalAttentionChanged(); notice = on ? `Gaffer takes this outcome’s decisions from now on, and records each one here. ${stillYours(!!record.yolo, record.sessions.every(piece => mergesByItself(record, piece)))}` : 'You take this outcome’s decisions again.' }
    catch (e) { fail(e, 'That was not changed.') }
    busy = false
    await load()
  }
  // A link from Home or elsewhere names one pipeline by its anchor (/factory#pipeline-…): it is chosen once the page has it.
  // An address that names one (?pipeline=…) of an archived outcome shows archived outcomes, so a reload or a shared link
  // finds it as the hash does.
  let sought = false
  $effect(() => {
    if (sought || loading || !records.length) return
    sought = true
    const named = records.find(item => chosenId.startsWith(`${item.id}.`))
    const chosenPiece = named?.sessions.find(piece => `${named.id}.${piece.key}` === chosenId)
    if (chosenPiece && (named?.archivedAt || chosenPiece.archivedAt)) {
      showArchived = true
      void tick().then(() => { const item = byId.get(chosenId); if (item && !opened[item.section]) opened = { ...opened, [item.section]: true } })
    }
    const id = decodeURIComponent(location.hash.slice(1))
    if (!id.startsWith('pipeline-')) return
    const record = records.find(item => id.startsWith(`pipeline-${item.id}-`))
    const piece = record?.sessions.find(item => pipelineAnchor(record.id, item.key) === id)
    if (!record || !piece) return
    if (record.archivedAt || piece.archivedAt) showArchived = true
    select(`${record.id}.${piece.key}`)
    showInList(`${record.id}.${piece.key}`)
    focusTitle()
  })
  const pipelineOf = (event: ActivityEvent) => { try { return String(JSON.parse(event.detail || '{}').pipeline ?? '') } catch { return '' } }
  // Sending a pipeline back to a stage to be done again.
  let sending = $state<{ record: Outcome; piece: GafferOutcomeSession } | null>(null)
  // A stage opened from a list item's stages line to show and change its agent, model and effort.
  let stagePanel = $state<{ record: Outcome; piece: GafferOutcomeSession; at: number } | null>(null)
  $effect(() => { if (sending || adding) dialogError = '' })
  async function sendBack(reason: string, stage: string) {
    if (!sending || busy) return
    const { record, piece } = sending
    busy = true; notice = ''; bad = false; dialogError = ''
    try { await sendGafferPipelineBack(record, piece.key, stage, reason, undefined, mergeHeld(record, piece) ? { heldMerge: true } : undefined); signalAttentionChanged(); notice = `Sent “${piece.title}” back to ${stageInSentence(stage)}. The controller is starting that stage again.`; sending = null }
    catch (e) { dialogError = e instanceof Error ? e.message : 'That pipeline was not sent back.' }
    busy = false
    await load()
  }
  // How a pipeline's merge is decided. Choosing it on a run already on YOLO is the yes the server asks for.
  async function mergeMode(record: Outcome, piece: GafferOutcomeSession, on: boolean) {
    if (busy) return
    busy = true; notice = ''; bad = false
    try { await setGafferPipelineAutoMerge(record, piece.key, on, on && !!record.yolo); signalAttentionChanged(); notice = on ? `“${piece.title}” will merge by itself once every check passes.` : `“${piece.title}” will stop at Ready to merge and wait for you.` }
    catch (e) { fail(e, 'The merge setting was not changed.') }
    busy = false
    await load()
  }
  async function report(record: Outcome) {
    if (busy || reporting) return
    reporting = record.id; notice = ''; bad = false
    try {
      const next = await reviewGafferOutcome(latest(record))
      records = records.map(item => item.id === next.id ? next : item)
      // A new report's proposals start ticked again.
      const { [next.id]: _, ...rest } = picked; picked = rest
    } catch (e) { fail(e, 'Gaffer could not report on this outcome.') }
    reporting = ''
  }
  // Every proposal starts ticked, whoever asked for the report and whenever the page was opened; nothing is added until the person says so.
  const ticked = (record: Outcome) => picked[record.id] ?? (record.report?.proposals ?? []).map(item => item.title)
  const chosenProposals = (record: Outcome) => (record.report?.proposals ?? []).filter(item => ticked(record).includes(item.title))
  function pick(record: Outcome, title: string, on: boolean) {
    const now = ticked(record)
    picked = { ...picked, [record.id]: on ? [...now, title] : now.filter(item => item !== title) }
  }
  // The outcome as an outside agent reads it, copied for the person to paste. Where the browser will not copy, the report
  // is shown to select and copy by hand.
  let reportShown = $state(''), reportOpener = $state<HTMLElement | null>(null)
  // The report may wait for the machine (its criteria are read live), so the copy starts inside the click with the text
  // to follow, and the button says it is copying until then.
  let copying = $state('')
  async function copyReport(record: Outcome, opener?: HTMLElement) {
    if (copying) return
    reportOpener = opener ?? null
    notice = ''; bad = false; copying = record.id
    try {
      const done = await copyLater(getWorkReport(record.id))
      if (done.ok) notice = `Copied the work report for “${short(record.objective)}”. Paste it to your agent.`
      else reportShown = done.text
    } catch (e) { fail(e, 'The work report could not be read.') }
    finally { copying = '' }
  }
  async function add(chosen: AddedPipeline[], pathway: string) {
    if (!adding || busy) return
    const record = adding
    busy = true; notice = ''; bad = false; dialogError = ''
    try {
      await addGafferPipelines(latest(record), chosen, undefined, pathway || undefined)
      signalAttentionChanged()
      adding = null
      notice = chosen.length === 1 ? `Added “${chosen[0].title}”. The controller is starting it.` : `Added ${chosen.length} pipelines. The controller is starting them.`
    } catch (e) { dialogError = e instanceof Error ? e.message : 'The pipelines were not added. Nothing was started.' }
    busy = false
    await load()
  }
  const when = (at: number) => formatWhen(at, timeZone, dateFormat)
  // What is left of the plan of the agent doing a pipeline's stage in hand, where the pipeline's machine, or its microVM, reads sign-ins.
  // The same figures as the machine's settings; nothing is asked of the machine.
  let plans = $state<Record<string, MachineAccounts>>({}), planClock = $state(Date.now())
  let planMachines = $state<Map<string, string>>(new Map())
  const planAgents = $derived([...new Set(records.flatMap(o => [o.agentId, ...o.sessions.filter(piece => piece.state !== 'done').map(piece => machineOf(o, piece))]).filter(id => id && planMachines.has(id)))].sort().join(','))
  $effect(() => {
    const ids = planAgents ? planAgents.split(',') : []
    if (!ids.length) return
    let live = true
    const read = () => { for (const id of ids) void machinePlans(id).then(answer => { if (live && answer) { plans = { ...plans, [id]: answer }; planClock = Date.now() } }) }
    read()
    const timer = setInterval(read, PLAN_REFRESH)
    return () => { live = false; clearInterval(timer) }
  })
  // The windows that apply to the stage's model, as the controller judges them when it balances a stage.
  const planFor = (record: Outcome, piece: GafferOutcomeSession) => { const stage = piece.stages?.[piece.stage ?? 0], tool = stage?.tool ?? record.tool, on = machineOf(record, piece); return planEntries([{ host: planMachines.get(on) ?? '', answer: plans[on] }], planClock, stage?.model ?? record.model ?? '').filter(entry => entry.tool === tool) }
  const crew = (piece: GafferOutcomeSession, record: Outcome) => {
    const stage = piece.stages?.[piece.stage ?? 0]
    const tool = stage?.tool ?? record.tool, model = stage?.model ?? record.model ?? ''
    // A stage's own empty source is Cline's own choice; the outcome's source is only the fallback when a piece has no stage.
    const source = stage ? stage.provider ?? '' : record.provider ?? ''
    return `${chatToolName(tool)}${model ? ` · ${model}` : ''}${source ? ` · ${sourceLabel(source)}` : ''}${stage?.effort ? ` · ${effortWord(stage.effort)} effort` : ''}${stage?.effortNotOffered ? `${stage.effort ? '' : " · agent's default effort"} (${effortWord(stage.effortNotOffered)} is not offered)` : ''}`
  }

  // The list: one item per pipeline. A session holding a tool approval makes its pipeline an Approval item, answered
  // from the item itself. An archived outcome's pipelines need nobody, so they sit with the finished.
  const held = $derived(new Map((sessions ?? []).flatMap(session => session.pendingPermission?.permissionId ? [[session.id, session.pendingPermission] as const] : [])))
  const approvalFor = (sessionId: string | undefined) => {
    const p = sessionId ? held.get(sessionId) : undefined
    return p ? approvalOf(p) : undefined
  }
  // What waits and works in each project, whatever the page is narrowed to: the picker and the wide rail both say it.
  const projectCounts = $derived.by(() => {
    const counts = new Map<string, { waiting: number; working: number }>()
    for (const item of factoryItems(floor, byConversation, new Set(held.keys()), machinesAway)) {
      if (item.archived) continue
      const count = counts.get(item.projectId) ?? { waiting: 0, working: 0 }
      if (item.section === 'waiting') count.waiting++; else if (item.section === 'working') count.working++
      counts.set(item.projectId, count)
    }
    return counts
  })
  const railDetail = $derived(new Map((projects ?? []).map(p => [p.id, `${projectCounts.get(p.id)?.waiting ?? 0} waiting · ${projectCounts.get(p.id)?.working ?? 0} working`] as const)))
  const items = $derived(factoryItems(listed, byConversation, new Set(held.keys()), machinesAway).map((item): FactoryItem => item.archived ? { ...item, section: 'finished' } : item).filter(item => showArchived || !item.archived))
  // How far each pipeline's start is, by its item, against the server's clock of the same read.
  const starts = $derived(new Map<string, SessionStart>(listed.flatMap(record => record.sessions.flatMap(piece => {
    const start = pipelineStart(record, piece, readAt, machineHosts.get(piece.vm?.host ?? ''))
    return start ? [[`${record.id}.${piece.key}`, start] as const] : []
  }))))
  // A start goes on faster than a stage, so it is read more often, and quietly: the shell shows no progress bar for it.
  const anyStarting = $derived(items.some(item => item.kind === 'starting'))
  $effect(() => {
    if (!anyStarting) return
    const timer = setInterval(() => refresh(true), 2000)
    return () => clearInterval(timer)
  })
  const yoloOwners = $derived(yoloOwnersOf(items))
  const pairs = $derived(new Map<string, { record: Outcome; piece: GafferOutcomeSession }>(listed.flatMap(record => record.sessions.map(piece => [`${record.id}.${piece.key}`, { record, piece }] as const))))
  const byId = $derived(new Map(items.map(item => [item.id, item])))
  const waitingItems = $derived(inSection(items, 'waiting'))
  const counted = $derived(items.filter(item => !item.archived))
  const count = (section: FactorySection) => counted.filter(item => item.section === section).length

  // Which sections are open, remembered in this browser for this person. The first time, only Waiting for you and GitHub issues are.
  const SECTIONS_FIRST = { waiting: true, issues: true }
  const storage = () => { try { return localStorage } catch { return undefined } }
  const sectionsKey = $derived(`reet.factory.sections.${userId}`)
  let opened = $state<Record<string, boolean>>({ ...SECTIONS_FIRST }), openedFor = ''
  $effect.pre(() => { if (openedFor !== sectionsKey) { openedFor = sectionsKey; opened = readSections(storage(), sectionsKey, SECTIONS_FIRST) } })
  function toggleSection(name: string) {
    opened = { ...opened, [name]: !opened[name] }
    writeSections(storage(), sectionsKey, opened)
  }

  // The chosen pipeline is named in the address (?pipeline=<outcome>.<key>), so a reload or a shared link reopens it.
  // On a wide screen one is always shown: the chosen one, else the first waiting, else the first working. Once shown it
  // stays, even when it moves to another section. On a narrow screen the detail is open only while one is chosen.
  // On a narrow screen, opening a pipeline from the list is a step the browser's Back undoes: it is pushed onto the
  // history, and `pushed` says so. Previous and next, a wide screen, and a page entered on ?pipeline= replace instead.
  const addressed = (changes: Record<string, string | null>, hash = location.hash) => {
    const url = new URL(location.href)
    for (const [name, value] of Object.entries(changes)) { if (value) url.searchParams.set(name, value); else url.searchParams.delete(name) }
    url.hash = hash
    return url
  }
  const address = (changes: Record<string, string | null>, hash = location.hash) => history.replaceState(history.state, '', addressed(changes, hash))
  let pushed = false
  let chosenId = $state(new URLSearchParams(location.search).get('pipeline') ?? ''), shownId = $state('')
  let pane = $state<HTMLElement>()
  // A pipeline's delivery review is opened from Home, a waiting item or the address (?pipeline=…&review=1): that
  // pipeline is chosen, its review card is read at once, scrolled into view and focused. `reviewFor` is the pipeline
  // whose review was asked for; `reviewFocus` is the one-time move of the focus once the page has it.
  const askedForReview = new URLSearchParams(location.search).get('review') === '1'
  // svelte-ignore state_referenced_locally
  let reviewFor = $state(askedForReview ? chosenId : ''), reviewFocus = $state(askedForReview)
  async function focusReview(item: FactoryItem) {
    await tick(); await tick()
    const card = document.getElementById(deliveryAnchor(item.outcomeId, item.key))
    card?.scrollIntoView({ block: 'start' })
    card?.querySelector<HTMLElement>('h3')?.focus({ preventScroll: true })
  }
  $effect(() => {
    if (!reviewFocus || !selected || !pairs.has(selected.id) || reviewFor !== selected.id) return
    reviewFocus = false
    void focusReview(selected)
  })
  const firstId = $derived((waitingItems[0] ?? inSection(items, 'working')[0])?.id ?? '')
  $effect(() => { if (!narrow && !byId.has(chosenId) && !byId.has(shownId) && shownId !== firstId) shownId = firstId })
  const selectedId = $derived(byId.has(chosenId) ? chosenId : narrow ? '' : byId.has(shownId) ? shownId : firstId)
  const selected = $derived(selectedId ? byId.get(selectedId) : undefined)
  const selectedPair = $derived(selectedId ? pairs.get(selectedId) : undefined)
  const detailOpen = $derived(narrow && !!selected)
  const place = $derived(selected ? waitingItems.findIndex(item => item.id === selected.id) : -1)
  // Its section opens so the item can be seen in the list.
  const showInList = (id: string) => void tick().then(() => {
    const item = byId.get(id)
    if (!item) return
    if (!opened[item.section]) opened = { ...opened, [item.section]: true }
    void tick().then(() => { if (!narrow) document.getElementById(pipelineAnchor(item.outcomeId, item.key))?.scrollIntoView({ block: 'nearest' }) })
  })
  // The detail's title takes the focus when the detail opens as a screen of its own or from a link.
  const focusTitle = () => void tick().then(() => pane?.querySelector<HTMLElement>('h2')?.focus({ preventScroll: true }))
  function select(id: string) {
    chosenId = id
    if (id) shownId = id
    reviewFor = ''
    address({ pipeline: id || null, review: null }, '')
    if (narrow) void tick().then(() => scrollTo({ top: 0 })); else if (pane) pane.scrollTop = 0
  }
  // Details on an item: on a narrow screen a new history entry, with the focus on the detail's title.
  function open(id: string) {
    if (!narrow || byId.has(chosenId)) { select(id); return }
    history.pushState(history.state, '', addressed({ pipeline: id, review: null }, ''))
    reviewFor = ''
    pushed = true; chosenId = id; shownId = id
    void tick().then(() => scrollTo({ top: 0 }))
    focusTitle()
  }
  // The list's first item takes the focus: its Details button, or with every section closed, the first section's head.
  function focusFirst() {
    const list = document.querySelector<HTMLElement>('.factory .list')
    const first = list?.querySelector<HTMLElement>('.item button[aria-label^="Details"], button.item') ?? list?.querySelector<HTMLElement>('button[aria-expanded]')
    first?.focus({ preventScroll: true }); first?.scrollIntoView({ block: 'nearest' })
  }
  // Back to the list, at the item that was open, with the focus on its Details button.
  const returnTo = (item: FactoryItem | undefined) => {
    // A frame later: after Back the browser first puts the list where it was, which for a pipeline just started is not at it.
    if (item) void tick().then(() => requestAnimationFrame(() => {
      const card = document.getElementById(pipelineAnchor(item.outcomeId, item.key))
      card?.scrollIntoView({ block: 'center' })
      card?.querySelector<HTMLElement>('button[aria-label^="Details"]')?.focus({ preventScroll: true })
    }))
  }
  function back() {
    if (pushed) { history.back(); return }
    const item = selected
    select('')
    returnTo(item)
  }
  // The browser's Back and Forward move between the list and the detail opened from it.
  onMount(() => {
    const moved = () => {
      const wantsOutcome = new URLSearchParams(location.search).get('outcome') === '1'
      if (outcomeOpen && !outcomeAddTo && !wantsOutcome) {
        if (location.pathname !== '/factory') {
          if (!leavingHome && wizard?.keepDraft()) history.pushState({ fromHome: true }, '', '/factory?outcome=1' + (outcomeProject ? '&project=' + encodeURIComponent(outcomeProject) : ''))
          // The person has answered: the form goes now, so that a page loaded afresh does not ask a second time.
          else outcomeOpen = false
          return
        }
        if (openedHere && wizard?.keepDraft()) {
          history.pushState({ ...history.state, outcomeTemplate: $state.snapshot(outcomeTemplate) }, '', addressed({ outcome: '1', project: outcomeProject || null }))
          return
        }
        void closeOutcome()
        return
      }
      if (!outcomeOpen && wantsOutcome) { openOutcome(new URLSearchParams(location.search).get('project') ?? ''); openedHere = true; return }
      const item = selected
      chosenId = new URLSearchParams(location.search).get('pipeline') ?? ''
      reviewFor = new URLSearchParams(location.search).get('review') === '1' ? chosenId : ''
      pushed = !!chosenId
      if (chosenId) { shownId = chosenId; focusTitle() } else returnTo(item)
    }
    addEventListener('popstate', moved)
    return () => removeEventListener('popstate', moved)
  })
  const step = (by: number) => { const next = waitingItems[place + by]; if (next) select(next.id) }

  // Other sessions: Gaffer's goals that are not a pipeline's, and running chats it does not look after yet, in the scope.
  const inScopeSession = (id: string) => scopedIds === undefined || scopedIds.includes((sessions ?? []).find(session => session.id === id)?.projectId ?? '')
  const others = $derived.by(() => {
    // A stage's goal whose outcome is no longer in the list (deleted, or older than the page reads) is still kept to
    // hide its session from the lists. It is not a session the person started, so it is not drawn here unless it needs
    // them. Its saved chat and goal are cleared with the session as the controller sweeps.
    const rows = goals.filter(row => !drawn.includes(row.goal.conversationId) && !strayStageGoal(row) && inScopeSession(row.goal.sessionId))
    const chats = floorCandidates(sessions ?? [], goals.map(row => row.goal)).filter(session => !drawnSessions.includes(session.id) && inScopeSession(session.id))
    // The floor's own words: a row that needs the person is not also counted as followed (GafferFollowedSessions).
    const needs = rows.filter(row => row.attention).length, following = rows.filter(row => row.goal.state === 'active' && !row.attention).length
    return { count: rows.length + chats.length, needs, summary: [needs ? `${needs} need${needs === 1 ? 's' : ''} you` : '', following ? `${following} followed` : '', chats.length ? `${chats.length} not followed` : ''].filter(Boolean).join(' · ') }
  })
  // Other sessions opens by itself when something in it needs the person, whatever was remembered, and then stays
  // open for the visit: answering the last thing that needed them must not close the section under their hands, nor
  // take the dialog they answered it in (Look after this session) with it. Closing it holds for this visit only.
  let othersShut = $state(false), othersCalled = $state(false)
  $effect(() => { if (others.needs > 0) othersCalled = true })
  const othersOpen = $derived(!!opened.others || ((others.needs > 0 || othersCalled) && !othersShut))
  function toggleOthers() {
    if (othersOpen) { othersShut = true; othersCalled = false; if (opened.others) toggleSection('others') }
    else { othersShut = false; toggleSection('others') }
  }

  // Every choice goes through PipelineChoices. The detail's own buttons that do what a choice does are that choice.
  function reviewDelivery(record: Outcome, piece: GafferOutcomeSession) {
    const item = byId.get(`${record.id}.${piece.key}`)
    if (!item) return
    if (selectedId !== item.id || (narrow && !byId.has(chosenId))) open(item.id)
    reviewFor = item.id
    address({ review: '1' })
    void focusReview(item)
  }
  const choose = (choice: NeedChoice, record: Outcome, piece: GafferOutcomeSession) => choice.id === 'review' ? reviewDelivery(record, piece) : choices?.choose(choice, record, piece)
  const actions: DetailActions = {
    choose, setDecisions, setApprovals: (record, on) => void setApprovals(record, on), answerApproval, setYolo: (record, on, allow) => void setYolo(record, on, false, allow ?? null), mergeMode, report, loadHistory, stop, putAway, putPipelineAway, deletingPipeline: pair => { deletingPipeline = pair }, pick,
    retry: (record, piece) => choose({ id: 'restart', label: 'Try again' }, record, piece),
    releasing: record => choices?.release(record), copyReport: (record, opener) => void copyReport(record, opener), pasting: pasteOrder, deleting: record => { deleting = record }, adding: record => { adding = record }, savingTemplate: record => { savingTemplate = record }, openTemplate: id => { templateWanted = id; templatesOpen = true },
    moving: ({ record, piece }) => choose({ id: 'move', label: 'Move on' }, record, piece),
    telling: ({ record, piece }) => choose({ id: 'tell', label: 'Tell the agent…' }, record, piece), sending: pair => { sending = pair },
    merging: ({ record, piece }) => choose({ id: 'merge', label: 'Approve merge' }, record, piece), managing: goal => choices?.manage(goal),
    changed: next => { if (next) records = records.map(item => item.id === next.id ? next : item); return load() },
  }
  const helpers: DetailHelpers = { crew, planFor, sessionHref, when, usable, mergesByItself, yoloWhy: record => { const { canTurnOn, why } = yoloFor(record); return canTurnOn ? '' : why }, noYolo: record => yoloRule(projectOf(record), yoloAllowed), askMe: (record, piece) => askMeInstead(record, piece, projectOf(record), yoloAllowed), pipelineOf, policyOf: record => { const found = projectOf(record); return found && JSON.stringify(found.deliveryPolicy ?? {}) } }
</script>

{#snippet entry(item: FactoryItem)}{@const pair = pairs.get(item.id)}{#if pair}{@const record = pair.record}{@const piece = pair.piece}
  <WaitingItem {item} standing start={starts.get(item.id)} layout={narrow ? 'card' : 'compact'} pipeline={narrow ? (item.section === 'finished' ? 'dots' : phone ? 'circles' : 'labelled') : 'dots'} selected={!narrow && item.id === selectedId} {busy}
    yolo={record.state !== 'stopped' && yoloOwners.get(record.id) === item.id ? yoloFor(record) : undefined} askMe={askMeInstead(record, piece, projectOf(record), yoloAllowed)} askMeNote={askMeNote(piece)}
    permission={approvalFor(piece.sessionId)} sessionId={piece.sessionId ?? ''} sessionHref={piece.sessionId ? sessionHref(record, piece.sessionId) : ''} sessionLabel={sessionWord(piece)} putaway={putawayFor(record, piece)} usable={choice => usable(choice, piece)} onchoose={choice => choose(choice, record, piece)}
    ondetails={() => open(item.id)} onanswered={answered} onselectstage={index => (stagePanel = { record, piece, at: index })} id={pipelineAnchor(record.id, piece.key)}/>
{/if}{/snippet}

{#snippet section(key: FactorySection, name: string, none: string)}{@const own = inSection(items, key)}{@const away = own.filter(item => item.archived).length}
  <ListSection {name} count={away ? `${own.length - away} · ${away} archived` : own.length} summary={sectionSummary(items, key, clock)} open={!!opened[key]} ontoggle={() => toggleSection(key)}>
    {#if key === 'finished' && clearable.length > 1}<p class="clear"><button class="btn quiet" type="button" disabled={busy} onclick={() => void archiveFinished()}>Archive all {clearable.length} finished outcomes</button></p>{/if}
    {#each own as item (item.id)}{@render entry(item)}{:else}<p class="none">{none}</p>{/each}
  </ListSection>
{/snippet}

{#snippet issuesSection()}{#if issuesShown}
  <ListSection name="GitHub issues" count={issuesWaiting} summary={issuesShown.projectName} open={!!opened.issues} ontoggle={() => toggleSection('issues')}>
    <IssueList view={issuesShown} busy={issueBusy} {when} onstart={issue => void startIssue(issue)} onhide={(issue, hidden) => void hideIssue(issue, hidden)}
      onopen={id => { const record = records.find(item => item.id === id); if (record) open(`${id}.${record.sessions[0].key}`) }}/>
  </ListSection>
{/if}{/snippet}

<!-- Sessions the person started themselves, which Gaffer looks after or could: a section of their own, closed at first. -->
{#snippet floorSection()}
  <ListSection name="Other sessions" count={others.count} summary={others.summary} open={othersOpen} ontoggle={toggleOthers}>
    <div class="floor">
      {#if others.count || scope}<p class="hint">Sessions you started yourself: the ones Gaffer looks after, and the running chats it does not yet.{#if scope}{' '}Only those in {scopeName} are listed.{/if}</p>{/if}
      {#key floorKey}<GafferFollowedSessions inline hidden={drawn} hiddenSessions={drawnSessions} projectIds={scopedIds} {userId} {timeZone} {dateFormat} onerror={e => e instanceof Error ? e.message : 'The sessions could not be read.'} onchanged={load} onselect={() => {}} onhistory={() => {}} onclose={() => {}}/>{/key}
    </div>
  </ListSection>
{/snippet}

{#snippet foot()}{#if readAt}<p class="foot">Read {when(readAt)}{live ? ', while the controller starts sessions' : ''}. The page refreshes every few seconds. Reading the factory makes no model request and starts nothing.</p>{/if}{/snippet}

<div style:display={templatesOpen || outcomeOpen && !outcomeAddTo ? 'none' : 'contents'}>
<div class="factory-page" class:rail-collapsed={railCollapsed} style:--rail-width={`${railWidth}px`}>
<!-- On a desktop the project list is the page's left column, as on Home. A tablet or phone has no rail here: the outcome
     dialog asks for the project instead. -->
<ProjectRailHost rail={!narrow} {projects} {groups} failed={projectsFailed} {savedWaiting} {sessions} {sessionsFailed} reporting={machineReporting} {running} detail={railDetail} known={sessions !== undefined} {worktrees}
  chosen={scope?.kind === 'project' ? scope.id : ''} {scope} onscope={next => (scope = next)} onchoose={() => {}} onnew={project => openOutcome(project.id)} startWord="New outcome"
  collapsed={railCollapsed} oncollapsed={setRailCollapsed} {userId} width={railWidth} onwidth={setRailWidth} onwidthcommit={commitRailWidth}
  signal={bounded} onsettle={settle} onsettlegroups={settleGroups} onwaiting={n => (savedWaiting = n)} onnotice={n => { notice = n?.text ?? ''; bad = !!n?.bad }} onreload={() => void loadRail(true)}
  onsignedout={() => { life.abort(); onsignedout?.(new UnauthorizedError()) }}/>
<div class="factory" class:split={board && !narrow} class:reading={detailOpen}>
  {#if !detailOpen}
    <header class="top">
      <div class="identity"><h1>Factory</h1><p class="factory-purpose">Track the work Gaffer plans and follows for you.</p>{#if records.length}<p class="counts">{count('waiting')} waiting for you · {count('working')} working · {count('finished')} finished</p>{/if}</div>
      <div class="top-actions">
        {#if archivedCount}<button class="btn quiet" type="button" aria-pressed={showArchived} onclick={() => showArchived = !showArchived}>{showArchived ? 'Hide archived' : `Show archived (${archivedCount})`}</button>{/if}
        <button class="btn quiet" type="button" bind:this={templatesButton} onclick={() => { templateWanted = ''; templatesOpen = true }}>Templates</button>
        <a class="btn quiet" href="/factory/pathways">Pathways</a>
        <a class="btn quiet" href="/account/gaffer">Your Gaffer settings</a>
        {#if records.length && !queuePaused}<button class="btn quiet" type="button" disabled={pausing} onclick={() => void pauseQueue(true)}>Pause queue</button>{/if}
        {#if loading || error || records.length || (scope && (listed.length || scope.kind !== 'project'))}<button class="btn primary" type="button" bind:this={outcomeButton} onclick={() => openOutcome()}>New Factory outcome</button>{/if}
      </div>
    </header>
    {#if narrow && (projects ?? []).length}<div class="projects"><ProjectPicker projects={projects ?? []} counts={projectCounts} chosen={scope?.kind === 'project' ? scope.id : ''} group={scope?.kind === 'group' ? scopeName : ''} onchoose={id => (scope = id ? { kind: 'project', id } : null)}/></div>{/if}
    {#if scope}<p class="scope"><span>Showing <strong>{scopeName}</strong>{scope.kind === 'project' ? '. A new outcome starts in this project.' : '.'}</span> <button type="button" class="btn quiet" onclick={() => (scope = null)}>Show all projects</button></p>{/if}
  {/if}
  <KeptNotes />
  {#if notice}<div class="notice" class:bad bind:this={noticeBox}><p role={bad ? 'alert' : 'status'}>{notice}{#if savedTemplate?.notice === notice}{' '}<button class="inline" type="button" onclick={() => { templateWanted = savedTemplate!.id; templatesOpen = true }}>Open it in Templates</button>{/if}</p><button class="inline" type="button" aria-label="Dismiss this message" onclick={() => notice = ''}>Dismiss</button></div>{/if}
  {#if queuePaused}<section class="notice" aria-label="Queue paused"><p><strong>The queue is paused.</strong> No new pipeline or stage starts until you resume it. Agents already at work go on.</p><button class="btn" type="button" disabled={pausing} onclick={() => void pauseQueue(false)}>Resume queue</button></section>{/if}
  {#if error && records.length}<p role="alert" class="warning">{error} Showing the last successful read.</p>{/if}

  {#if setup && !ready && !detailOpen}<section class="setup" aria-label="Set up your factory">
    <GafferCompanionAvatar size={48}/>
    <div class="setup-body">
      <h2>Three things and you’re in business.</h2>
      <ol>
        <li class:done={setup.machine}><span class="tick" aria-hidden="true">{setup.machine ? '✓' : '1'}</span><div><strong>Connect a machine</strong><p>Agents run on your own machines. {#if !setup.machine}<a href="/machines">Add a machine</a>{:else}Connected.{/if}</p></div></li>
        <li class:done={setup.project}><span class="tick" aria-hidden="true">{setup.project ? '✓' : '2'}</span><div><strong>Add a project</strong><p>A folder on that machine for the work, ideally a git repository so each pipeline gets its own worktree. {#if !setup.project}<a href="/">Add a project on Home</a>{:else}Added.{/if}</p></div></li>
        <li class:done={setup.provider}><span class="tick" aria-hidden="true">{setup.provider ? '✓' : '3'}</span><div><strong>Choose Gaffer’s model</strong><p>Gaffer needs its own model to plan and to follow the work. Pick one that supports tools and make it the default. {#if !setup.provider}<a href="/account/gaffer">Open Gaffer settings</a>{:else}Chosen.{/if}</p></div></li>
      </ol>
      <p class="hint">Looking after sessions is switched on by default once Gaffer has a provider, and pipelines stop at <strong>Ready to merge</strong> unless you allow auto-merge. Both are in Gaffer settings.</p>
    </div>
  </section>{/if}

  {#if loading}<p role="status">Reading the factory…</p>
  {:else if error && !records.length}<div class="empty"><h2>The factory could not be read.</h2><p>Nothing is shown because nothing was read, not because there is nothing. The page tries again by itself every few seconds.</p><button class="btn" type="button" onclick={() => { loading = true; void load() }}>Try again now</button></div>
  {:else if scope && !listed.length}<div class="empty"><GafferCompanionAvatar size={56}/><h2>Nothing in {scopeName} yet.</h2><p>{scope.kind === 'project' ? 'Create an outcome to plan and track work for this project.' : 'No outcome has been started in this group’s projects.'}</p>{#if scope.kind === 'project'}<button class="btn primary" type="button" onclick={() => openOutcome()}>New Factory outcome in {scopeName}</button>{/if}</div>
  {:else if !listed.length && shelved.length}<div class="empty"><GafferCompanionAvatar size={56} mood="asleep"/><h2>Nothing on the floor.</h2><p>Every outcome is archived. Show archived to look at them or bring one back.</p></div>
  {:else if !records.length}<FactoryWelcome bind:this={welcome} face={ready} onstart={() => openOutcome()} />
  {:else}
    <div class="board">
      {#if !detailOpen}<div class="list">
        {@render section('waiting', 'Waiting for you', 'Nothing is waiting for you.')}
        {@render issuesSection()}
        {@render section('working', 'Working', 'Nothing is working by itself right now.')}
        {@render section('finished', 'Finished or stopped', 'Nothing has finished or stopped yet.')}
        {@render floorSection()}
        {#if !narrow}{@render foot()}{/if}
      </div>{/if}
      {#if selected && selectedPair}{@const record = selectedPair.record}{@const piece = selectedPair.piece}<div class="pane" bind:this={pane}>
        {#key selected.id}<PipelineDetail {record} {piece} item={selected} issueWhat={issues?.changed?.find(change => change.outcomeId === record.id)?.what} start={starts.get(selected.id)} goal={piece.conversationId ? byConversation.get(piece.conversationId) : undefined} goals={byConversation} {busy} {reporting} {copying} {clock} {planClock}
          timeline={timeline[record.id]} ticked={ticked(record)} bind:expanded {narrow} reviewShown={reviewFor === selected.id} {removeMode} position={place >= 0 ? { at: place + 1, of: waitingItems.length } : undefined} {actions} {helpers}
          permission={approvalFor(piece.sessionId)} onanswered={answered}
          onback={back} onprev={() => step(-1)} onnext={() => step(1)}/>{/key}
      </div>
      {:else if !narrow}<div class="pane resting"><p>Nothing is waiting for you or working. Choose a pipeline in the list to see it here.</p></div>{/if}
    </div>
  {/if}
  {#if !board && !loading}{@render issuesSection()}{@render floorSection()}{/if}
  {#if !(board && !narrow) && !detailOpen}{@render foot()}{/if}
</div>

</div>
</div>

{#if stagePanel}{@const panel = stagePanel}{@const live = records.find(item => item.id === panel.record.id) ?? panel.record}{@const livePiece = live.sessions.find(row => row.key === panel.piece.key) ?? panel.piece}<StagePanel record={live} pipelineKey={panel.piece.key} at={panel.at} noYolo={yoloRule(projectOf(live), yoloAllowed)} onchanged={next => actions.changed(next)} onclose={() => (stagePanel = null)} onrestart={() => { stagePanel = null; choose({ id: 'restart', label: 'Try again' }, live, livePiece) }} />{/if}
{#if templatesOpen}<Templates openId={templateWanted} {timeZone} {dateFormat} onuse={(id, version) => { templatesOpen = false; address({ template: null }); outcomeTemplate = { id, version }; openOutcome() }} onclose={() => { templatesOpen = false; address({ template: null }); void tick().then(() => templatesButton?.focus({ preventScroll: true })) }}/>{/if}
{#if savingTemplate}<TemplateSave record={savingTemplate} onclose={() => (savingTemplate = null)} onsaved={saved => { savingTemplate = null; notice = `Saved as template “${saved.content.name}”, version ${saved.version}.`; savedTemplate = { id: saved.id, notice }; bad = false }}/>{/if}
{#if outcomeOpen}<GafferOutcome bind:this={wizard} page={!outcomeAddTo} template={outcomeTemplate} addTo={outcomeAddTo} {timeZone} {dateFormat} projectId={outcomeProject} initialObjective={outcomeObjective} issue={outcomeIssue} room={floorRoom(goals.map(row => row.goal))} {userId} onstarted={load} onopen={openStarted} onclose={leaveWizard}/>{/if}
<PipelineChoices bind:this={choices} bind:busy {userId} {timeZone} {dateFormat} goals={byConversation} {latest} {notice} onchanged={load} onnotice={(text, failed = false) => { notice = text; bad = failed }} {onsignedout}/>
{#if reportShown}<CopyByHand title="Work report" text={reportShown} opener={reportOpener} onclose={() => (reportShown = '')}/>{/if}
{#if deleting}<ConfirmDialog title={`Delete “${short(deleting.objective)}”?`} body="This erases the outcome, its report and its totals from reet for good. The sessions and pull requests it started are not touched. To keep the record out of sight instead, archive it." confirmLabel="Delete outcome" danger oncancel={() => deleting = null} onconfirm={() => deleting && void putAway(deleting, 'delete')}/>{/if}
{#if deletingPipeline}<ConfirmDialog title={`Delete “${short(deletingPipeline.piece.title)}”?`} body="This erases this pipeline from its outcome for good. Its session and pull request are not touched. To keep the record out of sight instead, archive it." confirmLabel="Delete pipeline" danger oncancel={() => deletingPipeline = null} onconfirm={() => deletingPipeline && void putPipelineAway(deletingPipeline.record, deletingPipeline.piece, 'delete')}/>{/if}
{#if adding}<AddPipelines record={adding} proposals={chosenProposals(adding)} yoloWhy={addOnYoloWhy(latest(adding), yoloRule(projectOf(adding)), yoloAllowed)} {busy} error={dialogError} oncancel={() => adding = null} onconfirm={(pipelines, pathway) => void add(pipelines, pathway)}/>{/if}
{#if sending}{@const upTo = Math.min(sending.piece.stage ?? 0, (sending.piece.stages?.length ?? 1) - 1)}<PipelineNote title={`Send “${sending.piece.title}” back`} intro={`The stage you choose, and every stage after it, is done again in a fresh agent session in the same folder and branch. The agent is told your reason. Nothing already committed is undone.${mergeHeld(sending.record, sending.piece) ? `${mergesByItself(sending.record, sending.piece) ? ' This pipeline merges by itself, so it can merge again without asking you once those stages are done. Choose Wait for me first if you want to approve it.' : ' The merge no longer goes ahead until you approve it again.'} If auto-merge is on for the pull request on GitHub, turn it off there first, or GitHub can still merge what is there now.` : ''}`} label="Why it is going back" placeholder="The review found the export leaks other tenants’ rows." confirmLabel="Send back" from={sendBackStage((sending.piece.stages ?? []).slice(0, upTo + 1))} stages={[...new Map((sending.piece.stages ?? []).slice(0, upTo + 1).map(item => [stageKey(item), stageName(item)]))].map(([kind, label]) => ({ kind, label }))} {busy} error={dialogError} oncancel={() => sending = null} onconfirm={(text, stage) => void sendBack(text, stage)}/>{/if}
{#if yoloAsk}<ConfirmDialog title="Put this whole run on YOLO?" body="Its agents will act without asking you, and Gaffer will take the decisions when a stage stops: in the session each pipeline has in hand now, and in every stage still to start. Commands run and files change with no approval from you. Each pipeline then merges once every check passes, no review thread is open and there are no conflicts, one already at Ready to merge included. A merge cannot be undone from here. A stage you have set to Ask me keeps asking. You can switch back, or have a merge wait for you, at any time before it merges." confirmLabel="Switch to YOLO" oncancel={() => { yoloAsk = null; yoloAllow = null }} onconfirm={() => { const record = yoloAsk!, allow = yoloAllow; void setYolo(record, true, true, allow) }}/>{/if}

<style>
  .factory-purpose { margin: 4px 0 0; color: var(--muted); font-size: .875rem; }
  /* The rail is the left column on a wide desktop: its saved width, or the 56 px strip while folded. Below that there is no rail. */
  /* --foot is what covers the foot of the screen (a phone's tab bar), without the strip the app keeps for the floating button. */
  .factory-page{--foot:calc(var(--bottom-chrome,0px) - var(--gaffer-reserve,0px))}
  .factory-page{--top:61px;display:grid;grid-template-columns:var(--rail-width,301px) minmax(0,1fr)}.factory-page.rail-collapsed{grid-template-columns:56px minmax(0,1fr)}
  .factory-page>:global(aside.rail){grid-column:1;grid-row:1;min-width:0}.factory-page>.factory{grid-column:2;grid-row:1}
  .factory-page :global(aside.rail .card:not(.chosen):not(.scoped):not(.picked)){border-color:transparent;border-radius:8px;background:transparent}.factory-page :global(aside.rail .card:not(.chosen):not(.scoped):not(.picked):hover){background:var(--line-soft)}
  .factory-page :global(aside.rail .strip){height:calc(100dvh - var(--top));min-height:0;overflow-y:auto;scrollbar-width:thin}.factory-page :global(aside.rail .strip>button){flex-shrink:0}
  @media(max-width:1099px){.factory-page{grid-template-columns:minmax(0,1fr)}.factory-page>.factory{grid-column:1}}
  .factory{--gutter:24px;display:grid;gap:20px;align-content:start;min-width:0;width:100%;max-width:1148px;box-sizing:border-box;margin:0 auto;padding:20px var(--gutter) calc(56px + var(--bottom-chrome,0px));font-size:14px;line-height:1.5}
  .projects{display:flex;align-items:center;flex-wrap:wrap;gap:8px 12px}
  .scope{display:flex;align-items:center;flex-wrap:wrap;gap:10px;color:var(--muted)}.scope strong{color:var(--ink)}.scope .btn{min-height:44px}
  p{margin:0;overflow-wrap:anywhere}h1{font:500 2rem var(--serif);margin:0}h2{font:500 1.35rem var(--serif);margin:0;overflow-wrap:anywhere}
  .hint,.foot,.counts{color:var(--muted)}.warning{color:var(--bad)}
  .top{display:flex;align-items:center;justify-content:space-between;gap:12px 20px;flex-wrap:wrap}.identity{display:flex;align-items:baseline;flex-wrap:wrap;gap:4px 18px;min-width:0;flex:1 1 320px}.counts{font-size:0.9375rem}
  .top-actions{display:flex;gap:8px;flex-wrap:wrap}.top-actions .btn{min-height:44px;text-decoration:none;display:inline-flex;align-items:center}
  /* What an action did, in the flow under the head: it never covers what it is about. */
  .notice{scroll-margin-top:calc(16px + env(safe-area-inset-top,0px));display:flex;align-items:flex-start;justify-content:space-between;gap:12px;padding:10px 14px;border:1px solid var(--line);border-radius:10px;background:var(--card);box-shadow:var(--shadow)}.notice.bad{border-color:var(--bad);color:var(--bad)}.notice p{min-width:0}.notice .inline,.notice .btn{flex:none}@media(pointer:coarse){.notice .btn{min-height:44px}}
  .setup{display:grid;grid-template-columns:auto 1fr;gap:16px;padding:16px;border:1px solid var(--line);border-radius:14px;background:var(--tint)}.setup-body{display:grid;gap:12px;min-width:0}.setup ol{list-style:none;margin:0;padding:0;display:grid;gap:10px}.setup li{display:grid;grid-template-columns:auto 1fr;gap:10px;align-items:start}.setup li p{color:var(--muted)}.tick{display:inline-grid;place-items:center;width:24px;height:24px;border-radius:50%;border:1px solid var(--line-strong);font-size:0.875rem;font-variant-numeric:tabular-nums}.setup li.done .tick{background:var(--accent);border-color:var(--accent);color:var(--accent-ink)}.setup a{color:var(--accent-text);font-weight:600}
  .empty{padding:28px 20px;border:1px dashed var(--line-strong);border-radius:14px;display:grid;gap:8px;text-align:center;justify-items:center}.empty p{color:var(--muted);max-width:56ch}
  /* The list, and beside it on a wide screen the chosen pipeline. Each scrolls by itself within the window, so the
     detail and its bar of actions stay in view while the list is read. */
  .board{display:grid;gap:20px;min-width:0}
  .list{display:grid;grid-template-columns:minmax(0,1fr);gap:20px;align-content:start;min-width:0}
  .none{padding:4px 4px 8px;color:var(--muted)}
  .clear{display:flex;justify-content:flex-end;margin:0}@media(pointer:coarse){.clear .btn{min-height:44px}}
  .floor{display:grid;gap:10px;min-width:0}
  /* In the list beside the detail the floor's filters wrap rather than scroll out of sight. */
  .split .floor :global(.filters){flex-wrap:wrap;overflow-x:visible}.foot{font-size:0.875rem}
  .factory.split{max-width:1440px;height:calc(100dvh - var(--top));display:flex;flex-direction:column;gap:16px;padding-bottom:20px}
  .split .board{flex:1 1 auto;min-height:420px;gap:16px;grid-template-columns:clamp(280px,32%,380px) minmax(0,1fr)}
  .split .list{min-height:0;overflow-y:auto;scrollbar-width:thin;padding:2px 10px 24px 2px;margin-left:-2px}
  .split .pane{min-height:0;overflow-y:auto;scrollbar-width:thin;box-sizing:border-box;padding:20px 24px 0;border:1px solid var(--line);border-radius:14px;background:var(--card);--detail-inset:24px}
  .pane.resting{display:grid;place-items:center;padding:24px;color:var(--muted);text-align:center}
  /* On a narrow screen the detail is the page, and its bar rests on whatever covers the foot of the screen: the phone's
     tab bar, else nothing. The floating button is not given a strip: it keeps off the bar's buttons by itself. */
  .factory.reading{padding-bottom:0;min-height:calc(100dvh - var(--top) - var(--foot));box-sizing:border-box;display:flex;flex-direction:column}
  .reading .board{flex:1 1 auto;display:flex;flex-direction:column}
  .reading .pane{flex:1 1 auto;display:flex;flex-direction:column;--detail-inset:var(--gutter);--detail-bottom:var(--foot)}
  /* A phone's body keeps the tab bar and that strip at its foot; this page keeps only the tab bar there. */
  @media (max-width:650px),(max-height:500px) and (pointer:coarse) and (orientation:landscape){
    :global(html[data-bottom-tabs]) .factory.reading{margin-bottom:calc(-1 * var(--gaffer-reserve,0px))}
  }
  .inline{border:0;background:none;padding:0 2px;font:inherit;font-weight:600;color:var(--accent-text);cursor:pointer;min-height:24px;text-decoration:underline}.inline:focus-visible{outline:2px solid var(--focus);outline-offset:2px}@media(pointer:coarse){.inline{min-height:44px}}
  a:focus-visible,button:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
  @media(max-width:640px){.factory{--gutter:16px}.setup{grid-template-columns:1fr}.top-actions{width:100%}.top-actions .btn{flex:1 1 auto;justify-content:center}}
</style>

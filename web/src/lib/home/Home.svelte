<script lang="ts">
  import AgentControl from '../AgentControl.svelte'
  import Sentence from '../Sentence.svelte'
  import { formatWhen } from '../time'
  import FleetPlanMeters from '../FleetPlanMeters.svelte'
  import { onDestroy, onMount, tick } from 'svelte'
  import { signalAttentionChanged } from '../attentionSignal'
  import { agentOnline } from '../machines'
  import { ApiError, getProfile, loadMachineState, listGafferGoals, readGafferFactory, loadNewSkills, UnauthorizedError, type NewSkill, type SyncState, type GafferGoalOverviewView } from '../api'
  import { FACTORY_SESSION_END_DEFAULT, factoryMembers, factorySessionEndModeOf, offFinishedFactory, type FactoryMember, type FactorySessionEndMode } from '../gafferOutcome'
  import { gafferChatEntry, GAFFER_GOALS_CHANGED } from '../gafferContext'
  import { folderProjectList, listProjectGroups, machineHealth, markSessionSeen, readiness, terminalFleet, folderProjectForLegacy, sessionHref, terminalInventory, TerminalError,
    refusalSentence, type FolderProject, type MachineHealth, type ProjectGroup, type ProjectWork, listProjectWork, type SessionStart, type StartAsk, newStartId, postStart, startHref, type TerminalMachine, type TerminalSession } from '../terminal/api'
  import { titleFor } from '../agentLaunch'
  import { terminalAsk, terminalFailure } from '../terminal/starts'
  import { hasPending } from '../attention'
  import { sessionMachines, vmChoice, yoloRule, type RunsSource } from '../vmHost'
  import TerminalRuns from '../TerminalRuns.svelte'
  import { announceWaiting, fleetCards, handedProjects, reporting, inFlight, projectRunning, projectWorktrees, sessionOwners, type FleetCard, type GroupBy, type HomeSession } from '../home'
  import { clampRailWidth, RAIL_DEFAULT, readWidth } from '../shell/workspaceLayout'
  import type { LaunchDefaults } from '../launchBar'
  import StartAgentDialog from '../StartAgentDialog.svelte'
  import { takeForm } from '../startBack.svelte'
  import type { StartAgain } from '../terminal/actOnStart.svelte'
  import LaunchPage from '../LaunchPage.svelte'
  import FleetStrip from './FleetStrip.svelte'
  import InFlight from './InFlight.svelte'
  import SessionBoard from './SessionBoard.svelte'
  import SessionWaitingItem from './SessionWaitingItem.svelte'
  import ListSection from '../factory/ListSection.svelte'
  import WaitingItem from '../factory/WaitingItem.svelte'
  import StagePipeline from '../factory/StagePipeline.svelte'
  import StageGlance from '../factory/StageGlance.svelte'
  import Glance from './Glance.svelte'
  import ProjectPicker from '../factory/ProjectPicker.svelte'
  import PipelineChoices, { usable } from '../factory/PipelineChoices.svelte'
  import { askMeInstead, askMeNote, inSection, stageCaption, type FactoryItem } from '../factory/factoryList'
  import { readSections, writeSections } from '../factory/sectionMemory'
  import { urgentDeadline, waitingSummary, workingSummary, type WaitingEntry } from './homeWaiting'
  import { whatWaits } from './whatWaits'
  import WorkWaitingItem from './WorkWaitingItem.svelte'
  import { offDesks, type DeskRef } from './deskSessions'
  import { listDesks } from '../desks/api'
  import { keepFocusIn } from '../shell/keepFocus'
  import MarkAllSeen from '../shell/MarkAllSeen.svelte'
  import { deliveryHref, short } from '../gafferOutcome'
  import type { GafferOutcome as Outcome, GafferOutcomeSession } from '../api'
  import KeptNotes from './KeptNotes.svelte'
  import ProjectRailHost from './ProjectRailHost.svelte'
  import NewSessionChoice, { type NewSessionKind } from '../terminal/NewSessionChoice.svelte'
  import LaunchDialog from './LaunchDialog.svelte'
  import StartWorkbench from './StartWorkbench.svelte'
  import FirstRun from './FirstRun.svelte'
  import HomeCustomise from './HomeCustomise.svelte'
  import { readLayout, standardLayout, writeLayout, type HomeLayout, type PanelId } from './homeLayout'
  import { t } from '../copy'
  import RouteSkeleton from '../RouteSkeleton.svelte'
  import PageLoadError from '../PageLoadError.svelte'
  import { homeFirstRead } from './homeFirstRead'

  // Writers get the persistent session board and project rail. New agents start from the standard Start an agent modal;
  // the launch bar opens in a modal for Select and an address that hands over projects.
  // SessionBoard owns backlog reads; these loaders supply sessions and the fleet.
  // Both refresh every 15 seconds and retain the last successful read on failure.
  let { userId, name = '', writer, canAdd, accounts, moved = false, legacyProject = '', timeZone = '', dateFormat = 'locale', onsignedout, onattention, onstartoutcome, onoutcomes }: {
    userId: number
    /** The person's time zone and date format, for the dates in a pipeline's Goal and limits dialog. */
    timeZone?: string
    dateFormat?: string
    /** The person's name, for the greeting. */
    name?: string
    /** A writer in accounts mode: the full Home. Otherwise the read-only Home. */
    writer: boolean
    /** Whether this sign-in can add a machine. */
    canAdd: boolean
    accounts: boolean
    /** The page was opened at a retired /projects address: say once, for this page load, where projects live now. */
    moved?: boolean
    /** The saved Project id an old /projects/<id> address named: its folder project is looked up and chosen. */
    legacyProject?: string
    onstartoutcome: (project?: string, objective?: string) => void
    onsignedout: (e: unknown) => void
    /** What waits for the person (Factory items, sessions and Gaffer's goals), for the bell and the document title. */
    onattention?: (entries: WaitingEntry[], onseen: (...sessionIds: string[]) => Promise<void>, onanswered: () => Promise<void>) => void
    /** The Factory pipelines just read, so the app can notice one that finished. */
    onoutcomes?: (outcomes: Outcome[]) => void
  } = $props()

  const POLL_MS = 15_000
  // The Machines page opens Add a machine (or the connect steps) when it arrives with this fragment.
  const machinesAt = (fragment: string) => `/machines#${fragment}`

  let health = $state<MachineHealth[] | undefined>()
  let sessions = $state<HomeSession[] | undefined>()
  let starts = $state.raw<SessionStart[]>([])
  let sync = $state<SyncState | undefined>()
  let projects = $state<FolderProject[] | undefined>()
  // The rail's groups, in their saved order; a project names its group by id.
  let groups = $state<ProjectGroup[] | undefined>()
  // The project or group the board is narrowed to (null: everything).
  let scope = $state<{ kind: 'project' | 'group'; id: string } | null>(null)
  // The project list starts open; a fold is kept in this browser.
  let railCollapsed = $state((() => {
    try { return localStorage.getItem('reet.rail.collapsed') === '1' } catch { return false }
  })())
  // The rail's width on a wide desktop, also remembered in this browser.
  const savedRailWidth = (() => {
    try { return readWidth(localStorage.getItem('reet.rail.width'), RAIL_DEFAULT, width => clampRailWidth(width, innerWidth)) }
    catch { return RAIL_DEFAULT }
  })()
  let railWidth = $state(savedRailWidth)
  const setRailWidth = (width: number) => { railWidth = clampRailWidth(width, innerWidth) }
  const commitRailWidth = (width: number) => {
    railWidth = clampRailWidth(width, innerWidth)
    try { localStorage.setItem('reet.rail.width', String(railWidth)) } catch { /* The rail keeps its width for this page. */ }
  }
  // The terminal machines (with readiness and launch capabilities), read with the rest for Start an agent and every start.
  let terminals = $state<TerminalMachine[] | undefined>()
  // A session may be on a VM, which is never one of the machines to start on. `known` is where a session's machine is
  // looked up, and `named` is the health report's names with the VMs' beside them.
  let vmList = $state<TerminalMachine[]>([])
  const known = $derived(sessionMachines(terminals ?? [], vmList, sessions ?? []))
  const named = $derived([...(health ?? []).map(m => ({ agentId: m.agentId, host: m.host, state: m.state })), ...sessionMachines([], vmList, sessions ?? []).map(m => ({ agentId: m.agentId, host: m.host }))])
  // The launch bar starts on a project's machine, which may be a VM: the VMs that projects are on stand beside the machines.
  const launchMachines = $derived(terminals && sessionMachines(terminals, vmList, (projects ?? []).map(p => ({ agentId: p.host }))))
  // A project that arrives on a machine Home does not know (a repository just cloned into a new VM): the fleet names it.
  function readNewVM(host: string): Promise<void> | undefined {
    if (!terminals || terminals.some(m => m.agentId === host) || vmList.some(m => m.agentId === host)) return
    return readFleet()
  }
  async function readFleet() {
    try { const fleet = await terminalFleet(bounded()); if (!life.signal.aborted) { terminals = fleet.machines; vmList = fleet.vms } } catch { /* Home's next read brings it. */ }
  }
  let savedWaiting = $state(0)
  // The project an address chose (/?project=<id>): its card is marked and the board is narrowed to it.
  let chosen = $state(new URLSearchParams(location.search).get('project') ?? '')
  // The account's launch defaults (base branch, worktrees by default), read once; start dialogs wait for the answer or its failure.
  let profile = $state<LaunchDefaults>({}), profileRead = $state(false)
  // The account's choice for a session that ends: remove it from history too. Read with the launch defaults.
  let removeDefault = $state(false)
  // The account's choice for a Factory outcome when the session working in it is stopped.
  let factorySessionEndDefault = $state<FactorySessionEndMode>(FACTORY_SESSION_END_DEFAULT)
  // The launch bar's modal, for Select and an address that hands Home projects.
  let launchOpen = $state(false)
  // The standard Start an agent dialog, opened from the rail's + or a machine's New session.
  let agentStart = $state<{ opener: HTMLElement | null; project?: FolderProject; agentId?: string; prompt?: string; again?: StartAgain } | null>(null)
  // Back from Factory opens the form as it was left.
  $effect(() => {
    const form = terminals && projects ? takeForm() : undefined
    if (form) agentStart = { opener: form.opener, again: form.again }
  })
  let board = $state<SessionBoard>(), planningButton = $state<HTMLButtonElement>()
  let backlogCount = $state<number | undefined>()
  let now = $state(Date.now())
  let sessionsFailed = $state(false), projectsFailed = $state(false), groupsFailed = $state(false)
  let problem = $state('')
  // Home's first read decides the whole page: the skeleton or an error until it settles, then content. Later polls
  // keep whatever is on screen.
  let firstReadSettled = $state(false), firstReadFailed = $state(false)
  // The last read of the Factory or of Gaffer's goals failed: the list may lack what waits there, and says so.
  let factoryFailed = $state(false)
  let followups = $state<GafferGoalOverviewView | undefined>()
  // Which sessions are part of a Factory pipeline, from the same read as the pipelines below.
  let factory = $state<Map<string, FactoryMember>>(new Map())
  // The Factory's pipelines that are not archived: the ones waiting for the person join Home's list, the working ones
  // have a section of their own.
  let factoryRecords = $state<Outcome[]>([])
  // Whether Settings allows YOLO, as read with the outcomes; undefined when not known.
  let yoloAllowed = $state<boolean | undefined>()
  // The skills New on a machine: one Waiting for you entry opens their review on the Skills page.
  let newSkills = $state<NewSkill[]>([])
  // What reet microVMs brought back beside a folder: one Waiting for you entry each, merged, kept or discarded there.
  let projectWork = $state<ProjectWork[]>([])
  // The desks, read with the rest for their names and counts: a session on a desk is left out of Continue working, the
  // board and the head's count of open sessions, and never waits for you there (whatWaits). The listing itself marks a
  // desk session, so a failed read cannot let one back in; it keeps the desks last read, called last known.
  let desks = $state<DeskRef[] | undefined>(), desksFailed = $state(false)
  // The desk last opened in this browser, as the Desks page keeps it: the one signal of where the person was working.
  // svelte-ignore state_referenced_locally
  const lastDesk = (() => { try { return localStorage.getItem(`reet.desks.last.${userId}`) ?? '' } catch { return '' } })()
  // When everything was last read without a failure, for the line that says the page is showing older data.
  let readOnce = false, lastRead = 0
  const life = new AbortController()
  const bounded = () => AbortSignal.any([life.signal, AbortSignal.timeout(POLL_MS)])

  const emptySync: SyncState = { environments: [], agents: [], jobs: [] }
  const cards = $derived(fleetCards(health ?? [], sessions ?? [], sync ?? emptySync, now, terminals ?? []))
  const owners = $derived(sessionOwners(sessions ?? [], projects ?? []))
  const worktrees = $derived(projectWorktrees(sessions ?? []))
  const machineReporting = $derived(new Map(cards.map(c => [c.agentId, reporting(c)])))
  // What waits for the person, by the one rule every page uses (whatWaits): Factory items, sessions and Gaffer's goals
  // together, oldest first. The bell and the title count all of it; the page shows what is in the chosen project or group.
  const waits = $derived(whatWaits(sessions ?? [], now, owners, named, factoryRecords, followups?.goals, desks, newSkills, projectWork, starts))
  // Home's session lists leave desk sessions out, and the stages the Factory has finished with: their pipeline is the item
  // that says what became of them. A desk session leaves the lists even while its Factory pipeline is working; the
  // pipeline itself still shows as a Factory item.
  const listed = $derived(sessions && offFinishedFactory(offDesks(sessions, desks), factory))
  // The Projects panel counts what Home lists: a session on a desk is left out, as it is from the lists (`listed`).
  const running = $derived(projectRunning(listed ?? []))
  const needs = $derived(waits.cards)
  const items = $derived(waits.items)
  const allWaiting = $derived(waits.entries)
  const byConversation = $derived(new Map((followups?.goals ?? []).map(row => [row.goal.conversationId, row])))
  const pairs = $derived(new Map<string, { record: Outcome; piece: GafferOutcomeSession }>(factoryRecords.flatMap(record => record.sessions.map(piece => [`${record.id}.${piece.key}`, { record, piece }] as const))))
  const sessionProject = $derived(new Map([...(sessions ?? []).map(s => [s.id, s.projectId ?? ''] as const), ...starts.map(s => [`start:${s.requestId}`, s.projectId ?? s.askedProjectId ?? ''] as const)]))
  const projectOf = (entry: WaitingEntry) => entry.source === 'factory' ? entry.item.projectId : entry.source === 'skills' ? '' : entry.source === 'work' ? entry.work.projectId : sessionProject.get(entry.source === 'session' ? entry.card.sessionId : entry.goal.sessionId) ?? ''
  const inScope = (projectId: string) => scopedIds === undefined || scopedIds.includes(projectId)
  // New skills belong to no project: their entry shows whatever the page is narrowed to.
  // A deadline crossing the ten-minute mark must not swap the buttons under a pointer.
  let heldOrder = $state<Map<string, number>>()
  const waiting = $derived.by(() => {
    const entries = allWaiting.filter(entry => entry.source === 'skills' || inScope(projectOf(entry)))
    const order = heldOrder
    return order ? entries.sort((a, b) => (order.get(a.id) ?? order.size) - (order.get(b.id) ?? order.size)) : entries
  })
  function holdOrder(event: PointerEvent) {
    if (event.pointerType === 'mouse') heldOrder = new Map(waiting.map((entry, index) => [entry.id, index]))
  }
  const working = $derived(inSection(items, 'working').filter(item => inScope(item.projectId)))
  // Preview imminent deadlines up to the usual page size.
  const WAITING_PAGE = 10
  let waitingLimit = $state(0)
  // A new project or group starts with its own preview.
  const scopeKey = $derived(scope ? `${scope.kind}:${scope.id}` : '')
  $effect(() => { void scopeKey; heldOrder = undefined; waitingLimit = 0 })
  // What waits and works in each project, whatever the page is narrowed to, for the Projects button of a narrow screen.
  const projectCounts = $derived.by(() => {
    const counts = new Map<string, { waiting: number; working: number }>()
    const count = (id: string) => { const found = counts.get(id) ?? { waiting: 0, working: 0 }; counts.set(id, found); return found }
    for (const entry of allWaiting) if (entry.source !== 'skills') count(projectOf(entry)).waiting++
    for (const item of inSection(items, 'working')) count(item.projectId).working++
    return counts
  })
  const LIVE_STATES = new Set(['creating', 'running', 'end_requested'])
  const openSessions = $derived((listed ?? []).filter(s => LIVE_STATES.has(s.state) && inScope(s.projectId ?? '')).length)
  // The desks with shells running on them, by the sessions read; and the desk to resume, while it is still one.
  const sessionState = $derived(new Map((sessions ?? []).map(s => [s.id, s.state])))
  const liveDesks = $derived((desks ?? []).filter(d => !d.template)
    .map(d => ({ id: d.id, name: d.name, live: d.sessions.filter(id => LIVE_STATES.has(sessionState.get(id) ?? '')).length }))
    .filter(d => d.live > 0))
  const deskShells = $derived(liveDesks.reduce((n, d) => n + d.live, 0))
  const resumeDesk = $derived(desks?.find(d => !d.template && d.id === lastDesk))
  const anyDesk = $derived(!!desks?.some(d => !d.template))
  const openLabel = $derived(openSessions ? `${openSessions} ${openSessions === 1 ? 'session' : 'sessions'} open` : '')
  const countsLine = $derived([
    sessionsFailed || (factoryFailed && !waiting.length) ? 'Waiting count incomplete' : waiting.length ? `${waiting.length} waiting for you` : '',
    working.length ? `${working.length} ${working.length === 1 ? 'pipeline' : 'pipelines'} working` : '',
    openLabel,
    deskShells ? `${deskShells} ${deskShells === 1 ? 'shell' : 'shells'} on Desks${desksFailed ? ' (last known)' : ''}` : '',
  ].filter(Boolean))
  let flight = $state<InFlight>()
  async function revealWorkspace() {
    showWorkspace = true
    await tick()
    planningButton?.parentElement?.querySelector<HTMLButtonElement>('[aria-pressed=true]')?.focus()
  }
  function resumeWork() {
    if (homeView === 'board') void board?.resume()
    else void flight?.resume()
  }
  const greeting = $derived([t('microcopy.greeting'), name.trim().split(/\s+/)[0]].filter(Boolean).join(', '))
  const connected = $derived(cards.filter(reporting))
  // The first connected machine, as the terminal list reports it: the one the first-session guide is about.
  let guideShowing = $state(false), guideBack = $state(false)
  let firstRun = $state<FirstRun | undefined>()
  const firstMachine = $derived(terminals?.find(t => connected.some(card => card.agentId === t.agentId)))
  const firstRead = $derived(homeFirstRead({ settled: firstReadSettled, failed: firstReadFailed, writer, hasSessions: sessions !== undefined, hasHealth: health !== undefined || sync !== undefined }))

  // Which sections are open, remembered in this browser for this person. The first time, all of them are.
  const SECTIONS_FIRST = { waiting: true, machines: true, working: true, desks: true }
  const storage = () => { try { return localStorage } catch { return undefined } }
  const sectionsKey = $derived(`reet.home.sections.${userId}`)
  let opened = $state<Record<string, boolean>>({ ...SECTIONS_FIRST }), openedFor = ''
  $effect.pre(() => { if (openedFor !== sectionsKey) { openedFor = sectionsKey; opened = readSections(storage(), sectionsKey, SECTIONS_FIRST) } })
  function toggleSection(name: string) {
    opened = { ...opened, [name]: !opened[name] }
    writeSections(storage(), sectionsKey, opened)
  }
  // With nothing waiting the section stays open to say so, whatever was remembered. Closing it then holds for this visit.
  let waitingShut = $state(false)
  const waitingOpen = $derived(!!opened.waiting || (!waiting.length && !waitingShut))
  function toggleWaiting() {
    heldOrder = undefined
    if (waitingOpen) { waitingShut = true; if (opened.waiting) toggleSection('waiting') }
    else { waitingShut = false; toggleSection('waiting') }
  }

  // How the person has arranged the side panels, kept in this browser for each account (HomeCustomise). A panel they show
  // is still left out while it has nothing in it.
  const layoutKey = $derived(`reet.home.layout.${userId}`)
  let layout = $state<HomeLayout>(standardLayout()), layoutFor = ''
  $effect.pre(() => { if (layoutFor !== layoutKey) { layoutFor = layoutKey; layout = readLayout(storage(), layoutKey) } })
  function setLayout(next: HomeLayout) { layout = next; writeLayout(storage(), layoutKey, next) }
  let planCount = $state(0)
  const panels = $derived(layout.order.filter(id => !layout.hidden.includes(id)))
  const filled = $derived<Record<PanelId, boolean>>({ machines: true, working: working.length > 0, plans: planCount > 0, desks: liveDesks.length > 0 || (desksFailed && desks === undefined) })
  const anyPanel = $derived(panels.some(id => filled[id]))
  // A pipeline's choices are carried out as on the Factory page, with the same dialogs; Details opens it there.
  let choices = $state<PipelineChoices>(), busy = $state(false)
  const latest = (record: Outcome) => factoryRecords.find(item => item.id === record.id) ?? record
  const pipelineHref = (item: FactoryItem) => `/factory?pipeline=${encodeURIComponent(item.id)}`

  // A working pipeline's row shows its glance beside it on hover or focus; the card is a child of the row so Tab
  // reaches its controls, and a short delay bridges the gap between the two.
  let workingGlance = $state<{ id: string; anchor: HTMLElement } | null>(null)
  let glanceClosing: ReturnType<typeof setTimeout> | undefined
  const keepGlance = () => { clearTimeout(glanceClosing) }
  function showGlance(el: HTMLElement, id: string, hover = false) {
    if (hover && !matchMedia('(hover: hover)').matches) return
    keepGlance(); workingGlance = { id, anchor: el.closest('li') ?? el }
  }
  function hideGlance(el?: HTMLElement) {
    keepGlance()
    glanceClosing = setTimeout(() => { if (!el || !el.contains(document.activeElement)) workingGlance = null }, 150)
  }
  onDestroy(keepGlance)
  // A stage's mode or effort changed: the answer is the pipeline as it now is, so every later change uses its revision.
  function outcomeChanged(next: Outcome) {
    factoryRecords = factoryRecords.map(record => record.id === next.id ? next : record)
    void load(true)
  }

  // The entry of Waiting for you that last held the focus. When an answer, Mark seen or a choice takes it away, the focus
  // goes to the entry now in its place, else the one before, else the section's head (keepFocusIn), never to the body.
  let waitingList = $state<HTMLUListElement>(), focusedAt = -1
  // Focus anywhere else (the bell, a dialog) forgets it: what is done there keeps the focus there.
  const noteFocus = (event: FocusEvent) => {
    const item = event.target instanceof Element && waitingList?.contains(event.target) ? event.target.closest('.waiting-list > li') : null
    focusedAt = item?.parentElement ? [...item.parentElement.children].indexOf(item) : -1
  }
  async function keepWaitingFocus() {
    await tick()
    if (focusedAt >= 0) keepFocusIn(waitingList, focusedAt, document.querySelector<HTMLElement>('section[aria-label="Waiting for you"] button[aria-expanded]'))
  }

  async function markSeen(...sessionIds: string[]) {
    const seen = new Set(sessionIds)
    sessions = (sessions ?? []).map(s => seen.has(s.id) ? { ...s, changedSinceSeen: false, attention: s.attention === 'waiting' && !hasPending(s) ? 'working' : s.attention } : s)
    // The entry leaves at once; the focus does not fall to the body meanwhile.
    void keepWaitingFocus()
    try {
      await Promise.all(sessionIds.map(id => markSessionSeen(id, bounded())))
      signalAttentionChanged()
      await load(true)
      await keepWaitingFocus()
    } catch (e) {
      if (refused(e, true)) { life.abort(); onsignedout(new UnauthorizedError()); return }
      if (life.signal.aborted) return
      // The entry comes back with the reason, rather than reappearing at the next poll unexplained.
      notice = { text: refusalSentence(e), bad: true }
      await load(true)
    }
  }

  const answered = async () => { await load(true); await keepWaitingFocus() }
  // Mark all seen sits above the list, so the focus it held is not in it: the entries it leaves take it from the first one.
  const markAllSeen = (...sessionIds: string[]) => { focusedAt = 0; return markSeen(...sessionIds) }

  $effect(() => { onattention?.(allWaiting, markSeen, answered) })

  // Polite live region for transitions into Waiting for you, throttled to at most once per session per minute.
  let waitingNotice = $state('')
  let previousWaiting: Set<string> | null = null
  const lastWaitingAnnounced = new Map<string, number>()
  $effect(() => {
    if (sessions === undefined) return
    const currentWaiting = new Set(needs.filter(c => c.kind === 'waiting').map(c => c.sessionId))
    if (previousWaiting !== null) {
      const text = announceWaiting(needs, previousWaiting, lastWaitingAnnounced, Date.now())
      if (text) waitingNotice = text
    }
    previousWaiting = currentWaiting
  })

  // Only a refusal of the credential this sign-in uses means it is signed out: the token rides the sync read, the cookie (an
  // accounts-mode sign-in) every read. The health read is cookie-only, so a single-token or open instance never makes it.
  const refused = (e: unknown, cookie: boolean) => e instanceof UnauthorizedError || (cookie && accounts && e instanceof TerminalError && e.status === 401)
  // Machines from the health report when this sign-in can read it; otherwise (a single token, an open instance, or an account
  // the health read refuses with 403) from the sync agents, connected when the agent polled in the last five minutes, as Sync counts it.
  // svelte-ignore state_referenced_locally
  let healthReadable = accounts
  const fromAgents = (s: SyncState, at: number): MachineHealth[] =>
    (s.agents ?? []).map(a => ({ agentId: a.id, host: a.host, state: agentOnline(a, at) ? 'connected' : 'never_connected' }))

  // Each load has a generation. A poll is skipped while another load runs; an explicit refresh (after a start or a save)
  // supersedes it, and an answer from an older load is dropped so it never overwrites a newer list.
  let loading = false, generation = 0
  async function load(explicit = false) {
    if (life.signal.aborted || (loading && !explicit)) return
    const mine = ++generation
    const stale = () => life.signal.aborted || mine !== generation
    loading = true
    const signOut = () => { life.abort(); onsignedout(new UnauthorizedError()) }
    try {
      const [h, y, s, p, g, t, f, o, d, n, w] = await Promise.allSettled([
        healthReadable ? machineHealth(bounded()) : Promise.resolve(undefined),
        loadMachineState(bounded()),
        writer ? terminalInventory(bounded()) : Promise.resolve(undefined),
        writer ? folderProjectList(bounded()) : Promise.resolve(undefined),
        writer ? listProjectGroups(bounded()) : Promise.resolve(undefined),
        // The launch bar's machines: readiness and launch capabilities change while Home stays open, so they are read with the rest.
        writer ? terminalFleet(bounded()) : Promise.resolve(undefined),
        writer && accounts ? listGafferGoals(bounded()) : Promise.resolve(undefined),
        // The Factory's pipelines, read with the sessions so a pipeline's session is never shown twice while one is late.
        // A failed read keeps the last pipelines and says so; 403 and 404 are an account without Gaffer, and stay quiet.
        writer && accounts ? readGafferFactory(bounded()) : Promise.resolve(undefined),
        writer ? listDesks(bounded()) : Promise.resolve(undefined),
        // Never a problem line: a failed read keeps the new skills as last read.
        writer ? loadNewSkills(bounded()) : Promise.resolve(undefined),
        // Never a problem line: an older controller has no such read, and the work last read stays.
        writer ? listProjectWork(bounded()) : Promise.resolve(undefined),
      ])
      if (stale()) return
      if ([h, y, s, p, g, t, f, o].some(r => r.status === 'rejected' && refused(r.reason, r !== y))) return signOut()
      const at = Date.now()
      let failed = false
      factoryFailed = false
      // An account without Gaffer is refused (403) or has no such read (404): nothing went wrong.
      const missed = (r: PromiseSettledResult<unknown>) => r.status === 'rejected' && !(r.reason instanceof ApiError && (r.reason.status === 403 || r.reason.status === 404))
      if (y.status === 'fulfilled') sync = y.value; else failed = true
      if (h.status === 'rejected' && h.reason instanceof TerminalError && h.reason.status === 403 && health === undefined) healthReadable = false
      if (h.status === 'fulfilled' && h.value) health = h.value.machines ?? []
      else if (!healthReadable) { if (y.status === 'fulfilled') health = fromAgents(y.value, at) }
      // A health read that failed for a passing reason keeps the cards as last read.
      else failed = true
      if (writer) {
        if (accounts) {
          if (f.status === 'fulfilled' && f.value) followups = f.value
          // Every outcome names its sessions, archived ones too, so a stage the Factory has finished with leaves the lists
          // even after its pipeline is put away. Only the unarchived ones draw on Home.
          if (o.status === 'fulfilled' && o.value) { const { outcomes } = o.value; factory = factoryMembers(outcomes); factoryRecords = outcomes.filter(record => !record.archivedAt); yoloAllowed = o.value.yoloAllowed; onoutcomes?.(outcomes) }
          factoryFailed = missed(f) || missed(o)
        }
        if (s.status === 'fulfilled' && s.value) { sessions = s.value.sessions; starts = s.value.starts; sessionsFailed = false } else { failed = true; sessionsFailed = sessions === undefined }
        if (p.status === 'fulfilled' && p.value) { projects = p.value.projects; savedWaiting = p.value.savedWaiting ?? 0; projectsFailed = false } else { failed = true; projectsFailed = projects === undefined }
        if (g.status === 'fulfilled' && g.value) { groups = g.value; groupsFailed = false } else { failed = true; groupsFailed = groups === undefined }
        if (t.status === 'fulfilled' && t.value) { terminals = t.value.machines; vmList = t.value.vms } else failed = true
        // Never a problem line nor a sign-out: without the desks Home shows every session, as it did before desks.
        if (d.status === 'fulfilled' && d.value) { desks = d.value; desksFailed = false } else if (writer) desksFailed = true
        if (n.status === 'fulfilled' && n.value) newSkills = n.value
        if (w.status === 'fulfilled' && w.value) projectWork = w.value
      }
      now = at
      if (!failed) lastRead = at
      problem = failed ? (readOnce ? `Couldn't refresh just now. Showing what was read ${formatWhen(lastRead, timeZone, dateFormat) || 'earlier'}.` : "Couldn't read everything just now. Home tries again every 15 seconds.")
        : factoryFailed ? (readOnce ? 'The Factory could not be read; showing what was last read.' : 'The Factory could not be read. Home tries again every 15 seconds.') : ''
      if (!readOnce) { firstReadFailed = failed; firstReadSettled = true }
      readOnce = true
    } finally {
      if (mine === generation) loading = false
    }
  }

  // Tablet and phone widths leave the rail to the Sessions screen (the phone rail, PR H): Home keeps machines, Needs you,
  // the board and the start modal there.
  const NARROW = '(max-width: 1099px)'
  let narrow = $state(typeof matchMedia === 'function' && matchMedia(NARROW).matches)
  // Below 600 px a waiting card's stages are circles with a caption; from 600 px each stage is named.
  const PHONE = '(max-width: 599px)'
  let phone = $state(typeof matchMedia === 'function' && matchMedia(PHONE).matches)

  const previewSize = $derived(waiting.length <= 3 ? waiting.length : Math.max(phone ? 1 : 2,
    Math.min(WAITING_PAGE, waiting.filter(entry => urgentDeadline(entry, now) !== undefined).length)))
  const shownCount = $derived(Math.min(waiting.length, Math.max(waitingLimit, previewSize)))
  async function showWaiting(amount: number) {
    const previous = shownCount
    waitingLimit = amount
    await tick()
    if (shownCount > previous) waitingList?.children[previous]?.querySelector<HTMLElement>('a[href], button:not([disabled])')?.focus()
    else document.querySelector<HTMLButtonElement>('section[aria-label="Waiting for you"] button[aria-expanded]')?.focus()
  }

  let homeView = $state<'board' | 'continue'>('board')
  let homeViewChosen = $state(false)
  let continueGroup = $state<GroupBy>('project')
  function chooseHomeView(view: 'board' | 'continue') {
    homeViewChosen = true
    homeView = view
    try { localStorage.setItem(`reet.home.view.${userId}`, view) } catch { /* The view still works for this visit. */ }
  }
  // The panels sit beside the work where both have room, and under it where they do not. The room is the column's own, as
  // the project rail can be dragged or folded; the board's three stages need more of it than the list does.
  let columnWidth = $state(0)
  const continueSessions = $derived((listed ?? []).filter(s => scopedIds === undefined || scopedIds.includes(s.projectId ?? '')))
  const continueGroups = $derived(inFlight(continueSessions, owners, named, continueGroup, now))
  const continueOffline = $derived((health ?? []).filter(m => m.state !== 'connected' && continueSessions.some(s => s.agentId === m.agentId)).map(m => ({agentId: m.agentId, host: m.host})))
  const projectColours = $derived(new Map((projects ?? []).map(p => [p.id, p.colour])))
  const showWorkbench = $derived(sessions !== undefined && !sessionsFailed && !scope && continueGroups.length === 0)
  const workbenchVisible = $derived(homeView === 'continue' && showWorkbench)
  let showWorkspace = $state(false)
  // Clearing the last request must not send an existing user back into setup.
  $effect(() => {
    if (allWaiting.length || followups?.goals.length || anyDesk || working.length || cards.length || sessions?.length || projects?.length || backlogCount) showWorkspace = true
  })
  const onboarding = $derived(!showWorkspace && !homeViewChosen && workbenchVisible && canAdd && !problem &&
    health !== undefined && !cards.length && !terminals?.length && !sessions?.length && !projects?.length &&
    !allWaiting.length && !working.length && !anyDesk && !planCount && !savedWaiting && backlogCount === 0)
  const beside = $derived(!onboarding && anyPanel && !narrow && columnWidth >= (homeView === 'board' ? 1088 : 948))
  // A genuinely empty account starts with useful choices. Existing work, explicit view preferences and project handoffs
  // keep their view; a failed backlog read is not mistaken for an empty one. This automatic choice is never persisted.
  $effect(() => {
    if (!homeViewChosen && showWorkbench && backlogCount === 0 && !chosen && !handed) homeView = 'continue'
  })
  function startFromWorkbench(kind: NewSessionKind, opener: HTMLElement) {
    notice = null
    if (kind === 'factory') { onstartoutcome(); return }
    if (kind === 'agent') { startNewSession(opener); return }
    projectStart = { opener }
    chooseProjectStart('terminal')
  }
  async function planFromWorkbench(carried?: { prompt: string; projectId: string }) {
    chooseHomeView('board')
    await tick()
    // The board tab remains mounted after the launcher goes, so closing the composer has a visible focus destination.
    if (planningButton) board?.planSession(planningButton, carried)
  }
  // Start an agent's Save for later and Deliver it as a reviewed change: the words and project go on, nothing is started.
  function handOn(to: 'later' | 'factory', prompt: string, projectId: string) {
    if (to === 'factory') { onstartoutcome(projectId, prompt); return }
    void planFromWorkbench({ prompt, projectId })
  }

  // A work order pasted as a prompt, where the account has Factory.
  const reviewOrder = $derived(accounts ? (prompt: string, projectId: string) => onstartoutcome(projectId, prompt) : undefined)

  let notice = $state<{ text: string; href?: string; bad?: boolean } | null>(null)
  // The board's scope: a project shows its sessions, a group its projects' sessions.
  const scopedIds = $derived.by(() => {
    if (!scope) return undefined
    if (scope.kind === 'project') return [scope.id]
    const group = (groups ?? []).find(g => g.id === scope?.id)
    if (!group) return [] as string[]
    return (projects ?? []).filter(p => (p.groupId ?? '') === group.id).map(p => p.id)
  })
  const scopeName = $derived(scope ? (scope.kind === 'project' ? (projects ?? []).find(p => p.id === scope?.id)?.name : (groups ?? []).find(g => g.id === scope?.id)?.name) ?? 'Selection' : '')
  // A removal or a fresh read that no longer names the chosen project or group ends the scope.
  $effect(() => {
    if (!scope || !projects) return
    if (scope.kind === 'project' && !projects.some(p => p.id === scope?.id)) scope = null
    else if (scope.kind === 'group' && groups && !groups.some(g => g.id === scope?.id)) scope = null
  })
  // An address that names a project (/?project=<id>) opens the board on it, once the list is read.
  let chosenScoped = false
  $effect(() => {
    if (chosenScoped || !chosen || !projects) return
    chosenScoped = true
    if (projects.some(p => p.id === chosen)) scope = { kind: 'project', id: chosen }
  })
  function setRailCollapsed(next: boolean) {
    railCollapsed = next
    try { localStorage.setItem('reet.rail.collapsed', next ? '1' : '0') } catch { /* The rail still folds. */ }
  }

  // The rail and what its cards do (ProjectRailHost); the launch bar's project slot opens its Add project too.
  let host = $state<ProjectRailHost>()
  function openAdd(opener: HTMLElement) { void host?.openAdd(opener) }
  // Choosing a card marks it as the project the board's Start a session dialog starts in too.
  let launchProject = $state<string | null>(null)
  function chooseProject(project: FolderProject) { launchProject = project.id }
  // Select in the rail: the chosen projects, in rail order, are the launch bar's projects (Start in several projects). Only
  // this page holds them; nothing goes to browser storage. The Sessions screen (a tablet or phone, where the rail lives)
  // hands its choice over in the address, as project ids only (`/?projects=<id>,<id>`).
  let selecting = $state(false), selected = $state<string[]>([])
  const handed = new URLSearchParams(location.search).get('projects')
  const inRailOrder = (ids: string[]) => (projects ?? []).filter(p => ids.includes(p.id)).map(p => p.id)
  function setSelecting(on: boolean, first?: FolderProject) {
    selecting = on
    selected = on && first ? [first.id] : []
  }
  function toggleSelected(project: FolderProject) {
    selected = inRailOrder(selected.includes(project.id) ? selected.filter(id => id !== project.id) : [...selected, project.id])
  }
  // A project removed while chosen leaves the selection.
  $effect(() => {
    const list = projects
    if (!list || selected.every(id => list.some(p => p.id === id))) return
    selected = inRailOrder(selected)
  })
  // The projects the Sessions screen chose, once the list that names them has been read (handedProjects: known ids only, once
  // each, at most 12). The address then drops `projects`, keeping the rest of it, so a reload does not choose them again.
  let handedApplied = false
  $effect(() => {
    if (handedApplied || !projects || handed === null) return
    handedApplied = true
    const ids = handedProjects(handed, projects)
    if (ids.length) { selecting = true; selected = ids; launchOpen = true }
    const url = new URL(location.href)
    url.searchParams.delete('projects')
    history.replaceState(history.state, '', `${url.pathname}${url.search}${url.hash}`)
  })
  // A write's answer is the list as it now is (or a project in it): it replaces what was read, superseding a poll in flight.
  function settle(next: FolderProject[]) { generation++; loading = false; projects = next }
  function settleGroups(next: ProjectGroup[]) { generation++; loading = false; groups = next }
  // An old /projects/<id> address: its folder project, if one was made from it, is chosen and named in the address.
  async function findLegacy(id: string) {
    try {
      const found = await folderProjectForLegacy(id, bounded())
      if (!found || life.signal.aborted) return
      // An old /projects/<id> handoff chooses the project; the board is narrowed to it.
      chosen = found
      history.replaceState(history.state, '', `/?project=${encodeURIComponent(found)}`)
    } catch { /* no folder project was made from it: Home stays at / */ }
  }

  // A start goes straight to the new session, at the address the Machines and Terminals pages use. The row is added first, so
  // Home has it if the browser brings this page back from its cache on Back; the bar stays locked until the page goes.
  function started(session: TerminalSession): 'leaving' {
    sessions = [session, ...(sessions ?? []).filter(s => s.id !== session.id)]
    location.assign(sessionHref(session))
    return 'leaving'
  }
  // The next page never arrived (the bar let go after a few seconds): say what started, with the way to it.
  function leaveFailed(session: TerminalSession) {
    const host = health?.find(m => m.agentId === session.agentId)?.host ?? known.find(m => m.agentId === session.agentId)?.host ?? session.agentId
    notice = { text: `Started ${session.title} on ${host}.`, href: sessionHref(session) }
    void load(true)
  }

  // Start an agent goes to the page of its start, which has the session once that is there.
  function agentStarted(start: SessionStart): 'leaving' { location.assign(startHref(start)); return 'leaving' }
  function agentLeaveFailed(start: SessionStart) { notice = { text: `Starting ${start.title} on ${start.machine.host}.`, href: startHref(start) } }

  // A machine's + offers what to start there: a session (which asks which project on it, or a terminal), a new project on
  // it, or a plain terminal. A project then opens Start an agent, so its defaults, refusals and navigation are the same as
  // the modal's Start everywhere else in the app.
  function newSessionOn(card: FleetCard, opener: HTMLElement) { notice = null; projectStart = { opener, agentId: card.agentId, machine: card.name } }
  // New project opens the rail's Add project dialog with this machine already chosen.
  function newProjectOn(card: FleetCard, opener: HTMLElement) { notice = null; void host?.openAdd(opener, card.agentId) }
  function startProjectNow(project: FolderProject, opener?: HTMLElement | null) {
    const from = opener ?? null
    if (!terminals) { notice = { text: 'Home is still opening. Try again in a moment.', bad: true }; return }
    agentStart = { opener: from, project }
  }
  // A project's + asks what to start in it: an agent session, a terminal in its folder, or an outcome for the Factory.
  // New session and a machine's + ask the same, for the whole account or for that machine.
  let projectStart = $state<{ project?: FolderProject; agentId?: string; machine?: string; opener: HTMLElement | null } | null>(null)
  function chooseProjectStart(kind: NewSessionKind) {
    const target = projectStart
    projectStart = null
    if (!target) return
    const { project, agentId, opener } = target
    if (kind === 'factory') { onstartoutcome(project?.id); return }
    if (kind === 'agent') {
      if (project) { startProjectNow(project, opener); return }
      if (!terminals) { notice = { text: 'Home is still opening. Try again in a moment.', bad: true }; return }
      agentStart = { opener, agentId }
      return
    }
    if (!terminals) { notice = { text: 'Home is still opening. Try again in a moment.', bad: true }; return }
    if (!terminals.length) { notice = { text: 'Connect a machine first: a terminal session runs on one of your machines.', bad: true }; opener?.focus(); return }
    terminalRuns = { agentId: project?.host ?? agentId ?? (terminals.length === 1 ? terminals[0].agentId : ''), project, opener }
  }
  function cancelTerminal() {
    const opener = terminalRuns?.opener
    terminalRuns = null
    void tick().then(() => opener?.focus())
  }
  // New session on the board starts now, in the same Start an agent dialog as the rail and the machine cards.
  function startNewSession(opener: HTMLElement) {
    if (!terminals) { notice = { text: 'Home is still opening. Try again in a moment.', bad: true }; return }
    notice = null
    agentStart = { opener }
  }
  // A terminal session is a shell on the machine: no agent, no prompt. One press posts one start, which has a page of its own.
  // An ask whose answer was lost is kept and posted again as it is, so choosing New terminal twice never makes a second shell.
  const terminalAsks: Record<string, StartAsk> = {}
  let shellStarting = false
  // Where the terminal runs is asked first wherever its machine offers a reet microVM (TerminalRuns chooses the default);
  // a machine that offers none starts the shell at once, as before.
  let terminalRuns = $state<{ agentId: string; project?: FolderProject; opener: HTMLElement | null } | null>(null)
  let runsVM = $state(false), runsFrom = $state<RunsSource>('github')
  // With a project the shell opens in its folder and belongs to it; its request is kept apart from the machine's own.
  async function startTerminalOn(agentId: string, opener?: HTMLElement | null, project?: FolderProject, where?: { vm: boolean; from: RunsSource }) {
    if (shellStarting) return
    const machine = terminals?.find(m => m.agentId === agentId)
    const why = readiness(machine)
    if (why) { notice = { text: why, bad: true }; opener?.focus(); return }
    if (!where && vmChoice(machine, { repo: project?.origin || project?.remote || '', folder: !!project, shell: true, project: project?.name })?.offer) { terminalRuns = { agentId, project, opener: opener ?? null }; return }
    const key = `${project ? `${agentId}:${project.id}` : agentId}${where?.vm ? `:vm:${where.from}` : ''}`
    const asked = terminalAsks[key]
    const ask = asked ?? terminalAsk({ agentId, title: titleFor('', project?.dir ?? ''), dir: project?.dir ?? '', project, vm: !!where?.vm, from: where?.from ?? 'github' }, newStartId())
    terminalAsks[key] = ask
    shellStarting = true
    notice = null
    try {
      const begun = await postStart(ask, AbortSignal.any([life.signal, AbortSignal.timeout(15000)]))
      if (life.signal.aborted) return
      delete terminalAsks[key]
      location.assign(startHref(begun))
    } catch (e) {
      if (life.signal.aborted) return
      if (e instanceof TerminalError && e.status === 401) { life.abort(); onsignedout(new UnauthorizedError()); return }
      const { lost, say } = terminalFailure(e, !!asked)
      if (!lost) delete terminalAsks[key]
      notice = { text: say, bad: true }
    } finally { shellStarting = false }
  }

  // The redirect note goes into its live region after the page is drawn, so it is announced. The region only exists
  // once Home's first read has settled, so wait for that (and a task, so the observer has seen the region) first.
  let movedShown = $state(false)
  $effect(() => {
    if (!moved || movedShown || firstRead !== 'ready') return
    const timer = setTimeout(() => { movedShown = true }, 0)
    return () => clearTimeout(timer)
  })
  onMount(() => {
    try {
      railCollapsed = localStorage.getItem('reet.rail.collapsed') === '1'
      const savedView = localStorage.getItem(`reet.home.view.${userId}`)
      if (savedView === 'continue' || savedView === 'board') { homeView = savedView; homeViewChosen = true }
    } catch { /* Keep projects compact when storage is unavailable. */ }
    // The Sessions page's New session (and a project card's New session here) arrive at /#launch: the bar opens in its modal.
    const launchAtHash = () => { if (location.hash === '#launch') launchOpen = true }
    launchAtHash()
    window.addEventListener('hashchange', launchAtHash)
    const goalsChanged = () => { void load(true) }
    window.addEventListener(GAFFER_GOALS_CHANGED, goalsChanged)
    void load()
    // The profile read gives up after 10 seconds, so the bar never waits on it for good (it then uses each project's own base).
    // Once Home has gone, a late answer changes nothing and the timer is cleared.
    let giveUpTimer: ReturnType<typeof setTimeout> | undefined
    if (writer) Promise.race([getProfile(), new Promise<never>((_, no) => { giveUpTimer = setTimeout(() => no(new Error('timeout')), 10_000) })])
      .then(p => { if (!life.signal.aborted) { profile = { defaultBaseBranch: p.profile.defaultBaseBranch, worktreesByDefault: p.profile.worktreesByDefault, defaultTool: p.profile.defaultTool, defaultModel: p.profile.defaultModel, defaultEffort: p.profile.defaultEffort, defaultClineSource: p.profile.defaultClineSource }; removeDefault = p.profile.terminalRemoveOnClose ?? false; factorySessionEndDefault = factorySessionEndModeOf(p.profile.factorySessionEndMode) } }, () => {})
      .finally(() => { clearTimeout(giveUpTimer); if (!life.signal.aborted) profileRead = true })
    if (writer && legacyProject) void findLegacy(legacyProject)
    const query = matchMedia(NARROW), small = matchMedia(PHONE), resized = () => { narrow = query.matches; phone = small.matches }
    query.addEventListener('change', resized); small.addEventListener('change', resized)
    // The poll holds while a pipeline's goal or merge dialog is open, as the Factory page's does.
    const timer = setInterval(() => { if (location.pathname === '/' && document.visibilityState === 'visible' && !choices?.holdsRefresh()) void load() }, POLL_MS)
    const shown = () => { if (document.visibilityState === 'visible') void load() }
    document.addEventListener('visibilitychange', shown)
    // Back from the session the person just started: a page restored from the browser's cache shows lists as they were, so
    // it reads everything again. (The launch bar unlocks itself.)
    const restored = (e: PageTransitionEvent) => { if (e.persisted) void load(true) }
    window.addEventListener('pageshow', restored)
    return () => { clearTimeout(giveUpTimer); query.removeEventListener('change', resized); small.removeEventListener('change', resized); clearInterval(timer); document.removeEventListener('visibilitychange', shown); window.removeEventListener('pageshow', restored); window.removeEventListener('hashchange', launchAtHash); window.removeEventListener(GAFFER_GOALS_CHANGED, goalsChanged); life.abort() }
  })
</script>

<svelte:window onfocusin={noteFocus} />

{#if firstRead === 'loading'}
  <RouteSkeleton variant={writer ? 'home' : 'cards'} />
{:else if firstRead === 'error'}
  <PageLoadError />
{:else}
{#snippet waitingEntry(entry: WaitingEntry)}
  {#if entry.source === 'factory'}{@const pair = pairs.get(entry.id)}{#if pair}
    <WaitingItem item={entry.item} layout={narrow ? 'card' : 'row'} pipeline={narrow ? (phone ? 'circles' : 'labelled') : 'dots'} {busy} askMe={askMeInstead(pair.record, pair.piece, projects?.find(p => p.id === pair.record.projectId), yoloAllowed)} askMeNote={askMeNote(pair.piece)}
      permission={entry.approval} sessionId={pair.piece.sessionId ?? ''} sessionHref={pair.piece.sessionId ? sessionHref({ agentId: pair.record.agentId, id: pair.piece.sessionId }) : ''} usable={choice => usable(choice, pair.piece)}
      onchoose={choice => choice.id === 'review' ? location.assign(deliveryHref(pair.record.id, pair.piece.key)) : choices?.choose(choice, pair.record, pair.piece)} detailsHref={pipelineHref(entry.item)} ondetails={() => location.assign(pipelineHref(entry.item))} onanswered={answered}/>
  {/if}
  {:else if entry.source === 'session'}<SessionWaitingItem card={entry.card} layout={narrow ? 'card' : 'row'} onseen={markSeen} onanswered={answered}/>
  {:else if entry.source === 'work'}<WorkWaitingItem work={entry.work} layout={narrow ? 'card' : 'row'} onchanged={items => (projectWork = items)}/>
  {:else if entry.source === 'skills'}
    <a class="new-skills" href={entry.href}>
      <span class="new-skills-kind">Skills</span>
      <span class="new-skills-text">{entry.text}</span>
      <span class="new-skills-ask">Keep or archive them on the Skills page</span>
    </a>
  {:else}<SessionWaitingItem goal={entry.goal} layout={narrow ? 'card' : 'row'}/>{/if}
{/snippet}

<!-- One side panel. Each keeps the open or closed state it had; Plans is a single line, so it has nothing to close. -->
{#snippet sidePanel(id: PanelId)}
  {#if id === 'machines'}
    <ListSection size="panel" name="Your machines" region={false} count={`${connected.length} of ${cards.length} connected`} summary={opened.machines ? '' : connected.map(card => card.name).join(', ')} open={!!opened.machines} ontoggle={() => toggleSection('machines')}>
      <FleetStrip stacked {cards} sessions={sessions !== undefined} addHref={canAdd ? machinesAt(accounts ? 'add-machine' : 'connect-machine') : null} loaded={health !== undefined}
        onnew={newSessionOn} onproject={newProjectOn} onterminal={(card, opener) => void startTerminalOn(card.agentId, opener)} />
    </ListSection>
  {:else if id === 'working'}
    {#if filled.working}
      <ListSection size="panel" name="Factory, working without you" count={working.length} summary={opened.working ? '' : workingSummary(working)} open={!!opened.working} ontoggle={() => toggleSection('working')}>
        <ul class="working-list">
          {#each working as item (item.id)}{@const caption = stageCaption(item.nodes, item.at, 'dots')}{@const pair = pairs.get(item.id)}
            <li onmouseleave={event => hideGlance(event.currentTarget)} onfocusout={event => { if (event.relatedTarget) hideGlance(event.currentTarget) }}>
              <a class="working-row" href={pipelineHref(item)} aria-label={`${item.title}, ${item.chip.toLowerCase()}${item.orchestrator ? `, run by ${item.orchestrator}` : ''}${caption ? `: ${caption}` : ''}. For: ${item.objective}. Open it on the Factory page`}
                onmouseenter={event => showGlance(event.currentTarget, item.id, true)} onfocus={event => showGlance(event.currentTarget, item.id)}>
                <strong class="title">{item.title}</strong><span class="chip" class:good={item.kind === 'running'} class:starting={item.kind === 'starting'}>{item.chip}</span>
                <span class="where" title={item.objective}>{short(item.objective)}</span>{#if item.orchestrator}<span class="orch"><AgentControl name={item.orchestrator} client={item.orchestratorClient} /></span>{/if}
                <span class="stagecell"><StagePipeline nodes={item.nodes} at={item.at} size="dots" label={`Stages of ${item.title}`}/></span>
              </a>
              {#if pair && workingGlance?.id === item.id}
                <Glance anchor={workingGlance.anchor} onkeep={keepGlance} onclose={() => (workingGlance = null)}>
                  <StageGlance item={item} record={pair.record} piece={pair.piece} machines={terminals} now={now} noYolo={yoloRule(projects?.find(p => p.id === pair.record.projectId), yoloAllowed)} onchanged={outcomeChanged}/>
                </Glance>
              {/if}
            </li>
          {/each}
        </ul>
        <p class="factory-foot"><a href="/factory">Open the Factory</a></p>
      </ListSection>
    {/if}
  {:else if id === 'plans'}
    <section class="plan-panel" aria-label="Plans" hidden={!filled.plans}><h2>Plans</h2><FleetPlanMeters machines={terminals} max={3} bind:count={planCount}/></section>
  {:else if filled.desks}
    <ListSection size="panel" name="On your Desks" count={liveDesks.length} summary={opened.desks ? '' : liveDesks.map(d => d.name).join(', ')} open={!!opened.desks} ontoggle={() => toggleSection('desks')}>
      {#if liveDesks.length}
        <ul class="desk-list">{#each liveDesks.slice(0, 3) as d (d.id)}<li><a href={`/desks/${encodeURIComponent(d.id)}`}>{d.name}</a> <span>{d.live} {d.live === 1 ? 'shell' : 'shells'} running{desksFailed ? ', last known' : ''}</span></li>{/each}</ul>
        {#if liveDesks.length > 3}<p class="factory-foot"><a href="/desks">All {liveDesks.length} desks</a></p>{/if}
      {:else}<p class="none">Your Desks could not be read just now.</p>{/if}
    </ListSection>
  {/if}
{/snippet}

<div class="home" class:onboarding class:writer class:tight={writer && layout.compact} class:rail-collapsed={railCollapsed} style:--rail-width={`${railWidth}px`}>

  <!-- On a desktop the project list is Home's left column. On a tablet or phone it lives on the Sessions screen, and Home
       keeps only what adds a project from the launch sentence. -->
  {#if writer}
    <ProjectRailHost bind:this={host} rail={!narrow && !onboarding} {projects} {groups} failed={projectsFailed} {savedWaiting} {sessions} {sessionsFailed} reporting={machineReporting} {running} known={sessions !== undefined} {worktrees}
      chosen={launchProject ?? chosen} {selecting} {selected} onselecting={setSelecting} ontoggle={toggleSelected} onchoose={(project) => chooseProject(project)}
      {scope} onscope={(next) => (scope = next)} collapsed={railCollapsed} oncollapsed={setRailCollapsed} {userId}
      width={railWidth} onwidth={setRailWidth} onwidthcommit={commitRailWidth} onpick={(project) => { chooseProject(project); scope = { kind: 'project', id: project.id } }}
      onnew={(project, opener) => { notice = null; projectStart = { project, opener } }}
      signal={bounded} onsettle={settle} onsettlegroups={settleGroups} onwaiting={(n) => (savedWaiting = n)} onmachines={(m) => (terminals = m)} onnotice={(n) => (notice = n)} onreload={() => void load(true)}
      onsignedout={() => { life.abort(); onsignedout(new UnauthorizedError()) }}>
      {#snippet selectAction()}
        {#if selected.length >= 2}<button type="button" class="start-chosen" onclick={() => (launchOpen = true)}>Start in these projects</button>{/if}
      {/snippet}
    </ProjectRailHost>
  {/if}
  <div class="column" bind:clientWidth={columnWidth}>
    <header class="workspace-heading" class:writer>
      {#if writer}
        <h1 class="vh">Home</h1>
        <p class="greeting">{greeting}.</p>
        {#if !onboarding}
          <p class="counts">
            {#each countsLine as label, index}
              {#if index}{' · '}{/if}{#if label === openLabel}<button class="jump" onclick={resumeWork}>{label}</button>{:else}{label}{/if}
            {:else}All quiet{/each}
          </p>
          <div class="home-tools">
            {#if narrow && (projects ?? []).length}<span class="picker"><ProjectPicker projects={projects ?? []} counts={projectCounts} chosen={scope?.kind === 'project' ? scope.id : ''} group={scope?.kind === 'group' ? scopeName : ''} onchoose={id => (scope = id ? { kind: 'project', id } : null)}/></span>{/if}
            <!-- Back to the desk last opened here, above everything that waits, so a phone reaches it without scrolling. -->
            {#if resumeDesk}<a class="btn resume-desk" href={`/desks/${encodeURIComponent(resumeDesk.id)}`}>Resume desk {resumeDesk.name}</a>
            {:else if anyDesk || desksFailed}<a class="btn resume-desk" href="/desks">Open Desks</a>{/if}
            <HomeCustomise {layout} onchange={setLayout} />
          </div>
          {#if !workbenchVisible}<button type="button" class="btn primary home-start" onclick={event => { notice = null; projectStart = { opener: event.currentTarget } }}>New session</button>{/if}
        {/if}
      {:else}
        <h1>Home</h1>
        <p class="welcome-note">Your sessions and plans.</p>
        <div class="workspace-summary"><span>{connected.length} {connected.length === 1 ? 'machine' : 'machines'} connected</span></div>
      {/if}
    </header>
    <div class="live" role="status" aria-live="polite">{#if movedShown}<p class="notice">{writer ? (narrow ? 'Projects now live on the Sessions screen.' : 'Projects now live in the rail on Home.') : 'Projects are on Home for accounts that can start sessions.'}</p>{/if}{#if problem}<p class="problem">{sessionsFailed ? "Couldn’t read your sessions. Some requests may be missing." : problem}</p>
      <button class="jump" onclick={() => void load(true)}>Retry Home</button>{/if}</div>
    {#if writer}
      <KeptNotes />
      <div class="live" role="status" aria-live="polite">{#if notice}<p class="notice" class:bad={notice.bad}><Sentence text={notice.text} />{#if notice.href}{' '}<a href={notice.href}>Open it</a>{/if}</p>{/if}{#if waitingNotice}<p class="vh">{waitingNotice}</p>{/if}</div>
      <div class="body" class:beside>
      <div class="main">
      {#if !onboarding}
        <ListSection size="lead" name="Waiting for you" count={sessionsFailed || factoryFailed ? 'incomplete' : waiting.length} summary={waitingSummary(waiting, now)} open={waitingOpen} ontoggle={toggleWaiting}>
          <MarkAllSeen entries={waiting} onseen={markAllSeen} />
          {#if waiting.length}
            <ul class="waiting-list" class:rows={!narrow} class:cards={narrow} bind:this={waitingList} onpointerenter={holdOrder} onpointerleave={() => heldOrder = undefined}>
              {#each waiting.slice(0, shownCount) as entry (entry.id)}<li>{@render waitingEntry(entry)}</li>{/each}
            </ul>
            {#if waiting.length > previewSize}
              <div class="attention-window">
                <span>Showing {shownCount} of {waiting.length}</span>
                {#if shownCount < waiting.length}
                  {@const next = Math.max(WAITING_PAGE, shownCount + (waitingLimit ? WAITING_PAGE : 0))}
                  {#if next < waiting.length && next > shownCount}
                    <button type="button" onclick={() => showWaiting(next)}>Show {next - shownCount} more</button>
                  {/if}
                  <button type="button" onclick={() => showWaiting(waiting.length)}>View all {waiting.length}</button>
                {:else}
                  <button type="button" onclick={() => showWaiting(0)}>Show fewer</button>
                {/if}
              </div>
            {/if}
          {:else}<p class="none">{sessionsFailed || factoryFailed ? 'Nothing that could be read is waiting for you.' : 'Nothing is waiting for you.'}</p>{/if}
        </ListSection>
      {/if}
      <FirstRun bind:this={firstRun} machine={firstMachine} {sessions} projects={projects ?? []} {userId} bind:showing={guideShowing} bind:back={guideBack} onterminal={opener => startFromWorkbench('terminal', opener)} onstart={(prompt, opener, projectId) => { notice = null; agentStart = { opener, agentId: firstMachine?.agentId, project: projects?.find(p => p.id === projectId), prompt } }} onchanged={() => void load(true)} onsignedout={() => { life.abort(); onsignedout(new UnauthorizedError()) }} />
      <!-- The guide's own running session hides the workbench, where this link otherwise lives. -->
      {#if guideBack && !showWorkbench}<div class="guide-back"><button type="button" class="btn quiet" onclick={() => void firstRun?.restore()}>Show the first-session guide</button></div>{/if}
      {#if !onboarding}
        <div class="work-head">
          <h2>Your work</h2>
          <div class="home-views" role="group" aria-label="Home view">
            <button type="button" aria-pressed={homeView === 'continue'} onclick={() => chooseHomeView('continue')}>List</button>
            <button type="button" bind:this={planningButton} aria-pressed={homeView === 'board'} onclick={() => chooseHomeView('board')}>Board</button>
          </div>
        </div>
      {/if}
      {#if homeView === 'continue'}<div class="work-list">
        {#if scope}<p class="continue-scope">{scopeName} <button type="button" class="btn" onclick={() => (scope = null)}>Show all projects</button></p>{/if}
        {#if showWorkbench}<StartWorkbench {onboarding} factory={accounts} onDesks={deskShells} machines={health === undefined ? undefined : { total: cards.length, connected: connected.length }} {canAdd} quiet={guideShowing} onguide={guideBack ? () => void firstRun?.restore() : undefined}
          machinesHref="/machines" addHref={machinesAt(accounts ? 'add-machine' : 'connect-machine')} onchoose={startFromWorkbench} onplan={() => void planFromWorkbench()} />{:else}<InFlight bind:this={flight} heading="Continue working" onDesks={deskShells} {factory} groups={continueGroups} {owners} projects={projects ?? []} machines={health ?? []} names={named} offline={continueOffline} {now} loaded={sessions !== undefined} failed={sessionsFailed}
          groupBy={continueGroup} onchoose={value => (continueGroup = value)} {projectColours} terminals={known} {removeDefault} {factorySessionEndDefault}
          onchanged={() => load(true)} onnotice={value => (notice = value)} onsignedout={() => { life.abort(); onsignedout(new UnauthorizedError()) }} />{/if}
      </div>
      {/if}
      {#if onboarding}<button class="jump workspace-toggle" onclick={revealWorkspace}>Show full workspace</button>{/if}
      <div hidden={homeView !== 'board'}>
      <SessionBoard bind:this={board} embedded {factory} {userId} sessions={listed} {sessionsFailed} projects={projects ?? []} machines={terminals ?? []} {known} health={health ?? []} {profile} {now} initialProject={launchProject ?? chosen} {removeDefault} {factorySessionEndDefault} onbacklog={count => (backlogCount = count)} onworkorder={reviewOrder}
        scopeIds={scopedIds} scopeKind={scope?.kind} scopeName={scopeName} onclearscope={() => (scope = null)}
        onchanged={() => load(true)} onstart={(opener) => startNewSession(opener)} onsignedout={() => { life.abort(); onsignedout(new UnauthorizedError()) }} />
      </div>
      </div>
      <aside class="side" aria-label="Side panels" hidden={onboarding || !anyPanel}>
        {#each panels as id (id)}{@render sidePanel(id)}{/each}
      </aside>
      </div>
      <PipelineChoices bind:this={choices} bind:busy {userId} {timeZone} {dateFormat} goals={byConversation} {latest} notice={notice?.text} onchanged={async () => { await load(true); await keepWaitingFocus() }} onnotice={(text, bad = false) => { notice = text ? { text, bad } : null }} onsignedout={() => { life.abort(); onsignedout(new UnauthorizedError()) }}/>
      {#if projectStart}
        <NewSessionChoice project={projectStart.project?.name ?? ''} machine={projectStart.project ? projectStart.project.machine || terminals?.find(m => m.agentId === projectStart?.project?.host)?.host || '' : projectStart.machine ?? ''} factory={accounts}
          onchoose={chooseProjectStart} onclose={() => { const opener = projectStart?.opener; projectStart = null; void tick().then(() => opener?.focus()) }} />
      {/if}
      {#if terminalRuns}
        {@const r = terminalRuns}
        {@const machine = terminals?.find(m => m.agentId === r.agentId)}
        <LaunchPage title="New terminal session" onback={cancelTerminal}>
          <div class="terminal-setup">
            <section>
              <h2>Where should the shell open?</h2>
              {#if r.project}
                <p>{r.project.name} · {r.project.dir} on {machine?.host ?? 'the machine'}</p>
              {:else}
                <p class="pick-copy">Choose the machine the terminal runs on.</p>
                <div class="pick-machines">
                  {#each terminals ?? [] as item (item.agentId)}
                    {@const why = readiness(item)}
                    <button type="button" class="pick-machine" aria-pressed={r.agentId === item.agentId} disabled={!!why}
                      onclick={() => terminalRuns = { ...r, agentId: item.agentId }}>
                      <strong>{item.host}</strong><span>{#if why}<Sentence text={why} />{:else}Ready{/if}</span>
                    </button>
                  {/each}
                </div>
              {/if}
            </section>
            <aside>
              <h2>Configuration</h2>
              {#if machine}
                <p>A shell on {machine.host} in {r.project?.name ?? 'its home folder'}. No agent starts.</p>
                <TerminalRuns id="home-terminal" {machine} project={r.project} bind:vm={runsVM} bind:from={runsFrom} />
                {#if readiness(machine)}<p class="bad" role="status"><Sentence text={readiness(machine)} /></p>{/if}
              {:else}<p>Choose a machine to see where the session can run.</p>{/if}
            </aside>
          </div>
          <div class="pick-actions">
            <button type="button" class="btn quiet" onclick={cancelTerminal}>Cancel</button>
            <button type="button" class="btn primary" disabled={!machine || !!readiness(machine)}
              onclick={() => { const { agentId, opener, project } = r; terminalRuns = null; void startTerminalOn(agentId, opener, project, { vm: runsVM, from: runsFrom }) }}>New terminal</button>
          </div>
        </LaunchPage>
      {/if}
      {#if agentStart && terminals}
        <StartAgentDialog machines={terminals} snapshot={sync?.machines ?? []} projects={projects ?? []}
          initialAgent={agentStart.project?.host ?? agentStart.agentId ?? ''} projectId={agentStart.project?.id ?? ''} initialPrompt={agentStart.prompt ?? ''} again={agentStart.again} delivery={!!accounts} onhandoff={handOn}
          opener={agentStart.opener} onstarted={agentStarted} onleavefailed={agentLeaveFailed}
          onaddmachine={() => location.assign(machinesAt(accounts ? 'add-machine' : 'connect-machine'))}
          onsignedout={() => { life.abort(); onsignedout(new UnauthorizedError()) }}
          onclose={() => (agentStart = null)} />
      {/if}
      {#if launchOpen}
        <LaunchDialog {projects} {projectsFailed} machines={launchMachines} {sessions} {profile} initialProject={chosen} selection={selecting ? selected : []}
          ready={projects !== undefined && (sessions !== undefined || sessionsFailed) && profileRead}
          onproject={(id) => (launchProject = id)} onstarted={started} onrun={() => void load(true)} onrundone={() => { if (selecting) setSelecting(false) }} onleavefailed={leaveFailed} onaddproject={openAdd}
          onprojectadded={(p) => { if (projects && !projects.some(x => x.id === p.id)) settle([...projects, p]); return readNewVM(p.host) }}
          onsignedout={() => { life.abort(); onsignedout(new UnauthorizedError()) }} onworkorder={reviewOrder} onclose={() => (launchOpen = false)} />
      {/if}
    {:else}
      <FleetStrip {cards} sessions={false} addHref={canAdd ? machinesAt(accounts ? 'add-machine' : 'connect-machine') : null} loaded={health !== undefined} />
    {/if}
  </div>
</div>
{/if}

<style>
  .guide-back { margin-bottom: 8px; }
  .guide-back .btn { margin-left: -8px; }
  @media (pointer: coarse) { .guide-back .btn { min-height: 44px; } }
  /* Skills New on a machine: one row opening their review on the Skills page. */
  .new-skills { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; min-height: 44px; box-sizing: border-box; padding: 14px 16px; color: var(--ink); text-decoration: none; overflow-wrap: anywhere; }
  .new-skills:hover .new-skills-text { text-decoration: underline; text-underline-offset: 2px; }
  .new-skills:focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; border-radius: 10px; }
  .new-skills-kind { flex: none; padding: 2px 10px; border-radius: 999px; border: 1px solid var(--accent); color: var(--accent-text); font-size: 0.875rem; font-weight: 600; white-space: nowrap; }
  .new-skills-text { min-width: 0; font-weight: 700; }
  .new-skills-ask { min-width: 0; color: var(--muted); font-size: 0.875rem; }
  /* The head: a greeting over one line of counts, then what changes the page and the way to start something. On a phone
     the greeting and New session share the first line, and the counts and the rest take one each. */
  .workspace-heading { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: 6px 16px; padding: 8px 0 12px; }
  .workspace-heading.writer { grid-template: 'hello tools start' 'counts tools start' / minmax(0, 1fr) auto auto; gap: 2px 0; }
  .workspace-heading:not(.writer) h1 { grid-column: 1; }
  .workspace-heading:not(.writer) h1, .greeting { font: 500 2rem/1.2 var(--serif); margin: 0; }
  .greeting { grid-area: hello; min-width: 0; letter-spacing: -0.02em; overflow-wrap: anywhere; }
  .counts { grid-area: counts; min-width: 0; margin: 0; color: var(--muted); font-size: 0.9375rem; font-variant-numeric: tabular-nums; }
  .jump { min-height: 28px; padding: 0; border: 0; background: none; color: var(--accent-text); font: inherit; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .jump:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .workspace-toggle { align-self: center; color: var(--muted); }
  @media (pointer: coarse) { .jump { min-height: 44px; } }
  .home-tools { grid-area: tools; display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 8px; min-width: 0; }
  .home-start { grid-area: start; margin-left: 8px; }
  .home-tools :global(.btn), .home-start { min-height: 44px; padding: 8px 14px; border-radius: 8px; font: 500 14px var(--sans); white-space: nowrap; }
  .picker { display: inline-flex; }
  .home-tools .resume-desk { display: block; max-width: 260px; padding-block: 12px; line-height: 18px; overflow: hidden; text-overflow: ellipsis; }
  .welcome-note { grid-column: 1 / -1; color: var(--muted); font-size: 14px; margin: 0; }
  @media (max-width: 1099px) { .home-tools .resume-desk { max-width: 160px; } }
  @media (max-width: 767px) {
    .workspace-heading.writer { grid-template: 'hello start' 'counts counts' 'tools tools' / minmax(0, 1fr) auto; gap: 4px 12px; }
    .home-tools { justify-content: flex-start; margin-top: 8px; }
  }
  /* What leads and what keeps it company. The panels stay in view beside a long list, scrolling on their own when they
     are taller than the window (with room under the last for the Gaffer button), and what a panel opens is drawn over the
     list; under it they share its width, one column on a phone. */
  .body { display: grid; grid-template-columns: minmax(0, 1fr); gap: 28px; }
  .main { min-width: 0; display: flex; flex-direction: column; gap: 12px; }
  .side { min-width: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr)); align-items: start; gap: 18px 32px; padding-top: 20px; border-top: 1px solid var(--line); }
  .side[hidden], .plan-panel[hidden] { display: none; }
  .body.beside { grid-template-columns: minmax(0, 1fr) clamp(288px, 22%, 340px); gap: 24px; }
  .beside .side { grid-template-columns: minmax(0, 1fr); align-content: start; align-self: start; position: sticky; top: calc(var(--top) + 16px); max-height: calc(100dvh - var(--top) - 32px); overflow-y: auto; scrollbar-width: thin; z-index: 2; padding: 0 4px var(--gaffer-reserve, 0px) 24px; border: 0; border-left: 1px solid var(--line); }
  .plan-panel { display: grid; gap: 8px; }
  .plan-panel h2 { margin: 0; padding: 6px 4px 9px; border-bottom: 1px solid var(--line-soft); font: 700 14px/1.4 var(--sans); }
  .desk-list { list-style: none; margin: 0; padding: 0; }
  .desk-list li { display: flex; flex-wrap: wrap; align-items: center; gap: 0 8px; min-height: 36px; padding: 0 4px; }
  .desk-list li + li { border-top: 1px solid var(--line-soft); }
  .desk-list a { display: inline-flex; align-items: center; min-width: 0; color: var(--ink); font-weight: 600; overflow-wrap: anywhere; }
  .desk-list span { margin-left: auto; color: var(--muted); font-size: 14px; }
  @media (pointer: coarse) { .desk-list a { min-height: 44px; } }
  .attention-window { display: flex; flex-wrap: wrap; gap: 4px 16px; align-items: center; font-size: 14px; color: var(--muted); }
  .attention-window button { min-height: 44px; padding: 4px 0; background: transparent; border: 0; color: var(--ink); font: inherit; text-decoration: underline; cursor: pointer; }
  .attention-window button:focus-visible { outline: 2px solid var(--focus); }
  .workspace-summary { grid-column: 1 / -1; display: flex; flex-wrap: wrap; gap: 6px 18px; color: var(--muted); font-size: 14px; font-variant-numeric: tabular-nums; }
  /* The header is 61 px on a desktop, 65 px on a tablet and 57 px on a phone (measured at each breakpoint). These only set the
     column's minimum height; if the header changes, the cost is a small gap or a little extra scroll, never an overlap. */
  .home { line-height: 1.3; --top: 61px; display: grid; grid-template-columns: minmax(0, 1fr); }
  .home :global(p) { line-height: 1.55; }
  /* On a wide desktop the project rail is Home's left column: 301 px by default, as wide as the person drags it, or its
     56 px strip while folded. The rail and the board are independent: either folds without narrowing the other. */
  .home.writer { grid-template-columns: var(--rail-width, 301px) minmax(0, 1fr); }
  .home.writer.rail-collapsed { grid-template-columns: 56px minmax(0, 1fr); }
  /* Name the two columns explicitly: the rail and the board are the page's two grid items, and an absolute heading
     must never leave either of them waiting for the next row. */
  .home.writer :global(aside.rail .card:not(.chosen):not(.scoped):not(.picked)) { border-color: transparent; border-radius: 8px; background: transparent; }
  .home.writer :global(aside.rail .card:not(.chosen):not(.scoped):not(.picked):hover) { background: var(--line-soft); }
  .home.writer :global(aside.rail .strip) { height: calc(100dvh - var(--top)); min-height: 0; overflow-y: auto; scrollbar-width: thin; }
  .home.writer :global(aside.rail .strip > button) { flex-shrink: 0; }
  .home.writer > :global(aside.rail) { grid-column: 1; grid-row: 1; min-width: 0; }
  .home.writer > .column { grid-column: 2; grid-row: 1; }
  .home:not(.writer) > .column { grid-column: 1; grid-row: 1; }
  .column { min-width: 0; display: flex; flex-direction: column; gap: 12px; padding: 16px 24px 0; min-height: calc(100dvh - var(--top) - var(--bottom-chrome, 0px)); }
  .home:not(.writer) .column { padding-bottom: 36px; }
  .terminal-setup { display:grid; gap:20px; grid-template-columns:minmax(0,1fr); align-items:start }
  .terminal-setup h2 { margin:0 0 14px; font:600 1.125rem/1.4 var(--sans) }
  .terminal-setup aside { background:var(--card); padding:18px; border-radius:12px }
  .pick-machine[aria-pressed=true] { border-color:var(--accent); background:var(--tint) }
  .pick-actions button { min-height:44px }
  @media(min-width:900px) { .terminal-setup { grid-template-columns:minmax(0,1.85fr) minmax(360px,1fr) } }
  .pick-copy { margin: 0 0 12px; color: var(--muted); }
  .pick-actions { display:flex; justify-content:space-between; padding:16px 64px 0 0; border-top:1px solid var(--line) }
  .pick-machines { display: grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,260px),1fr)); gap:14px; }
  .pick-machine { display: grid; gap: 4px; min-height: 44px; text-align: left; padding: 12px 16px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); color: var(--ink); font: inherit; cursor: pointer; }
  .pick-machine:hover:not(:disabled), .pick-machine:focus-visible { border-color: var(--accent); }
  .pick-machine:disabled { cursor: default; opacity: 0.7; }
  .pick-machine span { font-size: 0.875rem; color: var(--muted); }
  .problem, .notice { margin: 0; padding: 8px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); }
  .problem { border-color: var(--warn); }
  .notice { border-color: var(--good); }
  .notice.bad { border-color: var(--bad); }
  .work-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; margin-top: 16px; }
  .work-head h2 { margin: 0; padding-left: 4px; font: 700 17px/1.4 var(--sans); }
  .home-views { display: flex; border: 1px solid var(--line); border-radius: 8px; overflow: hidden; }
  .home-views button { min-height: 36px; padding: 6px 16px; border: 0; background: none; color: var(--muted); font: 500 14px var(--sans); cursor: pointer; }
  .home-views button + button { border-left: 1px solid var(--line); }
  .home-views button:hover { color: var(--ink); }
  .home-views button[aria-pressed=true] { background: var(--line-soft); color: var(--ink); font-weight: 600; }
  .home-views button:focus-visible { outline: 2px solid var(--accent-text); outline-offset: -2px; }
  @media (pointer: coarse) { .home-views button { min-height: 44px; } }
  /* The list's Group by starts where the board's stages start, so the two views share one toolbar line. */
  .work-list { display: grid; gap: 12px; grid-template-columns: minmax(0, 1fr); }
  .work-list :global(.group-by) { margin-left: 0; }
  .continue-scope button { min-height: 44px; }
  .continue-scope { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; color: var(--muted); }
  /* What waits, in one frame on a wide screen: rows share their columns (chip, text, stages, buttons) across Factory and
     session rows, and the frame draws the lines between them. On a narrow screen each item is a card of its own. */
  .column { --col-chip: 124px; --col-stages: 180px; --col-actions: 248px; }
  .waiting-list, .working-list { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: minmax(0, 1fr); min-width: 0; }
  .waiting-list.rows { border: 1px solid var(--line); border-radius: 12px; background: var(--card); }
  .waiting-list.rows > li + li, .working-list > li + li { border-top: 1px solid var(--line-soft); }
  .waiting-list.cards { gap: 10px; }
  /* One next step: only the item at the top, the oldest, has a filled button. The rest keep theirs, in outline. */
  .waiting-list > li:not(:first-child) :global(:is(.btn.primary, .btn.allow):not(:disabled)) { border-color: var(--accent); background: transparent; color: var(--accent-text); }
  .waiting-list > li:not(:first-child) :global(:is(.btn.primary, .btn.allow):hover:not(:disabled)) { background: var(--tint); }
  .none { margin: 0; padding: 4px 4px 8px; color: var(--muted); }
  .working-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 4px 12px; align-items: start; padding: 12px 4px; color: var(--ink); text-decoration: none; border-radius: 8px; line-height: 1.4; }
  .working-row:hover .title { text-decoration: underline; }
  .working-row:focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; }
  .working-row .title { min-width: 0; overflow-wrap: anywhere; }
  .working-row .where, .working-row .orch, .working-row .stagecell { grid-column: 1 / -1; min-width: 0; }
  .working-row .where { color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; }
  .working-row .orch { display: flex; }
  .working-row .stagecell { margin-top: 4px; }
  .chip { display: inline-block; padding: 1px 8px; border-radius: 999px; border: 1px solid var(--line-strong); font-size: 0.875rem; font-weight: 600; white-space: nowrap; }
  .chip.good { border-color: var(--good); color: var(--good); }
  .chip.starting { border-color: var(--status-starting); color: var(--status-starting); }
  .factory-foot { margin: 0; padding: 0 4px; font-size: 14px; }
  .factory-foot a { display: inline-flex; align-items: center; min-height: 28px; color: var(--accent-text); font-weight: 600; }
  @media (pointer: coarse) { .factory-foot a { min-height: 44px; } }
  /* Compact rows, from Customise: the same words closer together. A finger keeps its 44 px (the rows' own rules). */
  .tight .waiting-list :global(:is(.row, .item)) { padding-block: 8px; row-gap: 4px; }
  .tight .waiting-list.cards { gap: 6px; }
  .tight .working-row { padding-block: 6px; gap: 2px 12px; }
  .tight .side { row-gap: 14px; }
  .tight .side :global(.fleet .card) { padding-block: 5px; gap: 2px; }
  .tight .side :global(.fleet :is(.quick, .more)) { top: 5px; }
  .tight .side :global(.fleet .bar) { display: none; }
  @media (pointer: fine) { .tight .work-list :global(:is(.row, .more)) { min-height: 34px; padding-block: 4px; } }
  .start-chosen { min-height: 34px; padding: 4px 12px; border: 1px solid var(--accent); border-radius: 8px; background: var(--accent); color: var(--accent-ink); font: 600 14px var(--sans); cursor: pointer; }
  /* The live regions are always present, so a sentence put into one is announced; empty, they take no room. */
  .live:empty { position: absolute; width: 1px; height: 1px; overflow: hidden; }

  @media (max-width: 1239px) {
    .home.writer, .home.writer.rail-collapsed { grid-template-columns: 56px minmax(0, 1fr); }
  }
  @media (max-width: 1099px) {
    .home.writer > .column { grid-column: 1; }
  }
  /* Tablet: one column, the panels under the work; the project rail is on the Sessions screen. */
  @media (max-width: 1099px) {
    .home { font-size: 15px; --top: 65px; }
    .home.writer, .home.writer.rail-collapsed { grid-template-columns: minmax(0, 1fr); }
  }
  /* Phone: one column with 16 px gutters; the launch bar sits above the tab bar. */
  @media (max-width: 650px), (max-height: 500px) and (pointer: coarse) and (orientation: landscape) {
    .home { --top: 57px; }
    .column { padding: 12px 16px 0; gap: 12px; }
  }
  .home.writer.onboarding { grid-template-columns: minmax(0, 1fr); }
  .home.writer.onboarding > .column { grid-column: 1; width: 100%; max-width: 640px; margin: 0 auto; padding-top: 6vh; box-sizing: border-box; }
  .onboarding .greeting { grid-column: 1 / -1; text-align: center; }
</style>

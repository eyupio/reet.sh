<script lang="ts">
  import { onMount, tick, untrack } from 'svelte'
  import Sentence from './Sentence.svelte'
  import { MediaQuery } from 'svelte/reactivity'
  import { lockedStatus, runningLine, runningOnMachine } from './machineLock'
  import { vmsOf, vmUse, type VMLimits } from './vmHost'
  import { takeForm } from './startBack.svelte'
  import type { StartAgain } from './terminal/actOnStart.svelte'
  import { LOCKED_SENTENCE, cardReadiness, folderProjectList, terminalMachines, terminalSessions, startHref, type FolderProject, type HealthResponse, type SessionStart, type TerminalMachine, type TerminalSession } from './terminal/api'
  import { openTerminalHref } from './terminal/openTerminal'
  import StartAgentDialog from './StartAgentDialog.svelte'
  import { getMachineHealth as machineHealth } from './api'
  import FilesystemHealth from './terminal/FilesystemHealth.svelte'
  import DiskCleanupReview from './terminal/DiskCleanupReview.svelte'
  import { diskPressure, fresh as healthFresh, percent, value } from './terminal/health'
  import type { Machine, SyncAgent, SyncEnvironment, SyncJob, SyncSkills, SyncState } from './api'
  import { ApiError, getSyncState, controlSyncAgent, controlSyncJob, forgetEnvironment, forgetMachine, setVMLimits, updateSyncAgent } from './api'
  import { agentBuild, agentOnline, OFFLINE_AFTER_MS, agentGroups, agentUpdateState, agentUpdateTarget, fleetOrder, groupLabel, machineMatchesSearch, OS_NAMES, REMOVE_MACHINE_BODY, REMOVE_TOKEN_NOTE, removedMachine, withLeftOver, updateAvailable, updateJobFor, updateStateLabel, type FleetPlace, type FleetSort } from './machines'
  import { machineStatus } from './machineSetup'
  import MachineCommands from './MachineCommands.svelte'
  import { reenrolCommand } from './machineJoin'
  import MachineDetail, { type DetailTab } from './MachineDetail.svelte'
  import SplitDetail from './SplitDetail.svelte'
  import ToolMenu from './ToolMenu.svelte'
  import ToolChoice from './ToolChoice.svelte'
  import BulkBar from './BulkBar.svelte'
  import { closeKey, rowKey, slashKey } from './listKeys'
  import { readKept, readView, showInAddress, viewKeeper } from './listView'
  import { andList } from './sync/syncPage'
  import MachineSettings from './MachineSettings.svelte'
  import UpdateReview from './UpdateReview.svelte'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import Icon from './Icon.svelte'
  import { agoLabel } from './time'
  import { machineSkillStatus } from './sync/machineStatus'
  import { formatWhen } from './time'

  let {
    machines,
    snapshot,
    skills = null,
    site,
    canWrite,
    timeZone = '',
    dateFormat = 'locale',
    accounts=false,
    terminalAccess=false,
    monitorAccess=false,
    onjoin,
    oncopy,
    highlight = '',
    updated = '',
    onupdate,
    onerror,
    onnotice,
    onworkorder,
    onsignedout,
  }: {
    machines: Machine[]
    skills?: SyncSkills | null
    snapshot: SyncState
    site: string
    canWrite: boolean
    timeZone?: string
    dateFormat?: string
    accounts?: boolean
    terminalAccess?:boolean
    monitorAccess?:boolean
    /** Opens the Add a machine dialog; absent when the person cannot use it. Given the button, which gets focus back. */
    onjoin?: (opener: HTMLElement | null, name?: string) => void
    /** The machine just brought in by that dialog: its card is marked for a few seconds. */
    oncopy?: (environmentId: string) => void
    highlight?: string
    /** When the page last read its machines, in words. */
    updated?: string
    onupdate: (state: SyncState) => void
    onerror: (error: unknown) => void
    onnotice: (message: string, href?: string, action?: { label: string; run: () => void | Promise<void> }, stays?: boolean) => void
    /** Takes a work order pasted in Start an agent to Factory's review. */
    onworkorder?: (prompt: string, projectId: string) => void
    // The sign-in ran out inside a dialog: the page clears it and shows its sign-in card.
    onsignedout?: (error: unknown) => void
  } = $props()

  type Pending = { title: string; body: string; details?: string; confirmLabel: string; danger?: boolean; action: () => Promise<void> }
  let commandsFor = $state<Machine | null>(null)
  let cleanup = $state<{agent: string; host: string; opener: HTMLElement} | null>(null)
  async function closeCleanup() {
    const opener = cleanup?.opener
    cleanup = null
    await tick()
    opener?.focus()
  }

  // The choices the list is seen with: in the address, so a view can be shared, and kept in this browser, so it is there on
  // return (all but the search text). A list of one machine has no toolbar, so none of them applies to it.
  type Group = 'attention' | 'working' | 'synced' | 'policy'
  const VIEW_KEY = 'reet-machines-view'
  const FIRST_VIEW = { q: '', show: 'all', sort: 'look', rows: 'comfortable', panel: 'open' }
  const SHOWS: readonly (readonly [Group, string])[] = [['attention', 'Needs a look'], ['working', 'Working'], ['synced', 'In sync'], ['policy', 'Not auto-syncing']]
  const SORTS = [['look', 'Needs a look first'], ['name', 'Name'], ['seen', 'Last report'], ['disk', 'Least disk free']] as const
  const ROWS = [['comfortable', 'Comfortable'], ['compact', 'Compact']] as const
  const view = $state(readView(FIRST_VIEW, {
    show: ['all', ...SHOWS.map(([key]) => key)], sort: SORTS.map(([key]) => key), rows: ROWS.map(([key]) => key), panel: ['open', 'closed'],
  }, location.search, readKept(VIEW_KEY)))
  const keep = viewKeeper(VIEW_KEY, FIRST_VIEW, ['q'])
  $effect(() => {
    if (machines.length < 2) return
    const now = { ...view }
    keep(now)
    const timer = setTimeout(() => showInAddress(FIRST_VIEW, now), 250)
    return () => clearTimeout(timer)
  })
  let confirm = $state<Pending | null>(null)
  let busy = $state('')

  async function showUpdateProgress(agentId: string) {
    const host = snapshot.agents?.find(agent => agent.id === agentId)?.host
    if (host) openMachine(host)
    tab = 'overview'
    await tick()
    const panel = document.querySelector<HTMLElement>(`[data-agent-update="${CSS.escape(agentId)}"]`)
    const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    panel?.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', block: 'nearest' })
  }
  // The settings dialog and the review read the live snapshot by host and id,
  // so a change made inside them shows there at once instead of in a stale copy.
  let settingsHost = $state('')
  // What a change made from the settings dialog came to, said inside it: the page's toasts sit behind the modal.
  let settingsLine = $state<{ text: string; bad: boolean } | null>(null)
  let review = $state<{ agentId: string; initial: 'dev' | 'latest' } | null>(null)
  const settingsMachine = $derived(machines.find((machine) => sameHost(machine.host, settingsHost)))
  // A machine that is only offline waits behind one with something wrong on it.
  const LOOK: Record<Group, number> = { attention: 1, working: 2, policy: 3, synced: 4 }
  function fleetGroup(machine: Machine): Group {
    const agent = agentFor(machine)
    if (pressure(agent)) return 'attention'
    if (agent?.skillPolicy && agent.skillPolicy !== 'legacy') return 'policy'
    const tone = machineSkillStatus(machine, skills, '', agent?.id ?? null).tone
    // `setup` here is a machine just set to follow the library, waiting for its next check-in.
    return tone === 'working' || tone === 'setup' ? 'working' : tone === 'synced' ? 'synced' : 'attention'
  }
  function place(machine: Machine): FleetPlace {
    const agent = agentFor(machine), group = fleetGroup(machine)
    const wrong = group === 'attention' && (!!pressure(agent) || !!skills?.machines.find(report => report.agentId === agent?.id)?.failed.length)
    return { host: machine.host, look: wrong ? 0 : LOOK[group], seen: lastReport(machine), disk: value(readingFor(agent)?.connection?.report?.disk?.availableBytes) }
  }
  // The open machine, once the person has opened it or used its detail, keeps its place whatever a save or a poll makes of
  // it: moving it takes the focus, and a filter it no longer matches would take the form and what it has just said. Its
  // place is above the machines that were below it, and any new one that sorts there, so going down the list still reaches
  // them all when others finish or fail.
  // Their own change of search, status or sort (`asked`) settles the list afresh, and so does leaving the machine.
  let held = $state<{ host: string; asked: string; place: FleetPlace; below: string[] }>()
  const asked = $derived(`${view.show} ${view.sort} ${view.q}`)
  function hold(host: string) {
    if (held?.host === host && held.asked === asked) return
    held = undefined // the machine being left settles first, so it is counted below this one if that is where it goes
    const at = shownMachines.findIndex(machine => sameHost(machine.host, host))
    held = at < 0 ? undefined : { host, asked, place: place(shownMachines[at]), below: shownMachines.slice(at + 1).map(machine => machine.host) }
    if (held) chosen = host
  }
  $effect(() => { if (held && held.asked !== asked) hold(held.host) })
  // A just-added machine stays visible even while a search or status filter that does not name it is active.
  const shownMachines = $derived.by(() => {
    if (machines.length < 2) return machines
    const order = fleetOrder(view.sort as FleetSort)
    const kept = held?.asked === asked ? machines.find(machine => sameHost(machine.host, held!.host)) : undefined
    const rows = machines
      .filter(machine => machine !== kept && (sameHost(machine.host, highlight) || (machineMatchesSearch(machine, view.q) && (view.show === 'all' || fleetGroup(machine) === view.show))))
      .map(machine => ({ machine, at: place(machine) }))
      .sort((a, b) => order(a.at, b.at))
      .map(item => item.machine)
    if (kept) {
      const next = rows.findIndex(machine => held!.below.some(host => sameHost(machine.host, host)) || order(place(machine), held!.place) > 0)
      rows.splice(next < 0 ? rows.length : next, 0, kept)
    }
    return rows
  })
  const fleetCounts = $derived.by(() => {
    const counts: Record<Group, number> = { attention: 0, working: 0, synced: 0, policy: 0 }
    for (const machine of machines) counts[fleetGroup(machine)]++
    return counts
  })
  const narrowed = $derived(!!view.q.trim() || view.show !== 'all')
  const fleetCount = $derived(narrowed && machines.length > 1 ? `${shownMachines.length} of ${machines.length} machines` : `${machines.length} ${machines.length === 1 ? 'machine' : 'machines'}`)
  function clearFilters() {
    view.q = ''
    view.show = 'all'
  }

  // The open machine. A wide screen keeps its panel filled: with the one the person opened, else the first, until they
  // close it. The one opened for them is held, so a poll that reorders the list does not change what they are reading.
  const wide = new MediaQuery('min-width: 1200px')
  let chosen = $state('')
  let soloShut = $state(false)
  let tab = $state<DetailTab>('overview')
  const openHost = $derived.by(() => {
    if (machines.length === 1) return soloShut ? '' : machines[0].host
    if (chosen && shownMachines.some(machine => sameHost(machine.host, chosen))) return chosen
    return wide.current && view.panel === 'open' ? shownMachines[0]?.host ?? '' : ''
  })
  $effect(() => { if (!chosen && openHost && machines.length > 1) chosen = openHost })
  $effect(() => { if (highlight) untrack(() => openMachine(highlight)) })
  // Beside the list the panel always shows one machine, so pressing the open one leaves it; under its row it shuts.
  const press = (host: string, open: boolean) => (open && !wide.current ? closeMachine() : openMachine(host))
  function openMachine(host: string) {
    hold(host)
    chosen = host
    soloShut = false
    if (wide.current) view.panel = 'open'
  }
  function closeMachine() {
    const host = openHost
    const at = shownMachines.findIndex(machine => sameHost(machine.host, host))
    held = undefined
    chosen = ''
    soloShut = true
    if (wide.current) view.panel = 'closed'
    // Its row, or the one now in its place when the filter leaves it out, or the way back when it was the last.
    void tick().then(() => {
      const rows = [...(list?.querySelectorAll<HTMLElement>('[data-row]') ?? [])]
      ;(rows.find(row => row.dataset.row === host) ?? rows[Math.min(at, rows.length - 1)] ?? clear)?.focus({ preventScroll: true })
    })
  }

  let list = $state<HTMLElement>()
  let search = $state<HTMLInputElement>()
  let clear = $state<HTMLButtonElement>()
  function pageKeys(event: KeyboardEvent) {
    if (closeKey(event)) {
      const menu = document.querySelector<HTMLElement>('details.sync-menu[open] > summary')
      if (menu) {
        closeMenus()
        menu.focus()
      } else if (openHost && (event.target === document.body || list?.contains(event.target as Node))) closeMachine()
      return
    }
    const row = rowKey(event, list, search)
    if (row && wide.current && openHost) openMachine(row.dataset.row!)
  }

  // Ticked machines, and what can be done to them. A machine that is locked, or that only reports, is left out and counted.
  let selecting = $state(false)
  let selected = $state<string[]>([])
  const ticked = $derived(shownMachines.filter(machine => selected.includes(machine.host)))
  const able = $derived(ticked.map(agentFor).filter((agent): agent is SyncAgent => !!agent && !isLocked(agent)))
  const updatable = $derived(able.filter(agent => !agent.paused && updateAvailable(agent, snapshot.releases) && !['queued', 'running'].includes(updateJobFor(snapshot.updateJobs ?? snapshot.jobs, agent.id)?.status ?? '')))
  const pausable = $derived(able.filter(agent => !agent.paused))
  const resumable = $derived(able.filter(agent => agent.paused))
  const manual = $derived(able.filter(agent => !agent.autoUpdate))
  function endSelecting() {
    selecting = false
    selected = []
  }
  // One machine at a time, each through its own call: one that refuses does not stop the rest, and is named with its reason.
  async function each(agents: SyncAgent[], done: (where: string) => string, change: (agent: SyncAgent) => Promise<SyncState>) {
    if (busy || !agents.length) return
    busy = 'bulk'
    const left = ticked.length - able.length
    const names: string[] = [], refused: string[] = []
    try {
      for (const agent of agents) {
        try {
          onupdate(await change(agent))
          names.push(agent.host)
        } catch (error) {
          refused.push(`${agent.host}: ${(error instanceof Error ? error.message : String(error)).replace(/\.$/, '')}.`)
        }
      }
    } finally {
      busy = ''
    }
    if (!names.length) return onerror(new Error(refused.join(' ')))
    endSelecting()
    onnotice([done(names.length === 1 ? names[0] : `${names.length} machines`), refused.length ? `Not changed: ${refused.join(' ')}` : '', left ? `Left out ${left} that ${left === 1 ? 'is' : 'are'} locked or not enrolled.` : ''].filter(Boolean).join(' '))
  }
  function askUpdateAll() {
    const agents = updatable
    confirm = {
      title: `Update reet on ${agents.length === 1 ? agents[0].host : `${agents.length} machines`}?`,
      body: `${andList(agents.map(agent => agent.host))} ${agents.length === 1 ? 'downloads the newest build on its channel, checks it and restarts into it. If the new build cannot reach the controller, the previous one is put back.' : 'each download the newest build on their channel, check it and restart into it. If a new build cannot reach the controller, the previous one is put back.'}`,
      confirmLabel: 'Update reet',
      action: () => each(agents, where => `Update queued for ${where}.`, agent => updateSyncAgent(agent.id, agentUpdateTarget(agent))),
    }
  }

  const system = (machine: Machine) => {
    const os = agentGroups(machine).find(group => group.os)?.os ?? ''
    return OS_NAMES[os] ?? os
  }
  // What else is worth saying on the row, in a few words each: an old scan, an update, a disk, a personal token.
  function rowNotes(machine: Machine, agent: SyncAgent | undefined): string[] {
    const update = agent ? agentUpdateState(agent, snapshot.releases, lastUpdate(machine)) : 'unknown'
    const disk = pressure(agent)
    return [
      disk === 'critical' ? 'Disk nearly full' : disk === 'low' ? 'Low disk space' : '',
      machineStatus(machine) === 'current' ? '' : stateLabel(machine),
      ['current', 'unknown', 'cancelled'].includes(update) ? '' : updateStateLabel(update),
      vmPlaces(agent)?.full ? 'All microVM places in use' : '',
      agent?.legacyToken ? 'Personal token' : '',
    ].filter(Boolean)
  }
  const vmPlaces = (agent: SyncAgent | undefined) => { const reading = readingFor(agent); return reading?.connection?.connected ? vmUse(reading.capabilities?.vmHost) : undefined }
  // Its figures, or nothing for a machine that has never sent any.
  function figures(agent: SyncAgent | undefined): { label: string; name: string; used: number; text: string; high: boolean }[] {
    const report = readingFor(agent)?.connection?.report
    if (!report) return []
    const disk = pressure(agent)
    const vms = vmPlaces(agent)
    const usage = ([['CPU', 'CPU', value(report.cpuPercent)], ['Mem', 'Memory', percent(report.memory.totalBytes, report.memory.availableBytes)], ['Disk', 'Disk', percent(report.disk?.totalBytes, report.disk?.availableBytes)]] as const)
      .flatMap(([label, name, used]) => used === null ? [] : [{ label, name, used: Math.round(used), text: `${Math.round(used)}%`, high: name === 'Disk' && !!disk || used >= 90 }])
    return vms ? [...usage, { label: 'VMs', name: 'microVMs', used: Math.min(100, vms.running / vms.max * 100), text: `${vms.running} of ${vms.max}`, high: vms.full }] : usage
  }
  // Machines enrolled with a personal API token. More than one is said once, above the list, and each row only marks itself.
  const legacyCount = $derived(shownMachines.filter((machine) => agentFor(machine)?.legacyToken).length)
  const reviewAgent = $derived(review ? snapshot.agents?.find((agent) => agent.id === review?.agentId) : undefined)
  let health=$state<HealthResponse>({serverNow:Date.now(),machines:[]}), healthElapsed=$state(0),healthReceived=performance.now()
  onMount(()=>{if(!monitorAccess)return;const abort=new AbortController();let busy=false;async function refreshHealth(){if(busy||document.visibilityState!=='visible')return;busy=true;try{const next=await machineHealth(abort.signal);if(!abort.signal.aborted){health=next;healthReceived=performance.now();healthElapsed=0}}catch{/* inventory remains usable when health is unavailable */}finally{busy=false}}void refreshHealth();const wake=()=>void refreshHealth();document.addEventListener('visibilitychange',wake);window.addEventListener('online',wake);const timer=setInterval(wake,15000),clock=setInterval(()=>healthElapsed=performance.now()-healthReceived,1000);return()=>{abort.abort();clearInterval(timer);clearInterval(clock);document.removeEventListener('visibilitychange',wake);window.removeEventListener('online',wake)}})

  const storagePressed = $derived(!!health.controllerStorage?.filesystems.some(row => row.pressure !== 'normal'))
  const healthNow = $derived(health.serverNow + healthElapsed)
  const readingFor = (agent?: SyncAgent) => agent ? health.machines.find(item => item.agentId === agent.id) : undefined
  const pressure = (agent?: SyncAgent) => diskPressure(readingFor(agent), healthNow)

  // Terminal readiness for Start an agent, read only for a writer in accounts mode (the people terminalAccess is given to).
  // Undefined until the first read; a failed read keeps what was last known.
  let terminals = $state<TerminalMachine[] | undefined>()
  // The last read failed: said on the card (and the button stays disabled) until a read succeeds. Reads keep the 15-second pace.
  let terminalsFailed = $state(false)
  // The live sessions, read beside the machines: a lock does not stop them, so a locked card says how many are running.
  let liveSessions = $state<TerminalSession[]>()
  let startAgent = $state<{ agent: string; opener: HTMLElement | null; again?: StartAgain } | null>(null)
  // The folder projects the machine's Start an agent offers, so it asks for the same project choice as every other entry
  // point. Read when the dialog opens; a failed read leaves only the explicit "No project" folder path.
  let folderProjects = $state<FolderProject[]>([])
  async function beginStart(agent: string, opener: HTMLElement) {
    startAgent = { agent, opener }
    await readProjects()
  }
  async function readProjects() { try { folderProjects = (await folderProjectList()).projects } catch { /* the folder path is still available */ } }
  // Back from Factory opens the form as it was left. Its project is among those read first, so it opens with it chosen.
  $effect(() => {
    const form = terminalAccess && terminals ? takeForm() : undefined
    if (form) void readProjects().then(() => { startAgent ??= { agent: form.again.form.agentId, opener: form.opener, again: form.again } })
  })
  onMount(() => {
    if (!terminalAccess) return
    const abort = new AbortController()
    let reading = false
    async function read() {
      if (reading || document.visibilityState !== 'visible') return
      reading = true
      try { const next = await terminalMachines(AbortSignal.any([abort.signal, AbortSignal.timeout(10000)])); if (!abort.signal.aborted) { terminals = next; terminalsFailed = false } if (next.some((item) => item.locked)) { try { const list = await terminalSessions(AbortSignal.any([abort.signal, AbortSignal.timeout(10000)])); if (!abort.signal.aborted) liveSessions = list } catch { /* the count is left out until a read succeeds */ } } } catch { if (!abort.signal.aborted) terminalsFailed = true } finally { reading = false }
    }
    void read()
    const wake = () => void read()
    document.addEventListener('visibilitychange', wake); window.addEventListener('online', wake)
    const timer = setInterval(wake, 15000)
    return () => { abort.abort(); clearInterval(timer); document.removeEventListener('visibilitychange', wake); window.removeEventListener('online', wake) }
  })
  const isLocked = (agent?: SyncAgent): boolean => !!agent && (!!agent.locked || !!terminals?.find((item) => item.agentId === agent.id)?.locked)
  const lockedAt = (agent: SyncAgent): number | undefined => agent.lockedAt ?? terminals?.find((item) => item.agentId === agent.id)?.lockedAt
  function agentReadiness(agentId: string): string {
    if (terminalsFailed) return "Couldn't check this machine just now. Try again in a moment."
    if (!terminals) return 'Checking whether this machine is ready for terminals.'
    return cardReadiness(terminals.find((item) => item.agentId === agentId))
  }
  // The dialog gives focus back to the button that opened it. A window made wider or narrower meanwhile can have moved that
  // button between the row and its panel, so then it goes to the one the machine has now.
  async function startClosed() {
    const from = startAgent
    startAgent = null
    if (!from || from.opener?.isConnected) return
    await tick()
    list?.querySelector<HTMLElement>(`[data-start="${CSS.escape(from.agent)}"]`)?.focus()
  }
  // The dialog stays Starting… until the page of its start arrives, and lets go by itself if it never does.
  function agentStarted(start: SessionStart): 'leaving' {
    location.assign(startHref(start))
    return 'leaving'
  }
  // That page never arrived (the dialog let go after a few seconds): say what is starting, with the way to it, as Home does.
  function agentLeaveFailed(start: SessionStart) { onnotice(`Starting ${start.title} on ${start.machine.host}.`, startHref(start)) }
  // From Start an agent, Not listed? closes it and opens Add a machine, which hands focus back to Start an agent's button.
  function addFromStart(source: { opener: HTMLElement | null }): (() => void) | undefined {
    if (!onjoin || !accounts || !canWrite) return undefined
    return () => onjoin(source.opener)
  }

  const sameHost = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()
  function agentFor(machine: Machine): SyncAgent | undefined {
    return snapshot.agents?.find((agent) => agent.host.toLowerCase() === machine.host.toLowerCase())
  }
  function lastReport(machine: Machine): number {
    return Math.max(0, ...agentGroups(machine).map((group) => group.scannedAt || group.lastSeen))
  }
  function lastSeen(machine: Machine): string {
    const at = lastReport(machine)
    return at ? agoLabel(at) : 'No report yet'
  }
  function agentTone(agent: SyncAgent): 'online' | 'paused' | 'offline' {
    if (agent.paused) return 'paused'
    return agentOnline(agent, Date.now()) ? 'online' : 'offline'
  }
  function stateLabel(machine: Machine): string {
    return ({ current: 'Inventory current', stale: 'Scan is out of date', partial: 'Scan needs attention', empty: 'No agent inventory' })[machineStatus(machine)]
  }
  function agentState(agent: SyncAgent): string {
    if (agent.paused) return 'Sync paused'
    return agentOnline(agent, Date.now()) ? 'Sync agent online' : 'Sync agent offline'
  }
  function agentSeen(agent: SyncAgent): string {
    return formatWhen(agent.lastSeen, timeZone, dateFormat)
  }
  function lastUpdate(machine: Machine): SyncJob | undefined {
    const agent = agentFor(machine)
    if (!agent) return
    return updateJobFor(snapshot.updateJobs ?? snapshot.jobs, agent.id)
  }
  // refused, when given, takes a refusal it can answer itself (true) instead of it being shown as an error.
  async function run(key: string, fn: () => Promise<SyncState>, refused?: (error: unknown) => boolean): Promise<SyncState | false> {
    if (busy) return false
    busy = key
    settingsLine = null
    try {
      const answer = await fn()
      onupdate(answer)
      return answer
    } catch (error) {
      if (refused?.(error)) return false
      if (settingsHost) settingsLine = { text: error instanceof Error ? error.message : String(error), bad: true }
      onerror(error)
      return false
    } finally {
      busy = ''
    }
  }
  // What is left on the machine comes with a command to run there, so its notice stays until it is dismissed.
  function noticeRemoved(text: string, answer: SyncState) { onnotice(text, undefined, undefined, !!answer.message) }
  function pause(agent: SyncAgent) {
    return run(`pause-${agent.id}`, () => controlSyncAgent(agent.id, agent.paused ? 'resume' : 'pause'))
  }
  function closeMenu(event: MouseEvent) {
    (event.currentTarget as HTMLElement | null)?.closest('details')?.removeAttribute('open')
  }
  function closeMenus() {
    document.querySelectorAll<HTMLDetailsElement>('details.sync-menu[open]').forEach((menu) => menu.removeAttribute('open'))
  }
  // A right-click anywhere on a machine's row opens the same options menu as its ⋯ button.
  function cardContextMenu(event: MouseEvent) {
    if ((event.target as HTMLElement).closest('details.sync-menu, dialog')) return
    const menu = (event.currentTarget as HTMLElement).querySelector<HTMLDetailsElement>('details.sync-menu')
    if (!menu) return
    event.preventDefault()
    closeMenus()
    menu.open = true
    void tick().then(() => menu.querySelector<HTMLElement>('[role=menuitem]:not([disabled])')?.focus())
  }
  async function updateAgent(agent: SyncAgent, version: string = agentUpdateTarget(agent)) {
    if (await run(`update-${agent.id}`, () => updateSyncAgent(agent.id, version))) {
      const switching = (version === 'dev') !== (agent.version === 'dev')
      const target = version === 'dev' ? 'the development build' : 'the latest release'
      onnotice(`${switching ? 'Switch' : 'Update'} to ${target} queued for ${agent.host}.`, undefined, { label: 'View progress', run: () => showUpdateProgress(agent.id) })
      await showUpdateProgress(agent.id)
    }
  }
  async function cancelUpdate(job: SyncJob) {
    const host = machineOf(job)?.host
    if (await run(`cancel-${job.id}`, () => controlSyncJob(job.id, 'cancel'))) {
      onnotice(`Update cancelled for ${host ?? 'the machine'}. It stays on its current build.`, undefined, { label: 'View progress', run: () => showUpdateProgress(job.agentId) })
    }
  }
  function machineOf(job: SyncJob): Machine | undefined {
    return machines.find(machine => agentFor(machine)?.id === job.agentId)
  }
  function openReview(agent: SyncAgent, initial: 'dev' | 'latest') {
    settingsHost = ''
    review = { agentId: agent.id, initial }
  }
  // The settings close before the confirmation opens, and the selection is
  // what the dialog derives from, so the machine is read before it is cleared.
  function forgetFromSettings() {
    const machine = settingsMachine
    settingsHost = ''
    if (machine) askForgetMachine(machine)
  }
  function revokeFromSettings() {
    const agent = settingsMachine && agentFor(settingsMachine)
    settingsHost = ''
    if (agent) askRevoke(agent)
  }
  function forgetScopeFromSettings(group: SyncEnvironment) {
    const machine = settingsMachine
    settingsHost = ''
    if (machine) askForgetGroup(group, machine)
  }
  function confirmReview(version: string) {
    const agent = reviewAgent
    review = null
    if (agent) void updateAgent(agent, version)
  }
  async function toggleAutoUpdate(agent: SyncAgent, enabled: boolean) {
    if (await run(`auto-update-${agent.id}`, () => controlSyncAgent(agent.id, enabled ? 'auto-update-on' : 'auto-update-off'))) {
      const text = enabled
        ? `Automatic updates enabled for ${agent.host}. The controller will move it to the latest ${agentUpdateTarget(agent) === 'dev' ? 'dev' : 'release'} build and verify it before reporting back.`
        : `Automatic updates disabled for ${agent.host}. Manual updates still work.`
      if (settingsHost) settingsLine = { text, bad: false }
      onnotice(text)
    }
  }
  function askForgetMachine(machine: Machine) {
    const body = REMOVE_MACHINE_BODY
    confirm = {
      title: `Remove ${machine.host}?`,
      body: agentFor(machine)?.legacyToken ? `${body} ${REMOVE_TOKEN_NOTE}` : body,
      confirmLabel: 'Remove machine',
      danger: true,
      action: async () => { const answer = await run(`forget-${machine.host}`, () => forgetMachine(machine.host), (error) => askLoseCopies(machine.host, error, () => forgetMachine(machine.host, true))); if (answer) noticeRemoved(removedMachine(machine.host, answer), answer) },
    }
  }
  // Removing a machine takes its VMs with it. The controller refuses while one holds a copy's work, and names it.
  function askLoseCopies(host: string, error: unknown, removeAnyway: () => Promise<SyncState>): boolean {
    if (!(error instanceof ApiError) || error.code !== 'copy_not_brought') return false
    confirm = {
      title: `Remove ${host} and lose its work?`,
      body: `${error.message} It cannot be undone.`,
      confirmLabel: 'Remove and lose its work',
      danger: true,
      action: async () => { const answer = await run(`forget-${host}`, removeAnyway); if (answer) noticeRemoved(withLeftOver(`Removed ${host}, and the work in its microVMs.`, answer), answer) },
    }
    return true
  }
  function askForgetGroup(group: SyncEnvironment, machine: Machine) {
    confirm = {
      title: `Forget ${groupLabel(group)} on ${machine.host}?`,
      body: 'This removes this agent report and its saved sync reference. Installed files and library entries stay. A machine that is still connected reports it again at its next scan, within about a minute.',
      confirmLabel: 'Forget install location',
      danger: true,
      action: async () => { if (await run(`forget-${group.id}`, () => forgetEnvironment(group.id))) onnotice(`Forgot ${groupLabel(group)}. Installed files are unchanged.`) },
    }
  }
  async function rebuildTemplate(id: string, host: string) {
    if (await run(`template-${id}`, () => controlSyncAgent(id, 'template'))) onnotice(`${host} is making its template again. It takes several minutes; this card says when it is done.`)
  }
  async function changeVMLimits(id: string, host: string, limits: VMLimits): Promise<boolean> {
    if (!await run(`limits-${id}`, () => setVMLimits(id, limits))) return false
    // The machine reports them within seconds; the card says them now.
    health = { ...health, machines: health.machines.map(item => item.agentId === id && item.capabilities?.vmHost ? { ...item, capabilities: { ...item.capabilities, vmHost: { ...item.capabilities.vmHost, ...limits } } } : item) }
    onnotice(`Changed the VM limits on ${host}.`)
    return true
  }
  async function startVM(vm: { id: string; name: string }, host: string) {
    if (await run(`start-${vm.id}`, () => controlSyncAgent(vm.id, 'start'))) onnotice(`Started ${vm.name} on ${host} again.`)
  }
  function askDestroyVM(vm: { id: string; name: string; kept?: { because: string } }, host: string) {
    const title = `Destroy ${vm.name} on ${host}?`
    // What still runs there is read while the question is up, and said in it.
    if (!vm.kept) void terminalSessions(AbortSignal.timeout(10000)).then(list => {
      const running = runningOnMachine(list, vm.id)
      if (running && confirm?.title === title) confirm.body = `${running === 1 ? '1 session is' : `${running} sessions are`} running in it and will end. ${confirm.body}`
    }).catch(() => { /* the question stands without the count */ })
    confirm = {
      title,
      body: `This deletes the VM's disk on ${host}. Work on it that was not pushed is lost, and it cannot be undone.${vm.kept?.because ? ` reet kept it because: ${vm.kept.because}` : ''}`,
      confirmLabel: 'Destroy VM',
      danger: true,
      action: async () => { if (await run(`destroy-${vm.id}`, () => controlSyncAgent(vm.id, 'destroy'), (error) => askLoseWork(vm, host, error))) onnotice(`Destroyed ${vm.name} on ${host}.`) },
    }
  }
  // A copied VM whose work a bring failed to bring back can still be destroyed, by an explicit choice that names what is lost.
  function askLoseWork(vm: { id: string; name: string }, host: string, error: unknown): boolean {
    const folder = error instanceof ApiError && error.code === 'copy_bring_failed' && typeof error.body.folder === 'string' ? error.body.folder : ''
    if (!folder) return false
    confirm = {
      title: `Destroy ${vm.name} and lose its work?`,
      body: `${(error as ApiError).message} Destroying ${vm.name} now loses the work in it that never came back to ${folder}. It cannot be undone.`,
      confirmLabel: 'Destroy and lose its work',
      danger: true,
      action: async () => { if (await run(`destroy-${vm.id}`, () => controlSyncAgent(vm.id, 'destroy', true))) onnotice(`Destroyed ${vm.name} on ${host}, and the work that never came back to ${folder}.`) },
    }
    return true
  }
  function askRevoke(agent: SyncAgent) {
    confirm = {
      title: `Revoke live access for ${agent.host}?`,
      body: "This closes private access and prevents new terminal authorization and sync jobs. Independent local tmux shells keep running. A running sync operation may finish; installed files remain. Its projects' variables are deleted on the machine if it answers.",
      confirmLabel: 'Revoke enrolment',
      danger: true,
      action: async () => { const answer = await run(`revoke-${agent.id}`, () => controlSyncAgent(agent.id, 'revoke'), (error) => askLoseCopies(agent.host, error, () => controlSyncAgent(agent.id, 'revoke', true))); if (answer) noticeRemoved(withLeftOver(`${agent.host} is no longer enrolled.`, answer), answer) },
    }
  }
  // The open row can itself be the one that moves: it then loses the focus inside it and its panel's scroll, and the
  // browser, which keeps the page on a row, follows another one and takes the form off the screen. So all three are given
  // back when the order changes. Last in the script: it runs at once and reads what is declared above.
  let drawn = ''
  $effect.pre(() => {
    const now = shownMachines.map(machine => machine.host).join('\n')
    if (now === drawn) return
    drawn = now
    const stay = held?.asked === asked // not after their own change of search, status or sort: they are looking at that. Read now, `held` catches up with it
    const focused = document.activeElement
    const panel = list?.querySelector('.split-detail .panel'), scrolled = panel?.scrollTop ?? 0, box = panel?.getBoundingClientRect()
    queueMicrotask(() => {
      if (panel && scrolled && !panel.scrollTop) panel.scrollTop = scrolled // only a reset: the browser keeps the place itself when something is added above
      const by = stay && panel?.isConnected && box!.top < innerHeight && box!.bottom > 0 ? panel.getBoundingClientRect().top - box!.top : 0
      if (Math.abs(by) >= 1) scrollBy({ top: by, behavior: 'instant' })
      if (document.activeElement === document.body && focused instanceof HTMLElement && list?.contains(focused)) focused.focus({ preventScroll: true })
    })
  })
</script>

<svelte:window onclick={(event) => { if (!(event.target as Element | null)?.closest('.sync-menu')) closeMenus() }} onkeydowncapture={(event) => slashKey(event, search)} onkeydown={pageKeys} />

{#snippet controllerStorage()}
  {#if health.controllerStorage}
    {@const storage = health.controllerStorage}
    <FilesystemHealth title="Reet controller storage" rows={storage.filesystems} scope={storage.scope}
      seenAt={storage.at} current={healthNow-storage.at<=90000} now={healthNow} />
  {/if}
{/snippet}

<section class="fleet" aria-label="Machines">
  <!-- The controller's own disk is said first only when it is running out; otherwise it waits below the machines. -->
  {#if storagePressed}{@render controllerStorage()}{/if}
  {#if machines.length}
    <p class="summary"><span class="fleet-count" role="status">{fleetCount}</span>{#if fleetCounts.attention}<span class="look">{fleetCounts.attention} {fleetCounts.attention === 1 ? 'needs' : 'need'} a look</span>{/if}{#if fleetCounts.working}<span>{fleetCounts.working} working</span>{/if}{#if updated}<span class="updated" title="This page refreshes itself">Updated {updated}</span>{/if}</p>
  {/if}
  {#if machines.length > 1}
    <div class="fleet-tools">
      <label class="fleet-search"><Icon name="search" size={18} />
        <input type="search" bind:this={search} bind:value={view.q} placeholder="Search machines or skills" aria-label="Search machines" />
      </label>
      <div class="chips" role="group" aria-label="Show" data-floating-clearance="avoid">
        <button type="button" class="chip" aria-pressed={view.show === 'all'} onclick={() => (view.show = 'all')}>All <small>{machines.length}</small></button>
        {#each SHOWS as [key, text] (key)}
          {#if fleetCounts[key] || view.show === key}<button type="button" class="chip" aria-pressed={view.show === key} onclick={() => (view.show = view.show === key ? 'all' : key)}>{text} <small>{fleetCounts[key]}</small></button>{/if}
        {/each}
      </div>
      <div class="tools-end" data-floating-clearance="avoid">
        <ToolMenu label="View" icon="sliders" count={Number(view.sort !== FIRST_VIEW.sort) + Number(view.rows !== FIRST_VIEW.rows)}>
          <ToolChoice label="Sort by" options={SORTS} bind:value={view.sort} />
          <ToolChoice label="Rows" options={ROWS} bind:value={view.rows} />
          <p class="keys"><kbd>/</kbd> search, <kbd>↑</kbd> <kbd>↓</kbd> move, <kbd>Enter</kbd> open, <kbd>Esc</kbd> close</p>
        </ToolMenu>
        {#if canWrite}<button type="button" class="btn pick-mode" aria-pressed={selecting} onclick={() => (selecting ? endSelecting() : (selecting = true))}>Select</button>{/if}
      </div>
    </div>
  {/if}
  {#if selecting}<label class="pick-all"><input type="checkbox" checked={ticked.length > 0 && ticked.length === shownMachines.length} indeterminate={ticked.length > 0 && ticked.length < shownMachines.length}
    onchange={(event) => (selected = event.currentTarget.checked ? shownMachines.map(machine => machine.host) : [])} />Select all {shownMachines.length}</label>{/if}
  {#if legacyCount > 1}
    <div class="legacy-note" data-legacy-note>
      <p class="legacy-line"><span class="mark" aria-hidden="true">!</span><span>{legacyCount} machines were enrolled with a personal API token.</span></p>
      <p class="legacy-why">A personal API token can do most of what your account can and never expires.</p>
      <details class="legacy-how">
        <summary>How to change this</summary>
        <p>On each machine run this with a new enrolment code, then revoke the token that machine used, under Account.</p>
        <pre class="legacy-cmd">{reenrolCommand()}</pre>
        <p class="legacy-hint">It keeps the machine's settings and asks for the code.</p>
      </details>
    </div>
  {/if}
  {#if shownMachines.length}
    <div class="split">
      <div class="machine-list" class:compact={view.rows === 'compact' && machines.length > 1} class:no-terminals={!terminalAccess} class:with-vms={shownMachines.some(machine => vmPlaces(agentFor(machine)))} bind:this={list}>
        {#each shownMachines as machine (machine.host)}
          {@const enrolled = agentFor(machine)}
          {@const locked = isLocked(enrolled)}
          {@const open = sameHost(openHost, machine.host)}
          {@const rowId = `machine-${encodeURIComponent(machine.host)}`}
          {@const skillReport = enrolled ? skills?.machines.find(report => report.agentId === enrolled.id) : undefined}
          {@const sync = machineSkillStatus(machine, skills, locked ? 'Skills wait until it is unlocked there.' : '', enrolled?.id ?? null, enrolled?.skillPolicy)}
          {@const reason = enrolled ? agentReadiness(enrolled.id) : ''}
          {@const notes = rowNotes(machine, enrolled)}
          {@const meters = figures(enrolled)}
          {@const lastKnown = !healthFresh(readingFor(enrolled), healthNow)}
          <article class="machine" class:open class:ticked={selected.includes(machine.host)} class:just-added={sameHost(highlight, machine.host)} aria-labelledby={rowId} oncontextmenu={cardContextMenu}
            onfocusin={() => { if (open) hold(machine.host) }} onpointerdown={() => { if (open) hold(machine.host) }}>
            <!-- Opening a machine can move the rows, so the second half of a double-click may be on another machine's button. -->
            <header class="machine-head" class:picking={selecting} onclickcapture={(event) => { if (event.detail > 1 && !(event.target as Element).closest('.pick')) { event.preventDefault(); event.stopPropagation() } }}>
              {#if selecting}<label class="pick"><input type="checkbox" bind:group={selected} value={machine.host} aria-label={`Select ${machine.host}`} /></label>{/if}
              {#if locked}<span class="mark head-mark" aria-hidden="true">!</span>{:else}<span class="dot {enrolled ? agentTone(enrolled) : 'empty'}" aria-hidden="true"></span>{/if}
              <div class="who">
                <h3 id={rowId} title={machine.host}><button type="button" class="name" data-row={machine.host} aria-expanded={open} aria-controls={open ? `${rowId}-detail` : undefined} onclick={() => press(machine.host, open)}>{machine.host}</button></h3>
                {#if sameHost(highlight, machine.host)}<p class="added-note">Just added. Review its skill settings under Skills.</p>
                {:else}<p class="sub">{[system(machine), `${machine.skillCount} ${machine.skillCount === 1 ? 'skill' : 'skills'}`, view.sort === 'seen' ? lastSeen(machine) : ''].filter(Boolean).join(' · ')}</p>{/if}
              </div>
              <div class="status {sync.tone}">
                <p class="status-line">{#if sync.tone === 'working'}<span class="sync-pulse" aria-hidden="true"></span>{/if}<strong>{sync.label}</strong>
                  {#if locked && enrolled}<span class="badge" title={lockedAt(enrolled) ? formatWhen(lockedAt(enrolled)! * 1000, timeZone, dateFormat) : undefined}>{lockedStatus(lockedAt(enrolled), (at) => agoLabel(at))}</span>{/if}
                </p>
                {#if notes.length}<p class="notes" class:warn={!!pressure(enrolled)}>{#each notes as note (note)}<span>{note}</span>{/each}</p>
                {:else if sync.tone === 'attention' || sync.tone === 'setup' && !locked}<p class="notes">{sync.label === 'Skill sync failed' && skillReport?.failed.length ? skillReport.failed.map(item => item.name).join(', ') : sync.detail}</p>{/if}
              </div>
              {#if meters.length}
                <dl class="meters" class:last-known={lastKnown} title={lastKnown ? 'Last known' : undefined}>
                  {#each meters as figure (figure.name)}<div class:high={figure.high}><dt aria-label={figure.name}>{figure.label}</dt><dd>{figure.text}</dd><span class="bar" aria-hidden="true"><i style:width={`${figure.used}%`}></i></span></div>{/each}
                </dl>
              {/if}
              {#if terminalAccess && enrolled && !open}
                <!-- One set of these per machine: an open one has them in its detail, with their names. -->
                <div class="quick" data-floating-clearance="avoid">
                  {#if locked}<button class="btn" type="button" disabled aria-describedby={`${rowId}-why`} title="Open terminal"><Icon name="terminal" size={18} /><span class="vh">Open terminal</span></button>{:else}<a class="btn" href={openTerminalHref(enrolled.id)} title="Open terminal"><Icon name="terminal" size={18} /><span class="vh">Open terminal</span></a>{/if}
                  <button class="btn" type="button" data-start={enrolled.id} disabled={!!reason} aria-describedby={locked || reason ? `${rowId}-why` : undefined} title={reason && !locked ? reason : 'Start an agent'} onclick={(event) => void beginStart(enrolled.id, event.currentTarget)}><Icon name="agent" size={18} /><span class="vh">Start an agent</span></button>
                  {#if locked || reason}<span class="vh" id={`${rowId}-why`}><Sentence text={locked ? LOCKED_SENTENCE : reason} /></span>{/if}
                </div>
              {/if}
              <details class="sync-menu" data-floating-clearance="avoid">
                <summary aria-label={`More options for ${machine.host}`} title="More options"><Icon name="more" size={18} /></summary>
                <div class="sync-menu-panel" role="menu">
                  <a role="menuitem" href="/skills">Manage library skills</a>
                  <button type="button" role="menuitem" onclick={(event) => { closeMenu(event); commandsFor = machine }}>Commands…</button>
                  {#if canWrite}<button type="button" role="menuitem" onclick={(event) => { closeMenu(event); settingsHost = machine.host }}>Settings…</button>{/if}
                </div>
              </details>
            </header>
            {#if open}
              <SplitDetail id={`${rowId}-detail`} title={machine.host} onclose={closeMachine}>
                <MachineDetail {machine} agent={enrolled} status={sync} report={skillReport} reading={readingFor(enrolled)} now={healthNow}
                  vms={enrolled ? vmsOf(snapshot.vms, enrolled.id, Date.now() - OFFLINE_AFTER_MS) : []} releases={snapshot.releases} job={lastUpdate(machine)}
                  {locked} running={locked && enrolled ? runningLine(runningOnMachine(liveSessions, enrolled.id)) : ''} {reason} {legacyCount}
                  {canWrite} {accounts} {terminalAccess} {busy} {timeZone} {dateFormat} bind:tab
                  onstart={(opener) => { if (enrolled) void beginStart(enrolled.id, opener) }}
                  onsettings={() => (settingsHost = machine.host)}
                  oncommands={() => (commandsFor = machine)}
                  oncleanup={(opener) => { if (enrolled) cleanup = { agent: enrolled.id, host: machine.host, opener } }}
                  onrebuild={() => { if (enrolled) void rebuildTemplate(enrolled.id, enrolled.host) }}
                  onlimits={async (limits) => !!enrolled && changeVMLimits(enrolled.id, enrolled.host, limits)}
                  onstartvm={(vm) => void startVM(vm, machine.host)}
                  ondestroyvm={(vm) => askDestroyVM(vm, machine.host)}
                  onreview={() => { if (enrolled) openReview(enrolled, enrolled.version === 'dev' ? 'dev' : 'latest') }}
                  oncancel={() => { const update = lastUpdate(machine); if (update) void cancelUpdate(update) }}
                  onjoin={onjoin && accounts && canWrite ? (opener) => onjoin(opener, machine.host) : undefined}
                  onpolicy={() => { void getSyncState().then(onupdate).catch(onerror) }}
                  oncopy={oncopy && enrolled && !locked ? group => { if (sameHost(group.host, enrolled.host)) oncopy?.(group.id) } : undefined} />
              </SplitDetail>
            {/if}
          </article>
        {/each}
      </div>
    </div>
  {:else if machines.length}
    <div class="fleet-empty">
      <p>{view.q.trim() ? `No machine here matches “${view.q}”.` : 'No machine matches that status.'}</p>
      <button type="button" class="btn" bind:this={clear} onclick={clearFilters}>Clear filters</button>
    </div>
  {/if}
  {#if !storagePressed}{@render controllerStorage()}{/if}
</section>

{#if selecting && canWrite}
  <BulkBar count={ticked.length} label="Selected machines">
    <button type="button" class="btn" disabled={!updatable.length || !!busy} title={ticked.length && !updatable.length ? 'No update is waiting for these machines' : undefined} onclick={askUpdateAll}>Update reet</button>
    {#if pausable.length || !resumable.length}<button type="button" class="btn" disabled={!pausable.length || !!busy} onclick={() => each(pausable, where => `Sync paused on ${where}.`, agent => controlSyncAgent(agent.id, 'pause'))}>Pause sync</button>{/if}
    {#if resumable.length}<button type="button" class="btn" disabled={!!busy} onclick={() => each(resumable, where => `Sync resumed on ${where}.`, agent => controlSyncAgent(agent.id, 'resume'))}>Resume sync</button>{/if}
    <button type="button" class="btn" disabled={!manual.length || !!busy} onclick={() => each(manual, where => `Automatic updates are on for ${where}.`, agent => controlSyncAgent(agent.id, 'auto-update-on'))}>Turn on automatic updates</button>
    <button type="button" class="btn quiet" onclick={endSelecting}>Cancel</button>
  </BulkBar>
{/if}
{#if cleanup}<DiskCleanupReview health={health.machines.find(item => item.agentId === cleanup?.agent)} now={health.serverNow + healthElapsed} agent={cleanup.agent} host={cleanup.host} {timeZone} {dateFormat} onclose={closeCleanup} />{/if}

{#if startAgent && terminalAccess && terminals}<StartAgentDialog machines={terminals} snapshot={snapshot.machines ?? []} projects={folderProjects} initialAgent={startAgent.agent} again={startAgent.again} opener={startAgent.opener} {onworkorder} onstarted={agentStarted} onleavefailed={agentLeaveFailed} onaddmachine={addFromStart(startAgent)} {onsignedout} onclose={() => void startClosed()} />{/if}

{#if commandsFor}
  <MachineCommands
    machine={commandsFor.host}
    {site}
    enrolled={!!agentFor(commandsFor)}
    agentStatus={agentFor(commandsFor) ? `${agentState(agentFor(commandsFor)!)} · reet ${agentBuild(agentFor(commandsFor)!)} · last seen ${agentSeen(agentFor(commandsFor)!)}` : ''}
    onclose={() => (commandsFor = null)}
  />
{/if}

{#if settingsMachine}
  {@const enrolled = agentFor(settingsMachine)}
  <MachineSettings
    machine={settingsMachine}
    agent={enrolled}
    terminal={terminals?.find((item) => sameHost(item.host, settingsMachine.host))}
    releases={snapshot.releases}
    busy={!!busy}
    line={settingsLine}
    onautoupdate={(enabled) => { if (enrolled) void toggleAutoUpdate(enrolled, enabled) }}
    onpause={() => { if (enrolled) void pause(enrolled) }}
    onswitch={() => { if (enrolled) openReview(enrolled, enrolled.version === 'dev' ? 'latest' : 'dev') }}
    onrevoke={revokeFromSettings}
    onforget={forgetFromSettings}
    onforgetscope={forgetScopeFromSettings}
    onclose={() => { settingsHost = ''; settingsLine = null }}
  />
{/if}

{#if review && reviewAgent}
  <UpdateReview agent={reviewAgent} releases={snapshot.releases} initial={review.initial} onconfirm={confirmReview} oncancel={() => (review = null)} />
{/if}

{#if confirm}
  <ConfirmDialog
    title={confirm.title}
    body={confirm.body}
    details={confirm.details}
    confirmLabel={confirm.confirmLabel}
    danger={confirm.danger}
    onconfirm={() => { const action = confirm?.action; confirm = null; void action?.() }}
    oncancel={() => (confirm = null)}
  />
{/if}

<style>
  .fleet { display: grid; gap: 12px; margin: 0; }
  .fleet > :global(*) { min-width: 0; }
  .summary { display: flex; flex-wrap: wrap; align-items: baseline; margin: 0; color: var(--muted); font-size: 0.9375rem; font-variant-numeric: tabular-nums; }
  .summary span + span:not(.updated)::before { content: '·'; margin: 0 8px; color: var(--muted); font-weight: 400; }
  .fleet-count { color: var(--ink); font-weight: 600; }
  .look { color: var(--bad); font-weight: 600; }
  .updated { margin-left: auto; font-size: 0.875rem; }

  .fleet-tools { display: flex; align-items: center; flex-wrap: wrap; gap: 10px 12px; }
  .fleet-search { position: relative; flex: 1 1 240px; max-width: 420px; display: grid; }
  .fleet-search :global(svg) { position: absolute; left: 12px; top: 50%; transform: translateY(-50%); color: var(--muted); pointer-events: none; }
  .fleet-search input { width: 100%; padding-left: 38px; }
  .chips { display: flex; flex-wrap: wrap; gap: 4px; }
  .chip { min-height: 40px; padding: 0 12px; border: 1px solid transparent; border-radius: 8px; background: none; color: var(--muted); font-size: 0.875rem; font-weight: 500; cursor: pointer; }
  .chip small { font: 400 0.875rem var(--mono); font-variant-numeric: tabular-nums; }
  .chip:hover { color: var(--ink); background: var(--bg-sunk); }
  .chip[aria-pressed='true'] { color: var(--accent-text); background: var(--tint); font-weight: 600; }
  .tools-end { display: flex; gap: 8px; margin-left: auto; }
  .pick-mode { padding: 0 12px; color: var(--muted); font-size: 0.875rem; }
  .pick-mode[aria-pressed='true'] { color: var(--ink); border-color: var(--accent); background: var(--tint); }
  .pick-all { display: flex; align-items: center; gap: 12px; min-height: 40px; padding-left: 17px; font-size: 0.875rem; font-weight: 500; cursor: pointer; }
  .pick-all input { width: 18px; height: 18px; margin: 0; }
  .keys { margin: 0; padding-top: 12px; border-top: 1px solid var(--line); color: var(--muted); font-size: 0.875rem; line-height: 1.7; }
  .keys kbd { padding: 1px 5px; border: 1px solid var(--line-strong); border-radius: 4px; background: var(--bg); color: var(--ink); font-size: 0.875rem; }
  @media (pointer: coarse), (max-width: 650px) { .keys { display: none; } }
  .fleet-empty { padding: 32px 24px; border: 1px dashed var(--line-strong); border-radius: 12px; text-align: center; }
  .fleet-empty p { margin: 0 0 12px; color: var(--muted); }

  .machine-list { border: 1px solid var(--line); border-radius: 12px; background: var(--card); }
  .machine { min-width: 0; scroll-margin: 24px 0 120px; }
  .machine + .machine { border-top: 1px solid var(--line-soft); }
  .machine:first-child, .machine:first-child .machine-head { border-top-left-radius: 11px; border-top-right-radius: 11px; }
  .machine:last-child { border-bottom-left-radius: 11px; border-bottom-right-radius: 11px; }
  .machine.open { background: var(--bg-sunk); }
  .machine.ticked { background: var(--accent-wash); }
  .machine.just-added { animation: just-added 6s ease-out; }
  @keyframes just-added { from { background: color-mix(in srgb, var(--good) 22%, var(--card)); } }

  /* The whole row opens the machine: its name's button covers it, and the row's own controls sit above that. */
  .machine-head {
    position: relative; display: grid; align-items: center; gap: 0 14px; min-height: 68px; padding: 10px 12px 10px 16px;
    grid-template-columns: 20px minmax(0, 1fr) minmax(0, 1.15fr) 186px 84px 40px;
    grid-template-areas: 'dot who status meters quick menu';
  }
  .no-terminals .machine-head { grid-template-columns: 20px minmax(0, 1fr) minmax(0, 1.15fr) 186px 40px; grid-template-areas: 'dot who status meters menu'; }
  .machine-head.picking { padding-left: 52px; }
  .machine-head:has(.name:hover) { background: color-mix(in srgb, var(--bg-sunk) 60%, transparent); }
  .pick { position: absolute; left: 4px; top: 50%; transform: translateY(-50%); z-index: 1; display: grid; place-items: center; width: 44px; height: 44px; cursor: pointer; }
  .pick input { width: 18px; height: 18px; margin: 0; }
  .dot { grid-area: dot; justify-self: center; width: 9px; height: 9px; border-radius: 50%; background: var(--muted); }
  .dot.online { background: var(--good); }
  .dot.paused { background: var(--warn); }
  .dot.offline { background: transparent; border: 2px solid var(--muted); }
  .dot.empty { background: var(--line-strong); }
  .mark { flex: none; width: 20px; height: 20px; display: grid; place-items: center; border: 1px solid currentColor; border-radius: 50%; font-size: 0.875rem; font-weight: 700; }
  .head-mark { grid-area: dot; color: var(--muted); }
  .who { grid-area: who; min-width: 0; }
  h3 { margin: 0; font: 600 1.125rem/1.25 var(--serif); letter-spacing: -0.01em; }
  .name { display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; padding: 0; border: 0; background: none; font: inherit; letter-spacing: inherit; text-align: left; overflow-wrap: anywhere; cursor: pointer; }
  .name::after { content: ''; position: absolute; inset: 0; border-radius: inherit; }
  .name:focus-visible { outline: none; }
  .name:focus-visible::after { outline: 2px solid var(--focus); outline-offset: -2px; border-radius: 8px; }
  .open .name { color: var(--accent-text); }
  .sub, .notes { margin: 0; color: var(--muted); font-size: 0.875rem; line-height: 1.4; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .added-note { margin: 0; color: var(--good); font-size: 0.875rem; font-weight: 600; }

  /* One status, said once: the label carries colour only when something needs a person. Healthy rows stay calm. */
  .status { grid-area: status; min-width: 0; }
  .status-line { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 8px; margin: 0; font-size: 0.9375rem; line-height: 1.4; overflow-wrap: anywhere; }
  .status-line strong { font-weight: 500; }
  .status.attention strong { color: var(--bad); font-weight: 600; }
  .status.synced strong, .status.setup strong { color: var(--muted); }
  .notes { display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .notes span + span::before { content: '·'; margin: 0 6px; }
  .notes.warn { color: var(--warn); font-weight: 500; }
  .badge { padding: 2px 8px; border: 1px solid var(--line); border-radius: 6px; color: var(--muted); font-size: 0.875rem; }
  .sync-pulse { width: 9px; height: 9px; border-radius: 50%; flex: none; background: var(--info); animation: sync-pulse 1.4s ease-in-out infinite; }
  @keyframes sync-pulse { 50% { opacity: 0.35; } }

  .meters { grid-area: meters; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; margin: 0; font-size: 0.875rem; line-height: 1.35; font-variant-numeric: tabular-nums; }
  /* Every row keeps the same columns, a machine with no VMs too. */
  .with-vms .meters { grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; }
  .meters dd { white-space: nowrap; }
  .meters dt { color: var(--muted); }
  .meters dd { margin: 0; color: var(--ink); font-weight: 500; }
  .bar { display: block; height: 3px; margin-top: 4px; border-radius: 999px; background: var(--line); overflow: hidden; }
  .bar i { display: block; height: 100%; background: var(--muted); }
  .high dd { color: var(--warn); font-weight: 600; }
  .high .bar i { background: var(--warn); }
  .last-known dd { color: var(--muted); }

  .quick { grid-area: quick; position: relative; z-index: 1; display: flex; gap: 4px; }
  .quick .btn { width: 40px; min-height: 40px; padding: 0; border-color: transparent; background: none; color: var(--muted); }
  .quick .btn:hover:not(:disabled) { color: var(--ink); border-color: var(--line-strong); background: var(--card); }
  .sync-menu { grid-area: menu; position: relative; z-index: 1; }
  .sync-menu[open] { z-index: 21; }
  .sync-menu > summary { list-style: none; display: grid; place-items: center; width: 40px; height: 40px; border: 1px solid transparent; border-radius: 8px; color: var(--muted); cursor: pointer; }
  .sync-menu > summary::-webkit-details-marker { display: none; }
  .sync-menu > summary:hover, .sync-menu[open] > summary { color: var(--ink); border-color: var(--line-strong); background: var(--card); }
  .sync-menu-panel { position: absolute; z-index: 20; right: 0; top: calc(100% + 6px); display: grid; min-width: 214px; padding: 6px; border: 1px solid var(--line-strong); border-radius: 8px; background: var(--card-raised); box-shadow: var(--shadow); }
  .sync-menu-panel a, .sync-menu-panel button { display: block; width: 100%; padding: 8px 10px; border: 0; border-radius: 6px; background: transparent; color: var(--ink); font: inherit; font-size: 0.875rem; text-align: left; text-decoration: none; cursor: pointer; }
  .sync-menu-panel a:hover, .sync-menu-panel button:hover { background: var(--tint); }

  .compact .machine-head { min-height: 48px; padding-block: 4px; }
  .compact .sub, .compact .bar { display: none; }
  .compact .status { display: flex; flex-wrap: wrap; gap: 0 10px; align-items: baseline; }
  .compact .notes { -webkit-line-clamp: 1; line-clamp: 1; }

  .legacy-note { display: grid; gap: 6px; font-size: 0.875rem; line-height: 1.5; }
  .legacy-line { margin: 0; display: flex; gap: 8px; align-items: flex-start; color: var(--warn); font-weight: 500; }
  .legacy-cmd { margin: 0 0 10px; padding: 10px 12px; background: var(--bg); border: 1px solid var(--line); border-radius: 8px; font: 0.875rem/1.6 var(--mono); white-space: pre-wrap; overflow-wrap: anywhere; color: var(--ink); }
  .legacy-hint { margin: -4px 0 10px; color: var(--muted); }
  .legacy-why { margin: 0; color: var(--muted); }
  .legacy-how > summary { cursor: pointer; display: list-item; padding: 6px 0; color: var(--muted); }
  .legacy-how > p { margin: 6px 0 10px; color: var(--muted); overflow-wrap: anywhere; }

  /* Beside its panel on a laptop the list is about 700 px: the figures stand closer and the status has the room. */
  @media (min-width: 1200px) and (max-width: 1360px) {
    .split:has(:global(.split-detail)) .machine-head { grid-template-columns: 20px minmax(0, 1fr) minmax(0, 1.1fr) 150px 84px 40px; gap: 0 10px; }
    .split:has(:global(.split-detail)) .meters { gap: 8px; }
  }
  /* A tablet or phone: a row's buttons share its first line, which leaves the launcher a gap between rows to rest in. */
  @media (max-width: 860px) {
    .machine-head, .no-terminals .machine-head { grid-template-columns: 20px minmax(0, 1fr) auto 44px; grid-template-areas: 'dot who quick menu' '. status status status' '. meters meters meters'; gap: 2px 10px; padding: 8px 8px 10px 12px; }
    .no-terminals .machine-head { grid-template-areas: 'dot who who menu' '. status status status' '. meters meters meters'; }
    .machine-head.picking { padding-left: 48px; }
    .pick { top: 30px; }
    .meters { max-width: 260px; margin-top: 4px; }
    .quick { justify-self: end; align-self: center; }
    .compact .meters { margin-top: 0; }
  }
  @media (max-width: 760px) {
    .fleet-tools { gap: 8px; }
    .fleet-search { flex: 1 1 140px; max-width: none; }
    .chips { order: 3; flex-basis: 100%; }
    .chip { padding: 0 10px; }
  }
  @media (max-width: 650px) {
    .machine-head, .no-terminals .machine-head { column-gap: 6px; }
    .updated { flex-basis: 100%; margin-left: 0; }
  }
  /* Touch: every control on a row is a finger-sized (44 px) target. */
  @media (pointer: coarse), (max-width: 650px) { .fleet-search input, .chip, .pick-mode { min-height: 44px; } }
  @media (pointer: coarse) {
    .name { margin-block: -11px; border: solid transparent; border-width: 11px 0; }
    .quick .btn { width: 44px; min-height: 44px; }
    .sync-menu > summary { width: 44px; height: 44px; }
    .sync-menu-panel a, .sync-menu-panel button { min-height: 44px; }
    .legacy-how > summary { padding: 12px 0; }
    .machine-head { grid-template-columns: 20px minmax(0, 1fr) minmax(0, 1.15fr) 186px 92px 44px; }
    .no-terminals .machine-head { grid-template-columns: 20px minmax(0, 1fr) minmax(0, 1.15fr) 186px 44px; }
  }
  @media (pointer: coarse) and (max-width: 860px) {
    .machine-head, .no-terminals .machine-head { grid-template-columns: 20px minmax(0, 1fr) auto 44px; }
  }
  @media (prefers-reduced-motion: reduce) {
    .sync-pulse { animation: none; }
    .machine.just-added { animation: none; box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--good) 45%, transparent); }
  }
</style>

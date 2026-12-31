<script lang="ts">
  import Skeleton from './Skeleton.svelte'
  import FeedbackToast from './FeedbackToast.svelte'
  import { onMount, tick } from 'svelte'
  import type { Snippet } from 'svelte'
  import { getBuildInfo, getSyncState, loadSyncSkills, mergeMachines, forgetMachine, listSetupProfiles, type SyncSkills, type SetupProfileSummary, type SyncState, type SyncEnvironment } from './api'
  import CopyButton from './CopyButton.svelte'
  import Icon from './Icon.svelte'
  import ToolMenu from './ToolMenu.svelte'
  import MachineSetup from './MachineSetup.svelte'
  import MachineFleet from './MachineFleet.svelte'
  import AddMachineDialog from './AddMachineDialog.svelte'
  import { sameHost } from './contentReview'
  import { elapsed } from './time'
  import { agentGroups, fleetMachines, inventoryMachines, REMOVE_MACHINE_BODY, removedMachine } from './machines'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import MachineSkillImports from './MachineSkillImports.svelte'
  import { agoLabel } from './time'
  import { formatWhen } from './time'

  let { canWrite, accounts=false, terminalAccess=false, monitorAccess=false, timeZone = '', dateFormat = 'locale', tokenSetup, header, startConnect = false, onworkorder, onsignedout }: { canWrite: boolean; accounts?: boolean; terminalAccess?:boolean;monitorAccess?:boolean;timeZone?: string; dateFormat?: string; tokenSetup?: Snippet; /** The page's own header, given this page's buttons to put in it; without one they sit above the machines. */ header?: Snippet<[Snippet]>; startConnect?: boolean; onworkorder?: (prompt: string, projectId: string) => void; onsignedout?: (e: unknown) => void } = $props()

  let skills = $state<SyncSkills | null>(null)
  let syncState = $state<SyncState>({ environments: [] })
  let machines = $derived(inventoryMachines(syncState.machines ?? []))
  // The cards: an enrolled machine has one whether it has reported an agent or not, so it can be seen and removed.
  let fleet = $derived(fleetMachines(syncState.machines ?? [], syncState.agents))
  let serverMachines = $derived((syncState.machines ?? []).filter((machine) => !fleet.includes(machine)))
  let reportedMachines = $derived(syncState.machines ?? [])
  // A fresh instance reports its own server scan; that is not a machine anyone connected, so it does not count here.
  let profiles = $state<SetupProfileSummary[]>([])
  let loading = $state(true)
  let busy = $state(false)
  let error = $state('')
  let notice = $state('')
  // A link that goes with the notice ("Open it"), when it names something to open.
  let noticeHref = $state('')
  let noticeStays = $state(false)
  let noticeId = $state(0)
  let noticeAction = $state<{ label: string; run: () => void | Promise<void> } | undefined>()
  let actionError = $state('')
  let lastRefresh = $state(0)
  let serverBuild = $state<{ version: string; commit: string } | null>(null)
  let loadGeneration = 0
  // Whether the machines have been read once (the Add a machine dialog says nothing about a name before that), and how the
  // last read ended, so the dialog's own refresh can tell a failed read from a skipped one.
  let loaded = $state(false)
  let loadFailure: unknown = undefined
  let refreshing = false
  let loadedOnce = false
  let fleetSince = $state(0)
  let maintenanceFrom = $state('')
  let maintenanceTo = $state('')
  let machineChange = $state<{ from: string; to?: string } | null>(null)
  // svelte-ignore state_referenced_locally
  let setupOpen = $state(startConnect)
  // Arrived on the Add a machine dialog: the step-by-step panel stays shut behind it until asked for.
  const arrivedForDialog = typeof location !== 'undefined' && location.hash === '#add-machine'
  let setupHost = $state('')
  // The Add a machine dialog, with what opened it, and the machine it just brought in (highlighted for a few seconds).
  let joining = $state<{ opener: HTMLElement | null; reenrol: string } | null>(null)
  let importSource = $state<{ environmentId: string; name: string } | null>(null)
  let justAdded = $state('')
  let justAddedTimer: ReturnType<typeof setTimeout> | undefined
  const initialSetupMode = new URLSearchParams(location.search).get('setup') === 'scratch' ? 'scratch' : 'connect'
  const site = location.origin
  // The machine the page is filtered to (?machine=), cleared when a machine added from the dialog is not the one shown.
  let focusHost = $state(new URLSearchParams(location.search).get('machine') ?? '')
  const focusedMachine = $derived(focusHost ? fleet.find(machine => machine.host.toLowerCase() === focusHost.toLowerCase()) : undefined)
  const visibleMachines = $derived(focusedMachine ? [focusedMachine] : fleet)
  // Offered to a signed-in account that can write, on the Machines view only (never to a viewer or in a legacy sign-in mode).
  const canAdd = $derived(accounts && canWrite)
  let now = $state(Date.now())

  function quote(value: string): string { return "'" + value.replaceAll("'", "'\\''") + "'" }
  async function openSetup() {
    setupOpen = true
    await tick()
    document.getElementById('connect-machine')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }
  function updateState(next: SyncState) {
    ++loadGeneration
    syncState = next
    loaded = true
  }
  function fresh(env: SyncEnvironment): boolean { return env.scannedAt > now - (env.agent === 'reet-server' ? 5 * 60000 : 14 * 86400000) }
  function when(at: number): string { return at ? formatWhen(at, timeZone, dateFormat) : 'Not reported yet' }
  function humanWhen(at: number): string {
    if (!at) return 'Not reported yet'
    const value = elapsed(at)
    return value === 'just now' ? 'just now' : `${value} ago`
  }
  function heartbeatStatus(env: SyncEnvironment): string {
    if (env.agent === 'reet-server') return fresh(env) ? 'Server reporting' : 'Server not seen recently'
    return fresh(env) ? 'Scan reported' : 'Scan is out of date'
  }
  function refreshedGroups(machine: import('./api').Machine): number {
    return fleetSince ? agentGroups(machine).filter((group) => group.complete && group.scannedAt >= fleetSince).length : 0
  }
  function refreshCommand(host: string): string {
    return `reet scan --server ${quote(site)} --env ${quote(host)} --prune --reconcile`
  }
  function previewMachine(event: SubmitEvent) {
    event.preventDefault()
    if (busy || !maintenanceFrom || !maintenanceTo.trim()) return
    machineChange = { from: maintenanceFrom, to: maintenanceTo.trim() }
  }
  async function changeMachine() {
    if (!machineChange || busy) return
    const change = machineChange
    machineChange = null
    busy = true
    error = ''
    notice = ''
    noticeHref = ''
    noticeAction = undefined
    actionError = ''
    try {
      const answer = change.to ? await mergeMachines(change.from, change.to) : await forgetMachine(change.from)
      updateState(answer)
      noticeStays = !!answer.message
      notice = change.to ? `Reet, reports now belong to ${change.to}. Old names remain aliases; future scans update this machine.` : removedMachine(change.from, answer)
      maintenanceFrom = ''
      maintenanceTo = ''
      await tick()
      document.getElementById('machine-list-title')?.focus({ preventScroll: true })
    } catch (e) {
      actionFailed(e)
    } finally {
      busy = false
    }
  }
  async function load(background = false) {
    if (refreshing || busy) return
    refreshing = true
    const generation = ++loadGeneration
    if (!background) { loading = true; error = '' }
    try {
      const [next, health] = await Promise.all([getSyncState(), loadSyncSkills().catch(() => null)])
      if (generation !== loadGeneration) return
      syncState = next
      skills = health
      error = ''
      loaded = true
      loadFailure = undefined
      lastRefresh = Date.now()
      loadedOnce = true
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      loadFailure = e
    } finally {
      loading = false
      refreshing = false
    }
  }
  // The dialog's read: the same read as the page's, but a failed one is thrown so the dialog can back off or hand over a lost
  // sign-in. A read the page already has under way (or a change in progress) is not repeated; it counts as how that read ended.
  async function refreshForJoin() {
    await load(true)
    if (loadFailure !== undefined) throw loadFailure
  }
  // The connection flow returns to the machine that was added.
  function openJoin(opener: HTMLElement | null, reenrol = '') {
    joining = { opener, reenrol }
  }
  // Closing the dialog hands focus to the entry that opened it; if that entry has moved (the machines were read while it was
  // open), to wherever the entry is now.
  function joinClosed() {
    const opener = joining?.opener
    joining = null
    void tick().then(() => {
      // Never take focus from another open dialog or from the opener.
      if (opener?.isConnected || document.querySelector('dialog[open]')) return
      document.querySelector<HTMLElement>('[data-add-machine]')?.focus()
    })
  }
  function joinReady(r: { host: string }) { void showMachine(r.host) }
  async function showMachine(host: string) {
    const machine = machines.find(m => sameHost(m.host, host))
    if (!machine) return
    if (focusedMachine && !sameHost(focusedMachine.host, machine.host)) {
      focusHost = ''
      const url = new URL(location.href)
      url.searchParams.delete('machine')
      history.replaceState(history.state, '', url)
    }
    justAdded = machine.host
    clearTimeout(justAddedTimer)
    justAddedTimer = setTimeout(() => { justAdded = '' }, 8000)
    await tick()
    const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    document.getElementById(`machine-${encodeURIComponent(machine.host)}`)?.closest('article')?.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', block: 'center' })
  }
  function notify(message: string, href = '', action?: { label: string; run: () => void | Promise<void> }, stays = false) {
    noticeId++
    noticeStays = stays
    noticeAction = action
    actionError = ''
    notice = message
    noticeHref = href
  }
  function actionFailed(e: unknown) {
    noticeId++
    notice = ''
    actionError = e instanceof Error ? e.message : String(e)
  }
  function joinStepByStep(name: string) {
    setupHost = name
    void openSetup()
  }
  async function loadProfiles() {
    try {
      profiles = (await listSetupProfiles()).profiles ?? []
    } catch {
      /* the setup card falls back to a link to Setups */
    }
  }
  onMount(() => {
    // Start an agent's "Not listed? Add a machine" from the Terminals page arrives as #add-machine: the dialog opens once and
    // the marker is dropped, so a reload does not open it again. Only a writer in accounts mode gets it, as for the button.
    if (location.hash === '#add-machine') {
      const url = new URL(location.href)
      url.hash = ''
      history.replaceState(history.state, '', url)
      if (canAdd) openJoin(null)
    }
    void getBuildInfo().then((build) => { serverBuild = build }).catch(() => {})
    void load()
    void loadProfiles()
    const timer = setInterval(() => {
      now = Date.now()
      if (document.visibilityState === 'visible') void load(true)
    }, 5000)
    return () => { clearInterval(timer); clearTimeout(justAddedTimer) }
  })
</script>

{#snippet tools()}
  {#if canAdd}<button class="btn primary" type="button" data-add-machine onclick={(event) => openJoin(event.currentTarget)}><Icon name="plus" size={16} />Add a machine</button>
  {:else if canWrite}<button class="btn" type="button" onclick={() => openSetup()}>Connect a machine</button>{/if}
  <ToolMenu label="More for machines" icon="more" iconOnly>
    {#snippet children(close)}
      <div class="menu">
        {#if canAdd && visibleMachines.length}<button type="button" onclick={() => { close(); importSource = { environmentId: '', name: '' } }}>Import a machine skill…</button>{/if}
        <button type="button" onclick={() => { close(); void load() }} disabled={loading || busy}>{loading ? 'Refreshing…' : 'Refresh status'}</button>
        {#if canWrite && !canAdd && visibleMachines.length}<p class="hint">Importing a skill from a machine needs an account.</p>{/if}
      </div>
    {/snippet}
  </ToolMenu>
{/snippet}

{@render header?.(tools)}
<section class="sync" aria-labelledby="sync-title">
  <h2 class="vh" id="sync-title">Machines</h2>
  {#if !header}<div class="page-tools">{@render tools()}</div>{/if}
  {#if !canWrite}<p class="hint viewer-note">Your account can look but not add machines. Ask an owner or editor to add one.</p>{/if}
  {#if focusedMachine}<p class="hint machine-focus"><a href="/machines">All machines</a> / <strong>{focusedMachine.host}</strong></p>{:else if focusHost && !loading}<p class="hint">No machine named {focusHost} is connected. <a href="/machines">Show all machines</a>.</p>{/if}
  <div class="banners">
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </div>

    {#if loading && !loaded}
      <Skeleton label="Reading your machines…" shape="cards" count={2} height="150px" />
    {:else if visibleMachines.length || (loaded && monitorAccess)}
      <MachineFleet machines={visibleMachines} snapshot={syncState} {skills} {site} {canWrite} {accounts} {timeZone} {dateFormat} {terminalAccess} {monitorAccess} onjoin={canAdd ? openJoin : undefined} oncopy={canAdd ? environmentId => (importSource = { environmentId, name: '' }) : undefined} highlight={justAdded} updated={lastRefresh ? agoLabel(lastRefresh) : ''} onupdate={updateState} onerror={actionFailed} {onworkorder} {onsignedout} onnotice={notify} />
    {/if}
    {#if loaded && !visibleMachines.length}
      <section class="sync-empty" aria-labelledby="machines-empty-title">
        <h3 id="machines-empty-title">No machines connected yet</h3>
        {#if canAdd}<p>Choose Add a machine. You name it, run one command on it, then make a code for it to enter. It takes about two minutes. Its skills and install locations then appear here.</p>
        {:else if canWrite}<p>Install reet on the machine, save this server's address, then scan. It takes about two minutes. Its skills and install locations then appear here.</p>
        {:else}<p>Machines that an owner or editor connects appear here.</p>{/if}
      </section>
    {/if}
    <MachineSetup {terminalAccess} {site} machines={visibleMachines} {profiles} codes={accounts && canWrite} {tokenSetup} {serverBuild} snapshot={syncState} {timeZone} {dateFormat} bind:open={setupOpen} bind:host={setupHost} initialMode={initialSetupMode} onrefresh={() => load(true)} />

  {#if canWrite && machines.length}
    <details class="advanced-fleet">
      <summary>Advanced machine maintenance</summary>
      <p class="hint">Fix a machine that appears twice, re-scan every machine, or review machines that only check in. Most people never need these.</p>
      <details class="maintenance">
        <summary>Manage machine names &amp; duplicate reports</summary>
        <p class="hint">One machine can appear twice, for example under its hostname and under an --env name. Choose the report to move, then enter the name of the machine to merge it into, or a new name to rename it. Only merge reports you know come from the same machine.</p>
        <form class="machine-form" onsubmit={previewMachine}>
          <label>Report to move<select aria-label="Report to move" bind:value={maintenanceFrom} required><option value="">Choose a machine</option>{#each reportedMachines as machine (machine.host)}<option value={machine.host}>{machine.host}</option>{/each}</select></label>
          <label>Preferred machine name<input aria-label="Preferred machine name" data-combo-list="machine-names" bind:value={maintenanceTo} maxlength="200" required placeholder="e.g. PROD_Snicket" /></label>
          <datalist id="machine-names">{#each reportedMachines as machine (machine.host)}<option value={machine.host}></option>{/each}</datalist>
          <button class="btn" type="submit" disabled={busy || !maintenanceFrom || !maintenanceTo.trim()}>Review change</button>
        </form>
      </details>
      <details class="maintenance" ontoggle={(event) => { if (event.currentTarget.open && !fleetSince) fleetSince = Date.now() }}>
        <summary>Full fleet inventory refresh</summary>
        <p class="hint">Run each command on its own machine to re-scan its install locations. If a machine appears under both a hostname and a friendly name, use the friendly name's command only, or merge them above first. These commands never install or remove skills.</p>
        <button class="btn quiet" onclick={() => (fleetSince = Date.now())}>Start a new refresh check</button>
        {#each machines as machine (machine.host)}
          <div class="fleet-command">
            <strong>{machine.host}</strong>
            <p class="hint" role="status">{refreshedGroups(machine)} of {agentGroups(machine).length} install locations refreshed since this check started.</p>
            <div class="command"><pre>{refreshCommand(machine.host)}</pre><CopyButton text={refreshCommand(machine.host)} label="Copy refresh" ariaLabel={`Copy refresh for ${machine.host}`} /></div>
          </div>
        {/each}
        <p class="hint">Connected machines refresh on their own. To check now, run the commands above, then choose Refresh status.</p>
      </details>
      {#if serverMachines.length}
        <details class="maintenance">
          <summary>Server-only reports ({serverMachines.length})</summary>
          <p class="hint">These machines have checked in but have not reported any agents. A container that restarts can appear again under a new ID.</p>
          <ul>{#each serverMachines as machine (machine.host)}{#each machine.groups as heartbeat (heartbeat.id)}<li><strong>{machine.host}</strong><p class="hint">{heartbeatStatus(heartbeat)} · <span title={when(heartbeat.scannedAt || heartbeat.lastSeen)}>{humanWhen(heartbeat.scannedAt || heartbeat.lastSeen)}</span></p>{#if canWrite}<button class="btn quiet" onclick={() => (machineChange = { from: machine.host })} disabled={busy}>Remove machine {machine.host}</button>{/if}</li>{/each}{/each}</ul>
        </details>
      {/if}
    </details>
  {/if}
</section>




{#if importSource}<MachineSkillImports snapshot={syncState} source={importSource} onclose={() => (importSource = null)} />{/if}

{#if joining && canAdd}
  <AddMachineDialog {skills} {site} {machines} snapshot={loaded ? syncState : undefined} opener={joining.opener} reenrol={joining.reenrol}
    channel={serverBuild?.version === 'dev' ? 'dev' : 'stable'} onrefresh={refreshForJoin} onready={joinReady} onstepbystep={joinStepByStep} {onsignedout} onclose={joinClosed} />
{/if}

{#if machineChange}
  <ConfirmDialog title={machineChange.to ? 'Combine or rename these reports?' : `Remove ${machineChange.from}?`}
    body={machineChange.to ? `Move ${machineChange.from} into ${machineChange.to}. For matching agent/project groups, the most recent report is kept; distinct groups and saved references are preserved. Old names become aliases. Installed files and library entries are unchanged. Conflicting saved references block the whole change.` : REMOVE_MACHINE_BODY}
    confirmLabel={machineChange.to ? 'Save machine identity' : 'Remove machine'} danger={!machineChange.to} onconfirm={changeMachine} oncancel={() => (machineChange = null)} />
{/if}

<FeedbackToast message={notice} resetKey={noticeId} duration={noticeStays ? 0 : undefined} actionLabel={noticeAction?.label ?? (noticeHref ? 'Open it' : undefined)}
  onaction={noticeAction?.run ?? (noticeHref ? () => { location.assign(noticeHref) } : undefined)}
  ondismiss={() => { notice = ''; noticeHref = '' }} />
<FeedbackToast message={actionError} resetKey={noticeId} tone="bad" ondismiss={() => (actionError = '')} />

<style>
  .sync-empty { border: 1px dashed var(--line); border-radius: 12px; padding: 18px; background: var(--card); }
  .sync-empty h3 { margin: 0 0 12px; font: 500 1.3rem/1.2 var(--serif); letter-spacing: -0.02em; }
  .sync-empty p { margin: 12px 0 0; max-width: 60ch; color: var(--muted); font-size: 0.875rem; line-height: 1.6; }
  /* No frame of its own: the rows are the cards, and a card around cards is a second layer with nothing to say. */
  .sync { margin-top: 0; }
  .page-tools { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin-bottom: 12px; }
  .menu { display: grid; margin: -8px; }
  .menu button { min-height: 40px; padding: 0 10px; border: 0; border-radius: 6px; background: none; font-size: 0.9375rem; text-align: left; cursor: pointer; }
  .menu button:hover:not(:disabled) { background: var(--tint); }
  .menu .hint { margin: 4px 10px 6px; }
  .hint { color: var(--muted); font-size: 0.875rem; margin: 6px 0; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .machine-focus a { color: var(--accent-text); }
  .machine-focus strong { color: var(--ink); }
  .maintenance { margin: 16px 0; padding: 12px; border: 1px solid var(--line); border-radius: 10px; background: var(--bg); }
  .maintenance > summary { cursor: pointer; min-height: 24px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .machine-form { display: grid; gap: 12px; margin-top: 16px; }
  .machine-form label { display: grid; gap: 4px; font-size: 0.875rem; font-weight: 600; }
  .fleet-command { margin-top: 16px; }
  .fleet-command > strong { overflow-wrap: anywhere; }
  .command { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; margin: 10px 0; padding: 12px; background: var(--card); border: 1px solid var(--line); border-radius: 8px; }
  pre { flex: 1 1 260px; min-width: 0; margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; font: 0.875rem/1.6 var(--mono); }
  .advanced-fleet { margin-top: 20px; border-top: 1px solid var(--line); padding-top: 12px; }
  .advanced-fleet > summary { cursor: pointer; min-height: 32px; color: var(--muted); font-weight: 600; font-size: 0.875rem; }
  @media (pointer: coarse) { .advanced-fleet > summary, .maintenance > summary { padding: 12px 0; } .menu button { min-height: 44px; } }
  .banners { display: contents; }
  .error { padding: 12px; border: 1px solid var(--bad); border-radius: 8px; overflow-wrap: anywhere; }
  @media (max-width: 560px) {
    .command { align-items: stretch; }
    .command :global(button) { width: 100%; }
  }
</style>

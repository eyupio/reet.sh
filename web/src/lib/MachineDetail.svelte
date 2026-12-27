<script lang="ts" module>
  export type DetailTab = 'overview' | 'skills' | 'agents'
</script>

<script lang="ts">
  import type { Machine, ReleaseInfo, SyncAgent, SyncEnvironment, SyncJob, SyncMachine } from './api'
  import type { MachineHealth } from './terminal/api'
  import { LOCKED_SENTENCE } from './terminal/api'
  import AgentUpdate from './AgentUpdate.svelte'
  import CopyButton from './CopyButton.svelte'
  import FilesystemHealth from './terminal/FilesystemHealth.svelte'
  import MachineHealthStrip from './terminal/MachineHealthStrip.svelte'
  import MachineSkillsReview from './sync/MachineSkillsReview.svelte'
  import Sentence from './Sentence.svelte'
  import { agentBuild, agentGroups, agentOnline, agentUpdateState, groupLabel, OS_NAMES } from './machines'
  import { reenrolCommand } from './machineJoin'
  import { scanOnlyAgents, supportedAgents } from './machineSetup'
  import { openTerminalHref } from './terminal/openTerminal'
  import { bytes, fresh as healthFresh } from './terminal/health'
  import { agoLabel, formatWhen } from './time'
  import { vmAgentsLine, vmCount, vmHostDetail, vmHostLine, vmHostMissing, vmHostOff, vmLimitsChanged, vmLimitsForm, vmUse, type VMLimits, type vmsOf } from './vmHost'

  type VM = ReturnType<typeof vmsOf>[number]

  // Everything about one machine, once: what needs a person first, then its health and facts; its skills and its agents
  // each have a tab. The fleet owns the state and does the work; this shows it and says what was pressed.
  let {
    machine, agent, status, report, reading, now, vms, releases, job, locked = false, running = '', reason = '', legacyCount = 0,
    canWrite, accounts, terminalAccess, busy, timeZone, dateFormat, tab = $bindable(),
    onstart, onsettings, oncommands, oncleanup, onrebuild, onlimits, onstartvm, ondestroyvm, onreview, oncancel, onjoin, onpolicy, oncopy,
  }: {
    machine: Machine
    /** Its enrolment; absent for a machine that only reports what it has. */
    agent?: SyncAgent
    /** Where its skills stand, as its row says. */
    status: { tone: string; label: string; detail: string }
    report?: SyncMachine
    reading?: MachineHealth
    /** The controller's clock, which the health readings are timed by. */
    now: number
    vms: VM[]
    releases?: ReleaseInfo
    job?: SyncJob
    locked?: boolean
    /** The sessions a lock leaves running, as a sentence. */
    running?: string
    /** Why an agent cannot be started there, or nothing. */
    reason?: string
    /** How many of the machines listed were enrolled with a personal token: several are said once above the list. */
    legacyCount?: number
    canWrite: boolean
    accounts: boolean
    terminalAccess: boolean
    /** The change on its way, by its key, or nothing. */
    busy: string
    timeZone: string
    dateFormat: string
    tab: DetailTab
    onstart: (opener: HTMLElement) => void
    onsettings: () => void
    oncommands: () => void
    oncleanup: (opener: HTMLElement) => void
    onrebuild: () => void
    /** Changes the machine's VM limits; whether it took them. */
    onlimits: (limits: VMLimits) => Promise<boolean>
    onstartvm: (vm: VM) => void
    ondestroyvm: (vm: VM) => void
    onreview: () => void
    oncancel: () => void
    onjoin?: (opener: HTMLElement) => void
    onpolicy: () => void
    oncopy?: (group: SyncEnvironment) => void
  } = $props()

  const uid = $props.id()
  const groups = $derived(agentGroups(machine))
  const supported = $derived(supportedAgents(machine))
  const scanOnly = $derived(scanOnlyAgents(machine))
  const updateState = $derived(agent ? agentUpdateState(agent, releases, job) : 'unknown')
  // "Not checked" and "Up to date" wait with the agents; an update that is offered, on its way or failed comes first.
  const updateWaits = $derived(!!agent && !['current', 'unknown'].includes(updateState))
  const lastReport = $derived(Math.max(0, ...groups.map(group => group.scannedAt || group.lastSeen)))
  const system = $derived.by(() => {
    const seen = groups.find(group => group.os)
    return seen ? [OS_NAMES[seen.os] ?? seen.os, seen.arch].filter(Boolean).join(' · ') : ''
  })
  const vm = $derived(reading?.connection?.connected ? reading.capabilities?.vmHost : undefined)
  const missing = $derived(vm ? vmHostMissing(vm) : [])
  const use = $derived(vmUse(vm))
  // The limits as the form opened with them and as they are typed; nothing while it is closed.
  let form = $state<{ was: ReturnType<typeof vmLimitsForm>; now: ReturnType<typeof vmLimitsForm> }>()
  const changed = $derived(form ? vmLimitsChanged(form.was, form.now) : {})
  async function saveLimits(event: SubmitEvent) {
    event.preventDefault()
    if (await onlimits(changed)) form = undefined
  }
  const noVMs = $derived(reading?.connection?.connected && !vm ? vmHostOff(reading.capabilities) : '')
  const fresh = (group: SyncEnvironment) => group.scannedAt > Date.now() - 14 * 86400000
  const when = (at: number) => formatWhen(at, timeZone, dateFormat)

  const TABS = $derived<{ id: DetailTab; label: string; count?: number }[]>([
    { id: 'overview', label: 'Overview' },
    { id: 'skills', label: 'Skills', count: machine.skillCount },
    { id: 'agents', label: 'Agents', count: groups.length },
  ])
  const tabEls: Partial<Record<DetailTab, HTMLButtonElement>> = $state({})
  function tabKeys(event: KeyboardEvent) {
    const at = TABS.findIndex(item => item.id === tab)
    const to = event.key === 'ArrowRight' ? at + 1 : event.key === 'ArrowLeft' ? at - 1 : event.key === 'Home' ? 0 : event.key === 'End' ? TABS.length - 1 : null
    if (to === null) return
    event.preventDefault()
    event.stopPropagation()
    tab = TABS[(to + TABS.length) % TABS.length].id
    tabEls[tab]?.focus()
  }
</script>

{#snippet updater()}
  {#if agent}
    <div data-agent-update={agent.id}>
      <AgentUpdate {agent} {job} {releases} {canWrite} busy={!!busy} {onreview} {oncancel} />
    </div>
  {/if}
{/snippet}

<div class="detail">
  {#if (terminalAccess && agent) || canWrite}
    <div class="acts" data-floating-clearance="avoid">
      {#if terminalAccess && agent}
        {#if locked}<button class="btn" type="button" disabled aria-describedby={`${uid}-locked`}>Open terminal</button>{:else}<a class="btn" href={openTerminalHref(agent.id)}>Open terminal</a>{/if}
        <button class="btn" type="button" data-start={agent.id} disabled={!!reason} aria-describedby={locked ? `${uid}-locked` : reason ? `${uid}-reason` : undefined} onclick={event => onstart(event.currentTarget)}>Start an agent</button>
      {/if}
      {#if canWrite}<button class="btn quiet" type="button" onclick={onsettings}>Settings</button>{/if}
    </div>
  {/if}
  {#if terminalAccess && agent && !locked && reason}<p class="start-reason" id={`${uid}-reason`}><Sentence text={reason} /></p>{/if}
  {#if locked && agent}
    <div class="legacy locked" data-locked={agent.id}>
      <p class="legacy-line" id={`${uid}-locked`}><span class="mark" aria-hidden="true">!</span><span><Sentence text={LOCKED_SENTENCE} /></span></p>
      {#if running}<p class="running"><Sentence text={running} /></p>{/if}
      <details class="legacy-how">
        <summary>What this means</summary>
        <p>Locked on the machine: reet cannot start, attach to or change anything there. It still reports its health and inventory.</p>
        <p>To unlock, run <code>reet agent unlock</code> on it. <CopyButton compact text="reet agent unlock" label="Copy unlock command" /></p>
      </details>
    </div>
  {/if}

  <div class="tabs" role="tablist" aria-label={`About ${machine.host}`}>
    {#each TABS as item (item.id)}
      <button type="button" role="tab" id={`${uid}-tab-${item.id}`} aria-selected={tab === item.id} aria-controls={`${uid}-panel`} tabindex={tab === item.id ? 0 : -1}
        bind:this={tabEls[item.id]} onclick={() => (tab = item.id)} onkeydown={tabKeys}>{item.label}{#if item.count !== undefined}{' '}<small>{item.count}</small>{/if}</button>
    {/each}
  </div>

  <div class="body" id={`${uid}-panel`} role="tabpanel" aria-labelledby={`${uid}-tab-${tab}`}>
    {#if tab === 'overview'}
      {#if agent?.legacyToken}
        <div class="legacy" data-legacy-token={agent.id}>
          {#if legacyCount === 1}
            <p class="legacy-line"><span class="mark" aria-hidden="true">!</span><span>Enrolled with a personal API token, which can do most of what your account can and never expires.</span></p>
            <details class="legacy-how">
              <summary>How to change this</summary>
              <p>On that machine run this with a new enrolment code, then revoke the token that machine used, under Account.</p>
              <pre class="legacy-cmd">{reenrolCommand()}</pre>
              <p class="legacy-hint">It keeps the machine's settings and asks for the code.</p>
            </details>
          {:else}
            <p class="legacy-line"><span class="mark" aria-hidden="true">!</span><span>This machine uses a personal API token. How to change it is said above the list.</span></p>
          {/if}
          {#if onjoin}<div><button type="button" class="btn" aria-label={`Enrol again: ${machine.host}`} onclick={event => onjoin(event.currentTarget)}>Enrol again</button></div>{/if}
        </div>
      {/if}
      {#if updateWaits}{@render updater()}{/if}

      <section class="part" aria-label="Skill sync">
        <p class="sync" data-tone={status.tone}><strong>{status.label}</strong></p>
        <p class="quiet">{status.label === 'Skill sync failed' && report?.failed.length ? 'Skills has the names and reasons.' : status.detail} <a href="/sync">View sync status</a></p>
      </section>

      {#if agent && reading}
        <MachineHealthStrip compact health={reading} serverNow={now} />
        {#if reading.connection?.report}
          <FilesystemHealth title="Filesystems" rows={reading.storage ?? []} scope={reading.connection.report.scope}
            seenAt={reading.connection.reportAt} current={healthFresh(reading, now)} {now} />
        {/if}
        {#if terminalAccess && reading.capabilities?.diskCleanup}
          <div><button type="button" class="btn" disabled={locked || !reading.connection?.connected} onclick={event => oncleanup(event.currentTarget)}>Review disk space</button></div>
        {/if}
        {#if vm}
          <!-- What the machine itself says about hosting VMs, while it is connected to say it; its reasons are its own words, shown as text. -->
          <div class="vm-host">
            <p class="vm-line"><span class="dot {missing.length ? 'paused' : 'current'}" aria-hidden="true"></span><span title={vm.templateAt ? `Template made ${when(vm.templateAt * 1000)}` : undefined}>{vmHostLine(vm, at => agoLabel(at))}</span></p>
            {#if missing.length}
              <ul>{#each missing as why}<li>{why}</li>{/each}</ul>
              <p>Run <code>reet agent vm setup</code> on the machine to go through these a step at a time.</p>
            {:else}
              {#if use}<p class="vm-line" class:vm-full={use.full}><span class="dot {use.full ? 'paused' : 'current'}" aria-hidden="true"></span><span>{use.running} of {use.max} microVMs running{use.full ? '. Another cannot start until one ends or the limit is raised.' : ''}</span></p>{/if}
              <p>{vmHostDetail(vm)}</p>
              {#if canWrite && !locked && reading.capabilities?.vmLimits}
                {#if form}
                  <form class="vm-limits" aria-label={`VM limits on ${agent.host}`} onsubmit={saveLimits}>
                    <label>VMs at once<input type="number" min="1" max="16" required bind:value={form.now.maxVMs} /></label>
                    <label>CPUs each<input type="number" min="1" max="32" required bind:value={form.now.cpus} /></label>
                    <label>Memory each, GiB<input type="number" min="0.5" max="64" step="any" required bind:value={form.now.memoryGiB} /></label>
                    <label>Disk each, GiB<input type="number" min="5" max="500" required bind:value={form.now.diskGiB} /></label>
                    <p>VMs that are running keep the CPUs, memory and disk they have.</p>
                    <div class="vm-limits-acts">
                      <button type="submit" class="btn primary" disabled={!!busy || !Object.keys(changed).length}>{busy === `limits-${agent.id}` ? 'Saving…' : 'Save limits'}</button>
                      <button type="button" class="btn" onclick={() => (form = undefined)}>Cancel</button>
                    </div>
                  </form>
                {:else}
                  <button type="button" class="btn vm-act" onclick={() => (form = { was: vmLimitsForm(vm), now: vmLimitsForm(vm) })}>Change limits</button>
                {/if}
              {/if}
              {#if vmAgentsLine(vm)}
                <!-- The machine keeps its reet and its agents in the template by itself; this says what is missing, or why that failed, and offers it now. -->
                <p class="vm-line"><span class="dot {vm.rebuilding ? 'current' : 'paused'}" aria-hidden="true"></span><span>{vmAgentsLine(vm)}</span></p>
                {#if vm.rebuildFailed}<p class="vm-why">{vm.rebuildFailed}</p>{/if}
                {#if (vm.lacks?.length || vm.rebuildFailed) && !vm.rebuilding}
                  {#if canWrite && reading.capabilities?.vmTemplate}<button type="button" class="btn" disabled={!!busy} onclick={onrebuild}>{busy === `template-${agent.id}` ? 'Asking…' : !vm.lacks?.length ? 'Make it again now' : `Add ${vm.lacks.length === 1 ? 'it' : 'them'} now`}</button>{/if}
                  <p>Or on {agent.host}: <code>reet agent vm prepare</code></p>
                {/if}
              {/if}
            {/if}
          </div>
        {:else if noVMs === 'off'}
          <!-- No report from a machine that could send one: VMs are off there, and only its owner, on it, turns them on. -->
          <div class="vm-host">
            <p class="vm-line"><span class="dot empty" aria-hidden="true"></span><span>VMs off</span></p>
            <p>Agent sessions here run on the machine itself. Its owner can let them run in VMs, on the machine.</p>
            <details class="legacy-how">
              <summary>How to turn on</summary>
              <p>In a terminal on {machine.host}, run:</p>
              <pre class="legacy-cmd">reet agent vm setup</pre>
              <p>It checks that the machine can run VMs (Linux with KVM, qemu and passt), turns them on, builds the template with Claude Code and this machine's other agents in it, and asks which sign-ins each VM is handed. Nothing is turned on until you say yes there.</p>
              <p>The same by hand: <code>reet agent vm on</code>, then <code>reet agent vm prepare --agent claude</code>, then <code>reet agent vm signin set GH_TOKEN</code>. <code>reet agent vm status</code> says what is still missing.</p>
            </details>
          </div>
        {:else if noVMs === 'not-linux'}
          <div class="vm-host"><p class="vm-line"><span class="dot empty" aria-hidden="true"></span><span>No VMs: they need Linux</span></p></div>
        {/if}
      {/if}
      {#if agent && vms.length}
        <!-- A VM is not a machine of its own: it is named under its host, connected or not, and nowhere else. -->
        <div class="vm-host vm-list"><p class="vm-line">{vmCount(vms.length)}</p><ul aria-label={`VMs on ${agent.host}`}>{#each vms as item (item.id)}<li><span class="vm-name">{item.name}</span>{#if item.kept}<span class="vm-kept">kept{item.kept.bytes ? ` · ${bytes(item.kept.bytes)}` : ''}</span>{:else if item.down}<span class="vm-kept">not answering</span>{/if}{#if canWrite}{#if item.kept || item.down}<button type="button" class="btn vm-act" disabled={!!busy} aria-label={`Start ${item.name} on ${agent.host} again`} onclick={() => onstartvm(item)}>{busy === `start-${item.id}` ? 'Starting…' : 'Start it again'}</button>{/if}<button type="button" class="btn vm-act" disabled={!!busy} aria-label={`Destroy ${item.name} on ${agent.host}`} onclick={() => ondestroyvm(item)}>{busy === `destroy-${item.id}` ? 'Destroying…' : 'Destroy…'}</button>{/if}{#if item.kept?.because}<p class="vm-why">{item.kept.because}</p>{/if}</li>{/each}</ul></div>
      {/if}

      <dl class="facts">
        <div><dt>Last report</dt><dd title={lastReport ? when(lastReport) : undefined}>{lastReport ? agoLabel(lastReport) : 'No report yet'}</dd></div>
        {#if agent && !locked}<div><dt>Sync agent</dt><dd>{agent.paused ? 'Paused' : agentOnline(agent, Date.now()) ? 'Online' : 'Offline'}</dd></div>{/if}
        {#if agent}<div><dt>reet</dt><dd title={agent.commit ? `commit ${agent.commit}` : undefined}>{agentBuild(agent)}</dd></div>{/if}
        {#if system}<div><dt>System</dt><dd>{system}</dd></div>{/if}
        {#if machine.aliases?.length}<div><dt>Also known as</dt><dd>{machine.aliases.join(', ')}</dd></div>{/if}
      </dl>
    {:else if tab === 'skills'}
      <MachineSkillsReview {groups} agentId={agent?.id} host={machine.host} policy={agent?.skillPolicy} hostsVMs={vms.length > 0} {canWrite} {accounts} {onpolicy} {report} {timeZone} {dateFormat} {oncopy} />
    {:else}
      {#if !updateWaits}{@render updater()}{/if}
      <ul class="agents" aria-label={`Agents on ${machine.host}`}>
        {#each supported as group (group.id)}
          <li>
            <span class="dot {group.complete && fresh(group) ? 'current' : group.complete ? 'stale' : 'partial'}" aria-hidden="true"></span>
            <div class="agent-copy">
              <strong>{groupLabel(group)}</strong>
              <small>{group.skillCount ?? 0} {group.skillCount === 1 ? 'skill' : 'skills'} · {group.complete ? 'Last full report' : 'Incomplete report'} <span title={when(group.scannedAt || group.lastSeen)}>{agoLabel(group.scannedAt || group.lastSeen)}</span></small>
            </div>
            <span class="scope-state">{!group.complete ? 'Incomplete' : fresh(group) ? 'Current' : 'Out of date'}</span>
          </li>
        {/each}
        {#each scanOnly as group (group.id)}
          <li>
            <span class="dot empty" aria-hidden="true"></span>
            <div class="agent-copy"><strong>{groupLabel(group)}</strong><small>Library sync manages supported home folders only.</small></div>
            <span class="scope-state">Scan only</span>
          </li>
        {/each}
        {#if !groups.length}<li class="quiet">No agent inventory yet. Run a scan, then refresh.</li>{/if}
      </ul>
      {#if canWrite && groups.length}<div><button type="button" class="btn quiet" onclick={oncommands}>Copy rescan command</button></div>{/if}
    {/if}
  </div>
</div>

<style>
  .detail { display: grid; gap: 14px; padding: 4px 16px 20px; min-width: 0; }
  .acts { display: flex; flex-wrap: wrap; gap: 8px; }
  .acts .btn { min-height: 40px; padding: 0 14px; }
  .start-reason { margin: 0; color: var(--muted); font-size: 0.875rem; line-height: 1.5; overflow-wrap: anywhere; }
  .tabs { display: flex; gap: 20px; border-bottom: 1px solid var(--line); }
  .tabs button { min-height: 40px; margin-bottom: -1px; padding: 0 2px; border: 0; border-bottom: 2px solid transparent; background: none; color: var(--muted); font-size: 0.9375rem; font-weight: 500; cursor: pointer; }
  .tabs button:hover { color: var(--ink); }
  .tabs button[aria-selected='true'] { color: var(--ink); border-bottom-color: var(--accent); font-weight: 600; }
  .tabs small { color: var(--muted); font: 400 0.875rem var(--mono); font-variant-numeric: tabular-nums; }
  .body { display: grid; gap: 16px; min-width: 0; }
  .body > :global(*) { min-width: 0; }
  .quiet { color: var(--muted); }
  p.quiet, li.quiet { margin: 0; font-size: 0.875rem; line-height: 1.5; overflow-wrap: anywhere; }
  .part { display: grid; gap: 2px; }
  .part a { color: inherit; text-underline-offset: 2px; white-space: nowrap; }
  .part a:hover { color: var(--ink); }
  .sync { margin: 0; font-size: 0.9375rem; overflow-wrap: anywhere; }
  .sync[data-tone='attention'] { color: var(--bad); }
  .sync[data-tone='setup'] { color: var(--muted); }
  .facts { display: grid; gap: 0; margin: 0; }
  .facts > div { display: grid; grid-template-columns: 8.5rem minmax(0, 1fr); gap: 12px; padding: 8px 0; border-top: 1px solid var(--line-soft); font-size: 0.875rem; }
  .facts dt { color: var(--muted); }
  .facts dd { margin: 0; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }

  .dot { width: 9px; height: 9px; border-radius: 50%; flex: none; margin-top: 6px; background: var(--muted); }
  .dot.paused, .dot.stale { background: var(--warn); }
  .dot.current { background: var(--good); }
  .dot.partial { background: var(--bad); }
  .dot.empty { background: var(--line-strong); }

  .vm-host { border-top: 1px solid var(--line-soft); padding-top: 14px; color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; }
  .vm-host p, .vm-host ul { margin: 0; padding-left: 17px; }
  .vm-host .vm-line { display: flex; gap: 8px; padding-left: 0; color: var(--ink); }
  .vm-host ul { list-style: disc inside; }
  .vm-host li + li, .vm-host ul + p, .vm-host .vm-line + p, .vm-host .vm-line + ul { margin-top: 4px; }
  .vm-list ul { list-style: none; }
  .vm-list li { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; }
  /* A kept VM's reason sits under its row, the width of the list. */
  .vm-list .vm-why { flex-basis: 100%; padding-left: 0; }
  .vm-host .vm-full { color: var(--warn); font-weight: 500; }
  .vm-host > .vm-act { margin: 8px 0 8px 17px; }
  .vm-limits { display: grid; grid-template-columns: repeat(auto-fit, minmax(130px, 1fr)); gap: 10px 12px; margin: 10px 0; padding-left: 17px; }
  .vm-limits label { display: grid; gap: 4px; align-content: end; }
  .vm-limits input { width: 100%; }
  .vm-limits p, .vm-limits-acts { grid-column: 1 / -1; padding-left: 0; }
  .vm-limits-acts { display: flex; flex-wrap: wrap; gap: 8px; }
  .vm-act { min-height: 36px; padding: 4px 10px; font-size: 0.875rem; }

  .legacy { display: grid; gap: 6px; font-size: 0.875rem; line-height: 1.5; }
  .legacy-line { margin: 0; display: flex; gap: 8px; align-items: flex-start; color: var(--warn); font-weight: 500; }
  .mark { flex: none; width: 20px; height: 20px; display: grid; place-items: center; border: 1px solid currentColor; border-radius: 50%; font-size: 0.875rem; font-weight: 700; }
  /* Locked is a fact, not a warning: the same mark and disclosure as the token's note, in the quiet colour. */
  .locked .legacy-line, .locked .running { color: var(--muted); }
  .locked .running { margin: 0; }
  .locked code { font: 0.875rem var(--mono); color: var(--ink); }
  .legacy-cmd { margin: 0 0 10px; padding: 10px 12px; background: var(--bg); border: 1px solid var(--line); border-radius: 8px; font: 0.875rem/1.6 var(--mono); white-space: pre-wrap; overflow-wrap: anywhere; color: var(--ink); }
  .legacy-hint { margin: -4px 0 10px; color: var(--muted); }
  .legacy-how > summary { cursor: pointer; display: list-item; padding: 6px 0; color: var(--muted); }
  .legacy-how > p { margin: 6px 0 10px; color: var(--muted); overflow-wrap: anywhere; }

  .agents { list-style: none; margin: 0; padding: 0; }
  .agents li { display: flex; align-items: flex-start; gap: 10px; padding: 10px 0; border-top: 1px solid var(--line-soft); }
  .agents li:first-child { border-top: 0; padding-top: 0; }
  .agent-copy { display: grid; gap: 2px; min-width: 0; flex: 1; }
  .agent-copy strong { font-size: 0.9375rem; font-weight: 600; overflow-wrap: anywhere; }
  .agent-copy small { color: var(--muted); font-size: 0.875rem; line-height: 1.45; overflow-wrap: anywhere; }
  .scope-state { flex: none; color: var(--muted); font-size: 0.875rem; }

  /* The panel's own foot is where the Ask Gaffer button rests, so the last line scrolls clear of it. */
  @media (min-width: 1200px) { .detail { padding: 4px 20px 84px; } }
  @media (pointer: coarse) {
    .acts .btn, .tabs button, .vm-act, .vm-limits input, .vm-limits .btn, .legacy .btn, .body :global(.updater .btn) { min-height: 44px; }
    .legacy-how > summary { padding: 12px 0; }
    .part a { display: inline-block; padding: 12px 0; }
  }
  @media (max-width: 560px) { .acts .btn { flex: 1 1 auto; } }
</style>

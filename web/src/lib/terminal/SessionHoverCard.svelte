<script lang="ts">
  import { chatControls, chatSetting, chatUsage, setApprovalMode, type Capabilities, type ChatControls, type MachineHealth, type TerminalSession } from './api'
  import { age, bytes, fresh, percent, value } from './health'
  import { shortAge, stateWord } from '../home'
  import { sessionStatus } from '../sessionStatus'
  import { projectColourHex } from '../projectColour'
  import { toolName } from '../agentLaunch'
  import { modelLabel } from '../models'
  import { effortLabel, effortWord } from '../catalogue'
  import { CATALOGUE } from '../catalogue'
  import InterfaceMark from '../sessions/InterfaceMark.svelte'
  import { vmUse } from '../vmHost'
  import { chatUsageView } from '../chatUsage'
  import { chatUsages, rememberChatUsage } from '../chatUsageStore'

  // The card a session row shows on hover or keyboard focus: what the session is, where it runs, what its agent has
  // reported using, the machine's last resource readings, and quick ways in. It repeats the row's own label rather than
  // replacing it. A structured chat's live effort and approvals can be changed here too, as they can on its screen.
  let { session, host, project, colour = '', health, caps, yoloOff = '', serverNow, href, onactions, onchanged }: {
    session: TerminalSession
    host: string
    project?: string
    colour?: string
    health?: MachineHealth
    /** The session's machine, so live controls are asked for only where that machine offers them. */
    caps?: Capabilities
    /** Why YOLO may not be turned on here (the project's rule), or ''. Turning it off stays available. */
    yoloOff?: string
    serverNow: number
    href: string
    /** Open the session's full actions menu from this control. */
    onactions?: (event: MouseEvent) => void
    /** A setting changed: read the session again. */
    onchanged?: () => void | Promise<void>
  } = $props()

  const id = $props.id()
  // A chat's figure is read from the controller's own record as the card opens, and the last one read shows at once.
  const usage = $derived(session.structured ? chatUsageView($chatUsages[session.id], toolName(session.tool)) : null)
  $effect(() => {
    const id = session.id
    if (!session.structured) return
    const life = new AbortController()
    chatUsage(id, life.signal).then(answer => rememberChatUsage(id, answer), () => { /* the card shows the last figure, or none */ })
    return () => life.abort()
  })

  const live = $derived(['running', 'creating', 'end_requested'].includes(session.state))
  const word = $derived(stateWord(session))
  const report = $derived(health?.connection?.report)
  const isFresh = $derived(fresh(health, serverNow))
  const cpu = $derived(value(report?.cpuPercent))
  const memory = $derived(percent(report?.memory.totalBytes, report?.memory.availableBytes))
  const disk = $derived(value(report?.disk?.availableBytes))
  const diskTotal = $derived(value(report?.disk?.totalBytes))
  const diskUsed = $derived(disk != null && diskTotal != null && diskTotal > 0 ? (diskTotal - disk) / diskTotal * 100 : null)
  const vms = $derived(health?.connection?.connected ? vmUse(health.capabilities?.vmHost) : undefined)
  const observed = $derived(isFresh ? `Updated ${age(health?.connection?.reportAt, serverNow)}` : report ? `Last known · ${age(health?.connection?.reportAt, serverNow)}` : 'No resource readings yet')
  const reading = (n: number | null, suffix = '%') => n == null ? '—' : `${n.toFixed(n < 10 ? 1 : 0)}${suffix}`
  const theatre = $derived(`${href}&theatre=1`)

  // A live structured chat reports the effort levels and the approval mode it can change now, where its machine
  // negotiates live controls or accepts YOLO sessions.
  const controllable = $derived(!!caps?.acpLiveControls || !!caps?.yolo)
  const canYolo = $derived(live && !!session.structured && !!caps?.yolo && !!CATALOGUE.find(agent => agent.id === session.tool)?.yolo)
  let controls = $state<ChatControls | null | undefined>(undefined)
  $effect(() => {
    const id = session.id, wanted = !!session.structured && live && controllable
    if (!wanted) { controls = null; return }
    const life = new AbortController()
    controls = undefined
    chatControls(id, life.signal).then(answer => { if (!life.signal.aborted) controls = answer.controls }, () => { if (!life.signal.aborted) controls = null })
    return () => life.abort()
  })
  const thought = $derived(controls?.options.find(option => option.category === 'thought_level'))
  // The levels this chat really offers, with the level it is on kept even if the report left it out.
  const efforts = $derived(thought ? [...new Set([...(thought.values ?? []), thought.current].filter(Boolean))].map(value => ({ value, label: value === 'default' ? 'Default effort' : effortLabel(value) })) : [])
  const configuring = $derived(!!controls?.configuring)

  // svelte-ignore state_referenced_locally
  let yolo = $state(!!session.yolo), yoloFor = '', yoloAsked = $state(false)
  $effect(() => {
    const key = `${session.id}:${!!session.yolo}`
    if (key !== yoloFor) { yoloFor = key; yolo = !!session.yolo; yoloAsked = false }
  })

  let busy = $state(''), notice = $state<{ text: string; bad?: boolean } | null>(null)

  async function setEffort(next: string) {
    if (!thought || busy || configuring || next === thought.current) return
    busy = 'effort'; notice = null
    try {
      const answer = await chatSetting(session.id, thought.id, next)
      controls = answer.controls
      notice = answer.error ? { text: answer.error, bad: true } : { text: 'Effort changed for this chat.' }
      if (!answer.error) await onchanged?.()
    } catch (e) {
      notice = { text: e instanceof Error ? e.message : 'That effort could not be changed.', bad: true }
    } finally { busy = '' }
  }

  async function setMode(next: 'ask' | 'yolo') {
    if (busy || configuring || next === (yolo ? 'yolo' : 'ask') || next === 'yolo' && yoloOff) return
    if (next === 'yolo' && !yoloAsked) { yoloAsked = true; notice = null; return }
    busy = 'mode'; yoloAsked = false; notice = null
    try {
      await setApprovalMode(session.id, next)
      yolo = next === 'yolo'
      notice = { text: next === 'yolo' ? 'YOLO is on: the agent acts without asking you.' : 'Ask me is on: every request waits for you.' }
      await onchanged?.()
    } catch (e) {
      notice = { text: e instanceof Error ? e.message : 'That approval mode was not changed.', bad: true }
    } finally { busy = '' }
  }
</script>

<div class="session-card" role="group" aria-label={`Details for ${session.title}`} style={`--card-colour:${projectColourHex(colour)}`}>
  <header>
    <span class="swatch" class:empty={!projectColourHex(colour) || projectColourHex(colour) === 'transparent'}></span>
    <strong>{session.title}</strong>
    <span class="state" data-status={sessionStatus(session)}>{word.word}</span>
  </header>
  <p class="where">{project ? `${project} · ` : ''}{host}{#if session.worktreeBranch}{' · '}<code>{session.worktreeBranch}</code>{/if}</p>
  <p class="age">{live ? `Running for ${shortAge(Math.max(0, serverNow - session.createdAt))}` : `Changed ${shortAge(Math.max(0, serverNow - session.updatedAt))} ago`}</p>
  {#if session.tool || session.model || session.effort}
    <p class="agent">{toolName(session.tool)}{session.model ? ` · ${modelLabel(session.model)}` : ''}{session.effort ? ` · ${effortWord(session.effort)} effort` : ''}{' '}<InterfaceMark {session} /></p>
  {/if}
  {#if usage}<p class="usage" class:low={usage.low}>Usage: {usage.label}</p>{/if}
  <dl class="resources">
    <div class="cpu"><dt>CPU</dt><dd>{cpu == null ? '—' : reading(cpu)}</dd><span class="meter" aria-hidden="true"><span style:width={`${Math.max(0, Math.min(100, cpu ?? 0))}%`}></span></span></div>
    <div class="memory"><dt>Memory</dt><dd>{reading(memory)}</dd><span class="meter" aria-hidden="true"><span style:width={`${Math.max(0, Math.min(100, memory ?? 0))}%`}></span></span></div>
    <div class="disk" title={disk == null ? undefined : `${bytes(disk)} free`}><dt>Disk</dt><dd>{reading(diskUsed)}</dd><span class="meter" aria-hidden="true"><span style:width={`${Math.max(0, Math.min(100, diskUsed ?? 0))}%`}></span></span></div>
    {#if vms}<div class="vms"><dt>microVMs</dt><dd>{vms.running} of {vms.max}</dd><span class="meter" aria-hidden="true"><span style:width={`${Math.min(100, vms.running / vms.max * 100)}%`}></span></span></div>{/if}
  </dl>

  {#if live && session.structured && (thought || canYolo)}
    <div class="controls">
      {#if thought && efforts.length}
        <label class="effort">Effort
          <select value={thought.current} disabled={configuring} onchange={event => void setEffort(event.currentTarget.value)}>
            {#each efforts as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
          </select>
        </label>
      {/if}
      {#if canYolo}
        <div class="approval" role="group" aria-label="Approvals">
          <span class:on={yolo}>{yolo ? 'YOLO' : 'Asks you'}</span>
          <!-- aria-disabled, not disabled: Ask me turns into this button, and the focus stays on it. -->
          <button type="button" class:yolo={!yolo} aria-disabled={!yolo && yoloOff ? 'true' : undefined} aria-describedby={!yolo && yoloOff ? `${id}-yolo-off` : undefined} onclick={() => void setMode(yolo ? 'ask' : 'yolo')}>{yolo ? 'Ask me' : yoloAsked ? 'Confirm YOLO' : 'YOLO'}</button>
          {#if yoloAsked && !yolo}<button type="button" onclick={() => (yoloAsked = false)}>Cancel</button>{/if}
        </div>
      {/if}
    </div>
    {#if canYolo && !yolo && yoloOff}<p class="caution" id={`${id}-yolo-off`}>{yoloOff}</p>
    {:else if canYolo && yoloAsked}<p class="caution">YOLO answers every request without asking you first.</p>{/if}
  {/if}
  {#if notice}<p class="notice" class:bad={notice.bad} role="status">{notice.text}</p>{/if}

  <footer>
    <span class:stale={!isFresh}>{observed}</span>
    <div class="actions">
      {#if onactions}<button type="button" class="more" aria-haspopup="menu" onclick={event => onactions(event)}>Actions</button>{/if}
      {#if live}<a href={theatre}>Theatre</a>{/if}
      <a class="open" href={href}>Open session <span aria-hidden="true">→</span></a>
    </div>
  </footer>
</div>

<style>
  .session-card { width: 100%; padding: 13px 16px 14px; color: var(--ink); font-size: 0.875rem; line-height: 1.45; }
  header { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .swatch { width: 8px; height: 8px; flex: none; border-radius: 50%; background: var(--card-colour); }
  .swatch.empty { display: none; }
  header strong { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 0.9375rem; }
  .state { flex: none; font-size: 0.875rem; padding: 1px 7px; border: 1px solid var(--status-edge); border-radius: 6px; color: var(--status-ink); background: var(--status-wash); font-weight: 600; }
  .where { margin: 6px 0 0; color: var(--muted); overflow-wrap: anywhere; }
  code { font-family: var(--mono); font-size: 0.875rem; }
  .age { margin: 2px 0 0; color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .agent { margin: 2px 0 0; color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; }
  .usage { margin: 2px 0 0; color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
  .usage.low { color: var(--warn); }
  .resources { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: 8px; margin: 9px 0 0; padding-top: 9px; border-top: 1px solid var(--line-soft); }
  .resources > div { display: grid; gap: 4px; min-width: 0; }
  dt { color: var(--muted); font-size: 0.875rem; }
  dd { margin: 0; font: 600 0.875rem/1.2 var(--mono); font-variant-numeric: tabular-nums; }
  .meter { display: block; height: 4px; border-radius: 2px; background: var(--line-soft); overflow: hidden; }
  .meter > span { display: block; height: 100%; border-radius: 2px; background: var(--accent); }
  .controls { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; margin-top: 10px; padding-top: 9px; border-top: 1px solid var(--line-soft); }
  .effort { display: inline-flex; align-items: center; gap: 6px; color: var(--muted); font-size: 0.875rem; }
  .effort select { min-height: 30px; padding: 2px 6px; border-radius: 7px; font: inherit; font-size: 0.875rem; background: var(--card); color: var(--ink); }
  .approval { display: inline-flex; align-items: center; gap: 6px; margin-left: auto; }
  .approval > span { color: var(--muted); font-size: 0.875rem; }
  .approval > span.on { color: var(--warn); font-weight: 600; }
  .approval button, .actions button, .actions a { display: inline-flex; align-items: center; min-height: 30px; padding: 0 9px; border: 1px solid var(--line); border-radius: 7px; background: transparent; color: var(--ink); font: 500 0.875rem var(--sans); text-decoration: none; cursor: pointer; white-space: nowrap; }
  .approval button.yolo { border-color: var(--warn); color: var(--warn); }
  .approval button:hover:not([aria-disabled='true']), .actions button:hover, .actions a:hover { border-color: var(--muted); }
  .approval button[aria-disabled='true'] { opacity: 0.55; cursor: default; }
  .caution { margin: 6px 0 0; color: var(--warn); font-size: 0.875rem; }
  .notice { margin: 8px 0 0; color: var(--good); font-size: 0.875rem; }
  .notice.bad { color: var(--bad); }
  footer { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; margin-top: 10px; padding-top: 9px; border-top: 1px solid var(--line-soft); font-size: 0.875rem; color: var(--muted); }
  footer .stale { color: var(--warn); }
  .actions { display: flex; align-items: center; gap: 6px; margin-left: auto; }
  .actions .open { gap: 6px; border-color: var(--accent); background: var(--accent); color: var(--accent-ink); font-weight: 600; }
  .actions .open:hover { border-color: var(--accent); background: color-mix(in srgb, var(--accent) 90%, var(--ink)); }
  .actions button:focus-visible, .actions a:focus-visible, .approval button:focus-visible, .effort select:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  @media (pointer: coarse) { .approval button, .actions button, .actions a { min-height: 44px; } }
</style>

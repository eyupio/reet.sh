<script lang="ts">
  import Sentence from '../Sentence.svelte'
  import InterfaceMark from '../sessions/InterfaceMark.svelte'
  import { HELD_SENTENCE, STOPPED_LINE, heldWork, statusLabel, stoppedWaiting, type SessionStatus } from '../sessionStatus'
  import type { HealthResponse, SessionStart, TerminalMachine, TerminalSession } from './api'
  import { machineResources, type MachineRow } from './machineRows'
  import { startLine, startTone } from './starts'

  // Sessions with no session open: what is running, to go back to, then a card for each machine, which opens a shell
  // there in one press. New session, in the row above, is the one filled button.
  let { heading, lede = '', running, starts, rows, machines, sessionsOn, health, now, starting, factory, agentOff, hostOf, onopen, onstart, onshell, onagent, ondetails }: {
    heading: string
    lede?: string
    running: { item: TerminalSession; status: SessionStatus }[]
    /** Those whose session is not there yet, which stand over the running ones; one that failed is in a list under them. */
    starts: SessionStart[]
    rows: MachineRow[]
    machines: readonly TerminalMachine[]
    /** How many sessions run on a machine, counting those in its microVMs. */
    sessionsOn: (agentId: string) => number
    health?: HealthResponse
    now: number
    starting: ReadonlySet<string>
    factory: boolean
    agentOff: boolean
    hostOf: (agentId: string) => string
    onopen: (session: TerminalSession) => void
    onstart: (start: SessionStart) => void
    onshell: (agentId: string) => void
    onagent: (opener: HTMLElement) => void
    /** Machine setup, where the chosen machine needs some. */
    ondetails?: () => void
  } = $props()

  const id = $props.id()
  const SHOWN = 8
  const failed = $derived(starts.filter(start => start.state === 'failed')), going = $derived(starts.filter(start => start.state !== 'failed'))
  const live = $derived(running.length + going.length)
  function osUserOf(row: MachineRow) {
    return machines.find(m => m.agentId === row.agentId)?.capabilities?.osUser
  }
  function resourcesOf(row: MachineRow) {
    return machineResources(health?.machines.find(m => m.agentId === row.agentId), now)
  }
  const count = (n: number) => n === 0 ? 'Nothing running' : n === 1 ? '1 session running' : `${n} sessions running`
  const levelWord = { normal: '', high: 'High', critical: 'Critical' } as const
</script>

{#snippet startRows(list: SessionStart[])}
  {#each list.slice(0, SHOWN) as start (start.requestId)}
    <li><button type="button" data-status={startTone(start)} onclick={() => onstart(start)}>
      <span class="dot" aria-hidden="true"></span>
      <span class="line"><span class="name">{start.title}</span><InterfaceMark session={start} /></span>
      <span class="where">{start.vm?.host ?? start.machine.host} · {startLine(start)}</span>
    </button></li>
  {/each}
{/snippet}
{#snippet more(all: number)}{#if all > SHOWN}<p class="more">{all - SHOWN} more in the sessions panel.</p>{/if}{/snippet}

<div class="start">
  <div class="inner">
    <div role="status"><h2>{heading}</h2>{#if lede}<p class="lede"><Sentence text={lede} /></p>{/if}</div>
    {#if ondetails}<button type="button" class="btn" onclick={ondetails}>View setup &amp; connection details</button>{/if}
    {#if live}
      <section aria-label="Running sessions">
        <h3>Running · {live}</h3>
        <ul class="running">
          {@render startRows(going)}
          {#each running.slice(0, Math.max(0, SHOWN - going.length)) as { item, status } (item.id)}
            <li><button type="button" data-status={status} data-held={heldWork(item) ? '' : undefined} data-stopped={stoppedWaiting(item) ? '' : undefined} onclick={() => onopen(item)}>
              {#if heldWork(item)}<span class="status-ring" aria-hidden="true"></span>{:else if stoppedWaiting(item)}<span class="status-mark" aria-hidden="true"></span>{:else}<span class="dot" aria-hidden="true"></span>{/if}
              <span class="line"><span class="name">{item.title}</span><InterfaceMark session={item} /></span>
              <span class="where">{hostOf(item.agentId)} · {status === 'waiting' ? 'Needs you' : statusLabel(status, heldWork(item), stoppedWaiting(item))}{#if heldWork(item)}<span class="vh">. {HELD_SENTENCE}</span>{:else if stoppedWaiting(item)}<span class="vh">. {STOPPED_LINE}</span>{/if}</span>
            </button></li>
          {/each}
        </ul>
        {@render more(live)}
      </section>
    {/if}
    {#if failed.length}
      <section aria-labelledby={`${id}-failed`}>
        <h3 id={`${id}-failed`}>Not started</h3>
        <ul class="running">{@render startRows(failed)}</ul>
        {@render more(failed.length)}
      </section>
    {/if}
    <section aria-labelledby={`${id}-shell`}>
      <h3 id={`${id}-shell`}>Open a shell on</h3>
      <ul class="cards">
        {#each rows as row (row.agentId)}
          {@const user = osUserOf(row)}
          {@const resources = row.word ? [] : resourcesOf(row)}
          {@const runningCount = sessionsOn(row.agentId)}
          {@const busy = starting.has(row.agentId)}
          <!-- The second click of a double-click is the same press. -->
          <li><button type="button" class="card" disabled={!!row.word} aria-busy={busy || undefined} onclick={event => { if (event.detail < 2) onshell(row.agentId) }}>
            <span class="head">
              <span class="host"><span class="online" class:on={row.online} aria-hidden="true"></span><b>{row.host}</b></span>
              {#if !row.word && user}<span class="user">{user}</span>{/if}
            </span>
            {#if row.word}
              <span class="why">{row.why}</span>
            {:else}
              {#if resources.length}
                <span class="metrics">
                  {#each resources as item (item.label)}
                    {@const word = item.count && item.level !== 'normal' ? 'Full' : levelWord[item.level]}
                    <span class="metric" data-level={item.level} title={[`${item.label} ${item.count ?? `${item.used}%`}`, word].filter(Boolean).join(' · ')}>
                      <span class="metric-label">{item.label}</span>
                      <span class="metric-value">{#if item.count}{item.count}{:else}{item.used}<span class="metric-unit">%</span>{/if}{#if word}<span class="vh"> ({word})</span>{/if}</span>
                      <span class="meter" aria-hidden="true"><span class="meter-fill" class:nonzero={item.used > 0} style:width={`${item.used}%`}></span></span>
                    </span>
                  {/each}
                </span>
              {/if}
              <span class="foot" class:active={runningCount > 0 && !busy} class:busy>{busy ? 'Starting…' : count(runningCount)}</span>
            {/if}
          </button></li>
        {/each}
      </ul>
    </section>
    <div class="others">
      <button type="button" class="btn" disabled={agentOff} onclick={event => onagent(event.currentTarget)}>Start an agent…</button>
      {#if factory}<a class="btn" href="/factory?outcome=1">New Factory outcome</a>{/if}
    </div>
  </div>
</div>

<style>
  .start { flex: 1; min-height: 0; overflow-y: auto; container-type: inline-size; }
  .inner { display: grid; gap: 28px; justify-items: start; max-width: 1080px; margin: 0 auto; padding: 36px 40px 40px; }
  h2 { margin: 0; font: 600 28px/1.2 var(--serif); }
  .lede { max-width: 62ch; margin: 8px 0 0; color: var(--ink-soft); }
  h3 { margin: 0 0 8px; font: 600 14px/1.3 var(--sans); color: var(--muted); }
  section { width: 100%; min-width: 0; }
  ul { list-style: none; margin: 0; padding: 0; }
  .running { border: 1px solid var(--line); border-radius: 10px; background: var(--card); overflow: hidden; }
  .running li + li { border-top: 1px solid var(--line-soft); }
  .running button { display: flex; align-items: center; gap: 12px; width: 100%; min-height: 46px; padding: 6px 16px; border: 0; background: none; color: var(--ink); font: 14px/1.4 var(--sans); text-align: left; cursor: pointer; }
  .running button:hover { background: var(--line-soft); }
  .running button:focus-visible { outline: 2px solid var(--accent-text); outline-offset: -2px; border-radius: 10px; }
  .status-ring { --ring: 8px; }
  .status-mark { margin-inline: -3px; }
  .dot { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--status, var(--good)); }
  .line { flex: 1 1 auto; display: flex; align-items: center; gap: 8px; min-width: 0; }
  .name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
  .where { flex: none; max-width: 45%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); }
  [data-status='waiting'] .where { color: var(--status-waiting); font-weight: 600; }
  .more { margin: 8px 0 0; color: var(--muted); font-size: 14px; }
  .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 260px), 1fr)); gap: 14px; }
  .cards li { display: grid; }
  .card { display: flex; flex-direction: column; gap: 14px; min-width: 0; min-height: 96px; padding: 16px; border: 1px solid var(--line); border-radius: 12px; background: var(--card); color: var(--muted); font: 14px/1.35 var(--sans); text-align: left; cursor: pointer; }
  .card:hover:not(:disabled) { border-color: var(--accent-text); background: var(--card-raised); box-shadow: var(--shadow); }
  .card:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .card[aria-busy='true'] { cursor: progress; }
  .card:disabled { cursor: default; background: none; border-color: var(--line-soft); }
  .head { display: flex; align-items: baseline; justify-content: space-between; gap: 10px; min-width: 0; }
  .host { flex: 1 1 auto; display: flex; align-items: center; gap: 9px; min-width: 0; color: var(--ink); font-size: 16px; line-height: 1.25; }
  .host b { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; letter-spacing: -0.01em; }
  .user { flex: 0 1 auto; max-width: 42%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 400 14px/1.25 var(--mono); color: var(--muted); }
  .card:disabled .host { color: var(--ink-soft); }
  .online { flex: none; width: 8px; height: 8px; box-sizing: border-box; border: 2px solid var(--muted); border-radius: 50%; }
  .online.on { border-color: var(--status-working); background: var(--status-working); }
  .why { margin: 0; color: var(--muted); line-height: 1.45; }
  .metrics { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
  /* A fourth figure does not fit beside the others on a card. */
  .metrics:has(> :nth-child(4)) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .metric { display: grid; gap: 3px; min-width: 0; }
  .metric-label { font-size: 14px; line-height: 1.2; font-weight: 400; color: var(--muted); }
  .metric-value { font-size: 16px; line-height: 1.2; font-weight: 600; font-variant-numeric: tabular-nums; letter-spacing: -0.01em; color: var(--ink); }
  .metric-unit { font-size: 14px; font-weight: 400; color: var(--muted); }
  .meter { display: block; height: 4px; margin-top: 3px; border-radius: 999px; background: var(--line); overflow: hidden; }
  .meter-fill { display: block; height: 100%; border-radius: inherit; background: var(--good); }
  .meter-fill.nonzero { min-width: 4px; }
  .metric[data-level='high'] .metric-value,
  .metric[data-level='high'] .metric-unit { color: var(--warn); }
  .metric[data-level='high'] .meter { background: color-mix(in srgb, var(--warn) 18%, var(--line)); }
  .metric[data-level='high'] .meter-fill { background: var(--warn); }
  .metric[data-level='critical'] .metric-value,
  .metric[data-level='critical'] .metric-unit { color: var(--bad); }
  .metric[data-level='critical'] .meter { background: color-mix(in srgb, var(--bad) 18%, var(--line)); }
  .metric[data-level='critical'] .meter-fill { background: var(--bad); }
  .foot { margin-top: auto; padding-top: 10px; border-top: 1px solid var(--line-soft); font-size: 14px; line-height: 1.3; font-variant-numeric: tabular-nums; color: var(--muted); }
  .foot.active { color: var(--ink-soft); }
  .foot.busy { color: var(--accent-text); font-weight: 500; }
  .others { display: flex; flex-wrap: wrap; gap: 10px; }
  .vh { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @media (prefers-reduced-motion: no-preference) {
    .card { transition: border-color 160ms var(--ease-out), background-color 160ms var(--ease-out), box-shadow 160ms var(--ease-out), transform 160ms var(--ease-out); }
    .card:active:not(:disabled) { transform: scale(0.99); }
    .meter-fill { transition: width 320ms var(--ease-out), background-color 160ms var(--ease-out); }
  }
  @media (forced-colors: active) {
    .meter { border: 1px solid CanvasText; }
    .meter-fill { background: Highlight; }
  }
  /* Where a title and its machine do not fit on one line, the machine goes under it. */
  @container (max-width: 560px) {
    .inner { gap: 22px; padding: 20px 14px 28px; }
    h2 { font-size: 24px; }
    .running button { flex-wrap: wrap; gap: 0 12px; min-height: 56px; }
    .line { flex-basis: calc(100% - 20px); width: 0; }
    .where { max-width: 100%; padding-left: 20px; }
  }
  @media (pointer: coarse) { .others .btn { min-height: 44px; } }
</style>

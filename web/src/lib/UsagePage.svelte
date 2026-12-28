<script lang="ts">
  import { onMount, tick, untrack } from 'svelte'
  import PageHeader from './PageHeader.svelte'
  import Skeleton from './Skeleton.svelte'
  import { UnauthorizedError } from './api'
  import { readView, showInAddress } from './listView'
  import { modelLabel } from './models'
  import { machinePlans } from './planLimits'
  import { chatToolName, terminalMachines, TerminalError, usageFor } from './terminal/api'
  import {
    GROUPINGS, PERIODS, VIEW_SECTIONS, agentPlans, changeWords, coversLine, keepPeriod, lowPlans, periodBefore, periodRange, readPeriod, sessionsOf, tokens, totalsLine, usageRows,
    type MachinePlanRead, type UsageAnswer, type UsageGroupBy, type UsagePeriod,
  } from './usage'
  import ControllerSources from './usage/ControllerSources.svelte'
  import PlanLimits from './usage/PlanLimits.svelte'
  import RunningLow from './usage/RunningLow.svelte'
  import TryAgain from './usage/TryAgain.svelte'
  import UsageBreakdown from './usage/UsageBreakdown.svelte'
  import UsageFactory from './usage/UsageFactory.svelte'
  import UsageSessions from './usage/UsageSessions.svelte'
  import UsageTrend from './usage/UsageTrend.svelte'

  // Usage: what is running low, what the agents used and where it went, what each plan has left, and what the controller
  // reads for itself. This file reads, keeps the address and says what failed; the parts in ./usage draw.
  let { userId = 0, timeZone = '', dateFormat = 'locale', cline = false, onsignedout }: {
    userId?: number; timeZone?: string; dateFormat?: string; /** /usage/cline: Cline's details, on all recorded days. */ cline?: boolean; onsignedout?: (e: unknown) => void
  } = $props()

  const REFRESH = 60_000
  const planTools = ['claude', 'codex', 'opencode', 'cline', 'antigravity', 'copilot', 'ollama']
  const FIRST: { by: UsageGroupBy } = { by: 'agent' }
  const store = () => { try { return localStorage } catch { return undefined } }

  let period = $state<UsagePeriod>(untrack(() => readPeriod(store(), userId)))
  let by = $state(readView(FIRST, { by: GROUPINGS.map(g => g.id) }, location.search).by)
  let chosen = $state<string | null>(null)
  let answer = $state<UsageAnswer | null>(null), answerPeriod = $state<UsagePeriod | null>(null)
  // `refreshing`: the last read was the minute's own, which nobody asked for or waits for.
  let loading = $state(true), refreshing = $state(false), failed = $state(false)
  // The period before, and which one it is and when it was read.
  let then = $state<UsageAnswer | null>(null), thenKey = '', thenAt = 0
  let machines = $state<MachinePlanRead[] | null>(null), machinesFailed = $state(false), checking = $state(false), plansLoading = false, plansSequence = 0
  let factoryRead = $state(false)
  let now = $state(Date.now()), readAt = 0
  let page = $state<HTMLElement>()

  const life = new AbortController()
  let request: AbortController | undefined, sequence = 0
  let earlier: AbortController | undefined
  const refused = (e: unknown) => e instanceof TerminalError && e.status === 401
  const signOut = () => { life.abort(); onsignedout?.(new UnauthorizedError()) }

  const zone = $derived(timeZone || Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC')
  const range = $derived({ ...periodRange(period, timeZone, now), tz: zone })
  const planRows = $derived(planTools.map(tool => ({ tool, name: chatToolName(tool), entries: machines ? agentPlans(tool, machines, now) : [] })))
  const low = $derived(lowPlans(planRows, now))
  const stale = $derived(answer !== null && answerPeriod !== period)
  // From the figures on screen, so the words move when they do.
  const change = $derived(answer && answerPeriod ? changeWords(answer, then, answerPeriod) : '')
  const totals = $derived(answer ? totalsLine(answer, timeZone, dateFormat) : '')
  const nothing = $derived(answer !== null && !answer.since)
  const rows = $derived(answer ? usageRows(answer, by) : [])
  const row = $derived(rows.find(r => r.key === chosen))
  // The figures on screen are still grouped by something else.
  const regrouping = $derived(by !== 'agent' && answer?.by !== by)
  const periodName = $derived(period === 'today' ? 'today' : `the last ${PERIODS.find(p => p.id === period)!.label}`)
  const nameOf = (tool: string) => answer?.agents.find(a => a.tool === tool)?.name ?? tool

  /** Reads the period's figures. A quiet read (the minute's refresh) keeps what is shown when it fails. */
  async function load(quiet = false) {
    request?.abort()
    const mine = request = new AbortController(), turn = ++sequence
    if (!quiet) loading = true
    refreshing = quiet && !failed
    const asked = period, range = periodRange(asked, timeZone, Date.now())
    try {
      const next = await usageFor(range.from, range.to, AbortSignal.any([life.signal, mine.signal]), zone, by)
      if (turn !== sequence) return
      answer = next; answerPeriod = asked; failed = false; readAt = Date.now()
      // A row that used nothing in this period has no sessions to show either.
      if (!rows.some(r => r.key === chosen)) chosen = null
      void compare(next, asked)
    } catch (e) {
      if (life.signal.aborted || mine.signal.aborted || turn !== sequence) return
      if (refused(e)) { signOut(); return }
      failed = true
    } finally {
      if (turn === sequence) loading = false
      now = Date.now()
    }
  }

  /** Reads the period before the one just read, at most once an hour while that stays the same. The page never waits for
   *  it, and says nothing when it can't be read or reet was not counting yet; one that failed is tried with the next read. */
  async function compare(next: UsageAnswer, asked: UsagePeriod) {
    const at = Date.now(), before = periodBefore(asked, timeZone, at), key = before && next.since && next.since <= before.from ? `${asked} ${before.from}` : ''
    if (key && key === thenKey && at - thenAt < 60 * REFRESH) return
    earlier?.abort()
    const mine = earlier = new AbortController()
    // One well past its hour was read before the page slept: it would be wrong beside figures read now.
    if (key !== thenKey || at - thenAt > 90 * REFRESH) then = null
    thenKey = key; thenAt = at
    if (!before || !key) return
    try {
      const read = await usageFor(before.from, before.to, AbortSignal.any([life.signal, mine.signal]))
      if (!mine.signal.aborted) then = read
    } catch {
      if (!mine.signal.aborted) { then = null; thenKey = '' }
    }
  }

  /** Reads which machines report sign-ins and each one's last answer, as the plan chips do. `refresh` has them read again.
   *  One a person pressed for is shown on its button, and takes over from the minute's own. */
  async function loadPlans(refresh = false, pressed = refresh) {
    if (checking || (plansLoading && !pressed)) return
    const turn = ++plansSequence
    plansLoading = true; checking = pressed
    try {
      const list = await terminalMachines(life.signal)
      const reads = await Promise.all(list.map(async machine => {
        const readsSignIns = machine.capabilities?.agentAccounts === true
        const kept = readsSignIns ? await machinePlans(machine.agentId, refresh && machine.ready) : null
        const previous = readsSignIns && !kept ? machines?.find(row => row.agentId === machine.agentId)?.answer : null
        return { agentId: machine.agentId, host: machine.host, reads: readsSignIns, terminalOff: machine.capabilities?.terminalEnabled === false, answer: kept ?? (previous ? { ...previous, state: 'failed' as const, sentence: 'The connector could not refresh this reading.' } : null), error: readsSignIns && kept === null }
      }))
      if (life.signal.aborted || turn !== plansSequence) return
      machines = reads; machinesFailed = false; now = Date.now()
    } catch (e) {
      if (life.signal.aborted || turn !== plansSequence) return
      if (refused(e)) { signOut(); return }
      machinesFailed = true
      if (machines) machines = machines.map(row => ({ ...row, answer: row.answer ? { ...row.answer, state: 'failed', sentence: 'reet could not check the connector.' } : null }))
    } finally {
      if (turn === plansSequence) plansLoading = checking = false
    }
  }

  function choose(next: UsagePeriod) {
    if (next === period) return
    period = next
    failed = false
    keepPeriod(store(), userId, next)
    now = Date.now()
    void load()
  }

  function group(next: UsageGroupBy) {
    if (next === by) return
    by = next
    chosen = null
    showInAddress(FIRST, { by })
    void load()
  }

  /** Takes the person, and their keyboard, to a place further down (or back up) the page. */
  async function go(to: string) {
    await tick()
    const place = page?.querySelector<HTMLElement>(to)
    place?.focus({ preventScroll: true })
    place?.scrollIntoView({ block: place.matches('h2') ? 'start' : 'center' })
  }

  function pick(key: string) {
    chosen = chosen === key ? null : key
    if (chosen !== null) void go('#usage-sessions')
  }

  /** Shows every session again, back at the row that was chosen, so the next one is at hand. */
  function unpick() {
    const from = `[data-usage-row="${CSS.escape(chosen ?? '')}"] .pick`
    chosen = null
    void go(from)
  }

  // An address can name a section. What stands above it is still being read, so the section is brought back into view each
  // time the page changes height, until the person moves or the first minute is over.
  let aim = $state(untrack(() => cline) ? VIEW_SECTIONS.sources : VIEW_SECTIONS[new URLSearchParams(location.search).get('view') ?? ''] ?? '')
  $effect(() => {
    if (!aim || !page) return
    const place = document.getElementById.bind(document, aim), stop = () => { aim = '' }
    const grown = new ResizeObserver(() => place()?.scrollIntoView())
    grown.observe(page)
    const moves = ['wheel', 'touchstart', 'pointerdown', 'keydown'] as const
    for (const move of moves) addEventListener(move, stop, { capture: true, passive: true })
    return () => { grown.disconnect(); for (const move of moves) removeEventListener(move, stop, { capture: true }) }
  })

  onMount(() => {
    void load()
    void loadPlans()
    // A quiet refresh each minute while the page is in view, and on coming back to it after a minute or more away.
    const refresh = () => {
      if (document.visibilityState !== 'visible') return
      now = Date.now()
      if (!loading) void load(true)
      void loadPlans()
    }
    // A tab nobody has seen yet keeps the section its address names, for when they come to it.
    const timer = setInterval(() => { if (document.visibilityState === 'visible') aim = ''; refresh() }, REFRESH)
    const visible = () => { if (document.visibilityState === 'visible' && Date.now() - readAt >= REFRESH) refresh() }
    document.addEventListener('visibilitychange', visible)
    return () => { life.abort(); request?.abort(); clearInterval(timer); document.removeEventListener('visibilitychange', visible) }
  })
</script>

<div class="usage" bind:this={page}>
  <PageHeader title="Usage" titleId="usage-title" lede="What your agents used, and what each plan has left.">
    {#snippet actions()}
      <div class="periods" role="group" aria-label="Period">
        {#each PERIODS as choice (choice.id)}
          <button type="button" class="period" aria-pressed={period === choice.id} onclick={() => choose(choice.id)}>{choice.label}</button>
        {/each}
      </div>
    {/snippet}
  </PageHeader>

  <RunningLow plans={low} onpick={key => void go(`[data-plan-key="${CSS.escape(key)}"]`)} onmore={() => void go('#usage-plans')} />

  {#if failed && (!answer || stale || !regrouping)}
    <div class="notice" role="alert">
      <p>Usage could not be read.{#if answer}{' '}The figures below are from the last read{stale ? ', for another period' : ''}.{/if}</p>
      <TryAgain busy={loading} to="usage-title" onretry={() => void load()} />
    </div>
  {/if}

  <!-- The period in one sentence, said when the person asks for another and when figures come after a failure, not at each
       minute's refresh. The figures below show it, so it is seen only when it is all there is. -->
  <div class:nothing class:panel={nothing}>
    <p class:vh={!nothing} data-usage-totals aria-live={refreshing ? 'off' : 'polite'}>{#if answer && !stale}{totals}{:else if loading}Reading usage for {periodName}…{/if}</p>
    {#if nothing || (failed && !answer)}<p class="detail" data-usage-dates>{coversLine(range, zone, dateFormat)}</p>{/if}
    {#if nothing}<a class="btn" href="/sessions">Open Sessions</a>{/if}
  </div>

  {#if !answer && loading}
    <Skeleton label="Reading usage…" shape="rows" count={6} />
  {:else if answer}
    <div class="activity" class:dim={stale} aria-busy={loading}>
      {#if !nothing}
        <UsageTrend {answer} {change} {zone} {dateFormat} longest={answerPeriod === 'quarter'} />
        <UsageBreakdown {answer} {rows} {by} {chosen} reading={regrouping} {loading} {failed} onby={group} onchoose={pick} onretry={() => void load()} />
      {/if}
      {#if answer.gaffer.length}
        <section data-usage-gaffer aria-labelledby="usage-gaffer">
          <div class="head"><h2 id="usage-gaffer">Gaffer’s model requests</h2></div>
          <ul class="panel models">
            {#each answer.gaffer as model (`${model.provider}/${model.model}`)}
              <li>
                <span class="model">{model.provider}{#if model.model}{` · ${modelLabel(model.model)}`}{/if}</span>
                <span class="num">{tokens(model.input + model.output)} {model.input + model.output === 1 ? 'token' : 'tokens'}</span>
                <span class="detail">{model.replies.toLocaleString('en-GB')} {model.replies === 1 ? 'reply' : 'replies'} · Input {tokens(model.input)} · Output {tokens(model.output)}</span>
              </li>
            {/each}
          </ul>
        </section>
      {/if}
    </div>
  {/if}

  <UsageFactory from={range.from} to={range.to} {zone} {timeZone} {dateFormat} bind:settled={factoryRead} {onsignedout} />

  <PlanLimits rows={planRows} {machines} failed={machinesFailed} {checking} {now} oncheck={refresh => void loadPlans(refresh, true)} />

  {#if answer && !nothing}
    <div class="activity" class:dim={stale} aria-busy={loading}>
      <UsageSessions sessions={row ? sessionsOf(answer.sessions, by, row.key) : answer.sessions} listed={answer.sessions.length} more={answer.more} only={row ? { by, name: row.name } : null}
        {nameOf} {timeZone} {dateFormat} onclear={unpick} />
      <p class="closing">These figures cover reports received from reet sessions. Counts are kept for 90 days. Plain terminals and usage while disconnected can leave gaps.</p>
    </div>
  {/if}

  <ControllerSources {period} {range} {dateFormat} {cline} wanted={aim === VIEW_SECTIONS.sources} placed={Boolean((answer || failed) && factoryRead && (machines || machinesFailed))} {onsignedout} />
</div>

<style>
  .nothing { display: grid; justify-items: start; gap: 12px; margin-bottom: 28px; padding: 20px; }
  .nothing p { margin: 0; }
  /* The dates alone, after a first read that failed. */
  div:not(.nothing) > .detail { margin-bottom: 28px; }
  .dim { opacity: .6; }
  .models { display: grid; margin: 0; padding: 0; list-style: none; }
  .models li { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 2px 12px; padding: 12px 16px; }
  .models li + li { border-top: 1px solid var(--line-soft); }
  .model { min-width: 0; font-weight: 600; font-size: 14px; overflow-wrap: anywhere; }
  .models .num { font-size: 14px; }
  .models .detail { grid-column: 1 / -1; font-variant-numeric: tabular-nums; }
  .closing { max-width: 72ch; margin: -12px 0 28px; color: var(--muted); font-size: 14px; line-height: 1.55; }

  /* What the parts in ./usage and the controller's three sources share: one card, one table, one meter. */
  :where(.usage) :global {
    section { margin-bottom: 28px; }
    .panel { min-width: 0; border: 1px solid var(--line); border-radius: 12px; background: var(--card); }
    .head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; min-height: 40px; margin: 0 0 8px; }
    h2 { margin: 0; font: 600 1.05rem/1.3 var(--sans); scroll-margin-top: 16px; }
    h3 { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; min-width: 0; margin: 0; font: 600 14px/1.5 var(--sans); overflow-wrap: anywhere; }
    h4 { display: flex; align-items: baseline; gap: 8px; margin: 20px 0 8px; font: 600 14px/1.3 var(--sans); }
    .intro { margin: -4px 0 12px; color: var(--muted); font-size: 14px; }
    .detail { margin: 0; color: var(--muted); font-size: 14px; font-weight: 400; overflow-wrap: anywhere; }
    .line { margin: 0; padding: 14px 16px; font-size: 14px; }
    .muted { color: var(--muted); }
    .bad { color: var(--bad); }
    .num { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }

    .periods { display: inline-flex; flex-wrap: wrap; max-width: 100%; padding: 3px; gap: 2px; border: 1px solid var(--line); border-radius: 10px; background: var(--card); }
    .period { min-height: 36px; padding: 0 14px; border: 0; border-radius: 7px; background: none; color: var(--muted); font: 500 14px/1 var(--sans); cursor: pointer; white-space: nowrap; }
    .period:hover { color: var(--ink); background: var(--tint); }
    .period[aria-pressed=true] { background: var(--ink); color: var(--bg); }

    .notice { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; margin: 0 0 16px; padding: 10px 12px; border: 1px solid var(--bad); border-radius: 8px; background: var(--card); }
    .notice p { margin: 0; color: var(--bad); font-size: 14px; }

    .meter { display: block; height: 4px; border-radius: 4px; background: var(--line); overflow: hidden; }
    .meter > span { display: block; height: 100%; border-radius: 4px; }

    .table-wrap { overflow-x: auto; }
    .table-wrap.boxed { border: 1px solid var(--line-soft); border-radius: 8px; }
    .boxed tbody th { min-width: 116px; }
    table { width: 100%; border-collapse: collapse; font-size: 14px; }
    thead th { padding: 10px 16px; border-bottom: 1px solid var(--line); color: var(--muted); font-weight: 600; text-align: left; white-space: nowrap; }
    tbody th, tbody td { padding: 12px 16px; border-bottom: 1px solid var(--line-soft); font-weight: 400; text-align: left; vertical-align: top; }
    tbody tr:last-child > * { border-bottom: 0; }
    th.num, td.num { text-align: right; }

    .cards { margin: 0; padding: 0; list-style: none; }
    .cards li { min-width: 0; padding: 12px 16px 14px; }
    .cards li + li { border-top: 1px solid var(--line-soft); }
    .cards dl { display: grid; gap: 8px 12px; margin: 8px 0 0; font-size: 14px; }
    .cards dt { color: var(--muted); }
    .cards dd { margin: 0; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }

    /* What there is nothing to show for, and why. */
    .reasons { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--line-soft); color: var(--muted); font-size: 14px; }
    .reasons li { display: flex; flex-wrap: wrap; gap: 0 8px; padding: 10px 16px; overflow-wrap: anywhere; }
    .reasons li + li { padding-top: 0; }
    .reasons strong { font-weight: 600; }

    .source p { margin: 0; font-size: 14px; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
    .failed { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 16px; }
    .btn[aria-disabled=true] { opacity: .6; cursor: progress; }
    @media (pointer: coarse) { .period, .btn { min-height: 44px; } }
    @media (max-width: 360px) { .period { padding: 0 9px; } }
  }
</style>

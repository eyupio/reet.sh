<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import PageHeader from './PageHeader.svelte'
  import { modelLabel } from './models'
  import Skeleton from './Skeleton.svelte'
  import AgentMark from './AgentMark.svelte'
  import OpencodeUsage from './OpencodeUsage.svelte'
  import ClineUsagePage from './ClineUsagePage.svelte'
  import OllamaCloudUsage from './OllamaCloudUsage.svelte'
  import { UnauthorizedError } from './api'
  import { readAgo } from './agentAccounts'
  import { dayLabel as sourceDayLabel } from './clineUsage'
  import { machinePlans } from './planLimits'
  import { formatWhen } from './time'
  import { chatToolName, terminalMachines, TerminalError, usageFor } from './terminal/api'
  import {
    GROUPINGS, PERIODS, USAGE_VIEWS, agentPlans, agentTokens, contextLeftText, dayLabel, groupFigures, keepPeriod, periodRange, planLines, planNote, planSentence, readPeriod, usageView,
    sessionHref, sessionTitle, tokens, totalsLine, type MachinePlanRead, type UsageAnswer, type UsageGroupBy, type UsagePeriod, type UsageView,
  } from './usage'

  let { userId = 0, timeZone = '', dateFormat = 'locale', onsignedout }: {
    userId?: number; timeZone?: string; dateFormat?: string; onsignedout?: (e: unknown) => void
  } = $props()

  const REFRESH = 60_000
  const planTools = ['claude', 'codex', 'opencode', 'cline', 'antigravity', 'copilot', 'ollama']
  const currentView = () => typeof location === 'undefined' ? 'plans' : usageView(new URL(location.href).searchParams.get('view'))
  const store = () => { try { return localStorage } catch { return undefined } }

  let period = $state<UsagePeriod>(untrack(() => readPeriod(store(), userId)))
  let selected = $state<UsageView>(untrack(currentView))
  let by = $state<UsageGroupBy>('agent')
  let answer = $state<UsageAnswer | null>(null), answerPeriod = $state<UsagePeriod | null>(null)
  let loading = $state(true), failed = $state(false)
  let machines = $state<MachinePlanRead[] | null>(null), machinesFailed = $state(false), plansLoading = $state(false)
  let now = $state(Date.now()), readAt = 0
  let narrow = $state(typeof matchMedia === 'function' && matchMedia('(max-width: 699px)').matches)

  const life = new AbortController()
  let request: AbortController | undefined, sequence = 0
  const refused = (e: unknown) => e instanceof TerminalError && e.status === 401
  const signOut = () => { life.abort(); onsignedout?.(new UnauthorizedError()) }

  const range = $derived({ ...periodRange(period, timeZone, now), tz: timeZone || Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC' })
  const dates = $derived(`${dayLabel(range.from, range.tz, dateFormat)}${period === 'today' ? '' : ` to ${dayLabel(range.to - 1, range.tz, dateFormat)}`} · ${range.tz}`)
  const ranked = $derived([...(answer?.agents ?? [])].sort((a, b) => (b.input + b.output) - (a.input + a.output)))
  const active = $derived(ranked.filter(agent => agent.sessions || agent.cached || agent.input || agent.output))
  const inactive = $derived(ranked.filter(agent => !active.includes(agent)))
  const planRows = $derived(planTools.map(tool => ({ tool, name: chatToolName(tool), entries: machines ? agentPlans(tool, machines, now) : [] })))
  const peak = $derived(Math.max(1, ...(answer?.days ?? []).map(day => day.input + day.output)))
  const stale = $derived(answer !== null && answerPeriod !== period)
  const totals = $derived(answer ? totalsLine(answer, timeZone, dateFormat) : '')
  const periodName = $derived(PERIODS.find(p => p.id === period)?.label ?? 'Today')
  const nameOf = (tool: string) => answer?.agents.find(a => a.tool === tool)?.name ?? tool

  /** Reads the period's figures. A quiet read (the minute's refresh) keeps what is shown when it fails. */
  async function load(quiet = false) {
    request?.abort()
    const mine = request = new AbortController(), turn = ++sequence
    if (!quiet) loading = true
    const asked = period, range = periodRange(asked, timeZone, Date.now())
    try {
      const next = await usageFor(range.from, range.to, AbortSignal.any([life.signal, mine.signal]), timeZone || Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC', by)
      if (turn !== sequence) return
      answer = next; answerPeriod = asked; failed = false; readAt = Date.now()
    } catch (e) {
      if (life.signal.aborted || mine.signal.aborted || turn !== sequence) return
      if (refused(e)) { signOut(); return }
      failed = true
    } finally {
      if (turn === sequence) loading = false
      now = Date.now()
    }
  }

  /** Reads which machines report sign-ins and each one's last answer, as the plan chips do. */
  async function loadPlans(refresh = false) {
    if (plansLoading) return
    plansLoading = true
    try {
      const list = await terminalMachines(life.signal)
      const reads = await Promise.all(list.map(async machine => {
        const readsSignIns = machine.capabilities?.agentAccounts === true
        const kept = readsSignIns ? await machinePlans(machine.agentId, refresh && machine.ready) : null
        const previous = readsSignIns && !kept ? machines?.find(row => row.agentId === machine.agentId)?.answer : null
        return { agentId: machine.agentId, host: machine.host, reads: readsSignIns, terminalOff: machine.capabilities?.terminalEnabled === false, answer: kept ?? (previous ? { ...previous, state: 'failed' as const, sentence: 'The connector could not refresh this reading.' } : null), error: readsSignIns && kept === null }
      }))
      if (life.signal.aborted) return
      machines = reads; machinesFailed = false; now = Date.now()
    } catch (e) {
      if (life.signal.aborted) return
      if (refused(e)) { signOut(); return }
      machinesFailed = true
      if (machines) machines = machines.map(row => ({ ...row, answer: row.answer ? { ...row.answer, state: 'failed', sentence: 'reet could not check the connector.' } : null }))
    } finally {
      plansLoading = false
    }
  }

  function choose(next: UsagePeriod) {
    if (next === period) return
    period = next
    keepPeriod(store(), userId, next)
    now = Date.now()
    if (selected === 'activity') void load()
  }

  function group(next: UsageGroupBy) {
    if (next === by) return
    by = next
    void load()
  }

  /** A model's stored name in words; machines and projects arrive named, or as "No machine" and "No project". */
  const groupName = (name: string) => by === 'model' ? (name === 'No model' ? name : modelLabel(name)) : name

  function show(next: UsageView) {
    if (next === selected) return
    selected = next
    const url = new URL(location.href)
    if (next === 'plans') url.searchParams.delete('view')
    else url.searchParams.set('view', next)
    history.replaceState(history.state, '', url)
    now = Date.now()
    if (next === 'activity') void load()
    if (next === 'plans') void loadPlans()
  }

  onMount(() => {
    if (selected === 'activity') void load()
    if (selected === 'plans') void loadPlans()
    const media = typeof matchMedia === 'function' ? matchMedia('(max-width: 699px)') : null
    const width = () => { narrow = media?.matches ?? false }
    media?.addEventListener?.('change', width)
    // A quiet refresh each minute while the page is in view, and on coming back to it after a minute or more away.
    const tick = () => {
      if (document.visibilityState !== 'visible') return
      now = Date.now()
      if (selected === 'activity' && !loading) void load(true)
      if (selected === 'plans') void loadPlans()
    }
    const timer = setInterval(tick, REFRESH)
    const visible = () => { if (document.visibilityState === 'visible' && Date.now() - readAt >= REFRESH) tick() }
    document.addEventListener('visibilitychange', visible)
    return () => { life.abort(); request?.abort(); clearInterval(timer); document.removeEventListener('visibilitychange', visible); media?.removeEventListener?.('change', width) }
  })
</script>

<PageHeader title="Usage">
  {#snippet actions()}
    <div class="periods" role="group" aria-label="Usage view">
      {#each USAGE_VIEWS as view (view.id)}
        <button type="button" class="period" aria-pressed={selected === view.id} onclick={() => show(view.id)}>{view.label}</button>
      {/each}
    </div>
  {/snippet}
</PageHeader>

{#if selected !== 'plans'}
  <div class="range-tools">
    <div class="periods" role="group" aria-label="Period">
      {#each PERIODS as choice (choice.id)}
        <button type="button" class="period" aria-pressed={period === choice.id} onclick={() => choose(choice.id)}>{choice.label}</button>
      {/each}
    </div>
    <p>{dates}</p>
    {#if selected === 'activity'}
      <div class="periods" role="group" aria-label="Group by">
        {#each GROUPINGS as choice (choice.id)}
          <button type="button" class="period" aria-pressed={by === choice.id} onclick={() => group(choice.id)}>{choice.label}</button>
        {/each}
      </div>
    {/if}
  </div>
{/if}

{#if selected === 'plans'}
  <div class="plan-heading">
    <p>Allowances apply to each provider account. The machine shown is where reet read it.</p>
    <button type="button" class="btn quiet" disabled={plansLoading} onclick={() => void loadPlans(true)}>{plansLoading ? 'Checking…' : 'Check plan limits'}</button>
  </div>
  <div class="plan-grid">
    {#each planRows as row (row.tool)}
      <section class="card plan-card" data-usage-plan-agent={row.tool} aria-labelledby={`usage-plan-${row.tool}`}>
        <h2 id={`usage-plan-${row.tool}`}><AgentMark tool={row.tool} size={20} />{row.name}</h2>
        {#each row.entries as entry (entry.key)}
          {@const note = planNote(entry, row.name, now)}
          <div class="plan" class:stale={entry.stale} data-plan={entry.account.account ?? entry.host}>
            {#if entry.account.account || entry.account.plan || entry.stale}
              <p class="who">
                {#if entry.account.account}<span class="account">{entry.account.account}</span>{/if}
                {#if entry.account.plan}<span class="pill">{entry.account.plan[0].toUpperCase() + entry.account.plan.slice(1)} plan</span>{/if}
                {#if entry.stale}<span class="pill">Last known</span>{/if}
              </p>
            {/if}
            <ul class="windows" aria-label={`${row.name} plan left`}>
              {#each planLines(entry, now) as line (line.key)}
                <li class:low={line.low && !entry.stale} class:expired={line.expired}>
                  <span class="words">{line.words}</span>
                  <span class="meter" role="meter" aria-label={`${line.name} left`} aria-valuemin={0} aria-valuemax={100} aria-valuenow={line.left} aria-valuetext={`${entry.stale || line.expired ? 'Last known ' : ''}${line.left}% left`}><span style:width={line.left > 0 ? `max(4px, ${line.left}%)` : '0'}></span></span>
                </li>
              {/each}
            </ul>
            <p class="source">Provider reading via {entry.host}{readAgo(entry.account.limitsAt, now) ? ` ${readAgo(entry.account.limitsAt, now)}` : ''}.</p>
            {#if note}<p class="source" data-plan-note>{note}</p>{/if}
          </div>
        {:else}
          {#if machines}<p class="why" data-plan-why>{planSentence(row.tool, row.name, machines, now)}</p>
          {:else if machinesFailed}<p class="why" data-plan-why>reet could not read your machines’ sign-ins.</p>
          {:else}<p class="why muted">Reading sign-ins…</p>{/if}
        {/each}
      </section>
    {/each}
  </div>
{:else if selected === 'sources'}
  <p class="source-intro">Controller history may include work outside reet.</p>
  <OllamaCloudUsage {period} {onsignedout} />
  {#key range.from + ':' + range.to + ':' + range.tz}
    <OpencodeUsage {range} {onsignedout} />
    <ClineUsagePage embedded {range} {onsignedout} />
  {/key}
{:else}
<p class="totals" data-usage-totals aria-live="polite">{#if answer && !stale}{totals}{:else if loading}Reading usage for {periodName.toLowerCase() === 'today' ? 'today' : `the last ${periodName}`}…{/if}</p>

{#if failed}
  <div class="notice bad" role="alert">
    <p>Usage could not be read.{#if answer} The figures below are from the last read{stale ? ', for another period' : ''}.{/if}</p>
    <button type="button" class="btn" onclick={() => void load()} disabled={loading}>{loading ? 'Trying…' : 'Try again'}</button>
  </div>
{/if}

{#if !answer && loading}
  <Skeleton label="Reading usage…" shape="cards" count={3} height="160px" />
{:else if answer}
  {@const view = answer}
  <div class="body" class:dim={stale} aria-busy={loading}>
    {#if view.days && view.days.length > 1 && view.days.some(day => day.reports)}
      <details class="trend">
        <summary>Reported tokens by day</summary>
        <table>
          <thead><tr><th scope="col">Day</th><th scope="col" class="num">Reported tokens</th><th scope="col"><span class="sr-only">Relative volume</span></th></tr></thead>
          <tbody>
            {#each view.days as day (day.date)}
              <tr>
                <th scope="row">{sourceDayLabel(day.date)}</th>
                <td class="num">{day.reports ? tokens(day.input + day.output) : 'No reports'}</td>
                <td class="bar-cell"><span class="day-bar" aria-hidden="true" style:width={`${100 * (day.input + day.output) / peak}%`}></span></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </details>
    {/if}
    {#if view.by && view.by !== 'agent' && view.by === by}
      <section class="agents" data-usage-groups={view.by} aria-labelledby="usage-groups">
        <h2 id="usage-groups">Reported tokens by {by}</h2>
        {#if view.groups?.length}
          <ul class="agent-rows">
            {#each view.groups as row (row.key)}
              {@const figures = groupFigures(row)}
              <li data-usage-group={row.key}>
                <h3>{groupName(row.name)}</h3>
                <div data-tokens>
                  <strong data-figure>{tokens(row.input + row.output)} {row.input + row.output === 1 ? 'token' : 'tokens'}</strong>
                  <p class="detail">{figures.detail}</p>
                  {#if figures.cost}<p class="detail" data-cost>{figures.cost}</p>{/if}
                </div>
              </li>
            {/each}
          </ul>
        {:else}
          <p class="line">No tokens were reported in this period.</p>
        {/if}
      </section>
    {:else}
    <section class="agents" aria-labelledby="usage-agents">
      <h2 id="usage-agents">Agent activity in reet</h2>
      {#if active.length}
        <ul class="agent-rows">{#each active as agent (agent.tool)}{@render activity(agent)}{/each}</ul>
      {/if}
      {#if inactive.length}
        <details class="inactive" open={!active.length}>
          <summary>Agents with no reported activity</summary>
          <ul class="agent-rows">{#each inactive as agent (agent.tool)}{@render activity(agent)}{/each}</ul>
        </details>
      {/if}
    </section>
    {/if}

    <section class="card gaffer" data-usage-gaffer aria-labelledby="usage-gaffer">
      <h2 id="usage-gaffer">Gaffer’s model requests</h2>
      {#if view.gaffer.length}
        <ul class="models">
          {#each view.gaffer as row (`${row.provider}/${row.model}`)}
            <li>
              <span class="model">{row.provider}{#if row.model}{` · ${modelLabel(row.model)}`}{/if}</span>
              <span class="num">{tokens(row.input + row.output)} {row.input + row.output === 1 ? 'token' : 'tokens'}</span>
              <span class="detail">{row.replies.toLocaleString('en-GB')} {row.replies === 1 ? 'reply' : 'replies'} · Input {tokens(row.input)} · Output {tokens(row.output)}</span>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="line">Gaffer made no model requests in this period.</p>
      {/if}
    </section>

    <section class="sessions" data-usage-sessions aria-labelledby="usage-sessions">
      <h2 id="usage-sessions">Sessions in this period</h2>
      {#if !view.sessions.length}
        <p class="line">No session reported tokens in this period.</p>
      {:else if narrow}
        <ul class="cards" aria-labelledby="usage-sessions">
          {#each view.sessions as row (row.id)}
            {@const href = sessionHref(row)}
            {@const context = contextLeftText(row)}
            <li class="card row" data-session={row.id}>
              <p class="title">
                {#if href}<a {href}>{sessionTitle(row, nameOf(row.tool))}</a>{:else}<span>{sessionTitle(row, nameOf(row.tool))}</span>{/if}
                {#if row.factory}<span class="mark">Factory</span>{/if}
              </p>
              {#if row.archived}<p class="removed">Removed from history</p>{/if}
              <p class="meta">{nameOf(row.tool)}{row.model ? ` · ${modelLabel(row.model)}` : ''}{row.host ? ` · ${row.host}` : ''}</p>
              <dl>
                <div><dt>Tokens</dt><dd class="num">{tokens(row.input + row.output)}</dd></div>
                <div><dt>Context</dt><dd class="num">{context || '—'}</dd></div>
                <div><dt>Last activity</dt><dd>{formatWhen(row.lastAt, timeZone, dateFormat)}</dd></div>
              </dl>
            </li>
          {/each}
        </ul>
      {:else}
        <div class="table-wrap">
          <table aria-labelledby="usage-sessions">
            <thead>
              <tr><th scope="col">Session</th><th scope="col">Latest agent</th><th scope="col">Latest model</th><th scope="col">Machine</th><th scope="col" class="num">Tokens</th><th scope="col" class="num">Context left</th><th scope="col">Last activity</th></tr>
            </thead>
            <tbody>
              {#each view.sessions as row (row.id)}
                {@const href = sessionHref(row)}
                <tr data-session={row.id}>
                  <th scope="row" class="title">
                    {#if href}<a {href}>{sessionTitle(row, nameOf(row.tool))}</a>{:else}<span>{sessionTitle(row, nameOf(row.tool))}</span>{/if}
                    {#if row.factory}<span class="mark">Factory</span>{/if}
                    {#if row.archived}<span class="removed">removed from history</span>{/if}
                  </th>
                  <td>{nameOf(row.tool)}</td>
                  <td class="model">{modelLabel(row.model) || '—'}</td>
                  <td>{row.host || '—'}</td>
                  <td class="num">{tokens(row.input + row.output)}</td>
                  <td class="num">{contextLeftText(row) || '—'}</td>
                  <td class="when">{formatWhen(row.lastAt, timeZone, dateFormat)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
      {#if view.more}<p class="more">Showing the latest {view.sessions.length} sessions; more reported tokens in this period.</p>{/if}
    </section>
  </div>
{/if}

<p class="closing">Activity covers reports received from reet sessions. Counts are kept for 90 days. Plain terminals and usage while disconnected can leave gaps.</p>
{/if}

{#snippet activity(agent: UsageAnswer['agents'][number])}
  {@const used = agentTokens(agent)}
  <li data-usage-agent={agent.tool}>
    <h3><AgentMark tool={agent.tool} size={18} /><span>{agent.name}</span></h3>
    <div data-tokens>
      {#if used.figure}<strong data-figure>{used.figure}</strong>{/if}
      <p class="line">{used.line}</p>
      {#if used.detail}<p class="detail">{used.detail}</p>{/if}
      {#if used.cost}<p class="detail" data-cost>{used.cost}</p>{/if}
      {#if used.note}<p class="detail" data-retired>{used.note}</p>{/if}
    </div>
  </li>
{/snippet}

<style>
  .periods { display: inline-flex; padding: 3px; gap: 2px; border: 1px solid var(--line); border-radius: 10px; background: var(--card); }
  .period { min-height: 36px; padding: 0 14px; border: 0; border-radius: 7px; background: none; color: var(--muted); font: 500 14px/1 var(--sans); cursor: pointer; white-space: nowrap; }
  .period:hover { color: var(--ink); background: var(--tint); }
  .period[aria-pressed=true] { background: var(--ink); color: var(--bg); }
  .period:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  @media (pointer: coarse) { .period { min-height: 44px; } }

  .totals { min-height: 1.5em; margin: -8px 0 20px; color: var(--ink); font: 500 1rem/1.5 var(--sans); font-variant-numeric: tabular-nums; }
  .notice { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; margin: 0 0 20px; padding: 10px 12px; border: 1px solid var(--bad); border-radius: 8px; background: var(--card); }
  .notice p { margin: 0; color: var(--bad); font-size: 14px; }
  .body.dim { opacity: .6; }
  h2 { display: flex; align-items: center; gap: 8px; margin: 0 0 12px; font: 600 1.05rem/1.3 var(--sans); }
  h3 { display: flex; align-items: center; gap: 8px; margin: 0; font: 600 1rem/1.3 var(--sans); }
  .agents, .gaffer, .sessions { margin-bottom: 28px; }
  .plan-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 340px), 1fr)); gap: 12px; }
  .card { min-width: 0; padding: 14px 16px; border: 1px solid var(--line-soft); border-radius: 12px; background: var(--card); }
  .plan-card { display: grid; align-content: start; gap: 12px; }
  .plan-card h2 { margin: 0; }
  .plan { display: grid; gap: 6px; }
  .who { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; margin: 0; min-width: 0; }
  .account { min-width: 0; overflow-wrap: anywhere; font-weight: 500; }
  .pill { flex: none; padding: 1px 8px; border: 1px solid var(--line); border-radius: 999px; color: var(--muted); font-size: 14px; line-height: 20px; }
  .windows { display: grid; gap: 8px; margin: 0; padding: 0; list-style: none; }
  .windows li { display: grid; gap: 4px; }
  .words { font-size: 14px; font-variant-numeric: tabular-nums; }
  .meter { display: block; height: 4px; border-radius: 4px; background: var(--line); overflow: hidden; }
  .meter > span { display: block; height: 100%; border-radius: 4px; background: var(--good); }
  .windows li.low .words { color: var(--warn); font-weight: 600; }
  .windows li.low .meter > span { background: var(--warn); }
  .plan.stale .words, .windows li.expired .words { color: var(--muted); font-weight: 500; }
  .plan.stale .meter > span, .windows li.expired .meter > span { background: var(--muted); }
  .source, .why, .detail, .more, .removed { margin: 0; color: var(--muted); font-size: 14px; overflow-wrap: anywhere; }
  .why { color: var(--ink); }
  .why.muted { color: var(--muted); }
  .line { margin: 0; font-variant-numeric: tabular-nums; }
  .muted { color: var(--muted); }

  .models { display: grid; gap: 10px; margin: 0; padding: 0; list-style: none; }
  .models li { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 2px 12px; }
  .models .model { min-width: 0; overflow-wrap: anywhere; }
  .models .detail { grid-column: 1 / -1; font-variant-numeric: tabular-nums; }
  .num { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }

  .table-wrap { overflow-x: auto; border: 1px solid var(--line-soft); border-radius: 12px; background: var(--card); }
  table { width: 100%; border-collapse: collapse; font-size: 14px; }
  thead th { padding: 10px 12px; border-bottom: 1px solid var(--line); color: var(--muted); font-weight: 600; text-align: left; white-space: nowrap; }
  thead th.num { text-align: right; }
  tbody th, tbody td { padding: 10px 12px; border-bottom: 1px solid var(--line-soft); vertical-align: top; text-align: left; font-weight: 400; }
  tbody tr:last-child th, tbody tr:last-child td { border-bottom: 0; }
  tbody td.num { text-align: right; }
  .title { min-width: 9rem; overflow-wrap: anywhere; font-weight: 500; }
  td.model { white-space: nowrap; color: var(--muted); }
  td.when { min-width: 7rem; color: var(--muted); }
  .title a { color: var(--ink); text-decoration: underline; text-decoration-color: var(--line-strong); text-underline-offset: 3px; }
  .title a:hover { text-decoration-color: currentColor; }
  .title a:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: 3px; }
  .mark { display: inline-block; margin-left: 6px; padding: 0 7px; border: 1px solid var(--line); border-radius: 999px; color: var(--muted); font-size: 14px; line-height: 20px; font-weight: 500; vertical-align: 1px; }
  .title .removed { display: block; font-weight: 400; }

  .cards { display: grid; gap: 10px; margin: 0; padding: 0; list-style: none; }
  .row .title { margin: 0; min-width: 0; }
  .row .title a { display: inline-flex; align-items: center; min-height: 44px; }
  .row .meta { margin: 2px 0 0; color: var(--muted); font-size: 14px; overflow-wrap: anywhere; }
  .row dl { display: grid; grid-template-columns: repeat(3, minmax(0, auto)); justify-content: space-between; gap: 8px 12px; margin: 10px 0 0; }
  .row dl div { min-width: 0; }
  .row dt { color: var(--muted); font-size: 14px; }
  .row dd { margin: 0; font-size: 14px; font-variant-numeric: tabular-nums; text-align: left; white-space: normal; }

  .range-tools, .plan-heading { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; margin: 0 0 16px; }
  .range-tools p, .plan-heading p, .source-intro { margin: 0; color: var(--muted); font-size: 14px; }
  .source-intro { margin-bottom: 16px; }
  .plan-heading button, .inactive summary, .trend summary { min-height: 44px; }
  .agent-rows { list-style: none; padding: 0; margin: 0; border: 1px solid var(--line-soft); border-radius: 12px; background: var(--card); }
  .agent-rows li { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.5fr); gap: 8px 14px; align-items: start; padding: 10px 14px; }
  .agent-rows li + li { border-top: 1px solid var(--line-soft); }
  .agent-rows strong { font-variant-numeric: tabular-nums; }
  .inactive { margin: 6px 0 0; }
  .inactive summary, .trend summary { align-content: center; cursor: pointer; }
  .trend { margin: 0 0 12px; }
  .trend table { max-width: 640px; }
  .bar-cell { width: 40%; }
  .day-bar { display: block; height: 8px; border-radius: 4px; background: var(--accent); }
  .closing { max-width: 72ch; margin: 8px 0 0; color: var(--muted); font-size: 14px; line-height: 1.55; }
  @media (max-width: 420px) { .row dl { grid-template-columns: 1fr 1fr; } }
</style>

<script lang="ts">
  import { dayLabel } from '../time'
  import { tokens, totalsOf, type UsageAnswer, type UsageDay } from '../usage'

  // The period in figures, and the tokens of each of its days. Today has one day, so it has no chart.
  let { answer, change, zone, dateFormat, longest }: {
    answer: UsageAnswer
    /** How the period compares with the one before; '' when that can't be said. */
    change: string
    zone: string
    dateFormat: string
    /** The period is as long as reports are kept. */
    longest: boolean
  } = $props()

  const totals = $derived(totalsOf(answer))
  const used = (day: UsageDay) => day.input + day.output
  const days = $derived(answer.days && answer.days.length > 1 && answer.days.some(used) ? answer.days : [])
  const peak = $derived(days.reduce((most, day) => used(day) > used(most) ? day : most, days[0]))
  const middle = $derived(Math.floor(days.length / 2))
  const figure = (day: UsageDay) => `${tokens(used(day))} ${used(day) === 1 ? 'token' : 'tokens'}`
  const date = (day: UsageDay) => dayLabel(day.date, 'UTC', dateFormat, true)
  const covers = $derived([
    `${dayLabel(answer.from, zone, dateFormat)}${answer.to - answer.from > 36 * 60 * 60_000 ? ` to ${dayLabel(answer.to - 1, zone, dateFormat)}` : ''}`,
    zone,
    ...(answer.since > answer.from ? [`counted since ${dayLabel(answer.since, zone, dateFormat)}`] : []),
  ].join(' · '))

  let asTable = $state(false)
  // The day under the pointer, the one with the focus, and the one Tab comes back to.
  let over = $state<number | null>(null), focused = $state<number | null>(null), stop = $state<number | null>(null)
  let plot = $state<HTMLElement>()
  const shown = $derived(days[over ?? focused ?? -1])
  const home = $derived(Math.min(stop ?? days.length - 1, days.length - 1))

  // A bar is narrower than a finger, so the day is worked out from where the pointer is over the whole chart.
  function pick(event: PointerEvent) {
    const box = plot!.getBoundingClientRect()
    over = Math.max(0, Math.min(days.length - 1, Math.floor((event.clientX - box.left) / box.width * days.length)))
  }
  // A finger that has gone leaves its day showing; a mouse takes it along.
  function leave(event: PointerEvent) { if (event.pointerType === 'mouse') over = null }
  function keys(event: KeyboardEvent, at: number) {
    const to = event.key === 'ArrowRight' ? at + 1 : event.key === 'ArrowLeft' ? at - 1 : event.key === 'Home' ? 0 : event.key === 'End' ? days.length - 1 : null
    if (to === null || event.ctrlKey || event.metaKey || event.altKey) return
    event.preventDefault()
    over = null
    plot!.querySelectorAll('button')[Math.max(0, Math.min(days.length - 1, to))].focus()
  }
</script>

<section class="panel trend" class:chart={days.length} data-usage-trend aria-label="Usage in this period">
  <dl>
    <div class="lead"><dt>Tokens</dt><dd data-total="tokens">{tokens(totals.tokens)}</dd>{#if change}<dd class="detail" data-usage-change>{change[0].toUpperCase() + change.slice(1)}</dd>{/if}</div>
    <div><dt>Sessions</dt><dd data-total="sessions">{totals.sessions.toLocaleString('en-GB')}</dd></div>
    {#if totals.thought}<div><dt>Reasoning</dt><dd data-total="reasoning">{tokens(totals.thought)}</dd></div>{/if}
    {#if totals.cost}<div><dt>Cost agents reported</dt><dd data-total="cost">{totals.cost}</dd></div>{/if}
  </dl>
  {#if days.length}
    <div class="days">
      <div class="top">
        <h2 id="usage-days">Tokens a day</h2>
        {#if !asTable}<p data-usage-day>{#if shown}{date(shown)} <strong>{figure(shown)}</strong>{:else}Most on {date(peak)} <strong>{figure(peak)}</strong>{/if}</p>{/if}
        <button type="button" class="btn quiet" onclick={() => { asTable = !asTable; over = null }}>{asTable ? 'Show as a chart' : 'Show as a table'}</button>
      </div>
      {#if asTable}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex (a long table scrolls in its box, so the keyboard has to reach it) -->
        <div class="scroll" role="region" aria-labelledby="usage-days" tabindex="0">
          <table aria-labelledby="usage-days">
            <thead><tr><th scope="col">Day</th><th scope="col" class="num">Tokens</th><th scope="col" class="num">Reports</th></tr></thead>
            <tbody>
              {#each days as day (day.date)}
                <tr><th scope="row">{date(day)}</th><td class="num">{used(day).toLocaleString('en-GB')}</td><td class="num">{day.reports ? day.reports.toLocaleString('en-GB') : 'No reports'}</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else}
        <!-- One stop for Tab: the arrow keys, Home and End move between the days. -->
        <div class="plot" class:dense={days.length > 31} role="group" aria-labelledby="usage-days" bind:this={plot}>
          {#each days as day, at (day.date)}
            <button type="button" tabindex={at === home ? 0 : -1} class:on={day === shown} aria-label={`${date(day)}: ${figure(day)}`}
              onpointerdown={pick} onpointermove={pick} onpointerleave={leave} onkeydown={event => keys(event, at)}
              onfocus={() => { over = null; focused = stop = at }} onblur={() => (focused = null)}>
              {#if used(day)}<span style:height={`max(2px, ${100 * used(day) / used(peak)}%)`}></span>{/if}
            </button>
          {/each}
        </div>
        <div class="axis" aria-hidden="true">
          <span>{dayLabel(days[0].date, 'UTC', dateFormat)}</span>
          {#if days.length > 14}<span class="mid" style:left={`${100 * (middle + .5) / days.length}%`}>{dayLabel(days[middle].date, 'UTC', dateFormat)}</span>{/if}
          <span>{dayLabel(days[days.length - 1].date, 'UTC', dateFormat)}</span>
        </div>
      {/if}
    </div>
  {/if}
  <p class="covers" data-usage-dates>{covers}{#if longest}<span>reet keeps reports for 90 days.</span>{/if}</p>
</section>

<style>
  .trend { display: grid; }
  dl { display: flex; flex-wrap: wrap; align-content: start; gap: 16px 40px; min-width: 0; margin: 0; padding: 16px 20px; }
  dl > div { min-width: 0; }
  dt { color: var(--muted); font-size: 14px; }
  dd { margin: 0; font: 600 18px/1.35 var(--sans); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .lead > dd:first-of-type { font-size: 26px; line-height: 1.2; }
  dd.detail { font: 400 14px/1.5 var(--sans); }
  .days { display: grid; grid-template-rows: auto minmax(0, 1fr) auto; min-width: 0; padding: 12px 20px 16px; border-top: 1px solid var(--line-soft); }
  .top { display: flex; flex-wrap: wrap; align-items: center; gap: 0 16px; min-height: 40px; }
  .top h2 { margin: 0; font-size: 14px; }
  .top p { margin: 0 0 0 auto; color: var(--muted); font-size: 14px; font-variant-numeric: tabular-nums; }
  .top strong { color: var(--ink); font-weight: 600; }
  .top .btn { padding-inline: 8px; margin-right: -8px; }
  .top h2:has(+ .btn) { margin-right: auto; }
  /* A finger moving along the days reads them, and up or down still scrolls the page. */
  .plot { display: flex; min-height: 150px; margin-top: 8px; border-bottom: 1px solid var(--line-strong); touch-action: pan-y; }
  .plot button { flex: 1 1 0; display: flex; align-items: end; justify-content: center; min-width: 0; padding: 0 1px; border: 0; border-radius: 4px 4px 0 0; background: none; cursor: default; touch-action: inherit; }
  .plot button.on { background: var(--line); }
  .plot button:focus-visible { position: relative; outline-offset: 0; }
  .plot span { flex: 0 1 24px; min-width: 0; border-radius: 4px 4px 0 0; background: var(--accent-text); }
  .axis { position: relative; display: flex; justify-content: space-between; margin-top: 6px; color: var(--muted); font-size: 14px; }
  .mid { position: absolute; transform: translateX(-50%); }
  .scroll { max-height: 320px; margin-top: 8px; overflow: auto; border: 1px solid var(--line-soft); border-radius: 8px; }
  .scroll thead th { position: sticky; top: 0; background: var(--card); }
  .covers { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 0 16px; margin: 0; padding: 10px 20px; border-top: 1px solid var(--line-soft); color: var(--muted); font-size: 14px; }
  @media (min-width: 900px) {
    .chart { grid-template-columns: 240px minmax(0, 1fr); }
    .chart dl { flex-direction: column; flex-wrap: nowrap; }
    .chart .days { border-top: 0; border-left: 1px solid var(--line-soft); }
    .chart .covers { grid-column: 1 / -1; }
  }
  @media (max-width: 560px) {
    dl, .days, .covers { padding-inline: 16px; }
    dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .dense button { padding-inline: .5px; }
    .dense span { border-radius: 2px 2px 0 0; }
    /* The day's figure has the line under the heading to itself, so its length moves nothing. */
    .top h2 { margin-right: auto; }
    .top p { order: 1; width: 100%; margin: 0; }
  }
</style>

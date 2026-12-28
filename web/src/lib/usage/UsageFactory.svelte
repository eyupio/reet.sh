<script lang="ts">
  import Skeleton from '../Skeleton.svelte'
  import { UnauthorizedError, readPeriodDeliveries, type PeriodDeliveries } from '../api'
  import { finishedLine, periodFigures, reportedCost, sentBackText, stoppedLine, tookText, unknownLine, waitedText } from '../factory/deliveryFigures'
  import { formatWhen } from '../time'
  import { coversLine } from '../usage'
  import TryAgain from './TryAgain.svelte'

  // The Factory pipelines that finished in the period: the figures over them all, then each one. It reads for itself, so
  // that grouping the tokens above does not read the activity log again, and one that fails leaves the rest standing.
  let { from, to, zone, timeZone, dateFormat, settled = $bindable(false), onsignedout }: {
    from: number; to: number; zone: string; timeZone: string; dateFormat: string
    /** Answered or failed once, so the section has its height. */
    settled?: boolean
    onsignedout?: (e: unknown) => void
  } = $props()

  const FOLD = 10
  let answer = $state.raw<PeriodDeliveries | null>(null)
  let loading = $state(true), failed = $state(false), all = $state(false)
  let request: AbortController | undefined, readAt = 0
  const stale = $derived(answer !== null && (answer.from !== from || answer.to !== to))
  const rows = $derived(answer?.deliveries ?? [])
  const figures = $derived(periodFigures(rows))
  const unknown = $derived(unknownLine(rows))
  const stopped = $derived(stoppedLine(answer?.stopped ?? 0))

  // The page makes its range anew at each tick of its clock: only another period is read again.
  const start = $derived(from), end = $derived(to)

  async function load(from: number, to: number, quiet = false) {
    request?.abort()
    const mine = request = new AbortController()
    if (!quiet) loading = true
    try {
      const next = await readPeriodDeliveries(from, to, mine.signal, quiet)
      if (mine.signal.aborted) return
      answer = next; failed = false; readAt = Date.now()
    } catch (e) {
      if (mine.signal.aborted) return
      if (e instanceof UnauthorizedError) { onsignedout?.(e); return }
      failed = true
    }
    loading = false; settled = true
  }

  $effect(() => {
    failed = false
    void load(start, end)
    // Each minute while the page is in view, as the figures above are.
    const timer = setInterval(() => { if (document.visibilityState === 'visible' && !loading) void load(start, end, true) }, 60_000)
    // Back in view after a while: the figures above are read at once, and so are these.
    const visible = () => { if (document.visibilityState === 'visible' && !loading && Date.now() - readAt >= 60_000) void load(start, end, true) }
    document.addEventListener('visibilitychange', visible)
    return () => { clearInterval(timer); document.removeEventListener('visibilitychange', visible); request?.abort() }
  })
</script>

<section data-usage-factory aria-labelledby="usage-factory">
  <div class="head"><h2 id="usage-factory" tabindex="-1">Factory</h2></div>
  {#if failed}
    <div class="notice" role="alert"><p>The Factory figures could not be read.{#if answer}{' '}What is below is from the last read{stale ? ', for another period' : ''}.{/if}</p><TryAgain busy={loading} to="usage-factory" onretry={() => void load(from, to)} /></div>
  {/if}
  {#if answer}
    <div class="panel" class:dim={stale} aria-busy={loading}>
      <p class="line">{finishedLine(rows.length)}</p>
      {#if figures.length}
        <dl class="over">
          {#each figures as f (f.key)}<div data-factory-figure={f.key}><dt>{f.label}</dt><dd>{f.value}</dd><dd class="detail">{f.detail}</dd></div>{/each}
        </dl>
      {/if}
      {#if rows.length}
        <ul class="cards" aria-label="Pipelines that finished, newest first">
          {#each all ? rows : rows.slice(0, FOLD) as d (`${d.outcome}.${d.pipeline}`)}
            <li data-delivery={`${d.outcome}.${d.pipeline}`}>
              <p class="title">{#if d.kept}<a href={`/factory?pipeline=${encodeURIComponent(`${d.outcome}.${d.pipeline}`)}`}>{d.title || 'Name not recorded'}</a>{:else}{d.title || 'Name not recorded'}{/if}</p>
              {#if !d.kept}<p class="detail">No longer in Factory</p>{/if}
              <dl>
                <div><dt>Finished</dt><dd>{formatWhen(d.finishedAt, timeZone, dateFormat)}</dd></div>
                <div><dt>Time to finish</dt><dd>{tookText(d)}</dd></div>
                <div><dt>Waiting for you</dt><dd>{waitedText(d)}</dd></div>
                <div><dt>Sent back</dt><dd>{sentBackText(d)}</dd></div>
                <div><dt>Reported cost</dt><dd>{reportedCost(d)}</dd></div>
              </dl>
            </li>
          {/each}
        </ul>
      {/if}
      {#if stopped || unknown || answer.since > answer.from}
        <ul class="reasons">
          {#if stopped}<li data-factory-stopped>{stopped}</li>{/if}
          {#if unknown}<li>{unknown}</li>{/if}
          {#if answer.since > answer.from}<li>{coversLine(answer, zone, dateFormat)}</li>{/if}
        </ul>
      {/if}
    </div>
    {#if rows.length > FOLD}<button type="button" class="btn fold" aria-expanded={all} onclick={() => (all = !all)}>{all ? `Show ${FOLD} pipelines` : `Show all ${rows.length} pipelines`}</button>{/if}
  {:else if !failed}
    <Skeleton label="Reading what Factory finished…" shape="rows" count={2} />
  {/if}
</section>

<style>
  .dim { opacity: .6; }
  .over { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px 40px; margin: 0; padding: 4px 16px 16px; }
  .over > div { min-width: 0; }
  .over dt { color: var(--muted); font-size: 14px; }
  .over dd { margin: 0; font: 600 18px/1.35 var(--sans); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .over dd.detail { font: 400 14px/1.5 var(--sans); }
  .cards { border-top: 1px solid var(--line-soft); }
  .cards dl { grid-template-columns: repeat(auto-fit, minmax(min(150px, 100%), 1fr)); }
  .title { margin: 0; font-weight: 500; overflow-wrap: anywhere; }
  .title a { color: var(--ink); text-decoration: underline; text-decoration-color: var(--line-strong); text-underline-offset: 3px; }
  .title a:hover { text-decoration-color: currentColor; }
  .fold { margin-top: 12px; }
  @media (pointer: coarse) { .title a { display: inline-flex; align-items: center; min-height: 44px; } }
  @media (max-width: 560px) { .over { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; } }
</style>

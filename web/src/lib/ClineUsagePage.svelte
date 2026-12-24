<script lang="ts">
  import { untrack, type Snippet } from 'svelte'
  import { terminalRequest, TerminalError } from './terminal/api'
  import { UnauthorizedError } from './api'
  import { sourceRangeQuery, type UsageRange } from './usage'
  import { emptySentence, modelLabel, rangeSentence, skippedSentence, totalsDetail, totalsLine, type ClineTotals, type ClineUsage } from './clineUsage'
  import { dayLabel } from './time'
  import SourceRow from './usage/SourceRow.svelte'
  import TryAgain from './usage/TryAgain.svelte'

  // Cline's task history on the controller: the days in `range`, or every recorded day without one.
  let { range, dateFormat, open = $bindable(false), choice, onsignedout }: { range?: UsageRange; dateFormat?: string; open?: boolean; /** What picks the range. */ choice: Snippet; onsignedout?: (e: unknown) => void } = $props()
  let request: AbortController | undefined
  let report = $state<ClineUsage | null>(null)
  let loading = $state(true)
  let error = $state('')
  const query = $derived(sourceRangeQuery(range))
  async function load() {
    request?.abort()
    const mine = request = new AbortController()
    loading = true
    try {
      const response = await terminalRequest(`/api/v2/usage/cline${query}`, { signal: AbortSignal.any([mine.signal, AbortSignal.timeout(15000)]) })
      const next = await response.json()
      if (!mine.signal.aborted) { report = next; error = '' }
    } catch (e) {
      if (mine.signal.aborted) return
      if (e instanceof TerminalError && e.status === 401) onsignedout?.(new UnauthorizedError())
      error = e instanceof Error ? e.message : 'Cline usage could not be read.'
    } finally {
      if (request === mine) loading = false
    }
  }
  // Other days are another answer: the figures of the days before go, and an answer still on its way for them is let go.
  $effect(() => {
    void query
    report = null; error = ''
    untrack(() => void load())
    return () => request?.abort()
  })
  const count = (n: number) => n.toLocaleString('en-GB')
</script>

{#snippet table(title: string, note: string, first: string, rows: (ClineTotals & { name: string })[])}
  <h4>{title}{#if note}<span class="detail">{note}</span>{/if}</h4>
  <div class="table-wrap boxed">
    <table aria-label={`Cline ${title.toLowerCase()}`}>
      <thead><tr><th scope="col">{first}</th><th scope="col" class="num">Tokens</th><th scope="col" class="num">Input</th><th scope="col" class="num">Output</th><th scope="col" class="num">Cache write</th><th scope="col" class="num">Cache read</th></tr></thead>
      <tbody>{#each rows as row (row.name)}<tr><th scope="row">{row.name}</th><td class="num">{count(row.total)}</td><td class="num">{count(row.input)}</td><td class="num">{count(row.output)}</td><td class="num">{count(row.cacheWrite)}</td><td class="num">{count(row.cacheRead)}</td></tr>{/each}</tbody>
    </table>
  </div>
{/snippet}

<SourceRow id="usage-cline" name="Cline" label={range ? '' : 'All recorded days'} bind:open data-cline-usage>
  {#snippet summary()}
    {#if error}<div class="failed" role="alert"><p class="bad">{error}</p><TryAgain busy={loading} to="usage-cline" onretry={() => void load()} /></div>{/if}
    {#if report}<p>{totalsLine(report) || (range ? 'No usage in this period' : 'No usage recorded yet')}</p>
    {:else if !error}<p class="detail">Reading Cline’s history on the controller…</p>{/if}
  {/snippet}
  {#snippet details()}
    <div class="choices">
      {@render choice()}
      <button type="button" class="btn quiet" aria-disabled={loading} aria-busy={loading} onclick={() => loading || void load()}>{loading ? 'Reading…' : 'Refresh'}</button>
    </div>
    {#if report}
      <p>{rangeSentence(report, dateFormat) || 'No days with usage'}</p>
      <p class="detail">{report.tasks || report.totals.total ? totalsDetail(report) : emptySentence(report)}</p>
      {#if skippedSentence(report.skipped)}<p class="detail">{skippedSentence(report.skipped)}</p>{/if}
      {#if report.directories.length}
        <h4>Read from</h4>
        <ul class="dirs">{#each report.directories as dir (dir)}<li><code>{dir}</code></li>{/each}</ul>
      {/if}
      {#if report.models.length}
        {@render table('By model', '', 'Model', report.models.map(row => ({ ...row, name: modelLabel(row.model) })))}
        {@render table('By day', range?.tz || 'UTC', 'Day', report.days.map(row => ({ ...row, name: dayLabel(row.date, 'UTC', dateFormat, true) })))}
      {/if}
    {/if}
  {/snippet}
</SourceRow>

<style>
  .choices { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; margin-bottom: 12px; }
  .dirs { display: grid; gap: 6px; margin: 0; padding: 0; list-style: none; }
  .dirs code { overflow-wrap: anywhere; }
</style>

<script lang="ts">
  import { onMount } from 'svelte'
  import PageHeader from './PageHeader.svelte'
  import { terminalRequest, TerminalError } from './terminal/api'
  import { UnauthorizedError } from './api'
  import { sourceRangeQuery, type UsageRange } from './usage'
  import { dayLabel, emptySentence, modelLabel, rangeSentence, skippedSentence, totalsDetail, totalsLine, type ClineUsage } from './clineUsage'
  let { range, embedded = false, onsignedout }: { range?: UsageRange; embedded?: boolean; onsignedout?: (e: unknown) => void } = $props()
  const life = new AbortController()
  let report = $state<ClineUsage | null>(null)
  let loading = $state(true)
  let error = $state('')
  async function load() {
    loading = true; error = ''
    try {
      const response = await terminalRequest(`/api/v2/usage/cline${sourceRangeQuery(range)}`, { signal: AbortSignal.any([life.signal, AbortSignal.timeout(15000)]) })
      report = await response.json()
    } catch (e) {
      if (life.signal.aborted) return
      if (e instanceof TerminalError && e.status === 401) onsignedout?.(new UnauthorizedError())
      error = e instanceof Error ? e.message : 'Cline usage could not be read.'
    } finally {
      loading = false
    }
  }
  onMount(() => { void load(); return () => life.abort() })
  const count = (n: number) => n.toLocaleString('en-GB')
</script>

{#if !embedded}<PageHeader group="Workspace" title="Cline usage" lede="Tokens recorded in Cline’s task history on the reet controller." />{/if}
<div class="cline-usage">
  {#if error}<p class="notice bad" role="alert">{error} <button class="btn quiet" onclick={() => void load()}>Try again</button></p>{/if}
  <section class="hero">
    <div>
      <h2>{embedded ? 'Cline on the controller' : 'On-disk history'}</h2>
      {#if report}
        <p>{totalsLine(report) || (range ? 'No usage in this period' : 'No usage recorded yet')}</p>
        <p class="range">{rangeSentence(report) ? `${rangeSentence(report)} · ${report.directories.length === 1 ? 'one folder read' : `${report.directories.length} folders read`}` : 'No days with usage'}</p>
        <p class="detail">{report.tasks || report.totals.total ? totalsDetail(report) : emptySentence(report)}</p>
        {#if skippedSentence(report.skipped)}<p class="skipped">{skippedSentence(report.skipped)}</p>{/if}
      {:else}
        <p class="detail">Reading Cline’s history on the controller…</p>
      {/if}
    </div>
    <button class="btn quiet" disabled={loading} onclick={() => void load()}>{loading ? 'Reading…' : 'Refresh'}</button>
  </section>

  {#if !embedded && report?.directories.length}
    <section class="panel">
      <h2>Read from</h2>
      <ul class="dirs">{#each report.directories as dir}<li><code>{dir}</code></li>{/each}</ul>
    </section>
  {/if}

  {#if report && report.models.length}
    <div class="columns">
      <section class="panel">
        <h2>By model</h2>
        <table>
          <thead><tr><th>Model</th><th>Tokens</th><th>Input</th><th>Output</th><th>Cache write</th><th>Cache read</th></tr></thead>
          <tbody>{#each report.models as row}<tr><td>{modelLabel(row.model)}</td><td class="num">{count(row.total)}</td><td class="num">{count(row.input)}</td><td class="num">{count(row.output)}</td><td class="num">{count(row.cacheWrite)}</td><td class="num">{count(row.cacheRead)}</td></tr>{/each}</tbody>
        </table>
      </section>
      <section class="panel">
        <h2>By day <span class="sub">{range?.tz || 'UTC'}</span></h2>
        <table>
          <thead><tr><th>Day</th><th>Tokens</th><th>Input</th><th>Output</th><th>Cache write</th><th>Cache read</th></tr></thead>
          <tbody>{#each report.days as row}<tr><td>{dayLabel(row.date)}</td><td class="num">{count(row.total)}</td><td class="num">{count(row.input)}</td><td class="num">{count(row.output)}</td><td class="num">{count(row.cacheWrite)}</td><td class="num">{count(row.cacheRead)}</td></tr>{/each}</tbody>
        </table>
      </section>
    </div>
  {/if}
</div>

<style>
  .cline-usage{max-width:1180px;margin:0 auto 40px;display:grid;gap:20px}.hero{display:flex;justify-content:space-between;align-items:center;gap:20px;padding:28px;border:1px solid var(--line);border-radius:16px;background:var(--card)}.hero h2{font-size:clamp(24px,3vw,32px);margin:8px 0 12px;font-weight:500}.hero p{max-width:700px;color:var(--muted);margin:0}.range{font-variant-numeric:tabular-nums}.detail{margin-top:8px!important}.skipped{margin-top:8px!important;font-size:14px}.panel{min-width:0;overflow:auto;border:1px solid var(--line);border-radius:12px;background:var(--card);padding:20px}.panel h2{font-size:16px;margin:0 0 12px;font-weight:500}.columns{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:20px}.sub{color:var(--muted);font-size:14px;font-weight:400}.dirs{list-style:none;margin:0;padding:0;display:grid;gap:6px}.dirs code{overflow-wrap:anywhere}table{width:100%;border-collapse:collapse;font-size:14px}th{text-align:left;color:var(--muted);font-weight:500;padding:8px 6px;border-bottom:1px solid var(--line)}td{padding:8px 6px;border-bottom:1px solid var(--line);overflow-wrap:anywhere}.num{text-align:right;font-variant-numeric:tabular-nums}tbody tr:last-child td{border-bottom:0}@media(max-width:650px){.hero{padding:20px;flex-wrap:wrap}.columns{grid-template-columns:1fr}.panel{padding:16px}}
</style>

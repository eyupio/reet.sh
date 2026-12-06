<script lang="ts">
  // The usage opencode keeps on the controller's own machine: its assistant
  // messages added up per day and per model, with the cost opencode stored.
  import { onMount } from 'svelte'
  import { ApiError, req, UnauthorizedError } from './api'
  import { dayLabel } from './clineUsage'
  import { sourceRangeQuery, type UsageRange } from './usage'
  import {
    modelName, money, summaryLine,
    type OpencodeDay, type OpencodeModel, type OpencodeTokens, type OpencodeUsage,
  } from './opencodeUsage'

  let { range, onsignedout }: { range?: UsageRange; onsignedout?: (e: unknown) => void } = $props()

  let usage = $state<OpencodeUsage | null>(null)
  // What went wrong: the controller's own reason when the store is there but its layout is not one it reads.
  let loading = $state(true), failed = $state('')
  const life = new AbortController()
  const number = (n: number) => (Number.isFinite(n) ? n : 0).toLocaleString('en-GB')

  async function load() {
    loading = true
    failed = ''
    try {
      const res = await req(`/api/v2/usage/opencode${sourceRangeQuery(range)}`, { signal: life.signal, cache: 'no-store' })
      usage = await res.json()
    } catch (e) {
      if (life.signal.aborted) return
      if (e instanceof UnauthorizedError) { onsignedout?.(e); return }
      failed = e instanceof ApiError && e.code === 'opencode_store_unreadable' ? e.message : 'opencode usage could not be read'
    } finally {
      if (!life.signal.aborted) loading = false
    }
  }

  onMount(() => {
    void load()
    return () => life.abort()
  })
</script>

{#snippet cells(tokens: OpencodeTokens)}
  <td class="num">{number(tokens.input)}</td>
  <td class="num">{number(tokens.output)}</td>
  <td class="num">{number(tokens.reasoning)}</td>
  <td class="num">{number(tokens.cacheRead)}</td>
  <td class="num">{number(tokens.cacheWrite)}</td>
{/snippet}

{#snippet dayRow(day: OpencodeDay)}
  <tr>
    <th scope="row">{dayLabel(day.date)}</th>
    <td class="num">{number(day.messages)}</td>
    {@render cells(day.tokens)}
    <td class="num">{money(day.cost)}</td>
  </tr>
{/snippet}

{#snippet modelRow(model: OpencodeModel)}
  <tr>
    <th scope="row">{modelName(model)}</th>
    <td class="num">{number(model.messages)}</td>
    {@render cells(model.tokens)}
    <td class="num">{money(model.cost)}</td>
  </tr>
{/snippet}

<section class="card" data-opencode-usage aria-labelledby="opencode-usage">
  <h2 id="opencode-usage">OpenCode on the controller</h2>

  {#if loading && !usage}
    <p class="line">Reading opencode's local data…</p>
  {:else if failed && !usage}
    <div class="notice" role="alert">
      <p>{failed}.</p>
      <button type="button" class="btn" onclick={() => void load()} disabled={loading}>{loading ? 'Trying…' : 'Try again'}</button>
    </div>
  {:else if !usage?.messages}
    <p class="line">No OpenCode usage was found{range ? ' in this period' : ''} on the reet controller.</p>
  {:else}
    <p class="line"><strong>{summaryLine(usage, range?.tz)}</strong>.</p>
    <p class="detail">Days use {range?.tz || 'UTC'}. Cost is the figure OpenCode stored.</p>
    {#if usage.skipped}
      <p class="detail">{number(usage.skipped)} {usage.skipped === 1 ? 'entry was' : 'entries were'} unreadable and left out.</p>
    {/if}

    <h3>By day</h3>
    <div class="table-wrap">
      <table>
        <thead>
          <tr><th scope="col">Day</th><th scope="col" class="num">Messages</th><th scope="col" class="num">Input</th><th scope="col" class="num">Output</th><th scope="col" class="num">Reasoning</th><th scope="col" class="num">Cache read</th><th scope="col" class="num">Cache write</th><th scope="col" class="num">Cost</th></tr>
        </thead>
        <tbody>
          {#each usage.days as day (day.date)}
            {@render dayRow(day)}
          {/each}
        </tbody>
      </table>
    </div>

    <h3>By model</h3>
    <div class="table-wrap">
      <table>
        <thead>
          <tr><th scope="col">Model</th><th scope="col" class="num">Messages</th><th scope="col" class="num">Input</th><th scope="col" class="num">Output</th><th scope="col" class="num">Reasoning</th><th scope="col" class="num">Cache read</th><th scope="col" class="num">Cache write</th><th scope="col" class="num">Cost</th></tr>
        </thead>
        <tbody>
          {#each usage.models as model (`${model.provider}/${model.model}`)}
            {@render modelRow(model)}
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

<style>
  .card { min-width: 0; margin-bottom: 28px; padding: 14px 16px; border: 1px solid var(--line-soft); border-radius: 12px; background: var(--card); }
  h2 { margin: 0 0 12px; font: 600 1.05rem/1.3 var(--sans); }
  h3 { margin: 20px 0 8px; font: 600 1rem/1.3 var(--sans); }
  .line { margin: 0 0 4px; font-variant-numeric: tabular-nums; }
  .detail { margin: 0 0 4px; color: var(--muted); font-size: 14px; overflow-wrap: anywhere; }
  .notice { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; margin: 10px 0 0; padding: 10px 12px; border: 1px solid var(--bad); border-radius: 8px; }
  .notice p { margin: 0; color: var(--bad); font-size: 14px; }
  .table-wrap { overflow-x: auto; border: 1px solid var(--line-soft); border-radius: 12px; }
  table { width: 100%; border-collapse: collapse; font-size: 14px; }
  thead th { padding: 10px 12px; border-bottom: 1px solid var(--line); color: var(--muted); font-weight: 600; text-align: left; white-space: nowrap; }
  thead th.num, tbody td.num { text-align: right; }
  tbody th, tbody td { padding: 10px 12px; border-bottom: 1px solid var(--line-soft); vertical-align: top; text-align: left; font-weight: 400; }
  tbody tr:last-child th, tbody tr:last-child td { border-bottom: 0; }
  tbody th { font-weight: 500; white-space: nowrap; }
  .num { font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>

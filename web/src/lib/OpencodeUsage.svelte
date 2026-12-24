<script lang="ts">
  // The usage opencode keeps on the controller's own machine: its assistant
  // messages added up per day and per model, with the cost opencode stored.
  import { onMount } from 'svelte'
  import { ApiError, req, UnauthorizedError } from './api'
  import { dayLabel } from './time'
  import SourceRow from './usage/SourceRow.svelte'
  import TryAgain from './usage/TryAgain.svelte'
  import { sourceRangeQuery, type UsageRange } from './usage'
  import {
    modelName, money, summaryLine,
    type OpencodeDay, type OpencodeModel, type OpencodeTokens, type OpencodeUsage,
  } from './opencodeUsage'

  let { range, dateFormat, open = $bindable(false), onsignedout }: { range?: UsageRange; dateFormat?: string; open?: boolean; onsignedout?: (e: unknown) => void } = $props()

  let usage = $state<OpencodeUsage | null>(null)
  // What went wrong: the controller's own reason when the store is there but its layout is not one it reads.
  let loading = $state(true), failed = $state('')
  const life = new AbortController()
  const number = (n: number) => (Number.isFinite(n) ? n : 0).toLocaleString('en-GB')

  async function load() {
    loading = true
    try {
      const res = await req(`/api/v2/usage/opencode${sourceRangeQuery(range)}`, { signal: life.signal, cache: 'no-store' })
      usage = await res.json()
      failed = ''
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
    <th scope="row">{dayLabel(day.date, 'UTC', dateFormat, true)}</th>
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

{#snippet history()}
  <p class="detail">Days use {range?.tz || 'UTC'}. Cost is the figure OpenCode stored.</p>
  {#if usage!.skipped}
    <p class="detail">{number(usage!.skipped)} {usage!.skipped === 1 ? 'entry was' : 'entries were'} unreadable and left out.</p>
  {/if}

  <h4>By day</h4>
  <div class="table-wrap boxed">
    <table aria-label="OpenCode by day">
      <thead>
        <tr><th scope="col">Day</th>{@render columns()}</tr>
      </thead>
      <tbody>
        {#each usage!.days as day (day.date)}
          {@render dayRow(day)}
        {/each}
      </tbody>
    </table>
  </div>

  <h4>By model</h4>
  <div class="table-wrap boxed">
    <table aria-label="OpenCode by model">
      <thead>
        <tr><th scope="col">Model</th>{@render columns()}</tr>
      </thead>
      <tbody>
        {#each usage!.models as model (`${model.provider}/${model.model}`)}
          {@render modelRow(model)}
        {/each}
      </tbody>
    </table>
  </div>
{/snippet}

{#snippet columns()}<th scope="col" class="num">Messages</th><th scope="col" class="num">Input</th><th scope="col" class="num">Output</th><th scope="col" class="num">Reasoning</th><th scope="col" class="num">Cache read</th><th scope="col" class="num">Cache write</th><th scope="col" class="num">Cost</th>{/snippet}

<SourceRow id="usage-opencode" name="OpenCode" bind:open details={usage?.messages ? history : undefined} data-opencode-usage>
  {#snippet summary()}
    {#if failed}
      <div class="failed" role="alert">
        <p class="bad">{failed}.</p>
        <TryAgain busy={loading} to="usage-opencode" onretry={() => void load()} />
      </div>
    {:else if loading}
      <p class="detail">Reading opencode's local data…</p>
    {:else if !usage?.messages}
      <p class="detail">No OpenCode usage was found{range ? ' in this period' : ''} on the reet controller.</p>
    {:else}
      <p>{summaryLine(usage, range?.tz, dateFormat)}</p>
    {/if}
  {/snippet}
</SourceRow>

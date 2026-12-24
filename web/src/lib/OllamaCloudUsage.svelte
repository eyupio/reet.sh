<script lang="ts">
  // Ollama Cloud: the instance account's provider total for the period's range. Read independently of the local
  // Usage answer, so a failure there never hides it. Nothing here has a plan balance or a derived total-token line.
  import { untrack } from 'svelte'
  import { UnauthorizedError } from './api'
  import { terminalRequest, TerminalError } from './terminal/api'
  import {
    localUnavailable, rangeForPeriod, readAnswer, retryText, spendText, tokenText, windowLabel,
    type OllamaCloudAnswer,
  } from './ollamaCloudUsage'
  import SourceRow from './usage/SourceRow.svelte'
  import TryAgain from './usage/TryAgain.svelte'
  import type { UsagePeriod } from './usage'

  let { period, dateFormat, open = $bindable(false), onsignedout }: { period: UsagePeriod; dateFormat?: string; open?: boolean; onsignedout?: (e: unknown) => void } = $props()

  let answer = $state<OllamaCloudAnswer | null>(null)
  let loading = $state(true)
  let request: AbortController | undefined
  const range = $derived(rangeForPeriod(period))
  const used = $derived(answer?.state === 'ok' && answer.totals && answer.totals.requestCount > 0 ? answer.totals : null)
  const refused = (e: unknown) => e instanceof TerminalError && e.status === 401
  const inputText = $derived.by(() => {
    const totals = answer?.totals
    if (!totals || totals.inputTokens === undefined) return 'Not reported'
    return totals.cachedInputTokens === undefined
      ? tokenText(totals.inputTokens)
      : `${tokenText(totals.inputTokens)} (${tokenText(totals.cachedInputTokens)} cached)`
  })

  async function load(asked = range) {
    request?.abort()
    const mine = request = new AbortController()
    loading = true
    try {
      const response = await terminalRequest(`/api/v2/ollama/usage?range=${asked}`, { signal: mine.signal })
      const raw = await response.json()
      if (!mine.signal.aborted) answer = readAnswer(raw) ?? localUnavailable(asked)
    } catch (e) {
      if (mine.signal.aborted) return
      if (refused(e)) { onsignedout?.(new UnauthorizedError()); return }
      answer = localUnavailable(asked)
    } finally {
      if (request === mine) loading = false
    }
  }
  // Another range is another answer.
  $effect(() => {
    const asked = range
    answer = null
    untrack(() => void load(asked))
    return () => request?.abort()
  })
</script>

{#snippet sentence()}<p class="detail" data-ollama-sentence>{answer!.sentence}{#if answer!.state === 'rate_limited' && answer!.retryAfter}{` ${retryText(answer!.retryAfter)}`}{/if}</p>{/snippet}
{#snippet provided()}{#if answer && windowLabel(answer, dateFormat)}<p class="detail window">Provider window · {windowLabel(answer, dateFormat)}</p>{/if}{/snippet}
{#snippet figures()}
  {@render sentence()}
  <dl class="figures">
    <div><dt>Requests</dt><dd>{used!.requestCount.toLocaleString('en-GB')}</dd></div>
    <div><dt>Spend</dt><dd>{used!.usageUsd === undefined ? 'Not reported' : spendText(used!.usageUsd)}</dd></div>
    <div><dt>Input tokens</dt><dd>{inputText}</dd></div>
    <div><dt>Output tokens</dt><dd>{used!.outputTokens === undefined ? 'Not reported' : tokenText(used!.outputTokens)}</dd></div>
  </dl>
{/snippet}

<!-- An instance with no Ollama key of its own shows nothing here: the account is read on the machines, under Plan limits. -->
{#if answer?.state !== 'no_key'}
  <SourceRow id="usage-ollama" name="Ollama Cloud" label={period === 'quarter' ? 'Last 30 days' : ''} bind:open details={used ? figures : undefined} data-ollama-cloud>
    {#snippet summary()}
      {#if used}<p>{used.requestCount.toLocaleString('en-GB')} {used.requestCount === 1 ? 'request' : 'requests'}{used.usageUsd === undefined ? '' : ` · ${spendText(used.usageUsd)}`}</p>{@render provided()}
      {:else if answer?.state === 'ok'}{@render sentence()}{@render provided()}
      {:else if answer}<div class="failed" role="alert">{@render sentence()}<TryAgain busy={loading} to="usage-ollama" onretry={() => void load()} /></div>
      {:else if loading}<p class="detail">Reading Ollama Cloud usage…</p>{/if}
    {/snippet}
  </SourceRow>
{/if}

<style>
  .figures { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 150px), 1fr)); gap: 10px 16px; margin: 12px 0; }
  .figures div { min-width: 0; }
  dt { color: var(--muted); font-size: 14px; }
  dd { margin: 2px 0 0; font-weight: 600; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .window { font-variant-numeric: tabular-nums; }
</style>

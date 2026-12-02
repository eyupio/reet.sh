<script lang="ts">
  // Ollama Cloud: the instance account's provider total for the period's range. Read independently of the local
  // Usage answer, so a failure there never hides it. Nothing here has a plan balance or a derived total-token line.
  import { UnauthorizedError } from './api'
  import { terminalRequest, TerminalError } from './terminal/api'
  import {
    localUnavailable, rangeForPeriod, readAnswer, retryText, spendText, tokenText, windowLabel,
    type OllamaCloudAnswer,
  } from './ollamaCloudUsage'
  import type { UsagePeriod } from './usage'

  let { period, onsignedout }: { period: UsagePeriod; onsignedout?: (e: unknown) => void } = $props()

  let answer = $state<OllamaCloudAnswer | null>(null)
  let loading = $state(true)
  let sequence = 0
  const refused = (e: unknown) => e instanceof TerminalError && e.status === 401
  const inputText = $derived.by(() => {
    const totals = answer?.totals
    if (!totals || totals.inputTokens === undefined) return 'Not reported'
    return totals.cachedInputTokens === undefined
      ? tokenText(totals.inputTokens)
      : `${tokenText(totals.inputTokens)} (${tokenText(totals.cachedInputTokens)} cached)`
  })

  $effect(() => {
    const asked = rangeForPeriod(period)
    const mine = new AbortController()
    const turn = ++sequence
    answer = null
    loading = true
    void (async () => {
      try {
        const response = await terminalRequest(`/api/v2/ollama/usage?range=${asked}`, { signal: mine.signal })
        const raw = await response.json()
        if (turn !== sequence || mine.signal.aborted) return
        answer = readAnswer(raw) ?? localUnavailable(asked)
      } catch (e) {
        if (turn !== sequence || mine.signal.aborted) return
        if (refused(e)) { onsignedout?.(new UnauthorizedError()); return }
        answer = localUnavailable(asked)
      } finally {
        if (turn === sequence) loading = false
      }
    })()
    return () => { mine.abort() }
  })
</script>

<!-- An instance with no Ollama key of its own shows nothing here: the account is read on the machines, under Plan limits. -->
{#if answer?.state !== 'no_key'}
<section class="ollama" aria-labelledby="ollama-cloud" data-ollama-cloud>
  <h2 id="ollama-cloud">Ollama Cloud activity</h2>
  {#if answer}
    <p class="sentence" data-ollama-sentence>{answer.sentence}{#if answer.state === 'rate_limited' && answer.retryAfter} {retryText(answer.retryAfter)}{/if}</p>
    {#if answer.state === 'ok' && answer.totals && answer.totals.requestCount > 0}
      <dl class="figures">
        <div><dt>Requests</dt><dd>{answer.totals.requestCount.toLocaleString('en-GB')}</dd></div>
        <div><dt>Spend</dt><dd>{answer.totals.usageUsd === undefined ? 'Not reported' : spendText(answer.totals.usageUsd)}</dd></div>
        <div><dt>Input tokens</dt><dd>{inputText}</dd></div>
        <div><dt>Output tokens</dt><dd>{answer.totals.outputTokens === undefined ? 'Not reported' : tokenText(answer.totals.outputTokens)}</dd></div>
      </dl>
    {/if}
    {#if windowLabel(answer)}<p class="window">Provider window · {windowLabel(answer)}</p>{/if}
  {:else if loading}
    <p class="sentence">Reading Ollama Cloud usage…</p>
  {/if}
</section>
{/if}

<style>
  .ollama { min-width: 0; margin-bottom: 28px; padding: 14px 16px; border: 1px solid var(--line-soft); border-radius: 12px; background: var(--card); }
  h2 { margin: 0 0 12px; font: 600 1.05rem/1.3 var(--sans); }
  .sentence { margin: 0; color: var(--muted); font-size: 14px; overflow-wrap: anywhere; }
  .figures { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 150px), 1fr)); gap: 10px 16px; margin: 12px 0 0; }
  .figures div { min-width: 0; }
  dt { color: var(--muted); font-size: 14px; }
  dd { margin: 2px 0 0; font: 600 1rem/1.3 var(--sans); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .window { margin: 10px 0 0; color: var(--muted); font-size: 14px; font-variant-numeric: tabular-nums; }
</style>

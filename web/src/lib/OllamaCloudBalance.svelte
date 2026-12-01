<script lang="ts">
  import { onMount } from 'svelte'
  import { UnauthorizedError } from './api'
  import { readAgo, resetsIn } from './agentAccounts'
  import { spendText } from './ollamaCloudUsage'
  import { terminalRequest, TerminalError } from './terminal/api'

  type Window = { remainingPercent: number; resetsAt: string }
  type Credits = { includedUsd?: number; allowanceUsd?: number; renewsAt?: string; purchasedUsd: number; session?: Window; weekly?: Window }
  type Answer = { state: 'ok' | 'no_key' | 'unauthorised' | 'rate_limited' | 'unavailable'; lastGoodAt?: number; credits?: Credits }
  let { onsignedout }: { onsignedout?: (e: unknown) => void } = $props()
  let answer = $state<Answer | null>(null), now = $state(Date.now())
  let loading = $state(true)
  const life = new AbortController()
  const messages = {
    ok: '',
    no_key: 'Set OLLAMA_API_KEY on the reet server to read this account’s balance.',
    unauthorised: 'Ollama Cloud refused the configured key.',
    rate_limited: 'Ollama Cloud asked reet to slow down.',
    unavailable: 'The Ollama Cloud balance could not be read.',
  }

  async function load() {
    loading = true
    try {
      const response = await terminalRequest('/api/v2/ollama/balance', { signal: life.signal })
      const next: Answer = await response.json()
      if (!life.signal.aborted) answer = Object.hasOwn(messages, next.state) ? next : { state: 'unavailable' }
    } catch (e) {
      if (life.signal.aborted) return
      if (e instanceof TerminalError && e.status === 401) onsignedout?.(new UnauthorizedError())
      else answer = { ...answer, state: 'unavailable' }
    } finally {
      if (!life.signal.aborted) { loading = false; now = Date.now() }
    }
  }

  onMount(() => {
    void load()
    const timer = setInterval(() => { if (!loading && document.visibilityState === 'visible') void load() }, 60_000)
    return () => { clearInterval(timer); life.abort() }
  })

  const afterReset = (date?: string) => date ? Date.parse(date) <= now : false
  const reset = (date?: string) => date ? afterReset(date) ? 'Reset time passed' : resetsIn(Date.parse(date), now) : ''
</script>

{#snippet limit(name: string, window: Window)}
  <div>
    <dt>{name}</dt>
    <dd>{afterReset(window.resetsAt) ? 'Last known · ' : ''}{window.remainingPercent}% left</dd>
    <dd class="meta">{reset(window.resetsAt)}</dd>
  </div>
{/snippet}

<section class="balance" aria-labelledby="ollama-balance" data-ollama-balance>
  <h2 id="ollama-balance">Ollama Cloud</h2>
  <p class="meta">Account configured on this reet server</p>
  {#if loading && !answer}
    <p class="meta">Reading remaining credits…</p>
  {:else if answer}
    {#if messages[answer.state]}<p class="meta" role="status">{messages[answer.state]}</p>{/if}
    {#if answer.credits}
      {@const credits = answer.credits}
      <dl>
        {#if credits.includedUsd !== undefined}
          <div>
            <dt>Included credits</dt>
            <dd>{afterReset(credits.renewsAt) ? 'Last known · ' : ''}{spendText(credits.includedUsd)} left{credits.allowanceUsd !== undefined ? ` of ${spendText(credits.allowanceUsd)}` : ''}</dd>
            <dd class="meta">{reset(credits.renewsAt)}</dd>
          </div>
        {/if}
        {#if credits.session}{@render limit('Session allowance', credits.session)}{/if}
        {#if credits.weekly}{@render limit('Weekly allowance', credits.weekly)}{/if}
        <div><dt>Purchased credits</dt><dd>{spendText(credits.purchasedUsd)} left</dd></div>
      </dl>
      {#if answer.lastGoodAt}<p class="meta">{answer.state === 'ok' ? 'Read' : 'Last known figures read'} {readAgo(answer.lastGoodAt, now)}.</p>{/if}
    {/if}
    {#if answer.state === 'unavailable' || answer.state === 'rate_limited'}
      <button type="button" class="btn quiet" disabled={loading} onclick={() => void load()}>Check balance</button>
    {/if}
  {/if}
</section>

<style>
  .balance { padding: 14px 16px; border: 1px solid var(--line-soft); border-radius: 12px; background: var(--card); }
  h2 { margin: 0 0 4px; font: 600 1.05rem/1.3 var(--sans); }
  p { margin: 0 0 6px; }
  dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 165px), 1fr)); gap: 8px 16px; margin: 10px 0; }
  dt, .meta { color: var(--muted); font-size: 14px; }
  dd { margin: 0; font-weight: 600; font-variant-numeric: tabular-nums; }
  dd.meta { font-weight: 400; }
  button { min-height: 44px; }
</style>

<script lang="ts">
  import { onMount } from 'svelte'
  import CollectionPanel from './CollectionPanel.svelte'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import CopyButton from './CopyButton.svelte'
  import Skeleton from './Skeleton.svelte'
  import { formatWhen } from './time'
  import { createOperatorToken, listOperatorTokens, revokeOperatorToken, type OperatorToken } from './api'

  let { onerror, timeZone = '', dateFormat = 'locale' }: { onerror?: (e: unknown) => void; timeZone?: string; dateFormat?: string } = $props()

  let tokens = $state<OperatorToken[]>([])
  let loading = $state(true)
  let error = $state('')
  let name = $state('')
  let days = $state(90)
  let busy = $state('')
  let fresh = $state<{ id: number; token: string } | null>(null)
  let revokePending = $state<OperatorToken | null>(null)

  const expiries = [{ days: 30, label: '30 days' }, { days: 90, label: '90 days' }, { days: 365, label: '1 year' }, { days: 0, label: 'Never' }]
  const countLabel = $derived(tokens.length === 0 ? 'No tokens' : `${tokens.length} ${tokens.length === 1 ? 'token' : 'tokens'}`)

  onMount(() => void load())

  let failed = $state(false)
  async function load() {
    loading = true; failed = false
    try {
      tokens = (await listOperatorTokens()).tokens
      error = ''
    } catch (e) {
      failed = true
      fail(e)
    } finally {
      loading = false
    }
  }

  function fail(e: unknown) {
    error = e instanceof Error ? e.message : String(e)
    onerror?.(e)
  }

  async function make(e: SubmitEvent) {
    e.preventDefault()
    if (busy) return
    busy = 'make'
    fresh = null
    try {
      const made = await createOperatorToken(name.trim(), days)
      fresh = { id: made.id, token: made.token }
      name = ''
      error = ''
      tokens = (await listOperatorTokens()).tokens
    } catch (e) {
      fail(e)
    } finally {
      busy = ''
    }
  }

  async function revoke(id: number) {
    revokePending = null
    if (busy) return
    busy = 'revoke'
    try {
      await revokeOperatorToken(id)
      if (fresh?.id === id) fresh = null
      error = ''
      tokens = (await listOperatorTokens()).tokens
    } catch (e) {
      fail(e)
    } finally {
      busy = ''
    }
  }

  function when(ms?: number): string {
    return ms ? formatWhen(ms, timeZone, dateFormat) : 'never'
  }

  function ends(token: OperatorToken): string {
    if (!token.expiresAt) return 'does not expire'
    return token.expiresAt <= Date.now() ? `expired ${when(token.expiresAt)}` : `expires ${when(token.expiresAt)}`
  }
</script>

<section class="block" aria-labelledby="operator-make">
  <h2 id="operator-make">Make an operator token</h2>
  <p class="muted">For whoever looks after this controller for you, or a script they run. It can take and download instance copies, set how copies are kept and single sign-on's button and password setting, and change or cut off a person's access. It cannot do anything else: it cannot make an admin, touch the owner, or make or end tokens. A token is shown once, then only its name remains.</p>
  <form onsubmit={make} aria-busy={busy === 'make'}>
    <div class="fields">
      <label class="field" for="operator-name">Token name
        <input id="operator-name" bind:value={name} placeholder="e.g. nightly copy" maxlength="80" autocomplete="off" required disabled={!!busy} />
      </label>
      <label class="field" for="operator-days">Expires after
        <select id="operator-days" bind:value={days} disabled={!!busy}>
          {#each expiries as option (option.days)}<option value={option.days}>{option.label}</option>{/each}
        </select>
      </label>
    </div>
    <div><button type="submit" class="btn primary" disabled={!!busy}>{busy === 'make' ? 'Creating…' : 'Create token'}</button></div>
  </form>
  {#if fresh}
    <div class="fresh" role="status">
      <p>Token created. Copy it now; it disappears when you leave this page.</p>
      <div class="secret"><code>{fresh.token}</code><CopyButton text={fresh.token} label="Copy token" /><button type="button" class="btn quiet" onclick={() => (fresh = null)}>Dismiss</button></div>
    </div>
  {/if}
</section>

{#if error}<p class="notice" role="alert">{error}</p>{/if}

<CollectionPanel label="Operator tokens" count={countLabel}>
  {#snippet actions()}
    <button type="button" class="btn quiet" onclick={load} disabled={loading}>Refresh</button>
  {/snippet}
  {#if loading}
    <Skeleton label="Reading tokens…" shape="lines" count={3} />
  {:else if failed}
    <div class="state-block">
      <h2>The operator tokens could not be read.</h2>
      <button type="button" class="btn" onclick={load}>Try again</button>
    </div>
  {:else if tokens.length === 0}
    <div class="state-block">
      <h2>No operator tokens yet.</h2>
      <p>A token you make for whoever looks after this controller appears here.</p>
    </div>
  {:else}
    <ul class="list">
      {#each tokens as token (token.id)}
        <li>
          <div class="main">
            <strong>{token.name}</strong>
            <small>made {when(token.createdAt)} · last used {when(token.lastUsedAt)} · {ends(token)}</small>
          </div>
          <div class="action">
            <button type="button" class="btn quiet danger" onclick={() => (revokePending = token)} disabled={!!busy}>Revoke</button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</CollectionPanel>

{#if revokePending}
  <ConfirmDialog title={`Revoke ${revokePending.name}?`} body="Whoever uses this token loses access at once. You can make a replacement, but this token cannot be restored." confirmLabel="Revoke token" danger onconfirm={() => { if (revokePending) void revoke(revokePending.id) }} oncancel={() => (revokePending = null)} />
{/if}

<style>
  .block { margin-bottom: 24px; }
  .block h2 { margin: 0; font: 500 1.25rem/1.2 var(--serif); letter-spacing: -0.02em; }
  .muted { margin: 8px 0 0; max-width: 70ch; color: var(--muted); }
  .notice { margin: 16px 0; padding: 8px 12px; border: 1px solid var(--bad); border-radius: 8px; background: var(--card); }
  /* minmax(0, 1fr): a text field is about 20 characters wide by default, which overflowed the card on a 320 px phone. */
  form { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; margin-top: 16px; }
  .fields { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 1fr); gap: 12px; align-items: start; }
  .field { display: grid; gap: 4px; color: var(--muted); font-size: 0.875rem; }
  .field input, .field select { width: 100%; }
  .fresh { margin-top: 16px; padding: 12px; border: 1px solid var(--accent); border-radius: 8px; background: var(--tint); }
  .fresh p { margin: 0 0 8px; font-size: 0.88rem; }
  .secret { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
  .secret code { min-width: 0; overflow-wrap: anywhere; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; }
  .list > li { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: start; gap: 12px; padding: 16px 2px; border-top: 1px solid var(--line-soft); }
  .list > li:first-child { border-top: 0; }
  .main { min-width: 0; }
  .main strong { overflow-wrap: anywhere; }
  .main small { display: block; margin-top: 3px; color: var(--muted); font-size: 0.875rem; line-height: 1.4; font-variant-numeric: tabular-nums; }
  .action { justify-self: end; }
  .state-block { padding: 24px 0 16px; max-width: 58ch; }
  .state-block h2 { margin: 0; font: 500 1.25rem/1.2 var(--serif); letter-spacing: -0.02em; }
  .state-block p { margin: 6px 0 12px; color: var(--muted); }
  @media (max-width: 560px) {
    .fields { grid-template-columns: minmax(0, 1fr); }
    .list > li { grid-template-columns: minmax(0, 1fr); }
    .action { justify-self: start; }
  }
  @media (pointer: coarse) { .field input, .field select, .action .btn { min-height: 44px; } }
</style>

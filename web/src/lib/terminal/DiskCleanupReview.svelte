<script lang="ts">
  import { onMount, tick } from 'svelte'
  import WorkspaceDialog from './WorkspaceDialog.svelte'
  import { applyDiskCleanup, reviewDiskCleanup, type DiskCleanupResult } from './api'
  import FilesystemHealth from './FilesystemHealth.svelte'
  import UbuntuCleanup from './UbuntuCleanup.svelte'
  import type { MachineHealth } from './api'
  import { bytes, fresh } from './health'
  import { formatWhen } from '../time'

  let { health, now, agent, host, timeZone = '', dateFormat = 'locale', onclose }: { health?: MachineHealth; now: number; agent: string; host: string; timeZone?: string; dateFormat?: string; onclose: () => void } = $props()
  let plan = $state<DiskCleanupResult>()
  let result = $state<DiskCleanupResult>()
  let loading = $state(true), applying = $state(false), confirming = $state(false)
  let problem = $state('')
  let cancelButton = $state<HTMLButtonElement>()
  let removeButton = $state<HTMLButtonElement>()
  const preview = new AbortController()
  const candidates = $derived(plan?.candidates ?? [])
  const estimate = $derived(candidates.reduce((sum, row) => sum + row.bytes, 0))
  const failures: Partial<Record<DiskCleanupResult['state'], string>> = {
    expired: 'This review expired. Check again before removing anything.',
    changed: 'The downloads changed. Review the new list before removing anything.',
    busy: 'The machine is busy with software maintenance. Wait a moment and try again.',
    denied: 'Storage review is no longer allowed on this machine.',
    unavailable: 'The machine could not confirm this request. Check again before taking another action.',
    unsupported: 'This connector does not support Reet download cleanup.',
  }

  async function load() {
    if (applying || preview.signal.aborted) return
    loading = true; problem = ''; plan = undefined; result = undefined; confirming = false
    try {
      const value = await reviewDiskCleanup(agent, preview.signal)
      if (value.state === 'preview') plan = value
      else problem = failures[value.state] ?? 'The machine did not provide a storage review.'
    } catch (e) {
      if (!preview.signal.aborted) problem = e instanceof Error ? e.message : 'Could not read storage on this machine.'
    } finally { loading = false }
  }
  onMount(() => { void load(); return () => preview.abort() })
  async function confirm() {
    if (!plan?.token || applying) return
    confirming = true
    await tick()
    cancelButton?.focus()
  }
  async function apply() {
    const token = plan?.token
    if (!token || !confirming || applying) return
    // Consume the browser's permit before awaiting. The machine independently
    // checks expiry, ownership, unchanged candidates and local consent.
    plan = undefined; applying = true; confirming = false
    problem = ''
    try {
      const value = await applyDiskCleanup(agent, token)
      if (value.state === 'applied' || value.state === 'partial') result = value
      else problem = failures[value.state] ?? 'Removal could not be confirmed.'
    } catch (e) { problem = e instanceof Error ? e.message : 'Removal could not be confirmed. Check again.' }
    finally { applying = false }
  }
  const items = (n: number) => n === 1 ? '1 download' : `${n} downloads`
</script>

<WorkspaceDialog title="Review disk space" subtitle={host} closeDisabled={applying} {onclose}>
  {#if health?.storage?.length && health.connection?.report}
    <FilesystemHealth title="Filesystems" rows={health.storage} scope={health.connection.report.scope}
      current={fresh(health, now)} seenAt={health.connection.reportAt} {now} />
  {/if}
  <section aria-label="Reet software downloads">
    <h3>Reet software downloads</h3>
    <p class="intro">Only unfinished OpenCode downloads older than 24 hours can be removed here.</p>
    {#if loading}<p role="status">Checking {host}…</p>
    {:else if applying}<p role="status">Removing the reviewed downloads on {host}…</p>
    {:else if problem}<p class="problem" role="status">{problem}</p>
    {:else if result}
      <div class="receipt" role="status">
        <strong>Removed {items(result.removed ?? 0)} · {bytes(result.removedBytes ?? 0)} of files</strong>
        {#if result.state === 'partial'}<p>Stopped before finishing. Check again to review what’s left.</p>{/if}
        {#if result.freeBefore != null && result.freeAfter != null}
          <p>Free space before: {bytes(result.freeBefore)}. After: {bytes(result.freeAfter)}.</p>
          <p class="intro">These are filesystem readings; other activity on the machine can change them.</p>
        {/if}
      </div>
    {:else if plan}
      {#if plan.freeBefore != null}<p>{bytes(plan.freeBefore)} free on the download filesystem</p>{/if}
      {#if plan.retainedBytes}<p>{bytes(plan.retainedBytes)} of recent downloads kept for retry.</p>{/if}
      {#if candidates.length}
        <h4>Safe to remove · {bytes(estimate)} in {items(candidates.length)}</h4>
        <ul>
          {#each candidates as file (file.name)}
            <li><code>{file.name}</code><span>{bytes(file.bytes)} · {formatWhen(file.modifiedAt, timeZone, dateFormat)}</span></li>
          {/each}
        </ul>
        {#if plan.more}<p class="intro">This review covers only the downloads shown. Check again for more.</p>{/if}
        <p class="intro">Reet checks the list again before removal.</p>
      {:else}<p>No expired downloads to remove.</p>{/if}
      {#if plan.goCaches?.length}
        <h4>Go caches · measured only</h4>
        <p class="intro">For the connector account. Your shell can use different paths. Reet won’t remove these.</p>
        <ul>
          {#each plan.goCaches as cache (cache.kind)}
            <li><strong>{cache.kind === 'build' ? 'Go build cache' : 'Go module cache'}</strong>
              <span>{cache.state === 'partial' ? `At least ${bytes(cache.bytes ?? null)}` : cache.state === 'measured' ? bytes(cache.bytes ?? null) : cache.state === 'missing' ? 'Not found' : cache.state === 'disabled' ? 'Disabled' : 'Not measured'}</span>
              {#if cache.path}<code class="cache-path">{cache.path}</code>{/if}
            </li>
          {/each}
        </ul>
      {/if}
    {/if}
  </section>

  {#if !loading && !applying}
    <div class="actions">
      {#if confirming}
        <p>Remove only these {items(candidates.length)} from <strong>{host}</strong>?</p>
        <button class="btn" bind:this={cancelButton} onclick={async () => { confirming = false; await tick(); removeButton?.focus() }}>Keep downloads</button>
        <button class="btn danger" onclick={apply}>Confirm removal</button>
      {:else}
        <button class="btn" onclick={load}>Check again</button>
        {#if plan?.token}<button class="btn" bind:this={removeButton} onclick={confirm}>Remove expired downloads…</button>{/if}
      {/if}
    </div>
  {/if}
  {#if plan && !confirming}<UbuntuCleanup caches={plan.goCaches} />{/if}
</WorkspaceDialog>

<style>
  h3, h4 { margin: 0 0 7px; font-size: 16px; }
  h4 { margin-top: 16px; }
  p { margin: 7px 0; overflow-wrap: anywhere; }
  .intro, li span { color: var(--muted); }
  .problem { color: var(--bad); }
  ul { margin: 0; padding: 0; list-style: none; }
  li { border-top: 1px solid var(--line-soft); padding: 8px 0; display: flex; gap: 6px 10px; flex-wrap: wrap; overflow-wrap: anywhere; }
  li span { margin-left: auto; font-variant-numeric: tabular-nums; }
  li code { overflow-wrap: anywhere; min-width: 0; max-width: 100%; }
  .cache-path { flex-basis: 100%; color: var(--muted); }
  .receipt { border-top: 1px solid var(--line-soft); padding-top: 10px; }
  .actions { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
  .actions p { flex-basis: 100%; margin: 0; }
  .actions button { min-height: 44px; }
  .danger { color: var(--bad); }
</style>

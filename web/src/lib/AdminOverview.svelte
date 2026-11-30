<script lang="ts">
  import type { AdminStatus } from './api'

  let { status }: { status: AdminStatus } = $props()

  function when(value: string): string {
    const n = Number(value)
    return n ? new Date(n).toLocaleString() : 'Never'
  }

  function size(n: number): string {
    if (n < 1024) return `${n} B`
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
    return `${(n / (1024 * 1024)).toFixed(1)} MB`
  }
</script>

<h2 class="vh">Instance overview</h2>
<div class="cards" id="admin-overview">
  <article>
    <h3>Version</h3>
    <p>{status.version}</p>
    <small>{status.commit}</small>
  </article>
  <article>
    <h3>skills.sh</h3>
    <p class:ok={status.skillsSh} class:bad={!status.skillsSh}>{status.skillsSh ? 'Reachable' : 'Not reachable'}</p>
    <small>{status.metaLastError || `Last metadata ${when(status.metaLastOK)}`}</small>
  </article>
  <article>
    <h3>Database</h3>
    <p>{size(status.db.size)}</p>
    <small><code>{status.db.path}</code></small>
  </article>
  <article>
    <h3>Topics</h3>
    <p>{status.topics.lastSynced ? 'Synced' : 'Not yet'}</p>
    <small>{status.topics.lastSynced ? when(status.topics.lastSynced) : status.topics.lastError || 'Waiting for the first seed'}</small>
  </article>
</div>

<div class="stages">
  <span><strong>{status.stages.use}</strong> in use</span>
  <span><strong>{status.stages.try}</strong> to test</span>
  <span><strong>{status.stages.shelf}</strong> parked</span>
  <span><strong>{status.counts.liked}</strong> liked</span>
</div>

<style>
  h3, #admin-overview { scroll-margin-top: 24px; }
  .cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); gap: 12px; margin-top: 24px; }
  .cards article { padding: 20px; background: var(--card); border: 1px solid var(--line); border-radius: 12px; }
  .cards h3 {
    margin: 0; color: var(--muted); font-size: 0.875rem; font-weight: 600;
  }
  .cards p { margin: 6px 0 0; font: 500 1.7rem/1.2 var(--serif); font-variant-numeric: tabular-nums; }
  .cards p.ok { color: var(--good); }
  .cards p.bad { color: var(--bad); }
  .cards small { display: block; margin-top: 4px; color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
  .stages { display: flex; flex-wrap: wrap; gap: 8px 16px; margin-top: 16px; color: var(--muted); font-size: 0.9rem; font-variant-numeric: tabular-nums; }
  .stages strong { color: var(--ink); font-variant-numeric: tabular-nums; }
  @media (max-width: 560px) {
    .cards article { padding: 16px; }
    .cards { grid-template-columns: 1fr 1fr; }
  }
</style>

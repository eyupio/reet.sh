<script lang="ts">
  import type { FleetSetupBatch } from '../terminal/api'
  import { setupBatchSummary } from '../fleetSetup'
  import { formatWhen } from '../time'

  // The copies the controller remembers, newest first. Opening one shows each machine, with Undo.
  let { copies, timeZone = '', dateFormat = 'locale', onopen }: {
    copies: FleetSetupBatch[]
    timeZone?: string
    dateFormat?: string
    onopen: (batch: FleetSetupBatch) => void
  } = $props()
</script>

<ul>
  {#each copies as batch (batch.id)}
    <li data-recent={batch.id}>
      <div class="text">
        <span class="name">From {batch.sourceHost}, <time datetime={new Date(batch.createdAt).toISOString()}>{formatWhen(batch.createdAt, timeZone, dateFormat)}</time></span>
        <span class="result" data-recent-line>{setupBatchSummary(batch).headline}</span>
      </div>
      <button class="btn" type="button" onclick={() => onopen(batch)}>Open<span class="vh"> the copy from {batch.sourceHost}</span></button>
    </li>
  {/each}
</ul>

<style>
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 12px 16px; }
  li + li { border-top: 1px solid var(--line); }
  .text { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; }
  .name { font-weight: 600; }
  .result { color: var(--muted); font-size: 0.875rem; }
  .btn { flex: none; }
</style>

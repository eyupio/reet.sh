<script lang="ts">
  import { seenable, type WaitingEntry } from '../home/homeWaiting'

  // Clears every waiting session that only needs a look (a bell, a failure, a stop, a finish to review) in one press, so a
  // person is not made to open each one. What asks for an answer or a decision stays, and the label says how many it takes
  // when that is not everything. From two up only: one entry has its own Mark seen.
  let { entries, onseen }: { entries: readonly WaitingEntry[]; onseen?: (...sessionIds: string[]) => void | Promise<void> } = $props()
  const ids = $derived(seenable(entries))
  let busy = $state(false)
  async function clear() {
    if (busy) return
    busy = true
    try { await onseen?.(...ids) } finally { busy = false }
  }
</script>

{#if ids.length >= 2}
  <button type="button" class="all" aria-busy={busy} title={ids.length < entries.length ? `Clears the ${ids.length} that only need a look. The other ${entries.length - ids.length} have to be opened.` : undefined} onclick={() => void clear()}>
    {ids.length === entries.length ? 'Mark all seen' : `Mark ${ids.length} seen`}
  </button>
{/if}

<style>
  .all {
    flex: none; margin-left: auto; justify-self: end; min-height: 32px; padding: 0 12px;
    border: 1px solid var(--line); border-radius: 6px; background: transparent; color: var(--ink);
    font: 500 14px/1 var(--sans); cursor: pointer;
  }
  .all:hover { border-color: var(--line-strong); background: var(--card); }
  .all[aria-busy='true'] { cursor: progress; color: var(--muted); }
  @media (max-width: 1099.98px), (pointer: coarse) { .all { min-height: 44px; } }
</style>

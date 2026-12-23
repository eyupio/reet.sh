<script lang="ts">
  import type { Snippet } from 'svelte'

  // One bounded surface for a collection of records: a count, the page's own controls,
  // an optional filter toolbar, and the records themselves. The page keeps its heading;
  // this panel carries the working part of it.
  let { label, count, compact = false, actions, toolbar, children }: {
    label: string
    count: string
    /** The toolbar comes first and its filters show the counts, so `count` is only read out; the records bring their own padding. */
    compact?: boolean
    actions?: Snippet
    toolbar?: Snippet
    children: Snippet
  } = $props()
</script>

<section class="collection" class:compact aria-label={label}>
  {#if compact}<p class="vh" role="status">{count}</p>
  {:else}
    <div class="head">
      <p class="count" role="status">{count}</p>
      {#if actions}<div class="actions">{@render actions()}</div>{/if}
    </div>
  {/if}
  {#if toolbar}<div class="toolbar">{@render toolbar()}</div>{/if}
  <div class="body">{@render children()}</div>
</section>

<style>
  .collection { border: 1px solid var(--line); border-radius: 12px; background: var(--card); }
  .head { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 12px 16px; padding: 16px 20px; border-bottom: 1px solid var(--line); }
  .count { margin: 0; color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .actions { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
  .toolbar { padding: 16px 20px; border-bottom: 1px solid var(--line-soft); }
  .body { padding: 0 20px 20px; }
  @media (max-width: 650px) {
    .head { padding: 12px 16px; }
    .toolbar { padding: 0 16px 12px; }
    .body { padding: 0 16px 16px; }
  }
  .compact .toolbar { padding: 12px 16px; border-color: var(--line); }
  .compact .body { padding: 0; }
</style>

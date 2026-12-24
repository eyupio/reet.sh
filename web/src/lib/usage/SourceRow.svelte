<script lang="ts">
  import type { Snippet } from 'svelte'

  // One source the controller reads: what it holds for the period in a line, and the rest in place under Details.
  let { id, name, label = '', summary, details, open = $bindable(false), ...rest }: {
    /** The heading's, for the focus to go to. */
    id: string
    name: string
    /** What the row covers when that is not the period chosen. */
    label?: string
    summary: Snippet
    details?: Snippet
    open?: boolean
    [data: `data-${string}`]: unknown
  } = $props()
</script>

<li class="source" {...rest}>
  <h3 {id}>{name}{#if label}<span class="detail">{label}</span>{/if}</h3>
  <div class="summary">{@render summary()}</div>
  {#if details}
    <button type="button" class="btn" aria-expanded={open} aria-controls={open ? `${id}-details` : undefined} onclick={() => (open = !open)}>Details<span class="vh"> of {name}</span></button>
    {#if open}<div class="details" id={`${id}-details`}>{@render details()}</div>{/if}
  {/if}
</li>

<style>
  .source { display: grid; grid-template-columns: 220px minmax(0, 1fr) auto; align-items: center; gap: 8px 24px; min-height: 60px; padding: 10px 16px; }
  .source + :global(.source) { border-top: 1px solid var(--line-soft); }
  .summary { min-width: 0; }
  .details { grid-column: 1 / -1; min-width: 0; padding: 8px 0 6px; }
  @media (max-width: 699px) { .source { grid-template-columns: minmax(0, 1fr) auto; } .summary { grid-column: 1 / -1; grid-row: 2; } }
</style>

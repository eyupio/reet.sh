<script lang="ts">
  import type { UsageColumn, UsageSort } from '../usage'

  // A column's header that sorts by it: words from A, figures and dates from the largest and the latest, and the other way
  // round on a second press.
  let { column, sort = $bindable() }: { column: UsageColumn; sort: UsageSort } = $props()
  const on = $derived(sort.key === column.key)
</script>

<th scope="col" class:num={column.kind === 'number'} aria-sort={on ? (sort.desc ? 'descending' : 'ascending') : undefined}>
  <button type="button" onclick={() => (sort = { key: column.key, desc: on ? !sort.desc : column.kind !== 'text' })}>{column.label}</button>
</th>

<style>
  button { display: inline-flex; align-items: center; gap: 6px; min-height: 44px; margin: -10px 0; padding: 0; border: 0; border-radius: 6px; background: none; color: var(--muted); font: 600 14px/1.3 var(--sans); white-space: nowrap; cursor: pointer; }
  button:hover, [aria-sort] button { color: var(--ink); }
  /* Over figures the arrow stands before the word, so the word lines up with them. */
  .num button { flex-direction: row-reverse; }
  /* The arrow keeps its room while it is hidden, so sorting moves no heading. The cell's aria-sort says the same. */
  button::after { content: '↓'; content: '↓' / ''; visibility: hidden; }
  [aria-sort] button::after { visibility: visible; }
  [aria-sort='ascending'] button::after { content: '↑'; content: '↑' / ''; }
</style>

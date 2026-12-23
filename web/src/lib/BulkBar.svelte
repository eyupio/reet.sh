<script lang="ts">
  import type { Snippet } from 'svelte'

  // The bar at the foot of the page that acts on what is ticked. A toolbar: one Tab stop, the button last used in the bar
  // (at first its first one that works), and the arrow keys, Home and End to move along it. A step that is a small form
  // (`form`) keeps plain Tab order instead, and its field keeps its own keys.
  let { count, label, form = false, height = $bindable(0), children }: {
    count: number; label: string; form?: boolean
    /** How tall the bar is, for a page that keeps something clear of it. */
    height?: number
    children: Snippet
  } = $props()

  let bar = $state<HTMLElement>()
  let current = $state<HTMLElement | null>(null)
  const controls = () => (bar ? [...bar.querySelectorAll<HTMLElement>('input, select, button:not(:disabled)')] : [])
  // The first control that works: where focus goes when the one that had it cannot be used any more.
  export const first = () => controls()[0]

  function stops() {
    const list = controls()
    const stop = current && list.includes(current) ? current : list[0]
    for (const el of list) el.tabIndex = form || el === stop ? 0 : -1
  }
  // The buttons that work change with what is ticked, which only the bar's contents know, so the contents are watched.
  $effect(() => {
    void [form, count, current]
    stops()
    if (!bar) return
    const changed = new MutationObserver(stops)
    changed.observe(bar, { subtree: true, childList: true, attributes: true, attributeFilter: ['disabled'] })
    return () => changed.disconnect()
  })
  function keys(e: KeyboardEvent) {
    if (form || !['ArrowRight', 'ArrowLeft', 'Home', 'End'].includes(e.key) || !(e.target instanceof HTMLButtonElement)) return
    const list = controls()
    const at = list.indexOf(e.target)
    if (at < 0) return
    const to = e.key === 'Home' ? 0 : e.key === 'End' ? list.length - 1 : (at + (e.key === 'ArrowRight' ? 1 : list.length - 1)) % list.length
    e.preventDefault()
    list[to].focus()
  }
  function focused(e: FocusEvent) {
    if (e.target instanceof HTMLElement && controls().includes(e.target)) current = e.target
  }
</script>

<div class="bulk" role="toolbar" aria-label={label} tabindex="-1" bind:this={bar} bind:offsetHeight={height} onkeydown={keys} onfocusin={focused}>
  <strong>{count === 1 ? '1 selected' : `${count} selected`}</strong>
  {@render children()}
</div>

<style>
  .bulk {
    position: fixed; left: 50%; bottom: calc(24px + var(--bottom-chrome, 0px)); transform: translateX(-50%); z-index: 19;
    display: flex; align-items: center; gap: 8px; flex-wrap: wrap; width: max-content; max-width: calc(100vw - 32px);
    padding: 8px 8px 8px 18px; border: 1px solid var(--line-strong); border-radius: 14px; background: var(--card); box-shadow: 0 18px 40px -20px var(--scrim);
  }
  .bulk strong { font-size: 0.9375rem; margin-right: 8px; font-variant-numeric: tabular-nums; }
  .bulk :global(.btn) { min-height: 44px; border-radius: 10px; }
  .bulk :global(.danger) { color: var(--bad); }
  .bulk :global(form) { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .bulk :global(input), .bulk :global(select) { min-height: 44px; width: 12rem; }
  @media (max-width: 560px) {
    .bulk { width: calc(100vw - 24px); bottom: calc(12px + var(--bottom-chrome, 0px)); padding: 8px 10px; }
    .bulk :global(.btn) { flex: 1; }
    .bulk :global(form), .bulk :global(input), .bulk :global(select) { width: 100%; }
  }
</style>

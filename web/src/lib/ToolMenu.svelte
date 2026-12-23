<script lang="ts">
  import type { Snippet } from 'svelte'
  import Icon, { type IconName } from './Icon.svelte'

  // A toolbar button that drops a small panel: filters, view choices or a few actions. A press outside, moving focus out or
  // Escape closes it. With `icon` alone the button shows only that and `label` names it.
  let { label, icon, iconOnly = false, count = 0, children }: {
    label: string
    icon?: IconName
    iconOnly?: boolean
    /** How many of the choices inside are not at their default. */
    count?: number
    /** Drawn while open; `close` shuts the panel and gives focus back to the button. */
    children: Snippet<[() => void]>
  } = $props()

  const id = $props.id()
  let open = $state(false)
  let root = $state<HTMLElement>()
  let button = $state<HTMLButtonElement>()

  let drop = $state<HTMLElement>()
  // Near an edge the panel moves back in rather than off the screen.
  $effect(() => {
    if (!drop) return
    const { left, right } = drop.getBoundingClientRect()
    drop.style.translate = `${Math.max(0, 16 - left) - Math.max(0, right - document.documentElement.clientWidth + 16)}px`
  })

  function close() {
    open = false
    button?.focus()
  }
  // The searchable list of a select inside is drawn on its own layer, so it counts as inside.
  function leave(event: Event) {
    if (open && event.target instanceof Element && !root?.contains(event.target) && !event.target.closest('.cbx')) open = false
  }
  function keys(event: KeyboardEvent) {
    if (event.key !== 'Escape' || !open || event.defaultPrevented) return
    event.preventDefault()
    close()
  }
</script>

<svelte:window onpointerdown={leave} onfocusin={leave} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="tool-menu" bind:this={root} onkeydown={keys}>
  <button type="button" class="btn" class:icon-only={iconOnly} bind:this={button} aria-expanded={open} aria-controls={open ? id : undefined}
    aria-label={iconOnly ? label : undefined} title={icon ? label : undefined} onclick={() => (open = !open)}>
    {#if icon}<Icon name={icon} size={18} />{/if}{#if !iconOnly}<span>{label}</span>{#if count}{' '}<small>{count}</small>{/if}{/if}
  </button>
  {#if open}<div class="drop" bind:this={drop} {id} role="group" aria-label={label}>{@render children(close)}</div>{/if}
</div>

<style>
  .tool-menu { position: relative; display: inline-flex; }
  .btn { min-height: 40px; padding: 0 12px; gap: 8px; color: var(--muted); font-size: 0.875rem; }
  .btn:hover, .btn[aria-expanded='true'] { color: var(--ink); }
  .btn[aria-expanded='true'] { border-color: var(--muted); }
  .btn:has(small) { color: var(--ink); border-color: var(--accent); background: var(--tint); }
  .btn small { font: 500 0.875rem var(--mono); font-variant-numeric: tabular-nums; }
  .icon-only { width: 40px; padding: 0; }
  .drop {
    position: absolute; z-index: 30; top: calc(100% + 6px); right: 0; display: grid; gap: 14px; width: max-content; min-width: 220px; max-width: min(360px, calc(100vw - 32px));
    max-height: min(70dvh, 560px); overflow: auto; padding: 14px; border: 1px solid var(--line-strong); border-radius: 12px; background: var(--card-raised); box-shadow: var(--shadow);
  }
  @media (pointer: coarse), (max-width: 650px) { .btn { min-height: 44px; min-width: 44px; } .icon-only { width: 44px; } }
  @media (max-width: 650px) {
    .btn { padding: 0 11px; }
    .btn:has(:global(svg)) span { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  }
</style>

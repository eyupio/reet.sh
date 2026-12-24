<script module lang="ts">
  /** `note` is a second line, for what a label has no room to say. */
  export type MenuItem = { label: string; note?: string; run?: () => void; href?: string; newTab?: boolean; danger?: boolean; disabled?: boolean } | 'line'
</script>

<script lang="ts">
  import DeskMenu from './desks/DeskMenu.svelte'

  // The ⋯ button of a page header or a list row: DeskMenu under its right edge (it opens above when there is no room).
  let { label, items }: { label: string; items: MenuItem[] } = $props()

  let button = $state<HTMLButtonElement>()
  let at = $state<{ x: number; y: number } | null>(null)
  function place() {
    const box = button!.getBoundingClientRect()
    return { x: box.right - 210, y: box.bottom + 4 } // 210 is DeskMenu's min-width
  }
  function toggle() { at = at ? null : place() }
  // The menu is fixed where it opened, so it closes once a scroll has moved its button. A scroll inside the menu, or of
  // something else on the page, moves no button.
  function scrolled() {
    if (!at) return
    const now = place()
    if (now.x === at.x && now.y === at.y) return
    at = null
    button?.focus({ preventScroll: true })
  }
  function close(focus: boolean) { at = null; if (focus) button?.focus() }
  // Focus goes back first, so a dialog the action opens returns to this button when it closes.
  function pick(run?: () => void) { close(true); run?.() }
</script>

<svelte:window onscrollcapture={scrolled} />

{#snippet words(item: Exclude<MenuItem, 'line'>)}{#if item.note}<span class="noted">{item.label} <small>{item.note}</small></span>{:else}{item.label}{/if}{/snippet}

<button type="button" class="more" bind:this={button} aria-label={label} aria-haspopup="menu" aria-expanded={!!at} onclick={toggle}>⋯</button>

{#if at}
  <DeskMenu x={at.x} y={at.y} {label} opener={button} onclose={close}>
    {#each items as item, i (i)}
      {#if item === 'line'}<hr />
      {:else if item.href && !item.disabled}<a role="menuitem" href={item.href} target={item.newTab ? '_blank' : undefined} rel={item.newTab ? 'noopener noreferrer' : undefined} class:danger={item.danger} onclick={() => pick(item.run)}>{@render words(item)}</a>
      {:else}<button type="button" role="menuitem" class:danger={item.danger} disabled={item.disabled} onclick={() => pick(item.run)}>{@render words(item)}</button>{/if}
    {/each}
  </DeskMenu>
{/if}

<style>
  .more { width: 36px; height: 36px; flex: none; padding: 0; border: 0; border-radius: 8px; background: none; color: var(--muted); font: inherit; font-size: 20px; line-height: 1; cursor: pointer; }
  .more:hover, .more[aria-expanded='true'] { color: var(--ink); background: var(--line-soft); }
  .more:focus-visible { outline: 2px solid var(--focus); outline-offset: 0; }
  /* DeskMenu draws every item in the ink colour; a danger item keeps the danger colour. */
  :global(.desk-menu) [role='menuitem'].danger:not(:disabled) { color: var(--bad); }
  .noted { min-width: 0; padding: 6px 0; }
  .noted small { display: block; color: var(--muted); font-size: 14px; white-space: normal; overflow-wrap: anywhere; }
  @media (pointer: coarse) { .more { width: 44px; height: 44px; } }
</style>

<script module lang="ts">
  export type MenuItem = { label: string; run?: () => void; href?: string; danger?: boolean; disabled?: boolean } | 'line'
</script>

<script lang="ts">
  import DeskMenu from './desks/DeskMenu.svelte'

  // The ⋯ button of a page header or a list row: DeskMenu under its right edge (it opens above when there is no room).
  let { label, items }: { label: string; items: MenuItem[] } = $props()

  let button = $state<HTMLButtonElement>()
  let at = $state<{ x: number; y: number } | null>(null)
  function toggle() {
    if (at) { at = null; return }
    const box = button!.getBoundingClientRect()
    at = { x: box.right - 210, y: box.bottom + 4 } // 210 is DeskMenu's min-width
  }
  function close(focus: boolean) { at = null; if (focus) button?.focus() }
  // Focus goes back first, so a dialog the action opens returns to this button when it closes.
  function pick(run?: () => void) { close(true); run?.() }
</script>

<button type="button" class="more" bind:this={button} aria-label={label} aria-haspopup="menu" aria-expanded={!!at} onclick={toggle}>⋯</button>

{#if at}
  <DeskMenu x={at.x} y={at.y} {label} opener={button} onclose={close}>
    {#each items as item, i (i)}
      {#if item === 'line'}<hr />
      {:else if item.href && !item.disabled}<a role="menuitem" href={item.href} class:danger={item.danger} onclick={() => pick(item.run)}>{item.label}</a>
      {:else}<button type="button" role="menuitem" class:danger={item.danger} disabled={item.disabled} onclick={() => pick(item.run)}>{item.label}</button>{/if}
    {/each}
  </DeskMenu>
{/if}

<style>
  .more { width: 36px; height: 36px; flex: none; padding: 0; border: 0; border-radius: 8px; background: none; color: var(--muted); font: inherit; font-size: 20px; line-height: 1; cursor: pointer; }
  .more:hover, .more[aria-expanded='true'] { color: var(--ink); background: var(--line-soft); }
  .more:focus-visible { outline: 2px solid var(--focus); outline-offset: 0; }
  /* DeskMenu draws every item in the ink colour; a danger item keeps the danger colour. */
  :global(.desk-menu) [role='menuitem'].danger:not(:disabled) { color: var(--bad); }
  @media (pointer: coarse) { .more { width: 44px; height: 44px; } }
</style>

<script lang="ts">
  import { onMount, tick, type Snippet } from 'svelte'
  import { PROJECT_COLOURS, projectColour, type ProjectColour } from '../projectColour'

  // One small menu for the Desks screens (a desk card, the desk switcher and menu, a tab, a pane). It opens at a point,
  // takes focus on its first item, moves with the arrows and Home/End, and closes on Escape, a press outside or Tab,
  // giving focus back to what opened it. The colour row is project colour's palette and swatches.
  let { x, y, label, opener, onclose, colour, oncolour, wide = false, children }: {
    x: number
    y: number
    label: string
    opener?: HTMLElement | null
    onclose: (focus: boolean) => void
    /** With oncolour, draws the palette as a row of swatches with this one ticked. */
    colour?: ProjectColour
    oncolour?: (colour: ProjectColour) => void
    /** Two columns where there is room, for a menu of labelled groups. The first group has the first column. */
    wide?: boolean
    children: Snippet
  } = $props()

  const EDGE = 8
  let menu = $state<HTMLElement>()
  let vw = $state(typeof window === 'undefined' ? 1024 : innerWidth)
  let vh = $state(typeof window === 'undefined' ? 768 : innerHeight)
  let size = $state({ w: 240, h: 320 })
  const items = () => [...(menu?.querySelectorAll<HTMLElement>('[role^=menuitem]:not(:disabled)') ?? [])]
  onMount(() => { void tick().then(() => items()[0]?.focus()) })

  function measure() {
    if (!menu) return
    const w = menu.offsetWidth, h = menu.offsetHeight
    if (w !== size.w || h !== size.h) size = { w, h }
  }
  $effect(() => {
    const el = menu
    if (!el) return
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  })

  function keys(event: KeyboardEvent) {
    if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); onclose(true); return }
    if (event.key === 'Tab') { event.preventDefault(); onclose(true); return }
    if (!['ArrowDown', 'ArrowUp', 'Home', 'End', 'ArrowLeft', 'ArrowRight'].includes(event.key)) return
    const list = items(), at = list.indexOf(document.activeElement as HTMLElement)
    const inRow = (document.activeElement as HTMLElement | null)?.closest('.colours')
    if ((event.key === 'ArrowLeft' || event.key === 'ArrowRight') && !inRow) return
    event.preventDefault()
    const step = event.key === 'ArrowDown' || event.key === 'ArrowRight' ? 1 : -1
    list[event.key === 'Home' ? 0 : event.key === 'End' ? list.length - 1 : (at + step + list.length) % list.length]?.focus()
  }
  // Kept inside the window from its measured size: opens above the opener when it will not fit below, or clamps into
  // the viewport and scrolls when the viewport is shorter than the menu.
  const left = $derived(Math.min(Math.max(EDGE, x), Math.max(EDGE, vw - EDGE - size.w)))
  const top = $derived.by(() => {
    const maxTop = Math.max(EDGE, vh - EDGE - size.h)
    if (y <= maxTop) return Math.max(EDGE, y)
    const above = opener ? opener.getBoundingClientRect().top - 4 - size.h : -1
    if (above >= EDGE) return Math.min(above, maxTop)
    return maxTop
  })
</script>

<svelte:window
  onresize={() => { vw = innerWidth; vh = innerHeight }}
  onpointerdown={event => { if (menu && !menu.contains(event.target as Node) && !opener?.contains(event.target as Node)) onclose(false) }}
/>

<div class="desk-menu" class:wide role="menu" aria-label={label} tabindex="-1" bind:this={menu} style={`left:${left}px;top:${top}px`} onkeydown={keys}>
  {@render children()}
  {#if oncolour}
    <div class="colour"><span class="label">Colour</span>
    <div class="colours">{#each PROJECT_COLOURS as choice (choice.id)}<button type="button" role="menuitemradio" aria-checked={projectColour(colour) === choice.id} aria-label={choice.name} title={choice.name} style={`--swatch:${choice.hex}`} onclick={() => oncolour?.(choice.id)}>{choice.id === '' ? '×' : ''}</button>{/each}</div></div>
  {/if}
</div>

<style>
  .desk-menu { position: fixed; z-index: 60; box-sizing: border-box; min-width: 210px; max-width: min(280px, calc(100vw - 16px)); max-height: calc(100dvh - 16px); overflow-y: auto; overscroll-behavior: contain; display: flex; flex-direction: column; padding: 4px; border: 1px solid var(--line-strong); border-radius: 10px; background: var(--card-raised); box-shadow: 0 14px 34px var(--scrim); font-size: 14px; }
  .desk-menu > :global(*) { flex-shrink: 0; }
  .desk-menu :global(:is(button, a)[role^='menuitem']:not(.colours button)) { min-height: 34px; padding: 0 10px; border: 0; border-radius: 7px; background: transparent; color: var(--ink); font: inherit; text-align: left; text-decoration: none; display: flex; align-items: center; gap: 8px; cursor: pointer; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .desk-menu :global(:is(button, a)[role^='menuitem']:not(.colours button):hover:not(:disabled)) { background: var(--line-soft); }
  .desk-menu :global(:is(button, a)[role^='menuitem']:not(.colours button):focus-visible) { background: var(--line-soft); outline: 2px solid var(--accent-text); outline-offset: -2px; }
  /* As specific as the rule above, so a disabled item is drawn faint. */
  .desk-menu :global(button[role^='menuitem']:disabled:not(.colours button)) { color: var(--faint); cursor: default; }
  .desk-menu :global(button.danger[role^='menuitem']:not(.colours button)) { color: var(--bad); }
  .desk-menu :global(hr) { width: 100%; margin: 4px 0; border: 0; border-top: 1px solid var(--line-soft); }
  .desk-menu :global(.swatch) { width: 10px; height: 10px; border-radius: 3px; flex: none; background: var(--swatch, transparent); border: 1px solid var(--line-strong); }
  .desk-menu :global(.label) { display: block; margin: 0; padding: 5px 10px 1px; color: var(--muted); font-size: 14px; }
  .desk-menu :global([role='group']) { display: flex; flex-direction: column; }
  .wide :global([role='group'] + [role='group']) { margin-top: 4px; border-top: 1px solid var(--line-soft); }
  @media (min-width: 700px) {
    .wide { display: grid; grid-template-columns: repeat(2, minmax(210px, auto)); align-content: start; max-width: calc(100vw - 16px); column-gap: 8px; }
    .wide > :global(*) { grid-column: 2; }
    .wide > :global([role='group']:first-child:not(:only-child)) { grid-column: 1; grid-row: 1 / span 4; }
    .wide > :global([role='group']:nth-child(2)) { margin-top: 0; border-top: 0; }
  }
  .colours { display: flex; gap: 7px; padding: 4px 10px 6px; }
  .colours button { min-height: 0; width: 20px; height: 20px; padding: 0; border: 1px solid var(--line-strong); border-radius: 50%; background: var(--swatch); color: var(--ink); font-size: 14px; line-height: 1; cursor: pointer; }
  .colours button[aria-checked='true'] { box-shadow: 0 0 0 2px var(--accent); }
  .colours button:focus-visible { outline: 2px solid var(--accent-text); outline-offset: 2px; }
  @media (pointer: coarse) {
    .desk-menu :global(:is(button, a)[role^='menuitem']:not(.colours button)) { min-height: 44px; }
    .colours { gap: 4px; }
    .colours { flex-wrap: wrap; padding: 0 2px; }
    .colours button { width: 44px; height: 44px; padding: 11px; border: 0; background: var(--swatch) content-box; outline: 1px solid var(--line-strong); outline-offset: -11px; }
    .colours button[aria-checked='true'] { box-shadow: none; outline: 2px solid var(--accent); outline-offset: -9px; }
  }
</style>

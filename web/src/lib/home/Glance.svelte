<script lang="ts">
  import { onMount, type Snippet } from 'svelte'
  import { glancePosition } from './glance'

  // The floating pane a row shows on hover or focus: placed beside the row, flipped when there is no room, and
  // kept inside the viewport as its content grows. The host decides when it exists and whether the pointer is still
  // inside the row; this only places it and closes it on Escape.
  let { anchor, onclose, onkeep, children }: {
    anchor: HTMLElement
    onclose?: () => void
    /** The pointer or focus reached the card: the host can cancel its closing delay. */
    onkeep?: () => void
    children: Snippet
  } = $props()

  let box = $state<HTMLDivElement>()
  // svelte-ignore state_referenced_locally
  const start = anchor.getBoundingClientRect()
  let x = $state(start.right + 10), y = $state(start.top), shown = $state(false)

  function place() {
    if (!box) return
    const next = glancePosition(anchor.getBoundingClientRect(), box.offsetWidth, box.offsetHeight, innerWidth, innerHeight)
    x = next.x; y = next.y; shown = true
  }
  const key = (event: KeyboardEvent) => { if (event.key === 'Escape' && onclose) { event.preventDefault(); onclose() } }

  onMount(() => {
    place()
    const resize = new ResizeObserver(place)
    if (box) resize.observe(box)
    // It follows its row while the page moves, and stays inside the window.
    addEventListener('scroll', place, true)
    addEventListener('resize', place)
    addEventListener('keydown', key)
    return () => { resize.disconnect(); removeEventListener('scroll', place, true); removeEventListener('resize', place); removeEventListener('keydown', key) }
  })
</script>

<div class="glance" class:shown bind:this={box} style:left={`${x}px`} style:top={`${y}px`} role="group" onmouseenter={() => onkeep?.()} onfocusin={() => onkeep?.()}>
  {@render children()}
</div>

<style>
  .glance {
    position: fixed;
    z-index: 70;
    width: min(372px, calc(100vw - 16px));
    max-height: calc(100dvh - 16px);
    overflow: auto;
    overscroll-behavior: contain;
    border: 1px solid var(--line-strong);
    border-radius: 14px;
    background: var(--card-raised);
    color: var(--ink);
    box-shadow: 0 22px 48px -26px var(--scrim);
    opacity: 0;
    transform: translateY(5px) scale(0.985);
    transform-origin: top left;
    transition: opacity 0.12s ease-out, transform 0.18s cubic-bezier(0.16, 1, 0.3, 1);
  }
  .glance.shown { opacity: 1; transform: none; }
  @media (prefers-reduced-motion: reduce) { .glance { transition: none; transform: none; } }
</style>

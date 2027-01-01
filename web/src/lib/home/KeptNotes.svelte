<script lang="ts">
  import { tick, untrack } from 'svelte'
  import Sentence from '../Sentence.svelte'
  import { dismissNote, keptNotes } from '../projectNotes.svelte'

  // What a removed or moved project left for the person to do (ProjectRailHost). Unlike the page's notice it stays, over
  // whatever the page says next, until it is dismissed. Manage projects shows the same ones over the page.
  let box = $state<HTMLElement>()
  const mine = $derived(keptNotes())
  // A new one is brought into sight, after the focus has gone back to the project list, which on a phone is far below.
  let newest = untrack(() => mine[0]?.id ?? 0)
  $effect(() => {
    const id = mine[0]?.id ?? 0
    if (id > newest) requestAnimationFrame(() => box?.firstElementChild?.scrollIntoView({ block: 'nearest' }))
    newest = Math.max(newest, id)
  })
  // The next one comes under the pointer, where the second click of a double click would take it too.
  let last = -Infinity
  async function dismiss(event: MouseEvent, note: (typeof mine)[number]) {
    if (event.detail > 1 || event.timeStamp - last < 500) return
    last = event.timeStamp
    dismissNote(note)
    await tick()
    ;(box?.querySelector('button') ?? box)?.focus()
  }
</script>

<div class="kept" bind:this={box} role={mine.length ? 'region' : undefined} aria-label={mine.length ? 'To act on' : undefined} aria-live="polite" tabindex="-1">
  {#each mine as note (note.id)}
    <div class="note"><p><span aria-hidden="true">!</span> <Sentence text={note.text} /></p><button type="button" class="btn quiet" aria-label="Dismiss this message" onclick={(e) => void dismiss(e, note)}>Dismiss</button></div>
  {/each}
</div>

<style>
  .kept:empty { position: absolute; width: 1px; height: 1px; overflow: hidden; }
  .kept:focus:not(:focus-visible) { outline: none; }
  .note { scroll-margin: 16px; display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin: 0 0 12px; padding: 10px 6px 10px 14px; border: 1px solid var(--warn); border-radius: 8px; background: var(--card); }
  p { margin: 0; padding: 6px 0; min-width: 0; color: var(--ink); font-size: 14px; line-height: 1.45; overflow-wrap: anywhere; }
  p > span { color: var(--warn); font-weight: 600; }
  .btn { flex: none; padding: 8px 10px; font-size: 14px; }
  @media (pointer: coarse) { .btn { min-height: 44px; } }
</style>

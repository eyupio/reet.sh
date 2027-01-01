<script lang="ts">
  import { tick } from 'svelte'
  import Sentence from '../Sentence.svelte'
  import { dismissNote, keptNotes } from '../projectNotes.svelte'

  // What a removed or moved project left for the person to do (ProjectRailHost). Unlike the page's notice it stays, over
  // whatever the page says next, until it is dismissed.
  let box = $state<HTMLElement>()
  const mine = $derived(keptNotes())
  async function dismiss(note: (typeof mine)[number]) {
    dismissNote(note)
    await tick()
    ;(box?.querySelector('button') ?? box)?.focus()
  }
</script>

<div class="kept" bind:this={box} role={mine.length ? 'region' : undefined} aria-label={mine.length ? 'To act on' : undefined} aria-live="polite" tabindex="-1">
  {#each mine as note (note.text)}
    <div class="note"><p><span aria-hidden="true">!</span> <Sentence text={note.text} /></p><button type="button" class="btn quiet" aria-label="Dismiss this message" onclick={() => void dismiss(note)}>Dismiss</button></div>
  {/each}
</div>

<style>
  .kept:empty { position: absolute; width: 1px; height: 1px; overflow: hidden; }
  .kept:focus:not(:focus-visible) { outline: none; }
  .note { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin: 0 0 12px; padding: 10px 6px 10px 14px; border: 1px solid var(--warn); border-radius: 8px; background: var(--card); }
  p { margin: 0; padding: 6px 0; min-width: 0; color: var(--ink); font-size: 14px; line-height: 1.45; overflow-wrap: anywhere; }
  p > span { color: var(--warn); font-weight: 600; }
  .btn { flex: none; padding: 8px 10px; font-size: 14px; }
  @media (pointer: coarse) { .btn { min-height: 44px; } }
</style>

<script lang="ts">
  import type { Snippet } from 'svelte'
  import Icon from './Icon.svelte'

  // An open row's detail. From 1200 px it is the panel beside the list; on a narrower screen it sits under its row. Either
  // way it comes right after its row in the page, so Tab and a screen reader reach it from there. The nearest ancestor
  // with the class `split` makes room for it; nothing between the two may be positioned or hide its overflow.
  let { id, title, onclose, children }: { id: string; title: string; onclose: () => void; children: Snippet } = $props()

  let el = $state<HTMLElement>()
  let height = $state(0)
  // A short list beside a tall panel: the container is at least as tall as the panel.
  $effect(() => {
    const split = el?.closest<HTMLElement>('.split')
    if (!split) return
    split.style.setProperty('--split-height', `${height}px`)
    return () => split.style.removeProperty('--split-height')
  })
</script>

<div class="split-detail" {id} role="region" aria-label={`${title}, details`} bind:this={el}>
  <div class="panel" bind:offsetHeight={height}>
    <div class="top">
      <p>{title}</p>
      <button type="button" class="close" aria-label={`Close ${title}`} title="Close (Esc)" onclick={onclose}><Icon name="x" size={18} /></button>
    </div>
    {@render children()}
  </div>
</div>

<style>
  .top { display: none; }
  @media (min-width: 1200px) {
    :global(.split) { --split-panel: clamp(400px, 34%, 520px); position: relative; }
    :global(.split:has(.split-detail)) { padding-right: calc(var(--split-panel) + 16px); min-height: var(--split-height, 0); }
    .split-detail { position: absolute; inset: 0 0 0 auto; width: var(--split-panel); }
    .panel {
      position: sticky; top: 16px; max-height: calc(100dvh - 32px); overflow: auto; overscroll-behavior: contain;
      border: 1px solid var(--line); border-radius: 12px; background: var(--card);
    }
    .top { position: sticky; top: 0; z-index: 2; display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 12px 12px 12px 20px; background: var(--card); }
    .top p { margin: 0; min-width: 0; font: 600 1.25rem/1.25 var(--serif); letter-spacing: -0.01em; overflow-wrap: anywhere; }
    .close { flex: none; display: grid; place-items: center; width: 44px; height: 44px; border: 0; border-radius: 8px; background: transparent; color: var(--muted); cursor: pointer; }
    .close:hover { background: var(--tint); color: var(--ink); }
  }
</style>

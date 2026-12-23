<script lang="ts">
  import TerminalIcon from './TerminalIcon.svelte'
  import type { PaneTool } from './paneTools'

  // Tools of the focused terminal, drawn as icons in a page's row. Each says what it is on hover and to a screen reader,
  // and one that is off says why.
  let { tools }: { tools: PaneTool[] } = $props()
</script>

{#each tools as tool (tool.id)}
  <button type="button" class="tool" disabled={!!tool.off} aria-label={tool.name} aria-pressed={tool.pressed} data-dot={tool.dot ? '' : undefined} title={tool.off ? `${tool.name} · ${tool.off}` : `${tool.name} · ${tool.hint}`} onclick={event => tool.run(event.currentTarget)}>
    {#if tool.icon}<TerminalIcon name={tool.icon} />{/if}
  </button>
{/each}

<style>
  .tool { position: relative; flex: none; display: inline-flex; align-items: center; justify-content: center; width: 30px; height: 30px; padding: 0; border: 1px solid transparent; border-radius: 6px; background: transparent; color: var(--ink-soft); cursor: pointer; }
  .tool:hover:not(:disabled) { background: var(--tint); color: var(--ink); }
  .tool:disabled { opacity: 0.45; cursor: default; }
  .tool[aria-pressed='true'] { color: var(--accent-text); border-color: var(--accent); }
  .tool[data-dot]::after { content: ''; position: absolute; top: 4px; right: 4px; width: 7px; height: 7px; border-radius: 50%; background: var(--accent-text); }
  @media (pointer: coarse) { .tool { width: 44px; height: 44px; } }
</style>

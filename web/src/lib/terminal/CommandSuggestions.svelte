<script lang="ts">
  import type { CommandSuggestion } from './suggest'
  let { suggestions, active, position, onaccept }: { suggestions: CommandSuggestion[]; active: number; position: { left: number; top?: number; bottom?: number; maxWidth: number }; onaccept: (index: number) => void } = $props()
  const label = (source: CommandSuggestion['source']) => source === 'pane' ? 'Typed here' : source === 'saved' ? 'Saved' : source === 'history' ? 'History' : 'Reference'
</script>

<div class="suggestions" role="listbox" tabindex="-1" aria-label="Command suggestions" aria-activedescendant={active >= 0 ? `suggestion-${active}` : undefined} style={`left:${position.left}px;${position.top !== undefined ? `top:${position.top}px` : `bottom:${position.bottom ?? 0}px`};max-width:${position.maxWidth}px`}>
  {#each suggestions as suggestion, index (suggestion.command)}
    <button type="button" role="option" id={`suggestion-${index}`} aria-selected={index === active} class:active={index === active} onpointerdown={event => event.preventDefault()} onclick={() => onaccept(index)}>
      <span class="command">{suggestion.command}</span>
      <span class="source">{label(suggestion.source)}</span>
    </button>
  {/each}
</div>

<style>
  .suggestions { position:fixed; z-index:80; display:grid; gap:1px; padding:4px; overflow:auto; max-height:min(280px,calc(100dvh - 80px)); border:1px solid var(--line); border-radius:8px; background:var(--card); box-shadow:var(--shadow); }
  button { display:flex; align-items:center; justify-content:space-between; gap:12px; min-width:0; min-height:34px; padding:6px 8px; border:0; border-radius:5px; background:transparent; color:var(--ink); font:0.875rem var(--mono); text-align:left; cursor:pointer; }
  button:hover, button.active { background:var(--tint); }
  button.active { box-shadow:inset 2px 0 0 var(--accent); }
  .command { min-width:0; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
  .source { flex:none; color:var(--muted); font:0.875rem var(--sans,inherit); }
  @media(pointer:coarse) { button { min-height:44px; } }
</style>

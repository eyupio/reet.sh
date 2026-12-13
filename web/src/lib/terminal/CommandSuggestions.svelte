<script lang="ts">
  import type { CommandSuggestion } from './suggest'
  export type SuggestionGhost = { text: string; left: number; top: number; cell: number; height: number; color: string }
  let { suggestions, typed, active, position, font, ghost, onaccept }: { suggestions: CommandSuggestion[]; typed: string; active: number; position: { left: number; top?: number; bottom?: number; maxWidth: number }; font: string; ghost: SuggestionGhost | null; onaccept: (index: number) => void } = $props()
  const label = (source: CommandSuggestion['source']) => source === 'pane' ? 'Typed here' : source === 'saved' ? 'Saved' : source === 'history' ? 'History' : 'Reference'
</script>

<!-- The rest of the first (or highlighted) command, drawn in the terminal's own cells after the cursor. One box per
     character, since a renderer rounds its cell width and plain text would drift along a long command. -->
{#if ghost}<span class="ghost" aria-hidden="true" style:font style:left={`${ghost.left}px`} style:top={`${ghost.top}px`} style:color={ghost.color} style:line-height={`${ghost.height}px`} style:grid-auto-columns={`${ghost.cell}px`}>{#each Array.from(ghost.text) as char, index (index)}<span>{char}</span>{/each}</span>{/if}
<div class="suggestions" role="listbox" tabindex="-1" aria-label="Command suggestions" aria-activedescendant={active >= 0 ? `suggestion-${active}` : undefined} style:font style={`left:${position.left}px;${position.top !== undefined ? `top:${position.top}px` : `bottom:${position.bottom ?? 0}px`};max-width:${position.maxWidth}px`}>
  {#each suggestions as suggestion, index (suggestion.command)}
    <button type="button" role="option" id={`suggestion-${index}`} aria-selected={index === active} class:active={index === active} onpointerdown={event => event.preventDefault()} onclick={() => onaccept(index)}>
      <span class="command"><b>{typed}</b>{suggestion.command.slice(typed.length)}</span>
      <span class="source">, {label(suggestion.source)}</span>
    </button>
  {/each}
</div>

<style>
  .ghost { position:fixed; z-index:79; display:grid; grid-auto-flow:column; justify-content:start; white-space:pre; pointer-events:none; user-select:none; }
  .suggestions { position:fixed; z-index:80; display:grid; overflow:auto; max-height:min(300px,calc(100dvh - 80px)); border:1px solid var(--line-strong); border-radius:8px; background:var(--card-raised); box-shadow:var(--shadow); scrollbar-width:thin; scrollbar-color:var(--line-strong) transparent; }
  button { position:relative; display:flex; align-items:center; min-width:0; min-height:34px; padding:0 12px; border:0; border-radius:0; background:transparent; color:var(--muted); font:inherit; text-align:left; cursor:pointer; }
  button + button { border-top:1px solid var(--line-soft); }
  button:hover, button.active { background:var(--tint); color:var(--ink); }
  .command { min-width:0; overflow:hidden; text-overflow:ellipsis; white-space:pre; }
  b { color:var(--ink); font-weight:700; }
  /* Where the command came from is said, not shown: the list stays as narrow as the commands in it. */
  .source { position:absolute; width:1px; height:1px; overflow:hidden; clip-path:inset(50%); white-space:nowrap; }
  @media(pointer:coarse) { button { min-height:44px; } }
  @media(prefers-reduced-motion:no-preference) {
    .suggestions { animation:arrive 140ms cubic-bezier(0.16,1,0.3,1); }
    @keyframes arrive { from { opacity:0; transform:translateY(4px); } }
  }
</style>

<script lang="ts">
  import type { CommandSuggestion } from './suggest'
  export type SuggestionGhost = { text: string; left: number; top: number; cell: number; height: number; color: string }
  type Props = { suggestions: CommandSuggestion[]; typed: string; active: number; onaccept: (index: number) => void; position?: { left: number; top?: number; bottom?: number; maxWidth: number }; font?: string; ghost?: SuggestionGhost | null; edge?: 'top' | 'bottom' }
  // With `edge` the list is a row of chips laid over the top or bottom of the terminal screen (a touch screen), not a box
  // placed by the cursor's coordinates: it cannot land on the line being typed or follow a keyboard that moves the page.
  let { suggestions, typed, active, onaccept, position = { left: 0, maxWidth: 0 }, font = '', ghost = null, edge }: Props = $props()
  const label = (source: CommandSuggestion['source']) => source === 'pane' ? 'Typed here' : source === 'saved' ? 'Saved' : source === 'history' ? 'History' : 'Reference'
</script>

{#if edge}
  <div class="strip" class:bottom={edge === 'bottom'} role="listbox" tabindex="-1" aria-label="Command suggestions" aria-activedescendant={active >= 0 ? `suggestion-${active}` : undefined}>
    {#each suggestions as suggestion, index (suggestion.command)}
      <button type="button" role="option" id={`suggestion-${index}`} aria-selected={index === active} class:active={index === active} onpointerdown={event => event.preventDefault()} onclick={() => onaccept(index)}>
        <span class="command"><b>{typed}</b>{suggestion.command.slice(typed.length)}</span>
        <span class="source">, {label(suggestion.source)}</span>
      </button>
    {/each}
  </div>
{:else}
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
{/if}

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
  .strip { position:absolute; z-index:5; left:0; right:0; top:0; display:flex; gap:6px; padding:6px 8px; overflow-x:auto; overscroll-behavior-x:contain; scrollbar-width:none; background:var(--card-raised); border-bottom:1px solid var(--line-strong); font-size:0.9375rem; }
  .strip.bottom { top:auto; bottom:0; border-bottom:0; border-top:1px solid var(--line-strong); }
  .strip button { flex:none; max-width:80%; border:1px solid var(--line-soft); border-radius:8px; background:var(--card); }
  .strip button + button { border-top:1px solid var(--line-soft); }
  .strip button.active { box-shadow:inset 0 -2px 0 var(--accent); }
  @media(pointer:coarse) { button { min-height:44px; } }
  @media(prefers-reduced-motion:no-preference) {
    .suggestions { animation:arrive 140ms cubic-bezier(0.16,1,0.3,1); }
    @keyframes arrive { from { opacity:0; transform:translateY(4px); } }
  }
</style>

<script lang="ts">
  import { terminalPalettes, type CursorShape } from './themes'
  import { initialFontSize, FONT_MAX, FONT_MIN, PHONE_TOUCH } from './sizing'
  import { look, paletteOn, setLook, type Spacing } from './appearance'
  // Opened from one terminal: a theme can be kept for that terminal's machine. Everything else is for this browser.
  import ShortcutsDialog from './ShortcutsDialog.svelte'
  let { agentId, host }: { agentId: string; host: string } = $props()
  let keys = $state(false)
  const own = $derived(Object.hasOwn($look.machines, agentId)), chosen = $derived(paletteOn($look, agentId))
  const size = $derived($look.font ?? initialFontSize(null, matchMedia(PHONE_TOUCH).matches))
  const cursors: [CursorShape, string][] = [['bar', 'Bar'], ['block', 'Block'], ['underline', 'Underline']]
  const spacings: [Spacing, string][] = [['tight', 'Tight'], ['normal', 'Normal'], ['roomy', 'Roomy']]
  const keep = (id: string) => setLook({ machines: { ...$look.machines, [agentId]: id } })
  const choose = (id: string) => own ? keep(id) : setLook({ palette: id })
  function where(machine: boolean) {
    if (machine) return keep(chosen)
    const { [agentId]: _, ...rest } = $look.machines
    setLook({ machines: rest })
  }
</script>
<section aria-label="Terminal appearance" class="appearance">
  <label class="setting">Use this theme on
    <select value={own ? 'one' : 'all'} onchange={e => where(e.currentTarget.value === 'one')}><option value="all">All machines</option><option value="one">{host} only</option></select>
  </label>
  <div class="block">
    <h3>Colour theme</h3>
    <div class="palettes" role="group" aria-label="Terminal themes">
      {#each terminalPalettes as { id, name, detail, colors } (id)}
        <button class="palette" aria-pressed={chosen === id} aria-label={`Use ${name} theme`} title={detail} onclick={() => choose(id)}>
          <span class="preview" style={`background:${colors.background};color:${colors.foreground}`} aria-hidden="true">
            <span><span style={`color:${colors.green}`}>~/app</span> <span style={`color:${colors.blue}`}>main</span></span>
            <span>$ make <span style={`color:${colors.yellow}`}>run</span> <span class="sample-cursor {$look.cursor}" style={`--c:${colors.cursor}`}></span></span>
          </span>
          <span class="name">{name}<span class="tick" aria-hidden="true">{chosen === id ? '✓' : ''}</span></span>
        </button>
      {/each}
    </div>
    <button class="palette follow" aria-pressed={chosen === 'system'} onclick={() => choose('system')}><span class="name">Follow app appearance<span class="tick" aria-hidden="true">{chosen === 'system' ? '✓' : ''}</span></span></button>
  </div>
  <div class="setting">Text size
    <div class="seg"><button aria-label="Decrease terminal font" disabled={size <= FONT_MIN} onclick={() => setLook({ font: size - 1 })}>A−</button><span class="on" aria-label="Terminal font size" role="status">{size}</span><button aria-label="Increase terminal font" disabled={size >= FONT_MAX} onclick={() => setLook({ font: size + 1 })}>A+</button></div>
  </div>
  <div class="setting">Line spacing
    <div class="seg" role="group" aria-label="Terminal line spacing">{#each spacings as [id, name] (id)}<button class:on={$look.spacing === id} aria-pressed={$look.spacing === id} onclick={() => setLook({ spacing: id })}>{name}</button>{/each}</div>
  </div>
  <div class="setting">Cursor
    <div class="seg" role="group" aria-label="Terminal cursor style">{#each cursors as [id, name] (id)}<button class:on={$look.cursor === id} aria-pressed={$look.cursor === id} onclick={() => setLook({ cursor: id })}>{name}</button>{/each}</div>
  </div>
  <label class="check"><input type="checkbox" aria-label="Copy when I select text" checked={$look.copyOnSelect} onchange={e => setLook({ copyOnSelect: e.currentTarget.checked })}/><span>Copy when I select text<span class="hint">Off unless you choose it.</span></span></label>
  <label class="check"><input type="checkbox" aria-label="Suggest commands as I type" checked={$look.suggest} onchange={e => setLook({ suggest: e.currentTarget.checked })}/><span>Suggest commands as I type<span class="hint">From this shell, your saved commands and history. On unless you turn it off.</span></span></label>
  <div class="setting">Keyboard<button type="button" class="btn" aria-haspopup="dialog" onclick={() => (keys = true)}>Keyboard shortcuts…</button></div>
  <p class="hint footnote">Saved in this browser and shown in every open terminal at once; your shells keep running. Programs choose which text is coloured. In <code>top</code>, press <kbd>z</kbd> to turn its colours on.</p>
</section>
{#if keys}<ShortcutsDialog onclose={() => (keys = false)} />{/if}
<style>
  .appearance { display: grid; font-size: 0.875rem; }
  h3 { margin: 0; font-size: 0.875rem; }
  .hint { display: block; margin: 0; color: var(--muted); line-height: 1.5; }
  .block { display: grid; gap: 10px; padding: 4px 0 16px; }
  .setting { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px 16px; min-height: 56px; }
  .block + .setting, .setting + .setting, .check, .check + .setting { border-top: 1px solid var(--line); }
  select { max-width: 62%; }
  .palettes { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .palette { display: grid; padding: 0; border: 1px solid var(--line); border-radius: 8px; overflow: hidden; background: var(--card); color: var(--ink); font: inherit; text-align: left; cursor: pointer; }
  .palette:hover { border-color: var(--line-strong); }
  .palette[aria-pressed='true'] { border-color: var(--accent-text); box-shadow: 0 0 0 1px var(--accent-text); }
  .palette:focus-visible, .seg button:focus-visible { outline: 2px solid var(--accent-text); outline-offset: 2px; }
  .preview { display: grid; gap: 4px; padding: 10px; font: 0.875rem/1.3 var(--mono); white-space: nowrap; overflow: hidden; }
  .sample-cursor { display: inline-block; width: 8px; height: 15px; vertical-align: -3px; }
  .sample-cursor.block { background: var(--c); }
  .sample-cursor.bar { border-left: 2px solid var(--c); }
  .sample-cursor.underline { border-bottom: 2px solid var(--c); }
  .name { display: flex; justify-content: space-between; gap: 8px; padding: 8px 10px; }
  .tick { color: var(--accent-text); }
  .seg { display: flex; align-items: stretch; border: 1px solid var(--line); border-radius: 8px; overflow: hidden; }
  .seg button, .seg .on { min-height: 34px; min-width: 44px; padding: 0 12px; border: 0; background: none; color: var(--muted); font: inherit; cursor: pointer; }
  .seg button:hover:not(:disabled) { color: var(--ink); }
  .seg .on { display: grid; place-items: center; background: var(--line-soft); color: var(--ink); font-weight: 600; }
  .seg button:focus-visible { outline-offset: -2px; border-radius: 7px; }
  .seg button:disabled { opacity: 0.45; cursor: default; }
  .check { display: flex; align-items: flex-start; gap: 10px; padding: 12px 0; line-height: 1.5; cursor: pointer; }
  .check input { margin: 3px 0 0; }
  .footnote { border-top: 1px solid var(--line); padding-top: 14px; }
  @media (pointer: coarse) { .seg button, .seg .on, .palette.follow { min-height: 44px; } .palette.follow { align-items: center; } }
</style>

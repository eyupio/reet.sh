<script lang="ts">
  import { tick } from 'svelte'
  import WorkspaceDialog from './WorkspaceDialog.svelte'
  import { altGr, defaults, isMac, keyLabels, pressed, refusal, resetShortcuts, sameChord, setShortcut, SHORTCUTS, shortcuts, type ShortcutId } from './shortcuts'
  // Every key of a desk and a terminal, with a new one taken by pressing it. The page's own keys stand aside while a
  // dialog is open, and a press being taken goes no further than here.
  let { onclose }: { onclose: () => void } = $props()
  const own = defaults(isMac)
  const alt = isMac ? 'Option' : 'Alt', main = isMac ? 'Cmd' : 'Ctrl'
  const FIXED: Record<string, { keys: string; label: string }[]> = {
    Desks: [{ keys: `${alt}+Shift+arrows`, label: 'Move between panes' }, { keys: `${alt}+Shift+1 to 9`, label: 'Tab by number' }],
    Terminal: [
      { keys: `${main}+V`, label: 'Paste' },
      { keys: 'Ctrl+C', label: isMac ? 'Interrupt' : 'Interrupt, or copy when text is selected' },
      { keys: 'Shift+PageUp', label: 'Open earlier output' },
      { keys: 'Enter, Shift+Enter', label: 'Next and previous match, in Search' },
      { keys: 'Escape', label: 'Close Search or earlier output' },
      { keys: 'Shift+F10', label: 'Terminal actions menu' },
    ],
  }
  const groups = ['Desks and sessions', 'Desks', 'Terminal'].map(name => ({ name, own: SHORTCUTS.filter(s => s.where === name), fixed: FIXED[name] ?? [] }))
  let taking = $state<ShortcutId | null>(null), why = $state(''), said = $state(''), list = $state<HTMLElement>()
  const changed = (id: ShortcutId) => !sameChord($shortcuts[id], own[id])
  async function stop(id: ShortcutId) {
    taking = null; why = ''
    await tick()
    list?.querySelector<HTMLElement>(`[data-change="${id}"]`)?.focus()
  }
  function take(event: KeyboardEvent) {
    const id = taking
    if (!id) return
    const bare = !event.ctrlKey && !event.altKey && !event.metaKey
    // Tab still leaves the row, as anywhere.
    if (bare && event.key === 'Tab') { taking = null; why = ''; return }
    event.preventDefault(); event.stopPropagation()
    if (bare && event.key === 'Escape') { void stop(id); return }
    const chord = pressed(event)
    if (event.repeat) return
    if (altGr(event)) why = 'AltGr types a character. Hold Ctrl or Alt instead.'
    if (!chord) return
    why = refusal(chord, id, $shortcuts, isMac)
    if (why) return
    setShortcut(id, chord)
    said = `${SHORTCUTS.find(s => s.id === id)!.label} is now ${$keyLabels[id]}.`
    void stop(id)
  }
  function reset(id: ShortcutId) {
    // Its own key may have been given to something else since.
    const held = refusal(own[id], id, $shortcuts, isMac)
    if (held) { taking = null; said = `${held} Change that one first.`; return }
    setShortcut(id, null); said = ''; void stop(id)
  }
</script>
<svelte:window onkeydowncapture={take} />
<WorkspaceDialog title="Keyboard shortcuts" {onclose}>
  <p class="lede">They work while you type in a terminal. Change one by pressing the keys you want. Saved in this browser.</p>
  <div class="groups" bind:this={list}>
    {#each groups as group (group.name)}
      <section aria-label={group.name}>
        <h3>{group.name}</h3>
        <ul>
          {#each group.own as { id, label } (id)}
            <li class:taking={taking === id}>
              <span class="label" id={`key-${id}`}>{label}</span>
              {#if taking === id}
                <span class="press" role="status">Press the new keys…</span>
                <button type="button" class="btn" onclick={() => void stop(id)}>Cancel</button>
                {#if why}<p class="why" role="alert">{why}</p>{/if}
              {:else}
                <kbd>{$keyLabels[id]}</kbd>
                <span class="acts">
                  {#if changed(id)}<button type="button" class="btn quiet" aria-label={`Reset ${label}`} onclick={() => reset(id)}>Reset</button>{/if}
                  <button type="button" class="btn quiet" data-change={id} aria-label={`Change ${label}`} onclick={() => { taking = id; why = ''; said = '' }}>Change</button>
                </span>
              {/if}
            </li>
          {/each}
          {#each group.fixed as { keys, label } (keys)}<li><span class="label">{label}</span><kbd>{keys}</kbd><span class="acts fixed">Fixed</span></li>{/each}
        </ul>
      </section>
    {/each}
  </div>
  <p class="lede">Type in all panes sends what you type, paste or send from Compose to every live pane on the tab. Run, Commands, Prompts, Attach and Interrupt stay with the focused pane.</p>
  <div class="foot"><span role="status">{said}</span>{#if SHORTCUTS.some(s => changed(s.id))}<button type="button" class="btn" onclick={() => { resetShortcuts(); taking = null; said = 'Every key is back as it came.' }}>Reset all</button>{/if}</div>
</WorkspaceDialog>
<style>
  .lede { margin: 0; color: var(--muted); font-size: 0.875rem; line-height: 1.5; }
  .groups { display: grid; gap: 20px; font-size: 0.875rem; }
  h3 { margin: 0 0 4px; font-size: 0.875rem; }
  ul { margin: 0; padding: 0; list-style: none; }
  li { display: grid; grid-template-columns: minmax(0, 1fr) auto 132px; align-items: center; gap: 4px 12px; min-height: 40px; border-top: 1px solid var(--line-soft); }
  li.taking { grid-template-columns: minmax(0, 1fr) auto auto; padding: 4px 8px; margin: 0 -8px; border-radius: 8px; background: var(--line-soft); }
  .press { color: var(--accent-text); }
  .why { grid-column: 1 / -1; margin: 0 0 4px; color: var(--bad); }
  kbd { font: 0.875rem var(--mono); }
  .acts { display: flex; justify-content: flex-end; gap: 4px; }
  .acts .btn { min-height: 32px; padding: 0 8px; }
  .fixed { padding-right: 8px; color: var(--muted); }
  .foot { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 40px; font-size: 0.875rem; }
  @media (max-width: 560px) {
    li, li.taking { grid-template-columns: minmax(0, 1fr) auto; gap: 2px 12px; padding: 8px 0; }
    li.taking { padding: 8px; }
    li :is(.acts, .btn:not(.quiet)) { grid-area: 1 / 2 / 3; }
    kbd { color: var(--muted); }
  }
  @media (pointer: coarse) { .acts .btn, li .btn { min-height: 44px; min-width: 44px; } }
</style>

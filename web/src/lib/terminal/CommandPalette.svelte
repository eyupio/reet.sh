<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { shell } from '../dialogShell'
  import { paletteHost } from '../shell/paletteHost.svelte'
  import { keyLabels, shortcutFor, shortcuts } from './shortcuts'
  import { jumpRows, type JumpItem } from '../shell/tabs'
  import { savedCommands, type TerminalCommand } from './api'
  import TerminalIcon from './TerminalIcon.svelte'
  import { goItems, paletteMatches, type PaletteItem } from './palette'

  // Type to find anything a desk or a session can do, your saved commands and everywhere Jump goes; Enter does it. It
  // closes first, so focus is back where it was before anything runs. What cannot be done now is listed with its reason.
  let { actions, oninsert, insertOff = '', own, onclose }: {
    /** What the page can do, in the order to offer it. */
    actions: PaletteItem[]
    /** Puts a saved command on the terminal's line, without running it. */
    oninsert: (command: string) => void
    /** Why no command can be put there now. */
    insertOff?: string
    /** Opens a place on this page and says whether it did; any other goes to its address. */
    own?: (row: JumpItem) => boolean
    onclose: () => void
  } = $props()

  const id = $props.id()
  let dialog = $state<HTMLDialogElement>(), query = $state(''), picked = $state('')
  let commands = $state<TerminalCommand[]>([]), places = $state<JumpItem[]>([]), reading = $state(true), unread = $state(false)
  const items = $derived<PaletteItem[]>([
    ...actions,
    ...commands.map(c => ({ id: `command ${c.id}`, group: 'Saved commands' as const, label: c.name, detail: c.command, icon: 'commands' as const, off: insertOff, run: () => oninsert(c.command) })),
    ...goItems(jumpRows(places, paletteHost.live), href => location.assign(href), own),
  ])
  const found = $derived(paletteMatches(items, query))
  // Kept by its name, not its place: what is read after it opens never changes what Enter does.
  const key = (item: PaletteItem) => `${item.group} ${item.id}`
  const chosen = $derived(found.find(item => key(item) === picked) ?? found[0])
  // One heading for each run of a group. With nothing typed what is used most comes first, so a group can come back.
  const groups = $derived.by(() => {
    const runs: { name: string; items: PaletteItem[] }[] = [], seen = new Set<string>()
    let last = ''
    for (const item of found) {
      if (item.group !== last) runs.push({ name: seen.has(item.group) ? `More ${item.group.toLowerCase()}` : item.group, items: [] })
      seen.add(last = item.group)
      runs.at(-1)!.items.push(item)
    }
    return runs
  })
  const optionId = (item: PaletteItem) => `${id}-${items.indexOf(item)}`

  // Enter while nothing matches yet and the lists are still being read: what was typed is opened once they are.
  let entered = false
  onMount(() => {
    const life = new AbortController()
    dialog?.showModal()
    void Promise.allSettled([savedCommands(life.signal), paletteHost.jump()]).then(([saved, jump]) => {
      if (life.signal.aborted) return
      if (chosen) picked = key(chosen)
      if (saved.status === 'fulfilled') commands = saved.value
      if (jump.status === 'fulfilled') places = jump.value
      unread = saved.status === 'rejected' || jump.status === 'rejected'
      reading = false
      if (entered) pick(chosen)
    })
    return () => life.abort()
  })
  // The page is told at once: the browser's own close event comes a moment later, and a key pressed in between would go to
  // the shell.
  let over = false
  function close() {
    if (over) return
    over = true
    dialog?.close(); onclose()
  }
  function pick(item: PaletteItem | undefined) {
    if (!item || item.off) return
    close()
    void tick().then(item.run)
  }
  function move(to: number) {
    if (!found.length) return
    picked = key(found[(to + found.length) % found.length])
    void tick().then(() => { if (chosen) document.getElementById(optionId(chosen))?.scrollIntoView({ block: 'nearest' }) })
  }
  function onkeydown(event: KeyboardEvent) {
    if (event.isComposing) return
    if (shortcutFor(event, $shortcuts) === 'palette') close()
    else if (event.key === 'ArrowDown') move(found.indexOf(chosen) + 1)
    else if (event.key === 'ArrowUp') move(found.indexOf(chosen) - 1)
    else if (event.key === 'Enter' && event.target instanceof HTMLInputElement) { if (chosen || !reading) pick(chosen); else entered = true }
    else return
    event.preventDefault()
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<dialog bind:this={dialog} aria-label="Commands" use:shell {onkeydown} onclose={close} oncancel={event => { event.preventDefault(); close() }} onclick={event => { if (event.target === dialog) close() }}>
  <div class="box" data-shell-card>
    <div class="find" data-shell-head>
      <TerminalIcon name="search" />
      <input type="text" role="combobox" aria-label="Find a command, machine, desk, session, project or skill" placeholder="Jump or run anything" autocomplete="off" autocapitalize="off" spellcheck="false"
        aria-expanded={found.length > 0} aria-controls={`${id}-list`} aria-autocomplete="list" aria-activedescendant={chosen ? optionId(chosen) : undefined}
        bind:value={query} oninput={() => { picked = ''; entered = false }} />
      <button type="button" class="shut" aria-label="Close" data-shell-close onclick={close}>✕</button>
    </div>
    <div class="list" id={`${id}-list`} role="listbox" aria-label="Commands" data-shell-body>
      {#each groups as group (group.name)}
        <div role="group" aria-labelledby={`${id}-${group.name}`}>
          <div class="group" id={`${id}-${group.name}`}>{group.name}</div>
          {#each group.items as item (item.group + item.id)}
            <!-- The keyboard stays in the field, which moves the choice; a pointer picks one directly. -->
            <!-- svelte-ignore a11y_click_events_have_key_events -->
            <div role="option" id={optionId(item)} tabindex="-1" aria-selected={item === chosen} aria-disabled={item.off ? true : undefined}
              onpointerdown={event => event.preventDefault()} onpointermove={() => { picked = key(item) }} onclick={() => pick(item)}>
              <span class="icon">{#if item.icon}<TerminalIcon name={item.icon} />{/if}</span>
              <span class="label">{item.label}</span>
              <span class="detail" class:code={item.group === 'Saved commands' && !item.off}>{item.off || item.detail || ''}</span>
              {#if item.key}<kbd>{item.key}</kbd>{/if}
            </div>
          {/each}
        </div>
      {/each}
    </div>
    {#if !found.length}<p class="none" role="status">{reading ? 'Looking…' : unread ? 'Nothing matches. Some of your saved commands or sessions could not be read.' : 'Nothing matches.'}</p>{/if}
    <div class="keys" aria-hidden="true"><span><kbd>↑</kbd> <kbd>↓</kbd> choose</span><span><kbd>Enter</kbd> run</span><span><kbd>Esc</kbd> close</span><span class="own">{$keyLabels.palette}</span></div>
  </div>
</dialog>

<style>
  dialog { width: min(660px, calc(100vw - 32px)); max-width: none; margin: min(12vh, 108px) auto auto; padding: 0; border: 0; overflow: visible; background: none; color: var(--ink); }
  dialog::backdrop { background: var(--scrim); }
  .box { display: flex; flex-direction: column; max-height: min(560px, 76vh); overflow: hidden; border: 1px solid var(--line-strong); border-radius: 12px; background: var(--card-raised); box-shadow: 0 12px 30px var(--scrim); }
  .find { flex: none; display: flex; align-items: center; gap: 12px; height: 52px; padding: 0 18px; border-bottom: 1px solid var(--line); color: var(--ink-soft); }
  .find input { flex: 1; min-width: 0; min-height: 0; height: 100%; padding: 0; border: 0; border-radius: 0; outline: none; background: none; box-shadow: none; color: var(--ink); font: 16px var(--sans); }
  .shut { display: none; flex: none; width: 44px; height: 44px; margin-right: -12px; padding: 0; border: 0; border-radius: 8px; background: none; color: var(--ink-soft); font: 16px var(--sans); cursor: pointer; }
  .list { flex: 1; min-height: 0; overflow-y: auto; padding: 6px 8px 8px; }
  .group { padding: 10px 10px 4px; color: var(--ink-soft); font: 600 14px/1.3 var(--sans); }
  [role='option'] { display: flex; align-items: center; gap: 12px; min-height: 36px; padding: 0 10px; border-radius: 8px; font: 14px/1.3 var(--sans); cursor: pointer; }
  [role='option'][aria-selected='true'] { background: var(--line-soft); }
  [role='option'][aria-disabled] { color: var(--muted); cursor: default; }
  .icon { flex: none; display: grid; place-items: center; width: 18px; color: var(--ink-soft); }
  .label { flex: 0 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .detail { flex: 1 1 0; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); }
  .detail.code { font-family: var(--mono); }
  kbd { flex: none; font: 14px var(--mono); color: var(--ink-soft); }
  .none { margin: 0; padding: 0 20px 16px; color: var(--muted); font-size: 14px; }
  .keys { flex: none; display: flex; gap: 18px; padding: 10px 18px; border-top: 1px solid var(--line); color: var(--muted); font-size: 14px; }
  .keys .own { margin-left: auto; }
  @media (pointer: coarse) {
    .shut { display: grid; place-items: center; }
    [role='option'] { min-height: 44px; }
    .keys { display: none; }
  }
  /* On a phone it is the whole screen, above the keyboard when that is up. */
  @media (max-width: 559.98px) { .box { height: 100%; max-height: none; border: 0; border-radius: 0; box-shadow: none; } }
  /* On a phone a line has room for the name and its reason, one over the other. */
  @media (max-width: 700px) {
    [role='option'] { flex-wrap: wrap; row-gap: 0; padding-block: 6px; }
    [role='option'] kbd { display: none; }
    .label { flex: 1 1 calc(100% - 40px); }
    .detail { flex: 1 1 100%; padding-left: 30px; }
    .detail:empty { display: none; }
  }
</style>

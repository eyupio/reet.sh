<script lang="ts">
  import { tick } from 'svelte'
  import type { ListSkill } from '../api'
  import { copyPrompt, hostedPrompt, installCommand } from '../install'
  import MoreMenu, { type MenuItem } from '../MoreMenu.svelte'
  import { fmt } from '../shelf'

  // One skill of a list: what it is for, what the list says about it, how many use it and whether the person has it. What
  // can be done with it is in its ⋯ menu.
  let { skill, owned, taken, canWrite, canEdit, busy, place, selecting, chosen, shift = 0, held = false, note = $bindable(), onchoose, ongrab, onadd, oncopy, onremove, onsave, oncancel }: {
    skill: ListSkill
    /** Whether it is in the person's library; undefined until that has been read. */
    owned?: boolean
    /** Whether their library has it or another of its name, so it can't be added. */
    taken: boolean
    canWrite: boolean
    canEdit: boolean
    busy: boolean
    /** Where it is, while the list can be rearranged; `locked` while another change is on its way. */
    place?: { at: number; last: number; locked: boolean; move: (to: number) => void }
    selecting: boolean
    chosen: boolean
    /** How far a drag has moved it, in pixels, and whether it is the one being dragged. */
    shift?: number
    held?: boolean
    /** The note being typed; undefined while it is not being edited. */
    note?: string
    onchoose: (on: boolean) => void
    ongrab: (event: PointerEvent) => void
    onadd: () => void
    oncopy: (text: string, what: 'install command' | 'prompt') => void
    onremove: () => void
    onsave: () => void
    oncancel: () => void
  } = $props()

  const command = $derived(owned ? null : installCommand(skill))
  const prompt = $derived(hostedPrompt(skill) ?? (owned ? copyPrompt(skill) : null))
  // Who added a skill and how many use it say something only when the list has more than one person.
  const shared = $derived(skill.memberCount > 1)
  // Long enough to run past two lines at any width.
  const long = $derived((skill.description?.length ?? 0) > 240)
  let unfolded = $state(false)

  const items = $derived.by(() => {
    const use: MenuItem[] = [], move: MenuItem[] = [], edit: MenuItem[] = []
    if (canWrite && owned === false && !taken) use.push({ label: 'Add to my library', disabled: busy, run: onadd })
    if (command) use.push({ label: 'Copy install command', run: () => oncopy(command, 'install command') })
    if (prompt) use.push({ label: 'Copy prompt', run: () => oncopy(prompt, 'prompt') })
    if (place) {
      const { at, last, locked, move: go } = place
      move.push(
        { label: 'Move up', disabled: locked || at === 0, run: () => go(at - 1) },
        { label: 'Move down', disabled: locked || at === last, run: () => go(at + 1) },
        { label: 'Move to top', disabled: locked || at === 0, run: () => go(0) },
      )
    }
    if (canEdit) edit.push({ label: skill.note ? 'Edit note' : 'Add note', disabled: busy, run: () => void write() }, { label: 'Remove', danger: true, disabled: busy, run: onremove })
    return [use, move, edit].filter((group) => group.length).flatMap((group, i): MenuItem[] => (i ? ['line', ...group] : group))
  })

  let field = $state<HTMLTextAreaElement>()
  async function write() {
    note ??= skill.note ?? ''
    await tick()
    field?.focus()
  }
  // Escape leaves a note only when there is nothing typed to lose.
  function noteKeys(event: KeyboardEvent) {
    if (event.key !== 'Escape' || note !== (skill.note ?? '')) return
    event.preventDefault()
    oncancel()
  }
</script>

<li class:selecting class:chosen class:held data-skill={skill.id} style:transform={shift ? `translateY(${shift}px)` : undefined}>
  {#if place}
    <!-- For a mouse or a finger. A keyboard and a screen reader have the same moves in ⋯. -->
    <span class="grip" aria-hidden="true" title="Drag to move" onpointerdown={ongrab}>
      <svg viewBox="0 0 24 24" fill="currentColor"><circle cx="9" cy="6" r="1.6"></circle><circle cx="15" cy="6" r="1.6"></circle><circle cx="9" cy="12" r="1.6"></circle><circle cx="15" cy="12" r="1.6"></circle><circle cx="9" cy="18" r="1.6"></circle><circle cx="15" cy="18" r="1.6"></circle></svg>
    </span>
  {:else if canEdit}<span class="grip still"></span>{/if}
  <label class="pick"><input type="checkbox" checked={chosen} aria-label={`Select ${skill.name}`} onchange={(event) => onchoose(event.currentTarget.checked)} /></label>
  <div class="body">
    <div class="who">
      <div class="title">
        <h2>
          {#if skill.url.startsWith('https://www.skills.sh/')}<a href={skill.url} target="_blank" rel="noopener noreferrer">{skill.name}<span class="vh"> (opens skills.sh)</span></a>
          {:else}{skill.name}{/if}
        </h2>
        <p class="from"><code>{skill.source}</code>{#if skill.installs > 0}<span>{fmt(skill.installs)} installs</span>{/if}{#if shared && skill.addedByName}<span class="by">Added by {skill.addedByName}</span>{/if}</p>
      </div>
      {#if skill.description}
        <p class="desc" class:folded={long && !unfolded}>{skill.description}</p>
        {#if long}<button type="button" class="fold" aria-expanded={unfolded} onclick={() => (unfolded = !unfolded)}>{unfolded ? 'Show less' : 'Show more'}<span class="vh"> about {skill.name}</span></button>{/if}
      {/if}
      {#if note !== undefined}
        <form class="write" onsubmit={(event) => { event.preventDefault(); onsave() }}>
          <textarea rows="2" maxlength="500" aria-label={`List note for ${skill.name}`} placeholder="Why it belongs here…" bind:this={field} bind:value={note} onkeydown={noteKeys}></textarea>
          <div><button type="submit" class="btn primary" disabled={busy}>Save note</button><button type="button" class="btn quiet" onclick={oncancel}>Cancel</button></div>
        </form>
      {:else if skill.note}<p class="note">{skill.note}</p>{/if}
    </div>
    <div class="facts">
      {#if shared}<span class="use" title={`${skill.useCount} of ${skill.memberCount} list members marked this in use`}>{skill.useCount} of {skill.memberCount} use this</span>{/if}
      <span class="mine">
        {#if taken}<span class="have">✓ {owned ? 'In' : 'Same name in'} your library</span>
        {:else if canWrite && owned === false}<button type="button" class="btn" aria-label={`Add to my library: ${skill.name}`} onclick={onadd}>Add to my library</button>{/if}
      </span>
    </div>
  </div>
  {#if items.length}<MoreMenu label={`More for ${skill.name}`} {items} />{:else}<span class="nothing"></span>{/if}
</li>

<style>
  li { display: flex; align-items: center; min-width: 0; padding: 12px 12px 12px 8px; background: var(--card); }
  li:hover { background: var(--line-soft); }
  /* The row's own hover is what ⋯ has elsewhere, so it goes one step further here. */
  li:hover :global(.more:hover) { background: var(--line); }
  li.chosen { background: var(--tint); }
  li.held { position: relative; z-index: 2; border-radius: 8px; background: var(--card-raised); box-shadow: 0 12px 28px -14px var(--scrim), 0 0 0 1px var(--line-strong); }
  .grip { flex: none; display: grid; place-items: center; align-self: stretch; width: 28px; color: var(--faint); cursor: grab; touch-action: none; user-select: none; -webkit-touch-callout: none; }
  .grip svg { width: 18px; height: 18px; }
  .grip:hover { color: var(--ink); }
  .grip.still { cursor: auto; }
  .held .grip { cursor: grabbing; }
  .pick { flex: none; display: grid; place-items: center; align-self: stretch; width: 32px; cursor: pointer; }
  .pick input { width: 18px; height: 18px; margin: 0; cursor: pointer; }
  .body { flex: 1; min-width: 0; margin-left: 8px; }
  .title { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 10px; }
  h2 { margin: 0; min-width: 0; font: 600 1.0625rem/1.4 var(--serif); letter-spacing: -0.01em; overflow-wrap: anywhere; }
  h2 a { color: inherit; text-decoration: none; }
  h2 a:hover { text-decoration: underline; text-underline-offset: 3px; }
  p { margin: 0; font-size: 0.875rem; overflow-wrap: anywhere; }
  .from, .desc, .facts { color: var(--muted); font-variant-numeric: tabular-nums; }
  .from { min-width: 0; }
  .from > * + *::before { content: ' · '; }
  .desc { max-width: 90ch; }
  .desc.folded { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; }
  .fold { min-height: 28px; padding: 0; border: 0; background: none; color: var(--accent-text); font-size: 0.875rem; cursor: pointer; }
  .fold:hover { text-decoration: underline; text-underline-offset: 3px; }
  .note { max-width: 90ch; margin-top: 6px; padding-left: 10px; border-left: 2px solid var(--accent); color: var(--ink-soft); white-space: pre-wrap; }
  .write { display: grid; gap: 8px; max-width: 90ch; margin: 8px 0; }
  .write textarea { width: 100%; }
  .write div { display: flex; flex-wrap: wrap; gap: 8px; }
  .facts { font-size: 0.875rem; }
  .have { color: var(--good); }
  .nothing { flex: none; width: 36px; }
  @media (prefers-reduced-motion: no-preference) { :global(.dragging) li:not(.held) { transition: transform 150ms var(--ease-out); } }
  /* Set widths, so the columns hold still while a search changes the rows. */
  @media (min-width: 1101px) {
    .body { display: flex; align-items: center; gap: 16px; }
    .who { flex: 1; min-width: 0; }
    .facts { flex: none; display: flex; align-items: center; }
    .use { width: 136px; }
    .mine { width: 156px; }
    .mine .btn { min-height: 34px; padding: 4px 10px; font-size: 0.875rem; }
  }
  /* The columns fold into one line of facts, and adding one skill is in ⋯ alone. */
  @media (max-width: 1100px) {
    .mine .btn { display: none; }
    .use + .mine .have::before { content: ' · '; color: var(--muted); }
  }
  /* A phone has room for the handle or the checkbox: Select swaps one for the other. */
  @media (max-width: 650px) {
    .title { display: block; }
    .by { display: none; }
    li { padding: 10px 4px 10px 0; }
    .grip { width: 44px; }
    .grip.still, .pick, .selecting .grip { display: none; }
    .selecting .pick { display: grid; width: 44px; }
    .body { margin-left: 0; }
    .grip.still ~ .body, li:not(:has(.grip)):not(.selecting) .body { margin-left: 16px; }
    .selecting .body { margin-left: 0; }
  }
  @media (pointer: coarse) { .grip, .pick { width: 44px; min-height: 44px; } .fold, .mine .btn { min-height: 44px; } .nothing { width: 44px; } }
</style>

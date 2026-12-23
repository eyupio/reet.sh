<script lang="ts">
  import { onDestroy, tick } from 'svelte'
  import { addListSkill, removeListSkill, setListOrder, updateListSkill, type ListDetail, type ListSkill, type Skill } from '../api'
  import { skills as counted } from '../addStatus'
  import BulkBar from '../BulkBar.svelte'
  import CollectionPanel from '../CollectionPanel.svelte'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import { installCommand } from '../install'
  import { SKILL_SORTS, heldBy, movedIds, shownSkills, stillChosen, type SkillSort } from '../lists'
  import { readKept, readView, showInAddress, viewKeeper } from '../listView'
  import { focusAfterRemoval } from '../skills/skillsPage'
  import ListSkillRow from './ListSkillRow.svelte'

  // The skills of one list: finding them, choosing several, adding to them and putting them in order. The page around
  // this holds the list itself, and sends what is asked of it one change at a time.
  let { detail, userId, canWrite, library, libraryFailed, busy, clearance = $bindable(0), apply, say, change, inBatches, copy, addToLibrary, readLibrary }: {
    detail: ListDetail
    userId: number
    canWrite: boolean
    /** The person's library; null until it has been read. */
    library: Skill[] | null
    libraryFailed: boolean
    busy: boolean
    /** How much of the foot of the page the bar covers, in pixels. */
    clearance?: number
    apply: (detail: ListDetail) => void
    /** Clears the message, as something new is asked for. */
    say: () => void
    /** Sends one change, after any on its way, and says what it answers; false when it was refused, which has been said.
     *  `confirmed` when a dialog asked first, which cleared the message as it opened. */
    change: (work: () => Promise<string | void>, undo?: { name: string; run: () => void }, confirmed?: boolean) => Promise<boolean>
    inBatches: (ids: string[], send: (ids: string[]) => Promise<void>, unfinished: () => string, size?: number) => Promise<void>
    copy: (text: string, title: string, said: string) => Promise<void>
    addToLibrary: (ids: string[]) => Promise<boolean>
    readLibrary: () => void
  } = $props()

  // The order a person likes is in the address and kept for their account. The search and the filter start fresh.
  const FIRST = { sort: 'list' }
  // svelte-ignore state_referenced_locally
  const KEY = `reet.list.${userId}`
  let view = $state.raw(readView(FIRST, { sort: SKILL_SORTS.map((item) => item.id) }, location.search, readKept(KEY)))
  const keep = viewKeeper(KEY, FIRST)
  $effect(() => {
    keep(view)
    showInAddress(FIRST, { sort })
  })

  let query = $state('')
  let onlyNew = $state(false)
  let searchField = $state<HTMLInputElement>()
  let listEl = $state<HTMLElement>()

  // Nothing is claimed about a library that could not be read just now. `has` is the skill itself, which reet holds a copy
  // of. `taken` also counts one whose name the library has from somewhere else, which can't be added beside it.
  const owned = $derived(library && !libraryFailed ? new Set(library.map((s) => s.id)) : null)
  const has = (skill: ListSkill) => !!owned?.has(skill.id)
  const taken = $derived(library && !libraryFailed ? heldBy(library) : () => false)
  // Who uses a skill says something only on a list with more than one person.
  const sorts = $derived(SKILL_SORTS.filter((item) => item.id !== 'used' || detail.skills.some((s) => s.memberCount > 1)))
  const sort = $derived(sorts.find((item) => item.id === view.sort)?.id ?? 'list')

  // The ids in the order a move has just given them, until the server has answered.
  let order = $state.raw<string[] | null>(null)
  const skills = $derived(order ? order.flatMap((id) => detail.skills.find((s) => s.id === id) ?? []) : detail.skills)
  // The search narrows what the filters count, so a filter never promises a skill that pressing it hides.
  const searched = $derived(shownSkills(skills, { query, only: 'all', sort }, taken))
  const fresh = $derived(searched.filter((s) => !taken(s)))
  const shown = $derived(onlyNew && owned ? fresh : searched)
  const countText = $derived(shown.length === skills.length ? counted(skills.length) : `${shown.length} of ${counted(skills.length)}`)
  const commandsOf = (list: ListSkill[]) => list.filter((s) => !has(s)).map(installCommand).filter((x) => x !== null)

  function showAll() {
    query = ''
    onlyNew = false
    searchField?.focus()
  }

  const row = (id: string) => listEl?.querySelector<HTMLElement>(`[data-skill="${CSS.escape(id)}"]`)
  /** Puts the focus on a skill's ⋯; when `lost`, only if whatever had it has gone. */
  async function focusRow(id: string | null, lost = false) {
    await tick()
    if (lost && document.activeElement !== document.body) return
    ;((id && row(id)?.querySelector<HTMLElement>('.more')) || addButton)?.focus()
  }

  // Choosing several.
  let selecting = $state(false)
  let chosen = $state.raw<string[]>([])
  let bar = $state<BulkBar>()
  let barHeight = $state(0)
  let selectButton = $state<HTMLButtonElement>()
  let removing = $state.raw<string[] | null>(null)
  const choosing = $derived(selecting || chosen.length > 0)
  const chosenCommands = $derived(commandsOf(shown.filter((s) => chosen.includes(s.id))))
  $effect(() => { clearance = choosing ? barHeight + 24 : 0 })
  // What a search or a filter hides, or a change takes off the list, is let go: the bar acts on what it counts.
  $effect(() => {
    const still = stillChosen(chosen, shown)
    if (still.length < chosen.length) chosen = still
  })

  function choose(id: string, on: boolean) {
    chosen = on ? [...chosen, id] : chosen.filter((other) => other !== id)
  }
  async function chooseAll() {
    chosen = shown.map((s) => s.id)
    await tick()
    bar?.first()?.focus()
  }
  async function endChoosing() {
    const [id] = chosen
    selecting = false
    chosen = []
    await tick()
    // A phone has Select; elsewhere the checkboxes stay.
    const back = selectButton?.offsetParent ? selectButton : id ? row(id)?.querySelector<HTMLElement>('.pick input') : null
    back?.focus({ preventScroll: true })
  }
  async function addChosen() {
    if (await addToLibrary(chosen)) await endChoosing()
  }
  async function addOne(id: string) {
    if (await addToLibrary([id])) await focusRow(id, true)
  }

  async function remove(ids: string[], undoable = false) {
    removing = null
    const before = detail.skills.map((s) => s.id), rows = shown.map((s) => s.id)
    const gone = detail.skills.filter((s) => ids.includes(s.id))
    let done = 0
    const removed = await change(async () => {
      // Fifty at a time: the ids travel in the address, and a proxy may refuse one over 8 KB.
      await inBatches(ids, async (part) => {
        apply(await removeListSkill(detail.id, ...part))
        done += part.length
      }, () => `Removed ${done} of ${counted(ids.length)}. The rest were not removed`, 50)
      return `Removed ${gone.length === 1 ? gone[0].name : counted(gone.length)} from the list.`
    }, undoable ? { name: gone[0].name, run: () => void putBack(gone[0], before) } : undefined, !undoable)
    if (!removed) return
    if (!undoable) selecting = false
    await focusRow(focusAfterRemoval(rows, ids), true)
  }

  async function putBack(skill: ListSkill, before: string[]) {
    let last = false
    const back = await change(async () => {
      apply(await addListSkill(detail.id, { id: skill.id, note: skill.note ?? '' }))
      // It comes back last. Its old place is asked for too, and left at that when the list has changed since.
      if (before.at(-1) !== skill.id) await setListOrder(detail.id, before).then(apply, () => { last = true })
      return `Put ${skill.name} back.${last ? ' It is now last on the list.' : ''}`
    })
    if (back) await focusRow(skill.id, true)
  }

  // Moving. The row moves at once; a second move builds on the first, and goes once the first has been answered.
  let moved = $state('') // what the last move did, for a screen reader: said once it is true
  let said = ''
  const movable = $derived(detail.canEdit && sort === 'list' && !query.trim() && !(onlyNew && owned) && skills.length > 1)
  const locked = $derived(busy && !order)

  async function move(id: string, to: number) {
    const now = skills.map((s) => s.id), next = movedIds(now, id, to)
    if (next === now || locked) return
    const waiting = !!order
    order = next
    moved = ''
    said = `${detail.skills.find((s) => s.id === id)?.name} moved to ${to + 1} of ${next.length}.`
    void focusRow(id)
    if (waiting) return
    let sent: string[] | null = null
    const done = await change(async () => {
      while (order && sent !== order) {
        sent = order
        apply(await setListOrder(detail.id, sent))
      }
    })
    // A refusal puts the row back, and the page says why.
    order = null
    if (done) moved = said
    else await focusRow(id, true)
  }

  // Dragging a row by its handle, with a mouse, a pen or a finger. The rows only shift until it is let go.
  let drag = $state.raw<{ at: number; to: number; by: number; height: number } | null>(null)
  let letGo: (() => void) | undefined
  onDestroy(() => letGo?.())

  function grab(event: PointerEvent, at: number) {
    if (event.button !== 0 || letGo || locked) return
    event.preventDefault()
    const handle = event.currentTarget as HTMLElement
    const rows = [...listEl!.children].map((el) => ({ top: (el as HTMLElement).offsetTop, height: (el as HTMLElement).offsetHeight }))
    const own = rows[at], last = rows[rows.length - 1], id = shown[at].id
    const from = event.clientY
    const start = from + scrollY
    // A phone's tab bar covers the foot of the screen.
    const foot = innerHeight - (document.querySelector<HTMLElement>('.bottom-tabs')?.offsetHeight ?? 0)
    let y = from, begun = false, frame = 0
    const ended = new AbortController()

    const follow = () => {
      const by = Math.min(Math.max(y + scrollY - start, rows[0].top - own.top), last.top + last.height - own.top - own.height)
      const top = own.top + by
      // A row is passed once the dragged one covers its middle.
      const to = rows.filter((other, i) => i !== at && other.top + other.height / 2 < (i < at ? top : top + own.height)).length
      drag = { at, to, by, height: own.height }
    }
    // Near the top or the foot of the screen the page follows, faster the nearer it is.
    const scroll = () => {
      const past = Math.min(y - 72, 0) || Math.max(y - foot + 72, 0)
      if (begun && past) {
        scrollBy({ top: past / 5, behavior: 'instant' })
        follow()
      }
      frame = requestAnimationFrame(scroll)
    }
    const end = (drop: boolean) => {
      const to = drag?.to ?? at
      ended.abort()
      cancelAnimationFrame(frame)
      drag = null
      letGo = undefined
      if (drop) void move(id, to)
    }
    letGo = () => end(false)

    const listening = { signal: ended.signal }
    handle.setPointerCapture(event.pointerId)
    handle.addEventListener('pointermove', (e) => {
      y = e.clientY
      begun ||= Math.abs(y - from) > 8
      if (begun) follow()
    }, listening)
    handle.addEventListener('pointerup', () => end(true), listening)
    handle.addEventListener('lostpointercapture', () => end(false), listening)
    window.addEventListener('scroll', () => { if (begun) follow() }, listening)
    window.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape') return
      e.preventDefault()
      end(false)
    }, listening)
    frame = requestAnimationFrame(scroll)
  }
  function shiftOf(i: number): number {
    if (!drag) return 0
    if (i === drag.at) return drag.by
    if (i > drag.at && i <= drag.to) return -drag.height
    if (i < drag.at && i >= drag.to) return drag.height
    return 0
  }

  // Notes being written, by skill, so what is typed outlives a search and other changes to the list.
  let notes = $state<Record<string, string | undefined>>({})
  async function saveNote(id: string) {
    const note = notes[id] ?? ''
    const saved = await change(async () => {
      apply(await updateListSkill(detail.id, id, note))
      return 'Sorted. Note saved.'
    })
    // Typed on since, or cancelled: it is left as it is.
    if (saved && notes[id] === note) await closeNote(id)
  }
  async function closeNote(id: string) {
    delete notes[id]
    await focusRow(id, true)
  }

  // Adding a skill, in place. It stays open, ready for the next one.
  let adding = $state(false)
  let addButton = $state<HTMLButtonElement>()
  let addForm = $state<HTMLFormElement>()
  let fromLibrary = $state('')
  let address = $state('')
  let why = $state('')
  // One with no source is only on a machine, or written here and not published: a list can't point at it.
  const available = $derived((library ?? []).filter((s) => s.source && s.sourceType !== 'local' && !detail.skills.some((x) => x.id === s.id)))

  async function openAdd() {
    adding = true
    await tick()
    addForm?.querySelector<HTMLElement>('select, input')?.focus()
  }
  async function closeAdd() {
    adding = false
    fromLibrary = address = why = ''
    await tick()
    addButton?.focus()
  }
  async function add(event: SubmitEvent) {
    event.preventDefault()
    const input = address.trim(), id = fromLibrary, note = why
    if (!input && !id) return
    const added = await change(async () => {
      apply(await addListSkill(detail.id, input ? { input, note } : { id, note }))
      return input ? 'Added from the reference.' : 'Added to the list.'
    })
    if (!added) return
    // What has been typed since is for the next skill.
    if (address.trim() === input) address = ''
    if (fromLibrary === id) fromLibrary = ''
    if (why === note) why = ''
    if (address || fromLibrary || why) return
    await tick()
    addForm?.querySelector<HTMLElement>(input ? '#list-input' : 'select, input')?.focus()
  }
</script>

{#snippet addSkill()}
  <button type="button" class="btn" aria-expanded={adding} bind:this={addButton} onclick={() => void (adding ? closeAdd() : openAdd())}>Add a skill</button>
{/snippet}

{#snippet toolbar()}
  <div class="list-toolbar">
    <div class="search">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"></circle><path d="M20 20l-3.5-3.5"></path></svg>
      <input type="search" aria-label="Search this list" placeholder="Search this list" bind:this={searchField} bind:value={query} />
    </div>
    <div class="scopes" role="group" aria-label="Show skills">
      <button type="button" class="scope" aria-pressed={!onlyNew || !owned} onclick={() => (onlyNew = false)}>All <small>{searched.length}</small></button>
      <button type="button" class="scope" aria-pressed={onlyNew && !!owned} disabled={!owned} onclick={() => (onlyNew = true)}>Not in my library{#if owned}{' '}<small>{fresh.length}</small>{/if}</button>
    </div>
    <button type="button" class="btn select" aria-pressed={choosing} bind:this={selectButton} onclick={() => { if (choosing) void endChoosing(); else selecting = true }}>Select</button>
    <div class="view">
      <select aria-label="Sort by" value={sort} onchange={(event) => (view = { sort: event.currentTarget.value as SkillSort })}>
        {#each sorts as item (item.id)}<option value={item.id}>{item.label}</option>{/each}
      </select>
      {#if detail.canEdit}{@render addSkill()}{/if}
    </div>
  </div>
{/snippet}

<div style:padding-bottom={clearance ? `${clearance}px` : undefined}>
  <CollectionPanel label="Skills on this list" count={countText} compact toolbar={detail.skills.length ? toolbar : undefined}>
    {#if libraryFailed}
      <div class="strip">
        <p>Your library could not be read, so this list can't say which skills you have.</p>
        <button type="button" class="btn" onclick={readLibrary}>Try again</button>
      </div>
    {/if}
    {#if adding && detail.canEdit}
      <form class="strip add" bind:this={addForm} onsubmit={add}>
        {#if available.length}
          <select class="from" aria-label="Skill from your library" bind:value={fromLibrary} onchange={() => (address = '')}>
            <option value="">From your library…</option>
            {#each available as skill (skill.id)}<option value={skill.id}>{skill.name}</option>{/each}
          </select>
          <span class="or">or</span>
        {/if}
        <input id="list-input" class="address" aria-label="Skill install command, skills.sh URL or owner/repo/skill" placeholder="Paste an install command, skills.sh URL or owner/repo/skill" autocomplete="off" bind:value={address} oninput={() => (fromLibrary = '')} />
        <input class="why" aria-label="Why it belongs on this list" placeholder="Add a note for the team (optional)" maxlength="500" bind:value={why} />
        <button type="submit" class="btn primary" disabled={busy || (!address.trim() && !fromLibrary)}>Add to list</button>
        <button type="button" class="btn quiet" onclick={closeAdd}>Close</button>
      </form>
    {/if}
    {#if detail.skills.length === 0}
      {#if !detail.canEdit}<div class="strip"><p>This list is empty.</p></div>
      {:else if !adding}<div class="strip"><p>Nowt here yet. Add the first skill.</p>{@render addSkill()}</div>{/if}
    {:else if shown.length === 0}
      <div class="strip">
        <p>No skills match.</p>
        <button type="button" class="btn" onclick={showAll}>Show all skills</button>
      </div>
    {:else}
      <ol class="entries" class:dragging={!!drag} bind:this={listEl}>
        {#each shown as skill, at (skill.id)}
          <ListSkillRow
            {skill} owned={owned ? has(skill) : undefined} taken={taken(skill)} {canWrite} canEdit={detail.canEdit} {busy}
            place={movable ? { at, last: shown.length - 1, locked, move: (to) => void move(skill.id, to) } : undefined}
            selecting={choosing} chosen={chosen.includes(skill.id)} shift={shiftOf(at)} held={drag?.at === at} bind:note={notes[skill.id]}
            onchoose={(on) => choose(skill.id, on)} ongrab={(event) => grab(event, at)} onadd={() => void addOne(skill.id)}
            oncopy={(text, what) => void copy(text, `${what === 'prompt' ? 'Prompt' : 'Install command'} for ${skill.name}`, `Copied the ${what} for ${skill.name}.`)}
            onremove={() => void remove([skill.id], true)} onsave={() => void saveNote(skill.id)} oncancel={() => void closeNote(skill.id)}
          />
        {/each}
      </ol>
    {/if}
  </CollectionPanel>
</div>
<p class="vh" role="status">{moved}</p>

{#if choosing}
  <BulkBar count={chosen.length} label="Selected skills" bind:this={bar} bind:height={barHeight}>
    <div class="does">
      {#if canWrite}<button type="button" class="btn primary" disabled={!chosen.length} onclick={() => void addChosen()}>Add to my library</button>{/if}
      <button type="button" class="btn" disabled={!chosenCommands.length} onclick={() => void copy(chosenCommands.join('\n'), 'Install commands', `Copied ${chosenCommands.length} install ${chosenCommands.length === 1 ? 'command' : 'commands'}.`)}>Copy install commands</button>
      {#if detail.canEdit}<button type="button" class="btn danger" disabled={!chosen.length} onclick={() => { say(); removing = chosen }}>Remove</button>{/if}
      {#if chosen.length < shown.length}<button type="button" class="btn" onclick={() => void chooseAll()}>Select all {shown.length}</button>{/if}
      <button type="button" class="btn quiet" onclick={() => void endChoosing()}>Done</button>
    </div>
  </BulkBar>
{/if}

{#if removing}
  <ConfirmDialog title={`Remove ${counted(removing.length)} from this list?`} body="They come off this list only. Nobody's library changes." confirmLabel="Remove" danger
    onconfirm={() => void remove(removing ?? [])} oncancel={() => (removing = null)} />
{/if}

<style>
  .list-toolbar { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; }
  .search { position: relative; flex: 1 1 240px; }
  .search input { width: 100%; padding-left: 36px; }
  .search svg { position: absolute; left: 12px; top: 50%; width: 16px; height: 16px; transform: translateY(-50%); color: var(--muted); pointer-events: none; }
  .scopes { display: flex; align-items: center; flex-wrap: wrap; gap: 4px; }
  .scope { min-height: 36px; padding: 4px 10px; border: 0; border-radius: 8px; background: transparent; color: var(--muted); font: inherit; font-size: 0.875rem; cursor: pointer; }
  .scope:hover:not(:disabled) { color: var(--ink); }
  .scope:disabled { cursor: default; opacity: 0.6; }
  .scope[aria-pressed='true'] { background: var(--tint); color: var(--ink); font-weight: 600; }
  .scope small { margin-left: 1px; font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .view { display: flex; gap: 12px; min-width: 0; }
  .list-toolbar .btn { font-size: 0.875rem; white-space: nowrap; }
  .select { display: none; }
  .does { display: contents; }
  @media (pointer: fine) { .view select { font-size: 0.875rem; } } /* a phone zooms into a field under 16 px */

  .strip { display: flex; align-items: center; flex-wrap: wrap; gap: 12px 16px; padding: 16px; }
  .strip:not(:last-child) { border-bottom: 1px solid var(--line-soft); }
  .strip p { margin: 0; overflow-wrap: anywhere; }
  .add { gap: 8px; }
  .add input, .add select { min-width: 0; }
  .add .from { flex: 0 1 220px; }
  .add .address, .add .why { flex: 1 1 260px; }
  .or { color: var(--muted); font-size: 0.875rem; }

  .entries { list-style: none; margin: 0; padding: 0; }
  .entries > :global(li + li) { border-top: 1px solid var(--line-soft); }
  .entries > :global(li:last-child) { border-radius: 0 0 11px 11px; }
  .dragging { user-select: none; }

  @media (max-width: 650px) {
    .search, .view { flex-basis: 100%; }
    .view select { flex: 1; min-width: 0; }
    .select { display: inline-flex; margin-left: auto; }
    .select[aria-pressed='true'] { background: var(--tint); }
    .scope { padding-inline: 8px; }
    .add .from { flex-basis: 100%; }
  }
  /* A tablet gets the bar on one line. On a phone the count has a line to itself, so no button's words wrap. */
  @media (max-width: 820px) { .does .btn { padding-inline: 10px; font-size: 0.875rem; white-space: nowrap; } }
  @media (max-width: 560px) { .does { display: flex; flex-wrap: wrap; gap: 8px; flex: 1 1 100%; } }
  @media (pointer: coarse) { .scope { min-height: 44px; } }
</style>

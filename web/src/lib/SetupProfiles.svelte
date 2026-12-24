<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { listSetupProfiles, type SetupProfileSummary } from './api'
  import {
    activeFleetSetupBatch, compareSavedFleetSetup, deleteSavedFleetSetup, fleetSetupBatches, offerSavedFleetSetup, renameSavedFleetSetup,
    savedFleetSetups, terminalControllerStatus, terminalMachines, type FleetSetupBatch, type SavedFleetSetup,
  } from './terminal/api'
  import { deleteSavedQuestion, firstSetupTab, offeredSavedSetup, savedSetupReviewRequest, setupErrorMessage, setupItemName, sizeLabel } from './fleetSetup'
  import { readView, showInAddress } from './listView'
  import CollectionPanel from './CollectionPanel.svelte'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import FeedbackToast from './FeedbackToast.svelte'
  import FleetSetup from './FleetSetup.svelte'
  import type { MenuItem } from './MoreMenu.svelte'
  import PageHeader from './PageHeader.svelte'
  import Skeleton from './Skeleton.svelte'
  import CommandLineSetups from './setups/CommandLineSetups.svelte'
  import RecentCopies from './setups/RecentCopies.svelte'
  import SaveSetup from './setups/SaveSetup.svelte'
  import SavedSetups from './setups/SavedSetups.svelte'
  import { andList } from './sync/syncPage'
  import WorkspaceDialog from './terminal/WorkspaceDialog.svelte'

  let {
    canWrite = true,
    accounts = false,
    timeZone = '',
    dateFormat = 'locale',
    onerror,
  }: { canWrite?: boolean; accounts?: boolean; timeZone?: string; dateFormat?: string; onerror?: (e: unknown) => void } = $props()

  type Tab = 'saved' | 'copies' | 'command-line'
  const TABS: { id: Tab; label: string }[] = [
    { id: 'saved', label: 'Saved setups' },
    { id: 'copies', label: 'Recent copies' },
    { id: 'command-line', label: 'From the command line' },
  ]

  // Saved setups and copies live on the fleet routes, which answer accounts only, refuse a viewer and are refused while
  // remote terminals are unavailable. Without them the page is the command line's setups alone, with no tabs.
  const allowed = $derived(accounts && canWrite)
  // What the terminal status said; a status that can't be read counts as on, and the reads then say what failed.
  let status = $state.raw<{ available: boolean; reason: string }>()

  /** What a tab lists. Each is read, and fails, by itself. A failed read keeps what was showing, and one that a later read
   *  has overtaken is let go. */
  class Read<T> {
    list = $state.raw<T[]>([])
    known = $state(false)
    trying = $state(false)
    error = $state('')
    ask: () => Promise<T[]>
    sorry: (e: unknown) => string
    turn = 0
    constructor(ask: () => Promise<T[]>, sorry: (e: unknown) => string) {
      this.ask = ask
      this.sorry = sorry
    }
    async load() {
      const turn = ++this.turn
      this.trying = true
      try {
        const list = await this.ask()
        if (turn === this.turn) await keepFocus(() => { this.list = list; this.known = true; this.error = '' })
      } catch (e) {
        if (turn === this.turn) this.error = this.sorry(e)
      } finally {
        if (turn === this.turn) this.trying = false
      }
    }
  }
  const saved = new Read<SavedFleetSetup>(savedFleetSetups, (e) => setupErrorMessage(e, "Couldn't read your saved setups."))
  const copies = new Read<FleetSetupBatch>(fleetSetupBatches, (e) => setupErrorMessage(e, "Couldn't read your recent copies."))
  const records = new Read<SetupProfileSummary>(async () => (await listSetupProfiles()).profiles ?? [], (e) => {
    onerror?.(e)
    return `Couldn't read the setups from the command line. ${e instanceof Error ? e.message : String(e)}`
  })
  const reads = { saved, copies, 'command-line': records }

  // Whether remote terminals are on: unknown until the status says, or a fleet read has answered. Until then nothing that
  // needs them is drawn.
  const terminals = $derived(status?.available ?? (saved.known || copies.known ? true : undefined))
  const fleet = $derived(allowed && terminals === true)
  const unknown = $derived(allowed && terminals === undefined)
  const off = $derived(allowed && terminals === false)
  const needs: Record<string, string> = { https_required: 'need an HTTPS public URL on this server', accounts_required: 'need accounts sign-in on this server' }

  const asked = readView({ tab: '', profile: '' }, { tab: TABS.map((item) => item.id) }, location.search)
  let chosen = $state((asked.tab || 'saved') as Tab)
  let picked = !!asked.tab
  // The command line's setup the address names, shown in place of their table.
  let record = $state(asked.profile)
  const tab = $derived<Tab>(fleet ? chosen : 'command-line')
  const read = $derived(reads[tab])
  // The first reads are in: which tab to open on, and whether an empty page can offer a copy or needs a machine first.
  let settled = $state(false)
  let machines = $state<number>()
  let now = $state(Date.now())

  const uid = $props.id()
  let panel = $state<HTMLElement>()
  const openTab = () => panel?.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]')

  /** Makes a change that can remove the focused control or turn it off. The focus then goes to the first button of the same
   *  setup that can be pressed, or to the open tab, unless the person has moved to something else. */
  async function keepFocus(change: () => void) {
    const held = document.activeElement
    const row = held?.closest('[data-saved]')
    change()
    await tick()
    const off = document.activeElement === held && held?.matches(':disabled')
    if (held === document.body || (document.activeElement !== document.body && !off)) return
    const to = row?.isConnected ? row.querySelector<HTMLElement>('button:not(:disabled)') : openTab()
    to?.focus({ preventScroll: true })
  }

  function pick(to: Tab) {
    picked = true
    chosen = to
    record = ''
    heard = ''
    showInAddress({ tab: '', profile: '' }, { tab: to, profile: '' })
  }

  function tabKeys(event: KeyboardEvent) {
    const at = TABS.findIndex((item) => item.id === tab)
    const to = event.key === 'ArrowRight' ? at + 1 : event.key === 'ArrowLeft' ? at - 1 : event.key === 'Home' ? 0 : event.key === 'End' ? TABS.length - 1 : null
    if (to === null) return
    event.preventDefault()
    pick(TABS[(to + TABS.length) % TABS.length].id)
    void tick().then(() => openTab()?.focus())
  }

  // What came of a press. A failure stays until it is dismissed, tried again or followed by another press; what else comes
  // back while it is there is added to it, not put over it.
  let notice = $state('')
  let failed = $state.raw<{ text: string; retry?: () => void } | null>(null)
  // Saves that failed after their dialog closed, by setup name (one name whatever its case). Saving that name ends it.
  let unsaved = $state.raw<Record<string, string>>({})
  // Its buttons can hold the focus when it goes.
  function unsay() {
    void keepFocus(() => { failed = null; notice = ''; unsaved = {} })
  }
  function say(text: string) {
    if (failed || Object.keys(unsaved).length) failed = { ...failed, text: failed ? `${failed.text} ${text}` : text }
    else notice = text
  }
  function fail(text: string, retry?: () => void) {
    failed = failed ? { text: `${failed.text} ${text}`, retry: failed.retry ?? retry } : { text, retry }
    notice = ''
  }

  // The copy dialog: the saved setup it starts from, or none to start from a machine; the machines it reviews and ticks, or
  // none for every machine; or the recent copy it opens on.
  let copying = $state.raw<{ saved?: string; to?: string[]; batch?: string } | null>(null)
  let copyRunning = $state(false)
  // What a press said before may be untrue once something is saved or copied from the dialog.
  function openCopy(what: NonNullable<typeof copying>) {
    unsay()
    copying = what
  }
  // The saved setup being compared with every machine now, and what a screen reader is told of it.
  let comparing = $state('')
  let heard = $state('')

  const named = (id: string) => saved.list.find((item) => item.id === id)

  // The setup new machines are offered, and those that have not had it.
  const offered = $derived(offeredSavedSetup(saved.list))
  const added = $derived(offered?.newMachines ?? [])
  const addedNames = $derived(added.length > 3 ? `${added.length} machines` : andList(added.map((machine) => machine.host)))

  // A copy made from a saved setup changes how machines stand against it, so that setup is owed a comparison: when the
  // dialog closes, after a later look at the copy when it was still running then, or once another comparison is done. A
  // setup just saved is owed one too. Not under an open dialog, as what the machines say may be about to change.
  const owed = new Set<string>()
  function compareOwed() {
    if (copyRunning || copying || saveOpen) return
    const next = [...owed].find((id) => named(id))
    if (next) void compare(next, false)
  }

  // Asking each machine for its plan writes nothing; the controller remembers how each stood. One that nobody pressed for
  // leaves what the page says of the last press.
  async function compare(id: string, pressed = true) {
    const item = named(id)
    if (comparing || !item) return
    if (pressed) unsay()
    if (!copyRunning) owed.delete(id)
    // The other setups' Compare is off until this one is done.
    void keepFocus(() => (comparing = id))
    heard = `Comparing ${item.name}…`
    try {
      await compareSavedFleetSetup(id)
      await saved.load()
      heard = saved.error ? '' : `Compared ${item.name}.`
    } catch (e) {
      heard = ''
      await saved.load()
      fail(`${item.name} was not compared. ${setupErrorMessage(e, '')}`, named(id) && (() => void compare(id)))
    } finally {
      comparing = ''
      compareOwed()
    }
  }

  async function readRunning() {
    try {
      const batch = await activeFleetSetupBatch()
      await keepFocus(() => (copyRunning = !!batch))
    } catch { /* what the page says of it stays */ }
  }

  async function closedCopy(from: string) {
    copying = null
    await tick()
    if (document.activeElement === document.body) openTab()?.focus({ preventScroll: true })
    void copies.load()
    await Promise.all([readRunning(), saved.load()])
    if (from) owed.add(from)
    compareOwed()
  }

  // Saving a setup, and what the open dialog has saved.
  let saveOpen = $state(false)
  let justSaved = ''

  function openSave() {
    unsay()
    opener = document.activeElement as HTMLElement
    justSaved = ''
    saveOpen = true
  }

  // Also for a save that finishes after the dialog has closed: it is listed and compared, and nothing else moves.
  // `open` is false for a dialog that has closed, so it moves nothing for one opened since.
  function onsaved(answer: SavedFleetSetup, open: boolean) {
    owed.add(answer.id)
    wasSaved(answer.name)
    if (open) justSaved = answer.name
    changed((list) => (list.some((item) => item.id === answer.id) ? list.map((item) => (item.id === answer.id ? answer : item)) : [answer, ...list]))
    compareOwed()
  }

  async function closeSave() {
    saveOpen = false
    if (!justSaved) {
      await closeDialog()
      return compareOwed()
    }
    pick('saved')
    await tick()
    panel?.querySelector<HTMLElement>(`[data-saved="${CSS.escape(justSaved)}"] button`)?.focus()
    compareOwed()
  }

  function copySaved(savedId: string) {
    saveOpen = false
    pick('saved')
    copying = { saved: savedId }
  }

  // A save whose dialog has closed. The list is read again, as the server may have kept it all the same.
  function onfailed(name: string, sentence: string) {
    unsaved = { ...unsaved, [name.toLowerCase()]: sentence }
    notice = ''
    void saved.load()
  }

  function wasSaved(name: string) {
    const { [name.toLowerCase()]: _, ...rest } = unsaved
    void keepFocus(() => (unsaved = rest))
  }

  // The button that opened Rename or What's inside, which has the focus back when it closes.
  let opener: HTMLElement | null = null
  let inside = $state.raw<SavedFleetSetup | null>(null)
  let renaming = $state.raw<SavedFleetSetup | null>(null)
  let newName = $state('')
  let renameBusy = $state(false)
  let renameError = $state('')
  let deleting = $state.raw<SavedFleetSetup | null>(null)

  function menu(item: SavedFleetSetup): MenuItem[] {
    return [
      { label: "See what's inside", run: () => { opener = document.activeElement as HTMLElement; inside = item } },
      { label: 'Rename', run: () => { unsay(); opener = document.activeElement as HTMLElement; newName = item.name; renameError = ''; renaming = item } },
      item.forNewMachines
        ? { label: 'Stop offering to new machines', run: () => void offer(item, false) }
        : { label: 'Offer to new machines', note: offered && `Instead of ${offered.name}`, run: () => void offer(item, true) },
      'line',
      { label: 'Delete setup', danger: true, run: () => { unsay(); deleting = item } },
    ]
  }

  async function closeDialog() {
    inside = renaming = null
    await tick()
    ;(opener?.isConnected ? opener : openTab())?.focus({ preventScroll: true })
  }

  /** Shows the answer to a change at once, then reads the list again: a read that was on its way holds the old one. */
  function changed(change: (list: SavedFleetSetup[]) => SavedFleetSetup[]) {
    void keepFocus(() => (saved.list = change(saved.list))).then(() => saved.load())
  }

  async function rename(event: SubmitEvent) {
    event.preventDefault()
    const item = renaming, name = newName.trim()
    if (!item || !name || renameBusy) return
    if (name === item.name) return closeDialog()
    renameBusy = true
    renameError = ''
    try {
      const answer = await renameSavedFleetSetup(item.id, name)
      changed((list) => list.map((other) => (other.id === item.id ? answer : other)))
      say(`Renamed ${item.name} to ${answer.name}.`)
      renameBusy = false
      await closeDialog()
    } catch (e) {
      renameError = setupErrorMessage(e, "That saved setup couldn't be renamed.")
      void saved.load()
    } finally {
      renameBusy = false
    }
  }

  async function offer(item: SavedFleetSetup, on: boolean) {
    const before = offeredSavedSetup(saved.list)
    unsay()
    try {
      const answer = await offerSavedFleetSetup(item.id, on)
      // One setup is offered at a time.
      changed((list) => list.map((other) => (other.id === item.id ? answer : on ? { ...other, forNewMachines: false } : other)))
      say(on ? `${item.name} is offered to new machines.${before && before.id !== item.id ? ` ${before.name} no longer is.` : ''}` : `${item.name} is no longer offered to new machines.`)
    } catch (e) {
      fail(setupErrorMessage(e, "Couldn't change whether that setup is offered to new machines."), () => void offer(item, on))
      void saved.load()
    }
  }

  async function remove() {
    const item = deleting
    deleting = null
    if (!item) return
    try {
      await deleteSavedFleetSetup(item.id)
      changed((list) => list.filter((other) => other.id !== item.id))
      say(`Deleted the saved setup ${item.name}.`)
    } catch (e) {
      fail(setupErrorMessage(e, "That saved setup couldn't be deleted."))
      void saved.load()
    }
  }

  // A link that reviews a saved setup, kept until it is known that there is something to review it with.
  let review = $state.raw<ReturnType<typeof savedSetupReviewRequest>>()
  $effect(() => {
    if (review && fleet) {
      copying = review
      review = undefined
    }
  })

  async function first() {
    // All at once: the reads do not wait for the status.
    void terminalControllerStatus(AbortSignal.timeout(10_000)).then((said) => (status = said), () => (status = { available: true, reason: '' }))
    void copies.load()
    // A copy that is still waiting, running or stopped is offered again here, as Fleet software does for its batch.
    void readRunning()
    await Promise.all([saved.load(), records.load(), terminalMachines().then((list) => { machines = list.length }, () => {})])
    if (!picked && saved.known) chosen = firstSetupTab(allowed, saved.list.length, records.list.length)
    settled = true
  }

  onMount(() => {
    const timer = setInterval(() => (now = Date.now()), 30_000)
    if (!allowed) void records.load().then(() => (settled = true))
    else {
      // /setups?saved=<id>&to=<agentId> (the Add a machine dialog's link) opens the review of that saved setup with that machine ticked.
      review = savedSetupReviewRequest(location.search)
      if (review) history.replaceState(history.state, '', location.pathname + location.hash)
      void first()
    }
    return () => clearInterval(timer)
  })
</script>

<PageHeader title="Setups" lede="Your agents' settings, kept from one machine and ready for another.">
  <!-- While it is unknown they hold their place unseen, so that nothing below moves when they arrive. -->
  {#snippet actions()}{#if fleet || unknown}<button class="btn" class:unseen={unknown} type="button" onclick={() => openCopy({})}>Copy to other machines</button> <button class="btn primary" class:unseen={unknown} type="button" onclick={openSave}>Save a setup</button>{/if}{/snippet}
</PageHeader>
{#if canWrite && !accounts}<p class="muted">Copying a setup to other machines needs an account.</p>{/if}
{#if off}<p class="muted">Saved setups and recent copies need remote terminals, which {needs[status?.reason ?? ''] ?? 'are off on this server'}.</p>{/if}
{#if copyRunning && fleet}<p class="notice"><span role="status">A setup copy is in progress.</span> <button class="btn" type="button" onclick={() => openCopy({})}>Open it</button></p>{/if}
{#if offered && added.length}<p class="notice"><span role="status">{addedNames} {added.length === 1 ? 'is new and has' : 'are new and have'} not had {offered.name} yet.</span> <button class="btn" type="button" onclick={() => openCopy({ saved: offered.id, to: added.map((machine) => machine.agentId) })}>Review<span class="vh"> {offered.name} on {addedNames}</span></button></p>{/if}
{#if copying}<FleetSetup {timeZone} {dateFormat} saved={copying?.saved} to={copying?.to} open={copying?.batch} onclose={closedCopy} onsaved={wasSaved} />{/if}
{#if saveOpen}<SaveSetup onclose={closeSave} {onsaved} {onfailed} oncopy={copySaved} />{/if}

{#snippet tabs()}
  <div class="tabs" role="tablist" aria-label="Setups" tabindex="-1" onkeydown={tabKeys}>
    {#each TABS as item (item.id)}
      <button type="button" role="tab" id={`${uid}-tab-${item.id}`} aria-selected={tab === item.id} aria-controls={`${uid}-panel`} tabindex={tab === item.id ? 0 : -1}
        onclick={() => pick(item.id)}>{item.label}{#if reads[item.id].known}{' '}<small>{reads[item.id].list.length}</small>{/if}</button>
    {/each}
  </div>
{/snippet}

{#snippet empty(sentence: string, saves = false)}
  <div class="empty">
    <p>{sentence}</p>
    {#if machines === 0}<a class="btn" href="/machines#add-machine">Connect a machine</a>
    {:else if saves}<button class="btn" type="button" onclick={openSave}>Save a setup</button>
    {:else}<button class="btn" type="button" onclick={() => openCopy({})}>Copy to other machines</button>{/if}
  </div>
{/snippet}

{#snippet body()}
  {#if unknown}
    <div class="reading"><Skeleton label="Loading setups…" shape="rows" count={3} /></div>
  {:else if record && tab === 'command-line'}
    <CommandLineSetups records={records.list} open={record} {canWrite} {now} {timeZone} {dateFormat} {onerror} onchanged={() => void records.load()} />
  {:else}
    {#if read.error}
      <p class="failed" role="alert"><span>{read.error}</span> <button class="btn" type="button" aria-busy={read.trying} onclick={() => { if (!read.trying) void read.load() }}>Try again</button></p>
    {/if}
    {#if read.known ? !read.list.length && !settled : !read.error}
      <div class="reading"><Skeleton label="Loading setups…" shape="rows" count={3} /></div>
    {:else if !read.known}
      <!-- The line above says so. "Nothing yet" would not be true. -->
    {:else if tab === 'command-line'}
      <CommandLineSetups records={records.list} {canWrite} {now} {timeZone} {dateFormat} />
    {:else if tab === 'copies'}
      {#if copies.list.length}<RecentCopies copies={copies.list} {timeZone} {dateFormat} onopen={(batch) => openCopy({ batch: batch.id })} />
      {:else}{@render empty('Each copy to other machines is listed here, to follow or undo.')}{/if}
    {:else if saved.list.length}
      <SavedSetups saved={saved.list} {comparing} {now} {timeZone} {dateFormat} {menu} oncompare={(item) => void compare(item.id)}
        oncopy={(item, agentId) => openCopy({ saved: item.id, to: agentId ? [agentId] : undefined })} />
    {:else}{@render empty("Save one machine's setup under a name, and it is kept here, with which of your machines match it.", true)}{/if}
  {/if}
{/snippet}

<div bind:this={panel}>
  <CollectionPanel label="Setups" count={heard} compact toolbar={fleet ? tabs : undefined}>
    {#if fleet}<div id={`${uid}-panel`} role="tabpanel" aria-labelledby={`${uid}-tab-${tab}`}>{@render body()}</div>{:else}{@render body()}{/if}
  </CollectionPanel>
</div>

<FeedbackToast message={[failed?.text, ...Object.values(unsaved)].filter(Boolean).join(' ')} tone="bad" duration={0} actionLabel={failed?.retry && 'Try again'} onaction={() => failed?.retry?.()} ondismiss={unsay} />
<FeedbackToast message={notice} ondismiss={() => void keepFocus(() => (notice = ''))} />

{#if inside}
  <WorkspaceDialog title={`What's inside ${inside.name}`} onclose={closeDialog}>
    <ul class="files">
      {#each inside.items as file (file.agent + file.kind + file.name)}<li><span>{setupItemName(file)}</span> <span class="muted">{sizeLabel(file.bytes)}</span></li>{/each}
    </ul>
    <p class="muted">reet shows the names and sizes of these files, never what is in them.</p>
  </WorkspaceDialog>
{/if}

{#if renaming}
  <WorkspaceDialog title={`Rename ${renaming.name}`} closeDisabled={renameBusy} onclose={closeDialog}>
    <form class="rename" onsubmit={rename}>
      <!-- svelte-ignore a11y_autofocus -->
      <label>Name <input type="text" maxlength="64" autocomplete="off" autofocus bind:value={newName} onfocus={(event) => event.currentTarget.select()} aria-invalid={!!renameError} aria-describedby={renameError ? `${uid}-refused` : undefined} /></label>
      {#if renameError}<p class="refused" id={`${uid}-refused`} role="alert">{renameError}</p>{/if}
      <div class="actions">
        <button class="btn quiet" type="button" disabled={renameBusy} onclick={closeDialog}>Cancel</button>
        <button class="btn primary" type="submit" disabled={!newName.trim()} aria-busy={renameBusy}>{renameBusy ? 'Renaming…' : 'Rename'}</button>
      </div>
    </form>
  </WorkspaceDialog>
{/if}

{#if deleting}
  <ConfirmDialog
    title={`Delete ${deleting.name}?`}
    body={deleteSavedQuestion(deleting.name)}
    confirmLabel="Delete"
    danger
    onconfirm={remove}
    oncancel={() => (deleting = null)}
  />
{/if}

<style>
  .unseen { visibility: hidden; }
  .muted { color: var(--muted); overflow-wrap: anywhere; }
  .notice { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 12px; }
  .notice span { min-width: 0; overflow-wrap: anywhere; }
  .tabs { display: flex; flex-wrap: wrap; gap: 4px; }
  .tabs button { min-height: 36px; padding: 6px 12px; border: 0; border-radius: 8px; background: none; color: var(--muted); font: inherit; font-size: 0.875rem; font-weight: 500; cursor: pointer; }
  .tabs button:hover { color: var(--ink); }
  .tabs button[aria-selected='true'] { background: var(--tint); color: var(--ink); font-weight: 600; }
  .tabs small { font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .empty, .reading { padding: 16px; }
  .empty, .failed { display: flex; align-items: center; flex-wrap: wrap; gap: 12px 16px; }
  .empty p { margin: 0; }
  .failed { margin: 0; padding: 12px 16px; border-bottom: 1px solid var(--line-soft); color: var(--bad); }
  .failed span { min-width: 0; overflow-wrap: anywhere; }
  .files { display: grid; gap: 8px; margin: 0; padding: 0; list-style: none; }
  .files li { display: flex; justify-content: space-between; gap: 16px; overflow-wrap: anywhere; }
  .files .muted { flex: none; font-variant-numeric: tabular-nums; }
  .files + p { margin: 0; font-size: 0.875rem; }
  .rename { display: grid; gap: 12px; }
  .rename label { display: grid; gap: 6px; font-size: 0.875rem; font-weight: 600; }
  .rename input { font-weight: 400; }
  .refused { margin: 0; color: var(--bad); font-size: 0.875rem; overflow-wrap: anywhere; }
  .actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 4px; }
  @media (pointer: coarse) { .tabs button { min-height: 44px; } }
</style>

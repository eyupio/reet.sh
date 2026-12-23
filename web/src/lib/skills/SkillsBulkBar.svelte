<script lang="ts">
  import { tick } from 'svelte'
  import { listLists, type ListRef } from '../api'
  import BulkBar from '../BulkBar.svelte'
  import type { Tab } from './skillsState.svelte'

  // What can be done to the selected skills: Archive (or Restore on the Archived tab), Delete, Add tag, Add to list and
  // Cancel. Add tag and Add to list are each a small step in the bar.
  let { count, tab, tagNames, onarchive, onrestore, ondelete, ontag, onlist, onerror, oncancel }: {
    count: number
    tab: Tab
    tagNames: string[]
    onarchive: () => void
    onrestore: () => void
    ondelete: () => void
    ontag: (name: string) => void
    onlist: (list: ListRef) => void
    onerror: (e: unknown) => void
    oncancel: () => void
  } = $props()

  let step = $state<'' | 'tag' | 'list'>('')
  let tagDraft = $state('')
  let lists = $state<ListRef[]>([])
  let listChoice = $state('')
  let bar = $state<BulkBar>()
  let tagButton = $state<HTMLButtonElement>()
  let listButton = $state<HTMLButtonElement>()

  // Cancel (or Escape in the field) closes the step with nothing typed kept, and puts focus back on the button that opened
  // it. When every row was let go of meanwhile, that button cannot be used, so focus goes to the bar's first control that
  // can (its Cancel, which always can) rather than falling out of the page.
  async function closeStep() {
    const was = step
    step = ''
    tagDraft = ''
    await tick()
    const opener = was === 'list' ? listButton : tagButton
    const to = opener && !opener.disabled ? opener : bar?.first()
    to?.focus()
  }

  function addTag(e: SubmitEvent) {
    e.preventDefault()
    const name = tagDraft.trim()
    if (!name || !count) return
    ontag(name)
  }

  async function openLists() {
    try {
      lists = (await listLists()).lists.map(l => ({ id: l.id, name: l.name }))
    } catch (e) {
      onerror(e)
      return
    }
    listChoice = lists[0] ? String(lists[0].id) : ''
    step = 'list'
  }
  function addToList(e: SubmitEvent) {
    e.preventDefault()
    const list = lists.find(l => String(l.id) === listChoice)
    if (list && count) onlist(list)
  }
  const escape = (e: KeyboardEvent) => { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); e.stopPropagation(); void closeStep() } }
</script>

<BulkBar {count} label="Selected skills" form={!!step} bind:this={bar}>
  {#if step === 'tag'}
    <form onsubmit={addTag}>
      <label class="vh" for="bulk-tag">Tag the selected skills</label>
      <!-- svelte-ignore a11y_autofocus -->
      <input id="bulk-tag" autofocus data-combo-list="bulk-tag-options" bind:value={tagDraft} placeholder="Tag name" autocomplete="off" onkeydown={escape} />
      <datalist id="bulk-tag-options">{#each tagNames as name (name)}<option value={name}></option>{/each}</datalist>
      <button type="submit" class="btn primary" disabled={!tagDraft.trim() || !count}>Add tag</button>
      <button type="button" class="btn quiet" onclick={closeStep}>Cancel</button>
    </form>
  {:else if step === 'list' && lists.length}
    <form onsubmit={addToList}>
      <label class="vh" for="bulk-list">List for the selected skills</label>
      <!-- svelte-ignore a11y_autofocus -->
      <select id="bulk-list" autofocus bind:value={listChoice} onkeydown={escape}>{#each lists as list (list.id)}<option value={String(list.id)}>{list.name}</option>{/each}</select>
      <button type="submit" class="btn primary" disabled={!count}>Add to list</button>
      <button type="button" class="btn quiet" onclick={closeStep}>Cancel</button>
    </form>
  {:else if step === 'list'}
    <p class="none" role="status">No lists yet. <a href="/shared">Make a list</a></p>
    <!-- svelte-ignore a11y_autofocus -->
    <button type="button" class="btn quiet" autofocus onclick={closeStep}>Cancel</button>
  {:else}
    {#if tab === 'active'}
      <button type="button" class="btn" disabled={!count} onclick={onarchive}>Archive</button>
    {:else}
      <button type="button" class="btn" disabled={!count} onclick={onrestore}>Restore</button>
    {/if}
    <button type="button" class="btn danger" disabled={!count} onclick={ondelete}>Delete</button>
    <button type="button" class="btn" disabled={!count} bind:this={tagButton} onclick={() => (step = 'tag')}>Add tag</button>
    <button type="button" class="btn" disabled={!count} bind:this={listButton} onclick={openLists}>Add to list</button>
    <button type="button" class="btn quiet" onclick={oncancel}>Cancel</button>
  {/if}
</BulkBar>

<style>
  .none { margin: 0; padding: 0 8px; color: var(--muted); font-size: 0.9375rem; }
  .none a { display: inline-flex; align-items: center; min-height: 44px; color: var(--accent-text); }
</style>

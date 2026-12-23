<script lang="ts">
  import Skeleton from './Skeleton.svelte'
  import { onMount, tick } from 'svelte'
  import { addListToShelf, audienceLabel, getList, listLists, type SharedList } from './api'
  import {
    LIST_SCOPES, LIST_SORTS, listAccessLabel, listCountLabel, listScopeCounts, matchesListScope, matchesListSearch, sortLists,
    type ListScope, type ListSort,
  } from './lists'
  import { readKept, readView, showInAddress, viewKeeper } from './listView'
  import { elapsed } from './time'
  import { copyText } from './clipboard'
  import { addAllQuestion } from './addAll'
  import { addAllBody, addAllTitle, addedNotice, type AddStatus } from './addStatus'
  import AddStatusDialog from './AddStatusDialog.svelte'
  import CollectionPanel from './CollectionPanel.svelte'
  import CopyByHand from './CopyByHand.svelte'
  import FeedbackToast from './FeedbackToast.svelte'
  import MoreMenu, { type MenuItem } from './MoreMenu.svelte'
  import PageHeader from './PageHeader.svelte'
  import NewList from './NewList.svelte'
  import ListImport from './ListImport.svelte'

  let { userId, canWrite }: { userId: number; canWrite: boolean } = $props()

  // The filter, order and layout are in the address, so a view can be shared, and kept for the account, so they are there on
  // return. The search is neither. Before each account had its own choice, the browser kept one layout for everybody: it is
  // still where the layout starts.
  type Prefs = { scope: ListScope; sort: ListSort; layout: 'rows' | 'cards' }
  const FIRST: Prefs = { scope: 'all', sort: 'updated', layout: readKept('reet-lists-layout') === 'cards' ? 'cards' : 'rows' }
  // svelte-ignore state_referenced_locally
  const KEY = `reet.lists.${userId}`
  let prefs = $state.raw(readView(FIRST, { scope: LIST_SCOPES.map((item) => item.id), sort: LIST_SORTS.map((item) => item.id), layout: ['rows', 'cards'] }, location.search, readKept(KEY)))
  const keep = viewKeeper(KEY, FIRST)
  $effect(() => {
    keep(prefs)
    showInAddress(FIRST, prefs)
  })

  let lists = $state<SharedList[]>([])
  let search = $state('')
  let loading = $state(true)
  let error = $state('')
  let creating = $state(false)
  let importing = $state(false)
  let importButton = $state<HTMLButtonElement>()
  let linkEnabled = $state(false)
  let ownerId = $state(0)

  // The search narrows what the chips count, so a chip never promises a record that pressing it hides.
  const searched = $derived(lists.filter((list) => matchesListSearch(list, search)))
  const counts = $derived(listScopeCounts(searched, ownerId))
  const shown = $derived(sortLists(searched.filter((list) => matchesListScope(list, prefs.scope, ownerId)), prefs.sort))
  const scopes = $derived(LIST_SCOPES.filter((item) => item.id !== 'legacy' || counts.legacy > 0 || prefs.scope === 'legacy'))
  const read = $derived(!loading && !error)
  const countText = $derived(loading ? 'Reading your lists…' : error ? 'Lists unavailable' : listCountLabel(shown.length, lists.length))

  // Add all to my library, from a list's menu: the list being read or added, the question, and how it went.
  let working = $state<{ id: number; doing: string } | null>(null)
  let adding = $state<{ list: SharedList; count: number; machines: number | null } | null>(null)
  let notice = $state('')
  let failed = $state<{ list: SharedList; message: string } | null>(null)
  let byHand = $state<{ title: string; text: string; opener: HTMLElement | null } | null>(null)

  async function load() {
    loading = true
    error = ''
    try {
      const r = await listLists()
      lists = r.lists
      ownerId = r.userId ?? userId
      linkEnabled = r.linkEnabled
      // The filter kept from last time may be for lists that have since gone.
      if (prefs.scope === 'legacy' && !lists.some((list) => matchesListScope(list, 'legacy', ownerId))) choose({ scope: 'all' })
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
    } finally {
      loading = false
    }
  }

  function choose(change: Partial<Prefs>) {
    prefs = { ...prefs, ...change }
  }

  function showAll() {
    search = ''
    choose({ scope: 'all' })
  }

  function updated(ts: number): string {
    const age = elapsed(ts)
    return age === 'just now' ? age : `${age} ago`
  }

  // Only a list anyone can open has an address that works: public, or link while the instance allows link sharing.
  const hasAddress = (list: SharedList) => !!list.slug && (list.visibility === 'public' || (list.visibility === 'link' && linkEnabled))

  function menuFor(list: SharedList): MenuItem[] {
    const page = `/lists/${list.id}`
    const items: MenuItem[] = [{ label: 'Open', href: page }]
    if (hasAddress(list)) items.push({ label: 'Copy link', run: () => void copyLink(list) })
    if (canWrite) items.push({ label: 'Add all to my library', disabled: list.skillCount === 0 || !!working, run: () => void askAddAll(list) })
    if (canWrite && (list.role === 'owner' || list.role === 'admin')) {
      items.push('line', { label: 'Settings', href: `${page}?open=settings` })
      if (list.visibility !== 'personal') items.push({ label: 'People', href: `${page}?open=people` })
    }
    return items
  }

  // One message at a time: a success must never cover a failure's Try again.
  function say(message = '') {
    failed = null
    notice = message
  }

  async function copyLink(list: SharedList) {
    const opener = document.activeElement as HTMLElement | null
    const text = `${location.origin}/l/${list.slug}`
    say()
    if (await copyText(text)) say(`Copied the link to ${list.name}.`)
    else byHand = { title: `Link to ${list.name}`, text, opener }
  }

  async function askAddAll(list: SharedList) {
    if (working) return
    say()
    working = { id: list.id, doing: 'Reading…' }
    try {
      const question = await addAllQuestion(await getList(list.id))
      if (question.count === 0) say(addedNotice(0, 'active'))
      else adding = { list, ...question }
    } catch (e) {
      fail(list, e)
    } finally {
      working = null
    }
  }

  async function addAll(status: AddStatus) {
    const list = adding?.list
    adding = null
    if (!list) return
    say()
    working = { id: list.id, doing: 'Adding…' }
    try {
      say(addedNotice((await addListToShelf(list.id, status)).added, status))
    } catch (e) {
      fail(list, e)
    } finally {
      working = null
    }
  }

  function fail(list: SharedList, e: unknown) {
    say()
    failed = { list, message: `Could not add ${list.name} to your library: ${e instanceof Error ? e.message : String(e)}` }
  }

  onMount(() => void load())
</script>

<PageHeader title="Lists" lede="Collections of skills you keep for yourself or share with others.">
  {#snippet actions()}
    {#if canWrite}
      <button class="btn" type="button" bind:this={importButton} onclick={() => (importing = true)}>Add from an address</button>
      <button class="btn primary" type="button" onclick={() => (creating = true)}>Create a list</button>
    {/if}
  {/snippet}
</PageHeader>

{#snippet toolbar()}
  <div class="list-toolbar">
    <div class="search">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"></circle><path d="M20 20l-3.5-3.5"></path></svg>
      <input type="search" aria-label="Search lists" bind:value={search} placeholder="Name, description or owner" />
    </div>
    <div class="scopes" role="group" aria-label="Show lists">
      {#each scopes as item (item.id)}
        <button type="button" class="scope" aria-pressed={prefs.scope === item.id} onclick={() => choose({ scope: item.id })}>{item.label}{#if read}<small>{counts[item.id]}</small>{/if}</button>
      {/each}
    </div>
    <div class="view">
      <select aria-label="Sort by" value={prefs.sort} onchange={(e) => choose({ sort: e.currentTarget.value as ListSort })}>
        {#each LIST_SORTS as item (item.id)}<option value={item.id}>{item.label}</option>{/each}
      </select>
      <div class="layout" role="group" aria-label="List layout">
        <button type="button" aria-pressed={prefs.layout === 'rows'} onclick={() => choose({ layout: 'rows' })}>Rows</button>
        <button type="button" aria-pressed={prefs.layout === 'cards'} onclick={() => choose({ layout: 'cards' })}>Cards</button>
      </div>
    </div>
  </div>
{/snippet}

<CollectionPanel label="Your lists" count={countText} compact toolbar={read && lists.length === 0 ? undefined : toolbar}>
  {#if loading}
    <div class="reading"><Skeleton label="Reading your lists…" shape="rows" count={5} /></div>
  {:else if error}
    <div class="state" role="alert">
      <p>{error}</p>
      <button type="button" class="btn" onclick={load}>Try again</button>
    </div>
  {:else if lists.length === 0}
    <div class="state">
      <p>{canWrite ? 'Keep the skills you use together in a list, for yourself or to share.' : 'Lists other people share with you appear here.'}</p>
      {#if canWrite}<button type="button" class="btn" onclick={() => (creating = true)}>Create a list</button>{/if}
    </div>
  {:else if shown.length === 0}
    <div class="state">
      <p>No lists match.</p>
      <button type="button" class="btn" onclick={showAll}>Show all lists</button>
    </div>
  {:else}
    <ul class="lists {prefs.layout}">
      {#each shown as list (list.id)}
        <li>
          <a class="list" href={`/lists/${list.id}`}>
            <div class="description">
              <h2>{list.name}</h2>
              <p>{list.description || 'A collection of skills.'}</p>
            </div>
            <div class="facts">
              <span class="skills">{list.skillCount} {list.skillCount === 1 ? 'skill' : 'skills'}</span>
              <span class="audience">{audienceLabel(list.visibility)}</span>
              <span class="owner" class:own={list.ownerId === ownerId}>{listAccessLabel(list, ownerId)}</span>
              {#if working?.id === list.id}<span class="when">{working.doing}</span>
              {:else}<time class="when" datetime={new Date(list.updatedAt).toISOString()} title={new Date(list.updatedAt).toLocaleString()}><span class="vh">Updated </span>{updated(list.updatedAt)}</time>{/if}
            </div>
          </a>
          <MoreMenu label={`More for ${list.name}`} items={menuFor(list)} />
        </li>
      {/each}
    </ul>
  {/if}
</CollectionPanel>

<p class="community"><a href="/community">Explore community</a></p>

<!-- Said where it can be seen: the list it is about can be far down the page. -->
<FeedbackToast message={failed?.message ?? ''} tone="bad" duration={0} actionLabel="Try again" onaction={() => { if (failed) void askAddAll(failed.list) }} ondismiss={() => (failed = null)} />
<FeedbackToast message={notice} ondismiss={() => (notice = '')} />

{#if creating}<NewList {linkEnabled} oncancel={() => (creating = false)} oncreated={list => location.assign(`/lists/${list.id}`)} />{/if}
{#if importing}<ListImport onclose={() => { importing = false; void tick().then(() => importButton?.focus()) }} />{/if}
{#if adding}
  <AddStatusDialog title={(status) => addAllTitle(adding?.count ?? 0, adding?.machines ?? null, status)} body={addAllBody} confirmLabel="Add all"
    onconfirm={(status) => void addAll(status)} oncancel={() => (adding = null)} />
{/if}
{#if byHand}<CopyByHand {...byHand} onclose={() => (byHand = null)} />{/if}

<style>
  .list-toolbar { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; }
  .search { position: relative; flex: 1 1 240px; }
  .search input { width: 100%; padding-left: 36px; }
  .search svg { position: absolute; left: 12px; top: 50%; width: 16px; height: 16px; transform: translateY(-50%); color: var(--muted); pointer-events: none; }
  .scopes { display: flex; align-items: center; flex-wrap: wrap; gap: 4px; }
  .scope { min-height: 36px; padding: 4px 10px; border: 0; border-radius: 8px; background: transparent; color: var(--muted); font: inherit; font-size: 0.875rem; cursor: pointer; }
  .scope:hover { color: var(--ink); }
  .scope[aria-pressed='true'] { background: var(--tint); color: var(--ink); font-weight: 600; }
  .scope small { margin-left: 5px; font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .view { display: flex; gap: 12px; }
  @media (pointer: fine) { .view select { font-size: 0.875rem; } } /* a phone zooms into a field under 16 px */
  .layout { flex: none; display: inline-flex; gap: 2px; padding: 2px; border: 1px solid var(--line); border-radius: 9px; background: var(--bg); }
  .layout button { min-height: 34px; padding: 4px 10px; border: 0; border-radius: 6px; background: transparent; color: var(--muted); font: inherit; font-size: 0.875rem; cursor: pointer; }
  .layout button:hover { color: var(--ink); }
  .layout button[aria-pressed='true'] { background: var(--tint); color: var(--ink); font-weight: 600; }

  .lists { list-style: none; margin: 0; padding: 0; }
  .lists li { display: flex; align-items: center; min-width: 0; padding-right: 12px; }
  .list { flex: 1; min-width: 0; color: var(--ink); text-decoration: none; }
  .list:hover h2 { text-decoration: underline; text-underline-offset: 3px; }
  .list:focus-visible { outline-offset: -2px; border-radius: 11px; }
  .description { min-width: 0; }
  h2 { margin: 0; font: 600 1.0625rem/1.3 var(--serif); letter-spacing: -0.01em; overflow-wrap: anywhere; }
  .description p { margin: 0; color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; }
  .facts { color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .facts > :not(:last-child)::after { content: ' · '; }
  .owner { overflow-wrap: anywhere; }

  .rows li + li { border-top: 1px solid var(--line-soft); }
  .rows li:hover { background: var(--line-soft); }
  /* The row's own hover is what ⋯ has elsewhere, so it goes one step further here. */
  .rows li:hover :global(.more:hover) { background: var(--line); }
  .rows li:last-child { border-radius: 0 0 11px 11px; }
  .rows .list { padding: 12px 12px 12px 16px; }
  /* Set widths, so the columns hold still while a filter or a search changes the rows. */
  @media (min-width: 1101px) {
    .rows .list, .rows .facts { display: grid; align-items: center; gap: 16px; }
    .rows .list { grid-template-columns: minmax(0, 1fr) auto; }
    .rows .facts { grid-template-columns: 190px 80px 190px 110px; }
    .rows .facts > ::after { content: none; }
    .rows .audience { order: -1; justify-self: start; padding: 2px 8px; border: 1px solid var(--line); border-radius: 6px; }
    .rows .skills { color: var(--ink); }
  }

  .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: 12px; padding: 16px; }
  .cards li { align-items: flex-start; padding: 8px 8px 0 0; border: 1px solid var(--line); border-radius: 12px; background: var(--bg); }
  .cards li:hover { border-color: var(--muted); }
  .cards .list { align-self: stretch; display: flex; flex-direction: column; justify-content: space-between; gap: 12px; padding: 8px 8px 16px 16px; }

  .reading, .state { padding: 16px; }
  .state { display: flex; align-items: center; flex-wrap: wrap; gap: 12px 16px; }
  .state p { margin: 0; overflow-wrap: anywhere; }
  .community { margin: 12px 0 0; font-size: 0.875rem; }
  .community a { display: inline-flex; align-items: center; min-height: 36px; color: var(--muted); text-underline-offset: 3px; }
  .community a:hover { color: var(--ink); }

  @media (max-width: 650px) {
    .search, .view { flex-basis: 100%; }
    .view { flex-wrap: wrap; }
    .view select { flex: 1 0 auto; }
    .scope { padding-inline: 8px; }
    /* Yours goes without saying where there is little room; somebody else's is named. */
    .rows .own { display: none; }
  }
  @media (prefers-reduced-motion: no-preference) {
    .layout button, .scope { transition: background-color 0.15s, border-color 0.15s, color 0.15s; }
  }
  @media (pointer: coarse) { .layout button, .scope, .community a { min-height: 44px; } }
</style>

<script lang="ts">
  import FeedbackToast from './FeedbackToast.svelte'
  import Skeleton from './Skeleton.svelte'
  import PageHeader from './PageHeader.svelte'
  import { onMount, tick } from 'svelte'
  import { flip } from 'svelte/animate'
  import { cubicOut } from 'svelte/easing'
  import { sway } from './ribbonSway'
  import { getCommunity, addSkill, listSkills, type ListSkill, type SharedList } from './api'
  import {
    communityCountLabel, filterCommunityLists, filterCommunitySkills, measureFigure, measureOf, measureWords, rackMeasures,
    rankSkills, ribbonLength, RACK_MEASURES, type CommunityTab, type RackMeasure,
  } from './community'
  import { elapsed } from './time'
  import CollectionPanel from './CollectionPanel.svelte'
  import CopyButton from './CopyButton.svelte'
  import { copyPrompt, hostedPrompt, installCommand } from './install'
  import { t } from './copy'
  import AddStatusDialog from './AddStatusDialog.svelte'
  import { savedNotice, type AddStatus } from './addStatus'

  let { canSave = false }: { canSave?: boolean } = $props()

  let saving = $state('')
  // Skills saved on this visit, with the status the server answered.
  let saved = $state<Record<string, AddStatus>>({})
  // The skill whose Save is asking Active or Archived.
  let choosing = $state<ListSkill | null>(null)
  // The skills already in the person's library. Theirs comes from reet's copy, so it offers Copy prompt, never the
  // original's install command.
  let mine = $state<Record<string, AddStatus>>({})
  const libraryStatus = (skill: ListSkill): AddStatus | undefined => saved[skill.id] ?? mine[skill.id]
  const inLibrary = (skill: ListSkill) => libraryStatus(skill) !== undefined
  let notice = $state('')
  let actionError = $state('')
  let lists = $state<SharedList[]>([])
  let skills = $state<ListSkill[]>([])
  let query = $state('')
  let search: HTMLInputElement

  function browseSkills() {
    tab = 'skills'
    query = ''
    search.focus({ preventScroll: true })
    search.scrollIntoView({ block: 'center' })
  }
  let tab = $state<CommunityTab>('lists')
  let loading = $state(true)
  let error = $state('')

  // The rack: the most-held skills hung as ribbons, as long as their figure. It offers only measures some skill has.
  const RACK_SIZE = 14
  let chosen = $state<RackMeasure | null>(null)
  let picked = $state('')
  let narrow = $state(false)
  const measures = $derived(rackMeasures(skills))
  const measure = $derived(chosen && measures.includes(chosen) ? chosen : measures[0])
  const ranked = $derived(rankSkills(skills, measure))
  const rack = $derived(ranked.slice(0, RACK_SIZE))
  const rankOf = $derived(new Map(ranked.map((skill, i) => [skill.id, i + 1])))
  const span = $derived.by(() => {
    const figures = rack.map((skill) => measureOf(skill, measure))
    return { least: Math.min(...figures), most: Math.max(...figures) }
  })
  const ribbon = (skill: ListSkill) => ribbonLength(measureOf(skill, measure), span.least, span.most, narrow ? 240 : 290, narrow ? 360 : 470)
  const rowId = (skill: ListSkill) => `community-skill-${rankOf.get(skill.id)}`
  // A skill published here has a page of its own, and its ribbon becomes that page's spine; any other opens its row below.
  const hostedHere = (skill: ListSkill) => skill.sourceType === 'hosted' && !!skill.url && new URL(skill.url, location.href).origin === location.origin
  const ribbonHref = (skill: ListSkill) => (hostedHere(skill) ? skill.url : `#${rowId(skill)}`)

  async function openRibbon(e: MouseEvent, skill: ListSkill) {
    if (hostedHere(skill)) {
      const body = (e.currentTarget as HTMLElement).querySelector<HTMLElement>('.body')
      if (body) body.style.viewTransitionName = 'skill-ribbon'
      return
    }
    e.preventDefault()
    tab = 'skills'
    query = ''
    picked = skill.id
    await tick()
    const row = document.getElementById(rowId(skill))
    row?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'center' })
    row?.focus({ preventScroll: true })
  }

  const searchedLists = $derived(filterCommunityLists(lists, query))
  const searchedSkills = $derived(filterCommunitySkills(ranked, query))
  const countLabel = $derived(communityCountLabel(
    tab === 'lists' ? searchedLists.length : searchedSkills.length,
    tab === 'lists' ? lists.length : skills.length,
    tab,
  ))
  const countText = $derived(loading ? 'Reading the community…' : error ? 'Community unavailable' : countLabel)

  async function save(skill: ListSkill, status: AddStatus) {
    if (saving) return
    saving = skill.id
    actionError = ''
    try {
      // The notice says the status the library has now, as the server answered it.
      const added = await addSkill(hostedHere(skill) ? skill.url : skill.id, { status })
      const now: AddStatus = added.status === 'archived' ? 'archived' : 'active'
      saved = { ...saved, [skill.id]: now }
      notice = savedNotice(skill.name, now)
    } catch (e) {
      actionError = e instanceof Error ? e.message : String(e)
    } finally {
      saving = ''
    }
  }

  async function load() {
    loading = true
    error = ''
    if (canSave) void listSkills({ tab: 'all', q: '', sort: 'name' }).then(r => { mine = Object.fromEntries((r.skills ?? []).map(skill => [skill.id, skill.status === 'archived' ? 'archived' : 'active'])) }, () => { /* the install commands stay */ })
    try {
      const r = await getCommunity()
      lists = r.lists
      skills = r.skills
      if (!lists.length && skills.length) tab = 'skills'
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
    } finally {
      loading = false
    }
  }

  function updated(ts: number): string {
    const age = elapsed(ts)
    return age === 'just now' ? 'Updated just now' : `Updated ${age} ago`
  }

  onMount(() => {
    void load()
    const phone = matchMedia('(max-width: 650px)')
    const follow = () => { narrow = phone.matches }
    follow()
    phone.addEventListener('change', follow)
    return () => phone.removeEventListener('change', follow)
  })
</script>

<svelte:head>
  <!-- A skill published here opens its own page, and both pages opt in, so its ribbon carries across. -->
  {@html '<style>@view-transition { navigation: auto; }</style>'}
</svelte:head>

<PageHeader title="Community" lede="Built-in skills, public lists and the skills they share. Explore without an account; your library, teams and selected-people lists stay separate." />

<section class="rack-band" aria-labelledby="rack-title">
  <div class="band-top">
    <div class="band-copy">
      <h2 id="rack-title">Pick a skill off the rack.</h2>
      <p>The longer the ribbon, the {measure === 'lists' ? 'more public lists hold it' : 'more agents run it'}.</p>
    </div>
    {#if !loading && skills.length > rack.length}
      <button class="btn" type="button" onclick={browseSkills}>Browse all {skills.length} skills</button>
    {/if}
    {#if !loading && measures.length > 1}
      <div class="hang">
        <span id="hang-by">Hang by</span>
        <div class="tabs" role="group" aria-labelledby="hang-by">
          {#each measures as m (m)}<button type="button" aria-pressed={measure === m} onclick={() => (chosen = m)}>{RACK_MEASURES[m]}</button>{/each}
        </div>
      </div>
    {/if}
  </div>
  {#if loading}
    <div class="rail" aria-hidden="true"></div>
    <div class="rack waiting" aria-hidden="true">{#each [420, 380, 340, 320, 300, 280, 260, 250] as len, i (i)}<span class="ribbon"><span class="loop"></span><span class="body" style:--len={`${len}px`}></span></span>{/each}</div>
  {:else if rack.length}
    <div class="rail" aria-hidden="true"></div>
    <ol class="rack" aria-label={`Top skills by ${measure === 'lists' ? 'public lists' : RACK_MEASURES[measure].toLowerCase()}`} use:sway={measure}>
      {#each rack as skill, i (skill.id)}
        <li animate:flip={{ duration: () => (matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 650), easing: cubicOut }}>
          <a class="ribbon" class:lead={i === 0} href={ribbonHref(skill)} onclick={(e) => openRibbon(e, skill)}
            aria-label={`${skill.name}, number ${i + 1}, ${measureWords(skill, measure)}`}>
            <span class="loop" aria-hidden="true"></span>
            <span class="body" data-sway style:--len={`${ribbon(skill)}px`} aria-hidden="true">
              <span class="rank">{i + 1}</span>
              {#if i === 0}
                <svg class="rose" viewBox="-50 -50 100 100" width="30" height="30">
                  {#each [0, 72, 144, 216, 288] as turn (turn)}<path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform={`rotate(${turn})`} stroke-width="5" stroke-linejoin="round" />{/each}
                  <circle r="13" /><circle class="heart" r="7.5" />
                </svg>
              {/if}
              <span class="name">{skill.name}</span>
              <span class="figure">{measure === 'lists' ? measureOf(skill, measure) : measureFigure(skill, measure)}</span>
            </span>
          </a>
        </li>
      {/each}
    </ol>
    <p class="rack-cap"><span>{measure === 'lists' ? 'Counted from public lists on this site.' : 'Install counts as the skills site last reported them.'} Click a ribbon to take it down.</span><span>{rack.length < skills.length ? `The top ${rack.length} of ${skills.length}` : `All ${skills.length}`}</span></p>
  {:else if !error}
    <p class="rack-empty">Nothing on the rack yet. It fills as soon as someone publishes a list.</p>
  {/if}
</section>

<!-- Said where it can be seen: the Save that caused it can be far down the page. -->
<FeedbackToast message={actionError} tone="bad" ondismiss={() => (actionError = '')} />
<FeedbackToast message={notice} ondismiss={() => (notice = '')} />

<CollectionPanel label="Community" count={countText}>
  {#snippet toolbar()}
    <div class="community-toolbar">
      <label class="search">Search community
        <input type="search" bind:this={search} bind:value={query} placeholder="Search skills or lists" />
      </label>
      <div class="tabs" role="group" aria-label="Show community">
        <button type="button" aria-pressed={tab === 'lists'} onclick={() => (tab = 'lists')}>Lists<small>{searchedLists.length}</small></button>
        <button type="button" aria-pressed={tab === 'skills'} onclick={() => (tab = 'skills')}>Skills<small>{searchedSkills.length}</small></button>
      </div>
    </div>
  {/snippet}

  {#if loading}
    <Skeleton label="Reading the community…" shape="rows" count={5} />
  {:else if error}
    <div class="state error" role="alert">
      <p>{error}</p>
      <button type="button" class="btn" onclick={load}>Try again</button>
    </div>
  {:else if tab === 'lists'}
    {#if searchedLists.length === 0}
      <div class="state">
        {#if query && searchedSkills.length}
          <button type="button" class="btn" onclick={() => (tab = 'skills')}>Show {searchedSkills.length} matching {searchedSkills.length === 1 ? 'skill' : 'skills'}</button>
        {:else}
          <h2>{query ? t('empty.community.title') : 'The community starts with a shared find.'}</h2>
          <p>{query ? 'Try a different search.' : 'Create a list and deliberately choose Public community to publish it. Existing private lists stay private.'}</p>
          <div class="state-actions">
            {#if query}<button type="button" class="btn" onclick={() => (query = '')}>Clear search</button>{/if}
            <a class="btn" href="/shared">Create or manage your lists</a>
          </div>
        {/if}
      </div>
    {:else}
      <div class="records">
        {#each searchedLists as list (list.id)}
          <a class="record list-record" href={`/l/${list.slug}`}>
            <div class="description">
              <h2>{list.name}</h2>
              <p>{list.description || 'A community skill collection.'}</p>
            </div>
            <div class="meta">
              <div class="meta-row"><span>{list.skillCount} {list.skillCount === 1 ? 'skill' : 'skills'}</span></div>
              <div class="meta-row"><time datetime={new Date(list.updatedAt).toISOString()} title={new Date(list.updatedAt).toLocaleString()}>{updated(list.updatedAt)}</time></div>
            </div>
            <span class="go" aria-hidden="true"></span>
          </a>
        {/each}
      </div>
    {/if}
  {:else if searchedSkills.length === 0}
    <div class="state">
      <h2>{query ? t('empty.community.title') : 'No skills from public lists yet.'}</h2>
      <p>{query ? 'Try a different search.' : 'Skills appear here when someone publishes a list containing them.'}</p>
      {#if query}<div class="state-actions"><button type="button" class="btn" onclick={() => (query = '')}>Clear search</button></div>{/if}
    </div>
  {:else}
    <div class="records">
      {#each searchedSkills as skill (skill.id)}
        <div class="record skill-record" class:picked={picked === skill.id} id={rowId(skill)} tabindex="-1">
          <span class="rank-no" aria-hidden="true">{rankOf.get(skill.id)}</span>
          <div class="description">
            <h2>{#if skill.builtin}<a href={skill.url}>{skill.name}</a>{:else}{skill.name}{/if}</h2>
            <p class="source"><span>{skill.builtin ? 'Built-in' : skill.source || 'Unknown source'}</span><span class="figure-words">{measureWords(skill, measure)}</span></p>
            <p>{skill.description}</p>
          </div>
          <div class="actions">
            {#if canSave}
              {#if libraryStatus(skill)}
                <!-- Already in the library: where it stands there, not a Save that would claim another status. -->
                <span class="in-library">In your library · {libraryStatus(skill) === 'archived' ? 'Archived' : 'Active'}</span>
              {:else}
                <button type="button" class="btn" disabled={!!saving} onclick={() => { notice = ''; choosing = skill }}>{saving === skill.id ? 'Saving…' : 'Save to your library'}</button>
              {/if}
            {:else}<a class="btn" href="/skills">Open your library to save</a>{/if}
            {#if inLibrary(skill) || hostedPrompt(skill)}<CopyButton text={hostedPrompt(skill) ?? copyPrompt(skill)} label="Copy prompt" ariaLabel={`Copy prompt for ${skill.name}`} />{/if}
            {#if !inLibrary(skill) && installCommand(skill)}<CopyButton text={installCommand(skill)!} label="Copy install command" />{/if}
          </div>
        </div>
      {/each}
    </div>
  {/if}
</CollectionPanel>

{#if choosing}
  <AddStatusDialog title={() => `Save ${choosing?.name ?? 'this skill'} to your library`} body="Active puts it on machines that follow your library. Archived keeps it in your library, off your machines." confirmLabel="Save"
    onconfirm={(status) => { const skill = choosing; choosing = null; if (skill) void save(skill, status) }} oncancel={() => (choosing = null)} />
{/if}

<p class="hint">This community contains lists explicitly published on this reet site. It does not expose private collections or search other reet servers.</p>
<style>
  .rack-band { margin: 0 0 24px; padding: 32px 28px 0; border: 1px solid var(--line); border-radius: 16px; background: var(--bg-sunk); overflow: hidden; }
  .band-top { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 20px 40px; margin-bottom: 28px; }
  .band-copy { min-width: 0; }
  .band-copy h2 { margin: 0 0 8px; font: 600 clamp(1.5rem, 2.4vw, 1.75rem)/1.15 var(--serif); letter-spacing: -0.02em; text-wrap: balance; }
  .band-copy p { margin: 0; max-width: 54ch; color: var(--muted); font-size: 1rem; line-height: 1.55; }
  .hang { display: grid; justify-items: end; gap: 8px; color: var(--muted); font-size: 0.875rem; }
  .rail { height: 4px; background: var(--line-deep); border-radius: 2px; }
  .rack { --long: 470px; list-style: none; display: flex; align-items: flex-start; gap: 14px; min-height: calc(var(--long) + 52px); margin: -4px 0 0; padding: 0 4px 32px; overflow-x: auto; scroll-snap-type: x mandatory; scrollbar-width: none; }
  .rack::-webkit-scrollbar { display: none; }
  .rack li { flex: 0 1 72px; min-width: 60px; scroll-snap-align: start; }
  .ribbon { display: flex; flex-direction: column; align-items: center; width: 100%; color: inherit; text-decoration: none; }
  .loop { width: 22px; height: 16px; margin-top: -4px; border: 3px solid var(--line-deep); border-top: 0; border-radius: 0 0 12px 12px; }
  .body { display: flex; flex-direction: column; align-items: center; gap: 10px; width: 100%; height: var(--len); margin-top: -3px; padding: 12px 0 34px; background: var(--ink); color: var(--bg); clip-path: polygon(0 0, 100% 0, 100% 100%, 50% calc(100% - 22px), 0 100%); transform-origin: 50% -16px; }
  .lead .body { background: var(--accent); color: var(--accent-ink); }
  .waiting .body { background: var(--line); }
  .rank { font: 500 0.875rem var(--mono); }
  .name { flex: 1 1 auto; min-height: 0; overflow: hidden; writing-mode: vertical-rl; font: 600 1rem/1 var(--sans); letter-spacing: 0.01em; white-space: nowrap; text-overflow: ellipsis; }
  .figure { font: 500 0.875rem var(--mono); font-variant-numeric: tabular-nums; }
  .rose { flex: none; }
  .rose path, .rose circle { fill: var(--bg-sunk); stroke: var(--bg-sunk); }
  .rose .heart { fill: var(--accent-ink); stroke: none; }
  .ribbon:hover .body { filter: brightness(1.12); }
  .ribbon:focus-visible { outline: none; }
  .ribbon:focus-visible .body { outline: 3px solid var(--focus); outline-offset: -3px; }
  .rack-cap { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 4px 16px; margin: 0; padding: 0 0 20px; color: var(--muted); font-size: 0.875rem; }
  .rack-empty { margin: 0; padding: 8px 0 28px; color: var(--muted); }
  .rank-no { color: var(--muted); font: 500 0.95rem var(--mono); font-variant-numeric: tabular-nums; }
  .skill-record.picked { animation: picked 2.4s var(--ease-out); }
  .skill-record:focus { outline: none; }
  .skill-record:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: 8px; }
  @keyframes picked { from { background: var(--accent-wash); } }
  .description .source { display: flex; flex-wrap: wrap; gap: 2px 12px; }
  .figure-words { font-family: var(--sans); font-variant-numeric: tabular-nums; }
  @media (prefers-reduced-motion: no-preference) {
    .body { transition: height 0.9s linear(0, 0.22 8%, 0.66 20%, 1.02 34%, 1.1 42%, 1.06 52%, 0.99 66%, 1), filter 0.2s; }
  }

  .community-toolbar { display: flex; align-items: flex-end; flex-wrap: wrap; gap: 12px 16px; }
  .search { flex: 1 1 260px; display: grid; gap: 8px; color: var(--muted); font-size: 0.875rem; }
  .search input { width: 100%; }
  .tabs { display: inline-flex; gap: 2px; padding: 4px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); }
  .tabs button { display: inline-flex; align-items: center; gap: 6px; min-height: 36px; padding: 4px 12px; border: 0; border-radius: 6px; background: transparent; color: var(--muted); font: inherit; font-size: 0.875rem; cursor: pointer; }
  .tabs button:hover { color: var(--ink); }
  .tabs button[aria-pressed='true'] { background: var(--tint); color: var(--ink); font-weight: 600; }
  .tabs small { font-size: 0.875rem; font-variant-numeric: tabular-nums; }

  .records { display: grid; }
  .record { color: var(--ink); text-decoration: none; min-width: 0; }
  .list-record { display: grid; grid-template-columns: minmax(0, 1fr) clamp(180px, 24vw, 260px) 8px; align-items: center; gap: 16px; padding: 16px 4px; border-top: 1px solid var(--line-soft); }
  .list-record:first-child { border-top: 0; }
  .list-record:hover h2 { text-decoration: underline; text-underline-offset: 2px; }
  .skill-record { display: grid; grid-template-columns: 2.5rem minmax(0, 1fr) auto; align-items: center; gap: 16px; padding: 16px 4px; border-top: 1px solid var(--line-soft); }
  .skill-record:first-child { border-top: 0; }
  .description { min-width: 0; }
  h2 { margin: 0 0 4px; font: 600 1.2rem/1.3 var(--serif); letter-spacing: -0.01em; overflow-wrap: anywhere; }
  .description p { margin: 0; color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; }
  .description .source { margin-bottom: 4px; color: var(--muted); font: 0.875rem var(--mono); }
  .meta { display: grid; width: 100%; justify-items: end; gap: 4px; font-variant-numeric: tabular-nums; }
  .meta-row { display: flex; align-items: center; flex-wrap: wrap; justify-content: flex-end; gap: 4px 12px; color: var(--muted); font-size: 0.875rem; text-align: right; }
  .meta-row > * { flex: none; }
  .go { width: 8px; height: 8px; border-top: 2px solid var(--muted); border-right: 2px solid var(--muted); transform: rotate(45deg); }
  .actions { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
  .in-library { display: inline-flex; align-items: center; min-height: 36px; color: var(--muted); font-size: 0.875rem; }
  .actions :global(.btn) { min-height: 36px; padding: 6px 12px; font-size: 0.875rem; }

  .state { padding: 24px 0 16px; max-width: 60ch; }
  .state h2 { font-size: 1.3rem; }
  .state p { margin: 8px 0 0; color: var(--muted); }
  .state-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 16px; }
  .error p { margin: 0 0 12px; color: var(--ink); }

  .hint { margin: 12px 4px 0; color: var(--muted); font-size: 0.875rem; line-height: 1.5; }

  @media (prefers-reduced-motion: no-preference) {
    .tabs button { transition: background-color 0.15s, border-color 0.15s, color 0.15s; }
  }
  @media (max-width: 650px) {
    .community-toolbar { gap: 12px; }
    .search { flex-basis: 100%; }
    .rack-band { padding: 24px 16px 0; border-radius: 12px; }
    .hang { justify-items: start; }
    .rack { --long: 360px; }
    .list-record { grid-template-columns: minmax(0, 1fr); gap: 12px; padding: 16px 0; }
    .skill-record { grid-template-columns: 2rem minmax(0, 1fr); gap: 12px; padding: 16px 0; }
    .skill-record .actions { grid-column: 2; }
    .meta { justify-items: start; }
    .meta-row { justify-content: flex-start; text-align: left; }
    .go { display: none; }
  }
  @media (pointer: coarse) { .tabs button, .actions :global(.btn) { min-height: 44px; } }
</style>

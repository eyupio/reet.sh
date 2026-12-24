<script lang="ts">
  import CollectionPanel from '../CollectionPanel.svelte'
  import MoreMenu, { type MenuItem } from '../MoreMenu.svelte'
  import Skeleton from '../Skeleton.svelte'
  import type { HostedSkill, SkillRow } from '../api'
  import { readKept, readView, showInAddress, viewKeeper } from '../listView'
  import { elapsed, formatWhen } from '../time'
  import { MARKS, WRITTEN_SCOPES, WRITTEN_SORTS, machineLine, shownWritten, writtenCounts, type WrittenScope, type WrittenSort } from './written'

  let { skills, machines, userId, canWrite, loading, error, menuFor, onretry, onnew, timeZone, dateFormat }: {
    skills: HostedSkill[]
    /** The Skills page's rows by library entry. One that is missing leaves its column empty. */
    machines: Map<string, SkillRow>
    userId: number
    canWrite: boolean
    loading: boolean
    error: string
    menuFor: (skill: HostedSkill) => MenuItem[]
    onretry: () => void
    onnew: () => void
    timeZone: string
    dateFormat: string
  } = $props()

  // The filter and the order are in the address and kept for the account, as on Lists. The search is neither.
  type Prefs = { scope: WrittenScope; sort: WrittenSort }
  const FIRST: Prefs = { scope: 'all', sort: 'updated' }
  // svelte-ignore state_referenced_locally
  const KEY = `reet.writing.${userId}`
  let prefs = $state.raw(readView(FIRST, { scope: WRITTEN_SCOPES.map(item => item.id), sort: WRITTEN_SORTS.map(item => item.id) }, location.search, readKept(KEY)))
  const keep = viewKeeper(KEY, FIRST)
  $effect(() => {
    keep(prefs)
    showInAddress(FIRST, prefs)
  })

  let query = $state('')
  const counts = $derived(writtenCounts(skills, query))
  const shown = $derived(shownWritten(skills, { query, ...prefs }))
  const read = $derived(!loading && !error)
  const countText = $derived(loading ? 'Reading your skills…' : error ? 'Skills unavailable'
    : !skills.length ? 'No skills' : shown.length === skills.length ? `${skills.length} ${skills.length === 1 ? 'skill' : 'skills'}` : `${shown.length} of ${skills.length} skills`)

  function standing(skill: HostedSkill) {
    const row = machines.get(skill.itemId ?? ''), line = machineLine(skill, row)
    if (!line) return null
    // The whole reason is long: it is in the editor, beside the way out.
    const text = row?.health.state === 'fetch-failed' ? 'Not copied for your machines' : line.text || 'Not on your machines'
    return { text, tone: line.tone }
  }
  const updated = (ts: number) => { const age = elapsed(ts); return age === 'just now' ? age : `${age} ago` }
</script>

{#snippet toolbar()}
  <div class="tools">
    <div class="search">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"></circle><path d="M20 20l-3.5-3.5"></path></svg>
      <input type="search" aria-label="Search your skills" bind:value={query} placeholder="Search your skills" />
    </div>
    <div class="scopes" role="group" aria-label="Show skills">
      {#each WRITTEN_SCOPES as item (item.id)}
        <button type="button" class="scope" aria-pressed={prefs.scope === item.id} onclick={() => (prefs = { ...prefs, scope: item.id })}>{item.label}{#if read}<small>{counts[item.id]}</small>{/if}</button>
      {/each}
    </div>
    <select aria-label="Sort by" value={prefs.sort} onchange={event => (prefs = { ...prefs, sort: event.currentTarget.value as WrittenSort })}>
      {#each WRITTEN_SORTS as item (item.id)}<option value={item.id}>{item.label}</option>{/each}
    </select>
  </div>
{/snippet}

<CollectionPanel label="Your skills" count={countText} compact toolbar={read && !skills.length ? undefined : toolbar}>
  {#if loading}
    <div class="reading"><Skeleton label="Reading your skills…" shape="rows" count={5} /></div>
  {:else if error}
    <div class="state" role="alert">
      <p>{error}</p>
      <button type="button" class="btn" onclick={onretry}>Try again</button>
    </div>
  {:else if !skills.length}
    <div class="state">
      <p>No skills yet: write down how you like something done, and your agents can follow it.</p>
      {#if canWrite}<button type="button" class="btn" onclick={onnew}>New skill</button>{/if}
    </div>
  {:else if !shown.length}
    <div class="state">
      <p>No skills match.</p>
      <button type="button" class="btn" onclick={() => { query = ''; prefs = { ...prefs, scope: 'all' } }}>Show all skills</button>
    </div>
  {:else}
    <ul>
      {#each shown as skill (skill.slug)}
        {@const line = standing(skill)}
        <li>
          <a class="skill" href={`/hosting?edit=${encodeURIComponent(skill.slug)}`} data-slug={skill.slug}>
            <div class="what">
              <h2>{skill.slug}</h2>
              <p>{skill.description}</p>
            </div>
            <div class="facts">
              <span class="state-of" class:published={skill.published}>{skill.published ? 'Published' : 'Draft'}</span>
              <span class="where" data-tone={line?.tone}>{#if line}<span aria-hidden="true">{MARKS[line.tone]}</span> {line.text}{/if}</span>
              <time datetime={new Date(skill.updatedAt).toISOString()} title={formatWhen(skill.updatedAt, timeZone, dateFormat)}><span class="vh">Updated </span>{updated(skill.updatedAt)}</time>
            </div>
          </a>
          {#if canWrite}<MoreMenu label={`More for ${skill.slug}`} items={[{ label: 'Edit', href: `/hosting?edit=${encodeURIComponent(skill.slug)}` }, ...menuFor(skill)]} />{/if}
        </li>
      {/each}
    </ul>
  {/if}
</CollectionPanel>

<style>
  .tools { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; }
  .search { position: relative; flex: 1 1 240px; }
  .search input { width: 100%; padding-left: 36px; }
  .search svg { position: absolute; left: 12px; top: 50%; width: 16px; height: 16px; transform: translateY(-50%); color: var(--muted); pointer-events: none; }
  .scopes { display: flex; align-items: center; flex-wrap: wrap; gap: 4px; }
  .scope { min-height: 36px; padding: 4px 10px; border: 0; border-radius: 8px; background: transparent; color: var(--muted); font: inherit; font-size: 0.875rem; cursor: pointer; }
  .scope:hover { color: var(--ink); }
  .scope[aria-pressed='true'] { background: var(--tint); color: var(--ink); font-weight: 600; }
  .scope small { margin-left: 5px; font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  @media (pointer: fine) { select { font-size: 0.875rem; } } /* a phone zooms into a field under 16 px */

  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; align-items: center; min-width: 0; padding-right: 12px; }
  li + li { border-top: 1px solid var(--line-soft); }
  li:hover { background: var(--line-soft); }
  /* The row's own hover is what ⋯ has elsewhere, so it goes one step further here. */
  li:hover :global(.more:hover) { background: var(--line); }
  li:last-child { border-radius: 0 0 11px 11px; }
  .skill { flex: 1; min-width: 0; padding: 12px 12px 12px 16px; color: var(--ink); text-decoration: none; }
  .skill:hover h2 { text-decoration: underline; text-underline-offset: 3px; }
  .skill:focus-visible { outline-offset: -2px; border-radius: 11px; }
  .what { min-width: 0; }
  h2 { margin: 0; font: 600 1.0625rem/1.3 var(--serif); letter-spacing: -0.01em; overflow-wrap: anywhere; }
  .what p { margin: 0; color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .facts { color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .facts > :not(:last-child, :empty)::after { content: ' · '; }
  .where[data-tone='bad'] { color: var(--bad); }
  /* Set widths, so the columns hold still while a filter or a search changes the rows. */
  @media (min-width: 1101px) {
    .skill, .facts { display: grid; align-items: center; gap: 16px; }
    .skill { grid-template-columns: minmax(0, 1fr) auto; }
    .facts { grid-template-columns: 110px 210px 110px; }
    .facts > :not(:last-child, :empty)::after { content: none; }
    .state-of { justify-self: start; padding: 2px 8px; border: 1px solid var(--line); border-radius: 6px; }
    .state-of.published { border-color: color-mix(in srgb, var(--good) 45%, var(--line)); color: var(--good); }
  }

  .reading, .state { padding: 16px; }
  .state { display: flex; align-items: center; flex-wrap: wrap; gap: 12px 16px; }
  .state p { margin: 0; overflow-wrap: anywhere; }

  /* In one line the parts are already set apart by dots. */
  @media (max-width: 1100px) { .where[data-tone='off'] > span { display: none; } }
  @media (max-width: 650px) {
    .search, select { flex: 1 0 100%; }
    .scope { padding-inline: 8px; }
  }
  @media (prefers-reduced-motion: no-preference) { .scope { transition: background-color 0.15s, color 0.15s; } }
  @media (pointer: coarse) { .scope { min-height: 44px; } }
</style>

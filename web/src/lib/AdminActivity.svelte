<script lang="ts">
  import CollectionPanel from './CollectionPanel.svelte'
  import Sentence from './Sentence.svelte'
  import type { Event as AuditEvent } from './api'
  import { EVENT_CATEGORIES, eventCategory, eventLabel, eventTitle, type EventCategory } from './events'
  import { elapsed } from './time'

  let { events }: { events: AuditEvent[] } = $props()

  let activitySearch = $state('')
  let activityScope = $state<'all' | EventCategory>('all')

  const activityCategories = new Map(EVENT_CATEGORIES.map((category) => [category.id, category.label]))
  const activitySearched = $derived.by(() => {
    const term = activitySearch.trim().toLowerCase()
    return events.filter((event) => {
      if (!term) return true
      const category = activityCategories.get(eventCategory(event)) ?? 'Account'
      const haystack = `${eventLabel(event)} ${event.actor ?? ''} ${event.source} ${event.action} ${event.detail ?? ''} ${category}`.toLowerCase()
      return term.split(/\s+/).every((word) => haystack.includes(word))
    })
  })
  const activityCounts = $derived.by(() => {
    const counts: Record<'all' | EventCategory, number> = { all: activitySearched.length, agents: 0, projects: 0, skills: 0, lists: 0, account: 0, admin: 0 }
    for (const event of activitySearched) counts[eventCategory(event)]++
    return counts
  })
  const activityRows = $derived(activitySearched.filter((event) => activityScope === 'all' || eventCategory(event) === activityScope))
  const activityCountLabel = $derived(activityCount(activityRows.length, events.length))

  function activityCount(shown: number, total: number): string {
    if (total === 0) return 'No events'
    if (shown === total) return `${total} ${total === 1 ? 'event' : 'events'}`
    return `${shown} of ${total} events`
  }

  function activityCategoryLabel(event: AuditEvent): string {
    return activityCategories.get(eventCategory(event)) ?? 'Account'
  }

  function clearActivityFilters() {
    activitySearch = ''
    activityScope = 'all'
  }
</script>

<CollectionPanel label="Recent activity" count={activityCountLabel}>
  {#snippet toolbar()}
    <div class="activity-toolbar">
      <label class="activity-search">Search activity
        <input type="search" bind:value={activitySearch} placeholder="What happened, who or area" />
      </label>
      <div class="activity-scopes" role="group" aria-label="Show activity">
        <button type="button" class="scope" aria-pressed={activityScope === 'all'} onclick={() => (activityScope = 'all')}>All<small>{activityCounts.all}</small></button>
        {#each EVENT_CATEGORIES as category}
          <button type="button" class="scope" aria-pressed={activityScope === category.id} onclick={() => (activityScope = category.id)}>{category.label}<small>{activityCounts[category.id]}</small></button>
        {/each}
      </div>
    </div>
    <p class="activity-note">The newest 100 events are kept here.</p>
  {/snippet}

  {#if events.length === 0}
    <div class="state-block">
      <h2>Nothing recorded yet.</h2>
      <p>Changes around this instance appear here.</p>
    </div>
  {:else if activityRows.length === 0}
    <div class="state-block">
      <h2>No event matches that search or area.</h2>
      <p>Try another search, or show every event.</p>
      <button type="button" class="btn" onclick={clearActivityFilters}>Clear filters</button>
    </div>
  {:else}
    <ul class="events">
      {#each activityRows as event (event.id)}
        <li title={eventTitle(event)}>
          <span class="event-main"><Sentence text={eventLabel(event)} /></span>
          <span class="event-meta"><span class="event-cat">{activityCategoryLabel(event)}</span><time datetime={new Date(event.at).toISOString()}>{elapsed(event.at)}</time></span>
        </li>
      {/each}
    </ul>
  {/if}
</CollectionPanel>

<style>
  .activity-toolbar { display: flex; align-items: flex-end; flex-wrap: wrap; gap: 12px 16px; }
  .activity-search { flex: 1 1 240px; display: grid; gap: 6px; color: var(--muted); font-size: 0.875rem; }
  .activity-search input { width: 100%; }
  .activity-scopes { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
  .activity-note { margin: 10px 0 0; color: var(--muted); font-size: 0.875rem; }
  .events { list-style: none; margin: 0; padding: 0; display: grid; }
  .events li { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: start; gap: 12px; padding: 12px 2px; border-top: 1px solid var(--line-soft); color: var(--ink); font-size: 0.875rem; }
  .events li:first-child { border-top: 0; }
  .event-main { min-width: 0; overflow-wrap: anywhere; line-height: 1.45; }
  .event-meta { display: flex; align-items: center; gap: 8px; color: var(--muted); font-size: 0.875rem; }
  .event-cat { padding: 1px 7px; border: 1px solid var(--line); border-radius: 6px; white-space: nowrap; }
  .events time { font-variant-numeric: tabular-nums; white-space: nowrap; }
  .scope { min-height: 36px; padding: 5px 10px; border: 1px solid var(--line); border-radius: 8px; background: transparent; color: var(--muted); font: inherit; font-size: 0.875rem; cursor: pointer; }
  .scope:hover { border-color: var(--muted); color: var(--ink); }
  .scope[aria-pressed='true'] { background: var(--tint); border-color: var(--accent); color: var(--ink); font-weight: 600; }
  .scope small { margin-left: 5px; font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .state-block { padding: 24px 0 16px; max-width: 58ch; }
  .state-block h2 { font: 500 1.25rem/1.2 var(--serif); letter-spacing: -0.02em; margin: 0; }
  .state-block p { margin: 6px 0 12px; color: var(--muted); }
  @media (max-width: 650px) { .activity-search { flex-basis: 100%; } .events li { grid-template-columns: 1fr; gap: 4px; } .event-meta { justify-content: flex-start; } }
  @media (pointer: coarse) { .scope, .activity-search input { min-height: 44px; } }
  @media (prefers-reduced-motion: no-preference) { .scope { transition: background-color 0.15s, border-color 0.15s, color 0.15s; } }
</style>

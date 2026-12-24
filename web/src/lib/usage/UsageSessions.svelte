<script lang="ts">
  import { MediaQuery } from 'svelte/reactivity'
  import { modelLabel } from '../models'
  import { formatWhen } from '../time'
  import { contextLeftText, sessionHref, sessionTitle, sortRows, tokens, type UsageColumn, type UsageSession, type UsageSort } from '../usage'
  import SortHead from './SortHead.svelte'
  import SortMenu from './SortMenu.svelte'

  // The sessions behind the period's figures, or behind the row chosen above.
  let { sessions, listed, more, only, nameOf, timeZone, dateFormat, onclear }: {
    sessions: UsageSession[]
    /** How many the controller sent, before `only`. */
    listed: number
    /** The controller cut its list. */
    more: boolean
    /** The row chosen above, whose sessions these are. */
    only: { by: string; name: string } | null
    nameOf: (tool: string) => string
    timeZone: string
    dateFormat: string
    onclear: () => void
  } = $props()

  const columns: UsageColumn[] = [
    { key: 'title', label: 'Session', kind: 'text' }, { key: 'agent', label: 'Latest agent', kind: 'text' }, { key: 'model', label: 'Latest model', kind: 'text' }, { key: 'machine', label: 'Machine', kind: 'text' },
    { key: 'tokens', label: 'Tokens', kind: 'number' }, { key: 'context', label: 'Context left', kind: 'number' }, { key: 'last', label: 'Last activity', kind: 'date' },
  ]
  // Seven columns need more room than the four above.
  const narrow = new MediaQuery('max-width: 959px')
  // A long list is folded: it stands above the last section of the page.
  const FOLD = 20
  let sort = $state<UsageSort>({ key: 'last', desc: true })
  let all = $state(false)
  const title = (row: UsageSession) => sessionTitle(row, nameOf(row.tool))
  const sorted = $derived(sortRows(sessions, row => ({
    title: title(row), agent: nameOf(row.tool), model: modelLabel(row.model), machine: row.host, tokens: row.input + row.output,
    context: row.contextSize > 0 ? 1 - Math.min(1, row.contextUsed / row.contextSize) : null, last: row.lastAt,
  })[sort.key] ?? null, sort.desc))
  const shown = $derived(all ? sorted : sorted.slice(0, FOLD))
</script>

{#snippet name(row: UsageSession)}
  {@const href = sessionHref(row)}
  {#if href}<a {href}>{title(row)}</a>{:else}<span>{title(row)}</span>{/if}
  {#if row.factory}<span class="mark">Factory</span>{/if}
{/snippet}

<section class="reported" data-usage-sessions aria-labelledby="usage-sessions">
  <div class="head">
    <h2 id="usage-sessions" tabindex="-1">Sessions in this period</h2>
    {#if narrow.current && sessions.length > 1}<SortMenu {columns} bind:sort />{/if}
  </div>
  {#if only}
    <div class="only">
      <button type="button" class="chip" aria-label={`Latest ${only.by}: ${only.name}, show every session`} onclick={onclear}>Latest {only.by}: {only.name} <span>✕</span></button>
      <p class="detail">A session that changed {only.by} counts under each one above, and only its last one here.</p>
    </div>
  {/if}
  {#if !sessions.length}
    <div class="panel"><p class="line">{only ? `No session listed here has ${only.name} as its latest ${only.by}.` : 'No session reported tokens in this period.'}</p></div>
  {:else if narrow.current}
    <ul class="panel cards" aria-labelledby="usage-sessions">
      {#each shown as row (row.id)}
        <li data-session={row.id}>
          <p class="title">{@render name(row)}</p>
          {#if row.archived}<p class="detail">Removed from history</p>{/if}
          <p class="detail">{nameOf(row.tool)}{row.model ? ` · ${modelLabel(row.model)}` : ''}{row.host ? ` · ${row.host}` : ''}</p>
          <dl>
            <div><dt>Tokens</dt><dd>{tokens(row.input + row.output)}</dd></div>
            <div><dt>Context</dt><dd>{contextLeftText(row) || '—'}</dd></div>
            <div><dt>Last activity</dt><dd>{formatWhen(row.lastAt, timeZone, dateFormat)}</dd></div>
          </dl>
        </li>
      {/each}
    </ul>
  {:else}
    <div class="panel table-wrap">
      <table aria-labelledby="usage-sessions">
        <thead><tr>{#each columns as column (column.key)}<SortHead {column} bind:sort />{/each}</tr></thead>
        <tbody>
          {#each shown as row (row.id)}
            <tr data-session={row.id}>
              <th scope="row" class="title">{@render name(row)}{#if row.archived}<span class="removed">removed from history</span>{/if}</th>
              <td>{nameOf(row.tool)}</td>
              <td class="model">{modelLabel(row.model) || '—'}</td>
              <td class="host">{row.host || '—'}</td>
              <td class="num">{tokens(row.input + row.output)}</td>
              <td class="num">{contextLeftText(row) || '—'}</td>
              <td class="when">{formatWhen(row.lastAt, timeZone, dateFormat)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
  {#if sorted.length > FOLD}<button type="button" class="btn fold" aria-expanded={all} onclick={() => (all = !all)}>{all ? `Show ${FOLD} sessions` : `Show all ${sorted.length} sessions`}</button>{/if}
  {#if more}<p class="detail more">{only ? 'These are from' : 'Showing'} the latest {listed} sessions; more reported tokens in this period.</p>{/if}
</section>

<style>
  .only { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 14px; margin: 0 0 12px; }
  .chip { display: inline-flex; align-items: center; gap: 8px; min-height: 36px; padding: 4px 14px; border: 1px solid var(--accent); border-radius: 999px; background: var(--tint); color: var(--ink); font: 500 14px/1.3 var(--sans); text-align: left; overflow-wrap: anywhere; cursor: pointer; }
  .chip:hover { border-color: var(--ink); }
  /* In a table row the link reaches into the cell's own padding. */
  @media (pointer: coarse) { .chip { min-height: 44px; } th.title a { display: inline-block; margin: -12px 0; padding: 12px 0; } }
  .title { min-width: 9rem; overflow-wrap: anywhere; font-weight: 500; }
  .title a { color: var(--ink); text-decoration: underline; text-decoration-color: var(--line-strong); text-underline-offset: 3px; }
  .title a:hover { text-decoration-color: currentColor; }
  .title a:focus-visible { border-radius: 3px; }
  .mark { display: inline-block; margin-left: 6px; padding: 0 7px; border: 1px solid var(--line); border-radius: 999px; color: var(--muted); font-size: 14px; line-height: 20px; vertical-align: 1px; }
  .removed { display: block; color: var(--muted); font-weight: 400; }
  .model { color: var(--muted); }
  .model, .host { overflow-wrap: anywhere; }
  .when { min-width: 7rem; color: var(--muted); text-wrap: balance; }
  .cards dl { grid-template-columns: repeat(2, minmax(56px, 1fr)) minmax(0, 2.4fr); }
  .cards dd { text-wrap: balance; }
  .cards .title { margin: 0; min-width: 0; }
  .cards .title a { display: inline-flex; align-items: center; min-height: 44px; }
  .fold, .more { margin-top: 12px; }
</style>

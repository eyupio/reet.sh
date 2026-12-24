<script lang="ts">
  import { MediaQuery } from 'svelte/reactivity'
  import AgentMark from '../AgentMark.svelte'
  import Skeleton from '../Skeleton.svelte'
  import { GROUPINGS, sameWhy, shareText, sortRows, tokens, whyNoTokens, type UsageAnswer, type UsageColumn, type UsageGroupBy, type UsageRow, type UsageSort } from '../usage'
  import SortHead from './SortHead.svelte'
  import SortMenu from './SortMenu.svelte'
  import TryAgain from './TryAgain.svelte'

  // Where the period's tokens went: by agent, model, machine or project. Choosing a row shows its sessions.
  let { answer, rows, by, chosen, reading, loading, failed, onby, onchoose, onretry }: {
    answer: UsageAnswer
    rows: UsageRow[]
    by: UsageGroupBy
    /** The key of the row whose sessions are shown. */
    chosen: string | null
    /** The answer is still for another grouping: `rows` says nothing about this one yet. */
    reading: boolean
    /** A read the person asked for is out. */
    loading: boolean
    /** And could not be read. The page's own refresh can have failed before this grouping was asked for. */
    failed: boolean
    onby: (by: UsageGroupBy) => void
    onchoose: (key: string) => void
    onretry: () => void
  } = $props()

  const narrow = new MediaQuery('max-width: 699px')
  const what = $derived(GROUPINGS.find(g => g.id === by)!.label)
  // An agent's row counts its sessions; the server counts reports for the rest.
  const counted = $derived(by === 'agent' ? 'Sessions' : 'Reports')
  const costs = $derived(rows.some(row => row.cost))
  const priced = $derived(rows.some(row => row.micros !== null))
  const columns = $derived<UsageColumn[]>([
    { key: 'name', label: what, kind: 'text' }, { key: 'tokens', label: 'Tokens', kind: 'number' }, { key: 'share', label: 'Share', kind: 'number' },
    { key: 'count', label: counted, kind: 'number' }, ...(priced ? [{ key: 'cost', label: 'Cost', kind: 'number' } as const] : []),
  ])
  const FIRST: UsageSort = { key: 'tokens', desc: true }
  let asked = $state<UsageSort>(FIRST)
  // Amounts of two currencies can't be put in order, so cost stops being a way to sort when a second one arrives.
  const sort = $derived(columns.some(column => column.key === asked.key) ? asked : FIRST)
  const shown = $derived(sortRows(rows, row => ({ name: row.name, tokens: row.tokens, share: row.share, count: row.count, cost: row.micros })[sort.key] ?? null, sort.desc))
  const without = $derived(by === 'agent' ? sameWhy(answer.agents.map(agent => ({ tool: agent.tool, name: agent.name, why: whyNoTokens(agent) })).filter(agent => agent.why)) : [])
</script>

{#snippet name(row: UsageRow)}
  <button type="button" class="pick" aria-pressed={chosen === row.key} onclick={() => onchoose(row.key)}>{#if by === 'agent'}<AgentMark tool={row.key} size={18} />{/if}<span>{row.name}</span></button>
  <p class="detail">{row.detail}</p>
  {#if row.note}<p class="detail" data-retired>{row.note}</p>{/if}
{/snippet}
{#snippet bar(row: UsageRow)}<span class="meter" aria-hidden="true"><span style:width={row.tokens ? `max(3px, ${100 * row.share}%)` : '0'}></span></span>{/snippet}
{#snippet cost(row: UsageRow)}{#if row.cost}<span data-cost>{row.cost}</span>{:else}<span class="muted">not reported</span>{/if}{/snippet}

<section data-usage-where aria-labelledby="usage-where">
  <div class="head">
    <h2 id="usage-where" tabindex="-1">Where it went</h2>
    {#if narrow.current && rows.length > 1}<SortMenu {columns} bind:sort={() => sort, next => (asked = next)} />{/if}
  </div>
  <div class="panel">
    <div class="tools">
      <div class="groups" role="group" aria-label="Group by">
        {#each GROUPINGS as choice (choice.id)}
          <button type="button" aria-pressed={by === choice.id} onclick={() => onby(choice.id)}>{choice.label}</button>
        {/each}
      </div>
      {#if rows.length}<p class="detail">{costs ? 'Cost is what each agent reported. ' : ''}Choose a row to see the sessions that used it last.</p>{/if}
    </div>
    {#if reading && failed && !loading}
      <div class="line" role="alert"><p class="bad">Usage by {by} could not be read.</p><TryAgain to="usage-where" {onretry} /></div>
    {:else if reading}
      <div class="waiting"><Skeleton label={`Reading usage by ${by}…`} shape="rows" count={3} /></div>
    {:else if !rows.length}
      <p class="line">No tokens were reported in this period.</p>
    {:else if narrow.current}
      <ul class="cards" aria-labelledby="usage-where">
        {#each shown as row (row.key)}
          <li class:chosen={chosen === row.key} data-usage-row={row.key}>
            {@render name(row)}
            <dl>
              <div><dt>Tokens</dt><dd data-figure>{tokens(row.tokens)}</dd></div>
              <div><dt>Share</dt><dd>{shareText(row.share)}</dd></div>
              <div><dt>{counted}</dt><dd>{row.count.toLocaleString('en-GB')}</dd></div>
              {#if costs}<div><dt>Cost</dt><dd>{@render cost(row)}</dd></div>{/if}
            </dl>
            {@render bar(row)}
          </li>
        {/each}
      </ul>
    {:else}
      <div class="table-wrap">
        <table aria-labelledby="usage-where">
          <thead>
            <tr>
              {#each columns as column (column.key)}<SortHead {column} bind:sort={() => sort, next => (asked = next)} />{/each}
              {#if costs && !priced}<th scope="col" class="num">Cost</th>{/if}
            </tr>
          </thead>
          <tbody>
            {#each shown as row (row.key)}
              <tr class:chosen={chosen === row.key} data-usage-row={row.key}>
                <th scope="row">{@render name(row)}</th>
                <td class="num" data-figure>{tokens(row.tokens)}</td>
                <td class="num share"><span>{shareText(row.share)}</span>{@render bar(row)}</td>
                <td class="num">{row.count.toLocaleString('en-GB')}</td>
                {#if costs}<td class="num cost">{@render cost(row)}</td>{/if}
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
    {#if without.length}
      <ul class="reasons" aria-label="Agents with no reported tokens">
        {#each without as line (line.why)}<li data-usage-quiet={line.tools}>{#if line.names}<strong>{line.names}</strong>{/if}<span>{line.why}</span></li>{/each}
      </ul>
    {/if}
  </div>
</section>

<style>
  .tools { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; padding: 10px 16px; border-bottom: 1px solid var(--line-soft); }
  .groups { display: flex; flex-wrap: wrap; gap: 2px; }
  .groups button { min-height: 36px; padding: 0 12px; border: 0; border-radius: 8px; background: none; color: var(--muted); font: 500 14px/1 var(--sans); cursor: pointer; }
  .groups button:hover { color: var(--ink); background: var(--line-soft); }
  .groups button[aria-pressed=true] { background: var(--tint); color: var(--ink); font-weight: 600; }
  @media (pointer: coarse) { .groups button { min-height: 44px; } }
  .waiting { padding: 12px 16px 16px; }

  /* The name's button covers its row, so the whole of it is pressed. */
  tbody tr, .cards li { position: relative; }
  tbody tr:hover, .cards li:hover { background: var(--line-soft); }
  tbody tr.chosen, .cards li.chosen { background: var(--tint); }
  .pick { display: flex; align-items: center; gap: 8px; min-width: 0; padding: 0; border: 0; background: none; color: var(--ink); font: 600 14px/1.5 var(--sans); text-align: left; overflow-wrap: anywhere; cursor: pointer; }
  .pick > span:last-child { min-width: 0; }
  .pick::after { content: ''; position: absolute; inset: 0; }
  .pick:focus-visible { outline: 0; }
  .pick:focus-visible::after { outline: 2px solid var(--focus); outline-offset: -2px; }
  tbody th { width: 46%; }
  tbody td { vertical-align: middle; }
  .share > span:first-child { display: inline-block; min-width: 4ch; }
  .share .meter { display: inline-block; width: 96px; margin-left: 12px; vertical-align: middle; }
  .meter > span { background: var(--accent-text); }
  .cost { white-space: normal; }
  .cards dl { grid-template-columns: repeat(3, minmax(0, 1fr)) minmax(0, 1.4fr); }
  @media (max-width: 360px) { .cards dl { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  .cards .meter { margin-top: 10px; }
  .cards .pick { min-height: 44px; }
</style>

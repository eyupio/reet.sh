<script lang="ts">
  import type { FilesystemStatus } from './api'
  import { age, bytes, value } from './health'

  let { title, rows, scope, current, seenAt, now }: {
    title: string; rows: FilesystemStatus[]; scope: 'host' | 'container'; current: boolean; seenAt?: number; now: number;
  } = $props()

  function location(row: FilesystemStatus): string {
    return [row.home && 'Home', row.data && 'Reet data', row.projects && 'Projects', row.worktrees && 'Worktrees'].filter(Boolean).join(' · ')
  }
  const ranked = $derived([...rows].sort((a,b) =>
    rank(b) - rank(a) || (value(a.bytes.availableBytes) ?? Infinity) - (value(b.bytes.availableBytes) ?? Infinity)))
  function rank(row: FilesystemStatus): number {
    return row.pressure === 'critical' ? 2 : row.pressure === 'low' ? 1 : 0
  }
  const worst = $derived(ranked[0])
  const state = $derived(!worst ? 'Not reported' : !current ? 'Last known' : rank(worst) === 2 ? 'Critical' : rank(worst) === 1 ? 'Low space' : '')
  const showInodePressure = $derived.by(() => {
    const free = value(worst?.inodes?.availableBytes), total = value(worst?.inodes?.totalBytes)
    return current && !!worst && rank(worst) > 0 && free !== null && total !== null && total > 0 && free / total <= .12
  })
  function inodeText(row: FilesystemStatus): string {
    const free = value(row.inodes?.availableBytes), total = value(row.inodes?.totalBytes)
    if (free === null || total === null || total === 0) return 'Inodes not reported'
    if (!free) return 'No inodes free'
    return `${free.toLocaleString()} inodes free (${free / total < .01 ? '<1' : Math.round(100 * free / total)}%)`
  }
</script>

<details class="storage" data-level={state}>
  <summary>
    <strong>{title}</strong>
    {#if state}<span class="state">{state}</span>{/if}
    {#if worst}<span class="summary-value">{location(worst)} · {showInodePressure ? inodeText(worst) : bytes(value(worst.bytes.availableBytes)) + ' free'}</span>{/if}
    {#if scope === 'container'}<span class="scope">Container view</span>{/if}
  </summary>
  {#if rows.length}
    <p class="seen">{current ? 'Measured' : 'Last measured'} {age(seenAt, now)}{scope === 'container' ? ' · Filesystems visible inside this container' : ''}</p>
    <ul>
      {#each ranked as row (row.id)}
        <li>
          <div class="name"><strong>{location(row)}</strong>
            {#if current && rank(row)}<span class:critical={rank(row) === 2}>{rank(row) === 2 ? 'Critical' : 'Low space'}</span>{/if}
          </div>
          {#if row.path}<div class="path">{row.path}</div>{/if}
          <div class="numbers">{bytes(value(row.bytes.availableBytes))} free of {bytes(value(row.bytes.totalBytes))} · {inodeText(row)}</div>
          {#if current && row.growthSince && row.growthBytes !== undefined && Math.abs(row.growthBytes) >= 1048576}
            <div class="numbers">Free space {row.growthBytes > 0 ? 'down' : 'up'} {bytes(Math.abs(row.growthBytes))} · {age(row.growthSince, now)}</div>
          {/if}
        </li>
      {/each}
    </ul>
  {:else}
    <p class="seen">No filesystem details were reported. The connector may need an update or may not be able to read these filesystems.</p>
  {/if}
</details>

<style>
  .storage { border-top: 1px solid var(--line-soft); padding: 2px 0; margin: 6px 0; min-width: 0; }
  summary { cursor: pointer; min-height: 38px; padding: 9px 3px; color: var(--ink); overflow-wrap: anywhere; }
  summary strong, summary span { margin-right: 9px; }
  .summary-value, .scope, .seen, .numbers, .path { color: var(--muted); }
  .state { font-weight: 600; }
  [data-level="Low space"] .state, .name span { color: var(--warn); }
  [data-level="Critical"] .state, .name .critical { color: var(--bad); }
  .seen { margin: 2px 3px 8px; }
  ul { margin: 0; padding: 0; list-style: none; }
  li { border-top: 1px solid var(--line-soft); padding: 9px 3px; overflow-wrap: anywhere; }
  .name { display: flex; flex-wrap: wrap; gap: 4px 10px; }
  .numbers { font-variant-numeric: tabular-nums; }
  .path { font-family: var(--mono); }
  @media (pointer: coarse) { summary { min-height: 44px; } }
</style>

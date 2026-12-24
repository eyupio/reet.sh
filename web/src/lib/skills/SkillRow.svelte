<script lang="ts">
  import type { ListRef, SkillRow } from '../api'
  import SplitDetail from '../SplitDetail.svelte'
  import SkillDetail from './SkillDetail.svelte'
  import { canCopyWithout, healthLine, sourceLabel } from './skillsPage'

  // One skill on the Skills page, collapsed: its name, where it came from, its tags, where it stands on the machines,
  // and Archive or Restore beside Delete. Each action button carries data-act, which the page moves focus to when a row
  // leaves the list. Pressing the row opens it (`open`): its detail is beside the list on a wide screen, else under the
  // row. `busy` names the action on its way, so its button says so and neither action is sent twice.
  let { row, place = row.id, selecting, selected, open, machines, canWrite, accounts = false, busy = '', tagNames = [], onarchive, onrestore, ondelete, onselect, onopen, onretry, onlike, onnotes, ontag, onlist, onpublish, onuseversion, onoriginal, onputback, onerror }: {
    row: SkillRow
    /** Names this row in the list: a skill grouped under two tags has two. */
    place?: string
    selecting: boolean
    selected: boolean
    open: boolean
    /** How many machines follow the library, for the action hints. */
    machines: number
    canWrite: boolean
    accounts?: boolean
    busy?: '' | 'archive' | 'restore' | 'delete'
    /** Every tag the library uses, offered when the opened row adds one. */
    tagNames?: string[]
    onarchive: (row: SkillRow) => void
    onrestore: (row: SkillRow) => void
    ondelete: (row: SkillRow) => void
    onselect: (row: SkillRow, selected: boolean) => void
    onopen: (row: SkillRow) => void
    onretry: (row: SkillRow, withoutBlocked?: boolean) => void
    onlike: (row: SkillRow) => void
    /** The opened row's writes: each resolves once saved and rejects with why it wasn't. */
    onnotes: (row: SkillRow, notes: string) => Promise<void>
    ontag: (row: SkillRow, name: string) => Promise<void>
    onlist: (row: SkillRow, list: ListRef) => Promise<void>
    onpublish: (row: SkillRow, isPublic: boolean) => Promise<void>
    onuseversion: (row: SkillRow) => Promise<void>
    onoriginal: (row: SkillRow, digest: string, revision: string) => Promise<void>
    onputback?: (row: SkillRow, publicProblem: string | undefined) => void
    onerror: (e: unknown) => void
  } = $props()

  const line = $derived(healthLine(row.health, row.status))
  const detailId = $derived(`skill-detail-${row.id}`)
  const source = $derived(sourceLabel(row))
  const note = $derived(row.upgradedFrom === 'parked' ? 'was Parked' : row.upgradedFrom === 'removed' ? 'removed before the upgrade' : '')
  const machinesWord = $derived(machines === 1 ? 'the machine that follows your library' : `the ${machines} machines that follow your library`)
</script>

<li class="row" class:sel={selected} class:open data-skill={row.id}>
  <div class="line">
    <div class="who">
      <div class="title">
        {#if selecting}
          <!-- The label is the target a finger presses: 44 px around the box. -->
          <label class="pick"><input type="checkbox" class="check" checked={selected} aria-label={`Select ${row.name}`} onchange={e => onselect(row, e.currentTarget.checked)} /></label>
        {/if}
        <button type="button" class="name" data-row={place} aria-expanded={open} aria-controls={open ? detailId : undefined} onclick={() => onopen(row)}>{row.name}</button>
        {#if source}<span class="src">{source}</span>{/if}
        {#if note}<span class="note">{note}</span>{/if}
      </div>
      {#if row.description}<p class="desc">{row.description}</p>{/if}
    </div>
    {#if row.tags.length}
      <ul class="tags" aria-label={`Tags on ${row.name}`}>
        {#each row.tags as tag (tag.id)}<li>{tag.name}</li>{/each}
      </ul>
    {:else}
      <span class="tags" aria-hidden="true"></span>
    {/if}
    <div class="where">
      <p class="health" data-tone={line.tone}><span class="dot" aria-hidden="true"></span><span>{line.text}</span></p>
      {#if line.retry && canWrite}<button type="button" class="retry" aria-label={`Retry ${row.name}`} onclick={() => onretry(row)}>Retry</button>{/if}
      {#if line.retry && canWrite && canCopyWithout(row.health)}<button type="button" class="retry" aria-label={`Copy ${row.name} without that file`} onclick={() => onretry(row, true)}>Copy without it</button>{/if}
    </div>
    {#if canWrite && row.shelfId}
      <button type="button" class="heart" class:on={row.liked} aria-pressed={row.liked} aria-label={`Like ${row.name}`} onclick={() => onlike(row)}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" aria-hidden="true"><path d="M12 20s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.6-7 10-7 10z"></path></svg>
      </button>
    {:else if row.liked}
      <span class="heart on" role="img" aria-label="Liked"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" aria-hidden="true"><path d="M12 20s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.6-7 10-7 10z"></path></svg></span>
    {:else}
      <span class="heart" aria-hidden="true"></span>
    {/if}
    {#if canWrite}
      <div class="acts">
        {#if row.status === 'active'}
          <button type="button" class="btn" data-act="archive" aria-label={`Archive ${row.name}`} title={machines ? `Take it off ${machinesWord} and keep it here` : 'Keep it here, off your machines'} aria-busy={busy === 'archive'} aria-disabled={!!busy} onclick={() => busy || onarchive(row)}>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true"><rect x="3" y="4" width="18" height="5" rx="1"></rect><path d="M5 9v10a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9M10 13h4"></path></svg><span class="lbl">Archive</span>
          </button>
        {:else}
          <button type="button" class="btn" data-act="restore" aria-label={`Restore ${row.name}`} title={machines ? `Put it back on ${machinesWord}` : 'Make it Active again'} aria-busy={busy === 'restore'} aria-disabled={!!busy} onclick={() => busy || onrestore(row)}>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true"><path d="M9 14l-5-5 5-5M4 9h10a6 6 0 0 1 0 12h-3"></path></svg><span class="lbl">Restore</span>
          </button>
        {/if}
        <button type="button" class="btn danger" data-act="delete" aria-label={`Delete ${row.name}`} aria-busy={busy === 'delete'} aria-disabled={!!busy} onclick={() => busy || ondelete(row)}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true"><path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13"></path></svg><span class="lbl">Delete</span>
        </button>
      </div>
    {/if}
  </div>
  {#if open}
    <SplitDetail id={detailId} title={row.name} onclose={() => onopen(row)}>
    {#if canWrite}
      <!-- Only beside the list: under its row a detail has the row's own two buttons right above it. -->
      <div class="panel-acts" data-floating-clearance="avoid">
        {#if row.status === 'active'}<button type="button" class="btn" aria-busy={busy === 'archive'} aria-disabled={!!busy} onclick={() => busy || onarchive(row)}>Archive</button>
        {:else}<button type="button" class="btn" aria-busy={busy === 'restore'} aria-disabled={!!busy} onclick={() => busy || onrestore(row)}>Restore</button>{/if}
        <button type="button" class="btn danger" aria-busy={busy === 'delete'} aria-disabled={!!busy} onclick={() => busy || ondelete(row)}>Delete</button>
      </div>
    {/if}
    <SkillDetail {row} {canWrite} {accounts} {machines} {tagNames} {onlike} {onnotes} {ontag} {onlist} {onpublish} {onuseversion} {onoriginal} {onputback} {onerror} />
    </SplitDetail>
  {/if}
</li>

<style>
  .row { border-top: 1px solid var(--line-soft); scroll-margin: 96px 0 120px; }
  .row:first-child { border-top: 0; border-top-left-radius: 11px; border-top-right-radius: 11px; }
  .row:last-child { border-bottom-left-radius: 11px; border-bottom-right-radius: 11px; }
  .row.sel { background: var(--accent-wash); }
  .row.open { background: var(--bg-sunk); }
  /* The whole line opens the skill: its name's button covers it, and the line's own controls sit above that. */
  .line {
    position: relative; display: grid; align-items: center; gap: 8px 14px; min-height: 64px; padding: 9px 10px 9px 18px; border-radius: inherit;
    grid-template-columns: minmax(0, 1fr) 150px minmax(170px, 220px) auto auto;
    grid-template-areas: 'who tags where heart acts';
  }
  .line:has(.name:hover) { background: color-mix(in srgb, var(--bg-sunk) 60%, transparent); }
  .who { grid-area: who; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .title { display: flex; align-items: baseline; gap: 10px; min-width: 0; }
  .pick { position: relative; z-index: 1; align-self: center; display: inline-flex; align-items: center; justify-content: center; flex: none; min-width: 44px; min-height: 44px; margin: -10px -8px -10px -12px; cursor: pointer; }
  .check { width: 18px; height: 18px; margin: 0; }
  .name {
    padding: 0; border: 0; background: transparent; color: var(--ink); cursor: pointer; text-align: left;
    font: 600 1.125rem/1.3 var(--serif); letter-spacing: -0.01em; overflow-wrap: anywhere; min-width: 44px;
  }
  .name::after { content: ''; position: absolute; inset: 0; border-radius: inherit; }
  .name:focus-visible { outline: none; }
  .name:focus-visible::after { outline: 2px solid var(--focus); outline-offset: -2px; border-radius: 8px; }
  .open .name { color: var(--accent-text); }
  .src { flex: 0 1000 auto; min-width: 0; overflow: hidden; color: var(--muted); font: 0.875rem/1.4 var(--mono); text-overflow: ellipsis; white-space: nowrap; }
  .note { flex: none; padding: 2px 8px; border-radius: 999px; background: var(--tint); color: var(--warn); font-size: 0.875rem; }
  .desc { margin: 0; color: var(--muted); font-size: 0.875rem; line-height: 1.45; display: -webkit-box; -webkit-line-clamp: 1; line-clamp: 1; -webkit-box-orient: vertical; overflow: hidden; overflow-wrap: anywhere; }
  .tags { grid-area: tags; display: flex; flex-wrap: wrap; gap: 6px; margin: 0; padding: 0; list-style: none; min-width: 0; }
  .tags li { padding: 3px 8px; border-radius: 6px; background: var(--bg-sunk); color: var(--ink-soft); font: 0.875rem/1.3 var(--mono); overflow-wrap: anywhere; }
  .open .tags li { background: var(--card); }
  .where { grid-area: where; display: flex; align-items: center; gap: 4px; flex-wrap: wrap; min-width: 0; }
  .health { margin: 0; display: inline-flex; align-items: center; gap: 8px; font-size: 0.875rem; font-weight: 500; line-height: 1.35; min-width: 0; overflow-wrap: anywhere; }
  /* Healthy is the usual state, so it reads quietly and only a green dot marks it; colour is kept for what needs a look. */
  .health[data-tone='ok'] { color: var(--muted); }
  .health[data-tone='ok'] .dot { background: var(--good); }
  .health[data-tone='work'] { color: var(--info); }
  .health[data-tone='bad'] { color: var(--bad); }
  .health[data-tone='off'] { color: var(--muted); }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: currentColor; flex: none; }
  .retry {
    position: relative; z-index: 1; min-height: 40px; min-width: 44px; padding: 0 6px; border: 0; background: transparent; cursor: pointer;
    color: var(--accent-text); font-weight: 600; font-size: 0.875rem; text-decoration: underline; text-underline-offset: 3px;
  }
  .heart { grid-area: heart; position: relative; z-index: 1; width: 40px; height: 40px; display: inline-flex; align-items: center; justify-content: center; border: 0; border-radius: 8px; background: transparent; color: var(--muted); cursor: pointer; }
  .heart svg { width: 20px; height: 20px; }
  span.heart { cursor: default; }
  .heart.on { color: var(--heart); }
  .heart.on svg { fill: currentColor; }
  button.heart:hover { background: var(--card); }
  /* The two actions are icons on the row, named by their tooltip and for screen readers; the panel has them in words. */
  .acts { grid-area: acts; position: relative; z-index: 1; display: flex; gap: 2px; }
  .acts .btn { min-width: 40px; min-height: 40px; padding: 0; justify-content: center; border-color: transparent; background: none; color: var(--muted); }
  .acts .btn:hover { border-color: var(--line-strong); background: var(--card); color: var(--ink); }
  .acts .btn svg { width: 18px; height: 18px; flex: none; }
  .acts .danger:hover, .acts .danger:focus-visible { color: var(--bad); }
  .lbl { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .btn[aria-disabled='true'] { opacity: 0.6; cursor: progress; }
  /* The ring that says a change is on its way takes the icon's place. */
  .acts .btn[aria-busy='true'] svg { display: none; }
  .panel-acts { display: none; }
  @media (prefers-reduced-motion: no-preference) {
    .row { transition: background-color 0.15s; }
    .health[data-tone='work'] .dot { animation: pulse 1.3s ease-in-out infinite; }
    @keyframes pulse { 50% { opacity: 0.25; } }
  }
  :global(.compact) .line { min-height: 48px; padding-block: 3px; }
  :global(.compact) .desc { display: none; }
  @media (min-width: 1200px) {
    .panel-acts { display: flex; gap: 8px; padding: 4px 20px 16px; }
    .panel-acts .btn { min-height: 44px; padding: 0 14px; }
    .panel-acts .danger { color: var(--bad); }
  }
  /* Beside its panel on a laptop, and on a narrower screen, the tags leave the row; they are in the opened skill. */
  @media (min-width: 1200px) and (max-width: 1360px) {
    :global(.split:has(.split-detail)) .line { grid-template-columns: minmax(0, 1fr) minmax(150px, 180px) auto auto; grid-template-areas: 'who where heart acts'; }
    :global(.split:has(.split-detail)) .tags { display: none; }
  }
  @media (max-width: 1000px) {
    .line { grid-template-columns: minmax(0, 1fr) minmax(150px, 200px) auto auto; grid-template-areas: 'who where heart acts'; }
    .tags { display: none; }
  }
  @media (pointer: coarse) {
    .name { margin-block: -11px; padding-block: 11px; }
    .heart { width: 44px; height: 44px; }
    .acts .btn { min-width: 44px; min-height: 44px; }
    .retry { min-height: 44px; }
  }
  /* A phone: the name, the heart and the two actions on one line, then where it stands. */
  @media (max-width: 700px) {
    .line { grid-template-columns: minmax(0, 1fr) auto auto; grid-template-areas: 'who heart acts' 'where where where'; gap: 0 4px; padding: 6px 6px 8px 16px; }
    .src, .desc { display: none; }
    .where { margin-top: -4px; }
    :global(.compact) .line { padding-block: 2px 4px; }
  }
</style>

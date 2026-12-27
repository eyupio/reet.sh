<script lang="ts">
  import DeskMenu from '../desks/DeskMenu.svelte'
  import type { TerminalSession } from './api'
  import type { MachineRow } from './machineRows'
  import TerminalIcon from './TerminalIcon.svelte'

  // Your machines, first in the side panel of Sessions and of a desk: a press opens a shell there, and a machine that
  // cannot take one says why instead. The plain shells left running on a machine stand under it. As a rail (`mini`) each
  // machine is its first two letters.
  let { rows, starting, off = '', mini = false, current = '', onshell, onsplit, onfolder, onagent, onopen, onrefused }: {
    rows: MachineRow[]
    /** Machines with a shell on its way: pressing again starts nothing. */
    starting: ReadonlySet<string>
    /** Why nothing can be started here at all (a template), or ''. */
    off?: string
    mini?: boolean
    /** The shell on screen, marked in the list. */
    current?: string
    onshell: (agentId: string) => void
    /** Splits the focused pane with a shell on the machine; absent where there is no pane to split. */
    onsplit?: (agentId: string) => void
    /** Opens the full form, on the machine ('' lets it choose). */
    onfolder: (agentId: string, opener: HTMLElement) => void
    onagent: (agentId: string, opener: HTMLElement) => void
    onopen: (session: TerminalSession) => void
    /** A machine that cannot take a shell was pressed: its sentence. */
    onrefused: (why: string) => void
  } = $props()

  const titleId = $props.id()
  let menu = $state<{ row: MachineRow; opener: HTMLElement; x: number; y: number } | null>(null)
  function press(event: MouseEvent, row: MachineRow, run: (agentId: string) => void) {
    // The second click of a double-click is the same press.
    if (event.detail > 1 || starting.has(row.agentId)) return
    if (row.word) onrefused(row.why); else run(row.agentId)
  }
  function openMenu(event: MouseEvent, row: MachineRow) {
    const opener = event.currentTarget as HTMLElement, box = opener.getBoundingClientRect()
    menu = { row, opener, x: box.left, y: box.bottom + 4 }
  }
  function closeMenu(focus: boolean) { const opener = menu?.opener; menu = null; if (focus) opener?.focus() }
  function pick(run: (agentId: string, opener: HTMLElement) => void) { const m = menu; closeMenu(true); if (m) run(m.row.agentId, m.opener) }
  const hint = (row: MachineRow) => off || row.why || `New shell on ${row.host}`
</script>

<section class="machines" class:mini aria-label={mini ? 'Machines' : undefined} aria-labelledby={mini ? undefined : titleId}>
  {#if !mini}
    <header><h2 id={titleId}>Machines</h2><button type="button" class="tool" aria-label="New shell…" title={off || 'New shell…'} disabled={!!off || !rows.length} onclick={event => onfolder('', event.currentTarget)}><TerminalIcon name="plus" /></button></header>
  {/if}
  {#if !rows.length && !mini}<p class="none">No machines yet. <a href="/machines">Add one</a></p>{/if}
  <ul>
    {#each rows as row (row.agentId)}
      <li>
        <div class="row" class:off={!!row.word}>
          <button type="button" class="go" disabled={!!off} aria-label={`New shell on ${row.host}`} aria-describedby={row.word || row.resources.length ? `${titleId}-${row.agentId}` : undefined} aria-busy={starting.has(row.agentId) || undefined} title={hint(row)} onclick={event => press(event, row, onshell)}>
            <span class="dot" class:on={row.online} aria-hidden="true"></span>
            {#if mini}<span class="name">{[...row.host].slice(0, 2).join('')}</span>
            {:else}
              <span class="about">
                <span class="name">{row.host}</span>
                {#if row.word || starting.has(row.agentId)}<span class="fact" id={row.word ? `${titleId}-${row.agentId}` : undefined}>{starting.has(row.agentId) ? 'starting…' : row.word}</span>{/if}
                {#if !row.word && row.resources.length}<span class="figures" id={`${titleId}-${row.agentId}`}>{#each row.resources as r (r.label)}<span class:high={r.level !== 'normal'}>{r.label} {r.count ?? `${r.used}%`}</span>{' '}{/each}</span>{/if}
              </span>
            {/if}
          </button>
          {#if !mini}
            <span class="acts">
              {#if onsplit}<button type="button" class="tool" disabled={!!off} aria-label={`Split with a shell on ${row.host}`} title={`Split with a shell on ${row.host}`} onclick={event => press(event, row, onsplit)}><TerminalIcon name="splitRight" /></button>{/if}
              <button type="button" class="tool" aria-label={`More for ${row.host}`} title={`More for ${row.host}`} aria-haspopup="menu" aria-expanded={menu?.row.agentId === row.agentId} onclick={event => openMenu(event, row)}><TerminalIcon name="more" /></button>
            </span>
          {/if}
        </div>
        {#if !mini && row.shells.length}
          <ul class="shells" aria-label={`Shells on ${row.host}`}>
            {#each row.shells as shell (shell.id)}
              <li><button type="button" class="go shell" disabled={!!off} aria-current={shell.id === current ? 'true' : undefined} aria-label={`Open ${shell.title}`} title={shell.title} onclick={() => onopen(shell)}><span class="name">{shell.title}</span></button></li>
            {/each}
          </ul>
        {/if}
      </li>
    {/each}
  </ul>
</section>

{#if menu}
  {@const row = menu.row}
  <DeskMenu x={menu.x} y={menu.y} label={row.host} opener={menu.opener} onclose={closeMenu}>
    <button type="button" role="menuitem" aria-haspopup="dialog" disabled={!!off || !!row.word} title={off || row.why || undefined} onclick={() => pick(onfolder)}>In a folder…</button>
    <button type="button" role="menuitem" aria-haspopup="dialog" disabled={!!off || !!row.word} title={off || row.why || undefined} onclick={() => pick(onagent)}>Start an agent…</button>
    <a role="menuitem" href={`/machines?machine=${encodeURIComponent(row.host)}`}>Open machine page</a>
  </DeskMenu>
{/if}

<style>
  header { display: flex; align-items: center; justify-content: space-between; min-height: 30px; padding: 0 4px 0 10px; }
  h2 { margin: 0; font: 600 14px/1.3 var(--sans); color: var(--ink); }
  ul { list-style: none; margin: 0; padding: 0; }
  .row { position: relative; display: flex; align-items: center; border-radius: 6px; }
  .row:hover, .row:focus-within { background: var(--line-soft); }
  .go { flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px; min-height: 32px; padding: 0 10px; border: 0; border-radius: 6px; background: none; color: var(--ink); font: 14px/1.3 var(--sans); text-align: left; cursor: pointer; }
  .go:disabled { cursor: default; opacity: 0.6; }
  .off .name { color: var(--muted); }
  .name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .fact { flex: none; color: var(--muted); }
  /* The figures stand under the name, which keeps its whole line; each stays in one piece as they wrap. */
  .go:has(.about) { align-items: flex-start; padding-block: 7px; }
  .go:has(.about) .dot { margin-top: 5px; }
  .about { flex: 1; min-width: 0; display: flex; flex-wrap: wrap; gap: 2px 8px; }
  .figures { flex: 1 0 100%; display: flex; flex-wrap: wrap; gap: 0 10px; color: var(--muted); font-variant-numeric: tabular-nums; }
  .figures > span { white-space: nowrap; }
  .high { color: var(--warn); }
  .dot { flex: none; width: 8px; height: 8px; box-sizing: border-box; border: 2px solid var(--muted); border-radius: 50%; }
  .dot.on { border-color: var(--status-working); background: var(--status-working); }
  .tool { flex: none; width: 28px; height: 28px; display: grid; place-items: center; padding: 0; border: 0; border-radius: 6px; background: none; color: var(--muted); cursor: pointer; }
  .tool:hover:not(:disabled), .tool[aria-expanded='true'] { color: var(--ink); background: var(--tint); }
  .tool:disabled { opacity: 0.5; cursor: default; }
  .acts { display: flex; padding-right: 2px; }
  .shells { padding: 0 0 4px 18px; }
  .shell { width: 100%; min-height: 28px; color: var(--ink-soft); border-radius: 6px; }
  .shell[aria-current] { background: var(--tint); color: var(--ink); font-weight: 600; }
  .shell:hover:not(:disabled) { background: var(--line-soft); color: var(--ink); }
  .none { margin: 0; padding: 4px 10px; color: var(--muted); font-size: 14px; }
  .none a { color: var(--accent-text); }
  .mini .go { flex-direction: column; justify-content: center; gap: 3px; min-height: 44px; padding: 4px 0; }
  .mini .name { flex: none; font-weight: 600; }
  /* With a pointer the buttons stand over the end of the name while the row is pointed at or has the focus. */
  @media (hover: hover) and (pointer: fine) {
    .acts { position: absolute; top: 2px; right: 0; opacity: 0; pointer-events: none; }
    .row:hover .acts, .row:focus-within .acts, .acts:has([aria-expanded='true']) { opacity: 1; pointer-events: auto; }
    .row:is(:hover, :focus-within) .about:not(:has(.fact)) > .name { padding-right: 54px; }
    .row:is(:hover, :focus-within) .fact { visibility: hidden; }
  }
  @media (pointer: coarse) { .go, .shell { min-height: 44px; } .go:has(.about) { padding-block: 13px; } .tool { width: 44px; height: 44px; } }
</style>

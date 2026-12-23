<script lang="ts">
  import { onMount, type Snippet } from 'svelte'
  import { sessionStatus, statusLabel } from '../sessionStatus'
  import { savedCommands, type TerminalCommand, type TerminalSession } from '../terminal/api'
  import MachineList from '../terminal/MachineList.svelte'
  import type { MachineRow } from '../terminal/machineRows'
  import TerminalIcon from '../terminal/TerminalIcon.svelte'

  // A desk's side panel: your machines, the sessions running elsewhere that a pane could show, and your saved commands.
  // As a drawer on a phone it starts with the way to the rest of reet, since a desk has no site bar there.
  let { layout, rows, starting, off = '', elsewhere, canInsert, nav = [], readings, onlist, onclose, onexpand, onshell, onsplit, onfolder, onagent, onopen, onrefused, oninsert, onlibrary }: {
    layout: 'docked' | 'drawer' | 'mini'
    rows: MachineRow[]
    starting: ReadonlySet<string>
    /** Why nothing can be started or added here (a template), or ''. */
    off?: string
    elsewhere: { session: TerminalSession; host: string; /** The other desk it is on. */ desk?: string }[]
    /** The focused pane has a live terminal to put a command in. */
    canInsert: boolean
    /** The pages of the site's bar, for a phone. */
    nav?: { href: string; label: string }[]
    readings?: Snippet
    onlist: () => void
    onclose: () => void
    onexpand: () => void
    onshell: (agentId: string) => void
    onsplit?: (agentId: string) => void
    onfolder: (agentId: string, opener: HTMLElement) => void
    onagent: (agentId: string, opener: HTMLElement) => void
    onopen: (session: TerminalSession) => void
    onrefused: (why: string) => void
    oninsert: (command: string) => void
    /** Opens the library of saved commands, to add or change one. */
    onlibrary?: () => void
  } = $props()

  let panel = $state<HTMLElement>()
  let commands = $state<TerminalCommand[]>(), unread = $state(false)
  const life = new AbortController()
  async function read() {
    try { commands = await savedCommands(life.signal); unread = false } catch { if (!life.signal.aborted) unread = true }
  }
  onMount(() => {
    void read()
    const changed = () => void read()
    addEventListener('reet:saved-commands', changed)
    if (layout === 'drawer') panel?.querySelector<HTMLElement>('a, button')?.focus()
    return () => { removeEventListener('reet:saved-commands', changed); life.abort() }
  })
  const word = (s: TerminalSession) => { const status = sessionStatus(s); return status === 'waiting' ? 'Needs you' : statusLabel(status) }
  const id = $props.id()
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<aside id="desk-panel" class={layout} aria-label="Machines, sessions and commands" bind:this={panel}
  onkeydown={event => { if (layout === 'drawer' && event.key === 'Escape' && !event.defaultPrevented) { event.preventDefault(); onclose() } }}>
  {#if layout === 'mini'}
    <button type="button" class="expand" aria-label="Expand the panel" title="Expand the panel" onclick={onexpand}><TerminalIcon name="panel" /></button>
    <MachineList mini {rows} {starting} {off} {onshell} {onfolder} {onagent} {onopen} {onrefused} />
  {:else}
    {#if layout === 'drawer'}
      <div class="top"><button type="button" class="btn quiet" onclick={onlist}>All desks</button><button type="button" class="btn quiet x" aria-label="Close the panel" onclick={onclose}>✕</button></div>
      {#if nav.length}<nav aria-label="Pages">{#each nav as page (page.href)}<a href={page.href}>{page.label}</a>{/each}</nav>{/if}
      {@render readings?.()}
    {/if}
    <MachineList {rows} {starting} {off} {onshell} {onsplit} {onfolder} {onagent} {onopen} {onrefused} />
    {#if elsewhere.length}
      <section aria-labelledby={`${id}-else`}>
        <header><h2 id={`${id}-else`}>Running elsewhere</h2><span class="count">{elsewhere.length}</span></header>
        <ul>
          {#each elsewhere as { session, host, desk } (session.id)}
            <li><button type="button" class="session" disabled={!!off} data-status={sessionStatus(session)} title={off || (desk ? `Move “${session.title}” here from “${desk}”` : `Add “${session.title}” to this desk`)} onclick={() => onopen(session)}>
              <span class="dot" aria-hidden="true"></span><span class="txt"><span class="title">{session.title}</span><span class="under">{host} · <span class="word">{word(session)}</span>{#if desk}{` · on “${desk}”`}{/if}</span></span>
            </button></li>
          {/each}
        </ul>
      </section>
    {/if}
    <section aria-labelledby={`${id}-cmds`}>
      <header><h2 id={`${id}-cmds`}>Saved commands</h2><button type="button" class="tool" aria-label="Add or change saved commands" title={onlibrary ? 'Add or change saved commands' : 'Open a terminal first.'} disabled={!onlibrary} onclick={() => onlibrary?.()}>+</button></header>
      {#if unread && !commands}<p>Your saved commands could not be read. <button type="button" class="again" onclick={() => void read()}>Try again</button></p>
      {:else if commands?.length === 0}<p>None yet. Save one and it is here, one press from the line.</p>{/if}
      <ul>
        {#each commands ?? [] as item (item.id)}
          <li><button type="button" class="command" disabled={!canInsert} aria-label={item.name} title={canInsert ? `Put on the line, without running it:\n${item.command}` : 'Open a live terminal first.'} onclick={() => oninsert(item.command)}><TerminalIcon name="commands" /><span class="title">{item.name}</span></button></li>
        {/each}
      </ul>
    </section>
  {/if}
</aside>

<style>
  aside { min-width: 0; min-height: 0; box-sizing: border-box; display: flex; flex-direction: column; gap: 14px; padding: 8px 6px 14px; overflow-x: hidden; overflow-y: auto; background: var(--bg); border-right: 1px solid var(--line-soft); }
  .mini { gap: 6px; padding: 8px 4px; scrollbar-width: none; }
  .drawer { position: absolute; z-index: 41; inset: 0 auto 0 0; width: min(calc(100% - 48px), 360px); padding: calc(8px + env(safe-area-inset-top, 0px)) 8px calc(14px + env(safe-area-inset-bottom, 0px)); box-shadow: var(--shadow); }
  @media (prefers-reduced-motion: no-preference) { .drawer { animation: desk-drawer-in 0.16s ease-out; } }
  @keyframes desk-drawer-in { from { transform: translateX(-24px); opacity: 0; } to { transform: none; opacity: 1; } }
  header { display: flex; align-items: center; justify-content: space-between; min-height: 30px; padding: 0 4px 0 10px; }
  h2 { margin: 0; font: 600 14px/1.3 var(--sans); color: var(--ink-soft); }
  .count { padding-right: 6px; color: var(--muted); font: 600 14px/1 var(--sans); }
  ul { list-style: none; margin: 0; padding: 0; }
  p { margin: 0; padding: 4px 10px; color: var(--muted); font-size: 14px; line-height: 1.45; }
  .again { padding: 0; border: 0; background: none; color: var(--accent-text); font: inherit; text-decoration: underline; cursor: pointer; }
  .session, .command { width: 100%; display: flex; align-items: center; gap: 8px; min-height: 32px; padding: 4px 10px; border: 0; border-radius: 6px; background: none; color: var(--ink); font: 14px/1.35 var(--sans); text-align: left; cursor: pointer; }
  .session:hover:not(:disabled), .command:hover:not(:disabled) { background: var(--line-soft); }
  .session:disabled, .command:disabled { cursor: default; opacity: 0.6; }
  .command { color: var(--ink-soft); }
  .txt { min-width: 0; display: flex; flex-direction: column; }
  .title, .under { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .under { color: var(--muted); }
  .dot { flex: none; width: 8px; height: 8px; box-sizing: border-box; border-radius: 50%; border: 2px solid var(--status, var(--muted)); background: var(--status, transparent); }
  [data-status='waiting'] .dot { background: transparent; }
  [data-status='waiting'] .word { color: var(--status); }
  .tool, .expand { flex: none; width: 28px; height: 28px; display: grid; place-items: center; padding: 0; border: 0; border-radius: 6px; background: none; color: var(--ink-soft); font-size: 16px; line-height: 1; cursor: pointer; }
  .tool:hover:not(:disabled), .expand:hover { color: var(--ink); background: var(--tint); }
  .tool:disabled { opacity: 0.5; cursor: default; }
  .expand { align-self: center; width: 40px; height: 32px; }
  .top { display: flex; align-items: center; justify-content: space-between; }
  .x { width: 44px; padding: 0; }
  nav { display: flex; flex-wrap: wrap; padding: 0 3px 8px; border-bottom: 1px solid var(--line-soft); }
  nav a { display: inline-flex; align-items: center; min-height: 44px; padding: 0 7px; border-radius: 6px; color: var(--ink); font-size: 14px; text-decoration: none; }
  nav a:hover { background: var(--line-soft); }
  @media (pointer: coarse) { .session, .command { min-height: 44px; } .tool, .expand { width: 44px; height: 44px; } .top .btn { min-height: 44px; } .again { min-height: 44px; } }
</style>

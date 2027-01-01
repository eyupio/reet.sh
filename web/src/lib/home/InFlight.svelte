<script lang="ts">
  import { onDestroy, tick } from 'svelte'
  import { sessionStage } from '../sessionBoard'
  import AgentControl from '../AgentControl.svelte'
  import InterfaceMark from '../sessions/InterfaceMark.svelte'
  import { toolName } from '../agentLaunch'
  import { modelLabel } from '../models'
  import { hostLabel } from '../projects'
  import { yoloRule } from '../vmHost'
  import { sessionHref, type FolderProject, type MachineHealth, type TerminalMachine } from '../terminal/api'
  import { GROUP_CHOICES, shortAge, stateWord, type GroupBy, type Group, type HomeSession, type SessionOwner } from '../home'
  import { HELD_SENTENCE, STOPPED_LINE, heldWork, resultLine, sessionStatus, statusLabel, stoppedWaiting } from '../sessionStatus'
  import SessionActions from '../sessions/SessionActions.svelte'
  import { deliveryHref } from '../gafferOutcome'
  import { FACTORY_SESSION_END_DEFAULT, factoryBadge, sessionAgent, type FactoryMember, type FactorySessionEndMode } from '../gafferOutcome'
  import SessionHoverCard from '../terminal/SessionHoverCard.svelte'
  import Glance from './Glance.svelte'

  // In flight: live sessions, and finished ones for a day, grouped by Project, Machine or State. Each row says the state word
  // and where it came from (R10): a terminal session reports no steps, so there is no progress bar. A row opens the session;
  // its actions menu (a right-click, Shift+F10 or the menu key) offers the same actions as on the Sessions page.
  let { heading = 'In flight', factory = new Map(), groups, owners, machines, names = machines, offline, now, loaded, failed = false, groupBy, onchoose, projectColours = new Map<string, string>(), projects = [],
    terminals = [], removeDefault = false, factorySessionEndDefault = FACTORY_SESSION_END_DEFAULT, onDesks = 0, onchanged, onnotice, onsignedout }: {
    heading?: string
    /** Shells running on desks, which are not listed here: with any, nothing running is not said. */
    onDesks?: number
    /** Sessions that are part of a Factory pipeline, by session id. */
    factory?: Map<string, FactoryMember>
    groups: Group[]
    owners: Map<string, SessionOwner>
    machines: MachineHealth[]
    /** The names a session's machine is read from: the machines' and, when the page has them, their VMs'. */
    names?: Pick<MachineHealth, 'agentId' | 'host'>[]
    /** Machines that are not reporting while some of their sessions are listed: those rows are their last known state. */
    offline: { agentId: string; host: string }[]
    now: number
    loaded: boolean
    /** The sessions could not be read and none were read before. */
    failed?: boolean
    groupBy: GroupBy
    onchoose: (groupBy: GroupBy) => void
    /** Folder project id → its rail colour id, ""/absent for none. */
    projectColours?: Map<string, string>
    /** The folder projects, for what a session's project says of YOLO. */
    projects?: FolderProject[]
    /** The machines' terminal records, for a session whose machine has the server turned off. */
    terminals?: TerminalMachine[]
    /** The profile's choice for a session that ends: remove it from history too. */
    removeDefault?: boolean
    /** The profile's choice for a Factory outcome when the session working in it is stopped. */
    factorySessionEndDefault?: FactorySessionEndMode
    /** A session action went through: read the sessions again. */
    onchanged: () => void | Promise<void>
    onnotice: (notice: { text: string; bad?: boolean } | null) => void
    onsignedout: () => void
  } = $props()

  let actions = $state<SessionActions>()
  const offlineIds = $derived(new Set(offline.map(m => m.agentId)))

  const PAGE_SIZE = 5
  let limit = $state(PAGE_SIZE), expanded = $state<string[]>([])
  const total = $derived(groups.reduce((sum, group) => sum + group.sessions.length, 0))
  const groupKey = $derived(JSON.stringify([groupBy, groups.map(group => group.key)]))
  $effect(() => { void groupKey; limit = PAGE_SIZE })
  const shownGroups = $derived.by(() => {
    let remaining = limit
    return groups.map(group => { const sessions = group.sessions.slice(0, remaining); remaining -= sessions.length; return {...group, sessions} }).filter(group => group.sessions.length)
  })
  async function showItems(amount: number, opener: HTMLButtonElement) {
    const panel = opener.parentElement
    limit = amount
    await tick()
    if (!opener.isConnected) panel?.querySelector('button')?.focus()
  }
  const id = $props.id()
  let list: HTMLElement
  export async function resume() {
    const rows = groups.flatMap(group => group.sessions)
    const index = rows.findIndex(s => sessionStage(s) === 'active')
    if (index >= limit) limit = index + 1
    await tick()
    // Focus the item so the jump does not open its hover preview over the next row.
    const row = list.querySelectorAll<HTMLLIElement>('li.session-row')[Math.max(0, index)]
    row?.focus({ preventScroll: true })
    row?.scrollIntoView({ block: 'center' })
  }
  const choices = GROUP_CHOICES
  const hostOf = (agentId: string) => hostLabel(agentId, names)
  const lastKnown = (s: HomeSession) => offline.some(m => m.agentId === s.agentId)
  // The row's card on hover or keyboard focus, with the machine's last readings and the way in. The row stays the link.
  // The card is a child of the row's item so Tab reaches its controls; a short delay bridges the gap between them.
  let card = $state<{ item: HomeSession; anchor: HTMLElement } | null>(null)
  let closing: ReturnType<typeof setTimeout> | undefined
  const keep = () => { clearTimeout(closing) }
  function showCard(el: HTMLElement, item: HomeSession, hover = false) {
    if (hover && !matchMedia('(hover: hover)').matches) return
    keep()
    card = { item, anchor: el.closest('li') ?? el }
  }
  function hideCard(el?: HTMLElement) {
    keep()
    closing = setTimeout(() => { if (!el || !el.contains(document.activeElement)) card = null }, 150)
  }
  onDestroy(keep)
</script>

<section bind:this={list} class="flight" aria-labelledby={`${id}-title`}>
  <header>
    <h2 id={`${id}-title`} class="vh">{heading}</h2>
    <div class="group-by" role="radiogroup" aria-label="Group by">
      <span class="lead" aria-hidden="true">Group by</span>
      <span class="segments">
        {#each choices as c (c.value)}
          <label class:on={groupBy === c.value}><input type="radio" name={`${id}-group`} value={c.value} checked={groupBy === c.value} onchange={() => onchoose(c.value)} />{c.label}</label>
        {/each}
      </span>
    </div>
  </header>
  {#each offline.filter(machine => shownGroups.some(group => group.sessions.some(session => session.agentId === machine.agentId))) as m (m.agentId)}<p class="offline">{m.host} is not reporting, so its sessions show their last known state.</p>{/each}
  {#if !loaded && failed}
    <p class="none">Couldn't read your sessions just now.</p>
  {:else if !loaded}
    <p class="none">Reading your sessions…</p>
  {:else if groups.length === 0}
    <p class="none">{onDesks ? 'Nothing running outside your Desks.' : 'No sessions running.'} Sessions you start show here, and finished ones stay for a day.</p>
  {:else}
    <div class="list">
      {#each shownGroups as g (g.key)}
        <div class="group">
          <h3>{g.label}{' '}<span class="count">{g.count}</span></h3>
          <ul>
            {#each g.sessions as s (s.id)}
              {@const word = stateWord(s)}
              {@const status = sessionStatus(s)}
              {@const held = heldWork(s)}
              {@const owner = owners.get(s.id)}
              <li class="session-row" tabindex="-1" class:offline-row={lastKnown(s)} data-status={status} data-stopped={stoppedWaiting(s) ? '' : undefined} class:expanded={expanded.includes(s.id)}
                onmouseleave={event => hideCard(event.currentTarget)} onfocusout={event => { if (event.relatedTarget) hideCard(event.currentTarget) }}>
                <div class="summary">
                <a class="row" href={sessionHref(s)} onmouseenter={(event) => showCard(event.currentTarget, s, true)} onfocus={(event) => showCard(event.currentTarget, s)}
                  oncontextmenu={(event) => { hideCard(); void actions?.openMenu(event, s) }}
                  onkeydown={(event) => { if (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10')) { hideCard(); void actions?.openMenu(event, s) } }}>
                  {#if status === 'finished' && !stoppedWaiting(s)}<span class="status-tick" aria-hidden="true"></span>{:else if held}<span class="status-ring" aria-hidden="true"></span>{:else if stoppedWaiting(s)}<span class="status-mark" aria-hidden="true"></span>{:else}<span class="dot" aria-hidden="true"></span>{/if}
                  <span class="main">
                    <span class="name"><span class="headline"><span class="title">{s.title}</span>{' '}<InterfaceMark session={s} />{#if s.yolo}{' '}<span class="badge yolo">YOLO</span>{/if}</span>{#if factory.get(s.id)}{' '}<span class="badge factory" title={`Part of a Factory pipeline: ${factory.get(s.id)!.pipeline}`}>{factoryBadge(factory.get(s.id)!)}</span>{/if}{#if sessionAgent(factory.get(s.id), s)}{@const agent = sessionAgent(factory.get(s.id), s)!}{' '}<AgentControl compact name={agent.name} client={agent.client} />{/if}</span>
                    <span class="where">{owner?.name || hostOf(s.agentId)}<span class="mobile-age"> · {shortAge(Math.max(0, now - s.updatedAt))} ago</span></span>
                  </span>
                  <span class="state">
                    <span class="word">{held ? statusLabel('working', true) : word.word}{#if held}<span class="vh">. {HELD_SENTENCE}</span>{:else if stoppedWaiting(s)}<span class="vh">. {STOPPED_LINE}</span>{/if}{status === 'finished' && s.changedSinceSeen ? ' · not seen yet' : ''}{lastKnown(s) ? ' · last known' : ''}</span>
                    <span class="source">{word.source}</span>
                  </span>
                  <span class="age"><span class="vh">changed </span>{shortAge(Math.max(0, now - s.updatedAt))}<span class="vh"> ago</span></span>
                </a>
                <button type="button" class="more disclosure" aria-label={`${expanded.includes(s.id) ? 'Hide' : 'Show'} details for ${s.title}`} aria-expanded={expanded.includes(s.id)} aria-controls={`${id}-${s.id}-details`} onclick={() => { hideCard(); expanded = expanded.includes(s.id) ? expanded.filter(key => key !== s.id) : [...expanded, s.id] }}><span aria-hidden="true">{expanded.includes(s.id) ? '⌃' : '⌄'}</span></button>
                <button type="button" class="more" aria-label={`Actions for ${s.title}`} aria-haspopup="menu" onclick={event => { hideCard(); void actions?.openMenu(event, s) }}><span aria-hidden="true">···</span></button>
                </div>
                <div class="item-details" hidden={!expanded.includes(s.id)} id={`${id}-${s.id}-details`}>
                  <p>{s.tool ? toolName(s.tool) : 'Terminal'}{s.model ? ` · ${modelLabel(s.model)}` : ''}{s.yolo ? ' · YOLO' : ''}</p>
                  <p>{hostOf(s.agentId)}{s.dir ? ` · ${s.dir}` : ''}</p>
                  {#if s.worktreeBranch}<p><code>{s.worktreeBranch}</code></p>{/if}
                  {#if s.promptExcerpt}<p>Asked: {s.promptExcerpt}{s.promptMore ? '…' : ''}</p>{/if}
                  <p>{word.source}{lastKnown(s) ? ' · last known' : ''} · Changed {shortAge(Math.max(0, now - s.updatedAt))} ago</p>
                  {#if resultLine(status, !!factory.get(s.id), stoppedWaiting(s))}<p class="result">{resultLine(status, !!factory.get(s.id), stoppedWaiting(s))}</p>{/if}
                  <a href={sessionHref(s)}>Open session →</a>
                  {#if factory.get(s.id)?.key}<a href={deliveryHref(factory.get(s.id)!.outcomeId, factory.get(s.id)!.key)}>Review it in Factory →</a>{/if}
                </div>
                {#if card && card.item.id === s.id}
                  <Glance anchor={card.anchor} onkeep={keep} onclose={() => (card = null)}>
                    <SessionHoverCard session={s} host={hostOf(s.agentId)} project={owners.get(s.id)?.name} colour={s.projectId ? projectColours.get(s.projectId) ?? '' : ''} health={machines.find(m => m.agentId === s.agentId)} caps={terminals.find(m => m.agentId === s.agentId)?.capabilities} yoloOff={yoloRule(projects.find(p => p.id === s.projectId))} serverNow={now} href={sessionHref(s)}
                      onactions={event => void actions?.openMenu(event, s)} onchanged={onchanged}/>
                  </Glance>
                {/if}
              </li>
            {/each}
          </ul>
        </div>
      {/each}
    </div>
    {#if total}<div class="list-window">{#if total > PAGE_SIZE}<span>Showing {Math.min(limit, total)} of {total} sessions</span>
      {#if limit < total}<button type="button" onclick={event => void showItems(limit + PAGE_SIZE, event.currentTarget)}>Show {Math.min(PAGE_SIZE, total - limit)} more</button><button type="button" onclick={event => void showItems(total, event.currentTarget)}>View all {total}</button>
      {:else}<button type="button" onclick={async event => { const panel = event.currentTarget.parentElement; limit = PAGE_SIZE; expanded = []; await tick(); panel?.querySelector('button')?.focus() }}>Show fewer</button>{/if}{/if}
      <!-- Finished sessions leave this list after a day; their history stays on the Sessions page. -->
      <a href="/sessions?view=list">All session history →</a>
    </div>{/if}
  {/if}
</section>
<SessionActions bind:this={actions} machines={names} offline={offlineIds} {terminals} {removeDefault} {factorySessionEndDefault} {onsignedout} {onchanged} {onnotice} />

<style>
  .flight { min-width: 0; display: flex; flex-direction: column; gap: 8px; }
  header { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  h2 { margin: 0; flex-grow: 1; font: 600 16px/1.3 var(--sans); }
  .group-by { display: flex; align-items: center; gap: 10px; font-size: 14px; margin-left: auto; }
  .lead { color: var(--muted); }
  .segments { display: flex; border: 1px solid var(--line); border-radius: 8px; overflow: hidden; }
  .segments label { position: relative; display: flex; align-items: center; padding: 5px 10px; color: var(--muted); cursor: pointer; }
  .segments label.on { background: var(--line-soft); color: var(--ink); }
  .segments label:has(:focus-visible) { outline: 2px solid var(--focus); outline-offset: -2px; }
  .segments input { position: absolute; inset: 0; opacity: 0; margin: 0; cursor: pointer; }
  .offline { margin: 0; font-size: 14px; color: var(--muted); }
  .none { margin: 0; padding: 16px; border: 1px solid var(--line); border-radius: 13px; background: var(--card); color: var(--muted); }
  .list { border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); overflow: hidden; }
  .group + .group { border-top: 1px solid var(--line); }
  h3 { display: flex; align-items: baseline; gap: 8px; margin: 0; padding: 14px 12px 6px; font-size: 14px; font-weight: 500; color: var(--muted); }
  .count { font-weight: 400; font-variant-numeric: tabular-nums; }
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: block; border-top: 1px solid var(--line-soft); }
  li:first-child { border-top: 0; }
  li:hover { background: var(--card-raised); }
  .more { flex: none; align-self: center; width: 44px; min-height: 44px; border: 0; border-radius: 7px; background: transparent; color: var(--muted); font: 600 19px/1 var(--sans); cursor: pointer; }
  .more:hover { background: var(--line-soft); color: var(--ink); }
  .more:focus-visible, .row:focus-visible { outline: 2px solid var(--accent-text); outline-offset: -2px; }
  .summary { display: flex; align-items: stretch; min-width: 0; }
  .item-details { padding: 0 14px 12px; color: var(--muted); font-size: 14px; overflow-wrap: anywhere; }
  .item-details p { margin: 6px 0; }
  .item-details .result { color: var(--ink); }
  .item-details a + a { margin-left: 16px; }
  .item-details a { display: inline-flex; align-items: center; min-height: 44px; color: var(--ink); }
  .list-window { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 16px; font-size: 14px; color: var(--muted); }
  .list-window button, .list-window a { min-height: 44px; align-content: center; border: 0; padding: 4px 0; background: transparent; color: var(--ink); font: inherit; cursor: pointer; text-decoration: underline; }
  .list-window button:focus-visible, .item-details a:focus-visible { outline: 2px solid var(--focus); }
  .row { flex: 1; min-width: 0; display: flex; align-items: center; gap: 14px; min-height: 44px; padding: 10px 16px; color: var(--ink); text-decoration: none; }
  .dot { width: 9px; height: 9px; border-radius: 50%; flex: none; background: var(--status); }
  .status-ring { --ring: 9px; }
  .status-mark { margin-inline: -2.5px; } /* 14px round a 9px dot's slot, so titles stay in line */
  li[data-status='waiting'], li[data-status='failed'] { box-shadow: inset 2px 0 var(--status); }
  .main { flex: 1 1 auto; min-width: 0; display: flex; flex-direction: column; }
  /* The name clips with an ellipsis; the interface mark and YOLO mark beside it keep their size and stay in view. A long
     Factory badge is its own item, so it wraps under the name rather than running over the state word beside it. */
  .name { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; row-gap: 2px; min-width: 0; font-weight: 500; }
  .headline { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .title { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .badge.factory { flex: none; max-width: 100%; overflow: hidden; text-overflow: ellipsis; padding: 0 5px; border: 1px solid var(--accent); border-radius: 5px; color: var(--accent-text); font-size: 14px; font-weight: 600; vertical-align: 1px; }
  .badge.yolo { flex: none; padding: 0 5px; border: 1px solid var(--warn); border-radius: 5px; color: var(--warn); font-size: 14px; font-weight: 600; vertical-align: 1px; }
  .where { font-size: 14px; color: var(--muted); overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .item-details code { font-family: var(--mono); font-size: 14px; }
  .state { flex: none; display: flex; flex-direction: column; align-items: flex-end; text-align: right; max-width: 40%; }
  .word { font-size: 14px; font-weight: 500; color: var(--status); padding: 2px 0; }
  .mobile-age { display: none; }
  .source { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  .age { flex: none; width: 34px; text-align: right; font-size: 14px; color: var(--muted); }

  @media (pointer: coarse), (max-width: 1099px) {
    .segments label { min-height: 44px; padding: 0 14px; }
    .row { min-height: 44px; padding: 8px 12px; }
  }
  @media (max-width: 1099px) {
    h2 { font-size: 16px; }
  }
  .offline-row .word { color: var(--muted); }
  .offline-row .dot { background: none; border: 1px solid var(--muted); }
  /* Phone: the word stays; where it came from is still read out but not drawn, to keep the title readable. */
  @media (max-width: 650px), (max-height: 500px) and (pointer: coarse) and (orientation: landscape) {
    .row { display: grid; grid-template-columns: 9px minmax(0, 1fr); gap: 2px 10px; min-height: 44px; padding: 8px 10px; }
    .main { grid-column: 2; }
    .headline { flex-wrap: wrap; width: 100%; row-gap: 3px; }
    .title { flex-basis: 100%; white-space: normal; overflow-wrap: anywhere; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; }
    .state { grid-column: 2; max-width: none; text-align: left; align-items: start; }
    .mobile-age { display: none; }
  .source { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
    .age { display: none; }
    .mobile-age { display: inline; }
    .group-by .lead { display: none; }
    header { gap: 8px; }
  }
@media(pointer:coarse){a[href='/sessions?view=list']{display:inline-flex;align-items:center;min-height:44px}}
</style>

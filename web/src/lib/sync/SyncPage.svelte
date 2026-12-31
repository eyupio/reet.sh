<script lang="ts">
  import { onMount, tick } from 'svelte'
  import PageHeader from '../PageHeader.svelte'
  import Sentence from '../Sentence.svelte'
  import { LOCKED_SENTENCE } from '../terminal/api'
  import type { SectionItem } from '../SectionNav.svelte'
  import UpdateReview from '../UpdateReview.svelte'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import FleetSoftware from '../FleetSoftware.svelte'
  import OwnCopyCompare from './OwnCopyCompare.svelte'
  import { controlSyncAgent, dismissMachineCopy, forgetMachine, getSyncState, loadSyncSkills, removeMachineCopy, retryMachineSkills, undoDismissMachineCopy, UnauthorizedError, updateSyncAgent, type ReleaseInfo, type SyncAgent, type SyncMachine, type SyncSkills } from '../api'
  import { describeError } from '../contentReview'
  import { formatWhen } from '../time'
  import { REMOVE_MACHINE_BODY, removedMachine } from '../machines'
  import { activeGo, activityText, ago, agoInText, andList, differingOwnCopy, groupActivity, ledeText, machineLine, pageSentence, reachText } from './syncPage'

  // Sync: one sentence for every machine, a row per machine and what the machines did lately. A machine set to Follow
  // library does so unless it is paused; the mode is chosen on Machines. A machine that failed a skill offers Retry,
  // which asks it to try again on its next poll. A machine below the skills protocol is offered the update it needs;
  // one newer than this controller can only wait for the controller. All skill work follows the shared library.
  let { canWrite, accounts = false, timeZone = '', dateFormat = 'locale', onsignedout }: { canWrite: boolean; accounts?: boolean; timeZone?: string; dateFormat?: string; onsignedout?: (e: unknown) => void } = $props()

  // How often the page reads the machines again.
  const POLL_MS = 15000

  let data = $state<SyncSkills | null>(null)
  let locked = $state<ReadonlySet<string>>(new Set())
  let loadError = $state('')
  let message = $state('')
  let noticeLine = $state<HTMLElement>()
  let error = $state('')
  let busy = $state<Record<string, boolean>>({})
  let now = $state(Date.now())
  let review = $state<{ agent: SyncAgent; releases?: ReleaseInfo } | null>(null)
  let destroyed = false
  // Reads on their way. The poll skips its tick while one is, so a slow controller is never asked twice.
  let reading = 0
  let softwareOpen = $state(false)
  let removing = $state<SyncMachine | null>(null)
  // A copy in an agent's own folder that the person is about to remove. The machine compares it with the library's
  // copy first, so a copy that differs is kept.
  let removingCopy = $state<{ m: SyncMachine; f: SyncMachine['failed'][number] } | null>(null)
  let removingAnyway = $state<{ m: SyncMachine; f: SyncMachine['failed'][number] } | null>(null)
  let comparingCopy = $state<{ m: SyncMachine; f: SyncMachine['failed'][number] } | null>(null)

  const sections: SectionItem[] = [
    { label: 'Inventory & connection', href: '/machines', current: false },
    { label: 'Sync', href: '/sync', current: true },
  ]

  const machines = $derived(data?.machines ?? [])
  const notAutoSyncing = $derived(machines.filter(machine => machine.skillPolicy && machine.skillPolicy !== 'legacy').length)
  const title = $derived(data ? pageSentence(data.work, machines.length, notAutoSyncing) : 'Sync')
  const noneFollows = $derived(machines.length > 0 && notAutoSyncing === machines.length)
  const lede = $derived(data ? (machines.length ? ledeText(data.active, data.work) : 'New machines start in Scan only. Choose a skill mode in Machines.') : '')
  const activity = $derived(groupActivity(data?.activity ?? []))

  function fail(e: unknown) {
    if (e instanceof UnauthorizedError) {
      onsignedout?.(e)
      return
    }
    error = describeError(e)
  }

  async function read() {
    reading++
    try {
      // A blocked machine is either not allowed to write skills or locked by its owner; only the agent list says which.
      const next = await loadSyncSkills()
      const state = next.machines.some(m => m.state === 'blocked') ? await getSyncState().catch(() => null) : null
      if (destroyed) return
      data = next
      locked = new Set((state?.agents ?? []).filter(a => a.locked).map(a => a.id))
      now = Date.now()
      loadError = ''
    } catch (e) {
      if (e instanceof UnauthorizedError) return fail(e)
      // A failed refresh keeps the last read on screen, and says how old it is.
      loadError = describeError(e)
    } finally {
      reading--
    }
  }

  // One action at a time per machine: a second press while one is on its way sends nothing.
  async function act(m: SyncMachine, key: string, fn: () => Promise<string>) {
    const id = `${key}:${m.agentId}`
    if (busy[id]) return
    busy = { ...busy, [id]: true }
    error = ''
    try {
      message = await fn()
      await read()
    } catch (e) {
      fail(e)
    } finally {
      const { [id]: _, ...rest } = busy
      busy = rest
    }
  }

  const toggle = (m: SyncMachine) => act(m, 'pause', async () => {
    await controlSyncAgent(m.agentId, m.paused ? 'resume' : 'pause')
    return m.paused ? `Sync is back on for ${m.host}.` : `Paused sync on ${m.host}. reet leaves its skills as they are.`
  })

  const retry = (m: SyncMachine) => act(m, 'retry', async () => {
    const names = await retryMachineSkills(m.agentId, m.failed.map(f => f.name))
    return `Trying ${andList(names)} again on ${m.host}.`
  })

  const removeCopy = (m: SyncMachine, f: SyncMachine['failed'][number], force = false) => act(m, `remove-copy:${f.name}:${f.folder ?? ''}${force ? ':force' : ''}`, async () => {
    if (!f.folder) return ''
    await removeMachineCopy(m.agentId, f.folder, f.name, force)
    return force
      ? `Asked ${m.host} to remove ${f.folder}/${f.name} even though it differs.`
      : `Asked ${m.host} to remove ${f.folder}/${f.name}. The copy goes only if it matches your library's.`
  })

  const dismissCopy = (m: SyncMachine, f: SyncMachine['failed'][number]) => act(m, `dismiss-copy:${f.name}:${f.folder ?? ''}`, async () => {
    if (!f.folder) return ''
    await dismissMachineCopy(m.agentId, f.folder, f.name, f.digest ?? '')
    return `Dismissed the copy of ${f.name} in ${f.folder} on ${m.host} until its files change.`
  })

  const undoDismiss = (m: SyncMachine, f: SyncMachine['failed'][number]) => act(m, `undo-dismiss:${f.name}:${f.folder ?? ''}`, async () => {
    if (!f.folder) return ''
    await undoDismissMachineCopy(m.agentId, f.folder, f.name)
    return `Showing the copy of ${f.name} in ${f.folder} on ${m.host} again.`
  })

  async function remove(m: SyncMachine) {
    let left = false
    await act(m, 'remove', async () => {
      const answer = await forgetMachine(m.host)
      left = !!answer.message
      return removedMachine(m.host, answer)
    })
    // The notice is above the machines, and holds a command to run: on a phone it would be out of sight.
    if (left) { await tick(); noticeLine?.scrollIntoView({ block: 'center' }) }
  }

  // The update is the one Machines offers: its review chooses the build, then the update is queued.
  const askUpdate = (m: SyncMachine) => act(m, 'update', async () => {
    const sync = await getSyncState()
    const agent = sync.agents?.find(a => a.id === m.agentId)
    if (!agent) throw new Error(`${m.host} is no longer connected.`)
    review = { agent, releases: sync.releases }
    return ''
  })
  function confirmUpdate(version: string) {
    const agent = review?.agent
    review = null
    if (!agent) return
    const m = machines.find(x => x.agentId === agent.id)
    if (m) void act(m, 'update', async () => {
      await updateSyncAgent(agent.id, version)
      return `Update queued for ${agent.host}. Its skills follow once reet there is updated.`
    })
  }

  onMount(() => {
    void read()
    const poll = setInterval(() => {
      if (document.visibilityState === 'visible' && !review && !reading) void read()
    }, POLL_MS)
    return () => {
      destroyed = true
      clearInterval(poll)
    }
  })
</script>

{#snippet choose()}Choose Follow library on a machine's Skills tab in <a href="/machines">Machines</a>, and your {activeGo(data?.active ?? 0)} on it.{/snippet}

<PageHeader group="Machines" {title} lede={noneFollows ? choose : lede} {sections} sectionsLabel="Machines">
  <!-- Software is an action beside the title, as on Machines. -->
  {#snippet actions()}{#if accounts && canWrite}<button type="button" class="btn software" onclick={() => (softwareOpen = true)}>Software</button>{/if}{/snippet}
</PageHeader>

<div class="sync-page">
  <p class="notice" role="status" bind:this={noticeLine}>{#if message}<Sentence text={message} />{/if}</p>
  {#if error}<p class="notice bad" role="alert">{error}</p>{/if}

  {#if loadError && !data}
    <p class="notice bad" role="alert">Couldn't read your machines: {loadError}</p>
  {:else if !data}
    <p class="notice" role="status">Reading your machines…</p>
  {:else}
    {#if loadError}<p class="notice bad" role="alert">Couldn't refresh: {loadError} Showing what was read {agoInText(now, Date.now())}.</p>{/if}
    <div class="grid">
      <section aria-labelledby="sync-machines-title">
        <h2 id="sync-machines-title" class="label">Machines</h2>
        {#if machines.length}
          <ul class="machines" aria-label="Machines">
            {#each machines as m (m.agentId)}
              {@const line = machineLine(m, data.active, now, locked.has(m.agentId))}
              <li class="machine">
                <div class="top">
                  <h3>{m.host}</h3>
                  {#if m.state !== 'needs-newer-controller'}
                    {#if canWrite}
                      <button type="button" class="switch" role="switch" aria-checked={!m.paused} aria-label={`Sync on ${m.host}`} aria-busy={!!busy[`pause:${m.agentId}`]} onclick={() => void toggle(m)}>
                        <span class="track" class:on={!m.paused} aria-hidden="true"><span></span></span>
                        <span aria-hidden="true">{m.paused ? 'Paused' : 'Sync on'}</span>
                      </button>
                    {:else}
                      <span class="switch-text">{m.paused ? 'Paused' : 'Sync on'}</span>
                    {/if}
                  {/if}
                </div>
                <p class="health" data-tone={line.tone}><span class="dot" aria-hidden="true"></span>{line.text}</p>
                {#if m.state === 'failed'}
                  <ul class="why">
                    {#each m.failed as f (`${f.name}:${f.folder ?? ''}`)}
                      <li>
                        <span><strong>{f.name}</strong>{f.detail ? `: ${f.detail}` : ''}</span>
                        {#if canWrite && f.folder}
                          {#if differingOwnCopy(f)}
                            <button type="button" class="btn quiet" aria-label={`Compare the copy of ${f.name} in ${f.folder} on ${m.host}`} onclick={() => (comparingCopy = { m, f })}>Compare…</button>
                          {/if}
                          <button type="button" class="btn quiet" disabled={!!busy[`remove-copy:${f.name}:${f.folder}:${m.agentId}`]} aria-label={`Remove the copy of ${f.name} in ${f.folder} on ${m.host}`} onclick={() => (removingCopy = { m, f })}>Remove copy…</button>
                          {#if differingOwnCopy(f)}
                            <button type="button" class="btn quiet danger" disabled={!!busy[`remove-copy:${f.name}:${f.folder}:force:${m.agentId}`]} aria-label={`Remove the differing copy of ${f.name} in ${f.folder} on ${m.host} anyway`} onclick={() => (removingAnyway = { m, f })}>Remove anyway…</button>
                          {/if}
                          {#if f.digest}
                            <button type="button" class="btn quiet" disabled={!!busy[`dismiss-copy:${f.name}:${f.folder}:${m.agentId}`]} aria-label={`Dismiss the copy of ${f.name} in ${f.folder} on ${m.host} until it changes`} onclick={() => void dismissCopy(m, f)}>Dismiss</button>
                          {/if}
                        {/if}
                      </li>
                    {/each}
                  </ul>
                {:else if m.state === 'blocked'}
                  <p class="why">{#if m.blocked === 'other-enrolment'}Another reet connector on {m.host} already keeps this home folder's skills in step with a library, so this one leaves them alone. Stop one of the two there, then remove its machine here.{:else if locked.has(m.agentId)}<Sentence text={LOCKED_SENTENCE} />{:else}reet isn't allowed to change skills here. Run <code>reet agent allow-apply on</code> on {m.host}.{/if}</p>
                {/if}
                {#if m.dismissed?.length}
                  <ul class="why dismissed" aria-label={`Dismissed copies on ${m.host}`}>
                    {#each m.dismissed as d (`${d.name}:${d.folder}`)}
                      <li>
                        <span><strong>{d.name}</strong> dismissed in {d.folder} until its files change.</span>
                        {#if canWrite && d.folder}
                          <button type="button" class="btn quiet" disabled={!!busy[`undo-dismiss:${d.name}:${d.folder}:${m.agentId}`]} aria-label={`Show the dismissed copy of ${d.name} on ${m.host} again`} onclick={() => void undoDismiss(m, d)}>Undo</button>
                        {/if}
                      </li>
                    {/each}
                  </ul>
                {/if}
                {#if ['ok', 'installing', 'updating', 'failed'].includes(m.state)}
                  {@const reach = reachText(m.reach ?? [])}
                  {#if reach.reaches}<p class="why reach">{reach.reaches}</p>{/if}
                  {#if reach.notes.length}
                    <ul class="why reach-notes">
                      {#each reach.notes as note (note)}<li>{note}</li>{/each}
                    </ul>
                  {/if}
                {/if}
                {#if (m.state === 'offline' || m.state === 'blocked') && m.waiting.length}
                  <p class="why">Waiting: {andList(m.waiting)}.</p>
                {/if}
                {#if canWrite && m.state === 'failed'}
                  <div><button type="button" class="btn primary" aria-label={`Retry ${andList(m.failed.map(f => f.name))} on ${m.host}`} disabled={!!busy[`retry:${m.agentId}`]} onclick={() => void retry(m)}>Retry</button></div>
                {:else if canWrite && m.state === 'needs-update'}
                  <div><button type="button" class="btn" aria-label={`Update reet on ${m.host}`} disabled={!!busy[`update:${m.agentId}`]} onclick={() => void askUpdate(m)}>Update reet</button></div>
                {/if}
                {#if canWrite && m.listed === false}
                  <!-- Enrolled with no inventory, so no card on Machines: this is the one place it can be removed. -->
                  <div><button type="button" class="btn quiet danger" aria-label={`Remove ${m.host}`} disabled={!!busy[`remove:${m.agentId}`]} onclick={() => (removing = m)}>Remove machine…</button></div>
                {/if}
              </li>
            {/each}
          </ul>
        {:else}
          <div class="first">
            <p class="first-title">Start with your first machine.</p>
            <p class="empty">Connect one, then choose Follow library on its Skills tab in Machines. Your Active skills go on it, and come off it when you archive them.</p>
            {#if canWrite}<a class="btn primary" href="/machines#add-machine">Add a machine</a>{/if}
          </div>
        {/if}
      </section>

      <section class="activity" aria-labelledby="sync-activity-title">
        <h2 id="sync-activity-title" class="label">Recent activity</h2>
        {#if activity.length}
          <ol aria-label="Recent activity">
            {#each activity as g, i (`${g.at}:${g.name}:${g.action}:${i}`)}
              {@const t = activityText(g)}
              <li><time datetime={new Date(g.at).toISOString()} title={formatWhen(g.at, timeZone, dateFormat)}>{ago(g.at, now)}</time><span>{t.lead}<strong>{t.name}</strong>{t.rest}</span></li>
            {/each}
          </ol>
        {:else}
          <p class="empty">Nowt yet. What your machines do with your skills shows here.</p>
        {/if}
      </section>
    </div>

  {/if}
</div>

{#if removing}
  <ConfirmDialog title={`Remove ${removing.host}?`} body={REMOVE_MACHINE_BODY} confirmLabel="Remove machine" danger onconfirm={() => { const m = removing; removing = null; if (m) void remove(m) }} oncancel={() => (removing = null)} />
{/if}

{#if removingCopy}
  <ConfirmDialog
    title={`Remove the copy of ${removingCopy.f.name}?`}
    body={`This deletes ${removingCopy.f.folder}/${removingCopy.f.name} on ${removingCopy.m.host}. If it differs from your library's copy, reet keeps it and says so.`}
    confirmLabel="Remove copy"
    danger
    onconfirm={() => { const r = removingCopy; removingCopy = null; if (r) void removeCopy(r.m, r.f) }}
    oncancel={() => (removingCopy = null)}
  />
{/if}

{#if removingAnyway}
  <ConfirmDialog
    title={`Remove the differing copy of ${removingAnyway.f.name}?`}
    body={`This deletes ${removingAnyway.f.folder}/${removingAnyway.f.name} on ${removingAnyway.m.host} even though it differs from your library's skill. Local work in that copy will be lost.`}
    confirmLabel="Remove anyway"
    danger
    onconfirm={() => { const r = removingAnyway; removingAnyway = null; if (r) void removeCopy(r.m, r.f, true) }}
    oncancel={() => (removingAnyway = null)}
  />
{/if}

{#if comparingCopy}
  <OwnCopyCompare
    m={comparingCopy.m}
    f={comparingCopy.f}
    onclose={() => (comparingCopy = null)}
    onused={(text) => { message = text; void read() }}
    onremoved={(text) => { comparingCopy = null; message = text; void read() }}
  />
{/if}

{#if softwareOpen}<FleetSoftware onclose={() => (softwareOpen = false)} />{/if}
{#if review}
  <UpdateReview agent={review.agent} releases={review.releases} initial={review.agent.version === 'dev' ? 'dev' : 'latest'} onconfirm={confirmUpdate} oncancel={() => (review = null)} />
{/if}

<style>
  .sync-page { display: flex; flex-direction: column; gap: 20px; }
  /* The link in the introduction. Padding of an inline link takes room for a finger and moves no line. */
  @media (pointer: coarse) { a:not(.btn) { padding-block: 14px; } }
  .notice { margin: 0; font-size: 0.9375rem; color: var(--ink-soft); }
  .notice:empty { display: none; }
  .notice.bad { color: var(--bad); }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr)); gap: 24px; align-items: start; }
  section { min-width: 0; border: 1px solid var(--line); border-radius: 14px; background: var(--card); padding: 16px 20px; }
  .label { margin: 0 0 4px; font: 500 0.875rem/1.4 var(--mono); letter-spacing: 0.1em; text-transform: uppercase; color: var(--muted); }
  .machines, .why, ol { list-style: none; margin: 0; padding: 0; }
  .machine { display: flex; flex-direction: column; gap: 6px; padding: 14px 0; border-top: 1px solid var(--line-soft, var(--line)); }
  .machine:first-child { border-top: 0; }
  .top { display: flex; justify-content: space-between; align-items: center; gap: 12px; flex-wrap: wrap; }
  h3 { margin: 0; font-size: 1.0625rem; font-weight: 600; overflow-wrap: anywhere; color: var(--ink); }
  .health { display: flex; align-items: baseline; gap: 8px; margin: 0; font-size: 0.875rem; font-weight: 500; color: var(--muted); overflow-wrap: anywhere; }
  .health[data-tone='ok'] { color: var(--good); }
  .health[data-tone='bad'] { color: var(--bad); }
  .health[data-tone='work'] { color: var(--info); }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: currentColor; flex: none; transform: translateY(-1px); }
  .why, .why li { margin: 0; font-size: 0.875rem; color: var(--ink-soft); overflow-wrap: anywhere; line-height: 1.45; }
  .why li { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  code { font-family: var(--mono); font-size: 0.875rem; }
  .btn, :global(.page-head .software) { min-height: 44px; }
  .switch { display: inline-flex; align-items: center; gap: 10px; min-height: 44px; padding: 0 4px; border: 0; background: none; color: var(--ink-soft); font: inherit; font-size: 0.875rem; cursor: pointer; border-radius: 8px; }
  .switch:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .switch[aria-busy='true'] { cursor: progress; }
  .switch-text { font-size: 0.875rem; color: var(--ink-soft); min-height: 44px; display: inline-flex; align-items: center; }
  .track { width: 40px; height: 24px; border-radius: 999px; background: var(--line-strong); position: relative; flex: none; transition: background-color 0.15s; }
  .track span { position: absolute; top: 3px; left: 3px; width: 18px; height: 18px; border-radius: 50%; background: var(--card); transition: left 0.15s var(--ease-out); }
  .track.on { background: var(--accent); }
  .track.on span { left: 19px; }
  ol li { display: flex; gap: 14px; padding: 10px 0; border-top: 1px solid var(--line-soft, var(--line)); font-size: 0.875rem; line-height: 1.45; color: var(--ink); }
  ol li:first-child { border-top: 0; }
  ol li span { min-width: 0; overflow-wrap: anywhere; }
  time { width: 76px; flex: none; color: var(--muted); font-family: var(--mono); font-size: 0.875rem; }
  .first { display: flex; flex-direction: column; align-items: flex-start; gap: 8px; padding: 8px 0 4px; }
  .first-title { margin: 0; font-weight: 600; color: var(--ink); }
  .first .btn { min-height: 44px; }
  .empty { margin: 8px 0; font-size: 0.875rem; color: var(--muted); }
  @media (prefers-reduced-motion: reduce) { .track, .track span { transition: none; } }
</style>

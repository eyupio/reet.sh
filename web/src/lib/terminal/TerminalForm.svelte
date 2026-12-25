<script lang="ts">
  import { onDestroy, tick, untrack } from 'svelte'
  import { titleFor, validateDir } from '../agentLaunch'
  import LaunchPage from '../LaunchPage.svelte'
  import Sentence from '../Sentence.svelte'
  import TerminalRuns from '../TerminalRuns.svelte'
  import type { RunsSource } from '../vmHost'
  import type { StartAgain } from './actOnStart.svelte'
  import { dismissStart, newStartId, postStart, readiness, SESSIONS_PER_ACCOUNT, SESSIONS_PER_MACHINE, TerminalError, validTerminalTitle, type FolderProject, type SessionStart, type StartAsk, type TerminalMachine, type TerminalSession } from './api'
  import { keptGone, terminalAsk, terminalFailure, VM_GONE } from './starts'

  // The New terminal page of Sessions: where the shell opens and what it is called. One press posts one start: the server
  // makes the microVM and the shell, and the start has a page of its own.
  let { machines, projects, sessions, agent, project, again, onstarted, onsignedout, onclose }: {
    machines: TerminalMachine[]
    projects: FolderProject[] | undefined
    /** Those of the account, for its limits. */
    sessions: TerminalSession[]
    /** The machine chosen at first, or ''. */
    agent: string
    /** The project whose folder is filled in. */
    project?: FolderProject
    /** A start that did not come to a shell, whose choices are filled in. The new one takes its place. */
    again?: StartAgain
    onstarted: (start: SessionStart) => void
    onsignedout: () => void
    onclose: () => void
  } = $props()

  const before = untrack(() => again), was = before?.form
  // A microVM takes no folder without a project. One whose project has gone is left without, and not moved to the machine.
  const first = untrack(() => ({ agent, dir: project?.dir ?? (was?.inVM ? '' : was?.dir ?? ''), projectId: project?.id }))
  let agentId = $state(first.agent), dir = $state(first.dir), projectId = $state(first.projectId ?? '')
  let title = $state(was?.title ?? ''), vm = $state(false), chosen = $state(false), from = $state<RunsSource>('github')
  let busy = $state(false), error = $state(''), button = $state<HTMLButtonElement>()
  // What was asked for when the answer was lost. The server may have it, so the next press asks for the same start again.
  let unheard = $state.raw<StartAsk>()
  const locked = $derived(busy || !!unheard)
  const machine = $derived(machines.find(item => item.agentId === agentId))
  // The form's own project may be edited elsewhere meanwhile: until a machine or a folder is chosen here, the form goes with it.
  $effect(() => { const p = projects?.find(p => p.id === projectId); if (p && !locked) { agentId = p.host; dir = p.dir } })
  // The one the form was opened on, or the one whose folder on that machine was typed.
  const its = $derived(projects?.find(p => p.id === projectId) ?? projects?.find(p => p.host === agentId && !!dir.trim() && p.dir === dir.trim()))
  // The microVM that the start before left, while nothing is chosen that it was not made for, and `kept` while it can be used too.
  let gone = $state(false)
  const made = $derived(vm && agentId === was?.agentId && its?.id === first.projectId && (!its || its.dir === was.dir) && from === (was.from ?? 'github') ? was.keptVM : undefined)
  const kept = $derived.by(() => {
    const there = projects?.find(p => p.id === made?.projectId)
    return made && there && !gone ? { agentId: made.agentId, name: made.host.split('.')[0], project: there } : undefined
  })
  // The machine that the shell would open on itself although the start before was in a microVM and nobody chose otherwise: it may
  // offer none for a while. The first press says so, and the next one means it.
  const strayed = $derived(was?.inVM && !vm && !chosen && (projectId || agentId === first.agent && dir.trim() === first.dir) ? machine?.host : undefined)
  let told = $state(false)
  $effect(() => { if (!strayed) told = false })
  const said = $derived(error || (strayed && told && !busy ? `The shell now opens on ${strayed} itself: press New terminal again if that is right.` : ''))
  // A shell started without a name is called what the controller would call it: Terminal, and its folder when it has one.
  const autoName = $derived(titleFor('', dir.trim()))
  const dirError = $derived(dir ? validateDir(dir) : null)
  const active = $derived(sessions.filter(item => ['creating', 'running', 'end_requested'].includes(item.state)))
  const activeHere = $derived(active.filter(item => item.agentId === (kept?.agentId ?? agentId)).length)
  const atLimit = $derived(activeHere >= SESSIONS_PER_MACHINE || active.length >= SESSIONS_PER_ACCOUNT)
  const off = $derived(busy || !unheard && (!validTerminalTitle(title.trim() || autoName) || !!dirError || !machine?.ready || machine.serverEnabled === false || atLimit))

  function chooseMachine(id: string) { agentId = id; dir = ''; projectId = ''; error = '' }
  let closed = false
  onDestroy(() => { closed = true })
  async function start() {
    if (off) return
    if (strayed && !told && !unheard) { told = true; error = ''; button?.focus(); return }
    const ask = unheard ?? terminalAsk({ agentId, title: title.trim() || autoName, dir, project: its, vm, from, kept }, newStartId())
    busy = true; error = ''
    try {
      const begun = await postStart(ask, AbortSignal.timeout(15000))
      if (before) await dismissStart(before.old, AbortSignal.timeout(15000)).catch(() => {}) // it stays among the starts
      if (!closed) onstarted(begun)
    } catch (e) {
      if (closed) return
      busy = false
      if (e instanceof TerminalError && e.status === 401) return onsignedout()
      const { lost, say } = terminalFailure(e, !!unheard)
      unheard = lost ? ask : undefined
      if (ask.agentId === was?.keptVM?.agentId && keptGone(e)) gone = true
      error = say
      await tick()
      button?.focus() // it was disabled meanwhile, which loses the focus
    }
  }
</script>

<LaunchPage title="New terminal session" {busy} onback={onclose}>
  <form class="create-form" onsubmit={event => { event.preventDefault(); void start() }}>
    <div class="terminal-fields">
      <h2>Where should the shell open?</h2>
      <label>Machine<select aria-label="Machine" value={agentId} disabled={locked} required onchange={event => chooseMachine(event.currentTarget.value)}>
        <option value="" disabled>Choose a machine…</option>
        {#each machines as item (item.agentId)}<option value={item.agentId}>{item.host}{item.ready ? '' : ' · Unavailable'}</option>{/each}
      </select></label>
      <label>Folder<input bind:value={dir} disabled={locked} oninput={() => { projectId = '' }} placeholder="Home folder (default)" aria-invalid={!!dirError} aria-describedby="terminal-folder-help" /></label>
      <p id="terminal-folder-help">{dirError || 'Leave empty for the machine’s home folder, or enter a full path starting with /.'}</p>
      <label>New session name<input bind:value={title} disabled={locked} maxlength="80" placeholder={autoName} aria-describedby="terminal-name-help" /></label>
      <p id="terminal-name-help">Optional. Left empty, the session is called {autoName}.</p>
    </div>
    <aside class="terminal-fields configuration">
      <h2>Configuration</h2>
      <TerminalRuns id="terminal-create" {machine} project={its} folder={dir} disabled={locked} {was} line={kept ? `${kept.name} is still there from last time, so the shell opens in it.` : made && projects ? VM_GONE : undefined} bind:chosen bind:vm bind:from />
      {#if !machine?.ready || machine.serverEnabled === false}<p role="status">{#if readiness(machine)}<Sentence text={readiness(machine)} />{:else}Choose a machine before creating a shell.{/if}</p>{/if}
      <p>{activeHere} / {SESSIONS_PER_MACHINE} active {kept ? `in ${kept.name}` : 'on this machine'} · {active.length} / {SESSIONS_PER_ACCOUNT} across your account{atLimit ? ' · Session limit reached' : ''}. Existing shells keep running when you switch or disconnect.</p>
    </aside>
    {#if said}<p class="error" role="alert"><Sentence text={said} /></p>{/if}
    <div class="terminal-actions">
      <button type="button" class="btn quiet" disabled={busy} onclick={onclose}>Cancel</button>
      <button class="btn primary" bind:this={button} disabled={off} aria-busy={busy}>{busy ? 'Creating…' : 'New terminal'}</button>
    </div>
  </form>
</LaunchPage>

<style>
  .create-form { display:grid; grid-template-columns:minmax(0,1fr); gap:20px; width:100%; text-align:left; align-items:start }
  .create-form label { display:grid; gap:6px; font-size:0.875rem }
  .create-form :is(input,select) { width:100%; min-width:0 }
  .create-form p { grid-column:1/-1; font-size:0.875rem; color:var(--muted); line-height:1.5; margin:0 0 16px; font-variant-numeric:tabular-nums }
  .create-form .error { margin:0; color:var(--bad) }
  .terminal-fields { display:grid; min-width:0; gap:10px }
  .terminal-fields.configuration { padding:18px; border-radius:12px; background:var(--card) }
  .terminal-fields h2 { margin:0; font:600 1.125rem/1.4 var(--sans) }
  .terminal-fields :is(input,select),.terminal-actions button { min-height:44px }
  .terminal-actions { grid-column:1/-1; display:flex; justify-content:space-between; gap:8px; border-top:1px solid var(--line); padding-top:16px }
  @media(min-width:900px) {
    .create-form { grid-template-columns:minmax(0,1.85fr) minmax(360px,1fr) }
    .terminal-actions { padding-right:64px }
  }
</style>

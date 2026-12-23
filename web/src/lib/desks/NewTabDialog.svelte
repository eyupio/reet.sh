<script lang="ts">
  import { onMount } from 'svelte'
  import { shell } from '../dialogShell'
  import FolderBrowser from '../home/FolderBrowser.svelte'
  import { validateFolderInput } from '../folderBrowser'
  import type { FolderProject, TerminalMachine } from '../terminal/api'
  import TerminalRuns from '../TerminalRuns.svelte'
  import type { RunsSource } from '../vmHost'
  import type { Split } from './tree'

  // New tab: a plain shell on a machine, in a folder (typed, or found with the machine's folder browser). It starts on the
  // focused pane's machine and folder. Opening it is the press that starts the shell; nothing starts before. A pane's
  // Choose a folder and Choose a machine use the same fields under their own title (`fixed` keeps the pane's machine).
  let { machines, agentId: startAgent = '', dir: startDir = '', title = 'New shell', aside = 'A plain shell, in the folder you choose. Desks are saved to your account, and opening one never starts a shell.', submit: submitLabel = 'Open tab', busyLabel = 'Opening…', fixed = false, browsing = false, beside: canBeside = false, splitChoices, recentFolders, projects, oncreate, onclose }: {
    machines: TerminalMachine[]
    /** The account's projects: given, the shell may start in a reet microVM (In a reet microVM / On the machine). */
    projects?: FolderProject[]
    splitChoices?: Split[]
    recentFolders?: ReadonlyMap<string, string>
    agentId?: string
    dir?: string
    title?: string
    aside?: string
    submit?: string
    busyLabel?: string
    /** The machine is the one given and cannot be changed. */
    fixed?: boolean
    /** The machine's folder browser is open from the start. */
    browsing?: boolean
    /** Offer to open the shell as a pane beside the focused one, on this tab, instead of in a tab of its own. */
    beside?: boolean
    /** Starts the shell and adds the tab, or the pane when `beside`; a refusal is thrown and shown here. `vm`: in a new
     *  reet microVM, with that project's code or none. */
    oncreate: (agentId: string, dir: string, place: 'tab' | Split, vm?: { project?: FolderProject; from: RunsSource }) => Promise<unknown>
    onclose: () => void
  } = $props()

  let dialog = $state<HTMLDialogElement>()
  const titleId = $props.id(), browseId = crypto.randomUUID(), folderErrorId = `${titleId}-folder-error`
  const usable = $derived(machines.filter(m => m.capabilities?.terminalEnabled !== false))
  // A fixed machine that cannot open a terminal is never swapped for another one: the dialog says so instead.
  const unavailable = $derived(fixed && !usable.some(m => m.agentId === startAgent))
  // svelte-ignore state_referenced_locally
  let agentId = $state(usable.some(m => m.agentId === startAgent) ? startAgent : fixed ? '' : (usable.find(m => m.ready)?.agentId ?? usable[0]?.agentId ?? ''))
  // svelte-ignore state_referenced_locally
  let dir = $state(agentId === startAgent ? startDir : '')
  // svelte-ignore state_referenced_locally
  let browse = $state(browsing), busy = $state(false), error = $state(''), folderBad = $state(false), failed = $state(false), where = $state<'tab' | Split>(splitChoices?.[0] ?? 'tab')
  let folderInput = $state<HTMLInputElement>()
  const machine = $derived(usable.find(m => m.agentId === agentId))
  const recentFolder = $derived(recentFolders?.get(agentId))
  const canBrowse = $derived(!!machine?.ready && !!machine.capabilities?.browse && !machine.capabilities.browseOff)
  const project = $derived(projects?.find(p => p.host === agentId && !!dir.trim() && p.dir === dir.trim()))
  let vm = $state(false), from = $state<RunsSource>('github')

  onMount(() => {
    dialog?.showModal()
    return () => dialog?.close()
  })
  function close() { if (busy) return; dialog?.close(); onclose() }
  async function submit(event: SubmitEvent) {
    event.preventDefault()
    if (busy || !machine || unavailable) return
    const folder = dir.trim()
    const problem = folder ? validateFolderInput(folder) : null
    if (problem) {
      folderBad = true; failed = false; error = problem
      folderInput?.focus()
      return
    }
    folderBad = false
    busy = true; error = ''
    try {
      await oncreate(machine.agentId, folder, canBeside || splitChoices ? where : 'tab', vm ? { project, from } : undefined)
      dialog?.close()
      onclose()
    } catch (e) {
      failed = true
      error = e instanceof Error && e.message ? e.message : 'That shell could not be started. Try again.'
    } finally { busy = false }
  }
</script>

<dialog bind:this={dialog} class="new-tab" use:shell={{ sheet: 'bottom' }} aria-labelledby={titleId} oncancel={event => { event.preventDefault(); close() }}>
  <form class="box" data-shell-card onsubmit={submit}>
    <h2 id={titleId}>{title}</h2>
    <p data-shell-aside>{aside}</p>
    {#if unavailable}
      <p class="bad" role="alert">This pane’s machine can’t open a terminal just now.</p>
    {:else if usable.length === 0}
      <p class="bad" role="alert">No machine can open a terminal yet.</p>
    {:else}
      <label class="field"><span>Machine</span>
        <select aria-label="Machine" disabled={fixed} bind:value={agentId} onchange={() => { dir = ''; browse = false; folderBad = false; error = '' }}>
          {#each usable as m (m.agentId)}<option value={m.agentId}>{m.host}{m.ready ? '' : ' · offline'}</option>{/each}
        </select>
      </label>
      <label class="field"><span>Folder <small>Leave empty for the machine’s home folder</small></span>
        <div class="folder"><input bind:this={folderInput} aria-label="Folder" bind:value={dir} aria-invalid={folderBad} aria-describedby={folderBad ? folderErrorId : undefined} placeholder="~/project" autocomplete="off" spellcheck="false" /><button type="button" class="btn" disabled={!canBrowse} title={canBrowse ? '' : 'This machine cannot list its folders just now.'} onclick={() => (browse = !browse)}>Browse</button></div>
        {#if folderBad}<p id={folderErrorId} class="bad" role="alert">{error}</p>{/if}
      </label>
      {#if projects}<TerminalRuns id={`${titleId}-runs`} {machine} {project} folder={dir} disabled={busy} bind:vm bind:from />{/if}
      {#if recentFolder && recentFolder !== dir}
        <button class="btn quiet recent-folder" type="button" title={recentFolder} onclick={() => { dir = recentFolder; error = ''; folderBad = false; folderInput?.focus() }}>Use last folder: {recentFolder}</button>
      {/if}
      {#if splitChoices && splitChoices.length > 1}<fieldset class="where"><legend>Split direction</legend>
        <label><input type="radio" name={`${titleId}-where`} value="right" bind:group={where} /> Right</label>
        <label><input type="radio" name={`${titleId}-where`} value="down" bind:group={where} /> Below</label>
      </fieldset>{/if}
      {#if canBeside}<fieldset class="where"><legend>Open it</legend>
        <label><input type="radio" name={`${titleId}-where`} value="tab" bind:group={where} /> In a new tab</label>
        <label><input type="radio" name={`${titleId}-where`} value="right" bind:group={where} /> Beside the focused pane</label>
      </fieldset>{/if}
      {#if browse && machine}<FolderBrowser agentId={machine.agentId} host={machine.host} session={browseId} start={dir} chosen={dir} serial={job => job()} onuse={picked => { dir = picked.path; browse = false }} />{/if}
    {/if}
    {#if error && !folderBad}<p class="bad" role="alert">{error}</p>{/if}
    <div class="actions" data-shell-foot>
      <button type="button" class="btn quiet" onclick={close}>Cancel</button>
      {#if usable.length === 0}
        <a class="btn primary" href="/machines#connect-machine">Connect a machine</a>
      {:else}
        <button type="submit" class="btn primary" disabled={!machine || unavailable || busy} aria-busy={busy}>{busy ? busyLabel : failed ? 'Try again' : canBeside && where === 'right' ? 'Open pane' : submitLabel}</button>
      {/if}
    </div>
  </form>
</dialog>

<style>
  dialog { width: min(520px, calc(100vw - 32px)); max-width: none; max-height: calc(100dvh - 32px); overflow-y: auto; overflow-x: hidden; padding: 0; border: 0; background: transparent; color: var(--ink); }
  dialog::backdrop { background: var(--scrim); }
  .box { display: flex; flex-direction: column; gap: 12px; padding: 24px; background: var(--card-raised); border: 1px solid var(--line-strong); border-radius: 16px; box-shadow: var(--shadow); }
  h2 { margin: 0; font: 600 1.5rem/1.15 var(--serif); letter-spacing: -0.02em; }
  p { margin: 0; color: var(--muted); }
  .field { display: flex; flex-direction: column; gap: 6px; font-weight: 600; }
  .where { border: 0; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 4px 20px; min-width: 0; }
  .where legend { padding: 0; margin-bottom: 6px; font-weight: 600; }
  .where label { display: inline-flex; align-items: center; gap: 8px; min-height: 44px; cursor: pointer; }
  .where input { accent-color: var(--accent); width: 18px; height: 18px; margin: 0; }
  .where input:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .field small { font-weight: 400; color: var(--muted); font-size: 14px; }
  .folder { display: flex; gap: 8px; }
  .folder input { flex: 1; font-family: var(--mono); }
  .recent-folder { align-self: flex-start; max-width: 100%; display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .bad { color: var(--bad); }
  .actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 8px; flex-wrap: wrap; }
  @media (max-width: 560px) {
    .box { padding: 20px; border-radius: 12px; }
    .actions { flex-direction: column-reverse; }
    .actions button { width: 100%; }
  }
</style>

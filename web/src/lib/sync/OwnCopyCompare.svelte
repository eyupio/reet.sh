<script lang="ts">
  import { onMount } from 'svelte'
  import { compareMachineCopy, machineCopyComparison, removeMachineCopy, useMachineCopyAsLibrary, type OwnCopyComparison, type SyncFailure, type SyncMachine } from '../api'
  import { describeError } from '../contentReview'
  import { shell } from '../dialogShell'
  import { copyDiffText, copyKindLabel } from './syncPage'

  let { m, f, onclose, onused, onremoved }: { m: SyncMachine; f: SyncFailure; onclose: () => void; onused: (message: string) => void; onremoved: (message: string) => void } = $props()
  const titleId = $props.id()
  let dialog = $state<HTMLDialogElement>()
  let comparison = $state<OwnCopyComparison>()
  let loadError = $state('')
  let message = $state('')
  let using = $state(false)
  let confirming = $state(false)
  let removing = $state(false)
  let confirmingRemove = $state(false)
  let destroyed = false

  async function load(signal?: AbortSignal) {
    if (!f.folder) return
    try {
      const next = await machineCopyComparison(m.agentId, f.folder, f.name, signal)
      if (destroyed) return
      comparison = next
      loadError = ''
    } catch (e) {
      if (!destroyed) loadError = describeError(e)
    }
  }

  onMount(() => {
    dialog?.showModal()
    if (f.folder) {
      void (async () => {
        try {
          await compareMachineCopy(m.agentId, f.folder!, f.name)
          await load()
        } catch (e) {
          if (!destroyed) loadError = describeError(e)
        }
      })()
    }
    const timer = setInterval(() => {
      if (!destroyed && comparison?.state === 'waiting') void load()
    }, 2000)
    return () => {
      destroyed = true
      clearInterval(timer)
      dialog?.close()
    }
  })

  async function useCopy() {
    if (!comparison?.copyDigest || !f.folder || using) return
    using = true
    loadError = ''
    try {
      await useMachineCopyAsLibrary(m.agentId, f.folder, f.name, comparison.copyDigest, comparison.libraryRevision ?? '')
      confirming = false
      message = `Your library skill now has the files of the copy in ${f.folder}/${f.name}.`
      onused(`Used the copy of ${f.name} as your library's skill. Other machines will get it.`)
    } catch (e) {
      loadError = describeError(e)
    } finally {
      using = false
    }
  }

  async function removeAnyway() {
    if (!f.folder || removing) return
    removing = true
    loadError = ''
    try {
      await removeMachineCopy(m.agentId, f.folder, f.name, true)
      confirmingRemove = false
      onremoved(`Asked ${m.host} to remove ${f.folder}/${f.name} even though it differs.`)
    } catch (e) {
      loadError = describeError(e)
    } finally {
      removing = false
    }
  }

  function close() {
    dialog?.close()
    onclose()
  }
</script>

<dialog bind:this={dialog} use:shell={{ sheet: 'bottom' }} aria-labelledby={titleId} oncancel={(e) => { e.preventDefault(); close() }}>
  <div class="box" data-shell-card>
    <h2 id={titleId}>Compare {f.name} on {m.host}</h2>
    <p><code>{f.folder}/{f.name}</code></p>
    {#if loadError}<p role="alert" class="bad">{loadError}</p>{/if}
    {#if message}<p role="status">{message}</p>{/if}
    {#if !comparison}
      <p role="status">Asking {m.host} for the copy's files…</p>
    {:else if comparison.state === 'waiting'}
      <p role="status">Waiting for {m.host} to send the copy's files…</p>
    {:else if comparison.state === 'error'}
      <p role="alert" class="bad">{comparison.error}</p>
    {:else}
      {#if comparison.changes.length === 0}
        <p>No file differences.</p>
      {:else}
        <ul class="changes" aria-label="File differences">
          {#each comparison.changes as c (c.path)}
            <li>
              <div class="file"><strong>{c.path}</strong><span>{copyKindLabel(c.kind)}</span></div>
              <pre>{copyDiffText(c)}</pre>
            </li>
          {/each}
        </ul>
      {/if}
      {#if confirming}
        <div class="confirm">
          <p>Replace your library's skill with this copy? The old library version is replaced, and other machines will receive the copy's files.</p>
          <div class="row">
            <button type="button" class="btn primary" disabled={using} onclick={() => void useCopy()}>{using ? 'Saving…' : 'Confirm use as library'}</button>
            <button type="button" class="btn quiet" disabled={using} onclick={() => (confirming = false)}>Cancel</button>
          </div>
        </div>
      {:else}
        <div class="row">
          <button type="button" class="btn" disabled={!comparison.copyDigest || using || !!message} onclick={() => (confirming = true)}>Use this copy as the library's skill…</button>
          <button type="button" class="btn quiet" onclick={close}>Close</button>
        </div>
      {/if}
    {/if}
    {#if !comparison || comparison.state === 'waiting' || comparison.state === 'error'}
      <div class="row"><button type="button" class="btn quiet" onclick={close}>Close</button></div>
    {/if}
    {#if f.folder}
      {#if confirmingRemove}
        <div class="confirm">
          <p>Delete the copy at {f.folder}/{f.name} on {m.host}? The files in it will be lost.</p>
          <div class="row">
            <button type="button" class="btn primary danger" disabled={removing} onclick={() => void removeAnyway()}>{removing ? 'Removing…' : 'Confirm remove'}</button>
            <button type="button" class="btn quiet" disabled={removing} onclick={() => (confirmingRemove = false)}>Cancel</button>
          </div>
        </div>
      {:else}
        <div class="row">
          <button type="button" class="btn quiet danger" disabled={!!message} onclick={() => (confirmingRemove = true)}>Remove anyway…</button>
        </div>
      {/if}
    {/if}
  </div>
</dialog>

<style>
  dialog { max-width: min(720px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); overflow-y: auto; overflow-x: hidden; padding: 0; border: 0; background: transparent; color: var(--ink); }
  dialog::backdrop { background: var(--scrim); }
  .box { padding: 24px; background: var(--card); border: 1px solid var(--line); border-radius: 16px; box-shadow: var(--shadow); overflow-wrap: anywhere; display: grid; gap: 10px; }
  h2 { margin: 0; font: 600 1.5rem/1.15 var(--serif); letter-spacing: -0.02em; overflow-wrap: anywhere; }
  p { margin: 0; color: var(--muted); overflow-wrap: anywhere; line-height: 1.45; font-size: 0.9375rem; }
  .bad { color: var(--bad); }
  code { font-family: var(--mono); font-size: 0.875rem; }
  .changes { list-style: none; margin: 0; padding: 0; display: grid; gap: 10px; }
  .changes li { border-top: 1px solid var(--line); padding-top: 10px; min-width: 0; }
  .file { display: flex; justify-content: space-between; gap: 12px; flex-wrap: wrap; font-size: 0.875rem; }
  .file span { color: var(--muted); }
  pre { margin: 6px 0 0; padding: 10px; max-height: 320px; overflow: auto; white-space: pre; background: var(--bg); border: 1px solid var(--line); border-radius: 8px; font: 0.875rem/1.5 var(--mono); color: var(--ink); }
  .row { display: flex; flex-wrap: wrap; gap: 8px; }
  .row .btn { min-height: 44px; }
  .confirm { border-top: 1px solid var(--line); padding-top: 10px; display: grid; gap: 8px; }
</style>

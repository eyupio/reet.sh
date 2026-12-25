<script lang="ts">
  import { onMount } from 'svelte'
  import { ApiError, controlSyncAgent } from './api'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import { maintenanceVMs, type MaintenanceVM } from './terminal/api'
  import { bytes } from './terminal/health'
  import { agoLabel } from './time'

  // Every reet microVM there is, on every machine: what uses it, why it is still there, and Destroy for the ones nothing
  // uses. Destroy is the one the Machines page uses, one VM at a time, so a copied folder's work is brought back first.
  let { onsignedout }: { onsignedout?: (e: unknown) => void } = $props()

  let vms = $state<MaintenanceVM[] | null>(null)
  let picked = $state<Record<string, boolean>>({})
  let refused = $state<Record<string, string>>({})
  let busy = $state(false), asking = $state(false)
  let message = $state(''), failed = $state(false)
  const life = new AbortController()

  const chosen = $derived((vms ?? []).filter(vm => !vm.usedBy && picked[vm.id]))
  const count = (n: number) => `${n} microVM${n === 1 ? '' : 's'}`
  const states = { running: 'running', off: 'shut down', away: 'not answering' }

  function fail(e: unknown, fallback: string) {
    if (life.signal.aborted) return
    if ((e as { status?: number })?.status === 401 && onsignedout) return onsignedout(e)
    failed = true
    message = e instanceof Error && e.message ? e.message : fallback
  }

  async function read() {
    const found = await maintenanceVMs(life.signal)
    // Ticked to begin with: what the scheduled clean-up would take in time. The rest is the person's to tick.
    for (const vm of found) picked[vm.id] ??= vm.automatic && !vm.usedBy
    vms = found
  }
  async function refresh() {
    if (busy) return
    busy = true; failed = false; message = ''; refused = {}
    try { await read() } catch (e) { fail(e, "Couldn't read your microVMs.") } finally { busy = false }
  }
  onMount(() => { void refresh(); return () => life.abort() })

  async function destroy() {
    const asked = chosen
    asking = false
    if (busy || !asked.length) return
    busy = true; failed = false; refused = {}
    let gone = 0
    try {
      // The list may be a while old, and what is running in a VM ends with it.
      await read()
      for (const [at, vm] of asked.entries()) {
        const now = vms?.find(one => one.id === vm.id)
        if (!now) continue
        if (now.usedBy) { refused[vm.id] = 'It came into use, so it was left.'; continue }
        message = `Destroying ${vm.name} on ${vm.host} (${at + 1} of ${asked.length})…`
        try { await controlSyncAgent(vm.id, 'destroy'); gone++ } catch (e) {
          if (e instanceof ApiError && e.status !== 401) refused[vm.id] = e.message
          else throw e
        }
      }
      await read()
      const left = Object.keys(refused).length
      failed = left > 0
      message = `Destroyed ${count(gone)}.${left ? ` ${left} could not be destroyed: the reason is beside ${left === 1 ? 'it' : 'each'}.` : ''}`
    } catch (e) { fail(e, "Couldn't destroy them just now.") } finally { busy = false }
  }
</script>

<div class="card">
  <h3>MicroVMs</h3>
  <p>reet makes a microVM for one session or one Factory pipeline, and destroys it once that is done. Any that are left are here.</p>
  <div class="row">
    <button type="button" class="btn" onclick={refresh} disabled={busy}>Refresh</button>
    {#if vms?.some(vm => !vm.usedBy)}<button type="button" class="btn danger" onclick={() => (asking = true)} disabled={busy || !chosen.length}>Destroy {chosen.length} selected…</button>{/if}
  </div>
  <p class="status" class:bad={failed} role="status" aria-live="polite">{message || (vms ? (vms.length ? `${count(vms.length)} on your machines.` : 'There are no microVMs on your machines.') : busy ? 'Reading your microVMs…' : '')}</p>
  {#if vms?.length}
    <ul class="list" aria-label="MicroVMs">{#each vms as vm (vm.id)}
      <li><label class:used={!!vm.usedBy}><input type="checkbox" aria-label={`${vm.name} on ${vm.host}`} bind:checked={() => !vm.usedBy && !!picked[vm.id], on => (picked[vm.id] = on)} disabled={busy || !!vm.usedBy} />
        <span><b>{vm.name}</b> <small>{vm.host} · {states[vm.state]}{vm.project ? ` · ${vm.project}` : ''} · {vm.lastUsed ? `last used ${agoLabel(vm.lastUsed)}` : 'no session yet'}{vm.diskBytes ? ` · ${bytes(vm.diskBytes)} on disk` : ''}</small>
        <small>{vm.usedBy || vm.because}</small>
        {#if refused[vm.id]}<small class="bad">✕ {refused[vm.id]}</small>{/if}</span></label></li>
    {/each}</ul>
  {/if}
</div>

{#if asking}
  <ConfirmDialog
    title={`Destroy ${count(chosen.length)}?`}
    body={`This deletes ${chosen.length === 1 ? 'its disk' : 'their disks'}. Work in ${chosen.length === 1 ? 'it' : 'them'} that isn’t on GitHub is lost, and it cannot be undone.`}
    confirmLabel={`Destroy ${count(chosen.length)}`}
    danger
    onconfirm={() => void destroy()}
    oncancel={() => (asking = false)}
  >
    <ul class="names">{#each chosen as vm (vm.id)}<li>{vm.name} on {vm.host}{vm.project ? ` · ${vm.project}` : ''}</li>{/each}</ul>
  </ConfirmDialog>
{/if}

<style>
  .names { margin: 12px 0 0; padding-left: 20px; max-height: 240px; overflow-y: auto; }
</style>

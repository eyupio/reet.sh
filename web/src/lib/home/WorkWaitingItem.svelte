<script lang="ts">
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import { actOnProjectWork, listProjectWork, TerminalError, type ProjectWork } from '../terminal/api'

  // Work a reet microVM brought back beside a project's folder, in Home's "Waiting for you" list: the same parts as a
  // session item (chip, title, where, one sentence, buttons). A machine's refusal is shown here and the item stays.
  let { work, layout, onchanged }: {
    work: ProjectWork
    layout: 'card' | 'row'
    onchanged?: (remaining: ProjectWork[]) => void
  } = $props()

  const failed = $derived(!work.branch && !work.patch)
  const kept = $derived(work.branch ? 'Keep branch' : 'Keep patch')
  const name = $derived(work.branch || work.patch.split('/').pop())
  const line = $derived(failed ? '' : `${work.projectName} on ${work.machine || work.host} · ${name} · ${work.files} ${work.files === 1 ? 'file' : 'files'} changed`)
  let busy = $state(false), refusal = $state(''), confirming = $state(false)

  async function act(action: 'merge' | 'keep' | 'discard') {
    busy = true
    refusal = ''
    try { onchanged?.(await actOnProjectWork(work.id, action)) } catch (e) {
      // Gone already (merged or discarded from another page): the list is read again and this item leaves it.
      if (e instanceof TerminalError && e.status === 404) { try { onchanged?.(await listProjectWork()); busy = false; return } catch { /* Say what the machine said. */ } }
      refusal = e instanceof Error ? e.message : 'That did not work.'
    }
    busy = false
  }
</script>

<article class="item" class:row={layout === 'row'}>
  <div class="text">
    <h3 class="title">Changes ready</h3>
    {#if failed}
      <p class="where">{work.projectName} on {work.machine || work.host} · {work.vm}</p>
      <p class="said">{work.failure}</p>
    {:else}
      <p class="said">{line}</p>
      {#if work.failure}<p class="said">{work.failure}</p>{/if}
      {#if work.names.length}<p class="where">{work.names.join(', ')}</p>{/if}
    {/if}
    {#if refusal}<p class="said bad" role="alert">{refusal}</p>{/if}
  </div>
  <div class="buttons" data-floating-clearance="avoid">
    {#if failed}
      <button type="button" class="btn" disabled={busy} onclick={() => act('keep')}>Dismiss</button>
    {:else}
      <button type="button" class="btn primary" disabled={busy} onclick={() => act('merge')}>Merge</button>
      <button type="button" class="btn" disabled={busy} onclick={() => act('keep')}>{kept}</button>
      <button type="button" class="btn" disabled={busy} onclick={() => (confirming = true)}>Discard</button>
    {/if}
  </div>
</article>

{#if confirming}
  <ConfirmDialog title="Discard this work?" body={`${work.branch ? `The branch ${work.branch}` : 'The patch'} will be deleted from ${work.machine || work.host}. Your folder is not changed.`}
    confirmLabel="Discard" danger onconfirm={() => { confirming = false; void act('discard') }} oncancel={() => (confirming = false)} />
{/if}

<style>
  .item{display:grid;grid-template-columns:minmax(0,1fr);gap:8px;min-width:0;box-sizing:border-box;padding:14px 16px;border:1px solid var(--line);border-radius:10px;background:var(--card);color:var(--ink);text-align:left}
  .item.row{grid-template-columns:minmax(0,1fr) auto;align-items:start;column-gap:16px;border:0;border-radius:0;background:none}
  .title{min-width:0;margin:0;font:inherit;font-weight:700;overflow-wrap:anywhere}
  .text{display:grid;gap:4px;min-width:0}
  .where{min-width:0;margin:0;color:var(--muted);font-size:0.875rem;line-height:1.4;overflow-wrap:anywhere}
  .said{min-width:0;margin:0;color:var(--ink);font-size:0.875rem;line-height:1.4;overflow-wrap:anywhere}
  .said.bad{color:var(--bad)}
  .buttons{display:flex;flex-wrap:wrap;gap:8px;justify-content:flex-end}
  .buttons .btn{min-height:44px}
</style>

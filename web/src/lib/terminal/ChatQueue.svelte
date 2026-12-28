<script lang="ts">
 import { untrack } from 'svelte'
 import { chatQueue, TerminalError, chatQueueChange, type ChatControls, type ServerQueuedMessage } from './api'

 let { sessionId, controls, active, reloadKey = '' }: { sessionId: string; controls: ChatControls | null; active: boolean; /** The queue is read again at once when this changes. */ reloadKey?: string } = $props()
 let queue = $state<ServerQueuedMessage[]>([]), problem = $state(''), refused = $state(''), busy = $state(false)
 let editing = $state(''), editText = $state(''), confirmed = $state<Record<string, boolean>>({})
 const canSteer = $derived(!!controls?.working && controls.steering && !controls.waiting && !controls.compacting && !controls.configuring)
 $effect(() => {
  const id = sessionId, key = reloadKey
  void key
  const life = new AbortController()
  let timer: ReturnType<typeof setTimeout>
  async function refresh() {
   try { const items = await chatQueue(id, life.signal); if (!life.signal.aborted) { queue = items; problem = ''; if (!items.length) refused = '' } }
   catch (e) { if (!life.signal.aborted) problem = e instanceof TerminalError ? e.message : 'The queue could not be loaded.' }
   if (!life.signal.aborted) timer = setTimeout(refresh, 1500)
  }
  untrack(() => { void refresh() })
  return () => { life.abort(); clearTimeout(timer) }
 })
 // In a phone's focus mode the queue is one line that opens (SessionScreen's rule shows the summary and hides the list
 // until then). What needs the person is said on that line, so a message that was not sent is never out of sight.
 let open = $state(false)
 const stuck = $derived(queue.filter(item => item.state === 'failed' || item.state === 'uncertain').length)
 const next = $derived(queue.find(item => item.state !== 'failed' && item.state !== 'uncertain') ?? queue[0])
 const listId = $derived(`${sessionId}-queued`)
 async function change(item: ServerQueuedMessage, action: string) {
  if (busy) return
  busy = true; refused = ''
  try {
   queue = await chatQueueChange(sessionId, item, action, action === 'edit' ? editText : '', confirmed[item.id] === true)
   editing = ''; confirmed = {}
  } catch (e) { refused = e instanceof TerminalError ? e.message : 'That queued message could not be changed.' }
  finally { busy = false }
 }
</script>

{#if queue.length || problem || refused}
 <section class="server-queue" class:open aria-label="Queued messages">
  <button type="button" class="queue-summary" aria-expanded={open} aria-controls={listId} onclick={() => open = !open}>
   <strong>Queued {queue.length}</strong>
   {#if stuck || problem || refused}<span class="needs">{problem ? 'could not be loaded' : refused ? 'not changed' : `${stuck} not sent`}</span>{/if}
   {#if next}<span class="next">{next.origin ? 'Gaffer: ' : ''}{next.text || 'Image only'}</span>{/if}
   <span class="chev" aria-hidden="true">{open ? '▴' : '▾'}</span>
  </button>
  <header><strong>Queued <span>{queue.length}</span></strong><small>{queue.length && queue.every(item => item.state === 'failed') ? 'Not sent. Retry or remove.' : 'Saved here. Sends between turns.'}</small></header>
  {#if problem || refused}<p role="alert">{refused || problem}</p>{/if}
  <ol id={listId}>{#each queue as item (item.id)}
   <li>
    <p class="text">{item.text || 'Image only'}{#if item.images.length} <small>· {item.images.length} image{item.images.length === 1 ? '' : 's'}</small>{/if}</p>
    {#if item.note}<p class:unsent={item.state === 'uncertain' || item.state === 'failed'} role="status">{item.note}</p>{/if}
    {#if item.origin}<p class="origin">Gaffer/MCP instruction · Manage through Worker messages</p>{/if}
    {#if !item.origin&&item.state === 'uncertain'}<label class="confirm"><input type="checkbox" bind:checked={confirmed[item.id]} /> I checked the chat. Retrying may send this twice.</label>{/if}
    {#if editing === item.id}
     <label>Edit message<textarea aria-label="Edit queued message" bind:value={editText}></textarea></label>
     <button disabled={busy} onclick={() => void change(item, 'edit')}>Save message</button>
     <button disabled={busy} onclick={() => { editing = '' }}>Cancel edit</button>
    {:else if item.state !== 'sending'}
     <div class="actions">
      {#if !item.origin}
      {#if item.state === 'queued'}
       {#if canSteer && active}<button disabled={busy} onclick={() => void change(item, 'send')}>Send now</button>{/if}
       {#if controls?.working && active}<button disabled={busy || controls.configuring || item.intent === 'stopping'} onclick={() => void change(item, 'stop')}>Stop and send</button>{/if}
      {:else}
       <button disabled={busy || !active || item.state === 'uncertain' && !confirmed[item.id]} onclick={() => void change(item, 'retry')}>Retry</button>
      {/if}
      {#if item.state !== 'uncertain'}<button disabled={busy} onclick={() => { editing = item.id; editText = item.text }}>Edit</button>{/if}
      {/if}
      <button disabled={busy} onclick={() => void change(item, 'remove')}>Remove</button>
     </div>
    {/if}
   </li>
  {/each}</ol>
 </section>
{/if}

<style>
 .server-queue { flex: 0 1 auto; min-height: 3.5rem; max-height: 15rem; overflow: auto; padding: 10px; margin-bottom: 8px; border: 1px solid var(--line); border-radius: 10px; background: var(--bg-sunk); font-size: 14px; }
 header, .actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
 /* Shown only in focus mode. */
 .queue-summary { display: none; align-items: center; gap: 8px; width: 100%; min-height: 44px; padding: 4px 10px; border: 0; border-radius: 10px; background: none; text-align: left; }
 .queue-summary strong { flex: none; }
 .queue-summary .needs { flex: none; color: var(--bad); font-weight: 600; }
 .queue-summary .next { flex: 1 1 0; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); }
 .queue-summary .chev { flex: none; color: var(--muted); }
 .queue-summary:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
 header { justify-content: space-between; }
 small { color: var(--muted); }
 ol { margin: 6px 0 0; padding: 0; list-style: none; }
 li { padding: 8px; margin-top: 4px; border-radius: 6px; background: var(--card); }
 p { margin: 0 0 6px; color: var(--muted); }
 .text { color: var(--ink); white-space: pre-wrap; overflow-wrap: anywhere; }
 .unsent { color: var(--bad); }
 button { min-height: 30px; padding: 3px 8px; border: 1px solid var(--line); border-radius: 5px; background: var(--card); color: var(--ink); cursor: pointer; font: inherit; }
 button:disabled { opacity: .5; cursor: default; }
 /* On a touch screen every button and the retry check are 44 px. */
 @media (pointer: coarse) { button { min-width: 44px; min-height: 44px; } .confirm { display: flex; align-items: center; gap: 8px; min-height: 44px; } .confirm input { flex: none; width: 24px; height: 24px; margin: 0; } }
 label { display: block; margin-bottom: 8px; }
 textarea { display: block; width: 100%; min-height: 4rem; margin-top: 4px; background: var(--bg-sunk); color: var(--ink); border: 1px solid var(--line); border-radius: 5px; font: inherit; }
</style>

<script lang="ts">
  import { onMount } from 'svelte'
  import ContextSharing from './ContextSharing.svelte'
  import WorkerMessaging from './WorkerMessaging.svelte'
  import { getContextSettings, sessionChoiceLabel, type SessionChoice } from './api'
  let { contextPath,workerPath,timeZone='',dateFormat='locale' }: {contextPath:string;workerPath:string;timeZone?:string;dateFormat?:string}=$props()
  // One session is chosen here and drives both the read grant and the message grant, so it is picked once.
  let sessions=$state<SessionChoice[]>([]),selected=$state(''),ready=$state(false),error=$state('')
  const chosen=$derived(sessions.find(s=>s.id===selected))
  const ended=$derived(!!chosen?.state&&chosen.state!=='running')
  onMount(()=>{
    let gone=false
    getContextSettings(`${contextPath}?sessionId=`).then(v=>{if(gone)return;sessions=v.sessions??[];selected=sessions.find(s=>!s.state||s.state==='running')?.id??'';ready=true},e=>{if(!gone){error=e instanceof Error?e.message:'Could not list sessions.';ready=true}})
    return()=>{gone=true}
  })
</script>

<section class="session-access" aria-label="Session access">
  <p class="lead">Choose a session, then what this client may do with it. Reading it and messaging it are separate permissions.</p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if ready}
    <label class="pick">Session<select aria-label="Session" bind:value={selected}>
      <option value="">No session: account activity counts only</option>
      {#each sessions as session}<option value={session.id}>{sessionChoiceLabel(session)}</option>{/each}
    </select></label>
    <h3>Read it</h3>
    <ContextSharing path={contextPath} session={selected} {timeZone} {dateFormat} />
    <h3>Send it messages</h3>
    {#if selected}
      <WorkerMessaging path={workerPath} session={selected} blocked={ended?'This session has ended, so it cannot take a message.':''} {timeZone} {dateFormat} />
    {:else}
      <p class="hint">Choose a session to allow messages. A message goes to one session, not to the account.</p>
    {/if}
  {:else if !error}
    <p role="status">Reading sessions…</p>
  {/if}
</section>

<style>
  .session-access{display:grid;gap:14px;min-width:0;font-size:14px;line-height:1.5}
  p{margin:0}.hint{color:var(--muted)}.error{color:var(--bad)}
  .pick{display:grid;gap:8px}
  select{font:inherit;min-height:44px;min-width:0;max-width:100%;border:1px solid var(--line);border-radius:8px;padding:8px;background:var(--bg);color:var(--ink)}
  h3{font:600 20px var(--serif);margin:6px 0 0}
</style>

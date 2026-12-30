<script lang="ts">
  import { chatAnswer, chatApproval } from '../terminal/api'
  import { signalAttentionChanged } from '../attentionSignal'
  import { diffClass } from '../chat'
  import type { NeedCard } from '../home'
  import ClosesIn from './ClosesIn.svelte'

  // One unanswered tool approval on a Needs you card (Home and the bell): what the agent wants to run, and Allow once /
  // Deny without opening the chat. The list holds only the start of a long command, so the card reads the rest: until all
  // of it is shown, and always when the machine itself cut it short, it cannot be allowed here.
  let { sessionId, approval, onanswered, onyolo, standing = false, compact = false }: {
    sessionId: string
    approval: NonNullable<NeedCard['approval']>
    onanswered?: () => void | Promise<void>
    /** When given, a Switch to YOLO button is offered: the owner confirms, switches the outcome and allows this one. */
    onyolo?: () => void
    /** Shows an edit's change too, and offers to allow the same command or file for the rest of the session. */
    standing?: boolean
    compact?: boolean
  } = $props()

  const uid = $props.id()
  let busy = $state(false)
  let failed = $state(false)

  async function answer(allow: boolean, forSession = false) {
    if (busy) return
    busy = true
    failed = false
    try {
      await chatAnswer(sessionId, approval.permissionId, allow, forSession)
      signalAttentionChanged()
    } catch {
      failed = true
    }
    try { await onanswered?.() } finally { busy = false }
  }

  let whole = $state<{ id: string; command: string; diff: string } | null>(null)
  const edit = $derived(standing && !approval.command && !!approval.path)
  const cutId = $derived(approval.truncated || edit ? approval.permissionId : '')
  $effect(() => {
    const id = cutId
    if (!id) return
    const stop = new AbortController()
    chatApproval(sessionId, id, stop.signal)
      .then(read => { if (!stop.signal.aborted && !read.truncated && (read.command || edit)) whole = { id, command: read.command, diff: read.diff ?? '' } })
      .catch(() => { /* the note says to open the chat */ })
    return () => stop.abort()
  })
  const read = $derived(whole && whole.id === cutId ? whole : null)
  const full = $derived(read?.command ?? ''), diff = $derived(read?.diff ?? '')
  const partial = $derived(approval.truncated && !full && !diff)
  const detail = $derived(full || approval.command || approval.path)
  // Only what is shown whole can be allowed again unseen; an edit is not until its change has been read.
  const again = $derived(standing && !partial && !!detail && (!edit || !!diff))
</script>

<div class="approval" class:compact data-floating-clearance="avoid">
  <span class="what">{approval.title}{approval.queued > 0 ? ` · ${approval.queued} more waiting` : ''}</span>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex (it scrolls, so the keyboard must reach it) -->
  {#if detail}<code class="cmd" role="region" aria-label="What it asks to do" tabindex="0">{detail}</code>{/if}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex (it scrolls, so the keyboard must reach it) -->
  {#if diff}<pre class="cmd diff" role="region" aria-label="What it changes" tabindex="0">{#each diff.split('\n') as line, i (i)}<span class={diffClass(line)}>{line || ' '}</span>{/each}</pre>{/if}
  {#if partial}<span class="note">Too long to show here. <a href={`/sessions?session=${encodeURIComponent(sessionId)}`}>Open the chat</a> to read it all.</span>{:else if full || diff}<span class="note">This is all of it. Scroll to read to the end.</span>{/if}
  <ClosesIn closesAt={approval.closesAt} />
  <div class="answers">
    <button type="button" class="btn allow" disabled={busy || partial} onclick={() => void answer(true)}>Allow once</button>
    <button type="button" class="btn deny" disabled={busy} onclick={() => void answer(false)}>Deny</button>
    {#if again}<button type="button" class="btn deny" disabled={busy} aria-describedby={`${uid}-standing`} onclick={() => void answer(true, true)}>{full || approval.command ? 'Allow this command for this session' : 'Allow this file for this session'}</button>{/if}
    {#if onyolo}<button type="button" class="btn deny" disabled={busy || partial} onclick={onyolo}>Switch to YOLO…</button>{/if}
  </div>
  {#if again}<span class="note" id={`${uid}-standing`}>Allowing it for this session keeps applying after this answer.</span>{/if}
  <span class="status" role="status">{failed ? 'That answer was not sent. Open the chat to try again.' : ''}</span>
</div>

<style>
  .approval { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .what { font-size: 14px; font-weight: 600; color: var(--ink); overflow-wrap: anywhere; }
  .cmd {
    display: block; max-height: min(30vh, 14em); overflow: auto; padding: 4px 6px; border-radius: 6px;
    background: var(--card-raised); border: 1px solid var(--line-soft, var(--line));
    font: 14px/1.4 var(--mono, monospace); color: var(--ink); overflow-wrap: anywhere; white-space: pre-wrap;
  }
  .diff { margin: 0; white-space: pre; overflow-wrap: normal; }
  .diff .line { display: block; min-height: 1.4em; }
  .diff .line.add { color: var(--good); }
  .diff .line.del { color: var(--bad); }
  .diff .line.hunk { color: var(--info); }
  .diff .line.meta { color: var(--muted); }
  .note { font-size: 14px; color: var(--muted); }
  .note a { color: var(--accent-text); }
  .answers { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 2px; }
  .btn {
    display: inline-flex; align-items: center; justify-content: center; min-height: 36px; padding: 0 12px;
    border-radius: 8px; font: 500 14px/1 var(--sans); cursor: pointer;
  }
  .btn:disabled { opacity: 0.55; cursor: not-allowed; }
  .allow { border: 1px solid var(--accent); background: var(--accent); color: var(--accent-ink); }
  .deny { border: 1px solid var(--line-strong, var(--line)); background: transparent; color: var(--ink); }
  .deny:hover:not(:disabled) { background: var(--card-raised); }
  .status { font-size: 14px; color: var(--bad); min-height: 0; }
  .status:empty { display: none; }
  .compact .btn { min-height: 32px; font-size: 14px; padding: 0 10px; border-radius: 7px; }
  @media (pointer: coarse) { .note a { display: inline-flex; align-items: center; min-height: 44px; } }
  @media (pointer: coarse), (max-width: 1099px) {
    .btn { min-height: 48px; flex: 1 1 0; white-space: nowrap; }
    .compact .btn { min-height: 44px; }
  }
</style>

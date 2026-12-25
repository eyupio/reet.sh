<script lang="ts">
  import { onDestroy, tick, untrack } from 'svelte'
  import Sentence from '../Sentence.svelte'
  import { toolName } from '../agentLaunch'
  import { gafferChatEntry } from '../gafferContext'
  import { sessionHref, startImage, type SessionStart, type StartMessage } from './api'
  import { messageProblem } from './chatAttachments'
  import ChatComposer from './ChatComposer.svelte'
  import ImageLightbox from './ImageLightbox.svelte'
  import StartSteps from './StartSteps.svelte'
  import { messageNote, reached, sentAs, START_MESSAGE_BYTES, startTone, startWord, takesMessages, type StartAction, type StartLeft, type StartPicture, type StartWriting } from './starts'
  import UserBubble from './UserBubble.svelte'

  // What stands where a session's chat or terminal will: the prompt as its first message, the steps under it, and for a
  // chat the box to write in. One instance is one start with every later try of it, whose pictures are the same.
  let { start, writing, runs = false, project, busy = false, lost = '', gone = false, onact, onsend }: {
    /** Undefined before the first answer. */
    start?: SessionStart
    /** What is written to it, which outlives this page. */
    writing: StartWriting
    /** `sessionRuns` of it. */
    runs?: boolean
    project?: string
    busy?: boolean
    lost?: string
    /** The server no longer holds it; `start` is what was last seen of it, by `letGo`. */
    gone?: boolean
    /** `from` is the button that was pressed. */
    onact: (action: StartAction, from?: HTMLElement) => void
    /** Sends `writing.message` to it, and says there what became of it. */
    onsend: () => Promise<void>
  } = $props()

  let pictures = $state.raw<(StartPicture | null)[]>(), left = false
  let lightbox = $state<{ items: StartPicture[]; index: number } | null>(null)
  // A terminal shows no prompt, and so no pictures of it.
  // The server lets go of the pictures of one that is over, but not of those drawn here already.
  const request = $derived(start?.requestId), count = $derived(start?.structured ? start.images?.length || pictures?.length || 0 : 0)
  // Decoded before it is drawn, so that it has its height at once.
  async function picture(of: string, n: number, signal: AbortSignal): Promise<StartPicture | null> {
    let url = ''
    try {
      const file = await startImage(of, n, signal)
      url = URL.createObjectURL(file)
      const image = new Image()
      image.src = url
      await image.decode()
      return { url, name: `picture ${n + 1}`, file }
    } catch { URL.revokeObjectURL(url); return null }
  }
  $effect(() => {
    // Another try has the same ones, under an id of its own.
    if (!request || !count || untrack(() => pictures?.length)) return
    const of = request, reading = new AbortController()
    // The steps wait for the pictures over them, which would push them down, but not for long.
    const late = setTimeout(() => { pictures ??= [] }, 1000)
    void Promise.all(Array.from({ length: count }, (_, n) => picture(of, n, reading.signal))).then(all => {
      if (reading.signal.aborted) letGo(all)
      else pictures = all
    })
    return () => { reading.abort(); clearTimeout(late) }
  })
  const letGo = (all: (StartPicture | null)[] = []) => { for (const one of all) if (one) URL.revokeObjectURL(one.url) }
  onDestroy(() => { if (!left) letGo(pictures) })

  const prompt = $derived(start?.launch?.prompt ?? '')
  const drawn = $derived(!!start?.launch && (!count || !!pictures))
  const restarted = $derived(start?.code === 'start_restarted')

  let stage = $state<HTMLElement>(), notice = $state<HTMLElement>()
  // Under a prompt that is longer than the page, the steps are what is looked at first.
  $effect(() => { if (drawn && stage) stage.scrollTop = stage.scrollHeight })
  // The steps go with their buttons, which must not take the keyboard's place on the page with them.
  $effect.pre(() => { if (gone && stage?.contains(document.activeElement)) void tick().then(() => notice?.focus({ preventScroll: true })) })

  const id = $props.id()
  let input = $state<HTMLTextAreaElement>()
  const sending = $derived(!!writing.out)
  const takes = $derived(!!start && !gone && takesMessages(start))
  // A started one has only those that its chat did not take, and its session is about to have the page.
  let waiting = $state.raw<StartMessage[]>([])
  $effect.pre(() => { if (start?.state !== 'started') waiting = start?.messages ?? [] })
  // Its answer was lost, but the start has it.
  $effect(() => {
    const theirs = start?.messages, { message, out } = writing
    if (!out && message && theirs?.some(their => their.id === message.id)) untrack(() => reached(writing))
  })
  async function send() {
    const now = writing, words = now.text.trim()
    if (!words || !takes || sending) return
    now.problem = messageProblem(words, START_MESSAGE_BYTES)
    if (now.problem) return
    if (!sentAs(now)) now.message = { id: crypto.randomUUID(), text: words }
    await onsend()
    if (now.message) return
    await tick()
    stage?.scrollTo({ top: stage.scrollHeight })
  }
  // What is written here goes to its chat first.
  function follow(event: MouseEvent) {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.button !== 0) return
    event.preventDefault(); onact('open')
  }
  function keydown(event: KeyboardEvent) {
    if (event.key !== 'Enter' || event.shiftKey || event.isComposing) return
    event.preventDefault(); void send()
  }

  /** What the chat that takes its place goes on with. Its pictures are the chat's from here on. */
  export function leave(): StartLeft {
    left = true
    const { scrollTop = 0, scrollHeight = 0, clientHeight = 0 } = stage ?? {}
    return {
      text: writing.text, sentAs: sentAs(writing),
      cursor: [input?.selectionStart ?? 0, input?.selectionEnd ?? 0, input?.selectionDirection ?? 'none'], scroll: input?.scrollTop ?? 0, focused: !!input && input === document.activeElement,
      top: scrollTop, atEnd: scrollHeight - scrollTop - clientHeight < 80, pictures: pictures ?? [],
    }
  }
</script>

<div class="start-view">
  {#if start?.structured}
    <!-- The chat's own strip, so that what is under it is where it will be in the chat. The steps say all this to a screen reader. -->
    <div class="chat-status plain" class:entry={!!$gafferChatEntry} data-status={startTone(start)} aria-hidden="true"><span class="dot"></span><strong>{startWord(start)}</strong></div>
  {/if}
  <!-- `log` has the chat's own spacing in the phone's focus mode. -->
  <div class="start-stage log" class:terminal={start && !start.structured && !gone} bind:this={stage}>
    {#if drawn && start?.structured && (prompt || count)}
      <UserBubble text={prompt} images={Array.from({ length: count }, (_, n) => ({ ref: `Picture ${n + 1}`, preview: pictures?.[n] ?? null }))} onpreview={(items, index) => { lightbox = { items, index } }} />
    {/if}
    {#if drawn && start && !gone}
      <StartSteps {start} {runs} frame={start.structured ? 'card' : 'terminal'} {project} {busy} {lost} {onact} />
    {/if}
    {#if drawn && waiting.length}
      <section class="waiting" aria-label="Queued messages">
        <header><strong>Queued <span>{waiting.length}</span></strong><small>{takes ? 'Saved here. Sent once it starts.' : gone && start?.uncertain ? '' : 'Not sent.'}</small></header>
        <ol>{#each waiting as message (message.id)}<li>{message.text}</li>{/each}</ol>
      </section>
    {/if}
    <!-- Always in the page, so that what is put into it is said. -->
    <div class="news" role="status">{#if gone}
      <div class="gone" tabindex="-1" bind:this={notice}>
        <p>{restarted ? 'reet restarted while this was starting.' : 'reet no longer holds this start. If its session began, it is under Sessions.'}</p>
        {#if restarted && start?.by === 'browser'}<button type="button" class="btn primary" onclick={event => onact('change', event.currentTarget)}>Change the setup</button>
        {:else if start?.session}<a class="btn" href={sessionHref(start.session)} onclick={follow}>Open session</a>
        <!-- In a tab of its own beside what 'Change the setup' fills in, which is only on this page. -->
        {:else}<a class="btn" href="/sessions" target={start?.by === 'browser' ? '_blank' : undefined} rel="noopener">Sessions{#if start?.by === 'browser'}<span class="vh"> (opens in a new tab)</span>{/if}</a>
          {#if start?.by === 'browser'}<button type="button" class="btn quiet" onclick={event => onact('change', event.currentTarget)}>Change the setup</button>{/if}
        {/if}
      </div>
    {:else if lost && !drawn}<p class="lost">{lost}</p>{/if}</div>
  </div>
  {#if start?.launch && start.structured && start.by === 'browser'}
    <!-- Read only while it is off: what is in it stays, to be read, copied or sent later, and so does the cursor. -->
    <ChatComposer {id} label={`Message ${toolName(start.tool)}`} bind:value={writing.text} bind:input placeholder={takes ? `Add anything you forgot. ${toolName(start.tool)} reads it after your prompt.` : undefined} readonly={!takes || sending} onkeydown={keydown} aria-describedby={`${id}-note`}>
      {#snippet above()}{#if writing.problem}<p class="problem" role="alert"><Sentence text={writing.problem} /></p>{/if}{/snippet}
      {#snippet actions()}<button type="button" class="btn primary" disabled={!takes || sending || !writing.text.trim()} aria-busy={sending || undefined} onclick={() => void send()}>{sending ? 'Sending…' : 'Queue'}</button>{/snippet}
      {#snippet below()}<p class="note" id={`${id}-note`}>{messageNote(start)}</p>{/snippet}
    </ChatComposer>
  {/if}
</div>
{#if lightbox}<ImageLightbox items={lightbox.items} index={lightbox.index} onclose={() => (lightbox = null)} />{/if}

<style>
  /* The chat's own pane, strip and log, but that the log begins at the top: the prompt stands still while there is little
     under it. */
  .start-view { flex: 1; min-height: 0; min-width: 0; display: flex; flex-direction: column; container: chat-pane / inline-size; background: var(--bg); }
  .chat-status { flex: none; display: flex; align-items: center; gap: 8px; padding: 4px 12px; border-bottom: 1px solid var(--line-soft); color: var(--muted); font-size: 14px; }
  .chat-status strong { font-weight: 500; color: var(--ink); }
  .dot { flex: none; width: 7px; height: 7px; border-radius: 50%; background: var(--status-starting); }
  .chat-status[data-status='waiting'] .dot { background: var(--warn); }
  .chat-status[data-status='failed'] .dot { background: var(--bad); }
  .chat-status[data-status='ended'] .dot { background: var(--line-strong); }
  .start-stage { flex: 1; min-height: 0; min-width: 0; display: flex; flex-direction: column; gap: 6px; padding: 16px clamp(12px, 2.4vw, 24px) 24px; overflow: hidden auto; overscroll-behavior: contain; }
  .start-stage > :global(.start-steps), .gone { box-sizing: border-box; margin-top: 12px; }
  .start-stage > :global(.start-steps), .news { flex: none; }
  .news:has(.lost) { margin: auto; }
  .gone { display: flex; flex-wrap: wrap; align-items: center; gap: 14px; width: 100%; max-width: 704px; padding: 20px clamp(16px, 4%, 22px); border: 1px solid var(--line); border-radius: var(--radius); background: var(--card); }
  .gone p { flex: 1 1 260px; min-width: 0; margin: 0; }
  .gone:focus { outline: none; }
  .lost { margin: 0; max-width: 60ch; color: var(--muted); text-align: center; text-wrap: balance; }
  /* As the chat's own queue (ChatQueue). */
  .waiting { flex: none; box-sizing: border-box; width: 100%; max-width: 704px; margin-top: 6px; padding: 10px; border: 1px solid var(--line); border-radius: 10px; background: var(--bg-sunk); font-size: 14px; }
  .waiting header { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; }
  .waiting small { color: var(--muted); font-size: inherit; }
  .waiting ol { margin: 6px 0 0; padding: 0; list-style: none; }
  .waiting li { margin-top: 4px; padding: 8px; border-radius: 6px; background: var(--card); white-space: pre-wrap; overflow-wrap: anywhere; }
  .problem { margin: 0; padding: 8px 10px; border-left: 2px solid var(--bad); border-radius: 0 8px 8px 0; background: var(--bg-sunk); color: var(--bad); font-size: 14px; }
  /* As high as the chat's toolbar, which is there next. */
  .note { display: flex; align-items: center; min-height: 32px; margin: 0; padding: 0 2px; color: var(--muted); font-size: 14px; }
  @media (max-width: 650px) {
    .start-stage { padding: 12px 12px 16px; }
    .note { min-height: 36px; }
    :global(.session-screen.keyboard) .chat-status { display: none; }
  }
  @media (max-width: 767px), (pointer: coarse) { .chat-status.entry { min-height: 45px; } }
  @media (pointer: coarse) {
    .note { min-height: 44px; }
    .chat-status.entry { min-height: 53px; }
  }
  @media (max-width: 650px), (max-height: 500px) and (pointer: coarse) and (orientation: landscape) {
    .start-view { overflow-y: auto; overscroll-behavior: contain; }
    .start-stage { flex: 1 1 0; min-height: 8rem; }
    .start-view > :global(.composer) { flex: none; position: sticky; bottom: 0; z-index: 2; }
    /* The chat has no toolbar in focus mode, so the note is over the box, where the chat's status will be. */
    :global(.session-screen.focus) .note { position: absolute; inset: auto -9px 100%; min-height: 38px; padding: 0 23px; background: var(--bg); }
    :global(.session-screen.focus) .start-stage:not(:last-child) { padding-bottom: 54px; }
  }
</style>

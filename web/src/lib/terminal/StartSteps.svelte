<script lang="ts">
  import { tick, untrack } from 'svelte'
  import Sentence from '../Sentence.svelte'
  import type { SessionStart, StartStep } from './api'
  import { look, terminalPaint } from './appearance'
  import { serverClock } from './serverClock.svelte'
  import { clock, startActions, startHeading, stepText, stepTime, took, vmName, type StartAction } from './starts'

  // The steps of a start, with what can be done about it. The frame changes how they look and nothing else.
  let { start, frame, alone = false, columns = false, runs = false, project, busy = false, lost = '', onact }: {
    start: SessionStart
    frame: 'card' | 'terminal'
    /** The steps and no more, for what has its own frame and heading. In a terminal's frame the start is over, and they scroll. */
    alone?: boolean
    /** With `alone`: a column for each step where there is room for them, and a line that says each step once. */
    columns?: boolean
    /** `sessionRuns` of it. */
    runs?: boolean
    /** The name of its project, once that is known. */
    project?: string
    /** One of its buttons was pressed and has no answer yet. */
    busy?: boolean
    /** Why the last read of it did not come through, if it did not. */
    lost?: string
    /** `from` is the button. Without it there are none. */
    onact?: (action: StartAction, from: HTMLElement) => void
  } = $props()

  const id = $props.id()
  const NAMES = { machine: 'Machine', code: 'Code', skills: 'Skills', agent: 'Agent', shell: 'Shell' }
  const over = $derived(start.endedAt !== undefined)
  // The step that asks for the person: its box has the buttons.
  const asks = $derived(start.state === 'failed' || start.state === 'paused')
  const actions = $derived(onact ? startActions(start, runs) : [])
  const LABELS = $derived<Record<StartAction, string>>({
    retry: 'Try again', copy: 'Copy my folder instead', change: 'Change the setup', stop: 'Stop', dismiss: 'Dismiss', sessions: 'Sessions', open: 'Open session',
    answer: start.pause?.kind === 'yolo' ? 'Start, asking me first' : 'Start without them',
  })
  const unsent = $derived(start.state === 'failed' && !start.uncertain && start.steps.some(step => step.name === 'agent' && step.state === 'waiting'))
  const foot = $derived.by(() => {
    if (alone) return ''
    if (lost && !over) return lost
    switch (start.state) {
      case 'starting': return `${start.tool ? '' : "The shell's prompt appears here. "}You can leave this page. reet carries on${start.by === 'browser' ? ", and tells you if it can't start" : ''}.`
      case 'stopping': return 'You can leave this page. reet carries on.'
      case 'failed': return start.by === 'browser' ? `Your ${start.tool ? 'prompt and ' : ''}choices are kept for 24 hours, or until reet restarts.${start.vm && !start.uncertain ? ` ${vmName(start)} goes about half an hour after it was made.` : ''}` : ''
      case 'stopped': return start.sentence ?? ''
      default: return ''
    }
  })

  const server = serverClock(() => start.now, () => over)
  const now = $derived(server.now)

  // Said once a step, whatever its clock and its stage do meanwhile.
  const at = $derived(start.steps.find(step => step.state === 'running' || step.state === 'failed' || step.state === 'paused'))
  const moment = $derived(`${start.requestId} ${start.state} ${at?.name}`)
  const said = $derived.by(() => {
    void moment
    return untrack(() => {
      if (at && (start.state === 'starting' || start.state === 'paused')) return stepText(start, at, project)
      return startHeading(start) + (start.sentence ? `. ${start.sentence}` : '')
    })
  })

  const scrolls = $derived(alone && frame === 'terminal')
  // One set of rules draws both frames.
  const paint = $derived(frame === 'terminal' ? terminalPaint($look, (start.vm ?? start.machine).agentId) : undefined)

  // Every sentence a step can have on its way to the end of it, at each stage that has its own and before its microVM has a
  // name. Its row keeps room for all of them, as which of them takes the most lines depends on the width.
  const sentences = (step: StartStep) => new Set([undefined, 'connect', 'worktree', 'confirming'].flatMap(stage => (['waiting', 'running', 'done'] as const)
    .flatMap(state => [start, { ...start, vm: undefined }].map(view => stepText(view, { ...step, state, stage }, project)))))

  let card: HTMLElement
  let heading = $state<HTMLElement>()
  // A button goes with its state, pressed or not, and must not take the keyboard's place on the page with it.
  $effect.pre(() => {
    void start
    const held = document.activeElement
    if (!card?.contains(held)) return
    void tick().then(() => {
      if (!held?.isConnected && document.activeElement === document.body) (card?.querySelector<HTMLElement>('li button') ?? heading)?.focus({ preventScroll: true })
    })
  })
  let pressed = $state<StartAction>()
  function act(action: StartAction, from: HTMLElement) {
    pressed = action
    heading?.focus({ preventScroll: true }) // The button is disabled from here on, which would lose the focus too.
    onact?.(action, from)
  }
</script>

{#snippet buttons()}
  {#each actions as action, i (action)}
    <button type="button" class="btn" class:primary={asks && !i && action !== 'dismiss'} class:quiet={i > 0 && action !== 'copy' && action !== 'stop'} class:stop={start.state === 'starting'}
      disabled={busy} aria-busy={(busy && pressed === action) || undefined} onclick={event => act(action, event.currentTarget)}>{LABELS[action]}</button>
  {/each}
{/snippet}

<!-- svelte-ignore a11y_no_noninteractive_tabindex (steps that scroll must be reachable by keyboard) -->
<section bind:this={card} class="start-steps {frame}" class:alone class:columns tabindex={scrolls ? 0 : undefined} data-state={start.state} style={paint} aria-labelledby={alone ? undefined : id} aria-label={alone ? 'Steps' : undefined}>
  {#if !alone}
    <div class="head">
      <h2 {id} tabindex="-1" bind:this={heading}>{startHeading(start)}</h2>
      <span class="whole">{start.state === 'started' ? '\u200b' : unsent ? 'Nothing was sent to it' : start.endedAt ? took(start.endedAt - start.createdAt) : clock(now - start.createdAt)}</span>
    </div>
  {/if}
  <ol>
    {#each start.steps as step, i (step.name)}
      {@const time = stepTime(step, now)}
      <li class={step.state} aria-current={step === at ? 'step' : undefined}>
        <span class="mark" aria-hidden="true">{#if step.state === 'done'}<span class="status-tick"></span>{:else}{step.state === 'failed' || step.state === 'paused' ? '!' : step.state === 'skipped' ? '·' : i + 1}{/if}</span>
        <span class="name">{NAMES[step.name]}</span>
        <span class="text"><span id={`${id}-${step.name}`}><Sentence text={stepText(start, step, project)} /></span>
          {#if !scrolls && (!asks || step !== at)}{#each sentences(step) as text (text)}<span class="room" data-text={text}></span>{/each}{/if}
          {#if step.name === 'machine' && start.vmRemade}<span class="note">The microVM from before had gone, so reet made another.</span>{/if}
          {#if step.state === 'failed' && start.detail}<code>{start.detail}</code>{/if}</span>
        {#if time}<span class="time">{time.replace(/ (?=[a-z])/g, '\u00a0')}</span>{/if}
        {#if step.state === 'running'}<span class="bar" aria-hidden="true"><span></span></span>{/if}
        {#if asks && step === at && actions.length}<div class="buttons" role="group" aria-labelledby={`${id}-${step.name}`}>{@render buttons()}</div>{/if}
      </li>
    {/each}
  </ol>
  <!-- One that has started is about to give way, and stays as high as it was. -->
  {#if foot || (!asks && actions.length) || (start.state === 'started' && !alone)}
    <div class="foot">{#if foot}<p>{foot}</p>{/if}{#if !asks && actions.length}<div class="buttons">{@render buttons()}</div>{/if}</div>
  {/if}
  {#if !alone || columns}<p class="vh" role="status">{said}</p>{/if}
</section>

<style>
  .start-steps { position: relative; container-type: inline-size; display: flex; flex-direction: column; gap: 18px; width: 100%; max-width: 704px; padding: 20px clamp(16px, 4%, 22px); border: 1px solid var(--line); border-radius: var(--radius); background: var(--card); color: var(--ink); font: 14px/1.55 var(--sans); overflow-wrap: anywhere; }
  [data-state='failed'] { border-color: var(--bad); }
  [data-state='paused'] { border-color: var(--warn); }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 2px 12px; }
  h2 { min-width: 0; margin: 0; font: 600 1.125rem/1.4 var(--sans); }
  /* Its clock has gone, but not the height that it gave the row. */
  [data-state='started'] .head { flex-wrap: nowrap; }
  .whole, .time { flex: none; color: var(--muted); font-variant-numeric: tabular-nums; white-space: nowrap; }

  /* The bar stands in the gap under its row, so that a step that begins or ends moves no other. */
  ol { display: grid; gap: 18px; margin: 0; padding: 0; list-style: none; }
  li { --mark: 28px; --gap: 14px; --time: 11ch; position: relative; display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--gap); min-width: 0; min-height: var(--mark); color: var(--muted); }
  .mark { flex: none; display: grid; place-items: center; width: var(--mark); height: var(--mark); border: 2px solid var(--line-strong); border-radius: 50%; font-weight: 600; font-variant-numeric: tabular-nums; }
  .name { flex: none; width: 60px; color: var(--muted); }
  .time { min-width: var(--time); text-align: right; }
  .text { flex: 1 1 0; display: grid; align-items: center; min-width: 0; }
  .text > :first-child, .room { grid-area: 1 / 1; }
  .room { visibility: hidden; font-weight: 600; }
  .room::after { content: attr(data-text); }
  li:not(:has(.time)) .room { margin-right: calc(var(--time) + var(--gap)); } /* for the time that it has yet to get, if it gets one */
  .note { display: block; color: var(--muted); }
  .done .text, .skipped .text, .stopped .text { color: var(--ink-soft); }
  .done .mark { --status: var(--card); border-color: var(--good); background: var(--good); }
  .skipped .mark { align-items: start; font-size: 24px; line-height: 20px; } /* The dot is below the middle of its line, and so in that of the ring. */
  .running .mark { border-color: var(--status-starting); color: var(--status-starting); }
  .running .text > :first-child, .failed .text > :first-child, .paused .text > :first-child { color: var(--ink); font-weight: 600; }
  .running .time { color: var(--status-starting); }
  .bar { position: absolute; right: 0; bottom: -9px; left: calc(var(--mark) + var(--gap)); height: 4px; border-radius: 4px; background: var(--line-soft); overflow: hidden; }
  .bar span { display: block; width: 36%; height: 100%; border-radius: inherit; background: var(--status-starting); animation: start-bar 1.8s cubic-bezier(0.4, 0, 0.6, 1) infinite; }
  @keyframes start-bar { from { transform: translateX(-100%); } to { transform: translateX(280%); } }

  /* The step that failed or asks is the box: it has the server's sentence, and what to press. */
  .failed, .paused { --tone: var(--bad); align-items: flex-start; margin-inline: -12px; padding: 12px; border-radius: 10px; background: color-mix(in srgb, var(--tone) 10%, var(--card)); }
  .failed { --time: 0px; } /* It has its time for good. */
  .paused { --tone: var(--warn); }
  :is(.failed, .paused) .mark { border-color: var(--tone); background: var(--tone); color: var(--card); }
  :is(.failed, .paused) .name { color: var(--tone); }
  :is(.failed, .paused) .time { color: var(--ink-soft); }
  :is(.failed, .paused) > :is(.name, .text, .time) { padding-top: calc((var(--mark) - 22px) / 2); }
  code { display: block; margin-top: 4px; color: var(--ink-soft); font: 14px/1.5 var(--mono); white-space: pre-wrap; }
  .buttons { display: flex; flex-wrap: wrap; gap: 8px; }
  li .buttons { flex: 1 0 100%; margin-top: 12px; padding-left: calc(var(--mark) + var(--gap)); }
  li .quiet { color: var(--ink-soft); }

  .foot { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 14px; min-height: 53px; margin-bottom: -8px; padding-top: 8px; border-top: 1px solid var(--line-soft); color: var(--muted); }
  .foot:empty { border-color: transparent; }
  .foot p { flex: 1 1 200px; min-width: 0; margin: 0; }
  .foot .stop { margin-right: -8px; padding-inline: 8px; border-color: transparent; background: none; color: var(--accent-text); text-decoration: underline; }

  /* The names go first, and each row has room for two lines, which a time of over a minute takes too. The foot is as high
     with Stop as without it, and as its longest sentence. */
  @container (max-width: 520px) {
    .name { display: none; }
    li { --gap: 12px; --time: 46px; min-height: 44px; }
    .terminal li:not(.failed) { --time: 6ch; } /* "12 min" */
    .time { width: min-content; overflow-wrap: normal; white-space: normal; }
    ol { gap: 14px; }
    .bar { bottom: -4px; }
    .failed, .paused { margin-inline: -8px; padding: 10px 8px; }
    li .buttons { padding-left: 0; }
    li .btn { flex: 1 1 auto; }
    li .quiet { padding-inline: 10px; }
    .foot { min-height: 61px; padding-block: 8px; }
    .terminal .foot { min-height: 83px; }
    h2 { font-size: 1rem; }
  }

  .alone { padding: 0; border: 0; background: none; }

  /* All columns are of one width, so that none of them moves as the next step begins. Each has its bar under its mark and
     name, and its sentence under that. A time of two lines grows up, into the space over its row. */
  .columns { max-width: none; }
  @container (min-width: 640px) {
    .columns ol { grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: 14px; }
    .columns li { --mark: 24px; display: grid; grid-template: 'mark name time' var(--mark) 'bar bar bar' 4px 'text text text' auto / auto 1fr auto; align-items: center; gap: 8px; margin: 0; padding: 0; background: none; }
    .columns li > :is(.name, .time) { width: auto; padding: 0; overflow-wrap: normal; }
    .columns .name { font-weight: 600; }
    .columns li:not(.failed, .paused) .name { color: var(--ink); }
    .columns li > .time { align-self: end; min-width: 0; padding-bottom: 3px; line-height: 18px; white-space: normal; }
    .columns li > .text { grid-area: text; align-self: start; align-items: start; padding: 0; }
    .columns li:not(:has(.time)) .room { margin-right: 0; }
    .columns :is(.running .text > :first-child, .room) { font-weight: 400; }
    .columns .bar { grid-area: bar; position: static; }
    .columns li:not(.running)::after { grid-area: bar; content: ''; height: 4px; border-radius: 4px; background: var(--line-soft); }
    .columns li.done::after { background: var(--good); }
    .columns li.failed::after { background: var(--bad); }
  }
  /* Its rows have no room for the names either, which are still read out. */
  @container (max-width: 520px) {
    .columns .name { display: block; position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  }

  /* The mono face has one weight, so ink alone tells the step that runs. All of it stays at the top, as output does and
     clear of what floats over the corner, and no wider than the card, so that a time is beside its row. */
  .terminal { flex: 1 0 auto; max-width: none; font-family: var(--mono); }
  .terminal > * { max-width: 704px; }
  .terminal :is(h2, .mark, .text > :first-child) { font: inherit; }
  .terminal .btn { font-weight: inherit; }
  .terminal ol { gap: 14px; }
  .terminal li { --mark: 22px; --gap: 8px; }
  .terminal .mark { border: 0; background: none; }
  .terminal .done .mark { --status: var(--good); }
  .terminal :is(.failed, .paused) .mark { color: var(--tone); }
  .terminal .name { width: 72px; }
  /* Each end that hides steps is shaded: the ground that covers the shade scrolls away with them. */
  .terminal.alone {
    flex: 0 1 auto; min-height: 0; border-radius: 0; overflow: auto; overscroll-behavior: contain;
    background: linear-gradient(var(--card), var(--card)) top / 100% 8px no-repeat local, linear-gradient(var(--card), var(--card)) bottom / 100% 8px no-repeat local,
      linear-gradient(var(--line-strong), transparent) top / 100% 8px no-repeat, linear-gradient(transparent, var(--line-strong)) bottom / 100% 8px no-repeat;
  }

  @media (prefers-reduced-motion: reduce) {
    /* It is there and still: a part of it would say how far the step has come. */
    .bar span { width: 100%; animation: none; }
  }
</style>

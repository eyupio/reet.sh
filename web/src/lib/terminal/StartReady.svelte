<script lang="ts">
  import { tick } from 'svelte'
  import Sentence from '../Sentence.svelte'
  import type { SessionStart } from './api'
  import { look, terminalPaint } from './appearance'
  import StartSteps from './StartSteps.svelte'
  import { lostLine, readyLine } from './starts'

  // What is left of a start in the session that it became, where its steps stood: how long it took, the steps again, and
  // the messages that its chat did not take.
  let { start, project, terminal = false, open = $bindable(), ondismiss, onagain }: {
    start: SessionStart
    /** The name of its project, once that is known. */
    project?: string
    /** It is over a terminal: in its colours, with the steps first and what there is to press under them. */
    terminal?: boolean
    /** Whether the steps are shown. */
    open?: boolean
    /** Puts it away for good. */
    ondismiss?: () => void
    /** Sends those messages again. It answers why that did not work, or ''. */
    onagain?: () => Promise<string>
  } = $props()

  const id = $props.id()
  const line = $derived(readyLine(start)), time = $derived(line.indexOf('. ') + 1)
  const lost = $derived(start.messages?.filter(message => message.failed) ?? [])
  const paint = $derived(terminal ? terminalPaint($look, (start.vm ?? start.machine).agentId) : undefined)
  let busy = $state(false), problem = $state(''), button = $state<HTMLButtonElement>()
  async function again() {
    const focused = button === document.activeElement
    busy = true; problem = ''
    problem = await onagain!()
    busy = false
    await tick()
    if (focused) button?.focus() // which it lost while it was off
  }
</script>

{#snippet steps()}<div {id} class="steps"><StartSteps {start} frame={terminal ? 'terminal' : 'card'} alone {project} /></div>{/snippet}

<!-- The terminal takes the keyboard as it connects, but not from here (data-keeps-focus). -->
<div class="start-ready" class:terminal style={paint} data-keeps-focus={terminal || undefined}>
  {#if open && terminal}{@render steps()}{/if}
  <div class="line">
    {#if !terminal}<span class="mark" aria-hidden="true"><span class="status-tick"></span></span>{/if}
    {#if !(open && terminal)}<p><strong>{line.slice(0, time)}</strong>{line.slice(time)}</p>{/if}
    <button type="button" class="show" aria-expanded={!!open} aria-controls={open ? id : undefined} onclick={() => (open = !open)}>{open ? 'Hide steps' : 'Show steps'}</button>
    {#if ondismiss}<button type="button" class="away" aria-label="Put the steps away" title="Put the steps away" onclick={ondismiss}>✕</button>{/if}
  </div>
  {#if open && !terminal}{@render steps()}{/if}
  {#if onagain && lost.length}
    <div class="lost" role="group" aria-labelledby={`${id}-lost`}>
      <p id={`${id}-lost`} class="why">{lostLine(start, lost.length)}</p>
      {#each lost as message (message.id)}<p class="text">{message.text}</p>{/each}
      {#if problem}<p class="problem" role="alert"><Sentence text={problem} /></p>{/if}
      <button type="button" class="btn" bind:this={button} disabled={busy} aria-busy={busy || undefined} onclick={() => void again()}>{lost.length > 1 ? 'Send them again' : 'Send it again'}</button>
    </div>
  {/if}
</div>

<style>
  /* Its top is where the card's was. */
  .start-ready { flex: none; box-sizing: border-box; display: grid; gap: 14px; width: 100%; max-width: 704px; margin-top: 12px; padding: 7px 14px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--card); color: var(--muted); font: 14px/1.55 var(--sans); overflow-wrap: anywhere; }
  .line { display: flex; align-items: center; gap: 10px; min-height: 30px; }
  .mark { --status: var(--card); flex: none; display: grid; place-items: center; width: 22px; height: 22px; border-radius: 50%; background: var(--good); }
  p { margin: 0; }
  .line p { flex: 1; min-width: 0; }
  strong { color: var(--ink); font-weight: 600; }
  .show { flex: none; align-self: stretch; margin-right: -8px; padding: 0 8px; border: 0; border-radius: 6px; background: none; color: var(--accent-text); font: inherit; font-weight: 600; text-decoration: underline; cursor: pointer; }
  .show:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .steps { padding: 7px 0 11px; }
  .lost { display: grid; gap: 8px; justify-items: start; margin: 0 -7px; padding: 12px; border-radius: 10px; background: color-mix(in srgb, var(--bad) 10%, var(--card)); }
  .why { color: var(--ink); font-weight: 600; }
  .text { box-sizing: border-box; width: 100%; max-height: 15rem; overflow: auto; padding: 8px; border-radius: 6px; background: var(--card); color: var(--ink); white-space: pre-wrap; }
  .problem { color: var(--bad); }

  /* Over a terminal it is a band across the pane. Its steps stand where they stood in the starting page's frame, and it
     leaves the shell the most of a low window: they scroll there, over their row. */
  .terminal { --inset: calc(clamp(12px, 2.4vw, 24px) + 23px); display: flex; flex-direction: column; gap: 4px; max-width: none; max-height: max(45%, 84px); margin: 0; padding: 6px var(--inset); border-width: 0 0 1px; border-color: var(--line-soft); border-radius: 0; font-family: var(--mono); }
  .terminal > * { box-sizing: border-box; width: 100%; max-width: 704px; }
  .terminal .line { flex: none; justify-content: flex-end; gap: 4px; }
  .terminal strong, .terminal .show { font-weight: inherit; }
  .terminal .show { margin: 0; }
  .terminal .steps { min-height: 0; padding: 8px 0 0; overflow: auto; overscroll-behavior: contain; }
  .away { flex: none; align-self: stretch; min-width: 30px; margin-right: -8px; padding: 0; border: 0; border-radius: 6px; background: none; color: var(--ink-soft); font: inherit; cursor: pointer; }
  .away:hover { color: var(--ink); }
  .terminal button:focus-visible { outline-color: var(--focus); }
  .away:focus-visible { outline-offset: -2px; }
  @media (max-width: 650px) { .terminal { --inset: 12px; } }
  @media (pointer: coarse) { .line { min-height: 44px; } .away { min-width: 44px; } }
</style>

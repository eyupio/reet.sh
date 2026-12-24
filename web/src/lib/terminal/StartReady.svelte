<script lang="ts">
  import { tick } from 'svelte'
  import Sentence from '../Sentence.svelte'
  import type { SessionStart } from './api'
  import StartSteps from './StartSteps.svelte'
  import { lostLine, readyLine } from './starts'

  // What is left of a start in the chat that it became, where its steps stood: how long it took, the steps again, and
  // the messages that its chat did not take.
  let { start, project, onagain }: {
    start: SessionStart
    /** The name of its project, once that is known. */
    project?: string
    /** Sends those messages again. It answers why that did not work, or ''. */
    onagain: () => Promise<string>
  } = $props()

  const id = $props.id()
  const line = $derived(readyLine(start)), time = $derived(line.indexOf('. ') + 1)
  const lost = $derived(start.messages?.filter(message => message.failed) ?? [])
  let shown = $state(false), busy = $state(false), problem = $state(''), button = $state<HTMLButtonElement>()
  async function again() {
    const focused = button === document.activeElement
    busy = true; problem = ''
    problem = await onagain()
    busy = false
    await tick()
    if (focused) button?.focus() // which it lost while it was off
  }
</script>

<div class="start-ready">
  <div class="line">
    <span class="mark" aria-hidden="true"><span class="status-tick"></span></span>
    <p><strong>{line.slice(0, time)}</strong>{line.slice(time)}</p>
    <button type="button" class="show" aria-expanded={shown} aria-controls={shown ? id : undefined} onclick={() => (shown = !shown)}>{shown ? 'Hide steps' : 'Show steps'}</button>
  </div>
  {#if shown}<div {id} class="steps"><StartSteps {start} frame="plain" {project} /></div>{/if}
  {#if lost.length}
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
  @media (pointer: coarse) { .line { min-height: 44px; } }
</style>

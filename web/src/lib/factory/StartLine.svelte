<script lang="ts">
  import type { SessionStart } from '../terminal/api'
  import { serverClock } from '../terminal/serverClock.svelte'
  import { stepText, stepTime } from '../terminal/starts'

  // How far a pipeline's start is, in a list: a bar with a part for each step, and the sentence of the one at work with its
  // clock. It can stand in a button, so it is made of spans.
  let { start }: { start: SessionStart } = $props()
  const server = serverClock(() => start.now, () => false)
  const at = $derived(start.steps.find(step => step.state === 'running'))
  const time = $derived(at ? stepTime(at, server.now) : '')
</script>

<span class="start-line">
  <span class="bar" aria-hidden="true">{#each start.steps as step (step.name)}<span class={step.state}></span>{/each}</span>
  {#if at}<span class="said">{stepText(start, at)}{#if time}{' · '}<span class="time">{time}</span>{/if}</span>{/if}
</span>

<style>
  .start-line { display: grid; gap: 8px; min-width: 0; }
  .bar { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: 4px; }
  .bar > span { height: 4px; border-radius: 4px; background: var(--line-soft); overflow: hidden; }
  .bar > .done { background: var(--good); }
  .bar > .running::before { content: ''; display: block; width: 36%; height: 100%; border-radius: inherit; background: var(--status-starting); animation: start-line 1.8s cubic-bezier(0.4, 0, 0.6, 1) infinite; }
  @keyframes start-line { from { transform: translateX(-100%); } to { transform: translateX(280%); } }
  .said { min-width: 0; font-size: 0.875rem; line-height: 1.4; overflow-wrap: anywhere; }
  .time { font-variant-numeric: tabular-nums; white-space: nowrap; }
  @media (prefers-reduced-motion: reduce) {
    /* It is there and still, as in StartSteps: a part of it would say how far the step has come. */
    .bar > .running::before { width: 100%; animation: none; }
  }
</style>

<script lang="ts">
  import { untrack } from 'svelte'
  import type { GafferOutcomeSession } from '../api'
  import type { SessionStart } from '../terminal/api'
  import StartSteps from '../terminal/StartSteps.svelte'
  import { vmName } from '../terminal/starts'

  // What a pipeline needs before its first stage: every step of its start, or its sentence where it has none, and under
  // that what its agent will be told first.
  let { piece, stage, agent, later, start, note, failed, busy, whole, onwhole, onstop }: {
    piece: GafferOutcomeSession
    stage: string
    /** The name of its first agent. */
    agent: string
    /** Its later stages work in the same microVM. */
    later: boolean
    /** How far its start is, for one that has steps to show. */
    start?: SessionStart
    note: string
    failed: boolean
    busy: boolean
    /** All of the brief is shown. */
    whole: boolean
    onwhole: (whole: boolean) => void
    onstop?: () => void
  } = $props()

  const id = $props.id()
  let heading = $state<HTMLElement>(), text = $state<HTMLElement>(), long = $state(untrack(() => whole))
  // Its three lines have words in them: they leave out the blank ones.
  const brief = $derived(whole ? piece.prompt : piece.prompt.split('\n').filter(line => line.trim()).join('\n'))
  // Its button is there only while its three lines hide some of the brief.
  $effect(() => {
    const el = text
    void brief
    if (!el || whole) return
    const measure = () => { long = el.scrollHeight - el.clientHeight > 1 }
    measure()
    const watcher = new ResizeObserver(measure); watcher.observe(el)
    return () => watcher.disconnect()
  })
  function stop() {
    heading?.focus({ preventScroll: true }) // The button is disabled from here on, which would lose the focus.
    onstop?.()
  }
</script>

<section class="band" data-status={failed ? 'failed' : 'starting'} aria-labelledby={`${id}-band`}>
  <div class="head"><h3 id={`${id}-band`} tabindex="-1" bind:this={heading}>{failed ? `${stage} did not start` : `Getting ready for ${stage}`}</h3>{#if later}<span class="hint">Later stages reuse this microVM</span>{/if}</div>
  {#if start}<StartSteps {start} frame="card" alone columns />{:else if note}<p>{note}</p>{/if}
  {#if !failed}<div class="foot"><p class="hint">The controller carries on if you close this page.</p>{#if onstop}<button type="button" class="btn" disabled={busy} onclick={stop}>Stop starting sessions</button>{/if}</div>
  {:else if start && piece.vm?.state === 'ready'}<p class="hint">{vmName(start)} is kept with its code, and Try again uses it.</p>{/if}
</section>
<section class="brief" aria-labelledby={`${id}-brief`}>
  <h3 id={`${id}-brief`}>What {agent} will be told first</h3>
  <p class="text" class:whole bind:this={text}>{brief}</p>
  {#if (whole || !long) && piece.stages?.length}<p class="hint">reet adds what the {stage} stage covers and when to stop.</p>{/if}
  {#if whole || long}<button type="button" class="more" aria-expanded={whole} onclick={() => onwhole(!whole)}>{whole ? 'Show less' : 'Read the whole brief'}</button>{/if}
</section>

<style>
  .band { display: grid; gap: 14px; min-width: 0; padding: 16px; border: 1px solid var(--status-edge); border-radius: 10px; background: var(--bg); }
  .head, .foot { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 2px 12px; }
  .foot { align-items: center; gap: 8px 12px; }
  h3 { min-width: 0; margin: 0; font: 600 0.9375rem/1.4 var(--sans); overflow-wrap: anywhere; }
  .band h3 { font-size: 1.0625rem; }
  h3:focus:not(:focus-visible) { outline: none; }
  p { min-width: 0; margin: 0; overflow-wrap: anywhere; }
  .hint { color: var(--muted); }
  .brief { display: grid; gap: 6px; justify-items: start; min-width: 0; }
  .text { white-space: pre-wrap; }
  .text:not(.whole) { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow: hidden; }
  .more { min-height: 24px; padding: 0; border: 0; background: none; color: var(--accent-text); font: inherit; font-weight: 600; text-decoration: underline; cursor: pointer; }
  @media (pointer: coarse) { .more { min-height: 44px; } }
</style>

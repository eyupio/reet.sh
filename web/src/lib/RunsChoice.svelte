<script lang="ts">
 import type { Snippet } from 'svelte'
 import type { RunsSource, VMChoice } from './vmHost'

 // The one control for where a session runs: In a reet microVM or On the machine, and for a VM where its code comes from.
 let { id, choice, host, onMachine, from, disabled = false, describedby = '', more, onchange }: {
  id: string; choice: VMChoice | undefined; host: string; onMachine: boolean; from: RunsSource; disabled?: boolean
  /** Ids of hints the page shows under the Code choice, said with it. */
  describedby?: string
  /** What stands after the line under Runs, such as a button. */
  more?: Snippet
  onchange: (next: { onMachine: boolean; from: RunsSource }) => void
 } = $props()
 const inVM = $derived(!!choice?.offer && (!onMachine || !!choice.only))
</script>

{#if choice && !choice.offer}
 <p class="hint">{choice.why}</p>
{:else if choice}
 <div class="field" role="radiogroup" aria-labelledby={`${id}-runs-label`} aria-describedby={`${id}-runs-why`}>
  <span class="legend" id={`${id}-runs-label`}>Runs</span>
  <div class="segmented">
   <label class:on={inVM}><input type="radio" name={`${id}-runs`} value="vm" checked={inVM} {disabled} onchange={() => onchange({ onMachine: false, from })} />In a reet microVM</label>
   {#if !choice.only}<label class:on={onMachine}><input type="radio" name={`${id}-runs`} value="machine" checked={onMachine} {disabled} onchange={() => onchange({ onMachine: true, from })} />On the machine</label>{/if}
  </div>
  <p class="hint"><span id={`${id}-runs-why`}>{inVM ? choice.line : `Runs on ${host} itself.`}</span>{#if more}{' '}{@render more()}{/if}</p>
  {#if inVM && choice.use}<p class="hint" class:full={choice.use.full} role="status">{#if choice.use.full}<span aria-hidden="true">! </span>{/if}{choice.use.text}</p>{/if}
 </div>
 <!-- One source is no choice: it stays the value and the group is not drawn. -->
 {#if inVM && choice.sources.length > 1}
  <div class="field" role="radiogroup" aria-labelledby={`${id}-from-label`} aria-describedby={[...choice.sources.filter(source => source.off).map(source => `${id}-from-off-${source.id}`), describedby].filter(Boolean).join(' ') || undefined}>
   <span class="legend" id={`${id}-from-label`}>Code</span>
   <div class="segmented">
    {#each choice.sources as source (source.id)}
     <label class:on={from === source.id} class:off={!!source.off}><input type="radio" name={`${id}-from`} value={source.id} checked={from === source.id} disabled={disabled || !!source.off} onchange={() => onchange({ onMachine, from: source.id })} />{source.label}</label>
    {/each}
   </div>
   {#each choice.sources.filter(source => source.off) as source (source.id)}<p class="hint" id={`${id}-from-off-${source.id}`}>{source.off}</p>{/each}
  </div>
 {/if}
{/if}

<style>
 /* The label sits beside its choices: two short groups then take two rows, not four. A form whose labels share a column
    names its width. */
 .field { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; min-width: 0; }
 .legend { box-sizing: border-box; width: var(--legend, 2.75rem); font-size: 0.875rem; font-weight: 600; color: var(--ink); }
 .segmented { flex: 1 1 0; max-width: 360px; }
 .hint { flex: 1 0 100%; margin: 0; color: var(--muted); font-size: 0.875rem; line-height: 1.5; }
 .full { color: var(--warn); font-weight: 500; }
</style>

<script lang="ts">
 import type { RunsSource, VMChoice } from './vmHost'

 // The one control for where a session runs: In a reet microVM or On the machine, and for a VM where its code comes from.
 let { id, choice, host, onMachine, from, disabled = false, describedby = '', onchange }: {
  id: string; choice: VMChoice | undefined; host: string; onMachine: boolean; from: RunsSource; disabled?: boolean
  /** Ids of hints the page shows under the Code choice, said with it. */
  describedby?: string
  onchange: (next: { onMachine: boolean; from: RunsSource }) => void
 } = $props()
 const inVM = $derived(!!choice?.offer && (!onMachine || !!choice.only))
</script>

{#if choice && !choice.offer}
 <p class="hint">{choice.why}</p>
{:else if choice}
 <div class="field approvals" role="radiogroup" aria-labelledby={`${id}-runs-label`} aria-describedby={`${id}-runs-why`}>
  <span class="legend" id={`${id}-runs-label`}>Runs</span>
  <div class="approval-choices">
   <label class:on={inVM}><input type="radio" name={`${id}-runs`} value="vm" checked={inVM} {disabled} onchange={() => onchange({ onMachine: false, from })} />In a reet microVM</label>
   {#if !choice.only}<label class:on={onMachine}><input type="radio" name={`${id}-runs`} value="machine" checked={onMachine} {disabled} onchange={() => onchange({ onMachine: true, from })} />On the machine</label>{/if}
  </div>
  <p class="hint" id={`${id}-runs-why`}>{inVM ? choice.line : `Runs on ${host} itself.`}</p>
 </div>
 <!-- One source is no choice: it stays the value and the group is not drawn. -->
 {#if inVM && choice.sources.length > 1}
  <div class="field approvals" role="radiogroup" aria-labelledby={`${id}-from-label`} aria-describedby={[...choice.sources.filter(source => source.off).map(source => `${id}-from-off-${source.id}`), describedby].filter(Boolean).join(' ') || undefined}>
   <span class="legend" id={`${id}-from-label`}>Code</span>
   <div class="approval-choices">
    {#each choice.sources as source (source.id)}
     <label class:on={from === source.id} class:off={!!source.off}><input type="radio" name={`${id}-from`} value={source.id} checked={from === source.id} disabled={disabled || !!source.off} onchange={() => onchange({ onMachine, from: source.id })} />{source.label}</label>
    {/each}
   </div>
   {#each choice.sources.filter(source => source.off) as source (source.id)}<p class="hint" id={`${id}-from-off-${source.id}`}>{source.off}</p>{/each}
  </div>
 {/if}
{/if}

<style>
 /* The label sits beside its choices: two short groups then take two rows, not four. */
 .field { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; min-width: 0; }
 .legend { min-width: 2.75rem; font-size: 0.875rem; font-weight: 600; color: var(--ink); }
 .hint { flex: 1 0 100%; margin: 0; color: var(--muted); font-size: 0.875rem; line-height: 1.5; }
 .approval-choices { display: flex; gap: 8px; flex-wrap: wrap; }
 .approval-choices label { display: inline-flex; align-items: center; gap: 6px; min-height: 36px; padding: 6px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); color: var(--ink); font-size: 0.875rem; cursor: pointer; }
 .approval-choices label.on { border-color: var(--accent); background: var(--tint); }
 .approval-choices label.off { opacity: .55; cursor: not-allowed; }
 .approval-choices label:has(input:focus-visible) { outline: 2px solid var(--accent); outline-offset: 2px; }
 @media (pointer: coarse) { .approval-choices label { min-height: 44px; } }
 /* Both choices on one row of a phone. */
 @media (max-width: 500px) { .approval-choices { gap: 6px; } .approval-choices label { padding-inline: 8px; } }
</style>

<script lang="ts">
 import type { PlanStep } from './agentLaunch'

 // What Start will do, in the steps the setup then goes through. It is a plan, not progress: nothing here has begun.
 let { steps }: { steps: PlanStep[] } = $props()
</script>

<ol aria-label="What happens when you press Start">
 {#each steps as step, i (step.name)}
  <li><span class="ring" aria-hidden="true">{i + 1}</span><strong>{step.name}</strong><span class="what" title={step.text}>{step.text}</span></li>
 {/each}
</ol>

<style>
 ol { list-style: none; display: flex; gap: 14px; margin: 0; padding: 0; min-width: 0; }
 li { flex: 1 1 0; min-width: 0; display: grid; grid-template-columns: 28px minmax(0, 1fr); column-gap: 10px; align-content: start; }
 .ring { box-sizing: border-box; display: grid; place-items: center; width: 28px; height: 28px; border: 2px solid var(--line-strong); border-radius: 50%; color: var(--muted); font-size: 14px; font-weight: 600; font-variant-numeric: tabular-nums; }
 strong { display: flex; align-items: center; gap: 12px; font-size: 14px; font-weight: 600; }
 li:not(:last-child) strong::after { content: ''; flex: 1; height: 2px; border-radius: 2px; background: var(--line-strong); }
 /* A long folder or machine name keeps to three lines, so the pinned bar never grows over the form. */
 .what { grid-column: 2; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow: hidden; color: var(--muted); font-size: 14px; line-height: 1.4; overflow-wrap: anywhere; }
 /* On a phone the plan is part of the page, above the pinned buttons: one step to a row. */
 @media (max-width: 767px) {
  ol { display: grid; align-content: start; gap: 8px; padding-top: 16px; border-top: 1px solid var(--line); }
  li { grid-template-columns: 24px 68px minmax(0, 1fr); align-items: start; }
  .ring { width: 24px; height: 24px; }
  strong { min-height: 24px; }
  li:not(:last-child) strong::after { content: none; }
  .what { grid-column: 3; display: block; line-height: 24px; }
 }
</style>

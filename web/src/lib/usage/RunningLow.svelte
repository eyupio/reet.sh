<script lang="ts">
  import type { LowPlan } from '../usage'

  // The plans that are running low, the least left first. Each goes to its own row in Plan limits; past three, the rest
  // are counted.
  let { plans, onpick, onmore }: { plans: LowPlan[]; onpick: (key: string) => void; onmore: () => void } = $props()
  const MOST = 3
</script>

{#if plans.length}
  <section class="low" data-running-low aria-label="Running low">
    <ul>
      {#each plans.slice(0, MOST) as plan (plan.key)}
        <li>
          <button type="button" onclick={() => onpick(plan.key)}>
            <strong>! {plan.name}: {plan.words}</strong>
            <span class="detail">{plan.detail}</span>
            <span class="meter" aria-hidden="true"><span style:width={plan.left > 0 ? `max(4px, ${plan.left}%)` : '0'}></span></span>
          </button>
        </li>
      {/each}
    </ul>
    {#if plans.length > MOST}<button type="button" class="btn quiet" onclick={onmore}>and {plans.length - MOST} more</button>{/if}
  </section>
{/if}

<style>
  .low { margin: 0 0 16px; }
  ul { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr)); gap: 12px; margin: 0; padding: 0; list-style: none; }
  li { display: grid; min-width: 0; }
  li button { display: grid; align-content: start; gap: 4px; min-width: 0; padding: 12px 16px 14px; border: 1px solid color-mix(in srgb, var(--warn) 55%, var(--line)); border-radius: 12px; background: var(--card); color: var(--ink); font-size: 14px; text-align: left; cursor: pointer; }
  li button:hover { border-color: var(--warn); }
  strong { color: var(--warn); font-weight: 600; overflow-wrap: anywhere; }
  .meter { margin-top: 4px; }
  .meter > span { background: var(--warn); }
  .low > .btn { margin-top: 4px; padding-inline: 8px; }
</style>

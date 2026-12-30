<script lang="ts">
  import GafferCompanionAvatar from '../GafferCompanionAvatar.svelte'
  import { planMark, planStepText, formatClock, type PlanStep } from './outcomeProgress'

  let { phase, steps, seconds, cloning, planning, providerName, providerModel, cloneOf, onstop }: {
    phase: PlanStep | ''
    steps: PlanStep[]
    seconds: number
    cloning: boolean
    planning: boolean
    providerName: string
    providerModel: string
    cloneOf: { repo: string; host: string }
    onstop: () => void
  } = $props()

  const failed = $derived(!planning && !cloning)
</script>

{#if phase}
  <div class="plan-progress" class:failed={!planning && !cloning} {@attach node => node.scrollIntoView({ block: 'nearest' })}>
    <div class="plan-aura" aria-hidden="true"><GafferCompanionAvatar size={38} mood={!planning && !cloning ? 'worried' : 'thinking'} lively={!(!planning && !cloning)}/></div>
    <div class="plan-body">
      <div class="plan-rail" aria-hidden="true">{#each steps as item, at (item)}<i class:done={planMark(steps, phase, planning || cloning, at) === '✓'} class:now={item === phase}></i>{/each}</div>
      <ol role="status" aria-label="Gaffer’s progress on the plan">
        {#each steps as item, at (item)}
          {@const mark = planMark(steps, phase, planning || cloning, at)}
          <li class:done={mark === '✓'} class:failed={mark === '✕'} aria-current={mark === '…' ? 'step' : undefined}><span class="mark" aria-hidden="true">{mark}</span><span>{planStepText(item, phase, providerName, providerModel, cloneOf)}{#if mark === '✓'}<span class="sr-only">, done</span>{:else if mark === '✕'}<span class="sr-only">, failed</span>{/if}</span></li>
        {/each}
      </ol>
      {#if cloning}<div class="plan-foot"><span>{formatClock(seconds)} · A large repository can take a few minutes</span></div>
      {:else if planning}<div class="plan-foot"><span>{formatClock(seconds)} · at most 1:30</span><button class="btn quiet" type="button" onclick={onstop}>Stop</button></div>{/if}
    </div>
  </div>
{/if}

<style>
  .btn{min-height:44px}
  .sr-only{position:absolute;width:1px;height:1px;padding:0;margin:-1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap;border:0}
  .plan-progress{position:relative;display:grid;grid-template-columns:auto minmax(0,1fr);gap:10px 12px;padding:14px 16px;border:1px solid color-mix(in srgb,var(--accent) 36%,var(--line));border-radius:14px;background:linear-gradient(135deg,color-mix(in srgb,var(--accent) 9%,var(--card)),var(--card) 68%);overflow:hidden}
  .plan-progress::after{content:'';position:absolute;inset:0;pointer-events:none;background:linear-gradient(105deg,transparent 30%,color-mix(in srgb,var(--accent) 14%,transparent) 50%,transparent 70%);transform:translateX(-100%)}
  .plan-progress.failed{border-color:color-mix(in srgb,var(--bad) 45%,var(--line));background:linear-gradient(135deg,color-mix(in srgb,var(--bad) 8%,var(--card)),var(--card) 68%)}
  .plan-progress.failed::after{display:none}
  .plan-aura{position:relative;z-index:1;align-self:start;line-height:0}
  .plan-body{position:relative;z-index:1;display:grid;gap:10px;min-width:0}
  .plan-rail{display:grid;grid-auto-flow:column;grid-auto-columns:minmax(0,1fr);gap:6px}
  .plan-rail > i{height:4px;border-radius:999px;background:color-mix(in srgb,var(--ink) 12%,transparent);overflow:hidden;position:relative}
  .plan-rail > i::after{content:'';position:absolute;inset:0;border-radius:inherit;background:var(--accent);transform:scaleX(0);transform-origin:left;transition:transform .45s var(--ease-out)}
  .plan-rail > i.done::after{background:var(--good);transform:scaleX(1)}
  .plan-rail > i.now::after{background:linear-gradient(90deg,var(--accent),color-mix(in srgb,var(--accent) 55%,var(--warn)),var(--accent));background-size:220% 100%;transform:scaleX(1)}
  .plan-progress.failed .plan-rail > i:not(.done)::after{background:color-mix(in srgb,var(--bad) 45%,transparent);transform:scaleX(1)}
  .plan-progress.failed .plan-rail > i.now::after{background:var(--bad)}
  .plan-progress ol{list-style:none;margin:0;padding:0;display:grid;gap:6px}
  .plan-progress li{position:relative;display:grid;grid-template-columns:24px minmax(0,1fr);gap:8px;align-items:start;color:var(--muted);overflow-wrap:anywhere}
  .plan-progress li:not(:last-child)::before{content:'';position:absolute;left:11px;top:24px;bottom:-6px;width:2px;border-radius:2px;background:var(--line)}
  .plan-progress li.done{color:var(--ink)}.plan-progress li.done:not(:last-child)::before{background:color-mix(in srgb,var(--good) 55%,var(--line))}
  .plan-progress li[aria-current]{color:var(--ink);font-weight:600}.plan-progress li.failed{color:var(--bad);font-weight:600}
  .plan-progress .mark{display:grid;place-items:center;width:24px;height:24px;border:1px solid var(--line-strong);border-radius:50%;background:var(--card);font-size:0.875rem;line-height:1;font-variant-numeric:tabular-nums}
  .plan-progress li.done .mark{border-color:var(--good);color:var(--good);background:color-mix(in srgb,var(--good) 14%,var(--card))}
  .plan-progress li[aria-current] .mark{border-color:var(--accent);color:var(--accent-ink);background:var(--accent)}
  .plan-progress li.failed .mark{border-color:var(--bad);color:var(--bad);background:color-mix(in srgb,var(--bad) 14%,var(--card))}
  .plan-foot{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:8px;color:var(--muted);font-variant-numeric:tabular-nums}
  @media(prefers-reduced-motion:no-preference){
    .plan-progress::after{animation:plan-sweep 2.6s var(--ease-out) infinite}
    .plan-progress:not(.failed) .plan-rail > i.now::after{animation:plan-flow 1.4s linear infinite}
    .plan-progress li[aria-current] .mark{animation:plan-wait 1.4s ease-in-out infinite}
    @keyframes plan-sweep{to{transform:translateX(100%)}}
    @keyframes plan-flow{to{background-position:-220% 0}}
    @keyframes plan-wait{50%{transform:scale(.88);opacity:.72}}
  }
  @media(prefers-reduced-motion:reduce){.plan-rail > i::after{transition:none}}
</style>

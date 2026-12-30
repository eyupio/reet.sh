<script lang="ts">
  import GafferCompanionAvatar from '../GafferCompanionAvatar.svelte'
  import { copyLater } from '../clipboard'
  import type { GafferOutcome } from '../api'
  import { outcomeSummary, startingProgress, outcomeLaunchPhase, outcomeLaunchTone, controllerPrompt, withTask } from '../gafferOutcome'
  import { phasePath } from './outcomeProgress'

  let { record, done, resultTone, launchTrail, launchPercent, watchError, busy, onclose, onstop }: {
    record: GafferOutcome
    done: boolean
    resultTone: string
    launchTrail: { vm: string; start: string }
    launchPercent: number
    watchError: string
    busy: boolean
    onclose: () => void
    onstop: () => void
  } = $props()

  let handoffCopied = $state(false)
  let handoffBox = $state<HTMLTextAreaElement>()
  async function copyHandoff() {
    if (!handoffBox) return
    const result = await copyLater(Promise.resolve(handoffBox.value))
    handoffCopied = result.ok
    if (!result.ok) { handoffBox?.focus(); handoffBox?.select() }
  }
</script>

<div class="launch-result" class:done={done} data-status={resultTone}>
  <header class="result-head">
    <GafferCompanionAvatar size={46} mood={record.state === 'stopped' ? 'worried' : done ? '' : 'focused'} lively={!done}/>
    <p class="objective"><span class="eyebrow">Outcome</span>{record.objective}</p>
  </header>
  <ol class="launch-trail" aria-label="Launch path">
    <li class="done"><span class="trail-node" aria-hidden="true"><svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d={phasePath('done')}/></svg></span><span class="trail-label">Plan</span></li>
    {#if launchTrail.vm !== 'skip'}<li class={launchTrail.vm}><span class="trail-node" aria-hidden="true"><svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d={phasePath('vm')}/></svg></span><span class="trail-label">microVM</span></li>{/if}
    <li class={launchTrail.start}><span class="trail-node" aria-hidden="true"><svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d={phasePath('session')}/></svg></span><span class="trail-label">Sessions</span></li>
  </ol>
  {#if record.controllerId && record.state !== 'stopped'}
    {@const base = controllerPrompt(location.origin, { project: record.projectName, crew: false })}
    <div class="mcp-handoff">
      <p><strong>MCP control · {record.controllerName || 'Your agent'}</strong></p>
      <p>Give this prompt to the selected agent so it can follow the existing outcome. You can take control in Factory.</p>
      <textarea readonly rows="3" aria-label="Controller prompt" bind:this={handoffBox} value={withTask(base, `Carry on as the controller of outcome ${record.id}. It is already running. Do not start another one.`)}></textarea>
      <div class="actions"><button class="btn" type="button" onclick={copyHandoff}>{handoffCopied ? '✓ Controller prompt copied' : 'Copy controller prompt'}</button></div>
    </div>
  {/if}
  <div class="result-status">
    <p role="status" class="result-line">{done ? outcomeSummary(record.sessions) : startingProgress(record.sessions)}</p>
    <div class="launch-meter" aria-hidden="true"><i style={`--launch-progress:${launchPercent}%`}></i></div>
  </div>
  {#if (record.images ?? []).length}<ul class="outcome-images" aria-label="Images attached to the outcome">
    {#each record.images ?? [] as path (path)}<li title={path}>{path.split('/').filter(Boolean).at(-1) || path}</li>{/each}
  </ul>{/if}
  {#if record.state === 'stopped' && record.note}<p class="hint">{record.note}</p>{/if}
  {#if watchError}<p class="warning" role="alert">{watchError}</p>{/if}
  <ul class="results" aria-label="Outcome sessions">
    {#each record.sessions as item, index (item.key)}{@const phase = outcomeLaunchPhase(item)}<li class:failed={item.state === 'failed' || item.state === 'unfollowed' || item.state === 'cancelled'} data-phase={phase} data-status={outcomeLaunchTone(item, phase)} style={`--i:${index}`}><span class="phase-mark" aria-hidden="true"><svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d={phasePath(phase)}/></svg></span><div class="result-text"><strong>{item.title}</strong>{' '}<span>{item.note}</span></div>{#if item.sessionId}{' '}<a href={`/sessions?agent=${encodeURIComponent(record.agentId)}&session=${encodeURIComponent(item.sessionId)}`}>Open session<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4.5 10h10M10.5 6l4 4-4 4"/></svg></a>{/if}<span class="journey" aria-hidden="true"><i></i><i></i><i></i></span></li>{/each}
  </ul>
  {#if done}<p class="hint">Each session has its own goal naming this outcome, and its own budget. The floor groups them under the outcome; only you mark a goal complete.</p>
    <div class="actions"><button class="btn primary" type="button" onclick={() => onclose()}>Back to the Factory</button></div>
  {:else}<div class="actions"><button class="btn" type="button" onclick={() => onclose()}>Close and let it run</button><button class="btn quiet" type="button" disabled={busy} onclick={onstop}>Stop starting sessions</button></div>{/if}
</div>

<style>
  .btn{min-height:44px}
  .hint{color:var(--muted)}.warning{color:var(--bad)}.objective{white-space:pre-wrap}
  .actions{display:flex;flex-wrap:wrap;gap:8px}
  .launch-result{display:grid;gap:14px;min-width:0}
  .result-head{display:grid;grid-template-columns:auto minmax(0,1fr);align-items:center;gap:12px;padding:14px 16px;border:1px solid color-mix(in srgb,var(--status,var(--accent)) 32%,var(--line));border-radius:14px;background:linear-gradient(135deg,color-mix(in srgb,var(--status,var(--accent)) 9%,var(--card)),var(--card) 68%)}
  .result-head .objective{font:500 clamp(1.15rem,1.8vw,1.45rem)/1.3 var(--serif);overflow-wrap:anywhere}
  .result-head .eyebrow{display:block;font:600 0.875rem/1.2 var(--sans);color:var(--muted);margin-bottom:4px}
  .launch-trail{list-style:none;margin:0;padding:0 4px;display:flex;align-items:center;flex-wrap:wrap;gap:4px 0;font-size:0.875rem;color:var(--muted)}
  .launch-trail li{display:inline-flex;align-items:center;gap:7px;color:var(--muted)}
  .launch-trail li+li::before{content:'';width:28px;height:2px;margin:0 9px;border-radius:2px;background:var(--line)}
  .launch-trail .trail-node{display:grid;place-items:center;width:24px;height:24px;border:1px solid var(--line);border-radius:50%;background:var(--card);color:var(--muted)}
  .launch-trail .trail-node svg{width:14px;height:14px;display:block}
  .launch-trail .trail-label{font-weight:600}
  .launch-trail li.done{color:var(--ink-soft)}.launch-trail li.done .trail-node{border-color:var(--good);color:var(--good);background:color-mix(in srgb,var(--good) 14%,var(--card))}.launch-trail li.done+li::before{background:color-mix(in srgb,var(--good) 55%,var(--line))}
  .launch-trail li.active{color:var(--ink)}.launch-trail li.active .trail-node{border-color:var(--accent);color:var(--accent-ink);background:var(--accent)}
  .launch-trail li.waiting .trail-node{border-color:var(--warn);color:var(--warn);background:color-mix(in srgb,var(--warn) 14%,var(--card))}
  .launch-trail li.failed{color:var(--bad)}.launch-trail li.failed .trail-node{border-color:var(--bad);color:var(--bad);background:color-mix(in srgb,var(--bad) 14%,var(--card))}
  .mcp-handoff{display:grid;gap:10px;padding:14px 16px;border:1px solid color-mix(in srgb,var(--info) 40%,var(--line));border-radius:12px;background:color-mix(in srgb,var(--info) 8%,var(--card))}
  .result-status{display:grid;gap:8px}
  .result-line{position:relative;display:flex;align-items:center;gap:10px;margin:0;padding:12px 16px;border:1px solid color-mix(in srgb,var(--status,var(--accent)) 42%,var(--line));border-radius:12px;background:color-mix(in srgb,var(--status,var(--accent)) 11%,var(--card));color:var(--ink);font-weight:600;overflow-wrap:anywhere}
  .result-line::before{content:'';flex:none;width:10px;height:10px;border-radius:50%;background:var(--status,var(--accent))}
  .launch-meter{position:relative;height:6px;border-radius:999px;background:color-mix(in srgb,var(--status,var(--accent)) 16%,var(--line-soft));overflow:hidden}
  .launch-meter i{display:block;height:100%;width:var(--launch-progress,0%);min-width:6px;border-radius:inherit;background:linear-gradient(90deg,color-mix(in srgb,var(--status,var(--accent)) 72%,var(--ink)),var(--status,var(--accent)));transition:width .7s var(--ease-out)}
  .launch-result:not(.done) .launch-meter::after{content:'';position:absolute;inset:0;pointer-events:none;background:linear-gradient(105deg,transparent 25%,color-mix(in srgb,var(--ink) 35%,transparent) 50%,transparent 75%);transform:translateX(-100%)}
  .outcome-images{list-style:none;margin:0;padding:0;display:flex;flex-wrap:wrap;gap:6px}.outcome-images li{display:inline-flex;align-items:center;gap:6px;padding:4px 11px;border:1px solid color-mix(in srgb,var(--accent) 34%,var(--line));border-radius:999px;background:var(--accent-wash);color:var(--ink-soft);font-size:0.875rem;overflow-wrap:anywhere}.outcome-images li::before{content:'';flex:none;width:6px;height:6px;border-radius:50%;background:var(--accent-text)}
  .results{list-style:none;margin:0;padding:0;display:grid;gap:10px}
  .results li{position:relative;display:grid;grid-template-columns:42px minmax(0,1fr) auto;align-items:start;gap:4px 14px;padding:14px 16px;min-width:0;overflow-wrap:anywhere;border:1px solid var(--status-edge);border-radius:14px;background:linear-gradient(135deg,color-mix(in srgb,var(--status) 11%,var(--card)),var(--card) 62%);box-shadow:0 12px 26px -24px var(--scrim);transition:border-color .3s var(--ease-out),box-shadow .3s var(--ease-out),transform .3s var(--ease-out)}
  .phase-mark{grid-column:1;grid-row:1/span 2;align-self:start;position:relative;display:grid;place-items:center;width:42px;height:42px;border:1px solid var(--status-edge);border-radius:50%;background:color-mix(in srgb,var(--status) 12%,var(--card));color:var(--status)}
  .phase-mark svg{width:20px;height:20px;display:block}
  .result-text{grid-column:2;grid-row:1;display:grid;gap:2px;min-width:0}
  .result-text strong{font-size:1rem;line-height:1.35;color:var(--ink);font-weight:600}
  .result-text span{font-size:0.875rem;line-height:1.45;color:var(--ink-soft)}
  .results a{grid-column:3;grid-row:1;align-self:start;display:inline-flex;align-items:center;gap:6px;min-height:44px;padding:8px 12px;border:1px solid color-mix(in srgb,var(--accent) 36%,var(--line));border-radius:999px;background:var(--card);color:var(--accent-text);font-weight:600;text-decoration:none;white-space:nowrap;transition:background-color .2s var(--ease-out),border-color .2s var(--ease-out)}
  .results a svg{width:16px;height:16px;flex:none;transition:transform .2s var(--ease-out)}
  .results a:hover{background:var(--accent-wash);border-color:var(--accent)}.results a:hover svg{transform:translateX(2px)}
  .journey{grid-column:2/-1;grid-row:2;display:flex;gap:5px;margin-top:6px;min-width:0}
  .journey i{flex:1 1 0;height:4px;border-radius:999px;background:color-mix(in srgb,var(--ink) 12%,transparent)}
  .results li[data-phase='vm'] .journey i:nth-child(1),.results li[data-phase='session'] .journey i:nth-child(1),.results li[data-phase='session'] .journey i:nth-child(2),.results li[data-phase='stage'] .journey i:nth-child(1),.results li[data-phase='stage'] .journey i:nth-child(2),.results li[data-phase='done'] .journey i,.results li[data-phase='unfollowed'] .journey i:nth-child(1),.results li[data-phase='unfollowed'] .journey i:nth-child(2),.results li[data-phase='failed'] .journey i:nth-child(1){background:var(--status)}
  .results li[data-phase='vm'] .journey i:nth-child(1),.results li[data-phase='vm-wait'] .journey i:nth-child(1),.results li[data-phase='session'] .journey i:nth-child(2),.results li[data-phase='stage'] .journey i:nth-child(3){background:linear-gradient(90deg,var(--status),color-mix(in srgb,var(--status) 45%,var(--ink)),var(--status));background-size:220% 100%}
  .results li[data-phase='failed'] .journey i{background:color-mix(in srgb,var(--status) 26%,transparent)}.results li[data-phase='failed'] .journey i:nth-child(1){background:var(--status)}
  @media(max-width:599px){.results li{grid-template-columns:38px minmax(0,1fr);gap:4px 12px;padding:12px}.phase-mark{width:38px;height:38px;grid-row:1/span 3}.results a{grid-column:2;grid-row:2;justify-self:start;margin-top:4px;white-space:normal}.journey{grid-column:2;grid-row:3;margin-top:8px}}
  @media(hover:hover) and (prefers-reduced-motion:no-preference){.results li:hover{border-color:color-mix(in srgb,var(--status) 62%,var(--line));box-shadow:0 16px 32px -24px var(--scrim);transform:translateY(-1px)}}
  @media(prefers-reduced-motion:no-preference){
    .results li{animation:result-in .5s var(--ease-out) both;animation-delay:calc(var(--i,0) * 70ms)}
    .results li[data-status='starting'] .phase-mark::after{content:'';position:absolute;inset:-1px;border:1.5px solid transparent;border-top-color:var(--status);border-right-color:var(--status);border-radius:50%;animation:phase-spin 1.4s linear infinite}
    .results li[data-phase='stage'] .phase-mark svg{animation:phase-breathe 2.2s ease-in-out infinite}
    .results li[data-phase='vm'] .journey i:nth-child(1),.results li[data-phase='vm-wait'] .journey i:nth-child(1),.results li[data-phase='session'] .journey i:nth-child(2),.results li[data-phase='stage'] .journey i:nth-child(3){animation:journey-flow 1.6s linear infinite}
    .launch-result:not(.done) .launch-meter::after{animation:meter-sheen 1.9s linear infinite}
    .launch-trail li.active .trail-node{animation:trail-pulse 1.8s ease-in-out infinite}
    @keyframes result-in{from{transform:translateY(8px) scale(.985)}}
    @keyframes phase-spin{to{transform:rotate(360deg)}}
    @keyframes phase-breathe{50%{transform:scale(1.08)}}
    @keyframes journey-flow{to{background-position:-220% 0}}
    @keyframes meter-sheen{to{transform:translateX(100%)}}
    @keyframes trail-pulse{50%{transform:scale(.9);opacity:.8}}
  }
  @media(max-width:599px){.result-head{gap:10px;padding:12px}.result-head .objective{font-size:1.15rem}}
  @media(prefers-reduced-motion:reduce){.results li,.results a,.results a svg,.launch-meter i{transition:none}.results a:hover svg{transform:none}}
</style>

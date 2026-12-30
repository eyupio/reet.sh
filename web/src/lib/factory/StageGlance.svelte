<script lang="ts">
  import { changeGafferPipelineStage, setGafferStageMode, type GafferOutcome, type GafferOutcomeSession } from '../api'
  import { agentActivity, pipelineAgentUsage, stageChoice, stageOnYolo } from '../gafferOutcome'
  import { crewEffortChoices, effortUnion, mergeMachineModels } from '../crewChoices'
  import { shortAge } from '../home'
  import { toolName } from '../agentLaunch'
  import { modelEfforts, modelLabel, type MachineModels } from '../models'
  import { reportedEfforts } from '../terminal/launchOptions'
  import { allModels, sessionHref, structuredAgent, type TerminalMachine } from '../terminal/api'
  import type { FactoryItem } from './factoryList'
  import AgentControl from '../AgentControl.svelte'
  import StagePipeline from './StagePipeline.svelte'

  // What a working pipeline's row shows under the pointer: where it stands, what the stage in hand is running on,
  // how long it has been there and what it has used, with the ways in and the two settings a person is most likely to
  // change mid-run. The row stays the link; these are shortcuts beside it.
  let { item, record, piece, machines, now, noYolo = '', onchanged }: {
    item: FactoryItem
    record: GafferOutcome
    piece: GafferOutcomeSession
    /** The account's machines, for the effort levels the stage's agent offers. */
    machines?: TerminalMachine[]
    now: number
    /** Why YOLO cannot be chosen, from its project or Settings (`yoloRule`); empty when it can. */
    noYolo?: string
    onchanged?: (next: GafferOutcome) => void | Promise<void>
  } = $props()

  const stages = $derived(piece.stages ?? [])
  const stage = $derived(item.at >= 0 ? stages[item.at] : undefined)
  const done = $derived(item.nodes.filter(node => node.state === 'done').length)
  const activity = $derived(agentActivity(stage, now))
  const applied = $derived(stageChoice(stage))
  const usage = $derived(pipelineAgentUsage(piece))
  const tool = $derived(stage?.tool ?? record.tool)
  const model = $derived(stage?.appliedModel ?? stage?.model ?? '')
  const inStage = $derived(stage?.startedAt ? shortAge(Math.max(0, now - stage.startedAt)) : '')
  const mode = $derived(stage?.stageMode ?? '')
  // A stage on YOLO can always be put on Ask me. Where YOLO is not allowed that counts one that follows a run on it.
  const offersAsk = $derived(mode === 'yolo' || !!noYolo && stageOnYolo(record, stage))
  const session = $derived(piece.sessionId && piece.sessionState !== 'gone' ? sessionHref({ agentId: record.agentId, id: piece.sessionId }) : '')
  const pipeline = $derived(`/factory?pipeline=${encodeURIComponent(item.id)}`)
  const tokens = $derived(usage.reported ? usage.tokens.toLocaleString('en-GB') : 'Not reported')
  const current = $derived(item.at >= 0 ? item.nodes[item.at]?.label ?? '' : '')

  // What the machines say each model takes. A failed read leaves the agent's own levels.
  let list = $state<MachineModels | null>(null)
  $effect(() => {
    const id = tool, life = new AbortController()
    list = null
    void allModels(id, life.signal).then(answer => { if (!life.signal.aborted) list = mergeMachineModels(id, answer.machines) }).catch(() => { /* a helper only */ })
    return () => life.abort()
  })
  // The effort levels the stage's agent offers on this account, as the stage panel asks them.
  const efforts = $derived.by(() => {
    const saved = stage?.effort ?? ''
    if (!machines) return crewEffortChoices({ offered: undefined, saved })
    const supporting = machines.filter(machine => structuredAgent(machine.capabilities, tool))
    const agent = supporting.length ? effortUnion(supporting.map(machine => reportedEfforts(tool, machine.capabilities))) : null
    return crewEffortChoices({ offered: agent && modelEfforts(agent, list, model, true), agent, saved })
  })

  let busy = $state(''), yoloAsked = $state(false)
  let notice = $state<{ text: string; bad?: boolean } | null>(null)
  // A different stage (or a poll bringing one in) starts with no confirmation pending.
  $effect(() => { void item.at; void stage?.sessionId; yoloAsked = false })

  async function setEffort(value: string) {
    if (!stage || busy || value === (stage.effort ?? '')) return
    busy = 'effort'; notice = null
    try {
      const next = await changeGafferPipelineStage(record, piece.key, item.at, { tool: stage.tool, model: stage.model ?? '', effort: value, provider: stage.provider })
      await onchanged?.(next)
      const here = piece.state === 'following' && item.at === (piece.stage ?? 0)
      notice = { text: here ? 'Saved. It applies when this stage next starts.' : 'Saved. This stage starts on the new effort.' }
    } catch (e) {
      notice = { text: e instanceof Error ? e.message : 'That effort could not be saved.', bad: true }
    } finally { busy = '' }
  }

  async function setMode(next: '' | 'yolo' | 'ask') {
    if (!stage || busy || mode === next || next === 'yolo' && noYolo) return
    if (next === 'yolo' && !yoloAsked) { yoloAsked = true; notice = null; return }
    busy = 'mode'; yoloAsked = false; notice = null
    try {
      const answer = await setGafferStageMode(record, piece.key, item.at, next)
      await onchanged?.(answer.outcome)
      const word = next === 'yolo' ? 'This stage is on YOLO: its agent acts without asking you, and Gaffer decides when it stops.' : next === 'ask' ? 'This stage asks you before it acts.' : 'This stage follows the run’s mode again.'
      notice = { text: word + (answer.notSwitched ? ' Its running session keeps its old approvals until it next starts.' : '') }
    } catch (e) {
      notice = { text: e instanceof Error ? e.message : 'That mode could not be changed.', bad: true }
    } finally { busy = '' }
  }
</script>

<div class="stage-glance" role="group" aria-label={`Details for ${item.title}`}>
  <header>
    <p class="status"><span class="chip" class:good={item.kind === 'running' || item.kind === 'controller'} class:starting={item.kind === 'starting'}>{item.chip}</span>{#if current}<span class="sep" aria-hidden="true">·</span><span>{current}</span><span class="sep" aria-hidden="true">·</span><span>stage {item.at + 1} of {item.nodes.length}</span><span class="sep" aria-hidden="true">·</span>{/if}<span>{done} done</span></p>
    <h3>{item.title}</h3>
    <p class="objective">{item.objective}</p>
    {#if item.orchestrator}<p class="orch"><AgentControl name={item.orchestrator} client={item.orchestratorClient} /></p>{/if}
    <p class="where">{record.projectName || 'Project'} · pipeline {item.index} of {item.of}</p>
  </header>

  {#if item.nodes.length}
    <StagePipeline nodes={item.nodes} at={item.at} size="circles" note={item.caption} label={`Stages of ${item.title}`}/>
  {/if}

  <dl class="facts">
    <div><dt>Agent</dt><dd>{toolName(tool)}{model ? ` · ${modelLabel(model)}` : ''}</dd></div>
    <div class="effort"><dt><label for={`${item.id}-effort`}>Effort</label></dt><dd>
      {#if stage && !efforts.disabled}
        <select id={`${item.id}-effort`} value={stage.effort ?? ''} onchange={event => void setEffort(event.currentTarget.value)}>
          {#each efforts.options as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
        </select>
      {:else}<span class="quiet">{stage ? (efforts.options[0]?.label ?? '—') : '—'}</span>{/if}
    </dd></div>
    <div><dt>In this stage</dt><dd>{inStage || '—'}</dd></div>
    <div><dt>Tokens</dt><dd>{tokens}</dd></div>
  </dl>

  {#if activity.text}<p class="activity">{activity.text}</p>{/if}
  {#if applied && applied.tone !== 'good'}<p class="warning">{applied.label}. {applied.text}</p>{/if}
  {#if noYolo && stage}<p class="activity" id={`${item.id}-no-yolo`}>{noYolo}</p>{/if}
  {#if yoloAsked && !noYolo}<p class="warning">YOLO answers every request for this stage without asking you. Gaffer still decides when it stops.</p>{/if}
  {#if notice}<p class="notice" class:bad={notice.bad} role="status">{notice.text}</p>{/if}

  <footer>
    <div class="links">
      {#if session}<a class="primary" href={session}>Open session</a>{/if}
      <a href={pipeline}>Factory</a>
    </div>
    {#if stage}
      <div class="modes" role="group" aria-label={`Approvals for the ${item.chip.toLowerCase()} stage`}>
        <span class="mode-word" class:yolo={mode === 'yolo'}>{mode === 'yolo' ? 'YOLO' : mode === 'ask' ? 'Asks you' : 'Run default'}</span>
        <!-- aria-disabled, not disabled: Ask me turns into this button, and the focus stays on it. -->
        <button type="button" class:yolo={!offersAsk} aria-disabled={!offersAsk && noYolo ? 'true' : undefined} aria-describedby={!offersAsk && noYolo ? `${item.id}-no-yolo` : undefined} onclick={() => void setMode(offersAsk ? 'ask' : 'yolo')}>{offersAsk ? 'Ask me' : yoloAsked && !noYolo ? 'Confirm YOLO' : 'YOLO'}</button>
        {#if mode}<button type="button" disabled={!!noYolo && !!record.yolo} aria-describedby={noYolo && record.yolo ? `${item.id}-no-yolo` : undefined} onclick={() => void setMode('')}>Run mode</button>{/if}
        {#if yoloAsked && !noYolo}<button type="button" onclick={() => (yoloAsked = false)}>Cancel</button>{/if}
      </div>
    {/if}
  </footer>
</div>

<style>
  .stage-glance { display: grid; gap: 12px; padding: 14px 16px 15px; font-size: 0.875rem; line-height: 1.45; }
  .stage-glance :global(.caption) { text-wrap: balance; }
  header { display: grid; gap: 4px; min-width: 0; }
  .status { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; margin: 0; color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .chip { padding: 1px 8px; border: 1px solid var(--line-strong); border-radius: 999px; color: var(--muted); font-weight: 600; white-space: nowrap; }
  .chip.good { border-color: var(--good); color: var(--good); }
  .chip.starting { border-color: var(--status-starting); color: var(--status-starting); }
  .sep { color: var(--line-strong); }
  h3 { margin: 0; font: 600 1rem/1.3 var(--sans); overflow-wrap: anywhere; }
  .objective { margin: 0; color: var(--ink-soft); overflow-wrap: anywhere; }
  .where { margin: 0; color: var(--muted); font-size: 0.875rem; }
  .orch { display: flex; margin: 0; }
  .facts { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px 14px; margin: 0; padding-top: 10px; border-top: 1px solid var(--line-soft); }
  .facts > div { display: grid; gap: 2px; min-width: 0; }
  dt { color: var(--muted); font-size: 0.875rem; }
  dd { margin: 0; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .effort select { width: 100%; min-height: 32px; padding: 3px 8px; border-radius: 7px; font: inherit; background: var(--card); }
  .quiet { color: var(--muted); }
  .activity { margin: 0; color: var(--muted); }
  .warning { margin: 0; color: var(--warn); }
  .notice { margin: 0; color: var(--good); }
  .notice.bad { color: var(--bad); }
  footer { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; padding-top: 11px; border-top: 1px solid var(--line-soft); }
  .links, .modes { display: flex; align-items: center; gap: 6px; }
  .links { margin-right: auto; }
  .links a, .modes button { display: inline-flex; align-items: center; min-height: 32px; padding: 0 10px; border: 1px solid var(--line); border-radius: 7px; background: transparent; color: var(--ink); font: 500 0.875rem var(--sans); text-decoration: none; cursor: pointer; white-space: nowrap; }
  .links a.primary { border-color: var(--accent); background: var(--accent); color: var(--accent-ink); font-weight: 600; }
  .links a:hover, .modes button:hover:not(:disabled, [aria-disabled='true']) { border-color: var(--muted); }
  .links a.primary:hover { border-color: var(--accent); background: color-mix(in srgb, var(--accent) 90%, var(--ink)); }
  .modes button.yolo { border-color: var(--warn); color: var(--warn); }
  .modes button:is(:disabled, [aria-disabled='true']) { opacity: 0.55; cursor: default; }
  .links a:focus-visible, .modes button:focus-visible, .effort select:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .mode-word { color: var(--muted); font-size: 0.875rem; }
  .mode-word.yolo { padding: 1px 8px; border: 1px solid var(--warn); border-radius: 999px; color: var(--warn); font-weight: 600; }
  @media (prefers-reduced-motion: no-preference) { .modes button { transition: border-color 0.12s ease-out; } }
  @media (pointer: coarse) { .links a, .modes button { min-height: 40px; } }
</style>

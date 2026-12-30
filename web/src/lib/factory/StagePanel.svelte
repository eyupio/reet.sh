<script lang="ts">
// One stage of a running pipeline, opened from the stages line or the stage list: what it is on, what its session was
// read back to be running, and the agent, model and effort it will start on. A stage still to come takes a change when
// it starts; the stage in hand takes it when it next starts, so the restart action sits beside the note.
import { onMount, tick } from 'svelte'
import { addGafferPipelineStage, changeGafferPipelineStage, listModelFavourites, removeGafferPipelineStage, setGafferStageMode, type GafferOutcome } from '../api'
import { allModels, chatControls, chatToolName, structuredAgent, terminalMachines, type TerminalMachine } from '../terminal/api'
import { CATALOGUE, CHAT_AGENTS, effortLabel } from '../catalogue'
import { reportedEfforts } from '../terminal/launchOptions'
import { agentOptionLabel, crewEffortChoices, crewModelNote, effortUnion, mergeMachineModels, offeredEfforts } from '../crewChoices'
import { defaultTier, runMode, runModeLabel, stageChoice, stageName, tierLabel } from '../gafferOutcome'
import { shell } from '../dialogShell'
import GafferModelSelect from '../GafferModelSelect.svelte'
import ClineSourceSelect from '../ClineSourceSelect.svelte'
import { modelEfforts, type MachineModels, type ModelFavourite } from '../models'
import { addableStages, stageChangeBlocker, stageRemoveBlocker } from './stageEdit'
import { mergesByItself } from './PipelineChoices.svelte'

let { record, pipelineKey, at, noYolo = '', onchanged, onclose, onrestart, inline = false }: {
  record: GafferOutcome
  pipelineKey: string
  at: number
  /** Why YOLO cannot be chosen, from its project or Settings (`yoloRule`); empty when it can. */
  noYolo?: string
  onchanged?: (outcome: GafferOutcome) => void
  onclose: () => void
  /** Ends the stage in hand's session and runs it again, for a stage whose change waits for its next start. */
  onrestart?: () => void
  /** Drawn in place, as the pathway inspector is on a wide screen, rather than as a modal sheet. */
  inline?: boolean
} = $props()

const uid = $props.id()
const life = new AbortController()

let dialog = $state<HTMLDialogElement>()
let inlineEl = $state<HTMLElement>()
// svelte-ignore state_referenced_locally
let outcome = $state.raw(record)
// svelte-ignore state_referenced_locally
let selected = $state(at)
const piece = $derived(outcome.sessions.find(row => row.key === pipelineKey))
const stages = $derived(piece?.stages ?? [])
const stage = $derived(stages[selected])
const here = $derived(!!piece && !piece.pathwayId && selected === (piece.stage ?? 0) && stage?.state === 'running')

// The supporting lists: the person's favourite models, the machines and each agent's models and efforts.
let favourites = $state.raw<ModelFavourite[]>([])
let machines = $state.raw<TerminalMachine[] | null>(null)
let machinesFailed = $state(false)
let models = $state<Record<string, MachineModels | null>>({})
let modelsRead = $state<Record<string, boolean>>({})
let modelsFailed = $state<Record<string, boolean>>({})

let tool = $state(''), model = $state(''), effort = $state(''), provider = $state('')

const onMachines = (tool: string): boolean | null => machines ? machines.some(m => !!structuredAgent(m.capabilities, tool)) : null
const machineEfforts = (tool: string): string[] | null | undefined => machinesFailed ? null : !machines ? undefined : onMachines(tool) ? effortUnion(machines.map(m => reportedEfforts(tool, m.capabilities))) : null

// A running session reports the effort levels its agent really offers, including any the machine's cached report omits.
let liveEfforts = $state<string[] | null>(null)
let liveFor = ''
$effect(() => {
  const id = here ? stage?.sessionId ?? '' : ''
  if (!id || id === liveFor) return
  liveFor = id
  liveEfforts = null
  void chatControls(id, life.signal).then(answer => {
    if (life.signal.aborted || id !== liveFor) return
    const option = answer.controls.options.find(one => one.category === 'thought_level')
    liveEfforts = option ? option.values.filter(level => level && level !== 'default') : []
  }).catch(() => { if (!life.signal.aborted && id === liveFor) liveEfforts = null })
})
// The running session's levels, and the level it is on, are offered for the stage's own agent.
const liveLevels = $derived(here && tool === (stage?.tool ?? '') ? effortUnion([liveEfforts ?? [], ...(stage?.appliedEffort ? [[stage.appliedEffort]] : [])]) : [])
// A stage still to come has no session to ask, and some agents (OpenCode) list their levels per model only once one runs. An empty report
// for it is then unknown rather than none, so the start levels are offered; the controller starts the stage on the nearest level offered.
// What the machines say of the chosen model narrows both, except the session's own levels on the model it is running.
const offered = (tool: string, model: string): readonly string[] | null | undefined => {
  if (CATALOGUE.find(agent => agent.id === tool)?.chatEffort === false) return []
  const of = (levels: readonly string[], chat = false) => modelEfforts(levels, models[tool], model.trim(), chat)
  const reported = machineEfforts(tool)
  if (reported && !reported.length && !liveLevels.length && !here) return null
  return offeredEfforts(reported && of(reported, true), model === (stage?.model ?? '') ? liveLevels : of(liveLevels))
}

let busy = $state(false), notice = $state(''), bad = $state(false)

$effect(() => {
  // Another read of the outcome can arrive while the panel is open; keep the newer one.
  if (record.revision > outcome.revision) outcome = record
})
$effect(() => {
  // The stages line can pick another stage while this panel stays open.
  selected = at
})
$effect(() => {
  if (stages.length) selected = Math.min(selected, stages.length - 1)
})
$effect(() => {
  const row = stage
  if (!row) return
  tool = row.tool ?? ''
  model = row.model ?? ''
  effort = row.effort ?? ''
  provider = row.provider ?? ''
})

const efforts = $derived(crewEffortChoices({ offered: offered(tool, model), agent: offered(tool, ''), saved: effort }))
const changeBlocked = $derived(piece ? stageChangeBlocker(piece, selected, !!outcome.archivedAt) : 'That pipeline is not part of this outcome.')
const removeBlocked = $derived(piece ? stageRemoveBlocker(piece, selected, !!outcome.archivedAt) : 'That pipeline is not part of this outcome.')
const addable = $derived(piece ? addableStages(piece, !!outcome.archivedAt) : [])
const applied = $derived(stageChoice(stage))
const tier = $derived(stage ? (stage.tier ? tierLabel(stage.tier) : tierLabel(defaultTier(stage.kind))) : '')

// Each agent's models across the account's machines, read once when it is first shown.
$effect(() => {
  if (!tool || tool in models) return
  models[tool] = null
  const wanted = tool
  void allModels(wanted, life.signal).then(answer => { models[wanted] = mergeMachineModels(wanted, answer.machines); modelsRead[wanted] = true }).catch(() => { if (!life.signal.aborted) modelsFailed[wanted] = true })
})

// The inline panel is part of the page, not a dialog, so Escape is handled here.
let onKey: ((event: KeyboardEvent) => void) | undefined
onMount(() => {
  if (inline) {
    // Leave Escape to a dialog or popover opened above the panel; only close the panel when it is the top thing.
    onKey = event => { if (event.key === 'Escape' && !document.querySelector(':popover-open, dialog[open]')) { event.preventDefault(); close() } }
    window.addEventListener('keydown', onKey)
    // The panel is drawn at the foot of a long detail: bring it into view above the sticky action bar when it opens.
    void tick().then(() => inlineEl?.scrollIntoView({ block: 'start' }))
  } else dialog?.showModal()
  void listModelFavourites(life.signal).then(answer => { favourites = answer.favourites }).catch(() => { /* a helper only */ })
  void terminalMachines(life.signal).then(list => { machines = list }).catch(() => { if (!life.signal.aborted) machinesFailed = true })
  return () => { if (onKey) window.removeEventListener('keydown', onKey); dialog?.close(); life.abort() }
})

const say = (text: string, failed = false) => { notice = text; bad = failed }

async function save() {
  if (!stage || busy) return
  busy = true; notice = ''
  try {
    const next = await changeGafferPipelineStage(outcome, pipelineKey, selected, { tool, model, effort, provider })
    outcome = next; onchanged?.(next)
    say(here ? 'Saved. It applies when this stage next starts.' : 'Saved. This stage starts on the new choice.')
  } catch (e) {
    say(e instanceof Error ? e.message : 'That change could not be saved.', true)
  } finally { busy = false }
}

async function add(kind: string, label: string) {
  if (busy) return
  busy = true; notice = ''
  try {
    const next = await addGafferPipelineStage(outcome, pipelineKey, kind, { tool, model, effort, provider })
    outcome = next; onchanged?.(next)
    const added = next.sessions.find(row => row.key === pipelineKey)?.stages?.findIndex(row => row.kind === kind) ?? -1
    if (added >= 0) selected = added
    say(`Added the ${label} stage in pipeline order.`)
  } catch (e) {
    say(e instanceof Error ? e.message : 'That stage could not be added.', true)
  } finally { busy = false }
}

async function remove() {
  if (busy) return
  busy = true; notice = ''
  try {
    const next = await removeGafferPipelineStage(outcome, pipelineKey, selected)
    outcome = next; onchanged?.(next)
    selected = Math.max(0, Math.min(selected, (next.sessions.find(row => row.key === pipelineKey)?.stages?.length ?? 1) - 1))
    say('Removed the stage.')
  } catch (e) {
    say(e instanceof Error ? e.message : 'That stage could not be removed.', true)
  } finally { busy = false }
}

// The stage's own mode. YOLO is confirmed in place first, as the run's switch is.
let yoloAsked = $state(false)
$effect(() => { void selected; yoloAsked = false })
const modeLocked = $derived(!!outcome.archivedAt || stage?.state === 'done')
// What the stage runs on, whether set here or taken from the run. Choosing what the run already is follows the run.
// A merge that happens by itself on an Ask me run does not ask, so there Ask me stays a choice to make.
const mergesAnyway = $derived(stage?.kind === 'merge' && runMode(outcome) === 'ask' && !!piece && mergesByItself(outcome, piece))
const modeNow = $derived(stage?.stageMode || (mergesAnyway ? '' : runMode(outcome)))
async function setMode(want: '' | 'yolo' | 'ask') {
  // On a merge stage Ask me also holds the merge, which following the run does not.
  const mode = want === runMode(outcome) && !(want === 'ask' && stage?.kind === 'merge') ? '' : want
  if (!stage || busy || want === modeNow || (stage.stageMode ?? '') === mode) return
  if (mode === 'yolo' && !yoloAsked) { yoloAsked = true; return }
  busy = true; notice = ''; yoloAsked = false
  try {
    const answer = await setGafferStageMode(outcome, pipelineKey, selected, mode)
    outcome = answer.outcome; onchanged?.(answer.outcome)
    const word = mode === 'yolo' ? 'This stage is on YOLO: its agent acts without asking you, and Gaffer decides when it stops.' : mode === 'ask' ? `This stage asks you: its agent asks before it acts, and you decide when it stops.${stage.kind === 'merge' ? ' The merge waits for you.' : ''}` : `This stage follows the run again (${runModeLabel(outcome)}).`
    say(word + (answer.notSwitched ? ' Its running session could not be switched and keeps its old approvals until it next starts.' : ''))
  } catch (e) {
    say(e instanceof Error ? e.message : 'That mode could not be changed.', true)
  } finally { busy = false }
}

function close() { onclose() }
</script>

{#snippet body()}
  <section class="panel">
    <header class="head" data-shell-head>
      <div>
        <p class="eyebrow">Stage {selected + 1} of {stages.length}</p>
        <h2 id={`${uid}-title`}>{stage ? (stage.part ? `${stageName(stage)}: ${stage.part}` : stageName(stage)) : 'Stage'}</h2>
      </div>
      <button type="button" class="btn quiet" data-shell-close onclick={close}>Close</button>
    </header>

    <div class="body" data-shell-body>
      {#if !stage}
        <p class="note">That stage is no longer part of this pipeline.</p>
      {:else}
        <dl class="facts">
          <div><dt>Agent</dt><dd>{chatToolName(stage.tool)}{model ? ` · ${model}` : ''}</dd></div>
          <div><dt>Effort</dt><dd>{effortLabel(stage.effort ?? '') || 'The agent’s default'}</dd></div>
          <div><dt>Tier</dt><dd>{tier}</dd></div>
          {#if stage.tierWhy}<div><dt>{stage.tierWhyFrom === 'work-order' ? 'The work order’s reason' : 'Why this tier'}</dt><dd>{stage.tierWhy}</dd></div>{/if}
          {#if stage.tierHeld}<div><dt>When sent back</dt><dd>{stage.tierHeld}</dd></div>{/if}
          {#if applied}<div><dt>Applied</dt><dd class:low={applied.tone === 'bad'}><strong>{applied.label}.</strong> {applied.text}</dd></div>{/if}
          {#if stage.effortNotOffered}<div><dt>Effort asked</dt><dd>{effortLabel(stage.effortNotOffered)} was not offered, so the stage starts on {effortLabel(stage.effort ?? '') || 'the agent’s default effort'}.</dd></div>{/if}
        </dl>

        <section class="mode" aria-labelledby={`${uid}-mode`}>
          <p class="label" id={`${uid}-mode`}>Mode for this stage</p>
          {#if modeLocked}<p class="note">{stage.stageMode === 'yolo' ? 'YOLO' : stage.stageMode === 'ask' ? 'Ask me' : `Followed the run (${runModeLabel(outcome)})`}</p>
          {:else}
            <div class="modes" role="group" aria-labelledby={`${uid}-mode`}>
              <button type="button" class="btn quiet" aria-pressed={modeNow === 'yolo'} disabled={busy || !!noYolo && modeNow !== 'yolo'} aria-describedby={noYolo ? `${uid}-no-yolo` : undefined} onclick={() => void setMode('yolo')}>YOLO</button>
              <button type="button" class="btn quiet" aria-pressed={modeNow === 'ask'} disabled={busy} onclick={() => void setMode('ask')}>Ask me</button>
            </div>
            <p class="note">{#if stage.stageMode}Set for this stage only. <button type="button" class="btn quiet" disabled={busy || !!noYolo && !!outcome.yolo} aria-describedby={noYolo && outcome.yolo ? `${uid}-no-yolo` : undefined} onclick={() => void setMode('')}>Follow the run ({runModeLabel(outcome)})</button>{:else}Same as the run ({runModeLabel(outcome)}).{#if mergesAnyway} It merges by itself when green. Choose Ask me to have it wait for you.{/if}{/if}</p>
            {#if noYolo}<p class="note" id={`${uid}-no-yolo`}>{noYolo}</p>{/if}
            {#if yoloAsked && !noYolo}<div class="confirm" role="group" aria-label="Put this stage on YOLO?">
              <p class="note">On YOLO this stage’s agent runs commands and changes files without asking you, and Gaffer decides what happens when the stage stops. It does not change who decides the merge.</p>
              <div class="actions">
                <button type="button" class="btn primary" disabled={busy} onclick={() => void setMode('yolo')}>Put this stage on YOLO</button>
                <button type="button" class="btn quiet" onclick={() => (yoloAsked = false)}>Cancel</button>
              </div>
            </div>{/if}
          {/if}
        </section>

        {#if changeBlocked}
          <p class="note">{changeBlocked}</p>
        {:else}
          {#if here}<p class="note"><strong>This stage is in hand.</strong> A change applies when this stage next starts, after a retry, restart or send back.{#if onrestart} <button type="button" class="inline" disabled={busy} onclick={() => { onrestart(); close() }}>Restart this stage</button>{/if}</p>{/if}
          <div class="fields">
            <label class="field"><span class="label">Agent</span>
              <select value={tool} onchange={event => { tool = (event.currentTarget as HTMLSelectElement).value; model = ''; effort = ''; provider = '' }}>
                {#each CHAT_AGENTS as id (id)}<option value={id}>{agentOptionLabel(chatToolName(id), onMachines(id))}</option>{/each}
              </select>
            </label>
            <div class="field"><span class="label">Model</span>
              {#key selected}<GafferModelSelect label="Model" {tool} value={model} machine={modelsFailed[tool] ? null : modelsRead[tool] ? models[tool] : 'reading'} source={provider} {favourites} everywhere
                note={crewModelNote({ failed: !!modelsFailed[tool], read: !!modelsRead[tool], listed: !!models[tool]?.models?.length })}
                onchange={next => { model = next; const levels = offered(tool, next); if (effort && levels && !levels.includes(effort)) effort = '' }} />{/key}
            </div>
            <label class="field"><span class="label">Effort</span>
              <select value={effort} disabled={efforts.disabled} onchange={event => effort = (event.currentTarget as HTMLSelectElement).value}>
                {#each efforts.options as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
              </select>
            </label>
            {#if tool === 'cline'}
              <div class="field wide"><span class="label">Cline billing source</span>
                <ClineSourceSelect label="Cline billing source" showLabel={false} star={false} value={provider} saved={provider} onchange={next => provider = next} />
              </div>
            {/if}
          </div>
          {#if efforts.unoffered}<p class="note">If the agent does not offer this effort, the stage starts on the nearest lower level the agent offers, or on its default effort.</p>{/if}
          <div class="actions">
            <button type="button" class="btn primary" disabled={busy} onclick={() => void save()}>{busy ? 'Saving…' : 'Save change'}</button>
            {#if !removeBlocked}<button type="button" class="btn quiet danger" disabled={busy} onclick={() => void remove()}>Remove this stage</button>{/if}
          </div>
        {/if}

        {#if addable.length}
          <section class="add" aria-labelledby={`${uid}-add`}>
            <p class="label" id={`${uid}-add`}>Add a stage in pipeline order</p>
            <div class="kinds">
              {#each addable as kind (kind.kind)}<button type="button" class="btn quiet" disabled={busy} onclick={() => void add(kind.kind, kind.label)}>Add {kind.label}</button>{/each}
            </div>
          </section>
        {/if}
        {#if notice}<p class="note" class:bad role={bad ? 'alert' : 'status'}>{notice}</p>{/if}
      {/if}
    </div>
  </section>
{/snippet}

{#if inline}
  <div class="inline-panel" bind:this={inlineEl}>{@render body()}</div>
{:else}
  <dialog bind:this={dialog} class="stage-panel" use:shell={{ sheet: 'bottom' }} aria-labelledby={`${uid}-title`} oncancel={(event) => { event.preventDefault(); close() }}>{@render body()}</dialog>
{/if}

<style>
  .stage-panel { width: min(560px, calc(100vw - 32px)); max-height: min(86dvh, 760px); padding: 0; border: 1px solid var(--line); border-radius: 14px; background: var(--card); color: var(--ink); box-shadow: var(--shadow); }
  .stage-panel::backdrop { background: var(--scrim); }
  .inline-panel { border: 1px solid var(--line); border-radius: 12px; background: var(--card); scroll-margin-block-start: 8px; }
  .inline-panel .panel { max-height: none; }
  .panel { display: grid; grid-template-rows: auto minmax(0, 1fr); max-height: inherit; }
  .head { display: flex; align-items: flex-start; justify-content: space-between; gap: 8px; padding: 16px 18px 10px; border-bottom: 1px solid var(--line); }
  .eyebrow { margin: 0 0 2px; color: var(--muted); font-size: 14px; font-weight: 600; font-variant-caps: all-small-caps; letter-spacing: 0.06em; }
  h2 { margin: 0; font: 600 1.3rem/1.2 var(--serif); text-transform: capitalize; }
  .body { display: grid; gap: 14px; padding: 14px 18px 20px; overflow-y: auto; overscroll-behavior: contain; }
  .facts { display: grid; gap: 8px; margin: 0; }
  .facts div { display: grid; grid-template-columns: minmax(88px, 0.4fr) minmax(0, 1fr); gap: 10px; align-items: baseline; }
  dt { color: var(--muted); font-size: 14px; font-weight: 600; }
  dd { margin: 0; overflow-wrap: anywhere; line-height: 1.45; }
  .low { color: var(--warn); }
  .fields { display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .field { display: grid; gap: 6px; min-width: 0; }
  .label { color: var(--ink); font-size: 14px; font-weight: 600; }
  select:not([aria-label='Model']) { width: 100%; min-height: 44px; box-sizing: border-box; padding: 8px 12px; border: 1px solid var(--line-strong); border-radius: 8px; background: var(--bg); color: var(--ink); font: inherit; font-size: 15px; }
  select:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; border-color: var(--focus); }
  .note { margin: 0; color: var(--muted); font-size: 14px; line-height: 1.5; }
  .note.bad { color: var(--bad); }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .btn { min-height: 44px; padding: 0 14px; }
  .inline { border: 0; padding: 0; background: none; color: var(--accent-text); font: inherit; font-weight: 600; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .danger { color: var(--bad); }
  .mode { display: grid; gap: 8px; }
  .modes { display: flex; flex-wrap: wrap; gap: 8px; }
  .modes button { border: 1px solid var(--line-strong); background: var(--card); color: var(--ink); }
  .modes [aria-pressed='true'], .modes [aria-pressed='true']:hover:not(:disabled) { border-color: var(--accent); background: var(--accent); color: var(--accent-ink); font-weight: 600; }
  .confirm { display: grid; gap: 8px; padding: 10px 12px; border: 1px solid var(--warn); border-radius: 8px; }
  .add { display: grid; gap: 8px; padding-top: 12px; border-top: 1px solid var(--line); }
  .kinds { display: flex; flex-wrap: wrap; gap: 8px; }
  @media (min-width: 560px) {
    .fields { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
    .fields .field:nth-child(2), .fields .wide { grid-column: 1 / -1; }
  }
  @media (pointer: coarse) {
    .btn, .inline, select:not([aria-label='Model']) { min-height: 44px; }
  }
</style>

<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import { getGafferOutcome, listModelFavourites, recoverGafferPipeline, type GafferOutcome, type GafferOutcomeSession } from '../api'
  import { CATALOGUE } from '../catalogue'
  import GafferModelSelect from '../GafferModelSelect.svelte'
  import { stageInSentence } from '../gafferOutcome'
  import { modelEfforts, type ModelFavourite } from '../models'
  import { validateModel } from '../agentLaunch'
  import { listOf, type ModelsRead } from './launchReadiness'
  import { chatToolName, machineModels, structuredAgent, terminalFleet, type TerminalMachine } from '../terminal/api'
  import { reportedEfforts } from '../terminal/launchOptions'
  import { machineOf } from './factoryList'
  import WorkspaceDialog from '../terminal/WorkspaceDialog.svelte'

  let { record, piece, oncancel, onstarted }: {
    record: GafferOutcome
    piece: GafferOutcomeSession
    oncancel: () => void
    onstarted: () => void | Promise<void>
  } = $props()

  // A pipeline in a microVM is judged on what that microVM can run, as the controller judges it.
  const where = $derived(machineOf(record, piece))
  const stage = $derived(piece.stages?.[piece.stage ?? 0])
  const stoppedTool = $derived(stage?.tool ?? record.tool)
  const stoppedModel = $derived(stage?.appliedModel || stage?.model || '')
  let tool = $state(untrack(() => stoppedTool)), model = $state(''), effort = $state('')
  let machine = $state<TerminalMachine | undefined>(), favourites = $state<ModelFavourite[]>([])
  let offered = $state<Record<string, ModelsRead>>({})
  let busy = $state(false), error = $state('')
  const life = new AbortController()
  const tools = $derived(CATALOGUE.filter(agent =>
    agent.id === stoppedTool || structuredAgent(machine?.capabilities, agent.id) && (!record.yolo || agent.yolo) && (record.trust || agent.id !== 'antigravity')))
  // A chat's levels as this machine reports them, for the chosen model; one it does not report is never offered.
  const efforts = $derived(modelEfforts(reportedEfforts(tool, machine?.capabilities), listOf(offered[tool]), model.trim()))
  $effect(() => { if (!efforts.includes(effort)) effort = '' })
  const ready = $derived(!!model.trim() && !validateModel(model) && !(tool === stoppedTool && model.trim() === stoppedModel))

  onMount(() => {
    void terminalFleet(life.signal).then(found => { machine = [...found.machines, ...found.vms].find(host => host.agentId === where) }).catch(() => {})
    void listModelFavourites(life.signal).then(found => { favourites = found.favourites }).catch(() => {})
    return () => life.abort()
  })
  $effect(() => {
    const agent = tool
    if (agent in offered) return
    offered[agent] = 'reading'
    void machineModels(where, agent, life.signal).then(found => { offered[agent] = found }).catch(() => { offered[agent] = null })
  })

  async function recover(event: SubmitEvent) {
    event.preventDefault()
    if (busy || !ready || !piece.sessionId) return
    busy = true
    error = ''
    try {
      const current = await getGafferOutcome(record.id, life.signal)
      await recoverGafferPipeline(current, piece.key, piece.sessionId, { worker: { tool, model: model.trim(), ...(effort ? { effort } : {}) } }, life.signal)
      await onstarted()
    } catch (err) {
      error = err instanceof Error ? err.message : 'Gaffer could not start the replacement worker.'
    } finally {
      busy = false
    }
  }
</script>

<WorkspaceDialog title="Continue with another model" onclose={() => { if (!busy) oncancel() }}>
  <form onsubmit={recover}>
    <p>Gaffer will resume the {stageInSentence(stage ?? { kind: '' })} stage in the same folder and branch.</p>
    {#if tools.length > 1}
      <label>Agent<select bind:value={tool} disabled={busy} onchange={() => { model = ''; effort = ''; error = '' }}>
        {#each tools as agent (agent.id)}<option value={agent.id}>{chatToolName(agent.id)}</option>{/each}
      </select></label>
    {/if}
    <label>Model<GafferModelSelect label="Replacement model" {tool} bind:value={model} machine={offered[tool] ?? null}
      {favourites} host={machine?.host ?? ''} disabled={busy} onchange={() => error = ''}/></label>
    <label>Effort<select bind:value={effort} disabled={busy || efforts.length < 2}>
      {#each efforts as level (level)}<option value={level}>{level ? level[0].toUpperCase() + level.slice(1) : efforts.length < 2 ? `Not offered by this ${model.trim() && reportedEfforts(tool, machine?.capabilities).length > 1 ? 'model' : 'agent'}` : 'Agent’s default effort'}</option>{/each}
    </select></label>
    {#if tool === stoppedTool && model && !ready}<p role="status">Choose a different model.</p>{/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <div class="actions">
      <button class="btn primary" type="submit" disabled={busy || !ready}>{busy ? 'Starting…' : 'Continue stage'}</button>
      <button class="btn quiet" type="button" disabled={busy} onclick={oncancel}>Cancel</button>
    </div>
  </form>
</WorkspaceDialog>

<style>
  form, label { display: grid; gap: 10px; min-width: 0 }
  label { gap: 6px; font-weight: 600 }
  p { margin: 0 }
  .actions { display: flex; flex-wrap: wrap; gap: 8px }
  select { min-height: 44px; width: 100%; font: inherit; font-weight: 400; color: var(--ink); background: var(--bg); border: 1px solid var(--line); border-radius: 8px; padding: 8px 12px }
  .error { color: var(--bad) }
</style>

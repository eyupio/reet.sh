<script lang="ts">
  import { onDestroy } from 'svelte'
  import type { PlanStageWorker } from '../gafferOutcome'
  import type { ModelFavourite } from '../models'
  import { validateModel } from '../agentLaunch'
  import { effortLabel, effortWord } from '../catalogue'
  import GafferModelSelect from '../GafferModelSelect.svelte'
  import { chatToolName } from '../terminal/api'
  import type { ModelsRead, StageReadiness } from './launchReadiness'

  let { rows, tools, efforts, modelsFor, favourites, host, check, onapply, busy, candidate = $bindable('') }: {
    rows: { id: string; name: string; tier: string; ready: StageReadiness }[]
    tools: readonly string[]
    efforts: (tool: string, model?: string) => string[]
    modelsFor: (tool: string) => ModelsRead
    favourites: ModelFavourite[]
    host: string
    check: (worker: PlanStageWorker) => StageReadiness
    onapply: (ids: string[], worker: PlanStageWorker) => void
    busy: boolean
    candidate?: string
  } = $props()

  let open = $state(false)
  let ids = $state<string[]>([])
  let model = $state(''), effort = $state('')
  const selected = $derived(rows.filter(row => ids.includes(row.id)))
  const levels = $derived(candidate ? efforts(candidate, model).filter(Boolean) : [])
  $effect(() => { if (effort && !levels.includes(effort)) effort = '' })
  const worker = $derived({ tool: candidate, model: model.trim(), effort })
  const result = $derived(candidate ? check(worker) : null)
  const valid = $derived(tools.includes(candidate) && !validateModel(model)
    && (!effort || levels.includes(effort)) && result?.level !== 'blocked' && !result?.pending)

  const affected = $derived(rows.filter(({ ready }) => ready.level === 'blocked' && ready.agent.state !== 'ready'
    || ready.model.state === 'missing' || (ready.effort.state === 'unavailable' && !ready.effort.later)))
  const alternative = $derived(affected.length ? tools.find(tool => {
    const ready = check({ tool, model: '' })
    return ready.level === 'ready' && !ready.pending && ready.signIn.state === 'ready'
  }) : undefined)

  onDestroy(() => { candidate = '' })
  function close() {
    open = false
    candidate = model = effort = ''
    ids = []
  }
</script>

{#if !open}
  <button type="button" class="btn" disabled={busy} onclick={() => { ids = [rows[0].id]; open = true }}>Edit multiple stages</button>
{:else}
  <fieldset disabled={busy}>
    <legend>Change assignments</legend>
    <div class="bar">
      <strong>{selected.length} of {rows.length} selected</strong>
      {#each [...new Set(rows.map(row => row.tier).filter(Boolean))] as tier}
        <button type="button" class="btn" onclick={() => ids = rows.filter(row => row.tier === tier).map(row => row.id)}>Select {tier}</button>
      {/each}
      <button type="button" class="btn" onclick={() => ids = []}>Clear</button>
    </div>
    {#if affected.length}
      <div class="bar">
        <button type="button" class="btn" onclick={() => ids = affected.map(row => row.id)}>Select incompatible stages ({affected.length})</button>
        {#if alternative}
          <button type="button" class="btn" onclick={() => {
            ids = affected.map(row => row.id)
            candidate = alternative ?? ''
            model = effort = ''
          }}>Preview {chatToolName(alternative)} defaults for these stages</button>
        {/if}
      </div>
    {/if}
    <div class="choices">
      <label>Agent<select aria-label="Agent" value={candidate} onchange={e => { candidate = e.currentTarget.value; model = effort = '' }}>
        <option value="">Choose agent</option>
        {#each tools as tool}<option value={tool}>{chatToolName(tool)}</option>{/each}
      </select></label>
      <div class="field">Model<GafferModelSelect label="Model" tool={candidate} bind:value={model} machine={modelsFor(candidate)} {favourites} {host} disabled={!candidate}/></div>
      <label>Effort<select aria-label="Effort" bind:value={effort} disabled={!levels.length}>
        <option value="">{candidate && !levels.length ? 'Not offered' : 'Agent’s default effort'}</option>
        {#each levels as level}<option value={level}>{effortLabel(level)}</option>{/each}
      </select></label>
    </div>
    {#if result}
      <p class="proposal" role="status">New assignment<strong>{result.line}</strong>
        {#if candidate === 'cline'} · Cline’s default billing source{/if}
        {#if result.pending} · Checking…{:else if result.issue} · {result.issue}{/if}
      </p>
    {/if}
    {#each rows as row (row.id)}
      <label class="target" class:selected={ids.includes(row.id)}>
        <input type="checkbox" value={row.id} bind:group={ids}/>
        <span><strong>{row.name}</strong>{#if row.tier}<small>{row.tier}</small>{/if}<br/>{row.ready.line}
          {#if row.ready.issue}<span class="loss">{row.ready.level === 'blocked' ? 'Cannot start' : 'Check'} · {row.ready.issue}</span>{/if}
          {#if ids.includes(row.id) && row.ready.backups.length}
            <span class="loss">Removes backups · {row.ready.backups.map(b => [b.agent,b.model,effortWord(b.effort)].filter(Boolean).join(' / ')).join(', then ')}</span>
          {/if}
        </span>
      </label>
    {/each}
    <p>Custom assignments apply to this draft only. Skills and saved crew stay unchanged.</p>
    <div class="bar">
      <button type="button" class="btn primary" disabled={!valid || !selected.length}
        onclick={() => { onapply(selected.map(row => row.id), worker); close() }}>Apply to {selected.length} {selected.length === 1 ? 'stage' : 'stages'}</button>
      <button type="button" class="btn" onclick={close}>Cancel changes</button>
    </div>
  </fieldset>
{/if}

<style>
  fieldset{min-width:0;width:100%;box-sizing:border-box;border:1px solid var(--line);border-radius:14px;padding:14px;margin:0;overflow-wrap:anywhere}
  legend{font:600 1.2rem var(--serif);padding:0 6px}
  .bar,.choices{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
  .bar strong{margin-right:auto}
  @media(max-width:520px){.bar strong{flex-basis:100%}.bar button{flex:auto;padding-inline:9px}}
  .choices{margin:14px 0;align-items:flex-start}
  .choices label,.field{display:grid;gap:5px;flex:1 1 135px;min-width:0;font-weight:600}
  select{min-width:0;width:100%;text-overflow:ellipsis}
  .target{display:flex;gap:12px;border-top:1px solid var(--line);padding:10px;align-items:center;cursor:pointer}
  small{display:inline-block;margin-left:8px;color:var(--muted);font-size:.875rem;letter-spacing:.03em}
  .selected{background:var(--accent-wash);box-shadow:inset 3px 0 var(--accent)}
  input{width:18px;height:18px;flex:none}
  .proposal{color:var(--muted)}
  .proposal strong{display:block;color:var(--ink)}
  .loss{display:block;color:var(--warn)}
  p,.target{font-size:.9rem;line-height:1.5}
  @media(pointer:coarse){button,select{min-height:44px}}
</style>

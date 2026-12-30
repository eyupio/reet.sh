<script lang="ts">
  // Per-stage customisation in the outcome plan step: lets the person override this stage's agent, model, effort and
  // Cline billing source (instead of following its crew tier or pathway), and add, remove or reset the skills it carries.
  import type { PathwaySkill } from '../api'
  import type { PlanStageWorker } from '../gafferOutcome'
  import type { ModelFavourite } from '../models'
  import type { ModelsRead } from './launchReadiness'
  import { effortLabel } from '../catalogue'
  import { chatToolName } from '../terminal/api'
  import GafferModelSelect from '../GafferModelSelect.svelte'
  import ClineSourceSelect from '../ClineSourceSelect.svelte'
  import { MAX_STAGE_GUIDANCE_BYTES, MAX_STAGE_SKILLS } from './pathways'

  let {
    stageName,
    where,
    defaultModeLabel,
    defaultSummary,
    defaultWorker,
    resetSkillsLabel = 'Reset to automatic',
    worker,
    explicitSkills,
    resolvedSkills,
    skillsReading = false,
    skillsUnknown = false,
    shelf,
    shelfFailed = false,
    onretryshelf,
    tools,
    efforts,
    modelsFor,
    favourites,
    host,
    clineSourceSupported,
    savedSource,
    sourceOffered,
    onsavedsource,
    busy = false,
    onworker,
    onskills,
  }: {
    stageName: string
    where: string
    defaultModeLabel: string
    defaultSummary: string
    defaultWorker: PlanStageWorker
    resetSkillsLabel?: string
    worker: PlanStageWorker | undefined
    explicitSkills: string[] | undefined
    resolvedSkills: { id: string; name: string }[]
    skillsReading?: boolean
    skillsUnknown?: boolean
    shelf: PathwaySkill[] | null
    shelfFailed?: boolean
    onretryshelf?: () => void
    tools: readonly string[]
    efforts: (tool: string, model?: string) => string[]
    modelsFor: (tool: string) => ModelsRead
    favourites: ModelFavourite[]
    host: string
    clineSourceSupported: boolean
    savedSource: string
    sourceOffered: string[]
    onsavedsource?: (next: string) => void
    busy?: boolean
    onworker: (next: PlanStageWorker | null) => void
    onskills: (next: string[] | null) => void
  } = $props()

  const uid = $props.id()

  // Effective skills on this stage: the person's explicit list when set, else what the server/pathway resolved.
  const effectiveSkills = $derived.by(() => {
    if (explicitSkills !== undefined) {
      return explicitSkills.map(id => ({
        id,
        name: shelf?.find(s => s.id === id)?.name ?? resolvedSkills.find(s => s.id === id)?.name ?? id,
      }))
    }
    return resolvedSkills
  })
  const effectiveIds = $derived(effectiveSkills.map(s => s.id))
  const guidanceBytes = $derived(effectiveIds.reduce((sum, id) => sum + (shelf?.find(s => s.id === id)?.bytes ?? 0), 0))
  const availableToAdd = $derived((shelf ?? []).filter(s => !effectiveIds.includes(s.id)))

  const effortLevels = $derived.by(() => {
    if (!worker) return ['']
    const list = efforts(worker.tool, worker.model)
    return worker.effort && !list.includes(worker.effort) ? [...list, worker.effort] : list
  })

  function switchToCustom() {
    if (worker) return
    onworker({
      tool: defaultWorker.tool || tools[0] || '',
      model: defaultWorker.model ?? '',
      effort: defaultWorker.effort ?? '',
      ...(defaultWorker.source ? { source: defaultWorker.source } : {}),
    })
  }

  function updateWorker(patch: Partial<PlanStageWorker>) {
    if (!worker) return
    onworker({ ...worker, ...patch })
  }

  // A level the new model does not take goes back to its default; what is shown is what will be sent.
  function pickModel(model: string) {
    updateWorker({ model, ...(worker?.effort && !efforts(worker.tool, model).includes(worker.effort) ? { effort: '' } : {}) })
  }

  function pickAgent(nextTool: string) {
    if (!worker) return
    onworker({
      tool: nextTool,
      model: '',
      effort: '',
      ...(nextTool === 'cline' && savedSource ? { source: savedSource } : {}),
    })
  }

  function addSkill(id: string) {
    if (!id || effectiveIds.includes(id) || effectiveIds.length >= MAX_STAGE_SKILLS) return
    onskills([...effectiveIds, id])
  }

  function removeSkill(id: string) {
    onskills(effectiveIds.filter(one => one !== id))
  }

  const words = (n: number) => n.toLocaleString('en-GB')
</script>

<div class="stage-editor" role="group" aria-label={`Customise ${stageName} in ${where}`}>
  <fieldset class="ed-section">
    <legend class="ed-label">Agent, model and effort</legend>
    <div class="ed-pills" role="radiogroup" aria-label={`Who runs ${stageName} in ${where}`}>
      <label class:on={!worker}>
        <input type="radio" name={`${uid}-mode`} checked={!worker} disabled={busy} onchange={() => onworker(null)} />
        {defaultModeLabel}
      </label>
      <label class:on={!!worker}>
        <input type="radio" name={`${uid}-mode`} checked={!!worker} disabled={busy} onchange={switchToCustom} />
        Custom agent
      </label>
    </div>

    {#if worker}
      <div class="ed-worker">
        <label class="ed-field">
          <span class="ed-field-label">Agent</span>
          <select aria-label={`${stageName} agent in ${where}`} value={worker.tool} disabled={busy || !tools.length} onchange={e => pickAgent(e.currentTarget.value)}>
            {#if worker.tool && !tools.includes(worker.tool)}<option value={worker.tool} disabled>{chatToolName(worker.tool)}{tools.length ? ' (missing)' : ''}</option>{/if}
            {#each tools as id (id)}<option value={id}>{chatToolName(id)}</option>{/each}
          </select>
        </label>
        <div class="ed-field">
          <span class="ed-field-label">Model</span>
          <GafferModelSelect label={`${stageName} model in ${where}`} tool={worker.tool} value={worker.model} machine={modelsFor(worker.tool)} source={clineSourceSupported ? worker.source ?? '' : ''} {favourites} {host} disabled={busy || !worker.tool} onchange={pickModel} />
        </div>
        <label class="ed-field">
          <span class="ed-field-label">Effort</span>
          <select aria-label={`${stageName} effort in ${where}`} value={worker.effort ?? ''} disabled={busy || effortLevels.length < 2} onchange={e => updateWorker({ effort: e.currentTarget.value })}>
            {#each effortLevels as level (level)}
              <option value={level}>{level ? `${effortLabel(level)} effort${efforts(worker.tool, worker.model).includes(level) ? '' : ' (not offered)'}` : effortLevels.length < 2 ? 'No effort setting' : 'Default effort'}</option>
            {/each}
          </select>
        </label>
        {#if worker.tool === 'cline' && clineSourceSupported}
          <div class="ed-field wide">
            <ClineSourceSelect label={`${stageName} source in ${where}`} value={worker.source ?? ''} saved={worker.source || savedSource} offered={sourceOffered} disabled={busy} onchange={next => updateWorker({ source: next })} onsaved={onsavedsource} />
          </div>
        {/if}
      </div>
      <p class="ed-note">Overrides {defaultModeLabel.toLowerCase()} for this stage only. A custom stage agent has no tier backup.</p>
    {:else}
      <p class="ed-note">Following {defaultSummary}.</p>
    {/if}
  </fieldset>

  <div class="ed-section ed-skills">
    <div class="ed-skills-head">
      <span class="ed-label">Skills ({effectiveSkills.length} of {MAX_STAGE_SKILLS})</span>
      {#if explicitSkills !== undefined}
        <button class="ed-link" type="button" disabled={busy} onclick={() => onskills(null)}>{resetSkillsLabel}</button>
      {/if}
    </div>

    {#if skillsReading && explicitSkills === undefined}
      <p class="ed-note" role="status">Reading automatic skills for this stage…</p>
    {:else if skillsUnknown && explicitSkills === undefined}
      <p class="ed-note">Automatic skills could not be read. Choosing skills here replaces any pins, tags or verify skills on this stage.</p>
    {:else if effectiveSkills.length}
      <ul class="ed-chips" aria-label={`Skills for ${stageName} in ${where}`}>
        {#each effectiveSkills as sk (sk.id)}
          <li class="ed-chip">
            <span class="ed-chip-name">{sk.name}</span>
            <button type="button" disabled={busy} aria-label={`Remove skill ${sk.name} from ${stageName} in ${where}`} title="Remove" onclick={() => removeSkill(sk.id)}>✕</button>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="ed-note">No skills attached to this stage.</p>
    {/if}

    {#if shelf === null && shelfFailed}
      <p class="ed-note">Your skills could not be read. {#if onretryshelf}<button class="ed-link" type="button" onclick={onretryshelf}>Retry</button>{/if}</p>
    {:else if shelf === null}
      <p class="ed-note" role="status">Reading your available skills…</p>
    {:else if effectiveSkills.length < MAX_STAGE_SKILLS}
      {#if availableToAdd.length}
        <select class="ed-skill-pick" aria-label={`Add a skill to ${stageName} in ${where}`} value="" disabled={busy} onchange={e => { const val = e.currentTarget.value; e.currentTarget.value = ''; if (val) addSkill(val) }}>
          <option value="">Add a skill…</option>
          {#each availableToAdd as s (s.id)}
            {@const over = guidanceBytes + s.bytes > MAX_STAGE_GUIDANCE_BYTES}
            <option value={s.id} disabled={over}>{s.name}{over ? ` (over ${words(MAX_STAGE_GUIDANCE_BYTES)} bytes)` : ''}</option>
          {/each}
        </select>
      {:else if !shelf.length}
        <p class="ed-note">No skills are available on this account yet.</p>
      {/if}
    {/if}

    {#if guidanceBytes > 0}
      <p class="ed-note">{words(guidanceBytes)} of {words(MAX_STAGE_GUIDANCE_BYTES)} bytes of guidance.</p>
    {/if}
  </div>
</div>

<style>
  .stage-editor {
    grid-column: 1 / -1;
    display: grid;
    gap: 12px;
    margin-top: 6px;
    padding: 12px;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--bg);
    min-width: 0;
  }
  .ed-section { display: grid; gap: 8px; margin: 0; padding: 0; border: 0; min-width: 0; }
  .ed-section + .ed-section { padding-top: 10px; border-top: 1px solid var(--line-soft); }
  .ed-label { font-size: 14px; font-weight: 600; color: var(--ink); padding: 0; }
  .ed-pills {
    display: inline-flex;
    justify-self: start;
    padding: 2px;
    gap: 2px;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--bg-sunk);
  }
  .ed-pills label {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 36px;
    padding: 0 12px;
    border-radius: 6px;
    color: var(--muted);
    font-size: 14px;
    font-weight: 600;
    cursor: pointer;
  }
  .ed-pills label.on { background: var(--card); color: var(--ink); box-shadow: 0 0 0 1px var(--line-strong); }
  .ed-pills input { width: auto; min-height: 0; margin: 0; padding: 0; accent-color: var(--accent); }
  .ed-worker { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.3fr) minmax(0, 1fr); gap: 8px 10px; align-items: start; }
  .ed-field { display: grid; gap: 4px; min-width: 0; }
  .ed-field.wide { grid-column: 1 / -1; }
  .ed-field-label { font-size: 14px; font-weight: 600; color: var(--muted); }
  .ed-worker select, .ed-skill-pick {
    width: 100%;
    min-width: 0;
    min-height: 40px;
    box-sizing: border-box;
    padding: 8px 10px;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: var(--card);
    color: var(--ink);
    font: inherit;
    font-size: 14px;
  }
  .ed-worker :global(.model select), .ed-worker :global(.model input) { min-height: 40px; padding: 8px 10px; font-size: 14px; background: var(--card); }
  .ed-skills-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; }
  .ed-link { border: 0; background: none; padding: 0 2px; color: var(--accent-text); font: inherit; font-size: 14px; font-weight: 600; cursor: pointer; min-height: 36px; }
  .ed-link:hover { text-decoration: underline; }
  .ed-chips { display: flex; flex-wrap: wrap; gap: 6px; margin: 0; padding: 0; list-style: none; }
  .ed-chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    max-width: 100%;
    padding: 2px 2px 2px 10px;
    border: 1px solid var(--line-strong);
    border-radius: 999px;
    background: var(--card);
    font-size: 14px;
    line-height: 20px;
    color: var(--ink);
  }
  .ed-chip-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ed-chip button {
    display: inline-grid;
    place-items: center;
    flex: none;
    width: 28px;
    height: 28px;
    border: 0;
    border-radius: 50%;
    background: transparent;
    color: var(--muted);
    font: inherit;
    cursor: pointer;
  }
  .ed-chip button:hover { background: var(--bg-sunk); color: var(--bad); }
  .ed-note { margin: 0; font-size: 14px; color: var(--muted); line-height: 1.45; overflow-wrap: anywhere; }
  @media (max-width: 559px) {
    .ed-worker { grid-template-columns: 1fr; }
  }
  @media (pointer: coarse) {
    .ed-pills label, .ed-worker select, .ed-skill-pick, .ed-link { min-height: 44px; }
    .ed-worker :global(.model select), .ed-worker :global(.model input) { min-height: 44px; }
    .ed-chip button { width: 44px; height: 44px; margin: -6px -6px -6px -4px; }
  }
</style>

<script lang="ts">
  // Approving pipelines Gaffer proposed. Each one can be given its own agent, model and effort; left alone it uses the
  // outcome's. Nothing is added or started until the person approves, and an added pipeline never merges by itself.
  import { onMount } from 'svelte'
  import { getGafferCrew, listGafferPathways, listModelFavourites, type GafferCrew, type GafferOutcome, type Pathway } from '../api'
  import { chatToolName, machineModels, structuredAgent, terminalMachines, type TerminalMachine } from '../terminal/api'
  import { CHAT_AGENTS, effortLabel, effortWord } from '../catalogue'
  import WorkspaceDialog from '../terminal/WorkspaceDialog.svelte'
  import GafferModelSelect from '../GafferModelSelect.svelte'
  import { CREW_TIERS, DEFAULT_STAGES, STAGES, cleanCriteria, criteriaBlocker, defaultTier, partsBlocker, stagePlan, tierLabel, stageParts, stageTakesParts, orderStages, withVerify, withNewPart, withPart, withoutParts, withReportedEfforts, type Crew, type CrewSpare, type StagePart } from '../gafferOutcome'
  import StageParts from './StageParts.svelte'
  import CriteriaEditor from './CriteriaEditor.svelte'
  import PathwayChoice, { stageLine } from './pathways/PathwayChoice.svelte'
  import { stageTitle, withPathwayVerify } from './pathways'
  import { inWords, listOf, missingCrewLine, vmAgentLine, type ModelsRead } from './launchReadiness'
  import { modelEfforts, type ModelFavourite } from '../models'
  import { START_EFFORTS, reportedEfforts } from '../terminal/launchOptions'

  type Proposal = { title: string; prompt: string; why?: string; stages?: string[] }
  export type AddedPipeline = { title: string; prompt: string; criteria?: string[]; stages?: ReturnType<typeof stagePlan> }
  let { record, proposals, yoloWhy = '', busy = false, error = '', oncancel, onconfirm }: {
    record: GafferOutcome; proposals: Proposal[]; /** Why nothing can be added while the outcome is on YOLO; empty when it can. */ yoloWhy?: string; busy?: boolean; /** Why the last approval was refused. */ error?: string; oncancel: () => void; /** `pathway` is the pathway every added pipeline follows, or '' for the stages shown. */ onconfirm: (pipelines: AddedPipeline[], pathway: string) => void
  } = $props()
  const life = new AbortController()
  // The pathway the added pipelines follow, or '' for the stages and crew chosen here. It starts on the one the outcome's
  // first pipeline used, while that one can still start.
  let pathways = $state<Pathway[]>([]), pathwayId = $state('')
  const pathway = $derived(pathways.find(p => p.id === pathwayId) ?? null)
  let savedCrew = $state<GafferCrew | null>(null), crewLoading = $state(true)
  let machine = $state<TerminalMachine | null>(null), favourites = $state<ModelFavourite[]>([]), offered = $state<Record<string, ModelsRead>>({}), capabilitiesRead = $state(false)
  // What each added pipeline runs on: one agent for every stage (`main`), or a crew with its own agent, model and
  // effort for the thinking, building and shipping stages. It starts as the outcome's own agent and model.
  type Who = { tool: string; model: string; effort: string }
  let main = $state<Record<string, Who>>({}), crews = $state<Record<string, Crew>>({})
  const known = $derived(!!machine?.capabilities)
  const sourceOf = (source: string | undefined) => machine?.capabilities?.acpProvider ? source ?? '' : ''
  const tools = $derived.by(() => {
    const found = machine ? CHAT_AGENTS.filter(id => structuredAgent(machine!.capabilities, id)) : []
    // When the machine's report is known, only the agents it offers are listed: silence about the outcome's own agent
    // leaves it out rather than bringing it back. When the report is not known, every saved crew agent is offered too.
    const kept = known ? (found.includes(record.tool) ? [record.tool] : []) : [record.tool]
    const saved = known ? [] : CREW_TIERS.flatMap(({ tier }) => {
      const member = savedCrew?.[tier]
      return [member, member?.backup, ...(member?.moreBackups ?? [])].flatMap(choice => choice?.tool ? [choice.tool] : [])
    })
    return [...new Set([...kept, ...found, ...saved])]
  })
  const stageLabel = (kind: string) => STAGES.find(item => item.kind === kind)?.label ?? kind
  // The stages a pipeline is added with, the Verify stage its criteria add included, as the server gives them.
  const kinds = (item: Proposal, at: number) => {
    const chosen = item.stages?.length ? item.stages : DEFAULT_STAGES, sent = withVerify(chosen, cleanCriteria(criteria[at]).length > 0)
    return sent.length > chosen.length ? orderStages(sent) : chosen
  }
  // An added pipeline starts as the outcome runs: its agent and model, and the effort its own stages on that agent were given.
  const inherited = () => record.sessions.flatMap(piece => piece.stages ?? []).find(stage => stage.tool === record.tool && stage.effort)?.effort ?? ''
  // The outcome's own agent and model, unless this machine does not offer it: then the first it does offer, on its default
  // model and effort.
  const own = (): Who => tools.length && !tools.includes(record.tool)
    ? { tool: tools[0], model: '', effort: '' }
    : { tool: record.tool, model: record.model ?? '', effort: inherited() }
  const choice = (title: string) => main[title] ?? own()
  const savedRole = (title: string, tier: keyof Crew): Crew[keyof Crew] => {
    const member = savedCrew?.[tier], fallback = choice(title)
    return member?.tool && tools.includes(member.tool)
      ? { tool: member.tool, model: member.model ?? '', effort: member.effort, source: member.provider }
      : { ...fallback, source: fallback.tool === record.tool ? record.provider : undefined }
  }
  const crewOf = (title: string): Crew => crews[title] ?? { heavy: savedRole(title, 'heavy'), standard: savedRole(title, 'standard'), light: savedRole(title, 'light') }
  // Each tier's backup comes from the person's saved crew, for the agents this machine can run: an added pipeline is
  // balanced across plans like the outcome's own. It is changed where the crew is, in Gaffer settings.
  let spares = $state<Partial<Record<keyof Crew, CrewSpare[]>>>({})
  // What backs a pipeline's tier up here: the saved crew's backups ('crew', where there are any), none (''), or an
  // agent of the person's own choosing for this pipeline, with its model and effort.
  let picked = $state<Record<string, { tool: string; model: string; effort: string }>>({})
  const crewSpares = (tier: keyof Crew) => (spares[tier] ?? []).filter(one => tools.includes(one.tool))
  const spareKey = (title: string, tier: keyof Crew) => `${title}\n${tier}`
  const spareChoice = (title: string, tier: keyof Crew) => picked[spareKey(title, tier)]?.tool ?? (crewSpares(tier).length ? 'crew' : '')
  const spare = (title: string, tier: keyof Crew): CrewSpare[] => { const own = picked[spareKey(title, tier)]; return !own ? crewSpares(tier) : own.tool && own.tool !== 'crew' ? [own] : own.tool === 'crew' ? crewSpares(tier) : [] }
  const pickSpare = (title: string, tier: keyof Crew, next: Partial<{ tool: string; model: string; effort: string }>) => { const key = spareKey(title, tier); picked[key] = { ...(picked[key] ?? { tool: spareChoice(title, tier), model: '', effort: '' }), ...next } }
  const withSpares = (title: string, tier: keyof Crew, member: Crew[keyof Crew]) => { const list = spare(title, tier); return { ...member, backup: list[0], more: list.slice(1) } }
  const crewSent = (title: string): Crew => { const crew = crewOf(title); return { heavy: withSpares(title, 'heavy', crew.heavy), standard: withSpares(title, 'standard', crew.standard), light: withSpares(title, 'light', crew.light) } }
  // A stage of an added pipeline can be split into parts, as in a new outcome.
  let splits = $state<Record<string, Record<string, StagePart[]>>>({})
  const ratingsOf = (title: string) => ({ parts: splits[title] ?? {} })
  const spareWords = (one: CrewSpare) => `${chatToolName(one.tool)}${one.model.trim() ? ` · ${one.model.trim()}` : ''}${one.effort ? ` · ${effortWord(one.effort)} effort` : ''}`
  const whoWords = (title: string, tier: keyof Crew) => { const one = crewOf(title)[tier]; return `${chatToolName(one.tool)}${one.model.trim() ? ` · ${one.model.trim()}` : ''}${one.effort ? ` · ${effortWord(one.effort)} effort` : ''}` }
  // The acceptance criteria the person agrees for each added pipeline, as for a new outcome's.
  let criteria = $state<Record<number, string[]>>({})
  const blocked = $derived(yoloWhy || (pathway ? proposals.map((item, at) => criteriaBlocker(criteria[at], `“${item.title}”`)).find(Boolean) || '' : partsBlocker(proposals.map((item, at) => ({ title: item.title, stages: kinds(item, at), parts: splits[item.title] }))) || proposals.map((item, at) => criteriaBlocker(criteria[at], `“${item.title}”`)).find(Boolean) || ''))
  // With a pathway, each stage runs as the controller resolves it (outcomePieces): on its own agent, else on its tier's
  // saved crew member and that member's backups whether or not this machine has them, else (a tier not saved) on the
  // outcome's own agent. Nothing chosen in this dialog is sent.
  // The Verify stage a pipeline's criteria add is one of them; the runs are every pipeline's, each stage once.
  const pathwayOf = (at: number) => withPathwayVerify(pathway!, cleanCriteria(criteria[at]).length > 0)
  const pathwayRuns = $derived(!pathway ? [] : withPathwayVerify(pathway, proposals.some((_, at) => cleanCriteria(criteria[at]).length > 0)).stages.map(stage => {
    if (stage.agent) return { stage, tier: '', tool: stage.agent.tool, all: [stage.agent.tool] }
    const tier = stage.tier ?? defaultTier(stage.kind), member = savedCrew?.[tier as keyof Crew]
    if (!member?.tool) return { stage, tier: '', tool: record.tool, all: [record.tool] }
    return { stage, tier, tool: member.tool, all: [member.tool, ...[member.backup, ...(member.moreBackups ?? [])].flatMap(one => one?.tool ? [one.tool] : [])] }
  }))
  // The stages that can start on an agent, backups included, as outcomeRunsOn counts them.
  const runsOn = (id: string) => pathwayRuns.filter(run => run.all.includes(id)).map(run => stageTitle(run.stage))
  const crewRunsOn = (id: string) => [...new Set(pathwayRuns.filter(run => run.tier && run.all.includes(id)).map(run => tierLabel(run.tier)))]
  const firstOn = (id: string) => pathwayRuns.filter(run => run.tool === id)
  const usedTools = (title: string) => pathway ? pathwayRuns.flatMap(run => run.all) : CREW_TIERS.map(item => crewOf(title)[item.tier].tool)
  // What this machine offers is known once it has been read with its capabilities. Until then (or when the read failed,
  // or the outcome's machine is gone) the start levels are offered and every effort is sent as chosen: the controller
  // starts a stage on the agent's default effort by itself when its effort is not offered.
  const efforts = (id: string, model = '') => modelEfforts(known ? reportedEfforts(id, machine?.capabilities) : ['', ...START_EFFORTS], listOf(offered[id]), model.trim(), true)
  // The levels a select shows: a chosen level is kept in view while nothing is known about it.
  const shown = (id: string, model: string, chosen: string | undefined) => !known && chosen && !efforts(id, model).includes(chosen) ? [...efforts(id, model), chosen] : efforts(id, model)
  const effortChoice = (id: string, model: string, level: string) => effortLabel(level) || ( efforts(id, model).length < 2 ? 'No effort setting' : 'Default effort')
  // The plan each added pipeline would send, and every agent in it this machine reports it does not offer. Approving is
  // refused while one is missing: its stage could only fail at its start. In microVMs it is only said, as they have their own.
  const plans = $derived(proposals.map((item, at) => ({
    title: item.title, prompt: item.prompt,
    ...(cleanCriteria(criteria[at]).length ? { criteria: cleanCriteria(criteria[at]) } : {}),
    ...(pathway ? {} : { stages: withReportedEfforts(stagePlan(kinds(item, at), crewSent(item.title), true, ratingsOf(item.title)), known ? efforts : null) }),
  })))
  const notHere = $derived(known ? [...new Set(pathway ? pathwayRuns.map(run => run.tool) : plans.flatMap(({ stages }) => (stages ?? []).flatMap(stage => [stage.tool, stage.backup?.tool, ...(stage.moreBackups ?? []).map(one => one.tool)])))].filter((id): id is string => !!id && !tools.includes(id)) : [])
  const unoffered = $derived(record.eachInVm ? [] : notHere)
  const needsTrust = $derived(!record.trust && proposals.some(item => usedTools(item.title).some(id => id === 'opencode')))
  // Antigravity never starts in a folder that was not trusted, and trust is given when an outcome is approved.
  const refused = $derived(!record.trust && proposals.some(item => usedTools(item.title).includes('antigravity')))
  // Setting the pipeline's own agent, model or effort gives it to every role; a role then keeps what it is given.
  function setMain(title: string, next: Who) {
    main[title] = next
    const member = { ...next, source: next.tool === record.tool ? record.provider : undefined }
    crews[title] = { heavy: { ...member }, standard: { ...member }, light: { ...member } }
  }
  function setRole(title: string, role: keyof Crew, next: Partial<Who>) {
    const current = crewOf(title), member = current[role]
    crews[title] = { ...current, [role]: { ...member, ...next, source: next.tool && next.tool !== member.tool ? (next.tool === record.tool ? record.provider : undefined) : member.source } }
  }
  // A tier that is no longer where the dialog started it (the saved crew's, else the pipeline's own agent) can be put back.
  const savedHere = (tier: keyof Crew) => { const member = savedCrew?.[tier]; return !!member?.tool && tools.includes(member.tool) }
  // An effort this machine does not report is dropped for the person (below), so it does not count as a change of theirs.
  const kept = (who: { tool: string; model: string; effort?: string }) => who.effort && known && !efforts(who.tool, who.model).includes(who.effort) ? '' : who.effort ?? ''
  const moved = (title: string, tier: keyof Crew) => { const now = crewOf(title)[tier], start = savedRole(title, tier); return now.tool !== start.tool || now.model.trim() !== start.model.trim() || kept(now) !== kept(start) }
  const split = (title: string) => CREW_TIERS.some(item => { const who = crewOf(title)[item.tier], top = choice(title); return who.tool !== top.tool || who.model.trim() !== top.model.trim() || (who.effort ?? '') !== top.effort })

  // Once this machine's agents are known, a level one of them does not report goes back to the agent's default, so what
  // is shown is what will be sent: the controller would start the stage on that default and record why.
  $effect(() => {
    if (!capabilitiesRead || !known) return
    for (const item of proposals) {
      const top = main[item.title]
      if (top && !tools.includes(top.tool)) setMain(item.title, own())
      else if (top?.effort && !efforts(top.tool, top.model).includes(top.effort)) main[item.title] = { ...top, effort: '' }
      for (const part of CREW_TIERS) {
        const role = crews[item.title]?.[part.tier]
        if (role && !tools.includes(role.tool)) setRole(item.title, part.tier, own())
        else if (role?.effort && !efforts(role.tool, role.model).includes(role.effort)) setRole(item.title, part.tier, { effort: '' })
      }
    }
    for (const [key, one] of Object.entries(picked)) if (one.effort && !efforts(one.tool, one.model).includes(one.effort)) picked[key] = { ...one, effort: '' }
  })
  $effect(() => {
    // The pipeline's own agent and the backups chosen here have pickers too, whether or not a tier starts on them.
    for (const id of new Set([...proposals.flatMap(item => [choice(item.title).tool, ...usedTools(item.title)]), ...Object.values(picked).map(one => one.tool)])) {
      if (!id || id === 'crew' || id in offered) continue
      offered[id] = 'reading'
      void machineModels(record.agentId, id, life.signal).then(found => { offered[id] = found }).catch(() => { offered[id] = null /* suggestions and Other still work */ })
    }
  })
  onMount(() => {
    void getGafferCrew(life.signal).then(answer => { if (!answer.saved) return; savedCrew = answer.crew; for (const item of CREW_TIERS) { const member = answer.crew[item.tier]; const list = [member?.backup, ...(member?.moreBackups ?? [])].flatMap(one => one?.tool ? [{ tool: one.tool, model: one.model ?? '', effort: one.effort ?? '', source: one.provider ?? '' }] : []); if (list.length) spares[item.tier] = list } }).catch(() => {}).finally(() => { crewLoading = false })
    void terminalMachines(life.signal).then(found => { machine = found.find(item => item.agentId === record.agentId) ?? null }).catch(() => { /* the outcome's own agent is still offered */ }).finally(() => { capabilitiesRead = true })
    void listModelFavourites(life.signal).then(found => { favourites = found.favourites }).catch(() => { /* a helper only */ })
    void listGafferPathways(life.signal).then(found => {
      pathways = found
      const used = found.find(p => p.id === record.sessions[0]?.pathwayId)
      if (used?.enabled && !used.problems?.length) pathwayId = used.id
    }).catch(() => { /* no pathways to offer */ })
    return () => life.abort()
  })
  function approve() { onconfirm(plans, pathway?.id ?? '') }
</script>

<WorkspaceDialog title={proposals.length === 1 ? `Add “${proposals[0].title}”?` : `Add ${proposals.length} pipelines?`} onclose={oncancel}>
  <div class="add">
    <p>The controller starts each added pipeline as a chat in this outcome’s project, {record.yolo ? 'on YOLO like the rest of this outcome' : 'with ordinary approvals, never in YOLO'}, and Gaffer looks after it stage by stage. None of them merges by itself: each stops at <strong>Ready to merge</strong> and waits for you.</p>
    {#if (record.images ?? []).length}<p class="hint" role="status">{record.images!.length === 1 ? 'The image attached to this outcome travels' : `All ${record.images!.length} images attached to this outcome travel`} with each new pipeline.</p>{/if}
    <PathwayChoice bind:pathways bind:value={pathwayId}/>
    <ul class="rows" aria-label="Pipelines to add">
      {#each proposals as item, at (item.title)}{@const who = choice(item.title)}<li role="group" aria-label={item.title}>
        {#if pathway}
        <div class="what"><strong>{item.title}</strong>{@render stageLine(pathway.name, pathwayOf(at).stages)}</div>
        <p class="hint">Each pipeline follows this pathway. Its stages, models, skills and prompts come from it.{pathwayOf(at) !== pathway ? ' Your criteria add the Verify stage.' : ''}</p>
        {:else}
        <div class="what"><strong>{item.title}</strong><span>{kinds(item, at).map(stageLabel).join(' → ')}</span></div>
        <div class="who">
          <label>Agent<select aria-label={`Agent for ${item.title}`} value={who.tool} disabled={busy} onchange={event => setMain(item.title, { tool: event.currentTarget.value, model: event.currentTarget.value === record.tool ? record.model ?? '' : '', effort: '' })}>
            {#each tools as id (id)}<option value={id}>{chatToolName(id)}</option>{/each}
          </select></label>
          <label>Model<GafferModelSelect label={`Model for ${item.title}`} tool={who.tool} value={who.model} machine={offered[who.tool] ?? 'reading'} source={who.tool === record.tool ? sourceOf(record.provider) : ''} {favourites} host={machine?.host ?? ''} disabled={busy} onchange={next => setMain(item.title, { ...choice(item.title), model: next })}/></label>
          <label>Effort<select aria-label={`Effort for ${item.title}`} value={who.effort} disabled={busy || efforts(who.tool, who.model).length < 2} onchange={event => setMain(item.title, { ...choice(item.title), effort: event.currentTarget.value })}>
            {#each shown(who.tool, who.model, who.effort) as level (level)}<option value={level}>{effortChoice(who.tool, who.model, level)}</option>{/each}
          </select></label>
        </div>
        <details class="crew"><summary>{split(item.title) ? 'A crew does the stages' : 'One agent does every stage'} <span>Choose who does what</span></summary>
          <div class="crew-rows">
            {#each CREW_TIERS as part (part.tier)}{@const role = crewOf(item.title)[part.tier]}<div class="crew-row" role="group" aria-label={`${part.label} crew for ${item.title}`}>
              <div class="crew-role"><strong>{part.label}</strong><span>{part.does}</span>{#if moved(item.title, part.tier)}<button class="crew-reset" type="button" disabled={busy} aria-label={`Put the ${part.label} crew for ${item.title} back to ${savedHere(part.tier) ? 'your saved crew' : 'the pipeline’s agent'}`} onclick={() => crews[item.title] = { ...crewOf(item.title), [part.tier]: savedRole(item.title, part.tier) }}>{savedHere(part.tier) ? 'Back to your saved crew' : 'Back to the pipeline’s agent'}</button>{/if}</div>
              <select aria-label={`${part.label} agent for ${item.title}`} value={role.tool} disabled={busy} onchange={event => setRole(item.title, part.tier, { tool: event.currentTarget.value, model: '', effort: '' })}>{#each tools as id (id)}<option value={id}>{chatToolName(id)}</option>{/each}</select>
              <GafferModelSelect label={`${part.label} model for ${item.title}`} tool={role.tool} value={role.model} machine={offered[role.tool] ?? 'reading'} source={sourceOf(role.source)} {favourites} host={machine?.host ?? ''} disabled={busy} onchange={next => setRole(item.title, part.tier, { model: next })}/>
              <select aria-label={`${part.label} effort for ${item.title}`} value={role.effort ?? ''} disabled={busy || efforts(role.tool, role.model).length < 2} onchange={event => setRole(item.title, part.tier, { effort: event.currentTarget.value })}>{#each shown(role.tool, role.model, role.effort) as level (level)}<option value={level}>{effortChoice(role.tool, role.model, level)}</option>{/each}</select>
              {#if true}{@const chosen = spareChoice(item.title, part.tier)}{@const own = picked[spareKey(item.title, part.tier)]}
              <div class="crew-spare" role="group" aria-label={`${part.label} backup for ${item.title}`}>
                <span class="spare-name">Backup</span>
                <select aria-label={`${part.label} backup agent for ${item.title}`} value={chosen} disabled={busy} onchange={event => pickSpare(item.title, part.tier, { tool: event.currentTarget.value, model: '', effort: '' })}>
                  {#if crewSpares(part.tier).length}<option value="crew">From your crew: {crewSpares(part.tier).map(spareWords).join(', then ')}</option>{/if}
                  <option value="">No backup</option>
                  {#each tools as id (id)}<option value={id}>{chatToolName(id)}</option>{/each}
                </select>
                {#if own && chosen && chosen !== 'crew'}
                  <GafferModelSelect label={`${part.label} backup model for ${item.title}`} tool={chosen} value={own.model} machine={offered[chosen] ?? 'reading'} {favourites} host={machine?.host ?? ''} disabled={busy} onchange={next => pickSpare(item.title, part.tier, { model: next })}/>
                  <select aria-label={`${part.label} backup effort for ${item.title}`} value={own.effort} disabled={busy || efforts(chosen, own.model).length < 2} onchange={event => pickSpare(item.title, part.tier, { effort: event.currentTarget.value })}>{#each shown(chosen, own.model, own.effort) as level (level)}<option value={level}>{effortChoice(chosen, own.model, level)}</option>{/each}</select>
                {/if}
              </div>{/if}
            </div>{/each}
          </div>
          <p class="hint">{kinds(item, at).length} {kinds(item, at).length === 1 ? 'stage' : 'stages'}, each in an agent session of its own.{kinds(item, at).length > (item.stages?.length || DEFAULT_STAGES.length) ? ' Your criteria add the Verify stage.' : ''}</p>
          <div class="splits" role="group" aria-label={`Split stages of ${item.title}`}>
            {#each kinds(item, at).filter(stageTakesParts) as kind (kind)}{@const parts = stageParts(ratingsOf(item.title), kind)}
              {#if parts.length > 1}<StageParts {kind} where={item.title} {parts} {busy} who={tier => whoWords(item.title, tier)}
                onchange={(part, next) => splits[item.title] = withPart(ratingsOf(item.title), kind, part, next)} onadd={() => splits[item.title] = withNewPart({ parts: splits[item.title], tiers: { [kind]: defaultTier(kind) } }, kind)} onjoin={() => splits[item.title] = withoutParts(ratingsOf(item.title), kind)}/>{/if}
            {/each}
            {#if kinds(item, at).some(kind => stageTakesParts(kind) && stageParts(ratingsOf(item.title), kind).length < 2)}<p class="split-offer">Split a stage into parts of different work:{#each kinds(item, at).filter(kind => stageTakesParts(kind) && stageParts(ratingsOf(item.title), kind).length < 2) as kind (kind)}<button class="inline" type="button" disabled={busy} aria-label={`Split ${stageLabel(kind)} of ${item.title} into parts`} onclick={() => splits[item.title] = withNewPart({ parts: splits[item.title], tiers: { [kind]: defaultTier(kind) } }, kind)}>{stageLabel(kind)}</button>{/each}</p>{/if}
          </div>
        </details>
        {/if}
        <CriteriaEditor bind:items={criteria[at]} who={item.title} disabled={busy}/>
      </li>{/each}
    </ul>
    {#if !pathway}<p class="hint">Stages use your saved crew where available. Unset tiers use this outcome’s agent and model.</p>{/if}
    {#if refused}<p class="warning" role="alert">Google Antigravity starts only in a folder you have trusted, and this outcome was approved without folder trust. {pathway ? crewRunsOn('antigravity').length ? `This pathway’s ${inWords(runsOn('antigravity'))} ${runsOn('antigravity').length === 1 ? 'stage' : 'stages'} can run on it from your saved ${inWords(crewRunsOn('antigravity'))} ${crewRunsOn('antigravity').length === 1 ? 'crew' : 'crews'}: change that crew in Gaffer settings, change the stage in the pathway, or choose standard stages.` : `This pathway’s ${inWords(runsOn('antigravity'))} ${runsOn('antigravity').length === 1 ? 'stage runs' : 'stages run'} on it: change ${runsOn('antigravity').length === 1 ? 'that stage' : 'them'} in the pathway, or choose standard stages.` : 'Choose another agent here, or give Gaffer a new outcome with folder trust ticked.'}</p>
    {:else if needsTrust}<p class="warning" role="status">This outcome was approved without folder trust. OpenCode is refused in a folder that has plugins of its own.</p>{/if}
    {#if !pathway && proposals.some(item => usedTools(item.title).includes('cline'))}<p class="hint">{record.tool === 'cline' && record.provider ? 'Cline stages keep this outcome’s billing source.' : 'Cline stages run on the billing source Cline has saved on that machine. To choose another, give Gaffer a new outcome.'}</p>{/if}
    {#if record.eachInVm}{#if notHere.length}<p class="hint" role="status">{notHere.map(id => vmAgentLine(chatToolName(id), machine?.host || 'this machine')).join(' ')}</p>{/if}
    {:else if known && !tools.length}<p class="warning" role="alert">This machine reports no agent that can run as a chat. Update reet on the machine, or choose another project for a new outcome.</p>
    {:else if unoffered.length}<p class="warning" role="alert">{#if pathway}{#each unoffered as id (id)}{@const runs = firstOn(id)}{@const crew = runs.find(run => run.tier)}{#if crew}{missingCrewLine(tierLabel(crew.tier), chatToolName(id), runs.filter(run => run.tier === crew.tier).map(run => stageTitle(run.stage)), machine?.host || 'this machine')} {/if}{#if runs.some(run => !run.tier)}This pathway’s {inWords(runs.filter(run => !run.tier).map(run => stageTitle(run.stage)))} {runs.filter(run => !run.tier).length === 1 ? 'stage runs' : 'stages run'} on {chatToolName(id)}, which is not on {machine?.host || 'this machine'} now. Install it there, or change the stage in the pathway. {/if}{/each}{:else}{unoffered.map(chatToolName).join(' and ')} {unoffered.length === 1 ? 'is' : 'are'} not on this machine now. Choose another agent for the pipeline.{/if}</p>{/if}
    {#if blocked}<p class="warning" role="status">{blocked}</p>{/if}
    {#if error}<p class="warning" role="alert">{error}</p>{/if}
    <div class="actions"><button class="btn primary" type="button" disabled={busy || crewLoading || !capabilitiesRead || refused || !!blocked || unoffered.length > 0} onclick={approve}>{proposals.length === 1 ? 'Add pipeline' : 'Add pipelines'}</button><button class="btn quiet" type="button" disabled={busy} onclick={oncancel}>Cancel</button></div>
  </div>
</WorkspaceDialog>

<style>
  .add{display:grid;gap:14px;min-width:0;font-size:14px;line-height:1.5}p{margin:0;overflow-wrap:anywhere}.hint{color:var(--muted)}.warning{color:var(--bad)}
  .rows{list-style:none;margin:0;padding:0;display:grid;gap:12px}.rows li{display:grid;gap:10px;padding:12px;border:1px solid var(--line);border-radius:12px;min-width:0}
  .what{display:grid;gap:2px;min-width:0}.what span{font-size:0.875rem;color:var(--muted)}
  .who{display:grid;grid-template-columns:1fr 1.3fr .9fr;gap:10px;align-items:start}label{font-weight:600;display:grid;gap:6px;min-width:0}
  select{font:inherit;font-weight:400;color:var(--ink);background:var(--bg);border:1px solid var(--line);border-radius:8px;padding:10px 12px;min-width:0;width:100%;min-height:44px;box-sizing:border-box}
  .crew summary{min-height:44px;display:list-item;align-content:center;cursor:pointer}.crew summary span{color:var(--accent-text);margin-left:8px}
  .crew-spare{grid-column:1/-1;display:grid;grid-template-columns:subgrid;gap:6px 10px;align-items:start}.spare-name{grid-column:1/-1;font-size:0.875rem;font-weight:600;color:var(--muted)}.crew-spare select{min-width:0;width:100%}.crew-spare>select:last-child{grid-column:1/-1}
  .splits{display:grid;gap:8px;margin:8px 0 0}.split-offer{display:flex;flex-wrap:wrap;gap:4px 14px;align-items:center;font-size:0.875rem;color:var(--muted)}.split-offer button,.crew-reset{min-height:44px;border:0;background:none;padding:0 2px;font:inherit;font-weight:600;color:var(--accent-text);cursor:pointer}.split-offer button:hover,.crew-reset:hover{text-decoration:underline}.crew-reset{margin-left:auto;font-size:0.875rem}
  .crew-rows{display:grid;gap:10px;padding:6px 0 8px}.crew-row{display:grid;grid-template-columns:1fr 1.3fr .9fr;gap:6px 10px;align-items:start}.crew-role{grid-column:1/-1;display:flex;flex-wrap:wrap;align-items:baseline;gap:2px 8px;min-width:0}.crew-role span{font-size:0.875rem;color:var(--muted)}
  summary:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
  .actions{display:flex;flex-wrap:wrap;gap:8px}.btn{min-height:44px}
  button:focus-visible,select:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
  @media(max-width:559px){.who,.crew-row{grid-template-columns:1fr}}
</style>

<script lang="ts">
  import Sentence from './Sentence.svelte'
  // Gaffer proposes the sessions, the person edits and approves the plan, and only then does the
  // controller start each session through the ordinary launch and put it in Gaffer's care. The page then opens on what was
  // started; only a handover to an agent, and what a work order's actions came to, are shown here, and the work carries on
  // if this is closed. Nothing starts on the model's say-so: a proposed session is text until Approve.
  import { onMount, tick, untrack } from 'svelte'
  import { ApiError, addGafferPipelines, checkGafferOutcome, checkWorkOrder, sendGafferPipelineBack, tellGafferPipelineAgent, type WorkOrderSteer, getGafferCrewOptions, getMCPAccess, createGafferOutcome, diffGafferTemplate, getGafferCrew, getGafferTemplate, launchGafferTemplate, type Template, type TemplateDiff, type TemplateLaunchInput, type GafferOutcomeInput, type GafferPlanSkills, saveGafferCrew, type GafferCrew, getGafferOutcome, getGafferSettings, getProfile, getYoloSetting, listGafferPathways, listGafferPathwaySkills, listModelFavourites, planGafferOutcome, type GafferOutcomePlan, type Pathway, type PathwaySkill, type GafferPlanPhase, stopGafferOutcome, type GafferOutcome, type GafferProvider, type YoloSetting } from './api'
  import { chatToolName, launchUpload, listFolderProjects, machineAccounts, machineModels, structuredAgent, terminalFleet, type FolderProject, type TerminalMachine } from './terminal/api'
  import { imageFiles } from './terminal/upload'
  import ImageAttachment from './ImageAttachment.svelte'
  import { visiblePoll } from './visiblePoll'
  import { MAX_ATTACHMENTS, attachmentMessage, attachmentsFromPaste, type AttachmentReason } from './imageAttachment'
  import GafferModelSelect from './GafferModelSelect.svelte'
  import ClineSourceSelect from './ClineSourceSelect.svelte'
  import { resolveStartSource, sourceOptions } from './clineSource'
  import GafferProse from './GafferProse.svelte'
  import GafferCompanionAvatar from './GafferCompanionAvatar.svelte'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import YoloDialog from './launch/YoloDialog.svelte'
  import { startsFromLatest, yoloCanStart, type YoloGate } from './launchBar'
  import LatestCodeChoice, { type LatestChoice } from './launch/LatestCodeChoice.svelte'
  import { CATALOGUE, CHAT_AGENTS, effortLabel, effortWord } from './catalogue'
  import { modelEfforts, type ModelFavourite } from './models'
  import { reportedEfforts } from './terminal/launchOptions'
  import LaunchPage from './LaunchPage.svelte'
  import AgentPrompt from './factory/AgentPrompt.svelte'
  import WorkspaceDialog from './terminal/WorkspaceDialog.svelte'
  import { readFloorDefaults, writeFloorDefaults } from './gafferFloor'
  import { BUILT_IN_GOAL_PROMPTS } from './gafferPrompts'
  import { CREW_TIERS, DEFAULT_STAGES, defaultTier, stillYours, MAX_OUTCOME_REPLY_BYTES, MAX_OUTCOME_SESSIONS, STAGES, afterChoices, afterTitle, carryAfter, carryCriteria, cleanCriteria, cleanPrompt, objectiveBlocker, orderStages, outcomeSummary, outcomeLaunchPhase, outcomeLaunchTone, outcomeLaunchTrail, type OutcomeLaunchPhase, planBlocker, previousPlan, replyBlocker, stagePlan, withVerify, stageLabel, stageTier, tierLabel, planRatings, withTier, startingProgress, wholeBetween, withReportedEfforts, type Crew, type PlanSession, type PlanStageWorker, type PlanTurn, BALANCE_LOW_PERCENT, BALANCE_MIN_PERCENT, BALANCE_MAX_PERCENT, balancePercent, stageParts, withPart, withoutParts, withNewPart, partsBlocker, stageTakesParts, outcomeFinished, short, MAX_BACKUPS, savedCrewRows, isWorkOrder, workOrderSessions, workOrderCrew, outsideAgentPrompt, controllerPrompt, withTask, workOrderKind, workOrderSummary, privateHost, sheetSummary, tierReasons, steerLabel, steerOrder, continuesOf, headerValue, withContinues, stageInSentence, withStageWorker, withStageSkills, pathwayStageKey, withPathwayOverride, pathwayStageOverridesPayload, matchedStageSkills, checkedStage, startsOn, type CrewOptions, type CrewTier, type WorkOrder } from './gafferOutcome'
  import { copyLater } from './clipboard'
  import { dropForm } from './startBack.svelte'
  import StageParts from './factory/StageParts.svelte'
  import AssignmentBatch from './factory/AssignmentBatch.svelte'
  import StagePlanEditor from './factory/StagePlanEditor.svelte'
  import LaunchReadiness from './factory/LaunchReadiness.svelte'
  import PlanSkills from './factory/PlanSkills.svelte'
  import TemplateChanges from './factory/TemplateChanges.svelte'
  import TemplatePlan from './factory/TemplatePlan.svelte'
  import Templates from './factory/Templates.svelte'
  import PathwayChoice, { stageLine } from './factory/pathways/PathwayChoice.svelte'
  import { resolvePathwayRuns, stageTitle, withPathwayVerify } from './factory/pathways'
  import { attemptIds, mayHaveArrived, newRequestId } from './factory/delivery'
  import { changesSince, changesWords, conflictWords, mergeLine, refusedGaps, skippedKeys, tierCrew } from './factory/templates'
  import { reveal } from './dialogShell'
  import { inWords, launchReadiness, listOf, missingCrewLine, launchSummary, type ModelsRead } from './factory/launchReadiness'
  import type { MachineAccounts } from './agentAccounts'
  import CriteriaEditor from './factory/CriteriaEditor.svelte'
  import { issueUrl } from './factory/issues'
  import { gafferAutoMerge } from './gafferMotion'
  import RepoField from './home/RepoField.svelte'
  import { cloneForStart } from './cloneForStart'
  import { cloneFolder, repoProject, parseGitHubRepo } from './githubRepo'
  import { vmChoice, yoloRule } from './vmHost'
  import { addOnYoloWhy } from './factory/factoryList'
  import RunsChoice from './RunsChoice.svelte'

  let { page = false, room, userId = 0, projectId: wantedProject = '', initialObjective = '', issue, template: initialTemplate, addTo, timeZone = '', dateFormat = 'locale', onclose, onstarted, onopen }: { page?: boolean; room: number; userId?: number; timeZone?: string; dateFormat?: string;
    /** The outcome the dialog was opened on to paste a work order for: one without continues: adds to it, and one that
     *  continues another outcome is refused. */
    addTo?: GafferOutcome;
    /** A template to start from: the dialog opens on its plan, read only, with the launch choices still open. */
    template?: { id: string; version: number };
    /** The project the page had chosen when the dialog opened; it starts selected and can be changed. */
    projectId?: string; initialObjective?: string;
    /** The GitHub issue the form was filled in with: the outcome remembers it while the issue's own project is chosen. */
    issue?: { projectId: string; repo: string; number: number; title: string; revision: string; shortened: boolean }; onclose: (cancel?: boolean) => void; onstarted: () => void | Promise<void>;
    /** What was started, for the page to open: its first new pipeline, and which images did not go with it, or nothing. */
    onopen: (record: GafferOutcome, key: string, problem: string) => void } = $props()
  const formId = $props.id()
  const life = new AbortController()
  let step = $state<'objective' | 'plan' | 'results'>(untrack(() => initialTemplate ? 'plan' : 'objective'))
  // Starting from a template: its plan is read only, and everything that belongs to a launch is chosen here. The skills
  // the person agreed to start without are exactly the gaps they were shown.
  let template = $state<{ id: string; version: number } | null>(untrack(() => initialTemplate ?? null))
  let tpl = $state<Template | null>(null), tplDiff = $state<TemplateDiff | null>(null), tplReading = $state(false), tplError = $state(''), skipOk = $state(false), picking = $state(false), pickingId = $state('')
  const launchIds = attemptIds(), createIds = attemptIds()
  const gaps = $derived(tpl?.skillGaps ?? [])
  // Only the newest read is shown: the version list stays usable while one is read, so the focus stays on it.
  let reads = 0
  async function readTemplate(id: string, version = 0) {
    const asked = ++reads
    tplReading = true; tplError = ''
    try {
      const next = await getGafferTemplate(id, version, life.signal)
      // Compared from the version last used, or the oldest kept when that one has gone: the server chooses.
      const diff = changesSince(next.lastUsedVersion, next.version) ? await diffGafferTemplate(id, 0, next.version, life.signal).catch(() => null) : null
      if (asked !== reads) return
      tplDiff = diff
      tpl = next; template = { id, version: next.version }; skipOk = false; dropOrder()
      sessions = next.content.pipelines.map(item => ({ key: key(), title: item.title, prompt: item.prompt, stages: orderStages([...new Set(item.stages.map(stage => stage.kind))]), criteria: item.criteria.map(one => one.text), ...planRatings(item.stages) }))
      step = 'plan'
    } catch (e) { if (!life.signal.aborted && asked === reads) tplError = e instanceof ApiError && e.status === 404 ? 'That template or version is not kept any more.' : e instanceof Error ? e.message : 'The template could not be read.' }
    finally { if (asked === reads) tplReading = false }
  }
  function leaveTemplate() { template = null; tpl = null; tplDiff = null; tplError = ''; sessions = []; skipOk = false; startError = ''; step = 'objective' }
  let loading = $state(true), loadError = $state('')
  let provider = $state<GafferProvider | null>(null), projects = $state<FolderProject[]>([]), machines = $state<TerminalMachine[]>([]), vms = $state<TerminalMachine[]>([])
  let objective = $state(untrack(() => initialObjective)), projectId = $state(''), tool = $state(''), wanted = $state(3)
  // A pasted work order: the controller reads it (check) and the plan review opens filled in. `order` is the one read,
  // with the text pasted (Back puts it back), the check's notes and its crew suggestion while that is still applied.
  // `orderFrom` marks the tiers on that suggestion; it is for this outcome only, and the saved crew is never changed.
  const pastedOrder = $derived(isWorkOrder(objective))
  // `named` is the project a work order named that the person does not have, when they chose another to run it in.
  let order = $state<{ text: string; notes: string[]; crew?: WorkOrder['crew']; named?: string } | null>(null), reading = $state(false)
  // The line the plan opens on, and the place focus goes when it opens.
  let orderLine = $state(''), sheetLine = $state(''), summaryLine = $state<HTMLElement>()
  // A work order naming a project the person does not have: the plan does not open on whatever happens to be selected.
  let unmatched = $state(''), projectSelect = $state<HTMLSelectElement>(), objectiveBox = $state<HTMLTextAreaElement>()
  // Why Approve and add can no longer add: the outcome finished, stopped or was put away while the person read.
  let closed = $state(''), errorLine = $state<HTMLElement>()
  let orderProblems = $state<{ line: number; text: string }[]>([]), problemList = $state<HTMLElement>()
  let orderFrom = $state<Record<CrewTier, boolean>>({ heavy: false, standard: false, light: false })
  // Whose backups a suggested tier has: the ones the work order names, or the person's saved ones it kept.
  let orderSpares = $state<Record<CrewTier, '' | 'order' | 'saved'>>({ heavy: '', standard: '', light: '' })
  // A work order that continues an outcome: its pipelines are added to that outcome, whose project, crew, approvals,
  // trust and limits were fixed when it started. Only the pipelines are the person's to change here.
  let adding = $state<GafferOutcome | null>(null)
  // A clean work order opens on the short sheet: a second view of this same state, so its Approve is the full review's.
  // The sheet steps aside for the full review by itself, saying why, when the plan needs something it does not offer.
  let view = $state<'sheet' | 'full'>('full'), asideWhy = $state(''), asideLine = $state<HTMLElement>()
  // The Tell and Send back sections of a continuation, as the check resolved them, each with the person's tick.
  let steering = $state<(WorkOrderSteer & { on: boolean })[]>([])
  const ticked = $derived(steering.filter(one => one.on))
  // What Approve did, one row per action, once any Tell or Send back was applied.
  let applied = $state<{ label: string; ok: boolean; unsure?: boolean; said: string }[] | null>(null), appliedBox = $state<HTMLElement>()
  // The person's own project, agent, model, effort and Cline source from before, put back when they leave the adding
  // mode. The source goes back with its agent, so the change of agent does not reset it.
  let beforeAdding: { projectId: string; tool: string; model: string; effort: string; source: string; explicitSource: boolean } | null = null
  function leaveAdding() {
    adding = null
    if (beforeAdding) { ({ projectId, tool, model, effort, source, explicitSource } = beforeAdding); lastTool = tool; beforeAdding = null }
  }
  // Two ways to start: describe the outcome to Gaffer, or bring a work order from an agent outside reet. The second is
  // Choose a project, inspect or copy the prompt, then paste the work order. A copied prompt is
  // remembered in this browser with its project, so the dialog opens on the wait for the work order after the person
  // has been away. An agent elsewhere cannot reach a controller on this network to fetch the skill.
  const BRING = 'reet.factory.bring'
  function recall(): string | null { try { return localStorage.getItem(BRING) } catch { return null } }
  function remember(id: string | null) { try { if (id === null) localStorage.removeItem(BRING); else localStorage.setItem(BRING, id) } catch { /* not remembered */ } }
  const waited = untrack(() => initialObjective || initialTemplate || addTo) ? null : recall()
  // The third way, `controller`, hands the whole outcome to that agent: it starts it through MCP and runs it in Gaffer's place.
  let route = $state<'gaffer' | 'agent' | 'controller'>(waited === null ? 'gaffer' : 'agent'), earlier = $state(waited !== null)
  // A work order pasted into the outcome box is read from there too, as it always was.
  const bring = $derived(route === 'agent' || pastedOrder)
  const ROUTES = [
    { id: 'gaffer', name: 'Describe it to Gaffer', line: 'Review a plan drafted by Gaffer.' },
    { id: 'agent', name: 'Bring a plan from your agent', line: 'Import a work order for approval.' },
    { id: 'controller', name: 'Let your agent run it', line: 'Delegate the run through MCP.' },
  ] as const
  function setRoute(next: 'gaffer' | 'agent' | 'controller') {
    // Text described for Gaffer is the task an outside agent is given, and back again, so it is never typed twice.
    if (next !== 'gaffer' && !pastedOrder && objective.trim() && !task.trim()) { task = objective; objective = '' }
    else if (next === 'gaffer' && !objective.trim() && task.trim()) { objective = task; task = '' }
    route = next; copiedText = ''; if (next !== 'agent') { remember(null); earlier = false } }
  // Whether any MCP connection may control Factory outcomes, read once the route is chosen; null until read or when it cannot be.
  let canControl = $state<boolean | null>(null), controlAsked = false
  let managers = $state<{ id: number; name: string }[]>([])
  $effect(() => {
    if (controlAsked || !(route === 'controller' || (order && !adding))) return
    controlAsked = true
    getMCPAccess().then(access => {
      managers = access.enabled && access.canWrite && access.factory.controlFactory
        ? access.connections.filter(c => c.enabled && c.controlFactory && c.scope === 'write' && (!c.expiresAt || c.expiresAt > Date.now()))
        : []
      canControl = managers.length > 0
    }, () => { canControl = false })
  })
  // `promptMade` is the prompt as a promise, so a copy starts inside the click even while the crew list is being read.
  let promptText = $state(''), copiedText = $state(''), copyFailed = $state(false), task = $state(''), promptBox = $state<AgentPrompt>()
  let promptMade: Promise<string> = Promise.resolve(''), crewAsked: { id: string; options: Promise<CrewOptions | null> } | null = null
  const localOrigin = privateHost(location.hostname)
  // The base prompt with the task as typed. An empty base means the crew read is still pending, so the box keeps its
  // placeholder rather than showing the task on its own.
  const shownPrompt = $derived(promptText ? withTask(promptText, task) : '')
  const copyLine = $derived(copyFailed ? 'This browser did not let reet copy it. It is selected above: copy it by hand.'
    : copiedText && shownPrompt && copiedText !== shownPrompt ? '! The prompt has changed since you copied it. Copy it again.'
    : copiedText && route === 'controller' ? `✓ Copied${task.trim() ? ', with your task' : ''}. Paste it to your agent: it starts the outcome, and Factory shows it with your agent in control.`
    : copiedText ? `✓ Copied${task.trim() ? ', with your task' : ''}. Paste it to your agent, then paste the work order it writes below.`
    : earlier ? 'You copied this prompt earlier. Paste the work order below, or copy the prompt again.' : '')
  // Where a plan has got to, as the controller reports it, and how long it has been. A failed plan keeps its step, so the
  // list shows which one failed.
  const PLAN_STEPS: GafferPlanPhase[] = ['sending', 'writing', 'checking']
  // A repository from GitHub is cloned before anything is planned, so that is then the first step, and the only one when
  // no plan is asked for.
  type PlanStep = 'cloning' | GafferPlanPhase
  let planSteps = $state<PlanStep[]>(PLAN_STEPS), cloneOf = $state({ repo: '', host: '' })
  let planPhase = $state<PlanStep | ''>(''), planSeconds = $state(0), planStop: AbortController | undefined, planDone = () => {}
  function planClock() {
    planSeconds = 0
    const tick = setInterval(() => { planSeconds++ }, 1000)
    planDone = () => clearInterval(tick)
  }
  function planBegin(): AbortSignal {
    planPhase = 'sending'; planClock()
    planStop = new AbortController()
    const signal = AbortSignal.any([life.signal, planStop.signal])
    signal.addEventListener('abort', planDone, { once: true })
    return signal
  }
  const stopPlanning = () => { planStop?.abort(); planPhase = '' }
  const planMark = (at: number) => { const now = planSteps.indexOf(planPhase as PlanStep); return at < now ? '✓' : at > now ? '·' : planning || cloning ? '…' : '✕' }
  const planStepText = (step: PlanStep) => step === 'cloning' ? planPhase === 'cloning' ? `Cloning ${cloneOf.repo} on ${cloneOf.host}` : `${cloneOf.repo} is ready on ${cloneOf.host}` : step === 'sending' ? `${planPhase === 'sending' || planPhase === 'cloning' ? 'Sending' : 'Sent'} to ${provider?.name ?? 'the provider'}` : step === 'writing' ? `${provider?.model || 'The model'} is writing the plan` : 'Checking the plan'
  const clock = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
  let batchAgent = $state('')
  let planning = $state(false), planError = $state(''), summary = $state(''), sessions = $state<PlanSession[]>([])
  // The reply a person sends to a proposal, and the exchange it belongs to. A declined proposal starts nothing.
  let reply = $state(''), planThread = $state<PlanTurn[]>([]), declined = $state(false), declining = $state(false)
  const replyProblem = $derived(replyBlocker(reply))
  let maxReviews = $state(12), hours = $state(24)
  // The pathway every pipeline follows, or '' for the stages chosen here. A failed read offers none, and the dialog is as it was.
  let pathways = $state<Pathway[]>([]), pathwayId = $state('')
  const pathway = $derived(pathways.find(p => p.id === pathwayId) ?? null)
  // The pathway Gaffer's latest plan suggests, said on its row while it is offered. A plan chooses it only while the person
  // has not chosen a pathway (or Standard stages) themselves in this dialog.
  let suggestion = $state<GafferOutcomePlan['pathway']>(), pathwayTouched = $state(false)
  const suggested = $derived.by(() => {
    const p = pathways.find(p => p.id === suggestion?.id && p.enabled && !p.problems?.length)
    return p && { id: p.id, why: suggestion?.why ?? '' }
  })
  function followPlan(plan?: GafferOutcomePlan) {
    suggestion = plan?.pathway
    if (!pathwayTouched) pathwayId = suggested?.id ?? ''
  }
  const touchPathway = (e: Event) => { if (e.target instanceof HTMLInputElement && e.target.type === 'radio') pathwayTouched = true }
  let trust = $state(false)
  // The model every stage uses unless a crew role is given its own. Empty is the agent's default.
  let model = $state(''), effort = $state('')
  // The Cline billing source: the account's saved default, and the person's own choice for this run.
  let savedSource = $state(''), explicitSource = $state(false), source = $state('')
  let crewSourceExplicit = $state<Record<string, boolean>>({ heavy: false, standard: false, light: false })
  // What each agent offers on the project's machine, read once per agent. A failed read leaves favourites, suggestions and Other.
  let offered = $state<Record<string, ModelsRead>>({}), favourites = $state<ModelFavourite[]>([]), agentEfforts = $state<Record<string, string>>({})
  // YOLO: the account setting, and whether the person confirmed it for this outcome. It is never remembered.
  let yoloSetting = $state<YoloSetting | null>(null), yoloUnread = $state(false), yolo = $state(false), yoloOpen = $state(false)
  // The crew: which agent and model does the thinking, the building and the shipping stages of every pipeline.
  let crew = $state<Crew>({ heavy: { tool: '', model: '' }, standard: { tool: '', model: '' }, light: { tool: '', model: '' } })
  // Each tier's backup: who does its stages when the first choice's plan is running low. An empty agent is no backup.
  type Spare = { tool: string; model: string; effort: string; source?: string }
  let backups = $state<Record<'heavy' | 'standard' | 'light', Spare>>({ heavy: { tool: '', model: '', effort: '' }, standard: { tool: '', model: '', effort: '' }, light: { tool: '', model: '', effort: '' } })
  // Further backups of a tier, tried in order after the first: up to MAX_BACKUPS in all.
  let more = $state<Record<'heavy' | 'standard' | 'light', Spare[]>>({ heavy: [], standard: [], light: [] })
  // The share of the first choice's plan under which a backup takes over. The person's to set; saved with the crew.
  let balanceBelow = $state<number | string>(BALANCE_LOW_PERCENT)
  const anyBackup = $derived(CREW_TIERS.some(item => !!backups[item.tier].tool))
  const crewSent = $derived<Crew>({ heavy: { ...crew.heavy, backup: backups.heavy, more: more.heavy }, standard: { ...crew.standard, backup: backups.standard, more: more.standard }, light: { ...crew.light, backup: backups.light, more: more.light } })
  let autoMerge = $state(false)
  // Gaffer reports across the outcome by itself when a pipeline finishes or stops. Each report is one model request.
  let autoReport = $state(false)
  // Who takes the decisions when a stage stops: the person, or Gaffer for them. The person's unless they say so.
  let automation = $state(false)
  let busy = $state(false), startError = $state(''), record = $state<GafferOutcome | null>(null), watchError = $state('')
  let images = $state<File[]>([]), imageUploading = $state(false), imageError = $state('')
  let uploaded = $state<{ file: File; host: string; path: string }[]>([])
  let counter = 0
  const key = () => `plan-${++counter}`
  // Every image on the clipboard is added at once, and another paste adds to them.
  function addImages(found: File[], rejected: AttachmentReason[] = []) {
    const room = Math.max(0, MAX_ATTACHMENTS - images.length)
    const accepted = found.slice(0, room)
    if (accepted.length) images = [...images, ...accepted]
    const over = found.length > accepted.length
    imageError = rejected.length ? attachmentMessage(rejected[0]) : over ? `Attach up to ${MAX_ATTACHMENTS} images.` : ''
  }
  // A pasted screenshot becomes part of the outcome's images, exactly as if it had been picked. Text pastes are left alone.
  function pasted(event: ClipboardEvent) {
    if (planning || busy) return
    const data = event.clipboardData
    const files = data?.files.length ? data.files : imageFiles(data?.items)
    const found = attachmentsFromPaste(files)
    if (!found) return
    event.preventDefault()
    addImages(found.files, found.rejected)
  }

  // A repository From GitHub instead of a saved project: the person names it and a machine that can clone it, and it
  // becomes a project (cloned there, or the one already there) before Gaffer plans, so the rest is an ordinary outcome.
  const GITHUB = '\u0000github'
  const github = $derived(projectId === GITHUB)
  let ghHost = $state(''), ghRepo = $state(''), ghLeft = $state(false), cloning = $state(false)
  const cloners = $derived(machines.filter(item => item.ready && item.capabilities?.repoClone))
  const ghParsed = $derived(parseGitHubRepo(ghRepo))
  const ghProblem = $derived(github && ghLeft && ghRepo.trim() !== '' && !ghParsed ? 'Write the repository as owner/name, or paste its github.com link.' : '')
  $effect(() => { if (github && !cloners.some(item => item.agentId === ghHost)) ghHost = cloners.length === 1 ? cloners[0].agentId : '' })
  const project = $derived(projects.find(item => item.id === projectId) ?? null)
  // The person's answer for this outcome's first worktrees, or null to use the project's setting, then the account's.
  let latestOverride = $state<boolean | null>(null)
  let accountLatest = $state(false)
  const machine = $derived(project ? machines.find(item => item.agentId === project.host) ?? null : github ? cloners.find(item => item.agentId === ghHost) ?? null : null)
  const ghKnown = $derived(github && machine && ghParsed ? repoProject(projects, { host: machine.agentId, repo: `${ghParsed.owner}/${ghParsed.repo}` }) : undefined)
  // Where the outcome runs: in a reet microVM for each pipeline where the machine offers them, unless the person asks
  // for the machine. The controller makes each one when its pipeline's first stage starts. Only the way that plans
  // with Gaffer asks: a work order names its project and a template its own launch. A project that keeps its agents to
  // microVMs leaves none of them the machine.
  let onMachine = $state(false)
  const projectRepo = $derived(project?.origin || project?.remote || '')
  const runs = $derived(!addTo && !adding && (route === 'gaffer' && !pastedOrder && !template || (project ?? ghKnown)?.isolation === 'vm')
    ? vmChoice(machine ?? undefined, { repo: github ? 'github' : projectRepo, folder: false, pipelines: true, project: project?.name, agentIn: project ?? ghKnown }) : undefined)
  const inVM = $derived(!!runs?.offer && (!onMachine || !!runs.only))
  // The pipelines work in microVMs, whose agents are their own: the machine's hold nothing.
  const inVMs = $derived(adding ? adding.eachInVm === true : inVM)
  const hasMerge = $derived(pathway ? pathway.stages.some(stage => stage.kind === 'merge') : sessions.some(item => item.stages?.includes('merge')))
  // The host's VMs that take a place, as the controller counts them: a kept one is shut down and takes none.
  const hostVMs = $derived(machine ? vms.filter(vm => vm.parentId === machine!.agentId && !vm.gone && !vm.kept) : [])
  const vmFree = $derived(inVM && machine?.capabilities?.vmHost ? Math.max(0, machine.capabilities.vmHost.maxVMs - hostVMs.length) : null)
  const vmFull = $derived(sessions.length > 0 && vmFree !== null && vmFree < sessions.length)
  const vmBlocker = $derived.by(() => {
    if (runs?.only && !runs.offer) return runs.why
    if (!inVM || !machine) return ''
    if (vmFull) {
      return `${machine.host} has ${vmFree || 'no'} free microVM ${vmFree && vmFree > 1 ? 'places' : 'place'} and this plan needs ${sessions.length}. Free a place${vmFree ? ', or plan fewer pipelines' : ''}.`
    }
    if (hasMerge && machine.capabilities?.vmHost && !(machine.capabilities.vmHost.signIns ?? []).includes('GH_TOKEN')) {
      return 'A microVM merges with a GitHub sign-in, and the machine hands none to its VMs. Set one with reet agent vm signin set GH_TOKEN there, or remove the merge stage.'
    }
    return ''
  })
  const tools = $derived(machine ? CHAT_AGENTS.filter(id => structuredAgent(machine.capabilities, id)) : [])
  const cap = $derived(Math.max(1, Math.min(MAX_OUTCOME_SESSIONS, room)))
  const githubBlocker = $derived(!github ? '' : !cloners.length ? 'No machine here can clone from GitHub yet. It needs a current reet, git and the GitHub CLI.' : !machine ? 'Choose the machine to clone it on.' : !ghParsed ? 'Choose a repository, or type owner/name.' : '')
  const blocker = $derived(loading ? '' : !provider ? 'Choose a default Gaffer provider in Gaffer settings first.' : (objective.trim() && githubBlocker) || objectiveBlocker({ objective: tpl?.content.objective ?? objective, project: !!project || github, machineReady: !!machine?.ready, agent: !!tool && tools.includes(tool), room }))
  /** The project the outcome works in: the one chosen, or the repository From GitHub made into one. False when it could not be.
   *  `next` are the steps shown after the clone's. */
  async function ensureProject(next: PlanStep[] = []): Promise<boolean> {
    planSteps = next; planPhase = ''
    if (!github) return !!project
    if (!machine || !ghParsed) return false
    cloning = true; planError = ''
    if (!ghKnown) { cloneOf = { repo: `${ghParsed.owner}/${ghParsed.repo}`, host: machine.host }; planSteps = ['cloning', ...next]; planPhase = 'cloning'; planClock() }
    const ready = await cloneForStart(machine.agentId, machine.host, ghRepo, projects, life.signal)
    cloning = false; planDone()
    if (life.signal.aborted) return false
    if ('signedout' in ready) { planError = 'You were signed out. Sign in again, then try again.'; return false }
    if ('sentence' in ready) { planError = ready.sentence; return false }
    if (!projects.some(item => item.id === ready.project.id)) projects = [...projects, ready.project]
    projectId = ready.project.id; planPhase = ''
    return true
  }
  const crewTools = $derived(CREW_TIERS.map(item => crew[item.tier].tool))
  const spareTools = $derived(CREW_TIERS.flatMap(({ tier }) => [backups[tier], ...more[tier]].map(one => one.tool).filter(Boolean)))
  // Google Antigravity never starts in a folder that was not trusted, so approving a crew with it and no trust would only fail later.
  const sourceOffered = $derived(sourceOptions({ saved: savedSource }).map(item => item.id))
  const startSource = $derived(resolveStartSource({ explicit: explicitSource ? source : undefined, saved: savedSource, offered: sourceOffered }))
  const chosenSource = $derived(startSource.source)
  const sourceShown = $derived(tool === 'cline' && machine?.capabilities?.acpProvider === true)
  // The agents the work runs on (runTools, below).
  const needsTrust = $derived.by(() => runTools.some(id => id === 'opencode' || id === 'antigravity'))
  // Who the trust is given to, in words: the agents that will run in the folder for this plan (each stage's first choice
  // and backups), or the outcome's own agent where no stage names one. When it is needed stays the controller's rule above.
  const trustNames = $derived.by(() => inWords([...new Set(stageTools.length ? stageTools : [tool])].filter(Boolean).map(chatToolName)))
  const limitsOk = $derived(wholeBetween(maxReviews, 1, 48) && wholeBetween(hours, 1, 168))
  const done = $derived(!!record && record.state !== 'starting')
  // Each launch phase is drawn from the same one-stroke SVG set, never a unicode glyph.
  const phasePath = (phase: OutcomeLaunchPhase) => phase === 'vm' || phase === 'vm-wait' ? 'M4 6.5h12v7H4zM7 4.5v2M10 4.5v2M13 4.5v2M7 13.5v2M10 13.5v2M13 13.5v2M8 10h4'
    : phase === 'session' ? 'M3.5 5.5h13v9h-13zM7 8.5l2.6 1.5L7 11.5'
    : phase === 'stage' ? 'M10.6 3.3 5.4 10.9h4.1l-.7 5.8 5.6-7.9h-4.2z'
    : phase === 'done' ? 'M4.5 10.4 8.2 14l7.3-7.8'
    : phase === 'failed' ? 'M6 6l8 8M14 6l-8 8'
    : phase === 'unfollowed' ? 'M10 4.3a5.7 5.7 0 1 0 0 11.4 5.7 5.7 0 0 0 0-11.4zM10 7.5v3M10 13.1h.01'
    : 'M10 4.3a5.7 5.7 0 1 0 0 11.4 5.7 5.7 0 0 0 0-11.4zM10 6.9v3.2l2.1 1.3'
  const launchStarted = $derived(record ? record.sessions.filter(item => item.state !== 'waiting').length : 0)
  const launchPercent = $derived(record && record.sessions.length ? Math.round((launchStarted / record.sessions.length) * 100) : 0)
  const resultTone = $derived(record
    ? record.state === 'stopped' ? 'failed'
      : record.sessions.some(item => ['failed', 'cancelled'].includes(item.state)) ? 'waiting'
      : record.state === 'starting' ? 'starting' : 'working'
    : 'starting')
  const inVmOutcome = $derived(!!record && (record.eachInVm === true || record.sessions.some(item => !!item.vm)))
  const launchTrail = $derived(record ? outcomeLaunchTrail(record.sessions, record.state, inVmOutcome) : { vm: 'skip' as const, start: 'active' as const })

  // A model or effort chosen for one agent means nothing to another: when the machine changes the agent, they go with it.
  $effect(() => { if (tools.length && !tools.includes(tool)) { tool = tools[0]; model = ''; effort = '' } })
  $effect(() => { if (wanted > cap) wanted = cap })
  // The crew the person saved for their account is where the dialog starts, for the tiers this machine can run. It is
  // applied once, when the machine's agents are known; after that the crew here is theirs to change for this outcome.
  let savedCrew = $state<GafferCrew | null>(null), crewMachine = '', crewSaving = $state(false), crewNote = $state('')
  // Whether Gaffer settings has a saved crew, and what it holds, is read once when the dialog opens: the summary below
  // shows the saved agent and model for each tier before the person submits, without a second copy of the data.
  let crewRead = $state<'reading' | 'saved' | 'empty' | 'failed'>('reading')
  const savedSettings = $derived(savedCrewRows(savedCrew))
  const unavailableCrew = $derived(savedSettings.filter(item => tools.length > 0 && !tools.includes(item.tool)))
  let chosenRoles = $state<Partial<Record<keyof Crew, boolean>>>({})
  const followsOutcome = (role: keyof Crew) => !chosenRoles[role]
  // The tiers whose first choice the person changed here, so each can be put back as the dialog started it.
  let editedRoles = $state<Partial<Record<keyof Crew, boolean>>>({})
  const savedHere = (tier: keyof Crew) => { const member = savedCrew?.[tier]; return !!member?.tool && tools.includes(member.tool) }
  // A tier's first choice as the dialog starts it: the saved crew's where this machine can run it, else the outcome's own agent.
  function startTier(tier: keyof Crew) {
    const member = savedCrew?.[tier], useSaved = savedHere(tier)
    chosenRoles[tier] = useSaved; editedRoles[tier] = false; droppedEffort[tier] = ''; orderFrom[tier] = false; orderSpares[tier] = ''
    crew[tier] = useSaved
      ? { tool: member!.tool!, model: member!.model ?? '', effort: member!.effort ?? '', source: member!.provider ?? '' }
      : { tool, model, effort, source: chosenSource }
    crewSourceExplicit[tier] = useSaved && !!member!.provider
  }
  // The saved default for who decides is where this dialog starts; the person still chooses for this outcome.
  onMount(() => { void getGafferCrew(life.signal).then(answer => { if (life.signal.aborted) return; if (answer.saved) { savedCrew = answer.crew; crewRead = 'saved'; if (answer.crew.gafferDecides) automation = true } else crewRead = 'empty' }).catch(() => { if (!life.signal.aborted) crewRead = 'failed' }) })
  $effect(() => {
    const host = machine?.agentId, available = tools, saved = savedCrew
    if (!host || !available.includes(tool) || crewRead === 'reading' || crewMachine === host) return
    crewMachine = host
    untrack(() => { startCrew(available, saved); applyOrderCrew() })
  })
  function startCrew(available = tools, saved = savedCrew) {
    for (const { tier } of CREW_TIERS) {
      const member = saved?.[tier]
      startTier(tier)
      const spares = [member?.backup, ...(member?.moreBackups ?? [])].flatMap(one => one?.tool && available.includes(one.tool) ? [{ tool: one.tool, model: one.model ?? '', effort: one.effort ?? '', source: one.provider ?? '' }] : [])
      backups[tier] = spares[0] ?? { tool: '', model: '', effort: '' }
      more[tier] = spares.slice(1, MAX_BACKUPS)
    }
    if (saved?.balanceBelow) balanceBelow = balancePercent(saved.balanceBelow)
    crewNote = CREW_TIERS.some(({ tier }) => chosenRoles[tier]) ? 'Started from your saved crew.' : ''
  }
  // A work order's crew goes on top of the crew the dialog starts from, again whenever that is started afresh (another
  // machine), until the person puts the saved crew back. Its tiers keep their saved backups unless it names its own.
  function applyOrderCrew() {
    if (!order?.crew) return
    const out = workOrderCrew(crewSent, order.crew)
    const spare = (one: { tool: string; model: string; effort?: string; source?: string } | undefined): Spare => ({ tool: one?.tool ?? '', model: one?.model ?? '', effort: one?.effort ?? '', source: one?.source ?? '' })
    for (const { tier } of CREW_TIERS) {
      if (!out.from[tier]) continue
      const one = out.crew[tier]
      crew[tier] = { tool: one.tool, model: one.model, effort: one.effort ?? '', source: '' }
      backups[tier] = spare(one.backup); more[tier] = (one.more ?? []).map(spare)
      chosenRoles[tier] = true; editedRoles[tier] = false; droppedEffort[tier] = ''; crewSourceExplicit[tier] = false; orderFrom[tier] = true; orderSpares[tier] = out.spares[tier]
    }
    crewNote = ''
  }
  async function useSavedCrew() {
    if (order) order.crew = undefined
    startCrew()
    await tick(); crewEditor?.querySelector('summary')?.focus()
  }
  // A work order left behind (another objective, a template) takes its crew suggestion with it.
  function dropOrder() { const had = !!order?.crew || CREW_TIERS.some(({ tier }) => orderFrom[tier]); order = null; steering = []; view = 'full'; asideWhy = ''; leaveAdding(); orderProblems = []; if (had) startCrew() }
  // A tier's backups as the saved crew holds them: the first, then any further ones, each with its Cline source.
  const sentSpare = (one: Spare) => ({ tool: one.tool, model: one.model.trim(), effort: one.effort, ...(one.tool === 'cline' && one.source ? { provider: one.source } : {}) })
  function spareFields(tier: 'light' | 'standard' | 'heavy') {
    const list = [backups[tier], ...more[tier]].filter(one => one.tool).map(sentSpare)
    return list.length ? { backup: list[0], ...(list.length > 1 ? { moreBackups: list.slice(1) } : {}) } : {}
  }
  async function rememberCrew() {
    crewSaving = true; crewNote = ''
    try {
      const member = (tier: 'light' | 'standard' | 'heavy') => ({ tool: crew[tier].tool, model: crew[tier].model.trim(), effort: crew[tier].effort ?? '', ...(crew[tier].tool === 'cline' && crew[tier].source ? { provider: crew[tier].source } : {}), ...spareFields(tier) })
      // What was just saved is what is on screen: there is nothing to apply again. The save replaces the whole
      // crew, so what this dialog does not show is carried over as it was saved.
      const kept = savedCrew
      savedCrew = (await saveGafferCrew({ light: member('light'), standard: member('standard'), heavy: member('heavy'), balanceBelow: balancePercent(balanceBelow), gafferDecides: !!kept?.gafferDecides, ...(kept?.verifySkills?.length ? { verifySkills: kept.verifySkills } : {}), ...(kept?.acceptDeliveriesMyself ? { acceptDeliveriesMyself: true } : {}) })).crew
      crewNote = 'Saved. New outcomes start from this crew.'
    } catch (e) { crewNote = e instanceof Error ? e.message : 'The crew could not be saved.' }
    finally { crewSaving = false }
  }
  // Keep saved and explicitly edited tiers separate from the outcome's fallback.
  $effect(() => {
    const fallback = { tool, model, effort, source: chosenSource }
    for (const { tier } of CREW_TIERS) if (followsOutcome(tier)) crew[tier] = { ...fallback }
  })
  // A new agent starts on the saved source; a source picked for the old agent is not carried to the new one.
  let lastTool = ''
  $effect(() => {
    const next = tool
    untrack(() => {
      if (lastTool && next !== lastTool) { explicitSource = false; source = '' }
      lastTool = next
    })
  })
  // A Cline selection opens on the saved default until the person picks another source for this run.
  $effect(() => {
    const saved = savedSource, currentTool = tool, currentExplicit = explicitSource, currentSource = source, currentTools = crewTools
    untrack(() => {
      if (currentTool === 'cline' && !currentExplicit && currentSource !== saved) source = saved
      for (const item of CREW_TIERS) {
        if (!currentTools.includes('cline')) continue
        const role = crew[item.tier]
        if (role.tool === 'cline' && !crewSourceExplicit[item.tier] && (role.source ?? '') !== saved) role.source = saved
      }
    })
  })
  $effect(() => {
    const agentId = machine?.agentId
    if (!agentId) return
    for (const id of new Set([tool, batchAgent, ...crewTools, ...spareTools, ...runTools])) {
      const slot = `${agentId}:${id}`
      if (!id || slot in offered) continue
      offered[slot] = 'reading'
      void machineModels(agentId, id, life.signal).then(found => { offered[slot] = found }).catch(() => { offered[slot] = null /* suggestions and Other still work */ })
    }
  })
  // Every session here is a chat, so the efforts are the agent's own thinking levels as this machine reports them.
  // A level this machine does not report is never carried: the controller starts the stage on the agent's default effort.
  const efforts = (id: string, model = '') => modelEfforts(reportedEfforts(id, machine?.capabilities), listOf(modelsFor(id)), model.trim(), true)
  // The billing source a role's model is chosen for: only where the machine carries one.
  const sourceOf = (one: { source?: string }) => machine?.capabilities?.acpProvider ? one.source ?? '' : ''
  // The effort a crew role asked for (saved, or typed) and the machine does not report: it is cleared above, and kept here so the plan can say so.
  let droppedEffort = $state<Record<string, string>>({})
  const edit = (tier: 'heavy' | 'standard' | 'light') => { chosenRoles[tier] = true; editedRoles[tier] = true; droppedEffort[tier] = ''; orderFrom[tier] = false }
  // A chosen level the agent no longer reports (another project's machine, or a crew role's own agent) goes back to the
  // agent's default, so what is shown is what the outcome will start with.
  // Nothing is cleared while the machine's capabilities are not known: a guess would only lose the person's choice.
  $effect(() => {
    if (!machine?.capabilities) return
    if (effort && !efforts(tool, model).includes(effort)) effort = ''
    for (const item of CREW_TIERS) {
      const role = crew[item.tier]
      if (role.effort && !efforts(role.tool, role.model).includes(role.effort)) { droppedEffort[item.tier] = role.effort; crew[item.tier] = { ...role, effort: '' } }
      for (const one of [backups[item.tier], ...more[item.tier]]) if (one.tool && one.effort && !efforts(one.tool, one.model).includes(one.effort)) one.effort = ''
    }
  })
  // What each tier will run on this machine, before the person approves: the saved crew's entry, what the machine reports
  // and its sign-ins (read once per machine when the plan opens; a failed read is a state, not an error).
  // The machine list is read again when the plan opens: the person may have taken a while, and a machine that went away
  // or lost an agent in the meantime must stop Approve now, not after the controller has refused each stage. While a
  // stage cannot start it is read every ten seconds, so a machine that comes back clears the block; no reads otherwise.
  const readMachines = () => void terminalFleet(life.signal).then(found => { if (!life.signal.aborted) { machines = found.machines; vms = found.vms } }).catch(() => { /* the list read before stands */ })
  $effect(() => { if (step === 'plan') readMachines() })
  $effect(() => {
    if (step !== 'plan' || (!launch.blocked && !vmBlocker)) return
    return visiblePoll(readMachines, 10_000)
  })
  let accounts = $state<Record<string, MachineAccounts | null>>({})
  const askedAccounts = new Set<string>()
  // A machine that is busy, or a request that failed, is asked once more a moment later, and not again.
  function askAccounts(id: string, again: boolean) {
    const retry = () => { if (again) setTimeout(() => { if (!life.signal.aborted) askAccounts(id, false) }, 3000) }
    void machineAccounts(id, life.signal).then(found => { accounts[id] = found; if (found.state === 'busy') retry() }).catch(() => { if (!life.signal.aborted) { accounts[id] = null; retry() } })
  }
  $effect(() => {
    const id = machine?.agentId
    if (step !== 'plan' || !id || askedAccounts.has(id)) return
    askedAccounts.add(id)
    askAccounts(id, true)
  })
  const savedFor = (tier: 'heavy' | 'standard' | 'light') => crewRead === 'failed' || crewRead === 'reading' ? undefined : crewRead === 'saved' && savedCrew?.[tier]?.tool ? savedCrew[tier] : null
  const modelsFor = (id: string): ModelsRead => { const read = machine ? offered[`${machine.agentId}:${id}`] : null; return read === undefined ? 'reading' : read }
  // A tier as the payload will carry it: the same dedupe and the same effort strip, so a row never lists a backup or an effort that is not sent.
  const sentFor = (tier: 'heavy' | 'standard' | 'light') => withReportedEfforts(stagePlan(['code'], crewSent, machine?.capabilities?.acpProvider === true, { tiers: { code: tier } }), machine?.capabilities ? efforts : null)[0]
  const tierReady = $derived.by(() => {
    const now = Date.now()
    return Object.fromEntries(CREW_TIERS.map(({ tier }) => {
      const one = sentFor(tier), asked = one.effort || (chosenRoles[tier] ? droppedEffort[tier] : '') || ''
      const spares = [one.backup, ...(one.moreBackups ?? [])].flatMap(spare => spare ? [{ tool: spare.tool, model: spare.model ?? '', effort: spare.effort ?? '', provider: spare.provider }] : [])
      return [tier, launchReadiness({ machine, tools, inVM: inVMs, efforts, models: modelsFor, accounts: machine ? accounts[machine.agentId] : undefined, now, member: { tool: one.tool, model: one.model, effort: asked, provider: one.provider }, spares, saved: savedFor(tier), edited: !!chosenRoles[tier], suggested: orderFrom[tier] })]
    })) as Record<'heavy' | 'standard' | 'light', ReturnType<typeof launchReadiness>>
  })
  // Skills shelf for per-stage skill customisation, loaded lazily when the person opens any stage customiser.
  let shelf = $state<PathwaySkill[] | null>(null), shelfFailed = $state(false), shelfLoading = false
  function loadShelf(retry = false) {
    if (shelfLoading || (shelf !== null && !retry)) return
    shelfLoading = true; shelfFailed = false
    void listGafferPathwaySkills(life.signal).then(found => { if (!life.signal.aborted) shelf = found }).catch(() => { if (!life.signal.aborted) shelfFailed = true }).finally(() => { shelfLoading = false })
  }
  // Which stage customisation editors are open, keyed by pipeline key + stage kind / index.
  let openEditors = $state<Record<string, boolean>>({})
  function toggleEditor(editorKey: string) {
    const next = !openEditors[editorKey]
    openEditors = { ...openEditors, [editorKey]: next }
    if (next) loadShelf()
  }
  // Per-stage custom worker readiness, computed identically to tier readiness but with no tier backups and source 'stage'.
  const workerReady = (worker: PlanStageWorker) => launchReadiness({
    machine, tools, inVM: inVMs, efforts, models: modelsFor,
    accounts: machine ? accounts[machine.agentId] : undefined,
    now: Date.now(),
    member: { tool: worker.tool, model: worker.model, effort: worker.effort ?? '', provider: worker.source },
    spares: [], saved: undefined, edited: true, origin: 'stage',
  })
  // With a pathway, what each stage of a pipeline runs on, taking any per-stage worker overrides into account.
  const crewKnown = $derived(crewRead === 'saved' || crewRead === 'empty')
  // The Verify stage a pipeline's criteria add is one of them. It is not the pathway's own, so it cannot be customised.
  const pathwayOf = (item: PlanSession) => withPathwayVerify(pathway!, cleanCriteria(item.criteria).length > 0)
  const criteriaAdded = (stage: { kind: string }) => stage.kind === 'verify' && !pathway?.stages.some(one => one.kind === 'verify')
  const pathwayRunsOf = (item: PlanSession) => !pathway ? [] : resolvePathwayRuns(pathwayOf(item), savedCrew, { tool, model, effort }, crewKnown, item.pathwayOverrides)
  const pathwayRuns = $derived(!pathway ? [] : resolvePathwayRuns(pathway, savedCrew, { tool, model, effort }, crewKnown))
  const pathwayRunsByPipeline = $derived(!pathway ? [] : sessions.map(item => pathwayRunsOf(item)))
  // The stages each pipeline sends under standard stages; the start's body is built from these.
  const sentStages = $derived(sessions.map(item => withReportedEfforts(stagePlan(withVerify(item.stages ?? DEFAULT_STAGES, cleanCriteria(item.criteria).length > 0), crewSent, machine?.capabilities?.acpProvider === true, item), machine?.capabilities ? efforts : null)))
  const agentsOf = (plan: { tool: string; backup?: { tool: string }; moreBackups?: { tool: string }[] }[]) => plan.flatMap(one => [one.tool, one.backup?.tool ?? '', ...(one.moreBackups ?? []).map(spare => spare.tool)]).filter(Boolean)
  // Every agent the start can use, as the controller counts them for folder trust and YOLO: the outcome's own agent, and the
  // first choice and backups of each stage it sends, so a tier no stage uses counts for nothing. A template's stages run on
  // the crew sent for their tiers.
  const stageTools = $derived([...new Set(pathway
    ? (pathwayRunsByPipeline.length ? pathwayRunsByPipeline.flatMap(runs => runs) : pathwayRuns).flatMap(run => [run.member.tool, ...run.spares.map(one => one.tool)])
    : template && tpl ? [...new Set(tpl.content.pipelines.flatMap(item => item.stages.map(stage => stage.tier)))].flatMap(tier => CREW_TIERS.some(one => one.tier === tier) ? agentsOf([sentFor(tier as 'heavy' | 'standard' | 'light')]) : [])
    : sentStages.flatMap(agentsOf))].filter(Boolean))
  const runTools = $derived([...new Set([tool, ...stageTools])])
  const pathwayReadinessByPipeline = $derived.by(() => {
    if (!pathway) return []
    const now = Date.now(), held = machine ? accounts[machine.agentId] : undefined
    return pathwayRunsByPipeline.map(runs => runs.map(run => launchReadiness({ machine, tools, inVM: inVMs, efforts, models: modelsFor, accounts: held, now, member: run.member, spares: run.spares, saved: run.tier ? savedFor(run.tier) : undefined, edited: run.origin === 'stage', origin: run.origin })))
  })
  const pathwayLaunch = $derived.by(() => {
    if (!pathway) return null
    const allRuns = pathwayRunsByPipeline.length ? pathwayRunsByPipeline.flatMap((runs, pi) => runs.map((run, at) => ({ run, readiness: pathwayReadinessByPipeline[pi][at] }))) : []
    const summary = launchSummary(allRuns.map(({ run, readiness }) => ({ stage: stageTitle(run.stage), crew: run.tier ? tierLabel(run.tier) : chatToolName(run.member.tool), readiness })))
    const first = summary.causes.find(cause => cause.level === 'blocked')
    const flatRuns = allRuns.map(entry => entry.run)
    const customBlocked = first && !first.machine ? flatRuns.find(run => run.origin === 'stage' && first.stages.includes(stageTitle(run.stage)) && !tools.includes(run.member.tool)) : undefined
    const away = first && !first.machine && !customBlocked ? flatRuns.find(run => run.origin === 'saved-crew' && first.stages.includes(stageTitle(run.stage)) && !tools.includes(run.member.tool)) : undefined
    const blocker = !first ? '' : first.machine ? first.text
      : customBlocked ? `${first.text} Change the custom stage agent below, or install it there.`
      : away ? missingCrewLine(tierLabel(away.tier!), chatToolName(away.member.tool), [...new Set(flatRuns.filter(run => run.tier === away.tier && run.origin === 'saved-crew').map(run => stageTitle(run.stage)))], machine?.host || 'this machine')
      : `${first.text} This pathway’s ${inWords(first.stages)} ${first.stages.length === 1 ? 'stage runs' : 'stages run'} on it. Install it there, or change the stage in the pathway.`
    return { ...summary, blocker }
  })
  // Every stage, and every part of a split stage, with the readiness of its custom worker or its tier.
  const launch = $derived(pathwayLaunch ?? launchSummary(sessions.flatMap(item => withVerify(item.stages ?? [], cleanCriteria(item.criteria).length > 0).flatMap(kind => {
    const split = stageParts(item, kind), stage = stageLabel(kind)
    if (split.length > 1) {
      return split.map(part => part.worker?.tool
        ? { stage, crew: chatToolName(part.worker.tool), readiness: workerReady(part.worker) }
        : { stage, crew: tierLabel(part.tier), readiness: tierReady[part.tier] })
    }
    const custom = item.workers?.[kind]
    if (custom?.tool) return [{ stage, crew: chatToolName(custom.tool), readiness: workerReady(custom) }]
    const tier = stageTier(kind, item).tier
    return [{ stage, crew: tierLabel(tier), readiness: tierReady[tier] }]
  }))))
  const unknownCrew = $derived(crewRead === 'failed' && (pathwayRunsByPipeline.length ? pathwayRunsByPipeline.some(runs => runs.some(run => run.origin === 'unknown-crew')) : pathwayRuns.some(run => run.origin === 'unknown-crew')) ? 'Your saved Factory crew could not be read, so reet cannot tell which agent this pathway’s stages run on. Nothing can start until the crew can be read.' : '')
  const approveBlocker = $derived(batchAgent ? 'Apply or cancel the proposed assignments before review.' : crewRead === 'reading' ? 'Reading your saved Factory crew…' : (adding && sessions.length > 0 && addOnYoloWhy(adding, yoloRule(projects.find(item => item.id === adding?.projectId)), yoloUnread ? undefined : yoloSetting?.allowed)) || ((template || (order && !adding)) && blocker) || (steering.length && !sessions.length ? (ticked.length ? '' : 'Tick at least one action to apply it, or go back.') : pathway ? planBlocker(sessions.map(item => ({ ...item, stages: undefined })), room) : planBlocker(sessions, room) || partsBlocker(sessions)) || unknownCrew || launch.blocker || vmBlocker || (template && gaps.length && !skipOk ? 'Tick “Start without these skills” to go on, or choose another version.' : '') || (!adding && runTools.includes('antigravity') && !trust ? `Google Antigravity starts only in a folder you trust. Tick the folder trust box below, or ${pathway ? 'change the stage in the pathway' : 'choose another agent'}.` : ''))
  // A machine that is only locked is waiting, not failing: the hold is said quietly.
  const waitOnly = $derived(!!approveBlocker && approveBlocker === launch.blocker && launch.waiting === launch.blocked)
  // Why the short sheet gives way to the full review: something there needs the person's choice, or what the sheet would
  // say could not be read. Once it has stepped aside the full review stays.
  const readFailed = $derived(!!machine && (accounts[machine.agentId] === null || runTools.some(id => offered[`${machine.agentId}:${id}`] === null)))
  const asideReason = $derived(step !== 'plan' || view !== 'sheet' ? ''
    : crewRead === 'failed' ? 'Your saved Factory crew could not be read, so the full plan is open. Check who does each stage before you approve.'
    : launch.blocked > launch.waiting ? `A stage cannot start on ${machine?.host || 'this machine'}, so the full plan is open to change who does it.`
    : !adding && runTools.includes('antigravity') ? 'Google Antigravity starts only in a folder you trust, so the full plan is open for you to decide.'
    : readFailed ? `What ${machine?.host || 'the machine'} can run could not all be read, so the full plan is open. Check Launch readiness before you approve.`
    : '')
  $effect(() => { const why = asideReason; if (why) untrack(() => { asideWhy = why; view = 'full'; void tick().then(() => asideLine?.focus()) }) })
  // Something the sheet cannot change holds Approve: the sheet says so, and Edit the plan is its primary action. A crew
  // still being read, or a machine waiting to be unlocked, only waits. The limits can be changed on the sheet, so they do not count.
  const sheetHeld = $derived(!!approveBlocker && !waitOnly && crewRead !== 'reading')
  // The sheet's limits, reports and trust are folded; limits that are not whole numbers in range open them, where they are fixed.
  let launchOpen = $state(false)
  $effect(() => { if (!limitsOk) launchOpen = true })
  // The status by Approve is one element for good, so that a blocker clearing is announced as well as one appearing.
  let blockerSeen = $state(false)
  $effect(() => { if (step !== 'plan') blockerSeen = false; else if (approveBlocker) blockerSeen = true })
  let crewEditor = $state<HTMLDetailsElement>()
  // Opens the crew editor and puts the person on the first affected tier's agent.
  async function chooseWho(crews: string[]) {
    if (!crewEditor) return
    crewEditor.open = true
    await tick()
    const agent = crewEditor.querySelector<HTMLSelectElement>(`select[aria-label="${crews[0]} agent"]`)
    // Scrolls the dialog's own body only: scrollIntoView would move the dialog frame too and cut off its title.
    const frame = agent?.closest('dialog')
    if (agent && frame) reveal(agent, frame)
    else agent?.scrollIntoView({ block: 'center' })
    agent?.focus({ preventScroll: true })
  }
  const yoloGates = $derived.by((): YoloGate[] => {
    const account = yoloSetting?.allowed === true
    const host = machine?.host || 'This machine'
    const rule = yoloRule(project ?? ghKnown)
    const without = [...new Set(runTools.filter(id => id && !CATALOGUE.find(agent => agent.id === id)?.yolo))].map(chatToolName)
    return [
      { label: 'Your account allows YOLO', ok: account, detail: account ? (yoloSetting?.changedBy ? `set by ${yoloSetting.changedBy}` : 'set by an owner') : yoloUnread ? 'Couldn’t read the account setting. Reload the page and try again.' : yoloSetting ? 'An owner or admin can allow YOLO for this account in Settings.' : 'Reading the account setting…' },
      ...(rule ? [{ label: `${(project ?? ghKnown)!.name} allows YOLO`, ok: false, detail: rule }] : []),
      { label: `${host} accepts YOLO sessions`, ok: !!machine?.capabilities?.yolo, detail: machine?.capabilities?.yolo ? (inVM ? 'reported by the machine; its microVMs follow its YOLO setting' : 'reported by the machine') : `${host} doesn’t accept YOLO sessions.` },
      { label: pathway ? 'Every agent this pathway uses has a YOLO option' : 'Every agent this start can use has a YOLO option', ok: !without.length, detail: without.length ? `${without.join(' and ')} has no option reet can use for that.` : runTools.filter(Boolean).length ? [...new Set(runTools.filter(Boolean))].map(chatToolName).join(', ') : 'No agent chosen' },
    ]
  })
  const launchesInWorktree = $derived(!!project?.isRepo && !!machine?.capabilities?.worktree)
  const latestChoice = $derived<LatestChoice>(latestOverride === null ? (startsFromLatest(project, { pullLatestByDefault: accountLatest }) ? 'github' : 'machine') : latestOverride ? 'github' : 'machine')
  const yoloWhy = $derived(yoloGates.find(gate => !gate.ok)?.detail ?? '')
  // YOLO is a run that goes to merged without the person, so it brings the other two choices with it; Ask me puts them back.
  let beforeYolo: { automation: boolean; autoMerge: boolean } | null = null
  function chooseYolo(on: boolean) {
    if (on && !beforeYolo) { beforeYolo = { automation, autoMerge }; automation = autoMerge = true }
    else if (!on && beforeYolo) { ({ automation, autoMerge } = beforeYolo); beforeYolo = null }
    yolo = on
  }
  const mayMerge = $derived(template ? !!tpl?.content.pipelines.some(item => item.stages.some(stage => stage.kind === 'merge')) : hasMerge)
  // On YOLO a template's start has its own merge choice; otherwise each pipeline keeps the one it was saved with.
  const templateMerge = $derived(template && yolo ? autoMerge : undefined)
  // The template's pipelines that merge by themselves, named beside Start rather than in the access paragraph.
  const merging = $derived(template && tpl ? mergeLine(tpl.content.pipelines.filter(item => item.stages.some(stage => stage.kind === 'merge') ? templateMerge ?? item.autoMerge : item.autoMerge).map(item => item.title)) : '')
  $effect(() => { if (yoloWhy) chooseYolo(false) })
  $effect(() => { void projectId; latestOverride = null })

  onMount(() => {
    const saved = readFloorDefaults(userId, BUILT_IN_GOAL_PROMPTS[0].text)
    maxReviews = saved.maxReviews; hours = saved.hours
    autoMerge = $gafferAutoMerge
    void getYoloSetting().then(found => { yoloSetting = found }).catch(() => { yoloSetting = { allowed: false }; yoloUnread = true })
    void getProfile().then(answer => { if (!life.signal.aborted) { savedSource = answer.profile.defaultClineSource ?? ''; accountLatest = answer.profile.pullLatestByDefault === true } }).catch(() => { /* Cline’s own choice */ })
    void listModelFavourites(life.signal).then(found => { favourites = found.favourites; agentEfforts = found.efforts ?? {} }).catch(() => { /* a helper only */ })
    // A plan that came back before the list is followed once the list is here, unless the person has chosen since.
    void listGafferPathways(life.signal).then(found => { pathways = found; if (!pathwayTouched && !pathwayId) pathwayId = suggested?.id ?? '' }).catch(() => { /* no pathways to offer */ })
    void Promise.all([getGafferSettings(life.signal), listFolderProjects(life.signal), terminalFleet(life.signal)]).then(([settings, folders, fleet]) => {
      provider = settings.available ? settings.providers.find(item => item.isDefault && item.enabled) ?? null : null
      projects = folders; machines = fleet.machines; vms = fleet.vms
      if (folders.some(item => item.id === wantedProject)) projectId = wantedProject
      else if (waited && folders.some(item => item.id === waited)) projectId = waited
      else if (folders.length === 1) projectId = folders[0].id
    }).catch(e => { if (!life.signal.aborted) loadError = e instanceof Error ? e.message : 'Projects and machines could not be read.' })
      .finally(() => { loading = false })
    if (initialTemplate) void readTemplate(initialTemplate.id, initialTemplate.version)
    return () => life.abort()
  })

  // Choosing the main source applies it to every stage that follows the main agent, unless a crew role has its own.
  function pickSource(next: string) {
    source = next; explicitSource = true
    for (const item of CREW_TIERS) {
      if (!followsOutcome(item.tier) || crew[item.tier].tool !== tool) continue
      crew[item.tier] = { ...crew[item.tier], source: next }
      crewSourceExplicit[item.tier] = true
    }
  }
  function pickCrewSource(role: keyof Crew, next: string) {
    chosenRoles[role] = true; editedRoles[role] = true
    crew[role] = { ...crew[role], source: next }
    crewSourceExplicit[role] = true
  }

  async function ask() {
    if (planning || cloning || blocker || !provider) return
    if (!(await ensureProject(PLAN_STEPS)) || !project) return
    dropOrder()
    planning = true; planError = ''; reply = ''; planThread = []; declined = false
    const signal = planBegin()
    try {
      const plan = await planGafferOutcome(provider, { objective: objective.trim(), project: project.name, sessions: wanted }, signal, phase => { planPhase = phase })
      summary = plan.summary
      sessions = plan.sessions.map(item => ({ key: key(), title: item.title, prompt: item.prompt, stages: item.stages?.length ? orderStages([...new Set(item.stages.map(stage => stage.kind))]) : [...DEFAULT_STAGES], ...planRatings(item.stages) }))
      rememberDraft()
      followPlan(plan)
      view = 'sheet'; step = 'plan'; planPhase = ''
    } catch (e) { if (!signal.aborted) planError = e instanceof Error ? e.message : 'Gaffer could not plan this outcome.' }
    finally { planning = false; planDone() }
  }
  // Without a tool-capable model, or by choice, the person writes the plan; the rest of the flow is the same.
  async function writeOwn() {
    if (cloning || blocker) return
    if (!(await ensureProject())) return
    dropOrder()
    summary = ''; sessions = [{ key: key(), title: '', prompt: '', stages: [...DEFAULT_STAGES] }]; rememberDraft(); planError = ''; reply = ''; planThread = []; declined = false; followPlan(); step = 'plan'
  }
  // Opening the next step must not leave a phone at the bottom of the previous form.
  $effect(() => {
    if (page && (step === 'plan' || step === 'results')) window.scrollTo(0, 0)
  })
  // A pasted work order is read by the controller, which starts nothing and asks no model. Its problems are listed with
  // their lines; a clean one opens the plan review filled in: pipelines, stages, tiers, parts, criteria, crew, project and
  // pathway. Everything stays the person's to change before Approve.
  const orderBlocker = $derived(loading ? '' : !provider ? 'Choose a default Gaffer provider in Gaffer settings first.' : githubBlocker)
  async function readOrder() {
    if (reading || cloning || orderBlocker) return
    reading = true; orderProblems = []; planError = ''; planPhase = ''
    const text = objective
    // The server's own limit (gaffer.MaxWorkOrderBytes), said here rather than sent.
    if (new TextEncoder().encode(text).length > 65536) {
      orderProblems = [{ line: 0, text: 'The work order is over 64 KB. Shorten the briefs.' }]
      reading = false; await tick(); problemList?.focus()
      return
    }
    // Pasted on an outcome, a work order with no continues: line continues that outcome; its problems keep the lines pasted.
    const sent = addTo && !continuesOf(text).line ? withContinues(text, addTo.id) : { text, back: (line: number) => line, crew: false }
    try {
      const answer = await checkWorkOrder(sent.text, life.signal)
      if (answer.problems.length || !answer.order) {
        orderProblems = answer.problems.length ? answer.problems.map(one => ({ ...one, line: one.line && sent.back(one.line) })) : [{ line: 0, text: 'The work order could not be read.' }]
        await tick(); problemList?.focus()
        return
      }
      const read = answer.order
      // The server has checked it is a running outcome of the person's; it is read for its project, agent and revision.
      const into = read.continues ? await getGafferOutcome(read.continues, life.signal) : null
      // Opened on an outcome, the dialog only ever adds to that outcome: anything else is refused and nothing opens.
      if (addTo) {
        const named = headerValue(text, 'project')
        const refused = into && into.id !== addTo.id ? { line: continuesOf(text).line, text: `This work order continues “${into.objective}”, not “${addTo.objective}”. Paste it on that outcome, or ask your agent for a work order that continues this one.` }
          : !into ? { line: 0, text: `This work order was not read as adding to “${addTo.objective}”, so nothing was opened. Ask your agent for a work order that continues this outcome.` }
          : read.project && answer.projectId !== addTo.projectId ? { line: named.line, text: `This work order is for “${read.project}”, and this outcome runs in “${addTo.projectName}”. Paste it into New Factory outcome to start it there, or ask your agent for one for this outcome.` }
          : null
        if (refused) {
          orderProblems = [refused]
          await tick(); problemList?.focus()
          return
        }
      }
      // A project the person does not have: the select is cleared and they choose; read again, their choice is used.
      if (!into && read.project && !answer.projectId && (unmatched !== read.project || (!project && !github))) {
        // The agent goes with the project, so its field says to choose a project rather than showing nothing.
        unmatched = read.project; projectId = ''; tool = ''; model = ''; effort = ''
        await tick(); projectSelect?.focus()
        return
      }
      if (!into && !answer.projectId && github && !(await ensureProject())) return
      // The checked pathway must be one this dialog holds, or the plan would fall back to the standard stages and start
      // different work from the order. The list is read again in case it failed or the pathway is newer than it.
      if (answer.pathwayId && !pathways.some(p => p.id === answer.pathwayId)) pathways = await listGafferPathways(life.signal)
      if (answer.pathwayId && !pathways.some(p => p.id === answer.pathwayId)) {
        orderProblems = [{ line: 0, text: 'The pathway this work order names could not be read, so nothing was opened. Try again.' }]
        await tick(); problemList?.focus()
        return
      }
      const rows = workOrderSessions(read, into?.sessions)
      // The pipeline it waits for went between the check and this read: it must not start at once instead.
      const lost = rows.findIndex((row, at) => read.sessions[at].after && !row.after)
      if (lost >= 0) {
        orderProblems = [{ line: 0, text: `“${rows[lost].title}” starts after “${read.sessions[lost].after}”, which is no longer in this outcome. Correct its after: line, or remove it.` }]
        await tick(); problemList?.focus()
        return
      }
      // Nothing is changed until every check has passed. Each read starts from the saved crew, so an earlier work
      // order's suggestion never outlives it. (The server refuses crew with a pathway, so the two never arrive together.)
      dropOrder()
      adding = into
      // Added stages are sent as the Factory's own Add pipelines sends them: each tier on the saved crew where this
      // machine runs it, else the outcome's own agent, model, the effort its stages on that agent were given, and its
      // Cline source. The dialog's crew starts the same way on the outcome's machine, so the readiness shown matches.
      if (into) {
        beforeAdding = { projectId, tool, model, effort, source, explicitSource }
        projectId = into.projectId; tool = into.tool; model = into.model ?? ''
        effort = into.sessions.flatMap(piece => piece.stages ?? []).find(stage => stage.tool === into.tool && stage.effort)?.effort ?? ''
        startCrew()
      }
      else if (answer.projectId) projectId = answer.projectId
      // With the person's own choice of project, the server's note that it found none is said in one quiet line instead.
      const named = !into && read.project && !answer.projectId ? read.project : ''
      const notes = [...(named ? answer.notes.filter(note => !/^(No project of yours|More than one project of yours)/.test(note)) : answer.notes), ...(sent.crew ? ['The work order’s crew: line is left out. This outcome’s crew was chosen when it started.'] : [])]
      order = { text, notes, crew: read.crew, ...(named ? { named } : {}) }
      unmatched = ''; closed = ''
      orderLine = workOrderSummary(read, pathways.find(p => p.id === answer.pathwayId)?.name ?? '')
      sheetLine = sheetSummary(read, answer.steering?.length ?? 0, pathways.find(p => p.id === answer.pathwayId)?.name ?? '')
      objective = read.objective
      suggestion = undefined; pathwayId = answer.pathwayId; pathwayTouched = !!answer.pathwayId
      summary = ''; reply = ''; planThread = []; declined = false
      sessions = rows
      rememberDraft()
      steering = (answer.steering ?? []).map(one => ({ ...one, on: true }))
      applied = null; asideWhy = ''; view = 'sheet'
      applyOrderCrew()
      step = 'plan'; remember(null); earlier = false
      // Set once the change of agent has settled, which resets the source.
      if (into?.provider) { await tick(); source = into.provider; explicitSource = true }
      await tick()
      // The sheet replaces a form the person may have scrolled, so it opens at its start rather than at that scroll.
      const first = asideWhy ? asideLine : summaryLine
      first?.closest('[data-shell-body]')?.scrollTo(0, 0)
      if (page) window.scrollTo(0, 0)
      first?.focus({ preventScroll: true })
    } catch (e) { if (!life.signal.aborted) planError = e instanceof Error ? e.message : 'The work order could not be read.' }
    finally { reading = false }
  }
  // Added pipelines go through the add request with the same stages a start sends; the outcome's own rules apply there.
  async function addToOutcome() {
    const into = adding
    if (busy || approveBlocker || !into) return
    busy = true; startError = ''
    try {
      // The outcome moves while the person reads: what is added is added to it as it now stands.
      const now = await getGafferOutcome(into.id, life.signal)
      const gone = now.archivedAt ? 'was archived' : now.state === 'stopped' ? 'was stopped' : outcomeFinished(now) ? 'has finished' : ''
      if (gone) {
        closed = `This outcome ${gone}, so nothing was added. Ask your agent for a work order without the continues line to start a new outcome.`
        await tick(); errorLine?.focus()
        return
      }
      const added = () => sessions.map((item, at) => {
        const overrides = pathway ? pathwayStageOverridesPayload(item.pathwayOverrides, pathway, machine?.capabilities?.acpProvider === true, machine?.capabilities ? efforts : null) : undefined
        const after = afterTitle(sessions, at, adding?.sessions)
        return { title: item.title.trim(), prompt: cleanPrompt(item.prompt), ...(after ? { after } : {}), ...(cleanCriteria(item.criteria).length ? { criteria: cleanCriteria(item.criteria) } : {}), ...(pathway ? (overrides ? { stageOverrides: overrides } : {}) : { stages: sentStages[at] }) }
      })
      if (ticked.length) { await applySteering(now, added()); return }
      const mine = added(), grown = await addGafferPipelines(now, mine, life.signal, pathway?.id)
      // By its title, which no other pipeline of an outcome has: somebody else may have added one in the same moment.
      onopen(grown, grown.sessions.find(item => item.title === mine[0].title)!.key, '')
    } catch (e) {
      if (life.signal.aborted) return
      startError = e instanceof ApiError && e.status === 409 ? `${e.message} Nothing was added.` : e instanceof Error ? e.message : 'The pipelines were not added. Nothing was started.'
      await tick(); errorLine?.focus()
    }
    finally { busy = false }
  }
  // The ticked Tell and Send back actions, then the pipelines, through the calls the Factory page's own buttons make: send
  // backs first, then tells, then the add. Each carries the stage in hand the person was shown, so a pipeline that has
  // moved on since is refused by the server and said so here. One that fails does not stop the others.
  async function applySteering(now: GafferOutcome, pipelines: Parameters<typeof addGafferPipelines>[1]) {
    const rows: { label: string; ok: boolean; unsure?: boolean; said: string }[] = []
    const why = (e: unknown, fallback: string) => e instanceof Error && e.message ? e.message : fallback
    for (const one of steerOrder(ticked)) {
      const seen = { stageInHand: one.stageInHand, ...(one.stageIndex !== undefined ? { stageIndex: one.stageIndex } : {}), ...(one.heldMerge ? { heldMerge: one.heldMerge } : {}) }
      const label = steerLabel(one)
      try {
        if (one.kind === 'sendBack') {
          await sendGafferPipelineBack(now, one.pipelineKey, one.stage, one.text, life.signal, seen)
          rows.push({ label, ok: true, said: `The controller is starting the ${stageInSentence(one.stage)} stage again, with your reason.` })
        } else {
          const sent = await tellGafferPipelineAgent(now, one.pipelineKey, newRequestId(), one.text, life.signal, seen)
          const ok = ['sent', 'queued', 'sending'].includes(sent.message.state)
          rows.push({ label, ok, said: ok ? 'The agent has it for its next turn.' : `It was not delivered: ${sent.message.note || sent.message.state}.` })
        }
      } catch (e) {
        if (life.signal.aborted) return
        // A request lost on the way may still have arrived: that is said, not reported as not done.
        rows.push(mayHaveArrived(e) ? { label, ok: false, unsure: true, said: `${why(e, 'The answer did not come back.')} It may have arrived. Look at the pipeline on the Factory page before you try again.` } : { label, ok: false, said: why(e, 'It was not applied.') })
      }
    }
    if (pipelines.length) {
      const label = pipelines.length === 1 ? `Add “${pipelines[0].title}”` : `Add ${pipelines.length} pipelines`
      try {
        // A send back moves the outcome's revision, so the add goes to the outcome as it now stands.
        record = await addGafferPipelines(rows.some(row => row.ok) ? await getGafferOutcome(now.id, life.signal) : now, pipelines, life.signal, pathway?.id)
        rows.push({ label, ok: true, said: pipelines.length === 1 ? 'The controller is starting it.' : 'The controller is starting them.' })
        watch(record.id)
      } catch (e) {
        if (life.signal.aborted) return
        rows.push({ label, ok: false, said: why(e, 'The pipelines were not added. Nothing was started.') })
      }
    }
    applied = rows; step = 'results'
    // Something was applied, or may have been: Back must not offer the same words again.
    if (rows.some(row => row.ok || row.unsure)) dropForm()
    await onstarted()
    await tick(); appliedBox?.focus()
  }
  const actionCount = (n: number) => `${n} ${n === 1 ? 'action' : 'actions'}`
  const addLabel = $derived(busy ? (ticked.length ? 'Applying…' : 'Adding…') : !sessions.length ? `Approve ${actionCount(ticked.length)}` : ticked.length ? `Approve ${actionCount(ticked.length)} and add` : 'Approve and add')
  const startLabel = $derived(busy ? 'Saving the plan…' : `Approve and start ${sessions.length} ${sessions.length === 1 ? 'pipeline' : 'pipelines'}`)
  // Edit the plan opens the full review on everything as read. There is no way back to the sheet from there.
  async function editPlan() { view = 'full'; asideWhy = ''; await tick(); summaryLine?.focus() }
  async function replyFromSheet() { view = 'full'; asideWhy = ''; await tick(); document.getElementById(`${formId}-reply`)?.focus() }
  let accessToggle = $state<HTMLButtonElement>()
  function closeAccess() {
    launchOpen = false
    accessToggle?.focus()
  }
  // Back from a work order's plan shows the work order as it was pasted.
  async function back() { if (order) objective = order.text; leaveAdding(); step = 'objective'; await tick(); objectiveBox?.focus() }
  // The prompt as it would be copied now. The crew list is read once per project from what the controller keeps (no
  // machine round trip); a failed read is null, and the prompt then tells the agent to leave crew out.
  $effect(() => {
    if (route === 'gaffer' || step !== 'objective' || loading) return
    const make = route === 'controller' ? controllerPrompt : outsideAgentPrompt
    const id = project?.id, ctx = { project: project?.name, pathways: pathways.filter(p => p.enabled).map(p => p.name), savedTiers: savedSettings.map(row => row.tier) }
    if (id && crewAsked?.id !== id) crewAsked = { id, options: getGafferCrewOptions(id, life.signal).catch(() => null) }
    const crew: Promise<CrewOptions | null | undefined> = id ? crewAsked!.options : Promise.resolve(undefined)
    let live = true
    promptText = ''
    promptMade = crew.then(options => make(location.origin, { ...ctx, crew: options }))
    void promptMade.then(text => { if (live) promptText = text })
    return () => { live = false }
  })
  async function copyOutsidePrompt() {
    const id = project?.id ?? '', wanted = task, done = await copyLater(promptMade.then(base => withTask(base, wanted)))
    copyFailed = !done.ok
    if (done.ok) { copiedText = done.text; if (route === 'agent') remember(id) }
    else { await tick(); promptBox?.selectPrompt() }
  }
  // A reply is sent back to Gaffer with the proposal it answers, and the revised plan replaces the rows. The person's
  // words stay in the review as part of the exchange; nothing is saved or started until the existing approve action.
  async function sendReply() {
    if (planning || !provider || !project || replyBlocker(reply)) return
    const text = reply.trim()
    const thread: PlanTurn[] = planThread.length ? planThread : summary ? [{ from: 'gaffer', text: summary }] : []
    planThread = [...thread, { from: 'you', text }]
    planning = true; planError = ''; reply = ''; planSteps = PLAN_STEPS
    const signal = planBegin()
    try {
      const plan = await planGafferOutcome(provider, { objective: objective.trim(), project: project.name, sessions: wanted, reply: text, previous: previousPlan(summary, sessions) }, signal, phase => { planPhase = phase })
      summary = plan.summary
      // Criteria the person typed are theirs, not Gaffer's: they stay with the pipeline of the same title, else the one in the same place.
      const typed = sessions.map(old => ({ title: old.title.trim(), criteria: old.criteria }))
      sessions = carryAfter(sessions, plan.sessions.map((item, at) => ({ key: key(), title: item.title, prompt: item.prompt, stages: item.stages?.length ? orderStages([...new Set(item.stages.map(stage => stage.kind))]) : [...DEFAULT_STAGES], ...planRatings(item.stages), ...carryCriteria(typed, item.title, at) })))
      planThread = [...planThread, { from: 'gaffer', text: plan.summary }]
      // A reply's plan rarely repeats the pathway (the model is not told which it suggested): naming none changes nothing.
      rememberDraft()
      if (plan.pathway) followPlan(plan)
      declined = false; planPhase = ''
    } catch (e) {
      planThread = planThread.slice(0, -1)
      reply = text
      if (!signal.aborted) planError = e instanceof Error ? e.message : 'Gaffer could not answer your reply.'
    } finally { planning = false; planDone() }
  }
  let batchToolbar = $state<HTMLDivElement>()
  let originalDraft = $state(''), previousDraft = $state(''), editedDraft = $state('')
  let changeNote = $state('')
  const pipelineSnapshot = $derived(JSON.stringify(sessions))
  function rememberDraft() {
    originalDraft = JSON.stringify(sessions)
    previousDraft = editedDraft = changeNote = batchAgent = ''
  }
  function changeDraft(edit: () => void, note = 'Assignment updated.') {
    previousDraft = JSON.stringify(sessions)
    edit()
    editedDraft = JSON.stringify(sessions)
    changeNote = note
  }
  function restoreDraft(snapshot: string) {
    sessions = JSON.parse(snapshot)
    openEditors = {}
    batchAgent = ''
  }

  // Keep the preview and the launch list in the same order, including individual split parts.
  const batchRows = $derived(sessions.flatMap((item, index) => {
    const prefix = sessions.length > 1 ? (index + 1) + ' · ' + item.title + ' / ' : ''
    if (pathway) {
      const id = pathway.id
      return pathwayRunsByPipeline[index].flatMap((run, at) => {
        if (criteriaAdded(run.stage)) return []
        const key = pathwayStageKey(id, run.stage)
        return [{
          id: item.key + ':pw:' + key, name: prefix + stageTitle(run.stage),
          tier: run.tier ? tierLabel(run.tier) : '', ready: pathwayReadinessByPipeline[index][at],
          apply: (worker: PlanStageWorker) => { item.pathwayOverrides = withPathwayOverride(item.pathwayOverrides, key, { worker }) },
        }]
      })
    }
    return sentStages[index].map(({ kind, tier }, at) => {
      const parts = stageParts(item, kind)
      const partAt = parts.length > 1 ? at - sentStages[index].findIndex(one => one.kind === kind) : -1
      const part = parts[partAt]
      const current = part ? part.worker : item.workers?.[kind]
      return {
        id: item.key + ':' + kind + ':' + partAt, name: prefix + stageLabel(kind) + (part ? ' · ' + part.title : ''),
        tier: tierLabel(tier), ready: current?.tool ? workerReady(current) : tierReady[tier],
        apply: (worker: PlanStageWorker) => {
          if (part) item.parts = withPart(item, kind, partAt, { worker })
          else item.workers = withStageWorker(item, kind, worker)
        },
      }
    })
  }))
  function applyBatch(ids: string[], worker: PlanStageWorker) {
    const targets = batchRows.filter(row => ids.includes(row.id))
    changeDraft(() => { for (const row of targets) row.apply({ ...worker }) },
      targets.length === 1 ? 'Assignment updated.' : targets.length + ' assignments updated.')
    void tick().then(() => batchToolbar?.querySelector('button')?.focus())
  }
  const addSession = () => { sessions = [...sessions, { key: key(), title: '', prompt: '', stages: [...DEFAULT_STAGES] }] }
  const setTier = (item: PlanSession, kind: string, tier: string) => { const next = withTier(item, kind, tier); item.tiers = next.tiers; item.whys = next.whys }
  const toggleStage = (item: PlanSession, kind: string) => { const now = item.stages ?? []; item.stages = now.includes(kind) ? now.filter(k => k !== kind) : orderStages([...now, kind]) }
  const removeSession = (id: string) => { sessions = sessions.filter(item => item.key !== id) }
  // The controller owns the start from here. This only reads its record until every session has an answer.
  let watching: ReturnType<typeof setInterval> | undefined, polling = false
  function watch(id: string) {
    clearInterval(watching)
    watching = setInterval(() => {
      // One read at a time: a slow older answer must not land after a newer one and put the dialog back to Starting.
      if (document.hidden || polling) return
      polling = true
      void getGafferOutcome(id, life.signal).then(next => {
        record = next; watchError = ''
        if (next.state !== 'starting') { clearInterval(watching); void onstarted() }
      }).catch(e => { if (!life.signal.aborted) watchError = e instanceof Error ? e.message : 'The outcome could not be read.' }).finally(() => { polling = false })
    }, 1500)
  }
  // Uploads every selected image by itself. One that fails keeps the others:
  // what uploaded travels with the outcome, and the rest is named on the page that opens.
  async function uploadImages(): Promise<{ paths: string[]; failed: string[] } | null> {
    const host = project?.host
    if (!host) return null
    const results: { file: File; host: string; path: string }[] = []
    const failed: string[] = []
    for (const file of images) {
      // A path only means something on the machine it was uploaded to: after a
      // change of project the image is uploaded again rather than reused.
      const known = uploaded.find(item => item.file === file && item.host === host)
      if (known) { results.push(known); continue }
      imageUploading = true
      try {
        const next = await launchUpload(host, file, life.signal)
        const item = { file, host, path: next.path }
        uploaded = [...uploaded, item]
        results.push(item)
      } catch (e) {
        if (life.signal.aborted) return null
        failed.push(file.name)
      } finally { imageUploading = false }
    }
    if (images.length && !results.length) {
      imageError = images.length === 1 ? 'The image could not be uploaded.' : 'The images could not be uploaded.'
      return null
    }
    return { paths: results.map(item => item.path), failed }
  }
  /** The plan as the create route and the plan step's skills check both read it. */
  function planBody(imagePaths: string[] = []): Omit<GafferOutcomeInput, 'requestId'> {
    return {
      objective: objective.trim(), ...(pathway ? { pathway: pathway.id } : {}), projectId: project?.id ?? '', tool, model: model.trim(), ...(effort ? { effort } : {}), provider: sourceShown ? chosenSource : '', trust: trust && needsTrust, yolo: yolo && !yoloWhy, autoReport, automation, balanceBelow: balancePercent(balanceBelow), autoMerge: autoMerge && hasMerge, ...(yolo && !yoloWhy && autoMerge && hasMerge ? { yoloMerge: true as const } : {}), ...(inVM ? { eachInVm: true } : {}), maxReviews, hours, confirmed: true, ...(imagePaths.length ? { images: imagePaths } : {}),
      sessions: sessions.map((item, at) => {
        const overrides = pathway ? pathwayStageOverridesPayload(item.pathwayOverrides, pathway, machine?.capabilities?.acpProvider === true, machine?.capabilities ? efforts : null) : undefined
        const after = afterTitle(sessions, at, adding?.sessions)
        return { title: item.title.trim(), prompt: cleanPrompt(item.prompt), ...(after ? { after } : {}), ...(cleanCriteria(item.criteria).length ? { criteria: cleanCriteria(item.criteria) } : {}), ...(pathway ? (overrides ? { stageOverrides: overrides } : {}) : { stages: sentStages[at] }) }
      }),
      ...(latestOverride === null ? {} : { pullLatest: latestOverride ? 'yes' as const : 'no' as const }),
      ...(issue && project?.id === issue.projectId ? { issue: { repo: issue.repo, number: issue.number, title: issue.title, revision: issue.revision } } : {}),
    }
  }
  /** The body sent to POST /api/v2/gaffer/outcomes/check: uses the existing outcome's context when adding pipelines,
   *  so automatic skills (pins, tags and crew verify skills) resolve against that outcome's objective and project. */
  const checkBody = $derived.by((): Omit<GafferOutcomeInput, 'requestId'> => {
    const base = planBody()
    if (!adding) return base
    return {
      ...base,
      // The check reads these as a new outcome, which has none of the running pipelines one may start after.
      sessions: base.sessions.map(({ after: _, ...item }) => item),
      objective: adding.objective,
      projectId: adding.projectId,
      tool: adding.tool,
      model: adding.model ?? '',
      provider: adding.provider ?? '',
      trust: !!adding.trust,
      yolo: !!adding.yolo,
      ...(adding.eachInVm ? { eachInVm: true } : {}),
      maxReviews: adding.maxReviews,
      hours: adding.hours,
      autoMerge: false,
      autoReport: !!adding.autoReport,
      automation: !!adding.automation,
    }
  })
  const canCheckPlanSkills = $derived(step === 'plan' && !template && !approveBlocker && !closed && !!provider && sessions.length > 0 && (adding ? !!adding.projectId && !!adding.tool : limitsOk && !!project && !!tool))
  const plannedKey = $derived(canCheckPlanSkills ? JSON.stringify(checkBody) : '')
  let planSkills = $state<GafferPlanSkills | null>(null)
  // The plan planSkills answered: what a stage starts on is shown only from a check of the plan on screen.
  let planSkillsFor = $state('')
  let planSkillsReading = $state(false)
  let planSkillsFailed = $state(false)
  const stageRows = (index: number) => (pathway ? pathwayRunsByPipeline[index] : sentStages[index]) ?? []
  /** What one stage starts on, as the plan check answered for the plan on screen. */
  const checkedOn = (item: PlanSession, index: number, at: number) => {
    const entry = stageRows(index)[at], run = 'member' in entry ? entry : null, kind = 'kind' in entry ? entry.kind : ''
    const parts = stageParts(item, kind), part = parts.length > 1 ? parts[at - sentStages[index].findIndex(one => one.kind === kind)] : undefined
    const name = !run ? kind : run.stage.kind === 'custom' && run.stage.name ? run.stage.name : run.stage.kind
    return startsOn('member' in entry ? entry.member : entry, planSkillsFor === plannedKey ? checkedStage(planSkills, index, name, part?.title.trim(), at) : undefined)
  }
  $effect(() => {
    if (!canCheckPlanSkills) { planSkills = null; planSkillsReading = false; planSkillsFailed = false; return }
    const sent = checkBody, mine = plannedKey
    const abort = new AbortController()
    planSkillsReading = true; planSkillsFailed = false
    const timer = setTimeout(async () => {
      try {
        const out = await checkGafferOutcome(sent, abort.signal)
        if (!abort.signal.aborted && mine === plannedKey) { planSkills = out; planSkillsFor = mine; planSkillsFailed = false }
      } catch {
        if (!abort.signal.aborted) { planSkills = null; planSkillsFailed = true }
      } finally {
        if (!abort.signal.aborted) planSkillsReading = false
      }
    }, 650)
    return () => { clearTimeout(timer); abort.abort() }
  })
  // Effective skills shown inline for one stage (or split stage part): explicit choice first, then the server's plan check,
  // then the pathway's own saved skill list so pathway skills appear immediately while the check is still in flight.
  function stageSkillsView(pipelineIndex: number, stageKeyOrName: string, explicit: string[] | undefined, part?: string, pathwayStage?: { skills?: string[]; skillNames?: Record<string, string> }, stageIndex?: number): { list: { id: string; name: string }[]; custom: boolean; reading: boolean; unknown: boolean } {
    const resolved = matchedStageSkills(planSkills, pipelineIndex, stageKeyOrName, part, stageIndex)
    if (explicit !== undefined) {
      return {
        list: explicit.map(id => ({ id, name: shelf?.find(s => s.id === id)?.name ?? pathwayStage?.skillNames?.[id] ?? resolved.find(s => s.id === id)?.name ?? id })),
        custom: true,
        reading: false,
        unknown: false,
      }
    }
    if (planSkills) return { list: resolved, custom: false, reading: false, unknown: false }
    if (pathwayStage?.skills?.length) {
      return {
        list: pathwayStage.skills.map(id => ({ id, name: pathwayStage.skillNames?.[id] ?? shelf?.find(s => s.id === id)?.name ?? id })),
        custom: false,
        reading: false,
        unknown: false,
      }
    }
    return { list: [], custom: false, reading: planSkillsReading && !planSkills, unknown: planSkillsFailed }
  }
  const tierSummary = (tier: CrewTier) => {
    const m = crew[tier]
    return `${tierLabel(tier)} tier · ${m.tool ? chatToolName(m.tool) : 'No agent'}${m.model.trim() ? ` · ${m.model.trim()}` : ''}${m.effort ? ` · ${effortWord(m.effort)} effort` : ''}`
  }
  const pathwayDefaultSummary = (run: { tier: CrewTier | null; member: { tool: string; model: string; effort: string } }) =>
    `${run.tier ? `${tierLabel(run.tier)} tier` : 'Pathway agent'} · ${run.member.tool ? chatToolName(run.member.tool) : 'No agent'}${run.member.model ? ` · ${run.member.model}` : ''}${run.member.effort ? ` · ${effortWord(run.member.effort)} effort` : ''}`
  async function approve() {
    if (busy || approveBlocker || !limitsOk || !provider || !project || !tool) return
    busy = true; startError = ''; imageError = ''
    const upload = await uploadImages()
    if (upload === null) { busy = false; return }
    writeFloorDefaults(userId, { ...readFloorDefaults(userId, BUILT_IN_GOAL_PROMPTS[0].text), maxReviews, hours })
    const body = planBody(upload.paths)
    try {
      const requestId = managerId ? revision.slice(0, 32) : createIds.idFor(JSON.stringify(body))
      if (managerId) body.managerReview = { connection: managerId, nonce: managerNonce, revision }
      const started = await createGafferOutcome({ ...body, requestId }, life.signal)
      createIds.clear()
      if (!managerId) {
        openStarted(started, upload.failed.length ? `${upload.failed.join(', ')} could not be uploaded; ${upload.paths.length === 1 ? 'the other image was' : `the other ${upload.paths.length} images were`} attached.` : '')
        return
      }
      record = started; step = 'results'
      dropForm()
      watch(record.id)
      await onstarted()
    } catch (e) {
      if (life.signal.aborted) return
      if (!mayHaveArrived(e)) createIds.clear()
      startError = e instanceof Error ? e.message + (mayHaveArrived(e) ? ' It may not have arrived. Trying again is safe: it starts once.' : '') : 'The outcome was not saved. Nothing was started.'
    } finally { busy = false }
  }
  async function startFromTemplate() {
    const one = tpl
    if (busy || approveBlocker || !provider || !project || !tool || !one || (gaps.length && !skipOk)) return
    busy = true; startError = ''
    const skipped = skippedKeys(gaps)
    // The crew is sent tier by tier exactly as the readiness above reads it, so what is shown is what starts.
    const crewChosen = { light: tierCrew(sentFor('light')), standard: tierCrew(sentFor('standard')), heavy: tierCrew(sentFor('heavy')) }
    const body: Omit<TemplateLaunchInput, 'requestId'> = { version: one.version, projectId: project.id, tool, model: model.trim(), ...(effort ? { effort } : {}), provider: sourceShown ? chosenSource : '', trust: trust && needsTrust, yolo: yolo && !yoloWhy, autoReport, automation, balanceBelow: balancePercent(balanceBelow), ...(templateMerge === undefined ? {} : { autoMerge: templateMerge }), ...(templateMerge && !yoloWhy ? { yoloMerge: true as const } : {}), crew: crewChosen, confirmed: true, ...(skipped.length ? { skippedSkills: skipped } : {}), ...(latestOverride === null ? {} : { pullLatest: latestOverride ? 'yes' as const : 'no' as const }) }
    try {
      const started = await launchGafferTemplate(one.id, { ...body, requestId: launchIds.idFor(JSON.stringify(body)) }, life.signal)
      launchIds.clear(); openStarted(started)
    } catch (e) {
      if (life.signal.aborted) return
      const code = e instanceof ApiError ? e.code : ''
      if (!mayHaveArrived(e)) launchIds.clear()
      // The skills changed since they were shown: the refusal carries them as they are now. Every other choice stays.
      if (code === 'template_skills_changed') {
        const now = refusedGaps(e instanceof ApiError ? e.body : undefined)
        if (now && tpl) { tpl = { ...tpl, skillGaps: now }; skipOk = false } else await readTemplate(one.id, one.version)
        startError = 'The approved skills changed while you were looking. The plan above now shows the current list. Check it and start again.'
      }
      else startError = e instanceof Error && e.message ? conflictWords(code, e.message) + (mayHaveArrived(e) ? ' It may not have arrived. Trying again is safe: it starts once.' : '') : 'The outcome was not started. Nothing was started.'
    } finally { busy = false }
  }
  async function stop() {
    if (!record || busy) return
    busy = true
    try { record = await stopGafferOutcome(record, life.signal); watchError = '' }
    catch (e) { if (!life.signal.aborted) watchError = e instanceof Error ? e.message : 'The outcome was not stopped.' }
    finally { busy = false }
  }
  onMount(() => () => clearInterval(watching))
  // Opened on an outcome to paste a work order: the box takes the focus as soon as it is there.
  let boxFocused = false
  $effect(() => { if (addTo && objectiveBox && !boxFocused) { boxFocused = true; objectiveBox.focus() } })
  // Only the browser owner selects a controller.
  let managerId = $state(0), managerIssue = $state(''), revision = $state('')
  const manager = $derived(managers.find(c => c.id === managerId))
  const managerNonce = newRequestId()
  const managerConflict = $derived(yolo || automation || autoReport || (autoMerge && hasMerge) || (trust && needsTrust) || images.length > 0)
  const managerBlocked = $derived(!!managerId && (!manager || !revision || managerConflict))
  $effect(() => {
    if (!confirming || !managerId || managerConflict) return
    const abort = new AbortController()
    const input = { ...planBody(), managerReview: { connection: managerId, nonce: managerNonce } }
    revision = ''; managerIssue = ''
    checkGafferOutcome(input, abort.signal).then(answer => {
      if (abort.signal.aborted) return
      if (answer.reviewRevision && /^[a-f0-9]{64}$/.test(answer.reviewRevision)) revision = answer.reviewRevision
      else managerIssue = 'This server cannot verify the handoff. Go back or choose local control.'
    }, error => { if (!abort.signal.aborted) managerIssue = error instanceof Error ? error.message : 'The handoff could not be checked.' })
    return () => abort.abort()
  })
  let confirming = $state(false)
  let reviewHeading = $state<HTMLElement>()
  let returnButton: HTMLButtonElement | null = null
  let returnScroll = 0
  const phase = $derived(step === 'results' ? 'results' : confirming ? 'confirm' : step)
  const reviewLabel = $derived(`Review ${sessions.length} ${sessions.length === 1 ? 'pipeline' : 'pipelines'}`)
  $effect(() => { if (step !== 'objective') paused = undefined })
  async function review(event: MouseEvent) {
    returnButton = event.currentTarget as HTMLButtonElement
    returnScroll = page ? window.scrollY : returnButton.closest('[data-shell-body]')?.scrollTop ?? 0
    managerId = 0; revision = ''; managerIssue = ''
    confirming = true
    readMachines()
    await tick()
    reviewHeading?.closest('[data-shell-body]')?.scrollTo(0, 0)
    reviewHeading?.focus({ preventScroll: true })
    if (page) window.scrollTo(0, 0)
  }
  async function editAgain() {
    if (busy) return
    confirming = false
    managerId = 0
    await tick()
    if (page) window.scrollTo(0, returnScroll)
    else returnButton?.closest('[data-shell-body]')?.scrollTo(0, returnScroll)
    returnButton?.focus({ preventScroll: true })
  }
  // The page opens on the first pipeline, and this form is gone: there is no plan to go back to.
  let opened = false
  function openStarted(started: GafferOutcome, problem = '') { opened = true; onopen(started, started.sessions[0].key, problem) }
  async function launchReviewed() {
    if (!confirming || busy || approveBlocker || managerBlocked) return
    if (template) await startFromTemplate()
    else await approve()
    if (opened || (managerId && !record)) return
    await editAgain()
  }
  let paused = $state<{ text: string; objective: string; project: string; route: string; scroll: number }>()
  function returnToSource() {
    if (adding || addTo || template || declined || !sessions.length) { void back(); return }
    paused = { text: order?.text ?? objective, objective, project: projectId, route, scroll: page ? window.scrollY : draft?.closest('[data-shell-body]')?.scrollTop ?? 0 }
    void back()
  }
  let draft = $state<HTMLDivElement>()
  const canResume = $derived(paused && paused.text === objective && paused.project === projectId && paused.route === route)
  async function resumeDraft() {
    if (!paused || !canResume || reading || planning) return
    const saved = paused
    objective = saved.objective
    paused = undefined
    step = 'plan'
    await tick()
    if (page) window.scrollTo(0, saved.scroll)
    else draft?.closest('[data-shell-body]')?.scrollTo(0, saved.scroll)
    draft?.querySelector<HTMLElement>('button:not(:disabled),input:not(:disabled)')?.focus({ preventScroll: true })
  }
  function allowExit() {
    return !page || step === 'results' || busy || (!paused && step !== 'plan') ||
      window.confirm('Discard this pipeline draft? Your saved crew and the original work order will stay unchanged.')
  }
  function closeWizard() { if (allowExit()) onclose(step !== 'results') }
  function warnOnLeave(event: BeforeUnloadEvent) {
    // The words are kept nowhere but here, the outcome's or the task's, so a reload asks before it loses them, unless they are
    // an issue's own as it was opened.
    const written = [objective, task].some(words => words.trim() && !(issue && words === initialObjective)) || images.length > 0
    if (page && !busy && (step === 'plan' || paused || step === 'objective' && written)) {
      event.preventDefault()
      event.returnValue = true
    }
  }
  let handoffCopied = $state(false)
  let handoffBox = $state<HTMLTextAreaElement>()
  async function copyHandoff() {
    if (!handoffBox) return
    const result = await copyLater(Promise.resolve(handoffBox.value))
    handoffCopied = result.ok
    if (!result.ok) { handoffBox?.focus(); handoffBox?.select() }
  }
  export function keepDraft() {
    if (picking) { picking = false; return true }
    if (busy || planning || reading) return true
    if (confirming) { void editAgain(); return true }
    if (step === 'plan' && !template && !adding && !addTo) { returnToSource(); return true }
    return !allowExit()
  }
  function escape(event: KeyboardEvent) {
    if (picking || !page || event.key !== 'Escape' || event.defaultPrevented || document.querySelector('dialog:modal')) return
    event.preventDefault()
    if (launchOpen && !confirming && view === 'sheet') closeAccess()
    else if (confirming) void editAgain()
    else closeWizard()
  }
</script>

<svelte:window onkeydown={escape} onbeforeunload={warnOnLeave}/>
{#snippet progress()}
    <ol class="steps" aria-label="Steps">
      {#each [['objective', template ? 'Template' : addTo || (step === 'objective' ? bring : !!order) ? 'Work order' : 'Outcome'],['plan','Pipeline'],[adding || addTo || step === 'results' ? 'results' : 'confirm',step === 'results' ? applied && !record ? 'Done' : 'Started' : adding || addTo ? 'Apply' : 'Confirm']] as [id,name],index (id)}<li aria-current={phase===id?'step':undefined} class:done={['objective','plan','confirm','results'].indexOf(phase)>index}><span class="n">{index+1}</span>{name}</li>{/each}
    </ol>
{/snippet}
{#if picking}
  <Templates openId={pickingId} {timeZone} {dateFormat}
    onuse={(id, version) => { picking = false; pickingId = ''; void readTemplate(id, version) }}
    onclose={() => { picking = false; pickingId = '' }}/>
{:else if page}
  <LaunchPage escape={false} title={adding ? 'Add to an outcome' : 'New Factory outcome'} {progress} onback={() => { if (!keepDraft()) onclose(step !== 'results') }}>
    {@render workspace()}
  </LaunchPage>
{:else}
  <WorkspaceDialog wide title="Add to an outcome" onclose={closeWizard}>
    {@render progress()}
    {@render workspace()}
  </WorkspaceDialog>
{/if}

{#snippet workspace()}
  <div class="outcome">
    {#if step === 'plan'}
      <p class="control-mode" class:external={!!order} class:delegated={confirming && !!manager}>
        {#if adding}<strong>Existing outcome</strong> Current decisions and approvals apply.
        {:else}
          <strong>{confirming && manager ? 'MCP handoff · External contract' : order ? 'External contract' : template ? 'Template' : 'Gaffer plan'}</strong>
          {confirming && manager ? manager.name + ' will control this run via MCP.' : automation ? 'Gaffer decides when a stage stops.' : 'You decide when a stage stops.'}
        {/if}
      </p>
    {/if}
    {#if confirming && step === 'plan'}
      <div class="work-grid">
      <div class="work-main">
        <h3 tabindex="-1" bind:this={reviewHeading} class="review-heading">Confirm launch</h3>
        <p class="objective">{tpl?.content.objective || objective.trim()}</p>
        <p>{project?.name} · {machine?.host || project?.machine}</p>
        {#if order && managers.length && !template}
          <label>Who controls the outcome?
            <select disabled={busy} bind:value={managerId} onchange={() => { startError = ''; revision = ''; managerIssue = '' }}>
              <option value={0}>{automation ? 'Gaffer' : 'You'}</option>
              {#each managers as connection (connection.id)}<option value={connection.id}>{connection.name} · MCP #{connection.id}</option>{/each}
            </select>
          </label>
          {#if manager}
            <p>{manager.name} can direct stages and send work back. You can take control in Factory.</p>
            {#if managerConflict}<p class="warning">Choose Ask me, I decide and Wait for me on this page. Automatic reports, extra trust and attachments are turned off on the page before.</p>
            {:else if managerIssue || startError}<p role="alert" class="warning">{managerIssue || startError}</p>
            {:else}<p role="status">{revision ? 'Contract checked. Nothing has started.' : 'Checking the contract and connection…'}</p>{/if}
          {/if}
        {/if}
        {#if template && tpl}
          <TemplatePlan content={tpl.content} {gaps} diff={tplDiff} lines idPrefix={`${formId}-confirm-`} autoMerge={templateMerge}/>
        {:else}
          {#each sessions as item, index (item.key)}
            {@const after = afterTitle(sessions, index, adding?.sessions)}
            <section class="check-pipeline">
              <h4>{item.title}</h4>
              {#if after}<p class="hint">Starts after “{after}” is done.</p>{/if}
              <details open={sessions.length === 1 || stageRows(index).some((_, at) => checkedOn(item, index, at).changed)}><summary>Who does each stage</summary>{@render assignments(item, index, true)}</details>
              <details><summary>Brief and acceptance criteria</summary><p>{item.prompt}</p>
                <ul>{#each cleanCriteria(item.criteria) as criterion, at (at)}<li>{criterion}</li>{/each}</ul>
              </details>
            </section>
          {/each}
        {/if}
      </div>
      <aside class="work-side" aria-label="Launch readiness">
        <!-- Seen wrong here, they are put right here. The page before is still mounted, so these radios need names of their own. -->
        {#if !adding}{@render runChoices('confirm-')}{/if}
        <dl class="permissions">
          <div class="perm" data-tone={trust && needsTrust ? 'good' : undefined}><dt>Folder trust</dt><dd>{trust && needsTrust ? 'Trusted for this run' : 'No extra trust'}</dd></div>
          {#if adding}
            <div class="perm" data-tone={adding.yolo ? 'warn' : 'good'}><dt>Approvals</dt><dd>{adding.yolo ? 'YOLO · Agents can run commands and edit files without asking.' : 'Ask me'}</dd></div>
            <div class="perm" data-tone={autoMerge && hasMerge ? 'info' : undefined}><dt>Merging</dt><dd>{autoMerge && hasMerge ? 'Automatic when green' : 'No automatic merge'}</dd></div>
          {:else if template}<div class="perm" data-tone={merging ? 'info' : undefined}><dt>Merging</dt><dd>{merging || 'No automatic merge'}</dd></div>{/if}
          <div class="perm" data-tone={autoReport ? 'repo' : undefined}><dt>Reporting</dt><dd>{autoReport ? 'Automatic' : 'Manual'}</dd></div>
          {#if machine}<div class="perm runs" data-tone={inVM ? 'repo' : undefined}><dt>Runs on</dt><dd>{#if inVM}<span class="vm-badge" aria-hidden="true"><svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d={phasePath('vm')}/></svg></span>{/if}{inVM ? `Each pipeline runs in a reet microVM of its own on ${machine.host}, made when its first stage starts.` : `${machine.host} itself${vmChoice(machine, { repo: 'github', folder: false })?.offer ? '. Pipelines run in a microVM only if you choose that before Gaffer plans.' : ''}`}</dd></div>{/if}
          {#if !template}<div class="perm"><dt>Limits</dt><dd>{maxReviews} reviews · {hours} hours</dd></div>{/if}
        </dl>
        {@render readinessPanel()}
      </aside>
      </div>
      <div class="work-foot launch-foot">
        <div class="launch-actions">
        {#if approveBlocker}<p role="alert" class="warning">{approveBlocker}</p>{/if}
        {#if startError && !manager}<p role="alert" class="warning">{startError}</p>{/if}
        <button type="button" class="btn primary" disabled={busy || !!approveBlocker || managerBlocked || (!template && !limitsOk)} onclick={launchReviewed}>{template ? busy ? 'Starting…' : 'Start template' : manager && !busy ? 'Approve and hand over to ' + manager.name : startLabel}</button>
        <button type="button" class="btn quiet" disabled={busy} onclick={editAgain}>Back to pipeline</button>
        </div>
      </div>
    {/if}
    <div class="draft" bind:this={draft} hidden={confirming && step === 'plan'}>
    {#if step === 'objective'}
      {#if canResume}<div class="actions"><button type="button" class="btn" disabled={planning || reading} onclick={resumeDraft}>Resume pipeline edits</button></div>{/if}
      {#if addTo}<p>Paste the work order your agent wrote for “{addTo.objective}”. reet reads it itself and shows what it would do. Nothing changes until you approve.</p>
      {:else}<div class="route" role="radiogroup" aria-label="How to start">
        {#each ROUTES as way (way.id)}<div class="route-way" class:on={route === way.id}>
          <label><input type="radio" name={`${formId}-route`} checked={route === way.id} disabled={planning || reading || cloning} aria-describedby={`${formId}-route-${way.id}`} onchange={() => setRoute(way.id)}/>{way.name}</label>
          <p class="hint" id={`${formId}-route-${way.id}`}>{way.line}</p>
        </div>{/each}
      </div>
      {/if}
      {#if loading}<p role="status">Reading your projects…</p>
      {:else if loadError}<p class="warning" role="alert">{loadError}</p>
      {:else}
        <form onsubmit={event => { event.preventDefault(); if (pastedOrder) void readOrder(); else if (!addTo && !bring && route !== 'controller') void ask() }}>
          {#if addTo}
            {@render box('Work order', '---\nreet: work-order/1\n…')}
            <p class="order-line" role="status"><strong>{objective.trim() && !pastedOrder ? 'This is not a work order. It starts with a --- line, then reet: work-order/1.' : workOrderKind(objective, addTo)}</strong></p>
            {#if orderBlocker}<p class="warning" role="status">{orderBlocker}{#if !provider}{' '}<a href="/account/gaffer">Open Gaffer settings</a>{/if}</p>{/if}
            {#if planError}<p class="warning" role="alert">{planError}</p>{/if}
            <div class="launch-actions foot-actions"><button class="btn primary" type="submit" disabled={reading || !pastedOrder || !!orderBlocker}>{reading ? 'Reading the work order…' : 'Read the work order'}</button></div>
          {:else}
          <div class="compose">
          <div class="composer">
            {#if route === 'gaffer'}
              <div class="objective-field">
                {@render box('Outcome', 'Ship CSV export for billing: an API endpoint, a button on the billing page, and tests.', true)}
                {#if issue}<p class="hint issue-line">{#if !project || project.id === issue.projectId}Started from <a href={issueUrl(issue.repo, issue.number)} target="_blank" rel="noopener">issue #{issue.number}<span class="sr-only"> (opens GitHub in a new tab)</span></a>.{:else}This outcome will not be linked to issue #{issue.number}: another project is chosen.{/if}{#if issue.shortened}{' '}The issue is longer than an outcome can hold, so its text was shortened. The whole of it is on GitHub.{/if}</p>{/if}
                <ImageAttachment bind:files={images} max={MAX_ATTACHMENTS} label="Attach an image to the outcome" disabled={planning} busy={imageUploading} error={imageError} />
              </div>
            {:else}
              <h2>{route === 'agent' ? '1 · Prepare your agent’s prompt' : 'Hand over to your agent'}</h2>
              {@render where('project')}{@render repo()}
              <AgentPrompt bind:this={promptBox} bind:task prompt={shownPrompt} controller={route === 'controller'}
                copied={!!copiedText || (route === 'agent' && earlier)} feedback={copyLine} failed={copyFailed}
                local={localOrigin} oncopy={copyOutsidePrompt} onmonitor={() => onclose()}/>
              {#if route === 'agent'}
                <h2>2 · Import the work order</h2>
                {@render box('Paste the work order your agent writes', '---\nreet: work-order/1\n…')}
                <ImageAttachment bind:files={images} max={MAX_ATTACHMENTS} label="Attach an image to the outcome" disabled={planning} busy={imageUploading} error={imageError} />
                {#if objective.trim() && !pastedOrder}<p class="warning" role="status">This does not look like a work order. One starts with a --- line, then a line that begins reet: work-order/. Paste the whole code block your agent gave you.</p>
                  <p><button class="link" type="button" onclick={() => setRoute('gaffer')}>Describe it to Gaffer instead</button></p>
                {:else if !objective.trim() && (copiedText || earlier)}<p class="hint">Waiting for your agent’s work order. You can close this and come back: reet remembers where you were in this browser.</p>{/if}
              {/if}
            {/if}
          </div>
          {#if route === 'controller'}
            <aside class="configuration">
              <h2>Control and permissions</h2>
              <p>Your agent plans, starts and directs the outcome through MCP without further confirmation here.</p>
              <p><strong>YOLO stays off.</strong> You decide folder trust and merging. Take control at any time in Factory.</p>
              <p class="hint">To review first, bring a work order and choose the MCP connection at Confirm.</p>
              {#if canControl === false}<p class="warning">! None of your MCP connections may control Factory outcomes yet. Tick <strong>May control Factory outcomes</strong> for your agent’s connection in <a href="/account/mcp">Account → MCP access</a>.</p>{/if}
            </aside>
          {:else}
          <aside class="configuration" aria-label="Configuration">
          <h2>Configuration</h2>
          {@render where(route === 'agent' ? 'rest' : '')}
          {#if route !== 'agent'}{@render repo()}{/if}
          {@render savedCrewBlock()}
          <details class="limit-editor advanced">
            <summary>Advanced settings <span>{inVM ? 'microVM' : machine?.host || 'Execution environment'}</span></summary>
            {#if !runs && !launchesInWorktree}<p class="hint">{machine ? 'Runs on the selected machine.' : 'Choose a project to see its execution options.'}</p>{/if}
            {@render latestCode()}
            {@render runsChoice()}
          </details>
          {@render crewDetails()}
          {#if !projects.length && !github}<p class="hint">No projects yet. Choose <strong>A repository from GitHub…</strong> above, or <a href="/">add a project on Home</a>, so sessions have a folder to work in.</p>{/if}
          {#if project && !project.isRepo}<p class="hint">This folder is not a git repository, so several sessions would share the same files. One session is safest.</p>{/if}
          </aside>
          {/if}
          </div>
          <div class="foot launch-foot">
          {#if route !== 'controller'}
          <div class="launch-say">
          {@render planProgress()}
          {#if bring}<p class="hint">reet reads it itself: no model is asked, and nothing starts until you approve the plan.</p>
          {:else if provider}<p class="hint">Gaffer plans with {provider.name} · {provider.model || 'model not chosen'}. It is sent only what you type here and the project’s name, and may use provider credits.</p>{/if}
          </div>
          {/if}
          <!-- What holds the button is said with it, so it is in view wherever the page is scrolled. -->
          <div class="launch-actions foot-actions">
            {#if route !== 'controller'}
              {#if planError}<p class="warning" role="alert">{planError}</p>{/if}
              {#if bring}
                <p class="order-line" role="status"><strong>{workOrderKind(objective) || 'Paste the work order to continue.'}</strong></p>
                {#if orderBlocker}<p class="warning" role="status">{orderBlocker}{#if !provider}{' '}<a href="/account/gaffer">Open Gaffer settings</a>{/if}</p>{/if}
              {:else if blocker}<p class={provider&&!objective.trim()?'hint':'warning'} role="status">{blocker}{#if !provider}{' '}<a href="/account/gaffer">Open Gaffer settings</a>{/if}</p>{/if}
            {/if}
            <button class="btn quiet" class:cancel={!planning && !reading} type="button" onclick={closeWizard}>Cancel</button>
            {#if bring}
              <button class="btn primary" type="submit" disabled={reading || cloning || !pastedOrder || !!orderBlocker}>{cloning ? 'Cloning…' : reading ? 'Reading the work order…' : 'Read the work order'}</button>
            {:else if route !== 'controller'}
              <button class="btn quiet" type="button" disabled={planning || cloning || !!blocker} onclick={() => void writeOwn()}>Write the plan myself</button>
              <button class="btn primary" type="submit" disabled={planning || cloning || !!blocker}>{cloning ? 'Cloning…' : planning ? 'Gaffer is planning…' : 'Ask Gaffer for a plan'}</button>
            {/if}
          </div>
          </div>
          {/if}
        </form>
      {/if}
    {:else if step === 'plan' && template}
      {#if !tpl}
        {#if tplError}<p class="warning" role="alert">{tplError}</p><div class="actions"><button class="btn" type="button" onclick={() => template && void readTemplate(template.id, template.version)}>Try again</button><button class="btn quiet" type="button" onclick={leaveTemplate}>Back</button></div>
        {:else}<p role="status">Reading the template…</p>{/if}
      {:else}
        <div class="work-grid">
        <div class="work-main">
          <p><strong>{tpl.content.name}</strong>, version {tpl.version}{tpl.versions.length > 1 ? ` of ${tpl.latest}` : ''}. The plan is as you saved it. Choose where it runs, then start.</p>
          <p class="objective"><span class="eyebrow">Outcome</span>{tpl.content.objective}</p>
          {#if tpl.versions.length > 1}<label>Template version<select aria-label="Template version" value={tpl.version} disabled={busy} onchange={event => void readTemplate(tpl!.id, Number(event.currentTarget.value))}>
            {#each [...tpl.versions].reverse() as n (n)}<option value={n}>Version {n}{n === tpl.latest ? ' (latest)' : ''}{n === tpl.lastUsedVersion ? ' (last used)' : ''}</option>{/each}
          </select></label>{/if}
          {#if tplError}<p class="warning" role="alert">{tplError}</p>{/if}
          {#if tplDiff}{@const said = changesWords(tplDiff, tpl.lastUsedVersion)}<TemplateChanges diff={tplDiff} title={said.title} note={said.note} oncompare={() => { pickingId = tpl!.id; picking = true }}/>{/if}
          <TemplatePlan content={tpl.content} {gaps} diff={tplDiff} lines idPrefix={`${formId}-`} autoMerge={templateMerge}/>
          {#if gaps.length}<label class="trust consent"><input type="checkbox" bind:checked={skipOk} disabled={busy} aria-describedby={gaps.map(gap => `${formId}-gap-${gap.key}`).join(' ')}/><span><strong>Start without these skills.</strong> {gaps.length === 1 ? 'The skill' : `The ${gaps.length} skills`} marked in the plan above {gaps.length === 1 ? 'is' : 'are'} left out of {gaps.length === 1 ? 'its stage' : 'their stages'}. Nothing else changes.</span></label>{/if}
          {#if gaps.some(gap => gap.status === 'changed')}<p class="hint">To keep a changed skill, open the template and choose Use the current version of these skills.</p>{/if}
        </div>
        <aside class="work-side" aria-label="Launch choices">
          {@render where()}
          {@render runsChoice()}
          {@render savedCrewBlock()}
          {@render crewDetails()}
          {@render readinessPanel()}
          {@render launchChoices()}
          {#if merging}<p class="merging" id={`${formId}-merging`}>{merging}</p>{/if}
        </aside>
        </div>
        <div class="work-foot launch-foot">
          <div class="launch-actions">
          <p class="status" class:warning={!!approveBlocker && !waitOnly} class:hint={!approveBlocker || waitOnly} id={`${formId}-blocker`} role="status"><Sentence text={approveBlocker || (blockerSeen ? 'Nothing is holding the plan now.' : '')} /></p>
          {#if startError}<p class="warning" role="alert">{startError}</p>{/if}
          <button class="btn primary" type="button" disabled={busy || tplReading || !!approveBlocker} aria-describedby={[merging ? `${formId}-merging` : '', approveBlocker ? `${formId}-blocker` : ''].filter(Boolean).join(' ') || undefined} onclick={review}>{reviewLabel}</button><button class="btn quiet" type="button" disabled={busy} onclick={leaveTemplate}>Back</button></div>
        </div>
      {/if}
    {:else if step === 'plan' && view === 'sheet' && !declined && sessions.length + steering.length > 0}
      {@render sheet()}
    {:else if step === 'plan'}
      <div class="work-grid">
      <div class="work-main">
      {#if asideWhy}<p class="aside warning" role="status" tabindex="-1" bind:this={asideLine}><span class="mark" aria-hidden="true">!</span> {asideWhy}</p>{/if}
      {#if order && orderLine}<p class="order-summary" role="status" tabindex="-1" bind:this={summaryLine}><span class="mark" aria-hidden="true">✓</span> {orderLine.replace(/^✓ /, '')}</p>{/if}
      {#if adding}<h3 class="adding-head">Add to “{adding.objective}”</h3>
        <p class="hint">These pipelines join the outcome while it runs. Its project, approvals, folder trust and limits stay as they were chosen when it started. Each added stage runs on your saved crew for its tier, or on the outcome’s own agent where no crew is saved.</p>
      {:else}<p class="objective"><span class="eyebrow">Outcome</span>{objective.trim()}</p>{/if}
      <!-- A change of radio, or a click on one (the checked suggestion included), is the person's own choice; Tab past is not. -->
      {#if !declined && !adding}<div class="pathway-choice" onclick={touchPathway} onchange={touchPathway} role="presentation"><PathwayChoice bind:pathways bind:value={pathwayId} {suggested}/></div>{/if}
      {#if planThread.length}
        <section class="talk" aria-label="Conversation with Gaffer">
          {#each planThread as turn, index (index)}
            <div class="said {turn.from}"><p class="eyebrow">{turn.from === 'you' ? 'You' : 'Gaffer'}</p>{#if turn.from === 'you'}<p>{turn.text}</p>{:else}<GafferProse text={turn.text}/>{/if}</div>
          {/each}
        </section>
      {:else if summary}<div class="summary"><p class="eyebrow">Gaffer’s plan</p><p>{summary}</p></div>{/if}
      {#if declined}
        <p class="declined" role="status">Proposal declined. Nothing was started. Reply below to tell Gaffer what you want instead, or go back to the outcome.</p>
      {:else}
      {#if adding}<p class="hint">In {adding.projectName}. Each row below is a pipeline: edit its brief{pathway ? '' : ', and tick the stages it runs through'}. The controller starts each added pipeline as a chat in this outcome’s project, {adding.yolo ? 'on YOLO like the rest of this outcome' : 'with ordinary approvals, never in YOLO'}, and Gaffer looks after it stage by stage. It joins the pipelines already running, which cannot see its work. None of them merges by itself: each stops at <strong>Ready to merge</strong> and waits for you.</p>
      {:else}{#if order?.named}<p class="hint">Running in {project?.name}; the work order named “{order.named}”.</p>{/if}<p class="hint">In {project?.name}. Each row below is a pipeline: edit its brief{pathway ? '' : ', and tick the stages it runs through'}. The first stage starts with the prompt shown{project?.isRepo ? ', in its own worktree' : ''}; later stages take over in the same folder. Pipelines start together unless you choose otherwise, and cannot see each other’s work, so keep a design and the work that follows it in one pipeline.</p>{/if}
      {#if !adding}<ImageAttachment bind:files={images} max={MAX_ATTACHMENTS} label="Attach an image to the outcome" disabled={busy} busy={imageUploading} error={imageError} />{/if}
      {#if images.length && !adding}<p class="hint" role="status">{images.length === 1 ? 'The attached image travels' : `All ${images.length} attached images travel`} with every pipeline this outcome starts.</p>{/if}
      {#if order && !adding}{@render where()}{@render runsChoice()}{/if}
      {#if !pathway && !adding}{@render crewDetails()}{/if}
      {@render readinessPanel()}
      {@render batchControls()}
      {#if order?.notes.length}<ul class="order-notes" aria-label="Notes on the work order">{#each order.notes as note, at (at)}<li><span aria-hidden="true">!</span> {note}</li>{/each}</ul>{/if}
      {@render steeringRows()}
      {#if sessions.length || !steering.length}<ol class="plan" aria-label="Planned sessions">
        {#each sessions as item, index (item.key)}<li>
          <div class="plan-head"><label for={`${formId}-${item.key}-title`}>Pipeline {index + 1}</label><button class="link" type="button" aria-label={`Remove pipeline ${index + 1}`} onclick={() => removeSession(item.key)}>Remove</button></div>
          <input id={`${formId}-${item.key}-title`} aria-label={`Pipeline ${index + 1} title`} bind:value={item.title} maxlength="80" placeholder="Short title"/>
          <textarea aria-label={`Pipeline ${index + 1} prompt`} bind:value={item.prompt} rows="5" placeholder="What this pipeline should build, how to check it, and to raise a pull request. Do not merge." onpaste={pasted}></textarea>
          {#if pathway}
          {@const pipeRuns = pathwayRunsByPipeline[index] ?? pathwayRuns}
          {@const pipeReadiness = pathwayReadinessByPipeline[index] ?? []}
          {@render stageLine(pathway.name, pathwayOf(item).stages)}
          <p class="hint">Each pipeline follows this pathway. Its stages, models, skills and prompts come from it.</p>
          <p class="hint">A stage with its own agent runs on it. Otherwise a stage runs on your saved crew for its tier; the agent chosen here is used only where no crew is saved for that tier. Use Customise on any stage to override its agent, model, effort or skills for this run.</p>
          {#if crewRead === 'reading'}<p class="hint" role="status">Reading your saved Factory crew, to see which agents these stages run on…</p>{:else}
          <ul class="pathway-stages" aria-label={`What each stage of pipeline ${index + 1} runs on`}>
            {#each pipeRuns as run, at (at)}
              {@const pwKey = pathwayStageKey(pathway.id, run.stage)}
              {@const override = item.pathwayOverrides?.[pwKey]}
              {@const editorKey = `${item.key}:pw:${pwKey}`}
              {@const open = !!openEditors[editorKey]}
              {@const stageSkills = stageSkillsView(index, run.stage.kind === 'custom' && run.stage.name ? run.stage.name : run.stage.kind, override?.skills, undefined, run.stage, at)}
              <li class:changed={!!override?.worker || override?.skills !== undefined}>
                <div class="pathway-stage-head">
                  <span class="pathway-stage"><strong>{stageTitle(run.stage)}</strong><span>{override?.worker ? 'Custom' : run.tier ? tierLabel(run.tier) : 'Pathway agent'}</span></span>
                  {#if criteriaAdded(run.stage)}<span class="skills-muted">Added by your criteria</span>
                  {:else}<button class="link stage-action" type="button" disabled={busy} aria-expanded={open} aria-label={`Customise ${stageTitle(run.stage)} in pipeline ${index + 1}`} onclick={() => toggleEditor(editorKey)}>{open ? 'Done' : 'Customise'}</button>{/if}
                </div>
                {#if pipeReadiness[at]}<LaunchReadiness ready={pipeReadiness[at]} label={`${stageTitle(run.stage)} in pipeline ${index + 1}`}/>{/if}
                <div class="stage-skills">
                  <span class="skills-label">Skills</span>
                  {#if stageSkills.reading}<span class="skills-muted">Reading…</span>
                  {:else if stageSkills.unknown}<span class="skills-muted">Automatic (could not be read)</span>
                  {:else if stageSkills.list.length}
                    <ul class="skill-tags">{#each stageSkills.list as sk (sk.id)}<li>{sk.name}</li>{/each}</ul>
                  {:else}<span class="skills-muted">None</span>{/if}
                  {#if stageSkills.custom}<span class="custom-note">Custom</span>{/if}
                </div>
                {#if open}
                  {@render pathEditor(item, index, at)}
                {/if}
              </li>
            {/each}
          </ul>
          {#if pipeRuns.length && pipeRuns.every(run => run.origin === 'pathway')}<p class="hint">Every stage names its own agent, so no saved crew is used.</p>{/if}
          {#if CREW_TIERS.some(({ tier }) => editedRoles[tier])}<p class="warning" role="status">The crew you changed before choosing this pathway is not used: a pathway’s tier stages run on the crew saved in Gaffer settings.</p>{/if}
          {/if}
          {:else}
          <div class="stage-pick" role="group" aria-label={`Pipeline ${index + 1} stages`}>
            {#each STAGES as stage (stage.kind)}<button type="button" class="stage-chip" aria-pressed={item.stages?.includes(stage.kind) ?? false} onclick={() => toggleStage(item, stage.kind)}>{stage.label}</button>{/each}
          </div>
          {#if item.stages?.length}<div class="stage-tiers" role="group" aria-label={`Pipeline ${index + 1} stage tiers`}>
            {#each item.stages as kind (kind)}{@const split = stageParts(item, kind)}{#if split.length > 1}
            <StageParts {kind} where={`pipeline ${index + 1}`} parts={split} {busy} whyBy={item.from === 'order' ? 'Suggested by the work order' : 'Gaffer’s assessment'}
              ready={tier => tierReady[tier]}
              readyFor={(_at, part) => part.worker?.tool ? workerReady(part.worker) : tierReady[part.tier]}
              skillsOf={(_at, part) => stageSkillsView(index, kind, part.skills, part.title.trim())}
              editorOpen={at => !!openEditors[`${item.key}:${kind}:${at}`]}
              ontoggleeditor={at => toggleEditor(`${item.key}:${kind}:${at}`)}
              who={tier => { const one = crew[tier]; return `${one.tool ? chatToolName(one.tool) : 'No agent'}${one.model.trim() ? ` · ${one.model.trim()}` : ' · Agent’s default model'}${one.effort ? ` · ${effortWord(one.effort)} effort` : ''}` }}
              onchange={(at, next) => item.parts = withPart(item, kind, at, next)} onadd={() => item.parts = withNewPart(item, kind)} onjoin={() => item.parts = withoutParts(item, kind)}>
              {#snippet editor(partAt)}
                {@render partEditor(item, index, kind, partAt)}
              {/snippet}
            </StageParts>
            {:else}{@const rated = stageTier(kind, item)}{@const customWorker = item.workers?.[kind]}{@const editorKey = `${item.key}:${kind}`}{@const open = !!openEditors[editorKey]}{@const stageSkills = stageSkillsView(index, kind, item.skills?.[kind])}
            <div class="stage-tier" class:changed={rated.changed || !!customWorker || item.skills?.[kind] !== undefined} data-stage={kind}>
              <span class="stage-name">{stageLabel(kind)}</span>
              {#if customWorker?.tool}
                <span class="custom-pill">Custom</span>
              {:else}
                <select aria-label={`${stageLabel(kind)} tier in pipeline ${index + 1}`} value={rated.tier} onchange={event => { const tier = event.currentTarget.value; changeDraft(() => setTier(item, kind, tier)) }}>{#each CREW_TIERS as choice (choice.tier)}<option value={choice.tier}>{choice.label}</option>{/each}</select>
              {/if}
              <div class="stage-actions">
                <button class="link stage-action" type="button" disabled={busy} aria-expanded={open} aria-label={`Customise ${stageLabel(kind)} in pipeline ${index + 1}`} onclick={() => toggleEditor(editorKey)}>{open ? 'Done' : 'Customise'}</button>
                {#if stageTakesParts(kind)}<button class="link stage-splitter" type="button" disabled={busy} aria-label={`Split ${stageLabel(kind)} in pipeline ${index + 1} into parts`} onclick={() => item.parts = withNewPart(item, kind)}>Split into parts</button>{/if}
              </div>
              <LaunchReadiness ready={customWorker?.tool ? workerReady(customWorker) : tierReady[rated.tier]} label={`${stageLabel(kind)} in pipeline ${index + 1}`}/>
              <div class="stage-skills">
                <span class="skills-label">Skills</span>
                {#if stageSkills.reading}<span class="skills-muted">Reading…</span>
                {:else if stageSkills.unknown}<span class="skills-muted">Automatic (could not be read)</span>
                {:else if stageSkills.list.length}
                  <ul class="skill-tags">{#each stageSkills.list as sk (sk.id)}<li>{sk.name}</li>{/each}</ul>
                {:else}<span class="skills-muted">None</span>{/if}
                {#if stageSkills.custom}<span class="custom-note">Custom</span>{/if}
              </div>
              {#if !customWorker && (rated.changed || rated.why)}<p class="stage-why"><strong>{rated.by === 'gaffer' ? item.from === 'order' ? 'Suggested by the work order' : 'Gaffer’s assessment' : 'Your choice'}.</strong> {rated.why || `The default for ${stageLabel(kind).toLowerCase()} is ${tierLabel(rated.standard)}.`}{#if rated.changed} <button class="link" type="button" aria-label={`Put ${stageLabel(kind)} in pipeline ${index + 1} back on ${tierLabel(rated.standard)}`} onclick={() => setTier(item, kind, rated.standard)}>Move back to {tierLabel(rated.standard)} tier</button>{/if}</p>{/if}
              {#if open}
                {@render standardEditor(item, index, kind)}
              {/if}
            </div>{/if}{/each}
          </div>{/if}
          {#if true}{@const sent = withVerify(item.stages ?? [], cleanCriteria(item.criteria).length > 0)}{@const count = sent.reduce((sum, kind) => sum + Math.max(1, stageParts(item, kind).length), 0)}{@const splits = sent.filter(kind => stageParts(item, kind).length > 1).length}<p class="hint">{sent.length} {sent.length === 1 ? 'stage' : 'stages'}{splits ? `, ${splits} split into parts: ${count} agent sessions in all, one after another.` : ', each in an agent session of its own.'}{sent.length > (item.stages?.length ?? 0) ? ' Your criteria add the Verify stage.' : ''}</p>{/if}
          {/if}
          <CriteriaEditor bind:items={item.criteria} who={`pipeline ${index + 1}`} disabled={busy}/>
          {@render startsAfter(item, index)}
        </li>{/each}
      </ol>{/if}
      {#if sessions.length < cap}<button class="btn quiet add" type="button" onclick={addSession}>Add a pipeline</button>{/if}
      {/if}
      {#if !order}<section class="reply" aria-label="Reply to Gaffer">
        <label for={`${formId}-reply`}>Reply to Gaffer</label>
        <textarea id={`${formId}-reply`} aria-label="Reply to Gaffer" bind:value={reply} rows="3" placeholder="Not that: keep the export in one session and put its tests with it." disabled={planning}></textarea>
        <p class="hint">Gaffer reads this as an answer to the proposal above. Use it when the split or the scope is wrong; the rows are still yours to edit. Up to {MAX_OUTCOME_REPLY_BYTES.toLocaleString('en-GB')} bytes, sent only when you choose.</p>
        {#if replyProblem && reply.trim()}<p class="warning" role="status">{replyProblem}</p>{/if}
        <div class="actions"><button class="btn" type="button" disabled={planning || !!replyProblem} onclick={() => void sendReply()}>{planning ? 'Gaffer is reading your reply…' : 'Send reply'}</button></div>
        {@render planProgress()}
        {#if planError}<p class="warning" role="alert">{planError}</p>{/if}
      </section>{/if}
      </div>
      <aside class="work-side" aria-label="Launch choices">
        {#if !declined}
        {#if !adding}{@render launchChoices()}{/if}
        {#if canCheckPlanSkills}<PlanSkills checked={planSkills} checking={planSkillsReading}/>{/if}
        {/if}
      </aside>
      </div>
      <div class="work-foot launch-foot">
        <div class="launch-actions">
        {#if !declined}
        <p class="status" class:warning={!!approveBlocker && !waitOnly} class:hint={!approveBlocker || waitOnly} id={`${formId}-blocker`} role="status"><Sentence text={approveBlocker || (blockerSeen ? 'Nothing is holding the plan now.' : '')} /></p>
        {#if !approveBlocker && !limitsOk}<p class="warning" role="status">Choose a whole number of reviews from 1 to 48 and hours from 1 to 168.</p>{/if}
        {#if closed || startError}<p class="warning" role="alert" tabindex="-1" bind:this={errorLine}>{closed || startError}</p>{/if}
        {/if}
        {#if adding}<button class="btn primary" type="button" disabled={busy || !!approveBlocker || !!closed} aria-describedby={approveBlocker ? `${formId}-blocker` : undefined} onclick={() => void addToOutcome()}>{addLabel}</button><button class="btn quiet" type="button" disabled={busy} onclick={returnToSource}>Back</button>
        {:else if declined}<button class="btn" type="button" onclick={back}>Back to the outcome</button>
        {:else}<button class="btn primary" type="button" disabled={busy || planning || !!approveBlocker || !limitsOk} aria-describedby={approveBlocker ? `${formId}-blocker` : undefined} onclick={review}>{reviewLabel}</button>{#if !order}<button class="btn quiet" type="button" disabled={busy || planning} onclick={() => declining = true}>Decline proposal</button>{/if}<button class="btn quiet" type="button" disabled={busy || planning} onclick={returnToSource}>Back</button>{/if}
      </div>
      </div>
    {:else if applied || record}
      {#if applied}{@const missed = applied.filter(row => !row.ok).length}
        <section class="applied" role="status" tabindex="-1" aria-labelledby={`${formId}-applied`} bind:this={appliedBox}>
          <h3 id={`${formId}-applied`}>{missed ? `${applied.length - missed} of ${applied.length} done` : applied.length === 1 ? 'Done' : `All ${applied.length} done`}</h3>
          <ul>{#each applied as row, at (at)}<li class:missed={!row.ok}><span class="mark" aria-hidden="true">{row.ok ? '✓' : '!'}</span><span><strong>{row.label}</strong> {row.ok ? 'Done.' : row.unsure ? 'Not known.' : 'Not done.'} {row.said}</span></li>{/each}</ul>
          <p class="hint">{missed ? (applied.some(row => row.unsure) ? 'What is not known may have happened: look at its pipeline before you try it again. ' : '') + 'What was not done is unchanged. Do it on the Factory page, or copy a fresh work report for your agent and paste what it writes.' : 'Follow it on the Factory page. Copy for your agent gives your agent the outcome as it is now.'}</p>
        </section>
        {#if !record}<div class="actions"><button class="btn primary" type="button" onclick={() => onclose()}>Back to the Factory</button></div>{/if}
      {/if}
      {#if record}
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
        {:else}<div class="actions"><button class="btn" type="button" onclick={() => onclose()}>Close and let it run</button><button class="btn quiet" type="button" disabled={busy} onclick={() => void stop()}>Stop starting sessions</button></div>{/if}
      </div>
      {/if}
    {/if}
    </div>
  </div>
{/snippet}
<!-- When a pipeline starts: at once, or once an earlier one is done. Nothing to choose for the first pipeline of an outcome. -->
{#snippet startsAfter(item: PlanSession, index: number)}
  {@const choices = afterChoices(sessions, index, adding?.sessions)}
  {#if choices.length}
    <label class="starts-after">Starts<select aria-label={`When pipeline ${index + 1} starts`} disabled={busy} value={choices.some(choice => choice.id === item.after) ? item.after : ''} onchange={event => { item.after = event.currentTarget.value || undefined }}>
      <option value="">At once</option>
      {#each choices as choice (choice.id)}<option value={choice.id}>After “{choice.title}”</option>{/each}
    </select></label>
    {#if afterTitle(sessions, index, adding?.sessions)}<p class="hint">It starts by itself once that one is done, and waits if that one stops short. It has that one’s work only once that is merged.</p>{/if}
  {/if}
{/snippet}
{#if yoloOpen && machine}<YoloDialog gates={yoloGates} tool={tool} structured machine={machine.host} enabling also={`Gaffer also takes the decisions when a stage stops${mayMerge ? ', and each pipeline merges once every check passes, no review thread is open and there are no conflicts. A merge cannot be undone from here' : ''}. You can change ${mayMerge ? 'either' : 'that'} before you start.`} oncancel={() => { yoloOpen = false }} onstart={() => { if (yoloCanStart(yoloGates)) chooseYolo(true); yoloOpen = false }}/>{/if}
{#if declining}<ConfirmDialog title="Decline this proposal?" body="Nothing has started. This plan will not be approved or started, and stays here so you can tell Gaffer what you want instead or go back to the outcome." confirmLabel="Decline proposal" oncancel={() => declining = false} onconfirm={() => { declined = true; declining = false }}/>{/if}

{#snippet pathEditor(item: PlanSession, index: number, at: number)}
  {#if pathway}
    {@const run = pathwayRunsByPipeline[index][at]}
    {@const pwKey = pathwayStageKey(pathway.id, run.stage)}
    {@const override = item.pathwayOverrides?.[pwKey]}
    {@const defaultRun = pathwayRuns.find(one => pathwayStageKey(pathway.id, one.stage) === pwKey) ?? run}
    {@const stageSkills = stageSkillsView(index, run.stage.kind === 'custom' && run.stage.name ? run.stage.name : run.stage.kind, override?.skills, undefined, run.stage, at)}
    <StagePlanEditor
      stageName={stageTitle(run.stage)}
      where={`pipeline ${index + 1}`}
      defaultModeLabel="From pathway"
      defaultSummary={pathwayDefaultSummary(defaultRun)}
      defaultWorker={{ tool: defaultRun.member.tool || tool, model: defaultRun.member.model, effort: defaultRun.member.effort, source: defaultRun.member.provider }}
      resetSkillsLabel="Reset to pathway"
      worker={override?.worker}
      explicitSkills={override?.skills}
      resolvedSkills={stageSkills.custom ? (planSkills ? matchedStageSkills(planSkills, index, run.stage.kind === 'custom' && run.stage.name ? run.stage.name : run.stage.kind, undefined, at) : (run.stage.skills ?? []).map(id => ({ id, name: run.stage.skillNames?.[id] ?? shelf?.find(s => s.id === id)?.name ?? id }))) : stageSkills.list}
      skillsReading={stageSkills.reading}
      skillsUnknown={stageSkills.unknown}
      {shelf}
      {shelfFailed}
      onretryshelf={() => loadShelf(true)}
      {tools}
      {efforts}
      {modelsFor}
      {favourites}
      host={machine?.host ?? ''}
      clineSourceSupported={machine?.capabilities?.acpProvider === true}
      {savedSource}
      {sourceOffered}
      onsavedsource={next => savedSource = next}
      {busy}
      onworker={next => changeDraft(() => { item.pathwayOverrides = withPathwayOverride(item.pathwayOverrides, pwKey, { worker: next }) })}
      onskills={next => item.pathwayOverrides = withPathwayOverride(item.pathwayOverrides, pwKey, { skills: next })}
    />
  {/if}
{/snippet}
{#snippet partEditor(item: PlanSession, index: number, kind: string, partAt: number)}
  {#if partAt >= 0}
    {@const part = stageParts(item, kind)[partAt]}
    {@const partResolved = matchedStageSkills(planSkills, index, kind, part.title.trim())}
    <StagePlanEditor
      stageName={`${stageLabel(kind)} part ${partAt + 1}`}
      where={`pipeline ${index + 1}`}
      defaultModeLabel="Crew tier"
      defaultSummary={tierSummary(part.tier)}
      defaultWorker={{ tool: crew[part.tier].tool || tool, model: crew[part.tier].model, effort: crew[part.tier].effort, source: crew[part.tier].source }}
      worker={part.worker}
      explicitSkills={part.skills}
      resolvedSkills={partResolved}
      skillsReading={planSkillsReading && !planSkills}
      skillsUnknown={planSkillsFailed && !planSkills}
      {shelf}
      {shelfFailed}
      onretryshelf={() => loadShelf(true)}
      {tools}
      {efforts}
      {modelsFor}
      {favourites}
      host={machine?.host ?? ''}
      clineSourceSupported={machine?.capabilities?.acpProvider === true}
      {savedSource}
      {sourceOffered}
      onsavedsource={next => savedSource = next}
      {busy}
      onworker={next => changeDraft(() => { item.parts = withPart(item, kind, partAt, { worker: next ?? undefined }) })}
      onskills={next => item.parts = withPart(item, kind, partAt, { skills: next ?? undefined })}
    />
  {/if}
{/snippet}
{#snippet standardEditor(item: PlanSession, index: number, kind: string)}
  {#if kind}
    {@const rated = stageTier(kind, item)}
    {@const customWorker = item.workers?.[kind]}
    {@const stageSkills = stageSkillsView(index, kind, item.skills?.[kind])}
    <StagePlanEditor
      stageName={stageLabel(kind)}
      where={`pipeline ${index + 1}`}
      defaultModeLabel="Crew tier"
      defaultSummary={tierSummary(rated.tier)}
      defaultWorker={{ tool: crew[rated.tier].tool || tool, model: crew[rated.tier].model, effort: crew[rated.tier].effort, source: crew[rated.tier].source }}
      worker={customWorker}
      explicitSkills={item.skills?.[kind]}
      resolvedSkills={matchedStageSkills(planSkills, index, kind)}
      skillsReading={planSkillsReading && !planSkills}
      skillsUnknown={stageSkills.unknown}
      {shelf}
      {shelfFailed}
      onretryshelf={() => loadShelf(true)}
      {tools}
      {efforts}
      {modelsFor}
      {favourites}
      host={machine?.host ?? ''}
      clineSourceSupported={machine?.capabilities?.acpProvider === true}
      {savedSource}
      {sourceOffered}
      onsavedsource={next => savedSource = next}
      {busy}
      onworker={next => changeDraft(() => { item.workers = withStageWorker(item, kind, next) })}
      onskills={next => item.skills = withStageSkills(item, kind, next)}
    />
  {/if}
{/snippet}
{#snippet batchControls()}
  {#if !adding && !template && originalDraft && crewRead !== 'reading'}
    <div class="batch-controls" bind:this={batchToolbar}>
      {#if batchRows.length}
        {#key pipelineSnapshot + pathwayId + machine?.agentId}
          <AssignmentBatch rows={batchRows} {tools} {efforts} {modelsFor} {favourites} host={machine?.host ?? ''} check={workerReady}
            onapply={applyBatch} busy={busy || planning} bind:candidate={batchAgent}/>
        {/key}
      {/if}
      {#if editedDraft === pipelineSnapshot && previousDraft !== pipelineSnapshot}
        <span role="status">{changeNote}</span>
        <button type="button" class="btn" disabled={busy || planning} onclick={() => { restoreDraft(previousDraft); previousDraft = editedDraft = '' }}>Undo</button>
      {/if}
      {#if originalDraft !== pipelineSnapshot}
        <details>
          <summary>Reset pipelines</summary>
          <p>Restore the original pipelines, briefs, criteria, stages and assignments. Current crew and launch settings stay as they are.</p>
          <button type="button" class="btn" disabled={busy || planning} onclick={() => changeDraft(() => restoreDraft(originalDraft), 'Pipelines restored.')}>Restore original pipelines</button>
        </details>
      {/if}
    </div>
  {/if}
{/snippet}

{#snippet assignments(item: PlanSession, index: number, readonly = false)}
  <div class="assignments">
    <div class="columns" aria-hidden="true"><span>Stage</span><span>Agent</span><span>Model</span><span>Effort</span></div>
    <ol aria-label={`Stages of ${pathway?.name || item.title}`}>
    {#each stageRows(index) as entry, at (at)}
      {@const run = 'member' in entry ? entry : null}
      {@const member = 'member' in entry ? entry.member : entry}
      {@const kind = 'kind' in entry ? entry.kind : ''}
      {@const partAt = stageParts(item, kind).length > 1 ? at - sentStages[index].findIndex(one => one.kind === kind) : -1}
      {@const part = stageParts(item, kind)[partAt]}
      {@const worker = part ? part.worker : item.workers?.[kind]}
      {@const ready = 'member' in entry ? pathwayReadinessByPipeline[index][at] : worker?.tool ? workerReady(worker) : tierReady[entry.tier]}
      {@const label = run ? stageTitle(run.stage) : stageLabel(kind) + (part ? ' · ' + part.title : '')}
      {@const key = 'review:' + item.key + ':' + at}
      {@const open = !!openEditors[key]}
      {@const shown = readonly ? checkedOn(item, index, at) : startsOn(member, undefined)}
      <li class="assignment" class:expanded={open}>
        <button type="button" class="row" aria-expanded={readonly ? undefined : open} disabled={busy || readonly} onclick={() => toggleEditor(key)}>
          <span class="stage"><span class="number">{at+1}</span><span><strong>{label}</strong><small>{entry.tier ? tierLabel(entry.tier) + ' · ' : ''}{ready.sourceFact.label}</small></span></span>
          <span><span class="sr-only">Agent </span>{run?.origin === 'unknown-crew' ? 'Unknown' : shown.tool ? chatToolName(shown.tool) : 'Choose agent'}</span>
          <span><span class="sr-only">Model </span>{shown.model ? shown.model + (shown.filled.model ? ' (your default)' : '') : 'Default'}</span>
          <span><span class="sr-only">Effort </span>{shown.filled.effort ? `${effortLabel(shown.effort)} (your default)` : effortLabel(shown.effort) || (efforts(shown.tool, shown.model).includes(agentEfforts[shown.tool] ?? '-') ? `${effortLabel(agentEfforts[shown.tool])} (your default)` : efforts(shown.tool, shown.model).length > 1 ? 'Default' : 'Not offered')}</span>
          {#if !readonly}<span class="edit">{open ? 'Done' : 'Edit'}</span>{/if}
        </button>
        {#if shown.changed}<p class="issue">Check · {shown.changed}</p>{/if}
        {#if ready.issue}<p class="issue" class:warning={ready.level === 'blocked'}>{ready.locked ? 'Waiting' : ready.level === 'blocked' ? 'Cannot start' : 'Check'} · {ready.issue}</p>{/if}
        {#if open && !readonly}
          <div class="details">
            {#if run?.stage.prompt || part?.brief}<p><strong>Instructions</strong> {run?.stage.prompt || part?.brief}</p>{/if}
            {#if !run && !worker && !adding}
              <label>Tier<select value={part?.tier ?? stageTier(kind, item).tier} disabled={busy}
                onchange={event => {
                  const tier = CREW_TIERS.find(one => one.tier === event.currentTarget.value)?.tier
                  if (tier) changeDraft(() => {
                    if (part) item.parts = withPart(item, kind, partAt, { tier })
                    else setTier(item, kind, tier)
                  })
                }}>
                {#each CREW_TIERS as choice}<option value={choice.tier}>{choice.label}</option>{/each}
              </select></label>
            {/if}
            {#if ready.backups.length}<p>Backups · {ready.backups.map(b => b.agent + (b.model ? ' / ' + b.model : '')).join(', then ')}</p>{/if}
            {#if run && criteriaAdded(run.stage)}<p class="hint">Your criteria add this stage. It runs on your saved crew for its tier, or on this outcome’s agent where none is saved.</p>
            {:else if run}{@render pathEditor(item, index, at)}
            {:else if part}{@render partEditor(item, index, kind, partAt)}
            {:else}{@render standardEditor(item, index, kind)}{/if}
          </div>
        {/if}
      </li>
    {/each}
    </ol>
  </div>
{/snippet}
<!-- The short sheet: the work order as read, on one screen, with the same Approve as the full review. -->
{#snippet sheet()}
      <div class="work-grid sheet"><div class="work-main">
      {#if order}<p class="order-summary" role="status" tabindex="-1" bind:this={summaryLine}><span class="mark" aria-hidden="true">✓</span> {sheetLine.replace(/^✓ /, '')}</p>{/if}
      <div class="sheet-head">
        <h3 class="adding-head">{adding ? `Add to “${adding.objective}”` : objective.trim()}</h3>
        <p class="hint">in {adding ? adding.projectName : project?.name}{machine ? ` on ${machine.host}` : ''}{!adding && inVM ? ' · a microVM for each pipeline' : ''}</p>
      </div>
      {#if !order && summary}<div class="summary"><p class="eyebrow">Gaffer’s plan</p><p>{summary}</p><p><button class="link" type="button" disabled={busy} onclick={() => void replyFromSheet()}>Reply to Gaffer</button></p></div>{/if}
      {#if order?.named}<p class="hint">The work order named “{order.named}”.</p>{/if}
      {#if order?.notes.length}<ul class="order-notes" aria-label="Notes on the work order">{#each order.notes as note, at (at)}<li><span aria-hidden="true">!</span> {note}</li>{/each}</ul>{/if}
      {@render batchControls()}
      {#if sessions.length}<section class="sheet-row" aria-labelledby={`${formId}-sheet-plan`}><h4 id={`${formId}-sheet-plan`}>Plan</h4><ul class="sheet-pipes" aria-label="Pipelines">{#each sessions as item, index (item.key)}{@const criteria = cleanCriteria(item.criteria)}<li>
        <p class="sheet-title">{item.title}</p>
        {@render startsAfter(item, index)}
        {#if pathway}<p class="hint">{pathway.name}</p>
        {:else}
          {#each tierReasons(item) as reason (reason.stage)}<p class="sheet-why">{reason.stage} on {tierLabel(reason.tier)}: {reason.why}</p>{/each}
        {/if}
        {#if crewRead === 'reading'}<p role="status">Reading your crew…</p>{:else}<details class="sheet-stages" open={sessions.length === 1}><summary>Who does each stage</summary>{@render assignments(item, index)}</details>{/if}
        {#if criteria.length}<details class="sheet-criteria"><summary>{criteria.length} acceptance {criteria.length === 1 ? 'criterion' : 'criteria'}</summary><ul>{#each criteria as one, at (at)}<li>{one}</li>{/each}</ul></details>
        {:else}<p class="hint">No acceptance criteria</p>{/if}
      </li>{/each}</ul></section>{/if}
      {@render steeringRows()}
      </div>
      <aside class="work-side" aria-label="Launch choices">
      {#if sessions.length && (vmBlocker || launch.ready + launch.look + launch.blocked + launch.reading)}<section class="sheet-row" aria-labelledby={`${formId}-sheet-ready`}><h4 id={`${formId}-sheet-ready`}>Ready</h4><div>
        {#if vmBlocker}<p class="launch stop"><span aria-hidden="true">✕</span> <Sentence text={vmBlocker} /></p>{@render vmWayOut()}{/if}
        {#if launch.ready + launch.look + launch.blocked + launch.reading}<p class="launch" class:look={launch.look > 0 || launch.waiting > 0} class:ok={!launch.look && !launch.waiting && !launch.reading}><span aria-hidden="true">{launch.waiting ? '!' : launch.look ? '!' : launch.reading ? '…' : '✓'}</span> On {machine?.host || 'the machine'}: {launch.text}</p>{/if}
      </div></section>{/if}
      {#if sessions.length}<section class="sheet-row" aria-labelledby={`${formId}-sheet-access`}><h4 id={`${formId}-sheet-access`}>Access</h4><div>
        <!-- A new outcome's access is the person's to choose, as when Gaffer plans. Adding to a running outcome keeps the outcome's own. -->
        {#if adding}<p class="sheet-start">Approvals: {adding.yolo ? 'YOLO' : 'Ask me'} · When a stage stops: {adding.automation ? 'Gaffer decides' : 'You decide'}</p>
        {:else}{@render runChoices()}
          <p class="sheet-access"><span>{maxReviews} reviews · {hours} hours{autoReport ? ' · Gaffer reports by itself' : ''}</span> <button class="link" type="button" disabled={busy} bind:this={accessToggle} aria-expanded={launchOpen} onclick={() => launchOpen = !launchOpen}>Change<span class="sr-only"> limits, reports and trust</span></button></p>
          {#if launchOpen}<section class="sheet-launch" aria-label="Limits, reports and trust">
            <div class="access-head"><h4>Limits, reports and trust</h4><button class="btn" type="button" onclick={closeAccess}>Done</button></div>
            {@render launchChoices(false)}
            {#if !limitsOk}<p class="warning" role="status">Choose a whole number of reviews from 1 to 48 and hours from 1 to 168.</p>{/if}
          </section>{/if}
        {/if}
        {#if order}<p class="hint">YOLO, folder trust and merging by itself are yours to choose. A work order cannot turn them on.</p>{/if}
      </div></section>{/if}
      </aside>
      </div>
      <div class="work-foot launch-foot">
        <div class="launch-actions">
        <p class="status" class:warning={sheetHeld || (!adding && !limitsOk)} class:hint={!sheetHeld && (adding || limitsOk)} id={`${formId}-blocker`} role="status"><Sentence text={approveBlocker || (!adding && !limitsOk ? 'Choose a whole number of reviews from 1 to 48 and hours from 1 to 168, under Access above.' : '')} /></p>
        {#if closed || startError}<p class="warning" role="alert" tabindex="-1" bind:this={errorLine}>{closed || startError}</p>{/if}
        {#if sessions.length && (adding ? adding.yolo : yolo)}<strong class="review-policy">YOLO · Agents can run commands and edit files without asking.</strong>{/if}
        <button class="btn" class:primary={!sheetHeld} type="button" disabled={busy || planning || !!approveBlocker || !!closed || (!adding && !limitsOk)} aria-describedby={approveBlocker ? `${formId}-blocker` : undefined} onclick={event => adding ? void addToOutcome() : void review(event)}>{adding ? addLabel : reviewLabel}</button>
        <button class="btn" class:primary={sheetHeld && !batchAgent} class:quiet={!sheetHeld || !!batchAgent} type="button" disabled={busy || !!batchAgent} onclick={() => void editPlan()}>Edit the plan</button>
        {#if !order && !adding}<button class="btn quiet" type="button" disabled={busy || planning} onclick={() => declining = true}>Decline proposal</button>{/if}
        <button class="btn quiet" type="button" disabled={busy} onclick={returnToSource}>Back</button>
      </div>
      </div>
{/snippet}
<!-- A continuation's Tell and Send back sections: each applies only if it is ticked, and only to the stage shown. -->
{#snippet steeringRows()}
      {#if steering.length}<fieldset class="steering"><legend>{steering.length === 1 ? 'An action on a running pipeline' : 'Actions on running pipelines'}</legend>
        <ul>{#each steering as one, at (at)}<li>
          <input type="checkbox" id={`${formId}-steer-${at}`} bind:checked={one.on} disabled={busy} aria-describedby={`${formId}-steer-${at}-text`}/>
          <label for={`${formId}-steer-${at}`}><strong>{steerLabel(one)}</strong> <span class="hint">· {one.stageInHand ? `at ${stageInSentence(one.stageInHand)} now` : 'no stage in hand'}</span></label>
          <p class="steer-text" id={`${formId}-steer-${at}-text`}>{one.text}</p>
        </li>{/each}</ul>
        <p class="hint">Each ticked action is applied only if its pipeline is still at the stage shown. Send backs go first, then tells{sessions.length ? ', then the new pipelines' : ''}.</p>
      </fieldset>{/if}
{/snippet}
<!-- Where the work runs and which agent starts it. A template's launch has no session count, and no repository to clone first. -->
{#snippet planProgress()}
  {#if planPhase}
    {@const planFailed = !planning && !cloning}
    <div class="plan-progress" class:failed={planFailed} {@attach node => node.scrollIntoView({ block: 'nearest' })}>
      <div class="plan-aura" aria-hidden="true"><GafferCompanionAvatar size={38} mood={planFailed ? 'worried' : 'thinking'} lively={!planFailed}/></div>
      <div class="plan-body">
        <div class="plan-rail" aria-hidden="true">{#each planSteps as item, at (item)}<i class:done={planMark(at) === '✓'} class:now={item === planPhase}></i>{/each}</div>
        <ol role="status" aria-label="Gaffer’s progress on the plan">
          {#each planSteps as item, at (item)}
            {@const mark = planMark(at)}
            <li class:done={mark === '✓'} class:failed={mark === '✕'} aria-current={mark === '…' ? 'step' : undefined}><span class="mark" aria-hidden="true">{mark}</span><span>{planStepText(item)}{#if mark === '✓'}<span class="sr-only">, done</span>{:else if mark === '✕'}<span class="sr-only">, failed</span>{/if}</span></li>
          {/each}
        </ol>
        {#if cloning}<div class="plan-foot"><span>{clock(planSeconds)} · A large repository can take a few minutes</span></div>
        {:else if planning}<div class="plan-foot"><span>{clock(planSeconds)} · at most 1:30</span><button class="btn quiet" type="button" onclick={stopPlanning}>Stop</button></div>{/if}
      </div>
    </div>
  {/if}
{/snippet}
<!-- The outcome's text, or the work order: one box, so what is typed or pasted is kept when the way to start changes. -->
{#snippet box(label: string, placeholder: string, templates = false)}
          {#if templates}<div class="label-row"><label for={`${formId}-objective`} aria-label="Outcome">What do you want to achieve?</label><button class="link" type="button" disabled={planning} onclick={() => { pickingId = ''; picking = true }}>Start from a template</button></div>
          {:else}<label for={`${formId}-objective`}>{label}</label>{/if}
          <textarea id={`${formId}-objective`} aria-label={label} bind:value={objective} rows="4" maxlength="65536" {placeholder} disabled={planning || reading} onpaste={pasted} oninput={() => { orderProblems = [] }} bind:this={objectiveBox}></textarea>
          {#if orderProblems.length}<ul class="warning order-problems" aria-label="Problems in the work order" tabindex="-1" bind:this={problemList}>{#each orderProblems as problem, at (at)}<li>{problem.line ? `Line ${problem.line}: ` : ''}{problem.text}</li>{/each}</ul>{/if}
{/snippet}
<!-- What a plan held for want of a place can do about it. The list opens in a new tab: this page keeps the plan, and reads the places again by itself. -->
{#snippet vmWayOut()}
          {#if vmFull}<p class="way-out">
            {#if !runs?.only}<button class="btn" type="button" disabled={busy} onclick={() => { onMachine = true }}>Run on {machine?.host} itself</button>{/if}
            <a class="btn" href="/account/maintenance" target="_blank" rel="noopener">Clean up microVMs<span class="sr-only"> (opens a new tab)</span></a>
          </p>{/if}
{/snippet}
{#snippet runsChoice()}
          {#if runs}
            <RunsChoice id={formId} choice={runs} host={machine?.host ?? ''} {onMachine} from="github" disabled={planning || cloning} onchange={next => { onMachine = next.onMachine }} />
            {#if runs.offer && inVM}
              <p class="hint">Each pipeline gets one of its own when its first stage starts, and only the agents in its template are there.</p>
              <p class="hint">Each microVM clones {github && ghParsed ? `${ghParsed.owner}/${ghParsed.repo}` : projectRepo} from GitHub, so work in {project?.dir ?? 'the project’s folder'} that isn’t on GitHub is not in it. reet destroys a microVM once its pipeline is done, with anything in it that isn’t on GitHub.</p>
            {/if}
          {/if}
{/snippet}
{#snippet repo()}
          {#if github}
            <div class="repo-field">
              <label for={`${formId}-gh-repo`}>Repository</label>
              <RepoField id={`${formId}-gh-repo`} machine={machine ?? undefined} bind:value={ghRepo} problem={ghProblem} disabled={planning || cloning} onleave={() => (ghLeft = true)} onsignedout={() => (planError = 'You were signed out. Sign in again, then try again.')} />
              {#if ghKnown}<p class="hint">Works in your project {ghKnown.name}, {ghKnown.dir}.</p>
              {:else if ghParsed && machine}<p class="hint">reet clones it to {cloneFolder(ghParsed)} on {machine.host} before Gaffer plans. Once the outcome is done reet removes the clone, unless that would lose work.</p>{/if}
            </div>
          {/if}
{/snippet}
<!-- `part` is for the work-order way, where the project is the first step and the rest follows the work order. -->
<!-- A work order sets its own pipelines: the count says so in its place, so nothing below moves. -->
{#snippet sessionsField()}
            {#if !template && (step === 'objective' || !order)}<label class="f-sessions">Sessions{#if bring}<select aria-label="Sessions" disabled><option>Set by the work order</option></select>
            {:else}<select aria-label="Sessions" bind:value={wanted} disabled={planning}>
              {#each Array.from({ length: cap }, (_, n) => n + 1) as n (n)}<option value={n}>Up to {n}</option>{/each}
            </select>{/if}</label>{/if}
{/snippet}
{#snippet where(part: '' | 'project' | 'rest' = '')}
          <div class="where"><div class="pair" class:full={part === ''}>
            {#if part !== 'rest'}<div class="field f-project"><label>Project<select aria-label="Project" bind:value={projectId} onchange={() => { onMachine = false }} bind:this={projectSelect} disabled={planning || cloning} aria-describedby={unmatched && step === 'objective' ? `${formId}-unmatched` : undefined}>
              <option value="">Choose a project…</option>
              {#each projects as item (item.id)}<option value={item.id}>{item.name}{item.machine ? ` · ${item.machine}` : ''}</option>{/each}
              {#if !template && step === 'objective'}<option value={GITHUB}>A repository from GitHub…</option>{/if}
            </select></label>
            {#if unmatched && step === 'objective'}<p class="warning" id={`${formId}-unmatched`} role="status">The work order names “{unmatched}”, which does not match exactly one of your projects. Choose the project it should run in, then read the work order again.</p>{/if}</div>
            {#if github}<label class="f-machine">Machine<select aria-label="Machine" bind:value={ghHost} onchange={() => { onMachine = false }} disabled={planning || cloning || !cloners.length}>
              {#if !ghHost}<option value="" disabled>{cloners.length ? 'Choose a machine…' : 'None can clone'}</option>{/if}
              {#each cloners as item (item.agentId)}<option value={item.agentId}>{item.host}</option>{/each}
            </select></label>{/if}{#if part === ''}{@render sessionsField()}{/if}{/if}
            {#if part !== 'project'}<label>Agent<select aria-label="Agent" bind:value={tool} disabled={planning || !tools.length} onchange={() => { model = ''; effort = ''; source = ''; explicitSource = false }}>
              {#if !tools.length}<option value="">{project ? 'None available' : 'Choose a project first'}</option>{/if}
              {#each tools as id (id)}<option value={id}>{chatToolName(id)}</option>{/each}
            </select></label>
            <label>Model<GafferModelSelect label="Model" {tool} bind:value={model} machine={modelsFor(tool)} source={sourceShown ? chosenSource : ''} {favourites} host={machine?.host ?? ''} disabled={planning || !tool}/></label>
            <label>Effort<select aria-label="Effort" bind:value={effort} disabled={planning || efforts(tool, model).length < 2}>
              {#each efforts(tool, model) as level (level)}<option value={level}>{level ? effortLabel(level) : efforts(tool, model).length < 2 ? `Not offered by this ${efforts(tool).length > 1 ? 'model' : 'agent'}` : 'Agent’s default effort'}</option>{/each}
            </select></label>
            {#if part === 'rest'}{@render sessionsField()}{/if}
            {#if sourceShown}<div class="source-field"><ClineSourceSelect label="Source" value={chosenSource} saved={savedSource} offered={sourceOffered} note={startSource.note} disabled={planning} onchange={pickSource} onsaved={next => savedSource = next} /></div>{/if}{/if}
          </div></div>
          {#if step !== 'objective' && part !== 'project'}{@render latestCode()}{/if}
{/snippet}
{#snippet latestCode()}
          {#if launchesInWorktree && machine && project}
            <div class="latest-field">
              <LatestCodeChoice agentId={machine.agentId} host={machine.host} dir={project.dir} base={project.baseBranch}
                value={latestChoice} disabled={planning} onchange={(choice) => { latestOverride = choice === 'github'; planError = '' }} />
            </div>
          {/if}
{/snippet}
<!-- What the person saved in Gaffer settings: the crew editor starts from it. -->
{#snippet savedCrewBlock()}
          {#if crewRead !== 'reading'}
            <section class="saved-crew" class:quiet={!savedSettings.length} aria-label="Your Gaffer settings">
              {#if savedSettings.length}<div class="saved-crew-head"><h3>Your Gaffer settings</h3><a href="/account/gaffer" aria-label="Edit Gaffer settings">Edit</a></div>{/if}
              {#if savedSettings.length}
                <dl class="saved-crew-list">
                  {#each savedSettings as row (row.tier)}<div>
                    <dt>{row.label}</dt>
                    <dd><span class="saved-part">Agent</span> {chatToolName(row.tool)}<span class="saved-sep" aria-hidden="true">·</span><span class="saved-part">Model</span> {row.model || 'Agent’s default model'}</dd>
                  </div>{/each}
                </dl>
                {#if unavailableCrew.length}<p class="hint" role="status">{unavailableCrew.map(item => `${item.label} uses the outcome’s agent because ${chatToolName(item.tool)} is unavailable on this machine.`).join(' ')}</p>{/if}
              {:else if crewRead === 'failed'}
                <p class="hint">Your Gaffer settings could not be read. Each stage will use the agent and model you choose below. <a href="/account/gaffer">Open Gaffer settings</a>.</p>
              {:else}
                <p class="hint">No crew is saved in <a href="/account/gaffer">Gaffer settings</a> yet.</p>
              {/if}
            </section>
          {/if}
{/snippet}
<!-- What each stage would run on, before the person starts. A blocker here holds the start, for a template as for a plan, and opens the crew editor. -->
{#snippet readinessPanel()}
      {#if vmBlocker || (!(pathway && crewRead === 'reading') && launch.ready + launch.look + launch.blocked + launch.reading)}<section class="readiness" aria-label="Launch readiness">
        {#if vmBlocker}<p class="launch stop"><strong>MicroVM.</strong> <span aria-hidden="true">✕</span> <Sentence text={vmBlocker} /></p>{@render vmWayOut()}{/if}
        {#if !(pathway && crewRead === 'reading') && launch.ready + launch.look + launch.blocked + launch.reading}<p class="launch" class:ok={!launch.blocked && !launch.waiting && !launch.look && !launch.reading} class:look={(launch.look > 0 && !launch.blocked) || (launch.blocked > 0 && launch.waiting === launch.blocked)} class:stop={launch.blocked > launch.waiting}><strong>Launch readiness{machine ? ` on ${machine.host}` : ''}.</strong> <span aria-hidden="true">{launch.blocked > launch.waiting ? '✕' : launch.waiting ? '!' : launch.look ? '!' : launch.reading ? '…' : '✓'}</span> {launch.text}</p>
        {#if launch.causes.length}<ul>{#each launch.causes as cause (cause.text)}<li class={cause.waiting ? 'waiting' : cause.level}>
          <span class="mark" aria-hidden="true">{cause.waiting ? '!' : cause.level === 'blocked' ? '✕' : cause.level === 'look' ? '!' : '·'}</span>
          <span class="text"><strong>{cause.waiting ? 'Waiting to be unlocked' : cause.level === 'blocked' ? 'Cannot start' : cause.level === 'look' ? 'Look at' : 'Note'}</strong> · {cause.machine ? 'Every stage' : pathway ? `Used by ${inWords(cause.stages)}` : `${inWords(cause.crews)} ${cause.crews.length === 1 ? 'crew' : 'crews'}, used by ${inWords(cause.stages)}`}. <Sentence text={cause.text} /></span>
          {#if cause.level !== 'note' && !cause.machine && !pathway && !adding && cause.crews.some(c => CREW_TIERS.some(t => t.label === c))}<button class="btn" type="button" onclick={() => void chooseWho(cause.crews)}>Choose who does what<span class="sr-only"> for the {inWords(cause.crews)} {cause.crews.length === 1 ? 'crew' : 'crews'}</span></button>{/if}
        </li>{/each}</ul>{/if}{/if}
      </section>{/if}
{/snippet}
<!-- What a start may do without asking: always open, on the full review and the short sheet, because saved settings can start
     the last two on. A template carries its own merge choice. -->
{#snippet runChoices(where = '')}
      <fieldset class="approvals"><legend>Approvals</legend>
        <div class="choice" role="radiogroup" aria-label="Approvals">
          <label class:on={!yolo}><input type="radio" name={`${formId}-${where}approvals`} checked={!yolo} disabled={busy} onchange={() => chooseYolo(false)}/>Ask me</label>
          <label class:on={yolo} class:off={!!yoloWhy}><input type="radio" name={`${formId}-${where}approvals`} checked={yolo} disabled={busy || !!yoloWhy} onclick={event => { if (!yolo) { event.preventDefault(); yoloOpen = true } }}/>YOLO</label>
        </div>
        <p class="hint" class:warn={yolo}>{yoloWhy || (yolo ? 'Every session of this outcome starts on YOLO: no agent waits for you to approve commands or file changes, Gaffer takes the decisions, and each pipeline runs to merged unless you change that below. Each start is checked and audited.' : 'Agents ask before running commands. A pipeline waits whenever one is asking, and carries on once you answer. YOLO needs a confirmation.')}</p>
      </fieldset>
      <fieldset class="approvals"><legend>When a stage stops</legend>
        <div class="choice" role="radiogroup" aria-label="When a stage stops">
          <label class:on={!automation}><input type="radio" name={`${formId}-${where}decisions`} checked={!automation} disabled={busy} onchange={() => automation = false}/>I decide</label>
          <label class:on={automation}><input type="radio" name={`${formId}-${where}decisions`} checked={automation} disabled={busy} onchange={() => automation = true}/>Gaffer decides</label>
        </div>
        <p class="hint">{automation ? 'When a stage stops, Gaffer chooses what happens next (review again, tell the agent, move on, a new budget or a new session) and the Factory records what it chose and why, at most three times for a stage. It also answers an agent’s multiple-choice question. Where you agree criteria, it also accepts a delivery or sends it back on its verify stage’s evidence. Each decision is one request to Gaffer’s model. ' + stillYours(yolo, template ? !!templateMerge : autoMerge) + ' You can take the decisions back on the outcome’s card.' : 'When a stage stops, the Factory shows you the choices with a recommendation first, and waits for you.'}</p>
      </fieldset>
      {#if mayMerge && (!template || yolo)}<fieldset class="approvals"><legend>Merge</legend>
        <div class="choice" role="radiogroup" aria-label="Merge">
          <label class:on={!autoMerge}><input type="radio" name={`${formId}-${where}merge`} checked={!autoMerge} disabled={busy} onchange={() => autoMerge = false}/>Wait for me</label>
          <label class:on={autoMerge}><input type="radio" name={`${formId}-${where}merge`} checked={autoMerge} disabled={busy} onchange={() => autoMerge = true}/>By itself when green</label>
        </div>
        <p class="hint">{#if autoMerge}Each pipeline merges once every check passes, no review thread is open and there are no conflicts.{:else}Each pipeline stops at <strong>Ready to merge</strong> and waits for you.{/if}</p>
      </fieldset>{/if}
{/snippet}
<!-- How the work is run: access, limits, approvals, decisions, reporting, merge and trust. -->
{#snippet launchChoices(withRunChoices = true)}
      <div class="access" aria-label="Outcome access review"><p>{template ? 'Starting' : 'Approving'} has the controller start {sessions.length === 1 ? 'this pipeline' : `these ${sessions.length} pipelines`} on {project?.machine || 'the project’s machine'} {yolo ? 'on YOLO' : 'with ordinary approvals (no YOLO)'}, one after another, whether or not this page stays open.{#if yolo}{' '}<strong>On YOLO the agents do not wait for you before running commands or changing files, and that includes what Gaffer asks them to do.</strong>{/if}{' '} Gaffer may then read each one’s recent conversation, including code or logs in it, and queue instructions for its working model. If the provider does not yet allow session data, this enables it. {merging ? 'Gaffer cannot run commands or answer approvals.' : 'Gaffer cannot merge, run commands or answer approvals.'}</p></div>
      {#if !template}<details class="limit-editor"><summary>{maxReviews} reviews · {hours} hours per session <span>Change limits</span></summary>
         <div class="pair two"><label>Review budget<input aria-label="Review budget" type="number" min="1" max="48" step="1" bind:value={maxReviews}/></label><label>Follow for (hours)<input aria-label="Follow for (hours)" type="number" min="1" max="168" step="1" bind:value={hours}/></label></div>
       </details>{/if}
      {#if withRunChoices}{@render runChoices()}{/if}
      <label class="trust"><input type="checkbox" bind:checked={autoReport} disabled={busy}/><span>Have Gaffer report across this outcome by itself when a pipeline finishes or stops, and propose what is missing. Each report is one request to Gaffer’s model, at most six for the outcome; nothing it proposes starts without you.</span></label>
      {#if needsTrust}<label class="trust"><input type="checkbox" bind:checked={trust} disabled={busy}/><span>I trust this folder: {trustNames} may run the plugins and customisations it finds in {project?.dir || 'it'}. {runTools.includes('antigravity') ? 'Google Antigravity needs this to start at all; OpenCode needs it only in a folder that has plugins.' : 'Leave this off and a folder that has any is refused.'}</span></label>{/if}
{/snippet}

<!-- An agent that has left the machine stays in its box, said as missing, so the box is never blank. -->
{#snippet awayAgent(id: string)}{#if id && !tools.includes(id)}<option value={id} disabled>{chatToolName(id)}{tools.length ? ' (missing)' : ''}</option>{/if}{/snippet}
<!-- On the plan step too. Frozen while the plan is being saved: approve() awaits the image uploads before it builds what it sends. -->
<!-- The share of a plan under which a backup takes over. -->
{#snippet balanceField()}
            <div class="balance" role="group" aria-label="When a backup takes over">
              <label for={`${formId}-balance`}>Switch to a backup below</label>
              <span class="percent"><input id={`${formId}-balance`} type="number" inputmode="numeric" min={BALANCE_MIN_PERCENT} max={BALANCE_MAX_PERCENT} step="5" bind:value={balanceBelow} disabled={planning || busy} aria-describedby={`${formId}-balance-unit`} onblur={() => balanceBelow = balancePercent(balanceBelow)}/><span id={`${formId}-balance-unit`}>% of the first choice’s plan left</span></span>
            </div>
{/snippet}
{#snippet crewDetails()}
          <details class="limit-editor crew" bind:this={crewEditor}><summary>{crewTools.every(id => id === tool) && CREW_TIERS.every(item => crew[item.tier].model.trim() === model.trim() && (crew[item.tier].effort ?? '') === effort) ? 'One agent does every stage' : 'A crew does the stages'} <span>Choose who does what</span></summary>
            <p class="hint">Right tool for the job. Each stage has a tier: Heavy for careful judgement, Standard for ordinary building, Light for routine work. Say here which agent, model and effort each tier means. Gaffer’s plan puts a stage on another tier where the work calls for it, and you can change any stage below. Every stage runs in a session of its own.</p>
            <div class="crew-rows">
              {#each CREW_TIERS as item (item.tier)}<div class="crew-row" role="group" aria-label={`${item.label} crew`}>
                <div class="crew-role"><strong>{item.label}</strong><span>{item.does}</span>{#if orderFrom[item.tier]}<span class="crew-from">Suggested by the work order</span>{/if}{#if editedRoles[item.tier]}<button class="link crew-reset" type="button" disabled={planning || busy} aria-label={`Put the ${item.label} crew back to ${savedHere(item.tier) ? 'your saved crew' : 'the outcome’s agent'}`} onclick={() => startTier(item.tier)}>{savedHere(item.tier) ? 'Back to your saved crew' : 'Back to the outcome’s agent'}</button>{/if}</div>
                <span class="crew-slot">First choice</span>
                <select aria-label={`${item.label} agent`} bind:value={crew[item.tier].tool} disabled={planning || busy || !tools.length} onchange={() => { edit(item.tier); const same = crew[item.tier].tool === tool; crew[item.tier].model = same ? model : ''; crew[item.tier].effort = same ? effort : ''; crew[item.tier].source = same ? chosenSource : ''; crewSourceExplicit[item.tier] = false }}>{@render awayAgent(crew[item.tier].tool)}{#each tools as id (id)}<option value={id}>{chatToolName(id)}</option>{/each}</select>
                <GafferModelSelect label={`${item.label} model`} tool={crew[item.tier].tool} bind:value={crew[item.tier].model} machine={modelsFor(crew[item.tier].tool)} source={sourceOf(crew[item.tier])} {favourites} host={machine?.host ?? ''} disabled={planning || busy} onchange={() => edit(item.tier)}/>
                <select aria-label={`${item.label} effort`} bind:value={crew[item.tier].effort} onchange={() => edit(item.tier)} disabled={planning || busy || efforts(crew[item.tier].tool, crew[item.tier].model).length < 2}>{#each efforts(crew[item.tier].tool, crew[item.tier].model) as level (level)}<option value={level}>{level ? `${effortLabel(level)} effort` : efforts(crew[item.tier].tool, crew[item.tier].model).length < 2 ? 'No effort setting' : 'Default effort'}</option>{/each}</select>
                {#if crew[item.tier].tool === 'cline' && machine?.capabilities?.acpProvider}<div class="crew-source"><ClineSourceSelect label={`${item.label} source`} value={crew[item.tier].source ?? ''} saved={crew[item.tier].source || savedSource} offered={sourceOffered} disabled={planning || busy} onchange={next => pickCrewSource(item.tier, next)} onsaved={next => savedSource = next} /></div>{/if}
                <div class="crew-backup" role="group" aria-label={`${item.label} backup`}>
                  <span class="crew-slot">Backup</span>
                  <select aria-label={`${item.label} backup agent`} bind:value={backups[item.tier].tool} disabled={planning || busy || !tools.length} onchange={() => { orderSpares[item.tier] = ''; backups[item.tier].model = ''; backups[item.tier].effort = ''; backups[item.tier].source = ''; if (!backups[item.tier].tool) more[item.tier] = [] }}><option value="">No backup</option>{@render awayAgent(backups[item.tier].tool)}{#each tools as id (id)}<option value={id}>{chatToolName(id)}</option>{/each}</select>
                  {#if backups[item.tier].tool}
                    <GafferModelSelect label={`${item.label} backup model`} tool={backups[item.tier].tool} bind:value={backups[item.tier].model} machine={modelsFor(backups[item.tier].tool)} source={sourceOf(backups[item.tier])} {favourites} host={machine?.host ?? ''} disabled={planning || busy}/>
                    <select aria-label={`${item.label} backup effort`} bind:value={backups[item.tier].effort} disabled={planning || busy || efforts(backups[item.tier].tool, backups[item.tier].model).length < 2}>{#each efforts(backups[item.tier].tool, backups[item.tier].model) as level (level)}<option value={level}>{level ? `${effortLabel(level)} effort` : efforts(backups[item.tier].tool, backups[item.tier].model).length < 2 ? 'No effort setting' : 'Default effort'}</option>{/each}</select>
                    {#if backups[item.tier].tool === 'cline' && machine?.capabilities?.acpProvider}<div class="crew-source"><ClineSourceSelect label={`${item.label} backup source`} value={backups[item.tier].source ?? ''} saved={backups[item.tier].source || savedSource} offered={sourceOffered} disabled={planning || busy} onchange={next => backups[item.tier].source = next} onsaved={next => savedSource = next} /></div>{/if}
                    {#each more[item.tier] as extra, n (n)}
                      <span class="crew-slot">Then</span>
                      <select aria-label={`${item.label} backup ${n + 2} agent`} bind:value={extra.tool} disabled={planning || busy} onchange={() => { orderSpares[item.tier] = ''; if (!extra.tool) more[item.tier] = more[item.tier].filter((_, at) => at !== n); else { extra.model = ''; extra.effort = ''; extra.source = '' } }}><option value="">Remove this backup</option>{@render awayAgent(extra.tool)}{#each tools as id (id)}<option value={id}>{chatToolName(id)}</option>{/each}</select>
                      <GafferModelSelect label={`${item.label} backup ${n + 2} model`} tool={extra.tool} bind:value={extra.model} machine={modelsFor(extra.tool)} source={sourceOf(extra)} {favourites} host={machine?.host ?? ''} disabled={planning || busy}/>
                      <select aria-label={`${item.label} backup ${n + 2} effort`} bind:value={extra.effort} disabled={planning || busy || efforts(extra.tool, extra.model).length < 2}>{#each efforts(extra.tool, extra.model) as level (level)}<option value={level}>{level ? `${effortLabel(level)} effort` : efforts(extra.tool, extra.model).length < 2 ? 'No effort setting' : 'Default effort'}</option>{/each}</select>
                      {#if extra.tool === 'cline' && machine?.capabilities?.acpProvider}<div class="crew-source"><ClineSourceSelect label={`${item.label} backup ${n + 2} source`} value={extra.source ?? ''} saved={extra.source || savedSource} offered={sourceOffered} disabled={planning || busy} onchange={next => extra.source = next} onsaved={next => savedSource = next} /></div>{/if}
                    {/each}
                    {#if orderSpares[item.tier]}<span class="crew-spares-from">{orderSpares[item.tier] === 'order' ? 'Backups named by the work order, for this outcome only.' : 'Your saved backups for this tier are kept.'}</span>{/if}
                    {#if more[item.tier].length < MAX_BACKUPS - 1}<button class="link crew-more" type="button" disabled={planning || busy} aria-label={`Add another backup for ${item.label}`} onclick={() => { orderSpares[item.tier] = ''; more[item.tier] = [...more[item.tier], { tool: tools.find(id => id !== backups[item.tier].tool) ?? tools[0] ?? '', model: '', effort: '' }] }}>Add another backup</button>{/if}
                  {:else}<span class="crew-none">Stages stay on the first choice.</span>{/if}
                </div>
              </div>{/each}
            </div>
            {@render balanceField()}
            <p class="hint">{anyBackup ? `A stage starts on its tier’s backup when the first choice’s plan has under ${balancePercent(balanceBelow)}% left in its tightest window and the backup’s has more. The stage says when that happened and why.` : 'No tier has a backup yet, so every stage runs on its first choice.'} Balancing needs the machine to be able to read the agent’s plan; without figures every stage stays on its first choice.</p>
            {#if CREW_TIERS.some(({ tier }) => orderFrom[tier])}<p class="crew-save"><button class="link" type="button" disabled={planning || busy} onclick={useSavedCrew}>{savedSettings.length ? 'Use my saved crew' : 'Use the outcome’s agent'}</button> <span>The work order’s suggestion is for this outcome only.</span></p>{/if}
            <p class="crew-save"><button class="link" type="button" disabled={planning || busy || crewSaving || !tools.length} onclick={() => void rememberCrew()}>{crewSaving ? 'Saving…' : 'Save as my crew'}</button> <span role="status">{crewNote}</span></p>
          </details>
{/snippet}

<style>
  .batch-controls{display:flex;align-items:center;flex-wrap:wrap;gap:10px;min-width:0}
  .batch-controls summary{cursor:pointer;color:var(--accent-text);padding:12px 0}
  .draft:not([hidden]){display:contents}
  .draft[hidden]{display:none}
  @media(prefers-reduced-motion:no-preference){
    .review-heading,.permissions,.check-pipeline{animation:reveal-review .22s var(--ease-out)}
  }
  @keyframes reveal-review{from{opacity:.55;transform:translateY(5px)}}
  .review-heading{font:500 1.65rem/1.2 var(--serif);margin:0}
  .permissions{margin:0;display:grid;gap:6px}
  .permissions>div{display:grid;grid-template-columns:6.5rem minmax(0,1fr);gap:12px}
  .permissions dt{display:flex;align-items:baseline;color:var(--ink-soft)}.permissions .perm>dt::before{content:'';flex:none;width:7px;height:7px;margin-right:7px;border-radius:50%;background:var(--line-strong)}.permissions .perm[data-tone='good']>dt::before{background:var(--good)}.permissions .perm[data-tone='warn']>dt::before{background:var(--warn)}.permissions .perm[data-tone='info']>dt::before{background:var(--info)}.permissions .perm[data-tone='repo']>dt::before{background:var(--repo)}.permissions dd{margin:0;font-weight:600}
  .permissions+:global(.readiness){padding-top:14px;border-top:1px solid var(--line)}
  .check-pipeline{display:grid;gap:4px;padding:12px 14px;border:1px solid var(--line);border-radius:12px;background:var(--card)}
  .check-pipeline h4{margin:0;font-size:1rem}
  .check-pipeline summary{cursor:pointer;align-content:center;min-height:44px}
  .check-pipeline .row:disabled{opacity:1;cursor:default;background:none}
  /* The dialog's frame never scrolls, only its content (WorkspaceDialog). hidden still lets a scroll into view move it,
     as the low Start from a template on a phone did, pushing the title and Close out of view; clip does not. */
  :global(dialog):has(.outcome){overflow:clip}
  .outcome{display:flex;flex-direction:column;flex:1;gap:14px;min-width:0;font-size:14px;line-height:1.5}p{margin:0;overflow-wrap:anywhere}.hint{color:var(--muted)}.warning{color:var(--bad)}
  .work-grid{min-width:0;align-items:start}.work-main,.work-side{display:grid;gap:14px;min-width:0}
  @media(min-width:900px){.work-side{padding:14px 18px 18px;border-radius:12px;background:var(--card)}}
  form{display:flex;flex-direction:column;flex:1;gap:12px;min-width:0}label{font-weight:600;display:grid;gap:6px;min-width:0}
  textarea,input,select{font:inherit;font-weight:400;color:var(--ink);background:var(--bg);border:1px solid var(--line);border-radius:8px;padding:10px 12px;min-width:0;width:100%;max-width:100%;min-height:44px;box-sizing:border-box}textarea{resize:vertical}
  .pathway-choice{display:contents}
  .repo-field{display:grid;gap:6px;min-width:0}
  .pair{display:grid;grid-template-columns:1fr 1fr;gap:12px;align-items:start}.pair.two{grid-template-columns:1fr 1fr;padding-top:8px}.source-field{min-width:0}.where{container-type:inline-size;min-width:0}@container (min-width:640px){.pair.full{grid-template-columns:repeat(6,minmax(0,1fr))}.full>*{grid-column:span 2}.full>.f-project{grid-column:span 4}.full:has(>.f-machine)>.f-project{grid-column:span 2}.full:not(:has(>.f-sessions))>.f-project{grid-column:span 6}.full:not(:has(>.f-sessions)):has(>.f-machine)>:is(.f-project,.f-machine){grid-column:span 3}.full>.source-field{grid-column:1/-1}}.crew-source{grid-column:1/-1;min-width:0}
  .eyebrow{display:block;font-size:0.875rem;color:var(--muted);margin-bottom:2px}.objective{white-space:pre-wrap}
  .summary{padding:12px 14px;border:1px solid color-mix(in srgb,var(--accent) 28%,var(--line));border-radius:12px;background:color-mix(in srgb,var(--accent) 6%,var(--card))}.summary .eyebrow{color:var(--accent-text);font-weight:600}.access{border-left:2px solid var(--line-strong);padding-left:12px}
  .talk{display:grid;gap:12px;padding:12px;border:1px solid var(--line);border-radius:12px;background:var(--bg)}
  .said{display:grid;gap:2px;min-width:0}.said.you p:last-child{white-space:pre-wrap}.said.gaffer{padding-left:12px;border-left:2px solid var(--line-strong)}
  .declined{padding:10px 14px;border:1px solid var(--line);border-radius:10px;background:var(--tint);font-weight:600}
  .reply{display:grid;gap:8px;border-top:1px solid var(--line);padding-top:14px}
  .starts-after{display:flex;flex-wrap:wrap;align-items:center;gap:8px;min-width:0}.starts-after select{flex:0 1 18rem;width:auto;min-width:0}
  .plan{list-style:none;margin:0;padding:0;display:grid;gap:12px}.plan li{display:grid;gap:8px;padding:12px;border:1px solid var(--line);border-radius:12px;min-width:0}
  .plan-head{display:flex;align-items:center;justify-content:space-between;gap:12px}.link{border:0;background:none;color:var(--accent-text);font:600 14px var(--sans);cursor:pointer;min-height:44px;padding:0 4px}
  .add{justify-self:start}.adding-head{margin:0;font:600 16px/1.4 var(--sans);overflow-wrap:anywhere}
  .route{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px}@media(max-width:640px){.route{grid-template-columns:1fr}}.route-way{position:relative;display:grid;gap:2px;align-content:start;padding:10px 14px 12px;border:1px solid var(--line);border-radius:10px;cursor:pointer}.route-way.on{background:var(--tint);border-color:var(--accent)}.route-way label{display:flex;align-items:center;gap:10px;min-height:28px;line-height:1.3;cursor:pointer}.route-way label::after{content:'';position:absolute;inset:0;border-radius:inherit}.route-way input{position:relative;z-index:1;width:18px;height:18px;min-height:0;margin:0;padding:0;flex:none;accent-color:var(--accent)}.route-way .hint{padding-left:28px;font-size:0.875rem;line-height:1.4}.route-way:has(input:focus-visible){outline:2px solid var(--focus);outline-offset:2px}.route-way:has(input:disabled){cursor:default;opacity:.6}@media(pointer:coarse){.route-way label{min-height:44px}}
  .field{display:grid;gap:6px;min-width:0;align-content:start}.objective-field{display:grid;gap:6px;min-width:0}.label-row{display:flex;align-items:center;justify-content:space-between;gap:12px;min-height:28px}.label-row .link{min-height:28px;font-size:0.875rem}@media(pointer:coarse){.label-row .link{min-height:44px}}
  .order-summary{padding:10px 14px;border:1px solid var(--line);border-radius:10px;background:var(--tint);color:var(--ink)}.order-summary .mark{color:var(--good);font-weight:700}.order-summary:focus-visible,.warning[tabindex]:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
  .order-line{color:var(--ink)}.order-problems{margin:0;padding-left:20px;display:grid;gap:4px;overflow-wrap:anywhere}.order-problems:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
  .order-notes{list-style:none;margin:0;padding:0;display:grid;gap:4px;color:var(--ink-soft)}.order-notes span{color:var(--warn);font-weight:700}
  .limit-editor summary{min-height:44px;display:list-item;align-content:center;cursor:pointer;font-variant-numeric:tabular-nums}.limit-editor summary span{color:var(--accent-text);margin-left:8px}
  .steps{list-style:none;display:flex;gap:6px 8px;flex-wrap:wrap;margin:0;padding:0;color:var(--muted);font-size:0.875rem}.steps li{position:relative;display:flex;align-items:center;gap:8px;padding:3px 10px 3px 4px;border-radius:999px;border:1px solid transparent;transition:background-color .25s var(--ease-out),border-color .25s var(--ease-out),color .25s var(--ease-out)}.steps .n{display:inline-grid;place-items:center;width:22px;height:22px;border-radius:50%;border:1px solid var(--line-strong);font-variant-numeric:tabular-nums;font-size:0.875rem;transition:background-color .25s var(--ease-out),border-color .25s var(--ease-out),color .25s var(--ease-out)}.steps li.done{color:var(--ink-soft)}.steps li.done .n{background:color-mix(in srgb,var(--good) 18%,var(--card));border-color:var(--good);color:var(--good)}.steps li[aria-current]{color:var(--ink);font-weight:600;background:var(--accent-wash);border-color:color-mix(in srgb,var(--accent) 38%,var(--line))}.steps li[aria-current] .n{background:var(--accent);border-color:var(--accent);color:var(--accent-ink)}
  @media(prefers-reduced-motion:no-preference){.steps li[aria-current] .n{animation:step-glow 1.8s ease-in-out infinite}@keyframes step-glow{50%{border-color:color-mix(in srgb,var(--accent) 55%,var(--line))}}}
  .crew-backup{grid-column:1/-1;display:grid;grid-template-columns:subgrid;gap:6px 10px;align-items:start}.crew-slot{align-self:start;line-height:44px;font-size:0.875rem;font-weight:600;color:var(--muted)}.crew-none{grid-column:3/-1;align-self:start;line-height:44px;font-size:0.875rem;color:var(--muted)}.crew-row select{width:100%;min-width:0}
  .balance{display:grid;grid-template-columns:minmax(0,auto) minmax(0,1fr);align-items:center;gap:6px 10px;margin-top:14px;padding-top:14px;border-top:1px solid var(--line)}.balance label{font-weight:600;line-height:1.3}.percent{display:flex;flex-wrap:wrap;align-items:center;gap:6px 10px;color:var(--ink)}.percent input{width:5.5rem;min-height:44px;text-align:right;font-variant-numeric:tabular-nums}.balance+.hint{margin-top:8px}@media(max-width:479px){.balance{grid-template-columns:1fr}}
  .crew-more{grid-column:2/-1;justify-self:start;min-height:44px;font-size:0.875rem}.crew-spares-from{grid-column:2/-1;font-size:0.875rem;color:var(--muted)}.crew-reset{margin-left:auto}
  .saved-crew{display:grid;gap:8px;padding:12px;border:1px solid var(--line);border-radius:10px;background:var(--bg)}
  .saved-crew h3{margin:0;font:600 14px var(--sans)}.saved-crew.quiet{padding:0;border:0;background:none}
  .saved-crew-head{display:flex;align-items:baseline;justify-content:space-between;gap:12px}
  .saved-crew-list{margin:0;display:grid;gap:2px}
  .saved-crew-list>div{display:grid;grid-template-columns:5.5rem minmax(0,1fr);gap:2px 10px;align-items:baseline}
  .saved-crew-list dt{font-weight:600}
  .saved-crew-list dd{margin:0;min-width:0;overflow-wrap:anywhere;color:var(--ink-soft)}
  .saved-part{font-size:0.875rem;color:var(--muted)}
  .saved-sep{margin:0 6px;color:var(--muted)}
  @media(max-width:479px){.saved-crew-list>div{grid-template-columns:4.5rem minmax(0,1fr)}}
  .permissions .runs dd{display:flex;align-items:flex-start;gap:8px}.vm-badge{flex:none;display:inline-grid;place-items:center;width:26px;height:26px;margin-top:-2px;border:1px solid color-mix(in srgb,var(--repo) 45%,var(--line));border-radius:8px;background:color-mix(in srgb,var(--repo) 14%,var(--card));color:var(--repo)}.vm-badge svg{width:16px;height:16px;display:block}
  .launch{--tone:var(--info);margin:0;padding:10px 12px;border:1px solid color-mix(in srgb,var(--tone) 42%,var(--line));border-radius:10px;background:color-mix(in srgb,var(--tone) 9%,var(--card));color:var(--ink-soft);line-height:1.45;overflow-wrap:anywhere}.launch strong{color:var(--ink)}.launch span{color:var(--tone);font-weight:700}.launch.ok{--tone:var(--good)}.launch.look{--tone:var(--warn)}.launch.stop{--tone:var(--bad)}
  .way-out{display:flex;flex-wrap:wrap;gap:8px;margin:0}
  /* Each cause is a row like a stage line: a fixed-width mark, then the text, with its button after it (under it on narrow widths). */
  .readiness{display:grid;gap:6px;min-width:0}.readiness ul{list-style:none;margin:0;padding:0;display:grid;gap:6px}
  .readiness li{display:grid;grid-template-columns:1.5em minmax(0,1fr) auto;gap:2px 10px;align-items:start;min-width:0;font-size:0.875rem;color:var(--muted)}
  .readiness .mark{font-weight:700}.readiness li.blocked .mark{color:var(--bad)}.readiness li.look .mark{color:var(--warn)}.readiness li.waiting .mark,.readiness li.waiting strong{color:var(--muted)}.readiness strong{font-weight:600}.readiness li.blocked strong{color:var(--bad)}
  .readiness li>.btn{align-self:center}
  .status:empty{position:absolute;width:0;height:0;overflow:hidden}
  .sr-only{position:absolute;width:1px;height:1px;padding:0;margin:-1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap;border:0}
  @media(max-width:559px){.readiness li{grid-template-columns:1.5em minmax(0,1fr)}.readiness li>.btn{grid-column:2;justify-self:start}}.stage-splitter{font-size:0.875rem;white-space:nowrap}
  .crew-rows{display:grid;gap:10px;padding-top:6px}.crew-row{display:grid;grid-template-columns:5.5rem minmax(0,1fr) minmax(0,1.25fr) minmax(0,1.05fr);gap:8px 10px;align-items:start}.crew-row+.crew-row{padding-top:12px;border-top:1px solid var(--line)}.crew-source{grid-column:2/-1}.crew-role{grid-column:1/-1;display:flex;flex-wrap:wrap;align-items:baseline;gap:2px 8px;min-width:0}.crew-role span{font-size:0.875rem;color:var(--muted);font-weight:400}
  .stage-pick{display:flex;flex-wrap:wrap;gap:6px}.stage-chip{font:inherit;font-size:0.875rem;min-height:36px;padding:4px 12px;border-radius:999px;border:1px solid var(--line);background:var(--bg);color:var(--muted);cursor:pointer}.stage-chip[aria-pressed=true]{background:var(--tint);border-color:var(--accent);color:var(--ink);font-weight:600}
  /* Each chosen stage with its tier and who that means. One the plan or the person moved off its default is marked, with why. */
  .stage-tiers{margin:8px 0 0;display:grid;gap:6px}.stage-tier{display:grid;grid-template-columns:5.5rem 8rem minmax(0,1fr) auto;align-items:center;gap:2px 10px;padding:6px 8px;border:1px solid var(--line-soft);border-radius:8px}
  .stage-tier.changed,.pathway-stages li.changed{border-color:color-mix(in srgb,var(--accent) 45%,var(--line));background:var(--accent-wash)}.stage-name{font-weight:600}.stage-tiers select{min-height:36px;font:inherit;font-size:0.875rem}
  .stage-tier :global(.ready-line){grid-column:1/-1}.stage-actions{grid-column:3/-1;grid-row:1;justify-self:end;display:flex;flex-wrap:wrap;align-items:center;gap:2px 10px}.stage-action{font-size:0.875rem;white-space:nowrap}.stage-why{grid-column:1/-1;margin:2px 0 0;font-size:0.875rem;color:var(--ink-soft)}
  .custom-pill{display:inline-flex;align-items:center;justify-self:start;padding:4px 10px;border:1px solid var(--accent);border-radius:999px;background:var(--accent-wash);color:var(--accent-text);font-size:0.875rem;font-weight:600}
  .stage-skills{grid-column:1/-1;display:flex;flex-wrap:wrap;align-items:center;gap:4px 8px;margin-top:2px;font-size:0.875rem;color:var(--muted)}
  .skills-label{font-weight:600;color:var(--ink-soft)}.skills-muted{color:var(--muted)}
  .skill-tags{list-style:none;margin:0;padding:0;display:inline-flex;flex-wrap:wrap;gap:4px}
  .skill-tags li{display:inline-flex;align-items:center;gap:0;padding:1px 8px;border:1px solid var(--line);border-radius:999px;background:var(--bg);color:var(--ink);font-size:0.875rem}
  .custom-note{color:var(--accent-text);font-size:0.875rem;font-weight:600}
  .pathway-stages{list-style:none;margin:8px 0 0;padding:0;display:grid;gap:6px}.pathway-stages li{display:grid;gap:2px;padding:6px 8px;border:1px solid var(--line-soft);border-radius:8px;min-width:0}
  .pathway-stage-head{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:2px 10px;min-width:0}
  .pathway-stage{display:flex;flex-wrap:wrap;align-items:baseline;gap:2px 8px;min-width:0}.pathway-stage span{font-size:0.875rem;color:var(--muted)}
  .crew-save{margin:12px 0 0;display:flex;flex-wrap:wrap;align-items:center;gap:4px 12px;font-size:0.875rem;color:var(--muted)}
  @media(max-width:479px){.crew-row{grid-template-columns:1fr}.crew-slot{line-height:1.4;margin-top:4px}.crew-none,.crew-source{grid-column:1/-1}.stage-tier{grid-template-columns:5rem minmax(0,1fr)}.stage-actions{grid-column:1/-1;grid-row:auto;justify-self:start}.stage-action,.stage-splitter{min-height:44px}}@media(pointer:coarse){.stage-chip{min-height:44px}.stage-tiers select{min-height:44px}}
  .approvals{border:0;margin:0;padding:0;display:grid;gap:6px;min-width:0}.approvals legend{font-weight:600;padding:0;margin-bottom:6px}
  .choice{display:inline-flex;border:1px solid var(--line);border-radius:10px;overflow:hidden;justify-self:start}.choice label{display:flex;align-items:center;gap:8px;min-height:44px;padding:0 16px;font-weight:600;cursor:pointer;color:var(--muted)}.choice label+label{border-left:1px solid var(--line)}.choice label.on{background:var(--tint);color:var(--ink)}.choice label.off{cursor:not-allowed;opacity:.6}.choice input{width:18px;height:18px;min-height:0;margin:0;padding:0;accent-color:var(--accent)}
  .hint.warn{color:var(--warn)}
  .launch-result{display:grid;gap:14px;min-width:0}
  .result-head{display:grid;grid-template-columns:auto minmax(0,1fr);align-items:center;gap:12px;padding:14px 16px;border:1px solid color-mix(in srgb,var(--status,var(--accent)) 32%,var(--line));border-radius:14px;background:linear-gradient(135deg,color-mix(in srgb,var(--status,var(--accent)) 9%,var(--card)),var(--card) 68%)}
  .result-head .objective{font:500 clamp(1.15rem,1.8vw,1.45rem)/1.3 var(--serif);overflow-wrap:anywhere}
  .result-head .eyebrow{font:600 0.875rem/1.2 var(--sans);color:var(--muted);margin-bottom:4px}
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
  .merging{margin:0;font-weight:600;color:var(--ink);overflow-wrap:anywhere}.trust{display:flex;align-items:flex-start;gap:10px;font-weight:400;min-height:44px}.trust input{width:20px;height:20px;min-height:0;margin:2px 0 0;flex:none;padding:0;accent-color:var(--accent)}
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
  @media(prefers-reduced-motion:reduce){.steps li,.steps .n,.results li,.results a,.results a svg,.launch-meter i,.plan-rail > i::after{transition:none}.results a:hover svg{transform:none}}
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
  .actions{display:flex;flex-wrap:wrap;gap:8px}.btn{min-height:44px}
  .aside{padding:10px 14px;border:1px solid var(--warn);border-radius:10px;color:var(--ink)}.aside .mark{color:var(--warn);font-weight:700}.aside:focus-visible,.applied:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
  .control-mode{display:flex;gap:4px 12px;flex-wrap:wrap;align-items:baseline;color:var(--ink-soft)}
  .control-mode strong,.edit{color:var(--accent-text)}
  .control-mode.delegated strong{color:var(--repo)}
  .control-mode.external:not(.delegated) strong{color:var(--info)}
  .assignments{container-type:inline-size;min-width:0;margin-top:8px}
  .columns,.row{display:grid;grid-template-columns:minmax(0,2fr) minmax(0,1.3fr) minmax(0,1.6fr) minmax(0,1fr) 44px;align-items:center;gap:10px;padding:9px 6px}
  .columns{color:var(--muted);font-weight:600}
  .assignments ol{list-style:none;margin:0;padding:0}
  .assignment{border-top:1px solid var(--line);overflow-wrap:anywhere}
  .row{scroll-margin-block:12px 150px;width:100%;text-align:left;min-height:52px;font:inherit;color:inherit;background:none;border:0;cursor:pointer;transition:background .16s var(--ease-out)}
  .row:hover,.expanded .row{background:var(--accent-wash)}
  .stage{display:flex;align-items:center;gap:9px}
  .number{flex:none;display:grid;place-items:center;width:26px;height:26px;border:1px solid var(--line-strong);border-radius:50%;font-variant-numeric:tabular-nums}
  .expanded .number{background:var(--accent);color:var(--accent-ink)}
  .stage small{display:block;font-size:.875rem;color:var(--muted)}
  .edit{text-align:right;font-weight:600}
  .details{display:grid;grid-template-columns:minmax(0,1fr);gap:8px;padding:12px 4px}
  .issue{padding:0 6px 10px;color:var(--warn)}
  .issue.warning{color:var(--bad)}
  .review-policy{flex-basis:100%;color:var(--warn)}
  @container (max-width:580px){
    .columns{display:none}
    .row{grid-template-columns:minmax(0,1fr) auto;gap:2px 8px}
    .row>span:nth-child(n+2):nth-child(-n+4){grid-column:1/-1;padding-left:35px;display:grid;grid-template-columns:58px 1fr}
    .row .sr-only{position:static;width:auto;height:auto;clip:auto;clip-path:none;margin:0;color:var(--muted)}
    .edit{grid-area:1/2}
  }
  @media(prefers-reduced-motion:reduce){.row{transition:none}}
  .sheet-head{display:grid;gap:0}
  .sheet-pipes{list-style:none;margin:0;padding:0;display:grid;gap:8px}.sheet-pipes>li{display:grid;gap:2px;padding:10px 14px;border:1px solid var(--line);border-radius:12px;min-width:0}
  .sheet-title{font-weight:600}
  .launch.ok span{color:var(--good)}
  .sheet-why{font-size:0.875rem;color:var(--muted)}
  .sheet-criteria summary,.sheet-stages summary{min-height:44px;display:list-item;align-content:center;cursor:pointer;color:var(--ink-soft)}.sheet-criteria ul{margin:0;padding-left:20px;display:grid;gap:2px}
  .sheet-start{color:var(--ink-soft)}
  .sheet-row{display:grid;gap:6px 16px;min-width:0;padding-top:12px;border-top:1px solid var(--line)}.sheet-row>h4{margin:0;font-size:0.875rem;font-weight:600;color:var(--muted)}.sheet-row>div{display:grid;gap:8px;min-width:0}
  @media(min-width:720px){.sheet-row{grid-template-columns:96px minmax(0,1fr)}}
  .sheet-access{display:flex;flex-wrap:wrap;gap:4px 12px;align-items:baseline;color:var(--ink-soft)}.sheet-access .link{min-height:28px}@media(pointer:coarse){.sheet-access .link{min-height:44px}}
  .access-head{display:flex;justify-content:space-between;align-items:center;gap:12px}.access-head h4{margin:0;font-family:var(--serif);font-size:18px}
  .steering{border:0;margin:0;padding:0;display:grid;gap:6px;min-width:0}.steering legend{font-weight:600;padding:0;margin-bottom:6px}
  .steering ul{list-style:none;margin:0;padding:0;display:grid;gap:8px}
  .steering li{display:grid;grid-template-columns:20px minmax(0,1fr);gap:2px 10px;align-items:start;padding:10px 14px;border:1px solid var(--line);border-radius:12px;min-width:0}
  .steering input{width:20px;height:20px;min-height:0;margin:12px 0 0;padding:0;accent-color:var(--accent)}
  .steering label{display:block;min-height:44px;align-content:center;font-weight:400;cursor:pointer;overflow-wrap:anywhere}.steering label strong{font-weight:600}
  .steer-text{grid-column:2;white-space:pre-wrap;color:var(--ink-soft)}
  .applied{display:grid;gap:8px;padding:14px 16px;border:1px solid color-mix(in srgb,var(--good) 35%,var(--line));border-radius:14px;background:linear-gradient(135deg,color-mix(in srgb,var(--good) 9%,var(--card)),var(--card) 68%)}.applied h3{margin:0;font:600 16px/1.4 var(--sans)}.applied ul{list-style:none;margin:0;padding:0;display:grid;gap:6px}
  .applied li{display:grid;grid-template-columns:20px minmax(0,1fr);gap:8px;overflow-wrap:anywhere}.applied .mark{font-weight:700;color:var(--good);text-align:center}.applied li.missed .mark{color:var(--warn)}
  button:focus-visible,a:focus-visible,summary:focus-visible,select:focus-visible,textarea:focus-visible,input:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
  @media(max-width:559px){.pair,.pair.two{grid-template-columns:1fr}}
  @media(min-width:900px) and (max-height:800px) {
    .outcome .configuration { gap:6px; padding-block:12px }
    .outcome .compose { row-gap:10px }
    .outcome .route-way { padding-block:6px }
  }
  .compose,.work-grid { display:grid; gap:clamp(14px,2vw,32px); grid-template-columns:minmax(0,1fr) }
  .composer,.configuration { display:grid; align-content:start; gap:10px; min-width:0 }
  .configuration { padding:16px 20px; background:var(--card); border-radius:12px }
  .configuration .limit-editor { border-top:1px solid var(--line) }
  .configuration .saved-crew { padding:0; background:none; border:0; gap:4px }
  .configuration .saved-crew-list { font-size:.875rem }
  .configuration .pair>*:only-child,.composer .pair>*:only-child { grid-column:1/-1 }
  .compose h2,.label-row label { font:600 1.125rem/1.4 var(--sans); margin:0 }
  .composer h2:not(:first-child) { margin-top:6px }
  .composer:has(>h2) { gap:8px }
  .composer:has(>h2)>textarea { min-height:6em; background:var(--card) }
  .configuration { align-self:start }
  @media(min-width:900px) and (max-height:800px) {
    .compose .composer:has(>h2) { gap:5px }
    .compose .composer:has(>h2)>textarea { min-height:5em }
  }
  .configuration .crew-row { grid-template-columns:minmax(0,1fr) }
  .configuration :is(.crew-slot,.crew-source,.crew-none,.crew-more,.crew-spares-from) { grid-column:1/-1; line-height:1.5 }
  .configuration .crew-backup { grid-template-columns:minmax(0,1fr) }
  .objective-field { gap:12px }
  textarea { field-sizing:content; min-height:7em; scroll-margin-block:88px }
  .objective-field textarea { font:1rem/1.6 var(--sans); padding:18px; min-height:clamp(220px,35dvh,440px); border-color:var(--line-strong); background:var(--card); border-radius:12px }
  .work-foot button.primary { order:1 }
  .work-side .sheet-row { grid-template-columns:minmax(0,1fr) }
  .work-side .readiness li { grid-template-columns:1.5em minmax(0,1fr) }
  .work-side .readiness li>.btn { grid-column:2; justify-self:start; margin-top:4px }
  .work-side .sheet-row:first-child { padding:0; border:0 }
  .sheet-launch { display:grid; gap:12px }
  @media(min-width:900px) {
    .compose,.work-grid { grid-template-columns:minmax(0,1.85fr) minmax(360px,1fr) }
    .compose { row-gap:16px }
    .compose .pair.full>.f-project { grid-column:1/-1 }
    .configuration .pair { grid-template-columns:repeat(2,minmax(0,1fr)); gap:8px 12px }
    .configuration .pair>* { grid-column:span 1 }
    .configuration .pair.full:has(.f-machine)>.f-machine { grid-column:1/-1 }
  }
  @media(max-width:899px) {
    .configuration { padding:14px }
    .label-row { flex-wrap:wrap; gap:4px }
  }
  @media(max-width:640px) {
    .route-way { padding:8px 12px }
    .route-way label { min-height:26px }
    .route-way .hint { line-height:1.3 }
    /* Back, at the top of the page, does the same unless a plan is being made or read: without it the bar keeps to one row. */
    .foot-actions .cancel,.foot-actions:not(:has(> :not(.cancel))) { display:none }
    .steps { gap:10px }
    .steps li { gap:5px }
    .objective-field textarea { min-height:11em }
  }
</style>

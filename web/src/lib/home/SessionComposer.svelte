<script lang="ts">
  import { gafferTooltip } from '../gafferTooltip'
  import { onMount, tick, untrack } from 'svelte'
  import type { Skill } from '../api'
  import { launchEfforts, effortHelp, launchSource } from '../terminal/launchOptions'
  import { MAX_PROMPT_BYTES, cleanModel, modelSuggestions, toolName, validateDir, validateModel, validatePrompt } from '../agentLaunch'
  import { CATALOGUE, effortLabel } from '../catalogue'
  import ClineMismatch from '../ClineMismatch.svelte'
  import ModelValue from '../ModelValue.svelte'
  import { sourceLabel } from '../clineSource'
  import { shell } from '../dialogShell'
  import { useSkillPrompt } from '../install'
  import { defaultTitle } from '../launchBar'
  import { createFavouriteModels } from '../favouriteModels'
  import { agentDefaults, modelEfforts, modelNamed, modelOptions, modelSaid, modelStatus, resolveLaunchDefaults, starLabel, type MachineModels, type ModelFavourite } from '../models'
  import { saveDraft } from '../sessionBacklog'
  import { insertSkillPrompt } from '../skillPrompt'
  import { chatTrustText, machineModels, machineSkills, refreshMachineModels, structuredAgent, TerminalError, type FolderProject, type TerminalMachine } from '../terminal/api'
  import { cleanDraftOptions, draftOptionRules, ideaProblem, type StartPlace } from '../draftOptions'
  import { vmChoice, yoloRule, type RunsSource } from '../vmHost'
  import RunsChoice from '../RunsChoice.svelte'
  import SlotPicker, { type SlotOption } from '../launch/SlotPicker.svelte'
  import type { DraftImage, SessionDraft } from '../sessionBoard'
  import type { LaunchDefaults } from '../launchBar'
  import FolderBrowser from './FolderBrowser.svelte'
  import SkillPromptPicker from './SkillPromptPicker.svelte'
  import { missingSkills } from '../terminal/skills'
  import { isWorkOrder } from '../gafferOutcome'
  import WorkOrderOffer from '../WorkOrderOffer.svelte'
  import PromptPicker from '../prompts/PromptPicker.svelte'
  import InlinePromptMenu from '../prompts/InlinePromptMenu.svelte'
  import { PromptMenu } from '../prompts/promptMenu.svelte'
  import type { TerminalPrompt } from '../terminal/api'
  import { suggestedAgent, suggestedOptions } from '../terminal/prompts'

  let { draft = null, startNow = false, startCheck, projects, machines, profile, initialProject = '', initialPrompt = '', onsaved, onclose, onerror, onsignedout, onworkorder }: {
    draft?: SessionDraft | null; projects: FolderProject[]; machines: TerminalMachine[]; profile: LaunchDefaults
    /** Refine an idea to start it: it leaves Idea behind, and saving hands it straight on to be started. */
    startNow?: boolean; startCheck?: (place: StartPlace) => string | null
    initialProject?: string
    /** A prompt carried from another way of starting, for a new item: closing without saving asks first, as for typed text. */
    initialPrompt?: string; onsaved: (draft: SessionDraft) => void; onclose: () => void; onerror: (e: unknown) => void
    /** The sign-in has gone, as a read of the favourite models found out. */
    onsignedout?: (e: unknown) => void
    /** A pasted work order goes to Factory's review; without this it is not offered. */
    onworkorder?: (prompt: string, projectId: string) => void
  } = $props()
  const id = $props.id()
  let dialog: HTMLDialogElement, promptInput = $state<HTMLTextAreaElement>()
  let title = $state(''), prompt = $state(''), projectId = $state(''), agentId = $state(''), dir = $state('')
  let tool = $state(''), model = $state(''), effort = $state(''), mode = $state<'project' | 'folder'>('project')
  let idea = $state(false), yolo = $state(false), worktree = $state(false), base = $state(''), chat = $state(true), trust = $state(false)
  let images = $state<DraftImage[]>([]), busy = $state(false), reading = $state(false), message = $state('')
  let browse = $state(false), titleTouched = $state(false)
  let modelButton = $state<HTMLButtonElement>(), effortButton = $state<HTMLButtonElement>(), skillButton = $state<HTMLButtonElement>(), promptButton = $state<HTMLButtonElement>()
  let modelOpen = $state(false), effortOpen = $state(false), skillOpen = $state(false), promptOpen = $state(false), touch = $state(false)
  let modelKey = $state(''), modelRead = $state<MachineModels | null>(null), modelLoading = $state(false), modelReadError = $state('')
  let favourites = $state<ModelFavourite[]>([]), favouriteNote = $state(''), agentEfforts = $state<Record<string, string>>({})
  const life = new AbortController()
  const favs = createFavouriteModels({ signal: life.signal, list: () => favourites, setList: next => { favourites = next }, setNote: note => { favouriteNote = note }, onsignedout: e => onsignedout?.(e), apply: answer => { favourites = answer.favourites ?? []; agentEfforts = answer.efforts ?? agentEfforts } })
  const enabled = CATALOGUE.filter(a => a.enabled)
  const machine = $derived(machines.find(m => m.agentId === agentId))
  // The skills this agent cannot load on the chosen machine. A failed read leaves it empty and blocks nothing.
  let lacking = $state<string[]>([])
  $effect(() => {
    const target = machine?.agentId, agent = tool, chatting = rules.chat, folder = dir
    if (!target || !agent) { lacking = []; return }
    const stop = new AbortController()
    const timer = setTimeout(() => {
      machineSkills(target, agent, chatting, stop.signal, folder).then(answer => { if (!stop.signal.aborted) lacking = answer.missing ?? [] }, () => { if (!stop.signal.aborted) lacking = [] })
    }, 250)
    return () => { clearTimeout(timer); stop.abort() }
  })
  // Images would not go with it, so none may be attached.
  const offerOrder = $derived(!!onworkorder && !images.length && isWorkOrder(prompt))
  const lackingNamed = $derived(missingSkills(prompt, lacking))
  const lackingWhere = $derived(machine && tool ? `${machine.host} for ${toolName(tool)}` : '')
  const bytes = $derived(new TextEncoder().encode(prompt).length)
  const modelTargetKey = $derived(agentId && tool ? `${agentId}\u0000${tool}` : '')
  const modelMachine = $derived(modelKey === modelTargetKey ? modelRead : null)
  const modelShown = $derived(cleanModel(model) ? modelNamed(modelMachine, cleanModel(model)) : { name: 'Agent default', id: '' })
  const efforts = $derived.by(() => modelEfforts(launchEfforts(tool, machine?.capabilities, rules.chat), modelMachine, cleanModel(model), rules.chat))
  const takesEffort = $derived(efforts.length > 1)
  // The default effort fills only where this start and model take it, and comes back when they do again. An untouched
  // form stays untouched.
  $effect(() => {
    const offered = efforts, now = effort
    untrack(() => {
      if (draft || chosen.effort || !applied || tool !== applied.tool) return
      const next = offered.includes(applied.wanted) ? applied.wanted : ''
      if (next === now) return
      const untouched = original === initial()
      effort = next; applied.effort = next
      if (untouched) original = initial()
    })
  })
  const project = $derived(mode === 'project' ? projects.find(p => p.id === projectId) : undefined)
  // Where the item will run: in a fresh reet microVM unless the person says otherwise, wherever the machine offers one.
  let onMachine = $state(false), from = $state<RunsSource>('github')
  const runs = $derived(vmChoice(machine, { repo: project?.origin || project?.remote || '', folder: !!project, project: project?.name, agentIn: project }))
  const inVM = $derived(!!runs?.offer && (!onMachine || !!runs.only))
  // A source that is off for this project is never the one saved. When both are, it is the one that can come on: the folder
  // copy for a project with no repository on GitHub.
  const source = $derived(runs?.sources.find(s => s.id === from && !s.off) ? from : runs && !runs.offer && project && !(project.origin || project.remote) ? 'folder' : runs?.from ?? 'github')
  // An item saved for a VM stays one while this machine cannot say it offers one (offline, not yet read); only picking On the machine changes it.
  // A VM item moved to another machine is not kept for it: that machine is asked for a VM of its own, or the item runs on it.
  const saveVM = $derived(inVM || project?.isolation === 'vm' || !!draft?.vm && !onMachine && agentId === draft.agentId)
  const vmCode = $derived(inVM || !draft?.vm ? source : draft.vmFrom)
  const freshRuns = () => { onMachine = false; from = 'github' }
  // An offline capability read must not turn an existing Gaffer plan into a terminal plan.
  const canPlanChat = $derived(!!structuredAgent(machine?.capabilities, tool) || !!draft?.chat && draft.agentId === agentId && draft.tool === tool)
  // The project keeps agents to a worktree or a microVM, so this is no choice here.
  const isolated = $derived(!!project?.isolation && !saveVM), freshTree = $derived(worktree || isolated)
  // The project does not allow YOLO, so the item is saved on Ask me.
  const yoloOff = $derived(yoloRule(project)), onYolo = $derived(yolo && !yoloOff)
  const rules = $derived(draftOptionRules({ tool, isRepo: !!project?.isRepo, canChat: canPlanChat, chat }))
  // Starting is only offered while the refined item could actually start; saving first would strand it half-done.
  const blocker = $derived(startNow && startCheck ? startCheck({ agentId, tool, projectId: mode === 'project' ? projectId : '', dir, imageCount: images.length, effort, chat: rules.chat }) : null)
  const modelStatusInfo = $derived.by(() => {
    const host = machine?.host ?? ''
    if (!machine) return modelStatus(null, host)
    const blank = (state: MachineModels['state']): MachineModels => ({ tool, state, models: [], more: false, source: '', version: '', fetchedAt: null, checkedAt: null, reason: '', sentence: '' })
    if (!machine.ready) return modelStatus(modelMachine ? { ...modelMachine, state: 'offline', sentence: '' } : blank('offline'), host)
    if (machine.capabilities?.modelsOff) return modelStatus(modelMachine ? { ...modelMachine, state: 'off', sentence: '' } : blank('off'), host)
    if (machine.capabilities && !machine.capabilities.models) return modelStatus(modelMachine ? { ...modelMachine, state: 'update', sentence: '' } : blank('update'), host)
    if (!modelMachine) return modelStatus(null, host)
    return modelStatus(modelMachine, host)
  })
  const modelStatusLine = $derived.by(() => {
    if (!modelTargetKey) return ''
    if (modelLoading) return `Reading ${machine?.host || 'the machine'}’s models…`
    const failure = modelKey === modelTargetKey ? modelReadError : ''
    const ageWord = modelMachine?.state === 'failed' ? 'Checked' : 'Read'
    const line = [failure || modelStatusInfo.sentence, !failure && modelStatusInfo.age ? `${ageWord} ${modelStatusInfo.age}.` : ''].filter(Boolean).join(' ')
    return [line, favouriteNote].filter(Boolean).join(' ')
  })
  const modelStatusAction = $derived.by(() => {
    if (!modelTargetKey || !modelStatusInfo.canRefresh || !machine?.ready || !machine.capabilities?.models || machine.capabilities.modelsOff) return undefined
    return { label: 'Refresh', onclick: () => void refreshModels(), disabled: modelLoading }
  })
  const initial = () => JSON.stringify({ onMachine, from, title, prompt, projectId, agentId, dir, tool, model, effort, mode, images, idea, yolo, worktree, base, chat, trust })
  let original = '', confirmClose = $state(false)

  // What defaults() last set, so a late favourites list can tell whether the person has chosen since.
  let applied: { project: FolderProject | undefined; explicitAgent: string; tool: string; model: string; effort: string; /** The default effort, whether or not this start takes it. */ wanted: string } | null = null
  // What the person has picked since defaults() last ran: a saved prompt's suggestions leave those alone.
  let chosen = { agent: false, model: false, effort: false }
  function defaults(project?: FolderProject, explicitAgent = '') {
    chosen = { agent: !!explicitAgent, model: false, effort: false }
    const input = { explicitAgent, project, account: profile, availableAgents: enabled.map(a => a.id) }
    const favouriteDefault = agentDefaults(favourites, agentEfforts).find(f => f.tool === resolveLaunchDefaults(input).agent) ?? null
    const resolved = resolveLaunchDefaults({ ...input, favouriteDefault })
    tool = resolved.agent; model = resolved.model; effort = resolved.effort
    applied = { project, explicitAgent, tool, model, effort, wanted: effort }
  }
  function chooseProject() {
    const p = projects.find(p => p.id === projectId)
    if (!p) return
    agentId = p.host; dir = p.dir; browse = false; defaults(p); freshRuns()
    worktree = p.worktreeDefault === 'yes' ? true : p.worktreeDefault === 'no' ? false : profile.worktreesByDefault !== false
    base = ''; trust = false
  }
  function changeMode(next: 'project' | 'folder') {
    mode = next; browse = false; freshRuns()
    if (next === 'project') { if (projectId) chooseProject() }
    else { projectId = ''; agentId ||= machines[0]?.agentId ?? '' }
  }
  $effect(() => {
    if (!titleTouched) title = defaultTitle(prompt)
  })
  $effect(() => {
    const key = modelTargetKey, target = agentId, agent = tool
    if (!key || !target || !agent || !machine?.ready) { modelLoading = false; return }
    if (untrack(() => modelKey === key && (modelLoading || modelRead))) return
    untrack(() => { void readModels(target, agent, key) })
  })
  onMount(() => {
    touch = matchMedia('(pointer: coarse)').matches
    const loaded = favs.load()
    if (draft) {
      title = draft.title; prompt = draft.prompt; projectId = draft.projectId; agentId = draft.agentId; dir = draft.dir
      tool = draft.tool; model = draft.model; effort = draft.effort; images = [...(draft.images ?? [])]
      idea = !startNow && draft.idea === true; yolo = draft.yolo === true; worktree = draft.worktree === true; base = draft.base ?? ''; chat = draft.chat === true; trust = draft.trust === true
      chosen = { agent: true, model: true, effort: true }
      const entry = CATALOGUE.find(agent => agent.id === tool)
      if (draft.chat ? entry?.chatEffort === false : !entry?.effort) effort = ''
      mode = projectId ? 'project' : 'folder'; titleTouched = true
      onMachine = !draft.vm; from = draft.vmFrom === 'folder' ? 'folder' : 'github'
    } else {
      projectId = initialProject || ''
      mode = projects.length ? 'project' : 'folder'
      if (projectId) chooseProject()
      else { agentId = machines[0]?.agentId ?? ''; defaults() }
      // The favourites arrive after this first paint. A new item takes their default then, unless the person has chosen since.
      void loaded.then(ok => {
        if (!ok || !applied || tool !== applied.tool || model !== applied.model || effort !== applied.effort) return
        const untouched = original === initial()
        defaults(applied.project, applied.explicitAgent)
        if (untouched) original = initial()
      })
    }
    original = initial()
    if (!draft && initialPrompt) prompt = initialPrompt
    dialog.showModal()
    return () => life.abort()
  })

  function failedModels(agent: string, sentence: string, previous: MachineModels | null): MachineModels {
    return previous
      ? { ...previous, state: 'failed', sentence, checkedAt: Date.now() }
      : { tool: agent, state: 'failed', models: [], more: false, source: '', version: '', fetchedAt: null, checkedAt: Date.now(), reason: '', sentence }
  }
  async function readModels(target: string, agent: string, key: string) {
    modelLoading = true
    modelReadError = ''
    try {
      const next = await machineModels(target, agent, life.signal)
      if (life.signal.aborted || modelTargetKey !== key) return
      modelRead = next
      modelKey = key
    } catch {
      if (life.signal.aborted || modelTargetKey !== key) return
      const sentence = `Couldn’t read ${machine?.host || 'the machine'}’s models just now. Favourites and suggestions still work.`
      modelRead = failedModels(agent, sentence, modelRead)
      modelKey = key
      modelReadError = sentence
    } finally {
      if (!life.signal.aborted && modelTargetKey === key) modelLoading = false
    }
  }
  async function refreshModels() {
    const key = modelTargetKey, target = agentId, agent = tool
    if (!key || !target || !agent || modelLoading) return
    const before = modelKey === key ? modelRead : null
    modelLoading = true
    modelReadError = ''
    try {
      const next = await refreshMachineModels(target, agent, life.signal)
      if (life.signal.aborted || modelTargetKey !== key) return
      modelRead = next.state === 'offline' && before ? { ...next, models: before.models, fetchedAt: before.fetchedAt } : next
      modelKey = key
    } catch (e) {
      if (life.signal.aborted || modelTargetKey !== key) return
      const sentence = (e as { status?: number })?.status === 429 ? 'Slow down a moment, then try again. The last list is still here.'
        : (e as { status?: number })?.status === 409 ? 'Another read is already running. Try again in a moment. The last list is still here.'
        : `Couldn’t refresh ${machine?.host || 'the machine'}’s models. The last list is still here.`
      modelRead = before
      modelKey = key
      modelReadError = sentence
    } finally {
      if (!life.signal.aborted && modelTargetKey === key) modelLoading = false
    }
  }
  // The billing source the item is saved with (Cline).
  const modelSource = $derived(draft && draft.agentId === agentId && draft.tool === tool && draft.chat === true && rules.chat ? draft.provider ?? '' : launchSource(tool, rules.chat, machine?.capabilities, profile.defaultClineSource ?? ''))
  function modelOptionsFor(): SlotOption[] {
    if (!tool) return []
    return modelOptions({
      tool, current: cleanModel(model), machine: modelMachine, favourites, recent: [], suggestions: modelSuggestions(tool),
      selectedModel: cleanModel(model), host: machine?.host ?? '', agentName: toolName(tool), source: modelSource, sourceName: sourceLabel(modelSource),
    }).map(option => option.value === '' ? option : {
      ...option, starLabel: starLabel(tool, option.value, !!option.starred), onstar: () => { void favs.star(tool, option.value, !!option.starred) },
    })
  }
  function pickModel(value: string) {
    model = value; chosen.model = true
    if (!efforts.includes(effort)) { effort = ''; chosen.effort = false }
  }
  function effortOptionsFor(): SlotOption[] {
    return efforts.map(value => ({ value, label: effortLabel(value) || 'Agent default' }))
  }
  function useSkill(skill: Skill) {
    const text = useSkillPrompt(skill)
    if (!text) { message = 'That skill has no name to use it by.'; return }
    const start = promptInput?.selectionStart ?? prompt.length
    const end = promptInput?.selectionEnd ?? start
    const inserted = insertSkillPrompt(prompt, text, start, end)
    const firstPrompt = prompt.trim() === '' && !titleTouched
    prompt = inserted.text
    if (firstPrompt) { title = skill.name; titleTouched = true }
    void tick().then(() => {
      if (!promptInput) return
      promptInput.focus()
      promptInput.setSelectionRange(inserted.caret, inserted.caret)
    })
  }
  // A saved prompt's suggested agent, model and effort are set as the person's own picks are, by the Start dialog's rule.
  function applyPromptSuggestions(item: TerminalPrompt) {
    const agent = suggestedAgent(item, chosen, enabled.map(a => a.id))
    if (agent) defaults(project, agent)
    const next = suggestedOptions(item, tool, chosen, efforts)
    if (next.model) { model = next.model; chosen.model = true }
    if (next.effort) { effort = next.effort; chosen.effort = true }
  }
  function usePrompt(result: { prompt: TerminalPrompt; text: string; unresolved?: string[] }) {
    const { prompt: item, text } = result
    const start = promptInput?.selectionStart ?? prompt.length
    const end = promptInput?.selectionEnd ?? start
    const inserted = insertSkillPrompt(prompt, text, start, end)
    if (new TextEncoder().encode(inserted.text).length > MAX_PROMPT_BYTES) { message = `That prompt is too long. Keep it under ${MAX_PROMPT_BYTES.toLocaleString('en-GB')} bytes.`; return }
    const firstPrompt = prompt.trim() === '' && !titleTouched
    applyPromptSuggestions(item)
    prompt = inserted.text
    if (firstPrompt) { title = item.title; titleTouched = true }
    if (result.unresolved?.length) message = `${result.unresolved.join(', ')} ${result.unresolved.length === 1 ? 'was' : 'were'} not known here; ${result.unresolved.length === 1 ? 'it stays' : 'they stay'} as written.`
    void tick().then(() => {
      if (!promptInput) return
      promptInput.focus()
      promptInput.setSelectionRange(inserted.caret, inserted.caret)
    })
  }
  // The same prompts are reachable with a backslash token in the prompt field.
  const promptMenu = new PromptMenu(() => busy || reading)
  const promptContext = $derived({ project: project?.name, branch: project?.baseBranch || base || '', folder: project?.dir || dir || '', sessionTitle: title })
  function typedPrompt(event: Event) {
    const input = event.currentTarget as HTMLTextAreaElement
    prompt = input.value; message = ''
    promptMenu.typed(input.value, input.selectionStart ?? input.value.length)
  }
  function pickPrompt(result: { prompt: TerminalPrompt; text: string; unresolved: string[] }) {
    const out = promptMenu.insert(prompt, result.text, MAX_PROMPT_BYTES)
    if (!out) return
    if ('error' in out) { message = out.error; return }
    const firstPrompt = prompt.trim() === '' && !titleTouched
    applyPromptSuggestions(result.prompt)
    prompt = out.draft
    if (firstPrompt) { title = result.prompt.title; titleTouched = true }
    message = result.unresolved.length ? `${result.unresolved.join(', ')} ${result.unresolved.length === 1 ? 'was' : 'were'} not known here; ${result.unresolved.length === 1 ? 'it stays' : 'they stay'} as written.` : ''
    void tick().then(() => { promptInput?.focus(); promptInput?.setSelectionRange(out.caret, out.caret) })
  }
  function close() {
    if (busy || reading) return
    if (original !== initial()) { confirmClose = true; void tick().then(() => { const b = dialog?.querySelector<HTMLElement>('.discard'); b?.scrollIntoView({ block: 'nearest' }); b?.querySelector<HTMLElement>('button')?.focus() }); return }
    onclose()
  }
  async function attach(files: File[]) {
    if (reading || busy) return
    reading = true; message = ''
    try {
      const next = [...images]
      for (const file of files) {
        if (next.length >= 4) throw new Error('Keep up to four reference images.')
        if (!['image/png', 'image/jpeg', 'image/gif', 'image/webp'].includes(file.type) || file.size <= 0 || file.size > 5 << 20) throw new Error('Choose a PNG, JPEG, GIF or WebP image up to 5 MB.')
        const data = await new Promise<string>((resolve, reject) => { const r = new FileReader(); r.onload = () => resolve(String(r.result)); r.onerror = reject; r.readAsDataURL(file) })
        next.push({ name: file.name, data })
        if (next.reduce((sum, im) => sum + (im.data.length - im.data.indexOf(',') - 1) * 3 / 4, 0) > 10 << 20) throw new Error('Keep the attached images under 10 MB together.')
      }
      images = next
    } catch (e) { message = e instanceof Error ? e.message : "Couldn't read that image." }
    finally { reading = false }
  }
  async function save(event: SubmitEvent) {
    event.preventDefault(); if (busy || reading) return
    const why = mode === 'project' && !projectId ? 'Choose a project.' : !agentId ? 'Choose a machine.' : idea ? ideaProblem({ idea, title, prompt }) || (prompt.trim() ? validatePrompt(tool, prompt) : null) || validateModel(model) || (dir ? validateDir(dir) : null) : !prompt.trim() ? 'Describe what the agent should do.' : validatePrompt(tool, prompt) || validateModel(model) || (dir ? validateDir(dir) : null)
    if (why) { message = offerOrder && why === validatePrompt(tool, prompt) ? 'A work order is not a prompt, so it cannot be saved here. Choose Review the work order.' : why; return }
    if (saveVM && vmCode === 'folder' && !(mode === 'project' && projectId)) { message = 'Copying a folder needs a project. Choose one, or choose Latest from GitHub.'; return }
    const retainedNativeEffort = !startNow && draft?.chat && rules.chat && draft.agentId === agentId && draft.tool === tool && draft.effort === effort
    if (effort && !efforts.includes(effort) && !retainedNativeEffort) { message = 'Choose an effort offered by this machine, or Agent default.'; return }
    if (blocker) { message = blocker; return }
    busy = true; message = ''
    // The composer has no control for the source, so a saved Cline chat keeps its own; only a new item, or one whose machine, agent or chat choice changed, takes the account default.
    const provider = modelSource
    try {
      const saved = await saveDraft({ title: title.trim() || defaultTitle(prompt), prompt, idea, projectId: mode === 'project' ? projectId : '', agentId, dir, tool, model: model.trim(), effort, provider, ...cleanDraftOptions({ tool, isRepo: !!project?.isRepo, canChat: canPlanChat, chat, worktree: freshTree, base, trust, yolo: onYolo }), vm: saveVM, vmFrom: saveVM ? vmCode : undefined, images, version: draft?.version ?? 0 }, draft?.id, AbortSignal.timeout(20_000))
      onsaved(saved)
    } catch (e) { onerror(e); message = e instanceof TerminalError ? e.message : "Couldn't save this session. Your draft is still here." }
    finally { busy = false }
  }
</script>

<dialog bind:this={dialog} use:shell aria-labelledby={`${id}-heading`} oncancel={e => { e.preventDefault(); close() }}>
  <form onsubmit={save}>
    <header data-shell-head>
      <div><span class="eyebrow">{startNow ? 'Ready when you are' : 'Plan your next move'}</span><h2 id={`${id}-heading`}>{startNow ? 'Turn this idea into a session' : draft ? 'Edit session' : 'A little planning. Proper progress.'}</h2><p data-shell-aside>{startNow ? 'Add the brief, check who’s on the job, then start it.' : 'Give your agent a clear brief. Start it when you’re ready.'}</p></div>
      <button type="button" class="close" data-shell-close aria-label="Close session composer" onclick={close} disabled={busy || reading}><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 6l12 12M18 6L6 18" /></svg></button>
    </header>
    <div class="body" data-shell-body>
      {#if confirmClose}
        <div class="discard" role="alert" style="position: sticky; top: 0; z-index: 3"><strong>Discard your unsaved changes?</strong><div><button type="button" class="btn" onclick={() => confirmClose = false}>Keep editing</button><button type="button" class="btn" onclick={onclose}>Discard changes</button></div></div>
      {/if}
      {#if startNow && blocker}
        <div class="blocked" role="note" style="position: sticky; top: 0; z-index: 3"><strong>Can’t start yet.</strong> {blocker}</div>
      {/if}
      <fieldset disabled={busy || reading}>
        {#if !startNow}<label class="idea-toggle"><input type="checkbox" bind:checked={idea} /> <span><strong>Just capture an idea</strong><small>A placeholder so you don’t forget. Choose Start on it later and you’ll add the prompt then.</small></span></label>{/if}
        <label class="field"><span>Session title <small>{idea ? 'Required if there’s no note' : 'Optional · suggested from your prompt'}</small></span><input aria-label="Session title" bind:value={title} oninput={() => titleTouched = true} maxlength="80" placeholder="A short name for this piece of work" /></label>
        <label class="field"><span>{idea ? 'Note' : 'Prompt'} <em>{idea ? 'Optional' : 'Required'}</em></span><textarea bind:this={promptInput} aria-label="Prompt" bind:value={prompt} rows="6" required={!idea} placeholder={idea ? 'A rough note is plenty. You can turn it into a full prompt later.' : 'What should the agent do? Include the context, the outcome you want, and anything it should keep in mind.'} oninput={typedPrompt} onkeydown={event => promptMenu.keys(event)} onblur={() => promptMenu.close(false)} onpaste={e => { const files = Array.from(e.clipboardData?.files ?? []); if (files.length) { e.preventDefault(); void attach(files) } }}></textarea></label>
        {#if promptMenu.trigger}<InlinePromptMenu inline bind:this={promptMenu.el} prompts={promptMenu.library?.prompts ?? []} skills={promptMenu.library?.skills ?? {}} query={promptMenu.trigger.query} context={promptContext} loading={promptMenu.loading} error={promptMenu.error} oninsert={pickPrompt} onclose={() => promptMenu.close(false)} />{/if}
        {#if offerOrder}<div class="order"><WorkOrderOffer kept={!!draft} onreview={() => onworkorder?.(prompt, mode === 'project' ? projectId : '')} /></div>{/if}
        {#if lackingNamed.length && machine}<p class="hint missing-skills" role="status" data-missing-skills><span aria-hidden="true">!</span> {machine.host} does not have these skills for {toolName(tool)} yet: {lackingNamed.join(', ')}. The agent will not find them.</p>{/if}
        <div class="prompt-foot"><div class="prompt-actions"><label class="attach"><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 5v14M5 12h14" /></svg>Attach images<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" multiple disabled={reading} onchange={e => { void attach(Array.from(e.currentTarget.files ?? [])); e.currentTarget.value = '' }} /></label><button type="button" class="skill-add" bind:this={promptButton} aria-haspopup="dialog" aria-expanded={promptOpen} onclick={() => { promptMenu.close(false); promptOpen = true }}><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 5v14M5 12h14" /></svg>Use a prompt</button><button type="button" class="skill-add" bind:this={skillButton} aria-haspopup="listbox" aria-expanded={skillOpen} onclick={() => skillOpen = !skillOpen}><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 5v14M5 12h14" /></svg>Use a skill</button></div><span class="count" class:over={bytes > MAX_PROMPT_BYTES}>{bytes.toLocaleString()} / {MAX_PROMPT_BYTES.toLocaleString('en-GB')} bytes</span></div>
        {#if images.length}<div class="images">{#each images as image, i}<div class="image"><img src={image.data} alt={image.name} /><span>{image.name}</span><button type="button" aria-label={`Remove ${image.name}`} onclick={() => { images = images.filter((_, index) => index !== i); message = '' }}><svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 6l12 12M18 6L6 18" /></svg></button></div>{/each}</div>{/if}
        <div class="section-title">Where should it work?</div>
        <div class="mode" role="group" aria-label="Session location"><button type="button" class:on={mode === 'project'} onclick={() => changeMode('project')}>In a project</button><button type="button" class:on={mode === 'folder'} onclick={() => changeMode('folder')}>Machine & folder</button></div>
        {#if mode === 'project'}
          <label class="field"><span>Project</span><select aria-label="Project" bind:value={projectId} onchange={chooseProject} required><option value="" disabled>Choose a project</option>{#each projects as project}<option value={project.id}>{project.name} · {machines.find(m => m.agentId === project.host)?.host ?? project.machine}</option>{/each}</select></label>
          {#if !projects.length}<p class="hint">Add a project from Home, or choose Machine & folder.</p>{/if}
          {#if projectId}<p class="location">{machine?.host ?? agentId} <span> / </span><code>{dir}</code></p>{/if}
        {:else}
          <label class="field"><span>Machine</span><select aria-label="Machine" bind:value={agentId} required onchange={() => { dir = ''; browse = false; freshRuns() }}><option value="" disabled>Choose a machine</option>{#each machines as m}<option value={m.agentId}>{m.host}{m.ready ? '' : ' · offline'}</option>{/each}</select></label>
          <label class="field"><span>Folder <small>Leave empty for the machine’s home folder</small></span><div class="folder"><input aria-label="Folder" bind:value={dir} placeholder="/home/you/project" /><button type="button" class="btn" disabled={!machine?.ready || !machine.capabilities?.browse || machine.capabilities.browseOff} onclick={() => browse = !browse}>Browse</button></div></label>
          {#if browse && machine}<FolderBrowser agentId={machine.agentId} host={machine.host} session={id} start={dir} chosen={dir} serial={job => job()} onuse={picked => { dir = picked.path; browse = false }} />{/if}
        {/if}
        <div class="section-title">Who’s on the job?</div>
        <div class="settings"><label class="field"><span>Agent</span><select aria-label="Agent" bind:value={tool} onchange={() => defaults(project, tool)}>{#each enabled as agent}<option value={agent.id}>{agent.name}</option>{/each}</select></label>
        <div class="field"><span>Model</span><button type="button" class="picker" bind:this={modelButton} aria-label={`Model: ${modelSaid(modelShown)}`} aria-haspopup="listbox" aria-expanded={modelOpen} disabled={busy || reading || !tool} onclick={() => modelOpen = !modelOpen}><ModelValue {...modelShown} /><span class="chev" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 9l6 6 6-6" /></svg></span></button>
          <ClineMismatch list={modelMachine} source={modelSource} model={cleanModel(model)} disabled={busy} onuse={pickModel} /></div>
        <div class="field"><span>Effort</span><button type="button" class="picker" bind:this={effortButton} aria-label={`Effort: ${effortLabel(effort) || 'Agent default'}`} aria-haspopup="listbox" aria-expanded={effortOpen} disabled={busy || reading || !takesEffort && !effort} title={effortHelp(tool, machine?.capabilities, rules.chat, efforts)} onclick={() => effortOpen = !effortOpen}><span class="value">{effortLabel(effort) || 'Agent default'}</span>{#if takesEffort}<span class="chev" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6 9l6 6 6-6" /></svg></span>{/if}</button></div></div>
        <p class="hint effort-hint">{effortHelp(tool, machine?.capabilities, rules.chat, efforts)}</p>
        <div class="section-title">How should it run?</div>
        <div class="options">
          <RunsChoice {id} choice={runs} host={machine?.host ?? ''} {onMachine} from={source} onchange={next => { onMachine = next.onMachine; from = next.from }} />
          <div class="field"><span>Approvals</span><div class="mode" role="group" aria-label="Approvals"><button type="button" class:on={!onYolo} aria-pressed={!onYolo} onclick={() => yolo = false}>Ask me</button><button type="button" class:on={onYolo} aria-pressed={onYolo} disabled={!!yoloOff} aria-describedby={yoloOff ? `${id}-yolo-off` : undefined} onclick={() => yolo = true}>YOLO</button></div>{#if yoloOff}<p class="hint" id={`${id}-yolo-off`}>{yoloOff}</p>{/if}</div>
          {#if rules.showChat}<div class="field"><span>Opens in</span><div class="mode" role="group" aria-label="Opens in"><button use:gafferTooltip type="button" class:on={chat} aria-pressed={chat} onclick={() => chat = true}>Chat</button><button type="button" class:on={!chat} aria-pressed={!chat} onclick={() => chat = false}>{toolName(tool)} TUI</button></div></div>{/if}
          {#if rules.showWorktree}<label class="check"><input type="checkbox" bind:checked={() => freshTree, v => { worktree = v }} disabled={isolated} /> Start in a fresh worktree{#if isolated} <small>This project requires it</small>{/if}</label>
            {#if freshTree}<label class="field"><span>Base branch <small>Optional · leave empty for the default</small></span><input aria-label="Base branch" bind:value={base} placeholder="main" maxlength="200" /></label>{/if}{/if}
          {#if rules.showTrust}<label class="check"><input type="checkbox" bind:checked={trust} /> {chatTrustText(tool)}</label>{/if}
        </div>
        {#if rules.chat && !structuredAgent(machine?.capabilities, tool)}<p class="hint">Gaffer is saved for this plan. Reconnect or update this machine before starting it.</p>{/if}
        {#if onYolo}<p class="hint yolo-hint" role="note">YOLO is saved as a plan only. You’ll be asked to confirm, with the account and machine checks, when you start it.</p>{/if}
        {#if startNow}<p class="hint">Starting saves this to your backlog first, so nothing is lost if the session can’t start.</p>
        {:else}<p class="hint">{machine && !machine.ready ? 'This machine is offline. You can save now and start when it reconnects.' : 'Saving to the backlog keeps everything ready for later.'}</p>{/if}
      </fieldset>
      {#if message}<p class="error" role="alert">{message}</p>{/if}
    </div>
    <footer data-shell-foot><span>{reading ? 'Reading images…' : 'Your prompt and images are saved to your account.'}</span><button type="button" class="btn" onclick={close} disabled={busy || reading}>Cancel</button><button class="btn primary" disabled={busy || reading || bytes > MAX_PROMPT_BYTES || !machines.length || !!blocker} aria-busy={busy}>{busy ? (startNow ? 'Starting…' : 'Saving…') : startNow ? 'Start session' : draft ? 'Save changes' : idea ? 'Save idea' : 'Add to backlog'}</button></footer>
  </form>
  {#if modelOpen}
    <SlotPicker label="Model" options={modelOptionsFor()} value={model} sheet={touch} opener={modelButton ?? null}
      filter="Filter models" status={modelStatusLine} statusAction={modelStatusAction}
      other={{ label: 'Other…', field: 'Model name', validate: validateModel }}
      onpick={value => { modelOpen = false; pickModel(value) }} onclose={() => modelOpen = false} />
  {/if}
  {#if effortOpen}
    <SlotPicker label="Effort" options={effortOptionsFor()} value={effort} sheet={touch} opener={effortButton ?? null}
      onpick={value => { effort = value; chosen.effort = true; effortOpen = false }} onclose={() => effortOpen = false} />
  {/if}
  {#if skillOpen}
    <SkillPromptPicker opener={skillButton ?? null} sheet={touch} missing={lacking} where={lackingWhere} oninsert={useSkill} onclose={() => skillOpen = false} />
  {/if}
  {#if promptOpen}<PromptPicker opener={promptButton ?? null} sheet={touch} context={{ project: project?.name, branch: project?.baseBranch || base || '', folder: project?.dir || dir || '', sessionTitle: title }} oninsert={usePrompt} onclose={() => { promptOpen = false; void tick().then(() => promptInput?.focus()) }} />{/if}
</dialog>

<style>
  dialog { width: min(760px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); overflow: hidden; padding: 0; border: 1px solid var(--line-strong); border-radius: 16px; background: var(--card); color: var(--ink); box-shadow: 0 24px 100px var(--scrim); }
  dialog[open] { display: grid; grid-template-rows: minmax(0, 1fr); }
  dialog::backdrop { background: var(--scrim); backdrop-filter: blur(3px); }
  /* Only the fields scroll. The frame and the form take the same height, so no second scrollbar appears on the dialog. */
  form { display: grid; grid-template-rows: auto minmax(0, 1fr) auto; min-height: 0; max-height: 90dvh; }
  header { display: flex; justify-content: space-between; gap: 20px; padding: 24px 28px 20px; border-bottom: 1px solid var(--line); }
  .eyebrow { font-size: 14px; font-weight: 600; letter-spacing: 0.01em; color: var(--accent-text); }
  h2 { font: 500 27px/1.2 var(--serif); margin: 8px 0; letter-spacing: -.025em; }
  header p { margin: 0; color: var(--muted); font-size: 14px; }
  .close { align-self: start; display: grid; place-items: center; width: 36px; height: 36px; padding: 0; border: 1px solid var(--line); border-radius: 8px; background: transparent; color: var(--muted); cursor: pointer; }
  .close svg { width: 16px; height: 16px; }
  .body { padding: 24px 28px; overflow-y: auto; min-height: 0; }
  fieldset { border: 0; padding: 0; margin: 0; min-width: 0; }
  .field { display: flex; flex-direction: column; gap: 8px; margin-bottom: 16px; font-size: 14px; font-weight: 600; min-width: 0; }
  .field small { font-size: 14px; font-weight: 400; color: var(--muted); margin-left: 6px; }
  .field em { font-size: 14px; font-style: normal; font-weight: 400; color: var(--muted); margin-left: 8px; }
  input, textarea, select { width: 100%; box-sizing: border-box; font-size: 14px; font-weight: 400; color: var(--ink); }
  textarea { resize: vertical; min-height: 130px; line-height: 1.65; }
  .order { margin-bottom: 8px; } /* the foot below is pulled up by as much, over the button */
  .prompt-foot { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-top: -8px; color: var(--muted); font-size: 14px; font-variant-numeric: tabular-nums; }
  .prompt-foot .count { font-variant-numeric: tabular-nums; }
  .prompt-actions { display: flex; align-items: center; gap: 16px; flex-wrap: wrap; min-width: 0; }
  .skill-add { display: inline-flex; align-items: center; gap: 6px; border: 0; background: none; padding: 8px 0; color: var(--accent-text); font: 600 14px var(--sans); cursor: pointer; }
  .skill-add svg, .attach svg { width: 14px; height: 14px; flex: none; }
  .skill-add:hover { text-decoration: underline; }
  .skill-add:focus-visible { outline: 2px solid var(--focus); outline-offset: 3px; }
  .attach { position: relative; display: inline-flex; align-items: center; gap: 6px; padding: 8px 0; color: var(--accent-text); font-weight: 600; cursor: pointer; }
  .attach input { position: absolute; width: 100%; height: 100%; inset: 0; opacity: 0; cursor: pointer; }
  .attach:focus-within { outline: 2px solid var(--focus); outline-offset: 3px; }
  .images { display: flex; gap: 8px; margin-top: 12px; flex-wrap: wrap; }
  .image { display: flex; align-items: center; gap: 8px; border: 1px solid var(--line); border-radius: 8px; padding: 4px; font-size: 14px; max-width: 220px; }
  .image img { width: 38px; height: 38px; object-fit: cover; border-radius: 4px; }
  .image span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .image button { display: grid; place-items: center; border: 0; background: none; color: var(--muted); cursor: pointer; min-width: 30px; min-height: 30px; padding: 0; }
  .image button svg { width: 14px; height: 14px; }
  .section-title { margin: 24px 0 12px; padding-top: 20px; border-top: 1px solid var(--line); font-size: 14px; font-weight: 600; }
  .mode { display: inline-flex; align-self: flex-start; border: 1px solid var(--line); border-radius: 8px; padding: 3px; background: var(--bg-sunk); margin-bottom: 16px; }
  .mode button { padding: 8px 12px; border: 1px solid transparent; border-radius: 6px; background: transparent; color: var(--muted); font: 500 14px var(--sans); cursor: pointer; }
  .mode button.on { background: var(--card); color: var(--ink); border-color: var(--line); box-shadow: 0 1px 3px color-mix(in srgb, var(--ink) 6%, transparent); }
  .mode button[disabled] { opacity: .55; cursor: default; }
  .location { font-size: 14px; color: var(--muted); overflow-wrap: anywhere; margin-top: -8px; }
  .location span { color: var(--line-strong); padding: 0 6px; }
  .folder { display: flex; gap: 8px; }
  .folder input { flex: 1; min-width: 0; }
  .settings { display: grid; grid-template-columns: 1fr 1.2fr 1fr; gap: 12px; }
  .picker { display: flex; align-items: center; justify-content: space-between; gap: 8px; width: 100%; min-height: 42px; padding: 8px 12px; border: 1px solid var(--line-strong); border-radius: 8px; background: var(--card); color: var(--ink); font: 400 14px var(--sans); text-align: left; white-space: nowrap; cursor: pointer; }
  .picker:disabled { opacity: .55; cursor: default; }
  .picker .value { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .picker .chev { flex: none; display: inline-flex; align-items: center; color: var(--muted); }
  .picker .chev svg { width: 14px; height: 14px; }
  .hint { font-size: 14px; font-weight: 400; color: var(--muted); margin: 0; line-height: 1.6; }
  .missing-skills { color: var(--warn); }
  .idea-toggle { display: flex; align-items: flex-start; gap: 8px; margin-bottom: 16px; padding: 12px 16px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg-sunk); font-size: 14px; cursor: pointer; }
  .idea-toggle input { width: auto; margin-top: 3px; }
  .idea-toggle strong { display: block; font-weight: 600; }
  .idea-toggle small { display: block; margin-top: 2px; font-size: 14px; font-weight: 400; color: var(--muted); }
  .effort-hint { margin: -8px 0 12px; }
  .options { display: grid; gap: 4px; }
  .options .mode { margin-bottom: 0; }
  .check { display: flex; align-items: flex-start; gap: 8px; margin: 0 0 12px; font-size: 14px; }
  .check input { width: auto; margin-top: 2px; }
  .yolo-hint { color: var(--warn); margin-bottom: 8px; }
  footer { display: flex; align-items: center; gap: 8px; padding: 16px 28px; border-top: 1px solid var(--line); background: var(--bg); }
  footer > span { flex: 1; font-size: 14px; color: var(--muted); }
  .error, .discard, .blocked { border: 1px solid var(--warn); padding: 12px; border-radius: 8px; color: var(--warn); font-size: 14px; }
  .discard, .blocked { margin-bottom: 16px; background: var(--card); }.discard div { display: flex; gap: 8px; margin-top: 8px; }
  .over { color: var(--bad); }
  @media (max-width: 650px) { input, textarea, select, .picker { font-size: 16px; } header, .body, footer { padding: 16px; } h2 { font-size: 23px; } .settings { grid-template-columns: 1fr; gap: 0; } .field small { display: block; margin: 2px 0 0; } footer > span { display: none; } footer { justify-content: flex-end; } .skill-add { min-height: 44px; } }
  @media (pointer: coarse) { .mode button, .picker, .skill-add, .attach { min-height: 44px; } }
</style>

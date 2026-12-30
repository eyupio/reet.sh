<script lang="ts">
  import Skeleton from './Skeleton.svelte'
  import { onMount } from 'svelte'
  import {
    addModelFavourite, ApiError, getProfile, listModelFavourites, removeModelFavourite,
    reorderModelFavourites, saveProfile, setModelFavouriteDefault, setModelFavouriteDefaultEffort, UnauthorizedError,
    type ModelFavourites,
  } from './api'
  import { CATALOGUE } from './catalogue'
  import ClineSourceSelect from './ClineSourceSelect.svelte'
  import { CHAT_GATE_HELP, chatToggles, chatTogglePatch } from './chatAgents'
  import { PLAN_LIMITS_HELP } from './agentAccounts'
  import { AGENT_ACCOUNTS_DOC_URL } from './links'
  import { cleanModel, modelSuggestions, toolName, validateModel } from './agentLaunch'
  import { createFavouriteModels } from './favouriteModels'
  import { sourceLabel } from './clineSource'
  import { mergeMachineModels } from './crewChoices'
  import { effortChoices, favouriteKey, modelEfforts, modelOptions, modelStatus, onSource, starLabel, type ModelFavourite } from './models'
  import SlotPicker, { type SlotOption } from './launch/SlotPicker.svelte'
  import { allModels, refreshMachineModels, TerminalError, type AllModels } from './terminal/api'

  let { canWrite, onerror }: { canWrite: boolean; onerror?: (e: unknown) => void } = $props()

  const agents = CATALOGUE.filter(agent => agent.enabled)
  const life = new AbortController()
  let loading = $state(true), busy = $state(false), profileLoaded = $state(false)
  let chatOn = $state<Record<string, boolean>>({})
  // The checkboxes themselves: a click changes the box before the save answers, and Svelte does not write an unchanged
  // value back, so a refused save has to put the box back by hand.
  const chatBoxes: Record<string, HTMLInputElement | undefined> = {}
  // The profile as the server has it. Every control here saves as it changes and shows this again when a save is refused.
  let saved = $state({ tool: '', model: '', effort: '', source: '', base: '', worktrees: false, latest: true })
  // Bumped by a refused save, so a select or field the person changed goes back to what the server has.
  let redraw = $state(0)
  let touch = $state(false)

  let favourites = $state<ModelFavourite[]>([])
  // Each agent's own default effort, kept with or without a default model.
  let efforts = $state<Record<string, string>>({})
  let favouritesVersion = $state(0)
  let favouritesLoading = $state(true)
  let favBusy = $state('')
  // Only the read is shared: a change here is one at a time under favBusy, and carries the list's version.
  const favs = createFavouriteModels({ signal: life.signal, list: () => favourites, setList: next => { favourites = next }, setNote: note => { if (note) tell('stars', note, true) }, onsignedout: fail, apply: applyFavourites })

  // What each part of the page last said, shown beside the controls it is about.
  type Area = 'defaults' | 'sessions' | 'stars' | 'chats'
  let said = $state<Record<Area, { text: string; bad: boolean }>>({ defaults: { text: '', bad: false }, sessions: { text: '', bad: false }, stars: { text: '', bad: false }, chats: { text: '', bad: false } })
  function tell(area: Area, text: string, bad = false) { said[area] = { text, bad } }

  // The model picker: an agent's default (a row of the table), or a model to star.
  let picker = $state<{ tool: string; star: boolean } | null>(null)
  const modelButtons: Record<string, HTMLButtonElement | undefined> = {}
  let addTool = $state(agents[0]?.id ?? '')
  let addButton = $state<HTMLButtonElement | null>(null)
  // What each agent's machines last answered, kept once read: the picker, a model's name and the levels it takes come from it.
  type Lists = { rows: AllModels['machines']; reading: boolean; error: string }
  let lists = $state<Record<string, Lists>>({})
  const merged = $derived(Object.fromEntries(Object.entries(lists).map(([tool, one]) => [tool, mergeMachineModels(tool, one.rows)])))
  const entryOf = (tool: string, model: string) => merged[tool]?.models.find(entry => entry.id === model)

  const defaultModelOf = (tool: string) => favourites.find(f => f.tool === tool && f.agentDefault)?.model ?? ''
  // The levels an agent's default can name: its terminal's, or low to high for an agent whose chat alone takes one. A model
  // whose machine says what it takes narrows them, and for such an agent can name the levels beyond high too.
  function levelsFor(tool: string, model = ''): string[] {
    const own = effortChoices(tool, true)
    const all = own.length > 1 ? own : ['', 'low', 'medium', 'high', ...(entryOf(tool, model)?.efforts ? ['xhigh', 'max'] : [])]
    return modelEfforts(all, merged[tool], model)
  }
  /** Where an agent's effort does not reach, said under its name. */
  function effortReach(tool: string): string {
    const agent = CATALOGUE.find(entry => entry.id === tool)
    if (agent?.chatEffort === false) return 'Effort reaches terminals only.'
    if (!agent?.effort) return 'Effort reaches chats only.'
    return ''
  }
  const word = (level: string) => level[0].toUpperCase() + level.slice(1)

  const pickerStatus = $derived.by(() => {
    const read = lists[picker?.tool ?? '']
    if (!read || (read.reading && !read.rows.length)) return 'Reading your machines’ models…'
    if (read.reading) return 'Reading your machines again…'
    if (read.error) return read.error
    if (!read.rows.length) return 'No machine has listed this agent’s models yet. Connect one, or type a name.'
    const has = read.rows.filter(row => row.models?.length)
    const from = has.length === 1 ? `Read from ${has[0].host}.` : has.length ? `Read from ${has.length} machines.` : ''
    // Every machine with no list says why in its own words, named when its sentence does not name it.
    const without = read.rows.filter(row => !row.models?.length).map(row => {
      const { sentence } = modelStatus({ ...row, tool: picker?.tool ?? '' }, row.host)
      return sentence.includes(row.host) ? sentence : `${row.host}: ${sentence}`
    })
    return [from, ...without].filter(Boolean).join(' ')
  })
  // Off, offline and out of date are put right on the machine itself; asking it again changes nothing.
  const canAsk = (row: AllModels['machines'][number]) => !['off', 'offline', 'update'].includes(row.state)
  const pickerAction = $derived.by(() => {
    const read = lists[picker?.tool ?? '']
    return read?.error || read?.rows.some(canAsk) ? { label: 'Refresh', onclick: () => void refreshModels(), disabled: read.reading } : undefined
  })

  // Cline's saved model on a source that does not offer it, with that source's own id for the same model when it has one.
  const mismatch = $derived.by(() => {
    const model = defaultModelOf('cline'), entry = entryOf('cline', model)
    const offered = saved.source ? merged.cline?.models.filter(one => one.sources?.includes(saved.source)) ?? [] : []
    if (!model || !offered.length || (entry && onSource(entry, saved.source))) return null
    const tail = (id: string) => id.slice(id.indexOf('/') + 1)
    return { model, same: offered.find(one => tail(one.id) === tail(model))?.id ?? '' }
  })

  type Group = { tool: string; name: string; items: { fav: ModelFavourite; inGroup: number; count: number }[] }
  const groups = $derived.by(() => {
    const out: Group[] = []
    const byTool = new Map<string, Group>()
    for (const fav of favourites) {
      let group = byTool.get(fav.tool)
      if (!group) {
        group = { tool: fav.tool, name: toolName(fav.tool), items: [] }
        byTool.set(fav.tool, group)
        out.push(group)
      }
      group.items.push({ fav, inGroup: 0, count: 0 })
    }
    for (const group of out) for (let i = 0; i < group.items.length; i++) {
      group.items[i].inGroup = i
      group.items[i].count = group.items.length
    }
    return out
  })

  // A model or effort saved before each agent had its own default. It still fills a session with no project, behind
  // the agent's default, so the page offers to move it there or drop it.
  const legacy = $derived.by(() => {
    if (!profileLoaded || favouritesLoading || !saved.tool || !(saved.model || saved.effort)) return null
    const model = saved.model && !defaultModelOf(saved.tool) ? saved.model : ''
    const effort = saved.effort && !efforts[saved.tool] && levelsFor(saved.tool).includes(saved.effort) ? saved.effort : ''
    return { tool: saved.tool, name: toolName(saved.tool), model, effort, movable: !!(model || effort) }
  })

  function fail(e: unknown) {
    if (e instanceof UnauthorizedError) onerror?.(e)
    else if ((e instanceof ApiError || e instanceof TerminalError) && e.status === 401) onerror?.(new UnauthorizedError())
  }

  function fillProfile(profile: Awaited<ReturnType<typeof getProfile>>['profile']) {
    saved = {
      tool: profile.defaultTool ?? '', model: profile.defaultModel ?? '', effort: profile.defaultEffort ?? '',
      source: profile.defaultClineSource ?? '', base: profile.defaultBaseBranch ?? '',
      worktrees: profile.worktreesByDefault ?? false, latest: profile.pullLatestByDefault ?? false,
    }
    profileLoaded = true
  }

  async function loadProfile() {
    loading = true; profileLoaded = false
    try {
      const answer = await getProfile()
      if (life.signal.aborted) return
      fillProfile(answer.profile)
      chatOn = answer.chatEnabled ?? {}
      tell('sessions', '')
    } catch (e) {
      if (life.signal.aborted) return
      fail(e)
      tell('sessions', "Couldn't read your settings just now. Nothing has been changed.", true)
    } finally {
      if (!life.signal.aborted) loading = false
    }
  }

  /** Saves one change to the profile at once. A refused save says why and shows the control as the server has it. */
  async function saveNow(area: Area, patch: Parameters<typeof saveProfile>[0], done: string): Promise<boolean> {
    if (!canWrite || busy) { redraw++; return false }
    busy = true; tell(area, '')
    try {
      const answer = await saveProfile(patch)
      if (life.signal.aborted) return false
      fillProfile(answer.profile)
      tell(area, done)
      return true
    } catch (err) {
      if (life.signal.aborted) return false
      fail(err)
      redraw++
      tell(area, err instanceof ApiError && err.message ? err.message : "Couldn't save that just now. Try again.", true)
      return false
    } finally {
      if (!life.signal.aborted) busy = false
    }
  }

  // The older account model and effort belong to the agent they were saved under, so a new agent starts without them.
  function saveTool(tool: string) {
    const patch: Parameters<typeof saveProfile>[0] = { defaultTool: tool }
    if (saved.model) patch.defaultModel = ''
    if (saved.effort) patch.defaultEffort = ''
    void saveNow('sessions', patch, tool ? `New sessions open on ${toolName(tool)}.` : 'New sessions open on the first agent the machine has.')
  }
  function saveBranch(value: string) {
    const base = value.trim()
    if (base !== saved.base) void saveNow('sessions', { defaultBaseBranch: base }, base ? `Fresh worktrees start from ${base}.` : 'Fresh worktrees start from the repository’s default branch.')
  }

  async function moveLegacy() {
    const old = legacy
    if (!old || favBusy || busy) return
    if (old.model && !await setAgentModel(old.tool, old.model)) return
    if (old.effort && !await setAgentEffort(old.tool, old.effort)) return
    await saveNow('defaults', { defaultModel: '', defaultEffort: '' }, `Moved to ${old.name}’s default.`)
  }
  const dropLegacy = () => void saveNow('defaults', { defaultModel: '', defaultEffort: '' }, 'Discarded the older default.')

  function applyFavourites(answer: ModelFavourites) {
    favourites = answer.favourites ?? []
    // A server from before efforts were the agent's own names them on the default models only.
    efforts = answer.efforts ?? Object.fromEntries(favourites.filter(f => f.agentDefault && f.effort).map(f => [f.tool, f.effort ?? '']))
    favouritesVersion = typeof answer.version === 'number' ? answer.version : 0
  }

  async function reloadFavourites() {
    const answer = await listModelFavourites(life.signal)
    if (!life.signal.aborted) applyFavourites(answer)
  }

  type Snapshot = { favourites: ModelFavourite[]; efforts: Record<string, string>; version: number }
  const snapshot = (): Snapshot => ({ favourites: [...favourites], efforts: { ...efforts }, version: favouritesVersion })
  function restore(previous: Snapshot) {
    favourites = previous.favourites; efforts = previous.efforts; favouritesVersion = previous.version
  }
  async function favouriteProblem(area: Area, e: unknown, previous: Snapshot) {
    redraw++
    if (e instanceof ApiError && e.status === 409) {
      try { await reloadFavourites() } catch { restore(previous) }
      tell(area, 'Your starred models changed elsewhere. They have been read again; try once more.', true)
      return
    }
    restore(previous)
    fail(e)
    tell(area, e instanceof ApiError && e.message ? e.message : "Couldn't save that just now. Try again.", true)
  }

  /** One change to the starred models or an agent's default: shown first, then sent; a refusal puts it back. */
  async function change(area: Area, kind: string, show: () => void, send: () => Promise<ModelFavourites | void>, done: string): Promise<boolean> {
    if (!canWrite || favBusy) { redraw++; return false }
    const previous = snapshot()
    show()
    favBusy = kind; tell(area, '')
    try {
      const answer = await send()
      if (life.signal.aborted) return false
      if (answer) applyFavourites(answer)
      tell(area, done)
      return true
    } catch (e) {
      if (!life.signal.aborted) await favouriteProblem(area, e, previous)
      return false
    } finally {
      if (!life.signal.aborted) favBusy = ''
    }
  }

  const isStarred = (tool: string, model: string) => favourites.some(f => favouriteKey(f.tool, f.model) === favouriteKey(tool, model))

  /** Makes model the agent's default, starring it first; '' hands the model back to the agent. */
  function setAgentModel(tool: string, value: string, area: Area = 'defaults'): Promise<boolean> {
    const model = cleanModel(value), name = toolName(tool)
    if (model === defaultModelOf(tool)) return Promise.resolve(true)
    const starred = isStarred(tool, model)
    return change(area, 'default',
      () => {
        // At most one default per agent: marking one clears the others for that agent first, as the server does.
        const rest = favourites.map(f => f.tool === tool ? { ...f, agentDefault: f.model === model } : f)
        favourites = model && !starred ? [...rest, { tool, model, agentDefault: true }] : rest
      },
      async () => {
        if (model && !starred) await addModelFavourite(tool, model)
        return setModelFavouriteDefault(tool, model)
      },
      model ? `${name} starts on ${model}.` : `${name} chooses its own model.`)
  }

  function setAgentEffort(tool: string, effort: string): Promise<boolean> {
    const name = toolName(tool)
    if (effort === (efforts[tool] ?? '')) return Promise.resolve(true)
    return change('defaults', 'effort',
      () => { efforts = { ...efforts, [tool]: effort } },
      () => setModelFavouriteDefaultEffort(tool, effort),
      effort ? `${name} starts on ${effort} effort. A model that does not offer it starts on the nearest level it has.` : `${name} chooses its own effort.`)
  }

  function star(tool: string, value: string) {
    const model = cleanModel(value)
    if (!tool || !model || isStarred(tool, model)) return
    void change('stars', 'add',
      () => { favourites = [...favourites, { tool, model, agentDefault: false }] },
      () => addModelFavourite(tool, model),
      `Starred ${model} for ${toolName(tool)}.`)
  }

  function unstar(favourite: ModelFavourite) {
    const key = favouriteKey(favourite.tool, favourite.model)
    void change('stars', 'remove',
      () => { favourites = favourites.filter(item => favouriteKey(item.tool, item.model) !== key) },
      async () => {
        await removeModelFavourite(favourite.tool, favourite.model)
        // Removing answers with no body, so read the list again for its new version; the row stays gone if that read fails.
        try { await reloadFavourites() } catch { /* the next change reloads it after a 409 */ }
      },
      favourite.agentDefault
        ? `Removed ${favourite.model}. ${toolName(favourite.tool)} chooses its own model again.`
        : `Removed ${favourite.model} for ${toolName(favourite.tool)}.`)
  }

  function moveFavourite(favourite: ModelFavourite, delta: number) {
    const same = favourites.filter(item => item.tool === favourite.tool)
    const at = same.findIndex(item => item.model === favourite.model)
    const to = at + delta
    if (at < 0 || to < 0 || to >= same.length) return
    const reordered = [...same]
    ;[reordered[at], reordered[to]] = [reordered[to], reordered[at]]
    let n = 0
    const next = favourites.map(item => item.tool === favourite.tool ? reordered[n++] : item)
    const version = favouritesVersion
    void change('stars', 'order',
      () => { favourites = next },
      () => reorderModelFavourites(version, next.map(item => ({ tool: item.tool, model: item.model }))),
      'Starred models reordered.')
  }

  function pickerOptions(): SlotOption[] {
    if (!picker) return []
    const { tool, star: starring } = picker
    const current = starring ? '' : defaultModelOf(tool)
    const options = modelOptions({
      tool, current, machine: merged[tool] ?? null, favourites, recent: [],
      suggestions: modelSuggestions(tool), selectedModel: current, agentName: toolName(tool), everywhere: true,
      ...(tool === 'cline' && saved.source ? { source: saved.source, sourceName: sourceLabel(saved.source) } : {}),
    })
    // Starring from the picker that adds a star would be the same act twice; a row's picker stars without choosing.
    return options.filter(option => !starring || option.value !== '').map(option => option.value === '' || starring ? option : {
      ...option,
      starLabel: starLabel(tool, option.value, !!option.starred),
      onstar: () => {
        const favourite = favourites.find(f => favouriteKey(f.tool, f.model) === favouriteKey(tool, option.value))
        if (favourite) unstar(favourite); else star(tool, option.value)
      },
    })
  }

  async function readModels(tool: string) {
    if (lists[tool]?.reading) return
    lists[tool] = { rows: lists[tool]?.rows ?? [], reading: true, error: '' }
    try {
      const answer = await allModels(tool, life.signal)
      if (!life.signal.aborted) lists[tool] = { rows: answer.machines ?? [], reading: false, error: '' }
    } catch (e) {
      if (life.signal.aborted) return
      lists[tool] = { ...lists[tool], reading: false, error: "Couldn't read your machines' models just now. Starred models and typed names still work." }
      fail(e)
    }
  }

  /** Asks every machine that can answer to list its models again; one that fails keeps the list it had. */
  async function refreshModels() {
    const tool = picker?.tool ?? '', rows = lists[tool]?.rows.filter(canAsk) ?? []
    if (!rows.length) return readModels(tool)
    lists[tool] = { ...lists[tool], reading: true, error: '' }
    const failed: string[] = []
    await Promise.all(rows.map(async row => {
      try {
        const answer = await refreshMachineModels(row.agentId, tool, life.signal)
        lists[tool].rows = lists[tool].rows.map(one => one.agentId === row.agentId ? { ...answer, agentId: row.agentId, host: row.host } : one)
      } catch (e) {
        if (life.signal.aborted) return
        fail(e)
        failed.push(`${row.host}: ${e instanceof TerminalError && e.message ? e.message : "Couldn't read its models just now."}`)
      }
    }))
    if (!life.signal.aborted) lists[tool] = { ...lists[tool], reading: false, error: failed.join(' ') }
  }

  function openPicker(tool: string, starring: boolean) {
    if (!canWrite || favBusy || !tool) return
    picker = { tool, star: starring }
    void readModels(tool)
  }
  function picked(value: string) {
    const open = picker
    picker = null
    if (!open) return
    if (open.star) star(open.tool, value)
    else void setAgentModel(open.tool, value)
  }

  // A gated chat's switch applies at once and sends only its own agent. A refused save puts the box back as the server has it.
  async function toggleChat(id: string, on: boolean) {
    busy = true; tell('chats', '')
    try {
      const answer = await saveProfile(chatTogglePatch(id, on))
      if (life.signal.aborted) return
      chatOn = answer.chatEnabled ?? chatOn
    } catch (err) {
      if (life.signal.aborted) return
      fail(err)
      const box = chatBoxes[id]
      if (box) box.checked = chatOn[id] === true
      tell('chats', err instanceof ApiError && err.message ? err.message : "Couldn't change that just now. Try again.", true)
    } finally {
      if (!life.signal.aborted) busy = false
    }
  }

  onMount(() => {
    const coarse = matchMedia('(pointer: coarse)')
    const readPointer = () => { touch = coarse.matches }
    readPointer()
    coarse.addEventListener?.('change', readPointer)
    void loadProfile()
    void favs.load().then(() => {
      if (life.signal.aborted) return
      favouritesLoading = false
      // A saved model's name and its levels are its machines' to say: read behind the page, for those agents alone.
      for (const agent of agents) if (defaultModelOf(agent.id)) void readModels(agent.id)
    })
    return () => { life.abort(); coarse.removeEventListener?.('change', readPointer) }
  })
</script>

{#snippet note(area: Area)}
  {#if said[area].text}<p class="notice" class:bad={said[area].bad} class:good={!said[area].bad} role={said[area].bad ? 'alert' : 'status'}>{said[area].text}</p>{/if}
{/snippet}

<section class="block" aria-labelledby="agents-title">
  <h2 id="agents-title">Agents</h2>
  <p class="muted lead">What each agent starts on, and how new sessions open. Everything here saves as you change it.</p>
  {#if !canWrite}<p class="muted readonly">Viewer accounts can read these settings but can't change them.</p>{/if}

  <h3 id="agents-defaults">Each agent's default</h3>
  <p class="muted">New sessions and Factory stages start an agent on the model and effort you set here.</p>
  <ol class="order" aria-label="Which choice wins, weakest first">
    <li><strong>Your default</strong><span>set here, for every project</span></li>
    <li><strong>The project's</strong><span>if the project names its own</span></li>
    <li><strong>Your choice at the start</strong><span>on a session or a Factory stage</span></li>
  </ol>
  {@render note('defaults')}

  {#if legacy}
    <div class="legacy" data-legacy>
      <div>
        <strong>An older default is still saved: {legacy.name}{saved.model ? ` on ${saved.model}` : ''}{saved.effort ? `, ${saved.effort} effort` : ''}</strong>
        <p>It was set before each agent had its own default, and only reaches sessions without a project. {legacy.movable ? `Move it to ${legacy.name}’s default so it applies everywhere, or discard it.` : `${legacy.name}’s default below already comes first, so it can go.`}</p>
      </div>
      <div class="legacyacts">
        {#if legacy.movable}<button class="btn" type="button" disabled={!canWrite || busy || !!favBusy} onclick={() => void moveLegacy()}>Make it {legacy.name}'s default</button>{/if}
        <button class="btn quiet" type="button" disabled={!canWrite || busy || !!favBusy} onclick={dropLegacy}>Discard</button>
      </div>
    </div>
  {/if}

  <div class="defaults" role="table" aria-labelledby="agents-defaults" aria-busy={favouritesLoading}>
    <div class="heads" role="row">
      <span role="columnheader">Agent</span><span role="columnheader">Model</span><span role="columnheader">Effort</span>
    </div>
    {#each agents as agent (agent.id)}
      {@const model = defaultModelOf(agent.id)}
      {@const levels = levelsFor(agent.id, model)}
      {@const named = entryOf(agent.id, model)?.name}
      {@const effort = efforts[agent.id] ?? ''}
      <div class="row" role="row" data-agent={agent.id}>
        <div class="who" role="rowheader">
          <strong>{agent.name}</strong>
          {#if effortReach(agent.id)}<small>{effortReach(agent.id)}</small>{/if}
        </div>
        <div class="cell" role="cell">
          <span class="mini" aria-hidden="true">Model</span>
          <button id={`agents-model-${agent.id}`} type="button" class="picker" class:unset={!model} bind:this={modelButtons[agent.id]}
            disabled={!canWrite || favouritesLoading || !!favBusy} aria-haspopup="dialog"
            aria-label={`${agent.name} model: ${named && named !== model ? `${named}, ${model}` : model || 'the agent decides'}`} onclick={() => openPicker(agent.id, false)}>
            <span class="value">{named || model || 'The agent decides'}{#if named && named !== model}<small>{model}</small>{/if}</span><span class="chev" aria-hidden="true">⌄</span>
          </button>
        </div>
        <div class="cell" role="cell">
          <span class="mini" aria-hidden="true">Effort</span>
          {#if levels.length > 1 || effort}
            {#key redraw}
              <select id={`agents-effort-${agent.id}`} class:unset={!effort} aria-label={`${agent.name} effort`} value={effort}
                disabled={!canWrite || favouritesLoading || !!favBusy} onchange={event => void setAgentEffort(agent.id, event.currentTarget.value)}>
                <option value="">The agent decides</option>
                {#each levels.filter(Boolean) as level (level)}<option value={level}>{word(level)}</option>{/each}
                {#if effort && !levels.includes(effort)}<option value={effort}>{word(effort)} (not offered by this {model ? 'model' : 'agent'})</option>{/if}
              </select>
            {/key}
          {:else}
            <span class="none">No effort setting</span>
          {/if}
        </div>
        {#if agent.id === 'cline'}
          <div class="extra" role="cell" aria-colspan="3">
            {#if mismatch}
              <p class="mismatch" role="status">{sourceLabel(saved.source)} does not offer {mismatch.model}.
                {#if mismatch.same}<button type="button" disabled={!canWrite || !!favBusy} onclick={() => void setAgentModel('cline', mismatch.same)}>Use {mismatch.same}</button>{:else}Choose another model or source.{/if}</p>
            {/if}
            {#key redraw}
              <ClineSourceSelect label="Cline billing source" value={saved.source} saved={saved.source} disabled={!canWrite || loading || busy} star={false}
                note="The source new Cline sessions bill to. A default model is only used on this source."
                onchange={next => void saveNow('defaults', { defaultClineSource: next }, next ? 'New Cline sessions start on that source.' : 'Cline chooses its own source.')} />
            {/key}
          </div>
        {/if}
      </div>
    {/each}
  </div>

  <h3>New sessions</h3>
  <p class="muted">How a session opens before you change anything. A project can set its own agent and worktree choices.</p>
  {@render note('sessions')}
  {#key redraw}
    <div class="grid2" aria-busy={busy}>
      <label><span>Agent to open on</span>
        <select id="agents-tool" aria-label="Agent to open on" value={saved.tool} onchange={event => saveTool(event.currentTarget.value)} disabled={!canWrite || loading || !profileLoaded || busy}>
          <option value="">The first agent the machine has</option>
          {#each agents as agent (agent.id)}<option value={agent.id}>{agent.name}</option>{/each}
        </select>
        <small>Used when the project names no agent.</small>
      </label>

      <label><span>Start in a fresh worktree</span>
        <select id="agents-worktrees" aria-label="Start in a fresh worktree" value={saved.worktrees ? 'yes' : 'no'} disabled={!canWrite || loading || !profileLoaded || busy}
          onchange={event => { const on = event.currentTarget.value === 'yes'; void saveNow('sessions', { worktreesByDefault: on }, on ? 'New sessions start in a fresh worktree.' : 'New sessions start in the folder itself.') }}>
          <option value="no">No, start in the folder itself</option>
          <option value="yes">Yes, a fresh worktree each time</option>
        </select>
        <small>A worktree keeps each session's changes apart.</small>
      </label>

      <label><span>Base branch for fresh worktrees</span>
        <input id="agents-branch" aria-label="Base branch for fresh worktrees" value={saved.base} placeholder="The repository's default" autocomplete="off" spellcheck="false" maxlength="255"
          disabled={!canWrite || loading || !profileLoaded || busy} onchange={event => saveBranch(event.currentTarget.value)} />
        <small>Leave empty to follow each repository.</small>
      </label>

      <label><span>Latest code in fresh worktrees</span>
        <select id="agents-latest" aria-label="Latest code in fresh worktrees" value={saved.latest ? 'yes' : 'no'} disabled={!canWrite || loading || !profileLoaded || busy}
          onchange={event => { const on = event.currentTarget.value === 'yes'; void saveNow('sessions', { pullLatestByDefault: on }, on ? 'Fresh worktrees start from GitHub’s latest.' : 'Fresh worktrees start from the machine’s copy.') }}>
          <option value="yes">Yes, start from GitHub's latest</option>
          <option value="no">No, use the machine's copy</option>
        </select>
        <small>Each start can still choose.</small>
      </label>
    </div>
  {/key}
  {#if !profileLoaded && !loading}<p class="retry"><button type="button" class="btn" onclick={() => void loadProfile()}>Retry</button></p>{/if}

  <h3 id="agents-favourites">Starred models</h3>
  <p class="muted">The models you reach for. They come first in every model picker, in this order.</p>
  {@render note('stars')}

  {#if favouritesLoading}
    <Skeleton label="Reading your starred models…" shape="rows" count={3} />
  {:else if groups.length === 0}
    <p class="muted">No starred models yet. Add one below, or star one from any model picker.</p>
  {:else}
    {#each groups as group (group.tool)}
      <section class="favgroup" aria-labelledby={`agents-fav-${group.tool}`}>
        <h4 id={`agents-fav-${group.tool}`}>{group.name}</h4>
        <ul class="favs">
          {#each group.items as item (favouriteKey(item.fav.tool, item.fav.model))}
            <li>
              <span class="name"><strong>{item.fav.model}</strong>{#if item.fav.agentDefault}<span class="tag">✓ Default</span>{/if}</span>
              <div class="favactions">
                {#if item.count > 1}
                <button type="button" class="btn quiet" disabled={!canWrite || !!favBusy || item.inGroup === 0}
                  aria-label={`Move ${item.fav.model} up for ${group.name}`} onclick={() => moveFavourite(item.fav, -1)}>Move up</button>
                <button type="button" class="btn quiet" disabled={!canWrite || !!favBusy || item.inGroup === item.count - 1}
                  aria-label={`Move ${item.fav.model} down for ${group.name}`} onclick={() => moveFavourite(item.fav, 1)}>Move down</button>
                {/if}
                <button type="button" class="btn quiet danger" disabled={!canWrite || !!favBusy}
                  aria-label={`Remove ${item.fav.model} for ${group.name}`} onclick={() => unstar(item.fav)}>Remove</button>
              </div>
            </li>
          {/each}
        </ul>
      </section>
    {/each}
  {/if}

  <div class="add">
    <h4>Star a model</h4>
    <div class="addrow">
      <label><span>Agent</span>
        <select id="agents-add-tool" aria-label="Agent for the model to star" bind:value={addTool} disabled={!canWrite || !!favBusy}>
          {#each agents as agent (agent.id)}<option value={agent.id}>{agent.name}</option>{/each}
        </select>
      </label>
      <button id="agents-add-model" type="button" class="picker addpicker" bind:this={addButton} disabled={!canWrite || !addTool || !!favBusy}
        aria-haspopup="dialog" aria-label={`Choose a model to star for ${toolName(addTool)}`} onclick={() => openPicker(addTool, true)}>
        <span class="value">Choose a model</span><span class="chev" aria-hidden="true">⌄</span>
      </button>
    </div>
    <p class="muted">The picker lists the models on your machines, then reet's suggestions. You can also type any name the agent accepts.</p>
  </div>

  <fieldset class="chatgate" disabled={!canWrite || loading || !profileLoaded || busy}>
    <legend>Chats still being verified</legend>
    <p class="muted">{CHAT_GATE_HELP}</p>
    {@render note('chats')}
    {#each chatToggles(chatOn) as chat (chat.id)}
      <label class="check"><input type="checkbox" bind:this={chatBoxes[chat.id]} checked={chat.on} onchange={event => void toggleChat(chat.id, event.currentTarget.checked)} /> <span>{chat.label}</span></label>
    {/each}
  </fieldset>

  <section class="usage" data-usage-note aria-labelledby="agents-usage-title">
    <h3 id="agents-usage-title">Usage</h3>
    <p class="muted">{PLAN_LIMITS_HELP}</p>
    <p class="see"><a href="/usage?view=plans">See all usage</a><a href={AGENT_ACCOUNTS_DOC_URL} target="_blank" rel="noopener noreferrer">Which agents reet can read<span class="vh"> (opens in a new tab)</span></a></p>
  </section>
</section>

{#if picker}
  <SlotPicker label={picker.star ? `Star a model for ${toolName(picker.tool)}` : `${toolName(picker.tool)} model`} options={pickerOptions()}
    value={picker.star ? '' : defaultModelOf(picker.tool)} sheet={touch} opener={picker.star ? addButton : modelButtons[picker.tool] ?? null}
    filter="Filter models" status={pickerStatus} statusAction={pickerAction}
    other={{ label: 'Other…', field: 'Model name', validate: validateModel }}
    onpick={picked} onclose={() => { picker = null }} />
{/if}

<style>
  .block { margin-top: 24px; padding: clamp(16px, 3vw, 28px); border: 1px solid var(--line); border-radius: 12px; background: var(--card); min-width: 0; }
  h2 { margin: 0; font: 500 1.35rem/1.25 var(--serif); }
  h3 { margin: 32px 0 0; font: 600 1.02rem/1.3 var(--sans); }
  h4 { margin: 0 0 8px; font: 600 .9rem/1.3 var(--sans); color: var(--ink); }
  .muted { margin: 6px 0 0; max-width: 68ch; color: var(--muted); font-size: 0.875rem; line-height: 1.5; }
  .readonly { color: var(--ink-soft); }
  .notice { margin: 12px 0 0; padding: 8px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); font-size: 0.875rem; }
  .notice.bad { border-color: var(--bad); }
  .notice.good { border-color: var(--good); }

  /* Which choice wins, read left to right: each step outranks the one before it. */
  .order { list-style: none; counter-reset: step; display: flex; flex-wrap: wrap; gap: 6px 0; margin: 12px 0 0; padding: 0; font-size: 0.875rem; line-height: 1.4; }
  .order li { counter-increment: step; display: grid; padding-right: 34px; position: relative; }
  .order li span { color: var(--muted); }
  .order li:not(:last-child)::after { content: '→'; position: absolute; right: 11px; top: 0; color: var(--muted); }

  .legacy { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; margin-top: 16px; padding: 14px; background: var(--accent-wash); border-radius: 10px; }
  .legacy > div:first-child { flex: 1 1 280px; min-width: 0; overflow-wrap: anywhere; }
  .legacy p { margin: 4px 0 0; font-size: .875rem; line-height: 1.5; }
  .legacyacts { display: flex; flex-wrap: wrap; gap: 8px; }

  .defaults { margin-top: 16px; min-width: 0; }
  .heads, .row { display: grid; grid-template-columns: minmax(150px, 1fr) minmax(0, 1.4fr) minmax(0, 1fr); gap: 8px 16px; align-items: center; }
  .heads { padding: 0 0 8px; color: var(--muted); font-size: 0.875rem; }
  .row { padding: 10px 0; border-top: 1px solid var(--line); }
  .who { display: grid; gap: 2px; min-width: 0; }
  .who strong { font-weight: 600; overflow-wrap: anywhere; }
  .who small, .none { color: var(--muted); font-size: 0.875rem; line-height: 1.4; }
  .cell { min-width: 0; }
  .mini { display: none; color: var(--muted); font-size: 0.875rem; }
  .extra { grid-column: 2 / -1; min-width: 0; }
  .mismatch { margin: 0 0 10px; color: var(--warn); font-size: .875rem; line-height: 1.5; overflow-wrap: anywhere; }
  .mismatch button { padding: 0; border: 0; background: none; color: var(--accent-text); font: inherit; text-align: left; text-decoration: underline; cursor: pointer; }
  /* A value left to the agent reads quieter than one you set, so the rows you changed stand out. */
  .unset, .unset .value { color: var(--muted); }

  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; min-width: 0; margin-top: 12px; }
  .grid2 label, .addrow label { display: grid; gap: 4px; font-size: 0.875rem; color: var(--muted); min-width: 0; }
  .grid2 small { color: var(--muted); font-size: 0.875rem; line-height: 1.45; }
  select, input { min-width: 0; width: 100%; min-height: 42px; padding: 8px 12px; font: inherit; color: var(--ink); background: var(--bg); border: 1px solid var(--line); border-radius: 8px; }
  select.unset { color: var(--muted); }
  select:disabled, input:disabled { opacity: .6; }
  .picker { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-width: 0; width: 100%; min-height: 42px; padding: 8px 12px; font: inherit; color: var(--ink); text-align: left; background: var(--bg); border: 1px solid var(--line); border-radius: 8px; cursor: pointer; }
  .picker:disabled { opacity: .55; cursor: default; }
  .picker:hover:not(:disabled) { border-color: var(--line-strong); }
  .picker .value { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 10px; min-width: 0; overflow-wrap: anywhere; line-height: 1.35; }
  .picker small { color: var(--muted); font-size: .875rem; }
  .picker .chev { flex: none; color: var(--muted); }
  select:focus-visible, input:focus-visible, .picker:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .retry { margin: 12px 0 0; }

  .usage .see { display: flex; flex-wrap: wrap; gap: 0 20px; margin: 4px 0 0; }
  .usage .see a { display: inline-flex; align-items: center; min-height: 32px; color: var(--accent-text); }
  .usage .see a:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: 4px; }
  @media (pointer: coarse) { .usage .see a { min-height: 44px; } }
  .chatgate { margin: 32px 0 0; padding: 0; border: 0; min-width: 0; }
  .chatgate legend { padding: 0; font: 600 1.02rem/1.3 var(--sans); }
  .chatgate .check { display: flex; align-items: center; gap: 10px; min-height: 36px; margin-top: 8px; color: var(--ink); font-size: 0.95rem; }
  .chatgate .check input { flex: none; width: 18px; height: 18px; min-height: 0; padding: 0; accent-color: var(--accent); }
  @media (pointer: coarse) { .chatgate .check { min-height: 44px; } }

  .favgroup { margin-top: 16px; min-width: 0; }
  .favs { list-style: none; margin: 0; padding: 0; }
  .favs li { display: flex; align-items: center; justify-content: space-between; gap: 4px 16px; flex-wrap: wrap; padding: 6px 0; border-top: 1px solid var(--line); min-width: 0; }
  .name { flex: 1 1 220px; min-width: 0; display: flex; align-items: baseline; flex-wrap: wrap; gap: 4px 10px; }
  .name strong { font-weight: 500; overflow-wrap: anywhere; }
  .tag { color: var(--accent-text); font-size: .875rem; white-space: nowrap; }
  .favactions { display: flex; align-items: center; flex-wrap: wrap; }
  .add { margin-top: 20px; min-width: 0; }
  .addrow { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 12px; align-items: end; }
  .addpicker { align-self: end; }
  /* On a phone a field under 16 px makes the browser zoom in when it is focused. */
  @media (max-width: 650px) { select, input { font-size: 16px; } }
  @media (max-width: 620px) {
    .heads { display: none; }
    .row { grid-template-columns: 1fr; gap: 8px; padding: 14px 0; }
    .extra { grid-column: 1; }
    .cell { display: grid; grid-template-columns: 52px minmax(0, 1fr); align-items: center; gap: 8px; }
    .mini { display: block; }
    .none { min-height: 42px; display: flex; align-items: center; }
    .grid2, .addrow { grid-template-columns: 1fr; }
    .order { display: grid; gap: 8px; }
    .order li { padding: 0 0 0 22px; }
    .order li:not(:last-child)::after { content: none; }
    .order li::before { content: counter(step) '.'; position: absolute; left: 0; color: var(--muted); }
  }
  /* Touch targets are thumb-sized: 44 px for each control. */
  @media (pointer: coarse) {
    select, input, .picker, button { min-height: 44px; }
    .favactions button { min-width: 44px; }
  }
</style>

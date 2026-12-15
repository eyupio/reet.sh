<script lang="ts">
  import Skeleton from './Skeleton.svelte'
  import { onMount, tick } from 'svelte'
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
  import {
    dedupeModels, defaultLabel, effortChoices, favouriteKey, modelOptions, starLabel,
    type MachineModels, type ModelFavourite,
  } from './models'
  import SlotPicker, { type SlotOption } from './launch/SlotPicker.svelte'
  import { allModels, type AllModels } from './terminal/api'

  let { canWrite, onerror }: { canWrite: boolean; onerror?: (e: unknown) => void } = $props()

  const agents = CATALOGUE.filter(agent => agent.enabled)
  const life = new AbortController()
  let loading = $state(true), busy = $state(''), profileLoaded = $state(false)
  let chatOn = $state<Record<string, boolean>>({})
  // Whether this account's machines read plan limits. Its box behaves as a gated chat's does: it applies at once, and a
  // refused save puts it back as the server has it.
  // The checkboxes themselves: a click changes the box before the save answers, and Svelte does not write an unchanged
  // value back, so a refused save has to put the box back by hand.
  const chatBoxes: Record<string, HTMLInputElement | undefined> = {}
  let defaultTool = $state(''), defaultModel = $state(''), defaultEffort = $state(''), defaultClineSource = $state('')
  let defaultBaseBranch = $state(''), worktreesByDefault = $state(false), pullLatestByDefault = $state(false)
  let formMessage = $state(''), notice = $state('')
  let modelButton = $state<HTMLButtonElement | null>(null)
  let agentSelect = $state<HTMLSelectElement | null>(null)
  let pickerOpen = $state(false), touch = $state(false)

  let favourites = $state<ModelFavourite[]>([])
  let favouritesVersion = $state(0)
  let favouritesLoading = $state(true)
  let favBusy = $state(''), favMessage = $state(''), favNotice = $state('')
  // Only the read is shared: a change here is one at a time under favBusy, and carries the list's version.
  const favs = createFavouriteModels({ signal: life.signal, list: () => favourites, setList: next => { favourites = next }, setNote: note => { favMessage = note }, onsignedout: fail, apply: applyFavourites })

  let addTool = $state(agents[0]?.id ?? '')
  let addMachines = $state<AllModels['machines']>([])
  let addLoading = $state(false), addError = $state('')
  let addButton = $state<HTMLButtonElement | null>(null)
  let addPickerOpen = $state(false)

  const takesEffort = $derived(effortChoices(defaultTool).length > 1)
  const override = $derived(favourites.find(f => f.tool === defaultTool && f.agentDefault))
  const modelLabel = $derived(cleanModel(defaultModel) || 'Agent default')
  const addName = $derived(toolName(addTool))
  const addModelList = $derived.by(() => {
    const models = dedupeModels(addMachines.flatMap(machine => machine.models ?? []))
    const list: MachineModels = {
      tool: pickerOpen ? defaultTool : addTool, state: models.length ? 'listed' : 'unsupported', models,
      more: addMachines.some(machine => machine.more), source: '', version: '',
      fetchedAt: null, checkedAt: null, reason: '', sentence: '',
    }
    return list
  })
  const addHost = $derived(addMachines.length === 1 ? addMachines[0].host : addMachines.length ? 'any machine' : '')
  const addStatus = $derived.by(() => {
    if (addLoading) return 'Reading your machines’ saved model lists…'
    if (addError) return addError
    if (!addMachines.length) return 'No machine has a saved model list for this agent yet; favourites, suggestions and Other still work.'
    if (!addModelList.models.length) return 'The saved lists have no models for this agent; favourites, suggestions and Other still work.'
    return `Read from ${addMachines.length === 1 ? addHost : `${addMachines.length} machines`}.`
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

  function fail(e: unknown) {
    if (e instanceof UnauthorizedError) onerror?.(e)
    else if (e instanceof ApiError && e.status === 401) onerror?.(new UnauthorizedError())
  }

  let loaded = $state({ tool: '', model: '', effort: '', source: '', base: '', worktrees: false, latest: true })
  function fillProfile(profile: Awaited<ReturnType<typeof getProfile>>['profile']) {
    defaultTool = profile.defaultTool ?? ''
    defaultModel = profile.defaultModel ?? ''
    defaultEffort = profile.defaultEffort ?? ''
    defaultClineSource = profile.defaultClineSource ?? ''
    defaultBaseBranch = profile.defaultBaseBranch ?? ''
    worktreesByDefault = profile.worktreesByDefault ?? false
    pullLatestByDefault = profile.pullLatestByDefault ?? false
    loaded = { tool: defaultTool, model: defaultModel, effort: defaultEffort, source: defaultClineSource, base: defaultBaseBranch, worktrees: worktreesByDefault, latest: pullLatestByDefault }
    profileLoaded = true
  }

  async function loadProfile() {
    loading = true; profileLoaded = false; formMessage = ''
    try {
      const answer = await getProfile()
      if (life.signal.aborted) return
      fillProfile(answer.profile)
      chatOn = answer.chatEnabled ?? {}
    } catch (e) {
      if (life.signal.aborted) return
      fail(e)
      formMessage = "Couldn't read your defaults just now. Nothing has been changed."
    } finally {
      if (!life.signal.aborted) loading = false
    }
  }

  function applyFavourites(answer: ModelFavourites) {
    favourites = answer.favourites ?? []
    favouritesVersion = typeof answer.version === 'number' ? answer.version : 0
  }

  async function reloadFavourites() {
    const answer = await listModelFavourites(life.signal)
    if (!life.signal.aborted) applyFavourites(answer)
  }

  function snapshotFavourites() {
    return { favourites: [...favourites], version: favouritesVersion }
  }
  function restoreFavourites(previous: { favourites: ModelFavourite[]; version: number }) {
    favourites = previous.favourites
    favouritesVersion = previous.version
  }
  async function favouriteProblem(e: unknown, previous: { favourites: ModelFavourite[]; version: number }) {
    if (e instanceof ApiError && e.status === 409) {
      try { await reloadFavourites() } catch { restoreFavourites(previous) }
      favMessage = 'Your favourites changed. Reload them, then try again.'
      return
    }
    restoreFavourites(previous)
    fail(e)
    favMessage = e instanceof ApiError && e.message ? e.message : "Couldn't save your favourites just now. Try again."
  }

  async function addFavourite(tool: string, model: string) {
    const value = cleanModel(model)
    if (!canWrite || favBusy || !tool || !value) return
    const previous = snapshotFavourites()
    const key = favouriteKey(tool, value)
    if (!favourites.some(favourite => favouriteKey(favourite.tool, favourite.model) === key)) {
      favourites = [...favourites, { tool, model: value, agentDefault: false }]
    }
    favBusy = 'add'; favMessage = ''; favNotice = ''
    try {
      const answer = await addModelFavourite(tool, value)
      if (life.signal.aborted) return
      applyFavourites(answer)
      favNotice = `Starred ${value} for ${toolName(tool)}.`
    } catch (e) {
      if (!life.signal.aborted) await favouriteProblem(e, previous)
    } finally {
      if (!life.signal.aborted) favBusy = ''
    }
  }

  async function removeFavourite(favourite: ModelFavourite) {
    if (!canWrite || favBusy) return
    const previous = snapshotFavourites()
    const key = favouriteKey(favourite.tool, favourite.model)
    favourites = favourites.filter(item => favouriteKey(item.tool, item.model) !== key)
    favBusy = 'remove'; favMessage = ''; favNotice = ''
    try {
      await removeModelFavourite(favourite.tool, favourite.model)
      if (life.signal.aborted) return
      // Removing answers with no body, so read the list again for its new version; the optimistic row stays if that read fails.
      try { await reloadFavourites() } catch { /* the next change reloads it after a 409 */ }
      favNotice = `Removed ${favourite.model} for ${toolName(favourite.tool)}.`
    } catch (e) {
      if (!life.signal.aborted) await favouriteProblem(e, previous)
    } finally {
      if (!life.signal.aborted) favBusy = ''
    }
  }

  async function setDefault(favourite: ModelFavourite) {
    if (!canWrite || favBusy) return
    const previous = snapshotFavourites()
    const clearing = favourite.agentDefault
    // At most one default per agent: marking one clears the others for that agent first, as the server does.
    favourites = favourites.map(item => item.tool === favourite.tool
      ? { ...item, agentDefault: !clearing && item.model === favourite.model }
      : item)
    favBusy = 'default'; favMessage = ''; favNotice = ''
    try {
      const answer = await setModelFavouriteDefault(favourite.tool, clearing ? '' : favourite.model)
      if (life.signal.aborted) return
      applyFavourites(answer)
      favNotice = clearing
        ? `Cleared the default for ${toolName(favourite.tool)}.`
        : `New sessions that pick ${toolName(favourite.tool)} use ${favourite.model}.`
    } catch (e) {
      if (!life.signal.aborted) await favouriteProblem(e, previous)
    } finally {
      if (!life.signal.aborted) favBusy = ''
    }
  }

  // The thinking level new sessions of an agent start on beside its default model. Every chat agent but Cline takes
  // one (the server decides), including OpenCode, whose levels depend on the model and are only known once it runs.
  const favouriteEfforts = (tool: string) => tool === 'cline' ? [] : ['', 'low', 'medium', 'high', ...(CATALOGUE.find(agent => agent.id === tool)?.moreEfforts ?? [])]
  async function setDefaultEffort(favourite: ModelFavourite, effort: string) {
    if (!canWrite || favBusy) return
    const previous = snapshotFavourites()
    favourites = favourites.map(item => item.tool === favourite.tool ? { ...item, effort } : item)
    favBusy = 'effort'; favMessage = ''; favNotice = ''
    try {
      applyFavourites(await setModelFavouriteDefaultEffort(favourite.tool, effort))
      favNotice = effort ? `New sessions of ${toolName(favourite.tool)} start on ${effort} effort. If the model does not offer it, they start on the nearest level it does.` : `New sessions of ${toolName(favourite.tool)} inherit effort from session defaults where available.`
    } catch (e) {
      if (!life.signal.aborted) await favouriteProblem(e, previous)
    } finally {
      if (!life.signal.aborted) favBusy = ''
    }
  }

  function moveWithinGroup(favourite: ModelFavourite, delta: number): ModelFavourite[] | null {
    const same = favourites.filter(item => item.tool === favourite.tool)
    const at = same.findIndex(item => item.model === favourite.model)
    const to = at + delta
    if (at < 0 || to < 0 || to >= same.length) return null
    const reordered = [...same]
    ;[reordered[at], reordered[to]] = [reordered[to], reordered[at]]
    let next = 0
    return favourites.map(item => item.tool === favourite.tool ? reordered[next++] : item)
  }

  async function moveFavourite(favourite: ModelFavourite, delta: number) {
    if (!canWrite || favBusy) return
    const next = moveWithinGroup(favourite, delta)
    if (!next) return
    const previous = snapshotFavourites()
    favourites = next
    favBusy = 'order'; favMessage = ''; favNotice = ''
    try {
      const answer = await reorderModelFavourites(previous.version, next.map(item => ({ tool: item.tool, model: item.model })))
      if (life.signal.aborted) return
      applyFavourites(answer)
      favNotice = 'Favourites reordered.'
    } catch (e) {
      if (!life.signal.aborted) await favouriteProblem(e, previous)
    } finally {
      if (!life.signal.aborted) favBusy = ''
    }
  }

  async function toggleStar(tool: string, model: string, starred: boolean) {
    if (!canWrite || !model) return
    if (starred) {
      const key = favouriteKey(tool, model)
      const favourite = favourites.find(item => favouriteKey(item.tool, item.model) === key)
      if (favourite) await removeFavourite(favourite)
    } else {
      await addFavourite(tool, model)
    }
  }

  async function toggleDefault(tool: string, model: string, isDefault: boolean) {
    if (!canWrite || favBusy || !tool || !model) return
    const previous = snapshotFavourites()
    const key = favouriteKey(tool, model)
    const before = favourites.find(f => favouriteKey(f.tool, f.model) === key) ?? null
    favourites = [...favourites.filter(f => !(isDefault && f.tool === tool && f.agentDefault)), { tool, model, agentDefault: !isDefault }]
      .filter((f, i, all) => all.findIndex(x => favouriteKey(x.tool, x.model) === favouriteKey(f.tool, f.model)) === i)
    favBusy = 'default'; favMessage = ''; favNotice = ''
    try {
      if (!isDefault && !before) await addModelFavourite(tool, model)
      const answer = await setModelFavouriteDefault(tool, isDefault ? '' : model)
      if (life.signal.aborted) return
      applyFavourites(answer)
      favNotice = isDefault ? `Cleared the default for ${toolName(tool)}.` : `New sessions that pick ${toolName(tool)} use ${model}.`
    } catch (e) {
      if (!life.signal.aborted) await favouriteProblem(e, previous)
    } finally {
      if (!life.signal.aborted) favBusy = ''
    }
  }

  function withStars(tool: string, options: ReturnType<typeof modelOptions>): SlotOption[] {
    return options.map(option => option.value === '' ? option : {
      ...option,
      starLabel: starLabel(tool, option.value, !!option.starred),
      onstar: () => { void toggleStar(tool, option.value, !!option.starred) },
      defaultLabel: defaultLabel(tool, option.value, !!option.isDefault),
      ondefault: () => { void toggleDefault(tool, option.value, !!option.isDefault) },
    })
  }

  function optionsForDefault(): SlotOption[] {
    if (!defaultTool) return []
    return withStars(defaultTool, modelOptions({
      tool: defaultTool, current: defaultModel, machine: addModelList.models.length ? addModelList : null, favourites, recent: [],
      suggestions: modelSuggestions(defaultTool), selectedModel: defaultModel,
      host: addHost, agentName: toolName(defaultTool),
    }))
  }

  function optionsForAdd(): SlotOption[] {
    if (!addTool) return []
    return withStars(addTool, modelOptions({
      tool: addTool, current: '', machine: addModelList.models.length ? addModelList : null,
      favourites, recent: [], suggestions: modelSuggestions(addTool),
      host: addHost, agentName: toolName(addTool),
    }))
  }

  function openModelPicker() {
    if (!canWrite || busy || !defaultTool) return
    pickerOpen = true
    void readAddModels(defaultTool)
  }
  function pickModel(value: string) {
    defaultModel = value
    pickerOpen = false
    formMessage = ''
  }

  // A slower answer for an agent no longer chosen is dropped, so the picker only lists the chosen agent's models.
  let addRead = 0
  async function readAddModels(tool: string) {
    if (!tool) return
    addMachines = []
    const mine = ++addRead
    addLoading = true; addError = ''
    try {
      const answer = await allModels(tool, life.signal)
      if (life.signal.aborted || mine !== addRead) return
      addMachines = answer.machines ?? []
    } catch (e) {
      if (life.signal.aborted || mine !== addRead) return
      addMachines = []
      addError = "Couldn't read your machines' saved models just now. Favourites, suggestions and Other still work."
      fail(e)
    } finally {
      if (!life.signal.aborted && mine === addRead) addLoading = false
    }
  }

  async function openAddPicker() {
    if (!canWrite || favBusy || !addTool) return
    addPickerOpen = true
    await readAddModels(addTool)
  }
  function addToolChanged() {
    addRead++; addLoading = false
    addPickerOpen = false
    addMachines = []
    addError = ''
  }
  async function pickAddModel(value: string) {
    addPickerOpen = false
    const model = cleanModel(value)
    if (model) await addFavourite(addTool, model)
  }

  function toolChanged() {
    defaultModel = defaultTool === loaded.tool ? loaded.model : ''
    defaultEffort = defaultTool === loaded.tool ? loaded.effort : ''
    notice = ''
    formMessage = ''
  }

  function validation(): string {
    const model = cleanModel(defaultModel)
    if (model !== '' && defaultTool === '') return 'Choose an agent before setting a model.'
    const badModel = validateModel(model)
    if (badModel) return badModel
    if (defaultEffort !== '' && (!defaultTool || !takesEffort)) return 'A thinking level needs an agent that takes one.'
    if (!effortChoices(defaultTool, true).includes(defaultEffort)) return "Choose a thinking level the agent offers, or the agent's default."
    return ''
  }

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (!canWrite || busy) return
    const problem = validation()
    if (problem) {
      formMessage = problem
      notice = ''
      await tick()
      if (defaultTool === '') agentSelect?.focus()
      else modelButton?.focus()
      return
    }
    busy = 'profile'; formMessage = ''; notice = ''
    const model = cleanModel(defaultModel), base = defaultBaseBranch.trim()
    const patch: Parameters<typeof saveProfile>[0] = {}
    if (defaultTool !== loaded.tool) patch.defaultTool = defaultTool
    if (model !== loaded.model) patch.defaultModel = model
    if (defaultEffort !== loaded.effort) patch.defaultEffort = defaultEffort
    // The billing source belongs to Cline: only a Cline default carries it, so another agent's save never sends a stale one.
    if (defaultTool === 'cline' && defaultClineSource !== loaded.source) patch.defaultClineSource = defaultClineSource
    if (base !== loaded.base) patch.defaultBaseBranch = base
    if (worktreesByDefault !== loaded.worktrees) patch.worktreesByDefault = worktreesByDefault
    if (pullLatestByDefault !== loaded.latest) patch.pullLatestByDefault = pullLatestByDefault
    if (!Object.keys(patch).length) { busy = ''; notice = 'Nothing changed.'; return }
    try {
      const answer = await saveProfile(patch)
      if (life.signal.aborted) return
      fillProfile(answer.profile)
      notice = 'Session defaults saved.'
    } catch (err) {
      if (life.signal.aborted) return
      fail(err)
      formMessage = err instanceof ApiError && err.message ? err.message : "Couldn't save your defaults just now. Try again."
    } finally {
      if (!life.signal.aborted) busy = ''
    }
  }

  // A gated chat's switch applies at once and sends only its own agent. A refused save puts the box back as the server has it.
  async function toggleChat(id: string, on: boolean) {
    busy = 'chat'; formMessage = ''; notice = ''
    try {
      const answer = await saveProfile(chatTogglePatch(id, on))
      if (life.signal.aborted) return
      chatOn = answer.chatEnabled ?? chatOn
    } catch (err) {
      if (life.signal.aborted) return
      fail(err)
      const box = chatBoxes[id]
      if (box) box.checked = chatOn[id] === true
      formMessage = err instanceof ApiError && err.message ? err.message : "Couldn't change that just now. Try again."
    } finally {
      if (!life.signal.aborted) busy = ''
    }
  }

  onMount(() => {
    const coarse = matchMedia('(pointer: coarse)')
    const readPointer = () => { touch = coarse.matches }
    readPointer()
    coarse.addEventListener?.('change', readPointer)
    void loadProfile()
    void favs.load().then(() => { if (!life.signal.aborted) favouritesLoading = false })
    return () => { life.abort(); coarse.removeEventListener?.('change', readPointer) }
  })
</script>

<section class="block" aria-labelledby="agents-title">
  <h2 id="agents-title">Agents</h2>
  <p class="muted">Choose what new sessions start with when they don't belong to a project, and keep the models you reach for.</p>
  {#if !canWrite}<p class="muted readonly">Viewer accounts can read these defaults but can't change them.</p>{/if}

  {#if formMessage}<p class="notice bad" role="alert">{formMessage}</p>{/if}
  {#if notice}<p class="notice good" role="status">{notice}</p>{/if}

  <h3>New sessions without a project</h3>
  <form onsubmit={save} aria-busy={busy === 'profile'}>
    <div class="grid2">
      <label><span>Agent</span>
        <select id="agents-tool" aria-label="Default agent" bind:this={agentSelect} value={defaultTool} onchange={event => { defaultTool = event.currentTarget.value; toolChanged() }} disabled={!canWrite || loading || busy === 'profile'}>
          <option value="">The first available agent</option>
          {#each agents as agent (agent.id)}<option value={agent.id}>{agent.name}</option>{/each}
        </select>
        <small>Changing agent resets the model and effort.</small>
      </label>

      <div class="field">
        <span>Model</span>
        <button id="agents-model" type="button" class="picker" bind:this={modelButton} disabled={!canWrite || !defaultTool || busy === 'profile'}
          aria-haspopup="dialog" aria-label={`Model: ${modelLabel}`} onclick={openModelPicker}>
          <span class="value">{modelLabel}</span><span class="chev" aria-hidden="true">⌄</span>
        </button>
        {#if !defaultTool}<small>Choose an agent before setting a model.</small>{:else}<small>Choose from your machines or enter a model name.</small>{/if}
      </div>

      {#if takesEffort}
        <label><span>Effort</span>
          <select id="agents-effort" aria-label="Default effort" bind:value={defaultEffort} disabled={!canWrite || busy === 'profile'}>
            {#each effortChoices(defaultTool, true) as value (value || 'default')}<option value={value}>{value || 'The agent’s default'}</option>{/each}
          </select>
          <small>Available levels depend on the machine and model.</small>
        </label>
      {/if}

      {#if defaultTool === 'cline'}
        <ClineSourceSelect label="Default source" value={defaultClineSource} saved={defaultClineSource} disabled={!canWrite || busy === 'profile'} star={false} note="The billing source new Cline sessions start on." onchange={next => { defaultClineSource = next; formMessage = '' }} />
      {/if}

    </div>
    {#if override}
      <div class="priority">
        <div><strong>{toolName(defaultTool)} uses {override.model}{override.effort ? ' · ' + override.effort + ' effort' : ''}</strong>
          <p>This favourite takes priority over the model{override.effort ? ' and effort' : ''} above. Clearing it takes effect immediately and keeps the favourite.</p>
        </div>
        <button class="btn" type="button" disabled={!canWrite || !!favBusy} onclick={() => override && void setDefault(override)}>Clear override</button>
      </div>
    {:else if defaultTool === 'opencode'}
      <p class="muted">For OpenCode chat effort, set a default in <a href="#agents-favourites">Favourite models</a>. OpenCode terminals have no effort setting.</p>
    {/if}
    <div class="grid2">
      <label><span>Base branch for fresh worktrees</span>
        <input id="agents-branch" aria-label="Base branch for fresh worktrees" bind:value={defaultBaseBranch} placeholder="The repository's default" autocomplete="off" spellcheck="false" maxlength="255" disabled={!canWrite || busy === 'profile'} />
        <small>Used when a session starts in a new worktree. Empty follows the repository.</small>
      </label>

      <label><span>Worktrees by default</span>
        <select id="agents-worktrees" aria-label="Worktrees by default" bind:value={worktreesByDefault} disabled={!canWrite || busy === 'profile'}>
          <option value={false}>No — start in the folder itself</option>
          <option value={true}>Yes — start in a fresh worktree</option>
        </select>
        <small>Projects can override this.</small>
      </label>

      <label><span>Latest code in fresh worktrees</span>
        <select id="agents-latest" aria-label="Latest code in fresh worktrees" bind:value={pullLatestByDefault} disabled={!canWrite || busy === 'profile'}>
          <option value={true}>Yes — start from GitHub's latest</option>
          <option value={false}>No — use this machine's copy</option>
        </select>
        <small>Projects can override this, and each start can choose.</small>
      </label>
    </div>
    <div class="formacts">
      <button type="submit" class="btn primary" disabled={!canWrite || !profileLoaded || loading || busy === 'profile'}>{busy === 'profile' ? 'Saving…' : 'Save defaults'}</button>
      {#if !profileLoaded && !loading}<button type="button" class="btn" onclick={() => void loadProfile()}>Retry</button>{/if}
    </div>
  </form>

  <fieldset class="chatgate" disabled={!canWrite || loading || !profileLoaded || busy !== ''}>
    <legend>Gaffer chats still being verified</legend>
    <p class="muted">{CHAT_GATE_HELP}</p>
    {#each chatToggles(chatOn) as chat (chat.id)}
      <label class="check"><input type="checkbox" bind:this={chatBoxes[chat.id]} checked={chat.on} onchange={event => void toggleChat(chat.id, event.currentTarget.checked)} /> <span>{chat.label}</span></label>
    {/each}
  </fieldset>

  <section class="usage" data-usage-note aria-labelledby="agents-usage-title">
    <h3 id="agents-usage-title">Usage</h3>
    <p class="muted">{PLAN_LIMITS_HELP}</p>
    <p class="see"><a href="/usage">See all usage</a><a href={AGENT_ACCOUNTS_DOC_URL} target="_blank" rel="noopener noreferrer">Which agents reet can read<span class="vh"> (opens in a new tab)</span></a></p>
  </section>

  <h3 id="agents-favourites">Favourite models</h3>
  <p class="muted">Choose one default per agent. It takes priority over project and account choices. Changes here save immediately.</p>
  {#if favMessage}<p class="notice bad" role="alert">{favMessage}</p>{/if}
  {#if favNotice}<p class="notice good" role="status">{favNotice}</p>{/if}

  {#if favouritesLoading}
    <Skeleton label="Reading your favourite models…" shape="rows" count={3} />
  {:else if groups.length === 0}
    <p class="muted">No favourite models yet. Add one below, or star one from a model picker.</p>
  {:else}
    {#each groups as group (group.tool)}
      <section class="favgroup" aria-labelledby={`agents-fav-${group.tool}`}>
        <h4 id={`agents-fav-${group.tool}`}>{group.name}</h4>
        <ul class="favs">
          {#each group.items as item (favouriteKey(item.fav.tool, item.fav.model))}
            <li class:active={item.fav.agentDefault}>
              <button type="button" class="choice" aria-pressed={!!item.fav.agentDefault}
                disabled={!canWrite || !!favBusy} onclick={() => void setDefault(item.fav)}>
                <strong>{item.fav.model}</strong>
                <span>{item.fav.agentDefault ? '✓ Default' : 'Set default'}</span>
              </button>
              <div class="favactions">
                {#if item.count > 1}
                <button type="button" class="btn quiet" disabled={!canWrite || !!favBusy || item.inGroup === 0}
                  aria-label={`Move ${item.fav.model} up for ${group.name}`} onclick={() => void moveFavourite(item.fav, -1)}>Move up</button>
                <button type="button" class="btn quiet" disabled={!canWrite || !!favBusy || item.inGroup === item.count - 1}
                  aria-label={`Move ${item.fav.model} down for ${group.name}`} onclick={() => void moveFavourite(item.fav, 1)}>Move down</button>
                {/if}
                <button type="button" class="btn quiet danger" disabled={!canWrite || !!favBusy}
                  aria-label={`Remove ${item.fav.model} for ${group.name}`} onclick={() => void removeFavourite(item.fav)}>Remove</button>
              </div>
              {#if item.fav.agentDefault}
                {#if favouriteEfforts(group.tool).length}
                  <fieldset class="levels" disabled={!canWrite || !!favBusy}>
                    <legend>{group.tool === 'opencode' ? 'Chat effort' : 'Effort'}</legend>
                    {#each favouriteEfforts(group.tool) as level}
                      <label>
                        <input type="radio" name={'effort-' + group.tool} value={level}
                          checked={(item.fav.effort ?? '') === level} onchange={() => void setDefaultEffort(item.fav, level)} />
                        <span>{level ? level[0].toUpperCase() + level.slice(1) : 'Inherit'}</span>
                      </label>
                    {/each}
                  </fieldset>
                {:else}
                  <small>Cline chat has no effort setting.</small>
                {/if}
              {/if}
            </li>
          {/each}
        </ul>
      </section>
    {/each}
  {/if}

  <div class="add">
    <h4>Add a model</h4>
    <div class="addrow">
      <label><span>Agent for the new favourite</span>
        <select id="agents-add-tool" aria-label="Agent for the new favourite" bind:value={addTool} onchange={addToolChanged} disabled={!canWrite || !!favBusy}>
          {#each agents as agent (agent.id)}<option value={agent.id}>{agent.name}</option>{/each}
        </select>
      </label>
      <button id="agents-add-model" type="button" class="picker addpicker" bind:this={addButton} disabled={!canWrite || !addTool || !!favBusy}
        aria-haspopup="dialog" aria-label={`Add a model for ${addName}`} onclick={() => void openAddPicker()}>
        <span class="value">Choose a model</span><span class="chev" aria-hidden="true">⌄</span>
      </button>
    </div>
    <p class="muted small">The picker reads the saved lists from all your machines, then reet's suggestions; Other takes any name the agent accepts.</p>
  </div>
</section>

{#if pickerOpen}
  <SlotPicker label="Model" options={optionsForDefault()} value={defaultModel} sheet={touch} opener={modelButton}
    filter="Filter models"
    status={addStatus}
    other={{ label: 'Other…', field: 'Model name', validate: validateModel }}
    onpick={pickModel} onclose={() => { pickerOpen = false }} />
{/if}

{#if addPickerOpen}
  <SlotPicker label="Add a favourite model" options={optionsForAdd()} value="" sheet={touch} opener={addButton}
    filter="Filter models" status={addStatus}
    other={{ label: 'Other…', field: 'Model name', validate: validateModel }}
    onpick={(value) => void pickAddModel(value)} onclose={() => { addPickerOpen = false }} />
{/if}

<style>
  .block { margin-top: 24px; padding: clamp(16px, 3vw, 28px); border: 1px solid var(--line); border-radius: 12px; background: var(--card); min-width: 0; }
  h2 { margin: 0; font: 500 1.35rem/1.25 var(--serif); }
  h3 { margin: 24px 0 0; font: 600 1.02rem/1.3 var(--sans); }
  h4 { margin: 0 0 8px; font: 600 .9rem/1.3 var(--sans); color: var(--ink); }
  .muted { margin: 8px 0 0; color: var(--muted); font-size: 0.875rem; line-height: 1.5; }
  .muted.small { font-size: 0.875rem; }
  .readonly { color: var(--ink-soft); }
  .notice { margin: 12px 0 0; padding: 8px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); font-size: 0.875rem; }
  .notice.bad { border-color: var(--bad); }
  .notice.good { border-color: var(--good); }
  form { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; margin-top: 12px; }
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; min-width: 0; }
  .grid2 label, .field, .addrow label { display: grid; gap: 4px; font-size: 0.875rem; color: var(--muted); min-width: 0; }
  .grid2 small { color: var(--muted); font-size: 0.875rem; line-height: 1.45; }
  select, input { min-width: 0; width: 100%; min-height: 42px; padding: 8px 12px; font: inherit; color: var(--ink); background: var(--bg); border: 1px solid var(--line); border-radius: 8px; }
  select:disabled, input:disabled { opacity: .6; }
  .picker { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-width: 0; width: 100%; min-height: 42px; padding: 8px 12px; font: inherit; color: var(--ink); text-align: left; background: var(--bg); border: 1px solid var(--line); border-radius: 8px; cursor: pointer; }
  .picker:disabled { opacity: .55; cursor: default; }
  .picker .value { min-width: 0; overflow-wrap: anywhere; }
  .picker .chev { flex: none; color: var(--muted); }
  .formacts { display: flex; justify-content: flex-end; }
  .usage .see { display: flex; flex-wrap: wrap; gap: 0 20px; margin: 4px 0 0; }
  .usage .see a { display: inline-flex; align-items: center; min-height: 32px; color: var(--accent-text); }
  .usage .see a:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: 4px; }
  @media (pointer: coarse) { .usage .see a { min-height: 44px; } }
  .chatgate { margin: 24px 0 0; padding: 0; border: 0; min-width: 0; }
  .chatgate legend { padding: 0; font: 600 1.02rem/1.3 var(--sans); }
  .chatgate .check { display: flex; align-items: center; gap: 10px; min-height: 36px; margin-top: 8px; color: var(--ink); font-size: 0.95rem; }
  .chatgate .check input { flex: none; width: 18px; height: 18px; min-height: 0; padding: 0; accent-color: var(--accent); }
  @media (pointer: coarse) { .chatgate .check { min-height: 44px; } }
  .favgroup { margin-top: 16px; min-width: 0; }
  .favs { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
  .favs li { display: flex; align-items: flex-start; justify-content: space-between; gap: 8px 16px; flex-wrap: wrap; padding: 12px 0; border-bottom: 1px solid var(--line); min-width: 0; }
  .priority, .active { background: var(--accent-wash); border-radius: 10px; }
  .priority { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; padding: 14px; }
  .priority div { flex: 1 1 260px; overflow-wrap: anywhere; }
  .priority p { margin: 4px 0 0; font-size: .875rem; }
  .favs li { padding: 10px 12px; align-items: center; }
  .favs li.active { border: 1px solid var(--accent-text); }
  .choice { flex: 1 1 260px; min-width: 0; display: flex; align-items: center; flex-wrap: wrap; gap: 8px; min-height: 44px; padding: 0; background: transparent; border: 0; font: inherit; text-align: left; color: var(--ink); cursor: pointer; }
  .choice strong { overflow-wrap: anywhere; }
  .choice span { color: var(--accent-text); font-size: .875rem; }
  .choice:hover span { text-decoration: underline; }
  .favactions { display: flex; align-items: center; flex-wrap: wrap; }
  .levels { min-width: 0; flex-basis: 100%; margin: 0; padding: 0; border: 0; display: flex; gap: 4px; flex-wrap: wrap; }
  .levels legend { padding: 0 0 6px; font-size: .875rem; }
  .levels label { position: relative; flex: 1 0 66px; }
  .levels input { position: absolute; inset: 0; height: 100%; margin: 0; opacity: 0; cursor: pointer; }
  .levels span { display: grid; place-items: center; min-height: 44px; background: var(--bg); border-radius: 7px; font-size: .875rem; }
  .levels input:checked + span { background: var(--accent); color: var(--accent-ink); font-weight: 600; }
  .levels input:focus-visible + span { outline: 2px solid var(--ink); outline-offset: 1px; }
  .levels:disabled, .choice:disabled { opacity: .65; }
  .add { margin-top: 24px; padding-top: 16px; border-top: 1px solid var(--line); min-width: 0; }
  .addrow { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 12px; align-items: end; }
  .addpicker { align-self: end; }
  /* On a phone a field under 16 px makes the browser zoom in when it is focused. */
  @media (max-width: 650px) { select, input { font-size: 16px; } }
  @media (max-width: 560px) {
    .grid2, .addrow { grid-template-columns: 1fr; }
    .formacts { justify-content: stretch; }
    .formacts button { width: 100%; }
  }
  /* Touch targets are thumb-sized: 44 px for each control. */
  @media (pointer: coarse) {
    select, input, .picker, button { min-height: 44px; }
    .favactions button { min-width: 44px; }
  }
</style>

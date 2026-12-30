import { CATALOGUE, CHAT_AGENTS, agentDisplayName } from './catalogue'

export type ModelState = 'listed' | 'unsupported' | 'failed' | 'off' | 'offline' | 'update'
/** `efforts` are the levels this model takes: absent when the agent does not say, empty when it takes none. `sources` are
 *  the Cline billing sources that offer it. A machine on an older reet sends neither, and no name. */
export type ModelEntry = { id: string; provider: string; name?: string; efforts?: string[]; sources?: string[] }
export type MachineModels = {
  tool: string
  state: ModelState
  models: ModelEntry[]
  more: boolean
  source: string
  version: string
  fetchedAt: number | null
  checkedAt: number | null
  reason: string
  sentence: string
}
/** The words for a model shown as a label: the adapter's own placeholder reads "Agent default". What is sent is unchanged. */
export const modelLabel = (model: string | undefined): string => (model === 'default' ? 'Agent default' : model ?? '')

/** What a model button is called for a screen reader: the name, then the id when it shows one. */
export const modelSaid = ({ name, id }: { name: string; id: string }): string => id ? `${name}, ${id}` : name

export type ModelFavourite = { tool: string; model: string; agentDefault: boolean; effort?: string }
export type ModelOption = {
  value: string
  label: string
  detail?: string
  group: string
  disabled?: boolean
  reason?: string
  starred?: boolean
  isDefault?: boolean
}
export type ModelOptionsInput = {
  tool: string
  current?: string
  machine?: MachineModels | null
  favourites: ModelFavourite[]
  recent: string[]
  suggestions: string[]
  selectedModel?: string | null
  host?: string
  agentName?: string
  /** The list is every machine on the account merged, not one machine's: it is named "your machines". */
  everywhere?: boolean
  /** The billing source in force (Cline) and its words: a model that names its sources is offered only on them. */
  source?: string
  sourceName?: string
}
export type LaunchDefaultSource = {
  defaultTool?: string
  defaultModel?: string
  defaultEffort?: string
  defaultClineSource?: string
}
export type ResolveLaunchDefaultsInput = {
  explicitAgent?: string
  project?: LaunchDefaultSource | null
  account?: LaunchDefaultSource | null
  favouriteDefault?: { tool: string; model: string; effort?: string } | string | null
  availableAgents?: readonly string[]
  /** The Cline source the person has chosen, when one is shown: a default model follows the saved default source. */
  chosenSource?: string
}
export type ResolvedLaunchDefaults = { agent: string; model: string; effort: string }
export type ModelStatus = { label: string; sentence: string; canRefresh: boolean; age: string }
export type RecentSession = { tool?: string | null; model?: string | null; createdAt?: number | null; updatedAt?: number | null }

const agentNameOf = (tool: string): string => agentDisplayName(tool)

export function providerOf(id: string): string {
  const slash = id.indexOf('/')
  return slash < 0 ? '' : id.slice(0, slash)
}

export function dedupeModels(entries: readonly ModelEntry[]): ModelEntry[] {
  const seen = new Set<string>()
  const out: ModelEntry[] = []
  for (const entry of entries) {
    if (seen.has(entry.id)) continue
    seen.add(entry.id)
    out.push({ ...entry, provider: entry.provider ?? providerOf(entry.id) })
  }
  return out
}

/** The options that hold every word typed, in any order, by name or detail (a model's id). When none does, a word may also be
 *  short for one that starts with the same letter: "ds" finds "deepseek". The empty choice is known by its name alone. */
export function filterOptions<T extends { value: string; label: string; detail?: string; group?: string }>(options: readonly T[], text: string): T[] {
  const typed = text.toLowerCase().split(/\s+/).filter(Boolean)
  const said = (o: T) => (o.value ? `${o.label} ${o.detail ?? ''}` : o.label).toLowerCase()
  const short = (word: string, all: string) => all.split(/[^a-z0-9.]+/).some(one => {
    let at = 0
    if (one[0] === word[0]) for (const letter of one) if (letter === word[at]) at++
    return at === word.length
  })
  const found = options.filter(o => named(o, text) || typed.every(word => said(o).includes(word)))
  return found.length ? exactFirst(found, text) : options.filter(o => typed.every(word => said(o).includes(word) || short(word, said(o))))
}

const named = (o: { value: string; label: string }, text: string): boolean => !!text.trim() && [o.label, o.value].some(name => name.toLowerCase() === text.trim().toLowerCase())

/** The options in their own order, except that one named exactly what was typed comes first and brings its group with it. */
export function exactFirst<T extends { value: string; label: string; group?: string }>(options: readonly T[], text: string): T[] {
  const exact = options.filter(o => named(o, text))
  const rank = (o: T) => exact.includes(o) ? 0 : exact.some(one => one.group === o.group) ? 1 : 2
  return exact.length ? [...options].sort((a, b) => rank(a) - rank(b)) : [...options]
}

/** Whether a billing source offers a model: every one does when the model names none, or no source is in force. */
export const onSource = (entry: ModelEntry, source: string): boolean => !source || !entry.sources?.length || entry.sources.includes(source)

/** A model the billing source in force does not offer, by the machine's own list, with that source's id for the same model
 *  when it has one. Null when it does, or when the list cannot say. */
export function clineMismatch(list: Pick<MachineModels, 'models' | 'more'> | null | undefined, source: string, model: string): { same: string } | null {
  const offered = source ? list?.models?.filter(one => one.sources?.includes(source)) ?? [] : []
  const entry = list?.models?.find(one => one.id === model)
  if (!model || !offered.length || (entry ? onSource(entry, source) : list?.more)) return null
  const tail = (id: string) => id.slice(id.indexOf('/') + 1)
  return { same: offered.find(one => tail(one.id) === tail(model))?.id ?? '' }
}

/** A chosen model as a page shows it: its name from the machine's list, and its id where that says more than the name. */
export function modelNamed(list: Pick<MachineModels, 'models'> | null | undefined, model: string): { name: string; id: string } {
  const name = list?.models?.find(one => one.id === model)?.name
  return name && name.toLowerCase() !== model.toLowerCase() ? { name, id: model } : { name: name || model, id: '' }
}

export function recentModels(sessions: readonly RecentSession[], tool: string, limit = 3): string[] {
  const count = Number.isFinite(limit) ? Math.max(0, Math.floor(limit)) : 0
  if (count === 0) return []
  const newest = [...sessions].sort((a, b) => ((b.updatedAt ?? b.createdAt) ?? 0) - ((a.updatedAt ?? a.createdAt) ?? 0))
  const seen = new Set<string>()
  const out: string[] = []
  for (const session of newest) {
    if (session.tool !== tool) continue
    const model = String(session.model ?? '').trim()
    if (!model || seen.has(model)) continue
    seen.add(model)
    out.push(model)
    if (out.length === count) break
  }
  return out
}

export function modelOptions({
  tool, current = '', machine = null, favourites, recent, suggestions,
  selectedModel = null, host = '', agentName = '', everywhere = false, source = '', sourceName = '',
}: ModelOptionsInput): ModelOption[] {
  const out: ModelOption[] = []
  const seen = new Set<string>()
  const add = (option: ModelOption) => {
    if (seen.has(option.value)) return
    seen.add(option.value)
    out.push(option)
  }

  const agent = agentName || agentNameOf(tool)
  const machineName = everywhere ? 'your machines' : host || 'this machine'
  const known = new Map((machine?.models ?? []).map(entry => [entry.id, entry]))
  // What a row says of its model: the agent's own name for it with the id beneath, or why the list does not have it.
  const words = (id: string): { label: string; detail?: string } => {
    const entry = known.get(id)
    if (entry && !onSource(entry, source)) return { label: entry.name || id, detail: `${id} · not offered by ${sourceName || source}` }
    if (entry) { const shown = modelNamed(machine, id); return { label: shown.name, ...(shown.id ? { detail: id } : {}) } }
    if (known.size) return { label: id, detail: everywhere ? 'not on your machines' : `not in ${machineName}’s list` }
    return { label: id }
  }
  add({
    value: '', label: 'Agent default',
    detail: host && !everywhere ? `${host}’s ${agent} decides` : 'the agent decides',
    group: 'Agent default',
  })

  for (const favourite of favourites) {
    if (favourite.tool !== tool || !favourite.model) continue
    add({
      value: favourite.model, ...words(favourite.model), group: 'Favourites', starred: true,
      ...(favourite.agentDefault ? { isDefault: true } : {}),
    })
  }

  for (const model of recent) {
    const value = String(model ?? '').trim()
    if (!value) continue
    add({ value, ...words(value), group: 'Recent' })
  }

  const machineList = machine?.models?.length ? dedupeModels(machine.models).filter(entry => onSource(entry, source)) : []
  const providers = [...new Set(machineList.map(entry => entry.provider ?? providerOf(entry.id)))]
  for (const provider of providers) {
    const group = provider ? `On ${machineName} · ${provider}` : `On ${machineName}`
    for (const entry of machineList) {
      if ((entry.provider ?? providerOf(entry.id)) !== provider) continue
      add({ value: entry.id, ...words(entry.id), group })
    }
  }

  // A machine that has given its whole list has said what there is: reet's own guesses would only offer what it lacks.
  const whole = machine?.state === 'listed' && !!machine.models?.length && !machine.more
  for (let i = 0; !whole && i < suggestions.length; i++) {
    const value = String(suggestions[i] ?? '').trim()
    if (!value) continue
    add({ value, ...words(value), group: 'reet’s suggestions' })
  }

  const selected = selectedModel == null ? current : selectedModel
  const value = String(selected ?? '').trim()
  if (value && !seen.has(value)) add({ value, ...words(value), group: 'Current' })

  return out
}

/**
 * Each agent's own default as a launch reads it: its default model, its default effort, or both. An agent with an
 * effort and no default model has an empty model, which leaves the model to the agent.
 */
export function agentDefaults(favourites: ModelFavourite[], efforts: Record<string, string> = {}): ModelFavourite[] {
  const out = favourites.filter(f => f.agentDefault).map(f => ({ ...f, effort: efforts[f.tool] ?? f.effort }))
  for (const [tool, effort] of Object.entries(efforts)) {
    if (effort && !out.some(f => f.tool === tool)) out.push({ tool, model: '', agentDefault: true, effort })
  }
  return out
}

export function resolveLaunchDefaults({
  explicitAgent = '', project = null, account = null, favouriteDefault = null, availableAgents = [], chosenSource,
}: ResolveLaunchDefaultsInput): ResolvedLaunchDefaults {
  const agent = explicitAgent || project?.defaultTool || account?.defaultTool || availableAgents[0] || ''
  // The nearer choice wins: the project's default for this agent, then the person's own default for the agent (Account,
  // Agents), then the older account default kept from before each agent had its own.
  const favourite = typeof favouriteDefault === 'string'
    ? favouriteDefault
    : favouriteDefault && favouriteDefault.tool === agent ? favouriteDefault.model : ''
  let model = ''
  if (agent && project?.defaultTool === agent && project.defaultModel) model = project.defaultModel
  else if (favourite) model = favourite
  else if (agent && account?.defaultTool === agent && account.defaultModel) model = account.defaultModel

  // A Cline default model belongs to the source it was chosen under: it prefills only while the chosen source is the
  // saved default source (or none is saved, or none is chosen yet), so a model is never sent to another source.
  const savedSource = account?.defaultClineSource ?? ''
  if (agent === 'cline' && savedSource && chosenSource !== undefined && chosenSource !== savedSource) model = ''

  // The effort follows the same order, on its own: a project that names a model and no effort leaves the agent's.
  const favouriteEffort = typeof favouriteDefault === 'object' && favouriteDefault?.tool === agent ? favouriteDefault.effort ?? '' : ''
  let effort = ''
  if (agent && project?.defaultTool === agent && project.defaultEffort) effort = project.defaultEffort
  else if (favouriteEffort) effort = favouriteEffort
  else if (agent && account?.defaultTool === agent && account.defaultEffort) effort = account.defaultEffort
  // Kept for an agent whose chat alone takes one (OpenCode): the launch drops it where it starts as a terminal.
  const entry = CATALOGUE.find(entry => entry.id === agent)
  if (!entry?.effort && (entry?.chatEffort === false || !CHAT_AGENTS.includes(agent))) effort = ''

  return { agent, model, effort }
}

export function formatAge(now: number, timestamp: number | null | undefined): string {
  if (typeof timestamp !== 'number' || !Number.isFinite(timestamp) || timestamp <= 0 || timestamp > now) return ''
  const seconds = Math.floor((now - timestamp) / 1000)
  if (seconds < 60) return `${seconds} s ago`
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return `${minutes} min ago`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return `${hours} h ago`
  return `${Math.floor(hours / 24)} d ago`
}

const STATUS_LABELS: Record<ModelState, string> = {
  listed: 'Read',
  unsupported: 'Not supported',
  failed: 'Couldn’t read',
  off: 'Off',
  offline: 'Offline',
  update: 'Update reet',
}

function statusSentence(state: ModelState, host: string): string {
  const machine = host || 'that machine'
  switch (state) {
    case 'listed': return `Models read from ${machine}.`
    case 'unsupported': return 'reet can’t read this agent’s models; showing suggestions.'
    case 'failed': return 'That machine couldn’t read its models.'
    case 'off': return 'Models are switched off on that machine.'
    case 'offline': return host ? `${host} is offline.` : 'That machine is offline.'
    case 'update': return 'Update reet on that machine to read its models.'
  }
}

export function modelStatus(machine: MachineModels | null | undefined, host: string): ModelStatus {
  if (!machine) return { label: STATUS_LABELS.offline, sentence: statusSentence('offline', host), canRefresh: false, age: '' }
  const state = machine.state
  const at = state === 'failed' ? machine.checkedAt : machine.fetchedAt
  return {
    label: STATUS_LABELS[state] ?? state,
    sentence: machine.sentence?.trim() ? machine.sentence : statusSentence(state, host),
    canRefresh: state === 'listed' || state === 'failed',
    age: formatAge(Date.now(), at),
  }
}

/** An agent's terminal effort levels. `more` adds the levels beyond high, which only a machine with effort-levels-v1 takes;
 *  a saved default has no machine in view, so it offers them all. */
export function effortChoices(tool: string, more = false): string[] {
  const agent = CATALOGUE.find(entry => entry.id === tool)
  return agent?.effort ? ['', 'low', 'medium', 'high', ...(more ? agent.moreEfforts ?? [] : [])] : ['']
}

/** The levels a chosen model takes, narrowed from what the surface could offer (`levels`, with '' for the agent's own).
 *  A model the machine says nothing about keeps them all; one that takes none keeps only ''. In a `chat` that takes an
 *  effort the model's own list wins, as it does on the controller: the chat's description is one list for every model, so
 *  it can lack a level this one has (OpenCode describes none, Antigravity stops at high). */
export function modelEfforts(levels: readonly string[], machine: Pick<MachineModels, 'models'> | null | undefined, model: string, chat = false): string[] {
  const efforts = machine?.models?.find(entry => entry.id === model)?.efforts
  if (chat && efforts && levels.some(Boolean)) return [...levels.filter(level => !level), ...efforts]
  return efforts ? levels.filter(level => !level || efforts.includes(level)) : [...levels]
}

/** The levels a saved default for an agent can name: its terminal's, or its chat's where only the chat takes one (OpenCode),
 *  which goes beyond high for a model whose machine says so. The chosen model narrows them. */
export function defaultEfforts(tool: string, machine: Pick<MachineModels, 'models'> | null | undefined, model: string): string[] {
  const own = effortChoices(tool, true)
  if (own.length > 1 || !CHAT_AGENTS.includes(tool)) return modelEfforts(own, machine, model)
  const said = machine?.models?.some(entry => entry.id === model && entry.efforts)
  return modelEfforts(['', 'low', 'medium', 'high', ...(said ? ['xhigh', 'max'] : [])], machine, model)
}

/** Where an agent's saved effort does not reach, or '' when it reaches chats and terminals alike. */
export function effortReach(tool: string): string {
  const agent = CATALOGUE.find(entry => entry.id === tool)
  return agent?.chatEffort === false ? 'Effort reaches terminals only.' : agent && !agent.effort ? 'Effort reaches chats only.' : ''
}

export function moveFavourite<T>(items: readonly T[], index: number, delta: number): T[] {
  const out = [...items]
  const to = index + delta
  if (!Number.isInteger(index) || index < 0 || index >= out.length || !Number.isInteger(to) || to < 0 || to >= out.length) return out
  const [item] = out.splice(index, 1)
  out.splice(to, 0, item)
  return out
}

export function favouriteKey(tool: string, model: string): string {
  return tool + '\u0000' + model
}

export function starLabel(tool: string, model: string, starred: boolean): string {
  return `${starred ? 'Unstar' : 'Star'} ${model} for ${agentNameOf(tool)}`
}

export function defaultLabel(tool: string, model: string, isDefault: boolean): string {
  return isDefault ? `Clear ${model} as the default for ${agentNameOf(tool)}` : `Make default: ${model} for ${agentNameOf(tool)}`
}

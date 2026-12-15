import { CATALOGUE, agentDisplayName } from './catalogue'

export type ModelState = 'listed' | 'unsupported' | 'failed' | 'off' | 'offline' | 'update'
export type ModelEntry = { id: string; provider: string }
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
    out.push({ id: entry.id, provider: entry.provider ?? providerOf(entry.id) })
  }
  return out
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
  selectedModel = null, host = '', agentName = '', everywhere = false,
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
  const missingDetail = everywhere ? 'not on your machines' : `not in ${machineName}’s list`
  add({
    value: '', label: 'Agent default',
    detail: host && !everywhere ? `${host}’s ${agent} decides` : 'the agent decides',
    group: 'Agent default',
  })

  for (const favourite of favourites) {
    if (favourite.tool !== tool || !favourite.model) continue
    const missing = !!machine?.models?.length && !machine.models.some(entry => entry.id === favourite.model)
    add({
      value: favourite.model, label: favourite.model, group: 'Favourites', starred: true,
      ...(favourite.agentDefault ? { isDefault: true } : {}),
      ...(missing ? { detail: missingDetail } : {}),
    })
  }

  for (const model of recent) {
    const value = String(model ?? '').trim()
    if (!value) continue
    add({ value, label: value, group: 'Recent' })
  }

  const machineList = machine?.models?.length ? dedupeModels(machine.models) : []
  const providers = [...new Set(machineList.map(entry => entry.provider ?? providerOf(entry.id)))]
  for (const provider of providers) {
    const group = provider ? `On ${machineName} · ${provider}` : `On ${machineName}`
    for (const entry of machineList) {
      if ((entry.provider ?? providerOf(entry.id)) !== provider) continue
      add({ value: entry.id, label: entry.id, group })
    }
  }

  for (let i = 0; i < suggestions.length; i++) {
    const value = String(suggestions[i] ?? '').trim()
    if (!value) continue
    const missing = machineList.length > 0 && !machineList.some(entry => entry.id === value)
    add({
      value, label: value, group: 'reet’s suggestions',
      ...(missing ? { detail: missingDetail } : {}),
    })
  }

  const selected = selectedModel == null ? current : selectedModel
  const value = String(selected ?? '').trim()
  if (value && !seen.has(value)) add({ value, label: value, group: 'Current' })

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
  if (!CATALOGUE.find(entry => entry.id === agent)?.effort) effort = ''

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
  return isDefault ? `Clear ${model} as the default for ${agentNameOf(tool)}` : `Make ${model} the default for ${agentNameOf(tool)}`
}

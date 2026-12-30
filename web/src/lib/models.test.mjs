import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
}).outputText
const asURL = text => `data:text/javascript;base64,${Buffer.from(text).toString('base64')}`
const catalogue = asURL(compile('./catalogue.ts'))
const modelSource = compile('./models.ts').replace("from './catalogue'", `from '${catalogue}'`)
const {
  providerOf, dedupeModels, recentModels, modelOptions, filterOptions, modelEfforts, resolveLaunchDefaults, agentDefaults, clineMismatch, defaultEfforts, modelNamed,
  modelStatus, formatAge, effortChoices, moveFavourite, favouriteKey, starLabel, defaultLabel,
} = await import(asURL(modelSource))
const { CATALOGUE, effortLabel, effortWord } = await import(catalogue)
const terminal = await import(asURL(compile('./terminal/api.ts').replace("from '../projects'", `from '${asURL('export {}')}'`)))
const api = await import(asURL(compile('./api.ts').replace("from './inflight'", `from '${asURL(compile('./inflight.ts'))}'`)))
const launchOptions = await import(asURL(compile('./terminal/launchOptions.ts')
 .replace("from '../catalogue'", `from '${asURL(compile('./catalogue.ts'))}'`)
 .replace("from '../models'", `from '${asURL(modelSource)}'`)
 .replace("from './api'", `from '${asURL(compile('./terminal/api.ts'))}'`)))

test('Gaffer launch effort follows the selected machine and agent, while terminal mappings stay fixed', () => {
 const caps = { acp: true, acpLiveControls: true, acpStartOptions: true, acpAgents: [{ tool: 'codex', adapter: 'codex-acp', state: 'available', options: [
  { id: 'reasoning_effort', category: 'thought_level', values: ['low','high','ultra'] },
  { id: 'collaboration_mode', category: 'collaboration_mode', values: ['default','plan'] },
 ] }] }
 // The Start dialog reads the agent's own thinking levels, never a list of ours; the agent confirms the value before any prompt.
 assert.deepEqual(launchOptions.launchEfforts('codex', caps, true), ['', 'low','high','ultra'])
 const claudeCaps = { acp: true, acpLiveControls: true, acpStartOptions: true, acpAgents: [{ tool: 'claude', adapter: 'claude-agent-acp', state: 'available', options: [
  { id: 'effort', category: 'thought_level', values: ['default','low','medium','high','xhigh','max'] },
  { id: 'fast', category: 'model_config', values: ['on','off'] },
 ] }] }
 assert.deepEqual(launchOptions.launchEfforts('claude', claudeCaps, true), ['', 'low','medium','high','xhigh','max'])
 assert.deepEqual(launchOptions.launchEfforts('claude', caps, true), [''])
 assert.deepEqual(launchOptions.launchEfforts('codex', {...caps,acpStartOptions:false}, true), [''])
 assert.deepEqual(launchOptions.launchEfforts('cline', caps, false), ['', 'low','medium','high'])
 assert.match(launchOptions.effortHelp('codex', caps, true), /chosen model/)
})

test('a chat whose descriptor omits effort still offers the start levels a live session can report', () => {
 // OpenCode's live session can expose a thought-level control, but its measured descriptor lists no
 // options. The start dialog must not read that silence as "no effort": the machine's start-options
 // capability, which is also what the live control needs, decides.
 const caps = { acp: true, acpLiveControls: true, acpStartOptions: true, acpAgents: [{ tool: 'opencode', adapter: 'opencode', state: 'available' }] }
 assert.deepEqual(launchOptions.launchEfforts('opencode', caps, true), ['', 'low','medium','high'])
 assert.match(launchOptions.effortHelp('opencode', caps, true), /chosen model/)
 // Without that capability there is no start effort to carry, so the selector stays closed.
 assert.deepEqual(launchOptions.launchEfforts('opencode', { ...caps, acpStartOptions: false }, true), [''])
 assert.match(launchOptions.effortHelp('opencode', { ...caps, acpStartOptions: false }, true), /Update reet/)
 // A descriptor that names only its default is an explicit answer, not a missing list.
 const defaultOnly = { ...caps, acpAgents: [{ tool: 'opencode', adapter: 'opencode', state: 'available', options: [{ id: 'effort', category: 'thought_level', values: ['default'] }] }] }
 assert.deepEqual(launchOptions.launchEfforts('opencode', defaultOnly, true), [''])
})

test('a Gaffer stage tries start levels when the agent omits its list', () => {
 const caps = { acp: true, acpLiveControls: true, acpStartOptions: true, acpAgents: [
  { tool: 'codex', adapter: 'codex-acp', state: 'available', options: [{ id: 'reasoning_effort', category: 'thought_level', values: ['low','high','ultra'] }] },
  { tool: 'opencode', adapter: 'opencode', state: 'available' },
 ] }
 assert.deepEqual(launchOptions.reportedEfforts('codex', caps), ['', 'low','high','ultra'])
 assert.deepEqual(launchOptions.reportedEfforts('opencode', caps), ['', 'low', 'medium', 'high'])
 assert.deepEqual(launchOptions.reportedEfforts('opencode', { ...caps, acpStartOptions: false }), [''])
 assert.deepEqual(launchOptions.reportedEfforts('claude', caps), [''])
 // A descriptor that names only its default offers no level to choose, rather than an empty or invented one.
 const defaultOnly = { ...caps, acpAgents: [{ tool: 'claude', adapter: 'claude-agent-acp', state: 'available', options: [{ id: 'effort', category: 'thought_level', values: ['default'] }] }] }
 assert.deepEqual(launchOptions.reportedEfforts('claude', defaultOnly), [''])
})

test('a terminal launch of Claude Code offers the three thinking levels a start carries', () => {
 assert.deepEqual(effortChoices('claude'), ['', 'low', 'medium', 'high'])
})

test('levels beyond high are offered only by a machine with effort-levels-v1, and only for an agent that takes them', () => {
 assert.deepEqual(launchOptions.launchEfforts('claude', { effortLevels: true }, false), ['', 'low', 'medium', 'high', 'xhigh', 'max'])
 assert.deepEqual(launchOptions.launchEfforts('claude', {}, false), ['', 'low', 'medium', 'high'])
 assert.deepEqual(launchOptions.launchEfforts('codex', { effortLevels: true }, false), ['', 'low', 'medium', 'high', 'xhigh', 'max'])
 assert.deepEqual(launchOptions.launchEfforts('codex', {}, false), ['', 'low', 'medium', 'high'])
 assert.deepEqual(launchOptions.launchEfforts('cline', { effortLevels: true }, false), ['', 'low', 'medium', 'high', 'xhigh'])
 assert.deepEqual(launchOptions.launchEfforts('copilot', { effortLevels: true }, false), ['', 'low', 'medium', 'high', 'xhigh', 'max'])
 assert.deepEqual(launchOptions.launchEfforts('antigravity', { effortLevels: true }, false), ['', 'low', 'medium', 'high', 'xhigh', 'max'])
 // A saved default has no machine in view, so it offers every level the agent takes.
 assert.deepEqual(effortChoices('claude', true), ['', 'low', 'medium', 'high', 'xhigh', 'max'])
 assert.deepEqual(effortChoices('opencode', true), [''])
})

test('a filter matches every word typed, by name or id, and a short form only when nothing else does', () => {
  const options = [
    { value: '', label: 'Agent default', detail: 'the agent decides' },
    { value: 'deepseek/deepseek-v4-pro', label: 'DeepSeek V4 Pro', detail: 'deepseek/deepseek-v4-pro' },
    { value: 'deepseek/deepseek-v3', label: 'DeepSeek V3', detail: 'deepseek/deepseek-v3' },
    { value: 'dsx/v4', label: 'DSX', detail: 'dsx/v4' },
    { value: 'opus', label: 'opus' },
  ]
  const found = (text, list = options) => filterOptions(list, text).map(o => o.value)
  assert.equal(found('  ').length, options.length)
  assert.deepEqual(found('pro deep'), ['deepseek/deepseek-v4-pro'])
  assert.deepEqual(found('ds v4'), ['dsx/v4'])
  assert.deepEqual(found('ds v4', options.filter(o => o.value !== 'dsx/v4')), ['deepseek/deepseek-v4-pro'])
  // The empty choice's detail names the agent, not a model.
  assert.deepEqual(found('decides'), [])
  assert.deepEqual(found('nothing'), [])
})

test('the option named exactly by what was typed comes first, with its group', () => {
  const options = [
    { value: 'gpt-5-codex', label: 'gpt-5-codex', group: 'Favourites' }, { value: 'gpt-5-mini', label: 'gpt-5-mini', group: 'On studio' },
    { value: 'gpt-5', label: 'GPT-5', detail: 'gpt-5', group: 'On studio' }, { value: 'x', label: 'Fast', detail: 'x', group: 'On studio' },
  ]
  assert.deepEqual(filterOptions(options, ' GPT-5 ').map(o => o.value), ['gpt-5', 'gpt-5-mini', 'gpt-5-codex'])
  assert.deepEqual(filterOptions(options, 'gpt').map(o => o.value), ['gpt-5-codex', 'gpt-5-mini', 'gpt-5'])
  // By its value too, where the label does not say it.
  assert.deepEqual(filterOptions([{ value: 'xhigh', label: 'Extra high' }], 'xhigh').map(o => o.value), ['xhigh'])
})

test('a Cline model its billing source does not offer is named, with the same model on that source', () => {
  const list = { more: false, models: [
    { id: 'deepseek/flash', provider: 'deepseek', sources: ['cline'] }, { id: 'cline-pass/flash', provider: 'cline-pass', sources: ['cline-pass'] },
    { id: 'kimi/k', provider: 'kimi', sources: ['cline'] }, { id: 'older', provider: '' },
  ] }
  assert.deepEqual(clineMismatch(list, 'cline-pass', 'deepseek/flash'), { same: 'cline-pass/flash' })
  assert.deepEqual(clineMismatch(list, 'cline-pass', 'kimi/k'), { same: '' })
  assert.deepEqual(clineMismatch(list, 'cline-pass', 'typed/name'), { same: '' })
  for (const [read, source, model] of [[list, 'cline', 'deepseek/flash'], [list, '', 'deepseek/flash'], [list, 'cline-pass', ''], [list, 'cline-pass', 'older'], [null, 'cline-pass', 'deepseek/flash'],
    // A source no listed model names, and a name a cut-short list does not have, prove nothing.
    [list, 'other', 'deepseek/flash'], [{ ...list, more: true }, 'cline-pass', 'typed/name']]) assert.equal(clineMismatch(read, source, model), null)
})

test('a chosen model goes by its name, with its id beside it only when that says more', () => {
  const list = { models: [{ id: 'cline-pass/k', provider: 'cline-pass', name: 'Kimi' }, { id: 'opus', provider: '', name: 'Opus' }, { id: 'bare', provider: '' }] }
  assert.deepEqual(modelNamed(list, 'cline-pass/k'), { name: 'Kimi', id: 'cline-pass/k' })
  assert.deepEqual(modelNamed(list, 'opus'), { name: 'Opus', id: '' })
  assert.deepEqual(modelNamed(list, 'bare'), { name: 'bare', id: '' })
  assert.deepEqual(modelNamed(null, 'typed'), { name: 'typed', id: '' })
  assert.deepEqual(modelNamed(list, ''), { name: '', id: '' })
})

test('a saved default can name the levels the agent takes in a terminal, or in its chat where only that takes one', () => {
  const list = { models: [{ id: 'a/deep', provider: 'a', efforts: ['low', 'high', 'max'] }, { id: 'a/plain', provider: 'a', efforts: [] }] }
  assert.deepEqual(defaultEfforts('claude', null, ''), ['', 'low', 'medium', 'high', 'xhigh', 'max'])
  assert.deepEqual(defaultEfforts('opencode', null, ''), ['', 'low', 'medium', 'high'])
  assert.deepEqual(defaultEfforts('opencode', list, 'a/deep'), ['', 'low', 'high', 'max'])
  assert.deepEqual(defaultEfforts('opencode', list, 'a/plain'), [''])
  assert.deepEqual(defaultEfforts('', null, ''), [''])
})

test('an effort reads as words', () => {
  assert.deepEqual(['', 'low', 'xhigh', 'max'].map(effortLabel), ['', 'Low', 'Extra high', 'Max'])
  assert.deepEqual(['', 'low', 'xhigh', 'max'].map(effortWord), ['', 'low', 'extra high', 'max'])
})

test('a list names its models, keeps to the source in force and gives each model its own efforts', () => {
  const listed = { tool: 'cline', state: 'listed', more: false, source: '', version: '', fetchedAt: 1, checkedAt: 1, reason: '', sentence: '', models: [
    { id: 'deepseek/flash', provider: 'deepseek', name: 'Flash', efforts: ['high'], sources: ['cline'] },
    { id: 'cline-pass/flash', provider: 'cline-pass', name: 'Flash', efforts: [], sources: ['cline-pass'] },
    { id: 'older', provider: '' },
  ] }
  const options = modelOptions({ tool: 'cline', current: 'deepseek/flash', machine: listed, favourites: [], recent: [], suggestions: [], everywhere: true, source: 'cline-pass', sourceName: 'ClinePass' })
  assert.deepEqual(options.slice(1).map(o => [o.value, o.label, o.detail, o.group]), [
    ['cline-pass/flash', 'Flash', 'cline-pass/flash', 'On your machines · cline-pass'],
    ['older', 'older', undefined, 'On your machines'],
    ['deepseek/flash', 'Flash', 'deepseek/flash · not offered by ClinePass', 'Current'],
  ])
  const levels = ['', 'low', 'high']
  assert.deepEqual(modelEfforts(levels, listed, 'deepseek/flash'), ['', 'high'])
  assert.deepEqual(modelEfforts(levels, listed, 'cline-pass/flash'), [''])
  assert.deepEqual(modelEfforts(levels, listed, 'older'), levels)
  assert.deepEqual(modelEfforts(levels, null, 'any'), levels)
  // A chat offers what the model lists, though the chat describes one shorter list for every model.
  const deep = { ...listed, models: [{ id: 'deep', provider: '', efforts: ['low', 'max'] }, { id: 'plain', provider: '', efforts: [] }] }
  assert.deepEqual(modelEfforts(['', 'low', 'medium', 'high'], deep, 'deep', true), ['', 'low', 'max'])
  assert.deepEqual(modelEfforts(['low', 'medium', 'high'], deep, 'deep', true), ['low', 'max'])
  assert.deepEqual(modelEfforts(['', 'low', 'medium', 'high'], deep, 'deep'), ['', 'low'])
  assert.deepEqual(modelEfforts(['', 'low'], deep, 'plain', true), [''])
  assert.deepEqual(modelEfforts(['', 'low'], deep, 'unlisted', true), ['', 'low'])
  // A chat with no effort setting, or on a machine that cannot start on one, still has none.
  assert.deepEqual(modelEfforts([''], deep, 'deep', true), [''])
})

test('providers, deduplication and recent models', () => {
  assert.equal(providerOf('anthropic/claude-sonnet-4-5'), 'anthropic')
  assert.equal(providerOf('local-model'), '')
  assert.equal(providerOf('/leading'), '')
  assert.equal(providerOf(''), '')

  const entries = [
    { id: 'anthropic/one', provider: 'anthropic' },
    { id: 'openai/two', provider: 'openai' },
    { id: 'anthropic/one', provider: 'changed' },
    { id: 'three', provider: '' },
  ]
  assert.deepEqual(dedupeModels(entries), [
    { id: 'anthropic/one', provider: 'anthropic' },
    { id: 'openai/two', provider: 'openai' },
    { id: 'three', provider: '' },
  ])
  assert.deepEqual(entries.map(e => e.id), ['anthropic/one', 'openai/two', 'anthropic/one', 'three'])

  const sessions = [
    { tool: 'opencode', model: 'old', createdAt: 1 },
    { tool: 'opencode', model: 'newest', createdAt: 30 },
    { tool: '', model: 'shell', createdAt: 40 },
    { tool: 'opencode', model: '', createdAt: 50 },
    { tool: 'claude', model: 'claude-model', createdAt: 60 },
    { tool: 'opencode', model: 'newest', createdAt: 20 },
    { tool: 'opencode', model: ' middle ', createdAt: 10 },
  ]
  assert.deepEqual(recentModels(sessions, 'opencode'), ['newest', 'middle', 'old'])
  assert.deepEqual(recentModels(sessions, 'opencode', 2), ['newest', 'middle'])
  assert.deepEqual(recentModels(sessions, 'opencode', 0), [])
  assert.deepEqual(recentModels([], 'opencode'), [])
})

const machine = {
  tool: 'opencode', state: 'listed',
  models: [
    { id: 'anthropic/claude-sonnet-4-5', provider: 'anthropic' },
    { id: 'openai/gpt-5', provider: 'openai' },
    { id: 'anthropic/claude-opus-4', provider: 'anthropic' },
    { id: 'local-model', provider: '' },
    { id: 'openai/gpt-5', provider: 'openai' },
  ],
  more: false, source: 'opencode models', version: '1.2.3',
  fetchedAt: 1_000, checkedAt: 1_000, reason: '', sentence: 'Models read from studio.',
}
const favourites = [
  { tool: 'claude', model: 'favourite-other', agentDefault: true },
  { tool: 'opencode', model: 'anthropic/claude-opus-4', agentDefault: false },
  { tool: 'opencode', model: 'anthropic/not-listed', agentDefault: true },
  { tool: 'opencode', model: 'anthropic/claude-opus-4', agentDefault: false },
]

test('model options keep the documented group order and deduplicate across groups', () => {
  const options = modelOptions({
    tool: 'opencode', current: 'current-model', machine, favourites,
    recent: ['openai/gpt-5', 'anthropic/claude-opus-4', 'recent-a', 'recent-a', ''],
    suggestions: ['suggest-a', 'anthropic/claude-sonnet-4-5', 'suggest-a', ''],
    host: 'studio', agentName: 'OpenCode',
  })
  assert.deepEqual(options[0], { value: '', label: 'Agent default', detail: 'studio’s OpenCode decides', group: 'Agent default' })
  assert.deepEqual([...new Set(options.map(o => o.group))], [
    'Agent default', 'Favourites', 'Recent', 'On studio · anthropic', 'On studio', 'Current',
  ])
  const values = options.map(o => o.value)
  assert.equal(new Set(values).size, values.length)
  assert.ok(!options.some(o => o.value === 'favourite-other'))

  const favs = options.filter(o => o.group === 'Favourites')
  assert.deepEqual(favs.map(o => o.value), ['anthropic/claude-opus-4', 'anthropic/not-listed'])
  assert.deepEqual(favs.map(o => o.starred), [true, true])
  assert.deepEqual(favs.map(o => !!o.isDefault), [false, true])
  assert.equal(favs[0].detail, undefined)
  assert.equal(favs[1].detail, 'not in studio’s list')

  assert.deepEqual(options.filter(o => o.group === 'Recent').map(o => o.value), ['openai/gpt-5', 'recent-a'])
  assert.deepEqual(options.filter(o => o.group.startsWith('On ')).map(o => ({ value: o.value, group: o.group })), [
    { value: 'anthropic/claude-sonnet-4-5', group: 'On studio · anthropic' },
    { value: 'local-model', group: 'On studio' },
  ])
  // The machine has given its whole list, so reet's own guesses add nothing; a list cut short, failed or empty keeps them.
  for (const partial of [{ ...machine, more: true }, { ...machine, state: 'failed' }]) {
    const kept = modelOptions({ tool: 'opencode', machine: partial, favourites: [], recent: [], suggestions: ['suggest-a', 'anthropic/claude-sonnet-4-5'], host: 'studio' })
    assert.deepEqual(kept.filter(o => o.group === 'reet’s suggestions').map(o => ({ value: o.value, detail: o.detail })), [{ value: 'suggest-a', detail: 'not in studio’s list' }])
  }
  assert.deepEqual(modelOptions({ tool: 'opencode', machine: { ...machine, models: [] }, favourites: [], recent: [], suggestions: ['suggest-a'] }).map(o => o.value), ['', 'suggest-a'])
  assert.deepEqual(options.filter(o => o.group === 'Current').map(o => o.value), ['current-model'])
})

test('model options for every machine at once name the account’s machines, not one', () => {
  const merged = { ...machine, models: [{ id: 'acme/model-a', provider: 'acme' }, { id: 'local-model', provider: '' }] }
  const options = modelOptions({
    tool: 'opencode', machine: merged, favourites: [{ tool: 'opencode', model: 'fav-missing', agentDefault: false }],
    recent: [], suggestions: ['suggest-a'], everywhere: true,
  })
  assert.equal(options[0].detail, 'the agent decides')
  assert.deepEqual([...new Set(options.map(o => o.group))], ['Agent default', 'Favourites', 'On your machines · acme', 'On your machines'])
  assert.equal(options.find(o => o.value === 'fav-missing').detail, 'not on your machines')
})

test('a whole agent catalogue reaches the picker instead of the first sixteen', () => {
  const suggestions = Array.from({ length: 307 }, (_, index) => `cline-pass/model-${String(index).padStart(3, '0')}`)
  const options = modelOptions({ tool: 'cline', current: suggestions[0], suggestions, favourites: [], recent: [] })
  const offered = options.filter(o => o.group === 'reet’s suggestions')
  assert.equal(offered.length, suggestions.length)
  assert.equal(offered[offered.length - 1].value, 'cline-pass/model-306')
})

test('model options without a machine list stay honest and selectedModel wins over current', () => {
  const options = modelOptions({
    tool: 'claude', current: 'old', selectedModel: 'new',
    favourites: [{ tool: 'claude', model: 'fav', agentDefault: false }],
    recent: [], suggestions: ['hint'], host: '', agentName: '',
  })
  assert.equal(options[0].detail, 'the agent decides')
  assert.ok(!options.some(o => o.group.startsWith('On ')))
  assert.equal(options.find(o => o.value === 'fav').detail, undefined)
  assert.equal(options.find(o => o.value === 'hint').detail, undefined)
  assert.deepEqual(options.filter(o => o.group === 'Current').map(o => o.value), ['new'])
})

test('launch defaults follow the precedence chain and never take a mismatched default', () => {
  assert.deepEqual(resolveLaunchDefaults({ availableAgents: [] }), { agent: '', model: '', effort: '' })
  assert.deepEqual(resolveLaunchDefaults({ availableAgents: ['opencode', 'claude'] }), { agent: 'opencode', model: '', effort: '' })

  assert.deepEqual(resolveLaunchDefaults({
    explicitAgent: 'cline',
    project: { defaultTool: 'cline', defaultModel: 'project-model', defaultEffort: 'high' },
    account: { defaultTool: 'cline', defaultModel: 'account-model', defaultEffort: 'low' },
    availableAgents: ['claude', 'cline'],
  }), { agent: 'cline', model: 'project-model', effort: 'high' })

  assert.deepEqual(resolveLaunchDefaults({
    explicitAgent: 'cline',
    project: { defaultTool: 'claude', defaultModel: 'project-model', defaultEffort: 'high' },
    account: { defaultTool: 'cline', defaultModel: 'account-model', defaultEffort: 'low' },
    availableAgents: ['claude', 'cline'],
  }), { agent: 'cline', model: 'account-model', effort: 'low' })

  assert.deepEqual(resolveLaunchDefaults({
    explicitAgent: 'opencode',
    project: { defaultTool: 'claude', defaultModel: 'project-model', defaultEffort: 'high' },
    account: { defaultTool: 'claude', defaultModel: 'account-model', defaultEffort: 'high' },
    favouriteDefault: { tool: 'claude', model: 'favourite-model' },
    availableAgents: ['claude', 'opencode'],
  }), { agent: 'opencode', model: '', effort: '' })

  assert.deepEqual(resolveLaunchDefaults({
    project: { defaultTool: 'claude', defaultModel: 'project-model' },
    account: { defaultTool: 'claude', defaultModel: 'account-model', defaultEffort: 'high' },
    availableAgents: ['claude'],
  }), { agent: 'claude', model: 'project-model', effort: 'high' })

  assert.deepEqual(resolveLaunchDefaults({
    project: { defaultTool: 'opencode', defaultModel: '' },
    account: { defaultTool: 'opencode', defaultModel: 'account-model' },
    availableAgents: ['opencode'],
  }), { agent: 'opencode', model: 'account-model', effort: '' })

  assert.deepEqual(resolveLaunchDefaults({
    account: { defaultTool: 'cline', defaultModel: 'account-model', defaultEffort: 'low' },
    availableAgents: ['cline'],
  }), { agent: 'cline', model: 'account-model', effort: 'low' })

  // The agent's own default outranks the older account default, and gives way to the project's for that agent.
  assert.deepEqual(resolveLaunchDefaults({
    account: { defaultTool: 'claude', defaultModel: 'account-model' },
    favouriteDefault: { tool: 'claude', model: 'favourite-model' },
    availableAgents: ['claude'],
  }), { agent: 'claude', model: 'favourite-model', effort: '' })

  assert.deepEqual(resolveLaunchDefaults({
    project: { defaultTool: 'cline', defaultModel: 'project-model', defaultEffort: 'high' },
    account: { defaultTool: 'cline', defaultModel: 'account-model', defaultEffort: 'low' },
    favouriteDefault: { tool: 'cline', model: 'favourite-model' },
    availableAgents: ['cline'],
  }), { agent: 'cline', model: 'project-model', effort: 'high' })

  assert.deepEqual(resolveLaunchDefaults({
    favouriteDefault: { tool: 'claude', model: 'favourite-model' },
    availableAgents: ['claude'],
  }), { agent: 'claude', model: 'favourite-model', effort: '' })

  assert.deepEqual(resolveLaunchDefaults({
    favouriteDefault: 'string-model',
    availableAgents: ['opencode'],
  }), { agent: 'opencode', model: 'string-model', effort: '' })

  // The agent's own effort follows the same order, apart from the model: the project's effort wins, a project with a
  // model and no effort leaves the agent's, and an agent with an effort and no default model still fills the effort.
  assert.deepEqual(resolveLaunchDefaults({
    project: { defaultTool: 'claude', defaultEffort: 'low' },
    account: { defaultTool: 'claude', defaultEffort: 'medium' },
    favouriteDefault: { tool: 'claude', model: 'favourite-model', effort: 'max' },
    availableAgents: ['claude'],
  }), { agent: 'claude', model: 'favourite-model', effort: 'low' })
  assert.deepEqual(resolveLaunchDefaults({
    project: { defaultTool: 'claude', defaultModel: 'project-model' },
    account: { defaultTool: 'claude', defaultEffort: 'medium' },
    favouriteDefault: agentDefaults([], { claude: 'max' })[0],
    availableAgents: ['claude'],
  }), { agent: 'claude', model: 'project-model', effort: 'max' })
  assert.deepEqual(agentDefaults([{ tool: 'claude', model: 'opus', agentDefault: true }, { tool: 'claude', model: 'sonnet', agentDefault: false }], { claude: 'high', codex: 'low' }),
    [{ tool: 'claude', model: 'opus', agentDefault: true, effort: 'high' }, { tool: 'codex', model: '', agentDefault: true, effort: 'low' }])
  assert.deepEqual(resolveLaunchDefaults({
    explicitAgent: 'cline',
    account: { defaultTool: 'claude', defaultEffort: 'high' },
    favouriteDefault: { tool: 'claude', model: 'favourite-model', effort: 'max' },
    availableAgents: ['claude', 'cline'],
  }), { agent: 'cline', model: '', effort: '' })
  assert.deepEqual(resolveLaunchDefaults({
    account: { defaultTool: 'claude', defaultEffort: 'high' },
    favouriteDefault: { tool: 'claude', model: 'favourite-model', effort: '' },
    availableAgents: ['claude'],
  }), { agent: 'claude', model: 'favourite-model', effort: 'high' })
  // An agent whose chat takes an effort keeps it; the launch drops it where it starts as a terminal.
  assert.deepEqual(resolveLaunchDefaults({
    favouriteDefault: { tool: 'opencode', model: 'favourite-model', effort: 'high' },
    availableAgents: ['opencode'],
  }), { agent: 'opencode', model: 'favourite-model', effort: 'high' })
  // An agent that takes no effort anywhere never carries one.
  assert.equal(resolveLaunchDefaults({ explicitAgent: 'cursor', favouriteDefault: { tool: 'cursor', model: '', effort: 'high' } }).effort, '')

  assert.deepEqual(resolveLaunchDefaults({
    project: { defaultTool: 'claude', defaultModel: 'project-model', defaultEffort: 'high' },
    availableAgents: ['claude'],
  }), { agent: 'claude', model: 'project-model', effort: 'high' })
})

const now = Date.now()
const statusMachine = (state, over = {}) => ({
  tool: 'opencode', state, models: [], more: false, source: '', version: '',
  fetchedAt: null, checkedAt: null, reason: '', sentence: '', ...over,
})

test('model status says what happened, how old it is and whether Refresh is honest', () => {
  assert.deepEqual(modelStatus(statusMachine('listed', {
    fetchedAt: now - 3 * 3_600_000, checkedAt: now, sentence: 'Models read from studio.',
  }), 'studio'), { label: 'Read', sentence: 'Models read from studio.', canRefresh: true, age: '3 h ago' })

  assert.deepEqual(modelStatus(statusMachine('failed', {
    fetchedAt: now - 2 * 86_400_000, checkedAt: now - 2 * 60_000, sentence: 'Reading again failed (timed out).',
  }), 'studio'), { label: 'Couldn’t read', sentence: 'Reading again failed (timed out).', canRefresh: true, age: '2 min ago' })

  assert.deepEqual(modelStatus(statusMachine('failed', {
    fetchedAt: now - 2 * 86_400_000, checkedAt: now - 2 * 60_000,
  }), 'studio'), { label: 'Couldn’t read', sentence: 'That machine couldn’t read its models.', canRefresh: true, age: '2 min ago' })

  for (const [state, label, sentence] of [
    ['unsupported', 'Not supported', 'reet can’t read this agent’s models; showing suggestions.'],
    ['off', 'Off', 'Models are switched off on that machine.'],
    ['update', 'Update reet', 'Update reet on that machine to read its models.'],
    ['offline', 'Offline', 'studio is offline.'],
  ]) {
    assert.deepEqual(modelStatus(statusMachine(state, { fetchedAt: now - 5 * 60_000 }), 'studio'), {
      label, sentence, canRefresh: false, age: '5 min ago',
    })
  }

  assert.deepEqual(modelStatus(null, 'studio'), {
    label: 'Offline', sentence: 'studio is offline.', canRefresh: false, age: '',
  })
  assert.deepEqual(modelStatus(undefined, ''), {
    label: 'Offline', sentence: 'That machine is offline.', canRefresh: false, age: '',
  })
})

test('formatAge uses seconds, minutes, hours and days and leaves gaps blank', () => {
  assert.equal(formatAge(now, null), '')
  assert.equal(formatAge(now, 0), '')
  assert.equal(formatAge(now, now + 1), '')
  assert.equal(formatAge(now, now), '0 s ago')
  assert.equal(formatAge(now, now - 59_000), '59 s ago')
  assert.equal(formatAge(now, now - 60_000), '1 min ago')
  assert.equal(formatAge(now, now - 3_599_000), '59 min ago')
  assert.equal(formatAge(now, now - 3_600_000), '1 h ago')
  assert.equal(formatAge(now, now - 23 * 3_600_000), '23 h ago')
  assert.equal(formatAge(now, now - 86_400_000), '1 d ago')
  assert.equal(formatAge(now, now - 2 * 86_400_000), '2 d ago')
})

test('effort choices, favourite moves, keys and star labels', () => {
  assert.deepEqual(effortChoices('cline'), ['', 'low', 'medium', 'high'])
  assert.deepEqual(effortChoices('claude'), ['', 'low', 'medium', 'high'])
  assert.deepEqual(effortChoices('unknown'), [''])

  const items = ['a', 'b', 'c']
  assert.deepEqual(moveFavourite(items, 0, 1), ['b', 'a', 'c'])
  assert.deepEqual(moveFavourite(items, 2, -1), ['a', 'c', 'b'])
  assert.deepEqual(moveFavourite(items, 0, -1), ['a', 'b', 'c'])
  assert.deepEqual(moveFavourite(items, 2, 1), ['a', 'b', 'c'])
  assert.deepEqual(moveFavourite(items, 1, 5), ['a', 'b', 'c'])
  assert.deepEqual(moveFavourite(items, -1, 1), ['a', 'b', 'c'])
  assert.notEqual(moveFavourite(items, 1, 0), items)
  assert.deepEqual(items, ['a', 'b', 'c'])

  assert.equal(favouriteKey('claude', 'anthropic/sonnet'), 'claude\u0000anthropic/sonnet')
  assert.equal(starLabel('opencode', 'anthropic/sonnet', false), 'Star anthropic/sonnet for OpenCode')
  assert.equal(starLabel('claude', 'sonnet', true), 'Unstar sonnet for Claude Code')
  assert.equal(starLabel('custom-tool', 'model', false), 'Star model for custom-tool')
  assert.equal(defaultLabel('opencode', 'anthropic/sonnet', false), 'Make default: anthropic/sonnet for OpenCode')
  assert.equal(defaultLabel('claude', 'sonnet', true), 'Clear sonnet as the default for Claude Code')
})

const calls = []
let responder = () => new Response(JSON.stringify({ ok: true }), { status: 200, headers: { 'Content-Type': 'application/json' } })
const mockFetch = async (url, init = {}) => {
  calls.push({
    url: String(url), method: init.method ?? 'GET', body: init.body,
    contentType: new Headers(init.headers).get('Content-Type') ?? undefined,
    credentials: init.credentials, cache: init.cache, signal: init.signal,
  })
  return responder(url, init)
}
const reset = () => {
  calls.length = 0
  responder = () => new Response(JSON.stringify({ ok: true }), { status: 200, headers: { 'Content-Type': 'application/json' } })
}
const last = () => calls[calls.length - 1]

test('machine model clients use the documented routes, methods and bodies', async () => {
  const originalFetch = globalThis.fetch
  globalThis.fetch = mockFetch
  try {
    const signal = new AbortController().signal
    reset()
    responder = () => new Response(JSON.stringify({ tool: 'opencode', state: 'listed' }), { status: 200 })
    assert.deepEqual(await terminal.machineModels('a/b', 'open/code', signal), { tool: 'opencode', state: 'listed' })
    assert.deepEqual(last(), {
      url: '/api/v2/machines/a%2Fb/models?tool=open%2Fcode', method: 'GET', body: undefined,
      contentType: undefined, credentials: 'same-origin', cache: 'no-store', signal,
    })

    reset()
    responder = () => new Response(JSON.stringify({ tool: 'opencode', state: 'listed' }), { status: 200 })
    assert.deepEqual(await terminal.refreshMachineModels('a/b', 'open/code'), { tool: 'opencode', state: 'listed' })
    assert.equal(last().url, '/api/v2/machines/a%2Fb/models/refresh')
    assert.equal(last().method, 'POST')
    assert.equal(last().body, '{"tool":"open/code"}')
    assert.equal(last().contentType, 'application/json')
    assert.equal(last().credentials, 'same-origin')
    assert.equal(last().cache, 'no-store')

    reset()
    responder = () => new Response(JSON.stringify({
      machines: [{ agentId: 'a', host: 'studio', tool: 'opencode', state: 'listed' }],
    }), { status: 200 })
    assert.deepEqual(await terminal.allModels('open/code'), {
      machines: [{ agentId: 'a', host: 'studio', tool: 'opencode', state: 'listed' }],
    })
    assert.equal(last().url, '/api/v2/models?tool=open%2Fcode')
    assert.equal(last().method, 'GET')
    assert.equal(last().credentials, 'same-origin')
    assert.equal(last().cache, 'no-store')

    reset()
    responder = () => new Response(JSON.stringify({
      error: 'Too many model reads. Try again in a minute.',
      code: 'models_rate_limited',
      detail: 'Wait a moment.',
      field: 'tool',
    }), { status: 429 })
    const error = await terminal.refreshMachineModels('a', 'opencode').then(() => null, e => e)
    assert.ok(error instanceof terminal.TerminalError)
    assert.equal(error.status, 429)
    assert.equal(error.code, 'models_rate_limited')
    assert.equal(error.message, 'Too many model reads. Try again in a minute.')
    assert.equal(error.detail, 'Wait a moment.')
    assert.equal(error.field, 'tool')
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('model favourite clients use the documented routes, methods and bodies', async () => {
  const originalFetch = globalThis.fetch
  globalThis.fetch = mockFetch
  try {
    reset()
    responder = () => new Response(JSON.stringify({ version: 2, favourites: [] }), { status: 200 })
    assert.deepEqual(await api.listModelFavourites(), { version: 2, favourites: [] })
    assert.equal(last().url, '/api/v2/profile/model-favourites')
    assert.equal(last().method, 'GET')
    assert.equal(last().body, undefined)

    reset()
    responder = () => new Response(JSON.stringify({ version: 3, favourites: [] }), { status: 201 })
    assert.deepEqual(await api.addModelFavourite('claude', 'anthropic/sonnet'), { version: 3, favourites: [] })
    assert.equal(last().url, '/api/v2/profile/model-favourites')
    assert.equal(last().method, 'POST')
    assert.equal(last().body, '{"tool":"claude","model":"anthropic/sonnet"}')
    assert.equal(last().contentType, 'application/json')

    reset()
    responder = () => new Response(null, { status: 204 })
    assert.equal(await api.removeModelFavourite('claude', 'anthropic/sonnet'), undefined)
    assert.equal(last().url, '/api/v2/profile/model-favourites?tool=claude&model=anthropic%2Fsonnet')
    assert.equal(last().method, 'DELETE')
    assert.equal(last().body, undefined)

    reset()
    responder = () => new Response(JSON.stringify({ version: 4, favourites: [] }), { status: 200 })
    const items = [{ tool: 'claude', model: 'sonnet' }, { tool: 'opencode', model: 'anthropic/opus' }]
    assert.deepEqual(await api.reorderModelFavourites(3, items), { version: 4, favourites: [] })
    assert.equal(last().url, '/api/v2/profile/model-favourites/order')
    assert.equal(last().method, 'PUT')
    assert.equal(last().body, JSON.stringify({ version: 3, items }))
    assert.equal(last().contentType, 'application/json')

    reset()
    responder = () => new Response(JSON.stringify({ version: 5, favourites: [] }), { status: 200 })
    assert.deepEqual(await api.setModelFavouriteDefault('claude', 'sonnet'), { version: 5, favourites: [] })
    assert.equal(last().url, '/api/v2/profile/model-favourites/default')
    assert.equal(last().method, 'PUT')
    assert.equal(last().body, '{"tool":"claude","model":"sonnet"}')

    reset()
    responder = () => new Response(JSON.stringify({ error: 'That model is not a favourite.' }), { status: 422 })
    const error = await api.addModelFavourite('claude', 'anthropic/sonnet').then(() => null, e => e)
    assert.ok(error instanceof api.ApiError)
    assert.equal(error.status, 422)
    assert.equal(error.message, 'That model is not a favourite.')
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('the default model follows the saved Cline source', () => {
  const favourite = { tool: 'cline', model: 'm/fav' }
  const resolve = (account, chosenSource) => resolveLaunchDefaults({ explicitAgent: 'cline', account, favouriteDefault: favourite, chosenSource, availableAgents: ['cline'] }).model
  const saved = { defaultTool: 'cline', defaultClineSource: 'cline-pass' }
  assert.equal(resolve(saved, 'cline'), '')
  assert.equal(resolve(saved, 'cline-pass'), 'm/fav')
  assert.equal(resolve(saved, undefined), 'm/fav')
  assert.equal(resolve({ defaultTool: 'cline' }, 'cline'), 'm/fav')
  const withModel = { defaultTool: 'cline', defaultModel: 'm/acct', defaultClineSource: 'cline-pass' }
  assert.equal(resolveLaunchDefaults({ explicitAgent: 'cline', account: withModel, chosenSource: 'cline', availableAgents: ['cline'] }).model, '')
  assert.equal(resolveLaunchDefaults({ explicitAgent: 'cline', account: withModel, chosenSource: 'cline-pass', availableAgents: ['cline'] }).model, 'm/acct')
  // Another agent's model is never touched by a Cline source.
  assert.equal(resolveLaunchDefaults({ explicitAgent: 'codex', account: { defaultTool: 'codex', defaultModel: 'm/codex', defaultClineSource: 'cline-pass' }, chosenSource: 'cline', availableAgents: ['codex'] }).model, 'm/codex')
})

// The captured Claude Code help (internal/terminalhost/testdata/help/claude.txt) names fable, opus and sonnet as the aliases for
// the latest models. The suggestions follow what the repository measured.
test('Claude Code suggests every model alias its own help names', () => {
  const help = readFileSync(new URL('../../../internal/terminalhost/testdata/help/claude.txt', import.meta.url), 'utf8')
  const named = [...help.match(/--model <model>[^]*?full name\./)[0].matchAll(/'([a-z]+)'/g)].map(m => m[1])
  assert.deepEqual(named, ['fable', 'opus', 'sonnet'])
  const suggested = CATALOGUE.find(agent => agent.id === 'claude').models
  for (const alias of named) assert.ok(suggested.includes(alias), `${alias} is not suggested`)
})

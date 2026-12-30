import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
}).outputText
const asURL = text => `data:text/javascript;base64,${Buffer.from(text).toString('base64')}`
const catalogue = asURL(compile('./catalogue.ts'))
const agentLaunch = asURL(compile('./agentLaunch.ts')
  .replace("from './catalogue'", `from '${catalogue}'`)
  .replace("from './clineSource'", `from '${asURL(compile('./clineSource.ts'))}'`))
const terminalApi = asURL(compile('./terminal/api.ts'))
const projectsModule = asURL(compile('./projects.ts').replace("from './agentLaunch'", `from '${agentLaunch}'`))
const models = asURL(compile('./models.ts').replace("from './catalogue'", `from '${catalogue}'`))
const launchOptions = asURL(compile('./terminal/launchOptions.ts')
  .replace("from '../catalogue'", `from '${catalogue}'`)
  .replace("from '../models'", `from '${models}'`)
  .replaceAll("from './api'", `from '${terminalApi}'`))
const source = compile('./launchBar.ts')
  .replace("from './catalogue'", `from '${catalogue}'`)
  .replace("from './agentLaunch'", `from '${agentLaunch}'`)
  .replaceAll("from './terminal/api'", `from '${terminalApi}'`)
  .replace("from './terminal/launchOptions'", `from '${launchOptions}'`)
  .replace("from './models'", `from '${models}'`)
  .replace("from './projects'", `from '${projectsModule}'`)
  .replace("from './vmHost'", `from '${asURL(compile('./vmHost.ts'))}'`)
const { microVMProjects, inMicroVM, vmFrom, vmFor, withoutStarted } = await import(asURL(source))
const { keepsToWorktree, initialChoice, afterLaunch, baseBranchFor, baseFor, sentence, startable, toCreate, defaultTitle, sendKey, projectSlug, startsFromLatest, lastChoice, withProject, withAgent, withHome, summary, toSelectionRun, startedLine, withSelection, runRefusalText, yoloGates, yoloCanStart, chatEffort, effortsFor } = await import(asURL(source))
const { refusalText } = await import(agentLaunch)
const { launchSource, terminalSource, launchEfforts } = await import(launchOptions)
const { CATALOGUE } = await import(catalogue)
// Every enabled agent now takes YOLO, so the case of an agent with no YOLO option switches it off for one call.
const without = (id, key, fn) => { const entry = CATALOGUE.find(agent => agent.id === id), was = entry[key]; entry[key] = false; try { return fn() } finally { entry[key] = was } }

const caps = (extra = {}) => ({ protocolVersion: 1, os: 'linux', osUser: 'u', terminalEnabled: true, terminalControl: true, healthEnabled: true, readiness: 'ready',
  launch: true, worktree: true, agentsV2: true, branches: true, tools: ['claude', 'codex', 'cline'], ...extra })
const machine = (agentId, host, extra = {}, ready = true) => ({ agentId, host, ready, capabilities: caps(extra) })
const machines = [machine('m-studio', 'studio'), machine('m-server', 'server'), machine('m-desk', 'desk')]
const project = (id, name, host, extra = {}) => ({ id, name, host, machine: { 'm-studio': 'studio', 'm-server': 'server', 'm-desk': 'desk' }[host] ?? '', dir: `/home/u/${name}`,
  isRepo: true, baseBranch: '', worktreeDefault: 'inherit', defaultTool: '', defaultModel: '', hasStarterPrompt: false, note: '', position: 0, createdAt: 1, updatedAt: 1, version: 1, ...extra })
const reet = project('p-reet', 'reet', 'm-studio')
const site = project('p-site', 'site', 'm-server')
const notes = project('p-notes', 'notes', 'm-desk', { isRepo: false })
const projects = [reet, site, notes]
const profile = { defaultBaseBranch: '', worktreesByDefault: true }
const choice = (extra = {}) => ({ agent: 'claude', model: 'sonnet', projectIds: ['p-reet'], branch: 'main', worktree: true, effort: '', prompt: '', approvals: 'ask', ...extra })
const words = parts => parts.map(p => p.text).join(' ')
const slots = parts => parts.filter(p => p.slot).map(p => p.slot)

test('base precedence project, profile, default, current', () => {
  const branches = { current: 'feature', default: 'main', branches: ['main', 'feature'], more: false }
  assert.equal(baseBranchFor({ ...reet, baseBranch: 'release' }, { ...profile, defaultBaseBranch: 'develop' }, branches), 'release')
  assert.equal(baseBranchFor(reet, { ...profile, defaultBaseBranch: 'develop' }, branches), 'develop')
  assert.equal(baseBranchFor(reet, profile, branches), 'main')
  assert.equal(baseBranchFor(reet, profile, { ...branches, default: '' }), 'feature')
  assert.equal(baseBranchFor(reet, profile, null), '')
  assert.equal(baseBranchFor(reet, {}, { ...branches, default: '' }), 'feature')
})

test('the sentence reads as the mock-up draws it', () => {
  const parts = sentence(choice(), projects, machines)
  assert.equal(words(parts), 'Run Claude Code with sonnet on reet at studio from main in a fresh worktree · thinking default')
  assert.deepEqual(slots(parts), ['agent', 'model', 'project', 'machine', 'branch', 'worktree', 'effort'])
  assert.equal(words(sentence(choice({ model: '' }), projects, machines)), 'Run Claude Code with default on reet at studio from main in a fresh worktree · thinking default')
  assert.equal(words(sentence(choice({ branch: '' }), projects, machines)), 'Run Claude Code with sonnet on reet at studio from the current branch in a fresh worktree · thinking default')
})

test('checkout hides branch choice and reads Works in the checkout on main', () => {
  const parts = sentence(choice({ worktree: false }), projects, machines, 'main')
  assert.equal(words(parts), 'Run Claude Code with sonnet on reet at studio in the checkout Works in the checkout on main. · thinking default')
  assert.ok(!slots(parts).includes('branch'))
  assert.deepEqual(parts.find(p => p.slot === 'checkout'), { slot: 'checkout', text: 'Works in the checkout on main.' })
  assert.equal(sentence(choice({ worktree: false }), projects, machines).find(p => p.slot === 'checkout').text, 'Works in the checkout.')
  // No base is sent for a checkout: reet never switches a checkout's branch.
  assert.equal(toCreate(choice({ worktree: false }), reet, 'r'.repeat(16), 'a'.repeat(16)).launch.base, undefined)
})

test('non-repository hides branch and worktree', () => {
  const parts = sentence(choice({ projectIds: ['p-notes'] }), projects, machines)
  assert.equal(words(parts), 'Run Claude Code with sonnet on notes at desk · thinking default')
  const home = sentence(choice({ projectIds: [], homeMachine: 'm-server' }), projects, machines)
  assert.equal(words(home), 'Run Claude Code with sonnet on the home folder at server · thinking default')
  const create = toCreate(choice({ projectIds: ['p-notes'] }), notes, 'r'.repeat(16), 'a'.repeat(16))
  assert.deepEqual(create.launch, { tool: 'claude', model: 'sonnet', dir: '/home/u/notes', projectId: 'p-notes', titleOrigin: 'fallback' })
})

test('the effort follows the chosen model, and an OpenCode default survives into a chat', () => {
  const list = { models: [{ id: 'sonnet', provider: '', efforts: ['low', 'high'] }, { id: 'haiku', provider: '', efforts: [] }, { id: 'opus', provider: '' }] }
  assert.deepEqual(effortsFor(choice({ model: 'sonnet' }), ['m-studio'], machines, list), ['', 'low', 'high'])
  assert.deepEqual(effortsFor(choice({ model: 'haiku' }), ['m-studio'], machines, list), [''])
  // A model the list says nothing of, or no list, keeps every level.
  assert.deepEqual(effortsFor(choice({ model: 'opus' }), ['m-studio'], machines, list), ['', 'low', 'medium', 'high'])
  assert.equal(chatEffort(choice({ model: 'sonnet', effort: 'medium' }), 'm-studio', machines, list), '')
  assert.equal(chatEffort(choice({ model: 'sonnet', effort: 'high' }), 'm-studio', machines, list), 'high')
  assert.ok(!slots(sentence(choice({ model: 'haiku' }), projects, machines, '', list)).includes('effort'))
  // OpenCode takes an effort in its chat alone: the saved default is kept there and dropped in a terminal.
  const oc = machine('m-studio', 'studio', { tools: ['opencode'], acp: true, acpStartOptions: true,
    acpAgents: [{ tool: 'opencode', adapter: 'opencode', state: 'available', modes: ['act', 'plan'] }] })
  const favourites = [{ tool: 'opencode', model: '', agentDefault: true, effort: 'high' }], own = { ...reet, defaultTool: 'opencode' }
  assert.equal(initialChoice([own], profile, { machines: [oc], favourites }).effort, 'high')
  assert.equal(withHome(choice({ agent: 'opencode', chat: true, effort: '' }), 'm-studio', profile, { machines: [oc], favourites }).effort, 'high')
  const terminal = withProject(choice({ agent: 'opencode', chat: false }), own, profile, { machines: [oc], favourites })
  assert.deepEqual([terminal.chat, terminal.effort], [false, ''])
})

test('thinking shows only for an agent that takes effort', () => {
  assert.equal(words(sentence(choice({ agent: 'cline', model: '', effort: 'high' }), projects, machines)), 'Run Cline with default on reet at studio from main in a fresh worktree · thinking high')
  assert.equal(words(sentence(choice({ agent: 'cline', model: '' }), projects, machines)).endsWith('· thinking default'), true)
  assert.ok(!slots(sentence(choice({ agent: 'opencode', effort: 'high' }), projects, machines)).includes('effort'))
})

test('a Gaffer chat keeps a thinking level the machine can start, even when the descriptor omits it', () => {
  const ocChat = machine('m-studio', 'studio', { tools: ['opencode'], acp: true, acpStartOptions: true,
    acpAgents: [{ tool: 'opencode', adapter: 'opencode', state: 'available', modes: ['act', 'plan'] }] })
  // The descriptor lists no thought-level option, but the machine can carry one at start, so the chat keeps the
  // level the live session may report instead of silently dropping it.
  assert.equal(chatEffort(choice({ agent: 'opencode', chat: true, effort: 'high' }), 'm-studio', [ocChat]), 'high')
  // A level outside the start levels is dropped, and so is any level on a machine without start options.
  assert.equal(chatEffort(choice({ agent: 'opencode', chat: true, effort: 'max' }), 'm-studio', [ocChat]), '')
  const noStart = { ...ocChat, capabilities: { ...ocChat.capabilities, acpStartOptions: false } }
  assert.equal(chatEffort(choice({ agent: 'opencode', chat: true, effort: 'high' }), 'm-studio', [noStart]), '')
  // Cline's chat has no effort: a saved default is kept for its terminal and dropped for Gaffer.
  const clineChat = machine('m-studio', 'studio', { tools: ['cline'], acp: true, acpStartOptions: true,
    acpAgents: [{ tool: 'cline', adapter: 'cline', state: 'available', modes: ['act', 'plan'] }] })
  assert.equal(initialChoice([{ ...reet, defaultTool: 'cline', defaultEffort: 'high' }], profile, { machines: [] }).effort, 'high')
  assert.equal(chatEffort(choice({ agent: 'cline', chat: false, effort: 'high' }), 'm-studio', [clineChat]), 'high')
  assert.equal(chatEffort(choice({ agent: 'cline', chat: true, effort: 'high' }), 'm-studio', [clineChat]), '')
  // A descriptor that does offer the value keeps it, and still refuses one it does not offer.
  const codexChat = machine('m-studio', 'studio', { tools: ['codex'], acp: true, acpStartOptions: true,
    acpAgents: [{ tool: 'codex', adapter: 'codex-acp', state: 'available', options: [{ id: 'reasoning_effort', category: 'thought_level', values: ['low', 'high'] }] }] })
  assert.equal(chatEffort(choice({ agent: 'codex', chat: true, effort: 'high' }), 'm-studio', [codexChat]), 'high')
  assert.equal(chatEffort(choice({ agent: 'codex', chat: true, effort: 'medium' }), 'm-studio', [codexChat]), '')
})

test('sentence for several projects', () => {
  const parts = sentence(choice({ projectIds: ['p-reet', 'p-site', 'p-notes'] }), projects, machines)
  assert.equal(words(parts), "Run Claude Code with sonnet on 3 projects at each project's machine from each project's default in a fresh worktree · thinking default")
  const other = project('p-x', 'site', 'm-studio')
  const two = sentence(choice({ projectIds: ['p-reet', 'p-x'] }), [...projects, other], machines)
  assert.equal(words(two), "Run Claude Code with sonnet on 2 projects at studio from each project's default in a fresh worktree · thinking default")
})

test('approvals open on the project default, else ask', () => {
  assert.equal(initialChoice([{ ...reet, defaultYolo: true }], profile).approvals, 'yolo')
  assert.equal(initialChoice([{ ...reet, defaultYolo: false }], profile).approvals, 'ask')
  const next = withProject(choice(), { ...reet, defaultYolo: true }, profile)
  assert.equal(next.approvals, 'yolo')
  assert.equal(withSelection(choice(), ['p-reet', 'p-site'], [{ ...reet, defaultYolo: true }, { ...site, defaultYolo: true }], profile).approvals, 'yolo')
  assert.equal(withSelection(choice(), ['p-reet', 'p-site'], [{ ...reet, defaultYolo: true }, { ...site, defaultYolo: false }], profile).approvals, 'ask')
  assert.equal(withHome(choice({ approvals: 'yolo' }), 'm-studio', profile).approvals, 'ask')
  // A project that does not allow YOLO never opens on it, alone or beside one that asks for it.
  const refuses = { ...reet, defaultYolo: true, noYolo: true }
  assert.equal(initialChoice([refuses], profile).approvals, 'ask')
  assert.equal(withProject(choice(), refuses, profile).approvals, 'ask')
  assert.equal(withSelection(choice(), ['p-reet', 'p-site'], [refuses, { ...site, defaultYolo: true }], profile).approvals, 'ask')
})

test('approvals reset to ask', () => {
  const last = choice({ approvals: 'yolo', prompt: 'Fix the tests' })
  const next = initialChoice(projects, profile)
  assert.equal(next.approvals, 'ask')
  assert.equal(next.prompt, '')
  assert.equal(next.agent, 'claude')
  assert.equal(next.model, '')
  assert.deepEqual(next.projectIds, ['p-reet'])
  assert.equal(next.branch, '')
  const after = afterLaunch(last)
  assert.equal(after.approvals, 'ask')
  assert.equal(after.prompt, '')
  assert.equal(after.agent, 'claude')
})

test('first choice comes from the project, account, favourite and agent defaults', () => {
  assert.deepEqual(initialChoice(projects, profile), { agent: 'claude', model: '', projectIds: ['p-reet'], branch: '', worktree: true, effort: '', prompt: '', approvals: 'ask' })
  const own = { ...reet, defaultTool: 'opencode', defaultModel: 'gpt-5-codex', defaultEffort: 'high', baseBranch: 'release', worktreeDefault: 'no' }
  assert.deepEqual(initialChoice([own], { defaultBaseBranch: 'develop', worktreesByDefault: true }), { agent: 'opencode', model: 'gpt-5-codex', projectIds: ['p-reet'], branch: 'release', worktree: false, effort: '', prompt: '', approvals: 'ask' })
  assert.equal(initialChoice([reet], { defaultBaseBranch: 'develop', worktreesByDefault: false }).worktree, false)
  assert.equal(initialChoice([reet], { defaultBaseBranch: 'develop', worktreesByDefault: false }).branch, 'develop')
  assert.equal(initialChoice([{ ...reet, worktreeDefault: 'yes' }], { worktreesByDefault: false }).worktree, true)
  assert.deepEqual(initialChoice([], profile).projectIds, [])
  // The account applies only when the project names no agent; its model only with its agent.
  assert.deepEqual([initialChoice([reet], { defaultTool: 'codex', defaultModel: 'gpt-5-codex' }).agent, initialChoice([reet], { defaultTool: 'codex', defaultModel: 'gpt-5-codex' }).model], ['codex', 'gpt-5-codex'])
  assert.equal(initialChoice([reet], { defaultTool: 'codex', defaultModel: 'gpt-5-codex' }).model, 'gpt-5-codex')
  // A favourite marked for the agent is the person's own choice for it, so it beats the project and account models.
  assert.equal(initialChoice([reet], profile, { favourites: [{ tool: 'claude', model: 'opus', agentDefault: true }] }).model, 'opus')
  assert.equal(initialChoice([{ ...reet, defaultTool: 'claude', defaultModel: 'project-model' }], { defaultTool: 'claude', defaultModel: 'account-model' }, { favourites: [{ tool: 'claude', model: 'opus', agentDefault: true }] }).model, 'project-model')
  assert.equal(initialChoice([reet], { defaultTool: 'codex', defaultModel: 'gpt-5-codex' }, { favourites: [{ tool: 'claude', model: 'opus', agentDefault: true }] }).model, 'gpt-5-codex')
  // First project's machine decides the first available agent.
  assert.equal(initialChoice([reet], profile, { machines: [machine('m-studio', 'studio', { tools: ['codex'] })] }).agent, 'codex')
  // Effort only for an agent that takes it; a project's effort needs its agent too.
  assert.equal(initialChoice([{ ...reet, defaultTool: 'cline', defaultEffort: 'high' }], profile).effort, 'high')
  assert.equal(initialChoice([{ ...reet, defaultTool: 'claude', defaultEffort: 'high' }], profile).effort, 'high')
  assert.equal(initialChoice([{ ...reet, defaultTool: 'opencode', defaultEffort: 'high' }], profile).effort, '')
  assert.equal(initialChoice([{ ...reet, defaultTool: 'codex', defaultEffort: 'high' }], profile).effort, 'high')
  assert.equal(initialChoice([{ ...reet, defaultModel: 'sonnet', defaultEffort: 'high' }], profile).effort, '')
})

test('opening uses the resolved defaults, never the last launch', () => {
  const sessions = [{ id: 's', agentId: 'm-studio', createdAt: 5, tool: 'codex', model: 'gpt-5-codex', projectId: 'p-reet' }]
  assert.deepEqual([lastChoice(sessions, projects, profile).agent, lastChoice(sessions, projects, profile).model], ['codex', 'gpt-5-codex'])
  const opened = initialChoice(projects, profile)
  assert.deepEqual([opened.agent, opened.model], ['claude', ''])
})

test('Enter sends on a hardware keyboard; Shift+Enter adds a line; touch never sends', () => {
  const key = (extra = {}) => ({ key: 'Enter', ctrlKey: false, metaKey: false, shiftKey: false, altKey: false, isComposing: false, ...extra })
  // A hardware keyboard: Enter sends, as do Ctrl+Enter and Cmd+Enter.
  assert.equal(sendKey(key(), false), true)
  assert.equal(sendKey(key({ shiftKey: true }), false), false)
  assert.equal(sendKey(key({ ctrlKey: true }), false), true)
  assert.equal(sendKey(key({ metaKey: true }), false), true)
  assert.equal(sendKey(key({ ctrlKey: true, isComposing: true }), false), false)
  assert.equal(sendKey(key({ ctrlKey: true, altKey: true }), false), false)
  assert.equal(sendKey(key({ key: 'a', ctrlKey: true }), false), false)
  // Touch: the Start button is the only way to send (R8), whatever the key.
  for (const extra of [{}, { ctrlKey: true }, { metaKey: true }, { shiftKey: true }, { key: 'a', ctrlKey: true }]) assert.equal(sendKey(key(extra), true), false)
})

test('title from the first line', () => {
  assert.equal(defaultTitle('Fix the failing tests\nThen push'), 'Fix the failing tests')
  assert.equal(defaultTitle('\n  \n  Docs pass  \nmore'), 'Docs pass')
  // A long first line is cut at a word, or at 60 characters when it has none, with an ellipsis.
  assert.equal(defaultTitle('x'.repeat(90)), 'X' + 'x'.repeat(59) + '…')
  assert.equal(defaultTitle('é'.repeat(81)), 'é'.repeat(60) + '…')
  assert.equal(defaultTitle('tab\there\u200bnow'), 'Tab herenow')
  assert.equal(defaultTitle(''), '')
  assert.equal(defaultTitle('', 'Claude Code · reet'), 'Claude Code · reet')
  // Greetings and "please" are not the work; a prompt with nothing in it falls back.
  assert.equal(defaultTitle('Hi, can you please fix the login redirect loop on staging? It started after the deploy.'), 'Fix the login redirect loop on staging')
  assert.equal(defaultTitle('hi', 'Claude Code · reet'), 'Claude Code · reet')
})

test('a prompt starting with - is refused with the launch sentence', () => {
  assert.equal(startable(choice({ prompt: '-rf everything' }), projects, machines), 'Start the prompt with a word, not a dash.')
  assert.equal(startable(choice({ prompt: '--help' }), projects, machines), 'Start the prompt with a word, not a dash.')
  // A folder named -x is a path, not an option: it launches with dir unchanged.
  const dash = project('p-dash', '-x', 'm-studio')
  assert.equal(startable(choice({ projectIds: ['p-dash'], prompt: 'Fix it now' }), [dash], machines), null)
  assert.equal(toCreate(choice({ projectIds: ['p-dash'] }), dash, 'r'.repeat(16), 'a'.repeat(16)).launch.dir, '/home/u/-x')
})

test('startable names the first reason', () => {
  assert.equal(startable(choice(), projects, machines), null)
  assert.equal(startable(choice({ agent: '' }), projects, machines), 'Choose an agent.')
  assert.equal(startable(choice({ projectIds: [] }), projects, machines), 'Choose a project or a home folder.')
  assert.equal(startable(choice({ agent: 'pi' }), projects, machines), "reet doesn't start this agent yet.")
  assert.equal(startable(choice({ agent: 'codex', prompt: 'one' }), projects, machines), 'Write the opening prompt as at least two words.')
  assert.equal(startable(choice({ agent: 'codex', effort: 'high' }), projects, machines), null)
  assert.equal(startable(choice({ agent: 'opencode', effort: 'high' }), projects, [machine('m-studio', 'studio', { tools: ['opencode'] })]), "That agent doesn't take that option.")
  assert.equal(startable(choice({ effort: 'high' }), projects, machines), null)
  // A terminal on several machines offers the levels beyond high only when every one of them takes them.
  const levels = [machine('m-a', 'a', { effortLevels: true }), machine('m-b', 'b', { effortLevels: true }), machine('m-c', 'c', {})]
  assert.deepEqual(effortsFor(choice({ agent: 'claude' }), ['m-a', 'm-b'], levels), ['', 'low', 'medium', 'high', 'xhigh', 'max'])
  assert.deepEqual(effortsFor(choice({ agent: 'claude' }), ['m-a', 'm-c'], levels), ['', 'low', 'medium', 'high'])
  // Levels beyond high need a machine with effort-levels-v1, and an agent that takes them.
  assert.equal(startable(choice({ agent: 'claude', effort: 'max' }), projects, machines), 'Update reet on that machine to use that option.')
  assert.equal(startable(choice({ agent: 'claude', effort: 'max' }), projects, [machine('m-studio', 'studio', { effortLevels: true })]), null)
  assert.equal(startable(choice({ agent: 'codex', effort: 'max' }), projects, [machine('m-studio', 'studio', { effortLevels: true })]), null)
  assert.equal(startable(choice({ agent: 'cline', effort: 'max' }), projects, [machine('m-studio', 'studio', { effortLevels: true })]), "That agent doesn't take that option.")
  assert.equal(startable(choice({ agent: 'antigravity' }), projects, machines), 'Not installed on studio')
  const down = [machine('m-studio', 'studio', {}, false)]
  assert.equal(startable(choice(), projects, down), 'The machine is reconnecting. Existing shells will be kept.')
  assert.equal(startable(choice(), projects, []), 'Choose an enrolled machine.')
  const old = [machine('m-studio', 'studio', { agentsV2: false })]
  assert.equal(startable(choice(), projects, old), 'Update reet on that machine to use that option.')
  assert.equal(startable(choice({ branch: '' }), projects, old), null)
  assert.equal(startable(choice({ worktree: false }), projects, old), null)
  const noWorktree = [machine('m-studio', 'studio', { worktree: false })]
  assert.equal(startable(choice(), projects, noWorktree), 'Update reet on that machine to start agents with worktrees.')
  assert.equal(without('claude', 'yolo', () => startable(choice({ agent: 'claude', approvals: 'yolo' }), projects, [machine('m-studio', 'studio', { yolo: true })])), "That agent doesn't take that option.")
  assert.equal(startable(choice({ agent: 'claude', approvals: 'yolo' }), projects, [machine('m-studio', 'studio', { yolo: true })]), null)
  assert.equal(startable(choice({ agent: 'cline', approvals: 'yolo' }), projects, machines), "studio doesn't accept YOLO sessions.")
  assert.equal(startable(choice({ agent: 'cline', approvals: 'yolo' }), projects, [machine('m-studio', 'studio', { yolo: true })]), null)
  const chat = choice({ agent: 'opencode', chat: true, trust: true, approvals: 'yolo', model: '' })
  assert.equal(startable(chat, projects, [machine('m-studio', 'studio', { acp: true, yolo: true, tools: ['opencode'] })]), null)
  assert.equal(startable(chat, projects, [machine('m-studio', 'studio', { acp: true, tools: ['opencode'] })]), "studio doesn't accept YOLO sessions.")
  assert.match(startable({ ...chat, model: 'bad model' }, projects, [machine('m-studio', 'studio', { acp: true, yolo: true, tools: ['opencode'] })]), /model name/)
  assert.equal(startable(choice({ projectIds: [], homeMachine: 'm-desk' }), projects, machines), null)
  assert.equal(startable(choice({ projectIds: ['p-reet', 'p-site'] }), projects, [machines[0], machine('m-server', 'server', {}, false)]), 'The machine is reconnecting. Existing shells will be kept.')
})

test('yolo gates read the account, each machine, the agent and the worktree', () => {
  const setting = { allowed: true, changedBy: 'Sam' }
  const gates = yoloGates(choice({ agent: 'cline', approvals: 'yolo' }), setting, projects, [machine('m-studio', 'studio', { yolo: true })])
  assert.equal(yoloCanStart(gates), true)
  assert.deepEqual(gates.map(g => [g.label, g.ok]), [
    ['Your account allows YOLO', true],
    ['studio accepts YOLO sessions', true],
    ['This agent has an option reet can use', true],
    ['New worktree and branch for this session', true],
  ])
  assert.equal(yoloCanStart(yoloGates(choice({ agent: 'cline' }), { allowed: false }, projects, machines)), false)
  assert.equal(yoloCanStart(yoloGates(choice({ agent: 'cline' }), setting, projects, machines)), false)
  assert.equal(without('claude', 'yolo', () => yoloCanStart(yoloGates(choice({ agent: 'claude' }), setting, projects, [machine('m-studio', 'studio', { yolo: true })]))), false)
  assert.equal(yoloCanStart(yoloGates(choice({ agent: 'claude' }), setting, projects, [machine('m-studio', 'studio', { yolo: true })])), true)
  const several = yoloGates(choice({ agent: 'cline', projectIds: ['p-reet', 'p-site'] }), setting, projects, [machine('m-studio', 'studio', { yolo: true }), machine('m-server', 'server', { yolo: false })])
  assert.equal(yoloCanStart(several), false)
  assert.equal(several.filter(g => g.label.endsWith('accepts YOLO sessions')).length, 2)
  const checkout = yoloGates(choice({ agent: 'cline', worktree: false }), setting, projects, [machine('m-studio', 'studio', { yolo: true })])
  assert.equal(yoloCanStart(checkout), true)
  assert.equal(checkout.at(-1).warning, true)
  // One project that does not allow YOLO stops the start, and is named; one that is not in the launch does not.
  const able = [machine('m-studio', 'studio', { yolo: true }), machine('m-server', 'server', { yolo: true })]
  const strict = [reet, { ...site, noYolo: true }]
  const refused = yoloGates(choice({ agent: 'cline', projectIds: ['p-reet', 'p-site'] }), setting, strict, able)
  assert.deepEqual(refused.filter(g => !g.ok), [{ label: `${site.name} allows YOLO`, ok: false, detail: `${site.name} does not allow YOLO.` }])
  assert.equal(yoloCanStart(refused), false)
  assert.equal(yoloCanStart(yoloGates(choice({ agent: 'cline' }), setting, strict, able)), true)
})

test('toCreate adds base, effort and yolo only when set', () => {
  const made = toCreate(choice({ prompt: 'Fix the failing tests\nThen push' }), reet, 'r'.repeat(16), 'a'.repeat(16))
  assert.deepEqual(made, { agentId: 'm-studio', requestId: 'r'.repeat(16), title: 'Fix the failing tests', launch: {
    tool: 'claude', model: 'sonnet', dir: '/home/u/reet', prompt: 'Fix the failing tests\nThen push', projectId: 'p-reet', worktree: 'a'.repeat(16), project: 'reet', base: 'main', titleOrigin: 'prompt' } })
  const all = toCreate(choice({ agent: 'cline', model: ' ', effort: 'medium', approvals: 'yolo', branch: '' }), reet, 'r'.repeat(16), 'a'.repeat(16))
  assert.deepEqual(all.launch, { tool: 'cline', dir: '/home/u/reet', projectId: 'p-reet', worktree: 'a'.repeat(16), project: 'reet', effort: 'medium', yolo: true, titleOrigin: 'fallback' })
  assert.equal(all.title, 'Cline · reet')
  const home = toCreate(choice({ projectIds: [], homeMachine: 'm-desk' }), null, 'r'.repeat(16), 'a'.repeat(16))
  assert.deepEqual(home, { agentId: 'm-desk', requestId: 'r'.repeat(16), title: 'Claude Code', launch: { tool: 'claude', model: 'sonnet', titleOrigin: 'fallback' } })
})

test('toCreate says who named the session: the task, or the folder fallback', () => {
  const make = over => toCreate(choice(over), reet, 'r'.repeat(16), 'a'.repeat(16))
  assert.equal(make({ prompt: 'Fix the failing tests' }).launch.titleOrigin, 'prompt')
  for (const prompt of ['', '   ', 'please', 'hi,']) {
    const made = make({ prompt })
    assert.equal(made.launch.titleOrigin, 'fallback', JSON.stringify(prompt))
    assert.equal(made.title, 'Claude Code \u00b7 reet')
  }
  // The origin never changes the title text.
  assert.equal(make({ prompt: 'Fix the failing tests' }).title, 'Fix the failing tests')
  // A plain terminal has no tool and no origin to send.
  const plain = make({ agent: '' })
  assert.ok(!plain.launch.tool)
  assert.equal('titleOrigin' in plain.launch, false)
})

test('project slug is a valid worktree slug', () => {
  assert.equal(projectSlug('reet'), 'reet')
  assert.equal(projectSlug('My Site.v2'), 'my-site-v2')
  assert.equal(projectSlug('-x'), 'x')
  assert.equal(projectSlug('ß…'), 'project')
  assert.equal(projectSlug('a-'.repeat(30)).length <= 40, true)
  for (const name of ['a-'.repeat(30), 'Ω mega', '--', 'x'.repeat(50)]) assert.match(projectSlug(name), /^[a-z0-9]+(-[a-z0-9]+)*$/)
})

test('refusals for options and disabled agents', () => {
  assert.equal(refusalText(409, 'launch_option_unsupported', "That agent doesn't take that option."), "That agent doesn't take that option.")
  assert.equal(refusalText(409, 'launch_option_unsupported', 'Update reet on that machine to use that option.'), 'Update reet on that machine to use that option.')
  assert.equal(refusalText(409, 'launch_option_needs_update', 'x'), 'Update reet on that machine to use that option.')
  assert.equal(refusalText(409, 'launch_tool_too_old', 'Update Codex on that machine to use that option.'), 'Update Codex on that machine to use that option.')
  assert.equal(refusalText(422, 'tool_unavailable', "reet doesn't start this agent yet."), "reet doesn't start this agent yet.")
})

test('several projects: each sends its own base, never the single choice', () => {
  const r = 'r'.repeat(16), a = 'a'.repeat(16)
  const own = { ...reet, baseBranch: 'release' }
  const many = choice({ projectIds: ['p-reet', 'p-site'], branch: 'release' })
  assert.equal(toCreate(many, own, r, a).launch.base, 'release')
  assert.equal(toCreate(many, site, r, a).launch.base, undefined)
  assert.equal(toCreate(many, site, r, a, { defaultBaseBranch: 'develop' }).launch.base, 'develop')
  assert.equal(toCreate(many, { ...site, baseBranch: 'trunk' }, r, a, { defaultBaseBranch: 'develop' }).launch.base, 'trunk')
  // The probe: reet on a current machine, site on one without agents-v2 and no base of its own.
  const mixed = [machines[0], machine('m-server', 'server', { agentsV2: false })]
  assert.equal(startable(many, [own, site], mixed), null)
  assert.equal(startable(many, [own, { ...site, baseBranch: 'trunk' }], mixed), 'Update reet on that machine to use that option.')
  assert.equal(startable(many, [own, site], mixed, { defaultBaseBranch: 'develop' }), 'Update reet on that machine to use that option.')
  // startable and toCreate use one rule.
  for (const p of [own, site, { ...site, baseBranch: 'trunk' }]) for (const prof of [{}, { defaultBaseBranch: 'develop' }]) assert.equal(baseFor(many, p, prof), toCreate(many, p, r, a, prof).launch.base ?? '')
})

test('a branch only goes out when chosen or set by the project or profile', () => {
  const r = 'r'.repeat(16), a = 'a'.repeat(16)
  const old = [machine('m-studio', 'studio', { agentsV2: false })]
  // '' means the checkout's current commit: nothing sent, and an old machine still starts a worktree.
  const unset = choice({ branch: '' })
  assert.equal(toCreate(unset, reet, r, a).launch.base, undefined)
  assert.equal(startable(unset, projects, old), null)
  // The suggestion from the machine's branches is for the picker and the sentence only.
  const branches = { current: 'main', default: 'main', branches: ['main'], more: false }
  assert.equal(baseBranchFor(reet, profile, branches), 'main')
  assert.equal(initialChoice([reet], profile).branch, '')
  assert.equal(words(sentence(unset, projects, machines, 'main')), 'Run Claude Code with sonnet on reet at studio from main in a fresh worktree · thinking default')
  // A base the project sets is sent, and an old machine is told to update.
  const set = initialChoice([{ ...reet, baseBranch: 'release' }], profile)
  assert.equal(set.branch, 'release')
  assert.equal(toCreate(set, { ...reet, baseBranch: 'release' }, r, a).launch.base, 'release')
  assert.equal(startable(set, [{ ...reet, baseBranch: 'release' }], old), 'Update reet on that machine to use that option.')
})

test('the last launch comes from the newest session that names an agent, never from storage', () => {
  const s = (id, createdAt, extra = {}) => ({ id, agentId: 'm-studio', createdAt, ...extra })
  assert.equal(lastChoice([s('a', 1), s('b', 2)], projects, profile), null)
  const sessions = [s('old', 1, { tool: 'claude', projectId: 'p-site' }), s('new', 5, { tool: 'codex', model: 'gpt-5-codex', projectId: 'p-reet', worktreePath: '/home/u/.reet/worktrees/reet/reet/x' }), s('plain', 9)]
  assert.deepEqual(lastChoice(sessions, projects, { defaultBaseBranch: 'develop' }), { agent: 'codex', model: 'gpt-5-codex', projectIds: ['p-reet'], branch: 'develop', worktree: true, effort: '', prompt: '', approvals: 'ask' })
  // A repository session without a worktree worked in the checkout; the project's own base wins over the account's.
  const checkout = lastChoice([s('c', 1, { tool: 'claude', projectId: 'p-reet' })], [{ ...reet, baseBranch: 'release' }], { defaultBaseBranch: 'develop' })
  assert.equal(checkout.worktree, false)
  assert.equal(checkout.branch, 'release')
  // Effort only for an agent that takes it.
  assert.equal(lastChoice([s('e', 1, { tool: 'cline', effort: 'high', projectId: 'p-reet' })], projects, profile).effort, 'high')
  assert.equal(lastChoice([s('e', 1, { tool: 'claude', effort: 'high', projectId: 'p-reet' })], projects, profile).effort, 'high')
  assert.equal(lastChoice([s('e', 1, { tool: 'opencode', effort: 'high', projectId: 'p-reet' })], projects, profile).effort, '')
  assert.equal(lastChoice([s('e', 1, { tool: 'codex', effort: 'high', projectId: 'p-reet' })], projects, profile).effort, 'high')
  assert.equal(lastChoice([s('e', 1, { tool: 'cline', effort: 'max', projectId: 'p-reet' })], projects, profile).effort, '')
  // Outside every project: the home folder on that machine. A project since removed: no project (the first one is used).
  assert.deepEqual(lastChoice([s('h', 1, { tool: 'claude' })], projects, profile).homeMachine, 'm-studio')
  const gone = lastChoice([s('g', 1, { tool: 'claude', projectId: 'p-gone' })], projects, profile)
  assert.deepEqual([gone.projectIds, gone.homeMachine], [[], undefined])
})

test('choosing a project re-derives the agent, model, effort, branch and worktree', () => {
  const start = choice({ prompt: 'Fix the tests', effort: '', homeMachine: 'm-desk', projectIds: [] })
  const next = withProject(start, { ...site, baseBranch: 'trunk', worktreeDefault: 'no' }, profile)
  assert.deepEqual(next, { agent: 'claude', model: '', projectIds: ['p-site'], branch: 'trunk', worktree: false, effort: '', prompt: 'Fix the tests', approvals: 'ask' })
  assert.equal(withProject(start, site, { defaultBaseBranch: 'develop', worktreesByDefault: false }).branch, 'develop')
  assert.equal(withProject(start, site, { worktreesByDefault: false }).worktree, false)
  // The project's own default agent and model come with it; effort is dropped for an agent without it.
  const own = withProject(choice({ agent: 'cline', effort: 'high' }), { ...site, defaultTool: 'codex', defaultModel: 'gpt-5-codex' }, profile)
  assert.deepEqual([own.agent, own.model, own.effort], ['codex', 'gpt-5-codex', ''])
  // An account model only applies with its own agent; a project model without its tool never applies.
  assert.equal(withProject(choice({ agent: 'codex' }), site, { defaultTool: 'codex', defaultModel: 'gpt-5-codex' }).model, 'gpt-5-codex')
  assert.equal(withProject(choice({ agent: 'claude' }), site, { defaultTool: 'codex', defaultModel: 'gpt-5-codex' }).model, '')
  assert.equal(withProject(choice({ agent: 'codex' }), { ...site, defaultModel: 'gpt-5-codex' }, profile).model, '')
  // A favourite marked for the agent fills the gap.
  assert.equal(withProject(choice({ agent: 'claude' }), site, profile, { favourites: [{ tool: 'claude', model: 'opus', agentDefault: true }] }).model, 'opus')
  // Explicit model wins over the project and account defaults for the same agent; a new project agent re-resolves it.
  assert.equal(withProject(choice({ model: 'sonnet' }), site, profile, { explicitModel: true }).model, 'sonnet')
  assert.equal(withProject(choice({ model: 'sonnet' }), { ...site, defaultTool: 'claude', defaultModel: 'opus' }, { defaultTool: 'claude', defaultModel: 'haiku' }, { explicitModel: true }).model, 'sonnet')
  assert.equal(withProject(choice({ model: 'sonnet' }), { ...site, defaultTool: 'codex', defaultModel: 'gpt-5-codex' }, profile, { explicitModel: true }).model, 'gpt-5-codex')
  // Explicit effort survives a project change for the same agent; otherwise the chain decides.
  assert.equal(withProject(choice({ agent: 'cline', effort: 'high' }), { ...site, defaultTool: 'cline' }, { defaultTool: 'cline', defaultEffort: 'low' }, { explicitEffort: true }).effort, 'high')
  assert.equal(withProject(choice({ agent: 'cline', effort: 'high' }), { ...site, defaultTool: 'cline' }, { defaultTool: 'cline', defaultEffort: 'low' }).effort, 'low')
  const home = withHome(choice({ model: 'sonnet' }), 'm-server', { defaultTool: 'claude', defaultModel: 'haiku' })
  assert.deepEqual([home.projectIds, home.homeMachine, home.branch, home.model], [[], 'm-server', '', 'haiku'])
})

test('an agent switch resolves that agent\'s model and effort, never the old model', () => {
  const switched = withAgent(choice({ agent: 'claude', model: 'sonnet', effort: 'high' }), 'cline', reet, profile, { favourites: [{ tool: 'cline', model: 'cline-model', agentDefault: true }] })
  assert.deepEqual([switched.agent, switched.model, switched.effort], ['cline', 'cline-model', ''])
  const account = withAgent(choice({ agent: 'claude', model: 'sonnet' }), 'codex', reet, { defaultTool: 'codex', defaultModel: 'gpt-5-codex' })
  assert.deepEqual([account.agent, account.model], ['codex', 'gpt-5-codex'])
  const mismatch = withAgent(choice(), 'opencode', { ...reet, defaultTool: 'codex', defaultModel: 'gpt-5-codex' }, profile)
  assert.deepEqual([mismatch.agent, mismatch.model], ['opencode', ''])
  const effort = withAgent(choice(), 'cline', reet, { defaultTool: 'cline', defaultEffort: 'medium' })
  assert.deepEqual([effort.model, effort.effort], ['', 'medium'])
})

test('a model-list failure never changes startable', () => {
  assert.equal(startable(choice({ model: 'not-in-any-list' }), projects, machines), null)
  const withModels = [{ ...machines[0], capabilities: { ...caps(), models: true } }]
  assert.equal(startable(choice({ model: 'not-in-any-list' }), projects, withModels), null)
  assert.equal(toCreate(choice({ model: 'not-in-any-list' }), reet, 'r'.repeat(16), 'a'.repeat(16)).launch.model, 'not-in-any-list')
})

test('the phone summary is the sentence in one line', () => {
  assert.equal(summary(sentence(choice(), projects, machines)), 'Claude Code on reet at studio · main · fresh worktree · thinking default')
  assert.equal(summary(sentence(choice({ worktree: false }), projects, machines, 'main')), 'Claude Code on reet at studio · the checkout · thinking default')
  assert.equal(summary(sentence(choice({ projectIds: ['p-notes'] }), projects, machines)), 'Claude Code on notes at desk · thinking default')
  assert.equal(summary(sentence(choice({ agent: 'cline', effort: 'low' }), projects, machines)), 'Cline on reet at studio · main · fresh worktree · thinking low')
})

test('several projects send one run request, with YOLO when chosen', () => {
  const r = 'r'.repeat(36)
  const many = choice({ agent: 'cline', model: ' sonnet ', effort: 'high', projectIds: ['p-reet', 'p-site', 'p-notes'], prompt: 'Fix the failing tests', approvals: 'yolo', branch: 'release' })
  assert.deepEqual(toSelectionRun(many, r), { requestId: r, projectIds: ['p-reet', 'p-site', 'p-notes'], tool: 'cline', model: 'sonnet', effort: 'high', prompt: 'Fix the failing tests', worktree: true, yolo: true })
  // Effort only for an agent that takes it; no model is ''; the checkout is worktree false.
  assert.deepEqual(toSelectionRun(choice({ agent: 'opencode', model: '', effort: 'high', projectIds: ['p-reet', 'p-site'], worktree: false, prompt: '' }), r),
    { requestId: r, projectIds: ['p-reet', 'p-site'], tool: 'opencode', model: '', effort: '', prompt: '', worktree: false })
  assert.equal(toSelectionRun(choice({ agent: 'claude', model: '', effort: 'high', projectIds: ['p-reet', 'p-site'], worktree: false, prompt: '' }), r).effort, 'high')
})

test('the started line counts only what the controller says started', () => {
  const m = state => ({ state })
  assert.equal(startedLine({ members: [m('started'), m('failed'), m('pending')] }), '1 of 3 started')
  assert.equal(startedLine({ members: [m('started'), m('removed'), m('failed')] }), '2 of 3 started')
  assert.equal(startedLine({ members: [m('pending'), m('pending')] }), '0 of 2 started')
})

test('a selection puts its projects in the sentence and one project its own defaults', () => {
  const start = choice({ agent: 'codex', model: 'gpt-5-codex', projectIds: ['p-reet'], prompt: 'keep me' })
  const many = withSelection(start, ['p-site', 'p-notes'], projects, profile)
  assert.deepEqual(many.projectIds, ['p-site', 'p-notes'])
  assert.equal(many.agent, 'codex')
  assert.equal(many.prompt, 'keep me')
  assert.equal(words(sentence(many, projects, machines)), "Run Codex with gpt-5-codex on 2 projects at each project's machine from each project's default in a fresh worktree · thinking default")
  const one = withSelection(many, ['p-site'], projects, profile)
  assert.deepEqual(one.projectIds, ['p-site'])
  assert.equal(one.model, '')
  assert.equal(withSelection(many, ['p-site'], projects, profile, { explicitModel: true }).model, 'gpt-5-codex')
  // Nothing chosen: the sentence goes back to the first project it named.
  assert.deepEqual(withSelection(many, [], projects, profile).projectIds, ['p-site'])
  assert.deepEqual(withSelection(start, [], projects, profile).projectIds, ['p-reet'])
})

test('a start in several projects words its own refusals', () => {
  const cases = [
    [409, 'run_in_progress', 'One of those projects is still starting. Wait for it to finish, then start again.'],
    [422, 'invalid_selection', 'Choose 2 to 12 different projects.'],
    [409, 'yolo_not_allowed', 'An owner or admin can allow YOLO for this account in Settings.'],
    [409, 'yolo_refused', "That machine doesn't accept YOLO sessions."],
    [422, 'invalid_effort', "Choose a thinking level the agent offers, or the agent's default."],
    [422, 'invalid_model', "That model name isn't one reet can pass on. Use letters, digits and . _ : / @ + -, up to 100 characters, starting with a letter or digit."],
    [422, 'request_id_required', 'Starting needs a request id: 16 to 128 letters, digits, hyphens or underscores.'],
    [422, 'invalid_prompt', 'The prompt must be valid text of at most 8,000 bytes, without control characters other than line breaks, and must not start with a dash.'],
    [404, 'project_not_found', "That project isn't on this account."],
    [429, 'project_rate_limited', 'Slow down a moment, then try again.'],
    [409, 'request_changed', 'That request changed. Start it again.'],
    [422, 'prompt_unsupported', 'Write the opening prompt as at least two words.'],
    [409, 'machine_locked', 'Locked on the machine. Only someone there can unlock it, with `reet agent unlock`.'],
    [409, 'launch_option_unsupported', "That agent doesn't take that option."],
  ]
  for (const [status, code, want] of cases) assert.equal(runRefusalText(status, code, 'server words'), want, code)
  // One that names the project keeps the server's sentence.
  assert.equal(runRefusalText(409, 'project_no_yolo', 'Site does not allow YOLO, so nothing was started.'), 'Site does not allow YOLO, so nothing was started.')
  // A refusal it doesn't know keeps the server's own sentence rather than a vague one.
  assert.equal(runRefusalText(422, 'something_new', 'Choose fewer projects.'), 'Choose fewer projects.')
  assert.equal(runRefusalText(401, 'x', 'no'), "You've been signed out. Sign in again to continue.")
})

test('Claude gets a native chat only from a machine that reports the reviewed adapter as available', () => {
  const claudeAgent = (extra = {}) => ({ tool: 'claude', adapter: 'claude-agent-acp', state: 'available', minimumVersion: '0.99.1', model: true, approval: true, ...extra })
  const optedIn = machine('m-studio', 'studio', { tools: ['claude'], acp: true, acpAgents: [claudeAgent()] })
  const claudeProject = { ...reet, defaultTool: 'claude' }
  const start = initialChoice([claudeProject], profile, { machines: [optedIn] })
  assert.equal(start.agent, 'claude')
  assert.equal(start.chat, true)
  const create = toCreate(start, claudeProject, 'r'.repeat(16), 'a'.repeat(16))
  assert.equal(create.launch.structured, true)
  // OpenCode's plugin warning does not apply: no trust is asked for and none is sent.
  assert.equal(startable(start, [claudeProject], [optedIn], profile), null)
  assert.equal(create.launch.trust, undefined)
  // Even a stale trust flag on the choice is never sent for Claude.
  assert.equal(toCreate({ ...start, trust: true }, claudeProject, 'r'.repeat(16), 'a'.repeat(16)).launch.trust, undefined)
  // A dark machine (Claude only unverified), the wrong adapter, or a peer with no descriptors never gets a chat.
  for (const agents of [[claudeAgent({ state: 'unverified' })], [claudeAgent({ adapter: 'opencode' })], [claudeAgent({ state: 'missing' })], []]) {
    const dark = machine('m-studio', 'studio', { tools: ['claude'], acp: true, acpAgents: agents })
    assert.notEqual(initialChoice([claudeProject], profile, { machines: [dark] }).chat, true)
  }
  const legacy = machine('m-studio', 'studio', { tools: ['claude'], acp: true, acpHistory: true })
  assert.notEqual(initialChoice([claudeProject], profile, { machines: [legacy] }).chat, true)
  assert.match(startable({ ...start, chat: true }, [claudeProject], [legacy], profile), /does not offer a chat/)
  // A tool that is not a reviewed chat tool is never sent as one, whatever the choice says.
  assert.equal(toCreate({ ...start, agent: 'pi', chat: true }, claudeProject, 'r'.repeat(16), 'a'.repeat(16)).launch.structured, undefined)
})

test('Codex gets a native chat only from a machine that reports the reviewed adapter as available, and takes no plugin trust', () => {
  const codexAgent = (extra = {}) => ({ tool: 'codex', adapter: 'codex-acp', state: 'available', minimumVersion: '2.6.0', approval: true, modes: ['read-only', 'workspace-write', 'agent'], ...extra })
  const optedIn = machine('m-studio', 'studio', { tools: ['codex'], acp: true, acpAgents: [codexAgent()] })
  const codexProject = { ...reet, defaultTool: 'codex' }
  const start = initialChoice([codexProject], profile, { machines: [optedIn] })
  assert.equal(start.agent, 'codex')
  assert.equal(start.chat, true)
  assert.equal(startable(start, [codexProject], [optedIn], profile), null)
  const create = toCreate({ ...start, trust: true }, codexProject, 'r'.repeat(16), 'a'.repeat(16))
  assert.equal(create.launch.structured, true)
  assert.equal(create.launch.trust, undefined)
  for (const agents of [[codexAgent({ state: 'unverified' })], [codexAgent({ adapter: 'opencode' })], []]) {
    const dark = machine('m-studio', 'studio', { tools: ['codex'], acp: true, acpAgents: agents })
    assert.notEqual(initialChoice([codexProject], profile, { machines: [dark] }).chat, true)
  }
})

test('OpenCode on an acp machine launches a native chat by default', () => {
  const acp = machine('m-studio', 'studio', { tools: ['opencode'], acp: true, acpHistory: true })
  const openProject = { ...reet, defaultTool: 'opencode' }
  const start = initialChoice([openProject], profile, { machines: [acp] })
  assert.equal(start.agent, 'opencode')
  assert.equal(start.chat, true)
  assert.equal(words(sentence(start, [openProject], [acp])), 'Run OpenCode in Chat with default on reet at studio')
  assert.deepEqual(slots(sentence(start, [openProject], [acp])), ['agent', 'chat', 'model', 'project', 'machine'])
  const create = toCreate(start, openProject, 'r'.repeat(16), 'a'.repeat(16))
  assert.equal(create.launch.structured, true)
  assert.equal(create.launch.trust, undefined)
  assert.equal(create.launch.model, undefined)
  assert.equal(create.launch.worktree, undefined)
  assert.equal(create.launch.effort, undefined)
  const chosenModel = { ...start, model: 'anthropic/claude-sonnet-4-5' }
  assert.equal(toCreate(chosenModel, openProject, 'r'.repeat(16), 'a'.repeat(16)).launch.model, 'anthropic/claude-sonnet-4-5')
  assert.equal(startable({ ...chosenModel, trust: true }, [openProject], [acp], profile), null)
  assert.match(startable(start, [openProject], [acp], profile), /trust this folder/)
  const trusted = { ...start, trust: true }
  assert.equal(toCreate(trusted, openProject, 'r'.repeat(16), 'a'.repeat(16)).launch.trust, true)
  assert.equal(startable(trusted, [openProject], [acp], profile), null)
  assert.match(startable({ ...trusted, projectIds: ['p-reet', 'p-site'] }, projects, [acp, machines[1]], profile), /one folder at a time/)

  const terminal = { ...start, chat: false }
  assert.match(words(sentence(terminal, [openProject], [acp])), /in OpenCode TUI with/)
  assert.equal(toCreate(terminal, openProject, 'r'.repeat(16), 'a'.repeat(16)).launch.structured, undefined)
})

test('Gaffer model and effort are carried together and require an upgraded connector', () => {
 const target=machine('m-studio','studio',{tools:['opencode'],acp:true,acpLiveControls:true,acpStartOptions:true})
 const picked={...reet,defaultTool:'opencode'}
 const selected={...initialChoice([picked],profile,{machines:[target]}),model:'provider/model',effort:'ultra',trust:true}
 assert.equal(startable(selected,[picked],[target],profile),null)
 const request=toCreate(selected,picked,'r'.repeat(16),'a'.repeat(16)).launch
 assert.equal(request.model,'provider/model')
 assert.equal(request.effort,'ultra')
 assert.equal(request.structured,true)
 assert.match(startable(selected,[picked],[{...target,capabilities:{...target.capabilities,acpStartOptions:false}}],profile),/Update reet/)
 assert.notEqual(startable({...selected,agent:'codex',chat:false},[picked],[target],profile),null)
})

test('without acp OpenCode stays a terminal and history is absent', () => {
  const openProject = { ...reet, defaultTool: 'opencode' }
  const start = initialChoice([openProject], profile, { machines: [] })
  assert.equal(start.chat, undefined)
  assert.equal(words(sentence(start, [openProject], [])).includes('Chat'), false)
  const moved = withAgent(choice(), 'opencode', openProject, profile, { machines: [] })
  assert.equal('chat' in moved, false)
  const acp = machine('m-studio', 'studio', { tools: ['opencode'], acp: true, acpHistory: true })
  assert.equal(withProject(choice({ agent: 'claude' }), openProject, profile, { machines: [acp] }).chat, true)
  const explicitTerminal = withProject({ ...start, chat: false }, openProject, profile, { machines: [acp] })
  assert.equal(explicitTerminal.chat, false)
  assert.equal(withHome(choice({ agent: 'opencode' }), 'm-studio', profile, { machines: [acp] }).chat, true)
})

test('explicit per-agent chat descriptors govern defaults and crafted launch choices', () => {
 const chatProject = project('chat-project', 'chat', 'chat-machine')
 const target = machine('chat-machine', 'chat-host', { tools: ['opencode', 'codex'], acp: true, acpAgents: [] })
 const defaults = { defaultTool: 'opencode', worktreesByDefault: false }
 const opts = { machines: [target] }
 assert.equal(initialChoice([chatProject], defaults, opts).chat, undefined)
 const selected = choice({ agent: 'opencode', model: '', projectIds: [chatProject.id], worktree: false, chat: true, trust: true })
 assert.match(startable(selected, [chatProject], [target]), /does not offer/)
 target.capabilities.acpAgents = [{ tool: 'opencode', adapter: 'opencode', state: 'available' }]
 assert.equal(initialChoice([chatProject], defaults, opts).chat, true)
 assert.equal(startable(selected, [chatProject], [target]), null)
 assert.match(startable({ ...selected, agent: 'codex' }, [chatProject], [target]), /does not offer/)
 target.capabilities.acpAgents[0].state = 'incompatible'
 assert.match(startable(selected, [chatProject], [target]), /does not offer/)
})

test('a non-OpenCode agent below its minimum is not offered a chat, and the same machine on a newer version is', () => {
 const chatProject = project('codex-project', 'chat', 'codex-machine')
 const old = { tool: 'codex', adapter: 'codex-acp', state: 'incompatible', version: '2.5.9', minimumVersion: '2.6.0' }
 const target = machine('codex-machine', 'codex-host', { tools: ['codex'], acp: true, acpAgents: [old] })
 const selected = choice({ agent: 'codex', model: '', projectIds: [chatProject.id], worktree: false, chat: true, trust: true })
 assert.match(startable(selected, [chatProject], [target]), /does not offer/)
 target.capabilities.acpAgents = [{ ...old, state: 'available', version: '2.13.0' }]
 assert.equal(startable(selected, [chatProject], [target]), null)
})

test('Gaffer offers the effort its machine advertises', () => {
  const agent = { tool: 'codex', adapter: 'codex-acp', state: 'available', model: true, options: [{ id: 'reasoning_effort', category: 'thought_level', values: ['low', 'high', 'ultra'] }] }
  const acp = machine('m-studio', 'studio', { tools: ['codex'], acp: true, acpStartOptions: true, acpAgents: [agent] })
  const picked = { ...reet, defaultTool: 'codex' }
  const start = { ...initialChoice([picked], profile, { machines: [acp] }), effort: 'ultra' }
  assert.equal(start.chat, true)
  const parts = sentence(start, [picked], [acp])
  assert.ok(slots(parts).includes('effort'))
  assert.equal(words(parts), 'Run Codex in Chat with default on reet at studio · thinking ultra')
  assert.equal(summary(parts), 'Codex on reet at studio · thinking ultra')
})

test('AGY Gaffer needs its own descriptor and folder trust', () => {
 const agent={tool:'antigravity',adapter:'agy',state:'available',minimumVersion:'1.5.0',model:true,approval:true,options:[{id:'thought_level',category:'thought_level',values:['low','medium','high']}]}
 const target=machine('m-studio','studio',{tools:['antigravity'],acp:true,acpStartOptions:true,acpAgents:[agent]})
 const picked={...reet,defaultTool:'antigravity'}
 const selected={...initialChoice([picked],profile,{machines:[target]}),model:'gemini-4-argon',effort:'medium'}
 assert.equal(selected.chat,true)
 assert.match(startable(selected,[picked],[target]),/trust this folder/)
 const trusted={...selected,trust:true}
 assert.equal(startable(trusted,[picked],[target]),null)
 assert.deepEqual(toCreate(trusted,picked,'r'.repeat(16),'a'.repeat(16)).launch,{tool:'antigravity',structured:true,trust:true,model:'gemini-4-argon',dir:picked.dir,projectId:picked.id,effort:'medium',titleOrigin:'fallback'})
 target.capabilities.acpAgents=[]
 assert.match(startable(trusted,[picked],[target]),/does not offer a chat/)
})

test('a fresh worktree starts from GitHub’s latest only when asked to', () => {
  // The layer order is the person's, else the project's, else the account's; off when nothing says yes.
  assert.equal(startsFromLatest({ pullLatest: 'yes' }, { pullLatestByDefault: false }), true)
  assert.equal(startsFromLatest({ pullLatest: 'no' }, { pullLatestByDefault: true }), false)
  assert.equal(startsFromLatest({ pullLatest: 'inherit' }, { pullLatestByDefault: true }), true)
  assert.equal(startsFromLatest({ pullLatest: 'inherit' }, { pullLatestByDefault: false }), false)
  assert.equal(startsFromLatest({ pullLatest: 'inherit' }, {}), false)
  assert.equal(startsFromLatest(null, {}), false)
})

test('a Cline terminal session carries a source only from a machine with terminal-provider-v1, and never from the launch bar', () => {
  const terminal = { terminalProvider: true }
  assert.equal(terminalSource('cline', false, terminal, 'cline-pass'), 'cline-pass')
  assert.equal(terminalSource('cline', true, terminal, 'cline-pass'), '')
  assert.equal(terminalSource('codex', false, terminal, 'cline-pass'), '')
  assert.equal(terminalSource('cline', false, { acpProvider: true }, 'cline-pass'), '')
  assert.equal(terminalSource('cline', false, {}, 'cline-pass'), '')
  // The launch bar and the backlog composer stay chat-only: a backlog item refuses a provider on a terminal session.
  assert.equal(launchSource('cline', false, terminal, 'cline-pass'), '')
  const saved = { ...profile, defaultClineSource: 'cline-pass' }
  const request = toCreate(choice({ agent: 'cline', model: '', projectIds: ['p-reet'], chat: false }), reet, 'r'.repeat(16), 'a'.repeat(16), saved, terminal).launch
  assert.equal(request.provider, undefined)
})

test('a Cline Gaffer start from the launch bar carries the default source', () => {
  const sourced = { acpProvider: true, acpStartOptions: true }
  assert.equal(launchSource('cline', true, sourced, 'openrouter'), 'openrouter')
  assert.equal(launchSource('cline', false, sourced, 'openrouter'), '')
  assert.equal(launchSource('codex', true, sourced, 'openrouter'), '')
  assert.equal(launchSource('cline', true, {}, 'openrouter'), '')
  const saved = { ...profile, defaultClineSource: 'openrouter' }
  const request = (extra, caps) => toCreate(choice({ agent: 'cline', model: '', projectIds: ['p-reet'], ...extra }), reet, 'r'.repeat(16), 'a'.repeat(16), saved, caps).launch
  assert.equal(request({ chat: true }, sourced).provider, 'openrouter')
  assert.equal(request({ chat: true }, {}).provider, undefined)
  assert.equal(request({ chat: false }, sourced).provider, undefined)
})

test('a Cline Gaffer start offers no effort and drops a default one', () => {
  const caps = { acpStartOptions: true, acpAgents: [{ tool: 'cline', state: 'available' }] }
  assert.deepEqual(launchEfforts('cline', caps, true), [''])
})

test('a project on GitHub at a machine that runs reet microVMs starts in one, unless the person says the machine', () => {
  const able = { vmMake: true, vmEnd: true, vmHost: { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20, signIns: ['GH_TOKEN'] } }
  const all = [machine('m-studio', 'studio', able), ...machines.slice(1)]
  const list = [{ ...reet, remote: 'acme/reet' }, { ...site, remote: 'acme/site' }, notes]
  const names = (c, l, m) => microVMProjects(c, l, m).map(p => p.id)
  assert.deepEqual(names(choice(), list, all), ['p-reet'])
  // A project reet cloned says where it came from.
  assert.deepEqual(names(choice(), [{ ...reet, origin: 'acme/cloned' }], all), ['p-reet'])
  // Not offered: no source for the project, a machine that says nothing of VMs or cannot run them yet, a home folder.
  assert.deepEqual(names(choice(), projects, all), [])
  assert.deepEqual(names(choice(), list, machines), [])
  assert.deepEqual(names(choice(), list, [machine('m-studio', 'studio', { ...able, vmHost: { ...able.vmHost, missing: ['There is no template yet.'] } })]), [])
  assert.deepEqual(names(choice(), list, [machine('m-studio', 'studio', { ...able, vmEnd: false })]), [])
  assert.deepEqual(names(choice({ projectIds: [], homeMachine: 'm-studio' }), list, all), [])
  assert.equal(inMicroVM(choice(), list, all), true)
  assert.equal(inMicroVM(choice({ onMachine: true }), list, all), false)
  assert.equal(inMicroVM(choice(), projects, all), false)
  // A machine set to VM only starts agents nowhere else, whatever was chosen before.
  const insists = [machine('m-studio', 'studio', { ...able, vmHost: { ...able.vmHost, only: true } }), ...machines.slice(1)]
  assert.equal(inMicroVM(choice({ onMachine: true }), list, insists), true)
  // Nor does a project that keeps its agents to microVMs. With no microVM to be had, Start says why; beside another
  // project, both would need one.
  const held = [{ ...list[0], isolation: 'vm' }, ...list.slice(1)]
  assert.equal(inMicroVM(choice({ onMachine: true }), held, all), true)
  assert.equal(startable(choice({ onMachine: true }), held, all), startable(choice(), list, all))
  assert.match(startable(choice(), held, machines), /^reet only lets agents work in a microVM\. studio cannot run a reet microVM from here\./)
  // What keeps its machine from starting anything is said first.
  assert.equal(startable(choice({ projectIds: [held[0].id] }), held, []), 'Choose an enrolled machine.')
  // Without that setting a mixed start goes ahead as it always has, a VM-only machine among them.
  const free = [list[0], { ...site, host: 'm-laptop' }]
  const mixed = [insists[0], machine('m-laptop', 'laptop')]
  assert.equal(startable(choice({ projectIds: free.map(p => p.id) }), free, mixed), null)
  const pair = [held[0], { ...notes, host: 'm-studio', remote: '' }]
  assert.match(startable(choice({ projectIds: pair.map(p => p.id) }), pair, all), /^reet only lets agents work in a microVM\. ./)

  // The microVM always works in a fresh clone, so there is no worktree to choose: the branch, and what is cloned.
  const parts = sentence(choice(), list, all, 'feature')
  assert.equal(words(parts), "Run Claude Code with sonnet on reet at studio in a reet microVM from main Clones acme/reet from GitHub. Work on studio that isn't on GitHub is not in it. · thinking default")
  assert.deepEqual(slots(parts), ['agent', 'model', 'project', 'machine', 'runs', 'branch', 'checkout', 'effort'])
  // No branch chosen is the repository's default, never the branch the machine's folder happens to be on.
  assert.match(words(sentence(choice({ branch: '' }), list, all, 'feature')), / in a reet microVM from the default branch Clones /)
  assert.match(words(sentence(choice({ worktree: false }), list, all, 'feature')), / in a reet microVM from main Clones /)
  assert.equal(summary(parts), 'Claude Code on reet at studio · main · reet microVM · thinking default')

  // The machine itself is the sentence it has always been, with the choice still in it.
  const host = sentence(choice({ onMachine: true }), list, all)
  assert.equal(words(host), 'Run Claude Code with sonnet on reet at studio on the machine itself from main in a fresh worktree · thinking default')
  assert.deepEqual(slots(host), ['agent', 'model', 'project', 'machine', 'runs', 'branch', 'worktree', 'effort'])
  assert.equal(summary(host), 'Claude Code on reet at studio · main · fresh worktree · thinking default')
  // The machine itself is said for one project: another project starts in a microVM again, as a second session there does not.
  assert.equal(withProject(choice({ onMachine: true }), list[1], {}).onMachine, undefined)
  assert.equal(afterLaunch(choice({ onMachine: true })).onMachine, true)
  // Where none is offered the sentence does not mention it.
  assert.equal(slots(sentence(choice(), projects, all)).includes('runs'), false)
})

const vmAble = { vmMake: true, vmEnd: true, vmHost: { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20, signIns: ['GH_TOKEN'], copy: true } }
const vmMachines = [machine('m-studio', 'studio', vmAble), machine('m-server', 'server', vmAble), machine('m-desk', 'desk')]
const vmList = [{ ...reet, remote: 'acme/reet' }, { ...site, remote: 'acme/site' }, notes]

test('microVMProjects offers a VM for each of several projects on VM machines', () => {
  const two = choice({ projectIds: ['p-reet', 'p-site'] })
  assert.deepEqual(microVMProjects(two, vmList, vmMachines).map(p => p.id), ['p-reet', 'p-site'])
  assert.equal(inMicroVM(two, vmList, vmMachines), true)
  assert.equal(inMicroVM({ ...two, onMachine: true }, vmList, vmMachines), false)
  // A project on a machine without VMs keeps all of them on their machines.
  assert.deepEqual(microVMProjects(choice({ projectIds: ['p-reet', 'p-notes'] }), vmList, vmMachines), [])
  assert.equal(vmFrom(two, vmList[0], vmMachines), 'github')
})

test('one project without a source keeps all of them on their machines', () => {
  const bare = [{ ...reet }, { ...site, remote: 'acme/site' }]
  const noCopy = [machine('m-studio', 'studio', { ...vmAble, vmHost: { ...vmAble.vmHost, copy: false } }), machines[1]]
  assert.deepEqual(microVMProjects(choice({ projectIds: ['p-reet', 'p-site'] }), bare, noCopy.concat(machine('m-server', 'server', vmAble))), [])
  // With its folder copyable, the project without a remote has a source.
  assert.deepEqual(microVMProjects(choice({ projectIds: ['p-reet', 'p-site'] }), bare, vmMachines).map(p => p.id), ['p-reet', 'p-site'])
  assert.equal(vmFrom(choice(), bare[0], vmMachines), 'folder')
})

test('the sentence says each project gets a reet microVM', () => {
  const parts = sentence(choice({ projectIds: ['p-reet', 'p-site'] }), vmList, vmMachines)
  assert.equal(parts.find(p => p.slot === 'runs').text, 'a reet microVM each')
  assert.ok(!slots(parts).includes('from'))
  assert.match(summary(parts), /reet microVM/)
})

test('one project with both sources says where its code comes from, and a copy sends no worktree', () => {
  const one = sentence(choice(), vmList, vmMachines)
  assert.deepEqual(slots(one).slice(4, 8), ['runs', 'from', 'branch', 'checkout'])
  assert.equal(one.find(p => p.slot === 'from').text, 'Latest from GitHub')
  const copy = sentence(choice({ from: 'folder' }), vmList, vmMachines)
  assert.equal(copy.find(p => p.slot === 'from').text, 'Copy my folder')
  assert.ok(!slots(copy).includes('branch'))
  assert.equal(vmFrom(choice({ from: 'folder' }), vmList[0], vmMachines), 'folder')
  // A source that is off falls back to the project's own.
  assert.equal(vmFrom(choice({ from: 'folder' }), vmList[0], [machine('m-studio', 'studio', { ...vmAble, vmHost: { ...vmAble.vmHost, copy: false } })]), 'github')
  const sent = toCreate(choice(), { ...reet, copiedFrom: 'p-origin' }, 'r'.repeat(16), 'a'.repeat(16), profile).launch
  assert.equal(sent.worktree, undefined)
  assert.equal(toCreate(choice(), reet, 'r'.repeat(16), 'a'.repeat(16), profile).launch.worktree !== undefined, true)
})

test('after some projects started in VMs the bar keeps only the rest', () => {
  const c = choice({ projectIds: ['a', 'b', 'c'], approvals: 'yolo' })
  assert.deepEqual(withoutStarted(c, ['a', 'c']).projectIds, ['b'])
  assert.equal(withoutStarted(c, ['a', 'c']).approvals, 'yolo')
  assert.deepEqual(withoutStarted(c, []).projectIds, ['a', 'b', 'c'])
})

test('a project\'s VM choice is read from its machine and its own remote', () => {
  assert.equal(vmFor(vmList[0], vmMachines)?.offer, true)
  assert.equal(vmFor(vmList[0], [])?.offer, undefined)
})

test('a session can start in a kept microVM, which it starts again', () => {
  const kept = { ...machine('m-studio', 'vm-1', {}, false), kept: true }
  const all = [kept, machines[1]]
  assert.equal(startable(choice(), projects, all, profile), null)
  assert.equal(startable(choice({ projectIds: ['p-reet', 'p-site'] }), projects, all, profile), null)
  // Offline without being kept is still only waited for.
  assert.match(startable(choice(), projects, [{ ...kept, kept: false }], profile), /reconnecting/)
  assert.match(startable(choice(), projects, [{ ...kept, capabilities: caps({ terminalEnabled: false }) }], profile), /Enable terminal access/)
})

test('a project that keeps agents to a worktree is never started in its checkout', () => {
  const held = { ...reet, isolation: 'worktree', worktreeDefault: 'no' }
  const off = { ...profile, worktreesByDefault: false }
  assert.equal(initialChoice([held], off).worktree, true)
  assert.equal(withProject(initialChoice([site], off), held, off).worktree, true)
  const ran = [{ agentId: held.host, createdAt: 1, tool: 'claude', model: '', effort: '', projectId: held.id }]
  assert.equal(lastChoice(ran, [held], off).worktree, true)
  assert.equal(lastChoice(ran, [{ ...held, isolation: '' }], off).worktree, false)
  // One of several is enough: the run has one answer for them all.
  const checkout = { ...initialChoice([site], off), worktree: false }
  assert.equal(withSelection(checkout, [site.id, held.id], [site, held], off).worktree, true)
  assert.equal(withSelection(checkout, [site.id, held.id], [site, reet], off).worktree, false)
  assert.equal(keepsToWorktree([site, held]).name, held.name)
  assert.equal(keepsToWorktree([site, null]), undefined)
})

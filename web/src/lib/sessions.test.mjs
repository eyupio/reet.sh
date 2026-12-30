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
const attention = asURL(compile('./attention.ts'))
const home = asURL(compile('./home.ts').replace("from './attention'", `from '${attention}'`).replace("from './time'", `from '${asURL(compile('./time.ts'))}'`))
const models = asURL(compile('./models.ts').replace("from './catalogue'", `from '${catalogue}'`))
const colour = asURL(compile('./projectColour.ts'))
const projectsModule = asURL(compile('./projects.ts').replace("from './agentLaunch'", `from '${agentLaunch}'`))
const api = asURL(compile('./terminal/api.ts'))
const source = compile('./sessions.ts').replace("from './home'", `from '${home}'`).replace("from './agentLaunch'", `from '${agentLaunch}'`).replace("from './catalogue'", `from '${catalogue}'`).replace("from './models'", `from '${models}'`).replace("from './projectColour'", `from '${colour}'`).replace("from './projects'", `from '${projectsModule}'`).replaceAll("from './terminal/api'", `from '${api}'`)
const { sessionColourOf, searchSessions, filterSessions, filtersOn, agentChoicesOf, sessionGroups, offlineSentence, rowMeta, sortSessions, stateBucket, worktreeTargetOf, continueLaunch, canContinue, continueChatLaunch, canContinueChat, continuationFor, newVMContinuation, canReattachChat, MAX_TABS, openTab, closeTab, startedAgo, headerMeta, decisionsLine, changedList, switchModeState, switchWhy, terminalWay, chatWay } = await import(asURL(source))

const NOW = 1_800_000_000_000
const MIN = 60_000
const machines = [{ agentId: 'm-studio', host: 'studio' }, { agentId: 'm-server', host: 'server' }, { agentId: 'm-desk', host: 'desk' }]
const project = (id, name, host, machine) => ({ id, name, host, machine, dir: `/home/u/${name}`, isRepo: true, baseBranch: '', worktreeDefault: 'inherit', colour: '', defaultTool: '', defaultModel: '',
  hasStarterPrompt: false, note: '', position: 0, createdAt: 1, updatedAt: 1, version: 1 })
const projects = [project('p-reet', 'reet', 'm-studio', 'studio'), project('p-site', 'site', 'm-server', 'server')]
const session = (id, agentId, title, over = {}) => ({ id, agentId, title, state: 'running', createdAt: NOW - 60 * MIN, updatedAt: NOW - 5 * MIN, exitCode: null, ...over })
const sessions = [
  session('s1', 'm-studio', 'Refactor the store layer', { tool: 'claude', model: 'sonnet', projectId: 'p-reet', worktreePath: '/home/u/.reet/worktrees/reet/reet/a1b2c3d4e5f60718', worktreeRepo: 'reet', worktreeBranch: 'reet/reet-a1b2c3d4e5f60718' }),
  session('s2', 'm-studio', 'Add browse-v1 protocol', { tool: 'codex', projectId: 'p-reet', yolo: true }),
  session('s3', 'm-server', 'Review code', { tool: 'claude', projectId: 'p-site', state: 'exited', exitCode: 0 }),
  session('s4', 'm-desk', 'Shell', { state: 'ended' }),
  session('s5', 'm-desk', 'Docs pass', { tool: 'claude', state: 'lost' }),
]
const ids = list => list.map(s => s.id)

test('search matches branch and machine', () => {
  assert.deepEqual(ids(searchSessions(sessions, projects, machines, 'reet/reet-a1b2')), ['s1'])
  assert.deepEqual(ids(searchSessions(sessions, projects, machines, 'SERVER')), ['s3'])
  // The agent by its name, the model, the project and the title; every word must match somewhere.
  assert.deepEqual(ids(searchSessions(sessions, projects, machines, 'codex')), ['s2'])
  assert.deepEqual(ids(searchSessions(sessions, projects, machines, 'Claude Code')), ['s1', 's3', 's5'])
  assert.deepEqual(ids(searchSessions(sessions, projects, machines, 'sonnet')), ['s1'])
  assert.deepEqual(ids(searchSessions(sessions, projects, machines, 'site')), ['s3'])
  assert.deepEqual(ids(searchSessions(sessions, projects, machines, 'studio browse')), ['s2'])
  assert.deepEqual(ids(searchSessions(sessions, projects, machines, '  ')), ids(sessions))
  assert.deepEqual(ids(searchSessions(sessions, projects, machines, 'nowhere')), [])
})

test('filters combine', () => {
  assert.deepEqual(ids(filterSessions(sessions, { state: 'running' })), ['s1', 's2'])
  assert.deepEqual(ids(filterSessions(sessions, { state: 'finished' })), ['s3', 's5'])
  assert.deepEqual(ids(filterSessions(sessions, { state: 'ended' })), ['s4'])
  assert.deepEqual(ids(filterSessions(sessions, { agent: 'claude' })), ['s1', 's3', 's5'])
  assert.deepEqual(ids(filterSessions(sessions, { agent: 'shell' })), ['s4'])
  assert.deepEqual(ids(filterSessions(sessions, { machine: 'm-studio' })), ['s1', 's2'])
  assert.deepEqual(ids(filterSessions(sessions, { yoloOnly: true })), ['s2'])
  assert.deepEqual(ids(filterSessions(sessions, { worktreeOnly: true })), ['s1'])
  // Together: every filter that is set must hold.
  assert.deepEqual(ids(filterSessions(sessions, { state: 'running', agent: 'claude', machine: 'm-studio' })), ['s1'])
  assert.deepEqual(ids(filterSessions(sessions, { state: 'running', agent: 'claude', yoloOnly: true })), [])
  assert.deepEqual(ids(filterSessions(sessions, { machine: 'm-desk', state: 'finished' })), ['s5'])
  // Needs you matches only what the attention signal names; nothing does today.
  assert.deepEqual(ids(filterSessions(sessions, { state: 'needs' })), [])
  assert.deepEqual(ids(filterSessions(sessions, { state: 'needs' }, new Set(['s2']))), ['s2'])
  assert.equal(filtersOn({ state: 'running', agent: '', yoloOnly: true }), 2)
  assert.equal(stateBucket({ state: 'end_requested' }), 'running')
})

test('agent choices name each agent once, shells last', () => {
  assert.deepEqual(agentChoicesOf(sessions), [{ value: 'claude', label: 'Claude Code' }, { value: 'codex', label: 'Codex' }, { value: 'shell', label: 'Shell' }])
})

test('a closed session continues in the folder it ran in', () => {
  const exited = session('s6', 'm-studio', 'Continue me', { tool: 'opencode', projectId: 'p-reet', dir: '/home/u/reet', state: 'exited', exitCode: 0 })
  const resumeMachine = { capabilities: { resume: true } }
  assert.deepEqual(continueLaunch(exited, projects), { tool: 'opencode', dir: '/home/u/reet', resume: true, projectId: 'p-reet' })
  assert.equal(canContinue(exited, resumeMachine, projects), true)
  assert.deepEqual(continueLaunch({ ...exited, model: 'sonnet', effort: 'high' }, projects),
    { tool: 'opencode', dir: '/home/u/reet', resume: true, projectId: 'p-reet', model: 'sonnet', effort: 'high' })
  // A moved project folder does not move the continuation: the session's own folder is used, and the project is not named.
  assert.deepEqual(continueLaunch({ ...exited, dir: '/home/u/reet-old' }, projects), { tool: 'opencode', dir: '/home/u/reet-old', resume: true })
  // A worktree session continues in its worktree, without claiming the project's folder.
  const worktree = session('s7', 'm-studio', 'Worktree', { tool: 'opencode', projectId: 'p-reet', dir: '/home/u/.reet/worktrees/reet/reet/abc', state: 'exited' })
  assert.deepEqual(continueLaunch(worktree, projects), { tool: 'opencode', dir: '/home/u/.reet/worktrees/reet/reet/abc', resume: true })
  // A session with no folder of its own cannot be continued; a live one is not offered.
  assert.equal(continueLaunch({ ...exited, dir: '' }, projects), null)
  assert.deepEqual(continueLaunch({ ...exited, projectId: null }, projects), { tool: 'opencode', dir: '/home/u/reet', resume: true })
  assert.equal(continueLaunch(sessions[0], projects), null)
  assert.equal(canContinue({ ...exited, tool: 'cline' }, resumeMachine, projects), false)
  assert.equal(canContinue({ ...exited, tool: 'codex' }, resumeMachine, projects), true)
  assert.equal(canContinue({ ...exited, tool: 'claude' }, resumeMachine, projects), true)
  // A past session of a retired agent is never offered Continue.
  assert.equal(canContinue({ ...exited, tool: 'gemini' }, resumeMachine, projects), false)
  assert.equal(canContinue(exited, { capabilities: {} }, projects), false)
})

test('groups by project put the rest under Other on their machine, with the project machine', () => {
  const groups = sessionGroups(sessions, projects, machines, 'project', new Set())
  assert.deepEqual(groups.map(g => [g.label, g.machine ?? null, ids(g.sessions)]), [
    ['reet', 'studio', ['s1', 's2']], ['site', 'server', ['s3']], ['Other on desk', null, ['s4', 's5']],
  ])
  assert.deepEqual(sessionGroups(sessions, projects, machines, 'machine', new Set()).map(g => g.label), ['studio', 'server', 'desk'])
  assert.deepEqual(sessionGroups(sessions, projects, machines, 'state', new Set()).map(g => g.label), ['Running', 'Connection lost', 'Exited', 'Ended'])
})

test('offline machine group sentence', () => {
  const offline = new Set(['m-desk'])
  const byMachine = sessionGroups(sessions, projects, machines, 'machine', offline)
  assert.deepEqual(byMachine.map(g => g.offline), [[], [], ['desk']])
  assert.equal(offlineSentence('desk'), 'desk is offline')
  // Grouped by state, a group names each offline machine among its sessions once.
  const byState = sessionGroups(sessions, projects, machines, 'state', new Set(['m-desk', 'm-server']))
  assert.deepEqual(byState.map(g => [g.label, g.offline]), [['Running', []], ['Connection lost', ['desk']], ['Exited', ['server']], ['Ended', ['desk']]])
})

test('sorting within a group', () => {
  const list = [session('a', 'm', 'Beta', { updatedAt: 1 }), session('b', 'm', 'Alpha', { updatedAt: 3 }), session('c', 'm', 'Gamma', { updatedAt: 2 })]
  assert.deepEqual(ids(sortSessions(list, 'recent')), ['b', 'c', 'a'])
  assert.deepEqual(ids(sortSessions(list, 'name')), ['b', 'a', 'c'])
  assert.deepEqual(ids(sortSessions(list, 'custom', ['c', 'a'])), ['c', 'a', 'b'])
})

test('row meta says agent, model and branch', () => {
  assert.equal(rowMeta(sessions[0]), 'Claude Code · sonnet · reet/reet-a1b2c3d4e5f60718')
  assert.equal(rowMeta(sessions[3]), 'Shell')
})

test('a session worktree is named only when its path and branch agree', () => {
  assert.deepEqual(worktreeTargetOf(sessions[0]), { agentId: 'm-studio', project: 'reet', repo: 'reet', run: 'a1b2c3d4e5f60718' })
  assert.equal(worktreeTargetOf(sessions[1]), null)
  assert.equal(worktreeTargetOf({ ...sessions[0], worktreeRepo: 'other' }), null)
  assert.equal(worktreeTargetOf({ ...sessions[0], worktreeBranch: 'main' }), null)
  assert.equal(worktreeTargetOf({ ...sessions[0], worktreePath: '/home/u/reet' }), null)
  assert.equal(worktreeTargetOf({ ...sessions[0], worktreePath: '/home/u/elsewhere/reet/reet/a1b2c3d4e5f60718' }), null)
})

test('session colours: the panel choice, else the project colour, and a colour filter', () => {
  const colours = { s3: 'red', s4: 'nope' }
  const withColour = [{ ...projects[0], colour: 'blue' }, projects[1]]
  assert.equal(sessionColourOf(sessions[0], colours, withColour), 'blue')
  assert.equal(sessionColourOf(sessions[2], colours, withColour), 'red')
  // An unknown stored value is no colour.
  assert.equal(sessionColourOf(sessions[3], colours, withColour), '')
  const colourOf = s => sessionColourOf(s, colours, withColour)
  assert.deepEqual(ids(filterSessions(sessions, { colour: 'blue' }, new Set(), colourOf)), ['s1', 's2'])
  assert.deepEqual(ids(filterSessions(sessions, { colour: 'red' }, new Set(), colourOf)), ['s3'])
  assert.deepEqual(ids(filterSessions(sessions, { colour: 'none' }, new Set(), colourOf)), ['s4', 's5'])
  assert.deepEqual(ids(filterSessions(sessions, { colour: 'red', state: 'running' }, new Set(), colourOf)), [])
  assert.equal(filtersOn({ colour: 'red' }), 1)
})

test('session tabs: at most eight in the order opened, the ninth drops the oldest, closing picks a neighbour', () => {
  assert.equal(MAX_TABS, 8)
  let tabs = []
  for (const id of ['a', 'b', 'c']) tabs = openTab(tabs, id)
  assert.deepEqual(tabs, ['a', 'b', 'c'])
  // Opening one already open keeps its place.
  assert.deepEqual(openTab(tabs, 'a'), ['a', 'b', 'c'])
  for (const id of ['d', 'e', 'f', 'g', 'h', 'i']) tabs = openTab(tabs, id)
  assert.deepEqual(tabs, ['b', 'c', 'd', 'e', 'f', 'g', 'h', 'i'])
  // Closing a tab that is not shown keeps the current one; closing the current one shows the tab now in its place, else the one before.
  assert.deepEqual(closeTab(['a', 'b', 'c'], 'a', 'b'), { tabs: ['b', 'c'], next: 'b' })
  assert.deepEqual(closeTab(['a', 'b', 'c'], 'b', 'b'), { tabs: ['a', 'c'], next: 'c' })
  assert.deepEqual(closeTab(['a', 'b', 'c'], 'c', 'c'), { tabs: ['a', 'b'], next: 'b' })
  assert.deepEqual(closeTab(['a'], 'a', 'a'), { tabs: [], next: '' })
})

test('session header: agent · model · started, and the decisions line', () => {
  assert.equal(startedAgo(30_000), 'started just now')
  assert.equal(startedAgo(MIN), 'started 1 minute ago')
  assert.equal(startedAgo(41 * MIN), 'started 41 minutes ago')
  assert.equal(startedAgo(2 * 60 * MIN), 'started 2 hours ago')
  assert.equal(startedAgo(60 * MIN), 'started 1 hour ago')
  assert.equal(startedAgo(3 * 24 * 60 * MIN), 'started 3 days ago')
  assert.equal(headerMeta(sessions[0], NOW - 41 * MIN, NOW), 'Claude Code · sonnet · started 41 minutes ago')
  assert.equal(headerMeta(sessions[3], NOW - 2 * MIN, NOW), 'Shell · started 2 minutes ago')
  assert.equal(headerMeta(sessions[0], NOW - 41 * MIN, NOW, 'studio'), 'Claude Code on studio · sonnet · started 41 minutes ago')
  assert.equal(headerMeta(sessions[0], undefined, NOW, 'studio'), 'Claude Code on studio · sonnet')
  assert.equal(decisionsLine({ yolo: false }), 'Asked in the terminal.')
  assert.equal(decisionsLine({}), 'Asked in the terminal.')
  assert.equal(decisionsLine({ yolo: true, structured: true }), 'YOLO: reet answers yes, this once, to each request.')
  assert.equal(decisionsLine({ yolo: true, structured: true, tool: 'claude' }), 'YOLO: reet answers yes, this once, to each request.')
  // Codex asks the person in its two other modes; in "Let Codex decide" a request it still raises is left to the person.
  assert.equal(decisionsLine({ yolo: true, structured: true, tool: 'codex' }), 'YOLO: reet answers yes, this once, when Codex asks for approval. In “Let Codex decide”, a request it raises is left to you.')
  assert.equal(decisionsLine({ yolo: true, structured: false }), 'YOLO: the agent asked not to be prompted; the launch is audited.')
  assert.equal(decisionsLine({ structured: true }), 'Asked in the chat: Allow once or Deny.')
  assert.deepEqual(continueChatLaunch({ tool: 'opencode', structured: true, acpSessionId: 'ses_1', state: 'exited', dir: '/home/u/site', projectId: 'p1', model: 'anthropic/claude-sonnet-4-5' }), { tool: 'opencode', dir: '/home/u/site', model: 'anthropic/claude-sonnet-4-5', structured: true, trust: true, resumeAcp: 'ses_1', projectId: 'p1' })
  // A Cline chat reopens through its own stored session id, and only OpenCode carries the plugin trust flag.
  assert.deepEqual(continueChatLaunch({ tool: 'cline', structured: true, acpSessionId: '1793848855723_8zvJS_cli', state: 'exited', dir: '/home/u/site' }), { tool: 'cline', structured: true, resumeAcp: '1793848855723_8zvJS_cli', dir: '/home/u/site' })
  // A Cline chat continues on the source it last ran on.
  assert.deepEqual(continueChatLaunch({ tool: 'cline', structured: true, acpSessionId: '1793848855723_8zvJS_cli', state: 'exited', dir: '/home/u/site', provider: 'openrouter' }), { tool: 'cline', structured: true, resumeAcp: '1793848855723_8zvJS_cli', dir: '/home/u/site', provider: 'openrouter' })
  // A chat switched to its TUI and ended there still continues with history.
  assert.deepEqual(continueChatLaunch({ tool: 'cline', structured: false, acpSessionId: '1764950000000_abcde_cli', state: 'exited', dir: '/home/u/reet' }), { tool: 'cline', structured: true, resumeAcp: '1764950000000_abcde_cli', dir: '/home/u/reet' })
  assert.equal(continueChatLaunch({ tool: 'gemini', structured: true, acpSessionId: 'ses_1', state: 'exited', dir: '/home/u/site' }), null)
  assert.equal(continueChatLaunch({ tool: 'opencode', structured: true, acpSessionId: 'ses_1', state: 'running', dir: '/home/u/site' }), null)
  assert.deepEqual(continueChatLaunch({ tool: 'opencode', structured: true, acpSessionId: 'ses_1', state: 'exited' }), { tool: 'opencode', structured: true, trust: true, resumeAcp: 'ses_1' })
  assert.equal(continueChatLaunch({ structured: true, state: 'exited', dir: '/home/u/site' }), null)
  assert.equal(canContinueChat({ tool: 'opencode', structured: true, acpSessionId: 'ses_1', state: 'exited', dir: '/home/u/site' }, { capabilities: { acp: true, acpHistory: true } }), true)
  assert.equal(canContinueChat({ tool: 'opencode', structured: true, acpSessionId: 'ses_1', state: 'exited', dir: '/home/u/site' }, { capabilities: { acp: true } }), false)
  assert.equal(canContinueChat({ tool: 'opencode', structured: true, acpSessionId: 'ses_1', state: 'exited', dir: '/home/u/site' }, { capabilities: {} }), false)
  for (const state of ['lost', 'ended', 'exited']) {
    const closed = { tool: 'opencode', structured: true, acpSessionId: 'ses_original', state, dir: '/home/u/site' }
    assert.equal(canContinueChat(closed, { capabilities: { acp: true, acpHistory: true } }), true)
    assert.equal(continueChatLaunch(closed).resumeAcp, 'ses_original')
    assert.equal(continueChatLaunch(closed).prompt, undefined)
    assert.equal(canContinueChat({ ...closed, acpSessionId: '' }, { capabilities: { acp: true, acpHistory: true } }), false)
    assert.equal(canContinueChat({ ...closed, tool: 'claude' }, { capabilities: { acp: true, acpHistory: true } }), false)
  }
})

test('a closed chat continues with its history in whichever pane it ended, and a terminal row resumes as before', () => {
  const chatAgents = [['opencode', 'opencode'], ['cline', 'cline'], ['codex', 'codex-acp']].map(([tool, adapter]) => ({ tool, adapter, state: 'available', history: true }))
  const withHistory = { capabilities: { acp: true, resume: true, acpAgents: chatAgents } }
  for (const tool of ['opencode', 'cline', 'codex']) {
    // Switched to its TUI and ended there: no longer structured, but it still carries the chat's conversation id.
    const ended = { tool, structured: false, acpSessionId: 'ses_1', state: 'exited', dir: '/home/u/reet', projectId: 'p-reet', model: 'm' }
    const chat = continuationFor(ended, withHistory, projects)
    assert.equal(chat?.chat, true, tool)
    assert.equal(chat.launch.structured, true, tool)
    assert.equal(chat.launch.resumeAcp, 'ses_1', tool)
    assert.equal(chat.launch.resume, undefined, tool)
    // The same row still in its chat gets the same launch.
    assert.deepEqual(continuationFor({ ...ended, structured: true }, withHistory, projects), chat, tool)
  }
  // Claude's chat has no history on this machine: its TUI row keeps the terminal resume it was always offered.
  const terminalOnly = { capabilities: { acp: true, resume: true, acpAgents: [{ tool: 'claude', adapter: 'claude-agent-acp', state: 'available', history: false }] } }
  const claude = { tool: 'claude', structured: false, acpSessionId: 'ses_2', state: 'exited', dir: '/home/u/reet', projectId: 'p-reet' }
  assert.deepEqual(continuationFor(claude, terminalOnly, projects), { launch: continueLaunch(claude, projects), chat: false })
  assert.equal(continuationFor(claude, terminalOnly, projects).launch.resume, true)
  // A plain terminal row, with no conversation id, is unchanged: the terminal resume on a machine that has it, else nothing.
  const plain = { tool: 'claude', state: 'exited', dir: '/home/u/reet', projectId: 'p-reet' }
  assert.deepEqual(continuationFor(plain, terminalOnly, projects), { launch: continueLaunch(plain, projects), chat: false })
  assert.deepEqual(continuationFor(plain, withHistory, projects), { launch: continueLaunch(plain, projects), chat: false })
  assert.equal(continuationFor(plain, { capabilities: {} }, projects), null)
  // Cline has no terminal resume, so its TUI row without chat history on the machine is offered nothing.
  assert.equal(continuationFor({ ...claude, tool: 'cline' }, terminalOnly, projects), null)
  // A row that is still a chat is never turned into a terminal resume, and a live row is never offered either.
  assert.equal(continuationFor({ ...claude, structured: true }, terminalOnly, projects), null)
  assert.equal(continuationFor({ ...claude, tool: 'opencode', state: 'running' }, withHistory, projects), null)
})

test('changed files: at most twenty paths and the total', () => {
  const paths = Array.from({ length: 25 }, (_, i) => `f${i}`)
  assert.deepEqual(changedList({ changed: 30, paths }), { shown: paths.slice(0, 20), total: 30, more: 10 })
  assert.deepEqual(changedList({ changed: 2, paths: ['a', 'b'] }), { shown: ['a', 'b'], total: 2, more: 0 })
  assert.deepEqual(changedList({ changed: 0, paths: [] }), { shown: [], total: 0, more: 0 })
})

test('AGY history continuation retains its folder acknowledgement and stored conversation', () => {
 const capabilities = { acp: true, acpAgents: [{ tool: 'antigravity', adapter: 'agy', state: 'available', history: true }] }
 for (const state of ['lost', 'ended', 'exited']) {
  const s = { tool: 'antigravity', structured: true, state, dir: '/home/u/site', projectId: 'p1', model: 'gemini-4-argon', acpSessionId: '123e4567-e89b-12d3-a456-426614174000' }
  assert.equal(canContinueChat(s, { capabilities }), true)
  assert.deepEqual(continueChatLaunch(s), { tool: 'antigravity', structured: true, trust: true, dir: s.dir, projectId: s.projectId, model: s.model, resumeAcp: s.acpSessionId })
  assert.equal(canContinueChat(s, { capabilities: { acp: true, acpHistory: true } }), false)
 }
})

test('chat descriptors override legacy flags and continuation retains the stored agent', () => {
 const s = { structured: true, tool: 'opencode', acpSessionId: 'ses_stored', state: 'exited', dir: '/home/u/site' }
 const capabilities = { acp: true, acpHistory: true, acpAgents: [] }
 assert.equal(canContinueChat(s, { capabilities }), false)
 capabilities.acpAgents = [{ tool: 'opencode', adapter: 'opencode', state: 'available', history: false }]
 assert.equal(canContinueChat(s, { capabilities }), false)
 capabilities.acpAgents[0].history = true
 assert.equal(canContinueChat(s, { capabilities }), true)
 assert.equal(continueChatLaunch({ ...s, tool: 'gemini' }), null)
 // A Cline chat continues when its own descriptor reports history.
 capabilities.acpAgents = [{ tool: 'cline', adapter: 'cline', state: 'available', history: true }]
 const cline = { ...s, tool: 'cline', acpSessionId: '1793848855723_8zvJS_cli' }
 assert.equal(canContinueChat(cline, { capabilities }), true)
 assert.deepEqual(continueChatLaunch(cline), { tool: 'cline', structured: true, resumeAcp: '1793848855723_8zvJS_cli', dir: '/home/u/site' })
 for (const state of ['missing', 'unverified', 'incompatible']) {
  capabilities.acpAgents[0].state = state
  assert.equal(canContinueChat(s, { capabilities }), false)
 }
})

test('switchModeState: the inactive TUI button, enabled or with the reason it is not', () => {
  const caps = { protocolVersion: 1, os: 'linux', osUser: 'dev', terminalEnabled: true, healthEnabled: true, readiness: 'ready', acp: true, acpHistory: true, sessionMode: true }
  const old = { ...caps, sessionMode: undefined }
  const chat = { id: 's', agentId: 'a', title: 'Chat', state: 'running', createdAt: 1, updatedAt: 1, exitCode: null, tool: 'opencode', structured: true, acpSessionId: 'ses_abc' }
  const tui = { ...chat, structured: false }
  const started = { ...chat, structured: false, acpSessionId: undefined }
  const BUSY = 'Wait for the agent to finish or answer what it is asking.'
  const NO_SESSION = 'This session started in the agent’s TUI, so a chat cannot pick up its conversation.'
  const UPDATE = 'Update reet on this machine to switch between the chat and the agent’s TUI.'
  const NOT_LIVE = 'Only a running session can switch.'
  const NO_CHAT = 'Only an agent that can run as a chat can switch between the chat and its TUI.'
  const NO_CONVERSATION = 'This session has no saved conversation yet, so it cannot move to the agent’s TUI.'
  const fresh = { ...chat, acpSessionId: undefined }
  const rows = [
    ['an idle Gaffer chat can go to the OpenCode TUI', chat, caps, false, { to: 'terminal', enabled: true, why: '' }],
    ['a reet-started chat in the OpenCode TUI can come back', tui, caps, false, { to: 'chat', enabled: true, why: '' }],
    ['a busy chat waits', chat, caps, true, { to: 'terminal', enabled: false, why: BUSY }],
    ['busy only gates a chat: the OpenCode TUI is not watched', tui, caps, true, { to: 'chat', enabled: true, why: '' }],
    ['a session started in the OpenCode TUI has no conversation to load', started, caps, false, { to: 'chat', enabled: false, why: NO_SESSION }],
    ['no session id outranks an old machine', started, old, false, { to: 'chat', enabled: false, why: NO_SESSION }],
    ['an old machine, to the OpenCode TUI', chat, old, false, { to: 'terminal', enabled: false, why: UPDATE }],
    ['an old machine, to Gaffer', tui, old, false, { to: 'chat', enabled: false, why: UPDATE }],
    ['no capabilities read yet', chat, undefined, false, { to: 'terminal', enabled: false, why: UPDATE }],
    ['a machine without chat history cannot load the conversation', tui, { ...caps, acpHistory: false }, false, { to: 'chat', enabled: false, why: UPDATE }],
    ['an ended chat', { ...chat, state: 'ended' }, caps, false, { to: 'terminal', enabled: false, why: NOT_LIVE }],
    ['an exited OpenCode TUI', { ...tui, state: 'exited', exitCode: 0 }, caps, false, { to: 'chat', enabled: false, why: NOT_LIVE }],
    ['a session still starting', { ...chat, state: 'creating' }, caps, false, { to: 'terminal', enabled: false, why: NOT_LIVE }],
    ['a session ending', { ...tui, state: 'end_requested' }, caps, true, { to: 'chat', enabled: false, why: NOT_LIVE }],
    ['a chat with no saved OpenCode conversation cannot open in the OpenCode TUI', fresh, caps, false, { to: 'terminal', enabled: false, why: NO_CONVERSATION }],
    ['an old machine outranks no saved conversation, as on the controller', fresh, old, false, { to: 'terminal', enabled: false, why: UPDATE }],
    ['no saved conversation outranks a busy chat', fresh, caps, true, { to: 'terminal', enabled: false, why: NO_CONVERSATION }],
    ...['claude', 'codex', 'cline', 'antigravity'].flatMap(tool => {
      const agents = { ...caps, sessionModeAgents: true, acpAgents: [{ tool, adapter: { claude: 'claude-agent-acp', codex: 'codex-acp', cline: 'cline', antigravity: 'agy' }[tool], state: 'available', history: true }] }
      return [
        [`a ${tool} chat can go to its TUI`, { ...chat, tool }, agents, false, { to: 'terminal', enabled: true, why: '' }],
        [`a ${tool} TUI can come back to Gaffer`, { ...tui, tool }, agents, false, { to: 'chat', enabled: true, why: '' }],
        [`a ${tool} machine without its descriptor is outdated`, { ...chat, tool }, caps, false, { to: 'terminal', enabled: false, why: UPDATE }],
        [`a ${tool} machine that predates session-mode-agents-v1 is outdated`, { ...chat, tool }, { ...agents, sessionModeAgents: undefined }, false, { to: 'terminal', enabled: false, why: UPDATE }],
      ]
    }),
    ['an agent with no Gaffer chat cannot switch', { ...started, tool: 'copilot' }, caps, false, { to: 'chat', enabled: false, why: NO_CHAT }],
    ['OpenCode among the launch tools keeps the switch', chat, { ...caps, tools: ['claude', 'opencode'] }, false, { to: 'terminal', enabled: true, why: '' }],
    ['OpenCode not a launch tool on the machine, to the OpenCode TUI', chat, { ...caps, tools: ['claude'] }, false, { to: 'terminal', enabled: false, why: UPDATE }],
    ['OpenCode not a launch tool on the machine, to Gaffer', tui, { ...caps, tools: ['claude'] }, false, { to: 'chat', enabled: false, why: UPDATE }],
    ['an empty launch tool list is a known list without OpenCode', chat, { ...caps, tools: [] }, false, { to: 'terminal', enabled: false, why: UPDATE }],
    ['a plain shell cannot switch to Gaffer', { ...started, tool: undefined }, caps, false, { to: 'chat', enabled: false, why: NO_CHAT }],
  ]
  for (const [name, s, c, busy, want] of rows) assert.deepEqual(switchModeState(s, c, busy), want, name)
})

test('switchModeState: a chat holding work its ended turn started can still switch; the dialog says what stops', () => {
  const caps = { protocolVersion: 1, os: 'linux', osUser: 'dev', terminalEnabled: true, healthEnabled: true, readiness: 'ready', acp: true, acpHistory: true, sessionMode: true }
  const chat = { id: 's', agentId: 'a', title: 'Chat', state: 'running', createdAt: 1, updatedAt: 1, exitCode: null, tool: 'opencode', structured: true, acpSessionId: 'ses_abc', attention: 'working', attentionSource: 'chat', chatStatus: 'background' }
  assert.deepEqual(switchModeState(chat, caps, false), { to: 'terminal', enabled: true, why: '' })
})

test('switchWhy: the switch always says why it cannot be used now', () => {
  const off = { to: 'terminal', enabled: false, why: 'Only a running session can switch.' }
  const on = { to: 'terminal', enabled: true, why: '' }
  assert.equal(switchWhy(on, 'OpenCode TUI', false), 'Switching to the OpenCode TUI…')
  assert.equal(switchWhy(off, 'OpenCode TUI', true), 'Switching to the OpenCode TUI…')
  assert.equal(switchWhy(on, 'Chat', false), 'Switching to the chat…')
  assert.equal(switchWhy(off, undefined, true), 'Only a running session can switch.')
  assert.equal(switchWhy(on, undefined, true), 'Another action on this session is running.')
  assert.equal(switchWhy(on, undefined, false), '')
})

test('canReattachChat only for a lost or exited OpenCode chat on a ready machine that can reattach', () => {
  const s = { state: 'lost', tool: 'opencode', structured: true, acpSessionId: 'ses_a' }
  const m = { ready: true, capabilities: { acp: true, chatReattach: true, acpAgents: [{ tool: 'opencode', adapter: 'opencode', state: 'available', history: true }] } }
  assert.equal(canReattachChat(s, m), true)
  assert.equal(canReattachChat({ ...s, state: 'exited' }, m), true)
  assert.equal(canReattachChat({ ...s, state: 'ended' }, m), false)
  assert.equal(canReattachChat({ ...s, state: 'running' }, m), false)
  assert.equal(canReattachChat({ ...s, acpSessionId: '' }, m), false)
  assert.equal(canReattachChat({ ...s, structured: false }, m), false)
  assert.equal(canReattachChat(s, { ...m, ready: false }), false)
  assert.equal(canReattachChat(s, { ...m, capabilities: { ...m.capabilities, chatReattach: undefined } }), false)
  assert.equal(canReattachChat(s, { ...m, capabilities: { ...m.capabilities, acpAgents: [{ ...m.capabilities.acpAgents[0], history: false }] } }), false)
  assert.equal(canReattachChat({ ...s, tool: 'claude' }, m), false)
  assert.equal(canReattachChat(s, undefined), false)
  // Another agent needs its own descriptor's claim (acp-agent-reattach-v1).
  const cline = { state: 'lost', tool: 'cline', structured: true, acpSessionId: '1793848855723_8zvJS_cli' }
  const clineCapabilities = { acp: true, chatReattach: true, acpAgents: [{ tool: 'cline', adapter: 'cline', state: 'available', history: true, reattach: true }] }
  assert.equal(canReattachChat(cline, { ready: true, capabilities: clineCapabilities }), true)
  assert.equal(canReattachChat(cline, { ready: true, capabilities: { ...clineCapabilities, acpAgents: [{ ...clineCapabilities.acpAgents[0], reattach: undefined }] } }), false)
  assert.equal(canReattachChat({ ...cline, acpSessionId: '' }, { ready: true, capabilities: clineCapabilities }), false)
  assert.equal(canReattachChat({ ...cline, state: 'ended' }, { ready: true, capabilities: clineCapabilities }), false)
})

test('terminalWay: open the native view, restart in the terminal, or none with the header switch\'s reason', () => {
  const to = (enabled, dest = 'terminal') => ({ to: dest, enabled, why: '' })
  assert.deepEqual(terminalWay({ available: true, pending: false, reason: '' }, to(false), true), { way: 'open', reason: '' })
  assert.deepEqual(terminalWay({ available: false, pending: false, reason: 'No native view.' }, to(true), true), { way: 'restart', reason: '' })
  assert.deepEqual(terminalWay({ available: false, pending: false, reason: 'No native view.' }, to(false), true), { way: 'none', reason: 'No native view.' })
  assert.deepEqual(terminalWay({ available: false, pending: false, reason: '' }, to(false), true), { way: 'none', reason: 'This session has no shared native terminal.' })
  assert.deepEqual(terminalWay({ available: false, pending: true, reason: '' }, to(true), true), { way: 'none', reason: 'Checking this running agent’s terminal support…' })
  assert.equal(terminalWay({ available: false, pending: false, reason: 'x' }, to(true, 'chat'), true).way, 'none')
  assert.equal(terminalWay({ available: false, pending: false, reason: 'x' }, to(true), false).way, 'none', 'a session with no chat view has nothing to restart')
})

test('chatWay: a TUI session that can switch restarts in Gaffer from the header, the mirror of terminalWay', () => {
  const to = (enabled, dest = 'chat', why = '') => ({ to: dest, enabled, why })
  assert.deepEqual(chatWay(to(false, 'terminal'), true), { way: 'open', reason: '' })
  assert.deepEqual(chatWay(to(true), false), { way: 'restart', reason: '' })
  assert.deepEqual(chatWay(to(false, 'chat', 'Only a running session can switch.'), false), { way: 'none', reason: 'Only a running session can switch.' })
  assert.deepEqual(chatWay(to(false, 'chat'), false), { way: 'none', reason: 'This terminal session has no shared conversation view.' })
  assert.equal(chatWay(to(true, 'terminal'), false).way, 'none')
})

test('a running chat can leave for its TUI though its descriptor is masked', () => {
  const chat = session('s8', 'm-studio', 'Gated', { tool: 'claude', structured: true, state: 'running', acpSessionId: 'c0ffee00-0000-4000-8000-000000000001' })
  const caps = { sessionMode: true, sessionModeAgents: true, tools: ['claude'], acpAgents: [{ tool: 'claude', state: 'unverified' }] }
  assert.equal(switchModeState(chat, caps, false).enabled, true)
})

test('continue keeps an effort beyond high for an agent that takes it', () => {
  const exited = session('s7', 'm-studio', 'Deep', { tool: 'claude', dir: '/home/u/reet', state: 'exited', exitCode: 0, effort: 'xhigh' })
  assert.equal(continueLaunch(exited, projects).effort, 'xhigh')
  assert.equal(continueLaunch({ ...exited, tool: 'opencode' }, projects).effort, undefined)
  assert.equal(continueLaunch({ ...exited, tool: 'codex' }, projects).effort, 'xhigh')
})

test('continue with history keeps the chat effort', () => {
  const closed = session('s10', 'm-studio', 'Chat', { tool: 'codex', structured: true, state: 'ended', acpSessionId: '0190a5c8-0000-7000-8000-000000000001', effort: 'high' })
  assert.equal(continueChatLaunch(closed).effort, 'high')
})

test('a model of default is labelled Agent default wherever a model is shown', () => {
  assert.equal(rowMeta({ tool: 'claude', model: 'default' }), 'Claude Code · Agent default')
  assert.equal(headerMeta({ tool: 'claude', model: 'default' }, 0, 0), 'Claude Code · Agent default · started just now')
})

const { modelLabel } = await import(models)

test('a search for agent default finds a session on the adapter default', () => {
  assert.equal(searchSessions([{ ...sessions[0], model: 'default' }], [], [], 'agent default').length, 1)
})

test('modelLabel names the adapter default and leaves other values alone', () => {
  assert.equal(modelLabel('default'), 'Agent default')
  assert.equal(modelLabel('sonnet'), 'sonnet')
  assert.equal(modelLabel(''), '')
  assert.equal(modelLabel(undefined), '')
})

test('no way of continuing a closed session on YOLO carries it: what starts is on Ask me', () => {
  const caps = { acp: true, resume: true, acpAgents: [{ tool: 'claude', adapter: 'claude-agent-acp', state: 'available', history: true }] }
  const closed = { tool: 'claude', yolo: true, state: 'exited', dir: '/home/u/reet', projectId: 'p-reet', acpSessionId: 'ses_1' }
  const launches = [
    continuationFor({ ...closed, structured: true }, { capabilities: caps }, projects),
    continuationFor({ ...closed, acpSessionId: '' }, { capabilities: caps }, projects),
    newVMContinuation({ ...closed, structured: true }, { parentId: 'h1', gone: true, origin: 'acme/site' }, { agentId: 'h1', host: 'studio', ready: true, capabilities: { vmMake: true, vmEnd: true, vmHost: {} } }),
  ]
  assert.deepEqual(launches.map(l => l?.chat), [true, false, true])
  for (const { launch } of launches) assert.equal('yolo' in launch, false)
})

test('a session that ran in a destroyed reet microVM carries on in a new one, fresh, on the branch it pushed', () => {
  const host = { agentId: 'h1', host: 'studio', ready: true, capabilities: { vmMake: true, vmEnd: true, vmHost: { signIns: [] } } }
  const vm = { agentId: 'v1', host: 'studio · reet microVM, destroyed', parentId: 'h1', gone: true, origin: 'acme/site' }
  const chat = { tool: 'claude', structured: true, acpSessionId: 'ses_1', state: 'ended', model: 'sonnet', effort: 'high', dir: '/home/ubuntu/wt', projectId: 'p-gone', worktreeBranch: 'reet/site-1' }
  const got = newVMContinuation(chat, vm, host)
  assert.deepEqual(got, { chat: true, vm: { host: 'h1', hostName: 'studio', repo: 'acme/site' }, launch: { tool: 'claude', structured: true, model: 'sonnet', effort: 'high', base: 'reet/site-1' } })
  // Nothing of the old VM's disk is asked for: no history to load, no folder, no project.
  for (const key of ['resumeAcp', 'resume', 'dir', 'projectId', 'trust', 'prompt']) assert.equal(key in got.launch, false, key)
  // A terminal session starts fresh as well, on the same branch.
  const terminal = newVMContinuation({ tool: 'codex', state: 'exited', model: 'gpt-5', dir: '/home/ubuntu/site' }, vm, host)
  assert.deepEqual(terminal, { chat: false, vm: got.vm, launch: { tool: 'codex', model: 'gpt-5' } })
  // A session that is not closed, a VM that is not destroyed, no repository, and a host that cannot make a VM: nothing offered.
  assert.equal(newVMContinuation({ ...chat, state: 'running' }, vm, host), null)
  assert.equal(newVMContinuation(chat, { ...vm, gone: false }, host), null)
  assert.equal(newVMContinuation(chat, { ...vm, origin: undefined }, host), null)
  assert.equal(newVMContinuation(chat, { ...vm, parentId: 'other' }, host), null)
  assert.equal(newVMContinuation(chat, vm, { ...host, ready: false }), null)
  assert.equal(newVMContinuation(chat, vm, { ...host, capabilities: { vmMake: true } }), null)
  assert.equal(newVMContinuation(chat, undefined, host), null)
  assert.equal(newVMContinuation({ ...chat, tool: undefined }, vm, host), null)
  // A locked host, or one with VMs off, refuses a new VM: the button is not offered for it.
  assert.equal(newVMContinuation(chat, vm, { ...host, locked: true }), null)
  assert.equal(newVMContinuation(chat, vm, { ...host, capabilities: { vmMake: true, vmEnd: true } }), null)
})

import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const asURL = source => `data:text/javascript;base64,${Buffer.from(source).toString('base64')}`
const apiURL = asURL(compile('./api.ts'))
const launch = compile('../agentLaunch.ts')
  .replace("from './catalogue'", `from '${asURL(compile('../catalogue.ts'))}'`)
  .replace("from './clineSource'", `from '${asURL(compile('../clineSource.ts'))}'`)
const api = await import(apiURL)
const { sessionMachines } = await import(asURL(compile('../vmHost.ts')))
const s = await import(asURL(compile('./starts.ts').replace("from '../agentLaunch'", `from '${asURL(launch)}'`).replace("from './api'", `from '${apiURL}'`)))

const start = (over = {}) => ({ requestId: 'r1', state: 'starting', by: 'browser', title: 'Fix it', tool: 'opencode', where: 'vm', structured: true, machine: { agentId: 'm1', host: 'studio' }, steps: [], canStop: true, canRetry: false, canCopy: false, createdAt: 1000, now: 2000, ...over })
const vm = { agentId: 'v1', host: 'quiet-fox.studio' }
const step = (name, state, over = {}) => ({ name, state, ...over })

test('the Machine step', () => {
  const fresh = start(), made = start({ vm })
  assert.equal(s.stepText(fresh, step('machine', 'waiting')), 'A new reet microVM on studio')
  assert.equal(s.stepText(fresh, step('machine', 'running', { stage: 'vm' })), 'Starting a reet microVM on studio…')
  assert.equal(s.stepText(fresh, step('machine', 'running', { stage: 'connect' })), 'Waiting for the microVM to connect…')
  assert.equal(s.stepText(fresh, step('machine', 'done')), 'A reet microVM is running on studio')
  assert.equal(s.stepText(made, step('machine', 'done')), 'quiet-fox is running on studio')
  // The microVM of a start that failed or was stopped is removed, so it is not said to run.
  for (const state of ['failed', 'stopped']) assert.equal(s.stepText(start({ vm, state }), step('machine', 'done')), 'quiet-fox started on studio')
  const machine = start({ where: 'machine' })
  assert.equal(s.stepText(machine, step('machine', 'waiting')), 'studio')
  assert.equal(s.stepText(machine, step('machine', 'running')), 'Reaching studio…')
  assert.equal(s.stepText(machine, step('machine', 'done')), 'studio is connected')
})

test('the Code step', () => {
  const github = start({ repo: 'eyupio/reet.sh', from: 'github' })
  assert.equal(s.stepText(github, step('code', 'waiting')), 'Clone eyupio/reet.sh')
  assert.equal(s.stepText(github, step('code', 'running', { stage: 'clone' })), 'Cloning eyupio/reet.sh from GitHub…')
  assert.equal(s.stepText(github, step('code', 'done')), 'eyupio/reet.sh is cloned')
  const copy = start({ from: 'folder' })
  assert.equal(s.stepText(copy, step('code', 'waiting'), 'site'), 'Copy site')
  assert.equal(s.stepText(copy, step('code', 'waiting')), 'Copy the folder')
  assert.equal(s.stepText(copy, step('code', 'running', { stage: 'clone' }), 'site'), 'Copying site…')
  assert.equal(s.stepText(copy, step('code', 'running')), 'Copying the folder…')
  assert.equal(s.stepText(copy, step('code', 'done'), 'site'), 'site is copied')
  assert.equal(s.stepText(copy, step('code', 'done')), 'The folder is copied')
  const there = start({ where: 'machine' })
  assert.equal(s.stepText(there, step('code', 'waiting'), 'site'), 'Open site')
  assert.equal(s.stepText(there, step('code', 'waiting')), 'Open the folder')
  assert.equal(s.stepText(there, step('code', 'running', { stage: 'worktree' }), 'site'), 'Making a worktree…')
  assert.equal(s.stepText(there, step('code', 'running', { stage: 'resolving' }), 'site'), 'Opening site…')
  assert.equal(s.stepText(there, step('code', 'running')), 'Opening the folder…')
  assert.equal(s.stepText(there, step('code', 'done'), 'site'), 'site is ready')
  assert.equal(s.stepText(there, step('code', 'done')), 'The folder is ready')
})

test('the Skills and Agent steps, a shell, and a step that failed or asks', () => {
  const one = start(), told = start({ launch: { prompt: 'Fix it' } })
  assert.equal(s.stepText(one, step('skills', 'waiting')), 'Fetch your skills')
  assert.equal(s.stepText(one, step('skills', 'running')), 'Fetching your skills…')
  assert.equal(s.stepText(one, step('skills', 'done')), 'Your skills are there')
  assert.equal(s.stepText(one, step('skills', 'skipped')), 'Started without your skills')
  assert.equal(s.stepText(told, step('agent', 'waiting')), 'Start OpenCode and send your prompt')
  assert.equal(s.stepText(one, step('agent', 'waiting')), 'Start OpenCode')
  assert.equal(s.stepText(one, step('agent', 'running', { stage: 'confirming' })), 'Waiting for OpenCode to answer…')
  assert.equal(s.stepText(one, step('agent', 'running', { stage: 'starting' })), 'Starting OpenCode…')
  assert.equal(s.stepText(one, step('agent', 'done')), 'OpenCode is running')
  const shell = start({ tool: '' })
  assert.equal(s.stepText(shell, step('shell', 'waiting')), 'Start the terminal')
  assert.equal(s.stepText(shell, step('shell', 'running')), 'Starting the terminal…')
  assert.equal(s.stepText(shell, step('shell', 'done')), 'The terminal is running')
  assert.equal(s.stepText(start({ sentence: 'No room.' }), step('code', 'failed')), 'No room.')
  assert.equal(s.stepText(start({ pause: { kind: 'yolo', sentence: 'No YOLO here.', until: 1 } }), step('agent', 'paused')), 'No YOLO here.')
  assert.equal(s.stepText(start({ sentence: 'The clone stays.' }), step('agent', 'stopped')), 'Start OpenCode')
})

test('heading, pill and sidebar line', () => {
  const ready = start({ state: 'started', endedAt: 73_000, steps: [step('machine', 'done'), step('code', 'done'), step('skills', 'done'), step('agent', 'done')], vm })
  const words = [
    [start(), 'Getting OpenCode ready', 'Starting'],
    [start({ state: 'paused' }), 'Getting OpenCode ready', 'Needs an answer'],
    [start({ state: 'stopping' }), 'Stopping…', 'Stopping'],
    [start({ state: 'failed' }), 'OpenCode did not start', 'Not started'],
    [start({ state: 'stopped' }), 'Stopped before OpenCode started', 'Stopped'],
    [ready, 'Ready in 1 min 12 s. microVM, code, skills and OpenCode.', 'Starting'],
  ]
  for (const [one, heading, pill] of words) {
    assert.equal(s.startHeading(one), heading)
    assert.equal(s.startWord(one), pill)
  }
  assert.equal(s.startHeading(start({ state: 'failed', uncertain: true })), 'reet does not know whether OpenCode started')
  assert.equal(s.startHeading(start({ state: 'failed', tool: '' })), 'The terminal did not start')
  assert.equal(s.startWord(start({ state: 'failed', uncertain: true })), 'May have started')
  assert.equal(s.startLine(start({ state: 'failed', uncertain: true })), 'May have started')

  const running = (name, over) => start({ ...over, steps: [step(name, 'running')] })
  assert.equal(s.startLine(running('machine')), 'Starting · microVM')
  assert.equal(s.startLine(running('machine', { where: 'machine' })), 'Starting · machine')
  assert.equal(s.startLine(running('code', { repo: 'a/b' })), 'Starting · cloning')
  assert.equal(s.startLine(running('code', { from: 'folder' })), 'Starting · copying')
  assert.equal(s.startLine(running('code')), 'Starting · code')
  assert.equal(s.startLine(running('skills')), 'Starting · skills')
  assert.equal(s.startLine(running('agent')), 'Starting · agent')
  assert.equal(s.startLine(running('shell', { tool: '' })), 'Starting · terminal')
  assert.equal(s.startLine(start({ state: 'paused' })), 'Needs an answer')
  assert.equal(s.startLine(start({ state: 'stopping' })), 'Stopping')
  assert.equal(s.startLine(start({ state: 'failed' })), 'Not started')
  assert.equal(s.startLine(start({ state: 'stopped' })), '')
  assert.equal(s.startLine(ready), 'Starting')
})

test('times', () => {
  assert.equal(s.clock(27_400), '0:27')
  assert.equal(s.clock(3_909_000), '1:05:09')
  assert.equal(s.clock(-5000), '0:00')
  assert.equal(s.took(21_900), '21 s')
  assert.equal(s.took(72_000), '1 min 12 s')
  assert.equal(s.took(3_840_000), '1 h 4 min')
  assert.equal(s.stepTime(step('code', 'waiting'), 9000), '')
  assert.equal(s.stepTime(step('code', 'done', { began: 1000, ended: 22_000 }), 99_000), '21 s')
  assert.equal(s.stepTime(step('code', 'running', { began: 1000 }), 28_400), '0:27')
})

test('the ready line names what was made', () => {
  const done = steps => start({ state: 'started', where: 'machine', endedAt: 22_000, steps })
  assert.equal(s.readyLine(done([step('machine', 'done'), step('code', 'done'), step('agent', 'done')])), 'Ready in 21 s. Code and OpenCode.')
  assert.equal(s.readyLine(done([step('machine', 'done'), step('skills', 'skipped'), step('agent', 'done')])), 'Ready in 21 s. OpenCode.')
})

test('the ready line of a plain terminal', () => {
  const shell = over => start({ state: 'started', tool: '', ...over })
  const line = (where, names, ms) => s.readyLine(shell({ where, steps: names.map(name => step(name, 'done')), endedAt: 1000 + ms }))
  assert.equal(line('machine', ['machine', 'shell'], 1000), 'Ready in 1 s. The terminal.')
  assert.equal(line('machine', ['machine', 'code', 'shell'], 1000), 'Ready in 1 s. Code and the terminal.')
  assert.equal(line('vm', ['machine', 'code', 'shell'], 48000), 'Ready in 48 s. microVM, code and the terminal.')
})

test('whether the steps stay over what opened', () => {
  const shows = (where, names, over) => s.showsSteps(start({ state: 'started', tool: '', structured: false, where, steps: names.map(name => step(name, 'done')), ...over }))
  assert.equal(shows('vm', ['machine', 'shell']), true)
  assert.equal(shows('machine', ['machine', 'code', 'shell']), true)
  assert.equal(shows('machine', ['machine', 'shell']), false)
  assert.equal(shows('vm', ['machine', 'code', 'skills', 'agent'], { tool: 'claude' }), true)
  assert.equal(shows('vm', ['machine', 'code', 'skills', 'agent'], { tool: 'claude', structured: true }), false)
})

test('what can be done with a start', () => {
  const actions = over => s.startActions(start({ canStop: false, ...over }))
  const failed = over => actions({ state: 'failed', canRetry: true, ...over })
  assert.deepEqual(actions({ canStop: true }), ['stop'])
  assert.deepEqual(actions({}), [])
  assert.deepEqual(actions({ state: 'paused', canStop: true, pause: { kind: 'skills' } }), ['answer', 'stop'])
  assert.deepEqual(failed({ canCopy: true }), ['retry', 'copy', 'change', 'dismiss'])
  assert.deepEqual(failed({ uncertain: true }), ['retry', 'sessions', 'dismiss'])
  assert.deepEqual(failed({ uncertain: true, canRetry: false }), ['sessions', 'dismiss'])
  for (const code of ['project_exists', 'tool_not_installed', 'acp_trust_required', 'prompt_too_long', 'yolo_not_allowed', 'yolo_refused', 'project_no_yolo', 'tool_unavailable', 'no_chat_for_tool', 'launch_option_unsupported', 'launch_option_needs_update']) {
    assert.deepEqual(failed({ code }), ['change', 'dismiss'], code)
  }
  assert.deepEqual(failed({ code: 'project_no_yolo_unread' }), ['retry', 'change', 'dismiss'])
  assert.deepEqual(failed({ canRetry: false }), ['change', 'dismiss'])
  assert.deepEqual(actions({ state: 'failed', by: 'mcp' }), ['dismiss'])
  assert.deepEqual(actions({ state: 'stopped' }), ['change', 'dismiss'])
  assert.deepEqual(actions({ state: 'stopped', by: 'machine' }), ['dismiss'])
  assert.deepEqual(actions({ state: 'started' }), [])
  assert.deepEqual(actions({ state: 'stopping' }), [])
  // Its session turned out to run: another setup would make a second agent, and only an uncertain one finds it by Try again.
  const runs = over => s.startActions(start({ state: 'failed', canRetry: true, canStop: false, ...over }), true)
  assert.deepEqual(runs({ uncertain: true }), ['open', 'retry', 'dismiss'])
  assert.deepEqual(runs({ uncertain: true, canRetry: false }), ['open', 'dismiss'])
  assert.deepEqual(runs({}), ['open', 'dismiss'])
  assert.deepEqual(runs({ by: 'mcp' }), ['open', 'dismiss'])
})

test('whether the session that a failed start names runs', () => {
  const failed = start({ state: 'failed', session: { id: 's1' } }), runs = state => s.sessionRuns(failed, state ? [{ id: 's1', state }] : [])
  assert.deepEqual(['', 'creating', 'lost', 'running', 'end_requested', 'exited'].map(runs), [false, false, false, true, true, true])
  assert.equal(s.sessionRuns(start({ state: 'failed' }), [{ id: 's1', state: 'running' }]), false)
})

test('writing to a start', () => {
  const said = over => s.messageNote(start(over))
  assert.equal(said({ launch: { yolo: true } }), 'Approvals: YOLO · queued until it starts')
  assert.equal(said({ state: 'paused', launch: { yolo: false } }), 'Approvals: Ask me · queued until it starts')
  assert.equal(said({ state: 'failed', canRetry: true }), 'Off until you try again.')
  assert.equal(said({ state: 'failed', canRetry: true, code: 'tool_not_installed' }), 'Nothing more can be sent to this start.') // it has no Try again
  for (const state of ['failed', 'stopping', 'stopped']) assert.equal(said({ state }), 'Nothing more can be sent to this start.')
  const takes = state => s.takesMessages(start({ state }))
  assert.deepEqual(['starting', 'paused', 'started', 'stopping', 'failed', 'stopped'].map(takes), [true, true, true, false, false, false])
})

test('the messages that did not reach the agent', () => {
  const lost = n => s.lostLine(start(), n)
  assert.equal(lost(1), '1 message did not reach OpenCode.')
  assert.equal(lost(2), '2 messages did not reach OpenCode.')
})

test('a start and its session are one row', () => {
  const session = id => ({ id, state: 'creating' })
  const starts = ['starting', 'failed', 'started', 'stopped'].map(state => start({ requestId: state, state, session: { id: `s-${state}` } }))
  const rows = s.startRows(starts, [session('s-starting'), session('s-failed'), session('s-started'), session('other')])
  assert.deepEqual(rows.starts.map(one => one.requestId), ['starting', 'failed'])
  assert.deepEqual(rows.sessions.map(one => one.id), ['s-started', 'other'])
  // A started one keeps its row until its session is listed.
  assert.deepEqual(s.startRows([starts[2]], [session('other')]).starts.map(one => [one.requestId, one.state]), [['started', 'starting']])
  // A listing takes ten seconds at the most, so a session that is not in one so long after its start was ended has gone.
  assert.deepEqual(s.startRows([{ ...starts[2], endedAt: 1000, now: 11_001 }], []).starts, [])
  assert.equal(s.startRows([{ ...starts[2], endedAt: 1000, now: 11_000 }], []).starts.length, 1)
  // A failed one, certain or not, gives way to a session that did begin; a lost one may still come back.
  for (const uncertain of [true, undefined]) {
    const over = start({ state: 'failed', uncertain, session: { id: 's1' } })
    for (const state of ['creating', 'lost']) assert.deepEqual(s.startRows([over], [{ id: 's1', state }]), { starts: [over], sessions: [] }, `${uncertain} ${state}`)
    for (const state of ['running', 'end_requested', 'exited']) assert.deepEqual(s.startRows([over], [{ id: 's1', state }]), { starts: [], sessions: [{ id: 's1', state }] }, `${uncertain} ${state}`)
  }
  const alone = start({ state: 'failed' })
  assert.deepEqual(s.startRows([alone], [{ id: 's1', state: 'running' }]), { starts: [alone], sessions: [{ id: 's1', state: 'running' }] })
})

test('what the project of a start is called', () => {
  const projects = [{ id: 'p1', name: 'Importer' }, { id: 'p9', name: 'Its own' }], launch = { projectId: 'p1' }
  assert.equal(s.projectName(start({ projectId: 'p9', askedProjectId: 'p1' }), projects), 'Its own')
  assert.equal(s.projectName(start({ askedProjectId: 'p1', repo: 'acme/site' }), projects), 'Importer')
  // Its own is there and is not listed yet.
  assert.equal(s.projectName(start({ projectId: 'p5', launch }), projects), 'Importer')
  assert.equal(s.projectName(start({ projectId: 'p5', repo: 'acme/site' }), projects), 'site')
  assert.equal(s.projectName(start({ repo: 'acme/site' }), undefined), 'site')
  assert.equal(s.projectName(start(), projects), '')
})

test('what is written to a start', () => {
  const message = { id: 'm1', text: 'Hello' }, lost = { text: ' Hello ', problem: 'Lost', message, unsure: true }
  assert.deepEqual([s.sentAs(lost), s.sentAs({ ...lost, text: 'Hello there' }), s.sentAs({ text: '', problem: '' })], ['m1', undefined, undefined])
  // The start has the message: what was typed since stays.
  const after = text => { const writing = { ...lost, text }; s.reached(writing); return [writing.text, s.sentAs(writing), writing.problem, writing.unsure] }
  assert.deepEqual([after(' Hello '), after('Hello there')], [['', undefined, '', false], ['Hello there', undefined, '', false]])
  assert.deepEqual([s.addedTo('A draft', 'Hello'), s.addedTo('', 'Hello'), s.addedTo('A draft', '')], ['A draft\n\nHello', 'Hello', 'A draft'])
})

test('a start that the server let go of', () => {
  const minute = 60000
  const said = (one, ago = 1000) => { const last = s.letGo(one, ago); return [s.startWord(last), s.startTone(last), last.code] }
  assert.deepEqual(said(start()), ['Not started', 'failed', 'start_restarted'])
  assert.deepEqual(said(start({ session: { id: 's1' } })), ['May have started', 'failed', undefined])
  // Last seen a minute ago or more, it may have begun its session since.
  assert.deepEqual(said(start(), minute - 1), ['Not started', 'failed', 'start_restarted'])
  assert.deepEqual(said(start(), minute), ['May have started', 'failed', undefined])
  const over = start({ state: 'failed', endedAt: 3, code: 'invalid_repo' })
  assert.equal(s.letGo(over, 2 * minute), over)
})

test('the newer view of a start', () => {
  const read = start({ now: 5, launch: { prompt: 'Fix it' }, images: [1], askedImages: 2, askedDir: '/home/dev/site', messages: [3] }), { launch, images, askedImages, askedDir, messages, ...brief } = read
  assert.equal(s.newerView(undefined, brief), brief)
  assert.deepEqual(s.newerView(read, { ...brief, now: 6, state: 'stopping' }), { ...read, now: 6, state: 'stopping' })
  assert.equal(s.newerView(read, { ...brief, now: 4 }), read)
  // A read that comes after a newer listing still has what the start was asked with.
  assert.deepEqual(s.newerView({ ...brief, now: 6 }, read), { ...read, now: 6 })
})

test('the stand-in session', () => {
  const stand = s.standIn(start({ vm, projectId: 'p1' }))
  assert.equal(stand.id, 'start:r1')
  assert.equal(stand.state, 'creating')
  assert.equal(stand.agentId, 'v1')
  assert.equal(stand.title, 'Fix it')
  assert.equal(s.standIn(start({ where: 'machine' })).agentId, 'm1')
})

test('the machine of a start has one name, before its microVM is made and after', () => {
  const named = starts => sessionMachines([{ agentId: 'm1', host: 'studio' }], s.startVMs(starts), starts.map(s.standIn)).slice(1)
  assert.deepEqual(named([start()]).map(one => [one.agentId, one.host]), [['start:r1', 'studio · reet microVM']])
  assert.deepEqual(named([start({ vm })]).map(one => [one.agentId, one.host]), [['v1', 'studio · reet microVM']])
  assert.deepEqual(named([start({ where: 'machine' })]), [])
})

test('why a start was refused', () => {
  const refused = (status, code, message) => s.startRefusal(new api.TerminalError(status, message, code))
  assert.equal(refused(429, 'start_limit', 'Too many starts.'), 'Too many starts.')
  assert.equal(refused(503, 'server_closing', 'reet is closing.'), 'reet is closing.')
  assert.equal(refused(409, 'project_limit', 'You have 100 projects.'), 'You have 100 projects.')
  assert.equal(refused(409, 'other_code', 'This project has other code by now.'), 'This project has other code by now.')
  assert.equal(refused(409, 'project_no_yolo', 'Site does not allow YOLO.'), 'Site does not allow YOLO.')
  assert.equal(refused(503, 'project_no_yolo_unread', 'Not read. Try again.'), 'Not read. Try again.')
  assert.equal(refused(409, 'project_variables', "studio's reet is too old."), "studio's reet is too old.")
  assert.equal(refused(409, 'launch_unsupported', 'raw'), 'Update reet on that machine to start agents.')
  assert.equal(refused(401, 'start_limit', 'raw'), "You've been signed out. Sign in again to continue.")
  assert.equal(refused(403, undefined, 'terminal access requires an active browser session'), 'Terminal access requires an active browser session.')
  assert.equal(refused(403, undefined, 'remote terminals are disabled by the server; monitoring and local shells remain available'), 'Browser terminals are switched off on this server.')
  assert.equal(s.startRefusal(new TypeError('failed to fetch')), "That didn't reach reet. Check your connection, then try again.")
})

test('what a plain terminal is asked for', () => {
  const project = { id: 'p1', name: 'site', host: 'm1', dir: '/work/site' }
  const form = over => ({ agentId: 'm1', title: 'Terminal', dir: '', project: undefined, vm: false, from: 'github', ...over })
  const asked = over => s.terminalAsk(form(over), 'r1'), base = { agentId: 'm1', requestId: 'r1', title: 'Terminal' }
  assert.deepEqual(asked(), { ...base, where: 'machine' })
  assert.deepEqual(asked({ dir: ' /srv/app ' }), { ...base, where: 'machine', dir: '/srv/app' })
  assert.deepEqual(asked({ dir: '/work/site', project }), { ...base, where: 'machine', dir: '/work/site', projectId: 'p1' })
  assert.deepEqual(asked({ dir: '/work/site', project, vm: true, from: 'folder' }), { ...base, where: 'vm', projectId: 'p1', from: 'folder' })
  assert.deepEqual(asked({ vm: true }), { ...base, where: 'vm', empty: true })
  // In the microVM that a start before left, whose project says what its folder is there: that of the code, or its home.
  const kept = dir => ({ agentId: 'v1', project: { id: 'p9', name: 'site', host: 'v1', dir } })
  assert.deepEqual(asked({ title: 'Logs', dir: '/work/site', project, vm: true, kept: kept('/home/ubuntu/reet/repos/acme/site') }),
    { ...base, title: 'Logs', agentId: 'v1', where: 'machine', projectId: 'p9', dir: '/home/ubuntu/reet/repos/acme/site' })
  assert.deepEqual(asked({ vm: true, kept: kept('/home/ubuntu') }), { ...base, agentId: 'v1', where: 'machine', projectId: 'p9', dir: '/home/ubuntu' })
})

test('whether the microVM that a start left is there', () => {
  const gone = (status, code) => s.keptGone(new api.TerminalError(status, 'raw', code))
  for (const [status, code] of [[409, 'vm_destroyed'], [404, 'project_not_found'], [422, 'project_folder_mismatch'], [422, 'project_machine_mismatch']]) assert.equal(gone(status, code), true, code)
  // A proxy's 404 says nothing of it, nor does an answer that was lost.
  assert.deepEqual([gone(404), gone(409, 'machine_offline'), s.keptGone(new TypeError('failed to fetch'))], [false, false, false])
})

test('whether the server decided', () => {
  const decided = (status, code) => s.definite(new api.TerminalError(status, 'raw', code))
  assert.deepEqual([decided(409, 'machine_offline'), decided(403), decided(503, 'server_closing'), decided(503), s.definite(new TypeError('failed to fetch'))], [true, true, true, false, false])
})

test('what a terminal’s post that did not come back with a start means', () => {
  const failed = (status, code, again = false) => s.terminalFailure(new api.TerminalError(status, 'raw', code), again)
  assert.deepEqual(failed(409, 'machine_offline'), { lost: false, say: s.startRefusal(new api.TerminalError(409, 'raw', 'machine_offline')) })
  assert.equal(failed(403).lost, false)
  assert.equal(failed(409, 'machine_offline', true).lost, false)
  // A proxy's answer says nothing of the start; nor does one without a code where the same start was asked for before.
  for (const it of [failed(502), failed(404, undefined, true), s.terminalFailure(new TypeError('failed to fetch'), false)]) assert.deepEqual(it, { lost: true, say: s.LOST_TERMINAL })
})

// fetchReplying stubs fetch with one answer and records every request.
function fetchReplying(status, body) {
  const calls = []
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init, headers: new Headers(init.headers) })
    return new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  }
  return calls
}

test('the listing carries starts, from a server that has them', async () => {
  let calls = fetchReplying(200, { sessions: [1], starts: [2] })
  assert.deepEqual(await api.terminalInventory(undefined, 'a b'), { sessions: [1], starts: [2] })
  assert.equal(calls[0].url, '/api/v2/terminal/sessions?session=a%20b')
  fetchReplying(200, { sessions: [1] })
  assert.deepEqual(await api.terminalInventory(), { sessions: [1], starts: [] })
  assert.deepEqual(await api.terminalSessions(), [1])
})

test('the calls of a start', async () => {
  let calls = fetchReplying(202, {})
  await api.postStart({ agentId: 'm1', requestId: 'r1', title: 'T', where: 'vm', repo: 'a/b', from: 'github', images: 2, tool: 'claude', prompt: 'two words', dir: '', yolo: false, structured: true })
  assert.equal(calls[0].url, '/api/v2/terminal/starts')
  assert.deepEqual(JSON.parse(calls[0].init.body), { agentId: 'm1', requestId: 'r1', title: 'T', cols: 100, rows: 30, tool: 'claude', prompt: 'two words', structured: true, where: 'vm', repo: 'a/b', from: 'github', images: 2 })
  // `empty` goes only when it is so.
  for (const empty of [true, false]) {
    calls = fetchReplying(202, {})
    await api.postStart({ agentId: 'm1', requestId: 'r1', title: 'T', where: 'vm', empty })
    assert.equal(JSON.parse(calls[0].init.body).empty, empty || undefined)
  }
  const sent = async (run, method, path, body) => {
    calls = fetchReplying(200, {})
    await run()
    assert.equal(calls[0].url, `/api/v2/terminal/starts/${path}`)
    assert.equal(calls[0].init.method, method)
    assert.deepEqual(calls[0].init.body && JSON.parse(calls[0].init.body), body)
    assert.equal(calls[0].init.credentials, 'same-origin')
  }
  await sent(() => api.readStart('r1'), undefined, 'r1', undefined)
  // The server takes only a JSON POST, even with nothing in it.
  await sent(() => api.stopStart('r1'), 'POST', 'r1/stop', {})
  await sent(() => api.answerStart('r1', 'yolo'), 'POST', 'r1/answer', { pause: 'yolo' })
  await sent(() => api.retryStart('r1', 'r2'), 'POST', 'r1/retry', { requestId: 'r2' })
  await sent(() => api.retryStart('r1', 'r2', 'folder'), 'POST', 'r1/retry', { requestId: 'r2', from: 'folder' })
  await sent(() => api.dismissStart('r1'), 'POST', 'r1/dismiss', {})
  await sent(() => api.messageStart('r1', 'm1', 'hello'), 'POST', 'r1/messages', { id: 'm1', text: 'hello' })
})

test("a start's pictures go and come as bytes", async () => {
  const image = new Blob(['png'], { type: 'image/png' })
  let calls = fetchReplying(204)
  await api.putStartImage('r1', 0, image)
  assert.equal(calls[0].url, '/api/v2/terminal/starts/r1/images/0')
  assert.equal(calls[0].init.method, 'PUT')
  assert.equal(calls[0].init.body, image)
  assert.equal(calls[0].headers.get('Content-Type'), 'image/png')
  fetchReplying(429, { error: 'Two images are already uploading.', code: 'upload_busy' })
  await assert.rejects(api.putStartImage('r1', 1, image), e => e instanceof api.TerminalError && e.code === 'upload_busy' && e.status === 429)
  calls = fetchReplying(200, 'bytes')
  assert.equal(await (await api.startImage('r1', 3)).text(), '"bytes"')
  assert.equal(calls[0].url, '/api/v2/terminal/starts/r1/images/3')
})

test('the form that a start was asked with', () => {
  // As the server holds it: every key is there, empty when it was not set.
  const none = { agentId: 'm1', requestId: 'r1', title: 'Fix it', cols: 100, rows: 30, tool: 'opencode', base: '', pullLatest: null, effort: '', provider: '', yolo: false, resume: false, model: '', dir: '', prompt: 'Fix it', worktree: '', project: '', projectId: '', structured: true, trust: false, resumeAcp: '', titleOrigin: 'prompt', deskPane: '', with: null }
  const blank = { title: 'Fix it', agentId: 'm1', projectId: '', repo: '', dir: '', inVM: false, from: undefined, keptVM: undefined, tool: 'opencode', structured: true, model: '', effort: '', provider: '', pullLatest: undefined, with: [], prompt: 'Fix it', yolo: false, trust: false }
  const failed = (launch, over) => start({ state: 'failed', ...over, launch: { ...none, ...launch } })
  const asked = [
    ['a saved project in a new microVM', failed({ projectId: 'p1', tool: 'claude', structured: false, model: 'opus', effort: 'high', base: 'develop', pullLatest: true, yolo: true }, { from: 'github', repo: 'acme/site', askedProjectId: 'p1', askedDir: '/home/dev/site' }),
      { projectId: 'p1', repo: 'acme/site', dir: '/home/dev/site', inVM: true, from: 'github', tool: 'claude', structured: false, model: 'opus', effort: 'high', pullLatest: true, yolo: true }],
    ['a copy of its folder', failed({ projectId: 'p1' }, { from: 'folder', askedProjectId: 'p1', askedDir: '/home/dev/site' }), { projectId: 'p1', dir: '/home/dev/site', inVM: true, from: 'folder' }],
    ['a copy that an older server held', failed({ projectId: 'p1' }, { from: 'folder', askedProjectId: 'p1' }), { projectId: 'p1', inVM: true, from: 'folder' }],
    ['a repository in a microVM', failed({ trust: true, yolo: true }, { from: 'github', repo: 'acme/site' }), { repo: 'acme/site', inVM: true, from: 'github', trust: true, yolo: true }],
    ['a repository on the machine', failed({ trust: true }, { where: 'machine', from: 'github', repo: 'acme/site' }), { repo: 'acme/site', from: 'github', trust: true }],
    ['a folder', failed({ dir: '/home/dev/scratch', pullLatest: false }, { where: 'machine' }), { dir: '/home/dev/scratch', pullLatest: false }],
    ['one whose code reached its microVM', failed({ projectId: 'p1' }, { from: 'github', repo: 'acme/site', vm, projectId: 'p9' }),
      { projectId: 'p1', repo: 'acme/site', inVM: true, from: 'github', keptVM: { ...vm, projectId: 'p9' } }],
    ['a repository that did', failed({}, { from: 'github', repo: 'acme/site', vm, projectId: 'p9' }), { repo: 'acme/site', inVM: true, from: 'github', keptVM: { ...vm, projectId: 'p9' } }],
    ['one whose code did not', failed({ projectId: 'p1' }, { from: 'github', repo: 'acme/site', vm, askedProjectId: 'p1' }), { projectId: 'p1', repo: 'acme/site', inVM: true, from: 'github' }],
    ['a Cline source', failed({ tool: 'cline', dir: '/home/dev/site', projectId: 'p1', provider: 'cline-pass' }, { tool: 'cline', where: 'machine', projectId: 'p1' }),
      { tool: 'cline', dir: '/home/dev/site', projectId: 'p1', provider: 'cline-pass' }],
    ['linked projects', failed({ tool: 'claude', structured: false, dir: '/home/dev/site', projectId: 'p1', with: [{ projectId: 'p2', label: 'reference' }, { projectId: 'p3', label: 'change' }] }, { where: 'machine', projectId: 'p1' }),
      { tool: 'claude', structured: false, dir: '/home/dev/site', projectId: 'p1', with: [{ projectId: 'p2', label: 'reference' }, { projectId: 'p3', label: 'change' }] }],
  ]
  for (const [name, one, form] of asked) assert.deepEqual(s.formOf(one), { ...blank, ...form }, name)
  // Let go of before it was read whole: what its row said of it is all there is.
  assert.deepEqual(s.formOf(start({ from: 'github', repo: 'acme/site' })), { ...blank, repo: 'acme/site', inVM: true, from: 'github', prompt: '' })
  // A name that the form gives by itself for that folder was not typed.
  const named = (title, over, launch) => s.formOf(failed({ tool: '', prompt: '', structured: false, ...launch }, { title, tool: '', structured: false, ...over })).title
  const there = { where: 'machine' }, inSite = { dir: '/work/site' }, inVM = { askedDir: '/work/site', askedProjectId: 'p1' }
  assert.deepEqual([named('Release notes', there, inSite), named('Terminal · site', there, inSite), named('Terminal · site', inVM), named('Terminal', {}), named('Terminal', there)], ['Release notes', '', '', '', ''])
  assert.equal(named('Terminal · docs', there, inSite), 'Terminal · docs')
})

test('a start that is read whole again says itself what it still has', () => {
  const images = [{ mime: 'image/png', size: 68 }], launch = { prompt: 'Fix it' }
  const before = start({ launch, images, askedImages: 1, now: 1 }), after = start({ state: 'stopped', launch, askedImages: 1, now: 2 })
  assert.equal(s.newerView(before, after), after)
  // Its row does not say, so what was read stays.
  const row = s.newerView(before, start({ state: 'stopped', now: 2 }))
  assert.deepEqual([row.images, row.askedImages], [images, 1])
})

test('an id and an address', () => {
  assert.match(api.newStartId(), /^[0-9a-f]{32}$/)
  assert.notEqual(api.newStartId(), api.newStartId())
  assert.equal(api.startHref(start()), '/sessions?view=terminal&agent=m1&start=r1')
})

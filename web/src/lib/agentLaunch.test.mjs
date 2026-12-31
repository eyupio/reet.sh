import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
}).outputText
const asURL = text => `data:text/javascript;base64,${Buffer.from(text).toString('base64')}`
const source = compile('./agentLaunch.ts')
  .replace("from './catalogue'", `from '${asURL(compile('./catalogue.ts'))}'`)
  .replace("from './clineSource'", `from '${asURL(compile('./clineSource.ts'))}'`)
const m = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)
const { cleanModel, validateDir, MAX_PROMPT_BYTES, modelSuggestions, validateModel, validatePrompt, folderChoices, startPlan, keptLine, refusalText, titleFor, promptTitle, titleOriginFor, notStartedText, holdEffort } = m
// The controller's cases (internal/terminalproto/testdata/autotitle.json): the same file drives its Go tests, so the
// name the dialog suggests is the name the controller would give.
const autoTitles = JSON.parse(readFileSync(new URL('../../../internal/terminalproto/testdata/autotitle.json', import.meta.url), 'utf8'))

test('model suggestions are short hints', () => {
  assert.deepEqual(modelSuggestions('claude'), ['sonnet', 'opus', 'haiku', 'fable'])
  assert.deepEqual(modelSuggestions('codex'), ['gpt-5-codex'])
  assert.deepEqual(modelSuggestions('opencode'), [])
  assert.deepEqual(modelSuggestions('nope'), [])
  for (const id of ['claude', 'codex', 'opencode']) for (const s of modelSuggestions(id)) assert.equal(validateModel(s), null)
})

test('model rule', () => {
  assert.equal(validateModel(''), null)
  assert.equal(validateModel('  '), null)
  assert.equal(validateModel('claude-opus-4.1'), null)
  assert.equal(validateModel('a/b:c@d+e_f-g'), null)
  assert.equal(validateModel('a'.repeat(100)), null)
  const bad = 'That model name isn\'t one reet can pass on. Use letters, digits and . _ : / @ + -, up to 100 characters, starting with a letter or digit.'
  assert.equal(validateModel('a'.repeat(101)), bad)
  assert.equal(validateModel('-x'), bad)
  assert.equal(validateModel('a b'), bad)
  assert.equal(validateModel('é'), bad)
  assert.equal(validateModel('a\nb'), bad)
})

test('prompt rule', () => {
  assert.equal(validatePrompt('claude', ''), null)
  assert.equal(validatePrompt('claude', 'fix the build'), null)
  assert.equal(validatePrompt('claude', 'fix\nthe build'), null)
  assert.equal(validatePrompt('claude', 'fix it;'), null)
  assert.equal(validatePrompt('opencode', 'purge'), null)
  assert.equal(validatePrompt('opencode', 'purge'), null)
  const two = 'Write the opening prompt as at least two words.'
  assert.equal(validatePrompt('claude', 'purge'), two)
  assert.equal(validatePrompt('codex', 'update'), two)
  assert.equal(MAX_PROMPT_BYTES, 8000)
  const long = 'That prompt is too long. Use at most 8,000 bytes; accented letters and emoji take more than one.'
  assert.equal(validatePrompt('claude', 'a '.repeat(4000)), null)
  assert.equal(validatePrompt('claude', 'a '.repeat(4000) + 'b'), long)
  // 3-byte characters at the boundary: 2,666*3 = 7,998, plus a space = 7,999, plus "a" = 8,000, plus one more = 8,001
  const han = '中'.repeat(2666)
  assert.equal(validatePrompt('claude', han + ' a'), null)
  assert.equal(validatePrompt('claude', han + ' ab'), long)
  assert.equal(validatePrompt('claude', han + '中' + ' '), long)
  assert.equal(validatePrompt('claude', '-a b'), 'Start the prompt with a word, not a dash.')
  assert.equal(validatePrompt('opencode', '-x'), 'Start the prompt with a word, not a dash.')
  const ctl = 'Use a prompt without control characters other than line breaks.'
  assert.equal(validatePrompt('claude', 'a\tb'), ctl)
  assert.equal(validatePrompt('claude', 'a b\u0000'), ctl)
  assert.equal(validatePrompt('claude', 'a b\u007f'), ctl)
  assert.equal(validatePrompt('claude', 'a b\u0085'), ctl)
  assert.equal(validatePrompt('claude', 'a b\r'), ctl)
  assert.equal(validatePrompt('claude', 'a\u0000'), ctl)
  assert.equal(validatePrompt('claude', 'a b\ud800'), 'Use a prompt that is valid text.')
})

const ch = (...n) => String.fromCodePoint(...n)
const BAD_CHARS = { newline: '\n', tab: '\t', del: ch(0x7f), c1: ch(0x85), bidiOverride: ch(0x202e), isolate: ch(0x2066), zeroWidth: ch(0x200b), feff: ch(0xfeff), softHyphen: ch(0xad), wordJoiner: ch(0x2060), arabicMark: ch(0x61c), ls: ch(0x2028), ps: ch(0x2029) }

test('prompts: separators and the two-word rule', () => {
  const ctl = 'Use a prompt without control characters other than line breaks.'
  assert.equal(validatePrompt('claude', 'a b' + ch(0x2028)), ctl)
  assert.equal(validatePrompt('claude', 'a b' + ch(0x2029)), ctl)
  assert.equal(validatePrompt('opencode', 'a' + ch(0x2028) + 'b'), ctl)
  const two = 'Write the opening prompt as at least two words.'
  assert.equal(validatePrompt('claude', 'a\nb'), null)
  assert.equal(validatePrompt('codex', 'a b'), null)
  assert.equal(validatePrompt('claude', 'a b'), null)
  assert.equal(validatePrompt('codex', 'a\nb'), null)
  assert.equal(validatePrompt('claude', 'word'), two)
  assert.equal(validatePrompt('cline', 'word'), two)
  assert.equal(validatePrompt('codex', 'word'), two)
  assert.equal(validatePrompt('opencode', 'word'), null)
  assert.equal(validatePrompt('opencode', 'word'), null)
})

test('cleanModel returns the trimmed value', () => {
  assert.equal(cleanModel('  opus '), 'opus')
  assert.equal(cleanModel(''), '')
  assert.equal(validateModel(' opus '), null)
})

test('folder rule', () => {
  assert.equal(validateDir('/work/app'), null)
  assert.equal(validateDir('/'), null)
  const abs = 'Use a full path that starts with /.'
  assert.equal(validateDir('work/app'), abs)
  assert.equal(validateDir(''), abs)
  assert.equal(validateDir('/' + 'a'.repeat(4095)), null)
  assert.equal(validateDir('/' + 'a'.repeat(4096)), 'That folder path is too long. Use at most 4096 bytes; accented letters and emoji take more than one.')
  assert.equal(validateDir('/' + ch(0x4e2d).repeat(1365)), null)
  assert.equal(validateDir('/' + ch(0x4e2d).repeat(1366)), 'That folder path is too long. Use at most 4096 bytes; accented letters and emoji take more than one.')
  assert.equal(validateDir('/a' + ch(0xd800)), 'Use a folder path that is valid text.')
  for (const [name, c] of Object.entries(BAD_CHARS)) assert.equal(validateDir('/a' + c + 'b'), 'Use a folder path without control or invisible characters.', name)
})

test('folder choices: home first, project folders, deduplicated, screened', () => {
  const g = (project, host = 'studio') => ({ id: project, host, agent: 'claude', project, skills: [] })
  const snapshot = [
    { host: 'studio', groups: [g(''), g('/work/app'), g('/work/app'), g('relative/dir'), g('/work/api/'), g('/work/api'), g('/a/./b'), g('//x'), g('/a/../b'), g('/n\nl'), g('/bidi' + ch(0x202e)), g('/' + 'a'.repeat(4096)), g('/lone' + ch(0xd800))], skillCount: 0 },
    { host: 'Studio', groups: [g('/work/web')], skillCount: 0 },
    { host: 'other', groups: [g('/elsewhere')], skillCount: 0 },
  ]
  assert.deepEqual(folderChoices({ host: 'studio' }, snapshot), [
    { path: '', label: 'Home folder' },
    { path: '/work/app', label: '/work/app' },
    { path: '/work/api', label: '/work/api' },
    { path: '/work/web', label: '/work/web' },
  ])
  assert.deepEqual(folderChoices({ host: 'studio' }, undefined), [{ path: '', label: 'Home folder' }])
  assert.deepEqual(folderChoices(undefined, snapshot), [{ path: '', label: 'Home folder' }])
})

test('the plan says what Start will do, step by step', () => {
  const texts = plan => plan.map(step => `${step.name}: ${step.text}`)
  assert.deepEqual(texts(startPlan({ host: 'studio', newVM: true, code: 'Clone acme/site', tool: 'opencode', chat: true })),
    ['Machine: New reet microVM on studio', 'Code: Clone acme/site', 'Skills: As set for studio', 'Agent: OpenCode, in a chat'])
  // Only a new VM gets its skills during the start, so a start on the machine has no such step.
  assert.deepEqual(texts(startPlan({ host: 'studio', newVM: false, code: '/work/app', tool: 'codex', chat: false })),
    ['Machine: studio', 'Code: /work/app', 'Agent: Codex, in a terminal'])
  // A Cline start names the billing source it starts on, and says nothing when Cline's own is chosen.
  assert.equal(startPlan({ host: 'studio', newVM: false, code: '/work/app', tool: 'cline', chat: true, source: 'cline-pass' }).at(-1).text, 'Cline using ClinePass, in a chat')
  assert.equal(startPlan({ host: 'studio', newVM: false, code: '/work/app', tool: 'cline', chat: true, source: '' }).at(-1).text, 'Cline, in a chat')
  assert.deepEqual(texts(startPlan({ host: '', newVM: false, code: '', tool: '', chat: false })),
    ['Machine: Not chosen yet', 'Code: Not chosen yet', 'Agent: Not chosen yet'])
})

test('what is kept of a start is said, and who can see its prompt', () => {
  assert.equal(keptLine('codex', false, true), 'The prompt is kept with the session record and is visible to other users of that machine in its process list.')
  assert.equal(keptLine('codex', false, false), '')
  for (const tool of ['claude', 'codex', 'cline', 'antigravity', 'opencode']) assert.match(keptLine(tool, true, true), /The transcript is kept with the session/)
  assert.match(keptLine('claude', true, false), /repository settings and hooks are ignored/)
  assert.match(keptLine('cline', true, false), /Its own settings and hooks apply/)
})

test('titles', () => {
  assert.equal(titleFor('claude', ''), 'Claude Code')
  assert.equal(titleFor('codex', '/work/app'), 'Codex \u00b7 app'.replace('\\u00b7', ch(0xb7)))
  assert.equal(titleFor('codex', '/work/app/'), 'Codex ' + ch(0xb7) + ' app')
  assert.equal(titleFor('codex', '/'), 'Codex')
  assert.ok(Array.from(titleFor('claude', '/x/' + 'y'.repeat(200))).length <= 80)
  for (const [name, c] of Object.entries(BAD_CHARS)) assert.equal(titleFor('claude', '/x/a' + c + 'b'), 'Claude Code', name)
  // A plain shell has no agent: it is a Terminal, in its folder when it has one.
  assert.equal(titleFor('', ''), 'Terminal')
  assert.equal(titleFor('', '/srv/api'), 'Terminal ' + ch(0xb7) + ' api')
})

test('prompt titles agree with the controller', () => {
  assert.ok(autoTitles.prompt.length >= 30, 'the shared cases are loaded')
  for (const c of autoTitles.prompt) assert.equal(promptTitle(c.prompt), c.want, c.name)
})

test('automatic titles agree with the controller', () => {
  assert.ok(autoTitles.auto.length >= 10, 'the shared cases are loaded')
  for (const c of autoTitles.auto) assert.equal(promptTitle(c.prompt) || titleFor(c.tool, c.dir), c.want, c.name)
})

test('title origins agree with the controller', () => {
  assert.ok(autoTitles.origin.length >= 4, 'the shared cases are loaded')
  for (const c of autoTitles.origin) assert.equal(titleOriginFor(c.prompt), c.want, c.name)
})

test('refusal sentences', () => {
  assert.equal(refusalText(409, 'machine_locked'), 'Locked on the machine. Only someone there can unlock it, with `reet agent unlock`.')
  assert.equal(refusalText(409, 'machine_locked', 'anything'), 'Locked on the machine. Only someone there can unlock it, with `reet agent unlock`.')
  assert.equal(refusalText(409, 'isolation_required', 'Site only lets agents work in a worktree. Leave it out.'), 'Site only lets agents work in a worktree. Leave it out.')
  assert.match(refusalText(409, 'isolation_required'), /in a worktree, or in a microVM/)
  assert.equal(refusalText(409, 'project_no_yolo', 'Site does not allow YOLO. Start on Ask me instead.'), 'Site does not allow YOLO. Start on Ask me instead.')
  assert.equal(refusalText(409, 'project_no_yolo'), 'This project does not allow YOLO. Start a new session in it on Ask me.')
  assert.equal(refusalText(409, 'project_no_yolo_unread', 'Server words.'), 'Server words.')
  assert.equal(refusalText(409, 'project_variables', "studio's reet is too old."), "studio's reet is too old.")
  assert.match(refusalText(409, 'project_variables'), /its project's variables/)
  assert.equal(refusalText(409, 'project_no_yolo_unread'), 'reet could not read whether this project allows YOLO, so nothing was started. Try again.')
  assert.equal(refusalText(409, 'launch_unsupported'), 'Update reet on that machine to start agents.')
  assert.equal(refusalText(422, 'tool_not_installed'), "That agent isn't installed on that machine.")
  assert.equal(refusalText(422, 'folder_unavailable'), "That folder isn't available on that machine.")
  assert.equal(refusalText(422, 'prompt_unsupported'), 'Write the opening prompt as at least two words.')
  assert.equal(refusalText(409, undefined, 'terminal session limit reached'), 'That machine is at its limit of live terminals and chats. End one and try again.')
  assert.equal(refusalText(409, '', 'terminal operation conflicts with current state'), 'That request changed. Start it again.')
  assert.equal(refusalText(409, undefined, undefined), 'That request changed. Start it again.')
  assert.equal(refusalText(503, '', 'terminal machine is reconnecting; retry after it reconnects'), 'That machine is reconnecting. Try again in a moment.')
  assert.equal(refusalText(403, '', 'remote terminals are disabled by the server; monitoring and local shells remain available'), 'Browser terminals are switched off on this server.')
  assert.equal(refusalText(403, '', 'terminal access denied'), 'Something changed. Check again.')
  assert.equal(refusalText(403, 'terminal_disabled'), 'Something changed. Check again.')
  assert.equal(refusalText(409, 'capacity'), 'Something changed. Check again.')
  assert.equal(refusalText(500, ''), 'Something changed. Check again.')
  assert.equal(refusalText(0, 'weird'), 'Something changed. Check again.')
  assert.equal(refusalText(422, 'other'), 'Something changed. Check again.')
})

test('no banned words in any sentence', () => {
  const all = [refusalText(409, 'launch_unsupported'), refusalText(503), refusalText(500), ...startPlan({ host: 'm', newVM: true, code: '', tool: 'claude', chat: true }).map(step => step.text), keptLine('claude', false, true), validateModel('-'), validateDir('x')]
  for (const s of all) assert.doesNotMatch(s, /verified|healthy/i)
})

test('toolName gives the display name, and the id itself for anything unknown', () => {
  assert.equal(m.toolName('claude'), 'Claude Code')
  assert.equal(m.toolName('gemini'), 'Gemini CLI')
  assert.equal(m.toolName('some-future-agent'), 'some-future-agent')
  assert.equal(m.toolName(''), 'an agent')
  assert.equal(m.toolName(undefined), 'an agent')
})

const machine = (tools, over = {}) => ({ agentId: 'a', host: 'studio', ready: true, capabilities: { launch: true, agentsV2: true, tools, ...over } })

test('toolChoices offers what the machine reports, including Cline under agents-v2', () => {
  const out = m.toolChoices(machine(['codex', 'claude', 'cline']))
  assert.deepEqual(out.filter(t => t.available).map(t => t.id), ['claude', 'codex', 'cline'])
  assert.equal(out.find(t => t.id === 'opencode').reason, 'Not installed on studio')
  assert.equal(out.find(t => t.id === 'cline').available, true)
})

test('an old machine keeps the three original agents and refuses newer agents', () => {
  const out = m.toolChoices(machine(['claude', 'codex', 'opencode', 'gemini', 'cline', 'antigravity', 'copilot'], { agentsV2: false }))
  assert.deepEqual(out.filter(t => t.available).map(t => t.id), ['claude', 'codex', 'opencode'])
  assert.ok(!out.some(t => t.id === 'gemini'))
  assert.equal(out.find(t => t.id === 'cline').available, false)
  assert.equal(out.find(t => t.id === 'cline').reason, 'Update reet on that machine')
  assert.equal(out.find(t => t.id === 'antigravity').reason, 'Update reet on that machine')
  assert.equal(out.find(t => t.id === 'copilot').reason, 'Update reet on that machine')
})

test('Google AGY is named and launched through the shared catalogue', () => {
  const out = m.toolChoices(machine(['antigravity']))
  assert.deepEqual(out.filter(t => t.available).map(t => t.id), ['antigravity'])
  assert.equal(m.toolName('antigravity'), 'Google Antigravity (AGY)')
  assert.equal(m.validatePrompt('antigravity', 'update'), null)
  assert.equal(m.validatePrompt('antigravity', '--dangerously-skip-permissions'), 'Start the prompt with a word, not a dash.')
  assert.equal(m.titleFor('antigravity', '/home/dev/site'), 'Google Antigravity (AGY) · site')
})

test('GitHub Copilot is named and launched through the shared catalogue', () => {
  const out = m.toolChoices(machine(['copilot']))
  assert.deepEqual(out.filter(t => t.available).map(t => t.id), ['copilot'])
  assert.equal(m.toolName('copilot'), 'GitHub Copilot')
  // Its prompt goes through a flag, so one word is fine; a leading dash never is.
  assert.equal(m.validatePrompt('copilot', 'update'), null)
  assert.equal(m.validatePrompt('copilot', '--allow-all'), 'Start the prompt with a word, not a dash.')
  assert.equal(m.titleFor('copilot', '/home/dev/site'), 'GitHub Copilot · site')
  assert.equal(m.startPlan({ host: 'studio', newVM: false, code: '/home/dev/site', tool: 'copilot', chat: false }).at(-1).text, 'GitHub Copilot, in a terminal')
})

test('toolChoices offers nothing on a machine that cannot take launch requests', () => {
  for (const caps of [undefined, {}, { launch: false, tools: ['claude'] }, { tools: ['claude'] }]) {
    const out = m.toolChoices({ agentId: 'a', host: 'studio', ready: true, capabilities: caps })
    assert.equal(out.length, 8)
    assert.ok(out.every(t => !t.available))
    for (const id of ['claude', 'codex', 'opencode', 'cline', 'antigravity', 'copilot']) assert.equal(out.find(t => t.id === id).reason, 'Update reet on that machine')
    for (const id of ['pi', 'cursor']) assert.equal(out.find(t => t.id === id).reason, "reet doesn't start this agent yet.")
  }
  const none = m.toolChoices(machine([]))
  assert.ok(none.every(t => !t.available))
  for (const id of ['claude', 'codex', 'opencode', 'cline', 'antigravity', 'copilot']) assert.equal(none.find(t => t.id === id).reason, 'Not installed on studio')
  assert.ok(m.toolChoices(machine(undefined)).every(t => !t.available))
})

test('model validity is the character rule, never a machine list', () => {
  // A project or account default, or a typed Other…, is valid even when no list named it; a failed or empty
  // model read therefore cannot make Start invalid.
  assert.equal(validateModel('acme/custom-model'), null)
  assert.equal(validateModel('not-in-any-list'), null)
})

test('every surface names a tool from the one catalogue, so Cline reads Cline', () => {
  assert.equal(m.toolName('cline'), 'Cline')
  assert.equal(m.toolName('pi'), 'Pi')
  assert.equal(m.launchActivity({ tool: 'cline', host: 'studio', dir: '/w' }), 'Started Cline in /w on studio')
})

test('launchActivity reads an audit detail as one plain line and never needs the prompt', () => {
  assert.equal(m.launchActivity({ tool: 'claude', host: 'studio', dir: '/home/me/work/site' }), 'Started Claude Code in /home/me/work/site on studio')
  assert.equal(m.launchActivity({ tool: 'codex', host: 'studio', dir: '', model: 'gpt-5-codex' }), 'Started Codex with gpt-5-codex in the home folder on studio')
  assert.equal(m.launchActivity({ tool: 'gemini', machine: 'agent-1' }), 'Started Gemini CLI in the home folder on a machine')
  assert.equal(m.launchActivity({}), 'Started an agent in the home folder on a machine')
  assert.equal(m.launchActivity({ tool: 'claude', host: 'studio', prompt: 'secret words' }), 'Started Claude Code in the home folder on studio')
})

test('preselect keeps only the machine an action named, even when it is not ready', () => {
  const ms = [{ agentId: 'a', host: 'studio', ready: true }, { agentId: 'b', host: 'annexe', ready: false }]
  assert.deepEqual(m.preselect(ms, 'a'), { agentId: 'a', note: '' })
  assert.deepEqual(m.preselect(ms, 'b'), { agentId: 'b', note: '' })
})

test('preselect chooses nothing when the dialog was not opened from a machine', () => {
  const ms = [{ agentId: 'a', host: 'studio', ready: true }, { agentId: 'b', host: 'annexe', ready: true }]
  assert.deepEqual(m.preselect(ms, ''), { agentId: '', note: '' })
  assert.deepEqual(m.preselect(ms, 'gone'), { agentId: '', note: '' })
  assert.deepEqual(m.preselect([], 'b'), { agentId: '', note: '' })
})

test('rekey resets the model and folder only when the machine or agent changes, to the resolved default', () => {
  const start = { key: '', model: '', folder: '' }
  const s1 = m.rekey(start, 'a\0claude', { model: 'sonnet' })
  assert.deepEqual(s1, { key: 'a\0claude', model: 'sonnet', folder: '', effort: '' })
  const chosen = { ...s1, model: 'opus', folder: '/home/a/site', effort: 'high' }
  assert.equal(m.rekey(chosen, 'a\0claude', { model: 'haiku' }), chosen)
  assert.deepEqual(m.rekey(chosen, 'a\0codex', { model: 'gpt-5-codex' }), { key: 'a\0codex', model: 'gpt-5-codex', folder: '', effort: '' })
  assert.deepEqual(m.rekey(chosen, 'b\0claude', { model: 'opus' }), { key: 'b\0claude', model: 'opus', folder: '', effort: '' })
  // Going back re-resolves the default for that agent; it does not bring the old explicit choice back.
  assert.deepEqual(m.rekey(m.rekey(chosen, 'b\0claude', { model: 'opus' }), 'a\0claude', { model: 'sonnet' }), { key: 'a\0claude', model: 'sonnet', folder: '', effort: '' })
})

test('refusalField names the field a refusal is about', () => {
  assert.equal(m.refusalField('folder_unavailable', 'dir'), 'folder')
  assert.equal(m.refusalField('tool_not_installed', 'tool'), 'tool')
  assert.equal(m.refusalField('prompt_unsupported', 'prompt'), 'prompt')
  assert.equal(m.refusalField('invalid_repo', 'repo'), 'repo')
  assert.equal(m.refusalField('no_github', 'like'), 'project')
  // One that names none is about the field of its code, if any.
  assert.equal(m.refusalField('launch_unsupported'), 'machine')
  assert.equal(m.refusalField('machine_locked'), 'machine')
  assert.equal(m.refusalField('yolo_not_allowed'), 'yolo')
  assert.equal(m.refusalField('project_no_yolo'), 'yolo')
  // Trying again is the way out of this one, not another choice.
  assert.equal(m.refusalField('project_no_yolo_unread'), '')
  assert.equal(m.refusalField('clone_limit'), '')
  assert.equal(m.refusalField(undefined), '')
})

test('a 401 says the person was signed out', () => {
  assert.equal(refusalText(401), "You've been signed out. Sign in again to continue.")
  assert.equal(refusalText(401, undefined, 'unauthorized'), "You've been signed out. Sign in again to continue.")
})

test('a 200 for a session the machine did not start is said plainly; a started one says nothing', () => {
  const said = "That machine didn't start the agent. Check its terminal settings on that machine and try again."
  assert.equal(notStartedText('lost'), said)
  assert.equal(notStartedText('ended'), said)
  for (const state of ['creating', 'running', 'end_requested', 'exited']) assert.equal(notStartedText(state), '')
})

test('Gaffer refusals have plain sentences', () => {
  assert.match(refusalText(409, 'acp_version'), /needs a newer agent/)
  assert.match(refusalText(409, 'acp_version', 'Cline reported 3.0.73; Cline 3.0.74 is required.'), /Cline 3\.0\.74 is required/)
  assert.match(refusalText(409, 'acp_unavailable', 'No OpenCode here.'), /No OpenCode here\./)
  assert.match(refusalText(409, 'acp_trust_required', 'This folder has OpenCode plugins.'), /OpenCode plugins/)
})

test('a thinking level the chat cannot take is held and comes back with the terminal', () => {
  const terminal = ['', 'low', 'medium', 'high'], chat = ['', 'low', 'high', 'ultra']
  // Gaffer cannot take medium: it is set aside, and nothing else is touched.
  assert.deepEqual(holdEffort('', 'medium', true, chat), { effort: '', held: 'medium' })
  assert.deepEqual(holdEffort('', 'high', true, chat), { effort: 'high', held: '' })
  assert.deepEqual(holdEffort('', '', true, chat), { effort: '', held: '' })
  // The terminal gets it back while the effort is still empty and the level is offered there.
  assert.deepEqual(holdEffort('medium', '', false, terminal), { effort: 'medium', held: '' })
  assert.deepEqual(holdEffort('ultra', '', false, terminal), { effort: '', held: '' })
  // A level chosen meanwhile is not overwritten, and a held one is not kept for ever.
  assert.deepEqual(holdEffort('medium', 'low', false, terminal), { effort: 'low', held: '' })
  assert.deepEqual(holdEffort('', 'high', false, terminal), { effort: 'high', held: '' })
  // Still in the chat, the held level stays held.
  assert.deepEqual(holdEffort('medium', '', true, chat), { effort: '', held: 'medium' })
})

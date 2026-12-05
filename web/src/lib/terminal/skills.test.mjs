import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./skills.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const s = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)
const asURL = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const api = await import(asURL(ts.transpileModule(readFileSync(new URL('./api.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText.replace("from '../projects'", `from '${asURL('export {}')}'`)))

const skill = (id, over) => ({ id, name: id, description: '', source: 'machine', agent: 'claude', native: false, onMachine: true, invocation: `/${id}`, ...over })

test('groupSkills orders native, other and new, and omits empty groups', () => {
  const list = [skill('n2', { source: 'new' }), skill('o', { agent: 'codex' }), skill('n', { native: true })]
  const groups = s.groupSkills(list, '', 'claude')
  assert.deepEqual(groups.map(g => g.key), ['native', 'other', 'new'])
  assert.deepEqual(groups.map(g => g.label), ['On this machine for claude', 'On this machine for other agents', 'New on this machine'])
  assert.deepEqual(s.groupSkills([skill('n', { native: true })], '', 'claude').map(g => g.key), ['native'])
  assert.deepEqual(s.groupSkills([], '', 'claude'), [])
})

test('the Your skills group is gone; machine, project and unknown skills are still listed', () => {
  const list = [
    skill('pdf', { native: true }),
    skill('in-project', { native: true, id: 'a/b/in-project' }),
    skill('codex-only', { agent: 'codex' }),
    skill('cq', { source: 'new', native: true }),
    skill('written', { source: 'reet', onMachine: false }),
  ]
  const groups = s.groupSkills(list, '', 'claude')
  assert.ok(groups.every(g => g.label !== 'Your skills'))
  assert.deepEqual(groups.flatMap(g => g.skills.map(k => k.name)), ['pdf', 'in-project', 'codex-only', 'cq'])
  assert.equal(s.keepable(skill('cq', { source: 'new' })), true)
  assert.equal(s.keepable(skill('pdf')), false)
})

test('groupSkills filters by name or description, case-insensitively', () => {
  const list = [skill('pdf', { native: true }), skill('x', { native: true, description: 'Make a PDF file' }), skill('other', { native: true })]
  const groups = s.groupSkills(list, 'PdF', 'claude')
  assert.equal(groups.length, 1)
  assert.deepEqual(groups[0].skills.map(k => k.id), ['pdf', 'x'])
  assert.deepEqual(s.groupSkills(list, 'zzz', 'claude'), [])
})

test('slashQuery', () => {
  assert.equal(s.slashQuery('/pdf'), 'pdf')
  assert.equal(s.slashQuery('/'), '')
  assert.equal(s.slashQuery('fix /etc/hosts'), null)
  assert.equal(s.slashQuery('/etc/hosts now'), null)
  assert.equal(s.slashQuery('http://x'), null)
  assert.equal(s.slashQuery('/etc/hosts'), 'etc/hosts')
})

test('applyInvocation replaces, appends, and refuses', () => {
  assert.deepEqual(s.applyInvocation('/pd', '/pdf', 2000), { draft: '/pdf' })
  assert.deepEqual(s.applyInvocation('fix the bug', '/pdf', 2000), { draft: 'fix the bug /pdf' })
  assert.deepEqual(s.applyInvocation('', '/pdf', 2000), { draft: '/pdf' })
  assert.deepEqual(s.applyInvocation('fix ', '/pdf', 2000), { draft: 'fix /pdf' })
  assert.deepEqual(s.applyInvocation('fix the bug in the parser', '/pdf', 20), { error: "That would make the message longer than 2,000 bytes. Nothing was inserted." })
  assert.deepEqual(s.applyInvocation('abc', '', 2000), { error: "This skill can't be inserted from here." })
})

test('applyInvocation counts UTF-16 units and UTF-8 bytes, like the composer', () => {
  const emoji = '😀'.repeat(6) // 6 code points, 12 UTF-16 units
  assert.deepEqual(s.applyInvocation(emoji, '/a', 10), { error: 'That would make the message longer than 2,000 bytes. Nothing was inserted.' })
  const cjk = '中'.repeat(5) // 5 UTF-16 units, 15 UTF-8 bytes
  assert.deepEqual(s.applyInvocation(cjk, '/a', 10), { error: 'That would make the message longer than 2,000 bytes. Nothing was inserted.' })
  assert.deepEqual(s.applyInvocation('a'.repeat(16), '/pd', 20), { draft: 'a'.repeat(16) + ' /pd' }, 'exactly at the limit is accepted')
  assert.ok('error' in s.applyInvocation('a'.repeat(17), '/pd', 20))
})

test('seenLine', () => {
  const now = 1_000_000_000_000
  assert.equal(s.seenLine(0, 'box', now), 'Skills on box have not been read yet.')
  assert.equal(s.seenLine(now - 3 * 60_000, 'box', now), 'Skills on box were read 3 minutes ago.')
  assert.equal(s.seenLine(now - 5 * 3_600_000, 'box', now), 'Skills on box were read 5 hours ago.')
  assert.equal(s.seenLine(now - 2 * 86_400_000, 'box', now), 'Skills on box were read 2 days ago.')
  assert.equal(s.seenLine(now - 60_000, 'box', now), 'Skills on box were read 1 minute ago.')
})

function fetchReplying(status, body) {
  const calls = []
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init, headers: new Headers(init.headers) })
    return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  }
  return calls
}

test('addSessionSkill', async () => {
  const added = { name: 'slides', status: 'active', added: true }
  const calls = fetchReplying(200, added)
  assert.deepEqual(await api.addSessionSkill('s/1', 'reet:pub/slides'), added)
  assert.equal(calls[0].url, '/api/v2/terminal/sessions/s%2F1/skills/install')
  assert.equal(calls[0].init.method, 'POST')
  assert.deepEqual(JSON.parse(calls[0].init.body), { skill: 'reet:pub/slides' })
  assert.equal(calls[0].init.credentials, 'same-origin')

  const text = 'This skill is no longer available. Refresh the list.'
  fetchReplying(422, { error: text, code: 'missing' })
  const err = await api.addSessionSkill('s1', 'reet:gone').then(() => assert.fail('resolved'), e => e)
  assert.equal(err.code, 'missing')
  assert.equal(err.message, text)
  assert.equal(err.status, 422)
  assert.equal(api.cancelSessionSkillInstall, undefined)
})

test('skillUsed posts the picked row and resolves on 204', async () => {
  const calls = []
  globalThis.fetch = async (url, init = {}) => { calls.push({ url, init }); return new Response(null, { status: 204 }) }
  assert.equal(await api.skillUsed('s/1', 'row-1'), undefined)
  assert.equal(calls[0].url, '/api/v2/terminal/sessions/s%2F1/skills/used')
  assert.equal(calls[0].init.method, 'POST')
  assert.deepEqual(JSON.parse(calls[0].init.body), { skillId: 'row-1' })
  fetchReplying(404, { error: 'That skill is not in this session\'s list.' })
  await assert.rejects(api.skillUsed('s1', 'gone'))
})

const cmd = (name, over) => ({ name, description: `${name} things`, hint: '', ...over })

test('groupCommands lists the agent first group, filters by name or description, and drops repeats', () => {
  const list = [cmd('review', { hint: 'branch' }), cmd('init', { description: 'Create a PLAN file' }), cmd('review')]
  const all = s.groupCommands(list, '', 'Codex')
  assert.equal(all.label, 'Commands from Codex')
  assert.deepEqual(all.commands.map(c => c.name), ['review', 'init'])
  assert.deepEqual(s.groupCommands(list, 'REV', 'Codex').commands.map(c => c.name), ['review'])
  assert.deepEqual(s.groupCommands(list, 'plan', 'Codex').commands.map(c => c.name), ['init'])
  assert.equal(s.groupCommands(list, 'zzz', 'Codex'), null)
  assert.equal(s.groupCommands([], '', 'Codex'), null)
})

test('withoutAnnounced hides a skill whose invocation is an announced command', () => {
  const list = [skill('review', { invocation: '/review' }), skill('pdf', { invocation: 'Use the pdf skill.' }), skill('plain', { invocation: '/plain' })]
  assert.deepEqual(s.withoutAnnounced(list, [cmd('review')]).map(k => k.id), ['pdf', 'plain'])
  const named = [skill('Review', { name: 'Review', invocation: 'Use the Review skill.' }), skill('pdf', { invocation: 'Use the pdf skill.' })]
  assert.deepEqual(s.withoutAnnounced(named, [cmd('review')]).map(k => k.id), ['pdf'], 'matched by name, in any case')
  assert.equal(s.withoutAnnounced(list, []), list)
})

test('unknownCommand warns only for an unlisted slash command when the agent announced some', () => {
  const known = [cmd('review')]
  const skills = [skill('deploy', { invocation: '/deploy now' })]
  assert.equal(s.unknownCommand('/compact', known, skills), 'compact')
  assert.equal(s.unknownCommand('/compact the thread', known, skills), 'compact')
  assert.equal(s.unknownCommand('/ns:do_it-2', known, skills), 'ns:do_it-2')
  assert.equal(s.unknownCommand('/review main', known, skills), null)
  assert.equal(s.unknownCommand('/deploy', known, skills), null)
  assert.equal(s.unknownCommand('/review now', [cmd('plan')], [skill('Review', { name: 'Review', invocation: 'Use the Review skill.' })]), null)
  assert.equal(s.unknownCommand('/etc/hosts', known, skills), null)
  assert.equal(s.unknownCommand('/etc/hosts please', known, skills), null)
  assert.equal(s.unknownCommand('fix /compact', known, skills), null)
  assert.equal(s.unknownCommand('/', known, skills), null)
  assert.equal(s.unknownCommand('/compact', [], skills), null, 'nothing announced, nothing to compare with')
})

test('chatCommands reads the list and the old-machine answer, keeping only text', async () => {
  const calls = fetchReplying(200, { commands: [{ name: 'review', description: 'Review changes', hint: 'branch' }] })
  assert.deepEqual(await api.chatCommands('s/1'), { commands: [{ name: 'review', description: 'Review changes', hint: 'branch' }], unsupported: '' })
  assert.equal(calls[0].url, '/api/v2/terminal/sessions/s%2F1/chat/commands')
  const old = 'Update reet on this machine to see the agent\'s commands.'
  fetchReplying(200, { commands: [], code: 'chat_commands_unsupported', error: old })
  assert.deepEqual(await api.chatCommands('s1'), { commands: [], unsupported: old })
  fetchReplying(200, { commands: [{ name: 5, description: null }, 'x'] })
  assert.deepEqual((await api.chatCommands('s1')).commands, [{ name: '', description: '', hint: '' }])
})

test('chatCommands drops control characters and folds line breaks in description and hint, keeping other text', async () => {
  fetchReplying(200, { commands: [{ name: 'x', description: 'a\nb\r\nc\td\u0000e\u001bf\u0085g\u007fh', hint: 'br‮anch\n' }] })
  const [c] = (await api.chatCommands('s1')).commands
  assert.equal(c.description, 'a b c d' + 'efgh'.split('').join(''))
  assert.equal(c.hint, 'br‮anch', 'a bidi override is left to the row, which isolates it')
})

test('unlistedLine says what happened to the message, or what is about to', () => {
  assert.equal(s.unlistedLine('Codex', 'compact', 'typing'), 'Codex did not list /compact for Chat. It may only work in its terminal.')
  assert.equal(s.unlistedLine('Codex', 'compact', 'sent'), 'Sent to Codex as text. It did not list /compact for Chat; to run it as a command, use its terminal.')
  assert.equal(s.unlistedLine('Codex', 'compact', 'queued'), 'Queued for Codex as text. It did not list /compact for Chat; to run it as a command, use its terminal.')
})

test('nameClosed is true once whitespace follows the command name', () => {
  assert.equal(s.nameClosed('/compact now'), true)
  assert.equal(s.nameClosed('/compact '), true)
  assert.equal(s.nameClosed('/compact'), false)
  assert.equal(s.nameClosed('/etc/hosts now'), false)
  assert.equal(s.nameClosed('compact now'), false)
})

test('missingSkills finds the skills a prompt names that the machine lacks', () => {
  assert.deepEqual(s.missingSkills('Use the pdf-forms skill. Then use the PDF skill: fill it.', ['pdf', 'review']), ['pdf'])
  assert.deepEqual(s.missingSkills('Use the pdf-forms skill.', ['pdf']), [])
  assert.deepEqual(s.missingSkills('Use the pdf skill.', []), [])
  assert.deepEqual(s.missingSkills('Use the review skill: tidy. Use the pdf skill. Use the pdf skill.', ['pdf', 'review']), ['pdf', 'review'])
  assert.deepEqual(s.missingSkills('Please use the pdf skillful way', ['pdf']), [])
  assert.deepEqual(s.missingSkills('Use the a.b+c skill.', ['a.b+c']), ['a.b+c'])
})

test('machineSkills asks for the agent on the machine', async () => {
  const answer = { skills: [], missing: ['pdf'], host: 'box', machineSeen: 1 }
  let calls = fetchReplying(200, answer)
  assert.deepEqual(await api.machineSkills('agent/1', 'opencode', true), answer)
  assert.equal(calls[0].url, '/api/v2/machines/agent%2F1/skills?tool=opencode&chat=1')
  assert.equal(calls[0].init.credentials, 'same-origin')
  calls = fetchReplying(200, answer)
  await api.machineSkills('a1', 'claude', false, undefined, '/work/repo')
  assert.equal(calls[0].url, '/api/v2/machines/a1/skills?tool=claude&dir=%2Fwork%2Frepo')
})

test('pendingLine says how many Active skills have not arrived and why', () => {
  assert.equal(s.pendingLine([], 'box', 'Claude Code', 'installing'), '')
  assert.equal(s.pendingLine(['a', 'b', 'c'], 'box', 'Claude Code', 'installing'), '3 Active skills are not on box for Claude Code yet. They are being installed.')
  assert.equal(s.pendingLine(['a'], 'box', 'Claude Code', 'updating'), '1 Active skill is not on box for Claude Code yet. They are being installed.')
  const tail = state => s.pendingLine(['a', 'b'], 'box', 'Codex', state).replace('2 Active skills are not on box for Codex yet.', '')
  assert.equal(tail('offline'), ' They arrive when the machine is back.')
  assert.equal(tail('blocked'), ' This machine has not allowed reet to write skills.')
  assert.equal(tail('paused'), ' Skill sync is paused for this machine.')
  assert.equal(tail('failed'), ' Skill sync failed there.')
  assert.equal(tail('needs-update'), ' Update reet on this machine.')
  assert.equal(tail('needs-newer-controller'), ' Update this controller.')
  // No reason of its own: the lead alone, since the skills may be installed elsewhere or not held at all.
  for (const quiet of ['ok', 'removing', 'synced', '']) assert.equal(tail(quiet), '')
})

test('changedLine says what changed since the session started and what to do about it', () => {
  assert.equal(s.changedLine([], 'box', 'Restart.'), '')
  assert.equal(s.changedLine(['a', 'b'], 'box', ''), '2 skills changed on box since this session started.')
  assert.equal(s.changedLine(['a'], 'box', 'Restart this session to pick up changes.'), '1 skill changed on box since this session started. Restart this session to pick up changes.')
})

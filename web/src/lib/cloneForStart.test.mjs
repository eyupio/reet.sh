import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

// cloneForStart with stand-ins for the two requests it makes (read from globalThis.api) and the watcher's real code
// on a short interval.
const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
}).outputText
const asURL = text => `data:text/javascript;base64,${Buffer.from(text).toString('base64')}`
const api = asURL(`export class TerminalError extends Error { constructor(status, message, code) { super(message); this.status = status; this.code = code } }
export const refusalSentence = e => e.message
export const addFromGitHub = (...args) => globalThis.api.addFromGitHub(...args)
export const cloneStatus = (...args) => globalThis.api.cloneStatus(...args)`)
const githubRepo = asURL(compile('./githubRepo.ts').replace('CLONE_POLL_MS = 2000', 'CLONE_POLL_MS = 2'))
const { cloneForStart, vmStageLine, vmForTerminal, vmGone } = await import(asURL(compile('./cloneForStart.ts').replace("'./githubRepo'", JSON.stringify(githubRepo)).replace("'./terminal/api'", JSON.stringify(api))))

const known = { id: 'p1', host: 'm1', name: 'reet', dir: '/home/dev/reet/repos/acme/reet', origin: 'acme/reet', cloned: true }
const made = { id: 'p2', host: 'vmagent1', name: 'reet', dir: '/home/ubuntu/reet/repos/acme/reet', origin: 'acme/reet', cloned: true, temporary: true }
// Answers each status read with the next of `answers`, and keeps what the clone was asked with.
function standIn(answers) {
  const asked = []
  globalThis.api = {
    addFromGitHub: async (host, repo, name, signal, options) => { asked.push({ host, repo, options }); return { cloneId: `c${asked.length}`, dir: '' } },
    cloneStatus: async () => answers.shift() ?? { state: 'cloning' },
  }
  return asked
}

test('a start in a VM clones afresh, says each step and passes on that the skills had not come', async () => {
  const asked = standIn([{ state: 'cloning', stage: 'vm' }, { state: 'cloning', stage: 'connect' }, { state: 'cloning', stage: 'clone' }, { state: 'cloning', stage: 'skills' }, { state: 'done', project: made, withoutSkills: true }])
  const lines = []
  const end = await cloneForStart('m1', 'studio', 'acme/reet', [known], new AbortController().signal, { vm: true, onwaiting: line => lines.push(line) })
  assert.deepEqual(end, { project: made, withoutSkills: true })
  assert.deepEqual(asked, [{ host: 'm1', repo: 'acme/reet', options: { temporary: true, vm: true } }])
  assert.deepEqual([...new Set(lines)], ['Starting a reet microVM on studio…', 'Cloning acme/reet in the microVM…', 'Fetching skills…'])
})

test('a saved project started in a VM is asked for like it', async () => {
  const asked = standIn([{ state: 'done', project: made }])
  assert.deepEqual(await cloneForStart('m1', 'studio', 'acme/reet', [known], new AbortController().signal, { vm: true, like: 'fp-saved' }), { project: made })
  assert.deepEqual(asked, [{ host: 'm1', repo: 'acme/reet', options: { temporary: true, vm: true, like: 'fp-saved' } }])
})

test('a start on the machine still uses the project already there, and asks for no VM', async () => {
  const asked = standIn([{ state: 'done', project: made }])
  assert.deepEqual(await cloneForStart('m1', 'studio', 'acme/reet', [known], new AbortController().signal), { project: known })
  assert.deepEqual(asked, [])
  const lines = []
  assert.deepEqual(await cloneForStart('m1', 'studio', 'acme/other', [known], new AbortController().signal, { onwaiting: line => lines.push(line) }), { project: made })
  assert.deepEqual(asked, [{ host: 'm1', repo: 'acme/other', options: { temporary: true } }])
  assert.deepEqual(lines, ['Cloning acme/other on studio… This can take a few minutes; the agent starts when it\'s done.'])
})

test('a start in a VM that fails says the controller\'s sentence, which names the step', async () => {
  standIn([{ state: 'cloning', stage: 'vm' }, { state: 'failed', code: 'vm_failed', sentence: 'studio could not start a VM: no template.' }])
  assert.deepEqual(await cloneForStart('m1', 'studio', 'acme/reet', [], new AbortController().signal, { vm: true }), { sentence: 'studio could not start a VM: no template.' })
})

test('a step the browser does not know reads as starting the VM', () => {
  assert.equal(vmStageLine(undefined, 'acme/reet', 'studio'), 'Starting a reet microVM on studio…')
  assert.equal(vmStageLine('later', 'acme/reet', 'studio'), 'Starting a reet microVM on studio…')
})

test('a copy of a saved project\'s folder needs no repository and says so while it waits', async () => {
  const asked = standIn([{ state: 'cloning', stage: 'clone' }, { state: 'done', project: made }])
  const lines = []
  const end = await cloneForStart('m1', 'studio', '', [known], new AbortController().signal, { vm: true, like: 'fp-saved', from: 'folder', onwaiting: line => lines.push(line) })
  assert.deepEqual(end, { project: made })
  assert.deepEqual(asked, [{ host: 'm1', repo: '', options: { temporary: true, vm: true, like: 'fp-saved', from: 'folder' } }])
  assert.deepEqual([...new Set(lines)], ['Starting a reet microVM on studio…', 'Copying the folder into the microVM…'])
})

test('a copy of a folder without the project it stands in for is asked for as a repository', async () => {
  const asked = standIn([])
  const end = await cloneForStart('m1', 'studio', '', [known], new AbortController().signal, { vm: true, from: 'folder' })
  assert.deepEqual(end, { sentence: 'Write the repository as owner/name, or paste its github.com link.', field: 'repo' })
  assert.deepEqual(asked, [])
})

test('the VM steps read as the copy or the clone they are', () => {
  assert.equal(vmStageLine('clone', 'acme/reet', 'studio'), 'Cloning acme/reet in the microVM…')
  assert.equal(vmStageLine('clone', '', 'studio'), 'Copying the folder into the microVM…')
  assert.equal(vmStageLine('skills', 'acme/reet', 'studio'), 'Fetching skills…')
})

test('an empty VM for a terminal asks for no repository, whatever is typed, and a terminal off a VM cannot be empty', async () => {
  const empty = { id: 'p3', host: 'vmagent1', name: 'ubuntu', dir: '/home/ubuntu', temporary: true }
  const asked = standIn([{ state: 'cloning', stage: 'connect' }, { state: 'done', project: empty }])
  const lines = []
  assert.deepEqual(await cloneForStart('m1', 'studio', 'not a repo', [known], new AbortController().signal, { vm: true, empty: true, onwaiting: line => lines.push(line) }), { project: empty })
  assert.deepEqual(asked, [{ host: 'm1', repo: '', options: { temporary: true, vm: true, empty: true } }])
  assert.deepEqual([...new Set(lines)], ['Starting a reet microVM on studio…'])
  assert.deepEqual(await cloneForStart('m1', 'studio', '', [known], new AbortController().signal, { empty: true }), { sentence: 'Write the repository as owner/name, or paste its github.com link.', field: 'repo' })
  assert.equal(asked.length, 1)
})

test('a terminal\'s microVM takes its project\'s code as an agent start does, or is empty without one', async () => {
  const machine = { agentId: 'm1', host: 'studio' }
  const saved = { id: 'fp-saved', host: 'm1', name: 'site', dir: '/home/dev/site', remote: 'acme/site' }
  let asked = standIn([{ state: 'done', project: made }])
  assert.deepEqual(await vmForTerminal(machine, saved, 'folder', [], new AbortController().signal), { agentId: 'vmagent1', project: made, launch: { dir: made.dir, projectId: 'p2' } })
  assert.deepEqual(asked, [{ host: 'm1', repo: 'acme/site', options: { temporary: true, vm: true, like: 'fp-saved', from: 'folder' } }])
  const empty = { id: 'p3', host: 'vmagent1', name: 'ubuntu', dir: '/home/ubuntu', temporary: true }
  asked = standIn([{ state: 'done', project: empty }])
  assert.deepEqual(await vmForTerminal(machine, undefined, 'github', [], new AbortController().signal), { agentId: 'vmagent1', project: empty, launch: { dir: '/home/ubuntu', projectId: 'p3' } })
  assert.deepEqual(asked, [{ host: 'm1', repo: '', options: { temporary: true, vm: true, empty: true } }])
})

test('a microVM is gone on a 404 or a 409 that says so, never on a 403', async () => {
  const { TerminalError } = await import(api)
  assert.equal(vmGone(new TerminalError(404, 'Not found.')), true)
  assert.equal(vmGone(new TerminalError(409, 'Gone.', 'vm_destroyed')), true)
  assert.equal(vmGone(new TerminalError(409, 'Not started.', 'vm_not_started')), false)
  assert.equal(vmGone(new TerminalError(409, 'Busy.', 'request_in_progress')), false)
  assert.equal(vmGone(new TerminalError(403, 'Not yours.')), false)
  assert.equal(vmGone(new Error('lost')), false)
})

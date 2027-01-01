import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const read = path => readFileSync(new URL(path, import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(read('./projectVariables.ts'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const v = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

const MARKER = 'reet-marker-7f3a9c21d4'
const refused = { names: { GH_TOKEN: 'an agent or GitHub signs in with it, so set it as a machine sign-in instead' }, starts: { GIT_: 'names starting GIT_ change how programs or reet behave' } }
const row = (over = {}) => ({ name: 'OWTON_TOKEN', routes: ['owton.io'], real: false, setAt: 100, removing: false, ...over })
const doubt = (over = {}) => ({ name: 'OWTON_TOKEN', kind: 'save', was: 100, answered: true, at: 1000, routes: ['owton.io'], real: false, ...over })

test('a name is refused as it is typed, with the server’s own reason', () => {
  for (const name of ['OWTON_TOKEN', 'A', 'GITTER', `A${'1'.repeat(63)}`]) assert.equal(v.nameProblem(name, refused), '', name)
  assert.equal(v.nameProblem('GH_TOKEN', refused), 'A project cannot set GH_TOKEN: an agent or GitHub signs in with it, so set it as a machine sign-in instead.')
  assert.equal(v.nameProblem('GIT_DIR', refused), 'A project cannot set GIT_DIR: names starting GIT_ change how programs or reet behave.')
  // What breaks the form of a name may be a value, which is not repeated.
  for (const name of ['', '1A', 'lower', 'A-B', `TOKEN=${MARKER}`, `A${'1'.repeat(64)}`, 'A\n']) {
    assert.match(v.nameProblem(name, refused), /^A name is 1 to 64 capital letters/, name)
    assert.ok(!v.nameProblem(name, refused).includes('marker'))
  }
})

test('the limits that the page repeats are the ones in Go', () => {
  assert.ok(read('./projectVariables.ts').includes(/signInNameRE = regexp\.MustCompile\(`(.+)`\)/.exec(read('../../../internal/vmhost/signins.go'))[1]))
  assert.equal(v.MOST_SITES, Number(/maxRoutes = (\d+)/.exec(read('../../../internal/projectvars/names.go'))[1]))
  assert.equal(v.HIDDEN_FROM, Number(/minHidden = (\d+)/.exec(read('../../../internal/terminalagent/hide.go'))[1]))
})

test('pasted lines are never dropped in silence', () => {
  assert.deepEqual(v.pasteProblem('one-token'), { refuse: false, say: '' })
  for (const end of ['\n', '\r\n', '\r']) assert.deepEqual(v.pasteProblem(`one-token${end}`), { refuse: false, say: 'The line break at the end was left out.' })
  for (const text of [`-----BEGIN\n${MARKER}\nEND-----\n`, `a\r\n${MARKER}\r\nb`]) {
    const { refuse, say } = v.pasteProblem(text)
    assert.ok(refuse && say.includes('has 3 lines, so nothing was pasted') && !say.includes('marker'), say)
  }
  assert.equal(v.pasteProblem('a\n\n').refuse, true)
})

test('a value too short to hide in a chat', () => {
  assert.deepEqual(['', 'a', '1234567', '12345678', '🔑🔑🔑🔑'].map(v.shortValue), [false, true, true, false, true])
})

test('sites, and where a value may go', () => {
  assert.deepEqual(v.sitesOf(' owton.io\napi.owton.io, x.example.com\n\n'), ['owton.io', 'api.owton.io', 'x.example.com'])
  assert.equal(v.whereLine(row()), 'In a fenced microVM, only sent to owton.io')
  assert.equal(v.whereLine(row({ routes: ['a.io', 'b.io', 'c.io'] })), 'In a fenced microVM, only sent to a.io, b.io and c.io')
  assert.equal(v.whereLine(row({ real: true, routes: [] })), 'Real value, in a fenced microVM too')
})

test('a doubt stays until what the server lists settles it', () => {
  // A replacement: the old value's date says nothing of the new one.
  assert.equal(v.settled(doubt(), [row()]), false)
  assert.equal(v.settled(doubt(), [row({ setAt: 101 })]), true)
  assert.equal(v.settled(doubt(), [row({ removing: true })]), true)
  // A first save: what is listed as being removed is what it left behind.
  const first = doubt({ was: null })
  assert.equal(v.settled(first, [row({ removing: true })]), false)
  assert.equal(v.settled(first, [row()]), true)
  assert.equal(v.settled(first, []), true)
  // No answer from reet itself: it may not have begun.
  const unheard = doubt({ was: null, answered: false })
  assert.equal(v.settled(unheard, [], 2000), false)
  assert.equal(v.settled(unheard, [], 1000 + 91_000), true)
  const removal = doubt({ kind: 'remove', answered: false })
  assert.equal(v.settled(removal, [row()]), false)
  assert.equal(v.settled(removal, [row({ removing: true })]), true)
  assert.equal(v.settled(removal, []), true)
})

test('each doubt says what is not known and what to do', () => {
  assert.match(v.doubtLine(doubt()), /not known whether the new value was saved\. Replace it again.*may not be listed here\.$/)
  assert.match(v.doubtLine(doubt({ was: null })), /not known whether it was saved\. Save it again/)
  assert.match(v.doubtLine(doubt({ kind: 'remove' })), /not known whether it was removed\. Remove it again/)
})

test('which failures leave a doubt, and which are refusals', () => {
  const of = (status, code) => { const { lost, again } = v.outcome({ status, code }); return [lost, again] }
  assert.deepEqual(of(504, 'variable_unknown'), [true, true])
  assert.deepEqual(of(502, undefined), [true, true])
  assert.deepEqual(v.outcome(new TypeError('Failed to fetch')), { lost: true, again: true, code: '' })
  assert.deepEqual(of(504, 'variable_not_sent'), [false, true])
  assert.deepEqual(of(422, 'invalid_value'), [false, true])
  assert.deepEqual(of(409, 'machine_offline'), [false, true])
  assert.deepEqual(of(429, 'project_rate_limited'), [false, true])
  for (const status of [401, 403, 404]) assert.deepEqual(of(status, undefined), [false, false])
})

test('what may hold an old value is named, with where it opens', () => {
  const machines = [{ agentId: 'a1', host: 'studio' }, { agentId: 'v1', host: 'vm-1.studio', parentId: 'a1' }]
  const held = v.heldRows([{ kind: 'session', id: 's 1', name: 'Fix login' }, { kind: 'vm', id: 'v1', name: 'vm-1' }, { kind: 'vm', id: 'a1/vm-2', name: 'vm-2' }, { kind: 'vm', id: 'gone', name: 'vm-3' }], machines, 'desk')
  assert.deepEqual(held.map(h => [h.kind, h.name, h.href, h.host]), [
    ['session', 'Fix login', '/sessions?session=s%201', ''],
    ['vm', 'vm-1', '/machines?machine=studio', 'studio'],
    ['vm', 'vm-2', '/machines?machine=studio', 'studio'],
    ['vm', 'vm-3', '/machines?machine=desk', 'desk'],
  ])
})

test('a removal says what it does not do', () => {
  assert.match(v.removeBody('OWTON_TOKEN', 'studio', true), /revoke it at its own service: removing it here is not enough\.$/)
  assert.match(v.removeBody('OWTON_TOKEN', 'studio', false), /studio keeps the value until reet can delete it there\.$/)
})

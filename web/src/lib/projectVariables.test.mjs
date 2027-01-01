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
  for (const text of [' a', 'a ', '\ta', 'a\u00a0']) assert.deepEqual(v.pasteProblem(text), { refuse: false, say: 'It starts or ends with a space, which is kept.' })
  assert.deepEqual(v.pasteProblem('a \n'), { refuse: false, say: 'The line break at the end was left out. It starts or ends with a space, which is kept.' })
})

test('a value too short to hide in a chat', () => {
  assert.deepEqual(['', 'a', '1234567', '12345678', '🔑🔑🔑🔑'].map(v.shortValue), [false, true, true, false, true])
})

test('sites, and where a value may go', () => {
  assert.deepEqual(v.sitesOf(' owton.io\napi.owton.io, x.example.com\n\n'), ['owton.io', 'api.owton.io', 'x.example.com'])
  assert.deepEqual(v.sitesOf('owton.io Owton.io\napi.owton.io owton.io'), ['owton.io', 'api.owton.io'])
  // Only a host's name reads the same in capitals: the microVM compares a path and a query's name letter by letter.
  assert.deepEqual(v.sitesOf('API.Example.com/Repos/Foo?query=apiKey api.example.com/repos/foo?query=apiKey Api.example.com?header=X-Key api.example.com/Repos/Foo?query=apiKey'),
    ['api.example.com/Repos/Foo?query=apiKey', 'api.example.com/repos/foo?query=apiKey', 'api.example.com?header=X-Key'])
  assert.equal(v.whereLine(row()), 'In a fenced microVM, only sent to owton.io')
  assert.equal(v.whereLine(row({ routes: ['a.io', 'b.io', 'c.io'] })), 'In a fenced microVM, only sent to a.io, b.io and c.io')
  assert.equal(v.whereLine(row({ real: true, routes: [] })), 'Real value, in a fenced microVM too')
})

test('a doubt that reet answered is judged from the list read after it', () => {
  // Nothing is known of the time before the answer: another tab may have saved the same name.
  const unread = doubt({ was: undefined })
  assert.deepEqual(v.judge(unread, [row({ setAt: 250 })]), { ...unread, was: 250 })
  assert.deepEqual(v.judge(unread, [row({ removing: true })]), { ...unread, was: null })
  assert.equal(v.judge(unread, []), null)
  // From then on a change is one that was made after it.
  assert.deepEqual(v.judge(doubt(), [row()]), doubt())
  assert.equal(v.judge(doubt(), [row({ setAt: 101 })]), null)
  assert.equal(v.judge(doubt(), [row({ removing: true })]), null)
  const first = doubt({ was: null })
  assert.deepEqual(v.judge(first, [row({ removing: true })]), first)
  assert.equal(v.judge(first, [row()]), null)
})

test('with no answer a date cannot say whose save it was', () => {
  for (const was of [100, null]) {
    const unheard = doubt({ was, answered: false })
    for (const setAt of [100, 999999]) assert.deepEqual(v.judge(unheard, [row({ setAt })], 1000 + 91_000), unheard)
    assert.deepEqual(v.judge(unheard, [], 2000), unheard)
    assert.equal(v.judge(unheard, [], 1000 + 91_000), null)
  }
  assert.equal(v.judge(doubt({ answered: false }), [row({ removing: true })]), null)
  const first = doubt({ was: null, answered: false })
  assert.deepEqual(v.judge(first, [row({ removing: true })]), first)
  const removal = doubt({ kind: 'remove', answered: false })
  assert.deepEqual(v.judge(removal, [row()]), removal)
  assert.equal(v.judge(removal, [row({ removing: true })]), null)
  assert.equal(v.judge(removal, []), null)
})

test('each doubt says what is not known and what to do', () => {
  assert.match(v.doubtLine(doubt(), true), /not known whether the new value was saved\. Replace it again.*may not be listed here\.$/)
  assert.match(v.doubtLine(doubt(), false), /not known whether it was saved\. Save it again/)
  assert.match(v.doubtLine(doubt({ kind: 'remove' }), true), /not known whether it was removed\. Remove it again/)
})

test('which failures leave a doubt, and which are refusals', () => {
  const of = (status, code) => { const { lost, answered, again } = v.outcome({ status, code }); return [lost, answered, again] }
  assert.deepEqual(of(504, 'variable_unknown'), [true, true, true])
  assert.deepEqual(of(502, undefined), [true, false, true])
  // A server error with a code of its own says nothing of the machine.
  assert.deepEqual(of(500, 'internal'), [true, false, true])
  assert.deepEqual(of(503, 'store_busy'), [true, false, true])
  assert.deepEqual(v.outcome(new TypeError('Failed to fetch')), { lost: true, answered: false, again: true })
  assert.deepEqual(of(504, 'variable_not_sent'), [false, false, true])
  for (const [status, code] of [[422, 'invalid_value'], [409, 'machine_offline'], [429, 'project_rate_limited']]) assert.deepEqual(of(status, code), [false, false, true])
  for (const status of [401, 403, 404]) assert.deepEqual(of(status, undefined), [false, false, false])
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

test('what is said before a move, where nothing can be saved in a microVM', () => {
  assert.equal(v.givenLine({ project: 'Example', names: ['A', 'B'] }), '2 variables from Example')
  assert.equal(v.givenLine({ project: 'Example', names: ['A'] }), '1 variable from Example')
  assert.equal(v.givenLine({ why: 'it starts in the home folder, for no project' }), 'no project variables')
  assert.equal(v.moveLine({ host: 'laptop' }), 'Variables do not move with a project. Enter any that it has again on laptop.')
  assert.equal(v.moveLine({ host: 'vm-1.studio', parentId: 'a1' }), 'Variables do not move with a project.')
})

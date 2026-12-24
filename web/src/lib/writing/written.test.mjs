import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const url = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const compile = (name, from = {}) => {
  let code = ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
  for (const [path, to] of Object.entries(from)) code = code.replaceAll(`'${path}'`, `'${to}'`)
  return url(code)
}
const { Unsure, answerLost, inTurn, isOurs, machineLine, outcome, perhaps, publishesOn, reason, shownWritten, writtenCounts } = await import(compile('./written.ts', {
  '../lists': compile('../lists.ts'),
  '../skills/skillsPage': compile('../skills/skillsPage.ts', { '../install': compile('../install.ts') }),
}))

const skill = (slug, over = {}) => ({ slug, description: '', content: '', files: {}, published: false, status: 'archived', itemId: slug, createdAt: 1, updatedAt: 1, ...over })
const skills = [
  skill('beta', { published: true, description: 'Reviews a change', updatedAt: 3 }),
  skill('alpha', { updatedAt: 1, description: 'Release notes' }),
  skill('gamma', { updatedAt: 9 }),
]

test('the list is searched, scoped and ordered, and the counts follow the search', () => {
  const names = view => shownWritten(skills, { query: '', scope: 'all', sort: 'updated', ...view }).map(s => s.slug)
  assert.deepEqual(names({}), ['gamma', 'beta', 'alpha'])
  assert.deepEqual(names({ sort: 'name' }), ['alpha', 'beta', 'gamma'])
  assert.deepEqual(names({ scope: 'published' }), ['beta'])
  assert.deepEqual(names({ scope: 'draft', query: 'NOTES release' }), ['alpha'])
  assert.deepEqual(writtenCounts(skills, ''), { all: 3, published: 1, draft: 2 })
  assert.deepEqual(writtenCounts(skills, 'alpha'), { all: 1, published: 0, draft: 1 })
})

test('where a skill stands is only said when it is known', () => {
  const row = (status, state, over = {}) => ({ id: 'x', status, health: { state, pending: 1, total: 3, hosts: ['pi'], machines: [], ...over } })
  assert.equal(machineLine(skill('x'), undefined), null)
  assert.deepEqual(machineLine(skill('x'), row('archived', 'off')), { text: '', tone: 'off', retry: false })
  assert.equal(machineLine(skill('x', { status: 'active' }), row('active', 'ok')).text, 'On all 3 machines')
  // Still coming off, and a row read before the last switch.
  assert.equal(machineLine(skill('x'), row('archived', 'removing')).text, 'Coming off pi')
  assert.equal(machineLine(skill('x', { status: 'active' }), row('archived', 'off')), null)
  assert.equal(machineLine(skill('x'), row('archived', 'fetch-failed', { reason: 'no room' })).text, 'no room')
})

test('changes go one at a time, in the order they were asked for, and a refused one stops none', async () => {
  const seen = []
  let release
  const first = inTurn(async () => { seen.push('first'); await new Promise(resolve => { release = resolve }); seen.push('answered') })
  const second = inTurn(async () => { seen.push('second'); throw new Error('refused') })
  const third = inTurn(async () => { seen.push('third'); return 3 })
  await new Promise(resolve => setTimeout(resolve))
  assert.deepEqual(seen, ['first'])
  release()
  await first
  await assert.rejects(second, /refused/)
  assert.equal(await third, 3)
  assert.deepEqual(seen, ['first', 'answered', 'second', 'third'])
})

test('an ended sign-in says how to go on, any other refusal is in its own words', () => {
  assert.match(reason(Object.assign(new Error('missing or wrong token'), { name: 'UnauthorizedError' })), /Sign in again in another tab/)
  assert.equal(reason(new Error('No room.')), 'No room.')
})

test('a version is this page\'s own when it had or sent that text, under that name, for those readers', () => {
  const had = skill('tidy', { content: '---\nname: tidy\n---\n\nOne.', files: { 'a.md': 'eA==' } })
  const ours = (over, known = [had]) => isOurs({ ...had, ...over }, known)
  assert.equal(ours({}), true)
  assert.equal(ours({ updatedAt: 9, createdAt: 9, description: 'x' }), true)
  assert.equal(ours({}, []), false)
  for (const other of [{ content: '---\nname: tidy\n---\n\nTwo.' }, { files: {} }, { files: { 'a.md': 'eQ==' } }, { slug: 'neat' }, { published: true }, { status: 'active' }]) assert.equal(ours(other), false, JSON.stringify(other))
  // Off the machines by now: the words go nowhere they were not going.
  assert.equal(ours({ status: 'archived' }, [{ ...had, status: 'active' }]), true)
  // A rename writes the name's line, and that line's end.
  assert.equal(ours({ slug: 'neat', content: '---\r\nname: neat\r\n---\r\n\r\nOne.' }, [{ ...had, slug: 'neat' }]), true)
})

test('a change whose answer was lost leaves both versions possible, however often it is tried', () => {
  const had = skill('tidy', { content: 'One.' }), typed = { ...had, content: 'Two.' }
  let known = perhaps([had, typed], { published: true })
  assert.deepEqual(known.map(v => [v.content, v.published]), [['One.', false], ['Two.', false], ['One.', true], ['Two.', true]])
  for (let n = 0; n < 20; n++) known = perhaps(perhaps(known, { published: false }), { status: 'active' })
  assert.equal(known.length, 8)
  // A text sent as a draft is not taken for the same text made public somewhere else.
  assert.equal(isOurs({ ...typed, published: true }, [...perhaps([had], { published: true }), typed]), false)
})

test('an answer is lost when none came or a server on the way gave one, not when reet refused', () => {
  const error = (name, status) => Object.assign(new Error('x'), { name, status })
  assert.deepEqual([error('NetworkError'), error('SyntaxError'), error('ApiError', 502), error('ApiError', 409), error('ApiError', 404), error('UnauthorizedError')].map(answerLost), [true, true, true, false, false, false])
})

test('what became of a change is said as far as it is known', () => {
  assert.equal(outcome(new Error('No room.'), 'Not switched on', 'it may or may not be on your machines.'), 'Not switched on: No room.')
  assert.equal(outcome(new Unsure(), 'Not switched on', 'it may or may not be on your machines.'), 'reet could not be reached, so it may or may not be on your machines.')
})

test('publishing puts a skill on the machines the first time, and leaves it where it is after that', () => {
  assert.equal(publishesOn('archived', ''), true)
  assert.equal(publishesOn('archived', 'hosted/reet.example/sam/tidy'), false)
  assert.equal(publishesOn('active', 'hosted/reet.example/sam/tidy'), true)
  // One from somewhere else has a place on the shelf of its own, which says nothing of a publish.
  assert.equal(publishesOn('archived', 'demo/toolkit/tidy'), true)
  // Its row was not read, so nobody knows whether this is the first: it stays where it is.
  assert.equal(publishesOn('archived'), false)
  assert.equal(publishesOn('active'), true)
})

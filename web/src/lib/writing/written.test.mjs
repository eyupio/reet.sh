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
const { inTurn, machineLine, reason, shownWritten, writtenCounts } = await import(compile('./written.ts', {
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

import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./deliveryPolicy.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const d = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

test('an absent policy reads as the default and is sent as nothing', () => {
  const fields = d.policyFields(undefined)
  assert.deepEqual(fields, { requiredChecks: '', allowOpenThreads: false, allowChangesRequested: false, allowSameReviewer: false, allowOverride: false })
  assert.deepEqual(d.cleanPolicy(d.policyFields({ allowOverride: true })), { allowOverride: true })
  assert.equal(d.policyWords(d.policyFields({ allowOverride: true })), 'every check required · you may override it with a reason')
  assert.deepEqual(d.cleanPolicy(fields), {})
  assert.equal(d.policyWords(fields), 'every check required')
})

test('check names are tidied as the server keeps them, and only changes from the default are sent', () => {
  const fields = d.policyFields({ requiredChecks: ' test \r\n\nlint\ntest', allowOpenThreads: true })
  assert.deepEqual(d.cleanPolicy(fields), { requiredChecks: 'test\nlint', allowOpenThreads: true })
  assert.ok(d.samePolicy(fields, d.policyFields({ requiredChecks: 'test\nlint', allowOpenThreads: true })))
  assert.ok(!d.samePolicy(fields, d.policyFields({ requiredChecks: 'test', allowOpenThreads: true })))
  assert.equal(d.policyWords(d.policyFields({ requiredChecks: 'test', allowSameReviewer: true })), 'checks required: test · Gaffer may accept a verify on the same agent')
})

test('too many names, or one too long, is a problem before saving', () => {
  assert.equal(d.policyProblem(d.policyFields({ requiredChecks: 'test' })), '')
  assert.match(d.policyProblem(d.policyFields({ requiredChecks: Array.from({ length: 21 }, (_, i) => `c${i}`).join('\n') })), /at most 20/)
  assert.match(d.policyProblem(d.policyFields({ requiredChecks: 'x'.repeat(101) })), /100 bytes/)
})

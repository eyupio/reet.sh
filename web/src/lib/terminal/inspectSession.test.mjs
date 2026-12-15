import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const asURL = source => `data:text/javascript;base64,${Buffer.from(source).toString('base64')}`
const api = await import(asURL(compile('./api.ts')))

test('inspect asks again while the machine is busy', async () => {
  let calls = 0
  globalThis.fetch = async () => {
    calls++
    return new Response(JSON.stringify(calls === 1 ? { reason: 'busy' } : { checkedAt: 1, changed: 2 }), { status: 200, headers: { 'Content-Type': 'application/json' } })
  }
  const answer = await api.inspectSession('s1', 'github')
  assert.equal(calls, 2)
  assert.equal(answer.changed, 2)
})

test('inspect shows busy after its retries run out', async () => {
  let calls = 0
  globalThis.fetch = async () => {
    calls++
    return new Response(JSON.stringify({ reason: 'busy' }), { status: 200, headers: { 'Content-Type': 'application/json' } })
  }
  const answer = await api.inspectSession('s1', 'github')
  assert.equal(calls, 3)
  assert.equal(answer.reason, 'busy')
})

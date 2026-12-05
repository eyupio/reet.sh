import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const load = path => import(`data:text/javascript;base64,${Buffer.from(ts.transpileModule(readFileSync(new URL(path, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText).toString('base64')}`)
const { chatToolName } = await load('./api.ts')
const { CATALOGUE } = await load('../catalogue.ts')

// api.ts may import only ./inflight, so it keeps its own name table; this keeps it from drifting from the catalogue.
test('every catalogue agent is named as the catalogue names it', () => {
  for (const agent of CATALOGUE) assert.equal(chatToolName(agent.id), agent.name, agent.id)
})

test('a tool in neither table is shown by its id, never as OpenCode', () => {
  assert.equal(chatToolName('copilot'), 'GitHub Copilot')
  assert.equal(chatToolName('unknown-tool'), 'unknown-tool')
  assert.equal(chatToolName('ollama'), 'Ollama Cloud')
  assert.equal(chatToolName(undefined), 'The agent')
})

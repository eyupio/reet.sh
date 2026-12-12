import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const { outputText } = ts.transpileModule(readFileSync(new URL('./mcpClients.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { mcpClients } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

const endpoint = 'https://reet.example.test/mcp'

test('the five named clients are offered, each with a place to put its config', () => {
  assert.deepEqual(mcpClients.map((client) => client.label), ['Claude Code', 'Claude Desktop', 'Cursor', 'VS Code', 'Generic JSON'])
  for (const client of mcpClients) {
    assert.ok(client.where.length > 0, `${client.label} says where the config goes`)
    assert.ok(client.config(endpoint).includes(endpoint), `${client.label} carries the endpoint`)
  }
})

test('a JSON client config parses and names the reet server with the endpoint', () => {
  const servers = { 'claude-desktop': 'mcpServers', cursor: 'mcpServers', vscode: 'servers', 'generic-json': 'mcpServers' }
  for (const client of mcpClients.filter((c) => c.id in servers)) {
    const parsed = JSON.parse(client.config(endpoint))
    const entry = parsed[servers[client.id]].reet
    assert.ok(entry, `${client.label} has a reet entry`)
    if (client.id === 'claude-desktop') assert.deepEqual(entry.args, ['-y', 'mcp-remote', endpoint])
    else assert.equal(entry.url, endpoint)
  }
})

test('the Claude Code config is a command that names the remote transport and the endpoint', () => {
  assert.equal(mcpClients[0].config(endpoint), `claude mcp add --transport http reet ${endpoint}`)
})

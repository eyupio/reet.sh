import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
}).outputText
const asURL = text => `data:text/javascript;base64,${Buffer.from(text).toString('base64')}`
const { chatAdapterHint, chatAdapterInstall, HINTED_TOOLS } = await import(asURL(compile('./chatAdapter.ts')))
const CLAUDE_ADAPTER_INSTALL = chatAdapterInstall('claude')

const machine = (tools, acpAgents) => ({ agentId: 'm', host: 'studio', ready: true, capabilities: { tools, ...(acpAgents === undefined ? {} : { acpAgents }) } })
const entry = state => ({ tool: 'claude', adapter: 'claude-agent-acp', state })
const codexEntry = state => ({ tool: 'codex', adapter: 'codex-acp', state })

test('the install commands name the adapters reet was checked against', () => {
  assert.equal(CLAUDE_ADAPTER_INSTALL, 'npm install --global @agentclientprotocol/claude-agent-acp@0.99.1')
  assert.equal(chatAdapterInstall('codex'), 'npm install --global @agentclientprotocol/codex-acp@2.13.0')
  assert.deepEqual(HINTED_TOOLS, ['claude', 'codex'])
  assert.equal(chatAdapterInstall('opencode'), '')
})

// Codex's adapter brings the Codex CLI it depends on, so the one command is enough on a machine that has Codex.
test('a machine with Codex but no adapter is told what to install', () => {
  const hint = chatAdapterHint('codex', machine(['codex'], [codexEntry('missing')]))
  assert.ok(hint?.includes(chatAdapterInstall('codex')))
  assert.match(hint, /Codex is installed on studio/)
  assert.match(hint, /codex-acp/)
  assert.match(hint, /PATH/)
  // Another agent's missing adapter is not Codex's, and a tool the table does not know never speaks.
  assert.equal(chatAdapterHint('codex', machine(['codex'], [entry('missing')])), null)
  assert.equal(chatAdapterHint('codex', machine(['claude'], [codexEntry('missing')])), null)
  assert.equal(chatAdapterHint('codex', machine(['codex'], [codexEntry('available')])), null)
  assert.equal(chatAdapterHint('codex', machine(['codex'], [codexEntry('unverified')])), null)
  assert.equal(chatAdapterHint('opencode', machine(['opencode'], [{ tool: 'opencode', adapter: 'opencode', state: 'missing' }])), null)
})

test('a machine with Claude Code but no adapter is told what to install', () => {
  const hint = chatAdapterHint('claude', machine(['claude'], [entry('missing')]))
  assert.ok(hint?.includes(CLAUDE_ADAPTER_INSTALL))
  assert.match(hint, /studio/)
  // `missing` means reet on that machine cannot find the adapter on its PATH, which is not the same as it not being installed.
  assert.match(hint, /PATH/)
  assert.doesNotMatch(hint, /is not\.|adapter Gaffer needs for it is not/)
})

test('no hint when the adapter is there, Claude Code is not, or the machine cannot say', () => {
  assert.equal(chatAdapterHint('claude', machine(['claude'], [entry('available')])), null)
  assert.equal(chatAdapterHint('claude', machine(['opencode'], [entry('missing')])), null)
  assert.equal(chatAdapterHint('claude', machine(['claude'])), null)
  assert.equal(chatAdapterHint('claude', undefined), null)
  assert.equal(chatAdapterHint('claude', { agentId: 'm', host: 'studio', ready: true }), null)
})

test('no hint while the chat is not offered to this account, or the adapter is the wrong version', () => {
  // An account with the chat off (or a controller without the gate) sees Claude as unverified, whatever is installed.
  assert.equal(chatAdapterHint('claude', machine(['claude'], [entry('unverified')])), null)
  // Another agent's descriptor is not Claude's.
  assert.equal(chatAdapterHint('claude', machine(['claude'], [{ tool: 'codex', adapter: 'codex-acp', state: 'missing' }])), null)
})

// The machine compares the adapter's version with the descriptor's minimum and reports incompatible below it; the person is told
// the version it found, the minimum and the one command that updates it. The same machine on a newer adapter offers the chat.
test('an adapter below the minimum needs an update, with the command that installs a newer one', () => {
  const old = { ...codexEntry('incompatible'), version: '2.5.9', minimumVersion: '2.6.0' }
  const hint = chatAdapterHint('codex', machine(['codex'], [old]))
  assert.match(hint, /needs an update/)
  assert.match(hint, /codex-acp 2\.5\.9 on studio/)
  assert.match(hint, /2\.6\.0 or later/)
  assert.ok(hint.endsWith(chatAdapterInstall('codex')))
  const claude = chatAdapterHint('claude', machine(['claude'], [{ ...entry('incompatible'), version: '0.99.0', minimumVersion: '0.99.1' }]))
  assert.match(claude, /claude-agent-acp 0\.99\.0 on studio needs an update/)
  assert.ok(claude.endsWith(CLAUDE_ADAPTER_INSTALL))
  // A machine that cannot say which version it found still names the minimum.
  assert.match(chatAdapterHint('codex', machine(['codex'], [{ ...codexEntry('incompatible'), minimumVersion: '2.6.0' }])), /2\.6\.0 or later/)
  assert.equal(chatAdapterHint('codex', machine(['codex'], [{ ...old, state: 'available', version: '2.13.0' }])), null)
})

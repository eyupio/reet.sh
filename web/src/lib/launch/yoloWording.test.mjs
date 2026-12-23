import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
}).outputText
const asURL = text => `data:text/javascript;base64,${Buffer.from(text).toString('base64')}`
const { yoloChatSentence, yoloTerminalSentence, yoloSandboxOffNotice, yoloSwitchTitle, yoloModeMeaning, codexModesPredate2x, approvalsLine } = await import(asURL(compile('./yoloWording.ts')))

test('a chat on most agents says YOLO answers every permission request, as before', () => {
  for (const tool of ['claude', 'opencode', 'cline']) {
    assert.equal(yoloChatSentence('studio', tool), 'The agent will not wait for you. reet says yes, this once, to every permission request it makes on studio, including running commands and changing files.')
    assert.equal(yoloSwitchTitle(tool), 'Answer every approval for this session')
  }
})

// Codex asks the person in its read-only and workspace-write modes; in "Let Codex decide" its own reviewer decides and the cards it still raises are
// left to the person. The sentence names no mode but that one, because it is shown for a machine on either adapter.
test('a Codex chat says where YOLO answers and where it does not', () => {
  const sentence = yoloChatSentence('studio', 'codex')
  assert.match(sentence, /on studio/)
  assert.doesNotMatch(sentence, /asks before every change|leaving the folder/)
  assert.match(sentence, /Let Codex decide/)
  assert.match(sentence, /left to you/)
  assert.doesNotMatch(sentence, /every permission request/)
  assert.doesNotMatch(yoloSwitchTitle('codex'), /every approval/)
  assert.match(yoloSwitchTitle('codex'), /Codex asks/)
})

test('the mode text with YOLO on says what happens in each Codex mode', () => {
  assert.match(yoloModeMeaning('read-only', 'Codex'), /YOLO is on.*not asked/)
  const workspace = yoloModeMeaning('workspace-write', 'Codex')
  assert.match(workspace, /YOLO is on.*outside the folder.*not asked/)
  const agent = yoloModeMeaning('agent', 'Codex')
  assert.match(agent, /YOLO is on/)
  assert.match(agent, /left to you/)
  assert.equal(yoloModeMeaning('plan', 'Codex'), null)
  assert.equal(yoloModeMeaning('act', 'OpenCode'), null)
})

// A machine whose descriptor lists no workspace-write has a reet that predates the 2.x modes, and may run the 1.x adapter, where read-only edits the
// workspace without asking. Its wording promises only an ask before leaving the sandbox.
test('a Codex machine that lists no workspace-write is not promised an ask before every change', () => {
  assert.equal(codexModesPredate2x(['read-only', 'agent']), true)
  // A descriptor that lists no modes at all says nothing about the adapter, so it is neither the 1.x nor the 2.x wording.
  assert.equal(codexModesPredate2x([]), false)
  assert.equal(codexModesPredate2x(undefined), false)
  assert.equal(codexModesPredate2x(['read-only', 'workspace-write', 'agent']), false)
  const legacy = yoloModeMeaning('read-only', 'Codex', true)
  assert.match(legacy, /inside its sandbox/)
  assert.match(legacy, /YOLO is on.*leave the sandbox you are not asked/)
  assert.doesNotMatch(legacy, /read only|asks before it changes a file/)
  assert.match(yoloModeMeaning('read-only', 'Codex', false), /read only and asks before it changes a file/)
  assert.match(yoloModeMeaning('agent', 'Codex', true), /left to you/)
})

// A Codex terminal on YOLO also runs without its sandbox, and the confirmation says so; other agents keep the plain sentence.
test('a terminal launch says Codex also loses its sandbox', () => {
  const plain = yoloTerminalSentence('studio', 'Claude Code', 'claude')
  assert.equal(plain, "The agent will not ask before running commands and changing files on studio. reet passes Claude Code's own skip-the-prompts option and records the launch.")
  const codex = yoloTerminalSentence('studio', 'Codex', 'codex')
  assert.ok(codex.startsWith("The agent will not ask before running commands and changing files on studio. reet passes Codex's own skip-the-prompts option and records the launch."))
  assert.match(codex, /turning its sandbox off/)
  assert.match(codex, /any file and the network on studio/)
})

// Switching a Codex chat on YOLO to its terminal carries YOLO across, so the confirmation has to say the sandbox goes.
test('the switch-to-terminal warning says the sandbox goes and where', () => {
  const text = yoloSandboxOffNotice('studio')
  assert.match(text, /turns Codex’s sandbox off/)
  assert.match(text, /any file and the network on studio/)
  assert.match(text, /Let Codex decide/)
})

// The form shows one line for the choice made. With YOLO on it never says the agent asks first, whatever the agent.
test('a start says what will happen about approvals, for the choice made', () => {
  const names = { claude: 'Claude Code', codex: 'Codex', opencode: 'OpenCode', cline: 'Cline', antigravity: 'Google Antigravity (AGY)', copilot: 'GitHub Copilot' }
  for (const [tool, name] of Object.entries(names)) for (const chat of [true, false]) {
    assert.doesNotMatch(approvalsLine(tool, name, chat, true, ['read-only', 'workspace-write', 'agent']), /asks before|own prompts|permission rules/)
  }
  assert.equal(approvalsLine('opencode', 'OpenCode', true, true), 'OpenCode edits files and runs commands without asking you.')
  assert.match(approvalsLine('codex', 'Codex', true, true), /“Let Codex decide”.*left to you/)
  assert.match(approvalsLine('codex', 'Codex', false, true), /sandbox is off/)

  assert.equal(approvalsLine('opencode', 'OpenCode', true, false), 'OpenCode asks before it edits a file or runs a command.')
  assert.equal(approvalsLine('cline', 'Cline', true, false), 'Cline asks before it reads a file, edits one or runs a command.')
  assert.match(approvalsLine('antigravity', 'Google Antigravity (AGY)', true, false), /configured permission rules/)
  assert.equal(approvalsLine('copilot', 'GitHub Copilot', false, false), "GitHub Copilot's own prompts apply.")
  assert.equal(approvalsLine('', '', false, false), '')

  assert.match(approvalsLine('codex', 'Codex', true, false, ['read-only', 'workspace-write', 'agent']), /^Codex starts read only and asks before it changes a file\./)
  assert.match(approvalsLine('codex', 'Codex', true, false, ['read-only', 'agent']), /^Codex starts in the mode where it runs commands inside its sandbox/)
  assert.match(approvalsLine('codex', 'Codex', true, false, []), /^Codex asks you according to its approvals mode/)
})

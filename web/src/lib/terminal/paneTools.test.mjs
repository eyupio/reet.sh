import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./paneTools.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { paneTools, ROW_TOOLS, MENU_TOOLS } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

/** A live agent's terminal on a machine that takes images; `ran` records which of its actions was called. */
function live(over = {}) {
  const ran = []
  const calls = ['suggestSkills', 'earlierOutput', 'compose', 'search', 'copy', 'copyScreen', 'selectText', 'paste', 'attach', 'interrupt', 'commands', 'prompts', 'openSkills', 'appearance', 'history']
  const actions = { live: true, scrollback: false, searching: false, uploadsSupported: true, uploadsOff: false, skills: true, skillsOff: '', canSuggest: true, draft: false, ran }
  for (const name of calls) actions[name] = (...args) => ran.push([name, ...args])
  return Object.assign(actions, over)
}
const tool = (actions, id) => paneTools(actions).find(t => t.id === id)

test('every tool is listed once, in the row or in the menu, but for Appearance', () => {
  const ids = paneTools(live()).map(t => t.id)
  assert.equal(new Set(ids).size, ids.length)
  assert.deepEqual([...ROW_TOOLS, ...MENU_TOOLS, 'appearance'].toSorted(), ids.toSorted())
})

test('a pane with no terminal says why each tool is off', () => {
  for (const t of paneTools(undefined)) assert.equal(t.off, 'This pane has no terminal running.', t.id)
})

test('a live agent has every tool', () => {
  for (const t of paneTools(live())) assert.equal(t.off, '', t.id)
})

test('reading earlier output turns off what needs the live screen, and nothing else', () => {
  const tools = paneTools(live({ scrollback: true }))
  assert.deepEqual(tools.filter(t => t.off).map(t => t.id), ['compose', 'copyScreen', 'select', 'paste', 'interrupt'])
  for (const t of tools.filter(t => t.off)) assert.equal(t.off, 'Go back to live output first.')
  assert.equal(tools.find(t => t.id === 'earlier').pressed, true)
})

test('a lost connection turns off what would be sent to the shell', () => {
  const off = paneTools(live({ live: false, skillsOff: 'Skills can be inserted once the terminal is connected.' })).filter(t => t.off)
  assert.deepEqual(off.map(t => t.id), ['paste', 'interrupt', 'skills'])
  assert.equal(off[0].off, 'Not connected just now.')
})

test('a shell has no skills, and a machine that takes no image says which reason it is', () => {
  const shell = live({ skills: false, canSuggest: false, uploadsSupported: false })
  assert.equal(tool(shell, 'skills').off, 'Skills are for an agent’s pane.')
  assert.equal(tool(shell, 'suggested').off, 'Skills are for an agent’s pane.')
  assert.equal(tool(shell, 'attach').off, 'Update reet on that machine to attach images.')
  assert.equal(tool(live({ uploadsOff: true }), 'attach').off, 'Image uploads are off on this machine.')
})

test('Compose says when an unsent message is kept', () => {
  assert.equal(tool(live(), 'compose').name, 'Compose')
  assert.equal(tool(live({ draft: true }), 'compose').name, 'Compose, unsent message kept')
  assert.equal(tool(live({ draft: true }), 'compose').dot, true)
})

test('running a tool calls the terminal’s own action', () => {
  const actions = live()
  const opener = { id: 'prompts button' }
  for (const [id, call] of [['search', ['search']], ['prompts', ['prompts', opener]], ['history', ['history']], ['earlier', ['earlierOutput']], ['suggested', ['suggestSkills']]]) {
    tool(actions, id).run(opener)
    assert.deepEqual(actions.ran.pop(), call)
  }
})

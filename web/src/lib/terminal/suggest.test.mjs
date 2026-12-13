import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./suggest.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { suggestCommands, lineAfterInput, echoMatches, REFERENCE_COMMANDS } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

const sources = (over = {}) => ({ pane: [], saved: [], history: [], reference: [], ...over })

test('matches begin with what is typed, in the fixed source order, with no repeats', () => {
  const found = suggestCommands('git', sources({ pane: ['git status', 'git push'], saved: ['git commit -m "x"', 'git status'], history: ['git log --oneline'] }))
  assert.deepEqual(found, [
    { command: 'git status', source: 'pane' },
    { command: 'git push', source: 'pane' },
    { command: 'git commit -m "x"', source: 'saved' },
    { command: 'git log --oneline', source: 'history' },
  ])
})

test('the typed line itself is never offered, nor a command with hidden characters', () => {
  assert.deepEqual(suggestCommands('git status', sources({ pane: ['git status', 'git status --short', 'git status\nrm -rf /'] })), [
    { command: 'git status --short', source: 'pane' },
  ])
})

test('source order is pane, saved, history, then the controller reference', () => {
  const found = suggestCommands('reet', sources({ pane: ['reet agent status'], saved: ['reet terminal status'], history: ['reet terminal start'], reference: REFERENCE_COMMANDS }))
  assert.deepEqual(found.map(item => item.source), ['pane', 'saved', 'history', 'reference', 'reference'])
  assert.equal(found[3].command, 'reet terminal stop')
  assert.deepEqual(found.slice(3).map(item => item.command), ['reet terminal stop', 'reet terminal restart'])
})

test('common commands are offered with no history at all', () => {
  assert.equal(suggestCommands('docker ', sources({ reference: REFERENCE_COMMANDS })).every(item => item.source === 'reference' && item.command.startsWith('docker ')), true)
  assert.deepEqual(suggestCommands('git sta', sources({ reference: REFERENCE_COMMANDS })).map(item => item.command), ['git status', 'git stash', 'git stash pop'])
  assert.equal(suggestCommands('systemctl res', sources({ reference: REFERENCE_COMMANDS }))[0].command, 'systemctl restart')
})

test('the list is capped', () => {
  const many = Array.from({ length: 30 }, (_, i) => `git command ${i}`)
  assert.equal(suggestCommands('git', sources({ pane: many })).length, 8)
  assert.equal(suggestCommands('git', sources({ pane: many }), 3).length, 3)
})

test('nothing is offered before there is something to match', () => {
  assert.deepEqual(suggestCommands('', sources({ pane: ['git status'] })), [])
  assert.deepEqual(suggestCommands('npm', sources({ pane: ['git status'] })), [])
})

test('typing builds the line; Enter submits it and clears it', () => {
  assert.deepEqual(lineAfterInput('', 'git st'), { line: 'git st', submitted: null })
  assert.deepEqual(lineAfterInput('git st', 'a'), { line: 'git sta', submitted: null })
  assert.deepEqual(lineAfterInput('git sta', '\x7f'), { line: 'git st', submitted: null })
  assert.deepEqual(lineAfterInput('git status', '\r'), { line: '', submitted: 'git status' })
  assert.deepEqual(lineAfterInput('   ', '\r'), { line: '', submitted: null })
})

test('Ctrl+U and Ctrl+C clear the line, Tab stops tracking, escapes leave it alone', () => {
  assert.deepEqual(lineAfterInput('git status', '\x15'), { line: '', submitted: null })
  assert.deepEqual(lineAfterInput('git status', '\x03'), { line: '', submitted: null })
  assert.deepEqual(lineAfterInput('git status', '\t'), { line: '', submitted: null })
  assert.deepEqual(lineAfterInput('git status', '\x1b[A'), { line: 'git status', submitted: null })
})

test('echo matches on either screen and only when the line is shown at the cursor', () => {
  const term = (rows, type = 'normal', cursorX = rows[rows.length - 1]?.replace(/\s+$/, '').length ?? 0, baseY = 0) => ({ buffer: { active: { type, baseY, cursorX, cursorY: rows.length - 1, getLine: row => rows[row] === undefined ? undefined : { translateToString: trim => trim ? rows[row].replace(/\s+$/, '') : rows[row] } } } })
  assert.equal(echoMatches(term(['dev@studio:~$ git sta']), 'git sta'), true)
  assert.equal(echoMatches(term(['dev@studio:~$ ']), 'git sta'), false)
  assert.equal(echoMatches(term(['Password: ']), 'secret'), false)
  assert.equal(echoMatches(term(['vim']), 'git sta'), false)
  // tmux keeps its client on the alternate screen, so a shell there still matches; a program that does not echo the line does not.
  assert.equal(echoMatches(term(['dev@studio:~$ vim'], 'alternate'), 'vim'), true)
  assert.equal(echoMatches(term(['~', '~'], 'alternate', 0), 'vim'), false)
  assert.equal(echoMatches(null, 'git sta'), false)
  assert.equal(echoMatches(term(['dev@studio:~$ git sta']), ''), false)
  // The cursor moved back into the echoed line: accepting would insert mid-line.
  assert.equal(echoMatches(term(['dev@studio:~$ git sta'], 'normal', 17), 'git sta'), false)
  // A space typed after the command is part of the line: the cursor stands one cell past it, on a row the
  // terminal pads with blanks.
  assert.equal(echoMatches(term(['dev@studio:~$ cd '.padEnd(80)], 'normal', 17), 'cd '), true)
  assert.equal(echoMatches(term(['dev@studio:~$ cd'.padEnd(80)], 'normal', 16), 'cd '), false)
})

test('a wrapped line still matches across rows', () => {
  const rows = ['dev@studio:~$ a-very-long-command-that-wraps-', 'and-finishes']
  const term = { buffer: { active: { type: 'normal', baseY: 0, cursorX: rows[1].length, cursorY: 1, getLine: row => ({ translateToString: () => rows[row] }) } } }
  assert.equal(echoMatches(term, 'a-very-long-command-that-wraps-and-finishes'), true)
})

test('scrollback does not hide the echoed line at the cursor', () => {
  const rows = ['old output', 'dev@studio:~$ git sta']
  // Cursor row is the second line of a buffer scrolled by five rows.
  const term = { buffer: { active: { type: 'normal', baseY: 5, cursorX: rows[1].length, cursorY: 1, getLine: row => ({ translateToString: () => rows[row - 5] }) } } }
  assert.equal(echoMatches(term, 'git sta'), true)
})

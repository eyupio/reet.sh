import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compiled = ts.transpileModule(readFileSync(new URL('./issues.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { issueObjective, issueChanged } = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`)

const issue = { projectId: 'p1', repo: 'acme/site', number: 9, title: 'Export as CSV', author: 'ada', text: 'Please add it.', cut: false, revision: '0a1b' }
const size = text => Buffer.byteLength(text)

test('an issue fills the form in with its title, its author and its text', () => {
  assert.deepEqual(issueObjective(issue), { objective: 'Export as CSV\n\nFrom GitHub issue #9 in acme/site, written by ada: https://github.com/acme/site/issues/9\n\nPlease add it.', shortened: false })
  assert.equal(issueObjective({ ...issue, text: '' }).objective, 'Export as CSV\n\nFrom GitHub issue #9 in acme/site, written by ada: https://github.com/acme/site/issues/9')
})

test('what changed is said in one sentence', () => {
  assert.equal(issueChanged(['edited', 'closed']), 'was edited and was closed on GitHub after you started it. The work goes on as it was started.')
  assert.equal(issueChanged(['unlabelled']), 'lost its label on GitHub after you started it. The work goes on as it was started.')
})

test('a long issue is shortened to what an outcome holds, and says so', () => {
  for (const extra of [0, 1, 2]) {
    const { objective, shortened } = issueObjective({ ...issue, text: 'a'.repeat(extra) + 'é'.repeat(4000) })
    assert.equal(shortened, true)
    assert.ok(size(objective) <= 4000 && size(objective) > 3990, String(size(objective)))
    assert.ok(!objective.includes('\uFFFD') && objective.endsWith('[Shortened. The whole issue is at the link above.]'))
  }
  // Cut on the machine already: it says so though the rest fits.
  assert.equal(issueObjective({ ...issue, cut: true }).shortened, true)
})

test('an issue is never read as a work order', () => {
  // As isWorkOrder reads it: a --- line, then one that begins reet: work-order/.
  const order = text => text.split('\n').some((line, at, all) => line.trim() === '---' && (all[at + 1] ?? '').trim().startsWith('reet: work-order/'))
  for (const text of ['---\nreet: work-order/1\ntitle: x', 'Hello\n\n ---\n\t reet: work-order/1', '---\nreet: work-order/1\n---\nreet: work-order/1']) {
    assert.equal(order(text), true)
    assert.equal(order(issueObjective({ ...issue, text }).objective), false)
  }
})

import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = path => ts.transpileModule(readFileSync(new URL(path, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const dataUrl = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const outcomeUrl = dataUrl(compile('../gafferOutcome.ts'))
const f = await import(dataUrl(compile('./stageEdit.ts').replace(/(['"])\.\.\/gafferOutcome\1/, JSON.stringify(outcomeUrl))))

const stage = (kind, state = 'pending', extra = {}) => ({ kind, tool: 'claude', state, ...extra })
const pipeline = (stages, extra = {}) => ({ state: 'following', stage: 0, stages, ...extra })

test('a stage is changed while it has not started, and the stage in hand is changed for its next start', () => {
  const p = pipeline([stage('code'), stage('review', 'running')], { stage: 1 })
  assert.equal(f.stageChangeBlocker(p, 0), '')
  assert.equal(f.stageChangeBlocker(p, 1), '')
  assert.match(f.stageChangeBlocker(p, 0, true), /archived/)
  assert.match(f.stageChangeBlocker(pipeline([stage('code', 'done')]), 0), /done/)
  assert.match(f.stageChangeBlocker(pipeline([stage('code')], { pathwayId: 'x' }), 0), /pathway/)
  assert.match(f.stageChangeBlocker(pipeline([stage('custom', 'pending', { name: 'Mine' })]), 0), /custom/)
  // One part of a split stage is changed on its own, as a stage is.
  assert.equal(f.stageChangeBlocker(pipeline([stage('code', 'pending', { part: 'One' }), stage('code', 'pending', { part: 'Two' })]), 1), '')
  assert.match(f.stageChangeBlocker(pipeline([stage('code', 'done', { part: 'One' })]), 0), /done/)
})

test('only a stage that has not started can be removed, never the stage in hand', () => {
  const p = pipeline([stage('code', 'done'), stage('review', 'running'), stage('test'), stage('pr')], { stage: 1 })
  assert.match(f.stageRemoveBlocker(p, 0), /done/)
  assert.match(f.stageRemoveBlocker(p, 1), /in hand/)
  assert.equal(f.stageRemoveBlocker(p, 2), '')
  assert.equal(f.stageRemoveBlocker(p, 3), '')
  assert.match(f.stageRemoveBlocker(pipeline([stage('code', 'done'), stage('test', 'pending', { sessionId: 's' })], { stage: 0 }), 1), /started/)
  assert.match(f.stageRemoveBlocker(pipeline([stage('code'), stage('review')], { pathwayId: 'x' }), 1), /pathway/)
})

test('stages are added in pipeline order, only those that run after a stage already started', () => {
  const fresh = f.addableStages(pipeline([stage('code'), stage('review')]))
  assert.deepEqual(fresh.map(s => s.kind), ['plan', 'design', 'test', 'pr', 'babysit', 'merge'])
  const started = f.addableStages(pipeline([stage('code', 'done'), stage('review', 'running')], { stage: 1 }))
  assert.deepEqual(started.map(s => s.kind), ['test', 'pr', 'babysit', 'merge'])
  // Verify checks acceptance criteria, so only a pipeline with some is offered it.
  const checked = f.addableStages(pipeline([stage('code'), stage('merge')], { criteria: [{ id: 'c1', text: 'It works.', revision: 1 }] }))
  assert.deepEqual(checked.map(s => s.kind), ['plan', 'design', 'review', 'test', 'pr', 'babysit', 'verify'])
  assert.deepEqual(f.addableStages(pipeline([stage('code')], { pathwayId: 'x' })), [])
  assert.deepEqual(f.addableStages(pipeline([])), [])
})

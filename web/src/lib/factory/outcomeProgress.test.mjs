import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compiled = ts.transpileModule(readFileSync(new URL('./outcomeProgress.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const f = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`)

test('plan marks tell done, current and failed steps apart', () => {
  const steps = ['sending', 'writing', 'checking']
  assert.equal(f.planMark(steps, 'writing', true, 0), '✓')
  assert.equal(f.planMark(steps, 'writing', true, 1), '…')
  assert.equal(f.planMark(steps, 'writing', true, 2), '·')
  assert.equal(f.planMark(steps, 'writing', false, 1), '✕')
})

test('a cloning plan names the repository and host, then is ready', () => {
  const cloneOf = { repo: 'acme/site', host: 'box' }
  assert.equal(f.planStepText('cloning', 'cloning', 'Gaffer', 'model-1', cloneOf), 'Cloning acme/site on box')
  assert.equal(f.planStepText('cloning', 'sending', 'Gaffer', 'model-1', cloneOf), 'acme/site is ready on box')
  assert.equal(f.planStepText('writing', 'writing', 'Gaffer', 'model-1', cloneOf), 'model-1 is writing the plan')
  assert.equal(f.planStepText('checking', 'checking', '', '', cloneOf), 'Checking the plan')
})

test('phase paths differ by phase and the clock keeps minutes and seconds', () => {
  assert.notEqual(f.phasePath('vm'), f.phasePath('session'))
  assert.equal(f.phasePath('failed').startsWith('M6 6l8 8'), true)
  assert.equal(f.formatClock(65), '1:05')
  assert.equal(f.formatClock(5), '0:05')
})

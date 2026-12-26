import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = path => ts.transpileModule(readFileSync(new URL(path, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const asURL = source => `data:text/javascript;base64,${Buffer.from(source).toString('base64')}`
const launch = compile('../agentLaunch.ts').replace("from './catalogue'", `from '${asURL(compile('../catalogue.ts'))}'`).replace("from './clineSource'", `from '${asURL(compile('../clineSource.ts'))}'`)
const { stepText } = await import(asURL(compile('../terminal/starts.ts').replace("from '../agentLaunch'", `from '${asURL(launch)}'`).replace("from './api'", `from '${asURL(compile('../terminal/api.ts'))}'`)))
const list = compile('./factoryList.ts').replace("from '../gafferOutcome'", `from '${asURL(compile('../gafferOutcome.ts'))}'`)
const { pipelineStart } = await import(asURL(compile('./pipelineStart.ts').replace("from './factoryList'", `from '${asURL(list)}'`)))

const steps = [{ name: 'machine', state: 'done', began: 1000, ended: 22000 }, { name: 'code', state: 'running', stage: 'clone', began: 22000 }, { name: 'skills', state: 'waiting' }, { name: 'agent', state: 'waiting' }]
const vm = { host: 'm1', name: 'vm-42e0', state: 'preparing', repo: 'eyupio/billing', steps }
const record = { id: 'o1', agentId: 'm1', tool: 'opencode' }
const piece = (over = {}) => ({ key: 'b', title: 'Export button', state: 'waiting', note: "Making this pipeline's microVM…", stage: 0, stages: [{ kind: 'code', tool: 'claude' }, { kind: 'review', tool: 'codex' }], vm, ...over })

test('a pipeline whose microVM is being made is a start of its first agent there', () => {
  const start = pipelineStart(record, piece(), 49000, 'workshop')
  assert.deepEqual([start.state, start.where, start.from, start.repo, start.tool, start.vm.host, start.machine.host, start.now], ['starting', 'vm', 'github', 'eyupio/billing', 'claude', 'vm-42e0', 'workshop', 49000])
  assert.deepEqual(start.steps.map(step => stepText(start, step)), ['vm-42e0 is running on workshop', 'Cloning eyupio/billing from GitHub…', 'Fetch your skills', 'Start Claude Code'])
  assert.equal(pipelineStart(record, piece({ state: 'starting' }), 49000).state, 'starting')
})

test('one with no stages runs the outcome’s agent, a microVM may have no name yet, and its machine may not be known', () => {
  assert.equal(pipelineStart(record, piece({ stages: undefined }), 1).tool, 'opencode')
  const start = pipelineStart(record, piece({ vm: { ...vm, name: undefined, steps: [{ ...steps[0], state: 'running' }] } }), 1)
  assert.equal(start.vm, undefined)
  assert.equal(stepText(start, start.steps[0]), 'Starting a reet microVM on its machine…')
})

test('a failed one says why: the microVM’s reason, or else the pipeline’s', () => {
  const failed = state => steps.map((step, i) => i === 1 ? { ...step, state } : step)
  const clone = pipelineStart(record, piece({ state: 'failed', note: 'Not started.', vm: { ...vm, state: 'failed', note: 'GitHub refused the clone.', steps: failed('failed') } }), 1)
  assert.deepEqual([clone.state, ...clone.steps.slice(0, 2).map(step => stepText(clone, step))], ['failed', 'vm-42e0 started on its machine', 'GitHub refused the clone.'])
  assert.equal(pipelineStart(record, piece({ state: 'failed', note: 'The agent did not answer.', vm: { ...vm, state: 'ready' } }), 1).sentence, 'The agent did not answer.')
  // What an earlier try said is no part of this one.
  assert.equal(pipelineStart(record, piece({ vm: { ...vm, note: 'GitHub refused the clone.' } }), 1).sentence, undefined)
})

test('a pipeline that waits in line has no start, so its own sentence stays', () => {
  const paused = { ...vm, state: 'ready', steps: [...steps.slice(0, 3).map(step => ({ ...step, state: 'done' })), steps[3]] }
  assert.equal(pipelineStart(record, piece({ place: 'waiting', note: 'Paused: you paused the Factory queue.', vm: paused }), 1), undefined)
  assert.equal(pipelineStart(record, piece({ place: 'waiting', note: 'Waiting for Workshop, which is not connected.', vm: { ...vm, state: 'waiting', steps: undefined } }), 1), undefined)
  // With its place again, its agent is started.
  assert.equal(pipelineStart(record, piece({ state: 'starting', place: 'held', vm: { ...paused, steps: [...paused.steps.slice(0, 3), { ...steps[3], state: 'running' }] } }), 1).state, 'starting')
})

test('there is no start to draw without steps, or once it is past its start', () => {
  for (const over of [{ vm: undefined }, { vm: { ...vm, steps: undefined } }, { vm: { ...vm, steps: [] } }, { sessionId: 's1' }, { stage: 1 }, { state: 'following' }, { state: 'done' }, { state: 'cancelled' }, { state: 'failed', unsureRequest: 'r1' }])
    assert.equal(pipelineStart(record, piece(over), 1), undefined, JSON.stringify(over))
})

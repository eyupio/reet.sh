import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
const compile = file => ts.transpileModule(readFileSync(new URL(file, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext } }).outputText
const data = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const shared = data(compile('../contentReview.ts'))
const { machineSkillStatus } = await import(data(compile('./machineStatus.ts').replace("from '../contentReview'", `from '${shared}'`)))
const machine = {host:'Laptop'}
const health = (state, extra = {}) => ({active:3, machines:[{host:'laptop', state, waiting:[], failed:[], ...extra}]})
test('inventory alone and failed health reads never claim that files are in sync', () => {
  assert.equal(machineSkillStatus(machine, null).tone, 'attention')
  assert.equal(machineSkillStatus(machine, {active:3, machines:[]}).tone, 'attention')
  assert.equal(machineSkillStatus(machine, health('ok')).tone, 'synced')
})
test('offline, paused and protocol failures stay distinct; pending work is conditional', () => {
  assert.doesNotMatch(machineSkillStatus(machine, health('offline')).detail, /catch up/)
  assert.match(machineSkillStatus(machine, health('offline', {waiting:['skill']})).detail, /catch up/)
  for (const state of ['paused','blocked','needs-update','needs-newer-controller','failed']) assert.equal(machineSkillStatus(machine, health(state)).tone, 'attention')
  assert.match(machineSkillStatus(machine, health('failed', {failed:[{name:'audit',detail:'No write access'}]})).detail, /audit: No write access/)
})
test('a locked machine says its skills wait, for blocked and pending installs, never installing', () => {
  const says = 'Skills wait until it is unlocked there.'
  assert.match(machineSkillStatus(machine, health('blocked')).detail, /Allow local skill writes/)
  for (const state of ['blocked', 'installing', 'removing', 'updating']) {
    const s = machineSkillStatus(machine, health(state), says)
    assert.deepEqual([s.label, s.tone], [says, 'setup'], state)
  }
  assert.equal(machineSkillStatus(machine, health('ok'), says).tone, 'synced')
  assert.match(machineSkillStatus(machine, health('installing')).label, /Installing/)
})
test('reconciling files remains work in progress, not a confirmed install', () => {
  for (const state of ['installing','updating','removing']) assert.equal(machineSkillStatus(machine, health(state)).tone, 'working')
})

test('a different Unicode hostname cannot supply proof of sync for this machine', () => {
 const reports = {active:1,machines:[{host:'Ë',state:'ok',waiting:[],failed:[]}]}
 assert.equal(machineSkillStatus({host:'ë'},reports).tone,'attention')
 assert.equal(machineSkillStatus({host:'Ë'},reports).tone,'synced')
})
test('a machine another connector keeps says so, not that local writes are off', () => {
  const s = machineSkillStatus(machine, health('blocked', { blocked: 'other-enrolment' }))
  assert.equal(s.tone, 'attention')
  assert.equal(s.label, 'Another connector keeps these skills')
  assert.equal(s.detail, 'Another reet connector on this machine keeps this home folder. Open Sync to see what to do.')
})
test('a machine just set to follow the library waits for its check-in, while the report is still from the mode before', () => {
  const status = (reports, says = '') => machineSkillStatus(machine, reports, says, undefined, 'legacy')
  for (const mode of ['scan-only', 'backup-only', 'follow-core']) {
    assert.deepEqual(status(health(mode, { skillPolicy: mode })), { tone: 'setup', label: 'Follow library', detail: 'Starts at the next check-in.' })
    assert.equal(status(health(mode), 'Skills wait until it is unlocked there.').label, 'Skills wait until it is unlocked there.')
  }
  // The next read is the server's own word, and a machine with no report still needs a look.
  assert.equal(status(health('installing')).label, 'Installing skills…')
  assert.equal(status(health('offline')).tone, 'attention')
  for (const none of [null, { active: 3, machines: [] }]) assert.equal(status(none).label, 'Skill sync not confirmed')
})

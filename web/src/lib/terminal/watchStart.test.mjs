import { readFileSync } from 'node:fs'
import { test, mock } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const asURL = source => `data:text/javascript;base64,${Buffer.from(source).toString('base64')}`
const { watchStart } = await import(asURL(compile('./watchStart.ts').replace("from './api'", `from '${asURL(compile('./api.ts'))}'`)))

globalThis.document = Object.assign(new EventTarget(), { visibilityState: 'visible' })
const show = state => { document.visibilityState = state; document.dispatchEvent(new Event('visibilitychange')) }
const settle = () => new Promise(resolve => setImmediate(resolve))
const tick = async ms => { mock.timers.tick(ms); await settle() }

const watching = []
// watch reads the answers in turn, repeating the last; an Error is thrown.
function watch(...answers) {
  const log = { reads: 0, views: [], gone: [], lost: 0, controller: new AbortController() }
  watching.push(log.controller)
  watchStart('r1', {
    signal: log.controller.signal,
    read: async id => {
      assert.equal(id, 'r1')
      const answer = answers[Math.min(log.reads++, answers.length - 1)]
      if (answer instanceof Error) throw answer
      return await answer
    },
    onview: start => log.views.push(start.state),
    ongone: last => log.gone.push(last?.state),
    onlost: () => log.lost++,
  })
  return log
}
const failure = status => Object.assign(new Error('no'), { status })
const fake = run => async () => { mock.timers.enable({ apis: ['setTimeout'] }); try { await run() } finally { watching.splice(0).forEach(one => one.abort()); mock.timers.reset(); show('visible') } }

test('reads at once, then each second while it runs and every five while paused, until it has ended', fake(async () => {
  for (const end of ['failed', 'stopped', 'started']) {
    const log = watch({ state: 'starting' }, { state: 'paused' }, { state: end })
    await settle()
    assert.equal(log.reads, 1)
    await tick(999); assert.equal(log.reads, 1)
    await tick(1); assert.equal(log.reads, 2)
    await tick(4999); assert.equal(log.reads, 2)
    await tick(1); assert.equal(log.reads, 3)
    await tick(60_000); assert.equal(log.reads, 3)
    assert.deepEqual(log.views, ['starting', 'paused', end])
  }
}))

test('does not read while not visible, and reads at once when it is again', fake(async () => {
  show('hidden')
  const log = watch({ state: 'starting' })
  await tick(60_000); assert.equal(log.reads, 0)
  show('visible'); await settle(); assert.equal(log.reads, 1)
  show('hidden'); await tick(60_000); assert.equal(log.reads, 1)
  show('visible'); await settle(); assert.equal(log.reads, 2)
  log.controller.abort()
}))

test('never two reads at once, and nothing left once aborted', fake(async () => {
  let answer
  const log = watch(new Promise(resolve => { answer = resolve }))
  show('visible'); show('visible')
  assert.equal(log.reads, 1)
  log.controller.abort()
  answer({ state: 'starting' })
  await settle()
  show('visible'); await tick(60_000)
  assert.deepEqual([log.reads, log.views], [1, []])
}))

test('coming back between two ticks keeps to one chain of reads', fake(async () => {
  const log = watch({ state: 'starting' })
  await settle(); await tick(500)
  show('visible'); await settle(); assert.equal(log.reads, 2)
  // In halves: one long tick fires a leftover timer and the new one during the same read, which hides the leftover.
  await tick(500); assert.equal(log.reads, 2)
  await tick(500); assert.equal(log.reads, 3)
  log.controller.abort()
  await tick(60_000); assert.equal(log.reads, 3)
}))

test('a 404 says once that it is gone, with the newest view', fake(async () => {
  const log = watch({ state: 'starting' }, failure(404))
  await settle(); await tick(1000); await tick(60_000)
  show('visible'); await settle()
  assert.deepEqual([log.gone, log.reads, log.lost], [['starting'], 2, 0])
}))

test('any other error says reet is lost, and it goes on', fake(async () => {
  const log = watch(failure(502), new TypeError('failed to fetch'), { state: 'started' })
  await settle(); await tick(1000); await tick(1000)
  assert.deepEqual([log.lost, log.views, log.gone], [2, ['started'], []])
}))

import { readFileSync } from 'node:fs'
import { test, mock } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

// A poll that asks only while the tab is visible, and once more when it returns. The page is a stand-in document and the
// clock is a fake one.
const source = ts.transpileModule(readFileSync(new URL('./visiblePoll.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { visiblePoll } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

function tab(state = 'visible') {
  const listeners = new Set()
  const page = {
    visibilityState: state,
    addEventListener: (type, fn) => { if (type === 'visibilitychange') listeners.add(fn) },
    removeEventListener: (type, fn) => { if (type === 'visibilitychange') listeners.delete(fn) },
  }
  globalThis.document = page
  return { listeners, go(next) { page.visibilityState = next; for (const fn of [...listeners]) fn() } }
}
function polled(state, check) {
  mock.timers.enable({ apis: ['setInterval'] })
  try { check(tab(state)) } finally { mock.timers.reset() }
}

test('it runs on every interval while the tab is visible, and never at the start', () => polled('visible', () => {
  let runs = 0
  const stop = visiblePoll(() => { runs++ }, 4000)
  assert.equal(runs, 0)
  mock.timers.tick(4000)
  assert.equal(runs, 1)
  mock.timers.tick(8000)
  assert.equal(runs, 3)
  stop()
}))

test('a hidden tab asks for nothing, and one that comes back asks once', () => polled('visible', tabState => {
  let runs = 0
  const stop = visiblePoll(() => { runs++ }, 4000)
  tabState.go('hidden')
  assert.equal(runs, 0, 'hiding runs nothing')
  mock.timers.tick(40_000)
  assert.equal(runs, 0, 'the interval is skipped while hidden')
  tabState.go('visible')
  assert.equal(runs, 1, 'coming back reads at once')
  mock.timers.tick(4000)
  assert.equal(runs, 2)
  stop()
}))

test('the cleanup stops the interval and takes the listener off', () => polled('visible', tabState => {
  let runs = 0
  const stop = visiblePoll(() => { runs++ }, 4000)
  assert.equal(tabState.listeners.size, 1)
  stop()
  assert.equal(tabState.listeners.size, 0)
  mock.timers.tick(40_000)
  tabState.go('hidden'); tabState.go('visible')
  assert.equal(runs, 0)
}))

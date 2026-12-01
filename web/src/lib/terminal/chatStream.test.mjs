import { readFileSync } from 'node:fs'
import { test, mock } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const asURL = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const chatModule = asURL(compile('../chat.ts'))
const { BATCH_MAX, REOPEN_MAX_MS, REOPEN_MS, createChatStream, parseChatEvent, resetTruncated } = await import(asURL(compile('./chatStream.ts').replace("from '../chat'", `from '${chatModule}'`)))
const { initialChat } = await import(chatModule)

const wait = ms => new Promise(resolve => setTimeout(resolve, ms))

class FakeEventSource {
  constructor(url) { this.url = url; this.listeners = {}; this.closed = false; this.readyState = 0; this.onopen = null; this.onerror = null }
  addEventListener(type, listener) { this.listeners[type] = listener }
  close() { this.closed = true; this.readyState = 2 }
  emit(type, data) { this.listeners[type]?.({ data: typeof data === 'string' ? data : JSON.stringify(data) }) }
}

function pane() {
  const log = { chat: initialChat(), replayed: undefined, changes: 0, replayedWrites: [], source: undefined, sources: [] }
  const stream = createChatStream({
    url: '/chat',
    chat: () => log.chat,
    setChat: next => { log.chat = next },
    setReplayed: value => { log.replayed = value; log.replayedWrites.push(value) },
    changed: () => { log.changes++ },
    open: url => { log.sources.push(log.source = new FakeEventSource(url)); return log.source },
  })
  return { log, stream }
}
const agent = (seq, text) => ({ seq, kind: 'agent', messageId: 'm1', text })

test('a reset body says whether earlier messages were dropped, and a broken one is a plain reset', () => {
  assert.equal(resetTruncated('{"truncated":true}'), true)
  assert.equal(resetTruncated('{"truncated":false}'), false)
  assert.equal(resetTruncated('{}'), false)
  assert.equal(resetTruncated('not json'), false)
  assert.equal(resetTruncated('null'), false)
})

test('an event that cannot be read is skipped, and one that can is returned as sent', () => {
  assert.equal(parseChatEvent('{oops'), undefined)
  assert.deepEqual(parseChatEvent('{"seq":3,"kind":"agent"}'), { seq: 3, kind: 'agent' })
})

test('start opens the stream at its address and the chat stays connecting until it says otherwise', () => {
  const { log, stream } = pane()
  stream.start()
  assert.equal(log.source.url, '/chat')
  assert.equal(log.chat.connection, 'connecting')
  log.source.onopen()
  assert.equal(log.chat.connection, 'open')
  stream.stop()
})

test('events that arrive together are applied together, in order, with one redraw', async () => {
  const { log, stream } = pane()
  stream.start()
  log.source.emit('chat', agent(1, 'hel'))
  log.source.emit('chat', agent(2, 'lo'))
  log.source.emit('chat', '{broken')
  assert.equal(log.chat.items.length, 0, 'nothing is applied until the batch is due')
  await wait(50)
  assert.equal(log.chat.items.length, 1)
  assert.equal(log.chat.items[0].text, 'hello')
  assert.equal(log.chat.lastSeq, 2)
  assert.equal(log.changes, 1)
  stream.stop()
})

test('an event the chat has already seen changes nothing and does not redraw', async () => {
  const { log, stream } = pane()
  stream.start()
  log.source.emit('chat', agent(1, 'a'))
  await wait(50)
  const before = log.chat
  log.source.emit('chat', agent(1, 'a'))
  await wait(50)
  assert.equal(log.chat, before)
  assert.equal(log.changes, 1)
  stream.stop()
})

test('a backlog of a thousand events is applied at once rather than waiting for the timer', () => {
  const { log, stream } = pane()
  stream.start()
  for (let seq = 1; seq <= BATCH_MAX; seq++) log.source.emit('chat', { seq, kind: 'notice', text: `n${seq}` })
  assert.equal(log.chat.lastSeq, BATCH_MAX)
  assert.equal(log.changes, 1)
  stream.stop()
})

test('a reset starts the chat over and it counts as replayed one batch later, after its events are in', async () => {
  const { log, stream } = pane()
  stream.start()
  log.source.emit('chat', agent(1, 'stale'))
  log.source.emit('reset', { truncated: true })
  assert.equal(log.chat.items.length, 0, 'what was waiting before the reset is dropped')
  assert.equal(log.chat.truncated, true)
  assert.equal(log.chat.connection, 'open')
  assert.equal(log.replayed, false)
  log.source.emit('chat', agent(1, 'fresh'))
  await wait(50)
  assert.equal(log.chat.items[0].text, 'fresh')
  assert.equal(log.replayed, true)
  assert.deepEqual(log.replayedWrites, [false, true])
  stream.stop()
})

test('a second reset before the first settles leaves one settle, not two', async () => {
  const { log, stream } = pane()
  stream.start()
  log.source.emit('reset', {})
  log.source.emit('reset', {})
  await wait(50)
  assert.deepEqual(log.replayedWrites, [false, false, true])
  stream.stop()
})

test('a dropped stream reconnects, says nothing about being busy, and a late settle cannot say it again', async () => {
  const { log, stream } = pane()
  stream.start()
  log.source.emit('reset', {})
  log.source.onerror()
  assert.equal(log.chat.connection, 'reconnecting')
  assert.equal(log.replayed, false)
  await wait(50)
  assert.equal(log.replayed, false, 'the settle that was waiting was cancelled')
  log.source.onopen()
  assert.equal(log.chat.connection, 'open')
  stream.stop()
})

test('stop closes the stream and nothing it held fires afterwards', async () => {
  const { log, stream } = pane()
  stream.start()
  log.source.emit('chat', agent(1, 'never'))
  log.source.emit('reset', {})
  log.source.emit('chat', agent(1, 'never either'))
  stream.stop()
  assert.equal(log.source.closed, true)
  await wait(50)
  assert.equal(log.chat.items.length, 0)
  assert.deepEqual(log.replayedWrites, [false])
  const chat = log.chat
  log.source.onerror()
  assert.equal(log.chat, chat, 'a late error does not mark a closed pane as reconnecting')
})

// The heartbeat cases run on a fake clock. A quiet stretch passes a second at a time: one long tick would run the check
// late, and a late check waits rather than judges.
const quiet = seconds => { for (let i = 0; i < seconds; i++) mock.timers.tick(1000) }
function pinging() {
  mock.timers.enable({ apis: ['setTimeout', 'Date'] })
  const { log, stream } = pane()
  stream.start()
  log.source.onopen()
  log.source.emit('reset', {})
  log.source.emit('chat', agent(1, 'hel'))
  mock.timers.tick(50)
  return { log, stream, cleanup: () => { stream.stop(); mock.timers.reset() } }
}

test('a controller that sends no ping is never judged dead by its silence', () => {
  const f = pinging()
  try {
    quiet(600)
    assert.equal(f.log.sources.length, 1)
    assert.equal(f.log.source.closed, false)
    assert.equal(f.log.chat.connection, 'open')
  } finally { f.cleanup() }
})

test('after one ping, 35 seconds with no event replaces the stream once, and the replay leaves each message once', () => {
  const f = pinging()
  try {
    const first = f.log.source
    first.emit('ping', {})
    mock.timers.tick(34000); first.emit('ping', {})
    mock.timers.tick(34000); first.emit('chat', agent(2, 'lo'))
    mock.timers.tick(34999)
    assert.equal(f.log.sources.length, 1)
    assert.equal(f.log.chat.connection, 'open')
    mock.timers.tick(1)
    assert.equal(first.closed, true)
    assert.equal(f.log.sources.length, 2)
    assert.equal(f.log.source.url, '/chat')
    assert.equal(f.log.chat.connection, 'reconnecting')
    assert.equal(f.log.replayed, false)
    assert.equal(f.log.chat.lastSeq, 2, 'what was read stays on screen until the new stream resets it')
    // The new stream starts, as every stream does, with a reset and the whole chat.
    f.log.source.onopen()
    f.log.source.emit('reset', {})
    f.log.source.emit('chat', agent(1, 'hel')); f.log.source.emit('chat', agent(2, 'lo')); f.log.source.emit('chat', agent(3, '!'))
    mock.timers.tick(50)
    assert.equal(f.log.chat.connection, 'open')
    assert.equal(f.log.replayed, true)
    assert.equal(f.log.chat.items.length, 1)
    assert.equal(f.log.chat.items[0].text, 'hello!')
    assert.equal(f.log.chat.lastSeq, 3)
    // The new stream has heard no ping yet, so nothing more is judged.
    quiet(600)
    assert.equal(f.log.sources.length, 2)
  } finally { f.cleanup() }
})

test('a page that slept past the limit waits for the next ping before it judges, and reconnects when none comes', () => {
  const f = pinging()
  try {
    f.log.source.emit('ping', {})
    // The clock moves an hour and no timer runs, as in a phone that was put away; then the late check runs.
    mock.timers.setTime(Date.now() + 60 * 60 * 1000); mock.timers.tick(35000)
    assert.equal(f.log.sources.length, 1)
    mock.timers.tick(19000); f.log.source.emit('ping', {})
    mock.timers.tick(34000)
    assert.equal(f.log.sources.length, 1)
    mock.timers.setTime(Date.now() + 60 * 60 * 1000); mock.timers.tick(1000)
    assert.equal(f.log.sources.length, 1)
    mock.timers.tick(20000)
    assert.equal(f.log.sources.length, 2)
    assert.equal(f.log.chat.connection, 'reconnecting')
  } finally { f.cleanup() }
})

test('a stream the browser reports dropped is left to the browser, and is judged again only after its next ping', () => {
  const f = pinging()
  try {
    f.log.source.emit('ping', {})
    f.log.source.onerror()
    quiet(600)
    assert.equal(f.log.sources.length, 1)
    f.log.source.emit('ping', {})
    mock.timers.tick(35000)
    assert.equal(f.log.sources.length, 2)
  } finally { f.cleanup() }
})

test('a stopped chat stops counting the silence', () => {
  const f = pinging()
  try {
    f.log.source.emit('ping', {})
    f.stream.stop()
    const chat = f.log.chat
    quiet(600)
    assert.equal(f.log.sources.length, 1)
    assert.equal(f.log.chat, chat)
  } finally { f.cleanup() }
})

// A stream the browser closed for good (readyState 2, as after an HTTP error on its retry) is opened again by hand.
test('a stream the browser closed for good is opened again after a delay, and one still retrying is left alone', () => {
  mock.timers.enable({ apis: ['setTimeout'] })
  const { log, stream } = pane()
  try {
    stream.start()
    const first = log.source
    first.onerror()
    mock.timers.tick(REOPEN_MAX_MS * 2)
    assert.equal(log.sources.length, 1, 'a stream the browser is retrying itself is left to it')
    first.readyState = 2
    first.onerror()
    assert.equal(log.chat.connection, 'reconnecting')
    assert.equal(first.closed, true)
    mock.timers.tick(REOPEN_MS * 0.75 - 1)
    assert.equal(log.sources.length, 1, 'not before the delay')
    mock.timers.tick(REOPEN_MS * 0.5 + 1)
    assert.equal(log.sources.length, 2)
    assert.equal(log.source.url, '/chat')
    log.source.emit('reset', {})
    assert.equal(log.chat.connection, 'open')
  } finally { stream.stop(); mock.timers.reset() }
})

test('the delay doubles with each failed attempt up to a cap, and starts again once a stream opens', () => {
  mock.timers.enable({ apis: ['setTimeout'] })
  const { log, stream } = pane()
  try {
    stream.start()
    // How long the next stream took to appear, to within the 100 ms it is measured in.
    const reopenAfter = () => {
      const before = log.source
      before.readyState = 2
      before.onerror()
      let waited = 0
      while (log.source === before && waited < REOPEN_MAX_MS * 2) { mock.timers.tick(100); waited += 100 }
      return waited
    }
    for (let attempt = 0; attempt < 7; attempt++) {
      const base = Math.min(REOPEN_MS * 2 ** attempt, REOPEN_MAX_MS), waited = reopenAfter()
      assert.ok(waited >= base * 0.75 && waited <= base * 1.25 + 100, `attempt ${attempt} waited ${waited} ms, expected about ${base}`)
    }
    log.source.onopen()
    const waited = reopenAfter()
    assert.ok(waited <= REOPEN_MS * 1.25 + 100, `an open stream starts the delay again, waited ${waited} ms`)
  } finally { stream.stop(); mock.timers.reset() }
})

test('stop cancels a reopen that is waiting', () => {
  mock.timers.enable({ apis: ['setTimeout'] })
  const { log, stream } = pane()
  try {
    stream.start()
    log.source.readyState = 2
    log.source.onerror()
    stream.stop()
    mock.timers.tick(REOPEN_MAX_MS * 2)
    assert.equal(log.sources.length, 1, 'no second stream was opened')
  } finally { stream.stop(); mock.timers.reset() }
})

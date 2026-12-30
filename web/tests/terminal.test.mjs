import { test, mock } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const transpile = name => ts.transpileModule(readFileSync(new URL(`../src/lib/terminal/${name}.ts`, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const url = source => `data:text/javascript;base64,${Buffer.from(source).toString('base64')}`
const apiURL = url(transpile('api'))
const { TerminalConnection } = await import(url(transpile('connection').replace("from './api'", `from '${apiURL}'`)))
const { value, percent, fresh, uptime } = await import(url(transpile('health')))
const { readiness, cardReadiness, validTerminalTitle, terminalArchivable, terminalClosed, terminalArchiveBody } = await import(apiURL)
test('pending ends can be hidden without being described as closed', () => {
  for (const state of ['creating', 'running']) assert.equal(terminalArchivable(state), false)
  for (const state of ['end_requested', 'ended', 'exited', 'lost']) assert.equal(terminalArchivable(state), true)
  assert.equal(terminalClosed('end_requested'), false)
  assert.match(terminalArchiveBody('end_requested'), /end request stays queued/)
  assert.match(terminalArchiveBody('end_requested'), /still counts towards its limit/)
  assert.match(terminalArchiveBody('ended'), /closed session/)
})
test('session titles reject terminal controls, format controls and overlong names before creating a retry key',()=>{
  for(const title of ['', '   ', 'a'.repeat(81),'bad\x1btitle','bad\u202etitle','bad\u2028title'])assert.equal(validTerminalTitle(title),false)
  for(const title of ['Root build','Café 💥','a'.repeat(80)])assert.equal(validTerminalTitle(title),true)
})

function fixture() {
  const original = { fetch: globalThis.fetch, WebSocket: globalThis.WebSocket, location: globalThis.location }
  const sockets = [], renders = [], states = [], requests = []
  globalThis.location = { origin: 'https://reet.test', protocol: 'https:' }
  globalThis.fetch = async (path, init) => { requests.push({ path, init }); return new Response(JSON.stringify(path.endsWith('/attachments') ? { ticket: 'ticket0123456789abcdef' } : { sessions: [{ id: 'session0123456789abcdef', state: 'running' }] }), { status: 200 }) }
  class Socket {
    static OPEN = 1
    readyState = 0
    bufferedAmount = 0
    sent = []
    constructor(url) { this.url = url; sockets.push(this) }
    send(data) { if (this.readyState !== 1) throw new Error('closed'); this.sent.push(data) }
    close() { this.readyState = 3; this.onclose?.() }
    open() { this.readyState = 1; this.onopen?.() }
    message(data) { this.onmessage?.({ data }) }
  }
  globalThis.WebSocket = Socket
  const connection = new TerminalConnection({ session: 'session0123456789abcdef', dimensions: () => ({ cols: 80, rows: 24 }), renderer: { write: (bytes, reset, done) => renders.push({ bytes: new Uint8Array(bytes), reset, done }) }, onstate: state => states.push(state) })
  const open = async () => { await connection.connect(); const socket = sockets.at(-1); socket.open(); socket.message('{"type":"ready"}'); return socket }
  return { connection, sockets, renders, states, requests, open, cleanup: () => { connection.dispose(); Object.assign(globalThis, original) } }
}

test('a terminal view refused because its project does not allow YOLO says so and offers no takeover', async () => {
  const f = fixture(), told = []
  try {
    f.connection.options.onstate = (state, message) => told.push([state, message])
    const listing = globalThis.fetch
    const refuse = body => { globalThis.fetch = async (path, init) => path.endsWith('/attachments') ? new Response(JSON.stringify(body), { status: 409 }) : listing(path, init) }
    for (const code of ['project_no_yolo', 'project_no_yolo_unread']) {
      refuse({ error: `Site, ${code}.`, code, field: 'yolo' })
      await f.connection.connect()
      assert.deepEqual(told.at(-1), ['detached', `Site, ${code}.`])
    }
    refuse({ error: 'terminal operation conflicts with current state' })
    await f.connection.connect()
    assert.equal(told.at(-1)[0], 'taken_over')
    assert.equal(f.sockets.length, 0)
  } finally { f.cleanup() }
})

test('terminal input waits for redraw and disconnected keystrokes are never replayed', async () => {
  const f = fixture()
  try {
    assert.equal(f.connection.text('offline'), false)
    const first = await f.open()
    assert.equal(f.connection.text('before redraw'), false)
    first.message(new Uint8Array([27, 91, 72]).buffer)
    assert.equal(f.connection.text('before rendered callback'), false)
    assert.equal(f.renders[0].reset, true)
    f.renders[0].done()
    assert.equal(f.states.at(-1), 'live')
    assert.equal(f.connection.text('sent once'), true)
    first.close()
    assert.equal(f.connection.text('never queued'), false)
    const second = await f.open()
    second.message(new Uint8Array([65]).buffer); f.renders.at(-1).done()
    assert.equal(second.sent.filter(item => item instanceof ArrayBuffer).length, 0)
    assert.match(second.url.href, /^wss:\/\/reet.test\/api\/v2\/terminal\/socket$/)
    assert.equal(second.url.search, '')
    for (const { init } of f.requests) { assert.equal(init.credentials, 'same-origin'); assert.equal(new Headers(init.headers).has('X-Reet-Token'), false); assert.equal(new Headers(init.headers).has('Authorization'), false) }
  } finally { f.cleanup() }
})

test('a resize reports whether it reached the host, so an undelivered size is not treated as sent', async () => {
  const f = fixture()
  try {
    assert.equal(f.connection.resize(54, 30), false)
    const socket = await f.open()
    assert.equal(f.connection.resize(54, 30), false)
    socket.message(new Uint8Array([65]).buffer); f.renders.at(-1).done()
    assert.equal(f.connection.resize(54, 30), true)
    assert.deepEqual(JSON.parse(socket.sent.at(-1)), { type: 'resize', cols: 54, rows: 30 })
  } finally { f.cleanup() }
})

test('UTF-8 output remains bytes across frame boundaries and stale sockets are fenced', async () => {
  const f = fixture()
  try {
    const first = await f.open()
    first.message(new Uint8Array([0xf0, 0x9f]).buffer)
    first.message(new Uint8Array([0x92, 0xa5]).buffer)
    f.renders[0].done(); f.renders[1].done()
    assert.deepEqual([...f.renders[0].bytes, ...f.renders[1].bytes], [0xf0, 0x9f, 0x92, 0xa5])
    await f.open()
    const before = f.renders.length
    first.message(new Uint8Array([88]).buffer)
    assert.equal(f.renders.length, before)
  } finally { f.cleanup() }
})

test('slow renderer and oversized frames detach instead of growing an unbounded queue', async () => {
  const f = fixture()
  try {
    const socket = await f.open()
    for (let i = 0; i < 9; i++) socket.message(new Uint8Array(32768).buffer)
    assert.equal(f.states.at(-1), 'reconnecting')
    assert.equal(f.connection.text('blocked'), false)
    assert.equal(f.renders.length, 1)
  } finally { f.cleanup() }
})

// The heartbeat cases run on a fake clock. Promises are real, so a turn of the event loop lets a reconnect's reads finish.
const turn = () => new Promise(resolve => setImmediate(resolve))
async function heartbeatFixture() {
  mock.timers.enable({ apis: ['setTimeout', 'Date'] })
  const f = fixture()
  const socket = await f.open()
  socket.message(new Uint8Array([65]).buffer); f.renders.at(-1).done()
  assert.equal(f.states.at(-1), 'live')
  return { ...f, socket, cleanup: () => { f.cleanup(); mock.timers.reset() } }
}

test('a terminal asks for pings, and a controller that sends none is never judged dead by its silence', async () => {
  const f = await heartbeatFixture()
  try {
    assert.deepEqual(JSON.parse(f.socket.sent[0]), { ticket: 'ticket0123456789abcdef', heartbeat: true })
    mock.timers.tick(60 * 60 * 1000); await turn()
    assert.equal(f.states.at(-1), 'live')
    assert.equal(f.sockets.length, 1)
    assert.equal(f.connection.text('still sent'), true)
  } finally { f.cleanup() }
})

test('after one ping, 25 seconds with no frame replaces the socket once; a ping or output starts the count again', async () => {
  const f = await heartbeatFixture()
  try {
    f.socket.message('{"type":"ping"}')
    assert.equal(f.states.at(-1), 'live')
    mock.timers.tick(24000); f.socket.message('{"type":"ping"}')
    mock.timers.tick(24000); f.socket.message(new Uint8Array([66]).buffer); f.renders.at(-1).done()
    mock.timers.tick(24999)
    assert.equal(f.states.at(-1), 'live')
    mock.timers.tick(1)
    assert.equal(f.states.at(-1), 'reconnecting')
    assert.equal(f.socket.readyState, 3)
    assert.equal(f.connection.text('lost'), false)
    mock.timers.tick(2000); await turn()
    assert.equal(f.sockets.length, 2)
    // The new socket has heard no ping yet, so nothing more is judged.
    mock.timers.tick(60 * 60 * 1000); await turn()
    assert.equal(f.sockets.length, 2)
  } finally { f.cleanup() }
})

test('a page that slept past the limit waits for the next ping before it judges, and reconnects when none comes', async () => {
  const f = await heartbeatFixture()
  try {
    f.socket.message('{"type":"ping"}')
    // The clock moves an hour and no timer runs, as in a laptop that slept; then the late check runs.
    mock.timers.setTime(Date.now() + 60 * 60 * 1000); mock.timers.tick(25000)
    assert.equal(f.states.at(-1), 'live')
    mock.timers.tick(14000); f.socket.message('{"type":"ping"}')
    mock.timers.tick(24000)
    assert.equal(f.states.at(-1), 'live')
    mock.timers.setTime(Date.now() + 60 * 60 * 1000); mock.timers.tick(1000)
    assert.equal(f.states.at(-1), 'live')
    mock.timers.tick(15000)
    assert.equal(f.states.at(-1), 'reconnecting')
  } finally { f.cleanup() }
})

test('a detached or disposed terminal stops counting the silence', async () => {
  for (const stop of ['detach', 'dispose']) {
    const f = await heartbeatFixture()
    try {
      f.socket.message('{"type":"ping"}')
      f.connection[stop]()
      const states = f.states.length
      mock.timers.tick(60 * 60 * 1000); await turn()
      assert.equal(f.states.length, states)
      assert.equal(f.sockets.length, 1)
    } finally { f.cleanup() }
  }
})

test('health preserves missing readings and distinguishes last-known observations', () => {
  assert.equal(value({ value: null, reason: 'initial_sample' }), null)
  assert.equal(value({ value: 0 }), 0)
  assert.equal(percent({ value: 0 }, { value: 0 }), null)
  assert.equal(percent({ value: 100 }, { value: 25 }), 75)
  assert.equal(fresh({ connection: { connected: true, reportFresh: true, reportAt: 1000 } }, 92000), false)
  assert.equal(fresh({ connection: { connected: false, reportFresh: true, reportAt: 1000 } }, 2000), false)
  assert.equal(uptime(null), '—')
  assert.equal(readiness({ready:true,capabilities:{osUser:'root',terminalControl:true,terminalEnabled:true,readiness:'ready'}}),'')
})

test('a locked machine says so first, whatever else is true of it', () => {
  const locked = 'Locked on the machine. Only someone there can unlock it, with `reet agent unlock`.'
  const caps = {osUser:'root',terminalControl:true,terminalEnabled:false,readiness:'ready'}
  assert.equal(readiness({ready:false,locked:true,capabilities:caps}), locked)
  assert.equal(readiness({ready:true,serverEnabled:false,locked:true,capabilities:{...caps,locked:true}}), locked)
  assert.equal(readiness({ready:true,capabilities:{...caps,terminalEnabled:true,locked:true}}), locked)
  assert.equal(cardReadiness({ready:false,locked:true}), locked)
})

test('a machine card says plainly when the terminal list does not know the machine yet', () => {
  assert.equal(cardReadiness(undefined), "This machine hasn't connected for terminals yet.")
  assert.equal(cardReadiness({ready:true,capabilities:{osUser:'root',terminalControl:true,terminalEnabled:true,readiness:'ready'}}),'')
  assert.equal(cardReadiness({ready:false,capabilities:{osUser:'root',terminalControl:true,terminalEnabled:true,readiness:'ready'}}),'The machine is reconnecting. Existing shells will be kept.')
  assert.equal(readiness(undefined), 'Choose an enrolled machine.')
})

const shortcutsURL = url(transpile('shortcuts').replace("'svelte/store'", JSON.stringify(import.meta.resolve('svelte/store'))))
const { defaults: defaultKeys } = await import(shortcutsURL)
const { terminalShortcut } = await import(url(transpile('keyboard').replace("'./shortcuts'", `'${shortcutsURL}'`)))
test('a Copy or Search that has been changed is on its own key alone, and copying selected text stays', () => {
  const key = (name, code, changes = {}) => ({ type:'keydown',key:name,code,ctrlKey:true,metaKey:false,shiftKey:true,altKey:false,...changes })
  const now = {...defaultKeys(false),copy:{ctrl:false,alt:true,shift:true,meta:false,code:'KeyC'},search:{ctrl:true,alt:false,shift:true,meta:false,code:'KeyG'}}
  assert.equal(terminalShortcut(key('Ç','KeyC',{ctrlKey:false,altKey:true}),false,false,now),'copy')
  assert.equal(terminalShortcut(key('g','KeyG'),false,false,now),'search')
  assert.equal(terminalShortcut(key('c','KeyC'),true,false,now),'terminal')
  assert.equal(terminalShortcut(key('f','KeyF'),false,false,now),'terminal')
  assert.equal(terminalShortcut(key('c','KeyC',{shiftKey:false}),true,false,now),'copy')
  assert.equal(terminalShortcut(key('c','KeyC',{shiftKey:false}),false,false,now),'terminal')
  assert.equal(terminalShortcut(key('g','KeyG',{type:'keyup'}),false,false,now),'terminal')
  // Where they come, both are found by letter: another keyboard layout has C and F on other keys.
  assert.equal(terminalShortcut(key('c','KeyI'),false,false),'copy')
  assert.equal(terminalShortcut(key('f','KeyY'),false,false),'search')
})
test('terminal shortcuts preserve interrupts and editor keys while using native paste exactly once', () => {
  const key = (name, changes = {}) => ({ type:'keydown',key:name,ctrlKey:true,metaKey:false,shiftKey:false,altKey:false,...changes })
  assert.equal(terminalShortcut(key('c'),false,false),'terminal')
  assert.equal(terminalShortcut(key('c'),true,false),'copy')
  assert.equal(terminalShortcut(key('c'),true,true),'terminal')
  assert.equal(terminalShortcut(key('c',{shiftKey:true}),false,false),'copy')
  assert.equal(terminalShortcut(key('c',{ctrlKey:false,metaKey:true}),true,true),'copy')
  for (const mac of [true,false]) for (const shiftKey of [true,false]) assert.equal(terminalShortcut(key('v',{shiftKey}),false,mac),'native-paste')
  assert.equal(terminalShortcut(key('v',{ctrlKey:false,metaKey:true}),false,true),'native-paste')
  for (const name of ['x','a','d','z','Tab','Escape']) assert.equal(terminalShortcut(key(name),false,false),'terminal')
  assert.equal(terminalShortcut(key('v',{type:'keyup'}),false,false),'terminal')
  assert.equal(terminalShortcut(key('v',{altKey:true}),false,false),'terminal')
})
test('the context menu opens from its own key and Shift+F10, never with a command modifier', () => {
  const key = (name, changes = {}) => ({ type:'keydown',key:name,ctrlKey:false,metaKey:false,shiftKey:false,altKey:false,...changes })
  assert.equal(terminalShortcut(key('ContextMenu'),false,false),'context-menu')
  assert.equal(terminalShortcut(key('F10',{shiftKey:true}),false,false),'context-menu')
  for (const changes of [{ctrlKey:true},{metaKey:true},{altKey:true},{shiftKey:true}]) assert.equal(terminalShortcut(key('ContextMenu',changes),false,false),'terminal',JSON.stringify(changes))
  for (const changes of [{ctrlKey:true},{metaKey:true},{altKey:true}]) assert.equal(terminalShortcut(key('F10',{shiftKey:true,...changes}),false,false),'terminal',JSON.stringify(changes))
  assert.equal(terminalShortcut(key('F10'),false,false),'terminal')
  assert.equal(terminalShortcut(key('ContextMenu',{type:'keyup'}),false,false),'terminal')
})
test('manual disconnect survives online/visibility recovery until explicitly reconnecting', async () => {
  const f=fixture()
  try {
    let socket=await f.open();socket.message(new Uint8Array([65]).buffer);f.renders.at(-1).done()
    f.connection.detach()
    const count=f.sockets.length
    f.connection.recover();f.connection.recover()
    assert.equal(f.sockets.length,count)
    assert.equal(f.states.at(-1),'detached')
    assert.equal(f.connection.text('do not replay'),false)
    socket=await f.open();socket.message(new Uint8Array([66]).buffer);f.renders.at(-1).done()
    assert.equal(f.states.at(-1),'live')
  } finally { f.cleanup() }
})

const { createTerminal, TerminalError } = await import(apiURL)
async function withFetch(reply, run) {
  const original = globalThis.fetch, requests = []
  globalThis.fetch = async (path, init) => { requests.push({ path, init }); return reply() }
  try { await run(requests) } finally { globalThis.fetch = original }
}
test('a plain create sends exactly the fields it always sent', async () => {
  await withFetch(() => new Response('{"id":"s"}', { status: 200 }), async requests => {
    await createTerminal('agent1', 'req1', 'Shell', 100, 30)
    await createTerminal('agent1', 'req1', 'Shell', 100, 30, undefined, {})
    await createTerminal('agent1', 'req1', 'Shell', 100, 30, undefined, { tool: '', model: '', dir: '', prompt: '' })
    for (const r of requests) assert.equal(r.init.body, '{"agentId":"agent1","requestId":"req1","title":"Shell","cols":100,"rows":30}')
  })
})
test('a launch create sends only the launch fields that are set', async () => {
  await withFetch(() => new Response('{"id":"s"}', { status: 200 }), async requests => {
    await createTerminal('a', 'r', 'Claude Code', 100, 30, undefined, { tool: 'claude' })
    await createTerminal('a', 'r', 'Claude Code · site', 100, 30, undefined, { tool: 'claude', model: 'opus', dir: '/home/me/site', prompt: 'fix it' })
    assert.deepEqual(JSON.parse(requests[0].init.body), { agentId: 'a', requestId: 'r', title: 'Claude Code', cols: 100, rows: 30, tool: 'claude' })
    assert.deepEqual(JSON.parse(requests[1].init.body), { agentId: 'a', requestId: 'r', title: 'Claude Code · site', cols: 100, rows: 30, tool: 'claude', model: 'opus', dir: '/home/me/site', prompt: 'fix it' })
  })
})
test('a create sends the extra projects only when there are some', async () => {
  await withFetch(() => new Response('{"id":"s"}', { status: 200 }), async requests => {
    const w = [{ projectId: 'p2', label: 'reference' }]
    await createTerminal('a', 'r', 'T', 100, 30, undefined, { tool: 'claude', projectId: 'p1', with: w })
    await createTerminal('a', 'r', 'T', 100, 30, undefined, { tool: 'claude', projectId: 'p1', with: [] })
    assert.deepEqual(JSON.parse(requests[0].init.body).with, w)
    assert.equal('with' in JSON.parse(requests[1].init.body), false)
  })
})
test('a refused create carries the status, the server sentence and its code', async () => {
  const refuse = (status, body) => () => new Response(JSON.stringify(body), { status })
  await withFetch(refuse(422, { error: "That folder isn't available on that machine.", code: 'folder_unavailable', message: "That folder isn't available on that machine.", field: 'dir' }), async () => {
    const e = await createTerminal('a', 'r', 'T', 100, 30, undefined, { tool: 'claude', dir: '/x' }).catch(e => e)
    assert.ok(e instanceof TerminalError)
    assert.equal(e.status, 422); assert.equal(e.code, 'folder_unavailable'); assert.equal(e.message, "That folder isn't available on that machine.")
  })
  await withFetch(refuse(409, { error: 'terminal session limit reached' }), async () => {
    const e = await createTerminal('a', 'r', 'T').catch(e => e)
    assert.equal(e.status, 409); assert.equal(e.code, undefined); assert.equal(e.message, 'terminal session limit reached')
  })
  await withFetch(() => new Response('not json', { status: 502 }), async () => {
    const e = await createTerminal('a', 'r', 'T').catch(e => e)
    assert.equal(e.status, 502); assert.equal(e.code, undefined); assert.equal(e.message, 'The terminal connection is unavailable.')
  })
  await withFetch(refuse(422, { error: 'x', code: 7 }), async () => {
    const e = await createTerminal('a', 'r', 'T').catch(e => e)
    assert.equal(e.code, undefined)
  })
})
const { retrySoftwareBatchMember, skipSoftwareBatchMember, abandonSoftwareBatch } = await import(apiURL)
test('batch decisions send a JSON body so the controller accepts the write', async () => {
  await withFetch(() => new Response('{"id":"b1","members":[]}', { status: 200 }), async requests => {
    await retrySoftwareBatchMember('b1', 1)
    await skipSoftwareBatchMember('b1', 1)
    await abandonSoftwareBatch('b1')
    assert.deepEqual(requests.map(r => r.path), [
      '/api/v2/software/batches/b1/members/1/retry',
      '/api/v2/software/batches/b1/members/1/skip',
      '/api/v2/software/batches/b1/abandon',
    ])
    for (const r of requests) {
      assert.equal(r.init.method, 'POST')
      assert.equal(new Headers(r.init.headers).get('content-type'), 'application/json')
      assert.equal(r.init.body, '{}')
    }
  })
})
test('agents-v2 create preserves selected options and omits false approvals', async () => {
  await withFetch(() => new Response('{"id":"s"}', { status: 200 }), async requests => {
    const launch = { tool:'claude', base:'main', effort:'high', worktree:'0123456789abcdef', project:'reet', yolo:false }
    await createTerminal('a','r','T',100,30,undefined,launch)
    await createTerminal('a','r2','T',100,30,undefined,{ ...launch, yolo:true })
    const body = JSON.parse(requests[0].init.body)
    assert.equal(body.base,'main'); assert.equal(body.effort,'high')
    assert.equal(body.worktree,launch.worktree); assert.equal(body.project,'reet')
    assert.equal('yolo' in body,false)
    assert.equal(JSON.parse(requests[1].init.body).yolo,true)
  })
})

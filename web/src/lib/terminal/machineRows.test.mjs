import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const url = src => `data:text/javascript;base64,${Buffer.from(src).toString('base64')}`
const transpile = (name, rewrite = s => s) => ts.transpileModule(rewrite(readFileSync(new URL(name, import.meta.url), 'utf8')), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { machineRows, machineFacts, machineResources } = await import(url(transpile('./machineRows.ts', s => s
  .replace("'./api'", `'${url(transpile('./api.ts'))}'`)
  .replace("'./health'", `'${url(transpile('./health.ts'))}'`)
  .replace("'../vmHost'", `'${url(transpile('../vmHost.ts'))}'`))))

const caps = { terminalEnabled: true, terminalControl: true, readiness: 'ready' }
const machine = (agentId, over = {}) => ({ agentId, host: agentId, ready: true, serverEnabled: true, capabilities: caps, ...over })
const session = (id, agentId, over = {}) => ({ id, agentId, title: id, state: 'running', createdAt: 1, updatedAt: 1, exitCode: null, ...over })
const rows = (machines, over = {}) => machineRows(machines, over.vms ?? [], over.sessions ?? [], new Set(over.onDesk ?? []), over.health, over.now ?? 1_000_000)
const reading = (agentId, cpu, reportAt) => ({ agentId, host: agentId, state: 'online', connection: { connected: true, reportFresh: true, reportAt, missedProbes: 0, reconnects: 0, path: '', report: { cpuPercent: { value: cpu } } } })

test('machines a shell can start on come first, each group in the order given', () => {
  assert.deepEqual(rows([machine('pi', { ready: false }), machine('studio'), machine('old', { ready: false }), machine('hetzner')]).map(r => r.agentId), ['studio', 'hetzner', 'pi', 'old'])
})

test('a machine that cannot start a shell says why, in a word and in a sentence', () => {
  const [ready, offline, locked, off] = rows([machine('studio'), machine('pi', { ready: false }), machine('vault', { ready: false, locked: true }), machine('nas', { ready: false, capabilities: { ...caps, terminalEnabled: false } })])
  assert.deepEqual([ready.word, ready.why], ['', ''])
  assert.deepEqual([offline.word, offline.why], ['offline', 'pi is not reporting. Try again once it is back.'])
  assert.equal(locked.word, 'locked')
  assert.match(locked.why, /locked/i)
  assert.deepEqual([off.word, off.why], ['terminals off', 'Enable terminal access locally on this machine.'])
})

test('only live plain shells that are on no desk are listed under a machine', () => {
  const sessions = [session('shell', 'studio'), session('agent', 'studio', { tool: 'claude' }), session('chat', 'studio', { structured: true }),
    session('over', 'studio', { state: 'ended' }), session('held', 'studio'), session('marked', 'studio', { onDesk: true }), session('other', 'hetzner')]
  const [studio, hetzner] = rows([machine('studio'), machine('hetzner')], { sessions, onDesk: ['held'] })
  assert.deepEqual(studio.shells.map(s => s.id), ['shell'])
  assert.deepEqual(hetzner.shells.map(s => s.id), ['other'])
})

test("a microVM's shell is listed under the machine that runs it", () => {
  const [studio] = rows([machine('studio')], { vms: [machine('vm1', { host: 'quiet-otter.studio', parentId: 'studio' })], sessions: [session('inside', 'vm1')] })
  assert.deepEqual(studio.shells.map(s => s.id), ['inside'])
})

test("a machine's figures are shown only while its reading is recent", () => {
  const now = 1_000_000, of = at => rows([machine('studio')], { now, health: { serverNow: now, machines: [{ ...reading('studio', 61.8, at), capabilities: { vmHost: { maxVMs: 3, cpus: 2, memoryMiB: 4096, diskGiB: 20, running: 2 } } }] } })[0].resources.map(r => `${r.label} ${r.count ?? r.used}`)
  assert.deepEqual(of(now - 5_000), ['CPU 61', 'microVMs 2 of 3'])
  assert.deepEqual(of(now - 90_001), [])
  assert.deepEqual(rows([machine('studio')])[0].resources, [])
})


test('machine card facts show CPU, memory and disk from a fresh report, and leave out missing figures', () => {
  const now = 1_000_000
  const healthy = over => ({ cpuPercent: { value: 38.8 }, memory: { totalBytes: { value: 100 }, availableBytes: { value: 25 } }, disk: { totalBytes: { value: 200 }, availableBytes: { value: 50 } }, ...over })
  const machineWith = (report, reportAt = now - 5_000) => ({ agentId: 'studio', host: 'studio', state: 'online', connection: { connected: true, reportFresh: true, reportAt, missedProbes: 0, reconnects: 0, path: '', report } })
  assert.equal(machineFacts('me', machineWith(healthy()), now), 'me · CPU 38% · Memory 75% · Disk 75%')
  assert.equal(machineFacts(undefined, machineWith(healthy({ disk: undefined })), now), 'CPU 38% · Memory 75%')
  assert.equal(machineFacts('me', machineWith(healthy({ disk: { totalBytes: { value: null, reason: 'collection_failed' }, availableBytes: { value: null, reason: 'collection_failed' } } })), now), 'me · CPU 38% · Memory 75%')
  assert.equal(machineFacts('me', machineWith(healthy({ disk: { totalBytes: { value: 0 }, availableBytes: { value: 0 } } })), now), 'me · CPU 38% · Memory 75%')
  assert.equal(machineFacts('me', machineWith(healthy(), now - 100_000), now), 'me', 'a stale report shows no figures')
  assert.equal(machineFacts('me', undefined, now), 'me')
})

test('machineResources returns structured readings with load levels and disk pressure', () => {
  const now = 1_000_000
  const report = {
    cpuPercent: { value: 3.7 },
    memory: { totalBytes: { value: 1000 }, availableBytes: { value: 160 } },
    disk: { totalBytes: { value: 1000 }, availableBytes: { value: 40 } },
  }
  const machineWith = (over = {}) => ({
    agentId: 'studio', host: 'studio', state: 'online',
    connection: { connected: true, reportFresh: true, reportAt: now - 5_000, missedProbes: 0, reconnects: 0, path: '', report },
    ...over,
  })
  assert.deepEqual(machineResources(machineWith(), now), [
    { label: 'CPU', used: 3, level: 'normal' },
    { label: 'Memory', used: 84, level: 'high' },
    { label: 'Disk', used: 96, level: 'critical' },
  ])
  const lowDisk = machineWith({
    connection: { connected: true, reportFresh: true, reportAt: now - 5_000, missedProbes: 0, reconnects: 0, path: '', report: { ...report, disk: { totalBytes: { value: 1000 }, availableBytes: { value: 260 } } } },
    storage: [{ mount: '/', pressure: 'low', bytes: { totalBytes: { value: 1000 }, availableBytes: { value: 260 } } }],
  })
  assert.deepEqual(machineResources(lowDisk, now)[2], { label: 'Disk', used: 74, level: 'high' })
  assert.deepEqual(machineResources(machineWith({ connection: { connected: true, reportFresh: true, reportAt: now - 100_000, missedProbes: 0, reconnects: 0, path: '', report } }), now), [])
  assert.deepEqual(machineResources(undefined, now), [])
})

test("a machine's card counts its microVMs while it is connected to say", () => {
  const with_ = (vmHost, connected = true) => { const r = reading('studio', 25, 1_000_000); return { ...r, capabilities: { vmHost }, connection: { ...r.connection, connected } } }
  const at = (...args) => machineFacts('dev', with_(...args), 1_000_000)
  const limits = { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20 }
  assert.equal(at({ ...limits, running: 2 }), 'dev · CPU 25% · microVMs 2 of 2')
  assert.equal(at(limits), 'dev · CPU 25%')
  assert.equal(at({ ...limits, running: 2 }, false), 'dev')
  assert.deepEqual(machineResources(with_({ ...limits, running: 1 }), 1_000_000)[1], { label: 'microVMs', used: 50, level: 'normal', count: '1 of 2' })
  assert.equal(machineResources(with_({ ...limits, running: 2 }), 1_000_000)[1].level, 'high')
})

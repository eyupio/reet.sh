import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./vmHost.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { vmHostOff, vmHostLine, vmHostMissing, vmHostDetail, vmsOf, vmCount, sessionMachines, vmChoice, inVMFor } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

const limits = { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20 }
const ago = at => `at ${at}`

test('a machine that reports nothing about VMs gets no line', () => {
  assert.equal(vmHostLine(undefined, ago), '')
  assert.deepEqual(vmHostMissing(undefined), [])
  assert.equal(vmHostDetail(undefined), '')
})

test('a machine that sends no report has VMs off, when its reet has VMs at all', () => {
  // vmEnd is sent by a reet that has the VM code, with terminal access on, whether VMs are on or off.
  assert.equal(vmHostOff({ os: 'linux', vmEnd: true }), 'off')
  assert.equal(vmHostOff({ os: 'darwin', vmEnd: true }), 'not-linux')
  assert.equal(vmHostOff({ os: 'linux', vmEnd: true, vmHost: { ...limits } }), undefined, 'it says for itself')
  assert.equal(vmHostOff({ os: 'linux' }), undefined, 'an older reet, or terminal access off, says nothing about VMs')
  assert.equal(vmHostOff(undefined), undefined)
})

test('a machine that can host VMs says so, with its template\'s age when it gave one', () => {
  assert.equal(vmHostLine({ ...limits }, ago), 'Can run VMs')
  assert.equal(vmHostLine({ ...limits, missing: [] }, ago), 'Can run VMs')
  assert.equal(vmHostLine({ ...limits, templateAt: 1795000000 }, ago), 'Can run VMs · template made at 1795000000000')
})

test('a machine that cannot yet says so and lists why, a dozen reasons at most', () => {
  const report = { ...limits, templateAt: 1795000000, missing: ['passt is not installed.', 'There is no template yet.'] }
  assert.equal(vmHostLine(report, ago), 'Cannot run VMs yet')
  assert.deepEqual(vmHostMissing(report), ['passt is not installed.', 'There is no template yet.'])
  assert.equal(vmHostMissing({ ...limits, missing: Array.from({ length: 30 }, (_, i) => `reason ${i}`) }).length, 12)
  assert.equal(vmHostDetail(report), '')
})

test('the detail gives the limits, and the names of the sign-ins when there are any', () => {
  assert.equal(vmHostDetail({ ...limits }), 'Up to 2 VMs at once, each with 2 CPUs, 4 GiB of memory and a disk of up to 20 GiB.')
  assert.equal(vmHostDetail({ maxVMs: 1, cpus: 1, memoryMiB: 1536, diskGiB: 5, signIns: ['A_KEY', 'GH_TOKEN'] }),
    'Up to 1 VM at once, with 1 CPU, 1.5 GiB of memory and a disk of up to 5 GiB. Each VM is handed A_KEY and GH_TOKEN when it starts.')
  assert.equal(vmHostDetail({ ...limits, signIns: ['A', 'B', 'C'] }),
    'Up to 2 VMs at once, each with 2 CPUs, 4 GiB of memory and a disk of up to 20 GiB. Each VM is handed A, B and C when it starts.')
})

test('a host lists its own VMs by their own names, and counts them in words', () => {
  const vms = [
    { id: 'b', host: 'vm-9c02.studio', parentId: 'studio-id' },
    { id: 'x', host: 'vm-77d0.homelab.example', parentId: 'homelab-id' },
    { id: 'a', host: 'vm-a41f.studio', parentId: 'studio-id' },
    { id: 'm', host: 'laptop' },
  ]
  assert.deepEqual(vmsOf(vms, 'studio-id'), [{ id: 'b', name: 'vm-9c02' }, { id: 'a', name: 'vm-a41f' }])
  assert.deepEqual(vmsOf(vms, 'homelab-id'), [{ id: 'x', name: 'vm-77d0' }])
  assert.deepEqual(vmsOf(vms, 'laptop-id'), [])
  assert.deepEqual(vmsOf(undefined, 'studio-id'), [])
  assert.deepEqual(vmsOf(vms, ''), [])
  assert.equal(vmCount(1), '1 VM')
  assert.equal(vmCount(3), '3 VMs')
})

test('a kept VM says so, with its size and its reason', () => {
  const vms = [
    { id: 'k', host: 'vm-a41f.studio', parentId: 'studio-id', keptAt: 1765800000, keptBecause: 'It has 2 commits that were not pushed.', keptBytes: 1288490189 },
    { id: 'n', host: 'vm-b000.studio', parentId: 'studio-id', keptAt: 1765800000 },
    { id: 'r', host: 'vm-c000.studio', parentId: 'studio-id', keptBecause: 'left from before', keptBytes: 5 },
  ]
  assert.deepEqual(vmsOf(vms, 'studio-id'), [
    { id: 'k', name: 'vm-a41f', kept: { because: 'It has 2 commits that were not pushed.', bytes: 1288490189 } },
    // The host was not heard, so no size is known.
    { id: 'n', name: 'vm-b000', kept: { because: '', bytes: 0 } },
    // Only a VM that says when it was kept is a kept one.
    { id: 'r', name: 'vm-c000' },
  ])
})

test('a session\'s machines are the machines and the VMs sessions run on, each VM named for its host', () => {
  const studio = { agentId: 'm1', host: 'studio', ready: true }
  const on = ids => ids.map(agentId => ({ agentId }))
  const vms = [
    { agentId: 'v1', host: 'vm-a41f.studio', parentId: 'm1', ready: true },
    { agentId: 'v2', host: 'vm-9c02~a1b2c3.home.lab', parentId: 'm2', ready: false, gone: true },
    { agentId: 'v3', host: 'odd', parentId: 'm1', ready: false },
  ]
  const out = sessionMachines([studio], vms, on(['v1', 'v2', 'v3', 'v1', 'm1']))
  assert.deepEqual(out.map(m => m.host),
    ['studio', 'studio · reet microVM', 'home.lab · reet microVM, destroyed', 'odd · reet microVM'])
  assert.equal(out[1].ready, true)
  assert.equal(out[1].parentId, 'm1')
  // A VM no session is on is nobody's machine here: it would only be one more name in a filter.
  assert.deepEqual(sessionMachines([studio], vms, on(['v2'])).map(m => m.agentId), ['m1', 'v2'])
  assert.deepEqual(sessionMachines([studio], vms, []).map(m => m.agentId), ['m1'])
})

test('no VMs, or a controller that names none, is the machines alone', () => {
  const machines = [{ agentId: 'm1', host: 'studio' }]
  assert.deepEqual(sessionMachines(machines, undefined, [{ agentId: 'v1' }]), machines)
  assert.deepEqual(sessionMachines(machines, [], [{ agentId: 'v1' }]), machines)
})

const able = { vmMake: true, vmEnd: true, vmHost: { ...limits, signIns: ['GH_TOKEN'] } }
const fresh = 'A fresh reet microVM from this machine\'s template. Nothing else on studio is visible to it.'

test('a repository from GitHub starts in a microVM when it was asked for, or the machine is VM only', () => {
  const only = { ...able, vmHost: { ...able.vmHost, only: true } }
  assert.equal(inVMFor({ host: 'studio', capabilities: able }, true, false), false)
  assert.equal(inVMFor({ host: 'studio', capabilities: able }, true, true), true)
  assert.equal(inVMFor({ host: 'studio', capabilities: only }, true, false), true)
  // Not for a saved folder, a machine that cannot make one, or one that says nothing about VMs.
  assert.equal(inVMFor({ host: 'studio', capabilities: able }, false, true), false)
  assert.equal(inVMFor({ host: 'studio', capabilities: { ...able, vmMake: false } }, true, true), false)
  assert.equal(inVMFor({ host: 'studio' }, true, true), false)
  assert.equal(inVMFor(undefined, true, true), false)
})

test('a machine that says nothing about VMs gets no choice and no line at a start', () => {
  assert.equal(vmChoice(undefined, true), undefined)
  assert.equal(vmChoice({ host: 'studio' }, true), undefined)
  assert.equal(vmChoice({ host: 'studio', capabilities: { vmMake: true, vmEnd: true } }, true), undefined)
})

test('a machine that cannot run VMs yet says its first reason in place of the choice', () => {
  const missing = { ...able, vmHost: { ...limits, missing: ['There is no template yet.', 'passt is not installed.'] } }
  assert.deepEqual(vmChoice({ host: 'studio', capabilities: missing }, true), { offer: false, line: 'studio cannot run reet microVMs yet. There is no template yet.' })
  assert.deepEqual(vmChoice({ host: 'studio', capabilities: { ...missing, vmHost: { ...limits, missing: ['no template'] } } }, true),
    { offer: false, line: 'studio cannot run reet microVMs yet. no template.' })
})

test('a machine whose reet cannot make a VM and end it for a start says it needs a newer reet', () => {
  for (const caps of [{ ...able, vmMake: false }, { ...able, vmEnd: undefined }])
    assert.deepEqual(vmChoice({ host: 'studio', capabilities: caps }, true), { offer: false, line: 'studio needs a newer reet to start a session in a reet microVM.' })
})

test('a machine set to VM only offers no start on itself, and says so', () => {
  const only = { ...able, vmHost: { ...able.vmHost, only: true } }
  const insists = 'studio is set to VM only, so agents start there in a reet microVM and not on the machine itself.'
  assert.deepEqual(vmChoice({ host: 'studio', capabilities: only }, true), { offer: true, only: true, line: `${fresh} ${insists}` })
  // With no repository on GitHub there is nowhere on it for the session to start.
  assert.deepEqual(vmChoice({ host: 'studio', capabilities: only }, false),
    { offer: false, only: true, line: 'studio is set to VM only, and a reet microVM needs a repository on GitHub. Choose From GitHub to start there.' })
  assert.equal(vmHostDetail({ ...limits, only: true }), 'Up to 2 VMs at once, each with 2 CPUs, 4 GiB of memory and a disk of up to 20 GiB. VM only: agents start in its VMs and not on the machine itself.')
})

test('a VM is offered only for a repository on GitHub', () => {
  assert.deepEqual(vmChoice({ host: 'studio', capabilities: able }, false), { offer: false, line: 'A reet microVM needs a repository on GitHub. Choose From GitHub to start in one.' })
  assert.deepEqual(vmChoice({ host: 'studio', capabilities: able }, true), { offer: true, line: fresh })
})

test('a host that hands its VMs no GitHub sign-in says what that costs', () => {
  for (const signIns of [undefined, [], ['A_KEY']])
    assert.deepEqual(vmChoice({ host: 'studio', capabilities: { ...able, vmHost: { ...limits, signIns } } }, true),
      { offer: true, line: `${fresh} Its microVMs are handed no GitHub sign-in, so only a public repository can be cloned and nothing can be pushed.` })
})

import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./vmHost.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { vmHostOff, vmHostLine, vmHostMissing, vmHostDetail, vmAgentsLine, vmsOf, vmCount, vmEndWarning, sessionMachines, vmChoice, withoutVMProjects, vmUse, vmFullLine, vmLimitsForm, vmLimitsChanged, yoloRule } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

const limits = { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20 }
const ago = at => `at ${at}`

test('a machine that reports nothing about VMs gets no line', () => {
  assert.equal(vmHostLine(undefined, ago), '')
  assert.deepEqual(vmHostMissing(undefined), [])
  assert.equal(vmHostDetail(undefined), '')
})

test('ending a session warns only when a live VM would go with it', () => {
  const machines = [{ agentId: 'a1' }, { agentId: 'vm-1', parentId: 'a1' }, { agentId: 'vm-2', parentId: 'a1', gone: true }]
  assert.match(vmEndWarning('vm-1', machines), /microVM.*push any work you want to keep/)
  for (const id of ['a1', 'vm-2', 'unknown']) assert.equal(vmEndWarning(id, machines), '')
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

test('a VM that went quiet without being kept is down, so it can be started again', () => {
  const vms = [
    { id: 'a', host: 'vm-1.studio', parentId: 's', lastSeen: 100 },
    { id: 'b', host: 'vm-2.studio', parentId: 's', lastSeen: 300 },
    { id: 'c', host: 'vm-3.studio', parentId: 's', lastSeen: 100, keptAt: 1 },
  ]
  assert.deepEqual(vmsOf(vms, 's', 200).map(vm => [vm.name, !!vm.down, !!vm.kept]), [['vm-1', true, false], ['vm-2', false, false], ['vm-3', false, true]])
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

const gh = { repo: 'o/r', folder: false }

test('a start with no machine gets no choice, and one with a machine always gets an answer', () => {
  assert.equal(vmChoice(undefined, gh), undefined)
  assert.equal(vmChoice({ host: 'studio' }, gh).offer, false)
})

const at = (caps, what = gh) => vmChoice({ host: 'studio', capabilities: caps }, what)
const none = { repo: '', folder: false }

test('a machine that cannot run VMs yet says its first reason in place of the choice', () => {
  const missing = { ...able, vmHost: { ...limits, missing: ['There is no template yet.', 'passt is not installed.'] } }
  assert.equal(at(missing).line, 'studio cannot run reet microVMs yet. There is no template yet.')
  assert.equal(at({ ...missing, vmHost: { ...limits, missing: ['no template'] } }).why, 'studio cannot run reet microVMs yet. no template.')
})

test('a machine whose reet cannot make a VM and end it for a start says it needs a newer reet', () => {
  for (const caps of [{ ...able, vmMake: false }, { ...able, vmEnd: undefined }])
    assert.equal(at(caps).why, 'studio needs a newer reet to start a session in a reet microVM.')
})

test('a machine set to VM only offers no start on itself, and says so', () => {
  const only = { ...able, vmHost: { ...able.vmHost, only: true } }
  const insists = 'studio is set to VM only, so agents start there in a reet microVM and not on the machine itself.'
  const offered = at(only)
  assert.deepEqual([offered.offer, offered.only, offered.line], [true, true, `${fresh} ${insists}`])
  // With no source there is nowhere for the session to start.
  assert.deepEqual([at(only, none).offer, at(only, none).only], [false, true])
  assert.equal(vmHostDetail({ ...limits, only: true }), 'Up to 2 VMs at once, each with 2 CPUs, 4 GiB of memory and a disk of up to 20 GiB. VM only: agents start in its VMs and not on the machine itself.')
})

test('a project that keeps its agents to microVMs leaves the machine itself no choice, and is named as why', () => {
  const site = { name: 'Site', isolation: 'vm' }
  const rule = 'Site only lets agents work in a microVM.'
  const offered = at(able, { ...gh, agentIn: site })
  assert.deepEqual([offered.offer, offered.only, offered.line], [true, true, `${fresh} ${rule}`])
  const refused = at(undefined, { ...gh, agentIn: site })
  assert.deepEqual([refused.offer, refused.only], [false, true])
  assert.equal(refused.why, `${rule} ${at(undefined).why}`)
  assert.equal(at(able, { ...gh, agentIn: { ...site, isolation: 'worktree' } }).only, undefined)
})

test('a project that does not allow YOLO is named as why, and any other says nothing', () => {
  assert.equal(yoloRule({ name: 'Site', noYolo: true }), 'Site does not allow YOLO.')
  for (const project of [{ name: 'Site', noYolo: false }, { name: 'Site' }, undefined]) assert.equal(yoloRule(project), '')
  // With Allow YOLO off in Settings no project allows it; not known is not off.
  assert.equal(yoloRule({ name: 'Site', noYolo: true }, false), 'Site does not allow YOLO.')
  assert.equal(yoloRule({ name: 'Site' }, false), 'An owner or admin can allow YOLO for this account in Settings.')
  assert.equal(yoloRule(undefined, false), 'An owner or admin can allow YOLO for this account in Settings.')
  for (const allowed of [true, undefined]) assert.equal(yoloRule({ name: 'Site' }, allowed), '')
})

test('a VM is offered only when there is a source for its code', () => {
  assert.equal(at(able, none).why, 'Choose a project, or From GitHub, to start in a reet microVM.')
  assert.deepEqual([at(able).offer, at(able).line, at(able).why], [true, fresh, ''])
})

test('a host that hands its VMs no GitHub sign-in says what that costs', () => {
  for (const signIns of [undefined, [], ['A_KEY']])
    assert.equal(at({ ...able, vmHost: { ...limits, signIns } }).line, `${fresh} Its microVMs are handed no GitHub sign-in, so only a public repository can be cloned and nothing can be pushed.`)
})

test('vmChoice says why for every way it says no', () => {
  const cases = JSON.parse(readFileSync(new URL('../../../internal/api/testdata/vm_choice.json', import.meta.url), 'utf8'))
  for (const c of cases) {
    const got = vmChoice({ host: c.host, capabilities: c.capabilities }, c.what)
    assert.equal(got.offer, c.offer, c.name)
    assert.equal(got.only, c.only, c.name)
    assert.equal(got.from, c.from, c.name)
    assert.equal(got.why, c.why, c.name)
    assert.deepEqual(got.sources.map(x => x.id), c.sources, c.name)
    assert.deepEqual(Object.fromEntries(got.sources.filter(x => x.off).map(x => [x.id, x.off])), c.off, c.name)
    if (!got.offer) assert.notEqual(got.why, '', c.name)
  }
})

test('a template that lacks agents the machine has says which, and what the machine is doing about it', () => {
  assert.equal(vmAgentsLine(undefined), '')
  assert.equal(vmAgentsLine({ ...limits, agents: ['claude'] }), '')
  assert.equal(vmAgentsLine({ ...limits, lacks: ['codex', 'opencode', 'copilot'] }), 'The template lacks Codex, OpenCode and GitHub Copilot, which this machine has.')
  assert.equal(vmAgentsLine({ ...limits, lacks: ['codex'], rebuilding: true }), 'Adding Codex to the template now. A VM started before that is done does not have it.')
  assert.equal(vmAgentsLine({ ...limits, rebuilding: true }), 'Making the template again. A VM started before that is done is made from the old one.')
  assert.equal(vmAgentsLine({ ...limits, rebuildFailed: 'The template could not be made again: KVM is off.' }), 'New VMs are made from the template it already has.')
  assert.equal(vmHostDetail({ ...limits, agents: ['claude', 'codex'] }), 'Up to 2 VMs at once, each with 2 CPUs, 4 GiB of memory and a disk of up to 20 GiB. Its template has Claude Code and Codex.')
})

test('projects on microVMs are left out of the project choices', () => {
  const projects = [{ id: 'p1', host: 'studio' }, { id: 'p2', host: 'vm-1', onVm: true }, { id: 'p3', host: 'vm-2' }]
  assert.deepEqual(withoutVMProjects(projects).map(p => p.id), ['p1', 'p3'])
  assert.deepEqual(withoutVMProjects([]), [])
})

test('how many VM places are taken is said before a start, and a full machine says what to do', () => {
  assert.equal(vmUse(limits), undefined)
  assert.equal(vmUse({ ...limits, running: 1, missing: ['KVM is off.'] }), undefined)
  assert.deepEqual(vmUse({ ...limits, running: 0 }), { running: 0, max: 2, full: false })
  const of = running => at({ ...able, vmHost: { ...able.vmHost, running } })
  assert.equal(at(able).use, undefined)
  assert.deepEqual(of(1).use, { text: '1 of 2 reet microVMs running on studio.', full: false })
  assert.deepEqual(of(2).use, { text: 'studio is running 2 of 2 reet microVMs, so another cannot start. End one, or raise the limit on Machines.', full: true })
  // The count can be seconds old, so the choice stays offered.
  assert.equal(of(2).offer, true)
  assert.equal(vmFullLine('studio', { ...limits, running: 1 }), '')
  assert.match(vmFullLine('studio', { ...limits, running: 1 }, 2), /so 2 more cannot start/)
})

test('only the limits that were changed are sent, with memory in MiB', () => {
  const was = vmLimitsForm({ ...limits, memoryMiB: 1000 })
  assert.deepEqual(vmLimitsChanged(was, { ...was }), {})
  assert.deepEqual(vmLimitsChanged(was, { ...was, maxVMs: 4 }), { maxVMs: 4 })
  assert.deepEqual(vmLimitsChanged(was, { ...was, memoryGiB: 1.5 }), { memoryMiB: 1536 })
})

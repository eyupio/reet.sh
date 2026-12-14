import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const source = ts.transpileModule(readFileSync(new URL('./vmHost.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { vmHostLine, vmHostMissing, vmHostDetail } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`)

const limits = { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20 }
const ago = at => `at ${at}`

test('a machine that reports nothing about VMs gets no line', () => {
  assert.equal(vmHostLine(undefined, ago), '')
  assert.deepEqual(vmHostMissing(undefined), [])
  assert.equal(vmHostDetail(undefined), '')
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

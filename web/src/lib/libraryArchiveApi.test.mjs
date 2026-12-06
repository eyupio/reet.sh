import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

// The library archive's client functions: the export is a download, and the import sends the file as it is, marked
// so the server knows it is an import and not a form another website posted.
const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const dataUrl = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const stub = dataUrl('export const inflight = { begin() { return () => {} } }')
const api = await import(dataUrl(compile('./api.ts').replace(/(['"])\.\/inflight\1/, JSON.stringify(stub))))
globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} }

function replying(status, body, type = 'application/json') {
  const calls = []
  globalThis.fetch = async (url, init) => {
    calls.push({ url: String(url), init })
    return new Response(typeof body === 'string' ? body : JSON.stringify(body), { status, headers: { 'Content-Type': type } })
  }
  return calls
}

test('exportLibraryArchive downloads the archive', async () => {
  const calls = replying(200, 'archive-bytes', 'application/gzip')
  const blob = await api.exportLibraryArchive()
  assert.equal(calls[0].url, '/api/v2/skills/export')
  assert.equal(await blob.text(), 'archive-bytes')
})

test('importLibraryArchive sends the file as gzip with the import marker', async () => {
  const calls = replying(200, { restored: 2, withFiles: 1, skipped: [], refused: [] })
  const file = new Blob(['gz'], { type: '' })
  const r = await api.importLibraryArchive(file)
  assert.deepEqual(r, { restored: 2, withFiles: 1, skipped: [], refused: [] })
  assert.equal(calls[0].url, '/api/v2/skills/import')
  assert.equal(calls[0].init.method, 'POST')
  assert.equal(calls[0].init.body, file)
  const headers = new Headers(calls[0].init.headers)
  assert.equal(headers.get('Content-Type'), 'application/gzip')
  assert.equal(headers.get('X-Reet-Import'), '1')
})

test('a refused archive carries the server sentence', async () => {
  replying(400, { error: 'The archive is damaged or cut short.' })
  await assert.rejects(api.importLibraryArchive(new Blob(['x'])), e => e.message === 'The archive is damaged or cut short.')
})

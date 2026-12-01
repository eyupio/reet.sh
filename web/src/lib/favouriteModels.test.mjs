import { readFileSync } from 'node:fs'
import { test, mock } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

// The favourites every model picker shares: how a read fails, and that a star beats an older read. The module is compiled
// as the app builds it; the API it calls is stood in for, and each call waits until the test answers it.
const dataUrl = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const api = dataUrl(`export class UnauthorizedError extends Error {}
const call = (name, args) => globalThis.__favouriteServer(name, args)
export const listModelFavourites = (...args) => call('list', args)
export const addModelFavourite = (...args) => call('add', args)
export const removeModelFavourite = (...args) => call('remove', args)
export const setModelFavouriteDefault = (...args) => call('default', args)`)
const source = ts.transpileModule(readFileSync(new URL('./favouriteModels.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
  .replace("'./api'", JSON.stringify(api))
const { FAVOURITES_UNREAD, READ_LIMIT_MS, createFavouriteModels } = await import(dataUrl(source))
const { UnauthorizedError } = await import(api)

function server() {
  const calls = []
  globalThis.__favouriteServer = (name, args) => new Promise((resolve, reject) => calls.push({ name, args, resolve, reject }))
  return calls
}
const settle = () => new Promise(resolve => setImmediate(resolve))
const fav = (tool, model, agentDefault = false) => ({ tool, model, agentDefault })
const answer = (...favourites) => ({ version: 1, favourites })
function picker() {
  const state = { list: [], note: '', signedOut: [], life: new AbortController() }
  const favs = createFavouriteModels({
    signal: state.life.signal,
    list: () => state.list,
    setList: next => { state.list = next },
    setNote: note => { state.note = note },
    onsignedout: e => state.signedOut.push(e),
  })
  return { state, favs }
}
const models = state => state.list.map(f => f.model)

test('a read replaces the list and clears the note', async () => {
  const calls = server()
  const { state, favs } = picker()
  state.note = 'old'
  const read = favs.load()
  calls[0].resolve(answer(fav('claude', 'opus')))
  assert.equal(await read, true)
  assert.deepEqual(state.list, [fav('claude', 'opus')])
  assert.equal(state.note, '')
})

test('a star pressed while a read is out wins over the older list', async () => {
  const calls = server()
  const { state, favs } = picker()
  const read = favs.load()
  const starring = favs.star('claude', 'opus', false)
  assert.deepEqual(models(state), ['opus'], 'the star is shown at once')
  await settle()
  calls[1].resolve(answer(fav('claude', 'opus')))
  await starring
  calls[0].resolve(answer())
  assert.equal(await read, false, 'the read knows it was overtaken')
  assert.deepEqual(models(state), ['opus'])
})

test('a read a star overtook leaves no note when it fails', async () => {
  const calls = server()
  const { state, favs } = picker()
  const read = favs.load()
  const starring = favs.star('claude', 'opus', false)
  calls[0].reject(new Error('down'))
  assert.equal(await read, false)
  assert.equal(state.note, '')
  await settle()
  calls[1].resolve(answer(fav('claude', 'opus')))
  await starring
})

test('an older answer from the server never replaces a newer star', async () => {
  const calls = server()
  const { state, favs } = picker()
  const first = favs.star('claude', 'opus', false)
  const second = favs.star('claude', 'sonnet', false)
  await settle()
  assert.equal(calls.length, 1, 'the server is asked in order')
  calls[0].resolve(answer(fav('claude', 'opus')))
  await first
  assert.deepEqual(models(state), ['opus', 'sonnet'], 'the answer to the first star does not take the second away')
  await settle()
  calls[1].resolve(answer(fav('claude', 'opus'), fav('claude', 'sonnet')))
  await second
  assert.deepEqual(models(state), ['opus', 'sonnet'])
})

test('a 401 on the read goes to the signed-out handler and leaves no note', async () => {
  const calls = server()
  const { state, favs } = picker()
  const read = favs.load()
  calls[0].reject(new UnauthorizedError())
  await read
  assert.equal(state.signedOut.length, 1)
  assert.ok(state.signedOut[0] instanceof UnauthorizedError)
  assert.equal(state.note, '')
})

test('any other failure on the read leaves the note and does not sign out, and a read that never answers fails after ten seconds', async () => {
  const calls = server()
  const { state, favs } = picker()
  const read = favs.load()
  calls[0].reject(new Error('500 Internal Server Error'))
  await read
  assert.equal(state.note, FAVOURITES_UNREAD)
  assert.deepEqual(state.signedOut, [])
  state.note = ''
  mock.timers.enable({ apis: ['setTimeout'] })
  try {
    const slow = favs.load()
    mock.timers.tick(READ_LIMIT_MS)
    await slow
  } finally { mock.timers.reset() }
  assert.equal(state.note, FAVOURITES_UNREAD)
  assert.deepEqual(state.signedOut, [])
})

test('a refused star puts back only its own row and says why', async () => {
  const calls = server()
  const { state, favs } = picker()
  state.list = [fav('claude', 'opus')]
  const starring = favs.star('claude', 'opus', true)
  assert.deepEqual(state.list, [], 'the unstar is shown at once')
  await settle()
  state.list = [fav('claude', 'sonnet')]
  calls[0].reject(new Error('That model cannot be changed.'))
  await starring
  assert.deepEqual(models(state), ['sonnet', 'opus'])
  assert.equal(state.note, 'That model cannot be changed.')
  const again = favs.star('codex', 'gpt', false)
  await settle()
  calls[1].reject(new Error(''))
  await again
  assert.deepEqual(models(state), ['sonnet', 'opus'])
  assert.equal(state.note, 'Couldn’t update your favourites just now. Try again.')
})

test('a lost sign-in on a star goes to the signed-out handler and adds no note', async () => {
  const calls = server()
  const { state, favs } = picker()
  const starring = favs.star('claude', 'opus', false)
  await settle()
  calls[0].reject(new UnauthorizedError())
  await starring
  assert.equal(state.signedOut.length, 1)
  assert.equal(state.note, '')
})

test('making a model the default stars it first, and clearing keeps it starred', async () => {
  const calls = server()
  const { state, favs } = picker()
  const setting = favs.setDefault('claude', 'opus', false)
  assert.deepEqual(state.list, [fav('claude', 'opus', true)])
  await settle()
  assert.equal(calls[0].name, 'add')
  calls[0].resolve(answer(fav('claude', 'opus')))
  await settle()
  assert.equal(calls[1].name, 'default')
  assert.deepEqual(calls[1].args, ['claude', 'opus'])
  calls[1].resolve(answer(fav('claude', 'opus', true)))
  await setting
  assert.deepEqual(state.list, [fav('claude', 'opus', true)])
  const clearing = favs.setDefault('claude', 'opus', true)
  assert.deepEqual(state.list, [fav('claude', 'opus', false)])
  await settle()
  assert.deepEqual(calls[2].args, ['claude', ''])
  calls[2].resolve(answer(fav('claude', 'opus')))
  await clearing
  assert.deepEqual(state.list, [fav('claude', 'opus')])
})

test('a page that has gone applies nothing, notes nothing and signs out nothing', async () => {
  for (const answerRead of [call => call.resolve(answer(fav('claude', 'sonnet'))), call => call.reject(new UnauthorizedError()), call => call.reject(new Error('down'))]) {
    const calls = server()
    const { state, favs } = picker()
    const read = favs.load()
    state.life.abort()
    answerRead(calls[0])
    assert.equal(await read, false)
    assert.deepEqual(state.list, [])
    assert.equal(state.note, '')
    assert.deepEqual(state.signedOut, [])
  }
  const calls = server()
  const { state, favs } = picker()
  const starring = favs.star('claude', 'opus', false)
  await settle()
  state.life.abort()
  calls[0].resolve(answer(fav('claude', 'sonnet')))
  await starring
  assert.deepEqual(models(state), ['opus'], 'only what the star showed before the page went')
})

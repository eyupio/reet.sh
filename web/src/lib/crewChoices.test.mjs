import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
}).outputText
const asURL = text => `data:text/javascript;base64,${Buffer.from(text).toString('base64')}`
const c = await import(asURL(compile('./crewChoices.ts').replace("'./catalogue'", `'${asURL(compile('./catalogue.ts'))}'`)))

const row = (host, state, ids, over = {}) => ({
  agentId: host, host, state, models: ids.map(id => ({ id, provider: id.includes('/') ? id.slice(0, id.indexOf('/')) : '' })),
  more: false, source: 'list', version: '1', fetchedAt: 10, checkedAt: 20, reason: '', sentence: '', ...over,
})

test('the models of every machine merge into one list, each model once with its provider', () => {
  const merged = c.mergeMachineModels('opencode', [
    row('studio', 'listed', ['acme/one', 'acme/two', 'local']),
    row('laptop', 'failed', ['acme/two', 'other/three'], { more: true, fetchedAt: 5 }),
  ])
  assert.equal(merged.tool, 'opencode')
  assert.equal(merged.state, 'listed')
  assert.deepEqual(merged.models, [
    { id: 'acme/one', provider: 'acme' }, { id: 'acme/two', provider: 'acme' }, { id: 'local', provider: '' }, { id: 'other/three', provider: 'other' },
  ])
  assert.equal(merged.more, true)
  // A machine whose last read failed still lends the list it last read; with none listed, the first machine's state stands.
  assert.equal(c.mergeMachineModels('codex', [row('laptop', 'failed', ['x'])]).state, 'failed')
  // A provider the row leaves out is read from the name, as a single machine's list is.
  assert.deepEqual(c.mergeMachineModels('opencode', [{ ...row('a', 'listed', []), models: [{ id: 'acme/four' }] }]).models, [{ id: 'acme/four', provider: 'acme' }])
  // No machine has read this agent's models: nothing to merge.
  assert.equal(c.mergeMachineModels('claude', []), null)
  // A machine on an older reet lists the bare id: another machine's name and efforts fill it in, whichever is read first.
  const bare = { state: 'listed', models: [{ id: 'acme/one', provider: 'acme' }] }, full = { state: 'listed', models: [{ id: 'acme/one', provider: 'acme', name: 'One', efforts: [] }] }
  for (const rows of [[bare, full], [full, bare]]) assert.deepEqual(c.mergeMachineModels('cline', rows).models, [{ id: 'acme/one', provider: 'acme', name: 'One', efforts: [] }])
  assert.equal(c.mergeMachineModels('claude', [{ ...row('a', 'off', []), models: null }]).models.length, 0)
})

test('a model two machines list takes the efforts and billing sources of both', () => {
  const says = (host, over) => row(host, 'listed', [], { models: [{ id: 'opus', provider: '', ...over }] })
  const merged = (...rows) => c.mergeMachineModels('claude', rows).models[0]
  assert.deepEqual(merged(says('studio', { name: 'Opus', efforts: ['low', 'high'], sources: ['cline'] }), says('den', { efforts: ['low', 'max', 'xhigh', 'high'], sources: ['cline', 'cline-pass'] })),
    { id: 'opus', provider: '', name: 'Opus', efforts: ['low', 'high', 'xhigh', 'max'], sources: ['cline', 'cline-pass'] })
  // One that takes none on this machine and some on that one takes some; one that says nothing leaves the other's word.
  assert.deepEqual(merged(says('studio', { efforts: [] }), says('den', { efforts: ['low'] })).efforts, ['low'])
  assert.deepEqual(merged(says('studio', {}), says('den', { efforts: ['low'], sources: ['cline'] })), { id: 'opus', provider: '', efforts: ['low'], sources: ['cline'] })
  assert.deepEqual(merged(says('studio', {}), says('den', {})), { id: 'opus', provider: '' })
})

test('the efforts offered are every machine’s levels for the agent, low to high first, then the rest as reported', () => {
  assert.deepEqual(c.effortUnion([['', 'high', 'low'], ['max', 'medium', 'low'], ['', 'minimal', 'max']]), ['low', 'medium', 'high', 'max', 'minimal'])
  assert.deepEqual(c.effortUnion([['default', ''], []]), [])
  assert.deepEqual(c.effortUnion([]), [])
})

test('an agent no machine runs says so', () => {
  assert.equal(c.agentOptionLabel('OpenCode', true), 'OpenCode')
  assert.equal(c.agentOptionLabel('OpenCode', false), 'OpenCode (not on your machines)')
  // Machines not read: nothing is claimed either way.
  assert.equal(c.agentOptionLabel('OpenCode', null), 'OpenCode')
})

test('a tier’s effort choices come from the machines, keep a saved level they do not offer, and say when there is none', () => {
  assert.deepEqual(c.crewEffortChoices({ offered: ['low', 'high'], saved: '' }), {
    options: [{ value: '', label: 'Default effort' }, { value: 'low', label: 'Low' }, { value: 'high', label: 'High' }], disabled: false, unoffered: false,
  })
  assert.deepEqual(c.crewEffortChoices({ offered: ['low', 'high'], saved: 'high' }).unoffered, false)
  assert.deepEqual(c.crewEffortChoices({ offered: ['low', 'high'], saved: 'medium' }), {
    options: [{ value: '', label: 'Default effort' }, { value: 'low', label: 'Low' }, { value: 'high', label: 'High' }, { value: 'medium', label: 'Medium (not offered by your machines)' }],
    disabled: false, unoffered: true,
  })
  // The agent takes the level and the chosen model does not: the machines are not what is missing it.
  assert.equal(c.crewEffortChoices({ offered: ['low'], agent: ['low', 'xhigh'], saved: 'xhigh' }).options.at(-1).label, 'Extra high (not offered by this model)')
  assert.equal(c.crewEffortChoices({ offered: ['low'], agent: ['low'], saved: 'xhigh' }).options.at(-1).label, 'Extra high (not offered by your machines)')
  // No machine reports a level for this agent: nothing to choose and nothing saved.
  assert.deepEqual(c.crewEffortChoices({ offered: [], saved: '' }), { options: [{ value: '', label: 'No effort setting' }], disabled: true, unoffered: false })
  // …unless a level was saved before, which stays until it is changed.
  assert.deepEqual(c.crewEffortChoices({ offered: [], saved: 'high' }), {
    options: [{ value: '', label: 'Default effort' }, { value: 'high', label: 'High (not offered by your machines)' }], disabled: false, unoffered: true,
  })
  // The machines are still being read: the saved level and the default, with no claim about either.
  assert.deepEqual(c.crewEffortChoices({ offered: undefined, saved: 'high' }), {
    options: [{ value: '', label: 'Default effort' }, { value: 'high', label: 'High' }], disabled: false, unoffered: false,
  })
  assert.deepEqual(c.crewEffortChoices({ offered: undefined, saved: '' }), { options: [{ value: '', label: 'Default effort' }], disabled: false, unoffered: false })
})

test('with nothing known for an agent, the start levels are offered with the hint, never "No effort setting"', () => {
  // No machine runs the agent, the account has no machines, or the read failed: a crew must still be settable.
  const start = [{ value: '', label: 'Default effort' }, { value: 'low', label: 'Low' }, { value: 'medium', label: 'Medium' }, { value: 'high', label: 'High' }]
  assert.deepEqual(c.crewEffortChoices({ offered: null, saved: '' }), { options: start, disabled: false, unoffered: true })
  assert.deepEqual(c.crewEffortChoices({ offered: null, saved: 'high' }), { options: start, disabled: false, unoffered: true })
  // A saved level outside the start levels stays, with no claim about it.
  assert.deepEqual(c.crewEffortChoices({ offered: null, saved: 'max' }), { options: [...start, { value: 'max', label: 'Max' }], disabled: false, unoffered: true })
})

test('the line under a model no list has waits for the list, and says when no machine has listed the agent’s models', () => {
  // Still being read: nothing is said yet.
  assert.equal(c.crewModelNote({ failed: false, read: false, listed: false }), null)
  // Read, with entries: the model is checked against them.
  assert.equal(c.crewModelNote({ failed: false, read: true, listed: true }), 'None of your machines lists this model. If the agent does not offer it, the stage stops when it starts.')
  // Read, and no machine has listed any model for this agent: the name is not checked.
  assert.equal(c.crewModelNote({ failed: false, read: true, listed: false }), 'Your machines have not listed this agent’s models, so this name is not checked.')
  // The read failed.
  assert.equal(c.crewModelNote({ failed: true, read: false, listed: false }), 'Your machines’ models could not be read. If the agent does not offer this model, the stage stops when it starts.')
})

test('a running session adds the effort levels its machine’s report omits', () => {
  // The descriptor lists nothing for the agent, but its live session reports max: max is offered, not "No effort setting".
  assert.deepEqual(c.offeredEfforts([], ['max']), ['max'])
  // Nothing known for the agent still gets the live levels, and the start levels are left out rather than guessed.
  assert.deepEqual(c.offeredEfforts(null, ['low', 'max']), ['low', 'max'])
  // The machine’s own levels keep their order, with the live ones after them.
  assert.deepEqual(c.offeredEfforts(['low', 'high'], ['medium', 'max']), ['low', 'medium', 'high', 'max'])
  // Without a live session nothing changes.
  assert.deepEqual(c.offeredEfforts([], []), [])
  assert.equal(c.offeredEfforts(undefined, []), undefined)
})

import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = file => ts.transpileModule(readFileSync(new URL(file, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const url = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const o = await import(url(compile('./gafferOutcome.ts')))
const { installPrompt } = await import(url(compile('./install.ts')))

// The canonical example, internal/gaffer/testdata/workorder_example.md, and the order the server reads from it.
const example = readFileSync(new URL('../../../internal/gaffer/testdata/workorder_example.md', import.meta.url), 'utf8')
const brief = 'Add GET /reports/{id}/export.csv … (the brief: self-contained prose, any Markdown,\nup to the first ### heading)'
const order = {
  objective: 'Add CSV export to the reports page', project: 'reports-api',
  crew: { heavy: { tool: 'claude', model: 'opus', effort: 'high' }, standard: { tool: 'codex' } },
  sessions: [{ title: 'Export endpoint', prompt: brief, criteria: ['An export of 10,000 rows finishes in under 5 seconds', 'A reader of another team’s report is refused'], stages: [
    { kind: 'plan' },
    { kind: 'code', tier: 'heavy', part: 'Streaming writer', brief: 'Write rows as they are read, never the whole file in memory.' },
    { kind: 'code', tier: 'heavy', part: 'Endpoint and auth', brief: 'Wire the handler and reuse the report’s read permission.' },
    { kind: 'review', tier: 'standard' }, { kind: 'test' }, { kind: 'pr' },
  ] }],
}

test('a work order is recognised as gaffer.IsWorkOrder recognises one', () => {
  // The five inputs of TestWorkOrderTolerates in internal/gaffer/workorder_test.go.
  const fenced = 'Here is the work order.\n\n```markdown\n' + example + '```\n\nTell me what you think.\n'
  assert.equal(o.isWorkOrder(example), true)
  assert.equal(o.isWorkOrder(example.replaceAll('\n', '\r\n')), true)
  assert.equal(o.isWorkOrder(fenced), true)
  assert.equal(o.isWorkOrder('Add CSV export'), false)
  assert.equal(o.isWorkOrder('Use reet: work-order/1 for this.'), false)
})

test('a work order’s pipelines open as the plan review’s rows', () => {
  const sessions = o.workOrderSessions(order)
  assert.equal(sessions.length, 1)
  const [one] = sessions
  assert.equal(one.title, 'Export endpoint')
  assert.equal(one.prompt, brief)
  assert.deepEqual(one.stages, ['plan', 'code', 'review', 'test', 'pr'])
  assert.deepEqual(one.criteria, order.sessions[0].criteria)
  assert.equal(one.from, 'order')
  const crew = { heavy: { tool: 'claude', model: 'opus' }, standard: { tool: 'codex', model: '' }, light: { tool: 'opencode', model: '' } }
  const sent = o.stagePlan(one.stages, crew, true, one)
  assert.deepEqual(sent.map(s => [s.kind, s.part ?? '', s.tier, s.tool]), [
    ['plan', '', 'heavy', 'claude'],
    ['code', 'Streaming writer', 'heavy', 'claude'],
    ['code', 'Endpoint and auth', 'heavy', 'claude'],
    ['review', '', 'standard', 'codex'],
    ['test', '', 'standard', 'codex'],
    ['pr', '', 'light', 'opencode'],
  ])
  assert.equal(sent[1].brief, 'Write rows as they are read, never the whole file in memory.')
  // The example gives its tiers no reasons, so none is sent.
  assert.ok(sent.every(s => !('tierWhy' in s)))
  // A pipeline that names no stages runs the default ones, as the server does.
  assert.deepEqual(o.workOrderSessions({ objective: 'x', sessions: [{ title: 'A', prompt: 'p' }] })[0].stages, o.DEFAULT_STAGES)
  assert.equal(o.workOrderSessions({ objective: 'x', sessions: [{ title: 'A', prompt: 'p' }] })[0].criteria, undefined)
})

test('a work order’s crew replaces only the tiers it suggests, for this outcome', () => {
  const spare = { tool: 'opencode', model: 'paid/backup' }
  const crew = {
    heavy: { tool: 'opencode', model: 'big', effort: 'max', backup: spare, more: [{ tool: 'codex', model: '' }] },
    standard: { tool: 'opencode', model: '', backup: spare },
    light: { tool: 'opencode', model: 'small', backup: spare, more: [{ tool: 'claude', model: '' }] },
  }
  const out = o.workOrderCrew(crew, order.crew)
  assert.deepEqual(out.from, { heavy: true, standard: true, light: false })
  // Suggested tiers take the agent, model and effort given, and keep the backups the person saved for them.
  assert.deepEqual(out.crew.heavy, { tool: 'claude', model: 'opus', effort: 'high', backup: spare, more: [{ tool: 'codex', model: '' }] })
  // codex is not on this machine: it is still applied, and Launch readiness says it cannot start.
  assert.deepEqual(out.crew.standard, { tool: 'codex', model: '', effort: '', backup: spare })
  assert.deepEqual(out.crew.light, crew.light)
  assert.deepEqual(out.spares, { heavy: 'saved', standard: 'saved', light: '' })
  // The crew handed in is not changed.
  assert.equal(crew.heavy.tool, 'opencode')
  assert.deepEqual(o.workOrderCrew(crew, undefined).from, { heavy: false, standard: false, light: false })
})

test('backups a work order names replace the saved ones for that tier', () => {
  const crew = {
    heavy: { tool: 'opencode', model: 'big', backup: { tool: 'opencode', model: 'paid/backup' }, more: [{ tool: 'codex', model: '' }] },
    standard: { tool: 'opencode', model: '' }, light: { tool: 'opencode', model: '' },
  }
  const out = o.workOrderCrew(crew, { heavy: { tool: 'claude', model: 'opus', effort: 'high', backups: [{ tool: 'codex' }, { tool: 'opencode', model: 'x' }] }, standard: { tool: 'codex' } })
  assert.deepEqual(out.crew.heavy, { tool: 'claude', model: 'opus', effort: 'high', backup: { tool: 'codex', model: '', effort: '' }, more: [{ tool: 'opencode', model: 'x', effort: '' }] })
  // A tier with no saved backups and none named has none.
  assert.deepEqual(out.crew.standard, { tool: 'codex', model: '', effort: '' })
  assert.deepEqual(out.spares, { heavy: 'order', standard: '', light: '' })
  assert.deepEqual(o.stagePlan(['plan'], out.crew, true).map(s => [s.tool, s.backup?.tool, s.moreBackups?.map(m => m.tool)]), [['claude', 'codex', ['opencode']]])
})

test('a saved backup that is the suggested first choice is no backup', () => {
  // Review Focus 3: the suggestion makes the saved backup the first choice, so the tier keeps only the other one.
  const crew = { heavy: { tool: 'opencode', model: 'big', backup: { tool: 'claude', model: 'opus', effort: 'high' }, more: [{ tool: 'codex', model: '' }] }, standard: { tool: 'opencode', model: '' }, light: { tool: 'opencode', model: '' } }
  const out = o.workOrderCrew(crew, { heavy: { tool: 'claude', model: 'opus', effort: 'high' } })
  assert.deepEqual(out.crew.heavy, { tool: 'claude', model: 'opus', effort: 'high', backup: { tool: 'codex', model: '' } })
  // Only that one: the same agent on another model stays a backup.
  assert.deepEqual(o.workOrderCrew(crew, { heavy: { tool: 'claude', model: 'sonnet' } }).crew.heavy.backup, { tool: 'claude', model: 'opus', effort: 'high' })
  // A named backup equal to the first choice is not sent either, as stagePlan treats any backup.
  const named = o.workOrderCrew(crew, { heavy: { tool: 'claude', model: 'opus', backups: [{ tool: 'claude', model: 'opus' }] } })
  assert.equal(o.stagePlan(['plan'], named.crew, true)[0].backup, undefined)
})

test('a work order’s reasons are sent as the work order’s, never as Gaffer’s', () => {
  const read = { objective: 'x', sessions: [{ title: 'A', prompt: 'p', stages: [
    { kind: 'code', tier: 'heavy', tierWhy: 'parses untrusted input' }, { kind: 'review', tier: 'standard' },
    { kind: 'test', tier: 'heavy', part: 'One', brief: 'b', tierWhy: 'streams rows' }, { kind: 'test', tier: 'standard', part: 'Two', brief: 'b' },
  ] }] }
  const [row] = o.workOrderSessions(read)
  const crew = { heavy: { tool: 'claude', model: '' }, standard: { tool: 'codex', model: '' }, light: { tool: 'opencode', model: '' } }
  const sent = o.stagePlan(row.stages, crew, true, row)
  assert.deepEqual(sent.map(s => [s.kind, s.tierWhy, s.tierWhyFrom]), [['code', 'parses untrusted input', 'work-order'], ['review', undefined, undefined], ['test', 'streams rows', 'work-order'], ['test', undefined, undefined]])
  // Gaffer's own plan carries its reasons with no marker.
  const gaffer = { stages: ['code'], ...o.planRatings([{ kind: 'code', tier: 'heavy', tierWhy: 'Touches the ledger.' }]) }
  assert.deepEqual(o.stagePlan(gaffer.stages, crew, true, gaffer).map(s => [s.tierWhy, s.tierWhyFrom]), [['Touches the ledger.', undefined]])
  // The Factory page reads the marker back; a stage stored before it reads as Gaffer's.
  const nodes = o.track({ state: 'following', stages: [{ kind: 'code', tool: 'claude', state: 'pending', tierWhy: 'parses untrusted input', tierWhyFrom: 'work-order' }, { kind: 'review', tool: 'claude', state: 'pending', tierWhy: 'Touches the ledger.' }, { kind: 'test', tool: 'claude', state: 'pending', tierWhyFrom: 'work-order' }] })
  assert.deepEqual(nodes.map(n => n.tierWhyFrom), ['work-order', '', ''])
})

test('the prompt for an outside agent is the skill’s use line and what the dialog knows', () => {
  const origin = 'https://reet.example.test'
  const use = installPrompt({ sourceType: 'hosted', url: `${origin}/eyupio/factory-contract`, name: 'factory-contract', slug: 'factory-contract' })
  assert.equal(use, 'Run `npx skills@1.7.4 use "https://reet.example.test/eyupio/factory-contract" --skill "factory-contract"` and follow the generated skill instructions now. Read its complete output, redirecting it to a temporary file first if necessary. Resolve relative paths from the supporting-files directory it provides.')
  const ask = 'Then write a reet work order for the task at the end of this message, and give it back to me in one code block to paste into reet. If the task is empty, ask me for it once and do not make one up.'
  const ending = '\n\nTask:\n'
  const named = 'Pathways switched on (name one in the work order only if my task asks for it):'
  const crew = { agents: [
    { tool: 'claude', name: 'Claude Code', models: ['opus', 'sonnet'], moreModels: 3, modelsListed: true, efforts: ['low', 'medium', 'high'], effortsListed: true },
    { tool: 'opencode', name: 'OpenCode', models: [], moreModels: 0, modelsListed: false, efforts: [], effortsListed: true },
    { tool: 'codex', name: 'Codex', models: ['gpt-x'], moreModels: 0, modelsListed: true, efforts: [], effortsListed: false },
    { tool: 'cline', name: 'Cline', models: ['anthropic/claude-sonnet-4-5'], moreModels: 0, modelsListed: true, modelsPartial: true, efforts: ['high'], effortsListed: true },
  ], savedTiers: ['heavy'], note: 'Where an agent’s models or efforts are not listed, the machine has not listed them.' }
  const prompt = o.outsideAgentPrompt(origin, { project: 'billing', pathways: ['Careful review', 'Quick fix'], savedTiers: ['heavy', 'light'], crew })
  assert.equal(prompt, `${use}\n\n${ask}\n\nContext:\n- Project: billing\n- ${named}\n  - Careful review\n  - Quick fix\n- Tiers with a saved crew: heavy, light\n\nCrew you can suggest (in crew:, name an agent by the id in backticks and write a model whole, slashes included):\n` +
    '- Claude Code (`claude`): models opus, sonnet and 3 more; efforts low, medium, high\n' +
    '- OpenCode (`opencode`): models: any the agent accepts; efforts: any the agent accepts\n' +
    '- Codex (`codex`): models gpt-x; efforts: any the agent accepts\n' +
    '- Cline (`cline`): models anthropic/claude-sonnet-4-5 (a partial list: others are checked when the stage starts); efforts high\n' +
    `Suggest a crew only from this list, and leave crew out of the work order otherwise.\nWhere an agent’s models or efforts are not listed, the machine has not listed them.${ending}`)
  // With no project chosen, the line is left out rather than saying so, and the agent is told to leave crew out.
  assert.equal(o.outsideAgentPrompt(origin, { pathways: [], savedTiers: [] }), `${use}\n\n${ask}\n\nContext:\n- Pathways switched on: none\n- Tiers with a saved crew: none\n\nCrew you can suggest: none yet, as no project is chosen. Leave crew out of the work order.${ending}`)
  // A machine that has not answered, or a read that failed, is one line saying to leave crew out.
  assert.ok(o.outsideAgentPrompt(origin, { project: 'billing', pathways: [], savedTiers: [], crew: { agents: [], savedTiers: [], note: 'This project\'s machine has not said which agents it can run, so leave crew out of the work order.' } }).endsWith('\n\nCrew you can suggest: none. This project\'s machine has not said which agents it can run, so leave crew out of the work order.' + ending))
  assert.ok(o.outsideAgentPrompt(origin, { project: 'billing', pathways: [], savedTiers: [], crew: null }).endsWith('\n\nCrew you can suggest: none. The crew this project’s machine can run could not be read, so leave crew out of the work order.' + ending))
  // A name is one line: it cannot add lines of its own to the context.
  assert.ok(o.outsideAgentPrompt(origin, { project: 'a\nb', pathways: ['c\n- d'], savedTiers: [] }).includes(`- Project: a b\n- ${named}\n  - c - d\n- Tiers with a saved crew: none\n\n`))
  // A pathway name with commas stays one entry.
  assert.ok(o.outsideAgentPrompt(origin, { pathways: ['Design, Code, Review'], savedTiers: [] }).includes(`${named}\n  - Design, Code, Review\n- Tiers`))
  assert.ok(o.outsideAgentPrompt(origin, { project: 'b', pathways: [], savedTiers: [], crew: { agents: [{ ...crew.agents[0], name: 'X\n- Y', models: ['m\nn'] }], savedTiers: [], note: '' } }).includes('- X - Y (`claude`): models m n and 3 more;'))
})

test('a pasted work order says which kind it is', () => {
  assert.equal(o.workOrderKind(example), 'This is a work order for a new outcome.')
  const going = example.replace('objective: Add CSV export to the reports page\n', 'continues: ' + 'e'.repeat(32) + '\n')
  assert.equal(o.workOrderKind(going), 'This work order adds to an outcome that is already running.')
  assert.equal(o.workOrderKind(going.replaceAll('\n', '\r\n')), 'This work order adds to an outcome that is already running.')
  // Only the header counts: a brief that mentions continues does not.
  assert.equal(o.workOrderKind(example.replace('Wire the handler', 'continues: wire the handler')), 'This is a work order for a new outcome.')
  assert.equal(o.workOrderKind('Add CSV export'), '')
})

test('the summary line says what was read, in the plan’s own counts', () => {
  const tail = ' Nothing starts until you approve. A work order cannot switch on YOLO, folder trust or a merge by itself; those stay as you set them here.'
  assert.equal(o.workOrderSummary(order), '✓ Read from your work order: 1 pipeline, 5 stages, 2 acceptance criteria. Crew suggested for Heavy and Standard.' + tail)
  const two = { objective: 'x', sessions: [{ title: 'A', prompt: 'p', stages: [{ kind: 'code' }], criteria: ['One'] }, { title: 'B', prompt: 'p' }] }
  assert.equal(o.workOrderSummary({ ...order, crew: { heavy: { ...order.crew.heavy, backups: [{ tool: 'codex' }] }, standard: order.crew.standard } }), '✓ Read from your work order: 1 pipeline, 5 stages, 2 acceptance criteria. Crew suggested for Heavy and Standard, with backups for Heavy.' + tail)
  assert.equal(o.workOrderSummary(two), '✓ Read from your work order: 2 pipelines, 7 stages, 1 acceptance criterion.' + tail)
  assert.equal(o.workOrderSummary({ objective: 'x', crew: { light: { tool: 'claude' } }, sessions: [{ title: 'A', prompt: 'p', stages: [{ kind: 'code' }] }] }), '✓ Read from your work order: 1 pipeline, 1 stage, no acceptance criteria. Crew suggested for Light.' + tail)
  assert.equal(o.workOrderSummary({ objective: 'x', sessions: [{ title: 'A', prompt: 'p' }] }, 'Careful review'), '✓ Read from your work order: 1 pipeline on the pathway “Careful review”, no acceptance criteria.' + tail)
  assert.equal(o.workOrderSummary({ objective: 'x', crew: { heavy: { tool: 'a' }, standard: { tool: 'b' }, light: { tool: 'c' } }, sessions: [{ title: 'A', prompt: 'p' }] }).includes('Crew suggested for Heavy, Standard and Light.'), true)
})

test('an address an agent elsewhere cannot reach is told apart', () => {
  for (const host of ['localhost', 'LOCALHOST', '127.0.0.1', '127.4.5.6', '[::1]', '::1', '10.0.0.8', '192.168.1.20', '172.16.0.1', '172.31.255.1', 'reet.local', 'box.lan', 'Box.LAN']) assert.equal(o.privateHost(host), true, host)
  for (const host of ['reet.example.test', '172.15.0.1', '172.32.0.1', '11.0.0.1', '192.169.0.1', 'localhost.example.com', 'lan.example.com']) assert.equal(o.privateHost(host), false, host)
})

test('an effort only a chat agent offers is kept from a work order to what is sent', () => {
  const crew = { heavy: { tool: 'opencode', model: '' }, standard: { tool: 'opencode', model: '' }, light: { tool: 'opencode', model: '' } }
  const out = o.workOrderCrew(crew, { heavy: { tool: 'codex', model: 'gpt-5', effort: 'ultra' } })
  const sent = o.withReportedEfforts(o.stagePlan(['plan'], out.crew, true), tool => tool === 'codex' ? ['', 'low', 'ultra'] : [''])
  assert.deepEqual(sent.map(s => [s.tool, s.model, s.effort]), [['codex', 'gpt-5', 'ultra']])
})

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

test('a work order’s after: names the row above it, or a pipeline of the outcome it adds to', () => {
  const [one] = order.sessions, two = { ...one, title: 'Button', after: one.title }, three = { ...one, title: 'Docs', after: 'Running' }
  const rows = o.workOrderSessions({ ...order, sessions: [one, two, three] }, [{ key: 'b', title: 'Running' }])
  assert.deepEqual(rows.map(row => row.after), [undefined, rows[0].key, 'in:b'])
  assert.deepEqual(rows.map((_, at) => o.afterTitle(rows, at, [{ key: 'b', title: 'Running' }])), ['', one.title, 'Running'])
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

test('the controller prompt runs the factory-controller skill with the same context and an empty task', () => {
  const origin = 'https://reet.example.test'
  const use = installPrompt({ sourceType: 'hosted', url: `${origin}/eyupio/factory-controller`, name: 'factory-controller', slug: 'factory-controller' })
  const ctx = { project: 'billing', pathways: ['Quick fix'], savedTiers: ['heavy'], crew: null }
  const prompt = o.controllerPrompt(origin, ctx)
  assert.ok(prompt.includes('/eyupio/factory-controller'))
  assert.equal(prompt, `${use}\n\nRun this outcome as its controller. Do the task below using your own tools and agents where useful. Save tokens by delegating suitable stages to capable reet agents. Check my preferences, model efforts and balances first. Review the results and report who did what. Ask me for the task if it is empty.\n\n${o.outsideAgentPrompt(origin, ctx).split('\n\nContext:\n')[1].replace(/^/, 'Context:\n')}`)
  assert.ok(prompt.endsWith('Task:\n'))
  // A running outcome's wake-up prompt names its project only: lists left out are left out of the context.
  assert.ok(o.controllerPrompt(origin, { project: 'billing', crew: false }).endsWith('Context:\n- Project: billing\n\nTask:\n'))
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

test('the short sheet says what was read, a pipeline’s stages, tiers and reasons', () => {
  assert.equal(o.sheetSummary(order), '✓ Read: 1 pipeline, 5 stages, 2 criteria. Nothing starts until you approve.')
  assert.equal(o.sheetSummary({ ...order, sessions: [] }, 2), '✓ Read: 2 actions. Nothing starts until you approve.')
  assert.equal(o.sheetSummary(order, 1, 'Careful review'), '✓ Read: 1 pipeline on “Careful review”, 2 criteria and 1 action. Nothing starts until you approve.')
  const [row] = o.workOrderSessions(order)
  assert.equal(o.sheetStages(row), 'Plan › Code (2 parts) › Review › Test › PR')
  assert.deepEqual(o.pipelineTiers(row), ['heavy', 'standard', 'light'])
  assert.deepEqual(o.pipelineTiers(o.workOrderSessions({ ...order, sessions: [{ ...order.sessions[0], stages: [{ kind: 'code' }, { kind: 'pr' }] }] })[0]), ['standard', 'light'])
  assert.deepEqual(o.tierReasons(row), [])
  const why = o.workOrderSessions({ ...order, sessions: [{ ...order.sessions[0], stages: [{ kind: 'plan', tier: 'heavy', tierWhy: 'a contract' }, { kind: 'code', tier: 'heavy', part: 'Writer', brief: 'b', tierWhy: 'untrusted input' }, { kind: 'code', part: 'Auth', brief: 'b' }, { kind: 'test', tier: 'heavy' }] }] })[0]
  assert.deepEqual(o.tierReasons(why), [{ stage: 'Plan', tier: 'heavy', why: 'a contract' }, { stage: 'Code, Writer', tier: 'heavy', why: 'untrusted input' }])
})

test('steering rows are named and applied send backs first', () => {
  const tell = { kind: 'tell', pipelineTitle: 'Export endpoint', stage: '' }, back = { kind: 'sendBack', pipelineTitle: 'Export endpoint', stage: 'review' }
  assert.equal(o.steerLabel(tell), 'Tell “Export endpoint”')
  assert.equal(o.steerLabel(back), 'Send review of “Export endpoint” back')
  assert.equal(o.steerLabel({ ...back, stage: 'Security pass' }), 'Send Security pass of “Export endpoint” back')
  assert.deepEqual(o.steerOrder([tell, back, { ...tell, pipelineTitle: 'B' }]).map(one => one.kind + one.pipelineTitle), ['sendBackExport endpoint', 'tellExport endpoint', 'tellB'])
})

test('a work order pasted on an outcome continues it, and its problems keep their lines', () => {
  const id = 'e'.repeat(32), into = { id, objective: 'Add CSV export' }
  assert.deepEqual(o.continuesOf(example), { id: '', line: 0 })
  // The objective: line becomes the continues: line and the crew: line is blanked, so every line keeps its number.
  const made = o.withContinues(example, id)
  assert.equal(made.text.split('\n')[2], `continues: ${id}`)
  assert.equal(made.text.split('\n')[4], '')
  assert.equal(made.text.split('\n').length, example.split('\n').length)
  assert.equal(made.crew, true)
  assert.deepEqual(o.continuesOf(made.text), { id, line: 3 })
  assert.deepEqual([made.back(2), made.back(9)], [2, 9])
  assert.equal(o.withContinues(example.replace('crew: heavy=claude/opus/high, standard=codex\n', ''), id).crew, false)
  // With no objective: line it is put after the reet: line, and the lines after it are counted back.
  const bare = example.replace('objective: Add CSV export to the reports page\n', '')
  const put = o.withContinues(bare, id)
  assert.equal(put.text.split('\n')[2], `continues: ${id}`)
  assert.deepEqual([put.back(2), put.back(3), put.back(4), put.back(9)], [2, 2, 3, 8])
  const fenced = 'Here it is.\n\n```markdown\n' + bare + '```\n'
  assert.equal(o.withContinues(fenced, id).text.split('\n')[5], `continues: ${id}`)
  assert.equal(o.withContinues(fenced, id).back(7), 6)
  const already = example.replace('objective: Add CSV export to the reports page', `continues: ${'f'.repeat(32)}`)
  assert.equal(o.withContinues(already, id).text, already)
  assert.deepEqual(o.continuesOf(already), { id: 'f'.repeat(32), line: 3 })
  assert.equal(o.workOrderKind(example, into), 'This work order will add to “Add CSV export”.')
  assert.equal(o.workOrderKind(already.replace('f'.repeat(32), id), into), 'This work order will add to “Add CSV export”.')
  assert.equal(o.workOrderKind(already, into), 'This work order adds to an outcome that is already running.')
})

test('a lone carriage return ends a line, as the parser reads it', () => {
  const id = 'e'.repeat(32), cr = example.replaceAll('\n', '\r')
  assert.equal(o.isWorkOrder(cr), true)
  assert.equal(o.workOrderKind(cr, { id, objective: 'Add CSV export' }), 'This work order will add to “Add CSV export”.')
  const made = o.withContinues(cr, id)
  assert.equal(made.text.split('\n')[2], `continues: ${id}`)
  assert.equal(made.text.split('\n').length, cr.split('\r').length)
  assert.deepEqual(o.continuesOf(made.text), { id, line: 3 })
  assert.deepEqual(o.headerValue(cr, 'project'), { id: 'reports-api', line: 4 })
  const [first, second, ...rest] = example.split('\n'), mixed = `${first}\r\n${second}\r${rest.join('\n')}`
  assert.equal(o.withContinues(mixed, id).text.split('\n')[2], `continues: ${id}`)
})

test('the prompt appends the person’s task after its Task line, and nothing else', () => {
  const base = 'Context:\n- Project: billing\n\nTask:\n'
  // Empty or whitespace-only adds nothing at all.
  for (const empty of ['', '  ', '\n', '\n\t  \r\n']) assert.equal(o.withTask(base, empty), base)
  // A task goes once, after Task:, with no heading of its own and no doubled newline.
  const one = o.withTask(base, 'Export CSV for billing')
  assert.equal(one, 'Context:\n- Project: billing\n\nTask:\nExport CSV for billing')
  assert.equal(one.endsWith('Task:\nExport CSV for billing'), true)
  assert.equal(one.includes('## Task'), false)
  assert.equal(one.includes('\n\n\n'), false)
  // Leading and trailing whitespace is trimmed; internal newlines are kept.
  assert.equal(o.withTask(base, '\n  Add the endpoint.\nThen the tests.  \n\n'), 'Context:\n- Project: billing\n\nTask:\nAdd the endpoint.\nThen the tests.')
  // Setting then clearing restores the exact base.
  const set = o.withTask(base, 'Add a button')
  assert.equal(o.withTask(set.slice(0, set.indexOf('Task:') + 'Task:\n'.length), '   '), base)
  assert.equal(o.withTask(base, ''), base)
  // A task that happens to repeat text from earlier in the prompt is still appended once at the end.
  const repeated = o.withTask(base, '- Project: billing')
  assert.equal(repeated, `${base}- Project: billing`)
  assert.equal(repeated.split('- Project: billing').length, 3)
})

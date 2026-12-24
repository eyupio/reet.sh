// The Setups page: saved setups with the machines that match each, recent copies, and what `reet setup profile push` keeps
// as a table that opens one record at full width. The copy dialog itself is in fleet-setup.e2e.mjs.
import { chromium, expect } from '@playwright/test'
import { active, openWorkspace, terminalMachine } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const now = Date.now()
const names = ['laptop-claude', 'build-server', 'workstation', 'pi-minimal']
const profiles = names.map((name, i) => ({ name, revision: 2, snapshotId: `snap-${name}`, snapshotDigest: 'sha256:' + String(i).repeat(64), updatedAt: now - i * 86_400_000 }))
const record = (name, before = []) => ({
  schema_version: 1,
  name,
  revisions: [...before, {
    revision: 2,
    created_at: new Date(now).toISOString(),
    snapshot_id: `snap-${name}`,
    snapshot_digest: 'sha256:' + 'a'.repeat(64),
    snapshot_taken_at: new Date(now).toISOString(),
    preview: { schema_version: 1, os: 'linux', architecture: 'amd64', agents: [], skills: [], memories: [], classes: [], credentials_included: false },
  }],
})
const routes = () => ({
  '/api/v2/setup/profiles': { profiles },
  ...Object.fromEntries(names.map(name => [`/api/v2/setup/profiles/${name}`, record(name)])),
})
const open = options => openWorkspace(browser, { width: 1440, routes: routes(), terminalStatus: active, ...options })
const panel = page => page.getByRole('region', { name: 'Setups', exact: true })
const tab = (page, name) => page.getByRole('tab', { name: new RegExp(`^${name}`) })
const shown = (page, name) => page.getByRole('tabpanel', { name: new RegExp(`^${name}`) })
const list = page => shown(page, 'From the command line')
const count = page => list(page).getByRole('status').filter({ hasText: /setups?$/ })
const row = (page, name) => list(page).getByRole('row', { name: new RegExp(`^${name}`) })
const setup = (page, name) => shown(page, 'Saved setups').locator(`li[data-saved="${name}"]`)
const more = async (page, name, item) => {
  await page.getByRole('button', { name: `More for ${name}`, exact: true }).click()
  await page.getByRole('menuitem', { name: item }).click()
}
const fits = page => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)
const gate = () => { let open; const wait = new Promise(resolve => { open = resolve }); return { wait, open } }

const HOUR = 3_600_000
const files = [{ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', format: 'text', bytes: 812 }, { agent: 'claude', kind: 'settings', name: 'settings.json', format: 'json', bytes: 1536 }]
const compared = (host, state, { code = '', at = now - 3 * HOUR } = {}) => ({ agentId: `a-${host}`, host, state, code, checkedAt: at })
const savedSetup = (id, name, over = {}) => ({ id, name, sourceHost: 'studio', readAt: now - 25 * HOUR, items: files, forNewMachines: false, createdAt: 1, updatedAt: now - 25 * HOUR, machines: [], ...over })
// The saved setup routes over `world`, as the server answers them. `world.refuse[method]` answers in their place.
const savedRoutes = world => ({
  '/api/v2/setup/saved': async () => { await world.held?.wait; return world.down ? { status: 500, json: { error: 'The saved setups could not be read.' } } : { json: { saved: world.saved } } },
  ...Object.fromEntries(world.saved.map(({ id }) => [`/api/v2/setup/saved/${id}`, request => {
    const method = request.method(), body = method === 'DELETE' ? null : request.postDataJSON()
    world.calls.push([method, id, body])
    if (world.refuse?.[method]) return world.refuse[method]
    if (method === 'DELETE') { world.saved = world.saved.filter(item => item.id !== id); return { status: 204, json: null } }
    world.saved = world.saved.map(item => (item.id === id ? { ...item, ...body } : body.forNewMachines ? { ...item, forNewMachines: false, newMachines: [] } : item))
    return { json: world.saved.find(item => item.id === id) }
  }])),
})
const worldOf = (...saved) => ({ saved, calls: [] })
const phone = { width: 390, height: 844, touch: true }
// What is under 44 px. A tick box is pressed by its label, and a table's link by its row, which it covers. A link inside a
// step's sentence is as high as its line.
const small = area => area.locator('button, a:not(ol a), summary, input[type="checkbox"]').evaluateAll(nodes => nodes.filter(node => node.getClientRects().length).map(node => node.closest('label, tr') ?? node)
  .map(node => [node.textContent.trim().slice(0, 30), Math.round(node.getBoundingClientRect().height)]).filter(([, height]) => height < 44))
// What the server does to every saved setup when a copy or an undo may have changed a machine.
const filesChanged = (world, host) => {
  world.saved = world.saved.map(item => ({ ...item, machines: item.machines.map(machine => (machine.host === host ? compared(host, 'left_out', { code: 'files_changed', at: Date.now() }) : machine)) }))
}
const member = (host, over = {}) => ({ position: 0, agentId: `a-${host}`, host, fingerprint: 'f'.repeat(64), widens: false, files: [], state: 'applied', code: '', reason: '', journal: 'j', undoneAt: 0, ...over })
const batchOf = (...members) => ({ id: 'b1', sourceAgentId: '', sourceHost: 'studio', readAt: now, state: 'done', widens: false, contentHeld: false, createdAt: now, updatedAt: now, members })
const reviewOf = (savedId, savedName, ...hosts) => ({ readId: 'read-1', expiresAt: now + 900_000, source: { agentId: '', host: 'studio', readAt: now, savedId, savedName }, items: files, machines: hosts.map(host => ({ agentId: `a-${host}`, host, state: 'ready', widens: false, fingerprint: 'f'.repeat(64), files: [{ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', state: 'merge' }] })) })

// Saving a setup: the machines there are to read, the routes that read one and keep it, and what each was asked.
const saveMachines = () => [
  terminalMachine('a-studio', 'studio', true), terminalMachine('a-laptop', 'laptop', true), terminalMachine('a-pi', 'pi', false, true), terminalMachine('a-off', 'mini', false),
  { ...terminalMachine('a-win', 'gamer', true), capabilities: { ...terminalMachine('a-win', 'gamer', true).capabilities, os: 'windows' } },
]
const readFiles = [{ ...files[0], label: '/home/dev/.claude/CLAUDE.md' }, { ...files[1], label: '/home/dev/.claude/settings.json' }]
const saveRoutes = world => {
  const routes = savedRoutes(world)
  const list = routes['/api/v2/setup/saved']
  return {
    ...routes,
    '/api/v2/setup/saved': async request => {
      if (request.method() === 'GET') return list()
      const body = request.postDataJSON()
      world.saves.push(body)
      await world.saving?.wait
      const answer = world.answers.shift()
      if (answer) return answer
      // Names are one regardless of case, and saving over one keeps its id.
      const same = item => item.name.toLowerCase() === body.name.toLowerCase()
      const id = world.saved.find(same)?.id ?? (world.saved.some(item => item.id === 's-new') ? `s-new-${world.saves.length}` : 's-new')
      const made = savedSetup(id, body.name, { sourceHost: 'studio', readAt: now, updatedAt: now, machines: [] })
      world.saved = [made, ...world.saved.filter(item => !same(item))]
      // Kept, and the answer lost on its way back.
      if (world.lost) return { status: 502, json: { error: 'Bad gateway' } }
      return { status: 201, json: made }
    },
    '/api/v2/setup/fleet/source': async request => {
      const body = request.postDataJSON()
      if (body.compare) { world.compares.push(body); return { json: {} } }
      // The copy dialog, opened on the setup just saved.
      if (body.savedId) return { json: reviewOf(body.savedId, 'Saved') }
      world.reads.push(body)
      await world.reading?.wait
      if (world.refused?.[body.agentId]) return world.refused[body.agentId]
      const there = world.files ?? readFiles
      const kept = body.items ? there.filter(file => body.items.some(item => item.name === file.name)) : there
      if (!kept.length) return { status: 400, json: { code: 'setup_request_invalid', field: 'items', error: 'Choose at least one file to copy.' } }
      return { json: { readId: `read-${world.reads.length}`, expiresAt: now + 900_000, source: { agentId: body.agentId, host: body.agentId.slice(2), readAt: now }, items: kept, leftOut: [{ agent: 'codex', kind: 'instructions', name: 'AGENTS.md', reason: 'symlink' }], machines: [] } }
    },
  }
}
const saveWorld = (...saved) => ({ ...worldOf(...saved), reads: [], saves: [], compares: [], answers: [] })
const saveDialog = page => page.getByRole('dialog', { name: 'Save a setup' })
const next = (page, name) => saveDialog(page).getByRole('button', { name, exact: true }).click()
const currentStep = page => saveDialog(page).locator('[aria-current="step"]')
const taken = { status: 409, json: { error: 'A saved setup called Work already exists. Save over it, or choose another name.', code: 'setup_saved_exists' } }
// On the screen and not under anything: what is at its middle is it.
const reachable = locator => locator.evaluate(node => { const box = node.getBoundingClientRect(); return node.contains(document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2)) })
// Nothing under 14 px anywhere in the dialog.
const tiny = area => area.evaluate(root => [...root.querySelectorAll('*')].filter(node => node.getClientRects().length && !node.closest('.vh') && [...node.childNodes].some(child => child.nodeType === 3 && child.textContent.trim()) && parseFloat(getComputedStyle(node).fontSize) < 14).map(node => node.textContent.trim()))

try {
  // Remote terminals are off unless a server switches them on. Its fleet routes then refuse, and the status says why. Until
  // it is known that they are on, the page draws nothing that needs them.
  const refused = { status: 403, json: { error: 'remote terminals are disabled by the server; monitoring and local shells remain available' } }
  const fleetPaths = ['/api/v2/setup/saved', '/api/v2/setup/fleet/batches', '/api/v2/setup/fleet/batches/active']
  const fleetAll = answer => Object.fromEntries(fleetPaths.map(path => [path, answer]))
  const needs = 'Saved setups and recent copies need remote terminals, which '
  const stopped = { configured: false, available: false, reason: 'disabled' }
  const noFleet = async page => {
    await expect(page.getByRole('tab')).toHaveCount(0)
    for (const name of ['Save a setup', 'Copy to other machines']) await expect(page.getByRole('button', { name })).toHaveCount(0)
    await expect(page.getByRole('dialog')).toHaveCount(0)
  }
  const offPage = async (page, why) => {
    await expect(panel(page).getByText(names[0], { exact: true })).toBeVisible()
    await expect(page.getByText(needs + why, { exact: true })).toBeVisible()
    await expect(page.getByRole('alert')).toHaveCount(0)
    await expect(page.locator('.toast')).toHaveCount(0)
    await noFleet(page)
  }

  if (run('terminals off')) {
    for (const [reason, why] of [['disabled', 'are off on this server.'], ['https_required', 'need an HTTPS public URL on this server.']]) {
      const { context, page, errors } = await open({ terminalStatus: { configured: reason !== 'disabled', available: false, reason }, routes: { ...routes(), ...fleetAll(refused) } })
      // A link that reviews a saved setup opens nothing here, and the address does not keep it.
      await page.goto(`${base}/setups?saved=s1&to=a-studio`)
      await offPage(page, why)
      await expect(page).toHaveURL(`${base}/setups`)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  if (run('status held, terminals off')) {
    const held = gate()
    let refusals = 0
    const { context, page, errors } = await open({ routes: { ...routes(), ...fleetAll(() => (refusals++, refused)), '/api/v2/terminal/status': async () => { await held.wait; return stopped } } })
    await page.goto(`${base}/setups?saved=s1&to=a-studio`)
    await expect.poll(() => refusals).toBe(3)
    await expect(page.getByText('Loading setups…')).toBeAttached()
    await noFleet(page)
    await expect(page.getByRole('alert')).toHaveCount(0)
    await expect(page).toHaveURL(`${base}/setups`)
    held.open()
    await offPage(page, 'are off on this server.')
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('status held, terminals on')) {
    const status = gate(), reads = gate()
    let asked = 0
    const { context, page, errors } = await open({ routes: { ...routes(), ...fleetAll(async request => {
      asked++
      await reads.wait
      const path = new URL(request.url()).pathname
      return { json: path.endsWith('saved') ? { saved: [] } : path.endsWith('batches') ? { batches: [] } : null }
    }), '/api/v2/terminal/status': async () => { await status.wait; return active } } })
    await page.goto(`${base}/setups`)
    // The reads do not wait for the status.
    await expect.poll(() => asked).toBe(3)
    await expect(page.getByText('Loading setups…')).toBeAttached()
    await noFleet(page)
    // What is under the header does not move when the buttons arrive, on a phone either.
    await page.setViewportSize({ width: 390, height: 844 })
    const before = (await panel(page).boundingBox()).y
    status.open()
    await expect(page.getByRole('tab')).toHaveCount(3)
    await expect(page.getByRole('button', { name: 'Save a setup', exact: true }).first()).toBeVisible()
    expect((await panel(page).boundingBox()).y).toBe(before)
    reads.open()
    expect(errors).toEqual([])
    await context.close()
  }

  // No status in ten seconds counts as on: a read that answers says so sooner, and refused reads say what failed.
  if (run('status never answers')) {
    const never = () => new Promise(() => {})
    const on = await open({ routes: { ...routes(), '/api/v2/terminal/status': never } })
    await on.page.goto(`${base}/setups`)
    await expect(on.page.getByRole('tab')).toHaveCount(3)
    await on.context.close()
    const off = await open({ routes: { ...routes(), ...fleetAll(refused), '/api/v2/terminal/status': never } })
    await off.page.goto(`${base}/setups?tab=saved`)
    await expect(off.page.getByText('Loading setups…')).toBeAttached()
    await noFleet(off.page)
    await expect(off.page.getByRole('tab')).toHaveCount(3, { timeout: 15_000 })
    await expect(off.page.getByRole('alert')).toContainText('disabled by the server')
    await off.context.close()
  }

  if (run('status fails')) {
    const { context, page, errors } = await open({ routes: { ...routes(), ...fleetAll(refused), '/api/v2/terminal/status': { status: 500, json: { error: 'down' } } } })
    await page.goto(`${base}/setups?tab=saved`)
    await expect(page.getByRole('tab')).toHaveCount(3)
    await expect(page.getByRole('alert')).toContainText('disabled by the server')
    await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('save a setup')) {
    for (const shape of [phone, { width: 1440 }]) {
      const world = saveWorld(savedSetup('s1', 'Old'))
      const { context, page, errors } = await open({ ...shape, terminalMachines: saveMachines(), routes: saveRoutes(world) })
      await page.goto(`${base}/setups?tab=copies`)
      const opener = page.getByRole('button', { name: 'Save a setup', exact: true }).first()
      await expect(opener).toHaveClass(/primary/)
      await opener.click()
      const dialog = saveDialog(page)

      // Machines that can be read are choices; the others say why not.
      await expect(dialog.getByRole('radio')).toHaveCount(2)
      await expect(dialog.getByRole('radio', { name: 'studio' })).toBeChecked()
      await expect(dialog.getByRole('radio', { name: 'studio' })).toBeFocused()
      await expect(dialog.locator('li.cannot')).toHaveText([/pi\s*That machine isn't connected\./, /mini\s*Terminal access is off on that machine\./, /gamer\s*Setup copies work on Linux and macOS/])
      await expect(currentStep(page)).toContainText('Machine')
      await next(page, 'Next: what to keep')

      // The machine itself is the only one asked, and every file it sent starts ticked.
      await expect(currentStep(page)).toContainText('What to keep')
      expect(world.reads).toEqual([{ agentId: 'a-studio', targets: ['a-studio'] }])
      await expect(dialog.getByRole('status').filter({ hasText: 'Step 2 of 3' })).toHaveText('Step 2 of 3: What to keep')
      const boxes = dialog.getByRole('checkbox')
      await expect(boxes).toHaveCount(2)
      await expect(boxes.first()).toBeFocused()
      for (const box of await boxes.all()) await expect(box).toBeChecked()
      await expect(dialog.locator('li.file')).toHaveText([/Claude Code instructions \(CLAUDE\.md\)\s*\/home\/dev\/\.claude\/CLAUDE\.md\s*812 bytes/, /1\.5 KB/])
      await expect(dialog).toContainText('Codex instructions (AGENTS.md): it is a link')
      await expect(dialog).toContainText('A file that looks like it holds a credential is refused.')
      await boxes.first().uncheck()
      await boxes.last().uncheck()
      await expect(dialog.getByRole('button', { name: 'Next: name it' })).toBeDisabled()
      await boxes.first().check()
      await next(page, 'Next: name it')

      const name = dialog.getByRole('textbox', { name: 'Name' })
      await expect(name).toBeFocused()
      await expect(currentStep(page)).toContainText('Name')
      await expect(dialog.getByRole('button', { name: 'Save setup' })).toBeDisabled()
      await name.fill('Work')

      // Back keeps what was typed and unticked, and does not read again.
      await next(page, 'Back')
      await expect(boxes.last()).not.toBeChecked()
      await next(page, 'Back')
      await expect(dialog.getByRole('radio', { name: 'studio' })).toBeChecked()
      await next(page, 'Next: what to keep')
      await expect(boxes.last()).not.toBeChecked()
      await next(page, 'Next: name it')
      await expect(name).toHaveValue('Work')
      expect(world.reads).toHaveLength(1)
      expect(await fits(page)).toBe(true)
      if (shape === phone) expect(await small(dialog)).toEqual([])
      expect(await tiny(dialog)).toEqual([])

      // Unticked files make it read again with what is left, then save that read. Pressed twice, it is sent once.
      world.saving = gate()
      world.answers.push(taken)
      await name.press('Enter')
      await expect.poll(() => world.saves.length).toBe(1)
      await dialog.getByRole('button', { name: /^Saving/ }).click({ force: true })
      await name.press('Enter')
      world.saving.open()
      await expect(dialog.getByRole('alert')).toContainText('A saved setup called Work already exists.')
      expect(world.reads[1]).toEqual({ agentId: 'a-studio', targets: ['a-studio'], items: [{ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md' }] })
      expect(world.saves).toEqual([{ readId: 'read-2', name: 'Work' }])
      await expect(name).toHaveValue('Work')

      // Another name takes the offer away.
      await name.fill('Works')
      await expect(dialog.getByRole('button', { name: 'Save over it' })).toHaveCount(0)
      await name.fill('Work')
      world.answers.push(taken)
      await next(page, 'Save setup')
      await expect(dialog.getByRole('button', { name: 'Save over it' })).toBeVisible()
      // A save that fails keeps the name and offers the press again.
      world.answers.push({ status: 500, json: { error: 'The setup could not be saved.' } })
      await next(page, 'Save setup')
      await expect(dialog.getByRole('alert')).toHaveText('The setup could not be saved.')
      await expect(name).toHaveValue('Work')
      world.answers.push(taken)
      await next(page, 'Save setup')
      await expect(dialog.getByRole('button', { name: 'Save over it' })).toBeVisible()
      expect(world.saves.every(body => !body.replace)).toBe(true)
      await next(page, 'Save over it')

      const done = dialog.getByRole('heading', { name: 'Saved as Work.' })
      await expect(done).toBeFocused()
      await expect(dialog).toContainText('You can copy it later without studio being online.')
      await expect(dialog).toContainText('A saved setup stays on the controller, and in its backups, until you delete it.')
      expect(world.saves.at(-1)).toEqual({ readId: 'read-2', name: 'Work', replace: true })
      expect(world.reads).toHaveLength(2)
      expect(world.compares).toEqual([])
      if (shape === phone) expect(await small(dialog)).toEqual([])
      expect(await fits(page)).toBe(true)

      // The new setup is what is seen next, and it is compared.
      await next(page, 'Done')
      await expect(dialog).toHaveCount(0)
      await expect(tab(page, 'Saved setups')).toHaveAttribute('aria-selected', 'true')
      await expect(setup(page, 'Work').locator('button').first()).toBeFocused()
      await expect.poll(() => world.compares).toEqual([{ savedId: 's-new', compare: true }])
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // A refusal is shown where another machine can be chosen, an expired read goes back there, and a saved setup can be
  // copied from the last step.
  if (run('save a setup refused')) {
    const world = saveWorld()
    world.refused = { 'a-studio': { status: 422, json: { error: "reet won't copy settings.json (claude): it looks like it holds a credential.", code: 'setup_credential' } } }
    const { context, page, errors } = await open({ width: 320, height: 700, touch: true, terminalMachines: saveMachines(), routes: saveRoutes(world) })
    await page.goto(`${base}/setups`)
    await shown(page, 'Saved setups').getByRole('button', { name: 'Save a setup' }).click()
    const dialog = saveDialog(page)
    await next(page, 'Next: what to keep')
    await expect(dialog.getByRole('alert')).toContainText('it looks like it holds a credential')
    await expect(currentStep(page)).toContainText('Machine')
    await dialog.getByRole('radio', { name: 'laptop' }).check()
    await expect(dialog.getByRole('alert')).toHaveCount(0)
    await next(page, 'Next: what to keep')
    await dialog.getByRole('checkbox').last().uncheck()

    // Another machine starts What to keep afresh.
    world.refused = null
    await next(page, 'Back')
    await dialog.getByRole('radio', { name: 'studio' }).check()
    await next(page, 'Next: what to keep')
    await expect(dialog.getByRole('checkbox').last()).toBeChecked()
    await next(page, 'Next: name it')
    const long = 'A-setup-with-a-very-long-name-that-has-no-spaces-in-it-at-all-64'
    await dialog.getByRole('textbox', { name: 'Name' }).fill(long)
    world.answers.push({ status: 410, json: { error: 'raw', code: 'setup_read_expired' } })
    await next(page, 'Save setup')
    await expect(currentStep(page)).toContainText('Machine')
    await expect(dialog.getByRole('alert')).toHaveText('That review has expired. Read the source machine again.')
    const reads = world.reads.length
    await next(page, 'Next: what to keep')
    await next(page, 'Next: name it')
    expect(world.reads).toHaveLength(reads + 1)
    await expect(dialog.getByRole('textbox', { name: 'Name' })).toHaveValue(long)
    await next(page, 'Save setup')
    await expect(dialog.getByRole('heading', { name: `Saved as ${long}.` })).toBeVisible()
    expect(await fits(page)).toBe(true)
    expect(await dialog.evaluate(node => [...node.querySelectorAll('*')].every(child => child.scrollWidth <= node.clientWidth))).toBe(true)
    expect(await small(dialog)).toEqual([])
    await next(page, 'Copy to other machines')
    await expect(dialog).toHaveCount(0)
    const copy = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
    await expect(copy.getByLabel('Copy from')).toHaveValue('saved:s-new')
    expect(world.compares).toEqual([])
    await copy.getByRole('button', { name: 'Close copy a setup' }).click()
    await expect.poll(() => world.compares).toEqual([{ savedId: 's-new', compare: true }])
    expect(errors).toEqual([])
    await context.close()
  }

  // Closed while it reads or saves, nothing late reopens it or takes the focus. A save that finished anyway is listed.
  if (run('save a setup closed early')) {
    const world = saveWorld(savedSetup('s1', 'Old'))
    const { context, page, errors } = await open({ terminalMachines: saveMachines(), routes: saveRoutes(world) })
    await page.goto(`${base}/setups`)
    const opener = page.getByRole('button', { name: 'Save a setup', exact: true })
    const dialog = saveDialog(page)
    world.reading = gate()
    await opener.click()
    await next(page, 'Next: what to keep')
    await expect.poll(() => world.reads.length).toBe(1)
    await next(page, 'Close Save a setup')
    await expect(opener).toBeFocused()
    await tab(page, 'Recent copies').focus()
    world.reading.open()
    await page.waitForTimeout(300)
    await expect(dialog).toHaveCount(0)
    await expect(tab(page, 'Recent copies')).toBeFocused()

    world.reading = null
    world.saving = gate()
    await opener.click()
    await next(page, 'Next: what to keep')
    await next(page, 'Next: name it')
    await dialog.getByRole('textbox', { name: 'Name' }).fill('Work')
    await next(page, 'Save setup')
    await expect.poll(() => world.saves.length).toBe(1)
    await page.keyboard.press('Escape')
    await expect(opener).toBeFocused()
    world.saving.open()
    await expect(setup(page, 'Work')).toBeVisible()
    await expect(dialog).toHaveCount(0)
    await expect(opener).toBeFocused()
    await expect.poll(() => world.compares).toEqual([{ savedId: 's-new', compare: true }])
    expect(errors).toEqual([])
    await context.close()
  }

  // Why something did not happen is said where the person is, however long the list is.
  if (run('save a setup reasons in view')) {
    const many = count => Array.from({ length: count }, (_, i) => terminalMachine(`a-host${i}`, `host${i}`, true))
    const long = Array.from({ length: 40 }, (_, i) => ({ ...files[0], name: `agent-${i}.md` }))
    for (const shape of [{ width: 1440, height: 900 }, { width: 390, height: 844, touch: true }, { width: 320, height: 568, touch: true }]) {
      const world = saveWorld()
      world.refused = { 'a-host0': { status: 422, json: { error: "reet won't copy settings.json (claude): it looks like it holds a credential.", code: 'setup_credential' } } }
      const { context, page, errors } = await open({ ...shape, terminalMachines: many(30), routes: saveRoutes(world) })
      await page.goto(`${base}/setups`)
      const dialog = saveDialog(page)
      const openSave = () => page.getByRole('button', { name: 'Save a setup', exact: true }).first().click()
      await openSave()
      await next(page, 'Next: what to keep')
      await expect(dialog.getByRole('alert')).toContainText('holds a credential')
      expect(await reachable(dialog.getByRole('alert')), 'refusal').toBe(true)

      world.refused = null
      await next(page, 'Next: what to keep')
      await next(page, 'Next: name it')
      await dialog.getByRole('textbox', { name: 'Name' }).fill('Work')
      world.answers.push({ status: 410, json: { error: 'raw', code: 'setup_read_expired' } })
      await next(page, 'Save setup')
      await expect(dialog.getByRole('alert')).toContainText('has expired')
      expect(await reachable(dialog.getByRole('alert')), 'expired').toBe(true)

      // Some of the ticked files have gone: nothing is saved.
      world.files = long
      await next(page, 'Next: what to keep')
      await dialog.getByRole('checkbox').nth(1).uncheck()
      await next(page, 'Next: name it')
      world.files = long.filter(file => file.name !== 'agent-5.md')
      const saves = world.saves.length
      await next(page, 'Save setup')
      await expect(dialog.getByRole('alert')).toHaveText('reet can no longer read some of those files on host0, so nothing was saved. Check what to keep.')
      await expect(currentStep(page)).toContainText('What to keep')
      await expect(dialog.getByRole('checkbox')).toHaveCount(39)
      expect(await reachable(dialog.getByRole('alert')), 'some gone').toBe(true)
      expect(world.saves).toHaveLength(saves)

      // All of them have.
      await dialog.getByRole('checkbox').first().uncheck()
      await next(page, 'Next: name it')
      world.files = [{ ...files[1], name: 'other.json' }]
      await next(page, 'Save setup')
      await expect(dialog.getByRole('alert')).toHaveText('reet can no longer read the files you ticked on host0, so nothing was saved. Press Next to see what it has now.')
      await expect(currentStep(page)).toContainText('Machine')
      expect(world.saves).toHaveLength(saves)
      await next(page, 'Next: what to keep')
      await expect(dialog.locator('li.file')).toHaveText([/other\.json/])
      expect(await fits(page)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Nothing of the list shows, or can be pressed, under the foot.
  if (run('save a setup foot')) {
    for (const shape of [{ width: 390, height: 664, touch: true }, { width: 1440, height: 600 }]) {
      const world = { ...saveWorld(), files: Array.from({ length: 12 }, (_, i) => ({ ...files[0], name: `agent-${i}.md` })) }
      const { context, page, errors } = await open({ ...shape, terminalMachines: saveMachines(), routes: saveRoutes(world) })
      await page.goto(`${base}/setups`)
      await page.getByRole('button', { name: 'Save a setup', exact: true }).first().click()
      await next(page, 'Next: what to keep')
      await expect(saveDialog(page).getByRole('checkbox')).toHaveCount(12)
      const under = await page.evaluate(() => {
        const body = document.querySelector('dialog[open] [data-shell-body]').getBoundingClientRect()
        return [0.1, 0.5, 0.9].flatMap(across => [2, 8, 18].map(up => !!document.elementFromPoint(body.left + body.width * across, body.bottom - up)?.closest('[data-shell-foot]')))
      })
      expect(under).toEqual(Array(9).fill(true))
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // The keyboard keeps its place through a failure.
  if (run('save a setup focus')) {
    const world = saveWorld()
    let fails = 3, reads = 0
    const retry = gate()
    const machines = async () => {
      reads++
      const n = fails--
      // The third failure is the first Try again: held, so the case decides when that try ends.
      if (n === 1) await retry.wait
      return n > 0 ? { status: 500, json: { error: 'raw' } } : { json: { machines: saveMachines() } }
    }
    const { context, page, errors } = await open({ terminalMachines: saveMachines(), routes: { ...saveRoutes(world), '/api/v2/terminal/machines': machines } })
    await page.goto(`${base}/setups`)
    await page.getByRole('button', { name: 'Save a setup', exact: true }).first().click()
    const dialog = saveDialog(page)
    const again = dialog.getByRole('button', { name: 'Try again' })
    await expect(again).toBeVisible()
    await again.press('Enter')
    await expect(again).toHaveAttribute('aria-busy', 'true')
    // A press while it tries is not taken, and the focus stays.
    await again.press('Enter')
    await expect(again).toBeFocused()
    retry.open()
    await expect(again).toHaveAttribute('aria-busy', 'false')
    await expect(dialog.getByRole('alert')).toBeVisible()
    await expect(again).toBeFocused()
    expect(reads).toBe(3)
    await again.press('Enter')
    const studio = dialog.getByRole('radio', { name: 'studio' })
    await expect(studio).toBeFocused()
    await expect(dialog.getByRole('radiogroup', { name: 'Machine to read' })).toBeVisible()

    world.reading = gate()
    world.refused = { 'a-studio': { status: 409, json: { error: 'busy', code: 'setup_busy' } } }
    await studio.press('Enter')
    // While it reads, another choice is not taken.
    await studio.press('ArrowDown')
    await expect(studio).toBeChecked()
    world.reading.open()
    await expect(dialog.getByRole('alert')).toBeVisible()
    await expect(studio).toBeFocused()
    world.reading = null
    world.refused = null
    await studio.press('Enter')
    await next(page, 'Next: name it')
    const name = dialog.getByRole('textbox', { name: 'Name' })
    await name.fill('Work')
    world.answers.push(taken, { status: 500, json: { error: 'The setup could not be saved.' } })
    await name.press('Enter')
    await dialog.getByRole('button', { name: 'Save over it' }).press('Enter')
    await expect(dialog.getByRole('alert')).toHaveText('The setup could not be saved.')
    await expect(name).toBeFocused()
    expect(errors).toEqual([])
    await context.close()
  }

  // A save that fails after the dialog closed is said on the page, and one that works leaves a second dialog's tab alone.
  if (run('save a setup late')) {
    const world = saveWorld(savedSetup('s1', 'Work'))
    const { context, page, errors } = await open({ terminalMachines: saveMachines(), routes: saveRoutes(world) })
    await page.goto(`${base}/setups?tab=copies`)
    const opener = page.getByRole('button', { name: 'Save a setup', exact: true })
    const dialog = saveDialog(page)
    const saveAs = async name => {
      await opener.click()
      await next(page, 'Next: what to keep')
      await next(page, 'Next: name it')
      await dialog.getByRole('textbox', { name: 'Name' }).fill(name)
      await next(page, 'Save setup')
    }
    world.saving = gate()
    world.answers.push(taken)
    await saveAs('Work')
    await expect.poll(() => world.saves.length).toBe(1)
    await page.keyboard.press('Escape')
    world.saving.open()
    await expect(page.getByRole('alert')).toHaveText(/Work was not saved\. A saved setup with that name already exists\./)
    await expect(page.getByRole('button', { name: 'Save over it' })).toHaveCount(0)

    // A second try takes the message with it, so it cannot outlive the save it speaks of.
    world.saving = null
    await opener.click()
    await expect(page.getByRole('alert')).toHaveCount(0)
    await page.keyboard.press('Escape')

    // The server kept it and the answer was lost: the list is read again, and nothing says it was not saved.
    world.saving = gate()
    world.lost = true
    await saveAs('Kept')
    await expect.poll(() => world.saves.length).toBe(2)
    await page.keyboard.press('Escape')
    world.saving.open()
    await expect(page.getByRole('alert')).toContainText("reet couldn't tell whether Kept was saved. Look for it under Saved setups.")
    await expect(page.getByRole('alert')).not.toContainText('not saved')
    await expect(tab(page, 'Saved setups')).toHaveText('Saved setups 2')
    world.lost = false
    // So does opening the copy dialog, which can save too.
    await page.getByRole('button', { name: 'Copy to other machines', exact: true }).first().click()
    await expect(page.getByRole('dialog', { name: 'Copy a setup to other machines' })).toBeVisible()
    await expect(page.getByRole('alert')).toHaveCount(0)
    await page.getByRole('button', { name: 'Close copy a setup' }).click()

    world.saving = gate()
    await saveAs('First')
    await expect.poll(() => world.saves.length).toBe(3)
    await page.keyboard.press('Escape')
    await opener.click()
    await expect(dialog.getByRole('radio').first()).toBeVisible()
    world.saving.open()
    await expect(tab(page, 'Saved setups')).toHaveText('Saved setups 3')
    expect(world.compares).toEqual([])
    await page.keyboard.press('Escape')
    await expect(opener).toBeFocused()
    await expect(tab(page, 'Recent copies')).toHaveAttribute('aria-selected', 'true')
    // The comparison the open dialog held back still runs.
    await expect.poll(() => world.compares).toEqual([{ savedId: 's-new-3', compare: true }])

    // A failure that lands under the copy dialog goes when that name is saved there, and not for another name.
    const copy = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
    const alert = page.getByRole('alert')
    world.saving = gate()
    world.answers.push(taken)
    await saveAs('Work')
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Copy to other machines', exact: true }).first().click()
    await expect(copy).toBeVisible()
    world.saving.open()
    await expect(alert).toContainText('Work was not saved.')
    await copy.getByLabel('Copy from').selectOption({ label: 'studio' })
    await copy.getByRole('button', { name: 'Read setup' }).click()
    for (const [name, left] of [['Other', 1], ['work', 0]]) {
      await copy.getByRole('textbox', { name: 'Name' }).fill(name)
      await copy.getByRole('button', { name: 'Save setup' }).click()
      await expect(copy.getByText(`Saved as ${name}`)).toBeVisible()
      await expect(alert).toHaveCount(left)
    }
    await page.getByRole('button', { name: 'Close copy a setup' }).click()

    // Under a second Save dialog, saving another name leaves it.
    world.saving = gate()
    world.answers.push(taken)
    await saveAs('Alpha')
    await page.keyboard.press('Escape')
    await opener.click()
    world.saving.open()
    await expect(alert).toContainText('Alpha was not saved.')
    await next(page, 'Next: what to keep')
    await next(page, 'Next: name it')
    await dialog.getByRole('textbox', { name: 'Name' }).fill('Beta')
    await next(page, 'Save setup')
    await expect(dialog.getByRole('heading', { name: 'Saved as Beta.' })).toBeVisible()
    await expect(alert).toContainText('Alpha was not saved.')
    await next(page, 'Done')

    // A refusal with no code is still a refusal.
    world.saving = gate()
    world.answers.push({ status: 403, json: { error: 'terminal access denied' } })
    await saveAs('Gamma')
    await page.keyboard.press('Escape')
    world.saving.open()
    await expect(alert).toContainText('Gamma was not saved. terminal access denied')
    expect(errors).toEqual([])
    await context.close()
  }

  // A notice that leaves takes its focused button with it, and a save that failed meanwhile has one message with it.
  if (run('a notice and a late save')) {
    const world = saveWorld(savedSetup('s1', 'Work'))
    const routes = saveRoutes(world), patch = routes['/api/v2/setup/saved/s1']
    routes['/api/v2/setup/saved/s1'] = async request => { await world.patching?.wait; return patch(request) }
    const { context, page, errors } = await open({ terminalMachines: saveMachines(), routes })
    await page.goto(`${base}/setups`)
    const notice = page.locator('.toast[role="status"]')
    const dismiss = notice.getByRole('button', { name: 'Dismiss' })
    await more(page, 'Work', /^Offer to new machines/)
    await dismiss.press('Enter')
    await expect(notice).toHaveCount(0)
    await expect(tab(page, 'Saved setups')).toBeFocused()

    // It leaves by itself once the pointer has been over it and gone, also with the focus on its button.
    await more(page, 'Work', 'Stop offering to new machines')
    await dismiss.focus()
    await notice.dispatchEvent('mousemove')
    await notice.dispatchEvent('mouseleave')
    await page.waitForTimeout(8500)
    await expect(notice).toHaveCount(0)
    await expect(tab(page, 'Saved setups')).toBeFocused()

    // The change is answered after the save has failed: what came of both is one message.
    world.saving = gate()
    world.answers.push(taken)
    await page.getByRole('button', { name: 'Save a setup', exact: true }).click()
    await next(page, 'Next: what to keep')
    await next(page, 'Next: name it')
    await saveDialog(page).getByRole('textbox', { name: 'Name' }).fill('Alpha')
    await next(page, 'Save setup')
    await expect.poll(() => world.saves.length).toBe(1)
    await page.keyboard.press('Escape')
    world.patching = gate()
    await more(page, 'Work', /^Offer to new machines/)
    world.saving.open()
    await expect(page.getByRole('alert')).toContainText('Alpha was not saved.')
    world.patching.open()
    await expect(page.getByRole('alert')).toContainText('Work is offered to new machines.')
    await expect(page.getByRole('alert')).toContainText('Alpha was not saved.')
    await expect(notice).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  // An old reet and a machine without tmux are listed with what to do, and Save over it is in reach on the smallest screen.
  if (run('save a setup cannot')) {
    const world = saveWorld()
    const with_ = (id, host, ready, capabilities) => { const machine = terminalMachine(id, host, ready, true); return { ...machine, capabilities: { ...machine.capabilities, ...capabilities } } }
    const machines = [with_('a-studio', 'studio', true, { setupRead: true }), with_('a-old', 'old', true, {}), with_('a-tmux', 'tmuxless', false, { readiness: 'tmux_unavailable' })]
    const { context, page, errors } = await open({ width: 320, height: 420, touch: true, terminalMachines: machines, routes: saveRoutes(world) })
    await page.goto(`${base}/setups`)
    await page.getByRole('button', { name: 'Save a setup', exact: true }).first().click()
    const dialog = saveDialog(page)
    await expect(dialog.locator('li.cannot')).toHaveText([/old\s*Update reet on that machine to read its setup\./, /tmuxless\s*Run reet agent terminal setup on this machine/])
    await next(page, 'Next: what to keep')
    await next(page, 'Next: name it')
    await dialog.getByRole('textbox', { name: 'Name' }).fill('Work')
    world.answers.push(taken)
    await next(page, 'Save setup')
    await expect(dialog.getByRole('button', { name: 'Save over it' })).toBeVisible()
    expect(await reachable(dialog.getByRole('button', { name: 'Save over it' }))).toBe(true)
    expect(await small(dialog)).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  // The command line's setups are a table under their own tab, with the command that makes one at the top.
  if (run('count and search')) {
    const { context, page, errors } = await open({})
    await page.goto(`${base}/profiles?tab=command-line`)
    await expect(count(page)).toHaveText('4 setups')
    await expect(list(page).getByRole('columnheader')).toHaveText(['Name', 'Revision', 'Updated'])
    await expect(row(page, 'laptop-claude')).toContainText('2')
    await expect(row(page, 'pi-minimal')).toContainText('3 days ago')
    await expect(list(page)).toContainText('reet setup profile push keeps these')
    await expect(list(page).getByRole('button', { name: 'Copy wizard command' })).toBeVisible()

    await page.getByLabel('Search setups').fill('build')
    await expect(count(page)).toHaveText('1 of 4 setups')
    await expect(row(page, 'build-server')).toBeVisible()
    await expect(list(page).locator('tbody tr')).toHaveCount(1)

    await page.getByLabel('Search setups').fill('nowt')
    await expect(count(page)).toHaveText('0 of 4 setups')
    await expect(page.getByText('No setup matches “nowt”.')).toBeVisible()
    await page.getByRole('button', { name: 'Clear search' }).click()
    await expect(count(page)).toHaveText('4 setups')
    await expect(page.getByLabel('Search setups')).toBeFocused()
    await expect(list(page).locator('tbody tr')).toHaveCount(4)
    expect(errors).toEqual([])
    await context.close()
  }

  // One opens at full width, at an address of its own, with a link back. Everything the detail did is still there.
  if (run('choosing a profile')) {
    const calls = []
    const { context, page, errors } = await open({ routes: {
      ...routes(),
      '/api/v2/setup/profiles/build-server': request => {
        if (request.method() !== 'GET') calls.push([request.method(), request.postDataJSON()])
        return request.method() === 'DELETE' ? { status: 204, json: null } : record(request.method() === 'PATCH' && request.postDataJSON().name || 'build-server')
      },
    } })
    await page.goto(`${base}/profiles?tab=command-line`)
    // The whole row opens it.
    const last = await row(page, 'build-server').getByRole('cell').last().boundingBox()
    await page.mouse.click(last.x + 5, last.y + 5)
    await expect(page).toHaveURL(/\?tab=command-line&profile=build-server$/)
    await expect(page.getByRole('heading', { name: 'build-server', exact: true })).toBeVisible()
    await expect(page.getByText('Latest revision 2 · 1 kept', { exact: true })).toBeVisible()
    await expect(list(page).getByRole('table')).toHaveCount(0)
    const [detail, whole] = await Promise.all([list(page).locator('.profile-detail').boundingBox(), list(page).boundingBox()])
    expect(detail.width).toBeGreaterThan(whole.width - 2)
    await page.getByText('Prepare this machine').first().click()
    await expect(list(page)).toContainText("reet setup restore --profile 'build-server' --revision 2")

    // Its forms open beside it and give the focus back.
    await list(page).getByRole('button', { name: 'Edit exclusions' }).click()
    await list(page).getByRole('button', { name: 'Cancel' }).click()
    await expect(list(page).getByRole('button', { name: 'Edit exclusions' })).toBeFocused()
    await list(page).getByRole('button', { name: 'Rename' }).click()
    await list(page).getByLabel('New server copy name').fill('builder')
    await list(page).getByLabel('New server copy name').press('Enter')
    await expect(page.getByRole('heading', { name: 'builder', exact: true })).toBeVisible()
    expect(calls).toEqual([['PATCH', expect.objectContaining({ name: 'builder' })]])
    // The address follows the name, so a reload or a shared link still finds it.
    await expect(page).toHaveURL(/profile=builder$/)

    await list(page).getByRole('link', { name: /All setups from the command line/ }).click()
    await expect(page).toHaveURL(/\?tab=command-line$/)
    await expect(list(page).locator('tbody tr')).toHaveCount(4)
    await page.goBack()
    await page.goto(`${base}/setups?tab=command-line&profile=build-server`)
    await list(page).getByRole('button', { name: 'Delete' }).click()
    await page.getByRole('dialog', { name: 'Delete build-server?' }).getByRole('button', { name: 'Delete profile' }).click()
    await expect(page).toHaveURL(/\?tab=command-line$/)
    expect(calls.at(-1)[0]).toBe('DELETE')
    expect(errors).toEqual([])
    await context.close()
  }

  // A record that can't be read says why, and can be read again.
  if (run('a record that fails')) {
    let down = true
    const { context, page } = await open({ routes: { ...routes(), '/api/v2/setup/profiles/workstation': () => (down ? { status: 500, json: { error: 'The profile could not be read.' } } : record('workstation')) } })
    await page.goto(`${base}/setups?tab=command-line&profile=workstation`)
    await expect(list(page).getByRole('alert')).toContainText('The profile could not be read.')
    down = false
    await list(page).getByRole('button', { name: 'Reload setup' }).click()
    await expect(page.getByRole('heading', { name: 'workstation', exact: true })).toBeVisible()
    await expect(list(page).getByRole('alert')).toHaveCount(0)
    await context.close()
  }

  // Three tabs with their counts. The open one is in the address, and the arrow keys, Home and End move between them.
  if (run('tabs')) {
    for (const shape of [phone, { width: 1440 }]) {
      const world = worldOf(savedSetup('s1', 'Work'), savedSetup('s2', 'Writing'))
      const { context, page, errors } = await open({ ...shape, routes: { ...routes(), ...savedRoutes(world) } })
      await page.goto(`${base}/setups`)
      await expect(page.getByRole('tab')).toHaveText(['Saved setups 2', 'Recent copies 0', 'From the command line 4'])
      await expect(tab(page, 'Saved setups')).toHaveAttribute('aria-selected', 'true')
      await expect(shown(page, 'Saved setups').locator('li[data-saved]')).toHaveCount(2)
      await tab(page, 'Saved setups').focus()
      await page.keyboard.press('ArrowRight')
      await expect(tab(page, 'Recent copies')).toBeFocused()
      await expect(page).toHaveURL(/\?tab=copies$/)
      await expect(shown(page, 'Recent copies')).toContainText('Each copy to other machines is listed here')
      await page.keyboard.press('End')
      await expect(tab(page, 'From the command line')).toBeFocused()
      await expect(page).toHaveURL(/\?tab=command-line$/)
      await page.keyboard.press('ArrowRight')
      await expect(tab(page, 'Saved setups')).toBeFocused()
      await page.keyboard.press('ArrowLeft')
      await page.keyboard.press('Home')
      await expect(tab(page, 'Saved setups')).toBeFocused()
      await expect(page).toHaveURL(/\?tab=saved$/)
      await page.goto(`${base}/setups?tab=copies`)
      await expect(tab(page, 'Recent copies')).toHaveAttribute('aria-selected', 'true')
      expect(await fits(page)).toBe(true)
      if (shape === phone) expect(await small(page.getByRole('tablist'))).toEqual([])
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // A person whose only setups came from the command line lands on those; one with none at all is offered a copy, or a
  // machine when there is none.
  if (run('which tab opens')) {
    for (const [what, options, opens] of [
      ['only the command line', { routes: routes() }, 'From the command line'],
      ['nothing yet', { routes: {}, terminalMachines: [terminalMachine('a-pi', 'pi', true)] }, 'Saved setups'],
      ['no machine', { routes: {} }, 'Saved setups'],
      // An address that names a tab is taken at its word.
      ['asked for', { routes: routes(), search: '?tab=saved' }, 'Saved setups'],
    ]) {
      const { context, page, errors } = await open(options)
      await page.goto(`${base}/setups${options.search ?? ''}`)
      await expect(tab(page, opens), what).toHaveAttribute('aria-selected', 'true')
      if (what === 'only the command line') await expect(row(page, 'laptop-claude')).toBeVisible()
      if (what === 'nothing yet') {
        await shown(page, opens).getByRole('button', { name: 'Save a setup' }).click()
        await expect(page.getByRole('dialog', { name: 'Save a setup' })).toBeVisible()
        await page.keyboard.press('Escape')
        await tab(page, 'Recent copies').click()
        await shown(page, 'Recent copies').getByRole('button', { name: 'Copy to other machines' }).click()
        await expect(page.getByRole('dialog', { name: 'Copy a setup to other machines' })).toBeVisible()
      }
      if (what === 'no machine') await expect(shown(page, opens).getByRole('link', { name: 'Connect a machine' })).toHaveAttribute('href', '/machines#add-machine')
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Copying a setup to other machines is a fleet route, which only accounts answer: an open instance says so, and a
  // viewer in accounts mode sees neither the button nor the line. Both see the command line's setups, with no tabs.
  if (run('copy needs an account')) {
    for (const [what, status, line, button] of [['accounts', {}, 0, 1], ['open', { mode: 'none', user: null }, 1, 0], ['viewer', { user: { id: 1, name: 'V', email: 'v@example.test', role: 'viewer' } }, 0, 0]]) {
      const { context, page, errors } = await open({ status })
      await page.goto(`${base}/profiles`)
      await expect(panel(page).getByRole('link', { name: 'laptop-claude' }), what).toBeVisible()
      await expect(page.getByRole('tab'), what).toHaveCount(what === 'accounts' ? 3 : 0)
      await expect(page.getByRole('button', { name: 'Copy to other machines' }), what).toHaveCount(button)
      await expect(page.getByRole('button', { name: 'Save a setup' }), what).toHaveCount(button)
      await expect(page.getByText('Copying a setup to other machines needs an account.'), what).toHaveCount(line)
      await expect(panel(page).getByRole('button', { name: 'Copy wizard command' }), what).toHaveCount(what === 'viewer' ? 0 : 1)
      await panel(page).getByRole('link', { name: 'laptop-claude' }).click()
      await expect(page.getByRole('heading', { name: 'laptop-claude', exact: true }), what).toBeVisible()
      await expect(panel(page).getByRole('button', { name: 'Rename' }), what).toHaveCount(what === 'viewer' ? 0 : 1)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  if (run('phone')) {
    const preview = { schema_version: 1, os: 'linux', architecture: 'amd64', skills: [], memories: [], classes: [], credentials_included: false, agents: [{ name: 'Claude Code', state: 'ok', components: [{ kind: 'settings', source: '~/.claude/settings.json', scope: 'global' }], omitted: [{ kind: 'credentials', reason: 'never copied' }] }] }
    const kept = record('pi-minimal', [{ ...record('pi-minimal').revisions[0], revision: 1 }])
    kept.revisions[1].preview = preview
    for (const width of [390, 320]) {
      const { context, page, errors } = await open({ width, height: 812, touch: true, routes: { ...routes(), '/api/v2/setup/profiles/pi-minimal': kept } })
      await page.goto(`${base}/profiles?tab=command-line`)
      await expect(count(page)).toHaveText('4 setups')
      const box = await page.getByLabel('Search setups').boundingBox()
      expect(box, `search at ${width}px`).not.toBeNull()
      expect(box.height, `search height at ${width}px`).toBeGreaterThanOrEqual(44)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `document width at ${width}px`).toBe(true)
      await page.getByLabel('Search setups').fill('pi')
      await expect(count(page)).toHaveText('1 of 4 setups')
      await list(page).getByText('How setups are stored').click()
      expect(await small(list(page)), `the tab at ${width}px`).toEqual([])
      await page.getByRole('link', { name: 'pi-minimal' }).click()
      for (const part of ['Prepare this machine', 'Snapshot and capture details', 'Captured contents before exclusions', '1 omitted record', 'Changes from r1 to r2']) await list(page).getByText(part).click()
      await expect(list(page).getByText('Obtain the encrypted snapshot.')).toBeVisible()
      await list(page).getByRole('button', { name: 'Edit exclusions' }).click()
      await expect(list(page).getByRole('checkbox', { name: 'Memory' })).toBeVisible()
      expect(await small(list(page)), `a record at ${width}px`).toEqual([])
      expect(await fits(page), `a record's width at ${width}px`).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Each saved setup names the machines it was compared with, how each stood, and when that was. Review opens today's review
  // with that machine ticked; Compare again asks every machine and shows the new answer.
  if (run('saved setups')) {
    for (const shape of [phone, { width: 1440 }]) {
      const world = { ...worldOf(savedSetup('s1', 'Work', { machines: [compared('laptop', 'same'), compared('pi', 'left_out', { code: 'offline' }), compared('build', 'differs')] }), savedSetup('s2', 'Writing')), source: [] }
      const plan = { agentId: 'a-build', host: 'build', state: 'ready', widens: false, fingerprint: 'f'.repeat(64), files: [{ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', state: 'merge' }] }
      const { context, page, errors } = await open({
        ...shape, terminalMachines: ['laptop', 'build', 'pi'].map(host => terminalMachine(`a-${host}`, host, true)),
        routes: { ...savedRoutes(world), '/api/v2/setup/fleet/source': async request => {
          world.source.push(request.postDataJSON())
          await world.comparing?.wait
          if (world.comparing) world.saved = world.saved.map(item => (item.id === 's1' ? { ...item, machines: ['build', 'laptop', 'pi'].map(host => compared(host, 'same', { at: Date.now() })) } : item))
          return { json: { readId: 'read-1', expiresAt: now + 900_000, source: { agentId: '', host: 'studio', readAt: now, savedId: 's1', savedName: 'Work' }, items: files, machines: [plan] } }
        } },
      })
      await page.goto(`${base}/setups`)
      const item = setup(page, 'Work')
      await expect(item.locator('.facts')).toHaveText('Read from studio 1 day ago 2 files compared 3 hr ago')
      await expect(item.locator('.facts time').last()).toHaveAttribute('title', /\d/)
      await expect(item.locator('[data-machine]')).toHaveText([/!\s*build\s*differs\s*Review/, /✓\s*laptop\s*matches/, /·\s*pi\s*not checked, that machine isn't connected/])
      await expect(item.getByRole('button', { name: /^Review/ })).toHaveCount(1)
      await expect(setup(page, 'Writing').locator('.facts')).toContainText('not compared yet')
      await expect(setup(page, 'Writing').getByRole('button', { name: 'Compare Writing', exact: true })).toBeVisible()
      await expect(shown(page, 'Saved setups')).toContainText('A saved setup stays on the controller, and in its backups, until you delete it.')
      expect(await fits(page)).toBe(true)
      if (shape === phone) expect(await small(shown(page, 'Saved setups'))).toEqual([])

      await item.getByRole('button', { name: 'Review Work on build' }).click()
      const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
      await expect(dialog.getByRole('region', { name: 'What would be copied' })).toBeVisible()
      expect(world.source).toEqual([{ savedId: 's1', targets: ['a-build'] }])
      await expect(dialog.getByRole('region', { name: 'Other machines' }).locator('li[data-machine="build"] input[type="checkbox"]')).toBeChecked()
      // Changing the source drops the one machine the dialog was opened for: the next review covers every machine.
      world.source.length = 0
      await dialog.getByLabel('Copy from').selectOption({ label: 'laptop' })
      await dialog.getByLabel('Copy from').selectOption({ label: 'Work' })
      await dialog.getByRole('button', { name: 'Review setup', exact: true }).click()
      await expect(dialog.getByRole('region', { name: 'What would be copied' })).toBeVisible()
      expect(world.source).toEqual([{ savedId: 's1' }])
      await dialog.getByRole('button', { name: 'Close copy a setup' }).click()
      await expect(dialog).toHaveCount(0)
      await expect(item.getByRole('button', { name: 'Review Work on build' })).toBeFocused()

      // While it compares, the button says so and keeps the focus, and no second comparison starts.
      world.source.length = 0
      world.comparing = gate()
      const button = item.locator('.acts .btn').first()
      await button.click()
      await expect(button).toHaveAccessibleName('Comparing… Work')
      await expect(setup(page, 'Writing').getByRole('button', { name: /^Compare/ })).toBeDisabled()
      await button.click()
      world.comparing.open()
      await expect(item.locator('[data-machine]')).toHaveText([/build\s*matches/, /laptop\s*matches/, /pi\s*matches/])
      await expect(item.locator('.facts')).toContainText('compared just now')
      expect(world.source).toEqual([{ savedId: 's1', compare: true }])
      await expect(button).toBeFocused()
      await expect(panel(page).getByRole('status').first()).toHaveText('Compared Work.')
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // A copy changes the machines it reached, so the saved setup it was made from is compared again when the dialog closes,
  // also when it was chosen inside the dialog.
  if (run('after a copy')) {
    const world = { ...worldOf(savedSetup('s1', 'Work', { machines: [compared('build', 'differs')] })), source: [], copied: false }
    const batch = { id: 'b1', sourceAgentId: '', sourceHost: 'studio', readAt: now, state: 'done', widens: false, contentHeld: false, createdAt: now, updatedAt: now, members: [{ position: 0, agentId: 'a-build', host: 'build', fingerprint: 'f'.repeat(64), widens: false, files: [], state: 'applied', code: '', reason: '', journal: 'j', undoneAt: 0 }] }
    const { context, page, errors } = await open({
      terminalMachines: ['studio', 'build'].map(host => terminalMachine(`a-${host}`, host, true)),
      routes: {
        ...savedRoutes(world),
        '/api/v2/setup/fleet/source': request => {
          world.source.push(request.postDataJSON())
          if (world.copied) world.saved = [savedSetup('s1', 'Work', { machines: [compared('build', 'same', { at: Date.now() })] })]
          return { json: { readId: 'read-1', expiresAt: now + 900_000, source: { agentId: '', host: 'studio', readAt: now, savedId: 's1', savedName: 'Work' }, items: files, machines: [{ agentId: 'a-build', host: 'build', state: 'ready', widens: false, fingerprint: 'f'.repeat(64), files: [{ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', state: 'merge' }] }] } }
        },
        '/api/v2/setup/fleet/batches': request => { if (request.method() === 'POST') { world.copied = true; return { status: 201, json: batch } } return { json: { batches: world.copied ? [batch] : [] } } },
      },
    })
    await page.goto(`${base}/setups`)
    await page.getByRole('button', { name: 'Copy to other machines', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
    await dialog.getByLabel('Copy from').selectOption({ label: 'Work' })
    await dialog.getByRole('button', { name: 'Review setup', exact: true }).click()
    await dialog.getByRole('button', { name: 'Copy to 1 machine', exact: true }).click()
    await page.getByRole('dialog', { name: 'Copy to 1 machine?', exact: true }).getByRole('button', { name: 'Copy to 1 machine', exact: true }).click()
    await expect(dialog.getByRole('status').filter({ hasText: 'Copied to 1 machine.' })).toBeVisible()
    world.source.length = 0
    await dialog.getByRole('button', { name: 'Close copy a setup' }).click()
    await expect(setup(page, 'Work').locator('[data-machine="build"]')).toContainText('matches')
    expect(world.source).toEqual([{ savedId: 's1', compare: true }])
    await expect(tab(page, 'Recent copies')).toHaveText('Recent copies 1')
    expect(errors).toEqual([])
    await context.close()
  }

  // A copy or an undo changes a machine under every setup it was compared with. The server says so of each; the page shows
  // it, and asks again only for the setup the copy was made from.
  if (run('what a copy changed')) {
    const world = { ...worldOf(savedSetup('s1', 'Work', { machines: [compared('laptop', 'same')] }), savedSetup('s2', 'Writing', { machines: [compared('laptop', 'differs'), compared('pi', 'same')] })), source: [], batch: null }
    const { context, page, errors } = await open({
      terminalMachines: ['studio', 'laptop', 'pi'].map(host => terminalMachine(`a-${host}`, host, true)),
      routes: {
        ...savedRoutes(world),
        '/api/v2/setup/fleet/source': async request => {
          const { savedId, targets } = request.postDataJSON()
          world.source.push({ savedId, targets })
          if (savedId === 's1') await world.slow?.wait
          if (!targets) world.saved = world.saved.map(item => (item.id === savedId ? { ...item, machines: ['laptop', 'pi'].map(host => compared(host, 'same', { at: Date.now() })) } : item))
          return world.refused ? { status: 429, json: { error: 'raw', code: 'setup_read_busy' } } : { json: reviewOf(savedId, 'Writing', 'laptop') }
        },
        '/api/v2/setup/fleet/batches': request => {
          if (request.method() !== 'POST') return { json: { batches: world.batch ? [world.batch] : [] } }
          world.batch = batchOf(member('laptop'))
          filesChanged(world, 'laptop')
          return { status: 201, json: world.batch }
        },
        '/api/v2/setup/fleet/batches/b1': () => ({ json: world.batch }),
        '/api/v2/setup/fleet/batches/b1/members/0/undo': () => {
          world.batch = batchOf(member('laptop', { undoneAt: Date.now() }))
          filesChanged(world, 'laptop')
          return { json: world.batch }
        },
      },
    })
    const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
    const copyWriting = async () => {
      await setup(page, 'Writing').getByRole('button', { name: 'Review Writing on laptop' }).click()
      await dialog.getByRole('button', { name: 'Copy to 1 machine', exact: true }).click()
      await page.getByRole('dialog', { name: 'Copy to 1 machine?', exact: true }).getByRole('button', { name: 'Copy to 1 machine', exact: true }).click()
      await expect(dialog.getByRole('status').filter({ hasText: 'Copied to 1 machine.' })).toBeVisible()
      world.source.length = 0
      await dialog.getByRole('button', { name: 'Close copy a setup' }).click()
    }
    const on = (name, host) => setup(page, name).locator(`[data-machine="${host}"]`)
    await page.goto(`${base}/setups`)
    await expect(on('Work', 'laptop')).toContainText('matches')
    await copyWriting()
    await expect(on('Writing', 'laptop')).toContainText('matches')
    await expect(on('Work', 'laptop')).toHaveText(/·\s*laptop\s*not checked, its files may have changed since/)
    // When the files changed is not when anything was compared.
    await expect(setup(page, 'Work').locator('.facts')).toContainText('not compared since a change')
    await expect(setup(page, 'Work').getByRole('button', { name: 'Compare Work', exact: true })).toBeVisible()
    expect(world.source).toEqual([{ savedId: 's2' }])

    // An undo from Recent copies: nothing is compared, and nothing says the machine still stands as it did.
    await tab(page, 'Recent copies').click()
    await shown(page, 'Recent copies').getByRole('button', { name: /^Open the copy/ }).click()
    await dialog.getByRole('button', { name: /^Undo/ }).click()
    await page.getByRole('dialog', { name: /^Undo/ }).getByRole('button', { name: /^Undo/ }).click()
    await expect(dialog).toContainText('Undone')
    world.source.length = 0
    await dialog.getByRole('button', { name: 'Close copy a setup' }).click()
    await tab(page, 'Saved setups').click()
    await expect(on('Writing', 'laptop')).toContainText('not checked, its files may have changed since')
    await expect(on('Writing', 'pi')).toContainText('matches')
    await expect(setup(page, 'Writing').locator('.facts')).toContainText('compared just now')
    expect(world.source).toEqual([])

    // Another setup is still being compared when the dialog closes. The one that was copied has its turn after it, and what
    // became of the first stays on the page.
    // The focus stays on a button that can be pressed.
    world.saved = world.saved.map(item => (item.id === 's2' ? { ...item, machines: [compared('laptop', 'differs')] } : item))
    await page.reload()
    world.slow = gate()
    await setup(page, 'Work').getByRole('button', { name: 'Compare Work', exact: true }).click()
    await copyWriting()
    await expect(on('Writing', 'laptop')).toContainText('not checked')
    await expect(setup(page, 'Writing').getByRole('button', { name: 'Copy to… from Writing' })).toBeFocused()
    await setup(page, 'Work').getByRole('button', { name: 'Comparing… Work' }).focus()
    expect(world.source).toEqual([])
    world.refused = true
    world.slow.open()
    await expect(page.getByRole('alert')).toContainText('Work was not compared.')
    await expect.poll(() => world.source).toEqual([{ savedId: 's2' }])
    await expect(on('Writing', 'laptop')).toContainText('matches')
    await expect(page.getByRole('alert')).toContainText('Work was not compared.')
    await expect(setup(page, 'Work').getByRole('button', { name: 'Copy to… from Work' })).toBeFocused()
    expect(errors).toEqual([])
    await context.close()
  }

  // What was found before the setup was last changed is not shown as how a machine stands now, and the time given is that of
  // the oldest answer shown.
  if (run('an old comparison')) {
    const world = worldOf(
      savedSetup('s1', 'Work', { updatedAt: now - 2 * HOUR, machines: [compared('laptop', 'same'), compared('build', 'differs')] }),
      savedSetup('s2', 'Writing', { machines: [compared('laptop', 'same', { at: now - 5 * HOUR }), compared('build', 'same', { at: now - HOUR })] }),
    )
    const { context, page, errors } = await open({ routes: savedRoutes(world) })
    await page.goto(`${base}/setups`)
    await expect(setup(page, 'Work').locator('[data-machine]')).toHaveText([/laptop\s*not checked, the setup has changed since/, /build\s*not checked, the setup has changed since/])
    await expect(setup(page, 'Work')).toContainText('not compared since a change')
    await expect(setup(page, 'Work')).not.toContainText('matches')
    await expect(setup(page, 'Writing')).toContainText('compared 5 hr ago')
    expect(errors).toEqual([])
    await context.close()
  }

  // A comparison that fails says which setup, stays until it is dealt with, and keeps what was there; a second try clears it.
  if (run('a comparison that fails')) {
    const world = { ...worldOf(savedSetup('s1', 'Work', { machines: [compared('laptop', 'same')] })), down: false }
    let refused = true
    const { context, page } = await open({ routes: { ...savedRoutes(world), '/api/v2/setup/fleet/source': () => (refused ? { status: 429, json: { error: 'raw', code: 'setup_read_busy' } } : { json: { readId: 'r', expiresAt: 1, source: {}, items: [], machines: [] } }) } })
    await page.goto(`${base}/setups`)
    await setup(page, 'Work').getByRole('button', { name: 'Compare again Work' }).click()
    const alert = page.getByRole('alert')
    await expect(alert).toContainText('Work was not compared.')
    await expect(setup(page, 'Work')).toContainText('compared 3 hr ago')
    // Longer than a message that leaves by itself would stay.
    await page.waitForTimeout(8500)
    await expect(alert).toBeVisible()
    refused = false
    await alert.getByRole('button', { name: 'Try again' }).press('Enter')
    await expect(alert).toHaveCount(0)
    // The button that was pressed went with the message.
    await expect(tab(page, 'Saved setups')).toBeFocused()
    await expect(panel(page).getByRole('status').first()).toHaveText('Compared Work.')
    await context.close()
  }

  // The ⋯ menu: what is inside by name and size, a new name, which setup new machines are offered, and Delete.
  if (run('menu')) {
    for (const shape of [phone, { width: 1440 }]) {
      const world = worldOf(savedSetup('s1', 'Work'), savedSetup('s2', 'Writing', { forNewMachines: true }), savedSetup('s3', 'Zed'))
      const { context, page, errors } = await open({ ...shape, routes: savedRoutes(world) })
      await page.goto(`${base}/setups`)
      const names = () => shown(page, 'Saved setups').locator('li[data-saved] h2')
      await expect(names()).toHaveText(['Work', 'Writing', 'Zed'])
      const dots = name => page.getByRole('button', { name: `More for ${name}`, exact: true })

      await more(page, 'Work', "See what's inside")
      const inside = page.getByRole('dialog', { name: "What's inside Work" })
      await expect(inside.locator('li')).toHaveText([/Claude Code instructions \(CLAUDE\.md\)\s*812 bytes/, /Claude Code settings \(settings\.json\)\s*1\.5 KB/])
      await expect(inside).toContainText('never what is in them')
      await inside.getByRole('button', { name: /^Close/ }).click()
      await expect(dots('Work')).toBeFocused()

      // The same name is no change, and is not sent.
      await more(page, 'Work', 'Rename')
      const rename = page.getByRole('dialog', { name: 'Rename Work' })
      await expect(rename.getByRole('textbox', { name: 'Name' })).toBeFocused()
      await page.keyboard.press('Enter')
      await expect(rename).toHaveCount(0)
      expect(world.calls).toEqual([])
      // A name that is taken is refused inside the dialog, in the server's words, with what was typed still there.
      await more(page, 'Work', 'Rename')
      world.refuse = { PATCH: { status: 409, json: { error: 'A saved setup called writing already exists. Choose another name.', code: 'setup_saved_exists', field: 'name' } } }
      await rename.getByRole('textbox', { name: 'Name' }).fill('writing')
      await rename.getByRole('button', { name: 'Rename', exact: true }).click()
      await expect(rename.getByRole('alert')).toHaveText('A saved setup called writing already exists. Choose another name.')
      await expect(rename.getByRole('textbox', { name: 'Name' })).toHaveValue('writing')
      world.refuse = null
      await rename.getByRole('textbox', { name: 'Name' }).fill('Office')
      await rename.getByRole('textbox', { name: 'Name' }).press('Enter')
      await expect(rename).toHaveCount(0)
      // It keeps its place in the list.
      await expect(names()).toHaveText(['Office', 'Writing', 'Zed'])
      await expect(dots('Office')).toBeFocused()
      expect(world.calls.splice(0)).toEqual([['PATCH', 's1', { name: 'writing' }], ['PATCH', 's1', { name: 'Office' }]])

      // One setup is offered at a time, and the menu says which this one takes over from.
      await dots('Office').click()
      const offer = page.getByRole('menuitem', { name: /^Offer to new machines/ })
      await expect(offer).toContainText('Instead of Writing')
      await offer.click()
      await expect(setup(page, 'Office').locator('.facts')).toContainText('offered to new machines')
      await expect(setup(page, 'Writing').locator('.facts')).not.toContainText('offered to new machines')
      await expect(page.getByRole('status').filter({ hasText: 'Office is offered to new machines. Writing no longer is.' })).toBeVisible()
      await more(page, 'Office', 'Stop offering to new machines')
      await expect(setup(page, 'Office').locator('.facts')).not.toContainText('offered to new machines')
      expect(world.calls.splice(0)).toEqual([['PATCH', 's1', { forNewMachines: true }], ['PATCH', 's1', { forNewMachines: false }]])

      // Delete asks first; a refusal stays on the page, and what is gone leaves the focus on something that exists.
      await more(page, 'Writing', 'Delete setup')
      const ask = page.getByRole('dialog', { name: 'Delete Writing?', exact: true })
      await expect(ask).toContainText('Machines keep the files they already have.')
      await ask.getByRole('button', { name: 'Cancel' }).click()
      await expect(dots('Writing')).toBeFocused()
      expect(world.calls).toEqual([])
      world.refuse = { DELETE: { status: 500, json: { error: 'The disk is full.' } } }
      await more(page, 'Writing', 'Delete setup')
      await ask.getByRole('button', { name: 'Delete', exact: true }).click()
      await expect(page.getByRole('alert')).toContainText('The disk is full.')
      await expect(names()).toHaveText(['Office', 'Writing', 'Zed'])
      world.refuse = null
      await more(page, 'Writing', 'Delete setup')
      await expect(page.getByRole('alert')).toHaveCount(0)
      await ask.getByRole('button', { name: 'Delete', exact: true }).click()
      await expect(names()).toHaveText(['Office', 'Zed'])
      await expect(tab(page, 'Saved setups')).toHaveText('Saved setups 2')
      await expect(tab(page, 'Saved setups')).toBeFocused()
      expect(await fits(page)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Each list fails by itself, says so in its own tab and can be read again; a refresh that fails keeps what was showing.
  if (run('a read that fails')) {
    const world = { ...worldOf(savedSetup('s1', 'Work')), down: true }
    const { context, page, errors } = await open({ routes: { ...routes(), ...savedRoutes(world) } })
    await page.goto(`${base}/setups`)
    await expect(shown(page, 'Saved setups').getByRole('alert')).toContainText('The saved setups could not be read.')
    await expect(tab(page, 'Saved setups')).toHaveText('Saved setups')
    await expect(shown(page, 'Saved setups')).not.toContainText('is kept here')
    await tab(page, 'From the command line').click()
    await expect(row(page, 'laptop-claude')).toBeVisible()
    await expect(list(page).getByRole('alert')).toHaveCount(0)
    await tab(page, 'Saved setups').click()
    world.down = false
    await shown(page, 'Saved setups').getByRole('button', { name: 'Try again' }).click()
    await expect(setup(page, 'Work')).toBeVisible()
    await expect(shown(page, 'Saved setups').getByRole('alert')).toHaveCount(0)
    await expect(tab(page, 'Saved setups')).toBeFocused()
    // The change went through and the reading after it did not: the row says what the change answered.
    world.down = true
    await more(page, 'Work', /^Offer to new machines/)
    await expect(shown(page, 'Saved setups').getByRole('alert')).toBeVisible()
    await expect(setup(page, 'Work').locator('.facts')).toContainText('offered to new machines')
    expect(errors).toEqual([])
    await context.close()
  }

  // A read that was on its way when something changed does not put the old answer back.
  if (run('a late read')) {
    const world = worldOf(savedSetup('s1', 'Work'), savedSetup('s2', 'Writing'))
    const { context, page, errors } = await open({ routes: savedRoutes(world) })
    let late
    await page.goto(`${base}/setups`)
    await page.getByRole('button', { name: 'Copy to other machines', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
    // The dialog has read the list for itself; the next read is the page's own, as the dialog closes.
    await expect(dialog.getByLabel('Copy from')).toContainText('Work')
    await page.route('**/api/v2/setup/saved', async route => {
      if (late) return route.fallback()
      late = gate()
      const old = { saved: world.saved }
      await late.wait
      await route.fulfill({ json: old })
    })
    await dialog.getByRole('button', { name: 'Close copy a setup' }).click()
    await expect.poll(() => !!late).toBe(true)
    await more(page, 'Work', 'Rename')
    await page.getByRole('dialog', { name: 'Rename Work' }).getByRole('textbox', { name: 'Name' }).fill('Office')
    await page.keyboard.press('Enter')
    await expect(setup(page, 'Office')).toBeVisible()
    late.open()
    await page.waitForTimeout(300)
    await expect(setup(page, 'Office')).toBeVisible()
    await expect(setup(page, 'Work')).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  // Names of any length wrap: every button stays on its row and on the screen.
  if (run('long names')) {
    const long = 'a_very_long_setup_name_with_no_spaces_for_the_office_and_home_xx'
    const host = 'builder-with-a-really-long-machine-name-in-the-basement.example.internal'
    for (const shape of [phone, { width: 1440 }]) {
      const world = worldOf(savedSetup('s1', long, { sourceHost: host, machines: [compared(host, 'differs'), compared('pi', 'left_out', { code: 'unsupported' })] }), savedSetup('s2', `${long}2`, { forNewMachines: true, newMachines: [{ agentId: 'a-new', host }] }))
      const { context, page, errors } = await open({ ...shape, routes: { ...routes(), ...savedRoutes(world), '/api/v2/setup/profiles': { profiles: [{ ...profiles[0], name: long.repeat(2) }] } } })
      await page.goto(`${base}/setups`)
      await expect(shown(page, 'Saved setups').locator('li[data-saved]')).toHaveCount(2)
      await page.getByRole('button', { name: `More for ${long}`, exact: true }).click()
      await expect(page.getByRole('menuitem', { name: /^Offer to new machines/ })).toContainText(`Instead of ${long}2`)
      const edges = await page.locator('main button, main a, [role="menu"], [role="menuitem"]').evaluateAll(nodes => nodes.filter(node => node.getClientRects().length && !node.closest('.vh')).map(node => node.getBoundingClientRect()).filter(box => box.left < 0 || box.right > innerWidth + 0.5).length)
      expect(edges).toBe(0)
      expect(await fits(page)).toBe(true)
      await page.keyboard.press('Escape')
      await tab(page, 'From the command line').click()
      await expect(list(page).locator('tbody tr')).toHaveCount(1)
      expect(await fits(page)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Above the tabs, whichever is open: the machines that are new and have not had the setup new machines are offered. The
  // review opens with all of them ticked.
  if (run('new machines')) {
    const hosts = ['den', 'attic', 'New box', 'shed']
    const world = { ...worldOf(savedSetup('s1', 'Work'), savedSetup('s2', 'Writing', { forNewMachines: true })), source: [], running: null }
    const add = (...hosts) => { world.saved = world.saved.map(item => (item.id === 's2' ? { ...item, machines: [], newMachines: hosts.map(host => ({ agentId: `a-${host}`, host })) } : item)) }
    const options = {
      terminalMachines: hosts.map(host => terminalMachine(`a-${host}`, host, true)),
      routes: {
        ...routes(), ...savedRoutes(world),
        '/api/v2/setup/fleet/batches/active': () => ({ json: world.running }),
        '/api/v2/setup/fleet/source': request => {
          const { savedId, targets } = request.postDataJSON()
          world.source.push({ savedId, targets })
          world.saved = world.saved.map(item => (item.id === savedId ? { ...item, newMachines: [], machines: targets.map(id => compared(id.slice(2), 'differs', { at: Date.now() })) } : item))
          return { json: reviewOf(savedId, 'Writing', ...targets.map(id => id.slice(2))) }
        },
      },
    }
    for (const shape of [phone, { width: 1440 }]) {
      add('New box')
      world.source.length = 0
      world.running = batchOf(member('den', { state: 'running' }))
      world.running.state = 'running'
      const { context, page, errors } = await open({ ...shape, ...options })
      const notice = page.locator('main .notice').filter({ hasText: 'new' })
      await page.goto(`${base}/setups`)
      for (const name of ['Recent copies', 'From the command line', 'Saved setups']) {
        await tab(page, name).click()
        await expect(notice.getByRole('status')).toHaveText('New box is new and has not had Writing yet.')
        await expect(notice.getByRole('button', { name: 'Review Writing on New box' })).toBeVisible()
        await expect(page.locator('main .notice').filter({ hasText: 'A setup copy is in progress.' })).toBeVisible()
      }
      const [above, tabs] = await Promise.all([notice.boundingBox(), page.getByRole('tablist').boundingBox()])
      expect(above.y + above.height).toBeLessThanOrEqual(tabs.y)
      if (shape === phone) expect(await small(page.locator('main .notice'))).toEqual([])
      expect(await fits(page)).toBe(true)
      // The machine keeps its place on the setup's row.
      await expect(setup(page, 'Writing').locator('[data-machine="New box"]')).toContainText('new, not copied yet')
      await expect(setup(page, 'Writing').getByRole('button', { name: 'Review Writing on New box' })).toBeVisible()

      world.running = null
      add(...hosts)
      await page.reload()
      await expect(notice.getByRole('status')).toHaveText('4 machines are new and have not had Writing yet.')
      add('den', 'attic', 'New box')
      await page.goto(`${base}/setups?tab=copies`)
      await expect(notice).toHaveCount(1)
      await expect(notice.getByRole('status')).toHaveText('den, attic and New box are new and have not had Writing yet.')
      await notice.getByRole('button', { name: /^Review/ }).click()
      const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
      await expect(dialog.getByRole('region', { name: 'Other machines' }).getByRole('checkbox', { checked: true })).toHaveCount(3)
      expect(world.source).toEqual([{ savedId: 's2', targets: ['a-den', 'a-attic', 'a-New box'] }])
      // They have been compared now, so they are not new: the notice goes, and the focus it had goes to the tab.
      await dialog.getByRole('button', { name: 'Close copy a setup' }).click()
      await expect(notice).toHaveCount(0)
      await expect(tab(page, 'Recent copies')).toBeFocused()
      expect(errors).toEqual([])
      await context.close()
    }

    add('New box')
    const { context, page } = await open({ ...options, status: { user: { id: 1, name: 'V', email: 'v@example.test', role: 'viewer' } } })
    await page.goto(`${base}/setups`)
    await expect(panel(page).getByRole('link', { name: 'laptop-claude' })).toBeVisible()
    await expect(page.getByText('New box')).toHaveCount(0)
    await expect(page.getByRole('button', { name: /^Review/ })).toHaveCount(0)
    await context.close()
  }

  // A saved setup can be offered to each machine as it is added. The Setups page then lists the machines it has not been
  // compared with; the Add a machine dialog says the setup is ready once the machine is, and its button opens the review at
  // /setups?saved=<id>&to=<agentId> with that machine ticked.
  if (run('saved setup offered to new machines')) {
    const plan = { agentId: 'a-new', host: 'New box', state: 'ready', widens: false, fingerprint: 'f'.repeat(64), files: [{ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', state: 'create' }] }
    const saved = world => ({ id: 's1', name: 'WORK', sourceHost: 'Studio', readAt: now, items: files, forNewMachines: world.on, createdAt: 1, updatedAt: 1, machines: [], newMachines: world.on ? [{ agentId: 'a-new', host: 'New box' }] : [] })
    const routesFor = world => ({
      '/api/v2/setup/saved': () => ({ json: { saved: [saved(world)] } }),
      '/api/v2/setup/saved/s1': request => {
        world.patches.push(request.postDataJSON())
        world.on = request.postDataJSON().forNewMachines
        return { json: saved(world) }
      },
      '/api/v2/setup/fleet/source': request => {
        world.source.push(request.postDataJSON())
        return { json: { readId: 'read-1', expiresAt: now + 900_000, source: { agentId: '', host: 'Studio', readAt: now, savedId: 's1', savedName: 'WORK' }, items: files, machines: [plan] } }
      },
    })
    for (const shape of [phone, { width: 1280, height: 900 }]) {
      // The Setups page: offer it, see the machine that has not had it, review it. /setups works as well as the old /profiles.
      const world = { on: false, patches: [], source: [] }
      const { context, page, errors } = await open({ ...shape, terminalMachines: [terminalMachine('a-new', 'New box', true)], routes: routesFor(world) })
      await page.goto(`${base}/setups`)
      const item = setup(page, 'WORK')
      await expect(item.locator('[data-machine]')).toHaveCount(0)
      await more(page, 'WORK', /^Offer to new machines$/)
      await expect(item.locator('[data-machine="New box"]')).toContainText('new, not copied yet')
      expect(world.patches).toEqual([{ forNewMachines: true }])
      await item.getByRole('button', { name: 'Review WORK on New box' }).click()
      const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
      await expect(dialog.getByRole('region', { name: 'What would be copied' })).toBeVisible()
      expect(world.source).toEqual([{ savedId: 's1', targets: ['a-new'] }])
      expect(await fits(page)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }

    // The Add a machine dialog, ready for a machine that is already reporting: the line and the button, then the address.
    const world = { on: true, patches: [], source: [] }
    const agent = { id: 'a-new', host: 'workstation', version: 'dev', paused: false, autoUpdate: false, lastSeen: now }
    const group = { id: 'scope-workstation', host: 'workstation', name: 'workstation', kind: 'agent', agent: 'agents', project: '', complete: true, scannedAt: now, lastSeen: now, skills: [], skillCount: 1, content: { state: 'observed', skills: [] }, os: 'linux', arch: 'amd64', version: 'dev' }
    const sync = { environments: [group], machines: [{ host: 'workstation', groups: [group], skillCount: 0 }], agents: [agent], targets: [], jobs: [], runs: [], updateJobs: [] }
    const { context, page, errors } = await open({ width: 1280, height: 900, sync, inventory: { environments: [group], machines: sync.machines }, terminalMachines: [terminalMachine('a-new', 'workstation', true)], routes: routesFor(world) })
    await page.goto(`${base}/machines`)
    await page.getByRole('button', { name: 'Add a machine', exact: true }).first().click()
    const add = page.getByRole('dialog', { name: 'Add a machine', exact: true })
    await add.getByPlaceholder('e.g. studio-laptop').fill('workstation')
    await expect(add.getByText('Your saved setup WORK is ready for this machine.')).toBeVisible()
    const link = add.getByRole('link', { name: 'Review and copy setup' })
    await expect(link).toHaveAttribute('href', '/setups?saved=s1&to=a-new')
    await link.click()
    const copy = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
    await expect(copy.getByRole('region', { name: 'What would be copied' })).toBeVisible()
    expect(world.source).toEqual([{ savedId: 's1', targets: ['a-new'] }])
    await expect(copy.getByRole('region', { name: 'Other machines' }).locator('li[data-machine="New box"] input[type="checkbox"]')).toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }
} finally {
  await browser.close()
}
console.log('Setups: three tabs, each machine named with how it stood and when, the actions of a saved setup, and the command line table with its full-width detail.')

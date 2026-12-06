// Setups is a master-detail page: the saved profiles now sit in the same collection panel as the
// other directory pages, with a count, a search and honest recency, while the detail keeps its work.
import { chromium, expect } from '@playwright/test'
import { openWorkspace, terminalMachine } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const now = Date.now()
const names = ['laptop-claude', 'build-server', 'workstation', 'pi-minimal']
const profiles = names.map((name, i) => ({ name, revision: 2, snapshotId: `snap-${name}`, snapshotDigest: 'sha256:' + String(i).repeat(64), updatedAt: now - i * 86_400_000 }))
const record = name => ({
  schema_version: 1,
  name,
  revisions: [{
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
const open = options => openWorkspace(browser, { width: 1440, routes: routes(), ...options })
const panel = page => page.getByRole('region', { name: 'Setups' })
const count = page => panel(page).getByRole('status').first()
const row = (page, name) => panel(page).getByRole('button', { name: new RegExp(`^${name}`) })

try {
  if (run('count and search')) {
    const { context, page, errors } = await open({})
    await page.goto(`${base}/profiles`)
    await expect(count(page)).toHaveText('4 setups')
    await expect(row(page, 'laptop-claude')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'laptop-claude', exact: true })).toBeVisible()
    await expect(page.getByText('Latest revision 2 · 1 kept', { exact: true })).toBeVisible()

    await page.getByLabel('Search setups').fill('build')
    await expect(count(page)).toHaveText('1 of 4 setups')
    await expect(row(page, 'build-server')).toBeVisible()
    await expect(panel(page).getByRole('button')).toHaveCount(1)

    await page.getByLabel('Search setups').fill('nowt')
    await expect(count(page)).toHaveText('0 of 4 setups')
    await expect(page.getByText('No setup matches “nowt”.')).toBeVisible()
    await page.getByRole('button', { name: 'Clear search' }).click()
    await expect(count(page)).toHaveText('4 setups')
    await expect(panel(page).getByRole('button')).toHaveCount(4)
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('choosing a profile')) {
    const { context, page, errors } = await open({})
    await page.goto(`${base}/profiles`)
    await expect(row(page, 'laptop-claude')).toHaveAttribute('aria-pressed', 'true')
    await row(page, 'build-server').click()
    await expect(row(page, 'build-server')).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByRole('heading', { name: 'build-server', exact: true })).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
  }

  // Copying a setup to other machines is a fleet route, which only accounts answer: an open instance says so, and a
  // viewer in accounts mode sees neither the button nor the line.
  if (run('copy needs an account')) {
    for (const [what, status, line, button] of [['accounts', {}, 0, 1], ['open', { mode: 'none', user: null }, 1, 0], ['viewer', { user: { id: 1, name: 'V', email: 'v@example.test', role: 'viewer' } }, 0, 0]]) {
      const { context, page, errors } = await open({ status })
      await page.goto(`${base}/profiles`)
      await expect(row(page, 'laptop-claude'), what).toBeVisible()
      await expect(page.getByRole('button', { name: 'Copy to other machines' }), what).toHaveCount(button)
      await expect(page.getByText('Copying a setup to other machines needs an account.'), what).toHaveCount(line)
      await expect(page.getByRole('button', { name: 'Create a setup' }), what).toHaveCount(what === 'viewer' ? 0 : 1)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  if (run('phone')) {
    for (const width of [390, 320]) {
      const { context, page, errors } = await open({ width, height: 812, touch: true })
      await page.goto(`${base}/profiles`)
      const box = await page.getByLabel('Search setups').boundingBox()
      expect(box, `search at ${width}px`).not.toBeNull()
      expect(box.height, `search height at ${width}px`).toBeGreaterThanOrEqual(44)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `document width at ${width}px`).toBe(true)
      await page.getByLabel('Search setups').fill('pi')
      await expect(count(page)).toHaveText('1 of 4 setups')
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // A saved setup says which machines match it. "Compare with machines" asks the controller to review it against every
  // machine and then shows the new answer; "Review and copy" beside a differing machine opens the copy dialog on that
  // saved setup with only that machine reviewed and ticked.
  if (run('saved setups')) {
    for (const width of [390, 1280]) {
      const machine = (agentId, host, state, code = '') => ({ agentId, host, state, code, checkedAt: now })
      const files = [{ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', format: 'text', bytes: 812 }]
      const world = { machines: [machine('a-laptop', 'Laptop', 'same'), machine('a-build', 'Build server', 'differs'), machine('a-pi', 'Pi box', 'left_out', 'offline')], source: [] }
      const plan = { agentId: 'a-build', host: 'Build server', state: 'ready', widens: false, fingerprint: 'f'.repeat(64), files: [{ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', state: 'merge' }] }
      const { context, page, errors } = await open({
        width, height: width === 390 ? 844 : 900, touch: width === 390,
        terminalMachines: [terminalMachine('a-laptop', 'Laptop', true), terminalMachine('a-build', 'Build server', true), terminalMachine('a-pi', 'Pi box', true)],
        routes: {
          '/api/v2/setup/saved': () => ({ json: { saved: [{ id: 's1', name: 'WORK', sourceHost: 'Studio', readAt: now, items: files, forNewMachines: false, createdAt: 1, updatedAt: 1, machines: world.machines }] } }),
          '/api/v2/setup/fleet/source': request => {
            const body = request.postDataJSON()
            world.source.push(body)
            if (!body.targets) world.machines = [machine('a-laptop', 'Laptop', 'same'), machine('a-build', 'Build server', 'same'), machine('a-pi', 'Pi box', 'same')]
            return { json: { readId: 'read-1', expiresAt: now + 900_000, source: { agentId: '', host: 'Studio', readAt: now, savedId: 's1', savedName: 'WORK' }, items: files, machines: [plan] } }
          },
        },
      })
      await page.goto(`${base}/profiles`)
      const saved = page.getByRole('region', { name: 'Saved setups' })
      const item = saved.locator('li[data-saved="WORK"]')
      await expect(item).toContainText('Same on 1 machine. Differs on Build server. Not checked: Pi box.')
      await expect(item.getByRole('button', { name: /^Review and copy/ })).toHaveCount(1)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)

      // Review and copy opens the dialog on the saved setup with only that machine reviewed, and ticks it.
      await item.getByRole('button', { name: /^Review and copy/ }).click()
      const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
      await expect(dialog.getByRole('region', { name: 'What would be copied' })).toBeVisible()
      expect(world.source).toEqual([{ savedId: 's1', targets: ['a-build'] }])
      await expect(dialog.getByRole('region', { name: 'Other machines' }).locator('li[data-machine="Build server"] input[type="checkbox"]')).toBeChecked()
      // Changing the source drops the one machine the dialog was opened for: the next review covers every machine.
      world.source.length = 0
      await dialog.getByLabel('Copy from').selectOption({ label: 'Laptop' })
      await dialog.getByLabel('Copy from').selectOption({ label: 'WORK' })
      await dialog.getByRole('button', { name: 'Review setup', exact: true }).click()
      await expect(dialog.getByRole('region', { name: 'What would be copied' })).toBeVisible()
      expect(world.source).toEqual([{ savedId: 's1' }])
      world.machines = [machine('a-laptop', 'Laptop', 'same'), machine('a-build', 'Build server', 'differs'), machine('a-pi', 'Pi box', 'left_out', 'offline')]
      await dialog.getByRole('button', { name: 'Close copy a setup' }).click()
      await expect(dialog).toHaveCount(0)

      // Compare with machines asks about every machine and shows what the controller now remembers.
      world.source.length = 0
      await item.getByRole('button', { name: /^Compare with machines/ }).click()
      await expect(item).toContainText('Same on 3 machines.')
      expect(world.source).toEqual([{ savedId: 's1' }])
      await expect(item.getByRole('button', { name: /^Review and copy/ })).toHaveCount(0)
      if (width === 390) {
        const small = await item.locator('button').evaluateAll(nodes => nodes.map(node => Math.round(node.getBoundingClientRect().height)).filter(height => height < 44))
        expect(small).toEqual([])
      }
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // A saved setup can be offered to each machine as it is added. The Setups page has the tick box and lists the machines it has
  // not been compared with; the Add a machine dialog says the setup is ready once the machine is, and its button opens the
  // review at /setups?saved=<id>&to=<agentId> with that machine ticked.
  if (run('saved setup offered to new machines')) {
    const files = [{ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', format: 'text', bytes: 812 }]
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
    for (const width of [390, 1280]) {
      // The Setups page: tick, see the machine that has not had it, review it. The old /profiles address works as well as /setups.
      const world = { on: false, patches: [], source: [] }
      const { context, page, errors } = await open({
        width, height: width === 390 ? 844 : 900, touch: width === 390,
        terminalMachines: [terminalMachine('a-new', 'New box', true)], routes: routesFor(world),
      })
      await page.goto(`${base}/setups`)
      const item = page.getByRole('region', { name: 'Saved setups' }).locator('li[data-saved="WORK"]')
      const tick = item.getByRole('checkbox', { name: /^Offer this setup when a machine is added/ })
      await expect(tick).not.toBeChecked()
      await expect(item.locator('[data-new-machine]')).toHaveCount(0)
      await tick.check()
      await expect(item.locator('[data-new-machine="New box"]')).toContainText('New box has not had this setup yet.')
      expect(world.patches).toEqual([{ forNewMachines: true }])
      await item.locator('[data-new-machine="New box"]').getByRole('button', { name: /^Review and copy/ }).click()
      const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
      await expect(dialog.getByRole('region', { name: 'What would be copied' })).toBeVisible()
      expect(world.source).toEqual([{ savedId: 's1', targets: ['a-new'] }])
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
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
console.log('Setups: profiles in one panel, a count and search, honest selection and a phone layout.')

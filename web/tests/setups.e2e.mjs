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
} finally {
  await browser.close()
}
console.log('Setups: profiles in one panel, a count and search, honest selection and a phone layout.')

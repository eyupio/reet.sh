// A list page that cannot be read says so and offers Try again; only a refusal that says the list is absent or private
// says "That list is not here."
import { chromium, expect } from '@playwright/test'
import { openWorkspace, skill } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const now = Date.now()
const detail = { id: 7, ownerId: 1, ownerName: 'Sam', name: 'Team favourites', description: 'Skills the team uses.', visibility: 'team', slug: 'team-favourites', role: 'owner', skillCount: 0, memberCount: 1, createdAt: now, updatedAt: now, skills: [], members: [{ id: 1, name: 'Sam', email: 's@e.test', role: 'owner' }], linkEnabled: false, canEdit: true, canManage: true, canTransfer: true, audience: { people: [], excluded: [] } }

try {
  for (const width of [390, 1280]) {
    // A server error: the page says it could not read the list, and Try again reads it.
    let fail = true
    const { context, page, errors } = await openWorkspace(browser, { width, routes: {
      '/api/v2/lists/7': () => (fail ? { status: 500, json: { error: 'The server could not read that list.' } } : detail),
    } })
    await page.goto(`${base}/lists/7`)
    await expect(page.getByRole('heading', { name: 'The list could not be read.' })).toBeVisible()
    await expect(page.getByText('That list is not here.')).toHaveCount(0)
    fail = false
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByRole('heading', { name: 'Team favourites' })).toBeVisible()
    expect(errors).toEqual([])
    await context.close()

    // A list that is absent: the old words, and no Try again.
    const gone = await openWorkspace(browser, { width, routes: { '/api/v2/lists/7': () => ({ status: 404, json: { error: 'That list does not exist.' } }) } })
    await gone.page.goto(`${base}/lists/7`)
    await expect(gone.page.getByRole('heading', { name: 'That list is not here.' })).toBeVisible()
    await expect(gone.page.getByRole('button', { name: 'Try again' })).toHaveCount(0)
    await gone.context.close()

    // A list that has been read and can't be read again keeps what was showing and says so. One deleted since is not here.
    const skills = ['one', 'two'].map(name => ({ ...skill(name), useCount: 0, memberCount: 1, addedAt: now }))
    let answer = { ...detail, skills, skillCount: 2 }
    const changed = await openWorkspace(browser, { width, routes: {
      '/api/v2/lists/7': () => answer,
      '/api/v2/lists/7/order': { status: 409, json: { error: 'This list changed. Reload to see it as it is now.', code: 'list_changed' } },
    } })
    await changed.page.goto(`${base}/lists/7`)
    await expect(changed.page.locator('li[data-skill]')).toHaveCount(2)
    const alert = changed.page.getByRole('alert')
    const again = alert.getByRole('button', { name: 'Try again' })
    const reload = async () => {
      await changed.page.getByRole('button', { name: 'More for two' }).click()
      await changed.page.getByRole('menuitem', { name: 'Move up' }).click()
      await alert.getByRole('button', { name: 'Reload the list' }).click()
    }
    const refused = answer = { status: 500, json: { error: 'The server could not read that list.' } }
    await reload()
    await expect(alert).toContainText('The server could not read that list.')
    await expect(alert).not.toContainText('This list changed')
    await expect(changed.page.getByRole('heading', { name: 'Team favourites' })).toBeVisible()
    await expect(changed.page.locator('li[data-skill]')).toHaveCount(2)
    // The message offers the read again, for as long as it fails.
    answer = { ...detail, skills: [...skills, { ...skills[0], id: 'demo/toolkit/three', name: 'three' }], skillCount: 3 }
    await again.click()
    await expect(changed.page.locator('li[data-skill]')).toHaveCount(3)
    await expect(alert).toHaveCount(0)
    await expect(changed.page.getByRole('button', { name: 'More for Team favourites' })).toBeFocused()
    answer = refused
    await reload()
    await expect(again).toBeVisible()
    answer = { status: 404, json: { error: 'That list does not exist.' } }
    await again.click()
    await expect(changed.page.getByRole('heading', { name: 'That list is not here.' })).toBeVisible()
    await changed.context.close()
  }
} finally {
  await browser.close()
}
console.log('List page: a failed read says so and retries; only a missing list says it is not here; a failed reload keeps the rows.')

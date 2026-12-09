// A list page that cannot be read says so and offers Try again; only a refusal that says the list is absent or private
// says "That list is not here."
import { chromium, expect } from '@playwright/test'
import { openWorkspace } from './helpers/workspace.mjs'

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
  }
} finally {
  await browser.close()
}
console.log('List page: a failed read says so and retries; only a missing list says it is not here.')

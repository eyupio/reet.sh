// Admin → Operator tokens: the owner makes a token for whoever looks after the controller (shown once),
// reads when each was last used and when it ends, and revokes one after a confirmation.
import { chromium, expect } from '@playwright/test'
import { openWorkspace, owner } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const now = Date.now()
const DAY = 86_400_000
const adminStatus = {
  version: 'v1.4.2', commit: 'fixture', db: { path: '/data/reet.db', size: 1024 },
  counts: { all: 0, liked: 0, bookmarked: 0, used: 0 }, stages: { use: 0, try: 0, shelf: 0 },
  environments: [], events: [], skillsSh: true, metaLastOK: '', metaLastError: '',
  topics: { lastSynced: '', lastError: '' },
  settings: { refreshEnabled: true, topicsEnabled: true, linkListsEnabled: false, rollupIndividual: true, pruneServerEnvironmentsDays: 0, instanceName: 'Test' },
}
const makeState = () => {
  let tokens = [
    { id: 1, name: 'nightly copy', createdAt: now - 10 * DAY, lastUsedAt: now - 3_600_000, expiresAt: now + 20 * DAY },
    { id: 2, name: 'leaver script', createdAt: now - 5 * DAY },
    { id: 3, name: 'old audit run by a consultancy that has long since finished its work here', createdAt: now - 400 * DAY, lastUsedAt: now - 100 * DAY, expiresAt: now - 35 * DAY },
  ]
  const made = []
  const revoked = []
  let nextId = 4
  return {
    made, revoked,
    routes: {
      '/api/admin/status': adminStatus,
      '/api/v2/admin/users': { users: [] },
      '/api/v2/admin/sso': { enabled: false },
      '/api/v2/admin/operator-tokens': request => {
        if (request.method() === 'POST') {
          const body = request.postDataJSON()
          made.push(body)
          const token = { id: nextId++, name: body.name, createdAt: now, ...(body.expiresInDays ? { expiresAt: now + body.expiresInDays * DAY } : {}) }
          tokens = [token, ...tokens]
          return { status: 201, json: { ...token, token: 'reet_op_new_secret_value' } }
        }
        if (request.method() === 'DELETE') {
          const id = Number(new URL(request.url()).searchParams.get('id'))
          revoked.push(id)
          tokens = tokens.filter(token => token.id !== id)
          return { status: 204, json: {} }
        }
        return { tokens }
      },
    },
  }
}
const open = (options, state = makeState()) => openWorkspace(browser, { width: 1440, routes: state.routes, ...options }).then(opened => ({ ...opened, state }))
const panel = page => page.getByRole('region', { name: 'Operator tokens' })
const count = page => panel(page).getByRole('status').first()
const row = (page, name) => panel(page).locator('.list > li').filter({ hasText: name })

try {
  if (run('list')) {
    const { context, page, errors } = await open({})
    await page.goto(`${base}/admin/operator`)
    await expect(page.getByRole('heading', { name: 'Make an operator token' })).toBeVisible()
    await expect(count(page)).toHaveText('3 tokens')
    await expect(row(page, 'nightly copy')).toContainText(/last used .*· expires /)
    await expect(row(page, 'leaver script')).toContainText('last used never · does not expire')
    await expect(row(page, 'old audit')).toContainText(/· expired /)
    // It says what the token can and cannot do before anyone makes one.
    await expect(page.getByText(/it cannot make an admin, touch the owner, or make or end tokens/i)).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('make')) {
    const { context, page, errors, state } = await open({})
    await page.goto(`${base}/admin/operator`)
    await expect(page.getByLabel('Expires after')).toHaveValue('90')
    await page.getByLabel('Token name').fill('weekly copy')
    await page.getByRole('button', { name: 'Create token' }).click()
    const secret = page.getByText('reet_op_new_secret_value', { exact: true })
    await expect(secret).toBeVisible()
    expect(state.made).toEqual([{ name: 'weekly copy', expiresInDays: 90 }])
    await expect(count(page)).toHaveText('4 tokens')
    await expect(row(page, 'weekly copy')).toContainText('expires ')
    // The value is in the one-time box and nowhere in the list.
    await expect(panel(page).getByText('reet_op_new_secret_value')).toHaveCount(0)
    await expect(page.getByLabel('Token name')).toHaveValue('')

    await page.getByLabel('Expires after').selectOption('Never')
    await page.getByLabel('Token name').fill('forever copy')
    await page.getByRole('button', { name: 'Create token' }).click()
    await expect(page.getByLabel('Token name')).toHaveValue('')
    expect(state.made[1]).toEqual({ name: 'forever copy', expiresInDays: 0 })

    // Leaving the page loses it: nothing keeps the value.
    await page.reload()
    await expect(page.getByText('reet_op_new_secret_value')).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('revoke')) {
    const { context, page, errors, state } = await open({})
    await page.goto(`${base}/admin/operator`)
    await row(page, 'leaver script').getByRole('button', { name: 'Revoke' }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toContainText('Revoke leaver script?')
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(row(page, 'leaver script')).toBeVisible()
    expect(state.revoked).toEqual([])

    await row(page, 'leaver script').getByRole('button', { name: 'Revoke' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Revoke token' }).click()
    await expect(row(page, 'leaver script')).toHaveCount(0)
    await expect(count(page)).toHaveText('2 tokens')
    expect(state.revoked).toEqual([2])
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('empty and refused')) {
    const empty = makeState()
    empty.routes['/api/v2/admin/operator-tokens'] = request => request.method() === 'GET' ? { tokens: [] } : { status: 400, json: { error: 'name the token' } }
    const { context, page, errors } = await open({}, empty)
    await page.goto(`${base}/admin/operator`)
    await expect(count(page)).toHaveText('No tokens')
    await expect(page.getByRole('heading', { name: 'No operator tokens yet.' })).toBeVisible()
    await page.getByLabel('Token name').fill('x')
    await page.getByRole('button', { name: 'Create token' }).click()
    await expect(page.getByRole('alert')).toContainText('name the token')
    await expect(page.getByText('reet_op_new_secret_value')).toHaveCount(0)
    await context.close()
    expect(errors).toEqual([])
  }

  if (run('only the owner')) {
    const { context, page, errors } = await open({ status: { user: { ...owner, role: 'admin' } } })
    await page.goto(`${base}/admin/operator`)
    // An admin is sent to the overview: the section is not theirs, so there is no way to it.
    await expect(page.getByRole('heading', { name: 'Make an operator token' })).toHaveCount(0)
    await expect(page.getByRole('link', { name: 'Operator tokens' })).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('dark and phone')) {
    const dark = await open({ theme: 'dark' })
    await dark.page.goto(`${base}/admin/operator`)
    await expect(count(dark.page)).toHaveText('3 tokens')
    expect(dark.errors).toEqual([])
    await dark.context.close()
    for (const width of [390, 320]) {
      const { context, page, errors } = await open({ width, height: 812, touch: true })
      await page.goto(`${base}/admin/operator`)
      await expect(count(page)).toHaveText('3 tokens')
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `document width at ${width}px`).toBe(true)
      for (const control of [page.getByLabel('Token name'), page.getByLabel('Expires after'), row(page, 'leaver script').getByRole('button', { name: 'Revoke' })]) {
        expect((await control.boundingBox()).height, `control height at ${width}px`).toBeGreaterThanOrEqual(44)
      }
      await page.getByLabel('Token name').fill('phone copy')
      await page.getByRole('button', { name: 'Create token' }).click()
      await expect(page.getByText('reet_op_new_secret_value', { exact: true })).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `document width with the secret at ${width}px`).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
  }
} finally {
  await browser.close()
}
console.log('Operator tokens: made once, listed with last use and expiry, revoked after a confirmation, owner only, and a phone layout.')

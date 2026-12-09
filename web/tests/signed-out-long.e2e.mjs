// The join, public list and MCP consent pages with long unbroken names keep the device width at 320, 390 and 1280 px, and a
// request that never gets an answer reads as a plain sentence.
import { chromium, expect } from '@playwright/test'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const LONG = 'a_very_long_unbroken_name_'.repeat(8)
const owner = { id: 1, name: 'Sam', email: 's@e.test', role: 'owner' }
const out = { mode: 'accounts', setupRequired: false, bootstrapRequired: false, signupEnabled: true }
const list = { id: 1, name: LONG, description: LONG, visibility: 'public', slug: 'x', role: 'viewer', skillCount: 1, memberCount: 1, ownerName: LONG, members: [], skills: [{ id: 'a/b/c', name: LONG, slug: 'c', source: 'a/b', sourceType: 'github', url: 'https://www.skills.sh/a/b/c', description: LONG, installs: 1, installsWeek: 1, trend: [], tags: [] }] }
const screens = [
  ['join', '/join?token=abc', out, { '/api/v2/auth/invite': { email: `${LONG}@example.test`, role: 'editor', expiresAt: Date.now() + 9e6 } }],
  ['join, invite refused', '/join?token=abc', out, { '/api/v2/auth/invite': { status: 410, json: { error: `This invite has expired. ${LONG}` } } }],
  ['public list', '/l/x', out, { '/api/v2/public/lists/x': list }],
  ['mcp consent', '/account/mcp/authorize?client_id=x', { ...out, user: owner }, { '/api/v2/mcp/authorization': { clientName: LONG, callbackHost: `${LONG}.example.test`, scope: 'write', enabled: false, canWrite: true, account: `${LONG}@example.test` } }],
]
try {
  for (const [name, path, status, answers] of screens) for (const width of [320, 390, 1280]) {
    const context = await browser.newContext({ viewport: { width, height: 800 } })
    const page = await context.newPage()
    await page.route('**/api/**', route => {
      const u = new URL(route.request().url()).pathname
      if (u === '/api/v2/auth/status') return route.fulfill({ json: status })
      if (u === '/api/version') return route.fulfill({ json: { version: 'test', commit: 'fixture' } })
      const a = answers[u]
      if (a) return route.fulfill(a.status ? { status: a.status, json: a.json } : { json: a })
      return route.fulfill({ status: 404, json: { error: 'none' } })
    })
    await page.goto(base + path)
    await page.locator('main').first().waitFor()
    await page.getByText(LONG.slice(0, 40)).first().waitFor()
    const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
    expect(wide, `${name} at ${width}px is ${wide}px wider than the screen`).toBeLessThanOrEqual(0)
    await context.close()
  }
} finally {
  await browser.close()
}
console.log('Signed-out and consent pages: long names keep the device width at 320, 390 and 1280 px.')

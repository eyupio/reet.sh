// The Lists page: one collection surface, honest chip counts, the search and the saved
// layout, on a desktop and on a phone.
import { chromium, expect } from '@playwright/test'
import { openWorkspace, skill } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const now = Date.now()
const list = (id, name, description, visibility, skillCount, ownerName, role, updatedAt, ownerId = 1, over = {}) => ({
  id, ownerId, ownerName, name, description, visibility, skillCount, memberCount: 3, role,
  sharedWithMe: ownerId !== 1, createdAt: now - 8.64e7, updatedAt, ...over,
})
const lists = [
  list(1, 'Team essentials', 'The baseline set every engineer gets on day one.', 'team', 12, 'Sam Taylor', 'owner', now - 3.6e6),
  list(2, 'Writing and research', 'Drafting, editing and source-checking helpers.', 'personal', 6, 'Sam Taylor', 'owner', now - 8.64e7),
  list(3, 'Launch checklist', 'Everything for a release week.', 'public', 9, 'Alex Morgan', 'viewer', now - 1.728e8, 2),
  list(4, 'Design reviews', 'Screenshots, critique and accessibility passes.', 'members', 4, 'Jo Patel', 'editor', now - 2.592e8, 3),
  list(5, 'Unlisted: client kit', 'A link-only collection for the Northwind team.', 'link', 7, 'Sam Taylor', 'owner', now - 4.32e8),
]
const routes = over => ({ '/api/v2/lists': { lists, userId: 1, linkEnabled: true, ...over } })
const open = options => openWorkspace(browser, { routes: routes(), ...options })

const count = page => page.getByRole('region', { name: 'Your lists' }).getByRole('status').first()
const chip = (page, name) => page.getByRole('group', { name: 'Show lists' }).getByRole('button', { name })
const rows = page => page.locator('a.list')

try {
  // The panel holds one count from the API, and each scope chip says how many lists pressing it shows.
  if (run('counts and scopes')) {
    const { context, page, errors } = await open({ width: 1440 })
    await page.goto(`${base}/shared`)
    await expect(count(page)).toHaveText('5 lists')
    await expect(chip(page, /^All/)).toHaveText(/All\s*5/)
    await expect(chip(page, /^Mine/)).toHaveText(/Mine\s*3/)
    await expect(chip(page, /^Shared with me/)).toHaveText(/Shared with me\s*2/)
    await expect(chip(page, /^Teams/)).toHaveText(/Teams\s*1/)
    await expect(chip(page, /^Legacy/)).toHaveText(/Legacy\s*1/)

    await chip(page, /^Mine/).click()
    await expect(count(page)).toHaveText('3 of 5 lists')
    await expect(rows(page)).toHaveCount(3)
    await expect(page.getByRole('link', { name: /Team essentials/ })).toBeVisible()
    await expect(page.getByRole('link', { name: /Writing and research/ })).toBeVisible()
    await expect(page.getByRole('link', { name: /Unlisted: client kit/ })).toBeVisible()

    await chip(page, /^Shared with me/).click()
    await expect(count(page)).toHaveText('2 of 5 lists')
    await expect(page.getByRole('link', { name: /Launch checklist/ })).toBeVisible()
    await expect(page.getByRole('link', { name: /Design reviews/ })).toBeVisible()

    await chip(page, /^Teams/).click()
    await expect(count(page)).toHaveText('1 of 5 lists')
    await expect(page.getByRole('link', { name: /Team essentials/ })).toBeVisible()

    await chip(page, /^Legacy/).click()
    await expect(count(page)).toHaveText('1 of 5 lists')
    await expect(page.getByRole('link', { name: /Design reviews/ })).toBeVisible()

    await chip(page, /^All/).click()
    await expect(count(page)).toHaveText('5 lists')
    await expect(rows(page)).toHaveCount(5)
    expect(errors).toEqual([])
    await context.close()
  }

  // A search narrows both the rows and what each chip promises, and the empty result can be recovered from.
  if (run('search and honest counts')) {
    const { context, page, errors } = await open({ width: 1440 })
    await page.goto(`${base}/shared`)
    await page.getByLabel('Search lists').fill('alex')
    await expect(count(page)).toHaveText('1 of 5 lists')
    await expect(chip(page, /^All/)).toHaveText(/All\s*1/)
    await expect(chip(page, /^Mine/)).toHaveText(/Mine\s*0/)
    await expect(chip(page, /^Shared with me/)).toHaveText(/Shared with me\s*1/)
    await expect(chip(page, /^Teams/)).toHaveText(/Teams\s*0/)
    await expect(chip(page, /^Legacy/)).toHaveCount(0)
    await expect(rows(page)).toHaveCount(1)

    await page.getByLabel('Search lists').fill('zzz')
    await expect(count(page)).toHaveText('0 of 5 lists')
    await expect(page.getByRole('heading', { name: 'Nowt matches just yet.' })).toBeVisible()
    await page.getByRole('button', { name: 'Clear filters' }).click()
    await expect(count(page)).toHaveText('5 lists')
    await expect(rows(page)).toHaveCount(5)
    expect(errors).toEqual([])
    await context.close()
  }

  // The layout choice rides the existing key, survives a reload, and never hides a record.
  if (run('saved layout')) {
    const { context, page, errors } = await open({ width: 1440 })
    await page.goto(`${base}/shared`)
    await page.getByRole('button', { name: 'Cards' }).click()
    await expect(page.getByRole('button', { name: 'Cards' })).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByRole('region', { name: 'Your lists' }).locator('.cards')).toBeVisible()
    expect(await page.evaluate(() => localStorage.getItem('reet-lists-layout'))).toBe('cards')
    await page.reload()
    await expect(count(page)).toHaveText('5 lists')
    await expect(page.getByRole('button', { name: 'Cards' })).toHaveAttribute('aria-pressed', 'true')
    await page.getByRole('button', { name: 'Rows' }).click()
    expect(await page.evaluate(() => localStorage.getItem('reet-lists-layout'))).toBe('rows')
    expect(errors).toEqual([])
    await context.close()
  }

  // A phone keeps every control reachable, every control a finger target, and no sideways scroll.
  if (run('phone')) {
    for (const width of [390, 320]) {
      const { context, page, errors } = await open({ width, height: 812, touch: true })
      await page.goto(`${base}/shared`)
      await expect(count(page)).toHaveText('5 lists')
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `document width at ${width}px`).toBe(true)
      for (const name of [/^All/, /^Mine/, /^Shared with me/, /^Teams/, /^Legacy/]) {
        const box = await chip(page, name).boundingBox()
        expect(box, `chip ${name} at ${width}px`).not.toBeNull()
        expect(box.height, `chip height at ${width}px`).toBeGreaterThanOrEqual(44)
        expect(box.x + box.width, `chip right edge at ${width}px`).toBeLessThanOrEqual(width)
      }
      for (const name of ['Rows', 'Cards']) {
        const box = await page.getByRole('button', { name }).boundingBox()
        expect(box.height, `${name} height at ${width}px`).toBeGreaterThanOrEqual(44)
      }
      const row = await rows(page).last().boundingBox()
      expect(row.height, `last row height at ${width}px`).toBeGreaterThanOrEqual(44)
      expect(row.x + row.width, `last row right edge at ${width}px`).toBeLessThanOrEqual(width)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // The reading state lives in the panel, and the count says it is still reading.
  if (run('loading')) {
    let release
    const gate = new Promise(resolve => { release = resolve })
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: routes(), gates: { '/api/v2/lists': gate } })
    await page.goto(`${base}/shared`)
    await expect(page.getByRole('region', { name: 'Your lists' }).getByRole('status', { name: /Reading your lists/ })).toBeVisible()
    await expect(count(page)).toHaveText('Reading your lists…')
    release()
    await expect(count(page)).toHaveText('5 lists')
    expect(errors).toEqual([])
    await context.close()
  }

  // A scope that is not in the data is not offered.
  if (run('no empty legacy chip')) {
    const two = lists.filter(list => list.visibility !== 'members')
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: { '/api/v2/lists': { lists: two, userId: 1, linkEnabled: true } } })
    await page.goto(`${base}/shared`)
    await expect(count(page)).toHaveText('4 lists')
    await expect(chip(page, /^Legacy/)).toHaveCount(0)
    await context.close()
  }
  // Adding a list to the library makes its skills Active, as preselected, and the page says they go on every machine.
  if (run('add all')) {
    const entries = ['pdf', 'docx'].map(name => ({ ...skill(name), useCount: 0, memberCount: 1, note: '' }))
    const detail = { id: 7, ownerId: 1, ownerName: 'Sam', name: 'Launch checklist', description: 'Everything for a release week.', visibility: 'personal', slug: 'launch-checklist', role: 'owner', skillCount: 2, memberCount: 1, createdAt: now, updatedAt: now, skills: entries, members: [], linkEnabled: false, canEdit: true, canManage: true, canTransfer: true }
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: { '/api/v2/lists/7': detail, '/api/v2/lists/7/add-to-shelf': { added: 2 } } })
    await page.goto(`${base}/lists/7`)
    await page.getByRole('button', { name: 'Add all to my library' }).click()
    await page.getByRole('dialog', { name: 'Add 2 skills to your library?' }).getByRole('button', { name: 'Add all', exact: true }).click()
    await expect(page.getByText('Added 2 skills to your library as Active · going on every machine')).toBeVisible()
    await expect(page.getByText(/To test/)).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }
  // Add all counts what the server adds: a list skill whose name the library already has, from another source, is not
  // counted, just as the server leaves it.
  if (run('add all counts by name')) {
    const entries = ['pdf', 'docx'].map(name => ({ ...skill(name), useCount: 0, memberCount: 1, note: '' }))
    const detail = { id: 7, ownerId: 1, ownerName: 'Sam', name: 'Launch checklist', description: '', visibility: 'personal', slug: 'launch-checklist', role: 'owner', skillCount: 2, memberCount: 1, createdAt: now, updatedAt: now, skills: entries, members: [], linkEnabled: false, canEdit: true, canManage: true, canTransfer: true }
    const mine = { ...skill('pdf'), id: 'other/repo/pdf', source: 'other/repo', status: 'active' }
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: { '/api/v2/lists/7': detail, '/api/skills': { skills: [mine], counts: { all: 1, used: 0, liked: 0, bookmarked: 0 } } } })
    await page.goto(`${base}/lists/7`)
    await page.getByRole('button', { name: 'Add all to my library' }).click()
    await expect(page.getByRole('dialog', { name: 'Add 1 skill to your library?' })).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
  }
  // A list anyone can open shows how to install it from its address: the summary from the server's count, then the
  // plain command and the every-skill command. A list with nothing that installs that way shows neither, and the
  // per-skill commands stay.
  if (run('install from the address')) {
    const hosted = name => ({ ...skill(name), id: `mia/${name}`, source: `hosted/mia/${name}`, sourceType: 'hosted', url: `${base}/mia/${name}`, useCount: 0, memberCount: 1, note: '' })
    const entries = [hosted('ui-polish'), hosted('checkout-flow'), { ...skill('pdf'), useCount: 0, memberCount: 1, note: '' }]
    const publicList = over => ({ id: 7, ownerId: 1, ownerName: 'Sam', name: 'Design UI picks', description: 'Three to start with.', visibility: 'public', slug: 'design-ui-picks', role: 'viewer', skillCount: 3, memberCount: 1, createdAt: now, updatedAt: now, skills: entries, linkEnabled: true, canEdit: false, canManage: false, canTransfer: false, installable: 2, ...over })
    const address = `${base}/l/design-ui-picks`
    const pick = `npx skills@1.7.4 add ${address}`
    const every = `${pick} --skill '*'`
    const install = page => page.getByRole('region', { name: 'Install this list' })
    const code = (page, text) => install(page).locator('code', { hasText: text })

    // The signed-out page, on a desktop and on a phone that has finger-sized copy buttons and no sideways scroll.
    for (const width of [1440, 390]) {
      const { context, page, errors } = await openWorkspace(browser, { width, touch: width < 500, routes: { '/api/v2/public/lists/design-ui-picks': publicList() } })
      await context.grantPermissions(['clipboard-read', 'clipboard-write'])
      await page.goto(`${base}/l/design-ui-picks`)
      await expect(install(page).getByText('2 of 3 install with one command')).toBeVisible()
      await expect(install(page).locator('code')).toHaveText([pick, every])
      await expect(install(page).locator('code').first()).not.toContainText('--all')
      // Above the per-skill commands, which stay.
      expect(await page.evaluate(() => document.querySelector('[aria-label="Install this list"]').compareDocumentPosition(document.querySelector('.entries')) & Node.DOCUMENT_POSITION_FOLLOWING)).toBeTruthy()
      await expect(page.locator('.entries .command code')).toHaveCount(3)
      await install(page).getByRole('button', { name: 'Copy the command for every skill' }).click()
      expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(every)
      await install(page).getByRole('button', { name: 'Copy the command for choosing skills' }).click()
      expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(pick)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `document width at ${width}px`).toBe(true)
      if (width < 500) {
        for (const name of ['Copy the command for choosing skills', 'Copy the command for every skill']) {
          const box = await install(page).getByRole('button', { name: new RegExp(name) }).boundingBox()
          expect(box.height, `${name} height`).toBeGreaterThanOrEqual(44)
          expect(box.x + box.width, `${name} right edge`).toBeLessThanOrEqual(width)
        }
      }
      expect(errors).toEqual([])
      await context.close()
    }

    // All of a list installing says so.
    {
      const { context, page } = await openWorkspace(browser, { width: 1440, routes: { '/api/v2/public/lists/design-ui-picks': publicList({ skillCount: 2, installable: 2, skills: entries.slice(0, 2) }) } })
      await page.goto(`${base}/l/design-ui-picks`)
      await expect(install(page).getByText('All 2 install with one command')).toBeVisible()
      await context.close()
    }

    // Nothing installs from the address: neither the summary nor the commands, but the per-skill command stays.
    {
      const { context, page } = await openWorkspace(browser, { width: 1440, routes: { '/api/v2/public/lists/design-ui-picks': publicList({ installable: 0, skills: entries.slice(2), skillCount: 1 }) } })
      await page.goto(`${base}/l/design-ui-picks`)
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toBeVisible()
      await expect(install(page)).toHaveCount(0)
      await expect(page.getByText(/install with one command/)).toHaveCount(0)
      await expect(page.locator('.entries .command code')).toHaveCount(1)
      await context.close()
    }

    // The signed-in page: for a public list, and for a link list only while link sharing is on.
    const ownerList = over => publicList({ role: 'owner', canEdit: true, canManage: true, canTransfer: true, members: [], ...over })
    for (const [over, shown, why] of [
      [{ visibility: 'public', linkEnabled: false }, true, 'a public list with link lists off'],
      [{ visibility: 'link', linkEnabled: true }, true, 'a link list with link sharing on'],
      [{ visibility: 'link', linkEnabled: false, installable: 0 }, false, 'a link list with link sharing off'],
      [{ visibility: 'personal', linkEnabled: true, installable: 0 }, false, 'a personal list'],
      [{ visibility: 'public', linkEnabled: true, installable: 0 }, false, 'a public list with nothing to install'],
    ]) {
      const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: { '/api/v2/lists/7': ownerList(over) } })
      await page.goto(`${base}/lists/7`)
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toBeVisible()
      if (shown) {
        await expect(install(page).getByText('2 of 3 install with one command'), why).toBeVisible()
        await expect(install(page).locator('code')).toHaveText([pick, every])
        await expect(page.locator('.entries .command code'), why).toHaveCount(3)
      } else {
        await expect(install(page), why).toHaveCount(0)
      }
      expect(errors).toEqual([])
      await context.close()
    }

    // Link sharing off hides the commands even when the server still reports a count.
    {
      const { context, page } = await openWorkspace(browser, { width: 1440, routes: { '/api/v2/lists/7': ownerList({ visibility: 'link', linkEnabled: false, installable: 2 }) } })
      await page.goto(`${base}/lists/7`)
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toBeVisible()
      await expect(install(page)).toHaveCount(0)
      await context.close()
    }
  }
} finally {
  await browser.close()
}
console.log('Lists: one surface, honest chip counts, a recoverable empty search, a saved layout and a phone toolbar.')

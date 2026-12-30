// The public Community page: one collection surface, honest tab counts, a recoverable
// empty search and a phone layout that keeps every control reachable.
import { chromium, expect } from '@playwright/test'
import { openWorkspace, skill, skillRow, skillsPageOf } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const now = Date.now()
const list = (id, name, description, slug, skillCount, updatedAt) => ({ id, ownerId: 1, ownerName: 'Sam Taylor', name, description, visibility: 'public', slug, skillCount, memberCount: 2, createdAt: now - 8.64e7, updatedAt })
const community = {
  lists: [
    list(1, 'Launch checklist', 'Everything for a release week.', 'launch-checklist', 9, now - 3.6e6),
    list(2, 'Data wrangling', 'CSV, SQL and charts without the fuss.', 'data-wrangling', 14, now - 8.64e7),
    list(3, 'Docs that ship', 'Release notes, READMEs and changelogs.', 'docs-that-ship', 8, now - 1.728e8),
  ],
  skills: [
    { ...skill('pdf'), useCount: 7, memberCount: 4, note: '' },
    { ...skill('frontend-design'), useCount: 3, memberCount: 2, note: '' },
    { ...skill('code-review'), useCount: 9, memberCount: 5, note: '' },
  ],
}
const open = options => openWorkspace(browser, { width: 1440, routes: { '/api/community': community }, ...options })
const count = page => page.getByRole('region', { name: 'Community' }).getByRole('status').first()
const tab = (page, name) => page.getByRole('group', { name: 'Show community' }).getByRole('button', { name })

try {
  if (run('discover built-ins')) {
    const name = 'reet-web-ui-audit'
    const source = new URL(base).host + '/eyupio'
    const builtin = { ...skill(name), builtin: true, source, sourceType: 'hosted', id: `hosted/${source}/${name}`, url: `${base}/eyupio/${name}` }
    for (const [width, theme] of [[1440, 'light'], [768, 'dark'], [390, 'light'], [390, 'dark']]) {
      const rows = []
      const posts = []
      const { context, page, errors } = await open({ width, theme, touch: width < 1000, routes: {
        '/api/community': { lists: community.lists, skills: [builtin] },
        '/api/v2/skills': req => {
          const params = new URL(req.url()).searchParams
          return { ...skillsPageOf(rows, params.get('status')), builtins: params.has('builtins') ? [builtin] : undefined }
        },
        '/api/skills': req => {
          if (req.method() === 'GET') return { skills: [] }
          const body = req.postDataJSON()
          posts.push(body)
          rows.push(skillRow(name, { shelfId: builtin.id, origin: builtin.url }))
          return { json: { ...builtin, created: true, status: body.status || 'active' } }
        },
      } })
      const fits = async () => expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
      await page.goto(`${base}/community`)
      await expect(page.getByRole('link', { name: /reet-web-ui-audit, number 1, in 0 public lists/ })).toHaveAttribute('href', builtin.url)
      await page.getByLabel('Search community').fill(name)
      await page.getByRole('button', { name: 'Show 1 matching skill' }).click()
      await expect(page.locator('.skill-record')).toContainText('Built-in')
      await fits()
      await page.getByRole('button', { name: 'Save to your library' }).click()
      const dialog = page.getByRole('dialog', { name: `Save ${name} to your library` })
      await dialog.getByRole('button', { name: 'Save', exact: true }).click()
      await expect(page.locator('.skill-record')).toContainText('In your library · Active')
      expect(posts).toEqual([{ input: builtin.url, status: 'active' }])

      // Start with an empty library again. A suggestion is never counted or synced until Add.
      rows.length = posts.length = 0
      await page.goto(`${base}/skills?q=${name}`)
      const suggestions = page.getByRole('region', { name: 'Built-in skills' })
      await expect(suggestions.getByRole('link', { name })).toHaveAttribute('href', builtin.url)
      await expect(page.getByRole('tab', { name: /Active 0/ })).toBeVisible()
      await expect(page.getByText(/Nowt matches/)).toHaveCount(0)
      await fits()
      await suggestions.getByRole('button', { name: /Add to library/ }).click()
      await expect(page.getByRole('tab', { name: /Active 1/ })).toBeVisible()
      await expect(page.getByRole('list', { name: 'Active skills' })).toContainText(name)
      await expect(suggestions).toHaveCount(0)
      expect(posts).toEqual([{ input: builtin.url }])
      rows[0].status = 'archived'
      await page.reload()
      await expect(page.getByRole('tab', { name: /Archived 1/ })).toBeVisible()
      await page.getByRole('button', { name: 'Show matches in Archived' }).click()
      await expect(page.getByRole('list', { name: 'Archived skills' })).toContainText(name)
      await page.getByRole('tab', { name: /Active 0/ }).click()
      await expect(suggestions).toHaveCount(0)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  if (run('browse beyond the rack')) {
    const skills = Array.from({ length: 16 }, (_, i) => ({ ...skill(`skill-${i}`), builtin: true }))
    const { context, page, errors } = await open({ routes: { '/api/community': { skills, lists: [] } } })
    await page.goto(`${base}/community`)
    await expect(count(page)).toHaveText('16 skills')
    await tab(page, /^Lists/).click()
    await page.getByRole('button', { name: 'Browse all 16 skills' }).click()
    await expect(page.getByLabel('Search community')).toBeFocused()
    await page.getByLabel('Search community').fill('skill-15')
    await expect(page.locator('.skill-record')).toContainText('skill-15')
    expect(errors).toEqual([])
    await context.close()
  }

  // The panel says how many records the active tab holds; each tab carries its own honest figure.
  if (run('counts and tabs')) {
    const { context, page, errors } = await open({})
    await page.goto(`${base}/community`)
    await expect(count(page)).toHaveText('3 lists')
    await expect(tab(page, /^Lists/)).toHaveText(/Lists\s*3/)
    await expect(tab(page, /^Skills/)).toHaveText(/Skills\s*3/)
    await expect(page.getByRole('link', { name: /Launch checklist/ })).toHaveAttribute('href', '/l/launch-checklist')
    await expect(page.getByRole('link', { name: /Data wrangling/ })).toHaveAttribute('href', '/l/data-wrangling')

    await tab(page, /^Skills/).click()
    await expect(count(page)).toHaveText('3 skills')
    await expect(page.getByRole('button', { name: 'Save to your library' })).toHaveCount(3)
    await expect(page.getByRole('button', { name: 'Copy install command' })).toHaveCount(3)
    expect(errors).toEqual([])
    await context.close()
  }

  // Save asks Active or Archived, with Active preselected, and sends the one chosen.
  if (run('save as active or archived')) {
    const posts = []
    const library = (request) => {
      if (request.method() === 'POST') { const body = request.postDataJSON(); posts.push(body); return { json: { ...skill(body.input.split('/').pop()), id: body.input, status: body.status, created: true } } }
      return { skills: [], counts: { all: 0, liked: 0, active: 0, archived: 0 } }
    }
    for (const [choice, notice] of [['Active', 'Saved pdf to your library as Active · going on machines that follow your library'], ['Archived', 'Saved pdf to your library as Archived · kept off your machines']]) {
      posts.length = 0
      const { context, page, errors } = await open({ routes: { '/api/community': community, '/api/skills': library } })
      await page.goto(`${base}/community`)
      await tab(page, /^Skills/).click()
      await page.getByRole('button', { name: 'Save to your library' }).first().click()
      const dialog = page.getByRole('dialog', { name: 'Save pdf to your library' })
      await expect(dialog).toBeVisible()
      await expect(dialog.getByRole('radio', { name: /^Active/ })).toBeChecked()
      await expect(dialog.getByRole('radio', { name: /^Archived/ })).not.toBeChecked()
      expect(posts).toEqual([])
      await dialog.getByRole('radio', { name: new RegExp(`^${choice}`) }).check()
      await dialog.getByRole('button', { name: 'Save', exact: true }).click()
      await expect(page.getByRole('status').filter({ hasText: notice })).toBeVisible()
      expect(posts).toEqual([{ input: 'demo/toolkit/pdf', status: choice.toLowerCase() }])
      await expect(page.locator('.skill-record').first()).toContainText(`In your library · ${choice}`)
      // reet's copy is the one to use now: Copy prompt, not the original's install command.
      await expect(page.getByRole('button', { name: 'Copy prompt for pdf' })).toBeVisible()
      await expect(page.getByRole('button', { name: 'Copy install command' })).toHaveCount(2)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // A skill already in the library says where it stands there instead of offering Save, and a Save's notice says the
  // status the server answered, never only the one asked for.
  if (run('already in the library')) {
    const posts = []
    const library = (request) => {
      if (request.method() === 'POST') { const body = request.postDataJSON(); posts.push(body); return { json: { ...skill('frontend-design'), status: 'archived', created: false } } }
      return { skills: [{ ...skill('pdf'), status: 'archived' }, { ...skill('code-review'), status: 'active' }], counts: { all: 2, liked: 0, active: 0, archived: 0 } }
    }
    const { context, page, errors } = await open({ routes: { '/api/community': community, '/api/skills': library } })
    await page.goto(`${base}/community`)
    await tab(page, /^Skills/).click()
    const row = name => page.locator('.skill-record').filter({ has: page.getByRole('heading', { name, exact: true }) })
    await expect(row('pdf')).toContainText('In your library · Archived')
    await expect(row('code-review')).toContainText('In your library · Active')
    await expect(row('pdf').getByRole('button', { name: /Save/ })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Save to your library' })).toHaveCount(1)
    await page.getByRole('button', { name: 'Save to your library' }).click()
    await page.getByRole('dialog', { name: 'Save frontend-design to your library' }).getByRole('button', { name: 'Save', exact: true }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Saved frontend-design to your library as Archived · kept off your machines' })).toBeVisible()
    expect(posts).toEqual([{ input: 'demo/toolkit/frontend-design', status: 'active' }])
    await expect(row('frontend-design')).toContainText('In your library · Archived')
    expect(errors).toEqual([])
    await context.close()
  }

  // A list's Add all says how many skills go on how many machines before it sends anything.
  if (run('add all asks first')) {
    const names = ['pdf', 'docx', 'xlsx', 'pptx', 'csv', 'sql', 'charts', 'notes', 'review', 'release', 'changelog', 'readme']
    const detail = { id: 7, ownerId: 1, ownerName: 'Sam', name: 'Launch checklist', description: 'Everything for a release week.', visibility: 'public', slug: 'launch-checklist', role: 'reader', skillCount: 12, memberCount: 2, createdAt: now, updatedAt: now, skills: names.map(name => ({ ...skill(name), useCount: 0, memberCount: 2, note: '' })), members: [], linkEnabled: true, canEdit: false, canManage: false, canTransfer: false }
    const posts = []
    const { context, page, errors } = await open({ routes: {
      '/api/v2/lists/7': detail,
      '/api/v2/skills': skillsPageOf([], 'active', { machines: 3 }),
      '/api/v2/lists/7/add-to-shelf': request => { posts.push(request.postDataJSON()); return { added: 12 } },
    } })
    await page.goto(`${base}/lists/7`)
    await page.getByRole('button', { name: 'Add all to my library' }).click()
    const dialog = page.getByRole('dialog', { name: 'Put 12 skills on the 3 machines that follow your library?' })
    await expect(dialog).toBeVisible()
    await expect(dialog.getByRole('radio', { name: /^Active/ })).toBeChecked()
    expect(posts).toEqual([])
    await dialog.getByRole('radio', { name: /^Archived/ }).check()
    await expect(page.getByRole('dialog', { name: 'Add 12 skills to your library as Archived?' })).toBeVisible()
    await page.getByRole('dialog').getByRole('radio', { name: /^Active/ }).check()
    await page.getByRole('dialog', { name: 'Put 12 skills on the 3 machines that follow your library?' }).getByRole('button', { name: 'Add all', exact: true }).click()
    await expect(page.getByText('Added 12 skills to your library as Active · going on machines that follow your library')).toBeVisible()
    expect(posts).toEqual([{ status: 'active' }])
    // Cancel sends nothing.
    await page.getByRole('button', { name: 'Add all to my library' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    expect(posts).toHaveLength(1)
    expect(errors).toEqual([])
    await context.close()
  }

  // A search narrows the active count, the tab counts and the empty state, and clearing it brings them back.
  if (run('search and honest counts')) {
    const { context, page, errors } = await open({})
    await page.goto(`${base}/community`)
    await page.getByLabel('Search community').fill('data')
    await expect(count(page)).toHaveText('1 of 3 lists')
    await expect(tab(page, /^Lists/)).toHaveText(/Lists\s*1/)
    await expect(tab(page, /^Skills/)).toHaveText(/Skills\s*0/)

    await tab(page, /^Skills/).click()
    await expect(count(page)).toHaveText('0 of 3 skills')
    await expect(page.getByRole('heading', { name: 'Nowt matches just yet.' })).toBeVisible()
    await page.getByRole('button', { name: 'Clear search' }).click()
    await expect(count(page)).toHaveText('3 skills')

    await tab(page, /^Lists/).click()
    await page.getByLabel('Search community').fill('pdf')
    await expect(count(page)).toHaveText('0 of 3 lists')
    await tab(page, /^Skills/).click()
    await expect(count(page)).toHaveText('1 of 3 skills')
    await expect(page.getByRole('button', { name: 'Save to your library' })).toHaveCount(1)
    expect(errors).toEqual([])
    await context.close()
  }

  // The empty and error states are blocks: their message stacks above their action, at the panel's full width.
  if (run('empty and error layout')) {
    const below = async (upper, lower) => {
      const a = await upper.boundingBox(), b = await lower.boundingBox()
      expect(b.y, 'the action sits below the message').toBeGreaterThanOrEqual(a.y + a.height - 1)
    }
    const { context, page, errors } = await open({})
    await page.goto(`${base}/community`)
    await tab(page, /^Skills/).click()
    await page.getByLabel('Search community').fill('zzz')
    const heading = page.getByRole('heading', { name: 'Nowt matches just yet.' })
    await below(heading, page.getByRole('button', { name: 'Clear search' }))
    expect(await heading.evaluate(el => getComputedStyle(el.parentElement).display)).toBe('block')
    expect(errors).toEqual([])
    await context.close()
    const failed = await open({ routes: { '/api/community': { status: 500, json: { error: 'The community could not be read.' } } } })
    await failed.page.goto(`${base}/community`)
    const message = failed.page.getByRole('alert').getByText('The community could not be read.')
    await below(message, failed.page.getByRole('button', { name: 'Try again' }))
    expect(await message.evaluate(el => getComputedStyle(el.parentElement).display)).toBe('block')
    await failed.context.close()
  }

  // A phone keeps the search, both tabs and every row reachable without sideways scroll.
  if (run('phone')) {
    for (const width of [390, 320]) {
      const { context, page, errors } = await open({ width, height: 812, touch: true })
      await page.goto(`${base}/community`)
      await expect(count(page)).toHaveText('3 lists')
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `document width at ${width}px`).toBe(true)
      for (const name of [/^Lists/, /^Skills/]) {
        const box = await tab(page, name).boundingBox()
        expect(box.height, `tab ${name} at ${width}px`).toBeGreaterThanOrEqual(44)
        expect(box.x + box.width, `tab right edge at ${width}px`).toBeLessThanOrEqual(width)
      }
      const row = await page.getByRole('link', { name: /Launch checklist/ }).boundingBox()
      expect(row.x + row.width, `row right edge at ${width}px`).toBeLessThanOrEqual(width)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // The reading state lives in the panel, not in a bare sentence above the page.
  if (run('loading')) {
    let release
    const gate = new Promise(resolve => { release = resolve })
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: { '/api/community': community }, gates: { '/api/community': gate } })
    await page.goto(`${base}/community`)
    await expect(page.getByRole('region', { name: 'Community' }).getByRole('status', { name: /Reading the community/ })).toBeVisible()
    await expect(count(page)).toHaveText('Reading the community…')
    release()
    await expect(count(page)).toHaveText('3 lists')
    expect(errors).toEqual([])
    await context.close()
  }
} finally {
  await browser.close()
}
console.log('Community: one surface, honest tab counts, a recoverable empty search and a phone layout.')

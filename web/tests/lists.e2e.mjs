// The Lists page: the person's own lists first, honest filter counts, the search, the remembered choices, each list's ⋯
// menu and adding a list from an address, on a desktop and on a phone. Then the page of one list.
import { chromium, expect } from '@playwright/test'
import { openWorkspace, owner, skill, skillsPageOf } from './helpers/workspace.mjs'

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
const names = page => rows(page).locator('h2').allTextContents()
// A list's ⋯ menu, opened, and the text of each thing in it.
const openMenu = async (page, name) => {
  await page.getByRole('button', { name: `More for ${name}`, exact: true }).click()
  return page.getByRole('menu', { name: `More for ${name}`, exact: true })
}
const inMenu = async (page, name) => {
  const items = await (await openMenu(page, name)).getByRole('menuitem').allTextContents()
  await page.keyboard.press('Escape')
  return items
}
const viewer = { user: { ...owner, id: 9, role: 'viewer' } }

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

  // The page leads with the lists: at 1440 px the first one starts near the top, the header holds the two ways to add with
  // the main one last, and the community is a quiet link under the lists.
  if (run('leads with the lists')) {
    const { context, page, errors } = await open({ width: 1440, height: 900 })
    await page.goto(`${base}/shared`)
    await expect(rows(page)).toHaveCount(5)
    expect((await rows(page).first().boundingBox()).y, 'top of the first list').toBeLessThanOrEqual(280)
    await expect(page.locator('.page-heading').getByRole('button')).toHaveText(['Add from an address', 'Create a list'])
    const [last, community] = [await rows(page).last().boundingBox(), page.getByRole('main').getByRole('link', { name: 'Explore community' })]
    await expect(community).toHaveAttribute('href', '/community')
    expect((await community.boundingBox()).y).toBeGreaterThan(last.y + last.height)
    // The toolbar is one row.
    const middles = []
    for (const control of [page.getByLabel('Search lists'), chip(page, /^All/), chip(page, /^Legacy/), page.getByLabel('Sort by'), page.getByRole('button', { name: 'Rows' })]) {
      const box = await control.boundingBox()
      middles.push(box.y + box.height / 2)
    }
    expect(Math.max(...middles) - Math.min(...middles), 'the toolbar controls share one row').toBeLessThanOrEqual(2)
    await expect(rows(page).nth(2)).toContainText('Alex Morgan, can view')
    expect(errors).toEqual([])
    await context.close()
  }

  // A search narrows both the rows and what each chip promises, and a search or a filter that leaves nothing has one way
  // back that clears both.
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
    await expect(page.getByText('No lists match.')).toBeVisible()
    await page.getByLabel('Search lists').fill('launch')
    await chip(page, /^Mine/).click()
    await expect(page.getByText('No lists match.')).toBeVisible()
    await page.getByRole('button', { name: 'Show all lists' }).click()
    await expect(page.getByLabel('Search lists')).toHaveValue('')
    await expect(chip(page, /^All/)).toHaveAttribute('aria-pressed', 'true')
    await expect(count(page)).toHaveText('5 lists')
    await expect(rows(page)).toHaveCount(5)
    expect(errors).toEqual([])
    await context.close()
  }

  // The filter, the order and the layout are kept for the account; the search is not.
  if (run('remembered choices')) {
    const { context, page, errors } = await open({ width: 1440 })
    await page.goto(`${base}/shared`)
    await expect(rows(page)).toHaveCount(5)
    expect(await names(page)).toEqual(['Team essentials', 'Writing and research', 'Launch checklist', 'Design reviews', 'Unlisted: client kit'])
    await page.getByLabel('Sort by').selectOption({ label: 'Name' })
    expect(await names(page)).toEqual(['Design reviews', 'Launch checklist', 'Team essentials', 'Unlisted: client kit', 'Writing and research'])
    await page.getByLabel('Sort by').selectOption({ label: 'Most skills' })
    await chip(page, /^Mine/).click()
    await page.getByRole('button', { name: 'Cards' }).click()
    await expect(page.locator('.lists.cards')).toBeVisible()
    await page.getByLabel('Search lists').fill('kit')
    await expect(rows(page)).toHaveCount(1)
    await page.reload()
    await expect(count(page)).toHaveText('3 of 5 lists')
    await expect(page.getByLabel('Search lists')).toHaveValue('')
    await expect(chip(page, /^Mine/)).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByLabel('Sort by')).toHaveValue('skills')
    await expect(page.getByRole('button', { name: 'Cards' })).toHaveAttribute('aria-pressed', 'true')
    expect(await names(page)).toEqual(['Team essentials', 'Unlisted: client kit', 'Writing and research'])
    expect(errors).toEqual([])
    await context.close()
  }

  // The layout this browser kept before choices were kept for each account still opens the page, and is left as it was.
  if (run('the layout kept before')) {
    const { context, page } = await open({ width: 1440 })
    await context.addInitScript(() => { if (!localStorage.getItem('reet-lists-layout')) localStorage.setItem('reet-lists-layout', 'cards') })
    await page.goto(`${base}/shared`)
    await expect(page.getByRole('button', { name: 'Cards' })).toHaveAttribute('aria-pressed', 'true')
    await page.getByRole('button', { name: 'Rows' }).click()
    await page.reload()
    await expect(page.getByRole('button', { name: 'Rows' })).toHaveAttribute('aria-pressed', 'true')
    expect(await page.evaluate(() => localStorage.getItem('reet-lists-layout'))).toBe('cards')
    await context.close()
  }

  // A kept filter for lists that are no longer there opens the page on all of them.
  if (run('a kept filter with no lists left')) {
    const { context, page } = await open({ width: 1440, routes: routes({ lists: lists.filter(l => l.visibility !== 'members') }) })
    await context.addInitScript(() => localStorage.setItem('reet.lists.1', '{"scope":"legacy","sort":"name","layout":"rows"}'))
    await page.goto(`${base}/shared`)
    await expect(count(page)).toHaveText('4 lists')
    await expect(chip(page, /^Legacy/)).toHaveCount(0)
    await expect(chip(page, /^All/)).toHaveAttribute('aria-pressed', 'true')
    await context.close()
  }

  // ⋯ on a list offers what the person may do with it, and nothing else.
  if (run('row menu')) {
    const slugged = lists.map(l => ({ ...l, slug: `list-${l.id}` }))
    const all = ['Open', 'Copy link', 'Add all to my library', 'Settings', 'People']
    const without = (...gone) => all.filter(item => !gone.includes(item))
    {
      const { context, page, errors } = await open({ width: 1440, routes: routes({ lists: [...slugged, { ...slugged[2], id: 6, name: 'No address', slug: '' }, { ...slugged[2], id: 7, name: 'Run by an admin', role: 'admin' }] }) })
      await context.grantPermissions(['clipboard-read', 'clipboard-write'])
      await page.goto(`${base}/shared`)
      expect(await inMenu(page, 'Team essentials'), 'a team list has no address').toEqual(without('Copy link'))
      expect(await inMenu(page, 'Writing and research'), 'a personal list has no people').toEqual(without('Copy link', 'People'))
      expect(await inMenu(page, 'Launch checklist'), "someone else's public list").toEqual(without('Settings', 'People'))
      expect(await inMenu(page, 'Design reviews'), 'an editor does not manage the list').toEqual(without('Copy link', 'Settings', 'People'))
      expect(await inMenu(page, 'Unlisted: client kit')).toEqual(all)
      expect(await inMenu(page, 'No address')).toEqual(without('Copy link', 'Settings', 'People'))
      expect(await inMenu(page, 'Run by an admin')).toEqual(all)

      const menu = await openMenu(page, 'Unlisted: client kit')
      for (const [name, href] of [['Open', '/lists/5'], ['Settings', '/lists/5?open=settings'], ['People', '/lists/5?open=people']]) {
        await expect(menu.getByRole('menuitem', { name, exact: true })).toHaveAttribute('href', href)
      }
      await menu.getByRole('menuitem', { name: 'Copy link' }).click()
      await expect(page.getByText('Copied the link to Unlisted: client kit.')).toBeVisible()
      expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(`${base}/l/list-5`)
      expect(errors).toEqual([])
      await context.close()
    }
    // With link sharing off, an unlisted list's address opens nothing, so it is not offered; a public list's still works.
    {
      const { context, page } = await open({ width: 1440, routes: routes({ lists: slugged, linkEnabled: false }) })
      await page.goto(`${base}/shared`)
      expect(await inMenu(page, 'Unlisted: client kit')).toEqual(without('Copy link'))
      expect(await inMenu(page, 'Launch checklist')).toContain('Copy link')
      await context.close()
    }
    // A viewer reads: nothing to add, create or manage, even on a list of their own.
    {
      const { context, page } = await open({ width: 1440, status: viewer, routes: routes({ userId: 9, lists: [...slugged, { ...slugged[0], id: 6, ownerId: 9, name: 'Mine to read' }] }) })
      await page.goto(`${base}/shared`)
      expect(await inMenu(page, 'Launch checklist')).toEqual(['Open', 'Copy link'])
      expect(await inMenu(page, 'Mine to read')).toEqual(['Open'])
      await expect(page.locator('.page-heading').getByRole('button')).toHaveCount(0)
      await context.close()
    }
    // A browser that refuses the clipboard: the address is shown to copy by hand, and closing it goes back to the button.
    {
      const { context, page } = await open({ width: 1440, routes: routes({ lists: slugged }) })
      await context.addInitScript(() => {
        Object.defineProperty(navigator, 'clipboard', { value: { writeText: () => Promise.reject(new Error('refused')) } })
        document.execCommand = () => false
      })
      await page.goto(`${base}/shared`)
      await (await openMenu(page, 'Launch checklist')).getByRole('menuitem', { name: 'Copy link' }).click()
      const byHand = page.getByRole('dialog', { name: 'Link to Launch checklist' })
      await expect(byHand.getByRole('textbox')).toHaveValue(`${base}/l/list-3`)
      await expect(page.getByText(/^Copied/)).toHaveCount(0)
      await byHand.getByRole('button', { name: 'Close', exact: true }).click()
      await expect(page.getByRole('button', { name: 'More for Launch checklist' })).toBeFocused()
      await context.close()
    }
  }

  // Add all to my library from a list's menu asks the same question as the list's own page, counts the same skills and
  // says the same thing after. A list that can't be read says so and offers Try again.
  if (run('add all from a row')) {
    const entries = ['pdf', 'docx', 'xlsx'].map(name => ({ ...skill(name), useCount: 0, memberCount: 1, note: '' }))
    const detail = { ...lists[0], skills: entries, members: [], linkEnabled: true, canEdit: true, canManage: true, canTransfer: true }
    const scene = async over => {
      const sent = []
      const answers = { ...routes({ lists: [...lists, { ...lists[0], id: 6, name: 'Nothing in it', skillCount: 0 }] }), '/api/v2/lists/1': detail, '/api/v2/skills': skillsPageOf([], 'active', { machines: 3 }),
        '/api/v2/lists/1/add-to-shelf': request => { sent.push(request.postDataJSON()); return { added: 2 } }, ...over }
      return { ...(await openWorkspace(browser, { width: 1440, routes: answers })), sent }
    }
    const addAll = async page => (await openMenu(page, 'Team essentials')).getByRole('menuitem', { name: 'Add all to my library' }).click()
    {
      const mine = { ...skill('pdf'), id: 'other/repo/pdf', source: 'other/repo', status: 'active' }
      const { context, page, errors, sent } = await scene({ '/api/skills': { skills: [mine], counts: { all: 1, liked: 0, active: 1, archived: 0 } } })
      await page.goto(`${base}/shared`)
      await addAll(page)
      const ask = page.getByRole('dialog', { name: 'Put 2 skills on all 3 machines?' })
      await expect(ask).toBeVisible()
      await ask.getByRole('button', { name: 'Cancel' }).click()
      await expect(page.getByRole('button', { name: 'More for Team essentials' })).toBeFocused()
      expect(sent).toEqual([])
      await addAll(page)
      await ask.getByRole('radio', { name: /^Archived/ }).check()
      await page.getByRole('dialog', { name: 'Add 2 skills to your library as Archived?' }).getByRole('button', { name: 'Add all', exact: true }).click()
      await expect(page.getByText('Added 2 skills to your library as Archived · kept off your machines')).toBeVisible()
      expect(sent).toEqual([{ status: 'archived' }])
      await expect((await openMenu(page, 'Nothing in it')).getByRole('menuitem', { name: 'Add all to my library' })).toBeDisabled()
      expect(errors).toEqual([])
      await context.close()
    }
    // Everything is in the library already: it says so and asks nothing.
    {
      const { context, page, sent } = await scene({ '/api/skills': { skills: entries, counts: { all: 3, liked: 0, active: 3, archived: 0 } } })
      await page.goto(`${base}/shared`)
      await addAll(page)
      await expect(page.getByText('Every skill was already in your library. Nothing changed.')).toBeVisible()
      await expect(page.getByRole('dialog')).toHaveCount(0)
      expect(sent).toEqual([])
      await context.close()
    }
    {
      let fail = true
      const { context, page, sent } = await scene({ '/api/v2/lists/1': () => (fail ? { status: 500, json: { error: 'could not read that list' } } : detail) })
      await page.goto(`${base}/shared`)
      await addAll(page)
      const alert = page.getByRole('alert')
      await expect(alert).toContainText('Could not add Team essentials to your library: could not read that list')
      await expect(rows(page), 'the lists stay').toHaveCount(6)
      // A second failure is said again, not lost with the first.
      await alert.getByRole('button', { name: 'Try again' }).click()
      await page.waitForTimeout(400)
      await expect(alert).toContainText('could not read that list')
      fail = false
      await alert.getByRole('button', { name: 'Try again' }).click()
      await expect(page.getByRole('dialog', { name: 'Put 3 skills on all 3 machines?' })).toBeVisible()
      await expect(alert).toHaveCount(0)
      expect(sent).toEqual([])
      await context.close()
    }
  }

  // One message at a time: a success never covers a failure's Try again, whichever of the two comes last. While one Add all
  // runs, no other list offers it.
  for (const name of ['one message at a time', 'one add all at a time']) if (run(name)) {
    let release
    const gate = new Promise(resolve => { release = resolve })
    const { context, page } = await openWorkspace(browser, { width: 1440, gates: { '/api/v2/lists/1': gate },
      routes: { ...routes({ lists: lists.map(l => ({ ...l, slug: `list-${l.id}` })) }), '/api/v2/lists/1': () => ({ status: 500, json: { error: 'could not read that list' } }) } })
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    await page.goto(`${base}/shared`)
    const item = async (list, label) => (await openMenu(page, list)).getByRole('menuitem', { name: label })
    await (await item('Team essentials', 'Add all to my library')).click()
    if (name === 'one add all at a time') {
      await expect(await item('Launch checklist', 'Add all to my library')).toBeDisabled()
      release()
      await expect(page.getByRole('alert')).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(await item('Launch checklist', 'Add all to my library')).toBeEnabled()
    } else {
      const copied = page.getByText('Copied the link to Launch checklist.')
      await (await item('Launch checklist', 'Copy link')).click()
      await expect(copied).toBeVisible()
      release()
      await expect(page.getByRole('alert')).toBeVisible()
      await expect(copied, 'a later failure takes the success away').toHaveCount(0, { timeout: 1000 })
      await (await item('Launch checklist', 'Copy link')).click()
      await expect(copied).toBeVisible()
      await expect(page.getByRole('alert'), 'a new action takes the failure away').toHaveCount(0, { timeout: 1000 })
    }
    await context.close()
  }

  // Settings and People in that menu open the list with that part showing, once: a reload is the plain page. A person who
  // may not manage the list, or a list with no people, gets the plain page too.
  if (run('open a part of a list')) {
    const detail = over => ({ ...lists[0], id: 7, skills: [], members: [{ id: 1, name: 'Sam', email: 's@e.test', role: 'owner' }], audience: { people: [], excluded: [] }, linkEnabled: true, canEdit: true, canManage: true, canTransfer: true, ...over })
    for (const [part, over, shown] of [
      ['settings', {}, 'List settings'],
      ['people', {}, 'People'],
      ['people', { visibility: 'personal' }, ''],
      ['settings', { canManage: false, canEdit: false, role: 'viewer' }, ''],
      ['people', { canManage: false, canEdit: false, role: 'viewer' }, ''],
      ['other', {}, ''],
    ]) {
      const why = `?open=${part} ${JSON.stringify(over)}`
      const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: { '/api/v2/lists/7': detail(over) } })
      await page.goto(`${base}/lists/7?open=${part}`)
      await expect(page.getByRole('heading', { level: 1, name: 'Team essentials' })).toBeVisible()
      await expect(page).toHaveURL(`${base}/lists/7`)
      const panels = page.locator('section.panel')
      if (shown) {
        await expect(panels.getByRole('heading', { name: shown, exact: true }), why).toBeVisible()
        await page.reload()
        await expect(page.getByRole('heading', { level: 1, name: 'Team essentials' })).toBeVisible()
      }
      await expect(panels, why).toHaveCount(0)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // With no lists at all there is one sentence and one way to start; a viewer is only told what will appear.
  if (run('no lists')) {
    const none = routes({ lists: [] })
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: none })
    await page.goto(`${base}/shared`)
    await expect(count(page)).toHaveText('No lists')
    await expect(page.getByText('Keep the skills you use together in a list, for yourself or to share.')).toBeVisible()
    await expect(page.getByLabel('Search lists')).toHaveCount(0)
    await expect(page.getByRole('main').getByRole('link', { name: 'Explore community' })).toHaveCount(1)
    await page.getByRole('region', { name: 'Your lists' }).getByRole('button', { name: 'Create a list' }).click()
    await expect(page.getByRole('dialog', { name: 'Start a list' })).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
    const read = await openWorkspace(browser, { width: 390, touch: true, status: viewer, routes: none })
    await read.page.goto(`${base}/shared`)
    await expect(read.page.getByText('Lists other people share with you appear here.')).toBeVisible()
    await expect(read.page.getByRole('button', { name: 'Create a list' })).toHaveCount(0)
    await read.context.close()
  }

  // A failed read says what happened and can be tried again; until the lists are read, no filter claims a count.
  if (run('failed read')) {
    let fail = true
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: { '/api/v2/lists': () => (fail ? { status: 500, json: { error: 'could not read the lists' } } : routes()['/api/v2/lists']) } })
    await page.goto(`${base}/shared`)
    await expect(page.getByRole('alert')).toContainText('could not read the lists')
    await expect(chip(page, 'All')).toHaveText('All')
    fail = false
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(count(page)).toHaveText('5 lists')
    await expect(chip(page, /^All/)).toHaveText(/All\s*5/)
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
      for (const [name, control] of [['Rows', page.getByRole('button', { name: 'Rows' })], ['Cards', page.getByRole('button', { name: 'Cards' })], ['Sort by', page.getByLabel('Sort by')],
        ['Add from an address', page.getByRole('button', { name: 'Add from an address' })], ['Create a list', page.getByRole('button', { name: 'Create a list' })], ['the menu', page.getByRole('button', { name: 'More for Team essentials' })]]) {
        const box = await control.boundingBox()
        expect(box.height, `${name} height at ${width}px`).toBeGreaterThanOrEqual(44)
        expect(box.x + box.width, `${name} right edge at ${width}px`).toBeLessThanOrEqual(width)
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
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: { '/api/v2/lists/7': detail, '/api/skills': { skills: [mine], counts: { all: 1, liked: 0, active: 0, archived: 0 } } } })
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
  // A writer opens Add from an address, pastes the address of a list from another reet, previews it, and adds it to the
  // library as Active or Archived, as Add all does. A viewer is not offered it.
  if (run('add a list from an address')) {
    const address = 'https://skills.example.org/l/design-ui-picks-4f2a9c1e'
    const row = (name, kind, source, onShelf = false) => ({ name, kind, source, onShelf })
    const skills = [
      row('ui-polish', 'GitHub', 'anthropics/skills'),
      row('mcp-builder', 'GitHub', 'anthropics/skills', true),
      row('checkout-flow', 'another reet', 'skills.example.org/mia'),
      row('type-scale', 'another reet', 'skills.example.org/mia'),
      row('docs-lint', 'web index', 'docs.example.org'),
      row('icon-set', 'this reet', 'hosted/sam/icon-set'),
      row('pdf', 'GitHub', 'anthropics/skills', true),
    ]
    const preview = { name: 'Design UI picks', description: 'Seven to start with.', origin: 'skills.example.org', skills, rejected: ['broken-one'], newCount: 5, hash: 'h1' }
    const fail = (status, error) => () => ({ status, json: { error } })
    // The two endpoints, answering `answers` and recording what the page sent. The library is on 3 machines.
    const scene = async (answers = {}, options = {}) => {
      const sent = { preview: [], add: [] }
      const say = { preview: () => ({ json: preview }), add: () => ({ json: { added: 5, skipped: 0 } }), ...answers }
      const answered = { ...routes(), '/api/v2/skills': skillsPageOf([], 'active', { machines: 3 }),
        '/api/v2/lists/import/preview': request => { sent.preview.push(request.postDataJSON()); return say.preview() },
        '/api/v2/lists/import': request => { sent.add.push(request.postDataJSON()); return say.add() } }
      return { ...(await openWorkspace(browser, { width: 1440, ...options, routes: answered })), sent }
    }
    const opener = page => page.getByRole('button', { name: 'Add from an address', exact: true })
    const box = page => page.getByRole('dialog', { name: 'Add from an address' })
    const field = page => box(page).getByLabel('Address of the list')
    const previewButton = page => page.getByRole('button', { name: /^(Preview|Reading…)$/ })
    const form = page => box(page).locator('form')
    const start = async page => {
      await page.goto(`${base}/shared`)
      await expect(count(page)).toHaveText('5 lists')
      await opener(page).click()
      await field(page).fill(address)
      await previewButton(page).click()
    }
    const addButton = (page, n) => box(page).getByRole('button', { name: `Add ${n}`, exact: true })
    // The Active or Archived question, over the first dialog.
    const dialog = page => page.getByRole('dialog').filter({ has: page.getByRole('radio') })

    // A viewer cannot add a list, so the page does not offer it; a writer's page does.
    {
      const { context, page, errors } = await scene({}, { status: { user: { ...owner, role: 'viewer' } } })
      await page.goto(`${base}/shared`)
      await expect(count(page)).toHaveText('5 lists')
      await expect(opener(page)).toHaveCount(0)
      await expect(page.getByRole('button', { name: 'Create a list' })).toHaveCount(0)
      expect(errors).toEqual([])
      await context.close()
    }

    // Preview shows the list, where it is from, each skill with its kind and source, and how many are new. Skills the
    // library has are marked in words as well as a mark, and what cannot be added is named under the skills.
    {
      const { context, page, errors, sent } = await scene()
      await page.goto(`${base}/shared`)
      await expect(count(page)).toHaveText('5 lists')
      await opener(page).click()
      await expect(field(page)).toBeFocused()
      await expect(previewButton(page)).toBeDisabled()
      await field(page).fill(`  ${address}  `)
      await previewButton(page).click()
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toBeVisible()
      expect(sent.preview).toEqual([{ address }])
      await expect(page.getByText('from skills.example.org')).toBeVisible()
      await expect(page.getByText('Seven to start with.')).toBeVisible()
      await expect(page.getByText('7 skills · 5 new · 2 already in your library')).toBeVisible()
      const items = page.getByRole('list', { name: 'Skills in this list' }).getByRole('listitem')
      await expect(items).toHaveCount(7)
      await expect(items.nth(2)).toContainText('checkout-flow')
      await expect(items.nth(2)).toContainText('another reet')
      await expect(items.nth(2)).toContainText('skills.example.org/mia')
      await expect(items.nth(0)).toContainText('GitHub')
      await expect(items.nth(4)).toContainText('web index')
      await expect(items.nth(5)).toContainText('this reet')
      await expect(items.filter({ hasText: '✓ In your library' })).toHaveCount(2)
      await expect(items.nth(1)).toContainText('✓ In your library')
      await expect(items.nth(0)).not.toContainText('In your library')
      await expect(page.getByText('1 could not be added: broken-one')).toBeVisible()
      // Escape closes it, and focus is back on the button that opened it.
      await page.keyboard.press('Escape')
      await expect(box(page)).toHaveCount(0)
      await expect(opener(page)).toBeFocused()
      expect(errors).toEqual([])
      await context.close()
    }

    // Archived plus the confirm sends the address, the choice and the preview's hash; the page says what was added and
    // what the library already had under another source.
    {
      const { context, page, errors, sent } = await scene({ add: () => ({ json: { added: 5, skipped: 1 } }) })
      await start(page)
      await addButton(page, '5 skills').click()
      await expect(dialog(page).getByRole('heading', { name: 'Put 5 skills on all 3 machines?' })).toBeVisible()
      await dialog(page).getByRole('radio', { name: /Archived/ }).check()
      await expect(dialog(page).getByRole('heading', { name: 'Add 5 skills to your library as Archived?' })).toBeVisible()
      await dialog(page).getByRole('button', { name: 'Add 5 skills', exact: true }).click()
      await expect(page.getByRole('status').filter({ hasText: 'Added 5 skills.' })).toContainText('Left 1 alone: your library already has a skill of that name.')
      expect(sent.add).toEqual([{ address, status: 'archived', hash: 'h1' }])
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toHaveCount(0)
      await expect(field(page)).toHaveValue(address)
      expect(errors).toEqual([])
      await context.close()
    }

    // Active is the preselected choice; one skill and several left alone are worded for their number.
    {
      const one = { ...preview, skills: skills.slice(0, 1), rejected: [], newCount: 1 }
      const { context, page, sent } = await scene({ preview: () => ({ json: one }), add: () => ({ json: { added: 1, skipped: 3 } }) })
      await start(page)
      await expect(page.getByText('1 skill · 1 new · 0 already in your library')).toBeVisible()
      await expect(page.getByText('could not be added')).toHaveCount(0)
      await addButton(page, '1 skill').click()
      await expect(dialog(page).getByRole('heading', { name: 'Put 1 skill on all 3 machines?' })).toBeVisible()
      await dialog(page).getByRole('button', { name: 'Add 1 skill', exact: true }).click()
      await expect(page.getByRole('status').filter({ hasText: 'Added 1 skill.' })).toContainText('Left 3 alone: your library already has skills of those names.')
      expect(sent.add).toEqual([{ address, status: 'active', hash: 'h1' }])
      await context.close()
    }

    // A list that changed since the preview is refused with the server's sentence: the stale preview goes, the address
    // stays, and Preview can be pressed again.
    {
      const { context, page, errors, sent } = await scene({ add: fail(409, 'This list changed. Review it again.') })
      await start(page)
      await addButton(page, '5 skills').click()
      await dialog(page).getByRole('button', { name: 'Add 5 skills', exact: true }).click()
      await expect(page.getByRole('alert')).toHaveText('This list changed. Review it again.')
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toHaveCount(0)
      await expect(field(page)).toHaveValue(address)
      await expect(previewButton(page)).toBeFocused()
      await previewButton(page).click()
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toBeVisible()
      await expect(page.getByRole('alert')).toHaveCount(0)
      expect(sent.preview).toEqual([{ address }, { address }])
      expect(errors.filter(e => !/409/.test(e))).toEqual([])
      await context.close()
    }

    // Any other failed add shows its sentence and keeps the preview to try again.
    {
      const { context, page, sent } = await scene({ add: fail(500, 'could not add that list') })
      await start(page)
      await addButton(page, '5 skills').click()
      await dialog(page).getByRole('button', { name: 'Cancel' }).click()
      await expect(addButton(page, '5 skills')).toBeFocused()
      expect(sent.add).toEqual([])
      await addButton(page, '5 skills').click()
      await dialog(page).getByRole('button', { name: 'Add 5 skills', exact: true }).click()
      await expect(page.getByRole('alert')).toHaveText('could not add that list')
      await expect(addButton(page, '5 skills')).toBeFocused()
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toBeVisible()
      await expect(page.getByText(/^Added \d/)).toHaveCount(0)
      await expect(addButton(page, '5 skills')).toBeEnabled()
      expect(sent.add.length).toBe(1)
      await context.close()
    }

    // A failed preview shows the server's sentence under the field, and the next good preview clears it.
    {
      let refuse = true
      const { context, page, errors } = await scene({ preview: () => refuse ? { status: 502, json: { error: 'could not read that list' } } : { json: preview } })
      await start(page)
      const alert = form(page).getByRole('alert')
      await expect(alert).toHaveText('could not read that list')
      const [said, input] = [await alert.boundingBox(), await field(page).boundingBox()]
      expect(said.y, 'the sentence sits under the field').toBeGreaterThanOrEqual(input.y + input.height)
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toHaveCount(0)
      refuse = false
      await previewButton(page).click()
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toBeVisible()
      await expect(page.getByRole('alert')).toHaveCount(0)
      expect(errors.filter(e => !/502/.test(e))).toEqual([])
      await context.close()
    }

    // A list with nothing new says so and offers no add.
    {
      const nothing = { ...preview, skills: skills.filter(s => s.onShelf), rejected: [], newCount: 0 }
      const { context, page } = await scene({ preview: () => ({ json: nothing }) })
      await start(page)
      await expect(page.getByText('2 skills · 0 new · 2 already in your library')).toBeVisible()
      await expect(page.getByText('Nothing new to add.')).toBeVisible()
      await expect(page.getByRole('button', { name: /^Add \d/ })).toHaveCount(0)
      await context.close()
    }

    // While a request runs its button is disabled and says so.
    {
      let readAnswer, addAnswer
      const reading = new Promise(resolve => { readAnswer = resolve })
      const adding = new Promise(resolve => { addAnswer = resolve })
      const { context, page } = await scene({}, { gates: { '/api/v2/lists/import/preview': reading, '/api/v2/lists/import': adding } })
      await page.goto(`${base}/shared`)
      await opener(page).click()
      await field(page).fill(address)
      await previewButton(page).click()
      await expect(page.getByRole('button', { name: 'Reading…' })).toBeDisabled()
      readAnswer()
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toBeVisible()
      await addButton(page, '5 skills').click()
      await dialog(page).getByRole('button', { name: 'Add 5 skills', exact: true }).click()
      await expect(page.getByRole('button', { name: 'Adding…' })).toBeDisabled()
      // The dialog stays until the answer is in, so what was added is always said. Chrome closes a dialog on the second Escape.
      await page.keyboard.press('Escape')
      await page.keyboard.press('Escape')
      await expect(box(page)).toBeVisible()
      addAnswer()
      await expect(page.getByRole('status').filter({ hasText: 'Added 5 skills.' })).toBeVisible()
      await context.close()
    }

    // A phone: finger-sized controls, nothing pushed past the edge, with the preview open.
    for (const width of [390, 320]) {
      const long = { ...preview, skills: [row('a-skill-with-a-very-long-name-indeed', 'another reet', 'skills.example.org/someone-with-a-long-name/a-skill-with-a-very-long-name-indeed'), ...skills.slice(1)] }
      const { context, page, errors } = await scene({ preview: () => ({ json: long }) }, { width, height: 812, touch: true })
      await page.goto(`${base}/shared`)
      await expect(count(page)).toHaveText('5 lists')
      await opener(page).click()
      await field(page).fill(address)
      for (const [name, locator] of [['field', field(page)], ['Preview', previewButton(page)]]) {
        const at = await locator.boundingBox()
        expect(at.height, `${name} height at ${width}px`).toBeGreaterThanOrEqual(44)
        expect(at.x + at.width, `${name} right edge at ${width}px`).toBeLessThanOrEqual(width)
      }
      await previewButton(page).click()
      await expect(page.getByRole('heading', { name: 'Design UI picks' })).toBeVisible()
      const add = await addButton(page, '5 skills').boundingBox()
      expect(add.height, `Add height at ${width}px`).toBeGreaterThanOrEqual(44)
      expect(add.x + add.width, `Add right edge at ${width}px`).toBeLessThanOrEqual(width)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `document width at ${width}px`).toBe(true)
      // Nothing in the dialog is wider than its own box (the address scrolls inside its field).
      expect(await box(page).evaluate(el => [el, ...el.querySelectorAll('*:not(input)')].filter(n => n.scrollWidth > n.clientWidth + 1 && !getComputedStyle(n).display.startsWith('inline')).map(n => n.className)), `too wide in the dialog at ${width}px`).toEqual([])
      expect(errors).toEqual([])
      await context.close()
    }
  }
} finally {
  await browser.close()
}
console.log('Lists: the lists come first, counts are honest, choices are remembered, each list has its menu, and a list is added from an address.')

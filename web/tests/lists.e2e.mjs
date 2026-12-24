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

// The page of one list. `serve` answers its routes as the server does and keeps what was sent. The people of a list and
// those in its audience are one table there, so they are one here.
const entry = (id, over = {}) => ({ ...skill(id), useCount: 0, memberCount: 3, note: '', addedByName: 'Sam', addedAt: now, ...over })
const three = () => [
  entry('code-review', { source: 'example/skills', description: 'Reviews a change for bugs, risk and missing tests.', note: 'Run before every pull request.', useCount: 2, addedAt: now - 3 }),
  entry('release-notes', { description: 'Drafts release notes from merged pull requests.', addedAt: now - 1 }),
  entry('api-design', { description: 'Shapes an endpoint before it is written.', useCount: 1, installs: 12300, addedAt: now - 2 }),
]
const one = over => ({
  ...lists[0], id: 7, skills: three(), members: [{ id: 1, name: 'Sam', email: 's@e.test', role: 'owner' }, { id: 2, name: 'Alex', email: 'a@e.test', role: 'editor' }],
  audience: { people: [], excluded: [] }, linkEnabled: true, canEdit: true, canManage: true, canTransfer: true, ...over,
})
const serve = (over = {}, answers = {}) => {
  const list = one(over), sent = []
  const named = () => list.members.filter(m => m.role !== 'owner').map(({ email, role }) => ({ email, role }))
  const say = () => ({ ...list, skillCount: list.skills.length, audience: { ...list.audience, people: named() } })
  const answer = (name, reply) => async request => {
    const url = new URL(request.url())
    sent.push([name, request.method() === 'DELETE' ? [...url.searchParams.values()] : request.postDataJSON()])
    return (await answers[name]?.(sent.filter(([sentName]) => sentName === name).length)) ?? reply(sent.at(-1)[1])
  }
  const change = {
    DELETE: answer('remove', ids => { list.skills = list.skills.filter(s => !ids.includes(s.id)); return say() }),
    POST: answer('add', ({ id, input, note }) => { list.skills = [...list.skills, entry((id ?? input).split('/').at(-1), { note })]; return say() }),
    PATCH: answer('note', ({ id, note }) => { list.skills = list.skills.map(s => (s.id === id ? { ...s, note } : s)); return say() }),
  }
  const person = (email, role) => ({ id: Math.max(...list.members.map(m => m.id)) + 1, name: email, ...list.members.find(m => m.email === email), email, role })
  const people = {
    DELETE: answer('take off', ([id]) => { list.members = list.members.filter(m => m.id !== Number(id)); return say() }),
    POST: answer('member', ({ email, role }) => { list.members = [...list.members, person(email, role)]; return say() }),
    PATCH: answer('role', ({ userId, role }) => { list.members = list.members.map(m => (m.id === userId ? { ...m, role } : m)); return say() }),
  }
  const settings = answer('settings', body => {
    Object.assign(list, body)
    if (body.audience) list.members = [list.members[0], ...body.audience.people.map(p => person(p.email, p.role))]
    return say()
  })
  return { list, sent, named, routes: {
    '/api/v2/lists/7': async request => (request.method() === 'PATCH' ? settings(request) : (await answers[request.method() === 'DELETE' ? 'delete' : 'read']?.()) ?? say()),
    '/api/v2/lists/7/members': request => people[request.method()](request),
    '/api/v2/lists/7/order': answer('order', ({ ids }) => { if (`${[...ids].sort()}` !== `${list.skills.map(s => s.id).sort()}`) return conflict; list.skills = ids.map(id => list.skills.find(s => s.id === id)); return say() }),
    '/api/v2/lists/7/skills': request => change[request.method()](request),
    '/api/v2/lists/7/add-to-shelf': answer('shelf', ({ ids }) => ({ added: (ids ?? list.skills).length })),
    ...answers.routes,
  } }
}
const conflict = { status: 409, json: { error: 'This list changed. Reload to see it as it is now.', code: 'list_changed' } }
// Something a check holds back until it says so.
const hold = () => { let release; const until = new Promise(resolve => { release = resolve }); return { until, release } }
const demo = name => `demo/toolkit/${name}`
const entries = page => page.locator('li[data-skill]')
const order = async page => (await entries(page).evaluateAll(rows => rows.map(row => row.dataset.skill))).map(id => id.replace('demo/toolkit/', ''))
const row = (page, name) => page.locator(`li[data-skill="${demo(name)}"]`)
const more = (page, name) => page.getByRole('button', { name: `More for ${name}`, exact: true })
const tick = (page, name) => page.getByRole('checkbox', { name: `Select ${name}`, exact: true })
const bar = page => page.getByRole('toolbar', { name: 'Selected skills' })
const pickItem = async (page, name, item) => (await openMenu(page, name)).getByRole('menuitem', { name: item, exact: true }).click()
const library = (...ids) => ({ '/api/skills': { skills: ids.map(id => ({ ...skill(id), status: 'active' })), counts: { all: ids.length, liked: 0, active: ids.length, archived: 0 } } })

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
    // They are in the address too, so the view can be shared; the search is not.
    const inAddress = () => page.evaluate(() => Object.fromEntries(new URLSearchParams(location.search)))
    await expect.poll(inAddress).toEqual({ scope: 'mine', sort: 'skills', layout: 'cards' })
    await page.goto(`${base}/shared`)
    await expect(count(page), 'and there on return to the plain address').toHaveText('3 of 5 lists')
    await expect.poll(inAddress).toEqual({ scope: 'mine', sort: 'skills', layout: 'cards' })
    // An address that names a choice is the whole view, and does not take the place of what was kept.
    await page.goto(`${base}/shared?scope=team`)
    await expect(count(page)).toHaveText('1 of 5 lists')
    await expect(page.getByLabel('Sort by')).toHaveValue('updated')
    await page.goto(`${base}/shared`)
    await expect(count(page)).toHaveText('3 of 5 lists')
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
    // What an account kept before the address carried it still counts, over the older layout.
    await page.evaluate(() => localStorage.setItem('reet.lists.1', '{"scope":"mine","sort":"name","layout":"rows"}'))
    await page.goto(`${base}/shared`)
    await expect(chip(page, /^Mine/)).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByLabel('Sort by')).toHaveValue('name')
    await expect(page.getByRole('button', { name: 'Rows' })).toHaveAttribute('aria-pressed', 'true')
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
      const ask = page.getByRole('dialog', { name: 'Put 2 skills on the 3 machines that follow your library?' })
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
      await expect(page.getByRole('dialog', { name: 'Put 3 skills on the 3 machines that follow your library?' })).toBeVisible()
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
  // may not manage the list, or a list with no people, gets the plain page too. The part opened is in view, with the focus
  // on its heading.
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
        await expect(panels.getByRole('heading', { name: shown, exact: true }), why).toBeFocused()
        await page.reload()
        await expect(page.getByRole('heading', { level: 1, name: 'Team essentials' })).toBeVisible()
      }
      await expect(panels, why).toHaveCount(0)
      expect(errors).toEqual([])
      await context.close()
    }
    // On a phone, from the address and from ⋯; closing it gives the focus back to ⋯.
    const long = detail({ skills: Array.from({ length: 12 }, (_, i) => entry(`skill-${i}`)), skillCount: 12, description: 'The baseline set every engineer gets on day one, with the notes that say when to reach for each. '.repeat(3) })
    const { context, page } = await openWorkspace(browser, { width: 390, height: 600, touch: true, routes: { '/api/v2/lists/7': long } })
    const heading = name => page.locator('section.panel').getByRole('heading', { name, exact: true })
    await page.goto(`${base}/lists/7?open=people`)
    await expect(heading('People')).toBeFocused()
    await expect(heading('People')).toBeInViewport({ ratio: 1 })
    await page.getByRole('button', { name: 'Done', exact: true }).click()
    await expect(page.locator('section.panel')).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'More for Team essentials' })).toBeFocused()
    await (await openMenu(page, 'Team essentials')).getByRole('menuitem', { name: 'Settings' }).click()
    await expect(heading('List settings')).toBeFocused()
    await expect(heading('List settings')).toBeInViewport({ ratio: 1 })
    await page.locator('section.panel').getByRole('button', { name: 'Cancel' }).click()
    await expect(page.getByRole('button', { name: 'More for Team essentials' })).toBeFocused()
    await context.close()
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
  // Adding a list to the library makes its skills Active, as preselected, and the page says where they go.
  if (run('add all')) {
    const entries = ['pdf', 'docx'].map(name => ({ ...skill(name), useCount: 0, memberCount: 1, note: '' }))
    const detail = { id: 7, ownerId: 1, ownerName: 'Sam', name: 'Launch checklist', description: 'Everything for a release week.', visibility: 'personal', slug: 'launch-checklist', role: 'owner', skillCount: 2, memberCount: 1, createdAt: now, updatedAt: now, skills: entries, members: [], linkEnabled: false, canEdit: true, canManage: true, canTransfer: true }
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: { '/api/v2/lists/7': detail, '/api/v2/lists/7/add-to-shelf': { added: 2 } } })
    await page.goto(`${base}/lists/7`)
    await page.getByRole('button', { name: 'Add all to my library' }).click()
    await page.getByRole('dialog', { name: 'Add 2 skills to your library?' }).getByRole('button', { name: 'Add all', exact: true }).click()
    await expect(page.getByText('Added 2 skills to your library as Active · going on machines that follow your library')).toBeVisible()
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
        await expect(install(page).locator('code').first(), 'folded until it is opened').toBeHidden()
        await install(page).locator('summary').click()
        await expect(install(page).locator('code').first()).toBeVisible()
        await expect(install(page).locator('code')).toHaveText([pick, every])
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
  // One list reads as its skills: what each is for, who uses it and whether the person has it, with no command in sight.
  // The header keeps the two main actions and ⋯.
  if (run('one list')) {
    const { routes: mocked } = serve()
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, height: 900, routes: { ...mocked, ...library('code-review') } })
    await page.goto(`${base}/lists/7`)
    await expect(entries(page)).toHaveCount(3)
    expect(await order(page)).toEqual(['code-review', 'release-notes', 'api-design'])
    const head = page.locator('.page-heading')
    await expect(head.locator('.actions').locator('a, button')).toHaveText(['Prepare a machine', 'Add all to my library', '⋯'])
    await expect(head.getByRole('link', { name: 'Prepare a machine' })).toHaveAttribute('href', '/machines?view=compare&list=7')
    for (const fact of ['3 skills', 'Team / organisation', '3 people', 'you own this list']) await expect(head.getByText(fact, { exact: true })).toBeVisible()
    await expect(row(page, 'code-review')).toContainText('Reviews a change for bugs, risk and missing tests.')
    await expect(row(page, 'code-review')).toContainText('Run before every pull request.')
    await expect(row(page, 'code-review')).toContainText('example/skills')
    await expect(row(page, 'code-review')).toContainText('2 of 3 use this')
    await expect(row(page, 'code-review')).toContainText('In your library')
    await expect(row(page, 'release-notes')).not.toContainText('In your library')
    await expect(row(page, 'api-design')).toContainText('12.3K installs')
    await expect(row(page, 'api-design')).toContainText('Added by Sam')
    await expect(page.getByText('npx skills')).toHaveCount(0)
    expect((await entries(page).first().boundingBox()).y, 'top of the first skill').toBeLessThanOrEqual(340)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)

    const filter = name => page.getByRole('group', { name: 'Show skills' }).getByRole('button', { name })
    await expect(filter(/^All/)).toHaveText(/All\s*3/)
    await expect(filter(/^Not in my library/)).toHaveText(/Not in my library\s*2/)
    await filter(/^Not in my library/).click()
    expect(await order(page)).toEqual(['release-notes', 'api-design'])
    await page.getByLabel('Search this list').fill('bugs risk')
    await expect(page.getByText('No skills match.')).toBeVisible()
    await page.getByRole('button', { name: 'Show all skills' }).click()
    await expect(entries(page)).toHaveCount(3)
    await expect(page.getByLabel('Search this list')).toHaveValue('')
    await expect(page.getByLabel('Search this list')).toBeFocused()

    // The order chosen is kept for the account and is in the address; the filter and the search start fresh.
    await page.getByLabel('Sort by').selectOption({ label: 'Recently added' })
    expect(await order(page)).toEqual(['release-notes', 'api-design', 'code-review'])
    await filter(/^Not in my library/).click()
    await page.getByLabel('Search this list').fill('notes')
    await expect(page).toHaveURL(`${base}/lists/7?sort=added`)
    await page.goto(`${base}/lists/7`)
    await expect(entries(page)).toHaveCount(3)
    await expect(page.getByLabel('Sort by')).toHaveValue('added')
    await page.getByLabel('Sort by').selectOption({ label: 'Most used' })
    expect(await order(page)).toEqual(['code-review', 'api-design', 'release-notes'])
    expect(await page.evaluate(() => localStorage.getItem('reet.list.1'))).toBe('{"sort":"used"}')
    expect(errors).toEqual([])
    await context.close()
  }

  // Each person is offered what they may do with a list, and nothing else.
  if (run('one list by role')) {
    const items = async (page, name) => { const found = await inMenu(page, name); await expect(more(page, name)).toBeFocused(); return found }
    const moves = ['Move up', 'Move down', 'Move to top']
    const cases = [
      ['owner', {}, {}, ['Copy install commands', 'Settings', 'People', 'Delete list'], ['Add to my library', 'Copy install command', ...moves, 'Edit note', 'Remove'], ['Add to my library', 'Copy install commands', 'Remove']],
      ['owner of a personal list', { visibility: 'personal', skills: three().map(s => ({ ...s, memberCount: 1 })) }, {}, ['Copy install commands', 'Settings', 'Delete list'], ['Add to my library', 'Copy install command', ...moves, 'Edit note', 'Remove'], ['Add to my library', 'Copy install commands', 'Remove']],
      ['owner of a public list', { visibility: 'public', slug: 'kit' }, {}, ['Copy install commands', 'Copy link', 'Settings', 'People', 'Delete list'], ['Add to my library', 'Copy install command', ...moves, 'Edit note', 'Remove'], ['Add to my library', 'Copy install commands', 'Remove']],
      ['editor', { role: 'editor', canManage: false, canTransfer: false }, {}, ['Copy install commands'], ['Add to my library', 'Copy install command', ...moves, 'Edit note', 'Remove'], ['Add to my library', 'Copy install commands', 'Remove']],
      ['viewer', { role: 'viewer', canEdit: false, canManage: false, canTransfer: false }, {}, ['Copy install commands'], ['Add to my library', 'Copy install command'], ['Add to my library', 'Copy install commands']],
      ['a read-only account', { role: 'viewer', canEdit: false, canManage: false, canTransfer: false }, viewer, ['Copy install commands'], ['Copy install command'], ['Copy install commands']],
    ]
    for (const [who, over, status, head, line, bulk] of cases) {
      const { context, page, errors } = await openWorkspace(browser, { width: 1440, status, routes: serve(over).routes })
      await page.goto(`${base}/lists/7`)
      expect(await items(page, 'Team essentials'), `${who}: the list's menu`).toEqual(head)
      expect(await items(page, 'code-review'), `${who}: a skill's menu`).toEqual(line)
      const edits = line.includes('Remove')
      await expect(page.locator('.grip:not(.still)'), `${who}: handles`).toHaveCount(edits ? 3 : 0)
      await expect(page.getByRole('button', { name: 'Add a skill' }), who).toHaveCount(edits ? 1 : 0)
      await expect(page.getByRole('button', { name: 'Add all to my library' }), who).toHaveCount(line.includes('Add to my library') ? 1 : 0)
      await expect(page.getByLabel('Sort by').locator('option', { hasText: 'Most used' }), who).toHaveCount(over.visibility === 'personal' ? 0 : 1)
      await tick(page, 'code-review').check()
      await expect(bar(page).getByRole('button'), who).toHaveText([...bulk, 'Select all 3', 'Done'])
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Reordering by keyboard: ⋯, Move up. The move is said once the server has it, and the focus stays with the skill. Two
  // quick moves are one after the other, the second on top of the first.
  if (run('reorder by keyboard')) {
    let release
    const gate = new Promise(resolve => { release = resolve })
    const { routes: mocked, sent } = serve({}, { order: n => (n === 2 ? gate : undefined) })
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: mocked })
    const said = page.getByRole('status').filter({ hasText: /moved to/ })
    await page.goto(`${base}/lists/7`)
    await more(page, 'release-notes').focus()
    await page.keyboard.press('Enter')
    const menu = page.getByRole('menu', { name: 'More for release-notes' })
    await expect(menu.getByRole('menuitem').first()).toBeFocused()
    while (!(await menu.getByRole('menuitem', { name: 'Move up' }).evaluate(el => el === document.activeElement))) await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Enter')
    await expect(said).toHaveText('release-notes moved to 1 of 3.')
    expect(await order(page)).toEqual(['release-notes', 'code-review', 'api-design'])
    expect(sent).toEqual([['order', { ids: ['release-notes', 'code-review', 'api-design'].map(demo) }]])
    await expect(more(page, 'release-notes')).toBeFocused()

    // The first skill can't go up, the last can't go down.
    const off = async name => (await openMenu(page, name)).locator('[role=menuitem]:disabled').allTextContents()
    expect(await off('release-notes')).toEqual(['Move up', 'Move to top'])
    await page.keyboard.press('Escape')
    expect(await off('api-design')).toEqual(['Move down'])
    await page.keyboard.press('Escape')

    // The second move waits for the first, and starts from where it left the list.
    await pickItem(page, 'api-design', 'Move up')
    expect(await order(page), 'the row moves at once').toEqual(['release-notes', 'api-design', 'code-review'])
    await expect(said, 'and is said when it is true').toHaveCount(0)
    await pickItem(page, 'api-design', 'Move up')
    expect(await order(page)).toEqual(['api-design', 'release-notes', 'code-review'])
    await expect.poll(() => sent.length).toBe(2)
    release()
    await expect(said).toHaveText('api-design moved to 1 of 3.')
    expect(sent.slice(1).map(([, { ids }]) => ids)).toEqual([['release-notes', 'api-design', 'code-review'].map(demo), ['api-design', 'release-notes', 'code-review'].map(demo)])
    await expect(more(page, 'api-design')).toBeFocused()
    await pickItem(page, 'code-review', 'Move to top')
    await expect(said).toHaveText('code-review moved to 1 of 3.')

    // Only in the list's own order, with nothing hidden.
    const canMove = async () => (await inMenu(page, 'code-review')).includes('Move down')
    expect(await canMove()).toBe(true)
    await page.getByLabel('Sort by').selectOption({ label: 'Name' })
    expect(await canMove()).toBe(false)
    await expect(page.locator('.grip:not(.still)')).toHaveCount(0)
    await page.getByLabel('Sort by').selectOption({ label: 'List order' })
    await page.getByLabel('Search this list').fill('e')
    expect(await canMove()).toBe(false)
    await expect(page.locator('.grip:not(.still)')).toHaveCount(0)
    await page.getByLabel('Search this list').fill('')
    await page.getByRole('button', { name: /^Not in my library/ }).click()
    expect(await canMove()).toBe(false)
    expect(errors).toEqual([])
    await context.close()
  }

  // Somebody else changed the list first: the row goes back, the server's sentence is shown, and the list as it is now is
  // one press away.
  if (run('reorder a list that changed')) {
    const { routes: mocked, sent, list: mine } = serve({}, { order: n => (n === 1 ? conflict : undefined) })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await expect(entries(page)).toHaveCount(3)
    mine.skills = [...mine.skills.slice(1), entry('added-by-alex')]
    await pickItem(page, 'api-design', 'Move to top')
    const alert = page.getByRole('alert')
    await expect(alert).toContainText('This list changed. Reload to see it as it is now.')
    expect(await order(page)).toEqual(['code-review', 'release-notes', 'api-design'])
    await expect(page.getByText(/moved to/)).toHaveCount(0)
    await expect(more(page, 'api-design')).toBeFocused()
    await alert.getByRole('button', { name: 'Reload the list' }).click()
    await expect(row(page, 'added-by-alex')).toBeVisible()
    expect(await order(page)).toEqual(['release-notes', 'api-design', 'added-by-alex'])
    await expect(alert).toHaveCount(0)
    await pickItem(page, 'api-design', 'Move to top')
    await expect(page.getByText('api-design moved to 1 of 3.')).toBeAttached()
    expect(sent).toHaveLength(2)
    await context.close()
  }

  // Dragging a row by its handle, with a mouse and with a finger. Escape puts it back, and a finger anywhere else still
  // scrolls the page.
  if (run('reorder by dragging')) {
    const middle = async locator => { const box = await locator.boundingBox(); return { x: box.x + box.width / 2, y: box.y + box.height / 2 } }
    const grip = (page, name) => row(page, name).locator('.grip')
    {
      const { routes: mocked, sent } = serve()
      const { context, page, errors } = await openWorkspace(browser, { width: 1440, height: 900, routes: mocked })
      await page.goto(`${base}/lists/7`)
      const [from, to] = [await middle(grip(page, 'api-design')), await middle(row(page, 'code-review'))]
      await page.mouse.move(from.x, from.y)
      await page.mouse.down()
      await page.mouse.move(from.x, to.y - 20, { steps: 6 })
      await page.keyboard.press('Escape')
      await page.mouse.up()
      await expect(page.locator('li.held')).toHaveCount(0)
      expect(await order(page)).toEqual(['code-review', 'release-notes', 'api-design'])
      expect(sent, 'Escape sends nothing').toEqual([])
      await page.mouse.move(from.x, from.y)
      await page.mouse.down()
      await page.mouse.move(from.x, to.y - 20, { steps: 6 })
      await expect(page.locator('li.held')).toHaveCount(1)
      await page.mouse.up()
      await expect(page.getByText('api-design moved to 1 of 3.')).toBeAttached()
      expect(await order(page)).toEqual(['api-design', 'code-review', 'release-notes'])
      expect(sent).toEqual([['order', { ids: ['api-design', 'code-review', 'release-notes'].map(demo) }]])
      await expect(more(page, 'api-design')).toBeFocused()
      // A click on the handle, or a drag that ends where it began, is no move.
      const back = await middle(grip(page, 'code-review'))
      await page.mouse.move(back.x, back.y)
      await page.mouse.down()
      await page.mouse.move(back.x, back.y + 4)
      await page.mouse.up()
      expect(sent).toHaveLength(1)
      expect(errors).toEqual([])
      await context.close()
    }
    {
      const names = Array.from({ length: 40 }, (_, i) => `skill-${String(i).padStart(2, '0')}`)
      const { routes: mocked, sent } = serve({ skills: names.map(name => entry(name)), skillCount: 40 })
      const { context, page, errors } = await openWorkspace(browser, { width: 390, touch: true, routes: mocked })
      await page.goto(`${base}/lists/7`)
      await expect(entries(page)).toHaveCount(40)
      await page.evaluate(() => scrollTo(0, 300))
      const box = await grip(page, 'skill-02').boundingBox()
      expect(Math.min(box.width, box.height), 'a finger-sized handle').toBeGreaterThanOrEqual(44)
      const finger = await context.newCDPSession(page)
      const touch = (type, point) => finger.send('Input.dispatchTouchEvent', { type, touchPoints: point ? [point] : [] })
      const [from, to] = [await middle(grip(page, 'skill-02')), await middle(row(page, 'skill-00'))]
      await touch('touchStart', from)
      for (let step = 1; step <= 6; step++) await touch('touchMove', { x: from.x, y: from.y + (to.y - 16 - from.y) * step / 6 })
      await touch('touchEnd')
      await expect(page.getByText('skill-02 moved to 1 of 40.')).toBeAttached()
      expect((await order(page)).slice(0, 3)).toEqual(['skill-02', 'skill-00', 'skill-01'])
      expect(await page.evaluate(() => scrollY), 'the page held still under the drag').toBe(300)
      // Held just above the tab bar, the page follows, so a long list can be crossed in one drag.
      const start = await middle(grip(page, 'skill-00'))
      await touch('touchStart', start)
      await touch('touchMove', { x: start.x, y: start.y + 40 })
      await touch('touchMove', { x: start.x, y: 730 })
      await expect.poll(() => page.evaluate(() => scrollY)).toBeGreaterThan(900)
      await touch('touchEnd')
      await expect.poll(() => sent.length).toBe(2)
      expect((await order(page)).indexOf('skill-00')).toBeGreaterThan(9)
      // A finger on the row itself scrolls.
      await page.evaluate(() => scrollTo(0, 0))
      const text = await middle(row(page, 'skill-05'))
      await touch('touchStart', text)
      for (let step = 1; step <= 8; step++) await touch('touchMove', { x: text.x, y: text.y - step * 25 })
      await touch('touchEnd')
      await expect.poll(() => page.evaluate(() => scrollY)).toBeGreaterThan(100)
      expect(sent).toHaveLength(2)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Removing acts on what the bar counts: a row that a search hides is let go of.
  if (run('choose and remove')) {
    const { routes: mocked, sent } = serve()
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await tick(page, 'code-review').check()
    await tick(page, 'release-notes').check()
    await expect(bar(page)).toContainText('2 selected')
    await page.getByLabel('Search this list').fill('release')
    await expect(bar(page)).toContainText('1 selected')
    await bar(page).getByRole('button', { name: 'Remove' }).click()
    const ask = page.getByRole('dialog', { name: 'Remove 1 skill from this list?' })
    await ask.getByRole('button', { name: 'Cancel' }).click()
    expect(sent).toEqual([])
    await expect(bar(page).getByRole('button', { name: 'Remove' })).toBeFocused()
    await page.getByLabel('Search this list').fill('')
    await expect(bar(page), 'what the search hid is not chosen again').toContainText('1 selected')
    await bar(page).getByRole('button', { name: 'Remove' }).click()
    await ask.getByRole('button', { name: 'Remove', exact: true }).click()
    await expect(page.getByText('Removed release-notes from the list.')).toBeVisible()
    expect(sent).toEqual([['remove', [demo('release-notes')]]])
    await expect(bar(page)).toHaveCount(0)
    await expect(more(page, 'api-design'), 'focus goes to the next skill').toBeFocused()
    await tick(page, 'code-review').check()
    await bar(page).getByRole('button', { name: 'Select all 2' }).click()
    await expect(bar(page)).toContainText('2 selected')
    await expect(bar(page).getByRole('button', { name: /^Select all/ })).toHaveCount(0)
    await bar(page).getByRole('button', { name: 'Done' }).click()
    await expect(bar(page)).toHaveCount(0)
    await expect(page.getByRole('checkbox', { checked: true })).toHaveCount(0)
    await expect(tick(page, 'code-review')).toBeFocused()
    expect(errors).toEqual([])
    await context.close()
  }

  // Undo after taking one skill off puts it back where it was, with its note.
  if (run('undo a removal')) {
    const { routes: mocked, sent } = serve()
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'code-review', 'Remove')
    const toast = page.getByRole('status').filter({ hasText: 'Removed code-review from the list.' })
    await expect(more(page, 'release-notes')).toBeFocused()
    await toast.getByRole('button', { name: 'Undo' }).click()
    await expect(page.getByText('Put code-review back.')).toBeVisible()
    expect(await order(page)).toEqual(['code-review', 'release-notes', 'api-design'])
    await expect(row(page, 'code-review')).toContainText('Run before every pull request.')
    expect(sent.map(([name]) => name)).toEqual(['remove', 'add', 'order'])
    await expect(more(page, 'code-review')).toBeFocused()
    await context.close()
  }

  // Many go in parts: a hundred at a time to the library, and fifty at a time off the list, whose ids travel in the
  // address. When a part is refused the list is read again, and the page says how many went and why the rest did not.
  if (run('more than a hundred')) {
    const names = Array.from({ length: 150 }, (_, i) => `skill-${String(i).padStart(3, '0')}`)
    const refusal = { status: 404, json: { error: 'that skill is not on this list' } }
    const { routes: mocked, sent } = serve({ skills: names.map(name => entry(name)), skillCount: 150 }, { remove: n => (n === 2 ? refusal : undefined), shelf: n => (n === 4 ? refusal : undefined) })
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    const chooseAll = async () => { await tick(page, 'skill-149').check(); await bar(page).getByRole('button', { name: /^Select all/ }).click() }
    const add = async () => { await bar(page).getByRole('button', { name: 'Add to my library' }).click(); await page.getByRole('dialog').getByRole('button', { name: /^Add/ }).click() }
    await chooseAll()
    await add()
    await expect(page.getByText(/^Added 150 skills to your library/)).toBeVisible()
    expect(sent.map(([, body]) => body.ids), 'each one chosen is named').toEqual([names.slice(0, 100).map(demo), names.slice(100).map(demo)])
    await expect(bar(page)).toHaveCount(0)
    await chooseAll()
    await tick(page, 'skill-000').uncheck()
    await add()
    const alert = page.getByRole('alert')
    await expect(alert).toContainText('Added 100 skills to your library. The rest were not added: that skill is not on this list')
    expect(sent.slice(2).map(([, body]) => body.ids.length)).toEqual([100, 49])
    await bar(page).getByRole('button', { name: 'Remove' }).click()
    await page.getByRole('dialog', { name: 'Remove 149 skills from this list?' }).getByRole('button', { name: 'Remove', exact: true }).click()
    await expect(alert).toContainText('Removed 50 of 149 skills. The rest were not removed: that skill is not on this list')
    expect(sent.slice(4).map(([, ids]) => ids.length)).toEqual([50, 50])
    await expect(entries(page)).toHaveCount(100)
    await expect(bar(page), 'what is left stays chosen').toContainText('99 selected')
    expect(errors).toEqual([])
    await context.close()
  }

  // Adding what is chosen, or one skill from its row, asks as Add all does and sends only those, even when they are every
  // skill the page shows: the list may have gained others since. Only Add all takes the list as the server has it.
  if (run('add some to my library')) {
    let held = []
    const { routes: mocked, sent } = serve({}, { routes: { '/api/skills': () => library(...held)['/api/skills'], '/api/v2/skills': skillsPageOf([], 'active', { machines: 3 }) } })
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await tick(page, 'code-review').check()
    await tick(page, 'api-design').check()
    await bar(page).getByRole('button', { name: 'Add to my library' }).click()
    // The question counts what is new from a read of the library, so the library changes only once it is asked.
    const ask = page.getByRole('dialog', { name: 'Put 2 skills on the 3 machines that follow your library?' })
    await expect(ask).toBeVisible()
    held = ['code-review', 'api-design']
    await ask.getByRole('button', { name: 'Add', exact: true }).click()
    await expect(page.getByText(/^Added 2 skills to your library as Active/)).toBeVisible()
    expect(sent).toEqual([['shelf', { status: 'active', ids: ['code-review', 'api-design'].map(demo) }]])
    await expect(bar(page)).toHaveCount(0)
    await expect(row(page, 'code-review')).toContainText('In your library')
    await expect(row(page, 'release-notes')).not.toContainText('In your library')

    await row(page, 'release-notes').getByRole('button', { name: 'Add to my library: release-notes' }).click()
    await page.getByRole('dialog', { name: 'Put 1 skill on the 3 machines that follow your library?' }).getByRole('button', { name: 'Cancel' }).click()
    await row(page, 'release-notes').getByRole('button', { name: 'Add to my library: release-notes' }).click()
    await expect(page.getByRole('dialog')).toBeVisible()
    held = ['code-review', 'api-design', 'release-notes']
    await page.getByRole('dialog').getByRole('button', { name: 'Add', exact: true }).click()
    await expect(row(page, 'release-notes')).toContainText('In your library')
    expect(sent.slice(1)).toEqual([['shelf', { status: 'active', ids: [demo('release-notes')] }]])
    await expect(more(page, 'release-notes')).toBeFocused()
    expect(errors).toEqual([])
    await context.close()

    const only = serve({ skills: [entry('code-review')], skillCount: 1 })
    const single = await openWorkspace(browser, { width: 1440, routes: only.routes })
    await single.page.goto(`${base}/lists/7`)
    await expect(entries(single.page)).toHaveCount(1)
    only.list.skills = three()
    await row(single.page, 'code-review').getByRole('button', { name: 'Add to my library: code-review' }).click()
    await single.page.getByRole('dialog', { name: 'Add 1 skill to your library?' }).getByRole('button', { name: 'Add', exact: true }).click()
    await expect(single.page.getByText(/^Added 1 skill to your library/)).toBeVisible()
    await single.page.getByRole('button', { name: 'Add all to my library' }).click()
    await single.page.getByRole('dialog').getByRole('button', { name: 'Add all', exact: true }).click()
    await expect(single.page.getByText(/^Added 3 skills to your library/)).toBeVisible()
    expect(only.sent).toEqual([['shelf', { status: 'active', ids: [demo('code-review')] }], ['shelf', { status: 'active' }]])
    await single.context.close()
  }

  // What is confirmed while another change is on its way waits for it, then goes. When the first is refused the second
  // still goes, and what it answers joins the refusal instead of covering it.
  if (run('one change after another')) {
    const slow = async answer => {
      let release
      const gate = new Promise(resolve => { release = () => resolve(answer) })
      const { routes: mocked, sent } = serve({}, { order: () => gate })
      const opened = await openWorkspace(browser, { width: 1440, routes: mocked })
      await opened.page.goto(`${base}/lists/7`)
      await pickItem(opened.page, 'api-design', 'Move up')
      await expect.poll(() => sent.length).toBe(1)
      return { ...opened, sent, release, asked: () => sent.map(([name]) => name) }
    }
    const remove = async page => {
      await tick(page, 'release-notes').check()
      await bar(page).getByRole('button', { name: 'Remove' }).click()
      await page.getByRole('dialog', { name: 'Remove 1 skill from this list?' }).getByRole('button', { name: 'Remove', exact: true }).click()
    }
    {
      const { page, context, errors, sent, release, asked } = await slow()
      await remove(page)
      await expect(bar(page).getByRole('button', { name: 'Remove' }), 'the focus waits where it was').toBeFocused()
      await page.waitForTimeout(300)
      expect(asked(), 'one at a time').toEqual(['order'])
      release()
      await expect(page.getByText('Removed release-notes from the list.')).toBeVisible()
      expect(sent.at(-1)).toEqual(['remove', [demo('release-notes')]])
      expect(await order(page)).toEqual(['code-review', 'api-design'])
      await expect(bar(page)).toHaveCount(0)
      await expect(more(page, 'api-design'), 'then goes to a skill beside it').toBeFocused()
      expect(errors).toEqual([])
      await context.close()
    }
    {
      const { page, context, release, asked } = await slow(conflict)
      await remove(page)
      release()
      const alert = page.getByRole('alert')
      await expect(alert).toContainText('This list changed. Reload to see it as it is now. Removed release-notes from the list.')
      await expect(alert.getByRole('button', { name: 'Reload the list' })).toBeVisible()
      expect(await order(page)).toEqual(['code-review', 'api-design'])
      expect(asked()).toEqual(['order', 'remove'])
      await context.close()
    }
    // Adding: one skill from its row, what is chosen, then the whole list.
    {
      const { page, context, errors, sent, release, asked } = await slow()
      const confirm = async (button, name) => {
        await button.click()
        await page.getByRole('dialog').getByRole('button', { name, exact: true }).click()
      }
      await confirm(row(page, 'code-review').getByRole('button', { name: 'Add to my library: code-review' }), 'Add')
      await tick(page, 'api-design').check()
      await confirm(bar(page).getByRole('button', { name: 'Add to my library' }), 'Add')
      await confirm(page.getByRole('button', { name: 'Add all to my library' }), 'Add all')
      expect(asked()).toEqual(['order'])
      release()
      await expect(page.getByText(/^Added 3 skills to your library/)).toBeVisible()
      expect(sent.slice(1).map(([, body]) => body)).toEqual([{ status: 'active', ids: [demo('code-review')] }, { status: 'active', ids: [demo('api-design')] }, { status: 'active' }])
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // A change that waits, here for the list to be read again, sends what its form held when the button was pressed. What is
  // typed after that is not sent, and is still there for the next press.
  const afterThePress = {
    'a note, then Cancel': async ({ page, sent, release }) => {
      const mine = row(page, 'code-review')
      await pickItem(page, 'code-review', 'Edit note')
      await page.getByLabel('List note for code-review').fill('Run it first.')
      await mine.getByRole('button', { name: 'Save note' }).click()
      await mine.getByRole('button', { name: 'Cancel' }).click()
      release()
      await expect(page.getByText('Sorted. Note saved.')).toBeVisible()
      expect(sent.slice(1)).toEqual([['note', { id: demo('code-review'), note: 'Run it first.' }]])
      await expect(mine).toContainText('Run it first.')
    },
    'a note typed on': async ({ page, sent, release }) => {
      await pickItem(page, 'code-review', 'Edit note')
      const note = page.getByLabel('List note for code-review')
      await note.fill('Run it first.')
      await row(page, 'code-review').getByRole('button', { name: 'Save note' }).click()
      await note.fill('Run it first. Then again.')
      release()
      await expect(page.getByText('Sorted. Note saved.')).toBeVisible()
      expect(sent.slice(1)).toEqual([['note', { id: demo('code-review'), note: 'Run it first.' }]])
      await expect(note).toHaveValue('Run it first. Then again.')
      await expect(note).toBeFocused()
    },
    'settings, then Public community': async ({ page, sent, release }) => {
      await pickItem(page, 'Team essentials', 'Settings')
      await page.getByLabel('Name', { exact: true }).fill('Team basics')
      await page.getByRole('button', { name: 'Save settings' }).click()
      await page.getByLabel('Group access role').selectOption('editor')
      await page.getByRole('radio', { name: /^Public community/ }).check()
      release()
      await expect(page.getByText('Sorted. List settings saved.')).toBeVisible()
      expect(sent.slice(1)).toEqual([['settings', { name: 'Team basics' }]])
      // The choice made since is still there, and is asked about like any other.
      await expect(page.getByRole('radio', { name: /^Public community/ })).toBeChecked()
      await page.getByRole('button', { name: 'Publish to public community' }).click()
      await expect(page.getByRole('dialog', { name: 'Publish this list to everyone?' })).toBeVisible()
      expect(sent).toHaveLength(2)
    },
    'settings, then People': async ({ page, sent, release }) => {
      await pickItem(page, 'Team essentials', 'Settings')
      await page.getByLabel('Name', { exact: true }).fill('Team basics')
      await page.getByRole('button', { name: 'Save settings' }).click()
      await pickItem(page, 'Team essentials', 'People')
      release()
      await expect(page.getByText('Sorted. List settings saved.')).toBeVisible()
      expect(sent.slice(1).map(([name, body]) => [name, body.name])).toEqual([['settings', 'Team basics']])
      await expect(page.getByRole('heading', { level: 1, name: 'Team basics' })).toBeVisible()
      await expect(page.getByRole('heading', { name: 'People', exact: true }), 'what was opened since stays open').toBeVisible()
      await expect(page.getByText(/not saved yet/), 'nothing was typed since').toHaveCount(0)
    },
    'a person': async ({ page, sent, release }) => {
      await pickItem(page, 'Team essentials', 'People')
      const email = page.getByLabel('Email of a person on this instance')
      await email.fill('jo@e.test')
      await page.getByLabel('Their role').selectOption('editor')
      await page.getByRole('button', { name: 'Add person' }).click()
      await email.fill('kim@e.test')
      await page.getByLabel('Their role').selectOption('viewer')
      release()
      await expect(page.getByText('Person added to the list.')).toBeVisible()
      expect(sent.slice(1)).toEqual([['member', { email: 'jo@e.test', role: 'editor' }]])
      await expect(email).toHaveValue('kim@e.test')
    },
    'a skill': async ({ page, sent, release }) => {
      await page.getByRole('button', { name: 'Add a skill' }).click()
      const address = page.getByLabel(/^Skill install command/), why = page.getByLabel('Why it belongs on this list')
      await address.fill('demo/toolkit/pdf')
      await why.fill('For the reports.')
      await page.getByRole('button', { name: 'Add to list' }).click()
      await address.fill('demo/toolkit/xlsx')
      release()
      await expect(page.getByText('Added from the reference.')).toBeVisible()
      expect(sent.slice(1)).toEqual([['add', { input: 'demo/toolkit/pdf', note: 'For the reports.' }]])
      await expect(address).toHaveValue('demo/toolkit/xlsx')
      await expect(address).toBeFocused()
      await expect(why, 'the note went with its skill').toHaveValue('')
    },
    'a skill from the library': async ({ page, sent, release }) => {
      await page.getByRole('button', { name: 'Add a skill' }).click()
      const from = page.getByLabel('Skill from your library'), why = page.getByLabel('Why it belongs on this list')
      await from.selectOption({ label: 'pdf' })
      await why.fill('For the reports.')
      await page.getByRole('button', { name: 'Add to list' }).click()
      await from.selectOption({ label: 'docx' })
      await why.fill('For the letters.')
      release()
      await expect(page.getByText('Added to the list.')).toBeVisible()
      expect(sent.slice(1)).toEqual([['add', { id: demo('pdf'), note: 'For the reports.' }]])
      await expect(from.locator('option:checked')).toHaveText('docx')
      await expect(why).toHaveValue('For the letters.')
    },
  }
  for (const [name, act] of Object.entries(afterThePress)) if (run(`after the press: ${name}`)) {
    const { until, release } = hold()
    let reads = 0
    const { routes: mocked, sent } = serve({ audience: { groupId: 1, groupRole: 'viewer', people: [], excluded: [] } }, { order: () => conflict, read: () => (++reads === 2 ? until : undefined) })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: { ...mocked, ...library('pdf', 'docx'), '/api/v2/groups': { groups: [{ id: 1, name: 'Core', kind: 'team' }] } } })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'api-design', 'Move up')
    await page.getByRole('button', { name: 'Reload the list' }).click()
    await expect.poll(() => reads).toBe(2)
    await act({ page, sent, release })
    await context.close()
  }

  // A refusal that arrives behind a dialog has not been seen, so answering the dialog keeps it and its way out.
  for (const width of [390, 1440]) if (run(`a refusal behind a dialog at ${width}`)) {
    const { until, release } = hold()
    const { routes: mocked, sent } = serve({}, { remove: () => until })
    const { context, page } = await openWorkspace(browser, { width, touch: width < 500, routes: mocked })
    await page.goto(`${base}/lists/7`)
    if (width < 500) await page.getByRole('button', { name: 'Select', exact: true }).click()
    await tick(page, 'release-notes').check()
    await bar(page).getByRole('button', { name: 'Remove' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    await page.getByRole('button', { name: 'Add all to my library' }).click()
    const ask = page.getByRole('dialog', { name: 'Add 3 skills to your library?' })
    await expect(ask).toBeVisible()
    release(conflict)
    const alert = page.getByRole('alert')
    await expect(alert).toContainText('This list changed.')
    await ask.getByRole('button', { name: 'Add all', exact: true }).click()
    await expect(alert).toContainText(/^\W*This list changed\. Reload to see it as it is now\. Added 3 skills to your library/)
    await expect(alert.getByRole('button', { name: 'Reload the list' })).toBeVisible()
    expect(sent.map(([name]) => name)).toEqual(['remove', 'shelf'])
    await context.close()
  }

  // The same behind every other dialog. A reload that fails is what can be on its way while Settings, People and Delete can
  // still be opened.
  const behind = {
    'the publish review': async page => {
      await pickItem(page, 'Team essentials', 'Settings')
      await page.getByRole('radio', { name: /^Public community/ }).check()
      await page.getByRole('button', { name: 'Publish to public community' }).click()
      return { ask: 'Publish this list to everyone?', confirm: 'Publish to public community', said: 'Sorted. List settings saved.', sends: 'settings' }
    },
    'the remove question': async (page, touch) => {
      if (touch) await page.getByRole('button', { name: 'Select', exact: true }).click()
      await tick(page, 'release-notes').check()
      await bar(page).getByRole('button', { name: 'Remove' }).click()
      return { ask: 'Remove 1 skill from this list?', confirm: 'Remove', said: 'Removed release-notes from the list.', sends: 'remove' }
    },
    'hand over': async page => {
      await pickItem(page, 'Team essentials', 'People')
      await page.getByRole('button', { name: 'Hand over' }).click()
      return { ask: 'Hand this list to Alex?', confirm: 'Hand over', said: 'Alex now owns this list.', sends: 'transfer' }
    },
    'delete': async page => {
      await pickItem(page, 'Team essentials', 'Delete list')
      return { ask: 'Delete this list?', confirm: 'Delete list', said: 'could not delete the list', sends: 'delete' }
    },
  }
  for (const width of [390, 1440]) for (const [name, openIt] of Object.entries(behind)) if (run(`a refusal behind ${name} at ${width}`)) {
    const { until, release } = hold()
    let reads = 0
    const asked = []
    const { routes: mocked, sent, list: mine } = serve({}, {
      order: () => conflict, read: () => (++reads === 2 ? until : undefined),
      delete: () => { asked.push('delete'); return { status: 500, json: { error: 'could not delete the list' } } },
      routes: { '/api/v2/lists/7/transfer': () => { asked.push('transfer'); return { ...mine, skillCount: 3 } } },
    })
    const { context, page } = await openWorkspace(browser, { width, touch: width < 500, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'api-design', 'Move up')
    await page.getByRole('button', { name: 'Reload the list' }).click()
    await expect.poll(() => reads).toBe(2)
    const { ask, confirm, said, sends } = await openIt(page, width < 500)
    const dialog = page.getByRole('dialog', { name: ask })
    await expect(dialog).toBeVisible()
    release({ status: 500, json: { error: 'could not read that list' } })
    const alert = page.getByRole('alert')
    await expect(alert).toContainText('could not read that list')
    await dialog.getByRole('button', { name: confirm, exact: true }).click()
    await expect(alert).toContainText(`could not read that list. ${said}`)
    await expect(alert.getByRole('button', { name: 'Try again' })).toBeVisible()
    expect([...sent.map(([sentName]) => sentName), ...asked]).toEqual(['order', sends])
    await context.close()
  }

  // Settings follows the list until something is typed in it, so saving never puts back what somebody else has changed.
  if (run('settings follow a reload')) {
    const { until, release } = hold()
    let reads = 0
    const { routes: mocked, sent, list: mine } = serve({ visibility: 'private' }, { order: () => conflict, read: () => (++reads === 2 ? until : undefined) })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    const name = page.getByLabel('Name', { exact: true }), title = text => page.getByRole('heading', { level: 1, name: text })
    await pickItem(page, 'api-design', 'Move up')
    await page.getByRole('button', { name: 'Reload the list' }).click()
    await expect.poll(() => reads).toBe(2)
    await pickItem(page, 'Team essentials', 'Settings')
    await expect(name).toHaveValue('Team essentials')
    mine.name = 'Renamed elsewhere'
    release()
    await expect(title('Renamed elsewhere')).toBeVisible()
    await expect(name).toHaveValue('Renamed elsewhere')
    await page.getByLabel('Description', { exact: true }).fill('For new starters.')
    await pickItem(page, 'api-design', 'Move up')
    mine.name = 'Renamed again'
    await page.getByRole('button', { name: 'Reload the list' }).click()
    await expect(title('Renamed again')).toBeVisible()
    await expect(page.getByLabel('Description', { exact: true }), 'what was typed is kept').toHaveValue('For new starters.')
    await expect(name, 'and the rest follows').toHaveValue('Renamed again')
    await page.getByRole('button', { name: 'Save settings' }).click()
    await expect(page.getByText('Sorted. List settings saved.')).toBeVisible()
    expect(sent.at(-1)).toEqual(['settings', { description: 'For new starters.' }])
    await context.close()
  }

  // What is done in People, or by somebody else, is never undone by saving Settings: only what was changed there is sent.
  const crew = { visibility: 'private', members: [...one().members, { id: 3, name: 'Kim', email: 'k@e.test', role: 'viewer' }] }
  const [alex, kim, jo] = [['a@e.test', 'editor'], ['k@e.test', 'viewer'], ['jo@e.test', 'viewer']].map(([email, role]) => ({ email, role }))
  const takeOff = async (page, name) => {
    await page.locator('.people li').filter({ hasText: name }).getByRole('button', { name: 'Remove' }).click()
    await expect(page.getByText(`Removed ${name} from the list.`)).toBeVisible()
  }
  // What is done in People, and who is on the list after it.
  const inPeople = {
    'a removal': [page => takeOff(page, 'Alex'), [kim]],
    'an addition': [async page => {
      await page.getByLabel('Email of a person on this instance').fill(jo.email)
      await page.getByRole('button', { name: 'Add person' }).click()
      await expect(page.getByText('Person added to the list.')).toBeVisible()
    }, [alex, kim, jo]],
    'a role': [async page => {
      await page.getByLabel('Role for Alex').selectOption('viewer')
      await expect(page.getByText('Alex is now a viewer.')).toBeVisible()
    }, [{ ...alex, role: 'viewer' }, kim]],
  }
  for (const [name, [act, left]] of Object.entries(inPeople)) if (run(`settings after ${name} in People`)) {
    const { routes: mocked, sent, named } = serve(crew)
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'Team essentials', 'Settings')
    await page.getByLabel('Name', { exact: true }).fill('Team basics')
    await pickItem(page, 'Team essentials', 'People')
    await act(page)
    expect(named()).toEqual(left)
    await pickItem(page, 'Team essentials', 'Settings')
    await expect(page.getByLabel('People to include'), 'the rest of the form follows').toHaveValue(left.map(p => p.email).join('\n'))
    for (const { email, role } of left) await expect(page.getByLabel(`Role for ${email}`)).toHaveValue(role)
    await page.getByRole('button', { name: 'Save settings' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Team basics' })).toBeVisible()
    expect(sent.at(-1)).toEqual(['settings', { name: 'Team basics' }])
    expect(named()).toEqual(left)
    await context.close()
  }

  // The audience is sent whole, so when it was changed in the form it is put together from the list as it is now.
  const meanwhile = {
    'in People': async ({ page }) => {
      await pickItem(page, 'Team essentials', 'People')
      await takeOff(page, 'Alex')
      await pickItem(page, 'Team essentials', 'Settings')
      await page.getByRole('button', { name: 'Save settings' }).click()
    },
    'elsewhere': async ({ page, list: mine }) => {
      mine.members = mine.members.filter(m => m.name !== 'Alex')
      await pickItem(page, 'api-design', 'Move up')
      await page.getByRole('button', { name: 'Reload the list' }).click()
      await expect(page.getByLabel('People to include')).toHaveValue('k@e.test\njo@e.test')
      await page.getByRole('button', { name: 'Save settings' }).click()
    },
    'elsewhere, which this page has not read': async ({ page, list: mine }) => {
      mine.members = mine.members.filter(m => m.name !== 'Alex')
      await page.getByRole('button', { name: 'Save settings' }).click()
    },
    // Save is pressed before the list has been read again.
    'elsewhere, with Save on its way': async ({ page, list: mine, hold: held }) => {
      mine.members = mine.members.filter(m => m.name !== 'Alex')
      held.until = new Promise(resolve => { held.release = resolve })
      await pickItem(page, 'api-design', 'Move up')
      await page.getByRole('button', { name: 'Reload the list' }).click()
      await page.getByRole('button', { name: 'Save settings' }).click()
      held.release()
    },
  }
  for (const [name, act] of Object.entries(meanwhile)) if (run(`people added in settings, one removed ${name}`)) {
    const held = {}
    const { routes: mocked, sent, list: mine, named } = serve(crew, { order: () => conflict, read: () => held.until })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'Team essentials', 'Settings')
    await page.getByLabel('People to include').fill('a@e.test\nk@e.test\njo@e.test')
    await act({ page, list: mine, hold: held })
    await expect(page.getByText('Sorted. List settings saved.', { exact: true })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'List settings' })).toHaveCount(0)
    expect(sent.at(-1)).toEqual(['settings', { audience: { groupId: 0, groupRole: 'viewer', people: [kim, jo], excluded: [] } }])
    expect(named()).toEqual([kim, jo])
    await context.close()
  }

  // The list is read again before a save that sends an audience. Refused, nothing is saved and what was typed stays.
  if (run('a list that is not read before a save')) {
    let refusal
    const { routes: mocked, sent, named } = serve(crew, { read: () => refusal })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'Team essentials', 'Settings')
    const people = page.getByLabel('People to include'), save = page.getByRole('button', { name: 'Save settings' })
    await people.fill('a@e.test\nk@e.test\njo@e.test')
    refusal = { status: 500, json: { error: 'could not read that list' } }
    await save.click()
    await expect(page.getByRole('alert')).toContainText('could not read that list')
    await expect(save).toBeFocused()
    await expect(people).toHaveValue('a@e.test\nk@e.test\njo@e.test')
    expect(sent).toEqual([])
    refusal = undefined
    await save.click()
    await expect(page.getByText('Sorted. List settings saved.', { exact: true })).toBeVisible()
    expect(named()).toEqual([alex, kim, jo])
    // Gone by then: the page says so, as when it is opened.
    await pickItem(page, 'Team essentials', 'Settings')
    await people.fill('a@e.test')
    refusal = { status: 404, json: { error: 'list not found' } }
    await save.click()
    await expect(page.getByRole('heading', { name: 'That list is not here.' })).toBeVisible()
    await expect(page.getByRole('alert')).toHaveCount(0)
    expect(sent).toHaveLength(1)
    await context.close()
  }

  // What is typed while the list is read, or while the save is on its way, is for the next one.
  if (run('settings typed on while the list is read')) {
    const { until, release } = hold()
    let reads = 0
    const { routes: mocked, sent } = serve(crew, { read: () => (++reads === 2 ? until : undefined) })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'Team essentials', 'Settings')
    const people = page.getByLabel('People to include')
    await people.fill('a@e.test\nk@e.test\njo@e.test')
    await page.getByRole('button', { name: 'Save settings' }).click()
    await expect.poll(() => reads).toBe(2)
    await people.fill('k@e.test\njo@e.test')
    release()
    await expect(page.getByText('Sorted. List settings saved. What you typed since is not saved yet.')).toBeVisible()
    await expect(people).toHaveValue('k@e.test\njo@e.test')
    await page.getByRole('button', { name: 'Save settings' }).click()
    await expect(page.getByText('Sorted. List settings saved.', { exact: true })).toBeVisible()
    expect(sent.map(([, body]) => body.audience.people)).toEqual([[alex, kim, jo], [kim, jo]])
    await context.close()
  }

  // What was changed here can't be, or is no longer needed, once the list has been read again. The page does not say it saved
  // that. The list is read by the save itself, or by a reload that was on its way at the press.
  const changedElsewhere = 'Nothing to save: the list was changed elsewhere, and it now shows here.'
  for (const how of ['the save', 'a reload']) if (run(`somebody excluded in settings of a list made public, read by ${how}`)) {
    let held
    const { routes: mocked, sent, list: mine } = serve(crew, { order: () => conflict, read: () => held?.until })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'Team essentials', 'Settings')
    await page.getByLabel('People to exclude').fill('lee@e.test')
    mine.visibility = 'public'
    if (how === 'a reload') {
      held = hold()
      await pickItem(page, 'api-design', 'Move up')
      await page.getByRole('button', { name: 'Reload the list' }).click()
    }
    await page.getByRole('button', { name: 'Save settings' }).click()
    held?.release()
    await expect(page.getByText(changedElsewhere, { exact: true })).toBeVisible()
    await expect(page.getByText('Sorted. List settings saved.')).toHaveCount(0)
    await expect(page.getByRole('heading', { name: 'List settings' })).toHaveCount(0)
    await expect(page.locator('.facts').first()).toContainText('Public community')
    expect(sent.filter(([name]) => name === 'settings')).toEqual([])
    await context.close()
  }

  // Another group is chosen here while the one before it is let in to edit. That role was never meant for the new group.
  if (run('another group chosen in settings')) {
    const { routes: mocked, sent, list: mine } = serve({ audience: { groupId: 1, groupRole: 'viewer', excluded: [] } })
    const groups = [{ id: 1, name: 'Core', kind: 'team' }, { id: 2, name: 'Web', kind: 'team' }]
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: { ...mocked, '/api/v2/groups': { groups } } })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'Team essentials', 'Settings')
    await page.getByRole('combobox', { name: 'Team or organisation' }).selectOption('2')
    await expect(page.getByLabel('Group access role')).toHaveValue('viewer')
    mine.audience = { ...mine.audience, groupRole: 'editor' }
    await page.getByRole('button', { name: 'Save settings' }).click()
    await expect(page.getByText('Sorted. List settings saved.', { exact: true })).toBeVisible()
    expect(sent).toEqual([['settings', { audience: { groupId: 2, groupRole: 'viewer', people: [alex], excluded: [] } }]])
    await context.close()
  }

  // Somebody else has changed who can open the list, or added the same person, and this page has not read it since. A
  // visibility that was not touched is never sent, so the save neither publishes the list nor takes it back.
  const unread = {
    'made public': ['private', mine => { mine.visibility = 'public' }, 'public', [alex, kim, jo]],
    'no longer public': ['public', mine => { mine.visibility = 'private' }, 'private', [alex, kim, jo]],
    'still public': ['public', () => {}, 'public', [alex, kim, jo]],
    'with the same person on it': ['private', mine => { mine.members = [...mine.members, { id: 4, name: 'Jo', ...jo }] }, 'private', null],
  }
  for (const [name, [visibility, act, after, people]] of Object.entries(unread)) if (run(`people added in settings of a list ${name}`)) {
    const { routes: mocked, sent, list: mine, named } = serve({ ...crew, visibility })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'Team essentials', 'Settings')
    if (visibility === 'public') await page.getByText('Collaborators (optional)').waitFor()
    await page.getByLabel('People to include').fill('a@e.test\nk@e.test\njo@e.test')
    act(mine)
    await page.getByRole('button', { name: 'Save settings' }).click()
    await expect(page.getByText(people ? 'Sorted. List settings saved.' : changedElsewhere, { exact: true })).toBeVisible()
    expect(sent).toEqual(people ? [['settings', { audience: { groupId: 0, groupRole: 'viewer', people, excluded: [] } }]] : [])
    expect(mine.visibility).toBe(after)
    expect(named()).toEqual([alex, kim, jo])
    await context.close()
  }

  // A new audience alone goes without the people, who stay as the server has them. Nothing changed: nothing is sent. Only
  // a save that sends people reads the list first.
  if (run('settings with little or nothing changed')) {
    let reads = 0
    const { routes: mocked, sent } = serve(crew, { read: () => { reads++ } })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    const save = async (button = 'Save settings') => {
      await page.getByRole('button', { name: button }).click()
      if (button !== 'Save settings') await page.getByRole('dialog').getByRole('button', { name: button }).click()
      await expect(page.getByText('Sorted. List settings saved.', { exact: true })).toBeVisible()
      await expect(page.getByRole('heading', { name: 'List settings' })).toHaveCount(0)
      await expect(more(page, 'Team essentials')).toBeFocused()
    }
    await pickItem(page, 'Team essentials', 'Settings')
    await save()
    expect(sent).toEqual([])
    await pickItem(page, 'Team essentials', 'Settings')
    await page.getByRole('radio', { name: /^Public community/ }).check()
    await save('Publish to public community')
    expect(sent).toEqual([['settings', { visibility: 'public' }]])
    expect(reads).toBe(1)
    await context.close()
  }

  // Settings refused once People is open: what was typed is still there to be saved again.
  if (run('settings refused behind People')) {
    const { until, release } = hold()
    const { routes: mocked, sent } = serve({ visibility: 'private' }, { settings: n => (n === 1 ? until : undefined) })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'Team essentials', 'Settings')
    const name = page.getByLabel('Name', { exact: true })
    await name.fill('Team basics')
    await page.getByRole('button', { name: 'Save settings' }).click()
    await pickItem(page, 'Team essentials', 'People')
    release({ status: 500, json: { error: 'could not save the list' } })
    await expect(page.getByRole('alert')).toContainText('could not save the list')
    await page.getByRole('button', { name: 'Done', exact: true }).click()
    await pickItem(page, 'Team essentials', 'Settings')
    await expect(name).toHaveValue('Team basics')
    await page.getByRole('button', { name: 'Save settings' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Team basics' })).toBeVisible()
    expect(sent.map(([, body]) => body.name)).toEqual(['Team basics', 'Team basics'])
    // Cancel is what lets go of it.
    await pickItem(page, 'Team basics', 'Settings')
    await name.fill('Never mind')
    await page.getByRole('button', { name: 'Cancel', exact: true }).click()
    await pickItem(page, 'Team basics', 'Settings')
    await expect(name).toHaveValue('Team basics')
    await context.close()
  }

  if (run('settings asked for twice')) {
    const { routes: mocked } = serve()
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'Team essentials', 'Settings')
    await page.getByLabel('Name', { exact: true }).fill('Team basics')
    await pickItem(page, 'Team essentials', 'Settings')
    await expect(page.getByRole('heading', { name: 'List settings' })).toBeFocused()
    await expect(page.getByLabel('Name', { exact: true })).toHaveValue('Team basics')
    await context.close()
  }

  // Settings stays open when something was typed after Save, and the message says that part is not saved.
  if (run('settings typed on')) {
    const { until, release } = hold()
    const { routes: mocked, sent } = serve({ visibility: 'private' }, { settings: n => (n === 1 ? until : undefined) })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'Team essentials', 'Settings')
    await page.getByLabel('Name', { exact: true }).fill('Team basics')
    await page.getByRole('button', { name: 'Save settings' }).click()
    const about = page.getByLabel('Description', { exact: true })
    await about.fill('For new starters.')
    release()
    await expect(page.getByText('Sorted. List settings saved. What you typed since is not saved yet.')).toBeVisible()
    await expect(about).toHaveValue('For new starters.')
    await page.getByRole('button', { name: 'Save settings' }).click()
    await expect(page.getByText('Sorted. List settings saved.', { exact: true })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'List settings' })).toHaveCount(0)
    expect(sent).toEqual([['settings', { name: 'Team basics' }], ['settings', { description: 'For new starters.' }]])
    await context.close()
  }

  // A button that is off while its request waits loses the focus. After a refusal it is back there, ready for another try.
  const refusedForms = {
    'note': async page => {
      await pickItem(page, 'code-review', 'Edit note')
      await page.getByLabel('List note for code-review').fill('Run it first.')
      return page.getByRole('button', { name: 'Save note' })
    },
    'settings': async page => {
      await pickItem(page, 'Team essentials', 'Settings')
      await page.getByLabel('Name', { exact: true }).fill('Team basics')
      return page.getByRole('button', { name: 'Save settings' })
    },
    'publish': async page => {
      await pickItem(page, 'Team essentials', 'Settings')
      await page.getByRole('radio', { name: /^Public community/ }).check()
      return page.getByRole('button', { name: 'Publish to public community' })
    },
  }
  for (const [name, fill] of Object.entries(refusedForms)) if (run(`the focus after a refused ${name}`)) {
    const { until, release } = hold()
    const { routes: mocked } = serve({ visibility: 'private' }, { note: () => until, settings: () => until })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    const button = await fill(page)
    await button.click()
    if (name === 'publish') await page.getByRole('dialog').getByRole('button', { name: 'Publish to public community' }).click()
    await page.waitForTimeout(200)
    release({ status: 500, json: { error: 'could not save that' } })
    await expect(page.getByRole('alert')).toContainText('could not save that')
    await expect(button).toBeFocused()
    await context.close()
  }

  // A removal that is answered while something else has the focus leaves it there: here a row's menu, which Escape closes.
  if (run('a menu open when a removal is answered')) {
    const { until, release } = hold()
    const { routes: mocked } = serve({}, { remove: () => until })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await tick(page, 'release-notes').check()
    await bar(page).getByRole('button', { name: 'Remove' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    const menu = await openMenu(page, 'code-review')
    release()
    await expect(entries(page)).toHaveCount(2)
    await expect(page.getByText('Removed release-notes from the list.')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(menu).toHaveCount(0)
    await expect(more(page, 'code-review')).toBeFocused()
    await context.close()
  }
  // The same when a skill is put back, and when a note is saved.
  const answered = {
    'an Undo': async page => {
      await pickItem(page, 'release-notes', 'Remove')
      await page.getByRole('button', { name: 'Undo', exact: true }).click()
      return 'Put release-notes back.'
    },
    'a note': async page => {
      await pickItem(page, 'release-notes', 'Add note')
      await page.getByLabel('List note for release-notes').fill('Run it first.')
      await page.getByRole('button', { name: 'Save note' }).click()
      return 'Sorted. Note saved.'
    },
  }
  for (const [name, act] of Object.entries(answered)) if (run(`a menu open when ${name} is answered`)) {
    const { until, release } = hold()
    const { routes: mocked } = serve({}, { add: () => until, note: () => until })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    const said = await act(page)
    const menu = await openMenu(page, 'code-review')
    release()
    await expect(page.getByText(said)).toBeVisible()
    await page.waitForTimeout(100)
    await page.keyboard.press('Escape')
    await expect(menu).toHaveCount(0)
    await expect(more(page, 'code-review')).toBeFocused()
    await context.close()
  }

  // What was removed is still said, with its Undo, once a dialog that covered it is confirmed or a refusal follows it.
  const undone = async (page, sent) => {
    await expect(page.getByText('Put release-notes back.')).toBeVisible()
    await expect(page.getByRole('alert')).toHaveCount(0)
    expect(await order(page)).toEqual(['code-review', 'release-notes', 'api-design'])
    expect(sent.slice(-2).map(([name]) => name)).toEqual(['add', 'order'])
  }
  if (run('an Undo behind a dialog')) {
    const { until, release } = hold()
    const { routes: mocked, sent } = serve({}, { remove: () => until })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'release-notes', 'Remove')
    await page.getByRole('button', { name: 'Add all to my library' }).click()
    const ask = page.getByRole('dialog')
    await expect(ask).toBeVisible()
    release()
    await expect(page.getByText('Removed release-notes from the list.')).toBeVisible()
    await ask.getByRole('button', { name: 'Add all', exact: true }).click()
    const toast = page.getByRole('status').filter({ hasText: 'Added 2 skills to your library' })
    await expect(toast).toContainText('Removed release-notes from the list. Added 2 skills to your library')
    await toast.getByRole('button', { name: 'Undo release-notes' }).click()
    await undone(page, sent)
    await context.close()
  }
  if (run('an Undo before a refusal')) {
    const { until, release } = hold()
    const { routes: mocked, sent } = serve({}, { remove: () => until, shelf: () => ({ status: 500, json: { error: 'could not add the list' } }) })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'release-notes', 'Remove')
    await page.getByRole('button', { name: 'Add all to my library' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Add all', exact: true }).click()
    release()
    const alert = page.getByRole('alert')
    await expect(alert).toContainText('Removed release-notes from the list. could not add the list')
    await alert.getByRole('button', { name: 'Undo release-notes' }).click()
    await undone(page, sent)
    await context.close()
  }
  // One button at a time: a list that changed is read again first, and the Undo is offered after that.
  if (run('an Undo before a list that changed')) {
    const { until, release } = hold()
    const { routes: mocked, sent } = serve({}, { remove: n => (n === 1 ? until : conflict) })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'release-notes', 'Remove')
    await tick(page, 'api-design').check()
    await bar(page).getByRole('button', { name: 'Remove' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    release()
    const alert = page.getByRole('alert')
    await expect(alert).toContainText('Removed release-notes from the list. This list changed.')
    await alert.getByRole('button', { name: 'Reload the list' }).click()
    await expect(alert).toHaveCount(0)
    await page.getByRole('status').filter({ hasText: 'Removed release-notes from the list.' }).getByRole('button', { name: 'Undo', exact: true }).click()
    await undone(page, sent)
    await context.close()
  }

  // Beside another removal the Undo says which skill it puts back.
  if (run('an Undo beside another removal')) {
    const { until, release } = hold()
    const { routes: mocked, list: mine } = serve({}, { remove: n => (n === 1 ? until : undefined) })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await tick(page, 'api-design').check()
    await pickItem(page, 'release-notes', 'Remove')
    await bar(page).getByRole('button', { name: 'Remove' }).click()
    release()
    await expect(page.getByText('Removed release-notes from the list.')).toBeVisible()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    const toast = page.getByRole('status').filter({ hasText: 'Removed release-notes from the list. Removed api-design from the list.' })
    await toast.getByRole('button', { name: 'Undo release-notes' }).click()
    await expect(page.getByText('Put release-notes back. It is now last on the list.')).toBeVisible()
    expect(mine.skills.map(s => s.name)).toEqual(['code-review', 'release-notes'])
    await context.close()
  }
  // A list that is gone has nothing to put a skill back on.
  if (run('no Undo on a list that is gone')) {
    const { until, release } = hold()
    let reads = 0
    const { routes: mocked } = serve({}, { remove: n => (n === 1 ? until : conflict), read: () => (++reads > 1 ? { status: 404, json: { error: 'list not found' } } : undefined) })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'release-notes', 'Remove')
    await tick(page, 'api-design').check()
    await bar(page).getByRole('button', { name: 'Remove' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    release()
    await page.getByRole('button', { name: 'Reload the list' }).click()
    await expect(page.getByRole('heading', { name: 'That list is not here.' })).toBeVisible()
    await expect(page.getByRole('button', { name: /^Undo/ })).toHaveCount(0)
    await context.close()
  }

  // What was asked for while the list was read again, and found gone, is not sent: the page says why.
  if (run('a change behind a read that finds the list gone')) {
    const { until, release } = hold()
    let reads = 0
    const { routes: mocked, sent } = serve({}, { order: () => conflict, read: () => (++reads === 2 ? until : undefined) })
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'api-design', 'Move up')
    await page.getByRole('button', { name: 'Reload the list' }).click()
    await expect.poll(() => reads).toBe(2)
    await pickItem(page, 'release-notes', 'Remove')
    release({ status: 404, json: { error: 'list not found' } })
    await expect(page.getByRole('heading', { name: 'That list is not here.' })).toBeVisible()
    await expect(page.getByText('list not found')).toBeVisible()
    await page.waitForTimeout(200)
    await expect(page.getByText(/Cannot read|null/)).toHaveCount(0)
    expect(sent.map(([name]) => name)).toEqual(['order'])
    expect(errors).toEqual([])
    await context.close()
  }

  // ⋯ under the pointer stands out from its row, which is under the pointer too.
  if (run('the menu button of a row under the pointer')) {
    const { routes: mocked } = serve()
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await more(page, 'code-review').hover()
    const fill = el => getComputedStyle(el).backgroundColor
    expect(await more(page, 'code-review').evaluate(fill)).not.toBe(await row(page, 'code-review').evaluate(fill))
    await context.close()
  }

  // The server leaves a skill whose name the library has, whatever its source, a skill written here and never published
  // included. So the row does not offer to add it, and it is not counted as missing.
  if (run('a skill of the same name')) {
    const other = { ...skill('release-notes'), id: 'other/repo/release-notes', source: 'other/repo', status: 'active' }
    const written = { ...skill('api-design'), id: 'item-9', source: '', sourceType: 'written', url: '', status: 'active' }
    const { routes: mocked } = serve({}, { routes: { '/api/skills': request => ({ skills: new URL(request.url()).searchParams.get('library') ? [other, written] : [other], counts: { all: 2, liked: 0, active: 2, archived: 0 } }) } })
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    for (const name of ['release-notes', 'api-design']) {
      await expect(row(page, name)).toContainText('✓ Same name in your library')
      await expect(row(page, name).getByRole('button', { name: /^Add to my library/ })).toHaveCount(0)
      const items = await inMenu(page, name)
      expect(items).not.toContain('Add to my library')
      expect(items, 'its own command stays: the one in the library is another skill').toContain('Copy install command')
    }
    await expect(row(page, 'code-review').getByRole('button', { name: 'Add to my library: code-review' })).toBeVisible()
    const missing = page.getByRole('button', { name: /^Not in my library/ })
    await expect(missing).toHaveText(/1$/)
    await missing.click()
    expect(await order(page)).toEqual(['code-review'])
    await page.getByRole('button', { name: 'Add all to my library' }).click()
    await page.getByRole('dialog', { name: 'Add 1 skill to your library?' }).getByRole('button', { name: 'Cancel' }).click()
    await page.getByRole('button', { name: 'Add a skill' }).click()
    await expect(page.getByLabel('Skill from your library').locator('option'), 'a skill with no source cannot go on a list').toHaveText(['From your library…', 'release-notes'])
    expect(errors).toEqual([])
    await context.close()
  }

  // Undo asks for the old place too. When the list has changed since, the skill stays last, and the message says so.
  if (run('undo when the list has changed')) {
    const { routes: mocked } = serve({}, { order: () => conflict })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'code-review', 'Remove')
    await page.getByRole('button', { name: 'Undo', exact: true }).click()
    await expect(page.getByText('Put code-review back. It is now last on the list.', { exact: true })).toBeVisible()
    expect(await order(page)).toEqual(['release-notes', 'api-design', 'code-review'])
    // It was last this time, so that is its place.
    await pickItem(page, 'code-review', 'Remove')
    await page.getByRole('button', { name: 'Undo', exact: true }).click()
    await expect(page.getByText('Put code-review back.', { exact: true })).toBeVisible()
    await context.close()
  }

  // A refusal stays until it is dismissed, answered by its button or followed by another request. A success leaves by itself.
  if (run('a refusal stays')) {
    const { routes: mocked } = serve({}, { order: n => (n === 1 ? conflict : undefined) })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.clock.install()
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'api-design', 'Move up')
    const alert = page.getByRole('alert')
    await expect(alert).toContainText('This list changed.')
    await page.mouse.move(0, 0)
    await page.clock.runFor(30_000)
    await expect(alert).toContainText('This list changed.')
    await alert.hover()
    await page.mouse.move(0, 0)
    await page.clock.runFor(30_000)
    await expect(alert, 'nor once the mouse has been over it').toContainText('This list changed.')
    await alert.getByRole('button', { name: 'Dismiss' }).click()
    await page.clock.runFor(1000)
    await expect(alert).toHaveCount(0)
    await pickItem(page, 'code-review', 'Remove')
    const removed = page.getByText('Removed code-review from the list.')
    await expect(removed).toBeVisible()
    await page.clock.runFor(9000)
    await expect(removed).toHaveCount(0)
    await context.close()
  }
  if (run('a failed add all stays')) {
    const { context, page } = await open({ width: 1440, routes: { ...routes(), '/api/v2/lists/1': { status: 500, json: { error: 'could not read that list' } } } })
    await page.clock.install()
    await page.goto(`${base}/shared`)
    await pickItem(page, 'Team essentials', 'Add all to my library')
    const alert = page.getByRole('alert')
    await expect(alert).toContainText('could not read that list')
    await page.clock.runFor(30_000)
    await expect(alert.getByRole('button', { name: 'Try again' })).toBeVisible()
    await context.close()
  }

  // Joining is for what was already on its way. Something asked for later, with the refusal in sight, clears it, whether or
  // not a dialog asks first.
  if (run('a refusal does not pile up')) {
    const { routes: mocked, list: mine } = serve({}, { order: () => conflict, routes: { '/api/v2/lists/7/transfer': () => ({ ...mine, skillCount: 2 }) } })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    const alert = page.getByRole('alert')
    const refused = async () => {
      await pickItem(page, 'api-design', 'Move up')
      await expect(alert).toHaveText(/^\W*This list changed\. Reload to see it as it is now\.\s*Reload the list\s*$/)
    }
    const says = async text => {
      await expect(page.getByRole('status').filter({ hasText: text })).toBeVisible()
      await expect(alert, text).toHaveCount(0)
    }
    await refused()
    await refused()
    await tick(page, 'release-notes').check()
    await bar(page).getByRole('button', { name: 'Remove' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    await says('Removed release-notes from the list.')
    await refused()
    await page.getByRole('button', { name: 'Add all to my library' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Add all', exact: true }).click()
    await says('Added 2 skills to your library')
    await refused()
    await pickItem(page, 'Team essentials', 'Settings')
    await page.getByLabel('Name', { exact: true }).fill('Team basics')
    await page.getByRole('radio', { name: /^Public community/ }).check()
    await page.getByRole('button', { name: 'Publish to public community' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Publish to public community' }).click()
    await says('Sorted. List settings saved.')
    await refused()
    await pickItem(page, 'Team basics', 'People')
    await page.getByRole('button', { name: 'Hand over' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Hand over' }).click()
    await says('Alex now owns this list.')
    await context.close()
  }

  // Pressing a refusal's own button answers it. What was already on its way is said by itself, and stays said.
  if (run('reload with a change on its way')) {
    const move = hold(), removal = hold()
    const { routes: mocked, sent, list: mine } = serve({}, { order: () => move.until, remove: () => removal.until })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'api-design', 'Move up')
    await tick(page, 'release-notes').check()
    await bar(page).getByRole('button', { name: 'Remove' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click()
    move.release(conflict)
    await page.getByRole('button', { name: 'Reload the list' }).click()
    await expect.poll(() => sent.length).toBe(2)
    mine.name = 'Renamed elsewhere'
    removal.release()
    await expect(page.getByRole('heading', { level: 1, name: 'Renamed elsewhere' })).toBeVisible()
    await expect(page.getByRole('status').filter({ hasText: 'Removed release-notes from the list.' })).toBeVisible()
    await expect(page.getByRole('alert')).toHaveCount(0)
    await context.close()
  }

  // A deleted list leaves the person on the page of their lists.
  if (run('delete a list')) {
    const { routes: mocked } = serve()
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: { ...routes(), ...mocked } })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'Team essentials', 'Delete list')
    await page.getByRole('dialog', { name: 'Delete this list?' }).getByRole('button', { name: 'Delete list' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Lists' })).toBeVisible()
    expect(new URL(page.url()).pathname).toBe('/shared')
    await context.close()
  }

  // Copying: a command for a skill the library lacks, a prompt for one it has, the chosen ones and the whole list; the
  // list's link when it has one. A browser that refuses the clipboard shows the text instead.
  if (run('copy from a list')) {
    const command = name => `npx skills@1.7.4 add https://github.com/demo/toolkit --skill ${name}`
    const { routes: mocked } = serve({ visibility: 'public', slug: 'kit', skills: three().map(s => ({ ...s, source: 'demo/toolkit' })) })
    const scene = async refuse => {
      const opened = await openWorkspace(browser, { width: 1440, routes: { ...mocked, ...library('code-review') } })
      if (refuse) await opened.context.addInitScript(() => {
        Object.defineProperty(navigator, 'clipboard', { value: { writeText: () => Promise.reject(new Error('refused')) } })
        document.execCommand = () => false
      })
      else await opened.context.grantPermissions(['clipboard-read', 'clipboard-write'])
      await opened.page.goto(`${base}/lists/7`)
      await expect(row(opened.page, 'code-review')).toContainText('In your library')
      return opened
    }
    {
      const { context, page, errors } = await scene(false)
      const held = () => page.evaluate(() => navigator.clipboard.readText())
      await pickItem(page, 'release-notes', 'Copy install command')
      await expect(page.getByText('Copied the install command for release-notes.')).toBeVisible()
      expect(await held()).toBe(command('release-notes'))
      expect(await inMenu(page, 'code-review')).not.toContain('Copy install command')
      await pickItem(page, 'code-review', 'Copy prompt')
      await expect(page.getByText('Copied the prompt for code-review.')).toBeVisible()
      expect(await held()).toMatch(/^Use the code-review skill: /)
      await pickItem(page, 'Team essentials', 'Copy install commands')
      await expect(page.getByText('Copied 2 install commands.')).toBeVisible()
      expect(await held()).toBe([command('release-notes'), command('api-design')].join('\n'))
      await pickItem(page, 'Team essentials', 'Copy link')
      await expect(page.getByText('Copied the link to Team essentials.')).toBeVisible()
      expect(await held()).toBe(`${base}/l/kit`)
      await tick(page, 'code-review').check()
      await expect(bar(page).getByRole('button', { name: 'Copy install commands' }), 'the library has it already').toBeDisabled()
      await tick(page, 'api-design').check()
      await bar(page).getByRole('button', { name: 'Copy install commands' }).click()
      await expect(page.getByText('Copied 1 install command.')).toBeVisible()
      expect(await held()).toBe(command('api-design'))
      await expect(bar(page)).toContainText('2 selected')
      // The message sits clear of the bar.
      const [toast, foot] = [await page.locator('.toast').boundingBox(), await bar(page).boundingBox()]
      expect(toast.y + toast.height).toBeLessThanOrEqual(foot.y)
      expect(errors).toEqual([])
      await context.close()
    }
    {
      const { context, page } = await scene(true)
      await pickItem(page, 'release-notes', 'Copy install command')
      const byHand = page.getByRole('dialog', { name: 'Install command for release-notes' })
      await expect(byHand.getByRole('textbox')).toHaveValue(command('release-notes'))
      await byHand.getByRole('button', { name: 'Close', exact: true }).click()
      await expect(more(page, 'release-notes')).toBeFocused()
      await context.close()
    }
  }

  // A note is written in its row, from ⋯. What is being typed survives a search, a change elsewhere and a refusal.
  if (run('notes on a list')) {
    let refuse = true
    const { routes: mocked, sent } = serve({}, { note: () => (refuse ? { status: 500, json: { error: 'could not save that note' } } : undefined) })
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await pickItem(page, 'code-review', 'Edit note')
    const note = page.getByLabel('List note for code-review')
    await expect(note).toBeFocused()
    await expect(note).toHaveValue('Run before every pull request.')
    await note.fill('Run it twice.')
    await page.getByLabel('Search this list').fill('release')
    await page.getByLabel('Search this list').fill('')
    await pickItem(page, 'api-design', 'Move up')
    await expect(page.getByText('api-design moved to 2 of 3.')).toBeAttached()
    await expect(note).toHaveValue('Run it twice.')
    await row(page, 'code-review').getByRole('button', { name: 'Save note' }).click()
    await expect(page.getByRole('alert')).toContainText('could not save that note')
    await expect(note).toHaveValue('Run it twice.')
    refuse = false
    await row(page, 'code-review').getByRole('button', { name: 'Save note' }).click()
    await expect(note).toHaveCount(0)
    await expect(row(page, 'code-review')).toContainText('Run it twice.')
    expect(sent.at(-1)).toEqual(['note', { id: demo('code-review'), note: 'Run it twice.' }])
    await expect(more(page, 'code-review')).toBeFocused()
    await pickItem(page, 'release-notes', 'Add note')
    await page.keyboard.press('Escape')
    await expect(page.getByLabel('List note for release-notes')).toHaveCount(0)
    await expect(more(page, 'release-notes')).toBeFocused()
    expect(errors).toEqual([])
    await context.close()
  }

  // Add a skill opens in place and stays open for the next one. An empty list has one sentence and that one button.
  if (run('add to a list')) {
    const { routes: mocked, sent } = serve({ skills: [], skillCount: 0 })
    const { context, page, errors } = await openWorkspace(browser, { width: 1440, routes: { ...mocked, ...library('pdf', 'docx') } })
    await page.goto(`${base}/lists/7`)
    await expect(page.getByText('Nowt here yet. Add the first skill.')).toBeVisible()
    await expect(page.getByLabel('Search this list')).toHaveCount(0)
    await page.getByRole('button', { name: 'Add a skill' }).click()
    const from = page.getByLabel('Skill from your library'), address = page.getByLabel(/^Skill install command/)
    await expect(from).toBeFocused()
    await from.selectOption({ label: 'pdf' })
    await page.getByLabel('Why it belongs on this list').fill('For the reports.')
    await page.getByRole('button', { name: 'Add to list' }).click()
    await expect(page.getByText('Added to the list.')).toBeVisible()
    await expect(row(page, 'pdf')).toContainText('For the reports.')
    await expect(from, 'ready for the next one').toBeFocused()
    await address.fill('demo/toolkit/xlsx')
    await page.keyboard.press('Enter')
    await expect(row(page, 'xlsx')).toBeVisible()
    await expect(address, 'where it was typed').toBeFocused()
    await expect(address).toHaveValue('')
    expect(sent).toEqual([['add', { id: demo('pdf'), note: 'For the reports.' }], ['add', { input: 'demo/toolkit/xlsx', note: '' }]])
    await page.getByRole('button', { name: 'Close', exact: true }).click()
    await expect(address).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Add a skill' })).toBeFocused()
    expect(errors).toEqual([])
    await context.close()
    const read = await openWorkspace(browser, { width: 1440, routes: serve({ skills: [], skillCount: 0, canEdit: false, canManage: false, role: 'viewer' }).routes })
    await read.page.goto(`${base}/lists/7`)
    await expect(read.page.getByText('This list is empty.')).toBeVisible()
    await expect(read.page.getByRole('button', { name: 'Add a skill' })).toHaveCount(0)
    await read.context.close()
  }

  // Until the library has been read, no row says what is in it; a failed read says so and can be tried again.
  if (run('a library that is not read')) {
    let fail = true
    const { routes: mocked } = serve({}, { routes: { '/api/skills': () => (fail ? { status: 500, json: { error: 'could not read your library' } } : library('code-review')['/api/skills']) } })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await expect(entries(page)).toHaveCount(3)
    await expect(page.getByText("Your library could not be read, so this list can't say which skills you have.")).toBeVisible()
    await expect(page.getByRole('button', { name: /^Not in my library/ })).toBeDisabled()
    await expect(page.getByRole('button', { name: /^Not in my library/ })).toHaveText('Not in my library')
    await expect(page.getByRole('button', { name: 'Add to my library: release-notes' })).toHaveCount(0)
    fail = false
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(row(page, 'code-review')).toContainText('In your library')
    await expect(page.getByRole('button', { name: /^Not in my library/ })).toHaveText(/2$/)
    await expect(page.getByText(/Your library could not be read/)).toHaveCount(0)
    await context.close()
  }

  // Read once and then not again: the page makes no claim it can't check, and the strip and the rows say the same.
  if (run('a library that is not read again')) {
    let held = ['code-review']
    const { routes: mocked } = serve({}, { shelf: () => { held = null }, routes: { '/api/skills': () => (held ? library(...held)['/api/skills'] : { status: 500, json: { error: 'could not read your library' } }) } })
    const { context, page } = await openWorkspace(browser, { width: 1440, routes: mocked })
    await page.goto(`${base}/lists/7`)
    await expect(row(page, 'code-review')).toContainText('In your library')
    await row(page, 'release-notes').getByRole('button', { name: 'Add to my library: release-notes' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Add', exact: true }).click()
    await expect(page.getByText("Your library could not be read, so this list can't say which skills you have.")).toBeVisible()
    await expect(row(page, 'code-review')).not.toContainText('In your library')
    await expect(page.getByRole('button', { name: /^Add to my library:/ })).toHaveCount(0)
    await expect(page.getByRole('button', { name: /^Not in my library/ })).toBeDisabled()
    held = ['code-review', 'release-notes']
    await page.getByRole('button', { name: 'Try again' }).click()
    for (const name of ['code-review', 'release-notes']) await expect(row(page, name)).toContainText('In your library')
    await expect(page.getByText(/Your library could not be read/)).toHaveCount(0)
    await context.close()
  }

  // On a phone, Select turns the checkboxes on; everything is a finger target and nothing runs off the side.
  if (run('one list on a phone')) {
    for (const width of [390, 320]) {
      const { routes: mocked, sent } = serve({ skills: [...three(), entry('a-skill-with-a-name-long-enough-to-wrap-onto-a-second-line-of-a-phone', { source: 'a-long-organisation-name/an-even-longer-repository-name' })] })
      const { context, page, errors } = await openWorkspace(browser, { width, touch: true, routes: { ...mocked, ...library('code-review') } })
      const wide = why => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth).then(fits => expect(fits, `${why} at ${width}px`).toBe(true))
      await page.goto(`${base}/lists/7`)
      await expect(entries(page)).toHaveCount(4)
      await wide('the page')
      await expect(tick(page, 'code-review')).toBeHidden()
      const select = page.getByRole('button', { name: 'Select', exact: true })
      for (const control of [select, more(page, 'code-review'), more(page, 'Team essentials'), page.getByRole('button', { name: 'Add a skill' }), page.getByLabel('Sort by'), page.getByRole('button', { name: /^Not in my library/ })]) {
        const box = await control.boundingBox()
        expect(Math.min(box.width, box.height), `${control} at ${width}px`).toBeGreaterThanOrEqual(44)
        expect(box.x + box.width).toBeLessThanOrEqual(width)
      }
      await select.click()
      await expect(select).toHaveAttribute('aria-pressed', 'true')
      await expect(bar(page)).toContainText('0 selected')
      await expect(bar(page).getByRole('button', { name: 'Remove' })).toBeDisabled()
      const box = await row(page, 'code-review').locator('.pick').boundingBox()
      expect(Math.min(box.width, box.height), 'the checkbox target').toBeGreaterThanOrEqual(44)
      await tick(page, 'code-review').check()
      await tick(page, 'api-design').check()
      await expect(bar(page)).toContainText('2 selected')
      await wide('with the bar')
      await bar(page).getByRole('button', { name: 'Remove' }).click()
      await page.getByRole('dialog', { name: 'Remove 2 skills from this list?' }).getByRole('button', { name: 'Remove', exact: true }).click()
      await expect(entries(page)).toHaveCount(2)
      expect(sent).toEqual([['remove', ['code-review', 'api-design'].map(demo)]])
      await expect(bar(page)).toHaveCount(0)
      await expect(tick(page, 'release-notes')).toBeHidden()
      expect(errors).toEqual([])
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
      await expect(dialog(page).getByRole('heading', { name: 'Put 5 skills on the 3 machines that follow your library?' })).toBeVisible()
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
      await expect(dialog(page).getByRole('heading', { name: 'Put 1 skill on the 3 machines that follow your library?' })).toBeVisible()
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

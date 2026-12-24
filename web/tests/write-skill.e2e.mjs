// Write a skill: the list, the New skill dialog, the editor with its save bar and its switch for the machines, and the import
// step, on a desktop and on a phone. Nothing a person typed may be lost, and nothing goes on a machine before they say so.
import { chromium, expect } from '@playwright/test'
import { noWork, openWorkspace, owner, skillRow, skillsPageOf } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const now = Date.now(), HOUR = 3.6e6
const md = (name, description, body) => `---\nname: ${name}\ndescription: ${description}\n---\n\n${body}`
const written = (slug, over = {}) => ({
  slug, description: `${slug} does one job.`, content: md(slug, `${slug} does one job.`, `# ${slug}\n\nDo it.\n`),
  files: {}, published: false, createdAt: now - 9 * HOUR, updatedAt: now - 2 * HOUR, status: 'archived', itemId: `item-${slug}`, ...over,
})
const three = () => [
  written('code-review', { published: true, status: 'active', description: 'Reviews a change for bugs.', updatedAt: now - 26 * HOUR }),
  written('release-notes', { description: 'Drafts release notes.', updatedAt: now - 25 * HOUR }),
  written('incident-writeup', { published: true, status: 'active', description: 'Turns a timeline into a write-up.', updatedAt: now - 97 * HOUR }),
]
const at = state => ({ state, pending: 0, total: 3, hosts: [], machines: [] })

// The routes the page uses, answered as the server does, with every write kept in `sent`. `answers` replaces one: it gets
// how many times it was asked, and may wait or refuse. `health` is what a skill's machines say.
// `before`: the skills that were public once, and are not now. `following`: how many machines install by themselves; `work`:
// what the page says of the others.
const serve = ({ username = 'sam', prefix = '', skills = [], answers = {}, health = {}, before = [], following = 3, work } = {}) => {
  const world = { username, prefix, skills }, sent = []
  // A skill has a public address of its own from its first publish on, which its row on the Skills page keeps.
  const placed = new Set(skills.filter(s => s.published || before.includes(s.slug)).map(s => s.itemId))
  const rowOf = s => skillRow(s.slug, { id: s.itemId, shelfId: placed.has(s.itemId) ? `hosted/reet.example/sam/${s.slug}` : '', status: s.status, originKind: 'written', origin: '', yours: true, published: s.published, health: health[s.slug] ?? at(s.status === 'active' && following ? 'ok' : 'off') })
  const page = status => skillsPageOf(world.skills.map(rowOf), status, { machines: following, work })
  const find = slug => world.skills.find(s => s.slug === slug)
  const put = (was, skill) => { if (skill.published) placed.add(skill.itemId); world.skills = [...world.skills.filter(s => s.slug !== was && s.slug !== skill.slug), skill]; return skill }
  // A skill's time is its version. A save or a rename based on another one is refused, or on one of a skill that has gone, and
  // so is a new skill with a name in use, unless the text is held already: that is the same save again. So is one that shows
  // the skill off the machines when it is on them.
  let clock = now
  const next = () => (clock = Math.max(Date.now(), clock + 1))
  const same = (held, body) => ['content', 'published', 'files'].every(key => JSON.stringify(held[key]) === JSON.stringify(body[key]))
  const changed = (held, body) => (body.updatedAt && (body.updatedAt !== held?.updatedAt || (body.status === 'archived' && held.status !== 'archived')) ? refuse('This skill was changed, renamed or deleted somewhere else since you opened it, so nothing was saved.', 409, 'hosted_skill_changed') : null)
  const save = (slug, { new: fresh, ...body }) => {
    const held = find(slug)
    if (held && same(held, body)) return held
    const clash = fresh && held ? refuse('you already have a skill with that name', 409, 'hosted_name_taken') : changed(held, body)
    return clash || put(slug, { ...body, updatedAt: next(), itemId: held?.itemId ?? `item-${slug}`, status: held?.status ?? body.status ?? 'active' })
  }
  const did = async (name, body, reply) => {
    sent.push([name, body])
    const answer = await answers[name]?.(sent.filter(([other]) => other === name).length, body)
    if (![LOST, DOWN, CUT].includes(answer)) return answer ?? reply()
    if (answer !== CUT) reply()
    if (answer !== LOST) down++
    return refuse('Bad gateway', 502)
  }
  let down = 0
  const answer = async request => {
    const url = new URL(request.url()), body = request.postDataJSON?.() ?? null, [, slug, act] = /^\/api\/v2\/hosting\/skills\/([^/]+)(?:\/(rename))?$/.exec(url.pathname) ?? []
    if (url.pathname === '/api/v2/hosting' && down) { down--; return refuse('Bad gateway', 502) }
    if (url.pathname === '/api/v2/hosting') return (await answers.read?.()) ?? { username: world.username, prefix: world.prefix, skills: world.skills }
    if (url.pathname === '/api/v2/hosting/username') return did('username', body, () => { const no = world.username ? world.username !== body.username && refuse('your publishing username is already set', 409) : body.username === 'taken' ? refuse('that username is already taken', 409, 'username-taken') : body.username === 'docs' && refuse('choose a username of lowercase letters, numbers and single hyphens (up to 64 characters)'); if (no) return no; world.username = body.username; return { username: world.username, prefix: world.prefix, skills: world.skills } })
    if (url.pathname === '/api/v2/skills') return (await answers.machines?.()) ?? page(url.searchParams.get('status') || 'active')
    if (url.pathname === '/api/v2/skills/status') return did('status', body, () => { if (!world.skills.some(s => body.ids.includes(s.itemId))) return refuse('That skill is not in your library.', 404); world.skills = world.skills.map(s => (body.ids.includes(s.itemId) ? { ...s, status: body.status } : s)); return page(body.status) })
    if (url.pathname === '/api/v2/skills/retry') return did('retry', body, () => ({ retried: 1 }))
    if (/\/publish$/.test(url.pathname)) return did('publish', body, () => { const s = world.skills.find(one => url.pathname.includes(`/${one.itemId}/`)); const { updatedAt } = put(s.slug, { ...s, published: body.public, updatedAt: next() }); return { published: body.public, publicUrl: '', before: s.updatedAt, updatedAt } })
    if (act) return did('rename', body, () => { const held = find(slug); return !held ? refuse('skill not found', 404) : changed(held, body) ?? put(slug, { ...held, slug: body.name, content: held.content.replace(/^name: .*$/m, `name: ${body.name}`), updatedAt: next() }) })
    if (request.method() === 'DELETE') return did('delete', slug, () => { world.skills = world.skills.filter(s => s.slug !== slug); return {} })
    return did('save', body, () => save(slug, body))
  }
  // A skill has a status of its own, which is not the answer's.
  const wrapped = async request => { const out = await answer(request); return typeof out?.status === 'number' ? out : { status: 200, json: out } }
  const mine = /^\/api\/v2\/(?:hosting|skills)(?:$|\/(?!new$))/
  const routes = new Proxy({}, { get: (_, path) => (typeof path === 'string' && mine.test(path) ? wrapped : undefined) })
  // What another tab does.
  const elsewhere = (slug, over) => put(slug, { ...find(slug), updatedAt: next(), ...over })
  return { world, sent, routes, elsewhere, find, saves: () => sent.filter(([name]) => name === 'save').map(([, body]) => body), names: () => sent.map(([name]) => name) }
}
// A change whose answer never came: it was made; it was made, and the page can't read what reet has now either; it never
// arrived, and the page can't read either.
const LOST = Symbol('lost'), DOWN = Symbol('down'), CUT = Symbol('cut')
const hold = () => { let release; const until = new Promise(resolve => { release = resolve }); return { until, release } }
const refuse = (error, status = 400, code) => ({ status, json: { error, code } })
const open = (server, options = {}) => openWorkspace(browser, { width: 1440, height: 900, routes: server.routes, ...options })
const viewer = { user: { ...owner, role: 'viewer' } }

const rows = page => page.locator('a.skill')
const names = page => rows(page).locator('h2').allTextContents()
const row = (page, name) => page.getByRole('listitem').filter({ has: page.locator('h2').getByText(name, { exact: true }) })
const count = page => page.getByRole('region', { name: 'Your skills' }).getByRole('status').first()
const chip = (page, name) => page.getByRole('group', { name: 'Show skills' }).getByRole('button', { name })
const bar = page => page.getByRole('region', { name: 'Save your skill' })
const press = (page, name) => bar(page).getByRole('button', { name, exact: true })
const field = (page, name) => page.getByRole('textbox', { name, exact: true })
const words = page => field(page, 'Instructions')
const when = page => field(page, 'When should an agent use it?')
const machines = page => page.getByRole('switch', { name: 'On my machines', exact: true })
const card = page => page.locator('.on-machines')
const tab = (page, name) => page.getByRole('tab', { name })
const title = (page, name) => page.getByRole('heading', { level: 1, name })
const pick = async (page, name, item) => {
  await page.getByRole('button', { name: `More for ${name}`, exact: true }).click()
  await page.getByRole('menuitem', { name: item, exact: true }).click()
}
const inMenu = async (page, name) => {
  await page.getByRole('button', { name: `More for ${name}`, exact: true }).click()
  const items = await page.getByRole('menuitem').allTextContents()
  await page.keyboard.press('Escape')
  return items
}
const start = async (page, template) => {
  await page.locator('.page-heading').getByRole('button', { name: 'New skill', exact: true }).click()
  await page.getByRole('dialog', { name: 'New skill' }).getByRole('button', { name: new RegExp(`^${template}`) }).click()
}
const fill = async (page, name, description) => {
  await field(page, 'Name').fill(name)
  await when(page).fill(description)
}
// The dialog that publishes, and all of it at once: `on` is what its switch is left at.
const dialog = (page, name) => page.getByRole('dialog', { name: `Publish ${name}`, exact: true })
const inDialog = (page, name) => { const ask = dialog(page, name); return { ask, as: ask.getByRole('textbox', { name: 'Choose your publishing username' }), on: ask.getByRole('switch', { name: 'On my machines' }), go: ask.getByRole('button', { name: 'Publish', exact: true }) } }
const publish = async (page, name, { as, on } = {}) => {
  await press(page, 'Publish…').click()
  const parts = inDialog(page, name)
  if (as) await parts.as.fill(as)
  if (on !== undefined && on !== ((await parts.on.getAttribute('aria-checked')) === 'true')) await parts.on.click()
  await parts.go.click()
  return parts
}
const UNSURE = 'reet could not be reached, so your changes may or may not be saved. Try again to find out.'
const file = (name, text, mimeType = 'text/plain') => ({ name, mimeType, buffer: Buffer.isBuffer(text) ? text : Buffer.from(text) })
const upload = async (page, name, chosen) => {
  const chooser = page.waitForEvent('filechooser')
  await pick(page, name, 'Upload a SKILL.md')
  await (await chooser).setFiles(chosen)
}
const drop = async (page, files) => {
  const data = await page.evaluateHandle(list => {
    const transfer = new DataTransfer()
    for (const [name, text] of list) transfer.items.add(new File([text], name))
    return transfer
  }, files)
  await page.locator('.dropzone').dispatchEvent('drop', { dataTransfer: data })
}
// An answer the page has is read, and what it changes is drawn.
const settled = page => page.evaluate(() => new Promise(done => setTimeout(() => requestAnimationFrame(() => requestAnimationFrame(done)))))
const noSideways = async (page, width) => expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), `no sideways scroll at ${width}px`).toBeLessThanOrEqual(0)
// Text under 14 px, and controls smaller than a finger, in the page's own part of the screen.
const tooSmall = page => page.evaluate(() => {
  const main = document.querySelector('main'), found = []
  const seen = el => el.checkVisibility() && el.getBoundingClientRect().width > 1
  for (const el of main.querySelectorAll('*')) {
    if ([...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim()) && seen(el) && parseFloat(getComputedStyle(el).fontSize) < 14) found.push(`text ${el.className} ${el.textContent.trim().slice(0, 30)}`)
  }
  for (const el of main.querySelectorAll('button, a.btn, a.skill, input:not(.vh), select, textarea')) {
    const box = el.getBoundingClientRect()
    if (seen(el) && (box.height < 44 || box.width < 44)) found.push(`target ${Math.round(box.width)}x${Math.round(box.height)} ${el.ariaLabel || el.textContent.trim().slice(0, 30)}`)
  }
  return found
})

try {
  // The page opens on the writing. A first draft needs no username, is one request, and goes on no machine.
  if (run('first draft')) {
    const server = serve({ username: '' })
    const { context, page, errors, state } = await open(server)
    await page.goto(`${base}/hosting`)
    await expect(page.getByLabel('Username', { exact: true })).toHaveCount(0)
    await start(page, 'Reviewer')
    await expect(title(page, 'New skill')).toBeVisible()
    await expect(words(page)).toHaveValue(/^# Reviewer/)
    await expect(bar(page)).toContainText('Give it a name to save this')
    await fill(page, 'code-review', 'Use it when a change is ready to read.')
    await expect(bar(page)).toContainText('Unsaved changes')
    await expect(page.getByText('Username, chosen when you publish')).toBeVisible()
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    await expect(bar(page).getByRole('button')).toHaveText(['Publish…'])
    await expect(machines(page)).not.toBeChecked()
    await expect(card(page)).toContainText('Saved in reet, not on your machines')
    expect(server.names()).toEqual(['save'])
    const [saved] = server.saves()
    expect(saved).toMatchObject({ slug: 'code-review', published: false, status: 'archived', files: {} })
    expect(saved.content).toMatch(/^---\nname: code-review\ndescription: Use it when a change is ready to read\.\n---\n\n# Reviewer\n/)
    await expect(title(page, 'code-review')).toBeVisible()
    await expect(page).toHaveURL(/\/hosting\?edit=code-review$/)
    // The draft is in the list, and nothing asks before going there.
    await page.locator('.page-heading').getByRole('link', { name: 'Write a skill', exact: true }).click()
    await expect(page).toHaveURL(/\/hosting$/)
    expect(await names(page)).toEqual(['code-review'])
    await expect(row(page, 'code-review')).toContainText('Draft')
    await expect(row(page, 'code-review')).toContainText('Not on your machines')
    expect(errors).toEqual([])
    expect(state.unexpected).toEqual([])
    await context.close()
  }

  // What is missing is said in the bar, nothing is sent, and the field to fill in has the focus.
  if (run('missing')) {
    const server = serve({ username: '' })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?new`)
    await press(page, 'Save draft').click()
    await expect(field(page, 'Name')).toBeFocused()
    await field(page, 'Name').fill('release-notes')
    await expect(bar(page)).toContainText('Say when an agent should use it to save this')
    await press(page, 'Save draft').click()
    await expect(when(page)).toBeFocused()
    await when(page).fill('Use when a version ships.')
    await tab(page, 'Preview').click()
    await press(page, 'Publish…').click()
    await expect(words(page)).toBeFocused()
    await expect(bar(page)).toContainText('Write some instructions to save this')
    await expect(page.getByRole('dialog')).toHaveCount(0)
    expect(server.sent).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  // The switch. On a draft with unsaved text it saves first, then sends one change; pressed twice, still one.
  if (run('switch')) {
    const gate = hold()
    let server = serve({ skills: three(), answers: { status: () => gate.until } })
    let { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(machines(page)).not.toBeChecked()
    await words(page).fill('# Mine\n')
    await machines(page).dblclick()
    await expect(machines(page)).toBeChecked()
    await expect.poll(() => server.names()).toEqual(['save', 'status'])
    await expect(machines(page)).toHaveAttribute('aria-busy', 'true')
    await machines(page).click({ force: true })
    gate.release()
    await expect(card(page)).toContainText('On all 3 machines')
    await expect(machines(page)).toBeChecked()
    await expect(machines(page)).toHaveAttribute('aria-busy', 'false')
    expect(server.names()).toEqual(['save', 'status'])
    expect(server.saves()[0].content).toContain('# Mine')
    expect(server.sent[1][1]).toEqual({ ids: ['item-release-notes'], status: 'active' })
    // Off again leaves unsaved text alone.
    await words(page).fill('# Mine too\n')
    await machines(page).click()
    await expect(card(page)).toContainText('Saved in reet, not on your machines')
    expect(server.names()).toEqual(['save', 'status', 'status'])
    await expect(bar(page)).toContainText('Unsaved changes')
    expect(errors).toEqual([])
    await context.close()

    // Pressed during a save: one change, after it.
    const saving = hold()
    server = serve({ skills: three(), answers: { save: () => saving.until } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    await words(page).fill('# Mine\n')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saving…')
    await machines(page).click()
    await machines(page).click({ force: true })
    expect(server.names()).toEqual(['save'])
    saving.release()
    await expect(card(page)).toContainText('On all 3 machines')
    expect(server.names()).toEqual(['save', 'status'])
    expect(errors).toEqual([])
    await context.close()

    // Refused, it goes back and says why. A save that fails keeps it off as well, and sends no change.
    server = serve({ skills: three(), answers: { status: () => refuse('The library is locked for a backup.', 409), save: n => (n === 1 ? refuse('reet is out of disk space.', 507) : undefined) } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    await words(page).fill('# Mine\n')
    await machines(page).click()
    await expect(bar(page).getByRole('alert')).toContainText('reet is out of disk space.')
    await expect(machines(page)).not.toBeChecked()
    expect(server.names()).toEqual(['save'])
    await machines(page).click()
    await expect(card(page)).toContainText('The library is locked for a backup.')
    await expect(machines(page)).not.toBeChecked()
    expect(server.names()).toEqual(['save', 'save', 'status'])
    expect(errors).toEqual([])
    await context.close()

    // A save pressed while the switch is on its way waits for it, or its answer would put the old status back.
    const turning = hold()
    server = serve({ skills: three(), answers: { status: () => turning.until } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    await machines(page).click()
    await expect.poll(() => server.names()).toEqual(['status'])
    await words(page).fill('# Mine\n')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saving…')
    expect(server.names()).toEqual(['status'])
    turning.release()
    await expect(bar(page)).toContainText('Saved just now')
    await expect(machines(page)).toBeChecked()
    await expect(card(page)).toContainText('On all 3 machines')
    expect(server.names()).toEqual(['status', 'save'])
    expect(errors).toEqual([])
    await context.close()

    // On a published skill only the change is sent, never the unsaved text.
    server = serve({ skills: three() });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=code-review`)
    await expect(machines(page)).toBeChecked()
    await words(page).fill('# Not for the public yet\n')
    await machines(page).click()
    await expect(machines(page)).not.toBeChecked()
    await expect(machines(page)).toHaveAttribute('aria-busy', 'false')
    await machines(page).click()
    await expect(card(page)).toContainText('On all 3 machines')
    expect(server.sent).toEqual([['status', { ids: ['item-code-review'], status: 'archived' }], ['status', { ids: ['item-code-review'], status: 'active' }]])
    await expect(bar(page)).toContainText('Unsaved changes. The public page still shows the last version.')
    expect(errors).toEqual([])
    await context.close()

    // A skill never saved: the switch is what it starts as, in the one request that saves it.
    server = serve();
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?new`)
    await machines(page).click()
    await expect(machines(page)).toBeChecked()
    expect(server.sent).toEqual([])
    await fill(page, 'tidy-up', 'Use it on Fridays.')
    await words(page).fill('Sweep.\n')
    await press(page, 'Save draft').click()
    await expect(card(page)).toContainText('On all 3 machines')
    expect(server.names()).toEqual(['save'])
    expect(server.saves()[0].status).toBe('active')
    expect(errors).toEqual([])
    await context.close()
  }

  // What the machines say. A draft that was on them before this page had a switch is shown on. A text reet could not copy
  // says why, with Try again where that can help. The read failing, or never ending, stops nothing.
  if (run('machine line')) {
    const reason = 'reet has no room for a copy of release-notes to give your machines.'
    const health = { 'release-notes': { ...at('fetch-failed'), reason }, 'code-review': { ...at('fetch-failed'), reason: "reet can\'t keep “notes: a.md”.", noRetry: true }, 'incident-writeup': { ...at('failed'), hosts: ['pi'], pending: 1 } }
    const skills = three().map(s => (s.slug === 'release-notes' ? { ...s, status: 'active' } : s))
    const server = serve({ skills, health, answers: { retry: () => { health['release-notes'] = at('ok') } } })
    let { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting`)
    await expect(row(page, 'incident-writeup')).toContainText('Failed on pi')
    await expect(row(page, 'release-notes')).toContainText('Not copied for your machines')
    await rows(page).filter({ hasText: 'release-notes' }).click()
    await expect(machines(page)).toBeChecked()
    await expect(card(page)).toContainText(reason)
    await card(page).getByRole('button', { name: 'Try again' }).click()
    await expect(card(page)).toContainText('On all 3 machines')
    expect(server.sent).toEqual([['retry', { items: ['item-release-notes'] }]])
    await page.goto(`${base}/hosting?edit=code-review`)
    await expect(card(page)).toContainText("reet can\'t keep “notes: a.md”.")
    await expect(card(page).getByRole('button', { name: 'Try again' })).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()

    for (const read of [() => refuse('no', 500), () => new Promise(() => {})]) {
      const quiet = serve({ skills: three(), answers: { machines: read } });
      ({ context, page, errors } = await open(quiet))
      await page.goto(`${base}/hosting`)
      await expect(rows(page)).toHaveCount(3)
      await expect(page.locator('main').getByRole('alert')).toHaveCount(0)
      await rows(page).filter({ hasText: 'code-review' }).click()
      await expect(machines(page)).toBeChecked()
      await expect(card(page)).toContainText('Goes on machines using Existing sync')
      await words(page).fill('# Still works\n')
      await press(page, 'Save and update public page').click()
      await expect(bar(page)).toContainText('Published')
      expect(quiet.names()).toEqual(['save'])
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // A machine that is added starts in Scan only, so on a new instance none installs a skill by itself. The switch says so
  // wherever it is on, and the way on, in a new tab so that no words are lost.
  if (run('no machine follows')) {
    const line = first => `No machine installs skills by itself yet: new machines start in Scan only. ${first} Core skills, then confirm the install on a machine set to Follow Core.`
    const says = (scope, first) => expect(scope.locator('.on-machines p, .switch p').first()).toContainText(line(first))
    const core = scope => scope.getByRole('link', { name: 'Core skills' })
    const server = serve({ following: 0 })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?new`)
    await words(page).fill('Sweep.')
    await expect(card(page)).toContainText('Stays in reet until you switch this on')
    await expect(core(page)).toHaveCount(0)
    await machines(page).click()
    await says(page, 'Save it, add it to')
    await expect(core(page)).toHaveAccessibleDescription('Opens in a new tab')
    const [tabOfIts] = await Promise.all([context.waitForEvent('page'), core(page).click()])
    expect(tabOfIts.url()).toBe(`${base}/skills#core-skills`)
    await tabOfIts.close()
    await expect(words(page)).toHaveValue('Sweep.')
    await fill(page, 'tidy', 'Use it on Fridays.')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    await says(page, 'Add it to')
    await expect(machines(page)).toBeChecked()
    // The dialog, whose switch is on for a first publish.
    await press(page, 'Publish…').click()
    const { ask, on } = inDialog(page, 'tidy')
    await expect(on).toBeChecked()
    await says(ask, 'Publish it, add it to')
    await expect(core(ask)).toHaveAttribute('target', '_blank')
    await on.click()
    await expect(on).toHaveAccessibleDescription('Leave it off your machines')
    await expect(core(ask)).toHaveCount(0)
    await page.keyboard.press('Escape')
    await expect(ask).toHaveCount(0)
    await machines(page).click()
    await expect(card(page)).toContainText('Saved in reet, not on your machines')
    await expect(core(page)).toHaveCount(0)
    await machines(page).click()
    await says(page, 'Add it to')
    // A row has room for less.
    await page.goto(`${base}/hosting`)
    await expect(row(page, 'tidy')).toContainText('No machine installs it by itself')
    await page.goto(`${base}/hosting?import`)
    await expect(card(page)).toContainText('Saved in reet, not on your machines')
    await machines(page).click()
    await says(page, 'Import them, add them to')
    await expect(core(page)).toHaveAttribute('href', '/skills#core-skills')
    expect(errors).toEqual([])
    await context.close()

    // What went wrong with it is said first.
    const reason = 'reet has no room for a copy of release-notes to give your machines.'
    const failed = await open(serve({ following: 0, skills: [written('release-notes', { status: 'active' })], health: { 'release-notes': { ...at('fetch-failed'), reason } } }))
    await failed.page.goto(`${base}/hosting?edit=release-notes`)
    await expect(card(failed.page)).toContainText(reason)
    await expect(core(failed.page)).toHaveCount(0)
    await failed.context.close()

    // While the number is not known, or some machine does install it, there is no such claim.
    for (const answers of [{ machines: () => refuse('no', 500) }, {}]) {
      const quiet = await open(serve({ answers }))
      await quiet.page.goto(`${base}/hosting?new`)
      await machines(quiet.page).click()
      await expect(machines(quiet.page)).toHaveAccessibleDescription('Goes on machines using Existing sync once it is saved')
      await quiet.page.goto(`${base}/hosting?import`)
      await machines(quiet.page).click()
      await expect(machines(quiet.page)).toHaveAccessibleDescription('Every skill you import goes on machines using Existing sync')
      await quiet.context.close()
    }

    // One is paused, or it or reet needs an update: the way on is not to leave Existing sync, so nothing sends the person there.
    for (const waiting of ['paused', 'needsUpdate', 'needsNewerController']) {
      const held = await open(serve({ following: 0, work: { ...noWork, [waiting]: 1 } })), of = held.page
      await of.goto(`${base}/hosting?new`)
      await machines(of).click()
      await expect(card(of)).toContainText('Goes on machines using Existing sync once it is saved')
      await fill(of, 'tidy', 'Use it on Fridays.')
      await words(of).fill('Sweep.')
      await press(of, 'Save draft').click()
      await expect(card(of).getByRole('status')).toHaveText('· No machine installs it by itself')
      // The same from the answer to the switch.
      await machines(of).click()
      await expect(card(of)).toContainText('Saved in reet, not on your machines')
      await machines(of).click()
      await expect(card(of).getByRole('status')).toHaveText('· No machine installs it by itself')
      await press(of, 'Publish…').click()
      await expect(inDialog(of, 'tidy').on).toHaveAccessibleDescription('Install it on machines using Existing sync')
      await of.goto(`${base}/hosting?import`)
      await machines(of).click()
      await expect(card(of).getByRole('status')).toHaveText('Every skill you import goes on machines using Existing sync')
      expect(held.errors).toEqual([])
      await held.context.close()
    }

    // On a phone the link has room for a finger, and the line fits.
    for (const theme of ['light', 'dark']) {
      const phone = await open(serve({ following: 0, skills: [written('release-notes', { status: 'active' })] }), { width: 390, height: 844, theme, touch: true })
      await phone.page.goto(`${base}/hosting?edit=release-notes`)
      await says(phone.page, 'Add it to')
      expect((await core(phone.page).boundingBox()).height).toBeGreaterThanOrEqual(44)
      expect(await phone.page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
      expect(phone.errors).toEqual([])
      await phone.context.close()
    }
  }

  // Preview draws the writing and runs none of it.
  if (run('preview')) {
    const body = '# Title\n\nSome **bold** words.\n\n<script>window.ran = 1</script>\n<img src=x onerror="window.ran = 2">\n\n[press](javascript:window.ran=3)\n'
    const server = serve({ skills: [written('demo', { content: md('demo', 'A demo.', body) })] })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=demo`)
    await tab(page, 'Preview').click()
    const panel = page.getByRole('tabpanel', { name: 'Preview' })
    await expect(panel.getByRole('heading', { name: 'Title' })).toBeVisible()
    await expect(panel.locator('strong')).toHaveText('bold')
    await expect(panel).not.toContainText('name: demo')
    await expect(panel.locator('script, img, a[href^="javascript"]')).toHaveCount(0)
    expect(await page.evaluate(() => window.ran)).toBe(undefined)
    await expect(bar(page)).toContainText('Saved 2 hours ago')
    expect(server.sent).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  // The plain file is the skill's own bytes, and what the fields can't show is edited there.
  if (run('plain file')) {
    const content = '---\r\n# kept\r\nname: demo\r\nlicense: MIT\r\ndescription: "A: demo"\r\n---\r\n\r\n# Demo\r\n\r\nDo it.  \r\n'
    const folded = '---\nname: folded\ndescription: >-\n  Two lines\n  of words.\n---\n\n# Folded\n'
    const server = serve({ skills: [written('demo', { content }), written('folded', { content: folded, description: 'Two lines of words.' })] })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=demo`)
    await expect(when(page)).toHaveValue('A: demo')
    await expect(page.getByText('Also sets license')).toBeVisible()
    await pick(page, 'demo', 'Edit as plain SKILL.md')
    const plain = field(page, 'SKILL.md')
    await expect(plain).toHaveValue(content.replaceAll('\r\n', '\n'))
    await expect(plain).toBeFocused()
    await expect(bar(page)).toContainText('Saved')
    await expect(bar(page)).not.toContainText('Unsaved')
    // An edit changes its own line and no other, line ends included.
    await plain.fill(content.replaceAll('\r\n', '\n').replace('MIT', 'ISC'))
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.saves().at(-1).content).toBe(content.replace('MIT', 'ISC'))
    // Typing in the middle of it leaves the caret where it is, in both views.
    const typeIn = async (box, after, text) => { await box.evaluate((el, at) => { el.focus(); el.selectionStart = el.selectionEnd = el.value.indexOf(at) + at.length }, after); await page.keyboard.type(text) }
    await typeIn(plain, 'ISC', ' or MIT')
    await expect(plain).toHaveValue(content.replaceAll('\r\n', '\n').replace('MIT', 'ISC or MIT'))
    await pick(page, 'demo', 'Edit with the fields')
    await typeIn(words(page), '# Demo', ' of it')
    await when(page).fill('')
    await when(page).pressSequentially('Use it: now and "then".')
    await expect(when(page)).toHaveValue('Use it: now and "then".')
    await press(page, 'Save draft').click()
    await expect.poll(() => server.saves().at(-1).content).toBe(content.replace('MIT', 'ISC or MIT').replace('# Demo', '# Demo of it').replace('"A: demo"', '"Use it: now and \\"then\\"."'))
    await pick(page, 'demo', 'Edit as plain SKILL.md')
    // A header that can't be read as fields stays in the plain file, and says why. Once it reads again the fields are back.
    await plain.fill('---\nname: demo\ndescription: [a\n---\n\n# Demo\n')
    await expect(page.getByText(/fields can't show/)).toBeVisible()
    await expect(when(page)).toBeDisabled()
    await page.getByRole('button', { name: 'More for demo', exact: true }).click()
    await expect(page.getByRole('menuitem', { name: 'Edit with the fields' })).toBeDisabled()
    await page.keyboard.press('Escape')
    await plain.fill('# No header at all\n')
    await expect(page.getByText(/no header at the top/)).toBeVisible()
    await expect(bar(page)).toContainText('Unsaved changes')
    await plain.fill('---\nname: demo\ndescription: Mended\n---\n\n# Demo, mended\n')
    await pick(page, 'demo', 'Edit with the fields')
    await expect(words(page)).toHaveValue('# Demo, mended\n')
    await expect(when(page)).toHaveValue('Mended')

    // One that opens like that is never rewritten by a save of something else.
    await page.goto('about:blank')
    await page.goto(`${base}/hosting?edit=folded`)
    await expect(plain).toHaveValue(folded)
    await expect(page.getByText(/fields can't show/)).toBeVisible()
    await expect(when(page)).toHaveValue('Two lines of words.')
    await plain.fill(folded.replace('# Folded', '# Unfolded'))
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.saves().at(-1).content).toBe(folded.replace('# Folded', '# Unfolded'))
    expect(errors).toEqual([])
    await context.close()
  }

  // Supporting files: chosen or dropped, renamed, removed, within the limits, and byte for byte.
  if (run('files')) {
    const server = serve({ username: '', skills: [written('demo')] })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=demo`)
    await expect(tab(page, /^Files/)).toHaveText(/Files\s*0/)
    await tab(page, /^Files/).click()
    const panel = page.getByRole('tabpanel', { name: /^Files/ })
    const add = async (...files) => { const chooser = page.waitForEvent('filechooser'); await panel.getByRole('button', { name: /^Add files/ }).click(); await (await chooser).setFiles(files) }
    const bytes = Buffer.from([0, 255, 10, 13, 128, 0])
    const paths = panel.getByRole('textbox')
    await add(file('logo.bin', bytes), file('notes.md', 'one'))
    await expect(paths).toHaveCount(2)
    await drop(page, [['check.sh', 'echo ok']])
    await expect(paths).toHaveCount(3)
    await expect(tab(page, /^Files/)).toHaveText(/Files\s*3/)
    await panel.getByRole('textbox', { name: 'Path for check.sh' }).fill('scripts/check.sh')
    await page.keyboard.press('Enter')
    await expect(panel.getByRole('textbox', { name: 'Path for scripts/check.sh' })).toHaveValue('scripts/check.sh')
    // Two files can't have one path; the one that had it keeps it.
    await panel.getByRole('textbox', { name: 'Path for notes.md' }).fill('logo.bin')
    await page.keyboard.press('Enter')
    await expect(panel.getByRole('alert')).toContainText('Another file has that path already')
    await expect(panel.getByRole('textbox', { name: 'Path for notes.md' })).toHaveValue('notes.md')
    // A name no machine can have is said beside the file, before a save.
    for (const [name, says] of [['notes: draft.md', "can\'t have : in it"], ['a|b.md', "can\'t have | in it"], ['LOGO.bin', 'clashes with logo.bin'], ['notes.', "can\'t end in a dot"], ['.env', "can\'t start with a dot"], ['SKILL.md', 'the skill itself']]) {
      await panel.getByRole('textbox').nth(1).fill(name)
      await page.keyboard.press('Enter')
      await expect(panel.getByRole('listitem').nth(1)).toContainText(says)
    }
    await panel.getByRole('textbox').nth(1).fill('notes.md')
    await page.keyboard.press('Enter')
    await expect(panel.getByRole('listitem').nth(1)).not.toContainText("can\'t")
    await panel.getByRole('button', { name: 'Remove notes.md' }).click()
    await expect(paths).toHaveCount(2)
    await expect(panel.getByRole('button', { name: /^Add files/ })).toBeFocused()
    // Over a limit nothing is added, and what is there stays.
    await add(file('big.bin', Buffer.alloc(2 * 1024 * 1024)))
    await expect(panel.getByRole('alert')).toContainText('2 MiB')
    await drop(page, Array.from({ length: 99 }, (_, n) => [`f${n}.txt`, 'x']))
    await expect(panel.getByRole('alert')).toContainText('at most 100 supporting files')
    await expect(paths).toHaveCount(2)
    // A file added again replaces the one with its name, and says so.
    await add(file('logo.bin', bytes))
    await expect(panel).toContainText('Replaced logo.bin')
    // A name that every object has by itself is a name like any other.
    await add(file('constructor', 'one'), file('__proto__', 'two'))
    await expect(panel.getByRole('status')).toHaveText('Added 2 files.')
    await expect(paths).toHaveCount(4)
    await panel.getByRole('textbox', { name: 'Path for constructor' }).fill('toString')
    await page.keyboard.press('Enter')
    await expect(panel.getByRole('alert')).toHaveCount(0)
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(Object.entries(server.saves()[0].files)).toEqual([['logo.bin', bytes.toString('base64')], ['scripts/check.sh', Buffer.from('echo ok').toString('base64')], ['toString', Buffer.from('one').toString('base64')], ['__proto__', Buffer.from('two').toString('base64')]])
    expect(errors).toEqual([])
    await context.close()
  }

  // The ⋯ menu, for a draft and for a published skill. Delete and Unpublish ask first, and Unpublish sends no text.
  if (run('menu')) {
    const server = serve({ skills: three() })
    const { context, page, errors } = await open(server)
    await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: base })
    await page.goto(`${base}/hosting?edit=release-notes`)
    expect(await inMenu(page, 'release-notes')).toEqual(['Upload a SKILL.md', 'Edit as plain SKILL.md', 'Delete skill'])
    await page.goto(`${base}/hosting?edit=code-review`)
    await expect(bar(page)).toContainText('Published')
    await expect(bar(page).getByRole('link', { name: 'View public page' })).toHaveAttribute('href', '/sam/code-review')
    expect(await inMenu(page, 'code-review')).toEqual(['Upload a SKILL.md', 'Edit as plain SKILL.md', 'View public page', 'Copy install command', 'Copy prompt', 'Unpublish', 'Delete skill'])
    await pick(page, 'code-review', 'Copy install command')
    await expect(page.getByRole('status').filter({ hasText: 'Copied the install command' })).toBeVisible()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toMatch(/^npx skills@[\d.]+ add .+\/sam\/code-review$/)
    await pick(page, 'code-review', 'Copy prompt')
    await expect(page.getByRole('status').filter({ hasText: 'Copied the prompt' })).toBeVisible()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('/sam/code-review')

    // The way to the public page is still there with changes to save, and leaves them where they are.
    await words(page).fill('# Not for the public yet\n')
    await expect(bar(page).getByRole('link')).toHaveCount(0)
    const [shown] = await Promise.all([context.waitForEvent('page'), pick(page, 'code-review', 'View public page')])
    expect(new URL(shown.url()).pathname).toBe('/sam/code-review')
    await shown.close()
    await expect(words(page)).toHaveValue('# Not for the public yet\n')
    await pick(page, 'code-review', 'Unpublish')
    const ask = page.getByRole('dialog', { name: 'Unpublish code-review?' })
    await ask.getByRole('button', { name: 'Cancel' }).click()
    await expect(page.getByRole('button', { name: 'More for code-review', exact: true })).toBeFocused()
    expect(server.sent).toEqual([])
    await pick(page, 'code-review', 'Unpublish')
    await ask.getByRole('button', { name: 'Unpublish' }).click()
    await expect(bar(page)).toContainText('Unsaved changes')
    await expect(bar(page).getByRole('button')).toHaveText(['Save draft', 'Publish…'])
    await expect(words(page)).toHaveValue('# Not for the public yet\n')
    expect(server.sent).toEqual([['publish', { public: false }]])

    await pick(page, 'code-review', 'Delete skill')
    const gone = page.getByRole('dialog', { name: 'Delete code-review?' })
    await gone.getByRole('button', { name: 'Cancel' }).click()
    expect(server.sent).toHaveLength(1)
    await pick(page, 'code-review', 'Delete skill')
    await gone.getByRole('button', { name: 'Delete skill' }).click()
    await expect(rows(page)).toHaveCount(2)
    await expect(page).toHaveURL(/\/hosting$/)
    await expect(title(page, 'Write a skill')).toBeFocused()
    expect(server.sent.at(-1)).toEqual(['delete', 'code-review'])
    // Edit in a row's menu opens it without reading the page again.
    await page.evaluate(() => { window.kept = true })
    await pick(page, 'incident-writeup', 'Edit')
    await expect(title(page, 'incident-writeup')).toBeFocused()
    expect(await page.evaluate(() => window.kept)).toBe(true)
    await page.goBack()
    await expect(rows(page)).toHaveCount(2) // the editor's own menu has the name of the row's
    // A row has the same, without what only an open editor can do.
    expect(await inMenu(page, 'incident-writeup')).toEqual(['Edit', 'View public page', 'Copy install command', 'Copy prompt', 'Unpublish', 'Delete skill'])
    expect(await inMenu(page, 'release-notes')).toEqual(['Edit', 'Delete skill'])
    expect(errors).toEqual([])
    await context.close()
  }

  // A SKILL.md from a file. It never takes the place of unsaved writing without asking, and one that is not text is refused.
  if (run('upload')) {
    const server = serve({ prefix: 'my-', skills: [written('my-demo')] })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting`)
    await page.locator('.page-heading').getByRole('button', { name: 'New skill', exact: true }).click()
    const chooser = page.waitForEvent('filechooser')
    await page.getByRole('dialog', { name: 'New skill' }).getByRole('button', { name: 'upload a SKILL.md' }).click()
    await (await chooser).setFiles(file('SKILL.md', md('tidy', 'Tidies up.', '# Tidy\n')))
    await expect(field(page, 'Name')).toHaveValue('tidy')
    await expect(page.locator('.prefix')).toHaveText('my-')
    await expect(when(page)).toHaveValue('Tidies up.')
    await expect(bar(page)).toContainText('Unsaved changes')
    await upload(page, 'my-tidy', file('SKILL.md', Buffer.from([0x89, 0x50, 0, 255, 254])))
    await expect(bar(page).getByRole('alert')).toContainText('is not text')
    await expect(words(page)).toHaveValue('# Tidy\n')
    await upload(page, 'my-tidy', file('SKILL.md', md('other', 'Another.', '# Other\n')))
    const ask = page.getByRole('dialog', { name: 'Replace what you have written?' })
    await ask.getByRole('button', { name: 'Cancel' }).click()
    await expect(words(page)).toHaveValue('# Tidy\n')
    await upload(page, 'my-tidy', file('SKILL.md', md('other', 'Another.', '# Other\n')))
    await ask.getByRole('button', { name: 'Replace it' }).click()
    await expect(words(page)).toHaveValue('# Other\n')
    // A name and a use typed with no instructions yet are writing too.
    await page.goto('about:blank')
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'typed', 'Typed by hand.')
    await upload(page, 'my-typed', file('SKILL.md', md('other', 'Another.', '# Other\n')))
    await ask.getByRole('button', { name: 'Cancel' }).click()
    await expect(field(page, 'Name')).toHaveValue('typed')
    await expect(when(page)).toHaveValue('Typed by hand.')
    await upload(page, 'my-typed', file('SKILL.md', md('other', 'Another.', '# Other\n')))
    await ask.getByRole('button', { name: 'Replace it' }).click()
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.saves()[0]).toMatchObject({ slug: 'my-other', status: 'archived', content: md('my-other', 'Another.', '# Other\n') })
    expect(errors).toEqual([])
    await context.close()
  }

  // A failed save keeps the text, and leaving with unsaved writing asks: by a link, by Back, and on a reload.
  if (run('leaving')) {
    const server = serve({ skills: three(), answers: { save: n => (n === 1 ? refuse("reet can\'t reach its disk.", 500) : undefined) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting`)
    await rows(page).filter({ hasText: 'release-notes' }).click()
    await expect(title(page, 'release-notes')).toBeFocused()
    await words(page).fill('# My words\n')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toHaveText("reet can\'t reach its disk.")
    await expect(bar(page).getByRole('button')).toHaveText(['Save draft', 'Publish…'])
    await expect(words(page)).toHaveValue('# My words\n')

    const ask = page.getByRole('dialog', { name: 'Discard your changes?' })
    const back = page.locator('.page-heading').getByRole('link', { name: 'Write a skill', exact: true })
    await back.click()
    await ask.getByRole('button', { name: 'Cancel' }).click()
    await expect(back).toBeFocused()
    await expect(words(page)).toHaveValue('# My words\n')
    await page.evaluate(() => { location.hash = 'main' })
    await settled(page)
    await expect(ask).toHaveCount(0)
    await page.goBack()
    await expect(page).toHaveURL(/\?edit=release-notes$/)
    await settled(page)
    await expect(ask).toHaveCount(0)
    await page.goBack()
    await expect(ask).toBeVisible()
    await ask.getByRole('button', { name: 'Cancel' }).click()
    await expect(page).toHaveURL(/\?edit=release-notes$/)
    await expect(words(page)).toHaveValue('# My words\n')
    const asked = page.waitForEvent('dialog')
    const reload = page.reload().catch(() => {})
    const native = await asked
    expect(native.type()).toBe('beforeunload')
    await native.dismiss()
    await reload
    await expect(words(page)).toHaveValue('# My words\n')

    await page.goBack()
    await ask.getByRole('button', { name: 'Discard and continue' }).click()
    await expect(page).toHaveURL(/\/hosting$/)
    await expect(rows(page).filter({ hasText: 'release-notes' })).toBeFocused()
    // Back and Forward go between the list and an editor, and ask nothing when nothing is unsaved.
    await rows(page).filter({ hasText: 'code-review' }).click()
    await expect(title(page, 'code-review')).toBeVisible()
    await expect(page.getByRole('heading', { level: 1 })).toHaveCount(1)
    await page.goBack()
    await expect(rows(page)).toHaveCount(3)
    await expect(rows(page).filter({ hasText: 'code-review' })).toBeFocused()
    await page.goForward()
    await expect(title(page, 'code-review')).toBeVisible()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    expect(server.names()).toEqual(['save'])
    expect(errors).toEqual([])
    await context.close()
  }

  // Typing goes on during a save: what came after the press stays, and is unsaved.
  if (run('typing during a save')) {
    const gate = hold()
    const server = serve({ answers: { save: n => (n === 1 ? gate.until : undefined) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'release-notes', 'Use when a version ships.')
    await words(page).fill('One.')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saving…')
    await press(page, 'Save draft').click({ force: true })
    await words(page).press('End')
    await words(page).pressSequentially(' Two.')
    gate.release()
    await expect(bar(page)).toContainText('Unsaved changes')
    await expect(words(page)).toHaveValue('One. Two.')
    await expect(words(page)).toBeFocused()
    expect(server.saves().map(s => s.content.split('\n').at(-1))).toEqual(['One.'])
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    await expect(bar(page)).toBeFocused() // the button pressed is gone
    expect(server.saves().map(s => s.content.split('\n').at(-1))).toEqual(['One.', 'One. Two.'])
    // Only the first save is of a new skill. Were its row gone by the second, it would start off the machines.
    expect(server.saves().map(s => [s.new, s.status])).toEqual([[true, 'archived'], [undefined, 'archived']])
    expect(errors).toEqual([])
    await context.close()
  }

  // A save that answers once the person has gone on to another skill changes nothing about that one.
  if (run('late save')) {
    const gate = hold()
    const server = serve({ skills: three(), answers: { save: n => (n === 1 ? gate.until : undefined) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'late', 'Use it late.')
    await words(page).fill('Late.')
    await machines(page).click()
    await expect(bar(page)).toContainText('Saving…')
    await page.locator('.page-heading').getByRole('link', { name: 'Write a skill', exact: true }).click()
    await page.getByRole('dialog', { name: 'Discard your changes?' }).getByRole('button', { name: 'Discard and continue' }).click()
    await start(page, 'Writer')
    await field(page, 'Name').fill('other')
    const answered = page.waitForResponse(/\/hosting\/skills\/late$/)
    gate.release()
    await (await answered).finished()
    await settled(page)
    await expect(title(page, 'other')).toBeVisible()
    await expect(page).toHaveURL(/\?new$/)
    await expect(machines(page)).not.toBeChecked()
    await expect(bar(page).getByRole('button')).toHaveText(['Save draft', 'Publish…'])
    expect(server.names()).toEqual(['save'])
    await page.goBack()
    await page.getByRole('dialog', { name: 'Discard your changes?' }).getByRole('button', { name: 'Discard and continue' }).click()
    await expect(row(page, 'late')).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
  }

  // A delete that answers once the person is writing something else takes the skill off the list and nothing else.
  if (run('late delete')) {
    for (const path of ['code-review', 'new']) {
      const gate = hold()
      const server = serve({ skills: three(), answers: { delete: () => gate.until } })
      const { context, page, errors } = await open(server)
      await page.goto(`${base}/hosting`)
      await pick(page, 'release-notes', 'Delete skill')
      await page.getByRole('dialog', { name: 'Delete release-notes?' }).getByRole('button', { name: 'Delete skill' }).click()
      await expect.poll(() => server.names()).toEqual(['delete'])
      if (path === 'new') { await start(page, 'Blank'); await field(page, 'Name').fill('other') } else await rows(page).filter({ hasText: path }).click()
      await words(page).fill('# My words\n')
      gate.release()
      await expect(page.getByRole('status').filter({ hasText: 'Deleted release-notes.' })).toBeVisible()
      await expect(words(page)).toHaveValue('# My words\n')
      await expect(words(page)).toBeFocused()
      await expect(page).toHaveURL(path === 'new' ? /\?new$/ : /\?edit=code-review$/)
      await page.goBack()
      await page.getByRole('dialog', { name: 'Discard your changes?' }).getByRole('button', { name: 'Discard and continue' }).click()
      await expect(rows(page)).toHaveCount(2)
      expect(errors).toEqual([])
      await context.close()
    }
    // Nor does it take the search box from someone typing in it.
    const gate = hold()
    const { context, page, errors } = await open(serve({ skills: three(), answers: { delete: () => gate.until } }))
    await page.goto(`${base}/hosting`)
    await pick(page, 'release-notes', 'Delete skill')
    await page.getByRole('dialog', { name: 'Delete release-notes?' }).getByRole('button', { name: 'Delete skill' }).click()
    const search = page.getByRole('searchbox', { name: 'Search your skills' })
    await search.fill('r')
    gate.release()
    await expect(rows(page)).toHaveCount(2)
    await settled(page)
    await expect(search).toBeFocused()
    expect(errors).toEqual([])
    await context.close()
  }

  // A skill deleted somewhere else is written again by the next save, as a draft and off the machines, whatever it was before,
  // and the page says so.
  if (run('written again')) {
    const said = 'This skill had been deleted somewhere else, so it was saved again as a draft.'
    let server = serve({ skills: three().map(s => ({ ...s, status: 'active' })), answers: { save: n => (n === 4 ? DOWN : n === 8 ? LOST : undefined) } })
    let { context, page, errors } = await open(server)
    const gone = slug => { server.world.skills = server.world.skills.filter(s => s.slug !== slug) }
    await page.goto(`${base}/hosting?edit=code-review`)
    await expect(machines(page)).toBeChecked()
    gone('code-review')
    await words(page).fill('# Half written\n')
    await press(page, 'Save and update public page').click()
    await expect(bar(page).getByRole('status')).toHaveText(said)
    await expect(bar(page).getByRole('button')).toHaveText(['Publish…'])
    await expect(page.locator('.page-heading')).toContainText('Draft')
    await expect(machines(page)).not.toBeChecked()
    expect(server.find('code-review')).toMatchObject({ status: 'archived', published: false, content: expect.stringContaining('# Half written') })
    // Said until the next change. When the answer to the new skill is lost, the next press goes on with it.
    gone('code-review')
    await words(page).fill('# Half\n')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toHaveText(UNSURE)
    await words(page).fill('# Half again\n')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.find('code-review')).toMatchObject({ status: 'archived', published: false, content: expect.stringContaining('# Half again') })
    // With reet readable the page knows at once, and says it.
    gone('code-review')
    await words(page).fill('# Half once more\n')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('status')).toHaveText(said)
    expect(server.find('code-review')).toMatchObject({ status: 'archived', published: false, content: expect.stringContaining('# Half once more') })
    // Confirmed as public while it was being deleted, it is a draft all the same: the person did not know.
    await page.goto('about:blank')
    await page.goto(`${base}/hosting?edit=release-notes`)
    await press(page, 'Publish…').click()
    await expect(inDialog(page, 'release-notes').on).toBeChecked()
    gone('release-notes')
    await inDialog(page, 'release-notes').go.click()
    await expect(dialog(page, 'release-notes')).toHaveCount(0)
    await expect(bar(page).getByRole('status')).toHaveText(said)
    expect(server.find('release-notes')).toMatchObject({ status: 'archived', published: false })
    await expect(machines(page)).not.toBeChecked()
    // Under another name it is the same, and the new name is not asked of a skill that is not there.
    gone('release-notes')
    await words(page).fill('# Half written\n')
    await field(page, 'Name').fill('notes')
    await press(page, 'Rename and save').click()
    await expect(title(page, 'notes')).toBeVisible()
    await expect(bar(page).getByRole('status')).toHaveText(said)
    expect(server.find('notes')).toMatchObject({ status: 'archived', content: md('notes', 'release-notes does one job.', '# Half written\n') })
    expect(errors).toEqual([])
    await context.close()
  }

  // Renamed somewhere else it is still one skill, whether or not its words changed too. The draft takes over the name it was
  // given there, unless a name was typed here: then the bar says what saving over it names it.
  if (run('renamed elsewhere')) {
    for (const text of ['Do it.', 'Theirs.']) {
      const server = serve({ skills: three() })
      const { context, page, errors } = await open(server)
      await page.goto(`${base}/hosting?edit=code-review`)
      await expect(words(page)).toHaveValue(/Do it/)
      server.elsewhere('code-review', { slug: 'reviews', content: server.find('code-review').content.replace('name: code-review', 'name: reviews').replace('Do it.', text) })
      await words(page).fill('# Mine\n')
      await press(page, 'Save and update public page').click()
      await expect(bar(page).getByRole('alert')).toContainText('This skill was changed somewhere else')
      await expect(title(page, 'reviews')).toBeVisible()
      await expect(page).toHaveURL(/\?edit=reviews$/)
      await expect(words(page)).toHaveValue('# Mine\n')
      expect(server.world.skills.map(s => s.slug).sort()).toEqual(['incident-writeup', 'release-notes', 'reviews'])
      expect(server.find('reviews').content).toContain(text)
      await expect(field(page, 'Name')).toHaveValue('reviews')
      await expect(page.locator('main')).not.toContainText('Renaming')
      await expect(bar(page).getByRole('alert')).toContainText('Saving over it puts your words on the public page and your machines.')
      await press(page, 'Save over it').click()
      await expect(bar(page)).toContainText('Published')
      expect(server.world.skills).toHaveLength(3)
      expect(server.find('reviews')).toMatchObject({ itemId: 'item-code-review', published: true, content: expect.stringContaining('# Mine') })
      expect(errors).toEqual([])
      await context.close()
    }
  }

  if (run('renamed elsewhere')) {
    const server = serve({ skills: three() })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=code-review`)
    await expect(words(page)).toHaveValue(/Do it/)
    server.elsewhere('code-review', { slug: 'reviews', content: server.find('code-review').content.replace('name: code-review', 'name: reviews') })
    await field(page, 'Name').fill('checks')
    await press(page, 'Rename and save').click()
    await expect(bar(page).getByRole('alert')).toContainText('Saving over it names it checks and puts your words on the public page and your machines.')
    await expect(field(page, 'Name')).toHaveValue('checks')
    await press(page, 'Save over it').click()
    await expect(title(page, 'checks')).toBeVisible()
    await expect(bar(page)).toContainText('Published')
    expect(server.world.skills).toHaveLength(3)
    expect(server.find('checks')).toMatchObject({ itemId: 'item-code-review', published: true })
    // A header the fields can't show takes the name over as well.
    await page.goto('about:blank')
    server.elsewhere('release-notes', { content: '---\nname: release-notes\ndescription: >\n  Two\n  lines.\n---\n\nDo it.\n' })
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(field(page, 'SKILL.md')).toHaveValue(/Two/)
    server.elsewhere('release-notes', { slug: 'notes', content: server.find('release-notes').content.replace('name: release-notes', 'name: notes') })
    await field(page, 'SKILL.md').fill('---\nname: release-notes\ndescription: >\n  Two\n  lines.\n---\n\nMine.\n')
    await press(page, 'Save draft').click()
    await expect(press(page, 'Save over it')).toBeVisible()
    await expect(field(page, 'SKILL.md')).toHaveValue('---\nname: notes\ndescription: >\n  Two\n  lines.\n---\n\nMine.\n')
    await expect(field(page, 'Name')).toHaveValue('notes')
    await press(page, 'Save over it').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.find('notes').content).toContain('Mine.')
    expect(server.world.skills).toHaveLength(3)
    expect(errors).toEqual([])
    await context.close()
  }

  // Switched on somewhere else, a draft shown as off sends no words to the machines until the person knows they go there.
  if (run('switched elsewhere')) {
    const on = (server, slug, status) => server.elsewhere(slug, { status, updatedAt: server.find(slug).updatedAt })
    const words1 = 'Saving over it puts your words on your machines.'
    let server = serve({ skills: three() })
    let { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(card(page)).toContainText('Saved in reet, not on your machines')
    on(server, 'release-notes', 'active')
    await words(page).fill('Half a sent')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toContainText(words1)
    await expect(machines(page)).toBeChecked()
    expect(server.find('release-notes').content).toContain('Do it.')
    // Off again here, it goes nowhere, and the bar no longer says that it does.
    await machines(page).click()
    await expect(card(page)).toContainText('Saved in reet, not on your machines')
    await expect(bar(page).getByRole('alert')).not.toContainText('your machines')
    on(server, 'release-notes', 'active')
    await press(page, 'Save over it').click()
    await expect(bar(page).getByRole('alert')).toContainText(words1)
    expect(server.find('release-notes').content).toContain('Do it.')
    await press(page, 'Save over it').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.find('release-notes')).toMatchObject({ status: 'active', content: expect.stringContaining('Half a sent') })
    // Switched off there while it is shown on here: nothing is refused, and the switch shows what is so.
    on(server, 'release-notes', 'archived')
    await words(page).fill('Half a sentence')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    await expect(machines(page)).not.toBeChecked()
    expect(server.find('release-notes')).toMatchObject({ status: 'archived', content: expect.stringContaining('Half a sentence') })
    // A new name goes, as it holds no words. The words after it do not.
    on(server, 'release-notes', 'active')
    await field(page, 'Name').fill('notes')
    await words(page).fill('Half')
    await press(page, 'Rename and save').click()
    await expect(bar(page).getByRole('alert')).toContainText(words1)
    await expect(title(page, 'notes')).toBeVisible()
    expect(server.find('notes').content).toContain('Half a sentence')
    expect(errors).toEqual([])
    await context.close()

    // Publish asks where it goes, and the answer holds for what happened meanwhile. Off: no words go to the machines unseen,
    // with a username claimed on the way or not. On: that is where the person sends them.
    for (const username of ['', 'sam']) for (const sends of [false, true]) {
      server = serve({ username, skills: three() });
      ({ context, page, errors } = await open(server))
      await page.goto(`${base}/hosting?edit=release-notes`)
      await words(page).fill('Half a sent')
      await press(page, 'Publish…').click()
      const { ask, as, on: goes, go } = inDialog(page, 'release-notes')
      on(server, 'release-notes', 'active')
      if (!username) await as.fill('sam')
      if (!sends) await goes.click()
      await go.click()
      await expect(ask).toHaveCount(0)
      if (sends) {
        await expect(bar(page)).toContainText('Published')
        expect(server.names()).toEqual([...(username ? [] : ['username']), 'save'])
        expect(server.find('release-notes')).toMatchObject({ published: true, status: 'active', content: expect.stringContaining('Half a sent') })
      } else {
        await expect(bar(page).getByRole('alert')).toContainText(words1)
        await expect(press(page, 'Save over it')).toBeVisible()
        expect(server.find('release-notes')).toMatchObject({ published: false, content: expect.stringContaining('Do it.') })
      }
      expect(errors).toEqual([])
      await context.close()
    }

    // The page's own switch is no change from somewhere else, nor is one whose answer was lost: that is on, and is shown on.
    server = serve({ skills: three(), answers: { status: n => (n === 2 ? LOST : n === 4 ? DOWN : undefined) } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    for (const text of ['One.', 'Two.']) {
      await machines(page).click()
      await expect(card(page)).toContainText('On all 3 machines')
      await words(page).fill(text)
      await press(page, 'Save draft').click()
      await expect(bar(page)).toContainText('Saved just now')
      expect(server.find('release-notes')).toMatchObject({ status: 'active', content: expect.stringContaining(text) })
      if (text === 'Two.') break
      await page.goto('about:blank')
      server.world.skills = three()
      await page.goto(`${base}/hosting?edit=release-notes`)
    }
    await machines(page).click()
    await expect(card(page)).toContainText('Saved in reet, not on your machines')
    // When the page can't tell, the next save asks, as it was told that the switch had failed.
    await machines(page).click()
    await expect(card(page)).toContainText('reet could not be reached, so this skill may or may not be on your machines. Try again to find out.')
    await words(page).fill('Three.')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toHaveText('Your last change did reach reet. Saving now puts your words on your machines.')
    await expect(machines(page)).toBeChecked()
    await expect(card(page)).toContainText('On all 3 machines')
    expect(server.find('release-notes').content).toContain('Two.')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.find('release-notes')).toMatchObject({ status: 'active', content: expect.stringContaining('Three.') })
    expect(errors).toEqual([])
    await context.close()
  }

  // Changed somewhere else since it was opened: the save is refused, the words stay, and saving over it is said and chosen.
  if (run('changed elsewhere')) {
    let server = serve({ skills: three() })
    let { context, page, errors } = await open(server)
    const theirs = md('release-notes', 'Theirs.', '# Theirs\n')
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(words(page)).toHaveValue(/Do it/)
    let other = server.elsewhere('release-notes', { content: theirs })
    await words(page).fill('# Mine\n')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toContainText('This skill was changed somewhere else since you opened it. Saving replaces that version.')
    await expect(bar(page).getByRole('button')).toHaveText(['Save over it'])
    await expect(words(page)).toHaveValue('# Mine\n')
    expect(server.find('release-notes').content).toBe(theirs)
    // The switch is only the switch: it saves nothing over the other version.
    await machines(page).click()
    await expect(card(page)).toContainText('On all 3 machines')
    expect(server.names()).toEqual(['save', 'status'])
    const back = page.locator('.page-heading').getByRole('link', { name: 'Write a skill', exact: true })
    const ask = page.getByRole('dialog', { name: 'Discard your changes?' })
    await back.click()
    await ask.getByRole('button', { name: 'Cancel' }).click()
    await press(page, 'Save over it').click()
    await expect(bar(page)).toContainText('Saved just now')
    await expect(bar(page).getByRole('button')).toHaveText(['Publish…'])
    expect(server.saves().map(s => s.updatedAt)).toEqual([expect.any(Number), other.updatedAt])
    expect(server.find('release-notes')).toMatchObject({ content: md('release-notes', 'release-notes does one job.', '# Mine\n'), status: 'active' })
    // Left instead, the list and the editor have the other version.
    other = server.elsewhere('release-notes', { content: theirs })
    await words(page).fill('# Mine again\n')
    await press(page, 'Save draft').click()
    await expect(press(page, 'Save over it')).toBeVisible()
    await back.click()
    await ask.getByRole('button', { name: 'Discard and continue' }).click()
    await rows(page).filter({ hasText: 'release-notes' }).click()
    await expect(words(page)).toHaveValue('# Theirs\n')
    expect(errors).toEqual([])
    await context.close()

    // Published and switched on meanwhile, it stays both. Taken down meanwhile, it stays down.
    server = serve({ skills: three() });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(words(page)).toHaveValue(/Do it/)
    server.elsewhere('release-notes', { published: true, status: 'active' })
    await words(page).fill('# Mine\n')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toContainText('Saving over it puts your words on the public page and your machines.')
    await expect(page.locator('.page-heading')).toContainText('Published')
    await expect(machines(page)).toBeChecked()
    await press(page, 'Save over it').click()
    await expect(bar(page)).toContainText('Published')
    expect(server.find('release-notes')).toMatchObject({ published: true, status: 'active', content: expect.stringContaining('# Mine') })
    server.elsewhere('release-notes', { published: false })
    await words(page).fill('# Mine too\n')
    await press(page, 'Save and update public page').click()
    await press(page, 'Save over it').click()
    await expect(bar(page).getByRole('button')).toHaveText(['Publish…'])
    expect(server.find('release-notes')).toMatchObject({ published: false, content: expect.stringContaining('# Mine too') })
    // The page's own Unpublish is no change from somewhere else.
    await page.goto('about:blank')
    await page.goto(`${base}/hosting?edit=code-review`)
    await words(page).fill('# Not for the public\n')
    await pick(page, 'code-review', 'Unpublish')
    await page.getByRole('dialog', { name: 'Unpublish code-review?' }).getByRole('button', { name: 'Unpublish' }).click()
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.find('code-review')).toMatchObject({ published: false, content: expect.stringContaining('# Not for the public') })
    // But it does not hide one.
    server.elsewhere('code-review', { published: true, content: md('code-review', 'Theirs.', '# Theirs\n') })
    await page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })))
    await expect(words(page)).toHaveValue('# Theirs\n')
    server.elsewhere('code-review', { content: md('code-review', 'Theirs.', '# Theirs too\n') })
    await pick(page, 'code-review', 'Unpublish')
    await page.getByRole('dialog', { name: 'Unpublish code-review?' }).getByRole('button', { name: 'Unpublish' }).click()
    await expect(page.locator('.page-heading')).toContainText('Draft')
    await words(page).fill('# Mine\n')
    await press(page, 'Save draft').click()
    await expect(press(page, 'Save over it')).toBeVisible()
    expect(server.find('code-review').content).toContain('# Theirs too')
    // Nor does one pressed in the list, for the editor opened after it.
    await page.goto('about:blank')
    await page.goto(`${base}/hosting`)
    await expect(rows(page)).toHaveCount(3)
    server.elsewhere('incident-writeup', { content: md('incident-writeup', 'Theirs.', '# Theirs\n') })
    await pick(page, 'incident-writeup', 'Unpublish')
    await page.getByRole('dialog', { name: 'Unpublish incident-writeup?' }).getByRole('button', { name: 'Unpublish' }).click()
    await expect(row(page, 'incident-writeup')).toContainText('Draft')
    await rows(page).filter({ hasText: 'incident-writeup' }).click()
    await words(page).fill('# Mine\n')
    await press(page, 'Save draft').click()
    await expect(press(page, 'Save over it')).toBeVisible()
    expect(server.find('incident-writeup').content).toContain('# Theirs')
    expect(errors).toEqual([])
    await context.close()

    // Back from the browser's page cache, it reads the skills again, unless words here are not saved: the save sees to those.
    let reads = 0
    server = serve({ skills: three(), answers: { read: () => { reads++ } } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(words(page)).toHaveValue(/Do it/)
    server.elsewhere('release-notes', { content: theirs })
    const restored = () => page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })))
    await restored()
    await expect(words(page)).toHaveValue('# Theirs\n')
    await words(page).fill('# Mine\n')
    server.elsewhere('release-notes', { content: theirs.replace('# Theirs', '# Theirs too') })
    await restored()
    await expect(words(page)).toHaveValue('# Mine\n')
    await press(page, 'Save draft').click()
    await expect(press(page, 'Save over it')).toBeVisible()
    expect(reads, 'the first, the one after coming back, and the refused save\'s').toBe(3)
    expect(errors).toEqual([])
    await context.close()

    // A page from before versions renames without one, so only the name tells.
    server = serve({ skills: three() });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(words(page)).toHaveValue(/Do it/)
    server.elsewhere('release-notes', { slug: 'ship-notes', updatedAt: server.find('release-notes').updatedAt })
    await page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })))
    await expect(row(page, 'ship-notes')).toBeVisible()
    await expect(page.getByRole('alert')).toContainText('That skill is not here any more. It may have been renamed or deleted.')
    expect(errors).toEqual([])
    await context.close()

    // A new skill never takes a name used since the page was read.
    server = serve();
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'release-notes', 'Mine.')
    await words(page).fill('# Mine\n')
    server.world.skills = [written('release-notes', { published: true, status: 'active' })]
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toContainText('You already have a skill with this name')
    await expect(field(page, 'Name')).toBeFocused()
    await expect(words(page)).toHaveValue('# Mine\n')
    expect(server.find('release-notes')).toMatchObject({ published: true, content: expect.stringContaining('Do it.') })
    await field(page, 'Name').fill('release-notes-2')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.world.skills).toHaveLength(2)
    expect(errors).toEqual([])
    await context.close()
  }

  // An answer that never came is not a change from somewhere else, and no dead end. When reet can be read, the page says at
  // once what became of the change.
  if (run('lost, then read')) {
    const server = serve({ skills: three(), answers: { save: n => (n < 4 ? LOST : undefined), publish: () => LOST, rename: () => LOST } })
    const { context, page, errors } = await open(server)
    const heading = page.locator('.page-heading')
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'tidy', 'Use it on Fridays.')
    await words(page).fill('Sweep.')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    await publish(page, 'tidy', { on: false })
    await expect(bar(page)).toContainText('Published')
    await expect(heading).toContainText('Anyone can read and install this.')
    await field(page, 'Name').fill('tidy-up')
    await words(page).fill('Sweep. Mop.')
    await press(page, 'Rename and save').click()
    await expect(title(page, 'tidy-up')).toBeVisible()
    await expect(bar(page)).toContainText('Published')
    await pick(page, 'tidy-up', 'Unpublish')
    await page.getByRole('dialog', { name: 'Unpublish tidy-up?' }).getByRole('button', { name: 'Unpublish' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Unpublished tidy-up.' })).toBeVisible()
    await expect(heading).toContainText('Only you can see this.')
    await words(page).fill('Sweep. Mop. Dust.')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.world.skills).toHaveLength(4)
    expect(server.find('tidy-up')).toMatchObject({ published: false, status: 'archived', content: expect.stringContaining('Sweep. Mop. Dust.') })
    expect(errors).toEqual([])
    await context.close()
  }

  // Each time more is typed before the next press, and reet can't be read in between.
  if (run('lost, then cut')) {
    // A save, then one that never arrived.
    const server = serve({ skills: three(), answers: { save: n => (n === 1 ? DOWN : n === 2 ? CUT : undefined) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    for (const text of ['One.', 'Two.', 'Three.']) {
      await words(page).fill(text)
      await press(page, 'Save draft').click()
      await expect(bar(page)).toContainText(text === 'Three.' ? 'Saved just now' : UNSURE)
    }
    expect(server.find('release-notes').content).toContain('Three.')
    // A text whose save failed once is no pass for that text coming back from somewhere else.
    server.elsewhere('release-notes', { content: md('release-notes', 'release-notes does one job.', 'Two.') })
    await words(page).fill('Four.')
    await press(page, 'Save draft').click()
    await expect(press(page, 'Save over it')).toBeVisible()
    expect(server.find('release-notes').content).toContain('Two.')
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('lost publish')) {
    // Publish. Its words are public by now, so a press on Save draft sends no others there without a word.
    const server = serve({ skills: three(), answers: { save: n => (n === 1 ? DOWN : undefined) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    const { ask } = await publish(page, 'release-notes', { on: false })
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('alert')).toHaveText('reet could not be reached, so this skill may or may not be published. Try again to find out.')
    // Nor does the page say that only the person can see it.
    await expect(page.locator('.page-heading')).toContainText('reet could not be reached, so this may or may not be public.')
    await expect(page.locator('.page-heading')).not.toContainText('Draft')
    await words(page).fill('More, half-written.')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toHaveText('Your last change did reach reet. Saving now puts your words on the public page.')
    await expect(page.locator('.page-heading')).toContainText('Anyone can read and install this.')
    expect(server.find('release-notes').content).toContain('Do it.')
    await press(page, 'Save and update public page').click()
    await expect(bar(page)).toContainText('Published')
    expect(server.find('release-notes')).toMatchObject({ published: true, content: expect.stringContaining('More, half-written.') })
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('lost unpublish')) {
    // Unpublish: it is a draft, and stays one.
    const server = serve({ skills: three(), answers: { publish: () => DOWN } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=code-review`)
    await pick(page, 'code-review', 'Unpublish')
    await page.getByRole('dialog', { name: 'Unpublish code-review?' }).getByRole('button', { name: 'Unpublish' }).click()
    await expect(page.getByRole('alert').filter({ hasText: 'reet could not be reached, so code-review may or may not still be published. Try again to find out.' })).toBeVisible()
    await expect(page.locator('.page-heading')).toContainText('reet could not be reached, so this may or may not be public.')
    await expect(page.locator('.page-heading')).not.toContainText('Published')
    await expect(bar(page)).not.toContainText('Published')
    await words(page).fill('More.')
    await expect(bar(page).getByRole('status')).toHaveText('Unsaved changes')
    await press(page, 'Save and update public page').click()
    await expect(bar(page)).toContainText('Saved just now')
    await expect(page.locator('.page-heading')).toContainText('Only you can see this.')
    expect(server.find('code-review')).toMatchObject({ published: false, content: expect.stringContaining('More.') })
    expect(errors).toEqual([])
    await context.close()
  }

  // The same with nothing more typed, for a new skill, and for a rename.
  if (run('lost answers')) {
    let server = serve({ skills: three(), answers: { save: n => (n === 1 || n === 3 ? DOWN : undefined) } })
    let { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await words(page).fill('One.')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toHaveText(UNSURE)
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    // Typing on before the next try changes nothing: what reet holds is this page's own.
    await words(page).fill('Two.')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toHaveText(UNSURE)
    await words(page).fill('Two. Three.')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.find('release-notes').content).toContain('Two. Three.')
    expect(errors).toEqual([])
    await context.close()

    // The first save of a new skill.
    server = serve({ answers: { save: n => (n === 1 ? DOWN : undefined) } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'tidy', 'Use it on Fridays.')
    await words(page).fill('Sweep.')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toHaveText(UNSURE)
    await words(page).fill('Sweep. Mop.')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.world.skills).toHaveLength(1)
    expect(server.find('tidy')).toMatchObject({ status: 'archived', content: expect.stringContaining('Sweep. Mop.') })
    expect(errors).toEqual([])
    await context.close()

    // A rename: the skill has its new name, and goes on under it. Then the same with a change from somewhere else on top.
    for (const changed of [false, true]) {
      server = serve({ skills: three(), answers: { rename: n => (n === 1 ? DOWN : undefined) } });
      ({ context, page, errors } = await open(server))
      await page.goto(`${base}/hosting?edit=release-notes`)
      await field(page, 'Name').fill('notes')
      await words(page).fill('# Mine\n')
      await press(page, 'Rename and save').click()
      await expect(bar(page).getByRole('alert')).toHaveText(UNSURE)
      if (changed) server.elsewhere('notes', { content: md('notes', 'Theirs.', '# Theirs\n') })
      await press(page, 'Rename and save').click()
      await expect(title(page, 'notes')).toBeVisible()
      if (changed) await press(page, 'Save over it').click()
      await expect(bar(page)).toContainText('Saved just now')
      await expect(page).toHaveURL(/\?edit=notes$/)
      expect(server.world.skills).toHaveLength(3)
      expect(server.find('notes')).toMatchObject({ itemId: 'item-release-notes', content: md('notes', 'release-notes does one job.', '# Mine\n') })
      expect(errors).toEqual([])
      await context.close()
    }

    // Given its old name back after such a rename, it is still the one skill.
    server = serve({ skills: three(), answers: { rename: n => (n === 1 ? DOWN : undefined) } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    await field(page, 'Name').fill('notes')
    await press(page, 'Rename and save').click()
    await expect(bar(page).getByRole('alert')).toHaveText(UNSURE)
    await field(page, 'Name').fill('release-notes')
    await words(page).fill('# Mine\n')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.world.skills).toHaveLength(3)
    expect(server.find('release-notes')).toMatchObject({ itemId: 'item-release-notes', content: expect.stringContaining('# Mine') })
    expect(errors).toEqual([])
    await context.close()

    // Signed out meanwhile, the words stay where they are and the page says how to go on.
    server = serve({ skills: three(), answers: { save: n => (n === 1 ? refuse('missing or wrong token', 401) : undefined) } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    await words(page).fill('# Mine\n')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toHaveText("You\'ve been signed out. Sign in again in another tab, then try again.")
    await expect(words(page)).toHaveValue('# Mine\n')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(errors).toEqual([])
    await context.close()
  }

  // A new name warns, moves the skill, then saves it. A name that is taken, or without the profile's prefix, is refused here.
  if (run('rename')) {
    const server = serve({ prefix: 'my-', skills: [written('my-review', { published: true, status: 'active' }), written('old-notes'), written('my-taken')], answers: { save: n => (n === 1 ? refuse("reet can\'t reach its disk.", 500) : undefined) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=my-review`)
    await expect(field(page, 'Name')).toHaveValue('review')
    await field(page, 'Name').fill('Code Review')
    await expect(field(page, 'Name')).toHaveValue('code-review')
    await expect(page.locator('main')).toContainText('Renaming my-review to my-code-review changes its public URL and install command. Your library, lists and tags move with it.')
    await words(page).fill('# Reviewed\n')
    await press(page, 'Rename and save').click()
    await expect(bar(page).getByRole('alert')).toHaveText("The new name is saved, but not your other changes. reet can't reach its disk.")
    // The name has moved even so, and the next save is of the skill under it.
    await expect(page).toHaveURL(/\?edit=my-code-review$/)
    await press(page, 'Save and update public page').click()
    await expect(bar(page)).toContainText('Published')
    expect(server.names()).toEqual(['rename', 'save', 'save'])
    expect(server.saves()[1]).toMatchObject({ slug: 'my-code-review', published: true })
    expect(server.saves()[1].content).toContain('name: my-code-review')
    await expect(title(page, 'my-code-review')).toBeVisible()

    await page.goto(`${base}/hosting?edit=old-notes`)
    await expect(page.locator('main')).toContainText('This skill predates your my- prefix.')
    await page.getByRole('button', { name: 'Add prefix' }).click()
    await expect(page.locator('main')).toContainText('Renaming old-notes to my-old-notes')
    await field(page, 'Name').fill('review-2')
    await pick(page, 'old-notes', 'Edit as plain SKILL.md')
    await expect(field(page, 'SKILL.md')).toHaveValue(/name: my-review-2/)
    await page.goto('about:blank')
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'taken', 'Again.')
    await words(page).fill('Words.')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toContainText('You already have a skill with this name')
    expect(server.names()).toEqual(['rename', 'save', 'save'])
    expect(errors).toEqual([])
    await context.close()
  }

  // Publishing asks once: what it does, where it goes, and the username when there is none. Everything the person wrote, and
  // where they were, stays when they leave it.
  if (run('publish')) {
    const server = serve({ username: '' })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'release-notes', 'Use when a version ships.')
    await words(page).fill('# Notes\n')
    await tab(page, 'Files').click()
    await drop(page, [['template.md', 'x']])
    await press(page, 'Publish…').click()
    const { ask, as, on, go } = inDialog(page, 'release-notes')
    await expect(as).toBeFocused()
    await expect(as).toHaveValue('')
    await expect(as).toHaveAccessibleDescription("You choose this once. It can't be changed later, so shared install links always lead to you.")
    const at = new URL(base).host
    await expect(ask.locator('code')).toHaveText(`${at}/your-username/release-notes`)
    await expect(ask).toContainText('Anyone can read and install the instructions and 1 file.')
    await expect(ask).toContainText('You can unpublish it at any time.')
    await expect(on).toBeChecked()
    await expect(on).toHaveAccessibleDescription('Install it on machines using Existing sync')
    // Left by the button, by Escape and by ✕: nothing is sent, and the focus is back where it was.
    for (const leave of [() => ask.getByRole('button', { name: 'Keep as a draft' }).click(), () => page.keyboard.press('Escape'), () => ask.getByRole('button', { name: /^Close/ }).click()]) {
      await as.fill('sam')
      await expect(ask.locator('code')).toHaveText(`${at}/sam/release-notes`)
      await leave()
      await expect(ask).toHaveCount(0)
      await expect(press(page, 'Publish…')).toBeFocused()
      await expect(bar(page)).toContainText('Unsaved changes')
      await page.keyboard.press('Enter')
      await expect(as).toBeFocused()
      await expect(as).toHaveValue('')
    }
    expect(server.sent).toEqual([])
    // By the keyboard, and one request makes the skill: public, and on the machines, as its switch says.
    await page.keyboard.type('sam')
    await page.keyboard.press('Enter')
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    await expect(bar(page)).toBeFocused()
    expect(server.names()).toEqual(['username', 'save'])
    expect(server.saves()[0]).toMatchObject({ slug: 'release-notes', published: true, status: 'active', files: { 'template.md': expect.any(String) }, content: expect.stringContaining('# Notes') })
    await expect(page.locator('.page-heading')).toContainText('Anyone can read and install this.')
    await expect(machines(page)).toBeChecked()
    // The list says as whom.
    await page.locator('.page-heading').getByRole('link', { name: 'Write a skill', exact: true }).click()
    await expect(page.getByText('Publishing as sam', { exact: true })).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
  }

  // With a username there is nothing to type, and Publish has no focus of its own: Enter pressed twice publishes nothing.
  if (run('publish')) {
    const gate = hold(), server = serve({ skills: three(), answers: { save: () => gate.until } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'tidy', 'Use it on Fridays.')
    await words(page).fill('Sweep.')
    await press(page, 'Publish…').focus()
    await page.keyboard.press('Enter')
    const { ask, as, on, go } = inDialog(page, 'tidy')
    await expect(ask).toContainText('/sam/tidy')
    await expect(ask).toContainText('Anyone can read and install the instructions.')
    await expect(as).toHaveCount(0)
    await page.keyboard.press('Enter')
    await expect(ask).toHaveCount(0)
    expect(server.sent).toEqual([])
    // Pressed twice it is sent once. The dialog stays until the answer is in, and can't be left meanwhile.
    await press(page, 'Publish…').click()
    await on.click()
    await go.dblclick()
    await expect(go).toHaveCount(0)
    await expect(ask.getByRole('button', { name: 'Publishing…' })).toHaveAttribute('aria-busy', 'true')
    await page.keyboard.press('Escape')
    await page.keyboard.press('Escape')
    await expect(ask).toBeVisible()
    gate.release()
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    expect(server.names()).toEqual(['save'])
    expect(server.saves()[0]).toMatchObject({ published: true, status: 'archived' })
    await expect(machines(page)).not.toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }

  // A name that can't be had is said beside the field, and nothing is published.
  if (run('username')) {
    let server = serve({ username: '', skills: three().map(s => ({ ...s, published: false })) })
    let { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await press(page, 'Publish…').click()
    let { ask, as, go } = inDialog(page, 'release-notes')
    for (const [name, says] of [['', 'Choose a username to publish with.'], ['Two words', 'Use lowercase letters, numbers and single hyphens, up to 64 characters.'], ['docs', "That username can't be used. Choose another."], ['taken', 'That username is taken. Choose another.']]) {
      await as.fill(name)
      await go.click()
      await expect(ask.getByRole('alert')).toHaveText(says)
      await expect(as).toHaveAttribute('aria-invalid', 'true')
      await expect(as).toHaveAccessibleDescription(new RegExp(says.replace('.', '\\.')))
      await expect(as).toBeFocused()
      await expect(as).toHaveValue(name)
    }
    expect(server.names()).toEqual(['username', 'username'])
    // The capital a phone writes is not a reason to refuse one.
    await as.fill(' Sam ')
    await expect(ask.locator('code')).toContainText('/sam/release-notes')
    await go.click()
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    expect(server.world.username).toBe('sam')
    expect(errors).toEqual([])
    await context.close()

    // The answer to the claim was lost, but the name was taken by it: publishing goes on.
    server = serve({ username: '', skills: three(), answers: { username: () => LOST } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`);
    ({ ask } = await publish(page, 'release-notes', { as: 'sam' }))
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    expect(server.names()).toEqual(['username', 'save', 'status'])
    expect(errors).toEqual([])
    await context.close()

    // It never arrived: the reason, and the name is still to be chosen.
    server = serve({ username: '', skills: three(), answers: { username: n => (n === 1 ? refuse('Bad gateway', 502) : undefined) } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`);
    ({ ask, as, go } = await publish(page, 'release-notes', { as: 'sam' }))
    await expect(ask.getByRole('alert')).toHaveText('Your username is not set: Bad gateway')
    await go.click()
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    expect(server.names()).toEqual(['username', 'username', 'save', 'status'])
    expect(errors).toEqual([])
    await context.close()

    // reet can't be read either, so nobody knows. Another name is then refused, and the one that was taken is shown: the address
    // is not the one agreed to, so Publish is pressed again.
    server = serve({ username: '', skills: three(), answers: { username: n => (n === 1 ? DOWN : undefined) } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`);
    ({ ask, as, go } = await publish(page, 'release-notes', { as: 'sam' }))
    await expect(ask.getByRole('alert')).toHaveText('reet could not be reached, so sam may or may not be your username now. Try again to find out.')
    await as.fill('samuel')
    await go.click()
    await expect(ask.getByRole('alert')).toHaveText('Your username is sam already, and it can\'t be changed. Press Publish to go on with it.')
    await expect(as).toHaveCount(0)
    await expect(go).toBeFocused()
    await expect(ask.locator('code')).toContainText('/sam/release-notes')
    expect(server.saves()).toEqual([])
    await go.click()
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    expect(server.names()).toEqual(['username', 'username', 'save', 'status'])
    expect(errors).toEqual([])
    await context.close()
  }

  // reet can't be read after a refusal: what the refusal itself says is still known.
  if (run('username refused')) {
    let unread = false
    const server = serve({ username: '', skills: three(), answers: { read: () => (unread ? refuse('Bad gateway', 502) : undefined) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(words(page)).toHaveValue(/Do it/)
    unread = true
    const { ask, as, go } = await publish(page, 'release-notes', { as: 'taken' })
    await expect(ask.getByRole('alert')).toHaveText('That username is taken. Choose another.')
    server.world.username = 'sam'
    await as.fill('samuel')
    await go.click()
    await expect(ask.getByRole('alert')).toHaveText('You have a username already, but reet could not be reached to show it. Try again.')
    unread = false
    await go.click()
    await expect(ask.getByRole('alert')).toHaveText("Your username is sam already, and it can't be changed. Press Publish to go on with it.")
    expect(server.saves()).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  // A username claimed here and then a refusal: the dialog keeps the name, says so, and the next press only publishes.
  if (run('claimed, then refused')) {
    let server = serve({ username: '', skills: three(), answers: { save: n => (n === 1 ? refuse("reet can't reach its disk.", 500) : n === 2 ? DOWN : undefined) } })
    let { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    let { ask, as, go } = await publish(page, 'release-notes', { as: 'sam', on: false })
    await expect(ask.getByRole('alert')).toHaveText("Your username is sam now. This skill was not published: reet can't reach its disk.")
    await expect(as).toHaveCount(0)
    await expect(go).toBeFocused()
    await expect(ask.locator('code')).toContainText('/sam/release-notes')
    await go.click()
    await expect(ask.getByRole('alert')).toHaveText('Your username is sam now. reet could not be reached, so this skill may or may not be published. Try again to find out.')
    await go.click()
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    expect(server.names()).toEqual(['username', 'save', 'save', 'save'])
    expect(errors).toEqual([])
    await context.close()

    // Changed somewhere else while it was open, it closes: the page says so before anything can be pressed again.
    server = serve({ username: '', skills: three() });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    await words(page).fill('Mine.')
    await press(page, 'Publish…').click();
    ({ ask, as, go } = inDialog(page, 'release-notes'))
    server.elsewhere('release-notes', { content: md('release-notes', 'Theirs.', 'Theirs.') })
    await as.fill('sam')
    await go.click()
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('alert')).toContainText('This skill was changed somewhere else')
    await expect(words(page)).toHaveValue('Mine.')
    expect(server.find('release-notes')).toMatchObject({ published: false, content: expect.stringContaining('Theirs.') })
    expect(errors).toEqual([])
    await context.close()

    // Without a claim every refusal is the page's to say. Publish… has the focus again.
    server = serve({ skills: three(), answers: { save: n => (n === 1 ? refuse("reet can't reach its disk.", 500) : undefined) } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`);
    ({ ask } = await publish(page, 'release-notes'))
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('alert')).toHaveText("This skill was not published: reet can't reach its disk.")
    await expect(press(page, 'Publish…')).toBeFocused()
    expect(server.names()).toEqual(['save'])
    expect(errors).toEqual([])
    await context.close()

    // The name was taken by another skill meanwhile: the dialog closes on the field to change.
    server = serve({ skills: three() });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'tidy', 'Use it on Fridays.')
    await words(page).fill('Sweep.')
    server.world.skills.push(written('tidy'));
    ({ ask } = await publish(page, 'tidy'))
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('alert')).toContainText('You already have a skill with this name')
    await expect(field(page, 'Name')).toBeFocused()
    expect(errors).toEqual([])
    await context.close()
  }

  // Where it goes is the switch's answer: a save for the words, and a change of its own only when the save can't make it.
  if (run('publish to machines')) {
    const draft = (over = {}) => [written('release-notes', { description: 'Drafts release notes.', ...over })]
    const cases = [
      // Off, never published: on by itself, and one change after the words.
      [draft(), true, true, ['save', 'status'], 'active'],
      [draft(), true, false, ['save'], 'archived'],
      [draft({ status: 'active' }), true, true, ['save'], 'active'],
      // Off the machines first, so the words never get there.
      [draft({ status: 'active' }), true, false, ['status', 'save'], 'archived'],
    ]
    for (const [skills, starts, on, sent, status] of cases) {
      const server = serve({ skills })
      const { context, page, errors } = await open(server)
      await page.goto(`${base}/hosting?edit=release-notes`)
      await expect(card(page)).toContainText(skills[0].status === 'active' ? 'On all 3 machines' : 'Saved in reet, not on your machines')
      await words(page).fill('More.')
      await press(page, 'Publish…').click()
      const { ask, on: goes, go } = inDialog(page, 'release-notes')
      await expect(goes).toBeChecked({ checked: starts })
      if (on !== starts) await goes.click()
      await go.click()
      await expect(ask).toHaveCount(0)
      await expect(bar(page).getByRole('status')).toHaveText('Published')
      await expect(machines(page)).toBeChecked({ checked: status === 'active' })
      expect(server.names()).toEqual(sent)
      expect(server.find('release-notes')).toMatchObject({ published: true, status, content: expect.stringContaining('More.') })
      // Published once before, the switch shows how it is now.
      await pick(page, 'release-notes', 'Unpublish')
      await page.getByRole('dialog', { name: 'Unpublish release-notes?' }).getByRole('button', { name: 'Unpublish' }).click()
      await expect(bar(page)).toContainText('Saved')
      for (const fresh of [false, true]) {
        if (fresh) { await page.reload(); await expect(card(page)).toContainText(status === 'active' ? 'On all 3 machines' : 'Saved in reet') }
        await press(page, 'Publish…').click()
        await expect(goes).toBeChecked({ checked: status === 'active' })
        await page.keyboard.press('Escape')
      }
      expect(errors).toEqual([])
      await context.close()
    }

    // Published, and the machines were not told: both are said, and the switch does the rest.
    let server = serve({ skills: draft(), answers: { status: n => (n === 1 ? refuse("reet can't reach its disk.", 500) : n === 3 ? DOWN : undefined) } })
    let { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await publish(page, 'release-notes')
    await expect(dialog(page, 'release-notes')).toHaveCount(0)
    await expect(bar(page).getByRole('alert')).toHaveText("Published. It could not be put on your machines: reet can't reach its disk.")
    await expect(bar(page).getByRole('link', { name: 'View public page' })).toBeVisible()
    await expect(machines(page)).not.toBeChecked()
    await machines(page).click()
    await expect(card(page)).toContainText('On all 3 machines')
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    // The same when nobody knows whether they were.
    server.world.skills = draft()
    await page.goto('about:blank')
    await page.goto(`${base}/hosting?edit=release-notes`)
    await publish(page, 'release-notes', { on: true })
    await expect(bar(page).getByRole('alert')).toHaveText('Published. reet could not be reached, so it may or may not be on your machines.')
    expect(errors).toEqual([])
    await context.close()

    // Public before, off now, and switched on in the dialog: until the machines are told it shows that answer.
    const gate = hold()
    server = serve({ skills: draft(), before: ['release-notes'], answers: { status: () => gate.until } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(card(page)).toContainText('Saved in reet, not on your machines')
    const { ask, on } = await publish(page, 'release-notes', { on: true })
    await expect.poll(() => server.names()).toEqual(['save', 'status'])
    await settled(page)
    await expect(ask.getByRole('button', { name: 'Publishing…' })).toBeVisible()
    await expect(on).toBeChecked()
    await expect(ask).toContainText('Install it on machines using Existing sync')
    gate.release()
    await expect(ask).toHaveCount(0)
    await expect(card(page)).toContainText('On all 3 machines')
    expect(server.find('release-notes')).toMatchObject({ published: true, status: 'active' })
    expect(errors).toEqual([])
    await context.close()

    // It could not be taken off first, so nothing is published.
    server = serve({ skills: draft({ status: 'active' }), answers: { status: () => refuse("reet can't reach its disk.", 500) } });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=release-notes`)
    await publish(page, 'release-notes', { on: false })
    await expect(bar(page).getByRole('alert')).toHaveText("This skill was not published, as it could not be taken off your machines: reet can't reach its disk.")
    expect(server.names()).toEqual(['status'])
    expect(server.find('release-notes')).toMatchObject({ published: false, status: 'active' })
    expect(errors).toEqual([])
    await context.close()
  }

  // How the dialog's switch starts, when reet can't say whether this is the first publish: as the skill is now.
  const off = [written('release-notes', { description: 'Drafts release notes.' })]
  if (run('switch starts')) {
    for (const late of [false, true]) {
      const gate = hold(), server = serve({ skills: off, before: ['release-notes'], answers: { machines: () => (late ? gate.until : refuse('Bad gateway', 502)) } })
      const { context, page, errors } = await open(server)
      await page.goto(`${base}/hosting?edit=release-notes`)
      await press(page, 'Publish…').click()
      const { ask, on, go } = inDialog(page, 'release-notes')
      await expect(on).not.toBeChecked()
      gate.release()
      await settled(page)
      await expect(on).not.toBeChecked()
      await go.click()
      await expect(ask).toHaveCount(0)
      await expect(bar(page).getByRole('status')).toHaveText('Published')
      expect(server.names()).toEqual(['save'])
      expect(server.find('release-notes')).toMatchObject({ published: true, status: 'archived' })
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Turned off, and refused: it is off the next time, however the dialog was left in between. The page's own switch is a later
  // answer than that one.
  if (run('answer kept')) {
    const server = serve({ skills: off, answers: { save: n => (n === 1 ? refuse("reet can't reach its disk.", 500) : undefined) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(card(page)).toContainText('Saved in reet')
    const { ask, on, go } = await publish(page, 'release-notes', { on: false })
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('alert')).toContainText('was not published')
    await press(page, 'Publish…').click()
    await expect(on).not.toBeChecked()
    await page.keyboard.press('Escape')
    await press(page, 'Publish…').click()
    await expect(on).not.toBeChecked()
    await page.keyboard.press('Escape')
    await machines(page).click()
    await expect(card(page)).toContainText('On all 3 machines')
    await press(page, 'Publish…').click()
    await expect(on).toBeChecked()
    await on.click()
    await go.click()
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    expect(server.find('release-notes')).toMatchObject({ published: true, status: 'archived' })
    // Once it went through, the answer is the skill's own state again.
    await machines(page).click()
    await expect(card(page)).toContainText('On all 3 machines')
    await pick(page, 'release-notes', 'Unpublish')
    await page.getByRole('dialog', { name: 'Unpublish release-notes?' }).getByRole('button', { name: 'Unpublish' }).click()
    await press(page, 'Publish…').click()
    await expect(on).toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }

  // The publish was lost, and a later save finds that it went through: the answer is used up then too.
  if (run('answer used, learnt later')) {
    const server = serve({ skills: off, answers: { save: n => (n === 1 ? DOWN : undefined) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(card(page)).toContainText('Saved in reet')
    const { ask, on } = await publish(page, 'release-notes', { on: false })
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('alert')).toContainText('may or may not be published')
    await words(page).fill('Mine.')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Your last change did reach reet. Saving now puts your words on the public page.')
    await press(page, 'Save and update public page').click()
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    await pick(page, 'release-notes', 'Unpublish')
    await page.getByRole('dialog', { name: 'Unpublish release-notes?' }).getByRole('button', { name: 'Unpublish' }).click()
    await expect(bar(page)).toContainText('Saved')
    server.elsewhere('release-notes', { status: 'active' })
    await words(page).fill('Mine too.')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toContainText('This skill was changed somewhere else')
    await press(page, 'Save over it').click()
    await expect(bar(page)).toContainText('Saved just now')
    await expect(machines(page)).toBeChecked()
    await press(page, 'Publish…').click()
    await expect(on).toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }

  // Published here, and the machines can't be read after that: the row is the one from before, which says that there was none.
  if (run('row from before')) {
    let unread = false
    const server = serve({ skills: off, answers: { machines: () => (unread ? refuse('Bad gateway', 502) : undefined) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(card(page)).toContainText('Saved in reet')
    unread = true
    const { on } = await publish(page, 'release-notes', { on: false })
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    await pick(page, 'release-notes', 'Unpublish')
    await page.getByRole('dialog', { name: 'Unpublish release-notes?' }).getByRole('button', { name: 'Unpublish' }).click()
    await press(page, 'Publish…').click()
    await expect(on).not.toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }

  // Deleted somewhere else while it was on: it is on no machine, so there is nothing to take off, and the words are kept.
  if (run('gone, switch off')) {
    const server = serve({ skills: [written('release-notes', { status: 'active' })] })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(card(page)).toContainText('On all 3 machines')
    await words(page).fill('Mine.')
    server.world.skills = []
    const { ask } = await publish(page, 'release-notes', { on: false })
    await expect(ask).toHaveCount(0)
    await expect(bar(page)).toContainText('This skill had been deleted somewhere else, so it was saved again as a draft.')
    expect(server.find('release-notes')).toMatchObject({ published: false, status: 'archived', content: expect.stringContaining('Mine.') })
    await expect(machines(page)).not.toBeChecked()
    // The next try publishes it.
    await publish(page, 'release-notes', { on: false })
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    expect(server.find('release-notes')).toMatchObject({ published: true, status: 'archived' })
    expect(errors).toEqual([])
    await context.close()
  }

  // Taken off the machines for a publish that was then refused: the page says so, however it was refused.
  if (run('off, then refused')) {
    const on = () => [written('release-notes', { status: 'active' })]
    for (const [answer, says] of [
      [() => refuse("reet can't reach its disk.", 500), "It was not published: reet can't reach its disk."],
      [() => DOWN, 'reet could not be reached, so it may or may not be published. Try again to find out.'],
      [null, 'It was changed somewhere else since you opened it.'],
    ]) {
      const server = serve({ skills: on(), answers: { save: n => (n === 1 ? answer?.() : undefined) } })
      const { context, page, errors } = await open(server)
      await page.goto(`${base}/hosting?edit=release-notes`)
      await expect(card(page)).toContainText('On all 3 machines')
      await words(page).fill('Mine.')
      if (!answer) server.elsewhere('release-notes', { content: md('release-notes', 'Theirs.', 'Theirs.') })
      await publish(page, 'release-notes', { on: false })
      await expect(bar(page).getByRole('alert')).toContainText(`This skill is off your machines now. ${says}`)
      await expect(card(page)).toContainText('Saved in reet, not on your machines')
      // On again by the page's own switch, it says nothing of the kind.
      if (!answer) {
        await machines(page).click()
        await expect(machines(page)).toBeChecked()
        await expect(bar(page).getByRole('alert')).toHaveText(/^This skill was changed somewhere else/)
      }
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // The username was chosen and the skill published in another tab: this page learns both at once, and links to no other host.
  if (run('published elsewhere')) {
    const server = serve({ username: '', skills: [written('release-notes')] })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await words(page).fill('Mine.')
    server.world.username = 'sam'
    server.elsewhere('release-notes', { published: true })
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toContainText('This skill was changed somewhere else')
    await page.getByRole('button', { name: 'More for release-notes', exact: true }).click()
    await expect(page.getByRole('menuitem', { name: 'View public page' })).toHaveAttribute('href', '/sam/release-notes')
    expect(errors).toEqual([])
    await context.close()
  }

  // The first save was lost, and another tab switched the skill on. Save draft here saves words, and moves nothing.
  if (run('saved, switched on elsewhere')) {
    const server = serve({ answers: { save: n => (n === 1 ? DOWN : undefined) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'tidy', 'Use it on Fridays.')
    await words(page).fill('Sweep.')
    await press(page, 'Save draft').click()
    await expect(bar(page).getByRole('alert')).toHaveText(UNSURE)
    server.world.skills = server.world.skills.map(s => ({ ...s, status: 'active' }))
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    await expect(machines(page)).toBeChecked()
    expect(server.names()).toEqual(['save', 'save'])
    expect(server.find('tidy')).toMatchObject({ status: 'active' })
    expect(errors).toEqual([])
    await context.close()
  }

  // A press on the switch is never dropped without a word. The first save of a new skill was lost, and reet has it, off.
  if (run('lost, then switched on')) {
    for (const by of ['switch', 'save']) {
      const server = serve({ answers: { save: n => (n === 1 ? DOWN : undefined), status: n => (by === 'save' && n === 1 ? refuse("reet can't reach its disk.", 500) : undefined) } })
      const { context, page, errors } = await open(server)
      await page.goto(`${base}/hosting?new`)
      await fill(page, 'tidy', 'Use it on Fridays.')
      await words(page).fill('Sweep.')
      await press(page, 'Save draft').click()
      await expect(bar(page).getByRole('alert')).toHaveText(UNSURE)
      if (by === 'save') {
        // Pressed while there was something missing, it counts from the next save on.
        await when(page).fill('')
        await machines(page).click()
        await when(page).fill('Use it on Fridays.')
        await press(page, 'Save draft').click()
        await expect(bar(page).getByRole('alert')).toHaveText("Saved. It could not be put on your machines: reet can't reach its disk.")
        await expect(machines(page)).not.toBeChecked()
      }
      await machines(page).click()
      await expect(card(page)).toContainText('On all 3 machines')
      await expect(bar(page)).toContainText('Saved')
      expect(server.find('tidy')).toMatchObject({ status: 'active', published: false })
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // The same the other way. The save that was lost had it on, and reet has it so: it comes off, and before it has any new words.
  if (run('lost, then switched off')) {
    for (const [how, sent] of [['after', ['save', 'save', 'status']], ['during', ['save', 'save', 'status']], ['new words', ['save', 'save', 'status', 'save']], ['refused', ['save', 'save', 'status']]]) {
      const gate = hold(), coming = hold(), had = []
      const server = serve({ answers: {
        save: n => { had.push(server.find('tidy')?.status); return n === 1 ? gate.until.then(() => DOWN) : undefined },
        status: () => (how === 'refused' ? refuse("reet can't reach its disk.", 500) : coming.until),
      } })
      const { context, page, errors } = await open(server)
      await page.goto(`${base}/hosting?new`)
      await machines(page).click()
      await expect(machines(page)).toBeChecked()
      await fill(page, 'tidy', 'Use it on Fridays.')
      await words(page).fill('Sweep.')
      await press(page, 'Save draft').click()
      if (how === 'during') await machines(page).click()
      gate.release()
      await expect(bar(page).getByRole('alert')).toHaveText(UNSURE)
      if (how !== 'during') await machines(page).click()
      await expect(machines(page)).not.toBeChecked()
      const more = how === 'new words' || how === 'refused'
      if (more) await words(page).fill('Mop.')
      await press(page, 'Save draft').click()
      // Nothing says that the words go on the machines while it is coming off them.
      if (how !== 'refused') await expect(card(page)).toContainText('Coming off your machines…')
      if (how === 'new words') await expect(bar(page)).toContainText('Unsaved changes')
      coming.release()
      if (how === 'refused') {
        await expect(card(page)).toContainText("Not switched off: reet can't reach its disk.")
        await expect(bar(page)).toContainText('Your last change did reach reet. Saving now puts your words on your machines.')
      } else {
        await expect(bar(page)).toContainText('Saved just now')
        await expect(card(page)).toContainText('Saved in reet, not on your machines')
      }
      await expect(machines(page)).toBeChecked({ checked: how === 'refused' })
      expect(server.names(), how).toEqual(sent)
      expect(had.slice(2), how).toEqual(how === 'new words' ? ['archived'] : [])
      expect(server.find('tidy'), how).toMatchObject({ status: how === 'refused' ? 'active' : 'archived', content: expect.stringContaining(how === 'new words' ? 'Mop.' : 'Sweep.') })
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Switched off during the save that finds the skill the lost one made, and then stops: one change, and no new word gets there.
  if (run('lost, then switched off')) {
    for (const [lost, sent, says] of [
      ['save', ['save', 'save', 'save', 'status'], "reet can't reach its disk."],
      ['publish', ['save', 'save', 'status'], 'Your last change did reach reet. Saving now puts your words on the public page.'],
    ]) {
      const gate = hold(), had = []
      const server = serve({ answers: { save: n => { had.push(server.find('tidy')?.status); return n === 1 ? DOWN : n === 2 ? gate.until : n === 3 && lost === 'save' ? refuse("reet can't reach its disk.", 500) : undefined } } })
      const { context, page, errors } = await open(server)
      await page.goto(`${base}/hosting?new`)
      await machines(page).click()
      await fill(page, 'tidy', 'Use it on Fridays.')
      await words(page).fill('Sweep.')
      if (lost === 'save') await press(page, 'Save draft').click()
      else await publish(page, 'tidy', { on: true })
      await expect(bar(page).getByRole('alert')).toContainText('reet could not be reached')
      await words(page).fill('Mop.')
      await press(page, 'Save draft').click()
      await expect(bar(page)).toContainText('Saving…')
      await machines(page).click()
      gate.release()
      await expect(card(page)).toContainText('Saved in reet, not on your machines')
      await expect(machines(page)).not.toBeChecked()
      await expect(machines(page)).toHaveAttribute('aria-busy', 'false')
      await expect(bar(page).getByRole('alert')).toContainText(says)
      await settled(page)
      expect(server.names(), lost).toEqual(sent)
      await press(page, lost === 'save' ? 'Save draft' : 'Save and update public page').click()
      await expect(bar(page)).toContainText(lost === 'save' ? 'Saved just now' : 'Published')
      expect(server.names(), lost).toEqual([...sent, 'save'])
      expect(had.at(-1), lost).toBe('archived')
      expect(server.find('tidy'), lost).toMatchObject({ status: 'archived', published: lost === 'publish', content: expect.stringContaining('Mop.') })
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Switched off during a save that is then refused: it comes off all the same.
  if (run('switched off, save refused')) {
    const gate = hold()
    const server = serve({ skills: [written('release-notes', { status: 'active' })], answers: { save: () => gate.until.then(() => refuse("reet can't reach its disk.", 500)) } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(card(page)).toContainText('On all 3 machines')
    await words(page).fill('Mine.')
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saving…')
    await machines(page).click()
    gate.release()
    await expect(bar(page).getByRole('alert')).toContainText("reet can't reach its disk.")
    await expect(card(page)).toContainText('Saved in reet, not on your machines')
    await expect(machines(page)).not.toBeChecked()
    expect(server.names()).toEqual(['save', 'status'])
    expect(server.find('release-notes')).toMatchObject({ status: 'archived' })
    expect(errors).toEqual([])
    await context.close()
  }

  // Deleting: an answer that was lost is looked up, and what nobody knows is not said as a fact.
  if (run('lost delete')) {
    for (const lost of [LOST, DOWN]) {
      const server = serve({ skills: three(), answers: { delete: n => (n === 1 ? lost : undefined) } })
      const { context, page, errors } = await open(server)
      await page.goto(`${base}/hosting?edit=release-notes`)
      const remove = async () => { await pick(page, 'release-notes', 'Delete skill'); await page.getByRole('dialog', { name: 'Delete release-notes?' }).getByRole('button', { name: 'Delete skill' }).click() }
      await remove()
      if (lost === DOWN) {
        await expect(page.getByRole('alert').filter({ hasText: 'reet could not be reached, so release-notes may or may not be deleted. Try again to find out.' })).toBeVisible()
        await remove()
      }
      await expect(page.getByRole('status').filter({ hasText: 'Deleted release-notes.' })).toBeVisible()
      await expect(rows(page)).toHaveCount(2)
      expect(errors).toEqual([])
      await context.close()
    }
    // On the way back to the list it is read again, once something was left open.
    const server = serve({ skills: three(), answers: { publish: () => DOWN } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=code-review`)
    await pick(page, 'code-review', 'Unpublish')
    await page.getByRole('dialog', { name: 'Unpublish code-review?' }).getByRole('button', { name: 'Unpublish' }).click()
    await expect(page.locator('.page-heading')).toContainText('may or may not be public')
    await page.locator('.page-heading').getByRole('link', { name: 'Write a skill', exact: true }).click()
    await expect(row(page, 'code-review')).toContainText('Draft')
    expect(errors).toEqual([])
    await context.close()
  }

  // The prefix is set on another page, which opens beside this one. Back here, the new one is used for a skill not saved yet.
  if (run('prefix')) {
    const server = serve({ prefix: 'reet-', skills: [written('reet-notes'), written('old')] })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'tidy', 'Use it on Fridays.')
    await words(page).fill('Sweep.')
    const change = page.getByRole('link', { name: 'Change it' })
    await expect(change).toHaveAccessibleDescription('Opens your profile in a new tab')
    const [profile] = await Promise.all([context.waitForEvent('page'), change.click()])
    expect(new URL(profile.url()).pathname).toBe('/account/profile')
    await profile.close()
    await expect(words(page)).toHaveValue('Sweep.')
    server.world.prefix = 'team-'
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
    await expect(page.locator('.prefix')).toHaveText('team-')
    await expect(field(page, 'Name')).toHaveValue('tidy')
    await press(page, 'Save draft').click()
    await expect(title(page, 'team-tidy')).toBeVisible()
    expect(server.saves()[0]).toMatchObject({ slug: 'team-tidy', content: expect.stringContaining('name: team-tidy') })
    // None to change where there is none, or for a skill that goes without.
    await page.goto(`${base}/hosting?edit=old`)
    await expect(change).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  // The new prefix arrives under the open dialog. What it says is what is published, so the name waits until it is closed.
  if (run('prefix under the dialog')) {
    const server = serve({ username: '', prefix: 'reet-' })
    const { context, page, errors } = await open(server)
    const change = async to => {
      const [profile] = await Promise.all([context.waitForEvent('page'), page.getByRole('link', { name: 'Change it' }).click()])
      await profile.close()
      return async () => {
        server.world.prefix = to
        const read = page.waitForResponse(/\/api\/v2\/hosting$/)
        await page.evaluate(() => window.dispatchEvent(new Event('focus')))
        await read
        await settled(page)
      }
    }
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'tidy', 'Use it on Fridays.')
    await words(page).fill('Sweep.')
    let back = await change('team-')
    await press(page, 'Publish…').click()
    let { ask, as, go } = inDialog(page, 'reet-tidy')
    await as.fill('sam')
    await back()
    await expect(ask.locator('code')).toContainText('/sam/reet-tidy')
    await expect(page.locator('h1')).toContainText('reet-tidy')
    await go.click()
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('alert')).toHaveText('Your prefix was changed, so this skill is team-tidy now. It was not published.')
    await expect(press(page, 'Publish…')).toBeFocused()
    expect(server.saves()).toEqual([])
    // Left without publishing it takes the new name too, and the next dialog shows that one.
    back = await change('crew-')
    await press(page, 'Publish…').click()
    await expect(dialog(page, 'team-tidy').locator('code')).toContainText('/sam/team-tidy')
    await back()
    await page.keyboard.press('Escape')
    await expect(field(page, 'Name')).toHaveValue('tidy')
    await expect(page.locator('.prefix')).toHaveText('crew-');
    ({ ask } = await publish(page, 'crew-tidy'))
    await expect(ask).toHaveCount(0)
    await expect(bar(page).getByRole('status')).toHaveText('Published')
    expect(server.world.skills.map(s => [s.slug, s.published])).toEqual([['crew-tidy', true]])
    expect(errors).toEqual([])
    await context.close()
  }

  // An account that may only read is offered none of it.
  if (run('viewer')) {
    const server = serve({ prefix: 'reet-', skills: [written('reet-notes'), written('reet-tips', { published: true })] })
    const { context, page, errors } = await open(server, { status: viewer })
    await page.goto(`${base}/hosting?edit=reet-notes`)
    await expect(words(page)).toHaveValue(/Do it/)
    await expect(bar(page)).toHaveCount(0)
    await expect(page.getByRole('link', { name: 'Change it' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: /Publish/ })).toHaveCount(0)
    await expect(page.getByRole('switch')).toHaveCount(0)
    await page.goto(`${base}/hosting`)
    await expect(rows(page)).toHaveCount(2)
    await expect(page.getByText(/Publishing as/)).toHaveCount(0)
    expect(server.sent).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  // The list: honest counts, the search, the order, the choices kept for the account, and what an empty one says.
  if (run('list')) {
    const server = serve({ skills: three(), health: { 'incident-writeup': { ...at('failed'), hosts: ['pi'], pending: 1 } } })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting`)
    await expect(page.locator('.page-heading').getByRole('button')).toHaveText(['Import skills', 'New skill'])
    await expect(count(page)).toHaveText('3 skills')
    expect(await names(page)).toEqual(['release-notes', 'code-review', 'incident-writeup'])
    await expect(row(page, 'code-review')).toContainText('Reviews a change for bugs.')
    await expect(row(page, 'code-review')).toContainText('On all 3 machines')
    await expect(row(page, 'code-review')).toContainText('1 day ago')
    await expect(row(page, 'release-notes')).toContainText('Not on your machines')
    await expect(chip(page, /^All/)).toHaveText(/All\s*3/)
    await expect(chip(page, /^Published/)).toHaveText(/Published\s*2/)
    await expect(chip(page, /^Drafts/)).toHaveText(/Drafts\s*1/)
    await page.getByRole('searchbox', { name: 'Search your skills' }).fill('timeline write-up')
    expect(await names(page)).toEqual(['incident-writeup'])
    await expect(chip(page, /^Drafts/)).toHaveText(/Drafts\s*0/)
    await chip(page, /^Drafts/).click()
    await expect(page.getByText('No skills match.')).toBeVisible()
    await page.getByRole('button', { name: 'Show all skills' }).click()
    await expect(rows(page)).toHaveCount(3)
    await chip(page, /^Published/).click()
    await page.getByRole('combobox', { name: 'Sort by' }).selectOption('name')
    await expect(page).toHaveURL(/scope=published&sort=name/)
    await page.goto(`${base}/hosting`)
    await expect(count(page)).toHaveText('2 of 3 skills')
    expect(await page.evaluate(() => localStorage.getItem('reet.writing.1'))).toBe('{"scope":"published","sort":"name"}')
    // Into a skill and back keeps them too.
    await rows(page).filter({ hasText: 'code-review' }).click()
    await page.goBack()
    await expect(count(page)).toHaveText('2 of 3 skills')
    expect(errors).toEqual([])
    await context.close()

    const empty = await open(serve())
    await empty.page.goto(`${base}/hosting`)
    await expect(empty.page.locator('main div.state')).toContainText('No skills yet')
    await expect(empty.page.locator('main div.state').getByRole('button')).toHaveText(['New skill'])
    await expect(empty.page.getByRole('searchbox', { name: 'Search your skills' })).toHaveCount(0)
    await empty.context.close()

    const gate = hold()
    let reads = 0
    const slow = await open(serve({ skills: three(), answers: { read: async () => { if (!reads++) { await gate.until; return refuse('The database is busy.', 500) } } } }))
    await slow.page.goto(`${base}/hosting`)
    await expect(slow.page.getByRole('status', { name: 'Reading your skills…' })).toBeVisible()
    gate.release()
    await expect(slow.page.locator('main div.state')).toContainText('The database is busy.')
    await slow.page.getByRole('button', { name: 'Try again' }).click()
    await expect(rows(slow.page)).toHaveCount(3)
    expect(slow.errors).toEqual([])
    await slow.context.close()
  }

  // Every address opens what it did, and a viewer is shown the writing without anything to change it.
  if (run('addresses')) {
    const { context, page, errors } = await open(serve({ skills: three() }))
    await page.goto(`${base}/hosting?new`)
    await expect(title(page, 'New skill')).toBeVisible()
    await expect(words(page)).toHaveValue('')
    // Skip to content is a link into the page itself, so it asks nothing about the writing.
    await words(page).fill('# Mine\n')
    await page.evaluate(() => { location.hash = 'main' })
    await settled(page)
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(words(page)).toHaveValue('# Mine\n')
    await page.goto('about:blank')
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(title(page, 'release-notes')).toBeVisible()
    await expect(page.getByRole('alert')).toHaveCount(0)
    // One that was renamed or deleted: the list, and why it is not that skill.
    const gone = page.getByRole('alert').filter({ hasText: 'That skill is not here any more. It may have been renamed or deleted.' })
    await page.goto(`${base}/hosting?edit=not-there`)
    await expect(rows(page)).toHaveCount(3)
    await expect(gone).toBeVisible()
    await gone.getByRole('button').click()
    await rows(page).filter({ hasText: 'release-notes' }).click()
    await expect(title(page, 'release-notes')).toBeVisible()
    await expect(gone).toHaveCount(0)
    await page.goBack()
    await expect(rows(page)).toHaveCount(3)
    await expect(gone).toBeVisible()
    await page.goto(`${base}/hosting?import`)
    await expect(title(page, 'Import skills')).toBeVisible()
    expect(errors).toEqual([])
    await context.close()

    const reader = await open(serve({ skills: three() }), { status: viewer })
    for (const path of ['/hosting', '/hosting?new', '/hosting?import']) {
      await reader.page.goto(`${base}${path}`)
      await expect(rows(reader.page)).toHaveCount(3)
      await expect(reader.page.locator('main').getByRole('button', { name: /New skill|Import skills|^More for/ })).toHaveCount(0)
    }
    await rows(reader.page).filter({ hasText: 'release-notes' }).click()
    await expect(words(reader.page)).toHaveAttribute('readonly', '')
    await expect(bar(reader.page)).toHaveCount(0)
    await expect(machines(reader.page)).toHaveCount(0)
    await expect(reader.page.getByRole('button', { name: /^More for/ })).toHaveCount(0)
    expect(reader.errors).toEqual([])
    await reader.context.close()
  }

  // An import is a batch of drafts, off the machines unless its switch is on.
  if (run('import')) {
    for (const on of [false, true]) {
      const server = serve({ username: '', skills: [written('demo')], answers: { save: (n, body) => (body.slug === 'broken' ? refuse("reet can\'t keep it.") : undefined) } })
      const { context, page, errors } = await open(server)
      await page.goto(`${base}/hosting`)
      await page.getByRole('button', { name: 'Import skills' }).click()
      await expect(page).toHaveURL(/\?import$/)
      await expect(machines(page)).not.toBeChecked()
      await drop(page, [['one.md', md('one', 'First.', '# One\n')], ['demo.md', md('demo', 'Second.', '# Demo\n')], ...(on ? [['broken.md', md('broken', 'Third.', '# B\n')]] : [])])
      const found = page.locator('.import-list').getByRole('checkbox')
      await expect(found).toHaveCount(on ? 3 : 2)
      if (on) await machines(page).click()
      // Leaving drops the choice, so it asks.
      await page.goBack()
      await page.getByRole('dialog', { name: 'Discard these imports?' }).getByRole('button', { name: 'Cancel' }).click()
      await expect(found).toHaveCount(on ? 3 : 2)
      await page.getByRole('button', { name: on ? 'Import 3 skills' : 'Import 2 skills' }).click()
      if (on) {
        await expect(page.getByRole('alert')).toContainText("Imported 2 of 3. broken: reet can\'t keep it.")
        await expect(found).toHaveCount(1)
      } else {
        await expect(page.getByRole('status').filter({ hasText: 'Imported 2 skills as drafts.' })).toBeVisible()
        expect((await names(page)).sort()).toEqual(['demo', 'demo-2', 'one'])
      }
      expect(server.saves().map(s => [s.published, s.status])).toEqual(Array(on ? 3 : 2).fill([false, on ? 'active' : 'archived']))
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // A name used since the list was read fails that one skill, and the next press finds it a free one.
  if (run('import')) {
    const server = serve()
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?import`)
    await drop(page, [['one.md', md('one', 'First.', '# One\n')], ['two.md', md('two', 'Second.', '# Two\n')]])
    await expect(page.getByRole('button', { name: 'Import 2 skills' })).toBeVisible()
    server.world.skills = [written('two')]
    await page.getByRole('button', { name: 'Import 2 skills' }).click()
    await expect(page.getByRole('alert')).toContainText('Imported 1 of 2. two: you already have a skill with that name')
    expect(server.find('two').content).toContain('Do it.')
    await page.getByRole('button', { name: 'Import 1 skill' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Imported 1 skill as a draft.' })).toBeVisible()
    expect(server.world.skills.map(s => s.slug).sort()).toEqual(['one', 'two', 'two-2'])
    expect(errors).toEqual([])
    await context.close()
  }

  // By keyboard: the tabs, the dialog and the switch, each with its name and state.
  if (run('keyboard')) {
    const server = serve({ skills: three() })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?edit=release-notes`)
    await tab(page, 'Write').focus()
    await page.keyboard.press('ArrowRight')
    await expect(tab(page, 'Preview')).toBeFocused()
    await expect(tab(page, 'Preview')).toHaveAttribute('aria-selected', 'true')
    await page.keyboard.press('End')
    await expect(tab(page, /^Files/)).toBeFocused()
    await page.keyboard.press('ArrowRight')
    await expect(tab(page, 'Write')).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(words(page)).toBeFocused()
    await machines(page).focus()
    await page.keyboard.press('Space')
    await expect(machines(page)).toBeChecked()
    await expect(machines(page)).toBeFocused()
    await expect(bar(page).getByRole('status')).toHaveText('Saved') // the time beside it is not read out each minute
    await page.locator('.page-heading').getByRole('link', { name: 'Write a skill', exact: true }).press('Enter')
    const button = page.locator('.page-heading').getByRole('button', { name: 'New skill', exact: true })
    await button.press('Enter')
    await page.keyboard.press('Escape')
    await expect(button).toBeFocused()
    expect(errors).toEqual([])
    await context.close()
  }

  // On a phone everything is a finger wide, nothing scrolls sideways, and the save bar covers neither the tab bar nor Gaffer.
  if (run('phone')) {
    const long = 'a-name-as-long-as-the-longest-one-that-a-skill-may-ever-have-here'.slice(0, 64)
    for (const width of [390, 320]) {
      const server = serve({ username: '', skills: [...three(), written(long, { description: 'd'.repeat(300), files: { [`${'folder-'.repeat(20)}/x.md`]: 'eA==' } })], health: { 'code-review': { ...at('failed'), hosts: ['a-machine-with-a-very-long-name-indeed.example'], pending: 1 } } })
      const { context, page, errors } = await open(server, { width, height: 844, touch: true })
      await page.goto(`${base}/hosting`)
      await expect(rows(page)).toHaveCount(4)
      await expect(row(page, 'code-review')).toContainText('Failed on a-machine-with')
      await noSideways(page, width)
      expect(await tooSmall(page)).toEqual([])
      await page.goto(`${base}/hosting?edit=${long}`)
      await expect(title(page, long)).toBeVisible()
      await words(page).fill('# Words\n')
      await noSideways(page, width)
      expect(await tooSmall(page)).toEqual([])
      const boxes = async () => {
        const [dock, tabs, gaffer] = [await bar(page).boundingBox(), await page.locator('.bottom-tabs').boundingBox(), await page.locator('.gaffer-launcher').boundingBox().catch(() => null)]
        return { dock, tabs, gaffer }
      }
      await expect.poll(async () => { const { dock, tabs, gaffer } = await boxes(); return dock.y + dock.height <= tabs.y && (!gaffer || gaffer.y + gaffer.height <= dock.y || gaffer.x >= dock.x + dock.width) }).toBe(true)
      await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight))
      const [last, dock] = [await page.locator('.ready').boundingBox(), await bar(page).boundingBox()]
      expect(last.y + last.height, 'the end of the page is clear of the bar').toBeLessThanOrEqual(dock.y)
      await tab(page, /^Files/).click()
      await noSideways(page, width)
      expect(await tooSmall(page)).toEqual([])
      // Its longest sentence.
      server.elsewhere(long, { content: md(long, 'Theirs.', '# Theirs\n') })
      await press(page, 'Save draft').click()
      await expect(press(page, 'Save over it')).toBeVisible()
      await noSideways(page, width)
      expect(await tooSmall(page)).toEqual([])
      await expect.poll(async () => { const { dock, tabs } = await boxes(); return dock.y + dock.height <= tabs.y }).toBe(true)
      await page.goto('about:blank')
      await page.goto(`${base}/hosting?import`)
      await expect(title(page, 'Import skills')).toBeVisible()
      await noSideways(page, width)
      expect(await tooSmall(page)).toEqual([])
      expect(errors).toEqual([])
      await context.close()
    }
  }
} finally {
  await browser.close()
}
console.log('Write a skill: a first draft without a username, the switch, the plain file, files, menu, leaving, renaming, publishing, the list, import, keyboard and phone.')

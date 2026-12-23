// Write a skill: the list, the New skill dialog, the editor with its save bar and its switch for the machines, and the import
// step, on a desktop and on a phone. Nothing a person typed may be lost, and nothing goes on a machine before they say so.
import { chromium, expect } from '@playwright/test'
import { openWorkspace, owner, skillRow, skillsPageOf } from './helpers/workspace.mjs'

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
const serve = ({ username = 'sam', prefix = '', skills = [], answers = {}, health = {} } = {}) => {
  const world = { username, prefix, skills }, sent = []
  const rowOf = s => skillRow(s.slug, { id: s.itemId, status: s.status, originKind: 'written', origin: '', yours: true, published: s.published, health: health[s.slug] ?? at(s.status === 'active' ? 'ok' : 'off') })
  const page = status => skillsPageOf(world.skills.map(rowOf), status)
  const find = slug => world.skills.find(s => s.slug === slug)
  const put = (was, skill) => { world.skills = [...world.skills.filter(s => s.slug !== was && s.slug !== skill.slug), skill]; return skill }
  const did = async (name, body, reply) => {
    sent.push([name, body])
    return (await answers[name]?.(sent.filter(([other]) => other === name).length, body)) ?? reply()
  }
  const answer = async request => {
    const url = new URL(request.url()), body = request.postDataJSON?.() ?? null, [, slug, act] = /^\/api\/v2\/hosting\/skills\/([^/]+)(?:\/(rename))?$/.exec(url.pathname) ?? []
    if (url.pathname === '/api/v2/hosting') return (await answers.read?.()) ?? { username: world.username, prefix: world.prefix, skills: world.skills }
    if (url.pathname === '/api/v2/hosting/username') return did('username', body, () => { world.username = body.username; return { username: world.username, prefix: world.prefix, skills: world.skills } })
    if (url.pathname === '/api/v2/skills') return (await answers.machines?.()) ?? page(url.searchParams.get('status') || 'active')
    if (url.pathname === '/api/v2/skills/status') return did('status', body, () => { world.skills = world.skills.map(s => (body.ids.includes(s.itemId) ? { ...s, status: body.status } : s)); return page(body.status) })
    if (url.pathname === '/api/v2/skills/retry') return did('retry', body, () => ({ retried: 1 }))
    if (/\/publish$/.test(url.pathname)) return did('publish', body, () => { const s = world.skills.find(one => url.pathname.includes(`/${one.itemId}/`)); put(s.slug, { ...s, published: body.public }); return { published: body.public, publicUrl: '' } })
    if (act) return did('rename', body, () => put(slug, { ...find(slug), slug: body.name, content: find(slug).content.replace(/^name: .*$/m, `name: ${body.name}`) }))
    if (request.method() === 'DELETE') return did('delete', slug, () => { world.skills = world.skills.filter(s => s.slug !== slug); return {} })
    return did('save', body, () => put(slug, { ...body, updatedAt: Date.now(), itemId: find(slug)?.itemId ?? `item-${slug}`, status: find(slug)?.status ?? body.status ?? 'active' }))
  }
  // A skill has a status of its own, which is not the answer's.
  const wrapped = async request => { const out = await answer(request); return typeof out?.status === 'number' ? out : { status: 200, json: out } }
  const mine = /^\/api\/v2\/(?:hosting|skills)(?:$|\/(?!new$))/
  const routes = new Proxy({}, { get: (_, path) => (typeof path === 'string' && mine.test(path) ? wrapped : undefined) })
  return { world, sent, routes, saves: () => sent.filter(([name]) => name === 'save').map(([, body]) => body), names: () => sent.map(([name]) => name) }
}
const hold = () => { let release; const until = new Promise(resolve => { release = resolve }); return { until, release } }
const refuse = (error, status = 400) => ({ status, json: { error } })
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

    // On a published skill only the change is sent, never the unsaved text.
    server = serve({ skills: three() });
    ({ context, page, errors } = await open(server))
    await page.goto(`${base}/hosting?edit=code-review`)
    await expect(machines(page)).toBeChecked()
    await words(page).fill('# Not for the public yet\n')
    await machines(page).click()
    await expect(machines(page)).not.toBeChecked()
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
      await expect(card(page)).toContainText('Goes on every machine that follows your library')
      await words(page).fill('# Still works\n')
      await press(page, 'Save and update public page').click()
      await expect(bar(page)).toContainText('Published')
      expect(quiet.names()).toEqual(['save'])
      expect(errors).toEqual([])
      await context.close()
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
    await add(file('logo.bin', bytes), file('notes.md', 'one'))
    await drop(page, [['check.sh', 'echo ok']])
    const paths = panel.getByRole('textbox')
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
    await press(page, 'Save draft').click()
    await expect(bar(page)).toContainText('Saved just now')
    expect(server.saves()[0].files).toEqual({ 'logo.bin': bytes.toString('base64'), 'scripts/check.sh': Buffer.from('echo ok').toString('base64') })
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
    expect(await inMenu(page, 'code-review')).toEqual(['Upload a SKILL.md', 'Edit as plain SKILL.md', 'Copy install command', 'Copy prompt', 'Unpublish', 'Delete skill'])
    await pick(page, 'code-review', 'Copy install command')
    await expect(page.getByRole('status').filter({ hasText: 'Copied the install command' })).toBeVisible()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toMatch(/^npx skills@[\d.]+ add .+\/sam\/code-review$/)
    await pick(page, 'code-review', 'Copy prompt')
    await expect(page.getByRole('status').filter({ hasText: 'Copied the prompt' })).toBeVisible()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('/sam/code-review')

    await words(page).fill('# Not for the public yet\n')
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
    // A row has the same, without what only an open editor can do.
    expect(await inMenu(page, 'incident-writeup')).toEqual(['Edit', 'Copy install command', 'Copy prompt', 'Unpublish', 'Delete skill'])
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
    await expect(ask).toHaveCount(0)
    await page.goBack()
    await expect(page).toHaveURL(/\?edit=release-notes$/)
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
    expect(server.saves()[1].status, 'only a new skill sends what it starts as').toBe(undefined)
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
    gate.release()
    await expect.poll(() => server.world.skills.length).toBe(4)
    await page.waitForTimeout(300)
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
    await expect(bar(page).getByRole('alert')).toContainText('reach its disk')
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

  // Publishing: a question with a username, the username form without one, and the text goes with it.
  if (run('publish')) {
    const server = serve({ username: '' })
    const { context, page, errors } = await open(server)
    await page.goto(`${base}/hosting?new`)
    await fill(page, 'release-notes', 'Use when a version ships.')
    await words(page).fill('# Notes\n')
    await press(page, 'Publish…').click()
    const claim = page.getByRole('dialog', { name: 'Choose your publishing username' })
    await expect(claim).toContainText('This username is permanent')
    await claim.getByRole('button', { name: /^Close/ }).click()
    await expect(press(page, 'Publish…')).toBeFocused()
    await press(page, 'Publish…').click()
    await claim.getByRole('textbox', { name: 'Username' }).fill('sam')
    await claim.getByRole('button', { name: 'Claim username' }).click()
    const ask = page.getByRole('dialog', { name: 'Publish this skill?' })
    await expect(ask).toContainText('/sam/release-notes')
    expect(server.names()).toEqual(['username'])
    await ask.getByRole('button', { name: 'Publish' }).click()
    await expect(bar(page)).toContainText('Published')
    expect(server.names()).toEqual(['username', 'save'])
    expect(server.saves()[0]).toMatchObject({ published: true, status: 'archived' })
    await expect(page.locator('.page-heading')).toContainText('Published')
    await expect(machines(page)).not.toBeChecked()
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
    await page.goto(`${base}/hosting?edit=release-notes`)
    await expect(title(page, 'release-notes')).toBeVisible()
    await page.goto(`${base}/hosting?edit=not-there`)
    await expect(rows(page)).toHaveCount(3)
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

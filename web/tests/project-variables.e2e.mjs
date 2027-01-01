// A project's secret variables, in the Variables fold of its Edit dialog: add, replace and remove, what is said where one
// cannot be changed, where an answer was lost and what may still hold an old value. A value is typed once and must be in the
// page nowhere afterwards, so every step looks for it. Synthetic API answers; nothing reaches a machine.
// REET_E2E_ONLY=<section> runs one section. REET_UI_SCREENSHOTS saves a picture of each state.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { contrastOf } from './helpers/contrast.mjs'
import { openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173', shots = process.env.REET_UI_SCREENSHOTS
if (shots) await mkdir(shots, { recursive: true })
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const MARKER = 'reet-marker-7f3a9c21d4', VALUE = `value-${MARKER}-value`
const DAY = 86_400_000
const PATH = '/api/v2/folder-projects/p1', VARS = `${PATH}/variables`
const caps = { protocolVersion: 1, os: 'linux', osUser: 'dev', terminalEnabled: true, terminalControl: true, healthEnabled: true, readiness: 'ready', launch: true, worktree: true, tools: ['claude'] }
const project = { id: 'p1', host: 'a1', machine: 'studio', dir: '/home/dev/example', name: 'Example', isRepo: true, baseBranch: '', worktreeDefault: 'inherit', defaultTool: '', defaultModel: '', defaultEffort: '', hasStarterPrompt: false, note: '', position: 0, createdAt: 1, updatedAt: 1, version: 1 }
const variable = (name, over = {}) => ({ name, routes: ['owton.io'], real: false, setAt: Date.now() - 3 * DAY, removing: false, ...over })
const refused = { names: { GH_TOKEN: 'an agent or GitHub signs in with it, so set it as a machine sign-in instead' }, starts: { GIT_: 'names starting GIT_ change how programs or reet behave' } }
const refuse = (status, code, error, field) => ({ status, json: { error, code, ...(field ? { field } : {}) } })
const UNKNOWN = 'No answer came back from studio, so it is not known whether it saved OWTON_TOKEN. Saving it again is safe.'

/** The controller, as its routes answer: `next` is what it answers the next change with, in place of making it. */
function server(variables = [], over = {}) {
  const box = { variables, state: 'ready', reason: '', heldBy: [], message: undefined, most: 16, next: null, projects: [project], reads: 0, changes: [], patches: [], urls: [], hold: null, ...over }
  const list = () => ({ variables: box.variables, state: box.state, reason: box.reason, heldBy: box.heldBy, refused, most: box.most, ...(box.message ? { message: box.message } : {}) })
  const one = async request => {
    const name = decodeURIComponent(new URL(request.url()).pathname.split('/').pop()), method = request.method()
    const body = method === 'PUT' ? request.postDataJSON() : null
    box.changes.push({ method, name, body })
    if (box.hold) await box.hold
    if (box.next) { const answer = box.next; box.next = null; return typeof answer === 'function' ? answer(name) : answer }
    const rest = box.variables.filter(v => v.name !== name)
    box.variables = method === 'PUT' ? [...rest, variable(name, { routes: body.routes, real: body.real, setAt: Date.now() })].sort((a, b) => a.name < b.name ? -1 : 1) : rest
    return list()
  }
  const routes = {
    '/api/v2/terminal/status': { configured: true, available: true, reason: '' },
    '/api/v2/terminal/sessions': { sessions: [] },
    '/api/v2/terminal/machines': { machines: [{ agentId: 'a1', host: 'studio', ready: true, serverEnabled: true, capabilities: caps }, { agentId: 'v1', host: 'vm-7f2c.studio', parentId: 'a1', ready: true, serverEnabled: true, capabilities: caps }, { agentId: 'a2', host: 'laptop', ready: true, serverEnabled: true, capabilities: caps }] },
    '/api/v2/folder-projects': () => ({ projects: box.projects, savedWaiting: 0 }),
    '/api/v2/auth/sign-out': async () => { await box.holdSignOut; return {} },
    '/api/v2/project-groups': { groups: [] },
    '/api/v2/settings/yolo': { allowed: false },
    [PATH]: request => { if (request.method() !== 'GET') box.patches.push(request.method()); return box.onProject?.(request, project) ?? { ...project, starterPrompt: '' } },
    [VARS]: () => { box.reads++; return box.failRead ?? list() },
  }
  for (const p of box.projects.slice(1)) routes[`/api/v2/folder-projects/${p.id}`] = request => box.onProject?.(request, p) ?? { ...p, starterPrompt: '' }
  for (const name of ['OWTON_TOKEN', 'DATABASE_URL', 'NEW_TOKEN', 'ONE', 'GH_CONFIG_DIR']) routes[`${VARS}/${name}`] = one
  return { box, routes }
}

async function open(box, { width = 1440, theme = 'light', fold = true, gates, scale, stored = {} } = {}) {
  const touch = width < 700
  const app = await openWorkspace(browser, { width, height: touch ? 844 : 1000, theme, touch, routes: box.routes, gates, scale })
  const { page } = app
  app.logged = []
  page.on('console', message => app.logged.push(message.text()))
  page.on('request', request => box.box.urls.push(request.url()))
  await page.addInitScript(() => { window.EventSource = class { addEventListener() {} close() {} } })
  // Once, and not again as the page is loaded again.
  await page.addInitScript(stored => { if (!sessionStorage.getItem('test')) { sessionStorage.setItem('test', '1'); for (const [key, value] of Object.entries(stored)) sessionStorage.setItem(key, value) } }, stored)
  await page.goto(`${base}${touch ? '/sessions?view=list' : '/'}`)
  await edit(page, fold)
  return app
}
const dialog = page => page.getByRole('dialog', { name: 'Edit Example' })
const section = page => dialog(page).getByRole('group', { name: 'Variables', exact: true })
const row = (page, name) => section(page).locator(`[data-variable="${name}"]`)
const form = page => page.getByRole('dialog', { name: /^(Add a variable|Replace )/ })
const field = (page, name) => form(page).getByLabel(name, { exact: true })
const add = page => section(page).getByRole('button', { name: /Add a variable/ })
const fold = page => dialog(page).locator('summary', { hasText: 'Variables' })
async function edit(page, opened = true, name = 'Example', at = 0) {
  await page.getByRole('button', { name: `More for ${name}`, exact: true }).nth(at).click()
  await page.getByRole('menuitem', { name: 'Edit', exact: true }).click()
  await expect(page.getByRole('dialog', { name: `Edit ${name}` })).toBeVisible()
  if (opened) await fold(page).click()
}
/** The value is nowhere: not in the document or in any field, what the browser stores, the address or its history, a request's address or the console. `inField` allows the one field, and only it. */
async function nowhere(app, box, what, inField = false) {
  const found = await app.page.evaluate(({ marker, inField }) => {
    const has = text => String(text ?? '').includes(marker), out = []
    if (has(document.documentElement.outerHTML)) out.push('document')
    for (const el of document.querySelectorAll('input, textarea, select')) if ((has(el.value) || has(el.defaultValue)) && !(inField && el.type === 'password' && !has(el.defaultValue) && el.closest('dialog[open]'))) out.push(`${el.type} field`)
    for (const [name, store] of [['localStorage', localStorage], ['sessionStorage', sessionStorage]]) for (let i = 0; i < store.length; i++) if (has(store.key(i)) || has(store.getItem(store.key(i)))) out.push(name)
    if (has(location.href)) out.push('address')
    if (has(JSON.stringify(history.state))) out.push('history')
    if (has(document.cookie)) out.push('cookie')
    return out
  }, { marker: MARKER, inField })
  for (const url of box.urls) if (decodeURIComponent(url).includes(MARKER)) found.push('a request’s address')
  for (const text of app.logged) if (text.includes(MARKER)) found.push('console')
  expect(found, what).toEqual([])
  if (inField) await expect(form(app.page).locator('input[type=password]')).toHaveValue(VALUE)
}
const paste = (page, text) => field(page, /^(New value|Value)$/).evaluate((el, text) => {
  const data = new DataTransfer()
  data.setData('text/plain', text)
  // What a browser does with a paste that is not refused.
  if (el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))) { el.value = text; el.dispatchEvent(new Event('input', { bubbles: true })) }
}, text)
// Scrolls the dialog's own body, and not the dialog with its heading.
const toTop = el => { const body = el.closest('[data-shell-body]'); body.scrollTop += el.closest('details').getBoundingClientRect().top - body.getBoundingClientRect().top }
// What the form and the section say later must be in a region that is there, and not hidden, before it does.
const silentRegions = part => part.evaluate(part => [...part.querySelectorAll('[role=status], [role=alert], [aria-live]')].filter(el => getComputedStyle(el).display === 'none' || getComputedStyle(el).visibility === 'hidden').length)
/** A change whose answer waits for the function that this returns. */
const holding = box => { let go; box.hold = new Promise(resolve => { go = resolve }); return () => { box.hold = null; go() } }
const kept = page => page.getByRole('region', { name: 'To act on' })
const done = async app => { expect(app.errors).toEqual([]); await app.context.close() }

try {
  if (run('shared')) for (const width of [1440, 390]) {
    const s = server(), path = '/api/v2/folder-projects/account-microvm-variables/variables'
    s.routes[path] = s.routes[VARS]
    s.routes[path + '/NEW_TOKEN'] = s.routes[VARS + '/NEW_TOKEN']
    const app = await open(s, { width, fold: false }), { page } = app
    await dialog(page).getByRole('button', { name: 'Close' }).first().click()
    await page.getByRole('button', { name: 'Projects menu' }).first().click()
    await page.getByRole('menuitem', { name: 'Manage projects…' }).click()
    const manage = page.getByRole('dialog', { name: 'Manage projects' })
    await manage.getByText('Shared microVM variables', { exact: true }).click()
    await expect(manage).toContainText('including future hosts')
    await manage.getByRole('button', { name: /Add a variable/ }).click()
    await field(page, 'Name').fill('NEW_TOKEN')
    await field(page, 'Value').fill(VALUE)
    await field(page, 'Only these sites').fill('owton.io')
    await form(page).getByRole('button', {name:'Save variable'}).click()
    await expect(manage.locator('[data-variable="NEW_TOKEN"]')).toBeVisible()
    await nowhere(app, s.box, 'shared value')
    expect(await manage.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
    await done(app)
  }

  // By keyboard alone: none yet, add, and the same read again. Nothing else of the project is saved with it.
  if (run('add')) {
    const s = server(), { box } = s, app = await open(s, { fold: false }), { page } = app
    await expect(fold(page)).toBeVisible()
    expect(box.reads).toBe(0)
    await fold(page).focus()
    await page.keyboard.press('Enter')
    await expect(section(page)).toContainText('None yet. Save a token or password here and agents and terminals that reet opens for this project get it. Its value is kept on studio, and reet never shows it again.')
    await page.keyboard.press('Tab')
    await expect(add(page)).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(field(page, 'Name')).toBeFocused()
    await page.keyboard.type('owton_token')
    // Shown in capitals, and not rewritten under the keyboard: some double letters then.
    await expect(field(page, 'Name')).toHaveValue('owton_token')
    await expect(field(page, 'Name')).toHaveCSS('text-transform', 'uppercase')
    await page.keyboard.press('Tab')
    const value = field(page, 'Value')
    await expect(value).toBeFocused()
    await expect(value).toHaveAttribute('type', 'password')
    for (const input of [value, field(page, 'Name'), field(page, 'Only these sites')]) {
      for (const [name, is] of [['autocomplete', 'off'], ['spellcheck', 'false'], ['autocapitalize', 'off']]) await expect(input).toHaveAttribute(name, is)
      expect(await input.evaluate(el => [el.form, el.name])).toEqual([null, ''])
    }
    await page.keyboard.type(VALUE)
    await nowhere(app, box, 'typed', true)
    await page.keyboard.press('Tab')
    await page.keyboard.type('owton.io')
    await page.keyboard.press('Enter')
    await page.keyboard.type('api.owton.io')
    await expect(form(page)).toContainText('In a fenced microVM the agent holds a stand-in, and the value goes only to these. Anywhere else the session holds the real value.')
    await value.focus()
    await page.keyboard.press('Enter')
    await expect(form(page)).toHaveCount(0)
    await expect(row(page, 'OWTON_TOKEN')).toContainText('In a fenced microVM, only sent to owton.io and api.owton.io · set just now')
    await expect(section(page).getByRole('status').filter({ hasText: 'saved' })).toHaveText(/OWTON_TOKEN is saved on studio\./)
    await expect(row(page, 'OWTON_TOKEN').getByRole('button', { name: 'Replace: OWTON_TOKEN' })).toBeFocused()
    expect(box.changes).toEqual([{ method: 'PUT', name: 'OWTON_TOKEN', body: { value: VALUE, routes: ['owton.io', 'api.owton.io'], real: false } }])
    await nowhere(app, box, 'saved')
    await expect(dialog(page)).toBeVisible()
    expect([box.reads, box.patches]).toEqual([1, []])
    // Opened again, for the row and for the whole dialog.
    await page.keyboard.press('Enter')
    await expect(field(page, 'New value')).toHaveValue('')
    await page.keyboard.press('Escape')
    await expect(form(page)).toHaveCount(0)
    await expect(dialog(page)).toBeVisible()
    await dialog(page).getByRole('button', { name: 'Close' }).first().click()
    await nowhere(app, box, 'closed')
    await edit(page)
    await expect(row(page, 'OWTON_TOKEN')).toBeVisible()
    await nowhere(app, box, 'reopened')
    expect(box.reads).toBe(2)
    await done(app)
  }

  // Two tabs: the list that this one read is out of date as its own save goes missing. The other tab's date settles nothing.
  if (run('two-tabs')) {
    const s = server([variable('OWTON_TOKEN'), variable('ONE')]), { box } = s, a = await open(s), b = await open(s)
    const replace = async (page, name) => {
      await row(page, name).getByRole('button', { name: `Replace: ${name}` }).click()
      await field(page, 'New value').fill(VALUE)
      await page.keyboard.press('Enter')
    }
    const addOne = async (page, name) => {
      await add(page).click()
      await field(page, 'Name').fill(name)
      await field(page, 'Value').fill(VALUE)
      await field(page, 'Only these sites').fill('owton.io')
      await field(page, 'Value').press('Enter')
    }
    const doubt = 'It is not known whether the new value was saved. Replace it again to be sure.'
    await replace(b.page, 'OWTON_TOKEN')
    await expect(form(b.page)).toHaveCount(0)
    box.next = refuse(504, 'variable_unknown', UNKNOWN)
    await replace(a.page, 'OWTON_TOKEN')
    await expect(form(a.page).getByRole('alert')).toHaveText(UNKNOWN)
    await expect(row(a.page, 'OWTON_TOKEN')).toContainText('set just now')
    await expect(row(a.page, 'OWTON_TOKEN')).toContainText(doubt)
    await form(a.page).getByRole('button', { name: 'Cancel' }).click()
    // Add, with a name that the other tab has just saved.
    await addOne(b.page, 'NEW_TOKEN')
    await expect(form(b.page)).toHaveCount(0)
    box.next = refuse(504, 'variable_unknown', UNKNOWN.replace('OWTON_TOKEN', 'NEW_TOKEN'))
    await addOne(a.page, 'NEW_TOKEN')
    await expect(form(a.page).getByRole('alert')).toContainText('not known')
    await expect(row(a.page, 'NEW_TOKEN')).toContainText(doubt)
    await form(a.page).getByRole('button', { name: 'Cancel' }).click()
    // No answer from reet at all, and a date that is the other tab's.
    await replace(b.page, 'ONE')
    await expect(form(b.page)).toHaveCount(0)
    await a.page.route(`**${VARS}/ONE`, route => route.abort(), { times: 1 })
    await replace(a.page, 'ONE')
    await expect(form(a.page).getByRole('alert')).toHaveText('reet did not confirm whether ONE was saved. Saving it again is safe.')
    await expect(row(a.page, 'ONE')).toContainText(doubt)
    await form(a.page).getByRole('button', { name: 'Cancel' }).click()
    // The doubts outlive a reload, with names and never a value.
    await a.page.reload()
    await edit(a.page)
    for (const name of ['OWTON_TOKEN', 'NEW_TOKEN', 'ONE']) await expect(row(a.page, name)).toContainText(doubt)
    expect(await a.page.evaluate(() => JSON.stringify({ ...sessionStorage }))).toContain('NEW_TOKEN')
    await nowhere(a, box, 'reloaded with doubts')
    // A save that reet confirms settles one, for good.
    await replace(a.page, 'ONE')
    await expect(row(a.page, 'ONE')).not.toContainText('not known')
    await a.page.reload()
    await edit(a.page)
    await expect(row(a.page, 'OWTON_TOKEN')).toContainText(doubt)
    await expect(row(a.page, 'ONE')).not.toContainText('not known')
    await done(a); await done(b)
  }

  // A change that takes its time: the focus is the person's, nothing else can be changed, and a dialog that was closed
  // meanwhile and opened again reads the list once more when it ends.
  if (run('slow')) {
    const s = server([variable('ONE'), variable('OWTON_TOKEN')]), { box } = s, app = await open(s), { page } = app
    const remove = async name => {
      await row(page, name).getByRole('button', { name: `Remove: ${name}` }).click()
      await page.getByRole('button', { name: 'Remove variable' }).click()
    }
    await expect(section(page)).toContainText('Each is saved or removed at once, not with Save changes.')
    const cancel = dialog(page).locator('footer').getByRole('button').first()
    await expect(cancel).toHaveText('Cancel')
    let go = holding(box)
    await remove('ONE')
    await expect(row(page, 'ONE')).toBeFocused()
    await expect(row(page, 'ONE').getByRole('button', { name: 'Remove: ONE' })).toHaveText('Removing…')
    for (const button of [add(page), row(page, 'OWTON_TOKEN').getByRole('button', { name: /Replace/ }), row(page, 'OWTON_TOKEN').getByRole('button', { name: /Remove/ })]) await expect(button).toBeDisabled()
    const name = dialog(page).getByRole('textbox', { name: /^Name/ })
    await name.click()
    await page.keyboard.type(' two')
    go()
    await expect(row(page, 'ONE')).toHaveCount(0)
    await page.keyboard.type(' words')
    await expect(name).toBeFocused()
    await expect(name).toHaveValue('Example two words')
    await expect(form(page)).toHaveCount(0)
    // It is done already, so the footer's button undoes nothing.
    await expect(cancel).toHaveText('Close')
    // Not moved away, the focus goes to Add as its row goes.
    go = holding(box)
    await remove('OWTON_TOKEN')
    await expect(row(page, 'OWTON_TOKEN')).toBeFocused()
    go()
    await expect(row(page, 'OWTON_TOKEN')).toHaveCount(0)
    await expect(add(page)).toBeFocused()
    // A first save: the server lists it as being removed until the machine has it.
    await add(page).click()
    await field(page, 'Name').fill('NEW_TOKEN')
    await field(page, 'Value').fill(VALUE)
    await field(page, 'Only these sites').fill('owton.io')
    go = holding(box)
    box.variables = [variable('NEW_TOKEN', { removing: true })]
    await field(page, 'Value').press('Enter')
    await expect.poll(() => box.changes.length).toBe(3)
    await dialog(page).evaluate(el => el.close())
    await expect(page.locator('input[type=password]')).toHaveCount(0)
    await nowhere(app, box, 'left while saving')
    await edit(page)
    await expect(row(page, 'NEW_TOKEN')).toContainText('It is not known whether it was saved.')
    go()
    await expect(row(page, 'NEW_TOKEN')).toContainText('set just now')
    await expect(row(page, 'NEW_TOKEN')).not.toContainText(/not known|Being removed/)
    await done(app)
  }

  // What the form tells a screen reader, and what it does with spaces and a site named twice.
  if (run('form')) {
    const s = server(), { box } = s, app = await open(s), { page } = app
    expect(await silentRegions(section(page))).toBe(0)
    const note = await section(page).getByText('holds the real value').boundingBox()
    expect(note.y).toBeLessThan((await add(page).boundingBox()).y + 200)
    await add(page).click()
    expect(await silentRegions(form(page))).toBe(0)
    await expect(form(page).getByRole('checkbox', { name: 'Real value', exact: true })).toHaveAccessibleDescription(/^An agent in a fenced microVM will hold the real value/)
    const save = form(page).getByRole('button', { name: 'Save variable' })
    await save.click()
    await expect(field(page, 'Name')).toHaveAccessibleDescription(/Give the variable a name\./)
    await field(page, 'Name').fill('new_token ')
    await save.click()
    await expect(field(page, 'Value')).toHaveAccessibleDescription(/Enter the value\./)
    await expect(field(page, 'Name')).not.toHaveAccessibleDescription(/Enter the value/)
    await paste(page, ` ${VALUE}`)
    await expect(form(page)).toContainText('It starts or ends with a space, which is kept.')
    await save.click()
    await expect(field(page, 'Only these sites')).toHaveAccessibleDescription(/Name at least one site/)
    await field(page, 'Only these sites').fill('owton.io\nOwton.io\nowton.io')
    await save.click()
    await expect(row(page, 'NEW_TOKEN')).toBeVisible()
    expect(box.changes).toEqual([{ method: 'PUT', name: 'NEW_TOKEN', body: { value: ` ${VALUE}`, routes: ['owton.io'], real: false } }])
    await nowhere(app, box, 'saved with a space')
    await done(app)
  }

  // Moving the project leaves them behind, which is said before the save and kept on the page after it.
  if (run('moved')) {
    const s = server([variable('OWTON_TOKEN')]), { box } = s, app = await open(s, { fold: false }), { page } = app
    const before = 'Variables do not move with a project. Enter any that it has again on laptop.'
    await expect(dialog(page)).not.toContainText('Variables do not move')
    await dialog(page).getByLabel('Machine').selectOption('a2')
    await expect(dialog(page)).toContainText(before)
    // In a microVM none can be saved.
    await dialog(page).getByLabel('Machine').selectOption('v1')
    await expect(dialog(page)).toContainText('Variables do not move with a project.')
    await expect(dialog(page)).not.toContainText('Enter any')
    await dialog(page).getByLabel('Machine').selectOption('a2')
    const message = 'Its variables did not move: enter OWTON_TOKEN again on laptop. studio still holds variables of this project until reet can delete them there.'
    box.onProject = request => request.method() === 'PATCH' ? { ...project, host: 'a2', machine: 'laptop', version: 2, message } : undefined
    await dialog(page).getByRole('button', { name: 'Save changes' }).click()
    await expect(dialog(page)).toHaveCount(0)
    await expect(kept(page)).toContainText(`Example: ${message}`)
    await done(app)
  }

  // A site's path and a query's name are sent again as they are: the microVM compares them letter by letter.
  if (run('sites')) {
    const site = 'api.example.com/Repos/Foo?query=apiKey'
    const s = server([variable('OWTON_TOKEN', { routes: [site] })]), { box } = s, app = await open(s), { page } = app
    await row(page, 'OWTON_TOKEN').getByRole('button', { name: 'Replace: OWTON_TOKEN' }).click()
    await field(page, 'New value').fill(VALUE)
    await page.keyboard.press('Enter')
    await expect(form(page)).toHaveCount(0)
    expect(box.changes[0].body.routes).toEqual([site])
    await done(app)
  }

  // Three projects, two of one name, leave the same words: each keeps its own, and says whose it is.
  const others = ['p2', 'p3'].map((id, i) => ({ ...project, id, name: 'Other', dir: `/home/dev/other${i}`, position: i + 1 }))
  const didNotMove = 'Its variables did not move: enter OWTON_TOKEN again on laptop.'
  const several = () => {
    const s = server([], { projects: [project, ...others] })
    s.box.onProject = (request, p) => request.method() === 'PATCH' ? { ...p, host: 'a2', machine: 'laptop', version: 2, message: didNotMove }
      : request.method() === 'DELETE' ? { ok: true, warn: true, message: 'Project removed. Its sessions and any worktrees stay on studio. Sessions that still run with its variables, until you end them: Fix the login page.' } : undefined
    return s
  }
  const dismissals = part => part.getByRole('button', { name: 'Dismiss this message' })
  const move = async (page, name, at) => {
    await edit(page, false, name, at)
    const d = page.getByRole('dialog', { name: `Edit ${name}` })
    await d.getByLabel('Machine').selectOption('a2')
    await d.getByRole('button', { name: 'Save changes' }).click()
    await expect(d).toHaveCount(0)
  }
  if (run('warnings')) for (const width of [1440, 390]) for (const theme of shots ? ['light', 'dark'] : ['light']) {
    const app = await open(several(), { width, theme, fold: false, scale: shots ? 2 : undefined }), { page } = app
    const newest = async (count, text) => {
      await expect(dismissals(kept(page))).toHaveCount(count)
      await expect(kept(page).getByRole('paragraph').first()).toContainText(text)
      await expect(kept(page).getByRole('paragraph').first(), `the newest of ${count} is seen at ${width}`).toBeInViewport({ ratio: 1 })
    }
    await page.getByRole('dialog').getByRole('button', { name: 'Close' }).first().click()
    await move(page, 'Example', 0)
    await newest(1, `Example: ${didNotMove}`)
    await move(page, 'Other', 0)
    await newest(2, `Other: ${didNotMove}`)
    await move(page, 'Other', 1)
    await newest(3, `Other: ${didNotMove}`)
    await expect(kept(page).getByText(`Example: ${didNotMove}`)).toHaveCount(1)
    await page.getByRole('button', { name: 'More for Example', exact: true }).first().click()
    await page.getByRole('menuitem', { name: 'Remove from reet' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove from reet' }).click()
    await newest(4, 'Example: Project removed.')
    if (shots) await page.screenshot({ path: `${shots}/warnings-${width}-${theme}.png` })
    await page.reload()
    await expect(dismissals(kept(page))).toHaveCount(4)
    await done(app)
  }

  // A double click dismisses one, and not the next that came under the pointer.
  if (run('double')) {
    const notes = ['One', 'Two', 'Three'].map((name, i) => ({ user: 1, project: `p${i}`, text: `${name}: ${didNotMove}` }))
    const app = await open(server(), { fold: false, stored: { 'reet.kept-notes': JSON.stringify(notes) } }), { page } = app
    await page.getByRole('dialog').getByRole('button', { name: 'Close' }).first().click()
    await expect(dismissals(kept(page))).toHaveCount(3)
    await dismissals(kept(page)).first().dblclick()
    await expect(dismissals(kept(page))).toHaveCount(2)
    await page.waitForTimeout(700)
    await expect(dismissals(kept(page))).toHaveCount(2)
    // One more on purpose, later, is taken.
    await dismissals(kept(page)).first().click()
    await expect(dismissals(kept(page))).toHaveCount(1)
    await done(app)
    const phone = await open(server(), { width: 390, fold: false, stored: { 'reet.kept-notes': JSON.stringify(notes) } })
    await phone.page.getByRole('dialog').getByRole('button', { name: 'Close' }).first().click()
    await dismissals(kept(phone.page)).first().scrollIntoViewIfNeeded()
    const at = await dismissals(kept(phone.page)).first().boundingBox()
    await phone.page.touchscreen.tap(at.x + 20, at.y + 20)
    await phone.page.touchscreen.tap(at.x + 20, at.y + 20)
    await phone.page.waitForTimeout(700)
    await expect(dismissals(kept(phone.page))).toHaveCount(2)
    await done(phone)
  }

  // Removed from inside Manage projects, where the page behind can be neither seen nor heard.
  if (run('manage')) for (const width of [1440, 390]) for (const theme of shots ? ['light', 'dark'] : ['light']) {
    const app = await open(several(), { width, theme, fold: false, scale: shots ? 2 : undefined }), { page } = app
    await page.getByRole('dialog').getByRole('button', { name: 'Close' }).first().click()
    await page.getByRole('button', { name: 'Projects menu' }).first().click()
    await page.getByRole('menuitem', { name: 'Manage projects…' }).click()
    const manage = page.getByRole('dialog', { name: 'Manage projects' })
    await expect(manage).toBeVisible()
    await manage.locator('summary[aria-label="More for Example"]').click()
    // The region that will say it is there before it does.
    await expect(manage.locator('.kept[aria-live=polite]')).toBeAttached()
    await manage.getByRole('menuitem', { name: 'Remove from reet' }).click()
    await page.getByRole('dialog', { name: 'Remove Example' }).getByRole('button', { name: 'Remove from reet' }).click()
    const inside = manage.getByRole('region', { name: 'To act on' })
    await expect(inside).toContainText('Example: Project removed.')
    await expect(inside.getByRole('paragraph')).toBeInViewport({ ratio: 1 })
    if (shots) await page.screenshot({ path: `${shots}/warning-in-manage-${width}-${theme}.png` })
    await page.keyboard.press('Escape')
    await expect(manage).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Projects menu' }).first()).toBeFocused()
    await expect(kept(page)).toContainText('Example: Project removed.')
    await done(app)
  }

  // What the tab kept is not trusted: an entry without what it should hold is dropped, and the page works.
  if (run('damaged')) {
    const doubt = { name: 'OWTON_TOKEN', kind: 'save', was: 1, answered: true, at: 1, routes: ['owton.io'], real: false }
    const note = { user: 1, project: 'p1', text: 'Example: Its variables did not move.' }
    for (const [what, doubts, notes, whole] of [
      ['a doubt that is no pair', '[1]', '[]'], ['a note that is null', '[]', '[null]'], ['no JSON', '{', '{'], ['no list', '{"a":1}', '7'],
      ['fields missing', '[["p1/ONE",{}],["p1/OWTON_TOKEN",null],["p1/NEW_TOKEN",{"name":"NEW_TOKEN"}]]', '[{"user":1}]'],
      ['whole ones among damaged', JSON.stringify([null, ['p1/OWTON_TOKEN', doubt]]), JSON.stringify([7, note]), true],
    ]) {
      const app = await open(server([variable('OWTON_TOKEN', { setAt: 1 })]), { fold: false, stored: { 'reet.variable-doubts': doubts, 'reet.kept-notes': notes } }).catch(e => { throw new Error(`${what}: ${e.message}`) }), { page } = app
      await fold(page).click()
      await expect(row(page, 'OWTON_TOKEN'), what).toBeVisible()
      await expect(section(page).locator('[data-variable]'), what).toHaveCount(1)
      await expect(row(page, 'OWTON_TOKEN').getByText('not known'), what).toHaveCount(whole ? 1 : 0)
      await dialog(page).getByRole('button', { name: 'Close' }).first().click()
      await expect(kept(page), what).toHaveCount(whole ? 1 : 0)
      await done(app)
    }
  }

  // Signed out while a change runs: how it ended is not written for whoever uses the tab next, nor while the sign-out is
  // itself still on its way.
  if (run('signed-out')) for (const early of [false, true]) {
    const s = server([variable('OWTON_TOKEN')]), { box } = s, app = await open(s), { page } = app
    const go = holding(box)
    let out = () => {}
    if (early) box.holdSignOut = new Promise(resolve => { out = resolve })
    box.next = refuse(504, 'variable_unknown', UNKNOWN)
    await row(page, 'OWTON_TOKEN').getByRole('button', { name: 'Remove: OWTON_TOKEN' }).click()
    await page.getByRole('button', { name: 'Remove variable' }).click()
    await expect.poll(() => box.changes.length).toBe(1)
    await dialog(page).getByRole('button', { name: 'Close' }).first().click()
    const stored = () => page.evaluate(() => [sessionStorage.getItem('reet.variable-doubts'), sessionStorage.getItem('reet.kept-notes')])
    expect((await stored())[0]).toContain('OWTON_TOKEN')
    await page.locator('summary[aria-label^="Account menu"]').click()
    await page.getByRole('button', { name: 'Sign out' }).click()
    if (early) await expect.poll(stored).toEqual([null, null])
    else await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
    const answer = page.waitForResponse(`**${VARS}/OWTON_TOKEN`)
    go()
    await answer
    await page.waitForTimeout(200)
    expect(await stored(), early ? 'while signing out' : 'signed out').toEqual([null, null])
    out()
    await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
    await app.context.close()
  }

  // What is refused, here and by the server, with what was typed kept where it can be tried again and nowhere else.
  if (run('refused')) {
    const s = server([variable('DATABASE_URL', { real: true, routes: [] })]), { box } = s, app = await open(s), { page } = app
    await add(page).click()
    const save = form(page).getByRole('button', { name: 'Save variable' }), alert = form(page).getByRole('alert')
    await save.click()
    await expect(alert).toHaveText('Give the variable a name.')
    await expect(field(page, 'Name')).toBeFocused()
    await field(page, 'Name').fill('GH_TOKEN')
    await expect(form(page)).toContainText('A project cannot set GH_TOKEN: an agent or GitHub signs in with it, so set it as a machine sign-in instead.')
    await expect(field(page, 'Name')).toHaveAttribute('aria-invalid', 'true')
    await field(page, 'Name').fill('GIT_DIR')
    await expect(form(page)).toContainText('names starting GIT_ change how programs or reet behave')
    await field(page, 'Name').fill(`TOKEN=${MARKER}`)
    await expect(form(page)).toContainText('A name is 1 to 64 capital letters, digits and _')
    await field(page, 'Value').fill(VALUE)
    await save.click()
    await field(page, 'Name').fill('DATABASE_URL')
    await expect(form(page)).toContainText('This project already has DATABASE_URL. Saving this replaces its value and its sites.')
    await field(page, 'Name').fill('NEW_TOKEN')
    await field(page, 'Value').fill('')
    await save.click()
    await expect(alert).toHaveText('Enter the value.')
    await expect(field(page, 'Value')).toBeFocused()
    await field(page, 'Value').fill('short')
    await expect(form(page)).toContainText('Under 8 characters reet does not hide it if an agent repeats it in a chat.')
    // Several lines are not pasted, and a break at the end is said to be left out.
    await field(page, 'Value').fill('')
    await paste(page, `-----BEGIN KEY-----\n${VALUE}\n-----END KEY-----\n`)
    await expect(form(page)).toContainText('A value is one line. That has 3 lines, so nothing was pasted.')
    await expect(field(page, 'Value')).toHaveValue('')
    await paste(page, `${VALUE}\n`)
    await expect(form(page)).toContainText('The line break at the end was left out.')
    await expect(field(page, 'Value')).toHaveValue(VALUE)
    await save.click()
    await expect(alert).toHaveText('Name at least one site, or choose Real value.')
    expect(box.changes).toEqual([])
    // Real value needs its own tick, which says what it gives up.
    const real = form(page).getByRole('checkbox', { name: /^Real value/ })
    await expect(real).not.toBeChecked()
    await expect(real).toHaveAccessibleDescription(/An agent in a fenced microVM will hold the real value/)
    await field(page, 'Only these sites').fill('owton.io')
    box.next = refuse(422, 'invalid_value', 'The value for NEW_TOKEN is too short or plain to stand in for, so choose Real value.', 'value')
    await save.click()
    await expect(alert).toHaveText('The value for NEW_TOKEN is too short or plain to stand in for, so choose Real value.')
    await expect(field(page, 'Value')).toBeFocused()
    await nowhere(app, box, 'refused by the server', true)
    // The value did not leave the controller: a refusal and no doubt.
    box.next = refuse(504, 'variable_not_sent', 'No answer came back from studio, so NEW_TOKEN was not sent to it. Try again. studio may still hold older variables of this project.')
    await save.click()
    await expect(alert).toContainText('NEW_TOKEN was not sent to it. Try again.')
    await expect(row(page, 'NEW_TOKEN')).toHaveCount(0)
    await nowhere(app, box, 'not sent', true)
    await real.check()
    await expect(field(page, 'Only these sites')).toHaveCount(0)
    await save.click()
    await expect(row(page, 'NEW_TOKEN')).toContainText('Real value, in a fenced microVM too')
    expect(box.changes.at(-1).body).toEqual({ value: VALUE, routes: [], real: true })
    await nowhere(app, box, 'saved as a real value')
    // Cancelled after a refusal, the value goes with the form.
    await add(page).click()
    await field(page, 'Name').fill('ONE')
    await field(page, 'Value').fill(VALUE)
    await field(page, 'Only these sites').fill('owton.io')
    box.next = refuse(409, 'machine_busy', "reet can't change variables on studio while it is busy. Try again in a moment.")
    await save.click()
    await expect(alert).toContainText('while it is busy')
    await form(page).getByRole('button', { name: 'Cancel' }).click()
    await expect(add(page)).toBeFocused()
    await nowhere(app, box, 'cancelled after a refusal')
    await done(app)
  }

  // Changed sites need the value again. An answer that was lost is a doubt that closing the dialog does not hide, until a
  // save that is known settles it.
  if (run('replace')) {
    const s = server([variable('OWTON_TOKEN')]), { box } = s, app = await open(s), { page } = app
    const replace = row(page, 'OWTON_TOKEN').getByRole('button', { name: 'Replace: OWTON_TOKEN' })
    await expect(row(page, 'OWTON_TOKEN')).toContainText('set 3 days ago')
    await replace.click()
    await expect(field(page, 'New value')).toBeFocused()
    await expect(form(page)).toContainText('To change only its sites, enter the value again.')
    await expect(field(page, 'Only these sites')).toHaveValue('owton.io')
    await field(page, 'Only these sites').fill('owton.io\nexample.com')
    await form(page).getByRole('button', { name: 'Replace value' }).click()
    await expect(form(page).getByRole('alert')).toHaveText('Enter the value.')
    expect(box.changes).toEqual([])
    await field(page, 'New value').fill(VALUE)
    box.next = refuse(504, 'variable_unknown', UNKNOWN)
    // While it is on its way the form stays, whatever is pressed.
    let answer; box.hold = new Promise(resolve => { answer = resolve })
    await page.keyboard.press('Enter')
    await expect(form(page).getByRole('button', { name: 'Saving…' })).toBeDisabled()
    await expect(row(page, 'OWTON_TOKEN')).not.toContainText('not known')
    await page.keyboard.press('Escape')
    await page.keyboard.press('Escape')
    await expect(form(page)).toBeVisible()
    answer(); box.hold = null
    await expect(form(page).getByRole('alert')).toHaveText(UNKNOWN)
    await nowhere(app, box, 'answer lost', true)
    await form(page).getByRole('button', { name: 'Cancel' }).click()
    await expect(replace).toBeFocused()
    await nowhere(app, box, 'cancelled after a lost answer')
    const doubt = 'It is not known whether the new value was saved. Replace it again to be sure.'
    await expect(row(page, 'OWTON_TOKEN')).toContainText(doubt)
    await dialog(page).getByRole('button', { name: 'Close' }).first().click()
    await edit(page)
    await expect(row(page, 'OWTON_TOKEN')).toContainText(doubt)
    // A refusal settles nothing.
    await replace.click()
    await field(page, 'New value').fill(VALUE)
    box.next = refuse(409, 'machine_busy', 'Busy.')
    await page.keyboard.press('Enter')
    await expect(form(page).getByRole('alert')).toHaveText('Busy.')
    await expect(row(page, 'OWTON_TOKEN')).toContainText(doubt)
    await page.keyboard.press('Enter')
    await expect(form(page)).toHaveCount(0)
    await expect(row(page, 'OWTON_TOKEN')).not.toContainText('not known')
    await expect(replace).toBeFocused()
    await nowhere(app, box, 'replaced')
    // A first save with no answer from reet at all: not listed by the server, and still said.
    await page.route(`**${VARS}/NEW_TOKEN`, route => route.abort(), { times: 1 })
    await add(page).click()
    await field(page, 'Name').fill('NEW_TOKEN')
    await field(page, 'Value').fill(VALUE)
    await field(page, 'Only these sites').fill('owton.io')
    await form(page).getByRole('button', { name: 'Save variable' }).click()
    await expect(form(page).getByRole('alert')).toHaveText('reet did not confirm whether NEW_TOKEN was saved. Saving it again is safe.')
    await form(page).getByRole('button', { name: 'Cancel' }).click()
    await expect(row(page, 'NEW_TOKEN')).toContainText('It is not known whether it was saved. Save it again to use it.')
    await nowhere(app, box, 'no answer from reet')
    await row(page, 'NEW_TOKEN').getByRole('button', { name: 'Save again: NEW_TOKEN' }).click()
    await expect(field(page, 'New value')).toHaveValue('')
    await field(page, 'New value').fill(VALUE)
    await page.keyboard.press('Enter')
    await expect(row(page, 'NEW_TOKEN')).toContainText('set just now')
    await expect(row(page, 'NEW_TOKEN')).not.toContainText('not known')
    await nowhere(app, box, 'saved again')
    await done(app)
  }

  // Removing: confirmed, connected and not, its answer lost, and what may still hold the value.
  if (run('remove')) {
    const s = server([variable('DATABASE_URL', { real: true, routes: [] }), variable('ONE'), variable('OWTON_TOKEN')]), { box } = s, app = await open(s), { page } = app
    const remove = name => row(page, name).getByRole('button', { name: `Remove: ${name}` })
    await remove('OWTON_TOKEN').click()
    const confirm = page.getByRole('dialog', { name: 'Remove OWTON_TOKEN?' })
    await expect(confirm).toContainText('If OWTON_TOKEN has leaked, revoke it at its own service: removing it here is not enough.')
    await page.keyboard.press('Escape')
    await expect(remove('OWTON_TOKEN')).toBeFocused()
    expect(box.changes).toEqual([])
    await remove('OWTON_TOKEN').click()
    box.heldBy = [{ kind: 'session', id: 's1', name: 'Fix the login page' }, { kind: 'vm', id: 'v1', name: 'vm-7f2c' }]
    await confirm.getByRole('button', { name: 'Remove variable' }).click()
    await expect(row(page, 'OWTON_TOKEN')).toHaveCount(0)
    await expect(add(page)).toBeFocused()
    await expect(section(page)).toContainText('OWTON_TOKEN is removed.')
    const held = section(page).getByRole('region', { name: 'Old values' })
    await expect(held.getByRole('link', { name: 'Fix the login page' })).toHaveAttribute('href', '/sessions?session=s1')
    await expect(held.getByRole('link', { name: 'vm-7f2c on studio' })).toHaveAttribute('href', '/machines?machine=studio')
    await expect(held).toContainText('This microVM may still hold an old value.')
    await expect(held).toContainText('reet agent vm stop vm-7f2c')
    await expect(held).toContainText('Start it again shows there after about five minutes.')
    // No answer: what the server lists then says whether it was marked.
    await page.route(`**${VARS}/ONE`, route => route.abort(), { times: 1 })
    await remove('ONE').click()
    await page.getByRole('button', { name: 'Remove variable' }).click()
    await expect(row(page, 'ONE')).toContainText('It is not known whether it was removed. Remove it again.')
    await expect(remove('ONE')).toBeEnabled()
    // The machine is away: the value is there until it is back.
    box.state = 'offline'; box.reason = "reet can't change variables on studio while it is offline."
    box.next = () => {
      box.variables = box.variables.map(v => v.name === 'DATABASE_URL' ? { ...v, removing: true } : v)
      return { variables: box.variables, state: box.state, reason: box.reason, heldBy: [], refused, most: 16, message: `DATABASE_URL is being removed: the machine keeps its value until reet can delete it there. ${box.reason}` }
    }
    await remove('DATABASE_URL').click()
    await page.getByRole('button', { name: 'Remove variable' }).click()
    await expect(row(page, 'DATABASE_URL')).toContainText('Being removed. The machine keeps its value until reet can delete it there.')
    await expect(row(page, 'DATABASE_URL')).toBeFocused()
    await expect(row(page, 'DATABASE_URL').getByRole('button')).toHaveCount(0)
    await expect(section(page)).toContainText('DATABASE_URL is being removed: the machine keeps its value')
    await expect(add(page)).toBeDisabled()
    // Away, one can still be removed, and the confirmation says what that means.
    await remove('ONE').click()
    await expect(page.getByRole('dialog', { name: 'Remove ONE?' })).toContainText('studio keeps the value until reet can delete it there.')
    await page.keyboard.press('Escape')
    await done(app)
  }

  // Removing the project: the page says what the answer says, as nothing lists it afterwards.
  if (run('project')) {
    const s = server([variable('OWTON_TOKEN')]), { box } = s, app = await open(s), { page } = app
    await dialog(page).getByRole('button', { name: 'Close' }).first().click()
    const message = 'Project removed. Its sessions and any worktrees stay on studio. Sessions that still run with its variables, until you end them: Fix the login page. reet microVMs that may still hold them, until you stop them: vm-7f2c.'
    box.onProject = request => request.method() === 'DELETE' ? { ok: true, message, warn: true } : undefined
    await page.getByRole('button', { name: 'More for Example', exact: true }).first().click()
    await page.getByRole('menuitem', { name: 'Remove from reet' }).click()
    const before = 'Any variables it has are deleted from studio once reet reaches it. Sessions and microVMs that run now may keep them.'
    await expect(page.getByRole('dialog')).toContainText(before)
    await page.getByRole('dialog').getByRole('button', { name: 'Remove from reet' }).click()
    await expect(kept(page)).toContainText(`Example: ${message}`)
    // It is no passing note: what the page says next, and loading it again, leave it.
    await page.getByRole('button', { name: 'Add a project' }).first().click()
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()
    await expect(kept(page)).toContainText(`Example: ${message}`)
    expect((await contrastOf(kept(page))).least).toBeGreaterThanOrEqual(4.5)
    await page.reload()
    await expect(kept(page)).toContainText(`Example: ${message}`)
    await kept(page).getByRole('button', { name: 'Dismiss this message' }).click()
    await expect(page.getByText(message)).toHaveCount(0)
    await page.reload()
    await expect(page.getByRole('button', { name: 'Add a project' }).first()).toBeVisible()
    await expect(page.getByText(message)).toHaveCount(0)
    await done(app)
  }

  // Why none can be changed, each in the server's words; what can only be looked at has no button.
  if (run('states')) {
    for (const [state, reason, says] of [
      ['offline', "reet can't change variables on studio while it is offline."],
      ['old', 'Update reet on studio to keep variables there.'],
      ['locked', "reet can't change variables on studio while it is locked. Run `reet agent unlock` there.", 'Run reet agent unlock there.'],
      ['off', "reet can't change variables on studio: terminal access is off there, or terminals can't run on it now."],
      ['vm', 'This project is in a reet microVM. Add variables to the project the microVM was made from.'],
    ]) {
      const s = server(state === 'vm' ? [] : [variable('OWTON_TOKEN')], { state, reason }), app = await open(s), { page } = app
      await expect(section(page)).toContainText(says ?? reason)
      if (state === 'vm') await expect(section(page).getByRole('button')).toHaveCount(0)
      else {
        await expect(add(page)).toBeDisabled()
        await expect(add(page)).toHaveAccessibleDescription(new RegExp((says ?? reason).slice(0, 20)))
        await expect(row(page, 'OWTON_TOKEN').getByRole('button', { name: 'Replace: OWTON_TOKEN' })).toBeDisabled()
        await expect(row(page, 'OWTON_TOKEN').getByRole('button', { name: 'Remove: OWTON_TOKEN' })).toBeEnabled()
      }
      await done(app)
    }
    // Loading, then a read that failed, then one that did not.
    let arrive
    const s = server([variable('OWTON_TOKEN')], { failRead: refuse(429, 'project_rate_limited', 'Slow down a moment, then try again.') }), { box } = s
    const app = await open(s, { gates: { [VARS]: new Promise(resolve => { arrive = resolve }) } }), { page } = app
    await expect(section(page).getByRole('status', { name: 'Loading variables…' })).toBeVisible()
    arrive()
    await expect(section(page).getByRole('alert')).toHaveText('Slow down a moment, then try again.')
    box.failRead = null
    await section(page).getByRole('button', { name: 'Try again' }).click()
    await expect(row(page, 'OWTON_TOKEN')).toBeVisible()
    // The account became read-only meanwhile: what is listed stays, to look at.
    await row(page, 'OWTON_TOKEN').getByRole('button', { name: 'Replace: OWTON_TOKEN' }).click()
    await field(page, 'New value').fill(VALUE)
    box.next = { status: 403, json: { error: 'this account is read-only' } }
    await page.keyboard.press('Enter')
    await expect(form(page).getByRole('alert')).toHaveText('this account is read-only')
    await expect(field(page, 'New value')).toHaveValue('')
    await nowhere(app, box, 'not allowed')
    await form(page).getByRole('button', { name: 'Cancel' }).click()
    await expect(row(page, 'OWTON_TOKEN')).toContainText('only sent to owton.io · set 3 days ago')
    await expect(section(page).getByRole('button')).toHaveCount(0)
    await done(app)
    // Full.
    const all = server(Array.from({ length: 16 }, (_, i) => variable(`TOKEN_${String(i).padStart(2, '0')}`))), last = await open(all)
    await expect(add(last.page)).toBeDisabled()
    await expect(section(last.page)).toContainText('That is 16, the most a project may have. Remove one to add another.')
    await done(last)
  }

  // Five on a phone and a desktop, light and dark: it fits, it can be read, and a finger finds each button.
  if (run('looks')) {
    for (const width of [390, 1440]) for (const theme of ['light', 'dark']) {
      const s = server([
        variable('ANALYTICS_WRITE_KEY', { routes: ['in.analytics.example.com', 'api.analytics.example.com'] }), variable('DATABASE_URL', { real: true, routes: [], setAt: Date.now() - 40 * DAY }),
        variable('NEW_TOKEN', { removing: true }), variable('OWTON_TOKEN'), variable('STRIPE_TEST_SECRET_KEY_FOR_THE_STAGING_SHOP', { routes: ['api.stripe.com'], setAt: Date.now() - 2 * 3_600_000 }),
      ], { heldBy: [{ kind: 'session', id: 's1', name: 'Fix the login page' }, { kind: 'vm', id: 'v1', name: 'vm-7f2c' }], message: 'laptop still holds variables of this project until reet can delete them there.' })
      const app = await open(s, { width, theme, scale: shots ? 2 : undefined }), { page } = app
      const fits = async (el, what) => {
        await el.evaluate(el => Promise.allSettled(el.getAnimations({ subtree: true }).map(a => a.finished)))
        expect(await el.evaluate(el => el.scrollWidth <= el.clientWidth + 1), `${what} is too wide at ${width}`).toBe(true)
        expect((await contrastOf(el)).least, `${what} ${theme}`).toBeGreaterThanOrEqual(4.5)
        if (width < 700) for (const b of await el.locator('button:visible, a:visible, input[type=password], textarea').all()) expect((await b.boundingBox()).height, `${what}: ${await b.innerText()}`).toBeGreaterThanOrEqual(44)
      }
      const shot = async (name, el) => { if (shots) { if (el) await el.scrollIntoViewIfNeeded(); await page.waitForTimeout(250); await page.screenshot({ path: `${shots}/${name}-${width}-${theme}.png` }) } }
      await expect(row(page, 'OWTON_TOKEN')).toBeVisible()
      await fits(section(page), 'the list')
      await section(page).evaluate(toTop)
      await shot('list')
      await shot('old-values', section(page).getByRole('region', { name: 'Old values' }))
      await add(page).click()
      await fits(form(page), 'the form')
      await shot('add')
      await field(page, 'Name').fill('GH_TOKEN')
      await field(page, 'Value').fill('short')
      await form(page).getByRole('checkbox').check()
      await fits(form(page), 'the form with warnings')
      await shot('add-refused-name')
      await field(page, 'Name').fill('ONE')
      await field(page, 'Value').fill(VALUE)
      // A first save with a lost answer is listed as being removed, until it is saved again.
      s.box.next = () => { s.box.variables = [...s.box.variables, variable('ONE', { removing: true })]; return refuse(504, 'variable_unknown', UNKNOWN.replace('OWTON_TOKEN', 'ONE')) }
      await form(page).getByRole('button', { name: 'Save variable' }).click()
      await expect(form(page).getByRole('alert')).toContainText('not known')
      await fits(form(page), 'the form with a lost answer')
      await shot('add-answer-lost', form(page).getByRole('alert'))
      await form(page).getByRole('button', { name: 'Cancel' }).click()
      await expect(row(page, 'ONE')).toContainText('It is not known whether it was saved.')
      await shot('answer-lost', row(page, 'ONE'))
      await fits(section(page), 'the list with a doubt')
      await row(page, 'OWTON_TOKEN').getByRole('button', { name: 'Replace: OWTON_TOKEN' }).click()
      await shot('replace')
      await page.keyboard.press('Escape')
      await row(page, 'OWTON_TOKEN').getByRole('button', { name: 'Remove: OWTON_TOKEN' }).click()
      await shot('remove')
      await page.keyboard.press('Escape')
      await nowhere(app, s.box, `looked at ${width} ${theme}`)
      await done(app)
      // What a removal left, on the page that has the rail.
      const gone = server([])
      gone.box.onProject = request => request.method() === 'DELETE' ? { ok: true, warn: true, message: 'Project removed. Its sessions and any worktrees stay on studio. Sessions that still run with its variables, until you end them: Fix the login page.' } : undefined
      const left = await open(gone, { width, theme, fold: false, scale: shots ? 2 : undefined })
      await dialog(left.page).getByLabel('Machine').selectOption('a2')
      await expect(dialog(left.page).getByText('Variables do not move')).toBeVisible()
      if (shots) await left.page.screenshot({ path: `${shots}/move-${width}-${theme}.png` })
      await dialog(left.page).getByRole('button', { name: 'Close' }).click()
      await left.page.getByRole('button', { name: 'More for Example', exact: true }).first().click()
      await left.page.getByRole('menuitem', { name: 'Remove from reet' }).click()
      await expect(left.page.getByRole('dialog')).toContainText('Any variables it has are deleted')
      if (shots) { await left.page.waitForTimeout(250); await left.page.screenshot({ path: `${shots}/remove-project-${width}-${theme}.png` }) }
      await left.page.getByRole('dialog').getByRole('button', { name: 'Remove from reet' }).click()
      await expect(kept(left.page)).toBeVisible()
      await fits(kept(left.page), 'what a removal left')
      if (shots) await left.page.screenshot({ path: `${shots}/project-removed-${width}-${theme}.png` })
      await done(left)
      if (shots) for (const [name, variables, over] of [
        ['none-yet', [], {}], ['offline', [variable('OWTON_TOKEN'), variable('DATABASE_URL', { real: true, routes: [], removing: true })], { state: 'offline', reason: "reet can't change variables on studio while it is offline." }],
        ['too-old', [], { state: 'old', reason: 'Update reet on studio to keep variables there.' }],
        ['locked', [variable('OWTON_TOKEN')], { state: 'locked', reason: "reet can't change variables on studio while it is locked. Run `reet agent unlock` there." }],
        ['in-a-microvm', [], { state: 'vm', reason: 'This project is in a reet microVM. Add variables to the project the microVM was made from.' }],
        ['full', Array.from({ length: 16 }, (_, i) => variable(`TOKEN_${String(i).padStart(2, '0')}`)), {}],
        ['could-not-load', [], { failRead: refuse(429, 'project_rate_limited', 'Slow down a moment, then try again.') }],
        ['loading', [], { wait: true }],
      ]) {
        const gates = over.wait ? { [VARS]: new Promise(() => {}) } : {}, other = await open(server(variables, over), { width, theme, scale: 2, gates })
        await section(other.page).evaluate(toTop)
        await other.page.waitForTimeout(300)
        await other.page.screenshot({ path: `${shots}/${name}-${width}-${theme}.png` })
        await other.context.close()
      }
    }
  }
  console.log('Project variables passed: add by keyboard, refused names and values, pasted lines, Real value, replace, answers lost, remove, what holds old values, every state, and the value nowhere in the page after each.')
} finally {
  await browser.close()
}

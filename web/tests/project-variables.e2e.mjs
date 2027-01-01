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
  const box = { variables, state: 'ready', reason: '', heldBy: [], message: undefined, most: 16, next: null, reads: 0, changes: [], patches: [], urls: [], hold: null, ...over }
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
    '/api/v2/terminal/machines': { machines: [{ agentId: 'a1', host: 'studio', ready: true, serverEnabled: true, capabilities: caps }, { agentId: 'v1', host: 'vm-7f2c.studio', parentId: 'a1', ready: true, serverEnabled: true, capabilities: caps }] },
    '/api/v2/folder-projects': { projects: [project], savedWaiting: 0 },
    '/api/v2/project-groups': { groups: [] },
    '/api/v2/settings/yolo': { allowed: false },
    [PATH]: request => { if (request.method() !== 'GET') box.patches.push(request.method()); return box.onProject?.(request) ?? { ...project, starterPrompt: '' } },
    [VARS]: () => { box.reads++; return box.failRead ?? list() },
  }
  for (const name of ['OWTON_TOKEN', 'DATABASE_URL', 'NEW_TOKEN', 'ONE', 'GH_CONFIG_DIR']) routes[`${VARS}/${name}`] = one
  return { box, routes }
}

async function open(box, { width = 1440, theme = 'light', fold = true, gates, scale } = {}) {
  const touch = width < 700
  const app = await openWorkspace(browser, { width, height: touch ? 844 : 1000, theme, touch, routes: box.routes, gates, scale })
  const { page } = app
  app.logged = []
  page.on('console', message => app.logged.push(message.text()))
  page.on('request', request => box.box.urls.push(request.url()))
  await page.addInitScript(() => { window.EventSource = class { addEventListener() {} close() {} } })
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
async function edit(page, opened = true) {
  await page.getByRole('button', { name: 'More for Example', exact: true }).first().click()
  await page.getByRole('menuitem', { name: 'Edit', exact: true }).click()
  await expect(dialog(page)).toBeVisible()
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
const done = async app => { expect(app.errors).toEqual([]); await app.context.close() }

try {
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
    await expect(field(page, 'Name')).toHaveValue('OWTON_TOKEN')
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
    await dialog(page).getByRole('button', { name: 'Close' }).click()
    await nowhere(app, box, 'closed')
    await edit(page)
    await expect(row(page, 'OWTON_TOKEN')).toBeVisible()
    await nowhere(app, box, 'reopened')
    expect(box.reads).toBe(2)
    await done(app)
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
    await dialog(page).getByRole('button', { name: 'Close' }).click()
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
    await expect(form(page).getByRole('alert')).toHaveText('No answer came back from reet, so it is not known whether NEW_TOKEN was saved. Saving it again is safe.')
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
    await dialog(page).getByRole('button', { name: 'Close' }).click()
    const message = 'Project removed. Its sessions and any worktrees stay on studio. Sessions that still run with its variables, until you end them: Fix the login page. reet microVMs that may still hold them, until you stop them: vm-7f2c.'
    box.onProject = request => request.method() === 'DELETE' ? { ok: true, message, heldBy: [] } : undefined
    await page.getByRole('button', { name: 'More for Example', exact: true }).first().click()
    await page.getByRole('menuitem', { name: 'Remove from reet' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Remove from reet' }).click()
    await expect(page.getByText(message)).toBeVisible()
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

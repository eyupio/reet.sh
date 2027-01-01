// What the start page's suites share: the starts in every state, the pages they open, and what they read from them. The suites are
// start-page (the page and its buttons), start-page-chat (what is written while a start runs, and the page becoming its
// session's), start-page-shell (the steps over a terminal) and start-page-setup (Change the setup). Each has a browser of its own.
import { chromium, expect } from '@playwright/test'
import { contrastOf } from './contrast.mjs'
import { openWorkspace, terminalMachine, active } from './workspace.mjs'
import { serveStarts, startView, stepsAt } from './starts.mjs'
export const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
export const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
export const shots = process.env.REET_E2E_SHOTS

export const vm = { agentId: 'v1', host: 'vm-42e0.studio' }
export const refused = "GitHub has no acme/site that studio's sign-in can read."
export const until = Date.now() + 7200000
export const long = { machine: { agentId: 'a1', host: 'a-workstation-with-a-long-name-in-the-back-office-of-the-north-building' }, vm: { agentId: 'v1', host: 'vm-with-a-name-that-somebody-typed-and-never-shortened-afterwards.studio' }, repo: 'a-long-organisation-name-of-many-words/a-repository-whose-name-goes-on-and-on-without-any-end' }
// Every state a start's steps are drawn in. The ids are the names in hexadecimal, as a start's are.
export const states = {
  code: {},
  failed: { state: 'failed', steps: stepsAt('code', { state: 'failed' }), code: 'invalid_repo', sentence: refused, canCopy: true },
  skills: { state: 'paused', vm, steps: stepsAt('skills', { state: 'paused' }), pause: { kind: 'skills', sentence: 'Its skills had not arrived.', until } },
  yolo: { state: 'paused', vm, steps: stepsAt('agent', { state: 'paused' }), pause: { kind: 'yolo', sentence: "That machine doesn't accept YOLO sessions.", until } },
  uncertain: { state: 'failed', vm, uncertain: true, steps: stepsAt('agent', { state: 'failed' }), sentence: 'That machine did not say in time what became of the session, so reet does not know whether it runs. Try again finds out.', session: { id: 's1', agentId: 'v1', title: 'Fix the flaky importer test' } },
  stopped: { state: 'stopped', vm, steps: stepsAt('skills', { state: 'stopped' }), sentence: "vm-42e0 is still on studio: destroy it on Machines." },
  trust: { state: 'failed', vm, steps: stepsAt('agent', { state: 'failed' }), code: 'acp_trust_required', sentence: 'This folder has OpenCode plugins. Start only in a folder you trust.', detail: '.opencode/plugins/a-plugin-with-a-long-name/and-a-long-path-below-it/index.js' },
  remade: { vmRemade: true, steps: stepsAt('machine') },
  long: { ...long, state: 'failed', steps: stepsAt('skills', { state: 'failed' }), sentence: `The microVM ${long.vm.host} went away before your skills were there.` },
  longcode: { ...long, vm: undefined },
  agent: { by: 'mcp', vm, steps: stepsAt('agent') },
  shell: { tool: '', structured: false, launch: { ...startView().launch, tool: '', prompt: '' }, steps: stepsAt('code', { names: ['machine', 'code', 'shell'] }) },
  stopping: { state: 'stopping', vm, steps: stepsAt('skills') },
  skipped: { vm, steps: stepsAt('agent').map(step => step.name === 'skills' ? { ...step, state: 'skipped' } : step) },
  terminal: { structured: false },
  termfail: { structured: false, state: 'failed', steps: stepsAt('code', { state: 'failed' }), code: 'invalid_repo', sentence: refused, canCopy: true },
  termlong: { ...long, vm: undefined, structured: false },
}
export const idOf = name => Buffer.from(name.padEnd(16, '.')).toString('hex')
export const starts = () => Object.entries(states).map(([name, over]) => startView({ requestId: idOf(name), ...over }))
export const machine = terminalMachine('a1', 'studio', true)
export const attic = terminalMachine('a2', 'attic', true)
Object.assign(attic.capabilities, { launch: true, tools: ['claude'], vmMake: true, vmEnd: true })
export const routes = { '/api/v2/terminal/machines': { machines: [machine] }, '/api/v2/terminal/status': active, '/api/v2/projects': { projects: [] }, '/api/v2/yolo': { allowed: false } }
export const address = name => `${base}/sessions?view=terminal&agent=a1&start=${idOf(name)}`
// The machine of the sessions that starts turn into, which is a microVM: its chat's controls are live.
export const guest = { ...terminalMachine('v1', 'vm-42e0.studio', true), parentId: 'a1' }
Object.assign(guest.capabilities, { acp: true, acpLiveControls: true, tools: ['opencode'], acpAgents: [{ tool: 'opencode', adapter: 'opencode', state: 'available', model: true }] })
export const there = { ...routes, '/api/v2/settings/yolo': { allowed: false }, '/api/v2/terminal/machines': { machines: [machine], vms: [guest] } }
export const theirs = { id: 's1', agentId: 'v1', title: 'Fix the flaky importer test' }, theirAddress = `${base}/sessions?view=terminal&agent=v1&session=s1`
export const begun = (over, createdAt = Date.now() - 72000) => ({ state: 'started', vm, session: theirs, createdAt, steps: stepsAt('agent', { state: 'done', began: createdAt }), endedAt: createdAt + 72000, ...over })

export async function open(options, name, held = starts()) {
  const { before, sessions, session, serves, ...rest } = options
  const opened = await openWorkspace(browser, { height: 900, routes, ...rest })
  const server = await serveStarts(opened.page, { starts: held, sessions, session, machines: [machine, attic], ...serves })
  await before?.(opened.page)
  await opened.page.goto(address(name))
  const card = opened.page.locator('.start-steps')
  await expect(card).toBeVisible()
  await opened.page.evaluate(() => document.fonts.ready) // the fallback font's letters are a hair wider
  return { ...opened, ...server, card, step: (at, change) => server.step(at.length === 32 ? at : idOf(at), change), drop: at => server.drop(idOf(at)) }
}
export const one = (name, over) => startView({ requestId: idOf(name), ...over })
export const TITLE = 'Fix the flaky importer test', NOT_HELD = 'reet no longer holds this start. If its session began, it is under Sessions.'
export const site = { id: 'p1', name: 'site', host: 'a1', machine: 'studio', dir: '/home/dev/site', isRepo: true, baseBranch: 'main', worktreeDefault: 'inherit', pullLatest: 'inherit', colour: 'green', defaultTool: '', defaultModel: '', hasStarterPrompt: false, note: '', position: 0, version: 1, createdAt: 1, updatedAt: 1 }
export const working = (id, title, over) => ({ id, agentId: 'a1', title, state: 'running', attention: 'working', createdAt: Date.now() - 7200000, updatedAt: Date.now() - 60000, exitCode: null, tool: 'opencode', structured: true, projectId: 'p1', ...over })
/** The session that a start turns into, with the chat's stream, which `says` speaks for. */
export const its = over => working('s1', TITLE, { agentId: 'v1', projectId: null, createdAt: Date.now(), ...over })
export const streamed = page => page.addInitScript(() => {
  window.EventSource = class {
    heard = {}
    constructor() { window.chatStream = this; setTimeout(() => this.onopen?.({}), 0) }
    addEventListener(type, hear) { (this.heard[type] ??= []).push(hear) }
    close() {}
  }
})
export const says = async (page, ...events) => {
  await page.waitForFunction(() => window.chatStream)
  await page.evaluate(events => { for (const [type, data] of events) for (const hear of window.chatStream.heard[type] ?? []) hear({ data: JSON.stringify(data) }) }, events)
}
export const chatOf = (text = startView().launch.prompt) => [['reset', { truncated: false }], ['chat', { seq: 1, kind: 'user', text }], ['chat', { seq: 2, kind: 'status', state: 'working' }]]
export const talk = { routes: there, before: streamed }
/** The same, where the box of the session's chat has a draft from before. */
export const drafted = draft => ({ ...talk, before: async page => {
  await streamed(page)
  if (draft) await page.addInitScript(chat => {
    if (sessionStorage.drafted) return
    sessionStorage.drafted = 'once'
    localStorage['reet.drafts.v1'] = JSON.stringify([{ u: 1, s: 's1', at: Date.now(), chat }])
  }, draft)
} })
/** The drafts that the browser keeps: of what, and the text. */
export const keptOf = page => page.evaluate(() => JSON.parse(localStorage['reet.drafts.v1'] ?? '[]').map(one => [one.s, one.chat]))
export const under = (draft, text) => draft ? `${draft}\n\n${text}` : text
export const boxOf = page => page.getByRole('textbox', { name: 'Message OpenCode', exact: true })
export const queuedOf = page => page.locator('.start-view').getByRole('region', { name: 'Queued messages' })
export const lineOf = page => page.locator('.chat-pane .start-ready')
/** Keeps every place that the parts which must stand still have had, once a frame, and whether one was missing. */
export const recorded = page => page.evaluate(() => {
  const parts = { head: '.head:has(> .identity-row)', bubble: '.row.user .bubble', card: '.start-stage .start-steps, .start-ready', composer: '.composer', field: '.composer-input' }
  window.places = {}
  const look = () => {
    for (const [name, selector] of Object.entries(parts)) {
      const all = document.querySelectorAll(selector), { x, y, width, height } = all[0]?.getBoundingClientRect() ?? {}
      // The steps give way to a line that is lower, and only stands where they stood; the chat's Stop is beside the field.
      const at = all.length === 1 ? (name === 'card' ? [x, y] : name === 'field' ? [x, y, y + height] : [x, y, x + width, y + height]).map(n => Math.round(n * 100) / 100).join() : `${all.length} of them`
      if (window.places[name]?.at(-1) !== at) (window.places[name] ??= []).push(at)
    }
    window.looking = requestAnimationFrame(look)
  }
  look()
})
/** The furthest that each part went from where it first was, in px. */
export const travelled = page => page.evaluate(() => {
  cancelAnimationFrame(window.looking)
  return Object.fromEntries(Object.entries(window.places).map(([name, all]) => {
    const from = all[0].split(',').map(Number)
    return [name, Math.max(...all.map(at => at.includes('of them') ? Infinity : Math.max(...at.split(',').map((n, i) => Math.abs(n - from[i])))))]
  }))
})
/** Answers for the shell of a session: what is typed in it, and the sizes that it has, the first with its ticket. */
export async function shelled(page) {
  const shell = { typed: '', sizes: [], drop: undefined }
  await page.route('**/api/v2/terminal/sessions/*/attachments', route => { shell.sizes.push(route.request().postDataJSON()); return route.fulfill({ json: { ticket: 'start-page-ticket-0001' } }) })
  await page.context().routeWebSocket('**/api/v2/terminal/socket', socket => socket.onMessage(message => {
    if (typeof message !== 'string') { shell.typed += message; return }
    const { type, ticket, ...size } = JSON.parse(message)
    if (type === 'resize') shell.sizes.push(size)
    if (ticket) { shell.drop = () => socket.close(); socket.send('{"type":"ready"}'); socket.send(Buffer.from('you@vm-42e0:~/site$ ')) }
  }))
  return shell
}
/** The steps of a plain terminal's start that began 48 s ago: its shell is about to open, or is open. */
export const ran = (state = 'done', began = Date.now() - 48000) => [['machine', 31], ['code', 16], ['shell', 1]].map(([name, took]) =>
  name === 'shell' && state === 'running' ? { name, state, stage: 'starting', began } : { name, state: 'done', began, ended: began += took * 1000 })
export const itsShell = { id: 's1', agentId: 'v1', title: 'Terminal · site', state: 'running', createdAt: Date.now(), updatedAt: Date.now(), exitCode: null, tool: '' }
export const plain = over => one('shell', { ...states.shell, title: itsShell.title, vm, steps: ran('running'), ...over })
export const opens = (steps = ran()) => ({ state: 'started', steps, createdAt: steps[0].began, endedAt: steps.at(-1).ended, session: { id: 's1', agentId: 'v1', title: itsShell.title } })
/** Its page as it stands, or with `opened` once its shell is open: what is over the shell, and the pane that the shell is in. */
export async function terminal(options, opened = false, held = [plain()]) {
  let shell
  const page = await open({ width: 1440, session: itsShell, ...options, routes: { ...there, '/api/v2/terminal/commands': { commands: [] } }, before: async page => { await options.before?.(page); shell = await shelled(page) } }, 'shell', held)
  const over = page.page.locator('.stage > .start-ready'), pane = page.page.locator('.stage > .pane')
  const lives = () => expect(pane).toHaveAttribute('data-connection-state', 'live')
  const sent = n => expect.poll(() => shell.sizes.length).toBe(n), rowsSent = () => shell.sizes.map(size => size.rows)
  if (opened) { page.step('shell', opens()); await lives() }
  return { ...page, shell, over, pane, lives, sent, rowsSent, show: button(over, 'Show steps'), hide: button(over, 'Hide steps'), away: button(over, 'Put the steps away') }
}
/** A large screen, for a window on it that is made small: the page takes the browser's window for the whole screen here. */
export const large = page => page.addInitScript(() => { for (const [side, size] of [['width', 1440], ['height', 900]]) Object.defineProperty(screen, side, { get: () => size }) })
/** Waits until the page has gone on from the answer of `asked`. */
export const taken = async (page, asked) => { await (await asked).finished(); await page.evaluate(() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)))) }
/** Opens a shell by its row under the machine. */
export const openShell = (page, title) => page.getByRole('list', { name: 'Shells on studio' }).getByRole('button', { name: `Open ${title}`, exact: true }).click()
export const inShell = page => expect.poll(() => page.evaluate(() => document.activeElement?.matches('.stage > .pane .xterm-helper-textarea'))).toBe(true)
/** The rows of the shell that are in view. */
export const rowsSeen = page => page.evaluate(() => { const grid = document.querySelector('.xterm-screen').getBoundingClientRect(); return Math.floor(document.querySelector('.screen').clientHeight / (grid.height / document.querySelectorAll('.xterm-rows > div').length) + 0.01) })
/** Whether the lower edge of the steps is shaded, as it is while more of them are under it: it is not the ground beside them. */
export async function shaded(page, steps) {
  const { x, y, width, height } = await steps.boundingBox(), strip = x => page.screenshot({ clip: { x, y: y + height - 2, width: 20, height: 2 } })
  return !(await strip(x + width - 130)).equals(await strip(x + width + 10))
}
/** Light and dark: the ground of what is over a shell is the shell's, and all of its text is read easily on it. */
export async function readable(page, over) {
  for (const theme of ['dark', 'light']) {
    await page.evaluate(theme => { document.documentElement.dataset.theme = theme }, theme)
    await expect.poll(async () => { const [{ ground, least }, frame] = await Promise.all([over, page.locator('.stage > .pane .screen-frame')].map(contrastOf)); return [least >= 4.5, `${ground}` === `${frame.ground}`] }, theme).toEqual([true, true])
  }
}
export const sessions = [working('s-tidy', 'Tidy the import screen'), working('s-store', 'Review the store layer', { tool: 'claude', projectId: null, createdAt: Date.now() - 7201000 })] // the older one, so first
export const picture = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==', 'base64')
/** A picture as high as a bubble lets one be. */
export async function tall() {
  const page = await browser.newPage()
  const url = await page.evaluate(() => { const canvas = document.createElement('canvas'); canvas.width = canvas.height = 600; return canvas.toDataURL() })
  await page.close()
  return Buffer.from(url.split(',')[1], 'base64')
}
/** The row of a start or a session in the sidebar, and what is on the page's header. */
export const rowOf = (page, title = TITLE) => page.locator('#terminal-sessions nav[aria-label="Terminal sessions"] li').filter({ has: page.getByRole('button', { name: new RegExp(`^${title}`) }) })
export const pill = page => page.locator('.session-screen .pill')
/** The sidebar's groups: the heading of each, and its rows. */
export const groupsOf = page => page.locator('#terminal-sessions nav[aria-label="Terminal sessions"] section').evaluateAll(all => all.map(group => [group.querySelector('h2 .fold')?.textContent.trim() ?? '', ...[...group.querySelectorAll('li strong')].map(title => title.textContent)]))
export const factsOf = page => page.locator('#session-details-panel dl > div').evaluateAll(all => all.map(row => [...row.children].map(item => item.textContent.trim())))
/** The colours of the tokens, as the page computes them. */
export const token = (page, name) => page.evaluate(name => { const probe = document.body.appendChild(document.createElement('i')); probe.style.color = `var(${name})`; const { color } = getComputedStyle(probe); probe.remove(); return color }, name)
export const rows = card => card.locator('ol > li')
export const button = (card, name) => card.getByRole('button', { name, exact: true })
/** The buttons of the card, in order. */
export const buttons = card => card.getByRole('button').allTextContents()
/** Keeps the headings that the steps have had, and each time the steps or the message left the page or the start was said to be gone. */
export const watched = page => page.evaluate(() => {
  const shown = () => document.querySelector('.start-steps h2')?.textContent
  window.missed = []; window.headings = [shown()]
  new MutationObserver(() => {
    for (const part of ['.start-steps', '.row.user .bubble']) if (!document.querySelector(part)) window.missed.push(part)
    if (document.querySelector('.gone')) window.missed.push(document.querySelector('.gone').textContent)
    if (shown() !== window.headings.at(-1)) window.headings.push(shown())
  }).observe(document.body, { childList: true, characterData: true, subtree: true })
})
/** Has something happen to a start just before the page's next request to `path` is answered, as from another tab. */
export const meanwhile = (page, path, happens) => page.route(path, route => { happens(); return route.fallback() }, { times: 1 })
/** Where everything on the card is, to see that nothing moved. */
export const places = card => card.evaluate(node => [node, ...node.querySelectorAll('h2, li, .mark, .text, .foot, button')].map(item => { const { x, y, width, height } = item.getBoundingClientRect(); return [item.className || item.tagName, x, y, width, height].join(' ') }))
export const tops = card => rows(card).evaluateAll(items => items.map(item => Math.round(item.getBoundingClientRect().top * 10) / 10))

/** What holds in every state: nothing runs out of the card or the page, and no text is smaller than the page's least. */
export async function fits(page, card, what) {
  const out = await card.evaluate(card => {
    const edge = card.getBoundingClientRect(), wide = innerWidth, bad = []
    if (document.documentElement.scrollWidth > wide) bad.push(`the page is ${document.documentElement.scrollWidth} wide`)
    if (edge.left < 0 || edge.right > wide) bad.push(`the card is at ${edge.left} to ${edge.right}`)
    for (const item of card.querySelectorAll('*')) {
      if (item.closest('.bar, .vh, .chat-status')) continue
      const box = item.getBoundingClientRect(), range = document.createRange()
      range.selectNodeContents(item)
      const right = Math.max(box.right, range.getBoundingClientRect().right)
      if (box.width && (right > edge.right + 0.5 || box.left < edge.left - 0.5)) bad.push(`${item.tagName}.${item.className} reaches ${right} of ${edge.right}`)
      // A time may stand on two lines, "1 min" and "21 s", and never leaves a number without its unit.
      if (item.matches('.time') && range.getClientRects().length > item.textContent.split(' ').length) bad.push(`${item.textContent} is broken up`)
      if (item.textContent.trim() && box.width && parseFloat(getComputedStyle(item).fontSize) < 14 && !item.closest('code')) bad.push(`${item.className} is ${getComputedStyle(item).fontSize}`)
    }
    return bad
  })
  expect(out, what).toEqual([])
}

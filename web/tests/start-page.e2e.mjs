// A start's page, /sessions?view=terminal&agent=…&start=…: its steps as a card and in a terminal's frame, in every state,
// at phone and desktop widths, light and dark; what its buttons send; that nothing on it moves but its clocks and its bar;
// the session's page around them, the row in the sidebar, and what is said once reet has let go of a start. Then what a
// person writes while it starts, and the page becoming the session's: nothing moves, and nothing that was written is lost.
// Then a terminal, which keeps the steps over its shell until they are put away.
// Then Change the setup: the form that it opens, and the start that takes the place of the old one with all that it held.
// REET_E2E_SHOTS names a directory for a picture of each state.
import { chromium, expect } from '@playwright/test'
import { contrastOf } from './helpers/contrast.mjs'
import { openWorkspace, terminalMachine, active } from './helpers/workspace.mjs'
import { OTHER_CODE, serveStarts, startView, stepsAt } from './helpers/starts.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const shots = process.env.REET_E2E_SHOTS

const vm = { agentId: 'v1', host: 'vm-42e0.studio' }
const refused = "GitHub has no acme/site that studio's sign-in can read."
const until = Date.now() + 7200000
const long = { machine: { agentId: 'a1', host: 'a-workstation-with-a-long-name-in-the-back-office-of-the-north-building' }, vm: { agentId: 'v1', host: 'vm-with-a-name-that-somebody-typed-and-never-shortened-afterwards.studio' }, repo: 'a-long-organisation-name-of-many-words/a-repository-whose-name-goes-on-and-on-without-any-end' }
// Every state a start's steps are drawn in. The ids are the names in hexadecimal, as a start's are.
const states = {
  code: {},
  failed: { state: 'failed', steps: stepsAt('code', { state: 'failed' }), code: 'invalid_repo', sentence: refused, canCopy: true },
  skills: { state: 'paused', vm, steps: stepsAt('skills', { state: 'paused' }), pause: { kind: 'skills', sentence: 'Its skills had not arrived.', until } },
  yolo: { state: 'paused', vm, steps: stepsAt('agent', { state: 'paused' }), pause: { kind: 'yolo', sentence: "That machine doesn't accept YOLO sessions.", until } },
  uncertain: { state: 'failed', vm, uncertain: true, steps: stepsAt('agent', { state: 'failed' }), sentence: 'reet lost touch with that machine and does not know what became of the session. Try again finds out.', session: { id: 's1', agentId: 'v1', title: 'Fix the flaky importer test' } },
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
const idOf = name => Buffer.from(name.padEnd(16, '.')).toString('hex')
const starts = () => Object.entries(states).map(([name, over]) => startView({ requestId: idOf(name), ...over }))
const machine = terminalMachine('a1', 'studio', true)
const attic = terminalMachine('a2', 'attic', true)
Object.assign(attic.capabilities, { launch: true, tools: ['claude'], vmMake: true, vmEnd: true })
const routes = { '/api/v2/terminal/machines': { machines: [machine] }, '/api/v2/terminal/status': active, '/api/v2/projects': { projects: [] }, '/api/v2/yolo': { allowed: false } }
const address = name => `${base}/sessions?view=terminal&agent=a1&start=${idOf(name)}`
// The machine of the sessions that starts turn into, which is a microVM: its chat's controls are live.
const guest = { ...terminalMachine('v1', 'vm-42e0.studio', true), parentId: 'a1' }
Object.assign(guest.capabilities, { acp: true, acpLiveControls: true, tools: ['opencode'], acpAgents: [{ tool: 'opencode', adapter: 'opencode', state: 'available', model: true }] })
const there = { ...routes, '/api/v2/settings/yolo': { allowed: false }, '/api/v2/terminal/machines': { machines: [machine], vms: [guest] } }
const theirs = { id: 's1', agentId: 'v1', title: 'Fix the flaky importer test' }, theirAddress = `${base}/sessions?view=terminal&agent=v1&session=s1`
const begun = (over, createdAt = Date.now() - 72000) => ({ state: 'started', vm, session: theirs, createdAt, steps: stepsAt('agent', { state: 'done', began: createdAt }), endedAt: createdAt + 72000, ...over })

async function open(options, name, held = starts()) {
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
const one = (name, over) => startView({ requestId: idOf(name), ...over })
const TITLE = 'Fix the flaky importer test', NOT_HELD = 'reet no longer holds this start. If its session began, it is under Sessions.'
const site = { id: 'p1', name: 'site', host: 'a1', machine: 'studio', dir: '/home/dev/site', isRepo: true, baseBranch: 'main', worktreeDefault: 'inherit', pullLatest: 'inherit', colour: 'green', defaultTool: '', defaultModel: '', hasStarterPrompt: false, note: '', position: 0, version: 1, createdAt: 1, updatedAt: 1 }
const working = (id, title, over) => ({ id, agentId: 'a1', title, state: 'running', attention: 'working', createdAt: Date.now() - 7200000, updatedAt: Date.now() - 60000, exitCode: null, tool: 'opencode', structured: true, projectId: 'p1', ...over })
/** The session that a start turns into, with the chat's stream, which `says` speaks for. */
const its = over => working('s1', TITLE, { agentId: 'v1', projectId: null, createdAt: Date.now(), ...over })
const streamed = page => page.addInitScript(() => {
  window.EventSource = class {
    heard = {}
    constructor() { window.chatStream = this; setTimeout(() => this.onopen?.({}), 0) }
    addEventListener(type, hear) { (this.heard[type] ??= []).push(hear) }
    close() {}
  }
})
const says = async (page, ...events) => {
  await page.waitForFunction(() => window.chatStream)
  await page.evaluate(events => { for (const [type, data] of events) for (const hear of window.chatStream.heard[type] ?? []) hear({ data: JSON.stringify(data) }) }, events)
}
const chatOf = (text = startView().launch.prompt) => [['reset', { truncated: false }], ['chat', { seq: 1, kind: 'user', text }], ['chat', { seq: 2, kind: 'status', state: 'working' }]]
const talk = { routes: there, before: streamed }
/** The same, where the box of the session's chat has a draft from before. */
const drafted = draft => ({ ...talk, before: async page => {
  await streamed(page)
  if (draft) await page.addInitScript(chat => {
    if (sessionStorage.drafted) return
    sessionStorage.drafted = 'once'
    localStorage['reet.drafts.v1'] = JSON.stringify([{ u: 1, s: 's1', at: Date.now(), chat }])
  }, draft)
} })
/** The drafts that the browser keeps: of what, and the text. */
const keptOf = page => page.evaluate(() => JSON.parse(localStorage['reet.drafts.v1'] ?? '[]').map(one => [one.s, one.chat]))
const under = (draft, text) => draft ? `${draft}\n\n${text}` : text
const boxOf = page => page.getByRole('textbox', { name: 'Message OpenCode', exact: true })
const queuedOf = page => page.locator('.start-view').getByRole('region', { name: 'Queued messages' })
const lineOf = page => page.locator('.chat-pane .start-ready')
/** Keeps every place that the parts which must stand still have had, once a frame, and whether one was missing. */
const recorded = page => page.evaluate(() => {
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
const travelled = page => page.evaluate(() => {
  cancelAnimationFrame(window.looking)
  return Object.fromEntries(Object.entries(window.places).map(([name, all]) => {
    const from = all[0].split(',').map(Number)
    return [name, Math.max(...all.map(at => at.includes('of them') ? Infinity : Math.max(...at.split(',').map((n, i) => Math.abs(n - from[i])))))]
  }))
})
/** Answers for the shell of a session: what is typed in it, and the sizes that it has, the first with its ticket. */
async function shelled(page) {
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
const ran = (state = 'done', began = Date.now() - 48000) => [['machine', 31], ['code', 16], ['shell', 1]].map(([name, took]) =>
  name === 'shell' && state === 'running' ? { name, state, stage: 'starting', began } : { name, state: 'done', began, ended: began += took * 1000 })
const itsShell = { id: 's1', agentId: 'v1', title: 'Terminal · site', state: 'running', createdAt: Date.now(), updatedAt: Date.now(), exitCode: null, tool: '' }
const plain = over => one('shell', { ...states.shell, title: itsShell.title, vm, steps: ran('running'), ...over })
const opens = (steps = ran()) => ({ state: 'started', steps, createdAt: steps[0].began, endedAt: steps.at(-1).ended, session: { id: 's1', agentId: 'v1', title: itsShell.title } })
/** Its page as it stands, or with `opened` once its shell is open: what is over the shell, and the pane that the shell is in. */
async function terminal(options, opened = false, held = [plain()]) {
  let shell
  const page = await open({ width: 1440, session: itsShell, ...options, routes: { ...there, '/api/v2/terminal/commands': { commands: [] } }, before: async page => { await options.before?.(page); shell = await shelled(page) } }, 'shell', held)
  const over = page.page.locator('.stage > .start-ready'), pane = page.page.locator('.stage > .pane')
  const lives = () => expect(pane).toHaveAttribute('data-connection-state', 'live')
  const sent = n => expect.poll(() => shell.sizes.length).toBe(n), rowsSent = () => shell.sizes.map(size => size.rows)
  if (opened) { page.step('shell', opens()); await lives() }
  return { ...page, shell, over, pane, lives, sent, rowsSent, show: button(over, 'Show steps'), hide: button(over, 'Hide steps'), away: button(over, 'Put the steps away') }
}
/** A large screen, for a window on it that is made small: the page takes the browser's window for the whole screen here. */
const large = page => page.addInitScript(() => { for (const [side, size] of [['width', 1440], ['height', 900]]) Object.defineProperty(screen, side, { get: () => size }) })
/** Waits until the page has gone on from the answer of `asked`. */
const taken = async (page, asked) => { await (await asked).finished(); await page.evaluate(() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)))) }
/** Opens a shell by its row under the machine. */
const openShell = (page, title) => page.getByRole('list', { name: 'Shells on studio' }).getByRole('button', { name: `Open ${title}`, exact: true }).click()
const inShell = page => expect.poll(() => page.evaluate(() => document.activeElement?.matches('.stage > .pane .xterm-helper-textarea'))).toBe(true)
/** The rows of the shell that are in view. */
const rowsSeen = page => page.evaluate(() => { const grid = document.querySelector('.xterm-screen').getBoundingClientRect(); return Math.floor(document.querySelector('.screen').clientHeight / (grid.height / document.querySelectorAll('.xterm-rows > div').length) + 0.01) })
/** Whether the lower edge of the steps is shaded, as it is while more of them are under it: it is not the ground beside them. */
async function shaded(page, steps) {
  const { x, y, width, height } = await steps.boundingBox(), strip = x => page.screenshot({ clip: { x, y: y + height - 2, width: 20, height: 2 } })
  return !(await strip(x + width - 130)).equals(await strip(x + width + 10))
}
/** Light and dark: the ground of what is over a shell is the shell's, and all of its text is read easily on it. */
async function readable(page, over) {
  for (const theme of ['dark', 'light']) {
    await page.evaluate(theme => { document.documentElement.dataset.theme = theme }, theme)
    await expect.poll(async () => { const [{ ground, least }, frame] = await Promise.all([over, page.locator('.stage > .pane .screen-frame')].map(contrastOf)); return [least >= 4.5, `${ground}` === `${frame.ground}`] }, theme).toEqual([true, true])
  }
}
const sessions = [working('s-tidy', 'Tidy the import screen'), working('s-store', 'Review the store layer', { tool: 'claude', projectId: null, createdAt: Date.now() - 7201000 })] // the older one, so first
const picture = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==', 'base64')
/** A picture as high as a bubble lets one be. */
async function tall() {
  const page = await browser.newPage()
  const url = await page.evaluate(() => { const canvas = document.createElement('canvas'); canvas.width = canvas.height = 600; return canvas.toDataURL() })
  await page.close()
  return Buffer.from(url.split(',')[1], 'base64')
}
/** The row of a start or a session in the sidebar, and what is on the page's header. */
const rowOf = (page, title = TITLE) => page.locator('#terminal-sessions nav[aria-label="Terminal sessions"] li').filter({ has: page.getByRole('button', { name: new RegExp(`^${title}`) }) })
const pill = page => page.locator('.session-screen .pill')
/** The sidebar's groups: the heading of each, and its rows. */
const groupsOf = page => page.locator('#terminal-sessions nav[aria-label="Terminal sessions"] section').evaluateAll(all => all.map(group => [group.querySelector('h2 .fold')?.textContent.trim() ?? '', ...[...group.querySelectorAll('li strong')].map(title => title.textContent)]))
const factsOf = page => page.locator('#session-details-panel dl > div').evaluateAll(all => all.map(row => [...row.children].map(item => item.textContent.trim())))
/** The colours of the tokens, as the page computes them. */
const token = (page, name) => page.evaluate(name => { const probe = document.body.appendChild(document.createElement('i')); probe.style.color = `var(${name})`; const { color } = getComputedStyle(probe); probe.remove(); return color }, name)
const rows = card => card.locator('ol > li')
const button = (card, name) => card.getByRole('button', { name, exact: true })
/** The buttons of the card, in order. */
const buttons = card => card.getByRole('button').allTextContents()
/** Keeps the headings that the steps have had, and each time the steps or the message left the page or the start was said to be gone. */
const watched = page => page.evaluate(() => {
  const shown = () => document.querySelector('.start-steps h2')?.textContent
  window.missed = []; window.headings = [shown()]
  new MutationObserver(() => {
    for (const part of ['.start-steps', '.row.user .bubble']) if (!document.querySelector(part)) window.missed.push(part)
    if (document.querySelector('.gone')) window.missed.push(document.querySelector('.gone').textContent)
    if (shown() !== window.headings.at(-1)) window.headings.push(shown())
  }).observe(document.body, { childList: true, characterData: true, subtree: true })
})
/** Has something happen to a start just before the page's next request to `path` is answered, as from another tab. */
const meanwhile = (page, path, happens) => page.route(path, route => { happens(); return route.fallback() }, { times: 1 })
/** Where everything on the card is, to see that nothing moved. */
const places = card => card.evaluate(node => [node, ...node.querySelectorAll('h2, li, .mark, .text, .foot, button')].map(item => { const { x, y, width, height } = item.getBoundingClientRect(); return [item.className || item.tagName, x, y, width, height].join(' ') }))
const tops = card => rows(card).evaluateAll(items => items.map(item => Math.round(item.getBoundingClientRect().top * 10) / 10))

/** What holds in every state: nothing runs out of the card or the page, and no text is smaller than the page's least. */
async function fits(page, card, what) {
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

try {
  for (const [width, theme] of [[390, 'light'], [390, 'dark'], [1440, 'light'], [1440, 'dark']]) {
    const phone = width === 390
    const { context, page, state, errors, card, step } = await open({ width, theme, touch: phone }, 'code')
    const see = async name => {
      await page.goto(address(name))
      await expect(card.locator('h2')).not.toHaveText('')
      if (shots) { await page.waitForTimeout(250); await page.screenshot({ path: `${shots}/${name}-${width}-${theme}.png` }) }
      await fits(page, card, `${name} at ${width} ${theme}`)
      // The marks are pictures of what the words say, so they are not read out.
      expect(await card.locator('.mark:not([aria-hidden=true]), .bar:not([aria-hidden=true])').count()).toBe(0)
    }
    const row = i => rows(card).nth(i)
    const at = (i, mark, text, time) => Promise.all([
      mark === '✓' ? expect(row(i).locator('.mark .status-tick')).toBeVisible() : expect(row(i).locator('.mark')).toHaveText(mark),
      expect(row(i).locator('.text')).toHaveText(text), time ? expect(row(i).locator('.time')).toHaveText(time) : expect(row(i).locator('.time')).toHaveCount(0)])
    const heading = (text, whole) => Promise.all([expect(card.getByRole('heading', { level: 2 })).toHaveText(text), whole ? expect(card.locator('.whole')).toHaveText(whole) : expect(card.locator('.whole')).toHaveCount(0)])

    await see('code')
    await heading('Getting OpenCode ready', /^0:(4[89]|5\d)$/)
    await expect(rows(card)).toHaveCount(4)
    await at(0, '✓', 'A reet microVM is running on studio', '21 s')
    await at(1, '2', 'Cloning acme/site from GitHub…', /^0:(2[789]|3\d)$/)
    await at(2, '3', 'Fetch your skills')
    await at(3, '4', 'Start OpenCode and send your prompt')
    await expect(row(1)).toHaveAttribute('aria-current', 'step')
    await expect(card.locator('.bar')).toHaveCount(1)
    await expect(row(1).locator('.bar')).toBeVisible()
    for (const [i, name] of ['Machine', 'Code', 'Skills', 'Agent'].entries()) { await expect(row(i).locator('.name')).toHaveText(name); await expect(row(i).locator('.name')).toBeVisible({ visible: !phone }) }
    await expect(card.locator('.foot')).toContainText("You can leave this page. reet carries on, and tells you if it can't start.")
    expect(await buttons(card)).toEqual(['Stop'])
    if (!phone) expect((await card.boundingBox()).width).toBe(704)
    // Wide enough for the columns of a pipeline's start, which it does not ask for, it keeps its rows: from its left, the
    // places of each row's mark, name, sentence and time, and the bar under the row at work.
    if (!phone) expect(await card.locator('ol').evaluate(list => {
      const { x, y } = list.getBoundingClientRect(), at = (item, side) => Math.round(item.getBoundingClientRect()[side])
      return [...list.children].map(row => [at(row, 'y') - Math.round(y), at(row, 'width'), at(row, 'height'), getComputedStyle(row, '::after').content, ...[...row.children].map(item => `${item.className.split(' ')[0]} ${at(item, 'x') - Math.round(x)}`)])
    })).toEqual([
      [0, 658, 28, 'none', 'mark 0', 'name 42', 'text 116', 'time 566'], [46, 658, 28, 'none', 'mark 0', 'name 42', 'text 116', 'time 566', 'bar 42'],
      [92, 658, 28, 'none', 'mark 0', 'name 42', 'text 116'], [138, 658, 28, 'none', 'mark 0', 'name 42', 'text 116']])

    await see('failed')
    await heading('OpenCode did not start', 'Nothing was sent to it')
    await at(0, '✓', 'A reet microVM started on studio', '21 s')
    await at(1, '!', refused, '27 s')
    await at(2, '3', 'Fetch your skills')
    await expect(card.getByText(refused)).toHaveCount(2) // on the card, and once for a screen reader
    expect(await buttons(card)).toEqual(['Try again', 'Copy my folder instead', 'Change the setup', 'Dismiss'])
    await expect(button(card, 'Try again')).toHaveClass(/primary/)
    await expect(card.getByRole('group', { name: refused })).toBeVisible()
    await expect(card.locator('.foot')).toHaveText('Your prompt and choices are kept for 24 hours, or until reet restarts.')

    await see('skills')
    await heading('Getting OpenCode ready', /^\d:\d\d$/)
    await at(2, '!', 'Its skills had not arrived.', /^\d:\d\d$/)
    expect(await buttons(card)).toEqual(['Start without them', 'Stop'])
    await expect(card.getByRole('group', { name: 'Its skills had not arrived.' })).toBeVisible()
    // It waits for the person, so it does not say that it carries on.
    await expect(card).not.toContainText('You can leave this page')

    await see('yolo')
    await at(0, '✓', 'vm-42e0 is running on studio', '21 s')
    await at(3, '!', "That machine doesn't accept YOLO sessions.", /^\d:\d\d$/)
    expect(await buttons(card)).toEqual(['Start, asking me first', 'Stop'])

    await see('uncertain')
    await heading('reet lost touch with studio', '1 min 1 s')
    await expect(card).not.toContainText('Nothing was sent to it')
    expect(await buttons(card)).toEqual(['Try again', 'Sessions', 'Dismiss'])
    await expect(card.locator('.foot')).toHaveText('Your prompt and choices are kept for 24 hours, or until reet restarts.') // a session may be running in vm-42e0

    await see('stopped')
    await heading('Stopped before OpenCode started', '52 s')
    await at(0, '✓', 'vm-42e0 started on studio', '21 s')
    await expect(card.locator('.foot')).toContainText('vm-42e0 is still on studio: destroy it on Machines.')
    expect(await buttons(card)).toEqual(['Change the setup', 'Dismiss'])

    await expect(card.getByRole('status')).toHaveText('Stopped before OpenCode started. vm-42e0 is still on studio: destroy it on Machines.')

    await see('stopping')
    await heading('Stopping…', /^\d:\d\d$/)
    await at(2, '3', 'Fetching your skills…', /^\d:\d\d$/)
    await expect(card.locator('.foot')).toHaveText('You can leave this page. reet carries on.')
    expect(await buttons(card)).toEqual([])

    await see('skipped')
    await at(2, '·', 'Started without your skills', '4 s')
    await at(3, '4', 'Starting OpenCode…', /^\d:\d\d$/)
    expect(await buttons(card)).toEqual([]) // its session is asked for, so it is too late to stop

    await see('trust')
    await expect(card.locator('.foot')).toHaveText('Your prompt and choices are kept for 24 hours, or until reet restarts. vm-42e0 goes about half an hour after it was made.')
    await expect(row(3).locator('code')).toHaveText(states.trust.detail)
    expect(await buttons(card)).toEqual(['Change the setup', 'Dismiss'])
    await expect(card).not.toContainText('Nothing was sent to it') // it got as far as the agent

    await see('remade')
    await expect(row(0)).toContainText('The microVM from before had gone, so reet made another.')
    await see('long')
    await see('longcode')

    await see('agent')
    await expect(card.locator('.foot')).toHaveText('You can leave this page. reet carries on.')
    expect(await buttons(card)).toEqual([])

    // A terminal's frame: the same rows, on the terminal's own colours, which follow the app until somebody chooses.
    await see('terminal')
    await at(0, '✓', 'A reet microVM is running on studio', '21 s')
    await at(1, '2', 'Cloning acme/site from GitHub…', /^\d:\d\d$/)
    expect(await buttons(card)).toEqual(['Stop'])
    const look = await card.evaluate(node => { const { backgroundColor, fontFamily } = getComputedStyle(node); return { backgroundColor, fontFamily } })
    expect(look.backgroundColor).toBe(theme === 'dark' ? 'rgb(25, 28, 24)' : 'rgb(251, 249, 245)')
    expect(look.fontFamily).toContain('Mono')
    await see('termfail')
    expect(await buttons(card)).toEqual(['Try again', 'Copy my folder instead', 'Change the setup', 'Dismiss'])
    await see('termlong')
    await see('shell')
    await heading('Getting the terminal ready', /^\d:\d\d$/)
    await expect(rows(card)).toHaveCount(3)
    await at(2, '3', 'Start the terminal')
    await expect(card.locator('.foot p')).toHaveText("The shell's prompt appears here. You can leave this page. reet carries on, and tells you if it can't start.")
    step('shell', { state: 'failed', steps: stepsAt('code', { state: 'failed', names: ['machine', 'code', 'shell'] }), code: 'invalid_repo', sentence: refused })
    await expect(card.locator('.foot')).toHaveText('Your choices are kept for 24 hours, or until reet restarts.')

    expect(errors).toEqual([])
    expect(state.unexpected).toEqual([])
    await context.close()
  }

  // Nothing moves when a clock ticks, when a step ends, when Stop goes or when reet cannot be reached: each row stays where
  // it was, and the card is as high as it was.
  await Promise.all([390, 820, 1440].flatMap(width => [true, false].map(async structured => {
    const { context, page, card, step } = await open({ width, touch: width < 1440 }, 'code', [startView({ requestId: idOf('code'), structured, createdAt: Date.now() - 48000 })])
    const what = `${width} px, ${structured ? 'card' : 'terminal'}`, foot = card.locator('.foot')
    const time = rows(card).nth(1).locator('.time'), before = await places(card), was = await time.textContent()
    await expect(time).not.toHaveText(was)
    const next = await time.textContent()
    await expect(time).not.toHaveText(next)
    expect(await places(card), `${what}: a tick`).toEqual(before)
    const began = Date.now() - 108000, high = async () => [(await card.boundingBox()).height, (await foot.boundingBox()).height]
    let lost = false
    await page.route(/\/api\/v2\/terminal\/starts\//, route => lost ? route.abort() : route.fallback())
    for (const host of ['PROD_Snicket', 'Marias-MacBook-Pro-2.local', 'DESKTOP-4F7K2QX.localdomain', long.machine.host]) {
      let top, height
      // Its first row has a sentence for each stage, and one more once the microVM has a name.
      const [starting, connecting, running, named] = [`Starting a reet microVM on ${host}…`, 'Waiting for the microVM to connect…', `A reet microVM is running on ${host}`, `vm-42e0 is running on ${host}`]
      for (const [at, words] of [['machine', starting], ['machine', connecting], ['code', running], ['code', named], ['skills', named], ['agent', named]]) {
        const steps = stepsAt(at, { began })
        if (words === connecting) steps[0].stage = 'connect'
        if (at !== 'machine') steps[0].ended = began + 81000 // over a minute, which takes two lines on a phone
        step('code', { machine: { agentId: 'a1', host }, vm: words === named ? vm : undefined, steps })
        await expect(rows(card).nth(['machine', 'code', 'skills', 'agent'].indexOf(at))).toHaveAttribute('aria-current', 'step')
        await expect(rows(card).first().locator('.text')).toHaveText(words)
        if (words === starting) [top, height] = [await tops(card), await high()]
        expect([await tops(card), await high()], `${what}: ${words} (${at})`).toEqual([top, height])
        if (host !== 'PROD_Snicket' || words !== running && at !== 'agent') continue
        lost = true
        await expect(foot).toContainText('reet cannot be reached. Trying again…')
        expect([await tops(card), await high()], `${what}, ${host}: lost at ${at}`).toEqual([top, height])
        lost = false
        await expect(foot).toContainText('You can leave this page.')
      }
      await expect(button(card, 'Stop')).toHaveCount(0)
    }
    await context.close()
  })))

  // A computer whose clock is five minutes off, either way, shows the server's times.
  for (const off of [300000, -300000]) {
    const { context, card } = await open({ width: 1440, before: page => page.addInitScript(by => { const now = Date.now; Date.now = () => now() + by }, off) }, 'code', [startView({ requestId: idOf('code') })])
    await expect(rows(card).nth(1).locator('.time')).toHaveText(/^0:(2[789]|3\d)$/)
    await expect(card.locator('.whole')).toHaveText(/^0:(4[89]|5\d)$/)
    await context.close()
  }

  // A screen reader hears a step once: not its clock, and not a new stage of the same step.
  {
    const { context, page, card, step } = await open({ width: 1440 }, 'code', [startView({ requestId: idOf('code'), steps: stepsAt('machine') })])
    const live = page.locator('.start-steps [role=status]')
    await expect(live).toHaveCount(1)
    await expect(live).toHaveText('Starting a reet microVM on studio…')
    await live.evaluate(node => { window.heard = []; new MutationObserver(() => window.heard.push(node.textContent)).observe(node, { childList: true, characterData: true, subtree: true }) })
    const machineAt = stepsAt('machine')
    step('code', { steps: [{ ...machineAt[0], stage: 'connect' }, ...machineAt.slice(1)] })
    await expect(rows(card).first().locator('.text')).toHaveText('Waiting for the microVM to connect…')
    step('code', { steps: stepsAt('code') })
    await expect(live).toHaveText('Cloning acme/site from GitHub…')
    await page.waitForTimeout(2200)
    step('code', states.failed)
    await expect(live).toHaveText(`OpenCode did not start. ${refused}`)
    expect(await page.evaluate(() => window.heard)).toEqual(['Cloning acme/site from GitHub…', `OpenCode did not start. ${refused}`])
    await context.close()
  }

  // A finger gets 44 px, and with reduced motion the bar stands still.
  {
    const { context, page, card } = await open({ width: 390, touch: true }, 'failed')
    for (const name of ['failed', 'skills', 'yolo', 'code', 'stopped', 'termfail', 'terminal']) {
      await page.goto(address(name))
      await expect(card.getByRole('button').first()).toBeVisible()
      for (const box of await card.getByRole('button').evaluateAll(all => all.map(one => one.getBoundingClientRect().height))) expect(box, name).toBeGreaterThanOrEqual(44)
    }
    await page.goto(address('code'))
    const moving = () => card.locator('.bar > span').evaluate(node => getComputedStyle(node).animationName)
    expect(await moving()).not.toBe('none')
    await page.emulateMedia({ reducedMotion: 'reduce' })
    expect(await moving()).toBe('none')
    await context.close()
  }

  // A button that goes by itself takes no focus with it: the box that comes has it, or the heading. It is never taken from
  // anything outside the card.
  {
    const { context, page, card, step } = await open({ width: 1440 }, 'code')
    const heading = card.getByRole('heading', { level: 2 }), slow = { timeout: 9000 } // a paused start is read every 5 s
    const cloning = { state: 'starting', pause: undefined, vm: undefined, steps: stepsAt('code') }
    const again = async () => { step('code', cloning); await page.goto(address('code')); await button(card, 'Stop').focus() }
    await again()
    step('code', { steps: stepsAt('agent') })
    await expect(heading).toBeFocused()
    await again()
    step('code', states.failed)
    await expect(button(card, 'Try again')).toBeFocused()
    await again()
    step('code', states.skills)
    await expect(button(card, 'Start without them')).toBeFocused()
    step('code', { ...cloning, vm, steps: stepsAt('agent') })
    await expect(heading).toBeFocused(slow)
    await again()
    const outside = page.getByRole('button', { name: 'New session', exact: true })
    await outside.focus()
    step('code', states.failed)
    await expect(button(card, 'Try again')).toBeVisible()
    await expect(outside).toBeFocused()
    await context.close()
  }

  // The buttons: what each sends, with the keyboard, and where the focus is afterwards.
  {
    const { context, page, card, seen, step, errors } = await open({ width: 1440 }, 'skills')
    const heading = card.getByRole('heading', { level: 2 })
    await button(card, 'Start without them').focus()
    await page.keyboard.press('Enter')
    await expect(rows(card).nth(2).locator('.text')).toHaveText('Started without your skills')
    await expect(rows(card).nth(3)).toHaveAttribute('aria-current', 'step')
    expect(seen.answers).toEqual([{ id: idOf('skills'), pause: 'skills' }])
    await expect(heading).toBeFocused()

    // The answer to a press does not have what the start was asked with, and the words that say so stay.
    await page.goto(address('code'))
    const last = rows(card).nth(3).locator('.text')
    await last.evaluate(node => { window.words = []; new MutationObserver(() => window.words.push(node.textContent.trim())).observe(node, { childList: true, characterData: true, subtree: true }) })
    await button(card, 'Stop').press('Enter')
    await expect(heading).toHaveText('Stopping…')
    await expect(heading).toBeFocused()
    await expect(last).toHaveText('Start OpenCode and send your prompt')
    expect(await page.evaluate(() => window.words)).toEqual([])
    expect(await buttons(card)).toEqual([])
    expect(seen.stops).toEqual([idOf('code')])
    step('code', { state: 'stopped', steps: stepsAt('code', { state: 'stopped' }) })
    await expect(heading).toHaveText('Stopped before OpenCode started')

    // Too late to stop: its row says that the session is starting, and there is no error.
    step('code', { state: 'starting', steps: stepsAt('code') })
    await page.goto(address('code'))
    await meanwhile(page, /\/stop$/, () => step('code', { steps: stepsAt('agent') }))
    await button(card, 'Stop').click()
    await expect(rows(card).nth(3).locator('.text')).toHaveText('Starting OpenCode…')
    await expect(button(card, 'Stop')).toHaveCount(0)
    await expect(page.getByRole('alert')).toHaveCount(0)

    // Answered in another tab first: the page shows what became of it, and no error.
    await page.goto(address('yolo'))
    await meanwhile(page, /\/answer$/, () => step('yolo', { state: 'starting', pause: undefined, steps: stepsAt('agent') }))
    await button(card, 'Start, asking me first').click()
    await expect(rows(card).nth(3)).toHaveAttribute('aria-current', 'step')
    await expect(page.getByRole('alert')).toHaveCount(0)

    await page.goto(address('failed'))
    await button(card, 'Dismiss').click()
    await expect(page).toHaveURL(`${base}/sessions?view=terminal`)
    await expect(card).toHaveCount(0)
    expect(seen.dismissed).toEqual([idOf('failed')])
    expect(errors).toEqual([])
    await context.close()
  }

  // A read that fails is said on the page, the first one too, which has no card yet to say it on: a connection that is
  // lost, or a server that is down, in one sentence, and what reet refuses in its own.
  {
    const { context, page, card } = await open({ width: 390, touch: true }, 'code', [startView({ requestId: idOf('code') })])
    const cut = route => route.abort(), down = route => route.fulfill({ status: 500, body: 'no' })
    const refuse = route => route.fulfill({ status: 403, json: { error: 'terminal access requires an active browser session' } })
    let answer = route => route.fallback()
    await page.route(/\/api\/v2\/terminal\/starts\//, route => answer(route))
    for (const [fails, words] of [[cut, 'reet cannot be reached. Trying again…'], [down, 'reet cannot be reached. Trying again…'], [refuse, 'Terminal access requires an active browser session.']]) {
      answer = route => route.fallback()
      await expect(card.locator('.foot')).toContainText('You can leave this page.')
      answer = fails
      await expect(card.locator('.foot')).toContainText(words)
      await page.goto(address('code'))
      await expect(page.locator('.start-stage').getByRole('status')).toHaveText(words)
      await expect(card).toHaveCount(0)
      answer = route => route.fallback()
      await expect(card).toBeVisible()
    }
    await context.close()
  }

  // The page is its session's: the header with the title and its line, the pill, the prompt with its pictures as the
  // first message, the steps under it and the facts in the panel. Nothing of it is a session yet: none is marked as seen,
  // no setting is read for one, and no button of one is there.
  for (const [width, theme] of [[390, 'light'], [1440, 'dark']]) {
    const phone = width === 390, asked = []
    const { context, page, card, state, errors, step } = await open({ width, theme, touch: phone, sessions, routes: { ...routes, '/api/v2/folder-projects': { projects: [site], savedWaiting: 0 } }, before: async page => {
      await page.route(/\/images\/\d$/, route => route.fulfill({ contentType: 'image/png', body: picture }))
      page.on('request', request => asked.push(new URL(request.url()).pathname))
    } }, 'page', [one('page', { images: [{ mime: 'image/png', size: 70 }, { mime: 'image/png', size: 70 }] })])
    const screen = page.locator('.session-screen'), bubble = page.locator('.row.user .bubble')
    await expect(screen.getByRole('heading', { name: TITLE })).toBeVisible()
    await expect(pill(page)).toHaveText('Starting')
    await expect(pill(page)).toHaveAttribute('data-status', 'starting')
    await expect(page).toHaveTitle(`Starting · ${TITLE} · site · reet.sh`)
    if (!phone) await expect(screen.locator('.sub')).toHaveText('OpenCode on studio · reet microVM · deepseek-v4.1-flash')
    await expect(bubble).toHaveText(startView().launch.prompt)
    await expect(bubble.getByRole('button', { name: /^Preview picture \d$/ })).toHaveCount(2)
    await bubble.getByRole('button', { name: 'Preview picture 2' }).click()
    await expect(page.getByRole('dialog', { name: 'Image preview: picture 2' })).toBeVisible()
    await page.keyboard.press('Escape')
    const said = await bubble.boundingBox(), steps = await card.boundingBox()
    expect(steps.y).toBeGreaterThan(said.y + said.height)
    for (const name of ['Session actions', 'Ask Gaffer', 'Chat', 'Terminal']) await expect(screen.getByRole('button', { name, exact: true })).toHaveCount(0)
    await expect(screen.getByRole('toolbar')).toHaveCount(0)
    expect(asked.filter(path => /\/seen$|\/yolo$|\/chat\//.test(path))).toEqual([])
    await fits(page, card, `the page at ${width}`)

    // The panel is where the session's is, by the same button. A phone has it behind Exit focus, as for a session.
    if (phone) await screen.getByRole('button', { name: 'Exit focus mode' }).click()
    await screen.getByRole('button', { name: 'Session details panel' }).click()
    const panel = page.locator('#session-details-panel')
    const facts = () => factsOf(page)
    await expect(panel.getByRole('heading', { name: "Where it's working" })).toBeVisible()
    await expect.poll(facts).toEqual([['Machine', 'Not known yet'], ['On', 'studio'], ['Project', 'site'], ['Branch', 'Not known yet']])
    await expect(panel.locator('.bar')).toHaveCount(2)
    await expect(panel.getByRole('heading', { name: 'Changed files' })).toBeVisible()
    await expect(panel).toContainText('Shown once the code is there.')
    step('page', { vm, projectId: 'p9', steps: stepsAt('skills'), launch: { ...startView().launch, base: 'develop' } })
    await expect.poll(facts).toEqual([['Machine', 'vm-42e0'], ['On', 'studio'], ['Project', 'site'], ['Branch', 'develop']])
    if (phone) {
      await panel.getByRole('button', { name: 'Close details' }).click()
      await expect(panel).toBeHidden()
      await screen.getByRole('link', { name: 'Back to sessions' }).click()
      await expect(page).toHaveURL(`${base}/sessions`)
    }
    expect(errors).toEqual([])
    expect(state.unexpected).toEqual([])
    await context.close()
  }

  // The facts of the other kinds of start: the machine itself, an empty microVM that has no branch, a folder of its own.
  {
    const { context, page, step } = await open({ width: 1440 }, 'facts', [one('facts', { where: 'machine', projectId: 'p1' })])
    await page.getByRole('button', { name: 'Session details panel' }).click()
    const facts = () => factsOf(page)
    await expect.poll(facts).toEqual([['Machine', 'studio'], ['Project', 'site'], ['Branch', 'Not known yet']])
    step('facts', { where: 'vm', repo: undefined, projectId: undefined, from: undefined, steps: stepsAt('machine', { names: ['machine', 'agent'] }) })
    await expect.poll(facts).toEqual([['Machine', 'Not known yet'], ['On', 'studio'], ['Project', 'None']])
    // A start with no Code step, as an empty microVM's, has no files to change; one with code has them.
    const files = page.locator('#session-details-panel').getByRole('heading', { name: 'Changed files' })
    step('facts', { tool: '', steps: stepsAt('machine', { names: ['machine', 'shell'] }) })
    await expect(files).toHaveCount(0)
    step('facts', { from: 'github', repo: 'acme/site', steps: stepsAt('machine', { names: ['machine', 'code', 'shell'] }) })
    await expect(files).toBeVisible()
    // A terminal in the machine's home folder brings no code either.
    step('facts', { where: 'machine', from: undefined, repo: undefined, steps: stepsAt('machine', { names: ['machine', 'shell'] }) })
    await expect(files).toHaveCount(0)
    await context.close()
  }

  // The row in the sidebar, where its session's will be: a start is found again there from any page, further on.
  {
    const { context, page, card, step, errors } = await open({ width: 1440, sessions, routes: { ...routes, '/api/v2/folder-projects': { projects: [site], savedWaiting: 0 } } }, 'code', [
      one('code', { createdAt: startView().createdAt - 2000 }), one('failed', { title: 'Raise the clone limit', ...states.failed, createdAt: startView().createdAt - 1000, repo: 'acme/tools' }), one('empty', { title: 'Try an idea', repo: undefined, from: undefined, tool: '', structured: false, steps: stepsAt('machine', { names: ['machine', 'shell'] }) })])
    const row = rowOf(page), failed = rowOf(page, 'Raise the clone limit'), empty = rowOf(page, 'Try an idea')
    const nav = page.locator('#terminal-sessions nav[aria-label="Terminal sessions"]'), dot = one => one.locator('.session-dot').evaluate(node => getComputedStyle(node).backgroundColor)
    const groups = () => groupsOf(page)
    // The address names the start, so the first session that runs there is not opened in its place.
    expect(page.url()).toBe(address('code'))
    await expect(row).toHaveClass(/selected/)
    await expect(row.getByRole('button')).toHaveAttribute('aria-current', 'true')
    await expect(row.getByRole('button')).toHaveAccessibleName(`${TITLE} on studio · reet microVM, chat, Starting · cloning`)
    await expect(row.locator('small')).toHaveText('Starting · cloning')
    expect(await dot(row)).toBe(await token(page, '--status-starting'))
    await expect(row.locator('.segments > *')).toHaveCount(4)
    expect(await row.locator('.segments > *').evaluateAll(all => all.map(one => one.className.split(' ')[0]))).toEqual(['done', 'running', 'waiting', 'waiting'])
    await expect(failed.locator('small')).toHaveText('Not started')
    expect(await dot(failed)).toBe(await token(page, '--status-failed'))
    await expect(failed.locator('.segments')).toHaveCount(0)
    await expect(empty.locator('small')).toHaveText('Starting · microVM')
    // A start has none of a session's actions, on the row or behind it.
    await expect(nav.getByRole('button', { name: `Actions for ${TITLE}` })).toHaveCount(0)
    await row.getByRole('button').click({ button: 'right' })
    await expect(page.getByRole('menu')).toHaveCount(0)

    // Under its repository's name until its project is listed: the heading is the same when the code comes.
    const headed = [['site', 'Tidy the import screen'], ['site', TITLE], ['tools', 'Raise the clone limit'], ['No project', 'Review the store layer', 'Try an idea']]
    expect(await groups()).toEqual(headed)
    const high = async one => (await one.boundingBox()).height, tall = await high(row)
    step('code', { vm, projectId: 'p9', steps: stepsAt('skills') })
    await expect(row.locator('small')).toHaveText('Starting · skills')
    expect(await groups()).toEqual(headed)
    expect(await high(row)).toBe(tall)
    expect(await high(row)).toBe(await high(rowOf(page, 'Tidy the import screen')))
    await page.getByRole('button', { name: /^View options/ }).click()
    const by = async name => { await page.getByRole('combobox', { name: 'Group sessions' }).selectOption(name); return groups() }
    expect(await by('machine')).toContainEqual(['studio · reet microVM', TITLE])
    expect(await by('none')).toEqual([['', 'Review the store layer', 'Tidy the import screen', TITLE, 'Raise the clone limit', 'Try an idea']])
    expect(await by('status')).toEqual([['running', 'Review the store layer', 'Tidy the import screen'], ['creating', TITLE, 'Try an idea'], ['not started', 'Raise the clone limit']])
    expect(await by('colour')).toEqual([['No colour', 'Review the store layer', 'Tidy the import screen', TITLE, 'Raise the clone limit', 'Try an idea']])
    await by('project')
    // Nothing about a start is kept in the browser.
    expect(await page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage }))).not.toContain('start:')

    // To a session and back, with the keyboard: the same start, further on, and the row says so at once.
    await rowOf(page, 'Tidy the import screen').getByRole('button').first().click()
    await expect(page).toHaveURL(/[?&]session=s-tidy/)
    expect(page.url()).not.toContain('start=')
    await expect(card).toHaveCount(0)
    await expect(row.locator('small')).toHaveText('Starting · skills')
    step('code', { steps: stepsAt('agent') })
    await row.getByRole('button').focus()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(address('code'))
    await expect(rows(card).nth(3)).toHaveAttribute('aria-current', 'step')
    await expect(page.locator('.row.user .bubble')).toHaveText(startView().launch.prompt)
    await expect(row.locator('small')).toHaveText('Starting · agent')
    await expect(rowOf(page, 'Tidy the import screen')).not.toHaveClass(/selected/)
    await failed.getByRole('button').click()
    await expect(page).toHaveURL(address('failed'))
    await expect(pill(page)).toHaveText('Not started')
    await expect(pill(page)).toHaveAttribute('data-status', 'failed')
    await expect(page).toHaveTitle('Not started · Raise the clone limit · tools · reet.sh')
    expect(errors).toEqual([])

    // The narrow rail has it too.
    await page.getByRole('button', { name: 'Shrink sessions to a mini rail' }).click()
    const rail = page.locator('#terminal-sessions.session-rail').getByRole('button', { name: new RegExp(`^${TITLE}`) })
    await expect(rail).toHaveAttribute('data-status', 'starting')
    await rail.click()
    await expect(page).toHaveURL(address('code'))
    await context.close()
  }

  // A copy of a saved project gets a project of its own in its microVM, which is not listed for a while. What it is called
  // stays the same all the way, in the steps, the panel, the tab and the sidebar.
  {
    let projects = [site]
    const { context, page, card, step } = await open({ width: 1440, sessions, routes: { ...routes, '/api/v2/folder-projects': () => ({ projects, savedWaiting: 0 }) } }, 'copy',
      [one('copy', { vm, from: 'folder', repo: undefined, askedProjectId: 'p1', launch: { ...startView().launch, projectId: 'p1' } })])
    await page.getByRole('button', { name: 'Session details panel' }).click()
    const called = async code => {
      await expect(rows(card).nth(1).locator('.text')).toHaveText(code)
      await expect(page).toHaveTitle(`Starting · ${TITLE} · site · reet.sh`)
      expect((await factsOf(page))[2]).toEqual(['Project', 'site'])
      expect(await groupsOf(page)).toEqual([['site', 'Tidy the import screen'], ['site', TITLE], ['No project', 'Review the store layer']])
    }
    const own = page.locator('#terminal-sessions section').filter({ hasText: TITLE }).getByRole('button', { name: 'Actions for site' })
    await called('Copying site…')
    step('copy', { askedProjectId: undefined, projectId: 'p9', steps: stepsAt('skills') })
    await called('site is copied')
    await expect(own).toHaveCount(0)
    projects = [site, { ...site, id: 'p9', host: 'v1', position: 1 }]
    await page.getByRole('button', { name: 'Refresh status' }).click()
    await expect(own).toHaveCount(1)
    await called('site is copied')
    await context.close()
  }

  // A session is moved among sessions. A start that stands between them has no place in the order that is saved.
  for (const [who, way] of [['Newest', 'Move up'], ['Third', 'Move down']]) {
    const at = seconds => Date.now() - 100000 + seconds * 1000, theirs = ['First', 'Second', 'Third', 'Newest'].map((title, i) => working(title.toLowerCase(), title, { projectId: null, createdAt: at(i * 10) }))
    const { context, page } = await open({ width: 1440, sessions: theirs }, 'between', [one('between', { title: 'Between', ...states.failed, repo: undefined, createdAt: at(25) })])
    expect(await groupsOf(page)).toEqual([['No project', 'First', 'Second', 'Third', 'Between', 'Newest']])
    await page.getByRole('button', { name: `Actions for ${who}` }).click()
    await page.getByRole('menuitem', { name: way }).click()
    expect((await groupsOf(page))[0].filter(title => title !== 'Between'), way).toEqual(['No project', 'First', 'Second', 'Newest', 'Third'])
    const saved = await page.evaluate(() => Object.values(localStorage).flatMap(text => { try { return JSON.parse(text).order ?? [] } catch { return [] } }))
    expect(saved, way).toEqual(['first', 'second', 'newest', 'third'])
    await context.close()
  }

  // An address that names a session and a start opens the session, and only that.
  {
    const { context, page } = await openWorkspace(browser, { height: 900, width: 1440, routes })
    await serveStarts(page, { starts: [one('code')], sessions, machines: [machine] })
    await page.goto(`${address('code')}&session=s-tidy`)
    await expect(rowOf(page, 'Tidy the import screen')).toHaveClass(/selected/)
    await expect(rowOf(page)).not.toHaveClass(/selected/)
    expect(page.url()).toBe(`${base}/sessions?view=terminal&agent=a1&session=s-tidy`)
    await context.close()
  }

  // The title has its whole width before the line beside it has any, on a start's page and on its session's.
  for (const width of [1024, 1440]) {
    const mine = `${TITLE} in the date rows`, theirs = 'Tidy the import screen and its date rows'
    const { context, page } = await open({ width, sessions: [working('s-tidy', theirs, { model: 'anthropic/claude-sonnet-4-5' })] }, 'code', [one('code', { title: mine })])
    if (width === 1440) await page.getByRole('button', { name: 'Session details panel' }).click()
    const cut = () => page.locator('.session-screen .identity-row .heading').evaluate(node => {
      const title = node.querySelector('.title'), line = node.querySelector('.sub'), { width } = title.getBoundingClientRect(), beside = line.scrollWidth > line.clientWidth
      line.style.display = 'none'
      const lost = title.getBoundingClientRect().width - width
      line.style.display = ''
      return { lost, beside }
    })
    expect(await cut(), `a start at ${width}`).toEqual({ lost: 0, beside: width === 1440 })
    await rowOf(page, theirs).getByRole('button').first().click()
    await expect(page.locator('.session-screen .title')).toHaveText(theirs)
    expect(await cut(), `a session at ${width}`).toEqual({ lost: 0, beside: width === 1440 })
    await context.close()
  }

  // Its row gives way to its session's: there is never none of the two, and never both.
  {
    const { context, page, step } = await open({ ...talk, width: 1440, sessions, session: its() }, 'code', [one('code', { vm, steps: stepsAt('agent') })])
    const row = rowOf(page)
    await expect(row.locator('small')).toHaveText('Starting · agent')
    await page.evaluate(title => {
      window.counts = []
      const look = () => { const n = [...document.querySelectorAll('#terminal-sessions li strong')].filter(item => item.textContent === title).length; if (window.counts.at(-1) !== n) window.counts.push(n) }
      look(); new MutationObserver(look).observe(document.body, { childList: true, subtree: true })
    }, TITLE)
    step('code', { session: theirs })
    const listed = page.waitForResponse(/\/terminal\/sessions$/)
    await page.getByRole('button', { name: 'Refresh status' }).click()
    expect((await (await listed).json()).sessions).toHaveLength(3)
    await expect(row.locator('small')).toHaveText('Starting · agent')
    step('code', begun())
    await expect(row.getByRole('button', { name: `Actions for ${TITLE}` })).toHaveCount(1)
    expect(await page.evaluate(() => window.counts)).toEqual([1])
    await context.close()
  }

  // A reload shows the step that the start is at.
  {
    const { context, page, card, step } = await open({ width: 390, touch: true }, 'code', [one('code', { steps: stepsAt('machine') })])
    for (const [i, name] of ['machine', 'code', 'skills', 'agent'].entries()) {
      step('code', { vm: i > 1 ? vm : undefined, steps: stepsAt(name) })
      await page.reload()
      await expect(rows(card).nth(i)).toHaveAttribute('aria-current', 'step')
      await expect(pill(page)).toHaveText('Starting')
    }
    await context.close()
  }

  // Pictures are read before the steps under them are drawn, which then stand still. Slow ones are not waited for; one
  // that cannot be read has its name. Trying again keeps them.
  {
    const image = { mime: 'image/png', size: 70 }, high = await tall()
    let wait = 400
    const { context, page, card, seen } = await open({ width: 1440, before: async page => {
      await page.route(/\/images\/\d$/, async route => {
        await new Promise(done => setTimeout(done, wait))
        return /\/1$/.test(route.request().url()) ? route.fulfill({ status: 404 }) : route.fulfill({ contentType: 'image/png', body: high })
      })
      await page.addInitScript(() => {
        const { createObjectURL, revokeObjectURL } = URL, held = window.heldURLs = new Set()
        URL.createObjectURL = blob => { const url = createObjectURL(blob); held.add(url); return url }
        URL.revokeObjectURL = url => { held.delete(url); revokeObjectURL(url) }
      })
    } }, 'failed', [one('failed', { ...states.failed, images: [image] }), one('two', { title: 'Two pictures', images: [image, image] })])
    const bubble = page.locator('.row.user .bubble'), top = async () => (await card.boundingBox()).y
    const at = await top()
    expect((await bubble.getByRole('img').boundingBox()).height).toBe(238) // and its borders
    await page.waitForTimeout(300)
    expect(await top()).toBe(at)
    const url = await bubble.getByRole('img').getAttribute('src')
    await button(card, 'Try again').click()
    await expect(card.getByRole('heading', { level: 2 })).toHaveText('Getting OpenCode ready')
    await expect.poll(() => seen.retries.length).toBe(1)
    await expect(bubble.getByRole('img')).toHaveAttribute('src', url)
    await page.waitForTimeout(700) // longer than a picture takes here
    expect(await page.evaluate(() => [...window.heldURLs])).toEqual([await bubble.getByRole('img').getAttribute('src')])
    wait = 2500
    await rowOf(page, 'Two pictures').getByRole('button').click()
    await expect(page).toHaveURL(address('two'))
    await expect(bubble).toContainText('Picture 1Picture 2', { timeout: 2000 })
    await expect(card).toBeVisible()
    await expect(bubble.getByRole('button')).toHaveCount(1)
    await expect(bubble).toContainText('Picture 2')
    await context.close()
  }

  // Try again and Copy my folder instead go on with the new start in the old one's place. A press whose answer was lost
  // asks for the same new start again.
  {
    const { context, page, card, seen, errors } = await open({ width: 1440 }, 'failed', [one('failed', states.failed)])
    const heading = card.getByRole('heading', { level: 2 }), lost = [], shown = () => new URL(page.url()).searchParams.get('start')
    await page.route(/\/retry$/, route => { lost.push(route.request().postDataJSON()); return route.abort() }, { times: 1 })
    await button(card, 'Try again').click()
    await expect(page.getByRole('alert')).toContainText("That didn't reach reet. Check your connection, then try again.")
    expect(page.url()).toBe(address('failed'))
    await button(card, 'Try again').click()
    await expect(heading).toHaveText('Getting OpenCode ready')
    await expect(heading).toBeFocused()
    await expect(page.getByRole('alert')).toHaveCount(0)
    expect(seen.retries).toEqual([{ id: idOf('failed'), requestId: lost[0].requestId }])
    expect(shown()).toBe(lost[0].requestId)
    await expect(page.locator('.row.user .bubble')).toHaveText(startView().launch.prompt)
    await expect(rowOf(page)).toHaveCount(1)
    await expect(rowOf(page).locator('small')).toHaveText('Starting · microVM')
    expect(errors).toEqual([])
    await context.close()
  }
  {
    const { context, page, card, seen } = await open({ width: 390, touch: true }, 'failed', [one('failed', states.failed)])
    await button(card, 'Copy my folder instead').click()
    await expect(rows(card).nth(1).locator('.text')).toHaveText('Copy the folder')
    expect(seen.retries).toEqual([{ id: idOf('failed'), requestId: new URL(page.url()).searchParams.get('start'), from: 'folder' }])
    await context.close()
  }

  // The answer may be lost although the server took the press, and the old start has gone with it. Whichever is read first,
  // the page goes on with the new start: its message and its steps never leave it, and neither does the keyboard.
  for (const first of ['the old start', 'the listing']) {
    const { context, page, card, seen, lose, errors } = await open({ width: 1440 }, 'failed', [one('failed', states.failed)])
    const heading = card.getByRole('heading', { level: 2 })
    let release
    const released = new Promise(done => { release = done })
    await page.route(/\/starts\/[0-9a-f]{32}$/, async route => { await released; return route.fallback() })
    await watched(page)
    lose('retry')
    await button(card, 'Try again').click()
    await expect(page.getByRole('alert')).toContainText("That didn't reach reet.")
    if (first === 'the listing') await page.getByRole('button', { name: 'Refresh status' }).click()
    else release()
    await expect(heading, first).toHaveText('Getting OpenCode ready')
    release()
    expect(seen.retries).toHaveLength(1)
    await expect(page).toHaveURL(`${base}/sessions?view=terminal&agent=a1&start=${seen.retries[0].requestId}`)
    await expect(page.getByRole('alert')).toHaveCount(0)
    await expect(rowOf(page)).toHaveCount(1)
    if (first === 'the old start') await expect(heading).toBeFocused()
    await page.waitForTimeout(1200) // the new start is read
    expect(await page.evaluate(() => window.missed), first).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  // The answer may also come after a listing that has the new start. It takes nothing from the page then, and is older than what
  // the page has read since: a start that failed meanwhile is not read again, so nothing would put that right.
  for (const fails of [false, true]) {
    const { context, page, card, seen, hold, step, errors } = await open({ width: 1440 }, 'failed', [one('failed', states.failed)])
    const heading = card.getByRole('heading', { level: 2 }), headings = ['OpenCode did not start', 'Getting OpenCode ready', ...(fails ? ['OpenCode did not start'] : [])]
    let release
    hold('retry', new Promise(done => { release = done }))
    await watched(page)
    await button(card, 'Try again').click()
    await expect.poll(() => seen.retries.length).toBe(1)
    await page.getByRole('button', { name: 'Refresh status' }).click()
    await expect(heading).toHaveText(headings[1])
    const next = seen.retries[0].requestId
    if (fails) step(next, states.failed)
    await expect(heading).toHaveText(headings.at(-1))
    const answered = page.waitForResponse(/\/retry$/)
    release()
    await answered
    await page.waitForTimeout(1200) // longer than a read of it and the listing take
    expect(await page.evaluate(() => [window.missed, window.headings]), fails ? 'failed' : 'running').toEqual([[], headings])
    await expect(card).toHaveCount(1)
    await expect(page.locator('.row.user .bubble')).toHaveText(startView().launch.prompt)
    await expect(page).toHaveURL(`${base}/sessions?view=terminal&agent=a1&start=${next}`)
    await expect(rowOf(page)).toHaveCount(1)
    expect(errors).toEqual([])
    await context.close()
  }

  // One that reet lost touch with may have begun its session, which is under Sessions.
  {
    const { context, page, card } = await open({ width: 1440, sessions }, 'uncertain')
    await expect(pill(page)).toHaveText('Lost touch')
    await button(card, 'Sessions').click()
    await expect(page).toHaveURL(`${base}/sessions?view=terminal`)
    await expect(card).toHaveCount(0)
    await context.close()
  }

  // A start that has moved on when a button is pressed is read again and shows what became of it, with no error.
  {
    const { context, page, card, step, drop, errors } = await open({ width: 1440 }, 'code')
    const codes = [], heading = card.getByRole('heading', { level: 2 })
    page.on('response', async answer => { if (answer.status() === 409 || answer.status() === 404) codes.push((await answer.json()).code) })
    const press = async (name, label, path, happens) => {
      await page.goto(address(name))
      await meanwhile(page, path, happens)
      await button(card, label).click()
    }
    await press('code', 'Stop', /\/stop$/, () => step('code', states.failed))
    await expect(heading).toHaveText('OpenCode did not start')
    await expect.poll(() => codes.splice(0)).toEqual(['start_ended'])
    step('code', { state: 'starting', steps: stepsAt('code') })
    await press('code', 'Stop', /\/stop$/, () => step('code', { steps: stepsAt('agent') }))
    await expect(rows(card).nth(3)).toHaveAttribute('aria-current', 'step')
    await expect.poll(() => codes.splice(0)).toEqual(['start_too_late'])
    await press('skills', 'Start without them', /\/answer$/, () => step('skills', { state: 'starting', pause: undefined, steps: stepsAt('agent') }))
    await expect(rows(card).nth(3)).toHaveAttribute('aria-current', 'step')
    await expect.poll(() => codes.splice(0)).toEqual(['pause_over'])
    await press('failed', 'Try again', /\/retry$/, () => step('failed', { canRetry: false }))
    await expect(button(card, 'Try again')).toHaveCount(0)
    await expect(button(card, 'Change the setup')).toBeEnabled()
    await expect.poll(() => codes.splice(0)).toEqual(['retry_unavailable'])
    expect(page.url()).toBe(address('failed'))
    await expect(page.getByRole('alert')).toHaveCount(0)
    await press('uncertain', 'Try again', /\/retry$/, () => drop('uncertain'))
    await expect(page.locator('.start-stage')).toContainText(NOT_HELD)
    await expect.poll(() => codes.splice(0)).toEqual(['start_not_held', 'start_not_held', 'start_not_held']) // the press, the old start, and the new one it asked for
    await expect(page.getByRole('alert')).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  // reet lets go of a start when it restarts, and some time after one has ended. What the page last saw says which.
  for (const width of [390, 1440]) {
    const session = { id: 's1', agentId: 'v1', title: TITLE }
    const { context, page, card, drop, errors } = await open({ width, touch: width === 390, sessions }, 'code', [one('code'), one('asked', { vm, session, steps: stepsAt('agent') }), one('agent', states.agent), one('failed', states.failed)])
    const stage = page.locator('.start-stage'), let_go = async name => { await page.goto(address(name)); await expect(card).toBeVisible(); drop(name); await expect(card).toHaveCount(0) }
    const offers = () => stage.locator('a, button:not(.thumb)').evaluateAll(all => all.map(one => [one.textContent.trim(), one.getAttribute('href')]))
    await page.goto(address('code'))
    await expect(card).toBeVisible()
    // What is said is put into an element that was there, or a screen reader may not say it.
    const status = await stage.locator('> [role=status]').elementHandle({ timeout: 5000 })
    expect(await status.textContent()).toBe('')
    drop('code')
    await expect(card).toHaveCount(0)
    expect(await status.textContent()).toContain('reet restarted while this was starting.')
    expect(await offers()).toEqual([['Change the setup', null]])
    await expect(page.locator('.session-screen').getByRole('heading', { name: TITLE })).toBeVisible()
    await expect(page.locator('.row.user .bubble')).toHaveText(startView().launch.prompt)
    await expect(pill(page)).toHaveText('Not started')
    if (width === 1440) await expect(rowOf(page)).toHaveCount(3) // the others of this name
    await let_go('asked')
    await expect(stage).toContainText(NOT_HELD)
    expect(await offers()).toEqual([['Open session', '/sessions?agent=v1&session=s1']])
    await expect(pill(page)).toHaveText('Lost touch')
    await let_go('agent')
    await expect(stage).toContainText('reet restarted while this was starting.')
    expect(await offers()).toEqual([['Sessions', '/sessions']])
    await page.goto(address('nobody'))
    await expect(stage).toContainText(NOT_HELD)
    expect(await offers()).toEqual([['Sessions', '/sessions']])
    await expect(page.locator('.session-screen')).toHaveCount(0)
    await expect(page).toHaveURL(address('nobody'))
    expect(errors).toEqual([])
    await context.close()
  }

  // A page that was hidden for more than a minute cannot say that reet restarted: its session may have begun meanwhile, so the way to
  // that is first. Nor may a restart behind it cost the person their choices. One whose session is known has nothing but the way there.
  for (const [width, theme] of [[1440, 'light'], [390, 'dark']]) {
    const hideable = async page => {
      await page.clock.install()
      await page.addInitScript(() => {
        let state = 'visible'
        Object.defineProperty(document, 'visibilityState', { get: () => state })
        window.show = now => { state = now ? 'visible' : 'hidden'; document.dispatchEvent(new Event('visibilitychange')) }
      })
    }
    const { context, page, card, step, drop, errors } = await open({ width, theme, touch: width === 390, sessions: [its()], routes: there, before: hideable }, 'code', ['code', 'stopping', 'agent', 'asked'].map(name => one(name, name === 'asked' ? { vm, session: theirs, steps: stepsAt('agent') } : states[name])))
    const NEW_TAB = 'Sessions(opens in a new tab)' // its text: a screen reader hears a space, as the rest is placed apart
    const offers = () => page.locator('.start-stage .gone').locator('a, button').evaluateAll(all => all.map(one => [one.textContent.trim(), one.getAttribute('href')]))
    const goes = async (name, away) => {
      await page.goto(address(name))
      await expect(card).toBeVisible()
      await page.evaluate(() => window.show(false))
      drop(name)
      await page.clock.fastForward(away)
      await page.evaluate(() => window.show(true))
      await expect(card).toHaveCount(0)
    }
    for (const [name, buttons] of [['agent', [['Sessions', '/sessions']]], ['asked', [['Open session', '/sessions?agent=v1&session=s1']]], ['stopping', [[NEW_TAB, '/sessions'], ['Change the setup', null]]], ['code', [[NEW_TAB, '/sessions'], ['Change the setup', null]]]]) {
      await goes(name, '01:01')
      await expect(page.locator('.start-stage'), name).toContainText(NOT_HELD)
      expect(await offers(), name).toEqual(buttons)
      // Beside the way to Sessions, what was chosen is only on this page.
      const ways = page.locator('.start-stage .gone a')
      expect(await ways.evaluateAll(all => all.map(one => one.target)), name).toEqual([buttons.length > 1 ? '_blank' : ''])
    }
    await expect(pill(page)).toHaveText('Lost touch')
    await expect(boxOf(page)).not.toBeEditable()
    if (width === 390) for (const press of await page.locator('.start-stage .gone .btn').all()) expect((await press.boundingBox()).height).toBeGreaterThanOrEqual(44)
    if (shots) await page.screenshot({ path: `${shots}/let-go-${width}-${theme}.png` })
    await page.locator('.start-stage').getByRole('button', { name: 'Change the setup', exact: true }).click()
    await expect(page.getByRole('region', { name: 'Start an agent', exact: true }).getByRole('textbox', { name: /Opening prompt/ })).toHaveValue(startView().launch.prompt)
    expect(errors).toEqual([])
    await context.close()
  }

  // A start that an agent asked for: its steps and Stop, no message where it has no prompt, and nothing to write in.
  {
    const { context, page, card, seen } = await open({ width: 390, touch: true }, 'agent', [one('agent', { by: 'mcp', vm, steps: stepsAt('skills'), launch: { ...startView().launch, prompt: '' } })])
    await expect(card.locator('.foot')).toHaveText('You can leave this page. reet carries on.Stop')
    await expect(page.locator('.row.user')).toHaveCount(0)
    await expect(page.getByRole('textbox')).toHaveCount(0)
    await button(card, 'Stop').click()
    await expect(pill(page)).toHaveText('Stopping')
    expect(seen.stops).toEqual([idOf('agent')])
    await context.close()
  }

  // The first page of Sessions, which is all that a phone shows of the list: the starts stand over what runs, in the words
  // of their rows, and each opens its page. A start that failed is not running, and stands in a list of its own under them.
  for (const width of [390, 1440]) {
    const { context, page, step, errors } = await open({ width, touch: width === 390, sessions: sessions.slice(0, 1), session: its(), routes: there }, 'code', [one('code'), one('failed', { ...states.failed, title: 'Write the release notes' })])
    const list = page.getByRole('region', { name: 'Running sessions' }), failed = page.getByRole('region', { name: 'Not started' }), rows = page.locator('.running button')
    await page.goto(`${base}/sessions?view=terminal`)
    await expect(list.getByRole('heading')).toHaveText('Running · 2')
    await expect(list.getByRole('button')).toHaveText([/^\s*Fix the flaky importer test\s*Chat\s*studio · Starting · cloning$/, /^\s*Tidy the import screen/])
    await expect(failed.getByRole('heading')).toHaveText('Not started')
    await expect(failed.getByRole('button')).toHaveText([/^\s*Write the release notes\s*Chat\s*studio · Not started$/])
    expect(await rows.evaluateAll(all => all.map(row => row.dataset.status)), 'the failed one is last').toEqual(['starting', 'working', 'failed'])
    if (width === 390) for (const row of await rows.all()) expect((await row.boundingBox()).height).toBeGreaterThanOrEqual(44)
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
    if (shots) await page.screenshot({ path: `${shots}/start-first-page-${width}.png` })
    // Its session takes the row's place.
    step('code', begun())
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange'))) // the page reads by itself only every 15 s
    await expect(list.getByRole('button', { name: /^Fix the flaky importer test/ })).toHaveAttribute('data-status', 'working')
    await expect(list.getByRole('button')).toHaveCount(2)
    await failed.getByRole('button').click()
    await expect(page).toHaveURL(address('failed'))
    await expect(page.locator('.start-steps')).toContainText(refused)
    expect(errors).toEqual([])
    await context.close()
  }
  {
    const { context, page } = await open({ width: 390, touch: true }, 'failed', [one('failed', states.failed)])
    await page.goto(`${base}/sessions?view=terminal`)
    await expect(page.getByRole('region', { name: 'Not started' }).getByRole('button')).toHaveCount(1)
    await expect(page.getByRole('region', { name: 'Running sessions' })).toHaveCount(0)
    await context.close()
  }
  // However many failed, the session that waits for its person is there: each list has its own places, and counts what it left out.
  {
    const nine = Array.from({ length: 9 }, (_, i) => one(`failed-${i}`, states.failed))
    const { context, page } = await open({ width: 390, touch: true, sessions: [working('s2', 'Tidy the import screen', { attention: 'waiting' })] }, 'failed-0', nine)
    await page.goto(`${base}/sessions?view=terminal`)
    const list = page.getByRole('region', { name: 'Running sessions' }), failed = page.getByRole('region', { name: 'Not started' })
    await expect(list.getByRole('button')).toHaveText([/^\s*Tidy the import screen\s*Chat\s*studio · Needs you$/])
    await expect(list.getByText(/more in the sessions panel/)).toHaveCount(0)
    await expect(failed.getByRole('button')).toHaveCount(8)
    await expect(failed.getByText('1 more in the sessions panel.', { exact: true })).toBeVisible()
    await context.close()
  }

  // Writing to an agent that is still starting: a message waits with the start, and is posted once.
  for (const [width, yolo] of [[390, true], [1440, false]]) {
    const { context, page, card, seen, step, lose, errors, state } = await open({ width, touch: width === 390, theme: yolo ? 'dark' : 'light', routes: there }, 'code', [one('code', { launch: { ...startView().launch, yolo } })])
    const box = boxOf(page), waiting = queuedOf(page), queue = page.locator('.composer').getByRole('button', { name: 'Queue', exact: true }), problem = page.locator('.start-view').getByRole('alert')
    await expect(box).toHaveAttribute('placeholder', 'Add anything you forgot. OpenCode reads it after your prompt.')
    await expect(page.getByText(`Approvals: ${yolo ? 'YOLO' : 'Ask me'} · queued until it starts`)).toBeVisible()
    await expect(queue).toBeDisabled()
    await expect(waiting).toHaveCount(0)
    await fits(page, page.locator('.start-view'), `the composer at ${width}`)
    await box.fill('Keep the old date format')
    await box.press('Shift+Enter')
    await box.pressSequentially('and say why.')
    await box.press('Enter')
    await expect(waiting.getByRole('listitem')).toHaveText(['Keep the old date format and say why.'])
    expect(seen.messages.map(sent => sent.message.text)).toEqual(['Keep the old date format\nand say why.'])
    await expect(waiting).toContainText('Queued 1')
    expect((await waiting.boundingBox()).y).toBeGreaterThan(await card.evaluate(node => node.getBoundingClientRect().bottom))
    await expect(box).toHaveValue('')
    await expect(box).toBeFocused()

    // It did not reach reet: the text stays, and the next press sends it under the same id.
    const lost = []
    await page.route(/\/messages$/, route => { lost.push(route.request().postDataJSON()); return route.abort() }, { times: 1 })
    await box.fill('And check the linter')
    await queue.click()
    await expect(problem).toHaveText("That didn't reach reet. Check your connection, then try again.")
    await expect(box).toHaveValue('And check the linter')
    await expect(waiting.getByRole('listitem')).toHaveCount(1)
    await queue.click()
    await expect(waiting.getByRole('listitem')).toHaveCount(2)
    await expect(problem).toHaveCount(0)
    expect(seen.messages[1].message).toEqual(lost[0])
    expect(lost[0].id).not.toBe(seen.messages[0].message.id)
    // Only its answer was lost: the next read has the message, so it is not sent again, nor left in the box.
    lose('messages')
    await box.fill('And the docs')
    await box.press('Enter')
    await expect(waiting.getByRole('listitem')).toHaveText(['Keep the old date format and say why.', 'And check the linter', 'And the docs'])
    await expect(box).toHaveValue('')
    await expect(problem).toHaveCount(0)
    expect(seen.messages).toHaveLength(3)

    // What the server would not take is said here, and the text stays.
    await box.fill('é'.repeat(4001))
    await box.press('Enter')
    await expect(problem).toHaveText('That message is too long. Keep it under 8,000 bytes.')
    await expect(box).toHaveValue('é'.repeat(4001))
    expect(seen.messages).toHaveLength(3)
    for (const text of ['é'.repeat(4000), '5', '6', '7', '8', '9', '10']) { await box.fill(text); await box.press('Enter'); await expect(box).toHaveValue('') }
    await expect(waiting).toContainText('Queued 10')
    await expect(waiting.getByRole('listitem').last()).toBeInViewport({ ratio: 1 }) // as the chat does with what one sends
    await box.fill('One too many')
    await box.press('Enter')
    await expect(problem).toHaveText('Ten messages are waiting already.')
    await expect(box).toHaveValue('One too many')

    // A start that failed keeps them, and takes no more until it is tried again.
    step('code', states.failed)
    await expect(card.getByRole('heading', { level: 2 })).toHaveText('OpenCode did not start')
    await expect(waiting.getByRole('listitem')).toHaveCount(10)
    await expect(box).not.toBeEditable()
    await expect(box).not.toHaveAttribute('placeholder')
    await expect(box).toHaveValue('One too many')
    await expect(queue).toBeDisabled()
    await expect(page.locator('.start-view')).toContainText('Off until you try again.')
    await expect(page.locator('.start-view')).not.toContainText('queued until it starts')
    await button(card, 'Try again').click()
    await expect(box).toBeEditable()
    await expect(box).toHaveValue('One too many')
    await expect(waiting.getByRole('listitem')).toHaveCount(10)
    if (width === 390) for (const part of [queue, box]) expect((await part.boundingBox()).height).toBeGreaterThanOrEqual(44)
    expect(errors).toEqual([])
    expect(state.unexpected).toEqual([])
    await context.close()
  }

  // Only a chat has a place for messages, and only a start from the browser holds them.
  for (const over of [{ structured: false }, { by: 'mcp' }]) {
    const { context, page } = await open({ width: 1440, routes: there }, 'code', [one('code', over)])
    await expect(page.getByRole('textbox', { name: /^Message/ })).toHaveCount(0)
    await context.close()
  }

  // The start's page becomes the session's: the same document, no step back more, and nothing moves, also while the chat
  // is slow to be read, with a prompt that is longer than the page, and with what is typed meanwhile.
  for (const [width, slow, prompt, reducedMotion] of [[390, 0], [390, 1200, 'long'], [820, 1200], [1024, 0], [1440, 1200, '', 'reduce'], [1440, 0, 'long']]) {
    const what = `${width} px, read after ${slow} ms${prompt ? ', a long prompt' : ''}`, text = prompt ? 'A long line of a prompt that says a great deal.\n'.repeat(40) : startView().launch.prompt
    const { context, page, card, step, errors } = await open({ ...talk, width, touch: width < 1024, session: its() }, 'code', [one('code', { vm, steps: stepsAt('agent', { began: Date.now() - 72000 }), launch: { ...startView().launch, prompt: text } })])
    if (reducedMotion) await page.emulateMedia({ reducedMotion })
    let loads = 0
    page.on('request', request => { if (request.isNavigationRequest()) loads++ })
    const box = boxOf(page), words = 'and check the li', long = await page.evaluate(() => history.length)
    await box.fill(words)
    await box.evaluate(input => input.setSelectionRange(13, 13))
    await recorded(page)
    step('code', begun())
    await expect(page).toHaveURL(theirAddress)
    await page.waitForTimeout(slow)
    await says(page, ...chatOf(text))
    await expect(page.locator('.chat-pane .chat-live')).toContainText('OpenCode is working…')
    await page.waitForTimeout(400)
    const gone = await travelled(page)
    expect(gone.head, `${what}: the header`).toBe(0)
    for (const part of ['bubble', 'composer', 'field', 'card']) expect(gone[part], `${what}: ${part} ${await page.evaluate(part => window.places[part].join(' | '), part)}`).toBeLessThanOrEqual(1)
    await expect(page.locator('.row.user .bubble')).toHaveCount(1)
    expect([loads, await page.evaluate(() => history.length)], what).toEqual([0, long])
    await expect(card).toHaveCount(0)
    // The words, the cursor and the focus are where they were.
    await expect(box).toHaveValue(words)
    await expect(box).toBeFocused()
    expect(await box.evaluate(input => [input.selectionStart, input.selectionEnd])).toEqual([13, 13])
    await page.keyboard.type('se')
    await expect(box).toHaveValue('and check these li')
    await expect(page.getByText('Draft from earlier.')).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  // Its line: how long it took, and the steps again in the same place. It is there after a reload, until the listing does
  // not name the start any more.
  for (const [width, theme] of [[390, 'dark'], [1440, 'light']]) {
    const { context, page, card, step, drop, errors, state } = await open({ ...talk, width, theme, touch: width === 390, session: its({ model: 'deepseek-v4.1-flash' }) }, 'code')
    await button(card, 'Stop').focus()
    step('code', { vm, steps: stepsAt('agent') })
    await expect(card.getByRole('heading', { level: 2 })).toBeFocused()
    step('code', begun())
    await expect(page).toHaveURL(theirAddress)
    await says(page, ...chatOf(), ['chat', { seq: 3, kind: 'agent', messageId: 'm1', text: 'Looking at the date rows now.' }])
    const line = lineOf(page), show = line.getByRole('button', { name: 'Show steps', exact: true })
    const after = async () => {
      await expect(line).toContainText('Ready in 1 min 12 s. microVM, code, skills and OpenCode.')
      const [said, at, reply] = await Promise.all(['.row.user .bubble', '.start-ready', '.bubble.agent'].map(part => page.locator(part).boundingBox()))
      expect(at.y).toBeGreaterThan(said.y + said.height)
      expect(reply.y).toBeGreaterThan(at.y + at.height)
    }
    await after()
    await expect(show).toBeFocused()
    await expect(pill(page)).toHaveText(/^Working/)
    await expect(page).toHaveTitle(/^\(6\) Fix the flaky importer test · /) // the other starts that failed or ask something
    if (width === 1440) await expect(page.locator('.session-screen .sub')).toHaveText('OpenCode on studio · reet microVM · deepseek-v4.1-flash · started just now')
    const at = await line.boundingBox()
    await show.click()
    await expect(line.getByRole('listitem')).toHaveCount(4)
    await expect(line.getByRole('listitem').nth(1).locator('.text')).toContainText('acme/site is cloned')
    await expect(line.getByRole('heading')).toHaveCount(0)
    const hide = line.getByRole('button', { name: 'Hide steps', exact: true })
    await expect(hide).toBeFocused()
    await expect(hide).toHaveAttribute('aria-expanded', 'true')
    expect((await line.boundingBox()).y).toBe(at.y)
    await fits(page, line, `the steps again at ${width}`)
    if (width === 390) expect((await hide.boundingBox()).height).toBeGreaterThanOrEqual(44)
    await hide.click()
    await expect(line.getByRole('listitem')).toHaveCount(0)
    await expect(show).toHaveAttribute('aria-expanded', 'false')

    await page.reload()
    await says(page, ...chatOf(), ['chat', { seq: 3, kind: 'agent', messageId: 'm1', text: 'Looking at the date rows now.' }])
    await after()
    await expect(page.locator('.row.user .bubble')).toHaveCount(1)
    drop('code')
    if (width === 1440) await page.getByRole('button', { name: 'Refresh status' }).click()
    await expect(line).toHaveCount(0, { timeout: 20000 }) // a phone waits for the next listing
    await expect(page.locator('.row.user .bubble')).toHaveCount(1)
    await expect(page.locator('.bubble.agent')).toHaveCount(1)
    await expect(card).toHaveCount(0)
    expect(errors).toEqual([])
    expect(state.unexpected).toEqual([])
    await context.close()
  }

  // A chat that was asked for with no prompt: the line comes first.
  {
    const { context, page, card, step } = await open({ ...talk, width: 1440, session: its() }, 'code', [one('code', { launch: { ...startView().launch, prompt: '' } })])
    const at = await card.boundingBox()
    step('code', begun())
    await expect(lineOf(page)).toBeVisible()
    await says(page, ['reset', { truncated: false }], ['chat', { seq: 1, kind: 'agent', messageId: 'm1', text: 'What shall I do?' }])
    await expect(page.locator('.bubble.agent')).toBeVisible()
    expect((await lineOf(page).boundingBox()).y).toBe(at.y)
    await expect(page.locator('.row.user')).toHaveCount(0)
    await context.close()
  }

  // Pictures of the prompt are the same ones, and are not read again.
  {
    const { context, page, step, seen, errors } = await open({ ...talk, width: 1440, session: its(), before: async page => { await streamed(page); await page.route(/\/images\/\d$/, route => route.fulfill({ contentType: 'image/png', body: picture })) } }, 'code', [one('code', { images: [{ mime: 'image/png', size: 70 }] })])
    const image = page.locator('.row.user .bubble').getByRole('img'), url = await image.getAttribute('src')
    step('code', begun({ images: undefined }))
    await expect(page).toHaveURL(theirAddress)
    await says(page, ...chatOf())
    await expect(page.locator('.chat-pane .chat-live')).toContainText('OpenCode is working…')
    await expect(image).toHaveAttribute('src', url)
    expect(await image.evaluate(node => node.complete && node.naturalWidth)).toBe(1)
    await page.locator('.row.user .bubble').getByRole('button', { name: 'Preview picture 1' }).click()
    await expect(page.getByRole('dialog', { name: 'Image preview: picture 1' })).toBeVisible()
    expect(seen.images.length).toBe(0) // none was put by this page
    expect(errors).toEqual([])
    await context.close()
  }

  // A picture that could not be read on the start's page is the one that the chat has under its own name.
  {
    const kept = { order: ['/up/b.png'], map: { '/up/b.png': { n: 'b.png', u: `data:image/png;base64,${picture.toString('base64')}` } } }
    const { context, page, step, errors } = await open({ ...talk, width: 1440, session: its(), before: async page => {
      await streamed(page)
      await page.addInitScript(kept => { localStorage['reet.chat.thumbs.v1'] = JSON.stringify(kept) }, kept)
      await page.route(/\/images\/\d$/, route => route.request().url().endsWith('0') ? route.fulfill({ contentType: 'image/png', body: picture }) : route.fulfill({ status: 404 }))
    } }, 'code', [one('code', { images: [{ mime: 'image/png', size: 70 }, { mime: 'image/png', size: 70 }] })])
    const shown = page.locator('.row.user .bubble').getByRole('img')
    await expect(shown).toHaveCount(1)
    const url = await shown.getAttribute('src')
    step('code', begun({ images: undefined }))
    await expect(page).toHaveURL(theirAddress)
    await says(page, ...chatOf(`${startView().launch.prompt}\n\nImages: /up/a.png /up/b.png`))
    await expect(shown).toHaveCount(2)
    expect([await shown.first().getAttribute('src'), await shown.last().getAttribute('alt')]).toEqual([url, 'b.png'])
    // The first is kept for this chat too, as one sent from its box is, so it is still there when the chat is opened again.
    await expect.poll(() => page.evaluate(() => Object.keys(JSON.parse(localStorage['reet.chat.thumbs.v1']).map).sort())).toEqual(['/up/a.png', '/up/b.png'])
    expect(errors).toEqual([])
    await context.close()
  }

  // A message that comes too late: its text is in the chat's composer, and is not sent by itself.
  {
    const { context, page, step, seen, errors } = await open({ ...talk, width: 1440, sessions, session: its() }, 'code', [one('code')])
    const box = boxOf(page)
    await box.fill('And check the linter')
    await meanwhile(page, /\/messages$/, () => step('code', begun()))
    await box.press('Enter')
    await expect(page).toHaveURL(theirAddress)
    await says(page, ...chatOf())
    await expect(box).toHaveValue('And check the linter')
    await expect(page.getByRole('alert')).toHaveCount(0)
    expect([seen.messages.length, seen.queued]).toEqual([1, []])
    await box.press('Enter')
    await expect(box).toHaveValue('')
    expect(seen.queued).toEqual([{ id: seen.messages[0].message.id, text: 'And check the linter', images: [] }])
    // It went over once: the chat that is opened again later does not have it.
    await rowOf(page, 'Review the store layer').getByRole('button').first().click()
    await expect(page.getByRole('textbox', { name: 'Message Claude Code', exact: true })).toBeVisible()
    // A listing for that other session does not name this start. Its line is there all the same, without waiting for one that does.
    const listed = page.waitForResponse(answer => answer.url().includes('/terminal/sessions?session=s-store'))
    await page.getByRole('button', { name: 'Refresh status' }).click()
    await (await listed).finished()
    await page.waitForTimeout(200)
    await rowOf(page).getByRole('button').first().click()
    await expect(lineOf(page)).toBeVisible({ timeout: 1000 })
    await expect(box).toHaveValue('')
    expect(errors).toEqual([])
    await context.close()
  }

  // The session comes while the answer to a message is still out. The page waits for it, and asks once more where it was
  // lost: a start says whether it ever had a message. Only one that it had not, or that it says nothing of, goes over.
  for (const [what, asked, over] of [['answered', 1, false], ['its answer lost', 2, false], ['never there', 1, true], ['no answer at all', 2, true]]) {
    const { context, page, card, step, seen, hold, lose, queue, errors } = await open({ ...talk, width: 1440, sessions, session: its() }, 'code')
    const box = boxOf(page), waiting = page.getByRole('region', { name: 'Queued messages' }), tried = []
    let release
    const until = new Promise(done => { release = done })
    page.on('request', request => { if (/\/messages$/.test(request.url())) tried.push(request.postDataJSON()) })
    if (what === 'never there') await page.route(/\/messages$/, async route => { await until; return route.abort() }, { times: 1 })
    else hold('messages', until)
    if (asked > 1) lose('messages', what === 'no answer at all' ? 2 : 1)
    await box.fill('And check the linter')
    await box.press('Enter')
    await expect.poll(() => tried.length).toBe(1)
    step('code', begun())
    await expect(card.getByRole('heading', { level: 2 })).toHaveText('Ready in 1 min 12 s. microVM, code, skills and OpenCode.')
    await page.waitForTimeout(500)
    expect(page.url(), what).toBe(address('code'))
    release()
    await expect(page, what).toHaveURL(theirAddress)
    await says(page, ...chatOf())
    await expect(box, what).toHaveValue(over ? 'And check the linter' : '')
    expect(tried, what).toEqual(Array(what === 'answered' ? 1 : 2).fill(tried[0]))
    expect(seen.messages, what).toHaveLength(asked)
    if (!over) await expect(waiting, what).toContainText('And check the linter')
    else if (what === 'never there') expect(queue.items, what).toEqual([])
    if (over) { await box.press('Enter'); await expect(box, what).toHaveValue('') }
    expect(queue.items, what).toEqual([expect.objectContaining({ id: tried[0].id, text: 'And check the linter' })])
    expect(errors, what).toEqual([])
    await context.close()
  }

  // What was typed to a start stays with it while another session is open, and so does the id of a message that did not
  // arrive. Once its session is there it is in that chat, however that is opened, under what was in its box already.
  for (const [draft, way] of [['', 'its row'], ['A draft from before', 'its row'], ['A draft from before', 'its address']]) {
    const what = `${draft || 'no draft'}, ${way}`, lost = []
    const { context, page, step, seen } = await open({ ...drafted(draft), width: 1440, sessions, session: its() }, 'code', [one('code')])
    const box = boxOf(page), theirRow = rowOf(page).getByRole('button').first()
    const away = async () => { await rowOf(page, 'Tidy the import screen').getByRole('button').first().click(); await expect(page).toHaveURL(/s-tidy/); await expect(box, what).toHaveValue('') }
    await page.route(/\/messages$/, route => { lost.push(route.request().postDataJSON()); return route.abort() }, { times: 1 })
    await box.fill('And check the linter')
    await box.press('Enter')
    await expect(page.locator('.start-view').getByRole('alert')).toContainText("That didn't reach reet.")
    await away()
    await theirRow.click()
    await expect(box, what).toHaveValue('And check the linter')
    await box.press('Enter')
    await expect(queuedOf(page).getByRole('listitem')).toHaveText(['And check the linter'])
    expect(seen.messages.map(sent => sent.message), what).toEqual(lost)
    await box.fill('Then the docs')
    await away()
    step('code', begun())
    await page.getByRole('button', { name: 'Refresh status' }).click()
    await expect(theirRow, what).toHaveAccessibleName(/, running$/)
    if (way === 'its address') await page.goto(theirAddress)
    else await theirRow.click()
    await expect(page).toHaveURL(theirAddress)
    await says(page, ...chatOf())
    await expect(box, what).toHaveValue(under(draft, 'Then the docs'))
    // It went over once.
    await box.fill('')
    await away()
    await theirRow.click()
    await expect(page).toHaveURL(theirAddress)
    await page.waitForTimeout(300)
    await expect(box, what).toHaveValue('')
    await context.close()
  }

  // What is typed to a start is kept as any chat's draft is, so it is there after Home, the Factory and the Sessions list,
  // which are other documents, and after a reload. What was sent is not, and nothing is left of a start that was dismissed.
  {
    const { context, page, card, step, seen, errors } = await open({ width: 1440, routes: there }, 'code', [one('code')])
    const box = boxOf(page)
    const leave = async name => { await page.getByRole('link', { name, exact: true }).first().click(); await page.waitForURL(url => !url.search.includes('start=')) }
    await box.fill('And check the linter')
    for (const name of ['Home', 'Factory', 'Sessions']) {
      await leave(name)
      await (name === 'Sessions' ? rowOf(page).getByRole('button').first().click() : page.goBack())
      await expect(box, name).toHaveValue('And check the linter')
      await expect(page).toHaveURL(new RegExp(`start=${idOf('code')}`))
    }
    await page.reload()
    await expect(box).toHaveValue('And check the linter')
    await box.press('Enter')
    await expect(box).toHaveValue('')
    await page.reload()
    await expect(queuedOf(page).getByRole('listitem')).toHaveText(['And check the linter'])
    await expect(box).toHaveValue('')
    expect(await keptOf(page)).toEqual([])
    // Try again takes it along to the start that it makes.
    await box.fill('Then the docs')
    step('code', states.failed)
    await button(card, 'Try again').click()
    await expect(box).toBeEditable()
    const next = seen.retries[0].requestId
    await expect.poll(() => keptOf(page)).toEqual([[next, 'Then the docs']])
    await page.reload()
    await expect(box).toHaveValue('Then the docs')
    step(next, states.failed)
    await button(card, 'Dismiss').click()
    await page.waitForURL(url => !url.search.includes('start='))
    expect(await keptOf(page)).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  // The page of a start was left for another document, and its session began meanwhile: its chat has what was typed, once.
  for (const [draft, way] of [['', 'its row'], ['A draft from before', 'its row'], ['A draft from before', 'its address']]) {
    const what = `${draft || 'no draft'}, ${way}`
    const { context, page, step, errors } = await open({ ...drafted(draft), width: 1440, sessions, session: its() }, 'code', [one('code')])
    const box = boxOf(page), text = under(draft, 'And check the linter')
    await box.fill('And check the linter')
    await page.goto(base)
    step('code', begun())
    if (way === 'its address') await page.goto(theirAddress)
    else {
      await page.goto(`${base}/sessions?view=terminal&agent=a1&session=s-tidy`)
      await rowOf(page).getByRole('button').first().click()
      await page.getByRole('button', { name: 'Refresh status' }).click() // or up to 15 s later
    }
    await expect(page).toHaveURL(theirAddress)
    await says(page, ...chatOf())
    await expect(box, what).toHaveValue(text)
    await expect.poll(() => keptOf(page), what).toEqual([['s1', text]])
    await page.reload()
    await says(page, ...chatOf())
    await expect(lineOf(page)).toBeVisible()
    await expect(box, what).toHaveValue(text)
    expect(errors).toEqual([])
    await context.close()
  }

  // A failed start whose session runs may still be open in another tab, so a page that did not open it leaves its text there
  // until the chat is opened.
  {
    const { context, page, step, errors } = await open({ ...talk, width: 1440, sessions, session: its() }, 'code', [one('code')])
    await boxOf(page).fill('And check the linter')
    step('code', states.uncertain)
    await expect(boxOf(page)).not.toBeEditable()
    await page.goto(`${base}/sessions?view=terminal&agent=a1&session=s-tidy`)
    await expect(rowOf(page).getByRole('button').first()).toHaveAccessibleName(/, running$/)
    await page.waitForTimeout(500)
    expect(await keptOf(page)).toEqual([[idOf('code'), 'And check the linter']])
    await rowOf(page).getByRole('button').first().click()
    await expect(page).toHaveURL(theirAddress)
    await expect(boxOf(page)).toHaveValue('And check the linter')
    await expect.poll(() => keptOf(page)).toEqual([['s1', 'And check the linter']])
    expect(errors).toEqual([])
    await context.close()
  }

  // The session's own row, opened while the answer to a message is out: with a refusal the text goes into the chat's box,
  // under what is typed there by then, and after what is being sent from there.
  for (const [refused, sends] of [[true, false], [true, true], [false, false]]) {
    const { context, page, step, seen, hold, queue, errors } = await open({ ...talk, width: 1440, sessions, session: its() }, 'code', [one('code')])
    const box = boxOf(page), theirRow = rowOf(page).getByRole('button').first()
    let release
    hold('messages', new Promise(done => { release = done }))
    if (refused) await meanwhile(page, /\/messages$/, () => step('code', begun()))
    await box.fill('And check the linter')
    await box.press('Enter')
    await expect.poll(() => seen.messages.length).toBe(1)
    if (!refused) step('code', begun())
    await expect(theirRow).toHaveAccessibleName(/, running$/)
    await theirRow.click()
    await expect(page).toHaveURL(theirAddress)
    await says(page, ...chatOf())
    await box.fill('Typed meanwhile')
    await box.evaluate(input => input.setSelectionRange(5, 5))
    let sent
    if (sends) {
      const until = new Promise(done => { sent = done })
      await page.route(/\/chat\/queue$/, async route => { if (route.request().method() === 'POST') await until; return route.fallback() })
      await box.press('Enter')
      await expect(box).toBeDisabled()
    }
    release()
    if (sends) {
      await expect(box).toHaveValue('Typed meanwhile\n\nAnd check the linter')
      sent()
      await expect(box).toHaveValue('And check the linter')
      expect(queue.items.map(item => item.text)).toEqual(['Typed meanwhile'])
      expect(errors).toEqual([])
      await context.close()
      continue
    }
    if (refused) await expect(box).toHaveValue('Typed meanwhile\n\nAnd check the linter')
    else await expect(page.getByRole('region', { name: 'Queued messages' })).toContainText('And check the linter')
    if (!refused) await expect(box).toHaveValue('Typed meanwhile')
    expect(await box.evaluate(input => [input.selectionStart, input.selectionEnd, input === document.activeElement])).toEqual([5, 5, true])
    expect(queue.items.map(item => item.text)).toEqual(refused ? [] : ['And check the linter'])
    expect(errors).toEqual([])
    await context.close()
  }

  // A start whose page does not turn into its session by itself: what was typed before is in the chat all the same.
  for (const [draft, way] of [['', 'its row'], ['A draft from before', 'its row'], ['', 'Open session'], ['A draft from before', 'Open session'], ['A draft from before', 'the link of one that was let go']]) {
    const what = `${draft || 'no draft'}, ${way}`
    const { context, page, card, step, drop, errors } = await open({ ...drafted(draft), width: 1440, sessions, session: its() }, 'code', [one('code')])
    const box = boxOf(page)
    await box.fill('And check the linter')
    if (way.startsWith('the link')) {
      step('code', { vm, session: theirs, steps: stepsAt('agent') })
      await expect(card.getByRole('listitem').last()).toContainText('Starting OpenCode')
      drop('code')
      await page.locator('.gone').getByRole('link', { name: 'Open session' }).click()
    } else {
      step('code', states.uncertain)
      await page.getByRole('button', { name: 'Refresh status' }).click()
      await expect(button(card, 'Open session')).toBeVisible()
      await (way === 'its row' ? rowOf(page).getByRole('button').first() : button(card, 'Open session')).click()
    }
    await expect(page).toHaveURL(/agent=v1&session=s1/)
    await says(page, ...chatOf())
    await expect(box, what).toHaveValue(under(draft, 'And check the linter'))
    await expect.poll(() => keptOf(page), what).toEqual([['s1', under(draft, 'And check the linter')]])
    expect(errors, what).toEqual([])
    await context.close()
  }

  // The page becomes a session whose chat has a draft: that comes first, and the cursor stays in what is typed.
  {
    const { context, page, step, errors } = await open({ ...drafted('A draft from before'), width: 1440, session: its() }, 'code', [one('code')])
    const box = boxOf(page)
    await box.fill('and check the li')
    await box.evaluate(input => input.setSelectionRange(3, 3))
    step('code', begun())
    await expect(page).toHaveURL(theirAddress)
    await expect(box).toHaveValue('A draft from before\n\nand check the li')
    await expect(box).toBeFocused()
    await page.keyboard.type(',')
    await expect(box).toHaveValue('A draft from before\n\nand, check the li')
    await expect.poll(() => keptOf(page)).toEqual([['s1', 'A draft from before\n\nand, check the li']])
    expect(errors).toEqual([])
    await context.close()
  }

  // Messages that wait go to the chat's own queue. Those that it refused are under the line, to be sent again.
  for (const [width, texts] of [[390, ['And check the linter']], [1440, ['And check the linter', 'Then the docs']]]) {
    const sent = texts.map((text, i) => ({ id: `message-${i}-0123456789`, text })), kept = { id: 'message-kept-012345', text: 'Keep the old date format' }
    const { context, page, step, seen, queue, errors } = await open({ ...talk, width, touch: width === 390, session: its() }, 'code', [one('code', { messages: [kept, ...sent] })])
    await expect(queuedOf(page).getByRole('listitem')).toHaveCount(texts.length + 1)
    step('code', begun({ messages: [kept, ...sent.map(message => ({ ...message, failed: true }))] }))
    await expect(page).toHaveURL(theirAddress)
    await says(page, ...chatOf())
    const line = lineOf(page), again = line.getByRole('button', { name: texts.length > 1 ? 'Send them again' : 'Send it again', exact: true })
    await expect(line).toContainText(texts.length > 1 ? '2 messages did not reach OpenCode.' : '1 message did not reach OpenCode.')
    for (const text of texts) await expect(line).toContainText(text)
    await expect(line).not.toContainText(kept.text)
    await fits(page, line, `a message that was lost at ${width}`)
    if (width === 390) expect((await again.boundingBox()).height).toBeGreaterThanOrEqual(44)
    // They are there after a reload too: only the start has them.
    await page.reload()
    await says(page, ...chatOf())
    queue.refuse = 'the queue is full; send or remove a message first'
    await again.press('Enter')
    await expect(line.getByRole('alert')).toContainText(/queue is full/i)
    await expect(again).toBeFocused()
    for (const text of texts) await expect(line).toContainText(text)
    expect(seen.dismissed).toEqual([])
    await again.press('Enter')
    await expect.poll(() => seen.dismissed).toEqual([idOf('code')])
    expect(queue.items.map(({ id, text }) => ({ id, text }))).toEqual([kept, ...sent])
    await expect(line).toHaveCount(0)
    await expect(boxOf(page)).toBeFocused()
    await expect(page.locator('.row.user .bubble')).toHaveCount(1)
    expect(errors).toEqual([])
    await context.close()
  }

  // A start that a machine made failed and was put away elsewhere. It is read as the listing stops naming it, and stays away.
  {
    const { context, page, step, errors } = await open({ width: 1440, sessions }, 'code', [one('code'), one('agent', { ...states.agent, title: 'Asked for by a machine' })])
    const row = rowOf(page, 'Asked for by a machine')
    await expect(row).toBeVisible()
    step('agent', { state: 'failed', steps: stepsAt('agent', { state: 'failed' }), sentence: 'It did not start.' })
    await page.route(/\/terminal\/sessions(\?|$)/, route => route.fulfill({ json: { sessions, starts: [one('code')] } }))
    const read = page.waitForResponse(answer => answer.url().endsWith(`/terminal/starts/${idOf('agent')}`))
    await page.getByRole('button', { name: 'Refresh status' }).click()
    await taken(page, read)
    expect(await row.count()).toBe(0)
    expect(errors).toEqual([])
    await context.close()
  }

  // A shell that opens while its page is looked at: the steps are over its prompt, where they were, with one row under them,
  // and what is typed goes to the shell. Folding and opening them, and putting them away, are one size each for the shell.
  {
    const { context, page, card, step, seen, shell, over, pane, lives, sent, rowsSent, show, hide, away, errors, state } = await terminal({}, false, [plain(states.shell)])
    await page.getByRole('button', { name: 'Session details panel' }).click()
    await expect(page.locator('#session-details-panel')).toContainText('vm-42e0')
    const boxes = () => Promise.all(['.head:has(> .identity-row)', '#terminal-sessions', '#session-details-panel'].map(part => page.locator(part).boundingBox()))
    const left = async part => (await rows(part).first().locator('.mark').boundingBox()).x
    const before = [await boxes(), await left(card)]
    await button(card, 'Stop').focus()
    step('shell', { vm, steps: ran('running') })
    await expect(card.getByRole('heading', { level: 2 })).toBeFocused()
    step('shell', opens())
    await expect(page).toHaveURL(theirAddress)
    await lives()
    await expect(rows(over).locator('.text > :first-child')).toHaveText(['vm-42e0 is running on studio', 'acme/site is cloned', 'The terminal is running'])
    await expect(rows(over).locator('.time')).toHaveText([/^31\ss$/, /^16\ss$/, /^1\ss$/])
    await expect(over.getByRole('heading')).toHaveCount(0)
    await expect(over.locator('.line')).toHaveText('Hide steps ✕')
    expect(await buttons(over)).toEqual(['Hide steps', '✕'])
    await inShell(page)
    await page.keyboard.type('echo hi')
    await expect.poll(() => shell.typed).toBe('echo hi')
    expect([await boxes(), await left(over)]).toEqual(before)
    const [first, line, under, last] = await Promise.all([pane, over, hide, rows(over).last()].map(part => part.boundingBox()))
    expect(line.y + line.height).toBeCloseTo(first.y)
    expect(under.y).toBeGreaterThan(last.y + last.height)
    await fits(page, over, 'the steps over a shell')
    await readable(page, over)

    await hide.click()
    await expect(rows(over)).toHaveCount(0)
    await expect(over.locator('p')).toHaveText('Ready in 48 s. microVM, code and the terminal.')
    await expect(show).toBeFocused()
    await expect(show).toHaveAttribute('aria-expanded', 'false')
    await readable(page, over)
    await sent(2)
    await show.press('Enter')
    await expect(rows(over)).toHaveCount(3)
    await expect(hide).toBeFocused()
    await sent(3)

    await away.click()
    await expect(over).toHaveCount(0)
    await inShell(page)
    expect((await pane.boundingBox()).height).toBeCloseTo(first.height + line.height)
    await sent(4)
    expect(seen.dismissed).toEqual([idOf('shell')])
    await page.reload()
    await lives()
    await expect(over).toHaveCount(0)
    const [withSteps, withLine, , whole] = rowsSent()
    expect(rowsSent()).toEqual([withSteps, withLine, withSteps, whole, whole])
    expect([withLine - withSteps, whole - withLine].every(more => more > 0)).toBe(true)
    expect(errors).toEqual([])
    expect(state.unexpected).toEqual([])
    await context.close()
  }

  // A shell whose start's page was left before it opened: its line is there as the shell is, so the prompt does not move under
  // what is typed. It is as it was left when the person comes back to it, and after a reload it is one line again.
  {
    const home = { ...itsShell, id: 's-home', title: 'Terminal' }, HOME = idOf('home')
    const { context, page, step, drop, shell, over, pane, lives, sent, rowsSent, show, errors } = await terminal({ before: streamed, sessions: [...sessions, home] }, false, [plain(),
      plain({ requestId: HOME, title: home.title, where: 'machine', from: undefined, repo: undefined, ...opens(ran().filter(step => step.name !== 'code')), session: { id: home.id, agentId: 'v1', title: home.title } })])
    const to = title => page.locator('.session-tabs').getByText(title, { exact: true }).click(), tidy = sessions[0], READY = 'Ready in 48 s. microVM, code and the terminal.'
    await rowOf(page, tidy.title).getByRole('button').first().click()
    await expect(page.locator('.chat-pane')).toBeVisible()
    step('shell', opens())
    const read = page.waitForResponse(answer => answer.url().endsWith(`/terminal/starts/${idOf('shell')}`))
    await page.getByRole('button', { name: 'Refresh status' }).click()
    await taken(page, read)
    await openShell(page, itsShell.title)
    await lives()
    expect(await over.locator('p').allTextContents()).toEqual([READY])
    await inShell(page)
    await show.click()
    await expect(rows(over)).toHaveCount(3)
    await sent(2)
    await to(tidy.title)
    await expect(over).toHaveCount(0)
    await to(itsShell.title)
    await lives()
    await expect(rows(over)).toHaveCount(3)
    await page.reload()
    await lives()
    await expect(over.locator('p')).toHaveText(READY)
    await inShell(page)
    const [withLine, withSteps] = rowsSent()
    expect(rowsSent()).toEqual([withLine, withSteps, withSteps, withLine])

    // On a page that was loaded after the shell opened, the line is there with the answer to a listing, and not the next poll's.
    await page.goto(`${base}/sessions?view=terminal&agent=a1&session=${tidy.id}`)
    await openShell(page, itsShell.title)
    await expect(over.locator('p')).toHaveText(READY)
    await lives()
    // The keyboard stays on it when the connection drops and comes back.
    await show.focus()
    shell.drop()
    await expect(pane).not.toHaveAttribute('data-connection-state', 'live')
    await lives()
    await expect(show).toBeFocused()
    // A shell in the machine's home folder: nothing was waited for, so nothing is said of it.
    const listed = page.waitForResponse(/\/terminal\/sessions\?session=s-home$/)
    await openShell(page, home.title)
    await taken(page, listed)
    await expect(over).toHaveCount(0)
    // It is put away in another tab, which this page hears of as the shell is opened again, and not with the next poll.
    drop('shell')
    await to(itsShell.title)
    await lives()
    await expect(over).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  // A phone has one line from the start, which steps aside for its keyboard. Its ✕ gives the shell the room and does not
  // bring the keyboard up over it, and a start that has gone by then needs no ✕.
  {
    const { context, page, over, pane, lives, sent, show, hide, away, errors } = await terminal({ width: 390, touch: true }, true)
    await expect(over.locator('p')).toHaveText('Ready in 48 s. microVM, code and the terminal.')
    await expect(rows(over)).toHaveCount(0)
    for (const one of [show, away]) { const { width, height } = await one.boundingBox(); expect(Math.min(width, height)).toBeGreaterThanOrEqual(44) }
    await fits(page, over, 'the line on a phone')
    await readable(page, over)
    await sent(2) // its keys come once it is live
    await inShell(page)
    await page.setViewportSize({ width: 390, height: 480 })
    await expect(page.locator('.site-header')).toBeHidden()
    await expect(over).toBeHidden()
    await sent(3)
    await page.setViewportSize({ width: 390, height: 900 })
    await expect(over).toBeVisible()
    await show.tap()
    await expect(rows(over)).toHaveCount(3)
    await fits(page, over, 'the steps on a phone')
    // They are over, so their rows keep no room for what they said on the way.
    expect(await over.locator('.text').evaluateAll(all => all.map(text => text.offsetHeight - text.firstElementChild.offsetHeight))).toEqual([0, 0, 0])
    await hide.tap()
    await expect(rows(over)).toHaveCount(0)
    const [{ height }, line] = [await pane.boundingBox(), await over.boundingBox()]
    await page.route(/\/dismiss$/, route => route.fulfill({ status: 404, json: { error: 'that start is gone' } }))
    const answered = page.waitForResponse(/\/dismiss$/)
    await away.evaluate(node => { document.activeElement.blur(); node.click() }) // as where a tap gives a button no focus
    await taken(page, answered)
    await expect(over).toHaveCount(0)
    await expect(page.getByRole('alert')).toHaveCount(0)
    expect((await pane.boundingBox()).height).toBeCloseTo(height + line.height)
    await expect(pane).toBeFocused()
    await lives()
    expect(errors).toEqual([])
    await context.close()
  }

  // Theatre view on a touch screen: the pane has the keyboard, as its input would bring the on-screen one up over the shell.
  {
    const { context, page, over, pane, hide, errors } = await terminal({ width: 1024, touch: true }, true)
    await hide.focus()
    await page.keyboard.press('Alt+Shift+P')
    await page.keyboard.type('Theatre')
    await expect(page.getByRole('option', { name: /^Theatre view/ })).toBeVisible()
    await page.keyboard.press('Enter')
    await expect(over).toBeHidden()
    await expect(pane).toBeFocused()
    expect(errors).toEqual([])
    await context.close()
  }

  // Theatre view is for the shell alone, which has the keyboard then. A small window keeps rows for it: there the steps
  // scroll, by the keyboard too, with their row in view, and are shaded where there are more of them.
  {
    const { context, page, seen, over, hide, away, errors } = await terminal({ sessions, before: async page => { await streamed(page); await large(page) } }, true)
    await hide.focus()
    await page.keyboard.press('Alt+Shift+P')
    await page.keyboard.type('Theatre')
    await expect(page.getByRole('option', { name: /^Theatre view/ })).toBeVisible()
    await page.keyboard.press('Enter')
    await expect(over).toBeHidden()
    await inShell(page)
    await page.getByRole('button', { name: 'Exit theatre view' }).click()
    await expect(rows(over)).toHaveCount(3)
    const steps = over.locator('.start-steps')
    for (const [height, least, more] of [[600, 8, false], [430, 5, true]]) {
      await page.setViewportSize({ width: 1024, height })
      await expect.poll(() => page.locator('.stage').evaluate(node => node.getBoundingClientRect().bottom <= innerHeight)).toBe(true)
      expect(await rowsSeen(page), `${height} px`).toBeGreaterThanOrEqual(least)
      for (const one of [hide, away]) await expect(one).toBeInViewport({ ratio: 1 })
      for (const theme of ['dark', 'light']) {
        await page.evaluate(theme => { document.documentElement.dataset.theme = theme }, theme)
        await expect.poll(() => shaded(page, steps), `${height} px, ${theme}`).toBe(more)
      }
    }
    await hide.focus()
    await page.keyboard.press('Shift+Tab')
    await expect(steps).toBeFocused()
    await expect(steps).toHaveAttribute('tabindex', '0') // for a browser that does not let the keyboard into what scrolls by itself
    await page.keyboard.press('End')
    await expect(rows(over).last()).toBeInViewport({ ratio: 1 })
    await expect.poll(() => shaded(page, steps)).toBe(false)
    await page.setViewportSize({ width: 1440, height: 900 })

    // A dismissal that did not come through brings the steps back, with why while their session is the open one.
    const failing = until => page.route(/\/dismiss$/, async route => { await until; return route.fulfill({ status: 503, json: { error: 'down' } }) }, { times: 1 })
    await failing()
    await away.click()
    await expect(page.getByRole('alert')).toContainText('The steps could not be put away. Try again in a moment.')
    await expect(rows(over)).toHaveCount(3)
    let fail
    await failing(new Promise(done => { fail = done }))
    const failed = page.waitForResponse(/\/dismiss$/)
    await away.click()
    await rowOf(page, sessions[0].title).getByRole('button').first().click()
    await expect(page.locator('.chat-pane')).toBeVisible()
    fail()
    await taken(page, failed)
    await expect(page.getByRole('alert')).toHaveCount(0)
    await openShell(page, itsShell.title)
    await expect(rows(over)).toHaveCount(3)

    // A listing that was asked for before ✕ and answers after it does not bring them back.
    let answer
    const until = new Promise(done => { answer = done }), late = { json: { sessions: [...sessions, itsShell, working('s-late', 'Listed late')], starts: [plain(opens())] } }
    await page.route(/\/terminal\/sessions\?/, async route => { await until; return route.fulfill(late) }, { times: 1 })
    const asked = page.waitForRequest(/\/terminal\/sessions\?/)
    await page.getByRole('button', { name: 'Refresh status' }).click()
    await asked
    await away.click()
    await expect(over).toHaveCount(0)
    await page.evaluate(() => { window.back = 0; new MutationObserver(() => { if (document.querySelector('.start-ready')) window.back++ }).observe(document.querySelector('.stage'), { childList: true, subtree: true }) })
    answer()
    await expect(rowOf(page, 'Listed late')).toBeVisible()
    expect(await page.evaluate(() => window.back)).toBe(0)
    expect(seen.dismissed).toEqual([idOf('shell')])
    expect(errors).toEqual([])
    await context.close()
  }

  // An agent in a terminal keeps its steps over it as well. Its prompt's pictures are nowhere, so they are not read. When it
  // ends, they go: what they say is not so any more. The keyboard that was on them is where a shell that ends leaves it.
  {
    const pictures = [], session = its({ structured: false })
    let shell
    const { context, page, card, step, errors } = await open({ width: 1440, routes: there, session, before: async page => {
      await page.route(/\/images\/\d$/, route => { pictures.push(route.request().url()); return route.fulfill({ contentType: 'image/png', body: picture }) })
      shell = await shelled(page)
    } }, 'code', [one('code', { structured: false, images: [{ mime: 'image/png', size: 70 }] })])
    const over = page.locator('.stage > .start-ready')
    await expect(card).toHaveClass(/terminal/)
    await expect(page.getByRole('textbox', { name: /^Message/ })).toHaveCount(0)
    step('code', begun())
    await expect(page).toHaveURL(theirAddress)
    await expect(page.locator('.xterm')).toBeVisible()
    await expect(rows(over).locator('.text > :first-child')).toHaveText(['vm-42e0 is running on studio', 'acme/site is cloned', 'Your skills are there', 'OpenCode is running'])
    await inShell(page)
    await button(over, 'Hide steps').click()
    await expect(over.locator('p')).toHaveText('Ready in 1 min 12 s. microVM, code, skills and OpenCode.')
    expect(pictures).toEqual([])
    session.state = 'exited'
    shell.drop()
    await expect(page.locator('.stage > .pane')).toHaveAttribute('data-connection-state', 'ended')
    await expect(over).toHaveCount(0)
    await expect(page.locator('.ended-banner')).toBeVisible()
    await inShell(page)
    expect(errors).toEqual([])
    await context.close()
  }

  // The page of a start that has worked goes on to its session at once.
  {
    const { page, context } = await openWorkspace(browser, { height: 900, width: 1440, routes: there })
    await serveStarts(page, { starts: [one('code', begun())], session: its(), machines: [machine] })
    await streamed(page)
    await page.goto(address('code'))
    await expect(page).toHaveURL(theirAddress)
    await expect(lineOf(page)).toContainText('Ready in 1 min 12 s.')
    await context.close()
  }

  // A session that has ended and was archived meanwhile, as in another tab: its start is not said to be starting for ever.
  {
    const over = begun({ messages: [{ id: 'message-0123456789', text: 'Hello', failed: true }] }, Date.now() - 132000)
    const { context, page } = await openWorkspace(browser, { height: 900, width: 1440, routes: there })
    await serveStarts(page, { starts: [one('code', over)], sessions, machines: [machine] })
    await page.goto(`${base}/sessions?view=terminal&agent=a1&session=s-tidy`)
    await expect(rowOf(page, 'Tidy the import screen')).toHaveClass(/selected/)
    await expect(rowOf(page)).toHaveCount(0)
    await page.goto(address('code'))
    await expect(page).toHaveURL(theirAddress)
    await expect(rowOf(page)).toHaveCount(0)
    await context.close()
  }

  // A failed start whose session turned out to run: the page stays, with what was written, and offers the session.
  {
    const waiting = [{ id: 'message-0123456789', text: 'And check the linter' }]
    const { context, page, card, errors } = await open({ ...talk, width: 1440, session: its() }, 'uncertain', [one('uncertain', { ...states.uncertain, messages: waiting })])
    await expect(rowOf(page).getByRole('button', { name: `Actions for ${TITLE}` })).toHaveCount(1) // the session's row
    expect(await buttons(card)).toEqual(['Open session', 'Try again', 'Dismiss'])
    await expect(button(card, 'Open session')).toHaveClass(/primary/)
    await page.waitForTimeout(1200)
    expect(page.url()).toBe(address('uncertain'))
    await expect(queuedOf(page)).toContainText('And check the linter')
    // A browser may bring the page back as it was left, so its buttons must not stay off. Playwright turns that off, but a
    // navigation that is cancelled leaves the page where it is too.
    const left = [], stay = route => {
      if (!route.request().isNavigationRequest()) return route.fallback()
      left.push(route.request().url())
      return route.abort('aborted')
    }
    const pressed = async (name, to) => {
      await page.route(/\/sessions\?/, stay)
      await button(card, name).click()
      await expect.poll(() => left.splice(0)).toEqual([base + to])
      for (const one of ['Open session', 'Try again', 'Dismiss']) await expect(button(card, one), `${one} after ${name}`).toBeEnabled()
      await page.unroute(/\/sessions\?/, stay)
    }
    await pressed('Open session', '/sessions?agent=v1&session=s1')
    await button(card, 'Open session').click()
    await expect(page).toHaveURL(/agent=v1&session=s1/)
    await expect(boxOf(page)).toBeVisible()
    // The start is still there with its message, one step back.
    await page.goBack()
    await expect(queuedOf(page)).toContainText('And check the linter')
    await pressed('Dismiss', '/sessions?view=terminal')
    expect(errors).toEqual([])
    await context.close()
  }

  // The keyboard's place on a start's row stays on that row when its project comes, and when its session does.
  for (const [mini, opened] of [[false, true], [false, false], [true, false]]) {
    let projects = [site]
    const { context, page, step } = await open({ ...talk, width: 1440, sessions, session: its({ projectId: 'p9' }), routes: { ...there, '/api/v2/folder-projects': () => ({ projects, savedWaiting: 0 }) } }, 'code', [one('code')])
    const what = `${mini ? 'the rail' : 'the panel'}, ${opened ? 'its page' : 'another session'} open`
    if (!opened) { await rowOf(page, 'Tidy the import screen').getByRole('button').first().click(); await expect(page).toHaveURL(/s-tidy/) }
    if (mini) await page.getByRole('button', { name: 'Shrink sessions to a mini rail' }).click()
    const row = mini ? page.locator('#terminal-sessions.session-rail').getByRole('button', { name: new RegExp(`^${TITLE}`) }) : rowOf(page).locator('button').first()
    // The rail has no button for it, and waits for the next listing.
    const again = async () => { const listed = page.waitForResponse(/\/terminal\/sessions(\?|$)/); if (!mini) await page.getByRole('button', { name: 'Refresh status' }).evaluate(node => node.click()); await listed }
    await row.focus()
    projects = [site, { ...site, id: 'p9', name: 'site copy', host: 'v1', position: 1 }]
    step('code', { vm, projectId: 'p9', session: theirs, steps: stepsAt('agent') })
    await again()
    await expect(row, what).toHaveAccessibleName(/agent$/)
    await expect(row, `${what}: its project`).toBeFocused()
    step('code', begun())
    await again()
    await expect(row, what).toHaveAccessibleName(/, running$/)
    await expect(row, `${what}: its session`).toBeFocused()
    await context.close()
  }

  // What "Change the setup" opens. The machines can do all that the form asks, and no default is what a start below was asked with.
  const other = await tall(), hex = expect.stringMatching(/^[0-9a-f]{32}$/), VM_LINE = 'Starts in vm-42e0, which has the code.'
  const NO_BOX = 'A terminal takes no queued messages. Copy what you need into the prompt:', UNFIT = "The microVM from before can't be used, so reet makes another.", LOST = /^We didn't hear back, so the agent may have started\./
  const doing = over => ({ launch: true, tools: ['claude', 'codex', 'opencode', 'cline'], worktree: true, agentsV2: true, uploads: true, yolo: true, with: true, repoClone: true, repoList: true,
    acp: true, acpStartOptions: true, acpWorktree: true, acpProvider: true, acpAgents: [['opencode', 'opencode'], ['claude', 'claude-agent-acp'], ['cline', 'cline']].map(([tool, adapter]) => ({ tool, adapter, state: 'available' })), ...over })
  const hosting = { vmMake: true, vmEnd: true, vmHost: { maxVMs: 2, cpus: 2, memoryMiB: 4096, diskGiB: 20, signIns: ['GH_TOKEN'], copy: true } }
  function world(over = {}) {
    const machines = [['a1', 'studio'], ['a2', 'attic']].map(([id, host]) => { const one = terminalMachine(id, host, true); Object.assign(one.capabilities, doing(structuredClone(hosting))); return one })
    const inside = { ...terminalMachine('v1', 'vm-42e0.studio', true), parentId: 'a1' }
    Object.assign(inside.capabilities, doing())
    const projects = [{ ...site, remote: 'acme/shop', defaultTool: 'claude', defaultModel: 'sonnet', defaultEffort: 'low' }, { ...site, id: 'p2', name: 'docs', dir: '/home/dev/docs', position: 1 },
      { ...site, id: 'p-vm', name: 'site', host: 'v1', machine: 'vm-42e0.studio', dir: '/home/ubuntu/reet/repos/acme/site', origin: 'acme/site', cloned: true, temporary: true, position: 2 }]
    const it = { machines, vms: [inside], projects, profile: { defaultTool: 'codex', defaultModel: 'gpt-5-codex', defaultEffort: 'low', defaultClineSource: 'cline-pass' }, ...over }
    const routes = { ...there, '/api/v2/settings/yolo': { allowed: true, changedBy: 'Sam' }, '/api/v2/terminal/machines': () => ({ machines: it.machines, vms: it.vms }), '/api/v2/folder-projects': () => ({ projects: it.projects, savedWaiting: 0 }), '/api/v2/folder-projects/github-repos': { repos: [], more: false },
      '/api/v2/profile': (_, { theme }) => ({ user: { id: 1, name: 'Sam', email: 'sam@example.test', role: 'owner' }, sessionCount: 1, accounts: true, profile: { theme, timezone: 'Europe/London', dateFormat: '', shelfView: 'list', cardsExpanded: false, hostedPrefix: 'reet-', updatedAt: 1, ...it.profile } }),
      ...Object.fromEntries(projects.map(({ id }) => [`/api/v2/folder-projects/${id}`, () => it.projects.find(p => p.id === id) ?? { status: 404, json: { error: "That project isn't on this account.", code: 'project_not_found' } }])) }
    return { it, options: { routes, before: streamed, serves: { machines: () => [...it.machines, ...it.vms], projects: () => it.projects, account: { yolo: true }, onpost: body => it.onpost?.(body) } } }
  }
  /** The form that is open, by what a person sees of it. */
  const formOn = page => {
    const dialog = page.getByRole('region', { name: 'Start an agent', exact: true }), select = name => dialog.getByRole('combobox', { name, exact: true })
    return { dialog, select, radio: name => dialog.getByRole('radio', { name, exact: true }), prompt: dialog.getByRole('textbox', { name: /Opening prompt/ }), model: dialog.getByRole('button', { name: /^Model:/ }),
      runs: dialog.getByRole('radiogroup', { name: 'Runs', exact: true }), fresh: dialog.getByRole('button', { name: 'Use a new microVM', exact: true }), unsent: dialog.getByRole('list', { name: NO_BOX, exact: true }), trust: dialog.getByRole('checkbox', { name: /^I trust this folder/ }), pictures: dialog.getByRole('list', { name: 'Images to attach', exact: true }).getByRole('listitem'),
      start: dialog.getByRole('button', { name: 'Start', exact: true }), again: dialog.getByRole('button', { name: 'Try the same request again', exact: true }), status: dialog.locator('.launch-foot').getByRole('status'),
      plan: dialog.getByRole('list', { name: 'What happens when you press Start', exact: true }).locator('.what'), attach: (...files) => dialog.locator('input[type=file]').setInputFiles(files.map((buffer, n) => ({ name: `${n}.png`, mimeType: 'image/png', buffer }))) }
  }
  const agree = async (page, form, words) => {
    await form.radio('YOLO').click()
    await expect(page.getByRole('alertdialog')).toContainText(words)
    await page.getByRole('alertdialog').getByRole('button', { name: 'Start with YOLO' }).click()
    await expect(form.radio('YOLO')).toBeChecked()
  }
  /** Fails the start `id` where its code has reached its microVM, or not. */
  const fails = (step, id, reached) => step(id, { state: 'failed', ...(reached ? { vm, projectId: 'p-vm', code: 'tool_not_installed', sentence: 'The microVM is ready, but it has no OpenCode.', steps: stepsAt('agent', { state: 'failed' }) } : { code: 'invalid_repo', sentence: refused, steps: stepsAt('code', { state: 'failed' }) }) })
  const change = page => page.locator('.start-stage').getByRole('button', { name: 'Change the setup', exact: true }).click()
  /** The bytes of the pictures that the server holds for a start. */
  const heldOf = (page, id, count) => page.evaluate(async ([id, count]) => Promise.all(Array.from({ length: count }, async (_, n) => { const answer = await fetch(`/api/v2/terminal/starts/${id}/images/${n}`); return answer.ok ? (await answer.arrayBuffer()).byteLength : answer.status })), [id, count])
  /** What the page asks of the starts, but for its reads, in order. */
  const asksOf = page => { const all = []; page.on('request', request => { const [, id, rest] = /\/terminal\/starts(?:\/([0-9a-f]{32}))?(\/.*)?$/.exec(request.url()) ?? []; if (request.url().includes('/terminal/starts') && request.method() !== 'GET') all.push(`${id ?? 'new'} ${rest ?? ''}`.trim()) }); return all }
  const onPageOf = async (page, form, id) => { await expect(page).toHaveURL(new RegExp(`start=${id}$`)); await expect(form.dialog).toHaveCount(0); await expect(page.locator('.start-steps')).toBeVisible() }

  // The form stands in the place of the page, which has no top of its own to be measured from until it is shown again: with the start,
  // when that was set up again, and with its session, the page is as high as the window, and the site's header is whole.
  for (const from of ['the plus', 'the first page']) {
    const { options } = world(), { context, page, card, step, seen, errors } = await open({ width: 1440, ...options, session: its() }, 'code'), form = formOn(page)
    const whole = what => expect.poll(() => page.evaluate(() => [document.scrollingElement.scrollHeight, scrollY, document.querySelector('.site-header').getBoundingClientRect().top, document.querySelector('.workspace').getBoundingClientRect().bottom]), `${what}, from ${from}`).toEqual([900, 0, 0, 900])
    if (from === 'the first page') await page.route('**/api/**', async route => { await new Promise(resolve => setTimeout(resolve, 300)); await route.fallback() })
    await page.goto(`${base}/sessions`)
    if (from === 'the plus') {
      await page.getByRole('button', { name: 'Start a new session', exact: true }).first().click()
      await page.getByRole('region', { name: 'New session', exact: true }).getByRole('button', { name: 'Agent session', exact: true }).click()
    } else await page.getByRole('button', { name: 'Start an agent…', exact: true }).click()
    await form.select('Project').selectOption('p1')
    await form.select('Agent').selectOption('opencode')
    await form.prompt.fill('tidy the readme')
    await form.trust.check()
    await form.start.click()
    await expect(card).toBeVisible()
    await whole('its page')
    fails(step, seen.posts[0].requestId)
    await change(page)
    await form.start.click()
    await expect.poll(() => seen.posts.length).toBe(2)
    await expect(card.getByRole('heading')).toHaveText('Getting OpenCode ready')
    await whole('its page, set up again')
    step(seen.posts[1].requestId, begun())
    await expect(page.locator('.chat-pane')).toBeVisible()
    await whole('its session')
    expect(errors).toEqual([])
    await context.close()
  }

  // Every kind of start, made with the form and failed: the form that Change the setup opens posts the same again, whole, though
  // the project and the account have other defaults. Only the id differs, and the name of a worktree, which is made anew; and once
  // the code had reached its microVM, that is where it starts.
  const inFolder = async form => {
    await form.select('Folder').selectOption({ label: 'Type a path…' })
    await form.dialog.getByRole('textbox', { name: 'Folder path', exact: true }).fill('/home/dev/scratch')
  }
  const model = async (page, form, name) => {
    await form.model.click()
    await page.getByRole('listbox', { name: 'Model' }).getByRole('option', { name: 'Other…', exact: true }).click()
    await page.getByRole('textbox', { name: 'Model name', exact: true }).fill(name)
    await page.getByRole('button', { name: 'Use', exact: true }).click()
  }
  const repository = 'A repository from GitHub…', latest = { name: /^GitHub’s latest/ }
  const kinds = {
    'a folder on the machine': [{ label: 'No project — start in a folder' }, async (page, form) => {
      await form.select('Agent').selectOption('claude')
      await form.select('Session').selectOption('terminal')
      await inFolder(form)
      await model(page, form, 'opus')
      await form.select('Thinking').selectOption('high')
    }, { where: 'machine', dir: '/home/dev/scratch', tool: 'claude', model: 'opus', effort: 'high' }],
    'a project on the machine': ['p1', async (page, form) => {
      await form.radio('On the machine').check()
      await form.dialog.getByRole('button', latest).click()
      await form.select('Agent').selectOption('claude')
      await form.select('Session').selectOption('terminal')
      await expect(form.model).toHaveAccessibleName('Model: sonnet')
      await form.model.click()
      await page.getByRole('listbox', { name: 'Model' }).getByRole('option', { name: /^Agent default/ }).click()
      await form.select('Thinking').selectOption('')
      await form.dialog.getByText('Also in this session (optional)').click()
      await form.dialog.getByRole('checkbox', { name: 'docs' }).check()
      await form.dialog.getByLabel('docs: how this session uses it').selectOption('reference')
      await agree(page, form, 'studio')
    }, { where: 'machine', dir: site.dir, projectId: 'p1', tool: 'claude', yolo: true, pullLatest: true, with: [{ projectId: 'p2', label: 'reference' }], worktree: hex, project: 'site', base: 'main' }],
    'a repository in a microVM': [{ label: repository }, async (page, form) => {
      await form.select('Repository').fill('acme/site')
      await form.select('Agent').selectOption('opencode')
      await model(page, form, 'deepseek-v4.1-flash')
      await form.select('Effort').selectOption('high')
      await form.trust.check()
      await agree(page, form, 'a new reet microVM on studio')
      await form.attach(picture, other)
    }, { where: 'vm', repo: 'acme/site', tool: 'opencode', structured: true, trust: true, yolo: true, model: 'deepseek-v4.1-flash', effort: 'high', images: 2 }],
    "a project's repository in a microVM": ['p1', async (page, form) => {
      await form.select('Agent').selectOption('claude')
      await form.select('Session').selectOption('terminal')
      await agree(page, form, 'a new reet microVM on studio')
    }, { where: 'vm', from: 'github', code: 'acme/shop', projectId: 'p1', base: 'main', tool: 'claude', model: 'sonnet', effort: 'low', yolo: true }],
    "a project's folder in a microVM": ['p1', async (page, form) => {
      await form.radio('Copy my folder').check()
      await form.select('Agent').selectOption('opencode')
      await form.trust.check()
    }, { where: 'vm', from: 'folder', code: site.dir, projectId: 'p1', tool: 'opencode', structured: true, trust: true }],
    'a repository cloned on the machine': [{ label: repository }, async (page, form) => {
      await form.select('Repository').fill('acme/new')
      await form.radio('On the machine').check()
      await form.select('Agent').selectOption('cline')
      await form.select('Source').selectOption('')
      await agree(page, form, 'studio')
    }, { where: 'machine', repo: 'acme/new', tool: 'cline', structured: true, yolo: true }],
  }
  for (const [kind, [project, fill, asked]] of Object.entries(kinds)) {
    const { it, options } = world(), { context, page, step, seen, errors } = await open({ width: 1440, ...options }, 'code'), form = formOn(page)
    await page.goto(`${base}/sessions?agent=a1`)
    await page.getByRole('button', { name: 'Start a new session', exact: true }).first().click()
    await page.getByRole('region', { name: 'New session', exact: true }).getByRole('button', { name: 'Agent session', exact: true }).click()
    await form.select('Project').selectOption(project)
    await fill(page, form)
    await form.prompt.fill('tidy the readme')
    await form.start.click()
    await expect.poll(() => seen.posts.length, kind).toBe(1)
    const first = seen.posts[0], body = { agentId: 'a1', requestId: hex, title: 'Tidy the readme', cols: 100, rows: 30, prompt: 'tidy the readme', titleOrigin: 'prompt', ...asked }
    expect(first, kind).toEqual(body)
    await onPageOf(page, form, first.requestId)
    const again = async () => { await change(page); await expect(form.start).toBeEnabled(); if (first.images) await expect(form.pictures).toHaveCount(first.images); await form.start.click(); await expect(form.dialog).toHaveCount(0) }
    fails(step, first.requestId)
    await again()
    expect(seen.posts[1], `${kind}, again`).toEqual({ ...first, requestId: hex, ...(first.worktree ? { worktree: hex } : {}) })
    expect(new Set(seen.posts.map(post => post.requestId)).size).toBe(2)
    expect(seen.dismissed).toEqual([first.requestId])
    if (first.images) expect(await heldOf(page, seen.posts[1].requestId, 2)).toEqual([picture.length, other.length])
    if (asked.where === 'vm') {
      const inside = it.projects.find(p => p.id === 'p-vm')
      const { where, from, code, repo, projectId, base: branch, ...same } = first
      const inIt = { ...same, requestId: hex, where: 'machine', agentId: 'v1', projectId: 'p-vm', dir: inside.dir }
      fails(step, seen.posts[1].requestId, true)
      await expect(page.locator('.start-steps')).toContainText('The microVM is ready, but it has no OpenCode.')
      await change(page)
      await expect(form.runs).toContainText(VM_LINE)
      await expect(form.plan.first()).toHaveText('vm-42e0 on studio')
      await expect(form.plan.nth(1)).toHaveText('Already in vm-42e0')
      await form.start.click()
      await onPageOf(page, form, seen.posts.at(-1).requestId)
      expect(seen.posts[2], `${kind}, in the microVM that has the code`).toEqual(inIt)
      // That start is one in a microVM that is there, which is what it is made with again. A terminal in a repository asks for its worktree.
      step(seen.posts[2].requestId, { state: 'failed', code: 'invalid_repo', sentence: refused, steps: stepsAt('agent', { state: 'failed', names: ['machine', 'code', 'agent'] }) })
      await change(page)
      await expect(form.select('Machine')).toHaveValue('v1')
      await expect(form.select('Project')).toHaveValue('p-vm')
      await form.start.click()
      await onPageOf(page, form, seen.posts.at(-1).requestId)
      expect(seen.posts[3], `${kind}, there again`).toEqual({ ...inIt, ...(first.structured ? {} : { worktree: hex, project: 'site', base: 'main' }) })
      expect(seen.dismissed).toEqual(seen.posts.slice(0, 3).map(post => post.requestId))
    }
    // The clone got as far as a project there, which the press finds: all that was chosen goes with it, the yes too.
    if (asked.repo && asked.where === 'machine') {
      it.projects.push({ ...site, id: 'p-new', name: 'new', dir: '/home/dev/reet/repos/acme/new', origin: 'acme/new', cloned: true, position: 3 })
      fails(step, seen.posts[1].requestId)
      await again()
      const { repo, ...same } = first
      expect(seen.posts[2], `${kind}, a project by now`).toEqual({ ...same, requestId: hex, projectId: 'p-new', dir: '/home/dev/reet/repos/acme/new' })
    }
    expect(errors, kind).toEqual([])
    await context.close()
  }

  // One that a person wrote to while it started, whose microVM turns out to lack its agent. The form has all of it, and what is
  // started has it too: the pictures first, then the start, what was queued under the ids it had, and only then the old one goes. What
  // stood in the box and was not sent is in the new one's box.
  for (const [width, theme] of [[390, 'light'], [1440, 'dark']]) {
    const { it, options } = world()
    it.vms[0].capabilities = { ...it.vms[0].capabilities, tools: ['claude'], acpAgents: it.vms[0].capabilities.acpAgents.filter(one => one.tool === 'claude') }
    const start = one('code', { images: [{ mime: 'image/png', size: picture.length }, { mime: 'image/png', size: other.length }], launch: { ...startView().launch, trust: true, yolo: true } })
    const { context, page, card, step, seen, errors } = await open({ width, theme, touch: width === 390, ...options, before: async page => {
      await streamed(page)
      await page.route(new RegExp(`${idOf('code')}/images/\\d$`), route => route.fulfill({ contentType: 'image/png', body: route.request().url().endsWith('0') ? picture : other }))
    } }, 'code', [start]), form = formOn(page), asks = asksOf(page)
    for (const text of ['Also the docs', 'And the changelog']) { await boxOf(page).fill(text); await boxOf(page).press('Enter'); await expect(queuedOf(page)).toContainText(text) }
    await boxOf(page).fill('One more thing')
    fails(step, start.requestId, true)
    await expect(card).toContainText('The microVM is ready, but it has no OpenCode.')
    expect(await buttons(card)).toEqual(['Change the setup', 'Dismiss'])
    await button(card, 'Change the setup').click()
    await expect(form.select('Project').locator('option:checked')).toHaveText(repository)
    await expect(form.select('Machine')).toHaveValue('a1')
    await expect(form.select('Repository')).toHaveValue('acme/site')
    await expect(form.radio('In a reet microVM')).toBeChecked()
    await expect(form.runs).toContainText(VM_LINE)
    await expect(form.select('Agent')).toHaveValue('opencode')
    await expect(form.select('Session')).toHaveValue('reet')
    await expect(form.model).toHaveAccessibleName('Model: deepseek-v4.1-flash')
    await expect(form.select('Effort')).toHaveValue('high')
    await expect(form.prompt).toHaveValue(startView().launch.prompt)
    await expect(form.pictures).toHaveCount(2)
    await expect(form.dialog.getByText(/Attach (it|them) again/)).toHaveCount(0)
    await expect(form.trust).toBeChecked()
    await expect(form.radio('YOLO')).toBeChecked()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'no sideways scroll').toBe(true)
    if (width === 390) for (const target of [...await form.runs.locator('label').all(), form.fresh]) expect((await target.boundingBox()).height).toBeGreaterThanOrEqual(44)
    // As it was, the microVM's own answer is in the form, and nothing is let go of.
    await form.start.click()
    await expect(form.status).toHaveText("That agent isn't installed on that machine.")
    await expect(form.start).toBeEnabled()
    expect([seen.posts.length, seen.posts[0].agentId, seen.dismissed]).toEqual([1, 'v1', []])
    await form.select('Agent').selectOption('claude')
    await expect(form.radio('Ask me')).toBeChecked()
    await expect(form.select('Session')).toHaveValue('reet')
    await expect(form.runs).toContainText(VM_LINE)
    const held = seen.messages.map(({ message }) => message)
    asks.length = 0
    await form.start.click()
    const id = await expect.poll(() => seen.posts[1]?.requestId).toBeTruthy().then(() => seen.posts[1].requestId)
    await onPageOf(page, form, id)
    expect(seen.posts[1]).toEqual({ agentId: 'v1', requestId: hex, title: expect.any(String), cols: 100, rows: 30, tool: 'claude', structured: true, prompt: startView().launch.prompt, titleOrigin: 'prompt', dir: it.projects[2].dir, projectId: 'p-vm', where: 'machine', images: 2 })
    expect(asks).toEqual([`${id} /images/0`, `${id} /images/1`, 'new', `${id} /messages`, `${id} /messages`, `${start.requestId} /dismiss`])
    expect(seen.messages.slice(2)).toEqual(held.map(message => ({ id, message })))
    expect(await heldOf(page, id, 2)).toEqual([picture.length, other.length])
    await expect(queuedOf(page).getByRole('listitem')).toHaveText(['Also the docs', 'And the changelog'])
    await expect(page.getByRole('textbox', { name: 'Message Claude Code', exact: true })).toHaveValue('One more thing')
    await expect.poll(() => keptOf(page)).toEqual([[id, 'One more thing']])
    if (width === 1440) await expect(rowOf(page)).toHaveCount(1)
    expect(errors).toEqual([])
    await context.close()
  }

  // Another machine, project, repository, place or code is another start: it makes a microVM of its own.
  {
    const launch = { ...startView().launch, trust: true, yolo: true }
    const { options } = world(), { context, page, step, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { launch }), one('saved', { repo: 'acme/shop', launch: { ...launch, projectId: 'p1' } })]), form = formOn(page)
    for (const name of ['code', 'saved']) fails(step, idOf(name), true)
    const changes = {
      machine: form => form.select('Machine').selectOption('a2'), project: form => form.select('Project').selectOption('p1'), repository: form => form.select('Repository').fill('acme/shop'),
      code: form => form.radio('Copy my folder').check(), // for a clone of it, the yes was not for what is in the folder
    }
    for (const [what, to] of Object.entries(changes)) {
      if (what === 'code') await page.goto(address('saved'))
      await change(page)
      await expect(form.runs).toContainText(VM_LINE)
      await expect(form.radio('YOLO')).toBeChecked()
      await expect(form.trust).toBeChecked()
      await to(form)
      await expect(form.runs, what).toContainText('A fresh reet microVM')
      await expect(form.plan.first()).toHaveText(`New reet microVM on ${what === 'machine' ? 'attic' : 'studio'}`)
      await expect(form.radio('Ask me'), what).toBeChecked()
      await expect(form.trust, what).not.toBeChecked()
      await form.dialog.getByRole('button', { name: 'Cancel', exact: true }).click()
    }
    await change(page)
    await form.radio('On the machine').check()
    await expect(form.runs).toContainText('Runs on studio itself.')
    await expect(form.radio('Ask me')).toBeChecked()
    await expect(form.trust).not.toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }

  // The folder of its project is another one by now, and the yes was not for that. As it was, the yes stays, also for a project that
  // has no repository to clone, whose code would be a copy in a microVM. A project on another machine by now is started there.
  const attics = { host: 'a2', machine: 'attic' }
  for (const edit of [{}, { dir: '/home/dev/docs-2' }, attics]) {
    const moved = Object.keys(edit).length > 0, { it, options } = world(), docs = it.projects[1], launch = { ...startView().launch, projectId: docs.id, dir: docs.dir, trust: true, yolo: true }
    it.projects[1] = { ...docs, ...edit }
    const { context, page, step, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { where: 'machine', from: undefined, repo: undefined, projectId: docs.id, launch, steps: stepsAt('code', { names: ['machine', 'code', 'agent'] }) })]), form = formOn(page)
    step('code', { state: 'failed', code: 'folder_unavailable', sentence: "That folder isn't available on that machine.", steps: stepsAt('agent', { state: 'failed', names: ['machine', 'code', 'agent'] }) })
    await change(page)
    await expect(form.select('Machine')).toHaveValue(it.projects[1].host)
    await expect(form.radio('On the machine')).toBeChecked()
    await expect(form.radio(moved ? 'Ask me' : 'YOLO')).toBeChecked()
    await expect(form.trust).toBeChecked({ checked: !moved })
    await form.trust.check()
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect([seen.posts[0].agentId, seen.posts[0].where, seen.posts[0].dir, !!seen.posts[0].yolo]).toEqual([it.projects[1].host, 'machine', it.projects[1].dir, !moved])
    expect(errors).toEqual([])
    await context.close()
  }

  // Its project was edited since: the yes, the trust and the microVM are for the code that it had. Another folder of the same
  // repository is the same clone, and a start of an older server does not say which folder it copied. The form is on the machine that
  // the project is on by now, with all else as it was, and there is no yes for that machine.
  const elsewhere = { dir: '/home/dev/other' }, another = { ...elsewhere, remote: 'acme/other' }
  for (const [from, reached, edit, same, askedDir = site.dir] of [
    ['github', false, another, false], ['github', false, elsewhere, true], ['github', false, {}, true], ['github', true, another, false], ['github', true, elsewhere, true], ['github', true, {}, true],
    ['folder', false, another, false], ['folder', false, {}, true], ['folder', true, another, false], ['folder', true, {}, true], ['folder', true, {}, false, null],
    ['github', false, attics, false], ['github', true, attics, false], ['folder', false, attics, false], ['folder', true, attics, false],
  ]) {
    const what = JSON.stringify([from, reached, edit, askedDir]), { it, options } = world(), launch = { ...startView().launch, projectId: 'p1', trust: true, yolo: true }
    it.projects[0] = { ...it.projects[0], ...edit }
    const { context, page, step, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { from, repo: from === 'github' ? 'acme/shop' : undefined, askedDir: askedDir ?? undefined, launch })]), form = formOn(page)
    fails(step, idOf('code'), reached)
    await change(page)
    const now = it.projects[0], keeps = reached && same
    await expect(form.select('Machine'), what).toHaveValue(now.host)
    await expect(form.plan.first(), what).toHaveText(keeps ? 'vm-42e0 on studio' : `New reet microVM on ${now.machine}`)
    await expect(form.plan.nth(1), what).toHaveText(keeps ? 'Already in vm-42e0' : from === 'github' ? `Clone ${now.remote}` : `Copy ${now.dir}`)
    await expect(form.runs, what).toContainText(keeps ? VM_LINE : 'A fresh reet microVM')
    await expect(form.fresh, what).toHaveCount(keeps ? 1 : 0)
    await expect(form.radio(same ? 'YOLO' : 'Ask me'), what).toBeChecked()
    await expect(form.trust, what).toBeChecked({ checked: same })
    await form.trust.check()
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    const [{ agentId, where, projectId, yolo, model, effort }] = seen.posts
    expect([agentId, where, projectId, !!yolo, model, effort], what).toEqual([...(keeps ? ['v1', 'machine', 'p-vm', true] : [now.host, 'vm', 'p1', same]), launch.model, launch.effort])
    expect(errors).toEqual([])
    await context.close()
  }

  // The page reads its projects again while the form is open. One that a read is without for a moment changes nothing, and one that is
  // on another machine by now takes the form there, which has no yes.
  {
    const { it, options } = world(), { context, page, step, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { repo: 'acme/shop', askedDir: site.dir, launch: { ...startView().launch, projectId: 'p1', trust: true, yolo: true } })]), form = formOn(page)
    const all = it.projects, reads = projects => { it.projects = projects; return page.evaluate(() => document.dispatchEvent(new Event('visibilitychange'))) }
    fails(step, idOf('code'), true)
    await change(page)
    await reads(all.slice(1))
    await expect(form.dialog.getByText('Choose a project.')).toBeVisible()
    await reads(all)
    await expect(form.runs).toContainText(VM_LINE)
    await expect(form.radio('YOLO')).toBeChecked()
    await expect(form.trust).toBeChecked()
    await reads([{ ...all[0], ...attics }, ...all.slice(1)])
    await expect(form.select('Machine')).toHaveValue('a2')
    await expect(form.plan.first()).toHaveText('New reet microVM on attic')
    await expect(form.radio('Ask me')).toBeChecked()
    await expect(form.trust).not.toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }

  // A list that was on its way before that project was edited does not put it back under the form, which has read the new one.
  {
    const { it, options } = world(), { context, page, step, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { repo: 'acme/shop', askedDir: site.dir, launch: { ...startView().launch, projectId: 'p1', trust: true, yolo: true } })]), form = formOn(page)
    fails(step, idOf('code'))
    const all = '**/api/v2/folder-projects', old = { projects: it.projects, savedWaiting: 0 }
    let asked, release
    const waits = new Promise(resolve => { asked = resolve }), late = new Promise(resolve => { release = resolve })
    await page.route(all, async route => { asked(); await late; await route.fulfill({ json: old }) }, { times: 1 })
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await waits
    it.projects = [{ ...it.projects[0], ...another }, ...it.projects.slice(1)]
    await change(page)
    await expect(form.plan.nth(1)).toHaveText('Clone acme/other')
    const came = page.waitForResponse(all)
    release()
    await came
    await page.waitForTimeout(500) // longer than the page takes to show what it has read
    await expect(form.plan.nth(1)).toHaveText('Clone acme/other')
    await expect(form.radio('Ask me')).toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }

  // The projects are read before the form opens. When that fails it stays shut, the page says why, and the next press opens it.
  {
    const { options } = world(), { context, page, step, errors } = await open({ width: 1440, ...options }, 'code'), form = formOn(page)
    fails(step, idOf('code'))
    await expect(page.locator('.start-steps')).toContainText(refused)
    await page.route('**/api/v2/folder-projects', route => route.abort(), { times: 1 })
    await change(page)
    await expect(page.getByRole('alert')).toContainText("That didn't reach reet. Check your connection, then try again.")
    await expect(form.dialog).toHaveCount(0)
    await change(page)
    await expect(form.dialog).toBeVisible()
    await expect(form.prompt).toHaveValue(startView().launch.prompt)
    expect(errors).toEqual([])
    await context.close()
  }

  // The card's own buttons carry no yes to other code either. Try again says why it does not start, and Change the setup is there.
  {
    const { it, options } = world(), { context, page, card, step, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { repo: 'acme/shop', askedDir: site.dir, launch: { ...startView().launch, projectId: 'p1', trust: true, yolo: true } })]), form = formOn(page)
    fails(step, idOf('code'))
    it.projects[0] = { ...it.projects[0], ...another }
    await button(card, 'Try again').click()
    await expect(page.getByRole('alert')).toContainText(OTHER_CODE)
    expect(await buttons(card)).toEqual(['Try again', 'Change the setup', 'Dismiss'])
    expect([seen.retries.length, page.url()]).toEqual([1, address('code')])
    await change(page)
    await expect(form.radio('Ask me')).toBeChecked()
    await expect(form.trust).not.toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }

  // What is in the folder is other code than what is on GitHub: with a yes, a copy in place of the clone is chosen on the form, where
  // the yes is given again or not.
  for (const yes of ['yolo', 'trust']) {
    const { options } = world(), { context, page, card, step, seen, errors } = await open({ width: 1440, ...options, before: streamed }, 'code', [one('code', { repo: 'acme/shop', askedDir: site.dir, launch: { ...startView().launch, projectId: 'p1', [yes]: true } })]), form = formOn(page)
    await boxOf(page).fill('Also the docs')
    await boxOf(page).press('Enter')
    await expect(queuedOf(page)).toContainText('Also the docs')
    await boxOf(page).fill('One more thing')
    fails(step, idOf('code'))
    step('code', { canCopy: true })
    await button(card, 'Copy my folder instead').click()
    await expect(form.radio('Copy my folder')).toBeChecked()
    await expect(form.plan.nth(1)).toHaveText(`Copy ${site.dir}`)
    await expect(form.prompt).toHaveValue(startView().launch.prompt)
    await expect(form.radio('Ask me')).toBeChecked()
    await expect(form.trust).not.toBeChecked()
    await form.start.click()
    await expect(form.status).toHaveText('Tick “I trust this folder” to start the chat.')
    await form.trust.check()
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.retries).toEqual([])
    expect(seen.posts).toHaveLength(1)
    expect(seen.posts[0]).toMatchObject({ agentId: 'a1', where: 'vm', from: 'folder', projectId: 'p1', trust: true })
    expect(seen.posts[0]).not.toHaveProperty('yolo')
    await expect(queuedOf(page)).toContainText('Also the docs')
    await expect(boxOf(page)).toHaveValue('One more thing')
    expect(seen.dismissed).toEqual([idOf('code')])
    expect(errors).toEqual([])
    await context.close()
  }

  const fresh = { agentId: 'a1', requestId: hex, title: expect.any(String), cols: 100, rows: 30, tool: 'opencode', structured: true, trust: true, yolo: true, model: 'deepseek-v4.1-flash', effort: 'high', prompt: startView().launch.prompt, titleOrigin: 'prompt', where: 'vm', repo: 'acme/site' }
  // The microVM went away meanwhile, or the project there was moved, which is that code no more: found as the form opens, or by the
  // start itself, which is posted once more for a new one.
  const movedTo = to => ({ ...to, origin: undefined, cloned: undefined, temporary: undefined }) // as the server's edit leaves it
  for (const [found, to] of [['open'], ['both'], ['press'], ['post'], // `both`: a press while the form reads it
    ...[{ dir: '/home/ubuntu/other' }, attics].flatMap(to => ['open', 'press', 'post'].map(found => [found, to]))]) {
    const what = JSON.stringify([found, to]), { it, options } = world(), { context, page, step, seen, hold, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { launch: { ...startView().launch, trust: true, yolo: true } })]), form = formOn(page)
    fails(step, idOf('code'), true)
    let go
    const until = new Promise(resolve => { go = resolve }), gone = () => { if (to) it.projects = it.projects.with(-1, { ...it.projects.at(-1), ...movedTo(to) }); else if (found === 'post') it.vms[0].gone = true; else it.projects.pop() }
    it.onpost = () => { hold('post', until) }
    let read
    const reading = new Promise(resolve => { read = resolve })
    if (found === 'both') await page.route('**/api/v2/folder-projects/p-vm', async route => { await reading; await route.fallback() })
    if (found === 'open' || found === 'both') gone()
    if (found === 'press') await page.route('**/api/v2/folder-projects/p-vm', route => route.abort(), { times: 1 })
    await change(page)
    if (found === 'open') {
      await expect(form.status, what).toHaveText(UNFIT)
      await expect(form.runs).toContainText('A fresh reet microVM')
      await expect(form.plan.first()).toHaveText('New reet microVM on studio')
      await expect(form.radio('YOLO')).toBeChecked()
      await expect(form.trust).toBeChecked()
    } else await expect(form.runs, what).toContainText(VM_LINE)
    if (found === 'press' || found === 'post') { await page.waitForTimeout(300); gone() }
    await form.start.click()
    if (found === 'both') { await expect(form.status).toHaveText('Looking for vm-42e0…'); read() }
    await expect(form.status, what).toHaveText(`${found === 'open' ? '' : `${UNFIT} `}Starting OpenCode on studio…`)
    go()
    await expect(form.dialog).toHaveCount(0)
    const { posts } = seen
    expect(posts.map(post => post.agentId), what).toEqual(found === 'post' ? ['v1', 'a1'] : ['a1'])
    expect(posts.at(-1)).toEqual(fresh)
    expect(seen.dismissed).toEqual([idOf('code')])
    await onPageOf(page, form, posts.at(-1).requestId)
    expect(errors).toEqual([])
    await context.close()
  }

  // Without a yes the form does not follow that project either. With one, Try again says why it does not start.
  for (const yes of [false, true]) {
    const launch = { ...startView().launch, ...(yes ? { trust: true, yolo: true } : { tool: 'claude', structured: false, model: 'opus' }) }, { it, options } = world()
    const { context, page, card, step, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { tool: launch.tool, structured: launch.structured, launch })]), form = formOn(page)
    fails(step, idOf('code'), true)
    it.projects[2] = { ...it.projects[2], ...movedTo({ dir: '/home/ubuntu/other' }) }
    if (yes) {
      step('code', { code: 'folder_unavailable', sentence: "That folder isn't available on that machine." })
      await button(card, 'Try again').click()
      await expect(page.getByRole('alert')).toContainText(OTHER_CODE)
      expect([seen.retries.length, page.url()]).toEqual([1, address('code')])
    }
    await change(page)
    await expect(form.status).toHaveText(UNFIT)
    await expect(form.radio(yes ? 'YOLO' : 'Ask me')).toBeChecked()
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts.map(({ agentId, where, repo, dir, yolo }) => [agentId, where, repo, dir, !!yolo])).toEqual([['a1', 'vm', 'acme/site', undefined, yes]])
    expect(errors).toEqual([])
    await context.close()
  }

  // The person can let go of it too, and all else stays as it was.
  {
    const { options } = world(), { context, page, step, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { launch: { ...startView().launch, trust: true, yolo: true } })]), form = formOn(page)
    fails(step, idOf('code'), true)
    await change(page)
    await expect(form.runs).toContainText(VM_LINE)
    await form.fresh.press('Enter')
    await expect(form.fresh).toHaveCount(0)
    await expect(form.radio('In a reet microVM')).toBeFocused()
    await expect(form.runs).toContainText('A fresh reet microVM')
    await expect(form.plan.first()).toHaveText('New reet microVM on studio')
    await expect(form.status).toHaveText('')
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts).toEqual([fresh])
    expect(seen.dismissed).toEqual([idOf('code')])
    expect(errors).toEqual([])
    await context.close()
  }

  // A 404 that is not the server's own says nothing of the microVM, and starts nothing by itself.
  {
    const { options } = world(), { context, page, step, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { launch: { ...startView().launch, trust: true, yolo: true } })]), form = formOn(page)
    fails(step, idOf('code'), true)
    const astray = route => route.fulfill({ status: 404, contentType: 'text/plain', body: 'not found' })
    await page.route('**/api/v2/folder-projects/p-vm', astray, { times: 1 })
    await page.route(/\/terminal\/starts$/, astray, { times: 1 })
    const read = page.waitForResponse('**/api/v2/folder-projects/p-vm')
    await change(page)
    await read
    await form.start.click()
    await expect(form.status).toHaveClass(/bad/)
    await expect(form.runs).toContainText(VM_LINE)
    expect(seen.posts).toEqual([])
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts.map(post => post.agentId)).toEqual(['v1'])
    expect(errors).toEqual([])
    await context.close()
  }

  // Its machine went away with it: nothing more is started, and nothing says that it is.
  {
    const { it, options } = world(), { context, page, step, seen, hold, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { launch: { ...startView().launch, trust: true, yolo: true } })]), form = formOn(page)
    fails(step, idOf('code'), true)
    let go
    hold('post', new Promise(resolve => { go = resolve }))
    await change(page)
    it.vms[0].gone = true
    await form.start.click()
    await expect(form.status).toHaveText('Starting OpenCode on vm-42e0…')
    it.machines[0] = { ...it.machines[0], ready: false }
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await expect(form.select('Machine').locator('option:checked')).toContainText('not ready')
    go()
    await expect(form.start).toBeDisabled()
    await expect(form.status).toHaveText(UNFIT)
    await expect(form.select('Machine')).toBeFocused()
    expect(seen.posts).toHaveLength(1)
    expect(errors).toEqual([])
    await context.close()
  }

  // Back leaves the failed start as it was, with the keyboard where it was, and it can be opened again.
  {
    const { options } = world(), { context, page, card, step, seen, errors } = await open({ width: 1440, ...options }, 'code'), form = formOn(page)
    fails(step, idOf('code'))
    await expect(card).toContainText(refused)
    const was = await buttons(card)
    for (const leave of [() => form.dialog.getByRole('button', { name: 'Cancel', exact: true }).click(), () => page.keyboard.press('Escape')]) {
      await change(page)
      await expect(form.dialog).toBeVisible()
      await form.prompt.fill('Something else')
      await leave()
      await expect(form.dialog).toHaveCount(0)
      await expect(card.getByRole('heading', { level: 2 })).toBeFocused()
      expect(await buttons(card)).toEqual(was)
    }
    await expect(page.locator('.row.user .bubble')).toHaveText(startView().launch.prompt)
    expect([seen.posts, seen.dismissed, seen.images]).toEqual([[], [], []])
    expect(page.url()).toBe(address('code'))
    expect(errors).toEqual([])
    await context.close()
  }

  // reet restarted: its pictures went with the start, and all else is from what the page last saw of it.
  {
    const { options } = world(), images = [picture, picture].map(({ length: size }) => ({ mime: 'image/png', size }))
    const { context, page, drop, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { images, launch: { ...startView().launch, trust: true, yolo: true } })]), form = formOn(page)
    drop('code')
    await expect(page.locator('.start-stage')).toContainText('reet restarted while this was starting.')
    await change(page)
    await expect(form.prompt).toHaveValue(startView().launch.prompt)
    await expect(form.select('Repository')).toHaveValue('acme/site')
    await expect(form.runs).toContainText('A fresh reet microVM')
    await expect(form.dialog.getByText('2 pictures are gone. Attach them again.')).toBeVisible()
    await form.attach(picture)
    await expect(form.dialog.getByText('1 picture is gone. Attach it again.')).toBeVisible()
    await form.attach(picture)
    await expect(form.dialog.getByText(/Attach (it|them) again/)).toHaveCount(0)
    await expect(form.radio('YOLO')).toBeChecked()
    await form.select('Machine').selectOption('a2')
    await expect(form.radio('Ask me')).toBeChecked()
    await form.trust.check()
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts).toHaveLength(1)
    expect(seen.posts[0]).toMatchObject({ agentId: 'a2', where: 'vm', repo: 'acme/site', images: 2, trust: true, tool: 'opencode', structured: true })
    expect(seen.posts[0]).not.toHaveProperty('yolo')
    expect(seen.dismissed).toEqual([idOf('code')])
    expect(errors).toEqual([])
    await context.close()
  }

  // A page that is opened once it holds no pictures any more says how many it had, and draws none.
  for (const over of [{ state: 'stopped', steps: stepsAt('code', { state: 'stopped' }) }, { ...states.failed, canRetry: false }]) {
    const { options } = world(), { context, page, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { ...over, askedImages: 2 })]), form = formOn(page)
    await expect(page.locator('.row.user .bubble')).toHaveText(startView().launch.prompt)
    await change(page)
    await expect(form.dialog.getByText('2 pictures are gone. Attach them again.')).toBeVisible()
    await form.attach(picture)
    await expect(form.dialog.getByText('1 picture is gone. Attach it again.')).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
  }

  // One that had them drawn keeps them as it is stopped, and none is broken.
  {
    const { options } = world(), images = [picture, other].map(({ length: size }) => ({ mime: 'image/png', size }))
    const { context, page, step, errors } = await open({ width: 1440, ...options, before: async page => {
      await streamed(page)
      await page.route(new RegExp(`${idOf('code')}/images/\\d$`), route => route.fulfill({ contentType: 'image/png', body: other }))
    } }, 'code', [one('code', { images })]), drawn = page.locator('.row.user img')
    await expect(drawn).toHaveCount(2)
    step('code', { state: 'stopped', steps: stepsAt('code', { state: 'stopped' }) })
    await expect(page.locator('.start-steps')).toContainText('Stopped before OpenCode started')
    await page.waitForTimeout(300)
    expect(await drawn.evaluateAll(all => all.map(image => image.naturalWidth))).toEqual([600, 600])
    expect(errors).toEqual([])
    await context.close()
  }

  // The answer to the new start is lost: nothing is handed on until it is known to be there, and then once.
  {
    const { options } = world(), messages = [1, 2].map(n => ({ id: `message-${n}-0000000`, text: `Message ${n}` }))
    const { context, page, step, seen, lose, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { messages, launch: { ...startView().launch, trust: true } })]), form = formOn(page)
    fails(step, idOf('code'))
    await change(page)
    lose('post')
    await form.start.click()
    await expect(form.status).toHaveText(LOST)
    expect([seen.messages, seen.dismissed]).toEqual([[], []])
    lose('messages') // and one of a message, which is asked for again under its id
    await form.again.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts[1]).toEqual(seen.posts[0])
    const id = seen.posts[0].requestId
    expect(seen.messages).toEqual([messages[0], messages[0], messages[1]].map(message => ({ id, message })))
    await expect(queuedOf(page).getByRole('listitem')).toHaveText(['Message 1', 'Message 2'])
    expect(seen.dismissed).toEqual([idOf('code')])
    expect(errors).toEqual([])
    await context.close()
  }

  // The answer to a message was lost. If the old start has it, it is handed on, and the box is empty; if it never got there, also when
  // it was asked again, it is text that was not sent, and stands in the new one's box.
  for (const reached of [true, false]) {
    const { options } = world(), { context, page, step, seen, lose, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { launch: { ...startView().launch, trust: true } })]), form = formOn(page)
    if (reached) lose('messages')
    else await page.route(/\/messages$/, route => route.abort(), { times: 2 })
    await boxOf(page).fill('Also the docs')
    await boxOf(page).press('Enter')
    await expect(page.locator('.start-view')).toContainText('reach')
    fails(step, idOf('code'))
    await change(page)
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    const id = seen.posts[0].requestId
    expect(seen.messages.filter(sent => sent.id === id).map(({ message }) => message.text)).toEqual(reached ? ['Also the docs'] : [])
    await expect(boxOf(page)).toHaveValue(reached ? '' : 'Also the docs')
    await expect(queuedOf(page)).toHaveCount(reached ? 1 : 0)
    if (!reached) { await boxOf(page).press('Enter'); await expect(queuedOf(page).getByRole('listitem')).toHaveText(['Also the docs']) }
    expect(seen.dismissed).toEqual([idOf('code')])
    expect(errors).toEqual([])
    await context.close()
  }

  // What a start still held goes with the person: what the new one's chat did not take for certain is text in its box, in the order it
  // was written and before what was not sent yet. None is tried after one that was not taken. The old start goes, stopped or failed.
  const held = ['Also the docs', 'And the changelog', 'And the tests'].map((text, n) => ({ id: `message-${n + 1}-0000000`, text })), typed = 'One more thing'
  for (const [why, tried] of Object.entries({ 'it fails at once': [0], 'one is refused': [0, 1], 'its answers are lost': [0, 1, 1] })) {
    const { it, options } = world(), { context, page, step, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { messages: held, launch: { ...startView().launch, trust: true } })]), form = formOn(page)
    await boxOf(page).fill(typed)
    step('code', { state: 'stopped', steps: stepsAt('code', { state: 'stopped' }) })
    if (why === 'it fails at once') it.onpost = () => ({ state: 'failed', code: 'invalid_repo', sentence: refused, steps: stepsAt('code', { state: 'failed' }) })
    const asked = []
    await page.route(/\/messages$/, route => {
      const { id } = route.request().postDataJSON()
      asked.push(id)
      if (id !== held[1].id) return route.fallback()
      return why === 'one is refused' ? route.fulfill({ status: 409, json: { error: 'Ten messages are waiting already.', code: 'messages_full' } }) : route.abort()
    })
    await change(page)
    await expect(form.unsent).toHaveCount(0)
    await form.start.click()
    await onPageOf(page, form, await expect.poll(() => seen.posts[0]?.requestId).toBeTruthy().then(() => seen.posts[0].requestId))
    const { requestId: id } = seen.posts[0], rest = why === 'it fails at once' ? held : held.slice(1), text = [...rest.map(message => message.text), typed].join('\n\n')
    expect(asked, why).toEqual(tried.map(n => held[n].id))
    await expect(boxOf(page), why).toHaveValue(text)
    await expect(queuedOf(page).getByRole('listitem'), why).toHaveText(held.slice(0, held.length - rest.length).map(message => message.text))
    await expect.poll(() => keptOf(page), why).toEqual([[id, text]])
    expect(seen.dismissed, why).toEqual([idOf('code')])
    await expect(rowOf(page), why).toHaveCount(1)
    // It is there to be read under the start that failed, and goes with the next one, where it can be sent.
    if (why === 'it fails at once') {
      await expect(boxOf(page)).toBeVisible()
      await expect(boxOf(page)).toHaveJSProperty('readOnly', true)
      it.onpost = undefined
      await change(page)
      await form.trust.check()
      await form.start.click()
      await onPageOf(page, form, await expect.poll(() => seen.posts[1]?.requestId).toBeTruthy().then(() => seen.posts[1].requestId))
      await expect(boxOf(page)).toHaveValue(text)
      await expect(boxOf(page)).toHaveJSProperty('readOnly', false)
      expect([asked.length, seen.dismissed]).toEqual([1, [idOf('code'), id]])
    }
    expect(errors, why).toEqual([])
    await context.close()
  }

  // A terminal has no box, which the form says before the press, with all that would not go along. The old start is left as it is.
  for (const why of ['failed', 'stopped', 'restarted']) {
    const long = { id: 'message-9-0000000', text: `In this order:\n${'one\n'.repeat(12)}and then the rest` }
    const { options } = world(), { context, page, step, drop, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { messages: [held[0], long], launch: { ...startView().launch, trust: true } })]), form = formOn(page)
    await boxOf(page).fill(typed)
    if (why === 'failed') fails(step, idOf('code'))
    if (why === 'stopped') step('code', { state: 'stopped', steps: stepsAt('code', { state: 'stopped' }) })
    if (why === 'restarted') drop('code')
    await change(page)
    await expect(form.unsent, why).toHaveCount(0)
    await form.select('Session').selectOption('terminal')
    await expect(form.unsent, why).toBeVisible()
    // Whole, and as the person wrote it.
    expect(await form.unsent.evaluate(list => [...list.children].map(item => { getSelection().selectAllChildren(item); return [getSelection().toString(), item.scrollHeight <= item.clientHeight + 2] })), why).toEqual([held[0].text, long.text, typed].map(text => [text, true]))
    await form.select('Session').selectOption('reet')
    await expect(form.unsent, why).toHaveCount(0)
    await form.select('Session').selectOption('terminal')
    await form.select('Thinking').selectOption('') // it offers no level
    await form.start.click()
    await onPageOf(page, form, await expect.poll(() => seen.posts[0]?.requestId).toBeTruthy().then(() => seen.posts[0].requestId))
    expect([seen.messages, seen.dismissed], why).toEqual([[], []])
    if (why === 'failed') {
      await expect(rowOf(page)).toHaveCount(2)
      await page.goto(address('code'))
      await expect(queuedOf(page)).toContainText(held[0].text)
      await expect(boxOf(page)).toHaveValue(typed)
    }
    expect(errors, why).toEqual([])
    await context.close()
  }

  // A choice that is not there any more is for the person to make: it is empty, with the form's own words, and nothing stands in for it.
  {
    const mine = { ...startView().launch, projectId: 'p1', dir: site.dir, tool: 'claude', trust: true, structured: false, model: 'opus', effort: 'high' }
    const there = { where: 'machine', from: undefined, repo: undefined, structured: false, tool: 'claude', projectId: 'p1', launch: mine, steps: stepsAt('code', { names: ['machine', 'code', 'agent'] }) }
    for (const [lost, { over = there, lose, say, field, at }] of Object.entries({
      project: { lose: it => { it.projects.shift() }, field: 'Project', say: 'Choose a project.' },
      machine: { over: { ...there, projectId: undefined, launch: { ...mine, projectId: '', dir: '/home/dev/scratch' } }, lose: it => { it.machines.shift() }, field: 'Machine', say: 'Choose a machine.' },
      agent: { lose: it => { it.machines[0].capabilities.tools = ['codex', 'opencode'] }, field: 'Agent', say: 'Choose an agent.' },
      'the microVMs': { over: { launch: { ...startView().launch, trust: true, yolo: true } }, lose: it => { delete it.machines[0].capabilities.vmHost }, at: 'press', say: 'The session now runs on studio: press Start again if that is right.' },
      'the chat of the machine that its project is on by now': { over: { ...there, structured: true, tool: 'opencode', launch: { ...mine, tool: 'opencode', structured: true } }, lose: it => { it.projects[0] = { ...it.projects[0], host: 'a2', machine: 'attic' }; it.machines[1].capabilities.acpAgents = [] }, at: 'press', say: 'The session is now the OpenCode TUI: press Start again if that is right.' },
      'the copy': { over: { from: 'folder', repo: undefined, launch: { ...startView().launch, projectId: 'p1', trust: true } }, lose: it => { it.machines[0].capabilities.vmHost.copy = false }, at: 'press', say: 'Update reet on studio to copy folders into VMs.' },
    })) {
      const { it, options } = world()
      lose(it)
      const { context, page, step, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', over)]), form = formOn(page)
      step('code', { state: 'failed', code: 'invalid_repo', sentence: refused, steps: stepsAt('code', { state: 'failed' }) })
      await change(page)
      if (at) {
        await form.start.click()
        await expect(form.status, lost).toHaveText(say)
      } else {
        await expect(form.select(field), lost).toHaveValue('')
        await expect(form.dialog.getByText(say, { exact: true }), lost).toBeVisible()
        await expect(form.start, lost).toBeDisabled()
      }
      await expect(form.prompt).toHaveValue(startView().launch.prompt)
      expect(seen.posts, lost).toEqual([])
      // The next press is for what the form has now, and no yes of before is for that.
      if (lost === 'the microVMs') {
        await expect(form.radio('Ask me')).toBeChecked()
        await form.start.click()
        await expect(form.status).toHaveText('Tick “I trust this folder” to start the chat.')
        await form.trust.check()
        await form.start.click()
        await expect(form.dialog).toHaveCount(0)
        expect(seen.posts[0]).toMatchObject({ agentId: 'a1', where: 'machine', repo: 'acme/site', trust: true })
        expect(seen.posts[0]).not.toHaveProperty('yolo')
      }
      expect(errors, lost).toEqual([])
      await context.close()
    }
  }

  // A linked project that is gone, or that cannot be used where the session runs, is left out, and the form says so.
  {
    const launch = { ...startView().launch, projectId: 'p1', dir: site.dir, tool: 'claude', structured: false, model: 'opus', with: [{ projectId: 'p2', label: 'reference' }, { projectId: 'p-gone', label: 'change' }] }
    const { options } = world(), { context, page, step, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { where: 'machine', from: undefined, repo: undefined, structured: false, tool: 'claude', projectId: 'p1', launch, steps: stepsAt('code', { names: ['machine', 'code', 'agent'] }) })]), form = formOn(page)
    step('code', { state: 'failed', code: 'folder_unavailable', sentence: "That folder isn't available on that machine.", steps: stepsAt('agent', { state: 'failed', names: ['machine', 'code', 'agent'] }) })
    await change(page)
    const out = form.dialog.getByText(/from before (is|are) not offered here/)
    await expect(out).toHaveText('! A linked project from before is not offered here, so it is left out.')
    await form.radio('In a reet microVM').check()
    await expect(out).toHaveText('! 2 linked projects from before are not offered here, so they are left out.')
    await form.radio('On the machine').check()
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts[0].with).toEqual([{ projectId: 'p2', label: 'reference' }])
    expect(errors).toEqual([])
    await context.close()
  }

  // A machine that is reconnecting as the form opens has no agents for a moment, which is no change of the person's.
  {
    const { it, options } = world(), caps = it.machines[0].capabilities
    Object.assign(it.machines[0], { ready: false, capabilities: undefined })
    const { context, page, step, seen, errors } = await open({ width: 1440, ...options }, 'code', [one('code', { launch: { ...startView().launch, trust: true, yolo: true } })]), form = formOn(page)
    fails(step, idOf('code'))
    await change(page)
    await expect(form.start).toBeDisabled()
    await page.waitForTimeout(500)
    Object.assign(it.machines[0], { ready: true, capabilities: caps })
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await expect(form.start).toBeEnabled()
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts[0]).toMatchObject({ where: 'vm', repo: 'acme/site', tool: 'opencode', structured: true, trust: true, yolo: true, model: 'deepseek-v4.1-flash', effort: 'high' })
    expect(errors).toEqual([])
    await context.close()
  }

  // A plain terminal is set up again on the page that it was made on, and not on an agent's, filled in as it was.
  const terminalOn = page => {
    const dialog = page.getByRole('region', { name: 'New terminal session', exact: true }), field = name => dialog.getByLabel(name, { exact: true }), button = name => dialog.getByRole('button', { name, exact: true })
    return { dialog, machine: field('Machine'), folder: field('Folder'), name: field('New session name'), radio: name => dialog.getByRole('radio', { name, exact: true }), runs: dialog.getByRole('radiogroup', { name: 'Runs', exact: true }), start: button('New terminal'), cancel: button('Cancel'), error: dialog.getByRole('alert') }
  }
  const THERE = 'vm-42e0 is still there from last time, so the shell opens in it.', FRESH = 'A fresh reet microVM'
  /** A shell that did not start, for want of its folder. */
  const shellOf = ({ title = 'Terminal · site', launch, names = ['machine', 'code', 'shell'], ...over }) => one('shell', { title, tool: '', structured: false, state: 'failed', code: 'folder_unavailable', sentence: "That folder isn't available on that machine.",
    steps: stepsAt('shell', { state: 'failed', names }), ...over, launch: { ...startView().launch, title, tool: '', structured: false, prompt: '', model: '', effort: '', ...launch } })
  const inMachine = { where: 'machine', from: undefined, repo: undefined }, asked = { requestId: hex, title: 'Terminal · site', cols: 100, rows: 30 }
  const left = { vm, projectId: 'p-vm', repo: 'acme/shop', askedDir: site.dir, launch: { projectId: 'p1' } }
  const setUp = async (start, { on = world(), serves, ...over } = {}) => {
    const { it, options } = on, opened = await open({ width: 1440, ...options, serves: { ...options.serves, ...serves }, ...over }, 'shell', [start]), form = terminalOn(opened.page)
    return { ...opened, it, form, again: async () => { await change(opened.page); await expect(form.dialog).toBeVisible(); await expect(opened.page.getByRole('region', { name: 'Start an agent', exact: true })).toHaveCount(0) } }
  }

  // Its folder is not on the machine. Closed, the form leaves the start as it was, with the keyboard on the button that opened it.
  // Sent, it is a start of its own, whose page takes the place of the old one's; that one goes.
  {
    const { context, page, card, form, again, seen, errors } = await setUp(shellOf({ ...inMachine, title: 'Release notes', launch: { dir: '/home/dev/scratch' } }))
    const was = await buttons(card)
    for (const leave of [() => form.cancel.click(), () => page.keyboard.press('Escape')]) {
      await again()
      await expect(form.machine).toHaveValue('a1')
      await expect(form.folder).toHaveValue('/home/dev/scratch')
      await expect(form.name).toHaveValue('Release notes')
      await form.name.fill('Something else')
      await form.machine.selectOption('a2')
      await expect(form.folder).toHaveValue('')
      await expect(form.name).toHaveValue('Something else') // it is the person's, whichever machine that is on
      await leave()
      await expect(form.dialog).toHaveCount(0)
      await expect(button(card, 'Change the setup')).toBeFocused()
      expect(await buttons(card)).toEqual(was)
    }
    expect([seen.posts, seen.dismissed, page.url()]).toEqual([[], [], address('shell')])
    await again()
    await form.folder.fill('/home/dev/notes')
    await form.start.click()
    await expect.poll(() => seen.posts.length).toBe(1)
    await onPageOf(page, form, seen.posts[0].requestId)
    expect(seen.posts).toEqual([{ ...asked, title: 'Release notes', agentId: 'a1', where: 'machine', dir: '/home/dev/notes' }])
    expect(seen.posts[0].requestId).not.toBe(idOf('shell'))
    expect(seen.dismissed).toEqual([idOf('shell')])
    expect(errors).toEqual([])
    await context.close()
  }

  // Its microVM was made, with a project's code or with none: the shell opens in that one. The machine itself may be full by then, for
  // a microVM has shells of its own. The answer is lost, and the press after it asks about the very same start.
  const full = Array.from({ length: 24 }, (_, n) => working(`s-full-${n}`, `Shell ${n}`, { tool: '', structured: false, projectId: null }))
  for (const [kind, start, name] of [['a project', shellOf(left), 'Terminal · site'], ['no code', shellOf({ ...left, title: 'Terminal', repo: undefined, from: undefined, askedDir: undefined, launch: {}, names: ['machine', 'shell'] }), 'Terminal']]) {
    const { context, page, form, again, seen, lose, errors } = await setUp(start, { serves: { sessions: full } })
    await again()
    await expect(form.runs, kind).toContainText(THERE)
    await expect(form.runs).not.toContainText(FRESH)
    await expect(form.radio('In a reet microVM')).toBeChecked()
    await expect(form.machine).toHaveValue('a1')
    await expect(form.folder).toHaveValue(kind === 'a project' ? site.dir : '')
    // Nobody typed that name: it is the one that the form gives by itself.
    await expect(form.name).toHaveValue('')
    await expect(form.name).toHaveAttribute('placeholder', name)
    await expect(form.dialog).toContainText('0 / 24 active in vm-42e0 · 24 / 64 across your account')
    lose('post')
    await form.start.click()
    await expect(form.error).toHaveText(/^We didn't hear back, so the terminal may have started\./)
    await expect(form.runs).toContainText(THERE)
    expect(seen.dismissed).toEqual([])
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts[0], kind).toEqual({ ...asked, title: name, agentId: 'v1', where: 'machine', projectId: 'p-vm', dir: '/home/ubuntu/reet/repos/acme/site' })
    expect(seen.posts).toEqual([seen.posts[0], seen.posts[0]])
    await onPageOf(page, form, seen.posts[0].requestId)
    expect(seen.dismissed).toEqual([idOf('shell')])
    expect(errors).toEqual([])
    await context.close()
  }

  // Another source, another place or another folder is another start, which makes a microVM of its own, and counts on its machine.
  {
    const { it, context, page, form, again, seen, errors } = await setUp(shellOf(left), { serves: { sessions: full.slice(1) } })
    it.projects[1].remote = 'acme/docs'
    await again()
    await expect(form.runs).toContainText(THERE)
    for (const [there, back] of [['On the machine', 'In a reet microVM'], ['Copy my folder', 'Latest from GitHub']]) {
      await form.radio(there).check()
      await expect(form.dialog).not.toContainText(THERE)
      await form.radio(back).check()
      await expect(form.runs).toContainText(THERE)
    }
    await form.folder.fill('/home/dev/docs')
    await expect(form.radio('Latest from GitHub')).toBeChecked()
    await expect(form.runs).toContainText(FRESH)
    await form.folder.fill(site.dir)
    await expect(form.runs).toContainText(THERE)
    await form.radio('Copy my folder').check()
    await expect(form.runs).toContainText(FRESH)
    await expect(form.dialog).toContainText('23 / 24 active on this machine')
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts).toEqual([{ ...asked, agentId: 'a1', where: 'vm', projectId: 'p1', from: 'folder' }])
    expect(seen.dismissed).toEqual([idOf('shell')])
    expect(errors).toEqual([])
    await context.close()
  }

  // That microVM has gone, which its project not being listed says before the form opens, and otherwise the server: the form says that
  // the next press makes another, for as long as it is for what that one was made for. The old start stays when it cannot be let go of.
  for (const found of ['post', 'open']) {
    const { it, context, page, form, again, seen, errors } = await setUp(shellOf(left))
    if (found === 'open') it.projects.pop()
    await again()
    if (found === 'post') {
      await expect(form.runs).toContainText(THERE)
      it.vms[0].gone = true
      await form.start.click()
      await expect(form.error).toHaveText('vm-42e0.studio was destroyed, so nothing can start on it. What its sessions said is still here to read.')
      await expect(form.start).toBeFocused()
    }
    await expect(form.runs, found).toContainText(UNFIT)
    await expect(form.runs).not.toContainText(THERE)
    await form.radio('Copy my folder').check()
    await expect(form.runs).toContainText(FRESH)
    await form.radio('Latest from GitHub').check()
    await expect(form.runs).toContainText(UNFIT)
    expect(seen.dismissed).toEqual([])
    await page.route(/\/dismiss$/, route => route.abort(), { times: 1 })
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    const fresh = seen.posts.at(-1)
    expect(seen.posts.map(post => post.agentId), found).toEqual(found === 'post' ? ['v1', 'a1'] : ['a1'])
    expect(fresh).toEqual({ ...asked, agentId: 'a1', where: 'vm', projectId: 'p1', from: 'github' })
    expect(fresh.requestId).not.toBe(seen.posts[0] === fresh ? idOf('shell') : seen.posts[0].requestId)
    await onPageOf(page, form, fresh.requestId)
    expect(seen.dismissed).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  // Its project was edited since, before the form opened or while it is open: the form is on the machine and the folder that it has now,
  // and where the shell runs and what its code is stay as they were for the start, or as they were chosen by hand.
  // One that is gone has no code to bring, so what was for a microVM stays for one, also for that from before, and what was for its
  // folder on the machine still is.
  const own = shellOf({ ...inMachine, projectId: 'p1', launch: { projectId: 'p1', dir: site.dir } }), onAttic = { host: 'a2', machine: 'attic', dir: '/srv/site' }
  for (const [now, start, filled, post, choose] of [
    [onAttic, shellOf({ ...left, vm: undefined, projectId: undefined }), ['a2', '/srv/site'], { agentId: 'a2', where: 'vm', projectId: 'p1', from: 'github' }],
    [onAttic, own, ['a2', '/srv/site'], { agentId: 'a2', where: 'machine', projectId: 'p1', dir: '/srv/site' }],
    [onAttic, shellOf({ ...left, vm: undefined, projectId: undefined, from: 'folder', repo: undefined }), ['a2', '/srv/site'], { agentId: 'a2', where: 'vm', projectId: 'p1', from: 'folder' }],
    [onAttic, shellOf(left), ['a2', '/srv/site'], { agentId: 'a2', where: 'machine', projectId: 'p1', dir: '/srv/site' }, form => form.radio('On the machine').check()],
    [{ dir: '/srv/site' }, shellOf(left), ['a1', '/srv/site'], { agentId: 'a1', where: 'vm', projectId: 'p1', from: 'github' }], // not beside the code of the other folder
    [{ dir: '/srv/site' }, own, ['a1', '/srv/site'], { agentId: 'a1', where: 'machine', projectId: 'p1', dir: '/srv/site' }],
    [undefined, shellOf({ ...left, vm: undefined, projectId: undefined }), ['a1', ''], { agentId: 'a1', where: 'vm', empty: true, title: 'Terminal' }],
    [undefined, shellOf(left), ['a1', ''], { agentId: 'v1', where: 'machine', projectId: 'p-vm', dir: '/home/ubuntu/reet/repos/acme/site', title: 'Terminal' }],
    [undefined, own, ['a1', site.dir], { agentId: 'a1', where: 'machine', dir: site.dir }],
  ]) for (const open of now ? [false, true] : [false]) {
    const { it, context, page, form, again, seen, errors } = await setUp(start), what = JSON.stringify([now, start.where, start.from, open, !!choose])
    if (open) { await again(); await choose?.(form) }
    it.projects = now ? it.projects.with(0, { ...it.projects[0], ...now }) : it.projects.slice(1)
    if (open) await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    else { await again(); await choose?.(form) }
    await expect(form.machine, what).toHaveValue(filled[0])
    await expect(form.folder, what).toHaveValue(filled[1])
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts, what).toEqual([{ ...asked, ...post }])
    expect(errors).toEqual([])
    await context.close()
  }

  // The machine is reconnecting as the form opens, and says nothing of microVMs for a moment, or is not in the list yet: that is no
  // change of the person's.
  for (const listed of [true, false]) {
    const on = world(), [studio] = on.it.machines, { capabilities } = studio
    Object.assign(studio, { ready: false, capabilities: undefined })
    if (!listed) on.it.machines.shift()
    const { context, page, form, again, seen, errors } = await setUp(shellOf({ ...left, from: 'folder', repo: undefined }), { on })
    await again()
    await expect(form.start).toBeDisabled()
    await expect(form.runs).toHaveCount(0)
    Object.assign(studio, { ready: true, capabilities })
    if (!listed) on.it.machines.unshift(studio)
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await expect(form.runs, `listed: ${listed}`).toContainText(THERE)
    await expect(form.machine).toHaveValue('a1')
    await expect(form.radio('Copy my folder')).toBeChecked()
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts.map(({ agentId, projectId }) => [agentId, projectId])).toEqual([['v1', 'p-vm']])
    expect(errors).toEqual([])
    await context.close()
  }

  // The machine offers no microVM just then, whether the start left one or not. What would open on the machine itself instead is said
  // first, and posted by the next press. When microVMs are offered again before that, the press is for one, and it is said anew after
  // that. Whoever chose On the machine, or another machine or folder, is not asked.
  const checking = ['It is still checking whether it can run VMs.'], ITSELF = 'The shell now opens on studio itself: press New terminal again if that is right.', onIt = { agentId: 'a1', where: 'machine', projectId: 'p1', dir: site.dir }
  for (const [kind, start, meant] of [['one was left', shellOf(left), { agentId: 'v1', where: 'machine', projectId: 'p-vm', dir: '/home/ubuntu/reet/repos/acme/site' }], ['none was', shellOf({ ...left, vm: undefined, projectId: undefined }), { agentId: 'a1', where: 'vm', projectId: 'p1', from: 'github' }]]) for (const then of ['pressed', 'offered', 'chosen']) {
    const what = `${kind}, ${then}`, { it, context, page, form, again, seen, errors } = await setUp(start), { vmHost } = it.machines[0].capabilities
    const offers = async on => {
      if (on) delete vmHost.missing; else vmHost.missing = checking
      await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
      await expect(form.runs, what).toHaveCount(on ? 1 : 0)
    }
    await again()
    if (then === 'chosen') await form.radio('On the machine').check()
    await offers(false)
    await expect(form.dialog).toContainText('studio cannot run reet microVMs yet. It is still checking whether it can run VMs.')
    if (then !== 'chosen') {
      await form.start.click()
      await expect(form.error, what).toHaveText(ITSELF)
      await expect(form.start).toBeFocused()
      expect([seen.posts, seen.dismissed]).toEqual([[], []])
    }
    if (then === 'offered') {
      await offers(true)
      await expect(form.error).toHaveCount(0)
      await offers(false)
      await expect(form.error).toHaveCount(0)
      await form.start.click()
      await expect(form.error).toHaveText(ITSELF)
      await offers(true)
      expect(seen.posts).toEqual([])
    }
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts, what).toEqual([{ ...asked, ...(then === 'offered' ? meant : onIt) }])
    expect(seen.dismissed).toEqual([idOf('shell')])
    expect(errors).toEqual([])
    await context.close()
  }

  // Its project moves to a machine that offers none while the form is open, which nobody chose either.
  {
    const { it, context, page, form, again, seen, errors } = await setUp(shellOf(left))
    it.machines[1].capabilities.vmHost.missing = checking
    await again()
    it.projects = it.projects.with(0, { ...it.projects[0], host: 'a2', machine: 'attic' })
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await expect(form.machine).toHaveValue('a2')
    await form.start.click()
    await expect(form.error).toHaveText('The shell now opens on attic itself: press New terminal again if that is right.')
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts).toEqual([{ ...asked, ...onIt, agentId: 'a2' }])
    expect(errors).toEqual([])
    await context.close()
  }

  for (const [start, choose, post] of [[shellOf(left), form => form.folder.fill('/srv/other'), { agentId: 'a1', where: 'machine', dir: '/srv/other', title: 'Terminal · other' }], [shellOf({ ...left, title: 'Terminal', askedDir: undefined, launch: {} }), form => form.machine.selectOption('a2'), { agentId: 'a2', where: 'machine', title: 'Terminal' }]]) {
    const { it, context, form, again, seen, errors } = await setUp(start)
    it.machines[0].capabilities.vmHost.missing = checking
    await again()
    await choose(form)
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts).toEqual([{ ...asked, ...post }])
    expect(errors).toEqual([])
    await context.close()
  }

  // reet restarted under the page: the form is filled in from what the page last read. What it starts is on the microVM itself, which
  // is where that is set up again.
  {
    const { context, page, form, again, step, drop, seen, errors } = await setUp(shellOf({ ...left, title: 'Release notes', state: 'starting', code: undefined, sentence: undefined, steps: stepsAt('shell', { names: ['machine', 'code', 'shell'] }) }), { width: 390 })
    drop('shell')
    await expect(page.locator('.start-stage')).toContainText('reet restarted while this was starting.')
    await again()
    await form.cancel.click()
    await expect(page.locator('.start-stage .gone').getByRole('button', { name: 'Change the setup', exact: true })).toBeFocused()
    await again()
    await expect(form.name).toHaveValue('Release notes')
    await expect(form.folder).toHaveValue(site.dir)
    await expect(form.runs).toContainText(THERE)
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    const inIt = { ...asked, title: 'Release notes', agentId: 'v1', where: 'machine', projectId: 'p-vm', dir: '/home/ubuntu/reet/repos/acme/site' }
    expect(seen.posts).toEqual([inIt])
    step(seen.posts[0].requestId, { state: 'failed', code: 'session_limit', sentence: 'That machine is at its limit.', steps: stepsAt('shell', { state: 'failed', names: ['machine', 'code', 'shell'] }) })
    await again()
    await expect(form.machine).toHaveValue('v1')
    await expect(form.start).toBeEnabled()
    await expect(form.dialog).not.toContainText('cannot run a reet microVM') // it is one, so there is nothing to choose
    await form.start.click()
    await expect(form.dialog).toHaveCount(0)
    expect(seen.posts).toEqual([inIt, inIt])
    expect(new Set(seen.posts.map(post => post.requestId)).size).toBe(2)
    expect(errors).toEqual([])
    await context.close()
  }

  // serveStarts answers as internal/api does where a suite could easily be told otherwise.
  {
    const session = its(), { context, page, step, queue } = await open({ width: 1440, session }, 'code')
    const ask = (path, body) => page.evaluate(async ([path, body]) => {
      const answer = await fetch(`/api/v2/terminal/starts${path}`, body && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
      return { status: answer.status, start: await answer.json() }
    }, [path, body])
    const drawn = start => start.steps.map(({ name, state }) => `${name} ${state}`)
    const again = { requestId: idOf('again') }
    expect((await ask(`/${idOf('failed')}/retry`, again)).status).toBe(202)
    expect((await ask(`/${idOf('failed')}/retry`, again)).status).toBe(200)
    // The create that was sent goes again, so nothing comes before the agent and it is too late to stop.
    const { start: sent } = await ask(`/${idOf('uncertain')}/retry`, { requestId: idOf('sent again') })
    expect([drawn(sent), sent.canStop, sent.session?.id]).toEqual([['machine done', 'code done', 'skills done', 'agent running'], false, 's1'])
    step('again', { state: 'failed', where: 'machine', from: undefined, uncertain: true, session: states.uncertain.session, steps: stepsAt('agent', { state: 'failed', names: ['machine', 'code', 'agent'] }) })
    const { start: there } = await ask(`/${idOf('again')}/retry`, { requestId: idOf('sent there') })
    expect([drawn(there), there.canStop]).toEqual([['machine done', 'code done', 'agent running'], false])
    step('yolo', { launch: { ...startView().launch, yolo: true } })
    await ask(`/${idOf('yolo')}/answer`, { pause: 'yolo' })
    expect((await ask(`/${idOf('yolo')}`)).start.launch.yolo).toBe(false)
    const posted = async over => { const { start } = await ask('', { requestId: idOf(`${over.tool} ${over.where}`), agentId: 'a2', title: '', ...over }); return [start.machine, drawn(start)] }
    const a2 = { agentId: 'a2', host: 'attic' }
    expect(await posted({ tool: 'claude', where: 'vm', from: 'github', repo: 'acme/site' })).toEqual([a2, ['machine running', 'code waiting', 'skills waiting', 'agent waiting']])
    expect(await posted({ tool: '', where: 'vm', from: 'github', repo: 'acme/site' })).toEqual([a2, ['machine running', 'code waiting', 'shell waiting']])
    expect(await posted({ tool: 'claude', where: 'machine', dir: '~/site' })).toEqual([a2, ['machine done', 'code running', 'agent waiting']])
    expect(await posted({ tool: '', where: 'machine' })).toEqual([a2, ['machine done', 'shell running']])
    // A post that the server refuses holds nothing.
    expect((await ask('', { requestId: idOf('refused'), agentId: 'a2', title: '', tool: 'codex', where: 'machine' })).start.code).toBe('tool_not_installed')
    expect((await ask(`/${idOf('refused')}`)).status).toBe(404)
    const stages = async name => (await ask(`/${idOf(name)}`)).start.steps.map(step => step.stage)
    expect(await stages('skills')).toEqual([undefined, undefined, 'skills', undefined])
    expect(await stages('trust')).toEqual([undefined, undefined, undefined, undefined]) // a chat's machine names none
    expect(await stages('termfail')).toEqual([undefined, 'clone', undefined, undefined])
    // Messages: ten in all, each once, none that is empty or too long, none for a terminal, and none once it has ended.
    const say = async (name, id, text = 'Hello') => { const { status, start } = await ask(`/${idOf(name)}/messages`, { id, text }); return [status, start.code] }
    const m = n => `message-${String(n).padStart(12, '0')}`
    expect([await say('code', 'short'), await say('code', m(0), ' '), await say('code', m(0), 'é'.repeat(4001))]).toEqual([[400, undefined], [400, undefined], [400, undefined]])
    for (let n = 1; n <= 10; n++) expect(await say('code', m(n))).toEqual([200, undefined])
    expect([await say('code', m(11)), await say('code', m(10)), await say('terminal', m(1)), await say('failed gone', m(1))]).toEqual([[409, 'messages_full'], [200, undefined], [409, 'chat_only'], [404, 'start_not_held']])
    step('code', begun())
    expect([await say('code', m(1)), await say('code', m(11))]).toEqual([[200, undefined], [409, 'start_ended']])
    // The chat's queue has them now: each id once, ten that wait, none that is empty or too long, and none where nothing runs.
    const queued = (id, text = 'Hello') => page.evaluate(async body => {
      const answer = await fetch('/api/v2/terminal/sessions/s1/chat/queue', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
      return [answer.status, (await answer.json()).error]
    }, { id, text })
    const invalid = [400, 'invalid terminal request']
    expect([await queued('short'), await queued(m(12), ' '), await queued(m(12), 'é'.repeat(4001))]).toEqual([invalid, invalid, invalid])
    expect([await queued(m(1)), await queued(m(12))]).toEqual([[200, undefined], [409, 'the queue is full; send or remove a message first']])
    queue.items[0].state = 'sent'
    expect([await queued(m(12)), queue.items.length]).toEqual([[200, undefined], 11])
    session.state = 'ended'
    expect(await queued(m(1))).toEqual([409, 'that reet session is not running'])
    await context.close()
  }
  console.log('Start page passed: every state at 390 and 1440 px, light and dark, both frames; clocks, steps, screen reader, motion, touch, focus, the buttons and lost reads; its session\'s page, its row, trying again and what reet has let go of; what is written to it, and the page becoming its session\'s; the steps over a shell, folded, opened, put away and there again at once; changing its setup and starting it again.')
} finally { await browser.close() }

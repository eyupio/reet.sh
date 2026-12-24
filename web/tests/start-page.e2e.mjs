// A start's page, /sessions?view=terminal&agent=…&start=…: its steps as a card and in a terminal's frame, in every state,
// at phone and desktop widths, light and dark; what its buttons send; that nothing on it moves but its clocks and its bar.
// REET_E2E_SHOTS names a directory for a picture of each state.
import { chromium, expect } from '@playwright/test'
import { openWorkspace, terminalMachine, active } from './helpers/workspace.mjs'
import { serveStarts, startView, stepsAt } from './helpers/starts.mjs'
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
  ready: { state: 'started', vm, steps: stepsAt('agent', { state: 'done' }), session: { id: 's1', agentId: 'v1', title: 'Fix the flaky importer test' } },
  trust: { state: 'failed', vm, steps: stepsAt('agent', { state: 'failed' }), code: 'acp_trust_required', sentence: 'This folder has OpenCode plugins. Start only in a folder you trust.', detail: '.opencode/plugins/a-plugin-with-a-long-name/and-a-long-path-below-it/index.js' },
  remade: { vmRemade: true, steps: stepsAt('machine') },
  long: { ...long, state: 'failed', steps: stepsAt('skills', { state: 'failed' }), sentence: `The microVM ${long.vm.host} went away before your skills were there.` },
  longcode: { ...long, vm: undefined },
  agent: { by: 'mcp', vm, steps: stepsAt('agent'), canStop: false },
  shell: { tool: '', structured: false, launch: { ...startView().launch, tool: '', prompt: '' }, steps: stepsAt('code', { names: ['machine', 'code', 'shell'] }) },
  terminal: { structured: false },
  termfail: { structured: false, state: 'failed', steps: stepsAt('code', { state: 'failed' }), code: 'invalid_repo', sentence: refused, canCopy: true },
  termlong: { ...long, vm: undefined, structured: false },
}
const idOf = name => Buffer.from(name.padEnd(16, '.')).toString('hex')
const starts = () => Object.entries(states).map(([name, over]) => startView({ requestId: idOf(name), ...over }))
const machine = terminalMachine('a1', 'studio', true)
const routes = { '/api/v2/terminal/machines': { machines: [machine] }, '/api/v2/terminal/status': active, '/api/v2/projects': { projects: [] }, '/api/v2/yolo': { allowed: false } }
const address = name => `${base}/sessions?view=terminal&agent=a1&start=${idOf(name)}`

async function open(options, name, held = starts()) {
  const { before, ...rest } = options
  const opened = await openWorkspace(browser, { height: 900, routes, ...rest })
  const server = await serveStarts(opened.page, { starts: held })
  await before?.(opened.page)
  await opened.page.goto(address(name))
  const card = opened.page.locator('.start-steps')
  await expect(card).toBeVisible()
  return { ...opened, ...server, card, step: (at, change) => server.step(idOf(at), change) }
}
const rows = card => card.locator('ol > li')
const button = (card, name) => card.getByRole('button', { name, exact: true })
/** The buttons of the card, in order. */
const buttons = card => card.getByRole('button').allTextContents()
/** Where everything on the card is, to see that nothing moved. */
const places = card => card.evaluate(node => [node, ...node.querySelectorAll('h2, li, .mark, .text, .foot, button')].map(item => { const { x, y, width, height } = item.getBoundingClientRect(); return [item.className || item.tagName, x, y, width, height].join(' ') }))
const tops = card => rows(card).evaluateAll(items => items.map(item => Math.round(item.getBoundingClientRect().top * 10) / 10))

/** What holds in every state: nothing runs out of the card or the page, and no text is smaller than the page's least. */
async function fits(page, card, what) {
  const out = await page.evaluate(() => {
    const card = document.querySelector('.start-steps'), edge = card.getBoundingClientRect(), wide = innerWidth, bad = []
    if (document.documentElement.scrollWidth > wide) bad.push(`the page is ${document.documentElement.scrollWidth} wide`)
    if (edge.left < 0 || edge.right > wide) bad.push(`the card is at ${edge.left} to ${edge.right}`)
    for (const item of card.querySelectorAll('*')) {
      if (item.closest('.bar, .vh')) continue
      const box = item.getBoundingClientRect(), range = document.createRange()
      range.selectNodeContents(item)
      const right = Math.max(box.right, range.getBoundingClientRect().right)
      if (box.width && (right > edge.right + 0.5 || box.left < edge.left - 0.5)) bad.push(`${item.tagName}.${item.className} reaches ${right} of ${edge.right}`)
      if (item.textContent.trim() && box.width && parseFloat(getComputedStyle(item).fontSize) < 14 && !item.closest('code')) bad.push(`${item.className} is ${getComputedStyle(item).fontSize}`)
    }
    return bad
  })
  expect(out, what).toEqual([])
}

try {
  for (const [width, theme] of [[390, 'light'], [390, 'dark'], [1440, 'light'], [1440, 'dark']]) {
    const phone = width === 390
    const { context, page, state, errors, card } = await open({ width, theme, touch: phone }, 'code')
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

    await see('failed')
    await heading('OpenCode did not start', 'Nothing was sent to it')
    await at(1, '!', refused, '27 s')
    await at(2, '3', 'Fetch your skills')
    await expect(card.getByText(refused)).toHaveCount(2) // on the card, and once for a screen reader
    expect(await buttons(card)).toEqual(['Try again', 'Copy my folder instead', 'Change the setup', 'Dismiss'])
    await expect(button(card, 'Try again')).toHaveClass(/primary/)
    await expect(card.getByRole('group', { name: refused })).toBeVisible()
    await expect(card.locator('.foot')).toHaveText('Your prompt and choices are kept for 24 hours.')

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
    await expect(card.locator('.foot')).toHaveText('Your prompt and choices are kept for 24 hours. vm-42e0 is kept too.')

    await see('stopped')
    await heading('Stopped before OpenCode started', '52 s')
    await expect(card.locator('.foot')).toContainText('vm-42e0 is still on studio: destroy it on Machines.')
    expect(await buttons(card)).toEqual(['Change the setup', 'Dismiss'])

    await see('ready')
    await heading('Ready in 1 min 1 s. microVM, code, skills and OpenCode.')
    await at(3, '✓', 'OpenCode is running', '9 s')
    expect(await buttons(card)).toEqual([])
    await expect(card.locator('.bar')).toHaveCount(0)

    await see('trust')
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

    expect(errors).toEqual([])
    expect(state.unexpected).toEqual([])
    await context.close()
  }

  // Nothing moves when a clock ticks, nor when a step ends: the rows stay where they were, and the time is the server's.
  for (const width of [390, 1440]) for (const structured of [true, false]) {
    const { context, card, step } = await open({ width, touch: width === 390 }, 'code', [startView({ requestId: idOf('code'), structured, createdAt: Date.now() - 48000 })])
    const time = rows(card).nth(1).locator('.time'), before = await places(card), was = await time.textContent()
    await expect(time).not.toHaveText(was)
    const next = await time.textContent()
    await expect(time).not.toHaveText(next)
    expect(await places(card), `${width}: a tick`).toEqual(before)
    const top = await tops(card)
    const began = Date.now() - 48000
    for (const at of ['machine', 'code', 'skills', 'agent']) {
      step('code', { steps: stepsAt(at, { began }), canStop: at !== 'agent' })
      await expect(rows(card).nth(['machine', 'code', 'skills', 'agent'].indexOf(at))).toHaveAttribute('aria-current', 'step')
      expect(await tops(card), `${width}: the rows at ${at}`).toEqual(top)
    }
    await expect(button(card, 'Stop')).toHaveCount(0)
    await context.close()
  }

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
    step('code', { state: 'failed', canStop: false, canRetry: true, endedAt: Date.now(), sentence: refused, steps: stepsAt('code', { state: 'failed' }) })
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

    // A stop that is refused says why, and can be pressed again.
    const late = 'The session is already starting, so it is too late to stop it here. End it once it is open.'
    await page.goto(address('code'))
    await page.route(/\/stop$/, route => route.fulfill({ status: 409, json: { error: late, code: 'start_too_late', message: late } }), { times: 1 })
    await button(card, 'Stop').click()
    await expect(page.getByRole('alert')).toContainText(late)
    await expect(button(card, 'Stop')).toBeEnabled()

    await button(card, 'Stop').press('Enter')
    await expect(page.getByRole('alert')).toHaveCount(0)
    await expect(heading).toHaveText('Stopping…')
    await expect(heading).toBeFocused()
    expect(await buttons(card)).toEqual([])
    expect(seen.stops).toEqual([idOf('code')])
    step('code', { state: 'stopped', endedAt: Date.now(), steps: stepsAt('code', { state: 'stopped' }) })
    await expect(heading).toHaveText('Stopped before OpenCode started')

    // Answered in another tab first: the page shows what became of it, and no error.
    await page.goto(address('yolo'))
    await expect(button(card, 'Start, asking me first')).toBeVisible()
    step('yolo', { state: 'starting', pause: undefined, steps: stepsAt('agent'), canStop: false })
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

  // reet cannot be reached: the card says so where it said that the page can be left, and nothing moves.
  {
    const { context, page, card } = await open({ width: 1440 }, 'code', [startView({ requestId: idOf('code') })])
    const before = await places(card)
    await page.route(/\/api\/v2\/terminal\/starts\//, route => route.abort())
    await expect(card.locator('.foot')).toContainText('reet cannot be reached. Trying again…')
    expect(await places(card)).toEqual(before)
    await context.close()
  }
  console.log('Start page passed: every state at 390 and 1440 px, light and dark, both frames; clocks, steps, screen reader, motion, touch and the buttons.')
} finally { await browser.close() }

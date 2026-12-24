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
const routes = { '/api/v2/terminal/machines': { machines: [machine] }, '/api/v2/terminal/status': active, '/api/v2/projects': { projects: [] }, '/api/v2/yolo': { allowed: false } }
const address = name => `${base}/sessions?view=terminal&agent=a1&start=${idOf(name)}`

async function open(options, name, held = starts()) {
  const { before, ...rest } = options
  const opened = await openWorkspace(browser, { height: 900, routes, ...rest })
  const server = await serveStarts(opened.page, { starts: held, machines: [machine, terminalMachine('a2', 'attic', true)] })
  await before?.(opened.page)
  await opened.page.goto(address(name))
  const card = opened.page.locator('.start-steps')
  await expect(card).toBeVisible()
  await opened.page.evaluate(() => document.fonts.ready) // the fallback font's letters are a hair wider
  return { ...opened, ...server, card, step: (at, change) => server.step(idOf(at), change) }
}
const rows = card => card.locator('ol > li')
const button = (card, name) => card.getByRole('button', { name, exact: true })
/** The buttons of the card, in order. */
const buttons = card => card.getByRole('button').allTextContents()
/** Has something happen to a start just before the page's next request to `path` is answered, as from another tab. */
const meanwhile = (page, path, happens) => page.route(path, route => { happens(); return route.fallback() }, { times: 1 })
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
    for (const [fails, words] of [[cut, 'reet cannot be reached. Trying again…'], [down, 'reet cannot be reached. Trying again…'], [refuse, 'Something changed. Check again.']]) {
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

  // serveStarts answers as internal/api does where a suite could easily be told otherwise.
  {
    const { context, page, step } = await open({ width: 1440 }, 'code')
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
    const posted = async over => { const { start } = await ask('', { requestId: idOf(`post ${over.tool}${over.where}`), agentId: 'a2', title: '', ...over }); return [start.machine, drawn(start)] }
    const a2 = { agentId: 'a2', host: 'attic' }
    expect(await posted({ tool: 'claude', where: 'vm', from: 'github', repo: 'acme/site' })).toEqual([a2, ['machine running', 'code waiting', 'skills waiting', 'agent waiting']])
    expect(await posted({ tool: '', where: 'vm', from: 'github', repo: 'acme/site' })).toEqual([a2, ['machine running', 'code waiting', 'shell waiting']])
    expect(await posted({ tool: 'claude', where: 'machine', dir: '~/site' })).toEqual([a2, ['machine done', 'code running', 'agent waiting']])
    expect(await posted({ tool: '', where: 'machine' })).toEqual([a2, ['machine done', 'shell running']])
    const stages = async name => (await ask(`/${idOf(name)}`)).start.steps.map(step => step.stage)
    expect(await stages('skills')).toEqual([undefined, undefined, 'skills', undefined])
    expect(await stages('trust')).toEqual([undefined, undefined, undefined, undefined]) // a chat's machine names none
    expect(await stages('termfail')).toEqual([undefined, 'clone', undefined, undefined])
    await context.close()
  }
  console.log('Start page passed: every state at 390 and 1440 px, light and dark, both frames; clocks, steps, screen reader, motion, touch, focus, the buttons and lost reads.')
} finally { await browser.close() }

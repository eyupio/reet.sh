// A start's page, /sessions?view=terminal&agent=…&start=…: its steps as a card and in a terminal's frame, in every state,
// at phone and desktop widths, light and dark; what its buttons send; that nothing on it moves but its clocks and its bar;
// the session's page around them, the row in the sidebar, and what is said once reet has let go of a start. The other suites of
// this page are named in helpers/startPage.mjs.
// REET_E2E_SHOTS names a directory for a picture of each state.
import { expect } from '@playwright/test'
import { openWorkspace } from './helpers/workspace.mjs'
import { serveStarts, startView, stepsAt } from './helpers/starts.mjs'
import {
  base, browser, shots, vm, refused, long, states, idOf, machine, routes, address, there, theirs, begun, open, one,
  TITLE, NOT_HELD, site, working, its, talk, boxOf, sessions, picture, tall, rowOf, pill, groupsOf, factsOf, token,
  rows, button, buttons, watched, meanwhile, places, tops, fits,
} from './helpers/startPage.mjs'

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
    await heading('reet does not know whether OpenCode started', '1 min 1 s')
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

  // One whose machine did not answer in time may have begun its session, which is under Sessions.
  {
    const { context, page, card } = await open({ width: 1440, sessions }, 'uncertain')
    await expect(pill(page)).toHaveText('May have started')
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
    await expect(pill(page)).toHaveText('May have started')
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
    await expect(pill(page)).toHaveText('May have started')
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
  console.log('Start page passed: every state at 390 and 1440 px, light and dark, both frames; clocks, steps, screen reader, motion, touch, focus, the buttons and lost reads; its session\'s page, its row, trying again and what reet has let go of.')
} finally { await browser.close() }

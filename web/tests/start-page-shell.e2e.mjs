// The page of a terminal's start, which keeps the steps over its shell until they are put away.
// REET_E2E_SHOTS names a directory for a picture of each state.
import { expect } from '@playwright/test'
import { openWorkspace } from './helpers/workspace.mjs'
import { serveStarts, stepsAt } from './helpers/starts.mjs'
import {
  base, browser, vm, states, idOf, machine, address, there, theirs, theirAddress, begun, open, one, TITLE, site,
  working, its, streamed, talk, boxOf, queuedOf, lineOf, shelled, ran, itsShell, plain, opens, terminal, large, taken,
  openShell, inShell, rowsSeen, shaded, readable, sessions, picture, rowOf, rows, button, buttons, fits,
} from './helpers/startPage.mjs'

try {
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

  console.log('Start page, shell passed: the steps over a shell, folded, opened, put away and there again at once.')
} finally { await browser.close() }

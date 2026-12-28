// What a person writes on a start's page while the start runs, and the page becoming its session's: nothing moves, and nothing
// that was written is lost.
// REET_E2E_SHOTS names a directory for a picture of each state.
import { expect } from '@playwright/test'
import { startView, stepsAt } from './helpers/starts.mjs'
import {
  base, browser, vm, states, idOf, address, there, theirs, theirAddress, begun, open, one, its, streamed, says,
  chatOf, talk, drafted, keptOf, under, boxOf, queuedOf, lineOf, recorded, travelled, taken, sessions, picture, rowOf,
  pill, button, meanwhile, fits,
} from './helpers/startPage.mjs'

try {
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

  console.log('Start page, chat passed: what is written to a start, and the page becoming its session\'s.')
} finally { await browser.close() }

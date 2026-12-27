// Change the setup on a start's page: the form that it opens, and the start that takes the place of the old one with all that
// it held.
// REET_E2E_SHOTS names a directory for a picture of each state.
import { expect } from '@playwright/test'
import { terminalMachine } from './helpers/workspace.mjs'
import { OTHER_CODE, startView, stepsAt } from './helpers/starts.mjs'
import {
  base, browser, vm, refused, states, idOf, address, there, begun, open, one, site, working, its, streamed, keptOf,
  boxOf, queuedOf, picture, tall, rowOf, button, buttons,
} from './helpers/startPage.mjs'

try {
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

  console.log('Start page, setup passed: changing its setup and starting it again.')
} finally { await browser.close() }

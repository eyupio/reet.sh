// Copy a setup to other machines, from the Setups page: read one machine, review what each other machine would change,
// choose and order them, confirm once (with the typed word `copy` only when a machine would let agents do more without
// asking), follow the batch, and undo a machine afterwards. The API is answered from fixtures.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace, scrollingParts, terminalMachine } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const machines = [terminalMachine('a-studio', 'Studio', true), terminalMachine('a-laptop', 'Laptop', true), terminalMachine('a-build', 'Build server', true), terminalMachine('a-desk', 'Desktop', true), terminalMachine('a-mini', 'Mac mini', true), terminalMachine('a-pi', 'Pi box', true)]
const file = (agent, kind, name, state, extra = {}) => ({ agent, kind, name, state, ...extra })
const machine = (agentId, host, state, extra = {}) => ({ agentId, host, state, widens: false, fingerprint: 'f'.repeat(64), files: [], ...extra })
const settingsMerge = file('claude', 'settings', 'settings.json', 'merge', { fields: ['permissions', 'outputStyle'], widens: ['permissions'] })
const instructionsMerge = file('claude', 'instructions', 'CLAUDE.md', 'merge', { added: ['Always run the tests before you finish.', 'Keep commits small.'], removed: ['Never run the tests.'] })
const laptop = (widens = true) => machine('a-laptop', 'Laptop', 'ready', { widens, files: [widens ? settingsMerge : file('claude', 'settings', 'settings.json', 'merge', { fields: ['outputStyle'] }), instructionsMerge] })
const build = () => machine('a-build', 'Build server', 'ready', { files: [file('claude', 'instructions', 'CLAUDE.md', 'create'), file('codex', 'settings', 'config.toml', 'unchanged'), file('opencode', 'settings', 'opencode.json', 'blocked', { reason: 'destination_symlink' }), file('pi', 'instructions', 'AGENTS.md', 'merge', { holdsCredential: true, added: ['Be brief.'] })] })
const desktop = () => machine('a-desk', 'Desktop', 'unchanged', { code: 'unchanged', reason: 'Nothing to change on that machine.', files: [file('claude', 'instructions', 'CLAUDE.md', 'unchanged')] })
const mini = () => machine('a-mini', 'Mac mini', 'excluded', { code: 'not_allowed', reason: 'Setup changes are not allowed.' })
const pi = () => machine('a-pi', 'Pi box', 'excluded', { code: 'offline', reason: "That machine isn't connected." })
const review = (over = {}) => ({
  readId: 'read-1', expiresAt: Date.now() + 15 * 60_000, source: { agentId: 'a-studio', host: 'Studio', readAt: Date.now() },
  items: [
    { agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', format: 'text', label: '/home/me/.claude/CLAUDE.md', bytes: 812 },
    { agent: 'claude', kind: 'settings', name: 'settings.json', format: 'json', label: '/home/me/.claude/settings.json', bytes: 1536 },
    { agent: 'codex', kind: 'settings', name: 'config.toml', format: 'toml', label: '/home/me/.codex/config.toml', bytes: 240 },
  ],
  machines: [laptop(), build(), desktop(), mini(), pi()], ...over,
})
const member = (position, agentId, host, state, extra = {}) => ({ position, agentId, host, fingerprint: 'f'.repeat(64), widens: false, files: [file('claude', 'instructions', 'CLAUDE.md', 'merge')], state, code: '', reason: '', journal: '', undoneAt: 0, ...extra })
const batch = (state, ...members) => ({ id: 'b1', sourceAgentId: 'a-studio', sourceHost: 'Studio', readAt: Date.now() - 60_000, state, widens: false, contentHeld: state !== 'done', createdAt: 1, updatedAt: 1, members })
const savedSetup = (id, name, extra = {}) => ({ id, name, sourceHost: 'Studio', readAt: Date.parse('2026-12-01T10:00:00Z'), items: review().items, forNewMachines: false, createdAt: 1, updatedAt: 1, ...extra })
const applied = (position, agentId, host, extra = {}) => member(position, agentId, host, 'applied', { journal: `j-${agentId}`, ...extra })

async function open(options, world) {
  const requests = { source: [], start: [], steps: [], save: [], deleted: [] }
  const fixture = await openWorkspace(browser, {
    ...options,
    terminalStatus: active,
    terminalMachines: options.terminalMachines ?? machines,
    routes: {
      '/api/v2/setup/fleet/source': request => {
        requests.source.push(request.postDataJSON())
        return world.sourceRefused ?? (world.reviewFor ? world.reviewFor(request.postDataJSON()) : world.review) ?? review()
      },
      '/api/v2/setup/fleet/batches': request => {
        if (request.method() === 'GET') return { json: { batches: world.recent ?? [] } }
        requests.start.push(request.postDataJSON())
        if (world.startRefused) return world.startRefused
        world.active = world.started
        return { status: 201, json: world.started }
      },
      '/api/v2/setup/saved': request => {
        if (request.method() === 'GET') return { json: { saved: world.saved ?? [] } }
        const body = request.postDataJSON()
        requests.save.push(body)
        if (world.saveRefused) return world.saveRefused
        const taken = (world.saved ?? []).find(item => item.name.toLowerCase() === String(body.name).toLowerCase())
        if (taken && !body.replace) return { status: 409, json: { error: `A saved setup called ${body.name} already exists. Save over it, or choose another name.`, code: 'setup_saved_exists', field: 'name' } }
        const item = savedSetup(taken?.id ?? `s${(world.saved ?? []).length + 1}`, body.name)
        world.saved = [...(world.saved ?? []).filter(other => other !== taken), item]
        return { status: 201, json: item }
      },
      '/api/v2/setup/saved/s1': request => {
        requests.deleted.push(request.method())
        world.saved = (world.saved ?? []).filter(item => item.id !== 's1')
        return { status: 204, json: null }
      },
      '/api/v2/setup/fleet/batches/active': () => ({ json: world.active ?? null }),
      '/api/v2/setup/fleet/batches/b1': () => world.poll ? world.poll() : world.active,
      '/api/v2/setup/fleet/batches/b1/abandon': () => { requests.steps.push('abandon'); world.active = world.afterAbandon; return world.afterAbandon },
      '/api/v2/setup/fleet/batches/b1/members/1/retry': () => { requests.steps.push('retry'); return world.afterRetry },
      '/api/v2/setup/fleet/batches/b1/members/1/skip': () => { requests.steps.push('skip'); world.active = world.afterSkip; return world.afterSkip },
      '/api/v2/setup/fleet/batches/b1/members/0/undo': () => { requests.steps.push('undo'); return world.undo() },
    },
  })
  return { ...fixture, ...requests, requests }
}
const openDialog = async (page, shot) => {
  await page.goto(`${base}/profiles`)
  // The header's: a page with no saved setups has the same button in the empty tab.
  const button = page.locator('header').getByRole('button', { name: 'Copy to other machines', exact: true })
  await button.waitFor()
  if (shot) await capture(page, shot)
  await button.click()
  const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
  await expect(dialog).toBeVisible()
  return dialog
}
const savedTab = page => page.getByRole('tabpanel', { name: /^Saved setups/ })
const recentTab = page => page.getByRole('tabpanel', { name: /^Recent copies/ })
// A finished copy is found again in the list of recent copies, from any browser, and opened from there.
const openRecent = async (page, host = 'Studio') => {
  await page.goto(`${base}/profiles?tab=copies`)
  const recent = recentTab(page)
  await recent.getByRole('button', { name: new RegExp(`^Open.*${host}`) }).first().click()
  const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
  await expect(dialog).toBeVisible()
  return dialog
}
const readSource = async dialog => {
  await dialog.getByRole('combobox', { name: 'Copy from' }).selectOption('a-studio')
  await dialog.getByRole('button', { name: 'Read setup', exact: true }).click()
  await expect(dialog.getByRole('region', { name: 'What would be copied' })).toBeVisible()
}
const capture = async (page, name) => {
  if (!process.env.REET_CAPTURE) return
  await mkdir(process.env.REET_CAPTURE, { recursive: true })
  await page.waitForTimeout(400)
  await page.screenshot({ path: `${process.env.REET_CAPTURE}/${name}.png`, fullPage: false })
}
const notOverflowing = page => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)
const shape = (width, theme) => ({ width, height: width === 390 ? 844 : 900, touch: width === 390, theme, scale: 1 })

try {
  // Read the source, then see what would be copied and what each other machine would do. Excluded and unchanged machines say
  // why, a blocked file says why, and the changed instruction lines are shown. Without a widening machine, the question has
  // no typed word and the request carries none.
  if (run('review')) {
    for (const width of [390, 1280]) for (const theme of ['light', 'dark']) {
      const world = {
        review: review({ machines: [laptop(false), build(), desktop(), mini(), pi()] }),
        started: batch('running', member(0, 'a-laptop', 'Laptop', 'running'), member(1, 'a-build', 'Build server', 'pending')),
        poll: () => batch('done', applied(0, 'a-laptop', 'Laptop'), applied(1, 'a-build', 'Build server')),
      }
      const { context, page, errors, requests } = await open(shape(width, theme), world)
      const dialog = await openDialog(page, `fleet-setup-page-${width}-${theme}`)
      // It opens on the first thing to do, and says plainly what is never copied and how long the text is held.
      await expect(dialog.getByRole('combobox', { name: 'Copy from' })).toBeFocused()
      await expect(dialog).toContainText('MCP servers, model defaults and project files are never copied. A file that looks like it holds a credential is refused.')
      await expect(dialog).toContainText('The controller holds the copied text only until the copy finishes, and for 24 hours at most.')
      await readSource(dialog)
      expect(requests.source).toEqual([{ agentId: 'a-studio' }])
      const copied = dialog.getByRole('region', { name: 'What would be copied' })
      await expect(copied).toContainText('Studio')
      await expect(copied.getByText('Claude Code instructions (CLAUDE.md)')).toBeVisible()
      await expect(copied.getByText('812 bytes')).toBeVisible()
      await expect(copied.getByText('1.5 KB')).toBeVisible()
      await expect(copied.getByText('Codex settings (config.toml)')).toBeVisible()
      // What is never copied is a line of its own, not part of a muted paragraph.
      await expect(copied.locator('p.never')).toHaveText('MCP servers, model defaults and project files are never copied. A file that looks like it holds a credential is refused.')
      await expect(copied).toContainText("Merge keeps the file's other settings and their order. Comments in the file are not kept.")
      // Every other machine has a row with its plan.
      const rows = dialog.getByRole('region', { name: 'Other machines' })
      await expect(rows.locator('li[data-machine="Laptop"]')).toContainText('Ready')
      // Settings are merged field by field; an instruction file's text is replaced.
      await expect(rows.locator('li[data-machine="Laptop"] .chip')).toHaveText(['Merge', 'Replace'])
      await expect(rows.locator('li[data-machine="Build server"] .chip')).toHaveText(['Create', 'Unchanged', 'Blocked', 'Replace'])
      await expect(rows.locator('li[data-machine="Laptop"]')).toContainText('Changes outputStyle in Claude Code settings.json')
      await expect(rows.locator('li[data-machine="Laptop"]')).toContainText('Replaces the text of Claude Code CLAUDE.md.')
      await expect(rows.locator('li[data-machine="Laptop"]')).toContainText('Always run the tests before you finish.')
      await expect(rows.locator('li[data-machine="Laptop"]')).toContainText('Never run the tests.')
      await expect(rows.locator('li[data-machine="Laptop"]')).not.toContainText('do more without asking')
      await expect(rows.locator('li[data-machine="Build server"]')).toContainText('Creates Claude Code CLAUDE.md.')
      await expect(rows.locator('li[data-machine="Build server"]')).toContainText('Codex config.toml is already the same.')
      await expect(rows.locator('li[data-machine="Build server"]')).toContainText('OpenCode opencode.json is left alone: the file there is a symbolic link.')
      // A file there that looks like it holds a credential is never quoted, and the review says so.
      await expect(rows.locator('li[data-machine="Build server"]')).toContainText('This file on that machine looks like it holds a credential, so its lines are not shown.')
      await expect(rows.locator('li[data-machine="Desktop"]')).toContainText('Already the same')
      await expect(rows.locator('li[data-machine="Desktop"]')).toContainText('Nothing to change: it already has this setup.')
      await expect(rows.locator('li[data-machine="Mac mini"]')).toContainText('Left out')
      await expect(rows.locator('li[data-machine="Mac mini"]')).toContainText('reet agent allow-apply')
      await expect(rows.locator('li[data-machine="Pi box"]')).toContainText("That machine isn't connected.")
      // Only machines with something to copy can be chosen.
      await expect(rows.getByRole('checkbox')).toHaveCount(2)
      await expect(rows.getByRole('checkbox', { name: 'Laptop' })).toBeChecked()
      // On a phone every control is a 44 px target (a checkbox is reached through its label).
      if (width === 390) {
        const small = await dialog.locator('button, select, input:not([type=checkbox]), summary, .row-head label').evaluateAll(nodes => nodes.filter(node => node.getClientRects().length).map(node => ({ name: (node.textContent || node.getAttribute('aria-label') || node.tagName).trim().slice(0, 30), height: Math.round(node.getBoundingClientRect().height), width: Math.round(node.getBoundingClientRect().width) })).filter(box => box.height < 44 || box.width < 44))
        expect(small).toEqual([])
      }
      // The action bar is pinned: the button is on screen before anything is scrolled, and the checkbox says its state.
      const copyTo = dialog.getByRole('button', { name: 'Copy to 2 machines', exact: true })
      await expect(copyTo).toBeInViewport({ ratio: 1 })
      await expect(rows.getByRole('checkbox', { name: 'Laptop' })).toHaveAccessibleDescription('Ready')
      await capture(page, `fleet-setup-review-${width}-${theme}`)
      await rows.evaluate(element => element.scrollIntoView({ block: 'start' }))
      await capture(page, `fleet-setup-machines-${width}-${theme}`)

      // The order can be changed and a machine left out; the one button names the count.
      // The order list is there only while more than one machine is ticked.
      const order = dialog.getByRole('region', { name: 'Copy order' })
      await expect(order.locator('li').nth(0)).toContainText('Laptop')
      await order.getByRole('button', { name: 'Move Laptop later' }).click()
      await expect(order.locator('li').nth(0)).toContainText('Build server')
      await order.getByRole('button', { name: 'Leave out Build server' }).click()
      await expect(order).toHaveCount(0)
      await expect(dialog.getByRole('button', { name: 'Copy to 1 machine', exact: true })).toBeVisible()
      await rows.getByRole('checkbox', { name: 'Build server' }).check()
      await expect(order.locator('li').nth(1)).toContainText('Build server')
      await order.getByRole('button', { name: 'Move Build server earlier' }).click()
      await expect(order.locator('li').nth(0)).toContainText('Build server')

      await dialog.getByRole('button', { name: 'Copy to 2 machines', exact: true }).click()
      const confirm = page.getByRole('dialog', { name: 'Copy to 2 machines?', exact: true })
      await expect(confirm).toBeVisible()
      await expect(confirm).toContainText('read from Studio')
      await expect(confirm.locator('li').nth(0)).toContainText('Build server')
      await expect(confirm.locator('li').nth(0)).toContainText('Creates Claude Code CLAUDE.md.')
      await expect(confirm.locator('li').nth(1)).toContainText('Laptop')
      await expect(confirm).toContainText('A machine that isn\'t connected is skipped.')
      await expect(confirm.locator('p.never')).toHaveText('MCP servers, model defaults and project files are never copied. A file that looks like it holds a credential is refused.')
      // Nothing needs typing without a widening machine.
      await expect(confirm.getByRole('textbox')).toHaveCount(0)
      expect(requests.start).toHaveLength(0)
      await capture(page, `fleet-setup-confirm-plain-${width}-${theme}`)
      await confirm.getByRole('button', { name: 'Copy to 2 machines', exact: true }).click()
      await expect.poll(() => requests.start.length).toBe(1)
      expect(requests.start[0]).toMatchObject({ readId: 'read-1', agents: ['a-build', 'a-laptop'] })
      expect(Object.keys(requests.start[0]).sort()).toEqual(['agents', 'readId', 'requestId'])
      expect(requests.start[0].requestId).toMatch(/^[A-Za-z0-9_-]{16,128}$/)
      await expect(dialog.getByRole('status').filter({ hasText: 'Copying to Laptop…' })).toBeVisible()
      await expect(dialog.getByRole('status').filter({ hasText: 'Copied to 2 machines.' })).toBeVisible({ timeout: 12000 })
      expect(await notOverflowing(page)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Choose which files to copy: every file starts ticked, unticking one changes the one button to Review again with the
  // files that are left, and the second review request names them. A saved setup is reviewed the same way.
  if (run('choose')) {
    for (const width of [390, 1280]) for (const theme of ['light', 'dark']) {
      const all = review()
      const chosen = [all.items[0], all.items[2]]
      const world = {
        saved: [savedSetup('s1', 'work')],
        reviewFor: body => (body.items ? review({ readId: 'read-2', items: all.items.filter(item => body.items.some(key => key.name === item.name)), machines: [laptop(false), build()] }) : all),
        started: batch('running', member(0, 'a-laptop', 'Laptop', 'running'), member(1, 'a-build', 'Build server', 'pending')),
        poll: () => batch('done', applied(0, 'a-laptop', 'Laptop'), applied(1, 'a-build', 'Build server')),
      }
      const { context, page, errors, requests } = await open(shape(width, theme), world)
      const dialog = await openDialog(page)
      await readSource(dialog)
      expect(requests.source).toEqual([{ agentId: 'a-studio' }])
      const copied = dialog.getByRole('region', { name: 'What would be copied' })
      const boxes = copied.getByRole('checkbox')
      await expect(boxes).toHaveCount(3)
      for (const box of await boxes.all()) await expect(box).toBeChecked()
      await expect(dialog.getByRole('button', { name: 'Copy to 2 machines', exact: true })).toBeVisible()
      await expect(dialog.getByRole('button', { name: /^Review again with/ })).toHaveCount(0)
      if (width === 390) {
        const small = await copied.locator('.items label').evaluateAll(nodes => nodes.map(node => Math.round(node.getBoundingClientRect().height)).filter(height => height < 44))
        expect(small).toEqual([])
      }
      // Unticking a file swaps the copy button for a review of the files that are left.
      await copied.getByRole('checkbox', { name: 'Claude Code settings (settings.json)' }).uncheck()
      const again = dialog.getByRole('button', { name: 'Review again with 2 files', exact: true })
      await expect(again).toBeVisible()
      await expect(again).toBeInViewport({ ratio: 1 })
      await expect(dialog.getByRole('button', { name: /^Copy to/ })).toHaveCount(0)
      await copied.getByRole('checkbox', { name: 'Claude Code settings (settings.json)' }).check()
      await expect(dialog.getByRole('button', { name: 'Copy to 2 machines', exact: true })).toBeVisible()
      await copied.getByRole('checkbox', { name: 'Claude Code settings (settings.json)' }).uncheck()
      await capture(page, `fleet-setup-choose-${width}-${theme}`)
      await again.click()
      await expect.poll(() => requests.source.length).toBe(2)
      expect(requests.source[1]).toEqual({ agentId: 'a-studio', items: [{ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md' }, { agent: 'codex', kind: 'settings', name: 'config.toml' }] })
      // The unticked file stays in the list, unticked, so it can be brought back.
      await expect(boxes).toHaveCount(3)
      await expect(copied.getByRole('checkbox', { name: 'Claude Code settings (settings.json)' })).not.toBeChecked()
      await expect(dialog.getByRole('button', { name: 'Copy to 2 machines', exact: true })).toBeVisible()
      await dialog.getByRole('button', { name: 'Copy to 2 machines', exact: true }).click()
      const confirm = page.getByRole('dialog', { name: 'Copy to 2 machines?', exact: true })
      await confirm.getByRole('button', { name: 'Copy to 2 machines', exact: true }).click()
      await expect.poll(() => requests.start.length).toBe(1)
      expect(requests.start[0]).toMatchObject({ readId: 'read-2' })
      await expect(dialog.getByRole('status').filter({ hasText: 'Copied to 2 machines.' })).toBeVisible({ timeout: 12000 })
      expect(chosen).toHaveLength(2)
      expect(await notOverflowing(page)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
    // With every file unticked there is nothing to review.
    {
      const { context, page, errors, requests } = await open(shape(1280, 'light'), { review: review() })
      const dialog = await openDialog(page)
      await readSource(dialog)
      const copied = dialog.getByRole('region', { name: 'What would be copied' })
      for (const box of await copied.getByRole('checkbox').all()) await box.uncheck()
      await expect(dialog.getByRole('button', { name: /^Review again with/ })).toHaveCount(0)
      await expect(dialog).toContainText('Tick at least one file.')
      expect(requests.source).toHaveLength(1)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Save the reviewed setup under a name, see the name clash and save over it, then delete it from the Setups page. The
  // text is never in an answer: the list carries names and sizes only.
  if (run('saved')) {
    for (const width of [390, 1280]) for (const theme of ['light', 'dark']) {
      const world = { review: review(), saved: [] }
      const { context, page, errors, requests } = await open(shape(width, theme), world)
      let dialog = await openDialog(page)
      await readSource(dialog)
      const copied = dialog.getByRole('region', { name: 'What would be copied' })
      await expect(copied.getByText('Save this setup on the controller')).toBeVisible()
      const save = copied.getByRole('button', { name: 'Save setup', exact: true })
      // A name is needed first.
      await expect(save).toBeDisabled()
      await copied.getByRole('textbox', { name: 'Name' }).fill('  work  ')
      await save.click()
      await expect(copied.getByRole('status')).toContainText('Saved as work. You can copy it later without Studio being online.')
      await expect(copied.getByRole('status')).toContainText('A saved setup stays on the controller, and in its backups, until you delete it.')
      expect(requests.save).toEqual([{ readId: 'read-1', name: 'work' }])
      await capture(page, `fleet-setup-saved-${width}-${theme}`)
      // The same name, in any case, is refused with a way out: save over it, or choose another name.
      await copied.getByRole('textbox', { name: 'Name' }).fill('WORK')
      await save.click()
      await expect(copied.getByRole('alert')).toContainText('A saved setup called WORK already exists. Save over it, or choose another name.')
      await expect(copied.getByRole('status')).toHaveCount(0)
      await capture(page, `fleet-setup-saved-clash-${width}-${theme}`)
      await copied.getByRole('button', { name: 'Save over it', exact: true }).click()
      await expect(copied.getByRole('status')).toContainText('Saved as WORK.')
      expect(requests.save[2]).toEqual({ readId: 'read-1', name: 'WORK', replace: true })
      expect(world.saved).toHaveLength(1)
      // A name that is too long is the server's refusal, in plain words.
      world.saveRefused = { status: 422, json: { error: 'Give the setup a name of up to 64 characters.', code: 'setup_saved_name', field: 'name' } }
      await copied.getByRole('textbox', { name: 'Name' }).fill('x')
      await save.click()
      await expect(copied.getByRole('alert')).toContainText('Give the setup a name of up to 64 characters.')
      if (width === 390) {
        const small = await copied.locator('button, input:not([type=checkbox])').evaluateAll(nodes => nodes.filter(node => node.getClientRects().length).map(node => ({ name: (node.textContent || node.getAttribute('aria-label') || node.tagName).trim().slice(0, 30), height: Math.round(node.getBoundingClientRect().height), width: Math.round(node.getBoundingClientRect().width) })).filter(box => box.height < 44 || box.width < 44))
        expect(small).toEqual([])
      }
      expect(await notOverflowing(page)).toBe(true)

      // Closing the dialog brings the saved setup into the page.
      await dialog.getByRole('button', { name: 'Close copy a setup' }).click()
      const list = savedTab(page)
      await expect(page.getByRole('tab', { name: 'Saved setups 1', exact: true })).toBeVisible()
      await expect(list.locator('li[data-saved="WORK"]')).toContainText('Read from Studio')
      await expect(list.locator('li[data-saved="WORK"] time').first()).toHaveAttribute('title', /^Dec 1, 2026/)
      await expect(list.locator('li[data-saved="WORK"]')).toContainText('3 files')
      await expect(list).toContainText('A saved setup stays on the controller, and in its backups, until you delete it.')
      await capture(page, `fleet-setup-saved-list-${width}-${theme}`)
      // Deleting asks first, and Cancel keeps it.
      await list.getByRole('button', { name: 'More for WORK' }).click()
      await page.getByRole('menuitem', { name: 'Delete setup' }).click()
      const ask = page.getByRole('dialog', { name: 'Delete WORK?', exact: true })
      await expect(ask).toContainText('Delete the saved setup WORK? Machines keep the files they already have.')
      await ask.getByRole('button', { name: 'Cancel', exact: true }).click()
      await expect(list.locator('li[data-saved="WORK"]')).toBeVisible()
      expect(requests.deleted).toEqual([])
      world.saved = [savedSetup('s1', 'WORK')]
      await list.getByRole('button', { name: 'More for WORK' }).click()
      await page.getByRole('menuitem', { name: 'Delete setup' }).click()
      await page.getByRole('dialog', { name: 'Delete WORK?', exact: true }).getByRole('button', { name: 'Delete', exact: true }).click()
      await expect.poll(() => requests.deleted).toEqual(['DELETE'])
      await expect(list.locator('li[data-saved="WORK"]')).toHaveCount(0)
      await expect(page.getByRole('status').filter({ hasText: 'Deleted the saved setup WORK.' })).toBeVisible()
      expect(await notOverflowing(page)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Copy from a saved setup: it is a choice in "Copy from" and has its own button on the Setups page. Reviewing it reads
  // no machine, so the hint says the source need not be online, and the review is of the saved copy.
  // One machine and no saved setup: its setup can still be read and saved. There is nothing to copy it to, and the
  // review says so.
  if (run('one machine')) {
    for (const width of [390, 1280]) {
      const world = { review: review({ machines: [] }), saved: [] }
      const { context, page, errors, requests } = await open({ ...shape(width, 'light'), terminalMachines: [machines[0]] }, world)
      const dialog = await openDialog(page)
      await readSource(dialog)
      expect(requests.source).toEqual([{ agentId: 'a-studio' }])
      await expect(dialog.getByRole('region', { name: 'Other machines' })).toContainText('Connect another machine to copy this setup to it. You can still save it.')
      await expect(dialog.getByRole('button', { name: /^Copy to \d+ machine/ })).toHaveCount(0)
      const copied = dialog.getByRole('region', { name: 'What would be copied' })
      await copied.getByRole('textbox', { name: 'Name' }).fill('work')
      await copied.getByRole('button', { name: 'Save setup', exact: true }).click()
      await expect(copied.getByRole('status')).toContainText('Saved as work. You can copy it later without Studio being online.')
      expect(requests.save).toEqual([{ readId: 'read-1', name: 'work' }])
      await expect(dialog.getByRole('button', { name: /^Copy to \d+ machine/ })).toHaveCount(0)
      if (width === 390) {
        const small = await dialog.locator('button, select, input:not([type=checkbox])').evaluateAll(nodes => nodes.filter(node => node.getClientRects().length).map(node => Math.round(node.getBoundingClientRect().height)).filter(height => height < 44))
        expect(small).toEqual([])
      }
      expect(await notOverflowing(page)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
    // No machine at all: nothing to read.
    const { context, page, errors } = await open({ ...shape(1280, 'light'), terminalMachines: [] }, { saved: [] })
    const dialog = await openDialog(page)
    await expect(dialog.getByText('Connect a machine to read its setup.')).toBeVisible()
    await expect(dialog.getByRole('button', { name: 'Read setup', exact: true })).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('saved source')) {
    for (const width of [390, 1280]) for (const theme of ['light', 'dark']) {
      const savedReview = review({ source: { agentId: '', host: 'Studio', readAt: Date.parse('2026-12-01T10:00:00Z'), savedId: 's1', savedName: 'WORK' } })
      const world = {
        saved: [savedSetup('s1', 'WORK')], review: savedReview,
        started: batch('running', member(0, 'a-laptop', 'Laptop', 'running')),
        poll: () => batch('done', applied(0, 'a-laptop', 'Laptop')),
      }
      const { context, page, errors, requests } = await open(shape(width, theme), world)
      // From the dialog: the select has two groups, and choosing a saved setup says the source need not be online.
      let dialog = await openDialog(page)
      const from = dialog.getByRole('combobox', { name: 'Copy from' })
      await expect(from.locator('optgroup')).toHaveCount(2)
      await expect(from.locator('optgroup[label="Saved setups"] option')).toHaveText(['WORK'])
      await from.selectOption({ label: 'WORK' })
      await expect(dialog).toContainText('Uses the copy saved on the controller. Studio does not need to be online.')
      await dialog.getByRole('button', { name: 'Review setup', exact: true }).click()
      const copied = dialog.getByRole('region', { name: 'What would be copied' })
      await expect(copied).toBeVisible()
      await expect(copied).toContainText('Saved setup WORK, from Studio')
      // A saved setup is not saved again.
      await expect(copied.getByText('Save this setup on the controller')).toHaveCount(0)
      expect(requests.source).toEqual([{ savedId: 's1' }])
      await capture(page, `fleet-setup-saved-source-${width}-${theme}`)
      await dialog.getByRole('button', { name: 'Close copy a setup' }).click()

      // From the Setups page: the dialog opens on that saved setup and reviews it at once.
      requests.source.length = 0
      await savedTab(page).getByRole('button', { name: 'Copy to… from WORK' }).click()
      dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
      await expect(dialog.getByRole('region', { name: 'What would be copied' })).toBeVisible()
      await expect(dialog).toContainText('Uses the copy saved on the controller. Studio does not need to be online.')
      await expect(dialog.getByRole('combobox', { name: 'Copy from' })).toHaveValue('saved:s1')
      expect(requests.source).toEqual([{ savedId: 's1' }])
      const rows = dialog.getByRole('region', { name: 'Other machines' })
      await expect(rows.locator('li[data-machine="Laptop"]')).toContainText('Ready')
      if (width === 390) {
        const small = await dialog.locator('button, select').evaluateAll(nodes => nodes.filter(node => node.getClientRects().length).map(node => ({ name: (node.textContent || node.getAttribute('aria-label') || node.tagName).trim().slice(0, 30), height: Math.round(node.getBoundingClientRect().height) })).filter(box => box.height < 44))
        expect(small).toEqual([])
      }
      expect(await notOverflowing(page)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Ten machines: the one button stays on screen however far the list is scrolled, with its order list above it.
  if (run('ten machines')) {
    for (const width of [390, 1280]) for (const theme of ['light', 'dark']) {
      const many = Array.from({ length: 10 }, (_, index) => machine(`a-m${index}`, `Machine ${index + 1}`, 'ready', { widens: index === 3, files: [index === 3 ? settingsMerge : instructionsMerge] }))
      const world = { review: review({ machines: many }) }
      const { context, page, errors } = await open(shape(width, theme), world)
      const dialog = await openDialog(page)
      await readSource(dialog)
      const copyTo = dialog.getByRole('button', { name: 'Copy to 10 machines', exact: true })
      await expect(copyTo).toBeInViewport({ ratio: 1 })
      expect(await scrollingParts(dialog)).toBe(1)
      await dialog.locator('li[data-machine="Machine 10"]').scrollIntoViewIfNeeded()
      await expect(copyTo).toBeInViewport({ ratio: 1 })
      await expect(dialog.getByRole('region', { name: 'Copy order' }).locator('li')).toHaveCount(10)
      if (width === 390) expect((await copyTo.boundingBox()).height).toBeGreaterThanOrEqual(44)
      await dialog.getByRole('region', { name: 'Copy order' }).scrollIntoViewIfNeeded()
      await capture(page, `fleet-setup-review-10-${width}-${theme}`)
      expect(await notOverflowing(page)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // A machine that would let agents do more without asking is flagged where it is reviewed, and the copy needs the word typed.
  // The request carries exactly `copy`. Leaving that machine out takes the word away.
  if (run('widening')) {
    for (const width of [390, 1280]) for (const theme of ['light', 'dark']) {
      const world = {
        started: batch('running', member(0, 'a-laptop', 'Laptop', 'running', { widens: true }), member(1, 'a-build', 'Build server', 'pending')),
        poll: () => batch('running', member(0, 'a-laptop', 'Laptop', 'running', { widens: true }), member(1, 'a-build', 'Build server', 'pending')),
      }
      const { context, page, errors, requests } = await open(shape(width, theme), world)
      const dialog = await openDialog(page)
      await readSource(dialog)
      const row = dialog.locator('li[data-machine="Laptop"]')
      await expect(row.getByRole('note')).toContainText('This copy lets agents do more without asking on Laptop: Claude Code permissions.')
      // The checkbox says both its state and the warning.
      await expect(row.getByRole('checkbox')).toHaveAccessibleDescription(/Ready\s+This copy lets agents do more without asking on Laptop/)
      await expect(dialog.locator('li[data-machine="Build server"]').getByRole('note')).toHaveCount(0)

      await dialog.getByRole('button', { name: 'Copy to 2 machines', exact: true }).click()
      const confirm = page.getByRole('dialog', { name: 'Copy to 2 machines?', exact: true })
      // The warning is its own bordered block above the machines, naming what the plan says would widen.
      const warning = confirm.locator('.widen.block')
      await expect(warning).toContainText('This copy lets agents do more without asking.')
      await expect(warning).toContainText('Laptop')
      await expect(warning).toContainText('Claude Code settings.json: permissions')
      expect(await warning.evaluate(node => getComputedStyle(node).borderLeftWidth === getComputedStyle(node).borderTopWidth)).toBe(true)
      expect(await warning.evaluate(node => node.compareDocumentPosition(node.parentElement.querySelector('ol')) & Node.DOCUMENT_POSITION_FOLLOWING)).toBeTruthy()
      await expect(confirm.locator('p.never')).toHaveText('MCP servers, model defaults and project files are never copied. A file that looks like it holds a credential is refused.')
      const go = confirm.getByRole('button', { name: 'Copy to 2 machines', exact: true })
      // The word is still exactly `copy`; its label says whose permissions widen and it points at the warning.
      const word = confirm.getByRole('textbox', { name: 'Type copy to allow wider permissions on Laptop' })
      expect(await word.getAttribute('aria-describedby')).toBe(await warning.getAttribute('id'))
      // The typed word is where focus starts. It is not given away as a placeholder, and its border can be seen.
      await expect(word).toBeFocused()
      expect(await word.getAttribute('placeholder')).toBeNull()
      expect(await word.evaluate(input => {
        const probe = document.createElement('div')
        probe.style.cssText = 'border:1px solid var(--line-deep)'
        document.body.append(probe)
        const expected = getComputedStyle(probe).borderTopColor
        probe.remove()
        // At rest: a focused field turns its border to the accent.
        input.blur()
        const rest = getComputedStyle(input).borderTopColor === expected
        input.focus()
        return rest
      })).toBe(true)
      await expect(go).toBeDisabled()
      await word.fill('cop')
      await word.press('Enter')
      await expect(go).toBeDisabled()
      expect(requests.start).toHaveLength(0)
      await capture(page, `fleet-setup-confirm-word-${width}-${theme}`)
      await word.fill('  Copy ')
      await expect(go).toBeEnabled()
      await word.press('Enter')
      await expect.poll(() => requests.start.length).toBe(1)
      expect(requests.start[0]).toMatchObject({ readId: 'read-1', agents: ['a-laptop', 'a-build'], confirm: 'copy' })
      // Focus goes to the sentence that says what happened, not to a button that is gone.
      await expect(dialog.getByRole('status').filter({ hasText: 'Copying to Laptop…' })).toBeFocused()
      expect(await notOverflowing(page)).toBe(true)
      expect(errors).toEqual([])
      await context.close()
    }

    const left = await open({ width: 1280 }, { started: batch('running', member(0, 'a-build', 'Build server', 'running')) })
    const dialog = await openDialog(left.page)
    await readSource(dialog)
    await dialog.getByRole('region', { name: 'Copy order' }).getByRole('button', { name: 'Leave out Laptop' }).click()
    await expect(dialog.getByRole('region', { name: 'Copy order' })).toHaveCount(0)
    await dialog.getByRole('button', { name: 'Copy to 1 machine', exact: true }).click()
    const confirm = left.page.getByRole('dialog', { name: 'Copy to 1 machine?', exact: true })
    await expect(confirm.getByRole('textbox')).toHaveCount(0)
    await confirm.getByRole('button', { name: 'Copy to 1 machine', exact: true }).click()
    await expect.poll(() => left.requests.start.length).toBe(1)
    expect(left.requests.start[0]).not.toHaveProperty('confirm')
    await left.context.close()
  }

  // Refusals say what happened in plain words. A credential names the file and agent and never shows text; an expired review
  // says to read again and leaves nothing to confirm.
  if (run('refusals')) {
    const refusals = [
      [{ status: 422, json: { error: "reet won't copy CLAUDE.md (claude): it looks like it holds a credential. Remove it on that machine and read it again.", code: 'setup_credential' } }, "reet won't copy CLAUDE.md (claude): it looks like it holds a credential."],
      [{ status: 413, json: { error: 'raw', code: 'setup_too_large' } }, 'about 60 KB'],
      [{ status: 409, json: { error: 'raw', code: 'setup_unsupported' } }, 'needs a newer reet'],
      [{ status: 409, json: { error: 'raw', code: 'setup_nothing' } }, 'no global instruction files or settings'],
      [{ status: 504, json: { error: 'raw', code: 'setup_timed_out' } }, 'took too long'],
    ]
    for (const [sourceRefused, sentence] of refusals) {
      const { context, page, errors } = await open({ width: 1280 }, { sourceRefused })
      const dialog = await openDialog(page)
      await dialog.getByRole('button', { name: 'Read setup', exact: true }).click()
      await expect(dialog.getByRole('alert')).toContainText(sentence)
      await expect(dialog.getByRole('region', { name: 'What would be copied' })).toHaveCount(0)
      await expect(dialog.getByRole('button', { name: 'Read setup', exact: true })).toBeEnabled()
      expect(errors).toEqual([])
      await context.close()
    }

    const world = { startRefused: { status: 410, json: { error: 'raw', code: 'setup_read_expired', field: 'readId' } } }
    const { context, page } = await open({ width: 1280 }, world)
    const dialog = await openDialog(page)
    await readSource(dialog)
    await dialog.getByRole('button', { name: 'Copy to 2 machines', exact: true }).click()
    await page.getByRole('dialog', { name: 'Copy to 2 machines?', exact: true }).getByRole('textbox').fill('copy')
    await page.keyboard.press('Enter')
    await expect(dialog.getByRole('alert')).toContainText('That review has expired. Read the source machine again.')
    await expect(page.getByRole('dialog', { name: 'Copy to 2 machines?', exact: true })).toBeHidden()
    await expect(dialog.getByRole('region', { name: 'What would be copied' })).toHaveCount(0)
    await context.close()
  }

  // A failed machine stops the rest, with Retry, Skip and continue and Abandon right there, in words about what happened.
  if (run('stopped')) {
    for (const width of [390, 1280]) for (const theme of ['light', 'dark']) {
      const stopped = batch('stopped', applied(0, 'a-laptop', 'Laptop'), member(1, 'a-build', 'Build server', 'failed', { code: 'write_failed' }), member(2, 'a-mini', 'Mac mini', 'pending'))
      const world = {
        active: stopped,
        afterRetry: batch('running', applied(0, 'a-laptop', 'Laptop'), member(1, 'a-build', 'Build server', 'running'), member(2, 'a-mini', 'Mac mini', 'pending')),
        afterSkip: batch('done', applied(0, 'a-laptop', 'Laptop'), member(1, 'a-build', 'Build server', 'skipped', { code: 'write_failed' }), applied(2, 'a-mini', 'Mac mini')),
        afterAbandon: batch('abandoned', applied(0, 'a-laptop', 'Laptop'), member(1, 'a-build', 'Build server', 'failed', { code: 'write_failed' }), member(2, 'a-mini', 'Mac mini', 'skipped', { code: 'abandoned' })),
      }
      const { context, page, errors, requests } = await open(shape(width, theme), world)
      // An active batch is offered on the page itself, and opening it restores the progress.
      await page.goto(`${base}/profiles`)
      await expect(page.getByRole('status').filter({ hasText: 'A setup copy is in progress.' })).toBeVisible()
      await page.getByRole('button', { name: 'Open it', exact: true }).click()
      const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
      const status = dialog.getByRole('status').filter({ hasText: 'Stopped on Build server.' })
      // The status is the headline alone; the rest of the block sits beside it.
      await expect(status).toHaveText('Stopped on Build server.')
      await expect(dialog.locator('.overview')).toContainText('Retry Build server, skip it and carry on, or abandon the copy.')
      await expect(dialog.locator('li[data-machine="Build server"]')).toContainText("That machine couldn't write a file. It put back what it had already changed.")
      await expect(dialog.locator('.overview')).toContainText('From Studio, read')
      // Nothing to read while a copy is waiting on a decision.
      await expect(dialog.getByRole('button', { name: 'Read setup' })).toHaveCount(0)
      await expect(dialog.getByRole('button', { name: 'Retry', exact: true })).toBeVisible()
      await expect(dialog.getByRole('button', { name: 'Abandon copy', exact: true })).toBeEnabled()
      await expect(dialog.locator('li[data-machine="Laptop"]')).toContainText('Copied')
      await capture(page, `fleet-setup-stopped-${width}-${theme}`)
      expect(await notOverflowing(page)).toBe(true)
      if (width === 1280 && theme === 'light') {
        await dialog.getByRole('button', { name: 'Retry', exact: true }).click()
        await expect(dialog.getByRole('status').filter({ hasText: 'Copying to Build server…' })).toBeFocused()
        expect(requests.steps).toEqual(['retry'])
      } else if (theme === 'light') {
        await dialog.getByRole('button', { name: 'Skip and continue', exact: true }).click()
        await expect(dialog.getByRole('status').filter({ hasText: 'Copied to 2 machines.' })).toBeFocused()
        await expect(dialog.locator('.overview')).toContainText('Build server was skipped.')
        expect(requests.steps).toEqual(['skip'])
      } else {
        await dialog.getByRole('button', { name: 'Abandon copy', exact: true }).click()
        await expect(dialog.getByRole('status').filter({ hasText: 'The copy was abandoned.' })).toBeFocused()
        await expect(dialog.getByRole('button', { name: 'Start another copy' })).toBeVisible()
        // The button is not part of the live region.
        await expect(dialog.getByRole('status').filter({ hasText: 'Start another copy' })).toHaveCount(0)
        expect(requests.steps).toEqual(['abandon'])
      }
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Each finished machine can be undone, after the question is answered plainly. A file that changed since, or a copy already
  // undone, is said in words and changes nothing. A finished copy is still there after a reload.
  if (run('undo')) {
    for (const width of [390, 1280]) for (const theme of ['light', 'dark']) {
      const done = batch('done', applied(0, 'a-laptop', 'Laptop'), applied(1, 'a-build', 'Build server'))
      const undone = batch('done', applied(0, 'a-laptop', 'Laptop', { undoneAt: Date.now() }), applied(1, 'a-build', 'Build server'))
      const world = { review: review(), started: batch('running', member(0, 'a-laptop', 'Laptop', 'running'), member(1, 'a-build', 'Build server', 'pending')), poll: () => done }
      let attempt = 0
      world.undo = () => {
        attempt += 1
        if (attempt === 1) return { status: 409, json: { error: 'raw', code: 'setup_changed' } }
        return undone
      }
      const { context, page, errors, requests } = await open(shape(width, theme), world)
      const dialog = await openDialog(page)
      await readSource(dialog)
      await dialog.getByRole('button', { name: 'Copy to 2 machines', exact: true }).click()
      const confirm = page.getByRole('dialog', { name: 'Copy to 2 machines?', exact: true })
      await confirm.getByRole('textbox', { name: 'Type copy to allow wider permissions on Laptop' }).fill('copy')
      await confirm.getByRole('button', { name: 'Copy to 2 machines', exact: true }).click()
      await expect(dialog.getByRole('status').filter({ hasText: 'Copied to 2 machines.' })).toBeVisible({ timeout: 12000 })
      await expect(dialog.getByRole('button', { name: 'Undo copy on Laptop' })).toBeVisible()
      await expect(dialog.getByRole('button', { name: 'Undo copy on Build server' })).toBeVisible()

      await dialog.getByRole('button', { name: 'Undo copy on Laptop' }).click()
      const ask = page.getByRole('dialog', { name: 'Undo the copy on Laptop?', exact: true })
      await expect(ask).toContainText('reet puts back the files it changed on Laptop')
      expect(requests.steps).toEqual([])
      // A file changed since the copy: the sentence says nothing was changed, and the question stays to try again or cancel.
      await ask.getByRole('button', { name: 'Undo copy', exact: true }).click()
      await expect(ask.getByRole('alert')).toContainText('A file on that machine changed after the copy, so reet left it alone. Nothing was changed.')
      await ask.getByRole('button', { name: 'Undo copy', exact: true }).click()
      await expect(ask).toBeHidden()
      expect(requests.steps).toEqual(['undo', 'undo'])
      await expect(dialog.locator('li[data-machine="Laptop"]')).toContainText('Undone')
      await expect(dialog.getByRole('button', { name: 'Undo copy on Laptop' })).toHaveCount(0)
      await expect(dialog.getByRole('button', { name: 'Undo copy on Build server' })).toBeVisible()
      await expect(dialog.getByRole('status').filter({ hasText: 'Copied to 1 machine.' })).toBeFocused()
      await expect(dialog.locator('.overview')).toContainText('1 undone.')
      // An undone machine says so and no longer says what the copy changed.
      await expect(dialog.locator('li[data-machine="Laptop"]')).toContainText('Put back as it was.')
      await expect(dialog.locator('li[data-machine="Laptop"]')).not.toContainText('Replaces the text')
      await expect(dialog.locator('li[data-machine="Build server"]')).toContainText('Replaces the text')
      await capture(page, `fleet-setup-undone-${width}-${theme}`)
      expect(await notOverflowing(page)).toBe(true)

      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Once every copied machine is put back, the headline stops reading as a success.
  if (run('all undone')) {
    for (const width of [390, 1280]) for (const theme of ['light', 'dark']) {
      const undone = batch('done', applied(0, 'a-laptop', 'Laptop', { undoneAt: 5 }), applied(1, 'a-build', 'Build server', { undoneAt: 6 }))
      const { context, page, errors } = await open(shape(width, theme), { active: null, recent: [undone], poll: () => undone })
      const dialog = await openRecent(page)
      const status = dialog.getByRole('status').filter({ hasText: 'Copy undone on 2 machines.' })
      await expect(status).toBeVisible()
      await expect(dialog.locator('.overview')).toHaveAttribute('data-state', 'undone')
      await expect(dialog.getByText('Put back as it was.')).toHaveCount(2)
      await expect(dialog.locator('li[data-machine="Laptop"]')).not.toContainText('Replaces the text')
      await expect(dialog.getByRole('button', { name: /^Undo copy/ })).toHaveCount(0)
      expect(await status.evaluate(node => getComputedStyle(node).color)).toBe(await page.evaluate(() => { const probe = document.createElement('div'); probe.style.color = 'var(--muted)'; document.body.append(probe); const color = getComputedStyle(probe).color; probe.remove(); return color }))
      await capture(page, `fleet-setup-undone-all-${width}-${theme}`)
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // A finished copy is listed under Recent copies by the controller, so its machines can still be undone after the page is
  // reloaded, from any browser. Nothing is kept in this browser.
  if (run('remembered')) {
    const done = batch('done', applied(0, 'a-laptop', 'Laptop'), applied(1, 'a-build', 'Build server'))
    const world = {
      review: review(), started: batch('running', member(0, 'a-laptop', 'Laptop', 'running'), member(1, 'a-build', 'Build server', 'pending')),
      // Once it has finished, the controller no longer holds it as the active copy.
      poll: () => { world.active = null; world.recent = [done]; return done },
      undo: () => ({ status: 409, json: { error: 'raw', code: 'setup_undo_done' } }),
    }
    const { context, page, errors } = await open({ width: 1280 }, world)
    let dialog = await openDialog(page)
    await readSource(dialog)
    await dialog.getByRole('button', { name: 'Copy to 2 machines', exact: true }).click()
    await page.getByRole('dialog', { name: 'Copy to 2 machines?', exact: true }).getByRole('textbox').fill('copy')
    await page.getByRole('dialog', { name: 'Copy to 2 machines?', exact: true }).getByRole('button', { name: 'Copy to 2 machines', exact: true }).click()
    await expect(dialog.getByRole('status').filter({ hasText: 'Copied to 2 machines.' })).toBeVisible({ timeout: 12000 })
    await page.reload()
    dialog = await openRecent(page)
    await expect(dialog.getByRole('status').filter({ hasText: 'Copied to 2 machines.' })).toBeVisible()
    expect(await page.evaluate(() => Object.keys(localStorage).filter(key => key.startsWith('reet-fleet-setup')))).toEqual([])
    await dialog.getByRole('button', { name: 'Undo copy on Laptop' }).click()
    const ask = page.getByRole('dialog', { name: 'Undo the copy on Laptop?', exact: true })
    await ask.getByRole('button', { name: 'Undo copy', exact: true }).click()
    await expect(ask.getByRole('alert')).toContainText('That copy was already undone.')
    await ask.getByRole('button', { name: 'Cancel', exact: true }).click()
    await dialog.getByRole('button', { name: 'Start another copy' }).click()
    await expect(dialog.getByRole('button', { name: 'Read setup', exact: true })).toBeVisible()
    expect(errors).toEqual([])
    await context.close()
  }

  // The Setups page lists recent copies, newest first, each as "From <host>, <date>" with the sentence that says how it ended
  // and an Open button; an empty list says what will be there. Open starts the dialog on that copy, not on the one in progress.
  if (run('recent copies')) {
    for (const width of [390, 1280]) {
      const done = batch('done', applied(0, 'a-laptop', 'Laptop'), applied(1, 'a-build', 'Build server'))
      const older = { ...batch('done', applied(0, 'a-laptop', 'Laptop', { undoneAt: 5 })), id: 'b0', sourceHost: 'Laptop', createdAt: 1 }
      done.createdAt = Date.parse('2026-12-02T09:30:00Z')
      const world = { review: review(), active: null, recent: [done, older], poll: () => done }
      const { context, page, errors } = await open(shape(width, 'light'), world)
      await page.goto(`${base}/profiles`)
      await page.getByRole('tab', { name: 'Recent copies 2', exact: true }).click()
      const recent = recentTab(page)
      await expect(recent).toBeVisible()
      const rows = recent.locator('li[data-recent]')
      await expect(rows).toHaveCount(2)
      await expect(rows.nth(0)).toContainText('From Studio,')
      await expect(rows.nth(0)).toContainText('Copied to 2 machines.')
      await expect(rows.nth(1)).toContainText('From Laptop,')
      await expect(rows.nth(1)).toContainText('Copy undone on 1 machine.')
      expect(await notOverflowing(page)).toBe(true)
      if (width === 390) {
        const box = await rows.nth(0).getByRole('button', { name: /^Open/ }).boundingBox()
        expect(box.height).toBeGreaterThanOrEqual(44)
      }
      await capture(page, `fleet-setup-recent-${width}`)
      await rows.nth(0).getByRole('button', { name: /^Open/ }).click()
      const dialog = page.getByRole('dialog', { name: 'Copy a setup to other machines' })
      await expect(dialog.getByRole('status').filter({ hasText: 'Copied to 2 machines.' })).toBeVisible()
      await expect(dialog.getByRole('button', { name: 'Undo copy on Laptop' })).toBeVisible()
      await capture(page, `fleet-setup-recent-open-${width}`)
      expect(errors).toEqual([])
      await context.close()
    }
    // With nothing to list, the tab says so.
    const { context, page, errors } = await open(shape(1280, 'light'), { review: review() })
    await page.goto(`${base}/profiles?tab=copies`)
    await expect(recentTab(page)).toContainText('Each copy to other machines is listed here, to follow or undo.')
    await expect(recentTab(page).locator('li[data-recent]')).toHaveCount(0)
    expect(errors).toEqual([])
    await context.close()
  }

  // Files the source machine had but did not send are named under what would be copied, with the reason for each. A read
  // that left nothing out says nothing.
  if (run('leftout')) {
    for (const width of [390, 1280]) for (const theme of ['light', 'dark']) {
      const leftOut = [
        { agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', reason: 'too_large' },
        { agent: 'claude', kind: 'settings', name: 'settings.json', reason: 'unreadable' },
        { agent: 'codex', kind: 'instructions', name: 'AGENTS.md', reason: 'symlink' },
      ]
      const { context, page, errors } = await open(shape(width, theme), { review: review({ leftOut }) })
      const dialog = await openDialog(page)
      await readSource(dialog)
      const copied = dialog.getByRole('region', { name: 'What would be copied' })
      const left = copied.locator('[data-left-out]')
      await expect(left).toBeVisible()
      await expect(left).toContainText('Left out on Studio:')
      await expect(left).toContainText('Claude Code instructions (CLAUDE.md): it is too large to send (a copy carries about 60 KB in all)')
      await expect(left).toContainText('Claude Code settings (settings.json): reet could not read it; check that it is valid')
      await expect(left).toContainText('Codex instructions (AGENTS.md): it is a link, and reet does not follow links')
      await expect(left.locator('li')).toHaveCount(3)
      expect(await notOverflowing(page)).toBe(true)
      await capture(page, `fleet-setup-left-out-${width}-${theme}`)
      expect(errors).toEqual([])
      await context.close()
    }
    {
      const { context, page, errors } = await open(shape(390, 'light'), { review: review({ leftOut: [] }) })
      const dialog = await openDialog(page)
      await readSource(dialog)
      await expect(dialog.locator('[data-left-out]')).toHaveCount(0)
      expect(errors).toEqual([])
      await context.close()
    }
  }
} finally {
  await browser.close()
}
console.log('Fleet setup copy: read and review each machine (create, merge, unchanged, blocked, excluded); widening needs the typed word and plain copies none; refusals, stop with Retry, Skip and Abandon, and Undo say what happened.')

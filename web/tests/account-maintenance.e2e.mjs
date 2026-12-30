// Account → Maintenance: every microVM there is, a clean-up a person picks and confirms, and the schedule under it.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS || '/tmp/reet-account-maintenance'
await mkdir(shots, { recursive: true })
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })

const now = Date.now(), DAY = 86_400_000
const vm = (id, over = {}) => ({ id, name: `vm-${id}`, host: 'workshop', hostId: 'a1', state: 'running', project: 'billing', usedBy: '', because: 'Nothing uses it now. reet removes it shortly.', lastUsed: now - 3 * DAY, diskBytes: 0, automatic: true, ...over })
const listed = [
  vm('old', { state: 'off', diskBytes: 3 * 2 ** 30, lastUsed: now - 9 * DAY, because: '1 session still has a worktree from it.' }),
  vm('stuck'),
  vm('raced'),
  vm('copied', { automatic: false, project: 'notes', because: 'Its work could not be brought back to /work/notes.' }),
  vm('busy', { usedBy: '1 session is running in it.', because: '', lastUsed: now }),
]
function fixture() {
  const box = { vms: structuredClone(listed), destroyed: [], puts: [] }
  const task = { enabled: true, intervalHours: 24, minAgeDays: 7 }
  const state = { worktrees: { enabled: false, intervalHours: 24, minAgeDays: 1 }, lastRun: null, vms: task, vmsLastRun: { at: now - 2 * 3_600_000, removed: 0, review: 0, unreachable: 0, failed: 0, due: 2 } }
  const put = name => request => { const change = request.postDataJSON(); box.puts.push([name, change]); Object.assign(state[name], change); return structuredClone(state) }
  return { box, routes: {
    '/api/v2/maintenance': () => structuredClone(state),
    '/api/v2/maintenance/worktrees': put('worktrees'),
    '/api/v2/maintenance/vms': request => {
      if (request.method() === 'PUT') return put('vms')(request)
      return { items: structuredClone(box.vms) }
    },
    '/api/v2/sync/agents': request => {
      if (request.method() !== 'PATCH') return { agents: [] }
      const { id, action, unused } = request.postDataJSON()
      box.destroyed.push([id, action, unused])
      const used = box.vms.find(one => one.id === id)?.usedBy
      if (used) return { status: 409, json: { error: `It came into use, so it was left. ${used}` } }
      if (id === 'stuck') return { status: 409, json: { error: 'workshop could not destroy it: the disk is busy.' } }
      box.vms = box.vms.filter(one => one.id !== id)
      // A session starts in another while this one is being destroyed.
      Object.assign(box.vms.find(one => one.id === 'raced'), { usedBy: '1 session is running in it.', because: '' })
      return {}
    },
  } }
}

try {
  for (const [width, theme] of [[1440, 'light'], [390, 'dark']]) {
    const f = fixture()
    const { context, page, errors } = await openWorkspace(browser, { width, height: 1000, theme, touch: width < 1000, routes: f.routes })
    await page.goto(`${base}/account/maintenance`)
    const list = page.getByRole('list', { name: 'MicroVMs' }), box = id => list.getByRole('checkbox', { name: `vm-${id} on workshop`, exact: true })
    await expect(list.getByRole('listitem')).toHaveCount(5)
    await expect(page.getByText('5 microVMs on your machines.', { exact: true })).toBeVisible()
    // Each says what it is, how long unused, and what uses it or why it is still there.
    await expect(list.getByRole('listitem').first()).toContainText('workshop · shut down · billing · last used 9 days ago · 3.0 GiB on disk')
    await expect(list.getByRole('listitem').first()).toContainText('1 session still has a worktree from it.')
    await expect(list.getByRole('listitem').last()).toContainText('1 session is running in it.')
    // Ticked to begin with: what the schedule would take. One in use cannot be ticked, and one with work to bring back is not.
    for (const id of ['old', 'stuck', 'raced']) await expect(box(id)).toBeChecked()
    await expect(box('copied')).not.toBeChecked(); await expect(box('copied')).toBeEnabled()
    await expect(box('busy')).not.toBeChecked(); await expect(box('busy')).toBeDisabled()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await page.screenshot({ path: `${shots}/account-maintenance-${width}-${theme}.png`, fullPage: true })

    // Nothing goes before the person confirms, and Cancel changes nothing.
    await page.getByRole('button', { name: 'Destroy 3 selected…', exact: true }).click()
    const ask = page.getByRole('dialog', { name: 'Destroy 3 microVMs?' })
    await expect(ask).toContainText('isn’t on GitHub is lost, and it cannot be undone.')
    await expect(ask.getByRole('listitem')).toHaveText(['vm-old on workshop · billing', 'vm-stuck on workshop · billing', 'vm-raced on workshop · billing'])
    await page.screenshot({ path: `${shots}/account-maintenance-confirm-${width}-${theme}.png` })
    await ask.getByRole('button', { name: 'Cancel', exact: true }).click()
    expect(f.box.destroyed).toEqual([])

    // One comes into use while the first is being destroyed, so it is left; one refuses. Each says why on its own row.
    await page.getByRole('button', { name: 'Destroy 3 selected…', exact: true }).click()
    await ask.getByRole('button', { name: 'Destroy 3 microVMs', exact: true }).click()
    await expect(page.getByText('Destroyed 1 microVM. 2 could not be destroyed: the reason is beside each.', { exact: true })).toBeVisible()
    expect(f.box.destroyed).toEqual([['old', 'destroy', true], ['stuck', 'destroy', true], ['raced', 'destroy', true]])
    await expect(list.getByRole('listitem')).toHaveCount(4)
    await expect(list.getByRole('listitem').filter({ hasText: 'vm-stuck' })).toContainText('✕ workshop could not destroy it: the disk is busy.')
    await expect(list.getByRole('listitem').filter({ hasText: 'vm-raced' })).toContainText('✕ It came into use, so it was left. 1 session is running in it.')
    await page.screenshot({ path: `${shots}/account-maintenance-after-${width}-${theme}.png`, fullPage: true })

    // The schedule under it: on, what its last run did, and its own settings.
    const plan = page.getByRole('group', { name: 'Clean up microVMs automatically' })
    await expect(plan.getByRole('checkbox', { name: 'Clean up microVMs automatically' })).toBeChecked()
    await expect(plan).toContainText('Last run 2 hr ago: removed 0, 2 to go at the next run.')
    await plan.getByRole('combobox', { name: 'when last used over' }).selectOption('30')
    await expect(page.getByText('Saved.', { exact: true })).toBeVisible()
    await page.getByRole('group', { name: 'Clean up worktrees automatically' }).getByRole('checkbox').check()
    await expect.poll(() => f.box.puts).toEqual([['vms', { minAgeDays: 30 }], ['worktrees', { enabled: true }]])
    expect(errors.filter(line => !line.includes('409'))).toEqual([])
    await context.close()
  }
  // None at all, and only an admin changes the schedule.
  {
    const f = fixture(), member = { id: 2, name: 'Ada', email: 'ada@example.test', role: 'user' }; f.box.vms = []
    const { context, page } = await openWorkspace(browser, { width: 1024, status: { user: member }, routes: { ...f.routes, '/api/v2/profile': { user: member, sessionCount: 1, accounts: true, profile: { theme: 'light', timezone: 'Europe/London', dateFormat: '', shelfView: 'list', cardsExpanded: false, hostedPrefix: 'reet-', updatedAt: now } } } })
    await page.goto(`${base}/account/maintenance`)
    await expect(page.getByText('There are no microVMs on your machines.', { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: /^Destroy/ })).toHaveCount(0)
    await expect(page.getByRole('group', { name: 'Clean up microVMs automatically' }).getByRole('checkbox')).toBeDisabled()
    await expect(page.getByText('Only an owner or admin can change the schedule.', { exact: true })).toBeVisible()
    await context.close()
  }
  // A sign-in that ends while the page is open leads to the sign-in screen, not to a button that does nothing.
  {
    const f = fixture(), out = { status: 401, json: { error: 'Sign in again.' } }
    const { context, page } = await openWorkspace(browser, { width: 1024, routes: { ...f.routes, '/api/v2/maintenance/worktrees': () => out } })
    await page.goto(`${base}/account/maintenance`)
    await page.getByRole('group', { name: 'Clean up worktrees automatically' }).getByRole('checkbox').click()
    await expect(page.getByRole('heading', { name: /Sign in/ })).toBeVisible()
    await context.close()
  }
  console.log('account-maintenance: ok')
} finally { await browser.close() }

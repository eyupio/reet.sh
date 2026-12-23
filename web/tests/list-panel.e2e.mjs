// Machines and Skills are each a list with the opened row's detail beside it (under the row on a narrower screen). Both
// remember how the person likes to look at the list, put it in the address, act on several rows at once and answer the
// keyboard.
import { chromium, expect } from '@playwright/test'
import { active, openWorkspace, skillRow, skillsPageOf, terminalMachine } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const now = Date.now()
const hosts = ['alder', 'birch', 'cedar', 'damson']
const scope = host => ({ id: `${host}-agents`, host, agent: 'agents', name: host, skills: [], skillCount: 0, complete: true, scannedAt: now, lastSeen: now, os: 'linux', arch: 'amd64', version: '1.0.0' })
const agentOf = (host, over = {}) => ({ id: `${host}-id`, host, version: '1.0.0', commit: 'a'.repeat(40), lastSeen: now, paused: false, autoUpdate: false, ...over })
const fleet = agents => ({ machines: hosts.map(host => ({ host, groups: [scope(host)], skillCount: 0 })), environments: hosts.map(scope), agents, targets: [], jobs: [], runs: [], updateJobs: [] })
const names = page => page.locator('[data-row]').allTextContents()
const search = page => new URL(page.url()).search
const row = (page, name) => page.locator('[data-row]').filter({ hasText: new RegExp(`^${name}$`) })
const region = (page, name) => page.getByRole('region', { name: `${name}, details` })

async function machinesPage(options = {}) {
  let agents = [agentOf('alder'), agentOf('birch', { paused: true }), agentOf('cedar', { autoUpdate: true }), agentOf('damson', { locked: true, lockedAt: Math.floor(now / 1000) - 600 })]
  const posts = []
  const f = await openWorkspace(browser, {
    width: 1440, terminalStatus: active, terminalMachines: hosts.map(host => terminalMachine(`${host}-id`, host, true)), ...options,
    routes: {
      '/api/v2/sync': () => fleet(agents),
      '/api/v2/sync/skills': { active: 0, work: {}, activity: [], machines: agents.map(a => ({ agentId: a.id, host: a.host, state: a.paused ? 'paused' : 'ok', waiting: [], failed: [] })) },
      '/api/v2/sync/agents': request => {
        const body = request.postDataJSON()
        posts.push(body)
        if (body.id === options.refuses) return { status: 409, json: { error: 'It changed meanwhile' } }
        agents = agents.map(a => a.id !== body.id ? a : { ...a, ...(body.action === 'pause' ? { paused: true } : body.action === 'resume' ? { paused: false } : { autoUpdate: body.action === 'auto-update-on' }) })
        return fleet(agents)
      },
    },
  })
  return { ...f, posts }
}
async function skillsPage(options = {}) {
  const rows = [
    skillRow('apples', { tags: [{ id: 1, name: 'fruit' }], lists: [{ id: 7, name: 'Daily kit' }] }),
    skillRow('bread', { liked: true, originKind: 'written', origin: '', yours: true }),
    skillRow('cherries', { tags: [{ id: 1, name: 'fruit' }, { id: 2, name: 'red' }] }),
  ]
  const posts = []
  const f = await openWorkspace(browser, {
    width: 1440, ...options,
    routes: {
      '/api/v2/skills': request => skillsPageOf(rows, new URL(request.url()).searchParams.get('status') || 'active'),
      '/api/v2/lists': { lists: [{ id: 7, name: 'Daily kit', skills: [] }, { id: 8, name: 'Pantry', skills: [] }] },
      '/api/v2/lists/8/skills/bulk': request => {
        const ids = request.postDataJSON().inputs.map(input => input.id)
        posts.push(ids)
        return { results: ids.map((id, i) => i === 1 ? { ok: false, id, message: 'It is private' } : { ok: true, id }) }
      },
    },
  })
  return { ...f, posts, rows }
}

try {
  // The detail sits beside the list on a wide screen and under its row on a narrower one.
  if (run('panel')) {
    // On a phone the floating launcher rests between the rows, wherever the page is scrolled: never over a filter or a row's button.
    for (const width of [390, 320]) {
      const { page, context } = await machinesPage({ width, height: 700, touch: true })
      await page.goto(`${base}/machines`)
      await expect(page.locator('.gaffer-launcher')).toBeVisible()
      // The rows and what their skills are doing arrive after the launcher, which moves in the frames that follow them.
      await expect(page.getByRole('button', { name: /^In sync/ })).toBeVisible()
      for (let y = 0; y <= 600; y += 60) {
        const hidden = await page.evaluate(async y => {
          scrollTo(0, y)
          await new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)))
          const helper = document.querySelector('.gaffer-launcher').getBoundingClientRect()
          return [...document.querySelectorAll('.fleet-tools button, article button:not(.name), article a.btn, article summary')].filter(el => {
            const r = el.getBoundingClientRect()
            return r.width && el.checkVisibility() && r.left < helper.right && r.right > helper.left && r.top < helper.bottom && r.bottom > helper.top
          }).map(el => el.getAttribute('aria-label') || el.textContent.trim())
        }, y)
        expect(hidden, `covered at ${width} px, scrolled ${y}`).toEqual([])
      }
      await context.close()
    }
    for (const [width, touch] of [[1440, false], [1200, false], [1100, false], [390, true]]) {
      const beside = width >= 1200
      {
        const { page, context, errors } = await machinesPage({ width, touch })
        await page.goto(`${base}/machines`)
        // A wide screen shows the first machine without being asked; a narrow one starts with the list alone.
        await expect(page.locator('.split-detail')).toHaveCount(beside ? 1 : 0)
        await row(page, 'birch').click()
        const [panel, line] = [await region(page, 'birch').boundingBox(), await page.getByRole('article', { name: 'birch' }).locator('.machine-head').boundingBox()]
        if (beside) expect(panel.x, `machine panel at ${width}`).toBeGreaterThanOrEqual(line.x + line.width)
        else expect(panel.y, `machine detail at ${width}`).toBeGreaterThanOrEqual(line.y + line.height - 1)
        // Pressing it again shuts it only where it takes the list's room.
        await row(page, 'birch').click()
        await expect(page.locator('.split-detail')).toHaveCount(beside ? 1 : 0)
        if (beside) {
          await page.getByRole('button', { name: 'Close birch' }).click()
          await expect(page.locator('.split-detail')).toHaveCount(0)
          await expect(row(page, 'birch')).toBeFocused()
          // Closed stays closed on the next visit.
          await page.goto(`${base}/machines`)
          await expect(row(page, 'birch')).toBeVisible()
          await expect(page.locator('.split-detail')).toHaveCount(0)
        }
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `machines width at ${width}`).toBe(true)
        expect(errors).toEqual([])
        await context.close()
      }
      {
        const { page, context, errors } = await skillsPage({ width, touch })
        await page.goto(`${base}/skills`)
        await row(page, 'cherries').click()
        const [panel, line] = [await region(page, 'cherries').boundingBox(), await page.locator('[data-skill="item-cherries"] .line').boundingBox()]
        if (beside) expect(panel.x, `skill panel at ${width}`).toBeGreaterThanOrEqual(line.x + line.width)
        else expect(panel.y, `skill detail at ${width}`).toBeGreaterThanOrEqual(line.y + line.height - 1)
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `skills width at ${width}`).toBe(true)
        expect(errors).toEqual([])
        await context.close()
      }
    }
  }

  // How the list is shown is in the address, and the way somebody likes to see it is there again next time. What they
  // typed in Search is in the address too, but is not remembered.
  if (run('views')) {
    {
      const { page, context, errors } = await machinesPage()
      await page.goto(`${base}/machines`)
      await page.getByRole('button', { name: /^View/ }).click()
      await page.getByRole('radio', { name: 'Name', exact: true }).check()
      await page.getByRole('radio', { name: 'Compact', exact: true }).check()
      await page.keyboard.press('Escape')
      await page.getByLabel('Search machines').fill('a')
      await expect.poll(() => search(page)).toBe('?q=a&sort=name&rows=compact')
      await page.goto(`${base}/machines`)
      await expect.poll(() => names(page)).toEqual(['alder', 'birch', 'cedar', 'damson'])
      await expect.poll(() => search(page)).toBe('?sort=name&rows=compact')
      await expect(page.getByLabel('Search machines')).toHaveValue('')
      // An address somebody shared wins over what is remembered here, and does not take its place.
      await page.goto(`${base}/machines?q=ced&sort=seen`)
      await expect.poll(() => names(page)).toEqual(['cedar'])
      await expect.poll(() => search(page)).toBe('?q=ced&sort=seen')
      await page.goto(`${base}/machines`)
      await expect.poll(() => search(page)).toBe('?sort=name&rows=compact')
      expect(errors).toEqual([])
      await context.close()
    }
    {
      const { page, context, errors } = await skillsPage()
      await page.goto(`${base}/skills`)
      await page.getByRole('button', { name: /^View/ }).click()
      await page.getByRole('group', { name: 'Group by' }).getByRole('radio', { name: 'Tag' }).check()
      await page.keyboard.press('Escape')
      // A skill with two tags is under both; one with none comes last.
      await expect(page.locator('h2.group')).toHaveText([/^fruit/, /^red/, /^No tag/])
      expect(await names(page)).toEqual(['apples', 'cherries', 'cherries', 'bread'])
      await page.goto(`${base}/skills`)
      await expect(page.locator('h2.group')).toHaveCount(3)
      await expect.poll(() => search(page)).toBe('?group=tag')
      // Two people with the same address see the same list.
      await page.goto(`${base}/skills?group=none&tag=red`)
      await expect.poll(() => names(page)).toEqual(['cherries'])
      await page.getByRole('button', { name: 'Stop filtering by Tag: red' }).click()
      await expect.poll(() => names(page)).toEqual(['apples', 'bread', 'cherries'])
      expect(errors).toEqual([])
      await context.close()
    }
  }

  // Several machines at once: each through its own call. A locked one is left out, one that refuses is named with why.
  if (run('bulk machines')) {
    const { page, context, posts, errors } = await machinesPage({ refuses: 'cedar-id' })
    await page.goto(`${base}/machines?sort=name&panel=closed`)
    await page.getByRole('button', { name: 'Select', exact: true }).click()
    await page.getByLabel(/^Select all/).check()
    const bar = page.getByRole('toolbar', { name: 'Selected machines' })
    await expect(bar).toContainText('4 selected')
    await expect(bar.getByRole('button', { name: 'Update reet' })).toBeDisabled()
    await expect(bar.getByRole('button', { name: 'Resume sync' })).toBeEnabled()
    await bar.getByRole('button', { name: 'Pause sync' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Sync paused on alder. Not changed: cedar: It changed meanwhile. Left out 1 that is locked or not enrolled.' })).toBeVisible()
    expect(posts).toEqual([{ id: 'alder-id', action: 'pause' }, { id: 'cedar-id', action: 'pause' }])
    await expect(bar).toHaveCount(0)
    // Only the machines not already updating themselves are asked.
    await page.getByRole('button', { name: 'Select', exact: true }).click()
    await page.getByLabel(/^Select all/).check()
    await bar.getByRole('button', { name: 'Turn on automatic updates' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Automatic updates are on for 2 machines.' })).toBeVisible()
    expect(posts.slice(2)).toEqual([{ id: 'alder-id', action: 'auto-update-on' }, { id: 'birch-id', action: 'auto-update-on' }])
    expect(errors.filter(e => !e.includes('409'))).toEqual([])
    await context.close()
  }

  // Several skills onto a list in one go, and what the list would not take is named.
  if (run('bulk list')) {
    const { page, context, posts, rows, errors } = await skillsPage()
    await page.goto(`${base}/skills`)
    await page.getByRole('button', { name: 'Select', exact: true }).click()
    await page.getByLabel(/^Select all/).check()
    const bar = page.getByRole('toolbar', { name: 'Selected skills' })
    await bar.getByRole('button', { name: 'Add to list' }).click()
    const pick = page.getByLabel('List for the selected skills')
    await expect(pick).toBeFocused()
    // Escape goes back a step, to the button that opened it.
    await page.keyboard.press('Escape')
    await expect(bar.getByRole('button', { name: 'Add to list' })).toBeFocused()
    await bar.getByRole('button', { name: 'Add to list' }).click()
    await pick.selectOption({ label: 'Pantry' })
    await page.getByRole('button', { name: 'Add to list' }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Sorted. Added 2 skills to Pantry. Not added: bread: It is private.' })).toBeVisible()
    expect(posts).toEqual([rows.map(r => r.shelfId)])
    await row(page, 'apples').click()
    await expect(region(page, 'apples').getByRole('list', { name: 'Lists with apples' }).getByRole('listitem')).toHaveText(['Daily kit', 'Pantry'])
    expect(errors).toEqual([])
    await context.close()
  }

  // `/` finds, the arrows move, Enter opens and Escape shuts, with focus where it was.
  if (run('keys')) {
    for (const [path, make, list] of [['/machines?sort=name&panel=closed', machinesPage, ['alder', 'birch', 'cedar']], ['/skills', skillsPage, ['apples', 'bread', 'cherries']]]) {
      const { page, context, errors } = await make()
      await page.goto(`${base}${path}`)
      await expect(row(page, list[0])).toBeVisible()
      await page.keyboard.press('/')
      await expect(page.locator('main input[type="search"]').first()).toBeFocused()
      // The page's own search, not Jump.
      await expect(page.getByRole('dialog')).toHaveCount(0)
      await page.keyboard.press('ArrowDown')
      await expect(row(page, list[0])).toBeFocused()
      await page.keyboard.press('ArrowDown')
      await expect(row(page, list[1])).toBeFocused()
      await page.keyboard.press('Enter')
      await expect(region(page, list[1])).toBeVisible()
      // With a panel open the arrows take it along.
      await page.keyboard.press('ArrowDown')
      await expect(region(page, list[2])).toBeVisible()
      await expect(row(page, list[2])).toBeFocused()
      await page.keyboard.press('Escape')
      await expect(page.locator('.split-detail')).toHaveCount(0)
      await expect(row(page, list[2])).toBeFocused()
      expect(errors).toEqual([])
      await context.close()
    }
  }
} finally {
  await browser.close()
}
console.log('Machines and Skills: the panel beside or under its row, remembered views, several at once and the keyboard.')

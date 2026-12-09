import { chromium, expect } from '@playwright/test'
import { openWorkspace } from './helpers/workspace.mjs'

// A stage of a running Factory pipeline opens from the stages line, on a desktop and in the phone's bottom sheet,
// and its effort can be changed. The server is a fixture: it records the change and answers with the outcome.
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })

const now = Date.now(), pid = 'a'.repeat(32), oid = 'e'.repeat(32)
const provider = { id: pid, revision: 1, name: 'Workshop Gaffer', kind: 'openai_compatible', baseUrl: 'https://example.test/v1', model: 'gaffer-model', enabled: true, isDefault: true, localOnly: false, allowSessions: true, allowCode: true, hasKey: true, createdAt: now, updatedAt: now }
const stage = (kind, tool, model, state, extra = {}) => ({ kind, tool, model, state, requestId: 'r', ...extra })
const stages = () => [stage('plan', 'claude', 'opus', 'done', { summary: 'Handed over.' }), stage('design', 'claude', 'opus', 'running'), stage('code', 'codex', '', 'pending'), stage('review', 'claude', 'sonnet', 'pending')]
const order = ['plan', 'design', 'code', 'review', 'test', 'pr', 'babysit', 'merge']
const outcome = () => ({ id: oid, revision: 3, objective: 'Change a stage of a running pipeline.', state: 'settled', note: '', agentId: 'a1', projectId: 'p1', projectName: 'billing', dir: '/work/billing', tool: 'claude', providerId: pid, maxReviews: 12, hours: 24, createdAt: now - 3600000, updatedAt: now, sessions: [{ key: 'a', title: 'Stage edit', prompt: 'p', state: 'following', note: 'The design stage is under way.', sessionId: 's1', conversationId: '1'.repeat(32), updatedAt: now, stage: 1, stages: stages() }] })
const machines = [{ agentId: 'a1', host: 'workshop', ready: true, capabilities: { agentAccounts: true, launch: true, acp: true, acpLiveControls: true, acpStartOptions: true, acpAgents: [{ tool: 'claude', adapter: 'claude-agent-acp', state: 'available', options: [{ id: 'effort', category: 'thought_level', values: ['default', 'low', 'high'] }] }] } }]

async function run(width, touch, theme = 'light') {
  const record = outcome()
  const box = { changes: [], added: [], removed: [], retries: [] }
  const stagePath = `/api/v2/gaffer/outcomes/${oid}/sessions/a/stages`
  const change = request => {
    const input = request.postDataJSON()
    box.changes.push(input)
    record.revision++
    record.sessions[0].stages[3].effort = input.worker.effort
    return record
  }
  const routes = {
    '/api/v2/gaffer/outcomes': { outcomes: [record] },
    '/api/v2/gaffer/crew': { crew: { light: {}, standard: {}, heavy: {} }, saved: false, tiers: ['light', 'standard', 'heavy'], defaults: {} },
    '/api/v2/gaffer/providers': { providers: [provider], presets: [], available: true, canUseLocal: true, maxProviders: 12 },
    '/api/v2/folder-projects': { projects: [], savedWaiting: 0 },
    [stagePath]: request => {
      const input = request.postDataJSON()
      box.added.push(input)
      const at = record.sessions[0].stages.findIndex(row => order.indexOf(row.kind) > order.indexOf(input.kind))
      record.sessions[0].stages.splice(at < 0 ? record.sessions[0].stages.length : at, 0, stage(input.kind, input.worker.tool, input.worker.model, 'pending', { effort: input.worker.effort }))
      record.revision++
      return record
    },
    [`${stagePath}/1`]: request => {
      const input = request.postDataJSON()
      box.changes.push(input)
      record.revision++
      record.sessions[0].stages[1].effort = input.worker.effort
      return record
    },
    [`${stagePath}/2`]: request => {
      box.removed.push(request.postDataJSON())
      record.sessions[0].stages.splice(2, 1)
      record.revision++
      return record
    },
    [`${stagePath}/3`]: request => request.method() === 'DELETE'
      ? (box.removed.push(request.postDataJSON()), record.sessions[0].stages.splice(3, 1), record.revision++, record)
      : change(request),
    [`/api/v2/gaffer/outcomes/${oid}/sessions/a/retry`]: request => {
      box.retries.push(request.postDataJSON())
      record.revision++
      return record
    },
  }
  const w = await openWorkspace(browser, { width, height: width < 500 ? 844 : 1100, theme, touch, terminalMachines: machines, routes })
  try {
    const page = w.page
    await page.goto(base + '/factory')
    await page.getByRole('button', { name: /^Working ·/ }).click()
    await expect(page.getByRole('heading', { name: 'Stage edit', exact: true })).toBeVisible()
    if (width < 1000) {
      await page.getByRole('button', { name: /Details and other actions for Stage edit/ }).click()
      await page.getByRole('list', { name: 'Choose a stage of Stage edit' }).getByRole('button', { name: /Review/ }).click()
    } else {
      // On the desktop the list's own stages line opens the panel, without opening the detail first.
      await page.locator('.item.compact').getByRole('button', { name: /Review/ }).click()
    }
    const panel = page.getByRole('dialog', { name: 'Review' })
    await expect(panel).toBeVisible()
    await expect(panel).toContainText('Agent')
    await expect(panel).toContainText('Tier')
    await panel.getByLabel('Effort').selectOption('high')
    const saved = page.waitForResponse(r => r.url().endsWith('/sessions/a/stages/3') && r.request().method() === 'POST')
    await panel.getByRole('button', { name: 'Save change' }).click()
    await saved
    await expect(panel.getByRole('status')).toContainText('Saved')
    expect(box.changes).toHaveLength(1)
    expect(box.changes[0]).toMatchObject({ revision: 3, worker: { tool: 'claude', model: 'sonnet', effort: 'high' } })
    // Escape closes it, returning the person to the stages line.
    await page.keyboard.press('Escape')
    await expect(panel).toHaveCount(0)

    // A stage that has not started can be removed from the panel, and a missing stage added in pipeline order.
    const openStage = async name => {
      if (width < 1000) await page.getByRole('list', { name: 'Choose a stage of Stage edit' }).getByRole('button', { name }).click()
      else await page.locator('.item.compact').getByRole('button', { name }).click()
      return page.getByRole('dialog')
    }
    const removing = await openStage(/Review/)
    const removed = page.waitForResponse(r => r.url().endsWith('/sessions/a/stages/3') && r.request().method() === 'DELETE')
    await removing.getByRole('button', { name: 'Remove this stage' }).click()
    await removed
    await expect(removing.getByRole('status')).toContainText('Removed the stage.')
    expect(box.removed).toEqual([{ revision: 4 }])
    await expect(removing.getByRole('heading', { name: 'Code', exact: true })).toBeVisible()
    const adding = page.waitForResponse(r => r.url().endsWith('/sessions/a/stages') && r.request().method() === 'POST')
    await removing.getByRole('button', { name: 'Add Test' }).click()
    await adding
    await expect(removing.getByRole('status')).toContainText('Added the Test stage in pipeline order.')
    expect(box.added).toHaveLength(1)
    expect(box.added[0]).toMatchObject({ revision: 5, kind: 'test', worker: { tool: 'codex' } })
    await page.keyboard.press('Escape')
    await expect(removing).toHaveCount(0)

    // On a desktop the stage panel is drawn in place, in the pipeline detail. Escape closes the panel and leaves the
    // detail; a save is followed by a restart that carries the new revision, not the one the page was read at.
    if (width >= 1000) {
      await page.locator('.item.compact').getByRole('button', { name: /^Running: Stage edit/ }).click()
      const detail = page.getByRole('region', { name: 'Stage edit', exact: true })
      const list = detail.getByRole('list', { name: 'Choose a stage of Stage edit' })
      await list.getByRole('button', { name: /Design/ }).click()
      const inline = page.locator('.inline-panel')
      await expect(inline).toBeVisible()
      await expect(inline).toContainText('This stage is in hand')
      await page.keyboard.press('Escape')
      await expect(page.locator('.inline-panel')).toHaveCount(0)
      await expect(detail).toBeVisible()

      await list.getByRole('button', { name: /Design/ }).click()
      const again = page.locator('.inline-panel')
      await expect(again).toBeVisible()
      // Opening the panel brings it into the pane, above the foot, rather than leaving it below the fold.
      await expect.poll(async () => {
        const pane = await page.locator('.pane').boundingBox()
        const box = await again.boundingBox()
        return box.y >= pane.y - 1 && box.y < pane.y + pane.height
      }).toBe(true)
      await again.getByLabel('Effort').selectOption('high')
      const savedInHand = page.waitForResponse(r => r.url().endsWith('/sessions/a/stages/1') && r.request().method() === 'POST')
      await again.getByRole('button', { name: 'Save change' }).click()
      await savedInHand
      await expect(again.getByRole('status')).toContainText('Saved. It applies when this stage next starts.')
      const fresh = record.revision
      const restarted = page.waitForResponse(r => r.url().endsWith('/sessions/a/retry') && r.request().method() === 'POST')
      await again.getByRole('button', { name: 'Restart this stage' }).click()
      const confirm = page.getByRole('dialog', { name: 'Run “Stage edit” again in a new session?' })
      await expect(confirm).toBeVisible()
      await confirm.getByRole('button', { name: 'Run again' }).click()
      await restarted
      expect(box.retries).toHaveLength(1)
      expect(box.retries[0]).toMatchObject({ revision: fresh, endSession: 's1' })
    }
  } finally {
    await w.context.close()
  }
}

try {
  for (const [width, touch, theme] of [[1280, false, 'light'], [390, true, 'light'], [390, true, 'dark']]) await run(width, touch, theme)
} finally {
  await browser.close()
}

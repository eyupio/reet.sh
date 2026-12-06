// Admin → System skills: the catalogue and the editor scroll on their own, and Save stays at the
// foot of a long editor instead of sitting below the page fold.
import { chromium, expect } from '@playwright/test'
import { openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name

const adminStatus = {
  version: 'v1.4.2', commit: 'fixture', db: { path: '/data/reet.db', size: 1024 },
  counts: { all: 0, liked: 0, bookmarked: 0, used: 0 }, stages: { use: 0, try: 0, shelf: 0 },
  environments: [], events: [], skillsSh: true, metaLastOK: '', metaLastError: '',
  topics: { lastSynced: '', lastError: '' },
  settings: { refreshEnabled: true, topicsEnabled: true, linkListsEnabled: false, rollupIndividual: true, pruneServerEnvironmentsDays: 0, instanceName: 'Test' },
}
const skill = (id, name, description, stage, disabled = false) => ({ id: `builtin:${id}`, name, description, source: 'builtin', revision: 'e1d56dda87dd3fe5', reason: '', stage, instructions: 'Do the thing.\n\nKeep it focused.', keywords: 'debugging bug failure regression', matchPhrases: '', attribution: '', disabled })
const skills = [
  skill('plan-change', 'Plan the change', 'Trace requirements, callers and dependencies before choosing an approach.', 'plan'),
  skill('design-people', 'Design for people', 'Design accessible interfaces, clear states and responsive user flows.', 'design'),
  skill('unslop', 'Unslop', 'Polish UX and UI: improve an existing interface while preserving its product character, accessibility and working flows.', 'design', true),
  skill('focused', 'Focused implementation', 'Fix the root cause, reuse existing code and avoid unnecessary abstractions.', 'code'),
  skill('review-real', 'Review the real behaviour', 'Review bugs, security, edge cases and missing regression coverage.', 'review'),
  skill('test-break', 'Test what could break', 'Validate behaviour, failure paths and meaningful regression coverage.', 'test'),
  skill('pull-request', 'A reviewable pull request', 'Explain the concrete change, validation and material limitations.', 'pr'),
  skill('babysit', 'Babysit the pull request', 'Watch CI, reviews and conflicts until the pull request is ready to merge.', 'babysit'),
  skill('merge', 'Merge with care', 'Merge once the checks pass and the change is understood.', 'merge'),
  skill('handoff', 'Leave a handoff', 'Record what changed and what comes next so the work survives the session.', 'review'),
]
const routes = {
  '/api/admin/status': adminStatus,
  '/api/v2/admin/system-skills': { skills, defaults: skills.slice(0, 2), version: 1 },
}
const open = options => openWorkspace(browser, { width: 1440, height: 720, routes, ...options })

try {
  if (run('save stays in reach')) {
    const { context, page, errors } = await open()
    await page.goto(`${base}/admin/system-skills`)
    await page.getByRole('button', { name: /Focused implementation/ }).click()
    // Choosing a skill brings the editor to the sticky line, so its foot is on screen without a separate page scroll.
    const save = page.getByRole('button', { name: 'Save skill' })
    await expect(save).toBeInViewport()
    // The form scrolls inside the editor; the actions stay where they are.
    await page.locator('.editor-scroll').evaluate(el => el.scrollTo(0, el.scrollHeight))
    await expect(page.getByText('Disable recommendations for this skill')).toBeInViewport()
    await expect(save).toBeVisible()
    await expect(save).toBeInViewport()
    const editor = await page.locator('.editor').boundingBox()
    expect(editor.y + editor.height, 'the editor fits the viewport').toBeLessThanOrEqual(720)
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('panes scroll alone')) {
    const { context, page, errors } = await open()
    await page.goto(`${base}/admin/system-skills`)
    await page.getByRole('button', { name: /Focused implementation/ }).click()
    const catalogue = page.locator('.catalogue')
    const editorScroll = page.locator('.editor-scroll')
    // The long catalogue overflows its own column instead of the page.
    await catalogue.evaluate(el => el.scrollTo(0, el.scrollHeight))
    await expect.poll(() => catalogue.evaluate(el => el.scrollTop)).toBeGreaterThan(0)
    expect(await editorScroll.evaluate(el => el.scrollTop), 'the editor has not moved').toBe(0)
    const box = await catalogue.boundingBox()
    expect(box.y + box.height, 'the catalogue fits the viewport').toBeLessThanOrEqual(720)
    // And the editor's scroll does not move the catalogue.
    await editorScroll.evaluate(el => el.scrollTo(0, el.scrollHeight))
    await expect.poll(() => editorScroll.evaluate(el => el.scrollTop)).toBeGreaterThan(0)
    expect(await catalogue.evaluate(el => el.scrollTop), 'the catalogue has not moved').toBeGreaterThan(0)
    await expect(page.getByRole('button', { name: 'Save skill' })).toBeInViewport()
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('a custom skill can be deleted')) {
    const sent = []
    const answer = (request) => {
      if (request.method() === 'PUT') { const body = request.postDataJSON(); sent.push(body); return { skills: skills.filter(s => s.id !== body.skill.id), defaults: skills.slice(0, 2), version: 2 } }
      return { skills, defaults: skills.slice(0, 2), version: 1 }
    }
    for (const view of [{ width: 1440, height: 720, theme: 'light' }, { width: 390, height: 844, theme: 'dark', touch: true }]) {
      sent.length = 0
      const { context, page, errors } = await open({ ...view, routes: { ...routes, '/api/v2/admin/system-skills': answer } })
      await page.goto(`${base}/admin/system-skills`)
      await page.getByRole('button', { name: /Plan the change/ }).click()
      await expect(page.getByRole('button', { name: 'Restore repo default' })).toBeVisible()
      await expect(page.getByRole('button', { name: 'Delete skill' })).toHaveCount(0)
      await page.getByRole('button', { name: /Focused implementation/ }).click()
      const del = page.getByRole('button', { name: 'Delete skill' })
      await expect(del).toBeVisible()
      await expect(page.getByRole('button', { name: 'Restore repo default' })).toHaveCount(0)
      if (view.touch) expect((await del.boundingBox()).height, 'a 44 px target').toBeGreaterThanOrEqual(44)
      if (process.env.REET_SHOTS) await page.screenshot({ path: `${process.env.REET_SHOTS}/delete-${view.width}-${view.theme}.png` })
      await del.click()
      await expect(page.getByText('Skill deleted. Work that already chose it keeps its text.')).toBeVisible()
      expect(sent.length).toBe(1)
      expect(sent[0].reset).toBe(true)
      expect(sent[0].skill.id).toBe('builtin:focused')
      await expect(page.getByRole('button', { name: /Focused implementation/ })).toHaveCount(0)
      expect(errors).toEqual([])
      await context.close()
    }
  }
} finally {
  await browser.close()
}

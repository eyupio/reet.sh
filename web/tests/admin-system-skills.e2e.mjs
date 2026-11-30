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
// Bring the two panes to the top of the viewport, where they stick and scroll on their own.
const pin = page => page.evaluate(() => window.scrollTo(0, (document.querySelector('.layout')?.getBoundingClientRect().top ?? 0) + window.scrollY - 8))

try {
  if (run('save stays in reach')) {
    const { context, page, errors } = await open()
    await page.goto(`${base}/admin/system-skills`)
    await page.getByRole('button', { name: /Focused implementation/ }).click()
    await pin(page)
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
    await pin(page)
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
} finally {
  await browser.close()
}

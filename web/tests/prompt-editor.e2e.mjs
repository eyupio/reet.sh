import { chromium, expect } from '@playwright/test'
import { openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const now = Date.now()
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
try {
  const saved = []
  const prompts = request => {
    if (request.method() === 'PATCH') {
      const body = request.postDataJSON()
      saved.push(body)
      return { ...body, id: 'prompt-review', revision: 2, createdAt: now, updatedAt: now }
    }
    return { prompts: [{ id: 'prompt-review', title: 'Code review', description: '', body: 'Review the change.', category: 'Quality', tool: 'claude', model: 'opus', effort: 'high', revision: 1, createdAt: now, updatedAt: now }] }
  }
  const { context, page, errors } = await openWorkspace(browser, {
    width: 1360,
    routes: {
      '/api/v2/terminal/prompts': prompts,
      '/api/v2/terminal/prompts/prompt-review': prompts,
      '/api/v2/models': request => {
        const tool = new URL(request.url()).searchParams.get('tool')
        return { machines: tool === 'claude' ? [] : [{ agentId: 'machine-1', host: 'studio', state: 'listed', models: [{ id: 'openai/gpt-5', provider: 'openai' }], more: false, source: 'opencode models', version: '', fetchedAt: now, checkedAt: now, reason: '', sentence: '' }] }
      },
    },
  })
  await page.goto(`${base}/prompts`)
  await expect(page.getByRole('heading', { name: 'Prompts', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Edit' }).click()
  const dialog = page.getByRole('dialog', { name: 'Code review' })
  const model = dialog.getByRole('combobox', { name: 'Model' })
  const effort = dialog.getByRole('combobox', { name: 'Effort' })
  await expect(model).toHaveValue('opus')
  await expect(effort).toHaveValue('high')
  const modelOptions = await model.locator('option').allTextContents()
  expect(modelOptions).toEqual(['Agent default', 'sonnet', 'opus', 'haiku', 'fable'])
  expect(await effort.locator('option').allTextContents()).toEqual(['Agent default', 'low', 'medium', 'high', 'xhigh', 'max'])
  await dialog.getByRole('combobox', { name: 'Agent' }).selectOption('opencode')
  await expect.poll(() => model.locator('option').allTextContents()).toEqual(['Agent default', 'opus', 'openai/gpt-5'])
  await dialog.getByRole('combobox', { name: 'Agent' }).selectOption('claude')
  await model.selectOption('sonnet')
  await effort.selectOption('max')
  await dialog.getByRole('button', { name: 'Save changes' }).click()
  await expect(dialog).toHaveCount(0)
  expect(saved.at(-1)).toMatchObject({ tool: 'claude', model: 'sonnet', effort: 'max' })

  await page.getByRole('button', { name: 'New prompt' }).click()
  const blank = page.getByRole('dialog', { name: 'Untitled prompt' })
  await blank.getByRole('combobox', { name: 'Agent' }).selectOption('opencode')
  const blankModel = blank.getByRole('combobox', { name: 'Model' })
  await expect.poll(() => blankModel.locator('option').allTextContents()).toEqual(['Agent default', 'openai/gpt-5'])
  expect(await blank.getByRole('combobox', { name: 'Effort' }).locator('option').allTextContents()).toEqual(['Agent default'])
  expect(errors).toEqual([])
  await context.close()
} finally {
  await browser.close()
}
console.log('Prompt editor model and effort dropdowns: passed.')

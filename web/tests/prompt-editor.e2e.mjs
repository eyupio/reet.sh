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
        return { machines: [{ agentId: 'machine-1', host: 'studio', state: 'listed', models: tool === 'claude' ? [{ id: 'sonnet', provider: '', name: 'Claude Sonnet' }, { id: 'haiku', provider: '', efforts: [] }] : [{ id: 'openai/gpt-5', provider: 'openai', efforts: ['low', 'high'] }], more: false, source: 'opencode models', version: '', fetchedAt: now, checkedAt: now, reason: '', sentence: '' }] }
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
  await expect.poll(() => model.locator('option').allTextContents()).toEqual(['Agent’s default model', 'Claude Sonnet (sonnet)', 'haiku', 'opus (not on your machines)', 'Other…'])
  expect(await effort.locator('option').allTextContents()).toEqual(['Agent default', 'Low', 'Medium', 'High', 'Extra high', 'Max'])
  await dialog.getByRole('combobox', { name: 'Agent' }).selectOption('opencode')
  // The old agent's model and effort mean nothing to the new one.
  await expect.poll(() => model.locator('option').allTextContents()).toEqual(['Agent’s default model', 'openai/gpt-5', 'Other…'])
  await expect(model).toHaveValue('')
  await expect(effort).toHaveValue('')
  await dialog.getByRole('combobox', { name: 'Agent' }).selectOption('claude')
  await model.selectOption('sonnet')
  await effort.selectOption('high')
  // A model that takes no effort drops the level chosen for the one before.
  await model.selectOption('haiku')
  expect(await effort.locator('option').allTextContents()).toEqual(['Agent default'])
  await expect(effort).toHaveValue('')
  await model.selectOption('sonnet')
  await effort.selectOption('max')
  await dialog.getByRole('button', { name: 'Save changes' }).click()
  await expect(dialog).toHaveCount(0)
  expect(saved.at(-1)).toMatchObject({ tool: 'claude', model: 'sonnet', effort: 'max' })

  await page.getByRole('button', { name: 'New prompt' }).click()
  const blank = page.getByRole('dialog', { name: 'Untitled prompt' })
  await blank.getByRole('combobox', { name: 'Agent' }).selectOption('opencode')
  const blankModel = blank.getByRole('combobox', { name: 'Model' })
  await expect.poll(() => blankModel.locator('option').allTextContents()).toEqual(['Agent’s default model', 'openai/gpt-5', 'Other…'])
  // OpenCode takes an effort in its chat, and its model says which levels.
  const blankEffort = blank.getByRole('combobox', { name: 'Effort' })
  expect(await blankEffort.locator('option').allTextContents()).toEqual(['Agent default', 'Low', 'Medium', 'High'])
  await blankModel.selectOption('openai/gpt-5')
  expect(await blankEffort.locator('option').allTextContents()).toEqual(['Agent default', 'Low', 'High'])
  // A typed name is checked as it is typed, and Other… closes when the agent changes.
  await blankModel.selectOption({ label: 'Other…' })
  await blank.getByRole('textbox', { name: 'Model name' }).fill('not a model')
  await expect(blank.getByRole('alert').filter({ hasText: 'isn\'t one reet can pass on' })).toBeVisible()
  await blank.getByRole('combobox', { name: 'Agent' }).selectOption('claude')
  await expect(blank.getByRole('textbox', { name: 'Model name' })).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()

  // Cline's models are the saved billing source's; on a phone Escape closes the list, not the prompt being written.
  const entry = (id, name, source) => ({ id, provider: '', name, efforts: ['low'], sources: [source] })
  const phone = await openWorkspace(browser, { width: 390, height: 844, touch: true, routes: {
    '/api/v2/terminal/prompts': { prompts: [] },
    '/api/v2/profile': { user: { id: 1, name: 'Sam', role: 'owner' }, sessionCount: 1, accounts: true, profile: { theme: 'light', timezone: '', dateFormat: 'locale', shelfView: 'list', cardsExpanded: false, hostedPrefix: 'reet-', updatedAt: 1, defaultClineSource: 'cline-pass' } },
    '/api/v2/models': { machines: [{ agentId: 'machine-1', host: 'studio', state: 'listed', models: [entry('deepseek/v4', 'DeepSeek V4', 'cline'), entry('cline-pass/v4', 'DeepSeek V4', 'cline-pass'), entry('cline-pass/v4-mini', 'DeepSeek V4 Mini', 'cline-pass')], more: false, source: 'cline', version: '', fetchedAt: now, checkedAt: now, reason: '', sentence: '' }] },
  } })
  await phone.page.goto(`${base}/prompts`)
  await phone.page.getByRole('button', { name: 'New prompt' }).click()
  const draft = phone.page.getByRole('dialog', { name: 'Untitled prompt' })
  await draft.getByRole('combobox', { name: 'Agent' }).selectOption('cline')
  const clineModel = draft.getByRole('combobox', { name: 'Model' })
  await expect.poll(() => clineModel.locator('option').allTextContents()).toEqual(['Agent’s default model', 'DeepSeek V4 (cline-pass/v4)', 'DeepSeek V4 Mini (cline-pass/v4-mini)', 'Other…'])
  await clineModel.click()
  await expect(phone.page.getByRole('listbox')).toBeVisible()
  await phone.page.keyboard.press('Escape')
  await expect(phone.page.getByRole('listbox')).toHaveCount(0)
  await expect(phone.page.getByRole('dialog', { name: 'Discard this prompt?' })).toHaveCount(0)
  await expect(draft).toBeVisible()
  expect(phone.errors).toEqual([])
  await phone.context.close()
} finally {
  await browser.close()
}
console.log('Prompt editor model and effort dropdowns: passed.')

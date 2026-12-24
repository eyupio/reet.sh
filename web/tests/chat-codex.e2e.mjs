// A Codex chat, offered only where a machine reports the reviewed adapter as available: the dialog's copy and create body (no
// OpenCode plugin trust), the session screen's wording, and the approvals-mode control that says what each mode means for the person.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace } from './helpers/workspace.mjs'
import { serveStarts } from './helpers/starts.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const A = 'connector-laptop000000001', S = 'session-codex00000000000001', SITE = '/home/dev/work/site'
const now = Date.now()
const session = { id: S, agentId: A, title: 'Codex · site', state: 'running', createdAt: now, updatedAt: now, exitCode: null, tool: 'codex', model: '', effort: '', yolo: false, projectId: null, dir: SITE, structured: true, agentMode: 'read-only' }
const codexChat = { tool: 'codex', adapter: 'codex-acp', state: 'available', minimumVersion: '2.6.0', approval: true, modes: ['read-only', 'workspace-write', 'agent'] }
const machine = { agentId: A, host: 'dev-laptop', ready: true, serverEnabled: true, capabilities: { protocolVersion: 1, terminalControl: true, os: 'linux', osUser: 'dev', terminalEnabled: true, healthEnabled: true, readiness: 'ready', launch: true, agentsV2: true, models: true, acp: true, acpApproval: true, acpAgentMode: true, tools: ['codex'], acpAgents: [codexChat] } }

const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const { context, page, state, errors } = await openWorkspace(browser, {
  width: 1360, height: 900, touch: false, terminalStatus: active, terminalMachines: [machine],
  routes: {
    '/api/v2/folder-projects': { projects: [], savedWaiting: 0 },
    [`/api/v2/machines/${A}/models`]: () => {
      state.modelReads = (state.modelReads ?? 0) + 1
      const answer = { tool: 'codex', state: 'listed', models: [{ id: state.deferModels ? 'codex/old-model' : 'codex/test-model' }], more: false, source: '', version: '', fetchedAt: now, checkedAt: now, reason: '', sentence: '' }
      if (state.deferModels) { state.deferModels = false; return new Promise(resolve => { state.releaseModels = () => resolve(answer) }) }
      return answer
    },
    '/api/v2/profile/model-favourites': { version: 1, favourites: [] },
    [`/api/v2/terminal/sessions/${S}/chat/agent-mode`]: req => {
      state.modeBodies = [...(state.modeBodies ?? []), req.postDataJSON()]
      if (state.modeRefuse) return { status: 409, json: { error: 'The agent did not confirm the new mode. Check which mode the chat is in before you send anything else.' } }
      return { mode: req.postDataJSON().mode }
    },
  },
})
// Its machine is there, so a start has its session at once.
const server = await serveStarts(page, { session, machines: [machine], onpost: () => ({ state: 'started', session: { id: S, agentId: A, title: session.title } }) })
await page.addInitScript(() => {
  class FakeEventSource {
    constructor(url) { this.url = url; this.listeners = {}; this.closed = false; window.__chatStream = this; setTimeout(() => this.onopen?.({}), 0) }
    addEventListener(type, fn) { (this.listeners[type] ??= []).push(fn) }
    close() { this.closed = true }
    emit(type, data) { for (const fn of this.listeners[type] ?? []) fn({ data: JSON.stringify(data) }) }
  }
  window.EventSource = FakeEventSource
})
try {
  // Where the machine has not opted in (Codex only unverified), the dialog offers no Gaffer for Codex.
  machine.capabilities.acpAgents = [{ ...codexChat, state: 'unverified', modes: undefined }]
  await page.goto(`${base}/sessions?agent=${A}`)
  await page.getByRole('button', { name: 'Start a new session', exact: true }).first().click()
  await page.getByRole('region', { name: 'New session', exact: true }).getByRole('button', { name: 'Agent session', exact: true }).click()
  const dark = page.getByRole('region', { name: 'Start an agent', exact: true })
  await dark.getByRole('combobox', { name: 'Agent', exact: true }).selectOption({ label: 'Codex' })
  await expect(dark.getByRole('combobox', { name: 'Session', exact: true })).toHaveCount(0)
  await dark.getByRole('button', { name: '← Back', exact: true }).click()

  // A machine whose reet predates the 2.x modes lists no workspace-write and may run the 1.x adapter, where read-only edits the workspace without
  // asking, so the dialog promises only an ask before Codex leaves its sandbox.
  machine.capabilities.acpAgents = [{ ...codexChat, minimumVersion: '1.13.1', modes: ['read-only', 'agent'] }]
  await page.goto(`${base}/sessions?agent=${A}`)
  await page.getByRole('button', { name: 'Start a new session', exact: true }).first().click()
  await page.getByRole('region', { name: 'New session', exact: true }).getByRole('button', { name: 'Agent session', exact: true }).click()
  const older = page.getByRole('region', { name: 'Start an agent', exact: true })
  await older.getByRole('combobox', { name: 'Agent', exact: true }).selectOption({ label: 'Codex' })
  await expect(older.getByText('Codex starts in the mode where it runs commands inside its sandbox and asks before one leaves it.', { exact: false })).toBeVisible()
  await expect(older.getByText('starts read only', { exact: false })).toHaveCount(0)
  await older.getByRole('button', { name: '← Back', exact: true }).click()

  // A descriptor that lists no modes at all says nothing about the adapter, so the dialog says neither the 1.x nor the 2.x sentence.
  machine.capabilities.acpAgents = [{ ...codexChat, modes: [] }]
  await page.goto(`${base}/sessions?agent=${A}`)
  await page.getByRole('button', { name: 'Start a new session', exact: true }).first().click()
  await page.getByRole('region', { name: 'New session', exact: true }).getByRole('button', { name: 'Agent session', exact: true }).click()
  const unknown = page.getByRole('region', { name: 'Start an agent', exact: true })
  await unknown.getByRole('combobox', { name: 'Agent', exact: true }).selectOption({ label: 'Codex' })
  await expect(unknown.getByText('Codex asks you according to its approvals mode', { exact: false })).toBeVisible()
  await expect(unknown.getByText('starts read only', { exact: false })).toHaveCount(0)
  await expect(unknown.getByText('inside its sandbox', { exact: false })).toHaveCount(0)
  await unknown.getByRole('button', { name: '← Back', exact: true }).click()

  // Opted in: Gaffer is offered with Codex's own copy, which says it starts read only and asks before it changes a file, and no plugin warning.
  machine.capabilities.acpAgents = [codexChat]
  await page.goto(`${base}/sessions?agent=${A}`)
  await page.getByRole('button', { name: 'Start a new session', exact: true }).first().click()
  await page.getByRole('region', { name: 'New session', exact: true }).getByRole('button', { name: 'Agent session', exact: true }).click()
  const dialog = page.getByRole('region', { name: 'Start an agent', exact: true })
  await dialog.getByRole('combobox', { name: 'Agent', exact: true }).selectOption({ label: 'Codex' })
  await expect(dialog.getByRole('combobox', { name: 'Session', exact: true })).toHaveValue('reet')
  await expect(dialog.getByText('Codex starts read only and asks before it changes a file.', { exact: false })).toBeVisible()
  await expect(dialog.getByText('you may not be asked', { exact: false })).toBeVisible()
  await expect(dialog.getByText('.opencode', { exact: false })).toHaveCount(0)
  await dialog.getByRole('textbox', { name: /Opening prompt/ }).fill('fix the failing build')
  await dialog.getByRole('combobox', { name: 'Project', exact: true }).selectOption({ label: 'No project — start in a folder' })
  const readsBeforeChat = state.modelReads ?? 0
  await dialog.getByRole('button', { name: 'Start', exact: true }).click()
  await page.waitForURL(new RegExp(`session=${S}`))
  expect(server.seen.posts.at(-1)).toMatchObject({ where: 'machine', structured: true, tool: 'codex', prompt: 'fix the failing build' })
  expect(server.seen.posts.at(-1).trust).toBeUndefined()

  // The session screen names Codex and shows the approvals control, starting in the mode that can ask.
  await page.waitForFunction(() => window.__chatStream?.url.endsWith('/chat'))
  await page.evaluate(() => window.__chatStream.emit('reset', { truncated: false }))
  await expect(page.getByRole('textbox', { name: 'Message Codex' })).toBeVisible()
  // The connector forwards only the account label as an existing notice; it survives replay.
  await page.evaluate(() => window.__chatStream.emit('chat', { seq: 1, kind: 'notice', text: 'Codex sign-in: ChatGPT Pro' }))
  await expect(page.getByText('Codex sign-in: ChatGPT Pro', { exact: true })).toBeVisible()
  await page.evaluate(() => {
    window.__chatStream.emit('reset', { truncated: false })
    window.__chatStream.emit('chat', { seq: 1, kind: 'notice', text: 'Codex sign-in: ChatGPT Pro' })
  })
  await expect(page.getByText('Codex sign-in: ChatGPT Pro', { exact: true })).toHaveCount(1)
  // Start the model-capability checks from a clean event sequence, as a fresh stream would.
  await page.evaluate(() => window.__chatStream.emit('reset', { truncated: false }))
  // The reviewed descriptor offers modes but no live model switch. A global flag cannot override it.
  await expect(page.getByRole('button', { name: /^Model:/ })).toHaveCount(0)
  expect(state.modelReads ?? 0).toBe(readsBeforeChat)
  machine.capabilities.acpModel = true
  await page.getByRole('button', { name: 'Refresh status', exact: true }).click()
  await expect(page.getByRole('button', { name: /^Model:/ })).toHaveCount(0)
  let errorSeq = 0
  for (const [detail, guidance] of [
    ['Authentication required', 'Check this provider’s credentials on the session’s machine, then send your message again.'],
    ['insufficient_quota', 'This model has reached its usage or credit limit. Add credits with your provider, then send a message to continue.'],
    ['429 rate limit', 'Wait for the provider’s rate limit to reset, then send your message again.'],
    ['provider failure', 'Check the error details below. Resolve the provider issue, then send a message to continue.'],
  ]) {
    await page.evaluate(({ seq, detail }) => window.__chatStream.emit('chat', { seq, kind: 'status', state: 'error', detail }), { seq: ++errorSeq, detail })
    await expect(page.getByRole('alert').getByText(guidance, { exact: true })).toBeVisible()
  }
  await page.evaluate(seq => window.__chatStream.emit('chat', { seq, kind: 'status', state: 'idle' }), ++errorSeq)
  // Capability updates affect this same mounted pane, rather than requiring a reload.
  state.deferModels = true
  codexChat.model = true
  await page.getByRole('button', { name: 'Refresh status', exact: true }).click()
  await expect(page.getByRole('button', { name: /^Model:/ })).toBeVisible()
  await expect.poll(() => state.modelReads ?? 0).toBe(readsBeforeChat + 1)
  const sameRefresh = page.waitForResponse(response => response.url().endsWith('/api/v2/terminal/machines'))
  await page.getByRole('button', { name: 'Refresh status', exact: true }).click()
  await sameRefresh
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  expect(state.modelReads ?? 0).toBe(readsBeforeChat + 1)

  codexChat.model = false
  await page.getByRole('button', { name: 'Refresh status', exact: true }).click()
  await expect(page.getByRole('button', { name: /^Model:/ })).toHaveCount(0)
  // Releasing the old request after revocation cannot populate the next control's options.
  state.releaseModels()
  codexChat.model = true
  await page.getByRole('button', { name: 'Refresh status', exact: true }).click()
  await expect(page.getByRole('button', { name: /^Model:/ })).toBeVisible()
  await page.getByRole('button', { name: /^Model:/ }).click()
  const modelList = page.getByRole('listbox', { name: 'Model', exact: true })
  await expect(modelList.getByRole('option', { name: 'codex/test-model', exact: true })).toBeVisible()
  await expect(modelList.getByRole('option', { name: 'codex/old-model', exact: true })).toHaveCount(0)
  await page.keyboard.press('Escape')
  codexChat.model = false
  await page.getByRole('button', { name: 'Refresh status', exact: true }).click()
  await expect(page.getByRole('button', { name: /^Model:/ })).toHaveCount(0)

  await expect(page.getByText('Ask OpenCode', { exact: false })).toHaveCount(0)
  const group = page.getByRole('radiogroup', { name: 'Approvals' })
  await expect(group.getByRole('radio', { name: 'Read only: asks before every change' })).toBeChecked()
  await expect(group.getByRole('radio', { name: 'Let Codex decide' })).not.toBeChecked()
  await expect(group.getByRole('radio', { name: 'Ask before leaving the folder' })).not.toBeChecked()
  await expect(group.getByText('Codex can read this folder and asks before it changes a file or uses the network.')).toBeVisible()

  // The middle mode is sent under its own name, and its wording says Codex changes files in the folder without asking.
  await group.getByRole('radio', { name: 'Ask before leaving the folder' }).click()
  await expect.poll(() => state.modeBodies?.at(-1)).toEqual({ mode: 'workspace-write' })
  await expect(group.getByRole('radio', { name: 'Ask before leaving the folder' })).toBeChecked()
  await expect(group.getByText('Codex changes files in this folder on its own, and asks before it writes outside the folder or uses the network.')).toBeVisible()

  // Choosing the other mode is sent, and the wording changes to say the person may not be asked.
  await group.getByRole('radio', { name: 'Let Codex decide' }).click()
  await expect.poll(() => state.modeBodies?.at(-1)).toEqual({ mode: 'agent' })
  await expect(group.getByRole('radio', { name: 'Let Codex decide' })).toBeChecked()
  await expect(group.getByText('Codex decides for itself what needs your approval. You may not be asked.')).toBeVisible()

  // A switch the machine did not confirm shows no active mode and says so, instead of keeping the old one.
  state.modeRefuse = true
  await group.getByRole('radio', { name: 'Read only: asks before every change' }).click()
  await expect(page.getByRole('alert').getByText('did not confirm the new mode')).toBeVisible()
  await expect(group.getByRole('radio', { name: 'Read only: asks before every change' })).not.toBeChecked()
  await expect(group.getByRole('radio', { name: 'Let Codex decide' })).not.toBeChecked()
  await expect(group.getByText('Codex’s mode isn’t confirmed. Choose one before you send anything else.')).toBeVisible()
  // Nothing is sent while the mode is unknown: it may be the one that never asks.
  await page.getByRole('textbox', { name: 'Message Codex' }).fill('run the tests')
  await expect(page.getByRole('button', { name: 'Send', exact: true })).toBeDisabled()

  // Choosing again after the machine answers puts a mode back.
  state.modeRefuse = false
  await group.getByRole('radio', { name: 'Read only: asks before every change' }).click()
  await expect(group.getByRole('radio', { name: 'Read only: asks before every change' })).toBeChecked()
  await expect(page.getByRole('button', { name: 'Send', exact: true })).toBeEnabled()

  // With YOLO on, the two modes that ask do not promise that the person is asked.
  session.yolo = true
  session.agentMode = 'read-only'
  await page.reload()
  await page.waitForFunction(() => window.__chatStream?.url.endsWith('/chat'))
  await page.evaluate(() => window.__chatStream.emit('reset', { truncated: false }))
  const yoloGroup = page.getByRole('radiogroup', { name: 'Approvals' })
  await expect(yoloGroup.getByText('YOLO is on for this chat, so you are not asked.', { exact: false })).toBeVisible()
  await expect(yoloGroup.getByText('uses the network.', { exact: false })).toHaveCount(0)
  await yoloGroup.getByRole('radio', { name: 'Ask before leaving the folder' }).click()
  await expect(yoloGroup.getByText('so when it asks to write outside the folder or use the network you are not asked.', { exact: false })).toBeVisible()
  // In "Let Codex decide" YOLO does not answer: its own reviewer decides and a request it still raises is left to the person.
  await yoloGroup.getByRole('radio', { name: 'Let Codex decide' }).click()
  await expect(yoloGroup.getByText('YOLO is on, but it does not answer there', { exact: false })).toBeVisible()
  await expect(yoloGroup.getByText('left to you', { exact: false })).toBeVisible()
  // Back to the read-only mode, so the layout checks and screenshots below keep showing the state they always did.
  await yoloGroup.getByRole('radio', { name: 'Read only: asks before every change' }).click()
  await expect(yoloGroup.getByText('asks before it changes a file. YOLO is on for this chat, so you are not asked.', { exact: false })).toBeVisible()
  if (process.env.REET_UI_SCREENSHOTS) await mkdir(process.env.REET_UI_SCREENSHOTS, { recursive: true })
  for (const theme of ['dark', 'light']) for (const width of [1360, 390]) {
    await page.setViewportSize({ width, height: width === 390 ? 844 : 900 })
    await page.evaluate(theme => document.documentElement.dataset.theme = theme, theme)
    await expect(page.getByRole('button', { name: /^Model:/ })).toHaveCount(0)
    await expect(page.getByRole('radiogroup', { name: 'Approvals' })).toBeVisible()
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    if (process.env.REET_UI_SCREENSHOTS) await page.screenshot({ path: `${process.env.REET_UI_SCREENSHOTS}/codex-${theme}-${width}.png`, fullPage: true })
  }
  // The same chat on a machine that lists no workspace-write: its read-only is worded as the 1.x mode, and nothing says it asks before every change.
  machine.capabilities.acpAgents = [{ ...codexChat, minimumVersion: '1.13.1', modes: ['read-only', 'agent'] }]
  session.yolo = false
  session.agentMode = 'read-only'
  // The server has let go of its start by then, so an empty chat no longer shows that start's prompt.
  server.drop(server.seen.posts.at(-1).requestId)
  await page.setViewportSize({ width: 1360, height: 900 })
  await page.reload()
  await page.waitForFunction(() => window.__chatStream?.url.endsWith('/chat'))
  await page.evaluate(() => window.__chatStream.emit('reset', { truncated: false }))
  const oldGroup = page.getByRole('radiogroup', { name: 'Approvals' })
  await expect(oldGroup.getByRole('radio')).toHaveCount(2)
  await expect(oldGroup.getByRole('radio', { name: 'Ask before leaving the sandbox' })).toBeChecked()
  await expect(oldGroup.getByText('Codex runs commands inside its sandbox and asks before one leaves it.')).toBeVisible()
  await expect(page.getByText('It asks only when it wants to leave the sandbox', { exact: false })).toBeVisible()
  await expect(page.getByText('asks before every change', { exact: false })).toHaveCount(0)
  await expect(page.getByText('asks before it changes a file', { exact: false })).toHaveCount(0)
  session.yolo = true
  await page.reload()
  await page.waitForFunction(() => window.__chatStream?.url.endsWith('/chat'))
  await page.evaluate(() => window.__chatStream.emit('reset', { truncated: false }))
  await expect(page.getByRole('radiogroup', { name: 'Approvals' }).getByText('YOLO is on for this chat, so when it asks to leave the sandbox you are not asked.', { exact: false })).toBeVisible()
  // The same chat with a descriptor that lists no modes (machine offline, capabilities not loaded): there is no approvals control, and the empty chat
  // says neither the 1.x sentence nor the 2.x one, since each would be wrong on the other adapter.
  machine.capabilities.acpAgents = [{ ...codexChat, modes: [] }]
  session.yolo = false
  await page.reload()
  await page.waitForFunction(() => window.__chatStream?.url.endsWith('/chat'))
  await page.evaluate(() => window.__chatStream.emit('reset', { truncated: false }))
  await expect(page.getByText('asks you according to its approvals mode', { exact: false })).toBeVisible()
  await expect(page.getByRole('radiogroup', { name: 'Approvals' })).toHaveCount(0)
  await expect(page.getByText('It asks only when it wants to leave the sandbox', { exact: false })).toHaveCount(0)
  await expect(page.getByText('starts read only', { exact: false })).toHaveCount(0)
  await expect(page.getByText('asks before every change', { exact: false })).toHaveCount(0)
  expect(errors).toEqual([])
  console.log('Codex chat UI passed: descriptor-controlled model visibility and requests, capability revocation and late replies, provider guidance, light/dark desktop/phone layouts; no Gaffer for Codex where the adapter is only unverified, Codex copy and no plugin warning where it is available, the create body is structured without trust, and the approvals control states each of the three modes, sends a switch, and shows an unconfirmed switch as unknown; a machine that lists no workspace-write is worded as asking only before Codex leaves its sandbox, and one that lists no modes at all is worded neutrally, in the Start dialog and the chat.')
} finally {
  await context.close()
  await browser.close()
}

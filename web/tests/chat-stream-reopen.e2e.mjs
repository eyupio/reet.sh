// A chat's stream the browser has given up on is opened again by hand. This runs on the browser's own EventSource: the
// controller's first answer is a 502 (a proxy while it restarts), which closes the stream for good, so only the pane
// opening a new one gets the chat back. Run against `npm --prefix web run preview -- --host 127.0.0.1 --port 4173`.
import { chromium, expect } from '@playwright/test'
import { active, openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const A = 'connector-laptop000000001', S = 'session-chat000000000000001'
const now = Date.now()
const session = { id: S, agentId: A, title: 'OpenCode · site', state: 'running', createdAt: now, updatedAt: now, exitCode: null, tool: 'opencode', model: '', effort: '', yolo: false, projectId: null, dir: '/home/dev/work/site', structured: true }
const machine = { agentId: A, host: 'dev-laptop', ready: true, serverEnabled: true, capabilities: { protocolVersion: 1, terminalControl: true, os: 'linux', osUser: 'dev', terminalEnabled: true, healthEnabled: true, readiness: 'ready', launch: true, agentsV2: true, models: true, acp: true, acpModel: true, acpHistory: true, acpImages: true, uploads: true, tools: ['opencode'] } }
const stream = 'event: reset\ndata: {"truncated":false}\n\nevent: chat\nid: 1\ndata: {"seq":1,"kind":"agent","messageId":"m1","text":"Back with you after the restart."}\n\n'

const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const { context, page, errors } = await openWorkspace(browser, {
  width: 1360, height: 900, terminalStatus: active, terminalMachines: [machine],
  routes: { '/api/v2/terminal/sessions': { sessions: [session] }, '/api/v2/folder-projects': { projects: [], savedWaiting: 0 } },
})
let reads = 0
await page.route(`**/api/v2/terminal/sessions/${S}/chat`, route => {
  reads++
  if (reads === 1) return route.fulfill({ status: 502, contentType: 'text/plain', body: 'Bad gateway' })
  return route.fulfill({ status: 200, headers: { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-store' }, body: stream })
})
try {
  await page.goto(`${base}/sessions?agent=${A}&session=${S}`)
  await expect(page.getByText('Reconnecting to reet…')).toBeVisible()
  // The delay before the second try is about two seconds, well inside the default wait.
  await expect(page.locator('.log')).toContainText('Back with you after the restart.')
  expect(reads).toBeGreaterThanOrEqual(2)
  expect(errors).toEqual([])
  console.log('Chat stream reopen passed: a 502 that closed the stream for good was followed by a new stream, and the chat came back.')
} finally { await context.close(); await browser.close() }

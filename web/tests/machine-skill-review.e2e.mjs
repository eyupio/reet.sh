import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS
if (shots) await mkdir(shots, { recursive: true })
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const now = Date.now()
const host = ['studio', 'studio-travel', 'workshop']
const makeGroup = (name, i) => ({
  host: name, id: name+'-agents', name: 'Shared agents', agent: 'agents', skills: [],
  skillCount: i === 0 ? 9 : 2, complete: i === 0, scannedAt: now - (i === 0 ? 1000 : 90000),
  lastSeen: now, version: 'test', os: 'linux', arch: 'amd64', sourcePath: '/home/developer/.agents/skills',
})
const groups = host.map(makeGroup)
groups[0].content = {state:'observed', skills:[{name:'studio-checks', complete:true, files:1, bytes:200, digest:'a'.repeat(64)}]}
const makeAgent = name => ({ id: name+'-id', host: name, lastSeen: now, autoUpdate: false, paused: false, version: 'test' })
const sync = {
  machines: host.map((name,i)=>({ host: name, groups: [groups[i]], skillCount: groups[i].skillCount })),
  environments: groups, agents: host.map(makeAgent), targets: [], jobs: [], runs: [], updateJobs: [],
}
const syncSkills = { active: 3, work: {}, activity: [], machines: [
  { agentId:'studio-id', host:'studio', state:'updating', online:true, lastSeen:now, waiting:['studio-only-pending'], failed:[] },
  { agentId:'studio-travel-id', host:'studio-travel', state:'failed', online:true, lastSeen:now, waiting:['travel-pending'], failed:[{name:'travel-skill-with-a-long-name-that-must-wrap',detail:'The local files could not be read.'}] },
  { agentId:'retired-workshop-id', host:'workshop', state:'failed', waiting:['wrong-enrolment'], failed:[] },
] }
try {
  for (const [width, theme] of [[320,'dark'],[390,'light'],[1440,'dark'],[1440,'light']]) {
    const { page, context, errors } = await openWorkspace(browser, { width, touch:width<500, theme, sync, routes:{'/api/v2/sync/skills':syncSkills} })
    try {
      const writes = []
      page.on('request', r => { if (['POST','PUT','PATCH','DELETE'].includes(r.method()) && /\/api\/v2\/(sync|skills|machines)(?:\/|$)/.test(new URL(r.url()).pathname)) writes.push(r.url()) })
      await page.goto(base+'/machines')
      const card = n => page.getByRole('article',{name:n,exact:true})
      await expect(card('studio-travel')).toBeVisible()
      if (process.env.REET_SKILL_REVIEW_BASELINE) {
        if (shots) await card('studio-travel').screenshot({path:shots+'/before-'+width+'-'+theme+'.png'})
        continue
      }
      const review = card('studio-travel').getByText('Review skills on this machine',{exact:true})
      await expect(review).toBeVisible()
      if (width<500) expect((await review.boundingBox()).height).toBeGreaterThanOrEqual(44)
      await review.focus()
      await page.keyboard.press('Enter')
      await expect(card('studio-travel').getByText('Incomplete scan',{exact:true})).toBeVisible()
      await expect(card('studio-travel').getByText('travel-pending',{exact:true})).toBeVisible()
      await expect(card('studio-travel').getByText('The local files could not be read.',{exact:true})).toBeVisible()
      await expect(card('studio-travel').getByText('studio-only-pending',{exact:true})).toHaveCount(0)
      await expect(card('studio-travel').getByText('This view does not verify a restorable copy.',{exact:true})).toBeVisible()
      await expect(card('studio').getByText('studio-only-pending',{exact:true})).toBeHidden()
      await card('workshop').getByText('Review skills on this machine',{exact:true}).click()
      await expect(card('workshop').getByText('No sync report for this enrolment.',{exact:true})).toBeVisible()
      await expect(card('workshop').getByText('Skill sync not confirmed',{exact:true})).toBeVisible()
      await expect(card('workshop').getByText('wrong-enrolment',{exact:true})).toHaveCount(0)
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
      if (width === 390) {
        await card('studio').getByText('Review skills on this machine',{exact:true}).click()
        const copy = card('studio').getByRole('button',{name:'Choose a skill to copy'})
        await copy.click()
        const dialog = page.getByRole('dialog',{name:'Bring a machine skill into reet'})
        await expect(dialog.getByRole('combobox',{name:'Source install location'})).toHaveValue('studio-agents')
        await expect(dialog.getByRole('option',{name:'studio-checks',exact:true})).toHaveCount(1)
        await dialog.getByRole('button',{name:'Close skill imports'}).click()
        await expect(dialog).toHaveCount(0)
      }
      expect(writes).toEqual([])
      expect(errors).toEqual([])
      if (shots) await card('studio-travel').screenshot({path:shots+'/after-'+width+'-'+theme+'.png'})
    } finally { await context.close() }
  }
  console.log('Machine skill review: desktop/phone, keyboard, partial scans, exact enrolment, zero writes.')
} finally { await browser.close() }

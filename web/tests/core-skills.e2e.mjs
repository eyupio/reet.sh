import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS
if (shots) await mkdir(shots, {recursive:true})
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})
const now = Date.now(), item = 'a'.repeat(32), current = 'b'.repeat(32), older = 'c'.repeat(32)
const name = 'review-checks', path = '/api/v2/sync/skills/core'
const agent = {id:'laptop-id',host:'laptop',skillPolicy:'follow-core',lastSeen:now,version:'test'}
const group = {id:'laptop-shared',host:'laptop',agent:'agents',name:'Shared agents',skills:[],complete:true,skillCount:0,scannedAt:now,lastSeen:now}
const sync = {machines:[{host:'laptop',groups:[group],skillCount:0}],environments:[group],agents:[agent],targets:[],jobs:[],runs:[],updateJobs:[]}
try {
  for (const [width,theme,viewer] of [[320,'dark',false],[390,'light',false],[1440,'dark',false],[390,'dark',true]]) {
    const member = {item,name,revision:older}
    let saved = {version:viewer?1:0,members:viewer?[member]:[],options:[{
      item,name,head:current,revisions:[{id:current,savedAt:now},{id:older,savedAt:now-86400000}]
    }]}
    let conflict = false, staleReport = false
    let addition = null
    const requests = [], readTargets = []
    const {page,context,errors} = await openWorkspace(browser,{
      width,theme,touch:width<500,sync,
      ...(viewer ? {status:{user:{id:1,role:'viewer',name:'Reader'}}} : {}),
      routes:{
        [path]: r => {
          if (r.method() === 'GET') return saved
          const body = r.postDataJSON()
          if (conflict || body.expected !== saved.version) return {status:409,json:{error:'Changed'}}
          saved = {...saved,version:saved.version+1,members:body.members.map(m => ({...m,name}))}
          return {status:204,json:{}}
        },
        '/api/v2/sync/skills/core-add': r => {
          if (r.method() === 'GET') return {status:200,json:addition}
          const body = r.postDataJSON()
          if (staleReport || body.revision !== older) return {status:409,json:{error:'The preview changed.'}}
          addition = {id:'test-receipt',name,revision:older,state:'waiting'}
          return {status:202,json:addition}
        },
        '/api/v2/sync/skills/compare': r => {
          readTargets.push(new URL(r.url()).searchParams.get('agentId'))
          return {state:staleReport?'stale':'compared',reportedAt:now,skills:[],
            preview:{machine:'laptop',folder:'~/.agents/skills',access:'unknown',entries:[]},
            core:{version:saved.version,count:saved.members.length,access:'inventory-only',entries:staleReport?[]:[
              {name,action:'candidate',path:'~/.agents/skills/'+name,revision:older},
              {name:'local-tools',action:'leave',path:'~/.agents/skills/local-tools'},
            ]},
          }
        }
      },
    })
    try {
      page.on('request',r => {
        const pathname = new URL(r.url()).pathname
        if (r.method() !== 'GET' && /^\/api\/v2\/(skills|sync|machines)/.test(pathname)) requests.push([r.method(),pathname,r.postDataJSON()])
      })
      await page.goto(base+'/skills'+(viewer?'?core=1':''))
      const panel = page.locator('#core-skills')
      const title = panel.locator('summary')
      if (!viewer) {
        if (width < 500) {
          expect((await title.boundingBox()).height).toBeGreaterThanOrEqual(44)
          await title.tap()
        } else {
          await title.focus()
          await page.keyboard.press('Enter')
        }
        await expect(panel.getByText(/Core is empty/)).toBeVisible()
        await panel.getByRole('combobox',{name:'Skill to add'}).selectOption(item)
        await panel.getByRole('button',{name:'Add to draft'}).click()
        const pick = panel.getByRole('combobox',{name:'Version of '+name})
        await expect(pick).toHaveValue(current)
        if (width < 500) {
          expect((await pick.boundingBox()).height).toBeGreaterThanOrEqual(44)
          expect(await pick.evaluate(el => parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(16)
          expect(await page.evaluate(() => visualViewport.scale)).toBe(1)
        }
        await pick.selectOption(older)
        expect(requests).toEqual([])
        const save = panel.getByRole('button',{name:'Save Core',exact:true})
        await save.focus()
        await page.keyboard.press('Enter')
        await expect(panel.getByText('Core saved. No machine files changed.')).toBeVisible()
        await expect(save).toBeFocused()
        expect(requests).toEqual([['PUT',path,{expected:0,members:[{item,revision:older}]}]])
        if (shots) await panel.screenshot({path:shots+'/core-skills-'+width+'-'+theme+'.png'})
        conflict = true
        await pick.selectOption(current)
        await save.click()
        await expect(panel.getByRole('alert')).toContainText('Reload Core')
        await expect(save).toBeDisabled()
        await panel.getByRole('button',{name:'Discard draft and reload'}).click()
        await expect(pick).toHaveValue(older)
        expect(requests).toHaveLength(2)
      } else {
        await expect(panel.getByRole('list',{name:'Skills in Core'})).toContainText(older)
        await expect(panel.getByRole('button',{name:'Save Core'})).toHaveCount(0)
        expect(requests).toEqual([])
      }
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
      await panel.getByRole('link',{name:'Preview Core on a machine'}).click()
      const card = page.getByRole('article',{name:'laptop',exact:true})
      await card.getByText('Review skills on this machine',{exact:true}).click()
      const preview = card.getByRole('region',{name:'Core preview',exact:true})
      await expect(preview.getByText(/This machine is set to Follow Core/)).toBeVisible()
      const actions = preview.getByRole('list',{name:'Core skill actions'})
      await expect(actions).toContainText('Could add')
      await expect(actions).toContainText('Leave alone')
      await expect(actions).toContainText(older)
      await expect(actions).toContainText('~/.agents/skills/'+name)
      expect(readTargets).toEqual(['laptop-id'])
      if (shots) await preview.screenshot({path:shots+'/core-preview-'+width+'-'+theme+'.png'})
      staleReport = true
      await card.getByRole('button',{name:'Refresh comparison'}).click()
      await expect(preview.getByText(/without a complete, recent scan/)).toBeVisible()
      await expect(actions).toHaveCount(0)
      expect(requests).toHaveLength(viewer?0:2)
      await expect(preview.getByRole('button',{name:'Confirm addition'})).toHaveCount(0)
      if (!viewer) {
        staleReport = false
        await card.getByRole('button',{name:'Refresh comparison'}).click()
        const confirm = preview.getByRole('button',{name:'Confirm addition'})
        await expect(confirm).toBeDisabled()
        await preview.getByRole('combobox',{name:'Choose one skill to add'}).selectOption(name)
        await expect(preview.getByText(/only if it is still free/)).toBeVisible()
        expect(requests).toHaveLength(2)
        if (width<500) expect((await confirm.boundingBox()).height).toBeGreaterThanOrEqual(44)
        if (shots) await preview.screenshot({path:shots+'/core-add-'+width+'-'+theme+'.png'})
        await confirm.click()
        const receipt = preview.getByRole('status')
        await expect(receipt).toContainText('Waiting for this machine')
        await expect(receipt).toBeFocused()
        expect(requests[2]).toEqual(['POST','/api/v2/sync/skills/core-add',{agentId:'laptop-id',name,revision:older,version:saved.version,reportedAt:now}])
        addition.state = 'occupied'
        await expect(receipt).toContainText('Skipped.', {timeout:8000})
        expect(requests).toHaveLength(3)
      }
      expect(errors).toEqual([])
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
    } finally { await context.close() }
  }
  console.log('Core skills: empty, exact draft, keyboard and touch, stale refusal, viewer, exact-machine and read-only preview.')
} finally { await browser.close() }

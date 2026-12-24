import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { openMachine, openWorkspace, skillRow, skillsPageOf } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS
if (shots) await mkdir(shots, {recursive:true})
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})
const now = Date.now(), item = 'a'.repeat(32), current = 'b'.repeat(32), older = 'c'.repeat(32)
const name = 'review-checks', second = 'build-checks-' + 'r'.repeat(60), path = '/api/v2/sync/skills/core'
const agent = {id:'laptop-id',host:'laptop',skillPolicy:'follow-core',lastSeen:now,version:'test'}
const group = {id:'laptop-shared',host:'laptop',agent:'agents',name:'Shared agents',skills:[],complete:true,skillCount:0,scannedAt:now,lastSeen:now}
const sync = {machines:[{host:'laptop',groups:[group],skillCount:0}],environments:[group],agents:[agent],targets:[],jobs:[],runs:[],updateJobs:[]}
try {
  for (const [width,theme,viewer] of [[320,'dark',false],[390,'light',false],[1440,'dark',false],[390,'dark',true]]) {
    const member = {item,name,revision:older}
    let saved = {version:viewer?1:0,members:viewer?[member]:[],options:[{
      item,name,head:current,revisions:[{id:current,savedAt:now},{id:older,savedAt:now-86400000}]
    }]}
    let conflict = false, staleReport = false, staleSubmit = false
    let addition = null, reviewedUpdate = false
    let restoration = null, staleRestore = false, installed = ''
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
          if (staleSubmit || staleReport) return {status:409,json:{error:'The preview changed.'}}
          addition = {id:'test-batch',state:'waiting',items:body.choices.map((choice,i) => ({id:'receipt-'+i,...choice,state:'waiting'}))}
          return {status:202,json:addition}
        },
        '/api/v2/sync/skills/core-restore': r => {
          if (r.method() === 'GET') return {status:200,json:restoration}
          if (staleRestore) return {status:409,json:{error:'The preview changed.'}}
          const {updateId,name,revision,fromRevision} = r.postDataJSON()
          restoration = {id:'restore-1',updateId,name,revision,fromRevision,state:'waiting'}
          return {status:202,json:restoration}
        },
        '/api/v2/sync/skills/compare': r => {
          readTargets.push(new URL(r.url()).searchParams.get('agentId'))
          return {state:staleReport?'stale':'compared',reportedAt:now,skills:[],
            preview:{machine:'laptop',folder:'~/.agents/skills',access:'unknown',entries:[]},
            core:{version:saved.version,count:saved.members.length,access:'inventory-only',entries:staleReport?[]:reviewedUpdate ? [
              installed === current ? {name,action:'match',path:'~/.agents/skills/'+name,revision:current}
                : {name,action:'update',path:'~/.agents/skills/'+name,revision:current,fromRevision:older},
              {name:'local-tools',action:'review',path:'~/.agents/skills/local-tools',revision:older},
            ] : [
              {name,action:'candidate',path:'~/.agents/skills/'+name,revision:older},
              {name:second,action:'candidate',path:'~/.agents/skills/'+second,revision:current},
              {name:'local-tools',action:'review',path:'~/.agents/skills/local-tools',revision:older},
              {name:'scratch-only',action:'leave',path:'~/.agents/skills/scratch-only'},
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
      await openMachine(card,'Skills')
      const preview = card.getByRole('region',{name:'Core preview',exact:true})
      await expect(preview.getByText(/This machine is set to Follow Core/)).toBeVisible()
      const actions = preview.getByRole('list',{name:viewer?'Core skill actions':'Core skills to add'})
      await expect(actions).toContainText('Could add')
      await expect(actions).toContainText(older)
      await expect(actions).toContainText('~/.agents/skills/'+name)
      if (viewer) {
        await expect(actions).toContainText('Leave alone')
        await expect(preview.getByRole('checkbox')).toHaveCount(0)
      } else {
        await preview.getByText('2 skills outside this batch').click()
        const out = preview.getByRole('list',{name:'Core skills outside this batch'})
        await expect(out).toContainText('Needs review')
        await expect(out).toContainText('Leave alone')
        await expect(out.getByRole('checkbox')).toHaveCount(0)
      }
      expect(readTargets).toEqual(['laptop-id'])
      if (shots) await preview.screenshot({path:shots+'/core-preview-'+width+'-'+theme+'.png'})
      staleReport = true
      await card.getByRole('button',{name:'Refresh comparison'}).click()
      await expect(preview.getByText(/without a complete, recent scan/)).toBeVisible()
      await expect(actions).toHaveCount(0)
      expect(requests).toHaveLength(viewer?0:2)
      await expect(preview.getByRole('button',{name:'Confirm additions'})).toHaveCount(0)
      if (!viewer) {
        staleReport = false
        await card.getByRole('button',{name:'Refresh comparison'}).click()
        await expect(preview.getByRole('button',{name:'Confirm additions'})).toBeDisabled()
        const first = preview.getByRole('checkbox',{name:/review-checks/})
        const next = preview.getByRole('checkbox',{name:/build-checks/})
        if (width < 500) {
          const row = preview.locator('label').filter({has:page.getByRole('checkbox',{name:/review-checks/})})
          expect((await row.boundingBox()).height).toBeGreaterThanOrEqual(44)
          await row.tap()
        } else {
          await first.focus()
          await page.keyboard.press('Space')
        }
        await next.check()
        await expect(first).toBeChecked()
        expect(requests).toHaveLength(2)
        const confirm = preview.getByRole('button',{name:'Confirm 2 additions'})
        if (shots) await preview.screenshot({path:shots+'/core-batch-'+width+'-'+theme+'.png'})
        staleSubmit = true
        await confirm.click()
        await expect(preview.getByRole('alert')).toContainText('The preview changed.')
        await expect(confirm).toBeDisabled()
        staleSubmit = false
        await preview.getByRole('button',{name:'Refresh and review again'}).click()
        await expect(first).not.toBeChecked()
        await first.check()
        await next.check()
        await confirm.click()
        const summary = preview.getByText('0 added · 0 not added · 2 pending',{exact:true})
        await expect(summary).toBeVisible()
        expect(await summary.evaluate(el => el.parentElement === document.activeElement)).toBe(true)
        expect(requests[3]).toEqual(['POST','/api/v2/sync/skills/core-add',{agentId:'laptop-id',choices:[
          {name,revision:older},{name:second,revision:current},
        ],version:saved.version,reportedAt:now}])
        addition = {...addition,state:'finished',items:[
          {...addition.items[0],state:'added'},{...addition.items[1],state:'occupied'},
        ]}
        const results = preview.getByRole('list',{name:'Addition results'})
        await expect(results.getByText(/Skipped\./)).toBeVisible({timeout:8000})
        await expect(results.getByText(/Added\. No existing files/)).toBeVisible()
        await expect(preview.getByText('1 added · 1 not added',{exact:true})).toBeVisible()
        if (shots) await results.screenshot({path:shots+'/core-receipt-'+width+'-'+theme+'.png'})
        expect(requests).toHaveLength(4)
        reviewedUpdate = true
        addition = null
        await card.getByRole('button',{name:'Refresh comparison'}).click()
        const review = preview.getByRole('button',{name:'Review update for '+name})
        await expect(review).toBeVisible()
        if (width < 500) {
          expect((await review.boundingBox()).height).toBeGreaterThanOrEqual(44)
          await review.tap()
        } else {
          await review.focus()
          await page.keyboard.press('Enter')
        }
        const heading = preview.getByRole('heading',{name:'Update '+name+' on laptop'})
        await expect(heading).toBeFocused()
        await expect(preview.getByText('Last installed by Reet')).toBeVisible()
        await expect(preview.getByText('Pinned in Core')).toBeVisible()
        const update = preview.getByRole('button',{name:'Confirm update'})
        await expect(update).toBeEnabled()
        if (shots) await preview.screenshot({path:shots+'/core-update-'+width+'-'+theme+'.png'})
        await preview.getByRole('button',{name:'Keep local'}).click()
        await expect(review).toBeFocused()
        await expect(preview.getByText(name+' left unchanged.')).toBeVisible()
        expect(requests).toHaveLength(4)
        await review.click()
        staleSubmit = true
        await update.click()
        await expect(preview.getByRole('alert')).toContainText('The preview changed.')
        await expect(update).toBeDisabled()
        staleSubmit = false
        await preview.getByRole('button',{name:'Refresh and review again'}).click()
        await review.click()
        await update.click()
        const updateStatus = preview.getByRole('heading',{name:'Latest update on laptop'})
        await expect(updateStatus).toBeVisible()
        expect(await updateStatus.evaluate(el => el.parentElement === document.activeElement)).toBe(true)
        expect(requests[5]).toEqual(['POST','/api/v2/sync/skills/core-add',{agentId:'laptop-id',choices:[
          {name,revision:current,fromRevision:older},
        ],version:saved.version,reportedAt:now}])
        addition = {...addition,state:'updated',items:[{...addition.items[0],state:'updated'}]}
        installed = current
        await expect(preview.getByText('Updated. The previous folder is still on this machine.')).toBeVisible({timeout:8000})
        const backupPath = '~/.agents/skills/.reet-core-backups/receipt-0/previous'
        const recovery = preview.getByText('Find the previous version', { exact:true })
        await expect(recovery).toBeVisible()
        await expect(preview.getByText(backupPath, { exact:true })).toBeHidden()
        if (width < 500) {
          expect((await recovery.boundingBox()).height).toBeGreaterThanOrEqual(44)
          await recovery.tap()
        } else {
          await recovery.focus()
          await page.keyboard.press('Enter')
        }
        await expect(preview.getByText(backupPath, { exact:true })).toBeVisible()
        await expect(preview.getByText('Previous revision:', { exact:false })).toContainText(older)
        await page.evaluate(() => Object.defineProperty(navigator, 'clipboard', { configurable: true, value: {
          writeText: async value => { window.testBackupPath = value }
        }}))
        const copy = preview.getByRole('button', { name:'Copy backup path' })
        await copy.click()
        await expect(preview.getByText('Backup path copied.', { exact:true })).toBeVisible()
        expect(await page.evaluate(() => window.testBackupPath)).toBe(backupPath)
        if (shots) await preview.screenshot({path:shots+'/core-recovery-'+width+'-'+theme+'.png'})
        await page.evaluate(() => {
          Object.defineProperty(navigator, 'clipboard', {value:{writeText: async () => { throw new Error('Denied') }}})
          document.execCommand = () => false
        })
        await copy.click()
        await expect(preview.getByText('Could not copy. Select and copy the path above.')).toBeVisible()
        expect(requests).toHaveLength(6)

        // Restore the previous version from the confirmed receipt: reviewed, one skill, this machine.
        const restoreButton = preview.getByRole('button',{name:'Restore previous version'})
        if (width < 500) {
          expect((await restoreButton.boundingBox()).height).toBeGreaterThanOrEqual(44)
          await restoreButton.tap()
        } else {
          await restoreButton.focus()
          await page.keyboard.press('Enter')
        }
        const restoreHeading = preview.getByRole('heading',{name:'Restore '+name+' on laptop'})
        await expect(restoreHeading).toBeFocused()
        const restoreReview = preview.locator('form.update-review')
        await expect(restoreReview.getByText('~/.agents/skills/'+name,{exact:true})).toBeVisible()
        await expect(restoreReview.locator('div',{hasText:'Installed now'}).locator('dd')).toHaveText(current)
        await expect(restoreReview.locator('div',{hasText:'Restores'}).locator('dd')).toHaveText(older)
        await expect(restoreReview.getByText('This changes this installation only.',{exact:false})).toContainText('Core stays pinned to '+current)
        const confirmRestore = preview.getByRole('button',{name:'Confirm restore'})
        if (width < 500) expect((await confirmRestore.boundingBox()).height).toBeGreaterThanOrEqual(44)
        if (shots) await preview.screenshot({path:shots+'/core-restore-review-'+width+'-'+theme+'.png'})
        await preview.getByRole('button',{name:'Leave it'}).click()
        await expect(preview.getByRole('button',{name:'Restore previous version'})).toBeFocused()
        expect(requests).toHaveLength(6)
        await preview.getByRole('button',{name:'Restore previous version'}).click()
        staleRestore = true
        await confirmRestore.click()
        await expect(preview.getByRole('alert')).toContainText('The preview changed.')
        await expect(confirmRestore).toBeDisabled()
        staleRestore = false
        await preview.getByRole('button',{name:'Refresh and review again'}).click()
        await preview.getByRole('button',{name:'Restore previous version'}).click()
        await confirmRestore.click()
        const restoreStatus = preview.getByRole('heading',{name:'Latest restore on laptop'})
        await expect(restoreStatus).toBeVisible()
        expect(await restoreStatus.evaluate(el => el.parentElement === document.activeElement)).toBe(true)
        expect(requests[7]).toEqual(['POST','/api/v2/sync/skills/core-restore',{agentId:'laptop-id',updateId:'receipt-0',name,
          revision:older,fromRevision:current,version:saved.version,reportedAt:now}])
        await expect(preview.getByText('Waiting for this machine. Its connector must support reviewed restores.')).toBeVisible()
        await expect(preview.getByRole('button',{name:'Restore previous version'})).toHaveCount(0)
        await expect(preview.getByRole('button',{name:/Review update/})).toHaveCount(0)
        restoration = {...restoration,state:'restored'}
        installed = older
        await expect(preview.getByText('Restored. The copy it replaced is still on this machine.')).toBeVisible({timeout:8000})
        await expect(preview.getByText('Updated, then restored to the previous version.')).toBeVisible()
        await expect(preview.getByText('Find the previous version',{exact:true})).toHaveCount(0)
        const replaced = preview.getByText('Find the copy it replaced',{exact:true})
        if (width < 500) expect((await replaced.boundingBox()).height).toBeGreaterThanOrEqual(44)
        await replaced.click()
        await expect(preview.getByText('~/.agents/skills/.reet-core-backups/restore-1/previous',{exact:true})).toBeVisible()
        await expect(preview.getByText('Replaced revision:',{exact:false})).toContainText(current)
        // Spent: the receipt no longer names what is installed, and Core offers its pin again.
        await expect(preview.getByRole('button',{name:'Restore previous version'})).toHaveCount(0)
        await expect(preview.getByRole('button',{name:'Review update for '+name})).toBeVisible()
        if (shots) await preview.screenshot({path:shots+'/core-restore-receipt-'+width+'-'+theme+'.png'})
        restoration = {...restoration,state:'backup-changed'}
        await card.getByRole('button',{name:'Refresh comparison'}).click()
        await expect(preview.getByText('Not restored. The previous folder is missing or is not what the update set aside. Nothing was changed.')).toBeVisible()
        await expect(preview.getByText('Find the copy it replaced',{exact:true})).toHaveCount(0)
        expect(requests).toHaveLength(8)
        addition = {...addition,state:'unconfirmed',items:[{...addition.items[0],state:'unconfirmed'}]}
        await card.getByRole('button',{name:'Refresh comparison'}).click()
        await expect(preview.getByText('No receipt from the machine.', {exact:false})).toBeVisible()
        await expect(preview.getByText('look for the previous folder at:', {exact:false})).toBeVisible()
      }
      expect(errors).toEqual([])
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
    } finally { await context.close() }
  }
  // Write a skill links to this part by its address: it is open and in view, however long the list above it takes to come.
  for (const [width, address] of [[1440, '/skills#core-skills'], [390, '/skills#core-skills'], [390, '/skills?core=1']]) {
    let release
    const until = new Promise(resolve => { release = resolve })
    const rows = Array.from({length:40},(_,i) => skillRow('skill-'+i))
    const {context,page,errors} = await openWorkspace(browser,{width,height:844,touch:width<500,routes:{
      '/api/v2/skills': async r => { await until; return skillsPageOf(rows,new URL(r.url()).searchParams.get('status') || 'active',{machines:0}) },
      [path]: () => ({status:200,json:{version:0,members:[],options:[]}}),
    }})
    await page.goto(base+address)
    const panel = page.locator('#core-skills')
    await expect(panel.getByText(/Core is empty/)).toBeAttached()
    release()
    await expect(page.locator('[data-skill="item-skill-39"]')).toBeAttached()
    await expect(panel.locator('summary')).toBeInViewport({ratio:1})
    await expect(panel.getByText(/Core is empty/)).toBeInViewport()
    expect(errors).toEqual([])
    await context.close()
  }
  console.log('Core skills: opened by its address, empty, exact draft, keyboard and touch, stale refusal, viewer, exact-machine, explicit batch, per-skill receipts and reviewed restore.')
} finally { await browser.close() }

// A copied reet microVM whose work a bring failed to bring back: Destroy (Machines) and Remove from reet (the project rail)
// say why, and offer to lose that work only by an explicit choice that names the folder. Synthetic API answers.
import { chromium, expect } from '@playwright/test'
import { openWorkspace, machineWith } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})
const folder = '/home/dev/site'
const why = `reet could not bring the work back to ${folder}: Nothing came back from reet microVM vm-a41f to ${folder}, as the work could not be read. Fix that, then try again.`
const failed = {status:409, json:{error:why, message:why, code:'copy_bring_failed', folder}}
// A dialog rises in at 97%: its buttons are measured once that has finished.
const settled = dialog => dialog.evaluate(el => Promise.all(el.getAnimations({subtree:true}).map(a => a.finished)))
const roomy = () => document.documentElement.scrollWidth <= document.documentElement.clientWidth
try {
  // Machines: Destroy of the VM.
  const sync = {...machineWith('studio', []), agents:[{id:'machine-studio',host:'studio',lastSeen:Date.now(),paused:false}], targets:[], jobs:[], runs:[]}
  const vms = [{id:'vm-a',host:'vm-a41f.studio',parentId:'machine-studio',lastSeen:Date.now(),paused:false,keptAt:Math.floor(Date.now()/1000),keptBecause:'Nothing came back.'}]
  for (const [width, theme] of [[390,'light'],[1440,'dark']]) {
    const asked = []
    const {page, context, errors} = await openWorkspace(browser, {width, height:900, theme, touch:width<=800, sync:{...sync, vms}, routes:{
      '/api/v2/machines/health':{serverNow:Date.now(),machines:[{agentId:'machine-studio',host:'studio',state:'connected',capabilities:{vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20},vmEnd:true},
        connection:{connected:true,reportFresh:true,reportAt:Date.now(),report:{scope:'host',memory:{},disk:{}}}}]},
      '/api/v2/sync/agents':request => { const body = request.postDataJSON(); asked.push(body); return body.discard_work ? {...sync, vms:[]} : failed },
    }})
    try {
      await page.goto(`${base}/machines`)
      await page.getByRole('button', {name:'Destroy vm-a41f on studio'}).click()
      await page.getByRole('dialog', {name:'Destroy vm-a41f on studio?'}).getByRole('button', {name:'Destroy VM'}).click()
      // The bring failed: its reason, and the choice to lose the work, which names the folder.
      const lose = page.getByRole('dialog', {name:'Destroy vm-a41f and lose its work?'})
      await expect(lose).toContainText(why)
      await expect(lose).toContainText(`Destroying vm-a41f now loses the work in it that never came back to ${folder}. It cannot be undone.`)
      const button = lose.getByRole('button', {name:'Destroy and lose its work'})
      if (width === 390) await settled(lose)
      if (width === 390) expect((await button.boundingBox()).height).toBeGreaterThanOrEqual(44)
      expect(await page.evaluate(roomy)).toBe(true)
      expect(asked).toEqual([{id:'vm-a', action:'destroy'}])
      // Cancelling loses nothing.
      await lose.getByRole('button', {name:'Cancel'}).click()
      await expect(lose).toHaveCount(0)
      expect(asked).toHaveLength(1)
      await expect(page.locator('.vm-list li')).toHaveCount(1)
      // Asked again and chosen, the VM goes with its work.
      await page.getByRole('button', {name:'Destroy vm-a41f on studio'}).click()
      await page.getByRole('dialog', {name:'Destroy vm-a41f on studio?'}).getByRole('button', {name:'Destroy VM'}).click()
      await lose.getByRole('button', {name:'Destroy and lose its work'}).click()
      await expect(page.getByText(`Destroyed vm-a41f on studio, and the work that never came back to ${folder}.`, {exact:true})).toBeVisible()
      expect(asked.at(-1)).toEqual({id:'vm-a', action:'destroy', discard_work:true})
      await expect(page.locator('.vm-list li')).toHaveCount(0)
      expect(errors).toEqual([])
    } finally { await context.close() }
  }

  // Machines: removing the host itself takes its VMs, so the same choice is offered, and what runs in a VM is said.
  {
    const lost = 'Work in a reet microVM has not come back to its folder: vm-a41f (/home/dev/site). Destroy the VM on Machines first, so reet brings it back, or remove the machine there and lose that work.'
    const asked = []
    const {page, context, errors} = await openWorkspace(browser, {width:390, height:900, theme:'dark', touch:true, sync:{...sync, vms:[{...vms[0], keptAt:0, lastSeen:Date.now() - 600000}]}, routes:{
      '/api/v2/machines/health':{serverNow:Date.now(),machines:[{agentId:'machine-studio',host:'studio',state:'connected',capabilities:{vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20},vmEnd:true},
        connection:{connected:true,reportFresh:true,reportAt:Date.now(),report:{scope:'host',memory:{},disk:{}}}}]},
      '/api/v2/machines':request => { asked.push(new URL(request.url()).search); return request.url().includes('discard_work=1') ? {...sync, vms:[], message:"studio may still hold its projects' variables on its disk."} : {status:409, json:{error:lost, message:lost, code:'copy_not_brought'}} },
      '/api/v2/terminal/sessions':{sessions:[{id:'s1',agentId:'vm-a',title:'Agent',state:'running',createdAt:1,updatedAt:1,exitCode:null}]},
      '/api/v2/sync/agents':request => { const body = request.postDataJSON(); asked.push(body); return sync },
    }})
    try {
      await page.goto(`${base}/machines`)
      // A VM that went down with its machine is not called kept, and is offered a start all the same.
      await expect(page.locator('.vm-list li')).toContainText('not answering')
      await expect(page.getByRole('button', {name:'Start vm-a41f on studio again'})).toBeVisible()
      await page.getByRole('button', {name:'Destroy vm-a41f on studio'}).click()
      await expect(page.getByRole('dialog', {name:'Destroy vm-a41f on studio?'})).toContainText('1 session is running in it and will end.')
      await page.getByRole('dialog', {name:'Destroy vm-a41f on studio?'}).getByRole('button', {name:'Cancel'}).click()
      expect(await page.evaluate(roomy)).toBe(true)
      await page.getByLabel('More options for studio').click()
      await page.getByRole('menuitem', {name:'Settings…'}).click()
      await page.getByRole('button', {name:'Remove machine…'}).click()
      await page.getByRole('button', {name:'Remove machine', exact:true}).click()
      const lose = page.getByRole('dialog', {name:'Remove studio and lose its work?'})
      await expect(lose).toContainText(lost)
      expect(asked).toEqual(['?host=studio'])
      await lose.getByRole('button', {name:'Remove and lose its work'}).click()
      await expect(page.getByText("Removed studio, and the work in its microVMs. studio may still hold its projects' variables on its disk.", {exact:true})).toBeVisible()
      expect(asked).toEqual(['?host=studio', '?host=studio&discard_work=1'])
      expect(errors).toEqual([])
    } finally { await context.close() }
  }

  // The project rail: Remove from reet of the copy.
  const caps = {protocolVersion:1,os:'linux',osUser:'dev',terminalEnabled:true,terminalControl:true,healthEnabled:true,readiness:'ready',launch:true,tools:['claude']}
  const copy = {id:'fpc',host:'vm-a',machine:'vm-a41f',dir:'/home/ubuntu/reet/repos/site',name:'site',isRepo:true,baseBranch:'',worktreeDefault:'inherit',defaultTool:'',defaultModel:'',hasStarterPrompt:false,note:'',position:0,createdAt:1,updatedAt:1,version:4,temporary:true}
  for (const [width, theme] of [[390,'dark'],[1440,'light']]) {
    const deletes = []
    let projects = [copy]
    // Tall enough that the card's menu opens inside the page.
    const {page, context, errors} = await openWorkspace(browser, {width, height:1100, theme, touch:width<=800, routes:{
      '/api/v2/terminal/machines':{machines:[{agentId:'vm-a',host:'vm-a41f',ready:true,serverEnabled:true,capabilities:caps}]},
      '/api/v2/terminal/sessions':{sessions:[]},
      '/api/v2/folder-projects':() => ({projects, savedWaiting:0}),
      '/api/v2/folder-projects/fpc':request => {
        if (request.method() !== 'DELETE') return copy
        const body = request.postData() ? request.postDataJSON() : null
        deletes.push({body, match:request.headers()['if-match']})
        if (!body?.discard_work) return failed
        projects = []
        return {ok:true, message:`Project removed, and its reet microVM with the work that never came back to ${folder}.`}
      },
    }})
    try {
      await page.addInitScript(() => localStorage.setItem('reet.rail.collapsed', '0'))
      // A phone has the rail on the Sessions list; a desktop on Home.
      await page.goto(width <= 800 ? `${base}/sessions?view=list` : base)
      await page.getByRole('button', {name:'More for site', exact:true}).first().click()
      await page.getByRole('menuitem', {name:'Remove from reet', exact:true}).click()
      await page.getByRole('dialog', {name:'Remove site from reet?', exact:true}).getByRole('button', {name:'Remove from reet'}).click()
      const lose = page.getByRole('dialog', {name:'Remove site and lose its work?'})
      await expect(lose).toContainText(why)
      await expect(lose).toContainText(`Removing it now destroys its reet microVM and loses the work in it that never came back to ${folder}. It cannot be undone.`)
      const button = lose.getByRole('button', {name:'Remove and lose its work'})
      if (width === 390) await settled(lose)
      if (width === 390) expect((await button.boundingBox()).height).toBeGreaterThanOrEqual(44)
      expect(await page.evaluate(roomy)).toBe(true)
      expect(deletes).toEqual([{body:null, match:'"4"'}])
      await button.click()
      await expect(page.getByText(`Project removed, and its reet microVM with the work that never came back to ${folder}.`, {exact:true})).toBeVisible()
      expect(deletes.at(-1)).toEqual({body:{discard_work:true}, match:'"4"'})
      await expect(page.getByRole('button', {name:'More for site', exact:true})).toHaveCount(0)
      expect(errors).toEqual([])
    } finally { await context.close() }
  }
  console.log('vm lose work e2e passed')
} finally { await browser.close() }

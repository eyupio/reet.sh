import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { openWorkspace, machineWith } from './helpers/workspace.mjs'

// What a machine says about hosting VMs is shown on its card, in its own words and as text.
const browser = await chromium.launch({ headless: true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox'] })
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS
const data = machineWith('studio', [])
const sync = {...data, agents:[{id:'machine-studio',host:'studio',lastSeen:Date.now(),paused:false}], targets:[],jobs:[],runs:[]}
const limits = {maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20}
const markup = '<img src=x onerror="window.__vmHostRan=1"> passt is not installed.'
const reports = {
  can: {...limits, templateAt:Math.floor(Date.now()/1000)-3*86400, signIns:['ANTHROPIC_API_KEY','GH_TOKEN']},
  cannot: {...limits, missing:['This user cannot open /dev/kvm. Root must add the user to the group that owns it once (usually: usermod -aG kvm USER), then log in again.', markup, 'There is no template yet at /home/dev/.reet/vms/template.qcow2. reet agent vm prepare makes one.']},
  off: undefined,
  // An older reet, or one with terminal access off, says nothing about VMs at all; nor does the card.
  silent: undefined,
  // VMs need Linux: a machine on another system says that and no more.
  mac: undefined,
}
// A machine that is not connected cannot say what is true now, so its last report is not shown.
reports.away = reports.can
// Nor is one that sent no report said to have VMs off: it is not there to say.
reports.gone = undefined
const away = which => which==='away' || which==='gone'
// VMs are listed apart from the machines. A host's are named on its card, connected or not; another host's are not,
// and no VM has a card of its own.
const vms = [
  {id:'vm-b',host:'vm-9c02.studio',parentId:'machine-studio',lastSeen:Date.now(),paused:false},
  {id:'vm-x',host:'vm-77d0.homelab',parentId:'machine-homelab',lastSeen:Date.now(),paused:false},
  {id:'vm-a',host:'vm-a41f.studio',parentId:'machine-studio',lastSeen:Date.now(),paused:false},
]
const withVMs = which => which==='can' || which==='away'
try {
  if(shots) await mkdir(shots,{recursive:true})
  for (const [width,theme,which] of [[390,'light','cannot'],[390,'dark','can'],[1440,'light','can'],[1440,'dark','cannot'],[1440,'light','off'],[390,'dark','off'],[1440,'light','silent'],[390,'light','mac'],[390,'light','away'],[1440,'light','gone']]) {
    const {page,context,errors}=await openWorkspace(browser,{width,height:900,theme,touch:width<=800,sync:withVMs(which)?{...sync,vms}:sync,routes:{
      '/api/v2/machines/health':{serverNow:Date.now(),machines:[{agentId:'machine-studio',host:'studio',state:away(which)?'disconnected':'connected',capabilities:{vmHost:reports[which],os:which==='mac'?'darwin':'linux',...(which==='silent'?{}:{vmEnd:true})},
        connection:{connected:!away(which),reportFresh:true,reportAt:Date.now(),report:{scope:'host',memory:{},disk:{}}}}]},
    }})
    try {
      await page.goto(`${base}/machines`)
      await expect(page.getByRole('heading',{name:'studio'}).first()).toBeVisible()
      if(which==='can') {
        await expect(page.getByText('Can run VMs · template made 3 days ago',{exact:true})).toBeVisible()
        await expect(page.getByText('Up to 2 VMs at once, each with 2 CPUs, 4 GiB of memory and a disk of up to 20 GiB. Each VM is handed ANTHROPIC_API_KEY and GH_TOKEN when it starts.',{exact:true})).toBeVisible()
        await expect(page.getByText('reet agent vm status')).toHaveCount(0)
      } else if(which==='cannot') {
        await expect(page.getByText('Cannot run VMs yet',{exact:true})).toBeVisible()
        await expect(page.getByText(/usermod -aG kvm USER/)).toBeVisible()
        // A reason is the machine's own text: it is shown as it is and never becomes markup.
        await expect(page.getByText(markup,{exact:true})).toBeVisible()
        expect(await page.evaluate(()=>window.__vmHostRan)).toBeUndefined()
        // What is missing is fixed a step at a time by the set-up, which the card names.
        await expect(page.getByText('reet agent vm setup',{exact:true})).toBeVisible()
        await expect(page.getByText(/Up to 2 VMs/)).toHaveCount(0)
      } else if(which==='off') {
        // VMs are off until the machine's owner turns them on, on the machine: the card says so, and how.
        await expect(page.getByText('VMs off',{exact:true})).toBeVisible()
        const how=page.locator('.vm-host details')
        await expect(how.getByText('reet agent vm setup',{exact:true})).toBeHidden()
        await how.locator('summary').click()
        await expect(how.locator('summary')).toHaveText('How to turn on')
        await expect(how.getByText('reet agent vm setup',{exact:true})).toBeVisible()
        await expect(how.getByText('reet agent vm prepare --agent claude',{exact:true})).toBeVisible()
        if(width<=800) expect((await how.locator('summary').boundingBox()).height,'How to turn on height').toBeGreaterThanOrEqual(44)
        await expect(page.getByText(/Can run VMs|Cannot run VMs/)).toHaveCount(0)
      } else if(which==='mac') {
        await expect(page.getByText('No VMs: they need Linux',{exact:true})).toBeVisible()
        await expect(page.locator('.vm-host details')).toHaveCount(0)
      } else {
        await expect(page.getByText(/run VMs|VMs off|No VMs/)).toHaveCount(0)
        await expect(page.locator('.vm-host:not(.vm-list)')).toHaveCount(0)
        await expect(page.getByText(/run VMs/)).toHaveCount(0)
      }
      if(withVMs(which)) {
        await expect(page.getByText('2 VMs',{exact:true})).toBeVisible()
        await expect(page.locator('.vm-list li .vm-name')).toHaveText(['vm-9c02','vm-a41f'])
        await expect(page.getByText(/vm-77d0/)).toHaveCount(0)
        await expect(page.getByRole('heading',{name:/^vm-/})).toHaveCount(0)
      } else {
        await expect(page.locator('.vm-list')).toHaveCount(0)
      }
      // Nothing on the card is wider than the page, however long a reason is.
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth)).toBe(true)
      if(shots) await page.screenshot({path:`${shots}/vm-host-${which}-${width}-${theme}.png`,fullPage:true})
      expect(errors).toEqual([])
    } finally { await context.close() }
  }
  // A VM is destroyed from its host's card: asked about first, and what the host refuses is said.
  const body = "This deletes the VM's disk on studio. Work on it that was not pushed is lost, and it cannot be undone."
  const busy = 'studio is busy with another VM. Try again in a moment.'
  for (const [width,theme] of [[390,'light'],[1440,'dark']]) {
    const asked=[]
    let refuse=true
    const {page,context,errors}=await openWorkspace(browser,{width,height:900,theme,touch:width<=800,sync:{...sync,vms},routes:{
      '/api/v2/machines/health':{serverNow:Date.now(),machines:[{agentId:'machine-studio',host:'studio',state:'connected',capabilities:{vmHost:reports.can},
        connection:{connected:true,reportFresh:true,reportAt:Date.now(),report:{scope:'host',memory:{},disk:{}}}}]},
      '/api/v2/sync/agents':request=>{asked.push(request.postDataJSON());return refuse?{status:409,json:{error:busy}}:{...sync,vms:vms.filter(vm=>vm.id!=='vm-a')}},
    }})
    try {
      await page.goto(`${base}/machines`)
      const destroy=page.getByRole('button',{name:'Destroy vm-a41f on studio'})
      await expect(destroy).toBeVisible()
      await expect(page.getByRole('button',{name:/^Destroy vm-/})).toHaveCount(2)
      if(width===390) expect((await destroy.boundingBox()).height).toBeGreaterThanOrEqual(44)
      const dialog=page.getByRole('dialog',{name:'Destroy vm-a41f on studio?'})
      // Cancelling asks nothing.
      await destroy.click()
      await expect(dialog.getByText(body,{exact:true})).toBeVisible()
      if(shots) await page.screenshot({path:`${shots}/vm-destroy-${width}-${theme}.png`,fullPage:true})
      await dialog.getByRole('button',{name:'Cancel'}).click()
      await expect(dialog).toHaveCount(0)
      expect(asked).toEqual([])
      // What the host refuses is said, and the VM stays listed.
      await destroy.click()
      await dialog.getByRole('button',{name:'Destroy VM'}).click()
      await expect(page.getByText(busy,{exact:true})).toBeVisible()
      expect(asked).toEqual([{id:'vm-a',action:'destroy'}])
      await expect(page.locator('.vm-list li')).toHaveCount(2)
      // Destroyed, it is no longer listed.
      refuse=false
      await destroy.click()
      await dialog.getByRole('button',{name:'Destroy VM'}).click()
      await expect(page.getByText('Destroyed vm-a41f on studio.',{exact:true})).toBeVisible()
      expect(asked).toEqual([{id:'vm-a',action:'destroy'},{id:'vm-a',action:'destroy'}])
      await expect(page.locator('.vm-list li')).toHaveCount(1)
      await expect(page.getByText('vm-9c02',{exact:true})).toBeVisible()
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth)).toBe(true)
      expect(errors).toEqual([])
    } finally { await context.close() }
  }
  // A kept VM: shut down with its disk because it holds work. Its row says so and why, and it is started again, or
  // destroyed, from there.
  const why = 'studio has 2 commits in acme/app that were not pushed.'
  const kept = vms.map(vm=>vm.id==='vm-a'?{...vm,keptAt:Math.floor(Date.now()/1000),keptBecause:why,keptBytes:1288490189}:vm)
  const off = 'studio is not connected, so vm-a41f cannot be started from here. Connect it, or run reet agent vm start vm-a41f on it.'
  for (const [width,theme] of [[1440,'light'],[390,'dark']]) {
    const asked=[]
    let refuse=true
    const {page,context,errors}=await openWorkspace(browser,{width,height:900,theme,touch:width<=800,sync:{...sync,vms:kept},routes:{
      '/api/v2/machines/health':{serverNow:Date.now(),machines:[{agentId:'machine-studio',host:'studio',state:'connected',capabilities:{vmHost:reports.can},
        connection:{connected:true,reportFresh:true,reportAt:Date.now(),report:{scope:'host',memory:{},disk:{}}}}]},
      '/api/v2/sync/agents':request=>{asked.push(request.postDataJSON());return refuse?{status:409,json:{error:off}}:{...sync,vms}},
    }})
    try {
      await page.goto(`${base}/machines`)
      const row=page.locator('.vm-list li').filter({hasText:'vm-a41f'})
      await expect(row.getByText('kept · 1.2 GiB',{exact:true})).toBeVisible()
      await expect(row.getByText(why,{exact:true})).toBeVisible()
      // Only a kept VM is started again from here.
      const start=page.getByRole('button',{name:'Start vm-a41f on studio again'})
      await expect(start).toHaveText('Start it again')
      await expect(page.getByRole('button',{name:/^Start vm-/})).toHaveCount(1)
      await expect(page.getByText(/^kept/)).toHaveCount(1)
      const destroy=page.getByRole('button',{name:'Destroy vm-a41f on studio'})
      if(width===390) for(const b of [start,destroy]) expect((await b.boundingBox()).height).toBeGreaterThanOrEqual(44)
      if(shots) await page.screenshot({path:`${shots}/vm-kept-${width}-${theme}.png`,fullPage:true})
      // Destroying a kept VM says what would be lost with it.
      await destroy.click()
      const dialog=page.getByRole('dialog',{name:'Destroy vm-a41f on studio?'})
      await expect(dialog.getByText(`${body} reet kept it because: ${why}`,{exact:true})).toBeVisible()
      await dialog.getByRole('button',{name:'Cancel'}).click()
      expect(asked).toEqual([])
      // What the controller refuses is said, and the VM stays kept.
      await start.click()
      await expect(page.getByText(off,{exact:true})).toBeVisible()
      expect(asked).toEqual([{id:'vm-a',action:'start'}])
      await expect(row.getByText('kept · 1.2 GiB',{exact:true})).toBeVisible()
      // Started, it is a VM like the other again.
      refuse=false
      await start.click()
      await expect(page.getByText('Started vm-a41f on studio again.',{exact:true})).toBeVisible()
      await expect(page.getByText(/^kept/)).toHaveCount(0)
      await expect(page.getByRole('button',{name:/^Start vm-/})).toHaveCount(0)
      await expect(page.locator('.vm-list li')).toHaveCount(2)
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth)).toBe(true)
      expect(errors).toEqual([])
    } finally { await context.close() }
  }
  // A template that lacks agents the machine has says which, why the machine's own rebuild failed, and offers to add
  // them now, with the command to run on the machine.
  const lacking = {...reports.can, agents:['claude'], lacks:['codex','opencode'], rebuildFailed:'The template could not be made again: KVM is off.'}
  for (const [width,theme] of [[390,'light'],[1440,'dark']]) {
    const asked=[]
    const {page,context,errors}=await openWorkspace(browser,{width,height:900,theme,touch:width<=800,sync,routes:{
      '/api/v2/machines/health':{serverNow:Date.now(),machines:[{agentId:'machine-studio',host:'studio',state:'connected',capabilities:{vmHost:lacking,vmTemplate:true,os:'linux',vmEnd:true},
        connection:{connected:true,reportFresh:true,reportAt:Date.now(),report:{scope:'host',memory:{},disk:{}}}}]},
      '/api/v2/sync/agents':request=>{asked.push(request.postDataJSON());return sync},
    }})
    try {
      await page.goto(`${base}/machines`)
      await expect(page.getByText('The template lacks Codex and OpenCode, which this machine has.',{exact:true})).toBeVisible()
      await expect(page.getByText(/Its template has Claude Code\./)).toBeVisible()
      await expect(page.getByText(lacking.rebuildFailed,{exact:true})).toBeVisible()
      await expect(page.getByText('reet agent vm prepare',{exact:true})).toBeVisible()
      const add=page.getByRole('button',{name:'Add them now'})
      if(width===390) expect((await add.boundingBox()).height).toBeGreaterThanOrEqual(44)
      if(shots) await page.screenshot({path:`${shots}/vm-lacks-${width}-${theme}.png`,fullPage:true})
      await add.click()
      await expect(page.getByText('studio is making its template again. It takes several minutes; this card says when it is done.',{exact:true})).toBeVisible()
      expect(asked).toEqual([{id:'machine-studio',action:'template'}])
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth)).toBe(true)
      expect(errors).toEqual([])
    } finally { await context.close() }
  }
  // With no agent missing, as after an update, a rebuild that failed is still said, and offered.
  {
    const asked=[], failed={...reports.can, agents:['claude'], rebuildFailed:lacking.rebuildFailed}
    const {page,context,errors}=await openWorkspace(browser,{width:390,height:900,theme:'dark',touch:true,sync,routes:{
      '/api/v2/machines/health':{serverNow:Date.now(),machines:[{agentId:'machine-studio',host:'studio',state:'connected',capabilities:{vmHost:failed,vmTemplate:true,os:'linux',vmEnd:true},
        connection:{connected:true,reportFresh:true,reportAt:Date.now(),report:{scope:'host',memory:{},disk:{}}}}]},
      '/api/v2/sync/agents':request=>{asked.push(request.postDataJSON());return sync},
    }})
    try {
      await page.goto(`${base}/machines`)
      await expect(page.getByText('New VMs are made from the template it already has.',{exact:true})).toBeVisible()
      await expect(page.getByText(failed.rebuildFailed,{exact:true})).toBeVisible()
      const again=page.getByRole('button',{name:'Make it again now'})
      expect((await again.boundingBox()).height).toBeGreaterThanOrEqual(44)
      if(shots) await page.screenshot({path:`${shots}/vm-rebuild-failed.png`,fullPage:true})
      await again.click()
      await expect(page.getByText(/^studio is making its template again\./)).toBeVisible()
      expect(asked).toEqual([{id:'machine-studio',action:'template'}])
      expect(errors).toEqual([])
    } finally { await context.close() }
  }
  // While the machine makes it again, that is said and nothing is offered; a reet from before this has no button.
  for (const [vmHost,vmTemplate,line] of [[{...reports.can, agents:['claude'], lacks:['codex'], rebuilding:true},true,'Adding Codex to the template now. A VM started before that is done does not have it.'],
    [{...reports.can, lacks:['codex']},false,'The template lacks Codex, which this machine has.']]) {
    const {page,context,errors}=await openWorkspace(browser,{width:1440,height:900,theme:'light',sync,routes:{
      '/api/v2/machines/health':{serverNow:Date.now(),machines:[{agentId:'machine-studio',host:'studio',state:'connected',capabilities:{vmHost,vmTemplate,os:'linux',vmEnd:true},
        connection:{connected:true,reportFresh:true,reportAt:Date.now(),report:{scope:'host',memory:{},disk:{}}}}]},
    }})
    try {
      await page.goto(`${base}/machines`)
      await expect(page.getByText(line,{exact:true})).toBeVisible()
      await expect(page.getByRole('button',{name:/now$/})).toHaveCount(0)
      await expect(page.getByText('reet agent vm prepare',{exact:true})).toHaveCount(vmTemplate?0:1)
      expect(errors).toEqual([])
    } finally { await context.close() }
  }
  // How many microVMs run is on the row and the card, and the limit is raised from there: only what was changed is sent.
  for (const [width,theme] of [[390,'light'],[1440,'dark'],[1440,'light']]) {
    const asked=[]
    const {page,context,errors}=await openWorkspace(browser,{width,height:900,theme,touch:width<=800,sync,routes:{
      '/api/v2/machines/health':{serverNow:Date.now(),machines:[{agentId:'machine-studio',host:'studio',state:'connected',capabilities:{vmHost:{...reports.can,running:2},vmLimits:true,os:'linux',vmEnd:true},
        connection:{connected:true,reportFresh:true,reportAt:Date.now(),report:{scope:'host',cpuPercent:{value:25},memory:{totalBytes:{value:100},availableBytes:{value:50}},disk:{totalBytes:{value:100},availableBytes:{value:23}}}}}]},
      '/api/v2/sync/agents':request=>{asked.push(request.postDataJSON());return sync},
    }})
    try {
      await page.goto(`${base}/machines`)
      await expect(page.locator('.meters .high').getByText('2 of 2',{exact:true})).toBeVisible()
      await expect(page.getByText('All microVM places in use',{exact:true})).toBeVisible()
      await expect(page.getByText('2 of 2 microVMs running. Another cannot start until one ends or the limit is raised.',{exact:true})).toBeVisible()
      await page.getByRole('button',{name:'Change limits'}).click()
      const save=page.getByRole('button',{name:'Save limits'})
      await expect(save).toBeDisabled()
      await page.getByLabel('VMs at once').fill('4')
      if(width===390) expect((await save.boundingBox()).height).toBeGreaterThanOrEqual(44)
      if(shots) await page.screenshot({path:`${shots}/vm-limits-${width}-${theme}.png`,fullPage:true})
      await save.click()
      await expect(page.getByText('Changed the VM limits on studio.',{exact:true})).toBeVisible()
      expect(asked).toEqual([{id:'machine-studio',action:'limits',limits:{maxVMs:4}}])
      await expect(save).toHaveCount(0)
      await expect(page.getByText('2 of 4 microVMs running',{exact:true})).toBeVisible()
      await expect(page.getByText('All microVM places in use')).toHaveCount(0)
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth)).toBe(true)
      expect(errors).toEqual([])
    } finally { await context.close() }
  }
  console.log('machine vm host e2e passed')
} finally { await browser.close() }

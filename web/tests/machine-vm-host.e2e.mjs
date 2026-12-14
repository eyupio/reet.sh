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
}
// A machine that is not connected cannot say what is true now, so its last report is not shown.
reports.away = reports.can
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
  for (const [width,theme,which] of [[390,'light','cannot'],[390,'dark','can'],[1440,'light','can'],[1440,'dark','cannot'],[1440,'light','off'],[390,'light','away']]) {
    const {page,context,errors}=await openWorkspace(browser,{width,height:900,theme,touch:width<=800,sync:withVMs(which)?{...sync,vms}:sync,routes:{
      '/api/v2/machines/health':{serverNow:Date.now(),machines:[{agentId:'machine-studio',host:'studio',state:which==='away'?'disconnected':'connected',capabilities:{vmHost:reports[which]},
        connection:{connected:which!=='away',reportFresh:true,reportAt:Date.now(),report:{scope:'host',memory:{},disk:{}}}}]},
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
        await expect(page.getByText('reet agent vm status',{exact:true})).toBeVisible()
        await expect(page.getByText(/Up to 2 VMs/)).toHaveCount(0)
      } else {
        await expect(page.getByText(/run VMs/)).toHaveCount(0)
      }
      if(withVMs(which)) {
        await expect(page.getByText('2 VMs',{exact:true})).toBeVisible()
        await expect(page.locator('.vm-list li')).toHaveText(['vm-9c02','vm-a41f'])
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
  console.log('machine vm host e2e passed')
} finally { await browser.close() }

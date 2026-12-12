import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { openWorkspace, machineWith } from './helpers/workspace.mjs'

const browser = await chromium.launch({ headless: true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox'] })
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS
const data = machineWith('studio', [])
const sync = {...data, agents:[{id:'machine-studio',host:'studio',lastSeen:Date.now(),paused:false}], targets:[],jobs:[],runs:[]}
const token = 'a'.repeat(80)
const candidate = {name:'.opencode-abcdef0123456789.part',bytes:1024*1024,modifiedAt:Date.now()-172800000}
try {
  if(shots) await mkdir(shots,{recursive:true})
  for (const [width,theme,applyState] of [[320,'light','applied'],[390,'dark','applied'],[800,'light','applied'],[1440,'light','expired']]) {
    let requests=[], reviews=0
    const {page,context,errors}=await openWorkspace(browser,{width,height:width===800?1280:812,theme,touch:width<=800,sync,routes:{
      '/api/v2/machines/health':{serverNow:Date.now(),machines:[{agentId:'machine-studio',host:'studio',state:'connected',capabilities:{diskCleanup:true},storage:[{id:'home',home:true,pressure:'low',growthSince:Date.now()-900000,growthBytes:2**30,bytes:{availableBytes:{value:8*2**30},totalBytes:{value:100*2**30}}}],
        connection:{connected:true,reportFresh:width!==320,reportAt:Date.now(),report:{scope:'host',memory:{},disk:{}}}}]},
      '/api/v2/machines/machine-studio/disk-cleanup':r=>{
        if(r.method()==='POST') {
          requests.push(r.postDataJSON())
          return applyState==='expired'?{state:'expired'}:{state:'applied',removed:1,removedBytes:candidate.bytes,freeBefore:10485760,freeAfter:11534336}
        }
        reviews++
        return reviews>1?{state:'preview',candidates:[]}:{state:'preview',token,candidates:[candidate],retainedBytes:2048,goCaches:[{kind:'build',path:'/home/dev/.cache/go-build',state:'partial',bytes:2*1024**3},{kind:'modules',state:'measured',bytes:1024**3}]}
      }
    }})
    try {
      await page.goto(`${base}/machines`)
      const open=page.getByRole('button',{name:'Review disk space',exact:true})
      await open.click()
      const dlg=page.getByRole('dialog',{name:'Review disk space'})
      await expect(dlg.getByText(candidate.name,{exact:true})).toBeVisible()
      await expect(dlg.getByText('2.0 KiB of recent downloads kept for retry.')).toBeVisible()
      await expect(dlg.getByText('Go build cache',{exact:true})).toBeVisible()
      await expect(dlg.getByText('At least 2.0 GiB',{exact:true})).toBeVisible()
      await expect(dlg.getByText('Go module cache',{exact:true})).toBeVisible()
      await dlg.getByText('Filesystems',{exact:true}).click()
      await expect(dlg.getByText(/Space may run out in about 2 h/)).toHaveCount(width===320?0:1)
      await dlg.getByText('Plan an Ubuntu cleanup').click()
      await expect(dlg.getByText('About 1.0 GiB potentially reclaimable')).toBeVisible()
      await expect(dlg.getByText('At least 2.0 GiB measured')).toBeVisible()
      await dlg.getByText('Plan an Ubuntu cleanup').click()
      expect(requests).toEqual([])
      if(shots)await page.screenshot({path:`${shots}/disk-review-${width}.png`})
      await dlg.getByRole('button',{name:'Remove expired downloads…'}).click()
      await expect(dlg.getByRole('button',{name:'Keep downloads'})).toBeFocused()
      await dlg.getByRole('button',{name:'Keep downloads'}).click()
      expect(requests).toEqual([])
      await dlg.getByRole('button',{name:'Remove expired downloads…'}).click()
      await dlg.getByRole('button',{name:'Confirm removal'}).click()
      expect(requests).toEqual([{token}])
      if(applyState==='applied') await expect(dlg.getByText(/Removed 1 download/)).toBeVisible()
      else await expect(dlg.getByText(/review expired/)).toBeVisible()
      await dlg.getByRole('button',{name:'Check again'}).click()
      await expect(dlg.getByText('No expired downloads to remove.')).toBeVisible()
      await dlg.getByText('Plan an Ubuntu cleanup').click()
      const copy = dlg.getByRole('button',{name:'Copy cleanup commands'})
      await expect(copy).toHaveCount(0)
      await dlg.getByRole('checkbox',{name:/APT downloads/}).check()
      await expect(dlg.locator('pre').last()).toHaveText('sudo apt-get clean')
      await expect(copy).toBeVisible()
      expect(await dlg.evaluate(el=>el.scrollWidth <= el.clientWidth)).toBe(true)
      expect(requests).toHaveLength(1)
      await dlg.getByRole('button',{name:'Close Review disk space'}).click()
      await expect(open).toBeFocused()
      expect(errors).toEqual([])
    } finally { await context.close() }
  }
} finally { await browser.close() }

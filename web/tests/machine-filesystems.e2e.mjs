import { chromium, expect } from '@playwright/test'
import { openWorkspace, machineWith } from './helpers/workspace.mjs'
import { mkdir } from 'node:fs/promises'

const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const capture = process.env.REET_UI_SCREENSHOTS
const gib = 2 ** 30
const caps = (total, free) => ({totalBytes:{value:total},availableBytes:{value:free}})
const studio = machineWith('studio', [])
const sync = {...studio, agents:[{id:'machine-studio',host:'studio',lastSeen:Date.now(),autoUpdate:false,paused:false}], targets:[],jobs:[],runs:[],updateJobs:[]}
const healthy = {id:'home',home:true,data:true,bytes:caps(100*gib,40*gib),pressure:'normal'}
const full = {id:'projects',projects:true,worktrees:true,path:'/srv/builds/a-long-project-folder-that-must-wrap-on-mobile',bytes:caps(100*gib,32*gib),inodes:caps(10000,0),pressure:'critical',growthBytes:4*gib,growthSince:Date.now()-900000}

try {
  if(capture) await mkdir(capture,{recursive:true})
  for (const [width, theme, stale] of [[320,'light',false],[390,'dark',false],[1440,'light',true]]) {
    const now = Date.now()
    const {page, context, errors} = await openWorkspace(browser, {width,touch:width<500,theme,sync,routes:{
      '/api/v2/machines/health':{serverNow:now,controllerStorage:{at:now,scope:'host',filesystems:[{...healthy,home:false}]},machines:[{
        agentId:'machine-studio',host:'studio',state:stale?'unreachable':'connected',storage:[healthy,full],
        connection:{connected:!stale, reportFresh:!stale,reportAt:now-(stale?180000:0),missedProbes:0,reconnects:0,path:'private',
          report:{scope:'container',disk:healthy.bytes,memory:caps(1000,400),cpuPercent:{value:10},hostUptimeSeconds:{value:100}}}
      }]}
    }})
    try {
      await page.goto(`${base}/machines`)
      await expect(page.getByText('Reet controller storage',{exact:true})).toBeVisible()
      const summary=page.locator('summary').filter({hasText:'Filesystems'})
      await expect(summary).toContainText(stale?'Last known':'Critical')
      await expect(summary).toContainText('Container view')
      if(width<500) expect((await summary.boundingBox()).height).toBeGreaterThanOrEqual(44)
      await summary.focus()
      await page.keyboard.press('Enter')
      await expect(page.getByText(full.path,{exact:true})).toBeVisible()
      await expect(page.getByText(/No inodes free/).last()).toBeVisible()
      if(!stale) await expect(page.getByText(/Free space down 4.0 GiB/)).toBeVisible()
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
      if(capture) await page.screenshot({path:`${capture}/filesystems-${width}.png`,fullPage:true})
      expect(errors).toEqual([])
    } finally { await context.close() }
  }
} finally { await browser.close() }

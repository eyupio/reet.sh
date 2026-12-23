// The floating Ask Gaffer button on a long Machines page: wherever the page is scrolled to, it rests on no button of a
// machine's row. A closed "More options" menu's items still report a box under their row; counting those as obstacles
// used to push the button up onto the menu's own button.
import { chromium, expect } from '@playwright/test'
import { openWorkspace } from './helpers/workspace.mjs'
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173'
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const now=Date.now()
const hosts=Array.from({length:12},(_,i)=>`studio-${String(i).padStart(2,'0')}`)
const scope=host=>({id:`scope-${host}`,host,name:host,kind:'agent',agent:'agents',project:'',complete:true,scannedAt:now,lastSeen:now,skills:[],skillCount:1,os:'linux',arch:'amd64',version:'dev'})
const machines=hosts.map(host=>({host,groups:[scope(host)],skillCount:2}))
const agents=hosts.map((host,i)=>({id:`agent-${i}`,host,version:'dev',paused:false,autoUpdate:false,lastSeen:now}))
const sync={environments:hosts.map(scope),machines,agents,targets:[],jobs:[],runs:[],updateJobs:[]}
// The row's own controls the button sits on: visible ones only, as a person would find them.
const covered=page=>page.evaluate(()=>{
  const launcher=document.querySelector('.gaffer-launcher');if(!launcher)return ['no launcher']
  const b=launcher.getBoundingClientRect()
  return [...document.querySelectorAll('.machine :is(.quick, .sync-menu, .acts) :is(button, a[href], summary)')].filter(e=>e.checkVisibility())
    .filter(e=>{const r=e.getBoundingClientRect();return r.width&&r.height&&r.left<b.right&&r.right>b.left&&r.top<b.bottom&&r.bottom>b.top})
    .map(e=>(e.getAttribute('aria-label')||e.textContent).trim())
})
try {
  for(const [width,height,theme,touch] of [[1440,900,'light',false],[390,844,'dark',true]]){
    const w=await openWorkspace(browser,{width,height,theme,touch,inventory:{environments:sync.environments,machines},sync})
    try {
      const page=w.page
      await page.goto(base+'/machines')
      await expect(page.locator('article.machine')).toHaveCount(12)
      await expect(page.locator('.gaffer-launcher')).toBeVisible()
      const tall=await page.evaluate(()=>document.documentElement.scrollHeight)
      // Every 97 px down the page, which lands the button's resting place on each part of a card in turn.
      for(let y=0;y<tall;y+=97){
        await page.evaluate(to=>window.scrollTo(0,to),y)
        await expect.poll(()=>covered(page),{message:`${width}px, scrolled to ${y}`}).toEqual([])
      }
    } finally { await w.page.context().close() }
  }
  console.log('launcher-rows: the Ask Gaffer button rests on no machine row button at 1440 and 390 px, at any scroll position')
} finally { await browser.close() }

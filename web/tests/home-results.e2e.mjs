import {chromium,expect} from '@playwright/test'
import {mkdir} from 'node:fs/promises'
import {openWorkspace} from './helpers/workspace.mjs'

// Continue working says what a session that is no longer working means for its result: a finished agent is not a
// checked result, a failed or ended session is said plainly, and Factory work points to its review. The way to older
// history is always there, and the list is the same after a reload.
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173',shots=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-home-results'
await mkdir(shots,{recursive:true})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const MIN=60000,now=Date.now(),oid='e'.repeat(32)
const row={agentId:'a1',tool:'claude',model:'m',structured:true,createdAt:now-3*3600000,exitCode:null,dir:'/work/billing',projectId:'p1',attentionSource:'chat',changedSinceSeen:false}
const sessions=[
 {...row,id:'done',title:'Explain how to run the tests',state:'running',attention:'quiet',completedAt:now-5*MIN,updatedAt:now-5*MIN,promptExcerpt:'Explain how to run this project’s tests.'},
 {...row,id:'broke',title:'Speed up the runner pool',state:'exited',exitCode:2,attention:'failed',attentionSource:'terminal',updatedAt:now-10*MIN},
 {...row,id:'gone',title:'Tidy the README',state:'ended',updatedAt:now-20*MIN},
 {...row,id:'fs',title:'Export API · code',state:'running',attention:'finished',updatedAt:now-30*MIN},
]
const outcome={id:oid,revision:2,objective:'Ship CSV export for billing.',state:'settled',note:'',agentId:'a1',projectId:'p1',projectName:'billing',dir:'/work/billing',tool:'claude',maxReviews:12,hours:24,createdAt:now-7200000,updatedAt:now,sessions:[
 {key:'a',title:'Export API',prompt:'p',state:'delivery_review',sessionState:'running',note:'',sessionId:'fs',updatedAt:now,stage:1,stages:[{kind:'code',tool:'claude',model:'',state:'done',sessionId:'fs'},{kind:'review',tool:'claude',model:'',state:'pending'}]}]}
const project={id:'p1',host:'a1',machine:'Workshop',dir:'/work/billing',name:'billing',isRepo:true,baseBranch:'',worktreeDefault:'',colour:'',position:0,version:1,createdAt:now,updatedAt:now}
const machine={agentId:'a1',host:'Workshop',ready:true,serverEnabled:true,capabilities:{protocolVersion:1,terminalControl:true,terminalEnabled:true,readiness:'ready',os:'linux',launch:true,tools:['claude'],agentsV2:true,acp:true}}
try{
 for(const [width,theme] of [[1440,'light'],[390,'dark']]){
  const w=await openWorkspace(browser,{width,height:900,theme,touch:width<1000,terminalStatus:{configured:true,available:true},terminalMachines:[machine],routes:{
   '/api/v2/terminal/sessions':{sessions},'/api/v2/session-backlog':{drafts:[]},'/api/v2/folder-projects':{projects:[project],savedWaiting:0},
   '/api/v2/machines/health':{serverNow:now,machines:[{...machine,state:'connected'}]},'/api/v2/gaffer/outcomes':()=>({outcomes:[outcome]}),
  }})
  const writes=[];w.page.on('request',r=>{if(new URL(r.url()).pathname.startsWith('/api/')&&r.method()!=='GET')writes.push(r.url())})
  try{
   const page=w.page
   for(const pass of ['first','reloaded']){
    if(pass==='first')await page.goto(base+'/');else await page.reload()
    await expect(page.getByRole('button',{name:'Continue working',exact:true})).toBeVisible()
    const view=page.getByRole('button',{name:'Continue working',exact:true})
    if(await view.getAttribute('aria-pressed')!=='true')await view.click()
    const flight=page.getByRole('region',{name:'Continue working',exact:true})
    await expect(flight.locator('.summary')).toHaveCount(4)
    const details=async(title,line)=>{
     await flight.getByRole('button',{name:`Show details for ${title}`,exact:true}).click()
     const box=flight.locator('li').filter({has:page.getByRole('button',{name:`Hide details for ${title}`,exact:true})}).locator('.item-details')
     await expect(box).toContainText(line)
     return box
    }
    const done=await details('Explain how to run the tests','The agent says it has finished. reet has not checked the result')
    await expect(done).toContainText('Asked: Explain how to run this project’s tests.')
    await expect(done.getByRole('link',{name:'Open session →'})).toHaveAttribute('href',/session=done/)
    await expect(done.getByRole('link',{name:'Review it in Factory →'})).toHaveCount(0)
    await details('Speed up the runner pool','It stopped before it finished.')
    await details('Tidy the README','The session has ended. It stays in your session history.')
    const factory=await details('Export API · code','Part of a Factory delivery. Factory reviews the result before it is accepted, and merging is a separate approval.')
    await expect(factory.getByRole('link',{name:'Review it in Factory →'})).toHaveAttribute('href',`/factory?pipeline=${oid}.a&review=1`)
    // Nothing here calls a stopped agent a success.
    await expect(flight).not.toContainText(/verified|succeeded/i)
    // Only four rows, and the way to older history is still offered: rows leave this list after a day.
    await expect(flight.getByRole('link',{name:'All session history →'})).toHaveAttribute('href','/sessions?view=list')
    await expect(flight.getByRole('button',{name:/^Show \d+ more$/})).toHaveCount(0)
    if(pass==='first')await page.screenshot({path:`${shots}/results-${width}-${theme}.png`,fullPage:true})
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
   }
   expect(writes).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 console.log('Home results: finished, failed, ended and Factory sessions each say what their result means, with the way to Factory review and older history, before and after a reload, at 1440 light and 390 dark.')
}finally{await browser.close()}

import {chromium,expect} from '@playwright/test'
import {mkdir} from 'node:fs/promises'
import {openWorkspace} from './helpers/workspace.mjs'

// Work a reet microVM brought back beside a project's folder waits in Home's Waiting for you as Changes ready: Merge, Keep
// branch (Keep patch) and Discard, and one Dismiss for a failure. A machine's refusal shows in place and the item stays.
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173',shots=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-project-work'
await mkdir(shots,{recursive:true})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const now=Date.now(),MIN=60000
const item=(vm,over={})=>({id:`a1/${vm}`,projectId:'p1',projectName:'billing',host:'a1',machine:'Workshop',dir:'/work/billing',vm,branch:`reet/vm-${vm}`,patch:'',files:3,names:['export.go','export_test.go','README.md'],failure:'',createdAt:now-20*MIN,...over})
const path=(vm,action)=>`/api/v2/project-work/${encodeURIComponent('a1/'+vm)}/${action}`
function fixture(){
 const box={items:[item('one'),item('two',{branch:'',patch:'/work/billing.reet-vm-two.patch',createdAt:now-10*MIN}),item('bad',{branch:'',failure:'The work could not be read. Start the VM again on Machines.',files:0,names:[],createdAt:now-5*MIN})],posted:[],refuse:false}
 const act=vm=>request=>{
  const action=new URL(request.url()).pathname.split('/').pop();box.posted.push(`${vm}/${action}`)
  if(box.refuse&&action==='merge')return{status:409,json:{error:'billing has changes to export.go. Commit or stash them first.',code:'project_work_refused',message:'billing has changes to export.go. Commit or stash them first.'}}
  box.items=box.items.filter(i=>i.id!==`a1/${vm}`);return{items:box.items}
 }
 const routes={
  '/api/v2/project-work':()=>({items:box.items}),
  '/api/v2/terminal/status':{configured:true,available:true,reason:''},
  '/api/v2/terminal/sessions':{sessions:[]},
  '/api/v2/terminal/machines':{machines:[{agentId:'a1',host:'Workshop',ready:true,serverEnabled:true,capabilities:{protocolVersion:1,os:'linux',osUser:'test',terminalEnabled:true,terminalControl:true,readiness:'ready'}}]},
  '/api/v2/projects':{projects:[]},
  '/api/v2/folder-projects':{projects:[{id:'p1',host:'a1',machine:'Workshop',dir:'/work/billing',name:'billing',isRepo:true,baseBranch:'',worktreeDefault:'',colour:'',position:0,version:1,createdAt:now,updatedAt:now}],savedWaiting:0},
  '/api/v2/settings/yolo':{allowed:false},
 }
 for(const vm of['one','two','bad'])for(const action of['merge','keep','discard'])routes[path(vm,action)]=act(vm)
 // Already merged from another page: the machine says 404 and the list no longer has it.
 routes[path('gone','merge')]=request=>{box.posted.push('gone/merge');box.items=box.items.filter(i=>i.id!=='a1/gone');return{status:404,json:{error:'That work is not waiting.'}}}
 return{routes,box}
}
async function open(width,theme){
 const f=fixture()
 const w=await openWorkspace(browser,{width,height:width<500?844:900,theme,touch:width<500,routes:f.routes})
 await w.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
 await w.page.goto(`${base}/`)
 return{...w,f}
}
const entries=page=>page.getByRole('region',{name:'Waiting for you',exact:true}).locator('.waiting-list > li')
try{
 for(const [width,theme] of [[1280,'light'],[1280,'dark'],[390,'light'],[390,'dark']]){
  const w=await open(width,theme),page=w.page
  try{
   await expect(entries(page)).toHaveCount(3)
   const branch=entries(page).filter({hasText:'reet/vm-one'}),patch=entries(page).filter({hasText:'.reet-vm-two.patch'}),bad=entries(page).filter({hasText:'could not be read'})
   await expect(branch.getByRole('heading',{name:'Changes ready'})).toBeVisible()
   await expect(branch).toContainText('billing on Workshop · reet/vm-one · 3 files changed')
   await expect(branch).toContainText('export.go, export_test.go, README.md')
   await expect(branch.getByRole('button')).toHaveText(['Merge','Keep branch','Discard'])
   await expect(patch.getByRole('button')).toHaveText(['Merge','Keep patch','Discard'])
   await expect(bad.getByRole('button')).toHaveText(['Dismiss'])
   await expect(page.getByRole('button',{name:'Needs you: 3',exact:true})).toBeVisible()
   if(width<500)for(const b of await branch.getByRole('button').all())expect((await b.boundingBox()).height).toBeGreaterThanOrEqual(44)
   expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
   await page.screenshot({path:`${shots}/project-work-${width}-${theme}.png`,fullPage:true})
   if(width===1280&&theme==='light'){
    // A machine's refusal shows on the item, which stays.
    w.f.box.refuse=true
    await branch.getByRole('button',{name:'Merge'}).click()
    await expect(branch.getByRole('alert')).toHaveText('billing has changes to export.go. Commit or stash them first.')
    await expect(entries(page)).toHaveCount(3)
    w.f.box.refuse=false
    // Merge posts to /merge and the entry leaves.
    await branch.getByRole('button',{name:'Merge'}).click()
    await expect(entries(page)).toHaveCount(2)
    expect(w.f.box.posted).toEqual(['one/merge','one/merge'])
    // Discard asks first; cancelling posts nothing.
    await patch.getByRole('button',{name:'Discard'}).click()
    await page.getByRole('dialog').getByRole('button',{name:'Cancel'}).click()
    expect(w.f.box.posted).toHaveLength(2)
    await patch.getByRole('button',{name:'Discard'}).click()
    await page.getByRole('dialog').getByRole('button',{name:'Discard'}).click()
    await expect(entries(page)).toHaveCount(1)
    // Dismiss keeps (deletes) the failure item.
    await bad.getByRole('button',{name:'Dismiss'}).click()
    await expect(entries(page)).toHaveCount(0)
    expect(w.f.box.posted).toEqual(['one/merge','one/merge','two/discard','bad/keep'])
    // A 404 on an action reads the list again, so the item leaves without a refusal.
    w.f.box.items=[item('gone')]
    await page.reload()
    await expect(page.getByRole('region',{name:'Waiting for you',exact:true})).toContainText('1 change ready')
    await entries(page).first().getByRole('button',{name:'Merge'}).click()
    await expect(entries(page)).toHaveCount(0)
    await expect(page.getByText('That work is not waiting.')).toHaveCount(0)
   }
  }finally{await w.page.context().close()}
 }
}finally{await browser.close()}

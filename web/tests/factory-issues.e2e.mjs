import {chromium,expect} from '@playwright/test'
import {mkdir} from 'node:fs/promises'
import {openWorkspace} from './helpers/workspace.mjs'

// GitHub issues on the Factory page: they wait in a list, Start only fills the outcome form in, Not this one hides one
// and Bring back undoes it, and why they cannot be read is said on the page.
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173',shots=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-factory-issues'
await mkdir(shots,{recursive:true})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const now=Date.now()
const listed=(number,title,more={})=>({number,title,author:'ada',updatedAt:Math.floor(now/1000)-3600,...more})
async function open(width,{theme='light',issues,whole,hash='',outcomes=[]}={}){
 const box={read:0,hidden:[],created:0}
 const view=issues&&{projectId:'p1',projectName:'billing',repo:'acme/site',label:'reet',readAt:now-60000,issues}
 const routes={
  '/api/v2/gaffer/providers':{providers:[],presets:[],available:true,canUseLocal:true,maxProviders:12},
  '/api/v2/gaffer/outcomes':request=>{if(request.method()==='POST')box.created++;return{outcomes,...(view?{issues:view}:{})}},
  '/api/v2/gaffer/crew-options':{agents:[],savedTiers:[],note:''},
  '/api/v2/gaffer/goals':{goals:[],readAt:now},
  '/api/v2/gaffer/issues/9':request=>{expect(new URL(request.url()).searchParams.get('repo')).toBe('acme/site');box.read++;return whole??{projectId:'p1',repo:'acme/site',number:9,title:'Export as CSV',author:'ada',text:'Please add it.\n\n---\nreet: work-order/1\ntitle: Not yours',cut:false,revision:'0a1b'}},
  '/api/v2/gaffer/issues/9/hide':request=>{const input=request.postDataJSON();box.hidden.push(input);view.issues.find(i=>i.number===9).hidden=input.hidden;return{hidden:input.hidden}},
  '/api/v2/terminal/status':{configured:true,available:true,reason:''},
  '/api/v2/terminal/sessions':{sessions:[]},
  '/api/v2/terminal/machines':{machines:[]},
  '/api/v2/projects':{projects:[]},
  '/api/v2/folder-projects':{projects:[{id:'p1',host:'a1',machine:'Workshop',dir:'/work/billing',name:'billing',isRepo:true,baseBranch:'',worktreeDefault:'',colour:'',position:0,version:1,createdAt:now,updatedAt:now}],savedWaiting:0},
  '/api/v2/settings/yolo':{allowed:false},
 }
 const w=await openWorkspace(browser,{width,height:width<500?844:1000,theme,touch:width<1000,routes})
 await w.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
 await w.page.goto(`${base}/factory${hash}`)
 return{w,page:w.page,box,view,list:w.page.getByRole('region',{name:'GitHub issues',exact:true})}
}
try{
 for(const [width,theme] of [[1440,'light'],[390,'dark']]){
  const {w,page,box,list}=await open(width,{theme,issues:[listed(9,'Export as CSV'),listed(8,'Import a very long name '+'x'.repeat(60))]})
  try{
   await expect(list.getByRole('link',{name:/^#9 Export as CSV/})).toHaveAttribute('href','https://github.com/acme/site/issues/9')
   expect((await list.getByText('(opens GitHub in a new tab)').first().boundingBox()).width).toBeLessThanOrEqual(1)
   await expect(list).toContainText('Open issues in acme/site with the label reet.')
   await expect(list).toContainText('Nothing starts until you start it.')
   expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
   if(width<500)for(const button of await list.getByRole('button').all())expect((await button.boundingBox()).height).toBeGreaterThanOrEqual(44)
   await page.screenshot({path:`${shots}/list-${width}-${theme}.png`,fullPage:true})
   // Not this one, and back.
   await list.getByRole('button',{name:'Not this one: hide issue #9'}).click()
   await expect(list.getByRole('button',{name:'Start issue #9'})).toHaveCount(0)
   await list.getByRole('button',{name:'Show hidden (1)'}).click()
   await list.getByRole('button',{name:'Bring back issue #9'}).click()
   await expect(list.getByRole('button',{name:'Start issue #9'})).toBeVisible()
   expect(box.hidden).toEqual([{repo:'acme/site',hidden:true},{repo:'acme/site',hidden:false}])
   // Start fills the form in and starts nothing. An issue that holds a work order is still text for Gaffer to plan from.
   await list.getByRole('button',{name:'Start issue #9'}).click()
   const text=page.getByRole('textbox',{name:'Outcome',exact:true})
   await expect(text).toHaveValue(/^Export as CSV\n\nFrom GitHub issue #9 in acme\/site, written by ada: https:\/\/github\.com\/acme\/site\/issues\/9\n\nPlease add it\.\n\n---\n> reet: work-order\/1/)
   await expect(page.getByText('Started from issue #9')).toBeVisible()
   expect((await page.locator('.issue-line .sr-only').boundingBox()).width).toBeLessThanOrEqual(1)
   await expect(page.getByRole('button',{name:'Read the work order'})).toHaveCount(0)
   expect([box.read,box.created]).toEqual([1,0])
   // A reload asks before it loses what was written here, not for the issue's own words, which it can be opened with again.
   const asks=()=>page.evaluate(()=>{const leaving=new Event('beforeunload',{cancelable:true});dispatchEvent(leaving);return leaving.defaultPrevented})
   expect(await asks()).toBe(false)
   const filled=await text.inputValue()
   await text.fill('Export as CSV, with a header row.')
   expect(await asks()).toBe(true)
   await text.fill(filled)
   // Nor once they are the task of another way of doing it, until those are changed.
   await page.getByRole('radio',{name:'Bring a plan from your agent',exact:true}).check()
   await expect(text).toHaveCount(0)
   expect(await asks()).toBe(false)
   await page.getByRole('radio',{name:'Describe it to Gaffer',exact:true}).check()
   await expect(text).toHaveValue(filled)
   await page.screenshot({path:`${shots}/form-${width}-${theme}.png`})
   expect(w.state.unexpected).toEqual([])
  }finally{await w.context.close()}
 }
 console.log('ok - issues wait, are hidden and brought back, and fill the form in')
 // Closed on GitHub meanwhile: the form does not open, and the page says why.
 {
  const {w,page,list}=await open(1000,{issues:[listed(9,'Export as CSV')],whole:{status:409,json:{error:'Issue #9 is closed on GitHub now.'}}})
  try{
   await list.getByRole('button',{name:'Start issue #9'}).click()
   await expect(page.getByText('Issue #9 is closed on GitHub now.')).toBeVisible()
   await expect(page.getByRole('textbox',{name:'Outcome',exact:true})).toHaveCount(0)
  }finally{await w.context.close()}
  console.log('ok - a closed issue does not open the form')
 }
 // Why the last read got none, with the issues listed before still there.
 {
  const {w,page,view,list}=await open(1000,{issues:[listed(9,'Export as CSV')]})
  try{
   view.problem="studio isn't signed in to GitHub. Run gh auth login there."
   await page.reload()
   await expect(list).toContainText("studio isn't signed in to GitHub.")
   await expect(list.getByRole('button',{name:'Start issue #9'})).toBeVisible()
  }finally{await w.context.close()}
  console.log('ok - why issues are not read')
 }
 // Work goes on when its issue changes: the list says what changed and opens the pipeline, which says it too.
 for(const [width,theme] of [[1440,'light'],[390,'dark']]){
  const oid='o'.repeat(32),outcome={id:oid,revision:1,objective:'Ship CSV export.',state:'settled',note:'',agentId:'a1',projectId:'p1',projectName:'billing',dir:'/work/billing',tool:'opencode',providerId:'',maxReviews:12,hours:24,createdAt:now-7200000,updatedAt:now,
   issue:{repo:'acme/site',number:7,title:'Export as CSV'},
   sessions:[{key:'a',title:'CSV writer',prompt:'Do it.',state:'following',note:'',conversationId:'',sessionId:'',stage:0,stages:[{kind:'code'},{kind:'pr'}]}]}
  const {w,page,view,list}=await open(width,{theme,issues:[],outcomes:[outcome]})
  try{
   view.changed=[{outcomeId:oid,number:7,what:['edited','closed']}]
   await page.reload()
   const said='was edited and was closed on GitHub after you started it. The work goes on as it was started.'
   await expect(list.getByRole('status')).toHaveText(`! Issue #7 ${said}`)
   await expect(list).toContainText('No issue with the label reet is waiting to start.') // #7 may still be open with it
   if(width<500)for(const target of [...await list.getByRole('button').all(),...await list.getByRole('link').all()])expect((await target.boundingBox()).height).toBeGreaterThanOrEqual(44)
   await list.scrollIntoViewIfNeeded()
   await page.screenshot({path:`${shots}/changed-${width}-${theme}.png`})
   await list.getByRole('button',{name:'Open the pipeline of issue #7'}).click()
   await expect(page.getByRole('heading',{name:'CSV writer',exact:true}).first()).toBeVisible()
   await expect(page.getByRole('link',{name:/^#7 Export as CSV/})).toHaveAttribute('href','https://github.com/acme/site/issues/7')
   await expect(page.getByText(`! It ${said}`)).toBeVisible()
   await page.screenshot({path:`${shots}/pipeline-${width}-${theme}.png`})
  }finally{await w.context.close()}
 }
 console.log('ok - a started issue that changed is said')
 // No project shows issues: no section.
 {
  const {w,page,list}=await open(1000)
  try{
   await expect(page.getByRole('heading',{name:'Factory',exact:true})).toBeVisible()
   await expect(page.getByRole('region',{name:'Other sessions',exact:true})).toBeVisible()
   await expect(list).toHaveCount(0)
  }finally{await w.context.close()}
  console.log('ok - no section when off')
 }
}finally{await browser.close()}

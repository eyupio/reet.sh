import {chromium,expect} from '@playwright/test'
import {mkdir} from 'node:fs/promises'
import {openWorkspace} from './helpers/workspace.mjs'

// Home's one list of what is waiting: Factory pipelines and sessions together, in priority order, each with its action. On a
// wide screen the Factory rows and the session rows line up (chip, stages and buttons each in a fixed column); on a tablet
// and a phone each is a card with no sideways scroll, and the Projects button narrows the list.
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173',shots=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-home-waiting'
await mkdir(shots,{recursive:true})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const MIN=60000,now=Date.now()
const sid='factory-session-alpha',cid='c'.repeat(32),pid='a'.repeat(32),oid='e'.repeat(32)
// The approval pipeline's session holds a permission: it is a session card too, and must show once, as the pipeline.
const psid='factory-session-permit',pcid='f'.repeat(32)
const sessionsKey='reet.home.sections.1'
function fixture(){
 const provider={id:pid,revision:1,name:'Workshop Gaffer',kind:'openai_compatible',baseUrl:'https://example.test/v1',model:'gaffer-model',enabled:true,isDefault:true,localOnly:false,allowStatus:false,allowSessions:true,allowCode:true,hasKey:true,createdAt:now,updatedAt:now}
 const base={agentId:'a1',tool:'claude',model:'m',structured:true,createdAt:now-3*3600000,exitCode:null,dir:'/work'}
 const sessions=[
  {...base,id:sid,title:'Export API · code',tool:'opencode',model:'working-model',state:'running',updatedAt:now,projectId:'p1'},
  {...base,id:psid,title:'Stages when collapsed · code',state:'running',updatedAt:now,projectId:'p1',attention:'waiting',attentionSource:'chat',changedSinceSeen:true,bellAt:now-30*MIN,pendingPermission:{permissionId:'perm-pipe00000001',title:'Run a command',command:'npm run check',path:'',truncated:false,queued:0,closesAt:now+60*MIN}},
  // A session that asked a question, one that finished and has not been seen, and one that failed.
  {...base,id:'ask-session',title:'Portal sign-in copy',state:'running',updatedAt:now-10*MIN,projectId:'p2',attention:'waiting',attentionSource:'chat',changedSinceSeen:true,bellAt:now-10*MIN,pendingQuestion:{questionId:'q1',message:'Which wording for the expired-link page?',truncated:false,queued:0,closesAt:now+60*MIN}},
  {...base,id:'done-session',title:'Rename tunlx hosts',state:'running',updatedAt:now-15*MIN,projectId:'p2',attention:'finished',attentionSource:'chat',changedSinceSeen:true},
  {...base,id:'failed-session',title:'Speed up the runner pool',state:'exited',exitCode:2,updatedAt:now-20*MIN,projectId:'p2',attention:'failed',attentionSource:'terminal',changedSinceSeen:true},
 ]
 const pins={providerId:pid,providerRevision:1,model:'gaffer-model',contextRevision:1,workerRevision:1},box={moved:[],posted:[],sessions}
 const goal={...pins,id:'1'.repeat(32),conversationId:cid,sessionId:sid,revision:3,text:'Outcome: x',state:'active',note:'Gaffer brought a question back.',maxReviews:12,usedReviews:3,expiresAt:now+20*3600000,createdAt:now-3600000,updatedAt:now-40*MIN,nextAt:now,lastSeq:42,summary:'Tests pass locally.',inputTokens:0,outputTokens:0,usageReported:true,advice:{choice:'move',why:'The button and its tests are committed.'}}
 const row={goal,session:{id:sid,agentId:'a1',title:sessions[0].title,state:'running'},available:true,attention:true,reason:'Gaffer brought a question back.'}
 const permitGoal={...goal,id:'2'.repeat(32),conversationId:pcid,sessionId:psid,note:'The agent is waiting for your approval.',updatedAt:now-30*MIN,waitingOnWorker:true,advice:undefined}
 const permitRow={goal:permitGoal,session:{id:psid,agentId:'a1',title:sessions[1].title,state:'running'},available:true,attention:true,reason:'The agent is waiting for your approval.'}
 const stage=(kind,state,s=sid,c=cid)=>({kind,tool:'opencode',model:'',state,requestId:'r',...(state==='running'?{sessionId:s,conversationId:c}:{})})
 const outcome={id:oid,revision:5,controllerId:7,controllerName:'Night agent',objective:'Ship CSV export for billing.',state:'settled',note:'',agentId:'a1',projectId:'p1',projectName:'billing',dir:'/work/billing',tool:'opencode',providerId:pid,maxReviews:12,hours:24,createdAt:now-7200000,updatedAt:now,sessions:[
  {key:'a',title:'Export API',prompt:'p',state:'following',sessionState:'running',note:'The code stage is under way.',sessionId:sid,conversationId:cid,updatedAt:now,stage:0,stages:[stage('code','running'),stage('review','pending'),stage('merge','pending')]},
  {key:'b',title:'Export button',prompt:'p',state:'following',sessionState:'running',note:'The review stage is under way.',sessionId:'s-b',conversationId:'b'.repeat(32),updatedAt:now,stage:1,stages:[stage('code','done'),stage('review','running','s-b','b'.repeat(32)),stage('merge','pending')]},
  {key:'c',title:'Export docs',prompt:'p',state:'ready_to_merge',sessionState:'running',note:'Ready to merge. Nothing merges until you approve it.',sessionId:'s-c',conversationId:'d'.repeat(32),updatedAt:now-50*MIN,stage:2,stages:[stage('code','done'),stage('review','done'),stage('merge','pending')]},
  {key:'d',title:'Stages when collapsed',prompt:'p',state:'following',sessionState:'running',note:'The code stage is under way.',sessionId:psid,conversationId:pcid,updatedAt:now,stage:0,stages:[stage('code','running',psid,pcid),stage('review','pending'),stage('pr','pending')]}]}
 const view={conversation:{id:cid,sessionId:sid,providerId:pid,model:'',revision:1,createdAt:now,updatedAt:now},turns:[],messages:[]}
 const goalView=()=>({goal,pins,allowed:true,setupAllowed:true,providerName:'Workshop Gaffer',conversationRevision:1,requiresProviderAccess:false})
 const project=(id,name,dir,position)=>({id,host:'a1',machine:'Workshop',dir,name,isRepo:true,baseBranch:'',worktreeDefault:'',colour:'',position,version:1,createdAt:now,updatedAt:now})
 const routes={
  '/api/v2/gaffer/providers':{providers:[provider],presets:[],available:true,canUseLocal:true,maxProviders:12},
  '/api/v2/gaffer/conversations':()=>view,
  '/api/v2/gaffer/outcomes':()=>({outcomes:[outcome]}),
  '/api/v2/gaffer/goals':()=>({goals:[row,permitRow],readAt:Date.now()}),
  [`/api/v2/gaffer/conversations/${cid}/goal`]:()=>goalView(),
  // Moving Export API on: its code stage is done, review is in hand, and Gaffer is no longer waiting on the person.
  [`/api/v2/gaffer/outcomes/${oid}/sessions/a/advance`]:request=>{box.moved.push(request.postDataJSON());const piece=outcome.sessions[0];piece.stages[0].state='done';piece.stage=1;piece.stages[1]={...piece.stages[1],state:'running',sessionId:sid,conversationId:cid};piece.note='The review stage is under way.';row.attention=false;delete row.reason;delete goal.advice;outcome.revision++;return outcome},
  '/api/v2/terminal/status':{configured:true,available:true,reason:''},
  '/api/v2/terminal/sessions':()=>({sessions:box.sessions}),
  '/api/v2/terminal/machines':{machines:[{agentId:'a1',host:'Workshop',ready:true,serverEnabled:true,capabilities:{protocolVersion:1,os:'linux',osUser:'test',terminalEnabled:true,terminalControl:true,readiness:'ready',acp:true,acpLiveControls:true,inspect:true}}]},
  '/api/v2/projects':{projects:[]},
  '/api/v2/folder-projects':{projects:[project('p1','billing','/work/billing',0),project('p2','portal','/work/portal',1)],savedWaiting:0},
  '/api/v2/settings/yolo':{allowed:false},
 }
 return{routes,outcome,box,row}
}
// Sessions that need the person in other ways, so the rightmost button of each kind of row is measured.
function withMore(f){
 const base={agentId:'a1',tool:'claude',model:'m',structured:true,createdAt:now,exitCode:null,dir:'/work'}
 f.box.sessions.push(
  {...base,id:'approve-session',title:'Release notes',state:'running',updatedAt:now,attention:'waiting',attentionSource:'chat',changedSinceSeen:true,bellAt:now-90000,pendingPermission:{permissionId:'p1',title:'Run a command',command:'npm run build',path:'',truncated:false,queued:0}},
  {...base,id:'review-session',title:'Billing tidy-up',state:'exited',exitCode:0,updatedAt:now-120000,attention:'finished',attentionSource:'terminal',changedSinceSeen:true,worktreePath:'/work/billing-wt',worktreeRepo:'/work/billing',worktreeBranch:'tidy'},
 )
}
// Nothing waits anywhere: no outcomes and no session that needs the person.
function quiet(f){
 f.routes['/api/v2/gaffer/outcomes']=()=>({outcomes:[]})
 f.routes['/api/v2/gaffer/goals']=()=>({goals:[],readAt:Date.now()})
 f.box.sessions=f.box.sessions.filter(s=>s.id===sid).map(s=>({...s,projectId:'p1'}))
}
// A desk holding four sessions: an idle one, one asking for an approval, a finished one not yet seen, and a working
// Factory stage session (Export button, its review stage running). A template desk lists a session too, which hides
// nothing. `fail` answers the desk list with 503.
function onDesk(f,{only=false,fail=false}={}){
 const base={agentId:'a1',tool:'claude',model:'m',structured:true,createdAt:now-3*3600000,exitCode:null,dir:'/work',projectId:'p2'}
 const idle={...base,id:'desk-idle',title:'Desk idle shell',state:'running',updatedAt:now-2*MIN,onDesk:true,attention:'working'}
 const ask={...base,id:'desk-ask',title:'Desk deploy check',state:'running',updatedAt:now,onDesk:true,attention:'waiting',attentionSource:'chat',changedSinceSeen:true,bellAt:now-5*MIN,pendingPermission:{permissionId:'perm-desk0000001',title:'Run a command',command:'make deploy',path:'',truncated:false,queued:0}}
 const done={...base,id:'desk-done',title:'Desk finished run',state:'running',updatedAt:now-3*MIN,onDesk:true,attention:'finished',attentionSource:'chat',changedSinceSeen:true}
 const working={...base,id:'s-b',title:'Export button',state:'running',updatedAt:now,projectId:'p1',onDesk:true}
 if(only){quiet(f);f.box.sessions=[idle,{...done,changedSinceSeen:false}]}else f.box.sessions.push(idle,ask,done,working)
 const summary=(id,name,template,sessions)=>({id,name,colour:'',template,position:0,version:3,tabs:1,panes:sessions.length,sessions,hosts:['a1']})
 f.desks={read:0}
 f.routes['/api/v2/terminal/commands']={commands:[]}
 f.routes['/api/v2/desks']=()=>{f.desks.read++;return fail?{status:503,json:{error:'unavailable'}}:{desks:[summary('desk1','Front',false,['desk-idle','desk-ask','desk-done','s-b']),summary('tpl','Starter',true,['ask-session'])]}}
 const pane=(id,name,session)=>({id,name:name??id,colour:'',host:'a1',session,kind:'shell',dir:'/work',dirAt:now,start:''})
 f.routes['/api/v2/desks/desk1']={id:'desk1',name:'Front',colour:'',template:false,position:0,version:3,schema:1,doc:{tabs:[{id:'t1',name:'Main',colour:'',root:{split:'right',ratio:0.5,a:{split:'row',ratio:0.5,a:{pane:'pa'},b:{pane:'pb'}},b:{pane:'pc'}},zoomed:'',active:'pa',panes:{pa:pane('pa',undefined,'desk-idle'),pb:pane('pb',undefined,'desk-ask'),pc:pane('pc','Export button','s-b')}}]}}
 // The desk's panes attach to their sessions once shown: answered with a ticket, as the desk suites do, so how soon
 // they ask does not decide the run.
 for(const id of ['desk-idle','desk-ask','s-b'])f.routes[`/api/v2/terminal/sessions/${id}/attachments`]={ticket:`ticket-${id}`}
}
async function expandQueue(page){
 const region=page.getByRole('region',{name:'Waiting for you',exact:true})
 await expect(region).toBeVisible()
 const expand=region.locator('.attention-window button').first()
 if(await expand.count()){
  await expand.click()
  await page.evaluate(()=>scrollTo(0,0))
 }
}
async function open(width,theme='light',change=()=>{},height,expand=true){
 const f=fixture();change(f)
 const w=await openWorkspace(browser,{width,height:height||(width<500?844:width<1000?1112:900),theme,touch:width<1000,routes:f.routes})
 // Keep age labels relative to the fixture even when earlier browser cases take over a minute.
 await w.page.clock.setFixedTime(now)
 await w.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
 await w.page.goto(`${base}/`)
 if(expand)await expandQueue(w.page)
 return {...w,f}
}
const section=(page,name)=>page.getByRole('region',{name,exact:true})
// A section's header is its one button, named by the section's name first. (Your machines is no region of its own: the
// strip inside it is the region.)
const head=(page,name)=>page.getByRole('main').getByRole('button',{name:new RegExp(`^${name} `)}).first()
const entries=page=>section(page,'Waiting for you').locator('.waiting-list > li')
const right=async locator=>{const box=await locator.boundingBox();return box.x+box.width}
const noSideways=page=>page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)
try{
 // A short deadline outranks age. The shortcut respects the current layout and a saved stage.
 {
  const w=await open(390,'dark',f=>{
   f.box.sessions.find(s=>s.id==='ask-session').pendingQuestion.closesAt=now+2*MIN
   f.routes['/api/v2/terminal/machines'].machines[0].ready=false
  },undefined,false),page=w.page
  try{
   await expect(entries(page)).toHaveCount(1)
   await expect(entries(page).first()).toContainText('Portal sign-in copy')
   await expect(section(page,'Waiting for you').getByRole('button',{name:'View all 5'})).toBeVisible()
   expect((await page.locator('.stage.active').boundingBox()).y).toBeLessThan((await page.locator('.stage.backlog').boundingBox()).y)
   await expect(head(page,'Waiting for you')).toContainText('Next deadline in 2 minutes')
   await expect(page.locator('.stage.backlog .empty')).toBeHidden()
   const jump=page.getByRole('button',{name:'4 sessions open',exact:true})
   await page.locator('.views button').last().click()
   await jump.click()
   await expect(page.locator('.stage.active h3')).toBeFocused()
   const first=page.locator('.stage.active .session-card').first()
   await expect(first).toBeInViewport()
   await expect(first.locator('.compact-host')).toHaveText('Workshop')
   await expect(first.locator('.offline-label:visible')).toHaveText('Offline')
   expect(await page.evaluate(()=>JSON.parse(localStorage.getItem('reet.sessionBoard.1')).view)).toBe('finished')
   await page.locator('.home-views button').first().click()
   await jump.click()
   await expect(page.locator('.flight .session-row:focus')).toBeInViewport()
   const sizes=await page.locator('.flight .title').evaluateAll(nodes=>nodes.map(n=>n.scrollWidth<=n.clientWidth+1&&n.scrollHeight<=n.clientHeight+1))
   expect(sizes).toEqual([true,true,true,true,true])
   expect(await noSideways(page)).toBe(true)
  }finally{await w.context.close()}
 }
 // The list: five entries, in priority order, its header saying what kinds wait; the finished session is not one of them.
 {
  const w=await open(1440),page=w.page
  try{
   const waiting=section(page,'Waiting for you')
   await expect(entries(page)).toHaveCount(5)
   await expect(entries(page).locator('h3')).toHaveText(['Export API','Stages when collapsed','Portal sign-in copy','Speed up the runner pool','Export docs'])
   await expect(head(page,'Waiting for you')).toHaveAttribute('aria-expanded','true')
   await expect(head(page,'Waiting for you')).toContainText('· 5')
   await expect(head(page,'Waiting for you')).toContainText('1 decision, 1 approval, 1 merge, 1 question, 1 failed · oldest 50 min')
   // A plainly finished session is not waiting; Continue working says it has not been seen.
   await expect(waiting).not.toContainText('Rename tunlx hosts')
   // The permission pipeline is listed once, as the pipeline, with Allow and Deny.
   await expect(waiting.getByText('Stages when collapsed',{exact:true})).toHaveCount(1)
   await expect(waiting.getByText('Stages when collapsed · code',{exact:true})).toHaveCount(0)
   const permit=entries(page).filter({hasText:'Stages when collapsed'})
   await expect(permit.getByRole('button',{name:'Allow once'})).toBeVisible()
   await expect(permit.getByRole('button',{name:'Deny'})).toBeVisible()
   await expect(permit).toContainText('npm run check')
   // An approval and a question both say when they close.
   for(const item of [permit,entries(page).filter({hasText:'Portal sign-in copy'})])await expect(item).toContainText(/Closes in \d+ minutes\. If nobody answers, the agent stops\./)
   // Every Factory item names its stages: the dots carry the caption.
   for(const title of ['Export docs','Export API','Stages when collapsed'])await expect(entries(page).filter({hasText:title}).locator('.caption')).toBeVisible()
   await expect(entries(page).filter({hasText:'Export API'}).locator('.caption')).toHaveText('Code · 1 of 3 · next Review')
   // The bell and the title count the section.
   await expect.poll(()=>page.title()).toBe('(5) Home · reet.sh')
   await expect(page.getByRole('button',{name:'Needs you: 5',exact:true})).toBeVisible()
   // The head says it in one line.
   await expect(page.locator('.workspace-heading')).toContainText('5 waiting for you · 1 pipeline working · 4 sessions open')
   // Details goes to the pipeline on the Factory page.
   // Details is a real link to the pipeline on the Factory page.
   const details=entries(page).filter({hasText:'Export docs'}).getByRole('link',{name:'Details and other actions for Export docs'})
   await expect(details).toHaveAttribute('href',`/factory?pipeline=${oid}.c`)
   // Factory, working without you: a side panel, open the first time.
   const working=head(page,'Factory, working without you')
   await expect(working).toHaveAttribute('aria-expanded','true')
   const line=section(page,'Factory, working without you').getByRole('link',{name:/Export button/})
   await expect(line).toHaveAttribute('href',`/factory?pipeline=${oid}.b`)
   // An agent outside reet controls this outcome: the working line says so and names it, though the pipeline is not waiting on it.
   await expect(line).toContainText('Run by Night agent')
   // The line's own accessible label names the agent too, so a screen reader hears it.
   await expect(line).toHaveAttribute('aria-label',/run by Night agent/)
   await expect(section(page,'Factory, working without you').getByRole('link',{name:'Open the Factory',exact:true})).toHaveAttribute('href','/factory')
   // Closed, it still names the pipeline, and it stays closed after a reload.
   await working.click()
   await expect(working).toHaveAttribute('aria-expanded','false')
   await expect(working).toContainText('Export button')
   await page.reload()
   await expandQueue(page)
   await expect(head(page,'Factory, working without you')).toHaveAttribute('aria-expanded','false')
   expect(JSON.parse(await page.evaluate(k=>localStorage.getItem(k),sessionsKey))).toMatchObject({waiting:true,working:false})
   // Your machines is open the first time, beside the list, and only the item at the top of the list has a filled button.
   await expect(head(page,'Your machines')).toHaveAttribute('aria-expanded','true')
   const [listBox,sideBox]=[await section(page,'Waiting for you').boundingBox(),await page.locator('aside.side').boundingBox()]
   expect(sideBox.x).toBeGreaterThanOrEqual(listBox.x+listBox.width);expect(Math.abs(sideBox.y-listBox.y)).toBeLessThanOrEqual(24)
   const fills=await entries(page).locator('.btn.primary,.btn.allow').evaluateAll(all=>all.map(b=>getComputedStyle(b).backgroundColor!=='rgba(0, 0, 0, 0)'))
   expect(fills).toEqual([true,...fills.slice(1).map(()=>false)]);expect(fills.length).toBeGreaterThan(2)
   // Both views still switch, and the choice survives a reload; Continue working marks the finished session not seen yet.
   const views=page.getByRole('group',{name:'Home view',exact:true})
   await views.getByRole('button',{name:'List',exact:true}).click()
   const resume=page.getByRole('region',{name:'Continue working',exact:true})
   await expect(resume.locator('li',{hasText:'Rename tunlx hosts'})).toContainText('not seen yet')
   await page.screenshot({path:`${shots}/home-waiting-1440-continue.png`,fullPage:true})
   await page.reload()
   await expect(views.getByRole('button',{name:'List',exact:true})).toHaveAttribute('aria-pressed','true')
   await views.getByRole('button',{name:'Board',exact:true}).click()
   await expect(page.locator('.session-card',{hasText:'Rename tunlx hosts'}).locator('.unseen')).toHaveText('Not seen yet')
   await page.reload()
   await expect(views.getByRole('button',{name:'Board',exact:true})).toHaveAttribute('aria-pressed','true')
   await expandQueue(page)
   await details.click()
   await expect(page).toHaveURL(new RegExp(`/factory\\?pipeline=${oid}\\.c$`))
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // The card a Continue working row shows on hover says what a chat's agent has reported using, and nothing for one that has said nothing.
 for(const theme of ['light','dark']){
  const w=await open(1440,theme,f=>{f.routes[`/api/v2/terminal/sessions/${sid}/chat/usage`]=()=>({reported:true,inputTokens:1300,outputTokens:250,cachedTokens:5000,contextUsed:180000,contextSize:200000,updatedAt:now})}),page=w.page
  try{
   await page.getByRole('group',{name:'Home view',exact:true}).getByRole('button',{name:'List',exact:true}).click()
   const resume=page.getByRole('region',{name:'Continue working',exact:true}),card=page.locator('.glance .session-card')
   await resume.getByRole('link',{name:/Export API · code/}).hover()
   await expect(card).toContainText('Export API · code')
   await expect(card.locator('.usage')).toHaveText('Usage: Context 10% left')
   await expect(card.locator('.usage')).toHaveClass(/low/)
   // The card stays inside the window with the extra line, and the line is not under 14px.
   expect(await card.evaluate(el=>{const b=el.getBoundingClientRect();return b.left>=0&&b.top>=0&&b.right<=innerWidth&&b.bottom<=innerHeight})).toBe(true)
   expect(await card.locator('.usage').evaluate(el=>parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(14)
   await page.screenshot({path:`${shots}/home-waiting-1440-${theme}-hover-usage.png`})
   // A chat that has said nothing gets no line, not a zero.
   await resume.getByRole('link',{name:/Rename tunlx hosts/}).hover()
   await expect(card).toContainText('Rename tunlx hosts')
   await expect(card.locator('.usage')).toHaveCount(0)
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // In a project that does not allow YOLO the card's YOLO is off, with the reason; a chat already on it can go back to Ask me.
 for(const [width,theme] of [[1440,'light'],[1440,'dark'],[390,'light'],[390,'dark']]){
  const modes=[]
  const w=await open(width,theme,f=>{
   f.routes['/api/v2/folder-projects'].projects[0].noYolo=true
   f.routes['/api/v2/terminal/machines'].machines[0].capabilities.yolo=true
   f.routes[`/api/v2/terminal/sessions/${sid}/chat/approval-mode`]=request=>{modes.push(request.postDataJSON().mode);return{}}
  }),page=w.page
  try{
   await page.getByRole('group',{name:'Home view',exact:true}).getByRole('button',{name:'List',exact:true}).click()
   const resume=page.getByRole('region',{name:'Continue working',exact:true}),card=page.locator('.glance .session-card'),row=resume.getByRole('link',{name:/Export API · code/})
   await row.focus()
   const yolo=card.getByRole('group',{name:'Approvals'}).getByRole('button',{name:'YOLO',exact:true})
   await expect(yolo).toBeDisabled()
   await expect(yolo).toHaveAccessibleDescription('billing does not allow YOLO.')
   await expect(card.getByText('billing does not allow YOLO.',{exact:true})).toBeVisible()
   await page.screenshot({path:`${shots}/home-no-yolo-${width}-${theme}.png`,animations:'disabled'})
   w.f.box.sessions[0].yolo=true
   await page.reload()
   await row.focus()
   await expect(card.getByText('billing does not allow YOLO.',{exact:true})).toHaveCount(0)
   await card.getByRole('group',{name:'Approvals'}).getByRole('button',{name:'Ask me',exact:true}).press('Enter')
   await expect.poll(()=>modes).toEqual(['ask'])
   // The button is now a YOLO that is off. It keeps the focus, and pressing it does nothing.
   await expect(yolo).toBeDisabled();await expect(yolo).toBeFocused()
   await page.keyboard.press('Enter');await expect(yolo).toBeVisible();expect(modes).toEqual(['ask'])
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // Acting from Home: the decision's filled button opens the Factory page's confirmation, and confirming moves it on once.
 {
  const w=await open(1440),page=w.page
  try{
   const decision=entries(page).filter({hasText:'Export API'})
   await decision.getByRole('button',{name:/^Move to next stage/}).click()
   const confirm=page.getByRole('dialog',{name:'Move “Export API” on to review?'})
   await expect(confirm).toBeVisible()
   await confirm.getByRole('button',{name:'Move on',exact:true}).click()
   await expect.poll(()=>w.f.box.moved.length).toBe(1)
   await expect(entries(page)).toHaveCount(4)
   await expect(section(page,'Waiting for you')).not.toContainText('Export API')
   await expect.poll(()=>page.title()).toBe('(4) Home · reet.sh')
   expect(w.f.box.moved).toHaveLength(1)
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // When an entry leaves (Allow once, Mark seen, a confirmed choice) the focus goes to the entry now in its place, else the
 // one before it; never to the page's body.
 {
  const answering=f=>{
   withMore(f)
   const goals=f.routes['/api/v2/gaffer/goals'],box=f.box
   box.answered=new Set()
   f.routes['/api/v2/gaffer/goals']=()=>{const v=goals();v.goals=v.goals.map(r=>box.answered.has(r.goal.sessionId)?{...r,attention:false,reason:undefined,goal:{...r.goal,waitingOnWorker:false}}:r);return v}
   for(const [id,perm] of [[psid,'perm-pipe00000001'],['approve-session','p1']])f.routes[`/api/v2/terminal/sessions/${id}/chat/permissions/${perm}`]=()=>{box.answered.add(id);box.sessions=box.sessions.map(s=>s.id===id?{...s,pendingPermission:undefined,attention:'working',changedSinceSeen:false}:s);return{answered:true}}
   f.routes['/api/v2/terminal/sessions/review-session/seen']=()=>{box.sessions=box.sessions.map(s=>s.id==='review-session'?{...s,changedSinceSeen:false}:s);return{seenAt:Date.now()}}
  }
  const w=await open(1440,'light',answering),page=w.page
  const focused=()=>page.evaluate(()=>document.activeElement?.closest('.waiting-list > li')?.querySelector('h3')?.textContent??document.activeElement?.tagName)
  try{
   await expect(entries(page).locator('h3')).toHaveText(['Export API','Stages when collapsed','Portal sign-in copy','Release notes','Speed up the runner pool','Export docs','Billing tidy-up'])
   // Allow once on the pipeline's approval: the next entry takes the focus.
   await entries(page).filter({hasText:'Stages when collapsed'}).getByRole('button',{name:'Allow once'}).click()
   await expect(entries(page)).toHaveCount(6)
   await expect.poll(focused).toBe('Portal sign-in copy')
   // Mark seen on the last entry returns to the previous one.
   await entries(page).filter({hasText:'Billing tidy-up'}).getByRole('button',{name:'Mark seen: Billing tidy-up',exact:true}).click()
   await expect(entries(page)).toHaveCount(5)
   await expect.poll(focused).toBe('Export docs')
   // The next entry follows the answered approval.
   await entries(page).filter({hasText:'Release notes'}).getByRole('button',{name:'Allow once'}).click()
   await expect(entries(page)).toHaveCount(4)
   await expect.poll(focused).toBe('Speed up the runner pool')
   // A confirmed choice that moves a pipeline on: the next entry.
   await entries(page).filter({hasText:'Export API'}).getByRole('button',{name:/^Move to next stage/}).click()
   await page.getByRole('dialog',{name:'Move “Export API” on to review?'}).getByRole('button',{name:'Move on',exact:true}).click()
   await expect(entries(page)).toHaveCount(3)
   await expect.poll(focused).toBe('Portal sign-in copy')
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // Nothing waiting: one line, and no Factory section.
 {
  const w=await open(1440,'light',quiet),page=w.page
  try{
   await expect(section(page,'Waiting for you')).toContainText('Nothing is waiting for you.')
   await expect(head(page,'Waiting for you')).toHaveAttribute('aria-expanded','true')
   await expect(section(page,'Factory, working without you')).toHaveCount(0)
   await expect(page.locator('.workspace-heading .counts')).toHaveText('1 session open')
   await expect.poll(()=>page.title()).toBe('Home · reet.sh')
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // On a wide screen the rows line up: buttons share one right edge across Factory and session rows of every kind.
 for(const theme of ['light','dark']){
  const w=await open(1440,theme,withMore),page=w.page
  try{
   const details=page.getByRole('link',{name:/^Details and other actions for /})
   const answer=page.getByRole('link',{name:/^Answer in chat: /})
   await expect(answer).toBeVisible();await expect(details.first()).toBeVisible()
   const edges=[await right(details.first()),await right(answer)]
   for(const name of ['Release notes','Billing tidy-up']){
    const article=entries(page).filter({hasText:name}).locator('article')
    await expect(article).toBeVisible()
    edges.push(await right(article.locator('.buttons .btn').last()))
   }
   for(const edge of edges)expect(Math.abs(edge-edges[0])).toBeLessThanOrEqual(1)
   // The bell lists what it counts: every entry, the pipelines with a link to their detail.
   await page.getByRole('button',{name:'Needs you: 7',exact:true}).click()
   const pop=page.getByRole('banner').getByRole('region',{name:'Needs you'})
   await expect(pop.locator('.item')).toHaveCount(7)
   await expect(pop.getByRole('link',{name:/^Open .+ in the Factory$/})).toHaveCount(3)
   await expect(pop.locator('.item',{hasText:'Export docs'}).getByRole('link',{name:'Open Export docs in the Factory',exact:true})).toHaveAttribute('href',`/factory?pipeline=${oid}.c`)
   await expect(pop.locator('.item',{hasText:'Stages when collapsed'}).getByRole('button',{name:'Allow once'})).toBeVisible()
   await expect(pop.locator('.item',{hasText:'Stages when collapsed'})).toContainText(/Closes in \d+ minutes\./)
   await page.screenshot({path:`${shots}/home-bell-1440-${theme}.png`})
   await page.keyboard.press('Escape')
   // Every row is as wide as the list; the chips and the stages each start at one left edge.
   const rows=await page.evaluate(()=>[...document.querySelectorAll('.waiting-list > li article')].map(a=>a.getBoundingClientRect().right))
   expect(rows.length).toBe(7)
   expect(Math.max(...rows)-Math.min(...rows)).toBeLessThanOrEqual(1)
   const chips=await page.evaluate(()=>[...document.querySelectorAll('.waiting-list > li .chipcell')].map(c=>Math.round(c.getBoundingClientRect().left)))
   expect(new Set(chips).size).toBe(1)
   const stages=await page.evaluate(()=>[...document.querySelectorAll('.waiting-list > li .stagecell')].map(c=>Math.round(c.getBoundingClientRect().left)))
   expect(stages.length).toBe(3);expect(new Set(stages).size).toBe(1)
   expect(await noSideways(page)).toBe(true)
   await page.screenshot({path:`${shots}/home-waiting-1440-${theme}.png`,fullPage:true})
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // Tablet and phone: each item is a card, the Projects button narrows the list, and nothing scrolls sideways.
 for(const width of [834,390,320]){
  const w=await open(width,'light'),page=w.page
  try{
   const answer=page.getByRole('link',{name:/^Answer in chat: /})
   await expect(answer).toBeVisible()
   await expect(entries(page)).toHaveCount(5)
   const borders=await page.evaluate(()=>[...document.querySelectorAll('.waiting-list > li article')].map(a=>[a.classList.contains('card'),getComputedStyle(a).borderTopWidth]))
   expect(borders.length).toBe(5);for(const [card,border] of borders){expect(card).toBe(true);expect(border).toBe('1px')}
   for(const title of ['Export docs','Export API','Stages when collapsed'])await expect(entries(page).filter({hasText:title}).locator('.stages')).toBeVisible()
   expect(await noSideways(page)).toBe(true)
   expect(await answer.evaluate(el=>el.getBoundingClientRect().height)).toBeGreaterThanOrEqual(44)
   await page.screenshot({path:`${shots}/home-waiting-${width}.png`,fullPage:true})
   if(width===390){
    await page.getByRole('button',{name:'Needs you: 5',exact:true}).click()
    const pop=page.getByRole('banner').getByRole('region',{name:'Needs you'})
    await expect(pop.locator('.item')).toHaveCount(5)
    await expect(pop.getByRole('link',{name:/^Open .+ in the Factory$/})).toHaveCount(3)
    expect(await noSideways(page)).toBe(true)
    await page.screenshot({path:`${shots}/home-bell-390.png`})
    await page.keyboard.press('Escape')
   }
   // Closed, each header still says what is inside, on its own line on a phone.
   await head(page,'Waiting for you').click()
   await expect(head(page,'Waiting for you')).toHaveAttribute('aria-expanded','false')
   await expect(head(page,'Waiting for you')).toContainText('1 decision, 1 approval, 1 merge, 1 question, 1 failed · oldest 50 min')
   expect(await noSideways(page)).toBe(true)
   await page.screenshot({path:`${shots}/home-waiting-${width}-closed.png`})
   await head(page,'Waiting for you').click()
   const picker=page.getByRole('button',{name:'Projects: all',exact:true})
   expect((await picker.boundingBox()).height).toBeGreaterThanOrEqual(44)
   await picker.click()
   await page.getByRole('dialog',{name:'Projects'}).getByRole('button',{name:/^portal/}).click()
   await expect(page.getByRole('button',{name:'Projects: portal',exact:true})).toBeVisible()
   await expect(entries(page)).toHaveCount(2)
   await expect(entries(page).locator('h3')).toHaveText(['Portal sign-in copy','Speed up the runner pool'])
   await expect(section(page,'Factory, working without you')).toHaveCount(0)
   expect(await noSideways(page)).toBe(true)
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // The floating Gaffer button covers no button or link of any waiting item (Open, Details, Allow once, Deny, Mark seen,
 // Answer in chat, Approve the merge), at the top of the page and with the end of the list scrolled into view.
 // At 1180 the rows are wide and the gaps between them are narrower than the button, so a second pass adds eight more
 // failed sessions (ten rows, each with its buttons at the right) and the button is checked at every scroll position.
 const crowded=f=>{withMore(f);for(let i=0;i<8;i++)f.box.sessions.push({agentId:'a1',tool:'claude',model:'m',structured:true,createdAt:now-3*3600000,exitCode:2,dir:'/work',id:`crowd-${i}`,title:`Lost run ${i}`,state:'exited',updatedAt:now-(30+i)*MIN,projectId:'p2',attention:'failed',attentionSource:'terminal',changedSinceSeen:true})}
 for(const [width,height,many] of [[1440],[1180,800],[1180,800,true],[1250,800,true],[834],[390]]){
  const w=await open(width,'light',many?crowded:withMore,height),page=w.page
  try{
   await expect(entries(page)).toHaveCount(many?10:7)
   const settled=()=>expect.poll(()=>page.evaluate(()=>new Promise(done=>{const el=document.querySelector('.gaffer-launcher');if(!el)return done(false);const a=el.getBoundingClientRect();requestAnimationFrame(()=>requestAnimationFrame(()=>{const b=el.getBoundingClientRect();done(el.style.getPropertyValue('--launcher-clearance')!==''&&a.top===b.top&&a.left===b.left)}))}))).toBe(true)
   // Under load the scroll event, which is what moves the button, can arrive a frame or two after the scroll itself, after
   // the button has looked still for two frames. So a scroll that moved the page waits for its own event before settling.
   const scrolled=async act=>{
    const before=await page.evaluate(()=>{window.__scrollSeen=new Promise(done=>document.addEventListener('scroll',done,{once:true,capture:true}));return scrollY})
    await act()
    if(await page.evaluate(()=>scrollY)!==before)await page.evaluate(()=>window.__scrollSeen)
    await settled()
   }
   const under=()=>page.evaluate(()=>{
    const r=document.querySelector('.gaffer-launcher').getBoundingClientRect(),hit=[]
    const controls=[...document.querySelectorAll('.waiting-list button,.waiting-list a[href]')]
    if(!controls.length)return {hit:['no controls were checked'],onScreen:false}
    for(const node of controls){
     const b=node.getBoundingClientRect()
     if(b.width&&b.height&&b.left<r.right&&b.right>r.left&&b.top<r.bottom&&b.bottom>r.top)hit.push((node.getAttribute('aria-label')||node.textContent).trim().replace(/\s+/g,' ').slice(0,40))
    }
    return {hit,onScreen:r.top>=0&&r.bottom<=innerHeight}
   })
   await scrolled(()=>page.evaluate(()=>scrollTo(0,0)))
   expect(await under()).toEqual({hit:[],onScreen:true})
   await page.screenshot({path:`${shots}/home-launcher-${width}${many?'-crowded':''}-top.png`})
   // Scrolled part-way through ten rows spaced closer than the button is tall there is no gap anywhere in view, and then
   // the button may cover only a sliver of a button's corner, never its label (a quarter of it at most).
   if(many)for(let y=70;y<=2100;y+=70){
    await scrolled(()=>page.evaluate(y=>scrollTo(0,y),y))
    const worst=await page.evaluate(()=>{
     const r=document.querySelector('.gaffer-launcher').getBoundingClientRect();let most=0
     for(const node of document.querySelectorAll('.waiting-list button,.waiting-list a[href]')){
      const b=node.getBoundingClientRect(),w=Math.min(b.right,r.right)-Math.max(b.left,r.left),h=Math.min(b.bottom,r.bottom)-Math.max(b.top,r.top)
      if(w>0&&h>0)most=Math.max(most,w*h/(b.width*b.height))
     }
     return {most,onScreen:r.top>=0&&r.bottom<=innerHeight}
    })
    expect(worst.onScreen,`scrolled to ${y}`).toBe(true);expect(worst.most,`scrolled to ${y}`).toBeLessThanOrEqual(.25)
   }
   await scrolled(()=>page.evaluate(()=>scrollTo(0,0)))
   const last=page.locator('.waiting-list > li').last()
   await scrolled(()=>last.scrollIntoViewIfNeeded())
   expect(await under()).toEqual({hit:[],onScreen:true})
   await page.screenshot({path:`${shots}/home-launcher-${width}${many?'-crowded':''}-list-end.png`})
   await scrolled(()=>page.evaluate(()=>scrollTo(0,document.scrollingElement.scrollHeight)))
   expect(await under()).toEqual({hit:[],onScreen:true})
   await page.screenshot({path:`${shots}/home-launcher-${width}${many?'-crowded':''}-end.png`})
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // A new project starts the list at its preview again.
 {
  const many=f=>{for(let i=0;i<12;i++)f.box.sessions.push({agentId:'a1',tool:'claude',model:'m',structured:true,createdAt:now-3*3600000,exitCode:2,dir:'/work',id:`many-${i}`,title:`Lost run ${i}`,state:'exited',updatedAt:now-(30+i)*MIN,projectId:'p2',attention:'failed',attentionSource:'terminal',changedSinceSeen:true})}
  const w=await open(834,'light',many),page=w.page
  try{
   await expect(entries(page)).toHaveCount(10)
   await section(page,'Waiting for you').getByRole('button',{name:'View all 17',exact:true}).click()
   await expect(entries(page)).toHaveCount(17)
   await page.getByRole('button',{name:'Projects: all',exact:true}).click()
   await page.getByRole('dialog',{name:'Projects'}).getByRole('button',{name:/^portal/}).click()
   await expect(entries(page)).toHaveCount(2)
   await section(page,'Waiting for you').getByRole('button',{name:'Show 8 more',exact:true}).click()
   await expect(entries(page)).toHaveCount(10)
   await expect(section(page,'Waiting for you').getByRole('button',{name:'View all 14',exact:true})).toBeVisible()
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // A desk session never waits on Home, whatever it holds: not in Waiting for you, the bell or the title, and not in
 // any list. A template desk hides nothing. The head counts the shells on desks, and Home offers the way back to the
 // desk last opened in this browser.
 {
  const w=await open(1440,'light',f=>onDesk(f)),page=w.page
  try{
   await expect(entries(page)).toHaveCount(5)
   for(const title of ['Desk finished run','Desk idle shell','Desk deploy check'])await expect(section(page,'Waiting for you')).not.toContainText(title)
   await expect(entries(page).filter({hasText:'Portal sign-in copy'})).toHaveCount(1)
   // The head leaves desk sessions out of the open sessions but says how many shells run on desks; the title and the
   // bell count the same five, none of them a desk shell.
   await expect(page.locator('.workspace-heading .counts')).toHaveText('5 waiting for you · 1 pipeline working · 4 sessions open · 4 shells on Desks')
   await expect(page.locator('.workspace-heading').getByRole('link',{name:'Open Desks'})).toHaveAttribute('href','/desks')
   await expect.poll(()=>page.title()).toBe('(5) Home · reet.sh')
   await page.getByRole('button',{name:'Needs you: 5',exact:true}).click()
   const pop=page.getByRole('banner').getByRole('region',{name:'Needs you'})
   await expect(pop.locator('.item')).toHaveCount(5)
   await expect(pop.getByText('Desk deploy check',{exact:true})).toHaveCount(0)
   await expect(pop.locator('a[href^="/desks/"]')).toHaveCount(0)
   await page.keyboard.press('Escape')
   // The Projects panel's running count leaves the desk sessions out too, so it matches what Home lists.
   await expect(page.locator('aside.rail')).toContainText('portal')
   await expect(page.locator('aside.rail')).not.toContainText('5 running')
   // Continue working names the desk and how many shells run there, not each shell; the lists and the board leave them out.
   const views=page.getByRole('group',{name:'Home view',exact:true})
   await views.getByRole('button',{name:'List',exact:true}).click()
   const strip=page.getByRole('region',{name:'On your Desks',exact:true})
   await expect(strip.getByRole('link',{name:'Front',exact:true})).toHaveAttribute('href','/desks/desk1')
   await expect(strip).toContainText('4 shells running')
   await expect(strip).not.toContainText('Starter')
   const resume=page.getByRole('region',{name:'Continue working',exact:true})
   await expect(resume.locator('li',{hasText:'Rename tunlx hosts'})).toBeVisible()
   for(const title of ['Desk idle shell','Desk deploy check','Desk finished run','Export button'])await expect(resume).not.toContainText(title)
   await views.getByRole('button',{name:'Board',exact:true}).click()
   await expect(page.locator('.session-card',{hasText:'Rename tunlx hosts'})).toBeVisible()
   for(const title of ['Desk idle shell','Desk deploy check','Desk finished run','Export button'])await expect(page.locator('.session-card',{hasText:title})).toHaveCount(0)
   // The working Factory pipeline still shows as a Factory item, and the desk still holds its session.
   await expect(section(page,'Factory, working without you')).toContainText('Export button')
   await page.screenshot({path:`${shots}/home-desk-1440.png`,fullPage:true})
   // The link opens the desk at the pane holding that shell, and the address loses the fragment.
   await page.goto(`${base}/desks/desk1#desk-ask`)
   await expect(page.locator('.desk-pane[data-pane="pb"]')).toHaveAttribute('aria-current','true')
   await expect.poll(()=>page.evaluate(()=>location.hash)).toBe('')
   await expect(page.getByText('Export button',{exact:true}).first()).toBeVisible()
   // Already on the desk, a link to another of its shells changes only the fragment: the desk still opens at it.
   await page.evaluate(()=>{location.hash='#s-b'})
   await expect(page.locator('.desk-pane[data-pane="pc"]')).toHaveAttribute('aria-current','true')
   await expect.poll(()=>page.evaluate(()=>location.hash)).toBe('')
   // A shell no longer on the desk opens the desk as it is and says so.
   await page.goto(`${base}/`)
   await page.goto(`${base}/desks/desk1#gone-session`)
   await expect(page.getByRole('alert')).toContainText('That shell is no longer on this desk.')
   // The desk is now the one last opened in this browser: Home offers to resume it, by name.
   await page.goto(`${base}/`)
   await expect(page.locator('.workspace-heading').getByRole('link',{name:'Resume desk Front'})).toHaveAttribute('href','/desks/desk1')
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // On a phone or tablet, in either theme, a desk shell is not a card at all, and the way back to the desks sits above
 // everything that waits.
 for(const [width,theme] of [[390,'light'],[390,'dark'],[834,'dark']]){
  const w=await open(width,theme,f=>onDesk(f)),page=w.page
  try{
   await expect(entries(page)).toHaveCount(5)
   await expect(entries(page).filter({hasText:'Desk deploy check'})).toHaveCount(0)
   const back=page.locator('.workspace-heading').getByRole('link',{name:'Open Desks'})
   await expect(back).toBeVisible()
   expect((await back.boundingBox()).y).toBeLessThan((await head(page,'Waiting for you').boundingBox()).y)
   expect((await back.boundingBox()).height).toBeGreaterThanOrEqual(44)
   expect(await noSideways(page)).toBe(true)
   await page.screenshot({path:`${shots}/home-desk-${width}-${theme}.png`,fullPage:true})
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // Customise: each side panel can be hidden, moved and brought back, the rows can sit closer, and the choices are kept in
 // this browser for the account. Waiting for you is never offered, so it always leads.
 for(const width of [1440,834,390]){
  const w=await open(width,'light',f=>onDesk(f)),page=w.page
  try{
   const PANELS=['Your machines','Factory, working without you','On your Desks']
   const shown=()=>page.locator('aside.side').evaluate((side,names)=>[...side.querySelectorAll('button[aria-expanded]')].map(b=>names.find(n=>b.textContent.trim().startsWith(n))).filter(Boolean),PANELS)
   await expect(entries(page)).not.toHaveCount(0)
   await expect.poll(shown).toEqual(PANELS)
   const button=page.getByRole('button',{name:'Customise',exact:true}),menu=page.getByRole('dialog',{name:'Customise Home',exact:true})
   expect((await button.boundingBox()).height).toBeGreaterThanOrEqual(44)
   await button.click()
   await expect(menu).toBeVisible();await expect(button).toHaveAttribute('aria-expanded','true')
   // It opens with the focus inside and fits the window.
   await expect(menu.getByRole('checkbox',{name:'Machines',exact:true})).toBeFocused()
   const box=await menu.boundingBox();expect(box.x).toBeGreaterThanOrEqual(0);expect(box.x+box.width).toBeLessThanOrEqual(width);expect(box.y+box.height).toBeLessThanOrEqual(900)
   await expect(menu.getByRole('checkbox')).toHaveCount(4)
   await expect(menu.getByRole('checkbox',{name:/Waiting/})).toHaveCount(0)
   const reset=menu.getByRole('button',{name:'Reset to standard',exact:true})
   await expect(reset).toBeDisabled()
   // Moved by the keyboard: the page follows at once, the move is announced, and the focus stays on that panel.
   await menu.getByRole('button',{name:'Move Desks up',exact:true}).focus()
   for(let i=0;i<3;i++)await page.keyboard.press('Enter')
   await expect(menu.getByRole('status')).toHaveText('Desks moved to 1 of 4.')
   await expect(menu.getByRole('button',{name:'Move Desks up',exact:true})).toBeDisabled()
   await expect(menu.getByRole('button',{name:'Move Desks down',exact:true})).toBeFocused()
   await expect.poll(shown).toEqual([PANELS[2],PANELS[0],PANELS[1]])
   await menu.getByRole('checkbox',{name:'Factory working',exact:true}).uncheck()
   await expect.poll(shown).toEqual([PANELS[2],PANELS[0]])
   const tall=(await entries(page).last().boundingBox()).height
   await menu.getByRole('radio',{name:'Compact',exact:true}).check()
   await expect.poll(async()=>(await entries(page).last().boundingBox()).height).toBeLessThan(tall)
   expect(await noSideways(page)).toBe(true)
   await page.screenshot({path:`${shots}/home-customise-${width}.png`})
   // Escape closes it and gives the focus back; a reload keeps every choice.
   await page.keyboard.press('Escape')
   await expect(menu).toBeHidden();await expect(button).toBeFocused();await expect(button).toHaveAttribute('aria-expanded','false')
   await page.reload()
   await expect.poll(shown).toEqual([PANELS[2],PANELS[0]])
   expect(JSON.parse(await page.evaluate(()=>localStorage.getItem('reet.home.layout.1')))).toEqual({order:['desks','machines','working','plans'],hidden:['working'],compact:true})
   // With every panel hidden the work takes the whole width.
   await button.click()
   for(const name of ['Machines','Plans','Desks'])await menu.getByRole('checkbox',{name,exact:true}).uncheck()
   await expect(page.locator('aside.side')).toBeHidden()
   await reset.click()
   await expect(menu.getByRole('button',{name:'Done',exact:true})).toBeFocused()
   await expect(reset).toBeDisabled()
   await expect.poll(shown).toEqual(PANELS)
   await menu.getByRole('button',{name:'Done',exact:true}).click()
   await expect(menu).toBeHidden();await expect(button).toBeFocused()
   // Beside the list on a desktop, under it on a tablet and a phone.
   const [main,side]=[await page.locator('.body > .main').boundingBox(),await page.locator('aside.side').boundingBox()]
   if(width===1440)expect(side.x).toBeGreaterThanOrEqual(main.x+main.width)
   else expect(side.y).toBeGreaterThanOrEqual(main.y+main.height)
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // Only desk sessions, none needing the person: nothing waits, but Home does not say nothing is running.
 {
  const w=await open(1440,'light',f=>onDesk(f,{only:true})),page=w.page
  try{
   await expect(section(page,'Waiting for you')).toContainText('Nothing is waiting for you.')
   await page.getByRole('group',{name:'Home view',exact:true}).getByRole('button',{name:'List',exact:true}).click()
   const start=section(page,'Start work')
   await expect(start.getByText('Nothing running outside your Desks.',{exact:true})).toBeVisible()
   await expect(start).not.toContainText('No sessions running.')
   await expect(page.getByRole('region',{name:'On your Desks',exact:true})).toContainText('2 shells running')
   await expect(page.locator('.workspace-heading .counts')).toHaveText('2 shells on Desks')
   await expect(page.getByRole('main')).not.toContainText('Desk idle shell')
   await page.screenshot({path:`${shots}/home-desk-only-1440.png`,fullPage:true})
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // The desks cannot be read: no new problem line, and the listing still marks a desk session, so none of them comes
 // back on Home; every other session shows.
 {
  const w=await open(1440,'light',f=>onDesk(f,{fail:true})),page=w.page
  try{
   await expect(entries(page)).toHaveCount(5)
   await expect(entries(page).filter({hasText:'Desk deploy check'})).toHaveCount(0)
   await expect(page.locator('.workspace-heading .counts')).toHaveText('5 waiting for you · 1 pipeline working · 4 sessions open')
   await expect(page.locator('.workspace-heading').getByRole('link',{name:'Open Desks'})).toBeVisible()
   await expect(page.locator('aside.rail')).not.toContainText('5 running')
   await page.getByRole('group',{name:'Home view',exact:true}).getByRole('button',{name:'List',exact:true}).click()
   await expect(page.getByRole('region',{name:'On your Desks',exact:true})).toContainText('could not be read just now')
   await expect(page.getByRole('region',{name:'Continue working',exact:true})).not.toContainText('Desk idle shell')
   expect(w.f.desks.read).toBeGreaterThan(0)
   await expect(page.locator('.problem')).toHaveCount(0)
   await expect(page).toHaveURL(`${base}/`)
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // Skills New on a machine wait as one entry, after decisions and reviews, that opens their review on the Skills
 // page. The bell lists it too. It belongs to no project, so a project's narrowing keeps it; it fits a phone in dark.
 for(const [width,theme] of [[1440,'light'],[1024,'dark'],[390,'dark']]){
  const copy=(host,seenAt)=>({agentId:`agent-${host}`,host,folder:'~/.agents/skills',digest:'d',seenAt})
  const w=await open(width,theme,f=>{f.routes['/api/v2/skills/new']={newOnMachines:[{name:'paseo-help',copies:[copy('Elitebook',now-90*MIN)],digestsDiffer:false},{name:'cq',copies:[copy('Elitebook',now-60*MIN)],digestsDiffer:false}]}})
  const page=w.page
  try{
   await expect(entries(page)).toHaveCount(6)
   const entry=entries(page).last()
   const link=entry.getByRole('link',{name:/2 new skills on Elitebook/})
   await expect(link).toHaveAttribute('href','/skills?review=new')
   await expect(link).toContainText('Keep or archive them on the Skills page')
   await expect(head(page,'Waiting for you')).toContainText('2 new skills')
   const box=await link.boundingBox()
   expect(box.height,`new skills row at ${width}`).toBeGreaterThanOrEqual(44)
   expect(await noSideways(page),`no sideways scroll at ${width}`).toBe(true)
   await link.focus()
   await expect(link).toBeFocused()
   if(width===1440){
    await page.getByRole('button',{name:'Needs you: 6',exact:true}).click()
    await expect(page.getByRole('region',{name:'Needs you'}).getByRole('link',{name:'Review 2 new skills on Elitebook'})).toHaveAttribute('href','/skills?review=new')
   }
   expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 // An agent that did not start, and one whose start asks something, wait as a session does, on Home and in the bell. Each leads to
 // the start's page. Neither is a session, so nothing is marked seen. One that Gaffer started is Gaffer's.
 for(const [width,theme] of [[1440,'light'],[1440,'dark'],[390,'dark']]){
  const begun=(id,over)=>({requestId:id,state:'failed',by:'browser',title:'Tidy the readme',tool:'claude',where:'machine',structured:true,projectId:'p2',machine:{agentId:'a1',host:'studio'},repo:'acme/site',steps:[],canStop:false,canRetry:true,canCopy:false,createdAt:now-95*MIN,endedAt:now-90*MIN,now,...over})
  const seen=[]
  const w=await open(width,theme,f=>{
   const starts=[begun('5ta27fa11ed'),begun('5ta27a5c5',{state:'paused',title:'Sort the fixtures',projectId:undefined,endedAt:undefined,steps:[{name:'agent',state:'paused',began:now-80*MIN}],pause:{kind:'yolo',sentence:'No YOLO there.',until:now+MIN}}),begun('5ta27643f',{by:'gaffer',title:'By Gaffer'})]
   f.routes['/api/v2/terminal/sessions']=()=>({sessions:f.box.sessions,starts})
  }),page=w.page
  page.on('request',request=>{if(request.url().endsWith('/seen'))seen.push(request.url())})
  try{
   await expect(entries(page)).toHaveCount(7)
   const failed=entries(page).filter({hasText:'Tidy the readme'}),asks=entries(page).filter({hasText:'Sort the fixtures'})
   await expect(failed).toContainText('Not started');await expect(failed).toContainText('acme/site · studio')
   await expect(asks).toContainText('Needs an answer')
   const link=failed.getByRole('link').last(),href='/sessions?view=terminal&agent=a1&start=5ta27fa11ed'
   await expect(link).toHaveAttribute('href',href)
   if(width===390)expect((await link.boundingBox()).height).toBeGreaterThanOrEqual(44)
   expect(await noSideways(page)).toBe(true)
   await page.screenshot({path:`${shots}/home-starts-${width}-${theme}.png`,fullPage:true})
   await expect.poll(()=>page.title()).toBe('(7) Home · reet.sh')
   await page.getByRole('button',{name:'Needs you: 7',exact:true}).click()
   const pop=page.getByRole('banner').getByRole('region',{name:'Needs you'})
   await expect(pop.locator('.item')).toHaveCount(7)
   await page.screenshot({path:`${shots}/home-starts-bell-${width}-${theme}.png`})
   const way=pop.locator('.item',{hasText:'Tidy the readme'}).getByRole('link').last()
   await expect(way).toHaveAttribute('href',href)
   await way.click()
   await expect(page).toHaveURL(new RegExp('start=5ta27fa11ed$'))
   await page.goBack()
   await expandQueue(page)
   await entries(page).filter({hasText:'Tidy the readme'}).getByRole('link').last().click()
   await expect(page).toHaveURL(new RegExp('start=5ta27fa11ed$'))
   expect(seen).toEqual([])
  }finally{await w.context.close()}
 }
  // A worker that ran out of its plan: the entry explains it from the stage's own record, and both recovery actions are
 // offered in place (the backup, and another model in the same dialog the Factory uses), on a desktop row and a phone card.
 for(const width of [1440,390]){
  const limited=({backup=true,second=false}={})=>f=>{
   f.retries=[]
   Object.assign(f.row,{workerUsageLimited:true,reason:'The working model reached its usage or credit limit.'})
   const stage=f.outcome.sessions[0].stages[0]
   Object.assign(stage,{tool:'opencode',model:'paid/main',...(backup?{nextUsageBackup:'OpenCode (paid/backup)',nextUsageBackupState:'available'}:{}),...(second?{usageFailover:true,first:{tool:'claude',model:'opus'}}:{})})
   f.routes[`/api/v2/gaffer/outcomes/${oid}`]=()=>f.outcome
   f.routes[`/api/v2/gaffer/outcomes/${oid}/sessions/a/retry`]=request=>{f.retries.push(request.postDataJSON());return f.outcome}
  }
  // First stop with a backup configured: what happened, what each button does, both buttons, and the backup posts the retry.
  {
   const w=await open(width,'light',limited()),page=w.page
   try{
    const item=entries(page).filter({hasText:'Export API'})
    await expect(item.locator('.chip')).toHaveText('Usage limit')
    await expect(item).toContainText('OpenCode (paid/main) reached its usage limit on the code stage. The backup is OpenCode (paid/backup). Either choice carries on in the same folder and branch.')
   await expect(item).not.toContainText('Continue with OpenCode (paid/backup) resumes')
    const backup=item.getByRole('button',{name:'Continue with the backup',exact:true}),other=item.getByRole('button',{name:'Choose another model…',exact:true})
    await expect(backup).toBeVisible();await expect(other).toBeVisible()
    await expect(backup).toHaveClass(/primary/);await expect(other).not.toHaveClass(/primary/)
    const edge=await right(item);for(const button of [backup,other,item.getByRole('link',{name:'Details and other actions for Export API'})])expect(await right(button)).toBeLessThanOrEqual(edge+1)
   expect(await noSideways(page)).toBe(true)
   // The filled button has a line of its own; the other model and Details share the line under it.
   const [b,o,d]=await Promise.all([backup,other,item.getByRole('link',{name:'Details and other actions for Export API'})].map(l=>l.boundingBox()))
   expect(o.y).toBeGreaterThan(b.y+b.height-1);expect(Math.abs(o.y-d.y)).toBeLessThan(2);expect(d.x).toBeGreaterThan(o.x+o.width-1)
   await page.screenshot({path:`${shots}/home-usage-limit-${width}.png`})
    // Another model opens the Factory's own dialog on Home, and the person stays on Home.
    await other.click()
    const dialog=page.getByRole('dialog',{name:'Continue with another model',exact:true})
    await expect(dialog).toContainText('Gaffer will resume the code stage in the same folder and branch.')
    await dialog.getByRole('button',{name:'Cancel',exact:true}).click()
    await expect(dialog).toHaveCount(0)
    expect(new URL(page.url()).pathname).toBe('/')
    expect(w.f.retries).toEqual([])
    // The backup is taken in place: one retry for the stopped session, no navigation.
    await backup.click()
    await expect.poll(()=>w.f.retries).toEqual([{revision:5,stoppedSession:sid,backup:'OpenCode (paid/backup)'}])
    expect(new URL(page.url()).pathname).toBe('/')
   }finally{await w.context.close()}
  }
  // A backup already took over once and has run out: the second stop says so and names where the stage started. Only another model is left, and it is the filled button.
  {
   const w=await open(width,'light',limited({backup:false,second:true})),page=w.page
   try{
    const item=entries(page).filter({hasText:'Export API'})
    await expect(item).toContainText('OpenCode (paid/main) reached its usage limit on the code stage. Another model already took over on this stage after a usage limit; it started on Claude Code (opus). No backup is saved for this stage; choose another model to carry on in the same folder and branch.')
    await expect(item.getByRole('button',{name:'Choose another model',exact:true})).toHaveClass(/primary/)
    await expect(item.getByRole('button',{name:/^Continue with/})).toHaveCount(0)
    await item.getByRole('button',{name:'Choose another model',exact:true}).click()
    const dialog=page.getByRole('dialog',{name:'Continue with another model',exact:true})
    await dialog.getByRole('combobox',{name:'Replacement model',exact:true}).selectOption({label:'Other…'})
    await dialog.getByRole('textbox',{name:'Replacement model name',exact:true}).fill('paid/new-model')
    await dialog.getByRole('button',{name:'Continue stage',exact:true}).click()
    await expect.poll(()=>w.f.retries).toEqual([{revision:5,stoppedSession:sid,worker:{tool:'opencode',model:'paid/new-model'}}])
    expect(new URL(page.url()).pathname).toBe('/')
   }finally{await w.context.close()}
  }
 }
 console.log('ok - a worker usage limit is explained on Home, with the backup and another model in place')
// A launch reet could not confirm: it waits as Not sure it started, offers Check the machine and never Try again. The
 // check asks what the machine reported; here the session did start, so the pipeline is followed and leaves the list.
 for(const [width,theme] of [[1440,'light'],[390,'dark']]){
  const unsure=f=>{
   f.box.checks=[]
   f.outcome.sessions.push({key:'e',title:'Import CSV',prompt:'p',state:'failed',note:'The session was asked for, and reet cannot tell whether it started: That machine did not answer. Check the machine once it can be reached: a session that did start is taken up, not started twice.',unsureRequest:'9'.repeat(32),updatedAt:now-70*MIN,stage:0,stages:[{kind:'code',tool:'opencode',model:'',state:'pending',requestId:'9'.repeat(32)}]})
   f.routes[`/api/v2/gaffer/outcomes/${oid}/sessions/e/check`]=request=>{f.box.checks.push(request.postDataJSON());const piece=f.outcome.sessions[4];Object.assign(piece,{state:'following',sessionState:'running',sessionId:'s-e',conversationId:'e'.repeat(32),note:'The code stage is under way.',unsureRequest:undefined});piece.stages[0].state='running';f.outcome.revision++;return f.outcome}
   f.routes[`/api/v2/gaffer/outcomes/${oid}/sessions/e/retry`]=()=>{throw new Error('an uncertain launch was tried again')}
  }
  const w=await open(width,theme,unsure),page=w.page
  try{
   const item=entries(page).filter({hasText:'Import CSV'})
   await expect(entries(page)).toHaveCount(6)
   await expect(entries(page).nth(3)).toContainText('Import CSV')
   await expect(item).toContainText('Not sure it started')
   await expect(item).toContainText('reet cannot tell whether it started')
   await expect(item).not.toContainText('Failed')
   await expect(item.getByRole('button',{name:'Try again'})).toHaveCount(0)
   const check=item.getByRole('button',{name:'Check the machine',exact:true})
   await expect(check).toBeVisible()
   if(width<1000){const box=await check.boundingBox();expect(box.height).toBeGreaterThanOrEqual(44)}
   if(width>=1000)await expect(head(page,'Waiting for you')).toContainText('1 not sure it started')
   expect(await noSideways(page)).toBe(true)
   await page.screenshot({path:`${shots}/home-waiting-${width}-${theme}-uncertain.png`,fullPage:true})
   await check.click()
   await expect(page.getByText('“Import CSV” did start. Gaffer is following it.')).toBeVisible()
   expect(w.f.box.checks).toEqual([{revision:5}])
   await expect(entries(page)).toHaveCount(5)
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 console.log('ok - a launch reet could not confirm waits as Not sure it started and is checked, not tried again')
// A pipeline that starts after one which stopped short: it waits as Blocked, says for which, and is started without it or
 // stopped. One that starts after a pipeline still at work is not the person's to settle.
 for(const [width,theme] of [[1440,'light'],[390,'dark']]){
  const waits=f=>{
   f.box.unblocks=[]
   const row=(key,title,state,extra)=>({key,title,prompt:'p',state,note:'',updatedAt:now-70*MIN,stage:0,stages:[{kind:'code',tool:'opencode',model:'',state:'pending',requestId:key.repeat(32)}],...extra})
   f.outcome.sessions.push(row('e','Import CSV','cancelled'),row('f','Import docs','waiting',{after:'e',place:'after',note:'Blocked: “Import CSV” stopped before it was done. This starts by itself if you try that one again and it finishes. You can also start this without it, or stop it.'}),row('g','Import help','waiting',{after:'f',place:'after',note:'Waiting for “Import docs” to be done. This starts by itself then.'}))
   f.routes[`/api/v2/gaffer/outcomes/${oid}/sessions/f/queue`]=request=>{const sent=request.postDataJSON();f.box.unblocks.push(sent);const piece=f.outcome.sessions[5];Object.assign(piece,sent.choice==='start'?{after:undefined,place:undefined,note:'Waiting its turn.'}:{state:'cancelled',place:undefined});f.outcome.revision++;return f.outcome}
  }
  const w=await open(width,theme,waits),page=w.page
  try{
   const item=entries(page).filter({hasText:'Import docs'})
   await expect(entries(page)).toHaveCount(6)
   await expect(item).toContainText('Blocked');await expect(item).toContainText('“Import CSV” stopped before it was done')
   await expect(entries(page).filter({hasText:'Import help'})).toHaveCount(0)
   const start=item.getByRole('button',{name:'Start it anyway',exact:true}),stop=item.getByRole('button',{name:'Stop it',exact:true})
   await expect(start).toBeVisible();await expect(stop).toBeVisible()
   if(width<1000)for(const button of [start,stop])expect((await button.boundingBox()).height).toBeGreaterThanOrEqual(44)
   expect(await noSideways(page)).toBe(true)
   await page.screenshot({path:`${shots}/home-waiting-${width}-${theme}-blocked.png`,fullPage:true})
   if(width>=1000){await start.click();await expect(page.getByText('“Import docs” no longer waits for another pipeline.')).toBeVisible()}
   else{await stop.click();await expect(page.getByText('“Import docs” was stopped before it started.')).toBeVisible()}
   expect(w.f.box.unblocks).toEqual([{revision:5,choice:width>=1000?'start':'stop'}])
   // Stopped, it blocks the one that starts after it in turn.
   await expect(entries(page).filter({hasText:'Import help'})).toHaveCount(width>=1000?0:1)
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 console.log('ok - a pipeline that starts after one which stopped short waits as Blocked, and is started anyway or stopped')
// Supervision stopped, worker still running: it waits as Not followed, says the worker is still running, and offers
 // Follow again and Stop the worker as separate actions. Stopping asks first and ends only that session.
 for(const [width,theme,way] of [[1440,'light','follow'],[390,'dark','stop']]){
  const loose=f=>{
   Object.assign(f.box,{retried:[],ended:[]})
   f.outcome.sessions.push({key:'f',title:'Billing export docs',prompt:'p',state:'unfollowed',sessionState:'running',sessionId:'s-f',conversationId:'f'.repeat(31)+'0',note:'You stopped following this pipeline. Its session, if it still exists, keeps running.',updatedAt:now-70*MIN,stage:0,stages:[{kind:'code',tool:'opencode',model:'',state:'running',requestId:'r',sessionId:'s-f'}]})
   f.box.sessions.push({agentId:'a1',tool:'opencode',model:'m',structured:true,createdAt:now-2*3600000,exitCode:null,dir:'/work/billing',id:'s-f',title:'Billing export docs · code',state:'running',updatedAt:now,projectId:'p1'})
   f.routes[`/api/v2/gaffer/outcomes/${oid}/sessions/f/retry`]=request=>{f.box.retried.push(request.postDataJSON());Object.assign(f.outcome.sessions[4],{state:'following',note:'Started and followed.'});f.outcome.revision++;return f.outcome}
   f.routes['/api/v2/terminal/sessions/s-f/end']=request=>{f.box.ended.push(request.postDataJSON());f.outcome.sessions[4].sessionState='ended';return {}}
  }
  const w=await open(width,theme,loose),page=w.page
  try{
   const item=entries(page).filter({hasText:'Billing export docs'})
   await expect(entries(page)).toHaveCount(6)
   await expect(item).toContainText('Not followed')
   await expect(item).toContainText('Its worker is still running')
   const follow=item.getByRole('button',{name:'Follow again',exact:true}),stop=item.getByRole('button',{name:'Stop the worker…',exact:true})
   await expect(follow).toBeVisible();await expect(stop).toBeVisible()
   await expect(item.getByRole('button',{name:'Try again'})).toHaveCount(0)
   if(width<1000)for(const b of [follow,stop]){const box=await b.boundingBox();expect(box.height).toBeGreaterThanOrEqual(44)}
   if(width>=1000)await expect(head(page,'Waiting for you')).toContainText('1 not followed')
   expect(await noSideways(page)).toBe(true)
   await page.screenshot({path:`${shots}/home-waiting-${width}-${theme}-unfollowed.png`,fullPage:true})
   if(way==='follow'){
    await follow.click()
    await expect(page.getByText('Following “Billing export docs” again.')).toBeVisible()
    expect(w.f.box.retried).toEqual([{revision:5}]);expect(w.f.box.ended).toEqual([])
   }else{
    await stop.click()
    let dialog=page.getByRole('dialog',{name:'Stop the worker of “Billing export docs”?'})
    await expect(dialog).toContainText('Files it has written stay')
    await dialog.getByRole('button',{name:'Cancel',exact:true}).click()
    await expect(dialog).toHaveCount(0);expect(w.f.box.ended).toEqual([])
    await stop.click()
    dialog=page.getByRole('dialog',{name:'Stop the worker of “Billing export docs”?'})
    await dialog.getByRole('button',{name:'Stop the worker',exact:true}).click()
    await expect(page.getByText('The worker of “Billing export docs” is stopping.')).toBeVisible()
    expect(w.f.box.ended).toHaveLength(1);expect(w.f.box.ended[0]).toMatchObject({removeHistory:false,factoryOutcome:''});expect(w.f.box.retried).toEqual([])
   }
   await expect(entries(page)).toHaveCount(5)
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 console.log('ok - a worker nothing follows waits as Not followed, with Follow again and Stop the worker')
// A pipeline that failed on a machine that is not connected waits for that machine, with nothing to press but Details.
 // Once the machine reports again it is an ordinary failure that says why and offers Try again.
 for(const [width,theme,state] of [[1440,'light','disconnected'],[390,'dark','disconnected'],[1440,'dark','connected']]){
  const away=f=>{
   f.outcome.sessions.push({key:'g',title:'Invoice totals',prompt:'p',state:'failed',note:'Not started: That machine is offline.',updatedAt:now-70*MIN,stage:0,stages:[{kind:'code',tool:'opencode',model:'',state:'pending',requestId:'r'}]})
   f.routes['/api/v2/machines/health']={serverNow:now,machines:[{agentId:'a1',host:'Workshop',state}]}
   f.routes[`/api/v2/gaffer/outcomes/${oid}/sessions/g/retry`]=()=>{throw new Error('retried a pipeline whose machine is away')}
  }
  const w=await open(width,theme,away),page=w.page
  try{
   const item=entries(page).filter({hasText:'Invoice totals'})
   await expect(entries(page)).toHaveCount(6)
   if(state==='connected'){
    await expect(item).toContainText('Failed')
    await expect(item).toContainText('Not started: That machine is offline.')
    await expect(item.getByRole('button',{name:'Try again',exact:true})).toBeVisible()
   }else{
    await expect(item).toContainText('Waiting for Workshop')
    await expect(item).toContainText('Workshop is not connected, so nothing can start there. Try again is offered once it is back.')
    await expect(item.getByRole('button')).toHaveCount(0)
    await expect(item.getByRole('link',{name:'Details and other actions for Invoice totals'})).toBeVisible()
    if(width>=1000)await expect(head(page,'Waiting for you')).toContainText('1 waiting for a machine')
   }
   expect(await noSideways(page)).toBe(true)
   await page.screenshot({path:`${shots}/home-waiting-${width}-${theme}-${state}.png`,fullPage:true})
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 console.log('ok - a pipeline that failed on a machine that is away waits for it, and offers Try again once it is back')
// A later stage that could not start, its session let go: it waits as Failed with the reason, and is tried again from here.
 for(const [width,theme] of [[1440,'light'],[390,'dark']]){
  const note='The review stage was not started: That agent isn’t installed on that machine.'
  const refused=f=>{
   f.box.retried=[]
   f.outcome.sessions.push({key:'h',title:'Payment reminders',prompt:'p',state:'unfollowed',note,updatedAt:now-70*MIN,stage:1,stages:[{kind:'code',tool:'opencode',model:'',state:'done',requestId:'r'},{kind:'review',tool:'claude',model:'',state:'pending',requestId:'r'}]})
   f.routes[`/api/v2/gaffer/outcomes/${oid}/sessions/h/retry`]=request=>{f.box.retried.push(request.postDataJSON());Object.assign(f.outcome.sessions[4],{state:'waiting',note:'Waiting its turn.'});f.outcome.revision++;return f.outcome}
  }
  const w=await open(width,theme,refused),page=w.page
  try{
   const item=entries(page).filter({hasText:'Payment reminders'}),again=item.getByRole('button',{name:'Try again',exact:true})
   await expect(entries(page)).toHaveCount(6)
   await expect(item).toContainText('Failed');await expect(item).toContainText(note)
   await expect(again).toBeVisible()
   if(width<1000)expect((await again.boundingBox()).height).toBeGreaterThanOrEqual(44)
   else await expect(head(page,'Waiting for you')).toContainText('2 failed')
   expect(await noSideways(page)).toBe(true)
   await page.screenshot({path:`${shots}/home-waiting-${width}-${theme}-refused.png`,fullPage:true})
   await again.click()
   await expect(entries(page)).toHaveCount(5)
   expect(w.f.box.retried).toEqual([{revision:5}])
   expect(w.state.unexpected).toEqual([]);expect(w.errors).toEqual([])
  }finally{await w.context.close()}
 }
 console.log('ok - a later stage that could not start waits as Failed with its reason and Try again')
// The four captures kept in docs/images/ui, at twice the pixel density and as the person sees the screen (not full page).
 // Saved only when REET_UI_SCREENSHOTS names a folder.
 if(process.env.REET_UI_SCREENSHOTS){
  const shoot=async(width,theme,name,prepare,tall)=>{
   const f=fixture()
   const w=await openWorkspace(browser,{width,height:tall||(width<500?844:width<1000?1112:900),theme,touch:width<1000,scale:2,routes:f.routes}),page=w.page
   try{
    await page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
    await page.goto(`${base}/`)
    await expect(entries(page)).toHaveCount(width<600?1:2)
    await prepare(page)
    await page.evaluate(()=>document.fonts.ready)
    await page.waitForTimeout(600)
    await page.screenshot({path:`${shots}/home-rework-${name}.png`,fullPage:false})
   }finally{await w.context.close()}
  }
  const view=(page,name)=>page.getByRole('group',{name:'Home view',exact:true}).getByRole('button',{name,exact:true}).click()
  await shoot(1440,'light','1440-light',async page=>{await view(page,'List')},1000)
  await shoot(1440,'dark','1440-dark',async page=>{await view(page,'Board');await head(page,'Waiting for you').click();await expect(head(page,'Waiting for you')).toHaveAttribute('aria-expanded','false')},1000)
  await shoot(834,'light','834-light',async()=>{})
  await shoot(390,'dark','390-dark',async()=>{},812)
  console.log('ok - Home captures saved')
 }
 console.log('Home waiting: five entries in priority order with the summary, a pipeline’s session once with Allow and Deny, the finished session left to Continue working and the board as not seen yet, the title and bell at 5, Move to next stage confirmed and posted once, Factory working without you closed then remembered, both views kept, nothing waiting in one line, rows lined up at 1440 light and dark, cards narrowed by Projects at 834, 390 and 320, Details a link, the bell listing what it counts with links to the Factory, paging back to the preview on a new project, a desk shell never in Waiting for you, the title or the bell, its pane still opening from the desk, a gone pane explained, Resume desk and Open Desks above what waits at 390 and 834 in both themes, only desk shells not called nothing running, a failed desk read still keeping them out, skills new on a machine as one entry opening their review, ok')
}finally{await browser.close()}

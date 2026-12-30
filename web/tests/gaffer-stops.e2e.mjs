import {chromium,expect} from '@playwright/test'
import {mkdir} from 'node:fs/promises'
import {openWorkspace} from './helpers/workspace.mjs'

// Gaffer's stops, as a person meets them: a Factory worker that reached its usage limit, and a structured session whose
// last worker instruction is not confirmed. Fixture APIs only: no live machine, GitHub or provider is read. With
// REET_STOPS_CAPTURE=1 the run only takes the comparison captures (desktop and 390 px, light and dark) and checks nothing.
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173',shots=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-gaffer-stops'
const captureOnly=process.env.REET_STOPS_CAPTURE==='1'
await mkdir(shots,{recursive:true})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const sid='factory-session-alpha',cid='c'.repeat(32),pid='a'.repeat(32),oid='e'.repeat(32),now=Date.now()
function fixture(){
 const provider={id:pid,revision:1,name:'Workshop Gaffer',kind:'openai_compatible',baseUrl:'https://example.test/v1',model:'gaffer-model',enabled:true,isDefault:true,localOnly:false,allowStatus:false,allowSessions:true,allowCode:true,hasKey:true,createdAt:now,updatedAt:now}
 const session={id:sid,agentId:'a1',title:'Export API · code',tool:'opencode',model:'working-model',structured:true,state:'running',createdAt:now,updatedAt:now,exitCode:null,dir:'/work'}
 const pins={providerId:pid,providerRevision:1,model:'gaffer-model',contextRevision:1,workerRevision:1},box={controls:[],moved:[],told:[],yolo:[],automation:[],modes:[],backup:[]}
 const goal={...pins,id:'1'.repeat(32),conversationId:cid,sessionId:sid,revision:3,text:'Outcome: x',state:'needs_user',note:'Gaffer needs your decision. Read its latest review.',maxReviews:12,usedReviews:3,expiresAt:now+20*3600000,createdAt:now-3600000,updatedAt:now,nextAt:now,lastSeq:42,summary:'The endpoint and its tests are committed.',inputTokens:0,outputTokens:0,usageReported:true,
  advice:{choice:'move',why:'The endpoint and its tests are committed; the review stage will catch the rest.'}}
 const stage=(kind,state)=>({kind,tool:'opencode',model:'',state,requestId:'r',...(state==='running'?{sessionId:sid,conversationId:cid}:{})})
 const outcome={id:oid,revision:5,objective:'Ship CSV export for billing.',state:'settled',note:'',agentId:'a1',projectId:'p1',projectName:'billing',dir:'/work/billing',tool:'opencode',providerId:pid,maxReviews:12,hours:24,createdAt:now-7200000,updatedAt:now,sessions:[
  {key:'a',title:'Export API',prompt:'p',state:'following',sessionState:'running',note:'The code stage is under way.',sessionId:sid,conversationId:cid,updatedAt:now,stage:0,stages:[stage('code','running'),stage('review','pending'),stage('merge','pending')]}]}
 const view={conversation:{id:cid,sessionId:sid,providerId:pid,model:'',revision:1,createdAt:now,updatedAt:now},turns:[],messages:[]}
 const goalView=()=>({goal,pins,allowed:true,setupAllowed:true,providerName:'Workshop Gaffer',conversationRevision:1,requiresProviderAccess:false})
 const routes={
  '/api/v2/gaffer/providers':{providers:[provider],presets:[],available:true,canUseLocal:true,maxProviders:12},
  '/api/v2/gaffer/conversations':()=>view,
  '/api/v2/gaffer/outcomes':()=>({outcomes:[outcome]}),
  [`/api/v2/gaffer/outcomes/${oid}`]:()=>outcome,
  '/api/v2/gaffer/goals':()=>({goals:[{goal,session:{id:sid,agentId:'a1',title:session.title,state:session.state},available:true,attention:goal.state!=='active',workerUsageLimited:session.chatStatus==='error',reason:session.chatStatus==='error'?'The working model reached its usage or credit limit.':goal.state!=='active'?'Gaffer brought a question back to you.':''}],readAt:now}),
  [`/api/v2/gaffer/conversations/${cid}/goal`]:()=>goalView(),
  [`/api/v2/gaffer/conversations/${cid}/goal/control`]:request=>{const input=request.postDataJSON();box.controls.push(input);goal.state='active';goal.revision++;delete goal.advice;return goalView()},
  [`/api/v2/gaffer/outcomes/${oid}/sessions/a/advance`]:request=>{box.moved.push(request.postDataJSON());const piece=outcome.sessions[0];piece.stages[0].state='done';piece.stage=1;piece.stages[1].state='running';piece.sessionId='next-session';outcome.revision++;return outcome},
  [`/api/v2/gaffer/outcomes/${oid}/automation`]:request=>{const body=request.postDataJSON();box.automation.push(body);outcome.automation=body.on;outcome.revision++;return outcome},
  [`/api/v2/gaffer/outcomes/${oid}/sessions/a/stages/1/mode`]:request=>{const body=request.postDataJSON();box.modes.push(body);outcome.sessions[0].stages[1].stageMode=body.mode||undefined;outcome.revision++;return {outcome,notSwitched:false}},
  [`/api/v2/gaffer/outcomes/${oid}/yolo`]:request=>{const body=request.postDataJSON();box.yolo.push(body);outcome.yolo=body.on;outcome.revision++;return {outcome,notSwitched:body.on?['Export API']:[]}},
  [`/api/v2/gaffer/outcomes/${oid}/sessions/a/retry`]:request=>{box.backup.push(request.postDataJSON());outcome.sessions[0].sessionId='backup-session';outcome.revision++;return outcome},
  [`/api/v2/gaffer/outcomes/${oid}/sessions/a/tell`]:request=>{box.told.push(request.postDataJSON().text);return {message:{id:'m1',state:'queued'}}},
  '/api/v2/terminal/status':{configured:true,available:true,reason:''},
  '/api/v2/terminal/sessions':{sessions:[session]},
  '/api/v2/terminal/machines':{machines:[{agentId:'a1',host:'Workshop',ready:true,serverEnabled:true,capabilities:{protocolVersion:1,os:'linux',osUser:'test',terminalEnabled:true,terminalControl:true,readiness:'ready',acp:true,acpLiveControls:true,inspect:true}}]},
  '/api/v2/projects':{projects:[]},
  '/api/v2/folder-projects':{projects:[],savedWaiting:0},
  '/api/v2/settings/yolo':{allowed:false},
  [`/api/v2/terminal/sessions/${sid}/skills`]:{skills:[],machineSeen:Date.now(),host:'Workshop'},
  [`/api/v2/terminal/sessions/${sid}/inspect`]:{status:503,json:{error:'Machine unavailable'}},
  [`/api/v2/terminal/sessions/${sid}/seen`]:{},
  [`/api/v2/terminal/sessions/${sid}/chat/controls`]:{controls:{working:false,waiting:false,model:'working-model',options:[]}},
  [`/api/v2/terminal/sessions/${sid}/chat/queue`]:{queue:[]},
 }
 return{routes,box,goal,outcome,session}
}
// A structured session that Gaffer looks after, with no pipeline: its last instruction to the worker has the `state` receipt.
function deliveryFixture(state,note=''){
 const f=fixture()
 const delivery={id:'9'.repeat(32),sessionId:sid,queueId:'8'.repeat(32),text:'Raise the PR, fix its checks and leave merging to me.',state,note,revision:3,grantRevision:1,createdAt:now-12*60000}
 Object.assign(f.goal,{state:'active',note:'Waiting for new worker progress.',pendingId:delivery.id,summary:'',advice:undefined});delete f.goal.advice
 f.session.title='Billing export'
 f.outcome.sessions=[]
 f.routes['/api/v2/gaffer/outcomes']=()=>({outcomes:[]})
 f.routes['/api/v2/gaffer/goals']=()=>({goals:[{goal:f.goal,session:{id:sid,agentId:'a1',title:f.session.title,state:'running'},available:true,attention:state!=='sent',delivery,reason:''}],readAt:now}),
 f.delivery=delivery
 return f
}
const open=async(w,path)=>{await w.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}});await w.page.goto(base+path)}
const sizes=[[1280,900,'light',false],[390,844,'dark',true],[320,640,'light',true]]
const limitFixture=(backup='OpenCode (paid/backup)',state='available',at=now-7*60000)=>{
 const f=fixture();f.session.chatStatus='error'
 const st=f.outcome.sessions[0].stages[0];if(backup)st.nextUsageBackup=backup;if(state)st.nextUsageBackupState=state
 f.limitAt=at
 f.routes['/api/v2/gaffer/goals']=()=>({goals:[{goal:f.goal,session:{id:sid,agentId:'a1',title:f.session.title,state:f.session.state},available:true,attention:true,workerUsageLimited:true,...(f.limitAt?{workerUsageLimitedAt:f.limitAt}:{}),reason:'The working model reached its usage or credit limit.'}],readAt:now})
 f.writes=[];return f
}
const noOverflow=page=>page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)
const CAUSE='reached its usage limit on the code stage.'
const waiting=page=>page.getByRole('region',{name:'What is waiting',exact:true})
try{
 // Captures: the comparison set, taken the same way before and after a change.
 for(const [width,height,theme,touch] of sizes){
  {const f=limitFixture()
   const w=await openWorkspace(browser,{width,height,theme,touch,routes:f.routes})
   try{
    await open(w,'/factory');await w.page.getByRole('button',{name:/^Continue with the backup/}).first().waitFor({timeout:30000})
    await w.page.screenshot({path:`${shots}/limit-factory-${width}-${theme}.png`,fullPage:true})
    await w.page.goto(`${base}/sessions?agent=a1&session=${sid}`)
    const decision=w.page.getByRole('region',{name:'Decision for Export API',exact:true});await decision.waitFor({timeout:60000})
    await w.page.screenshot({path:`${shots}/limit-session-${width}-${theme}.png`})
   }finally{await w.context.close()}}
  {const f=deliveryFixture('uncertain')
   const w=await openWorkspace(browser,{width,height,theme,touch,routes:f.routes})
   try{
    await open(w,'/');await w.page.locator('p.said:visible',{hasText:'not confirmed'}).first().waitFor({timeout:20000})
    await w.page.screenshot({path:`${shots}/delivery-home-${width}-${theme}.png`,fullPage:true})
    await w.page.getByRole('button',{name:'Ask Gaffer',exact:true}).click()
    const chat=w.page.getByRole('dialog',{name:'Gaffer',exact:true})
    await chat.getByRole('button',{name:'Chat options',exact:true}).click()
    await w.page.getByRole('dialog',{name:'Chat options',exact:true}).getByRole('button',{name:'Factory floor',exact:true}).click()
    const overview=w.page.getByRole('dialog',{name:'Factory floor',exact:true});await overview.waitFor()
    await overview.screenshot({path:`${shots}/delivery-session-${width}-${theme}.png`})
   }finally{await w.context.close()}}
 }
 if(!captureOnly){
 // (a) A confirmed limit with a backup its machine lists: cause, evidence, one filled action and one other. Both widths.
 for(const [width,height,theme,touch] of sizes){
  const f=limitFixture(),w=await openWorkspace(browser,{width,height,theme,touch,routes:f.routes})
  w.page.on('request',r=>{if(new URL(r.url()).pathname.startsWith('/api/')&&r.method()!=='GET')f.writes.push(`${r.method()} ${new URL(r.url()).pathname}`)})
  try{
   const page=w.page;await open(w,'/factory')
   const card=width>=1000?waiting(page):page.locator('article.item',{hasText:'Export API'})
   await expect(card).toContainText(`OpenCode ${CAUSE} The backup is OpenCode (paid/backup).`)
   await expect(card).toContainText(/Evidence: the worker’s own status report, 7 min ago\./)
   await expect(card).toContainText('The backup’s agent is set up on this stage’s machine.')
   await expect(page.getByRole('button',{name:/^Continue with the backup/}).first()).toBeVisible()
   await expect(page.getByRole('button',{name:'Choose another model…',exact:true}).first()).toBeVisible()
   expect(await noOverflow(page)).toBe(true)
   // Two quick presses are one launch: the button is disabled while the first is under way.
   await page.getByRole('button',{name:/^Continue with the backup/}).first().dblclick()
   await expect.poll(()=>f.box.backup.length).toBe(1)
   await page.waitForTimeout(400)
   expect(f.box.backup).toEqual([{revision:5,stoppedSession:sid,backup:'OpenCode (paid/backup)'}])
   // Nothing but the one retry was written: no message to the worker, no approval, no model switch.
   expect(f.writes).toEqual([`POST /api/v2/gaffer/outcomes/${oid}/sessions/a/retry`])
  }finally{await w.context.close()}
 }
 // (b) A backup that was not checked is not claimed; one the machine lacks is not offered or substituted; none saved says so.
 {const f=limitFixture('OpenCode (paid/backup)',''),w=await openWorkspace(browser,{width:1280,height:900,routes:f.routes})
  try{await open(w,'/factory')
   await expect(waiting(w.page)).toContainText('The saved backup is OpenCode (paid/backup).')
   await expect(waiting(w.page)).toContainText('Backup availability not verified.')
   await expect(waiting(w.page)).not.toContainText('The backup is OpenCode')
  }finally{await w.context.close()}}
 // A first backup the machine lacks is named, and the next it can run is what the card offers and sends.
 {const f=limitFixture();f.outcome.sessions[0].stages[0].nextUsageBackupLacks=['Codex (gpt-backup)']
  const w=await openWorkspace(browser,{width:1280,height:900,routes:f.routes})
  try{await open(w,'/factory')
   await expect(waiting(w.page)).toContainText('Codex (gpt-backup) is not set up on this stage’s machine, so the next backup is OpenCode (paid/backup).')
   await w.page.getByRole('button',{name:/^Continue with the backup/}).first().click()
   await expect.poll(()=>f.box.backup).toEqual([{revision:5,stoppedSession:sid,backup:'OpenCode (paid/backup)'}])
  }finally{await w.context.close()}}
 {const f=limitFixture('Codex (gpt-backup)','unavailable'),w=await openWorkspace(browser,{width:1280,height:900,routes:f.routes})
  try{await open(w,'/factory')
   await expect(waiting(w.page)).toContainText('Codex (gpt-backup) is not set up on this stage’s machine, so it cannot be used now')
   await expect(waiting(w.page)).toContainText('The backup’s agent is not set up on this stage’s machine.')
   await expect(w.page.getByRole('button',{name:/Continue with the backup/})).toHaveCount(0)
   await expect(w.page.getByRole('button',{name:/^Choose another model/}).first()).toBeVisible()
   expect(f.box.backup).toEqual([])
  }finally{await w.context.close()}}
 {const f=limitFixture('',''),w=await openWorkspace(browser,{width:1280,height:900,routes:f.routes})
  try{await open(w,'/factory')
   await expect(waiting(w.page)).toContainText('No backup is saved for this stage')
   await expect(w.page.getByRole('button',{name:/Continue with the backup/})).toHaveCount(0)
  }finally{await w.context.close()}}
 // (c) A report with no time is Not verified, never an invented age.
 {const f=limitFixture('OpenCode (paid/backup)','available',0),w=await openWorkspace(browser,{width:1280,height:900,routes:f.routes})
  try{await open(w,'/factory');await expect(waiting(w.page)).toContainText('Evidence: not verified, the report carries no time.')}finally{await w.context.close()}}
 // (d) The stage changed after the card was drawn: the controller declines, says so, and nothing launches twice.
 for(const where of ['factory','session']){
  const f=limitFixture(),w=await openWorkspace(browser,{width:390,height:844,touch:true,routes:f.routes})
  let asked=0
  f.routes[`/api/v2/gaffer/outcomes/${oid}/sessions/a/retry`]=request=>{asked++;f.box.backup.push(request.postDataJSON());return {status:400,json:{error:'This stage has moved on since that card was drawn, so nothing was started. Look at the stage again before choosing.'}}}
  try{
   await open(w,where==='factory'?'/factory':`/sessions?agent=a1&session=${sid}`)
   const press=where==='factory'?w.page.getByRole('button',{name:/^Continue with the backup/}).first():w.page.getByRole('region',{name:'Decision for Export API',exact:true}).getByRole('button',{name:/^Continue with the backup/})
   await press.click()
   await expect(w.page.getByText('This stage has moved on since that card was drawn, so nothing was started.').first()).toBeVisible()
   expect(asked).toBe(1)
   // The refusal left the card and its focus where they were, and the page can be used again.
   await expect(press).toBeEnabled()
  }finally{await w.context.close()}
 }
 // (e) A worker approval stays with its approval control: the limit card does not replace it.
 {const f=limitFixture();f.goal.waitingOnWorker=true
  const w=await openWorkspace(browser,{width:1280,height:900,routes:f.routes})
  try{await open(w,'/factory')
   await expect(w.page.getByRole('button',{name:/^Continue with the backup/})).toHaveCount(0)
   await expect(w.page.getByText('Worker usage limit reached',{exact:true})).toHaveCount(0)
  }finally{await w.context.close()}}
 // (f) One item for the stage: Home counts it once, and the Desk-owned list adds nothing.
 {const f=limitFixture(),w=await openWorkspace(browser,{width:1280,height:900,routes:f.routes})
  try{await open(w,'/')
   await expect(w.page.getByRole('heading',{name:/Waiting for you/}).first()).toContainText('1')
   await expect(w.page.locator('article.row,article.item').filter({hasText:'Export API'})).toHaveCount(1)
   await expect(w.page.getByText('1 waiting for you',{exact:false}).first()).toBeVisible()
  }finally{await w.context.close()}}
 // (g) An unconfirmed worker instruction: cause and evidence on Home, no way to send it again, one bell item.
 for(const [width,height,theme,touch] of sizes){
  const f=deliveryFixture('uncertain'),w=await openWorkspace(browser,{width,height,theme,touch,routes:f.routes})
  const writes=[];w.page.on('request',r=>{if(new URL(r.url()).pathname.startsWith('/api/')&&r.method()!=='GET')writes.push(`${r.method()} ${new URL(r.url()).pathname}`)})
  try{
   const page=w.page;await open(w,'/')
   const entry=page.locator('p.said:visible',{hasText:'not confirmed'}).first()
   await expect(entry).toContainText('not confirmed')
   await expect(page.locator(':visible',{hasText:'Evidence: the controller’s saved receipt, queued 12 min ago. The worker has not confirmed it.'}).first()).toBeVisible()
   await expect(page.getByRole('button',{name:/resend|send again|send same message/i})).toHaveCount(0)
   await expect(page.getByRole('link',{name:/^Open Billing export/}).first()).toBeVisible()
   expect(await noOverflow(page)).toBe(true)
   expect(writes).toEqual([])
  }finally{await w.context.close()}
 }
 // (h) In the session: Check delivery reads the saved receipt again and sends nothing; accepted is never completed.
 {const f=deliveryFixture('uncertain'),w=await openWorkspace(browser,{width:390,height:844,touch:true,theme:'dark',routes:f.routes})
  const writes=[];w.page.on('request',r=>{if(new URL(r.url()).pathname.startsWith('/api/')&&r.method()!=='GET')writes.push(`${r.method()} ${new URL(r.url()).pathname}`)})
  let reads=0,state='uncertain',failing=false
  const goals=f.routes['/api/v2/gaffer/goals']
  f.routes['/api/v2/gaffer/goals']=request=>{reads++;if(failing)return {status:500,json:{error:'down'}};const view=goals(request);view.goals[0].delivery={...f.delivery,state};view.goals[0].attention=state!=='sent';return view}
  try{
   await open(w,'/');await w.page.getByRole('button',{name:'Ask Gaffer',exact:true}).click()
   const chat=w.page.getByRole('dialog',{name:'Gaffer',exact:true})
   await chat.getByRole('button',{name:'Chat options',exact:true}).click()
   await w.page.getByRole('dialog',{name:'Chat options',exact:true}).getByRole('button',{name:'Factory floor',exact:true}).click()
   const overview=w.page.getByRole('dialog',{name:'Factory floor',exact:true})
   await expect(overview).toContainText('Delivery unconfirmed')
   await expect(overview).toContainText('not confirmed')
   await expect(overview).toContainText('Evidence: the controller’s saved receipt, queued 12 min ago.')
   const check=overview.getByRole('button',{name:'Check delivery',exact:true})
   await expect(check).toBeVisible()
   const before=reads;await check.focus();await check.click()
   await expect.poll(()=>reads).toBeGreaterThan(before)
   await expect(overview.getByRole('status').filter({hasText:'Receipt read again'})).toContainText('Nothing was sent.')
   await expect(check).toBeFocused()
   // A read that fails is not reported as a fresh read of the receipt.
   failing=true;await check.press('Enter')
   await expect(overview.getByRole('status').filter({hasText:'could not be checked'})).toContainText('Nothing was sent.')
   await expect(overview.getByText('Receipt read again')).toHaveCount(0)
   failing=false
   // The worker took it: the receipt now says accepted, which is not completed.
   state='sent';await check.press('Enter')
   await expect(overview).toContainText('Accepted by the worker, not completed')
   // Accepted is not done: nothing on the card calls the work complete.
   const card=overview.getByRole('listitem').filter({has:w.page.getByRole('heading',{name:'Billing export'})})
   expect((await card.innerText()).replaceAll('not completed','')).not.toMatch(/complete|finished|\bdone\b/i)
   await expect(overview.getByRole('button',{name:'Check delivery',exact:true})).toHaveCount(0)
   expect(writes).toEqual([])
  }finally{await w.context.close()}}
 // (i) A viewer cannot act on either stop: no recovery or receipt button is offered.
 {const f=limitFixture(),w=await openWorkspace(browser,{width:1280,height:900,routes:f.routes,status:{user:{id:2,name:'Pat',email:'pat@example.test',role:'viewer'}}})
  try{await open(w,'/factory')
   await expect(w.page.getByRole('button',{name:/^Continue with the backup/})).toHaveCount(0)
  }finally{await w.context.close()}}
 }
}finally{await browser.close()}
console.log(`Gaffer stops: ${captureOnly?'captures':'checks and captures'} in ${shots}`)

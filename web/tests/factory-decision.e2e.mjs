import {chromium,expect} from '@playwright/test'
import {mkdir} from 'node:fs/promises'
import {openWorkspace} from './helpers/workspace.mjs'

// A Factory pipeline's decision is shown in the session doing its stage in hand, as the same clickable choices the
// Factory card has, with the recommended one first. A session that is not the stage in hand shows none.
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173',shots=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-factory-decision'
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
  ...Object.fromEntries([1,2].map(at=>[`/api/v2/gaffer/outcomes/${oid}/sessions/a/stages/${at}/mode`,request=>{const body=request.postDataJSON();box.modes.push(body);outcome.sessions[0].stages[at].stageMode=body.mode||undefined;outcome.revision++;return {outcome,notSwitched:false}}])),
  [`/api/v2/gaffer/outcomes/${oid}/yolo`]:request=>{const body=request.postDataJSON();box.yolo.push(body);outcome.yolo=body.on;outcome.sessions[0].autoMerge=outcome.sessions[0].yoloMergeOk=body.on&&!!body.merge;outcome.revision++;return {outcome,notSwitched:body.on?['Export API']:[]}},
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
try{
 for(const [width,theme] of [[1440,'light'],[390,'dark']]){
  const f=fixture(),w=await openWorkspace(browser,{width,height:width<500?844:1000,theme,touch:width<1000,routes:f.routes})
  await w.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
  try{
   const page=w.page
   await page.goto(`${base}/sessions?agent=a1&session=${sid}`)
   await page.locator('.session-screen header.head').waitFor({state:'visible',timeout:60000})
   const decision=page.getByRole('region',{name:'Decision for Export API',exact:true})
   await expect(decision).toBeVisible()
   await expect(decision).toContainText('Code stage');await expect(decision).toContainText('Gaffer brought a question back to you.')
   // Gaffer's recommendation leads, marked, with its reason. There is nothing to open: this is the session.
   await expect(decision).toContainText('Gaffer recommends: Move to next stage. The endpoint and its tests are committed; the review stage will catch the rest.')
   // The card says who decides and why, and its pointer to the latest review opens that review in place.
   await expect(decision).toContainText('You decide this outcome’s decisions.')
   const review=decision.locator('details.review')
   await expect(review).toContainText('Gaffer’s latest review')
   await review.locator('summary').click()
   await expect(review.getByText('The endpoint and its tests are committed.',{exact:true})).toBeVisible()
   const choices=decision.getByRole('group',{name:'Choices for Export API',exact:true}).getByRole('button')
   await expect(choices).toHaveText(['Move to next stage Recommended','Have Gaffer look again','Tell the agent…','Restart stage…'])
   await expect(decision.getByRole('link',{name:'Export API',exact:true})).toHaveAttribute('href',`/factory#pipeline-${oid}-a`)
   expect(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth)).toBe(true)
   await page.screenshot({path:`${shots}/factory-decision-${width}-${theme}.png`})
   // The decision sits above the conversation, so it can be minimised to a line and brought back.
   const fold=decision.getByRole('button',{name:'Minimise',exact:true})
   await expect(fold).toHaveAttribute('aria-expanded','true');await fold.click()
   await expect(choices).toHaveCount(0);await expect(decision).toContainText('Waiting for your decision')
   expect((await decision.boundingBox()).height).toBeLessThan(120)
   await page.screenshot({path:`${shots}/factory-decision-minimised-${width}-${theme}.png`})
   const show=decision.getByRole('button',{name:'Show decision',exact:true})
   await expect(show).toHaveAttribute('aria-expanded','false');await show.click()
   await expect(choices).toHaveCount(4)
   // Telling the agent is done here, in the person's own words.
   await decision.getByRole('button',{name:'Tell the agent…',exact:true}).click()
   const note=page.getByRole('dialog',{name:'Tell the agent of “Export API”',exact:true})
   await expect(note.getByRole('textbox',{name:'Instruction',exact:true})).toHaveValue('')
   await note.getByRole('textbox',{name:'Instruction',exact:true}).fill('Add the missing error case.')
   await note.getByRole('button',{name:'Send to the agent',exact:true}).click()
   await expect(page.getByRole('status').filter({hasText:'instruction'})).toHaveText('Your instruction is with the agent of “Export API” for its next turn.');expect(f.box.told).toEqual(['Add the missing error case.'])
   // Moving on asks first, then names the stage the person was shown. The decision then leaves this session with the stage.
   await decision.getByRole('button',{name:'Move to next stage Recommended',exact:true}).click()
   await page.getByRole('dialog',{name:'Move “Export API” on to review?',exact:true}).getByRole('button',{name:'Move on',exact:true}).click()
   await expect.poll(()=>f.box.moved).toEqual([{confirmed:true,stage:'code'}])
   await expect(decision).toHaveCount(0)
   expect(w.state.unexpected).toEqual([])
  }finally{await w.context.close()}
 }
 // Having Gaffer look again resumes the stage's goal under its current permissions, and the decision goes.
 const f=fixture(),w=await openWorkspace(browser,{width:1280,height:900,routes:f.routes})
 await w.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
 try{
  await w.page.goto(`${base}/sessions?agent=a1&session=${sid}`)
  const decision=w.page.getByRole('region',{name:'Decision for Export API',exact:true})
  await decision.getByRole('button',{name:'Have Gaffer look again',exact:true}).click()
  await expect.poll(()=>f.box.controls).toEqual([{revision:3,action:'resume',pins:{providerId:pid,providerRevision:1,model:'gaffer-model',contextRevision:1,workerRevision:1},confirmed:true}])
  await expect(w.page.getByRole('status').filter({hasText:'reviewing'})).toHaveText('Gaffer is reviewing “Export API” again.')
  await expect(decision).toHaveCount(0)
 }finally{await w.context.close()}
 // The working model fails after the review. Its usage limit replaces stale advice on both surfaces.
 const quota=fixture(),qw=await openWorkspace(browser,{width:1280,height:900,routes:quota.routes})
 quota.session.chatStatus='error'
 quota.outcome.sessions[0].stages[0].nextUsageBackup='OpenCode (paid/backup)';quota.outcome.sessions[0].stages[0].nextUsageBackupState='available'
 // The exhausted agent's plan, as the page already reads it for the detail's Plan left.
 const spent=()=>({state:'read',sentence:'',planLimits:true,checkedAt:now,accounts:[{tool:'opencode',state:'signed_in',method:'subscription',account:'me@example.test',plan:'go',limitsState:'read',limitsAt:now,limits:[{kind:'week',usedPercent:100,resetsAt:now+2*3600000}]}]})
 quota.routes['/api/v2/machines/a1/accounts']=spent
 quota.routes['/api/v2/terminal/machines']={machines:[{agentId:'a1',host:'Workshop',ready:true,serverEnabled:true,capabilities:{protocolVersion:1,os:'linux',osUser:'test',terminalEnabled:true,terminalControl:true,readiness:'ready',acp:true,acpLiveControls:true,inspect:true,agentAccounts:true}}]}
 await qw.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
 try {
  const page=qw.page
  await page.goto(`${base}/factory`)
  await expect(page.getByText('Worker usage limit reached',{exact:true})).toBeVisible()
  await expect(page.getByRole('button',{name:/^Continue with the backup/})).toBeVisible()
  await expect(page.getByText('Gaffer recommends:',{exact:false})).toHaveCount(0)
  // What happened, what each choice does and how much of the plan is left, from the stage's own record and the plan read the page already has.
  const waits=page.getByRole('region',{name:'What is waiting',exact:true})
  await expect(waits).toContainText('OpenCode reached its usage limit on the code stage. The backup is OpenCode (paid/backup). Either choice carries on in the same folder and branch.')
  await page.screenshot({path:`${shots}/factory-usage-limit-1280.png`})
  await expect(waits).toContainText(/OpenCode plan: Week 0% left, resets in (2 h|1 h \d+ min)\./)
  await expect(page.getByRole('button',{name:'Choose another model…',exact:true})).toBeVisible()
  await page.goto(`${base}/sessions?agent=a1&session=${sid}`)
  const decision=page.getByRole('region',{name:'Decision for Export API',exact:true})
  await expect(decision).toContainText('OpenCode reached its usage limit on the code stage. The backup is OpenCode (paid/backup). Either choice carries on in the same folder and branch.')
  await expect(decision.getByRole('button',{name:'Have Gaffer look again',exact:true})).toHaveCount(0)
  await decision.getByRole('button',{name:/^Continue with the backup/}).click()
  await expect.poll(()=>quota.box.backup).toEqual([{revision:5,stoppedSession:sid,backup:'OpenCode (paid/backup)'}])
  await expect(decision).toHaveCount(0)
 } finally {await qw.context.close()}
 // Without a saved backup, the Factory card can start a different model directly, with an effort the machine reports.
 for(const [width,theme] of [[1280,'light'],[1280,'dark'],[1024,'light'],[1024,'dark'],[768,'light'],[768,'dark'],[390,'light'],[390,'dark']]){
 const alternate=fixture(),aw=await openWorkspace(browser,{width,height:width<500?844:900,theme,touch:width<1000,routes:alternate.routes})
 alternate.session.chatStatus='error'
 alternate.routes['/api/v2/terminal/machines']={machines:[{agentId:'a1',host:'Workshop',ready:true,serverEnabled:true,capabilities:{protocolVersion:1,os:'linux',osUser:'test',terminalEnabled:true,terminalControl:true,readiness:'ready',acp:true,acpLiveControls:true,acpStartOptions:true,inspect:true,
  acpAgents:[{tool:'opencode',adapter:'opencode',state:'available',minimumVersion:'1',options:[{id:'variant',category:'thought_level',values:['default','low','high']}]}]}}]}
 if(width<1000)await aw.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
 try {
  const page=aw.page
  await page.goto(`${base}/factory`)
  await page.getByRole('button',{name:/Choose another model/}).first().click()
  const dialog=page.getByRole('dialog',{name:'Continue with another model',exact:true})
  await expect(dialog).toContainText('Gaffer will resume the code stage in the same folder and branch.')
  await expect(dialog.getByRole('button',{name:'Continue stage',exact:true})).toBeDisabled()
  await dialog.getByRole('combobox',{name:'Replacement model',exact:true}).selectOption({label:'Other…'})
  await dialog.getByRole('textbox',{name:'Replacement model name',exact:true}).fill('paid/new-model')
  const effort=dialog.getByRole('combobox',{name:'Effort',exact:true})
  await expect(effort.locator('option')).toHaveText(['Agent’s default effort','Low','High'])
  await effort.selectOption('high')
  if(width<1000)expect((await effort.boundingBox()).height).toBeGreaterThanOrEqual(44)
  expect(await dialog.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
  await dialog.screenshot({path:`${shots}/factory-recover-effort-${width}-${theme}.png`})
  await dialog.getByRole('button',{name:'Continue stage',exact:true}).click()
  await expect.poll(()=>alternate.box.backup).toEqual([{revision:5,stoppedSession:sid,worker:{tool:'opencode',model:'paid/new-model',effort:'high'}}])
  expect(new URL(page.url()).pathname).toBe('/factory')
 } finally {await aw.context.close()}
 }
 // A backup already took over once and has run out too: the Factory says it is the second stop and where the stage started.
 const again=fixture(),gw=await openWorkspace(browser,{width:1280,height:900,routes:again.routes})
 again.session.chatStatus='error'
 Object.assign(again.outcome.sessions[0].stages[0],{tool:'opencode',model:'paid/backup',usageFailover:true,first:{tool:'claude',model:'opus'}})
 try {
  const page=gw.page
  await page.goto(`${base}/factory`)
  await expect(page.getByRole('region',{name:'What is waiting',exact:true})).toContainText('OpenCode (paid/backup) reached its usage limit on the code stage. Another model already took over on this stage after a usage limit; it started on Claude Code (opus). No backup is saved for this stage; choose another model to carry on in the same folder and branch.')
  await expect(page.getByRole('button',{name:/^Choose another model/})).toBeVisible()
  await expect(page.getByRole('button',{name:/^Continue with/})).toHaveCount(0)
 } finally {await gw.context.close()}
 // On a phone the Factory list item itself carries both actions, with no sideways scroll.
 const small=fixture(),sw=await openWorkspace(browser,{width:390,height:844,touch:true,routes:small.routes})
 small.session.chatStatus='error'
 small.outcome.sessions[0].stages[0].nextUsageBackup='OpenCode (paid/backup)';small.outcome.sessions[0].stages[0].nextUsageBackupState='available'
 await sw.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
 try {
  const page=sw.page
  await page.goto(`${base}/factory`)
  const item=page.locator('article.item',{hasText:'Export API'})
  await expect(item).toContainText('OpenCode reached its usage limit on the code stage. The backup is OpenCode (paid/backup).')
  await expect(item.getByRole('button',{name:/^Continue with the backup/})).toBeVisible()
  await item.getByRole('button',{name:'Choose another model…',exact:true}).click()
  await expect(page.getByRole('dialog',{name:'Continue with another model',exact:true})).toBeVisible()
  await page.getByRole('dialog',{name:'Continue with another model',exact:true}).getByRole('button',{name:'Cancel',exact:true}).click()
  await item.getByRole('button',{name:/^Continue with the backup/}).click()
  await expect.poll(()=>small.box.backup).toEqual([{revision:5,stoppedSession:sid,backup:'OpenCode (paid/backup)'}])
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
 } finally {await sw.context.close()}
 // The three choices of the launch stay in view on the pipeline's page. YOLO, after one confirmation, sets all three, so
 // the run goes to merged; each is then changed on its own. One stage can be given its own mode.
 const y=fixture()
 y.routes['/api/v2/settings/yolo']={allowed:true}
 const yw=await openWorkspace(browser,{width:1280,height:900,routes:y.routes})
 await yw.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
 try{
  const page=yw.page,detail=page.locator('section.detail'),run=detail.getByRole('group',{name:'How this run works',exact:true})
  const pick=(group,name)=>run.getByRole('radiogroup',{name:group,exact:true}).getByRole('radio',{name,exact:true})
  await page.goto(`${base}/factory`)
  await expect(page.getByRole('heading',{name:'Export API',level:2,exact:true})).toBeVisible()
  for(const [group,name] of [['Approvals','Ask me'],['When a stage stops','I decide'],['Merge','Wait for me']])await expect(pick(group,name)).toBeChecked()
  // A confirmation that is cancelled leaves what is saved ticked, and nothing is sent.
  await pick('Approvals','YOLO').click()
  const dialog=page.getByRole('dialog',{name:'Put this whole run on YOLO?',exact:true})
  await expect(dialog).toContainText('Each pipeline then merges once every check passes, no review thread is open and there are no conflicts')
  await dialog.getByRole('button',{name:'Cancel',exact:true}).click()
  await expect(pick('Approvals','Ask me')).toBeChecked();expect(y.box.yolo).toEqual([])
  await pick('Approvals','YOLO').click()
  await dialog.getByRole('button',{name:'Switch to YOLO',exact:true}).click()
  await expect.poll(()=>y.box.yolo).toEqual([{revision:5,on:true,confirmed:true,merge:true}])
  await expect.poll(()=>y.box.automation).toEqual([{revision:6,on:true}])
  await expect(page.getByRole('status').filter({hasText:'act without asking you'})).toContainText('The session in hand for “Export API” could not be switched')
  await expect(pick('Approvals','YOLO')).toBeChecked();await expect(pick('When a stage stops','Gaffer decides')).toBeChecked();await expect(pick('Merge','By itself when green')).toBeChecked()
  await expect(run).toContainText('Questions that need your own words still come to you.')
  // Every stage is marked: its agent will act without asking.
  await expect(detail.locator('ol .mode')).toHaveCount(y.outcome.sessions[0].stages.length)
  await page.screenshot({path:`${shots}/factory-yolo-switch-1280.png`})
  await run.screenshot({path:`${shots}/factory-run-settings-1280.png`})
  // One stage asks while the rest of the run is on YOLO.
  await detail.locator('ol button').nth(1).click()
  const stage=page.locator('.inline-panel')
  // A stage that follows the run shows the run's mode as chosen, once, and says where it comes from.
  await expect(stage.getByRole('button',{name:'YOLO',exact:true})).toHaveAttribute('aria-pressed','true')
  await expect(stage).toContainText('Same as the run (YOLO).');await expect(stage.getByRole('button',{name:/^Follow the run/})).toHaveCount(0)
  await stage.getByRole('button',{name:'Ask me',exact:true}).click()
  await expect.poll(()=>y.box.modes).toEqual([{revision:7,mode:'ask'}])
  await expect(detail.locator('ol .mode')).toHaveCount(y.outcome.sessions[0].stages.length-1)
  await expect(run).toContainText('1 stage has its own mode')
  await expect(stage).toContainText('Set for this stage only.');await expect(stage.getByRole('button',{name:'Follow the run (YOLO)',exact:true})).toBeVisible()
  await stage.getByText('Set for this stage only.').scrollIntoViewIfNeeded()
  await page.screenshot({path:`${shots}/factory-stage-mode-own-1280.png`})
  // Back to what the run already is: it follows the run again, with nothing more to confirm.
  await stage.getByRole('button',{name:'YOLO',exact:true}).click()
  await expect.poll(()=>y.box.modes.at(-1)).toEqual({revision:8,mode:''})
  await expect(stage.getByRole('button',{name:'YOLO',exact:true})).toHaveAttribute('aria-pressed','true')
  // Ask me takes back the approvals and the merge YOLO allowed, in one press; who decides stays as it is.
  await pick('Approvals','Ask me').click()
  await expect.poll(()=>y.box.yolo.at(-1)).toEqual({revision:9,on:false})
  await expect(pick('Approvals','Ask me')).toBeChecked();await expect(pick('Merge','Wait for me')).toBeChecked()
  await expect(pick('When a stage stops','Gaffer decides')).toBeChecked();expect(y.box.automation.length).toBe(1)
  await pick('When a stage stops','I decide').click()
  await expect.poll(()=>y.box.automation.at(-1)).toEqual({revision:10,on:false})
  await expect(pick('When a stage stops','I decide')).toBeChecked();expect(y.box.yolo.length).toBe(2)
  // On a run that asks, one stage goes on YOLO once that is confirmed.
  await stage.getByRole('button',{name:'YOLO',exact:true}).click()
  expect(y.box.modes.length).toBe(2)
  await stage.getByRole('button',{name:'Put this stage on YOLO',exact:true}).click()
  await expect.poll(()=>y.box.modes.at(-1)).toEqual({revision:11,mode:'yolo',confirmed:true})
  await expect(stage.getByRole('button',{name:'YOLO',exact:true})).toHaveAttribute('aria-pressed','true')
  await expect(stage.getByRole('button',{name:'YOLO',exact:true})).toBeEnabled()
  await page.screenshot({path:`${shots}/factory-stage-mode-1280.png`})
  // A merge that happens by itself does not ask, though the run does, so Ask me on it is a choice that is kept as such.
  await stage.getByRole('button',{name:'Close',exact:true}).click()
  y.outcome.sessions[0].autoMerge=true;await page.reload()
  await detail.locator('ol button').nth(2).click()
  const ask=stage.getByRole('button',{name:'Ask me',exact:true})
  await expect(ask).toHaveAttribute('aria-pressed','false');await expect(stage).toContainText('It merges by itself when green.')
  await stage.getByRole('button',{name:'YOLO',exact:true}).click()
  await stage.getByRole('button',{name:'Put this stage on YOLO',exact:true}).click()
  await expect.poll(()=>y.box.modes.at(-1)).toEqual({revision:12,mode:'yolo',confirmed:true})
  await ask.click()
  await expect.poll(()=>y.box.modes.at(-1)).toEqual({revision:13,mode:'ask'})
  await expect(ask).toHaveAttribute('aria-pressed','true');await expect(run).toContainText('merge')
 }finally{await yw.context.close()}
 // On a dark phone the three choices follow what waits for the person, fit the screen and are big enough to press.
 const phone=fixture(),pw=await openWorkspace(browser,{width:390,height:844,theme:'dark',touch:true,routes:phone.routes})
 await pw.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
 try{
  const page=pw.page
  await page.goto(`${base}/factory`)
  await page.locator(`#pipeline-${oid}-a`).getByRole('button',{name:/^Details/}).click()
  const run=page.getByRole('group',{name:'How this run works',exact:true}),waits=page.getByRole('region',{name:'What is waiting',exact:true})
  await expect(run).toHaveCount(1)
  expect((await waits.boundingBox()).y).toBeLessThan((await run.boundingBox()).y)
  for(const label of await run.locator('label').all())expect((await label.boundingBox()).height).toBeGreaterThanOrEqual(44)
  // Where the account does not allow YOLO it cannot be chosen, and the reason is there.
  await expect(run.getByRole('radio',{name:'YOLO',exact:true})).toBeDisabled()
  await expect(run).toContainText('An owner or admin can allow YOLO for this account in Settings.')
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
  await run.screenshot({path:`${shots}/factory-run-settings-390-dark.png`})
  // No width squeezes a choice off the page: the three share a row where they fit and take another where they do not.
  for(const width of [320,360,600,834,1024]){
   await page.setViewportSize({width,height:844})
   expect(await run.evaluate(el=>[...el.querySelectorAll('[role=radiogroup]')].every(group=>group.getBoundingClientRect().right<=el.getBoundingClientRect().right+1)),`${width} px`).toBe(true)
  }
 }finally{await pw.context.close()}
 // The Factory list itself carries the switch, so an outcome is put on YOLO without opening its pipeline: the same
 // confirmation leads, and it switches back off in one more click. Checked on desktop and a dark phone.
 for(const [width,theme] of [[1280,'light'],[390,'dark']]){
  const list=fixture()
  list.routes['/api/v2/settings/yolo']={allowed:true}
  const listW=await openWorkspace(browser,{width,height:width<500?844:900,theme,touch:width<1000,routes:list.routes})
  await listW.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
  try{
   const page=listW.page
   await page.goto(`${base}/factory`)
   const item=page.locator('.item.compact, .item.card',{hasText:'Export API'})
   await expect(item).toContainText('Run mode: Ask me')
   await item.getByRole('button',{name:'Switch run to YOLO…',exact:true}).click()
   const dialog=page.getByRole('dialog',{name:'Put this whole run on YOLO?',exact:true})
   await expect(dialog).toContainText('act without asking you')
   expect(list.box.yolo).toEqual([])
   await dialog.getByRole('button',{name:'Switch to YOLO',exact:true}).click()
   await expect.poll(()=>list.box.yolo).toEqual([{revision:5,on:true,confirmed:true,merge:true}])
   await expect.poll(()=>list.box.automation).toEqual([{revision:6,on:true}])
   await expect(item).toContainText('Run mode: YOLO')
   await item.getByRole('button',{name:'Make it ask me, for the whole run',exact:true}).click()
   await expect.poll(()=>list.box.yolo.at(-1)).toEqual({revision:7,on:false})
   await expect(item).toContainText('Run mode: Ask me')
   // Agents on YOLO while the person decides: the list offers both ways out of it, not only more YOLO.
   list.outcome.yolo=true;list.outcome.revision++
   await page.reload()
   await expect(item).toContainText('Run mode: Partly YOLO')
   await expect(item.getByRole('button',{name:'Switch run to YOLO…',exact:true})).toBeVisible()
   await item.getByRole('button',{name:'Make it ask me, for the whole run',exact:true}).click()
   await expect.poll(()=>list.box.yolo.at(-1)).toEqual({revision:10,on:false})
   await expect(item).toContainText('Run mode: Ask me')
   expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
   await page.screenshot({path:`${shots}/factory-yolo-list-switch-${width}-${theme}.png`})
  }finally{await listW.context.close()}
 }
 // Without the account's Allow YOLO setting the list's switch explains why it cannot be used instead of disappearing.
 const refused=fixture()
 const rw=await openWorkspace(browser,{width:1280,height:900,routes:refused.routes})
 await rw.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
 try{
  const page=rw.page
  await page.goto(`${base}/factory`)
  const item=page.locator('.item.compact, .item.card',{hasText:'Export API'})
  await expect(item).toContainText('Run mode: Ask me')
  await expect(item).toContainText('An owner or admin can allow YOLO for this account in Settings.')
  await expect(item.getByRole('button',{name:'Switch run to YOLO…',exact:true})).toHaveCount(0)
 }finally{await rw.context.close()}
 // A long recommendation on a phone must not bury the decision's own choices under the fixed-height workspace: the
 // block keeps a bounded height and scrolls itself, so the last choice can be brought into view and pressed.
 const long=fixture()
 long.goal.advice={choice:'tell',why:'The plan leaves one thing open: the persisted image cap is not settled, and changing it alters validation and tests. '.repeat(3),text:'Two things, plan stage only, no code changes. '.repeat(40)}
 const lw=await openWorkspace(browser,{width:390,height:700,touch:true,sessionFocus:false,routes:long.routes})
 await lw.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
 try{
  await lw.page.goto(`${base}/sessions?agent=a1&session=${sid}`)
  const block=lw.page.locator('.session-screen .below-head')
  await expect(block).toHaveCSS('overflow-y','auto')
  const last=lw.page.getByRole('region',{name:'Decision for Export API',exact:true}).getByRole('button').last()
  await last.scrollIntoViewIfNeeded()
  await expect(last).toBeInViewport()
  await lw.page.screenshot({path:`${shots}/factory-decision-long-390.png`})
  await last.click()
  await expect(lw.page.getByRole('dialog',{name:'Run “Export API” again in a new session?',exact:true})).toBeVisible()
 }finally{await lw.context.close()}
 // A tablet-wide session with a long instruction and a queued message. The decision keeps to its share of the height
 // and scrolls itself, the instruction starts short, and the composer stays on screen instead of below it.
 for(const [width,height,theme] of [[714,1023,'dark'],[390,844,'light'],[1280,900,'light']]){
  const tall=fixture()
  tall.goal.advice={choice:'tell',why:'The stage cannot progress without a plan.',text:'Read how the tab strip is rendered, then give the plan. '.repeat(20)}
  tall.routes[`/api/v2/terminal/sessions/${sid}/chat/queue`]={queue:[{id:'q1',text:'Please start the plan stage now.\n'.repeat(12),images:[],state:'queued',intent:'wait',note:'',revision:1,origin:'companion'}]}
  const tw=await openWorkspace(browser,{width,height,theme,touch:width<1000,sessionFocus:false,routes:tall.routes})
  await tw.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
  try{
   const page=tw.page
   await page.goto(`${base}/sessions?agent=a1&session=${sid}`)
   const decision=page.getByRole('region',{name:'Decision for Export API',exact:true})
   await expect(decision).toBeVisible()
   await expect(page.getByRole('region',{name:'Queued messages',exact:true})).toBeVisible()
   await expect(page.locator('textarea.composer-input')).toBeInViewport({ratio:1})
   expect(await page.evaluate(()=>document.documentElement.scrollWidth<=document.documentElement.clientWidth)).toBe(true)
   await page.screenshot({path:`${shots}/factory-decision-tall-${width}-${theme}.png`})
   // The instruction Gaffer would give starts at three lines and opens in place.
   const said=decision.locator('.advice .text'),more=decision.getByRole('button',{name:'Read all of it',exact:true})
   await expect(more).toHaveAttribute('aria-expanded','false')
   const short=(await said.boundingBox()).height
   await more.focus();await page.keyboard.press('Enter')
   await expect(decision.getByRole('button',{name:'Show less',exact:true})).toHaveAttribute('aria-expanded','true')
   expect((await said.boundingBox()).height).toBeGreaterThan(short)
   await expect(page.locator('textarea.composer-input')).toBeInViewport({ratio:1})
   // Running the stage again ends this session, so it asks first and says what it does. Cancel sends nothing.
   const again=decision.getByRole('button',{name:'Restart stage…',exact:true})
   await again.scrollIntoViewIfNeeded();await again.click()
   const ask=page.getByRole('dialog',{name:'Run “Export API” again in a new session?',exact:true})
   await expect(ask).toContainText('This ends the session doing this stage now and starts the stage again in a new one, in the same folder and branch.')
   await ask.getByRole('button',{name:'Cancel',exact:true}).click();await expect(ask).toHaveCount(0);expect(tall.box.backup).toEqual([])
   await again.click();await ask.getByRole('button',{name:'Run again',exact:true}).click()
   await expect.poll(()=>tall.box.backup).toEqual([{revision:5,endSession:sid}])
   await expect(page.getByRole('status').filter({hasText:'again'})).toHaveText('Running “Export API” again in a new session. The old one is ending.')
   await expect(decision).toHaveCount(0)
   expect(tw.state.unexpected).toEqual([])
  }finally{await tw.context.close()}
 }
 console.log('factory decision beside a full conversation: ok')
 console.log('factory yolo switch: ok')
 console.log('factory decision in a session: ok')
}finally{await browser.close()}

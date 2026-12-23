import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { openWorkspace } from './helpers/workspace.mjs'

const base=process.env.REET_UI_URL||'http://127.0.0.1:4173'
const captures=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-gaffer-chat'
await mkdir(captures,{recursive:true})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const now=Date.now(), pid='a'.repeat(32), otherPid='b'.repeat(32)
const provider=(id,name,model,isDefault=false)=>({id,revision:1,name,kind:'openai_compatible',baseUrl:'https://example.test/v1',model,reasoningEffort:'',enabled:true,isDefault,localOnly:false,allowStatus:false,allowSessions:false,allowCode:false,hasKey:true,createdAt:now,updatedAt:now})
const providers=[provider(pid,'My OpenCode','glm-5',true),provider(otherPid,'Workshop Ollama','qwen3:14b')]
const session=(id,title,structured=true)=>({id,agentId:'a1',title,structured,model:'worker-model',tool:'opencode',state:'running',createdAt:now-60000,updatedAt:now,exitCode:null,dir:'/work'})
const sessions=[session('session-gaffer-alpha','First session'),session('session-gaffer-bravo','Second session'),session('session-gaffer-plain','Plain terminal',false)]
const caps={protocolVersion:1,os:'linux',osUser:'test',terminalEnabled:true,terminalControl:true,readiness:'ready',acp:true,acpHistory:true,acpLiveControls:true,acpStartOptions:true}
const machine={agentId:'a1',host:'Workshop',ready:true,serverEnabled:true,capabilities:caps}
function fixture({seed=false,noProviders=false}={}){
 const box={conversations:new Map(),posts:[],creates:[],patches:[],deletes:[],cancel:[],models:[],providerReads:0,failModels:false,failSend:false,dropAck:false,lateScope:null,releaseScope:null,toolAnswers:[],closedTools:new Set()}
 let next=1
 function create(scope='',providerId=pid,model=''){
  const view={conversation:{id:(next++).toString(16).padStart(32,'0'),sessionId:scope,providerId,model,revision:1,createdAt:now,updatedAt:now},turns:[]};box.conversations.set(scope,view);return view
 }
 function find(id){return [...box.conversations.values()].find(v=>v.conversation.id===id)}
 const settings={providers:noProviders?[]:providers,presets:[],available:true,canUseLocal:true,maxProviders:12}
 const routes={
  '/api/v2/gaffer/providers':()=>{box.providerReads++;return settings},
  '/api/v2/gaffer/providers/models':request=>{box.models.push(request.postDataJSON());return box.failModels?{status:502,json:{error:'Model discovery is unavailable.'}}:{models:['model-beta','model-gamma']}},
  '/api/v2/gaffer/conversations':async request=>{
   if(request.method()==='POST'){const input=request.postDataJSON();box.creates.push(input);return box.conversations.get(input.sessionId)||create(input.sessionId,input.providerId,input.model)}
   if(new URL(request.url()).searchParams.get('all')==='true')return {conversations:[...box.conversations.values()].map(v=>v.conversation)}
   const scope=new URL(request.url()).searchParams.get('sessionId')||''
   if(scope===box.lateScope)await new Promise(resolve=>{box.releaseScope=resolve})
   return box.conversations.get(scope)||{status:404,json:{error:'Conversation unavailable'}}
  },
  '/api/v2/terminal/status':{configured:true,available:true,reason:''},
  '/api/v2/terminal/sessions':{sessions},
  '/api/v2/terminal/machines':{machines:[machine]},
  '/api/v2/machines/health':{serverNow:now,machines:[{...machine,state:'connected',connection:{connected:true,reportFresh:true,contactAt:now,reportAt:now,missedProbes:0,reconnects:0,path:'direct'}}]},
  '/api/v2/yolo':{allowed:false},
  '/api/v2/projects':{projects:[]},
 }
 for(const s of sessions){
  routes[`/api/v2/terminal/sessions/${s.id}/seen`]={}
  routes[`/api/v2/terminal/sessions/${s.id}/skills`]={skills:[],machineSeen:now,host:'Workshop'}
  routes[`/api/v2/terminal/sessions/${s.id}/chat/controls`]={controls:{working:false,waiting:false,compacting:false,model:'worker-model',options:[]}}
  routes[`/api/v2/terminal/sessions/${s.id}/chat/queue`]={queue:[]}
  routes[`/api/v2/gaffer/terminal/sessions/${s.id}/permission`]=request=>request.method()==='PUT'?{sessionId:s.id,mode:request.postDataJSON().mode,revision:1,updatedAt:now}:{sessionId:s.id,mode:'read',revision:0}
 }
 if(seed){const view=create();view.conversation.revision=3;view.turns.push({id:'c'.repeat(32),conversationId:view.conversation.id,requestRevision:1,prompt:'Help me pressure-test the plan before I start.',answer:'Reet, let’s give it a proper look.\n\nStart with the smallest change you can verify. What result would tell you it worked, and which assumption needs testing first?',state:'completed',providerId:pid,providerName:'My OpenCode',model:'glm-5',inputTokens:82,outputTokens:54,usageReported:true,cut:false,startedAt:now-12000,updatedAt:now,finishedAt:now})}
 return {box,routes,create,find,settings}
}
async function open(options={}){
 const f=fixture(options),w=await openWorkspace(browser,{width:options.width||1440,height:options.height||1000,theme:options.theme||'light',touch:options.touch??(options.width||1440)<=800,routes:f.routes,status:options.status})
 await w.page.route('**/api/v2/gaffer/conversations/**',async route=>{
  const path=new URL(route.request().url()).pathname, parts=path.split('/'),id=parts[5],view=f.find(id),r=route.request()
  if(!view)return route.fulfill({status:404,json:{error:'Conversation unavailable'}})
  if(parts[6]==='turns'&&parts.length===7){
   const input=r.postDataJSON();f.box.posts.push({...input,conversation:id})
   if(f.box.failSend){f.box.failSend=false;return route.abort('failed')}
   let turn=view.turns.find(t=>t.id===input.id)
   if(!turn){turn={id:input.id,conversationId:id,requestRevision:input.revision,prompt:input.text,answer:'',state:'running',providerId:view.conversation.providerId,providerName:providers.find(p=>p.id===view.conversation.providerId).name,model:view.conversation.model||providers.find(p=>p.id===view.conversation.providerId).model,inputTokens:0,outputTokens:0,usageReported:false,cut:false,startedAt:now,updatedAt:now,finishedAt:0};view.turns.push(turn);view.conversation.revision++}
   if(f.box.dropAck){const code=f.box.dropAck;f.box.dropAck=false;return code===503?route.fulfill({status:503,json:{error:'Gateway service unavailable'}}):route.abort('failed')}
   return route.fulfill({status:202,json:turn})
  }
  if(parts[8]==='tools'){
   const input=r.postDataJSON(),turn=view.turns.find(t=>t.id===parts[7]),tool=turn?.tools?.find(t=>t.id===parts[9])
   f.box.toolAnswers.push({...input,conversation:id,turn:parts[7],tool:parts[9]})
   if(!tool||tool.state!=='pending'||f.box.closedTools.has(tool.id))return route.fulfill({status:409,json:{error:'That request is not waiting for an answer any more.'}})
   if(!input.approve){tool.state='declined';return route.fulfill({json:turn})}
   tool.state='ran';tool.result='The command was typed into the terminal.';return route.fulfill({json:turn})
  }
  if(parts[8]==='cancel'){f.box.cancel.push(parts[7]);return route.fulfill({json:{requested:true}})}
  if(parts[6]==='goal'&&r.method()==='GET')return route.fulfill({json:{goal:null,pins:{providerId:view.conversation.providerId,providerRevision:1,model:view.conversation.model,contextRevision:1,workerRevision:1},allowed:true,setupAllowed:true,providerName:providers.find(p=>p.id===view.conversation.providerId)?.name,conversationRevision:view.conversation.revision}})
  if(r.method()==='PATCH'){const input=r.postDataJSON();f.box.patches.push(input);view.conversation={...view.conversation,providerId:input.providerId,model:input.model,effort:input.effort,revision:view.conversation.revision+1};return route.fulfill({json:view})}
  if(r.method()==='DELETE'){f.box.deletes.push(id);f.box.conversations.delete(view.conversation.sessionId);return route.fulfill({json:{removed:true}})}
  return route.fulfill({json:view})
 })
 if(!options.native)await w.page.addInitScript(()=>{
  class Stream {
   constructor(url){this.url=String(url);this.listeners={};this.closed=false;(window.__gafferStreams??=[]).push(this);if(this.url.includes('/gaffer/'))window.__gafferStream=this;else setTimeout(()=>{this.emit('reset',{truncated:false});this.emit('chat',{seq:1,kind:'agent',messageId:'worker',text:'PRIVATE WORKER TRANSCRIPT'});this.emit('chat',{seq:2,kind:'status',state:'idle'})},0)}
   addEventListener(type,callback){(this.listeners[type]??=[]).push(callback)}
   emit(type,data){if(!this.closed)for(const callback of this.listeners[type]??[])callback({data:JSON.stringify(data)})}
   close(){this.closed=true}
  }
  window.EventSource=Stream
 })
 return {...w,...f}
}
const panel=page=>page.getByRole('dialog',{name:'Gaffer',exact:true})
const modelDialog=page=>page.getByRole('dialog',{name:'Gaffer model',exact:true})
async function chooseConversation(w,mode){await panel(w.page).getByRole('button',{name:'Conversation history',exact:true}).click();const history=w.page.getByRole('dialog',{name:'Conversation history',exact:true});await history.getByRole('button',{name:mode==='general'?'General Gaffer chat':'This session',exact:false}).first().click();await expect(history).toHaveCount(0)}
async function show(w,path='/'){
 await w.page.goto(base+path);await w.page.getByRole('button',{name:'Ask Gaffer',exact:true}).click();await expect(panel(w.page)).toBeVisible();await expect(panel(w.page).getByText('Finding our place…')).toHaveCount(0)
}
async function finish(w,state='completed',answer='Reet, here’s a thought worth checking.'){
 const view=[...w.box.conversations.values()].find(v=>v.turns.some(t=>t.state==='running'))
 const turn=view.turns.find(t=>t.state==='running');Object.assign(turn,{state,answer,updatedAt:now+1000,finishedAt:now+1000,error:state==='cancelled'?'You cancelled this Gaffer answer.':undefined});view.conversation.revision++
 await w.page.evaluate(t=>window.__gafferStream.emit('turn',t),turn)
 await expect(panel(w.page).getByText(answer,{exact:true})).toBeVisible()
}
try{
 const w=await open();await w.page.goto(base+'/')
 expect(w.box.posts).toHaveLength(0);expect(w.box.creates).toHaveLength(0);expect(w.box.providerReads).toBe(0)
 await w.page.getByRole('button',{name:'Ask Gaffer',exact:true}).click()
 await expect(panel(w.page).getByRole('heading',{name:'Ey up. I’m Gaffer.'})).toBeVisible()
 // A desktop companion stays modeless so the workspace can still be used.
 expect(await w.page.evaluate(()=>document.querySelector('.gaffer-chat').matches(':modal'))).toBe(false)
 const box=panel(w.page).getByLabel('Message Gaffer')
 // Enter on an empty box does nothing and never leaves a new line behind.
 await box.fill('');await box.press('Enter')
 expect(await box.inputValue()).toBe('');expect(w.box.posts).toHaveLength(0);expect(w.box.creates).toHaveLength(0)
 // Shift+Enter adds a line without sending.
 await box.fill('Think this through');await box.press('Shift+Enter');await box.type('with me')
 expect(await box.inputValue()).toBe('Think this through\nwith me');expect(w.box.posts).toHaveLength(0)
 // Enter sends the message and clears the box.
 await box.press('Enter')
 await expect(panel(w.page).getByRole('button',{name:'Cancel answer',exact:true})).toBeVisible()
 expect(await box.inputValue()).toBe('')
 expect(w.box.posts).toHaveLength(1)
 await panel(w.page).getByRole('button',{name:'Close Gaffer',exact:true}).click()
 expect(w.box.cancel).toHaveLength(0)
 await w.page.getByRole('button',{name:'Ask Gaffer',exact:true}).click()
 await expect(panel(w.page).getByRole('button',{name:'Cancel answer',exact:true})).toBeVisible();expect(w.box.posts).toHaveLength(1)
 await finish(w)
 await expect(panel(w.page).getByRole('button',{name:'Send message',exact:true})).toBeDisabled()
 await panel(w.page).getByRole('button',{name:'Model',exact:true}).click()
 await modelDialog(w.page).getByLabel('Gaffer provider',{exact:true}).selectOption(otherPid)
 await modelDialog(w.page).getByRole('button',{name:'Cancel',exact:true}).click()
 await expect(panel(w.page).getByRole('button',{name:'Model',exact:true})).toHaveAttribute('title','Gaffer: My OpenCode · glm-5')
 await panel(w.page).getByRole('button',{name:'Model',exact:true}).click()
 await modelDialog(w.page).getByLabel('Gaffer provider',{exact:true}).selectOption(otherPid)
 await expect(modelDialog(w.page).getByLabel('Gaffer model',{exact:true}).getByRole('option',{name:'model-beta',exact:true})).toHaveCount(1)
 await modelDialog(w.page).getByLabel('Gaffer model',{exact:true}).selectOption('__manual__')
 await modelDialog(w.page).getByLabel('Exact Gaffer model',{exact:true}).fill('   ')
 await expect(modelDialog(w.page).getByRole('button',{name:'Apply choice',exact:true})).toBeDisabled()
 await modelDialog(w.page).getByLabel('Gaffer model',{exact:true}).selectOption('model-beta')
 await modelDialog(w.page).getByLabel('Reasoning effort',{exact:true}).selectOption('medium')
 await modelDialog(w.page).getByRole('button',{name:'Apply choice',exact:true}).click()
 await expect(panel(w.page).getByText('Choice of brains saved.',{exact:true})).toBeVisible()
 expect(w.box.patches[0].model).toBe('model-beta');expect(w.box.patches[0].effort).toBe('medium');expect(w.box.models[0].id).toBe(pid);expect(w.box.models.at(-1).id).toBe(otherPid)
 await panel(w.page).getByLabel('Message Gaffer').fill('Another question')
 await panel(w.page).getByRole('button',{name:'Send message',exact:true}).click()
 await panel(w.page).getByRole('button',{name:'Cancel answer',exact:true}).click()
 await expect.poll(()=>w.box.cancel.length).toBe(1);await finish(w,'cancelled','A partial thought before cancellation.')
 await panel(w.page).getByRole('button',{name:'Chat options',exact:true}).click()
 await w.page.getByRole('dialog',{name:'Chat options',exact:true}).getByRole('button',{name:'Remove conversation',exact:true}).click()
 await w.page.getByRole('button',{name:'Remove conversation',exact:true}).last().click()
 await expect(panel(w.page).getByText('Conversation removed. Fresh brew, fresh start.')).toBeVisible()
 expect(w.errors).toEqual([]);await w.context.close()

 const uncertain=await open();uncertain.box.failSend=true;await show(uncertain)
 await panel(uncertain.page).getByLabel('Message Gaffer').fill('Private draft stays in memory')
 await panel(uncertain.page).getByRole('button',{name:'Send message',exact:true}).click()
 await expect(panel(uncertain.page).getByText('Message delivery is unconfirmed.')).toBeVisible()
 await expect(panel(uncertain.page).getByLabel('Message Gaffer')).toHaveValue('Private draft stays in memory')
 const stored=await uncertain.page.evaluate(()=>Object.entries(sessionStorage).filter(([k])=>k.startsWith('reet-gaffer-pending:')).map(([,v])=>v))
 expect(stored.join('')).not.toContain('Private draft')
 await panel(uncertain.page).getByLabel('Message Gaffer').fill('A second question to keep')
 await panel(uncertain.page).getByRole('button',{name:'Send same message safely'}).click()
 await expect(panel(uncertain.page).getByRole('button',{name:'Cancel answer',exact:true})).toBeVisible()
 expect(uncertain.box.posts).toHaveLength(2);expect(uncertain.box.posts[1].id).toBe(uncertain.box.posts[0].id)
 expect(uncertain.box.posts[1].text).toBe('Private draft stays in memory')
 await expect(panel(uncertain.page).getByLabel('Message Gaffer')).toHaveValue('A second question to keep')
 await finish(uncertain);expect(uncertain.errors).toEqual([]);await uncertain.context.close()

 const lost=await open();lost.box.dropAck=503;await show(lost)
 await panel(lost.page).getByLabel('Message Gaffer').fill('Already accepted by the controller')
 await panel(lost.page).getByRole('button',{name:'Send message',exact:true}).click()
 await expect(panel(lost.page).getByText('Message delivery is unconfirmed.')).toBeVisible()
 await lost.page.reload();await lost.page.getByRole('button',{name:'Ask Gaffer',exact:true}).click()
 await expect(panel(lost.page).getByRole('button',{name:'Cancel answer',exact:true})).toBeVisible()
 await expect(panel(lost.page).getByText('Message delivery is unconfirmed.')).toHaveCount(0)
 expect(lost.box.posts).toHaveLength(1);await finish(lost);expect(lost.errors).toEqual([]);await lost.context.close()

 const scoped=await open();scoped.create(sessions[0].id);scoped.create(sessions[1].id)
 await show(scoped,`/sessions?agent=a1&session=${sessions[0].id}`)
 await expect(panel(scoped.page).locator('.scope-title')).toHaveText('First session')
 await panel(scoped.page).getByRole('button',{name:'Chat options',exact:true}).click()
 await expect(scoped.page.getByRole('dialog',{name:'Chat options',exact:true}).getByText('Working agent: OpenCode · worker-model',{exact:true})).toBeVisible()
 await scoped.page.keyboard.press('Escape')
 await panel(scoped.page).getByLabel('Message Gaffer').fill('Draft for the first session')
 await chooseConversation(scoped,'general')
 await expect(panel(scoped.page).getByLabel('Message Gaffer')).toHaveValue('')
 await panel(scoped.page).getByLabel('Message Gaffer').fill('General draft')
 await chooseConversation(scoped,'session')
 await expect(panel(scoped.page).getByLabel('Message Gaffer')).toHaveValue('Draft for the first session')
 // The reported bug: a general-chat choice on session A must not leave the chat general on session B.
 await chooseConversation(scoped,'general')
 await panel(scoped.page).getByRole('button',{name:'Close Gaffer',exact:true}).click()
 await scoped.page.getByRole('button',{name:'Ask Gaffer',exact:true}).click()
 await expect(panel(scoped.page).locator('.scope-title')).toContainText('General chat')
 await scoped.page.getByRole('button',{name:/^Second session on/}).click()
 await expect(panel(scoped.page).locator('.scope-title')).toHaveText('Second session')
 await panel(scoped.page).getByRole('button',{name:'Chat options',exact:true}).click()
 await scoped.page.getByRole('dialog',{name:'Chat options',exact:true}).getByRole('button',{name:'Look after this session',exact:true}).click()
 await expect(scoped.page.getByRole('dialog',{name:'Look after this session',exact:true})).toBeVisible()
 await scoped.page.keyboard.press('Escape')
 await scoped.page.getByRole('button',{name:/^First session on/}).click()
 await expect(panel(scoped.page).locator('.scope-title')).toContainText('General chat')
 await chooseConversation(scoped,'session')
 await expect(panel(scoped.page)).not.toContainText('PRIVATE WORKER TRANSCRIPT')
 // A late response from session A must not replace session B, even while the panel stays open.
 scoped.box.lateScope=sessions[0].id
 await chooseConversation(scoped,'general')
 await chooseConversation(scoped,'session')
 await expect.poll(()=>typeof scoped.box.releaseScope).toBe('function')
 await scoped.page.getByRole('button',{name:/^Second session on/}).click()
 await expect(panel(scoped.page).locator('.scope-title')).toHaveText('Second session')
 await expect(panel(scoped.page).getByLabel('Message Gaffer')).toHaveValue('')
 await panel(scoped.page).getByLabel('Message Gaffer').fill('Second session draft')
 scoped.box.releaseScope();scoped.box.lateScope=null
 await expect(panel(scoped.page).getByLabel('Message Gaffer')).toHaveValue('Second session draft')
 await scoped.page.getByRole('button',{name:/^First session on/}).click()
 await expect(panel(scoped.page).locator('.scope-title')).toHaveText('First session')
 await expect(panel(scoped.page).getByLabel('Message Gaffer')).toHaveValue('Draft for the first session')
 await panel(scoped.page).getByRole('button',{name:'Conversation history',exact:true}).click()
 await scoped.page.getByRole('dialog',{name:'Conversation history',exact:true}).getByRole('link',{name:'Second session',exact:true}).click()
 await expect(panel(scoped.page).locator('.scope-title')).toHaveText('Second session')
 await expect(panel(scoped.page).getByLabel('Message Gaffer')).toHaveValue('Second session draft')
 await panel(scoped.page).getByRole('button',{name:'Close Gaffer',exact:true}).click()
 // A plain terminal has its own Gaffer chat, with a per-session command permission and the exact command on a card.
 const plain=scoped.create(sessions[2].id)
 const turnId='e'.repeat(32), commands=['git status --short','npm test','git push origin main'].map((command,n)=>({id:String(n+1).repeat(32),name:'reet_terminal_run',args:JSON.stringify({kind:'command',sessionId:sessions[2].id,command}),mode:'ask',state:'pending',at:now,terminalAction:{kind:'command',sessionId:sessions[2].id,command},grantRevision:1}))
 plain.turns.push({id:turnId,conversationId:plain.conversation.id,requestRevision:1,prompt:'Check the tree, run the tests, then push.',answer:'I have asked to run three commands.',state:'completed',providerId:pid,providerName:'My OpenCode',model:'glm-5',inputTokens:1,outputTokens:1,usageReported:true,cut:false,startedAt:now-1000,updatedAt:now,finishedAt:now,tools:commands})
 await scoped.page.goto(`${base}/sessions?agent=a1&session=${sessions[2].id}`)
 await scoped.page.getByRole('button',{name:'Ask Gaffer',exact:true}).click()
 const terminal=panel(scoped.page),permission=terminal.getByLabel('Terminal command permission')
 await expect(permission).toHaveValue('read')
 await expect(terminal.getByRole('button',{name:'Context',exact:true})).toHaveCount(0)
 await expect(permission.locator('option')).toHaveText(['Off','Ask first','Allow'])
 await permission.selectOption('propose');await expect(permission).toHaveValue('propose')
 await permission.selectOption('update');await expect(permission).toHaveValue('update')
 await expect(terminal.getByText('git status --short',{exact:true})).toBeVisible()
 await expect(terminal.getByText('npm test',{exact:true})).toBeVisible()
 await terminal.getByRole('button',{name:'Decline',exact:true}).first().click()
 await expect(terminal.getByText('You declined',{exact:true})).toBeVisible()
 // Each pending card keeps its own tick: one card's box never approves another card for the session.
 const cards=terminal.locator('.tool-call.pending'),sessionBox=i=>cards.nth(i).getByRole('checkbox',{name:'Allow commands in this session from now on'})
 const nextCard=cards.first()
 await sessionBox(1).check()
 await expect(sessionBox(0)).not.toBeChecked()
 await sessionBox(1).uncheck()
 await sessionBox(0).check()
 await expect(sessionBox(1)).not.toBeChecked()
 await nextCard.getByRole('button',{name:'Approve',exact:true}).click()
 await expect(terminal.locator('.tool-call').nth(1)).toContainText('Gaffer used')
 expect(scoped.box.toolAnswers.map(a=>({approve:a.approve,forSession:a.forSession}))).toEqual([{approve:false,forSession:false},{approve:true,forSession:true}])
 expect(scoped.box.toolAnswers.map(a=>a.tool)).toEqual([commands[0].id,commands[1].id])
 scoped.box.closedTools.add(commands[2].id)
 await terminal.getByRole('button',{name:'Approve',exact:true}).first().click()
 await expect(terminal.getByText('That request is not waiting for an answer any more.',{exact:true})).toBeVisible()
 expect(scoped.errors).toEqual([]);await scoped.context.close()

 // Stop on the follow bar is answered after the person has moved to another chat: the goal is stopped, and nothing of
 // the answer lands in the chat now showing.
 const moved=await open(),followed=moved.create(sessions[0].id);moved.create('')
 followed.goal={id:'d'.repeat(32),conversationId:followed.conversation.id,sessionId:sessions[0].id,revision:1,text:'Keep the build green.',state:'active',note:'',maxReviews:12,usedReviews:0,createdAt:now,updatedAt:now,expiresAt:now+86400000,nextAt:now,lastSeq:-1,inputTokens:0,outputTokens:0,usageReported:true,providerId:pid,providerRevision:1,model:'glm-5',contextRevision:1,workerRevision:1}
 let answerStop
 await moved.page.route(`**/api/v2/gaffer/conversations/${followed.conversation.id}/goal/control`,async route=>{
  await new Promise(resolve=>{answerStop=resolve})
  followed.goal={...followed.goal,state:'stopped',revision:2};await route.fulfill({json:{goal:followed.goal}})
 })
 await show(moved,`/sessions?agent=a1&session=${sessions[0].id}`)
 await panel(moved.page).locator('.follow-bar').getByRole('button',{name:'Stop',exact:true}).click()
 await expect.poll(()=>typeof answerStop).toBe('function')
 await chooseConversation(moved,'general')
 await expect(panel(moved.page).getByRole('heading',{name:'Ey up. I’m Gaffer.'})).toBeVisible()
 await moved.page.evaluate(()=>window.addEventListener('reet:gaffer-goals-changed',()=>{window.__goalsTold=true},{once:true}))
 answerStop()
 await expect.poll(()=>moved.page.evaluate(()=>window.__goalsTold===true)).toBe(true)
 await expect(panel(moved.page).getByText('Stopped following this session. The working agent keeps running.',{exact:true})).toHaveCount(0)
 expect(moved.errors).toEqual([]);await moved.context.close()

 const history=await open({seed:true});history.create('archived-session-buddy');await show(history)
 await panel(history.page).getByRole('button',{name:'Conversation history',exact:true}).click()
 const saved=history.page.getByRole('dialog',{name:'Conversation history',exact:true})
 await expect(saved.getByText('Session companion · on-buddy',{exact:true})).toBeVisible()
 await saved.getByRole('button',{name:'Remove session on-buddy chat',exact:true}).click()
 await history.page.getByRole('button',{name:'Remove saved chat',exact:true}).click()
 await expect(saved.getByText('Session companion · on-buddy',{exact:true})).toHaveCount(0)
 await saved.getByRole('button',{name:'Close history',exact:true}).click()
 expect(history.box.deletes).toHaveLength(1)
 history.create(sessions[1].id)
 await panel(history.page).getByRole('button',{name:'Conversation history',exact:true}).click()
 await history.page.getByRole('dialog',{name:'Conversation history',exact:true}).getByRole('link',{name:'Second session',exact:true}).click()
 await expect(panel(history.page).locator('.scope-title')).toHaveText('Second session')
 expect(history.errors).toEqual([]);await history.context.close()

 const no=await open({noProviders:true});await show(no)
 await expect(panel(no.page).getByRole('link',{name:'Set up Gaffer',exact:true})).toBeVisible()
 await expect(panel(no.page).getByRole('button',{name:'Send message',exact:true})).toBeDisabled();await no.context.close()

 // Exercise the browser's real EventSource over the HTTP SSE envelope as well.
 const native=await open({native:true})
 await native.page.route('**/api/v2/gaffer/conversations/**/events',async route=>{
  const view=[...native.box.conversations.values()][0],turn=view.turns[0]
  Object.assign(turn,{answer:'Native streamed answer.',state:'completed',updatedAt:now+1,finishedAt:now+1});view.conversation.revision++
  await route.fulfill({headers:{'Content-Type':'text/event-stream','Cache-Control':'no-store'},body:`event: turn\ndata: ${JSON.stringify(turn)}\n\n`})
 })
 await show(native);await panel(native.page).getByLabel('Message Gaffer').fill('Check native streaming')
 await panel(native.page).getByRole('button',{name:'Send message',exact:true}).click()
 await expect(panel(native.page).getByText('Native streamed answer.',{exact:true})).toBeVisible()
 expect(native.box.posts).toHaveLength(1);expect(native.errors).toEqual([]);await native.context.close()

 // A reply connection that died without saying so. The page's clock is driven, not slept.
 const quiet=await open();await quiet.page.clock.install();await show(quiet)
 const pausedNote=panel(quiet.page).getByText('The reply connection paused. Reconnect to read Gaffer’s saved answer.',{exact:true})
 const reconnect=panel(quiet.page).getByRole('button',{name:'Reconnect reply',exact:true}),cancelAnswer=panel(quiet.page).getByRole('button',{name:'Cancel answer',exact:true})
 const ask=async text=>{await panel(quiet.page).getByLabel('Message Gaffer').fill(text);await panel(quiet.page).getByRole('button',{name:'Send message',exact:true}).click();await expect(cancelAnswer).toBeVisible()}
 const emit=(type,data={})=>quiet.page.evaluate(([type,data])=>window.__gafferStream.emit(type,data),[type,data])
 const live=()=>[...quiet.box.conversations.values()][0].turns.at(-1)
 // A stream that never pinged (an older controller) is never judged, whatever else it says.
 await ask('Take your time');await emit('turn',{...live(),answer:'Thinking',updatedAt:now+1})
 await quiet.page.clock.runFor(600_000)
 await expect(pausedNote).toHaveCount(0);await expect(cancelAnswer).toBeVisible()
 // After a ping, each event starts the count again, and 25 seconds with none is a paused reply.
 await emit('ping');await quiet.page.clock.runFor(20_000)
 await emit('turn',{...live(),answer:'Thinking hard',updatedAt:now+2});await quiet.page.clock.runFor(20_000)
 await expect(pausedNote).toHaveCount(0)
 await quiet.page.clock.runFor(6_000)
 await expect(pausedNote).toBeVisible();await expect(reconnect).toBeVisible()
 expect(await quiet.page.evaluate(()=>window.__gafferStream.closed)).toBe(true)
 // Reconnect reads the answer the controller saved meanwhile.
 Object.assign(live(),{state:'completed',answer:'Saved while nobody was listening.',updatedAt:now+3,finishedAt:now+3});[...quiet.box.conversations.values()][0].conversation.revision++
 await reconnect.click()
 await expect(panel(quiet.page).getByText('Saved while nobody was listening.',{exact:true})).toBeVisible();await expect(pausedNote).toHaveCount(0)
 // A tab that slept runs its check late: that judges nothing until one more ping has had time to come.
 await ask('And another');await emit('ping');await quiet.page.clock.fastForward(3_600_000)
 await expect(pausedNote).toHaveCount(0)
 await quiet.page.clock.runFor(16_000)
 await expect(pausedNote).toBeVisible()
 // Reconnect while the answer is still running opens a new stream, and a finished turn leaves no count behind.
 await reconnect.click();await expect(cancelAnswer).toBeVisible();await expect(pausedNote).toHaveCount(0)
 await emit('ping');await finish(quiet,'completed','Done and dusted.')
 await quiet.page.clock.runFor(120_000)
 await expect(pausedNote).toHaveCount(0)
 expect(quiet.errors).toEqual([]);await quiet.context.close()

 const rich=await open({seed:true,width:800,height:1280})
 const richView=rich.box.conversations.get('');richView.turns[0].answer='## A proper look\n\n- **First:** check the failing job.\n- Keep the worker on the same goal.\n\nUse `git status` before changing anything.\n\n```sh\ngit status\n```\n\n<img src=x onerror="window.__gafferXss=true"> [unsafe](javascript:alert(1))'
 await show(rich)
 await expect(panel(rich.page).getByRole('heading',{name:'A proper look',exact:true})).toBeVisible()
 await expect(panel(rich.page).locator('.gaffer-prose strong')).toHaveText('First:')
 await expect(panel(rich.page).locator('.gaffer-prose li')).toHaveCount(2)
 await expect(panel(rich.page).locator('.gaffer-prose pre code')).toContainText('git status')
 await expect(panel(rich.page).locator('img[src="x"],a[href^="javascript:"]')).toHaveCount(0)
 expect(await rich.page.evaluate(()=>window.__gafferXss)).toBeUndefined()
 expect(rich.errors).toEqual([]);await rich.context.close()

 for(const width of [1440,1024,800,768,560,390,320])for(const theme of ['light','dark']){
  const w=await open({seed:true,width,theme,height:width===800?1280:width<650?844:1000})
  let target='/'
  if(width===800){
   const longSession={...sessions[0],title:'See how we can improve the backup UX and UI'}
   w.routes['/api/v2/terminal/sessions']={sessions:[longSession,...sessions.slice(1)]}
   const general=w.box.conversations.get(''),view=w.create(longSession.id,pid,'deepseek-v4.1-flash:1017')
   view.turns=general.turns.map(t=>({...t,conversationId:view.conversation.id,prompt:'Give me a summary and what remains.',answer:'Reet, here is where we are.\n\nThe working model has improved the backup screen and is checking the result.\n\n- **Done:** the first layout pass.\n- **Next:** check the phone view and raise a PR.\n- **Still to verify:** the latest CI checks.\n\nI will keep the facts separate from the hopeful bits. A good brew is no substitute for a passing check.'}))
   target=`/sessions?agent=a1&session=${longSession.id}`
  }
  await show(w,target)
  await expect(panel(w.page).getByText(width===800?'Reet, here is where we are.':'Reet, let’s give it a proper look.',{exact:false})).toBeVisible()
  expect(await w.page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
  const bounds=await panel(w.page).boundingBox();expect(bounds.x).toBeGreaterThanOrEqual(0);expect(bounds.x+bounds.width).toBeLessThanOrEqual(width+1)
  if(width<560){expect(await w.page.evaluate(()=>document.querySelector('.gaffer-chat').matches(':modal'))).toBe(true);expect((await panel(w.page).getByRole('button',{name:'Send message',exact:true}).boundingBox()).height).toBeGreaterThanOrEqual(44)}
  const narrative=panel(w.page).getByRole('region',{name:'Gaffer conversation messages'})
  const messageBounds=await narrative.boundingBox(),composerBounds=await panel(w.page).locator('.composer').boundingBox()
  expect(messageBounds.height/bounds.height,'messages occupy most of the chat').toBeGreaterThan(.6)
  expect((await panel(w.page).getByRole('button',{name:'Model',exact:true}).boundingBox()).y).toBeGreaterThan(messageBounds.y+messageBounds.height)
  expect(await panel(w.page).getByRole('combobox').count()).toBe(0)
  const previousHeight=messageBounds.height
  await panel(w.page).getByRole('button',{name:'Model',exact:true}).click()
  await expect(modelDialog(w.page)).toBeVisible()
  expect((await narrative.boundingBox()).height).toBe(previousHeight)
  // The chat's own effort sits with its model, a full-height control on a phone.
  const effort=modelDialog(w.page).getByLabel('Reasoning effort',{exact:true})
  await expect(effort).toHaveValue('')
  if(width<560)expect((await effort.boundingBox()).height).toBeGreaterThanOrEqual(44)
  expect(await modelDialog(w.page).evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
  await modelDialog(w.page).screenshot({path:`${captures}/gaffer-chat-model-${width}-${theme}.png`})
  await w.page.keyboard.press('Escape');await expect(modelDialog(w.page)).toHaveCount(0)
  await expect(panel(w.page).getByRole('button',{name:'Model',exact:true})).toBeFocused()
  await w.page.screenshot({path:`${captures}/gaffer-chat-${width}-${theme}.png`})
  if(width===800)await panel(w.page).screenshot({path:`${captures}/gaffer-chat-panel-${width}-${theme}.png`})
  await panel(w.page).getByLabel('Message Gaffer').fill('☕'.repeat(2667))
  await expect(panel(w.page).getByText('8,001 / 8,000 bytes',{exact:true})).toBeVisible()
  await expect(panel(w.page).getByRole('button',{name:'Send message',exact:true})).toBeDisabled()
  await w.page.keyboard.press('Escape');await expect(panel(w.page)).toHaveCount(0)
  await expect(w.page.getByRole('button',{name:'Ask Gaffer',exact:true})).toBeFocused()
  expect(w.errors).toEqual([]);await w.context.close()
 }
 const short=await open({width:390,height:430,seed:true});await show(short)
 await expect(panel(short.page)).toHaveAttribute('data-shell-short','')
 await panel(short.page).getByLabel('Message Gaffer').fill('A short-screen question')
 const sendBox=await panel(short.page).getByRole('button',{name:'Send message',exact:true}).boundingBox()
 expect(sendBox.y+sendBox.height).toBeLessThanOrEqual(430)
 expect(short.errors).toEqual([]);await short.context.close()
 // First run: the general chat lists the step still missing and turns the start tools on in place, asking first.
 {
  const names=['reet_start_agent_session','reet_start_outcome','reet_list_machines','reet_list_factory_projects','reet_list_factory','reet_list_tags'],modes=Object.fromEntries(names.map(n=>[n,n==='reet_list_tags'?'allow':'off'])),puts=[]
  const w=await open();await w.page.route('**/api/v2/gaffer/tools',route=>{if(route.request().method()==='PUT'){const m=route.request().postDataJSON().modes;puts.push(m);for(const n of names)modes[n]=m[n]||'off'}return route.fulfill({json:{tools:names.map(n=>({name:n,title:n,description:'',readOnly:false,destructive:false,group:'g',mode:modes[n]}))}})})
  await show(w);const ready=panel(w.page).getByRole('region',{name:'Before I can start work for you'})
  await expect(ready).toBeVisible();await expect(panel(w.page).getByRole('button',{name:'Start an agent session'})).toHaveCount(0);await expect(panel(w.page).getByRole('link',{name:'New Factory outcome'})).toHaveAttribute('href','/factory?outcome=1')
  await ready.getByRole('button',{name:'Turn it on'}).click();await expect(ready.getByText('Done. I’ll show you each start before it runs.')).toBeVisible()
  expect(puts).toEqual([{reet_start_agent_session:'ask',reet_start_outcome:'ask',reet_list_machines:'allow',reet_list_factory_projects:'allow',reet_list_factory:'allow',reet_list_tags:'allow'}])
  await expect(panel(w.page).getByRole('button',{name:'Start an agent session'})).toBeVisible()
  await w.page.reload();await w.page.getByRole('button',{name:'Ask Gaffer',exact:true}).click();await expect(panel(w.page).getByRole('region',{name:'Before I can start work for you'})).toHaveCount(0)
  expect(w.errors).toEqual([]);await w.context.close()
 }
 // With the panel closed the launcher's face goes on thinking until the reply is written, then stops asking after it.
 {
  const w=await open({seed:true});let reads=0;w.page.on('request',r=>{if(/\/gaffer\/conversations(\?|\/|$)/.test(r.url()))reads++})
  const face=w.page.locator('.gaffer-launcher .companion-face')
  await w.page.clock.install()
  await show(w)
  await panel(w.page).getByLabel('Message Gaffer').fill('Carry on without me');await panel(w.page).getByLabel('Message Gaffer').press('Enter')
  await expect(panel(w.page).getByRole('button',{name:'Cancel answer',exact:true})).toBeVisible()
  // Only the newest reply's face is alive; the ones above it sit still.
  await expect(panel(w.page).locator('.companion-face')).toHaveCount(2)
  expect(await panel(w.page).locator('.companion-face').evaluateAll(faces=>faces.map(f=>f.dataset.mood))).toEqual(['','thinking'])
  await panel(w.page).getByRole('button',{name:'Close Gaffer',exact:true}).click()
  await expect(face).toHaveAttribute('data-mood','thinking')
  await w.page.clock.runFor(5_100);await expect(face).toHaveAttribute('data-mood','thinking')
  const view=[...w.box.conversations.values()][0];Object.assign(view.turns.at(-1),{state:'completed',answer:'Done while you were away.',finishedAt:now+1000});view.conversation.revision++
  await w.page.clock.runFor(5_100);await expect(face).toHaveAttribute('data-mood','')
  const after=reads;expect(after).toBeGreaterThan(0);await w.page.clock.runFor(16_000);expect(reads).toBe(after)
  expect(w.errors).toEqual([]);await w.context.close()
 }
 for(const status of [{user:{id:2,name:'Reader',email:'reader@example.test',role:'viewer'}},{mode:'none',user:null},{mode:'accounts',user:null}]){
  const w=await open({status});await w.page.goto(base+'/');await expect(w.page.getByRole('button',{name:'Ask Gaffer',exact:true})).toHaveCount(0);await w.context.close()
 }
}finally{await browser.close()}
console.log('Gaffer companion: CRUD, streaming, cancellation, exact receipt retry, scope isolation, availability, keyboard and theme/phone matrix passed.')

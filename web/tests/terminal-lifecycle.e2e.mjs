import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { terminalStarts } from './helpers/starts.mjs'
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173'
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const context=await browser.newContext({viewport:{width:1360,height:900},permissions:['clipboard-read','clipboard-write']})
const page=await context.newPage(),errors=[],inputs=[],tickets=[]
page.on('pageerror',error=>errors.push(error.message))
// This file's phone-width steps are about the full session chrome, so focus mode starts off, as Exit focus leaves it.
await page.addInitScript(()=>{if(localStorage.getItem('reet-terminal-layout:1:context:focus')===null)localStorage.setItem('reet-terminal-layout:1:context:focus','0')})
const now=Date.now(),agentA='connector-laptop000000001',agentB='connector-builder00000001',sessionA='session-build00000000001',sessionB='session-deploy0000000001'
let denied=false
// Plain terminals carry attention as the server lists it: quiet and seen needs nothing.
const quiet={attention:'quiet',attentionSource:'terminal',changedSinceSeen:false}
const sessions=[{id:sessionA,agentId:agentA,title:'Build workspace',state:'running',createdAt:now,updatedAt:now,exitCode:null,tool:'claude',...quiet},{id:sessionB,agentId:agentB,title:'Deployment checks',state:'running',createdAt:now,updatedAt:now,exitCode:null,tool:'claude',...quiet}]
// A user-ended plain terminal as the server reports it: ended with no exit code (the machine kills the shell, see
// internal/terminalhost/manager.go), no attention word for an ended session (internal/store/store_attention.go), and
// updated_at past the seen time. It must raise no card.
const ended=item=>{item.state='ended';item.exitCode=null;delete item.attention;item.changedSinceSeen=true;item.updatedAt=Date.now()}
const seen=[]
let holdSeen=null
const machines=[{agentId:agentA,host:'dev-laptop',ready:true,serverEnabled:true,capabilities:{osUser:'developer',terminalEnabled:true,terminalControl:true,readiness:'ready'}},{agentId:agentB,host:'build-server',ready:true,serverEnabled:true,capabilities:{osUser:'builder',terminalEnabled:true,terminalControl:true,readiness:'ready'}}]
const operations=[],receipts=new Map(),mutations=[],archived=new Set(),archiveRequests=[]
let failArchive=false
let sequence=0,failFirstCreate=true,claimed=false,listReads=0,pendingList=null,pendingMutation=null
const makeSession=(agentId,title)=>({id:`new-session-${String(++sequence).padStart(24,'0')}`,agentId,title,state:'running',createdAt:now,updatedAt:now,exitCode:null,tool:'claude',...quiet})
machines.push({agentId:'connector-offline00000001',host:'offline workstation',ready:false,serverEnabled:true,capabilities:{osUser:'offline-user',terminalEnabled:true,terminalControl:true,readiness:'ready'}})
function hold(which){let entered,release;const gate={entered:new Promise((resolve,reject)=>{const timer=setTimeout(()=>reject(new Error(`No ${which} request reached the gate`)),10000);entered=()=>{clearTimeout(timer);resolve()}}),wait:new Promise(resolve=>release=resolve),release:()=>release(),mark:()=>entered(),reads:listReads};if(which==='list')pendingList=gate;else pendingMutation=gate;return gate}
const holdNextList=()=>hold('list'),holdNextMutation=()=>hold('mutation')
await page.route('**/api/**',async route=>{
 const request=route.request(),path=new URL(request.url()).pathname,method=request.method()
 let data={}
 if(path==='/api/v2/auth/status')data={mode:'accounts',user:{id:1,name:'Lifecycle tester',email:'test@example.test',role:'owner'}}
 else if(path==='/api/v2/profile')data={profile:{theme:'light',shelfView:'list',cardsExpanded:false}}
 else if(path==='/api/skills')data={skills:[],counts:{all:0,liked:0,active:0,archived:0}}
 else if(path==='/api/environments')data={environments:[],machines:[]}
 else if(path==='/api/tags')data={tags:[]}
 else if(path==='/api/v2/lists')data={lists:[],linkEnabled:false}
 else if(path==='/api/v2/sync')data={environments:[],machines:[],targets:[],agents:[],jobs:[]}
 else if(path==='/api/v2/notifications/count')data={unread:0}
 else if(path==='/api/version')data={version:'fixture',commit:'fixture'}
 else if(path==='/api/v2/machines/health')data={serverNow:Date.now(),machines:[],history:[]}
 else if(path==='/api/v2/terminal/machines')data={machines}
 else if(path==='/api/v2/terminal/status')data={available:true,configured:true,reason:''}
 else if(path==='/api/v2/terminal/sessions'){
  if(denied)return route.fulfill({status:403,json:{error:'Account terminal access revoked'}})
  if(method==='POST'){
   const operation=request.postDataJSON();operations.push(operation)
   const gate=pendingMutation;pendingMutation=null;if(gate){gate.mark();await gate.wait}
   let item=receipts.get(operation.requestId)
   if(!item){item=makeSession(operation.agentId,operation.title);receipts.set(operation.requestId,item)}
   if(failFirstCreate){failFirstCreate=false;return route.fulfill({status:503,json:{error:'Creation response interrupted'}})}
   if(!sessions.some(s=>s.id===item.id))sessions.push(item)
   return route.fulfill({json:item})
  }
  listReads++
  const snapshot=structuredClone(sessions.filter(item=>!archived.has(item.id))),gate=pendingList;pendingList=null
  if(gate){gate.mark();await gate.wait}
  data={sessions:snapshot}
 }
 else if(path.endsWith('/attachments')){
  const id=path.split('/').at(-2),body=request.postDataJSON();tickets.push({id,takeover:body.takeover})
  if(claimed&&!body.takeover)return route.fulfill({status:409,json:{error:'Session attached elsewhere'}})
  claimed=false;data={ticket:'fixture-ticket00000000000'}
 }
 else if(path.endsWith('/archive')){
  const id=path.split('/').at(-2),item=sessions.find(item=>item.id===id);archiveRequests.push(id)
  if(!item||!['end_requested','ended','exited','lost'].includes(item.state))return route.fulfill({status:409,json:{error:'Request an end before removing the session'}})
  if(failArchive)return route.fulfill({status:503,json:{error:'History removal unavailable'}})
  const gate=pendingMutation;pendingMutation=null;if(gate){gate.mark();await gate.wait}
  archived.add(id);data={ok:true}
 }
 else if(path.endsWith('/seen')){const id=path.split('/').at(-2),item=sessions.find(s=>s.id===id);seen.push(id);const gate=holdSeen;holdSeen=null;if(gate){gate.mark();await gate.wait};if(item)item.changedSinceSeen=false;data={seenAt:Date.now()}}
 else if(method==='PATCH'||path.endsWith('/end')){
  const id=path.split('/').at(path.endsWith('/end')?-2:-1),body=request.postDataJSON(),item=sessions.find(s=>s.id===id)
  const gate=pendingMutation;pendingMutation=null;if(gate){gate.mark();await gate.wait}
  if(method==='PATCH'){item.title=body.title;mutations.push({kind:'rename',id,...body})}
  else{if(machines.find(m=>m.agentId===item.agentId).ready)ended(item);else item.state='end_requested';mutations.push({kind:'end',id,...body})}
  data={ok:true}
 }
 else if(path.endsWith('/history'))return route.fulfill({body:'Read-only history'})
 else return route.fulfill({status:404,json:{error:`Unmocked ${path}`}})
 await route.fulfill({json:data})
})
// The form's shells, which are creations as well.
const posts=await terminalStarts(page,body=>{operations.push(body);const item=makeSession(body.agentId,body.title);sessions.push(item);return item})
await page.routeWebSocket('**/api/v2/terminal/socket',socket=>{
 socket.onMessage(message=>{if(typeof message==='string'){if(JSON.parse(message).ticket){socket.send('{"type":"ready"}');socket.send(Buffer.from('Existing shell\r\nready> '))}}else{inputs.push(message.toString());socket.send(message)}})
})
// The 15-second polls still run; this also lets the test run them now, so an attention count is read after a fresh list.
await page.addInitScript(()=>{const set=window.setInterval.bind(window),clear=window.clearInterval.bind(window),polls=new Map();window.setInterval=(f,d,...a)=>{const id=set(f,d,...a);if(d===15000)polls.set(id,()=>f(...a));return id};window.clearInterval=id=>{polls.delete(id);clear(id)};window.__poll=()=>{for(const f of [...polls.values()])f()}})
// The attention count every surface shows, read after the bell's and the workspace's lists are read again: the tab title's
// prefix, the bell, and the workspace sidebar's badge when the sidebar is on screen.
async function needs(n){
 const before=listReads;await page.evaluate(()=>window.__poll())
 await expect.poll(()=>listReads).toBeGreaterThan(before)
 await page.waitForTimeout(300)
 await expect.poll(()=>page.title()).toMatch(n?new RegExp(`^\\(${n}\\) `):/^[^(]/)
 const bell=page.getByRole('button',{name:/^Needs you: /})
 if(await bell.count())await expect(bell).toHaveAttribute('aria-label',`Needs you: ${n}`)
 const side=page.getByRole('complementary',{name:'Session navigation'})
 if(await side.count()){const badge=side.locator('header .need-badge');if(n)await expect(badge).toHaveText(String(n));else await expect(badge).toHaveCount(0)}
}
const pane=page.locator('.pane')
const selected=()=>new URL(page.url()).searchParams.get('session')
async function live(){await expect(pane).toHaveAttribute('data-connection-state','live')}
const panelButton=page.getByRole('button',{name:'Sessions panel',exact:true}),sessionPanel=page.locator('#terminal-sessions')
async function openPanel(){if(await panelButton.getAttribute('aria-expanded')!=='true')await panelButton.click()}
// Back to the session last open on a machine, or its newest running one, from the panel's list.
const lastOn=new Map()
async function chooseMachine(id){
 const here=new URL(page.url()).searchParams;lastOn.set(here.get('agent'),here.get('session'))
 const open=item=>item.agentId===id&&!archived.has(item.id),item=sessions.find(s=>open(s)&&s.id===lastOn.get(id))??sessions.find(open)
 await openPanel();await sessionPanel.getByRole('navigation',{name:'Terminal sessions'}).getByRole('button',{name:new RegExp(`^${item.title} on `)}).click()
 await expect.poll(selected).toBe(item.id)
}
const title=page.locator('.session-screen .title')
const actions=page.getByRole('dialog',{name:'Session actions',exact:true}),openActions=()=>page.getByRole('button',{name:'Session actions',exact:true}).click()
async function create(name){await page.getByRole('button',{name:'New session',exact:true}).click();await page.getByRole('button',{name:'Terminal session',exact:true}).click();await page.getByLabel('New session name').fill(name);await page.getByRole('button',{name:'New terminal',exact:true}).click()}
async function refresh(){await openPanel();await page.getByRole('button',{name:'Refresh status',exact:true}).click()}
async function manage(name){await openActions();await actions.getByRole('button',{name:`${name}…`,exact:true}).click()}
try{
 await page.goto(`${base}/sessions?agent=${agentA}&session=${sessionA}`);await live()
 await needs(0)
 // An accepted creation with an ambiguous response stays bound to A after working on B, where nothing is said of it.
 const notice=page.getByRole('status').filter({hasText:'That shell may not have started. Press its machine again to check the same request.'}),newTerminal=page.getByRole('region',{name:'New terminal session'})
 await openPanel();await sessionPanel.getByRole('button',{name:'New shell on dev-laptop',exact:true}).click()
 await expect(notice).toBeVisible();await expect(newTerminal).toHaveCount(0)
 const originalOperation=operations[0]
 await chooseMachine(agentB);await live()
 await expect(notice).toHaveCount(0)
 await create('Fresh B');await expect.poll(selected).toMatch(/^new-session-/);await live();await expect(title).toHaveText('Fresh B')
 expect(posts).toHaveLength(1);expect(operations[1]).toBe(posts[0])
 expect(operations[1].agentId).toBe(agentB)
 expect(operations[1].requestId).not.toBe(originalOperation.requestId)
 await chooseMachine(agentA);await live()
 // It does not stand in the way of another session on A.
 await page.getByRole('button',{name:'New session',exact:true}).click()
 await page.getByRole('button',{name:'Terminal session',exact:true}).click()
 await expect(page.getByLabel('New session name')).toBeEnabled()
 await page.getByRole('button',{name:'Cancel'}).click()
 const asking=holdNextMutation()
 await notice.getByRole('button',{name:'Check again',exact:true}).click();await asking.entered
 await expect(notice.getByRole('button')).toHaveText('Checking…')
 asking.release()
 await expect.poll(selected).toMatch(/^new-session-/)
 await live();await expect(title).toHaveText('Terminal');await expect(notice).toHaveCount(0)
 expect(operations[2]).toEqual(originalOperation)
 expect(receipts.size).toBe(1)
 const uncertain=selected()
 // A response captured before a successful write cannot erase its resulting session.
 const gate=holdNextList()
 await refresh();await gate.entered
 await sessionPanel.getByRole('button',{name:'New shell on dev-laptop',exact:true}).click()
 await expect.poll(selected).not.toBe(uncertain);await live()
 const newest=selected()
 sessions.find(item=>item.id===newest).title='After delayed poll'
 gate.release()
 await expect.poll(()=>listReads).toBeGreaterThan(gate.reads+1)
 await expect(title).toHaveText('After delayed poll');await live()
 expect(selected()).toBe(newest)
 // Opening a session that is there never creates one, and a machine that is not reporting stays in view and says why.
 const writesBeforeSearch=operations.length
 await chooseMachine(agentB);await live()
 const offlineMachine=sessionPanel.getByRole('button',{name:'New shell on offline workstation',exact:true})
 await expect(offlineMachine).toContainText('offline')
 await offlineMachine.click()
 await expect(page.getByRole('alert')).toContainText('offline workstation is not reporting')
 expect(operations.length).toBe(writesBeforeSearch)
 await page.setViewportSize({width:390,height:844})
 await expect(page.getByRole('complementary',{name:'Session navigation'})).toHaveCount(0)
 await expect.poll(async()=>{const b=await page.locator('.session-menu summary').boundingBox();return Math.round(b.x+b.width)}).toBeLessThanOrEqual(390)
 await expect(pane.locator('.host')).toBeVisible();await expect(pane.locator('.host')).toContainText('builder@build-server')
 if(process.env.REET_UI_SCREENSHOTS){await mkdir(process.env.REET_UI_SCREENSHOTS,{recursive:true});await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/lifecycle-phone.png`})}
 await page.setViewportSize({width:1360,height:900})
 // Rename response arrives after switching machines; target and selection stay independent.
 await chooseMachine(agentA);await live()
 const renamedId=selected(),renameGate=holdNextMutation()
 await manage('Rename');await page.getByRole('dialog').getByLabel('Session name').fill('Renamed A')
 await page.getByRole('button',{name:'Save name',exact:true}).click();await renameGate.entered
 await chooseMachine(agentB);await live()
 renameGate.release()
 await expect.poll(()=>mutations.length).toBe(1)
 expect(mutations[0].id).toBe(renamedId)
 await expect(title).toHaveText('Fresh B')
 await chooseMachine(agentA);await live()
 await expect(title).toHaveText('Renamed A')
 // Offline end stays pending. Retry reuses its ID; another shell is unaffected.
 machines[0].ready=false;await refresh()
 await manage('End session');await expect(page.getByRole('dialog')).toContainText('Renamed A')
 await page.getByRole('dialog').getByRole('button',{name:'End session',exact:true}).click()
 await expect(page.getByText(/End requested. Waiting for this machine/)).toBeVisible()
 // A pending end holds the view and counts nothing.
 await needs(0)
 await manage('Remove from history')
 await expect(page.getByRole('dialog')).toContainText('end request stays queued')
 await expect(page.getByRole('dialog')).toContainText('still counts towards its limit')
 await page.getByRole('button',{name:'Cancel',exact:true}).click()
 await manage('Retry end request');await page.getByRole('dialog').getByRole('button',{name:'End session',exact:true}).click()
 await expect.poll(()=>mutations.filter(m=>m.kind==='end').length).toBe(2)
 const ends=mutations.filter(m=>m.kind==='end');expect(ends[0]).toEqual(ends[1]);expect(ends[0].id).toBe(renamedId)
 await chooseMachine(agentB);await live()
 expect(sessions.find(item=>item.id===sessionB).state).toBe('running')
 machines[0].ready=true;ended(sessions.find(item=>item.id===renamedId))
 // Closed-history removal works while execution is disabled and preserves a newer selection.
 const builderBeforeArchive=selected()
 await refresh();expect(selected()).toBe(builderBeforeArchive)
 // The person's own end of a plain terminal, now confirmed, raises no Failed or Finished card and no count.
 await needs(0)
 // Explicitly reopening history may show an ended session; a delayed end must not steal the newer selection.
 await page.goto(`${base}/sessions?agent=${agentA}&session=${renamedId}`)
 await expect(pane).toHaveAttribute('data-connection-state','ended')
 await needs(0)
 machines[0].serverEnabled=false;machines[0].ready=false;await refresh()
 await manage('Remove from history')
 await expect(page.getByRole('dialog')).toContainText('Files on the machine are kept')
 await page.getByRole('button',{name:'Cancel',exact:true}).click()
 const closedRow=page.getByRole('navigation',{name:'Terminal sessions'}).getByRole('button',{name:/^Renamed A/})
 await expect(closedRow).toBeVisible();expect(archiveRequests).toHaveLength(0)
 failArchive=true
 await manage('Remove from history');await page.getByRole('dialog').getByRole('button',{name:'Remove from history',exact:true}).click()
 await expect(page.getByRole('alert')).toContainText('History removal unavailable')
 await expect(closedRow).toBeVisible()
 failArchive=false
 const archiveGate=holdNextMutation()
 await manage('Remove from history');await page.getByRole('dialog').getByRole('button',{name:'Remove from history',exact:true}).click();await archiveGate.entered
 await chooseMachine(agentB);await live()
 const selectedBeforeArchiveRelease=selected()
 archiveGate.release()
 await expect.poll(()=>archived.has(renamedId)).toBe(true)
 expect(archiveRequests).toEqual([renamedId,renamedId])
 expect(selected()).toBe(selectedBeforeArchiveRelease);await live()
 machines[0].serverEnabled=true;machines[0].ready=true
 await page.reload();await live()
 await chooseMachine(agentA);await live()
 await expect(closedRow).toHaveCount(0)
 await openActions()
 await expect(actions.getByRole('button',{name:'Rename…',exact:true})).toBeVisible()
 await expect(actions.getByRole('button',{name:'Remove from history…',exact:true})).toHaveCount(0)
 await page.keyboard.press('Escape')
 await chooseMachine(agentB);await live()
 // A stuck offline end can be removed without another stop or a replacement shell.
 const pending=makeSession(agentA,'Stuck offline shell');pending.state='end_requested';sessions.push(pending)
 machines[0].ready=false;machines[0].serverEnabled=false
 const beforePendingRemoval=operations.length,beforePendingEnd=mutations.filter(m=>m.kind==='end').length
 await page.goto(`${base}/sessions?agent=${agentA}&session=${pending.id}`)
 await expect(pane).toHaveAttribute('data-connection-state','ending')
 await needs(0)
 await page.getByRole('button',{name:'Session actions',exact:true}).click()
 await page.getByRole('dialog',{name:'Session actions',exact:true}).getByRole('button',{name:'Remove from history…',exact:true}).click()
 await expect(page.getByRole('dialog')).toContainText('without confirming that it has stopped')
 await page.getByRole('dialog').getByRole('button',{name:'Remove from history',exact:true}).click()
 await expect.poll(()=>archived.has(pending.id)).toBe(true)
 await page.reload()
 await expect(page.getByRole('navigation',{name:'Terminal sessions'}).getByRole('button',{name:/^Stuck offline shell/})).toHaveCount(0)
 expect(pending.state).toBe('end_requested')
 expect(operations.length).toBe(beforePendingRemoval)
 expect(mutations.filter(m=>m.kind==='end').length).toBe(beforePendingEnd)
 machines[0].ready=true;machines[0].serverEnabled=true
 await chooseMachine(agentB);await live()
 // A busy lease requires an explicit transfer and preserves the session ID.
 claimed=true;await page.reload()
 await expect(pane).toHaveAttribute('data-connection-state','taken_over')
 const takeoverSession=selected(),beforeTakeover=operations.length
 await page.getByRole('button',{name:'Continue here',exact:true}).click();await live()
 expect(tickets.at(-1)).toEqual({id:takeoverSession,takeover:true})
 expect(operations.length).toBe(beforeTakeover)
 // A lost shell has recovery guidance and never creates a replacement.
 const lostId=selected(),beforeLost=operations.length
 // As the server lists it: a lost shell is a Connection lost card until the person has seen it.
 // The lost shell is the selected session, so the workspace marks it seen as soon as it lists it as unseen.
 // Hold that /seen answer: the card is only observable while the server still says unseen (the count drops at
 // once when the answer lands, which the signal now makes immediate).
 let releaseSeen;const seenHeld=new Promise(r=>{releaseSeen=r}),seenArrived=new Promise(r=>{holdSeen={wait:seenHeld,mark:r}})
 Object.assign(sessions.find(item=>item.id===lostId),{state:'lost',attention:'failed',changedSinceSeen:true,updatedAt:Date.now()})
 await needs(1)
 await seenArrived;releaseSeen()
 await page.reload()
 await expect(pane).toHaveAttribute('data-connection-state','lost')
 // The reload reopens an already-seen shell, so this stays a no-op mark; the card stays cleared (the held answer above is what proved it counted once).
 await expect.poll(()=>seen).toContain(lostId)
 await needs(0)
 await expect(pane).toContainText('No replacement was created')
 expect(operations.length).toBe(beforeLost)
 // Quota blocks an extra creation, but existing sessions remain usable.
 await chooseMachine(agentA)
 for(let i=0;i<24;i++)sessions.push(makeSession(agentA,`Quota ${i}`))
 await refresh()
 await page.getByRole('button',{name:'New session',exact:true}).click()
 await page.getByRole('button',{name:'Terminal session',exact:true}).click()
 await expect(page.getByRole('region',{name:'New terminal session'})).toContainText('Session limit reached')
 await expect(page.getByRole('button',{name:'New terminal',exact:true})).toBeDisabled()
 await page.getByRole('button',{name:'Cancel'}).click()
 // Revocation removes the attachment and private inventory, with explicit guidance.
 denied=true;await refresh()
 await expect(page.getByRole('heading',{name:'Terminal access unavailable'})).toBeVisible()
 await expect(pane).toHaveCount(0)
 expect(errors).toEqual([])
 console.log('Terminal lifecycle passed: machine context, per-machine immutable retries, stale-poll fencing, rename targeting, pending end/retry, explicit takeover, quota, revocation and persistent closed-history removal without affecting another selected shell; attention counts stayed 0 across pending and confirmed ends and history reopening, and a lost shell counted once until seen.')
}catch(error){if(process.env.REET_UI_SCREENSHOTS){await mkdir(process.env.REET_UI_SCREENSHOTS,{recursive:true});await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/lifecycle-failure.png`,fullPage:true})}throw error}finally{await browser.close()}

import { chromium, expect as playwrightExpect } from '@playwright/test'
import { serveStarts, stepsAt } from './helpers/starts.mjs'
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173'
const expect=playwrightExpect.configure({timeout:20000})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const context=await browser.newContext({viewport:{width:1360,height:900},permissions:['clipboard-read','clipboard-write']})
const page=await context.newPage(),errors=[],inputs=[],tickets=[],ticketSizes=[],writes=[]
page.on('pageerror',error=>errors.push(error.message))
const now=Date.now(),agentA='connector-laptop000000001',agentB='connector-builder00000001',sessionA='session-build00000000001',sessionB='session-deploy0000000001'
let failHistory=false,historyReads=0,failSessions=false,denied=false,viewer=false,websockets=0
const sessions=[{id:sessionA,agentId:agentA,title:'Build workspace',state:'running',createdAt:now,updatedAt:now,exitCode:null,tool:'claude'},{id:sessionB,agentId:agentB,title:'Deployment checks',state:'running',createdAt:now,updatedAt:now,exitCode:null,tool:'claude'}]
const machines=[{agentId:agentA,host:'dev-laptop',ready:true,serverEnabled:true,capabilities:{osUser:'developer',terminalEnabled:true,terminalControl:true,readiness:'ready'}},{agentId:agentB,host:'build-server',ready:true,serverEnabled:true,capabilities:{osUser:'builder',terminalEnabled:true,terminalControl:true,readiness:'ready'}}]
await page.addInitScript(()=>{
 window.__nativeClipboard=navigator.clipboard
 let clipboard='from-clipboard'
 Object.defineProperty(navigator,'clipboard',{configurable:true,value:{readText:async()=>clipboard,writeText:async text=>{clipboard=text;window.__copied=text}}})
 window.__setClipboard=text=>clipboard=text
})
await page.route('**/api/**',async route=>{
 const request=route.request(),url=new URL(request.url()),path=url.pathname
 let data={}
 if(path==='/api/v2/auth/status')data={mode:'accounts',user:{id:1,name:'Workspace tester',email:'test@example.test',role:viewer?'viewer':'owner'}}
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
  if(request.method()!=='GET'){writes.push(request.postDataJSON());return route.fulfill({status:400,json:{error:'No implicit creation permitted'}})}
  if(failSessions||denied)return route.fulfill({status:denied?403:503,json:{error:'Unavailable'}})
  data={sessions}
 }
 else if(path.endsWith('/attachments')){tickets.push(path.split('/').at(-2));ticketSizes.push(request.postDataJSON());data={ticket:'fixture-ticket00000000000'}}
 else if(path.endsWith('/history')){historyReads++;return route.fulfill(failHistory?{status:503,json:{error:'History temporarily unavailable'}}:{body:Array.from({length:400},(_,i)=>`earlier output ${i}`).join('\n')})}
 else return route.fulfill({status:404,json:{error:`Unmocked ${path}`}})
 await route.fulfill({json:data})
})
let releaseInitialRedraw,holdInitialRedraw=false
const resizes=[]
await page.routeWebSocket('**/api/v2/terminal/socket',socket=>{
 websockets++
 socket.onMessage(message=>{
  if(typeof message==='string'){
   const data=JSON.parse(message)
   if(data.ticket){socket.send('{"type":"ready"}');const redraw=()=>socket.send(Buffer.from('\x1b[?2026h\x1b[2J\x1b[HExisting persistent shell\r\nready> \x1b[?2026l'));if(holdInitialRedraw){holdInitialRedraw=false;releaseInitialRedraw=redraw}else redraw()}
   if(data.type==='resize')resizes.push(data)
  }else{inputs.push(message.toString());socket.send(message)}
 })
})
// The page's starts are the helper's server's, which lists them with the sessions. `refusal` answers the next post, once.
let refusal
const shell={id:'configured-terminal0000001',agentId:agentB,title:'Configured shell',dir:'/srv/project with spaces',state:'running',createdAt:now,updatedAt:now,exitCode:null}
const server=await serveStarts(page,{sessions,session:shell,machines:()=>machines,onpost:()=>{const over=refusal;refusal=undefined;return over}}),{posts}=server.seen
const pane=page.locator('.pane'),screen=page.getByRole('region',{name:'Remote terminal screen',exact:true})
async function live(){await expect(pane).toHaveAttribute('data-connection-state','live')}
try {
 // Both starts open settings; cancelling never creates or switches sessions.
 const openForm=async()=>{await page.getByRole('button',{name:'New session',exact:true}).click();await page.getByRole('button',{name:'Terminal session',exact:true}).click()}
 await page.goto(`${base}/sessions?view=terminal`)
 await expect(page.getByRole('heading',{name:'Pick up where you left off'})).toBeVisible()
 await page.getByRole('button',{name:'Start an agent…',exact:true}).click()
 await expect(page.getByRole('region',{name:'Start an agent'})).toBeVisible()
 await page.keyboard.press('Escape')
 const terminalDialog=page.getByRole('region',{name:'New terminal session'})
 {
  await page.getByRole('button',{name:'New session',exact:true}).click()
  await expect(page.getByRole('region',{name:'New session'})).toBeVisible()
  await page.getByRole('button',{name:'Terminal session',exact:true}).click()
  await expect(terminalDialog).toBeVisible()
  await expect(terminalDialog.getByLabel('Machine',{exact:true})).toHaveValue('')
  await expect(terminalDialog.getByRole('button',{name:'New terminal',exact:true})).toBeDisabled()
  await terminalDialog.getByLabel('Machine',{exact:true}).selectOption(agentA)
  await expect(terminalDialog.getByRole('button',{name:'New terminal',exact:true})).toBeEnabled()
  await page.getByRole('button',{name:'Cancel'}).click()
 }
 await expect(page.getByRole('heading',{name:'Pick up where you left off'})).toBeVisible()
 expect(writes).toHaveLength(0)
 // A missing/ended session gets the same page. Machine/folder drafts stay local until confirmation.
 await page.goto(`${base}/sessions?view=terminal&agent=${agentA}&session=removed-session`)
 await expect(page.getByRole('heading',{name:'This session has ended',exact:true})).toBeVisible()
 await openForm()
 await terminalDialog.getByLabel('Machine',{exact:true}).selectOption(agentB)
 await terminalDialog.getByLabel('Folder',{exact:true}).fill('relative/path')
 await expect(terminalDialog.getByRole('button',{name:'New terminal',exact:true})).toBeDisabled()
 await expect(terminalDialog.getByText('Use a full path that starts with /.')).toBeVisible()
 await terminalDialog.getByLabel('Folder',{exact:true}).fill('/srv/project with spaces')
 // The name is optional: left empty, the session is Terminal and the folder's last part, as the controller would name it.
 await expect(terminalDialog.getByLabel('New session name')).toHaveValue('')
 await expect(terminalDialog.getByLabel('New session name')).toHaveAttribute('placeholder','Terminal · project with spaces')
 await expect(terminalDialog.getByText('Optional. Left empty, the session is called Terminal · project with spaces.')).toBeVisible()
 await expect(terminalDialog.getByRole('button',{name:'New terminal',exact:true})).toBeEnabled()
 await terminalDialog.getByLabel('New session name').fill('Configured shell')
 expect(new URL(page.url()).searchParams.get('agent')).toBe(agentA)
 // One start is posted, and its page opens: the steps, in the terminal's frame. The form makes no session.
 const steps=page.locator('.start-view .start-steps.terminal'),names=steps.locator('li .name'),says=steps.locator('li .text > :first-child'),startOf=()=>['view','agent','start'].map(name=>new URL(page.url()).searchParams.get(name))
 const press=()=>terminalDialog.getByRole('button',{name:'New terminal',exact:true}).click()
 const hex=playwrightExpect.stringMatching(/^[0-9a-f]{32}$/)
 await press()
 await expect(names).toHaveText(['Machine','Code','Shell'])
 await expect(terminalDialog).toHaveCount(0)
 expect(posts).toEqual([{agentId:agentB,requestId:hex,title:'Configured shell',cols:100,rows:30,where:'machine',dir:'/srv/project with spaces'}])
 const id=posts[0].requestId
 expect(startOf()).toEqual(['terminal',agentB,id])
 // Left for another session it goes on, and its row in the sidebar opens it again; a reload shows the same steps.
 const nav=page.getByRole('navigation',{name:'Terminal sessions'}),row=nav.getByRole('button',{name:/^Configured shell/})
 server.step(id,{steps:stepsAt('code',{names:['machine','code','shell']})})
 await expect(says.nth(1)).toHaveText('Opening the folder…')
 const before=await says.allTextContents()
 await nav.getByRole('button',{name:/^Build workspace/}).click()
 await live()
 await expect(steps).toHaveCount(0)
 await row.click()
 await expect(says).toHaveText(before)
 expect(startOf()).toEqual(['terminal',agentB,id])
 await page.reload()
 await expect(says).toHaveText(before)
 expect(posts).toHaveLength(1)
 // The shell opens in its place, under the steps, with a tab and an address of its own, and the row goes: a plain shell is under its machine.
 server.step(id,{state:'started',session:{id:shell.id,agentId:agentB,title:shell.title}})
 await live()
 await expect(steps).toHaveCount(0)
 await expect(page.locator('.stage > .start-ready li .name')).toHaveText(['Machine','Code','Shell'])
 await expect(row).toHaveCount(0)
 await expect(page.getByRole('list',{name:'Shells on build-server'}).getByRole('button',{name:'Open Configured shell'})).toBeVisible()
 await expect(page.locator('.session-tabs').getByText('Configured shell',{exact:true})).toBeVisible()
 expect(new URL(page.url()).searchParams.get('session')).toBe(shell.id)
 expect(new URL(page.url()).searchParams.get('start')).toBeNull()
 expect(tickets.at(-1)).toBe(shell.id)
 // From a running session, New session also opens settings and preserves the live view when cancelled.
 await page.getByRole('button',{name:'New session',exact:true}).click()
 await page.getByRole('button',{name:'Terminal session',exact:true}).click()
 await terminalDialog.getByLabel('Machine',{exact:true}).selectOption(agentA)
 await expect(terminalDialog.getByLabel('Folder',{exact:true})).toHaveValue('')
 await page.getByRole('button',{name:'Cancel'}).click()
 await live()
 expect(new URL(page.url()).searchParams.get('session')).toBe(shell.id)
 expect(posts).toHaveLength(1)

 // Refused: the server's sentence, and what was filled in can be changed. The next press is a start of its own. Its answer
 // is lost: nothing can be changed then, and the press after that asks about the same one, so there is never a second shell.
 const fields=['Machine','Folder','New session name'].map(name=>terminalDialog.getByLabel(name,{exact:true})),newTerminal=terminalDialog.getByRole('button',{name:'New terminal',exact:true})
 const LOST="We didn't hear back, so the terminal may have started. Choosing New terminal again asks about the same request."
 await openForm()
 await fields[0].selectOption(agentA)
 await fields[1].fill('/srv/again')
 const offline="dev-laptop is offline. Try again when it's back."
 refusal={status:409,json:{error:offline,code:'machine_offline',message:offline}}
 await press()
 await expect(terminalDialog.getByRole('alert')).toHaveText(offline)
 for(const field of fields)await expect(field).toBeEnabled()
 await expect(newTerminal).toBeFocused()
 server.lose('post')
 await press()
 await expect(terminalDialog.getByRole('alert')).toHaveText(LOST)
 for(const field of fields)await expect(field).toBeDisabled()
 // A proxy's refusal says nothing of the start, whose answer was lost.
 await page.route('**/api/v2/terminal/starts',route=>{posts.push(route.request().postDataJSON());return route.fulfill({status:403,body:'Blocked'})},{times:1})
 await press()
 await expect(terminalDialog.getByRole('alert')).toHaveText(LOST)
 await press()
 await expect(names).toHaveText(['Machine','Code','Shell'])
 const [,first,...asked]=posts
 expect(asked).toHaveLength(3)
 expect(asked[0]).toEqual({agentId:agentA,requestId:hex,title:'Terminal · again',cols:100,rows:30,where:'machine',dir:'/srv/again'})
 expect(asked[0].requestId).not.toBe(first.requestId)
 for(const body of asked)expect(body).toEqual(asked[0])
 expect(startOf()).toEqual(['terminal',agentA,asked[0].requestId])
 await expect(nav.getByRole('button',{name:/^Terminal · again/})).toHaveCount(1)
 server.step(asked[0].requestId,{state:'stopped'})
 // Cancelled after a lost answer: the list is read at once, so the start is in the sidebar and nobody starts a second. The
 // polls, which would show it in the end, are stopped until the page is loaded again.
 await openForm()
 await page.evaluate(()=>{for(let id=setTimeout(()=>{});id>0;id--)clearInterval(id)})
 await fields[2].fill('Unheard shell')
 await fields[0].selectOption(agentA) // the name stays, whichever machine it is on
 server.lose('post')
 await press()
 await expect(terminalDialog.getByRole('alert')).toHaveText(LOST)
 await page.getByRole('button',{name:'Cancel'}).click()
 await expect(terminalDialog).toHaveCount(0)
 await expect(nav.getByRole('button',{name:/^Unheard shell/})).toBeVisible()
 server.step(posts.at(-1).requestId,{state:'stopped'})
 await page.reload()
 // Signed out meanwhile: the workspace says so, in place of the form.
 await openForm()
 await fields[0].selectOption(agentA)
 refusal={status:401,json:{error:'sign in'}}
 await press()
 await expect(page.getByRole('heading',{name:'Terminal access unavailable'})).toBeVisible()
 await expect(terminalDialog).toHaveCount(0)
 expect(writes).toHaveLength(0)

 // The Machine page's Open terminal always creates a new shell on that machine and selects it, even while an agent
 // session is running there. Repeated use adds another shell, and a machine with no sessions creates its first shell.
 const agentATickets=tickets.filter(ticket=>ticket===sessionA).length
 const agentSessionBefore={...sessions.find(item=>item.id===sessionA)}
 const machineCreates=[]
 const machineRoute=async route=>{
  if(route.request().method()==='GET')return route.fallback()
  const body=route.request().postDataJSON();machineCreates.push(body)
  const created={id:`machine-shell-${machineCreates.length}0000001`,agentId:body.agentId,title:body.title,state:'running',createdAt:now,updatedAt:now,exitCode:null,tool:'claude'}
  sessions.push(created)
  return route.fulfill({json:created})
 }
 await page.route('**/api/v2/terminal/sessions',machineRoute)
 const openTerminalFromMachine=async agent=>{
  await page.goto(`${base}/machines?view=terminal&agent=${agent}&new=shell`)
  await live()
  await expect.poll(()=>page.evaluate(()=>!!document.activeElement?.closest('.xterm'))).toBe(true)
 }
 await openTerminalFromMachine(agentA)
 expect(machineCreates).toHaveLength(1)
 expect(machineCreates[0]).toMatchObject({agentId:agentA,title:'Terminal'})
 expect(machineCreates[0].tool).toBeUndefined()
 expect(machineCreates[0].structured).toBeUndefined()
 expect(new URL(page.url()).searchParams.get('session')).toBe('machine-shell-10000001')
 expect(new URL(page.url()).searchParams.get('new')).toBeNull()
 expect(tickets.at(-1)).toBe('machine-shell-10000001')
 await expect(page.getByRole('navigation',{name:'Terminal sessions'}).getByText('Build workspace',{exact:true})).toBeVisible()
 expect(sessions.find(item=>item.id===sessionA)).toMatchObject({state:'running',title:'Build workspace'})

 await openTerminalFromMachine(agentA)
 expect(machineCreates).toHaveLength(2)
 expect(new URL(page.url()).searchParams.get('session')).toBe('machine-shell-20000001')
 expect(tickets.at(-1)).toBe('machine-shell-20000001')

 const agentC='connector-fresh000000001'
 machines.push({agentId:agentC,host:'fresh-server',ready:true,serverEnabled:true,capabilities:{osUser:'fresh',terminalEnabled:true,terminalControl:true,readiness:'ready'}})
 await openTerminalFromMachine(agentC)
 expect(machineCreates).toHaveLength(3)
 expect(machineCreates[2]).toMatchObject({agentId:agentC,title:'Terminal'})
 expect(new URL(page.url()).searchParams.get('session')).toBe('machine-shell-30000001')
 expect(tickets.at(-1)).toBe('machine-shell-30000001')
 expect(tickets.filter(ticket=>ticket===sessionA)).toHaveLength(agentATickets)
 expect(sessions.find(item=>item.id===sessionA)).toEqual(agentSessionBefore)
 await page.unroute('**/api/v2/terminal/sessions',machineRoute)

 // Sessions with nothing open: a machine's card opens a shell there at once, in the folder its last shell used. A second
 // click of a double-click is the same press, and a machine that cannot take a shell says why on its card.
 const cardCreates=[]
 const cardRoute=async route=>{
  if(route.request().method()==='GET')return route.fallback()
  const body=route.request().postDataJSON();cardCreates.push(body)
  const created={id:`card-shell-${cardCreates.length}000000001`,agentId:body.agentId,title:body.title,dir:body.dir,state:'running',createdAt:Date.now()+cardCreates.length,updatedAt:now,exitCode:null}
  sessions.push(created)
  return route.fulfill({json:created})
 }
 await page.route('**/api/v2/terminal/sessions',cardRoute)
 sessions.push({id:'session-last-shell000001',agentId:agentB,title:'Old shell',dir:'/srv/app',state:'exited',createdAt:Date.now(),updatedAt:now,exitCode:0})
 machines.push({agentId:'connector-attic000000001',host:'attic-pi',ready:false,serverEnabled:true,capabilities:{osUser:'pi',terminalEnabled:true,terminalControl:true,readiness:'ready'}})
 await page.goto(`${base}/sessions?view=terminal`)
 const cards=page.getByRole('region',{name:'Open a shell on',exact:true}).getByRole('button')
 await expect(cards.filter({hasText:'attic-pi'})).toBeDisabled()
 await expect(cards.filter({hasText:'attic-pi'})).toContainText('attic-pi is not reporting. Try again once it is back.')
 await expect(page.locator('.status-bar')).toContainText('3 of 4 machines online')
 await cards.filter({hasText:'build-server'}).dblclick()
 await live()
 expect(cardCreates).toHaveLength(1)
 expect(cardCreates[0]).toMatchObject({agentId:agentB,dir:'/srv/app'})
 expect(cardCreates[0].tool).toBeUndefined()
 expect(new URL(page.url()).searchParams.get('session')).toBe('card-shell-1000000001')
 machines.pop()
 await page.unroute('**/api/v2/terminal/sessions',cardRoute)

 // The answer to such a press is lost: that is said, and the same press asks for the same shell again. The form is not opened.
 // A locked machine and a proxy refuse before anyone looks up what became of the first ask, so the press after them asks
 // for that shell too.
 const lostCreates=[],locked='Locked on the machine. Run `reet agent unlock` there.'
 const lostRoute=async route=>{
  if(route.request().method()==='GET')return route.fallback()
  const body=route.request().postDataJSON();lostCreates.push(body)
  if(lostCreates.length===1)return route.abort()
  if(lostCreates.length===2)return route.fulfill({status:409,json:{error:locked,code:'machine_locked'}})
  if(lostCreates.length===3)return route.fulfill({status:403,body:'Blocked'})
  const created={id:'lost-shell-00000000001',agentId:body.agentId,title:body.title,dir:body.dir,state:'running',createdAt:Date.now(),updatedAt:now,exitCode:null}
  sessions.push(created)
  return route.fulfill({json:created})
 }
 await page.route('**/api/v2/terminal/sessions',lostRoute)
 await page.goto(`${base}/sessions?view=terminal`)
 await cards.filter({hasText:'build-server'}).click()
 await expect(page.getByText('That shell may not have started. Press its machine again to check the same request.',{exact:false})).toBeVisible()
 await expect(terminalDialog).toHaveCount(0)
 await cards.filter({hasText:'build-server'}).click()
 await expect(page.getByRole('alert')).toContainText('Locked on the machine. Run')
 await cards.filter({hasText:'build-server'}).click()
 await expect(page.getByRole('alert')).toContainText('The terminal connection is unavailable.')
 await cards.filter({hasText:'build-server'}).click()
 await live()
 expect(new URL(page.url()).searchParams.get('session')).toBe('lost-shell-00000000001')
 expect(lostCreates).toHaveLength(4)
 for(const body of lostCreates)expect(body).toEqual(lostCreates[0])
 await page.unroute('**/api/v2/terminal/sessions',lostRoute)

 // A failed Open terminal says so and keeps the intent in the address: reloading retries a shell, never the running agent session.
 const failedCreates=[]
 await page.route('**/api/v2/terminal/sessions',async route=>{
  if(route.request().method()==='GET')return route.fallback()
  failedCreates.push(route.request().postDataJSON())
  return route.fulfill({status:503,json:{error:'The machine did not answer.'}})
 })
 const failedTickets=tickets.length
 await page.goto(`${base}/machines?view=terminal&agent=${agentA}&new=shell`)
 await expect(page.getByText(/The machine did not answer\./)).toBeVisible()
 expect(failedCreates).toHaveLength(1)
 expect(failedCreates[0]).toMatchObject({agentId:agentA,title:'Terminal'})
 expect(failedCreates[0].tool).toBeUndefined()
 expect(failedCreates[0].structured).toBeUndefined()
 expect(new URL(page.url()).searchParams.get('session')).toBeNull()
 expect(new URL(page.url()).searchParams.get('new')).toBe('shell')
 expect(tickets).toHaveLength(failedTickets)
 expect(page.locator('.pane')).toHaveCount(0)
 expect(sessions.find(item=>item.id===sessionA)).toEqual(agentSessionBefore)
 await page.reload()
 await expect.poll(()=>failedCreates.length).toBe(2)
 await expect(page.getByText(/The machine did not answer\./)).toBeVisible()
 expect(new URL(page.url()).searchParams.get('session')).toBeNull()
 expect(new URL(page.url()).searchParams.get('new')).toBe('shell')
 expect(tickets).toHaveLength(failedTickets)
 await page.unroute('**/api/v2/terminal/sessions')

 // An unavailable machine is visible but cannot start a terminal; another machine remains selectable.
 machines[0].ready=false
 await page.goto(`${base}/sessions?view=terminal&agent=${agentA}&session=removed-session`)
 await openForm()
 await expect(terminalDialog.getByLabel('Machine',{exact:true})).toHaveValue(agentA)
 await expect(terminalDialog.getByRole('button',{name:'New terminal',exact:true})).toBeDisabled()
 await terminalDialog.getByLabel('Machine',{exact:true}).selectOption(agentB)
 await expect(terminalDialog.getByRole('button',{name:'New terminal',exact:true})).toBeEnabled()
 await page.getByRole('button',{name:'Cancel'}).click()
 // The compact actions and settings stay within a phone viewport.
 await page.setViewportSize({width:390,height:844})
 await openForm()
 await expect(terminalDialog).toBeVisible()
 expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
 await page.keyboard.press('Escape')
 expect(errors).toEqual([])
 console.log('Terminal start passed: both launch pages, cancellation, machine and folder settings, validation, one start for one press, its page left and found again, a refusal, a lost answer, a quick shell asked for again, unavailable machines and phone layout.')
} finally { await browser.close() }

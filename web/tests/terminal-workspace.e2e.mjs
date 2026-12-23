import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173'
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const context=await browser.newContext({viewport:{width:1360,height:900},permissions:['clipboard-read','clipboard-write']})
const page=await context.newPage(),errors=[],inputs=[],tickets=[],ticketSizes=[],writes=[]
page.on('pageerror',error=>errors.push(error.message))
// This file's phone steps are about the workspace toolbar and the drawer, so focus mode starts off, as Exit focus leaves it.
await page.addInitScript(()=>{if(localStorage.getItem('reet-terminal-layout:1:context:focus')===null)localStorage.setItem('reet-terminal-layout:1:context:focus','0')})
const now=Date.now(),agentA='connector-laptop000000001',agentB='connector-builder00000001',sessionA='session-build00000000001',sessionB='session-deploy0000000001'
let failHistory=false,historyReads=0,historyDelay=0,emptyHistory=false,failSessions=false,denied=false,viewer=false,websockets=0
let desks=[]
const sessions=[{id:sessionA,agentId:agentA,title:'Build workspace',state:'running',createdAt:now,updatedAt:now,exitCode:null,tool:'claude'},{id:sessionB,agentId:agentB,title:'Deployment checks',state:'running',createdAt:now,updatedAt:now,exitCode:null,tool:'claude'}]
const machines=[{agentId:agentA,host:'dev-laptop',ready:true,serverEnabled:true,capabilities:{osUser:'developer',terminalEnabled:true,terminalControl:true,readiness:'ready'}},{agentId:agentB,host:'build-server',ready:true,serverEnabled:true,capabilities:{osUser:'builder',terminalEnabled:true,terminalControl:true,readiness:'ready'}}]
await page.addInitScript(()=>{
 window.__nativeClipboard=navigator.clipboard
 let clipboard='from-clipboard'
 Object.defineProperty(navigator,'clipboard',{configurable:true,value:{readText:async()=>clipboard,writeText:async text=>{clipboard=text;window.__copied=text}}})
 window.__setClipboard=text=>clipboard=text
})
let skillState='';const chooses=[]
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
 else if(path==='/api/v2/desks')data={desks}
 else if(path==='/api/v2/skill-buddy/recommendations')data={skills:[{id:'builtin:unslop',name:'Unslop',description:'Polish the interface.',source:'builtin',revision:'1',reason:'Matches UI work.',...(skillState?{state:skillState}:{})}],stage:'code',editable:true,scope:'session:'+sessionA}
 else if(path==='/api/v2/skill-buddy/choose'){
  const body=request.postDataJSON();chooses.push(body)
  const skill={id:'builtin:unslop',name:'Unslop',description:'Polish the interface.',source:'builtin',revision:'2'}
  if(body.action==='drafted')skillState='drafted';if(body.action==='dismissed')skillState=''
  data=body.action==='inspect'?{text:'Skill guidance v2',skill,changed:true}:{text:'Skill guidance v2',skill}
 }
 else if(path==='/api/v2/terminal/sessions'){
  if(request.method()!=='GET'){writes.push(request.postDataJSON());return route.fulfill({status:400,json:{error:'No implicit creation permitted'}})}
  if(failSessions||denied)return route.fulfill({status:denied?403:503,json:{error:'Unavailable'}})
  data={sessions}
 }
 else if(path.endsWith('/attachments')){tickets.push(path.split('/').at(-2));ticketSizes.push(request.postDataJSON());data={ticket:'fixture-ticket00000000000'}}
 else if(path.endsWith('/history')){historyReads++;if(historyDelay)await new Promise(r=>setTimeout(r,historyDelay));return route.fulfill(failHistory?{status:503,json:{error:'History temporarily unavailable'}}:{body:emptyHistory?'':Array.from({length:400},(_,i)=>`earlier output ${i}`).join('\n')})}
 else return route.fulfill({status:404,json:{error:`Unmocked ${path}`}})
 await route.fulfill({json:data})
})
let releaseInitialRedraw,holdInitialRedraw=true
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
const pane=page.locator('.pane'),screen=page.getByRole('region',{name:'Remote terminal screen',exact:true})
async function live(){await expect(pane).toHaveAttribute('data-connection-state','live')}
async function bounds(width,height){
 await page.setViewportSize({width,height})
 // Count the deliberate controls row against the viewport available above the
 // reserved launcher/navigation area. Rendering and clipping are checked below.
 await expect.poll(async()=>page.evaluate(()=>{const terminal=document.querySelector('[aria-label="Remote terminal screen"]'),tools=document.querySelector('.session-screen .head'),reserved=document.querySelector('[data-gaffer-space]')?.getBoundingClientRect().height||0;return ((terminal?.getBoundingClientRect().height||0)+(tools?.getBoundingClientRect().height||0))/Math.max(1,innerHeight-reserved)})).toBeGreaterThan(height<600?.2:width<650?.5:.6)
 await expect.poll(async()=>screen.evaluate(element=>Math.round(element.getBoundingClientRect().bottom))).toBeLessThanOrEqual(height+1)
 const b=await screen.boundingBox()
 // The renderer itself must fit, including its final row; outer bounds alone miss clipped content.
 await expect.poll(async()=>{const host=await screen.boundingBox(),rendered=await page.locator('.xterm-screen').boundingBox(),padding=await screen.evaluate(e=>parseFloat(getComputedStyle(e).paddingBottom)||0);return Math.ceil(rendered.y+rendered.height-(host.y+host.height-padding))}).toBeLessThanOrEqual(0)
 console.log(`Screen ${width}x${height}: top=${Math.round(b.y)}, height=${Math.round(b.height)} (${Math.round(b.height/height*100)}%)`)
 // The session screen's header (title, state, Chat | Terminal) sits above the pane by design; the pane starts right under it.
 const head=await page.evaluate(()=>{const h=document.querySelector('.session-screen .head');return h&&h.getClientRects().length?h.getBoundingClientRect().height:0})
 const tools=await page.locator('.session-screen .header-actions').evaluate(el=>el.getBoundingClientRect().height)
 expect(head).toBeLessThanOrEqual(68+tools)
 expect((await pane.boundingBox()).y).toBeLessThan(160+head)
 expect(b.y).toBeLessThan(240+head)
 expect(b.y+b.height).toBeLessThanOrEqual(height+1)
 expect(await page.evaluate(()=>scrollY)).toBe(0)
 expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
 expect(await page.evaluate(()=>document.documentElement.scrollHeight<=innerHeight+1)).toBe(true)
}
// ── The sessions panel docks beside the terminal: never over it, resizable, and shrinkable to a mini rail ──
const panel=page.locator('aside#terminal-sessions.session-sidebar'),rail=page.getByRole('complementary',{name:'Session rail',exact:true}),separator=page.getByRole('separator',{name:'Resize session navigation'})
const sessionsButton=page.locator('.workspace-toolbar button[aria-controls="terminal-sessions"]')
// The rest of a terminal's tools are in words in the session's menu.
async function menuTool(name){await page.getByRole('button',{name:'Session actions',exact:true}).click();await page.getByRole('dialog',{name:'Session actions',exact:true}).getByRole('button',{name,exact:true}).click()}
const quiet=()=>page.waitForTimeout(450)
// The terminal pane and the docked panel (or rail) never share a pixel, the terminal ends inside the window, and nothing scrolls sideways.
async function besideTerminal(side){
 const a=await side.boundingBox(),t=await pane.boundingBox(),width=await page.evaluate(()=>innerWidth)
 expect(a.x+a.width).toBeLessThanOrEqual(t.x+.5)
 expect(t.x+t.width).toBeLessThanOrEqual(width+.5)
 expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
 // The renderer fits its frame after the refit: no column hides under the panel or past the edge.
 await expect.poll(async()=>{const frame=await page.locator('.screen').boundingBox(),grid=await page.locator('.xterm-screen').boundingBox();return Math.ceil(grid.x+grid.width-(frame.x+frame.width))}).toBeLessThanOrEqual(0)
 return {panel:a,terminal:t}
}
async function openFull(){if(await sessionsButton.getAttribute('aria-expanded')!=='true')await sessionsButton.click();await expect(panel).toBeVisible()}
async function dockedPanel(){
 // The layout key for the signed-in tester (user 1).
 const key='reet-terminal-layout:1'
 // pinned panel docks and the terminal is fully visible beside it (bounding boxes do not overlap, no horizontal scroll)
 await page.setViewportSize({width:1360,height:900});await openFull();await live()
 await besideTerminal(panel)
 const body=await page.locator('.workspace-body').boundingBox()
 // drag the separator resizes and the terminal refits once
 await quiet();const before=resizes.length,colsBefore=resizes.at(-1)?.cols??ticketSizes.at(-1).cols
 const start=await panel.boundingBox(),grip=await separator.boundingBox()
 // The 8 px track plus 8 px into the terminal: it stops at the panel's edge so the panel's scrollbar keeps the pointer.
 expect(grip.width).toBeGreaterThanOrEqual(16)
 await page.mouse.move(grip.x+grip.width/2,grip.y+200);await page.mouse.down()
 // The pointer leaves the handle (over the terminal) and the drag keeps going: the handle holds the pointer. Three pauses
 // longer than the 150 ms debounce still send the host one size, once the drag ends.
 for(const dx of [40,80,110]){await page.mouse.move(grip.x+grip.width/2+dx,grip.y+220,{steps:4});await page.waitForTimeout(300)}
 expect(resizes.length).toBe(before)
 await page.mouse.move(grip.x+grip.width/2+130,grip.y+260,{steps:4});await page.mouse.up()
 await expect.poll(async()=>Math.round((await panel.boundingBox()).width)).toBe(Math.round(start.width)+130)
 await quiet()
 expect(resizes.length).toBe(before+1)
 expect(resizes.at(-1).cols).toBeLessThan(colsBefore)
 const wide=await besideTerminal(panel)
 expect(wide.terminal.width).toBeGreaterThanOrEqual((body.width-8)*.6-1)
 // Dragging far right stops at 40 % of the workspace or 480 px, whichever is smaller.
 const grip2=await separator.boundingBox()
 await page.mouse.move(grip2.x+grip2.width/2,grip2.y+100);await page.mouse.down();await page.mouse.move(grip2.x+600,grip2.y+100,{steps:6});await page.mouse.up()
 await expect(separator).toHaveAttribute('aria-valuenow',String(Math.min(480,Math.floor((body.width-8)*.4))))
 await expect(separator).toHaveAttribute('aria-valuemax',String(Math.min(480,Math.floor((body.width-8)*.4))))
 await expect(separator).toHaveAttribute('aria-valuemin','64')
 await expect(separator).toHaveAttribute('aria-orientation','vertical')
 // keyboard resize: arrows move 16 px, End is the widest, double-click resets to 248
 await separator.dblclick();await expect(separator).toHaveAttribute('aria-valuenow','248')
 await separator.focus();await separator.press('ArrowRight');await expect(separator).toHaveAttribute('aria-valuenow','264')
 await separator.press('ArrowRight');await separator.press('ArrowLeft');await expect(separator).toHaveAttribute('aria-valuenow','264')
 expect(Math.round((await panel.boundingBox()).width)).toBe(264)
 await separator.press('End');await expect(separator).toHaveAttribute('aria-valuenow','480')
 // Home is the smallest: the mini rail; Right from the rail opens the panel at its 240 px minimum.
 await separator.press('Home');await expect(rail).toBeVisible();await expect(separator).toHaveAttribute('aria-valuenow','64');await expect(separator).toHaveAttribute('aria-valuetext','Mini rail')
 await separator.press('ArrowRight');await expect(panel).toBeVisible();await expect(separator).toHaveAttribute('aria-valuenow','240')
 // Dragging below 160 px snaps to the mini rail.
 const grip3=await separator.boundingBox()
 await page.mouse.move(grip3.x+grip3.width/2,grip3.y+100);await page.mouse.down();await page.mouse.move(grip3.x-120,grip3.y+100,{steps:6});await page.mouse.up()
 await expect(rail).toBeVisible();await expect(panel).toHaveCount(0)
 // mini rail shows every session with names and a status word
 await quiet();const railBefore=resizes.length
 const railBox=await rail.boundingBox();expect(Math.round(railBox.width)).toBe(64)
 if(process.env.REET_UI_SCREENSHOTS)await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/workspace-mini-rail.png`})
 await besideTerminal(rail)
 const railSessions=rail.getByRole('navigation',{name:'Terminal sessions'}).getByRole('button')
 await expect(railSessions).toHaveCount(sessions.length)
 await expect(railSessions.nth(0)).toHaveAccessibleName('Build workspace on dev-laptop, running')
 await expect(railSessions.nth(1)).toHaveAccessibleName('Deployment checks on build-server, running')
 await expect(railSessions.nth(0)).toHaveAttribute('aria-current','true')
 await expect(railSessions.nth(1)).toHaveAttribute('title',/Deployment checks.*build-server/s)
 for(const item of await railSessions.all()){const b=await item.boundingBox();expect(b.width).toBeGreaterThanOrEqual(44);expect(b.height).toBeGreaterThanOrEqual(44)}
 await expect(rail.getByRole('button',{name:'New session',exact:true})).toBeVisible()
 await expect(rail.getByRole('button',{name:'Expand sessions',exact:true})).toBeVisible()
 // Find opens the full panel with its search focused.
 await rail.getByRole('button',{name:'Find sessions',exact:true}).click()
 await expect(panel.getByRole('searchbox',{name:'Find sessions'})).toBeFocused()
 // The chevron cycles full → mini → closed.
 // Focus follows each change to the control that undoes it, never the page: the rail's Expand, then the header's Sessions.
 await panel.getByRole('button',{name:'Shrink sessions to a mini rail',exact:true}).click();await expect(rail).toBeVisible()
 await expect(rail.getByRole('button',{name:'Expand sessions',exact:true})).toBeFocused()
 await rail.getByRole('button',{name:'Close session navigation',exact:true}).click();await expect(rail).toHaveCount(0);await expect(separator).toHaveCount(0)
 await expect(sessionsButton).toBeFocused()
 await expect(sessionsButton).toHaveAttribute('aria-expanded','false')
 await sessionsButton.click();await expect(panel).toBeVisible()
 // mini and width survive a reload
 await separator.focus();for(let i=0;i<5;i++)await separator.press('ArrowRight')
 await expect(separator).toHaveAttribute('aria-valuenow','320')
 await panel.getByRole('button',{name:'Shrink sessions to a mini rail',exact:true}).click()
 expect(JSON.parse(await page.evaluate(k=>localStorage.getItem(k),key))).toEqual({open:false,mode:'mini',width:320,pinned:true})
 await page.reload();await live()
 await expect(rail).toBeVisible();await expect(panel).toHaveCount(0)
 await rail.getByRole('button',{name:'Expand sessions',exact:true}).press('Enter')
 await expect(separator).toHaveAttribute('aria-valuenow','320')
 await expect(panel.getByRole('button',{name:'Shrink sessions to a mini rail',exact:true})).toBeFocused()
 // An old saved layout ({open,width} with a width below today's minimum) still loads.
 await page.evaluate(k=>localStorage.setItem(k,JSON.stringify({open:true,width:220})),key)
 await page.reload();await live();await expect(panel).toBeVisible();await expect(separator).toHaveAttribute('aria-valuenow','240')
 await page.evaluate(k=>localStorage.setItem(k,'{broken'),key)
 await page.reload();await live();await expect(panel).toBeVisible();await expect(separator).toHaveAttribute('aria-valuenow','248')
 // A window between 600 and 767 px keeps the drawer by default (closed on arrival, over the terminal, no separator);
 // Keep open, in the drawer, docks it, and that choice is saved.
 await page.evaluate(k=>localStorage.removeItem(k),key)
 await page.setViewportSize({width:700,height:640});await page.reload();await live()
 await expect(panel).toHaveCount(0);await sessionsButton.click();await expect(panel).toBeVisible()
 expect((await panel.boundingBox()).x+(await panel.boundingBox()).width).toBeGreaterThan((await pane.boundingBox()).x+1)
 await expect(separator).toHaveCount(0)
 const narrowKeep=panel.getByRole('button',{name:'Keep open',exact:true})
 await expect(narrowKeep).toHaveAttribute('aria-pressed','false');await narrowKeep.click();await expect(narrowKeep).toHaveAttribute('aria-pressed','true')
 await besideTerminal(panel);await expect(separator).toBeVisible()
 expect(JSON.parse(await page.evaluate(k=>localStorage.getItem(k),key)).pinned).toBe(true)
 // tablet landscape does not cover the terminal when pinned: a first visit at 834 px docks a 240 px panel, Keep open on,
 // and writes nothing to storage
 await page.evaluate(k=>localStorage.removeItem(k),key)
 await page.setViewportSize({width:834,height:640});await page.reload();await live()
 await expect(panel).toBeVisible();await besideTerminal(panel);await expect(separator).toHaveAttribute('aria-valuenow','240')
 const keep=panel.getByRole('button',{name:'Keep open',exact:true})
 await expect(keep).toHaveAttribute('aria-pressed','true')
 if(process.env.REET_UI_SCREENSHOTS)await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/workspace-tablet-docked.png`})
 await quiet();expect(await page.evaluate(k=>localStorage.getItem(k),key)).toBeNull()
 // Turned off, the tablet gets the drawer over the terminal with no separator; Keep open, in the drawer, turns it back on.
 await keep.click();await expect(keep).toHaveAttribute('aria-pressed','false')
 expect((await panel.boundingBox()).x+(await panel.boundingBox()).width).toBeGreaterThan((await pane.boundingBox()).x+1)
 await expect(separator).toHaveCount(0)
 expect(JSON.parse(await page.evaluate(k=>localStorage.getItem(k),key)).pinned).toBe(false)
 await quiet();const beforePin=resizes.length,colsUnpinned=resizes.at(-1).cols
 await keep.click();await expect(keep).toHaveAttribute('aria-pressed','true')
 await besideTerminal(panel);await expect(separator).toBeVisible()
 await quiet();expect(resizes.length).toBe(beforePin+1);expect(resizes.at(-1).cols).toBeLessThan(colsUnpinned)
 const tabletBody=await page.locator('.workspace-body').boundingBox()
 expect((await pane.boundingBox()).width).toBeGreaterThanOrEqual((tabletBody.width-8)*.6-1)
 // On a tablet 40 % is less than 480 px: dragging or End stops there, so the terminal keeps 60 %.
 const tabletMax=String(Math.floor((tabletBody.width-8)*.4)),tabletGrip=await separator.boundingBox()
 await page.mouse.move(tabletGrip.x+tabletGrip.width/2,tabletGrip.y+100);await page.mouse.down();await page.mouse.move(tabletGrip.x+400,tabletGrip.y+100,{steps:6});await page.mouse.up()
 await expect(separator).toHaveAttribute('aria-valuenow',tabletMax);await expect(separator).toHaveAttribute('aria-valuemax',tabletMax)
 expect((await pane.boundingBox()).width).toBeGreaterThanOrEqual((tabletBody.width-8)*.6-1);await besideTerminal(panel)
 await separator.dblclick();await expect(separator).toHaveAttribute('aria-valuenow','248')
 // With Keep open off, the rail docks, and expanding it (Expand, or dragging it out) docks the panel and turns Keep open on.
 await keep.click();await expect(keep).toHaveAttribute('aria-pressed','false')
 await panel.getByRole('button',{name:'Shrink sessions to a mini rail',exact:true}).click();await expect(rail).toBeVisible();await besideTerminal(rail)
 await rail.getByRole('button',{name:'Expand sessions',exact:true}).click()
 await expect(keep).toHaveAttribute('aria-pressed','true');await besideTerminal(panel);await expect(separator).toBeVisible()
 await keep.click();await panel.getByRole('button',{name:'Shrink sessions to a mini rail',exact:true}).click();await expect(rail).toBeVisible()
 const railGrip=await separator.boundingBox()
 await page.mouse.move(railGrip.x+railGrip.width/2,railGrip.y+100);await page.mouse.down();await page.mouse.move(railGrip.x+250,railGrip.y+100,{steps:8})
 // Mid-drag the panel is already docked and the separator is still under the pointer.
 await expect(panel).toBeVisible();await expect(separator).toHaveCount(1);await besideTerminal(panel)
 await page.mouse.up()
 await expect(keep).toHaveAttribute('aria-pressed','true');await besideTerminal(panel);await expect(separator).toBeVisible()
 // Choosing a session keeps a pinned panel open; the terminal stays beside it.
 await panel.getByRole('button',{name:/^Deployment checks/}).click();await live()
 await expect(panel).toBeVisible();await besideTerminal(panel)
 await page.reload();await live();await expect(panel).toBeVisible();await besideTerminal(panel)
 // phone still uses the drawer: a pinned (or mini) saved layout gives the phone today's drawer, closed on arrival
 await page.evaluate(k=>localStorage.setItem(k,JSON.stringify({open:false,mode:'mini',width:320,pinned:true})),key)
 await page.setViewportSize({width:390,height:844});await page.reload();await live()
 await expect(rail).toHaveCount(0);await expect(panel).toHaveCount(0)
 const phoneSaved=await page.evaluate(k=>localStorage.getItem(k),key)
 await sessionsButton.click();await expect(panel).toBeVisible()
 expect(await panel.evaluate(e=>getComputedStyle(e).position)).toBe('absolute')
 await expect(separator).toHaveCount(0);await expect(panel.getByRole('button',{name:'Keep open'})).toHaveCount(0)
 await panel.getByRole('button',{name:'Close session navigation',exact:true}).click();await expect(panel).toHaveCount(0)
 await expect(sessionsButton).toBeFocused()
 // Opening and closing the phone's drawer does not overwrite the wider screen's layout.
 expect(await page.evaluate(k=>localStorage.getItem(k),key)).toBe(phoneSaved)
 expect(errors).toEqual([])
 // Leave the fixture as it was: a desktop with the full panel.
 await page.evaluate(k=>localStorage.removeItem(k),key)
 await page.setViewportSize({width:1360,height:900})
 console.log('Docked panel: beside the terminal at 1360 and 834 px, one refit per drag, keyboard resize, mini rail, saved layout, phone drawer.')
}
try{
 // The Sessions page lists both sessions near the top; a failed refresh keeps them, and a row continues its session.
 await page.goto(`${base}/sessions?view=list`)
 const links=page.locator('main .session-row a.open')
 await expect(links).toHaveCount(2)
 // Near the top: above the fold at 900 px, below the summary line and the state chips.
 expect((await links.first().boundingBox()).y).toBeLessThan(500)
 const stale=page.getByText("Couldn't refresh. Showing what we last saw.",{exact:true})
 failSessions=true
 await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')))
 await expect(stale).toBeVisible()
 await expect(links).toHaveCount(2)
 failSessions=false
 await page.getByRole('button',{name:'Try again',exact:true}).click()
 await expect(stale).toHaveCount(0)
 const started=Date.now(),ticketsBefore=tickets.length,socketsBefore=websockets
 await links.filter({hasText:'Build workspace'}).click()
 await expect(pane).toHaveAttribute('data-connection-state','resynchronising')
 // Let the restoration status change the layout before the host redraw arrives.
 await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))))
 expect(await page.locator('.xterm-accessibility-tree [role=listitem]').count()).toBe(ticketSizes[0].rows)
 releaseInitialRedraw()
 const released=Date.now()
 await live()
 // Time the redraw on screen: xterm paints its rows on the next frame, but mirrors them to the
 // accessibility tree at most once a second (TimeBasedDebouncer), which would put a 1 s step in the clock.
 await page.waitForFunction(text=>document.querySelector('.xterm-rows')?.textContent.includes(text),'Existing persistent shell')
 // The clock starts when the fixture lets the host redraw go: everything before it (the click, the resynchronising
 // state, the frame wait and the row count) is driven by this script and slows with the runner, not with the app.
 // Attaching once is pinned below by the ticket and socket counts.
 const continued=Date.now()-released
 await expect(page.locator('.xterm-accessibility-tree')).toContainText('Existing persistent shell')
 console.log(`Synthetic continuation: ${continued}ms after the redraw was released (screen reader text by ${Date.now()-released}ms; ${Date.now()-started}ms from the click)`)
 expect(continued).toBeLessThan(2000)
 // One attachment and one socket: continuing never costs an extra resynchronisation round trip.
 expect(tickets.length-ticketsBefore).toBe(1);expect(websockets-socketsBefore).toBe(1)
 expect(tickets.at(-1)).toBe(sessionA)
 expect(writes).toHaveLength(0)
 await bounds(1360,900)
 // Suggestions use a dialog; opening and closing it keeps the native terminal's rows and socket.
 const socketsBeforeSkills=websockets, inputsBeforeSkills=inputs.length
 await menuTool('Suggested skills')
 const suggestions=page.getByRole('dialog',{name:'Suggested skills',exact:true})
 await expect(suggestions.getByRole('heading',{name:'Unslop',exact:true})).toBeVisible()
 // What the person is working on goes with the next request for suggestions.
 const asked=page.waitForRequest(r=>new URL(r.url()).pathname==='/api/v2/skill-buddy/recommendations'&&r.postDataJSON().task==='review the login form')
 await suggestions.getByLabel('What are you working on?').fill('review the login form')
 await asked
 await suggestions.getByRole('button',{name:'Close Suggested skills',exact:true}).click()
 await expect(suggestions).toHaveCount(0)
 expect(websockets).toBe(socketsBeforeSkills);expect(inputs.length).toBe(inputsBeforeSkills)
 // A skill whose guidance changed is read, added again at its new revision, then removed.
 await menuTool('Suggested skills')
 const again=page.getByRole('dialog',{name:'Suggested skills',exact:true})
 await again.getByRole('button',{name:'Review skill',exact:true}).click()
 await expect(again.getByText('This skill changed since you added it. This is its current guidance.',{exact:true})).toBeVisible()
 await again.getByRole('button',{name:'Add to message',exact:true}).click()
 await expect(again.getByRole('status').filter({hasText:'Added to your message'})).toBeVisible()
 expect(chooses.find(b=>b.action==='drafted').revision).toBe('2')
 await again.getByRole('button',{name:'Remove',exact:true}).click()
 await expect(again.getByRole('status').filter({hasText:"Removed from this session's list. Text already in your message stays there."})).toBeVisible()
 expect(chooses.at(-1).action).toBe('dismissed')
 await again.getByRole('button',{name:'Close Suggested skills',exact:true}).click()
 await expect(again).toHaveCount(0)
 await bounds(1360,900)
 const connections=websockets
 await sessionsButton.click()
 await bounds(1360,900)
 expect(websockets).toBe(connections)
 await menuTool('Help & shortcuts')
 await expect(page.getByRole('dialog')).toContainText('Controller terminal access')
 await page.getByRole('button',{name:'Close Machine & terminal details'}).click()
 await live();expect(websockets).toBe(connections)
 // Shell control keys reach the wire; desktop clipboard shortcuts do not duplicate input.
 await screen.click()
 await page.keyboard.press('Control+c')
 await expect.poll(()=>inputs.join('')).toContain('\x03')
 await page.keyboard.press('Control+x')
 await expect.poll(()=>inputs.join('')).toContain('\x18')
 // Copy selected output without interrupting, then use the browser's real native paste event.
 const grid=await page.locator('.xterm-screen').boundingBox()
 await page.mouse.move(grid.x+2,grid.y+8);await page.mouse.down();await page.mouse.move(grid.x+100,grid.y+8,{steps:10});await page.mouse.up()
 const beforeCopy=inputs.length
 await page.keyboard.press('Control+c')
 await expect.poll(()=>page.evaluate(()=>window.__copied||'')).not.toBe('')
 expect(inputs.length).toBe(beforeCopy)
 await menuTool('Interrupt')
 await expect.poll(()=>inputs.length).toBeGreaterThan(beforeCopy)
 expect(inputs.at(-1)).toBe('\x03')
 await page.evaluate(()=>window.__nativeClipboard.writeText('native-paste-once'))
 await screen.click()
 await page.keyboard.press('Control+v')
 await expect.poll(()=>inputs.join('')).toContain('native-paste-once')
 expect(inputs.join('').split('native-paste-once').length-1).toBe(1)
 // Normal app fields retain native cut semantics and do not forward editor keys.
 await sessionsButton.click()
 const findToggle=page.locator('#terminal-sessions').getByRole('button',{name:'Search sessions'})
 if(await findToggle.getAttribute('aria-expanded')!=='true')await findToggle.click()
 const filter=page.getByRole('searchbox',{name:'Find sessions'})
 await filter.fill('cut this filter');await filter.press('Control+a')
 const beforeCut=inputs.length
 await filter.press('Control+x');await expect(filter).toHaveValue('')
 expect(inputs.length).toBe(beforeCut)
 await sessionsButton.click()
 await page.evaluate(()=>window.__setClipboard('from-clipboard'))
 await screen.dispatchEvent('contextmenu',{button:2,clientX:300,clientY:220})
 await expect(page.getByRole('menu',{name:'Terminal actions'})).toBeVisible()
 await page.getByRole('menuitem',{name:'Paste',exact:true}).click()
 await expect.poll(()=>inputs.join('')).toContain('from-clipboard')
 expect(inputs.join('').split('from-clipboard').length-1).toBe(1)
 const beforeDenied=inputs.length
 await page.evaluate(()=>{window.__normalRead=navigator.clipboard.readText;navigator.clipboard.readText=async()=>{throw new DOMException('denied','NotAllowedError')}})
 await menuTool('Paste')
 await expect(page.getByText('Clipboard access was denied. Paste with your keyboard inside the terminal.',{exact:true})).toBeVisible()
 expect(inputs.length).toBe(beforeDenied)
 await page.evaluate(()=>navigator.clipboard.readText=window.__normalRead)
 await page.evaluate(()=>window.__setClipboard('context-danger\n'))
 const beforePaste=inputs.length
 await screen.dispatchEvent('contextmenu',{button:2,clientX:300,clientY:220})
 await page.getByRole('menuitem',{name:'Paste',exact:true}).click()
 await expect(page.getByRole('dialog')).toContainText('Paste into the remote shell?')
 await page.getByRole('dialog').getByRole('button',{name:'Cancel',exact:true}).click()
 expect(inputs.length).toBe(beforePaste)
 await screen.evaluate(element=>element.dispatchEvent(new MouseEvent('contextmenu',{button:2,shiftKey:true,bubbles:true,cancelable:true})))
 await expect(page.getByRole('menu')).toHaveCount(0)
 // Earlier output has a native scrollbar; reading/searching never sends shell input.
 const beforeScroll=inputs.length,beforeViews=websockets,sidebarBefore=await sessionsButton.getAttribute('aria-expanded')
 await menuTool('Earlier output')
 const output=page.getByRole('region',{name:'Scrollable terminal output',exact:true})
 await expect(output).toContainText('earlier output 0')
 expect(await output.evaluate(e=>getComputedStyle(e).overflowY)).toBe('auto')
 expect(await output.evaluate(e=>e.scrollHeight>e.clientHeight)).toBe(true)
 const outputBox=await output.boundingBox();await page.mouse.move(outputBox.x+80,outputBox.y+80);await page.mouse.wheel(0,-300)
 await expect.poll(()=>output.evaluate(e=>e.scrollTop)).toBeLessThan(await output.evaluate(e=>e.scrollHeight-e.clientHeight))
 await output.focus();await page.keyboard.press('Control+Home')
 await expect.poll(()=>output.evaluate(e=>e.scrollTop)).toBe(0)
 await page.getByLabel('Find in earlier output').fill('earlier output 8')
 await expect(output.locator('mark')).toHaveCount(11)
 await page.getByRole('button',{name:'Next output match',exact:true}).click()
 await expect(page.getByText('2 / 11',{exact:true})).toBeVisible()
 failHistory=true
 await page.getByRole('region',{name:'Earlier terminal output'}).getByRole('button',{name:'Refresh',exact:true}).click()
 await expect(page.getByRole('alert')).toContainText('Showing the previous snapshot')
 await expect(output).toContainText('earlier output 399')
 failHistory=false
 await page.getByRole('button',{name:'Back to live ↓',exact:true}).click()
 expect(inputs.length).toBe(beforeScroll);expect(historyReads).toBe(2)
 // Earlier output is a toggle: a second press on the same control closes the overlay and returns the live screen, and a
 // third press opens it again cleanly (one history read per opening, no duplicated output).
 // The menu says which it will do.
 const sessionMenu=page.getByRole('dialog',{name:'Session actions',exact:true})
 async function toggleEarlier(open){await page.getByRole('button',{name:'Session actions',exact:true}).click();const tool=sessionMenu.getByRole('button',{name:'Earlier output',exact:true});await expect(tool).toHaveAttribute('aria-pressed',String(open));await tool.click()}
 const snapshot=page.getByRole('region',{name:'Earlier terminal output',exact:true})
 await toggleEarlier(false)
 await expect(snapshot).toContainText('earlier output 399')
 await toggleEarlier(true)
 await expect(snapshot).toHaveCount(0)
 await expect(screen).toBeVisible()
 const readsBeforeReopen=historyReads
 await toggleEarlier(false)
 await expect(snapshot).toContainText('earlier output 399')
 await expect(snapshot.locator('pre')).toHaveCount(1)
 expect(historyReads).toBe(readsBeforeReopen+1)
 await toggleEarlier(true)
 await expect(snapshot).toHaveCount(0)
 expect(inputs.length).toBe(beforeScroll)
 await screen.click();await page.keyboard.press('Shift+PageUp')
 await expect(output).toBeVisible();await page.getByRole('button',{name:'Back to live ↓',exact:true}).click()
 expect(inputs.length).toBe(beforeScroll)
 // Keyboard search, the actions menu and Escape from earlier output all work from the terminal itself.
 await screen.click()
 const beforeKeys=inputs.length
 await page.keyboard.press('Control+Shift+F')
 const find=page.getByLabel('Find in terminal')
 await expect(find).toBeFocused()
 await find.fill('Existing persistent shell')
 await expect(page.getByText('1 / 1',{exact:true})).toBeVisible()
 await find.press('Enter');await find.press('Shift+Enter')
 await find.fill('this text is absent')
 await expect(page.getByText('No matches',{exact:true})).toBeVisible()
 await expect(page.getByRole('button',{name:'Next match',exact:true})).toBeDisabled()
 await find.press('Escape')
 await expect(find).toHaveCount(0)
 await expect(screen.locator('textarea')).toBeFocused()
 expect(inputs.length).toBe(beforeKeys)
 await page.keyboard.press('Shift+F10')
 const actionsMenu=page.getByRole('menu',{name:'Terminal actions'})
 await expect(actionsMenu).toBeVisible()
 await expect(actionsMenu.locator('button:not(:disabled)').first()).toBeFocused()
 await page.keyboard.press('Escape')
 await expect(actionsMenu).toHaveCount(0)
 await expect(screen.locator('textarea')).toBeFocused()
 await menuTool('Earlier output')
 const keyboardSnapshot=page.getByRole('region',{name:'Earlier terminal output',exact:true})
 await expect(keyboardSnapshot).toBeVisible()
 await page.getByLabel('Find in earlier output').focus()
 await page.keyboard.press('Escape')
 await expect(keyboardSnapshot).toHaveCount(0)
 await expect(screen.locator('textarea')).toBeFocused()
 // Escape closes earlier output while it loads, when it is empty, and after a failed refresh.
 historyDelay=800
 await menuTool('Earlier output')
 await expect(page.getByText('Reading saved output from this machine…',{exact:true})).toBeVisible()
 await page.keyboard.press('Escape')
 await expect(keyboardSnapshot).toHaveCount(0)
 historyDelay=0
 emptyHistory=true
 await menuTool('Earlier output')
 await expect(keyboardSnapshot).toContainText('No saved output is available yet.')
 await page.keyboard.press('Escape')
 await expect(keyboardSnapshot).toHaveCount(0)
 emptyHistory=false
 await menuTool('Earlier output')
 await expect(keyboardSnapshot).toContainText('earlier output 399')
 failHistory=true
 await keyboardSnapshot.getByRole('button',{name:'Refresh',exact:true}).click()
 await expect(page.getByRole('alert')).toContainText('Showing the previous snapshot')
 await page.keyboard.press('Escape')
 await expect(keyboardSnapshot).toHaveCount(0)
 failHistory=false
 await expect(screen.locator('textarea')).toBeFocused()
 expect(inputs.length).toBe(beforeKeys)
 await page.getByRole('button',{name:'Session actions',exact:true}).click()
 await page.getByRole('dialog',{name:'Session actions',exact:true}).getByRole('button',{name:'Theatre view',exact:true}).click()
 await expect(page.locator('.workspace')).toHaveClass(/theatre/)
 await expect(page.getByRole('navigation',{name:'Terminal sessions'})).toBeHidden()
 await expect(page.locator('.site-header')).toBeVisible()
 await expect(page.locator('.workspace-toolbar')).toBeHidden()
 // Theatre uses the available workspace, including its reserved Gaffer corner.
 expect((await screen.boundingBox()).width).toBeGreaterThan((await page.locator('.workspace').boundingBox()).width*.92)
 await menuTool('Maximise')
 await expect(pane).toHaveClass(/maximised/)
 await page.getByRole('button',{name:'Restore size',exact:true}).click()
 await page.getByRole('button',{name:'Session actions',exact:true}).click()
 await page.getByRole('dialog',{name:'Session actions',exact:true}).getByRole('button',{name:'Exit theatre view',exact:true}).click()
 await expect(page.locator('.workspace-toolbar')).toBeVisible()
 expect(await sessionsButton.getAttribute('aria-expanded')).toBe(sidebarBefore)
 expect(websockets).toBe(beforeViews);expect(inputs.length).toBe(beforeScroll)
 // A deliberate browser disconnect survives page visibility/network events.
 await menuTool('Disconnect')
 await expect(pane).toHaveAttribute('data-connection-state','detached')
 const detached=websockets
 await page.evaluate(()=>{dispatchEvent(new Event('online'));document.dispatchEvent(new Event('visibilitychange'))})
 await expect(pane).toHaveAttribute('data-connection-state','detached')
 expect(websockets).toBe(detached)
 // Search reads the local buffer while disconnected and never sends input.
 await screen.click()
 await page.keyboard.press('Control+Shift+F')
 const offlineFind=page.getByLabel('Find in terminal')
 await expect(offlineFind).toBeFocused()
 await offlineFind.fill('Existing persistent shell')
 await expect(page.getByText('1 / 1',{exact:true})).toBeVisible()
 await offlineFind.press('Escape')
 await expect(offlineFind).toHaveCount(0)
 expect(inputs.length).toBe(beforeScroll)
 await page.getByRole('button',{name:'Reconnect',exact:true}).click()
 await live();expect(tickets.at(-1)).toBe(sessionA);expect(writes).toHaveLength(0)
 for(const [width,height] of [[390,844],[768,900],[1360,900],[390,420]]){
  await bounds(width,height)
  await page.evaluate(()=>document.documentElement.dataset.theme='dark')
  if(process.env.REET_UI_SCREENSHOTS&&height===844){await mkdir(process.env.REET_UI_SCREENSHOTS,{recursive:true});await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/workspace-mobile-dark.png`})}
 }
 await page.setViewportSize({width:1360,height:900})
 await page.evaluate(()=>document.documentElement.dataset.theme='light')
 if(process.env.REET_UI_SCREENSHOTS)await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/workspace-desktop.png`})
 await page.goto(`${base}/sessions?view=list`)
 await page.locator('main .session-row a.open').filter({hasText:'Deployment checks'}).click()
 await live();expect(tickets.at(-1)).toBe(sessionB);expect(writes).toHaveLength(0)
 await page.goto(`${base}/machines?view=terminal&agent=${agentA}&session=${sessionA}`)
 await live();await bounds(1360,900)
 await dockedPanel()
 // Both empty-state actions open settings; cancelling never creates or switches sessions.
 await page.goto(`${base}/sessions?view=terminal`)
 // With sessions running and no machine chosen, the screen leads with them: every machine's, by name and state.
 await expect(page.getByRole('heading',{name:'Pick up where you left off'})).toBeVisible()
 await expect(page.getByLabel('Running sessions').getByRole('button')).not.toHaveCount(0)
 await expect(page.getByLabel('Running sessions').getByRole('button').first()).toContainText(/ · (Working|Quiet|Needs you|Starting)/)
 // Then a card for each machine to open a shell on. New session, in the row, is the one filled button.
 const shellOn=page.getByRole('region',{name:'Open a shell on',exact:true})
 await expect(page.getByRole('heading',{name:'Open a shell on',exact:true})).toBeVisible()
 await expect(shellOn.getByRole('button')).toHaveText([/^dev-laptop\s*developer\s*1 session running$/,/^build-server\s*builder\s*1 session running$/])
 await expect(page.locator('.workspace-main .btn.primary:visible')).toHaveText(/New session/)
 await expect(page.getByRole('button',{name:'Start an agent…',exact:true})).toBeVisible()
 // Setup is one machine's, and none is chosen.
 await expect(page.getByRole('button',{name:/^View setup/})).toHaveCount(0)
 // The status bar speaks for all of them, as no terminal is open.
 await expect(page.locator('.status-bar')).toContainText('2 of 2 machines online')
 await expect(page.locator('.status-bar')).toContainText('2 sessions running')
 await expect(page.locator('.status-bar')).not.toContainText('need')
 if(process.env.REET_UI_SCREENSHOTS)for(const theme of ['dark','light']){await page.evaluate(t=>document.documentElement.dataset.theme=t,theme);await page.waitForTimeout(400);await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/start-page-${theme}.png`})}
 // A session on a desk belongs to the desk, not the workspace lists: "Running now" and the panel keep the ordinary session
 // and drop the desk's, as the Sessions page does. It still runs on its machine, so the machine's card counts it.
 desks=[{id:'desk-build00000000001',name:'Build desk',colour:'blue',template:false,position:0,version:1,tabs:1,panes:1,sessions:[sessionA],hosts:[agentA]}]
 await page.goto(`${base}/sessions?view=terminal`)
 await expect(page.getByRole('heading',{name:'Pick up where you left off'})).toBeVisible()
 await expect(page.getByLabel('Running sessions').getByRole('button',{name:/Build workspace/})).toHaveCount(0)
 await expect(page.getByLabel('Running sessions').getByRole('button',{name:/Deployment checks/})).toHaveCount(1)
 await expect(shellOn.getByRole('button',{name:/^dev-laptop/})).toContainText('1 session running')
 await openFull()
 await expect(panel.getByRole('button',{name:/Build workspace on/})).toHaveCount(0)
 await expect(panel.getByRole('button',{name:/Deployment checks on/})).toHaveCount(1)
 // The panel's count is of the listed sessions, so it drops the desk's one.
 await expect(panel.locator('header strong')).toHaveText(/^Your sessions\s*1$/)
 // Not even one that needs the person: the desk is where it is seen, so "Running now" and the panel still drop it.
 const desked=sessions.find(item=>item.id===sessionA)
 Object.assign(desked,{attention:'waiting',attentionSource:'terminal',changedSinceSeen:true,bellAt:Date.now()})
 await page.goto(`${base}/sessions?view=terminal`)
 await expect(page.getByRole('heading',{name:'Pick up where you left off'})).toBeVisible()
 await expect(page.getByLabel('Running sessions').getByRole('button',{name:/Deployment checks/})).toHaveCount(1)
 await expect(page.getByLabel('Running sessions').getByRole('button',{name:/Build workspace/})).toHaveCount(0)
 // Seen or not on this list, it still needs an answer, and the bar says so.
 await expect(page.locator('.status-bar')).toContainText('1 needs you')
 await openFull()
 await expect(panel.getByRole('button',{name:/Build workspace on/})).toHaveCount(0)
 for(const key of ['attention','attentionSource','changedSinceSeen','bellAt'])delete desked[key]
 desks=[]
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
 // The other answer opens the Start an agent dialog instead of the shell form.
 await page.getByRole('button',{name:'New session',exact:true}).click()
 await page.getByRole('button',{name:'Agent session',exact:true}).click()
 const startAgent=page.getByRole('region',{name:'Start an agent'})
 await expect(startAgent).toBeVisible()
 await startAgent.getByRole('button',{name:'Cancel',exact:true}).click()
 await expect(page.getByRole('heading',{name:'Pick up where you left off'})).toBeVisible()
 expect(writes).toHaveLength(0)
 // With no machine selected (3 sessions on 2 machines) the panel counts the account's live sessions, not only one machine's.
 // Finished sessions it also lists are named apart: 3 live + 1 exited + 1 lost reads "Your sessions 3 · 2 finished".
 sessions.push({id:'session-notes00000000001',agentId:agentB,title:'Release notes',state:'running',createdAt:now,updatedAt:now,exitCode:null,tool:'claude'})
 await page.goto(`${base}/sessions?view=terminal`)
 await expect(page.getByRole('heading',{name:'Sessions'})).toBeVisible()
 const sessionsToggle=sessionsButton
 if(await sessionsToggle.getAttribute('aria-expanded')!=='true')await sessionsToggle.click()
 const panelHead=page.locator('#terminal-sessions header strong')
 await expect(panelHead).toHaveText(/^Your sessions\s*3$/)
 sessions.push({id:'session-exited0000000001',agentId:agentA,title:'Old build',state:'exited',createdAt:now,updatedAt:now,exitCode:0,tool:'claude'},{id:'session-lost000000000001',agentId:agentB,title:'Lost shell',state:'lost',createdAt:now,updatedAt:now,exitCode:null,tool:'claude'})
 await page.goto(`${base}/sessions?view=terminal`)
 if(await sessionsToggle.getAttribute('aria-expanded')!=='true')await sessionsToggle.click()
 await expect(panelHead).toHaveText(/^Your sessions\s*3\s*· 2 finished$/)
 sessions.splice(2)
 // A denied refresh clears the private session list; viewers never fetch terminal APIs.
 await page.goto(`${base}/sessions?view=list`)
 await expect(page.locator('main .session-row')).not.toHaveCount(0)
 denied=true
 await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')))
 await expect(page.locator('main .session-row')).toHaveCount(0)
 await expect(page.getByText(/no longer has terminal access/)).toBeVisible()
 denied=false;viewer=true
 const terminalRequests=[]
 page.on('request',request=>{if(new URL(request.url()).pathname.startsWith('/api/v2/terminal/'))terminalRequests.push(request.url())})
 await page.goto(`${base}/sessions`)
 await expect(page.getByRole('navigation',{name:'Main navigation'}).getByRole('link',{name:'Sessions'})).toHaveCount(0)
 await expect(page.locator('main .session-row')).toHaveCount(0)
 await page.goto(base)
 await expect(page.getByRole('region',{name:'Your machines',exact:true})).toBeVisible()
 expect(terminalRequests).toEqual([])
 expect(errors).toEqual([])
 console.log('Terminal workspace passed: viewport bounds, quick continuation, per-session targeting, no creation, drawers, native control keys, guarded context paste, intentional disconnect, responsive layouts and role isolation.')
}catch(error){console.error('Browser errors:',errors);if(process.env.REET_UI_SCREENSHOTS){await mkdir(process.env.REET_UI_SCREENSHOTS,{recursive:true});await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/workspace-failure.png`,fullPage:true})}throw error}finally{await browser.close()}

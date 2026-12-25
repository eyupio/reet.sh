import {chromium,expect} from '@playwright/test'
import {mkdir} from 'node:fs/promises'
import {terminalStarts} from './helpers/starts.mjs'
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173'
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const context=await browser.newContext({viewport:{width:1440,height:1000},permissions:['clipboard-read','clipboard-write']})
const page=await context.newPage(),errors=[],inputs=[],tickets=[],mutations=[],commands=[]
let historyReads=0
const savedHistory={entries:[{command:'git status',source:'bash',timestamp:Date.now()},{command:"printf 'first'\nprintf 'second'",source:'zsh'}],sources:[{source:'bash',available:true},{source:'zsh',available:true}],truncated:false,skipped:0}
let profile={theme:'light',shelfView:'list',cardsExpanded:false,terminalRemoveOnClose:false},conflict=false
const now=Date.now(),a='organisation-machine00001',b='organisation-machine00002',c='organisation-machine00003'
const creations=new Map();let failCreateOnce=true
const machines=[{agentId:a,host:'Laptop',ready:true,serverEnabled:true,capabilities:{osUser:'developer',terminalEnabled:true,terminalControl:true,commandHistory:true,readiness:'ready'}},{agentId:b,host:'Builder',ready:false,serverEnabled:true,capabilities:{osUser:'builder',terminalEnabled:true,terminalControl:true,commandHistory:true,readiness:'ready'}}]
machines.push({agentId:c,host:'New machine',ready:true,serverEnabled:true,capabilities:{osUser:'developer',terminalEnabled:true,terminalControl:true,commandHistory:true,readiness:'ready'}})
const sessions=[{id:'organisation-session0001',agentId:a,title:'Alpha shell',state:'running',createdAt:now-4,updatedAt:now,exitCode:null,tool:'claude'},{id:'organisation-session0002',agentId:b,title:'Build shell',state:'running',createdAt:now-3,updatedAt:now,exitCode:null,tool:'claude'},{id:'organisation-session0003',agentId:a,title:'Closed shell',state:'ended',createdAt:now-2,updatedAt:now,exitCode:null,tool:'claude'},{id:'organisation-session0004',agentId:a,title:'Zulu shell',state:'running',createdAt:now-1,updatedAt:now,exitCode:null,tool:'claude'}]
const project=(id,name,dir,over={})=>({id,host:a,machine:'Laptop',dir,name,isRepo:true,baseBranch:'',worktreeDefault:'inherit',defaultTool:'',defaultModel:'',hasStarterPrompt:false,note:'',position:0,createdAt:1,updatedAt:1,version:1,...over})
const projects=[project('organisation-project01','reet','/home/developer/reet')]
page.on('pageerror',e=>errors.push(e.message))
// This file's phone-width steps are about the full session chrome, so focus mode starts off, as Exit focus leaves it.
await page.addInitScript(()=>{if(localStorage.getItem('reet-terminal-layout:7:context:focus')===null)localStorage.setItem('reet-terminal-layout:7:context:focus','0')})
await context.route('**/api/**',async route=>{
 const r=route.request(),path=new URL(r.url()).pathname,method=r.method();let data={}
 if(path==='/api/v2/auth/status')data={mode:'accounts',user:{id:7,name:'Engineer',email:'engineer@example.test',role:'owner'}}
 else if(path==='/api/v2/profile'){if(method==='PATCH'){profile={...profile,...r.postDataJSON()};mutations.push({kind:'profile',...r.postDataJSON()})}data={profile}}
 else if(path==='/api/skills')data={skills:[],counts:{all:0,liked:0,active:0,archived:0}}
 else if(path==='/api/environments')data={environments:[],machines:[]}
 else if(path==='/api/tags')data={tags:[]}
 else if(path==='/api/v2/lists')data={lists:[],linkEnabled:false}
 else if(path==='/api/v2/notifications/count')data={unread:0}
 else if(path==='/api/version')data={version:'fixture',commit:'fixture'}
 else if(path==='/api/v2/terminal/machines')data={machines}
 else if(path==='/api/v2/machines/health')data={serverNow:Date.now(),machines:[],history:[]}
 else if(path==='/api/v2/terminal/sessions'){
  if(method==='GET')data={sessions};else{const body=r.postDataJSON();mutations.push({kind:'create',...body});let item=creations.get(body.requestId);if(!item){item={id:`organisation-quick-session${creations.size}`,agentId:body.agentId,title:body.title,state:'running',createdAt:Date.now(),updatedAt:Date.now(),exitCode:null,tool:body.tool??'claude'};creations.set(body.requestId,item);sessions.push(item)}if(failCreateOnce){failCreateOnce=false;return route.fulfill({status:503,json:{error:'Creation unconfirmed'}})}data=item}
 }
 else if(path==='/api/v2/folder-projects'){
  if(method==='POST'){const body=r.postDataJSON();const item=project(`organisation-project0${projects.length+1}`,body.name||body.dir.split('/').pop(),body.dir,{host:body.host,position:projects.length});projects.push(item);mutations.push({kind:'project',...body});data=item}
  else data={projects,savedWaiting:0}
 }
 else if(path.endsWith('/command-history')){historyReads++;data=savedHistory}
 else if(path.endsWith('/history'))return route.fulfill({body:'Read-only output snapshot'})
 else if(path.endsWith('/attachments')){tickets.push(path.split('/').at(-2));data={ticket:'organisation-ticket00001'}}
 else if(path==='/api/v2/terminal/commands'&&method==='GET')data={commands}
 else if(path.startsWith('/api/v2/terminal/commands')){
  if(conflict)return route.fulfill({status:409,json:{error:'This command changed in another browser.'}})
  const body=r.postDataJSON(),id=path.split('/').at(-1),old=commands.find(c=>c.id===id)
  if(method==='DELETE'){commands.splice(commands.indexOf(old),1);data={ok:true}}
  else {data={...body,id:old?.id||`command-${commands.length}`,revision:(old?.revision||0)+1};if(old)commands.splice(commands.indexOf(old),1);commands.push(data)}
 }else if(path.endsWith('/archive')){const id=path.split('/').at(-2);sessions.splice(sessions.findIndex(s=>s.id===id),1);mutations.push({kind:'archive',id});data={ok:true}}
 else if(path.endsWith('/end')||method==='PATCH'){
  const id=path.split('/').at(path.endsWith('/end')?-2:-1),body=r.postDataJSON(),item=sessions.find(s=>s.id===id)
  if(path.endsWith('/end')){item.state='end_requested';item.removeHistory=body.removeHistory;mutations.push({kind:'end',id,...body})}else{item.title=body.title;mutations.push({kind:'rename',id,...body})}data=item
 }else return route.fulfill({status:404,json:{error:`Unmocked ${path}`}})
 await route.fulfill({json:data})
})
const sockets=[];let refuseSockets=false
await context.routeWebSocket('**/api/v2/terminal/socket',socket=>{sockets.push(socket);socket.onMessage(message=>{if(typeof message==='string'){if(JSON.parse(message).ticket){if(refuseSockets){socket.close();return}socket.send('{"type":"ready"}');socket.send(Buffer.from('\x1b[2J\x1b[HWorkspace shell\r\nready> '))}}else{inputs.push(message.toString());socket.send(message)}})})
const sidebar=page.getByRole('complementary',{name:'Session navigation'}),menu=page.getByRole('menu'),pane=page.locator('.pane')
const row=name=>sidebar.locator('.session-row').filter({has:page.getByText(name,{exact:true})})
// The rest of a terminal's tools are in words in the session's menu.
async function menuTool(name){await page.getByRole('button',{name:'Session actions',exact:true}).click();await page.getByRole('dialog',{name:'Session actions',exact:true}).getByRole('button',{name,exact:true}).click()}
async function showSidebar(){if(await sidebar.count()===0)await page.getByRole('button',{name:'Sessions panel',exact:true}).click()}
// Sort and Group sit behind the panel's View options toggle, folded until asked for.
async function viewOptions(){const toggle=sidebar.getByRole('button',{name:/^View options/});if(await toggle.count()&&await toggle.getAttribute('aria-expanded')!=='true')await toggle.click()}
// Search sits behind the panel toolbar's magnifier, which opens on the field.
async function openSearch(){const button=sidebar.getByRole('button',{name:'Search sessions'});if(await button.getAttribute('aria-expanded')!=='true')await button.click()}
async function live(){await expect(pane).toHaveAttribute('data-connection-state','live')}
try{
 await page.goto(`${base}/sessions?agent=${a}&session=${sessions[0].id}`);await live()
 await expect(sidebar.getByLabel('Machine',{exact:true})).toHaveCount(0)
 await expect(sidebar.getByText('Choose multiple machines',{exact:true})).toHaveCount(0)
 await expect(sidebar.getByRole('heading',{name:'Inactive projects',exact:true})).toBeVisible()
 await expect(sidebar.getByRole('button',{name:/^reet, no live sessions/})).toBeVisible()
 await expect(sidebar.locator('.session-row')).toHaveCount(4)
 const originalTicket=tickets.at(-1)
 const addProject=sidebar.getByRole('button',{name:'Add a project',exact:true})
 await addProject.click()
 const projectDialog=page.getByRole('dialog',{name:'Add a project',exact:true})
 await expect(projectDialog).toBeVisible()
 await projectDialog.getByLabel('Folder',{exact:true}).fill('/home/developer/new-project')
 await projectDialog.getByRole('button',{name:'Add project',exact:true}).click()
 await expect(sidebar.getByRole('button',{name:/^new-project, no live sessions/})).toBeVisible()
 await expect(projectDialog).toHaveCount(0)
 expect(mutations.find(m=>m.kind==='project')).toMatchObject({host:a,dir:'/home/developer/new-project'})
 expect(tickets.at(-1)).toBe(originalTicket)
 await row('Build shell').click({button:'right'})
 await expect(menu.getByRole('menuitem',{name:'Disconnect this browser'})).toBeDisabled()
 await menu.getByRole('menuitem',{name:'Rename session'}).click()
 await page.getByLabel('Session name',{exact:true}).fill('Builder renamed')
 await page.getByRole('button',{name:'Save name',exact:true}).click()
 await expect(row('Builder renamed')).toBeVisible()
 expect(tickets.at(-1)).toBe(originalTicket)
 await row('Builder renamed').press('Shift+F10')
 await menu.getByRole('menuitem',{name:'Stop session…'}).click()
 await page.getByLabel('Remove from history when this session ends').check()
 await page.getByLabel('Remove from history by default').check()
 await page.getByRole('dialog').getByRole('button',{name:'End session',exact:true}).click()
 await expect(row('Builder renamed')).toContainText('end requested')
 expect(mutations.find(m=>m.kind==='end')).toMatchObject({id:sessions[1].id,removeHistory:true})
 await expect.poll(()=>profile.terminalRemoveOnClose).toBe(true)
 expect(tickets.at(-1)).toBe(originalTicket)
 await viewOptions();await sidebar.getByLabel('Group sessions').selectOption('none')
 await viewOptions();await sidebar.getByLabel('Sort sessions').selectOption('name')
 expect(await sidebar.locator('.session-row strong').allTextContents()).toEqual(['Alpha shell','Builder renamed','Closed shell','Zulu shell'])
 await row('Zulu shell').click({button:'right'})
 await menu.getByRole('menuitemradio',{name:'Blue',exact:true}).click()
 await menu.press('Escape')
 await viewOptions();await sidebar.getByLabel('Group sessions').selectOption('colour')
 await expect(sidebar.getByRole('heading',{name:'Blue 1'})).toBeVisible()
 await viewOptions();await sidebar.getByLabel('Group sessions').selectOption('none')
 await viewOptions();await sidebar.getByLabel('Sort sessions').selectOption('custom')
 await sidebar.getByRole('button',{name:'Actions for Zulu shell'}).dragTo(row('Alpha shell'))
 await expect(sidebar.locator('.session-row strong').first()).toHaveText('Zulu shell')
 const separator=page.getByRole('separator',{name:'Resize session navigation'}),box=await separator.boundingBox()
 await page.mouse.move(box.x+box.width/2,box.y+70);await page.mouse.down();await page.mouse.move(box.x+110,box.y+70,{steps:10});await page.mouse.up()
 await expect.poll(async()=>Math.round((await sidebar.boundingBox()).width)).toBeGreaterThan(330)
 await separator.focus();await separator.press('End');await expect(separator).toHaveAttribute('aria-valuenow','480')
 await page.reload();await live()
 await viewOptions();await expect(sidebar.getByLabel('Sort sessions')).toHaveValue('custom')
 await expect(sidebar.locator('.session-row strong').first()).toHaveText('Zulu shell')
 await expect(separator).toHaveAttribute('aria-valuenow','480')
 await row('Alpha shell').click({button:'right'});await menu.getByRole('menuitem',{name:'Stop session…'}).click()
 await expect(page.getByLabel('Remove from history when this session ends')).toBeChecked()
 await page.getByRole('button',{name:'Cancel',exact:true}).click()
 await row('Closed shell').click({button:'right'});await menu.getByRole('menuitem',{name:'Remove from history…'}).click()
 await page.getByRole('dialog').getByRole('button',{name:'Remove from history',exact:true}).click()
 await expect(row('Closed shell')).toHaveCount(0)
 await openSearch();await sidebar.getByRole('searchbox',{name:'Find sessions'}).fill('Builder')
 await expect(sidebar.locator('.session-row')).toHaveCount(1)
 await sidebar.getByRole('searchbox',{name:'Find sessions'}).fill('')
 await expect(sidebar.locator('.session-row')).toHaveCount(3)
 await row('Alpha shell').click();await live()
 await page.getByRole('button',{name:'Recent history',exact:true}).click()
 await page.getByLabel('Search command history').fill('git status')
 await expect(page.getByRole('list',{name:'Saved shell commands'}).locator('li')).toHaveCount(1)
 const beforeRecall=inputs.length
 await page.getByRole('button',{name:'Paste history command 1'}).click()
 await expect.poll(()=>inputs.slice(beforeRecall).join('')).toBe('git status')
 await menuTool('Interrupt')
 await page.getByRole('button',{name:'Recent history',exact:true}).click()
 await page.getByLabel('Search command history').fill('printf')
 const beforeRun=inputs.length
 await page.getByRole('button',{name:'Run history command 1'}).click()
 await page.getByRole('button',{name:'Cancel',exact:true}).click()
 await expect(page.getByLabel('Search command history')).toHaveValue('printf')
 expect(inputs.length).toBe(beforeRun)
 await page.getByRole('button',{name:'Run history command 1'}).click()
 await page.getByRole('button',{name:'Run command',exact:true}).click()
 await expect.poll(()=>inputs.slice(beforeRun).join('')).toBe("printf 'first'\rprintf 'second'\r")
 machines[0].capabilities.commandHistory=false
 await sidebar.getByRole('button',{name:'Refresh status',exact:true}).click()
 await page.getByRole('button',{name:'Recent history',exact:true}).click()
 await expect(page.getByRole('dialog')).toContainText('Update this machine’s reet agent')
 const legacyReads=historyReads
 await page.getByRole('button',{name:'Terminal output history →',exact:true}).click()
 await expect(page.getByRole('region',{name:'Earlier terminal output'})).toContainText('Read-only output snapshot')
 await page.getByRole('button',{name:'Back to live ↓',exact:true}).click()
 expect(historyReads).toBe(legacyReads)
 await menuTool('Appearance')
 await page.getByRole('button',{name:'Use Graphite theme'}).click()
 await expect(page.getByRole('region',{name:'Remote terminal screen',exact:true})).toHaveCSS('background-color','rgb(28, 30, 34)')
 await page.getByRole('button',{name:'Close Terminal appearance'}).click()
 if(process.env.REET_UI_SCREENSHOTS){await mkdir(process.env.REET_UI_SCREENSHOTS,{recursive:true});await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/organisation-desktop.png`})}
 await page.getByRole('button',{name:'Saved commands',exact:true}).click()
 await page.getByRole('button',{name:'Save your first command'}).click()
 await page.getByLabel('Command name').fill('Disk usage');await page.getByLabel('Saved command text').fill('df -h')
 await page.getByRole('button',{name:'Save command',exact:true}).click()
 await expect(page.getByRole('dialog').getByRole('status')).toContainText('Saved to your account.')
 const before=inputs.length
 await page.getByRole('button',{name:'Insert Disk usage'}).click()
 await expect.poll(()=>inputs.slice(before).join('')).toBe('df -h')
 await page.getByRole('button',{name:'Saved commands',exact:true}).click()
 await page.getByText('Disk usage',{exact:true}).click({button:'right'})
 await page.getByRole('menuitem',{name:'Edit command'}).click()
 await page.getByLabel('Saved command text').fill('df -h\necho reviewed')
 conflict=true;await page.getByRole('button',{name:'Save command',exact:true}).click()
 await expect(page.getByRole('alert')).toContainText('changed in another browser')
 await expect(page.getByLabel('Saved command text')).toHaveValue('df -h\necho reviewed')
 conflict=false;await page.getByRole('button',{name:'Save command',exact:true}).click()
 const beforeReview=inputs.length
 await page.getByRole('button',{name:'Insert Disk usage'}).click()
 await expect(page.getByRole('dialog')).toContainText('Paste')
 await page.getByRole('button',{name:'Cancel',exact:true}).click()
 expect(inputs.length).toBe(beforeReview)
 // The panel's own toggle sits at the top of the panel, above the project strip and the sessions list, so it keeps the same
 // place and icon whether the panel is open or closed.
 const panelCollapse=sidebar.getByRole('button',{name:'Shrink sessions to a mini rail',exact:true})
 expect((await panelCollapse.boundingBox()).y).toBeLessThan((await sidebar.getByRole('heading',{name:/^(Inactive )?projects$/i}).boundingBox()).y)
 // On a wide screen the chevron shrinks the panel to the mini rail, and the rail's own chevron closes it.
 await panelCollapse.click()
 await page.getByRole('complementary',{name:'Session rail'}).getByRole('button',{name:'Close session navigation',exact:true}).click()
 await page.reload();await live();await expect(sidebar).toHaveCount(0);await expect(page.getByRole('complementary',{name:'Session rail'})).toHaveCount(0)
 await showSidebar();await expect(sidebar.locator('.session-row')).toHaveCount(3)
 // Machine quick actions include empty machines.
 await viewOptions();await sidebar.getByLabel('Group sessions').selectOption('machine')
 const laptopGroup=sidebar.locator('.session-group').filter({has:page.getByRole('heading',{name:/^Laptop/})})
 const builderGroup=sidebar.locator('.session-group').filter({has:page.getByRole('heading',{name:/^Builder/})})
 const emptyGroup=sidebar.locator('.session-group').filter({has:page.getByRole('heading',{name:/^New machine/})})
 await expect(emptyGroup).toContainText('No sessions yet')
 await expect(builderGroup.getByRole('button',{name:'New terminal on Builder',exact:true})).toBeDisabled()
 const beforeQuickTickets=tickets.length
 await laptopGroup.getByRole('button',{name:'Actions for machine Laptop',exact:true}).click()
 await expect(menu).toHaveAccessibleName('Actions for machine Laptop')
 await menu.press('Escape');expect(tickets.length).toBe(beforeQuickTickets)
 // A press on a machine makes one shell, also where its answer was lost: the same press asks for the same one.
 const newShell=sidebar.getByRole('button',{name:'New shell on New machine',exact:true}),creates=()=>mutations.filter(item=>item.kind==='create')
 await newShell.click()
 await expect(page.getByRole('alert')).toContainText('Creation unconfirmed. That shell may not have started. Press its machine again to check the same request.')
 await expect(page.getByRole('region',{name:'New terminal session'})).toHaveCount(0)
 expect(tickets.length).toBe(beforeQuickTickets)
 await newShell.click()
 await expect.poll(()=>tickets.at(-1)).toBe([...creations.values()][0].id)
 await live()
 expect(creates()).toHaveLength(2);expect(creates()[0].agentId).toBe(c);expect(creates()[0].title).toBe('Terminal');expect(creates()[1]).toEqual(creates()[0]);expect(creations.size).toBe(1)
 // The menu's Terminal opens the form on that machine, which starts one there.
 const posts=await terminalStarts(page,body=>{const item={...sessions.at(-1),id:'organisation-form-session1',title:body.title};sessions.push(item);return item})
 await emptyGroup.getByRole('button',{name:'New terminal on New machine',exact:true}).click()
 await page.getByRole('menuitem',{name:'Terminal',exact:true}).click()
 await expect(page.getByRole('region',{name:'New terminal session'})).toBeVisible()
 await expect(page.getByLabel('Machine',{exact:true})).toHaveValue(c)
 expect(posts).toHaveLength(0)
 await page.getByRole('button',{name:'New terminal',exact:true}).click()
 await expect(page.getByRole('region',{name:'New terminal session'})).toHaveCount(0)
 await expect.poll(()=>tickets.at(-1)).toBe('organisation-form-session1')
 await live()
 expect(posts).toHaveLength(1);expect(posts[0]).toMatchObject({agentId:c,title:'Terminal',where:'machine'});expect(creates()).toHaveLength(2)
 // The collapsed sidebar can be reopened beside the terminal, theatre view gives it back, and a maximised terminal has its own way there.
 await sidebar.getByRole('button',{name:'Shrink sessions to a mini rail',exact:true}).click()
 await page.getByRole('complementary',{name:'Session rail'}).getByRole('button',{name:'Close session navigation',exact:true}).click()
 await page.getByRole('button',{name:'Sessions panel',exact:true}).click()
 await expect(sidebar).toBeVisible()
 await menuTool('Theatre view')
 await expect(sidebar).toBeHidden()
 await page.getByRole('button',{name:'Exit theatre view',exact:true}).click()
 await expect(sidebar).toBeVisible();await expect(page.locator('.workspace')).not.toHaveClass(/theatre/)
 await menuTool('Maximise')
 await page.locator('.terminal-toolbar').getByRole('button',{name:'Show sessions',exact:true}).click()
 await expect(sidebar).toBeVisible();await expect(pane).not.toHaveClass(/maximised/)
 const beforeMenuInput=inputs.length
 await page.getByRole('region',{name:'Remote terminal screen',exact:true}).click({button:'right'})
 await page.getByRole('menu',{name:'Terminal actions',exact:true}).getByRole('menuitem',{name:'Saved commands…',exact:true}).click()
 await expect(page.getByRole('dialog')).toContainText('Saved commands')
 await page.getByRole('button',{name:'Close Saved commands',exact:true}).click()
 expect(inputs.length).toBe(beforeMenuInput)
 // The Sessions page's menu targets the clicked session, with explicit stop/removal review, and never attaches to it.
 await page.goto(`${base}/sessions?view=list`)
 const listed=page.locator('main .session-row'),entry=name=>listed.filter({has:page.getByText(name,{exact:true})}).locator('a.open')
 const landingTickets=tickets.length
 // Shift+right-click keeps the browser's own menu.
 expect(await entry('Zulu shell').evaluate(element=>element.dispatchEvent(new MouseEvent('contextmenu',{button:2,shiftKey:true,bubbles:true,cancelable:true})))).toBe(true)
 await expect(menu).toHaveCount(0)
 await entry('Zulu shell').click({button:'right'})
 await page.getByRole('menuitem',{name:'Rename…',exact:true}).click()
 await page.getByLabel('Session name',{exact:true}).fill('Landing rename')
 await page.getByRole('button',{name:'Save name',exact:true}).click()
 await expect(entry('Landing rename')).toBeVisible()
 expect(mutations.filter(m=>m.kind==='rename').at(-1).id).toBe('organisation-session0004')
 await entry('Landing rename').click({button:'right'})
 await page.getByRole('menuitem',{name:'End session…',exact:true}).click()
 await expect(page.getByLabel('Remove from history when this session ends')).toBeChecked()
 await page.getByRole('button',{name:'Cancel',exact:true}).click()
 const stops=mutations.filter(m=>m.kind==='end').length
 await entry('Landing rename').click({button:'right'})
 await page.getByRole('menuitem',{name:'End session…',exact:true}).click()
 await page.getByRole('button',{name:'End session',exact:true}).click()
 await expect(listed.filter({has:page.getByText('Landing rename',{exact:true})}).locator('.word')).toHaveText('Ending')
 expect(mutations.filter(m=>m.kind==='end').length).toBe(stops+1)
 expect(mutations.filter(m=>m.kind==='end').at(-1)).toMatchObject({id:'organisation-session0004',removeHistory:true})
 expect(tickets.length).toBe(landingTickets)
 await page.goto(`${base}/sessions?agent=${a}&session=organisation-session0001`);await live();await showSidebar()
 // The cleaner panel. A section folds and stays folded after a reload; a session waiting on the person is amber in its row, and
 // its count stays on the project and on a folded group or section header, so folding never hides it.
 const fold=name=>sidebar.getByRole('button',{name:new RegExp(`^${name}`)})
 await fold('Projects').click()
 await expect(fold('Projects')).toHaveAttribute('aria-expanded','false')
 await expect(sidebar.locator('#panel-projects-list')).toHaveCount(0)
 await page.reload();await live();await showSidebar()
 await expect(fold('Projects')).toHaveAttribute('aria-expanded','false')
 await fold('Projects').click();await expect(sidebar.locator('#panel-projects-list')).toBeVisible()
 Object.assign(sessions[0],{projectId:projects[0].id,attention:'waiting',changedSinceSeen:true,pendingPermission:{permissionId:'organisation-permission1'}})
 while(projects.length<8)projects.push(project(`organisation-extra${projects.length}`,`extra${projects.length}`,`/home/developer/extra${projects.length}`))
 await page.reload();await live();await showSidebar()
 const waiting=sidebar.locator('.session-group li.needs .session-row')
 await expect(waiting).toHaveCount(1)
 await expect(waiting).toContainText('Needs you · approval')
 await expect(waiting).toHaveAccessibleName(/needs you, approval/)
 await expect(sidebar.locator('.projects li.needs .need-badge')).toHaveText('1')
 // Five projects show, with the one that needs you among them; the rest fold under Show N more.
 await expect(sidebar.locator('#panel-projects-list > li')).toHaveCount(5)
 await expect(sidebar.locator('#panel-projects-list')).toContainText('reet')
 await sidebar.getByRole('button',{name:'Show 3 more'}).click()
 await expect(sidebar.locator('#panel-projects-list > li')).toHaveCount(8)
 await sidebar.getByRole('button',{name:'Show fewer'}).click()
 await expect(sidebar.locator('#panel-projects-list > li')).toHaveCount(5)
 // Folding the group and then the section keeps the count on the header.
 await fold('Laptop').click()
 await expect(sidebar.locator('.session-group li.needs')).toHaveCount(0)
 await expect(sidebar.locator('.session-group h2 .need-badge').first()).toHaveText('1')
 await fold('Your sessions').click()
 await expect(sidebar.locator('#panel-sessions-body')).toHaveCount(0)
 // Search still opens while the section is folded, and a query shows the matches.
 await openSearch()
 await expect(sidebar.getByRole('searchbox',{name:'Find sessions'})).toBeVisible()
 await sidebar.getByRole('searchbox',{name:'Find sessions'}).fill(sessions[0].title)
 await expect(sidebar.locator('#panel-sessions-body')).toBeVisible()
 await expect(sidebar.locator('.session-row').filter({hasText:sessions[0].title})).toHaveCount(1)
 await sidebar.getByRole('searchbox',{name:'Find sessions'}).fill('')
 await expect(sidebar.locator('#panel-sessions-body')).toHaveCount(0)
 await expect(sidebar.locator('header .need-badge')).toHaveText('1')
 await page.reload();await live();await showSidebar()
 await expect(fold('Your sessions')).toHaveAttribute('aria-expanded','false')
 await fold('Your sessions').click()
 await expect(fold('Laptop')).toHaveAttribute('aria-expanded','false')
 await expect(sidebar.locator('header .need-badge')).toHaveAttribute('aria-label','1 needs you')
 // Opened but not answered: the approval still holds the person, so the row and the badges stay (the shared rule).
 Object.assign(sessions[0],{changedSinceSeen:false})
 await page.reload();await live();await showSidebar()
 await expect(sidebar.locator('.projects li.needs')).toHaveCount(1)
 await expect(sidebar.locator('.projects li.needs .need-badge')).toHaveText('1')
 await expect(sidebar.locator('header .need-badge')).toHaveText('1')
 // Answered: the server drops the approval and the agent goes back to work, so it clears here as on the bell.
 delete sessions[0].pendingPermission;Object.assign(sessions[0],{attention:'working'})
 await page.reload();await live();await showSidebar()
 await expect(sidebar.locator('li.needs')).toHaveCount(0)
 await expect(sidebar.locator('.need-badge')).toHaveCount(0)
 // An unseen failed session within the day counts in the badge too, as on the bell; once seen it does not.
 const failedShell={id:'organisation-session0009',agentId:a,title:'Failed shell',state:'exited',exitCode:2,attention:'failed',attentionSource:'terminal',tool:'claude',changedSinceSeen:true,createdAt:now-5,updatedAt:Date.now()-60*60_000}
 sessions.push(failedShell)
 await page.reload();await live();await showSidebar()
 await expect(sidebar.locator('header .need-badge')).toHaveText('1')
 await expect(sidebar.locator('header .need-badge')).toHaveAttribute('aria-label','1 needs you')
 failedShell.changedSinceSeen=false
 await page.reload();await live();await showSidebar()
 await expect(sidebar.locator('.need-badge')).toHaveCount(0)
 sessions.splice(sessions.indexOf(failedShell),1)
 await page.reload();await live();await showSidebar()
 // The agent TUI's Skills button: agent sessions only. Choosing inserts the invocation and never presses Enter; the agent owns `/`.
 const skillRows=[
  {id:'m1',name:'pdf',description:'Read and fill forms',source:'machine',agent:'claude',native:true,onMachine:true,invocation:'Use the pdf skill.'},
  {id:'m2',name:'docx-other',description:'Edit documents',source:'machine',agent:'opencode',native:false,onMachine:true,invocation:''},
  {id:'new:reet-notes',name:'reet-notes',description:'',source:'new',agent:'cursor',native:false,onMachine:true,invocation:''}]
 await page.route('**/api/v2/terminal/sessions/*/skills',route=>route.fulfill({status:200,json:{skills:skillRows,machineSeen:Date.now()-5*60_000,host:'Laptop'}}))
 const sessionMenu=page.getByRole('dialog',{name:'Session actions',exact:true}),skillsButton=sessionMenu.getByRole('button',{name:'Skills',exact:true}),openMenu=()=>page.getByRole('button',{name:'Session actions',exact:true}).click()
 const skillPicker=page.getByRole('dialog',{name:'Skills',exact:true}),skillFilter=skillPicker.getByRole('searchbox',{name:'Filter skills'})
 delete sessions[0].tool;await page.reload();await live()
 await openMenu()
 await expect(sessionMenu.getByRole('button',{name:'Prompts',exact:true})).toBeVisible()
 await expect(skillsButton).toHaveCount(0)
 sessions[0].tool='claude'
 await page.reload();await live();await openMenu()
 await expect(skillsButton).toBeEnabled()
 const beforeSkill=inputs.length
 await skillsButton.click()
 await expect(skillPicker).toBeVisible()
 // Three groups: this agent's, other agents', and New on this machine, whose row with Keep is its own listbox.
 await expect(skillPicker.getByRole('listbox')).toHaveCount(3)
 await expect(skillPicker.getByText('New on this machine',{exact:true})).toBeVisible()
 await expect(skillPicker.getByRole('button',{name:'Keep reet-notes',exact:true})).toBeVisible()
 await expect(skillPicker.getByRole('link',{name:'Review new skills on the Skills page'})).toHaveAttribute('href','/skills?review=new')
 // With a mouse too, Keep and the review link are 44 px targets.
 for(const target of [skillPicker.getByRole('button',{name:'Keep reet-notes',exact:true}),skillPicker.getByRole('link',{name:'Review new skills on the Skills page'})])expect((await target.boundingBox()).height).toBeGreaterThanOrEqual(44)
 // A failed read offers Retry, a 44 px target with a mouse too, which reads the list again.
 await page.keyboard.press('Escape')
 let failSkills=1
 const failOnce=route=>failSkills-->0?route.fulfill({status:500,json:{error:'Skills could not be read just now.'}}):route.fallback()
 await page.route('**/api/v2/terminal/sessions/*/skills',failOnce)
 await menuTool('Skills')
 const retrySkills=skillPicker.getByRole('button',{name:'Retry',exact:true})
 await expect(retrySkills).toBeVisible()
 expect((await retrySkills.boundingBox()).height).toBeGreaterThanOrEqual(44)
 await retrySkills.click()
 await expect(skillPicker.getByRole('listbox')).toHaveCount(3)
 await page.unroute('**/api/v2/terminal/sessions/*/skills',failOnce)
 await skillFilter.fill('pd')
 await skillPicker.getByRole('option',{name:/pdf/}).click()
 await expect(skillPicker).toHaveCount(0)
 await expect.poll(()=>inputs.slice(beforeSkill).join('')).toBe('Use the pdf skill.')
 expect(inputs.slice(beforeSkill).join('')).not.toMatch(/[\r\n]/)
 // Typing `/` in the terminal reaches the agent as `/` and opens nothing.
 const beforeSlash=inputs.length
 await page.getByRole('region',{name:'Remote terminal screen',exact:true}).click()
 await page.keyboard.type('/')
 await expect.poll(()=>inputs.slice(beforeSlash).join('')).toBe('/')
 await expect(skillPicker).toHaveCount(0)
 // Rows for another agent, or new on this machine for another agent, are disabled and send nothing; Escape closes the picker and sends nothing.
 const beforeRows=inputs.length
 await menuTool('Skills')
 for(const name of ['docx-other','reet-notes']){
  const rowItem=skillPicker.getByRole('option',{name:new RegExp(name)})
  await expect(rowItem).toHaveAttribute('aria-disabled','true')
  await rowItem.click({force:true});await rowItem.focus();await page.keyboard.press('Enter')
  await expect(skillPicker).toBeVisible()
 }
 await skillFilter.focus();await page.keyboard.press('Escape')
 await expect(skillPicker).toHaveCount(0)
 expect(inputs.length).toBe(beforeRows)
 // Keep, from the agent TUI's picker: the same panel as Gaffer's. It keeps this machine's copy through reet, and nothing reaches
 // the terminal socket.
 const newCq={id:'new:cq',name:'cq',description:'',source:'new',agent:'claude',native:true,onMachine:true,invocation:'Use the cq skill.'}
 const nativePdf={id:'m9',name:'pdf',description:'Read and fill forms',source:'machine',agent:'claude',native:true,onMachine:true,invocation:'Use the pdf skill.'}
 let keepRows=[nativePdf,newCq]
 const keeps=[]
 const keepSkillsRoute=route=>route.fulfill({status:200,json:{skills:keepRows,machineSeen:Date.now()-5*60_000,host:'Laptop',agentId:a}})
 await page.route('**/api/v2/terminal/sessions/*/skills',keepSkillsRoute)
 await page.route('**/api/v2/skills/new',route=>{
  if(route.request().method()!=='POST')return route.fulfill({status:200,json:{newOnMachines:[]}})
  keeps.push(route.request().postDataJSON());keepRows=[nativePdf,{...nativePdf,id:'local/cq',name:'cq',invocation:'Use the cq skill.'}]
  return route.fulfill({status:200,json:{items:['item-cq']}})
 })
 const beforeKeep=inputs.length
 await menuTool('Skills')
 await expect(skillPicker.getByRole('button',{name:/^Install/})).toHaveCount(0)
 await skillPicker.getByRole('button',{name:'Keep cq',exact:true}).click()
 const keepPanel=skillPicker.getByRole('region',{name:'Keep cq'})
 await expect(keepPanel.getByText("reet keeps Laptop's copy of cq in your library and puts it on machines that follow your library.")).toBeVisible()
 expect(keeps).toEqual([])
 await keepPanel.getByRole('button',{name:'Keep',exact:true}).click()
 await expect(keepPanel).toHaveCount(0)
 await expect(skillPicker.getByText('Kept cq · going on machines that follow your library')).toBeVisible()
 expect(keeps).toEqual([{names:['cq'],action:'keep',from:a}])
 await expect(skillPicker.getByRole('button',{name:'Keep cq',exact:true})).toHaveCount(0)
 await expect(skillPicker.getByText('On this machine for Claude')).toBeVisible()
 // The whole flow wrote nothing to the terminal: Keep goes through reet, not through the agent's input.
 expect(inputs.length).toBe(beforeKeep)
 await skillFilter.focus();await page.keyboard.press('Escape')
 await expect(skillPicker).toHaveCount(0)
 expect(inputs.length).toBe(beforeKeep)
 await page.unroute('**/api/v2/terminal/sessions/*/skills',keepSkillsRoute)
 // The socket drops while the picker is open: a pick inserts nothing and says so, and the button is disabled with a reason.
 await menuTool('Skills')
 await expect(skillPicker.getByRole('option',{name:/pdf/})).toBeVisible()
 refuseSockets=true;sockets.at(-1).close()
 await expect(pane).not.toHaveAttribute('data-connection-state','live')
 const beforeDrop=inputs.length
 await skillPicker.getByRole('option',{name:/pdf/}).click()
 await expect(skillPicker).toHaveCount(0)
 await expect(pane.getByRole('status').filter({hasText:'Connection changed. Open Skills again after reconnecting; nothing was inserted.'})).toBeVisible()
 expect(inputs.length).toBe(beforeDrop)
 await openMenu()
 await expect(skillsButton).toBeDisabled()
 await expect(skillsButton).toHaveAttribute('title',/connected|Reconnect/)
 await page.keyboard.press('Escape');await expect(sessionMenu).toHaveCount(0)
 refuseSockets=false
 await page.setViewportSize({width:390,height:844});await showSidebar()
 expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
 if(process.env.REET_UI_SCREENSHOTS){await mkdir(process.env.REET_UI_SCREENSHOTS,{recursive:true});await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/organisation-phone.png`})}
 expect(errors).toEqual([])
 console.log('Session organisation passed: immutable cross-machine context actions, pending close/removal preference, sorting/grouping, colours, drag ordering, resize/collapse persistence, themes and guarded command insertion.')
}finally{await browser.close()}

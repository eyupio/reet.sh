import { chromium, expect } from '@playwright/test'
import { setTimeout as wait } from 'node:timers/promises'
import { modelList, modelFavourites } from './helpers/workspace.mjs'
import { serveStarts } from './helpers/starts.mjs'
// Start an agent: the dialog from the Terminals workspace and from a machine card, against synthetic API responses. Every
// start and create the page sends is recorded, so what was sent (and that nothing was sent) is checked against the words.
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173'
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const context=await browser.newContext({viewport:{width:1360,height:900}})
// The project-specific launch cases exercise an explicitly expanded rail.
await context.addInitScript(()=>{if(localStorage.getItem('reet.rail.collapsed')===null)localStorage.setItem('reet.rail.collapsed','0')})
const page=await context.newPage()
const errors=[],posts=[],unmocked=[],urls=[]
page.on('pageerror',e=>errors.push(e.message))
// This file's phone-width steps use the workspace toolbar, so focus mode starts off, as Exit focus leaves it.
await page.addInitScript(()=>{if(localStorage.getItem('reet-terminal-layout:1:context:focus')===null)localStorage.setItem('reet-terminal-layout:1:context:focus','0')})
page.on('framenavigated',f=>{if(f===page.mainFrame())urls.push(f.url())})
const deferred=()=>{let resolve;const promise=new Promise(r=>resolve=r);return{promise,resolve}}

// Server state.
const A='connector-laptop000000001',B='connector-oldbox00000001',C='connector-spare000000001'
const HOME_A='/home/dev',SITE='/home/dev/work/site'
let authMode='accounts',viewer=false,machinesFail=false,theme='light',machineReads=0
const account={yolo:true},folderProjects=[],sessions=[]
let profileDefaults={},modelsFail=false,favourites=[],baseHold=null,baseAnswer={base:'main',relation:'same',local:'a'.repeat(40),start:'a'.repeat(40)}
const saveProjects=(...all)=>folderProjects.splice(0,Infinity,...all)
const tmachines=[
 {agentId:A,host:'dev-laptop',ready:true,serverEnabled:true,capabilities:{protocolVersion:1,os:'linux',osUser:'dev',terminalEnabled:true,terminalControl:true,healthEnabled:true,readiness:'ready',launch:true,agentsV2:true,models:true,worktree:true,acpWorktree:true,with:true,browse:true,tools:['claude','codex','gemini','cline']}},
 // An older connector: no launch capability. The tools list is there only to show that it is not enough on its own.
 {agentId:B,host:'old-box',ready:true,serverEnabled:true,capabilities:{protocolVersion:1,os:'linux',osUser:'old',terminalEnabled:true,terminalControl:true,healthEnabled:true,readiness:'ready',tools:['claude']}},
 {agentId:C,host:'spare-box',ready:false,serverEnabled:true,capabilities:{protocolVersion:1,os:'linux',osUser:'spare',terminalEnabled:true,terminalControl:true,healthEnabled:true,readiness:'ready',launch:true,tools:['claude']}},
]
const now=Date.now()
const PROJECT_ID='fp1',PROJECT_DIR=SITE
const projectFixture=()=>({id:PROJECT_ID,host:A,machine:'dev-laptop',dir:PROJECT_DIR,name:'Site',isRepo:true,baseBranch:'',worktreeDefault:'inherit',colour:'',defaultTool:'cline',defaultModel:'anthropic/claude-sonnet-4-5',defaultEffort:'high',hasStarterPrompt:false,note:'',position:0,createdAt:now,updatedAt:now,version:1})
const scope=(host,project,id)=>({id,host,name:host,kind:'agent',agent:'claude',project,complete:true,scannedAt:now,lastSeen:now,skills:[],skillCount:1,os:'linux',arch:'amd64',version:'dev'})
// Folders the machines reported: one project twice (with a trailing slash), one relative path that is never offered, and another machine's.
const scopes=[scope('dev-laptop',SITE,'s1'),scope('dev-laptop',SITE+'/','s2'),scope('dev-laptop','work/relative','s3'),scope('dev-laptop','','s4'),scope('old-box','/srv/old','s5'),scope('spare-box','/srv/spare','s6')]
const machinesOf=()=>{const by=new Map();for(const s of scopes)by.set(s.host,[...(by.get(s.host)??[]),s]);return[...by].map(([host,groups])=>({host,groups,skillCount:1}))}
const agents=[A,B,C].map((id,i)=>({id,host:tmachines[i].host,version:'dev',paused:false,autoUpdate:false,lastSeen:Date.now()}))
const machineSkillReads=[]
let machineSkillAnswer={skills:[],missing:[],host:'dev-laptop',machineSeen:1}
const librarySkill=name=>({id:`lib/${name}`,source:'reet',slug:name,sourceType:'local',url:'',name,description:`About ${name}.`,notes:'',installs:0,installsWeek:0,trend:[],liked:false,status:'active',bookmarked:false,used:false})
const GH_PROJECT={id:'fp-gh',host:A,machine:'dev-laptop',dir:'/home/dev/reet/repos/acme/site',name:'site',isRepo:true,baseBranch:'main',worktreeDefault:'inherit',colour:'',defaultTool:'',defaultModel:'',defaultEffort:'',defaultYolo:false,hasStarterPrompt:false,note:'',position:9,createdAt:now,updatedAt:now,version:1,origin:'acme/site',cloned:true}
// How the next start is refused, for what the server's own checks do not come to here: a queue of {status, json}.
const refused=[]
const server=await serveStarts(page,{machines:tmachines,projects:folderProjects,sessions,account,onpost:()=>refused.shift()})
page.on('request',req=>{if(req.method()==='POST'&&/\/terminal\/(starts|sessions)$/.test(req.url()))posts.push(req.postData())})
const launchEvent={id:7,at:now,source:'ui',action:'terminal-launch',detail:JSON.stringify({machine:A,host:'dev-laptop',tool:'claude',model:'opus',dir:SITE})}

await page.route('**/api/**',async route=>{
 const req=route.request(),path=new URL(req.url()).pathname,method=req.method()
 let data={}
 if(path.startsWith('/api/v2/terminal/starts')||path==='/api/v2/terminal/sessions'&&method==='GET')return route.fallback()
 if(path==='/api/v2/auth/status')data=authMode==='accounts'?{mode:'accounts',setupRequired:false,bootstrapRequired:false,user:{id:1,name:'Operator',email:'operator@example.test',role:viewer?'viewer':'owner'}}:{mode:authMode,setupRequired:false,bootstrapRequired:false}
 else if(path==='/api/v2/profile')data={user:{id:1,name:'Operator',email:'operator@example.test',role:viewer?'viewer':'owner'},profile:{theme,shelfView:'list',...profileDefaults},sessionCount:1,accounts:authMode==='accounts'}
 else if(path==='/api/v2/profile/model-favourites'){
  if(method==='POST'){const b=req.postDataJSON();if(!favourites.some(f=>f.tool===b.tool&&f.model===b.model))favourites=[...favourites,b];data=modelFavourites(favourites)}
  else if(method==='DELETE'){const u=new URL(req.url()),t=u.searchParams.get('tool'),m=u.searchParams.get('model');favourites=favourites.filter(f=>!(f.tool===t&&f.model===m));return route.fulfill({status:204,body:''})}
  else data=modelFavourites(favourites)
 }
 else if(path===`/api/v2/machines/${A}/skills`){machineSkillReads.push(new URL(req.url()).search);data=machineSkillAnswer}
 else if(/^\/api\/v2\/machines\/[^/]+\/skills$/.test(path))data={skills:[],host:'',machineSeen:1}
 // A skill written and never published is listed only when the request carries library=1.
 else if(path==='/api/skills')data={skills:new URL(req.url()).searchParams.get('library')==='1'?[librarySkill('pdf'),librarySkill('draft-only'),librarySkill('review')]:[librarySkill('pdf')],counts:{all:3,active:0,archived:0}}
 else if(path==='/api/v2/terminal/prompts')data={prompts:[{id:'prompt-codex',title:'Codex review',description:'',body:'Review the current change.',category:'',tool:'codex',model:'gpt-5-codex',effort:'medium',revision:1,createdAt:now,updatedAt:now}]}
 else if(path==='/api/environments')data={environments:scopes,machines:machinesOf()}
 else if(path==='/api/tags')data={tags:[]}
 else if(path==='/api/v2/lists')data={lists:[],linkEnabled:false}
 else if(path==='/api/v2/sync')data={environments:scopes,machines:machinesOf(),agents,targets:[],jobs:[]}
 else if(path==='/api/v2/machines/health')data={serverNow:Date.now(),machines:[]}
 else if(path==='/api/v2/setup/fleet/batches/active')data=null
 else if(path==='/api/v2/setup/profiles')data={profiles:[]}
 else if(path==='/api/v2/folder-projects/github-repos')data={repos:[{name:'acme/site',private:true,pushedAt:Math.floor(Date.now()/1000)-3600},{name:'acme/docs',private:false,pushedAt:0}],more:false}
 // The project's own read arrives late, so a start that did not wait for it would miss the project's defaults.
 else if(path==='/api/v2/folder-projects/'+GH_PROJECT.id){await new Promise(r=>setTimeout(r,600));data=GH_PROJECT}
 else if(path==='/api/v2/folder-projects')data={projects:folderProjects,savedWaiting:0}
 else if(path==='/api/v2/folder-projects/'+PROJECT_ID&&folderProjects.length)data=folderProjects.find(p=>p.id===PROJECT_ID)
 else if(/^\/api\/v2\/machines\/[^/]+\/browse$/.test(path)){
  const at=new URL(req.url()).searchParams.get('path')||HOME_A
  const entries=at===HOME_A?[{name:'work',dir:true,repoRoot:false,hidden:false}]:at===HOME_A+'/work'?[{name:'site',dir:true,repoRoot:true,hidden:false}]:[]
  data={path:at,home:HOME_A,parent:at==='/'?'/':at.slice(0,at.lastIndexOf('/'))||'/',repo:at===SITE?'root':'none',repoTop:'',entries,more:false,partial:false,scanned:entries.length,omitted:0}
 }
 else if(/^\/api\/v2\/machines\/[^/]+\/models$/.test(path)){const tool=new URL(req.url()).searchParams.get('tool')??'';if(modelsFail)return route.fulfill({status:500,json:{error:'models are unavailable'}});data=modelList({tool})}
 else if(/^\/api\/v2\/machines\/[^/]+\/models\/refresh$/.test(path)&&method==='POST'){const b=req.postDataJSON();data=modelList({tool:b.tool??''})}
 else if(path==='/api/v2/terminal/machines'){machineReads++;if(machinesFail)return route.fulfill({status:503,json:{error:'terminal machine is reconnecting; retry after it reconnects'}});data={machines:tmachines}}
 else if(path==='/api/v2/terminal/status')data={available:true,configured:true,reason:''}
 else if(path==='/api/v2/notifications/count')data={unread:0}
 else if(path==='/api/version')data={version:'v1.2.3',commit:'fixture'}
 else if(path==='/api/events')data={events:[launchEvent]}
 else if(path.endsWith('/attachments'))data={ticket:'fixture-ticket00000000000'}
 else if(path.endsWith('/history'))return route.fulfill({body:''})
 else if(path.endsWith('/command-history'))data={entries:[],sources:[],truncated:false,skipped:0}
 else if(path==='/api/v2/settings/yolo')data={allowed:account.yolo,changedBy:'Sam'}
 // The base check answers only while a check holds it, so the dialog can be looked at as it waits.
 else if(baseHold&&path===`/api/v2/machines/${A}/base-check`){await baseHold;if(baseAnswer.code)return route.fulfill({status:422,json:baseAnswer});data=baseAnswer}
 else{unmocked.push(`${method} ${path}`);return route.fulfill({status:404,json:{error:`Unmocked ${path}`}})}
 await route.fulfill({json:data})
})
await page.routeWebSocket('**/api/v2/terminal/socket',socket=>{socket.onMessage(m=>{if(typeof m==='string'&&JSON.parse(m).ticket)socket.send('{"type":"ready"}')})})
// Every write to browser storage and every URL the page sets for itself is recorded from before the page loads, and kept by
// the fixture across page loads (a later write cannot hide an earlier one).
const storageWrites=[]
await page.exposeFunction('__recordStorage',(op,key,value)=>{storageWrites.push(`${op} ${key} ${value}`)})
// This check starts a plain terminal from a machine's header, which the Machine grouping shows; Project is the default now. Seeded before the recorder below, so it is not counted as a write.
await page.addInitScript(()=>{try{localStorage.setItem('reet-terminal-layout:1:sessions',JSON.stringify({group:'machine'}))}catch{/* optional */}})
await page.addInitScript(()=>{
 window.__storageCalls=[]
 for(const op of ['setItem','removeItem','clear']){const original=Storage.prototype[op];Storage.prototype[op]=function(...args){window.__storageCalls.push({op,key:String(args[0]??''),value:String(args[1]??'')});window.__recordStorage(op,String(args[0]??''),String(args[1]??''));return original.apply(this,args)}}
 // IndexedDB: opening or deleting a database and every write to a store, so an existing database cannot be written unseen.
 for(const op of ['open','deleteDatabase']){const original=IDBFactory.prototype[op];IDBFactory.prototype[op]=function(...args){window.__recordStorage('idb-'+op,String(args[0]??''),'');return original.apply(this,args)}}
 for(const op of ['put','add','delete','clear']){const original=IDBObjectStore.prototype[op];IDBObjectStore.prototype[op]=function(...args){let value='';try{value=JSON.stringify(args)}catch{value=String(args[0])}window.__recordStorage('idb-'+op,this.name,value);return original.apply(this,args)}}
 window.__urls=[]
 for(const op of ['pushState','replaceState']){const original=history[op].bind(history);history[op]=(state,title,url)=>{window.__urls.push(String(url??''));return original(state,title,url)}}
})

// A switch for the pointer type, so the same page can check the mouse popover and the touch bottom sheet without a new fixture.
await page.addInitScript(()=>{
 window.__forceTouch=false
 const original=window.matchMedia.bind(window)
 window.matchMedia=query=>{
  const list=original(query)
  if(query!=='(pointer: coarse)')return list
  return new Proxy(list,{get(target,prop){if(prop==='matches')return window.__forceTouch;const value=target[prop];return typeof value==='function'?value.bind(target):value}})
 }
})

const dialog=()=>page.getByRole('region',{name:'Start an agent',exact:true})
const parts=d=>({
 project:d.getByRole('combobox',{name:'Project',exact:true}),
 machine:d.getByRole('combobox',{name:'Machine',exact:true}),
 model:d.getByRole('button',{name:/^Model:/}),
 folder:d.getByRole('combobox',{name:'Folder',exact:true}),
 path:d.getByRole('textbox',{name:'Folder path',exact:true}),
 effort:d.getByRole('combobox',{name:'Thinking',exact:true}),
 prompt:d.getByRole('textbox',{name:/^Opening prompt/}),
 agent:d.getByRole('combobox',{name:'Agent',exact:true}),
 agentWhy:d.getByRole('combobox',{name:'Agent',exact:true}),
 opt:name=>d.getByRole('combobox',{name:'Agent',exact:true}).locator('option').filter({hasText:new RegExp('^'+name.replace(/[.*+?^${}()|[\]\\]/g,'\\$&')+'( ·|$)')}),
 pick:name=>d.getByRole('combobox',{name:'Agent',exact:true}).selectOption({label:name}),
 chosen:name=>expect(d.getByRole('combobox',{name:'Agent',exact:true}).locator('option:checked')).toHaveText(new RegExp('^'+name+'( ·.*)?$')),
 status:d.locator('p.status[role="status"]'),
 plan:d.getByRole('list',{name:'What happens when you press Start',exact:true}).locator('.what'),
 kept:d.getByText('The prompt is kept with the session record and is visible to other users of that machine in its process list.',{exact:true}),
 trust:d.getByRole('checkbox',{name:/^I trust this folder/}),
 count:d.locator('.count'),
 start:d.getByRole('button',{name:'Start',exact:true}),
 retry:d.getByRole('button',{name:'Try the same request again',exact:true}),
 starting:d.getByRole('button',{name:'Starting…',exact:true}),
 close:d.locator('header').getByRole('button',{name:'← Back',exact:true}),
 notListed:d.getByRole('button',{name:'Add a machine',exact:true}),
})
const escapeRe=text=>text.replace(/[.*+?^${}()|[\]\\]/g,'\\$&')
// The shared picker's list, opened from the dialog's Model button.
const openModel=async d=>{await parts(d).model.click();const list=page.getByRole('listbox',{name:'Model'});await expect(list).toBeVisible();return list}
const pickModel=async(d,label)=>{const list=await openModel(d);await list.getByRole('option',{name:new RegExp('^'+escapeRe(label))}).click();await expect(list).toBeHidden()}
const pickOtherModel=async(d,value)=>{const list=await openModel(d);await list.getByRole('option',{name:'Other…',exact:true}).click();await page.getByRole('textbox',{name:'Model name',exact:true}).fill(value);await page.getByRole('button',{name:'Use',exact:true}).click();await expect(list).toBeHidden()}
const sidebarEntry=()=>page.locator('#terminal-sessions').getByRole('button',{name:'Start a new session',exact:true})
const card=host=>page.locator('article').filter({has:page.getByRole('heading',{name:host,exact:true})})
const cardEntry=host=>card(host).getByRole('button',{name:'Start an agent',exact:true})
// A round trip through the page, so every handler that a key or click started has finished before the next check.
const settle=()=>page.evaluate(()=>fetch('/api/version').then(r=>r.status))
// The form submitted without its button, as a second press would: proves the dialog's own guard, not just a disabled button.
const submitAgain=d=>d.locator('form').evaluate(f=>f.requestSubmit())
const body=i=>JSON.parse(posts.at(i))
/** The page of the start that was posted last is open. It is let go of then, as only so many may be under way. */
let landedOn=''
const landed=async()=>{
 await expect.poll(()=>posts.length&&body(-1).requestId!==landedOn).toBe(true)
 const {requestId,agentId}=body(-1)
 landedOn=requestId
 await expect.poll(()=>['view','agent','start'].map(name=>new URL(page.url()).searchParams.get(name))).toEqual(['terminal',agentId,requestId])
 await expect(page.locator('.start-steps')).toBeVisible()
 await expect(dialog()).toHaveCount(0)
 server.step(requestId,{state:'stopped'})
}
const LOST="We didn't hear back, so the agent may have started. Check your sessions before starting another. If you close this and start again, a second agent may start."
const LONG='a'.repeat(7998)+'é'
const secrets=['fix the failing build please',LONG.slice(0,40),'opus-4.1','gpt-5-codex',SITE,'/home/dev/typed']
const texts=async d=>{const t=await d.innerText();expect(t).not.toMatch(/verified|healthy/i);return t}
// While a request is in flight or its outcome is unknown, nothing that would change the request can be touched.
const locked=async p=>{
 for(const field of [p.machine,p.model,p.folder,p.prompt,p.agent])await expect(field).toBeDisabled()
 for(const field of [p.effort,p.path])if(await field.count())await expect(field).toBeDisabled()
}
// The project is a required choice. A start that is not opened from a project must choose No project before the folder
// fields appear; this helper does that, leaving the machine selection as the entry point supplied it.
const useFolder=async d=>{const p=parts(d);if(await p.folder.count()===0){await p.project.selectOption({label:'No project: start in a folder'});await expect(p.folder).toBeVisible()}}
const openFromSidebar=async(folder=true)=>{await sidebarEntry().click();await page.getByRole('region',{name:'New session',exact:true}).getByRole('button',{name:'Agent session',exact:true}).click();const d=dialog();await expect(d).toBeVisible();if(folder)await useFolder(d);return d}
const openFromCard=async(host,folder=true)=>{await cardEntry(host).click();const d=dialog();await expect(d).toBeVisible();if(folder)await useFolder(d);return d}

try{
 // A prompt may suggest another default agent, but its model/effort must survive the agent rekey.
 // A model the person already picked also anchors that agent; template suggestions cannot reset it.
 for(const chosenField of ['', 'model', 'effort']){
  await page.goto(`${base}/sessions?agent=${A}`)
  await expect(sidebarEntry()).toBeEnabled()
  const suggested=await openFromSidebar(),fields=parts(suggested)
  if(chosenField==='model')await pickOtherModel(suggested,'opus-4.1')
  if(chosenField==='effort')await fields.effort.selectOption('high')
  await suggested.getByRole('button',{name:'Use a prompt',exact:true}).click()
  const picker=page.getByRole('dialog',{name:'Use a prompt',exact:true})
  await expect(picker).toBeVisible()
  await picker.getByRole('button',{name:'Insert prompt',exact:true}).click()
  await expect(picker).toHaveCount(0)
  await fields.chosen(chosenField?'Claude Code':'Codex')
  await expect(fields.model).toHaveAccessibleName(`Model: ${chosenField==='model'?'opus-4.1':chosenField?'Agent default':'gpt-5-codex'}`)
  // Codex's terminal interface takes a thinking level (a config override), so the selector is there, on the agent default.
  if(!chosenField)await expect(fields.effort).toHaveCount(1)
  if(chosenField==='effort')await expect(fields.effort).toHaveValue('high')
  expect(posts).toEqual([])
  await fields.close.click()
 }
 // A backslash token in the opening prompt opens the same prompts inline: Escape shuts the menu until the token is gone, Enter inserts.
 {
  await page.goto(`${base}/sessions?agent=${A}`)
  await expect(sidebarEntry()).toBeEnabled()
  const inline=await openFromSidebar(),field=parts(inline).prompt,menu=inline.getByRole('dialog',{name:'Saved prompts'})
  await field.pressSequentially('\\Cod')
  await expect(menu.getByRole('option',{name:/Codex review/})).toBeVisible()
  await field.press('Escape')
  await expect(menu).toHaveCount(0)
  await expect(inline).toBeVisible()
  await field.fill('')
  await field.pressSequentially('\\Cod')
  await field.press('Enter')
  await expect(menu).toHaveCount(0)
  await expect(field).toHaveValue('Review the current change.')
  await parts(inline).close.click()
 }
 // Use a prompt and Use a skill work before a project or machine is chosen: both only put text into the prompt.
 {
  await page.goto(`${base}/sessions`)
  await expect(sidebarEntry()).toBeEnabled()
  const bare=await openFromSidebar(false),bp=parts(bare)
  await expect(bp.project).toHaveValue('')
  await expect(bp.machine).toHaveValue('')
  await expect(bp.agent).toHaveValue('')
  await bare.getByRole('button',{name:'Use a prompt',exact:true}).click()
  const quick=page.getByRole('dialog',{name:'Use a prompt',exact:true})
  await expect(quick).toBeVisible()
  await quick.getByRole('button',{name:'Insert prompt',exact:true}).click()
  await expect(quick).toHaveCount(0)
  await expect(bp.prompt).toHaveValue('Review the current change.')
  await bare.getByRole('button',{name:'Use a skill',exact:true}).click()
  const skills=page.getByRole('listbox',{name:'Skill',exact:true})
  await expect(skills.getByRole('option').filter({hasText:'pdf'})).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(skills).toHaveCount(0)
  await bp.prompt.fill('')
  await bp.close.click()
 }
 // ── From the Terminals workspace: the machine you came from is preselected, the project is still a deliberate choice. ──
 await page.goto(`${base}/sessions?agent=${A}`)
 await expect(sidebarEntry()).toBeEnabled()
 let d=await openFromSidebar(false),p=parts(d)
 await expect(p.machine).toHaveValue(A)
 await expect(p.project).toHaveValue('')
 await expect(p.project).toBeFocused()
 await expect(p.start).toBeDisabled()
 await expect(d.locator('p.reason')).toContainText('Choose a project')
 await useFolder(d)
 await texts(d)
 // Agents: what the machine reports, the rest listed and disabled with the reason.
 await p.chosen('Claude Code')
 await expect(p.opt('Codex')).toBeEnabled()
 // The machine still reports the retired agent in its tools: it is never offered.
 await expect(p.opt('Gemini CLI')).toHaveCount(0)
 await expect(p.opt('Cline')).toBeEnabled()
 await expect(p.opt('OpenCode')).toBeDisabled()
 await expect(p.agentWhy).toContainText('OpenCode · Not installed on dev-laptop')
 await expect(p.agentWhy).not.toContainText('Claude Code ·')
 // Claude Code's Gaffer adapter: a machine that reports it missing says what to install; with it available, or with nothing
 // reported, the dialog is silent.
 await expect(d.locator('p.chat-adapter')).toHaveCount(0)
 const reopen=async(name='Claude Code')=>{await page.goto(`${base}/sessions?agent=${A}`);await expect(sidebarEntry()).toBeEnabled();d=await openFromSidebar(false);p=parts(d);await useFolder(d);await texts(d);if(name!=='Claude Code')await p.pick(name);await p.chosen(name)}
 const claudeCaps=tmachines[0].capabilities
 claudeCaps.acp=true;claudeCaps.acpAgents=[{tool:'claude',adapter:'claude-agent-acp',state:'missing',minimumVersion:'0.99.1'}]
 await reopen()
 await expect(d.locator('p.chat-adapter')).toContainText('npm install --global @agentclientprotocol/claude-agent-acp@0.99.1')
 await expect(d.locator('p.chat-adapter')).toContainText('dev-laptop')
 claudeCaps.acpAgents=[{tool:'claude',adapter:'claude-agent-acp',state:'available',minimumVersion:'0.99.1',approval:true}]
 await reopen()
 await expect(d.locator('p.chat-adapter')).toHaveCount(0)
 // Codex has the same hint with its own adapter, and one agent's missing adapter is never shown for another.
 claudeCaps.acpAgents=[{tool:'codex',adapter:'codex-acp',state:'missing',minimumVersion:'2.6.0'}]
 await reopen('Codex')
 await expect(d.locator('p.chat-adapter')).toContainText('npm install --global @agentclientprotocol/codex-acp@2.13.0')
 await expect(d.locator('p.chat-adapter')).toContainText('Codex is installed on dev-laptop')
 claudeCaps.acpAgents=[{tool:'claude',adapter:'claude-agent-acp',state:'missing',minimumVersion:'0.99.1'}]
 await reopen('Codex')
 await expect(d.locator('p.chat-adapter')).toHaveCount(0)
 delete claudeCaps.acp;delete claudeCaps.acpAgents
 await reopen()
 // The reason is text to read, not a disabled control: it is not faded (an axe scan found it below contrast when it was).
 expect(await p.agentWhy.evaluate(el=>{let o=1;for(let n=el;n&&n.tagName!=='DIALOG';n=n.parentElement)o*=Number(getComputedStyle(n).opacity);return o})).toBe(1)
 // Machines: every machine listed; the one not ready cannot be chosen.
 await expect(p.machine.locator('option')).toHaveText(['dev-laptop','old-box','spare-box · not ready'])
 await expect(p.machine.locator(`option[value="${C}"]`)).toBeDisabled()
 // Model: the shared picker, with the agent default, the machine's list by provider and Other…: a whole list leaves no room for reet's suggestions.
 let list=await openModel(d)
 await expect(list.getByRole('option',{name:/^Agent default/})).toBeVisible()
 await expect(list.getByRole('group',{name:'On dev-laptop · anthropic'}).getByRole('option',{name:'anthropic/claude-sonnet-4-5'})).toBeVisible()
 await expect(list.getByRole('group',{name:'On dev-laptop · openai'}).getByRole('option',{name:'openai/gpt-5'})).toBeVisible()
 await expect(list.getByRole('group',{name:'reet’s suggestions'})).toHaveCount(0)
 await expect(list.getByRole('option',{name:'Other…',exact:true})).toBeVisible()
 await page.keyboard.press('Escape')
 await expect(list).toBeHidden()
 await expect(p.model).toBeFocused()
 await p.pick('Codex')
 list=await openModel(d)
 await expect(list.getByRole('option',{name:'openai/gpt-5',exact:true})).toBeVisible()
 await page.keyboard.press('Escape')
 await p.pick('Claude Code')
 // Folders: home first, each reported project once, never a relative path or another machine's.
 await expect(p.folder.locator('option')).toHaveText(['Home folder',SITE,'Type a path…'])
 // The steps a start will go through. Skills arrive by themselves only in a new VM, so this one has no such step.
 await expect(p.plan).toHaveText(['dev-laptop','Home folder','Claude Code, in a terminal'])
 await expect(p.kept).toHaveCount(0)
 await p.folder.selectOption(SITE)
 await expect(p.plan).toHaveText(['dev-laptop',SITE,'Claude Code, in a terminal'])

 // A machine that can list its folders offers the live browser beside the typed path, and a folder picked there fills the choice.
 await expect(p.folder.locator('option')).toHaveText(['Home folder',SITE,'Type a path…'])
 await p.folder.selectOption('')
 await d.getByRole('button',{name:'Browse…',exact:true}).click()
 const folderBrowser=d.getByRole('region',{name:'Folders on dev-laptop',exact:true})
 await expect(folderBrowser).toBeVisible()
 await folderBrowser.getByRole('list',{name:'Folders in ~',exact:true}).getByRole('button',{name:'work',exact:true}).click()
 await folderBrowser.getByRole('list',{name:'Folders in work',exact:true}).getByRole('button',{name:/^site/}).click()
 await expect(folderBrowser.getByText(/\/home\/dev\/work\/site/)).toBeVisible()
 await folderBrowser.getByRole('button',{name:'Use this folder',exact:true}).click()
 await expect(p.folder).toHaveValue(SITE)
 await expect(folderBrowser).toHaveCount(0)

 // Other… opens the same field as before, checked against the character rule before Use sends it.
 list=await openModel(d)
 await list.getByRole('option',{name:'Other…',exact:true}).click()
 const other=page.getByRole('textbox',{name:'Model name',exact:true})
 await expect(other).toBeFocused()
 await expect(other).toHaveAttribute('maxlength','100')
 for(const bad of ['bad model','-opus','opus;rm']){
  await other.fill(bad)
  await expect(page.getByText("That model name isn't one reet can pass on. Use letters, digits and . _ : / @ + -, up to 100 characters, starting with a letter or digit.",{exact:true})).toBeVisible()
 }
 expect(posts).toHaveLength(0)
 await other.fill('  opus-4.1  ')
 await expect(page.getByText("That model name isn't one reet can pass on.",{exact:false})).toHaveCount(0)
 await page.getByRole('button',{name:'Use',exact:true}).click()
 await expect(list).toBeHidden()
 await expect(p.model).toHaveAccessibleName('Model: opus-4.1')
 await expect(p.status).toHaveText('')

 // Prompt rules, with the byte counter.
 await expect(p.count).toHaveText("0 of 8,000 bytes. Secrets don't belong here.")
 await p.prompt.fill('é')
 await expect(p.count).toHaveText("2 of 8,000 bytes. Secrets don't belong here.")
 await p.prompt.fill('-fix the build')
 await expect(d.getByText('Start the prompt with a word, not a dash.',{exact:true})).toBeVisible()
 await submitAgain(d)
 await expect(p.status).toHaveText('Start the prompt with a word, not a dash.')
 await expect(p.prompt).toBeFocused()
 await p.prompt.fill(LONG+'b')
 await expect(p.count).toHaveText("8,001 of 8,000 bytes. Secrets don't belong here.")
 await expect(d.getByText('That prompt is too long. Use at most 8,000 bytes; accented letters and emoji take more than one.',{exact:true})).toBeVisible()
 await p.prompt.fill(LONG)
 await expect(p.count).toHaveText("8,000 of 8,000 bytes. Secrets don't belong here.")
 await expect(p.status).toHaveText('')
 await expect(d.getByText('That prompt is too long.',{exact:false})).toHaveCount(0)
 // One word could be read as a subcommand by claude and codex.
 await p.prompt.fill('purge')
 await expect(d.getByText('Write the opening prompt as at least two words.',{exact:true})).toBeVisible()
 await p.pick('Codex')
 await expect(d.getByText('Write the opening prompt as at least two words.',{exact:true})).toBeVisible()
 // A different agent re-resolves the model (here no project/account default, so Agent default) and starts the folder afresh.
 await expect(p.model).toHaveAccessibleName('Model: Agent default')
 await expect(p.folder).toHaveValue('')
 await p.pick('Claude Code')
 await expect(p.model).toHaveAccessibleName('Model: Agent default')
 await expect(p.folder).toHaveValue('')

 // Type a path: absolute, checked as typed and when Start is pressed (focus goes to it).
 await p.folder.selectOption({label:'Type a path…'})
 await p.prompt.fill('')
 await p.start.click()
 await expect(p.status).toHaveText('Use a full path that starts with /.')
 await expect(p.path).toBeFocused()
 await p.path.fill('/home/dev/typed')
 await expect(p.status).toHaveText('')
 // The next attempt replaces the line too.
 await p.path.fill('')
 await p.start.click()
 await expect(p.status).toHaveText('Use a full path that starts with /.')
 await p.prompt.fill('-x marks the spot')
 await p.path.fill('/home/dev/typed')
 await p.start.click()
 await expect(p.status).toHaveText('Start the prompt with a word, not a dash.')
 await p.prompt.fill('')
 await expect(p.status).toHaveText('')
 await p.path.fill('work/site')
 await expect(d.locator('p.reason').filter({hasText:/^Use a full path that starts with \/\.$/})).toHaveCount(1)
 await expect(p.path).toHaveAttribute('aria-invalid','true')
 await p.path.fill('/home/dev/‮work')
 await expect(d.getByText('Use a folder path without control or invisible characters.',{exact:true})).toBeVisible()
 await p.path.fill('/'+'a'.repeat(4096))
 await expect(d.getByText('That folder path is too long. Use at most 4096 bytes; accented letters and emoji take more than one.',{exact:true})).toBeVisible()
 expect(posts).toHaveLength(0)

 // ── A full start: exactly the fields chosen, a request id, and its page opens, listed by its title. ──
 await p.folder.selectOption(SITE)
 await pickOtherModel(d,'  opus-4.1  ')
 await p.prompt.fill('fix the failing build please')
 await expect(p.plan).toHaveText(['dev-laptop',SITE,'Claude Code, in a terminal'])
 await expect(p.kept).toBeVisible()
 await p.start.click()
 await expect(d).toHaveCount(0)
 expect(posts).toHaveLength(1)
 const first=body(0)
 expect(first.requestId).toMatch(/^[0-9a-f]{32}$/)
 expect(first).toEqual({agentId:A,requestId:first.requestId,title:'Fix the failing build please',cols:100,rows:30,tool:'claude',model:'opus-4.1',dir:SITE,prompt:'fix the failing build please',titleOrigin:'prompt',where:'machine'})
 await expect(page.locator('#terminal-sessions').locator('.session-row[aria-current="true"]')).toContainText('Fix the failing build please')
 await landed()

 // Opened again, the prompt is gone (it lived only in the closed dialog). Escape closes and focus returns to the opener.
 d=await openFromSidebar();p=parts(d)
 await expect(p.prompt).toHaveValue('')
 await expect(p.model).toHaveAccessibleName('Model: Agent default')
 await p.prompt.fill('fix the failing build please')
 await page.keyboard.press('Escape')
 await expect(d).toHaveCount(0)
 await expect(sidebarEntry()).toBeFocused()

 // A plain new terminal is a start as well, with none of an agent's keys.
 await page.locator('#terminal-sessions').getByRole('button',{name:'New terminal on dev-laptop',exact:true}).first().click()
 await page.getByRole('menuitem',{name:'Terminal',exact:true}).click()
 await expect(page.getByRole('region',{name:'New terminal session'})).toBeVisible()
 expect(posts).toHaveLength(1)
 await page.getByRole('button',{name:'New terminal',exact:true}).click()
 await expect.poll(()=>posts.length).toBe(2)
 const plain=body(1)
 expect(posts[1]).toBe(JSON.stringify({agentId:A,requestId:plain.requestId,title:'Terminal',cols:100,rows:30,where:'machine'}))
 expect(server.seen.posts).toHaveLength(2)
 await landed()

 // ── A held first Start: every field locked, Close and Escape wait, a second submit sends nothing. ──
 d=await openFromSidebar();p=parts(d)
 await pickOtherModel(d,'sonnet-4')
 await p.folder.selectOption({label:'Type a path…'})
 await p.path.fill('/home/dev/held')
 await p.prompt.fill('wait for me please')
 const firstHold=deferred();server.hold('post',firstHold.promise)
 const sentFirst=posts.length
 await p.start.click()
 await expect(p.starting).toBeDisabled()
 await locked(p)
 await expect(p.close).toBeDisabled()
 await expect(p.status).toHaveText('Starting Claude Code on dev-laptop…')
 await submitAgain(d)
 await page.keyboard.press('Escape')
 await settle()
 await expect(d).toBeVisible()
 expect(posts.length).toBe(sentFirst+1)
 firstHold.resolve()
 await expect(d).toHaveCount(0)
 expect(body(-1)).toEqual({agentId:A,requestId:body(-1).requestId,title:'Wait for me please',cols:100,rows:30,tool:'claude',model:'sonnet-4',dir:'/home/dev/held',prompt:'wait for me please',titleOrigin:'prompt',where:'machine'})
 await landed()

 // ── A lost reply: plain words, Retry focused, the same request id and body; nothing changes while it is in flight. ──
 d=await openFromSidebar();p=parts(d)
 await p.pick('Codex')
 await pickOtherModel(d,'gpt-5-codex')
 await p.prompt.fill('tidy the readme')
 server.lose('post')
 await p.start.click()
 await expect(p.status).toHaveText(LOST)
 await expect(p.retry).toBeFocused()
 await locked(p)
 // The machine list refreshes while the outcome is unknown and Codex is no longer reported: nothing shown or sent changes.
 const heldPlan=['dev-laptop','Home folder','Codex, in a terminal']
 await expect(p.plan).toHaveText(heldPlan)
 const readsBefore=machineReads
 tmachines[0].capabilities.tools=['claude']
 await page.evaluate(()=>window.dispatchEvent(new Event('online')))
 await expect.poll(()=>machineReads).toBeGreaterThan(readsBefore)
 await settle()
 await expect(p.plan).toHaveText(heldPlan)
 await p.chosen('Codex')
 await expect(p.model).toHaveAccessibleName('Model: gpt-5-codex')
 await expect(p.prompt).toHaveValue('tidy the readme')
 await locked(p)
 // With every field disabled, the scrolling part can still be reached from the keyboard to read the choices.
 await expect(d.locator('.body')).toHaveAttribute('tabindex','0')
 await expect(d.locator('.body')).toHaveAccessibleName('Your choices')
 const lost=posts.at(-1)
 // A 502 on the way is no answer either.
 await page.route('**/api/v2/terminal/starts',route=>route.fulfill({status:502,json:{error:'Bad gateway'}}),{times:1})
 await p.retry.click()
 await expect(p.status).toHaveText(LOST)
 await expect(p.retry).toBeFocused()
 // Held in flight: Close and Escape wait, a second submit sends nothing.
 const hold=deferred();server.hold('post',hold.promise)
 const sent=posts.length
 await p.retry.click()
 await expect(p.starting).toBeDisabled()
 await expect(p.close).toBeDisabled()
 await locked(p)
 await expect(p.status).toHaveText('Starting Codex on dev-laptop…')
 await submitAgain(d);await submitAgain(d)
 await page.keyboard.press('Escape')
 await settle()
 await expect(d).toBeVisible()
 expect(posts.length).toBe(sent+1)
 hold.resolve()
 await expect(d).toHaveCount(0)
 expect(posts.slice(-3)).toEqual([lost,lost,lost])
 tmachines[0].capabilities.tools=['claude','codex','gemini','cline']
 expect(JSON.parse(lost)).toEqual({agentId:A,requestId:JSON.parse(lost).requestId,title:'Tidy the readme',cols:100,rows:30,tool:'codex',model:'gpt-5-codex',prompt:'tidy the readme',titleOrigin:'prompt',where:'machine'})
 await landed()

 // ── Definite refusals: the exact sentence, the field concerned focused, and the next Start is a new request. ──
 d=await openFromSidebar();p=parts(d)
 await p.folder.selectOption({label:'Type a path…'})
 await p.path.fill('/home/dev/typed')
 await p.prompt.fill('look around here')
 const refusal=(status,code,message,field)=>({status,json:{error:message,code,message,...(field?{field}:{})}})
 const refusals=[
  {answer:refusal(422,'project_folder_mismatch',"That isn't the project's folder. Start the session in the project's folder.",'dir'),focus:p.path},
  {answer:refusal(422,'tool_not_installed',"That agent isn't installed on that machine.",'tool'),focus:p.agent},
  {answer:refusal(422,'prompt_unsupported','Write the opening prompt as at least two words.','prompt'),focus:p.prompt},
  {answer:refusal(409,'launch_unsupported','Update reet on that machine to start agents.'),focus:p.machine},
  {answer:refusal(409,'session_limit','That machine is at its limit of live terminals and chats. End one and try again.'),focus:p.start},
  {answer:{status:403,json:{error:'terminal access denied'}},text:'Terminal access denied.',focus:p.start},
  {answer:{status:401,json:{error:'unauthorized'}},text:"You've been signed out. Sign in again to continue.",focus:p.start},
 ]
 const ids=[]
 for(const r of refusals){
  refused.push(r.answer)
  await p.start.click()
  await expect(p.status).toHaveText(r.text??r.answer.json.message)
  await expect(r.focus).toBeFocused()
  await expect(p.start).toBeEnabled()
  await expect(p.prompt).toBeEnabled()
  ids.push(body(-1).requestId)
 }
 expect(new Set(ids).size).toBe(refusals.length)
 expect(body(-1)).toEqual({agentId:A,requestId:ids.at(-1),title:'Look around here',cols:100,rows:30,tool:'claude',dir:'/home/dev/typed',prompt:'look around here',titleOrigin:'prompt',where:'machine'})
 // A 503 with no word of its own may be a proxy's, and the start may have been taken: it keeps the request, like a lost reply.
 refused.push({status:503,json:{error:'terminal machine is reconnecting; retry after it reconnects'}})
 await p.start.click()
 await expect(p.status).toHaveText('That machine is reconnecting. Try again in a moment. Check your sessions before starting another. If you close this and start again, a second agent may start.')
 await expect(p.retry).toBeFocused()
 const reconnecting=posts.at(-1)
 await p.retry.click()
 await landed()
 expect(posts.at(-1)).toBe(reconnecting)

 // ── The three disabled states. ──
 d=await openFromSidebar();p=parts(d)
 // An older machine: told to update, nothing offered, and nothing sent even if the form is submitted.
 await p.machine.selectOption(B)
 await expect(p.machine).toHaveAccessibleDescription('Update reet on this machine to start agents.')
 await expect(d.locator('p.reason')).toHaveText(['Update reet on this machine to start agents.'])
 for(const name of ['Claude Code','Codex','OpenCode','Cline']){await expect(p.opt(name)).toBeDisabled();await expect(p.agentWhy).toContainText(name+' · Update reet on that machine')}
 await expect(p.opt('Pi')).toBeDisabled()
 await expect(p.opt('Cursor Agent')).toBeDisabled()
 await expect(p.start).toBeDisabled()
 await expect(p.plan.last()).toHaveText('Not chosen yet')
 const before=posts.length
 await submitAgain(d)
 await settle()
 expect(posts.length).toBe(before)
 await p.close.click()
 await expect(d).toHaveCount(0)
 await expect(sidebarEntry()).toBeFocused()
 // The machine you came from is not ready: it stays chosen, with its own sentence, rather than another being picked.
 await page.goto(`${base}/sessions?agent=${C}`)
 d=await openFromSidebar();p=parts(d)
 await expect(p.machine).toHaveValue(C)
 await expect(p.machine).toHaveAccessibleDescription('The machine is reconnecting. Existing shells will be kept.')
 await page.keyboard.press('Escape')
 // Nothing ready: the existing readiness sentence and no Start.
 for(const m of tmachines)m.ready=false
 await page.goto(`${base}/sessions?agent=${A}`)
 d=await openFromSidebar();p=parts(d)
 await expect(p.machine).toHaveValue(A)
 await expect(p.machine).toHaveAccessibleDescription('The machine is reconnecting. Existing shells will be kept.')
 await expect(p.start).toBeDisabled()
 await submitAgain(d)
 await settle()
 expect(posts.length).toBe(before)
 await page.keyboard.press('Escape')
 for(const m of tmachines)m.ready=m.agentId!==C

 // A locked machine stays chosen when it is the one you came from, with the lock's sentence (the command as code), and Start stays off.
 {
  const locked=tmachines.find(m=>m.agentId===C);locked.locked=true;locked.ready=false
  await page.goto(`${base}/sessions?agent=${C}`)
  d=await openFromSidebar();p=parts(d)
  await expect(p.machine).toHaveValue(C)
  await expect(p.machine).toHaveAccessibleDescription('Locked on the machine. Only someone there can unlock it, with reet agent unlock.')
  await expect(d.locator('p.reason code')).toHaveText('reet agent unlock')
  await expect(p.start).toBeDisabled()
  expect(await page.evaluate(()=>document.body.innerText.includes('`')),'a literal backtick').toBe(false)
  if(process.env.REET_E2E_SHOTS)await page.screenshot({path:`${process.env.REET_E2E_SHOTS}/start-agent-locked-1360-light.png`})
  await page.keyboard.press('Escape')
  delete locked.locked;locked.ready=false
 }
 // ── From a machine card. ──
 await page.goto(`${base}/machines`)
 await expect(cardEntry('dev-laptop')).toBeEnabled()
 await expect(cardEntry('old-box')).toBeEnabled()
 // Not ready: disabled, with the plain readiness sentence.
 await expect(cardEntry('spare-box')).toBeDisabled()
 await expect(cardEntry('spare-box')).toHaveAccessibleDescription('The machine is reconnecting. Existing shells will be kept.')
 d=await openFromCard('old-box');p=parts(d)
 await expect(p.machine).toHaveValue(B)
 await p.close.click()
 await expect(cardEntry('old-box')).toBeFocused()
 // Add a machine beside the field hands over to the page's own, which gives focus back to the card's button.
 await cardEntry('dev-laptop').click()
 await parts(dialog()).notListed.click()
 const add=page.getByRole('dialog',{name:'Add a machine',exact:true})
 await expect(add).toBeVisible()
 await expect(dialog()).toHaveCount(0)
 // The name field's suggestions open by themselves as it is focused; until the person uses them, Escape must still
 // reach the dialog. Once they have typed, the first Escape closes only the list and the second closes the dialog.
 await add.getByRole('textbox',{name:'Machine name'}).fill('dev')
 await expect(page.locator('.cbx-list')).toBeVisible()
 await page.keyboard.press('Escape')
 await expect(page.locator('.cbx-list')).toHaveCount(0)
 await expect(add).toBeVisible()
 await page.keyboard.press('Escape')
 await expect(add).toHaveCount(0)
 await expect(cardEntry('dev-laptop')).toBeFocused()
 // Opened again untouched, one Escape closes both the suggestions and the dialog.
 await cardEntry('dev-laptop').click()
 await parts(dialog()).notListed.click()
 await expect(add).toBeVisible()
 await expect(page.locator('.cbx-list')).toBeVisible()
 await page.keyboard.press('Escape')
 await expect(add).toHaveCount(0)
 await expect(cardEntry('dev-laptop')).toBeFocused()
 // The simplest start: only the tool is sent, and the Terminals page opens on the start.
 d=await openFromCard('dev-laptop');p=parts(d)
 await expect(p.machine).toHaveValue(A)
 await p.pick('Codex')
 await p.start.click()
 await landed()
 const simple=body(-1)
 expect(posts.at(-1)).toBe(JSON.stringify({agentId:A,requestId:simple.requestId,title:'Codex',cols:100,rows:30,tool:'codex',titleOrigin:'fallback',where:'machine'}))
 // From Terminals, Add a machine goes to the Machines page with Add a machine open, and leaves no marker in the address.
 d=await openFromSidebar()
 await parts(d).notListed.click()
 await expect(add).toBeVisible()
 await expect(page).toHaveURL(`${base}/machines`)
 await page.keyboard.press('Escape')

 // From Machines, too, the dialog stays Starting… until the page has gone; if the next page never arrives (here a 204), it
 // lets go after a few seconds instead of leaving a modal with no way out.
 await page.goto(`${base}/machines`)
 const onlyTerminals=url=>new URL(url).pathname==='/sessions'
 await page.route(onlyTerminals,route=>route.fulfill({status:204,body:''}))
 d=await openFromCard('dev-laptop');p=parts(d)
 await expect(p.machine).toHaveValue(A)
 const postsBefore=posts.length
 await expect(p.start).toBeEnabled()
 // Pressed from inside: Playwright's own click waits for the navigation it starts, which a 204 never finishes.
 await page.evaluate(()=>document.querySelector('.launch-page footer button[type=submit]').click())
 // Playwright's locators wait for a navigation a 204 never finishes, so the page is read from inside.
 const held=()=>page.evaluate(()=>{const x=document.querySelector('.launch-page');return{url:location.pathname,open:!!x,text:x?.querySelector('footer button[type=submit]')?.textContent,close:x?.querySelector('header button')?.disabled}})
 await expect.poll(()=>posts.length).toBe(postsBefore+1)
 await page.waitForTimeout(1500)
 expect(await held()).toEqual({url:'/machines',open:true,text:'Starting…',close:true})
 await expect.poll(held,{timeout:9000}).toMatchObject({url:'/machines',open:false})
 expect(posts.length).toBe(postsBefore+1)
 // When it lets go it says what is starting, with the way to it, as Home does.
 const stalled=body(-1)
 const said=await page.evaluate(()=>{const n=document.querySelector('.toast');return{text:n?.querySelector('.msg')?.textContent??null,action:n?.querySelector('button.action')?.textContent??null}})
 expect(said).toEqual({text:`Starting ${stalled.title} on dev-laptop.`,action:'Open it'})
 await page.unroute(onlyTerminals)
 await page.evaluate(()=>document.querySelector('.toast button.action').click())
 await landed()

 // A 401 from the card's dialog hands over to the sign-in card, as the page's other dialogs do.
 await page.goto(`${base}/machines`)
 d=await openFromCard('dev-laptop');p=parts(d)
 refused.push({status:401,json:{error:'unauthorized'}})
 await p.start.click()
 await expect(page.getByRole('heading',{name:'Sign in to your workspace'})).toBeVisible()
 landedOn=body(-1).requestId // refused, so it has no page: the next one that lands is another
 // An enrolled machine the terminal list does not know yet is said plainly, not as a choice to make.
 scopes.push(scope('fresh-box','/srv/fresh','s9'));agents.push({id:'connector-fresh00000001',host:'fresh-box',version:'dev',paused:false,autoUpdate:false,lastSeen:Date.now()})
 await page.goto(`${base}/machines`)
 await expect(cardEntry('fresh-box')).toBeDisabled()
 await expect(cardEntry('fresh-box')).toHaveAccessibleDescription("This machine hasn't connected for terminals yet.")
 scopes.pop();agents.pop()
 // A failed readiness read is said on the card until a read succeeds.
 machinesFail=true
 await page.goto(`${base}/machines`)
 await expect(card('dev-laptop')).toContainText("Couldn't check this machine just now. Try again in a moment.")
 await expect(cardEntry('dev-laptop')).toBeDisabled()
 await expect(cardEntry('dev-laptop')).toHaveAccessibleDescription("Couldn't check this machine just now. Try again in a moment.")
 machinesFail=false
 await page.evaluate(()=>window.dispatchEvent(new Event('online')))
 await expect(cardEntry('dev-laptop')).toBeEnabled()
 await expect(card('dev-laptop')).not.toContainText("Couldn't check")

 // ── A project's defaults, from the Projects bar: Cline, its model and high thinking; a machine or agent change
 // re-resolves them, and effort is cleared for an agent that does not take it.
 saveProjects(projectFixture())
 await page.goto(`${base}/machines`)
 await page.locator('details.projects-drawer > summary').click()
 const projectEntry=page.getByRole('button',{name:'New session in Site',exact:true})
 await expect(projectEntry).toBeEnabled()
 await projectEntry.click()
 d=dialog();p=parts(d)
 await expect(p.project).toHaveValue(PROJECT_ID)
 await expect(p.machine).toHaveValue(A)
 await expect(p.folder).toHaveCount(0)
 await p.chosen('Cline')
 await expect(p.model).toHaveAccessibleName('Model: anthropic/claude-sonnet-4-5')
 await expect(p.effort).toHaveValue('high')
 // A machine change leaves the project, because the project belongs to another machine: it is chosen again.
 await p.machine.selectOption(B)
 await expect(p.project).toHaveValue('')
 await expect(p.folder).toHaveCount(0)
 await expect(p.model).toHaveAccessibleName('Model: Agent default')
 // This older machine offers no thinking choice at all (it lacks the launch-effort capability), whatever the agent.
 await expect(p.effort).toHaveCount(0)
 await p.project.selectOption(PROJECT_ID)
 await expect(p.machine).toHaveValue(A)
 await p.chosen('Cline')
 await expect(p.model).toHaveAccessibleName('Model: anthropic/claude-sonnet-4-5')
 await expect(p.effort).toHaveValue('high')
 await p.pick('Claude Code')
 await expect(p.model).toHaveAccessibleName('Model: Agent default')
 await expect(p.effort).toHaveValue('')
 await p.pick('Codex')
 await expect(p.effort).toHaveValue('')
 await p.pick('Cline')
 await expect(p.model).toHaveAccessibleName('Model: anthropic/claude-sonnet-4-5')
 await expect(p.effort).toHaveValue('high')
 await p.effort.selectOption('medium')
 await p.start.click()
 await landed()
 const fromProjectsBar=body(-1)
 expect(fromProjectsBar).toMatchObject({agentId:A,tool:'cline',model:'anthropic/claude-sonnet-4-5',effort:'medium',dir:PROJECT_DIR,projectId:PROJECT_ID,project:'site'})
 expect(fromProjectsBar.worktree).toMatch(/^[0-9a-f]{32}$/)

 // ── The session panel's project + honours the same project worktree defaults. ──
 profileDefaults={worktreesByDefault:true}
 sessions.length=0
 await page.goto(`${base}/sessions?agent=${A}`)
 const projectPlus=page.locator('#terminal-sessions').getByRole('button',{name:'New session in Site',exact:true})
 await expect(projectPlus).toBeEnabled()
 await projectPlus.click()
 // The project's + asks agent or terminal first; the agent choice opens the dialog on that project's machine.
 await page.getByRole('region',{name:'New session in Site',exact:true}).getByRole('button',{name:'Agent session',exact:true}).click()
 d=dialog();p=parts(d)
 await expect(p.project).toHaveValue(PROJECT_ID)
 await expect(p.machine).toHaveValue(A)
 await expect(p.folder).toHaveCount(0)
 await expect(p.model).toHaveAccessibleName('Model: anthropic/claude-sonnet-4-5')
 await p.start.click()
 await landed()
 const fromPanel=body(-1)
 expect(fromPanel).toMatchObject({agentId:A,dir:PROJECT_DIR,projectId:PROJECT_ID,project:'site'})
 expect(fromPanel.worktree).toMatch(/^[0-9a-f]{32}$/)

 // ── The project choice, not the entry point, decides the worktree: a project picked in a dialog that was not opened
 // from one still gets its own worktree. Without this a new session in a project quietly ran in the shared checkout.
 sessions.length=0
 await page.goto(`${base}/sessions?agent=${A}`)
 d=await openFromSidebar(false);p=parts(d)
 await expect(p.project).toHaveValue('')
 await p.project.selectOption(PROJECT_ID)
 await expect(p.machine).toHaveValue(A)
 await p.chosen('Cline')
 await p.start.click()
 await landed()
 const fromPickedProject=body(-1)
 expect(fromPickedProject).toMatchObject({agentId:A,dir:PROJECT_DIR,projectId:PROJECT_ID,project:'site'})
 expect(fromPickedProject.worktree).toMatch(/^[0-9a-f]{32}$/)
 // The machine card's Start an agent makes the same choice the same way.
 await page.goto(`${base}/machines`)
 d=await openFromCard('dev-laptop',false);p=parts(d)
 await p.project.selectOption(PROJECT_ID)
 await p.chosen('Cline')
 await p.start.click()
 await landed()
 const fromPickedOnCard=body(-1)
 expect(fromPickedOnCard).toMatchObject({agentId:A,dir:PROJECT_DIR,projectId:PROJECT_ID,project:'site'})
 expect(fromPickedOnCard.worktree).toMatch(/^[0-9a-f]{32}$/)
 saveProjects()

 // ── The account's defaults reach the dialog without a project, from a machine card and from the workspace. ──
 profileDefaults={defaultTool:'cline',defaultModel:'anthropic/claude-sonnet-4-5',defaultEffort:'medium'}
 await page.goto(`${base}/machines`)
 d=await openFromCard('dev-laptop');p=parts(d)
 await p.chosen('Cline')
 await expect(p.model).toHaveAccessibleName('Model: anthropic/claude-sonnet-4-5')
 await expect(p.effort).toHaveValue('medium')
 await p.close.click()
 await page.goto(`${base}/sessions?agent=${A}`)
 d=await openFromSidebar();p=parts(d)
 await p.chosen('Cline')
 await expect(p.model).toHaveAccessibleName('Model: anthropic/claude-sonnet-4-5')
 await expect(p.effort).toHaveValue('medium')
 await page.keyboard.press('Escape')
 profileDefaults={}

 // ── A star in the picker writes a favourite, stays open, and can be undone. ──
 favourites=[]
 await page.goto(`${base}/machines`)
 d=await openFromCard('dev-laptop');p=parts(d)
 await p.pick('Claude Code')
 list=await openModel(d)
 await list.getByRole('button',{name:'Star anthropic/claude-sonnet-4-5 for Claude Code',exact:true}).click()
 await expect(list).toBeVisible()
 await expect(list.getByRole('button',{name:'Unstar anthropic/claude-sonnet-4-5 for Claude Code',exact:true})).toHaveAttribute('aria-pressed','true')
 await expect(list.getByRole('group',{name:'Favourites'}).getByRole('option',{name:'anthropic/claude-sonnet-4-5'})).toBeVisible()
 await list.getByRole('button',{name:'Unstar anthropic/claude-sonnet-4-5 for Claude Code',exact:true}).click()
 await expect(list.getByRole('button',{name:'Star anthropic/claude-sonnet-4-5 for Claude Code',exact:true})).toHaveAttribute('aria-pressed','false')
 await page.keyboard.press('Escape')
 await expect(p.model).toBeFocused()
 await p.close.click()
 favourites=[]

 // ── A failed model read is only a status line: suggestions stay and Start still works without a model. ──
 modelsFail=true
 await page.goto(`${base}/machines`)
 d=await openFromCard('dev-laptop');p=parts(d)
 list=await openModel(d)
 await expect(list.locator('..').getByRole('status')).toContainText('Couldn’t read dev-laptop’s models just now. Favourites and suggestions still work.')
 await expect(list.getByRole('group',{name:'reet’s suggestions'}).getByRole('option',{name:/^sonnet/})).toBeVisible()
 await page.keyboard.press('Escape')
 await expect(p.model).toBeFocused()
 await expect(p.start).toBeEnabled()
 const sentBeforeFail=posts.length
 await p.start.click()
 await landed()
 expect(posts.length).toBe(sentBeforeFail+1)
 expect(body(-1)).not.toHaveProperty('model')
 modelsFail=false

 // ── On touch the picker is the shared bottom sheet; closing it returns focus to the model control. ──
 await page.setViewportSize({width:390,height:800})
 await page.goto(`${base}/machines`)
 await page.evaluate(()=>{window.__forceTouch=true})
 d=await openFromCard('dev-laptop');p=parts(d)
 await p.model.click()
 const modelSheet=page.getByRole('dialog',{name:'Model',exact:true})
 await expect(modelSheet).toBeVisible()
 await expect(modelSheet.getByRole('listbox',{name:'Model'})).toBeVisible()
 await modelSheet.getByRole('button',{name:'Close',exact:true}).click()
 await expect(modelSheet).toHaveCount(0)
 await expect(p.model).toBeFocused()
 await page.keyboard.press('Escape')
 await page.evaluate(()=>{window.__forceTouch=false})
 await page.setViewportSize({width:1360,height:900})

 // ── Matrix: every state of the dialog at 1360, 768, 390 and 320px in light and dark. ──
 // One walk through the states; at each, the viewport and scheme are changed under the open dialog (no reload) and the same checks
 // are made: no sideways scroll of the page, the dialog inside the window with neither it, its body nor anything in it reaching
 // past its edges, and each primary action scrolled into view with a hit test at its centre landing on it. A machine with a long
 // unbroken name and a long project folder is added, so wrapping and truncation are tested with values that cannot break at a space.
 const COMBOS=[];for(const scheme of ['light','dark'])for(const [width,height] of [[1360,900],[768,900],[390,800],[320,640]])COMBOS.push({scheme,width,height,label:`${scheme} ${width}px`})
 // Chrome sometimes stops drawing frames here while the page goes on running (docs/handoffs/flaky-tests.md). A wait for a frame,
 // and a resize, then never end and have no limit of their own. These fail after 10 s and say what the browser was doing.
 const drew=ms=>page.evaluate(ms=>new Promise(r=>{const t=setTimeout(()=>r(false),ms);requestAnimationFrame(()=>requestAnimationFrame(()=>{clearTimeout(t);r(true)}))}),ms)
 const resized=(size,ms)=>Promise.race([page.setViewportSize(size).then(()=>true),wait(ms,false,{ref:false})])
 const hung=async what=>{
  const was=await page.evaluate(()=>`${innerWidth}x${innerHeight}, ${document.visibilityState}, ${document.hasFocus()?'focused':'not focused'}, ${matchMedia('(prefers-color-scheme:dark)').matches?'dark':'light'}, scrolled ${Math.round(scrollY)}, at ${location.pathname}`)
  const {width,height}=page.viewportSize()
  const woke=await drew(5000)?'by itself':!await resized({width:width+1,height},5000)?'no, and a resize did not return':await drew(5000)?'after a resize':'no, not even after a resize'
  throw new Error(`Chrome ${browser.version()} ${what} for 10 s while the page still ran (${was}). Drawing again: ${woke}.`)
 }
 const frames=async()=>{if(!await drew(10000))await hung('drew no frame')}
 // Two frames after the change, so the page's own media-query listeners (the workspace shuts its list below 960px) have run.
 const setCombo=async c=>{await page.emulateMedia({colorScheme:c.scheme});if(!await resized({width:c.width,height:c.height},10000))await hung('did not resize');await frames()}
 // Scrolling lands on whole pixels while layout is fractional, so an element scrolled to an edge can sit a fraction of a pixel
 // outside it; one pixel of slack keeps that from failing a button that is fully visible and the topmost thing at its centre.
 const reachable=async locator=>{
  // A long prompt grows with its contents. Its visible text must remain reachable by document scroll.
  if(await locator.evaluate(el=>el.matches('textarea') && el.clientHeight>innerHeight)){
   await locator.evaluate(el=>el.scrollIntoView({block:'center'}))
   return locator.evaluate(el=>el.scrollHeight<=el.clientHeight+1 && document.elementFromPoint(el.getBoundingClientRect().left+20,innerHeight/2)===el)
  }
  // Two frames after the scroll: the floating launcher moves off a row's buttons in the frame that follows it.
  await locator.evaluate(el=>el.scrollIntoView({block:'center'}))
  await frames()
  return locator.evaluate(el=>{const r=el.getBoundingClientRect(),top=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);return r.width>0&&r.left>=-1&&r.right<=innerWidth+1&&r.top>=-1&&r.bottom<=innerHeight+1&&(top===el||el.contains(top))||`${el.tagName}#${el.id} at ${Math.round(r.left)},${Math.round(r.top)}-${Math.round(r.right)},${Math.round(r.bottom)} in ${innerWidth}x${innerHeight}, under ${top?.tagName}.${top?.className}`})
 }
 const surfaces={}
 let sweeps=0
 // before runs after each size change: the Terminals sidebar is shut on a narrow screen once a session is chosen, as a person would find it.
 const sweep=async(state,primary,{before}={})=>{
  for(const c of COMBOS){
   await setCombo(c)
   if(before)await before()
   const where=`${state} at ${c.label}`
   expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),`${where}: the page scrolls sideways`).toBe(true)
   if(await dialog().count()){
    const fit=await dialog().evaluate(el=>{
     const r=el.getBoundingClientRect(),body=el.querySelector('.body')
     const spill=[...el.querySelectorAll('*')].filter(n=>{const b=n.getBoundingClientRect();return b.width>0&&b.height>0&&(b.left<r.left-0.5||b.right>r.right+0.5)}).map(n=>n.tagName+'.'+n.className)
     return{inside:r.left>=0&&r.right<=innerWidth&&el.scrollHeight<=el.clientHeight,dialog:el.scrollWidth<=el.clientWidth,body:body.scrollWidth<=body.clientWidth,spill,surface:getComputedStyle(el).backgroundColor}
    })
    expect({...fit,surface:undefined},`${where}: the dialog does not fit`).toEqual({inside:true,dialog:true,body:true,spill:[],surface:undefined})
    surfaces[c.scheme]=fit.surface
    // Start is in view at the top of the page and at its end, without scrolling to it. Measured, as toBeInViewport's first look
    // waits for a frame with no limit.
    for(const y of [0,1e6]){
     await page.evaluate(y=>scrollTo(0,y),y);await frames()
     expect(await dialog().locator('.launch-actions .btn.primary').evaluate(el=>{const r=el.getBoundingClientRect();return r.width>0&&r.left>=-1&&r.right<=innerWidth+1&&r.top>=-1&&r.bottom<=innerHeight+1}),`${where}: the main button is out of view`).toBe(true)
    }
   }
   for(const locator of primary)expect(await reachable(locator),`${where}: an action is out of reach or covered`).toBe(true)
  }
  sweeps++
  await setCombo(COMBOS[0])
 }
 const LONG_HOST='build-server-in-the-back-office-with-a-very-long-hostname-01'
 const LONG_ID='connector-longname000001'
 const LONG_DIR='/home/builder/work/clients/a-very-long-client-name-with-no-spaces-at-all/and-an-even-longer-project-folder-name-that-must-wrap'
 tmachines.push({agentId:LONG_ID,host:LONG_HOST,ready:true,serverEnabled:true,capabilities:{protocolVersion:1,os:'linux',osUser:'builder',terminalEnabled:true,terminalControl:true,healthEnabled:true,readiness:'ready',launch:true,tools:['claude']}})
 scopes.push(scope(LONG_HOST,LONG_DIR,'s7'))
 agents.push({id:LONG_ID,host:LONG_HOST,version:'dev',paused:false,autoUpdate:false,lastSeen:Date.now()})
 theme='system'
 const writesBefore=storageWrites.length
 // On a narrow screen the sessions list is behind Show sessions; the entry is then reached the way a person would reach it.
 // The workspace restores its saved layout as it loads, so the check is repeated until the list stays open.
 const showSidebar=async()=>{const toggle=page.locator('.workspace-toolbar [aria-controls="terminal-sessions"]');await expect(async()=>{if(await toggle.getAttribute('aria-expanded')!=='true')await toggle.click();await expect(sidebarEntry()).toBeVisible({timeout:1000})}).toPass()}
 const openAt=async agentId=>{await page.goto(`${base}/sessions?agent=${agentId}`);await showSidebar();return openFromSidebar()}

 // Closed: both entry points.
 await page.goto(`${base}/sessions?agent=${A}`)
 await expect(sidebarEntry()).toBeVisible()
 await sweep('closed, Terminals entry',[sidebarEntry()],{before:showSidebar})
 await page.goto(`${base}/machines`)
 await expect(cardEntry(LONG_HOST)).toBeEnabled()
 await sweep('closed, machine card entries',[cardEntry('dev-laptop'),cardEntry(LONG_HOST),cardEntry('spare-box')])

 // Open, as it first appears.
 d=await openAt(A);p=parts(d)
 await sweep('open default (OpenCode not installed)',[p.start,p.close,p.agent])
 // On a phone with a home indicator the pinned bar keeps Start clear of it.
 {
  const cdp=await context.newCDPSession(page)
  await setCombo(COMBOS.find(c=>c.width===390))
  await cdp.send('Emulation.setSafeAreaInsetsOverride',{insets:{top:0,left:0,bottom:34,right:0}})
  await expect.poll(()=>p.start.evaluate(el=>innerHeight-el.getBoundingClientRect().bottom)).toBeGreaterThanOrEqual(34)
  await cdp.send('Emulation.setSafeAreaInsetsOverride',{insets:{top:0,left:0,bottom:0,right:0}})
  await cdp.detach()
 }
 // Long names, from the card: the select shows what fits and the whole value is in the option and in the plan, which keeps to two lines.
 await page.keyboard.press('Escape')
 await page.goto(`${base}/machines`)
 d=await openFromCard(LONG_HOST);p=parts(d)
 await expect(p.machine).toHaveValue(LONG_ID)
 await expect(p.machine.locator('option:checked')).toHaveText(LONG_HOST)
 await expect(p.agentWhy).toContainText('Codex · Not installed on '+LONG_HOST)
 await p.folder.selectOption(LONG_DIR)
 await expect(p.folder.locator('option:checked')).toHaveText(LONG_DIR)
 await expect(p.plan).toHaveText([LONG_HOST,LONG_DIR,'Claude Code, in a terminal'])
 await expect(p.plan.nth(1)).toHaveAttribute('title',LONG_DIR)
 const footHeight=()=>d.locator('.launch-foot').evaluate(el=>el.getBoundingClientRect().height)
 await page.setViewportSize({width:1280,height:900})
 expect(await footHeight(),'the pinned footer stays short').toBeLessThan(140)
 await sweep('long machine and folder names, three agents not installed',[p.start,p.machine,p.folder])
 // With a prompt, which adds the process-list line.
 await p.prompt.fill('fix the failing build please')
 await expect(p.kept).toBeVisible()
 await sweep('plan with a prompt',[p.start,p.kept])
 await p.close.click()
 await expect(cardEntry(LONG_HOST)).toBeFocused()

 // The machine you came from is not ready; then nothing is ready.
 d=await openAt(C);p=parts(d)
 await expect(p.machine).toHaveValue(C)
 await expect(p.machine).toHaveAccessibleDescription('The machine is reconnecting. Existing shells will be kept.')
 await sweep('a machine not ready',[p.start,p.machine])
 await page.keyboard.press('Escape')
 for(const m of tmachines)m.ready=false
 d=await openAt(A);p=parts(d)
 await expect(p.start).toBeDisabled()
 await sweep('no machine ready',[p.close,p.machine])
 await page.keyboard.press('Escape')
 for(const m of tmachines)m.ready=m.agentId!==C

 // An older machine.
 d=await openAt(A);p=parts(d)
 await p.machine.selectOption(B)
 await expect(d.locator('p.reason')).toHaveText(['Update reet on this machine to start agents.'])
 await sweep('old machine',[p.close,p.machine])
 // Other model with its message; a typed path with its message; the long prompt with its counter; the leading-dash rule.
 await p.machine.selectOption(A)
 await pickModel(d,'anthropic/claude-sonnet-4-5')
 await expect(p.model).toHaveAccessibleName('Model: anthropic/claude-sonnet-4-5')
 await sweep('a model chosen from the machine list',[p.model,p.start])
 await p.folder.selectOption({label:'Type a path…'})
 await p.path.fill('work/'+'a-long-relative-folder-name-without-spaces'.repeat(3))
 await expect(d.locator('p.reason').filter({hasText:'Use a full path that starts with /.'})).toBeVisible()
 await sweep('typed path with its message',[p.path,p.start])
 await p.path.fill(LONG_DIR.replace('/home/builder','/home/dev'))
 await p.prompt.fill(LONG+'b')
 await expect(p.count).toHaveText("8,001 of 8,000 bytes. Secrets don't belong here.")
 await sweep('long prompt with its counter',[p.prompt,p.count,p.start])
 await p.prompt.fill('-fix the build')
 await p.start.click()
 await expect(p.status).toHaveText('Start the prompt with a word, not a dash.')
 await sweep('prompt rule in the status line',[p.prompt,p.start])
 await p.prompt.fill('fix the failing build please')

 // Busy, then the lost reply with its Retry, then the landing.
 const matrixHold=deferred();server.hold('post',matrixHold.promise)
 await p.start.click()
 await expect(p.starting).toBeDisabled()
 await sweep('busy, Starting…',[p.starting])
 // The held request answers now; the next one (the lost reply) is dropped.
 matrixHold.resolve()
 await landed()
 server.lose('post')
 d=await openAt(A);p=parts(d)
 await p.prompt.fill('fix the failing build please')
 await p.start.click()
 await expect(p.status).toHaveText(LOST)
 await sweep('lost reply with Retry',[p.retry])
 await p.retry.click()
 await expect(page.locator('.start-steps')).toBeVisible()
 await sweep('landing on the page of the start',[page.locator('.start-steps')])
 await landed()

 // Each kind of refusal, with its field focused.
 d=await openAt(LONG_ID);p=parts(d)
 await p.folder.selectOption(LONG_DIR)
 await p.prompt.fill('look around here')
 for(const r of [
  {name:'folder refused',answer:refusal(422,'project_folder_mismatch','x','dir'),focus:p.folder},
  {name:'agent not installed',answer:refusal(422,'tool_not_installed','x','tool'),focus:p.agent},
  {name:'one-word prompt refused',answer:refusal(422,'prompt_unsupported','x','prompt'),focus:p.prompt},
  {name:'update reet',answer:refusal(409,'launch_unsupported','x'),focus:p.machine},
  {name:'session limit',answer:refusal(409,'session_limit','x'),focus:p.start},
  {name:'a picture that is gone',answer:refusal(409,'images_missing','Not every image arrived. Attach them again.'),focus:p.start},
  {name:'access refused',answer:{status:403,json:{error:'terminal access denied'}},focus:p.start},
  {name:'terminals switched off on the server',answer:{status:403,json:{error:'terminal access is disabled by the server'}},focus:p.start},
 ]){
  refused.push(r.answer)
  await p.start.click()
  await expect(p.start).toBeEnabled()
  await expect(r.focus).toBeFocused()
  await sweep(`refusal: ${r.name}`,[r.focus,p.start,p.status])
 }
 refused.push({status:503,json:{error:'terminal machine is reconnecting; retry after it reconnects'}})
 await p.start.click()
 await expect(p.retry).toBeFocused()
 await sweep('refusal: reconnecting (kept for retry)',[p.retry,p.status])
 await p.retry.click()
 await landed()
 expect(surfaces.light).toBeTruthy();expect(surfaces.dark).toBeTruthy();expect(surfaces.dark).not.toBe(surfaces.light)   // dark is really applied
 expect(sweeps).toBe(24)

 // Escape closes without a request and focus goes back to what opened the dialog, at every size and in both schemes.
 await page.goto(`${base}/sessions?agent=${A}`)
 for(const c of COMBOS){
  await setCombo(c)
  await showSidebar()
  const sent=posts.length
  d=await openFromSidebar();p=parts(d)
  await p.prompt.fill('fix the failing build please')
  await page.keyboard.press('Escape')
  await expect(d).toHaveCount(0)
  await expect(sidebarEntry(),c.label).toBeFocused()
  await settle()
  expect(posts.length,`Escape at ${c.label} sent a request`).toBe(sent)
 }
 await page.goto(`${base}/machines`)
 for(const c of COMBOS){
  await setCombo(c)
  const sent=posts.length
  d=await openFromCard(LONG_HOST);p=parts(d)
  await p.prompt.fill('fix the failing build please')
  await page.keyboard.press('Escape')
  await expect(d).toHaveCount(0)
  await expect(cardEntry(LONG_HOST),c.label).toBeFocused()
  await settle()
  expect(posts.length,`Escape at ${c.label} sent a request`).toBe(sent)
 }
 await setCombo(COMBOS[0])

 // Reduced motion: with the preference the open dialog has no animation and no transform transition; without it the buttons'
 // press transition is there, so the check is not empty.
 const moving=()=>dialog().evaluate(el=>{
  const all=[el,...el.querySelectorAll('*')]
  return{moving:all.filter(n=>{const cs=getComputedStyle(n),names=cs.transitionProperty.split(',').map(t=>t.trim()),times=cs.transitionDuration.split(',').map(t=>parseFloat(t)*(t.trim().endsWith('ms')?1:1000))
   return cs.animationName!=='none'||names.some((name,i)=>(name==='all'||name==='transform')&&times[i%times.length]>0)}).map(n=>n.tagName+'.'+n.className),
   running:document.getAnimations().filter(a=>a.effect&&el.contains(a.effect.target)&&a.playState==='running').length}
 })
 await cardEntry('dev-laptop').click()
 expect((await moving()).moving.length).toBeGreaterThan(0)
 await page.keyboard.press('Escape')
 await page.emulateMedia({reducedMotion:'reduce'})
 d=await openFromCard('dev-laptop');p=parts(d)
 await p.prompt.fill('fix the failing build please')
 await p.start.hover()
 expect(await moving()).toEqual({moving:[],running:0})
 await page.keyboard.press('Escape')
 await page.emulateMedia({reducedMotion:'no-preference',colorScheme:'light'})

 // The recap may store only sequence/timestamps in this tab. The launch dialog still writes no prompt, model, folder or layout.
 const keyOf=w=>w.split(' ',2).join(' ')
 const knownKeys=new Set(storageWrites.slice(0,writesBefore).map(keyOf))
 const matrixWrites=storageWrites.slice(writesBefore)
 const visitWrites=matrixWrites.filter(w=>/^setItem reet-session-visit:session-[a-z0-9]+ /.test(w))
 for(const write of visitWrites){
  const marker=JSON.parse(write.slice(write.indexOf(' ',write.indexOf(' ')+1)+1))
  expect(Object.keys(marker).sort()).toEqual(['activityAt','at','seq'])
  expect(Object.values(marker).every(value=>Number.isSafeInteger(value)&&value>=0)).toBe(true)
 }
 expect(matrixWrites.filter(w=>!knownKeys.has(keyOf(w))&&!visitWrites.includes(w))).toEqual([])
 expect(await page.evaluate(()=>Object.keys(localStorage).filter(key=>key.startsWith('reet-session-visit:')))).toEqual([])
 for(const secret of [LONG_DIR,'fix the failing build please','look around here'])expect(matrixWrites.join('\n').includes(secret)).toBe(false)
 theme='light'
 tmachines.pop();scopes.pop();agents.pop()

 // ── Nothing about prompts, models or folders in browser storage or any address. ──
 const kept=await page.evaluate(async()=>JSON.stringify({local:{...localStorage},session:{...sessionStorage},calls:window.__storageCalls,idb:(await indexedDB.databases()).map(x=>x.name)}))
 const addresses=[...urls,...await page.evaluate(()=>window.__urls)].join('\n')
 const written=storageWrites.join('\n')
 // The storage recorder works: a write made here is seen (the workspace writes its layout only when a person changes it).
 await page.evaluate(()=>{localStorage.setItem('recorder-probe','x');localStorage.removeItem('recorder-probe')})
 expect(storageWrites.slice(-2)).toEqual(['setItem recorder-probe x','removeItem recorder-probe '])
 for(const secret of [...secrets,'tidy the readme','look around here','wait for me please','sonnet-4','/home/dev/held','purge','-fix','"tool"'])for(const where of [kept,addresses,written])expect(where.includes(secret)).toBe(false)
 expect(JSON.parse(kept).idb).toEqual([])
 expect(storageWrites.filter(w=>w.startsWith('idb-'))).toEqual([])
 // The IndexedDB recorder works: a write made here is seen (and the probe database removed again).
 await page.evaluate(()=>new Promise((resolve,reject)=>{const r=indexedDB.open('recorder-probe');r.onupgradeneeded=()=>r.result.createObjectStore('s');r.onsuccess=()=>{const tx=r.result.transaction('s','readwrite');tx.objectStore('s').put('x','k');tx.oncomplete=()=>{r.result.close();indexedDB.deleteDatabase('recorder-probe').onsuccess=resolve};tx.onerror=reject};r.onerror=reject}))
 expect(storageWrites.filter(w=>w.startsWith('idb-'))).toEqual(['idb-open recorder-probe ','idb-put s ["x","k"]','idb-deleteDatabase recorder-probe '])

 // ── Activity reads the launch event, without any prompt. ──
 await page.goto(`${base}/account#activity`)
 await expect(page.getByText(`Started Claude Code with opus in ${SITE} on dev-laptop`,{exact:true})).toBeVisible()

 // ── A viewer and a legacy sign-in mode see neither entry. ──
 viewer=true
 await page.goto(`${base}/machines`)
 await expect(page.getByRole('heading',{name:'dev-laptop',exact:true})).toBeVisible()
 await expect(page.getByRole('button',{name:'Start an agent'})).toHaveCount(0)
 await page.goto(`${base}/sessions?agent=${A}`)
 // The session address shows the Machines page instead of the workspace, under its own name: its heading is there, the workspace's is not.
 await expect(page).toHaveTitle('Machines · reet.sh')
 await expect(page.getByRole('heading',{level:1,name:'Machines',exact:true})).toBeVisible()
 await expect(page.getByRole('heading',{name:'Sessions',exact:true,level:1})).toHaveCount(0)
 await expect(page.getByRole('button',{name:'Start a new session'})).toHaveCount(0)
 viewer=false;authMode='none'
 await page.goto(`${base}/machines`)
 await expect(page.getByRole('heading',{name:'dev-laptop',exact:true})).toBeVisible()
 await expect(page.getByRole('button',{name:'Start an agent'})).toHaveCount(0)
 await page.goto(`${base}/sessions?agent=${A}`)
 // The session address shows the Machines page instead of the workspace, under its own name: its heading is there, the workspace's is not.
 await expect(page).toHaveTitle('Machines · reet.sh')
 await expect(page.getByRole('heading',{level:1,name:'Machines',exact:true})).toBeVisible()
 await expect(page.getByRole('heading',{name:'Sessions',exact:true,level:1})).toHaveCount(0)
 await expect(page.getByRole('button',{name:'Start a new session'})).toHaveCount(0)

 // A picture pasted before a start goes to the server under the start's own id, and the prompt is sent as it was typed.
 viewer=false;authMode='accounts'
 tmachines[0].capabilities.uploads=true
 const paste=name=>page.evaluate(name => {
  const image = new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])], name, {type:'image/png'})
  const transfer = new DataTransfer()
  transfer.items.add(image)
  const event = new Event('paste', {bubbles:true, cancelable:true})
  Object.defineProperty(event, 'clipboardData', {value: transfer})
  document.querySelector('.launch-page textarea').dispatchEvent(event)
 }, name)
 await page.goto(`${base}/sessions?agent=${A}`)
 d=await openFromSidebar();p=parts(d)
 await p.prompt.fill('look at this please')
 await paste('shot.png')
 await expect(d.getByRole('list',{name:'Images to attach'})).toBeVisible()
 await expect(d.getByText('shot.png',{exact:false})).toBeVisible()
 const imagePosts=posts.length
 await p.start.click()
 await landed()
 expect(posts.length).toBe(imagePosts+1)
 expect(server.seen.images).toEqual([{id:body(-1).requestId,n:0,type:'image/png'}])
 expect(body(-1)).toMatchObject({title:'Look at this please',titleOrigin:'prompt',prompt:'look at this please',images:1})
 // A blank prompt names the session from the agent and folder, and says so: the controller may replace that name once.
 // With a picture and no words it is the same.
 for(const pictures of [0,1]){
  d=await openFromSidebar();p=parts(d)
  await p.folder.selectOption(SITE)
  if(pictures)await paste('only.png')
  await p.start.click()
  await landed()
  expect(body(-1)).toEqual({agentId:A,requestId:body(-1).requestId,title:'Claude Code \u00b7 site',cols:100,rows:30,tool:'claude',dir:SITE,titleOrigin:'fallback',where:'machine',...(pictures?{images:pictures}:{})})
 }
 // The images are named under the prompt, which must leave room for that: an 8,000-byte prompt with one is refused, and the
 // dialog keeps both.
 d=await openFromSidebar();p=parts(d)
 await p.prompt.fill(`${'a'.repeat(7990)} b`)
 await paste('long.png')
 await p.start.click()
 await expect(p.status).toHaveText('The image paths push the opening prompt past 8,000 bytes. Shorten the prompt or remove an image.')
 await expect(p.prompt).toBeFocused()
 await expect(d.getByRole('list',{name:'Images to attach'})).toBeVisible()
 await page.keyboard.press('Escape')
 await expect(d).toHaveCount(0)
 tmachines[0].capabilities.uploads=false

 // YOLO from the start dialog, as the left panel opens it: offered only when the account, the machine and the agent allow it,
 // confirmed before it counts, never remembered, and sent as yolo:true only then.
 // The steps before this one left a viewer and a legacy sign-in; this is the owner again, with the machine accepting YOLO.
 viewer=false;authMode='accounts'
 tmachines[0].capabilities.yolo=true
 account.yolo=false
 d=await openAt(A);p=parts(d)
 await p.pick('Cline')
 await expect(d.getByRole('radio',{name:'YOLO',exact:true})).toBeDisabled()
 await expect(d.getByText('An owner or admin can allow YOLO for this account in Settings.')).toBeVisible()
 await page.keyboard.press('Escape')
 account.yolo=true
 d=await openAt(A);p=parts(d)
 await p.pick('Cline')
 const yolo=d.getByRole('radio',{name:'YOLO',exact:true}),askMe=d.getByRole('radio',{name:'Ask me',exact:true}),confirm=page.getByRole('alertdialog')
 await expect(yolo).toBeEnabled()
 await expect(askMe).toBeChecked()
 await yolo.click()
 await expect(confirm).toContainText('Start this session on YOLO?')
 await expect(confirm).toContainText('Your account allows YOLO')
 await confirm.getByRole('button',{name:'Keep asking me'}).click()
 await expect(confirm).toHaveCount(0)
 await expect(askMe).toBeChecked()
 let yoloPosts=posts.length
 await p.start.click()
 await landed()
 expect(posts.length).toBe(yoloPosts+1)
 expect(JSON.parse(posts.at(-1))).not.toHaveProperty('yolo')
 d=await openAt(A);p=parts(d)
 await p.pick('Cline')
 await d.getByRole('radio',{name:'YOLO',exact:true}).click()
 await page.getByRole('alertdialog').getByRole('button',{name:'Start with YOLO'}).click()
 await expect(d.getByRole('radio',{name:'YOLO',exact:true})).toBeChecked()
 // One line, true for the choice: nothing beside it still promises to ask.
 await expect(d.getByText('Cline edits files and runs commands without asking you.',{exact:true})).toBeVisible()
 await expect(d.getByText(/asks before|own prompts apply/)).toHaveCount(0)
 // Changing the machine or the agent drops the confirmation: it named them.
 await p.pick('Codex')
 await expect(d.getByRole('radio',{name:'Ask me',exact:true})).toBeChecked()
 await p.pick('Cline')
 await d.getByRole('radio',{name:'YOLO',exact:true}).click()
 await page.getByRole('alertdialog').getByRole('button',{name:'Start with YOLO'}).click()
 // A reply that never came: the form keeps saying what was asked for, though the machine has since stopped taking YOLO.
 server.lose('post')
 yoloPosts=posts.length
 await p.start.click()
 await expect(p.retry).toBeVisible()
 tmachines[0].capabilities.yolo=false
 const yoloReads=machineReads
 await page.evaluate(()=>window.dispatchEvent(new Event('online')))
 await expect.poll(()=>machineReads).toBeGreaterThan(yoloReads)
 await settle()
 await expect(d.getByRole('radio',{name:'YOLO',exact:true})).toBeChecked()
 await expect(d.getByText('Cline edits files and runs commands without asking you.',{exact:true})).toBeVisible()
 tmachines[0].capabilities.yolo=true
 await p.retry.click()
 await landed()
 expect(posts.length).toBe(yoloPosts+2)
 expect(posts.at(-1)).toBe(posts.at(-2))
 expect(JSON.parse(posts.at(-1))).toMatchObject({yolo:true})
 // So does changing between a chat and the agent's own terminal: the confirmation's sentence was about one of them.
 Object.assign(tmachines[0].capabilities,{acp:true,acpAgents:[{tool:'codex',adapter:'codex-acp',state:'available',minimumVersion:'2.6.0'}]})
 d=await openAt(A);p=parts(d)
 await p.pick('Codex')
 await expect(d.getByLabel('Session',{exact:true})).toHaveValue('reet')
 await d.getByRole('radio',{name:'YOLO',exact:true}).click()
 await page.getByRole('alertdialog').getByRole('button',{name:'Start with YOLO'}).click()
 await expect(d.getByRole('radio',{name:'YOLO',exact:true})).toBeChecked()
 await expect(d.getByText('reet says yes wherever Codex asks you.',{exact:false})).toBeVisible()
 await expect(d.getByText(/asks before|starts read only/)).toHaveCount(0)
 await d.getByLabel('Session',{exact:true}).selectOption('terminal')
 await expect(d.getByRole('radio',{name:'Ask me',exact:true})).toBeChecked()
 await page.keyboard.press('Escape')
 delete tmachines[0].capabilities.acp;delete tmachines[0].capabilities.acpAgents
 // The opening prompt and YOLO can be chosen before the project, machine and agent on the right: YOLO asks for its
 // confirmation once those are named, and Start sends both the typed prompt and the confirmed YOLO.
 await page.goto(`${base}/sessions`)
 await expect(sidebarEntry()).toBeEnabled()
 d=await openFromSidebar(false);p=parts(d)
 await expect(p.machine).toHaveValue('')
 await expect(p.prompt).toBeEnabled()
 await p.prompt.fill('tidy the readme')
 await expect(d.getByRole('radio',{name:'YOLO',exact:true})).toBeEnabled()
 await d.getByRole('radio',{name:'YOLO',exact:true}).click()
 await expect(d.getByRole('radio',{name:'YOLO',exact:true})).toBeChecked()
 await expect(page.getByRole('alertdialog')).toHaveCount(0)
 // Not confirmed yet, so nothing says the agent will not ask.
 await expect(d.getByText('Starts only after a confirmation.',{exact:true})).toBeVisible()
 await expect(d.getByText(/without asking you/)).toHaveCount(0)
 await p.project.selectOption({label:'No project: start in a folder'})
 await p.machine.selectOption(A)
 await expect(page.getByRole('alertdialog')).toContainText('Start this session on YOLO?')
 await page.getByRole('alertdialog').getByRole('button',{name:'Start with YOLO'}).click()
 await expect(d.getByRole('radio',{name:'YOLO',exact:true})).toBeChecked()
 await expect(p.prompt).toHaveValue('tidy the readme')
 const earlyYoloPosts=posts.length
 await p.start.click()
 await landed()
 expect(posts.length).toBe(earlyYoloPosts+1)
 expect(JSON.parse(posts.at(-1))).toMatchObject({prompt:'tidy the readme',yolo:true})
 // A machine that does not accept it says so and keeps Ask me.
 tmachines[0].capabilities.yolo=false
 d=await openAt(A);p=parts(d)
 await p.pick('Cline')
 await expect(d.getByRole('radio',{name:'YOLO',exact:true})).toBeDisabled()
 await expect(d.getByText('dev-laptop doesn’t accept YOLO sessions.')).toBeVisible()
 await page.keyboard.press('Escape')

 // AGY uses the shared picker and sends its tool id, custom model and effort.
 // A one-word prompt goes through the CLI's interactive prompt flag.
 d=await openAt(A);p=parts(d)
 await expect(p.opt('Google Antigravity (AGY)')).toBeDisabled()
 await expect(p.agentWhy).toContainText('Google Antigravity (AGY) · Not installed on dev-laptop')
 await page.keyboard.press('Escape')
 tmachines[0].capabilities.tools.push('antigravity')
 d=await openAt(A);p=parts(d)
 await p.pick('Google Antigravity (AGY)')
 await expect(p.effort).toBeVisible()
 await p.effort.selectOption('high')
 await pickOtherModel(d,'custom-model')
 await p.prompt.fill('update')
 await expect(d.getByRole('radio',{name:'Ask me',exact:true})).toBeChecked()
 const agyPosts=posts.length
 await p.start.click()
 await landed()
 expect(posts.length).toBe(agyPosts+1)
 expect(JSON.parse(posts.at(-1))).toMatchObject({tool:'antigravity',model:'custom-model',effort:'high',prompt:'update'})
 expect(JSON.parse(posts.at(-1))).not.toHaveProperty('yolo')
 tmachines[0].capabilities.agentsV2=false
 d=await openAt(A);p=parts(d)
 await expect(p.opt('Google Antigravity (AGY)')).toBeDisabled()
 await expect(p.agentWhy).toContainText('Google Antigravity (AGY) · Update reet on that machine')
 await page.keyboard.press('Escape')
 tmachines[0].capabilities.agentsV2=true

 // GitHub Copilot starts in a terminal session only: it has no Session choice. It sends its tool id, a typed model,
 // effort and a one-word prompt, and is refused on a machine that does not report it.
 d=await openAt(A);p=parts(d)
 await expect(p.opt('GitHub Copilot')).toBeDisabled()
 await expect(p.agentWhy).toContainText('GitHub Copilot · Not installed on dev-laptop')
 await page.keyboard.press('Escape')
 tmachines[0].capabilities.tools.push('copilot')
 d=await openAt(A);p=parts(d)
 await p.pick('GitHub Copilot')
 await expect(d.getByLabel('Session',{exact:true})).toHaveCount(0)
 await expect(p.plan.last()).toHaveText('GitHub Copilot, in a terminal')
 await expect(p.trust).toHaveCount(0)
 await expect(p.effort).toBeVisible()
 await p.effort.selectOption('medium')
 await pickOtherModel(d,'typed-model')
 await p.prompt.fill('update')
 await expect(d.getByRole('radio',{name:'Ask me',exact:true})).toBeChecked()
 const copilotPosts=posts.length
 await p.start.click()
 await landed()
 expect(posts.length).toBe(copilotPosts+1)
 expect(JSON.parse(posts.at(-1))).toMatchObject({tool:'copilot',model:'typed-model',effort:'medium',prompt:'update'})
 expect(JSON.parse(posts.at(-1))).not.toHaveProperty('yolo')
 expect(JSON.parse(posts.at(-1))).not.toHaveProperty('structured')
 tmachines[0].capabilities.agentsV2=false
 d=await openAt(A);p=parts(d)
 await expect(p.opt('GitHub Copilot')).toBeDisabled()
 await expect(p.agentWhy).toContainText('GitHub Copilot · Update reet on that machine')
 await page.keyboard.press('Escape')
 tmachines[0].capabilities.agentsV2=true

 // A chat whose descriptor names no thought levels still offers the start levels when the machine can carry effort,
 // and the chosen level is sent with the create. Without start options the selector stays closed with its explanation.
 tmachines[0].capabilities.tools.push('opencode')
 Object.assign(tmachines[0].capabilities,{acp:true,acpStartOptions:true,acpAgents:[{tool:'opencode',adapter:'opencode',state:'available'}]})
 d=await openAt(A);p=parts(d)
 await p.pick('OpenCode')
 const chatEffort=d.getByRole('combobox',{name:'Effort',exact:true})
 await expect(chatEffort).toBeEnabled()
 await chatEffort.selectOption('high')
 await p.prompt.fill('update the readme')
 const chatPosts=posts.length
 // What the folder brings runs with this chat, so the person says they trust it: Start asks for the tick and sends nothing.
 await p.start.click()
 await expect(p.status).toHaveText('Tick “I trust this folder” to start the chat.')
 await expect(p.trust).toBeFocused()
 await expect(p.trust).toHaveAttribute('aria-invalid','true')
 await settle()
 expect(posts.length).toBe(chatPosts)
 // The word is for the folder it was given for, and the agent.
 await p.trust.check()
 await p.folder.selectOption(SITE)
 await expect(p.trust).not.toBeChecked()
 await p.trust.check()
 await p.pick('Claude Code')
 await expect(p.trust).toHaveCount(0)
 await p.folder.selectOption({label:'Home folder'})
 await p.pick('OpenCode')
 await expect(p.trust).not.toBeChecked()
 await chatEffort.selectOption('high')
 await p.trust.check()
 await p.start.click()
 await landed()
 expect(posts.length).toBe(chatPosts+1)
 expect(JSON.parse(posts.at(-1))).toMatchObject({tool:'opencode',structured:true,trust:true,effort:'high',prompt:'update the readme'})
 tmachines[0].capabilities.acpStartOptions=false
 d=await openAt(A);p=parts(d)
 await p.pick('OpenCode')
 await expect(d.getByRole('combobox',{name:'Effort',exact:true})).toBeDisabled()
 await expect(d.getByText('Update reet on this machine to choose Gaffer effort before starting.')).toBeVisible()
 await page.keyboard.press('Escape')
 delete tmachines[0].capabilities.acpStartOptions;delete tmachines[0].capabilities.acp;delete tmachines[0].capabilities.acpAgents
 tmachines[0].capabilities.tools=tmachines[0].capabilities.tools.filter(id=>id!=='opencode')

 // A repository project whose worktrees are switched off still starts in one: the controller isolates any agent start in
 // a saved repository. The latest-code choice is therefore offered, and travels with that worktree, so a folder behind
 // GitHub can still start from GitHub's latest commit.
 saveProjects({...projectFixture(),baseBranch:'main',worktreeDefault:'no'})
 d=await openAt(A);p=parts(d)
 await p.project.selectOption(PROJECT_ID)
 await expect(d.getByText('Code for this worktree',{exact:true})).toBeVisible()
 await d.getByRole('button',{name:/GitHub’s latest/}).click()
 // A base branch GitHub does not have is said before the start, which would be refused.
 const answered=baseAnswer
 baseHold=Promise.resolve();baseAnswer={base:'main',relation:'ahead',local:'a'.repeat(40),start:'a'.repeat(40)}
 await d.getByRole('button',{name:'Check GitHub',exact:true}).click()
 await expect(d.getByText('GitHub has no main yet, so there is no latest to start from. Choose This machine’s copy, or push the branch.')).toBeVisible()
 baseAnswer={...baseAnswer,remote:'b'.repeat(40)}
 await d.getByRole('button',{name:'Check again',exact:true}).click()
 await expect(d.getByText('has commits GitHub doesn’t have. Starting from GitHub’s latest would leave them out.')).toBeVisible()
 // A machine that could not compare them does not say that there is no remote: a last fetched copy may still start.
 baseAnswer={base:'main',relation:'no_remote',local:'a'.repeat(40),start:'a'.repeat(40)}
 await d.getByRole('button',{name:'Check again',exact:true}).click()
 await expect(d.getByText('dev-laptop can’t compare main with GitHub: the folder may have no GitHub remote, or the machine no GitHub sign-in. GitHub’s latest is then only what was last fetched, if anything. This machine’s copy always starts.')).toBeVisible()
 // A branch on neither side is refused with either choice.
 baseAnswer={code:'base_missing',field:'base',error:'That branch isn\'t in the repository on dev-laptop.'}
 await d.getByRole('button',{name:'Check again',exact:true}).click()
 await expect(d.getByText('Couldn’t find main on dev-laptop or read it from GitHub, so a start is likely to be refused with either choice. Choose another base branch, or create this one on GitHub.')).toBeVisible()
 await expect(d.getByText('Either choice still starts',{exact:false})).toHaveCount(0)
 baseAnswer={code:'not_repo_root',field:'dir',error:'That folder isn\'t the top of a git repository.'}
 await d.getByRole('button',{name:'Check again',exact:true}).click()
 await expect(d.getByText('That folder isn\'t the top of a git repository. A start is likely to be refused with either choice.')).toBeVisible()
 baseHold=null;baseAnswer=answered
 await p.pick('Claude Code')
 await p.prompt.fill('update the readme')
 const latestPosts=posts.length
 await p.start.click()
 await landed()
 expect(posts.length).toBe(latestPosts+1)
 const latestBody=JSON.parse(posts.at(-1))
 expect(latestBody).toMatchObject({agentId:A,dir:PROJECT_DIR,base:'main',pullLatest:true,projectId:PROJECT_ID})
 expect(latestBody.worktree).toMatch(/^[0-9a-f]{32}$/)
 // A chat there gets a worktree too, made by the controller, so the choice it is offered goes with it.
 Object.assign(tmachines[0].capabilities,{acp:true,acpAgents:[{tool:'codex',adapter:'codex-acp',state:'available',minimumVersion:'2.6.0'}]})
 d=await openAt(A);p=parts(d)
 await p.project.selectOption(PROJECT_ID)
 await d.getByRole('button',{name:/GitHub’s latest/}).click()
 await p.pick('Codex')
 await expect(d.getByLabel('Session',{exact:true})).toHaveValue('reet')
 await p.prompt.fill('update the readme')
 await p.start.click()
 await landed()
 expect(posts.length).toBe(latestPosts+2)
 const latestChat=JSON.parse(posts.at(-1))
 expect(latestChat).toMatchObject({tool:'codex',structured:true,pullLatest:true,projectId:PROJECT_ID})
 expect(latestChat).not.toHaveProperty('worktree')
 delete tmachines[0].capabilities.acp;delete tmachines[0].capabilities.acpAgents
 // While the machine is asked where that worktree would start, the dialog is as locked as while it starts: nothing
 // can be changed that the start already under way would not carry.
 let releaseBase;baseHold=new Promise(resolve=>{releaseBase=resolve})
 d=await openAt(A);p=parts(d)
 await p.project.selectOption(PROJECT_ID)
 await p.pick('Claude Code')
 await p.prompt.fill('update the readme')
 const heldPosts=posts.length
 await p.start.click()
 await expect(d.getByText('Checking where this starts on dev-laptop…',{exact:true})).toBeVisible()
 await expect(p.prompt).toBeDisabled()
 await expect(d.getByRole('radio',{name:'Ask me',exact:true})).toBeDisabled()
 releaseBase();baseHold=null
 await landed()
 expect(posts.length).toBe(heldPosts+1)
 expect(JSON.parse(posts.at(-1))).toMatchObject({prompt:'update the readme',projectId:PROJECT_ID})
 saveProjects()

 // A second saved project on the same machine can join the session, labelled Reference; one on another machine is not offered.
 saveProjects(projectFixture(),{...projectFixture(),id:'fp2',name:'Docs',dir:'/home/dev/work/docs'},{...projectFixture(),id:'fp3',name:'Elsewhere',host:B,machine:'old-box'})
 d=await openAt(A);p=parts(d)
 await p.project.selectOption(PROJECT_ID)
 await d.getByText('Also in this session (optional)').click()
 await expect(d.getByRole('checkbox',{name:'Elsewhere'})).toHaveCount(0)
 await d.getByRole('checkbox',{name:'Docs'}).check()
 await d.getByLabel('Docs: how this session uses it').selectOption('reference')
 await p.pick('Claude Code')
 await p.prompt.fill('compare the two')
 const withPosts=posts.length
 await p.start.click()
 await landed()
 expect(posts.length).toBe(withPosts+1)
 expect(JSON.parse(posts.at(-1))).toMatchObject({projectId:PROJECT_ID,with:[{projectId:'fp2',label:'reference'}]})
 // Another project that does not allow YOLO takes back a yes that was given, as this session could write there too. Left
 // out, YOLO can be chosen again, and asks again.
 tmachines[0].capabilities.yolo=true
 saveProjects(projectFixture(),{...projectFixture(),id:'fp2',name:'Docs',dir:'/home/dev/work/docs',noYolo:true})
 d=await openAt(A);p=parts(d)
 const onYolo=()=>d.getByRole('radio',{name:'YOLO',exact:true}),onAsk=()=>d.getByRole('radio',{name:'Ask me',exact:true})
 const whyNot=name=>d.getByText(`${name} does not allow YOLO.`,{exact:true})
 await p.project.selectOption(PROJECT_ID)
 await onYolo().click()
 await page.getByRole('alertdialog').getByRole('button',{name:'Start with YOLO'}).click()
 await expect(onYolo()).toBeChecked()
 await expect(whyNot('Docs')).toHaveCount(0)
 await d.getByText('Also in this session (optional)').click()
 await d.getByRole('checkbox',{name:'Docs'}).check()
 await expect(whyNot('Docs')).toBeVisible()
 await expect(onYolo()).toBeDisabled()
 await expect(onAsk()).toBeChecked()
 await expect(d.getByRole('radiogroup',{name:'Approvals'})).toHaveAccessibleDescription(/Docs does not allow YOLO\./)
 await d.getByRole('checkbox',{name:'Docs'}).uncheck()
 await expect(whyNot('Docs')).toHaveCount(0)
 await expect(onYolo()).toBeEnabled()
 await expect(onAsk()).toBeChecked()
 // The project itself, chosen or named by its folder: Ask me stays, and starts there.
 saveProjects({...projectFixture(),noYolo:true})
 for(const how of ['folder','project']){
  d=await (async()=>{await page.keyboard.press('Escape');await expect(dialog()).toHaveCount(0);return openAt(A)})();p=parts(d)
  await p.pick('Cline')
  if(how==='folder')await p.folder.selectOption(SITE)
  else await p.project.selectOption(PROJECT_ID)
  await expect(whyNot('Site')).toBeVisible()
  await expect(onYolo()).toBeDisabled()
  await expect(onAsk()).toBeEnabled()
 }
 if(process.env.REET_SHOTS)for(const [width,scheme] of [[1360,'light'],[1360,'dark'],[390,'light'],[390,'dark']]){
  await page.setViewportSize({width,height:900});await page.evaluate(t=>{document.documentElement.dataset.theme=t},scheme)
  await whyNot('Site').scrollIntoViewIfNeeded()
  await page.screenshot({path:`${process.env.REET_SHOTS}/no-yolo-start-${width}-${scheme}.png`})
 }
 await page.setViewportSize({width:1360,height:900});await page.evaluate(t=>{document.documentElement.dataset.theme=t},theme)
 await p.prompt.fill('ask me first')
 const askPosts=posts.length
 await p.start.click()
 await landed()
 expect(posts.length).toBe(askPosts+1)
 expect(body(-1)).toMatchObject({projectId:PROJECT_ID,prompt:'ask me first'})
 expect(body(-1)).not.toHaveProperty('yolo')
 saveProjects()

 // A repository From GitHub, chosen from the machine's list: the start says which, and the machine clones it as the start goes on.
 Object.assign(tmachines[0].capabilities,{repoClone:true,repoList:true})
 d=await openAt(A);p=parts(d)
 await p.project.selectOption({label:'A repository from GitHub…'})
 await expect(p.folder).toHaveCount(0)
 const ghField=d.getByRole('combobox',{name:'Repository',exact:true})
 await ghField.click()
 await d.getByRole('listbox',{name:"dev-laptop's repositories"}).getByRole('option',{name:/acme\/site/}).click()
 await expect(ghField).toHaveValue('acme/site')
 await expect(d.getByText('reet clones it to ~/reet/repos/acme/site on dev-laptop and starts the agent there. Once its sessions are done reet removes the clone, unless that would lose work.',{exact:true})).toBeVisible()
 await p.pick('Claude Code')
 await p.prompt.fill('tidy the readme')
 await p.start.click()
 await landed()
 expect(body(-1)).toEqual({agentId:A,requestId:body(-1).requestId,title:'Tidy the readme',cols:100,rows:30,tool:'claude',prompt:'tidy the readme',titleOrigin:'prompt',where:'machine',repo:'acme/site'})
 // Once it is a project it is used as it is: nothing is cloned a second time.
 // Its own default agent applies, as when it is chosen by hand. That is not the agent that was pressed for, so it takes a press
 // of its own.
 GH_PROJECT.defaultTool='codex'
 saveProjects(GH_PROJECT)
 d=await openAt(A);p=parts(d)
 await p.project.selectOption({label:'A repository from GitHub…'})
 await d.getByRole('combobox',{name:'Repository',exact:true}).fill('acme/site')
 await expect(d.getByText('Starts in your project site, /home/dev/reet/repos/acme/site.',{exact:true})).toBeVisible()
 // The agent works in a worktree of that project, not in its folder.
 await expect(p.plan).toHaveText(['dev-laptop','New worktree of /home/dev/reet/repos/acme/site, from main','Claude Code, in a terminal'])
 await p.prompt.fill('tidy the readme again')
 const reusePosts=posts.length
 await p.start.click()
 await expect(d.getByText('The agent is now Codex: press Start again if that is right.',{exact:true})).toBeVisible()
 await expect(p.agent).toBeFocused()
 await expect(p.plan).toHaveText(['dev-laptop','New worktree of /home/dev/reet/repos/acme/site, from main','Codex, in a terminal'])
 expect(posts.length).toBe(reusePosts)
 await p.start.click()
 await landed()
 expect(posts.length).toBe(reusePosts+1)
 expect(body(-1)).toEqual({agentId:A,requestId:body(-1).requestId,title:'Tidy the readme again',cols:100,rows:30,tool:'codex',dir:GH_PROJECT.dir,prompt:'tidy the readme again',projectId:'fp-gh',base:'main',worktree:expect.stringMatching(/^[0-9a-f]{32}$/),project:'site',titleOrigin:'prompt',where:'machine'})
 GH_PROJECT.defaultTool=''
 // It turns out at the press to be a project that does not allow YOLO, which the page had not read: nothing starts on Ask me
 // that was pressed for on YOLO, until it is pressed for so.
 saveProjects()
 d=await openAt(A);p=parts(d)
 await p.project.selectOption({label:'A repository from GitHub…'})
 await d.getByRole('combobox',{name:'Repository',exact:true}).fill('acme/site')
 await p.pick('Cline')
 await p.prompt.fill('tidy the readme on yolo')
 await onYolo().click()
 await page.getByRole('alertdialog').getByRole('button',{name:'Start with YOLO'}).click()
 await expect(onYolo()).toBeChecked()
 GH_PROJECT.noYolo=true
 saveProjects(GH_PROJECT)
 const latePosts=posts.length
 await p.start.click()
 await expect(d.getByText('site does not allow YOLO. The session now starts on Ask me: press Start again if that is right.',{exact:true})).toBeVisible()
 await expect(onYolo()).toBeDisabled()
 expect(posts.length).toBe(latePosts)
 await p.start.click()
 await landed()
 expect(posts.length).toBe(latePosts+1)
 expect(body(-1)).not.toHaveProperty('yolo')
 // Known already, its repository says so before a press.
 d=await openAt(A);p=parts(d)
 await p.pick('Cline')
 await p.project.selectOption({label:'A repository from GitHub…'})
 await d.getByRole('combobox',{name:'Repository',exact:true}).fill('acme/site')
 await expect(whyNot('site')).toBeVisible()
 await expect(onYolo()).toBeDisabled()
 await p.close.click()
 await expect(d).toHaveCount(0)
 delete GH_PROJECT.noYolo
 tmachines[0].capabilities.yolo=false
 saveProjects()
 delete tmachines[0].capabilities.repoClone;delete tmachines[0].capabilities.repoList
 // ── Skills the chosen machine and agent do not have: a warning under the prompt, and a disabled row in Use a skill. ──
 machineSkillAnswer={skills:[],missing:['pdf','draft-only'],host:'dev-laptop',machineSeen:1}
 machineSkillReads.length=0
 d=await openAt(A);p=parts(d)
 await expect.poll(()=>machineSkillReads.length).toBeGreaterThan(0)
 expect(machineSkillReads.at(-1)).toContain('tool=claude')
 const lackLine=d.locator('[data-missing-skills]')
 await p.prompt.fill('Use the pdf-forms skill.')
 await expect(lackLine).toHaveCount(0)
 await p.prompt.fill('Use the PDF skill: fill it. Use the draft-only skill.')
 await expect(lackLine).toHaveText('! dev-laptop does not have these skills for Claude Code yet: pdf, draft-only. The agent will not find them.')
 await expect(lackLine).toHaveAttribute('role','status')
 await p.prompt.fill('')
 await expect(lackLine).toHaveCount(0)
 await d.getByRole('button',{name:'Use a skill',exact:true}).click()
 const rows=page.getByRole('option')
 await expect(rows.filter({hasText:'draft-only'})).toHaveCount(1)
 await expect(rows.filter({hasText:'review'})).toBeEnabled()
 await expect(rows.filter({hasText:'pdf'})).toBeDisabled()
 await expect(rows.filter({hasText:'draft-only'})).toBeDisabled()
 await expect(page.getByText('Not on dev-laptop for Claude Code yet.').first()).toBeVisible()
 if(process.env.REET_SHOTS)await page.screenshot({path:`${process.env.REET_SHOTS}/picker.png`})
 await page.keyboard.press('Escape')
 // A failed read shows nothing and blocks nothing; a phone width and the dark theme keep the line readable.
 await p.prompt.fill('Use the pdf skill.')
 await expect(lackLine).toHaveCount(1)
 for(const [width,scheme] of [[390,'light'],[390,'dark'],[1360,'dark'],[1360,'light']]){
  await page.setViewportSize({width,height:900});await page.evaluate(t=>{document.documentElement.dataset.theme=t},scheme)
  await lackLine.scrollIntoViewIfNeeded();await expect(lackLine).toBeVisible()
  const box=await lackLine.boundingBox(),dbox=await d.boundingBox()
  expect(box.x).toBeGreaterThanOrEqual(dbox.x);expect(box.x+box.width).toBeLessThanOrEqual(dbox.x+dbox.width+1)
  const colour=await lackLine.evaluate(e=>getComputedStyle(e).color)
  expect(colour).not.toBe(await p.prompt.evaluate(e=>getComputedStyle(e).backgroundColor))
  if(process.env.REET_SHOTS)await d.screenshot({path:`${process.env.REET_SHOTS}/missing-${width}-${scheme}.png`})
 }
 await page.setViewportSize({width:1360,height:900});await page.evaluate(t=>{document.documentElement.dataset.theme=t},theme)
 await page.keyboard.press('Escape')
 expect(errors).toEqual([])
 console.log(`Start an agent UI passed: the three entry points with the machine preselected and focus returned, agents offered from the shared catalogue (Cline under agents-v2, the old three otherwise, not installed and update reet reasons), the shared model picker with the agent default, the machine list by provider, suggestions, favourites with a working star, Other with cleanModel sent, a project's model and thinking re-resolved on machine and agent changes, the account's defaults without a project, a failed model read as a status line only, the phone picker as a bottom sheet, folder choices and typed paths, prompt rules and byte counter, a pasted image sent before the start that names it, the sentence with and without a prompt, exact create bodies (model and effort only when set, plain shells unchanged), the page of the start opened and listed by its title, a lost reply and a 5xx retried with the same id and body while Close and Escape wait and a second submit sends nothing, seven definite refusals with exact sentences, focus and a new id each, a 503 kept for retry, Not listed? from both pages, a failed readiness read said and cleared, nothing in storage or addresses, the Activity line, no entry for viewers or legacy sign-in, and a matrix of 24 states at 1360, 768, 390 and 320px in light and dark with no sideways scroll, nothing past the dialog's edges and each primary action reachable and uncovered, Escape from both entry points at every size returning focus without a request, a reduced-motion run and only numeric recap markers in tab storage. Unmocked: ${[...new Set(unmocked)].join(', ')||'none'}.`)
}finally{await browser.close()}

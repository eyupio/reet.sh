import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { openWorkspace, fullPlan, startedOn } from './helpers/workspace.mjs'

// Gaffer owns an outcome: it proposes the sessions, the person edits and approves the plan, and only then are the
// sessions started through the ordinary launch and put in Gaffer's care. Nothing starts on the model's say-so.
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173'
const shots=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-gaffer-outcome'
await mkdir(shots,{recursive:true})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const now=Date.now(),pid='a'.repeat(32),generalId='f'.repeat(32)
const pins={providerId:pid,providerRevision:4,model:'gaffer-model',contextRevision:0,workerRevision:0}
const provider={id:pid,revision:4,name:'Workshop Gaffer',kind:'openai_compatible',baseUrl:'https://example.test/v1',model:'gaffer-model',enabled:true,isDefault:true,localOnly:false,allowSessions:false,allowCode:false,hasKey:true,createdAt:now,updatedAt:now}
const machines=[
  {agentId:'a1',host:'workshop',ready:true,capabilities:{launch:true,yolo:true,acp:true,acpStartOptions:true,acpAgents:[{tool:'claude',adapter:'claude-agent-acp',state:'available',options:[{id:'effort',category:'thought_level',values:['default','low','medium','high','max']}]},{tool:'codex',adapter:'codex-acp',state:'missing'},{tool:'opencode',adapter:'opencode',state:'available'}]}},
  {agentId:'a2',host:'attic',ready:false,capabilities:{launch:true,acp:true,acpAgents:[{tool:'claude',adapter:'claude-agent-acp',state:'available'}]}},
]
const folder=(id,name,host,machine,isRepo=true)=>({id,host,machine,dir:`/work/${name}`,name,isRepo,baseBranch:'',worktreeDefault:'',colour:'',createdAt:now,updatedAt:now})
const projects=[folder('p-billing','billing','a1','workshop'),folder('p-attic','attic-notes','a2','attic'),folder('p-notes','notes','a1','workshop',false)]
const objective='Ship CSV export for billing.'
const proposed={summary:'Two independent halves: the endpoint, then the button.',model:'gaffer-model',usageReported:true,inputTokens:40,outputTokens:60,sessions:[
  // Gaffer's assessment: this code stage is harder than code usually is, and it says why. The rest take their defaults.
  {title:'Export API',prompt:'Add the CSV export endpoint with tests. Raise a pull request. Do not merge.',stages:[{kind:'code',tier:'heavy',tierWhy:'The export reads the billing ledger while it is being written.'},{kind:'review'},{kind:'test'},{kind:'pr'},{kind:'babysit'},{kind:'merge'}]},
  // Gaffer split this pipeline's code stage into two parts of different work, the first of them light.
  {title:'Export button',prompt:'Add the export button to the billing page. Raise a pull request. Do not merge.',stages:[{kind:'code',part:'Button',brief:'Add the button and wire it to the endpoint.',tier:'light',tierWhy:'Wiring only.'},{kind:'code',part:'Empty state',brief:'Draw the empty state.'},{kind:'review'},{kind:'test'},{kind:'pr'},{kind:'babysit'},{kind:'merge'}]},
]}
const revised={summary:'One session, end to end: the endpoint, its tests and the button together.',model:'gaffer-model',usageReported:true,inputTokens:25,outputTokens:35,sessions:[
  {title:'Export, end to end',prompt:'Build the CSV export API and its button with tests. Raise a pull request. Do not merge.',stages:['plan','code','review','test','pr','babysit'].map(kind=>({kind}))},
]}
const cid=n=>String(n).repeat(32)
const PNG=Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Y9Z0GQAAAAASUVORK5CYII=','base64')

const oid='e'.repeat(32)
const planId='b'.repeat(32)
// `settles` is how the controller's record moves on each read; false keeps it starting until it is stopped.
function fixture({planFails=false,settles=true,crew=null,crewFails=false,crewEmpty=false}={}){
  const box={writes:[],planChecks:0,plans:[],replies:[],approved:[],stops:[],reads:0,goals:[],record:null,planFails,uploads:0,uploaded:0,uploadFails:false,uploadFailAt:0,crew,crewFails,crewEmpty,crewSaves:[]}
  let planAnswer=proposed
  const general={conversation:{id:generalId,sessionId:'',providerId:pid,model:'',revision:1,createdAt:now,updatedAt:now},turns:[]}
  const item=(n,title,prompt,stages=[])=>({key:'abcde'[n],title,prompt,requestId:String(n).repeat(32),state:'waiting',note:'Waiting its turn.',updatedAt:now,stage:0,stages:stages.map(stage=>({...stage,state:'pending',requestId:'r'}))})
  // What the controller does between reads: start one session, follow it, refuse the second, start the third unfollowed.
  const advance=()=>{
    const r=box.record
    if(!r||r.state!=='starting'||!settles)return
    box.reads++;r.revision++
    const [a,b,c]=r.sessions
    if(box.reads===1)Object.assign(a,{state:'starting',note:'Starting the session…'})
    if(box.reads===2){
      Object.assign(a,{state:'following',note:'Started and followed. Gaffer waits for its first progress.',sessionId:'outcome-session-1',conversationId:cid(1)})
      if(a.stages[0])a.stages[0].state='running'
      const goal={...pins,id:cid(1),conversationId:cid(1),sessionId:'outcome-session-1',revision:1,text:`Outcome: ${r.objective}\nThis session’s part: ${a.title}\nKeep this session moving. Do not merge.`,state:'active',note:'Waiting for new worker progress.',maxReviews:r.maxReviews,usedReviews:0,expiresAt:now+r.hours*3600000,createdAt:now,updatedAt:now,nextAt:now,lastSeq:0,summary:'',usageReported:false,inputTokens:0,outputTokens:0}
      box.goals.push({goal,session:{id:'outcome-session-1',agentId:'a1',title:a.title,state:'running'},available:true,attention:false})
      if(b)Object.assign(b,{state:'failed',note:'Not started: That agent isn’t installed on that machine.'})
    }
    if(box.reads>=3){
      if(c)Object.assign(c,{state:'unfollowed',note:'Started, but not followed: Its chat was not ready for follow-up in time. Look after it from the floor.',sessionId:'outcome-session-3'})
      Object.assign(r,{state:'settled',note:'Every session has its answer.'})
    }
  }
  const routes={
    '/api/v2/gaffer/providers':{providers:[provider],presets:[],available:true,canUseLocal:true,maxProviders:12},
    // The account's crew: read when the dialog opens, saved only when the person asks.
    '/api/v2/gaffer/crew':request=>{if(box.crewFails&&request.method()==='GET')return{status:500,json:{error:'The crew could not be read.'}};if(request.method()==='PUT'){box.crew=request.postDataJSON();box.crewSaves.push(box.crew)}return {crew:box.crew??{light:{},standard:{},heavy:{}},saved:!!box.crew||box.crewEmpty,tiers:['light','standard','heavy'],defaults:{}}},
    '/api/v2/folder-projects':{projects,savedWaiting:0},
    '/api/v2/settings/yolo':{allowed:true,changedBy:'owner@example.test'},
    '/api/v2/machines/a1/uploads':request=>{expect(request.method()).toBe('POST');box.uploads++;if(box.uploadFails||box.uploads===box.uploadFailAt)return{status:502,json:{error:'The image could not be uploaded.'}};const path=`/home/dev/launch-uploads/outcome-${++box.uploaded}.png`;return{status:200,headers:{'X-Reet-Upload-Path':path,'X-Reet-Upload-Reference':path},json:{uploaded:'true'}}},
    '/api/v2/profile/model-favourites':{version:1,favourites:[{tool:'claude',model:'starred-model',agentDefault:false}]},
    '/api/v2/machines/a1/models':request=>{const tool=new URL(request.url()).searchParams.get('tool');return {tool,state:'listed',models:[{id:`${tool}/on-the-machine`,provider:'workshop'},...(tool==='claude'?[{id:'sonnet',provider:''},{id:'opus',provider:''},{id:'haiku',provider:''}]:[])],more:false,source:'cli',version:'1',fetchedAt:now,checkedAt:now,reason:'',sentence:''}},
    '/api/v2/gaffer/goals':()=>({goals:box.goals,readAt:now}),
    '/api/v2/gaffer/conversations':request=>new URL(request.url()).searchParams.get('all')==='true'?{conversations:[general.conversation]}:general,
    '/api/v2/terminal/sessions':request=>{expect(request.method()).toBe('GET');return {sessions:(box.record?.sessions??[]).filter(s=>s.sessionId).map(s=>({id:s.sessionId,agentId:'a1',title:s.title,state:'running',structured:true,tool:'claude',dir:'/work/billing',createdAt:now,updatedAt:now,exitCode:null}))}},
    [`/api/v2/gaffer/providers/${pid}/plan`]:async request=>{
      expect(request.method()).toBe('POST');const input=request.postDataJSON();box.plans.push(input)
      await box.planHold
      if(input.reply)box.replies.push(input)
      if(box.planFails)return{status:502,json:{error:'This model did not return a plan. Choose a model that supports tools, or write the plan yourself.'}}
      planAnswer=input.reply?revised:proposed
      // A plan is asked for in the background so a proxy in front of reet never holds the request open.
      return {status:202,json:{id:planId,state:'running'}}
    },
    // box.planStep holds the plan at a step, as a slow provider would; box.planBreaks fails it there.
    [`/api/v2/gaffer/providers/${pid}/plan/${planId}`]:request=>{if(request.method()==='DELETE')return{status:204,json:{}};if(box.planBreaks)return{status:500,json:{error:'The provider could not answer: 503 from the provider.'}};return box.planStep?{state:'running',phase:box.planStep}:planAnswer},
    '/api/v2/gaffer/outcomes/check':request=>{
      expect(request.method()).toBe('POST')
      box.planChecks++
      return {pipelines:[]}
    },
    // `hold` is what a read of the list waits for.
    '/api/v2/gaffer/outcomes':async request=>{
      if(request.method()!=='POST'){await box.hold;advance();return {outcomes:box.record?[box.record]:[]}}
      const input=request.postDataJSON();box.approved.push(input)
      box.record={id:oid,revision:1,objective:input.objective,state:'starting',note:'',agentId:'a1',projectId:input.projectId,projectName:'billing',dir:'/work/billing',tool:input.tool,model:input.model,trust:input.trust,providerId:pid,images:input.images??[],maxReviews:input.maxReviews,hours:input.hours,autoMerge:input.autoMerge,sessions:input.sessions.map((s,n)=>({...item(n,s.title,s.prompt,s.stages),autoMerge:input.autoMerge})),createdAt:now,updatedAt:now}
      return {status:201,json:box.record}
    },
    [`/api/v2/gaffer/outcomes/${oid}/stop`]:request=>{
      box.stops.push(request.postDataJSON());const r=box.record
      Object.assign(r,{state:'stopped',revision:r.revision+1,note:'You stopped this outcome. Sessions already started keep running.'})
      for(const s of r.sessions)if(s.state==='waiting'||s.state==='starting')Object.assign(s,{state:'cancelled',note:'Not started: this outcome was stopped first.'})
      return r
    },
  }
  return {box,routes}
}
// `direct` arrives the way the chat and Home send people: on the Factory page with the outcome dialog already up.
async function openOutcome(w,direct=false){
  if(direct){
    await w.page.goto(base+'/');await w.page.getByRole('button',{name:'Ask Gaffer',exact:true}).click()
    const give=w.page.getByRole('dialog',{name:'Gaffer',exact:true}).getByRole('link',{name:'New Factory outcome',exact:true})
    await expect(give).toHaveAttribute('href','/factory?outcome=1');await give.click()
  } else {
    await w.page.goto(base+'/factory')
    await w.page.getByRole('button',{name:'New Factory outcome',exact:true}).click()
  }
  await expect(w.page.getByRole('heading',{name:'New Factory outcome',exact:true,level:1})).toBeVisible()
  return {floor:w.page.locator('[data-floor]'),outcome:w.page.getByRole('region',{name:'New Factory outcome',exact:true})}
}
const watch=(w,box)=>w.page.on('request',r=>{
  const path=new URL(r.url()).pathname, method=r.method()
  if(!path.startsWith('/api/')||method==='GET'||path==='/api/v2/gaffer/crew'||path==='/api/v2/skill-buddy/recommendations')return
  if(method==='POST'&&path==='/api/v2/gaffer/outcomes/check')return // Dry run: does not save the plan or start anything.
  box.writes.push(`${method} ${path}`)
})

try {
  // Check the actual scroll owner, including the global navigation and bottom tabs. The account is a used one, with a saved
  // crew: a step fits a laptop's window, and where it cannot its buttons are still in view at the top and at the end.
  for (const [width,height] of [[1920,1080],[1440,900],[1440,780],[1366,768],[1024,768],[768,1024],[390,844],[375,667]]) {
    const theme=width===390||width===1366?'dark':'light'
    const f=fixture({crew:{light:{tool:'claude',model:'claude-haiku-4-5',effort:'low'},standard:{tool:'claude',model:'claude-sonnet-4-5',effort:'high'},heavy:{tool:'claude',model:'claude-opus-4-5',effort:'high'}}})
    const w=await openWorkspace(browser,{width,height,theme,touch:width<=768,terminalMachines:machines,routes:f.routes})
    const page=w.page
    try {
      const {outcome}=await openOutcome(w)
      await expect(page.locator('dialog[open]')).toHaveCount(0)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      await expect(outcome.locator('details.advanced')).not.toHaveAttribute('open','')
      await page.evaluate(()=>document.fonts.ready)
      for(const [name,label,primary] of [['describe','Describe it to Gaffer','Ask Gaffer for a plan'],['import','Bring a plan from your agent','Read the work order'],['control','Let your agent run it',/^Copy the prompt/]]){
        await outcome.getByRole('radio',{name:label}).check()
        if(name!=='describe')await expect(outcome.getByLabel('Prompt for your agent')).toBeHidden()
        await page.evaluate(()=>window.scrollTo(0,0))
        const size=await outcome.evaluate(el=>({
          width:document.documentElement.scrollWidth,height:document.documentElement.scrollHeight,
          panels:[...el.querySelectorAll('*')].filter(n=>n.clientHeight&&n.scrollHeight>n.clientHeight+1&&['auto','scroll'].includes(getComputedStyle(n).overflowY)).map(n=>n.className)
        }))
        expect(size.width).toBeLessThanOrEqual(width)
        expect(size.panels).toEqual([])
        if(width>=1440)expect(size.height).toBeLessThanOrEqual(height)
        for(const y of [0,size.height]){
          await page.evaluate(y=>window.scrollTo(0,y),y)
          expect(await outcome.getByRole('button',{name:primary}).evaluate(el=>{const r=el.getBoundingClientRect();return r.bottom<=innerHeight&&document.elementFromPoint(r.left+r.width/2,r.top+r.height/2)===el}),`${name} at ${width}x${height}: its button is out of view or covered`).toBe(true)
        }
        await page.evaluate(()=>window.scrollTo(0,0))
        if([1440,390,1366].includes(width))await page.screenshot({path:`${shots}/${name}-${width}x${height}.png`,fullPage:width>700})
      }
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }

  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const f=fixture(),w=await openWorkspace(browser,{width,height:1000,theme,touch:width<1000,terminalMachines:machines,routes:f.routes})
    watch(w,f.box)
    try {
      const {floor,outcome}=await openOutcome(w,width===1440)
      const ask=outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}),own=outcome.getByRole('button',{name:'Write the plan myself',exact:true})
      // Nothing can be asked until there is an outcome, a connected project and an agent that can chat.
      await expect(ask).toBeDisabled();await expect(own).toBeDisabled()
      // What is still needed reads as guidance, not as an error, until something has actually gone wrong.
      const need=outcome.getByText('Write the outcome you want.',{exact:true})
      await expect(need).toBeVisible();await expect(need).toHaveClass(/hint/)
      const steps=outcome.getByRole('list',{name:'Steps',exact:true})
      await expect(steps.locator('[aria-current="step"]')).toHaveText('1Outcome')
      // Gaffer settings has no crew yet: the dialog says so, unobtrusively, instead of showing blank agent and model fields.
      const savedSettings=outcome.getByRole('region',{name:'Your Gaffer settings',exact:true})
      await expect(savedSettings).toContainText('No crew is saved in Gaffer settings yet.')
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await expect(outcome.getByText('Choose the project the sessions work in.',{exact:true})).toBeVisible()
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-attic')
      await expect(outcome.getByText('That project’s machine is not connected.',{exact:true})).toBeVisible();await expect(ask).toBeDisabled()
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-notes')
      await expect(outcome.getByText('not a git repository',{exact:false})).toBeVisible()
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      // A level this machine reports can be chosen; another project's machine that reports none drops it back to the
      // agent's default, so what is shown is what the outcome would start with.
      await outcome.getByRole('combobox',{name:'Effort',exact:true}).selectOption('max')
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-attic')
      await expect(outcome.getByRole('combobox',{name:'Effort',exact:true})).toHaveValue('')
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      await expect(outcome.getByRole('combobox',{name:'Effort',exact:true})).toHaveValue('')
      // Only an agent whose chat adapter is installed on that machine is offered.
      await expect(outcome.getByRole('combobox',{name:'Agent',exact:true}).getByRole('option')).toHaveText(['Claude Code','OpenCode'])
      await expect(outcome.getByRole('combobox',{name:'Sessions',exact:true})).toHaveValue('3')
      // Right tool for the job: the heavy tier gets a stronger model than the rest.
      await outcome.getByText('Choose who does what',{exact:true}).click()
      await expect(outcome.getByRole('combobox',{name:'Standard agent',exact:true})).toHaveValue('claude')
      // Models are chosen from what the machine really offers and the person's favourites; its whole list leaves no room for reet's suggestions.
      const thinking=outcome.getByRole('combobox',{name:'Heavy model',exact:true})
      await expect(thinking.getByRole('option')).toHaveText(['Agent’s default model','starred-model (not in workshop’s list)','claude/on-the-machine','sonnet','opus','haiku','Other…'])
      await expect(outcome.getByRole('combobox',{name:'Model',exact:true}).getByRole('option',{name:'claude/on-the-machine',exact:true})).toBeAttached()
      // A tier nobody has changed offers nothing to undo. Changed, it can be put back as the dialog started it: here,
      // with no saved crew, on the outcome's own agent and model, which it then follows again.
      const undo=outcome.getByRole('button',{name:'Put the Heavy crew back to the outcome’s agent',exact:true})
      await expect(undo).toHaveCount(0)
      await thinking.selectOption('sonnet');await expect(undo).toHaveText('Back to the outcome’s agent')
      await expect(outcome.getByRole('button',{name:/^Put the (Standard|Light) crew back/})).toHaveCount(0)
      await undo.click()
      await expect(thinking).toHaveValue('');await expect(undo).toHaveCount(0)
      await outcome.getByRole('combobox',{name:'Model',exact:true}).selectOption('haiku');await expect(thinking).toHaveValue('haiku')
      await outcome.getByRole('combobox',{name:'Model',exact:true}).selectOption('');await expect(thinking).toHaveValue('')
      // A name none of them has can still be typed.
      await thinking.selectOption({label:'Other…'});await outcome.getByRole('textbox',{name:'Heavy model name',exact:true}).fill('private-model')
      await thinking.selectOption('opus');await expect(outcome.getByRole('textbox',{name:'Heavy model name',exact:true})).toHaveCount(0)
      // Effort is per tier too: heavy stages can think harder than light ones.
      await expect(outcome.getByRole('combobox',{name:'Heavy effort',exact:true}).getByRole('option')).toHaveText(['Default effort','Low effort','Medium effort','High effort','Max effort'])
      await outcome.getByRole('combobox',{name:'Heavy effort',exact:true}).selectOption('high')
      await outcome.getByRole('combobox',{name:'Light effort',exact:true}).selectOption('low')
      // The crew can be kept for the account: every later outcome starts from it. Nothing else is saved by it.
      await outcome.getByRole('button',{name:'Save as my crew',exact:true}).click()
      await expect(outcome.getByText('Saved. New outcomes start from this crew.',{exact:true})).toBeVisible()
      expect(f.box.crewSaves).toEqual([{light:{tool:'claude',model:'',effort:'low'},standard:{tool:'claude',model:'',effort:''},heavy:{tool:'claude',model:'opus',effort:'high'},balanceBelow:20,gafferDecides:false}])
      // A tier can have a backup: who does its stages when the first choice's plan is running low. None is set until chosen.
      const spare=outcome.getByRole('group',{name:'Heavy backup',exact:true})
      await expect(spare.getByRole('combobox',{name:'Heavy backup agent',exact:true})).toHaveValue('')
      await expect(spare.getByRole('combobox',{name:'Heavy backup model',exact:true})).toHaveCount(0)
      await spare.getByRole('combobox',{name:'Heavy backup agent',exact:true}).selectOption('claude')
      await spare.getByRole('combobox',{name:'Heavy backup model',exact:true}).selectOption('sonnet')
      await expect(outcome).toContainText('under 20% left in its tightest window and the backup’s has more')
      // When a backup takes over is the person's to set, within bounds: a figure out of range is brought back in.
      const below=outcome.getByRole('group',{name:'When a backup takes over',exact:true}).getByRole('spinbutton')
      await expect(below).toHaveValue('20')
      await below.fill('400');await below.blur();await expect(below).toHaveValue('90')
      await below.fill('35');await below.blur();await expect(outcome).toContainText('under 35% left in its tightest window')
      expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await outcome.locator('details.crew').screenshot({path:`${shots}/gaffer-outcome-backup-${width}-${theme}.png`})
      // A tier can have further backups, tried in order: up to three in all. One is added and then removed again.
      await spare.getByRole('button',{name:'Add another backup for Heavy',exact:true}).click()
      // A further backup starts on another agent than the one before it.
      await expect(spare.getByRole('combobox',{name:'Heavy backup 2 agent',exact:true})).not.toHaveValue('')
      await spare.getByRole('button',{name:'Add another backup for Heavy',exact:true}).click()
      await expect(spare.getByRole('button',{name:'Add another backup for Heavy',exact:true})).toHaveCount(0)
      await spare.getByRole('combobox',{name:'Heavy backup 3 agent',exact:true}).selectOption('')
      await spare.getByRole('combobox',{name:'Heavy backup 2 agent',exact:true}).selectOption('')
      await expect(spare.getByRole('combobox',{name:/^Heavy backup \d agent$/})).toHaveCount(0)
      // Saved with the crew, the backup comes back for the next outcome.
      await outcome.getByRole('button',{name:'Save as my crew',exact:true}).click()
      await expect.poll(()=>f.box.crewSaves.length).toBe(2)
      expect(f.box.crewSaves[1].heavy).toEqual({tool:'claude',model:'opus',effort:'high',backup:{tool:'claude',model:'sonnet',effort:''}});expect(f.box.crewSaves[1].balanceBelow).toBe(35)
      await expect(outcome.getByRole('combobox',{name:'Effort',exact:true})).toHaveValue('')
      await expect(outcome.getByText('sent only what you type here and the project’s name',{exact:false})).toBeVisible()
      expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await outcome.screenshot({path:`${shots}/gaffer-outcome-objective-${width}-${theme}.png`})
      expect(f.box.writes).toEqual([])
      await ask.click()
      // Gaffer's plan opens on the short sheet, as a work order does: what runs, whether it can start and what it may
      // do, with the same buttons, and the full plan behind Edit the plan.
      await expect(outcome.locator('.sheet-head h3')).toHaveText(objective)
      await expect(outcome.locator('.summary')).toContainText(proposed.summary)
      await expect(outcome.getByRole('list',{name:'Pipelines',exact:true}).locator('.sheet-title')).toHaveText(proposed.sessions.map(one=>one.title))
      for(const name of [`Review ${proposed.sessions.length} pipelines`,'Edit the plan','Decline proposal','Back','Reply to Gaffer'])await expect(outcome.getByRole('button',{name,exact:true})).toBeVisible()
      await expect(outcome.locator('.work-foot .status')).toHaveCount(1)
      await outcome.screenshot({path:`${shots}/gaffer-outcome-sheet-${width}-${theme}.png`})
      await fullPlan(outcome)
      // The plan is the typed objective and the project's name, nothing else.
      const plan=outcome.getByRole('list',{name:'Planned sessions',exact:true})
      await expect(plan.getByRole('listitem')).toHaveCount(2)
      await expect(steps.locator('[aria-current="step"]')).toHaveText('2Pipeline')
      expect(f.box.plans).toEqual([{revision:4,objective,project:'billing',sessions:3}])
      await expect(outcome.getByText('Two independent halves: the endpoint, then the button.',{exact:true})).toBeVisible()
      await expect(outcome.getByRole('textbox',{name:'Pipeline 1 title',exact:true})).toHaveValue('Export API')
      await expect(outcome.getByRole('textbox',{name:'Pipeline 2 prompt',exact:true})).toHaveValue(/^Add the export button/)
      await expect(outcome.getByText('with ordinary approvals (no YOLO)',{exact:false})).toBeVisible()
      // Gaffer advises how demanding each stage is. Where its assessment differs from the default for that kind of
      // stage the plan arrives with it applied and marked, with the reason, and one click puts it back.
      const tiers1=outcome.getByRole('group',{name:'Pipeline 1 stage tiers',exact:true}),code1=tiers1.locator('[data-stage=code]')
      await expect(tiers1.getByRole('combobox')).toHaveCount(6)
      await expect(code1.getByRole('combobox',{name:'Code tier in pipeline 1',exact:true})).toHaveValue('heavy')
      await expect(code1).toHaveClass(/changed/)
      await expect(code1).toContainText('Gaffer’s assessment. The export reads the billing ledger while it is being written.')
      await expect(code1).toContainText('Claude Code · opus · high effort')
      await expect(code1.getByRole('button',{name:'Put Code in pipeline 1 back on Standard',exact:true})).toBeVisible()
      await tiers1.scrollIntoViewIfNeeded();await tiers1.screenshot({path:`${shots}/gaffer-outcome-tiers-${width}-${theme}.png`})
      // A stage Gaffer did not rate is on its default and says nothing more.
      await expect(tiers1.locator('[data-stage=review]')).not.toHaveClass(/changed/)
      await expect(tiers1.getByRole('combobox',{name:'Review tier in pipeline 1',exact:true})).toHaveValue('heavy')
      await expect(tiers1.getByRole('combobox',{name:'Merge tier in pipeline 1',exact:true})).toHaveValue('light')
      // The person's own choice is marked as theirs, and replaces Gaffer's if it was Gaffer's.
      const tiers2=outcome.getByRole('group',{name:'Pipeline 2 stage tiers',exact:true}),test2=tiers2.locator('[data-stage=test]')
      await tiers2.getByRole('combobox',{name:'Test tier in pipeline 2',exact:true}).selectOption('light')
      await expect(test2).toHaveClass(/changed/);await expect(test2).toContainText('Your choice. The default for test is Standard.')
      // A stage Gaffer split is shown as its parts, in the order they run: each a name, a brief and a tier, with the
      // agent that tier means, Gaffer's reason, and a way to do the stage as one after all. Each is the person's to edit.
      const split=tiers2.getByRole('group',{name:'Code parts in pipeline 2',exact:true})
      await expect(split).toContainText('Split into 2 parts, done in this order, each by its own agent.')
      const part1=split.getByRole('group',{name:'Part 1 of Code in pipeline 2',exact:true}),part2=split.getByRole('group',{name:'Part 2 of Code in pipeline 2',exact:true})
      await expect(part1.getByRole('textbox',{name:'Part 1 name',exact:true})).toHaveValue('Button');await expect(part1.getByRole('combobox',{name:'Part 1 tier',exact:true})).toHaveValue('light')
      await expect(part1).toContainText('Claude Code · Agent’s default model · low effort');await expect(part1).toContainText('Gaffer’s assessment. Wiring only.')
      await expect(part2.getByRole('combobox',{name:'Part 2 tier',exact:true})).toHaveValue('standard')
      await part2.getByRole('textbox',{name:'Part 2 brief',exact:true}).fill('Draw the empty state, with the illustration.')
      await expect(split.getByRole('button',{name:'Do Code in pipeline 2 as one stage',exact:true})).toBeVisible()
      // A stage can also be split by hand: it starts as two parts on the stage's own tier, and a part can be added.
      // Parts need a name and a brief before the plan can be approved; doing the stage as one again clears that.
      await tiers2.getByRole('button',{name:'Split Review in pipeline 2 into parts',exact:true}).click()
      const mine=tiers2.getByRole('group',{name:'Review parts in pipeline 2',exact:true})
      await expect(mine.getByRole('group',{name:/^Part \d of Review in pipeline 2$/})).toHaveCount(2)
      await expect(mine.getByRole('combobox',{name:'Part 1 tier',exact:true})).toHaveValue('heavy')
      await mine.getByRole('button',{name:'Add a part to Review in pipeline 2',exact:true}).click()
      await expect(mine.getByRole('group',{name:/^Part \d of Review in pipeline 2$/})).toHaveCount(3)
      await expect(outcome.getByRole('status').filter({hasText:'Give every part'})).toHaveText('Give every part of the review stage of “Export button” a name and a brief saying what it does.')
      await expect(outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/})).toBeDisabled()
      await mine.getByRole('button',{name:'Do Review in pipeline 2 as one stage',exact:true}).click()
      await expect(mine).toHaveCount(0);await expect(outcome.getByRole('status').filter({hasText:'Give every part'})).toHaveCount(0)
      // The pull request, babysitting and merge are never split.
      await expect(tiers2.getByRole('button',{name:/^Split (PR|Babysit|Merge) in pipeline 2/})).toHaveCount(0)
      await expect(outcome.getByText('6 stages, 1 split into parts: 7 agent sessions in all, one after another.',{exact:true})).toBeVisible()
      await split.scrollIntoViewIfNeeded();expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await split.screenshot({path:`${shots}/gaffer-outcome-parts-${width}-${theme}.png`})
      // Every part of the plan is editable, and a session the person adds is as good as one Gaffer proposed.
      await outcome.getByRole('textbox',{name:'Pipeline 2 title',exact:true}).fill('Export button, renamed')
      // Each pipeline's stages are the person's to choose: this one gets a plan first and never merges.
      const picks2=outcome.getByRole('group',{name:'Pipeline 2 stages',exact:true})
      await expect(picks2.getByRole('button',{pressed:true})).toHaveText(['Code','Review','Test','PR','Babysit','Merge'])
      await picks2.getByRole('button',{name:'Plan',exact:true}).click();await picks2.getByRole('button',{name:'Merge',exact:true}).click()
      await expect(picks2.getByRole('button',{pressed:true})).toHaveText(['Plan','Code','Review','Test','PR','Babysit'])
      await expect(outcome.getByText('6 stages, each in an agent session of its own.',{exact:true}).first()).toBeVisible()
      await outcome.getByRole('button',{name:'Add a pipeline',exact:true}).click()
      const approve=outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/})
      await expect(approve).toBeDisabled();await expect(outcome.getByText('Give session 3 a title.',{exact:true})).toBeVisible()
      await outcome.getByRole('textbox',{name:'Pipeline 3 title',exact:true}).fill('Export API')
      await outcome.getByRole('textbox',{name:'Pipeline 3 prompt',exact:true}).fill('Document the export in the README. Raise a pull request. Do not merge.')
      await expect(outcome.getByText('Two sessions are both called “Export API”. Give each its own title.',{exact:true})).toBeVisible()
      await outcome.getByRole('textbox',{name:'Pipeline 3 title',exact:true}).fill('Export docs')
      // The person may add up to the five an outcome can start, whatever size they asked Gaffer to plan.
      await expect(outcome.getByRole('button',{name:'Add a pipeline',exact:true})).toBeVisible()
      // A pipeline starts at once unless the person has it wait for one above it. The first has none to wait for, and a
      // choice whose pipeline is removed is no longer one.
      await expect(outcome.getByRole('combobox',{name:'When pipeline 1 starts',exact:true})).toHaveCount(0)
      const starts=outcome.getByRole('combobox',{name:'When pipeline 3 starts',exact:true})
      await expect(starts.getByRole('option')).toHaveText(['At once','After “Export API”','After “Export button, renamed”'])
      await expect(starts).toHaveValue('');await starts.selectOption({label:'After “Export button, renamed”'})
      await expect(outcome.getByText('It starts by itself once that one is done, and waits if that one stops short. It has that one’s work only once that is merged.',{exact:true})).toBeVisible()
      if(width<1000)expect((await starts.boundingBox()).height).toBeGreaterThanOrEqual(44)
      await starts.scrollIntoViewIfNeeded();await w.page.screenshot({path:`${shots}/gaffer-outcome-after-${width}-${theme}.png`})
      // A prompt the launch would refuse, and a limit that is not a whole number, are caught before anything starts.
      await outcome.getByRole('textbox',{name:'Pipeline 3 prompt',exact:true}).fill('- Document the export')
      await expect(outcome.getByText('Start the prompt for “Export docs” with a word, not a dash.',{exact:true})).toBeVisible();await expect(approve).toBeDisabled()
      await outcome.getByRole('textbox',{name:'Pipeline 3 prompt',exact:true}).fill('Document the export in the README.\tRaise a pull request. Do not merge.')
      await outcome.getByText('Change limits',{exact:true}).click()
      await outcome.getByRole('spinbutton',{name:'Review budget',exact:true}).fill('1.5')
      await expect(outcome.getByText('Choose a whole number of reviews from 1 to 48 and hours from 1 to 168.',{exact:true})).toBeVisible();await expect(approve).toBeDisabled()
      await outcome.getByRole('spinbutton',{name:'Review budget',exact:true}).fill('8')
      // Claude Code asks for no plugin trust, so none is offered.
      await expect(outcome.getByRole('checkbox',{name:/^I trust this folder/})).toHaveCount(0)
      await expect(outcome.getByRole('radiogroup',{name:'Merge',exact:true}).getByRole('radio',{name:'Wait for me',exact:true})).toBeChecked()
      await expect(outcome.getByText('whether or not this page stays open',{exact:false})).toBeVisible()
      expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await outcome.screenshot({path:`${shots}/gaffer-outcome-plan-${width}-${theme}.png`})
      // The debounced skills preview is a dry run, not approval. Exercise it before checking that nothing was created.
      await expect.poll(()=>f.box.planChecks).toBeGreaterThan(0)
      // No outcome, session, permission grant or follow-up exists until Approve.
      expect(f.box.writes).toEqual([`POST /api/v2/gaffer/providers/${pid}/plan`])
      await expect(approve).toHaveText('Review 3 pipelines');await approve.click()
      await expect(outcome.getByText('Starts after “Export button, renamed” is done.',{exact:true})).toBeVisible()
      await expect(outcome.getByText('workshop itself',{exact:true})).toBeVisible()
      // The browser hands the approved plan to the controller once, and from then on only reads its progress. The Factory
      // opens on what was started from the answer itself: here its next read has not come back yet.
      const page=w.page,wide=width>=1100,region=name=>page.getByRole('region',{name,exact:true}),detail=region('Export API')
      const item=key=>page.locator(`#pipeline-${oid}-${key}`)
      let release;f.box.hold=new Promise(done=>release=done)
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await startedOn(page,'Export API',`${oid}.a`)
      await expect(detail).toContainText('Waiting its turn.')
      if(wide){await expect(item('a')).toHaveClass(/\bselected\b/);await expect(item('a')).toBeInViewport()}
      else{
        // On a phone the detail is a screen of its own, and its button goes to the list, on the item.
        await expect(item('a')).toHaveCount(0)
        await page.getByRole('button',{name:'‹ Factory',exact:true}).click()
        await expect(item('a').getByRole('button',{name:'Details and other actions for Export API',exact:true})).toBeFocused()
        expect(new URL(page.url()).search).toBe('')
        await item('a').getByRole('button',{name:'Details and other actions for Export API',exact:true}).click()
      }
      expect(f.box.reads).toBe(0)
      release()
      // The page follows the start by itself: the first pipeline is followed, the second did not start, and the third did but
      // is not followed. A reload shows the same.
      const settled=async()=>{
        await expect(detail).toContainText('Started and followed. Gaffer waits for its first progress.',{timeout:20000})
        if(wide)await expect(page.getByText('1 waiting for you · 1 working · 1 finished',{exact:true})).toBeVisible({timeout:20000})
        await expect(detail.getByRole('link',{name:'Open session',exact:true})).toHaveAttribute('href','/sessions?agent=a1&session=outcome-session-1')
        await expect(outcome).toHaveCount(0)
      }
      await settled();await expect(page.getByRole('heading',{name:'Export API',exact:true,level:2})).toBeFocused()
      await page.screenshot({path:`${shots}/gaffer-outcome-started-${width}-${theme}.png`,fullPage:true})
      await page.reload();await settled()
      // Each stage is sent with its tier and the agent, model and effort that tier means; Gaffer's reason goes with its own.
      const cheap=kind=>({kind,tool:'claude',model:'',tier:'standard'}),strong=kind=>({kind,tool:'claude',model:'opus',effort:'high',tier:'heavy',backup:{tool:'claude',model:'sonnet'}}),ship=kind=>({kind,tool:'claude',model:'',effort:'low',tier:'light'})
      const usual=[cheap('code'),strong('review'),cheap('test'),ship('pr'),ship('babysit'),ship('merge')]
      expect(f.box.approved).toEqual([{objective,projectId:'p-billing',tool:'claude',model:'',provider:'',trust:false,yolo:false,autoReport:false,automation:false,balanceBelow:35,autoMerge:false,maxReviews:8,hours:24,confirmed:true,requestId:expect.stringMatching(/^[0-9a-f]{32}$/),sessions:[
        {title:'Export API',prompt:proposed.sessions[0].prompt,stages:[(({backup,...rest})=>({...rest,tierWhy:'The export reads the billing ledger while it is being written.',backup}))(strong('code')),...usual.slice(1)]},
        {title:'Export button, renamed',prompt:proposed.sessions[1].prompt,stages:[strong('plan'),{...ship('code'),tierWhy:'Wiring only.',part:'Button',brief:'Add the button and wire it to the endpoint.'},{...cheap('code'),part:'Empty state',brief:'Draw the empty state, with the illustration.'},...usual.slice(1).filter(stage=>stage.kind!=='merge').map(stage=>stage.kind==='test'?ship('test'):stage)]},
        {title:'Export docs',prompt:'Document the export in the README.    Raise a pull request. Do not merge.',after:'Export button, renamed',stages:usual},
      ]}])
      expect(f.box.writes).toEqual([`POST /api/v2/gaffer/providers/${pid}/plan`,'POST /api/v2/gaffer/outcomes'])
      // The page lists the controller's record by what each pipeline needs: the one not started waits for the person, the
      // followed one is working, and the one started but not followed has stopped.
      if(!wide)await page.getByRole('button',{name:'‹ Factory',exact:true}).click()
      await expect(page.getByText('1 waiting for you · 1 working · 1 finished',{exact:true})).toBeVisible({timeout:20000})
      const failed=page.getByRole('region',{name:'Waiting for you',exact:true}).locator('[id^="pipeline-"]')
      await expect(failed).toHaveCount(1);await expect(failed).toContainText('Failed');await expect(failed).toContainText('Export button, renamed')
      await expect(failed.getByRole('list',{name:'Stages of Export button, renamed',exact:true}).getByRole('listitem')).toHaveCount(7)
      // A running pipeline shows its stages in its item; its detail adds who does the one in hand and the rest.
      await page.getByRole('button',{name:/^Working/}).click()
      const running=page.getByRole('region',{name:'Working',exact:true}).locator('[id^="pipeline-"]')
      await expect(running).toContainText('Running')
      await expect(running.getByRole('list',{name:'Stages of Export API',exact:true}).getByRole('listitem')).toHaveCount(6)
      await page.getByRole('button',{name:/^Finished or stopped/}).click()
      await expect(page.getByRole('region',{name:'Finished or stopped',exact:true}).locator('[id^="pipeline-"]')).toContainText('Stopped')
      await page.getByRole('region',{name:'Working',exact:true}).getByRole('button',wide?{name:'Running: Export API',exact:true}:{name:'Details and other actions for Export API',exact:true}).click()
      const stages=detail.getByRole('list',{name:'Choose a stage of Export API',exact:true}).getByRole('listitem')
      await expect(stages).toHaveText([/Code/,/Review/,/Test/,/PR/,/Babysit/,/Merge/])
      await expect(stages.first()).toHaveAttribute('aria-current','step')
      await expect(detail.locator('details.row summary').filter({hasText:'Settings for this outcome'})).toContainText('merge waits for you')
      await expect(detail.getByRole('link',{name:'Open session',exact:true})).toHaveAttribute('href','/sessions?agent=a1&session=outcome-session-1')
      // The one not started has no session to open.
      if(!wide)await page.getByRole('button',{name:'‹ Factory',exact:true}).click()
      await page.getByRole('region',{name:'Waiting for you',exact:true}).getByRole('button',wide?{name:'Failed: Export button, renamed',exact:true}:{name:'Details and other actions for Export button, renamed',exact:true}).click()
      const notStarted=page.getByRole('region',{name:'Export button, renamed',exact:true})
      await expect(notStarted.getByRole('region',{name:'What is waiting',exact:true})).toContainText('Not started: That agent isn’t installed on that machine.')
      await expect(notStarted.getByRole('link',{name:'Open session',exact:true})).toHaveCount(0)
      if(!wide)await page.getByRole('button',{name:'‹ Factory',exact:true}).click()
      await page.getByRole('region',{name:'Finished or stopped',exact:true}).getByRole('button',wide?{name:'Stopped: Export docs',exact:true}:{name:'Details and other actions for Export docs',exact:true}).click()
      await expect(region('Export docs')).toContainText('Started, but not followed: Its chat was not ready for follow-up in time. Look after it from the floor.')
      if(!wide)await page.getByRole('button',{name:'‹ Factory',exact:true}).click()
      await page.getByRole('button',{name:/^Other sessions/}).click()
      // A session that was started but is not followed is still offered below, to be looked after.
      const picks=floor.getByRole('group',{name:'Running chats not followed',exact:true})
      await expect(picks.getByRole('checkbox')).toHaveCount(1);await expect(picks).toContainText('Export docs')
      // The followed pipeline's goal is drawn in its pipeline, not listed again among the other sessions.
      await expect(floor.getByRole('list',{name:'Sessions Gaffer looks after',exact:true})).toHaveCount(0)
      expect(await w.page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
      await w.page.screenshot({path:`${shots}/gaffer-outcome-floor-${width}-${theme}.png`,fullPage:true})
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // The controller goes on starting while the page shows it, and the page can stop what has not started.
  {
    const f=fixture({settles:false}),w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:machines,routes:f.routes})
    watch(w,f.box)
    try {
      const {outcome}=await openOutcome(w)
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      // OpenCode runs a folder's plugins, so the person's own trust is asked for and sent; it is off until ticked.
      await outcome.getByRole('combobox',{name:'Agent',exact:true}).selectOption('opencode')
      // OpenCode confirms the chosen effort once the model starts. The user can still choose the default.
      const effort=outcome.getByRole('combobox',{name:'Effort',exact:true})
      await expect(effort).toBeEnabled()
      await expect(effort).toHaveValue('')
      for (const level of ['low','medium','high','']) {
        await effort.selectOption(level)
        await expect(effort).toHaveValue(level)
      }
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click();await fullPlan(outcome)
      const trust=outcome.getByRole('checkbox',{name:/^I trust this folder: OpenCode may run the plugins/})
      await expect(trust).not.toBeChecked();await trust.check()
      // Merging by itself is this outcome's own choice, off until chosen.
      const auto=outcome.getByRole('radiogroup',{name:'Merge',exact:true}).getByRole('radio',{name:'By itself when green',exact:true})
      await expect(auto).not.toBeChecked();await auto.check()
      // Reporting by itself spends Gaffer tokens unasked, so it is off until ticked.
      const reports=outcome.getByRole('checkbox',{name:/^Have Gaffer report across this outcome by itself/})
      await expect(reports).not.toBeChecked();await reports.check()
      // YOLO is off until confirmed, and is this outcome's choice only.
      const approvals=outcome.getByRole('radiogroup',{name:'Approvals',exact:true})
      // Who decides when a stage stops is the person's choice too, and theirs unless they say otherwise.
      const decisions=outcome.getByRole('radiogroup',{name:'When a stage stops',exact:true})
      await expect(decisions.getByRole('radio',{name:'I decide',exact:true})).toBeChecked()
      await decisions.getByRole('radio',{name:'Gaffer decides',exact:true}).check()
      await expect(outcome).toContainText('at most three times for a stage');await expect(outcome).toContainText('It also answers an agent’s multiple-choice question.');await expect(outcome).toContainText('Approvals and questions that need your own words still come to you.')
      await decisions.getByRole('radio',{name:'I decide',exact:true}).check()
      await expect(outcome).toContainText('shows you the choices with a recommendation first, and waits for you.')
      await expect(approvals.getByRole('radio',{name:'Ask me',exact:true})).toBeChecked()
      await approvals.getByRole('radio',{name:'YOLO',exact:true}).click()
      const confirm=w.page.getByRole('alertdialog',{name:'Turn on YOLO for this launch?',exact:true})
      await expect(confirm).toContainText('Your account allows YOLO');await expect(confirm).toContainText('workshop accepts YOLO sessions');await expect(confirm).toContainText('Every agent this start can use has a YOLO option')
      await expect(confirm).toContainText('Gaffer also takes the decisions when a stage stops, and each pipeline merges once every check passes')
      await confirm.getByRole('button',{name:'Turn on YOLO',exact:true}).click()
      await expect(approvals.getByRole('radio',{name:'YOLO',exact:true})).toBeChecked()
      // YOLO brings Gaffer's decisions with it, and Ask me puts back what was chosen before.
      await expect(decisions.getByRole('radio',{name:'Gaffer decides',exact:true})).toBeChecked()
      await approvals.getByRole('radio',{name:'Ask me',exact:true}).click()
      await expect(decisions.getByRole('radio',{name:'I decide',exact:true})).toBeChecked()
      await approvals.getByRole('radio',{name:'YOLO',exact:true}).click()
      await confirm.getByRole('button',{name:'Turn on YOLO',exact:true}).click()
      await expect(decisions.getByRole('radio',{name:'Gaffer decides',exact:true})).toBeChecked()
      await expect(outcome.getByText('On YOLO the agents do not wait for you',{exact:false})).toBeVisible()
      await outcome.screenshot({path:`${shots}/gaffer-outcome-yolo-1280-light.png`})
      await outcome.getByRole('button',{name:'Review 2 pipelines',exact:true}).click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      expect(f.box.approved[0]).toMatchObject({tool:'opencode',trust:true,yolo:true,autoReport:true,model:'',autoMerge:true,yoloMerge:true})
      expect(f.box.approved[0].sessions[0].stages.every(stage=>stage.tool==='opencode'&&!stage.effort)).toBe(true)
      // The first pipeline is open beside the list; its outcome's menu stops the starting.
      const page=w.page,detail=page.locator('.pane')
      await startedOn(page,'Export API',`${oid}.a`)
      await expect(detail).toContainText('the controller is starting sessions')
      await detail.getByRole('button',{name:'More for this outcome',exact:true}).click()
      await detail.getByRole('button',{name:'Stop starting sessions',exact:true}).click()
      await expect(page.getByText('Stopped. Sessions not yet started stay unstarted; the ones already started keep running.',{exact:true})).toBeVisible()
      // A stopped outcome has nothing moving: its pipelines that never started sit in Finished or stopped.
      await expect(page.getByText('0 waiting for you · 0 working · 2 finished',{exact:true})).toBeVisible()
      await page.getByRole('button',{name:/^Finished or stopped/}).click()
      const halted=page.getByRole('region',{name:'Finished or stopped',exact:true}).locator('[id^="pipeline-"]')
      await expect(halted).toHaveCount(2);await expect(halted).toContainText(['Stopped','Stopped'])
      // Each says why it never started, in its detail, though it waits for nobody.
      await expect(detail).toContainText('Not started: this outcome was stopped first.')
      await halted.nth(1).getByRole('button').first().click()
      await expect(detail.getByRole('heading',{level:2})).toHaveText(await halted.nth(1).locator('.title').innerText())
      await expect(detail).toContainText('Not started: this outcome was stopped first.')
      await detail.getByRole('button',{name:'More for this outcome',exact:true}).click()
      await expect(detail.getByRole('button',{name:'Stop starting sessions',exact:true})).toHaveCount(0)
      expect(f.box.stops).toEqual([{revision:1}])
      expect(f.box.writes).toEqual([`POST /api/v2/gaffer/providers/${pid}/plan`,'POST /api/v2/gaffer/outcomes',`POST /api/v2/gaffer/outcomes/${oid}/stop`]);expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A model that cannot plan says so, and the person can write the plan; the rest of the flow is the same.
  {
    // This account saved a crew earlier: the dialog starts from it, for the tiers this machine can run.
    const f=fixture({planFails:true,crew:{light:{tool:'codex',model:'gone'},standard:{},heavy:{tool:'claude',model:'opus',effort:'high'}}}),w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:machines,routes:f.routes})
    watch(w,f.box)
    try {
      const {outcome}=await openOutcome(w)
      // The saved crew is read when the dialog opens and shown tier by tier before anything is submitted: the agent and
      // model already chosen in Gaffer settings, including a tier this machine cannot run.
      const fromSettings=outcome.getByRole('region',{name:'Your Gaffer settings',exact:true})
      await expect(fromSettings).toContainText('Heavy')
      await expect(fromSettings).toContainText('Agent Claude Code')
      await expect(fromSettings).toContainText('Model opus')
      await expect(fromSettings).toContainText('Light')
      await expect(fromSettings).toContainText('Agent Codex')
      await expect(fromSettings).toContainText('Model gone')
      // The unavailability fallback is stated where the saved crew is read, so a listed agent this machine cannot run
      // is not mistaken for one that will be used as it is.
      await expect(fromSettings.getByRole('link',{name:'Gaffer settings'})).toHaveAttribute('href','/account/gaffer')
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      await outcome.getByText('Choose who does what',{exact:true}).click()
      await expect(outcome.getByText('Started from your saved crew.',{exact:true})).toBeVisible()
      await expect(outcome.getByRole('combobox',{name:'Heavy model',exact:true})).toHaveValue('opus')
      await expect(outcome.getByRole('combobox',{name:'Heavy effort',exact:true})).toHaveValue('high')
      // A saved tier whose agent this machine cannot run is left on the outcome's own agent.
      await expect(outcome.getByRole('combobox',{name:'Light agent',exact:true})).toHaveValue('claude')
      // The outcome fallback changes only the unset tier, even when a saved tier uses the same agent.
      await outcome.getByRole('combobox',{name:'Model',exact:true}).selectOption('haiku')
      await expect(outcome.getByRole('combobox',{name:'Heavy model',exact:true})).toHaveValue('opus')
      await expect(outcome.getByRole('combobox',{name:'Standard model',exact:true})).toHaveValue('haiku')
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click()
      await expect(outcome.getByRole('alert')).toHaveText('This model did not return a plan. Choose a model that supports tools, or write the plan yourself.')
      await outcome.getByRole('button',{name:'Write the plan myself',exact:true}).click()
      await expect(outcome.getByRole('list',{name:'Planned sessions',exact:true}).getByRole('listitem')).toHaveCount(1)
      await expect(outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/})).toBeDisabled()
      await outcome.getByRole('textbox',{name:'Pipeline 1 title',exact:true}).fill('Whole export')
      await outcome.getByRole('textbox',{name:'Pipeline 1 prompt',exact:true}).fill('Build the CSV export end to end. Raise a pull request. Do not merge.')
      await expect(outcome.getByRole('button',{name:'Review 1 pipeline',exact:true})).toBeEnabled()
      // Back keeps the objective; closing starts nothing.
      await outcome.getByRole('button',{name:'Back',exact:true}).click()
      await expect(outcome.getByRole('textbox',{name:'Outcome',exact:true})).toHaveValue(objective)
      await expect(outcome.getByRole('button',{name:'Resume pipeline edits'})).toBeVisible()
      w.page.once('dialog',d=>d.accept())
      await w.page.keyboard.press('Escape');await expect(outcome).toHaveCount(0)
      await expect(w.page.getByRole('button',{name:'New Factory outcome',exact:true})).toBeFocused()
      expect(f.box.writes).toEqual([`POST /api/v2/gaffer/providers/${pid}/plan`]);expect(f.box.approved).toEqual([]);expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A crew saved with a Cline provider id reet has no label for still shows that source selected, and saving the crew
  // from the outcome keeps the same id untouched, and the verify skills and who accepts deliveries, which it does not show.
  {
    const clineMachines=[{...machines[0],capabilities:{...machines[0].capabilities,acpProvider:true,acpAgents:[...machines[0].capabilities.acpAgents,{tool:'cline',adapter:'cline',state:'available'}]}},machines[1]]
    const savedCrew={light:{},standard:{},heavy:{tool:'cline',model:'',effort:'',provider:'legacy-provider'},verifySkills:['library:check'],acceptDeliveriesMyself:true}
    const f=fixture({crew:savedCrew}),w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:clineMachines,routes:f.routes})
    watch(w,f.box)
    try {
      const {outcome}=await openOutcome(w)
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      await outcome.getByText('Choose who does what',{exact:true}).click()
      await expect(outcome.getByText('Started from your saved crew.',{exact:true})).toBeVisible()
      const source=outcome.getByRole('combobox',{name:'Heavy source',exact:true})
      await expect(source).toHaveValue('legacy-provider')
      await expect(source.locator('option')).toHaveText(['Cline’s own choice','Usage-Billing','ClinePass','legacy-provider'])
      await outcome.getByRole('button',{name:'Save as my crew',exact:true}).click()
      await expect(outcome.getByText('Saved. New outcomes start from this crew.',{exact:true})).toBeVisible()
      expect(f.box.crewSaves[0].heavy).toEqual({tool:'cline',model:'',effort:'',provider:'legacy-provider'})
      expect(f.box.crewSaves[0].verifySkills).toEqual(['library:check']);expect(f.box.crewSaves[0].acceptDeliveriesMyself).toBe(true)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // Gaffer settings reports a saved crew but hands back nothing, and cannot be read at all: either way the dialog says
  // so and leaves the crew to the person, rather than showing blank agent and model fields as if none were saved.
  {
    const f=fixture({crewEmpty:true}),w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:machines,routes:f.routes})
    watch(w,f.box)
    try {
      const {outcome}=await openOutcome(w)
      const fromSettings=outcome.getByRole('region',{name:'Your Gaffer settings',exact:true})
      await expect(fromSettings).toContainText('No crew is saved in Gaffer settings yet.')
      await expect(fromSettings.locator('dl')).toHaveCount(0)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // Gaffer settings cannot be read: the dialog says so and leaves the crew to the person, rather than failing or showing
  // blank settings as if none were saved.
  {
    const f=fixture({crewFails:true}),w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:machines,routes:f.routes})
    watch(w,f.box)
    try {
      const {outcome}=await openOutcome(w)
      const fromSettings=outcome.getByRole('region',{name:'Your Gaffer settings',exact:true})
      await expect(fromSettings).toContainText('Your Gaffer settings could not be read.')
      await expect(fromSettings).toContainText('Each stage will use the agent and model you choose below.')
      await expect(fromSettings).not.toContainText('No crew is saved')
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // The optional image on an outcome: validation, removal, planning stays text-only, one upload at approval,
  // a failed upload blocking approval until it is retried, retention across a project change, and a clean reopen.
  {
    const f=fixture(),w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:machines,routes:f.routes})
    watch(w,f.box)
    try {
      const {outcome}=await openOutcome(w)
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      const input=outcome.locator('input[type=file]')
      await input.setInputFiles({name:'shot.gif',mimeType:'image/gif',buffer:PNG})
      await expect(outcome.getByText('Attach a PNG, JPEG or WebP image.',{exact:true})).toBeVisible()
      await input.setInputFiles({name:'huge.png',mimeType:'image/png',buffer:Buffer.alloc((5<<20)+1)})
      await expect(outcome.getByText('That image is larger than 5 MiB.',{exact:true})).toBeVisible()
      await input.setInputFiles({name:'broken.png',mimeType:'image/png',buffer:Buffer.from('not an image')})
      await expect(outcome.getByText('That image could not be read.',{exact:true})).toBeVisible();await expect(outcome.locator('.chosen')).toHaveCount(0)
      await input.setInputFiles({name:'outcome.png',mimeType:'image/png',buffer:PNG})
      await expect(outcome.getByText('outcome.png',{exact:true})).toBeVisible()
      await outcome.getByRole('button',{name:/^Remove outcome\.png$/}).click()
      await expect(outcome.getByText('outcome.png',{exact:true})).toHaveCount(0)
      await input.setInputFiles({name:'outcome.png',mimeType:'image/png',buffer:PNG})
      // The upload targets the project chosen at approval, so changing the project keeps the picture.
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-notes')
      await expect(outcome.getByText('outcome.png',{exact:true})).toBeVisible()
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      await expect(outcome.getByText('outcome.png',{exact:true})).toBeVisible()
      expect(f.box.uploads).toBe(0)
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click();await fullPlan(outcome)
      await expect(outcome.getByRole('list',{name:'Planned sessions',exact:true}).getByRole('listitem')).toHaveCount(2)
      await expect(outcome.getByText('outcome.png',{exact:true})).toBeVisible()
      expect(f.box.uploads).toBe(0)
      f.box.uploadFails=true
      await outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/}).click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect(outcome.getByRole('alert')).toHaveText('The image could not be uploaded.')
      expect(f.box.approved).toEqual([])
      f.box.uploadFails=false
      // While the image uploads the plan is being saved, so the crew cannot be changed under what was approved.
      let release;const held=new Promise(done=>release=done),send=f.routes['/api/v2/machines/a1/uploads']
      f.routes['/api/v2/machines/a1/uploads']=async request=>{await held;return send(request)}
      await outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/}).click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect(outcome.getByRole('button',{name:'Saving the plan…',exact:true})).toBeDisabled()
      await expect(outcome.getByRole('button',{name:'Back to pipeline'})).toBeDisabled()
      await expect(outcome.locator('details.crew')).toBeHidden()
      release()
      await startedOn(w.page,'Export API',`${oid}.a`)
      await expect(w.page.getByRole('alert')).toHaveCount(0)
      expect(f.box.uploads).toBe(2)
      expect(f.box.approved[0].images).toEqual(['/home/dev/launch-uploads/outcome-1.png'])
      // The controller gives every started agent the outcome's stored paths; the prompt stays the person's words.
      for(const sent of f.box.approved[0].sessions) expect(sent.prompt).not.toMatch(/\n\nImages?: /)
      // A new form on the same page is empty.
      await w.page.getByRole('button',{name:'New Factory outcome',exact:true}).click()
      await expect(outcome.getByRole('textbox',{name:'Outcome',exact:true})).toHaveValue('')
      await expect(outcome.getByText('outcome.png',{exact:true})).toHaveCount(0)
      await expect(outcome.locator('.chosen')).toHaveCount(0)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A proposal can be answered back, and turned down on purpose, without starting anything.
  {
    const f=fixture(),w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:machines,routes:f.routes})
    watch(w,f.box)
    try {
      const {outcome}=await openOutcome(w)
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click();await fullPlan(outcome)
      await expect(outcome.getByRole('list',{name:'Planned sessions',exact:true}).getByRole('listitem')).toHaveCount(2)
      const replyText='Not that: keep the export in one session and put its tests with it.'
      const replyBox=outcome.getByRole('textbox',{name:'Reply to Gaffer',exact:true})
      await expect(replyBox).toBeVisible()
      await expect(outcome.getByRole('button',{name:'Send reply',exact:true})).toBeDisabled()
      await replyBox.fill(replyText)
      await outcome.getByRole('button',{name:'Send reply',exact:true}).click()
      // The reply is in the conversation, and Gaffer's revised proposal replaces the rows.
      const talk=outcome.getByRole('region',{name:'Conversation with Gaffer',exact:true})
      await expect(talk).toContainText(replyText)
      await expect(talk).toContainText('One session, end to end: the endpoint, its tests and the button together.')
      await expect(outcome.getByRole('textbox',{name:'Pipeline 1 title',exact:true})).toHaveValue('Export, end to end')
      await expect(outcome.getByRole('list',{name:'Planned sessions',exact:true}).getByRole('listitem')).toHaveCount(1)
      const stages=['code','review','test','pr','babysit','merge']
      expect(f.box.replies).toEqual([{revision:4,objective,project:'billing',sessions:3,reply:replyText,previous:{summary:proposed.summary,sessions:[{title:'Export API',stages},{title:'Export button',stages}]}}])
      // Declining is explicit, and nothing is started or sent.
      await outcome.getByRole('button',{name:'Decline proposal',exact:true}).click()
      const confirm=w.page.getByRole('dialog',{name:'Decline this proposal?',exact:true})
      await expect(confirm).toContainText('Nothing has started.')
      await confirm.getByRole('button',{name:'Decline proposal',exact:true}).click()
      await expect(outcome.getByText('Proposal declined. Nothing was started.',{exact:false})).toBeVisible()
      await expect(outcome.getByRole('list',{name:'Planned sessions',exact:true})).toHaveCount(0)
      await expect(outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/})).toHaveCount(0)
      await expect(outcome.getByRole('textbox',{name:'Reply to Gaffer',exact:true})).toBeVisible()
      expect(f.box.writes).toEqual([`POST /api/v2/gaffer/providers/${pid}/plan`,`POST /api/v2/gaffer/providers/${pid}/plan`])
      expect(f.box.approved).toEqual([])
      await outcome.getByRole('button',{name:'Back to the outcome',exact:true}).click()
      await expect(outcome.getByRole('textbox',{name:'Outcome',exact:true})).toHaveValue(objective)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A repository From GitHub in place of a project: the person picks one from the machine's list, and Ask Gaffer for a
  // plan first has the machine clone it and saves it as a project, then plans in it. Nobody adds a project by hand.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const f=fixture()
    const cloner={...machines[0],capabilities:{...machines[0].capabilities,repoClone:true,repoList:true,worktree:true}}
    const cloned={...folder('p-site','site','a1','workshop'),dir:'/home/dev/reet/repos/acme/site',baseBranch:'main',origin:'acme/site',cloned:true}
    const list=[...projects],starts=[]
    let clone='cloning'
    f.routes['/api/v2/folder-projects']=()=>({projects:list,savedWaiting:0})
    f.routes['/api/v2/folder-projects/github-repos']=()=>({repos:[{name:'acme/site',private:true,pushedAt:Math.floor(now/1000)-3600},{name:'acme/docs',private:false,pushedAt:0}],more:false})
    f.routes['/api/v2/folder-projects/from-github']=request=>{starts.push(request.postDataJSON());return {status:202,json:{cloneId:'c1'.repeat(16),dir:'~/reet/repos/acme/site'}}}
    f.routes[`/api/v2/folder-projects/clones/${'c1'.repeat(16)}`]=()=>{if(clone==='cloning')return {state:'cloning'};if(clone==='failed')return {state:'failed',code:'network',sentence:'workshop could not reach GitHub.'};if(!list.some(p=>p.id==='p-site'))list.push(cloned);return {state:'done',project:cloned}}
    const w=await openWorkspace(browser,{width,height:1000,theme,touch:width<1000,terminalMachines:[cloner,machines[1]],routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'A repository from GitHub…'})
      // Only a connected machine that can clone is offered, and with one it is chosen already.
      await expect(outcome.getByRole('combobox',{name:'Machine',exact:true}).getByRole('option')).toHaveText(['workshop'])
      await expect(outcome.getByText('Choose a repository, or type owner/name.',{exact:true})).toBeVisible()
      const field=outcome.getByRole('combobox',{name:'Repository',exact:true})
      await field.click()
      await field.pressSequentially('site')
      await outcome.getByRole('listbox',{name:"workshop's repositories"}).getByRole('option',{name:/acme\/site/}).click()
      await expect(field).toHaveValue('acme/site')
      await expect(outcome.getByText('reet clones it to ~/reet/repos/acme/site on workshop before Gaffer plans. Once the outcome is done reet removes the clone, unless that would lose work.',{exact:true})).toBeVisible()
      // The agents are the chosen machine's.
      await expect(outcome.getByRole('combobox',{name:'Agent',exact:true}).getByRole('option')).toHaveText(['Claude Code','OpenCode'])
      const ask=outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true})
      await expect(ask).toBeEnabled()
      await ask.click()
      // The clone is the first step of the plan's own list, in view beside the button wherever the page is scrolled.
      const progress=outcome.getByRole('status',{name:'Gaffer’s progress on the plan',exact:true}),steps=progress.getByRole('listitem')
      const later=['·Sending to Workshop Gaffer','·gaffer-model is writing the plan','·Checking the plan']
      await expect(steps).toHaveText(['…Cloning acme/site on workshop',...later])
      await expect(outcome.getByText(/^0:0\d · A large repository can take a few minutes$/)).toBeVisible()
      await expect(outcome.getByRole('button',{name:'Cloning…',exact:true})).toBeDisabled()
      await expect(outcome.getByRole('radio',{name:'Bring a plan from your agent',exact:true})).toBeDisabled()
      await expect(progress).toBeInViewport({ratio:1})
      if(width>1000){await w.page.evaluate(()=>window.scrollTo(0,0));await expect(progress).toBeInViewport({ratio:1})}
      expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await w.page.screenshot({path:`${shots}/gaffer-outcome-cloning-${width}-${theme}.png`})
      // A clone that fails keeps its step and says why, and nothing was planned.
      clone='failed'
      await expect(steps).toHaveText(['✕Cloning acme/site on workshop, failed',...later],{timeout:10000})
      await expect(outcome.getByRole('alert')).toHaveText('workshop could not reach GitHub.')
      expect(f.box.plans).toEqual([])
      await w.page.screenshot({path:`${shots}/gaffer-outcome-clone-failed-${width}-${theme}.png`})
      clone='done';f.box.planStep='writing'
      await ask.click()
      await expect(steps).toHaveText(['✓acme/site is ready on workshop, done','✓Sent to Workshop Gaffer, done','…gaffer-model is writing the plan','·Checking the plan'],{timeout:10000})
      f.box.planStep=''
      // Once cloned it is a project like any other: Gaffer plans in it, and the plan names it.
      await expect.poll(()=>f.box.plans.length,{timeout:15000}).toBe(1)
      expect(starts).toEqual(Array(2).fill({host:'a1',repo:'acme/site',name:'',temporary:true}))
      expect(f.box.plans[0].project).toBe('site');await fullPlan(outcome)
      await expect(outcome.getByText('site. Each row below is a pipeline',{exact:false})).toBeVisible()
      await expect(outcome.getByText('in its own worktree',{exact:false})).toBeVisible()
    } finally { await w.context.close() }
  }
  // A machine that can run reet microVMs offers the choice, on the machine unless the person asks: asking has each
  // pipeline get a microVM of its own, which the controller makes, so the browser clones the repository on the machine
  // as before and approves with eachInVm.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const f=fixture()
    const able={...machines[0].capabilities,repoClone:true,repoList:true,worktree:true}
    const host={...machines[0],capabilities:{...able,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,signIns:['GH_TOKEN']}}}
    const cloned={...folder('p-site','site','a1','workshop'),dir:'/home/dev/reet/repos/acme/site',baseBranch:'main',origin:'acme/site',cloned:true}
    const list=[...projects],starts=[],reads=[]
    f.routes['/api/v2/folder-projects']=()=>({projects:list,savedWaiting:0})
    f.routes['/api/v2/folder-projects/github-repos']=()=>({repos:[{name:'acme/site',private:true,pushedAt:Math.floor(now/1000)-3600}],more:false})
    f.routes['/api/v2/folder-projects/from-github']=request=>{starts.push(request.postDataJSON());return {status:202,json:{cloneId:'c1'.repeat(16),dir:'~/reet/repos/acme/site'}}}
    f.routes[`/api/v2/folder-projects/clones/${'c1'.repeat(16)}`]=()=>{reads.push(Date.now());if(reads.length<2)return {state:'cloning'};if(!list.some(p=>p.id==='p-site'))list.push(cloned);return {state:'done',project:cloned}}
    const w=await openWorkspace(browser,{width,height:1000,theme,touch:width<1000,terminalMachines:[host,machines[1]],routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'A repository from GitHub…'})
      const field=outcome.getByRole('combobox',{name:'Repository',exact:true})
      await field.click()
      await field.pressSequentially('site')
      await outcome.getByRole('listbox',{name:"workshop's repositories"}).getByRole('option',{name:/acme\/site/}).click()
      // In a microVM unless the person asks for the machine, and it says why.
      const runs=outcome.getByRole('radiogroup',{name:'Runs',exact:true})
      await expect(runs.getByRole('radio',{name:'In a reet microVM',exact:true})).toBeChecked()
      await runs.getByRole('radio',{name:'On the machine',exact:true}).check()
      await expect(outcome.getByText('Runs on workshop itself.',{exact:true})).toBeVisible()
      await runs.getByRole('radio',{name:'In a reet microVM',exact:true}).check()
      await expect(outcome.getByText('Each microVM clones acme/site from GitHub',{exact:false})).toBeVisible()
      await expect(outcome.getByText('Each pipeline gets one of its own when its first stage starts',{exact:false})).toBeVisible()
      expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await outcome.screenshot({path:`${shots}/gaffer-outcome-microvm-${width}-${theme}.png`})
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click()
      await expect.poll(()=>f.box.plans.length,{timeout:15000}).toBe(1);await fullPlan(outcome)
      expect(starts).toEqual([{host:'a1',repo:'acme/site',name:'',temporary:true}])
      expect(f.box.plans[0].project).toBe('site')
      await outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/}).click()
      await expect(outcome.getByText('Each pipeline runs in a reet microVM of its own on workshop',{exact:false})).toBeVisible()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length,{timeout:15000}).toBe(1)
      expect(f.box.approved[0]).toMatchObject({projectId:'p-site',eachInVm:true,yolo:false})
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A saved project on GitHub asks the same: nothing is cloned by the browser, and the plan is approved for microVMs.
  {
    const f=fixture()
    const able={...machines[0].capabilities,repoClone:true,worktree:true}
    const host={...machines[0],capabilities:{...able,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,signIns:['GH_TOKEN']}}}
    const saved={...folder('p-billing','billing','a1','workshop'),origin:'acme/billing'}
    const starts=[]
    f.routes['/api/v2/folder-projects']=()=>({projects:[saved],savedWaiting:0})
    f.routes['/api/v2/folder-projects/from-github']=request=>{starts.push(request.postDataJSON());return {status:500,json:{error:'not expected'}}}
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:[host],routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'billing · workshop'})
      const runs=outcome.getByRole('radiogroup',{name:'Runs',exact:true})
      await expect(runs.getByRole('radio',{name:'In a reet microVM',exact:true})).toBeChecked()
      await expect(outcome.getByText('Each microVM clones acme/billing from GitHub',{exact:false})).toBeVisible()
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click()
      await expect.poll(()=>f.box.plans.length,{timeout:15000}).toBe(1);await fullPlan(outcome)
      // YOLO keeps its gates in a microVM, which follows the machine's YOLO setting.
      const approvals=outcome.getByRole('radiogroup',{name:'Approvals',exact:true})
      await approvals.getByRole('radio',{name:'YOLO',exact:true}).click()
      const confirm=w.page.getByRole('alertdialog',{name:'Turn on YOLO for this launch?',exact:true})
      await expect(confirm).toContainText('workshop accepts YOLO sessions');await expect(confirm).toContainText('microVMs follow its YOLO setting')
      await confirm.getByRole('button',{name:'Turn on YOLO',exact:true}).click()
      await expect(approvals.getByRole('radio',{name:'YOLO',exact:true})).toBeChecked()
      await outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/}).click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length,{timeout:15000}).toBe(1)
      expect(f.box.approved[0]).toMatchObject({projectId:'p-billing',eachInVm:true,yolo:true})
      expect(starts).toEqual([])
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // The way that plans with Gaffer plans in microVMs by default, and a project with no GitHub remote says why not.
  {
    const f=fixture()
    const able={...machines[0].capabilities,repoClone:true,worktree:true}
    const host={...machines[0],capabilities:{...able,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,signIns:['GH_TOKEN']}}}
    const saved={...folder('p-billing','billing','a1','workshop'),origin:'acme/billing'}
    f.routes['/api/v2/folder-projects']=()=>({projects:[saved,{...folder('p-local','local','a1','workshop'),origin:'',remote:''}],savedWaiting:0})
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:[host],routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'billing · workshop'})
      await expect(outcome.getByRole('radiogroup',{name:'Runs',exact:true}).getByRole('radio',{name:'In a reet microVM',exact:true})).toBeChecked()
      await expect(outcome.getByRole('radio',{name:'Copy my folder'})).toHaveCount(0)
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click()
      await expect.poll(()=>f.box.plans.length,{timeout:15000}).toBe(1);await fullPlan(outcome)
      await outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/}).click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length,{timeout:15000}).toBe(1)
      expect(f.box.approved[0]).toMatchObject({projectId:'p-billing',eachInVm:true})
    } finally { await w.context.close() }
  }
  {
    const f=fixture()
    const able={...machines[0].capabilities,repoClone:true,worktree:true}
    const host={...machines[0],capabilities:{...able,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,signIns:['GH_TOKEN']}}}
    f.routes['/api/v2/folder-projects']=()=>({projects:[{...folder('p-local','local','a1','workshop'),origin:'',remote:''}],savedWaiting:0})
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:[host],routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'local · workshop'})
      await expect(outcome.getByText("A pipeline's reet microVM clones its project from GitHub, and this project has no GitHub remote.",{exact:true})).toBeVisible()
      await expect(outcome.getByRole('radiogroup',{name:'Runs',exact:true})).toHaveCount(0)
    } finally { await w.context.close() }
  }
  // A pasted work order names its project, so it has no Runs choice (an add-to is covered in work-order.e2e.mjs and a template in factory-templates.e2e.mjs).
  {
    const f=fixture()
    const able={...machines[0].capabilities,repoClone:true,worktree:true}
    const host={...machines[0],capabilities:{...able,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,signIns:['GH_TOKEN']}}}
    f.routes['/api/v2/folder-projects']=()=>({projects:[{...folder('p-billing','billing','a1','workshop'),origin:'acme/billing'}],savedWaiting:0})
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:[host],routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'billing · workshop'})
      await expect(outcome.getByRole('radiogroup',{name:'Runs',exact:true})).toBeVisible()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill('---\nreet: work-order/1\n---\n')
      await expect(outcome.getByRole('radiogroup',{name:'Runs',exact:true})).toHaveCount(0)
    } finally { await w.context.close() }
  }
  // Nor has a machine for a project that keeps its agents to microVMs (a work order is covered in work-order.e2e.mjs and a template in factory-templates.e2e.mjs).
  {
    const f=fixture()
    const able={...machines[0].capabilities,repoClone:true,worktree:true}
    const host={...machines[0],capabilities:{...able,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,signIns:['GH_TOKEN']}}}
    f.routes['/api/v2/folder-projects']=()=>({projects:[{...folder('p-billing','billing','a1','workshop'),origin:'acme/billing',isolation:'vm'}],savedWaiting:0})
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:[host],routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'billing · workshop'})
      const runs=outcome.getByRole('radiogroup',{name:'Runs',exact:true})
      await expect(runs.getByRole('radio',{name:'On the machine',exact:true})).toHaveCount(0)
      await expect(runs.getByRole('radio',{name:'In a reet microVM',exact:true})).toBeChecked()
      await expect(runs.getByText('billing only lets agents work in a microVM.')).toBeVisible()
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click()
      await expect.poll(()=>f.box.plans.length,{timeout:15000}).toBe(1);await fullPlan(outcome)
      await outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/}).click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length,{timeout:15000}).toBe(1)
      expect(f.box.approved[0]).toMatchObject({eachInVm:true})
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A project that does not allow YOLO: its choice says why it is off, one picked before goes back to Ask me, and so does what it brought with it.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const f=fixture()
    f.routes['/api/v2/folder-projects']=()=>({projects:[folder('p-notes','notes','a1','workshop',false),{...folder('p-billing','billing','a1','workshop'),noYolo:true}],savedWaiting:0})
    const w=await openWorkspace(browser,{width,height:width<500?844:1000,theme,touch:width<500,terminalMachines:machines,routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      const project=outcome.getByRole('combobox',{name:'Project',exact:true}),approvals=outcome.getByRole('radiogroup',{name:'Approvals',exact:true}),yolo=approvals.getByRole('radio',{name:'YOLO',exact:true}),ask=approvals.getByRole('radio',{name:'Ask me',exact:true})
      const plan=async()=>{await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click();await fullPlan(outcome)}
      await project.selectOption('p-notes');await plan()
      await yolo.click();await w.page.getByRole('alertdialog',{name:'Turn on YOLO for this launch?',exact:true}).getByRole('button',{name:'Turn on YOLO',exact:true}).click()
      await expect(yolo).toBeChecked()
      await outcome.getByRole('button',{name:'Back',exact:true}).first().click();await project.selectOption('p-billing');await plan()
      await expect(yolo).toBeDisabled();await expect(ask).toBeChecked();await expect(ask).toBeEnabled()
      await expect(outcome.getByText('billing does not allow YOLO.',{exact:true})).toBeVisible()
      await expect(outcome.getByRole('radiogroup',{name:'When a stage stops',exact:true}).getByRole('radio',{name:'I decide',exact:true})).toBeChecked()
      expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await approvals.scrollIntoViewIfNeeded();await w.page.screenshot({path:`${shots}/no-yolo-outcome-${width}-${theme}.png`})
      await outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/}).click();await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length,{timeout:15000}).toBe(1);expect(f.box.approved[0]).toMatchObject({projectId:'p-billing',yolo:false,automation:false})
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A machine set to VM only has no On the machine choice: pipelines run in microVMs, and the plan is approved for them.
  {
    const f=fixture()
    const able={...machines[0].capabilities,repoClone:true,worktree:true}
    const host={...machines[0],capabilities:{...able,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,signIns:['GH_TOKEN'],only:true}}}
    f.routes['/api/v2/folder-projects']=()=>({projects:[{...folder('p-billing','billing','a1','workshop'),origin:'acme/billing'}],savedWaiting:0})
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:[host],routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'billing · workshop'})
      const runs=outcome.getByRole('radiogroup',{name:'Runs',exact:true})
      await expect(runs.getByRole('radio',{name:'On the machine',exact:true})).toHaveCount(0)
      await expect(runs.getByRole('radio',{name:'In a reet microVM',exact:true})).toBeChecked()
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click()
      await expect.poll(()=>f.box.plans.length,{timeout:15000}).toBe(1);await fullPlan(outcome)
      await outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/}).click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length,{timeout:15000}).toBe(1)
      expect(f.box.approved[0]).toMatchObject({eachInVm:true})
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A machine that cannot host VMs says why in place of the choice, and a VM plan the host cannot run is held before approval.
  {
    const f=fixture()
    const able={...machines[0].capabilities,repoClone:true,worktree:true}
    const noTemplate={...machines[0],capabilities:{...able,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,missing:['There is no template yet.']}}}
    const saved={...folder('p-billing','billing','a1','workshop'),origin:'acme/billing'}
    f.routes['/api/v2/folder-projects']=()=>({projects:[saved],savedWaiting:0})
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:[noTemplate],routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'billing · workshop'})
      await expect(outcome.getByRole('radiogroup',{name:'Runs',exact:true})).toHaveCount(0)
      await expect(outcome.getByText('workshop cannot run reet microVMs yet. There is no template yet.',{exact:true})).toBeVisible()
    } finally { await w.context.close() }
  }
  {
    const f=fixture()
    const able={...machines[0].capabilities,repoClone:true,worktree:true}
    const noToken={...machines[0],capabilities:{...able,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,signIns:[]}}}
    const saved={...folder('p-billing','billing','a1','workshop'),origin:'acme/billing'}
    f.routes['/api/v2/folder-projects']=()=>({projects:[saved],savedWaiting:0})
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:[noToken],routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'billing · workshop'})
      await outcome.getByRole('radiogroup',{name:'Runs',exact:true}).getByRole('radio',{name:'In a reet microVM',exact:true}).check()
      await outcome.getByRole('button',{name:'Write the plan myself',exact:true}).click()
      await outcome.getByRole('textbox',{name:'Pipeline 1 title',exact:true}).fill('Whole export')
      await outcome.getByRole('textbox',{name:'Pipeline 1 prompt',exact:true}).fill('Build the export and raise a pull request. Do not merge.')
      await expect(outcome.locator('.status')).toContainText('A microVM merges with a GitHub sign-in')
      await expect(outcome.locator('section.readiness')).toContainText('A microVM merges with a GitHub sign-in')
      await expect(outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/})).toBeDisabled()
    } finally { await w.context.close() }
  }
  // A microVM that is shut down takes no place on its machine, so it does not hold a plan back.
  {
    const f=fixture()
    const host={...machines[0],capabilities:{...machines[0].capabilities,repoClone:true,worktree:true,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,signIns:['GH_TOKEN']}}}
    f.routes['/api/v2/folder-projects']=()=>({projects:[{...folder('p-billing','billing','a1','workshop'),origin:'acme/billing'}],savedWaiting:0})
    const down=['vm-1','vm-2'].map(name=>({agentId:`${name}-agent`,host:`${name}.workshop`,parentId:'a1',ready:false,kept:true}))
    f.routes['/api/v2/terminal/machines']=()=>({machines:[host],vms:down})
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'billing · workshop'})
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click()
      await expect.poll(()=>f.box.plans.length,{timeout:15000}).toBe(1);await fullPlan(outcome)
      await expect(outcome.getByRole('button',{name:'Review 2 pipelines',exact:true})).toBeEnabled()
      await expect(outcome.getByText('no free microVM place',{exact:false})).toHaveCount(0)
    } finally { await w.context.close() }
  }
  // A machine whose places are taken holds the plan, and the way out is beside the reason: run on the machine itself, or
  // clean up. On the machine stays chosen through Back and through each new read of the machines.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const f=fixture()
    const host={...machines[0],capabilities:{...machines[0].capabilities,repoClone:true,worktree:true,vmMake:true,vmEnd:true,vmHost:{maxVMs:1,cpus:2,memoryMiB:4096,diskGiB:20,signIns:['GH_TOKEN']}}}
    f.routes['/api/v2/folder-projects']=()=>({projects:[{...folder('p-billing','billing','a1','workshop'),origin:'acme/billing'}],savedWaiting:0})
    let reads=0
    f.routes['/api/v2/terminal/machines']=()=>{reads++;return {machines:[structuredClone(host)],vms:[{agentId:'vm-1-agent',host:'vm-1.workshop',parentId:'a1',ready:true}]}}
    const w=await openWorkspace(browser,{width,height:1000,theme,touch:width<1000,routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.locator('details.advanced > summary').click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'billing · workshop'})
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click()
      await expect.poll(()=>f.box.plans.length,{timeout:15000}).toBe(1)
      const held=outcome.getByText('workshop has no free microVM place',{exact:false}).first()
      await expect(held).toBeVisible()
      await expect(outcome.getByRole('link',{name:'Clean up microVMs (opens a new tab)',exact:true})).toHaveAttribute('href','/account/maintenance')
      expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await outcome.screenshot({path:`${shots}/gaffer-outcome-microvm-full-${width}-${theme}.png`})
      await outcome.getByRole('button',{name:'Back',exact:true}).click()
      const runs=outcome.getByRole('radiogroup',{name:'Runs',exact:true})
      await outcome.locator('details.advanced > summary').click()
      await runs.getByRole('radio',{name:'On the machine',exact:true}).check()
      const before=reads
      await outcome.getByRole('button',{name:'Resume pipeline edits'}).click()
      await expect.poll(()=>reads).toBeGreaterThan(before)
      const review=outcome.getByRole('button',{name:'Review 2 pipelines',exact:true})
      await expect(review).toBeEnabled();await expect(held).toHaveCount(0)
      // The other way there, from the plan itself.
      await outcome.getByRole('button',{name:'Back',exact:true}).click()
      await outcome.locator('details.advanced > summary').click()
      await expect(runs.getByRole('radio',{name:'On the machine',exact:true})).toBeChecked()
      await runs.getByRole('radio',{name:'In a reet microVM',exact:true}).check()
      await outcome.getByRole('button',{name:'Resume pipeline edits'}).click()
      await expect(held).toBeVisible();await expect(review).toBeDisabled()
      await outcome.getByRole('button',{name:'Run on workshop itself',exact:true}).click()
      await expect(held).toHaveCount(0);await review.click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length,{timeout:15000}).toBe(1)
      expect(f.box.approved[0].eachInVm??false).toBe(false)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A repository already cloned there is used as it is: nothing is cloned again.
  {
    const f=fixture()
    const cloner={...machines[0],capabilities:{...machines[0].capabilities,repoClone:true,worktree:true}}
    const cloned={...folder('p-site','site','a1','workshop'),origin:'acme/site',cloned:true}
    const starts=[]
    f.routes['/api/v2/folder-projects']={projects:[...projects,cloned],savedWaiting:0}
    f.routes['/api/v2/folder-projects/from-github']=request=>{starts.push(request.postDataJSON());return {status:500,json:{error:'not expected'}}}
    const w=await openWorkspace(browser,{width:1440,height:1000,terminalMachines:[cloner,machines[1]],routes:f.routes})
    try {
      const {outcome}=await openOutcome(w)
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'A repository from GitHub…'})
      // No list on a machine that cannot list: the plain field takes what is typed.
      await outcome.getByRole('textbox',{name:'Repository',exact:true}).fill('https://github.com/Acme/Site')
      await expect(outcome.getByText('Works in your project site, /work/site.',{exact:true})).toBeVisible()
      await outcome.getByRole('button',{name:'Write the plan myself',exact:true}).click()
      await expect(outcome.getByText('site. Each row below is a pipeline',{exact:false})).toBeVisible()
      expect(starts).toEqual([])
    } finally { await w.context.close() }
  }
  // Several images on one outcome: many chosen at once, a paste adds to them, each is removed on its own,
  // the field stops at eight, and one upload failing still attaches the others.
  for(const [width,height] of [[1280,1000],[390,664]]){
    const f=fixture(),w=await openWorkspace(browser,{width,height,touch:width<1000,terminalMachines:machines,routes:f.routes})
    watch(w,f.box)
    const png=name=>({name,mimeType:'image/png',buffer:PNG})
    try {
      const {outcome}=await openOutcome(w)
      const paste=async names=>outcome.getByRole('textbox',{name:'Outcome',exact:true}).evaluate((el,{b64,names})=>{
        const bytes=Uint8Array.from(atob(b64),c=>c.charCodeAt(0))
        const data=new DataTransfer()
        for(const name of names)data.items.add(new File([bytes],name,{type:'image/png'}))
        el.dispatchEvent(new ClipboardEvent('paste',{clipboardData:data,bubbles:true,cancelable:true}))
      },{b64:PNG.toString('base64'),names})
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      const input=outcome.locator('input[type=file]'),attached=outcome.getByRole('list',{name:'Attached images',exact:true})
      await expect(input).toHaveJSProperty('multiple',true)
      await input.setInputFiles([png('one.png'),png('two.png'),png('three.png')])
      await expect(attached.getByRole('listitem')).toHaveCount(3)
      await outcome.getByRole('button',{name:'Remove two.png',exact:true}).click()
      await expect(attached.getByRole('listitem')).toHaveCount(2)
      await expect(outcome.getByText('two.png',{exact:true})).toHaveCount(0)
      await paste(['paste-a.png','paste-b.png','paste-c.png'])
      await expect(attached.getByRole('listitem')).toHaveCount(5)
      await paste(['paste-d.png','paste-e.png','paste-f.png'])
      await expect(attached.getByRole('listitem')).toHaveCount(8)
      // Eight is the whole field: another paste is refused and nothing already attached is lost.
      await paste(['overflow.png'])
      await expect(outcome.getByRole('alert')).toHaveText('Attach up to 8 images.')
      await expect(attached.getByRole('listitem')).toHaveCount(8)
      expect(f.box.uploads).toBe(0)
      await outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}).click();await fullPlan(outcome)
      await expect(outcome.getByRole('list',{name:'Planned sessions',exact:true}).getByRole('listitem')).toHaveCount(2)
      await expect(attached.getByRole('listitem')).toHaveCount(8)
      await expect(outcome.getByText('All 8 attached images travel with every pipeline this outcome starts.',{exact:true})).toBeVisible()
      // The second upload fails; the other seven are attached and carried.
      f.box.uploadFailAt=2
      await outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/}).click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      // The page the outcome opens on names the one that failed, in view above the pipeline's title, and still says so after a read.
      await startedOn(w.page,'Export API',`${oid}.a`)
      const lost=w.page.getByRole('alert'),title=w.page.getByRole('heading',{name:'Export API',exact:true,level:2})
      for(let read=0;read<2;read++){
        await expect(lost).toHaveText('three.png could not be uploaded; the other 7 images were attached.')
        await expect(w.page.locator('.notice')).toHaveClass(/\bbad\b/)
        await expect(lost).toBeInViewport({ratio:1});await expect(title).toBeInViewport({ratio:1});await expect(title).toBeFocused()
        await expect.poll(()=>f.box.reads).toBeGreaterThan(1)
      }
      await w.page.screenshot({path:`${shots}/gaffer-outcome-image-lost-${width}x${height}.png`})
      expect(f.box.approved[0].images).toHaveLength(7)
      for(const sent of f.box.approved[0].sessions) expect(sent.prompt).not.toMatch(/\n\nImages?: /)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // Approving a plan the person wrote is sent with a request ID. A lost reply followed by another click carries the same
  // ID, so the controller starts one outcome; a refusal was answered, so the next attempt gets a new ID. Either way the
  // form keeps what was written. The page was narrowed to another project than the outcome's, and moves to that one.
  {
    const f=fixture(),w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:machines,routes:f.routes})
    watch(w,f.box)
    const sent=[],answers=[{status:502,json:{error:'Reet could not be reached.'}},{status:400,json:{error:'That plan was refused.'}}],start=f.routes['/api/v2/gaffer/outcomes']
    f.routes['/api/v2/gaffer/outcomes']=request=>{
      if(request.method()!=='POST')return start(request)
      sent.push(request.postDataJSON().requestId)
      return answers.shift()??start(request)
    }
    try {
      await w.page.goto(base+'/factory')
      await w.page.getByRole('complementary',{name:'Projects'}).getByRole('button',{name:/^notes\b/}).first().click()
      await w.page.getByRole('button',{name:'New Factory outcome in notes',exact:true}).click()
      const outcome=w.page.getByRole('region',{name:'New Factory outcome',exact:true})
      await expect(outcome.getByRole('combobox',{name:'Project',exact:true})).toHaveValue('p-notes')
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      await outcome.getByRole('button',{name:'Write the plan myself',exact:true}).click()
      const title=outcome.getByRole('textbox',{name:'Pipeline 1 title',exact:true}),prompt=outcome.getByRole('textbox',{name:'Pipeline 1 prompt',exact:true}),words='Build the CSV export end to end. Raise a pull request. Do not merge.'
      await title.fill('Whole export')
      await prompt.fill(words)
      const kept=async()=>{await expect(title).toHaveValue('Whole export');await expect(prompt).toHaveValue(words);expect(new URL(w.page.url()).search).toBe('?outcome=1&project=p-notes')}
      const approve=outcome.getByRole('button',{name:'Review 1 pipeline',exact:true})
      await approve.click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect(outcome.getByRole('alert')).toHaveText('Reet could not be reached. It may not have arrived. Trying again is safe: it starts once.')
      await kept()
      await approve.click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect(outcome.getByRole('alert')).toHaveText('That plan was refused.')
      await kept()
      await approve.click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await startedOn(w.page,'Whole export',`${oid}.a`)
      await expect(w.page.locator('.scope strong')).toHaveText('billing')
      await expect(w.page.locator(`#pipeline-${oid}-a`)).toBeInViewport()
      expect(sent).toHaveLength(3)
      for(const id of sent)expect(id).toMatch(/^[0-9a-f]{32}$/)
      expect(sent[1]).toBe(sent[0]);expect(sent[2]).not.toBe(sent[1])
      expect(f.box.approved).toHaveLength(1);expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // Back goes to the page from before the form, Home or the Factory, and does not open the form again; nor does Forward. The
  // next form is empty.
  const startOwn=async outcome=>{
    await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
    await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
    await outcome.getByRole('button',{name:'Write the plan myself',exact:true}).click()
    await outcome.getByRole('textbox',{name:'Pipeline 1 title',exact:true}).fill('Whole export')
    await outcome.getByRole('textbox',{name:'Pipeline 1 prompt',exact:true}).fill('Build the CSV export end to end. Raise a pull request. Do not merge.')
    await outcome.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
    await outcome.getByRole('button',{name:/^Approve and start/}).click()
    await startedOn(outcome.page(),'Whole export',`${oid}.a`)
  }
  for(const home of [true,false]){
    const f=fixture(),health={serverNow:Date.now(),machines:[{...machines[0],state:'connected'}]}
    const w=await openWorkspace(browser,{width:home?1280:390,height:844,touch:!home,terminalMachines:machines,routes:{...f.routes,'/api/v2/machines/health':health}}),page=w.page
    try {
      const opener=page.getByRole('button',{name:home?'Deliver a change':'New Factory outcome',exact:true}),outcome=page.getByRole('region',{name:'New Factory outcome',exact:true})
      await page.goto(base+(home?'/':'/factory'))
      await opener.click()
      await startOwn(outcome)
      await page.goBack()
      if(home)await expect(opener).toBeVisible()
      else await expect(page.getByRole('region',{name:'Working',exact:true})).toBeVisible()
      expect(await page.evaluate(()=>location.pathname+location.search)).toBe(home?'/':'/factory')
      await expect(outcome).toHaveCount(0)
      await page.goForward()
      await expect(page.getByRole('heading',{name:'Whole export',exact:true,level:2})).toBeVisible()
      await expect(outcome).toHaveCount(0)
      if(!home)await page.getByRole('button',{name:'‹ Factory',exact:true}).click()
      await page.getByRole('button',{name:'New Factory outcome',exact:true}).click()
      await expect(outcome.getByRole('textbox',{name:'Outcome',exact:true})).toHaveValue('')
      await expect(outcome.getByRole('button',{name:'Resume pipeline edits'})).toHaveCount(0)
      expect(f.box.approved).toHaveLength(1);expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // On a phone ‹ Factory goes to the list, and the browser's Back then leaves the page with one press: after a form from the
  // Factory's own button, and after one that began on Home.
  for(const home of [true,false]){
    const f=fixture(),w=await openWorkspace(browser,{width:390,height:844,touch:true,terminalMachines:machines,routes:{...f.routes,'/api/v2/machines/health':{serverNow:Date.now(),machines:[{...machines[0],state:'connected'}]}}}),page=w.page
    try {
      await page.goto(base+(home?'/':'/notifications'))
      if(!home)await page.goto(base+'/factory')
      await page.getByRole('button',{name:home?'Deliver a change':'New Factory outcome',exact:true}).click()
      await startOwn(page.getByRole('region',{name:'New Factory outcome',exact:true}))
      await page.getByRole('button',{name:'‹ Factory',exact:true}).click()
      await expect(page.getByRole('region',{name:'Working',exact:true})).toBeVisible()
      expect(new URL(page.url()).search).toBe('')
      await page.goBack()
      await expect.poll(()=>new URL(page.url()).pathname).toBe(home?'/':'/notifications')
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A window that is made narrow after the start, where the form was opened over a chosen pipeline: what is under it in the
  // history is that pipeline and not the list, and ‹ Factory shows the list all the same.
  {
    const f=fixture(),w=await openWorkspace(browser,{width:1280,height:844,terminalMachines:machines,routes:f.routes}),page=w.page
    try {
      await page.goto(base+'/factory')
      for(let n=0;n<2;n++){
        await page.getByRole('button',{name:'New Factory outcome',exact:true}).click()
        await startOwn(page.getByRole('region',{name:'New Factory outcome',exact:true}))
      }
      await page.setViewportSize({width:390,height:844})
      await page.getByRole('button',{name:'‹ Factory',exact:true}).click()
      await expect(page.getByRole('region',{name:'Working',exact:true})).toBeVisible()
      expect(new URL(page.url()).search).toBe('')
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // Narrowed to a group, the page stays on it while the outcome's project is in it, and else moves to that project.
  for(const [member,shown] of [['p-billing','Client work'],['p-notes','billing']]){
    const f=fixture(),w=await openWorkspace(browser,{width:1280,height:844,terminalMachines:machines,routes:{...f.routes,
      '/api/v2/folder-projects':{projects:projects.map(project=>project.id===member?{...project,groupId:'g1'}:project),savedWaiting:0},
      '/api/v2/project-groups':{groups:[{id:'g1',name:'Client work',colour:'',position:0,createdAt:now,updatedAt:now,version:1}]}}}),page=w.page
    try {
      await page.goto(base+'/factory')
      await page.locator('aside.rail .group-name').filter({hasText:'Client work'}).click()
      await expect(page.locator('.scope strong')).toHaveText('Client work')
      await page.getByRole('button',{name:'New Factory outcome',exact:true}).click()
      await startOwn(page.getByRole('region',{name:'New Factory outcome',exact:true}))
      await expect(page.locator('.scope strong')).toHaveText(shown)
      await expect(page.locator(`#pipeline-${oid}-a`)).toBeInViewport()
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // Start comes before the page's first read, of the outcomes and of the projects: the outcome is there all the same, and the
  // project that the form's address named does not hide it afterwards.
  {
    let release;const first=new Promise(done=>release=done)
    const f=fixture(),w=await openWorkspace(browser,{width:1280,height:844,terminalMachines:machines,routes:f.routes,gates:{'/api/v2/machines/health':first}}),page=w.page
    f.box.hold=first
    try {
      await page.goto(base+'/factory?outcome=1&project=p-notes')
      await startOwn(page.getByRole('region',{name:'New Factory outcome',exact:true}))
      release();await expect(page.getByRole('complementary',{name:'Projects'}).getByRole('button',{name:/^notes\b/}).first()).toBeVisible()
      await expect(page.locator(`#pipeline-${oid}-a`)).toBeVisible();await expect(page.locator('.scope')).toHaveCount(0)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // Launch readiness: before Approve each stage says the machine, agent, model, effort, where the choice came from and
  // every backup with whether it can take over. Warnings never block; a missing agent or a machine that is gone does.
  {
    const acct=(tool,over={})=>({tool,state:'signed_in',method:'subscription',account:`${tool}@example.test`,plan:'max',limitsState:'read',limitsAt:Date.now(),limits:[{kind:'week',usedPercent:20}],...over})
    const kept=(state,sentence,...list)=>({state,sentence,planLimits:true,checkedAt:list.length?Date.now()-30*60000:null,accounts:list})
    const accountsOf=(...list)=>({state:'read',sentence:'',planLimits:true,checkedAt:Date.now(),accounts:list})
    const crewOf=(over={})=>({heavy:{tool:'claude',model:'claude/on-the-machine',effort:'high',backup:{tool:'opencode',model:'',effort:''},moreBackups:[{tool:'claude',model:'claude/on-the-machine',effort:'low'},{tool:'claude',model:'',effort:''}]},standard:{tool:'claude',model:'',effort:''},light:{tool:'opencode',model:'',effort:''},...over})
    const full={terminalControl:true,terminalEnabled:true,readiness:'ready'}
    // Opens the plan step with a hand-written plan on workshop; `accounts` answers the machine's sign-ins and `later` is what a second read of the machines says.
    async function planWith(width,theme,{crew=crewOf(),accounts=accountsOf(acct('claude'),acct('opencode',{limits:[{kind:'week',usedPercent:5}]})),later=null,gates={}}={}){
      const f=fixture({crew}),w=await openWorkspace(browser,{width,height:1000,theme,touch:width<1000,terminalMachines:machines,routes:f.routes,gates})
      let plan=false
      f.reads=0
      f.routes['/api/v2/machines/a1/accounts']=typeof accounts==='function'?accounts:accounts
      f.routes['/api/v2/terminal/machines']=()=>{if(plan)f.reads++;return {machines:plan&&later?(typeof later==='function'?later():later):machines}}
      const {outcome}=await openOutcome(w)
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill(objective)
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      plan=true
      await outcome.getByRole('button',{name:'Write the plan myself',exact:true}).click()
      await outcome.getByRole('textbox',{name:'Pipeline 1 title',exact:true}).fill('Whole export')
      await outcome.getByRole('textbox',{name:'Pipeline 1 prompt',exact:true}).fill('Build the export and raise a pull request. Do not merge.')
      return {f,w,outcome,row:kind=>outcome.locator(`.stage-tier[data-stage="${kind}"]`),summary:outcome.locator('p.launch'),causes:outcome.locator('section.readiness li'),approve:outcome.getByRole('button',{name:/^Review [0-9]+ pipeline/})}
    }
    // The backups fold away: open one for reading unless it already is.
    const unfold=async details=>{if(!(await details.evaluate(el=>el.open)))await details.locator('summary').click();return details.locator('li')}
    const backupsOf=(row,at='Review')=>row.getByRole('group',{name:`Backups for ${at} in pipeline 1, in the order tried`,exact:true})
    for(const [width,theme] of [[1280,'light'],[390,'dark']]){
      // A ready plan: machine, source and every backup in order; model and effort left to the agent read as a choice.
      {
        const {w,outcome,row,summary,approve}=await planWith(width,theme)
        try{
          await expect(summary).toHaveText('Launch readiness on workshop. ✓ 6 of 6 stages ready.')
          const review=row('review'),code=row('code')
          // The summary sits at the head of the pipelines, after the crew editor and before the first pipeline; nothing is wrong, so it lists nothing.
          expect(await outcome.evaluate(el=>[...el.querySelectorAll('details.crew, section.readiness, ol.plan')].map(node=>node.localName))).toEqual(['details','section','ol'])
          await expect(outcome.locator('section.readiness')).toHaveAccessibleName('Launch readiness')
          await expect(outcome.locator('section.readiness li')).toHaveCount(0)
          // One line says what the stage runs on, in full, with its mark and its source; the machine is said once, in the summary.
          await expect(review.locator('.ready-line .text')).toHaveText(/^Ready,\s?Claude Code · claude\/on-the-machine · high effort · Saved crew$/)
          await expect(review.locator('.ready-line .mark')).toHaveText('✓')
          await expect(review).not.toContainText('workshop')
          const lineBox=await review.locator('.ready-line').evaluate(el=>({over:el.scrollWidth>el.clientWidth,overflow:getComputedStyle(el.querySelector('.text')).textOverflow,space:getComputedStyle(el.querySelector('.text')).whiteSpace}))
          expect(lineBox).toEqual({over:false,overflow:'clip',space:'normal'})
          // Backups fold away, in the order tried, closed while all can take over.
          const spares=backupsOf(review)
          await expect(spares).not.toHaveAttribute('open','')
          await expect(spares.locator('summary')).toHaveText('Backups: OpenCode, then Claude Code (claude/on-the-machine), then Claude Code (default model)')
          const items=await unfold(spares)
          await expect(items).toHaveCount(3)
          await expect(items.nth(0)).toContainText('Backup 1: OpenCode · can take over. OpenCode has 95% of its plan left against Claude Code’s 80%, so balancing can move a stage onto it when Claude Code’s runs low.')
          await expect(items.nth(1)).toContainText('Backup 2: Claude Code · claude/on-the-machine · low effort · takes over only after a usage limit. It shares Claude Code’s plan with the first choice')
          await expect(items.nth(2)).toContainText('Backup 3: Claude Code · takes over only after a usage limit.')
          // Defaults are said once, as a choice; a ready stage with no backups is that one line and nothing else.
          await expect(code.locator('.ready-line .text')).toHaveText(/^Ready,\s?Claude Code · Agent’s default model and effort · Saved crew$/)
          await expect(code.locator('.notes')).toHaveCount(0)
          await expect(outcome).not.toContainText('Your choice: Agent’s default')
          await expect(code.getByText('Checked when the stage starts',{exact:false})).toHaveCount(0)
          await expect(approve).toBeEnabled()
          // The one status by Approve says the earlier blocker (a prompt being typed, the crew being read) has cleared, and takes no room when it says nothing.
          const status=outcome.locator('.status')
          await expect(status).toHaveAttribute('role','status');await expect(status).toHaveText('Nothing is holding the plan now.')
          await status.evaluate(el=>{el.textContent=''})
          expect(await status.evaluate(el=>el.getBoundingClientRect().height)).toBe(0)
          expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
          await outcome.locator('.stage-tiers').screenshot({path:`${shots}/gaffer-outcome-readiness-ready-${width}-${theme}.png`})
          expect(w.errors).toEqual([])
        }finally{await w.context.close()}
      }
      // A saved crew agent that is not on this machine: the tier says so and runs on the outcome's agent. A warning, not a block.
      {
        const {w,row,summary,causes,approve}=await planWith(width,theme,{crew:crewOf({light:{tool:'codex',model:'gone'}})})
        try{
          // Said once at the head of the pipelines, with the tier and the stages it affects; the stage rows carry no sentence.
          await expect(causes).toHaveCount(1)
          await expect(causes.first()).toHaveText(/^! Look at · Light crew, used by PR, Babysit and Merge\. Codex from your saved crew is not on workshop, so this tier uses the outcome’s agent, Claude Code\. Choose who does what\s?for the Light crew$/)
          await expect(row('merge')).toContainText('Look at')
          await expect(row('merge')).not.toContainText('Codex')
          await expect(summary).toHaveText('Launch readiness on workshop. ! 3 of 6 stages ready, 3 to look at.')
          await expect(approve).toBeEnabled()
          await expect(approve).not.toHaveAttribute('aria-describedby')
          await w.page.screenshot({path:`${shots}/gaffer-outcome-readiness-fallback-${width}-${theme}.png`})
        }finally{await w.context.close()}
      }
      // No sign-in found is a warning with the existing sentence, and it does not block Approve.
      {
        const {w,row,summary,causes,approve}=await planWith(width,theme,{accounts:accountsOf(acct('claude',{state:'none',limits:[],limitsState:'not_asked',account:'',plan:''}),acct('opencode'))})
        try{
          // One cause: the two backups that are Claude Code too add nothing once its missing sign-in is said. Their own
          // lines, folded under the stage, still say it.
          await expect(causes).toHaveCount(1)
          await expect(causes.first()).not.toContainText('Backup')
          await expect(row('review').locator('details.backups summary')).toContainText('2 to look at')
          await expect(causes.first()).toContainText('No Claude Code sign-in was found on workshop. Sign in to Claude Code there first, or its first message may be refused.')
          await expect(causes.first()).toContainText('Heavy and Standard crews, used by Code, Review and Test')
          await expect(row('code')).not.toContainText('No Claude Code sign-in')
          await expect(summary).toHaveText('Launch readiness on workshop. ! 3 of 6 stages ready, 3 to look at.')
          await expect(approve).toBeEnabled()
          await w.page.screenshot({path:`${shots}/gaffer-outcome-readiness-no-sign-in-${width}-${theme}.png`})
        }finally{await w.context.close()}
      }
      // A machine that cannot read its sign-ins is a state of its own, not an error dialog. As the server answers: nothing kept.
      {
        const {w,causes,approve}=await planWith(width,theme,{accounts:kept('offline','That machine is reconnecting. Try again in a moment.')})
        try{
          await expect(causes.first()).toContainText('That machine is reconnecting. Try again in a moment.')
          await expect(approve).toBeEnabled()
        }finally{await w.context.close()}
      }
      // Offline with what the controller kept: the figures still count, and only the read itself is said to be old.
      {
        const {w,row,causes,approve}=await planWith(width,theme,{accounts:kept('offline','That machine is reconnecting. Try again in a moment.',acct('claude'),acct('opencode',{limits:[{kind:'week',usedPercent:5}]}))})
        try{
          await expect(causes.first()).toContainText('Last read 30 min ago. That machine is reconnecting. Try again in a moment.')
          await expect((await unfold(backupsOf(row('review')))).nth(0)).toContainText('Backup 1: OpenCode · can take over. OpenCode has 95% of its plan left')
          await expect(approve).toBeEnabled()
        }finally{await w.context.close()}
      }
      // A busy machine is asked once more, and not again.
      {
        let asks=0
        const {w,row}=await planWith(width,theme,{accounts:()=>{asks++;return asks===1?kept('busy','That machine is already reading its agents’ sign-ins. Try again in a moment.'):accountsOf(acct('claude'),acct('opencode'))}})
        try{
          await expect(row('code')).toContainText('Ready')
          expect(asks).toBe(2)
        }finally{await w.context.close()}
      }
      // Plan figures read long ago on a backup that can still take over are quiet: the backup says so, and nothing asks for a look.
      {
        const {w,row,causes,summary,approve}=await planWith(width,theme,{accounts:accountsOf(acct('claude'),acct('opencode',{limitsAt:Date.now()-8*3600000}))})
        try{
          const review=row('review')
          await expect(summary).toHaveText('Launch readiness on workshop. ✓ 6 of 6 stages ready.')
          await expect(causes).toHaveCount(0)
          await expect(review.locator('.ready-line')).not.toContainText('Look at')
          await expect(backupsOf(review)).not.toHaveAttribute('open','')
          await expect(backupsOf(review).locator('summary')).toHaveText('Backups: OpenCode, then Claude Code (claude/on-the-machine), then Claude Code (default model)')
          await expect((await unfold(backupsOf(review))).nth(0)).toContainText('OpenCode’s plan figures were read 8 h ago, so it takes over without a comparison when Claude Code’s plan runs low.')
          await expect(backupsOf(review).locator('li .mark')).toHaveText(['✓','✓','✓'])
          await expect(approve).toBeEnabled()
        }finally{await w.context.close()}
      }
      // A backup that left the machine while the plan was being edited is something to look at, said once with its tier, and its row is a cross. The backups stay folded until opened.
      {
        const gone=[{...machines[0],capabilities:{...machines[0].capabilities,acpAgents:[machines[0].capabilities.acpAgents[0]]}},machines[1]]
        const {w,row,causes,summary,approve}=await planWith(width,theme,{crew:crewOf({light:{tool:'claude',model:'',effort:''}}),later:gone})
        try{
          await expect(causes).toHaveCount(1)
          await expect(causes.first()).toContainText('Look at · Heavy crew, used by Review. Backup 1, OpenCode: OpenCode is not on workshop. A stage moves to it only if its machine has it by then.')
          await expect(summary).toHaveText('Launch readiness on workshop. ! 5 of 6 stages ready, 1 to look at.')
          const review=row('review')
          await expect(backupsOf(review)).not.toHaveAttribute('open','')
          await expect(backupsOf(review).locator('summary')).toHaveText('Backups: OpenCode, then Claude Code (claude/on-the-machine), then Claude Code (default model) · 1 to look at')
          const items=await unfold(backupsOf(review))
          await expect(items.locator('.mark')).toHaveText(['✕','✓','✓'])
          await expect(items.nth(0)).toContainText('Backup 1: OpenCode · balancing will not use it. OpenCode is not on workshop.')
          await expect(approve).toBeEnabled()
        }finally{await w.context.close()}
      }
      // The backups on screen are the backups sent: one equal to the first choice and a duplicate are dropped, and an effort the machine does not report is not listed.
      for(const [name,heavy,shown,sent] of [
        ['a duplicate and an unreported effort',{tool:'claude',model:'claude/on-the-machine',effort:'high',backup:{tool:'opencode',model:'',effort:''},moreBackups:[{tool:'opencode',model:'',effort:''},{tool:'claude',model:'claude/on-the-machine',effort:'xhigh'}]},['Backup 1: OpenCode','Backup 2: Claude Code · claude/on-the-machine'],{backup:{tool:'opencode'},moreBackups:[{tool:'claude',model:'claude/on-the-machine'}]}],
        ['a backup equal to the first choice',{tool:'claude',model:'claude/on-the-machine',effort:'high',backup:{tool:'claude',model:'claude/on-the-machine',effort:'high'},moreBackups:[{tool:'opencode',model:'',effort:''}]},['Backup 1: OpenCode'],{backup:{tool:'opencode'}}],
      ]){
        const {f,w,row,approve}=await planWith(width,theme,{crew:crewOf({heavy})})
        try{
          const lines=await unfold(backupsOf(row('review')))
          await expect(lines).toHaveCount(shown.length)
          for(const [at,text] of shown.entries())await expect(lines.nth(at)).toContainText(text)
          await expect(row('review')).not.toContainText('xhigh')
          await approve.click()
          await w.page.getByRole('button',{name:/^Approve and start/}).click()
          await expect.poll(()=>f.box.approved.length).toBe(1)
          const review=f.box.approved[0].sessions[0].stages.find(stage=>stage.kind==='review')
          expect({backup:review.backup,moreBackups:review.moreBackups}).toEqual({backup:undefined,moreBackups:undefined,...sent})
          expect(name).toBeTruthy()
        }finally{await w.context.close()}
      }
      // A saved effort the machine does not offer is not the person's choice: the stage says it starts on the agent's default effort.
      {
        const {f,w,row,causes,approve}=await planWith(width,theme,{crew:crewOf({heavy:{tool:'claude',model:'claude/on-the-machine',effort:'xhigh'}})})
        try{
          const review=row('review')
          await expect(review).toContainText('Saved crew')
          await expect(causes.first()).toContainText('Look at · Heavy crew, used by Review. Extra high effort is not offered by Claude Code here, so the stage starts on the nearest lower level the agent offers, or on its default effort.')
          await expect(review).not.toContainText('Extra high')
          await expect(review).not.toContainText('Your choice: Agent’s default effort')
          await expect(review).toContainText('Look at')
          await expect(approve).toBeEnabled()
          await approve.click()
          await w.page.getByRole('button',{name:/^Approve and start/}).click()
          await expect.poll(()=>f.box.approved.length).toBe(1)
          expect(f.box.approved[0].sessions[0].stages.find(stage=>stage.kind==='review').effort).toBeUndefined()
        }finally{await w.context.close()}
      }
      // Models being read are not a problem: the stage says it is reading, and the summary counts it as neither ready nor to look at.
      {
        let release;const gate=new Promise(done=>{release=done})
        const {w,row,summary}=await planWith(width,theme,{gates:{'/api/v2/machines/a1/models':gate}})
        try{
          await expect(row('review')).toContainText('Reading')
          await expect(row('review')).not.toContainText('Look at')
          await expect(summary).toHaveText('Launch readiness on workshop. … 5 of 6 stages ready, 1 still being read.')
          release()
          await expect(summary).toHaveText('Launch readiness on workshop. ✓ 6 of 6 stages ready.')
        }finally{release();await w.context.close()}
      }
      // The agent left the machine while the plan was being edited: the machine is read again when the plan opens, and Approve waits with the reason beside it.
      // The cause is said once at the head of the pipelines, with the crews and stages it affects, and its button leads to the agent to change.
      {
        const gone=[{...machines[0],capabilities:{...machines[0].capabilities,acpAgents:[{tool:'opencode',adapter:'opencode',state:'available'}]}},machines[1]]
        const {w,row,summary,causes,approve,outcome}=await planWith(width,theme,{later:gone})
        try{
          await expect(approve).toBeDisabled()
          await expect(summary).toHaveText('Launch readiness on workshop. ✕ 3 of 6 stages ready, 3 cannot start.')
          await expect(causes).toHaveCount(1)
          await expect(causes.first()).toHaveText(/^✕ Cannot start · Heavy and Standard crews, used by Code, Review and Test\. Claude Code is not on workshop now\. Choose who does what\s?for the Heavy and Standard crews$/)
          await expect(row('code')).toContainText('Cannot start')
          await expect(row('code')).not.toContainText('is not on workshop')
          const blocker=outcome.locator('.status')
          // It sits with the button, not in the side panel, which scrolls by itself and would hide it.
          await expect(outcome.locator('.work-foot .status')).toHaveCount(1)
          await expect(blocker).toHaveText('Claude Code is not on workshop now. Change the agent of the Heavy and Standard crews under “Choose who does what”.')
          // Approve is described by its blocker, and by nothing once the blocker is gone.
          await expect(approve).toHaveAttribute('aria-describedby',await blocker.getAttribute('id'))
          await outcome.locator('section.readiness').screenshot({path:`${shots}/gaffer-outcome-readiness-panel-${width}-${theme}.png`})
          // The button opens the crew editor and puts the person on the first affected tier's agent.
          const crew=outcome.locator('details.crew')
          await expect(crew).not.toHaveAttribute('open','')
          await causes.first().getByRole('button',{name:'Choose who does what for the Heavy and Standard crews',exact:true}).click()
          await expect(crew).toHaveAttribute('open','')
          await expect(outcome.getByRole('combobox',{name:'Heavy agent',exact:true})).toBeFocused()
          expect(await outcome.evaluate(el=>el.scrollHeight<=el.clientHeight)).toBe(true)
          // The agent that left the machine is still named in its box, not left blank.
          await expect(outcome.getByRole('combobox',{name:'Heavy agent',exact:true}).locator('option:checked')).toHaveText('Claude Code (missing)')
          expect(await outcome.getByRole('combobox',{name:'Heavy agent',exact:true}).evaluate(el=>{const box=el.getBoundingClientRect();return box.top>=0&&box.bottom<=innerHeight})).toBe(true)
          await w.page.screenshot({path:`${shots}/gaffer-outcome-readiness-blocked-${width}-${theme}.png`})
        }finally{await w.context.close()}
      }
      // The machine is not connected any more: the same, with the machine's own sentence. It is read again while blocked, so
      // it clears when the machine comes back, without leaving the step.
      {
        const away=[{...machines[0],ready:false,capabilities:{...machines[0].capabilities,...full}},machines[1]]
        let back=false
        const {w,row,causes,approve,outcome}=await planWith(width,theme,{later:()=>back?machines:away})
        try{
          await expect(approve).toBeDisabled()
          // A machine that is away is one cause for every stage, with no crew to change.
          await expect(causes).toHaveCount(1)
          await expect(causes.first()).toHaveText('✕ Cannot start · Every stage. The machine is reconnecting. Existing shells will be kept.')
          await expect(outcome.locator('.status')).toHaveText('The machine is reconnecting. Existing shells will be kept.')
          await expect(row('review')).not.toContainText('The machine is reconnecting')
          back=true
          await expect(approve).toBeEnabled({timeout:20000})
          await expect(row('review')).not.toContainText('Cannot start')
          // The change is announced: the same status says nothing is holding the plan now.
          await expect(outcome.locator('.status')).toHaveText('Nothing is holding the plan now.')
          await expect(approve).not.toHaveAttribute('aria-describedby')
        }finally{await w.context.close()}
      }
      // The machine's owner locked it: the same hold, said as waiting to be unlocked (quiet, not a failure), with the command as code,
      // and nothing in the plan marked as failing.
      {
        const lockedMachines=[{...machines[0],ready:false,locked:true,capabilities:{...machines[0].capabilities,...full,locked:true}},machines[1]]
        const SENTENCE='Locked on the machine. Only someone there can unlock it, with reet agent unlock.'
        const {w,row,causes,approve,outcome}=await planWith(width,theme,{later:()=>lockedMachines})
        try{
          await expect(approve).toBeDisabled()
          await expect(causes).toHaveCount(1)
          await expect(causes.first()).toHaveText('! Waiting to be unlocked · Every stage. '+SENTENCE)
          await expect(causes.first().locator('code')).toHaveText('reet agent unlock')
          await expect(causes.first()).toHaveClass(/waiting/)
          await expect(outcome.locator('.status')).toHaveText(SENTENCE)
          await expect(outcome.locator('.status')).toHaveClass(/hint/)
          await expect(outcome.locator('p.launch')).toContainText('waiting to be unlocked')
          await expect(outcome.locator('p.launch')).not.toContainText('cannot start')
          await expect(row('review')).toContainText('Waiting to be unlocked')
          await expect(row('review')).not.toContainText('Cannot start')
          await expect(outcome).not.toContainText('Machine not connected')
          expect(await w.page.evaluate(()=>document.body.innerText.includes('`')),'a literal backtick').toBe(false)
          await outcome.locator('section.readiness').screenshot({path:`${shots}/factory-readiness-locked-${width}-${theme}.png`})
          await w.page.screenshot({path:`${shots}/factory-start-locked-${width}-${theme}.png`})
        }finally{await w.context.close()}
      }
      // Nothing blocked, nothing read again.
      if(width===1280){
        const {f,w,summary}=await planWith(width,theme)
        try{
          await expect(summary).toHaveText('Launch readiness on workshop. ✓ 6 of 6 stages ready.')
          const before=f.reads
          await w.page.waitForTimeout(12000)
          expect(f.reads).toBe(before)
        }finally{await w.context.close()}
      }
    }
  }
  // While Gaffer plans, the dialog shows the step the controller reports and how long it has been. Stop ends the plan
  // on the controller; a plan that fails keeps its step and says why.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const f=fixture(),w=await openWorkspace(browser,{width,height:1000,theme,terminalMachines:machines,routes:f.routes})
    watch(w,f.box);f.box.planStep='sending'
    try {
      const {outcome}=await openOutcome(w)
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill('Ship CSV export for billing.')
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      const ask=outcome.getByRole('button',{name:'Ask Gaffer for a plan',exact:true}),progress=outcome.getByRole('status',{name:'Gaffer’s progress on the plan',exact:true}),steps=progress.getByRole('listitem')
      await ask.click()
      await expect(steps).toHaveText(['…Sending to Workshop Gaffer','·gaffer-model is writing the plan','·Checking the plan'])
      f.box.planStep='writing'
      await expect(steps).toHaveText(['✓Sent to Workshop Gaffer, done','…gaffer-model is writing the plan','·Checking the plan'])
      await expect(steps.nth(1)).toHaveAttribute('aria-current','step')
      await expect(outcome.getByText(/^0:0\d · at most 1:30$/)).toBeVisible()
      const stop=outcome.getByRole('button',{name:'Stop',exact:true});expect((await stop.boundingBox()).height).toBeGreaterThanOrEqual(44)
      expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await outcome.screenshot({path:`${shots}/gaffer-outcome-planning-${width}-${theme}.png`})
      await stop.click()
      await expect(progress).toHaveCount(0);await expect(ask).toBeEnabled();await expect(outcome.getByRole('alert')).toHaveCount(0)
      await expect.poll(()=>f.box.writes).toEqual([`POST /api/v2/gaffer/providers/${pid}/plan`,`DELETE /api/v2/gaffer/providers/${pid}/plan/${planId}`])
      // Stopped while the start is still on its way back: the job that start made is stopped all the same.
      let release;f.box.planHold=new Promise(done=>{release=done});await ask.click();await stop.click();release();f.box.planHold=null
      await expect.poll(()=>f.box.writes).toEqual([`POST /api/v2/gaffer/providers/${pid}/plan`,`DELETE /api/v2/gaffer/providers/${pid}/plan/${planId}`,`POST /api/v2/gaffer/providers/${pid}/plan`,`DELETE /api/v2/gaffer/providers/${pid}/plan/${planId}`])
      await expect(progress).toHaveCount(0);await expect(ask).toBeEnabled();await expect(outcome.getByRole('alert')).toHaveCount(0)
      f.box.planBreaks=true;await ask.click()
      await expect(steps).toHaveText(['✕Sending to Workshop Gaffer, failed','·gaffer-model is writing the plan','·Checking the plan'])
      await expect(outcome.getByRole('alert')).toHaveText('The provider could not answer: 503 from the provider.')
      await expect(stop).toHaveCount(0);await expect(ask).toBeEnabled()
      await outcome.screenshot({path:`${shots}/gaffer-outcome-plan-failed-${width}-${theme}.png`})
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  console.log('Gaffer outcome on the Factory page: objective gates, the crew and stages per pipeline, auto-merge as the outcome’s own choice, plan from the typed objective only, editable plan, refused prompts and limits caught first, nothing saved before approval, one approved plan handed to the controller, progress read from its record, partial results, the record on the floor, closing while it starts, stopping unstarted sessions, a model that cannot plan and a hand-written plan, the optional image attach/remove/upload, several images at once, and replying to or declining a proposal, and a repository from GitHub cloned (or reused) as the project, launch readiness before approval (ready, saved agent missing, no sign-in, unreadable sign-ins, old backup figures kept quiet, a backup gone, agent or machine gone with its button to the crew), passed on desktop and phone.')
} finally { await browser.close() }

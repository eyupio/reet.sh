import {chromium,expect} from '@playwright/test'
import {mkdir,readFile,writeFile} from 'node:fs/promises'
import {openWorkspace,startedOn} from './helpers/workspace.mjs'

// A work order pasted into New Factory outcome: the controller reads it (POST /api/v2/gaffer/work-orders/check, answered
// here as the server answers it) and the plan review opens filled in. Its crew is a suggestion for this outcome only,
// Launch readiness says what the machine cannot run, and nothing it says turns on YOLO, folder trust or merging.
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173',shots=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-work-order'
await mkdir(shots,{recursive:true})
const crewShots=process.env.REET_CREW_SHOTS||shots
await mkdir(crewShots,{recursive:true})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const now=Date.now(),pid='a'.repeat(32),oid='e'.repeat(32)
const example=await readFile(new URL('../../internal/gaffer/testdata/workorder_example.md',import.meta.url),'utf8')
const provider={id:pid,revision:1,name:'Workshop Gaffer',kind:'openai_compatible',baseUrl:'https://example.test/v1',model:'gaffer-model',enabled:true,isDefault:true,localOnly:false,allowSessions:true,allowCode:true,hasKey:true,createdAt:now,updatedAt:now}
const ADAPTER={claude:'claude-agent-acp',codex:'codex-acp',opencode:'opencode',antigravity:'agy'}
const agent=(tool,state='available')=>({tool,adapter:ADAPTER[tool],state,options:tool==='claude'?[{id:'effort',category:'thought_level',values:['default','low','medium','high','max']}]:[]})
const machine=agents=>({agentId:'a1',host:'workshop',ready:true,capabilities:{launch:true,yolo:true,acp:true,acpStartOptions:true,acpAgents:agents}})
const everyAgent=[machine([agent('claude'),agent('codex'),agent('opencode')])],noCodex=[machine([agent('claude'),agent('codex','missing'),agent('opencode')])]
const folder=(id,name)=>({id,host:'a1',machine:'workshop',dir:`/work/${name}`,name,isRepo:true,baseBranch:'',worktreeDefault:'',colour:'',position:0,version:1,createdAt:now,updatedAt:now})
// The order the server reads from the example (TestWorkOrderExample in internal/gaffer/workorder_test.go).
const order={objective:'Add CSV export to the reports page',project:'reports-api',crew:{heavy:{tool:'claude',model:'opus',effort:'high'},standard:{tool:'codex'}},sessions:[{title:'Export endpoint',prompt:'Add GET /reports/{id}/export.csv … (the brief: self-contained prose, any Markdown,\nup to the first ### heading)',criteria:['An export of 10,000 rows finishes in under 5 seconds','A reader of another team’s report is refused'],stages:[{kind:'plan'},{kind:'code',tier:'heavy',part:'Streaming writer',brief:'Write rows as they are read, never the whole file in memory.'},{kind:'code',tier:'heavy',part:'Endpoint and auth',brief:'Wire the handler and reuse the report’s read permission.'},{kind:'review',tier:'standard'},{kind:'test'},{kind:'pr'}]}]}
// The saved crew: OpenCode on every tier, with a backup on Heavy that the work order's suggestion keeps.
const savedCrew={light:{tool:'opencode',model:''},standard:{tool:'opencode',model:''},heavy:{tool:'opencode',model:'',backup:{tool:'claude',model:''}}}

// A running outcome of the person's, to add to and to copy the report of.
const running={id:oid,revision:3,objective:'Add CSV export to the reports page',state:'settled',note:'',agentId:'a1',projectId:'p-reports',projectName:'reports-api',dir:'/work/reports-api',tool:'opencode',model:'',providerId:pid,maxReviews:12,hours:24,trust:false,yolo:false,createdAt:now-3600000,updatedAt:now,
  sessions:[{key:'a',title:'Export API',prompt:'p',state:'following',note:'The code stage is under way.',updatedAt:now,stage:0,sessionState:'running',stages:[{kind:'code',tool:'opencode',model:'',state:'running',requestId:'r'},{kind:'review',tool:'opencode',model:'',state:'pending',requestId:'r'}]}]}
// What the project's machine can run, as GET /api/v2/gaffer/crew-options answers it, and the order that names
// backups and gives reasons (the grammar of TestWorkOrderCrewBackups and TestWorkOrderTierReasons).
const crewOptions={agents:[{tool:'claude',name:'Claude Code',models:['opus','claude-model'],moreModels:0,modelsListed:true,efforts:['low','medium','high','max'],effortsListed:true},{tool:'opencode',name:'OpenCode',models:[],moreModels:0,modelsListed:false,efforts:[],effortsListed:true}],savedTiers:['light','standard','heavy'],note:'Where an agent\'s models or efforts are not listed, the machine has not listed them: one named for that agent is checked only when the stage starts.'}
const crewed=example.replace('crew: heavy=claude/opus/high, standard=codex','crew: heavy=claude/opus/high > codex > opencode, standard=codex')
const crewedOrder={...order,crew:{heavy:{tool:'claude',model:'opus',effort:'high',backups:[{tool:'codex'},{tool:'opencode'}]},standard:{tool:'codex'}},sessions:[{...order.sessions[0],stages:order.sessions[0].stages.map(s=>s.part==='Streaming writer'?{...s,tierWhy:'streams rows from untrusted input'}:s.kind==='plan'?{...s,tier:'heavy',tierWhy:'the export format is a contract with other teams'}:s.kind==='test'?{...s,tier:'heavy',tierWhy:'parses untrusted input, twice'}:s)}]}
// A work order that continues the running outcome.
// The example with a merge stage, so that the sheet offers the merge choice.
const merging=example.replace(/^(stages: .*)$/m,'$1, merge')
const continuing=example.replace('objective: Add CSV export to the reports page\n',`continues: ${oid}\n`).replace('project: reports-api\n','').replace('crew: heavy=claude/opus/high, standard=codex\n','')
const report=`---\nreet: work-report/1\noutcome: ${oid}\nobjective: Add CSV export to the reports page\n---\n\n## Pipeline: Export API\n\nstate: following\n`
// A second pipeline of the running outcome, at its review stage, for the steering cases.
const second={key:'b',title:'Export UI',prompt:'p',state:'following',note:'The review stage is under way.',updatedAt:now,stage:1,sessionState:'running',stages:[{kind:'code',tool:'opencode',model:'',state:'done',requestId:'r'},{kind:'review',tool:'opencode',model:'',state:'running',requestId:'r'}]}
// A follow-up with a Send back and a Tell, and what the check answers for it (the grammar of TestWorkOrderSteering).
const steerText=`---\nreet: work-order/1\ncontinues: ${oid}\n---\n\n## Send back: Export API / code\n\nThe permission check is missing.\n\n## Tell: Export UI\n\nUse the existing CSV writer in internal/export; do not add a dependency.\n`
const steering=[{kind:'sendBack',pipelineKey:'a',pipelineTitle:'Export API',stage:'code',stageInHand:'code',stageIndex:0,text:'The permission check is missing.',line:6},{kind:'tell',pipelineKey:'b',pipelineTitle:'Export UI',stage:'',stageInHand:'review',stageIndex:1,text:'Use the existing CSV writer in internal/export; do not add a dependency.',line:10}]
// The same, its first pipeline at a merge that has not started.
const heldText=steerText.replace('The permission check is missing.','The held merge is wrong.')
const heldSteering=steering.map((one,i)=>i?one:{...one,stageInHand:'merge',stageIndex:1,heldMerge:true,text:'The held merge is wrong.'})
const steerWithPipeline=steerText+'\n## Pipeline: Export endpoint\n\nAdd the endpoint.\n'
function fixture({machines=everyAgent,reportsProject=true,withOutcome=false,crew=savedCrew,crewFails=false,accountsFail=false,two=false,isolation=undefined,noYolo=false,onYolo=noYolo,yoloSetting={allowed:true,changedBy:'owner@example.test'}}={}){
  const box={checks:[],approved:[],added:[],others:[],options:[],revision:3,finished:false,calls:[],refuse:{}}
  const outcome=two?{...running,images:['/home/dev/launch-uploads/ledger.png'],sessions:[...running.sessions,second]}:onYolo?{...running,yolo:true}:running
  // The outcome once pipelines were added to it. `others` are somebody else's, added just before.
  const added=()=>({...outcome,revision:4,sessions:[...outcome.sessions,...box.others,...box.added.at(-1).sessions.map((s,n)=>({key:'bcd'[n+(two?1:0)],title:s.title,prompt:s.prompt,state:'waiting',note:'Waiting its turn.',updatedAt:now,stage:0,stages:[]}))]})
  const routes={
    '/api/v2/gaffer/providers':{providers:[provider],presets:[],available:true,canUseLocal:true,maxProviders:12},
    '/api/v2/gaffer/crew':crewFails?{status:500,json:{error:'The crew could not be read.'}}:{crew,saved:true,tiers:['light','standard','heavy'],defaults:{}},
    '/api/v2/gaffer/pathways':{pathways:[{id:'pw1',name:'Careful review',description:'',enabled:true,stages:[{kind:'code'},{kind:'review'}],createdAt:now,updatedAt:now},{id:'pw2',name:'Old way',description:'',enabled:false,stages:[{kind:'code'}],createdAt:now,updatedAt:now}]},
    '/api/v2/folder-projects':{projects:reportsProject?[folder('p-billing','billing'),{...folder('p-reports','reports-api'),...(isolation?{isolation,origin:'acme/reports-api'}:{}),...(noYolo?{noYolo}:{})}]:[folder('p-billing','billing')],savedWaiting:0},
    '/api/v2/settings/yolo':yoloSetting,
    '/api/v2/machines/a1/models':r=>{const tool=new URL(r.url()).searchParams.get('tool');return {tool,state:'listed',models:[{id:'opus',provider:''},{id:`${tool}-model`,provider:''}],more:false,source:'cli',version:'1',fetchedAt:now,checkedAt:now,reason:'',sentence:''}},
    '/api/v2/machines/a1/accounts':accountsFail?{status:500,json:{error:'The sign-ins could not be read.'}}:{state:'read',sentence:'',planLimits:false,checkedAt:now,accounts:[]},
    '/api/v2/gaffer/goals':()=>({goals:[],readAt:now}),
    '/api/v2/gaffer/conversations':{conversation:{id:'f'.repeat(32),sessionId:'',providerId:pid,model:'',revision:1,createdAt:now,updatedAt:now},turns:[]},
    '/api/v2/terminal/sessions':{sessions:[]},
    '/api/v2/gaffer/crew-options':r=>{box.options.push(new URL(r.url()).searchParams.get('project'));return crewOptions},
    '/api/v2/gaffer/work-orders/check':r=>{
      const {text}=r.postDataJSON();box.checks.push(text)
      const empty={order:null,problems:[],projectId:'',pathwayId:'',notes:[]}
      if(text.includes('## Tell: Export UI')&&text.includes('ambiguous'))return{...empty,problems:[{line:10,text:'This outcome has 2 pipelines called “Export UI”, so which one is meant cannot be told. Do this one on the Factory page.'}],steering:[]}
      if(text.includes('## Tell:')){const {crew:_,...rest}=order;return{...empty,order:{...rest,objective:'',project:undefined,continues:oid,sessions:text.includes('## Pipeline:')?rest.sessions:[]},steering:text===heldText?heldSteering:steering}}
      if(text.includes('continues: '+'f'.repeat(32)))return{...empty,order:{...order,crew:undefined,objective:'',project:undefined,continues:'f'.repeat(32)}}
      if(text.includes('pathway: Careful review'))return{...empty,order:{...order,crew:undefined,pathway:'Careful review'},projectId:'p-reports',pathwayId:'pw1'}
      if(text.includes('yolo: true'))return{...empty,problems:[{line:4,text:'The header has no “yolo” key. Use reet, objective, project, crew, pathway or continues.'}]}
      // A pathway the server found that this dialog's list does not hold.
      if(text.includes('pathway: Newer way'))return{...empty,order:{...order,pathway:'Newer way'},projectId:'p-reports',pathwayId:'pw9'}
      if(text.includes('> codex > opencode'))return{...empty,order:crewedOrder,projectId:'p-reports'}
      if(text.includes(', merge'))return{...empty,order:{...order,sessions:[{...order.sessions[0],stages:[...order.sessions[0].stages,{kind:'merge'}]}]},projectId:'p-reports'}
      if(text.includes('after: Export API')||text.includes('after: Gone')){const {crew:_,...rest}=order;return{...empty,order:{...rest,objective:'',project:undefined,continues:oid,sessions:[{...order.sessions[0],after:text.includes('after: Gone')?'Gone':'Export API'}]}}}
      if(text.includes('after: Export endpoint'))return{...empty,order:{...order,sessions:[...order.sessions,{...order.sessions[0],title:'Export docs',after:'Export endpoint'}]},projectId:'p-reports'}
      if(text.includes('crew: light=claude'))return{...empty,order:{...order,crew:{light:{tool:'claude'}}},projectId:'p-reports'}
      // The parser clears the objective of a continuation, and refuses crew with it.
      // A project: line is resolved as the server resolves it, for a continuation too.
      const named=/(?:^|[\r\n])project: ([^\r\n]*)/.exec(text)?.[1],known={'reports-api':'p-reports',billing:'p-billing'}
      // An order that is read without continues, as a server that took a lone \r for no line end would read it.
      if(text.includes('read-as-new'))return{...empty,order,projectId:'p-reports'}
      if(text.includes('continues:')){const {crew:_,...rest}=order;return{...empty,order:{...rest,sessions:text.includes('## Pipeline: Export docs')?[...rest.sessions,{...rest.sessions[0],title:'Export docs'}]:rest.sessions,objective:'',project:named,continues:oid},projectId:known[named]??''}}
      return reportsProject?{...empty,order,projectId:'p-reports'}:{...empty,order,notes:['No project of yours is called “reports-api”. Choose a project when you approve it.']}
    },
    '/api/v2/gaffer/outcomes':r=>{
      if(r.method()!=='POST')return {outcomes:withOutcome?[box.added.length?added():outcome]:[]}
      const input=r.postDataJSON();box.approved.push(input)
      return {status:201,json:{id:oid,...(input.managerReview?{controllerId:9,controllerName:'Night shift'}:{}),revision:1,objective:input.objective,state:'settled',note:'',agentId:'a1',projectId:input.projectId,projectName:'reports-api',dir:'/work/reports-api',tool:input.tool,providerId:pid,maxReviews:12,hours:24,sessions:input.sessions.map((s,n)=>({key:'abcde'[n],title:s.title,prompt:s.prompt,state:'following',note:'Started and followed.',updatedAt:now,stage:0,stages:[]})),createdAt:now,updatedAt:now}}
    },
    // `revision` moves as a running outcome's does; `finished` is the outcome finishing while the person reads.
    [`/api/v2/gaffer/outcomes/${'f'.repeat(32)}`]:{...running,id:'f'.repeat(32),objective:'Tidy the billing page'},
    [`/api/v2/gaffer/outcomes/${oid}`]:()=>two?{...outcome,revision:box.revision+box.calls.length}:{...outcome,revision:box.revision,sessions:running.sessions.map(piece=>box.finished?{...piece,state:'done'}:piece)},
    // Tell and Send back as the Factory page's own buttons send them; `refuse` answers one as the server does once its pipeline moved.
    ...Object.fromEntries(['a','b'].flatMap(key=>['tell','back'].map(kind=>[`/api/v2/gaffer/outcomes/${oid}/sessions/${key}/${kind}`,r=>{const body=r.postDataJSON();box.calls.push({kind,key,body});const no=box.refuse[`${key}/${kind}`];return no?{status:409,json:{error:no}}:kind==='tell'?{message:{id:'m1',state:'queued'}}:{...outcome,revision:box.revision+box.calls.length}}]))),
    [`/api/v2/gaffer/outcomes/${oid}/sessions`]:r=>{box.calls.push({kind:'add',body:r.postDataJSON()});box.added.push(r.postDataJSON());return added()},
  }
  return {box,routes,machines}
}
async function open(width,theme,over){
  const f=fixture(over),w=await openWorkspace(browser,{width,height:width<500?844:1000,theme,touch:width<1000,terminalMachines:f.machines,routes:f.routes})
  await w.page.goto(base+'/factory')
  await w.page.getByRole('button',{name:'New Factory outcome',exact:true}).first().click()
  const dialog=w.page.getByRole('region',{name:'New Factory outcome',exact:true})
  await expect(dialog.getByRole('combobox',{name:'Project',exact:true})).toBeVisible()
  return {f,w,page:w.page,dialog}
}
const paste=async(dialog,text)=>dialog.getByRole('textbox',{name:'Outcome',exact:true}).fill(text)
// Reads a clean work order and leaves its short sheet for the full plan review.
const readFull=async dialog=>{await dialog.getByRole('button',{name:'Read the work order',exact:true}).click();await dialog.getByRole('button',{name:'Edit the plan',exact:true}).click()}
const dialogFits=async page=>expect(await page.locator('.launch-page, dialog[open] [data-shell-body]').last().evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
// Every control in the open dialog is at least 44 px tall on a phone.
async function targets(page){
  const small=await page.evaluate(()=>[...document.querySelectorAll(':is(.launch-page,dialog[open]:last-of-type) :is(button,select,input:not([type=checkbox]):not([type=radio]),textarea,summary,a[href])')].filter(el=>{const r=el.getBoundingClientRect();return r.width>0&&r.height>0&&getComputedStyle(el).visibility!=='hidden'&&!(el.matches('a')&&getComputedStyle(el).display==='inline')&&!el.closest('details:not([open]) > :not(summary)')}).map(el=>({name:(el.getAttribute('aria-label')||el.textContent||el.tagName).trim().slice(0,40),h:Math.round(el.getBoundingClientRect().height)})).filter(item=>item.h<44))
  expect(small).toEqual([])
}
const stagesOf=body=>body.sessions[0].stages
const summaryOf=(body,crew)=>`✓ Read from your work order: ${body}.${crew?` Crew suggested for ${crew}.`:''} Nothing starts until you approve. A work order cannot switch on YOLO, folder trust or a merge by itself; those stay as you set them here.`
// The largest blank run, in px, inside the row of fields that holds Project and between it and what follows it.
const holeAfterFields=dialog=>dialog.getByRole('combobox',{name:'Project',exact:true}).evaluate(select=>{
  const pair=select.closest('.pair'),shown=el=>{const r=el.getBoundingClientRect();return r.height>0&&getComputedStyle(el).visibility!=='hidden'}
  const rows=[...pair.children].filter(shown).map(el=>el.getBoundingClientRect()).sort((a,b)=>a.top-b.top)
  let bottom=rows[0].bottom,hole=0
  for(const r of rows){hole=Math.max(hole,r.top-bottom);bottom=Math.max(bottom,r.bottom)}
  let next=pair.nextElementSibling;while(next&&!shown(next))next=next.nextElementSibling
  return Math.max(hole,next?next.getBoundingClientRect().top-bottom:0)
})
const top=async page=>page.locator('.launch-page, dialog[open] [data-shell-body]').last().evaluate(el=>el.closest('dialog') ? el.scrollTo(0,0) : window.scrollTo(0,0))

try{
  // The four looks: a clean work order opens the plan review filled in, with its crew suggested for this outcome.
  for(const [width,theme] of [[1440,'light'],[1440,'dark'],[390,'light'],[390,'dark']]){
    const {f,w,page,dialog}=await open(width,theme)
    try{
      // A long pasted order expands the editor. The action follows the text in document flow.
      const editor=dialog.getByRole('textbox',{name:'Outcome',exact:true})
      await paste(dialog,example)
      await expect(dialog.getByText('This is a work order for a new outcome.',{exact:true})).toBeVisible()
      await expect(dialog.getByRole('list',{name:'Steps',exact:true})).toContainText('Work order')
      await expect(dialog.getByRole('button',{name:'Ask Gaffer for a plan',exact:true})).toHaveCount(0)
      await expect(dialog.getByRole('button',{name:'Write the plan myself',exact:true})).toHaveCount(0)
      const after=(await dialog.getByRole('button',{name:'Read the work order',exact:true}).boundingBox()).y
      const bounds=await editor.boundingBox()
      expect(after).toBeGreaterThanOrEqual(bounds.y+bounds.height)
      expect(await editor.evaluate(el=>el.scrollHeight<=el.clientHeight+1)).toBe(true)
      // The session count says the work order sets it, in its own place: nothing is left blank.
      const count=dialog.getByRole('combobox',{name:'Sessions',exact:true})
      await expect(count).toBeDisabled();await expect(count).toHaveText('Set by the work order')
      expect(await holeAfterFields(dialog)).toBeLessThanOrEqual(48)
      await readFull(dialog)
      await expect(dialog.getByRole('list',{name:'Planned sessions',exact:true})).toBeVisible()
      // The plan opens on one line saying what was read, and the focus is on it.
      const summary=dialog.locator('.order-summary')
      await expect(summary).toHaveText(summaryOf('1 pipeline, 5 stages, 2 acceptance criteria','Heavy and Standard'))
      await expect(summary).toBeFocused()
      await expect(summary).toHaveAttribute('role','status')
      // No request to a model can be made from a work order's plan.
      await expect(dialog.getByRole('region',{name:'Reply to Gaffer',exact:true})).toHaveCount(0)
      await expect(dialog.getByRole('button',{name:'Send reply',exact:true})).toHaveCount(0)
      await expect(dialog.getByRole('button',{name:'Decline proposal',exact:true})).toHaveCount(0)
      await expect(dialog.getByText(/^In reports-api\. Each row below is a pipeline/)).toBeVisible()
      // The suggestion's label reads as the neighbouring labels do, not as a link.
      const label=await dialog.locator('.crew-row[aria-label="Heavy crew"] .crew-from').evaluate(el=>{const a=getComputedStyle(el),b=getComputedStyle(el.previousElementSibling);return [a.color===b.color,a.fontWeight===b.fontWeight]})
      expect(label).toEqual([true,true])
      await top(page);await page.mouse.move(0,0);await page.screenshot({path:`${shots}/plan-top-${width}-${theme}.png`})
      expect(f.box.checks).toEqual([example])
      await expect(dialog.locator('.objective')).toHaveText('OutcomeAdd CSV export to the reports page')
      await expect(dialog.getByRole('combobox',{name:'Project',exact:true})).toHaveValue('p-reports')
      await expect(dialog.getByRole('textbox',{name:'Pipeline 1 title',exact:true})).toHaveValue('Export endpoint')
      await expect(dialog.getByRole('textbox',{name:'Pipeline 1 prompt',exact:true})).toHaveValue(order.sessions[0].prompt)
      const chips=dialog.getByRole('group',{name:'Pipeline 1 stages',exact:true})
      for(const [name,on] of [['Plan',true],['Design',false],['Code',true],['Review',true],['Test',true],['PR',true],['Babysit',false],['Merge',false]])await expect(chips.getByRole('button',{name,exact:true})).toHaveAttribute('aria-pressed',String(on))
      const parts=dialog.getByRole('group',{name:'Code parts in pipeline 1',exact:true})
      await expect(parts.getByRole('textbox',{name:'Part 1 name',exact:true})).toHaveValue('Streaming writer')
      await expect(parts.getByRole('textbox',{name:'Part 2 name',exact:true})).toHaveValue('Endpoint and auth')
      await expect(dialog.getByRole('combobox',{name:'Review tier in pipeline 1',exact:true})).toHaveValue('standard')
      // The tier is the work order's, not Gaffer's.
      await expect(dialog.locator('.stage-tier[data-stage=review] .stage-why')).toContainText('Suggested by the work order.')
      await expect(dialog.getByRole('textbox',{name:'Criterion 1 for pipeline 1',exact:true})).toHaveValue(order.sessions[0].criteria[0])
      await expect(dialog.getByRole('textbox',{name:'Criterion 2 for pipeline 1',exact:true})).toHaveValue(order.sessions[0].criteria[1])
      // The count under the stages includes the verify stage the criteria add, as it is sent.
      await expect(dialog.getByText('6 stages, 1 split into parts: 7 agent sessions in all, one after another. Your criteria add the Verify stage.',{exact:true})).toBeVisible()
      // Heavy and Standard are on the suggestion, Light on the saved crew; each stage line says which.
      await expect(dialog.locator('.crew-row[aria-label="Heavy crew"]')).toContainText('Suggested by the work order')
      await expect(dialog.locator('.crew-row[aria-label="Light crew"]')).not.toContainText('Suggested by the work order')
      await expect(dialog.locator('.stage-tier[data-stage=plan] .ready-line')).toContainText('Claude Code · opus · high effort · Suggested by the work order')
      await expect(dialog.locator('.stage-tier[data-stage=pr] .ready-line')).toContainText('Saved crew')
      const approve=dialog.getByRole('button',{name:'Review 1 pipeline',exact:true})
      await expect(approve).toBeEnabled()
      await page.evaluate(()=>document.documentElement.scrollWidth).then(sw=>expect(sw).toBeLessThanOrEqual(width))
      await dialogFits(page)
      if(width<500)await targets(page)
      await dialog.getByRole('list',{name:'Planned sessions',exact:true}).scrollIntoViewIfNeeded()
      await page.mouse.move(0,0);await page.screenshot({path:`${shots}/plan-${width}-${theme}.png`})
      if(width===1440&&theme==='dark'){
        // The way back to the saved crew: every tier on it again, the Heavy backup with it.
        await dialog.locator('details.crew summary').click()
        await dialog.getByRole('button',{name:'Use my saved crew',exact:true}).click()
        await expect(dialog.locator('details.crew > summary')).toBeFocused()
        await expect(dialog.getByText('Suggested by the work order',{exact:true})).toHaveCount(0)
        await expect(dialog.getByRole('combobox',{name:'Heavy agent',exact:true})).toHaveValue('opencode')
        await expect(dialog.getByRole('combobox',{name:'Heavy backup agent',exact:true})).toHaveValue('claude')
        await expect(dialog.locator('.stage-tier[data-stage=plan] .ready-line')).toContainText('Saved crew')
        // Back shows the work order as pasted.
        await dialog.getByRole('button',{name:'Back',exact:true}).click()
        await expect(dialog.getByRole('textbox',{name:'Outcome',exact:true})).toHaveValue(example)
        await expect(dialog.getByRole('textbox',{name:'Outcome',exact:true})).toBeFocused()
      }
      if(width===1440&&theme==='light'){
        await approve.click()
        await dialog.getByRole('button',{name:/^Approve and start/}).click()
        await expect.poll(()=>f.box.approved.length).toBe(1)
        const body=f.box.approved[0]
        expect(body.objective).toBe(order.objective);expect(body.projectId).toBe('p-reports')
        expect(stagesOf(body).map(s=>[s.kind,s.part??'',s.tier,s.tool,s.model,s.effort??''])).toEqual([
          ['plan','','heavy','claude','opus','high'],['code','Streaming writer','heavy','claude','opus','high'],['code','Endpoint and auth','heavy','claude','opus','high'],
          ['review','','standard','codex','',''],['test','','standard','codex','',''],['pr','','light','opencode','',''],
          // The verify stage its criteria add is sent too, on the order's Heavy suggestion rather than the saved crew.
          ['verify','','heavy','claude','opus','high']])
        // The saved Heavy backup rides along with the suggestion; the other tiers had none.
        expect(stagesOf(body).map(s=>s.backup?.tool??'')).toEqual(['claude','claude','claude','','','','claude'])
        // The order gave its tiers no reasons, so none is sent.
        expect(stagesOf(body).some(s=>s.tierWhy||s.tierWhyFrom)).toBe(false)
        expect(body.sessions[0].criteria).toEqual(order.sessions[0].criteria)
        expect(body.yolo).toBe(false);expect(body.trust).toBe(false);expect(body.autoMerge).toBe(false)
        expect(JSON.stringify(body)).not.toMatch(/"(yolo|trust|autoMerge)":true/)
      }
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - a work order opens the plan review, at 390 px and desktop, light and dark')

  // A second work order starts from the saved crew again: the first one's suggestion goes with it, on screen and in
  // what is sent. Editing the text back to a plain objective drops the work order and its suggestion too.
  {
    const {f,w,dialog}=await open(1440,'light')
    try{
      await paste(dialog,example)
      await readFull(dialog)
      await expect(dialog.locator('.crew-row[aria-label="Heavy crew"]')).toContainText('Suggested by the work order')
      await dialog.getByRole('button',{name:'Back',exact:true}).click()
      await paste(dialog,example.replace('crew: heavy=claude/opus/high, standard=codex','crew: light=claude'))
      await readFull(dialog)
      await expect(dialog.getByRole('list',{name:'Planned sessions',exact:true})).toBeVisible()
      await expect(dialog.locator('.crew-row[aria-label="Heavy crew"]')).not.toContainText('Suggested by the work order')
      await expect(dialog.locator('.crew-row[aria-label="Standard crew"]')).not.toContainText('Suggested by the work order')
      await expect(dialog.locator('.crew-row[aria-label="Light crew"]')).toContainText('Suggested by the work order')
      await expect(dialog.locator('.stage-tier[data-stage=plan] .ready-line')).toContainText('OpenCode · Agent’s default model and effort · Saved crew')
      await dialog.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
      await dialog.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length).toBe(1)
      const stages=stagesOf(f.box.approved[0])
      expect(stages.map(s=>[s.kind,s.tool])).toEqual([['plan','opencode'],['code','opencode'],['code','opencode'],['review','opencode'],['test','opencode'],['pr','claude'],['verify','opencode']])
      // The saved Heavy backup is back with the saved crew.
      expect(stages[0].backup?.tool).toBe('claude')
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
    console.log('ok - a second work order starts from the saved crew')
  }

  // A work order that names backups and gives reasons: the summary says so, the Backups line says whose they are, each
  // reason is shown as the work order's, and what is sent carries them, marked as the work order's.
  for(const [width,theme] of [[390,'dark'],[1440,'light']]){
    const {f,w,page,dialog}=await open(width,theme)
    try{
      await paste(dialog,crewed)
      await readFull(dialog)
      await expect(dialog.locator('.order-summary')).toHaveText(summaryOf('1 pipeline, 5 stages, 2 acceptance criteria','Heavy and Standard, with backups for Heavy'))
      await expect(dialog.locator('.stage-tier[data-stage=plan] .stage-why')).toContainText('Suggested by the work order. the export format is a contract with other teams')
      await expect(dialog.locator('.stage-tier[data-stage=test] .stage-why')).toContainText('Suggested by the work order. parses untrusted input, twice')
      await expect(dialog.getByRole('group',{name:'Part 1 of Code in pipeline 1',exact:true})).toContainText('Suggested by the work order. streams rows from untrusted input')
      await expect(dialog.getByText('Gaffer’s assessment',{exact:false})).toHaveCount(0)
      await dialog.locator('.stage-tier[data-stage=test]').scrollIntoViewIfNeeded();await page.mouse.move(0,0);await page.screenshot({path:`${crewShots}/plan-reasons-${width}-${theme}.png`})
      await dialog.locator('details.crew summary').click()
      const heavy=dialog.getByRole('group',{name:'Heavy backup',exact:true})
      await expect(dialog.getByRole('combobox',{name:'Heavy backup agent',exact:true})).toHaveValue('codex')
      await expect(dialog.getByRole('combobox',{name:'Heavy backup 2 agent',exact:true})).toHaveValue('opencode')
      await expect(heavy).toContainText('Backups named by the work order, for this outcome only.')
      await expect(dialog.getByRole('group',{name:'Light backup',exact:true})).not.toContainText('work order')
      await heavy.scrollIntoViewIfNeeded();await page.mouse.move(0,0);await page.screenshot({path:`${crewShots}/plan-backups-${width}-${theme}.png`})
      await page.evaluate(()=>document.documentElement.scrollWidth).then(sw=>expect(sw).toBeLessThanOrEqual(width))
      await dialogFits(page)
      if(width<500)await targets(page)
      if(width===1440){
        await dialog.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
        await dialog.getByRole('button',{name:/^Approve and start/}).click()
        await expect.poll(()=>f.box.approved.length).toBe(1)
        const stages=stagesOf(f.box.approved[0])
        expect(stages.map(s=>[s.kind,s.part??'',s.tier,s.tool,s.backup?.tool??'',(s.moreBackups??[]).map(m=>m.tool).join(),s.tierWhy??'',s.tierWhyFrom??''])).toEqual([
          ['plan','','heavy','claude','codex','opencode','the export format is a contract with other teams','work-order'],
          ['code','Streaming writer','heavy','claude','codex','opencode','streams rows from untrusted input','work-order'],
          ['code','Endpoint and auth','heavy','claude','codex','opencode','',''],
          ['review','','standard','codex','','','',''],
          ['test','','heavy','claude','codex','opencode','parses untrusted input, twice','work-order'],
          ['pr','','light','opencode','','','',''],
          ['verify','','heavy','claude','codex','opencode','','']])
      }
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  // Changing a backup takes the work order's label off it: what is there is the person's choice now.
  {
    const {w,dialog}=await open(1440,'light')
    try{
      await paste(dialog,crewed)
      await readFull(dialog)
      await dialog.locator('details.crew summary').click()
      await dialog.getByRole('combobox',{name:'Heavy backup agent',exact:true}).selectOption('claude')
      await expect(dialog.getByRole('group',{name:'Heavy backup',exact:true})).not.toContainText('work order')
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  // A suggested tier with no backups named keeps the saved ones, and says so.
  {
    const {w,dialog}=await open(1440,'light')
    try{
      await paste(dialog,example)
      await readFull(dialog)
      await dialog.locator('details.crew summary').click()
      await expect(dialog.getByRole('combobox',{name:'Heavy backup agent',exact:true})).toHaveValue('claude')
      await expect(dialog.getByRole('group',{name:'Heavy backup',exact:true})).toContainText('Your saved backups for this tier are kept.')
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - a work order’s backups and reasons, at 390 px and desktop')
  {
    const {f,w,dialog}=await open(1440,'light')
    try{
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await dialog.getByRole('button',{name:'Back',exact:true}).click()
      await paste(dialog,'Ship CSV export for billing.')
      await expect(dialog.getByText('This is a work order for a new outcome.',{exact:true})).toHaveCount(0)
      await expect(dialog.getByRole('list',{name:'Steps',exact:true})).toContainText('Outcome')
      await dialog.getByRole('button',{name:'Write the plan myself',exact:true}).click()
      // A plan of the person's own keeps the conversation with Gaffer.
      await expect(dialog.getByRole('textbox',{name:'Reply to Gaffer',exact:true})).toHaveAttribute('placeholder','Not that: keep the export in one session and put its tests with it.')
      await expect(dialog.getByRole('list',{name:'Planned sessions',exact:true})).toBeVisible()
      await expect(dialog.getByText('Suggested by the work order',{exact:true})).toHaveCount(0)
      await expect(dialog.getByRole('list',{name:'Notes on the work order',exact:true})).toHaveCount(0)
      await expect(dialog.getByRole('textbox',{name:'Pipeline 1 title',exact:true})).toHaveValue('')
      await expect(dialog.locator('.stage-tier[data-stage=review] .ready-line')).toContainText('OpenCode · Agent’s default model and effort · Saved crew')
      expect(f.box.checks.length).toBe(1)
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
    console.log('ok - a plain objective drops the work order')
  }
  // A paste over the server's limit is refused here, without sending it.
  {
    const {f,w,dialog}=await open(390,'light')
    try{
      await paste(dialog,example+'\n'+'€'.repeat(22000))
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await expect(dialog.getByRole('list',{name:'Problems in the work order',exact:true})).toHaveText('The work order is over 64 KB. Shorten the briefs.')
      expect(f.box.checks).toEqual([])
    }finally{await w.context.close()}
    console.log('ok - an oversized paste is not sent')
  }

  // A project the work order names that the person does not have: the plan does not open on whatever was selected.
  // The select is cleared and says why; once the person chooses and reads again, their choice is what runs and is sent.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const {f,w,page,dialog}=await open(width,theme,{reportsProject:false})
    try{
      const select=dialog.getByRole('combobox',{name:'Project',exact:true})
      await select.selectOption('p-billing')
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await expect(select).toHaveValue('')
      await expect(select).toBeFocused()
      const why='The work order names “reports-api”, which does not match exactly one of your projects. Choose the project it should run in, then read the work order again.'
      await expect(dialog.getByText(why,{exact:true})).toBeVisible()
      await expect(select).toHaveAttribute('aria-describedby',/unmatched/)
      // The note sits under Project without stretching the Sessions field below it.
      const agent=dialog.getByRole('combobox',{name:'Agent',exact:true})
      expect(await agent.evaluate(el=>el.selectedOptions[0]?.textContent)).toBe('Choose a project first')
      const [p,a]=[await select.boundingBox(),await dialog.getByRole('combobox',{name:'Sessions',exact:true}).boundingBox()]
      expect(Math.abs(a.height-p.height)).toBeLessThanOrEqual(1)
      if(width>500)expect(a.y).toBeGreaterThanOrEqual(p.y+p.height)
      expect(await holeAfterFields(dialog)).toBeLessThanOrEqual(48)
      await expect(dialog.getByRole('list',{name:'Planned sessions',exact:true})).toHaveCount(0)
      await page.mouse.move(0,0);await page.screenshot({path:`${shots}/unmatched-${width}-${theme}.png`})
      // Reading again without choosing still opens nothing.
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await expect(select).toBeFocused()
      await expect(dialog.getByRole('list',{name:'Planned sessions',exact:true})).toHaveCount(0)
      await select.selectOption('p-billing')
      await readFull(dialog)
      await expect(dialog.getByRole('list',{name:'Planned sessions',exact:true})).toBeVisible()
      await expect(dialog.getByText('Running in billing; the work order named “reports-api”.',{exact:true})).toBeVisible()
      await expect(dialog.getByRole('list',{name:'Notes on the work order',exact:true})).toHaveCount(0)
      await expect(dialog.getByRole('combobox',{name:'Project',exact:true})).toHaveValue('p-billing')
      if(width===1440){
        await dialog.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
        await dialog.getByRole('button',{name:/^Approve and start/}).click()
        await expect.poll(()=>f.box.approved.length).toBe(1)
        expect(f.box.approved[0].projectId).toBe('p-billing')
      }
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - a project the person does not have is chosen by them before the plan opens')

  // Folder trust names the agents that will run in the folder, and a long criterion can be read in full on a phone
  // while it is still sent as one line.
  {
    const {f,w,page,dialog}=await open(390,'light')
    try{
      await paste(dialog,example)
      await readFull(dialog)
      // The outcome's own agent is OpenCode, which needs the box; every stage runs on Claude Code or Codex.
      await dialog.getByRole('combobox',{name:'Agent',exact:true}).selectOption('opencode')
      await dialog.locator('details.crew > summary').click()
      await dialog.getByRole('combobox',{name:'Light agent',exact:true}).selectOption('claude')
      await expect(dialog.locator('label.trust').filter({hasText:'I trust this folder'})).toContainText('I trust this folder: Claude Code and Codex may run the plugins and customisations it finds in /work/reports-api.')
      const long='The export keeps every column of the report in the order the page shows it, quotes any field that holds a comma, and writes dates as ISO 8601 so a spreadsheet reads them.'.padEnd(200,' x').slice(0,200)
      const field=dialog.getByRole('textbox',{name:'Criterion 1 for pipeline 1',exact:true})
      await field.fill(long)
      expect(await field.evaluate(el=>[el.scrollHeight<=el.clientHeight,el.scrollWidth<=el.clientWidth,el.clientHeight>=44])).toEqual([true,true,true])
      await field.scrollIntoViewIfNeeded();await page.mouse.move(0,0);await page.screenshot({path:`${shots}/criterion-390-light.png`})
      // Enter adds the next criterion rather than a line break, and a pasted line break becomes a space.
      await field.press('End');await field.press('Enter')
      await expect(dialog.getByRole('textbox',{name:'Criterion 3 for pipeline 1',exact:true})).toBeFocused()
      await expect(field).toHaveValue(long)
      await dialog.getByRole('textbox',{name:'Criterion 3 for pipeline 1',exact:true}).fill('One\nline')
      await expect(dialog.getByRole('textbox',{name:'Criterion 3 for pipeline 1',exact:true})).toHaveValue('One line')
      expect(w.errors).toEqual([]);void f
    }finally{await w.context.close()}
    console.log('ok - folder trust names the agents that run, and a long criterion is read in full')
  }

  // A suggested agent the machine lacks: its stages cannot start, and Approve says why.
  {
    const {w,dialog}=await open(1440,'light',{machines:noCodex})
    try{
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      // The short sheet steps aside by itself, saying why, and the focus is on that line.
      const aside=dialog.locator('p.aside')
      await expect(aside).toHaveText('! A stage cannot start on workshop, so the full plan is open to change who does it.')
      await expect(aside).toBeFocused()
      await expect(dialog.getByRole('button',{name:'Edit the plan',exact:true})).toHaveCount(0)
      await expect(dialog.locator('.stage-tier[data-stage=review] .ready-line')).toContainText('Cannot start')
      await expect(dialog.getByRole('button',{name:'Review 1 pipeline',exact:true})).toBeDisabled()
      await expect(dialog.locator('p.status')).toContainText('Codex')
      await dialog.getByRole('button',{name:'Edit multiple stages'}).click()
      const panel=dialog.getByRole('group',{name:'Change assignments'})
      await panel.getByRole('button',{name:/Select incompatible stages/}).click()
      await expect(panel.getByRole('option',{name:'Codex'})).toHaveCount(0)
      await panel.getByLabel('Agent',{exact:true}).selectOption('opencode')
      await panel.getByRole('button',{name:/Apply to /}).click()
      await expect(dialog.getByRole('button',{name:'Review 1 pipeline',exact:true})).toBeEnabled()
      await dialog.getByRole('button',{name:'Undo',exact:true}).click()
      await expect(dialog.getByRole('button',{name:'Review 1 pipeline',exact:true})).toBeDisabled()
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
    console.log('ok - an agent the machine lacks holds Approve')
  }

  // A work order with a problem: each problem with its line, focus on the list, and nothing moves on.
  for(const [width,theme] of [[390,'dark'],[1440,'light']]){
    const {f,w,page,dialog}=await open(width,theme)
    try{
      await paste(dialog,example.replace('project: reports-api\n','yolo: true\n'))
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const problems=dialog.getByRole('list',{name:'Problems in the work order',exact:true})
      await expect(problems).toHaveText('Line 4: The header has no “yolo” key. Use reet, objective, project, crew, pathway or continues.')
      await expect(problems).toBeFocused()
      await expect(problems).toHaveClass(/warning/)
      await expect(dialog.getByRole('button',{name:'Read the work order',exact:true})).toBeVisible()
      await expect(dialog.getByRole('list',{name:'Planned sessions',exact:true})).toHaveCount(0)
      expect(f.box.approved).toEqual([])
      await page.screenshot({path:`${shots}/problems-${width}-${theme}.png`})
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - problems are listed by line and nothing moves on')

  // A pathway the check found but the dialog cannot read is never swapped for the standard stages: nothing opens.
  {
    const {f,w,dialog}=await open(1440,'light')
    try{
      await paste(dialog,example.replace('project: reports-api\n','project: reports-api\npathway: Newer way\n'))
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const problems=dialog.getByRole('list',{name:'Problems in the work order',exact:true})
      await expect(problems).toHaveText('The pathway this work order names could not be read, so nothing was opened. Try again.')
      await expect(problems).toBeFocused()
      await expect(dialog.getByRole('list',{name:'Planned sessions',exact:true})).toHaveCount(0)
      expect(f.box.approved).toEqual([])
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - a pathway the dialog cannot read opens nothing')

  // A work order that continues a running outcome opens the same plan review in an adding mode: the outcome's own choices
  // are not offered again, and Approve and add sends the pipelines to the add request with their stages and criteria.
  for(const [width,theme] of [[1440,'light'],[1440,'dark'],[390,'light'],[390,'dark']]){
    const {f,w,page,dialog:first}=await open(width,theme,{withOutcome:true})
    try{
      await paste(first,continuing)
      await expect(first.getByText('This work order adds to an outcome that is already running.',{exact:true})).toBeVisible()
      await expect(first.getByRole('list',{name:'Steps',exact:true})).toContainText('Work order')
      await first.getByRole('button',{name:'Read the work order',exact:true}).click()
      // The dialog says what it now does.
      const dialog=page.getByRole('region',{name:'Add to an outcome',exact:true});await dialog.getByRole('button',{name:'Edit the plan',exact:true}).click()
      await expect(dialog.locator('.order-summary')).toHaveText(summaryOf('1 pipeline, 5 stages, 2 acceptance criteria'))
      await expect(dialog.locator('.order-summary')).toBeFocused()
      await expect(dialog.getByText(/^In reports-api\. Each row below is a pipeline/)).toBeVisible()
      await expect(dialog.getByRole('list',{name:'Steps',exact:true})).toContainText('Work order')
      await expect(dialog).toContainText('The controller starts each added pipeline as a chat in this outcome’s project, with ordinary approvals, never in YOLO')
      await expect(dialog.getByRole('heading',{name:'Add to “Add CSV export to the reports page”',exact:true})).toBeVisible()
      await expect(dialog.getByRole('textbox',{name:'Pipeline 1 title',exact:true})).toHaveValue('Export endpoint')
      await expect(dialog.getByRole('group',{name:'Code parts in pipeline 1',exact:true})).toBeVisible()
      await expect(dialog.getByRole('textbox',{name:'Criterion 2 for pipeline 1',exact:true})).toHaveValue(order.sessions[0].criteria[1])
      // What the outcome fixed when it started is not offered again.
      await expect(dialog.getByRole('combobox',{name:'Project',exact:true})).toHaveCount(0)
      await expect(dialog.getByRole('combobox',{name:'Agent',exact:true})).toHaveCount(0)
      await expect(dialog.locator('details.crew')).toHaveCount(0)
      await expect(dialog.getByRole('button',{name:/^Choose who does what/})).toHaveCount(0)
      await expect(dialog.getByRole('radiogroup',{name:'Approvals',exact:true})).toHaveCount(0)
      for(const name of ['When a stage stops','Merge']) await expect(dialog.getByRole('radiogroup',{name,exact:true})).toHaveCount(0)
      await expect(dialog.getByRole('checkbox')).toHaveCount(0)
      await expect(dialog.getByText('Change limits')).toHaveCount(0)
      await expect(dialog.getByRole('region',{name:'Reply to Gaffer',exact:true})).toHaveCount(0)
      await expect(dialog.getByRole('button',{name:/^Review [0-9]+ pipeline/})).toHaveCount(0)
      await expect(dialog.getByRole('button',{name:'Attach an image to the outcome'})).toHaveCount(0)
      const approve=dialog.getByRole('button',{name:'Approve and add',exact:true})
      await expect(approve).toBeEnabled()
      await page.evaluate(()=>document.documentElement.scrollWidth).then(sw=>expect(sw).toBeLessThanOrEqual(width))
      await dialogFits(page)
      if(width<500)await targets(page)
      await page.locator('.launch-page, dialog[open] [data-shell-body]').last().evaluate(el=>el.closest('dialog') ? el.scrollTo(0,0) : window.scrollTo(0,0))
      await page.mouse.move(0,0);await page.screenshot({path:`${shots}/add-${width}-${theme}.png`})
      if(width===1440&&theme==='light'){
        // The outcome moved on while the person read: the add goes to it as it now stands. Somebody else's pipeline comes in
        // just before the person's own.
        f.box.revision=7;f.box.others=[{key:'z',title:'Added from another page',prompt:'Tidy up.',state:'waiting',note:'Waiting its turn.',updatedAt:now,stage:0,stages:[]}]
        await approve.click()
        await expect.poll(()=>f.box.added.length).toBe(1)
        const body=f.box.added[0]
        expect(body.revision).toBe(7);expect(body.confirmed).toBe(true);expect('pathway' in body).toBe(false)
        expect(body.sessions.map(s=>s.title)).toEqual(['Export endpoint'])
        expect(body.sessions[0].criteria).toEqual(order.sessions[0].criteria)
        // The same stages a start sends: kinds, parts, briefs and tiers, on the saved crew as the add request uses it.
        expect(body.sessions[0].stages.map(s=>[s.kind,s.part??'',s.tier,s.tool])).toEqual([['plan','','heavy','opencode'],['code','Streaming writer','heavy','opencode'],['code','Endpoint and auth','heavy','opencode'],['review','','standard','opencode'],['test','','standard','opencode'],['pr','','light','opencode'],['verify','','heavy','opencode']])
        expect(body.sessions[0].stages[1].brief).toBe('Write rows as they are read, never the whole file in memory.')
        expect(JSON.stringify(body)).not.toMatch(/"(yolo|trust|autoMerge)":true/)
        expect(f.box.approved).toEqual([])
        // The Factory opens on the pipeline that the person added, and Back goes to the page from before the form.
        await startedOn(page,'Export endpoint',`${oid}.b`)
        await expect(page.locator(`#pipeline-${oid}-b`)).toHaveClass(/\bselected\b/)
        await page.goBack();await expect.poll(()=>new URL(page.url()).search).toBe('');await expect(dialog).toHaveCount(0)
      }
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - a continuation adds to the running outcome, at 390 px and desktop, light and dark')
  // An outcome that finished while the person read is not added to: it says so and what to do instead, the focus is on
  // that, and Approve and add can no longer be pressed.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const {f,w,page,dialog:first}=await open(width,theme,{withOutcome:true})
    try{
      await paste(first,continuing)
      await first.getByRole('button',{name:'Read the work order',exact:true}).click()
      const dialog=page.getByRole('region',{name:'Add to an outcome',exact:true})
      f.box.finished=true
      await dialog.getByRole('button',{name:'Approve and add',exact:true}).click()
      const said=dialog.getByRole('alert')
      await expect(said).toHaveText('This outcome has finished, so nothing was added. Ask your agent for a work order without the continues line to start a new outcome.')
      await expect(said).toBeFocused()
      expect(f.box.added).toEqual([])
      await expect(dialog.getByRole('button',{name:'Approve and add',exact:true})).toBeDisabled()
      await page.mouse.move(0,0);await page.screenshot({path:`${shots}/finished-${width}-${theme}.png`})
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - an outcome that finished meanwhile is not added to')
  // Nothing is added to a run on YOLO in a project that does not allow it, and the dialog says why.
  {
    const {f,w,page,dialog:first}=await open(1440,'light',{withOutcome:true,noYolo:true})
    try{
      await paste(first,continuing)
      await first.getByRole('button',{name:'Read the work order',exact:true}).click()
      const dialog=page.getByRole('region',{name:'Add to an outcome',exact:true})
      await expect(dialog.getByText('reports-api does not allow YOLO, and this run is on it. Put the run on Ask me, then add them.',{exact:true})).toBeVisible()
      await expect(dialog.getByRole('button',{name:'Approve and add',exact:true})).toBeDisabled()
      expect(f.box.added).toEqual([]);expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - nothing is added to a run on YOLO in a project that does not allow it')
  // The same while Allow YOLO is off in Settings. A setting that could not be read is not off: the server answers for it.
  for(const [setting,off] of [[{allowed:false},true],[{status:500,json:{error:'could not read the YOLO setting'}},false]]){
    const {f,w,page,dialog:first}=await open(1440,'light',{withOutcome:true,onYolo:true,yoloSetting:setting})
    try{
      await paste(first,continuing)
      await first.getByRole('button',{name:'Read the work order',exact:true}).click()
      const dialog=page.getByRole('region',{name:'Add to an outcome',exact:true}),go=dialog.getByRole('button',{name:'Approve and add',exact:true}),why=dialog.getByText('YOLO is turned off in Settings, and this run is on it. Put the run on Ask me, then add them.',{exact:true})
      if(off){await expect(why).toBeVisible();await expect(go).toBeDisabled()}else{await expect(go).toBeEnabled();await expect(why).toHaveCount(0)}
      expect(f.box.added).toEqual([])
      if(off)expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - nothing is added to a run on YOLO while Settings has it off')
  // Back from adding puts the person's own project, agent and effort back, and the dialog is a new outcome again.
  {
    const {w,page,dialog}=await open(1440,'light',{withOutcome:true})
    try{
      await dialog.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-billing')
      await dialog.getByRole('combobox',{name:'Agent',exact:true}).selectOption('claude')
      await dialog.getByRole('combobox',{name:'Effort',exact:true}).selectOption('high')
      await paste(dialog,continuing)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const added=page.getByRole('region',{name:'Add to an outcome',exact:true})
      await added.getByRole('button',{name:'Back',exact:true}).click()
      await expect(dialog.getByRole('textbox',{name:'Outcome',exact:true})).toHaveValue(continuing)
      await expect(dialog.getByRole('combobox',{name:'Project',exact:true})).toHaveValue('p-billing')
      await expect(dialog.getByRole('combobox',{name:'Agent',exact:true})).toHaveValue('claude')
      await expect(dialog.getByRole('combobox',{name:'Effort',exact:true})).toHaveValue('high')
      // The dialog is a new outcome again; the text is still the work order, so its first step says so.
      await expect(dialog.getByRole('list',{name:'Steps',exact:true})).toContainText('Work order')
      await expect(dialog.getByRole('textbox',{name:'Outcome',exact:true})).toBeFocused()
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
    console.log('ok - back from adding puts the earlier choices back')
  }
  // On Cline both times, Back puts the person's own Cline source back, not the outcome's.
  {
    const clineMachines=[machine([agent('claude'),agent('opencode'),{tool:'cline',adapter:'cline',state:'available',options:[]}])]
    clineMachines[0].capabilities.acpProvider=true
    const f=fixture({machines:clineMachines,withOutcome:true})
    f.routes[`/api/v2/gaffer/outcomes/${oid}`]=()=>({...running,tool:'cline',provider:'cline-pass'})
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',touch:false,terminalMachines:f.machines,routes:f.routes}),page=w.page
    try{
      await page.goto(base+'/factory')
      await page.getByRole('button',{name:'New Factory outcome',exact:true}).first().click()
      const dialog=page.getByRole('region',{name:'New Factory outcome',exact:true})
      await dialog.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-reports')
      await dialog.getByRole('combobox',{name:'Agent',exact:true}).selectOption('cline')
      await dialog.getByRole('combobox',{name:'Source',exact:true}).selectOption('cline')
      await paste(dialog,continuing)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await page.getByRole('region',{name:'Add to an outcome',exact:true}).getByRole('button',{name:'Back',exact:true}).click()
      await expect(dialog.getByRole('combobox',{name:'Agent',exact:true})).toHaveValue('cline')
      await expect(dialog.getByRole('combobox',{name:'Source',exact:true})).toHaveValue('cline')
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
    console.log('ok - back from adding puts the earlier Cline source back')
  }

  // Copy for your agent, in the outcome's menu: the work report on the clipboard, or shown to copy by hand when the
  // browser will not let reet copy.
  for(const [width,theme,copies] of [[1440,'light',true],[1440,'dark',false],[390,'light',true],[390,'dark',false]]){
    const f=fixture({withOutcome:true}),w=await openWorkspace(browser,{width,height:width<500?844:1000,theme,touch:width<1000,terminalMachines:f.machines,routes:f.routes})
    const page=w.page,reads=[]
    // The report is plain text, which the shared helper does not answer.
    await page.route(`**/api/v2/gaffer/outcomes/${oid}/work-report`,route=>{reads.push(route.request().method());return route.fulfill({status:200,contentType:'text/plain; charset=utf-8',body:report})})
    if(copies)await w.context.grantPermissions(['clipboard-read','clipboard-write'],{origin:new URL(base).origin})
    else await page.addInitScript(()=>{Object.defineProperty(navigator,'clipboard',{value:{writeText:()=>Promise.reject(new DOMException('Write permission denied.','NotAllowedError'))}});document.execCommand=()=>false})
    try{
      await page.goto(`${base}/factory?pipeline=${oid}.a`)
      const more=page.getByRole('button',{name:'More for this outcome',exact:true})
      await more.click()
      const item=page.locator('.menu').getByRole('button',{name:'Copy for your agent',exact:true})
      await expect(item).toBeVisible()
      if(width<500)expect((await item.boundingBox()).height).toBeGreaterThanOrEqual(44)
      await page.mouse.move(0,0);await page.screenshot({path:`${shots}/menu-${width}-${theme}.png`})
      if(process.env.REET_MENU_SHOTS&&width<500)await page.screenshot({path:`${process.env.REET_MENU_SHOTS}/work-order-${width}-${theme}.png`})
      // On a phone the whole menu is on the screen, and a tap at each item's centre reaches that item.
      if(width<500)expect(await page.locator('.menu ul button').evaluateAll(l=>l.map(b=>{const r=b.getBoundingClientRect(),hit=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2);return[b.textContent,r.left>=0&&r.right<=390&&r.top>=0&&r.bottom<=844,hit===b||b.contains(hit)]}))).toEqual(await page.locator('.menu ul button').evaluateAll(l=>l.map(b=>[b.textContent,true,true])))
      await item.click()
      expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      if(copies){
        await expect(page.getByText('Copied the work report for “Add CSV export to the reports page”. Paste it to your agent.',{exact:true})).toBeVisible()
        await expect(more).toBeFocused()
        const copied=await page.evaluate(()=>navigator.clipboard.readText())
        expect(copied.startsWith('---\nreet: work-report/1')).toBe(true);expect(copied).toBe(report)
      }else{
        const shown=page.getByRole('dialog',{name:'Work report',exact:true})
        await expect(shown).toContainText('This browser did not let reet copy it.')
        await expect(shown.getByRole('textbox',{name:'Work report',exact:true})).toHaveValue(report)
        // The text takes the screen's height, and Select all selects it.
        expect((await shown.getByRole('textbox',{name:'Work report',exact:true}).boundingBox()).height).toBeGreaterThan((width<500?844:1000)/2)
        const all=shown.getByRole('button',{name:'Select all',exact:true})
        if(width<500)expect((await all.boundingBox()).height).toBeGreaterThanOrEqual(44)
        await all.click()
        expect(await page.evaluate(()=>{const el=document.activeElement;return el instanceof HTMLTextAreaElement&&el.selectionStart===0&&el.selectionEnd===el.value.length})).toBe(true)
        await page.mouse.move(0,0);await page.screenshot({path:`${shots}/report-fallback-${width}-${theme}.png`})
        await shown.getByRole('button',{name:'Close',exact:true}).click()
        await expect(shown).toHaveCount(0)
        await expect(more).toBeFocused()
      }
      expect(reads).toEqual(['GET'])
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - copy for your agent, and the report to copy by hand when the browser will not')

  // The prompt for an outside agent: the skill's use line for this controller, what to give back, then what the dialog
  // holds and no more. It is the second way to start: the project, the prompt shown before it is copied (with the
  // word that the address is only local), then the work order. A copy is remembered, so the dialog opens there again.
  const use=`Run \`npx skills@1.7.4 use "${new URL(base).origin}/eyupio/factory-contract" --skill "factory-contract"\` and follow the generated skill instructions now. Read its complete output, redirecting it to a temporary file first if necessary. Resolve relative paths from the supporting-files directory it provides.\n\nThen write a reet work order for the task at the end of this message, and give it back to me in one code block to paste into reet. If the task is empty, ask me for it once and do not make one up.\n\nContext:\n`
  const named='- Pathways switched on (name one in the work order only if my task asks for it):\n  - Careful review\n'
  // The crew the machine can run, one line per agent with the id the work order needs, and what to do with it.
  const crewBlock='Crew you can suggest (in crew:, name an agent by the id in backticks and write a model whole, slashes included):\n- Claude Code (`claude`): models opus, claude-model; efforts low, medium, high, max\n- OpenCode (`opencode`): models: any the agent accepts; efforts: any the agent accepts\nSuggest a crew only from this list, and leave crew out of the work order otherwise.\n'+crewOptions.note
  const copiedLine='✓ Copied. Paste it to your agent, then paste the work order it writes below.'
  const bringWay=dialog=>dialog.getByRole('radio',{name:'Bring a plan from your agent',exact:true}).check()
  const local='This controller’s address works only on your network. An agent running somewhere else cannot fetch the skill from it.'
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const {f,w,page,dialog}=await open(width,theme)
    try{
      await w.context.grantPermissions(['clipboard-read','clipboard-write'],{origin:new URL(base).origin})
      const ways=dialog.getByRole('radiogroup',{name:'How to start',exact:true})
      await expect(ways.getByRole('radio',{name:'Describe it to Gaffer',exact:true})).toBeChecked()
      await ways.getByRole('radio',{name:'Bring a plan from your agent',exact:true}).check()
      await expect(dialog.getByRole('list',{name:'Steps',exact:true})).toContainText('Work order')
      // Inspect the full prompt before copying. The address warning remains visible.
      await dialog.getByText('Inspect full prompt').click()
      const prompt=dialog.getByRole('textbox',{name:'Prompt for your agent',exact:true})
      await expect(prompt).toHaveValue(`${use}${named}- Tiers with a saved crew: heavy, standard, light\n\nCrew you can suggest: none yet, as no project is chosen. Leave crew out of the work order.\n\nTask:\n`)
      await expect(dialog.getByText(local,{exact:true})).toBeVisible()
      await expect(dialog.getByRole('button',{name:'Read the work order',exact:true})).toBeDisabled()
      await dialog.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-reports')
      const whole=`${use}- Project: reports-api\n${named}- Tiers with a saved crew: heavy, standard, light\n\n${crewBlock}\n\nTask:\n`
      await expect(prompt).toHaveValue(whole)
      await page.mouse.move(0,0);await page.screenshot({path:`${shots}/bring-${width}-${theme}.png`})
      const button=dialog.getByRole('button',{name:'Copy the prompt',exact:true})
      await button.click()
      const done=dialog.getByText(copiedLine,{exact:true})
      await expect(done).toBeVisible()
      await expect(done).toHaveAttribute('role','status')
      await expect(dialog.getByRole('button',{name:'Copy again',exact:true})).toBeFocused()
      await expect(dialog.getByText('Waiting for your agent’s work order. You can close this and come back: reet remembers where you were in this browser.',{exact:true})).toBeVisible()
      const copiedText=await page.evaluate(()=>navigator.clipboard.readText())
      expect(copiedText).toBe(whole)
      expect(f.box.options).toEqual(['p-reports'])
      if(width===1440)await writeFile(`${crewShots}/copied-prompt.txt`,copiedText)
      // The whole prompt is open here, with an address too long for a phone's row.
      expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      await page.mouse.move(0,0);await page.screenshot({path:`${shots}/copied-${width}-${theme}.png`})
      // Another project is another prompt, and the copy is said to be out of date.
      await dialog.getByRole('combobox',{name:'Project',exact:true}).selectOption('')
      await expect(dialog.getByText('! The prompt has changed since you copied it. Copy it again.',{exact:true})).toBeVisible()
      await dialog.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-reports')
      await expect(done).toBeVisible()
      // What is not a work order is never offered to Gaffer from here.
      const box=dialog.getByRole('textbox',{name:'Paste the work order your agent writes',exact:true})
      await box.fill('Here is your plan: add a CSV export.')
      await expect(dialog.getByText('This does not look like a work order. One starts with a --- line, then a line that begins reet: work-order/. Paste the whole code block your agent gave you.',{exact:true})).toBeVisible()
      await expect(dialog.getByRole('button',{name:'Read the work order',exact:true})).toBeDisabled()
      await expect(dialog.getByRole('button',{name:'Ask Gaffer for a plan',exact:true})).toHaveCount(0)
      await expect(done).toBeVisible()
      // Closed and opened again, the dialog is where the person left it: this way, this project, waiting.
      await dialog.getByRole('button',{name:width===390?'← Back':'Cancel',exact:true}).click()
      await page.getByRole('button',{name:'New Factory outcome',exact:true}).first().click()
      await expect(dialog.getByRole('radio',{name:'Bring a plan from your agent',exact:true})).toBeChecked()
      await expect(dialog.getByRole('combobox',{name:'Project',exact:true})).toHaveValue('p-reports')
      await expect(dialog.getByText('You copied this prompt earlier. Paste the work order below, or copy the prompt again.',{exact:true})).toBeVisible()
      await box.fill(example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await expect(dialog.getByRole('button',{name:'Edit the plan',exact:true})).toBeVisible()
      // Read, it is no longer waited for.
      expect(await page.evaluate(()=>localStorage.getItem('reet.factory.bring'))).toBe(null)
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - copy prompt for an outside agent')
  // The task the person types is added after the prompt's Task line as they type, goes with the copy, and leaves the
  // prompt as it was when the field is empty or only spaces.
  {
    const {w,page,dialog}=await open(1440,'light')
    try{
      await w.context.grantPermissions(['clipboard-read','clipboard-write'],{origin:new URL(base).origin})
      await bringWay(dialog)
      const task=dialog.getByRole('textbox',{name:'Your task',exact:true})
      await dialog.getByText('Inspect full prompt').click()
      const prompt=dialog.getByRole('textbox',{name:'Prompt for your agent',exact:true})
      await dialog.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-reports')
      const whole=`${use}- Project: reports-api\n${named}- Tiers with a saved crew: heavy, standard, light\n\n${crewBlock}\n\nTask:\n`
      await expect(prompt).toHaveValue(whole)
      await task.fill('Add a CSV export to the reports page.')
      await expect(prompt).toHaveValue(`${whole}Add a CSV export to the reports page.`)
      await dialog.getByRole('button',{name:'Copy the prompt',exact:true}).click()
      await expect(dialog.getByText('✓ Copied, with your task. Paste it to your agent, then paste the work order it writes below.',{exact:true})).toBeVisible()
      expect(await page.evaluate(()=>navigator.clipboard.readText())).toBe(`${whole}Add a CSV export to the reports page.`)
      await task.fill('   ')
      await expect(prompt).toHaveValue(whole)
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - the task is added to the prompt as it is typed, and copied with it')
  // An outcome described for Gaffer becomes the outside agent's task when the way changes, and comes back, never typed twice.
  {
    const {w,dialog}=await open(1440,'light')
    try{
      await dialog.getByRole('textbox',{name:'Outcome',exact:true}).fill('Add a CSV export to the reports page.')
      await bringWay(dialog)
      await expect(dialog.getByRole('textbox',{name:'Your task',exact:true})).toHaveValue('Add a CSV export to the reports page.')
      await expect(dialog.getByRole('textbox',{name:'Paste the work order your agent writes',exact:true})).toHaveValue('')
      await expect(dialog.getByText(/This does not look like a work order/)).toHaveCount(0)
      await dialog.getByRole('radio',{name:'Describe it to Gaffer',exact:true}).check()
      await expect(dialog.getByRole('textbox',{name:'Outcome',exact:true})).toHaveValue('Add a CSV export to the reports page.')
      // Edited and moved again, the outside agent gets the edit, and the work order box stays empty.
      await dialog.getByRole('textbox',{name:'Outcome',exact:true}).fill('Add a PDF export to the reports page.')
      await bringWay(dialog)
      await expect(dialog.getByRole('textbox',{name:'Your task',exact:true})).toHaveValue('Add a PDF export to the reports page.')
      await expect(dialog.getByRole('textbox',{name:'Paste the work order your agent writes',exact:true})).toHaveValue('')
      await expect(dialog.getByText(/This does not look like a work order/)).toHaveCount(0)
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - the outcome carries to the outside agent task and back, again after an edit')
  // The copy starts inside the click, before the crew list has come back, so a browser that copies only during the
  // click takes it; the text it is given holds the crew block once the list arrives.
  {
    let release
    const gate=new Promise(r=>{release=r})
    const f=fixture()
    let asked=0
    f.routes['/api/v2/gaffer/crew-options']=async()=>{asked++;await gate;return crewOptions}
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:f.machines,routes:f.routes}),page=w.page
    await page.addInitScript(()=>{
      window.__writes=[]
      Object.defineProperty(navigator,'clipboard',{value:{write:items=>{const at={inClick:window.event?.type==='click',text:''};window.__writes.push(at);items[0].getType('text/plain').then(blob=>blob.text()).then(text=>{at.text=text});return Promise.resolve()},writeText:()=>Promise.reject(new Error('writeText was used'))}})
    })
    try{
      await page.goto(base+'/factory')
      await page.getByRole('button',{name:'New Factory outcome',exact:true}).first().click()
      const dialog=page.getByRole('region',{name:'New Factory outcome',exact:true})
      await bringWay(dialog)
      await dialog.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-reports')
      await expect.poll(()=>asked).toBe(1)
      await dialog.getByRole('button',{name:'Copy the prompt',exact:true}).click()
      // Written within the click, while the crew list is still held back.
      expect(await page.evaluate(()=>window.__writes.map(one=>[one.inClick,one.text]))).toEqual([[true,'']])
      release()
      await expect(dialog.getByText(copiedLine,{exact:true})).toBeVisible()
      await expect.poll(()=>page.evaluate(()=>window.__writes[0].text)).toContain(crewBlock)
      expect(asked).toBe(1)
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  // Without ClipboardItem the prompt is copied as before, once it is made.
  {
    const {w,page,dialog}=await open(1440,'light')
    try{
      await w.context.grantPermissions(['clipboard-read','clipboard-write'],{origin:new URL(base).origin})
      await page.evaluate(()=>{delete window.ClipboardItem})
      await bringWay(dialog)
      await dialog.getByRole('combobox',{name:'Project',exact:true}).selectOption('p-reports')
      await dialog.getByRole('button',{name:'Copy the prompt',exact:true}).click()
      await expect(dialog.getByText(copiedLine,{exact:true})).toBeVisible()
      expect(await page.evaluate(()=>navigator.clipboard.readText())).toContain(crewBlock)
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - the copy starts inside the click, and without ClipboardItem it still copies')
  // Where the browser will not copy, the prompt is already there: it is selected to copy by hand, in place.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const f=fixture(),w=await openWorkspace(browser,{width,height:width<500?844:1000,theme,touch:width<1000,terminalMachines:f.machines,routes:f.routes}),page=w.page
    await page.addInitScript(()=>{Object.defineProperty(navigator,'clipboard',{value:{writeText:()=>Promise.reject(new DOMException('Write permission denied.','NotAllowedError'))}});document.execCommand=()=>false})
    try{
      await page.goto(base+'/factory')
      await page.getByRole('button',{name:'New Factory outcome',exact:true}).first().click()
      const dialog=page.getByRole('region',{name:'New Factory outcome',exact:true})
      await bringWay(dialog)
      await dialog.getByText('Inspect full prompt').click()
      const shown=dialog.getByRole('textbox',{name:'Prompt for your agent',exact:true})
      await expect(shown).toHaveValue(`${use}${named}- Tiers with a saved crew: heavy, standard, light\n\nCrew you can suggest: none yet, as no project is chosen. Leave crew out of the work order.\n\nTask:\n`)
      await dialog.getByRole('button',{name:'Copy the prompt',exact:true}).click()
      await expect(dialog.getByText('This browser did not let reet copy it. It is selected above: copy it by hand.',{exact:true})).toBeVisible()
      await expect(shown).toBeFocused()
      expect(await shown.evaluate(box=>box.selectionEnd-box.selectionStart)).toBe((await shown.inputValue()).length)
      await expect(page.getByRole('dialog')).toHaveCount(0)
      await page.mouse.move(0,0);await page.screenshot({path:`${shots}/prompt-fallback-${width}-${theme}.png`})
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - the prompt to copy by hand when the browser will not')

  // The imported plan shows the effective assignment for each stage and part.
  const sheetShots=process.env.REET_SHEET_SHOTS||shots
  await mkdir(sheetShots,{recursive:true})
  for(const [width,theme] of [[390,'light'],[390,'dark'],[768,'light'],[1440,'light'],[1440,'dark']]){
    const {w,page,dialog}=await open(width,theme)
    try{
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const summary=dialog.locator('.order-summary')
      await expect(summary).toHaveText('✓ Read: 1 pipeline, 5 stages, 2 criteria. Nothing starts until you approve.')
      await expect(summary).toBeFocused()
      await expect(dialog.getByRole('heading',{name:'Add CSV export to the reports page',exact:true})).toBeVisible()
      await expect(dialog.getByText('in reports-api on workshop',{exact:true})).toBeVisible()
      const pipes=dialog.getByRole('list',{name:'Pipelines',exact:true})
      await expect(pipes.locator('.sheet-title')).toHaveText('Export endpoint')
      await expect(dialog.locator('.control-mode')).toContainText('External contract')
      const rows=pipes.locator('.assignment .row')
      // The verify stage its criteria add is a row of its own, on the Heavy worker.
      await expect(rows).toHaveCount(7)
      await expect(rows.nth(6)).toContainText('Verify')
      await expect(rows.nth(1)).toContainText('Streaming writer')
      await expect(rows.nth(1)).toContainText('Claude Code')
      await expect(rows.nth(1)).toContainText('opus')
      await expect(rows.nth(1)).toContainText('High')
      await expect(rows.nth(3)).toContainText('Codex')
      const criteria=pipes.locator('details.sheet-criteria')
      await expect(criteria.locator('summary')).toHaveText('2 acceptance criteria')
      await expect(dialog.locator('p.launch')).toContainText('On workshop: 7 of 7 stages ready.')
      await expect(dialog.locator('.sheet-access')).toContainText('12 reviews · 24 hours')
      // What a start may do without asking is open on the sheet, with nothing to unfold first.
      for(const [name,on] of [['Approvals','Ask me'],['When a stage stops','I decide']]) await expect(dialog.getByRole('radiogroup',{name,exact:true}).getByRole('radio',{name:on,exact:true})).toBeChecked()
      await expect(dialog.getByRole('radiogroup',{name:'Merge',exact:true})).toHaveCount(0) // this order has no merge stage
      await expect(dialog.getByText('YOLO, folder trust and merging by itself are yours to choose. A work order cannot turn them on.',{exact:true})).toBeVisible()
      // Nothing of the full review is here: no rows to edit, no crew editor.
      await expect(dialog.getByRole('list',{name:'Planned sessions',exact:true})).toHaveCount(0)
      await expect(dialog.locator('details.crew')).toHaveCount(0)
      // Long reviews scroll with the page. The primary action must be reachable and uncovered.
      const approve=dialog.getByRole('button',{name:'Review 1 pipeline',exact:true})
      await expect(approve).toBeEnabled();await expect(approve).toHaveClass(/primary/)
      expect(await page.evaluate(()=>scrollY)).toBe(0)
      await approve.evaluate(el=>el.scrollIntoView({block:'center'}))
      expect(await approve.evaluate(el=>{
        const r=el.getBoundingClientRect()
        return el.contains(document.elementFromPoint(r.left+r.width/2,r.top+r.height/2))
      })).toBe(true)
      const box=await approve.boundingBox(),height=width<500?844:1000
      expect(box.y+box.height).toBeLessThanOrEqual(height)
      await page.evaluate(()=>document.documentElement.scrollWidth).then(sw=>expect(sw).toBeLessThanOrEqual(width))
      await dialogFits(page)
      if(width<500)await targets(page)
      await page.mouse.move(0,0);await page.screenshot({path:`${sheetShots}/sheet-${width}-${theme}.png`})
      // The criteria open to be read.
      await criteria.locator('summary').click()
      await expect(criteria.getByRole('listitem')).toHaveText(order.sessions[0].criteria)
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - the imported plan shows stage assignments and keeps approval in reach')

  // Confirm launch shows what each stage starts on, as the plan check answered it: a model left blank shows the
  // default the person starred, and a choice the controller answers differently is said before the start.
  for(const [width,theme] of [[390,'light'],[390,'dark'],[1440,'light'],[1440,'dark']]){
    const {f,w,page,dialog}=await open(width,theme)
    try{
      const on=(stage,agent,model,effort,part)=>({stage,...(part?{part}:{}),skills:[],agent,model,effort,backups:[]})
      await page.route('**/api/v2/gaffer/outcomes/check',route=>route.fulfill({json:{pipelines:[{title:'Export endpoint',stages:[
        on('plan','claude','sonnet','high'),on('code','claude','opus','high','Streaming writer'),on('code','claude','opus','high','Endpoint and auth'),
        on('review','codex','gpt-5.3-codex','medium'),on('test','codex','gpt-5.3-codex','medium'),on('pr','codex','gpt-5.3-codex','medium'),on('verify','codex','gpt-5.3-codex','medium')]}],
        limits:{maxReviews:12,hours:24},environment:{project:'reports-api',folder:'/work/reports',inVm:false,yolo:false,trust:false}}}))
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await dialog.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
      await expect(dialog.getByRole('heading',{name:'Confirm launch'})).toBeFocused()
      const rows=dialog.locator('.check-pipeline .assignment')
      await expect(rows).toHaveCount(7)
      await expect(rows.nth(0).locator('.row')).toContainText('sonnet')
      await expect(rows.nth(0).locator('.issue')).toHaveText('Check · Starts on sonnet instead of opus.')
      await expect(rows.nth(3).locator('.row')).toContainText('gpt-5.3-codex (your default)')
      await expect(rows.nth(3).locator('.row')).toContainText('Medium (your default)')
      await expect(rows.nth(1).locator('.issue')).toHaveCount(0)
      expect(f.box.approved).toHaveLength(0)
      await page.evaluate(()=>document.documentElement.scrollWidth).then(sw=>expect(sw).toBeLessThanOrEqual(width))
      await rows.nth(0).scrollIntoViewIfNeeded()
      await page.mouse.move(0,0);await page.screenshot({path:`${sheetShots}/confirm-starts-on-${width}-${theme}.png`})
      await dialog.getByRole('radiogroup',{name:'Approvals',exact:true}).scrollIntoViewIfNeeded()
      await page.screenshot({path:`${sheetShots}/confirm-choices-${width}-${theme}.png`})
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - confirm launch shows what each stage starts on')

  // A check of an earlier plan says nothing about the plan on screen: changed after a check, until the next answer
  // comes, the stages show what was chosen and no substitution.
  {
    const {w,page,dialog}=await open(1440,'light')
    try{
      const on=(stage,agent,model,effort,part)=>({stage,...(part?{part}:{}),skills:[],agent,model,effort,backups:[]})
      let checks=0
      await page.route('**/api/v2/gaffer/outcomes/check',route=>{
        if(++checks>1)return
        return route.fulfill({json:{pipelines:[{title:'Export endpoint',stages:[on('plan','claude','sonnet','high')]}],limits:{maxReviews:12,hours:24},environment:{project:'reports-api',folder:'/work/reports',inVm:false,yolo:false,trust:false}}})
      })
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await dialog.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
      await expect(dialog.getByRole('heading',{name:'Confirm launch'})).toBeFocused()
      const first=dialog.locator('.check-pipeline .assignment').nth(0)
      await expect(first.locator('.issue')).toHaveText('Check · Starts on sonnet instead of opus.')
      // Changed back on the sheet, the plan is checked again, and that answer never comes.
      await dialog.getByRole('button',{name:'Back to pipeline'}).click()
      await dialog.getByRole('button',{name:'Change limits, reports and trust',exact:true}).click()
      await dialog.getByRole('region',{name:'Limits, reports and trust',exact:true}).locator('details.limit-editor > summary').click()
      await dialog.getByRole('spinbutton',{name:'Review budget'}).fill('9')
      await dialog.getByRole('region',{name:'Limits, reports and trust',exact:true}).getByRole('button',{name:'Done',exact:true}).click()
      await expect.poll(()=>checks).toBe(2)
      await dialog.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
      await expect(dialog.getByRole('heading',{name:'Confirm launch'})).toBeFocused()
      await expect(first.locator('.issue')).toHaveCount(0)
      await expect(first.locator('.row')).toContainText('opus')
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - confirm launch ignores a check of an earlier plan')

  // With several pipelines their stages are folded, but never over a stage that starts on something else.
  {
    const {w,page,dialog}=await open(1440,'light')
    try{
      await page.route('**/api/v2/gaffer/work-orders/check',route=>route.fulfill({json:{
        order:{...order,sessions:[...order.sessions,{...order.sessions[0],title:'Export UI'}]},projectId:'p-reports',pathwayId:'',problems:[],notes:[]
      }}))
      const plan=(title,model)=>({title,stages:[{stage:'plan',skills:[],agent:'claude',model,effort:'high',backups:[]}]})
      await page.route('**/api/v2/gaffer/outcomes/check',route=>route.fulfill({json:{pipelines:[plan('Export endpoint','opus'),plan('Export UI','sonnet')],
        limits:{maxReviews:12,hours:24},environment:{project:'reports-api',folder:'/work/reports',inVm:false,yolo:false,trust:false}}}))
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await dialog.getByRole('button',{name:'Review 2 pipelines',exact:true}).click()
      await expect(dialog.getByRole('heading',{name:'Confirm launch'})).toBeFocused()
      const pipes=dialog.locator('.check-pipeline')
      await expect(pipes.nth(1).getByText('Check · Starts on sonnet instead of opus.',{exact:true})).toBeVisible()
      await expect(pipes.nth(0).locator('.assignment').first()).toBeHidden()
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - confirm launch never folds away a stage that starts on something else')

  // A contract can be approved for a named MCP connection only after a dry run.
  {
    const {f,w,page,dialog}=await open(768,'light')
    try{
      await page.route('**/api/v2/mcp',route=>route.fulfill({json:{enabled:true,canWrite:true,factory:{controlFactory:true},connections:[
        {id:8,name:'Reader',scope:'read',enabled:true,controlFactory:false},
        {id:9,name:'Night shift',scope:'write',enabled:true,controlFactory:true}
      ]}}))
      const checked=[]
      await page.route('**/api/v2/gaffer/outcomes/check',route=>{
        const body=route.request().postDataJSON()
        if(body.managerReview)checked.push(body.managerReview)
        return route.fulfill({json:{pipelines:[],reviewRevision:'a'.repeat(64)}})
      })
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const review=dialog.getByRole('button',{name:'Review 1 pipeline',exact:true})
      await review.click()
      await expect(dialog.getByRole('heading',{name:'Confirm launch'})).toBeFocused()
      expect(f.box.approved).toHaveLength(0)
      await page.goBack()
      await expect(review).toBeFocused()
      await page.goBack()
      await dialog.getByRole('button',{name:'Resume pipeline edits'}).click()
      await review.click()
      await dialog.getByRole('button',{name:'Back to pipeline'}).click()
      await expect(review).toBeFocused()
      await review.click()
      const manager=dialog.getByRole('combobox',{name:'Who controls the outcome?'})
      await expect(manager.locator('option')).toHaveCount(2)
      await manager.selectOption({label:'Night shift · MCP #9'})
      const handover=dialog.getByRole('button',{name:'Approve and hand over to Night shift'})
      await expect(handover).toBeEnabled()
      expect(f.box.approved).toHaveLength(0)
      await page.screenshot({path:`${sheetShots}/confirm-mcp.png`})
      await handover.click()
      await expect.poll(()=>f.box.approved.length).toBe(1)
      // The form stays, on what the person still has to do: give the agent its prompt.
      await expect(dialog.getByRole('textbox',{name:'Controller prompt'})).toHaveValue(new RegExp(oid+'.*Do not start another one'))
      await expect(dialog.getByRole('list',{name:'Outcome sessions',exact:true}).getByRole('listitem')).toHaveCount(1)
      expect(new URL(page.url()).search).toBe('?outcome=1')
      expect(checked[0].connection).toBe(9)
      expect(f.box.approved[0].managerReview).toEqual({...checked[0],revision:'a'.repeat(64)})
      expect(f.box.approved[0].requestId).toBe('a'.repeat(32))
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }

  // Identical kinds and part offsets in two pipelines must have distinct selection keys.
  {
    const {f,w,page,dialog}=await open(390,'light')
    try{
      // As long as a name may be: reet passes on up to 100 characters.
      const model='provider/'+ 'long-model-id-'.repeat(6)+'longest'
      await page.emulateMedia({reducedMotion:'reduce'})
      await page.route('**/api/v2/gaffer/work-orders/check',route=>route.fulfill({json:{
        order:{...order,sessions:[...order.sessions,{...order.sessions[0],title:'Export UI'}]},
        projectId:'p-reports',pathwayId:'',problems:[],notes:[]
      }}))
      await page.route('**/api/v2/machines/a1/models?**',route=>route.fulfill({json:{
        tool:new URL(route.request().url()).searchParams.get('tool'),state:'listed',
        models:[{id:'opus',provider:''},{id:model,provider:''}],more:false,fetchedAt:now
      }}))
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await dialog.getByRole('button',{name:'Edit multiple stages'}).press('Enter')
      const panel=dialog.getByRole('group',{name:'Change assignments'})
      await panel.getByRole('button',{name:'Clear',exact:true}).click()
      await panel.getByRole('checkbox',{name:/Export UI.*Streaming writer/}).press('Space')
      await panel.getByLabel('Agent',{exact:true}).selectOption('claude')
      await panel.getByLabel('Model',{exact:true}).selectOption(model)
      await dialogFits(page)
      await panel.getByRole('button',{name:'Apply to 1 stage',exact:true}).click()
      await expect(dialog.locator('.assignment').nth(1)).toContainText('opus')
      // The second pipeline's Streaming writer, after the first pipeline's seven rows (its verify stage included).
      await expect(dialog.locator('.assignment').nth(8)).toContainText(model)
      await dialogFits(page)
      expect(f.box.approved).toHaveLength(0)
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }

  // A model list that is short says why, and a level the chosen model does not take is not kept.
  for(const [answer,why] of [
    [{status:500,json:{error:'no'}},/^reet could not read Claude Code’s models/],
    [{json:{tool:'claude',state:'failed',reason:'signed_out',sentence:'Sign in to Claude Code on this machine to see its models.',models:[],more:false,fetchedAt:0}},/^Sign in to Claude Code/],
    [{json:{tool:'claude',state:'listed',models:[{id:'opus',provider:'',efforts:['high']},{id:'haiku',provider:'',efforts:[]}],more:false,fetchedAt:now}},null],
  ]){
    const {w,page,dialog}=await open(1440,'light')
    try{
      await page.route('**/api/v2/machines/a1/models?**',route=>route.fulfill(answer))
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await dialog.getByRole('button',{name:'Edit multiple stages'}).click()
      const panel=dialog.getByRole('group',{name:'Change assignments'})
      await panel.getByLabel('Agent',{exact:true}).selectOption('claude')
      const model=panel.getByLabel('Model',{exact:true}),effort=panel.getByLabel('Effort',{exact:true})
      if(why){
        await expect(model).toHaveAccessibleDescription(why)
        continue
      }
      await model.selectOption('opus')
      await expect(effort.locator('option')).toHaveText(['Agent’s default effort','High'])
      await effort.selectOption('high')
      await model.selectOption('haiku')
      await expect(effort).toHaveValue('')
      await expect(effort).toBeDisabled()
    }finally{await w.context.close()}
  }

  // Preview a tier, including the backups a custom worker displaces. Reset and undo stay local.
  for(const [width,theme] of [[390,'dark'],[768,'light'],[1440,'dark']]){
    const {f,w,page,dialog}=await open(width,theme)
    try{
      await paste(dialog,crewed)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await dialog.getByRole('button',{name:'Edit multiple stages'}).click()
      const panel=dialog.getByRole('group',{name:'Change assignments'})
      await expect(panel.locator('input:checked')).toHaveCount(1)
      await panel.getByRole('button',{name:'Select Heavy'}).click()
      // Plan, both code parts, test and the verify stage the criteria add.
      await expect(panel.locator('.loss')).toHaveCount(5)
      await expect(panel.locator('.loss').first()).toContainText('Codex, then OpenCode')
      await panel.getByLabel('Agent',{exact:true}).selectOption('claude')
      await panel.getByLabel('Model',{exact:true}).selectOption('claude-model')
      await panel.getByLabel('Effort',{exact:true}).selectOption('medium')
      await dialogFits(page)
      const first=dialog.locator('.assignment').first()
      await expect(first).toContainText('opus')
      await panel.getByRole('button',{name:'Apply to 5 stages'}).click()
      await expect(first).toContainText('claude-model')
      await dialog.getByText('Reset pipelines',{exact:true}).click()
      await dialog.getByRole('button',{name:'Restore original pipelines'}).click()
      await expect(first).toContainText('opus')
      await dialog.getByRole('button',{name:'Undo',exact:true}).click()
      await expect(first).toContainText('claude-model')
      expect(f.box.approved).toHaveLength(0)
      await dialog.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
      await expect(dialog.getByRole('button',{name:'Edit multiple stages'})).toHaveCount(0)
      await dialog.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length).toBe(1)
      const stages=stagesOf(f.box.approved[0])
      expect(stages.filter(s=>s.tier==='heavy').map(s=>[s.model,s.effort,!!s.backup])).toEqual(Array(5).fill(['claude-model','medium',false]))
      expect(stages[3].tool).toBe('codex')
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }

  // The inline editor changes a single part, without starting work or replacing its sibling.
  {
    const {f,w,page,dialog}=await open(390,'light')
    try{
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const part=dialog.locator('.assignment').nth(1)
      await part.locator('.row').click()
      await part.getByRole('radio',{name:'Custom agent'}).check()
      await part.getByRole('combobox',{name:'Code part 1 agent in pipeline 1'}).selectOption('codex')
      await expect(part.locator('.row')).toContainText('Codex')
      await expect(dialog.locator('.assignment').nth(2)).toContainText('Claude Code')
      await dialogFits(page)
      expect(f.box.approved).toHaveLength(0)
      await dialog.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
      await dialog.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length).toBe(1)
      const stages=stagesOf(f.box.approved[0])
      expect(stages[1].tool).toBe('codex')
      expect(stages[2].tool).toBe('claude')
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }

  // The sheet and the full review send the same request for the same order: one code path builds it.
  {
    const bodies=[]
    for(const edit of [false,true]){
      const {f,w,dialog}=await open(1440,'light')
      try{
        await paste(dialog,example)
        if(edit)await readFull(dialog);else await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
        await expect(dialog.getByRole('list',{name:'Planned sessions',exact:true})).toHaveCount(edit?1:0)
        await dialog.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
        await dialog.getByRole('button',{name:/^Approve and start/}).click()
        await expect.poll(()=>f.box.approved.length).toBe(1)
        const {requestId:_,...body}=f.box.approved[0];bodies.push(body)
        expect(w.errors).toEqual([])
      }finally{await w.context.close()}
    }
    expect(bodies[0]).toEqual(bodies[1])
    // A machine that can run microVMs says so for a plain outcome, and says nothing about them once the outcome adds to one.
    {
      const vm=[{...everyAgent[0],capabilities:{...everyAgent[0].capabilities,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,signIns:['GH_TOKEN']}}}]
      const {w,page,dialog:first}=await open(1440,'light',{withOutcome:true,machines:vm})
      try{
        const sentence=page.getByText("A pipeline's reet microVM clones its project from GitHub, and this project has no GitHub remote.",{exact:true})
        await first.getByRole('combobox',{name:'Project',exact:true}).selectOption({label:'billing · workshop'})
        await first.locator('details.advanced > summary').click()
        await expect(sentence).toBeVisible()
        await paste(first,continuing)
        await first.getByRole('button',{name:'Read the work order',exact:true}).click()
        const dialog=page.getByRole('region',{name:'Add to an outcome',exact:true})
        await expect(dialog.getByRole('heading',{name:'Add to “Add CSV export to the reports page”',exact:true})).toBeVisible()
        await expect(dialog.getByText(/microVM/)).toHaveCount(0)
        await expect(dialog.getByRole('radiogroup',{name:'Runs',exact:true})).toHaveCount(0)
      }finally{await w.context.close()}
    }
    // A project that keeps its agents to microVMs: the order's review says that they are used, and approves for them. On a
    // machine that cannot run one, a new outcome is held with the reason, and a word to work already running is not.
    {
      const vm=[{...everyAgent[0],capabilities:{...everyAgent[0].capabilities,vmMake:true,vmEnd:true,vmHost:{maxVMs:2,cpus:2,memoryMiB:4096,diskGiB:20,signIns:['GH_TOKEN']}}}]
      const {f,w,dialog}=await open(1440,'light',{isolation:'vm',machines:vm})
      try{
        await paste(dialog,example)
        await readFull(dialog)
        const runs=dialog.getByRole('radiogroup',{name:'Runs',exact:true})
        await expect(runs.getByRole('radio',{name:'In a reet microVM',exact:true})).toBeChecked()
        await expect(runs.getByRole('radio',{name:'On the machine',exact:true})).toHaveCount(0)
        await dialog.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
        await dialog.getByRole('button',{name:/^Approve and start/}).click()
        await expect.poll(()=>f.box.approved.length).toBe(1)
        expect(f.box.approved[0]).toMatchObject({eachInVm:true})
      }finally{await w.context.close()}
      const off=await open(1440,'light',{isolation:'vm'})
      try{
        await paste(off.dialog,example)
        await readFull(off.dialog)
        await expect(off.dialog.getByText(/reports-api only lets agents work in a microVM\. workshop cannot run a reet microVM from here/).first()).toBeVisible()
        await expect(off.dialog.getByRole('button',{name:'Review 1 pipeline',exact:true})).toBeDisabled()
      }finally{await off.w.context.close()}
      const tell=await open(1440,'light',{isolation:'vm',withOutcome:true,two:true})
      try{
        await paste(tell.dialog,steerText)
        await tell.dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
        await expect(tell.page.getByRole('button',{name:'Approve 2 actions',exact:true})).toBeEnabled()
      }finally{await tell.w.context.close()}
    }
    const added=[]
    for(const edit of [false,true]){
      const {f,w,page,dialog:first}=await open(1440,'light',{withOutcome:true})
      try{
        await paste(first,continuing)
        await first.getByRole('button',{name:'Read the work order',exact:true}).click()
        const dialog=page.getByRole('region',{name:'Add to an outcome',exact:true})
        await expect(dialog.getByRole('heading',{name:'Add to “Add CSV export to the reports page”',exact:true})).toBeVisible()
        if(edit)await dialog.getByRole('button',{name:'Edit the plan',exact:true}).click()
        await dialog.getByRole('button',{name:'Approve and add',exact:true}).click()
        await expect.poll(()=>f.box.added.length).toBe(1)
        added.push(f.box.added[0])
        expect(w.errors).toEqual([])
      }finally{await w.context.close()}
    }
    expect(added[0]).toEqual(added[1])
  }
  console.log('ok - the sheet and the full review send the same request')

  // A work order from an outside agent starts with the choices a Gaffer plan starts with: YOLO (after its confirmation),
  // who decides, limits, reporting and merging are all on the sheet, and what is chosen there is what is sent.
  {
    const {f,w,page,dialog}=await open(1440,'light',{crew:{...savedCrew,gafferDecides:true}})
    try{
      await paste(dialog,merging)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const approvals=dialog.getByRole('radiogroup',{name:'Approvals',exact:true})
      await expect(approvals.getByRole('radio',{name:'Ask me',exact:true})).toBeChecked()
      await approvals.getByRole('radio',{name:'YOLO',exact:true}).click()
      const confirm=page.getByRole('alertdialog',{name:'Turn on YOLO for this launch?',exact:true})
      await confirm.getByRole('button',{name:'Turn on YOLO',exact:true}).click()
      await expect(approvals.getByRole('radio',{name:'YOLO',exact:true})).toBeChecked()
      // Decisions and the merge are open beside approvals. Limits, reports and trust open inline. Escape closes the section, not the plan.
      const drawer=dialog.getByRole('region',{name:'Limits, reports and trust',exact:true})
      // A saved “Gaffer decides” shows as chosen without opening anything.
      await expect(dialog.getByRole('radiogroup',{name:'When a stage stops',exact:true}).getByRole('radio',{name:'Gaffer decides',exact:true})).toBeChecked()
      const merge=dialog.getByRole('radiogroup',{name:'Merge',exact:true})
      // YOLO brought the merge with it: the run goes to merged unless that is changed here.
      await expect(merge.getByRole('radio',{name:'By itself when green',exact:true})).toBeChecked()
      await dialog.getByRole('button',{name:'Change limits, reports and trust',exact:true}).click()
      await page.keyboard.press('Escape')
      await expect(drawer).toBeHidden()
      await expect(approvals).toBeVisible()
      await expect(dialog.locator('.sheet-access')).toHaveText(/^12 reviews · 24 hours/)
      await dialog.getByRole('button',{name:'Change limits, reports and trust',exact:true}).click()
      // A limit out of range holds Approve and says where to fix it; a good one is sent.
      const approve=dialog.getByRole('button',{name:'Review 1 pipeline',exact:true})
      await drawer.locator('details.limit-editor > summary').click()
      const reviews=dialog.getByRole('spinbutton',{name:'Review budget',exact:true})
      await reviews.fill('0')
      await expect(approve).toBeDisabled()
      await expect(dialog.getByText('Choose a whole number of reviews from 1 to 48 and hours from 1 to 168, under Access above.',{exact:true})).toBeVisible()
      await expect(dialog.getByRole('button',{name:'Edit the plan',exact:true})).not.toHaveClass(/primary/)
      await reviews.fill('7')
      await drawer.getByRole('button',{name:'Done',exact:true}).click()
      await expect(approve).toBeEnabled()
      await approve.click()
      // Confirm launch shows the same choices open, and one changed there is changed on the page before too.
      const decides=dialog.getByRole('radiogroup',{name:'When a stage stops',exact:true})
      await expect(dialog.getByRole('heading',{name:'Confirm launch'})).toBeFocused()
      await expect(approvals.getByRole('radio',{name:'YOLO',exact:true})).toBeChecked()
      await expect(decides.getByRole('radio',{name:'Gaffer decides',exact:true})).toBeChecked()
      await expect(merge.getByRole('radio',{name:'By itself when green',exact:true})).toBeChecked()
      await decides.getByRole('radio',{name:'I decide',exact:true}).check()
      await merge.getByRole('radio',{name:'Wait for me',exact:true}).check()
      await expect(dialog.locator('.control-mode')).toContainText('You decide when a stage stops.')
      await dialog.getByRole('button',{name:'Back to pipeline',exact:true}).click()
      await expect(decides.getByRole('radio',{name:'I decide',exact:true})).toBeChecked()
      await expect(merge.getByRole('radio',{name:'Wait for me',exact:true})).toBeChecked()
      await approve.click()
      await decides.getByRole('radio',{name:'Gaffer decides',exact:true}).check()
      await merge.getByRole('radio',{name:'By itself when green',exact:true}).check()
      await dialog.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length).toBe(1)
      expect(f.box.approved[0]).toMatchObject({yolo:true,automation:true,trust:false,autoMerge:true,yoloMerge:true,maxReviews:7})
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - YOLO and the other launch choices are on the sheet')

  // The sheet steps aside for the full review by itself, with one line saying why, when the plan needs a choice it does
  // not offer or what it would say could not be read. (A stage that cannot start is the noCodex case above.)
  const antigravity=[machine([agent('claude'),agent('codex'),agent('opencode'),agent('antigravity')])]
  for(const [over,why] of [
    [{crewFails:true},'! Your saved Factory crew could not be read, so the full plan is open. Check who does each stage before you approve.'],
    [{machines:antigravity,crew:{...savedCrew,light:{tool:'antigravity',model:''}}},'! Google Antigravity starts only in a folder you trust, so the full plan is open for you to decide.'],
    [{accountsFail:true},'! What workshop can run could not all be read, so the full plan is open. Check Launch readiness before you approve.'],
  ]){
    const {w,page,dialog}=await open(390,'dark',over)
    try{
      await paste(dialog,example)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const aside=dialog.locator('p.aside')
      await expect(aside).toHaveText(why)
      await expect(aside).toBeFocused()
      await expect(dialog.getByRole('list',{name:'Planned sessions',exact:true})).toBeVisible()
      await expect(dialog.getByRole('button',{name:'Edit the plan',exact:true})).toHaveCount(0)
      if(over.crewFails)await page.screenshot({path:`${sheetShots}/aside-390-dark.png`})
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - the sheet steps aside, saying why')
  // What an after: line asks for is on the sheet, in the person's hands, at Confirm, and in what is sent.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const {f,w,page,dialog}=await open(width,theme)
    try{
      await paste(dialog,example+'\n## Pipeline: Export docs\n\nafter: Export endpoint\n\nWrite the docs.\n')
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const starts=dialog.getByRole('combobox',{name:'When pipeline 2 starts',exact:true})
      await expect(starts.locator('option:checked')).toHaveText('After “Export endpoint”')
      if(width<500)await targets(page)
      await dialogFits(page)
      await page.screenshot({path:`${sheetShots}/after-${width}-${theme}.png`})
      await dialog.getByRole('button',{name:'Review 2 pipelines',exact:true}).click()
      await expect(dialog.getByText('Starts after “Export endpoint” is done.',{exact:true})).toBeVisible()
      await dialog.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length).toBe(1)
      expect(f.box.approved[0].sessions.map(one=>one.after??'')).toEqual(['','Export endpoint'])
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  // The plan check of pipelines added to an outcome in microVMs is of that outcome's place, not the machine's own agents.
  {
    const {f,w,page,dialog}=await open(1440,'light',{machines:noCodex,crew:{...savedCrew,heavy:{tool:'codex'}}})
    try{
      const checked=[],{crew:_,...uncrewed}=order
      f.routes['/api/v2/gaffer/work-orders/check']={order:{...uncrewed,objective:'',project:undefined,continues:oid,pathway:'Careful review'},problems:[],projectId:'',pathwayId:'pw1',notes:[]}
      f.routes[`/api/v2/gaffer/outcomes/${oid}`]={...running,eachInVm:true}
      await page.route('**/api/v2/gaffer/outcomes/check',route=>{checked.push(route.request().postDataJSON());return route.fulfill({json:{pipelines:[]}})})
      await paste(dialog,continuing)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await expect.poll(()=>checked.length).toBeGreaterThan(0)
      expect(checked.every(body=>body.eachInVm===true)).toBe(true)
      // Nor does an agent only the machine lacks hold the add.
      const form=page.getByRole('region',{name:'Add to an outcome',exact:true})
      await expect(form.locator('.assignment').last()).toContainText('Check · Codex is not on workshop itself, and reet has not checked the microVM.')
      await form.getByRole('button',{name:'Approve and add',exact:true}).click()
      await expect.poll(()=>f.box.added.length).toBe(1)
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  // Adding, it may wait for a pipeline that is running. The plan check knows none of those, so it is not told; the add is.
  {
    const {f,w,page,dialog}=await open(1440,'light')
    try{
      const checked=[]
      await page.route('**/api/v2/gaffer/outcomes/check',route=>{checked.push(route.request().postDataJSON());return route.fulfill({json:{pipelines:[]}})})
      // One that went between the check and the dialog's own read of the outcome is refused, not started at once.
      await paste(dialog,continuing.replace('stages: ','after: Gone\nstages: '))
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await expect(dialog.getByText('“Export endpoint” starts after “Gone”, which is no longer in this outcome. Correct its after: line, or remove it.')).toBeVisible()
      await paste(dialog,continuing.replace('stages: ','after: Export API\nstages: '))
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const form=page.getByRole('region',{name:'Add to an outcome',exact:true})
      await expect(form.getByRole('combobox',{name:'When pipeline 1 starts',exact:true}).locator('option:checked')).toHaveText('After “Export API”')
      await expect.poll(()=>checked.length).toBeGreaterThan(0)
      expect(checked.flatMap(body=>body.sessions).filter(one=>'after' in one)).toEqual([])
      await form.getByRole('button',{name:'Approve and add',exact:true}).click()
      await expect.poll(()=>f.box.added.length).toBe(1)
      expect(f.box.added[0].sessions[0].after).toBe('Export API')
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - what a pipeline starts after is on the sheet and sent')
  // A pathway the work order names is on the sheet by name, with its stages.
  {
    const {f,w,dialog}=await open(1440,'light')
    try{
      await paste(dialog,example.replace('crew: heavy=claude/opus/high, standard=codex\n','pathway: Careful review\n'))
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await expect(dialog.locator('.order-summary')).toHaveText('✓ Read: 1 pipeline on “Careful review”, 2 criteria. Nothing starts until you approve.')
      await expect(dialog.getByRole('list',{name:'Stages of Careful review',exact:true})).toHaveText(/Code.*Review/)
      await dialog.getByRole('button',{name:'Edit multiple stages'}).click()
      const panel=dialog.getByRole('group',{name:'Change assignments'})
      await panel.getByRole('checkbox').last().check()
      await panel.getByLabel('Agent',{exact:true}).selectOption('claude')
      await expect(dialog.getByRole('button',{name:'Review 1 pipeline',exact:true})).toBeDisabled()
      await panel.getByRole('button',{name:'Apply to 2 stages'}).click()
      await expect(dialog.locator('.assignment')).toHaveText([/Claude Code/,/Claude Code/,/Verify/]) // its criteria add the third, which is not the pathway's to assign
      await dialog.getByRole('button',{name:'Undo',exact:true}).click()
      await dialog.locator('.assignment').last().getByRole('button').click()
      await expect(dialog.getByText('Your criteria add this stage. It runs on your saved crew for its tier, or on this outcome’s agent where none is saved.',{exact:true})).toBeVisible()
      await dialog.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
      await dialog.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>f.box.approved.length).toBe(1)
      expect(f.box.approved[0].pathway).toBe('pw1')
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - a pathway is named on the sheet')

  // STEERING. A follow-up's Tell and Send back are rows with their own ticks; Approve applies the ticked ones, send backs
  // first, then tells, then the new pipelines, each with the stage in hand it was read at.
  const openSteer=async(width,theme,text)=>{
    const o=await open(width,theme,{withOutcome:true,two:true})
    await paste(o.dialog,text)
    await o.dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
    return {...o,dialog:o.page.getByRole('region',{name:'Add to an outcome',exact:true})}
  }
  for(const [width,theme] of [[390,'dark'],[1440,'light']]){
    const {f,w,page,dialog}=await openSteer(width,theme,steerText)
    try{
      await expect(dialog.locator('.order-summary')).toHaveText('✓ Read: 2 actions. Nothing starts until you approve.')
      await expect(dialog.getByRole('list',{name:'Pipelines',exact:true})).toHaveCount(0)
      const back=dialog.getByRole('checkbox',{name:'Send code of “Export API” back · at code now',exact:true})
      const tell=dialog.getByRole('checkbox',{name:'Tell “Export UI” · at review now',exact:true})
      await expect(back).toBeChecked();await expect(tell).toBeChecked()
      await expect(tell).toHaveAccessibleDescription(steering[1].text)
      if(width<500)expect((await dialog.locator('.steering label').first().boundingBox()).height).toBeGreaterThanOrEqual(44)
      const approve=dialog.getByRole('button',{name:'Approve 2 actions',exact:true})
      await page.evaluate(()=>document.documentElement.scrollWidth).then(sw=>expect(sw).toBeLessThanOrEqual(width))
      await dialogFits(page)
      await page.mouse.move(0,0);await page.screenshot({path:`${sheetShots}/steering-${width}-${theme}.png`})
      // Unticking an action means it is not sent.
      await tell.uncheck()
      await expect(dialog.getByRole('button',{name:'Approve 1 action',exact:true})).toBeVisible()
      await back.uncheck()
      await expect(dialog.getByRole('button',{name:'Approve 0 actions',exact:true})).toBeDisabled()
      await back.check()
      await dialog.getByRole('button',{name:'Approve 1 action',exact:true}).click()
      await expect.poll(()=>f.box.calls.length).toBe(1)
      expect(f.box.calls[0]).toEqual({kind:'back',key:'a',body:{stage:'code',reason:steering[0].text,confirmed:true,stageInHand:'code',stageIndex:0}})
      const result=dialog.locator('section.applied')
      await expect(result).toHaveAttribute('role','status')
      await expect(result).toBeFocused()
      await expect(result.getByRole('listitem')).toHaveText(['✓Send code of “Export API” back Done. The controller is starting the code stage again, with your reason.'])
      void approve
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  // A merge read as held is sent back as held, so the server refuses it once the merge has started.
  {
    const {f,w,dialog}=await openSteer(1440,'light',heldText)
    try{
      await dialog.getByRole('checkbox',{name:'Tell “Export UI” · at review now',exact:true}).uncheck()
      await dialog.getByRole('button',{name:'Approve 1 action',exact:true}).click()
      await expect.poll(()=>f.box.calls.length).toBe(1)
      expect(f.box.calls[0]).toEqual({kind:'back',key:'a',body:{stage:'code',reason:heldSteering[0].text,confirmed:true,stageInHand:'merge',stageIndex:1,heldMerge:true}})
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - steering rows, each with its own tick; an unticked one is not sent')
  // Review Focus 1: a pipeline moves on between reading and Approve. Its action is not done, with the server's sentence;
  // the others are done, in order, and the pipelines are still added.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const {f,w,page,dialog}=await openSteer(width,theme,steerWithPipeline)
    try{
      const moved='That pipeline has moved on since the work order was read: it was at the review stage and is now at the test stage. Nothing was told.'
      f.box.refuse['b/tell']=moved
      await expect(dialog.locator('.order-summary')).toHaveText('✓ Read: 1 pipeline, 5 stages, 2 criteria and 2 actions. Nothing starts until you approve.')
      await dialog.getByRole('button',{name:'Approve 2 actions and add',exact:true}).click()
      await expect.poll(()=>f.box.calls.length).toBe(3)
      expect(f.box.calls.map(c=>[c.kind,c.key??''])).toEqual([['back','a'],['tell','b'],['add','']])
      const tellBody=f.box.calls[1].body
      expect(tellBody.text).toBe(steering[1].text);expect(tellBody.stageInHand).toBe('review');expect(tellBody.stageIndex).toBe(1);expect(tellBody.requestId).toMatch(/^[0-9a-f]{32}$/)
      // The add goes to the outcome as it stands after the send back and the tell.
      expect(f.box.calls[2].body.revision).toBe(f.box.revision+2)
      const result=dialog.locator('section.applied')
      await expect(result).toBeFocused()
      await expect(result.getByRole('heading')).toHaveText('2 of 3 done')
      await expect(result.getByRole('listitem')).toHaveText([
        '✓Send code of “Export API” back Done. The controller is starting the code stage again, with your reason.',
        `!Tell “Export UI” Not done. ${moved}`,
        '✓Add “Export endpoint” Done. The controller is starting it.'])
      await expect(result).toContainText('What was not done is unchanged.')
      await page.mouse.move(0,0);await page.screenshot({path:`${sheetShots}/result-${width}-${theme}.png`})
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - a pipeline that moved on is not told, and the rest is done')
  // Review Focus 2: two pipelines with one title is a problem on its line, and nothing opens.
  {
    const {f,w,dialog}=await open(1440,'light',{withOutcome:true,two:true})
    try{
      await paste(dialog,steerText+'\n#### ambiguous\n')
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await expect(dialog.getByRole('list',{name:'Problems in the work order',exact:true})).toHaveText('Line 10: This outcome has 2 pipelines called “Export UI”, so which one is meant cannot be told. Do this one on the Factory page.')
      await expect(dialog.getByRole('checkbox')).toHaveCount(0)
      expect(f.box.calls).toEqual([])
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - an ambiguous title is a problem with its line')
  // A tell lost on the network may have arrived: it is not said to be not done.
  {
    const {f,w,page,dialog}=await openSteer(1440,'light',steerText)
    try{
      await page.route(`**/api/v2/gaffer/outcomes/${oid}/sessions/b/tell`,route=>route.abort('failed'))
      await dialog.getByRole('button',{name:'Approve 2 actions',exact:true}).click()
      const result=dialog.locator('section.applied')
      await expect(result).toBeFocused()
      await expect(result.getByRole('listitem').nth(1)).toHaveText(/^!Tell “Export UI” Not known\. .+ It may have arrived\. Look at the pipeline on the Factory page before you try again\.$/)
      await expect(result).toContainText('What is not known may have happened')
      expect(f.box.calls.map(c=>c.kind)).toEqual(['back'])
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - a tell lost on the network may have arrived, and says so')

  // THE OUTCOME ROW. Work with your agent: Copy for your agent and Paste a work order side by side. Paste opens the dialog
  // for this outcome, the box focused; a work order with no continues: line adds to it.
  for(const [width,theme] of [[390,'dark'],[1440,'light'],[390,'light'],[1440,'dark']]){
    const f=fixture({withOutcome:true}),w=await openWorkspace(browser,{width,height:width<500?844:1000,theme,touch:width<1000,terminalMachines:f.machines,routes:f.routes}),page=w.page
    try{
      // On one of the phones the pipeline is opened from the list, on a page that has another before it.
      const listed=width<500&&theme==='light'
      if(listed){
        await page.goto(base+'/notifications');await page.goto(base+'/factory')
        await page.getByRole('button',{name:/^Working/}).click();await page.getByRole('button',{name:/^Details and other actions for/}).first().click()
      } else await page.goto(`${base}/factory?pipeline=${oid}.a`)
      const row=page.getByRole('group',{name:'Work with your agent',exact:true})
      const copy=row.getByRole('button',{name:'Copy for your agent',exact:true}),pasteIt=row.getByRole('button',{name:'Paste a work order',exact:true})
      await expect(copy).toBeVisible();await expect(pasteIt).toBeVisible()
      for(const b of [copy,pasteIt]){const r=await b.boundingBox();expect(r.x).toBeGreaterThanOrEqual(0);expect(r.x+r.width).toBeLessThanOrEqual(width);if(width<500)expect(r.height).toBeGreaterThanOrEqual(44)}
      expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      await row.evaluate(el=>el.scrollIntoView({block:'center'}));await page.mouse.move(0,0);await page.screenshot({path:`${sheetShots}/row-${width}-${theme}.png`})
      // The menu keeps its item, and on a phone the whole menu is still on the screen.
      await page.getByRole('button',{name:'More for this outcome',exact:true}).click()
      await expect(page.locator('.menu').getByRole('button',{name:'Copy for your agent',exact:true})).toBeVisible()
      if(width<500)expect(await page.locator('.menu ul button').evaluateAll(l=>l.every(b=>{const r=b.getBoundingClientRect();return r.left>=0&&r.right<=390&&r.top>=0&&r.bottom<=844}))).toBe(true)
      await page.keyboard.press('Escape')
      await pasteIt.click()
      const dialog=page.getByRole('dialog',{name:'Add to an outcome',exact:true})
      const box=dialog.getByRole('textbox',{name:'Work order',exact:true})
      await expect(box).toBeFocused()
      await box.fill(example+'\n## Pipeline: Export docs\n\nSay in the docs how to export.\n')
      await expect(dialog.getByText('This work order will add to “Add CSV export to the reports page”.',{exact:true})).toBeVisible()
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await expect(dialog.getByRole('heading',{name:'Add to “Add CSV export to the reports page”',exact:true})).toBeVisible()
      // Sent as a continuation of this outcome, line for line, its crew left out and said so.
      expect(f.box.checks.at(-1).split('\n').slice(0,6)).toEqual(['---','reet: work-order/1',`continues: ${oid}`,'project: reports-api','','---'])
      await expect(dialog.getByRole('list',{name:'Notes on the work order',exact:true})).toContainText('The work order’s crew: line is left out.')
      if(theme==='light'){
        await dialog.getByRole('button',{name:'Approve and add',exact:true}).click()
        await expect.poll(()=>f.box.added.length).toBe(1)
        // The page opens on the first of the two.
        await startedOn(page,'Export endpoint',`${oid}.b`)
        if(listed){
          await page.getByRole('button',{name:'‹ Factory',exact:true}).click()
          await expect.poll(()=>new URL(page.url()).search).toBe('')
        }
        await expect(page.locator(`#pipeline-${oid}-b`)).toBeInViewport()
        // The list is the page's first entry, so one press of Back leaves it.
        if(listed){await page.goBack();await expect.poll(()=>new URL(page.url()).pathname).toBe('/notifications')}
      }
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - the outcome’s Work with your agent row, and pasting a work order on it')
  // With a ticked action the dialog stays, on what was done line by line, whether or not pipelines are added too. Its button
  // brings the focus back to Paste a work order.
  for(const [text,approve] of [[steerText,'Approve 2 actions'],[steerWithPipeline,'Approve 2 actions and add']]){
    const f=fixture({withOutcome:true,two:true}),w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:f.machines,routes:f.routes}),page=w.page
    try{
      await page.goto(`${base}/factory?pipeline=${oid}.a`)
      const pasteIt=page.getByRole('group',{name:'Work with your agent',exact:true}).getByRole('button',{name:'Paste a work order',exact:true})
      await pasteIt.click()
      const dialog=page.getByRole('dialog',{name:'Add to an outcome',exact:true})
      await dialog.getByRole('textbox',{name:'Work order',exact:true}).fill(text)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      await dialog.getByRole('button',{name:approve,exact:true}).click()
      await expect(dialog.locator('section.applied')).toBeFocused()
      // With a pipeline added, the outcome is shown under what was done, with the images that it was started with.
      await expect(dialog.getByRole('list',{name:'Images attached to the outcome',exact:true}).getByRole('listitem')).toHaveText(approve.endsWith('add')?['ledger.png']:[])
      await dialog.getByRole('button',{name:'Back to the Factory',exact:true}).click()
      await expect(dialog).toHaveCount(0);await expect(pasteIt).toBeFocused()
      expect(new URL(page.url()).search).toBe(`?pipeline=${oid}.a`)
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  // One that continues another outcome is refused, naming it.
  {
    const f=fixture({withOutcome:true}),w=await openWorkspace(browser,{width:390,height:844,theme:'light',touch:true,terminalMachines:f.machines,routes:f.routes}),page=w.page
    try{
      await page.goto(`${base}/factory?pipeline=${oid}.a`)
      await page.getByRole('group',{name:'Work with your agent',exact:true}).getByRole('button',{name:'Paste a work order',exact:true}).click()
      const dialog=page.getByRole('dialog',{name:'Add to an outcome',exact:true})
      await dialog.getByRole('textbox',{name:'Work order',exact:true}).fill(continuing.replace(oid,'f'.repeat(32)))
      await expect(dialog.getByText('This work order adds to an outcome that is already running.',{exact:true})).toBeVisible()
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const problems=dialog.getByRole('list',{name:'Problems in the work order',exact:true})
      await expect(problems).toHaveText('Line 3: This work order continues “Tidy the billing page”, not “Add CSV export to the reports page”. Paste it on that outcome, or ask your agent for a work order that continues this one.')
      await expect(problems).toBeFocused()
      expect(f.box.added).toEqual([])
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  // Opened on an outcome, the dialog only adds to that outcome: a work order for another project, one naming a project
  // the person does not have, and one not read as a continuation of it are refused, and nothing opens.
  for(const [text,line,said] of [
    [example.replace('project: reports-api','project: billing'),'Line 4: ','This work order is for “billing”, and this outcome runs in “reports-api”. Paste it into New Factory outcome to start it there, or ask your agent for one for this outcome.'],
    [example.replace('project: reports-api','project: nowhere'),'Line 4: ','This work order is for “nowhere”, and this outcome runs in “reports-api”. Paste it into New Factory outcome to start it there, or ask your agent for one for this outcome.'],
    [example.replace('up to the first ### heading)','up to the first ### heading) read-as-new'),'','This work order was not read as adding to “Add CSV export to the reports page”, so nothing was opened. Ask your agent for a work order that continues this outcome.'],
  ]){
    const f=fixture({withOutcome:true}),w=await openWorkspace(browser,{width:390,height:844,theme:'dark',touch:true,terminalMachines:f.machines,routes:f.routes}),page=w.page
    try{
      await page.goto(`${base}/factory?pipeline=${oid}.a`)
      await page.getByRole('group',{name:'Work with your agent',exact:true}).getByRole('button',{name:'Paste a work order',exact:true}).click()
      const dialog=page.getByRole('dialog',{name:'Add to an outcome',exact:true})
      await dialog.getByRole('textbox',{name:'Work order',exact:true}).fill(text)
      await dialog.getByRole('button',{name:'Read the work order',exact:true}).click()
      const problems=dialog.getByRole('list',{name:'Problems in the work order',exact:true})
      await expect(problems).toHaveText(line+said)
      await expect(problems).toBeFocused()
      await expect(dialog.getByRole('button',{name:/^Approve/})).toHaveCount(0)
      await expect(dialog.getByRole('list',{name:'Pipelines',exact:true})).toHaveCount(0)
      expect(f.box.added).toEqual([]);expect(f.box.approved).toEqual([])
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - pasted on an outcome, another project or a new outcome is refused')
  // A finished outcome offers the copy only; an archived one has no row.
  for(const [over,copy,pasteIt] of [[{sessions:running.sessions.map(p=>({...p,state:'done'}))},1,0],[{archivedAt:now,sessions:running.sessions.map(p=>({...p,state:'done'}))},0,0]]){
    const f=fixture({withOutcome:true})
    f.routes['/api/v2/gaffer/outcomes']=r=>r.method()==='POST'?{}:{outcomes:[{...running,...over}]}
    const w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:f.machines,routes:f.routes}),page=w.page
    try{
      await page.goto(`${base}/factory?pipeline=${oid}.a`)
      await expect(page.getByRole('heading',{name:'Export API',exact:true})).toBeVisible()
      const row=page.getByRole('group',{name:'Work with your agent',exact:true})
      await expect(row.getByRole('button',{name:'Copy for your agent',exact:true})).toHaveCount(copy)
      await expect(row.getByRole('button',{name:'Paste a work order',exact:true})).toHaveCount(pasteIt)
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - another outcome’s work order is refused, and a finished or archived outcome offers no paste')

  // Copy for your agent when the report is slow (its criteria are read live): the copy starts inside the click, the
  // button says it is copying, and the report lands on the clipboard once it is read.
  {
    let release
    const gate=new Promise(r=>{release=r})
    const f=fixture({withOutcome:true}),w=await openWorkspace(browser,{width:1440,height:1000,theme:'light',terminalMachines:f.machines,routes:f.routes}),page=w.page
    await page.route(`**/api/v2/gaffer/outcomes/${oid}/work-report`,async route=>{await gate;return route.fulfill({status:200,contentType:'text/plain; charset=utf-8',body:report})})
    await page.addInitScript(()=>{
      window.__writes=[]
      Object.defineProperty(navigator,'clipboard',{value:{write:items=>{const at={inClick:window.event?.type==='click',text:''};window.__writes.push(at);return items[0].getType('text/plain').then(blob=>blob.text()).then(text=>{at.text=text})},writeText:()=>Promise.reject(new Error('writeText was used'))}})
    })
    try{
      await page.goto(`${base}/factory?pipeline=${oid}.a`)
      const row=page.getByRole('group',{name:'Work with your agent',exact:true})
      await row.getByRole('button',{name:'Copy for your agent',exact:true}).click()
      await expect(row.getByRole('button',{name:'Copying…',exact:true})).toHaveAttribute('aria-busy','true')
      expect(await page.evaluate(()=>window.__writes.map(one=>[one.inClick,one.text]))).toEqual([[true,'']])
      release()
      await expect(page.getByText('Copied the work report for “Add CSV export to the reports page”. Paste it to your agent.',{exact:true})).toBeVisible()
      expect(await page.evaluate(()=>window.__writes[0].text)).toBe(report)
      await expect(row.getByRole('button',{name:'Copy for your agent',exact:true})).toBeVisible()
      expect(w.errors).toEqual([])
    }finally{await w.context.close()}
  }
  console.log('ok - a slow work report is copied from inside the click, and says it is copying')
}finally{await browser.close()}

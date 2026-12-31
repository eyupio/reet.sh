import {chromium,expect} from '@playwright/test'
import {mkdir} from 'node:fs/promises'
import {openWorkspace} from './helpers/workspace.mjs'

// An outcome an agent outside reet controls through MCP: the list says which pipeline is with the agent and which waits
// for the person because the agent went quiet, the detail names the agent and what it did, Take control asks who decides
// from now on, and New Factory outcome offers the prompt that has an agent run an outcome itself.
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173',shots=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-factory-controller'
await mkdir(shots,{recursive:true})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const pid='a'.repeat(32),oid='e'.repeat(32)
function fixture({paused=false,controls=false}={}){
  const now=Date.now()
  const provider={id:pid,revision:1,name:'Workshop Gaffer',kind:'openai_compatible',baseUrl:'https://example.test/v1',model:'gaffer-model',enabled:!paused,isDefault:true,localOnly:false,allowStatus:false,allowSessions:true,allowCode:true,hasKey:true,createdAt:now,updatedAt:now}
  const pins={providerId:pid,providerRevision:1,model:'gaffer-model',contextRevision:1,workerRevision:1},box={automation:[]}
  const goal=(c,s,state,note)=>({...pins,id:c.slice(0,32),conversationId:c,sessionId:s,revision:3,text:'Outcome: x',state,note,maxReviews:12,usedReviews:1,expiresAt:now+20*3600000,createdAt:now-3600000,updatedAt:now-1800000,nextAt:now,lastSeq:4,inputTokens:0,outputTokens:0,usageReported:true})
  const quiet='Night agent has not acted for 30 minutes. Take control, or wake your agent with the controller prompt.',up='Night agent is up: the review stage has new progress.'
  const rows=[
    {goal:goal('c'.repeat(32),'s-a','needs_user',quiet),session:{id:'s-a',agentId:'a1',title:'Export API · code',state:'running'},available:true,attention:true,reason:quiet},
    {goal:goal('b'.repeat(32),'s-b','active',up),session:{id:'s-b',agentId:'a1',title:'Export button · review',state:'running'},available:true,attention:false},
  ]
  const stage=(kind,state,s,c)=>({kind,tool:'opencode',model:'',state,requestId:'r',...(state==='running'?{sessionId:s,conversationId:c}:{}),...(state==='done'?{closedBy:'controller'}:{})})
  const outcome={id:oid,revision:5,objective:'Ship CSV export for billing.',state:'settled',note:'',agentId:'a1',projectId:'p1',projectName:'billing',dir:'/work/billing',tool:'opencode',providerId:pid,maxReviews:12,hours:24,createdAt:now-7200000,updatedAt:now,
    controllerId:7,controllerName:'Night agent',controllerSeenAt:now-34*60000,sessions:[
    {key:'a',title:'Export API',prompt:'p',state:'following',sessionState:'running',note:'The code stage is under way.',sessionId:'s-a',conversationId:'c'.repeat(32),updatedAt:now,stage:0,controllerWait:now-40*60000,controllerNote:'Night agent is up: the code stage has new progress.',stages:[stage('code','running','s-a','c'.repeat(32)),stage('review','pending'),stage('merge','pending')]},
    {key:'b',title:'Export button',prompt:'p',state:'following',sessionState:'running',note:'The review stage is under way.',sessionId:'s-b',conversationId:'b'.repeat(32),updatedAt:now,stage:1,controllerWait:now-60000,controllerNote:up,stages:[stage('code','done'),stage('review','running','s-b','b'.repeat(32)),stage('merge','pending')]}]}
  const event=(id,at,tool,key)=>({id,at,source:'mcp',action:'mcp-factory-control',detail:JSON.stringify({connection:'Night agent',tool,outcome:oid,pipeline:key})})
  const routes={
    '/api/v2/gaffer/providers':{providers:[provider],presets:[],available:true,canUseLocal:true,maxProviders:12},
    '/api/v2/gaffer/outcomes':()=>({outcomes:[outcome]}),
    '/api/v2/gaffer/goals':()=>({goals:rows,readAt:now}),
    [`/api/v2/gaffer/outcomes/${oid}/history`]:{events:[event(3,now-34*60000,'reet_move_pipeline_on','b'),{id:2,at:now-50*60000,source:'gaffer',action:'gaffer-goal-controller',detail:JSON.stringify({outcome:oid,pipeline:'b',stage:'code',reason:'Night agent is up: the code stage has new progress.'})},event(1,now-110*60000,'reet_start_outcome','')]},
    [`/api/v2/gaffer/outcomes/${oid}/automation`]:request=>{const body=request.postDataJSON();box.automation.push(body);outcome.automation=body.on;delete outcome.controllerId;delete outcome.controllerName;for(const p of outcome.sessions){delete p.controllerWait;delete p.controllerNote}rows[0].goal.state='active';rows[0].attention=false;delete rows[0].reason;outcome.revision++;return outcome},
    '/api/v2/mcp':{factory:{approveMerges:false,chooseCrew:false,factoryDecisions:false,controlFactory:controls},enabled:true,browserEnabled:false,browserScope:'read',canWrite:true,endpoint:'/mcp',connections:[{id:7,name:'Night agent',scope:'write',enabled:true,kind:'bearer',createdAt:now,expiresAt:0,lastUsedAt:now,approveMerges:false,chooseCrew:false,factoryDecisions:false,controlFactory:controls}]},
    '/api/v2/gaffer/crew':{crew:{},saved:false,tiers:[],defaults:{}},
    '/api/v2/gaffer/pathways':{pathways:[]},
    '/api/v2/gaffer/crew-options':{agents:[],savedTiers:[],note:'This project’s machine has not said which agents it can run, so leave crew out of the work order.'},
    '/api/v2/gaffer/conversations':{conversation:{id:'f'.repeat(32),sessionId:'',providerId:pid,model:'',revision:1,createdAt:now,updatedAt:now},turns:[]},
    '/api/v2/terminal/status':{configured:true,available:true,reason:''},
    '/api/v2/terminal/sessions':{sessions:[]},
    '/api/v2/terminal/machines':{machines:[{agentId:'a1',host:'Workshop',ready:true,serverEnabled:true,capabilities:{protocolVersion:1,os:'linux',osUser:'test',terminalEnabled:true,terminalControl:true,readiness:'ready',acp:true,acpLiveControls:true,inspect:true}}]},
    '/api/v2/projects':{projects:[]},
    '/api/v2/folder-projects':{projects:[{id:'p1',host:'a1',machine:'Workshop',dir:'/work/billing',name:'billing',isRepo:true,baseBranch:'',worktreeDefault:'',colour:'',position:0,version:1,createdAt:now,updatedAt:now}],savedWaiting:0},
    '/api/v2/settings/yolo':{allowed:false},
  }
  return{routes,box,outcome}
}
async function open(width,theme,over){
  const f=fixture(over),w=await openWorkspace(browser,{width,height:width<500?844:1000,theme,touch:width<1000,routes:f.routes,scale:1})
  await w.page.addInitScript(()=>{window.EventSource=class{addEventListener(){}close(){}}})
  await w.context.grantPermissions(['clipboard-read','clipboard-write'],{origin:new URL(base).origin})
  await w.page.goto(`${base}/factory`)
  return{f,w,page:w.page}
}
const fits=async(page,width)=>expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
try{
  for(const [width,theme] of [[1440,'light'],[1440,'dark'],[390,'light'],[390,'dark']]){
    const tag=`${width}-${theme}`,phone=width<500
    // The list: the quiet pipeline waits for the person; the other is with the agent, in a working colour.
    {
      const {f,w,page}=await open(width,theme)
      try{
        await page.getByRole('button',{name:/^Working/}).click()
        const working=page.locator(`#pipeline-${oid}-b`)
        await expect(working).toContainText('With your agent')
        await expect(working).toContainText('Review · waiting on Night agent')
        const quiet=page.locator(`#pipeline-${oid}-a`)
        // Beside an open detail the list is compact (title and stages); a phone's card says why it waits.
        if(phone){
          await expect(quiet).toContainText('Night agent has not acted for 30 minutes.')
          await expect(quiet.getByRole('button',{name:'Take control',exact:true})).toBeVisible()
          await expect(quiet.getByRole('button',{name:'Copy controller prompt',exact:true})).toBeVisible()
          expect((await quiet.getByRole('button',{name:'Take control',exact:true}).boundingBox()).height).toBeGreaterThanOrEqual(44)
        }
        await page.mouse.move(0,0);await fits(page,width);await page.screenshot({path:`${shots}/list-${tag}.png`,fullPage:!phone})
        // The detail of the quiet pipeline: the agent, when it last acted, and the way back.
        if(phone)await quiet.getByRole('button',{name:'Details and other actions for Export API',exact:true}).click()
        else await page.getByRole('button',{name:'Decision: Export API',exact:true}).click()
        const detail=page.getByRole('region',{name:'Export API',exact:true})
        await expect(detail).toContainText('Controlled by Night agent · last acted 34 min ago')
        await expect(detail).toContainText('Night agent has not acted for 30 minutes.')
        const did=detail.locator('details.row').filter({hasText:'What Night agent did'})
        await did.locator('summary').click()
        await expect(did.getByRole('list',{name:'What Night agent did, newest first',exact:true}).getByRole('listitem')).toHaveCount(2)
        await expect(did).toContainText('Night agent moved a pipeline on')
        await page.mouse.move(0,0);await fits(page,width);await page.screenshot({path:`${shots}/detail-${tag}.png`,fullPage:true})
        // Copy controller prompt: the controller skill and the outcome to carry on with.
        await detail.getByRole('button',{name:'Copy controller prompt',exact:true}).click()
        await expect(page.getByText('✓ Controller prompt copied. Paste it to Night agent to wake it.',{exact:true})).toBeVisible()
        const copied=await page.evaluate(()=>navigator.clipboard.readText())
        expect(copied).toContain(`${new URL(base).origin}/eyupio/factory-controller`)
        expect(copied).toContain(`Task:\nCarry on as the controller of the outcome “Ship CSV export for billing.” (id ${oid}).`)
        // A browser that does not let reet copy it is said where the person is, each time it is pressed.
        if(phone){
          await page.evaluate(()=>{navigator.clipboard.writeText=()=>Promise.reject(new Error('no'));document.execCommand=()=>false})
          const refused=page.getByRole('alert').filter({hasText:'This browser did not let reet copy the controller prompt.'})
          for(let press=0;press<2;press++){
            await page.evaluate(()=>scrollTo(0,document.documentElement.scrollHeight));if(press)await expect(refused).not.toBeInViewport()
            await detail.getByRole('button',{name:'Copy controller prompt',exact:true}).evaluate(el=>el.click());await expect(refused).toBeInViewport({ratio:1})
          }
        }
        // Take control asks who decides from now on; Gaffer decides is there while its provider is on.
        await detail.getByRole('button',{name:'Take control',exact:true}).first().click()
        const ask=page.getByRole('dialog',{name:'Take “Ship CSV export for billing.” back from Night agent?',exact:true})
        await expect(ask.getByRole('button',{name:'Gaffer decides',exact:true})).toBeVisible()
        await page.mouse.move(0,0);await page.screenshot({path:`${shots}/take-control-${tag}.png`})
        await ask.getByRole('button',{name:'I’ll decide',exact:true}).click()
        await expect(page.getByText('Night agent no longer controls “Ship CSV export for billing.”. You decide when a stage stops.',{exact:true})).toBeVisible()
        expect(f.box.automation).toEqual([{revision:5,on:false}])
        expect(w.errors).toEqual([])
      }finally{await w.context.close()}
    }
    // With the outcome's Gaffer provider paused, Gaffer decides is not offered, and the dialog says why.
    if(width===1440){
      const {w,page}=await open(width,theme,{paused:true})
      try{
        await page.getByRole('button',{name:'Decision: Export API',exact:true}).click()
        await page.getByRole('region',{name:'Export API',exact:true}).getByRole('button',{name:'Take control',exact:true}).first().click()
        const ask=page.getByRole('dialog',{name:'Take “Ship CSV export for billing.” back from Night agent?',exact:true})
        await expect(ask).toContainText('Gaffer decides is not offered: Workshop Gaffer is paused in Gaffer settings, so Gaffer cannot take this outcome’s decisions.')
        await expect(ask.getByRole('button',{name:'Gaffer decides',exact:true})).toHaveCount(0)
        await page.mouse.move(0,0);await page.screenshot({path:`${shots}/take-control-paused-${tag}.png`})
      }finally{await w.context.close()}
    }
    // New Factory outcome: Let your agent run it shows the controller prompt, and says where to allow it.
    {
      const {w,page}=await open(width,theme)
      try{
        await page.getByRole('button',{name:'New Factory outcome',exact:true}).first().click()
        const dialog=page.getByRole('region',{name:'New Factory outcome',exact:true})
        await dialog.getByRole('radio',{name:'Let your agent run it',exact:true}).check()
        await expect(dialog).toContainText("through MCP or the API")
        await dialog.getByRole('combobox',{name:'Project',exact:true}).selectOption('p1')
        await dialog.getByText('Inspect full prompt').click()
        const prompt=dialog.getByRole('textbox',{name:'Prompt for your agent',exact:true})
        await expect(prompt).toHaveValue(/eyupio\/factory-controller[\s\S]*Run this outcome as its controller[\s\S]*- Project: billing[\s\S]*Task:\n$/)
        await expect(dialog.getByRole('link',{name:'Account → MCP access',exact:true})).toHaveAttribute('href','/account/mcp')
        await expect(dialog.getByRole('button',{name:'Ask Gaffer for a plan',exact:true})).toHaveCount(0)
        await expect(dialog.getByRole('button',{name:'Read the work order',exact:true})).toHaveCount(0)
        await dialog.getByRole('textbox',{name:'Your task',exact:true}).fill('Add a CSV export to the billing page.')
        await dialog.getByRole('button',{name:'Copy the prompt',exact:true}).click()
        await expect(dialog.getByText('✓ Copied, with your task. Paste it to your agent: it starts the outcome, and Factory shows it with your agent in control.',{exact:true})).toBeVisible()
        expect(await page.evaluate(()=>navigator.clipboard.readText())).toMatch(/Task:\nAdd a CSV export to the billing page\.$/)
        expect(await page.locator('.launch-page, dialog[open] [data-shell-body]').last().evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
        await page.mouse.move(0,0);await page.screenshot({path:`${shots}/new-outcome-${tag}.png`})
        expect(w.errors).toEqual([])
      }finally{await w.context.close()}
    }
  }
  console.log('ok - an outcome controlled by an outside agent, taken back, and the prompt that hands one over')
}finally{await browser.close()}

import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { contrastOf } from './helpers/contrast.mjs'
import { stepsAt } from './helpers/starts.mjs'
import { openWorkspace, startedOn } from './helpers/workspace.mjs'

// The Factory page: Gaffer's outcomes drawn as production lines, with the numbers that say how each is going, the merge
// decision that is the person's, and the setup a new installation still needs. Reading it starts nothing.
const base=process.env.REET_UI_URL||'http://127.0.0.1:4173'
const shots=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-gaffer-factory'
await mkdir(shots,{recursive:true})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const now=Date.now(),pid='a'.repeat(32)
const pins={providerId:pid,providerRevision:1,model:'gaffer-model',contextRevision:1,workerRevision:1}
const provider={id:pid,revision:1,name:'Workshop Gaffer',kind:'openai_compatible',baseUrl:'https://example.test/v1',model:'gaffer-model',enabled:true,isDefault:true,localOnly:false,allowSessions:true,allowCode:true,hasKey:true,createdAt:now,updatedAt:now}
const general={conversation:{id:'f'.repeat(32),sessionId:'',providerId:pid,model:'',revision:1,createdAt:now,updatedAt:now},turns:[]}
const goal=(cid,sid,title,state,attention,summary)=>({goal:{...pins,id:cid,conversationId:cid,sessionId:sid,revision:1,text:'Outcome: x',state,note:attention?'The worker needs your decision before continuing.':'Waiting for new worker progress.',maxReviews:12,usedReviews:3,expiresAt:now+20*3600000,createdAt:now-3600000,updatedAt:now,nextAt:now,lastSeq:42,lastObservedAt:now-120000,lastReviewedAt:now-90000,summary,usageReported:true,inputTokens:1840,outputTokens:412},session:{id:sid,agentId:'a1',title,state:'running'},available:true,attention,...(attention?{reason:'Gaffer brought a question back to you.'}:{})})
const st=(kind,tool,model,state,extra={})=>({kind,tool,model,state,requestId:'r',...extra})
const kinds=['plan','design','code','review','test','pr','babysit','merge']
const line=(doneUpTo,cur)=>kinds.map((k,i)=>st(k,['plan','design','review'].includes(k)?'claude':['code','test'].includes(k)?'codex':'claude',['plan','design','review'].includes(k)?'opus':['code','test'].includes(k)?'':'haiku',i<doneUpTo?'done':i===doneUpTo&&cur?'running':'pending',i<doneUpTo?{summary:'Handed over.'}:{}))
const outcomes=[{id:'e'.repeat(32),revision:5,objective:'Ship CSV export for billing: an endpoint, a button and tests.',state:'settled',note:'',agentId:'a1',projectId:'p1',projectName:'billing',dir:'/work/billing',tool:'claude',providerId:pid,maxReviews:12,hours:24,createdAt:now-7200000,updatedAt:now,sessions:[
 {key:'a',title:'Export API',prompt:'p',state:'following',note:'The review stage is under way.',sessionId:'s1',conversationId:'1'.repeat(32),updatedAt:now,stage:3,stages:line(3,true).map(s=>s.kind==='code'?{...s,tier:'heavy',tierWhy:'The export reads the billing ledger while it is being written.',tierHeld:'Not moved up to heavy when it was sent back, because its machine could not run Codex, that tier’s agent.'}:s.kind==='merge'?{...s,tier:'light'}:s)},
 {key:'b',title:'Export button',prompt:'p',state:'following',note:'The code stage is under way.',sessionId:'s2',conversationId:'2'.repeat(32),updatedAt:now,stage:2,stages:line(2,true)},
 {key:'c',title:'Export docs',prompt:'p',state:'ready_to_merge',note:'Ready to merge. Nothing merges until you approve it.',sessionId:'s3',conversationId:'3'.repeat(32),updatedAt:now,stage:7,stages:line(7,false)},
]},{id:'d'.repeat(32),revision:2,objective:'Fix the flaky importer test.',state:'settled',note:'',agentId:'a1',projectId:'p1',projectName:'importer',dir:'/work/importer',tool:'claude',providerId:pid,maxReviews:12,hours:24,createdAt:now-86400000,updatedAt:now,sessions:[
 {key:'a',title:'Importer retry',prompt:'p',state:'done',note:'Every stage is done. Check the result; only you mark the work complete.',sessionId:'s4',conversationId:'4'.repeat(32),updatedAt:now,stage:3,autoMerge:true,stages:['code','test','pr','merge'].map(k=>st(k,'claude','','done',{summary:k==='pr'?'Opened https://github.com/acme/importer/pull/31.':'ok'}))},
]}]
const goals=[goal('1'.repeat(32),'s1','Export API','active',false,'The endpoint and its tests are committed. The review found one missing error case and is fixing it.'),goal('2'.repeat(32),'s2','Export button','needs_user',true,'The button is in, but the design leaves the empty state open. Which of the two do you want?'),goal('5'.repeat(32),'s5','Login tokens','active',false,'Checks are green.')]
// A session the person started and asked Gaffer to look after names no outcome.
goals[2].goal.text='Ensure the checks stay green. Do not merge.'
// Gaffer's review of the button stage said what it would do about its own question, and why.
goals[1].goal.advice={choice:'tell',why:'The design already names the empty state; the agent only needs telling which.',text:'Use the illustrated empty state from the design.'}
const sessions=['s1','s2','s3','s4','s5','s6'].map((id,n)=>({id,agentId:'a1',title:['Export API','Export button','Export docs','Importer retry','Login tokens','Docs refresh'][n],state:'running',structured:true,tool:'claude',dir:'/work/x',createdAt:now,updatedAt:now,exitCode:null,...(id==='s5'?{projectId:'p1'}:{})}))
const machines=[{agentId:'a1',host:'workshop',ready:true,capabilities:{agentAccounts:true,launch:true,acp:true,acpLiveControls:true,acpStartOptions:true,acpAgents:[{tool:'claude',adapter:'claude-agent-acp',state:'available',options:[{id:'effort',category:'thought_level',values:['default','low','high']}]},{tool:'codex',adapter:'codex-acp',state:'available',options:[{id:'effort',category:'thought_level',values:['default','low','high']}]}]}}]
// What the working agents reported: the code stage's own count, and the review stage in hand with its context window.
Object.assign(outcomes[0].sessions[0].stages[2],{agentInputTokens:60000,agentOutputTokens:24600,agentCachedTokens:410000,agentUsageReported:true})
Object.assign(outcomes[0].sessions[0].stages[3],{agentInputTokens:9000,agentOutputTokens:3400,agentUsageReported:true,contextUsed:176000,contextSize:200000})
// The first pipeline's plan was moved on by the person, and its review stage in hand reports what its agent is doing.
Object.assign(outcomes[0].sessions[0].stages[0],{closedBy:'person'});Object.assign(outcomes[0].sessions[0].stages[1],{closedBy:'gaffer'})
Object.assign(outcomes[0].sessions[0].stages[3],{startedAt:now-42*60000,agentState:'working',agentActiveAt:now-20*60000})
// What each stage's session was read back to be on: the code stage ran as chosen (its model left to the agent), and the
// review stage in hand is on a lower effort than the one chosen for it.
Object.assign(outcomes[0].sessions[0].stages[2],{choiceCheck:'applied',appliedTool:'codex',appliedModel:'gpt-coder',appliedEffort:'medium',appliedAt:now-90*60000})
// The design stage's chosen effort was not offered by its agent for the model, so it ran on the agent's default.
Object.assign(outcomes[0].sessions[0].stages[1],{effortNotOffered:'high',choiceCheck:'applied',appliedTool:'claude',appliedModel:'opus',appliedEffort:'medium',appliedAt:now-100*60000,choiceNote:"You chose the effort high; Claude Code does not offer it for this model here, so the session was started on the agent's default effort."})
Object.assign(outcomes[0].sessions[0].stages[3],{effort:'high',choiceCheck:'mismatch',appliedTool:'claude',appliedModel:'opus',appliedEffort:'low',appliedAt:now-42*60000,choiceNote:'You chose the effort high; the session is on low.'})
// A decision Gaffer took earlier, while it had this outcome's decisions.
outcomes[0].decisions=[{at:now-50*60000,key:'a',title:'Export API',stage:'code',about:'question',choice:'move',why:'The endpoint and its tests are in the handover; nothing more belongs in this stage.',model:'gaffer-model'},
 // …and an agent's multiple-choice question it answered.
 {at:now-30*60000,key:'a',title:'Export API',stage:'review',about:'agent_question',choice:'answer',why:'The brief says the export must not load the primary.',text:'Asked: Which database should the export read from? Answered: The read replica',model:'gaffer-model'}]
// The review stage in hand was started on its backup because its first choice's plan was running low.
Object.assign(outcomes[0].sessions[0].stages[3],{balanced:'Claude Code (opus)’s plan had 12% left, so this stage runs on Claude Code (sonnet), which had 60% left.',first:{tool:'claude',model:'opus'},backup:{tool:'claude',model:'sonnet'}})
const story=[{id:9,at:now-60000,source:'gaffer',action:'gaffer-stage-started',detail:JSON.stringify({outcome:'e'.repeat(32),pipeline:'a',stage:'review',reason:'The review stage is under way.'})},{id:8,at:now-120000,source:'gaffer',action:'gaffer-stage-handed-over',detail:JSON.stringify({outcome:'e'.repeat(32),pipeline:'a',stage:'code',by:'gaffer',reason:'x'})}]
const projects=[{id:'p1',host:'a1',machine:'workshop',dir:'/work/billing',name:'billing',isRepo:true,baseBranch:'',worktreeDefault:'',colour:'',position:0,version:1,createdAt:now,updatedAt:now},{id:'p2',host:'a1',machine:'workshop',dir:'/work/docs-site',name:'docs-site',isRepo:true,baseBranch:'',worktreeDefault:'',colour:'',position:1,version:1,createdAt:now,updatedAt:now}]
// What the machine last read of its agents' plans. Claude Code is on a plan with two windows; Codex is signed in with a key, which has none.
const plans={state:'read',sentence:'',planLimits:true,checkedAt:now,accounts:[{tool:'claude',state:'signed_in',method:'subscription',account:'sam@example.test',plan:'max',limitsState:'read',limitsAt:now,limits:[{kind:'session',usedPercent:19,resetsAt:now+130*60000},{kind:'week',usedPercent:88,resetsAt:now+3*86400000+3600000}]},{tool:'codex',state:'signed_in',method:'api_key',limitsState:'unsupported'}]}
// The account's saved crew gives the light tier a backup; an added pipeline takes it for its light stages.
const savedCrew={crew:{heavy:{},standard:{},light:{tool:'claude',backup:{tool:'codex',model:'gpt-small'}},updatedAt:now},saved:true,tiers:[],defaults:{}}
const routesFor=box=>({'/api/v2/gaffer/crew':savedCrew,'/api/v2/machines/a1/accounts':plans,'/api/v2/settings/yolo':{allowed:false},'/api/v2/gaffer/providers':{providers:[provider],presets:[],available:true,canUseLocal:true,maxProviders:12},'/api/v2/terminal/sessions':{sessions},'/api/v2/gaffer/goals':{goals,readAt:now},'/api/v2/gaffer/outcomes':{outcomes},'/api/v2/folder-projects':{projects,savedWaiting:0},'/api/v2/gaffer/conversations':r=>new URL(r.url()).searchParams.get('all')==='true'?{conversations:[general.conversation]}:general,
 // The pipeline waiting at its merge decision has a pull request whose CI the detail reads.
 '/api/v2/terminal/sessions/s3/inspect':{checkedAt:now,repo:true,branch:'export-docs',pull:{number:852,title:'Keep desk terminal sessions out of the workspace lists',url:'https://github.com/eyupio/reet.sh/pull/852',state:'OPEN',draft:false,review:'',mergeable:'MERGEABLE',added:120,removed:8,base:'main',head:'export-docs',
  checks:[
   {name:'web',state:'SUCCESS',url:'https://github.com/eyupio/reet.sh/actions/runs/1/job/2',startedAt:now-9*60000,completedAt:now-5*60000},
   {name:'go test',state:'FAILURE',url:'https://github.com/eyupio/reet.sh/actions/runs/1/job/3',startedAt:now-8*60000,completedAt:now-4*60000},
   {name:'lint',state:'SUCCESS',url:'https://github.com/eyupio/reet.sh/actions/runs/1/job/4',startedAt:now-7*60000,completedAt:now-3*60000},
  ]}},
 [`/api/v2/gaffer/outcomes/${'e'.repeat(32)}/history`]:{events:story},
 // What the finished importer pipeline took: one of its three agents reported no cost.
 [`/api/v2/gaffer/outcomes/${'d'.repeat(32)}/deliveries`]:{deliveries:[{outcome:'d'.repeat(32),pipeline:'a',title:'Importer retry',finishedAt:now-86400000,tookMs:100*60000,waitedMs:35*60000,waits:3,sentBack:{you:1,agent:0,gaffer:0,gate:1},usage:{sessions:3,tokensFrom:3,inputTokens:9000,outputTokens:800,cachedTokens:0,costFrom:2,costs:[{currency:'USD',micros:1230000}]}}]},
 [`/api/v2/gaffer/outcomes/${'e'.repeat(32)}/automation`]:request=>{const input=request.postDataJSON();box.who.push(input.on);outcomes[0].automation=input.on;return outcomes[0]},
 [`/api/v2/gaffer/outcomes/${'e'.repeat(32)}/sessions/c/merge`]:request=>{const body=request.postDataJSON();box.merges.push(body);const o=outcomes[0],piece=o.sessions[2];if(box.loseMerge){box.loseMerge--;return{status:502,json:{error:'Bad gateway'}}}Object.assign(piece,{state:'following',mergeApproved:true,note:'The merge stage is under way.'});piece.stages[7].state='running';o.revision++;return o},
 [`/api/v2/gaffer/outcomes/${'e'.repeat(32)}/sessions/b/advance`]:request=>{box.moved.push(request.postDataJSON());const o=outcomes[0],piece=o.sessions[1];piece.stages[piece.stage].state='done';piece.stage++;piece.stages[piece.stage].state='running';piece.note='The review stage is under way.';o.revision++;return o},
 [`/api/v2/gaffer/outcomes/${'e'.repeat(32)}/sessions/a/tell`]:request=>{box.told.push(request.postDataJSON());return {message:{id:'m1',state:'queued'}}},
 [`/api/v2/gaffer/outcomes/${'e'.repeat(32)}/sessions/a/back`]:request=>{const input=request.postDataJSON();box.back.push(input);const o=outcomes[0],piece=o.sessions[0];piece.note=`Sent back to the ${input.stage} stage. Starting it again.`;o.revision++;return o},
 [`/api/v2/gaffer/outcomes/${'e'.repeat(32)}/sessions/a/automerge`]:request=>{const input=request.postDataJSON();box.modes.push(input);const o=outcomes[0];o.sessions[0].autoMerge=input.on;o.revision++;return o},
 [`/api/v2/gaffer/outcomes/${'e'.repeat(32)}/review`]:request=>{box.reviews.push(request.postDataJSON());const o=outcomes[0];o.revision++;o.report={text:'The endpoint is in review and the button is waiting on your answer. Nothing covers the changelog.',at:now,model:'gaffer-model',inputTokens:300,outputTokens:80,usageReported:true,proposals:[{title:'Changelog entry',prompt:'Add a changelog entry for CSV export. Do not merge.',why:'No pipeline covers the changelog.',stages:['code','pr']},{title:'Export metrics',prompt:'Add a counter for exports. Do not merge.',why:'Nice to have.'}]};return o},
 [`/api/v2/gaffer/outcomes/${'e'.repeat(32)}/sessions`]:request=>{const input=request.postDataJSON();box.added.push(input);const o=outcomes[0];o.revision++;o.report.proposals=[];for(const item of input.sessions)o.sessions.push({key:'z',title:item.title,prompt:item.prompt,state:'waiting',note:'Waiting its turn.',updatedAt:now,stage:0,stages:item.stages.map(x=>st(x.kind,'claude','','pending'))});o.state='starting';return o},
 [`/api/v2/gaffer/outcomes/${'d'.repeat(32)}/sessions/b/retry`]:request=>{box.retries.push(request.postDataJSON());const piece=outcomes[1].sessions[1];Object.assign(piece,{state:'waiting',note:'Waiting its turn.'});outcomes[1].revision++;return outcomes[1]}})

const watch=(w,box)=>w.page.on('request',r=>{if(new URL(r.url()).pathname.endsWith('/deliveries'))box.figures=(box.figures||0)+1;if(new URL(r.url()).pathname==='/api/v2/gaffer/outcomes'&&r.method()==='GET')box.outcomes=(box.outcomes||0)+1;if(new URL(r.url()).pathname.startsWith('/api/')&&new URL(r.url()).pathname!=='/api/v2/skill-buddy/recommendations'&&r.method()!=='GET')box.writes.push(`${r.method()} ${new URL(r.url()).pathname}`)})
try {
  for(const [width,theme] of [[1440,'light'],[390,'light'],[1440,'dark']]){
    const box={writes:[],merges:[],reviews:[],added:[],retries:[],moved:[],modes:[],told:[],back:[],who:[]}
    // Each run starts from the same record: the third pipeline is waiting for the merge decision.
    Object.assign(outcomes[0],{revision:5,state:'settled'});delete outcomes[0].report;outcomes[0].sessions.length=3;outcomes[1].revision=2;outcomes[1].sessions[1]={key:'b',title:'Importer docs',prompt:'p',state:'failed',note:'Not started: That agent isn’t installed on that machine.',updatedAt:now,stage:0,stages:[st('code','claude','','pending'),st('pr','claude','','pending')]};Object.assign(outcomes[0].sessions[2],{state:'ready_to_merge',mergeApproved:false,note:'Ready to merge. Nothing merges until you approve it.'});outcomes[0].sessions[2].stages[7].state='pending'
    // …and the second is back in its code stage, which an earlier pass moved on from.
    Object.assign(outcomes[0].sessions[1],{stage:2,stages:line(2,true),note:'The code stage is under way.'})
    // The button pipeline's agent ended its turn with work still running.
    Object.assign(outcomes[0].sessions[1].stages[2],{startedAt:now-30*60000,agentState:'background',agentActiveAt:now-20*60000,agentHeldSince:now-20*60000})
    const w=await openWorkspace(browser,{width,height:width<500?844:1100,theme,touch:width<1000,terminalMachines:machines,routes:routesFor(box)})
    // The durations below are measured from `now`: without this a run slower than a minute reads 43 min for 42.
    await w.page.clock.setFixedTime(now)
    watch(w,box)
    try {
      const page=w.page
      // The Factory is a place of its own in the navigation.
      await page.goto(base+'/')
      const tab=page.getByRole('navigation',{name:'Main navigation',exact:true}).getByRole('link',{name:'Factory',exact:true})
      await expect(tab.first()).toHaveAttribute('href','/factory');await tab.first().click()
      await expect(page).toHaveURL(/\/factory$/);await expect(page).toHaveTitle(/Factory/)
      await expect(page.getByRole('heading',{name:'Factory',exact:true,level:1})).toBeVisible()
      await expect(page.getByRole('navigation',{name:'Main navigation',exact:true}).getByRole('link',{name:'Factory',exact:true}).first()).toHaveAttribute('aria-current','page')
      // The project list is the page's left column on a desktop, as on Home. Choosing a project narrows the page to its
      // outcomes, and the outcome dialog then opens on that project; the card's + does the same in one press.
      const projectRail=page.getByRole('complementary',{name:'Projects'})
      if(width>=1100){
        await expect(projectRail).toBeVisible()
        await projectRail.getByRole('button',{name:/^docs-site, /}).click()
        await expect(page.locator('.scope')).toContainText('Showing docs-site. A new outcome starts in this project.')
        await expect(page.getByRole('heading',{name:'Nothing in docs-site yet.',exact:true})).toBeVisible()
        await expect(page.getByRole('region',{name:'Waiting for you',exact:true})).toHaveCount(0)
        // Other sessions follow the chosen project: one in another project, or in none, is left out.
        const others=page.getByRole('region',{name:'Other sessions',exact:true})
        await page.getByRole('button',{name:/^Other sessions/}).click()
        await expect(others).toContainText('Only those in docs-site are listed.')
        await expect(others.getByRole('heading',{name:'Login tokens',exact:true})).toHaveCount(0)
        await expect(others).not.toContainText('Docs refresh')
        await page.getByRole('button',{name:'New Factory outcome in docs-site',exact:true}).click()
        let asking=page.getByRole('region',{name:'New Factory outcome',exact:true})
        await expect(asking.getByLabel('Project',{exact:true})).toHaveValue('p2')
        await asking.getByRole('button',{name:'Cancel',exact:true}).click()
        await projectRail.getByRole('button',{name:/^billing, /}).click()
        await expect(page.getByText('3 waiting for you · 1 working · 1 finished',{exact:true})).toBeVisible()
        await expect(others.getByRole('heading',{name:'Login tokens',exact:true})).toBeVisible()
        await expect(others).not.toContainText('Docs refresh')
        await page.getByRole('button',{name:'Show all projects',exact:true}).click()
        await expect(page.locator('.scope')).toHaveCount(0)
        await projectRail.getByRole('button',{name:'New outcome in billing',exact:true}).click()
        asking=page.getByRole('region',{name:'New Factory outcome',exact:true})
        await expect(asking.getByLabel('Project',{exact:true})).toHaveValue('p1')
        await asking.getByRole('button',{name:'Cancel',exact:true}).click()
        await page.getByRole('button',{name:/^Other sessions/}).click()
      } else await expect(projectRail).toHaveCount(0)
      // What works by itself is a section of its own, closed at first, whose header still names what is in it. Opened,
      // each pipeline shows every stage and where it stands.
      const wide=width>=1100,oe='e'.repeat(32),od='d'.repeat(32)
      const workingHead=page.getByRole('button',{name:/^Working/})
      await expect(workingHead).toHaveAttribute('aria-expanded','false');await expect(workingHead).toContainText('Export API')
      await workingHead.click()
      const apiItem=page.getByRole('region',{name:'Working',exact:true}).locator(`#pipeline-${oe}-a`)
      const foldedStages=apiItem.getByRole('list',{name:'Stages of Export API',exact:true})
      await expect(foldedStages.getByRole('listitem')).toHaveCount(8)
      await expect(foldedStages.getByRole('listitem')).toContainText(['Plan','Design','Code','Review','Test','PR','Babysit','Merge'])
      await expect(apiItem).toContainText(wide?'Review · 4 of 8 · next Test':'Review in hand · Plan, Design, Code done · next Test')
      // The sections the person opened are still open after a reload.
      await page.reload()
      await expect(page.getByRole('button',{name:/^Working/})).toHaveAttribute('aria-expanded','true')
      // One line of counts says who has to act. A pipeline that failed to start waits for the person too.
      await expect(page.getByText('3 waiting for you · 1 working · 1 finished',{exact:true})).toBeVisible()
      await expect(page.getByRole('list',{name:'Factory at a glance',exact:true})).toHaveCount(0)
      // Every pipeline that waits for the person is an item of Waiting for you, across outcomes.
      const waiting=page.getByRole('region',{name:'Waiting for you',exact:true}),waits=waiting.locator('[id^="pipeline-"]')
      await expect(waits).toHaveCount(3)
      await expect(waits.nth(0)).toContainText('Decision');await expect(waits.nth(0)).toContainText('Export button')
      await expect(waits.nth(1)).toContainText('Ready to merge');await expect(waits.nth(1)).toContainText('Export docs')
      await expect(waits.nth(2)).toContainText('Failed');await expect(waits.nth(2)).toContainText('Importer docs')
      if(!wide){
        // A card's filled button is the choice marked first, Gaffer's advice is said in the detail's words and marks it,
        // and the merge decision says what it waits for.
        await expect(waits.nth(0).locator('.btn.primary')).toHaveText('Tell the agent Recommended')
        await expect(waits.nth(0)).toContainText('Gaffer recommends: Tell the agent. The design already names the empty state; the agent only needs telling which.')
        await expect(waits.nth(1)).toContainText('Nothing merges until you approve it.');await expect(waits.nth(1).locator('.btn.primary')).toHaveText('Approve the merge')
      }
      // Waits until either the list or a detail is on screen, then goes back to the list if a detail is.
      const toList=async()=>{
        if(wide)return
        const back=page.getByRole('button',{name:'‹ Factory',exact:true}),title=page.getByRole('heading',{name:'Factory',level:1,exact:true})
        await expect(back.or(title)).toBeVisible()
        if(await back.isVisible()){await back.click();await expect(title).toBeVisible()}
      }
      // Opens one pipeline: beside the list on a wide screen, as its own screen from Details on a narrow one.
      const choose=async(section,title,chip)=>{
        await toList()
        const head=page.getByRole('button',{name:new RegExp(`^${section}`)})
        if(await head.getAttribute('aria-expanded')!=='true')await head.click()
        const region=page.getByRole('region',{name:section,exact:true})
        await region.getByRole('button',wide?{name:`${chip}: ${title}`,exact:true}:{name:`Details and other actions for ${title}`,exact:true}).click()
        const detail=page.getByRole('region',{name:title,exact:true})
        await expect(detail.getByRole('heading',{name:title,level:2,exact:true})).toBeVisible()
        return detail
      }
      // Opens one of the detail's closed rows.
      const row=async(detail,name)=>{
        const it=detail.locator('details.row').filter({has:page.locator('summary .label').getByText(name,{exact:true})})
        if(await it.getAttribute('open')===null)await it.locator('summary').click()
        return it
      }
      const bar=page.getByRole('group',{name:'What do you want to do?',exact:true})
      // The first pipeline waiting for the person is open beside the list on arrival; on a phone, Details opens it.
      let button
      if(wide){button=page.getByRole('region',{name:'Export button',exact:true});await expect(waiting.getByRole('button',{name:'Decision: Export button',exact:true})).toHaveAttribute('aria-pressed','true')}
      else button=await choose('Waiting for you','Export button','Decision')
      await expect(button.getByRole('heading',{name:'Export button',level:2,exact:true})).toBeVisible()
      await expect(button).toContainText('Ship CSV export for billing: an endpoint, a button and tests · pipeline 2 of 3')
      // It says what it needs and offers what to do: the choice Gaffer's review recommended comes first, marked, with its reason.
      const needy=button.getByRole('region',{name:'What is waiting',exact:true})
      await expect(needy).toContainText('Gaffer brought a question back to you.')
      await expect(bar.getByRole('button')).toHaveText(['Tell the agent… Recommended','Have Gaffer look again','Move to next stage','Send back…'])
      await expect(needy).toContainText('Gaffer recommends: Tell the agent. The design already names the empty state; the agent only needs telling which.')
      await expect(needy).toContainText('Which of the two do you want?')
      await expect(needy).toContainText('It would say: “Use the illustrated empty state from the design.”')
      // A stage whose agent is stuck in a session that is still open can be run again in a new one, from the card that
      // says why it waits rather than as a fifth button. It asks first, and Cancel sends nothing.
      await expect(needy).toContainText('If its agent is stuck, Restart stage… ends its session and runs the stage again in a new one. It asks first.')
      await needy.getByRole('button',{name:'Restart stage…',exact:true}).click()
      const rerun=page.getByRole('dialog',{name:'Run “Export button” again in a new session?',exact:true})
      await expect(rerun).toContainText('This ends the session doing this stage now and starts the stage again in a new one, in the same folder and branch.')
      await rerun.getByRole('button',{name:'Cancel',exact:true}).click();await expect(rerun).toHaveCount(0);expect(box.retries).toEqual([])
      // The stage it waits in is the one whose facts are shown.
      await expect(button.getByRole('region',{name:/^(Code|Review|Test|PR) stage$/})).toBeVisible()
      // Taking Gaffer's recommendation starts from the words it would use; they are the person's to change, and nothing is sent yet.
      await bar.getByRole('button',{name:'Tell the agent… Recommended',exact:true}).click()
      const suggest=page.getByRole('dialog',{name:'Tell the agent of “Export button”',exact:true})
      await expect(suggest.getByRole('textbox',{name:'Instruction',exact:true})).toHaveValue('Use the illustrated empty state from the design.')
      await suggest.getByRole('button',{name:'Cancel',exact:true}).click();expect(box.told).toEqual([])
      // What Gaffer decided earlier is kept with what had stopped the stage, what it did and why.
      const decided=await row(button,'What Gaffer decided')
      await expect(decided.locator('summary')).toContainText('2 decisions')
      const took=decided.getByRole('list',{name:'What Gaffer decided, newest first',exact:true}).getByRole('listitem')
      await expect(took).toHaveCount(2);await expect(took.nth(1)).toContainText('Export API · Code')
      await expect(took.nth(1)).toContainText('Gaffer’s review brought the stage back. Moved to the next stage. The endpoint and its tests are in the handover; nothing more belongs in this stage.')
      // Newest first: the agent's question Gaffer answered, with what was asked and what it answered.
      await expect(took.first()).toContainText('The agent asked a multiple-choice question. Answered it. The brief says the export must not load the primary.')
      await expect(took.first()).toContainText('Asked: Which database should the export read from? Answered: The read replica')
      await decided.locator('summary').click()
      // The person can give Gaffer the decisions, and take them back, under the stages. A merge stays theirs either way.
      const settings=await row(button,'Settings for this outcome')
      const decider=button.getByRole('radiogroup',{name:'When a stage stops',exact:true})
      await expect(decider.getByRole('radio',{name:'I decide',exact:true})).toBeChecked()
      await decider.getByRole('radio',{name:'Gaffer decides',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'Gaffer takes'})).toContainText('Merges, approvals and questions that need your own words still come to you.')
      await expect(needy).toContainText('Gaffer is deciding this. You can still choose first.')
      await expect(button.getByRole('group',{name:'How this run works',exact:true})).toContainText('at most 3 times for a stage')
      await expect(settings.locator('summary')).toContainText('Partly YOLO · Gaffer decides · merge waits for you')
      // Nothing in the detail runs sideways: on a wide screen within its pane, on a narrow one within the window.
      expect(await (wide?page.locator('.pane').evaluate(el=>el.scrollWidth<=el.clientWidth):page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))).toBe(true)
      await page.screenshot({path:`${shots}/gaffer-factory-decisions-${width}-${theme}.png`})
      const docs=await choose('Waiting for you','Export docs','Ready to merge')
      await expect(docs.getByRole('region',{name:'What is waiting',exact:true})).toContainText('Nothing merges until you approve it.')
      await expect(docs.getByRole('region',{name:'What is waiting',exact:true})).not.toContainText('Gaffer is deciding')
      // The detail carries GitHub's own facts: the pull request, what CI is doing, how long it ran and whether Gaffer
      // had to put a stage right.
      const github=docs.getByRole('region',{name:'GitHub',exact:true})
      await expect(github).toContainText('#852 · open')
      await expect(github).toContainText('1 failed · 2 passed')
      await expect(github).toContainText('Ran 6m 0s')
      await expect(github).toContainText('Gaffer fixesNone')
      const ci=github.locator('details.ci')
      await expect(ci.locator('summary')).toHaveText('3 CI stages')
      await ci.locator('summary').click()
      await expect(ci.getByRole('list',{name:'CI stages',exact:true}).getByRole('listitem')).toHaveCount(3)
      await expect(ci).toContainText('go test')
      await docs.getByRole('radio',{name:'I decide',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'You take'})).toHaveText('You take this outcome’s decisions again.');expect(box.who).toEqual([true,false])
      // Those two switches are the only writes so far.
      expect(box.writes.splice(0)).toEqual(Array(2).fill(`POST /api/v2/gaffer/outcomes/${oe}/automation`))
      // With a machine, a project and a provider in place there is nothing left to set up.
      await expect(page.getByRole('region',{name:'Set up your factory',exact:true})).toHaveCount(0)
      // A pipeline shows every stage: done, in hand and to come, and who is doing the one in hand.
      const api=await choose('Working','Export API','Running')
      const stages=api.getByRole('list',{name:'Choose a stage of Export API',exact:true}).getByRole('listitem')
      await expect(stages).toHaveCount(8)
      await expect(stages.nth(2)).toContainText('done');await expect(stages.nth(3)).toHaveAttribute('aria-current','step');await expect(stages.nth(3)).toContainText('in hand');await expect(stages.nth(4)).toContainText('to come')
      const inHand=api.getByRole('region',{name:'Review stage',exact:true})
      await expect(inHand).toContainText('Claude Code · opus');await expect(inHand).not.toContainText('stage ·')
      // A stage that ran on its backup says so, and why.
      await expect(inHand).toContainText('BalancedClaude Code (opus)’s plan had 12% left, so this stage runs on Claude Code (sonnet), which had 60% left.')
      await expect(inHand).toContainText('The review found one missing error case')
      // Picking another stage shows who did it, how demanding it was judged to be, and Gaffer's reason where the judgment was its own.
      // On a phone the tap opens the stage panel as a sheet too, so it is closed again to carry on reading the detail.
      const pickStage=async n=>{await stages.nth(n).getByRole('button').click();if(await page.getByRole('dialog').count())await page.keyboard.press('Escape')}
      await pickStage(2)
      const coded=api.getByRole('region',{name:'Code stage',exact:true})
      await expect(coded).toContainText('Heavy stage');await expect(coded).toContainText('Gaffer’s assessment: The export reads the billing ledger while it is being written.')
      await expect(coded).toContainText('Not moved up to heavy when it was sent back, because its machine could not run Codex, that tier’s agent.')
      await pickStage(7)
      const later=api.getByRole('region',{name:'Merge stage',exact:true})
      await expect(later).toContainText('Light stage');await expect(later).toContainText('will do this stage');await expect(later).not.toContainText('Gaffer’s assessment')
      await pickStage(3);await expect(inHand).toBeVisible()
      // What the pipeline has used and has left, and what the agents themselves reported, are in Usage and budget.
      const usage=await row(api,'Usage and budget')
      await expect(usage).toContainText('Reviews left9 of 12');await expect(usage).toContainText(/Time left\d+ h \d+ min/);await expect(usage).toContainText('Gaffer tokens2,252')
      await expect(usage).toContainText('Agent tokens97k · 410k cached');await expect(usage).toContainText('Context left12% · 24k of 200k')
      await expect(await row(api,'Settings for this outcome')).toContainText('Waits for you')
      const buttonAgain=await choose('Waiting for you','Export button','Decision'),buttonUsage=await row(buttonAgain,'Usage and budget')
      await expect(buttonUsage).toContainText('Agent tokensNot reported');await expect(buttonUsage).toContainText('Context leftNot reported')
      // A finished pipeline that was allowed to merge says so.
      const finished=await choose('Finished or stopped','Importer retry','Finished')
      await expect(finished).toContainText('Finished');await expect(await row(finished,'Settings for this outcome')).toContainText('By itself when green')
      // Its pull request is linked beside Check the result, from the handover when its machine says nothing of one.
      await expect(finished.locator('p.note').getByRole('link',{name:'Open pull request acme/importer#31 (opens GitHub in a new tab)',exact:true})).toHaveAttribute('href','https://github.com/acme/importer/pull/31')
      // What it took is read when its usage is opened, and says what its agents did not report.
      const spent=await row(finished,'Usage and budget'),figures=spent.getByLabel('What it took',{exact:true})
      await expect(figures).toContainText('1 h 40 min');await expect(figures).toContainText('35 min, over 3 waits');await expect(figures).toContainText('Twice, 1 by you and 1 by the merge check')
      await expect(figures).toContainText('US$1.23, from 2 of 3 sessions. No cost is held for the rest')
      if(process.env.REET_SHOTS){await spent.scrollIntoViewIfNeeded();await page.screenshot({path:`${process.env.REET_SHOTS}/figures-${width}-${theme}.png`})}
      // The page reads its outcomes again every few seconds, and the figures stay as they are.
      const figureReads=box.figures,outcomeReads=box.outcomes
      await expect.poll(()=>box.outcomes,{timeout:15000}).toBeGreaterThan(outcomeReads+1)
      expect(box.figures).toBe(figureReads);await expect(figures).toBeVisible()
      await spent.locator('summary').click()
      // A pipeline's own goal is not listed again among the other sessions; a session started by hand is.
      await toList()
      const othersHead=page.getByRole('button',{name:/^Other sessions/})
      await expect(othersHead).toContainText('1 followed · 1 not followed')
      await othersHead.click()
      const floor=page.locator('[data-floor]')
      await expect(floor.getByRole('list',{name:'Sessions Gaffer looks after',exact:true}).getByRole('listitem')).toHaveCount(1)
      await expect(floor.getByRole('heading',{name:'Login tokens',exact:true})).toBeVisible()
      await expect(floor.getByRole('group',{name:'Running chats not followed',exact:true}).getByRole('checkbox')).toHaveCount(1)
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
      // The picture is of the page at rest, as a person comes back to it: the notice from the decisions switch above is
      // put away, only Waiting for you is open, and on a wide screen the pipeline waiting on a decision is beside the
      // list with its rows closed, both scrolled to the top.
      {const notice=page.getByRole('button',{name:'Dismiss this message',exact:true});if(await notice.count())await notice.click()}
      await othersHead.click();await expect(othersHead).toHaveAttribute('aria-expanded','false')
      for(const section of ['Working','Finished or stopped']){const head=page.getByRole('button',{name:new RegExp(`^${section}`)});if(await head.getAttribute('aria-expanded')==='true')await head.click();await expect(head).toHaveAttribute('aria-expanded','false')}
      if(wide){const rest=await choose('Waiting for you','Export button','Decision'),opened=rest.locator('details.row[open] > summary');while(await opened.count())await opened.first().click()}
      await page.evaluate(()=>{scrollTo(0,0);for(const el of document.querySelectorAll('.list,.pane'))el.scrollTop=0})
      await page.screenshot({path:`${shots}/gaffer-factory-${width}-${theme}.png`,fullPage:width<500})
      expect(box.writes).toEqual([])
      // Merging is the person's decision: it is asked for plainly, can be backed out of, and is sent once.
      const merge=await choose('Waiting for you','Export docs','Ready to merge')
      await expect(merge.getByRole('list',{name:'Choose a stage of Export docs',exact:true}).getByRole('listitem').nth(7)).toContainText('waiting for you')
      await bar.getByRole('button',{name:'Approve the merge… Recommended',exact:true}).click()
      const confirm=page.getByRole('dialog',{name:'Merge “Export docs”?',exact:true})
      await expect(confirm).toContainText('once every check passes, no review thread is open and there are no conflicts')
      await confirm.getByRole('button',{name:'Cancel',exact:true}).click();await expect(confirm).toHaveCount(0);expect(box.writes).toEqual([])
      await bar.getByRole('button',{name:'Approve the merge… Recommended',exact:true}).click()
      // No answer comes back: the page says the approval may not have arrived and that approving again is safe, and the
      // second approval carries the first one's request ID, so a server that did record it records it once.
      box.loseMerge=1
      await confirm.getByRole('button',{name:'Approve merge',exact:true}).click()
      await expect(page.getByText('may not have arrived. Approving again is safe: it is recorded once.')).toBeVisible()
      await bar.getByRole('button',{name:'Approve the merge… Recommended',exact:true}).click()
      await confirm.getByRole('button',{name:'Approve merge',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'Merge approved'})).toContainText('Merge approved for “Export docs”.')
      expect(box.merges).toHaveLength(2)
      expect(box.merges[0]).toEqual({revision:5,confirmed:true,requestId:expect.stringMatching(/^[0-9a-f]{32}$/)})
      expect(box.merges[1].requestId).toBe(box.merges[0].requestId)
      // It no longer waits: the detail stays on it, and it has moved to Working.
      await expect(bar.getByRole('button',{name:/Approve/})).toHaveCount(0)
      await expect(merge.getByRole('heading',{name:'Export docs',level:2,exact:true})).toBeVisible()
      await expect(await row(merge,'Settings for this outcome')).toContainText('You approved it')
      if(!wide)await toList()
      await expect(page.getByText('2 waiting for you · 2 working · 1 finished',{exact:true})).toBeVisible()
      // The outcome's own figures: what Gaffer's model has used so far, and the budget each stage gets. No prices.
      const outcome=await choose('Working','Export docs','Running')
      const totals=(await row(outcome,'Usage and budget')).getByLabel('This outcome so far',{exact:true})
      await expect(totals).toContainText('Pipelines3');await expect(totals).toContainText('Gaffer reviews6');await expect(totals).toContainText('Gaffer tokens4,504');await expect(totals).toContainText('Budget per stage12 reviews · 24 h');await expect(totals).toContainText('Agent tokens97k · 410k cached (Codex 85k, Claude Code 12k)')
      await expect(await row(outcome,'Settings for this outcome')).toContainText('Run modeAsk me')
      // A pipeline that never started waits for the person, says why, and can be tried again, once, on request: from its
      // item on a narrow screen, from its detail on a wide one.
      let stopped
      if(wide){stopped=await choose('Waiting for you','Importer docs','Failed');await expect(stopped.getByRole('region',{name:'What is waiting',exact:true})).toContainText('That agent isn’t installed on that machine.');await bar.getByRole('button',{name:'Try again',exact:true}).click()}
      else{await toList();stopped=waiting.locator(`#pipeline-${od}-b`);await expect(stopped).toContainText('Not started: That agent isn’t installed on that machine.');await stopped.getByRole('button',{name:'Try again',exact:true}).click()}
      await expect(page.getByRole('status').filter({hasText:'Trying'})).toHaveText('Trying “Importer docs” again.')
      expect(box.retries).toEqual([{revision:2}]);await expect(page.getByRole('button',{name:'Try again',exact:true})).toHaveCount(0)
      // Gaffer reports across the whole outcome when asked, and may propose pipelines; nothing is added until approved.
      const reported=await choose('Waiting for you','Export button','Decision'),report=await row(reported,'Gaffer’s report')
      await expect(report.locator('summary')).toContainText('Not asked for yet')
      await report.getByRole('button',{name:'Ask Gaffer for a report',exact:true}).click()
      await expect(report).toContainText('Nothing covers the changelog.');await expect(report.locator('summary')).toContainText('2 pipelines proposed')
      const proposals=report.getByRole('list',{name:'Proposed pipelines',exact:true})
      await expect(proposals.getByRole('listitem')).toHaveCount(2)
      await expect(proposals.getByRole('listitem').first()).toContainText('Code → PR')
      expect(box.added).toEqual([])
      await proposals.getByRole('checkbox',{name:/^Export metrics/}).uncheck()
      await report.getByRole('button',{name:'Add 1 pipeline',exact:true}).click()
      const add=page.getByRole('dialog',{name:'Add “Changelog entry”?',exact:true})
      await expect(add).toContainText('never in YOLO');await expect(add).toContainText('stops at Ready to merge')
      // It starts on the outcome's own agent, and can be given another agent, model and effort for the job.
      const agent=add.getByRole('combobox',{name:'Agent for Changelog entry',exact:true})
      await expect(agent).toHaveValue('claude');await expect(agent.getByRole('option')).toHaveText(['Claude Code','Codex'])
      await agent.selectOption('codex')
      await add.getByRole('combobox',{name:'Model for Changelog entry',exact:true}).selectOption('gpt-5-codex')
      await add.getByRole('combobox',{name:'Effort for Changelog entry',exact:true}).selectOption('low')
      // A crew can do its stages: the shipping stage goes back to the outcome's own agent, and the level this
      // machine reports for it travels with that stage.
      await add.getByText('Choose who does what',{exact:true}).click()
      await expect(add.getByRole('combobox',{name:'Standard agent for Changelog entry',exact:true})).toHaveValue('codex')
      // The pipeline's own choice went to every tier. A tier that is no longer where it started can be put back: Light
      // to the saved crew's Claude Code. A tier that is where it started offers nothing to undo.
      const lightBack=add.getByRole('button',{name:'Put the Light crew for Changelog entry back to your saved crew',exact:true})
      await expect(lightBack).toHaveText('Back to your saved crew')
      await expect(add.getByRole('button',{name:/^Put the (Heavy|Standard) crew for Changelog entry back/})).toHaveCount(0)
      await lightBack.click()
      await expect(add.getByRole('combobox',{name:'Light agent for Changelog entry',exact:true})).toHaveValue('claude');await expect(lightBack).toHaveCount(0)
      // A tier with nothing saved goes back to the pipeline's own agent, model and effort.
      const standardEffort=add.getByRole('combobox',{name:'Standard effort for Changelog entry',exact:true}),standardBack=add.getByRole('button',{name:'Put the Standard crew for Changelog entry back to the pipeline’s agent',exact:true})
      await standardEffort.selectOption('');await expect(standardBack).toHaveText('Back to the pipeline’s agent')
      await standardBack.click()
      await expect(standardEffort).toHaveValue('low');await expect(standardBack).toHaveCount(0)
      await add.getByRole('combobox',{name:'Light agent for Changelog entry',exact:true}).selectOption('claude')
      await add.getByRole('combobox',{name:'Light effort for Changelog entry',exact:true}).selectOption('low')
      await expect(add.getByText('2 stages, each in an agent session of its own.',{exact:false})).toBeVisible()
      // The light tier's backup comes from the saved crew and is said, not edited here.
      const lightSpare=add.getByRole('group',{name:'Light backup for Changelog entry',exact:true}),lightAgent=lightSpare.getByRole('combobox',{name:'Light backup agent for Changelog entry',exact:true})
      await expect(lightAgent).toHaveValue('crew');await expect(lightAgent.locator('option:checked')).toHaveText('From your crew: Codex · gpt-small')
      // It can be left off this pipeline, or replaced with a backup of this pipeline's own, and put back.
      await expect(lightSpare.getByRole('combobox')).toHaveCount(1)
      await lightAgent.selectOption('');await expect(lightSpare.getByRole('combobox')).toHaveCount(1)
      await lightAgent.selectOption('codex')
      await expect(lightSpare.getByRole('combobox',{name:'Light backup model for Changelog entry',exact:true})).toBeVisible()
      await expect(lightSpare.getByRole('combobox',{name:'Light backup effort for Changelog entry',exact:true})).toBeVisible()
      await lightAgent.selectOption('crew');await expect(lightSpare.getByRole('combobox')).toHaveCount(1)
      // A tier with nothing saved starts with no backup and can be given one here.
      await expect(add.getByRole('combobox',{name:'Standard backup agent for Changelog entry',exact:true})).toHaveValue('')
      // A stage of an added pipeline can be split into parts too; undone here, so the pipeline is added whole.
      await add.getByRole('button',{name:'Split Code of Changelog entry into parts',exact:true}).click()
      await expect(add.getByRole('group',{name:'Code parts in Changelog entry',exact:true}).getByRole('group',{name:/^Part \d of Code in Changelog entry$/})).toHaveCount(2)
      await expect(add.getByRole('button',{name:'Add pipeline',exact:true})).toBeDisabled()
      await add.getByRole('button',{name:'Do Code in Changelog entry as one stage',exact:true}).click()
      await expect(add.getByRole('button',{name:'Add pipeline',exact:true})).toBeEnabled()
      await expect(add.getByRole('group',{name:'Standard crew for Changelog entry',exact:true})).not.toContainText('Backup from your crew')
      expect(await add.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await add.screenshot({path:`${shots}/gaffer-factory-add-${width}-${theme}.png`})
      // Criteria add the Verify stage: the dialog names it, counts it and sends it on its own Heavy worker.
      await add.getByRole('button',{name:'Add a criterion',exact:true}).click()
      await add.getByRole('textbox',{name:'Criterion 1 for Changelog entry',exact:true}).fill('The entry names CSV export')
      await expect(add.getByRole('group',{name:'Changelog entry',exact:true})).toContainText('Code → PR → Verify')
      await expect(add.getByText('3 stages, each in an agent session of its own. Your criteria add the Verify stage.',{exact:true})).toBeVisible()
      await add.getByRole('button',{name:'Add pipeline',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'Added'})).toHaveText('Added “Changelog entry”. The controller is starting it.')
      expect(box.added).toEqual([{revision:7,confirmed:true,sessions:[{title:'Changelog entry',prompt:'Add a changelog entry for CSV export. Do not merge.',criteria:['The entry names CSV export'],stages:[{kind:'code',tool:'codex',model:'gpt-5-codex',effort:'low',tier:'standard'},{kind:'pr',tool:'claude',model:'',effort:'low',tier:'light',backup:{tool:'codex',model:'gpt-small'}},{kind:'verify',tool:'codex',model:'gpt-5-codex',effort:'low',tier:'heavy'}]}]}])
      await expect(reported).toContainText('pipeline 2 of 4');await expect(report.getByRole('list',{name:'Proposed pipelines',exact:true})).toHaveCount(0)
      await expect((await row(reported,'Usage and budget')).getByLabel('This outcome so far',{exact:true})).toContainText('Gaffer tokens4,884')
      expect(box.reviews).toEqual([{revision:6}])
      // The stage in hand's agent line names held work, and does not call it quiet.
      const held=reported.getByRole('region',{name:'Code stage',exact:true})
      await expect(held).toContainText(/Working in the background · stops waiting in (9|10) min/)
      if(process.env.REET_BACKGROUND_SHOTS){await mkdir(process.env.REET_BACKGROUND_SHOTS,{recursive:true});await held.screenshot({path:`${process.env.REET_BACKGROUND_SHOTS}/factory-stage-${theme}-${width}.png`})}
      // The person runs the line: they can move a pipeline on from the stage in hand without waiting for Gaffer…
      await bar.getByRole('button',{name:'Move to next stage',exact:true}).click()
      const move=page.getByRole('dialog',{name:/^Move “Export button” on to (review|test|pr)\?$/})
      await expect(move).toContainText('This is your call');await expect(move).toContainText('Nothing is merged by this.')
      // Its agent still has work running: the confirmation says moving on stops it.
      // …and that is its first sentence, naming the agent and when its turn ended.
      expect((await move.locator('p').first().textContent()).trim()).toMatch(/^Codex still has work running \(turn ended 2\d min ago\); moving on stops it\. This is your call/)
      if(process.env.REET_BACKGROUND_SHOTS){await mkdir(process.env.REET_BACKGROUND_SHOTS,{recursive:true});await move.screenshot({path:`${process.env.REET_BACKGROUND_SHOTS}/move-on-${theme}-${width}.png`})}
      // The move names the stage the person was shown, so a pipeline that left it meanwhile is not moved again.
      const seen=kinds[outcomes[0].sessions[1].stage]
      expect(box.moved).toEqual([])
      await move.getByRole('button',{name:'Move on',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'Moved'})).toHaveText('Moved “Export button” on. The controller is starting its next stage.')
      expect(box.moved).toEqual([{confirmed:true,stage:seen}])
      // …and its stage in hand shows no applied choice where none was read back.
      await expect(reported.getByRole('region',{name:/ stage$/})).toBeVisible()
      await expect(reported.getByRole('region',{name:/ stage$/})).not.toContainText('Applied')
      // …and decide, per pipeline and at any time, whether its merge waits for them.
      const line=await choose('Working','Export API','Running'),own=await row(line,'Settings for this outcome')
      const lineMerge=line.getByRole('radiogroup',{name:'Merge',exact:true})
      await lineMerge.getByRole('radio',{name:'By itself when green',exact:true}).click()
      await expect(own).toContainText('By itself when green');expect(box.modes).toEqual([{on:true}])
      await expect(own.locator('summary')).toContainText('merges by itself')
      await lineMerge.getByRole('radio',{name:'Wait for me',exact:true}).click()
      await expect(own).toContainText('Waits for you');expect(box.modes).toEqual([{on:true},{on:false}])
      // The detail says who closed each stage, how long the stage in hand has run and what its agent last reported…
      const lineStages=line.getByRole('list',{name:'Choose a stage of Export API',exact:true}).getByRole('listitem')
      await expect(lineStages.filter({hasText:'Plan'})).toContainText('moved on by you, not handed over by Gaffer')
      await expect(lineStages.filter({hasText:'Design'})).not.toContainText('moved on by you')
      const review=line.getByRole('region',{name:'Review stage',exact:true})
      // The fixture's times count back from when this script started, and the page counts from its own clock, so a
      // run that reaches here more than a minute in reads one minute more. Both are right; neither is a wait.
      await expect(review).toContainText('In this stage');await expect(review).toContainText(/4[23] min/)
      await expect(review).toContainText(/Working · last active 2[01] min ago/)
      // …and whether the agent, model and effort chosen for a stage were applied, as read back from the machine: a
      // stage on something else says what, and is never shown as confirmed.
      await expect(review).toContainText('Not as chosen. You chose the effort high; the session is on low.')
      await expect(review).toContainText('high effort')
      const pickLineStage=async n=>{await lineStages.nth(n).getByRole('button').click();if(await page.getByRole('dialog').count())await page.keyboard.press('Escape')}
      await pickLineStage(2)
      await expect(line.getByRole('region',{name:'Code stage',exact:true})).toContainText('Confirmed. The session is on gpt-coder · medium effort. The model and effort were left to the agent.')
      // A stage whose chosen effort its agent did not offer ran on the agent's default: confirmed, with the reason.
      await pickLineStage(1)
      const design=line.getByRole('region',{name:'Design stage',exact:true})
      await expect(design).toContainText("Confirmed. You chose the effort high; Claude Code does not offer it for this model here, so the session was started on the agent's default effort. The session reports opus · medium effort.")
      await expect(design).toContainText("Claude Code · opus · agent's default effort (high is not offered)")
      await expect(design).not.toContainText('Not as chosen')
      await pickLineStage(3)
      // What is left of the plan of the agent doing the stage in hand: every window, marked when one is nearly spent.
      // (An agent with no plan to read shows no line: agentAccounts.test.mjs.)
      const planLine=review.locator('dl.facts').first().locator('div').filter({hasText:'Plan left'}).locator('dd'),planChips=planLine.locator('button.strip')
      await expect(planChips.locator('.words')).toHaveText('Session 81% left · Week 12% left');await expect(planLine.locator('.chip')).toHaveClass(/low/)
      // A click on it opens every limit with its reset and the account, over the detail and inside the window.
      await planChips.click()
      const planPanel=page.getByRole('dialog',{name:'Plan limits',exact:true})
      await expect(planPanel).toContainText('Claude Code');await expect(planPanel).toContainText('Max');await expect(planPanel).toContainText('sam@example.test')
      await expect(planPanel.getByRole('meter',{name:'Week left',exact:true})).toHaveAttribute('aria-valuenow','12')
      await expect(planPanel).toContainText('Provider reading via workshop just now.')
      await page.keyboard.press('Escape');await expect(planPanel).toBeHidden()
      // …and the outcome's history is read from the activity log only when asked for, in its own row.
      const history=await row(line,'History')
      await expect(history).toContainText("A pipeline's review stage started");await expect(history).toContainText("Gaffer handed over a pipeline's code stage");await expect(history).toContainText('Export API')
      await expect(history.locator('summary')).toContainText('2 events · last')
      await history.locator('summary').click();await expect(history.getByText("A pipeline's review stage started")).toBeHidden()
      // They can tell a pipeline's agent what to do next, in their own words…
      await bar.getByRole('button',{name:'Tell the agent…',exact:true}).click()
      const tell=page.getByRole('dialog',{name:'Tell the agent of “Export API”',exact:true})
      await expect(tell.getByRole('textbox',{name:'Instruction',exact:true})).toHaveValue('')
      await expect(tell.getByRole('button',{name:'Send to the agent',exact:true})).toBeDisabled()
      await tell.getByRole('textbox',{name:'Instruction',exact:true}).fill('  Add the missing error case test.  ')
      await tell.getByRole('button',{name:'Send to the agent',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'instruction'})).toHaveText('Your instruction is with the agent of “Export API” for its next turn.')
      expect(box.told).toHaveLength(1);expect(box.told[0].text).toBe('Add the missing error case test.');expect(box.told[0].requestId).toMatch(/^[a-f0-9]{32}$/)
      // …and send it back to the stage in hand or an earlier one, with the reason. Its code stage was split into two
      // parts: a split stage is offered once, since sending back does the whole stage again from its first part.
      const piece=outcomes[0].sessions[0],at=piece.stages.findIndex(stage=>stage.kind==='code'),whole=piece.stages[at]
      piece.stages.splice(at,1,{...whole,part:'Ledger query',brief:'Write the query.'},{...whole,part:'Download button',brief:'Add the button.'});piece.stage++
      // The page reads the floor again every few seconds; the detail then shows both parts as steps of their own.
      await expect(line.getByRole('list',{name:'Choose a stage of Export API',exact:true}).getByRole('listitem')).toHaveCount(9,{timeout:20000})
      await bar.getByRole('button',{name:'Send back…',exact:true}).click()
      const back=page.getByRole('dialog',{name:'Send “Export API” back',exact:true})
      await expect(back).toContainText('Nothing already committed is undone.')
      const again=back.getByRole('combobox',{name:'Stage to do again',exact:true})
      await expect(again.getByRole('option')).toHaveText(['Plan','Design','Code','Review']);await expect(again).toHaveValue('review')
      await again.selectOption('code');await back.getByRole('textbox',{name:'Why it is going back',exact:true}).fill('The export leaks other tenants’ rows.')
      expect(await back.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await back.getByRole('button',{name:'Send back',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'Sent'})).toHaveText('Sent “Export API” back to code. The controller is starting that stage again.')
      expect(box.back).toEqual([{stage:'code',reason:'The export leaks other tenants’ rows.',confirmed:true}])
      // The fixture is shared with the passes that follow: the stage is one again for them.
      piece.stages.splice(at,2,whole);piece.stage--
      expect(w.errors).toEqual([]);expect(w.state.unexpected).toEqual([])
    } finally { await w.context.close() }
  }
  // When the machine's capabilities could not be read, Add pipelines sends every effort as chosen, the saved crew's
  // backups included: the controller starts a stage on the agent's default effort by itself when it is not offered, so
  // nothing is stripped on a guess.
  {
    const box={writes:[],merges:[],reviews:[],added:[],retries:[],moved:[],modes:[],told:[],back:[],who:[]}
    const oe='e'.repeat(32),lone={...structuredClone(outcomes[0]),revision:9,report:{text:'Nothing covers the changelog.',at:now,model:'gaffer-model',inputTokens:1,outputTokens:1,usageReported:true,proposals:[{title:'Changelog entry',prompt:'Add a changelog entry. Do not merge.',why:'No pipeline covers it.',stages:['code','pr']}]}}
    lone.sessions.length=3
    const crewWithEfforts={...savedCrew,crew:{heavy:{},standard:{},light:{tool:'claude',effort:'high',backup:{tool:'claude',model:'model-backup',effort:'high'}},updatedAt:now}}
    const routes={...routesFor(box),'/api/v2/gaffer/crew':crewWithEfforts,'/api/v2/gaffer/outcomes':{outcomes:[lone]},
      '/api/v2/terminal/machines':{status:503,json:{error:'The machines could not be read.'}},
      [`/api/v2/gaffer/outcomes/${oe}/sessions`]:request=>{box.added.push(request.postDataJSON());lone.revision++;lone.report.proposals=[];return lone}}
    const w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:machines,routes})
    watch(w,box)
    try {
      const page=w.page
      await page.goto(base+'/factory')
      const detail=page.getByRole('region',{name:'Export button',exact:true})
      await expect(detail.getByRole('heading',{name:'Export button',level:2,exact:true})).toBeVisible()
      const report=detail.locator('details.row').filter({has:page.locator('summary .label').getByText('Gaffer’s report',{exact:true})})
      if(await report.getAttribute('open')===null)await report.locator('summary').click()
      await report.getByRole('button',{name:'Add 1 pipeline',exact:true}).click()
      const add=page.getByRole('dialog',{name:'Add “Changelog entry”?',exact:true})
      // Nothing is known of the machine, so the start levels are offered rather than none.
      const effort=add.getByRole('combobox',{name:'Effort for Changelog entry',exact:true})
      await expect(effort).toBeEnabled()
      await effort.selectOption('high')
      await add.getByRole('button',{name:'Add pipeline',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'Added'})).toHaveText('Added “Changelog entry”. The controller is starting it.')
      expect(box.added).toEqual([{revision:9,confirmed:true,sessions:[{title:'Changelog entry',prompt:'Add a changelog entry. Do not merge.',stages:[{kind:'code',tool:'claude',model:'',effort:'high',tier:'standard'},{kind:'pr',tool:'claude',model:'',effort:'high',tier:'light',backup:{tool:'claude',model:'model-backup',effort:'high'}}]}]}])
    } finally { await w.context.close() }
  }
  // When the machine's report is known and leaves out the outcome's own agent, Add pipelines does not bring it back: the
  // agent list and the default are the agents the machine offers, and the pipeline is added on one of them.
  {
    const box={writes:[],merges:[],reviews:[],added:[],retries:[],moved:[],modes:[],told:[],back:[],who:[]}
    const oe='e'.repeat(32),lone={...structuredClone(outcomes[0]),revision:9,report:{text:'Nothing covers the changelog.',at:now,model:'gaffer-model',inputTokens:1,outputTokens:1,usageReported:true,proposals:[{title:'Changelog entry',prompt:'Add a changelog entry. Do not merge.',why:'No pipeline covers it.',stages:['code','pr']}]}}
    lone.sessions.length=3
    const codexOnly=[{agentId:'a1',host:'workshop',ready:true,capabilities:{...machines[0].capabilities,acpAgents:[{tool:'codex',adapter:'codex-acp',state:'available',options:[{id:'effort',category:'thought_level',values:['default','low','high']}]}]}}]
    const routes={...routesFor(box),'/api/v2/gaffer/outcomes':{outcomes:[lone]},'/api/v2/terminal/machines':{machines:codexOnly},
      [`/api/v2/gaffer/outcomes/${oe}/sessions`]:request=>{box.added.push(request.postDataJSON());lone.revision++;lone.report.proposals=[];return lone}}
    const w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:machines,routes})
    watch(w,box)
    try {
      const page=w.page
      await page.goto(base+'/factory')
      const detail=page.getByRole('region',{name:'Export button',exact:true})
      await expect(detail.getByRole('heading',{name:'Export button',level:2,exact:true})).toBeVisible()
      const report=detail.locator('details.row').filter({has:page.locator('summary .label').getByText('Gaffer’s report',{exact:true})})
      if(await report.getAttribute('open')===null)await report.locator('summary').click()
      await report.getByRole('button',{name:'Add 1 pipeline',exact:true}).click()
      const add=page.getByRole('dialog',{name:'Add “Changelog entry”?',exact:true})
      const agent=add.getByRole('combobox',{name:'Agent for Changelog entry',exact:true})
      // The machine does not report Claude Code, so it is not offered and Codex, which it does report, is the default.
      await expect(agent.locator('option')).toHaveText(['Codex'])
      await expect(agent).toHaveValue('codex')
      await add.getByRole('button',{name:'Add pipeline',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'Added'})).toHaveText('Added “Changelog entry”. The controller is starting it.')
      expect(box.added).toEqual([{revision:9,confirmed:true,sessions:[{title:'Changelog entry',prompt:'Add a changelog entry. Do not merge.',stages:[{kind:'code',tool:'codex',model:'',tier:'standard'},{kind:'pr',tool:'codex',model:'',tier:'light',backup:{tool:'codex',model:'gpt-small'}}]}]}])
    } finally { await w.context.close() }
  }
  // A backup on an agent no tier starts on has that agent's models, and the levels the chosen model takes, though the
  // agent's chat describes a shorter list.
  {
    const box={writes:[],merges:[],reviews:[],added:[],retries:[],moved:[],modes:[],told:[],back:[],who:[]}
    const lone={...structuredClone(outcomes[0]),revision:9,report:{text:'Nothing covers the changelog.',at:now,model:'gaffer-model',inputTokens:1,outputTokens:1,usageReported:true,proposals:[{title:'Changelog entry',prompt:'Add a changelog entry. Do not merge.',why:'No pipeline covers it.',stages:['code','pr']}]}}
    lone.sessions.length=3
    const chat=(tool,adapter,values)=>({tool,adapter,state:'available',options:[{id:'effort',category:'thought_level',values}]})
    const two=[{agentId:'a1',host:'workshop',ready:true,capabilities:{...machines[0].capabilities,acpAgents:[chat('claude','claude-agent-acp',['low','high']),chat('antigravity','agy',['low','medium','high'])]}}]
    const listed={claude:[{id:'sonnet',provider:''}],antigravity:[{id:'gemini-deep',provider:'',name:'Gemini Deep',efforts:['low','max']},{id:'gemini-plain',provider:'',name:'Gemini Plain',efforts:[]}]}
    const routes={...routesFor(box),'/api/v2/gaffer/outcomes':{outcomes:[lone]},'/api/v2/terminal/machines':{machines:two},'/api/v2/gaffer/crew':{...savedCrew,crew:{heavy:{},standard:{},light:{}}},
      '/api/v2/machines/a1/models':request=>({state:'listed',models:listed[new URL(request.url()).searchParams.get('tool')],more:false,source:'list',version:'1',fetchedAt:now,checkedAt:now,reason:'',sentence:''})}
    const w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:machines,routes})
    watch(w,box)
    try {
      const page=w.page
      await page.goto(base+'/factory')
      const detail=page.getByRole('region',{name:'Export button',exact:true})
      await expect(detail.getByRole('heading',{name:'Export button',level:2,exact:true})).toBeVisible()
      const report=detail.locator('details.row').filter({has:page.locator('summary .label').getByText('Gaffer’s report',{exact:true})})
      if(await report.getAttribute('open')===null)await report.locator('summary').click()
      await report.getByRole('button',{name:'Add 1 pipeline',exact:true}).click()
      const add=page.getByRole('dialog',{name:'Add “Changelog entry”?',exact:true})
      await add.locator('details.crew > summary').click()
      await add.getByRole('combobox',{name:'Standard backup agent for Changelog entry',exact:true}).selectOption('antigravity')
      const model=add.getByRole('combobox',{name:'Standard backup model for Changelog entry',exact:true}),effort=add.getByRole('combobox',{name:'Standard backup effort for Changelog entry',exact:true})
      await expect(model.locator('option',{hasText:'Gemini Deep'})).toHaveCount(1)
      await model.selectOption('gemini-deep')
      await expect(effort.locator('option')).toHaveText(['Default effort','Low','Max'])
      await model.selectOption('gemini-plain')
      await expect(effort.locator('option')).toHaveText(['No effort setting'])
    } finally { await w.context.close() }
  }
  // From the list itself, on a phone: a running pipeline's card links to its session, a finished outcome's card puts it
  // away, and several finished outcomes go in one press.
  {
    const box={writes:[],merges:[],reviews:[],added:[],retries:[],moved:[],modes:[],told:[],back:[],who:[]}
    const done=(id,title)=>({...structuredClone(outcomes[1]),id:id.repeat(32),objective:`Tidy ${title}.`,sessions:[{...structuredClone(outcomes[1].sessions[0]),title}]})
    const list=[structuredClone(outcomes[0]),done('c','Importer logs'),done('b','Importer docs'),done('9','Importer tests')]
    // One nothing follows whose worker still runs waits for the person: it is not among the finished ones.
    const left=done('8','Importer cache');Object.assign(left.sessions[0],{state:'unfollowed',sessionId:'s8',sessionState:'running'});list.push(left)
    const routes={...routesFor(box),'/api/v2/gaffer/outcomes':()=>({outcomes:list})}
    for(const record of list.slice(1))routes[`/api/v2/gaffer/outcomes/${record.id}/archive`]=()=>{box.writes.push(`archive ${record.id[0]}`);record.archivedAt=now;record.revision++;return record}
    const w=await openWorkspace(browser,{width:390,height:844,terminalMachines:machines,routes})
    try {
      const page=w.page
      await page.goto(base+'/factory')
      await page.getByRole('button',{name:/^Working/}).click()
      await expect(page.getByRole('link',{name:'Open the session for Export API',exact:true})).toHaveAttribute('href','/sessions?agent=a1&session=s1')
      // A pipeline of an outcome that is still on the line offers no putting away.
      await expect(page.getByRole('region',{name:'Working',exact:true}).getByRole('button',{name:/^Archive outcome/})).toHaveCount(0)
      await page.getByRole('button',{name:/^Finished or stopped/}).click()
      const finished=page.getByRole('region',{name:'Finished or stopped',exact:true})
      await expect(finished.getByRole('button',{name:'Archive all 3 finished outcomes',exact:true})).toBeVisible()
      await finished.getByRole('button',{name:'Archive outcome: Tidy Importer logs.',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'Archived'})).toContainText('Show archived outcomes to bring it back.')
      expect(box.writes).toEqual(['archive c'])
      await expect(finished.locator('article.item')).toHaveCount(2)
      await page.screenshot({path:`${shots}/list-actions-390.png`,fullPage:true})
      await finished.getByRole('button',{name:'Archive all 2 finished outcomes',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'Archived 2 finished outcomes.'})).toBeVisible()
      expect(box.writes).toEqual(['archive c','archive b','archive 9'])
      await expect(finished.locator('article.item')).toHaveCount(0)
    } finally { await w.context.close() }
  }
  // A pipeline whose later stage could not start waits for the person: it is counted, keeps the pull request it opened, and
  // holds its outcome back from "Archive all" until it is put away itself. One the person stopped is finished.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const wide=width>=1100,box={writes:[],checks:0},note='The merge stage was not started: That agent isn’t installed on that machine.',pr='https://github.com/acme/importer/pull/31'
    const run=(id,title,extra)=>({...structuredClone(outcomes[1]),id:id.repeat(32),objective:`Tidy ${title}.`,sessions:[{...structuredClone(outcomes[1].sessions[0]),title,...extra}]})
    const held=stages=>({state:'unfollowed',note,sessionId:'',conversationId:'',stage:3,stages:[...structuredClone(outcomes[1].sessions[0].stages.slice(0,3)),st('merge','claude','','pending')],...stages})
    const refused=run('8','Importer cache',held()),put=run('9','Importer logs'),plain=run('b','Importer docs')
    put.sessions.push({...structuredClone(refused.sessions[0]),key:'b',title:'Importer notes',archivedAt:now})
    const unsure=run('c','Importer tests',held({unsureRequest:'q',note:'reet cannot tell whether it started.'})),merge=run('7','Importer totals',{...held(),state:'ready_to_merge',note:'Ready to merge. Nothing merges until you approve it.',sessionId:'s4'})
    const list=[refused,put,plain,unsure,merge],health={serverNow:now,machines:[{agentId:'a1',host:'workshop',state:'connected'}]}
    const routes={...routesFor(box),'/api/v2/gaffer/outcomes':()=>({outcomes:list}),'/api/v2/machines/health':()=>health,
      // The launch was refused after its outcome was stopped, and so was the merge once it was approved.
      [`/api/v2/gaffer/outcomes/${unsure.id}/sessions/a/check`]:()=>{box.checks++;Object.assign(unsure.sessions[0],{state:'cancelled',unsureRequest:undefined,note:'The machine started no session from that launch.'});unsure.state='stopped';unsure.revision++;return unsure},
      [`/api/v2/gaffer/outcomes/${merge.id}/sessions/a/merge`]:()=>{Object.assign(merge.sessions[0],{state:'advancing',mergeApproved:true,note:'You approved the merge.'});merge.revision++;return structuredClone(merge)}}
    for(const record of list)routes[`/api/v2/gaffer/outcomes/${record.id}/archive`]=()=>{box.writes.push(record.id[0]);record.archivedAt=now;record.revision++;return record}
    const w=await openWorkspace(browser,{width,height:width<500?844:1100,theme,touch:!wide,terminalMachines:machines,routes})
    try {
      const page=w.page,status=page.getByRole('status'),bar=page.getByRole('group',{name:'What do you want to do?',exact:true}),waits=page.getByRole('region',{name:'What is waiting',exact:true})
      const card=page.locator(`#pipeline-${refused.id}-a`),link=waits.getByRole('link',{name:/^Open pull request acme\/importer#31/})
      await page.goto(base+'/factory')
      await expect(page.getByRole('region',{name:'Waiting for you',exact:true}).locator('[id^="pipeline-"]')).toHaveCount(3)
      await expect(card).toContainText('Failed')
      // Beside the detail the list leaves the reason and the button to it.
      if(!wide){await expect(card).toContainText(note);await expect(card.getByRole('button',{name:'Try again',exact:true})).toBeVisible()}
      else await expect(page.getByRole('complementary',{name:'Projects'})).toContainText('3 waiting · 0 working')
      expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      await page.screenshot({path:`${shots}/refused-list-${width}-${theme}.png`,fullPage:true})
      await page.getByRole('button',{name:/^Finished or stopped/}).click()
      await page.getByRole('button',{name:'Archive all 2 finished outcomes',exact:true}).click()
      await expect(status.filter({hasText:'Archived 2 finished outcomes.'})).toBeVisible();expect(box.writes).toEqual(['9','b'])
      await expect(card).toBeVisible()
      // Its pull request is one press away, whether its machine is there or not.
      await page.goto(`${base}/factory?pipeline=${refused.id}.a`)
      await expect(waits).toContainText(note);await expect(link).toHaveAttribute('href',pr);await expect(bar.getByRole('button',{name:'Try again',exact:true})).toBeVisible()
      // One filled button: the way on, not the way to put it away.
      await expect(page.getByRole('group',{name:'What do you want to do?',exact:true}).locator('button.primary')).toHaveText('Try again')
      await page.screenshot({path:`${shots}/refused-detail-${width}-${theme}.png`,fullPage:true})
      health.machines[0].state='disconnected';await page.reload()
      await expect(waits).toContainText('workshop is not connected');await expect(link).toHaveAttribute('href',pr)
      health.machines[0].state='connected'
      // A check that finds nothing started does not say that it did.
      await page.goto(`${base}/factory?pipeline=${unsure.id}.a`)
      await bar.getByRole('button',{name:'Check the machine',exact:true}).click()
      await expect(status.filter({hasText:'“Importer tests”'})).toHaveText('“Importer tests”: The machine started no session from that launch.');expect(box.checks).toBe(1)
      // What an approval said goes once the pipeline is stopped.
      await page.goto(`${base}/factory?pipeline=${merge.id}.a`)
      await bar.getByRole('button',{name:/^Approve the merge…/}).click()
      await page.getByRole('dialog',{name:'Merge “Importer totals”?',exact:true}).getByRole('button',{name:'Approve merge',exact:true}).click()
      const said=status.filter({hasText:'Merge approved for “Importer totals”.'});await expect(said).toBeVisible()
      Object.assign(merge.sessions[0],{state:'cancelled',sessionId:'',note:'Not started: this outcome was stopped first.'});merge.state='stopped';merge.revision++
      await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')))
      await expect(said).toHaveCount(0)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // An outcome of four that is being started: one works, one's microVM is cloning, one waits for its turn to make one, and
  // one starts on the machine itself, which has no steps.
  const fourStarting=(id,at)=>{
    const piece=(key,title,state,note,extra)=>({key,title,prompt:'p',state,note,updatedAt:at,stage:0,stages:['code','review','test','pr','merge'].map(kind=>st(kind,'claude','','pending')),...extra})
    const record={...structuredClone(outcomes[0]),id,revision:2,state:'starting',eachInVm:true,decisions:[],report:undefined,createdAt:at-48000,sessions:[
      piece('a','Export API','following','The code stage is under way.',{sessionId:'s1',conversationId:'1'.repeat(32)}),
      piece('b','Export button','waiting',"Making this pipeline's microVM…",{vm:{host:'a1',name:'vm-42e0',state:'preparing',repo:'eyupio/billing',steps:stepsAt('code')}}),
      piece('c','Export docs','waiting','Waiting for its turn to make a microVM.'),
      piece('d','Export help','starting','Starting the session…'),
    ]}
    record.sessions[0].stages[0].state='running'
    return record
  }
  // The second computer's clock is an hour fast, the third's an hour slow.
  for(const [width,theme,off] of [[1440,'light',0],[390,'dark',3600000],[390,'light',-3600000],[1440,'dark',0]]){
    const wide=width>=1100,first=!off&&theme==='light',at=Date.now(),reads=[],id='7'.repeat(32),record=fourStarting(id,at),[,button,docs,help]=record.sessions
    // The first server says its time 1.5 s late in every other answer. `wait` is what an answer of the outcomes waits for.
    let goalReads=0,wait=()=>{}
    const w=await openWorkspace(browser,{width,height:width<500?844:1100,theme,touch:width<500,terminalMachines:[{agentId:'a1',host:'workshop',ready:true,capabilities:{}}],routes:{...routesFor({who:[]}),
      '/api/v2/gaffer/goals':()=>({goals:[],readAt:Date.now()-(first&&goalReads++%2?1500:0)}),'/api/v2/gaffer/outcomes':async()=>{reads.push(Date.now());await wait();return {outcomes:[record]}}}})
    // When the page read its machines.
    const rails=[];w.page.on('request',request=>{if(request.url().endsWith('/api/v2/project-groups'))rails.push(Date.now())})
    if(off)await w.page.addInitScript(by=>{const real=Date.now;Date.now=()=>real()+by},off)
    try {
      const page=w.page,item=key=>page.locator(`#pipeline-${id}-${key}`),card=item('b'),line=card.locator('.start-line'),said=line.locator('.said'),parts=line.locator('.bar > span')
      const opener=name=>page.getByRole('button',{name,exact:true}),fits=async()=>expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      const isStarting=async chip=>{await expect(chip).toHaveText('Starting');expect(await chip.evaluate(el=>{const own=getComputedStyle(el).color;el.style.color='var(--status-starting)';const token=getComputedStyle(el).color;el.style.color='';return own===token})).toBe(true)}
      await page.goto(base+'/factory')
      await expect(page.getByText('0 waiting for you · 4 working · 0 finished',{exact:true})).toBeVisible()
      await page.getByRole('button',{name:/^Working/}).click()
      await isStarting(card.locator('.chip'))
      await expect(parts).toHaveClass([/^done/,/^running/,/^waiting/,/^waiting/])
      await expect(said).toHaveText(/^Cloning eyupio\/billing from GitHub… · 0:(2[789]|3\d)$/)
      await expect(card).not.toContainText('Making this pipeline')
      await expect(card.getByRole('list')).toHaveCount(0)
      // One that has no steps says what it waits for or does, and has no empty bar.
      await expect(item('c').locator('.chip')).toHaveText('Waiting its turn');await expect(item('c')).toContainText('Waiting for its turn to make a microVM.')
      await isStarting(item('d').locator('.chip'));await expect(item('d')).toContainText('Starting the session…')
      await expect(page.locator('.start-line')).toHaveCount(1)
      await fits()
      await page.screenshot({path:`${shots}/starting-${width}-${theme}.png`,fullPage:true})
      if(first){
        // A read whose answer is slow is not read over. The clock runs on meanwhile, and never goes back: not by a time
        // that is said late, nor by what the answer took, nor when the machines are read, 15 s after the last time.
        const seen=[],look=async until=>{do{const [m,s]=(await said.textContent()).slice(-4).split(':');seen.push(m*60+ +s);await page.waitForTimeout(200)}while(Date.now()<until)}
        await look(rails[0]+8000)
        const before=reads.length;let answer;const held=new Promise(done=>{answer=done});wait=()=>held
        await expect.poll(()=>reads.length).toBeGreaterThan(before)
        const open=reads.length,from=seen.length;await look(rails[0]+16500)
        expect(rails.length).toBe(2);expect(reads.length).toBe(open);expect(seen.at(-1)-seen[from]).toBeGreaterThanOrEqual(5)
        wait=()=>{};answer();await look(Date.now()+3000)
        expect(reads.length).toBeGreaterThan(open);expect(seen).toEqual(seen.toSorted((a,b)=>a-b))
        // The reads between the usual ones are quiet: slow ones do not draw the bar at the top of the page.
        wait=()=>new Promise(done=>setTimeout(done,600))
        const bars=[];for(let n=0;n<8;n++){const last=reads.length;await expect.poll(()=>reads.length,{intervals:[50]}).toBeGreaterThan(last);await page.waitForTimeout(400);bars.push(await page.locator('.progress').evaluate(el=>el.classList.contains('visible')))}
        expect(bars).toContain(true);expect(bars.filter(shown=>!shown).length).toBeGreaterThanOrEqual(4)
        wait=()=>{}
      }
      if(wide){
        // The whole card opens the pipeline. Its name has the sentence, and not the clock, which would be read out each second.
        await parts.first().click()
        await expect(opener('Starting: Export button. Cloning eyupio/billing from GitHub…')).toHaveAttribute('aria-pressed','true')
        await isStarting(page.getByRole('region',{name:'Export button',exact:true}).locator('.name .chip'))
        await expect(opener('Waiting its turn: Export docs. Waiting for its turn to make a microVM.')).toBeVisible();await expect(opener('Starting: Export help. Starting the session…')).toBeVisible()
        await expect(opener('Running: Export API')).toBeVisible()
      }
      // The bar moves, but not for someone who asked for less motion.
      const moving=()=>card.evaluate(el=>el.getAnimations({subtree:true}).filter(one=>one.playState==='running').length)
      expect(await moving()).toBe(1)
      await page.emulateMedia({reducedMotion:'reduce'});expect(await moving()).toBe(0);await page.emulateMedia({reducedMotion:null})
      // The time between reads: two seconds while something is starting.
      const gaps=async count=>{const from=reads.length;await expect.poll(()=>reads.length,{timeout:20000}).toBeGreaterThan(from+count);return reads.slice(from+1).map((time,n)=>time-reads[from+n])}
      if(first)expect(Math.max(...await gaps(3))).toBeLessThanOrEqual(2500)
      // The next step, on a phone with a name that takes more than its line; then another try, which has no microVM yet.
      button.vm.steps=stepsAt('skills')
      await expect(said).toHaveText(/^Fetching your skills… · 0:0\d$/);await expect(parts).toHaveClass([/^done/,/^done/,/^running/,/^waiting/])
      Object.assign(button.vm,{repo:`eyupio/${'billing-exports-'.repeat(5)}`,steps:stepsAt('code')})
      await expect(said).toContainText('billing-exports-')
      expect(await said.evaluate(el=>el.scrollWidth<=el.clientWidth&&el.getBoundingClientRect().height>2*parseFloat(getComputedStyle(el).fontSize))).toBe(true);await fits()
      // Put back in line with its microVM made, it says why and has nothing at work.
      const making=button.note,paused='Paused: you paused the Factory queue. This starts by itself after you resume it.'
      Object.assign(button,{place:'waiting',note:paused,vm:{...button.vm,state:'ready',steps:[...stepsAt('agent').slice(0,3),{name:'agent',state:'waiting'}]}})
      await expect(card.locator('.chip')).toHaveText('Waiting its turn');await expect(card).toContainText(paused);await expect(line).toHaveCount(0);await fits()
      if(wide)await expect(opener('Waiting its turn: Export button. '+paused)).toBeVisible()
      await page.screenshot({path:`${shots}/paused-${width}-${theme}.png`,fullPage:true})
      Object.assign(button,{place:'',note:making,vm:{host:'a1',state:'preparing',repo:'eyupio/billing',steps:stepsAt('machine',{began:Date.now()})}})
      await expect(said).toHaveText(/^Starting a reet microVM on workshop… · 0:0\d$/)
      if(first){
        // Home says the same of it, in its row and in the row's glance.
        await page.goto(base+'/')
        const row=page.getByRole('region',{name:'Factory, working without you',exact:true}).getByRole('link',{name:/^Export button, starting: Code · 1 of 5/})
        await isStarting(row.locator('.chip'));await row.focus()
        await isStarting(page.getByRole('group',{name:'Details for Export button',exact:true}).locator('.chip'))
        await page.goto(base+'/factory')
      }
      // Once every one has its session or only waits, the page reads as seldom as before. A sentence that only repeats the
      // chip is not said again.
      for(const one of [button,help])Object.assign(one,{state:'following',sessionId:'s2',note:'The code stage is under way.'})
      docs.note='Waiting its turn.'
      await expect(card.locator('.chip')).toHaveText('Running');await expect(page.locator('.start-line')).toHaveCount(0)
      if(wide){await expect(opener('Waiting its turn: Export docs')).toBeVisible();await expect(item('c')).not.toContainText('Waiting its turn.')}
      if(first)expect(Math.min(...await gaps(2))).toBeGreaterThanOrEqual(4500)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // The one that is chosen shows all the steps of its start, and what its agent will be told first.
  for(const [width,theme] of [[1440,'light'],[390,'light'],[390,'dark'],[1440,'dark']]){
    const wide=width>=1100,first=wide&&theme==='light',id='8'.repeat(32),record=fourStarting(id,Date.now()),[,button,docs,help]=record.sessions,box={reads:0,stops:[],retries:0}
    const told='Add an Export CSV button to the billing page, beside the filter of its dates. It calls the new endpoint and shows progress while the file is made.\n\nKeep the <table> as it is, and say so plainly when there is nothing to export.\n\n- Use the button that the page has.\n- Do not merge.'
    const refused="GitHub has no eyupio/billing that workshop's sign-in can read.",missing='Not started: Claude Code is not installed on vm-42e0.',busy='That outcome changed. Reload it before trying again.'
    button.prompt=told
    const making={state:'waiting',note:button.note},moves=(vm,over)=>Object.assign(button,over,{vm:{...button.vm,...vm}})
    const w=await openWorkspace(browser,{width,height:width<500?844:1100,theme,touch:width<500,terminalMachines:[{agentId:'a1',host:'workshop',ready:true,capabilities:{}}],routes:{...routesFor({who:[]}),
      '/api/v2/gaffer/goals':()=>({goals:[],readAt:Date.now()}),'/api/v2/gaffer/outcomes':()=>{box.reads++;return {outcomes:[record]}},
      // The first press, and on a phone the first three, comes after a change that the page has not read. A stop leaves what has not begun as the server says it.
      [`/api/v2/gaffer/outcomes/${id}/stop`]:request=>{box.stops.push(request.postDataJSON());if(box.stops.length<=(wide?1:3))return {status:409,json:{error:busy}};record.state='stopped';for(const one of [button,docs,help])Object.assign(one,{state:'cancelled',note:'Not started: this outcome was stopped first.'});return record},
      // One whose microVM is there has only its agent to start again; another gets a new one, from the first step.
      [`/api/v2/gaffer/outcomes/${id}/sessions/b/retry`]:()=>{box.retries++;moves(button.vm.state==='ready'?{steps:stepsAt('agent')}:{state:'preparing',note:'',steps:stepsAt('machine',{began:Date.now()})},making);return record}}})
    try {
      const page=w.page,region=name=>page.getByRole('region',{name,exact:true}),detail=region('Export button'),band=region('Getting ready for Code'),off=region('Code did not start'),steps=page.locator('.start-steps').getByRole('listitem')
      const brief=region('What Claude Code will be told first'),text=brief.locator('.text'),lines=()=>text.evaluate(el=>Math.round(el.getBoundingClientRect().height/parseFloat(getComputedStyle(el).lineHeight)))
      const fits=async()=>expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(width),stops=band.getByRole('button',{name:'Stop starting sessions',exact:true})
      const at=async(i,state,mark,name,sentence,time)=>{const step=steps.nth(i);await expect(step).toHaveClass(new RegExp(`^${state}\\b`));if(mark)await expect(step.locator('.mark')).toHaveText(mark);else await expect(step.locator('.mark .status-tick')).toBeVisible();await expect(step.locator('.name')).toHaveText(name);await expect(step.locator('.text')).toHaveText(sentence);if(time)await expect(step.locator('.time')).toHaveText(time);else await expect(step.locator('.time')).toHaveCount(0)}
      // Where each step and its parts are, and the bar of one that is not at work: how long it is, and its colour.
      const places=()=>steps.evaluateAll(all=>all.map(step=>{const at=item=>{const {x,y,width,height}=item.getBoundingClientRect();return {x:Math.round(x),y:Math.round(y),right:Math.round(x+width),bottom:Math.round(y+height)}},bar=step.querySelector('.bar'),rest=getComputedStyle(step,'::after')
        return {step:at(step),mark:at(step.querySelector('.mark')),name:at(step.querySelector('.name')),text:at(step.querySelector('.text')),bar:bar&&at(bar),rest:rest.content==='none'?null:{long:Math.round(parseFloat(rest.width)),high:rest.height,colour:rest.backgroundColor}}}))
      const token=name=>page.evaluate(name=>{const probe=document.body.appendChild(document.createElement('i'));probe.style.color=`var(${name})`;const {color}=getComputedStyle(probe);probe.remove();return color},name)
      await page.goto(`${base}/factory?pipeline=${id}.b`)
      await expect(band).toBeVisible();await page.evaluate(()=>document.fonts.ready)
      await expect(steps).toHaveCount(4)
      await at(0,'done','','Machine','vm-42e0 is running on workshop','21 s')
      await at(1,'running','2','Code','Cloning eyupio/billing from GitHub…',/^0:(2[789]|3\d)$/)
      await at(2,'waiting','3','Skills','Fetch your skills')
      await at(3,'waiting','4','Agent','Start Claude Code')
      // It is directly under the stages, and says in their place what the page said of it in one sentence.
      const stages=await detail.getByRole('list',{name:'Choose a stage of Export button',exact:true}).boundingBox(),place=await band.boundingBox()
      expect(place.y-stages.y-stages.height).toBeGreaterThan(0);expect(place.y-stages.y-stages.height).toBeLessThanOrEqual(24)
      await expect(detail).not.toContainText('Nothing is needed from you.');await expect(detail).not.toContainText(making.note)
      await expect(detail.locator('.meta')).toHaveText(/[AP]M · the controller is starting sessions$/)
      await expect(band.getByText('Later stages reuse this microVM',{exact:true})).toBeVisible();await expect(band.getByText('The controller carries on if you close this page.',{exact:true})).toBeVisible()
      await fits()
      for(const part of [band,brief])expect((await contrastOf(part)).least).toBeGreaterThanOrEqual(4.5)
      await page.screenshot({path:`${shots}/band-${width}-${theme}.png`,fullPage:true})
      const seen=await places(),tops=seen.map(({step})=>step.y),lefts=seen.map(({step})=>step.x)
      if(wide){
        // Four columns of one width on one line: the mark, the name and the time, then the bar across, then the sentence.
        expect(new Set(tops).size).toBe(1);expect(lefts).toEqual(lefts.toSorted((a,b)=>a-b));expect(new Set(lefts).size).toBe(4)
        const wides=seen.map(({step})=>step.right-step.x);expect(Math.max(...wides)-Math.min(...wides)).toBeLessThanOrEqual(1)
        expect(new Set(seen.map(({text})=>text.y)).size).toBe(1)
        const {step,mark,name,bar,text}=seen[1]
        expect([bar.x,bar.right,text.x]).toEqual([step.x,step.right,step.x]);expect(mark.x).toBe(step.x);expect(name.x).toBeGreaterThan(mark.right);expect(bar.y).toBeGreaterThanOrEqual(mark.bottom);expect(text.y).toBeGreaterThanOrEqual(bar.bottom)
        // One that is done has a full bar, and one to come an empty one.
        const [good,empty]=[await token('--good'),await token('--line-soft')]
        expect(seen.map(({rest})=>rest)).toEqual([good,null,empty,empty].map((colour,i)=>colour&&{long:wides[i],high:'4px',colour}))
      }else{
        // One under the other, without the names, which are still read out. Every button is large enough for a finger.
        expect(tops).toEqual(tops.toSorted((a,b)=>a-b));expect(new Set(tops).size).toBe(4);expect(new Set(lefts).size).toBe(1);expect(seen.map(({rest})=>rest)).toEqual([null,null,null,null])
        for(const {name} of seen)expect(name.right-name.x).toBeLessThanOrEqual(1)
        const read=await band.getByRole('list').ariaSnapshot();for(const name of ['Machine','Code','Skills','Agent'])expect(read).toMatch(new RegExp(`listitem.*: ${name}`))
        for(const one of [stops,brief.getByRole('button',{name:'Read the whole brief',exact:true})])expect((await one.boundingBox()).height).toBeGreaterThanOrEqual(44)
      }
      // The brief is there in three lines, none of them blank. All of it opens, as it was written, and a read of the page
      // leaves it open.
      const short=told.replaceAll('\n\n','\n');expect(await lines()).toBe(3);expect(await text.innerText()).toBe(short)
      const added=brief.getByText('reet adds what the Code stage covers and when to stop.',{exact:true}),more=brief.getByRole('button')
      await expect(added).toHaveCount(0);await expect(more).toHaveText('Read the whole brief');await expect(more).toHaveAttribute('aria-expanded','false');await more.click()
      await expect(added).toBeVisible();await expect(more).toHaveText('Show less');await expect(more).toHaveAttribute('aria-expanded','true')
      expect(await text.innerText()).toBe(told);expect(await text.evaluate(el=>el.scrollHeight<=el.clientHeight+1)).toBe(true);await fits()
      const reads=box.reads;await expect.poll(()=>box.reads).toBeGreaterThan(reads+1);await expect(more).toHaveText('Show less')
      await more.click();await expect(added).toHaveCount(0);expect(await lines()).toBe(3);expect(await text.innerText()).toBe(short)
      // One line of the page says each step once, whatever its clock and the reads do. It is there for as long as the pipeline
      // is chosen: a line that comes with its text is not read out.
      const said=detail.getByRole('status'),heard=async()=>{expect(await page.evaluate(()=>window.said.isConnected),'the same line').toBe(true);return page.evaluate(()=>window.heard.splice(0))}
      await expect(said).toHaveCount(1);await expect(said).toHaveText('Cloning eyupio/billing from GitHub…')
      await said.evaluate(el=>{window.said=el;window.heard=[];new MutationObserver(()=>window.heard.push(el.textContent)).observe(el,{childList:true,characterData:true,subtree:true})})
      if(first){
        // Nothing moves as one step gives way to the next.
        const calm=async()=>[(await band.boundingBox()).height,(await places()).map(({step,mark,name:{x,y},text})=>({step,mark,name:{x,y},text}))]
        const still=await calm(),from=box.reads;await expect.poll(()=>box.reads).toBeGreaterThan(from+1);expect(await heard()).toEqual([])
        const slow=name=>{const all=stepsAt(name,{began:Date.now()-148000});all[0].ended+=100000;all[1].began+=100000;all[1].ended+=100000;all[2].began+=100000;return all}
        // A step that took over a minute may have a time of two lines, which stays clear of the bar.
        for(const [name,began] of [['skills',48000],['agent',48000],['skills',148000],['machine',5000],['code',48000]]){
          button.vm.steps=began===148000?slow(name):stepsAt(name,{began:Date.now()-began});await expect(steps.nth(['machine','code','skills','agent'].indexOf(name))).toHaveAttribute('aria-current','step')
          if(began===148000){
            await expect(steps.first().locator('.time')).toHaveText('2 min 1 s')
            const [time,text]=await Promise.all(['.time','.text'].map(part=>steps.first().locator(part).boundingBox()));expect(time.y+time.height).toBeLessThanOrEqual(text.y-12)
          }
          expect(await calm(),name).toEqual(still)
        }
        expect(await heard()).toEqual(['Fetching your skills…','Starting Claude Code…','Fetching your skills…','Starting a reet microVM on workshop…','Cloning eyupio/billing from GitHub…'])
        // A brief that fits has no button, and one stage has no later ones.
        const rest=button.stages.splice(1);button.prompt='Add an Export CSV button.'
        await expect(more).toHaveCount(0);await expect(band.getByText('Later stages reuse this microVM',{exact:true})).toHaveCount(0)
        button.stages.push(...rest);button.prompt=told;await expect(more).toHaveCount(1)
        // The columns begin at 600 px, where a name still has room beside a time of two lines. With less the steps are rows.
        const room=()=>page.locator('.start-steps').evaluate(el=>Math.floor(el.getBoundingClientRect().width)),lined=()=>expect.poll(async()=>new Set((await places()).map(({step})=>step.y)).size)
        button.vm.steps=slow('skills');await expect(steps.first().locator('.time')).toHaveText('2 min 1 s')
        await page.setViewportSize({width:1379,height:1100});await expect.poll(room).toBe(600);await lined().toBe(1)
        expect(await steps.evaluateAll(all=>all.map(step=>{const range=document.createRange(),time=step.querySelector('.time')?.getBoundingClientRect(),{right}=step.getBoundingClientRect();range.selectNodeContents(step.querySelector('.name'));return range.getBoundingClientRect().right<=(time?.left??right)&&(time?.right??0)<=right+.5}))).toEqual([true,true,true,true])
        await page.screenshot({path:`${shots}/band-600.png`})
        await page.setViewportSize({width:1378,height:1100});await expect.poll(room).toBe(599);await lined().toBe(4)
        await page.setViewportSize({width:1440,height:1100});await lined().toBe(1);button.vm.steps=stepsAt('code');await expect(steps.nth(1)).toHaveClass(/^running/);await heard()
      }
      // The clone fails: it waits for the person, its step says why, and what there is to press is where it was. A brief that
      // was open stays open.
      await more.click();await expect(more).toHaveText('Show less')
      moves({state:'failed',note:refused,steps:stepsAt('code',{state:'failed'})},{state:'failed',note:`Not started: the pipeline's microVM could not be made. ${refused}`})
      await expect(off).toBeVisible();await expect(band).toHaveCount(0);await at(0,'done','','Machine','vm-42e0 started on workshop','21 s');await at(1,'failed','!','Code',refused,'27 s');await at(2,'waiting','3','Skills','Fetch your skills')
      expect(await heard()).toEqual([`Claude Code did not start. ${refused}`]);await expect(more).toHaveText('Show less');expect(await text.innerText()).toBe(told)
      // Closed again from the keyboard, its button keeps the focus.
      await more.focus();await page.keyboard.press('Enter');await expect(more).toHaveText('Read the whole brief');await expect(more).toBeFocused()
      const waits=await region('What is waiting').boundingBox();expect((await off.boundingBox()).y).toBeGreaterThanOrEqual(waits.y+waits.height)
      await expect(off.getByRole('button')).toHaveCount(0);await expect(off).not.toContainText('is kept with its code');await expect(off).not.toContainText('Later stages reuse this microVM');await expect(brief).toBeVisible()
      expect((await contrastOf(off)).least).toBeGreaterThanOrEqual(4.5);await fits()
      if(wide)expect((await places())[1].rest.colour).toBe(await token('--bad'))
      await page.screenshot({path:`${shots}/band-failed-${width}-${theme}.png`,fullPage:true})
      const again=page.getByRole('group',{name:'What do you want to do?',exact:true}).getByRole('button',{name:'Try again',exact:true})
      await again.click();await expect(band).toBeVisible();await expect(steps.nth(0)).toHaveClass(/^running/);for(const i of [1,2,3])await expect(steps.nth(i)).toHaveClass(/^waiting/);await expect(steps.nth(0).locator('.time')).toHaveText(/^0:0\d$/);expect(box.retries).toBe(1);expect(await heard()).toEqual(['Starting a reet microVM on workshop…'])
      // The microVM is there and its agent does not start: it is kept, and only the agent starts again.
      moves({state:'ready',steps:stepsAt('agent',{state:'failed'})},{state:'failed',note:missing})
      await expect(off).toBeVisible();await at(2,'done','','Skills','Your skills are there','4 s');await at(3,'failed','!','Agent',missing,'9 s');expect(await heard()).toEqual([`Claude Code did not start. ${missing}`])
      await expect(off.getByText('vm-42e0 is kept with its code, and Try again uses it.',{exact:true})).toBeVisible();expect((await contrastOf(off)).least).toBeGreaterThanOrEqual(4.5);await fits()
      await page.screenshot({path:`${shots}/band-kept-${width}-${theme}.png`,fullPage:true})
      // What the page says of a press that worked leaves it where it is read.
      if(!wide)await page.evaluate(()=>scrollTo(0,600))
      await again.click();await expect(band).toBeVisible();await expect(page.getByText('Trying “Export button” again.',{exact:true})).toHaveCount(1);if(!wide)expect(await page.evaluate(()=>scrollY)).toBeGreaterThan(200)
      for(const i of [0,1,2])await expect(steps.nth(i)).toHaveClass(/^done/);await expect(steps.nth(3)).toHaveClass(/^running/);expect(box.retries).toBe(2);expect(await heard()).toEqual(['Starting Claude Code…'])
      // Stop starting sessions, from the keyboard: refused, the band stays, and the page brings why into view, wherever it is
      // read, and leaves the focus; taken, it goes, and the title has the focus.
      const why=page.getByRole('alert'),kept=async()=>{await expect(why).toHaveText(busy);await expect(stops).toBeEnabled();await expect(why).toBeInViewport({ratio:1});await expect(band).toBeVisible();expect(await band.evaluate(el=>el.contains(document.activeElement))).toBe(true)}
      for(const height of wide?[1100]:[844,664]){
        await page.setViewportSize({width,height});await stops.evaluate(el=>el.scrollIntoView({block:'center'}))
        await stops.focus();if(!wide)expect(await page.evaluate(()=>scrollY)).toBeGreaterThan(200);await page.keyboard.press('Enter');await kept()
        await page.screenshot({path:`${shots}/band-refused-${width}x${height}-${theme}.png`})
      }
      // One that is in view as it comes scrolls nothing.
      if(!wide){await page.evaluate(()=>scrollTo(0,0));await stops.evaluate(el=>{el.focus({preventScroll:true});el.click()});await expect.poll(()=>box.stops.length).toBe(3);await kept();expect(await page.evaluate(()=>scrollY)).toBe(0)}
      if(first){
        await stops.focus();await page.keyboard.press('Enter')
        await expect(page.getByText('Stopped. Sessions not yet started stay unstarted; the ones already started keep running.',{exact:true})).toBeVisible()
        await expect(band).toHaveCount(0);await expect(detail.getByRole('heading',{name:'Export button',level:2,exact:true})).toBeFocused();expect(box.stops).toEqual([{revision:2},{revision:2}])
        record.state='starting';Object.assign(help,{state:'starting',note:'Starting the session…'});Object.assign(button,making);await expect(band).toBeVisible()
      }
      // Once its session is there the band is gone, and it takes the keyboard's place on the page with it no more than that.
      await stops.focus();Object.assign(button,{state:'following',sessionId:'s2',conversationId:'2'.repeat(32),note:'The code stage is under way.'})
      await expect(band).toHaveCount(0);await expect(brief).toHaveCount(0);await expect(detail.getByRole('heading',{name:'Export button',level:2,exact:true})).toBeFocused()
      expect((await heard()).at(-1)).toBe('')
      // One on the machine itself has its sentence and its brief, and no steps and no microVM.
      await page.goto(`${base}/factory?pipeline=${id}.d`);await expect(band).toBeVisible()
      await expect(band.getByText('Starting the session…',{exact:true})).toBeVisible();await expect(region('Export help').getByText('Starting the session…')).toHaveCount(1);await expect(steps).toHaveCount(0);await expect(band.getByRole('list')).toHaveCount(0)
      await expect(band).not.toContainText('microVM');await expect(stops).toBeVisible();await expect(brief).toContainText('p');await expect(brief.getByRole('button')).toHaveCount(0);await fits()
      await page.screenshot({path:`${shots}/band-machine-${width}-${theme}.png`,fullPage:true})
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // The whole way from the form: Start opens the page on the first pipeline, and what the person sees there is its start.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const id='6'.repeat(32),record=fourStarting(id,Date.now()),wide=width>=1100
    record.sessions.shift()
    const [button]=record.sessions,{vm,note}=button;let release,started=false;const read=new Promise(done=>release=done)
    const w=await openWorkspace(browser,{width,height:width<500?844:1100,theme,touch:width<500,terminalMachines:machines,routes:{...routesFor({who:[]}),
      '/api/v2/gaffer/goals':()=>({goals:[],readAt:Date.now()}),'/api/v2/gaffer/outcomes/check':{pipelines:[]},
      // The answer of Start is of before the controller took the first pipeline up.
      '/api/v2/gaffer/outcomes':async request=>{
        if(request.method()==='POST'){started=true;return {status:201,json:{...record,sessions:[{...button,vm:undefined,note:'Waiting its turn.'},...record.sessions.slice(1)]}}}
        if(started)await read
        return {outcomes:started?[record,...outcomes]:outcomes}
      }}})
    try {
      const page=w.page,outcome=page.getByRole('region',{name:'New Factory outcome',exact:true}),detail=page.getByRole('region',{name:'Export button',exact:true}),band=page.getByRole('region',{name:'Getting ready for Code',exact:true})
      await page.goto(base+'/factory')
      await page.getByRole('button',{name:'New Factory outcome',exact:true}).first().click()
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill('Ship CSV export for billing.')
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p1')
      await outcome.getByRole('button',{name:'Write the plan myself',exact:true}).click()
      await outcome.getByRole('textbox',{name:'Pipeline 1 title',exact:true}).fill('Export button')
      await outcome.getByRole('textbox',{name:'Pipeline 1 prompt',exact:true}).fill('Add the export button. Do not merge.')
      await outcome.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await startedOn(page,'Export button',`${id}.b`)
      await expect(detail).toContainText('Waiting its turn.');await expect(band).toHaveCount(0)
      button.vm=vm;button.note=note;release()
      await expect(band.getByRole('listitem')).toHaveCount(4);await expect(band).toBeInViewport({ratio:1})
      await expect(band.getByRole('listitem').nth(1)).toContainText('Cloning eyupio/billing from GitHub…')
      await expect(page.getByRole('heading',{name:'Export button',exact:true,level:2})).toBeFocused()
      if(wide)await expect(page.locator(`#pipeline-${id}-b .start-line`)).toBeInViewport()
      expect((await contrastOf(band)).least).toBeGreaterThanOrEqual(4.5)
      await page.screenshot({path:`${shots}/from-the-form-${width}-${theme}.png`})
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // What the project list has to say is said by the page: a refusal is an alert in the colour of a problem, and what works
  // after it is neither.
  {
    const refused='That project changed. Reload it before trying again.',group={id:'g1',name:'Client work',colour:'',position:0,version:1,createdAt:now,updatedAt:now}
    const w=await openWorkspace(browser,{width:1440,height:1100,terminalMachines:machines,routes:{...routesFor({who:[]}),
      '/api/v2/folder-projects/p1':{status:409,json:{error:refused}},'/api/v2/project-groups':request=>request.method()==='POST'?group:{groups:[]}}})
    try {
      const page=w.page,rail=page.getByRole('complementary',{name:'Projects'}),notice=page.locator('.notice')
      await page.goto(base+'/factory')
      await rail.getByRole('button',{name:'More for billing',exact:true}).click()
      await page.getByRole('menu',{name:'billing',exact:true}).getByRole('menuitemradio',{name:'Blue',exact:true}).click()
      await expect(page.getByRole('alert')).toHaveText(refused);await expect(notice).toHaveClass(/\bbad\b/)
      await notice.getByRole('button',{name:'Dismiss this message',exact:true}).click();await expect(notice).toHaveCount(0)
      await rail.getByRole('button',{name:'Projects menu',exact:true}).click()
      await page.getByRole('menuitem',{name:'New group',exact:true}).click()
      const dialog=page.getByRole('dialog',{name:'New group',exact:true})
      await dialog.getByLabel('Group name',{exact:true}).fill('Client work');await dialog.getByRole('button',{name:'Create group',exact:true}).click()
      await expect(notice.getByRole('status')).toHaveText('Group “Client work” is ready. Drag projects into it.');await expect(notice).not.toHaveClass(/\bbad\b/)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A finished outcome's pipelines sit in Finished or stopped, and the outcome can be archived (kept, hidden, restorable) or deleted (after a confirmation); the account's default only picks which comes first.
  for(const [width,mode] of [[1280,'archive'],[390,'delete']]){
    const box={writes:[],merges:[],reviews:[],added:[],retries:[],moved:[],modes:[],told:[],back:[],who:[]}
    const finished={...structuredClone(outcomes[1]),id:'c'.repeat(32),revision:3,objective:'Tidy the importer logs.',report:{text:'Everything is merged. '.repeat(60),at:now,proposals:[],inputTokens:1,outputTokens:1,usageReported:true},sessions:[{key:'a',title:'Importer logs',prompt:'p',state:'done',note:'Every stage is done.',sessionId:'s9',conversationId:'9'.repeat(32),updatedAt:now,stage:7,stages:line(7,false)}]}
    const list=[finished]
    const routes={...routesFor(box),'/api/v2/gaffer/outcomes':()=>({outcomes:list}),
      '/api/v2/profile':request=>{if(request.method()==='PATCH')return {user:{},profile:{}};return {user:{id:1,name:'Owner',email:'o@example.test',role:'owner'},sessionCount:1,accounts:true,profile:{theme:'system',timezone:'Europe/London',dateFormat:'',shelfView:'list',cardsExpanded:false,factoryRemoveMode:mode,hostedPrefix:'reet-',updatedAt:now}}},
      [`/api/v2/gaffer/outcomes/${'c'.repeat(32)}/archive`]:request=>{box.writes.push('archive');box.archived=request.postDataJSON();finished.archivedAt=now;finished.revision++;return finished},
      [`/api/v2/gaffer/outcomes/${'c'.repeat(32)}/restore`]:request=>{box.writes.push('restore');delete finished.archivedAt;finished.revision++;return finished},
      [`/api/v2/gaffer/outcomes/${'c'.repeat(32)}`]:request=>{if(request.method()!=='DELETE')return finished;box.deleted=new URL(request.url()).search;list.length=0;return {}}}
    const w=await openWorkspace(browser,{width,height:width<500?844:1100,terminalMachines:machines,routes})
    try {
      const page=w.page
      await page.goto(base+'/factory')
      // Finished work needs nobody: it sits in Finished or stopped, closed at first, and its header names it. With nothing
      // waiting or working, the wide screen's detail waits for a pipeline to be chosen.
      const wide=width>=1100
      await expect(page.getByText('0 waiting for you · 0 working · 1 finished',{exact:true})).toBeVisible()
      const head=page.getByRole('button',{name:/^Finished or stopped/})
      await expect(head).toHaveAttribute('aria-expanded','false');await expect(head).toContainText('Importer logs')
      if(wide)await expect(page.getByText('Nothing is waiting for you or working. Choose a pipeline in the list to see it here.',{exact:true})).toBeVisible()
      const card=page.getByRole('region',{name:'Importer logs',exact:true})
      const open=async()=>{
        if(await head.getAttribute('aria-expanded')!=='true')await head.click()
        await page.getByRole('region',{name:'Finished or stopped',exact:true}).getByRole('button',wide?{name:'Finished: Importer logs',exact:true}:{name:'Details and other actions for Importer logs',exact:true}).click()
        await expect(card.getByRole('heading',{name:'Importer logs',level:2,exact:true})).toBeVisible()
      }
      await open()
      // A finished outcome puts the next step in the bar: archive it, or delete it after the confirmation.
      const bar=page.getByRole('group',{name:'What do you want to do?',exact:true})
      await expect(bar.getByRole('button',{name:'Archive outcome',exact:true})).toHaveClass(/primary/)
      await expect(bar.getByRole('button',{name:'Delete outcome…',exact:true})).toBeVisible()
      // Gaffer's report is one of the detail's closed rows; opened, the long report is clamped until it is read in full.
      const report=card.locator('details.row').filter({has:page.locator('summary .label').getByText('Gaffer’s report',{exact:true})})
      await expect(report.locator('summary')).toContainText('written ')
      await report.locator('summary').click()
      expect(await report.locator('.report-clamp').evaluate(el=>el.getBoundingClientRect().height)).toBeLessThan(180)
      await report.getByRole('button',{name:'Read all of it',exact:true}).click()
      await expect(report.getByRole('button',{name:'Show less',exact:true})).toBeVisible()
      // Copy for your agent leads the outcome's menu. Archive and Delete follow; the account's default comes first, and Delete is marked.
      const menu=card.getByRole('button',{name:'More for this outcome',exact:true})
      await menu.click()
      await expect(card.locator('.menu ul button')).toHaveText(mode==='archive'?['Copy for your agent','Archive outcome','Delete outcome…']:['Copy for your agent','Delete outcome…','Archive outcome'])
      await expect(card.locator('.menu').getByRole('button',{name:'Delete outcome…',exact:true})).toHaveClass(/danger/)
      // Archive keeps the record: it leaves the floor and the counts, comes back on request, and can be restored.
      await card.locator('.menu').getByRole('button',{name:'Archive outcome',exact:true}).click()
      expect(box.archived).toEqual({revision:3})
      await expect(page.getByRole('status').filter({hasText:'Archived'})).toContainText('Show archived outcomes to bring it back.')
      await expect(page.getByRole('heading',{name:'Nothing on the floor.',exact:true})).toBeVisible()
      await page.getByRole('button',{name:'Show archived (1)',exact:true}).click()
      // On a wide screen the pipeline that was open comes back with its outcome. On a narrow one archiving went back to
      // the list and cleared the address, so it is opened from the list.
      if(!wide){expect(new URL(page.url()).searchParams.get('pipeline')).toBeNull();await open()}
      await expect(card.getByRole('heading',{name:'Importer logs',level:2,exact:true})).toBeVisible()
      await expect(card).toContainText('archived');if(wide)await expect(page.getByText('0 waiting for you · 0 working · 0 finished',{exact:true})).toBeVisible()
      // An archived outcome's pipeline offers no action: no bar in its detail, no request for a report, and in the list
      // only its Details.
      await expect(card.getByRole('group',{name:'What do you want to do?',exact:true})).toHaveCount(0)
      await expect(card.getByRole('button',{name:/^Ask Gaffer/})).toHaveCount(0)
      if(!wide){
        await page.getByRole('button',{name:'‹ Factory',exact:true}).click()
        if(await head.getAttribute('aria-expanded')!=='true')await head.click()
        const item=page.locator(`#pipeline-${'c'.repeat(32)}-a`)
        await expect(item.getByRole('button',{name:'Details and other actions for Importer logs',exact:true})).toBeVisible();await expect(item.getByRole('button')).toHaveCount(1)
        await item.getByRole('button',{name:'Details and other actions for Importer logs',exact:true}).click()
        await expect(card.getByRole('heading',{name:'Importer logs',level:2,exact:true})).toBeVisible()
      }
      await menu.click();await expect(card.locator('.menu ul button')).toHaveText(['Restore'])
      await card.getByRole('button',{name:'Restore',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'Restored'})).toBeVisible()
      await expect(page.getByRole('button',{name:/archived/})).toHaveCount(0)
      // Delete asks first, says what it does not touch, and names the revision it means.
      await menu.click();await card.locator('.menu').getByRole('button',{name:'Delete outcome…',exact:true}).click()
      const ask=page.getByRole('dialog',{name:'Delete “Tidy the importer logs.”?',exact:true})
      await expect(ask).toContainText('not touched');await ask.getByRole('button',{name:'Cancel',exact:true}).click()
      expect(box.deleted).toBeUndefined()
      await menu.click();await card.locator('.menu').getByRole('button',{name:'Delete outcome…',exact:true}).click()
      await page.getByRole('dialog',{name:'Delete “Tidy the importer logs.”?',exact:true}).getByRole('button',{name:'Delete outcome',exact:true}).click()
      await expect(page.getByRole('status').filter({hasText:'Deleted'})).toBeVisible()
      expect(box.deleted).toBe('?revision=5')
      await expect(page.getByRole('heading',{name:'No pipelines yet.',exact:true})).toBeVisible()
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A new installation is told what Gaffer still needs, each with the place to do it, and has no pipelines yet.
  {
    const box={writes:[],merges:[],reviews:[],added:[],retries:[],moved:[],modes:[],told:[],back:[],who:[]}
    const w=await openWorkspace(browser,{width:1280,height:1000,routes:{'/api/v2/gaffer/providers':{providers:[],presets:[],available:true,canUseLocal:true,maxProviders:12}}})
    watch(w,box)
    try {
      const page=w.page
      await page.goto(base+'/factory')
      const setup=page.getByRole('region',{name:'Set up your factory',exact:true})
      await expect(setup.getByRole('listitem')).toHaveCount(3)
      await expect(setup.getByRole('link',{name:'Add a machine',exact:true})).toHaveAttribute('href','/machines')
      await expect(setup.getByRole('link',{name:'Add a project on Home',exact:true})).toHaveAttribute('href','/')
      await expect(setup.getByRole('link',{name:'Open Gaffer settings',exact:true})).toHaveAttribute('href','/account/gaffer')
      await expect(setup).toContainText('switched on by default')
      await expect(page.getByRole('heading',{name:'No pipelines yet.',exact:true})).toBeVisible()
      await expect(page.locator('.counts')).toHaveCount(0)
      expect(box.writes).toEqual([]);expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // With no pipelines yet the page is one line and the button, at every width: no starter form, no job sheet. The button
  // opens the outcome dialog, and closing it puts the focus back on the button.
  for (const [width,height] of [[390,844],[834,1112],[1280,900]]) {
    const box={writes:[],merges:[],reviews:[],added:[],retries:[],moved:[],modes:[],told:[],back:[],who:[]}
    const w=await openWorkspace(browser,{width,height,touch:width<1100,routes:{'/api/v2/gaffer/outcomes':{outcomes:[]}}})
    watch(w,box)
    try {
      const page=w.page
      await page.goto(base+'/factory')
      const empty=page.getByRole('region',{name:'No pipelines yet.',exact:true})
      await expect(empty).toBeVisible()
      await expect(empty.getByRole('button')).toHaveCount(1)
      await expect(empty.getByRole('textbox')).toHaveCount(0)
      await expect(empty.getByRole('listitem')).toHaveCount(0)
      await expect(page.getByRole('main').getByRole('button',{name:'New Factory outcome',exact:true})).toHaveCount(1)
      const start=empty.getByRole('button',{name:'New Factory outcome',exact:true})
      const shape=await page.evaluate(()=>{const e=document.querySelector('.welcome').getBoundingClientRect(),b=document.querySelector('.welcome .btn').getBoundingClientRect();return {height:e.height,button:b.height,left:e.left,right:e.right,scroll:document.documentElement.scrollWidth,inner:innerWidth}})
      expect(shape.height).toBeLessThanOrEqual(200)
      expect(shape.button).toBeGreaterThanOrEqual(44)
      expect(shape.scroll).toBeLessThanOrEqual(shape.inner)
      if (process.env.REET_UI_SCREENSHOTS) await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/factory-empty-${width}.png`})
      await start.click()
      const dialog=page.getByRole('region',{name:'New Factory outcome'})
      await expect(dialog).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(dialog).toHaveCount(0)
      await expect(start).toBeFocused()
      expect(box.writes).toEqual([]);expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // The plan step lists the skills each stage will carry before the person approves: a pinned skill, then the empty line.
  for(const [width,theme] of [[1280,'light'],[390,'dark'],[1280,'dark'],[390,'light']]){
    const box={writes:[],checks:[]}
    let pinned=true
    const check=request=>{
      const input=request.postDataJSON();box.checks.push(input)
      return {pipelines:[{title:'Export API',stages:[{stage:'code',skills:[]},{stage:'review',skills:pinned?[{id:'library:0123456789abcdef',name:'Tenant boundary'}]:[]}]}]}
    }
    const w=await openWorkspace(browser,{width,height:width<500?844:1100,theme,touch:width<500,terminalMachines:machines,routes:{...routesFor({...box,who:[]}),'/api/v2/gaffer/outcomes':{outcomes:[]},'/api/v2/gaffer/outcomes/check':check}})
    try {
      const page=w.page
      await page.goto(base+'/factory')
      await page.getByRole('button',{name:'New Factory outcome',exact:true}).first().click()
      const outcome=page.getByRole('region',{name:'New Factory outcome',exact:true})
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill('Ship CSV export for billing.')
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p1')
      await outcome.getByRole('button',{name:'Write the plan myself',exact:true}).click()
      await outcome.getByRole('textbox',{name:'Pipeline 1 title',exact:true}).fill('Export API')
      await outcome.getByRole('textbox',{name:'Pipeline 1 prompt',exact:true}).fill('Build the CSV export. Raise a pull request. Do not merge.')
      const skills=outcome.getByRole('region',{name:'Skills each stage will carry',exact:true})
      await expect(skills.getByRole('heading',{name:'Skills each stage will carry',exact:true})).toBeVisible()
      await expect(skills.getByRole('listitem')).toHaveText(['Export API · Review: Tenant boundary'])
      await expect(skills).toContainText("You can also change a stage's skills on its pipeline once the work has started.")
      // Inline stage row shows the pinned skill right on Review before Approve.
      const reviewRow=outcome.locator('[data-stage="review"]')
      await expect(reviewRow).toContainText('Tenant boundary')
      expect(box.checks.length).toBeGreaterThan(0)
      expect(box.checks[box.checks.length-1]).toMatchObject({objective:'Ship CSV export for billing.',confirmed:true,projectId:'p1'})
      expect(box.checks[box.checks.length-1]).not.toHaveProperty('requestId')
      expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await skills.scrollIntoViewIfNeeded()
      await outcome.screenshot({path:`${shots}/plan-skills-${width}-${theme}.png`})
      // Nothing carries a skill: the line says so.
      pinned=false
      await outcome.getByRole('textbox',{name:'Pipeline 1 prompt',exact:true}).fill('Build the CSV export. Raise a pull request. Do not merge it.')
      await expect(skills.getByText('No stage carries a skill.',{exact:true})).toBeVisible()
      await expect(skills.getByRole('listitem')).toHaveCount(0)
      expect(box.writes).toEqual([]);expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // Per-stage customisation in the plan step: agent, model, effort and skills can be overridden per stage for both standard and pathway pipelines.
  for(const [width,theme] of [[1280,'light'],[390,'dark']]){
    const box={writes:[],checks:[],starts:[]}
    const shelf=[
      {id:'library:tenant',name:'Tenant boundary',description:'Check tenant isolation.',bytes:120},
      {id:'library:go-tests',name:'Table-driven tests',description:'Use Go table-driven tests.',bytes:180},
    ]
    const pathways=[{id:'pw1',name:'Careful',description:'',enabled:true,stages:[{kind:'code',tier:'standard',skills:['library:tenant'],skillNames:{'library:tenant':'Tenant boundary'}},{kind:'review',tier:'heavy'}],createdAt:now,updatedAt:now}]
    const check=request=>{
      const input=request.postDataJSON();box.checks.push(input)
      if(input.pathway){
        const ov=Object.fromEntries((input.sessions[0]?.stageOverrides??[]).map(o=>[o.index,o]))
        return {pipelines:[{title:input.sessions[0].title,stages:[
          {stage:'code',skills:(ov[0]?.skills??['library:tenant']).map(id=>({id,name:shelf.find(s=>s.id===id)?.name??id}))},
          {stage:'review',skills:(ov[1]?.skills??[]).map(id=>({id,name:shelf.find(s=>s.id===id)?.name??id}))},
        ]}]}
      }
      return {pipelines:input.sessions.map(s=>({title:s.title,stages:(s.stages??[]).map(st=>{
        const ids=st.skills!==undefined?st.skills:st.kind==='review'?['library:tenant']:[]
        return {stage:st.kind,skills:ids.map(id=>({id,name:shelf.find(k=>k.id===id)?.name??id}))}
      })}))}
    }
    const w=await openWorkspace(browser,{width,height:width<500?844:1100,theme,touch:width<500,terminalMachines:machines,routes:{
      ...routesFor({...box,who:[]}),
      '/api/v2/gaffer/outcomes':request=>{
        if(request.method()==='POST'){
          const body=request.postDataJSON();box.starts.push(body)
          return {status:201,json:{id:'o-custom',revision:1,objective:body.objective,state:'settled',note:'',agentId:'a1',projectId:'p1',projectName:'reet',dir:'/src/reet',tool:body.tool,model:body.model,providerId:'g1',maxReviews:12,hours:24,sessions:body.sessions.map((s,i)=>({key:String.fromCharCode(97+i),title:s.title,prompt:s.prompt,state:'following',note:'Started.',updatedAt:now})),createdAt:now,updatedAt:now}}
        }
        return {outcomes:[]}
      },
      '/api/v2/gaffer/outcomes/check':check,
      '/api/v2/gaffer/pathways':{pathways},
      '/api/v2/gaffer/pathways/skills':{skills:shelf},
      '/api/v2/machines/a1/models':request=>{
        const tool=new URL(request.url()).searchParams.get('tool')
        const ids=tool==='codex'?['gpt-5','gpt-5-mini']:['claude-sonnet-4-6','claude-opus-4-6']
        return {state:'listed',models:ids.map(id=>({id,provider:''})),more:false,source:'list',version:'1',fetchedAt:now,checkedAt:now,reason:'',sentence:''}
      },
    }})
    try {
      const page=w.page
      await page.goto(base+'/factory')
      await page.getByRole('button',{name:'New Factory outcome',exact:true}).first().click()
      const outcome=page.getByRole('region',{name:'New Factory outcome',exact:true})
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill('Ship CSV export for billing.')
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p1')
      await outcome.getByRole('button',{name:'Write the plan myself',exact:true}).click()
      await outcome.getByRole('textbox',{name:'Pipeline 1 title',exact:true}).fill('Export API')
      await outcome.getByRole('textbox',{name:'Pipeline 1 prompt',exact:true}).fill('Build the CSV export. Raise a pull request. Do not merge.')
      // Standard stage customisation: customise Code agent, model, effort and add a skill.
      const codeRow=outcome.locator('[data-stage="code"]')
      await codeRow.getByRole('button',{name:'Customise Code in pipeline 1',exact:true}).click()
      const codeEditor=codeRow.getByRole('group',{name:'Customise Code in pipeline 1',exact:true})
      await codeEditor.getByRole('radio',{name:'Custom agent',exact:true}).check()
      await codeEditor.getByRole('combobox',{name:'Code agent in pipeline 1',exact:true}).selectOption('codex')
      await codeEditor.getByRole('combobox',{name:'Code model in pipeline 1',exact:true}).selectOption('gpt-5')
      await codeEditor.getByRole('combobox',{name:'Code effort in pipeline 1',exact:true}).selectOption('high')
      await codeEditor.getByRole('combobox',{name:'Add a skill to Code in pipeline 1',exact:true}).selectOption('library:go-tests')
      await expect(codeRow).toContainText('Custom for this stage')
      await expect(codeRow).toContainText('Table-driven tests')
      // Remove auto-pinned skill on Review.
      const reviewRow=outcome.locator('[data-stage="review"]')
      await expect(reviewRow).toContainText('Tenant boundary')
      await reviewRow.getByRole('button',{name:'Customise Review in pipeline 1',exact:true}).click()
      await reviewRow.getByRole('button',{name:'Remove skill Tenant boundary from Review in pipeline 1',exact:true}).click()
      await expect(reviewRow).toContainText('No skills attached to this stage.')
      expect(await outcome.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await outcome.screenshot({path:`${shots}/plan-stage-custom-${width}-${theme}.png`})
      await outcome.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>box.starts.length).toBe(1)
      const sentStages=box.starts[0].sessions[0].stages
      const sentCode=sentStages.find(s=>s.kind==='code')
      const sentReview=sentStages.find(s=>s.kind==='review')
      expect(sentCode).toMatchObject({kind:'code',tool:'codex',model:'gpt-5',effort:'high',skills:['library:go-tests']})
      expect(sentReview.skills).toEqual([])
      expect(sentStages.find(s=>s.kind==='pr').skills).toBeUndefined()
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // Pathway stage customisation sends stageOverrides without mutating the saved pathway.
  {
    const box={writes:[],checks:[],starts:[]}
    const shelf=[
      {id:'library:tenant',name:'Tenant boundary',description:'Check tenant isolation.',bytes:120},
      {id:'library:go-tests',name:'Table-driven tests',description:'Use Go table-driven tests.',bytes:180},
    ]
    const pathways=[{id:'pw1',name:'Careful',description:'',enabled:true,stages:[{kind:'code',tier:'standard',skills:['library:tenant'],skillNames:{'library:tenant':'Tenant boundary'}},{kind:'review',tier:'heavy'}],createdAt:now,updatedAt:now}]
    const w=await openWorkspace(browser,{width:1280,height:1100,theme:'light',terminalMachines:machines,routes:{
      ...routesFor({...box,who:[]}),
      '/api/v2/gaffer/outcomes':request=>{
        if(request.method()==='POST'){
          const body=request.postDataJSON();box.starts.push(body)
          return {status:201,json:{id:'o-pw',revision:1,objective:body.objective,state:'settled',note:'',agentId:'a1',projectId:'p1',projectName:'reet',dir:'/src/reet',tool:body.tool,model:body.model,providerId:'g1',maxReviews:12,hours:24,sessions:body.sessions.map((s,i)=>({key:String.fromCharCode(97+i),title:s.title,prompt:s.prompt,state:'following',note:'Started.',updatedAt:now})),createdAt:now,updatedAt:now}}
        }
        return {outcomes:[]}
      },
      '/api/v2/gaffer/outcomes/check':{pipelines:[{title:'Export API',stages:[{stage:'code',skills:[{id:'library:tenant',name:'Tenant boundary'}]},{stage:'review',skills:[]}]}]},
      '/api/v2/gaffer/pathways':{pathways},
      '/api/v2/gaffer/pathways/skills':{skills:shelf},
      '/api/v2/machines/a1/models':()=>({state:'listed',models:[{id:'gpt-5',provider:''}],more:false,source:'list',version:'1',fetchedAt:now,checkedAt:now,reason:'',sentence:''}),
    }})
    try {
      const page=w.page
      await page.goto(base+'/factory')
      await page.getByRole('button',{name:'New Factory outcome',exact:true}).first().click()
      const outcome=page.getByRole('region',{name:'New Factory outcome',exact:true})
      await outcome.getByRole('textbox',{name:'Outcome',exact:true}).fill('Ship CSV export.')
      await outcome.getByRole('combobox',{name:'Project',exact:true}).selectOption('p1')
      await outcome.getByRole('button',{name:'Write the plan myself',exact:true}).click()
      await outcome.getByRole('textbox',{name:'Pipeline 1 title',exact:true}).fill('Export API')
      await outcome.getByRole('textbox',{name:'Pipeline 1 prompt',exact:true}).fill('Build the CSV export. Do not merge.')
      await outcome.getByRole('radiogroup',{name:'Pathway',exact:true}).getByRole('radio',{name:/^Careful/}).check()
      await outcome.getByRole('button',{name:'Customise Code in pipeline 1',exact:true}).click()
      const pwEditor=outcome.getByRole('group',{name:'Customise Code in pipeline 1',exact:true})
      await pwEditor.getByRole('radio',{name:'Custom agent',exact:true}).check()
      await pwEditor.getByRole('combobox',{name:'Code agent in pipeline 1',exact:true}).selectOption('codex')
      await pwEditor.getByRole('combobox',{name:'Code model in pipeline 1',exact:true}).selectOption('gpt-5')
      await pwEditor.getByRole('combobox',{name:'Code effort in pipeline 1',exact:true}).selectOption('low')
      await pwEditor.getByRole('button',{name:'Remove skill Tenant boundary from Code in pipeline 1',exact:true}).click()
      await pwEditor.getByRole('combobox',{name:'Add a skill to Code in pipeline 1',exact:true}).selectOption('library:go-tests')
      await outcome.getByRole('button',{name:'Review 1 pipeline',exact:true}).click()
      await outcome.getByRole('button',{name:/^Approve and start/}).click()
      await expect.poll(()=>box.starts.length).toBe(1)
      expect(box.starts[0].pathway).toBe('pw1')
      expect(box.starts[0].sessions[0].stageOverrides).toEqual([{index:0,tool:'codex',model:'gpt-5',effort:'low',skills:['library:go-tests']}])
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // A project that does not allow YOLO: no run or stage of it can be put on YOLO, a stage it refused goes on asking the
  // person, and Ask me is there throughout.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const wide=width>=1100,y='7'.repeat(32),n='6'.repeat(32),plain='9'.repeat(32),rule='billing does not allow YOLO.'
    const stop=what=>`${what}: billing does not allow YOLO. Set this stage to Ask me, then try again.`,code=(state,extra={})=>[st('code','claude','',state,extra),st('merge','claude','','pending')]
    const run=(id,objective,yolo,rows)=>({...outcomes[0],id,revision:1,objective,yolo,automation:yolo,decisions:[],sessions:rows.map((row,i)=>({key:'abcd'[i],prompt:'p',updatedAt:now,stage:0,note:'The code stage is under way.',...row}))})
    const held=run(y,'Export the billing ledger.',true,[
      {title:'Ledger API',state:'failed',note:stop('Not started'),stages:code('pending')},
      {title:'Ledger button',state:'unfollowed',stage:1,note:stop('The Merge stage was not started'),stages:[st('code','claude','','done'),st('merge','claude','','pending')]},
      {title:'Ledger docs',state:'following',sessionId:'s1',conversationId:'1'.repeat(32),stages:code('running',{sessionId:'s1'})},
      {title:'Ledger help',state:'failed',unsureRequest:'q',note:'Not sure it started.',stages:code('pending')}])
    held.report={text:'Nothing covers the changelog.',at:now,model:'gaffer-model',usageReported:false,proposals:[{title:'Changelog entry',prompt:'Add it.',why:'Missing.',stages:['code','pr']}]}
    const agents=run(n,'Tidy the billing page.',false,[{title:'Page tidy',state:'following',sessionId:'s2',conversationId:'2'.repeat(32),stages:code('running',{sessionId:'s2'})}])
    Object.assign(agents,{controllerId:4,controllerName:'Orchestrator',approvalAsk:{reason:'The checks are slow.',at:now}})
    const bare=run(plain,'Old billing run.',true,[{title:'One session',state:'failed',note:stop('Not started').replace('this stage','this run'),stages:[]}])
    const records=[held,agents,bare],box={sent:[],refuse:1,open:false}
    // What the page is shown of them, kept back while the test looks at a press before the list was read again.
    let frozen=null
    const changes=(o,name,act)=>[`/api/v2/gaffer/outcomes/${o.id}/${name}`,request=>{const body=request.postDataJSON();box.sent.push([name,body]);if(body.revision!==o.revision)return {status:409,json:{error:'That outcome changed. Reload it before trying again.'}};const answer=act(body);if(answer)return answer;o.revision++;return structuredClone(name.endsWith('mode')?{outcome:o,notSwitched:false}:name==='yolo'?{outcome:o,notSwitched:[]}:o)}]
    const again=piece=>()=>{Object.assign(piece,{state:'waiting',note:'Waiting its turn.'})},moded=(piece,at)=>({mode})=>{if(mode)piece.stages[at].stageMode=mode;else delete piece.stages[at].stageMode}
    const [api,button,docs]=held.sessions
    const w=await openWorkspace(browser,{width,height:width<500?844:1100,theme,touch:width<500,terminalMachines:machines,routes:{...routesFor({}),
      '/api/v2/settings/yolo':()=>({allowed:!box.open}),'/api/v2/folder-projects':()=>({projects:projects.map(p=>p.id==='p1'&&!box.open?{...p,noYolo:true}:p),savedWaiting:0}),
      '/api/v2/gaffer/goals':{goals:[goals[1]],readAt:now},'/api/v2/gaffer/outcomes':()=>({outcomes:frozen??records}),
      '/api/v2/terminal/sessions':{sessions:sessions.map(s=>s.id==='s2'?{...s,pendingPermission:{permissionId:'perm-1',title:'go test ./...',command:'go test ./...',queued:0}}:s)},
      ...Object.fromEntries([
        changes(held,'sessions/a/stages/0/mode',moded(api,0)),changes(held,'sessions/a/retry',()=>box.refuse-->0?{status:409,json:{error:'The Factory is busy. Try again.'}}:again(api)()),
        changes(held,'sessions/b/stages/1/mode',moded(button,1)),changes(held,'sessions/b/retry',again(button)),
        changes(held,'sessions/c/stages/0/mode',moded(docs,0)),changes(held,'yolo',({on})=>{held.yolo=on}),
        changes(bare,'yolo',({on})=>{bare.yolo=on}),changes(bare,'sessions/a/retry',again(bare.sessions[0]))])}})
    try {
      const page=w.page,bar=page.getByRole('group',{name:'What do you want to do?',exact:true}),onAsk=page.getByRole('button',{name:'Continue on Ask me',exact:true})
      const said=page.getByRole('status'),alarm=page.getByRole('alert'),shot=name=>page.screenshot({path:`${shots}/no-yolo-${name}-${width}-${theme}.png`,fullPage:true})
      const fits=async()=>expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      if(wide){
        // Home's glance: a stage that follows the run's YOLO can be put on Ask me, and then not back.
        await page.goto(base+'/')
        // The busy Home queue previews two items. Open it before checking all three recovery actions.
        const waiting=page.getByRole('region',{name:'Waiting for you',exact:true})
        await waiting.getByRole('button',{name:/^View all [0-9]+$/}).click()
        // What waits there offers what can work, not a Try again that would be refused, and says when it changes more than the stage.
        for(const [title,says] of [['Ledger API',''],['Ledger button','The merge then waits for you.'],['One session','This puts the whole run on Ask me first.']]){
          const row=waiting.getByRole('article').filter({has:page.getByRole('heading',{name:title,exact:true})}),go=row.getByRole('button',{name:'Continue on Ask me',exact:true})
          await expect(go).toBeVisible();await expect(go).toHaveAccessibleDescription(says);await expect(row.getByRole('button',{name:'Try again',exact:true})).toHaveCount(0)
          if(says)await expect(row.getByText(says,{exact:true})).toBeVisible()
        }
        await page.getByRole('region',{name:'Factory, working without you',exact:true}).getByRole('link',{name:/^Ledger docs, /}).focus()
        const glance=page.getByRole('group',{name:'Details for Ledger docs',exact:true}),modes=glance.getByRole('group',{name:/^Approvals for/})
        await expect(glance).toContainText(rule);await expect(modes.getByRole('button',{name:'YOLO',exact:true})).toHaveCount(0)
        await modes.getByRole('button',{name:'Ask me',exact:true}).press('Enter')
        await expect(glance).toContainText('This stage asks you before it acts.')
        for(const name of ['YOLO','Run mode']){const off=modes.getByRole('button',{name,exact:true});await expect(off).toBeDisabled();await expect(off).toHaveAccessibleDescription(rule)}
        // The button that was pressed keeps the focus, and does nothing while YOLO is off.
        await expect(modes.getByRole('button',{name:'YOLO',exact:true})).toBeFocused();await page.keyboard.press('Enter')
        await shot('glance')
        expect(box.sent.splice(0)).toEqual([['sessions/c/stages/0/mode',{revision:1,mode:'ask'}]])
      }else{
        docs.stages[0].stageMode='ask'
        // On a phone the card itself offers what can work, not a Try again that would be refused.
        await page.goto(base+'/factory')
        const card=page.locator(`#pipeline-${y}-a`)
        await expect(card.getByRole('button',{name:'Continue on Ask me',exact:true})).toBeVisible();await expect(card.getByRole('button',{name:'Try again',exact:true})).toHaveCount(0)
        await expect(card.locator('.yolo')).toHaveText(/^Run mode: YOLO/)
        await expect(page.getByRole('region',{name:'Waiting for you',exact:true}).locator(`#pipeline-${y}-b`).getByRole('button',{name:'Continue on Ask me',exact:true})).toHaveAccessibleDescription('The merge then waits for you.')
        const whole=page.locator(`#pipeline-${plain}-a`),says='This puts the whole run on Ask me first.'
        await expect(whole.getByRole('button',{name:'Continue on Ask me',exact:true})).toHaveAccessibleDescription(says);await expect(whole.getByText(says,{exact:true})).toBeVisible()
        await fits();await shot('list')
      }
      // The stage's own panel: Ask me stays, YOLO and following a run that is on it do not.
      await page.goto(`${base}/factory?pipeline=${y}.c`)
      await page.getByRole('list',{name:'Choose a stage of Ledger docs',exact:true}).getByRole('button').first().click()
      const panel=page.getByRole('region',{name:'Mode for this stage',exact:true})
      await expect(panel.getByRole('button',{name:'Ask me',exact:true})).toBeEnabled();await expect(panel.getByText(rule,{exact:true})).toBeVisible()
      for(const name of ['YOLO','Follow the run (YOLO)']){const off=panel.getByRole('button',{name,exact:true});await expect(off).toBeDisabled();await expect(off).toHaveAccessibleDescription(rule)}
      await fits();await panel.scrollIntoViewIfNeeded();await shot('stage')
      // Nothing is added to a run that is on YOLO there.
      await page.goto(`${base}/factory?pipeline=${y}.c`)
      await page.getByText('Gaffer’s report',{exact:true}).click();await page.getByRole('button',{name:'Add 1 pipeline',exact:true}).click()
      const add=page.getByRole('dialog',{name:'Add “Changelog entry”?',exact:true})
      await expect(add.getByRole('status')).toContainText(['billing does not allow YOLO, and this run is on it. Put the run on Ask me, then add them.']);await expect(add.getByRole('button',{name:'Add pipeline',exact:true})).toBeDisabled()
      await shot('add');await add.getByRole('button',{name:'Cancel',exact:true}).click()
      // A launch that may have started is checked, never started again on another mode.
      await page.goto(`${base}/factory?pipeline=${y}.d`)
      await expect(bar.getByRole('button',{name:'Check the machine',exact:true})).toBeVisible();await expect(onAsk).toHaveCount(0)
      // The refused stage is put on Ask me, then tried again. When only the second step fails it says so, and pressed
      // again before the page has read the change it only tries again.
      await page.goto(`${base}/factory?pipeline=${y}.a`)
      await expect(bar.getByRole('button',{name:'Continue on Ask me',exact:true})).toHaveClass(/primary/);await expect(bar.getByRole('button',{name:'Try again',exact:true})).not.toHaveClass(/primary/)
      expect((await onAsk.boundingBox()).height).toBeGreaterThanOrEqual(44);await fits();await shot('refused')
      const at=held.revision;frozen=structuredClone(records)
      await onAsk.click()
      await expect(alarm).toContainText('“Ledger API” now asks you at this stage. It was not tried again. The Factory is busy. Try again.');await shot('halfway')
      await expect(onAsk).toBeEnabled();await onAsk.click()
      await expect(said.filter({hasText:'Ledger API'})).toHaveText('“Ledger API” now asks you at this stage. Trying it again.')
      expect(box.sent.splice(0)).toEqual([['sessions/a/stages/0/mode',{revision:at,mode:'ask'}],['sessions/a/retry',{revision:at+1}],['sessions/a/retry',{revision:at+1}]])
      frozen=null
      // A merge stage says that the merge then waits.
      await page.goto(`${base}/factory?pipeline=${y}.b`)
      await expect(onAsk).toHaveAccessibleDescription('The merge then waits for you.');await fits();await shot('merge')
      const merges=held.revision;await onAsk.click()
      await expect(said.filter({hasText:'Ledger button'})).toHaveText('“Ledger button” now asks you at this stage. The merge waits for you. Trying it again.')
      expect(box.sent.splice(0)).toEqual([['sessions/b/stages/1/mode',{revision:merges,mode:'ask'}],['sessions/b/retry',{revision:merges+1}]])
      // With no stages there is only the run's mode to change.
      await page.goto(`${base}/factory?pipeline=${plain}.a`)
      await expect(onAsk).toHaveAccessibleDescription('This puts the whole run on Ask me first.');await onAsk.click()
      await expect(said.filter({hasText:'whole run'})).toHaveText('This whole run now asks you. Trying it again.')
      expect(box.sent.splice(0)).toEqual([['yolo',{revision:1,on:false}],['sessions/a/retry',{revision:2}]])
      // The run itself: Ask me can be chosen, and YOLO not again.
      await page.goto(`${base}/factory?pipeline=${y}.c`)
      const approvals=page.getByRole('radiogroup',{name:'Approvals',exact:true})
      await approvals.getByRole('radio',{name:'Ask me',exact:true}).click();await expect(approvals.getByRole('radio',{name:'Ask me',exact:true})).toBeChecked()
      await expect(approvals.getByRole('radio',{name:'YOLO',exact:true})).toBeDisabled();await expect(page.locator('.setting').filter({has:approvals})).toContainText(rule)
      expect(box.sent.splice(0)).toMatchObject([['yolo',{on:false}]])
      // On a run that asks, a merge stage with a YOLO of its own is set to ask too: following the run it could merge by itself.
      Object.assign(button,{state:'unfollowed',autoMerge:true});button.stages[1].stageMode='yolo'
      await page.goto(`${base}/factory?pipeline=${y}.b`)
      await expect(onAsk).toHaveAccessibleDescription('The merge then waits for you.')
      const own=held.revision;await onAsk.click()
      await expect(said.filter({hasText:'Ledger button'})).toHaveText('“Ledger button” now asks you at this stage. The merge waits for you. Trying it again.')
      expect(box.sent.splice(0)).toEqual([['sessions/b/stages/1/mode',{revision:own,mode:'ask'}],['sessions/b/retry',{revision:own+1}]])
      // An agent's request can be declined, not approved, and its command is answered without the offer to switch.
      await page.goto(`${base}/factory?pipeline=${n}.a`)
      const asks=page.getByRole('group',{name:'Orchestrator asks you to approve YOLO',exact:true}),yes=asks.getByRole('button',{name:'Approve YOLO',exact:true})
      await expect(yes).toBeDisabled();await expect(yes).toHaveAccessibleDescription(rule);await expect(asks.getByText(rule,{exact:true})).toBeVisible();await expect(asks.getByRole('button',{name:'Decline',exact:true})).toBeEnabled()
      await expect(bar.getByRole('button',{name:'Allow once',exact:true})).toBeVisible();await expect(page.getByRole('button',{name:'Switch to YOLO…',exact:true})).toHaveCount(0)
      // Taking control would not help, so that is not the reason given.
      await expect(page.locator('.setting').filter({has:page.getByRole('radiogroup',{name:'Approvals',exact:true})})).toContainText(rule)
      // Polled: the button fades to its disabled colours once the project is read.
      await expect.poll(async()=>(await contrastOf(asks)).least).toBeGreaterThanOrEqual(4.5);await fits();await shot('request')
      // In a project without the rule the server answers for the account, whose setting the page may have read too early.
      box.open=true;await page.reload()
      await expect(yes).toBeEnabled();await expect(asks.getByText(/allow YOLO/)).toHaveCount(0)
      await expect(page.getByRole('button',{name:'Switch to YOLO…',exact:true})).toBeVisible()
      expect(box.sent).toEqual([]);expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // Allow YOLO is off in Settings, and the project says nothing of it: a stage refused there goes on asking the person as
  // well. The setting comes with the list, so a page that stays open follows it.
  for(const [width,theme] of [[1440,'light'],[390,'dark']]){
    const wide=width>=1100,y='7'.repeat(32),n='6'.repeat(32),note='Not started: YOLO is turned off in Settings. Set this stage to Ask me, then try again.'
    const run=(id,yolo,row)=>({...outcomes[0],id,revision:1,objective:row.title,yolo,automation:yolo,decisions:[],sessions:[{key:'a',prompt:'p',updatedAt:now,stage:0,...row}]})
    const c='5'.repeat(32),off='An owner or admin can allow YOLO for this account in Settings.'
    const box={allowed:false},records=[run(y,true,{title:'Ledger API',state:'failed',note,stages:[st('code','claude','','pending')]}),
      run(c,false,{title:'Page copy',state:'waiting',note:'Waiting its turn.',stages:[st('code','claude','','pending')]}),
      run(n,false,{title:'Page tidy',state:'following',sessionId:'s2',conversationId:'2'.repeat(32),note:'The code stage is under way.',stages:[st('code','claude','','running',{sessionId:'s2'})]})]
    records[0].sessions.push({...records[0].sessions[0],key:'b',title:'Ledger docs',state:'following',sessionId:'s1',conversationId:'1'.repeat(32),note:'The code stage is under way.',stages:[st('code','claude','','running',{sessionId:'s1'})]})
    records[0].report={text:'Nothing covers the changelog.',at:now,model:'gaffer-model',usageReported:false,proposals:[{title:'Changelog entry',prompt:'Add it.',why:'Missing.',stages:['code','pr']}]}
    Object.assign(records[1],{controllerId:4,controllerName:'Orchestrator',approvalAsk:{reason:'The checks are slow.',at:now}})
    const w=await openWorkspace(browser,{width,height:width<500?844:1100,theme,touch:width<500,terminalMachines:machines,routes:{...routesFor({}),
      '/api/v2/settings/yolo':{allowed:true},'/api/v2/gaffer/goals':{goals:[goals[1]],readAt:now},'/api/v2/gaffer/outcomes':()=>({outcomes:records,yoloAllowed:box.allowed})}})
    try {
      const page=w.page,button=(within,name)=>within.getByRole('button',{name,exact:true}),bar=page.getByRole('group',{name:'What do you want to do?',exact:true})
      const fits=async()=>expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
      await page.goto(base+(wide?'/':'/factory'))
      const item=wide?page.getByRole('article').filter({has:page.getByRole('heading',{name:'Ledger API',exact:true})}):page.locator(`#pipeline-${y}-a`)
      await expect(button(item,'Continue on Ask me')).toBeVisible();await expect(button(item,'Try again')).toHaveCount(0);await fits()
      await page.screenshot({path:`${shots}/yolo-off-list-${width}-${theme}.png`,fullPage:true})
      if(wide){
        // Home's glance: a working stage that follows the run's YOLO can be put on Ask me, as in a project without YOLO.
        await page.getByRole('region',{name:'Factory, working without you',exact:true}).getByRole('link',{name:/^Ledger docs, /}).focus()
        const glance=page.getByRole('group',{name:'Details for Ledger docs',exact:true})
        await expect(button(glance,'Ask me')).toBeEnabled();await expect(glance.getByText(off,{exact:true})).toBeVisible();await expect(button(glance,'YOLO')).toHaveCount(0)
        await page.screenshot({path:`${shots}/yolo-off-glance-${width}-${theme}.png`,fullPage:true})
      }
      // The stage's own panel, more pipelines for the run and an agent's request each say so before they are pressed.
      await page.goto(`${base}/factory?pipeline=${y}.b`)
      await page.getByRole('list',{name:'Choose a stage of Ledger docs',exact:true}).getByRole('button').first().click()
      const panel=page.getByRole('region',{name:'Mode for this stage',exact:true})
      await expect(panel.getByText(off,{exact:true})).toBeVisible();await expect(button(panel,'Ask me')).toBeEnabled();await fits()
      await page.goto(`${base}/factory?pipeline=${n}.a`)
      await page.getByRole('list',{name:'Choose a stage of Page tidy',exact:true}).getByRole('button').first().click()
      await expect(button(panel,'YOLO')).toBeDisabled();await expect(button(panel,'YOLO')).toHaveAccessibleDescription(off);await fits()
      await page.goto(`${base}/factory?pipeline=${y}.b`)
      await page.getByText('Gaffer’s report',{exact:true}).click();await button(page,'Add 1 pipeline').click()
      const add=page.getByRole('dialog',{name:'Add “Changelog entry”?',exact:true})
      await expect(add.getByRole('status')).toContainText(['YOLO is turned off in Settings, and this run is on it. Put the run on Ask me, then add them.']);await expect(button(add,'Add pipeline')).toBeDisabled();await fits()
      await page.screenshot({path:`${shots}/yolo-off-add-${width}-${theme}.png`,fullPage:true});await button(add,'Cancel').click()
      await page.goto(`${base}/factory?pipeline=${c}.a`)
      const asks=page.getByRole('group',{name:'Orchestrator asks you to approve YOLO',exact:true})
      await expect(button(asks,'Approve YOLO')).toBeDisabled();await expect(button(asks,'Approve YOLO')).toHaveAccessibleDescription(off);await expect(button(asks,'Decline')).toBeEnabled();await fits()
      await page.screenshot({path:`${shots}/yolo-off-request-${width}-${theme}.png`,fullPage:true})
      await page.goto(`${base}/factory?pipeline=${y}.a`)
      await expect(button(bar,'Continue on Ask me')).toHaveClass(/primary/);await expect(page.getByText(note,{exact:true}).filter({visible:true}).first()).toBeVisible();await fits()
      await page.screenshot({path:`${shots}/yolo-off-refused-${width}-${theme}.png`,fullPage:true})
      // On a run that asks, YOLO cannot be chosen until Settings allows it, and then can without a reload.
      await page.goto(`${base}/factory?pipeline=${n}.a`)
      const approvals=page.getByRole('radiogroup',{name:'Approvals',exact:true}),yolo=approvals.getByRole('radio',{name:'YOLO',exact:true})
      await expect(yolo).toBeDisabled();await expect(page.locator('.setting').filter({has:approvals})).toContainText(off)
      box.allowed=true;await expect(yolo).toBeEnabled({timeout:15000})
      await page.goto(`${base}/factory?pipeline=${y}.a`)
      await expect(button(bar,'Try again')).toHaveClass(/primary/);await expect(button(bar,'Continue on Ask me')).toHaveCount(0)
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  // How Gaffer works is set once for the account: looking after sessions is pre-approved, and pipelines do not merge by themselves, until changed.
  {
    const box={writes:[],merges:[],reviews:[],added:[],retries:[],moved:[],modes:[],told:[],back:[],who:[],crews:[]}
    // The crew's models are what the controller kept of the machine's lists; its efforts are what the machine reports.
    const kept=ids=>({machines:[{agentId:'a1',host:'workshop',state:'listed',models:ids.map(id=>({id,provider:''})),more:false,source:'list',version:'1',fetchedAt:now,checkedAt:now,reason:'',sentence:''}]})
    const lists={claude:kept(['model-strong']),codex:kept(['model-backup'])}
    const w=await openWorkspace(browser,{width:1280,height:1000,terminalMachines:machines,routes:{...routesFor(box),'/api/v2/models':request=>lists[new URL(request.url()).searchParams.get('tool')]??{machines:[]},'/api/v2/gaffer/crew':request=>{if(request.method()==='PUT'){box.crews.push(request.postDataJSON());return {crew:{...box.crews.at(-1),updatedAt:now},saved:true,tiers:[],defaults:{}}}return {crew:{light:{},standard:{},heavy:{}},saved:false,tiers:[],defaults:{}}}}})
    try {
      const page=w.page
      await page.goto(base+'/account/gaffer')
      const ways=page.getByRole('region',{name:'How Gaffer works',exact:true})
      const standing=ways.getByRole('checkbox',{name:/^Look after sessions without asking each time/}),auto=ways.getByRole('checkbox',{name:/^Let new pipelines merge by themselves/})
      await expect(standing).toBeChecked();await expect(auto).not.toBeChecked()
      await expect(ways).toContainText('Nothing is read or sent until you ask')
      await auto.check();await expect.poll(()=>w.state.patches).toEqual([{gafferAutoMerge:true}])
      await standing.uncheck();await expect.poll(()=>w.state.patches).toEqual([{gafferAutoMerge:true},{gafferStanding:false}])
      // The crew is the account's too: who does each tier, its backup, when a backup takes over, and where the outcome dialog starts for who decides.
      const crew=page.getByRole('region',{name:'Your Factory crew',exact:true}),heavy=crew.getByRole('group',{name:'Heavy tier',exact:true})
      await expect(crew).toContainText('Not saved yet: outcomes use their own agent for every stage.')
      await expect(heavy.getByRole('combobox',{name:'Heavy agent',exact:true})).toHaveValue('')
      await expect(heavy.getByRole('textbox')).toHaveCount(0);await expect(heavy).toContainText('Stages of this tier run on whichever agent the outcome is given.')
      await heavy.getByRole('combobox',{name:'Heavy agent',exact:true}).selectOption('claude')
      await heavy.getByRole('combobox',{name:'Heavy model',exact:true}).selectOption('model-strong');await heavy.getByRole('combobox',{name:'Heavy effort',exact:true}).selectOption('high')
      await expect(heavy).toContainText('Stages stay on the first choice.')
      await heavy.getByRole('combobox',{name:'Heavy backup agent',exact:true}).selectOption('codex')
      await heavy.getByRole('combobox',{name:'Heavy backup model',exact:true}).selectOption('model-backup')
      const below=crew.getByRole('group',{name:'When a backup takes over',exact:true}).getByRole('spinbutton')
      await expect(below).toHaveValue('20');await below.fill('3');await below.blur();await expect(below).toHaveValue('5');await below.fill('30')
      const who=crew.getByRole('radiogroup',{name:'Who decides by default',exact:true})
      await expect(who.getByRole('radio',{name:'Ask me',exact:true})).toBeChecked();await who.getByRole('radio',{name:'Gaffer decides',exact:true}).check()
      // A Cline tier is given its billing source from the known sources; any other agent has no such field.
      const light=crew.getByRole('group',{name:'Light tier',exact:true})
      await light.getByRole('combobox',{name:'Light agent',exact:true}).selectOption('cline')
      const source=light.getByRole('combobox',{name:'Light Cline billing source',exact:true})
      await expect(source.getByRole('option')).toHaveCount(3)
      await source.selectOption('cline-pass')
      await expect(heavy.getByRole('combobox',{name:/Cline billing source/})).toHaveCount(0)
      // A tier can have a second backup, tried after the first.
      await heavy.getByRole('button',{name:'Add another backup for Heavy',exact:true}).click()
      await heavy.getByRole('combobox',{name:'Heavy backup 2 agent',exact:true}).selectOption('opencode')
      await expect(crew).toContainText('an outcome started any other way, such as over MCP, is never given to Gaffer by this.')
      expect(await crew.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
      await crew.screenshot({path:`${shots}/gaffer-crew-settings-1280-light.png`})
      await crew.getByRole('button',{name:'Save crew',exact:true}).click()
      await expect(crew.getByRole('status').filter({hasText:'Saved.'})).toHaveText('Saved. New outcomes start from this crew.')
      expect(box.crews).toEqual([{heavy:{tool:'claude',model:'model-strong',effort:'high',backup:{tool:'codex',model:'model-backup',effort:''},moreBackups:[{tool:'opencode',model:'',effort:''}]},standard:{},light:{tool:'cline',model:'',effort:'',provider:'cline-pass'},balanceBelow:30,gafferDecides:true,pipelinesAtOnce:0}])
      expect(w.errors).toEqual([])
    } finally { await w.context.close() }
  }
  console.log('Factory page: a navigation tab, one line of counts, sections that open, close and are remembered, pipelines with every stage and who does it, a question waiting on the person, a finished pipeline, other sessions without the pipelines’ own goals, the merge decision asked for and sent once, usage and remaining budgets without prices, a stopped pipeline tried again, the step and clock of a pipeline that is starting, all the steps of the chosen one with its brief, Gaffer’s report across an outcome with a proposal approved, setup guidance for a new installation and the account’s two Gaffer defaults passed on desktop, phone and dark.')
} finally { await browser.close() }

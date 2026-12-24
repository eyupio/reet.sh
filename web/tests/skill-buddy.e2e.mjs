import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { active, openWorkspace } from './helpers/workspace.mjs'

const base=process.env.REET_UI_URL||'http://127.0.0.1:4173'
const shots=process.env.REET_UI_SCREENSHOTS||'/tmp/reet-skill-buddy'
await mkdir(shots,{recursive:true})
const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH||'/usr/bin/chromium',args:['--no-sandbox']})
const now=Date.now()
const tooLarge='This skill is too large for inline guidance. Use its installed version through Skills.'
const switchedOff='Switched off since it was chosen. The stage still holds its copy; remove it if it should not be sent.'
const unslop={id:'builtin:unslop',name:'Unslop',description:'Polish existing UX and UI while keeping the product character.',source:'builtin',revision:'reet-adaptation-1',reason:'Matches unslop, ux and ui in this task.',stage:'design',stages:['design','code','review'],instructions:'Inspect the UI. Preserve its character. Improve spacing, colour, icons, copy, type and layout. Check mobile, dark mode and keyboard access. Adapted from Unslop by Damir Sokolovsky, CC BY 4.0.'}
const uncertain="Unslop is kept for this stage's next start, but could not be sent to the running session: The controller restarted during delivery. Check the conversation before retrying."
const huge={id:'library:big-audit',name:'Big audit',description:'Audit every export line.',source:'personal',revision:'r1',reason:'Matches audit in this task.',stage:'test',stages:['test']}
const review={...unslop,id:'builtin:review',name:'Review the real behaviour',stage:'review',revision:'1',instructions:'Trace changed behaviour and report concrete findings.'}
const records=Array.from({length:12},(_,i)=>({scope:i<6?`factory:outcome:a:${i}`:`session:s${i}`,sessionId:`s${i}`,stage:['design','code','review','test'][i%4],skill:{...(i%3?unslop:review),state:i%4===0?'suggested':i%3===0?'prepared':i%2===0?'selected':'drafted'},at:now-i*3600000}))
const status={version:'dev',commit:'fixture',db:{path:'/data/reet.db',size:1024},counts:{all:0},environments:[],events:[],skillsSh:true,topics:{},settings:{refreshEnabled:true,topicsEnabled:false,linkListsEnabled:false,rollupIndividual:false}}
const machine={agentId:'a1',host:'workshop',ready:true,capabilities:{terminalEnabled:true,launch:true,acp:true,tools:['opencode']}}
const stages=['code','design','review','test'].map((kind,i)=>({kind,tool:'opencode',state:i===0?'running':'pending',requestId:`request-${i}`}))
const outcome={id:'e'.repeat(32),revision:1,objective:'Polish the project settings UX',state:'settled',projectId:'p1',projectName:'reet.sh',agentId:'a1',dir:'/work/reet',tool:'opencode',maxReviews:12,hours:24,createdAt:now,updatedAt:now,sessions:[{key:'a',title:'Settings interface',prompt:'Unslop the settings UX and UI',state:'following',note:'The code stage is in progress.',sessionId:'s1',stage:0,stages,updatedAt:now}]}

try{
 for(const [width,theme]of[[1440,'light'],[390,'dark']]){
  const choices=[],lostSends=[];let system={skills:[unslop,review,...Array.from({length:23},(_,i)=>({...review,id:`builtin:guide-${i}`,name:`Stage guidance ${i+1}`}))],defaults:[unslop,review],version:1}
  const w=await openWorkspace(browser,{width,height:1000,theme,touch:width<500,dateFormat:'ymd',terminalStatus:active,terminalMachines:[machine],routes:{
   '/api/v2/skill-buddy/insights':{records,limit:500,retentionDays:90,sessionUsage:{s1:{reported:true,inputTokens:1000,outputTokens:200,cachedTokens:500}}},
   '/api/admin/status':status,
   '/api/v2/admin/system-skills':r=>{if(r.method()==='PUT'){const body=r.postDataJSON();choices.push(body);system={...system,version:system.version+1,skills:system.skills.map(s=>s.id===body.skill.id?body.skill:s)}}return system},
   '/api/v2/gaffer/outcomes':{outcomes:[outcome]},
   '/api/v2/gaffer/providers':{providers:[],presets:[],available:true,canUseLocal:true,maxProviders:12},
   // Unslop starts removed from the stage: it must still be listed and selectable again.
   '/api/v2/skill-buddy/recommendations':r=>{const body=r.postDataJSON();
    // The review stage was sent back: it holds a skill its earlier start already prepared, edited since.
    // The test stage is offered a skill too large to paste: a Factory stage uses its installed copy.
    if(body.stage===3)return{skills:[huge],stage:'test',editable:true,scope:'factory:outcome:a:3'}
    if(body.stage===2)return{skills:[{...review,instructions:undefined,state:'prepared',cannotLoad:switchedOff}],stage:'review',editable:true,scope:`factory:outcome:a:2`}
    // The code stage is in hand and running with a session: a choice reaches its next start, and a skill can be sent to the session.
    if(body.stage===0){const last=choices.filter(c=>c.stage===0&&['selected','sent','dismissed'].includes(c.action)).at(-1)
     return{skills:[{...unslop,instructions:undefined,state:last?.action==='sent'?'sent':last?.action==='selected'?'selected':'dismissed'}],stage:'code',editable:true,nextStart:true,live:true,scope:'factory:outcome:a:0'}}
    return{skills:[{...unslop,instructions:undefined,state:choices.some(c=>c.action==='selected')?'selected':'dismissed'},{...unslop,id:'library:big-audit',name:'Big audit',source:'personal',revision:'r1',reason:'Matches audit in this task.',instructions:undefined,cannotLoad:tooLarge}],stage:stages[body.stage??0].kind,editable:(body.stage??0)>0,scope:`factory:outcome:a:${body.stage??0}`,warnings:['The pin for library:archived-skill was skipped: that skill is not available here.']}},
   // The first send is lost behind a gateway after the server may have queued it: the page must repeat it with the same id.
   '/api/v2/skill-buddy/choose':r=>{const body=r.postDataJSON()
    if(body.action==='sent'&&!lostSends.length){lostSends.push(body);return{status:502,json:{error:'Bad gateway'}}}
    // The second may have reached the worker: the server says so with a code, and the page keeps the id again.
    if(body.action==='sent'&&lostSends.length===1){lostSends.push(body);return{status:409,json:{error:uncertain,code:'send_uncertain'}}}
    choices.push(body)
    if(body.action==='inspect'&&body.skillId===huge.id)return{text:'Skill guidance — Big audit (personal, revision r1): use the Big audit skill, which is installed on this machine.',skill:{...huge,mode:'installed',files:3}}
    if(body.action==='selected'&&body.skillId===huge.id)return{text:'',skill:{...huge,mode:'installed',state:'selected'}}
    if(body.action==='inspect'&&body.skillId==='builtin:review')return{text:'Trace changed behaviour, then report findings with evidence.',skill:{...review,revision:'2'},changed:true}
    return{text:unslop.instructions,skill:unslop}},
  }})
  await w.page.goto(base+'/skill-insights')
  await expect(w.page.getByRole('heading',{name:'Skill insights',exact:true})).toBeVisible()
  await expect(w.page.getByRole('heading',{name:'Skills you reach for'})).toBeVisible()
  await expect(w.page.locator('.receipt')).toHaveCount(12)
  // Its words in the accent colour can be read on their card, and its times are written as the profile says.
  const faint=await w.page.evaluate(()=>{const rgb=c=>c.match(/[\d.]+/g).slice(0,3).map(Number),light=c=>rgb(c).map(v=>(v/=255)<=.04045?v/12.92:((v+.055)/1.055)**2.4).reduce((sum,v,i)=>sum+v*[.2126,.7152,.0722][i],0)
   return [...document.querySelectorAll('.insights .eyebrow, .panel > a')].map(el=>{let on=el;while(getComputedStyle(on).backgroundColor==='rgba(0, 0, 0, 0)')on=on.parentElement
    const [a,b]=[light(getComputedStyle(el).color),light(getComputedStyle(on).backgroundColor)].sort((x,y)=>y-x);return [el.textContent.trim(),Math.round((a+.05)/(b+.05)*100)/100]}).filter(([,ratio])=>ratio<4.5)})
  expect(faint).toEqual([])
  await expect(w.page.locator('.receipt-state small').first()).toHaveText(/^\d{4}-\d\d-\d\d \d\d:\d\d$/)
  // It is in Skills & tools, and its content starts and ends where the header does.
  await expect(w.page.getByRole('navigation',{name:'Skills & tools',exact:true})).toBeVisible()
  const [head,body]=await Promise.all(['.page-head','.insights'].map(at=>w.page.locator(at).boundingBox()))
  expect([body.x,body.width]).toEqual([head.x,head.width])
  expect(await w.page.evaluate(()=>[...document.querySelectorAll('.page-head *, .insights *')].filter(el=>el.checkVisibility()&&!el.closest('.vh')&&[...el.childNodes].some(n=>n.nodeType===3&&n.textContent.trim())&&parseFloat(getComputedStyle(el).fontSize)<14).map(el=>el.textContent.trim()))).toEqual([])
  if(width<500)expect(await w.page.evaluate(()=>[...document.querySelectorAll('.insights a, .insights button')].filter(el=>el.getBoundingClientRect().height<44).map(el=>el.textContent.trim().slice(0,40)))).toEqual([])
  await expect(w.page.locator('.usage-number')).toHaveText('1,200 reported input/output tokens across 1 linked session')
  await expect(w.page.locator('.evidence')).toContainText('500 cached tokens reported separately.')
  await w.page.getByRole('button',{name:'Factory stages',exact:true}).click()
  await expect(w.page.locator('.receipt')).toHaveCount(6)
  expect(await w.page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
  await w.page.screenshot({path:`${shots}/insights-${width}-${theme}.png`,fullPage:true})

  await w.page.goto(base+'/admin/system-skills')
  await expect(w.page.getByRole('heading',{name:'System skills',exact:true})).toBeVisible()
  await w.page.getByRole('button',{name:/Unslop.*Polish/}).click()
  await expect(w.page.getByLabel('Instructions',{exact:true})).toHaveValue(unslop.instructions)
  if(width<500)await expect(w.page.getByRole('heading',{name:'Edit system skill',exact:true})).toBeInViewport()
  await w.page.getByLabel('Name',{exact:true}).fill('Unslop for our interfaces')
  await w.page.getByRole('button',{name:'Save skill',exact:true}).click()
  await expect(w.page.getByText(/System skill saved\./)).toBeVisible()
  if(width<500)await expect(w.page.getByText(/System skill saved\./)).toBeInViewport()
  expect(choices.at(-1).skill.id).toBe('builtin:unslop')
  expect(await w.page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
  await w.page.screenshot({path:`${shots}/admin-${width}-${theme}.png`,fullPage:true})

  // The shared pipeline link opens its detail on desktop and phone.
  await w.page.goto(`${base}/factory?pipeline=${outcome.id}.a`)
  const design=w.page.locator('.detail .stages button').nth(1)
  await expect(design).toBeVisible();await design.click()
  // Picking a stage opens its panel; close it so the stage's skills line underneath can be used.
  await w.page.keyboard.press('Escape')
  const buddy=w.page.locator('[data-skill-buddy]')
  await expect(buddy.getByRole('heading',{name:'Skills for design'})).toBeVisible()
  // While nothing waits for the person the suggestions are one folded line, opened to read them.
  await buddy.getByRole('button',{name:'See skills',exact:true}).click()
  await expect(buddy.getByText('The pin for library:archived-skill was skipped: that skill is not available here.')).toBeVisible()
  // A saved skill the load would refuse says why, and has no button that opens it only to fail.
  await expect(buddy.getByText(tooLarge)).toBeVisible()
  await expect(buddy.getByRole('button',{name:'Review skill',exact:true})).toHaveCount(1)
  await buddy.getByRole('button',{name:'Review skill',exact:true}).click()
  await expect(buddy.locator('pre')).toContainText('CC BY 4.0')
  await buddy.getByRole('button',{name:'Use for this stage'}).click()
  await expect(buddy.getByRole('status')).toContainText('Selected')
  // Svelte trims the space at the start of an {#if}, so the dot once ran into the word before it.
  await expect(buddy.locator('.origin').first()).toHaveText('Reet built-in · Selected for stage')
  expect(choices.at(-1)).toMatchObject({outcomeId:outcome.id,pipeline:'a',stage:1,skillId:'builtin:unslop',action:'selected',revision:'reet-adaptation-1'})
  expect(await w.page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
  await w.page.screenshot({path:`${shots}/factory-${width}-${theme}.png`,fullPage:true})

  // A prepared skill on a stage sent back can be read, removed, or moved to its current version.
  await w.page.locator('.detail .stages button').nth(2).click()
  await w.page.keyboard.press('Escape')
  await expect(buddy.getByRole('heading',{name:'Skills for review'})).toBeVisible()
  const open=buddy.getByRole('button',{name:'See skills',exact:true})
  if(await open.count())await open.click()
  await expect(buddy.locator('.origin').first()).toHaveText('Reet built-in · Opening prompt prepared')
  // A held skill that is switched off since says so, and keeps its Remove.
  await expect(buddy.getByText(switchedOff)).toBeVisible()
  const remove=buddy.getByRole('button',{name:'Remove',exact:true})
  await expect(remove).toBeVisible()
  if(width<500)expect((await remove.boundingBox()).height).toBeGreaterThanOrEqual(44)
  await buddy.getByRole('button',{name:'Read guidance',exact:true}).click()
  await expect(buddy.getByText('This skill has changed since it was chosen. This is its current guidance.')).toBeVisible()
  await expect(buddy.locator('pre')).toContainText('report findings with evidence')
  expect(await w.page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
  await w.page.screenshot({path:`${shots}/factory-sent-back-${width}-${theme}.png`,fullPage:true})
  await buddy.getByRole('button',{name:'Use the current version',exact:true}).click()
  await expect(buddy.getByRole('status')).toContainText('Selected')
  expect(choices.at(-1)).toMatchObject({outcomeId:outcome.id,pipeline:'a',stage:2,skillId:'builtin:review',action:'selected',revision:'2'})
  await buddy.getByRole('button',{name:'Remove',exact:true}).click()
  await expect(buddy.getByRole('status')).toContainText('Removed from this stage.')
  expect(choices.at(-1)).toMatchObject({outcomeId:outcome.id,pipeline:'a',stage:2,skillId:'builtin:review',action:'dismissed'})
  // The stage in hand takes a skill for its next start, and a running session can be sent one.
  await w.page.locator('.detail .stages button').nth(0).click()
  await w.page.keyboard.press('Escape')
  await expect(buddy.getByRole('heading',{name:'Skills for code'})).toBeVisible()
  const hand=buddy.getByRole('button',{name:'See skills',exact:true})
  if(await hand.count())await hand.click()
  await buddy.getByRole('button',{name:'Review skill',exact:true}).click()
  // Not chosen yet, so there is nothing to send; a prepared skill was already in the opening prompt.
  await expect(buddy.getByRole('button',{name:'Send to the running session',exact:true})).toHaveCount(0)
  await buddy.screenshot({path:`${shots}/factory-in-hand-${width}-${theme}.png`})
  await buddy.getByRole('button',{name:'Use for this stage'}).click()
  await expect(buddy.getByRole('status')).toHaveText('Selected. Used when this stage starts again; a session that is already running keeps what it started with.')
  expect(choices.at(-1)).toMatchObject({outcomeId:outcome.id,pipeline:'a',stage:0,skillId:'builtin:unslop',action:'selected'})
  expect(choices.at(-1).requestId).toBeUndefined()
  await buddy.getByRole('button',{name:'Read guidance',exact:true}).click()
  if(width<500)expect((await buddy.getByRole('button',{name:'Send to the running session',exact:true}).boundingBox()).height).toBeGreaterThanOrEqual(44)
  await buddy.getByRole('button',{name:'Send to the running session',exact:true}).click()
  await expect(buddy.getByRole('alert')).toContainText('Bad gateway')
  expect(lostSends).toHaveLength(1)
  await buddy.getByRole('button',{name:'Read guidance',exact:true}).click()
  await buddy.getByRole('button',{name:'Send to the running session',exact:true}).click()
  // The reason stays once the list has been read again.
  await expect(buddy.getByRole('alert')).toContainText(uncertain)
  expect(lostSends).toHaveLength(2)
  expect(lostSends[1].requestId).toBe(lostSends[0].requestId)
  await buddy.getByRole('button',{name:'Read guidance',exact:true}).click()
  await buddy.getByRole('button',{name:'Send to the running session',exact:true}).click()
  await expect(buddy.getByRole('status')).toHaveText('Sent to the running session, and kept for this stage if it starts again.')
  expect(choices.at(-1)).toMatchObject({outcomeId:outcome.id,pipeline:'a',stage:0,skillId:'builtin:unslop',action:'sent'})
  expect(choices.at(-1).requestId).toMatch(/^[0-9a-f]{32}$/)
  // A 502 may come after the message was queued, so the repeat names the same request and is not sent twice.
  expect(choices.at(-1).requestId).toBe(lostSends[0].requestId)
  await expect(buddy.locator('.origin').first()).toHaveText('Reet built-in · Sent to the running session')
  expect(await w.page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
  await w.page.screenshot({path:`${shots}/factory-sent-${width}-${theme}.png`,fullPage:true})
  // A skill too large to paste is read as the installed copy it is used through, and can still be chosen.
  await w.page.locator('.detail .stages button').nth(3).click()
  await w.page.keyboard.press('Escape')
  await expect(buddy.getByRole('heading',{name:'Skills for test'})).toBeVisible()
  const big=buddy.getByRole('button',{name:'See skills',exact:true})
  if(await big.count())await big.click()
  await buddy.getByRole('button',{name:'Review skill',exact:true}).click()
  await expect(buddy.getByText("This skill is used through its installed copy on the stage's machine: it is too large to paste, or it has files beside its SKILL.md.")).toBeVisible()
  await expect(buddy.locator('.preview pre')).toHaveCount(0)
  await buddy.getByRole('button',{name:'Use for this stage',exact:true}).click()
  await expect(buddy.getByRole('status')).toContainText('Selected')
  expect(choices.at(-1)).toMatchObject({outcomeId:outcome.id,pipeline:'a',stage:3,skillId:huge.id,action:'selected'})
  await w.page.screenshot({path:`${shots}/factory-installed-${width}-${theme}.png`,fullPage:true})
  expect(w.errors).toEqual([])
  await w.context.close()
 }
 console.log('Skill insights, system skill administration and per-stage Unslop selection passed at desktop and phone widths.')
}finally{await browser.close()}

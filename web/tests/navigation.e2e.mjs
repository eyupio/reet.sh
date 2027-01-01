// Navigation contract: the areas the landing page sells are one click away, notifications live in the account menu,
// and each area keeps one name wherever it appears.
import { chromium, expect } from '@playwright/test'
import { openWorkspace, owner, skill, terminalMachine, active } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})
// REET_E2E_ONLY=<section> runs one section, so each can be watched failing before its fix.
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name
const open = options => openWorkspace(browser, options)
const tabs = page => page.getByRole('navigation',{name:'Main navigation'})

try {
 // Support belongs to an instance whose operator turned the support desk on; without it there is no entry, no admin tab
 // and no page, so a plain self-hosted install never offers a ticket nobody could answer.
 if (run('support is absent unless the support desk is on')) {
  const {context,page,errors} = await open({width:1440,status:{supportDesk:false}})
  await page.goto(`${base}/support`)
  await expect.poll(() => page.title()).toBe('Page not found · reet.sh')
  await page.goto(`${base}/admin/overview`)
  await expect(page.getByRole('navigation',{name:'Instance administration',exact:true}).getByRole('link',{name:'Email',exact:true})).toBeVisible()
  await expect(page.getByRole('navigation',{name:'Instance administration',exact:true}).getByRole('link',{name:'Support',exact:true})).toHaveCount(0)
  await page.getByRole('button',{name:/^More/}).first().click()
  await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Support',exact:true})).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
 }

 // The desktop tabs are Home, Sessions, Machines and Skills for a writer, with Home current at /, the Jump search and
 // the bell beside them; the rest of the old navigation sits under the separate More panel, and Activity is in Account.
 if (run('writer desktop shows five tabs with Home current')) {
  const {context,page,errors} = await open({width:1440})
  await page.goto(base)
  await expect(page.getByRole('heading',{name:'Home',exact:true,level:1})).toBeVisible()
  expect(await page.title()).toBe('Home · reet.sh')
  const top = await tabs(page).getByRole('link').allInnerTexts()
  expect(top.map(t=>t.trim())).toEqual(['Home','Sessions','Factory','Desks','Machines','Skills'])
  await expect(tabs(page).getByRole('link',{name:'Home',exact:true})).toHaveAttribute('aria-current','page')
  for (const [name,href] of [['Home','/'],['Sessions','/sessions'],['Factory','/factory'],['Desks','/desks'],['Machines','/machines'],['Skills','/skills']])
   await expect(tabs(page).getByRole('link',{name,exact:true})).toHaveAttribute('href',href)
  // Activity is no longer a top-level tab: it lives inside the account.
  await expect(tabs(page).getByRole('link',{name:'Activity',exact:true})).toHaveCount(0)
  // The bell is a button named for the Needs you count; with nothing waiting it carries no badge.
  const bell = page.getByRole('button',{name:'Needs you: 0',exact:true})
  await expect(bell).toBeVisible()
  await expect(bell.locator('.badge')).toHaveCount(0)
  // With nothing waiting the bell is quiet: not in the warning colour.
  const colours = await page.evaluate(()=>({bell:getComputedStyle(document.querySelector('.bell-button')).color,warn:getComputedStyle(document.documentElement).getPropertyValue('--warn').trim()}))
  const hex = c=>'#'+c.match(/\d+/g).slice(0,3).map(n=>Number(n).toString(16).padStart(2,'0')).join('')
  expect(hex(colours.bell)).not.toBe(colours.warn.toLowerCase())
  await bell.click()
  await expect(page.getByRole('banner').getByText('Nothing needs you.',{exact:true})).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('banner').getByText('Nothing needs you.',{exact:true})).toBeHidden()
  await expect(bell).toBeFocused()
  // The search box is there, and / focuses it from anywhere but a field.
  const jump = page.getByRole('combobox',{name:'Jump to a session, project, skill or machine'})
  await expect(jump).toBeVisible()
  await page.locator('main').click({position:{x:5,y:5}})
  await page.keyboard.press('/')
  await expect(jump).toBeFocused()
  await expect(jump).toHaveValue('')
  // One row: the header stays the mock-up's slim bar.
  const h = await page.evaluate(()=>document.querySelector('.site-header').getBoundingClientRect().height)
  expect(h).toBeLessThanOrEqual(72)
  expect(errors).toEqual([])
  await context.close()
 }

 // Jump finds sessions, folder projects, skills and machines the workspace already has, and opens the matching page (a
 // project on Home, chosen; a skill on its shelf card).
 if (run('jump')) {
  let seen = false
  // A session that failed and has not been seen: it waits for the person (one that only finished would not).
  const session = {id:'s1',agentId:'a',projectId:'fp1',title:'Refactor the store layer',state:'ended',exitCode:1,attention:'failed',attentionAt:Date.now()-30000,changedSinceSeen:true,createdAt:Date.now(),updatedAt:Date.now()}
  const project = {id:'fp1',host:'a',machine:'studio',dir:'/home/dev/store',name:'Store rewrite',isRepo:true,baseBranch:'',worktreeDefault:'inherit',defaultTool:'',defaultModel:'',hasStarterPrompt:false,note:'',position:0,createdAt:1,updatedAt:1,version:1}
  const {context,page,errors} = await open({width:1440,skills:[skill('code-review')],terminalStatus:active,terminalMachines:[terminalMachine('a','studio',true)],
   routes:{'/api/v2/terminal/sessions':()=>({sessions:[{...session,changedSinceSeen:!seen}]}),'/api/v2/terminal/sessions/s1/seen':()=>{seen=true;return{seenAt:Date.now()}},'/api/v2/folder-projects':{projects:[project],savedWaiting:0}}})
  await page.goto(`${base}/skills`)
  // The bell and document title reflect Needs you on non-Home pages too, and Mark seen clears them.
  const bell = page.getByRole('button',{name:'Needs you: 1',exact:true})
  await expect(bell).toBeVisible()
  expect(await page.title()).toBe('(1) Skills · reet.sh')
  await bell.click()
  const panel = page.getByRole('banner').getByRole('region',{name:'Needs you'})
  await expect(panel.getByText('Refactor the store layer',{exact:true})).toBeVisible()
  await expect(panel.getByText('Store rewrite · studio',{exact:true})).toBeVisible()
  await panel.getByRole('button',{name:'Mark seen: Refactor the store layer',exact:true}).click()
  await expect(page.getByRole('button',{name:'Needs you: 0',exact:true})).toBeVisible()
  expect(await page.title()).toBe('Skills · reet.sh')
  await page.keyboard.press('Escape')
  const jump = page.getByRole('combobox',{name:'Jump to a session, project, skill or machine'})
  await jump.fill('store')
  const results = page.getByRole('listbox',{name:'Jump results'})
  await expect(results.getByRole('option')).toHaveCount(2)
  await expect(results.getByRole('option',{name:/Refactor the store layer/})).toHaveAttribute('href','/sessions?agent=a&session=s1')
  await expect(results.getByRole('option',{name:/Store rewrite/})).toHaveAttribute('href','/?project=fp1')
  await jump.fill('code')
  await expect(results.getByRole('option',{name:/code-review/})).toHaveAttribute('href','/skills?skill=demo%2Ftoolkit%2Fcode-review')
  await expect(results.getByRole('option',{name:/code-review/})).toContainText('Skill ·')
  await jump.fill('stud')
  await expect(results.getByRole('option',{name:/studio/})).toHaveAttribute('href','/machines?machine=studio')
  await jump.press('ArrowDown')
  await expect(results.getByRole('option',{name:/studio/})).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(results).toBeHidden()
  await expect(jump).toBeFocused()
  await jump.fill('nothing like it')
  await expect(page.getByText('Nothing matches.',{exact:true})).toBeVisible()
  expect(errors).toEqual([])
  await context.close()
 }

 // Jump reads sessions and Projects when it is first used and holds them for 15 seconds, but a skill list that finishes
 // loading after that first use must still be found: the skills answer is held back here, Jump is used before it arrives,
 // and the skill appears once it has. (The list used to be built once, so the skill was missing for the 15 seconds.)
 if (run('jump finds a skill that finished loading after it was first used')) {
  const {context,page,errors} = await open({width:1440,skills:[skill('code-review')]})
  await page.route('**/api/skills*', async route => { await new Promise(resolve => setTimeout(resolve, 1500)); await route.fallback() })
  await page.goto(`${base}/skills`)
  const jump = page.getByRole('combobox',{name:'Jump to a session, project, skill or machine'})
  await jump.fill('code')
  const results = page.getByRole('listbox',{name:'Jump results'})
  await expect(results.getByRole('option',{name:/code-review/})).toHaveAttribute('href','/skills?skill=demo%2Ftoolkit%2Fcode-review')
  await expect(results.getByRole('option',{name:/code-review/})).toContainText('Skill ·')
  expect(errors).toEqual([])
  await context.close()
 }

 // A phone has six items along the bottom: Home, Sessions, Factory, Desks, Machines and More, 64 px tall with 44 px targets
 // that neither overlap nor clip their labels at any phone width; More lists the rest (not Desks: it is on the bar).
 if (run('phone shows six bottom items and More lists the rest')) {
  for (const width of [320,360,390,412]) {
   const {context,page,errors} = await open({width,touch:true})
   await page.goto(base)
   await expect(page.getByRole('heading',{name:'Home',exact:true,level:1})).toBeVisible()
   const bar = tabs(page)
   const items = await bar.locator(':scope a, :scope button').allInnerTexts()
   expect(items.map(t=>t.trim())).toEqual(['Home','Sessions','Factory','Desks','Machines','More'])
   await expect(bar.getByRole('link',{name:'Desks',exact:true})).toHaveAttribute('href','/desks')
   const m = await bar.evaluate(el=>{const r=el.getBoundingClientRect();return{bottom:r.bottom,height:r.height,targets:[...el.querySelectorAll('a,button')].map(a=>{const b=a.getBoundingClientRect(),label=a.querySelector('span'),l=label.getBoundingClientRect();return{name:label.textContent.trim(),left:b.left,right:b.right,w:b.width,h:b.height,labelLeft:l.left,labelRight:l.right,clipped:label.scrollWidth>label.clientWidth+0.5,size:parseFloat(getComputedStyle(label).fontSize)}})}})
   expect(m.height).toBeGreaterThanOrEqual(64)
   expect(Math.round(m.bottom)).toBe(812)
   m.targets.forEach((t,i)=>{
    expect(t.w,`${t.name} width at ${width}px`).toBeGreaterThanOrEqual(44); expect(t.h,`${t.name} height at ${width}px`).toBeGreaterThanOrEqual(44)
    expect(t.size,`${t.name} label size at ${width}px`).toBeGreaterThanOrEqual(14)
    expect(t.clipped,`${t.name} label clipped at ${width}px`).toBe(false)
    expect(t.labelLeft,`${t.name} label inside its tab at ${width}px`).toBeGreaterThanOrEqual(t.left-0.5); expect(t.labelRight).toBeLessThanOrEqual(t.right+0.5)
    if(i)expect(t.left,`${t.name} clear of ${m.targets[i-1].name} at ${width}px`).toBeGreaterThanOrEqual(m.targets[i-1].right-0.5)
   })
   expect(m.targets.at(-1).right).toBeLessThanOrEqual(width+0.5)
   await expect(bar.getByRole('link',{name:'Home'})).toHaveAttribute('aria-current','page')
   // The top bar holds the logo, Jump, the bell and the account; no desktop tabs.
   const bell = page.getByRole('button',{name:'Needs you: 0',exact:true})
   await expect(bell).toBeVisible()
   // Its panel opens inside the screen, even at 320 px.
   await bell.click()
   const panel = await page.getByRole('banner').getByText('Nothing needs you.',{exact:true}).locator('..').evaluate(el=>{const r=el.getBoundingClientRect();return{left:r.left,right:r.right}})
   expect(panel.left, `bell panel left edge at ${width}px`).toBeGreaterThanOrEqual(0)
   expect(panel.right, `bell panel right edge at ${width}px`).toBeLessThanOrEqual(width)
   await page.keyboard.press('Escape')
   // The More button is a disclosure. The first Tab reaches its first link and Escape returns to the trigger.
   await expect(bar.getByRole('button',{name:'More'})).toHaveAttribute('aria-expanded','false')
   await bar.getByRole('button',{name:'More'}).click()
   const more = page.getByRole('navigation',{name:'More pages'})
   await expect(more).toBeVisible()
   const links = await more.getByRole('link').allInnerTexts()
   // Neither Control (folded into Home and Machines) nor Activity (in the account) is under More any more.
   expect(links.map(t=>t.replace(/\s+/g,' ').trim())).toEqual(['Skills','Prompts','Setups','Lists','Write a skill','Skill insights','Usage','Teams & organisations','Community','Support','Documentation','Personal settings Applies to your account','Instance administration Applies to everyone on this instance'])
   // Where the account menu is only a circle, More lists both kinds of settings and says who each applies to.
   await expect(more.getByRole('region',{name:'Settings'}).getByRole('link')).toHaveCount(2)
   await expect(more.getByRole('link',{name:'Personal settings'})).toHaveAttribute('href','/account/profile')
   await expect(more.getByRole('link',{name:'Instance administration'})).toHaveAttribute('href','/admin/overview')
   await expect(more.getByRole('link',{name:'Desks',exact:true})).toHaveCount(0)
   await expect(bar.getByRole('button',{name:'More'})).toHaveAttribute('aria-expanded','true')
   await page.keyboard.press('Tab')
   await expect(more.getByRole('link',{name:'Skills',exact:true})).toBeFocused()
   await page.keyboard.press('Escape')
   await expect(more).toBeHidden()
   await expect(bar.getByRole('button',{name:'More'})).toBeFocused()
   expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
   // The last thing on the page (the footer, or the main area on Home, which has none) can be scrolled clear of the bar.
   // Home's lists arrive after first paint and grow <main>, so scroll and measure together until it settles.
   await expect.poll(async()=>{
    await page.evaluate(()=>scrollTo(0,document.documentElement.scrollHeight))
    return page.locator('footer, main').last().evaluate(el=>el.getBoundingClientRect().bottom)
   }).toBeLessThanOrEqual(812-64+1)
   expect(errors).toEqual([])
   await context.close()
  }
  // A tablet keeps the bar's five tabs at the top, with More there too.
  const {context,page} = await open({width:834,touch:true})
  await page.goto(base)
  const items = await tabs(page).locator(':scope a, :scope button').evaluateAll(els=>els.filter(e=>e.getClientRects().length).map(e=>e.textContent.trim()))
  expect(items).toEqual(['Home','Sessions','Factory','Desks','Machines','More'])
  const top = await tabs(page).evaluate(el=>el.getBoundingClientRect().top)
  expect(top).toBeLessThan(80)
  const moreButton = tabs(page).getByRole('button',{name:'More'})
  await moreButton.click()
  const morePanel = page.getByRole('navigation',{name:'More pages'})
  await expect(morePanel.getByRole('link',{name:'Skills',exact:true})).toBeVisible()
  await expect(moreButton).toHaveAttribute('aria-expanded','true')
  const buttonBox = await moreButton.boundingBox()
  const panelBox = await morePanel.boundingBox()
  expect(panelBox.y).toBeGreaterThan(buttonBox.y + buttonBox.height)
  expect(Math.abs((panelBox.x + panelBox.width) - (buttonBox.x + buttonBox.width))).toBeLessThanOrEqual(1)
  await page.keyboard.press('Escape')
  // Every link in the account menu is a 44 px target on a touch tablet.
  await page.locator('summary[aria-label^="Account menu"]').click()
  const heights = await page.locator('details:has(summary[aria-label^="Account menu"]) .panel').locator('a, button').evaluateAll(els=>els.map(e=>[e.textContent.trim(),e.getBoundingClientRect().height]))
  expect(heights.length).toBeGreaterThan(0)
  for (const [name,h] of heights) expect(h, `${name} target height at 834px touch`).toBeGreaterThanOrEqual(44)
  await context.close()
  // A touch screen 1100 px or wider keeps Jump in the bar, 44 px tall.
  const wide = await open({width:1180,touch:true})
  await wide.page.goto(base)
  const field = await wide.page.locator('header .jump').boundingBox()
  expect(field.height).toBeGreaterThanOrEqual(44)
  await wide.context.close()
 }

 // Desks is a primary tab like its neighbours: a link in the main navigation, current on /desks and on a desk, reached by
 // Tab in the order it is drawn, with a visible focus ring. At 1100 px and on a narrow tablet the tabs stay clear of Jump.
 if (run('desks is a primary tab')) {
  const {context,page,errors} = await open({width:1440})
  for (const path of ['/desks','/desks/d1']) {
   await page.goto(`${base}${path}`)
   await expect(tabs(page).getByRole('link',{name:'Desks',exact:true})).toHaveAttribute('aria-current','page')
   await expect(tabs(page).locator('[aria-current="page"]')).toHaveCount(1)
  }
  await page.goto(base)
  const order = []
  await tabs(page).getByRole('link',{name:'Home',exact:true}).focus()
  for (let i = 0; i < 6; i++) {
   order.push(await page.evaluate(()=>document.activeElement.textContent.trim()))
   if (order.at(-1) === 'Desks') {
    const ring = await page.evaluate(()=>{const s=getComputedStyle(document.activeElement);return{style:s.outlineStyle,width:parseFloat(s.outlineWidth)}})
    expect(ring.style).not.toBe('none'); expect(ring.width).toBeGreaterThanOrEqual(2)
   }
   await page.keyboard.press('Tab')
  }
  expect(order).toEqual(['Home','Sessions','Factory','Desks','Machines','Skills'])
  for (const width of [1100,1280,1099,950,834,799,700,651]) {
   await page.setViewportSize({width,height:812})
   // The page settles into the new width's layout (Home's rail and columns follow it) before it is measured.
   await expect.poll(()=>page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),{message:`no sideways scroll at ${width}px`}).toBe(true)
   const fit = await page.evaluate(()=>{
    const nav=document.querySelector('.shell-bar > .top-tabs')
    const shown=[...nav.querySelectorAll('a,.more')].filter(e=>e.getClientRects().length).map(e=>e.getBoundingClientRect())
    const after=[...document.querySelectorAll('.shell-bar > .jump, .shell-bar > .search-button, .shell-bar > .bell')].filter(e=>getComputedStyle(e).display!=='none').map(e=>e.getBoundingClientRect()).filter(r=>r.width)
    return {right:Math.max(...shown.map(r=>r.right)),next:Math.min(...after.map(r=>r.left)),overflow:nav.scrollWidth-nav.clientWidth,scroll:document.documentElement.scrollWidth<=innerWidth,widths:shown.map(r=>r.width)}
   })
   expect(fit.overflow, `the tabs fit inside their own box at ${width}px`).toBeLessThanOrEqual(0)
   expect(fit.right, `tabs clear of Jump and the bell at ${width}px`).toBeLessThanOrEqual(fit.next)
   for (const w of fit.widths) expect(w, `each tab a 44 px target at ${width}px`).toBeGreaterThanOrEqual(44)
   expect(fit.scroll, `no sideways scroll at ${width}px`).toBe(true)
  }
  expect(errors).toEqual([])
  await context.close()
 }

 // Wide touch devices also use the phone bar when landscape leaves little vertical room.
 if (run('short landscape keeps overflow reachable')) {
  const {context,page,errors} = await open({width:1180,height:480,touch:true})
  await page.goto(base)
  await tabs(page).getByRole('button',{name:'More',exact:true}).click()
  const more = page.getByRole('navigation',{name:'More pages'})
  await expect(more.getByRole('link',{name:'Skills',exact:true})).toBeVisible()
  await page.keyboard.press('Escape')
  await page.setViewportSize({width:1180,height:812})
  await expect(tabs(page).getByRole('link',{name:'Skills',exact:true})).toBeVisible()
  await tabs(page).getByRole('button',{name:'More',exact:true}).click()
  await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Skills',exact:true})).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
 }

 // Nothing the old navigation reached is lost: every former destination is a tab or sits under the separate More panel.
 // Projects left More: folder projects live in Home's rail, and /projects goes there. Control left too (R4): it is folded
 // into Home and Machines, and /control goes to Home; the Sessions tab is /sessions.
 if (run('Control no longer under More')) {
  const {context,page,errors} = await open({width:1440})
  await page.goto(base)
  await tabs(page).getByRole('button',{name:'More',exact:true}).click()
  const more = page.getByRole('navigation',{name:'More pages'})
  const names = await more.getByRole('link').allInnerTexts()
  expect(names.map(t=>t.trim())).toEqual(['Prompts','Setups','Lists','Write a skill','Skill insights','Usage','Teams & organisations','Community','Support','Documentation'])
  await expect(more.getByRole('region',{name:'Skills & tools'}).getByRole('link')).toHaveText(['Prompts','Setups','Lists','Write a skill','Skill insights'])
  await expect(more.getByRole('region',{name:'Help & community'}).getByRole('link')).toHaveText(['Community','Support','Documentation'])
  await expect(more.getByRole('region',{name:'Workspace'}).getByRole('link')).toHaveText(['Usage','Teams & organisations'])
  const hrefs = [...await tabs(page).getByRole('link').evaluateAll(els=>els.map(e=>e.getAttribute('href'))), ...await more.getByRole('link').evaluateAll(els=>els.map(e=>e.getAttribute('href')))]
  for (const former of ['/machines','/sessions','/skills','/profiles','/shared','/community','/support','/spaces','/hosting'])
   expect(hrefs, `${former} is reachable`).toContain(former)
  await expect(page.locator('a[href="/control"], a[href="/terminals"]')).toHaveCount(0)
  await expect(more.getByRole('link',{name:'Control'})).toHaveCount(0)
  await page.locator('summary[aria-label^="Account menu"]').click()
  await expect(more).toBeHidden()
  const account = page.locator('.account .panel')
  await expect(account.getByRole('link')).toHaveCount(3)
  await expect(account.getByRole('link',{name:/^Personal settings/})).toHaveAttribute('href','/account/profile')
  await expect(account.getByRole('link',{name:/^Instance administration/})).toHaveAttribute('href','/admin/overview')
  // Personal and instance settings are available from one place.
  await expect(page.locator('.panel').getByRole('link',{name:/^Notifications/})).toHaveAttribute('href','/notifications')
  await expect(page.locator('.panel').getByRole('group',{name:'Theme'})).toBeVisible()
  expect(errors).toEqual([])
  await context.close()
 }

 // Members and viewers have personal settings. An open instance has no avatar, so its administration stays in More.
 if (run('settings entry points follow account permissions')) {
  for (const role of ['member','viewer']) {
   const { context, page, errors } = await open({ width: 834, status: { user: { ...owner, role } } })
   await page.goto(base)
   await page.locator('summary[aria-label^="Account menu"]').click()
   const account = page.locator('.account .panel')
   await expect(account.getByRole('link',{name:/^Personal settings/})).toBeVisible()
   await expect(account.getByRole('link',{name:/^Instance administration/})).toHaveCount(0)
   await account.getByRole('link',{name:/^Personal settings/}).click()
   await expect(page).toHaveURL(`${base}/account/profile`)
   await expect(page.getByRole('heading',{level:1,name:'Profile',exact:true})).toBeVisible()
   expect(errors).toEqual([])
   await context.close()
  }
  const { context, page } = await open({ width: 834, status: { mode: 'none', user: null } })
  await page.goto(base)
  await tabs(page).getByRole('button',{name:'More',exact:true}).click()
  await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Instance administration'})).toHaveAttribute('href','/admin/overview')
  await context.close()
 }

 // Projects is no longer under More, in the account menu or the phone's More sheet: the rail on Home has them.
 if (run('Projects no longer under More')) {
  for (const [width,touch] of [[1440,false],[390,true]]) {
   const {context,page,errors} = await open({width,touch})
   await page.goto(base)
   if (touch) {
    await page.getByRole('navigation',{name:'Main navigation'}).getByRole('button',{name:'More'}).click()
    await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Setups'})).toBeVisible()
    await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Control'})).toHaveCount(0)
    await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Projects'})).toHaveCount(0)
   } else {
    await tabs(page).getByRole('button',{name:'More',exact:true}).click()
    await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Setups'})).toBeVisible()
    await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Projects'})).toHaveCount(0)
   }
   await expect(page.locator('a[href="/projects"], a[href^="/projects/"]')).toHaveCount(0)
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // Old addresses keep working (R4, R17): /control goes to Home, /terminals to /sessions keeping its query (so an old link to
 // a session still opens it), and /projects to Home, where folder projects live.
 if (run('/control and /terminals redirect keeping the query')) {
  const {context,page,errors} = await open({width:1440})
  await page.goto(`${base}/control`)
  await expect(page).toHaveURL(`${base}/`)
  expect(await page.title()).toBe('Home · reet.sh')
  await expect(tabs(page).getByRole('link',{name:'Home',exact:true})).toHaveAttribute('aria-current','page')
  await page.goto(`${base}/control?view=x#machines`)
  await expect(page).toHaveURL(`${base}/`)
  await page.goto(`${base}/terminals`)
  await expect(page).toHaveURL(`${base}/sessions`)
  expect(await page.title()).toBe('Sessions · reet.sh')
  await expect(page.getByRole('heading',{name:'Sessions',level:1})).toBeVisible()
  await expect(tabs(page).getByRole('link',{name:'Sessions',exact:true})).toHaveAttribute('aria-current','page')
  await page.goto(`${base}/terminals?agent=a&session=s1`)
  await expect(page).toHaveURL(/\/sessions\?agent=a&session=s1/)
  await expect(tabs(page).getByRole('link',{name:'Sessions',exact:true})).toHaveAttribute('aria-current','page')
  // The session address opens the session, not the list.
  await expect(page.getByRole('region',{name:'Remote terminal workspace'})).toBeVisible()
  // A trailing slash is the same address: /sessions/ is the list, and /sessions/ with a session opens it.
  await page.goto(`${base}/sessions/`)
  await expect(page).toHaveURL(`${base}/sessions`)
  await expect(page.getByRole('heading',{name:'Sessions',level:1})).toBeVisible()
  await page.goto(`${base}/sessions/?agent=a&session=s1#x`)
  await expect(page).toHaveURL(`${base}/sessions?agent=a&session=s1#x`)
  await expect(page.getByRole('region',{name:'Remote terminal workspace'})).toBeVisible()
  await page.goto(`${base}/projects`)
  await expect(page).toHaveURL(`${base}/`)
  expect(await page.title()).toBe('Home · reet.sh')
  expect(errors).toEqual([])
  await context.close()
 }

 // Activity is the account's list, newest first, grouped by day and filterable; the old /activity address goes to the
 // account section without a reload, and an instance without accounts keeps its own Activity page.
 if (run('/activity lists the account activity')) {
  // Midday, on the page's clock too: an entry from half a minute ago is not "Today" just after midnight.
  const noon = new Date().setUTCHours(12,0,0,0)
  const events = [{id:3,at:noon-30000,source:'ui',action:'project-delete',detail:JSON.stringify({name:'Site'})},{id:2,at:noon-120000,source:'ui',action:'project-create',detail:JSON.stringify({name:'Site',members:2})},{id:1,at:noon-180000,source:'ui',action:'add',detail:JSON.stringify({name:'Toolkit'})}]
  const {context,page,errors} = await open({width:1440,routes:{'/api/events':{events}}})
  await page.clock.setFixedTime(noon)
  await page.goto(`${base}/account/profile`)
  // Activity sits in the Data & activity dropdown of Account's row.
  const accountRow = page.getByRole('navigation',{name:'Personal settings',exact:true})
  await accountRow.locator('.desktop details.nav-group > summary',{hasText:'Data & activity'}).click()
  await expect(accountRow.getByRole('link',{name:'Activity'}).first()).toHaveAttribute('href','/account/activity')
  // The old top-level address opens the account's Activity section and is rewritten to the account address.
  await page.goto(`${base}/activity`)
  await expect(page).toHaveURL(`${base}/account/activity`)
  expect(await page.title()).toBe('Activity · Personal settings · reet.sh')
  await expect(page.getByRole('heading',{name:'Activity',level:2})).toBeVisible()
  const lines = await page.locator('main ul.events .label').allInnerTexts()
  expect(lines).toEqual(['Deleted project Site','Created project Site with 2 repositories','Added Toolkit'])
  await expect(accountRow.locator('.desktop details.nav-group > summary',{hasText:'Data & activity'})).toHaveClass(/current/)
  await accountRow.locator('.desktop details.nav-group > summary',{hasText:'Data & activity'}).click()
  await expect(accountRow.getByRole('link',{name:'Activity'}).first()).toHaveAttribute('aria-current','page')
  // Grouped by day, with a filter for each area present and counts that add up.
  await expect(page.getByRole('heading',{name:'Today',level:3})).toBeVisible()
  const filters = page.getByRole('group',{name:'Filter activity'}).getByRole('button')
  await expect(filters.getByText('All')).toBeVisible()
  await expect(page.getByRole('group',{name:'Filter activity'}).getByRole('button',{name:/^Projects/})).toHaveAttribute('aria-pressed','false')
  await page.getByRole('group',{name:'Filter activity'}).getByRole('button',{name:/^Skills/}).click()
  await expect(page.getByRole('group',{name:'Filter activity'}).getByRole('button',{name:/^Skills/})).toHaveAttribute('aria-pressed','true')
  await expect(page.locator('main ul.events .label')).toHaveText(['Added Toolkit'])
  await page.goto(`${base}/account#activity`)
  await expect(page).toHaveURL(`${base}/account/activity`)
  await expect(page.locator('main ul.events li')).toHaveCount(3)
  await page.goto(`${base}/account/activity`)
  await expect(page).toHaveURL(`${base}/account/activity`)
  expect(errors).toEqual([])
  await context.close()
  // An open instance has no accounts: Activity keeps its own page and does not call it "Your account".
  const openMode = await open({width:1440,status:{mode:'none',user:null},routes:{'/api/events':{events}}})
  await openMode.page.goto(`${base}/activity`)
  await expect(openMode.page.locator('main ul.events li')).toHaveCount(3)
  await expect(openMode.page.getByText('Your account',{exact:true})).toHaveCount(0)
  await expect(openMode.page.getByRole('heading',{name:'Activity',level:1})).toBeVisible()
  await openMode.context.close()
 }

 // Only a writer in accounts mode can open sessions: a viewer, a single-token sign-in and an open instance get no Sessions tab
 // and no bell, and More still reaches every page they could reach before.
 if (run('viewer sees no Sessions tab and no bell')) {
  for (const [what,options] of [['viewer',{status:{user:{...owner,role:'viewer'}}}],['token',{status:{mode:'token',user:null},token:true}],['open',{status:{mode:'none',user:null}}]]) {
   const {context,page,errors} = await open({width:1440,...options})
   if (options.token) await page.addInitScript(()=>localStorage.setItem('reet-token','fixture-token'))
   await page.goto(base)
   await expect(page.getByRole('region',{name:'Your machines',exact:true})).toBeVisible()
   const top = await tabs(page).getByRole('link').allInnerTexts()
   // An account viewer has no Activity tab (it lives in their account); a token or open sign-in has nowhere else to put it.
   expect(top.map(t=>t.trim()), what).toEqual(options.status?.mode === 'none' || options.status?.mode === 'token' ? ['Home','Machines','Skills','Activity'] : ['Home','Machines','Skills'])
   await expect(page.getByRole('button',{name:/^Needs you/})).toHaveCount(0)
   await expect(page.getByRole('link',{name:'Sessions'})).toHaveCount(0)
   expect(errors, what).toEqual([])
   await context.close()
   const phone = await open({width:390,touch:true,...options})
   if (options.token) await phone.page.addInitScript(()=>localStorage.setItem('reet-token','fixture-token'))
   await phone.page.goto(base)
   await expect(phone.page.getByRole('region',{name:'Your machines',exact:true})).toBeVisible()
   const bar = await tabs(phone.page).locator(':scope a, :scope button').allInnerTexts()
   expect(bar.map(t=>t.trim()), `${what} phone`).toEqual(['Home','Machines','More'])
   await expect(phone.page.getByRole('button',{name:/^Needs you/})).toHaveCount(0)
   await phone.context.close()
  }
 }

 // The tab for the page in view, and only that tab, carries aria-current="page"; a page under More marks More.
 if (run('tab links use aria-current=page')) {
  for (const [path,link] of [['/','Home'],['/sessions','Sessions'],['/machines','Machines'],['/skills','Skills']]) {
   const {context,page} = await open({width:1440})
   await page.goto(`${base}${path}`)
   await expect(tabs(page).getByRole('link',{name:link,exact:true})).toHaveAttribute('aria-current','page')
   await expect(tabs(page).locator('[aria-current]')).toHaveCount(1)
   await context.close()
  }
  // Sync belongs to Machines: the Machines tab and its Sync subtab are current, and More has no Sync link.
  {
   const {context,page} = await open({width:1440})
   await page.goto(`${base}/sync`)
   await expect(tabs(page).getByRole('link',{name:'Machines',exact:true})).toHaveAttribute('aria-current','page')
   await expect(tabs(page).locator('[aria-current]')).toHaveCount(1)
   await expect(tabs(page).getByRole('button',{name:/^More/})).not.toHaveClass(/current/)
   await expect(page.locator('nav[aria-label="Machines"]').getByRole('link',{name:'Sync',exact:true})).toHaveAttribute('aria-current','page')
   await tabs(page).getByRole('button',{name:/^More/}).click()
   await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Sync',exact:true})).toHaveCount(0)
   await context.close()
  }
  // A page that is only under More still marks More and its own link.
  {
   const {context,page} = await open({width:1440})
   await page.goto(`${base}/profiles`)
   await expect(tabs(page).locator('[aria-current]')).toHaveCount(0)
   const menu = page.locator('summary[aria-label^="Account menu"]')
   await expect(menu).not.toHaveClass(/active/)
   const more = tabs(page).getByRole('button',{name:/^More/})
   await expect(more).toHaveClass(/current/)
   await more.click()
   await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Setups',exact:true})).toHaveAttribute('aria-current','page')
   await context.close()
  }
  const {context,page} = await open({width:390,touch:true})
  await page.goto(`${base}/sync`)
  await expect(tabs(page).getByRole('link',{name:'Machines',exact:true})).toHaveAttribute('aria-current','page')
  await expect(tabs(page).getByRole('button',{name:/^More/})).not.toHaveClass(/current/)
  // On a phone the section row is folded into one menu showing the current page; open it to reach the links.
  await expect(page.locator('nav[aria-label="Machines"] summary')).toContainText('Sync')
  await page.locator('nav[aria-label="Machines"] summary').click()
  await expect(page.locator('nav[aria-label="Machines"]').getByRole('link',{name:'Sync',exact:true})).toHaveAttribute('aria-current','page')
  await tabs(page).getByRole('button',{name:/^More/}).click()
  await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Sync'})).toHaveCount(0)
  await context.close()
 }

 // On a phone, Jump opens a search row; with the keyboard up while typing in it, the tab bar steps aside and the field stays above the keyboard.
 if (run('phone search with the keyboard open hides the tab bar')) {
  for (const width of [320,390]) {
   const {context,page,errors} = await open({width,touch:true})
   await page.addInitScript(()=>{
    const events=new EventTarget(),real=window.visualViewport
    let height=null
    const visual={get width(){return innerWidth},get height(){return height??innerHeight},offsetTop:0,offsetLeft:0,pageTop:0,pageLeft:0,scale:1,
     addEventListener:(...args)=>{events.addEventListener(...args);real?.addEventListener(...args)},removeEventListener:(...args)=>{events.removeEventListener(...args);real?.removeEventListener(...args)}}
    Object.defineProperty(window,'visualViewport',{configurable:true,get:()=>visual})
    window.__keyboard=value=>{height=value;events.dispatchEvent(new Event('resize'))}
   })
   await page.goto(base)
   const bar = tabs(page)
   await expect(bar).toBeVisible()
   // The keyboard over the page without the search focused (another field) leaves the bar alone.
   await page.evaluate(()=>window.__keyboard(420))
   await page.waitForTimeout(100)
   await expect(bar).toBeVisible()
   await page.evaluate(()=>window.__keyboard(null))
   await page.getByRole('button',{name:'Jump to a session, project, skill or machine'}).click()
   const jump = page.getByRole('combobox',{name:'Jump to a session, project, skill or machine'})
   await expect(jump).toBeFocused()
   const size = await jump.evaluate(el=>parseFloat(getComputedStyle(el).fontSize))
   expect(size, 'search input 16px so focusing never zooms').toBeGreaterThanOrEqual(16)
   await page.evaluate(()=>window.__keyboard(420))
   await expect(bar).toBeHidden()
   const box = await jump.boundingBox()
   expect(box.y + box.height).toBeLessThanOrEqual(420)
   expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
   await page.evaluate(()=>window.__keyboard(null))
   await expect(bar).toBeVisible()
   await page.evaluate(()=>window.__keyboard(420))
   await expect(bar).toBeHidden()
   await jump.blur()
   await expect(bar).toBeVisible()
   expect(errors).toEqual([])
   await context.close()
  }
 }

 // Notifications are in the account menu, with the unread count on the menu button and beside the link.
 if (run('notifications')) {
  const {context,page} = await open({width:1440,unread:3})
  await page.goto(base)
  const menu = page.getByRole('group').locator('summary[aria-label^="Account menu"]')
  await expect(menu).toHaveAttribute('aria-label',/3 unread notifications/)
  await menu.click()
  const link = page.locator('.panel').getByRole('link',{name:/^Notifications/})
  await expect(link).toHaveAttribute('href','/notifications')
  await expect(link).toContainText('3')
  await context.close()
  const quiet = await open({width:1440,unread:0})
  await quiet.page.goto(base)
  await expect(quiet.page.locator('summary[aria-label^="Account menu"]')).not.toHaveAttribute('aria-label',/unread/)
  await quiet.page.goto(`${base}/notifications`)
  await expect(quiet.page.locator('summary[aria-label^="Account menu"]')).toHaveClass(/active/)
  await quiet.context.close()
 }

 // One name per area: Skills, Setups, Sync.
 if (run('names')) {
  const {context,page} = await open({width:1440,skills:[skill('code-review')],terminalStatus:active,terminalMachines:[terminalMachine('a','dev-laptop',true)]})
  await page.goto(`${base}/skills`)
  await expect(page.getByRole('heading',{name:'Skills',exact:true})).toBeVisible()
  expect(await page.title()).toMatch(/^Skills ·/)
  // Machines follow the library, so there is nothing to start: the header has one line about them, which opens Sync.
  await expect(page.locator('main a.sync-chip')).toHaveAttribute('href','/sync')
  await expect(page.getByRole('button',{name:'Sync all machines',exact:true})).toHaveCount(0)
  await page.getByRole('button',{name:/^More/}).first().click()
  await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Sync',exact:true})).toHaveCount(0)
  await expect(page.getByRole('navigation',{name:'More pages'}).getByRole('link',{name:'Write a skill',exact:true})).toHaveAttribute('href','/hosting')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('link',{name:'Distribute skills'})).toHaveCount(0)
  await expect(page.getByText('Reusable AI setups')).toHaveCount(0)
  await expect(page.getByText('Skills & fleet sync')).toHaveCount(0)
  await page.goto(`${base}/machines`)
  // Control is folded into Home and Machines (R4), so the Machines page no longer calls itself Control.
  await expect(page.locator('main .page-head > .row nav')).toHaveAttribute('aria-label','Machines')
  await expect(page.locator('main').getByText('Control',{exact:true})).toHaveCount(0)
  await expect(page.getByText('Your control centre')).toHaveCount(0)
  const tabs = await page.locator('nav[aria-label="Machines"]').getByRole('link').allInnerTexts()
  expect(tabs.map(t=>t.trim())).toEqual(['Inventory & connection','Sync'])
  await context.close()
 }
 // Light, dark or system can be chosen from the account menu, takes effect at once, and is saved to the profile.
 if (run('theme')) {
  const {context,page,state} = await open({width:1440})
  await page.goto(base)
  await expect(page.getByRole('heading',{name:'Home',exact:true,level:1})).toBeVisible()
  await page.locator('summary[aria-label^="Account menu"]').click()
  const group = page.locator('.panel').getByRole('group',{name:'Theme'})
  await expect(group.getByRole('button',{name:'Light'})).toHaveAttribute('aria-pressed','true')
  await group.getByRole('button',{name:'Dark'}).click()
  await expect(group.getByRole('button',{name:'Dark'})).toHaveAttribute('aria-pressed','true')
  expect(await page.evaluate(()=>document.documentElement.dataset.theme)).toBe('dark')
  await expect.poll(()=>state.patches).toContainEqual({theme:'dark'})
  await group.getByRole('button',{name:'Match this device'}).click()
  expect(await page.evaluate(()=>document.documentElement.dataset.theme)).toBeUndefined()
  await expect.poll(()=>state.patches).toContainEqual({theme:'system'})
  await context.close()
 }

 // A theme chosen in the menu is what the open Profile form saves next, so changing another preference does not put the old theme back.
 if (run('theme-form')) {
  const {context,page,state} = await open({width:1440})
  await page.goto(`${base}/account/profile`)
  const select = page.locator('label:has(> span:text-is("Theme")) select')
  await expect(select).toHaveValue('light')
  await page.locator('summary[aria-label^="Account menu"]').click()
  await page.locator('.panel').getByRole('group',{name:'Theme'}).getByRole('button',{name:'Dark'}).click()
  await expect(select).toHaveValue('dark')
  // Close the menu as a person would: with the section row on one line the Save button sits under the open panel.
  await page.keyboard.press('Escape')
  await expect(page.locator('details[open] .panel')).toHaveCount(0)
  await page.getByPlaceholder('Europe/London').fill('Europe/Paris')
  await page.getByRole('button',{name:'Save profile'}).click()
  await expect.poll(()=>state.patches.some(p=>p.timezone==='Europe/Paris')).toBe(true)
  expect(state.patches.find(p=>p.timezone==='Europe/Paris').theme).toBe('dark')
  expect(await page.evaluate(()=>document.documentElement.dataset.theme)).toBe('dark')
  await context.close()
 }

 // The signed-in header is one row on a phone and does not overflow at the widths either side of the menu breakpoint.
 if (run('header')) {
  for (const [width,maxHeight] of [[375,100],[651,72],[1001,72],[1024,72],[1100,72],[1180,72]]) {
   const {context,page} = await open({width,unread:12})
   await page.goto(base)
   await expect(page.getByRole('heading',{name:'Home',exact:true,level:1})).toBeVisible()
   const m = await page.evaluate(()=>({overflow:document.documentElement.scrollWidth-innerWidth,height:document.querySelector('.site-header').getBoundingClientRect().height}))
   expect(m.overflow, `header overflow at ${width}px`).toBeLessThanOrEqual(0)
   expect(m.height, `header height at ${width}px`).toBeLessThanOrEqual(maxHeight)
   await context.close()
  }
 }
 // Fonts are reet's own: every font request goes to this origin, the headings, body and code faces all load, and none fails.
 if (run('fonts')) {
  const {context,page,errors} = await open({width:1440})
  const fonts = [], failed = []
  page.on('request',r=>{if(r.resourceType()==='font')fonts.push(r.url())})
  page.on('requestfailed',r=>{if(r.resourceType()==='font')failed.push(r.url())})
  await page.goto(base)
  await expect(page.getByRole('heading',{name:'Home',exact:true,level:1})).toBeVisible()
  await page.evaluate(()=>document.fonts.ready)
  const loaded = await page.evaluate(()=>[...document.fonts].filter(f=>f.status==='loaded').map(f=>`${f.family.replace(/"/g,'')} ${f.weight}`))
  for (const face of ['Fraunces 600','IBM Plex Sans 400']) expect(loaded, `${face} loaded`).toContain(face)
  expect(fonts.length, 'fonts were requested').toBeGreaterThan(0)
  for (const url of fonts) expect(new URL(url).origin, url).toBe(new URL(base).origin)
  expect(failed).toEqual([])
  expect(errors).toEqual([])
  await context.close()
 }
 console.log('Navigation: the desktop tabs in order (Home, Sessions, Factory, Desks, Machines, Skills) with Home current, the bell and Jump, six phone bar items with More fitting at 320 to 412 px, Desks current on a desk and reached by Tab in order with a focus ring, the tabs clear of Jump at 651 to 1280 px, every former page reachable, Control gone from More, /control to Home and /terminals to /sessions with its query, /projects to Home and Projects no longer under More, /activity to the account Activity section (its own page on an open instance), no Sessions or bell for viewers, token and open sign-ins, aria-current, phone search with the keyboard up, notifications in the account menu, one name per area, same-origin fonts.')
} finally {await browser.close()}

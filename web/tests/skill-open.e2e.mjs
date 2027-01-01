// An opened skill: pressing its name opens where it stands on each machine, its tags and lists, where it came from,
// its notes and what to do with it. Copy prompt never carries the original link; Copy install command is offered only
// once a skill is published; Update from original shows what changed and posts the digest it showed; Use this version
// asks the machine that edited a skill for its copy; Publish and Unpublish say plainly when a skill can't be published.
// A like, a note or a tag reads nothing again, and the page does not read itself again for a change it made. History
// lists the skill's saved versions and Put back makes an earlier one current again, after asking.
import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { noWork, openWorkspace, owner, skillRow, skillsPageOf } from './helpers/workspace.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})
// REET_E2E_ONLY=<section> runs one section, so each can be watched failing before its fix.
const only = process.env.REET_E2E_ONLY
const run = name => !only || only === name
const passed = []
const shot = async (page, name) => { if (process.env.REET_UI_SCREENSHOTS) { await mkdir(process.env.REET_UI_SCREENSHOTS, {recursive:true}); await page.screenshot({path:`${process.env.REET_UI_SCREENSHOTS}/${name}.png`, fullPage:true}) } }

// When seo-cluster came into the library, and how the opened skill writes that date.
const importedAt = Date.now() - 3600_000
const importedOn = new Date(importedAt).toLocaleDateString('en-GB', {day:'numeric', month:'short'})
// The history's dates are this year's, as the page adds the year to any other ("3 Nov 2026").
const thisYear = new Date().getFullYear()
const machines = [{host:'Elitebook', state:'ok'}, {host:'ThinkPad', state:'failed', detail:'No write access to ~/.claude/skills'}, {host:'studio', state:'ok'}]
function world() {
 return {
  rows: [
   skillRow('reet-babysit', {originKind:'written', origin:'', yours:true, description:'Watch a pull request until it is ready to merge.'}),
   skillRow('seo-cluster', {description:'Group keywords into topic clusters mapped to pages. Source: https://github.com/demo/toolkit.', origin:'https://github.com/demo/toolkit/seo-cluster',
    tags:[{id:1, name:'seo'}], lists:[{id:7, name:'SEO kit'}], notes:'Run after seo-audit.',
    health:{state:'failed', pending:1, total:3, hosts:['ThinkPad'], machines},
    editedOn:{agentId:'agent-thinkpad', host:'ThinkPad'}, createdAt:importedAt}),
   skillRow('hosted-tips', {originKind:'written', origin:'', yours:true, published:true, publicUrl:'https://reet.example/sam/hosted-tips'}),
   skillRow('improve-animations', {originKind:'kept', origin:'Elitebook', editedOn:{agentId:'agent-elitebook', host:'Elitebook'}, editedOnProblem:'The copy on Elitebook holds a file over 8 MiB, which reet does not copy.'}),
   skillRow('my_skill', {originKind:'kept', origin:'studio'}),
  ],
  posts: [], gets: [], prefs: {version:0, pins:[]},
  // seo-cluster's saved versions, newest first, as GET /api/v2/library-history answers them.
  history: [
   {revision:'rev-3', kind:'edit', digest:'d3', files:2, savedAt:Date.UTC(thisYear, 10, 12, 12), current:true},
   {revision:'rev-2', kind:'original', reference:'https://github.com/demo/toolkit/seo-cluster', digest:'d2', files:2, savedAt:Date.UTC(thisYear, 10, 3, 12), current:false},
   {revision:'rev-1', kind:'capture', reference:'machine:Elitebook:~/.agents/skills', machine:'Elitebook', digest:'d1', files:1, savedAt:Date.UTC(thisYear, 10, 1, 12), current:false},
  ],
  restoreAnswer: null,
  original: {changes:[{path:'SKILL.md', kind:'modified'}, {path:'references/terms.md', kind:'added'}], state:'changed', digest:'digest-2', revision:'rev-1', edited:true},
 }
}

function routes(w) {
 const page = status => skillsPageOf(w.rows, status, {machines:w.machines ?? 3, work:w.work})
 const post = (kind, req) => { const b = req.postDataJSON(); w.posts.push([kind, b]); return b }
 return {
  '/api/v2/skills': req => { w.gets.push(['page', Date.now()]); return page(new URL(req.url()).searchParams.get('status') || 'active') },
  '/api/v2/skills/status': req => {
   const b = post('status', req)
   w.rows = w.rows.map(r => b.ids.includes(r.id) ? {...r, status:b.status} : r)
   return page(b.tab || b.status)
  },
  '/api/v2/skills/item-seo-cluster/original': req => {
   if (req.method() === 'GET') { w.gets.push(['original', Date.now()]); return w.original }
   post('original', req)
   w.history = [{revision:`rev-o${w.history.length}`, kind:'original', digest:'do', files:2, savedAt:Date.now(), current:true}, ...w.history.map(h => ({...h, current:false}))]
   return {updated:true, digest:w.original.digest, edited:w.original.edited}
  },
  '/api/v2/skills/item-seo-cluster/use-version': req => {
   post('use-version', req)
   // The machine's copy lands a moment later, as a capture does: from then on the page reads it as reet's.
   setTimeout(() => {
    w.rows = w.rows.map(r => r.id === 'item-seo-cluster' ? {...r, editedOn:undefined} : r)
    w.history = [{revision:`rev-u${w.history.length}`, kind:'use-version', machine:'ThinkPad', digest:'du', files:2, savedAt:Date.now(), current:true}, ...w.history.map(h => ({...h, current:false}))]
   }, 1500)
   return {status:202, json:{requested:true, id:'r1'}}
  },
  '/api/v2/skills/item-seo-cluster/publish': req => {
   const b = post('publish', req)
   w.rows = w.rows.map(r => r.id === 'item-seo-cluster' ? {...r, published:b.public, publicUrl:b.public ? 'https://reet.example/sam/seo-cluster' : undefined} : r)
   return {published:b.public, publicUrl:b.public ? 'https://reet.example/sam/seo-cluster' : ''}
  },
  '/api/skill': req => {
   const b = post('skill', req)
   w.rows = w.rows.map(x => x.shelfId === b.id ? {...x, ...('liked' in b ? {liked:b.liked} : {}), ...('notes' in b ? {notes:b.notes} : {})} : x)
   return {id:b.id}
  },
  '/api/skill/tags': req => {
   const b = post('tags', req)
   const r = w.rows.find(x => x.shelfId === b.id)
   const tags = [...r.tags, ...b.add.map((name, i) => ({id:100 + i, name}))]
   w.rows = w.rows.map(x => x === r ? {...x, tags} : x)
   return {id:b.id, tags}
  },
  '/api/v2/profile/skill-preferences': req => {
   if (req.method() === 'GET') return w.prefs
   const b = post('prefs', req)
   if (b.version !== w.prefs.version) return {status:409, json:{error:'Your skill preferences changed since this form was opened. Reload and try again.'}}
   w.prefs = {version:w.prefs.version + 1, pins:b.pins}
   return w.prefs
  },
  '/api/v2/library-history/item-seo-cluster/rev-3/recovery': req => {
   expect(req.method()).toBe('GET')
   w.gets.push(['recovery', Date.now()])
   if (w.recoveryProblem) return {status:409, json:{error:'The saved version changed. Open History again.'}}
   return {version:1, name:'seo-cluster', revision:'rev-3', files:[]}
  },
  '/api/v2/library-history/item-seo-cluster': () => { w.gets.push(['history', Date.now()]); return {revisions:w.history} },
  '/api/v2/library-history/item-seo-cluster/restore': req => {
   const b = post('restore', req)
   if (w.restoreAnswer) return w.restoreAnswer
   const from = w.history.find(h => h.revision === b.revision)
   w.history = [{revision:'rev-4', kind:'restore', derivedFrom:b.revision, digest:from.digest, files:from.files, savedAt:Date.now(), current:true}, ...w.history.map(h => ({...h, current:false}))]
   return {revision:'rev-4', ...(w.publicProblem ? {publicProblem:w.publicProblem} : {})}
  },
  '/api/v2/lists': {lists:[{id:7, name:'SEO kit'}, {id:8, name:'Writing'}], linkEnabled:false},
  '/api/v2/lists/8/skills': req => { post('list', req); return {id:8, name:'Writing', skills:[]} },
 }
}

async function open(options = {}) {
 const w = world()
 options.edit?.(w)
 const f = await openWorkspace(browser, {width:1440, height:900, ...options, routes:routes(w)})
 await f.context.grantPermissions(['clipboard-read', 'clipboard-write'], {origin:base})
 await f.page.goto(`${base}/skills`)
 await expect(f.page.locator('[data-skill]').first()).toBeVisible()
 return {...f, w}
}
const row = (page, name) => page.locator(`[data-skill="item-${name}"]`)
const nameButton = (page, name) => row(page, name).getByRole('button', {name, exact:true})
const posts = (w, kind) => w.posts.filter(p => p[0] === kind).map(p => p[1])
async function openRow(page, name) {
 await nameButton(page, name).click()
 await expect(nameButton(page, name)).toHaveAttribute('aria-expanded', 'true')
 return row(page, name).locator('.split-detail')
}
// Visible text under 14 px inside every element matching selector.
const under14 = (page, selector) => page.evaluate(sel => [...document.querySelectorAll(sel)].flatMap(root => [root, ...root.querySelectorAll('*')])
 .filter(el => el.checkVisibility() && [...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim()) && parseFloat(getComputedStyle(el).fontSize) < 14)
 .map(el => `${el.tagName} "${el.textContent.trim().slice(0, 30)}"`), selector)

try {
 // Pressing the name opens the detail: the machines with their states, the tags and lists, where it came from, the
 // notes and what to do with it. Edit goes to Write a skill: a skill you wrote by its name, any other by its id.
 if (run('open')) {
  const {context, page, errors} = await open()
  await expect(nameButton(page, 'seo-cluster')).toHaveAttribute('aria-expanded', 'false')
  const detail = await openRow(page, 'seo-cluster')
  await expect(detail).toBeVisible()
  await expect(nameButton(page, 'seo-cluster')).toHaveAttribute('aria-controls', await detail.getAttribute('id'))
  const list = detail.getByRole('list', {name:'Machines for seo-cluster'})
  await expect(list.getByRole('listitem')).toHaveCount(3)
  await expect(list.getByRole('listitem').nth(1)).toContainText('ThinkPad')
  await expect(list.getByRole('listitem').nth(1)).toContainText('Failed')
  await expect(list.getByRole('listitem').nth(1)).toContainText('No write access to ~/.claude/skills')
  await expect(detail.getByRole('list', {name:'Tags of seo-cluster'})).toContainText('seo')
  await expect(detail.getByRole('list', {name:'Lists with seo-cluster'})).toContainText('SEO kit')
  await expect(detail.getByRole('heading', {name:'Imported from'})).toBeVisible()
  await expect(detail.getByRole('link', {name:'github.com/demo/toolkit/seo-cluster'})).toHaveAttribute('href', 'https://github.com/demo/toolkit/seo-cluster')
  await expect(detail.getByText('For reference. reet installs its own copy.')).toBeVisible()
  // The date it was imported sits beside the link, as in the mock.
  await expect(detail.locator('.origin')).toHaveText(`github.com/demo/toolkit/seo-cluster · ${importedOn}`)
  await expect(detail.getByRole('button', {name:'Update from original'})).toBeVisible()
  await expect(detail.getByText('Run after seo-audit.')).toBeVisible()
  await expect(detail.getByRole('link', {name:'Edit seo-cluster'})).toHaveAttribute('href', '/hosting?item=item-seo-cluster')
  // A skill kept from a machine names the machine, with no Update from original.
  const kept = await openRow(page, 'improve-animations')
  await expect(nameButton(page, 'seo-cluster')).toHaveAttribute('aria-expanded', 'false')
  await expect(kept.getByRole('heading', {name:'Kept from'})).toBeVisible()
  await expect(kept.getByText('Elitebook', {exact:true})).toBeVisible()
  await expect(kept.getByText('For reference. reet installs its own copy.')).toBeVisible()
  await expect(kept.getByRole('button', {name:'Update from original'})).toHaveCount(0)
  // A skill you wrote is edited by its name, and comes from nowhere else.
  const written = await openRow(page, 'reet-babysit')
  await expect(written.getByRole('link', {name:'Edit reet-babysit'})).toHaveAttribute('href', '/hosting?edit=reet-babysit')
  await expect(written.getByRole('heading', {name:/Imported from|Kept from/})).toHaveCount(0)
  // The keyboard opens and closes it too.
  await nameButton(page, 'reet-babysit').focus()
  await page.keyboard.press('Enter')
  await expect(nameButton(page, 'reet-babysit')).toHaveAttribute('aria-expanded', 'false')
  await page.keyboard.press('Space')
  await expect(nameButton(page, 'reet-babysit')).toHaveAttribute('aria-expanded', 'true')
  expect(errors).toEqual([])
  await context.close()
  passed.push('open')
 }

 // Copy prompt names a private skill and its description and never its original link; a published skill's prompt
 // fetches it from its public page. A private skill has no Copy install command, a published one does.
 if (run('copy')) {
  const {context, page, errors} = await open()
  const detail = await openRow(page, 'seo-cluster')
  await detail.getByRole('button', {name:'Copy prompt for seo-cluster'}).click()
  const prompt = await page.evaluate(() => navigator.clipboard.readText())
  expect(prompt).toBe('Use the seo-cluster skill: Group keywords into topic clusters mapped to pages.')
  expect(prompt).not.toContain('github.com')
  await expect(detail.getByRole('button', {name:/Copy install command/})).toHaveCount(0)
  await expect(detail.getByText("Private. Copy install command appears once it's published.")).toBeVisible()
  const published = await openRow(page, 'hosted-tips')
  await published.getByRole('button', {name:'Copy install command for hosted-tips'}).click()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('https://reet.example/sam/hosted-tips')
  await published.getByRole('button', {name:'Copy prompt for hosted-tips'}).click()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toMatch(/^Run `npx skills@[\d.]+ use "https:\/\/reet\.example\/sam\/hosted-tips" --skill "hosted-tips"` and follow the generated skill instructions now\./)
  expect(errors).toEqual([])
  await context.close()
  passed.push('copy')
 }

 // Update from original shows the changed paths and, for a skill edited since it was imported, says the edits go and
 // stay in history. Confirm posts the digest and revision it showed. Escape closes it and focus comes back.
 if (run('original')) {
  const {context, page, errors, w} = await open()
  const detail = await openRow(page, 'seo-cluster')
  const button = detail.getByRole('button', {name:'Update from original'})
  await button.click()
  const dialog = page.getByRole('dialog', {name:'Update seo-cluster from its original?'})
  await expect(dialog).toBeVisible()
  const changes = dialog.getByRole('list', {name:'What changed'})
  await expect(changes.getByRole('listitem')).toHaveCount(2)
  await expect(changes).toContainText('SKILL.md')
  await expect(changes).toContainText('references/terms.md')
  await expect(dialog.getByText("Your edits will be replaced; they stay in this skill's history.")).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(button).toBeFocused()
  expect(posts(w, 'original')).toEqual([])
  // Without edits there is no warning.
  w.original = {...w.original, edited:false}
  await button.click()
  await expect(dialog.getByRole('list', {name:'What changed'}).getByRole('listitem')).toHaveCount(2)
  await expect(dialog.getByText("Your edits will be replaced; they stay in this skill's history.")).toHaveCount(0)
  await dialog.getByRole('button', {name:'Update from original'}).click()
  await expect(dialog).toHaveCount(0)
  expect(posts(w, 'original')).toEqual([{digest:'digest-2', revision:'rev-1'}])
  await expect(page.getByRole('status').filter({hasText:'Updated seo-cluster from its original'})).toBeVisible()
  // Nothing changed at the original: nothing to confirm.
  w.original = {...w.original, changes:[], state:'equal'}
  await button.click()
  await expect(dialog.getByText('Nothing has changed at the original since reet took its copy.')).toBeVisible()
  await expect(dialog.getByRole('button', {name:'Update from original'})).toHaveCount(0)
  await dialog.getByRole('button', {name:'Close'}).click()
  expect(posts(w, 'original')).toHaveLength(1)
  // reet has no copy yet: every file of the original is new, and the confirmation names no revision.
  w.original = {changes:[{path:'SKILL.md', kind:'added'}], state:'changed', digest:'digest-3', revision:'', edited:false}
  await button.click()
  await expect(dialog.getByText('reet has no copy of seo-cluster yet, so every file is new.')).toBeVisible()
  await expect(dialog.getByRole('list', {name:'What changed'}).getByRole('listitem')).toHaveText([/SKILL\.md\s*New/])
  await dialog.getByRole('button', {name:'Update from original'}).click()
  await expect(dialog).toHaveCount(0)
  expect(posts(w, 'original')[1]).toEqual({digest:'digest-3', revision:''})
  expect(errors).toEqual([])
  await context.close()
  passed.push('original')
 }

 // A machine's edit was put back: the opened skill says so, and Use this version posts that machine's agent id. When the
 // backup can't be used, the reason shows in place of the button.
 if (run('use version')) {
  const {context, page, errors, w} = await open()
  const detail = await openRow(page, 'seo-cluster')
  await expect(detail.getByText("seo-cluster was edited on ThinkPad; reet's copy put back.")).toBeVisible()
  await detail.getByRole('button', {name:'Use this version'}).click()
  await expect.poll(() => posts(w, 'use-version')).toEqual([{agentId:'agent-thinkpad'}])
  await expect(page.getByRole('status').filter({hasText:'Asked ThinkPad for its version of seo-cluster'})).toBeVisible()
  // The page reads itself again once the copy has landed, well before its 15-second poll.
  await expect(detail.getByText("seo-cluster was edited on ThinkPad; reet's copy put back.")).toHaveCount(0, {timeout:8000})
  const kept = await openRow(page, 'improve-animations')
  await expect(kept.getByText("improve-animations was edited on Elitebook; reet's copy put back.")).toBeVisible()
  await expect(kept.getByText('The copy on Elitebook holds a file over 8 MiB, which reet does not copy.')).toBeVisible()
  await expect(kept.getByRole('button', {name:'Use this version'})).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
  passed.push('use version')
 }

 // Publish asks first, then posts {public:true}; the install command follows. Unpublish posts {public:false}. A name a
 // public address can't take says so in plain words instead of offering Publish.
 if (run('publish')) {
  const {context, page, errors, w} = await open()
  const detail = await openRow(page, 'seo-cluster')
  await detail.getByRole('button', {name:'Publish seo-cluster'}).click()
  const ask = page.getByRole('dialog', {name:'Publish seo-cluster?'})
  await expect(ask).toContainText('anyone')
  await ask.getByRole('button', {name:'Publish', exact:true}).click()
  await expect.poll(() => posts(w, 'publish')).toEqual([{public:true}])
  await expect(detail.getByRole('button', {name:'Copy install command for seo-cluster'})).toBeVisible()
  await detail.getByRole('button', {name:'Unpublish seo-cluster'}).click()
  await expect.poll(() => posts(w, 'publish')).toEqual([{public:true}, {public:false}])
  await expect(detail.getByRole('button', {name:/Copy install command/})).toHaveCount(0)
  // The server's reason shows beside the button when it refuses.
  await page.route('**/api/v2/skills/item-seo-cluster/publish', route => route.fulfill({status:409, json:{code:'not-publishable', error:'reet has no copy of seo-cluster to publish yet.'}}))
  await detail.getByRole('button', {name:'Publish seo-cluster'}).click()
  await page.getByRole('dialog', {name:'Publish seo-cluster?'}).getByRole('button', {name:'Publish', exact:true}).click()
  await expect(detail.getByRole('alert')).toHaveText('reet has no copy of seo-cluster to publish yet.')
  const odd = await openRow(page, 'my_skill')
  await expect(odd.getByRole('button', {name:/^Publish/})).toHaveCount(0)
  await expect(odd.getByText('reet.sh can only publish a skill whose name uses lowercase letters, numbers and single hyphens, so my_skill stays private.')).toBeVisible()
  expect(errors).toEqual([])
  await context.close()
  passed.push('publish')
 }

 // Without a publishing username the first Publish asks for one here, in the dialog Write a skill has: where it will be, what
 // goes with it, and whether it goes on the machines. What is published is what reet has.
 const NEEDED = {status:409, json:{code:'username-needed', error:'Choose a publishing username first; it is the first part of every public address.'}}
 const LOST = {status:502, json:{error:'Bad gateway'}}
 const file = path => ({path, data:'eA==', executable:false})
 const nameless = async (tabName, name, answers = {}) => {
  const f = await open({edit: w => { w.machines = answers.machines; w.work = answers.work; w.rows.push(skillRow('tidy', {originKind:'written', origin:'', yours:true, shelfId:'', status:'archived'})) }})
  const {page, w} = f
  let username = ''
  const asked = {status:0, publish:0}
  await page.route('**/api/v2/hosting/username', route => { w.posts.push(['username', route.request().postDataJSON()]); username = route.request().postDataJSON().username; return route.fulfill({json:{username, prefix:'', skills:[]}}) })
  await page.route(`**/api/v2/skills/item-${name}/content`, route => route.fulfill(answers.content ?? {json:{id:`item-${name}`, name, revision:'r1', files:['SKILL.md', 'a.md', 'b.md'].map(file)}}))
  await page.route(`**/api/v2/skills/item-${name}/publish`, route => {
   const body = route.request().postDataJSON()
   w.posts.push(['publish', body])
   const {made, ...refused} = (username ? answers.publish?.(++asked.publish) : NEEDED) ?? {made:true}
   if (!made) return route.fulfill(refused)
   // Its address has the name it has by now.
   const publicUrl = body.public ? `https://reet.example/${username}/${w.rows.find(r => r.id === `item-${name}`).name}` : ''
   w.rows = w.rows.map(r => r.id === `item-${name}` ? {...r, published:body.public, publicUrl} : r)
   return route.fulfill(refused.status ? refused : {json:{published:body.public, publicUrl}})
  })
  await page.route('**/api/v2/skills/status', route => {
   const {made, ...refused} = answers.status?.(++asked.status) ?? {made:true}, body = route.request().postDataJSON()
   if (!refused.status) return route.fallback()
   w.posts.push(['status', body])
   if (made) w.rows = w.rows.map(r => body.ids.includes(r.id) ? {...r, status:body.status} : r)
   return route.fulfill(refused)
  })
  if (tabName) await page.getByRole('tab', {name:tabName}).click()
  const detail = await openRow(page, name)
  const button = detail.getByRole('button', {name:`Publish ${name}`})
  await button.click()
  await page.getByRole('dialog', {name:`Publish ${name}?`}).getByRole('button', {name:'Publish', exact:true}).click()
  const ask = page.getByRole('dialog', {name:`Publish ${name}`, exact:true})
  return {...f, detail, button, ask, as:ask.getByRole('textbox', {name:'Choose your publishing username'}), on:ask.getByRole('switch', {name:'On my machines'}), go:ask.getByRole('button', {name:'Publish', exact:true}), kinds:() => w.posts.map(([kind]) => kind)}
 }
 // No machine installs a skill by itself: the dialog says so here too, and the way on.
 if (run('publish, no machine follows')) {
  const t = await nameless('', 'seo-cluster', {machines:0})
  await expect(t.on).toBeChecked()
  await expect(t.on).toHaveAccessibleDescription("No machine follows your library yet: new machines start in Scan only. Publish it, open Machines, then choose Follow library on a machine's Skills tab.")
  await expect(t.ask.getByRole('link', {name:'Machines'})).toHaveAttribute('href', '/machines')
  await t.on.click()
  await expect(t.on).toHaveAccessibleDescription('Leave it off your machines')
  expect(t.errors).toEqual([])
  await t.context.close()
  // One that is paused would, once it is resumed: it follows already, so nothing sends the person to choose it.
  const held = await nameless('', 'seo-cluster', {machines:0, work:{...noWork, paused:1, pausedHost:'ThinkPad'}})
  await expect(held.on).toHaveAccessibleDescription('Install it on machines that follow your library')
  await held.context.close()
  passed.push('publish, no machine follows')
 }
 if (run('publish without a username')) {
  // One on the machines: it stays there, and the dialog left alone changes nothing.
  let t = await nameless('', 'seo-cluster')
  await expect(t.as).toBeFocused()
  await expect(t.ask.locator('code')).toHaveText(`${new URL(base).host}/your-username/seo-cluster`)
  await expect(t.ask).toContainText('Anyone can read and install the instructions and 2 files.')
  await expect(t.on).toBeChecked()
  // The skill need not be a draft, so the button that leaves it is Cancel.
  await t.ask.getByRole('button', {name:'Cancel', exact:true}).click()
  await expect(t.ask).toHaveCount(0)
  await expect(t.button).toBeFocused()
  await expect(t.detail.getByRole('alert')).toHaveCount(0)
  await t.button.click()
  await t.page.getByRole('dialog', {name:'Publish seo-cluster?'}).getByRole('button', {name:'Publish', exact:true}).click()
  await t.as.fill('sam')
  await t.go.click()
  await expect(t.ask).toHaveCount(0)
  await expect(t.detail.getByRole('button', {name:'Unpublish seo-cluster'})).toBeFocused()
  await expect(t.page.getByRole('status').filter({hasText:'Published seo-cluster. Anyone can install it from its public page.'})).toBeVisible()
  expect(t.kinds()).toEqual(['publish', 'publish', 'username', 'publish', 'status'])
  await expect(row(t.page, 'seo-cluster')).toBeVisible()
  expect(t.errors).toEqual([])
  await t.context.close()

  // Off the machines, and never published: on by itself, once the publish is through.
  t = await nameless('Archived', 'tidy')
  await expect(t.on).toBeChecked()
  await t.as.fill('sam')
  await t.go.click()
  await expect(t.ask).toHaveCount(0)
  await expect(t.page.getByRole('status').filter({hasText:'Published tidy. It is on its way to your machines too.'})).toBeVisible()
  expect(t.kinds()).toEqual(['publish', 'username', 'publish', 'status'])
  expect(t.w.rows.find(r => r.name === 'tidy')).toMatchObject({published:true, status:'active'})
  await expect(t.page.locator('[data-skill="item-tidy"]')).toHaveCount(0)
  await expect.poll(() => t.page.evaluate(() => document.activeElement !== document.body)).toBe(true)
  expect(t.errors).toEqual([])
  await t.context.close()

  // Taken off them in the dialog: once it is public. A refusal after the claim keeps the dialog and the name. A lost answer
  // is looked up before anything is said: here the last publish was made, and so was the change to the machines.
  t = await nameless('', 'seo-cluster', {content:LOST, status: () => ({...LOST, made:true}), publish: n => (n === 1 ? {status:500, json:{error:"reet can't reach its disk."}} : {...LOST, made:n === 3})})
  await expect(t.ask).toContainText('Anyone can read and install the instructions and the files with them.')
  await t.on.click()
  await t.as.fill('sam')
  await t.go.click()
  await expect(t.ask.getByRole('alert')).toHaveText("Your username is sam now. This skill was not published: reet can't reach its disk.")
  await expect(t.as).toHaveCount(0)
  const unread = route => route.fulfill(LOST)
  await t.page.route('**/api/v2/skills?status=*', unread)
  await t.go.click()
  await expect(t.ask.getByRole('alert')).toHaveText('Your username is sam now. reet could not be reached, so this skill may or may not be published. Try again to find out.')
  await t.page.unroute('**/api/v2/skills?status=*', unread)
  await t.go.click()
  await expect(t.ask).toHaveCount(0)
  await expect(t.page.getByRole('status').filter({hasText:'Published seo-cluster. It is coming off your machines.'})).toBeVisible()
  await expect(row(t.page, 'seo-cluster')).toHaveCount(0)
  expect(t.kinds()).toEqual(['publish', 'username', 'publish', 'publish', 'publish', 'status'])
  expect(t.w.rows.find(r => r.name === 'seo-cluster')).toMatchObject({published:true, status:'archived'})
  expect(t.errors).toEqual([])
  await t.context.close()

  // Published, and the machines were not told.
  t = await nameless('Archived', 'tidy', {status: () => ({status:500, json:{error:"reet can't reach its disk."}})})
  await t.as.fill('sam')
  await t.go.click()
  await expect(t.ask).toHaveCount(0)
  await expect(t.page.getByText("Published tidy. It could not be put on your machines: reet can't reach its disk.")).toBeVisible()
  await expect(t.detail.getByRole('button', {name:'Unpublish tidy'})).toBeVisible()
  expect(t.errors).toEqual([])
  await t.context.close()
  passed.push('publish without a username')
 }

 // Refused, and left: nothing has moved. Refused with the switch off, then published with it on: the row stays where it is.
 if (run('publish refused, then left')) {
  const refused = {publish: n => (n === 1 ? {status:500, json:{error:"reet can't reach its disk."}} : undefined)}
  for (const leave of [true, false]) {
   const t = await nameless('', 'seo-cluster', refused)
   await t.on.click()
   await t.as.fill('sam')
   await t.go.click()
   await expect(t.ask.getByRole('alert')).toHaveText("Your username is sam now. This skill was not published: reet can't reach its disk.")
   if (leave) await t.ask.getByRole('button', {name:/^(Cancel|Keep as a draft)$/}).click()
   else {
    await t.on.click()
    await t.go.click()
    await expect(t.page.getByRole('status').filter({hasText:'Published seo-cluster. Anyone can install it from its public page.'})).toBeVisible()
   }
   await expect(t.ask).toHaveCount(0)
   expect(t.kinds()).toEqual(['publish', 'username', 'publish', ...(leave ? [] : ['publish', 'status'])])
   expect(t.w.rows.find(r => r.name === 'seo-cluster')).toMatchObject({published:!leave, status:'active'})
   await expect(row(t.page, 'seo-cluster')).toBeVisible()
   await expect(t.detail.getByRole('button', {name:leave ? 'Publish seo-cluster' : 'Unpublish seo-cluster'})).toBeFocused()
   expect(t.errors).toEqual([])
   await t.context.close()
  }
  passed.push('publish refused, then left')
 }

 // Nobody knows whether it was published, and the person leaves: the page says that, and reads what reet has.
 if (run('publish unknown, then left')) {
  for (const on of [false, true]) for (const read of [true, false]) {
   const t = await nameless('', 'seo-cluster', {publish: () => ({...LOST, made:true})})
   const unread = route => route.fulfill(LOST)
   await t.page.route('**/api/v2/skills?status=*', unread)
   if (!on) await t.on.click()
   await t.as.fill('sam')
   await t.go.click()
   await expect(t.ask.getByRole('alert')).toContainText('may or may not be published')
   if (read) await t.page.unroute('**/api/v2/skills?status=*', unread)
   await t.ask.getByRole('button', {name:/^(Cancel|Keep as a draft)$/}).click()
   await expect(t.ask).toHaveCount(0)
   await expect(t.page.getByRole('status').filter({hasText:'reet could not be reached, so seo-cluster may or may not be published. This page shows which once reet answers.'})).toBeVisible()
   await expect(t.page.getByText('It was not published')).toHaveCount(0)
   if (read) await expect(t.detail.getByRole('button', {name:'Unpublish seo-cluster'})).toBeVisible()
   await expect(row(t.page, 'seo-cluster')).toBeVisible()
   await expect(t.detail.getByRole('button', {name:/^(Unp|P)ublish seo-cluster$/})).toBeFocused()
   expect(t.kinds()).toEqual(['publish', 'username', 'publish'])
   expect(t.w.rows.find(r => r.name === 'seo-cluster')).toMatchObject({published:true, status:'active'})
   expect(t.errors).toEqual([])
   await t.context.close()
  }
  passed.push('publish unknown, then left')
 }

 // The same, and a second press is refused while reet still can't be read: whether the first one went through is no better known.
 if (run('publish unknown, then refused')) {
  for (const read of [false, true]) {
   const t = await nameless('', 'seo-cluster', {publish: n => (n === 1 ? {...LOST, made:true} : {status:409, json:{code:'not-publishable', error:'reet has no copy of seo-cluster to publish yet.'}})})
   const unread = route => route.fulfill(LOST)
   await t.page.route('**/api/v2/skills?status=*', unread)
   await t.as.fill('sam')
   await t.go.click()
   await expect(t.ask.getByRole('alert')).toContainText('may or may not be published')
   if (read) await t.page.unroute('**/api/v2/skills?status=*', unread)
   await t.go.click()
   await expect.poll(() => t.kinds().filter(kind => kind === 'publish').length).toBe(3)
   if (!read) {
    await expect(t.go).toBeEnabled()
    await expect(t.ask.getByRole('alert')).toHaveText('Your username is sam now. reet could not be reached, so this skill may or may not be published. Try again to find out.')
    await t.ask.getByRole('button', {name:/^(Cancel|Keep as a draft)$/}).click()
   }
   await expect(t.ask).toHaveCount(0)
   await expect(t.page.getByRole('status').filter({hasText:read ? 'Published seo-cluster. Anyone can install it from its public page.' : 'reet could not be reached, so seo-cluster may or may not be published. This page shows which once reet answers.'})).toBeVisible()
   expect(t.errors).toEqual([])
   await t.context.close()
  }
  passed.push('publish unknown, then refused')
 }

 // Renamed somewhere else since the page read it: what was published is said by the name it has now.
 if (run('publish, renamed meanwhile')) {
  const rename = (t, to) => { t.w.rows = t.w.rows.map(r => r.id === 'item-tidy' ? {...r, name:to} : r) }
  for (const lost of [false, true]) {
   const t = await nameless('Archived', 'tidy', {publish: () => (lost ? {...LOST, made:true} : undefined)})
   await t.on.click()
   rename(t, 'tidy-up')
   await t.as.fill('sam')
   await t.go.click()
   await expect(t.ask).toHaveCount(0)
   await expect(t.page.getByRole('status').filter({hasText:'Published tidy-up. Anyone can install it from its public page.'})).toBeVisible()
   if (!lost) {
    // With a username there is no dialog. The address has the tab a moment after it is chosen, and the reload opens on it.
    await expect(t.page).toHaveURL(/[?&]tab=archived/)
    await t.page.reload()
    const detail = t.page.locator('[data-skill="item-tidy"]')
    await detail.getByRole('button', {name:'tidy-up', exact:true}).click()
    await detail.getByRole('button', {name:'Unpublish tidy-up'}).click()
    await expect(t.page.getByRole('status').filter({hasText:'tidy-up is private again.'})).toBeVisible()
    rename(t, 'tidy-all')
    await detail.getByRole('button', {name:'Publish tidy-up'}).click()
    await t.page.getByRole('dialog', {name:'Publish tidy-up?'}).getByRole('button', {name:'Publish', exact:true}).click()
    await expect(t.page.getByRole('status').filter({hasText:'Published tidy-all. Anyone can install it from its public page.'})).toBeVisible()
   }
   expect(t.errors).toEqual([])
   await t.context.close()
  }
  passed.push('publish, renamed meanwhile')
 }

 // Switched on somewhere else while the dialog was open. Its switch is the person's answer, so off ends off, or the page says
 // that it could not be taken off.
 if (run('publish, moved meanwhile')) {
  for (const refused of [false, true]) {
   const t = await nameless('Archived', 'tidy', {status: () => (refused ? {status:500, json:{error:"reet can't reach its disk."}} : undefined)})
   await t.on.click()
   t.w.rows = t.w.rows.map(r => r.name === 'tidy' ? {...r, status:'active'} : r)
   await t.as.fill('sam')
   await t.go.click()
   await expect(t.ask).toHaveCount(0)
   await expect(t.page.getByRole('status').filter({hasText:refused ? "Published tidy. It could not be taken off your machines: reet can't reach its disk." : 'Published tidy. Anyone can install it from its public page.'})).toBeVisible()
   expect(t.kinds()).toEqual(['publish', 'username', 'publish', 'status'])
   expect(t.w.rows.find(r => r.name === 'tidy')).toMatchObject({published:true, status:refused ? 'active' : 'archived'})
   if (!refused) await expect(row(t.page, 'tidy')).toBeVisible()
   await expect.poll(() => t.page.evaluate(() => document.activeElement !== document.body)).toBe(true)
   expect(t.errors).toEqual([])
   await t.context.close()
  }
  passed.push('publish, moved meanwhile')
 }

 // A published skill whose page can't follow its latest version says so beside Unpublish, from the row and straight
 // after an Update from original that left the page behind.
 if (run('public problem')) {
  const {context, page, errors, w} = await open({edit: w => {
   w.rows = w.rows.map(r => r.name === 'hosted-tips' ? {...r, publicProblem:'The public page still shows the version before: hosted-tips can\'t be published yet: add instructions below the SKILL.md frontmatter.'} : r.name === 'seo-cluster' ? {...r, published:true, publicUrl:'https://reet.example/sam/seo-cluster'} : r)
  }})
  const tips = await openRow(page, 'hosted-tips')
  await expect(tips.getByText("The public page still shows the version before: hosted-tips can't be published yet: add instructions below the SKILL.md frontmatter.")).toBeVisible()
  const detail = await openRow(page, 'seo-cluster')
  await expect(detail.getByText(/The public page still shows/)).toHaveCount(0)
  await page.route('**/api/v2/skills/item-seo-cluster/original', route => route.request().method() === 'GET'
   ? route.fulfill({json:w.original})
   : (() => {
    // As the server does: the answer and every later read of the row carry the problem.
    const publicProblem = 'The public page still shows the version before: seo-cluster can\'t be published yet: the SKILL.md name must match the skill name in the URL.'
    w.rows = w.rows.map(r => r.name === 'seo-cluster' ? {...r, publicProblem} : r)
    return route.fulfill({json:{updated:true, digest:'digest-2', edited:false, publicProblem}})
   })())
  await detail.getByRole('button', {name:'Update from original'}).click()
  await page.getByRole('dialog', {name:'Update seo-cluster from its original?'}).getByRole('button', {name:'Update from original'}).click()
  await expect(detail.getByText("The public page still shows the version before: seo-cluster can't be published yet: the SKILL.md name must match the skill name in the URL.")).toBeVisible()
  expect(errors).toEqual([])
  await context.close()
  passed.push('public problem')
 }

 // Tags and Lists each have Add. A tag or a list changes nothing the rest of the app lists, so nothing is read again.
 if (run('tags and lists')) {
  const {context, page, errors, w} = await open()
  const detail = await openRow(page, 'seo-cluster')
  await detail.getByRole('button', {name:'Add tag'}).click()
  const field = detail.getByRole('combobox', {name:'New tag for seo-cluster'})
  await expect(field).toBeFocused()
  await field.fill('content')
  await field.press('Enter')
  await expect(detail.getByRole('list', {name:'Tags of seo-cluster'})).toContainText('content')
  expect(posts(w, 'tags')).toEqual([{id:'demo/toolkit/seo-cluster', add:['content'], remove:[]}])
  await expect(detail.getByRole('button', {name:'Add tag'})).toBeFocused()
  await detail.getByRole('button', {name:'Add to list'}).click()
  const pick = detail.getByRole('combobox', {name:'List for seo-cluster'})
  await expect(pick.getByRole('option')).toHaveText(['Writing'])
  await detail.getByRole('button', {name:'Add', exact:true}).click()
  await expect(detail.getByRole('list', {name:'Lists with seo-cluster'})).toContainText('Writing')
  expect(posts(w, 'list')).toEqual([{id:'demo/toolkit/seo-cluster'}])
  expect(errors).toEqual([])
  await context.close()
  passed.push('tags and lists')
 }

 // A like, a note or a tag changes nothing Jump or another page lists: the app reads nothing again. An Archive does, so
 // the app reads its library again, but the Skills page does not read itself again for its own change.
 if (run('reads')) {
  const {context, page, errors, w} = await open()
  const shelfReads = []
  page.on('request', req => { if (new URL(req.url()).pathname === '/api/skills' && req.method() === 'GET') shelfReads.push(Date.now()) })
  // The app reads its library once as it opens; count from after that.
  await page.waitForTimeout(1500)
  shelfReads.length = 0
  const pageReads = () => w.gets.filter(g => g[0] === 'page').length
  let before = pageReads()
  await row(page, 'seo-cluster').getByRole('button', {name:'Like seo-cluster'}).click()
  await expect.poll(() => posts(w, 'skill')).toHaveLength(1)
  const detail = await openRow(page, 'seo-cluster')
  await detail.getByRole('button', {name:'Edit note'}).click()
  await detail.getByRole('textbox', {name:'Notes on seo-cluster'}).fill('Keep clusters small.')
  await detail.getByRole('button', {name:'Save note'}).click()
  await expect.poll(() => posts(w, 'skill')).toHaveLength(2)
  await page.waitForTimeout(1500)
  expect(pageReads() - before, 'a like and a note read the page again').toBe(0)
  expect(shelfReads, 'a like and a note make the app read the library again').toEqual([])
  before = pageReads()
  await row(page, 'reet-babysit').getByRole('button', {name:'Archive reet-babysit'}).click()
  await expect.poll(() => posts(w, 'status')).toHaveLength(1)
  await expect.poll(() => shelfReads.length, {message:'an Archive tells the app'}).toBeGreaterThan(0)
  await page.waitForTimeout(1500)
  // The Archive's own answer is the tab in view; the other tab is read once. Its own event reads nothing more.
  expect(pageReads() - before).toBe(1)
  expect(errors).toEqual([])
  await context.close()
  passed.push('reads')
 }

 // Edit on a skill you did not write opens it in Write a skill by its library item: its SKILL.md as reet holds it, saved
 // as the next revision against the one it was read at. No publishing username is needed to edit.
 if (run('write a skill')) {
  const {context, page, errors, w} = await open()
  const md = '---\nname: seo-cluster\ndescription: Group keywords.\n---\nCluster them.\n'
  const b64 = text => Buffer.from(text).toString('base64')
  let saved = null
  await page.route('**/api/v2/skills/item-seo-cluster/content', route => {
   if (route.request().method() === 'GET') return route.fulfill({json:{id:'item-seo-cluster', name:'seo-cluster', revision:'rev-1', published:true, files:[{path:'SKILL.md', data:b64(md), executable:false}, {path:'scripts/run.sh', data:b64('echo hi\n'), executable:true}]}})
   saved = route.request().postDataJSON()
   return route.fulfill({json:{revision:'rev-2', publicProblem:'The public page still shows the version before: it needs a description.'}})
  })
  const detail = await openRow(page, 'seo-cluster')
  await detail.getByRole('link', {name:'Edit seo-cluster'}).click()
  await expect(page).toHaveURL(/\/hosting\?item=item-seo-cluster$/)
  await expect(page.getByRole('heading', {name:'Edit seo-cluster'})).toBeVisible()
  const box = page.getByRole('textbox', {name:'SKILL.md'})
  await expect(box).toHaveValue(md)
  await expect(page.getByText('scripts/run.sh')).toBeVisible()
  await expect(page.locator('.panel-head .hint')).toHaveText('Saving makes a new version. It goes on machines that follow your library. The version before stays in its history.')
  await box.fill(md + 'Keep clusters small.\n')
  await page.getByRole('button', {name:'Save', exact:true}).click()
  // The save is a success; the public page that could not follow is a warning of its own, never inside the success.
  const good = page.locator('.notice.good')
  await expect(good).toHaveText('Sorted. Saved seo-cluster. It goes on machines that follow your library. The version before stays in its history.')
  const warn = page.locator('.item-editor .notice.warn').filter({hasText:'The public page still shows the version before: it needs a description.'})
  await expect(warn).toBeVisible()
  // Each notice wears its tone: green for done, amber for a warning, red for a refusal, in the app's own colours.
  const tone = (sel, token) => page.evaluate(([sel, token]) => {
   const probe = document.createElement('span'); probe.style.color = `var(${token})`; document.body.append(probe)
   const want = getComputedStyle(probe).color; probe.remove()
   return getComputedStyle(document.querySelector(sel)).borderLeftColor === want
  }, [sel, token])
  expect(await tone('.notice.good', '--good'), 'a done notice is green').toBe(true)
  expect(await tone('.item-editor .notice.warn', '--warn'), 'a warning is amber').toBe(true)
  expect(saved.revision).toBe('rev-1')
  expect(saved.files.map(f => [f.path, Buffer.from(f.data, 'base64').toString(), f.executable])).toEqual([['SKILL.md', md + 'Keep clusters small.\n', false], ['scripts/run.sh', 'echo hi\n', true]])
  // A changed name in the front matter would not rename the skill: it says so.
  const warning = page.getByText('SKILL.md says name: seo-groups, but this skill is seo-cluster.')
  await expect(warning).toHaveCount(0)
  await box.fill(md.replace('name: seo-cluster', 'name: seo-groups'))
  await expect(warning).toBeVisible()
  await expect(page.getByRole('status').filter({hasText:'Saving keeps it seo-cluster; changing the name here does not rename it.'})).toBeVisible()
  // A published skill's page stops following it while the names differ.
  await expect(page.getByRole('status').filter({hasText:'Saving keeps it seo-cluster; changing'})).toContainText('Its public page stops following it until the names match.')
  expect(errors).toEqual([])
  await context.close()
  // What a save does is said for the status it has; while that is not known, nothing is.
  for (const [edit, where] of [
   [w => { w.rows = w.rows.map(r => r.name === 'seo-cluster' ? {...r, status:'archived'} : r) }, 'It is Archived, so it stays in reet. '],
   [w => { w.machines = 0 }, 'No machine installs it by itself. '],
   [w => { w.machines = 0; w.work = {...noWork, paused:1, pausedHost:'ThinkPad'} }, 'No machine installs it by itself. '],
   [null, ''],
  ]) {
   const f = await open({edit: edit ?? undefined})
   await f.page.route('**/api/v2/skills/item-seo-cluster/content', route => route.fulfill({json:route.request().method() === 'GET' ? {id:'item-seo-cluster', name:'seo-cluster', revision:'rev-1', files:[{path:'SKILL.md', data:b64(md), executable:false}]} : {revision:'rev-2'}}))
   if (!edit) await f.page.route('**/api/v2/skills?status=*', route => route.fulfill({status:500, json:{error:'no'}}))
   await f.page.goto(`${base}/hosting?item=item-seo-cluster`)
   await expect(f.page.locator('.panel-head .hint')).toHaveText(`Saving makes a new version. ${where}The version before stays in its history.`)
   await f.page.getByRole('textbox', {name:'SKILL.md'}).fill(md + 'More.\n')
   await f.page.getByRole('button', {name:'Save', exact:true}).click()
   await expect(f.page.locator('.notice.good')).toHaveText(`Sorted. Saved seo-cluster. ${where}The version before stays in its history.`)
   expect(f.errors).toEqual([])
   await f.context.close()
  }
  // On a phone, light and dark: nothing under 14 px, 44 px targets, no sideways scroll.
  for (const theme of ['light', 'dark']) {
   const f = await openWorkspace(browser, {width:390, height:844, theme, touch:true, routes:routes(world())})
   await f.page.route('**/api/v2/skills/item-seo-cluster/content', route => route.fulfill({json:{id:'item-seo-cluster', name:'seo-cluster', revision:'rev-1', files:[{path:'SKILL.md', data:b64(md.replace('name: seo-cluster', 'name: seo-groups')), executable:false}, {path:'references/a-rather-long-file-name-for-a-phone.md', data:b64('x'), executable:false}]}}))
   await f.page.goto(`${base}/hosting?item=item-seo-cluster`)
   await expect(f.page.getByRole('textbox', {name:'SKILL.md'})).toBeVisible()
   await expect(f.page.getByText('SKILL.md says name: seo-groups, but this skill is seo-cluster.')).toBeVisible()
   expect(await under14(f.page, '.item-editor'), `Write a skill text under 14 px at 390px ${theme}`).toEqual([])
   for (const el of await f.page.locator('.item-editor').locator('button, a').all()) {
    expect((await el.boundingBox()).height, `${await el.textContent()} at 390px ${theme}`).toBeGreaterThanOrEqual(44)
   }
   expect(await f.page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `no sideways scroll at 390px ${theme}`).toBe(true)
   expect(f.errors).toEqual([])
   await f.context.close()
  }
  passed.push('write a skill')
 }

 // History is shut until asked for, then lists each saved version in plain words with the current one marked. Put back
 // asks first, says what happens, posts the version and the current one it was asked against, and the list then shows
 // the version put back as current. A refusal says why and reads the history again.
 if (run('history')) {
  const {context, page, errors, w} = await open()
  const detail = await openRow(page, 'seo-cluster')
  const toggle = detail.getByRole('button', {name:'Show history'})
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await expect(detail.getByRole('list', {name:'Versions of seo-cluster'})).toHaveCount(0)
  expect(w.gets.filter(g => g[0] === 'history'), 'history read before it was asked for').toEqual([])
  await toggle.focus()
  await page.keyboard.press('Enter')
  await expect(detail.getByRole('button', {name:'Hide history'})).toHaveAttribute('aria-expanded', 'true')
  const versions = detail.getByRole('list', {name:'Versions of seo-cluster'})
  await expect(versions.getByRole('listitem')).toHaveCount(3)
  const [head, fetched, kept] = [0, 1, 2].map(i => versions.getByRole('listitem').nth(i))
  await expect(head).toContainText('Edited 12 Nov')
  await expect(head).toContainText('Current')
  await expect(head.getByRole('button')).toHaveCount(0)
  await expect(fetched).toContainText('Updated from original 3 Nov')
  await expect(fetched).not.toContainText('Current')
  await expect(kept).toContainText('Kept from Elitebook 1 Nov')
  const putBack = fetched.getByRole('button', {name:'Put back the version from 3 Nov'})
  await expect(putBack).toHaveText('Put back')
  // Cancel posts nothing and gives focus back.
  await putBack.click()
  let dialog = page.getByRole('dialog', {name:'Put back the version from 3 Nov?'})
  await expect(dialog).toContainText('It goes to machines that follow your library; the current version stays in history.')
  await dialog.getByRole('button', {name:'Cancel'}).click()
  await expect(dialog).toHaveCount(0)
  await expect(putBack).toBeFocused()
  expect(posts(w, 'restore')).toEqual([])
  // Confirmed, it posts the version and the current one, and the list shows it put back as current.
  await page.keyboard.press('Enter')
  dialog = page.getByRole('dialog', {name:'Put back the version from 3 Nov?'})
  await dialog.getByRole('button', {name:'Put back'}).click()
  await expect.poll(() => posts(w, 'restore')).toEqual([{revision:'rev-2', head:'rev-3'}])
  await expect(versions.getByRole('listitem')).toHaveCount(4)
  const today = new Date().toLocaleDateString('en-GB', {day:'numeric', month:'short'})
  await expect(versions.getByRole('listitem').first()).toContainText(`Put back ${today}`)
  await expect(versions.getByRole('listitem').first()).toContainText('Current')
  await expect(versions.getByRole('listitem').nth(1)).toContainText('Edited 12 Nov')
  await expect(versions.getByRole('listitem').nth(1).getByRole('button', {name:'Put back the version from 12 Nov'})).toBeVisible()
  await expect(detail.getByRole('status').filter({hasText:'Put back the version'})).toHaveText('Put back the version from 3 Nov. Machines that follow your library get it when they next check in.')
  // A refusal says why beside the history, and the history is read again.
  w.restoreAnswer = {status:409, json:{error:'The skill changed since you opened it. Open it again to see its history now.'}}
  const reads = w.gets.filter(g => g[0] === 'history').length
  await versions.getByRole('listitem').nth(2).getByRole('button', {name:'Put back the version from 3 Nov'}).click()
  await page.getByRole('dialog', {name:'Put back the version from 3 Nov?'}).getByRole('button', {name:'Put back'}).click()
  await expect(detail.getByRole('alert')).toContainText('The skill changed since you opened it.')
  await expect.poll(() => w.gets.filter(g => g[0] === 'history').length).toBeGreaterThan(reads)
  // Hide shuts it again.
  await detail.getByRole('button', {name:'Hide history'}).click()
  await expect(versions).toHaveCount(0)
  expect(errors).toEqual([])
  await context.close()
  passed.push('history')
 }

 // Put back says what happens to the machines as it is: an Archived skill stays off them, and with no machine
 // following the library nothing promises one.
 if (run('history words')) {
  for (const [status, machines, ask, done] of [
   ['archived', 3, 'It stays off machines that follow your library until you restore it. The current version stays in history.', 'Put back the version from 3 Nov. It stays off machines that follow your library until you restore it.'],
   ['active', 0, 'The current version stays in history.', 'Put back the version from 3 Nov.'],
   ['active', 3, 'It goes to machines that follow your library; the current version stays in history.', 'Put back the version from 3 Nov. Machines that follow your library get it when they next check in.'],
  ]) {
   const {context, page, errors, w} = await open({edit: w => { w.machines = machines; w.rows = w.rows.map(r => r.id === 'item-seo-cluster' ? {...r, status} : r) }})
   if (status === 'archived') await page.getByRole('tab', {name:/^Archived/}).click()
   const detail = await openRow(page, 'seo-cluster')
   await detail.getByRole('button', {name:'Show history'}).click()
   await detail.getByRole('button', {name:'Put back the version from 3 Nov'}).click()
   const dialog = page.getByRole('dialog', {name:'Put back the version from 3 Nov?'})
   await expect(dialog.locator('p').first()).toHaveText(ask)
   await dialog.getByRole('button', {name:'Put back'}).click()
   await expect(detail.getByRole('status').filter({hasText:'Put back the version'})).toHaveText(done)
   expect(posts(w, 'restore')).toHaveLength(1)
   expect(errors).toEqual([])
   await context.close()
  }
  passed.push('history words')
 }

 // A published skill whose public page cannot follow the version put back says so at once.
 if (run('history public problem')) {
  const problem = 'The public page still shows the version before: its SKILL.md has no description.'
  const {context, page, errors, w} = await open({edit: w => { w.publicProblem = problem; w.rows = w.rows.map(r => r.id === 'item-seo-cluster' ? {...r, published:true, publicUrl:'https://reet.example/sam/seo-cluster'} : r) }})
  const detail = await openRow(page, 'seo-cluster')
  await detail.getByRole('button', {name:'Show history'}).click()
  await detail.getByRole('button', {name:'Put back the version from 3 Nov'}).click()
  await page.getByRole('dialog', {name:'Put back the version from 3 Nov?'}).getByRole('button', {name:'Put back'}).click()
  await expect(detail.locator('.behind')).toHaveText(problem)
  expect(errors).toEqual([])
  await context.close()
  passed.push('history public problem')
 }

 // The open history follows a new version made another way: Update from original and Use this version. Two versions
 // of one day are told apart by their time.
 if (run('history follows')) {
  const at = (h, m) => new Date(thisYear, 10, 3, h, m).getTime()
  const {context, page, errors, w} = await open({edit: w => {
   w.history = [
    {revision:'rev-3', kind:'edit', digest:'d3', files:2, savedAt:Date.UTC(thisYear, 10, 12, 12), current:true},
    {revision:'rev-2', kind:'original', digest:'d2', files:2, savedAt:at(14, 5), current:false},
    {revision:'rev-1', kind:'original', digest:'d1', files:2, savedAt:at(9, 5), current:false},
   ]
  }})
  const detail = await openRow(page, 'seo-cluster')
  await detail.getByRole('button', {name:'Show history'}).click()
  const versions = detail.getByRole('list', {name:'Versions of seo-cluster'})
  await expect(versions.getByRole('listitem')).toHaveCount(3)
  await expect(versions.getByRole('listitem').nth(0)).toContainText('Edited 12 Nov')
  await expect(versions.getByRole('listitem').nth(1)).toContainText('Updated from original 3 Nov, 14:05')
  await expect(versions.getByRole('listitem').nth(2)).toContainText('Imported 3 Nov, 09:05')
  await versions.getByRole('button', {name:'Put back the version from 3 Nov, 09:05'}).click()
  await expect(page.getByRole('dialog', {name:'Put back the version from 3 Nov, 09:05?'})).toBeVisible()
  await page.getByRole('dialog', {name:'Put back the version from 3 Nov, 09:05?'}).getByRole('button', {name:'Cancel'}).click()
  // Update from original makes a new version: the open history shows it.
  await detail.getByRole('button', {name:'Update from original'}).click()
  await page.getByRole('dialog', {name:'Update seo-cluster from its original?'}).getByRole('button', {name:'Update from original'}).click()
  await expect(versions.getByRole('listitem')).toHaveCount(4)
  await expect(versions.getByRole('listitem').first()).toContainText('Updated from original')
  await expect(versions.getByRole('listitem').first()).toContainText('Current')
  // Use this version: once the machine's copy lands, the open history shows it.
  await detail.getByRole('button', {name:'Use this version'}).click()
  await expect(versions.getByRole('listitem')).toHaveCount(5, {timeout:15000})
  await expect(versions.getByRole('listitem').first()).toContainText('Took the version on ThinkPad')
  await expect(versions.getByRole('listitem').first()).toContainText('Current')
  expect(errors).toEqual([])
  await context.close()
  passed.push('history follows')
 }

 // Pin for asks the account's preferences, then saves the whole set: choosing a stage and scenario and pressing Pin
 // posts a pin for this skill, shows it with Remove, and Remove clears it. A refused stale form reloads rather than
 // being stuck. Like in the opened detail posts to /api/skill and reads back as Liked.
 if (run('pins and like')) {
  const {context, page, errors, w} = await open()
  const detail = await openRow(page, 'seo-cluster')
  await detail.getByRole('button', {name:'Pin for…'}).click()
  await detail.getByLabel('Stage').selectOption('code')
  await detail.getByLabel('Scenario').selectOption('bugfix')
  await detail.getByRole('button', {name:'Pin', exact:true}).click()
  await expect.poll(() => posts(w, 'prefs')).toEqual([{version:0, pins:[{skillId:'library:item-seo-cluster', stage:'code', scenario:'bugfix', designType:'', testType:''}]}])
  const mine = detail.getByRole('list', {name:'Pins for seo-cluster'})
  await expect(mine).toContainText('code, bugfix')
  await mine.getByRole('button', {name:'Remove'}).click()
  await expect.poll(() => posts(w, 'prefs')).toHaveLength(2)
  expect(posts(w, 'prefs')[1]).toEqual({version:1, pins:[]})
  await expect(detail.getByRole('list', {name:'Pins for seo-cluster'})).toHaveCount(0)
  // A form opened before someone else saved is refused once, then reloaded so the next press is not refused again.
  w.prefs = {version:9, pins:[]}
  await page.route('**/api/v2/profile/skill-preferences', route => route.request().method() === 'PUT'
   ? route.fulfill({status:409, json:{error:'Your skill preferences changed since this form was opened. Reload and try again.'}})
   : route.fulfill({json:w.prefs}))
  await detail.getByLabel('Stage').selectOption('code')
  await detail.getByLabel('Scenario').selectOption('bugfix')
  await detail.getByRole('button', {name:'Pin', exact:true}).click()
  await expect(detail.getByRole('alert')).toHaveText('Your skill preferences changed since this form was opened. Reload and try again.')
  await page.unroute('**/api/v2/profile/skill-preferences')
  await detail.getByRole('button', {name:'Pin', exact:true}).click()
  await expect.poll(() => posts(w, 'prefs')).toHaveLength(3)
  expect(posts(w, 'prefs')[2]).toEqual({version:9, pins:[{skillId:'library:item-seo-cluster', stage:'code', scenario:'bugfix', designType:'', testType:''}]})
  await detail.getByRole('button', {name:'Like'}).click()
  await expect.poll(() => posts(w, 'skill')).toEqual([{id:'demo/toolkit/seo-cluster', liked:true}])
  await expect(detail.getByRole('button', {name:'Liked'})).toHaveAttribute('aria-pressed', 'true')
  expect(errors).toEqual([])
  await context.close()
  passed.push('pins and like')
 }

 // At each width, light and dark: nothing under 14 px, every target at least 44 px, no sideways scroll.
 if (run('layout')) {
  for (const width of [1440, 1024, 390]) for (const theme of ['light', 'dark']) {
   const {context, page, errors} = await open({width, height:900, theme, touch:width === 390})
   const detail = await openRow(page, 'seo-cluster')
   await expect(detail.getByRole('button', {name:'Use this version'})).toBeVisible()
   // The history open, so its lines and Put back are measured too.
   await detail.getByRole('button', {name:'Show history'}).click()
   await expect(detail.getByRole('list', {name:'Versions of seo-cluster'}).getByRole('listitem')).toHaveCount(3)
   if (width === 1440 && theme === 'light' || width === 390 && theme === 'dark') await shot(page, `skill-history-${width}-${theme}`)
   expect(await under14(page, '[data-skill="item-seo-cluster"] .detail'), `text under 14 px at ${width}px ${theme}`).toEqual([])
   for (const el of await detail.locator('button, a, select, input').all()) {
    if (!(await el.isVisible())) continue
    const box = await el.boundingBox()
    expect(box.height, `${await el.textContent()} at ${width}px ${theme}`).toBeGreaterThanOrEqual(44)
   }
   expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `no sideways scroll at ${width}px ${theme}`).toBe(true)
   await detail.getByRole('button', {name:'Put back the version from 3 Nov'}).click()
   const putBack = page.getByRole('dialog', {name:'Put back the version from 3 Nov?'})
   await expect(putBack).toBeVisible()
   await page.waitForTimeout(300)
   expect(await under14(page, 'dialog[open]'), `Put back text under 14 px at ${width}px ${theme}`).toEqual([])
   for (const el of await putBack.getByRole('button').all()) expect((await el.boundingBox()).height, `${await el.textContent()} in Put back at ${width}px ${theme}`).toBeGreaterThanOrEqual(44)
   await putBack.getByRole('button', {name:'Cancel'}).click()
   await detail.getByRole('button', {name:'Update from original'}).click()
   const dialog = page.getByRole('dialog', {name:'Update seo-cluster from its original?'})
   await expect(dialog.getByRole('list', {name:'What changed'})).toBeVisible()
   // Measured once the dialog has finished growing in.
   await page.waitForTimeout(300)
   expect(await under14(page, 'dialog[open]'), `dialog text under 14 px at ${width}px ${theme}`).toEqual([])
   for (const el of await dialog.getByRole('button').all()) expect((await el.boundingBox()).height, `${await el.textContent()} in the dialog at ${width}px ${theme}`).toBeGreaterThanOrEqual(44)
   expect(errors).toEqual([])
   await context.close()
  }
  passed.push('layout')
 }
 if (run('recovery')) {
  for (const width of [320, 390, 1440]) for (const theme of ['light', 'dark']) {
   const {context, page, errors, w} = await open({width, theme, touch:width < 500, edit:w => {
    w.rows = w.rows.map(r => r.name === 'seo-cluster' ? {...r, status:'archived'} : r)
   }})
   await page.getByRole('tab', {name:/Archived/}).click()
   const detail = await openRow(page, 'seo-cluster')
   await detail.getByRole('button', {name:'Show history'}).click()
   const download = detail.getByRole('button', {name:'Download recovery copy'})
   await expect(download).toBeVisible()
   expect((await download.boundingBox()).height).toBeGreaterThanOrEqual(44)
   expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
   expect(w.gets.filter(g => g[0] === 'recovery')).toHaveLength(0)
   await shot(page, `skill-recovery-${width}-${theme}`)
   w.recoveryProblem = true
   if (width < 500) await download.tap()
   else { await download.focus(); await download.press('Enter') }
   await expect(detail.getByRole('alert')).toContainText('The saved version changed.')
   w.recoveryProblem = false
   const [file] = await Promise.all([page.waitForEvent('download'), download.click()])
   expect(file.suggestedFilename()).toBe('reet-skill-recovery.json')
   expect(w.posts).toEqual([])
   expect(errors).toEqual([])
   await context.close()
  }
  passed.push('recovery')
 }
 // History is a library-history route, which only accounts answer: a token or open instance names that in a line, a
 // viewer in accounts mode sees neither the control nor the line, and an accounts writer still gets the control.
 if (run('history needs an account')) {
  for (const [what, status, line, button] of [['accounts', {}, 0, 1], ['open', {mode:'none', user:null}, 1, 0], ['viewer', {user:{...owner, role:'viewer'}}, 0, 0]]) {
   const {context, page, errors, w} = await open({status})
   const detail = await openRow(page, 'seo-cluster')
   await expect(detail.getByRole('button', {name:'Show history'}), what).toHaveCount(button)
   await expect(detail.getByText('History needs an account.'), what).toHaveCount(line)
   if (!button) expect(w.gets.filter(g => g[0] === 'history'), what).toEqual([])
   expect(errors).toEqual([])
   await context.close()
  }
  passed.push('history needs an account')
 }
 console.log(`Opened skill passed: ${passed.join(', ')}`)
} finally {
 await browser.close()
}

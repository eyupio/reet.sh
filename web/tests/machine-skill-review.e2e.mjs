import { chromium, expect } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { openMachine, openWorkspace } from './helpers/workspace.mjs'

const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const shots = process.env.REET_UI_SCREENSHOTS
if (shots) await mkdir(shots, { recursive: true })
const browser = await chromium.launch({ headless: true, executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args: ['--no-sandbox'] })
const now = Date.now()
const host = ['studio', 'studio-travel', 'workshop']
const makeGroup = (name, i) => ({
  host: name, id: name+'-agents', name: 'Shared agents', agent: 'agents', skills: [],
  skillCount: i === 0 ? 9 : 2, complete: i === 0, scannedAt: now - (i === 0 ? 1000 : 90000),
  lastSeen: now, version: 'test', os: 'linux', arch: 'amd64', sourcePath: '/home/developer/.agents/skills',
})
const groups = host.map(makeGroup)
const travelPartial = { ...makeGroup('studio-travel',1), id:'studio-travel-claude', agent:'claude' }
groups[1].complete = true
groups[0].content = {state:'observed', skills:[{name:'studio-checks', complete:true, files:1, bytes:200, digest:'a'.repeat(64)}]}
const makeAgent = name => ({ id: name+'-id', host: name, lastSeen: now, autoUpdate: false, paused: false, version: 'test' })
const sync = {
  machines: host.map((name,i)=>({ host: name, groups: i === 1 ? [groups[i], travelPartial] : [groups[i]], skillCount: groups[i].skillCount })),
  environments: [...groups, travelPartial], agents: host.map(makeAgent), targets: [], jobs: [], runs: [], updateJobs: [],
}
const syncSkills = { active: 3, work: {}, activity: [], machines: [
  { agentId:'studio-id', host:'studio', state:'updating', online:true, lastSeen:now, waiting:['studio-only-pending'], failed:[] },
  { agentId:'studio-travel-id', host:'studio-travel', state:'failed', online:true, lastSeen:now, waiting:['travel-pending'], failed:[{name:'travel-skill-with-a-long-name-that-must-wrap',detail:'The local files could not be read.'}] },
  { agentId:'retired-workshop-id', host:'workshop', state:'failed', waiting:['wrong-enrolment'], failed:[] },
] }
try {
  for (const [width, theme] of [[320,'dark'],[390,'light'],[390,'dark'],[1440,'dark'],[1440,'light']]) {
    const compared = []
    let travelReads = 0
    const longName = 'long-' + 'a'.repeat(100)
    const preview = { machine: 'studio-travel', folder: '~/.agents/skills', access: 'scan-only' }
    const revision = 'b'.repeat(32)
    const { page, context, errors } = await openWorkspace(browser, { width, touch:width<500, theme, sync, routes:{
      '/api/v2/sync/skills':syncSkills,
      '/api/v2/sync/skills/compare':request => {
        const id = new URL(request.url()).searchParams.get('agentId')
        compared.push(id)
        if (id === 'studio-travel-id' && ++travelReads === 1) return {state:'compared',reportedAt:now,skills:[
          {name:'build-helper',state:'different'}, {name:'offline-checks',state:'missing'},
          {name:'local-tools',state:'local'}, {name:'same-name-collision',state:'unknown'}, {name:'release-checks',state:'match'},
        ], preview:{...preview,entries:[
          {name:'build-helper',action:'review',path:'~/.agents/skills/build-helper',revision},
          {name:longName,action:'candidate',path:'~/.agents/skills/'+longName,revision},
          {name:'local-tools',action:'leave',path:'~/.agents/skills/local-tools'},
          {name:'same-name-collision',action:'review'},
          {name:'release-checks',action:'match',path:'~/.agents/skills/release-checks',revision},
        ]}}
        return {preview:{...preview,machine:id.replace(/-id$/, ''),entries:[]},state:id === 'studio-travel-id' ? 'stale' : 'not_reported',skills:[]}
      },
    } })
    try {
      const writes = []
      page.on('request', r => { if (['POST','PUT','PATCH','DELETE'].includes(r.method()) && /\/api\/v2\/(sync|skills|machines)(?:\/|$)/.test(new URL(r.url()).pathname)) writes.push(r.url()) })
      await page.goto(base+'/machines')
      const card = n => page.getByRole('article',{name:n,exact:true})
      await expect(card('studio-travel')).toBeVisible()
      if (process.env.REET_SKILL_REVIEW_BASELINE) {
        if (shots) await card('studio-travel').screenshot({path:shots+'/before-'+width+'-'+theme+'.png'})
        continue
      }
      expect(compared).toEqual([])
      await openMachine(card('studio-travel'))
      const review = card('studio-travel').getByRole('tab',{name:/^Skills/})
      await expect(review).toBeVisible()
      if (width<500) expect((await review.boundingBox()).height).toBeGreaterThanOrEqual(44)
      await review.focus()
      await page.keyboard.press('Enter')
      const versions = card('studio-travel').getByRole('region',{name:'Compare shared skill files'})
      await expect(versions.getByText('Files differ',{exact:true})).toBeVisible()
      await expect(versions.getByText('Could not verify version',{exact:true})).toBeVisible()
      await expect(versions.getByText('Not seen in shared folder',{exact:true})).toBeVisible()
      await expect(versions.getByText('Outside the current sync set',{exact:true})).toBeVisible()
      await expect(versions.getByRole('listitem').filter({hasText:/^release-checks$/})).toBeHidden()
      await versions.getByText('1 skill matches the saved version',{exact:true}).click()
      await expect(versions.getByRole('listitem').filter({hasText:/^release-checks$/})).toBeVisible()
      expect(compared).toEqual(['studio-travel-id'])
      if (process.env.REET_FIRST_SYNC_BASELINE) {
        if (shots) await card('studio-travel').screenshot({path:shots+'/first-sync-before-'+width+'-'+theme+'.png'})
        continue
      }
      const first = versions.getByText('Preview a first sync',{exact:true})
      const actions = versions.getByRole('list',{name:'Previewed skill actions'})
      await expect(actions).toBeHidden()
      if (width < 500) {
        expect((await first.boundingBox()).height).toBeGreaterThanOrEqual(44)
        await first.tap()
      } else {
        await first.focus()
        await page.keyboard.press('Enter')
      }
      await expect(versions.getByRole('heading',{name:'studio-travel',exact:true})).toBeVisible()
      await expect(versions.getByText(/Scan-only/)).toBeVisible()
      await expect(actions.getByText('Could add',{exact:true})).toBeVisible()
      await expect(actions.getByText('Needs review',{exact:true})).toHaveCount(2)
      await expect(actions.getByText('Already matches',{exact:true})).toBeVisible()
      await expect(actions.getByText('Leave alone',{exact:true})).toBeVisible()
      await expect(actions.getByText('~/.agents/skills/'+longName,{exact:true})).toBeVisible()
      await expect(actions.getByText(revision,{exact:true}).first()).toBeVisible()
      await expect(versions.getByText(/would not remove or replace/)).toBeVisible()
      expect(compared).toEqual(['studio-travel-id'])

      await expect(card('studio-travel').getByText('Incomplete scan',{exact:true})).toBeVisible()
      await expect(card('studio-travel').getByText('travel-pending',{exact:true})).toBeVisible()
      await expect(card('studio-travel').getByText('The local files could not be read.',{exact:true})).toBeVisible()
      await expect(card('studio-travel').getByText('studio-only-pending',{exact:true})).toHaveCount(0)
      await expect(card('studio-travel').getByText('This view does not verify a restorable copy.',{exact:true})).toBeVisible()
      await expect(card('studio').getByText('studio-only-pending',{exact:true})).toBeHidden()
      expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
      expect(writes).toEqual([])
      expect(errors).toEqual([])
      if (shots) await card('studio-travel').screenshot({path:shots+'/after-'+width+'-'+theme+'.png'})
      await versions.getByRole('button',{name:'Refresh comparison'}).click()
      await expect(versions.getByText(/file report is out of date/)).toBeVisible()
      await expect(versions.getByText('Not seen in shared folder',{exact:true})).toHaveCount(0)
      await expect(actions).toHaveCount(0)
      await versions.getByText('Preview a first sync',{exact:true}).click()
      await expect(versions.getByText(/No file actions can be previewed/)).toBeVisible()

      // Another machine takes its place, on the same tab, and says nothing of the first one's.
      await openMachine(card('workshop'))
      await expect(card('studio-travel').getByRole('tab')).toHaveCount(0)
      await expect(card('workshop').getByText('No sync report for this enrolment.',{exact:true})).toBeVisible()
      await expect(card('workshop').getByText('Skill sync not confirmed',{exact:true})).toBeVisible()
      await expect(card('workshop').getByText('wrong-enrolment',{exact:true})).toHaveCount(0)
      if (width === 390) {
        await openMachine(card('studio'),'Skills')
        const copy = card('studio').getByRole('button',{name:'Choose a skill to copy'})
        await copy.click()
        const dialog = page.getByRole('dialog',{name:'Bring a machine skill into reet'})
        await expect(dialog.getByRole('combobox',{name:'Source install location'})).toHaveValue('studio-agents')
        await expect(dialog.getByRole('option',{name:'studio-checks',exact:true})).toHaveCount(1)
        await dialog.getByRole('button',{name:'Close skill imports'}).click()
        await expect(dialog).toHaveCount(0)
      }
      expect(writes).toEqual([])
    } finally { await context.close() }
  }
  if (!process.env.REET_FIRST_SYNC_BASELINE && !process.env.REET_SKILL_REVIEW_BASELINE) {
    for (const [width, theme, readOnly] of [[320,'dark',false],[390,'light',false],[1440,'dark',false],[390,'dark',true]]) {
      const writes = []
      let modes = { 'studio-id': 'legacy', 'studio-travel-id': 'scan-only', 'workshop-id': 'follow-core' }
      const { page, context, errors } = await openWorkspace(browser, {
        width, theme, touch:width<500,
        ...(readOnly ? {status:{user:{id:2,role:'viewer',name:'Reader'}}} : {}),
        routes:{
          '/api/v2/sync':() => ({...sync, agents:sync.agents.map(a=>({...a,skillPolicy:modes[a.id]}))}),
          '/api/v2/sync/skills':() => syncSkills,
          '/api/v2/sync/skills/compare':() => ({state:'not_reported',skills:[]}),
          '/api/v2/sync/skills/policy':r => {
            const body = r.postDataJSON()
            if (r.method() !== 'PATCH' || body.expected !== modes[body.agentId] || body.policy === 'follow-core')
              return {status:409,json:{error:'Changed'}}
            modes = {...modes,[body.agentId]:body.policy}
            return {policy:body.policy}
          }
        },
      })
      try {
        page.on('request', r => { if (['POST','PUT','PATCH','DELETE'].includes(r.method()) && new URL(r.url()).pathname !== '/api/v2/profile') writes.push([new URL(r.url()).pathname,r.postDataJSON()]) })
        await page.goto(base+'/machines')
        const card = n => page.getByRole('article',{name:n,exact:true})
        await openMachine(card('studio'),'Skills')
        const settings = card('studio').getByRole('region',{name:'Skill settings'})
        const select = settings.getByRole('combobox',{name:'Skill mode'})
        if (readOnly) {
          await expect(settings.getByText('Follow library.',{exact:true})).toBeVisible()
          await expect(select).toHaveCount(0)
          expect(writes).toEqual([])
          continue
        }
        const save = settings.getByRole('button',{name:'Save skill mode'})
        await expect(select).toHaveValue('legacy')
        await expect(save).toBeDisabled()
        await select.selectOption('backup-only')
        await expect(settings.getByText('Saving stops changes from your library at the next check-in. The skills on studio stay as they are.',{exact:true})).toBeVisible()
        expect(writes).toEqual([])
        if (width < 500) {
          expect((await select.boundingBox()).height).toBeGreaterThanOrEqual(44)
          expect((await save.boundingBox()).height).toBeGreaterThanOrEqual(44)
          await save.tap()
        } else {
          await save.focus()
          await page.keyboard.press('Enter')
        }
        await expect(settings.getByRole('status')).toHaveText('Saved. No files changed by this setting.')
        await expect(select).toHaveValue('backup-only')
        await expect(card('studio').getByText('Backup only',{exact:true}).and(card('studio').locator('.status-line strong'))).toBeVisible()
        if (width >= 500) await expect(save).toBeFocused()
        expect(await select.getByRole('option').allTextContents()).toEqual(['Scan only','Backup only','Follow Core','Follow library'])
        expect(writes).toEqual([['/api/v2/sync/skills/policy',{agentId:'studio-id',expected:'legacy',policy:'backup-only'}]])
        await openMachine(card('studio-travel'),'Skills')
        await expect(card('studio-travel').getByRole('combobox',{name:'Skill mode'})).toHaveValue('scan-only')
        await openMachine(card('studio'),'Skills')
        await expect(select).toHaveValue('backup-only')
        await expect(card('studio').getByText('Choose a skill to copy',{exact:true})).toBeVisible()
        expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
        if (shots) await settings.screenshot({path:shots+'/policy-after-'+width+'-'+theme+'.png'})
        await select.selectOption('follow-core')
        await expect(settings.getByText(/preview only/)).toBeVisible()
        await save.click()
        await expect(settings.getByRole('alert')).toHaveText(/Reload this page before saving again/)
        await expect(save).toBeDisabled()
        expect(writes).toEqual([
          ['/api/v2/sync/skills/policy',{agentId:'studio-id',expected:'legacy',policy:'backup-only'}],
          ['/api/v2/sync/skills/policy',{agentId:'studio-id',expected:'backup-only',policy:'follow-core'}],
        ])
        expect(errors).toEqual([])
      } finally { await context.close() }
    }
  }
  if (!process.env.REET_FIRST_SYNC_BASELINE && !process.env.REET_SKILL_REVIEW_BASELINE) {
    const at = ms => Date.now() - ms
    const library = (over={}) => ({library:{state:'compared',reportedAt:at(125000),add:[],replace:[],remove:[],leave:0,...over},preview:{machine:'studio',folder:'~/.agents/skills',access:'inventory-only',entries:[]},state:'not_reported',skills:[]})
    const cannot = (state, access='inventory-only') => { const no = library({state}); if (state === 'not_reported') delete no.library.reportedAt; no.preview.access = access; return no }
    const changes = () => library({add:['one','two','three'],replace:['build-helper','release-checks'],remove:[{name:'old-notes',reason:'archived'},{name:'first-draft',reason:'deleted'}],leave:4})
    const longName = 'name-of-120-' + 'x'.repeat(108)
    const many = () => library({replace:[longName,...Array.from({length:39},(_,i)=>'skill-'+String(i+2).padStart(2,'0'))]})
    // Opens studio's Skills tab. `answer` is what its comparison says next: a value, or a promise the page waits on.
    // The comparison lower on the tab reads the same address, so the reads counted here start once that one is done.
    const follow = async (width, theme, {vms, refuse} = {}) => {
      const my = {answer:library(), reads:0, writes:[], modes:{'studio-id':'scan-only','studio-travel-id':'scan-only','workshop-id':'scan-only'}}
      const {page, context, errors} = await openWorkspace(browser, {width, theme, touch:width<500, routes:{
        '/api/v2/sync':() => ({...sync, vms, agents:sync.agents.map(a=>({...a,skillPolicy:my.modes[a.id]}))}),
        '/api/v2/sync/skills':() => syncSkills,
        '/api/v2/sync/skills/compare':async () => { my.reads++; return await my.answer },
        '/api/v2/sync/skills/policy':r => {
          const body = r.postDataJSON()
          my.writes.push(body)
          if (refuse) return {status:409,json:{error:'Changed'}}
          my.modes = {...my.modes,[body.agentId]:body.policy}
          return {policy:body.policy}
        },
      }})
      const settings = page.getByRole('article',{name:'studio',exact:true}).getByRole('region',{name:'Skill settings'})
      const open = async () => {
        await page.goto(base+'/machines')
        await openMachine(page.getByRole('article',{name:'studio',exact:true}),'Skills')
        await expect(page.getByText('No comparable file report for this enrolment yet.',{exact:false})).toBeVisible()
        my.reads = 0
      }
      return {my, page, context, errors, settings, open,
        select:settings.getByRole('combobox',{name:'Skill mode'}),
        go:settings.getByRole('button',{name:'Follow library',exact:true}),
        line:text => settings.getByRole('paragraph').filter({hasText:new RegExp('^'+text+'$')}),
        heading:settings.getByRole('heading',{name:'What this would do on studio',exact:true}),
        press:button => width < 500 ? button.tap() : button.press('Enter'),
        inside:async () => {
          expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true)
          expect(await settings.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
        },
        shot:async name => { if (shots) await settings.screenshot({path:shots+'/follow-'+name+'-'+width+'-'+theme+'.png'}) },
      }
    }
    const held = () => { let send; const answer = new Promise(resolve => { send = resolve }); return {answer, send} }
    const NOT_REPORTED = "reet hasn't had a full scan of studio yet, so it can't say what would change. It scans every minute while it is connected."
    const STALE = 'The last scan of studio is out of date. This can be saved once it reports again.'
    const PAUSED = 'Sync is paused on studio. Turn it back on first.'
    const KEPT = 'What it takes off is kept on studio for 30 days. So is what it replaces, except a copy reet installed that nobody edited: your library has that one.'

    for (const [width, theme] of [[390,'dark'],[390,'light'],[1440,'dark'],[1440,'light']]) {
      // What would change, by name, then the save.
      {
        const {my, page, context, errors, settings, open, select, go, line, heading, press, inside, shot} = await follow(width, theme, {vms:[{id:'vm-a',host:'fern.studio',parentId:'studio-id',lastSeen:now}]})
        try {
          await open()
          const read = held()
          my.answer = read.answer
          await select.selectOption('legacy')
          await expect(heading).toBeVisible()
          await expect(go).toBeDisabled()
          await expect(go).toHaveAccessibleDescription('Looking at what is there…')
          await go.click({force:true})
          read.send(changes())
          await expect(settings.getByText('From its scan 2 min ago.',{exact:true})).toBeVisible()
          for (const text of ['Adds 3 skills','Replaces 2','Takes off 2','Leaves 4 alone']) await expect(line(text)).toBeVisible()
          expect(await settings.getByRole('listitem').allTextContents()).toEqual(['build-helper','release-checks','old-notes (Archived)','first-draft (Deleted)'])
          await expect(settings.getByText('A copy whose files already match is left as it is. '+KEPT,{exact:true})).toBeVisible()
          await expect(settings.getByText('This names skills only. A file or folder there without a SKILL.md is moved aside and kept too if it has the same name as one of your Active, Archived or Deleted skills.',{exact:true})).toBeVisible()
          await expect(settings.getByText('Its VMs take this mode too. They are not in this list.',{exact:true})).toBeVisible()
          await expect(settings.getByText('studio must also let reet change its skills. If it does not yet, run this there:',{exact:true})).toBeVisible()
          await expect(settings.getByText('reet agent allow-apply on',{exact:true})).toBeVisible()
          await expect(settings.getByText('Only for studio. This does not grant permission to write files on the machine.',{exact:true})).toBeVisible()
          await expect(settings.getByRole('status').filter({hasText:'Adds 3 skills · Replaces 2 · Takes off 2 · Leaves 4 alone'})).toHaveCount(1)
          await expect(go).toBeFocused()
          await expect(settings.getByRole('button',{name:/again/})).toHaveCount(0)
          await expect(go).toBeEnabled()
          const copy = settings.getByRole('button',{name:'Copy command'})
          expect((await go.boundingBox()).y).toBeGreaterThan((await copy.boundingBox()).y)
          if (width < 500) for (const button of [go, copy]) expect((await button.boundingBox()).height).toBeGreaterThanOrEqual(44)
          await inside()
          await shot('changes')
          expect(my.reads).toBe(1)
          expect(my.writes).toEqual([])
          await press(go)
          await expect(settings.getByRole('status').filter({hasText:'Saved. studio follows your library from its next check-in.'})).toBeVisible()
          await expect(select).toHaveValue('legacy')
          await expect(settings.getByRole('button',{name:'Save skill mode'})).toBeFocused()
          await expect(settings.getByRole('button',{name:'Save skill mode'})).toBeDisabled()
          await expect(heading).toHaveCount(0)
          expect(my.writes).toEqual([{agentId:'studio-id',expected:'scan-only',policy:'legacy'}])
          await shot('saved')
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // Nothing would change; then each reason it can't be saved, and what a new look brings.
      {
        const {my, page, context, errors, settings, open, select, go, line, heading, press, inside, shot} = await follow(width, theme)
        try {
          await open()
          my.answer = library({leave:2})
          await select.selectOption('legacy')
          await expect(line('No skill there changes now.')).toBeVisible()
          await expect(line('Leaves 2 alone')).toBeVisible()
          await expect(settings.getByText(KEPT,{exact:true})).toBeVisible()
          await expect(settings.getByText(/^(Adds|Replaces|Takes off) |already match|Its VMs/)).toHaveCount(0)
          await expect(settings.getByRole('listitem')).toHaveCount(0)
          await expect(go).toBeEnabled()
          await shot('nothing')
          for (const [name, answer, why] of [
            ['not-reported', cannot('not_reported'), NOT_REPORTED],
            ['incomplete', cannot('incomplete'), "reet couldn't read every skills folder on studio, so it can't say what would change. Look for Incomplete scan under What Reet saw."],
            ['too-many', cannot('too_many'), "reet can compare up to 512 skills across the folders on studio, and it has more. It can't say what would change, so this can't be saved."],
            ['stale', cannot('stale'), STALE],
            ['paused', cannot('paused','paused'), PAUSED],
            ['needs-update', {...changes(),preview:{...changes().preview,access:'needs-update'}}, "Update reet on studio first. This version can't follow a library."],
            ['needs-newer-controller', {...changes(),preview:{...changes().preview,access:'needs-newer-controller'}}, 'This reet server is older than reet on studio. Update the server first.'],
            ['unknown', cannot('invented'), "reet can't say what would change on studio. Reload this page."],
          ]) {
            await select.selectOption('scan-only')
            await expect(heading).toHaveCount(0)
            my.answer = answer
            await select.selectOption('legacy')
            await expect(settings.getByRole('status').filter({hasText:why})).toHaveCount(1)
            await expect(settings.getByText(why,{exact:true})).toBeVisible()
            await expect(go).toHaveAccessibleDescription(why)
            await expect(go).toBeDisabled()
            await expect(settings.getByRole('listitem')).toHaveCount(0)
            await expect(settings.getByText(/kept on studio for 30 days/)).toHaveCount(0)
            await expect(settings.getByRole('button',{name:'Check again'})).toHaveCount(1)
            await go.click({force:true})
            await inside()
            await shot(name)
          }
          expect(my.writes).toEqual([])

          // A failure is an alert. Try again keeps the focus while it reads, then its replacement has it.
          await select.selectOption('scan-only')
          my.answer = {status:500,json:{error:'No'}}
          await select.selectOption('legacy')
          await expect(settings.getByRole('alert')).toHaveText("Couldn't read what is on studio. Try again.")
          await expect(go).toBeDisabled()
          await expect(go).toHaveAccessibleDescription("Couldn't read what is on studio. Try again.")
          await shot('failed')
          const retry = settings.getByRole('button',{name:'Try again'}), check = settings.getByRole('button',{name:'Check again'})
          if (width < 500) expect((await retry.boundingBox()).height).toBeGreaterThanOrEqual(44)
          await retry.focus()
          let read = held()
          my.answer = read.answer
          await press(retry)
          await expect(settings.getByText('Looking at what is there…',{exact:true})).toBeVisible()
          await expect(settings.getByRole('alert')).toHaveCount(0)
          await expect(retry).toBeFocused()
          read.send({status:500,json:{error:'No'}})
          await expect(settings.getByRole('alert')).toBeVisible()
          await expect(retry).toBeFocused()
          my.answer = cannot('not_reported')
          await press(retry)
          await expect(settings.getByText(NOT_REPORTED,{exact:true})).toBeVisible()
          await expect(check).toBeFocused()
          await expect(retry).toHaveCount(0)
          my.answer = changes()
          await press(check)
          await expect(line('Adds 3 skills')).toBeVisible()
          await expect(check).toHaveCount(0)
          await expect(heading).toBeFocused()
          await expect(go).toBeEnabled()

          // A slow answer that lands after another mode was chosen, or after a newer look, shows nothing.
          read = held()
          my.answer = read.answer
          await select.selectOption('scan-only')
          await select.selectOption('legacy')
          await expect(settings.getByText('Looking at what is there…',{exact:true})).toBeVisible()
          await expect(line('Adds 3 skills')).toHaveCount(0)
          await select.selectOption('backup-only')
          read.send(library({add:['late']}))
          await expect(settings.getByText(/Review and save a private copy/)).toBeVisible()
          await expect(heading).toHaveCount(0)
          read = held()
          my.answer = read.answer
          await select.selectOption('legacy')
          await select.selectOption('scan-only')
          my.answer = library({add:['one','two']})
          await select.selectOption('legacy')
          await expect(line('Adds 2 skills')).toBeVisible()
          read.send(library({add:['late']}))
          await press(settings.getByRole('button',{name:'Copy command'}))
          await expect(settings.getByText(/^(Copied|Not copied)$/)).toBeVisible()
          await expect(line('Adds 2 skills')).toBeVisible()
          await expect(line('Adds 1 skill')).toHaveCount(0)
          expect(my.writes).toEqual([])

          // Sync was paused and is turned back on, as the page asks: a new look lets it be saved.
          await select.selectOption('scan-only')
          my.answer = cannot('paused','paused')
          await select.selectOption('legacy')
          await expect(go).toHaveAccessibleDescription(PAUSED)
          my.answer = changes()
          await press(check)
          await expect(line('Adds 3 skills')).toBeVisible()
          await expect(settings.getByText(PAUSED,{exact:true})).toHaveCount(0)
          await press(go)
          await expect(settings.getByRole('status').filter({hasText:'Saved. studio follows your library from its next check-in.'})).toBeVisible()
          expect(my.writes).toEqual([{agentId:'studio-id',expected:'scan-only',policy:'legacy'}])
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // Forty names, one of them 120 characters; then the setting has changed elsewhere, and nothing is said to be saved.
      {
        const {my, page, context, errors, settings, open, select, go, press, inside, shot} = await follow(width, theme, {refuse:true})
        try {
          await page.clock.install()
          await open()
          my.answer = many()
          await select.selectOption('legacy')
          const names = settings.getByRole('listitem')
          await expect(names).toHaveCount(8)
          await expect(settings.getByText(longName,{exact:true})).toBeVisible()
          await inside()
          await shot('many')
          const all = settings.getByRole('button',{name:'Show all 40'})
          await expect(all).toHaveAttribute('aria-expanded','false')
          if (width < 500) expect((await all.boundingBox()).height).toBeGreaterThanOrEqual(44)
          await all.focus()
          await press(all)
          await expect(names).toHaveCount(40)
          await expect(settings.getByRole('button',{name:'Show fewer'})).toBeFocused()
          await inside()
          await shot('many-open')
          await go.focus()
          await press(go)
          const refused = 'The saved setting could not be confirmed. Reload this page before saving again.'
          await expect(settings.getByRole('alert')).toHaveText(refused)
          await expect(settings.getByText(/^Saved/)).toHaveCount(0)
          await expect(go).toBeDisabled()
          await expect(go).toBeFocused()
          await expect(go).toHaveAccessibleDescription(refused)
          expect(my.writes).toHaveLength(1)
          await shot('refused')
          // Only a reload helps now, so an old scan offers no new look.
          await page.clock.fastForward('06:00')
          await expect(settings.getByText('From its scan 8 min ago.',{exact:true})).toBeVisible()
          await expect(settings.getByRole('button',{name:'Check again'})).toHaveCount(0)
          await expect(go).toHaveAccessibleDescription(refused)
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // A list left open until its scan is old says so, and stays until the person looks again.
      {
        const {my, page, context, errors, settings, open, select, go, line, heading, press, inside, shot} = await follow(width, theme)
        try {
          await page.clock.install()
          await open()
          my.answer = changes()
          await select.selectOption('legacy')
          await expect(go).toBeEnabled()
          await page.clock.fastForward('06:00')
          await expect(settings.getByRole('status').filter({hasText:STALE})).toHaveCount(1)
          await expect(go).toHaveAccessibleDescription(STALE)
          await expect(go).toBeDisabled()
          await expect(settings.getByText('From its scan 8 min ago.',{exact:true})).toBeVisible()
          await expect(line('Replaces 2')).toBeVisible()
          expect(my.reads).toBe(1)
          await inside()
          await shot('old')
          const check = settings.getByRole('button',{name:'Check again'})
          await check.focus()
          my.answer = library({add:['one']})
          await press(check)
          await expect(line('Adds 1 skill')).toBeVisible()
          await expect(line('Replaces 2')).toHaveCount(0)
          await expect(heading).toBeFocused()
          await expect(go).toBeEnabled()
          expect(my.writes).toEqual([])
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
    }

    // The list around the form. A save, or a read of the machines, must not take the open one from under the person.
    // The clock stands still, so the page reads its machines again only when `poll` says. The sync read answers as the
    // server does: the mode's name for every mode but Follow library, which is `ok` or `installing` from the save on.
    const fleet = async (width, theme, hosts, mode, path='/machines', state={}) => {
      const my = {modes:Object.fromEntries(hosts.map(host=>[host,mode])), state, hosts, locked:'', writes:[]}
      const scope = host => ({...makeGroup(host,1),complete:true})
      const {page, context, errors} = await openWorkspace(browser, {width, theme, touch:width<500, routes:{
        '/api/v2/sync':() => ({...sync, environments:my.hosts.map(scope), machines:my.hosts.map(host=>({host,groups:[scope(host)],skillCount:2})), agents:my.hosts.map(host=>({...makeAgent(host),skillPolicy:my.modes[host] || mode,locked:host === my.locked}))}),
        '/api/v2/sync/skills':() => ({active:1,work:{},activity:[],machines:my.hosts.map(host=>({agentId:host+'-id',host,skillPolicy:my.modes[host] || mode,online:true,lastSeen:now,waiting:[],failed:[],
          state:(my.modes[host] || mode) === 'legacy' ? my.state[host] || 'ok' : my.modes[host] || mode}))}),
        '/api/v2/sync/skills/compare':() => library({add:['one']}),
        '/api/v2/sync/skills/policy':r => {
          const {agentId, expected, policy} = r.postDataJSON()
          my.writes.push([agentId, expected, policy])
          my.modes = {...my.modes,[agentId.replace(/-id$/,'')]:policy}
          return {policy}
        },
      }})
      await page.clock.install()
      await page.goto(base+path)
      await expect(page.locator('[data-row]')).toHaveText(hosts)
      await page.clock.pauseAt(Date.now()+60000)
      const card = host => page.getByRole('article',{name:host,exact:true})
      return {my, page, context, errors, card,
        rows:names => expect(page.locator('[data-row]')).toHaveText(names),
        row:host => page.locator(`[data-row="${host}"]`),
        poll:() => page.clock.runFor(5000),
        select:host => card(host).getByRole('combobox',{name:'Skill mode'}),
        // Chooses a mode on the machine's Skills tab and saves it with Enter.
        save:async (host, mode, button='Save skill mode') => {
          await openMachine(card(host),'Skills')
          await card(host).getByRole('combobox',{name:'Skill mode'}).selectOption(mode)
          const go = card(host).getByRole('button',{name:button,exact:true})
          await expect(go).toBeEnabled()
          await go.press('Enter')
        },
        // The saved machine is still the open one, its receipt can be read and the focus is on the button.
        still:async (host, receipt) => {
          await expect(card(host).getByRole('status').filter({hasText:receipt})).toBeVisible()
          await expect(card(host).getByRole('button',{name:'Save skill mode'})).toBeFocused()
        },
        shot:async name => { if (shots) await page.screenshot({fullPage:true,path:shots+'/fleet-'+name+'-'+width+'-'+theme+'.png'}) },
      }
    }
    const follows = host => `Saved. ${host} follows your library from its next check-in.`
    for (const [width, theme] of [[390,'dark'],[1440,'light']]) {
      // From the last row, in the order that puts what needs a look first.
      {
        const {my, page, context, errors, card, rows, poll, save, still, shot} = await fleet(width, theme, ['alpha','bravo','charlie'], 'scan-only')
        try {
          await save('charlie','legacy','Follow library')
          await expect(card('charlie').locator('.status')).toHaveText(/^Follow library\s*Starts at the next check-in\.$/)
          await still('charlie', follows('charlie'))
          await rows(['alpha','bravo','charlie'])
          await expect(page.getByText(/not confirmed|needs? a look/i)).toHaveCount(0)
          await shot('saved')
          my.state.charlie = 'installing'
          await poll()
          await expect(card('charlie').locator('.status')).toHaveText('Installing skills…')
          await still('charlie', follows('charlie'))
          await rows(['alpha','bravo','charlie'])
          // What the person asks for themselves settles the list, the open machine with it.
          await page.getByLabel('Search machines').fill('bravo')
          await rows(['bravo'])
          await page.getByLabel('Search machines').fill('')
          await rows(['charlie','alpha','bravo'])
          expect(my.writes).toEqual([['charlie-id','scan-only','legacy']])
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // Under a filter the saved machine no longer matches: it stays until it is closed, and the focus goes to the row in its place.
      {
        const {my, page, context, errors, card, rows, row, poll, save, still, shot} = await fleet(width, theme, ['alpha','bravo','charlie'], 'scan-only', '/machines?show=policy')
        try {
          await save('alpha','legacy','Follow library')
          await expect(card('alpha').locator('.status')).toHaveText(/^Follow library/)
          await still('alpha', follows('alpha'))
          await rows(['alpha','bravo','charlie'])
          await shot('filtered')
          await poll()
          await expect(card('alpha').locator('.status')).toHaveText('Skills in sync')
          await still('alpha', follows('alpha'))
          await rows(['alpha','bravo','charlie'])
          await page.keyboard.press('Escape')
          await rows(['bravo','charlie'])
          await expect(row('bravo')).toBeFocused()
          expect(my.writes).toEqual([['alpha-id','scan-only','legacy']])
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // Leaving Follow library from a lower row; then the setting is changed elsewhere, and back.
      {
        const {my, context, errors, card, rows, poll, select, save, still} = await fleet(width, theme, ['alpha','bravo','charlie'], 'legacy')
        try {
          await save('charlie','scan-only')
          await expect(card('charlie').locator('.status')).toHaveText(/^Scan only/)
          await still('charlie', 'Saved. No files changed by this setting.')
          await rows(['alpha','bravo','charlie'])
          await poll()
          await still('charlie', 'Saved. No files changed by this setting.')
          await rows(['alpha','bravo','charlie'])
          my.modes.charlie = 'legacy'
          await poll()
          await expect(select('charlie')).toHaveValue('legacy')
          await expect(card('charlie').getByText(/^Saved\./)).toHaveCount(0)
          await rows(['alpha','bravo','charlie'])
          expect(my.writes).toEqual([['charlie-id','legacy','scan-only']])
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      {
        const {my, context, errors, card, poll, select, save, still} = await fleet(width, theme, ['alpha','bravo','charlie'], 'scan-only')
        try {
          await save('charlie','legacy','Follow library')
          await still('charlie', follows('charlie'))
          my.modes.charlie = 'scan-only'
          await poll()
          await expect(card('charlie').locator('.status')).toHaveText(/^Scan only/)
          await expect(select('charlie')).toHaveValue('scan-only')
          await expect(card('charlie').getByText(/^Saved\./)).toHaveCount(0)
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // Two machines fail while the person is choosing a mode on a third: what was below it stays below, and the choice
      // keeps the focus and its place in the panel.
      {
        const {my, page, context, errors, rows, row, poll, select} = await fleet(width, theme, ['alpha','bravo','charlie','delta','echo'], 'legacy')
        try {
          await page.setViewportSize({width,height:500})
          await openMachine(page.getByRole('article',{name:'charlie',exact:true}),'Skills')
          await select('charlie').focus()
          await select('charlie').selectOption('backup-only')
          const panel = page.locator('.split-detail .panel')
          const scrolled = await panel.evaluate(el => { el.scrollTop = 60; return el.scrollTop })
          expect(scrolled).toBe(width > 1200 ? 60 : 0) // under its row on a phone, where the page scrolls
          my.state = {delta:'failed',echo:'failed'}
          await poll()
          await rows(['charlie','delta','echo','alpha','bravo'])
          await expect(select('charlie')).toBeFocused()
          await expect(select('charlie')).toHaveValue('backup-only')
          expect(await panel.evaluate(el => el.scrollTop)).toBe(scrolled)
          await row('bravo').click()
          await rows(['delta','echo','alpha','bravo','charlie'])
          await expect(row('bravo')).toBeFocused()
          await expect(row('bravo')).toHaveAttribute('aria-expanded','true')
          expect(my.writes).toEqual([])
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // Set one machine, go on to the next, and so on. Each is reached in turn, by the arrows and by a click, whether the one
      // left has finished before the person moves on or only after, when it goes from the filter or to the end of the list.
      for (const path of ['/machines?show=policy','/machines']) for (const by of ['keys','click']) for (const late of [false,true]) {
        const hosts = ['alpha','bravo','charlie','delta','echo'], filtered = path !== '/machines'
        const {my, page, context, errors, card, rows, row, poll, save, still} = await fleet(width, theme, hosts, 'scan-only', path)
        try {
          for (const [i, host] of hosts.entries()) {
            if (late) {
              my.state = Object.fromEntries(hosts.slice(0,i).map(host=>[host,'ok']))
              await poll()
              if (i) await expect(row(host)).toBeFocused()
            }
            await expect(row(host)).toHaveAttribute('aria-expanded', width > 1200 || i ? 'true' : 'false')
            await rows([...hosts.slice(i), ...filtered ? [] : hosts.slice(0,i)])
            if (late) my.state[host] = 'installing'
            await save(host,'legacy','Follow library')
            await poll()
            await expect(card(host).locator('.status')).toHaveText(late ? 'Installing skills…' : 'Skills in sync')
            await still(host, follows(host))
            await row(host).focus()
            if (host === 'echo') break
            if (by === 'click') await row(hosts[i+1]).click()
            else await page.keyboard.press('ArrowDown')
            if (by === 'keys' && width < 1200) await page.keyboard.press('Enter') // there the arrows only move
            await expect(row(hosts[i+1])).toBeFocused()
          }
          // The last one the filter showed leaves nothing but the way back.
          await page.keyboard.press('Escape')
          await rows(filtered ? [] : late ? ['echo',...hosts.slice(0,4)] : hosts)
          await expect(filtered ? page.getByRole('button',{name:'Clear filters'}) : row('echo')).toBeFocused()
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // A machine added while one is open is below it when it sorts there, so the arrows reach that one too.
      {
        const {my, page, context, errors, rows, row, poll} = await fleet(width, theme, ['alpha','charlie'], 'scan-only')
        try {
          await row('charlie').click()
          my.hosts = ['alpha','bravo','charlie','delta']
          await poll()
          await rows(['alpha','bravo','charlie','delta'])
          await page.keyboard.press('ArrowDown')
          await expect(row('delta')).toBeFocused()
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // Going up from one that failed: it takes its own place first, so the one opened is not put above its neighbours.
      {
        const {my, context, errors, rows, row, poll} = await fleet(width, theme, ['alpha','bravo','charlie'], 'legacy')
        try {
          await row('charlie').click()
          my.state.charlie = 'failed'
          await poll()
          await rows(['alpha','bravo','charlie'])
          await row('bravo').click()
          await rows(['charlie','alpha','bravo'])
          await expect(row('bravo')).toBeFocused()
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // On a phone the detail is in the page, under its row, and beside the list its panel scrolls. Either way it stays under
      // the thumb while machines below it fail and the ones above it go. A tap gives no focus in every browser, so that is
      // not what it hangs on.
      for (const [above, focus] of [[2,true],[5,true],[5,false]]) {
        const hosts = ['alpha','bravo','charlie','delta','echo','fern','golf','hotel'].slice(0, above + 3), open = hosts[above]
        const {my, page, context, errors, rows, poll, select, card} = await fleet(width, theme, hosts, 'scan-only')
        try {
          await openMachine(card(open),'Skills')
          if (focus) await select(open).focus()
          else await page.evaluate(() => document.activeElement.blur())
          await page.locator('.split-detail .panel').evaluate(el => { el.scrollTop = 60 })
          await page.locator(`[data-row="${hosts[above-2]}"]`).evaluate(el => scrollTo(0, scrollY + el.getBoundingClientRect().top - 80))
          const top = () => select(open).evaluate(el => el.getBoundingClientRect().top)
          const before = await top()
          expect(before).toBeLessThan(812)
          my.modes = {...my.modes,[hosts[above+1]]:'legacy',[hosts[above+2]]:'legacy'}
          my.state = {[hosts[above+1]]:'failed',[hosts[above+2]]:'failed'}
          await poll()
          await expect(card(hosts[above+2]).locator('.status')).toHaveText(/^Skill sync failed/)
          expect(Math.abs(await top() - before)).toBeLessThanOrEqual(1) // rows have part pixels, the page scrolls in whole ones
          await rows([...hosts.slice(above), ...hosts.slice(0,above)])
          if (focus) await expect(select(open)).toBeFocused()
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // Their own change of search or sort moves the rows, not the page: the field they type in stays where it is.
      if (width < 1200) {
        const hosts = ['alpha','bravo','charlie','delta','echo','fern','golf','hotel']
        const {my, page, context, errors, rows, row, poll} = await fleet(width, theme, hosts, 'scan-only')
        try {
          const field = page.getByLabel('Search machines'), top = () => field.evaluate(el => Math.round(el.getBoundingClientRect().top))
          await field.fill('fern')
          await row('fern').click()
          await field.click()
          let before = await top()
          await field.fill('')
          await rows(hosts)
          expect(await top()).toBe(before)
          await expect(field).toBeFocused()
          my.modes = {...my.modes,hotel:'legacy'}
          my.state = {hotel:'failed'}
          await poll()
          await row('hotel').click()
          await rows(['hotel',...hosts.slice(0,-1)])
          await page.getByRole('button',{name:/^View/}).click()
          before = await top()
          await page.getByRole('radio',{name:'Name',exact:true}).check()
          await rows(hosts)
          expect(await top()).toBe(before)
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // The rows move up as a finished machine leaves, so the second half of a double-click lands on the row after: it does nothing there.
      if (width > 1200) {
        const {page, context, errors, card, rows, row, poll, save} = await fleet(width, theme, ['alpha','bravo','charlie','delta'], 'scan-only', '/machines?show=policy')
        try {
          await save('alpha','legacy','Follow library')
          await poll()
          await expect(card('alpha').locator('.status')).toHaveText('Skills in sync')
          await page.evaluate(() => scrollTo(0, 0))
          const terminal = await card('charlie').getByRole('link',{name:'Open terminal'}).boundingBox(), gone = await card('alpha').boundingBox()
          await page.mouse.dblclick(terminal.x + 20, terminal.y + terminal.height - 2 - gone.height)
          await rows(['bravo','charlie','delta'])
          await expect(row('bravo')).toHaveAttribute('aria-expanded','true')
          await expect(page).toHaveURL(/\/machines\?/)
          // Used fast, the rest of the row still does what it is for.
          await page.getByRole('button',{name:'Select',exact:true}).click()
          const box = page.getByRole('checkbox',{name:'Select charlie'})
          await box.dblclick()
          await expect(box).not.toBeChecked()
          await box.click({clickCount:3})
          await expect(box).toBeChecked()
          await card('delta').locator('summary').dblclick()
          await card('delta').getByRole('menuitem',{name:'Commands…'}).click()
          await expect(page.getByRole('dialog')).toBeVisible()
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // Something new above what the person is looking at in the panel: the browser keeps it under the pointer.
      if (width > 1200) {
        const {my, page, context, errors, card, poll, select} = await fleet(width, theme, ['alpha','bravo'], 'scan-only')
        try {
          await page.setViewportSize({width,height:500})
          await openMachine(card('alpha'),'Skills')
          const top = () => select('alpha').evaluate(el => Math.round(el.getBoundingClientRect().top))
          expect(await page.locator('.split-detail .panel').evaluate(el => { el.scrollTop = 120; return el.scrollTop })).toBe(120)
          const before = await top()
          my.locked = 'alpha'
          await poll()
          await expect(card('alpha').locator('[data-locked]')).toHaveCount(1)
          await expect.poll(top).toBe(before)
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
      // The panel's first machine, opened by the page and not used, leaves with its status. The one used after it stays, even when the first is back.
      if (width > 1200) {
        const {my, page, context, errors, card, rows, row, poll, select} = await fleet(width, theme, ['alpha','bravo'], 'legacy', '/machines?show=attention', {alpha:'failed',bravo:'failed'})
        try {
          await expect(row('alpha')).toHaveAttribute('aria-expanded','true')
          my.state = {bravo:'failed'}
          await poll()
          await rows(['bravo'])
          await openMachine(card('bravo'),'Skills')
          await select('bravo').focus()
          my.state = {alpha:'failed',bravo:'failed'}
          await poll()
          await rows(['alpha','bravo'])
          await expect(row('bravo')).toHaveAttribute('aria-expanded','true')
          await expect(select('bravo')).toBeFocused()
          expect(errors).toEqual([])
        } finally { await context.close() }
      }
    }
  }
  console.log('Machine skill review: desktop/phone, keyboard, exact enrolment, read-only preview, policy save and stale refusal, and what following the library would change.')
} finally { await browser.close() }

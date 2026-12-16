// Settings > Agents contract: each agent's default model and effort, how a new session opens (agent, base branch, worktrees),
// the favourite-models manager (star/unstar, add with Other, move, one default per agent, stale order), a viewer's
// read-only view, and the phone fit. Runs against the built app with every API answer mocked.
import { chromium, expect } from '@playwright/test'
import { installApi } from './helpers/longtext.mjs'
const base = process.env.REET_UI_URL || 'http://127.0.0.1:4173'
const browser = await chromium.launch({headless:true, executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || '/usr/bin/chromium', args:['--no-sandbox']})
const only = process.env.REET_E2E_ONLY ? new RegExp(process.env.REET_E2E_ONLY, 'i') : null
const run = name => !only || only.test(name)

const now = Date.now()
const owner = {id:1, name:'Sam Example', email:'sam@example.test', role:'owner'}
const viewer = {id:3, name:'Viewer', email:'v@example.test', role:'viewer'}
let currentUser = owner, profileFailure = false
let chatEnabled, profile, favourites, patches, addCalls, deleteCalls, orderCalls, defaultCalls, effortCalls, staleOrder, defaultGate

function reset(user = owner) {
  currentUser = user
  profile = {theme:'system', timezone:'Europe/London', dateFormat:'', shelfView:'list', cardsExpanded:false, hostedPrefix:'reet-', updatedAt:now,
    defaultBaseBranch:'', worktreesByDefault:false, defaultTool:'', defaultModel:'', defaultEffort:''}
  chatEnabled = {claude:false, codex:false}
  favourites = {version:1, favourites:[{tool:'claude', model:'sonnet', agentDefault:false}, {tool:'opencode', model:'anthropic/claude-sonnet-4-5', agentDefault:false}]}
  patches = []; addCalls = []; deleteCalls = []; orderCalls = []; defaultCalls = []; effortCalls = []; staleOrder = false; defaultGate = null; profileFailure = false
}

const extra = {
  '/api/v2/profile': req => {
    if (req.method() === 'PATCH') {
      const body = req.postDataJSON()
      patches.push(body)
      const {chatAgents, ...rest} = body
      if (chatAgents) chatEnabled = {...chatEnabled, ...chatAgents}
      profile = {...profile, ...rest, updatedAt:Date.now()}
    }
    return {user:currentUser, profile, chatEnabled, sessionCount:1, accounts:true}
  },
  '/api/v2/profile/model-favourites': req => {
    const url = new URL(req.url())
    if (req.method() === 'POST') {
      const body = req.postDataJSON()
      addCalls.push(body)
      if (!favourites.favourites.some(f => f.tool === body.tool && f.model === body.model)) {
        favourites = {...favourites, version:favourites.version + 1, favourites:[...favourites.favourites, {tool:body.tool, model:body.model, agentDefault:false}]}
      }
      return favourites
    }
    if (req.method() === 'DELETE') {
      const tool = url.searchParams.get('tool'), model = url.searchParams.get('model')
      deleteCalls.push({tool, model})
      favourites = {...favourites, version:favourites.version + 1, favourites:favourites.favourites.filter(f => f.tool !== tool || f.model !== model)}
      return {}
    }
    return favourites
  },
  '/api/v2/profile/model-favourites/order': req => {
    const body = req.postDataJSON()
    orderCalls.push(body)
    const byKey = new Map(favourites.favourites.map(f => [`${f.tool}\u0000${f.model}`, f]))
    favourites = {...favourites, version:favourites.version + 1, favourites:body.items.map(item => ({...byKey.get(`${item.tool}\u0000${item.model}`), tool:item.tool, model:item.model}))}
    return favourites
  },
  '/api/v2/profile/model-favourites/default': req => {
    const body = req.postDataJSON()
    defaultCalls.push(body)
    favourites = {...favourites, version:favourites.version + 1, favourites:favourites.favourites.map(f => f.tool === body.tool ? {...f, agentDefault:!!body.model && f.model === body.model} : f)}
    return favourites
  },
  // The effort is the agent's own: kept with or without a default model.
  '/api/v2/profile/model-favourites/default-effort': req => {
    const body = req.postDataJSON()
    effortCalls.push(body)
    const efforts = {...favourites.efforts}
    if (body.effort) efforts[body.tool] = body.effort; else delete efforts[body.tool]
    favourites = {...favourites, version:favourites.version + 1, efforts}
    return favourites
  },
  '/api/v2/models': req => {
    const tool = new URL(req.url()).searchParams.get('tool')
    return {machines:[{agentId:'studio', host:'studio', state:'listed', tool,
      models:tool === 'opencode' ? [{id:'openai/gpt-5', provider:'openai'}, {id:'anthropic/claude-sonnet-4-5', provider:'anthropic'}] : [],
      more:false, source:'opencode models', version:'', fetchedAt:now, checkedAt:now, reason:'', sentence:''}]}
  },
}

async function open({viewport = {width:1280, height:900}, touch = false, user = owner, failProfile = false} = {}) {
  reset(user)
  profileFailure = failProfile
  const status = {mode:'accounts', setupRequired:false, bootstrapRequired:false, signupEnabled:false, user}
  const context = await browser.newContext({viewport, hasTouch:touch, isMobile:touch})
  const page = await context.newPage()
  const errors = []
  page.on('pageerror', e => errors.push(e.message))
  const unmocked = await installApi(page, {status, extra})
  // A failed profile read is a status the shared fixture's JSON answers cannot send.
  await page.route('**/api/v2/profile', async route => {
    if (profileFailure) return route.fulfill({status:500, json:{error:'down'}})
    return route.fallback()
  })
  // The stale-order case needs a 409 status, which the shared fixture's own answers cannot send.
  await page.route('**/api/v2/profile/model-favourites/order', async route => {
    if (staleOrder) { staleOrder = false; return route.fulfill({status:409, json:{error:'Your favourites changed. Reload them, then try again.'}}) }
    return route.fallback()
  })
  // Hold one default answer so the local one-default-per-agent rule is seen before the server's list arrives.
  await page.route('**/api/v2/profile/model-favourites/default', async route => {
    if (defaultGate) await defaultGate
    return route.fallback()
  })
  await page.goto(`${base}/account/profile#agents`)
  await expect(page.getByRole('heading', {name:'Agents', level:2})).toBeVisible()
  await expect(page).toHaveURL(`${base}/account/agents`)
  await expect(page.locator('nav[aria-label="Personal settings"] a[href="/account/agents"]').first()).toHaveAttribute('aria-current', 'page')
  return {context, page, errors, unmocked}
}

try {
  // Each agent has a row: its model and its effort save as they are chosen, and so does how a new session opens.
  if (run('defaults save')) {
    const {context, page, errors, unmocked} = await open()
    await expect(page.getByRole('button', {name:'Save defaults'})).toHaveCount(0)
    await page.getByLabel('Cline effort').selectOption('high')
    // Named by its words: the boot shell's own empty status line is still there while the shell fades.
    await expect(page.getByRole('status').filter({hasText:'Cline starts'})).toContainText('Cline starts on high effort.')
    expect(effortCalls).toEqual([{tool:'cline', effort:'high'}])
    await page.getByRole('button', {name:/^Cline model:/}).click()
    const list = page.getByRole('listbox', {name:'Cline model'})
    await list.getByRole('option', {name:'Other…'}).click()
    await page.getByLabel('Model name').fill('cline/model-x')
    await page.getByRole('button', {name:'Use', exact:true}).click()
    await expect(page.getByRole('button', {name:'Cline model: cline/model-x'})).toBeVisible()
    await expect.poll(() => defaultCalls).toEqual([{tool:'cline', model:'cline/model-x'}])
    expect(addCalls).toEqual([{tool:'cline', model:'cline/model-x'}])
    // An agent with no default says the agent decides, and one whose chat or terminal takes no effort says where it reaches.
    await expect(page.getByRole('button', {name:'Codex model: the agent decides'})).toBeVisible()
    await expect(page.locator('[data-agent=opencode]')).toContainText('Effort reaches chats only.')
    await page.getByLabel('Agent to open on', {exact:true}).selectOption('cline')
    await expect.poll(() => patches.length).toBe(1)
    await page.getByLabel('Base branch for fresh worktrees').fill('main')
    await page.getByLabel('Base branch for fresh worktrees').blur()
    await expect.poll(() => patches.length).toBe(2)
    await page.getByLabel('Start in a fresh worktree').selectOption('yes')
    await expect.poll(() => patches.length).toBe(3)
    expect(patches).toEqual([{defaultTool:'cline'}, {defaultBaseBranch:'main'}, {worktreesByDefault:true}])
    expect(errors).toEqual([])
    expect(unmocked).toEqual([])
    await context.close()
  }

  // Cline's row carries its billing source, saved on its own as it is chosen.
  if (run('default source')) {
    const {context, page, errors, unmocked} = await open()
    const source = page.getByLabel('Cline billing source', {exact:true})
    await expect(source).toBeVisible()
    await expect(source.locator('option')).toHaveText(['Cline’s own choice', 'Usage-Billing', 'ClinePass'])
    await expect(source).toHaveValue('')
    await source.selectOption('cline-pass')
    await expect.poll(() => patches.length).toBe(1)
    expect(patches[0]).toEqual({defaultClineSource:'cline-pass'})
    await expect(page.getByLabel('Cline billing source', {exact:true})).toHaveValue('cline-pass')
    await page.getByLabel('Cline billing source', {exact:true}).selectOption('')
    await expect.poll(() => patches.length).toBe(2)
    expect(patches[1]).toEqual({defaultClineSource:''})
    expect(errors).toEqual([])
    expect(unmocked).toEqual([])
    await context.close()
  }

  // A default source reet has no label for (an id saved by an older version) stays visible and selected, and another
  // save leaves it alone.
  if (run('legacy default source')) {
    const {context, page, errors, unmocked} = await open()
    profile.defaultClineSource = 'legacy-provider'
    await page.reload()
    await expect(page.getByRole('heading', {name:'Agents', level:2})).toBeVisible()
    const source = page.getByLabel('Cline billing source', {exact:true})
    await expect(source).toHaveValue('legacy-provider')
    await expect(source.locator('option')).toHaveText(['Cline’s own choice', 'Usage-Billing', 'ClinePass', 'legacy-provider'])
    await page.getByLabel('Start in a fresh worktree').selectOption('yes')
    await expect.poll(() => patches.length).toBe(1)
    expect(patches[0]).toEqual({worktreesByDefault:true})
    await expect(page.getByLabel('Cline billing source', {exact:true})).toHaveValue('legacy-provider')
    expect(errors).toEqual([])
    expect(unmocked).toEqual([])
    await context.close()
  }

  // A model and effort saved on the account before each agent had its own: the page offers to move them or drop them,
  // and choosing another agent to open on drops them too, since they belonged to the old one.
  if (run('older account default')) {
    const {context, page, errors} = await open()
    Object.assign(profile, {defaultTool:'claude', defaultModel:'opus', defaultEffort:'high'})
    await page.reload()
    const old = page.locator('[data-legacy]')
    await expect(old).toContainText('An older default is still saved: Claude Code on opus, high effort')
    await old.getByRole('button', {name:'Discard'}).click()
    await expect(old).toHaveCount(0)
    expect(patches).toEqual([{defaultModel:'', defaultEffort:''}])
    expect(addCalls).toEqual([])
    Object.assign(profile, {defaultModel:'opus', defaultEffort:'high'}); patches.length = 0
    await page.reload()
    await expect(old).toBeVisible()
    await page.getByLabel('Agent to open on', {exact:true}).selectOption('codex')
    await expect(old).toHaveCount(0)
    expect(patches).toEqual([{defaultTool:'codex', defaultModel:'', defaultEffort:''}])
    expect(errors).toEqual([])
    await context.close()
  }

  // A model needs its agent: the page refuses before the server, and nothing is PATCHed.
  if (run('gated chat switches')) {
    const {context, page, errors} = await open()
    const group = page.getByRole('group', {name:'Gaffer chats still being verified'})
    await expect(group).toBeVisible()
    await expect(group.getByText(/Not yet checked with a signed-in account/)).toBeVisible()
    const claude = group.getByRole('checkbox', {name:'Claude Code in Gaffer'}), codex = group.getByRole('checkbox', {name:'Codex in Gaffer'})
    await expect(claude).not.toBeChecked()
    await expect(codex).not.toBeChecked()
    await claude.check()
    await expect.poll(() => patches.length).toBe(1)
    expect(patches[0]).toEqual({chatAgents:{claude:true}})
    await expect(claude).toBeChecked()
    await expect(codex).not.toBeChecked()
    await claude.uncheck()
    await expect.poll(() => patches.length).toBe(2)
    expect(patches[1]).toEqual({chatAgents:{claude:false}})
    await expect(claude).not.toBeChecked()
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('a refused gated chat switch puts the box back')) {
    const {context, page, errors} = await open()
    const group = page.getByRole('group', {name:'Gaffer chats still being verified'})
    const claude = group.getByRole('checkbox', {name:'Claude Code in Gaffer'})
    await expect(claude).not.toBeChecked()
    profileFailure = true
    // A refused save restores unchecked before Playwright may finish the click;
    // check() would incorrectly require the rejected state to remain checked.
    await claude.click()
    await expect(group.getByRole('alert')).toHaveText('down')
    // The server still has the chat off, and the box says so.
    await expect(claude).not.toBeChecked()
    expect(patches).toEqual([])
    profileFailure = false
    await claude.check()
    await expect.poll(() => patches.length).toBe(1)
    await expect(claude).toBeChecked()
    await context.close()
  }

  // Plan limits are read for every account, with no switch: Settings > Agents says what reet reads under Usage and
  // links to the Usage page. Nothing on the page sends the old setting.
  if (run('usage note replaces the plan limits switch')) {
    const {context, page, errors} = await open()
    await expect(page.getByRole('heading', {name:'Usage', exact:true})).toBeVisible()
    await expect(page.getByRole('group', {name:'Plan limits'})).toHaveCount(0)
    await expect(page.locator('[data-plan-limits]')).toHaveCount(0)
    await expect(page.getByRole('checkbox', {name:"Show how much of each agent's plan is left"})).toHaveCount(0)
    const note = page.locator('[data-usage-note]')
    await expect(note.getByText(/uses an agent's own sign-in to ask that agent's provider how much of your plan is left\..*The sign-in stays on the machine; the controller.*for the agents reet can read a plan for\./)).toBeVisible()
    await expect(note).not.toContainText('Claude Code and Codex')
    await expect(note.getByRole('link', {name:/Which agents reet can read/})).toHaveAttribute('href', /docs\/agent-accounts\.md$/)
    await expect(note).not.toContainText('Off until you turn it on')
    await expect(note.getByRole('link', {name:'See all usage'})).toHaveAttribute('href', '/usage')
    // The chats' own switches are untouched by it.
    await expect(page.getByRole('group', {name:'Gaffer chats still being verified'}).getByRole('checkbox', {name:'Claude Code in Gaffer'})).not.toBeChecked()
    expect(patches.filter(body => 'planLimits' in body)).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('a viewer sees the usage note without a switch')) {
    const {context, page} = await open({user:viewer})
    await expect(page.locator('[data-usage-note]').getByRole('link', {name:'See all usage'})).toBeVisible()
    await expect(page.getByRole('checkbox', {name:"Show how much of each agent's plan is left"})).toHaveCount(0)
    await context.close()
  }

  if (run('gated chat switches are read-only for a viewer')) {
    const {context, page, errors} = await open({user:viewer})
    const group = page.getByRole('group', {name:'Gaffer chats still being verified'})
    await expect(group.getByRole('checkbox', {name:'Claude Code in Gaffer'})).toBeDisabled()
    await expect(group.getByRole('checkbox', {name:'Codex in Gaffer'})).toBeDisabled()
    expect(patches).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  if (run('a failed profile read locks how sessions open')) {
    const {context, page, errors} = await open({failProfile:true})
    await expect(page.getByLabel('Agent to open on', {exact:true})).toBeDisabled()
    await expect(page.getByLabel('Start in a fresh worktree')).toBeDisabled()
    await expect(page.getByRole('button', {name:'Retry'})).toBeVisible()
    expect(patches).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  // A refused save says why and the control shows what the server still has.
  if (run('a refused save puts the control back')) {
    const {context, page, errors} = await open()
    profileFailure = true
    await page.getByLabel('Agent to open on', {exact:true}).selectOption('claude')
    await expect(page.getByRole('alert')).toHaveText('down')
    await expect(page.getByLabel('Agent to open on', {exact:true})).toHaveValue('')
    expect(patches).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  // Starred models: star/unstar from a row's picker, star through Other, move, a stale order; the default is the row's.
  if (run('favourites')) {
    const {context, page, errors, unmocked} = await open()
    await page.getByRole('button', {name:/^Claude Code model:/}).click()
    await page.getByRole('listbox', {name:'Claude Code model'}).getByRole('button', {name:'Star haiku for Claude Code'}).click()
    await expect(page.getByRole('listbox', {name:'Claude Code model'}).getByRole('button', {name:'Unstar haiku for Claude Code'})).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByText('haiku', {exact:true})).toBeVisible()
    expect(addCalls).toEqual([{tool:'claude', model:'haiku'}])
    // Starring chose nothing: the row is still the agent's to decide.
    await expect(page.getByRole('button', {name:'Claude Code model: the agent decides'})).toBeVisible()

    await page.getByRole('button', {name:/^Claude Code model:/}).click()
    await page.getByRole('listbox', {name:'Claude Code model'}).getByRole('button', {name:'Unstar haiku for Claude Code'}).click()
    await page.keyboard.press('Escape')
    await expect(page.getByText('haiku', {exact:true})).toHaveCount(0)
    expect(deleteCalls).toEqual([{tool:'claude', model:'haiku'}])

    await page.getByLabel('Agent for the model to star').selectOption('opencode')
    await page.getByRole('button', {name:'Star a model for OpenCode'}).click()
    await page.getByRole('listbox', {name:'Star a model for OpenCode'}).getByRole('option', {name:'Other…'}).click()
    await page.getByLabel('Model name').fill('vendor/new-model')
    await page.getByRole('button', {name:'Use', exact:true}).click()
    await expect(page.getByText('vendor/new-model', {exact:true})).toBeVisible()
    expect(addCalls.at(-1)).toEqual({tool:'opencode', model:'vendor/new-model'})
    expect(defaultCalls).toEqual([])

    await page.getByRole('button', {name:'Move vendor/new-model up for OpenCode'}).click()
    await expect.poll(() => orderCalls.length).toBe(1)
    expect(orderCalls[0].items.filter(item => item.tool === 'opencode').map(item => item.model)).toEqual(['vendor/new-model', 'anthropic/claude-sonnet-4-5'])

    // The row's picker makes a starred model the default without starring it again, and the list marks it.
    const row = page.locator('.favs li')
    await page.getByRole('button', {name:/^OpenCode model:/}).click()
    await page.getByRole('listbox', {name:'OpenCode model'}).getByRole('option', {name:/^vendor\/new-model/}).click()
    await expect(row.filter({hasText:'vendor/new-model'})).toContainText('Default')
    await expect.poll(() => defaultCalls).toEqual([{tool:'opencode', model:'vendor/new-model'}])
    await expect(page.getByText('OpenCode starts on vendor/new-model.')).toBeVisible()
    expect(addCalls).toHaveLength(2)
    // One default an agent: before the server answers, the other model has already lost the mark.
    let releaseDefault
    defaultGate = new Promise(resolve => { releaseDefault = resolve })
    await page.getByRole('button', {name:/^OpenCode model:/}).click()
    await page.getByRole('listbox', {name:'OpenCode model'}).getByRole('option', {name:/^anthropic\/claude-sonnet-4-5/}).click()
    await expect(row.filter({hasText:'vendor/new-model'})).not.toContainText('Default')
    await expect(row.filter({hasText:'anthropic/claude-sonnet-4-5'})).toContainText('Default')
    releaseDefault()
    defaultGate = null
    await expect.poll(() => defaultCalls.length).toBe(2)
    expect(defaultCalls[1]).toEqual({tool:'opencode', model:'anthropic/claude-sonnet-4-5'})
    // Removing the default's star hands the model back to the agent.
    await page.getByRole('button', {name:'Remove anthropic/claude-sonnet-4-5 for OpenCode'}).click()
    await expect(page.getByRole('button', {name:'OpenCode model: the agent decides'})).toBeVisible()
    await page.getByLabel('Agent for the model to star').selectOption('opencode')
    await page.getByRole('button', {name:'Star a model for OpenCode'}).click()
    await page.getByRole('listbox', {name:'Star a model for OpenCode'}).getByRole('option', {name:/^anthropic\/claude-sonnet-4-5/}).click()
    await expect(row.filter({hasText:'anthropic/claude-sonnet-4-5'})).toBeVisible()

    staleOrder = true
    await page.getByRole('button', {name:'Move vendor/new-model down for OpenCode'}).click()
    await expect(page.getByRole('alert')).toHaveText('Your starred models changed elsewhere. They have been read again; try once more.')
    await expect(page.getByRole('heading', {name:'Agents', level:2})).toBeVisible()
    await expect(page).toHaveURL(`${base}/account/agents`)
    await expect(page.getByText('vendor/new-model', {exact:true})).toBeVisible()
    await page.getByRole('button', {name:'Move vendor/new-model down for OpenCode'}).click()
    await expect.poll(() => orderCalls.length).toBe(2)
    expect(orderCalls[1].items.filter(item => item.tool === 'opencode').map(item => item.model)).toEqual(['anthropic/claude-sonnet-4-5', 'vendor/new-model'])
    expect(errors).toEqual([])
    expect(unmocked).toEqual([])
    await context.close()
  }

  // A viewer reads the defaults and favourites, but every mutation is disabled.
  if (run('viewer read only')) {
    const {context, page, errors} = await open({user:viewer})
    await expect(page.getByText('Viewer accounts can read these settings but can\'t change them.')).toBeVisible()
    await expect(page.getByLabel('Agent to open on', {exact:true})).toBeDisabled()
    await expect(page.getByRole('button', {name:/^Claude Code model:/})).toBeDisabled()
    await expect(page.getByLabel('Claude Code effort')).toBeDisabled()
    await expect(page.getByLabel('Cline billing source', {exact:true})).toBeDisabled()
    await expect(page.getByRole('button', {name:'Star a model for Claude Code'})).toBeDisabled()
    await expect(page.getByRole('button', {name:'Remove sonnet for Claude Code'})).toBeDisabled()
    await expect(page.getByRole('button', {name:'Move sonnet down for Claude Code'})).toHaveCount(0)
    expect(patches).toEqual([])
    expect(addCalls).toEqual([])
    expect(deleteCalls).toEqual([])
    expect(errors).toEqual([])
    await context.close()
  }

  // On a phone the section keeps the page width, its fields are 16 px and its targets 44 px; the picker is the sheet.
  if (run('phone fit')) {
    const {context, page, errors, unmocked} = await open({viewport:{width:390, height:844}, touch:true})
    const fit = await page.evaluate(() => {
      const fields = [...document.querySelectorAll('main input:not([type=checkbox]), main select, main textarea')]
        .filter(el => { const r = el.getBoundingClientRect(); return r.width > 2 && r.height > 2 })
        .map(el => ({label:el.getAttribute('aria-label') || el.id, size:parseFloat(getComputedStyle(el).fontSize)}))
      const targets = [...document.querySelectorAll('main select, main input:not([type=checkbox]), main button')]
        .filter(el => { const r = el.getBoundingClientRect(); return r.width > 2 && r.height > 2 })
        .map(el => ({label:(el.getAttribute('aria-label') || el.textContent || el.id).trim().slice(0, 40), height:el.getBoundingClientRect().height}))
      return {scrollWidth:document.documentElement.scrollWidth, innerWidth, scale:visualViewport?.scale ?? 1, fields, targets}
    })
    expect(fit.scrollWidth).toBeLessThanOrEqual(fit.innerWidth)
    expect(fit.scale).toBe(1)
    for (const field of fit.fields) expect(field.size, `${field.label} field size`).toBeGreaterThanOrEqual(16)
    for (const target of fit.targets) expect(target.height, `${target.label} target height`).toBeGreaterThanOrEqual(44)
    await page.getByRole('button', {name:/^Claude Code model:/}).click()
    const sheet = page.getByRole('dialog', {name:'Claude Code model'})
    await expect(sheet).toBeVisible()
    await expect(sheet.getByRole('searchbox', {name:'Filter models'})).toBeVisible()
    expect(await sheet.getByRole('searchbox', {name:'Filter models'}).evaluate(el => parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(16)
    await sheet.getByRole('button', {name:'Close'}).click()
    expect(errors).toEqual([])
    expect(unmocked).toEqual([])
    await context.close()
  }

  console.log('Account Agents: each agent\'s default, how sessions open, the older default, starred models, stale order, viewer and phone fit pass.')
} finally {
  await browser.close()
}

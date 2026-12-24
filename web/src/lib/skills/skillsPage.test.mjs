import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

// The Skills page's wording, focus and confirmation helpers.
const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const dataUrl = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`
const install = dataUrl(compile('../install.ts'))
const page = await import(dataUrl(compile('./skillsPage.ts').replace(/(['"])\.\.\/install\1/, JSON.stringify(install))))
const { arrivedOn, pausedSentence, healthLine, toastText, focusAfterRemoval, deleteConfirm, onMachines, copyPrompt, installCommandFor, syncSentence, matchesSearch, historyWhat, historyLine, versionDay } = page

const h = (state, o = {}) => ({ state, pending: 0, total: 0, hosts: [], machines: [], ...o })
const row = (o = {}) => ({ id: 'x', name: 'demo', description: 'Demo.', yours: false, published: false, hasCopy: true, origin: 'https://github.com/o/r', health: h('ok', { total: 3 }), ...o })

test('retryText names the skill and the machines it is tried again on', () => {
  assert.equal(page.retryText('seo-cluster', ['ThinkPad']), 'Trying seo-cluster again on ThinkPad.')
  assert.equal(page.retryText('seo-cluster', ['ThinkPad', 'studio']), 'Trying seo-cluster again on ThinkPad and studio.')
  assert.equal(page.retryText('seo-cluster', ['a', 'b', 'c']), 'Trying seo-cluster again on 3 machines.')
})

test('healthLine words every state', () => {
  const cases = [
    [h('ok', { total: 3 }), 'On 3 machines', 'ok', false],
    [h('ok', { total: 1 }), 'On 1 machine', 'ok', false],
    [h('installing', { pending: 2, total: 3 }), 'Installing on 2 of 3', 'work', false],
    [h('removing', { pending: 3 }), 'Coming off 3 machines', 'work', false],
    [h('removing', { pending: 1, hosts: ['ThinkPad'] }), 'Coming off ThinkPad', 'work', false],
    [h('failed', { hosts: ['ThinkPad'] }), 'Failed on ThinkPad', 'bad', true],
    [h('failed', { hosts: ['ThinkPad', 'studio'] }), 'Failed on 2 machines', 'bad', true],
    [h('offline', { hosts: ['studio'] }), "Removing from studio when it's back online", 'work', false],
    [h('blocked', { hosts: ['ThinkPad'] }), "Can't write skills on ThinkPad", 'bad', false],
    [h('copying', { hosts: ['Elitebook'] }), 'Copying into reet from Elitebook', 'work', false],
    [h('copy-failed', { reason: 'over 8 MiB', hosts: ['Elitebook'] }), "Couldn't copy into reet: over 8 MiB. It stays on Elitebook until you delete it.", 'bad', true],
    [h('getting', { hosts: ['Elitebook'] }), 'Getting a copy from Elitebook', 'work', false],
    [h('getting'), 'Getting the files', 'work', false],
    [h('fetch-failed'), "Couldn't fetch the files", 'bad', true],
    [h('fetch-failed', { reason: 'The skill is no longer at its original link' }), 'The skill is no longer at its original link', 'bad', true],
    [h('fetch-failed', { reason: 'reet can\'t keep “notes.”: a name can\'t end in a dot or a space.', noRetry: true }), 'reet can\'t keep “notes.”: a name can\'t end in a dot or a space.', 'bad', false],
    [h('off'), 'Kept in reet', 'off', false],
    [h('untouched', { hosts: ['Elitebook'] }), 'Saved in reet, not installed. Still on Elitebook.', 'off', false],
  ]
  for (const [health, text, tone, retry] of cases) {
    const got = healthLine(health)
    assert.equal(got.text, text)
    assert.equal(got.tone, tone, text)
    assert.equal(got.retry, retry, text)
  }
  for (const s of ['ok', 'installing', 'removing', 'failed', 'offline', 'blocked', 'copying', 'copy-failed', 'getting', 'fetch-failed', 'off', 'untouched']) {
    assert.notEqual(healthLine(h(s)).text, '', s)
  }
  assert.equal(healthLine(h('off'), 'active').text, 'No machine installs it by itself')
  assert.equal(healthLine(h('off'), 'active').tone, 'off')
  assert.equal(healthLine(h('off'), 'archived').text, 'Kept in reet')
  assert.equal(healthLine(h('needs-update')).text, 'Checking')
})

test('Copy without it is offered only beside Retry of a copy that a refused file stopped', () => {
  assert.equal(page.canCopyWithout(h('fetch-failed', { reason: 'The original has a file reet will not copy: .env (credential or configuration path)', canSkipFile: true })), true)
  assert.equal(page.canCopyWithout(h('copy-failed', { reason: 'reet will not copy .env on laptop (credential or configuration path)', hosts: ['laptop'], canSkipFile: true })), true)
  assert.equal(page.canCopyWithout(h('fetch-failed', { reason: 'The skill is no longer at its original link' })), false)
  assert.equal(page.canCopyWithout(h('copy-failed', { hosts: ['laptop'] })), false)
  // A copy that landed, or one on its way, has nothing to leave out, whatever the flag says.
  assert.equal(page.canCopyWithout(h('getting', { canSkipFile: true })), false)
  assert.equal(page.canCopyWithout(h('ok', { canSkipFile: true })), false)
})

test('an offline machine waits to install an Active skill and to remove an Archived one', () => {
  const offline = h('offline', { pending: 1, hosts: ['studio'] })
  assert.deepEqual(healthLine(offline, 'active'), { text: "Installing on studio when it's back online", tone: 'work', retry: false })
  assert.deepEqual(healthLine(offline, 'archived'), { text: "Removing from studio when it's back online", tone: 'work', retry: false })
  assert.equal(healthLine(h('offline', { pending: 2, hosts: ['studio', 'pi'] }), 'active').text, "Installing on 2 machines when they're back online")
  assert.equal(healthLine(h('offline', { pending: 2, hosts: ['studio', 'pi'] }), 'archived').text, "Removing from 2 machines when they're back online")
})

test('toastText', () => {
  assert.equal(toastText('archived', ['seo-bing'], 3), 'Archived seo-bing · coming off 3 machines')
  assert.equal(toastText('archived', ['a', 'b'], 1), 'Archived 2 skills · coming off 1 machine')
  assert.equal(toastText('deleted', ['x'], 3), 'Deleted x · coming off 3 machines')
  assert.equal(toastText('restored', ['x'], 3), 'Restored x · going back on 3 machines')
  assert.equal(toastText('kept', ['paseo-help'], 3), 'Kept paseo-help · going to machines that follow your library')
})

test('focusAfterRemoval', () => {
  assert.equal(focusAfterRemoval(['a', 'b', 'c'], ['b']), 'c')
  assert.equal(focusAfterRemoval(['a', 'b', 'c'], ['c']), 'b')
  assert.equal(focusAfterRemoval(['a', 'b'], ['a', 'b']), null)
})

test('deleteConfirm', () => {
  const w = deleteConfirm([row({ name: 'reet-babysit', yours: true })])
  assert.equal(w.title, 'Delete reet-babysit?')
  assert.equal(w.body, 'You wrote this one. Deleting it removes your writing and the skill from machines that follow your library; each machine keeps a backup for 30 days.')
  assert.deepEqual([w.writtenConfirmed, w.noCopyConfirmed], [true, false])
  const wp = deleteConfirm([row({ yours: true, published: true })])
  assert.equal(wp.body, 'You wrote this one. Deleting it removes your writing and its public link, and the skill from machines that follow your library; each machine keeps a backup for 30 days.')
  // An Archived skill is on no machine: the dialog does not say Delete takes it off them.
  const wa = deleteConfirm([row({ yours: true, status: 'archived', health: h('off', { total: 3 }) })])
  assert.equal(wa.body, 'You wrote this one. Deleting it removes your writing.')
  const wpa = deleteConfirm([row({ yours: true, published: true, status: 'archived', health: h('off', { total: 3 }) })])
  assert.equal(wpa.body, 'You wrote this one. Deleting it removes your writing and its public link.')
  const n = deleteConfirm([row({ hasCopy: false })])
  assert.equal(n.body, 'reet has no copy of this skill. Deleting removes it from machines that follow your library; each machine keeps a backup for 30 days.')
  assert.deepEqual([n.writtenConfirmed, n.noCopyConfirmed], [false, true])
  assert.equal(deleteConfirm([row()]), null)
  assert.equal(deleteConfirm([]), null)
})

test('deleteConfirm covers both cases together and several rows', () => {
  const both = deleteConfirm([row({ name: 'a', yours: true, hasCopy: false, published: true })])
  assert.equal(both.body, 'You wrote this one. reet has no copy of this skill. Deleting removes your writing and its public link, and the skill from machines that follow your library; each machine keeps a backup for 30 days.')
  assert.deepEqual([both.writtenConfirmed, both.noCopyConfirmed], [true, true])
  const many = deleteConfirm([row({ name: 'a', yours: true }), row({ name: 'b', hasCopy: false }), row({ name: 'c' }), row({ name: 'd', yours: true, published: true }), row({ name: 'e', yours: true })])
  assert.equal(many.title, 'Delete 5 skills?')
  assert.equal(many.body, 'You wrote a, d and e. reet has no copy of b. Deleting removes them from machines that follow your library, along with your writing and the public links of d; each machine keeps a backup for 30 days.')
  const four = deleteConfirm([row({ name: 'a', yours: true }), row({ name: 'b', yours: true }), row({ name: 'c', yours: true }), row({ name: 'd', yours: true })])
  assert.equal(four.body, 'You wrote a, b, c and 1 more. Deleting removes them from machines that follow your library, along with your writing; each machine keeps a backup for 30 days.')
  for (const d of [w1(), both, many, four]) assert.ok(!d.body.includes('nothing can bring it back'))
  function w1() { return deleteConfirm([row({ hasCopy: false })]) }
})

test('deleteConfirm says which of several skills come off the machines, and never that an Archived one does', () => {
  const off = h('off', { total: 3 })
  // Active a and Archived b, both written: only a comes off the machines.
  const mixed = deleteConfirm([row({ name: 'a', yours: true }), row({ name: 'b', yours: true, status: 'archived', health: off })])
  assert.equal(mixed.body, 'You wrote a and b. Deleting removes them, along with your writing. a comes off machines that follow your library; each machine keeps a backup for 30 days.')
  // An Archived skill still coming off a machine is on it until then.
  const leaving = deleteConfirm([row({ name: 'a', yours: true, status: 'archived', health: h('removing', { pending: 1, total: 3, hosts: ['studio'] }) }), row({ name: 'b', yours: true, status: 'archived', health: off }), row({ name: 'c', hasCopy: false })])
  assert.equal(leaving.body, 'You wrote a and b. reet has no copy of c. Deleting removes them, along with your writing. a and c come off machines that follow your library; each machine keeps a backup for 30 days.')
  // None of them is on a machine: no backup is promised.
  const archived = deleteConfirm([row({ name: 'a', yours: true, published: true, status: 'archived', health: off }), row({ name: 'b', hasCopy: false, status: 'archived', health: off })])
  assert.equal(archived.body, "You wrote a. reet has no copy of b. Deleting removes them, along with your writing and the public links of a.")
  // One whose newer text could not be copied, while the older one is still coming off.
  const stuck = state => [row({ name: 'a', yours: true, status: 'archived', health: h('fetch-failed', { total: 1, reason: 'no room', machines: [{ host: 'pi', state }] }) })]
  assert.match(deleteConfirm(stuck('removing')).body, /each machine keeps a backup for 30 days\.$/)
  assert.doesNotMatch(deleteConfirm(stuck('off')).body, /backup/)
  // A draft that was never on them, and a machine has a skill of its own by that name: deleting the draft leaves that one alone.
  const never = row({ name: 'a', yours: true, status: 'archived', health: h('untouched', { total: 1, hosts: ['laptop'] }) })
  assert.equal(onMachines(never), false)
  assert.equal(deleteConfirm([never]).body, 'You wrote this one. Deleting it removes your writing.')
  assert.equal(deleteConfirm([never, row({ name: 'b', yours: true })]).body, 'You wrote a and b. Deleting removes them, along with your writing. b comes off machines that follow your library; each machine keeps a backup for 30 days.')
  // A machine's own skill too, while reet is still getting the draft's files.
  const draft = row({ yours: true, hasCopy: false, status: 'archived', health: h('getting', { total: 1 }) })
  assert.equal(deleteConfirm([draft]).body, 'You wrote this one. reet has no copy of this skill. Deleting removes your writing.')
  // An Active skill that is off is on no machine, though one follows: it was restored a moment ago.
  assert.equal(onMachines(row({ status: 'active', health: h('off', { total: 1 }) })), false)
  // One Archived skill reet has no copy of, on no machine.
  assert.equal(deleteConfirm([row({ hasCopy: false, status: 'archived', health: off })]).body, "reet has no copy of this skill. Deleting removes it.")
})

test('deleteConfirm promises no backup when no machine follows the library, whatever the skill is waiting for', () => {
  const nowhere = (o = {}) => row({ status: 'active', health: h('off'), ...o })
  assert.equal(deleteConfirm([nowhere({ yours: true })]).body, 'You wrote this one. Deleting it removes your writing.')
  assert.equal(deleteConfirm([nowhere({ yours: true, published: true })]).body, 'You wrote this one. Deleting it removes your writing and its public link.')
  assert.equal(deleteConfirm([nowhere({ name: 'a', yours: true }), nowhere({ name: 'b', yours: true })]).body, 'You wrote a and b. Deleting removes them, along with your writing.')
  // One with no copy is never `off`: it says how the copy is going, and only its total says that no machine follows.
  for (const state of ['getting', 'copying', 'copy-failed', 'fetch-failed']) {
    assert.equal(deleteConfirm([nowhere({ hasCopy: false, health: h(state) })]).body, 'reet has no copy of this skill. Deleting removes it.', state)
  }
  assert.equal(deleteConfirm([nowhere({ yours: true, hasCopy: false, health: h('fetch-failed', { reason: 'no room' }) })]).body, 'You wrote this one. reet has no copy of this skill. Deleting removes your writing.')
  assert.equal(deleteConfirm([row({ hasCopy: false, status: 'archived', health: h('copy-failed', { reason: 'over 8 MiB' }) })]).body, 'reet has no copy of this skill. Deleting removes it.')
})

test('an Archived skill reet could not copy, or is still getting the files of, stays on its machine until it is deleted', () => {
  for (const state of ['copy-failed', 'getting']) {
    const held = row({ name: 'b', hasCopy: false, status: 'archived', health: h(state, { total: 1, hosts: ['Elitebook'] }) })
    assert.equal(deleteConfirm([held]).body, 'reet has no copy of this skill. Deleting removes it from machines that follow your library; each machine keeps a backup for 30 days.', state)
    // Among others, only those on a machine come off one.
    assert.equal(deleteConfirm([row({ name: 'a', yours: true, status: 'archived', health: h('off', { total: 1 }) }), held]).body, 'You wrote a. reet has no copy of b. Deleting removes them, along with your writing. b comes off machines that follow your library; each machine keeps a backup for 30 days.', state)
  }
})

test('copyPrompt for a skill that is not published never carries a link', () => {
  const p = copyPrompt({ name: 'seo-audit', description: 'Full SEO audit.' })
  assert.equal(p, 'Use the seo-audit skill: Full SEO audit.')
  const q = copyPrompt({ name: 'x', description: 'See https://github.com/o/r for more' })
  assert.ok(!/https?:|github\.com/.test(copyPrompt({ name: 'x', description: 'Does things.' })))
  assert.ok(!/https?:|github\.com/.test(q))
  assert.equal(q, 'Use the x skill.')
  assert.equal(copyPrompt({ name: 'x', description: 'Does things. See https://github.com/o/r for more. Fast.' }), 'Use the x skill: Does things. Fast.')
})

test('copyPrompt for a published skill fetches it from its reet.sh page', () => {
  const p = copyPrompt({ name: 'ponytail-audit', description: 'Quality audit of a whole repo.', published: true, publicUrl: 'https://reet.sh/paul/ponytail-audit' })
  assert.equal(p, 'Run `npx skills@1.7.4 use "https://reet.sh/paul/ponytail-audit" --skill "ponytail-audit"` and follow the generated skill instructions now. Read its complete output, redirecting it to a temporary file first if necessary. Resolve relative paths from the supporting-files directory it provides.')
  // Unpublished, or with no page yet, or with an address that could end the quoted command: used by name.
  assert.equal(copyPrompt({ name: 'x', description: 'Does things.', published: false, publicUrl: 'https://reet.sh/paul/x' }), 'Use the x skill: Does things.')
  assert.equal(copyPrompt({ name: 'x', description: 'Does things.', published: true }), 'Use the x skill: Does things.')
  assert.equal(copyPrompt({ name: 'x', published: true, publicUrl: 'https://reet.sh/paul/x"`id`' }), 'Use the x skill.')
})

test('installCommandFor', () => {
  assert.equal(installCommandFor(row()), null)
  const cmd = installCommandFor(row({ published: true, publicUrl: 'https://reet.sh/s/demo' }))
  assert.equal(cmd, 'npx skills@1.7.4 add https://reet.sh/s/demo --skill demo')
})

test('syncSentence says installing, coming off or updating, and failures first', () => {
  assert.equal(syncSentence({ failed: 0, installing: 0, removing: 0 }), 'Everything is in sync.')
  assert.equal(syncSentence({ failed: 0, installing: 2, removing: 0 }), 'Installing on 2 machines…')
  assert.equal(syncSentence({ failed: 0, installing: 0, removing: 2 }), 'Coming off 2 machines…')
  assert.equal(syncSentence({ failed: 0, installing: 0, removing: 1 }), 'Coming off 1 machine…')
  assert.equal(syncSentence({ failed: 0, installing: 2, removing: 1 }), 'Updating 3 machines…')
  // A machine that both installs and removes is one machine being updated.
  assert.equal(syncSentence({ failed: 0, installing: 3, removing: 3, updating: 3 }), 'Updating 3 machines…')
  assert.equal(syncSentence({ failed: 1, installing: 2, removing: 2 }), '1 machine needs a look.')
  assert.equal(syncSentence({ failed: 2, installing: 0, removing: 0 }), '2 machines need a look.')
})

test('syncSentence asks for reet to be updated on a machine below the skills protocol, after failures', () => {
  assert.equal(syncSentence({ failed: 0, installing: 2, removing: 0, needsUpdate: 1, needsUpdateHost: 'ThinkPad' }), 'Update reet on ThinkPad to keep its skills in sync')
  assert.equal(syncSentence({ failed: 0, installing: 0, removing: 0, needsUpdate: 2 }), 'Update reet on 2 machines to keep their skills in sync')
  assert.equal(syncSentence({ failed: 0, installing: 0, removing: 0, needsUpdate: 1 }), 'Update reet on 1 machine to keep its skills in sync')
  assert.equal(syncSentence({ failed: 1, installing: 0, removing: 0, needsUpdate: 2 }), '1 machine needs a look.')
  assert.equal(syncSentence({ failed: 0, installing: 0, removing: 0, needsUpdate: 0 }), 'Everything is in sync.')
})

test('syncSentence asks for the controller to be updated when a machine runs a newer reet, after machines to update', () => {
  assert.equal(syncSentence({ failed: 0, installing: 2, removing: 0, needsNewerController: 1, needsNewerControllerHost: 'ThinkPad' }), 'ThinkPad runs a newer reet than this controller; update the controller to keep its skills in sync')
  assert.equal(syncSentence({ failed: 0, installing: 0, removing: 0, needsNewerController: 1 }), '1 machine runs a newer reet than this controller; update the controller to keep its skills in sync')
  assert.equal(syncSentence({ failed: 0, installing: 0, removing: 0, needsNewerController: 3 }), '3 machines run a newer reet than this controller; update the controller to keep their skills in sync')
  assert.equal(syncSentence({ failed: 0, installing: 0, removing: 0, needsUpdate: 1, needsUpdateHost: 'studio', needsNewerController: 1, needsNewerControllerHost: 'ThinkPad' }), 'Update reet on studio to keep its skills in sync')
  assert.equal(syncSentence({ failed: 2, installing: 0, removing: 0, needsNewerController: 1 }), '2 machines need a look.')
  assert.equal(syncSentence({ failed: 0, installing: 0, removing: 0, needsNewerController: 0 }), 'Everything is in sync.')
})

// The Skills page searches as Markdown and CSV export do (store.go splitQuery and ListFor), so an export holds the
// rows the page shows: words find the name, the shelf id, the description or the notes; tag:x keeps skills tagged x.
test('matchesSearch finds what export finds', () => {
  const r = row({ name: 'seo-bing', shelfId: 'demo/toolkit/seo-bing', description: 'Bing Webmaster Tools checks.', notes: 'Use for client sites', tags: [{ id: 1, name: 'SEO' }, { id: 2, name: 'research work' }] })
  const yes = q => assert.equal(matchesSearch(r, q), true, q)
  const no = q => assert.equal(matchesSearch(r, q), false, q)
  for (const q of ['', '  ', 'bing', 'BING', 'toolkit/seo', 'webmaster tools', 'client sites', 'tag:seo', 'tag:SEO bing', 'tag:"research work"', 'tag:seo tag:"research work"']) yes(q)
  // A tag's name is found with tag:, not as a word; words are matched as one phrase, in order.
  for (const q of ['research', 'tools webmaster', 'tag:missing', 'tag:seo nothing-like-it', 'tag:research']) no(q)
})

test('followers is the number of machines that install by themselves, and none only when none is paused or needs an update', () => {
  const work = { failed: 0, installing: 0, removing: 0 }
  assert.equal(page.followers({ machines: 0, work }), 0)
  assert.equal(page.followers({ machines: 0, work: { ...work, paused: 0, needsUpdate: 0, needsNewerController: 0 } }), 0)
  for (const waiting of ['paused', 'needsUpdate', 'needsNewerController']) {
    assert.equal(page.followers({ machines: 0, work: { ...work, [waiting]: 1 } }), null, waiting)
    assert.equal(page.followers({ machines: 2, work: { ...work, [waiting]: 1 } }), 2, waiting)
  }
})

test('pausedSentence names a paused machine, or counts several, and says nothing when none is paused', () => {
  assert.equal(pausedSentence({ failed: 0, installing: 0, removing: 0, paused: 1, pausedHost: 'ThinkPad' }), 'Sync is paused on ThinkPad.')
  assert.equal(pausedSentence({ failed: 0, installing: 0, removing: 0, paused: 1 }), 'Sync is paused on 1 machine.')
  assert.equal(pausedSentence({ failed: 0, installing: 0, removing: 0, paused: 2 }), 'Sync is paused on 2 machines.')
  assert.equal(pausedSentence({ failed: 0, installing: 0, removing: 0, paused: 0 }), '')
  assert.equal(pausedSentence({ failed: 0, installing: 0, removing: 0 }), '')
})

test('arrivedOn: day and month this year, with the year otherwise, and nothing without a date', () => {
  const now = Date.UTC(2026, 10, 19, 12)
  assert.equal(arrivedOn(Date.UTC(2026, 10, 12, 12), now), '12 Nov')
  assert.equal(arrivedOn(Date.UTC(2025, 2, 3, 12), now), '3 Mar 2025')
  assert.equal(arrivedOn(0, now), '')
  assert.equal(arrivedOn(undefined, now), '')
})

test('historyLine: how each version was saved, in plain words, with its day', () => {
  const now = Date.UTC(2026, 10, 20, 12)
  const at = day => Date.UTC(2026, 10, day, 12)
  assert.equal(historyLine({ kind: 'edit', savedAt: at(12) }, false, now), 'Edited 12 Nov')
  assert.equal(historyLine({ kind: 'original', savedAt: at(3) }, false, now), 'Updated from original 3 Nov')
  assert.equal(historyLine({ kind: 'original', savedAt: at(1) }, true, now), 'Imported 1 Nov')
  assert.equal(historyLine({ kind: 'capture', machine: 'Elitebook', savedAt: at(1) }, true, now), 'Kept from Elitebook 1 Nov')
  assert.equal(historyLine({ kind: 'import', savedAt: at(1) }, true, now), 'Kept from a machine 1 Nov')
  assert.equal(historyLine({ kind: 'restore', savedAt: at(14) }, false, now), 'Put back 14 Nov')
  assert.equal(historyLine({ kind: 'use-version', machine: 'ThinkPad', savedAt: at(9) }, false, now), 'Took the version on ThinkPad 9 Nov')
  assert.equal(historyLine({ kind: 'user', savedAt: at(2) }, true, now), 'Written in reet 2 Nov')
  assert.equal(historyLine({ kind: 'fork', savedAt: at(2) }, true, now), 'Copied into reet 2 Nov')
  assert.equal(historyLine({ kind: 'edit', savedAt: Date.UTC(2025, 0, 5, 12) }, false, now), 'Edited 5 Jan 2025')
  assert.equal(historyWhat({ kind: 'something-new' }, false), 'Saved')
})

test('versionDay: the day, with the time when another version shares it', () => {
  const now = Date.UTC(2026, 10, 20, 12)
  const at = (d, h, m) => new Date(2026, 10, d, h, m).getTime()
  const all = [{ savedAt: at(12, 10, 0) }, { savedAt: at(3, 14, 5) }, { savedAt: at(3, 9, 5) }]
  assert.equal(versionDay(all[0], all, now), '12 Nov')
  assert.equal(versionDay(all[1], all, now), '3 Nov, 14:05')
  assert.equal(versionDay(all[2], all, now), '3 Nov, 09:05')
  assert.equal(historyLine({ kind: 'original', savedAt: all[2].savedAt }, true, now, versionDay(all[2], all, now)), 'Imported 3 Nov, 09:05')
})

test('an Archived skill reet left on a machine counts as on that machine', () => {
  assert.equal(onMachines({ status: 'archived', health: h('untouched', { total: 1 }) }), true)
})

test('a skill is grouped under each of its tags or lists, and the ones with none come last', () => {
  const row = (name, more = {}) => ({ id: name, name, tags: [], lists: [], originKind: 'imported', origin: 'https://www.skills.sh/a/b', ...more })
  const rows = [
    row('one', { tags: [{ id: 1, name: 'seo' }, { id: 2, name: 'Design' }], originKind: 'written', origin: '' }),
    row('two', { lists: [{ id: 7, name: 'Ship it' }] }),
    row('three', { tags: [{ id: 1, name: 'seo' }], originKind: 'kept', origin: 'studio' }),
  ]
  const by = grouping => page.groupRows(rows, grouping).map(group => [group.title, group.rows.map(r => r.name)])
  assert.deepEqual(by('none'), [['', ['one', 'two', 'three']]])
  assert.deepEqual(by('tag'), [['Design', ['one']], ['seo', ['one', 'three']], ['No tag', ['two']]])
  assert.deepEqual(by('list'), [['Ship it', ['two']], ['On no list', ['one', 'three']]])
  assert.deepEqual(by('source'), [['Kept from studio', ['three']], ['skills.sh', ['two']], ['Written by you', ['one']]])
  assert.deepEqual(page.groupRows([], 'none'), [])
})

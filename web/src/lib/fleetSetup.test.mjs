import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const { outputText } = ts.transpileModule(readFileSync(new URL('./fleetSetup.ts', import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
})
const f = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

test('items are named and sized in plain words', () => {
  assert.equal(f.setupItemName({ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md' }), 'Claude Code instructions (CLAUDE.md)')
  assert.equal(f.setupItemName({ agent: 'codex', kind: 'settings', name: 'config.toml' }), 'Codex settings (config.toml)')
  assert.equal(f.setupItemName({ agent: 'zed', kind: 'settings', name: 'a.json' }), 'zed settings (a.json)')
  assert.equal(f.sizeLabel(1), '1 byte')
  assert.equal(f.sizeLabel(812), '812 bytes')
  assert.equal(f.sizeLabel(1536), '1.5 KB')
  assert.equal(f.sizeLabel(48 * 1024), '48 KB')
})

test('a file line says what happens to it', () => {
  const settings = { agent: 'claude', kind: 'settings', name: 'settings.json' }
  assert.equal(f.fleetFileLine({ ...settings, state: 'create', fields: ['permissions', 'outputStyle'] }), 'Creates Claude Code settings.json with permissions and outputStyle.')
  assert.equal(f.fleetFileLine({ ...settings, state: 'merge', fields: ['permissions'] }), 'Changes permissions in Claude Code settings.json.')
  assert.equal(f.fleetFileLine({ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', state: 'merge' }), 'Replaces the text of Claude Code CLAUDE.md.')
  assert.equal(f.fleetFileLine({ agent: 'claude', kind: 'instructions', name: 'CLAUDE.md', state: 'create' }), 'Creates Claude Code CLAUDE.md.')
  assert.equal(f.fleetFileLine({ ...settings, state: 'unchanged' }), 'Claude Code settings.json is already the same.')
  assert.match(f.fleetFileLine({ ...settings, state: 'blocked', reason: 'destination_symlink' }), /left alone: the file there is a symbolic link\./)
  assert.match(f.fleetFileLine({ ...settings, state: 'blocked', reason: 'no_location' }), /no place for it/)
  assert.match(f.fleetFileLine({ ...settings, state: 'blocked', reason: 'something_new' }), /will not touch it/)
})

test('widening names the fields, and counts of changed lines read plainly', () => {
  const files = [{ agent: 'claude', widens: ['permissions'] }, { agent: 'codex', widens: ['approval_policy', 'sandbox_mode'] }, { agent: 'claude' }, { agent: 'claude', widens: ['permissions'] }]
  assert.deepEqual(f.widenedFields(files), ['Claude Code permissions', 'Codex approval_policy', 'Codex sandbox_mode'])
  assert.equal(f.widenWarning('Laptop', files), 'This copy lets agents do more without asking on Laptop: Claude Code permissions, Codex approval_policy and Codex sandbox_mode.')
  assert.equal(f.widenWarning('Laptop', [{ agent: 'claude', widens: ['permissions'] }]), 'This copy lets agents do more without asking on Laptop: Claude Code permissions.')
  assert.equal(f.widenWarning('Laptop', []), 'This copy lets agents do more without asking on Laptop.')
  assert.deepEqual(f.widenedFields([{ agent: 'claude' }]), [])
  assert.equal(f.diffCounts({ added: ['a', 'b'], removed: ['c'] }), '2 added, 1 removed')
  assert.equal(f.diffCounts({ added: ['a'] }), '1 added')
  assert.equal(f.diffCounts({}), '')
  assert.equal(f.credentialNote({ holdsCredential: true }), 'This file on that machine looks like it holds a credential, so its lines are not shown.')
  assert.equal(f.credentialNote({}), '')
  assert.deepEqual(f.changingFiles([{ state: 'create' }, { state: 'merge' }, { state: 'unchanged' }, { state: 'blocked' }]).length, 2)
})

test('every exclusion has a plain reason, and an unknown one keeps the controller\'s own', () => {
  for (const code of ['same_machine', 'not_enrolled', 'unsupported', 'platform', 'terminal_off', 'locked', 'not_allowed', 'offline', 'busy', 'plan_failed', 'unchanged']) {
    assert.ok(f.machineExcluded({ code, reason: 'controller sentence' }).length > 10, code)
    assert.notEqual(f.machineExcluded({ code, reason: 'controller sentence' }), 'controller sentence', code)
  }
  assert.match(f.machineExcluded({ code: 'not_allowed' }), /allow-apply/)
  assert.equal(f.machineExcluded({ code: 'brand_new', reason: 'A new sentence.' }), 'A new sentence.')
  assert.equal(f.machineStateLabel({ state: 'ready' }), 'Ready')
  assert.equal(f.machineStateLabel({ state: 'unchanged' }), 'Already the same')
  assert.equal(f.machineStateLabel({ state: 'excluded' }), 'Left out')
  assert.deepEqual(f.readyMachines([{ state: 'ready', n: 1 }, { state: 'excluded' }, { state: 'unchanged' }, { state: 'ready', n: 2 }]).map(m => m.n), [1, 2])
})

test('the typed word is needed only when a chosen machine widens, and the request carries it only then', () => {
  assert.equal(f.anyWidens([{ widens: false }, { widens: false }]), false)
  assert.equal(f.anyWidens([{ widens: false }, { widens: true }]), true)
  assert.equal(f.anyWidens([]), false)
  assert.equal(f.confirmed('', false), true)
  assert.equal(f.confirmed('', true), false)
  assert.equal(f.confirmed('cop', true), false)
  assert.equal(f.confirmed('copy', true), true)
  assert.equal(f.confirmed('  Copy ', true), true)
  assert.equal(f.confirmed('COPY', true), true)
  assert.equal(f.confirmed('copy it', true), false)
  // The word is trimmed and lowercased before it is sent, and exactly `copy`; nothing is sent when none was needed.
  assert.equal(f.confirmToSend('  Copy ', true), 'copy')
  assert.equal(f.confirmToSend('copy', false), undefined)
  assert.equal(f.confirmToSend('', false), undefined)
  assert.equal(f.confirmToSend('nope', true), undefined)
  assert.equal(f.copyButton(1), 'Copy to 1 machine')
  assert.equal(f.copyButton(3), 'Copy to 3 machines')
  assert.equal(f.reviewAgainButton(1), 'Review again with 1 file')
  assert.equal(f.reviewAgainButton(2), 'Review again with 2 files')
  assert.notEqual(f.setupItemId({ agent: 'a', kind: 'b', name: 'c' }), f.setupItemId({ agent: 'a', kind: 'bc', name: '' }))
})

test('members have a label, a note and an undo only when one can be undone', () => {
  assert.equal(f.setupMemberLabel({ state: 'applied' }), 'Copied')
  assert.equal(f.setupMemberLabel({ state: 'applied', undoneAt: 5 }), 'Undone')
  assert.equal(f.setupMemberLabel({ state: 'running' }), 'Copying')
  assert.equal(f.setupMemberLabel({ state: 'failed' }), 'Failed')
  assert.equal(f.setupMemberLabel({ state: 'skipped' }), 'Skipped')
  assert.equal(f.setupMemberLabel({ state: 'excluded' }), 'Left out')
  assert.equal(f.setupMemberLabel({ state: 'pending' }), 'Waiting')
  assert.equal(f.setupMemberCanUndo({ state: 'applied', journal: 'j1' }), true)
  assert.equal(f.setupMemberCanUndo({ state: 'applied', journal: 'j1', undoneAt: 9 }), false)
  assert.equal(f.setupMemberCanUndo({ state: 'applied', journal: '' }), false)
  assert.equal(f.setupMemberCanUndo({ state: 'failed', journal: 'j1' }), false)
  // A skipped machine was never reached; a dropped connection may have applied.
  assert.match(f.setupMemberNote({ state: 'skipped', code: 'offline' }), /nothing was changed/)
  assert.match(f.setupMemberNote({ state: 'failed', code: 'connection_lost' }), /may or may not have finished/)
  // A skipped machine whose answer was lost says where to look, not that nothing changed. An abandoned or expired
  // copy keeps that code for such a machine, so the same line shows.
  for (const code of ['connection_lost', 'timed_out']) {
    assert.match(f.setupMemberNote({ state: 'skipped', code }), /reet setup journals, then reet setup rollback --journal FILE/)
  }
  assert.match(f.setupMemberNote({ state: 'failed', code: 'changed' }), /read the source again/)
  assert.match(f.setupMemberNote({ state: 'failed', code: 'not_allowed' }), /allow-apply/)
  assert.match(f.setupMemberNote({ state: 'failed', code: 'content_expired' }), /read the source again/)
  // An excluded machine says why in the review's words, not the skipped one's.
  assert.equal(f.setupMemberNote({ state: 'excluded', code: 'offline' }), "That machine isn't connected.")
  assert.equal(f.setupMemberNote({ state: 'excluded', code: 'not_reviewed', reason: 'Not in the review.' }), 'Not in the review.')
  assert.equal(f.setupMemberNote({ state: 'applied' }), '')
  for (const code of ['write_failed', 'timed_out', 'apply_unsupported', 'bad_answer', 'apply_failed', 'busy', 'off', 'locked', 'nothing', 'invalid', 'abandoned', 'expired', 'paused_by_restore']) {
    assert.ok(f.setupMemberNote({ state: 'failed', code }).length > 10, code)
  }
})

test('instruction files say Replace, settings say Merge, and the never-copied line is fixed', () => {
  assert.equal(f.fileChip({ kind: 'instructions', state: 'merge' }), 'Replace')
  assert.equal(f.fileChip({ kind: 'settings', state: 'merge' }), 'Merge')
  assert.equal(f.fileChip({ kind: 'instructions', state: 'create' }), 'Create')
  assert.equal(f.fileChip({ kind: 'settings', state: 'unchanged' }), 'Unchanged')
  assert.equal(f.fileChip({ kind: 'settings', state: 'blocked' }), 'Blocked')
  assert.equal(f.NEVER_COPIED, 'MCP servers, model defaults and project files are never copied. A file that looks like it holds a credential is refused.')
})

test('the warning lists only what the plan says, and the typed word names who widens', () => {
  const files = [{ agent: 'claude', name: 'settings.json', widens: ['permissions'], added: ['one line'] }, { agent: 'claude', name: 'CLAUDE.md', added: ['not a widening file'] }]
  assert.deepEqual(f.widenEntries(files), [{ file: 'Claude Code settings.json', fields: ['permissions'], added: ['one line'] }])
  assert.deepEqual(f.widenEntries([{ agent: 'pi', name: 'settings.json' }]), [])
  assert.equal(f.confirmLabel([{ host: 'Laptop', widens: true }, { host: 'Build', widens: false }]), 'Type copy to allow wider permissions on Laptop')
  assert.equal(f.confirmLabel([{ host: 'Laptop', widens: true }, { host: 'Build', widens: true }, { host: 'Mini', widens: true }]), 'Type copy to allow wider permissions on Laptop, Build and Mini')
  assert.equal(f.confirmLabel([{ host: 'Build', widens: false }]), 'Type copy to allow wider permissions')
})

test('the batch reads as one sentence', () => {
  const m = (position, host, state, extra = {}) => ({ position, agentId: `a-${host}`, host, state, widens: false, files: [], ...extra })
  assert.deepEqual(f.setupBatchSummary({ state: 'running', members: [m(0, 'Laptop', 'applied'), m(1, 'Build', 'running'), m(2, 'Mini', 'pending'), m(3, 'Gone', 'excluded')] }),
    { state: 'working', headline: 'Copying to Build…', detail: '1 of 3 done.' })
  const stopped = f.setupBatchSummary({ state: 'stopped', members: [m(0, 'Build', 'failed', { code: 'write_failed' })] })
  assert.equal(stopped.headline, 'Stopped on Build.')
  assert.equal(stopped.detail, 'Retry Build, skip it and carry on, or abandon the copy.')
  assert.equal(f.setupBatchSummary({ state: 'stopped', members: [] }).detail, 'Retry it, skip it and carry on, or abandon the copy.')
  assert.deepEqual(f.setupBatchSummary({ state: 'done', members: [m(0, 'A', 'applied'), m(1, 'B', 'applied'), m(2, 'C', 'skipped')] }),
    { state: 'finished', headline: 'Copied to 2 machines.', detail: 'C was skipped.' })
  assert.equal(f.setupBatchSummary({ state: 'done', members: [m(0, 'A', 'applied', { undoneAt: 1 }), m(1, 'B', 'applied')] }).headline, 'Copied to 1 machine.')
  assert.equal(f.setupBatchSummary({ state: 'done', members: [m(0, 'A', 'applied', { undoneAt: 1 }), m(1, 'B', 'applied')] }).detail, '1 undone.')
  assert.deepEqual(f.setupBatchSummary({ state: 'done', members: [m(0, 'A', 'applied', { undoneAt: 1 }), m(1, 'B', 'applied', { undoneAt: 1 })] }), { state: 'undone', headline: 'Copy undone on 2 machines.', detail: '' })
  assert.equal(f.setupBatchSummary({ state: 'done', members: [m(0, 'A', 'applied', { undoneAt: 1 })] }).headline, 'Copy undone on 1 machine.')
  assert.equal(f.setupBatchSummary({ state: 'done', members: [m(0, 'A', 'applied', { undoneAt: 1 }), m(1, 'B', 'applied')] }).state, 'finished')
  assert.equal(f.setupBatchSummary({ state: 'done', members: [m(0, 'A', 'skipped')] }).headline, 'Nothing was copied.')
  assert.equal(f.setupBatchSummary({ state: 'abandoned', members: [] }).headline, 'The copy was abandoned.')
  assert.equal(f.setupBatchCanAbandon({ state: 'stopped', members: [m(0, 'A', 'failed')] }), true)
  assert.equal(f.setupBatchCanAbandon({ state: 'running', members: [m(0, 'A', 'running')] }), false)
  assert.equal(f.setupBatchCanAbandon({ state: 'done', members: [] }), false)
  assert.equal(f.setupFailedMember({ members: [m(0, 'A', 'applied'), m(1, 'B', 'failed')] }).host, 'B')
})

test('every error code in the reference becomes a plain sentence', () => {
  const codes = ['machine_not_found', 'setup_unsupported', 'setup_platform', 'setup_offline', 'setup_terminal_off', 'setup_locked', 'setup_busy', 'setup_nothing', 'setup_too_large', 'setup_credential', 'setup_read_invalid', 'setup_failed', 'setup_timed_out',
    'setup_request_invalid', 'setup_batch_empty', 'setup_batch_duplicate', 'setup_batch_source_only', 'setup_batch_in_progress', 'setup_read_expired', 'request_id_required', 'setup_confirm_required',
    'setup_batch_not_found', 'setup_batch_member_not_failed', 'setup_batch_finished', 'setup_batch_running', 'software_batch_position_invalid',
    'setup_undo_done', 'setup_undo_unavailable', 'setup_changed', 'setup_no_journal', 'setup_undo_incomplete', 'setup_not_allowed']
  for (const code of codes) {
    const sentence = f.setupErrorMessage({ code, message: 'raw server text' }, 'fallback')
    assert.notEqual(sentence, 'raw server text', code)
    assert.notEqual(sentence, 'fallback', code)
    assert.match(sentence, /^[A-Z].*[.]$/, code)
    assert.doesNotMatch(sentence, /—/, code)
  }
  assert.match(f.setupErrorMessage({ code: 'setup_read_expired' }, ''), /Read the source machine again/)
  assert.match(f.setupErrorMessage({ code: 'setup_changed' }, ''), /Nothing was changed/)
  // An undo whose journal the machine has cleared says how long one is kept.
  assert.match(f.setupErrorMessage({ code: 'setup_no_journal' }, ''), /A machine keeps a copy's undo files for 90 days\.$/)
  // A credential refusal keeps the controller's sentence, which names the file and agent, and never shows text.
  assert.equal(f.setupErrorMessage({ code: 'setup_credential', message: "reet won't copy CLAUDE.md (claude): it looks like it holds a credential. Remove it on that machine and read it again." }, ''), "reet won't copy CLAUDE.md (claude): it looks like it holds a credential. Remove it on that machine and read it again.")
  assert.match(f.setupErrorMessage({ code: 'setup_credential', message: 'odd' }, ''), /credential/)
  assert.equal(f.setupErrorMessage({ message: 'The terminal connection is unavailable.' }, 'x'), 'The terminal connection is unavailable.')
  assert.equal(f.setupErrorMessage(undefined, 'fallback'), 'fallback')
})

test('a saved setup is named, kept and deleted in plain words', () => {
  assert.equal(f.SAVED_KEPT, 'A saved setup stays on the controller, and in its backups, until you delete it.')
  assert.equal(f.savedAsLine('work', 'Laptop'), 'Saved as work. You can copy it later without Laptop being online.')
  assert.equal(f.savedSourceHint('Laptop'), 'Uses the copy saved on the controller. Laptop does not need to be online.')
  assert.equal(f.deleteSavedQuestion('work'), 'Delete the saved setup work? Machines keep the files they already have.')
  assert.equal(f.savedFilesLabel(1), '1 file')
  assert.equal(f.savedFilesLabel(3), '3 files')
  const clash = 'A saved setup called work already exists. Save over it, or choose another name.'
  assert.equal(f.setupErrorMessage({ code: 'setup_saved_exists', message: clash }, 'fallback'), clash)
  assert.equal(f.setupErrorMessage({ code: 'setup_saved_name', message: 'raw' }, ''), 'Give the setup a name of up to 64 characters.')
  assert.equal(f.setupErrorMessage({ code: 'setup_saved_limit', message: 'raw' }, ''), 'You have 50 saved setups. Delete one to save another.')
  assert.equal(f.setupErrorMessage({ code: 'setup_saved_not_found', message: 'raw' }, ''), "That saved setup doesn't exist any more.")
})

const savedSetup = (machines, extra = {}) => ({ id: 's1', name: 'work', sourceHost: 'Studio', readAt: 1, items: [], forNewMachines: false, createdAt: 1, updatedAt: 1, machines, ...extra })
const compared = (host, state, extra = {}) => ({ agentId: `a-${host}`, host, state, code: '', checkedAt: 10, ...extra })

test('each machine is named with how it stood, the ones to act on first', () => {
  const list = f.savedMachines(savedSetup([compared('a', 'same'), compared('b', 'left_out', { code: 'offline' }), compared('c', 'differs'), compared('d', 'same')], { forNewMachines: true, newMachines: [{ agentId: 'a-e', host: 'e' }] }))
  assert.deepEqual(list, [
    { agentId: 'a-e', host: 'e', state: 'new', words: 'new, not copied yet' },
    { agentId: 'a-c', host: 'c', state: 'differs', words: 'differs' },
    { agentId: 'a-a', host: 'a', state: 'same', words: 'matches' },
    { agentId: 'a-d', host: 'd', state: 'same', words: 'matches' },
    { agentId: 'a-b', host: 'b', state: 'unchecked', words: "not checked, that machine isn't connected" },
  ])
  assert.deepEqual(f.savedMachines({ ...savedSetup([]), machines: undefined }), [])
})

test('a machine that was not checked says why, as machineExcluded does', () => {
  const words = code => f.savedMachines(savedSetup([compared('a', 'left_out', { code })]))[0].words
  assert.equal(words('unsupported'), 'not checked, update reet on that machine to copy a setup to it')
  assert.equal(words('plan_failed'), "not checked, reet couldn't get a plan from that machine")
  assert.equal(words('files_changed'), 'not checked, its files may have changed since')
  // Two sentences keep their full stops.
  assert.equal(words('platform'), 'not checked, setup copies work on Linux and macOS machines. That one runs Windows.')
  assert.equal(words('brand_new'), 'not checked')
})

test('a new machine is listed only while the setup is offered to new machines', () => {
  const newMachines = [{ agentId: 'a-e', host: 'e' }]
  assert.deepEqual(f.savedMachines(savedSetup([], { newMachines })), [])
  assert.equal(f.savedMachines(savedSetup([], { newMachines, forNewMachines: true })).length, 1)
})

test('a comparison older than the setup is not shown as how a machine stands', () => {
  const saved = savedSetup([compared('a', 'same', { checkedAt: 9 }), compared('b', 'differs', { checkedAt: 10 })], { updatedAt: 10 })
  assert.deepEqual(f.savedMachines(saved).map(({ host, state, words }) => [host, state, words]), [
    ['b', 'differs', 'differs'], ['a', 'unchecked', 'not checked, the setup has changed since'],
  ])
  assert.equal(f.comparedAt(saved), 10)
  assert.equal(f.comparedAt(savedSetup([compared('a', 'same', { checkedAt: 9 })], { updatedAt: 10 })), 0)
})

test('a machine left by a save over the setup has no comparison date', () => {
  const left = { agentId: 'a-a', host: 'a', state: 'left_out', code: 'saved_over' }
  const saved = savedSetup([left, compared('b', 'same', { checkedAt: 20 })], { updatedAt: 10 })
  assert.equal(f.savedMachines(saved).find(({ host }) => host === 'a').words, 'not checked, the setup has changed since')
  assert.equal(f.comparedAt(saved), 20)
  assert.equal(f.comparedAt(savedSetup([left], { updatedAt: 10 })), 0)
})

test('the comparison is as old as its oldest answer', () => {
  // Reviewing one machine again does not make the others' answers newer.
  assert.equal(f.comparedAt(savedSetup([compared('a', 'same', { checkedAt: 500 }), compared('b', 'differs', { checkedAt: 20 })])), 20)
  assert.equal(f.comparedAt(savedSetup([])), 0)
})

test('a copy or an undo that changed a machine is not a comparison', () => {
  const changed = compared('a', 'left_out', { code: 'files_changed', checkedAt: 900 })
  assert.equal(f.comparedAt(savedSetup([changed])), 0)
  assert.equal(f.comparedAt(savedSetup([{ ...changed, checkedAt: 5 }, compared('b', 'same', { checkedAt: 20 }), compared('c', 'left_out', { code: 'offline', checkedAt: 30 })])), 20)
})

test('Setups opens on the saved ones, unless only the command line has any', () => {
  assert.equal(f.firstSetupTab(true, 0, 2), 'command-line')
  assert.equal(f.firstSetupTab(true, 0, 0), 'saved')
  assert.equal(f.firstSetupTab(true, 1, 2), 'saved')
  assert.equal(f.firstSetupTab(false, 0, 0), 'command-line')
})

test('a saved setup is offered to a new machine through one address', () => {
  const saved = (id, forNewMachines) => ({ id, name: id, sourceHost: 'Studio', readAt: 1, items: [], forNewMachines, createdAt: 1, updatedAt: 1, machines: [], newMachines: [] })
  assert.equal(f.offeredSavedSetup([saved('a', false), saved('b', true), saved('c', true)])?.id, 'b')
  assert.equal(f.offeredSavedSetup([saved('a', false)]), undefined)
  assert.equal(f.offeredSavedSetup([]), undefined)
  assert.equal(f.savedSetupReviewLink('s 1', 'a/1'), '/setups?saved=s%201&to=a%2F1')
  assert.deepEqual(f.savedSetupReviewRequest('?saved=s1&to=a-build'), { saved: 's1', to: ['a-build'] })
  assert.deepEqual(f.savedSetupReviewRequest('?saved=s1'), { saved: 's1', to: undefined })
  assert.equal(f.savedSetupReviewRequest('?to=a-build'), undefined)
  assert.equal(f.savedSetupReviewRequest(''), undefined)
  assert.equal(f.readyForMachineLine('work'), 'Your saved setup work is ready for this machine.')
})

test('a file the source left out says why in plain words', () => {
  assert.match(f.leftOutReason('symlink'), /it is a link, and reet does not follow links/)
  assert.match(f.leftOutReason('unreadable'), /reet could not read it; check that it is valid/)
  assert.match(f.leftOutReason('too_large'), /too large to send \(a copy carries about 60 KB in all\)/)
  assert.equal(f.leftOutReason('brand_new'), 'reet left it out')
})

test('a machine whose setup cannot be asked for says why', () => {
  const caps = { os: 'linux', terminalEnabled: true, terminalControl: true, readiness: 'ready', setupRead: true }
  const why = (machine, tells = true) => f.saveBlockedReason(machine, 'what to do', tells)
  assert.equal(why({ ready: true, capabilities: caps }), '')
  assert.equal(why({ ready: false, capabilities: caps }), "That machine isn't connected.")
  assert.equal(why({ ready: false, capabilities: { ...caps, terminalEnabled: false } }), 'Terminal access is off on that machine.')
  assert.equal(why({ ready: false, locked: true, capabilities: caps }), 'That machine is locked.')
  assert.match(why({ ready: true, capabilities: { ...caps, os: 'windows' } }), /Linux and macOS/)
  // Connected or not, "isn't connected" would be untrue of these.
  for (const machine of [{}, { capabilities: { ...caps, readiness: 'tmux_unavailable' } }, { capabilities: { ...caps, readiness: 'supervisor_unavailable' } }, { capabilities: { ...caps, terminalControl: false } }, { serverEnabled: false, capabilities: caps }, { kept: true, capabilities: caps }]) {
    assert.equal(why({ ready: false, ...machine }), 'what to do', JSON.stringify(machine))
  }
  const old = { ready: true, capabilities: { ...caps, setupRead: undefined } }
  assert.equal(why(old), 'Update reet on that machine to read its setup.')
  // No machine in the list says it can: the server may not send the field, so none is held back for lack of it.
  assert.equal(why(old, false), '')
})

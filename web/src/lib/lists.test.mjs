import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const {
  LIST_SCOPES, filterLists, heldBy, listAccessLabel, listCountLabel, listScopeCounts, matchesListScope, matchesListSearch, mergeSettings, movedIds, settingsChanges, shownSkills, sortLists, stillChosen,
} = await import(`data:text/javascript;base64,${Buffer.from(compile('./lists.ts')).toString('base64')}`)

const list = (over = {}) => ({
  id: 1, ownerId: 1, ownerName: 'Sam Taylor', name: 'Team essentials',
  description: 'The baseline set every engineer gets.', visibility: 'team',
  skillCount: 12, memberCount: 3, createdAt: 1, updatedAt: 2, ...over,
})

const lists = [
  list({ id: 1, name: 'Team essentials', description: 'The baseline set.' }),
  list({ id: 2, name: 'Writing and research', description: 'Drafting helpers.', visibility: 'personal' }),
  list({ id: 3, name: 'Launch checklist', description: 'Release week.', visibility: 'public', ownerId: 2, ownerName: 'Alex Morgan', role: 'viewer', sharedWithMe: true }),
  list({ id: 4, name: 'Design reviews', description: 'Critique passes.', visibility: 'members', ownerId: 2, ownerName: 'Alex Morgan', role: 'editor', sharedWithMe: true }),
  list({ id: 5, name: 'Client kit', description: 'Link-only collection.', visibility: 'link', ownerId: 2, ownerName: 'Alex Morgan', role: 'editor', sharedWithMe: true }),
]

test('search reads names, descriptions and owners', () => {
  assert.equal(matchesListSearch(lists[0], ''), true)
  assert.equal(matchesListSearch(lists[0], '   '), true)
  assert.equal(matchesListSearch(lists[0], 'ESSENTIAL'), true)
  assert.equal(matchesListSearch(lists[0], 'baseline'), true)
  assert.equal(matchesListSearch(lists[2], 'alex'), true)
  assert.equal(matchesListSearch(lists[2], 'launch alex'), true, 'words may sit in different fields')
  assert.equal(matchesListSearch(lists[2], 'launch sam'), false)
})

test('one scope is pressed at a time and the legacy scope is its own', () => {
  assert.equal(matchesListScope(lists[0], 'all', 1), true)
  assert.equal(matchesListScope(lists[0], 'mine', 1), true)
  assert.equal(matchesListScope(lists[2], 'mine', 1), false)
  assert.equal(matchesListScope(lists[0], 'team', 1), true)
  assert.equal(matchesListScope(lists[2], 'team', 1), false)
  assert.equal(matchesListScope(lists[3], 'legacy', 1), true)
  assert.equal(matchesListScope(lists[0], 'legacy', 1), false)
  assert.equal(matchesListScope(lists[2], 'people', 1), true)
  assert.equal(matchesListScope(lists[3], 'people', 1), true)
  assert.equal(matchesListScope(lists[0], 'people', 1), false, 'the owner does not see their own list under Shared with me')
})

test('filterLists combines the pressed scope with the search and keeps API order', () => {
  assert.deepEqual(filterLists(lists, 'all', 1).map((l) => l.id), [1, 2, 3, 4, 5])
  assert.deepEqual(filterLists(lists, 'mine', 1).map((l) => l.id), [1, 2])
  assert.deepEqual(filterLists(lists, 'all', 1, 'alex').map((l) => l.id), [3, 4, 5])
  assert.deepEqual(filterLists(lists, 'team', 1, 'launch').map((l) => l.id), [])
})

test('chip counts are taken from the records the current search leaves', () => {
  const searched = lists.filter((l) => matchesListSearch(l, 'alex'))
  assert.deepEqual(listScopeCounts(searched, 1), { all: 3, mine: 0, people: 3, team: 0, legacy: 1 })
  assert.deepEqual(listScopeCounts(lists, 1), { all: 5, mine: 2, people: 3, team: 1, legacy: 1 })
  const none = lists.filter((l) => matchesListSearch(l, 'nowt'))
  assert.deepEqual(listScopeCounts(none, 1), { all: 0, mine: 0, people: 0, team: 0, legacy: 0 })
})

test('a legacy scope with no lists can be left out of the chips', () => {
  assert.deepEqual(LIST_SCOPES.filter((s) => s.id !== 'legacy' || listScopeCounts(lists.filter((l) => l.visibility === 'members'), 1).legacy > 0).map((s) => s.id), ['all', 'mine', 'people', 'team', 'legacy'])
  assert.deepEqual(LIST_SCOPES.filter((s) => s.id !== 'legacy' || listScopeCounts(lists.slice(0, 2), 1).legacy > 0).map((s) => s.id), ['all', 'mine', 'people', 'team'])
})

test('ownership is said once, with the access that differs from it', () => {
  assert.equal(listAccessLabel(lists[0], 1), 'Owned by you')
  assert.equal(listAccessLabel({ ...lists[0], role: 'owner' }, 1), 'Owned by you')
  assert.equal(listAccessLabel(lists[2], 1), 'Alex Morgan, can view')
  assert.equal(listAccessLabel(lists[3], 1), 'Alex Morgan, can edit')
  assert.equal(listAccessLabel({ ...lists[2], role: 'admin' }, 1), 'Alex Morgan, admin access')
  assert.equal(listAccessLabel({ ...lists[2], role: 'reader' }, 1), 'Alex Morgan')
  assert.equal(listAccessLabel({ ...lists[2], ownerName: '', role: 'viewer' }, 1), 'Shared with you, can view')
  assert.equal(listAccessLabel({ ...lists[2], ownerName: '', role: undefined }, 1), 'Shared with you')
})

test('the count says N or N of M, and says none plainly', () => {
  assert.equal(listCountLabel(0, 0), 'No lists')
  assert.equal(listCountLabel(1, 1), '1 list')
  assert.equal(listCountLabel(5, 5), '5 lists')
  assert.equal(listCountLabel(2, 5), '2 of 5 lists')
})

test('lists sort by when they changed, by name or by how many skills they hold', () => {
  const some = [
    list({ id: 1, name: 'gamma', skillCount: 4, updatedAt: 30 }),
    list({ id: 2, name: 'Beta', skillCount: 4, updatedAt: 10 }),
    list({ id: 3, name: 'alpha', skillCount: 9, updatedAt: 20 }),
  ]
  assert.deepEqual(sortLists(some, 'updated').map((l) => l.id), [1, 3, 2])
  assert.deepEqual(sortLists(some, 'name').map((l) => l.name), ['alpha', 'Beta', 'gamma'], 'case is ignored')
  assert.deepEqual(sortLists(some, 'skills').map((l) => l.name), ['alpha', 'Beta', 'gamma'], 'ties go by name')
  assert.deepEqual(some.map((l) => l.id), [1, 2, 3], 'the answer the API sent is left as it was')
})

// The page of one list.
const skills = [
  { id: 'review', name: 'code-review', source: 'example/skills', description: 'Reviews a change for bugs, risk and missing tests.', note: 'Run before every pull request.', useCount: 1, addedAt: 10 },
  { id: 'notes', name: 'Release notes', source: 'example/skills', description: 'Drafts notes from merged pull requests.', useCount: 3, addedAt: 30 },
  { id: 'cron', name: 'cron', source: 'other/tools', description: '', useCount: 1, addedAt: 30 },
]
const has = skill => skill.id === 'review'
const ids = view => shownSkills(skills, { query: '', only: 'all', sort: 'list', ...view }, has).map(s => s.id)

test('a skill moves to a place on the list, and off either end changes nothing', () => {
  assert.deepEqual(movedIds(['a', 'b', 'c'], 'c', 0), ['c', 'a', 'b'])
  assert.deepEqual(movedIds(['a', 'b', 'c'], 'a', 2), ['b', 'c', 'a'])
  assert.deepEqual(movedIds(['a', 'b', 'c'], 'b', 2), ['a', 'c', 'b'])
  const same = ['a', 'b', 'c']
  for (const [id, to] of [['a', -1], ['c', 3], ['b', 1], ['gone', 0]]) assert.equal(movedIds(same, id, to), same, `${id} to ${to}`)
  assert.deepEqual(same, ['a', 'b', 'c'])
})

test('a search of a list reads names, sources, descriptions and notes, every word of it', () => {
  assert.deepEqual(ids({ query: 'bug risk' }), ['review'])
  assert.deepEqual(ids({ query: ' EXAMPLE pull ' }), ['review', 'notes'])
  assert.deepEqual(ids({ query: 'before every' }), ['review'])
  assert.deepEqual(ids({ query: 'nowt' }), [])
})

test('the library filter leaves the skills the library does not have, with the search', () => {
  assert.deepEqual(ids({ only: 'new' }), ['notes', 'cron'])
  assert.deepEqual(ids({ only: 'new', query: 'pull' }), ['notes'])
})

test('a list sorts by its own order, name, use or when each skill joined; a tie keeps the order of the list', () => {
  assert.deepEqual(ids({}), ['review', 'notes', 'cron'])
  assert.deepEqual(ids({ sort: 'name' }), ['review', 'cron', 'notes'])
  assert.deepEqual(ids({ sort: 'used' }), ['notes', 'review', 'cron'])
  assert.deepEqual(ids({ sort: 'added' }), ['notes', 'cron', 'review'])
  assert.deepEqual(skills.map(s => s.id), ['review', 'notes', 'cron'], 'the answer the API sent is left as it was')
})

test('a chosen skill that is no longer shown is let go', () => {
  assert.deepEqual(stillChosen(['a', 'b'], [{ id: 'b' }]), ['b'])
  assert.deepEqual(stillChosen(['a'], []), [])
})

// The server's rule (AddRefsToShelf): the skill itself, or another of its name, whatever the case and however an accent is
// written. One only seen on a machine joins its namesake, so it can still be added.
test('a library holds a skill, or its name', () => {
  const of = (id, slug, over = {}) => ({ id, slug, name: slug, sourceType: 'github', ...over })
  const held = heldBy([of('a/b/pdf', 'pdf', { name: 'PDF tools' }), of('item-1', '', { name: 'École', sourceType: 'written' })])
  assert.equal(held(of('a/b/pdf', 'pdf')), true)
  assert.equal(held(of('c/d/PDF', 'PDF')), true)
  assert.equal(held(of('c/d/ecole', 'e\u0301cole')), true)
  assert.equal(held(of('c/d/tools', 'pdf-tools', { name: 'pdf' })), false, 'the slug is the name that is compared')
  assert.equal(held(of('c/d/pdf-tools', 'pdf tools')), false)
  assert.equal(held(of('local/pdf', 'pdf', { sourceType: 'local' })), false)
  assert.equal(heldBy([])(of('a/b/pdf', 'pdf')), false)
})

// People are written "email role" here, so a line reads as who is on the list.
const people = (...lines) => lines.map(line => { const [email, role] = line.split(' '); return { email, role } })
const settings = (over = {}, audience = {}) => ({
  name: 'Team', description: '', visibility: 'private', ...over,
  audience: { people: people('alex@e.test editor', 'kim@e.test viewer'), excluded: ['lee@e.test'], ...audience },
})
const merged = (form, now, was = settings()) => {
  const { audience, ...rest } = mergeSettings(form, was, now)
  return { ...rest, ...audience, people: audience.people.map(p => `${p.email} ${p.role}`) }
}

test('a form keeps the fields that were changed in it, and the rest follows the list', () => {
  const now = settings({ name: 'Renamed', description: 'For starters.' })
  assert.deepEqual(mergeSettings(settings(), settings(), now), mergeSettings(now, now, now))
  assert.deepEqual(merged(settings({ name: 'Mine' }), now), {
    name: 'Mine', description: 'For starters.', visibility: 'private', groupId: 0, groupRole: 'viewer', people: ['alex@e.test editor', 'kim@e.test viewer'], excluded: ['lee@e.test'],
  })
})

test('people and exclusions changed in a form are merged one by one with the list as it is now', () => {
  const now = (...lines) => settings({}, { people: people(...lines) }), left = (form, list) => merged(form, list).people
  const added = now('alex@e.test editor', 'jo@e.test viewer', 'kim@e.test viewer')
  assert.deepEqual(left(added, now('kim@e.test viewer')), ['jo@e.test viewer', 'kim@e.test viewer'], 'taken off since')
  assert.deepEqual(left(added, now('alex@e.test viewer', 'kim@e.test viewer', 'max@e.test editor')), ['alex@e.test viewer', 'jo@e.test viewer', 'kim@e.test viewer', 'max@e.test editor'], 'a new role and a new person')
  assert.deepEqual(left(now('kim@e.test viewer'), now('alex@e.test viewer', 'kim@e.test viewer')), ['kim@e.test viewer'], 'taken off in the form')
  assert.deepEqual(left(now('alex@e.test viewer', 'kim@e.test viewer'), now('alex@e.test editor')), ['alex@e.test viewer'], 'a role set in the form')
  assert.deepEqual(left(now('alex@e.test viewer', 'kim@e.test viewer'), now('kim@e.test viewer')), ['kim@e.test viewer'], 'which does not bring back someone taken off')
  assert.deepEqual(left(now('Alex@e.test editor', 'kim@e.test viewer'), now('kim@e.test viewer')), ['kim@e.test viewer'], 'whatever the case')
  const out = (...excluded) => settings({}, { excluded })
  assert.deepEqual(merged(out('lee@e.test', 'pat@e.test'), out('sam@e.test')).excluded, ['pat@e.test', 'sam@e.test'])
  assert.deepEqual(merged(out(), out('lee@e.test', 'sam@e.test')).excluded, ['sam@e.test'])
})

// A role says what one group may do, so it never moves to another.
test('a group and its role are one choice', () => {
  const team = (groupId, groupRole) => settings({ visibility: 'team' }, { groupId, groupRole })
  const group = (...args) => { const { groupId, groupRole } = merged(...args); return [groupId, groupRole] }
  assert.deepEqual(group(settings(), team(2, 'editor')), [2, 'editor'], 'not touched')
  assert.deepEqual(group(team(1, 'viewer'), team(2, 'editor'), team(1, 'viewer')), [2, 'editor'], 'not touched')
  assert.deepEqual(group(team(2, 'viewer'), team(1, 'editor'), team(1, 'viewer')), [2, 'viewer'], 'another group chosen here, the role of the old one changed elsewhere')
  assert.deepEqual(group(team(2, 'viewer'), team(1, 'editor')), [2, 'viewer'], 'a team chosen here, another one elsewhere')
  assert.deepEqual(group(team(1, 'editor'), team(2, 'viewer'), team(1, 'viewer')), [2, 'viewer'], 'a role given here to a group the list has left')
  assert.deepEqual(group(team(1, 'editor'), team(1, 'viewer'), team(1, 'viewer')), [1, 'editor'], 'a role given here')
})

test('a merged audience fits its visibility', () => {
  const team = (groupId, groupRole) => settings({ visibility: 'team' }, { groupId, groupRole })
  assert.equal(merged(team(3, 'editor'), settings(), team(1, 'editor')).groupId, 0, 'no longer a team list')
  assert.deepEqual(merged(settings({ visibility: 'public' }, { excluded: [] }), settings({}, { excluded: ['lee@e.test', 'sam@e.test'] })).excluded, [])
  assert.deepEqual(merged(settings({ visibility: 'personal' }, { people: [], excluded: [] }), settings({}, { people: people('jo@e.test viewer') })).people, [])
})

// Without an audience the server fits the one it has to the new visibility (updateList), so only a real change to it goes.
test('only what differs from the list is sent', () => {
  assert.equal(settingsChanges(settings(), settings()), null)
  assert.equal(settingsChanges(settings({}, { groupId: 0, people: people('kim@e.test viewer', 'alex@e.test editor') }), settings()), null, 'the same people in another order')
  assert.deepEqual(settingsChanges(settings({ name: 'Mine', description: 'New.' }), settings()), { name: 'Mine', description: 'New.' })
  assert.deepEqual(settingsChanges(settings({ visibility: 'public' }, { excluded: [] }), settings()), { visibility: 'public' })
  assert.deepEqual(settingsChanges(settings({ visibility: 'personal' }, { people: [], excluded: [] }), settings()), { visibility: 'personal' })
  assert.deepEqual(settingsChanges(settings({ visibility: 'team' }, { groupId: 1 }), settings()), {
    visibility: 'team', audience: { groupId: 1, groupRole: 'viewer', people: people('alex@e.test editor', 'kim@e.test viewer'), excluded: ['lee@e.test'] },
  })
  assert.deepEqual(settingsChanges(settings({}, { excluded: [] }), settings()), { audience: { groupId: 0, groupRole: 'viewer', people: people('alex@e.test editor', 'kim@e.test viewer'), excluded: [] } })
})

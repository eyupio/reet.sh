# Lists, Setups, Write a skill and Usage, Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans
> to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Each of these pages opens on its main job, offers the options people are missing, and never puts a half-written
skill on a machine or in public by accident.

**Architecture:**
- The look, the routes and the map stay. `PageHeader` changes once and every page using it follows. One new shared part,
  `MoreMenu`, is a ⋯ button round the existing `DeskMenu`.
- Each page's rules live in a pure `.ts` file with a unit test (`lists.ts`, `skillDraft.ts`, `usage.ts`, `fleetSetup.ts`);
  the Svelte files draw them. The three largest pages are split by what a person sees.
- Server changes are small and additive: a list's order, bulk remove, adding some of a list, renaming a saved setup, and
  written drafts that need no username and start off the machines. No migration.

**Tech Stack:** Go and SQLite; Svelte 5, TypeScript, plain-node unit tests (`*.test.mjs`), Playwright browser scripts.

**Spec:** `docs/superpowers/specs/2026-12-23-lists-setups-skills-usage-design.md` (approved 23 December 2026).

## Rulings against the spec

What the code showed when each step was named, and what this plan does instead.

1. **The ⋯ menu.** `web/src/lib/desks/DeskMenu.svelte` already has the arrow keys, Escape, focus return and phone sizes,
   and `PathwayList` uses it from another folder. `MoreMenu` wraps it. Nothing is moved.
2. **"Recently added" on a list** needs a date the answer does not carry. `list_skills.added_at` exists, so signed-in
   answers gain `addedAt`. The public answer leaves it out, as it does `addedBy`.
3. **Renaming a draft with no username** needs no new store path: `moveHostedReferencesTx` does nothing for two empty
   refs. Only the handler's refusal goes.
4. **The "On my machines" switch** needs the skill's library id and status, so `GET /api/v2/hosting` and the answers to
   save and rename gain `itemId` and `status`. In a save, `status` counts only for a new skill (and see 8); the client
   sends whole records back, so for an existing one it is ignored.
5. **The period before** ends at the same time of day, so six and a half days are never compared with seven.
6. **Dragging** uses native drag, as `ManageProjectsDialog` does. Touch and keyboard use Move up, Move down and Move to
   top. The handle is hidden on coarse pointers.
7. **Skeletons** already draw a slim line and then a title, which is the new order. They do not change.
8. **Writing a deleted skill again** restores its old library entry with its old status, so one that was on would go
   straight back to machines. The starting `status` therefore counts for a restored skill as well as a new one.

## Global Constraints

- British spelling, plain words, no em dashes in UI copy. Marks are ✓ ! ✕ · …, always with a word.
- Colours only from `web/src/app.css`. Sizes in px. Nothing under 14 px. 44 px targets on coarse pointers. No new
  dependency.
- Light and dark, 390 px and 1440 px, no sideways scroll, on every page touched.
- `web/src/lib/api.ts` and `web/src/lib/terminal/api.ts` keep one import (`./inflight`).
- Go tests use `storetest.Open(t)`, or `openTemplateStore(t)` inside `internal/store`.
- A control a person may not use is not shown. What a role may do does not change.
- Every read has a skeleton, and a failure says what happened with Try again. A failed refresh keeps what was showing.
  An empty page has one sentence and one button, as the spec's "Loading, failure and empty" lists them.
- Browser choices are per account (`reet.<page>.<userId>`), and losing them is harmless.
- Every existing address keeps working. Browser suites are changed with the pages, never skipped or removed.
- Commit subjects are imperative with no prefix. Stage files by name. No product compared with reet is named anywhere.
- Unit: `cd web && npm run check`. Go: `go vet ./... && go test ./internal/store ./internal/api`. Browser:
  `cd web && npm run build && git restore dist/.gitkeep`, then
  `npx vite preview --host 127.0.0.1 --port 4311 --strictPort` (stop it by its PID), then
  `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/opt/pw-browsers/chromium REET_UI_URL=http://127.0.0.1:4311 node tests/<name>.e2e.mjs`.

## Review Focus

1. **Rows chosen, then hidden by a search.** Remove acts only on what the bar counts; a hidden row is let go. (Task 4)
2. **A description with a colon, quotes or a pasted line break.** The header stays valid, and reads back the same. (Task 8)
3. **A skill deleted and written again under the same name.** It starts off the machines like any new draft. (Task 8)
4. **A chosen Usage row that is gone after the period changes.** The filter clears rather than showing an empty table.
   (Task 12)
5. **The machines switch pressed twice, or during a save.** One change is sent, after the save, and the switch shows
   what the server answered. (Task 9)

---

### Task 1: The shared header and the ⋯ menu

**Files:**
- Create: `web/src/lib/MoreMenu.svelte`
- Modify: `web/src/lib/PageHeader.svelte`
- Test: `web/tests/supporting-nav.e2e.mjs`, `web/tests/navigation.e2e.mjs:580`

**Interfaces:**
- Produces: `<MoreMenu label={string} items={MenuItem[]} />`, with
  `export type MenuItem = { label: string; run?: () => void; href?: string; danger?: boolean; disabled?: boolean } | 'line'`
  from its module script. The button is `aria-haspopup="menu"`, `aria-expanded`, named by `label`, and shows "⋯".
- `PageHeader`'s props do not change.

- [ ] **Step 1: Change the tests first.** For a page with a sibling row: `.page-head > .row` comes before
  `.page-heading`, the row is named for the group, and there is no `.eyebrow`. With no row, or with `groupHref`, the label
  stays. Lists' `h1` starts within 130 px of the top of `.page-head` at 1440 px. Line 580 of `navigation` checks the
  row's name in place of `.eyebrow`.
- [ ] **Step 2: Run both suites.** Expected: FAIL on the order and the label.
- [ ] **Step 3: Change `PageHeader`.** The row is drawn first. The label is drawn when `groupHref || !row`. Actions line
  up with the title's baseline. Under 1000 px they sit below the title and wrap. This covers `sections` rows (Machines,
  Admin) too; Account keeps its avatar above its row.
- [ ] **Step 4: Write `MoreMenu`** with `DeskMenu` opened at the button's right edge. An `href` item is an
  `<a role="menuitem">`, the rest are buttons, and `'line'` is `<hr>`.
- [ ] **Step 5: Run both suites, `loading-width`, `community` and `spaces`.** Expected: PASS.
- [ ] **Step 6: Commit** `Put the sibling row first in every page header`.

### Task 2: Lists

**Files:**
- Create: `web/src/lib/addAll.ts`, `web/src/lib/listPrefs.ts`, `web/src/lib/listPrefs.test.mjs`
- Modify: `web/src/lib/SharedLists.svelte`, `web/src/lib/ListImport.svelte`, `web/src/lib/lists.ts`,
  `web/src/lib/lists.test.mjs`, `web/src/lib/ListView.svelte` (uses `addAll.ts`)
- Test: `web/tests/lists.e2e.mjs`

**Interfaces:**
- Consumes: `MoreMenu`, `MenuItem`.
- Produces, in `lists.ts`: `type ListSort = 'updated' | 'name' | 'skills'`,
  `sortLists(lists: SharedList[], sort: ListSort): SharedList[]`.
- Produces, in `listPrefs.ts`: `type ListPrefs = { scope: ListScope; sort: ListSort; layout: 'rows' | 'cards' }`,
  `readListPrefs(storage, userId): ListPrefs`, `keepListPrefs(storage, userId, prefs): void`.
- Produces, in `addAll.ts`: `addAllQuestion(detail: ListDetail): Promise<{ count: number; machines: number | null }>`,
  moved from `ListView.askAddAll` with its rule that a name the library has is not counted.

- [ ] **Step 1: Write the failing unit tests.**

```js
assert.deepEqual(sortLists(lists, 'name').map(l => l.name), ['alpha', 'Beta', 'gamma'])   // case is ignored
assert.deepEqual(sortLists(lists, 'skills').map(l => l.skillCount), [9, 4, 4])            // ties by name
const plain = { scope: 'all', sort: 'updated', layout: 'rows' }
assert.deepEqual(readListPrefs(undefined, 1), plain)
assert.deepEqual(readListPrefs(holding('{"sort":"nope","scope":7}'), 1), plain)
assert.deepEqual(readListPrefs({ getItem() { throw new Error('blocked') } }, 1), plain)
assert.equal(readListPrefs(holdingOnly('reet-lists-layout', 'cards'), 1).layout, 'cards') // the choice kept today
```

- [ ] **Step 2: Run** `node src/lib/lists.test.mjs && node src/lib/listPrefs.test.mjs`. Expected: FAIL, not exported.
- [ ] **Step 3: Write the helpers.**
- [ ] **Step 4: Change `lists.e2e.mjs`:** the first list starts within 280 px of the top at 1440 px; "Add from an address"
  opens a dialog and today's preview and add checks run inside it; sort and filter survive a reload and the search does
  not; ⋯ on a row offers Open, Copy link (only with a `slug` and a visibility of link or public), Add all to my library
  (writers), and Settings and People (owner or admin); "No lists match." clears both the filter and the search.
- [ ] **Step 5: Rebuild the page.** The toolbar is one row: search, scopes, sort, Rows|Cards. `ListImport` keeps its
  behaviour and draws inside a `<dialog use:shell>`. Settings and People link to `/lists/<id>?open=settings` and
  `?open=people`, which `ListView` reads once. "Explore community" is a quiet link under the lists.
- [ ] **Step 6: Run** `npm run check`, then `lists`, `empty-states`, `community`. Expected: PASS.
- [ ] **Step 7: Commit** `Lead Lists with the person's own lists`.

### Task 3: List order, bulk remove and adding some (server)

**Files:**
- Modify: `internal/store/store_lists.go`, `internal/api/lists.go`, `internal/api/api.go:420`
- Test: `internal/store/store_lists_test.go`, `internal/api/lists_members_test.go`

**Interfaces:**
- `var ErrListChanged = errors.New("list changed")`, which the handler answers as 409 `list_changed`, "This list
  changed. Reload to see it as it is now."
- `func (s *Store) SetListOrder(listID int64, ids []string) error`
- `func (s *Store) RemoveListSkill(listID int64, ids ...string) error`, all or none, in one transaction
- `func (s *Store) AddListToShelf(userID, listID int64, status string, ids ...string) (int, error)`, no ids adds all
- `ListSkill.AddedAt int64` as `json:"addedAt,omitempty"`, zeroed in `PublicListFor`
- `PUT /api/v2/lists/{id}/order` `{"ids":[…]}` answers the list; `DELETE …/skills?id=a&id=b`; `POST …/add-to-shelf`
  `{"status","ids"}`

- [ ] **Step 1: Write the failing store tests.** `TestSetListOrder`: of a, b, c and a hidden h, `["c","a","b"]` reads
  back c, a, b, and h is still on the list once shown again; a missing id, an extra id and a repeated id each give
  `ErrListChanged` and leave the order as it was. `TestRemoveSeveralListSkills`: a and c go together; with one id that is
  not on the list the answer is `ErrNotFound` and nothing goes. `TestAddSomeOfAListToTheShelf`: two of three are added; an
  id not on the list gives `ErrNotFound` and adds none.
- [ ] **Step 2: Write the failing API tests.** Order: 200 for an editor, 403 for a viewer, 409 with that code and sentence
  for a stale set. `ids: []` in add-to-shelf is 400. `addedAt` is in the signed-in answer and not in the public one.
- [ ] **Step 3: Run** `go test ./internal/store ./internal/api -run 'List'`. Expected: FAIL.
- [ ] **Step 4: Implement.** `SetListOrder` reads the shown ids inside its transaction, compares them as a set, numbers
  them from 0, puts hidden rows after them in their present order, and touches `lists.updated_at`. A new order is
  recorded as the existing `list-update` event; a bulk remove writes one `list-skill-remove` for each skill, as now.
- [ ] **Step 5: Run** the Go tests. Expected: PASS.
- [ ] **Step 6: Commit** `Let a list be reordered and changed several skills at a time`.

### Task 4: One list

**Files:**
- Create: `web/src/lib/lists/ListSkills.svelte` (toolbar, rows, choosing, moving), `web/src/lib/lists/ListSkillRow.svelte`
- Modify: `web/src/lib/ListView.svelte`, `web/src/lib/ListInstall.svelte`, `web/src/lib/api.ts`, `web/src/lib/lists.ts`,
  `web/src/lib/lists.test.mjs`
- Test: `web/tests/lists.e2e.mjs`, `web/tests/list-load-error.e2e.mjs`

**Interfaces:**
- Consumes: Task 3's routes, `MoreMenu`, `addAllQuestion`.
- Produces, in `api.ts`: `setListOrder(id: number, ids: string[]): Promise<ListDetail>`;
  `removeListSkill(id: number, ...skills: string[]): Promise<ListDetail>`; `addListToShelf(id, status, ids?: string[])`;
  `ListSkill.addedAt?: number`.
- Produces, in `lists.ts`: `type SkillSort = 'list' | 'name' | 'used' | 'added'`,
  `shownSkills(skills, { query, only, sort }, has): ListSkill[]` (`only: 'all' | 'new'`, `has(skill)` is `inLibrary`),
  `movedIds(ids: string[], id: string, to: number): string[]`, `stillChosen(chosen: string[], shown: ListSkill[]): string[]`.

- [ ] **Step 1: Write the failing unit tests.**

```js
assert.deepEqual(movedIds(['a', 'b', 'c'], 'c', 0), ['c', 'a', 'b'])
assert.deepEqual(movedIds(['a', 'b', 'c'], 'a', -1), ['a', 'b', 'c'])      // off either end changes nothing
assert.deepEqual(shownSkills(skills, { query: 'bug risk', only: 'all', sort: 'list' }, has).map(s => s.id), ['review'])
assert.deepEqual(stillChosen(['a', 'b'], [{ id: 'b' }]), ['b'])
```

- [ ] **Step 2: Run** `node src/lib/lists.test.mjs`. Expected: FAIL. Then write the helpers and see it pass.
- [ ] **Step 3: Change `lists.e2e.mjs`:**
  - Reorder by keyboard: ⋯, Move up; the status says "code-review moved to 1 of 3."; the PUT holds every id in the new
    order. A 409 puts the row back and shows the server's sentence.
  - The same by dragging the handle. The handle and the Move items are there only in List order with no search or
    filter, and never for a viewer.
  - Choose two, search so that one is hidden: the bar says "1 selected", Remove asks "Remove 1 skill from this list?", and
    one id is sent.
  - Add to my library sends only the chosen ids. ⋯ has Copy install command (Copy prompt for a skill in the library),
    Edit note and Remove, each doing what its button does today.
  - With the clipboard refused, the command is shown to copy by hand.
  - At 390 px, Select turns the checkboxes on. `?open=people` opens People.
- [ ] **Step 4: Rebuild the page** as the spec's sketch. The header has Prepare a machine, Add all to my library, and ⋯
  (Copy install commands, Copy link, Settings, People, a line, Delete list). `ListInstall` is one folded `<details>` above
  the rows. "Add a skill" opens in place and stays open. The Undo after a single removal stays. "Most used" is offered
  only when a skill's `memberCount` is over 1.
- [ ] **Step 5: Run** `npm run check`, then `lists`, `list-load-error`, `community`, `supporting-nav`, `phone-dialogs`.
  Expected: PASS.
- [ ] **Step 6: Commit** `Make a list something you can read, sort and rearrange`.

### Task 5: Rename a saved setup (server)

**Files:**
- Modify: `internal/store/store_setup_saved.go`, `internal/api/setup_saved.go:132`, `web/src/lib/terminal/api.ts:291`
- Test: `internal/store/store_setup_saved_test.go`, `internal/api/setup_saved_test.go`

**Interfaces:**
- `func (s *Store) RenameSavedSetupFor(uid int64, id, name string) error`, giving `ErrSavedSetupName`,
  `ErrSavedSetupExists` or `ErrSavedSetupNotFound`
- `PATCH /api/v2/setup/saved/{id}` takes exactly one of `name` and `forNewMachines`; both or neither is 400
- `renameSavedFleetSetup(id: string, name: string): Promise<SavedFleetSetup>` in `terminal/api.ts`

- [ ] **Step 1: Write the failing tests.** Renamed; the same name in another case is allowed for the setup itself and is
  409 `setup_saved_exists` for another; an empty or 65-character name is 422 `setup_saved_name`; someone else's setup is
  404; the machines' rows and the offer to new machines are unchanged.
- [ ] **Step 2: Run** `go test ./internal/store ./internal/api -run Saved`. Expected: FAIL. Implement. Run again: PASS. The
  event is `setup-saved` with `action: "rename"`, beside today's save, offer and delete.
- [ ] **Step 3: Commit** `Let a saved setup be renamed`.

### Task 6: Setups

**Files:**
- Create: `web/src/lib/setups/SavedSetups.svelte`, `web/src/lib/setups/RecentCopies.svelte`,
  `web/src/lib/setups/CommandLineSetups.svelte`
- Modify: `web/src/lib/SetupProfiles.svelte` (the page, its tabs and the dialogs), `web/src/lib/fleetSetup.ts`,
  `web/src/lib/fleetSetup.test.mjs`
- Test: `web/tests/setups.e2e.mjs`, `web/tests/fleet-setup.e2e.mjs`

**Interfaces:**
- Consumes: `renameSavedFleetSetup`, `MoreMenu`.
- Produces, in `fleetSetup.ts`: `type SavedMachine = { agentId: string; host: string; state: 'same' | 'differs' | 'unchecked' | 'new'; words: string }`,
  `savedMachines(saved: SavedFleetSetup): SavedMachine[]` (new, then differs, then same, then unchecked),
  `comparedAt(saved: SavedFleetSetup): number`, `firstSetupTab(accounts: boolean, saved: number, records: number): 'saved' | 'command-line'`.

- [ ] **Step 1: Write the failing unit tests.** Words are "matches", "differs", "new, not copied yet" and
  "not checked, <reason>", the reason coming from `machineExcluded`. A `newMachines` entry is listed only while
  `forNewMachines` is on. `firstSetupTab(true, 0, 2) === 'command-line'`, and `(true, 0, 0)` and `(true, 1, 2)` give
  `'saved'`.
- [ ] **Step 2: Run** `node src/lib/fleetSetup.test.mjs`. Expected: FAIL. Write the helpers. Run again: PASS.
- [ ] **Step 3: Change the browser suites:** three tabs with counts and arrow keys, with the open tab in the address
  (`?tab=copies`, `?tab=command-line`); each machine named with its state, when they were last compared, and Review
  opening today's review with that machine ticked; ⋯ with See what's inside, Rename, Offer to new machines (saying which setup it replaces) and Delete;
  the copy-in-progress notice above the tabs; the command-line records as a table that opens one at full width with a link
  back, every check on the present detail still made there; `?saved=&to=` unchanged; no tabs without accounts, and no
  actions for a viewer; one tab's failed read leaves the others.
- [ ] **Step 4: Rebuild the page.** `CommandLineSetups` takes the present detail markup and functions as they are, with the
  list as a table. "Create a setup" goes: its command is at the top of that tab.
- [ ] **Step 5: Run** `npm run check`, then `setups`, `fleet-setup`, `add-machine`. Expected: PASS.
- [ ] **Step 6: Commit** `Say which machines match each saved setup`.

### Task 7: Save a setup from the browser

**Files:**
- Create: `web/src/lib/setups/SaveSetup.svelte`
- Modify: `web/src/lib/SetupProfiles.svelte`
- Test: `web/tests/setups.e2e.mjs`

**Interfaces:**
- Consumes: `terminalMachines()`, `readFleetSetup(agentId, targets?, signal?, items?)`,
  `saveFleetSetup(readId, name, replace?)`, `setupItemId`, `NEVER_COPIED`, `SAVED_KEPT`, `savedAsLine`,
  `setupErrorMessage`.
- Produces: `<SaveSetup onclose={() => void} onsaved={(saved: SavedFleetSetup) => void} oncopy={(savedId: string) => void} />`.

- [ ] **Step 1: Write the failing browser check** `save a setup`: Machine lists ready ones as choices and the rest with a
  reason; What to keep has every file ticked, with sizes; unticking one makes the save read again with the files left
  before it saves; with none ticked Next is off; a taken name offers "Save over it"; an expired read goes back to Machine
  with the reason; it ends "Saved as Work." with "Copy to other machines", which opens the copy dialog on that setup.
- [ ] **Step 2: Run** `setups`. Expected: FAIL, no such button.
- [ ] **Step 3: Write it** as one `<dialog use:shell>` with three steps and Back. "Save a setup" is the header's primary
  action, and the empty page's button (or "Connect a machine" when there is none).
- [ ] **Step 4: Run** `setups`, `fleet-setup`, `phone-dialogs`. Expected: PASS.
- [ ] **Step 5: Commit** `Save a setup without starting a copy`.

### Task 8: Drafts without a username, off machines until switched on (server and rules)

**Files:**
- Create: `web/src/lib/skillDraft.ts`, `web/src/lib/skillDraft.test.mjs`
- Modify: `internal/store/store_hosted.go`, `internal/store/store_skill_publish.go:143`, `internal/api/hosted.go`,
  `internal/api/skill_detail.go:146`, `web/src/lib/api.ts:1693`, `web/src/lib/skillImport.ts` (`parseScalar`)
- Test: `internal/store/store_hosted_test.go`, `internal/api/hosted_test.go`

**Interfaces:**
- `HostedSkill` gains `Status string` (`json:"status,omitempty"`) and `ItemID string` (`json:"itemId,omitempty"`), filled
  by `HostedSkillsFor`, `SaveHostedSkill` and `RenameHostedSkill`. The TypeScript type gains
  `status?: 'active' | 'archived'; itemId?: string`.
- `var ErrPublishUsername = SkillPublishProblem{"Choose a publishing username first; it is the first part of every public address."}`
- Both publish routes refuse with code `username-needed`: 400 from the save, 409 from `/publish`.
- In `skillDraft.ts`:
  - `readDraft(content: string): { name: string; description: string; also: string[]; body: string } | null`; null means
    edit the plain file
  - `writeDraft(content: string, change: { name?: string; description?: string; body?: string }): string`
  - `missingFromDraft(d: { slug: string; description: string; body: string }): { field: 'name' | 'description' | 'body'; says: string } | null`
  - `readyToPublish(d): { says: string; ok: boolean }[]`
  - `saveBar(s: { published: boolean; saved: boolean; dirty: boolean; busy: boolean; failed: string; missing: string }): { says: string; actions: ('save' | 'publish' | 'update' | 'view')[] }`
  - `TEMPLATES: { id: 'blank' | 'checklist' | 'reviewer' | 'writer'; name: string; about: string; body: string }[]`

- [ ] **Step 1: Write the failing store tests.** `TestADraftNeedsNoUsername`: saved with none, it has one private source
  and one library item; publishing gives `ErrPublishUsername`; after claiming, it publishes with still one item; renamed
  with none, it keeps its item. `TestANewDraftStartsOffTheMachines`: saved with `Status: "archived"`, it is not in the
  desired skills of an enrolled machine and leaves no row in `skill_removals`; after `SetSkillStatusFor(…, "active", …)`
  and the grace period, it is. `TestASaveWithoutAStatusIsActive`. `TestStatusIsIgnoredForASkillThatExists`.
  `TestWritingADeletedSkillAgainUsesTheStatus`: an active skill, deleted and saved again as archived, is not in the
  desired skills, and is in `skill_removals`, because machines may still hold it.
- [ ] **Step 2: Write the failing API tests:** the same through the routes, `username-needed` on both, `status: "x"` is
  400, a new skill saved published and archived stays archived, and a public skill page and index hold neither `itemId`
  nor `status`.
- [ ] **Step 3: Run** `go test ./internal/store ./internal/api -run 'Hosted|Draft|Username|Status'`. Expected: FAIL.
- [ ] **Step 4: Implement.** The username check in `SaveHostedSkill` and `hostedSave` applies only when `Published`. For a
  new skill with `archived`, the item's status is updated in the same transaction, straight after the insert, not through
  `setSkillStatusTx`, which would ask machines to remove a skill they never had. A restored
  skill does go through `setSkillStatusTx`. `hostedRename` passes two empty
  `ref.Ref{}` when there is no username. With no username, `setHostedSkillVisible(false)` still runs.
- [ ] **Step 5: Run** the Go tests. Expected: PASS.
- [ ] **Step 6: Write the failing unit tests.**

```js
const md = '---\nname: tidy\nlicense: MIT\ndescription: Tidy things.\nmetadata:\n  owner: sam\n---\n\n# Tidy\n'
assert.deepEqual(readDraft(md).also, ['license', 'metadata'])
assert.equal(writeDraft(md, {}), md)                                                   // nothing asked, nothing changed
assert.ok(writeDraft(md, { description: 'Use when: "x"' }).includes('\nlicense: MIT\n'))
for (const d of ['Use when: "x" # y', "it's", '- dash', 'back\\slash n'])
  assert.equal(readDraft(writeDraft(md, { description: d })).description, d)
assert.equal(readDraft(writeDraft(md, { description: 'two\nlines' })).description, 'two lines')
assert.equal(writeDraft(md.replaceAll('\n', '\r\n'), { name: 'neat' }), md.replace('name: tidy', 'name: neat').replaceAll('\n', '\r\n'))
for (const bad of ['# no header', md.replace('Tidy things.', '>\n  Tidy\n  things.'), md.replace('Tidy things.', 'Tidy\n  things.')])
  assert.equal(readDraft(bad), null)
assert.equal(missingFromDraft({ slug: 'tidy', description: '', body: 'x' }).says, 'Say when an agent should use it to save this')
```

  Also one `saveBar` assertion for each row of the spec's table, with its exact words, and each template read back by
  `readDraft` with `readyToPublish` not yet all true.
- [ ] **Step 7: Run** `node src/lib/skillDraft.test.mjs`. Expected: FAIL. Implement: `description` is written plain when it
  is safe YAML, else with `JSON.stringify`, and `parseScalar` reads a double-quoted value with `JSON.parse`, falling back
  to today's rule. Run `npm run check`. Expected: PASS.
- [ ] **Step 8: Commit** `Save a draft without a username and keep it off machines`.

### Task 9: Write a skill, the list and the editor

**Files:**
- Create in `web/src/lib/writing/`: `WrittenSkills.svelte` (list), `NewSkill.svelte` (dialog), `SkillEditor.svelte`,
  `OnMachines.svelte` (switch), `ImportSkills.svelte` (the import step, moved)
- Modify: `web/src/lib/Hosting.svelte` (loads, chooses the view, keeps `?item=` as it is)
- Test: create `web/tests/write-skill.e2e.mjs` and add it to `web/tests/ci-terminal-ui.txt`; change
  `web/tests/first-skills.e2e.mjs` (its `hosting*` sections) and `web/tests/written-skill-record.e2e.mjs`

**Interfaces:**
- Consumes: Task 8, `MoreMenu`, `loadSkillsPage`, `setSkillStatus`, `healthLine`, `Markdown`.
- Produces: `<OnMachines on={boolean} words={string} busy={boolean} onchange={(on: boolean) => void} />`, drawn as
  `role="switch"` named "On my machines". `<SkillEditor>` calls `onpublish()`, which Task 10 fills.

- [ ] **Step 1: Write the failing suite** `write-skill`:
  - With no username: New skill, Reviewer, name and description filled, Save draft. One PUT, `published: false`,
    `status: 'archived'`. The bar says "Saved just now" and the switch "Saved in reet, not on your machines".
  - With no description, Save draft sends nothing, the bar says "Say when an agent should use it to save this", and focus
    is in that field.
  - The switch on a draft with unsaved changes saves first, then sends one status change. Pressed twice, or
    during a save, still one. On a refusal it goes back and says why. On a published skill with unsaved text, only the status is sent.
  - Preview draws the Markdown and runs no script. "Edit as plain SKILL.md" keeps every byte. A header it can't read
    opens the plain file and says why.
  - Files are added by choosing and by dropping, renamed and removed, within today's limits.
  - ⋯ has Upload a SKILL.md, Edit as plain SKILL.md and Delete skill, and for a published one Copy install command, Copy
    prompt and Unpublish. Delete and Unpublish ask first. Unpublishing sends no unsaved text.
  - A failed save keeps the text. Leaving with unsaved changes asks, inside the page and on a reload.
  - The list has search, All / Published / Drafts, sort, and the machine line; that line missing leaves the list working.
  - `?new`, `?edit=`, `?import` and `?item=` open what they did, and a viewer has no New skill.
  - At 390 px the save bar is clear of the tab bar and the Gaffer launcher.
- [ ] **Step 2: Run it.** Expected: FAIL.
- [ ] **Step 3: Build the five parts** as the spec's sketch. The save bar keeps `data-floating-clearance` and
  `--bottom-chrome`. The import step sends `status` from its own switch, off to start.
- [ ] **Step 4: Update `first-skills` and `written-skill-record`:** the username section becomes "a first draft needs no
  username"; every other check stays, through the new controls.
- [ ] **Step 5: Run** `npm run check`, then `write-skill`, `first-skills`, `written-skill-record`, `skill-open`,
  `phone-dialogs`, `phone-zoom`. Expected: PASS.
- [ ] **Step 6: Commit** `Open Write a skill on the writing, not the username`.

### Task 10: Publishing

**Files:**
- Create: `web/src/lib/writing/PublishSkill.svelte`
- Modify: `web/src/lib/Hosting.svelte`, `web/src/lib/skills/SkillsPage.svelte` (`publish`)
- Test: `web/tests/write-skill.e2e.mjs`, `web/tests/skill-open.e2e.mjs`

**Interfaces:**
- Produces: `<PublishSkill name={string} username={string} files={number} first={boolean} onpublish={(onMachines: boolean) => Promise<void>} onclaimed={(username: string) => void} oncancel={() => void} />`.

- [ ] **Step 1: Write the failing checks.** With no username the dialog asks for one, empty, with "You choose this once. It
  can't be changed later, so shared install links always lead to you."; a 409 is said beside the field and nothing is
  published; claimed and then refused, the dialog keeps the name, says so, and trying again sends only the publish. It
  shows the public address and the file count. "On my machines" is on for a first publish. Publish a new skill: one PUT
  with `published: true` and the chosen `status`. Publish a draft that is off with the switch on: the PUT, then one status
  change; if that one fails, it says "Published. It could not be put on your machines: <reason>". From the Skills page,
  `username-needed` opens the same dialog.
- [ ] **Step 2: Run** both suites. Expected: FAIL. Build it. Run again: PASS, with `npm run check`.
- [ ] **Step 3: Commit** `Ask for the publishing username when publishing`.

### Task 11: Usage rules

**Files:**
- Modify: `web/src/lib/usage.ts`, `web/src/lib/usage.test.mjs`, `web/src/lib/ollamaCloudUsage.ts`,
  `web/src/lib/ollamaCloudUsage.test.mjs`

**Interfaces** (all in `usage.ts`):
- `UsagePeriod` gains `'quarter'`, shown as "90 days". `rangeForPeriod('quarter')` is `'30d'`.
- `periodBefore(period: UsagePeriod, timeZone: string, now: number): { from: number; to: number } | null`, null for today
  and 90 days
- `changeWords(now: UsageAnswer, before: UsageAnswer | null, period: UsagePeriod): string`
- `lowPlans(rows: { tool: string; name: string; entries: PlanEntry[] }[], now: number): { tool: string; name: string; host: string; words: string; left: number }[]`
- `type UsageRow = { key: string; name: string; tokens: number; share: number; count: number; counted: string; detail: string; cost: string; micros: number | null }`,
  `usageRows(answer: UsageAnswer, by: UsageGroupBy): UsageRow[]`
- `sessionsOf(sessions: UsageSession[], by: UsageGroupBy, key: string): UsageSession[]`

- [ ] **Step 1: Write the failing unit tests.**
  - `periodBefore('week', 'Europe/London', now)` ends 7 days before `now` to the millisecond and starts at the local
    midnight six days before that, across a clock change as well.
  - `changeWords`: 118 against 100 for a week is "up 18% on the 7 days before"; fewer is "down"; the same is "the same as
    the 7 days before"; a `before` of nothing, or one whose `since` is after its `from`, is ''.
  - `lowPlans`: least left first; an entry that is `stale` or a window that is `expired` is never there; a plan is there
    once, by its lowest window.
  - `usageRows`: shares add up to 1; agents count "4 sessions", the rest "4 reports"; `micros` is null when the answer
    holds more than one currency, which is what turns cost sorting off.
  - `sessionsOf`: agent matches `tool`, model `model`, machine `agentId`, project `projectId ?? ''`.
- [ ] **Step 2: Run** `node src/lib/usage.test.mjs`. Expected: FAIL. Implement. Run `npm run check`. Expected: PASS.
- [ ] **Step 3: Commit** `Work out what is low, what changed and where usage went`.

### Task 12: The Usage page, with Cline

**Files:**
- Create in `web/src/lib/usage/`: `RunningLow.svelte`, `UsageTrend.svelte`, `UsageBreakdown.svelte`, `PlanLimits.svelte`,
  `UsageSessions.svelte`, `ControllerSources.svelte`
- Modify: `web/src/lib/UsagePage.svelte`, `web/src/lib/ClineUsagePage.svelte`, `web/src/lib/OllamaCloudUsage.svelte`,
  `web/src/App.svelte:255,892`
- Test: `web/tests/usage.e2e.mjs`, `web/tests/navigation.e2e.mjs`, `web/tests/chat-usage.e2e.mjs`

**Interfaces:**
- Consumes: Task 11. `UsagePage` gains `cline?: boolean`, set by `/usage/cline`.

- [ ] **Step 1: Change `usage.e2e.mjs`.** Every present check on figures, sentences, costs and failures stays, on the one
  page. New:
  - Running low has at most three, then "and 2 more", which goes to Plan limits; nothing low, no strip.
  - The trend has a bar for each day, a figure on hover and on focus, "Show as a table", and is absent for Today.
  - 90 days is offered and says "reet keeps reports for 90 days."
  - `?by=model` opens on models. Each column sorts, and cost has no sort control with two currencies.
  - Choosing a model leaves its sessions with "Latest model: … ✕" and the line saying a session that changed model counts
    under each one above and only its last one here. Changing to a period without that model clears it.
  - `?view=plans` and `?view=sources` bring their section into view. `/usage/cline` opens Cline's details on "All recorded
    days", with the folders read. The menu has no "Cline usage".
  - At 90 days Ollama Cloud's row says "Last 30 days".
  - Gaffer's model requests show only when there are any. When the server cut the sessions, the page says so.
  - One section failing leaves the others, with Try again.
- [ ] **Step 2: Run** `usage`. Expected: FAIL.
- [ ] **Step 3: Build it.** Activity and plans load together, and the period before only for 7 and 30 days. Bars are
  `--accent`, one series, no legend, and each is a button with its date and figure as its name. `aria-sort` is on sorted
  headers. At 390 px tables become today's cards. `ClineUsagePage` loses its header and keeps Refresh; the choice between
  "This period" and "All recorded days" is in `ControllerSources`.
- [ ] **Step 4: Run** `npm run check`, then `usage`, `navigation`, `chat-usage`, `phone-zoom`. Expected: PASS.
- [ ] **Step 5: Commit** `Show usage on one page, what is running low first`.

### Task 13: Skill insights, docs and the last look

**Files:**
- Modify: `web/src/lib/SkillInsights.svelte:29`, `web/src/App.svelte` (its signed-out title's group), `docs/usage.md`,
  `docs/sharing.md`, `docs/fleet-setup.md`, `docs/private-skill-revisions.md`, `docs/binary-installation.md:55`,
  `docs/skills-single-source.md`, `docs/handoffs/log/PAGES-DESIGN-1.md`
- Create: `docs/handoffs/log/PAGES-1.md`, and in `changelog.d/`: `lists-rearranged.md`, `setups-by-machine.md`,
  `drafts-off-machines.md`, `usage-one-page.md`, `page-headers.md`

- [ ] **Step 1: Skill insights** says "Skills & tools" and its content lines up with the header; `skill-buddy.e2e.mjs`
  checks both.
- [ ] **Step 2: Docs.** Each named page is read against the new steps and corrected. `binary-installation.md` says drafts go
  on machines once they are switched on, and that drafts already there stay.
- [ ] **Step 3: Handoff and changelog fragments**, saying what was and was not checked.
- [ ] **Step 4: Look at every page** before and after, at 1440 and 390, light and dark, and do each page's main job with the
  keyboard only. Fix what is wrong.
- [ ] **Step 5: Run everything:** `npm run check`, `go vet ./...`, `go test ./...`, and each browser script whose page or
  header changed. Expected: PASS.
- [ ] **Step 6: Commit** `Describe the reworked pages in the docs`.

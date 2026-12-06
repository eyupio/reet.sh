# Setups Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A setup can be saved on the controller, copied to machines without its source online, offered to a new machine and compared later; a restore no longer wipes the rest of a settings file; every copy stays undoable.

**Architecture:** The checked items of a fleet read (`[]terminalproto.SetupItem`, already validated on the source, the controller and each target) become the one stored form of a setup: a `setup_saved` row. Everything after the read (plan, typed confirmation, batch, journal, undo) is reused unchanged, so a saved setup is only a second way to fill the in-memory `setupRead`. Local snapshots stay a CLI feature and gain the field merge the fleet copy already has.

**Tech Stack:** Go 1.27, SQLite, Svelte 5 web app, TypeScript MCP package.

**Spec:** `docs/superpowers/specs/2026-12-05-machines-skills-setups-audit.md` (findings C-1, C-2, C-5 to C-14, C-16, C-17)

## Global Constraints

- Every pull request adds a handoff entry `docs/handoffs/log/<ID>.md` whose first line is
  `## <ID>: <sentence that says what changed> (<date>)`. The `notes` check fails a pull request without one.
- Anything a person running reet would notice adds a changelog fragment `changelog.d/<name>.md`: one bullet starting
  `- **Bold lead**:`. Never edit `CHANGELOG.md` or `handoff.md`.
- British spelling, plain words, no em dashes in UI copy. Commit subjects are an imperative sentence with no prefix.
- UI colours come from the design tokens in `web/src/app.css` (a literal colour fails `web/src/lib/theme.test.mjs`);
  sizes are px; 44 px touch targets on coarse pointers; check light and dark, 390 px and desktop.
- Do not name other products reet was compared with in a commit, pull request, comment, code or doc.
- `npm ci` in `web/` before any web test and before Go tests that transpile the web client.
- Tests that transpile `web/src/lib/api.ts` or `web/src/lib/terminal/api.ts` allow one import only (`./inflight`).
- Every `REET_*` setting the server reads must be in `internal/backup/checklist.go`, `serverEnv` in
  `internal/lifecycle/config.go`, `docker-compose.yml` and `.env.example`.
- A feature added to the terminal protocol is added to the feature lists in `internal/api/private_control.go` and the
  worktree test that lists them.
- `git fetch` before merging `main`. Do not skip, retry or lengthen a timeout to get green.
- Go 1.27 toolchain. `go build ./... && go vet ./...` must stay clean.

No task here adds a terminal protocol feature: protocol decoding is strict (`internal/terminalproto/protocol.go:1189`),
so every task stays inside the frames older peers already accept. Paths and lines were checked at `61002e2` and again
at `c631c63`; no file named here changed between the two.

## Review Focus

1. A destination file with a syntax error when `merge` is chosen (test in Task 1).
2. A saved setup stored by an older release that today's item check refuses (test in Task 3).
3. A saved setup copied back to the machine it was read from (test in Task 3).
4. The machine cannot be reached when a person skips a machine whose outcome is unknown (test in Task 6).
5. A target that keeps `opencode.jsonc` with comments and a trailing comma (test in Task 12).

---

### Task 1: `reet setup restore` can merge into a file that already exists

Closes: C-2.

**Files:**
- Modify: `internal/setup/restore_apply.go:30, 83-87, 93-97, 107, 161-175`
- Modify: `internal/setup/cli.go:34, 53, 312, 314, 327, 1355-1359`, `internal/setup/restore_wizard.go:105, 135-146`
- Modify: `docs/setup-discovery.md:427-440`, `web/src/lib/SetupProfiles.svelte:369`
- Test: `internal/setup/restore_apply_test.go` (two new tests; `:443` and `:489` use `"merge"` as their example of an unknown policy and take `"overwrite"` instead), `internal/setup/rebalance_test.go:102-110`

**Interfaces:**
- Consumes: none. Plan G rewords `docs/setup-discovery.md:455-457`, which says merge does not exist.
- Produces: `RestoreApplyOptions.Conflict` and `.Conflicts` accept `"merge"`; `mergeConflict(file restoreFile, destination string) (restoreFile, error)` (new) in `restore_apply.go`, used again by Task 12.

- [ ] **Step 1: Write the failing tests**

```go
func TestApplyRestorePlanMergeKeepsDestinationFields(t *testing.T) {
	selection, _, home := applyFixture(t)
	path := filepath.Join(home, ".claude.json")
	writeConfig(t, path, `{"model":"KEEP","oauthAccount":{"emailAddress":"someone@example.test"},"mcpServers":{"mine":{"command":"mine"}},"numStartups":41}`)
	updated, _ := discover(fixtureWithHome(t, home))
	result, err := ApplyRestorePlan(planForSelection(t, selection, updated), RestoreApplyOptions{JournalDir: t.TempDir(), Conflict: "merge"})
	// err == nil; len(result.Replaced) == 1; len(result.Backups) == 1
	object, _ := parseSource(mustRead(t, path), "json")
	// object["model"] == "MODEL"; object["oauthAccount"] != nil; object["numStartups"] != nil
	// servers := object["mcpServers"].(map[string]any): servers["mine"] != nil && servers["local"] != nil
}

func TestApplyRestorePlanMergeRefusesABrokenDestination(t *testing.T) {
	// same set-up with the destination `{"model":"KEEP","model":` ; Conflict: "merge"
	// err != nil && strings.Contains(err.Error(), "cannot merge into"); the file's bytes are unchanged
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/setup -run 'TestApplyRestorePlanMerge' -count=1`
Expected: FAIL with `unknown conflict policy "merge"; use skip or replace`

- [ ] **Step 3: Implement `mergeConflict` and accept `merge` in `ApplyRestorePlan`**

Before the action loop, work on a copy of `plan.Actions` and `plan.files`. For each `conflict` action whose policy is
`merge`: a `text`, `sqlite` or `skill` file is treated as `skip` and adds the note `Skipped <path>: instruction and
memory files cannot be merged; use --conflict <path>=replace to replace it.`; any other file goes through
`mergeConflict`, which reads the destination (`os.Lstat` + `readConfig`), parses it with `parseSource(current,
file.format)`, sets `base` and `baseDigest`, and sets `mcp` to the destination's servers overlaid with the snapshot's;
the action's state becomes `merge`, so the existing `merge` case (`:176-191`) and write path run as they do for a fleet
copy. A destination that does not parse returns `cannot merge into "<path>": it is not valid <format>; fix the file, or
choose skip or replace`. A prototype of this step passed both tests and the package's restore, rollback, fleet and
wizard tests. Exact text elsewhere:
- `restore_apply.go:86, 96`: `unknown conflict policy "<x>"; use merge, skip or replace`; `:163`: `the restore plan has
  a conflict for "<path>"; give --on-conflict merge, skip or replace, or --conflict <path>=merge|skip|replace`.
- `cli.go:312`: `for conflicting destinations: merge, skip or replace; default refuses the run`; usage strings and
  `conflictChoicesFlag.Set` say `merge|skip|replace`; `cli.go:53`: `restore previews a mapped plan; --apply creates
  files, and merges into, skips or replaces a file that already exists, as chosen.`
- `restore_wizard.go:135`: prompt `Conflict at <path>: merge, skip, replace or cancel`, default `merge`; `:105`: `Stop
  the destination agents before restoring settings or memory. Merge keeps a file's other settings and changes only the
  saved ones. Replace writes only the saved settings and removes everything else in that file. A rollback copy is kept
  either way. File verification does not check runtime health.`
- `SetupProfiles.svelte:369`: `Conflicts require explicit per-path skip/replace choices.` becomes `Where a file
  already exists, choose merge (keeps its other settings), skip or replace.`
- `docs/setup-discovery.md:435-437`: add the merge sentence and say what replace removes.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/setup -count=1` (add `{"merge and verify", "merge\ny\n", true, true}` to `rebalance_test.go:106-110`)
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SETUP-RESTORE-MERGE-1.md`, changelog `changelog.d/setup-restore-merge.md`, then:

```bash
git add internal/setup docs/setup-discovery.md web/src/lib/SetupProfiles.svelte docs/handoffs/log changelog.d
git commit -m "Merge a restored setup into a file that already exists"
```

### Task 2: A reviewed setup can be saved on the controller under a name

Closes: C-1 (part 1 of 4). **Depends on decision D1.** With the other answer this task and Tasks 3 to 5 are dropped and the section "If D1 is answered the other way" applies.

**Files:**
- Create: `internal/store/store_setup_saved.go`, `internal/store/store_setup_saved_test.go`, `internal/api/setup_saved.go`, `internal/api/setup_saved_test.go` (all new)
- Modify: `internal/store/store.go:540-543` (call `migrateSetupSaved` (new) after `migrateSetupBatches`), `internal/api/setup_fleet.go:33-42` (routes)
- Modify: `web/src/lib/terminal/api.ts:216-240`, `web/src/lib/FleetSetup.svelte:388-401`, `web/src/lib/SetupProfiles.svelte:242`, `web/src/lib/fleetSetup.ts:44`, `docs/fleet-setup.md` (the retention section)
- Test: the two new Go tests, `internal/store/store_setup_batches_test.go:151` (backup), `web/src/lib/fleetSetup.test.mjs`, `web/tests/fleet-setup.e2e.mjs`

**Interfaces:**
- Consumes: `setupReads.get` and `setupItemView` from `internal/api/setup_fleet.go`.
- Produces:
  - Table `setup_saved(id TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, name TEXT NOT NULL, source_host TEXT NOT NULL, read_at INTEGER NOT NULL, items TEXT NOT NULL, summary TEXT NOT NULL, for_new_machines INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)` with a unique index on `(user_id, name COLLATE NOCASE)`.
  - `type SavedSetup struct` with JSON `id, name, sourceHost, readAt, items (the summary: agent, kind, name, format, bytes), forNewMachines, createdAt, updatedAt`.
  - `(*Store).SaveSetupFor(uid int64, name string, source SetupBatchSource, items, summary []byte, replace bool) (SavedSetup, error)`, `SavedSetupsFor(uid int64) ([]SavedSetup, error)`, `SavedSetupItemsFor(uid int64, id string) (SavedSetup, []byte, error)`, `DeleteSavedSetupFor(uid int64, id string) error`; errors `ErrSavedSetupExists`, `ErrSavedSetupName`, `ErrSavedSetupNotFound`.
  - Routes, wrapped as the fleet routes are: `POST /api/v2/setup/saved` `{"readId","name","replace"}` gives 201 and the `SavedSetup`; `GET /api/v2/setup/saved` gives `{"saved":[…]}`; `DELETE /api/v2/setup/saved/{id}` gives 204. Errors: `410 setup_read_expired` (existing sentence); `409 setup_saved_exists` "A saved setup called <name> already exists. Save over it, or choose another name."; `422 setup_saved_name` "Give the setup a name of up to 64 characters."; `404 setup_saved_not_found` "That saved setup doesn't exist any more."
  - Web: `saveFleetSetup(readId, name, replace?)`, `savedFleetSetups()`, `deleteSavedFleetSetup(id)`, type `SavedFleetSetup` in `terminal/api.ts`; `SAVED_KEPT = 'A saved setup stays on the controller, and in its backups, until you delete it.'` in `fleetSetup.ts`.

- [ ] **Step 1: Write the failing tests**

```go
func TestSavedSetupIsKeptReplacedAndDeleted(t *testing.T) { // internal/store
	s, uid, _, _ := softwareBatchFixture(t)
	src := SetupBatchSource{AgentID: "a", Host: "box", ReadAt: 42}
	saved, err := s.SaveSetupFor(uid, "work", src, []byte(`[{"content":"TEXT"}]`), []byte(`[{"name":"CLAUDE.md"}]`), false)
	// err == nil; saved.Name == "work"; saved.SourceHost == "box"; saved.ReadAt == 42
	_, err = s.SaveSetupFor(uid, "Work", src, []byte(`[]`), []byte(`[]`), false) // errors.Is(err, ErrSavedSetupExists)
	again, _ := s.SaveSetupFor(uid, "work", src, []byte(`[{"content":"NEW"}]`), []byte(`[]`), true) // again.ID == saved.ID
	_, items, _ := s.SavedSetupItemsFor(uid, saved.ID)                                              // contains "NEW"
	// SavedSetupItemsFor(uid+1, saved.ID) is ErrSavedSetupNotFound; after DeleteSavedSetupFor the list is empty
}

func TestSetupSavedKeepsAReadWithoutReturningItsText(t *testing.T) { // internal/api
	f := setupFleetFixture(t, 2)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	review := f.review(t, 0, 1)
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/saved", fmt.Sprintf(`{"readId":%q,"name":"work"}`, review.ReadID))
	// w.Code == 201; the body and GET /api/v2/setup/saved do not contain "British"; saved[0].sourceHost == "machine0"
	// a second POST with the same name is 409 setup_saved_exists; a viewer's cookie is refused as in TestSetupFleetIsForWritersOnly
}
```

Extend `TestBackupCopyHoldsNoSetupText`: a saved setup's text is in the backup copy, the batch text still is not.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/store -run TestSavedSetup -count=1; go test ./internal/api -run TestSetupSaved -count=1`
Expected: FAIL to build with `s.SaveSetupFor undefined`; then 404 from the route

- [ ] **Step 3: Implement the store file, the three handlers and the web**

The handler stores `read.items` (marshalled, as `setupBatchStart` does at `setup_fleet.go:455`) and the `setupItemView`
list as the summary; the read stays held, so the person can still start a copy. Each change records
`s.event(uid, eventSource(r), "setup-saved", "", map[string]any{"action": "save" | "replace" | "delete", "name": name,
"files": n})`, never text. A name is trimmed plain text of 1 to 64 characters.
Web, in the review under what would be copied: label `Save this setup on the controller`, a text input `Name`, button
`Save setup`; after it: `Saved as <name>. You can copy it later without <host> being online.` and `SAVED_KEPT`. On the
Setups page, above the profiles: heading `Saved setups`; each row `<name>`, `Read from <host> on <date>`, `N files`
and `Delete`, which asks `Delete the saved setup <name>? Machines keep the files they already have.`
`docs/fleet-setup.md`: the retention section says a saved setup is kept until deleted and is part of backups.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api -run 'Setup' -count=1; cd web && node src/lib/fleetSetup.test.mjs`
Expected: PASS. Browser: `web/tests/fleet-setup.e2e.mjs` gains save, name clash and delete at 390 px and desktop, light and dark.

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SETUP-SAVED-1.md`, changelog `changelog.d/setup-saved.md`, then:

```bash
git add internal/store internal/api web/src web/tests docs changelog.d
git commit -m "Save a reviewed setup on the controller"
```

### Task 3: A saved setup can be copied to machines while its source is offline

Closes: C-1 (part 2 of 4). **Depends on decision D1.** With the other answer this task is dropped.

**Files:**
- Modify: `internal/api/setup_fleet.go:207-318` (`setupFleetSource`)
- Modify: `web/src/lib/terminal/api.ts:225-227`, `web/src/lib/FleetSetup.svelte:48, 124-139, 372-384`, `web/src/lib/SetupProfiles.svelte:242`
- Test: `internal/api/setup_saved_test.go`, `web/tests/fleet-setup.e2e.mjs`

**Interfaces:**
- Consumes: `SavedSetupItemsFor`, `SaveSetupFor` (Task 2); `setup.CheckFleetItems`.
- Produces: `POST /api/v2/setup/fleet/source` accepts `"savedId"` in place of `"agentId"` (exactly one); the answer's `source` gains `savedId` and `savedName`; `422 setup_saved_invalid` "That saved setup holds something this version of reet won't copy. Read the machine again and save it afresh."; `(*server).reviewSetup(ctx context.Context, uid int64, hosts map[string]string, sourceID string, items []terminalproto.SetupItem, targets []string) []setupMachine` (new), the fan-out now at `setup_fleet.go:288-303`, used by Task 9; web `reviewSavedFleetSetup(savedId: string, targets?: string[], signal?: AbortSignal)`; `FleetSetup` props `saved?: string` and `to?: string[]`; test helper `saveReview(t *testing.T, f *setupFleetAPI, review setupReview, name string) store.SavedSetup` (new) in `setup_saved_test.go`, which posts to `/api/v2/setup/saved`.

- [ ] **Step 1: Write the failing tests**

```go
func TestSetupFleetCopiesASavedSetupWithoutReadingItsSource(t *testing.T) {
	f := setupFleetFixture(t, 3)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	saved := saveReview(t, f, f.review(t, 0, 1), "work")
	before := len(f.calls)
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"savedId":%q}`, saved.ID))
	// w.Code == 200; no "machine0/read" in f.calls[before:]; machine0 is "ready", not "excluded/same_machine";
	// machine2 (never connected) is "excluded/offline"; start with the new readId applies to machine0 and machine1
}

func TestSetupFleetRefusesASavedSetupTodaysCheckRejects(t *testing.T) {
	// f.st.SaveSetupFor(f.uid, "old", …, items with a claude settings.json item whose content is {"model":"x"}, …, false)
	// POST source {"savedId": id} is 422 setup_saved_invalid and asks no machine anything
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run 'TestSetupFleet(Copies|Refuses)ASaved' -count=1`
Expected: FAIL with `400 setup_request_invalid` (unknown field `savedId`)

- [ ] **Step 3: Implement the saved branch of `setupFleetSource`**

With `savedId`: load the items, run `setup.CheckFleetItems` on them, skip the machine read and its capability check,
pass `sourceID ""` to `reviewSetup` so no machine is left out as the source, and hold the read with
`store.SetupBatchSource{Host: saved.SourceHost, ReadAt: saved.ReadAt}`. Nothing else changes: the batch still records
where and when the setup was read, with an empty `sourceAgentId` (the column takes it, and `setupBatchStart` then
leaves no machine out as the source). Web: the "Copy from" select has two groups, `Saved setups` and `Machines`; with a
saved setup chosen the hint reads `Uses the copy saved on the controller. <host> does not need to be online.`; each row
under "Saved setups" on the Setups page gets `Copy to machines`, which opens the dialog with `saved` set.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -run Setup -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SETUP-SAVED-2.md`, changelog `changelog.d/setup-saved-copy.md`, then:

```bash
git add internal/api web/src web/tests docs/handoffs/log changelog.d
git commit -m "Copy a saved setup to machines without its source online"
```

### Task 4: The Setups page shows which machines differ from a saved setup

Closes: C-1 (part 3 of 4, drift). **Depends on decision D1.** With the other answer this task is dropped.

**Files:**
- Modify: `internal/store/store_setup_saved.go`, `internal/api/setup_saved.go` (the save handler), `internal/api/setup_fleet.go` (saved branch of `setupFleetSource`), `web/src/lib/SetupProfiles.svelte`, `web/src/lib/fleetSetup.ts`
- Test: `internal/store/store_setup_saved_test.go`, `internal/api/setup_saved_test.go`, `web/src/lib/fleetSetup.test.mjs`, `web/tests/setups.e2e.mjs`

**Interfaces:**
- Consumes: Tasks 2 and 3.
- Produces: table `setup_saved_machines(user_id INTEGER NOT NULL, saved_id TEXT NOT NULL REFERENCES setup_saved(id) ON DELETE CASCADE, agent_id TEXT NOT NULL, state TEXT NOT NULL CHECK(state IN('same','differs','left_out')), code TEXT NOT NULL DEFAULT '', checked_at INTEGER NOT NULL, PRIMARY KEY(user_id,saved_id,agent_id))`; `type SavedSetupMachine struct` JSON `agentId, host, state, code, checkedAt`; `(*Store).SetSavedSetupMachinesFor(uid int64, savedID string, rows []SavedSetupMachine, replace bool) error` (`replace` drops the setup's other rows first); `SavedSetup.Machines []SavedSetupMachine` (JSON `machines`, enrolled machines only); web `savedSetupLine(saved: SavedFleetSetup): string` (new) in `fleetSetup.ts`; test helper `unchangedPlan() terminalproto.SetupFleetResult` (new) beside `planFor`, every file `unchanged`.

- [ ] **Step 1: Write the failing test**

```go
func TestSavedSetupRemembersWhichMachinesDiffer(t *testing.T) {
	f := setupFleetFixture(t, 4)
	f.connect(t, 0, machine(unchangedPlan())) // the source: its own files are the same
	f.connect(t, 1, machine(planFor(false)))  // would merge
	f.connect(t, 2, machine(unchangedPlan()))
	saved := saveReview(t, f, f.review(t, 0, 1), "work")
	// GET /api/v2/setup/saved straight after the save: machine0 "same" (it is the source), machine1 "differs",
	// machine2 and machine3 absent
	f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"savedId":%q}`, saved.ID))
	// GET again: machine0 "same", machine1 "differs", machine2 "same", machine3 "left_out" with code "offline"
	// saving over "work" (replace:true) from a review of machine2 only leaves rows for machine0 and machine2
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestSavedSetupRemembers -count=1`
Expected: FAIL with `machines` absent from the answer

- [ ] **Step 3: Implement the table, `SetSavedSetupMachinesFor` and the page**

One row per reviewed machine: `ready` is `differs`, `unchanged` is `same`, `excluded` is `left_out` with its code.
Rows are written twice: by a save (the machines of the held read plus the source as `same`, with `replace` true, so a
setup saved over starts from its own review) and after every review from a saved setup (`replace` false). Page, per saved setup: `Same on N
machines.`, `Differs on <hosts>.`, `Not checked: <hosts>.` (`savedSetupLine`), a button `Compare with machines` (calls
`reviewSavedFleetSetup(id)` and reloads), and beside each differing host `Review and copy` (opens the dialog with
`saved` and `to=[agentId]`). When a copy made from a saved setup finishes, the dialog's `onclose` compares again.
Not built: a timed compare. Leave `// shortcut: compared on request and after a copy only; add a timer when people ask
for unattended drift alerts` on `SetSavedSetupMachinesFor`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api -run 'Saved' -count=1; cd web && node src/lib/fleetSetup.test.mjs`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SETUP-SAVED-3.md`, changelog `changelog.d/setup-saved-compare.md`, then:

```bash
git add internal/store internal/api web/src web/tests docs/handoffs/log changelog.d
git commit -m "Show which machines differ from a saved setup"
```

### Task 5: A new machine is offered the saved setup

Closes: C-1 (part 4 of 4). **Depends on decision D1.** With the other answer this task is dropped; only the sentence at `MachineSetup.svelte:390` is corrected.

**Files:**
- Modify: `internal/store/store_setup_saved.go`, `internal/api/setup_saved.go`
- Modify: `web/src/lib/SetupProfiles.svelte` (load), `web/src/lib/AddMachineDialog.svelte:258-266`, `web/src/lib/MachineSetup.svelte:388-392`
- Test: `internal/store/store_setup_saved_test.go`, `internal/api/setup_saved_test.go`, `web/tests/setups.e2e.mjs`

**Interfaces:**
- Consumes: Tasks 2 to 4. `AddMachineDialog.svelte` may also be edited by plan F; this task adds one block before the footer.
- Produces: `(*Store).SetSavedSetupForNewMachinesFor(uid int64, id string, on bool) error` (turning one on turns the person's others off); `SavedSetup.NewMachines []SavedSetupMachine` (JSON `newMachines`): enrolled machines with no `setup_saved_machines` row for it, filled only when `forNewMachines`; `PATCH /api/v2/setup/saved/{id}` `{"forNewMachines":true}`; page address `/setups?saved=<id>&to=<agentId>` opens the review.

- [ ] **Step 1: Write the failing test**

```go
func TestSavedSetupIsOfferedToMachinesItWasNeverComparedWith(t *testing.T) {
	f := setupFleetFixture(t, 3)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	saved := saveReview(t, f, f.review(t, 0, 1), "work") // rows for machine0 (the source) and machine1
	// GET /api/v2/setup/saved: forNewMachines false and no newMachines
	w := f.request(t, f.cookie, http.MethodPatch, "/api/v2/setup/saved/"+saved.ID, `{"forNewMachines":true}`)
	// w.Code == 200; GET: forNewMachines true; newMachines hosts == ["machine2"]
	// save "other" from a second review and PATCH it on: GET shows "work" with forNewMachines false
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestSavedSetupIsOffered -count=1`
Expected: FAIL with `405` for `PATCH /api/v2/setup/saved/{id}`

- [ ] **Step 3: Implement the flag, the list and the three places that show it**

Setups page, per saved setup: a tick box `Offer this setup when a machine is added`; for each of `newMachines`: `<host>
has not had this setup yet.` with `Review and copy`. `AddMachineDialog.svelte`, once `canUse` is true and such a setup
exists (`savedFleetSetups()`): `Your saved setup <name> is ready for this machine.` and a link button `Review and copy
setup` to `/setups?saved=<id>&to=<agentId>`. `MachineSetup.svelte` step 2: the same button above the profile commands,
and line 390 becomes `Pull a setup profile from this server, fetch its encrypted snapshot, then restore it. reet
restores settings and supported memory; your skills come from your library. It does not install the agent applications
themselves.` `SetupProfiles.svelte` reads `saved` and `to` from the address on load and opens the dialog.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api -run 'Saved' -count=1`
Expected: PASS. Browser: `web/tests/setups.e2e.mjs` checks the offer line and that the button opens the review with that machine ticked.

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SETUP-SAVED-4.md`, changelog `changelog.d/setup-saved-offer.md`, then:

```bash
git add internal/store internal/api web/src web/tests docs/handoffs/log changelog.d
git commit -m "Offer the saved setup when a machine is added"
```

### Task 6: A finished copy can be undone from any browser, and a lost connection no longer hides a copy that landed

Closes: C-10.

**Files:**
- Modify: `internal/store/store_setup_batches.go` (after `:242`), `internal/api/setup_fleet.go:33-42`, `internal/setuprun/run.go:187-198`
- Modify: `web/src/lib/terminal/api.ts:231-236`, `web/src/lib/FleetSetup.svelte:48-50, 92-94, 102-109, 168, 253-254`, `web/src/lib/SetupProfiles.svelte:242`, `web/src/lib/fleetSetup.ts:168-190`, `docs/fleet-setup.md:121-123`
- Test: `internal/setuprun/run_test.go`, `internal/api/setup_fleet_test.go`, `web/src/lib/fleetSetup.test.mjs`

**Interfaces:**
- Consumes: none.
- Produces: `(*Store).RecentSetupBatchesFor(uid int64, limit int) ([]SetupBatch, error)`; `GET /api/v2/setup/fleet/batches` gives `{"batches":[…]}`, newest first, 20 at most; `(*Orchestrator).landed(uid int64, batchID string, position int) bool` (new); web `fleetSetupBatches()`; `FleetSetup` prop `open?: string` (a batch id).

- [ ] **Step 1: Write the failing test**

Give `fakeBroker` a field `answer func(host string, in terminalproto.SetupFleet) (terminalproto.SetupFleetResult, error)`, used when set.

```go
func TestSkipAfterALostConnectionFindsTheCopyThatLanded(t *testing.T) {
	st, uid, batch := fixture(t, "one", "two")
	first := true
	broker := newBroker(batch, nil)
	broker.answer = func(host string, in terminalproto.SetupFleet) (terminalproto.SetupFleetResult, error) {
		switch {
		case host == "one" && in.Op == terminalproto.SetupOpApply && first:
			first = false
			return terminalproto.SetupFleetResult{}, terminalbroker.ErrOffline
		case in.Op == terminalproto.SetupOpPlan:
			return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupOK, Fingerprint: strings.Repeat("0", 64)}, nil
		}
		return applied(host)
	}
	// build and Start the orchestrator as TestSetupBatchStopsAtTheFirstFailureAndSkipsOffline (run_test.go:122) does;
	// waitState(t, st, uid, batch.ID, store.SoftwareBatchStopped): members[0] is "failed" with code "connection_lost";
	// o.Skip(uid, batch.ID, 0); waitState(..., store.SoftwareBatchDone):
	// members[0].State == "applied" && members[0].Journal == "restore-fleet-1"; members[1].State == "applied"
}
// Second case: the plan call returns terminalbroker.ErrNotSent: members[0] ends "skipped" with code "connection_lost",
// and broker.calls holds no second apply for "one".
// Third case: the plan's fingerprint equals "fp-one": members[0] ends "skipped", and no second apply is sent to "one".
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/setuprun -run TestSkipAfterALostConnection -count=1`
Expected: FAIL with members[0] `skipped`, journal empty

- [ ] **Step 3: Implement `landed` and the list**

`landed` answers false unless the member is `failed` with code `connection_lost` or `timed_out`. It sends `plan` with
the batch's items (`terminalbroker.SetupCallTimeout`); an error, a refusal or a fingerprint equal to the member's means
nothing landed (false). Otherwise it sends the member's own `apply` (label `fleet-<batchID>`, the reviewed fingerprint,
`ApplyTimeout`): the machine then either returns the journal of the copy that landed or refuses `changed`, and writes
nothing in both cases. On a journal it records the member through `RetrySetupBatchMember`, `SetupBatchMemberStart` and
`SetSetupBatchMemberState(…, store.SoftwareMemberApplied, "", journal)` and answers true. `Skip` calls it first: on true
it starts the batch again without skipping. `Abandon` calls it for every failed member, then returns `SetupBatchFor`
when that ended the batch (`store.SoftwareBatchDone`) and abandons as today otherwise. Web: the Setups page lists `Recent copies` (`From <host>, <date>`, the
`setupBatchSummary` headline, `Open`); the dialog takes `open`; delete `LAST`, `remember` and every `localStorage` use
in `FleetSetup.svelte`. `setupMemberNote` for a `skipped` member with either code: `reet couldn't reach that machine to
check whether the copy finished. If it did, undo it there: run reet setup journals, then reet setup rollback --journal
FILE.` `docs/fleet-setup.md:121-123` says past copies are listed on the Setups page.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/setuprun ./internal/api -run 'Setup|Skip' -count=1` (add `TestSetupFleetListsRecentCopies`: two finished batches come back newest first, another person's are absent)
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/FLEET-SETUP-UNDO-1.md`, changelog `changelog.d/setup-copy-undo-anywhere.md`, then:

```bash
git add internal/store internal/api internal/setuprun web/src docs changelog.d
git commit -m "List recent setup copies and find a copy that landed after a lost connection"
```

### Task 7: The review lets a person choose which files to copy

Closes: C-8 (the choice; the size limit is Task 8).

**Files:**
- Modify: `internal/api/setup_fleet.go:207-318`, `web/src/lib/terminal/api.ts:225-227`, `web/src/lib/FleetSetup.svelte:388-401, 457-461`
- Test: `internal/api/setup_fleet_test.go`, `web/tests/fleet-setup.e2e.mjs`

**Interfaces:**
- Consumes: none (works for a machine source; with Task 3 also for a saved one, and a save in Task 2 then keeps only the chosen files).
- Produces: `POST /api/v2/setup/fleet/source` accepts `"items":[{"agent","kind","name"}]`; `filterSetupItems(items []terminalproto.SetupItem, keep []setupItemKey) []terminalproto.SetupItem` and `type setupItemKey struct{ Agent, Kind, Name string }` (new); web `readFleetSetup(agentId, targets?, signal?, items?)`, the new fourth argument a list of `{ agent, kind, name }` (and the same on `reviewSavedFleetSetup` when Task 3 is in).

- [ ] **Step 1: Write the failing test**

```go
func TestSetupFleetCopiesOnlyTheChosenFiles(t *testing.T) {
	f := setupFleetFixture(t, 2)
	var planned, applied int
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		if in.Op == terminalproto.SetupOpPlan { planned = len(in.Items) }
		if in.Op == terminalproto.SetupOpApply { applied = len(in.Items) }
		return machine(planFor(false))(in)
	})
	// POST source {"agentId": machine0, "items":[{"agent":"claude","kind":"instructions","name":"CLAUDE.md"}]}
	// 200; len(review.Items) == 1; planned == 1; after start and wait "done": applied == 1
	// an "items" list that matches nothing is 400 setup_request_invalid "Choose at least one file to copy."
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestSetupFleetCopiesOnlyTheChosenFiles -count=1`
Expected: FAIL with `400 setup_request_invalid` (unknown field `items`)

- [ ] **Step 3: Implement `filterSetupItems` in `setupFleetSource`**

Filter after `CheckFleetItems` and before the targets are asked, so the plans, the fingerprints and the held read all
cover the chosen files only. Web: each row of what would be copied has a tick box, all ticked; when the ticks differ
from the reviewed set the action bar shows `Review again with N files` in place of `Copy to N machines`.
Not built: narrowing the read on the machine itself (a protocol change).

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -run Setup -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/FLEET-SETUP-ITEMS-1.md`, changelog `changelog.d/setup-copy-choose-files.md`, then:

```bash
git add internal/api web/src web/tests docs/handoffs/log changelog.d
git commit -m "Let a setup copy carry only the chosen files"
```

### Task 8: The review names files the source left out, and one large file no longer blocks the rest

Closes: C-14, C-8 (the size limit).

**Files:**
- Modify: `internal/setup/fleet.go:110-183`, `internal/terminalagent/conn_setup.go:82-97`, `internal/terminalproto/setup.go:236-239` (comment only), `internal/api/setup_fleet.go:166-190, 302-318`
- Modify: `web/src/lib/terminal/api.ts:220`, `web/src/lib/fleetSetup.ts`, `web/src/lib/FleetSetup.svelte:388-401`, `docs/fleet-setup.md`
- Test: `internal/setup/fleet_test.go:138, 175, 212` (call sites), `internal/terminalagent/setup_test.go`, `internal/api/setup_fleet_test.go`, `web/src/lib/fleetSetup.test.mjs`

**Interfaces:**
- Consumes: none. `SetupFleetResult.valid()` already accepts `Files` on any operation (`internal/terminalproto/setup.go:276-283`), so older controllers accept the frame and ignore the list.
- Produces: `ReadFleet(home string) ([]terminalproto.SetupItem, []terminalproto.SetupFilePlan, error)` and the same for `readFleet`: the second value lists files left out, `State: "blocked"`, `Reason` one of `symlink`, `unreadable`, `too_large`; the review answer gains `"leftOut":[{"agent","kind","name","reason"}]`; web `leftOutReason(reason: string): string` (new).

- [ ] **Step 1: Write the failing tests**

```go
func TestReadFleetNamesFilesItLeavesOut(t *testing.T) { // internal/setup
	e := fixture(t)
	mkdir(t, filepath.Join(e.home, ".claude"))
	outside := filepath.Join(t.TempDir(), "CLAUDE.md")
	writeConfig(t, outside, "elsewhere\n")
	os.Symlink(outside, filepath.Join(e.home, ".claude", "CLAUDE.md"))
	writeConfig(t, filepath.Join(e.home, ".claude", "settings.json"), `{"outputStyle":`)
	writeConfig(t, filepath.Join(e.home, ".codex", "AGENTS.md"), "Run the tests.\n")
	items, left, err := readFleet(rediscover(t, e))
	// err == nil; len(items) == 1 (codex AGENTS.md); left holds claude CLAUDE.md "symlink" and claude settings.json "unreadable"
}
```

`internal/terminalagent`: with `setupConnector(t, allSetupFeatures, true)`, a `CLAUDE.md` of 70 KB beside a small
`~/.codex/AGENTS.md`: the read is `ok`, carries one item, and `Files` holds `CLAUDE.md` with reason `too_large`.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/setup -run TestReadFleetNamesFilesItLeavesOut -count=1`
Expected: FAIL to build (`readFleet` returns two values)

- [ ] **Step 3: Implement the list on the machine, the controller and the page**

`readFleet` records, instead of skipping, a global source that would have been an item (an instruction file, or a
settings file whose fleet policy selects it) when it is observed `symlink` (reason `symlink`), `error` or
`unsupported`, or its text or object does not parse (reason `unreadable`); 32 entries at most, the frame's limit. The connector sets `out.Files`; while the answer is over
`MaxSetupBytes` it moves the largest item to `Files` with `too_large`; with no item left the refusal `nothing` carries
the agent and name of the first file left out. Controller: `setupRefusal` for `nothing` with a name says `reet can't
read <name> (<agent>) on that machine, and found nothing else to copy.` Page, under what would be copied: `Left out on
<host>:` and one line per file, `<plain name>: ` followed by `it is a link, and reet does not follow links` /
`reet could not read it; check that it is valid` / `it is too large to send (a copy carries about 60 KB in all)`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/setup ./internal/terminalagent ./internal/api -run 'Fleet|Setup' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/FLEET-SETUP-LEFT-OUT-1.md`, changelog `changelog.d/setup-copy-left-out.md`, then:

```bash
git add internal/setup internal/terminalagent internal/terminalproto internal/api web/src docs changelog.d
git commit -m "Name the files a setup read leaves out"
```

### Task 9: Agents can see setups and compare them over MCP

Closes: C-11. **Depends on decision D1.** Only the saved part does: with the other answer `reet_list_setups` lists profiles only and `reet_compare_setup` is not added.

**Files:**
- Create: `internal/api/mcp_setups.go` (new)
- Modify: `mcp/src/server.ts:304-306` (three `tool(…)` entries after `list_machines`, same "needs a reet server" handler), `internal/api/mcp_tools.json` (generated: `npm run export-tools` in `mcp/`), `internal/api/mcp_server.go:407-409`, `docs/mcp.md:360, 389`
- Test: `internal/api/mcp_operator_test.go`; the tool count in `internal/api/mcp_test.go:334`, `mcp/test/protocol.test.mjs:12, 222`, `mcp/test/oauth.test.mjs:40`

**Interfaces:**
- Consumes: `SavedSetupsFor` (Tasks 2, 4, 5), `reviewSetup` (Task 3), `RecentSetupBatchesFor` (Task 6), `(*Store).SetupProfilesFor` (`internal/store/store_setup_profiles.go:65`). The tool count (59 today) is one number shared by every plan that adds or removes a tool: set it to the real count when merging.
- Produces: `reet_list_setups` (read): `{saved:[{id,name,source_host,read_at,files:[{agent,kind,name,bytes}],offered_to_new_machines,machines:[{id,name,state,checked_at}],new_machines:[{id,name}]}],profiles:[{name,revision,updated_at}]}`; `reet_compare_setup` (read; `setup_id`, optional `machine_ids`, 100 at most): `{setup:{id,name},machines:[{id,name,state,reason,files:[{agent,kind,name,state,fields}]}]}`; `reet_get_setup_copy` (read; optional `copy_id`, else the newest): source host, state, members with state, code and undone.

- [ ] **Step 1: Write the failing test**

```go
func TestMCPListsAndComparesSetupsWithoutTheirText(t *testing.T) {
	s, srv, owner, user := factoryMCPServer(t)
	s.st.SaveSetupFor(user.ID, "work", store.SetupBatchSource{Host: "up-box", ReadAt: 42}, []byte(`[{"content":"SECRET-TEXT"}]`), []byte(`[{"agent":"claude","kind":"instructions","name":"CLAUDE.md","bytes":11}]`), false)
	token, _ := mcpManual(t, owner, srv, "read")
	out := mcpData(t, mcpSession(t, srv, token), "reet_list_setups", map[string]any{})
	// out["saved"] has one entry named "work" with one file; fmt.Sprint(out) does not contain "SECRET-TEXT"
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestMCPListsAndComparesSetups -count=1`
Expected: FAIL with an unknown tool error for `reet_list_setups`

- [ ] **Step 3: Implement `mcpListSetups`, `mcpCompareSetup`, `mcpGetSetupCopy` in `mcp_setups.go`**

`mcpCompareSetup` calls `reviewSetup` and `SetSavedSetupMachinesFor` and answers names, states and field names only: no
diff lines, no fingerprint, and it holds no read, so no copy can be started from it and the person's own review on the
web is not replaced. Descriptions end `Does not change any machine.` Not built: starting or undoing a copy over MCP;
the review with its typed confirmation stays a web step.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -run 'MCP' -count=1; cd mcp && npm test`
Expected: PASS with the count at 62

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SETUP-MCP-1.md`, changelog `changelog.d/mcp-setups.md`, then:

```bash
git add mcp internal/api docs/mcp.md docs/handoffs/log changelog.d
git commit -m "Add MCP tools that list and compare setups"
```

### Task 10: A snapshot made by the wizard can reach S3

Closes: C-5.

**Files:**
- Modify: `internal/setup/cli.go:59, 965` (help and usage) and a `put` case after `test` (`:990-1010`), `internal/setup/wizard.go:100-107`
- Modify: `web/src/lib/SetupProfiles.svelte:244, 367`
- Test: `internal/setup/setup_s3_test.go`

**Interfaces:**
- Consumes: `uploadSetupSnapshotFile(path, id string) (SetupS3Result, error)`, `resolveSetupSnapshotPath`, `SetupS3FromEnv`, `wizardYesNo`.
- Produces: `reet setup remote put [--json] [--dir DIR] SNAPSHOT` (SNAPSHOT is a snapshot id).

- [ ] **Step 1: Write the failing test**

```go
func TestSetupRemotePutUploadsAnExistingSnapshot(t *testing.T) {
	fake := newFakeSetupS3(t)
	local := writeLocalSnapshot(t)
	var out bytes.Buffer
	err := Run([]string{"remote", "put", "--dir", filepath.Dir(local.Path), local.ID}, &out)
	// err == nil; fake.objects["prefix/"+local.ID+setupSnapshotExtension] equals mustRead(t, local.Path)
	// out contains "Uploaded " + local.ID
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/setup -run TestSetupRemotePut -count=1`
Expected: FAIL with `unknown setup remote command "put"; use reet setup remote --help`

- [ ] **Step 3: Implement the `put` case and the wizard question**

`put` prints `Uploaded <id> to <key>.` Wizard, after `Took setup snapshot <id>.` and after an existing snapshot is
chosen, when `SetupS3FromEnv` succeeds: `Upload this snapshot to your S3 destination, so other machines can fetch it?`
(default yes); on success `Uploaded to S3.`; on failure `S3 upload failed: <error>. The snapshot is saved on this
machine; run reet setup remote put <id> to try again.` and the wizard carries on. Page: at `:244` `The snapshot stays
local unless you explicitly upload it to S3.` becomes `The snapshot stays on that machine. The wizard offers to upload
it when S3 is set up there; later, run reet setup remote put SNAPSHOT.`; `:367` gains, after its last sentence, `If
fetch finds nothing, run reet setup remote put on the machine that made the snapshot.`

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/setup -run 'S3|Remote|Wizard' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SETUP-S3-PUT-1.md`, changelog `changelog.d/setup-remote-put.md`, then:

```bash
git add internal/setup web/src/lib/SetupProfiles.svelte docs/handoffs/log changelog.d
git commit -m "Upload an existing setup snapshot to S3"
```

### Task 11: Restored MCP servers keep their switches, and a server without an address is left out

Closes: C-9.

**Files:**
- Modify: `internal/setup/policy.go:170-196`, `internal/setup/snapshot.go:326-376, 236-246`
- Test: `internal/setup/snapshot_test.go`; `internal/setup/policy_test.go:100-135` already checks every field's state and needs no change

**Interfaces:**
- Consumes: none.
- Produces: `mcpExportPolicy` includes `*.enabled`, `*.disabled`, `*.enabled_tools`, `*.disabled_tools`, `*.startup_timeout_sec`, `*.tool_timeout_sec`, `*.timeout`; `snapshotMCPSelection.incomplete int` (new); omission reason `mcp_server_incomplete`.

- [ ] **Step 1: Write the failing test**

```go
func TestMCPSelectionKeepsSwitchesAndDropsServersWithoutAnAddress(t *testing.T) {
	object := map[string]any{"mcp": map[string]any{
		"off":    map[string]any{"type": "local", "command": []any{"x"}, "enabled": false},
		"remote": map[string]any{"type": "remote", "url": "https://mcp.example.test"},
	}}
	got := selectMCPContent(object, mcpExportPolicy("opencode", "include"), "opencode", false)
	// got.content["off"].(map[string]any)["enabled"] == false; got.content["remote"] is absent; got.incomplete == 1
	with := selectMCPContent(object, mcpExportPolicy("opencode", "include"), "opencode", true)
	// with.content["remote"].(map[string]any)["url"] != nil; with.incomplete == 0
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/setup -run TestMCPSelectionKeepsSwitches -count=1`
Expected: FAIL to build (`got.incomplete` undefined); with the field added, `enabled` is absent and `remote` present

- [ ] **Step 3: Implement the fields and the check in `selectMCPContent`**

A declaration is kept only when `command`, `url` or `httpUrl` is among its selected fields; otherwise it counts as
`incomplete` and the preview gets `SnapshotOmission{Kind: "mcp", Source: …, Reason: "mcp_server_incomplete", Count: n}`.
The field names come from the agents' documentation and were not checked against installed agents; confirm `enabled`
for OpenCode and Codex on a real install before merging.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/setup -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SETUP-MCP-FIELDS-1.md`, changelog `changelog.d/setup-mcp-switches.md`, then:

```bash
git add internal/setup docs/handoffs/log changelog.d
git commit -m "Keep MCP server switches in a setup snapshot"
```

### Task 12: A merge keeps the order of a settings file and uses the file the machine already has

Closes: C-12, C-13.

**Files:**
- Modify: `internal/setup/restore.go:64-73`, `internal/setup/fleet.go:255-262, 297, 314`, `internal/setup/restore_apply.go:494-499`, `internal/setup/formats.go`
- Modify: `web/src/lib/fleetSetup.ts`, `web/src/lib/FleetSetup.svelte:388-401`, `docs/fleet-setup.md`
- Test: `internal/setup/fleet_test.go`

**Interfaces:**
- Consumes: `mergeConflict` (Task 1) sets `baseText` too when both are merged.
- Produces: `restoreFile.baseText []byte` (new); `orderedJSON(original []byte, format string, content map[string]any) ([]byte, error)` (new) in `formats.go`; web `MERGE_NOTE = "Merge keeps the file's other settings and their order. Comments in the file are not kept."`; test helper `settingsCandidate(t *testing.T, r Report, agent, name string) string` (new) in `fleet_test.go`, the path of the `fleetCandidates(r)` entry with that agent and base name.

- [ ] **Step 1: Write the failing tests**

```go
func TestFleetMergeKeepsTheOrderOfTheTargetsFile(t *testing.T) {
	e, r := fleetTarget(t)
	path := settingsCandidate(t, r, "opencode", "opencode.json")
	mkdir(t, filepath.Dir(path))
	writeConfig(t, path, `{"zebra":1,"permission":{"bash":{"*":"ask","zeta *":"allow","alpha *":"deny"}},"theme":"dark","alpha":2}`)
	items := []terminalproto.SetupItem{settingsItem(t, "opencode", "opencode.json", "json", `{"theme":"light"}`)}
	plan, _ := planFleet(rediscover(t, e), items)
	applyFleet(rediscover(t, e), t.TempDir(), "fleet-order", plan.Fingerprint, items)
	after := string(mustRead(t, path))
	// index of "zebra" < "permission" < "theme" < "alpha\""; index of "zeta *" < "alpha *"; "theme": "light"
}

func TestFleetPlanUsesTheSettingsFileTheTargetHas(t *testing.T) {
	// target has opencode.jsonc: "{\n  // mine\n  \"permission\": {\"bash\": \"allow\"},\n  \"theme\": \"dark\",\n}"
	// item opencode.json {"permission":{"bash":"allow"},"theme":"dark"}: plan.Files[0].State == "unchanged",
	//   filepath.Base(plan.Files[0].Destination) == "opencode.jsonc"
	// item with "theme":"light": state "merge"; after apply no opencode.json exists, and
	//   parseSource(mustRead(t, jsoncPath), "jsonc") gives theme "light" with "permission" still before "theme"
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/setup -run 'TestFleet(MergeKeepsTheOrder|PlanUsesTheSettingsFile)' -count=1`
Expected: FAIL: `alpha` comes first in the written file; the plan's state is `create` for `opencode.json`

- [ ] **Step 3: Implement `orderedJSON` and the sibling match**

`orderedJSON` walks the original with `json.Decoder.Token` (after `stripJSONC` for `jsonc`) to learn the key order of
every object, then writes `content` with those keys first in that order and new keys after them in sorted order, two
spaces of indent, values encoded as today. `restoreContent` uses it for `json` and `jsonc` when `baseText` is set; TOML
is unchanged (key order has no meaning there). In `planFleet` an item matches, in this order: the candidate with its
exact name when that is `present`; a `present` settings candidate of the same agent in the same directory whose name
differs only by `.json` / `.jsonc`; the exact name. The file's format, and the format the target is parsed with, come
from the matched candidate's extension. The review shows `MERGE_NOTE` once, above the machines.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/setup -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/FLEET-SETUP-MERGE-ORDER-1.md`, changelog `changelog.d/setup-merge-keeps-order.md`, then:

```bash
git add internal/setup web/src docs changelog.d
git commit -m "Keep key order when a setup is merged into a settings file"
```

### Task 13: The pages say which agents and platforms a setup covers

Closes: C-6 (parts 1 and 2).

**Files:**
- Modify: `internal/api/setup_fleet.go:248-251, 341-342`, `web/src/lib/fleetSetup.ts:109-124, 247`
- Modify: `internal/setup/support.go:8-48`, `internal/setup/support_test.go:20`, the table printed by `runSupport` (`internal/setup/cli.go:1161`), `docs/fleet-setup.md`
- Test: `internal/api/setup_fleet_test.go`, `internal/setup/support_test.go`, `web/src/lib/fleetSetup.test.mjs`

**Interfaces:**
- Consumes: `terminalproto.Capabilities.OS` (`internal/terminalproto/protocol.go:281`).
- Produces: source refusal `409 setup_platform` and target exclusion code `platform`, both `Setup copies work on Linux and macOS machines. That one runs Windows.`; `SupportRow.FleetCopy string` (JSON `fleet_copy`); rows `cline`, `antigravity`, `copilot`.

- [ ] **Step 1: Write the failing tests**

```go
// internal/api TestSetupFleetSaysWhenAMachineRunsWindows: setupFleetFixture(t, 2), then a third machine enrolled the
// way the fixture does (EnrollSyncAgent, BeginRemoteConnectionFor) with terminalproto.Capabilities{ProtocolVersion:
// terminalproto.Version, OS: "windows", TerminalEnabled: true, Readiness: terminalproto.Ready}. Reviewed as a target it
// is "excluded" with code "platform" (today "unsupported"); as a source it is 409 setup_platform.
// internal/setup TestSupportMatrixCLI: len(matrix.Agents) == 8; byID["claude"].FleetCopy == "supported";
// byID["cursor"].FleetCopy == "unsupported"; byID["copilot"].Settings == "unsupported" and its Notes ==
// "Not covered: reet setup does not read or write this agent's settings."
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/setup -run TestSupportMatrixCLI -count=1`
Expected: FAIL with `incomplete support matrix` (5 agents)

- [ ] **Step 3: Implement the two sentences and the three rows**

Check the OS before the "Update reet" answer in both places. The three new rows are `unsupported` in every column.
Add the limitation `A fleet setup copy needs Linux or macOS on both machines.` and one table in `docs/fleet-setup.md`
with the same rows.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/setup ./internal/api -run 'Support|SetupFleet' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SETUP-SUPPORT-1.md`, changelog `changelog.d/setup-support-rows.md`, then:

```bash
git add internal/api internal/setup web/src docs changelog.d
git commit -m "Say which agents and platforms a setup copy covers"
```

### Task 14: A half-finished undo can be finished, and old journals are cleared

Closes: C-16, C-17.

**Files:**
- Modify: `internal/setup/rollback.go:102-108, 110-160, 195-200`, `internal/setup/prune.go`, `internal/setup/cli.go:936-950` (`runPrune`), `internal/terminalagent/conn_setup.go:113-118`
- Modify: `internal/api/setup_fleet.go:580-584`, `web/src/lib/fleetSetup.ts:270-276`
- Test: `internal/setup/rollback_test.go`, `internal/setup/prune_test.go`, `internal/api/setup_fleet_test.go`

**Interfaces:**
- Consumes: none.
- Produces: `PruneRestoreJournals(dir string, olderThan time.Duration, apply bool) ([]string, error)` (new): removes journals in state `rolled_back`, and `completed` or `failed` ones that finished more than `olderThan` ago, each with its `.bak` copies; `reet setup prune --journals-older-than DAYS` (0 leaves journals alone, the default); undo error `502 setup_undo_incomplete` "Some files on that machine could not be put back. Press Undo again to finish. If it keeps failing, run reet setup journals there."

- [ ] **Step 1: Write the failing tests**

```go
func TestRollbackCanBeFinishedAfterItFailedPartWay(t *testing.T) {
	// apply a plan that replaces two files (as TestRollbackRestoreReversesCreateAndReplace does); make the second
	// destination's directory read-only; RollbackJournal fails and the journal is "rollback_failed";
	// make it writable; RollbackJournal again: err == nil, both files hold their original bytes, journal "rolled_back"
}

func TestPruneRestoreJournalsRemovesUndoneAndOldOnes(t *testing.T) {
	// three journals: rolled_back (yesterday), completed 100 days ago, completed today; olderThan 90 days, apply true
	// removed == the first two and their .bak files; the third and its .bak remain
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/setup -run 'TestRollbackCanBeFinished|TestPruneRestoreJournals' -count=1`
Expected: FAIL: the second rollback returns `restore journal is rollback_failed`; `PruneRestoreJournals` undefined

- [ ] **Step 3: Implement the resume, the prune and the sentence**

`rollbackFailure` keeps the failed action's own state (`created` or `replaced`) and records only its error and the
journal state. `rollbackJournal` accepts a `rollback_failed` journal and skips, in its checks and in its loop, actions
already `rolled_back`. `setupBatchUndo` answers `setup_undo_incomplete` when the machine's reason is `write_failed` or
`damaged`. The connector calls `PruneRestoreJournals(journals, 90*24*time.Hour, true)` after a successful `apply` and
ignores its error.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/setup ./internal/terminalagent ./internal/api -run 'Rollback|Prune|Setup' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SETUP-JOURNALS-1.md`, changelog `changelog.d/setup-undo-resume.md`, then:

```bash
git add internal/setup internal/terminalagent internal/api web/src docs/handoffs/log changelog.d
git commit -m "Finish a half-done setup undo and clear old journals"
```

### Task 15: The library stops taking settings files

Closes: C-7. Holds under either answer to D1: with saved setups there is one home for setup content (`setup_saved`); without them the controller keeps no setup text at all.

**Files:**
- Modify: `internal/store/store_library_content.go:71-74` (delete the `LibrarySettings` case and the `internal/setup` import), `internal/setup/portable_settings.go:5-10` (delete `ValidatePortableSettings`; `validateSettingsPolicy` stays, the fleet check uses it)
- Modify: `internal/store/store_canonical_library_test.go:157-158` (the two accepted settings cases go; the refused inputs at `:176-183` then take their own `PrivateSkillWrite` in place of `cases[2]`), `internal/setup/fleet_test.go:34-38`, `docs/private-skill-revisions.md:12-18`
- Test: `internal/store/store_canonical_library_test.go`

**Interfaces:**
- Consumes: none. Plan B should not build on `portable_settings`.
- Produces: a write with `itemType: "portable_settings"` is refused with `ErrPrivateSkillInvalid`. The constant `LibrarySettings` and the table's CHECK stay, so rows stored earlier still list and delete; no migration.

- [ ] **Step 1: Write the failing test**

```go
func TestTheLibraryNoLongerTakesSettingsFiles(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	base := ""
	_, err := s.SavePrivateSkillRevisionFor(uid, "", PrivateSkillWrite{Name: "preferences", RequestID: "library_settings_0001", ExpectedBase: &base,
		ItemType: LibrarySettings, Format: "json", Application: "claude", Files: []skillbundle.ContentFile{{Path: "settings.json", Data: []byte(`{"outputStyle":"plain"}`)}}})
	// errors.Is(err, ErrPrivateSkillInvalid)
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/store -run TestTheLibraryNoLongerTakesSettingsFiles -count=1`
Expected: FAIL with `err == nil`

- [ ] **Step 3: Delete the case, the function and the two accepted inputs in the older test**

`docs/private-skill-revisions.md:12-18` says `portable_settings` is no longer accepted and that a setup is saved from
the Setups page instead (or, with the other answer to D1, copied machine to machine).

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/setup ./internal/api -run 'Library|Fleet' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SETUP-LIBRARY-TYPES-1.md`, changelog `changelog.d/library-no-settings-items.md`, then:

```bash
git add internal/store internal/setup docs changelog.d
git commit -m "Stop storing settings files as library items"
```

---

## If D1 is answered the other way

Tasks 2 to 5 are dropped, Task 9 loses the saved part, and one small task replaces them: reword the claims so they say
what exists. `web/src/lib/SignUp.svelte:54`: `Enrol the machines you work on. Your skills follow you to every one, and
you can copy your agent setup from one machine to the others.` `web/src/lib/AccountSignIn.svelte:99`: `Your machines,
with their agents and skills in sync, and the sessions you left running.` `README.md:41`: replace `sync skills and
setups` with `sync skills, copy a setup between machines`. `web/src/lib/Join.svelte:62` makes no sync claim and stays.
`web/src/lib/MachineSetup.svelte:390` as in Task 5. Tasks 1, 6 to 8 and 10 to 15 stand as written.

## Not planned

- C-15 (stale "not implemented" text in CLI output and `docs/setup-discovery.md`, the missing `--machine` in usage): owned by plan G.
- C-6 part 3 (custom agents, commands, plugins, output styles as copied items): a product decision on what a setup is; no code proposed here. The `agent_definition` library type stays as stored for the same reason.
- A timed drift check, starting or undoing a copy over MCP, narrowing a read on the machine, and keeping comments in a merged file: each named in the task that stops short of it.

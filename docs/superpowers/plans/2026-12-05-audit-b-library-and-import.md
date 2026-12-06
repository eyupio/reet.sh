# Library and Import Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A skill that enters the library (kept from a machine, imported, added by link, restored from a backup) lands in the state the page promised, says why when it cannot, and keeps its history, modes and machine counts.

**Architecture:** One rule decides whether a folder is a skill reet can copy, and the connector, the CLI and the store all call it. Each way in ends in the same three places (`library_items`, the private revision, the copy worker), so the fixes sit there and not in new layers. Two findings change what a person is told (import lands Archived, the JSON backup is a list without files); a full export with files comes last.

**Tech Stack:** Go 1.27, SQLite, Svelte 5 web app, TypeScript MCP package (tool text only).

**Spec:** `docs/superpowers/specs/2026-12-05-machines-skills-setups-audit.md` (findings B-1 to B-12, B-14 to B-17, B-19, L-2, G-8)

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

## Review Focus

1. A machine still running an older reet answers `skillValid: false` for a loose name after the controller is fixed.
   Test: `TestACaptureTheMachineCannotReadFailsAtOnceAndSaysWhy` (Task 1).
2. A reviewed import of a skill that sits in a managed home folder lands Archived. If it joined the removal list, reet
   would delete the person's only installed copy. Test: `TestAReviewedMachineImportLandsArchivedAndTouchesNoMachine`
   asserts `len(d.Remove) == 0` (Task 2).
3. Every instance upgraded from today's code already holds `local/<name>` twin rows when the first fixed scan arrives.
   Test: `TestAScanMovesAnExistingTwinSightingToTheLibraryRow` (Task 4).
4. A backup file written before the fix has no `status` on any skill and is restored over a library that has Archived
   skills. Test: `TestRestoreOfABackupWithoutStatusLeavesStatusAlone` (Task 3).
5. A written skill is renamed, then put back to a version saved under the old name. Test:
   `TestPutBackAcrossARenameKeepsTheNewName` (Task 7).

---

### Task 1: Keep of a skill with a loose name lands, and a refused copy says why

Closes: B-1, the "no reason shown" half of B-4, and the missing tests of B-19 for both.

**Files:**
- Modify: `internal/store/store_hosted.go:121-126` (add the rule beside `ValidateHostedSkill`)
- Modify: `internal/store/store_private_skills.go:176-190` (the library-copy branch calls the rule)
- Modify: `internal/scan/remote_import.go:164-165`, `internal/scan/skill_import.go:216-222`
- Modify: `internal/store/store_remote_import.go:432-441` (`RecordRemotePreviewFor`)
- Modify: `internal/store/store_skill_content.go:269-289` (`RetrySkillCopiesFor`)
- Modify: `internal/api/skill_copies.go:364-386` (`skillCopyProblem`)
- Modify: `web/src/lib/skills/skillsPage.ts:38-39`
- Test: `internal/store/store_hosted_test.go`, `internal/store/store_skill_content_test.go`,
  `internal/api/skill_copies_test.go`, `web/src/lib/skills/skillsPage.test.mjs`

**Interfaces:**
- Consumes: none.
- Produces: `store.ValidateLibrarySkillCopy(name string, skillMD []byte) error` (new); the copy problem sentences below
  (Task 8 keys its button on the second and third).

- [ ] **Step 1: Write the failing tests**

```go
// internal/store/store_hosted_test.go
func TestLibraryCopyRuleIsTheOneTheSaveUses(t *testing.T) {
	for _, c := range []struct {
		folder, md string
		ok         bool
	}{
		{"pdf_tools", "---\nname: pdf_tools\ndescription: d\n---\nbody\n", true},
		{"frontend-design", "---\nname: Frontend Design\ndescription: d\n---\nbody\n", true},
		{"demo", "---\nname: demo\ndescription: d\n---\nbody\n", true},
		{"demo", "---\nname: other\ndescription: d\n---\nbody\n", false},
		{"notes", "# Notes\nno front matter\n", false},
	} {
		if err := ValidateLibrarySkillCopy(c.folder, []byte(c.md)); (err == nil) != c.ok {
			t.Errorf("%s: err=%v, want ok=%v", c.folder, err, c.ok)
		}
	}
}

// internal/store/store_skill_content_test.go; set-up as TestMachineCaptureRecordsWhereItCameFromAndFollowsArchive:
// observationFixture, localItem(t, s, uid, agent.Host, "pdf_tools"), ClaimRemoteImportFor, RequestSkillCaptureFor,
// read the request id, ClaimRemoteImportFor(uid, agent.ID, req.Instance) so it is "previewing".
func TestACaptureTheMachineCannotReadFailsAtOnceAndSaysWhy(t *testing.T) {
	// ...set-up above...
	p := remotePreview(t, contentFiles("pdf_tools", "body"))
	p.SkillValid = false // what a machine on an older reet still answers
	if err := s.RecordRemotePreviewFor(uid, agent.ID, req.ID, req.Instance, p); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RemoteImportFor(uid, req.ID)
	var problem string
	_ = s.db.QueryRow(`SELECT copy_problem FROM library_items WHERE user_id=? AND id=?`, uid, item.id).Scan(&problem)
	want := "the SKILL.md on laptop needs a name that matches the folder, and a description. If it has both, update reet on laptop"
	if got.State != "failed" || problem != want {
		t.Fatalf("state=%q problem=%q", got.State, problem)
	}
}

// Same set-up; remotePreview marks the second file blocked by itself (it calls skillimport.BlockedReason).
func TestACaptureWithARefusedFileNamesTheFile(t *testing.T) {
	files := append(contentFiles("pdf_tools", "body"), skillbundle.ContentFile{Path: "assets/settings.json", Data: []byte("{}")})
	_ = s.RecordRemotePreviewFor(uid, agent.ID, req.ID, req.Instance, remotePreview(t, files))
	// want: state "reviewing" (a person may still leave the file out), and
	// copy_problem == "reet will not copy assets/settings.json on laptop (credential or configuration path)"
}
```

```go
// internal/api/skill_copies_test.go
func TestAFetchWithARefusedFileNamesTheFile(t *testing.T) {
	e := newCopyEnv(t)
	e.fetch.set("", &skillimport.BlockedError{Path: "assets/settings.json", Reason: "credential_path"})
	do(t, e.srv, "POST", "/api/skills", `{"input":"`+findSkills+`"}`)
	e.settle()
	h := e.health(t)
	want := "The original has a file reet will not copy: assets/settings.json (credential or configuration path)"
	if h.State != "fetch-failed" || h.Reason != want {
		t.Fatalf("health: %+v", h)
	}
}
```

`skillsPage.test.mjs`, beside line 38: `[h('fetch-failed', { reason: 'The skill is no longer at its original link' }),
'The skill is no longer at its original link', 'bad', true]`; the row without a reason keeps "Couldn't fetch the files".

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/store -run 'TestLibraryCopyRule|TestACapture' -count=1`
Expected: does not compile, `undefined: ValidateLibrarySkillCopy`. With only that function added, the capture test
FAILS with `state="reviewing" problem=""`.
Run: `go test ./internal/api -run TestAFetchWithARefusedFile -count=1`
Expected: FAIL, `Reason:"Couldn't get the files: blocked skill file assets/settings.json: credential_path"`.

- [ ] **Step 3: Implement `ValidateLibrarySkillCopy(name string, skillMD []byte) error` in `internal/store/store_hosted.go` and use it**

- The rule: `ValidLibrarySkillName(name)`, then `validateSkillContent(&HostedSkill{Slug: name, Content: string(skillMD)},
  func(md string) bool { return skillfetch.SameName(md, name) })`. A bad name returns `ErrPrivateSkillInvalid`.
- `validatePrivateSkill`: the library-copy branch calls it in place of its own closure. `user`, `fork` and `edit` keep
  the strict rule here (Task 6 changes `edit`).
- Connector: `p.SkillValid = store.ValidateLibrarySkillCopy(work.Name, f.Data) == nil`. CLI: the same call; its error
  becomes `SKILL.md needs a name that matches the folder, a description and instructions`.
- `RecordRemotePreviewFor`: for a request with `r.SyncSkillID != ""` whose preview is not `Allowed(nil)`, write the
  reason to the item (`libraryAliasID(tx, uid, "shelf", r.SyncSkillID)`, host from `sync_agents` by `r.AgentID`,
  `UPDATE library_items SET copy_problem=? ... AND revision_id=''`):
  - `!p.SkillValid`: state `failed`, `r.Error = "capture_failed"`, problem
    `the SKILL.md on <host> needs a name that matches the folder, and a description. If it has both, update reet on <host>`.
  - a blocked file: state stays `reviewing`, problem `reet will not copy <path> on <host> (<BlockDescription>)`, with
    ` and <n> more` before the bracket when more than one file is blocked.
- `RetrySkillCopiesFor`: its `DELETE` also takes requests in `reviewing`, so Retry asks the machine again at once and
  the reason is not hidden behind a request nobody will approve.
- `skillCopyProblem`: `errors.As(err, &blocked)` for `*skillimport.BlockedError` returns
  `The original has a file reet will not copy: <path> (<BlockDescription>)`.
- `healthLine`, case `'fetch-failed'`: `line(h.reason || "Couldn't fetch the files", 'bad', true)`.

Not built: the controller cannot tell an old connector from a SKILL.md that is really wrong (a preview carries no file
text), so one sentence covers both.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/scan ./internal/api -count=1 && (cd web && npm test)`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SKILL-CAPTURE-RULE-1.md`, changelog `changelog.d/keep-loose-name-skills.md`
(`- **Keep works for any folder name a machine accepts**: ...`), then:

```bash
git add internal/store internal/scan internal/api web/src/lib/skills docs/handoffs/log changelog.d
git commit -m "Use one rule for a skill reet can copy and say why a copy was refused"
```

### Task 2: A reviewed machine import lands Archived and says so

Closes: B-3. **Depends on decision D2.** With the other answer the import stays Active: keep only `origin='machine'`,
drop the health state, and the dialog, CLI and docs say "This skill becomes Active and is installed on every machine
that follows your library."

**Files:**
- Modify: `internal/store/store_machine_skill_import.go:33-35,58-102`, `internal/store/store_remote_import.go:543`
- Modify: `internal/store/store_skill_reports.go:546` (before `if len(machines) == 0`, after the `held` branch)
- Modify: `web/src/lib/api.ts:661`, `web/src/lib/skills/skillsPage.ts:14-45,85`
- Modify: `web/src/lib/MachineSkillImports.svelte:28,106`, `internal/scan/skill_import.go:293`
- Modify: `docs/machine-skill-import.md`, `docs/browser-skill-import.md` (one sentence each, after the first paragraph;
  plan G rewrites the paragraphs themselves under B-18)
- Test: `internal/store/store_machine_skill_import_test.go`, `internal/store/store_skill_reports_test.go`,
  `web/src/lib/skills/skillsPage.test.mjs`, `web/tests/machine-import.e2e.mjs:99`

**Interfaces:**
- Consumes: none.
- Produces: health state `untouched` (Go string and `HealthState` in `api.ts`); `saveMachineSkillImportFor(uid int64,
  enrollment string, in MachineSkillImport, reviewed bool, guard func(*sql.Tx) error, finish func(*sql.Tx,
  PrivateSkillResult) error)`.

- [ ] **Step 1: Write the failing tests**

```go
// internal/store/store_machine_skill_import_test.go
func TestAReviewedMachineImportLandsArchivedAndTouchesNoMachine(t *testing.T) {
	s, uid, a, _ := observationFixture(t)
	in := machineImportFixture(t)
	if _, err := s.SaveMachineSkillImportFor(uid, a.ID, in); err != nil {
		t.Fatal(err)
	}
	var status, origin string
	_ = s.db.QueryRow(`SELECT status,origin FROM library_items WHERE user_id=? AND name=?`, uid, in.Name).Scan(&status, &origin)
	d, _ := s.DesiredSkillsFor(uid, time.Now().Add(time.Hour))
	if status != SkillArchived || origin != "machine" || len(d.Active) != 0 || len(d.Remove) != 0 {
		t.Fatalf("status=%s origin=%q active=%d remove=%d", status, origin, len(d.Active), len(d.Remove))
	}
}

// internal/store/store_skill_reports_test.go: the same import, then a second machine reports the folder.
func TestAnArchivedImportStillOnAMachineSaysWhere(t *testing.T) {
	// ...import as above, item id read from library_items...
	m := reportAgent(t, s, uid, "elitebook")
	reportOf(t, s, uid, m, desiredT0, installedAt(in.Name, ""))
	h := healthOf(t, s, uid, item, desiredT0)
	if h.State != "untouched" || len(h.Hosts) != 1 || h.Hosts[0] != "elitebook" {
		t.Fatalf("health: %+v", h)
	}
}
```

`skillsPage.test.mjs`: `[h('untouched', { hosts: ['Elitebook'] }), 'Saved in reet, not installed. Still on Elitebook.',
'off', false]`; `'untouched'` joins the state list at line 49; `onMachines({ status: 'archived', health: h('untouched') })`
is `true`.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/store -run 'TestAReviewedMachineImport|TestAnArchivedImport' -count=1`
Expected: FAIL with `status=active origin="" active=1 remove=0`, and `health: {State:off ...}`.

- [ ] **Step 3: Implement the `reviewed` argument of `saveMachineSkillImportFor` in `internal/store/store_machine_skill_import.go`**

- Callers: `SaveMachineSkillImportFor` passes `in.BundleID == ""`; `CommitRemoteImportFor` passes
  `r.SyncSkillID == "" && r.DestinationID == "" && r.BundleID == ""`. A capture reet asked for (Keep, a held entry,
  a copy for another machine) and a new version of an existing bundle keep today's behaviour.
- In the finish closure, after `machineCopyLandedTx` (which must still see the item Active, or `skillCopyLandedTx` adds
  the name to the removal list), when `reviewed`:
  `UPDATE library_items SET status='archived',prev_status='',origin='machine' WHERE user_id=? AND id=? AND origin=''`
  with the id from `libraryAliasID(tx, uid, "bundle", result.Bundle.ID)`. No `skill_removals` row is written.
- `skillHealthAndWork`: before `if len(machines) == 0`, an item that is Archived, has a revision, is not in
  `removalNames` and has `hostsOf[lname]` gets `State: "untouched"`, `Hosts: hostsOf[lname]`, `Total: len(machines)`.
- `healthLine` case `'untouched'`: `Saved in reet, not installed. Still on <where>.`, tone `off`, no Retry.
  `onMachines` lists `'untouched'`. The row's existing Restore button is the step that makes it Active.
- Dialog `messages.completed`: `Saved in reet. A new skill is Archived: nothing was installed or removed. Restore it on
  the Skills page to install it on your machines.` The hint at line 106 gains: `A new skill is saved as Archived and
  stays off your other machines until you restore it.`
- CLI, when `*bundle == ""`: `Imported as Archived. Nothing was installed or removed.\nRestore it on the Skills page to
  install it on your machines.\nBundle: %s\nRevision: %s\n`. With `--bundle` the line stays `Imported privately. ...`.
- Each doc gains: `A new skill lands Archived: reet holds a copy and installs or removes nothing until you restore it
  on the Skills page.`

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api ./internal/scan -count=1 && (cd web && npm test)`; then the browser suite
`tests/machine-import.e2e.mjs` against a built UI (line 99 now expects the new sentence).
Expected: PASS. `TestMachineCaptureRecordsWhereItCameFromAndFollowsArchive` and the Keep tests stay green unchanged.

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/MACHINE-IMPORT-ARCHIVED-1.md`, changelog `changelog.d/machine-import-lands-archived.md`
(`- **An imported machine skill starts Archived**: ...`), then:

```bash
git add internal/store internal/scan web/src web/tests docs changelog.d
git commit -m "Land a reviewed machine import as Archived and leave its machine alone"
```

### Task 3: The JSON backup keeps Archived skills Archived and says what it leaves out

Closes: B-2, B-15. **Depends on decision D8.** D8 has one answer in two steps: this is the first; Task 12 is the export
with files. If Task 12 were built first, only the wording in step 3 would change.

**Files:**
- Modify: `internal/store/store_users.go:1267-1380` (`RestoreSnapshotFor`)
- Modify: `internal/api/export.go:322-337`, `internal/backup/service.go:1409-1412`
- Modify: `web/src/lib/api.ts:800`, `web/src/lib/Tools.svelte:84-85,124-129`
- Modify (callers of the old signature): `internal/store/store_skills_page_test.go:146`,
  `store_machines_test.go:107`, `store_hosted_test.go:68,76`, `audit_fixes_test.go:37,50`
- Test: `internal/store/store_users_restore_test.go` (new)

**Interfaces:**
- Consumes: none.
- Produces: `(*Store).RestoreSnapshotFor(userID int64, snapshot Snapshot) (skipped []string, err error)`; reply of
  `POST /api/restore` gains `"skipped": ["<skill id>", ...]`.

- [ ] **Step 1: Write the failing tests**

```go
func TestRestoreKeepsArchivedSkillsArchived(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	_, _ = s.AddWithStatusFor(uid, mustRef(t, "vercel-labs/skills/find-skills"), Patch{}, SkillArchived)
	_, _ = s.AddFor(uid, mustRef(t, "anthropics/skills/pptx"), Patch{})
	snap, _ := s.ExportFor(uid, false)
	s2 := newStore(t)
	uid2, _ := s2.DefaultOwner()
	skipped, err := s2.RestoreSnapshotFor(uid2, snap)
	got := map[string]string{}
	items, _ := s2.LibraryFor(uid2)
	for _, it := range items {
		got[it.Name] = it.Status
	}
	if err != nil || len(skipped) != 0 || got["find-skills"] != SkillArchived || got["pptx"] != SkillActive {
		t.Fatalf("skipped=%v err=%v statuses=%v", skipped, err, got)
	}
}

func TestRestoreSkipsASecondSkillOfTheSameName(t *testing.T) {
	// Snapshot{Skills: alpha/skills/review then beta/skills/review}, both Name "review", SourceType "github".
	// want: skipped == []string{"beta/skills/review"}, one library item, len(item.Aliases) == 1
}

func TestRestoreOfABackupWithoutStatusLeavesStatusAlone(t *testing.T) {
	// The account already has find-skills Archived; restore Snapshot{Skills: []Skill{{ID: "vercel-labs/skills/find-skills", ...}}}
	// with Status "". want: still SkillArchived. A Status that is neither "active" nor "archived" is ignored the same way.
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/store -run TestRestore -count=1`
Expected: does not compile (`RestoreSnapshotFor` returns one value). With the signature alone changed: FAIL,
`statuses=map[find-skills:active pptx:active]`, and the same-name test finds `len(item.Aliases) == 2`.

- [ ] **Step 3: Implement the two-value `RestoreSnapshotFor` in `internal/store/store_users.go`**

- Per skill, before any insert: `linkedSkillNameFree(tx, userID, k.ID, k.Slug)`; on `ErrSkillNameTaken` append `k.ID`
  to `skipped` and go to the next skill.
- After `undeleteShelfItemTx`: when `k.Status` is `SkillActive` or `SkillArchived`, call
  `shelfStageStatusTx(tx, userID, k.ID, k.Status, time.Now().Add(-SkillGrace))` (the offset keeps the undo window from
  showing a restored Archived skill as Active).
- `restore` handler: reply `{"restored": len(in.Skills) - len(skipped), "skipped": skipped}`; the event detail gains
  `"skipped": len(skipped)`. `internal/backup/service.go` returns `len(snap.Skills) - len(skipped)`.
- `Tools.svelte`, after a restore: `Restored N skills` and, when any were skipped,
  ` Left out M with a name your library already has: a, b.`
- `Tools.svelte:124`, first paragraph: `Take your library with you. JSON lists which skills you have, whether each is
  Active or Archived, and your likes, tags, notes and optional history. It does not hold the skills' files: after a
  restore reet fetches them again from their links, and skills you wrote or kept from a machine are not in it. Markdown
  and CSV follow the Skills tab, search, Liked and tag you have chosen.` Option label: `JSON (list of skills, no files)`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api ./internal/backup -count=1 && (cd web && npm test)`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/BACKUP-KEEPS-STATUS-1.md`, changelog `changelog.d/backup-keeps-archived.md`
(`- **A restored backup keeps Archived skills Archived**: ...`), then:

```bash
git add internal/store internal/api internal/backup web/src/lib docs/handoffs/log changelog.d
git commit -m "Keep each skill's status through a JSON restore and say what the backup leaves out"
```

### Task 4: A skill reet installed counts as on that machine, and is not listed as a duplicate

Closes: L-2, B-14.

**Files:**
- Modify: `internal/api/skill_import.go:103-112,163-171` (`importEntry`)
- Modify: `internal/store/store_sync.go` (new helpers after `SkillInstalledAsFor`, line 192)
- Modify: `internal/store/store_tidy.go:529-609` (`FindDuplicatesFor`), `internal/api/tidy.go:196`
- Test: `internal/api/skill_import_limits_test.go`, `internal/store/store_tidy_test.go`

**Interfaces:**
- Consumes: plan G (G-9) deletes the old shelf routes; nothing here needs them.
- Produces: `(*Store).ShelfSkillOfLibraryNameFor(uid int64, name string) (ref.Ref, bool, error)` (new);
  `(*Store).DropLocalTwinSightingsFor(uid int64, name, skillID string) error` (new).

- [ ] **Step 1: Write the failing tests**

```go
// internal/api/skill_import_limits_test.go
func TestAScanOfASkillReetInstalledCountsOnItsLibraryRow(t *testing.T) {
	e := newCopyEnv(t)
	do(t, e.srv, "POST", "/api/skills", `{"input":"`+findSkills+`"}`)
	e.settle()
	body := `{"machine":{"host":"laptop"},"items":[{"name":"find-skills","host":"laptop","agent":"claude","path":"~/.claude/skills"}]}`
	if code, text := do(t, e.srv, "POST", "/api/import", body); code != 200 || !strings.Contains(text, `"created":0`) {
		t.Fatalf("%d %s", code, text)
	}
	own, _, _ := e.st.GetFor(e.uid, "vercel-labs/skills/find-skills")
	_, twin, _ := e.st.GetFor(e.uid, "local/find-skills")
	groups, _ := e.st.FindDuplicatesFor(e.uid)
	if len(own.Environments) != 1 || twin || len(groups) != 0 {
		t.Fatalf("envs=%d twin=%v duplicates=%d", len(own.Environments), twin, len(groups))
	}
}

func TestAScanMovesAnExistingTwinSightingToTheLibraryRow(t *testing.T) {
	// As above, but before the scan: e.st.UpsertLocalFor(e.uid, "find-skills", store.Patch{}) and
	// e.st.RecordEnvironmentFor(e.uid, "local/find-skills", "laptop", "claude", "", "~/.claude/skills", "").
	// want after the scan: len(own.Environments) == 1, the twin row has 0 environments, len(groups) == 0
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run TestAScan -count=1`
Expected: FAIL with `200 {"created":1,...}` (scratch run: the sighting went to `local/find-skills`, the library row had
0 environments and `FindDuplicatesFor` returned 1 group of kind `local_upstream`).

- [ ] **Step 3: Implement `ShelfSkillOfLibraryNameFor` in `internal/store/store_sync.go` and call it from `importEntry`**

- `ShelfSkillOfLibraryNameFor`: the `shelf` alias whose reference does not start with `local/`, of the live library
  skill named `name` without case; `ok` only when there is exactly one. The `ref.Ref` is built from the `skills` row as
  `SkillInstalledAsFor` builds its result.
- `importEntry`, in `if rf.ID == ""` and before `parseSkillInput`: for a machine sighting (`item.Host != ""` and
  `item.Agent != ""`) with no source, use that ref when `ok`. A library skill whose only shelf row is `local/<name>`
  (kept from a machine) or that has none (written here) keeps today's path.
- After `RecordEnvironmentFor` for a ref found that way: `DropLocalTwinSightingsFor(userID, name, sk.ID)`, which
  deletes the `skill_envs` rows of `local/<name>` for this account's environments that now also hold `skillID`.
  The twin's shelf row stays (deleting one can retire a library item); with no sightings it shows nowhere.
- `FindDuplicatesFor`, in `add`: skip a group whose members all share one non-empty `LibraryItemID`.
- `internal/api/tidy.go:196`: the hint becomes `Use a personal list, or add the skill from its link first.` (there is
  no `reet_resolve` tool).

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SCAN-SIGHTING-LIBRARY-ITEM-1.md`, changelog `changelog.d/installed-skills-count-machines.md`
(`- **Skills reet installed show their machines**: ...`), then:

```bash
git add internal/store internal/api docs/handoffs/log changelog.d
git commit -m "Count a scan's sighting of an installed skill on its library row"
```

### Task 5: Copies that were waiting start again after a restart, a scan or a restore

Closes: B-7.

**Files:**
- Modify: `internal/api/skill_copies.go:181-213` (add `ResumeSkillCopies` after `kickSkillCopies`)
- Modify: `internal/store/store_skill_content.go` (new query beside `SkillsNeedingCopyFor`)
- Modify: `cmd/reet/main.go:414-419`, `internal/api/skill_import.go:176` (`importSkills`),
  `internal/api/export.go:322-337` (`restore`), `internal/api/backups.go:385` (`userBackupRestore`)
- Test: `internal/api/skill_copies_test.go`

**Interfaces:**
- Consumes: none. `resolve`, `patch` and `patchMany` also do not kick; plan G deletes those routes (G-9).
- Produces: `(*Server).ResumeSkillCopies()` (new); `(*Store).AccountsWithPendingSkillCopies() ([]int64, error)` (new).

- [ ] **Step 1: Write the failing test**

```go
func TestCopiesLeftWaitingResumeAtStart(t *testing.T) {
	e := newCopyEnv(t)
	r, _ := ref.Parse("vercel-labs/skills/find-skills")
	if _, err := e.st.UpsertFor(e.uid, r, store.Patch{}); err != nil { // a store call: nothing kicks the worker
		t.Fatal(err)
	}
	e.api.ResumeSkillCopies()
	e.settle()
	d, _ := e.st.DesiredSkillsFor(e.uid, time.Now())
	if len(d.Active) != 1 || d.Active[0].Revision == "" {
		t.Fatalf("desired: %+v health %+v", d, e.health(t))
	}
}
```

A second test posts the same skill through `POST /api/restore` and asserts the same after `e.settle()`.

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestCopiesLeftWaiting -count=1`
Expected: does not compile, `e.api.ResumeSkillCopies undefined`.

- [ ] **Step 3: Implement `(*Server).ResumeSkillCopies()` in `internal/api/skill_copies.go`**

- `AccountsWithPendingSkillCopies`: `SELECT DISTINCT user_id FROM library_items WHERE item_type='skill' AND
  deleted_at=0 AND revision_id='' AND copy_problem=''`.
- `ResumeSkillCopies` returns when the controller is fenced (as `ResumeSetupBatches` does), else calls
  `kickSkillCopies` for each account. `cmd/reet/main.go` calls it after `h.ResumeSetupBatches(ctx)`.
- `importSkills`, `restore` and `userBackupRestore` call `s.kickSkillCopies(s.uid(r))` after a successful write.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api ./internal/store ./cmd/... -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SKILL-COPIES-RESUME-1.md`, changelog `changelog.d/skill-copies-resume.md`
(`- **Skills waiting for their files carry on after a restart**: ...`), then:

```bash
git add internal/api internal/store cmd/reet docs/handoffs/log changelog.d
git commit -m "Resume waiting skill copies at start and after a scan or a restore"
```

### Task 6: A kept or imported skill with a loose name can be edited

Closes: B-5.

**Files:**
- Modify: `internal/store/store_private_skills.go:68-77,143-150` (`PrivateSkillWrite`, `validatePrivateSkill`)
- Modify: `internal/store/store_skill_content.go:359-411` (`setSkillContent`)
- Test: `internal/store/store_private_skills_test.go`

**Interfaces:**
- Consumes: `ValidateLibrarySkillCopy` (Task 1).
- Produces: unexported field `PrivateSkillWrite.copyRule bool` (new; JSON cannot set it).

- [ ] **Step 1: Write the failing test**

```go
func TestAnEditOfALibraryCopyKeepsTheCopyRule(t *testing.T) {
	s, uid, a, _ := observationFixture(t)
	base := ""
	md := "---\nname: pdf_tools\ndescription: d\n---\nbody\n"
	files := []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte(md)}}
	m, _ := skillbundle.FromContents(files)
	out, err := s.SaveMachineSkillImportFor(uid, a.ID, MachineSkillImport{SchemaVersion: 1, RequestID: "machine_import_000020", ExpectedBase: &base, Agent: "agents", Name: "pdf_tools", Digest: m.Digest, Files: files})
	if err != nil {
		t.Fatal(err)
	}
	var item string
	_ = s.db.QueryRow(`SELECT id FROM library_items WHERE user_id=? AND name='pdf_tools'`, uid).Scan(&item)
	edited := []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte(md + "one more line\n")}}
	if _, err = s.SetSkillContentFromFor(uid, item, edited, PrivateSkillOrigin{Kind: "edit"}, out.Revision.ID); err != nil {
		t.Fatalf("edit: %v", err)
	}
	// A written skill keeps the strict rule: an edit that renames canonicalHostedFixture("demo", "x") to "Demo Skill"
	// in its front matter still returns ErrPrivateSkillInvalid.
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/store -run TestAnEditOfALibraryCopy -count=1`
Expected: FAIL with `edit: invalid private skill revision`

- [ ] **Step 3: Implement the copy rule for `edit` in `validatePrivateSkill`**

`setSkillContent` already reads the item's bundle. For origin kind `edit` it also reads the kind of the bundle's first
revision (`SELECT json_extract(origin,'$.kind') FROM private_skill_revisions WHERE user_id=? AND bundle_id=? AND
parent=''`) and sets `copyRule` when that is `import`, `original`, `capture` or `use-version`. In
`validatePrivateSkill`, `edit` with `in.copyRule` is a library copy; `user`, `fork` and an `edit` that arrives any
other way keep the strict rule. Publishing keeps its own check and its sentence (`reet.sh can only publish a skill whose name uses lowercase letters, numbers and single
hyphens, so pdf_tools stays private.`).

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/KEPT-SKILL-EDIT-1.md`, changelog `changelog.d/edit-loose-name-skills.md`
(`- **Skills with capitals or underscores in their name can be edited**: ...`), then:

```bash
git add internal/store docs/handoffs/log changelog.d
git commit -m "Let an edit of a copied skill keep the name rule it was copied under"
```

### Task 7: Renaming a written skill keeps its History and ships the renamed files at once

Closes: B-6.

**Files:**
- Modify: `internal/store/store_hosted.go:512-514` (end of `RenameHostedSkill`)
- Modify: `internal/store/store_skill_history.go:44-92,97-117`
- Test: `internal/store/store_skill_history_test.go`, `internal/store/store_canonical_library_test.go`

**Interfaces:**
- Consumes: none.
- Produces: none (same signatures).

- [ ] **Step 1: Write the failing tests**

```go
// Set-up as the scratch test: ClaimPublishingUsername(uid, "writer"); SaveHostedSkill twice with
// canonicalHostedFixture("demo", "first version") then "second version"; RenameHostedSkill(uid, "demo", "renamed",
// oldRef, newRef) with ref.ParseAt("https://reet.example/writer/demo", "reet.example") and .../renamed.
func TestRenameKeepsHistoryAndShipsTheRenamedFiles(t *testing.T) {
	d, _ := s.DesiredSkillsFor(uid, time.Now().Add(time.Hour)) // before any LibraryFor
	rev, _ := s.PrivateSkillRevisionFor(uid, d.Active[0].Bundle, d.Active[0].Revision)
	md := "" // the Data of the file whose Path is "SKILL.md" in rev.Files
	if d.Active[0].Name != "renamed" || !strings.Contains(md, "name: renamed") {
		t.Fatalf("machines get %s with %q", d.Active[0].Name, md)
	}
	items, _ := s.LibraryFor(uid)
	if h, _ := s.SkillHistoryFor(uid, items[0].ID); len(h) != 3 {
		t.Fatalf("history = %d, want 3 (two as demo, one as renamed)", len(h))
	}
}

func TestPutBackAcrossARenameKeepsTheNewName(t *testing.T) {
	// h[2] is the first version, saved as "demo". RestoreSkillRevisionFor(uid, item, h[2].Revision, h[0].Revision) returns nil;
	// the new head's SKILL.md holds "name: renamed" and "first version".
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/store -run 'TestRenameKeepsHistory|TestPutBackAcrossARename' -count=1`
Expected: FAIL with `machines get renamed with "---\nname: demo...` (scratch run), then `history = 1, want 3`.

- [ ] **Step 3: Implement the rename follow-up in `RenameHostedSkill` and the bundle walk in `store_skill_history.go`**

- `RenameHostedSkill`: after the transaction, when the slug changed, call `s.hostedPrivateSource(userID, renamed)` as
  `SaveHostedSkill` does at `store_hosted.go:292`, with the same handling of its error.
- `SkillHistoryFor`: read the revisions of every bundle tied to the item by a `bundle` alias, the head bundle first
  (`newestFirst` within it), older bundles after it, newest first.
- `RestoreSkillRevisionFor`: look the revision up in those bundles. When it comes from a bundle other than the head's,
  pass its SKILL.md through `renameHostedContent(text, li.Name)` before saving.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RENAME-KEEPS-HISTORY-1.md`, changelog `changelog.d/rename-keeps-history.md`
(`- **Renaming a skill keeps its History**: ...`), then:

```bash
git add internal/store docs/handoffs/log changelog.d
git commit -m "Keep a written skill's history across a rename and ship the renamed files at once"
```

### Task 8: A file reet will not copy can be left out from the Skills page

Closes: the "no way to leave the file out" half of B-4.

**Files:**
- Modify: `internal/store/store_skill_content.go:32,70-80,243-289` (`SkillCopyNeed`, migration, problem, retry)
- Modify: `internal/store/store_remote_import.go:432-441`, `internal/store/store_skill_reports.go:64-71,507-540`
- Modify: `internal/skillfetch/fetch.go:128-131` (`checked`)
- Modify: `internal/api/skill_copies.go:324-355,391-410,418-468`
- Modify: `web/src/lib/api.ts:662,717`, `web/src/lib/skills/skillsPage.ts`, `web/src/lib/skills/SkillRow.svelte:74`
- Test: `internal/api/skill_copies_test.go`, `internal/store/store_skill_content_test.go`,
  `web/src/lib/skills/skillsPage.test.mjs`

**Interfaces:**
- Consumes: the two refused-file sentences of Task 1.
- Produces: column `library_items.copy_skip INTEGER NOT NULL DEFAULT 0` (new; 0 nothing, 1 a file was refused, 2 leave
  refused files out); `(*Store).RetrySkillCopiesFor(uid int64, items []string, withoutBlocked bool) (int, error)`;
  `SkillCopyNeed.WithoutBlocked bool`; `(*Store).SkillCopySkipFor(uid int64, item string) (int, error)` (new);
  `SkillHealth.CanSkipFile bool` (`json:"canSkipFile,omitempty"`); body field
  `withoutBlocked` on `POST /api/v2/skills/retry`; `retrySkill(id: string, withoutBlocked = false)`.

- [ ] **Step 1: Write the failing test**

```go
func TestCopyWithoutARefusedFile(t *testing.T) {
	e := newCopyEnv(t)
	// stubFetcher gains setFiles (new): Fetch then returns the files skillimport.BlockedReason accepts together
	// with a *BlockedError naming the first one it refuses, as skillfetch.checked will.
	e.fetch.setFiles([]skillbundle.ContentFile{
		{Path: "SKILL.md", Data: []byte("---\nname: find-skills\ndescription: d\n---\nbody\n")},
		{Path: "assets/settings.json", Data: []byte("{}")},
	})
	do(t, e.srv, "POST", "/api/skills", `{"input":"`+findSkills+`"}`)
	e.settle()
	if h := e.health(t); h.State != "fetch-failed" || !h.CanSkipFile {
		t.Fatalf("before: %+v", h)
	}
	do(t, e.srv, "POST", "/api/v2/skills/retry", `{"items":["`+e.item(t)+`"],"withoutBlocked":true}`)
	e.settle()
	d, _ := e.st.DesiredSkillsFor(e.uid, time.Now())
	rev, _ := e.st.PrivateSkillRevisionFor(e.uid, d.Active[0].Bundle, d.Active[0].Revision)
	if len(rev.Files) != 1 || rev.Files[0].Path != "SKILL.md" {
		t.Fatalf("files: %+v", rev.Files)
	}
}
```

A store test covers the capture: with `copy_skip = 2` on the item, `RecordRemotePreviewFor` of a preview whose second
file is blocked sets state `approved` and `Excluded == []string{"assets/settings.json"}`.

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestCopyWithoutARefusedFile -count=1`
Expected: does not compile (`h.CanSkipFile undefined`).

- [ ] **Step 3: Implement `withoutBlocked` through the copy path**

- Migration in `migrateSkillContent`, as `origin_ref` is added (`hasColumn`, then `ALTER TABLE`).
- Wherever Task 1 writes a refused-file problem, also set `copy_skip=1` unless it is 2. `skillCopyLandedTx` leaves 2 in
  place, so Update from original leaves the same files out later.
- `RetrySkillCopiesFor(..., true)`: `UPDATE library_items SET copy_skip=2 WHERE ... AND copy_skip=1` before clearing
  the problem. `SkillsNeedingCopyFor` fills `WithoutBlocked` from `copy_skip=2`.
- `skillfetch.checked`: on a `*skillimport.BlockedError`, drop every file whose `skillimport.BlockedReason` is not
  empty and return `Outcome{Err: err, Result: Result{Files: kept, Origin: origin}}`: refused content never leaves the
  fetcher, and a caller that ignores the flag still gets the error. New helper in `skill_copies.go`,
  `withoutBlocked(res skillfetch.Result, err error, allowed bool) (skillfetch.Result, error)` (new): when `allowed`
  and the error is a `BlockedError`, run `skillimport.Select(res.Files, nil)` and return its files and manifest with a
  nil error; otherwise return its arguments. `saveSkillCopy` calls it with `n.WithoutBlocked`, `fetchOriginal` with
  `SkillCopySkipFor(uid, item) == 2`.
- `RecordRemotePreviewFor`: for a `SyncSkillID` request whose item has `copy_skip=2`, take the blocked paths as
  `exclude`; when `p.Allowed(exclude)`, set `r.Excluded`, the digest of `p.Manifest(exclude)` and state `approved`.
  The connector already uploads without `work.Excluded` (`internal/scan/remote_import.go:179-186`).
- Health: `CanSkipFile` is true for a held item with a problem and `copy_skip=1`.
- `SkillRow.svelte`, beside Retry when `row.health.canSkipFile`: a button `Copy without it`,
  `aria-label="Copy <name> without that file"`, same class and 44 px target as Retry; it calls
  `retrySkill(row.id, true)`. States to check: fetch refused, capture refused, after the press (Getting the files).

Not built: reet keeps no list of the files it left out; the Skills page shows the files it holds.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/skillfetch ./internal/api -count=1 && (cd web && npm test)`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SKILL-COPY-WITHOUT-FILE-1.md`, changelog `changelog.d/copy-without-refused-file.md`
(`- **Copy a skill without a file reet refuses**: ...`), then:

```bash
git add internal/store internal/skillfetch internal/api web/src docs/handoffs/log changelog.d
git commit -m "Offer to copy a skill without the files reet will not hold"
```

### Task 9: Scripts keep their executable bit through a public page

Closes: B-8.

**Files:**
- Modify: `internal/store/store_hosted_source.go:8-14`, `internal/api/hosted.go:374-380` (`hostedIndex`)
- Modify: `internal/skillfetch/fetch.go:446-502` (`wellKnown`)
- Test: `internal/store/store_hosted_source_test.go`, `internal/skillfetch/fetch_test.go`, `internal/api/hosted_test.go`

**Interfaces:**
- Consumes: none.
- Produces: `(*Store).PublishedHostedExecutable(username, slug string) ([]string, error)` (new); index field
  `"executable": ["scripts/run.sh"]` in `/.well-known/agent-skills/index.json` entries.

- [ ] **Step 1: Write the failing tests**

```go
// internal/skillfetch/fetch_test.go, with wellKnownServer and a handler like demoHandler whose index entry is
// {"name":"demo","files":["SKILL.md","scripts/run.sh"],"executable":["scripts/run.sh"]}
func TestFetchWellKnownKeepsExecutable(t *testing.T) {
	out, err := f.Fetch(context.Background(), r)
	// want err == nil and exactly the file "scripts/run.sh" with Executable == true
}

// internal/store/store_hosted_source_test.go: ClaimPublishingUsername(uid, "writer"); a machine skill "demo" with an
// executable scripts/run.sh is saved (SaveMachineSkillImportFor, as machineImportFixture builds one) and published
// (PublishSkillFor(uid, item, true)); then
func TestPublishedFilesKeepExecutable(t *testing.T) {
	files, _ := s.PublishedHostedFiles("writer", "demo")
	// want the file "scripts/run.sh" with Executable == true and SKILL.md with false
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/skillfetch ./internal/store -run 'KeepsExecutable|KeepExecutable' -count=1`
Expected: FAIL, `scripts/run.sh Executable=false`.

- [ ] **Step 3: Implement `PublishedHostedExecutable` in `internal/store/store_hosted_source.go`**

- The paths with `executable=1` in the head revision of the page's library item: `publishers` by username,
  `library_aliases` (`kind='hosted'`, `reference=slug`) to the item, `library_items.bundle_id` and `revision_id`,
  then `private_skill_revision_files`, ordered by path. No schema change: the page follows that head, and the
  author's bundle already carries modes forward (`store_hosted_sync.go:83-99`).
- `PublishedHostedFiles` sets `Executable` on those paths. `hostedIndex` adds `"executable"` when the list is not
  empty (a built-in has none).
- `wellKnown`: the index struct gains `Executable []string`; a file whose name is in it is appended with
  `Executable: true`. A name in `executable` that is not in `files` is ignored.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/skillfetch ./internal/api -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/PAGE-KEEPS-EXECUTABLE-1.md`, changelog `changelog.d/page-keeps-executable.md`
(`- **Scripts stay executable when a skill is added from a reet page**: ...`), then:

```bash
git add internal/store internal/skillfetch internal/api docs/handoffs/log changelog.d
git commit -m "Carry executable modes through a published page and its index"
```

### Task 10: A skill added from a page on this reet can be updated, and built-in skills can be added

Closes: B-9, B-16.

**Files:**
- Modify: `internal/api/skill_copies.go:300-304` (`copyHostedSkill`), `:418-436` (`fetchOriginal`)
- Modify: `internal/api/hosted.go:514-523` (`parseSkillInput`)
- Test: `internal/api/skill_copies_hosted_test.go`

**Interfaces:**
- Consumes: `PublishedHostedFiles` with modes (Task 9), not required for this task to pass.
- Produces: new unexported `(*server).hostedPageFiles(username, slug string) ([]skillbundle.ContentFile, error)`
  (new): the built-in's files when `builtinSkill(username, slug)` finds one, else `PublishedHostedFiles`.

- [ ] **Step 1: Write the failing tests**

```go
func TestASkillFromAPageHereFollowsTheAuthorsUpdate(t *testing.T) {
	e := newCopyEnv(t)
	link, bob := publishAsBob(t, e)
	do(t, e.srv, "POST", "/api/skills", `{"input":"`+link+`"}`)
	e.settle()
	sk := store.HostedSkill{Slug: "reet-demo", Content: strings.Replace(hostedDemo, "\n---\n", "\n---\nA new line\n", 1), Published: true}
	if _, err := e.st.SaveHostedSkill(bob, sk); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, e.srv, "GET", "/api/v2/skills/"+e.item(t)+"/original", "")
	if code != 200 || !strings.Contains(body, `"SKILL.md"`) {
		t.Fatalf("%d %s", code, body)
	}
}

func TestABuiltInSkillCanBeAddedFromItsPage(t *testing.T) {
	e := newCopyEnv(t)
	code, body := do(t, e.srv, "POST", "/api/skills", `{"input":"`+e.srv.URL+`/eyupio/reet-api-design"}`)
	e.settle()
	// want code 200 and e.health(t).State not in getting, fetch-failed, copy-failed
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run 'TestASkillFromAPageHere|TestABuiltInSkill' -count=1`
Expected: FAIL: the first with `404 ... This skill has no original link to update from.`, the second with
`published skill not found`.

- [ ] **Step 3: Implement `hostedPageFiles` in `internal/api/skill_copies.go` and use it in three places**

- `copyHostedSkill` calls it in place of `PublishedHostedFiles`.
- `fetchOriginal`: for `r.SourceType == "hosted"`, build the `skillfetch.Result` from `hostedPageFiles` (files,
  `skillbundle.FromContents` manifest, `Origin: r.URL`) and continue as for any other source; `errNoOriginal` stays
  for a skill with no source and for other item types. The comment above the old early return goes.
- `parseSkillInput`: accept the ref when `builtinSkill(username, rf.Slug)` finds it, before asking the store.

The Skills page already shows "Update from original" for `originKind === 'imported'`
(`web/src/lib/skills/SkillDetail.svelte:426`); no web change.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -count=1`
Expected: PASS (`TestOriginalIsRefusedForASkillWithoutALink` unchanged)

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/HOSTED-ORIGINAL-UPDATE-1.md`, changelog `changelog.d/update-from-a-page-here.md`
(`- **Update from original works for skills published on your own reet**: ...`), then:

```bash
git add internal/api docs/handoffs/log changelog.d
git commit -m "Update a skill from its page on this server and accept built-in pages as links"
```

### Task 11: The Library page is gone and its address opens Skills

Closes: B-17, G-8. **Depends on decision D7.** With the other answer the page stays: `canonicalLibraryStatus` calls
`SetSkillStatusFor(uid, []string{id}, status, s.skillNow())`, writes the same Activity event as `skillsSetStatus`
(`internal/api/skills_v2.go:142-182`) and kicks the copy worker; nothing is deleted.

**Files:**
- Delete: `web/src/lib/Library.svelte`, `web/src/lib/libraryView.ts`, `web/src/lib/libraryView.test.mjs`,
  `web/tests/library.e2e.mjs`, `web/tests/library-machine-flow.e2e.mjs`
- Modify: `web/src/App.svelte:67,127,151,225,604,831-832`, `web/src/lib/api.ts:1679-1689`
- Modify: `internal/api/canonical_library.go:16,105-118`, `internal/store/store_canonical_library.go:24,346-363`
- Modify: `internal/api/gaffer_pathways_test.go:308`, `internal/store/store_list_projection_test.go:75`,
  `internal/store/store_canonical_library_test.go:70,92`
- Modify: mocks of `/api/v2/library` in `web/tests/helpers/longtext.mjs:111`, `web/tests/helpers/workspace.mjs:49`,
  `web/tests/control.e2e.mjs:31`
- Test: `web/tests/skills-new.e2e.mjs` (one case)

**Interfaces:**
- Consumes: none. `/library` stays in `internal/webroute/routes.go:12` so the address still serves the app.
- Produces: none; removes `PATCH /api/v2/library/{item}`, `SetLibraryStatusFor`, `ErrLibraryConflict`,
  `setLibraryStatus`, `getLibrary`, `LibraryItem` (web type).

- [ ] **Step 1: Write the failing test**

In `web/tests/skills-new.e2e.mjs`: open `/library`, expect the Skills page heading and `location.pathname === '/skills'`,
and expect no navigation entry named "Library".

- [ ] **Step 2: Run it and see it fail**

Run: `cd web && npm run build`, start a preview on a free port, then
`REET_UI_URL=http://127.0.0.1:N node tests/skills-new.e2e.mjs`
Expected: FAIL, the Library heading is shown.

- [ ] **Step 3: Implement the redirect in `web/src/App.svelte`**

`isSkills` becomes true for `/library` too, and on load `/library` is replaced with `/skills` through
`history.replaceState`. Remove the loader, the navigation entry, the title case and the render branch. On the server,
remove the `PATCH` route, `canonicalLibraryStatus`, `SetLibraryStatusFor` and `ErrLibraryConflict`
(`internal/api/canonical_library.go:80` maps it; that case goes too); the three Go tests call
`SetSkillStatusFor(uid, []string{id}, status, time.Now())`. `GET /api/v2/library` and `GET /api/v2/library/{item}`
stay on the server (whether they go is plan G's route clean-up); the page was their only caller in `web/src`, so the
three test mocks go and each of those suites is run again.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go build ./... && go vet ./... && go test ./internal/store ./internal/api -count=1 && (cd web && npm test)`,
then the browser suites `skills-new` and `control`.
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/LIBRARY-PAGE-RETIRED-1.md`, changelog `changelog.d/library-page-retired.md`
(`- **The Library page is now Skills**: ...`), then:

```bash
git add -A web/src web/tests internal/api internal/store docs/handoffs/log changelog.d
git commit -m "Retire the Library page and open Skills at its address"
```

### Task 12: Export a library with its files and import it on another reet

Closes: B-11. **Depends on decision D8** (the later step). Without it, Task 3's wording is the whole answer.

**Files:**
- Create: `internal/api/library_archive.go` (new), `internal/api/library_archive_test.go` (new)
- Modify: `internal/api/api.go:440-441` (register the two routes beside `POST /api/restore`)
- Modify: `web/src/lib/api.ts` (two functions beside `restoreAll`, line 800), `web/src/lib/Tools.svelte:122-135`

**Interfaces:**
- Consumes: `RestoreSnapshotFor` with `skipped` (Task 3), `kickSkillCopies`, `SetSkillContentFor`.
- Produces: `GET /api/v2/skills/export` (new, `application/gzip`, file name `reet-library.tar.gz`);
  `POST /api/v2/skills/import` (new, body the same archive, limit 256 MiB, reply
  `{"restored": n, "withFiles": n, "skipped": [...]}`); handlers `libraryExport`, `libraryImport` (new);
  `exportLibraryArchive(): Promise<Blob>`, `importLibraryArchive(file: File)` (new).

- [ ] **Step 1: Write the failing test**

```go
func TestALibraryArchiveCarriesFilesToAnotherAccount(t *testing.T) {
	a, b := newCopyEnv(t), newCopyEnv(t)
	do(t, a.srv, "POST", "/api/skills", `{"input":"`+findSkills+`"}`)
	a.settle()
	archive := getBytes(t, a.srv, "/api/v2/skills/export") // (new) helper beside do: GET, returns the raw body
	b.fetch.set("", errors.New("offline"))                  // the other side must not need the link
	code, body := postBytes(t, b.srv, "/api/v2/skills/import", archive) // (new) helper: POST raw bytes
	d, _ := b.st.DesiredSkillsFor(b.uid, time.Now())
	if code != 200 || !strings.Contains(body, `"withFiles":1`) || len(d.Active) != 1 || d.Active[0].Revision == "" {
		t.Fatalf("%d %s desired=%+v", code, body, d)
	}
}
```

A second case: a kept machine skill (no link) with an executable file arrives with its mode and status Archived when it
was Archived.

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestALibraryArchive -count=1`
Expected: FAIL with `404` for the export route.

- [ ] **Step 3: Implement `libraryExport` and `libraryImport` in `internal/api/library_archive.go`**

- Archive: gzip tar with `backup.json` (the `store.Snapshot` of `ExportFor(uid, false)`), and for each live library
  skill with a revision `skills/<name>/<path>` entries (mode 0755 for executable files, else 0644) plus
  `skills/<name>/.reet.json` holding `{"status","origin","originRef"}`.
- Import: read into memory under the limit; run `RestoreSnapshotFor`; then for each `skills/<name>/` group find the
  live item of that name (make one with `SaveLibraryContentFor` and origin kind `restore` when the snapshot had no row,
  as for written and kept skills), save the files with `SetSkillContentFor(uid, item, files,
  store.PrivateSkillOrigin{Kind: "restore"})`, then set the status from `.reet.json`. A group that fails its checks is
  added to `skipped` with its name; the rest go on. Finish with `kickSkillCopies`.
- Paths are checked as the store checks them (`skillbundle.FromContents` refuses unsafe paths); an entry outside
  `backup.json` and `skills/` is ignored.
- `Tools.svelte`: a second export option `Archive with files (.tar.gz)` and, under the restore control, a file input
  that accepts `.tar.gz` and calls `importLibraryArchive`. Message after import:
  `Restored N skills, M with their files.` plus the skipped sentence of Task 3.

Not built: version history (only each skill's current files travel), public pages and their publication state, lists,
tags on skills that the snapshot does not already carry, and scheduled runs of this export.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api ./internal/store -count=1 && (cd web && npm test)`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/LIBRARY-EXPORT-WITH-FILES-1.md`, changelog `changelog.d/library-archive-with-files.md`
(`- **Export your skills with their files**: ...`), then:

```bash
git add internal/api web/src/lib docs/handoffs/log changelog.d
git commit -m "Export a library with its files and import it on another server"
```

## Not planned

- B-10: the two size limits are meant (a public page is served to anyone, a private copy is not), and Publish already
  names the limit a skill is over. Nothing to change.
- B-12: the picker is `web/src/lib/home/SkillPromptPicker.svelte`, which plan D changes under D-3. Two requirements
  for that task: list only skills reet holds a copy of, and include written skills that are not published. Its
  grouping by the retired `used` and `bookmarked` flags is B-13, in plan G.
- B-13, B-18: plan G (one clean-up of retired stages, routes and docs). Task 2 adds one sentence to two docs that G
  then rewrites.
- B-19: closed by the tests in Tasks 1, 2, 3, 6, 7 and 9; no task of its own.

## Self-review

- Every owned finding has a task or a line above: B-1 (1), B-2 (3), B-3 (2), B-4 (1, 8), B-5 (6), B-6 (7), B-7 (5),
  B-8 (9), B-9 (10), B-11 (12), B-14 (4), B-15 (3), B-16 (10), B-17 and G-8 (11), B-19 (tests), L-2 (4); B-10, B-12,
  B-13, B-18 under Not planned.
- Names match between tasks: `ValidateLibrarySkillCopy` (1, 6), the refused-file sentences (1, 8),
  `RestoreSnapshotFor` two-value form (3, 12), `RetrySkillCopiesFor` (1 changes its `DELETE`, 8 its signature),
  `PublishedHostedFiles` (9, 10).
- Order matters for 1 before 6 and 8, 3 before 12. The rest are independent.
- Each Review Focus line names its test and task.
- Checked at `604b8ad`; no file named here differs from `61002e2`. Expected failures were run in scratch tests for
  Tasks 1 (fetch), 2, 3, 4, 6, 7 and 10; those of Tasks 5, 8, 9, 11 and 12 follow from reading only.

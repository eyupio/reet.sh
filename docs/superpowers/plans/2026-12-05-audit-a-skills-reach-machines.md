# Library-to-Machine Skill Reconcile Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every connected machine really gets the library's skills in every agent that can read them, says so truthfully, and never gets stuck or fights over a copy.

**Architecture:** The loop stays as it is: the controller builds one desired state, the connector reconciles four home folders every 5 s and reports back. The tasks close the holes around it: who may download, which folders are made, what the report says about agents and clashes, when an edited copy is replaced, and the capture requests behind Keep. No new folder is written beyond `~/.claude/skills` and `~/.config/opencode/skills`.

**Tech Stack:** Go 1.27 (controller `internal/api`, `internal/store`; connector `internal/scan`), SQLite, Svelte 5 web app (`web/src/lib/sync`).

**Spec:** `docs/superpowers/specs/2026-12-05-machines-skills-setups-audit.md` (findings A-1 to A-5, A-7 to A-15, A-17, A-18, L-3, L-4, H-1 to H-5)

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

1. `REET_AUTH=token`: the machine sends the shared `REET_TOKEN`, not a personal token (Task 1 runs `none` and `token`).
2. A custom `CLAUDE_CONFIG_DIR` or `XDG_CONFIG_HOME`, or a `~/.claude` that is a link into an enrolled project: no
   folder may be made there (Task 3, second test).
3. A database from before the fix that already holds `failed` and `completed` capture rows for one name (Task 2,
   store test).
4. A file dated in the future inside an edited copy (a wrong clock, a restored archive): it must not wait for ever
   (Task 6, second test).
5. A link in an agent's own folder that points at reet's copy: that is not a clash (Task 5, first test).

All test helpers named below exist today: `reconcileSkills`, `skillBundle`, `stubBundles`, `mkdirs`, `symlink`,
`writeSkill`, `entryOf`, `folderDigest`, `homeTree`, `sameTree`, `listBackups`, `reconcileNow`, `newSkillController`,
`enrolledMachine`, `loaded`, `skillCycle`, `e2eFetcher`, `agentTestRequest` (package `scan`); `observationFixture`,
`machineImportFixture`, `reportOf`, `unknownOn`, `syncMachineOf` (package `store`).

---

### Task 1: A machine installs its account's skills in every sign-in mode

Closes: A-1, A-18 (its part). **Depends on decision D6.** With the other answer (accounts only) Step 3 is dropped and
plan G shows the "needs accounts" line on Skills and Sync instead.

**Files:**
- Modify: `internal/api/private_skills.go:16-37` (`privateSkillAccess`)
- Test: `internal/scan/reconcile_e2e_test.go`; `internal/api/private_skills_test.go:156` must keep passing unchanged

**Interfaces:**
- Consumes: `machineRoute(r *http.Request) bool` and `machineAuthenticated` (`internal/api/enrol.go:67-116`),
  `(*store.Store).AuthenticateSyncAgentBuild(uid int64, id, secret, version, commit string) (store.SyncAgent, error)`.
- Produces: `(s *server) machineSkillRequest(r *http.Request) bool` (new). In `none` and `token` modes an enrolled
  machine may call the machine routes behind `privateSkillAccess` (the revision GET, `GET`/`POST
  /api/v2/sync/skill-import` and the four `/api/v2/sync/skill-import/{work,preview,transfer,failure}`), so installing,
  Keep, Archive of a new skill and Use this version work there. Plan G must not hide those four; the browser routes
  `/api/v2/skill-bundles*` and `/api/v2/skill-imports*` stay accounts-only.

- [ ] **Step 1: Write the failing test**

```go
func TestMachinesInstallSkillsWithoutAccounts(t *testing.T) {
	for _, mode := range []api.AuthMode{api.AuthNone, api.AuthToken} {
		t.Run(string(mode), func(t *testing.T) {
			// TestSkillsEndToEnd's controller, made with api.New(st, fetcher, token, api.WithAuthMode(mode), api.WithSkillFetcher(e2eFetcher{}), api.WithSkillClock(settled)),
			// where token is "e2e-owner" in token mode and "" in none mode (REET_TOKEN set to "" too).
			// RunAgent enroll --token e2e-owner --allow-apply --skip-terminal-setup; add find-skills by link with agentTestRequest;
			// wait until st.DesiredSkillsFor lists it (item); one RunAgent run --once.
			if _, err := os.Lstat(filepath.Join(home, ".agents", "skills", "find-skills", "SKILL.md")); err != nil {
				t.Fatal("not installed:", err)
			}
			if h, _ := st.SkillHealthFor(uid, time.Now()); h[item].State != "ok" {
				t.Fatalf("health %+v", h[item])
			}
			if code, _ := agentTestRequest(t, srv.URL, "GET", "/api/v2/skill-bundles", ""); code != 403 {
				t.Fatal("the browser route opened:", code)
			}
		})
	}
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/scan -run TestMachinesInstallSkillsWithoutAccounts -count=1`
Expected: FAIL with "not installed: lstat …/find-skills/SKILL.md: no such file or directory"

- [ ] **Step 3: Implement `machineSkillRequest(r *http.Request) bool` in `internal/api/private_skills.go`**

True when `machineRoute(r)` and either `machineAuthenticated(r)` or `AuthenticateSyncAgentBuild(s.uid(r), …)` accepts
the request's `X-Reet-Agent`, `X-Reet-Agent-Key`, `X-Reet-Version` and `X-Reet-Commit`. In `privateSkillAccess`:
`validAccount := s.uid(r) > 0 && (s.authMode == AuthAccounts || machine)`, and `noToken` is false when `machine`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/scan -run 'TestMachinesInstallSkillsWithoutAccounts|TestSkillsEndToEnd' -count=1 && go test ./internal/api -run 'PrivateSkill|RemoteImport' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-1.md`, changelog `changelog.d/machines-install-in-every-sign-in-mode.md`, then:

```bash
git add internal/api/private_skills.go internal/scan/reconcile_e2e_test.go docs/handoffs/log/RECONCILE-AUDIT-1.md changelog.d/machines-install-in-every-sign-in-mode.md
git commit -m "Let an enrolled machine fetch its skills in every sign-in mode"
```

### Task 2: Keeping a name a second time takes the new copy, and finished file requests stop blocking new ones

Closes: A-3, A-5, A-18 (its part).

**Files:**
- Modify: `internal/store/store_skill_content.go:320-326` (`RequestSkillCaptureFor`),
  `internal/store/store_remote_import.go:225-235` (`CreateRemoteImportFor`), `internal/api/remote_import.go:94`
- Test: `internal/scan/reconcile_e2e_test.go`, `internal/store/store_skill_content_test.go`,
  `internal/store/store_remote_import_test.go`

**Interfaces:**
- Consumes: none.
- Produces: no new names. `machine_import_requests` rows in `completed`, `failed`, `expired` or `cancelled` older than
  30 days are deleted when a request is made; the 128 and 1,024 caps count unfinished rows only.

- [ ] **Step 1: Write the failing tests**

```go
// internal/scan/reconcile_e2e_test.go
func TestKeepAgainAfterDeleteTakesTheNewCopy(t *testing.T) {
	// Accounts-mode controller and one enrolled machine as in TestSkillsEndToEnd. Write ~/.agents/skills/cq ("First version."), cycle,
	// POST /api/v2/skills/new {"names":["cq"],"action":"keep"}, cycle until DesiredSkillsFor lists cq (first); POST /api/v2/skills/delete
	// with that id; three cycles; write cq again ("Second, different version."); Keep again; eight cycles (second).
	if second == "" {
		t.Fatal("the second Keep never got the machine's files")
	}
	if needs, _ := st.SkillsNeedingCopyFor(uid); len(needs) != 0 {
		t.Fatalf("still copying: %+v", needs)
	}
}

// internal/store/store_skill_content_test.go (Review Focus 3)
func TestCaptureIgnoresFinishedRequestsOfAnEarlierItem(t *testing.T) {
	// TestMachineCaptureReusesTheSkillsBundle's set-up up to KeepNewSkillsFor (k). Before asking, insert two rows into machine_import_requests
	// whose data has "syncSkillId":"local/demo": one in state failed, one in state completed.
	if err := s.RequestSkillCaptureFor(uid, k.Item, k.AgentID, k.Folder+"/"+k.Name); err != nil {
		t.Fatal(err)
	}
	// exactly one row for local/demo is in state queued; the completed row is gone; the failed row is still there
}

// internal/store/store_remote_import_test.go
func TestFinishedFileRequestsDoNotCountAgainstTheCap(t *testing.T) {
	// observationFixture(t) and ClaimRemoteImportFor as remoteImportFixture does; insert 128 completed rows made today and one failed row made 31 days ago.
	if _, err := s.CreateRemoteImportFor(uid, RemoteImportCreate{RequestKey: "remote_after_history_0001", AgentID: a.ID, EnvironmentID: env, Name: "demo"}); err != nil {
		t.Fatal(err) // was ErrRemoteImportCapacity
	}
	// the 31-day-old row is gone; the 128 rows of today remain
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/scan -run TestKeepAgainAfterDelete -count=1; go test ./internal/store -run 'TestCaptureIgnoresFinished|TestFinishedFileRequests' -count=1`
Expected: FAIL with "the second Keep never got the machine's files", no queued row, and `ErrRemoteImportCapacity`

- [ ] **Step 3: Change the two store functions and the message**

`RequestSkillCaptureFor`: at line 320 the item has no content (`revision == ""`), so a `completed` row for its
`$.syncSkillId` belongs to an earlier item kept under the same name: delete those rows, and drop `'completed'` from
the first `SUM`. `CreateRemoteImportFor`: before the count, delete this user's rows `WHERE state IN
('completed','failed','expired','cancelled') AND created_at<now()-30 days`; count only `state IN
('queued','previewing','reviewing','approved','uploading')`. Message at `remote_import.go:94`: "Too many file requests
are still waiting on your machines. Wait for them to finish or cancel some, then try again."

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store -run 'Capture|RemoteImport|Copy' -count=1 && go test ./internal/scan -run 'TestKeepAgain|TestSkillsEndToEnd|RemoteImport' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-2.md`, changelog `changelog.d/keep-again-takes-the-new-copy.md`, then:

```bash
git add internal/store internal/api/remote_import.go internal/scan/reconcile_e2e_test.go docs/handoffs/log/RECONCILE-AUDIT-2.md changelog.d/keep-again-takes-the-new-copy.md
git commit -m "Ask a machine again for a name it was asked for before"
```

### Task 3: reet makes the skills folder of Claude Code and OpenCode when the agent is on the machine

Closes: A-2, A-18 (its part). **Depends on decision D3.** With the other answer this task is dropped and Task 4's line
for Claude Code reads "No ~/.claude/skills on this machine. Make that folder to give Claude Code your skills."

**Files:**
- Modify: `internal/scan/reconcile_roots.go:10-19, 37-60`, `internal/scan/reconcile.go:115, 440-447, 573-589`,
  `docs/sync-skills-between-machines.md:63`
- Test: `internal/scan/reconcile_test.go`

**Interfaces:**
- Consumes: none.
- Produces: `customConfigRoots(home string) map[string]string` (new): `CLAUDE_CONFIG_DIR` or `XDG_CONFIG_HOME` → the
  folder it names, only when that is absolute and not the usual one (the loop at `reconcile_roots.go:38-43`, which now
  calls it). `managedRoot.agentHome bool` (new). `(r *reconciler) makeFolder(f *folderRun) error` (new).

- [ ] **Step 1: Write the failing tests**

```go
func TestReconcileMakesTheFolderOfAnInstalledAgent(t *testing.T) {
	home := t.TempDir()
	mkdirs(t, home, ".claude", ".config/opencode", ".cursor")
	a, aFiles := skillBundle(t, "alpha", "first")
	stub := &stubBundles{files: map[string][]skillbundle.ContentFile{"alpha": aFiles}}
	rep, _ := reconcileSkills(context.Background(), home, store.DesiredState{Version: "v1", Active: []store.DesiredSkill{a}}, map[string]string{}, stub.fetch, reconcileNow)
	for _, folder := range []string{"~/.agents/skills", "~/.claude/skills", "~/.config/opencode/skills"} {
		if e := entryOf(t, rep, folder, "alpha"); e.State != "installed" {
			t.Fatalf("%s: %+v", folder, e)
		}
	}
	if got := folderDigest(t, filepath.Join(home, ".claude", "skills", "alpha")); got != a.Digest {
		t.Fatal("Claude's copy is not reet's")
	}
	if target, err := os.Readlink(filepath.Join(home, ".config", "opencode", "skills", "alpha")); err != nil || target != "../../../.agents/skills/alpha" {
		t.Fatal(target, err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".cursor", "skills")); !os.IsNotExist(err) {
		t.Fatal("~/.cursor/skills was made")
	}
}

func TestReconcileMakesNoFolderForACustomConfigRoot(t *testing.T) { // Review Focus 2
	// (a) same home, CLAUDE_CONFIG_DIR=<home>/custom-claude and XDG_CONFIG_HOME=<home>/xdg: after the pass neither ~/.claude/skills nor
	//     ~/.config/opencode/skills exists and the report's only alpha entry is ~/.agents/skills.
	// (b) ~/.claude is a link to <home>/work/app/.claude; reconcileWith(..., reconcileOptions{unmanaged: []string{<home>/work/app}}): <home>/work/app/.claude/skills is not made.
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/scan -run 'TestReconcileMakesTheFolderOfAnInstalledAgent|TestReconcileMakesNoFolderForACustomConfigRoot' -count=1`
Expected: the first FAILS (no `~/.claude/skills` entry in the report); the second passes already and must keep passing

- [ ] **Step 3: Implement**

`managedRoots` sets `agentHome` for `claude` and `opencode` only, when the parent of the skills folder (`~/.claude`,
`~/.config/opencode`) is a directory and `customConfigRoots(home)` has no entry for that agent's variable
(`CLAUDE_CONFIG_DIR` for claude, `XDG_CONFIG_HOME` for opencode). The case at `reconcile.go:115` becomes
`root.handled() || !root.skip && (f.rel == sharedSkillsDir || root.agentHome)`. Move the "make the folder where the
pass planned it" block (`reconcile.go:573-589`) into `makeFolder`; `stage` calls it, and the linked branch
(`reconcile.go:440`) calls it before `r.writable(f)` when `f.real == ""`. `~/.cursor/skills` is still used only when it
exists. Doc line 63: "Reet manages `~/.agents/skills`, creating it when needed. It also makes `~/.claude/skills` when
`~/.claude` is there and `~/.config/opencode/skills` when `~/.config/opencode` is there, and uses `~/.cursor/skills`
only when that folder already exists."

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/scan -run 'Reconcile|AgentCycle|SkillInventory' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-3.md`, changelog `changelog.d/claude-and-opencode-folders-are-made.md`, then:

```bash
git add internal/scan docs/sync-skills-between-machines.md docs/handoffs/log/RECONCILE-AUDIT-3.md changelog.d/claude-and-opencode-folders-are-made.md
git commit -m "Make the skills folder of an installed Claude Code or OpenCode"
```

### Task 4: The Sync page says which agents each machine's skills reach

Closes: A-9, H-2, H-4. **Depends on decision D3.** With the other answer only the Claude Code sentence changes (see Task 3).

**Files:**
- Create: `internal/store/store_skill_reach.go` (new), `internal/store/store_skill_reach_test.go` (new)
- Modify: `internal/store/store_skill_reports.go:28-31, 106, 204` (`SkillReport.Notes`, column `notes` on
  `machine_skill_reports`, added the way `migrateSyncAgents` adds a column at `store_sync_control.go:82-86`),
  `internal/store/store_sync_machines.go:25-38, 76-188`, `internal/scan/reconcile_agent.go:42, 226-318, 372-418`,
  `web/src/lib/api.ts:723`, `web/src/lib/sync/syncPage.ts`, `web/src/lib/sync/SyncPage.svelte:175-185`
- Test: `internal/store/store_sync_machines_test.go`, `internal/scan/reconcile_test.go`,
  `web/src/lib/sync/syncPage.test.mjs`, `web/tests/sync-page.e2e.mjs`

**Interfaces:**
- Consumes: `customConfigRoots` from Task 3 (make it here if Task 3 was dropped);
  `machine_agent_models.agent_version` for tool `antigravity` (`internal/store/store_models.go:49`).
- Produces: `store.SkillReport.Notes []string` (new; codes `custom-claude-config-dir`, `custom-xdg-config-home`; an
  older controller ignores it, an older connector sends none). `type SkillReach struct{ Tool, Label, State, Note string }`
  (new; JSON `tool`, `label`, `state`, `note`; State is `reached`, `partly` or `not`).
  `skillReach(written map[string]bool, notes []string, agyVersion string) []SkillReach` (new).
  `SyncMachine.Reach []SkillReach` (`json:"reach"`). `store.SkillFoldersReadBy(tool string) []string` (new), for plan
  D's session picker. Web: `reachText(reach: SkillReach[]): { reaches: string; notes: string[] }` (new).

The table `skillReach` holds, in this order (a folder is "written" when the machine reported an installed or edited
skill in it):

| Tool, label | Reads | Result |
| --- | --- | --- |
| `claude`, Claude Code | `~/.claude/skills` | reached when written. Else `not`: "No ~/.claude/skills on this machine." With `custom-claude-config-dir`: "Claude Code here reads the folder CLAUDE_CONFIG_DIR names, which reet leaves alone." |
| `codex` Codex, `cline` Cline, `copilot` Copilot, `pi` Pi | `~/.agents/skills` | reached when written |
| `cursor`, Cursor | `~/.cursor/skills`, `~/.agents/skills` | reached when either is written |
| `opencode`, OpenCode | `~/.config/opencode/skills`, `~/.agents/skills` | reached when the first is written and there is no `custom-xdg-config-home`. `partly` when only the second is: "OpenCode chats started by reet read only ~/.config/opencode/skills, which is not on this machine. OpenCode in a terminal gets your skills." `partly` with the note code: "OpenCode chats started by reet read $XDG_CONFIG_HOME/opencode/skills here, which reet does not write. OpenCode in a terminal gets your skills." |
| `antigravity`, Antigravity | `~/.agents/skills` | version known and below 1.5.16: `not`, "Needs AGY 1.5.16 or newer; this machine has <version>." Version unknown: `reached`, "With AGY 1.5.16 or newer." Otherwise reached |

- [ ] **Step 1: Write the failing tests**

```go
// internal/store/store_skill_reach_test.go
func TestSkillReachSaysWhichAgentsGetTheLibrary(t *testing.T) {
	all := map[string]bool{"~/.agents/skills": true, "~/.claude/skills": true, "~/.config/opencode/skills": true}
	got := skillReach(all, nil, "1.5.0")
	// claude, codex, cline, copilot, pi, cursor, opencode: State "reached", Note ""
	// antigravity: State "not", Note "Needs AGY 1.5.16 or newer; this machine has 1.5.0."
	got = skillReach(map[string]bool{"~/.agents/skills": true}, []string{"custom-xdg-config-home"}, "")
	// claude: "not", "No ~/.claude/skills on this machine."
	// opencode: "partly", "OpenCode chats started by reet read $XDG_CONFIG_HOME/opencode/skills here, which reet does not write. OpenCode in a terminal gets your skills."
	// antigravity: "reached", "With AGY 1.5.16 or newer."
	if skillReach(nil, nil, "") != nil {
		t.Fatal("a machine with no skills has no reach to show")
	}
}

// internal/store/store_sync_machines_test.go
func TestSyncMachinesCarryReachFromAReportWithoutNotes(t *testing.T) {
	// one machine; reportOf with store.SkillReportEntry{Folder: "~/.agents/skills", Name: "alpha", State: "installed", Digest: d} and no Notes
	// syncMachineOf(...).Reach has codex "reached" and claude "not"
}
```

```js
// web/src/lib/sync/syncPage.test.mjs
test('a machine says which agents its skills reach', () => {
  const reach = [{ tool: 'claude', label: 'Claude Code', state: 'reached', note: '' }, { tool: 'codex', label: 'Codex', state: 'reached', note: '' },
    { tool: 'antigravity', label: 'Antigravity', state: 'not', note: 'Needs AGY 1.5.16 or newer; this machine has 1.5.0.' }]
  assert.deepEqual(reachText(reach), { reaches: 'Reaches Claude Code and Codex.', notes: ['Antigravity: Needs AGY 1.5.16 or newer; this machine has 1.5.0.'] })
  assert.deepEqual(reachText([]), { reaches: '', notes: [] })
})
```

Also in `internal/scan/reconcile_test.go`: `TestAgentCycleReportsCustomConfigRoots`: with `XDG_CONFIG_HOME` set to
another folder, `srv.lastReport(t).Notes` equals `[]string{"custom-xdg-config-home"}`.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/store -run 'TestSkillReach|TestSyncMachinesCarryReach' -count=1; (cd web && node --test src/lib/sync/syncPage.test.mjs)`
Expected: FAIL (undefined `skillReach`; `reachText` is not a function)

- [ ] **Step 3: Implement**

Connector: `reconcileAgentSkills` and `skillInventory`'s caller set `Notes` from `customConfigRoots(c.Home)`;
`capSkillReport` keeps them. Controller: `RecordSkillReportFor` stores the codes comma-joined in `notes`;
`SyncMachinesFor` reads the written folders (`SELECT DISTINCT agent_id,folder FROM machine_skills WHERE user_id=? AND
state IN ('installed','edited')`), the notes and the Antigravity version, and fills `Reach` for machines that follow
the library. Compare the version by its first three numbers (`fmt.Sscanf(v, "%d.%d.%d", …)`). Web: under the machine's
health line, for states `ok`, `installing`, `updating` and `failed`, one `<p class="why">` with `reaches` and one
`<ul class="why">` of `notes`; nothing when `reach` is empty. Check 390 px and desktop, light and dark, with a long
note wrapping.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store -run 'Skill|SyncMachines' -count=1 && go test ./internal/scan -run 'AgentCycle|SkillReport' -count=1 && (cd web && node --test src/lib/sync/syncPage.test.mjs)` and the browser suite `web/tests/sync-page.e2e.mjs`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-4.md`, changelog `changelog.d/sync-says-which-agents-get-skills.md`, then:

```bash
git add internal/store internal/scan web/src/lib/api.ts web/src/lib/sync web/tests/sync-page.e2e.mjs docs/handoffs/log/RECONCILE-AUDIT-4.md changelog.d/sync-says-which-agents-get-skills.md
git commit -m "Say on Sync which agents a machine's skills reach"
```

### Task 5: A copy in an agent's own folder that hides or doubles a library skill is reported, and nothing is written to Claude Code's reserved `synced`

Closes: L-4, H-1, H-3 (the report). Stands with either answer to D3.

**Files:**
- Modify: `internal/scan/reconcile.go:25-30, 76-121, 290-344`, `docs/sync-skills-between-machines.md:65`
- Test: `internal/scan/reconcile_test.go`

**Interfaces:**
- Consumes: `r.shared`, `r.sharedReal`, `samePath`, `resolvePath`, `skillEntries`, `skillKey`, `r.add`, `r.fail`.
- Produces: `ownFolders` (new): `.codex/skills`, `.pi/agent/skills`, `.gemini/config/skills`, `.copilot/skills`, never
  written. `(r *reconciler) ownCopies(home string, active []store.DesiredSkill)` (new) adds one `failed` entry per
  clash, under the folder's `~/` label. `reservedSkillName(rel, name string) bool` (new): `.claude/skills` and `synced`.

The sentences (`<name>` is the skill's name):
- Codex: "Codex has its own copy in ~/.codex/skills, so it lists this skill twice and $<name> stops working. Delete that copy; reet does not change ~/.codex/skills."
- Pi: "Pi has its own copy in ~/.pi/agent/skills and uses it instead of your library's. Delete that copy; reet does not change ~/.pi/agent/skills."
- Antigravity: "Antigravity has its own copy in ~/.gemini/config/skills and uses it instead of your library's. Delete that copy; reet does not change ~/.gemini/config/skills."
- Copilot: "Copilot has its own copy in ~/.copilot/skills and may use it instead of your library's. Delete that copy; reet does not change ~/.copilot/skills."
- `synced`: "Claude Code keeps the folder name synced for itself and never loads a skill from it, so reet does not write it to ~/.claude/skills. Rename the skill to give it to Claude Code."

- [ ] **Step 1: Write the failing tests**

```go
func TestReconcileReportsACopyInAnAgentsOwnFolder(t *testing.T) {
	home := t.TempDir()
	writeSkill(t, filepath.Join(home, ".codex", "skills", "alpha"))
	writeSkill(t, filepath.Join(home, ".pi", "agent", "skills", "Alpha"))
	mkdirs(t, home, ".gemini/config/skills")
	symlink(t, filepath.Join("..", "..", "..", ".agents", "skills", "alpha"), filepath.Join(home, ".gemini", "config", "skills", "alpha")) // Review Focus 5
	// homeTree of .codex, .pi and .gemini before; one pass with alpha Active
	if e := entryOf(t, rep, "~/.codex/skills", "alpha"); e.State != "failed" || e.Detail != "Codex has its own copy in ~/.codex/skills, so it lists this skill twice and $alpha stops working. Delete that copy; reet does not change ~/.codex/skills." {
		t.Fatalf("%+v", e)
	}
	if e := entryOf(t, rep, "~/.pi/agent/skills", "alpha"); e.State != "failed" || !strings.HasPrefix(e.Detail, "Pi has its own copy") {
		t.Fatalf("%+v", e)
	}
	// no entry has Folder "~/.gemini/config/skills"; sameTree for the three folders
}

func TestReconcileNeverWritesSyncedIntoClaudesFolder(t *testing.T) {
	home := t.TempDir()
	writeSkill(t, filepath.Join(home, ".claude", "skills", "synced", "abc")) // Claude Code's own synced skills
	// pass 1: "synced" Active; pass 2: Remove [{Name: "synced", Reason: "archived"}]
	// pass 1: ~/.agents/skills/synced installed; the ~/.claude/skills entry is State "failed" with the synced sentence
	// after both passes ~/.claude/skills/synced/abc/SKILL.md is unchanged and ~/.claude/.reet-backups does not exist
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/scan -run 'TestReconcileReportsACopyInAnAgentsOwnFolder|TestReconcileNeverWritesSynced' -count=1`
Expected: FAIL (no `~/.codex/skills` entry; `~/.claude/skills/synced` moved into a backup)

- [ ] **Step 3: Implement**

`ownCopies` runs at the end of `reconcileWith`, after the four folders: for each Active name with an entry in an own
folder (matched with `skillKey`), skip it when `samePath(resolvePath(entry), filepath.Join(r.sharedReal, r.shared[key]))`,
else `r.add(label, a.Name, "failed", "", sentence, "")`. It only reads. In `folder`, a `reservedSkillName` is failed
with the sentence for an Active skill, skipped for a removal and never listed as unknown. Doc line 65 gains: "A copy
of a library skill in an agent's own folder (`~/.codex/skills`, `~/.pi/agent/skills`, `~/.gemini/config/skills`,
`~/.copilot/skills`) is reported on Sync; reet never changes those folders."

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/scan -run 'Reconcile|AgentCycle' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-5.md`, changelog `changelog.d/own-folder-copies-are-reported.md`, then:

```bash
git add internal/scan docs/sync-skills-between-machines.md docs/handoffs/log/RECONCILE-AUDIT-5.md changelog.d/own-folder-copies-are-reported.md
git commit -m "Report a copy in an agent's own folder that hides a library skill"
```

### Task 6: An edited copy is replaced once it has been still for a minute, and one that keeps changing waits for Retry

Closes: A-4, A-18 (its part).

**Files:**
- Modify: `internal/scan/reconcile.go:396-437` (`activeSkill`), `internal/scan/reconcile_backoff.go`,
  `docs/sync-skills-between-machines.md:71`
- Test: `internal/scan/reconcile_test.go`

**Interfaces:**
- Consumes: `waitKey`, `endWaits`, `forgetWaits`, `r.fail`.
- Produces: `const editSettle = time.Minute` (new); `editReplaced` (new; per `waitKey`, the digest reet put back over
  an edit, in memory like `installBackoffs`, cleared by `endWaits` and `forgetWaits`);
  `(r *reconciler) editWait(f *folderRun, a store.DesiredSkill, name string) (string, bool)` (new);
  `newestChange(dir string) time.Time` (new; newest `ModTime` of the folder and everything in it, links not followed).

The sentences:
- "Changed on this machine less than a minute ago. reet replaces it with your library's copy once it has been still for a minute."
- "Changed again on this machine after reet replaced it. Press Retry to replace it once more (the changed copy is backed up first), or stop whatever writes into this skill's folder."

- [ ] **Step 1: Write the failing tests**

```go
func TestReconcileLeavesACopyThatKeepsChanging(t *testing.T) {
	// install alpha; then three times: write output/result.json into ~/.agents/skills/alpha and run a pass (same installed map, reconcileNow)
	// pass 1: entry "edited" with a backup. Passes 2 and 3: State "failed", Detail == the second sentence, output/result.json still in the live copy
	if listed, _ := listBackups(home); len(listed) != 1 {
		t.Fatalf("%d backups, want 1", len(listed))
	}
	endWaits(home, []string{"alpha"}) // Retry
	// pass 4: "edited" again; two backups
}

func TestReconcileWaitsForAnEditToSettle(t *testing.T) {
	// install alpha; change its SKILL.md and os.Chtimes it to reconcileNow.Add(-10*time.Second)
	// pass at reconcileNow: State "failed", Detail == the first sentence, the change still in place, no backup
	// pass at reconcileNow.Add(2*time.Minute): "edited" with a backup
	// Review Focus 4: change beta, os.Chtimes to reconcileNow.Add(24*time.Hour); the pass at reconcileNow replaces it at once
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/scan -run 'TestReconcileLeavesACopyThatKeepsChanging|TestReconcileWaitsForAnEditToSettle' -count=1`
Expected: FAIL with "3 backups, want 1" and an `edited` entry where `failed` is wanted

- [ ] **Step 3: Implement**

In the loop at `reconcile.go:398`, before `r.backup`, for a copy that is an edit (the test at line 430): `editWait`
returns the first sentence when `0 <= r.now.Sub(newestChange(path)) < editSettle`, the second when `editReplaced` holds
`a.Digest` for this key; then `r.fail(f.label, f.rel, a, sentence, "")` and return. After a successful install that
replaced an edit, record `editReplaced[key] = a.Digest`. A modification time after `r.now` never waits. Doc line 71
gains the two rules in one sentence each.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/scan -run 'Reconcile|AgentCycle' -count=1`
Expected: PASS (existing edit tests write files after the fixed `reconcileNow`, so they are replaced at once)

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-6.md`, changelog `changelog.d/edited-copy-settles-before-replace.md`, then:

```bash
git add internal/scan docs/sync-skills-between-machines.md docs/handoffs/log/RECONCILE-AUDIT-6.md changelog.d/edited-copy-settles-before-replace.md
git commit -m "Wait for an edited copy to settle and stop replacing one that keeps changing"
```

### Task 7: A second connector on one home folder leaves its skills alone

Closes: A-7, A-18 (its part).

**Files:**
- Modify: `internal/scan/reconcile_agent.go:226-318`, `internal/store/store_skill_reports.go:27, 201, 451`,
  `internal/store/store_sync_machines.go:25-38, 99`, `web/src/lib/api.ts:723`, `web/src/lib/sync/SyncPage.svelte:180-181`
- Test: `internal/scan/reconcile_test.go`, `internal/store/store_sync_machines_test.go`, `web/tests/sync-page.e2e.mjs`

**Interfaces:**
- Consumes: `skillInventory` (the report a machine sends when it may not write).
- Produces: `homeOwner(home, config string) (ours bool, err error)` (new): reads `~/.agents/.reet-owner` (new file, one
  line: the settings file of the connector that keeps this home); writes `config` when the file is missing, names
  `config`, or names a settings file that no longer exists; false when it names another file that exists.
  `SkillReport.Blocked` value `"other-enrolment"` (new). `SyncMachine.Blocked string` (`json:"blocked"`, new).

- [ ] **Step 1: Write the failing test**

```go
func TestAgentCycleLeavesAHomeAnotherEnrolmentKeeps(t *testing.T) {
	srv := newSkillController(t)
	config := enrolledMachine(t, srv.URL)
	home := loaded(t, config).Home
	other := filepath.Join(t.TempDir(), "agent.json") // a second connector's settings file, present on disk
	// write other ("{}"), mkdirs(t, home, ".agents"), write other+"\n" to ~/.agents/.reet-owner; serve alpha and set it Active
	if err := skillCycle(t, config); err != nil {
		t.Fatal(err)
	}
	if rep := srv.lastReport(t); rep.Blocked != "other-enrolment" {
		t.Fatalf("report %+v", rep)
	}
	// ~/.agents/skills/alpha does not exist
	// os.Remove(other); skillCycle again: alpha is installed and ~/.agents/.reet-owner holds config
}
```

In `internal/store/store_sync_machines_test.go`: a report with `Blocked: "other-enrolment"` gives `State == "blocked"`
and `Blocked == "other-enrolment"`.

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/scan -run TestAgentCycleLeavesAHomeAnotherEnrolmentKeeps -count=1`
Expected: FAIL with a report whose `Blocked` is ""

- [ ] **Step 3: Implement**

`reconcileAgentSkills` calls `homeOwner(c.Home, config)` when `c.AllowApply`; when not ours it sends
`skillInventory`'s report with `Blocked = "other-enrolment"` and changes nothing. The controller accepts the value
beside `allow-apply` and `locked` in the three places and returns it on the machine. `SyncPage.svelte:181`, for
`m.blocked === 'other-enrolment'`: "Another reet connector on {m.host} already keeps this home folder's skills in step
with a library, so this one leaves them alone. Stop one of the two there, then remove its machine here."

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/scan -run 'AgentCycle' -count=1 && go test ./internal/store -run 'SyncMachines|SkillReport' -count=1` and `web/tests/sync-page.e2e.mjs`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-7.md`, changelog `changelog.d/one-connector-per-home.md`, then:

```bash
git add internal/scan internal/store web/src/lib/api.ts web/src/lib/sync/SyncPage.svelte web/tests/sync-page.e2e.mjs docs/handoffs/log/RECONCILE-AUDIT-7.md changelog.d/one-connector-per-home.md
git commit -m "Keep a second connector from fighting over one home folder's skills"
```

### Task 8: The page says why a copy could not be read

Closes: A-8.

**Files:**
- Modify: `internal/skillbundle/manifest.go` (add `IssueWords`), `internal/scan/reconcile_copies.go:14-50`,
  `internal/scan/reconcile.go:432-434`, `internal/store/store_skill_content.go:327-329`
- Test: `internal/skillbundle/manifest_test.go`, `internal/scan/reconcile_test.go` (also the expectation at line 2652),
  `internal/store/store_skill_content_test.go`

**Interfaces:**
- Consumes: `remoteImportFailure` (`internal/store/store_skills_page.go:475-482`), `content_observation_scopes.skills`.
- Produces: `skillbundle.IssueWords(code, path string) string` (new); `copyDigest.why string` (new).

`IssueWords` returns: `symlink` "it holds a link at <path>" ("it holds a link" when `path` is empty or ".");
`special_file` "<path> is not a regular file" ("it holds something that is not a regular file" without a path);
`file_limit` "it holds more than 256 files"; `byte_limit` "it is larger than 8 MiB"; `entry_limit` "it holds more
than 1,024 files and folders"; `depth_limit` "its folders go more than 32 deep"; `skill_manifest_missing` "it has no
SKILL.md"; anything else "it could not be read (<code>)".

- [ ] **Step 1: Write the failing tests**

```go
// internal/scan/reconcile_test.go
func TestReconcileSaysWhyACopyCouldNotBeRead(t *testing.T) {
	// install alpha; add the link docs/latest -> /etc inside ~/.agents/skills/alpha, dated two minutes before reconcileNow (Task 6 does not wait)
	if e := entryOf(t, rep, "~/.agents/skills", "alpha"); e.State != "edited" || e.Detail != "reet could not read this copy: it holds a link at docs/latest" {
		t.Fatalf("%+v", e)
	}
}

// internal/store/store_skill_content_test.go
func TestCaptureProblemSaysWhy(t *testing.T) {
	// TestMachineCaptureReusesTheSkillsBundle's set-up; record a content observation whose agents scope lists demo with Issues ["symlink"];
	// three times: RequestSkillCaptureFor, then FailRemoteImportFor(..., "capture_failed"); then RequestSkillCaptureFor once more
	// library_items.copy_problem == "<host> did not send its files after 3 tries: reet couldn't read it (it holds a link)"
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/scan -run TestReconcileSaysWhyACopyCouldNotBeRead -count=1; go test ./internal/store -run TestCaptureProblemSaysWhy -count=1`
Expected: FAIL with Detail "reet could not read this copy" and a problem that ends at "3 tries"

- [ ] **Step 3: Implement**

`readCopyDigest` sets `why` from the first manifest issue; `reconcile.go:433` writes "reet could not read this copy: "
plus it. `RequestSkillCaptureFor`'s problem at line 328 gains ": " and `remoteImportFailure` of the newest failed
row's `$.error` for that `syncSkillId`; when that code is `capture_failed`, add in brackets `IssueWords(code, "")` of
the first issue the machine's content observation holds for that folder's agent and the skill's name.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/skillbundle ./internal/scan -run 'Issue|Reconcile|AgentCycle' -count=1 && go test ./internal/store -run 'Capture|Copy' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-8.md`, changelog `changelog.d/unreadable-copy-says-why.md`, then:

```bash
git add internal/skillbundle internal/scan internal/store docs/handoffs/log/RECONCILE-AUDIT-8.md changelog.d/unreadable-copy-says-why.md
git commit -m "Say why a copy on a machine could not be read"
```

### Task 9: Content observations cover every folder, not only the first

Closes: L-3.

**Files:**
- Modify: `internal/scan/content_observations.go:88-160`
- Test: `internal/scan/content_observations_test.go`

**Interfaces:**
- Consumes: `homeDirs`, `within` (`internal/scan/reconcile_roots.go:133`).
- Produces: no new exported names.

- [ ] **Step 1: Write the failing test**

```go
func TestObservationFollowsReetsOwnLinksAndChargesNothingForAnUnopenedRoot(t *testing.T) {
	home := t.TempDir()
	writeSkill(t, filepath.Join(home, ".agents", "skills", "alpha"))
	mkdirs(t, home, ".claude/skills")
	symlink(t, filepath.Join("..", "..", ".agents", "skills", "alpha"), filepath.Join(home, ".claude", "skills", "alpha"))
	// nine skills <home>/elsewhere/s-0..8, each linked from ~/.claude/skills (links that lead out of the skills folders); one real skill ~/.claude/skills/zeta
	r := collectContentObservations(context.Background(), agentConfig{Home: home}, contentobs.Grant{ScanID: strings.Repeat("a", 48)})
	// claude scope: alpha Complete with the Digest the agents scope gives alpha; the nine s-N have Issues ["root_not_regular_directory"]; zeta is Complete
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/scan -run TestObservationFollowsReetsOwnLinks -count=1`
Expected: FAIL (alpha has `root_not_regular_directory`; zeta has `scan_limit`)

- [ ] **Step 3: Implement**

Before `skillbundle.Scan` (line 141): when the skill's folder is a link whose target, resolved with
`filepath.EvalSymlinks`, lies `within` one of the home skills folders in `homeDirs`, scan the target. After the scan,
refund the whole reservation (`remaining += allowance + 1`) when the scan ended at the root without opening a file
(the only issue has path "." and code `root_not_regular_directory`, `root_unavailable`, `root_missing` or
`platform_unsupported`). Other failed scans keep their charge.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/scan -run Observation -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-9.md`, changelog `changelog.d/content-checks-cover-every-folder.md`, then:

```bash
git add internal/scan/content_observations.go internal/scan/content_observations_test.go docs/handoffs/log/RECONCILE-AUDIT-9.md changelog.d/content-checks-cover-every-folder.md
git commit -m "Read linked skill folders and stop charging the scan budget for unopened ones"
```

### Task 10: Machines list the skills in Pi's, Antigravity's and Copilot's own folders

Closes: H-3 (the read-only scan).

**Files:**
- Modify: `internal/scan/scan.go:43-49` (`homeDirs`), `internal/contentobs/protocol.go:71-78` (`ValidScope`),
  `internal/api/skill_reconcile.go:39-42` (`scanHomeAgents`), `internal/store/store.go:1147-1165` (`AgentLabel`),
  `web/src/lib/machines.ts:4`, `web/src/lib/MachineSkillImports.svelte:26`
- Test: `internal/scan/scan_test.go`, `internal/contentobs/protocol_test.go`, `internal/api/skill_reconcile_test.go`

**Interfaces:**
- Consumes: none.
- Produces: scan agents `pi` (`.pi/agent/skills`), `antigravity` (`.gemini/config/skills`) and `copilot`
  (`.copilot/skills`), read-only like `codex`. Labels: Go "Pi", "Antigravity", "Copilot"; web "Pi (scan only)",
  "Antigravity (scan only)", "Copilot (scan only)".

- [ ] **Step 1: Write the failing tests**

```go
// internal/scan/scan_test.go
func TestCollectReadsAgentsOwnFolders(t *testing.T) {
	home := t.TempDir()
	for _, dir := range []string{".pi/agent/skills", ".gemini/config/skills", ".copilot/skills"} {
		writeSkill(t, filepath.Join(home, filepath.FromSlash(dir), "mine"))
	}
	got := map[string][]string{}
	for _, env := range CollectScan(home, home, nil, "studio").Envs {
		got[env.Agent] = env.Skills
	}
	for _, agent := range []string{"pi", "antigravity", "copilot"} {
		if !slices.Equal(got[agent], []string{"mine"}) {
			t.Fatalf("%s: %v", agent, got[agent])
		}
	}
}
```

In `internal/contentobs/protocol_test.go`: `ValidScope` is true for the three agents. In
`internal/api/skill_reconcile_test.go`, beside `TestScanImportDoesNotCreateItems` (line 541): a scan item from host
`studio`, agent `pi`, name `mine` makes no library item.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/scan -run TestCollectReadsAgentsOwnFolders -count=1`
Expected: FAIL with "pi: []"

- [ ] **Step 3: Add the three folders to the six places listed under Files**

Nothing else changes: `managedFolders` is untouched, so reet still writes none of them.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/scan ./internal/contentobs -run 'Collect|Observation|Scope' -count=1 && go test ./internal/api -run 'TestScan' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-10.md`, changelog `changelog.d/own-folders-in-inventory.md`, then:

```bash
git add internal/scan internal/contentobs internal/api internal/store/store.go web/src/lib/machines.ts web/src/lib/MachineSkillImports.svelte docs/handoffs/log/RECONCILE-AUDIT-10.md changelog.d/own-folders-in-inventory.md
git commit -m "List the skills in Pi's, Antigravity's and Copilot's own folders"
```

### Task 11: An update of reet's own unedited copy leaves no backup behind

Closes: A-10 (the backup pile-up).

**Files:**
- Modify: `internal/scan/reconcile.go:347, 398-437, 448-459, 499-504, 643-661`
- Test: `internal/scan/reconcile_test.go` (new test; the expectation at line 415 changes to `update.Backup != ""`)

**Interfaces:**
- Consumes: `moveEntry`, `failInstall`, `clearStaging` (it already removes `.reet-private-*` beside a folder).
- Produces: `movedCopy.own bool` (new); `(r *reconciler) movable(p, name string) error` (new: the "holds a managed
  folder" guard now at `reconcile.go:646-654`, used by `backup` and by the set-aside).

- [ ] **Step 1: Write the failing test**

```go
func TestReconcileUpdateLeavesNoBackupOfReetsOwnCopy(t *testing.T) {
	// pass 1 installs beta "first" (keep the installed map); pass 2 wants beta "second"
	if e := entryOf(t, rep, "~/.agents/skills", "beta"); e.State != "installed" || e.Digest != second.Digest || e.Backup != "" {
		t.Fatalf("%+v", e)
	}
	if listed, _ := listBackups(home); len(listed) != 0 {
		t.Fatalf("%d backups", len(listed))
	}
	// no entry named .reet-private-* is left in ~/.agents
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/scan -run TestReconcileUpdateLeavesNoBackupOfReetsOwnCopy -count=1`
Expected: FAIL with Backup "~/.agents/.reet-backups/2026-11-18/.agents-beta"

- [ ] **Step 3: Implement**

In `activeSkill`, a copy with `hadPrev && was.is(prev)` (reet's own, unedited), when a new copy is staged
(`staging != ""`), is not backed up: after `r.writable(f)` and `r.movable`, move it with `moveEntry` into
`os.MkdirTemp(filepath.Dir(staging), ".reet-private-old-")` and append it to `moved` with `own: true`. `failInstall`
puts it back as it does a backup. After `r.install` succeeds, remove that temporary folder. `firstBackup` skips `own`
copies. Edited and unreadable copies are backed up as before.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/scan -run 'Reconcile|AgentCycle|SkillsEndToEnd' -count=1`
Expected: PASS, with `TestReconcilePutsTheCopyBackWhenTheInstallFails` and
`TestReconcilePutBackNeverReplacesWhatAppearsAtTheOriginalPath` unchanged

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-11.md`, changelog `changelog.d/update-leaves-no-backup-of-reets-copy.md`, then:

```bash
git add internal/scan docs/handoffs/log/RECONCILE-AUDIT-11.md changelog.d/update-leaves-no-backup-of-reets-copy.md
git commit -m "Stop backing up reet's own unedited copy on every update"
```

### Task 12: Three rough edges in the loop

Closes: A-11, A-13, A-14, A-18 (its part).

**Files:**
- Modify: `internal/scan/agent.go:690-693`; `internal/store/store_skill_states.go:303-319`,
  `internal/store/store_skill_desired.go:42-102`, `internal/scan/reconcile_backoff.go:32, 76, 93`;
  `internal/scan/agent_status.go:79-82`
- Test: `internal/scan/reconcile_test.go` (and its `skillController`, line 1921), `internal/store/store_skill_states_test.go`,
  `internal/scan/agent_status_test.go:8`

**Interfaces:**
- Consumes: `norm.NFC` (`golang.org/x/text/unicode/norm`, already in `go.mod`), `skillKey`.
- Produces: no new exported names.

- [ ] **Step 1: Write the failing tests**

```go
// internal/scan/reconcile_test.go: skillController gains `work *store.RemoteImport` (new); when set, /api/v2/sync/skill-import/work answers
// {"schemaVersion": skillimport.RemoteVersion, "work": work} and /api/v2/sync/skill-import/failure answers {}.
func TestAgentCyclePollsAfterAFileRequestStep(t *testing.T) {
	// srv.work = &store.RemoteImport{ID: "r1", Instance: "another-process"}; one skillCycle
	if len(srv.polls) != 1 {
		t.Fatalf("%d polls, want 1", len(srv.polls))
	}
}

// internal/store/store_skill_states_test.go
func TestSkillNamesDifferingOnlyInUnicodeFormAreOne(t *testing.T) {
	// a library skill named "café" exists
	// skillNameTakenTx(tx, uid, LibrarySkill, "café", "") is true
}

// internal/scan/agent_status_test.go, inside TestAgentStatusProblemsNameTheCause
readOnly := strings.Join(AgentStatus{CycleError: "controller 403 Forbidden: this account is read-only"}.Problems(), "\n")
if !strings.Contains(readOnly, "The account that enrolled this machine is read-only on the controller now, so the machine can no longer follow its library. Ask an owner or admin to give that account a write role.") || strings.Contains(readOnly, "reet agent enroll") {
	t.Fatalf("read-only account not named:\n%s", readOnly)
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/scan -run 'TestAgentCyclePollsAfterAFileRequestStep|TestAgentStatusProblemsNameTheCause' -count=1; go test ./internal/store -run TestSkillNamesDifferingOnlyInUnicodeForm -count=1`
Expected: FAIL with "0 polls, want 1", "read-only account not named" and a name not taken

- [ ] **Step 3: Implement**

`agent.go:691`: return only when `err != nil`; a handled step no longer ends the cycle. `skillNameTakenTx` and the
name map in `desiredSkills` compare `strings.ToLower(norm.NFC.String(name))`; `waitKey`, `forgetWaits` and `endWaits`
use `skillKey`. `Problems`: a case before the 401/403 one for `strings.Contains(both, "this account is read-only")`
with the sentence above.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/scan -run 'AgentCycle|AgentStatus|RemoteImport|Reconcile' -count=1 && go test ./internal/store -run 'Skill' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-12.md`, changelog `changelog.d/sync-loop-rough-edges.md`, then:

```bash
git add internal/scan internal/store docs/handoffs/log/RECONCILE-AUDIT-12.md changelog.d/sync-loop-rough-edges.md
git commit -m "Poll after a file request, fold names by Unicode form and name a read-only account"
```

### Task 13: The sync doc says what really happens

Closes: A-12, A-15, A-10 (running sessions), H-5.

**Files:**
- Modify: `docs/sync-skills-between-machines.md:43, 65-73`, `docs/controller-sync.md:59-66`
- Test: none (docs only)

**Interfaces:**
- Consumes: none. Produces: none.

- [ ] **Step 1: Find the sentences that are wrong**

Run: `grep -n 'A Deleted skill that reapp' docs/sync-skills-between-machines.md; grep -n 'reet agent restore skill-name' docs/controller-sync.md`
Expected: line 43 and line 60

- [ ] **Step 2: Confirm nothing yet says how a running agent sees a change**

Run: `grep -n -i 'reload\|running session' docs/sync-skills-between-machines.md`
Expected: no output

- [ ] **Step 3: Write the sentences**

- Line 43: "A Deleted skill that reappears on a machine is removed again until every connected machine has confirmed
  the deletion, or for 30 days if one stays offline. After that it is treated as new."
- `docs/controller-sync.md`, after line 61: "`reet agent restore` puts back a skill that reet removed. It refuses
  while reet's own copy of that skill is installed; to bring an edit back, use **Use this version** on the Skills page."
- New section "When a running agent sees a change" in `docs/sync-skills-between-machines.md`: "Claude Code, Codex
  (within about ten seconds), Cline and Cursor pick up a changed skill in a running session. OpenCode reads skills when
  it starts, so restart it. In Copilot run `/skills reload`, in Pi `/reload`, in Antigravity `/skills reload`. reet
  does not tell a running session that a skill changed."
- Same section: "Antigravity reads `~/.agents/skills` from version 1.5.16. Copilot started with `COPILOT_HOME` or
  `--config-dir` does not read `~/.agents/skills`, so it does not get your library. OpenCode in a terminal finds each
  skill in more than one folder and logs a duplicate name at start; the copies are the same."

- [ ] **Step 4: Check the doc checks**

Run (in a scratch Python environment with `docs/requirements.txt` installed): `DOCS_SITE_URL=https://reet.sh/ mkdocs build --strict -q && python3 scripts/check-docs.py`
Expected: "Docs checks passed"

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-AUDIT-13.md` (docs only, no changelog fragment), then:

```bash
git add docs/sync-skills-between-machines.md docs/controller-sync.md docs/handoffs/log/RECONCILE-AUDIT-13.md
git commit -m "Say in the sync doc when a deleted skill is new again and how agents reload"
```

## Not planned

- A-6, A-16: owned by plan G (one clean-up of retired routes, fields, CLI text and docs).
- A-17 (a cut report reads as installing; every pass re-reads every copy): the cut needs over 8,192 report entries,
  above what 1,024 skills in four folders produce; the re-read cost was 188 ms for a 40 MiB library, and a cache by
  modification time could miss an edit.
- A-10, one-step swap: the folder is still absent for two back-to-back renames. A true exchange needs a system call
  per platform; not worth it while Task 11 removes the slow work between the two moves' cause, the backup.
- A-10, telling a running session: there is no channel into an agent's own client. Task 13 documents which agents
  reload by themselves and which need a command.
- A-8, skipping `.git` and `node_modules` in a copy: needs `skillbundle.Scan` to skip folders, which changes the digest
  of copies already installed.
- H-2, running `agy --version`: reet runs no agent program to describe it (`internal/acpagent/describe.go:7`), so the
  version is known only after a model list was fetched from that machine; before that Task 4 states the requirement.
- H-3, `~/.cline/skills`, `~/.grok/skills`, project folders: in Cline and Cursor the library copy wins, so there is
  no clash to report.
- H-5: documentation only (Task 13).

## Self-review

- Every owned finding has a task: A-1 (1), A-2 (3), A-3 and A-5 (2), A-4 (6), A-7 (7), A-8 (8), A-9 (4), A-10 (11, 13),
  A-11, A-13, A-14 (12), A-12, A-15 (13), A-17 (not planned), A-18 (the tests in 1, 2, 3, 6, 7, 12), L-3 (9), L-4 (5),
  H-1 (5), H-2 (4), H-3 (5, 10), H-4 (4), H-5 (13).
- Names match between tasks: `customConfigRoots` (3 → 4); `SkillReport.Notes` and `SyncMachine.Reach` (4);
  `SkillReport.Blocked == "other-enrolment"` and `SyncMachine.Blocked` (7); `skillbundle.IssueWords` (8); Task 8's test
  dates its change two minutes back because of Task 6; Tasks 6 and 11 both edit the loop at `reconcile.go:398` and are
  done in that order.
- Each Review Focus line has its test: 1 in Task 1, 2 in Task 3, 3 in Task 2, 4 in Task 6, 5 in Task 5.
- Not verified while planning: the tests were not run (no code was written); the wording of Task 8's `Detail` for a
  link assumes the manifest reports the link's own path; Task 4 assumes the Antigravity version in
  `machine_agent_models` starts with `major.minor.patch`.

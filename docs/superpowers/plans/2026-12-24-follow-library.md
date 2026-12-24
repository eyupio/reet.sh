# Follow library Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A person can set any enrolled machine to follow their skill library, after seeing by name what that would replace or take off there.

**Architecture:** The stored mode `legacy` already does the following; only choosing it is refused. The server starts accepting it, and the comparison a machine's Skills tab reads (`GET /api/v2/sync/skills/compare`) also answers what following would change there. The tab offers the choice, names those changes and saves. The name "Existing sync" becomes "Follow library" everywhere a person reads it.

**Tech Stack:** Go 1.27, SQLite, Svelte 5, Playwright browser suites.

**Spec:** docs/superpowers/specs/2026-12-24-follow-library-design.md

## Global Constraints

- The stored and sent value stays `legacy`. No database migration, no change to the connector (`internal/scan` outside its tests), no new `REET_*` setting.
- New machines still start in `scan-only`. A VM still takes its host's mode and can't be set by itself.
- The mode's name is **Follow library**. In a sentence: "machines that follow your library". "Existing sync" is said nowhere a person reads.
- British spelling, plain words, no em dashes in UI copy, no name of a product reet was compared with. Colours only from the tokens in `web/src/app.css`. 44 px targets on coarse pointers. Light and dark, 390 px and 1440 px.
- Commit subjects are an imperative sentence with no prefix. Never skip, retry or lengthen a timeout to get a test green. Never `pkill`.
- A test that needs a fresh store opens it with `storetest.Open(t)` (`openTemplateStore(t)` inside `internal/store`).
- Never edit `CHANGELOG.md` or `handoff.md`.

## Review Focus

1. A brand-new machine has none of the skill folders, so its report has no scope for them. That is "nothing there", not "no report": everything Active is an addition and the person can go on. (Task 1)
2. A skill is in `~/.claude/skills` only, with other files than the library's. It is replaced there, so it must be named, though the shared folder has nothing of that name. (Task 1)
3. The mode is changed in another tab, or the machine's report goes stale, between the look and the save. The save is refused or the list says it is out of date; nothing is said to be saved that was not. (Task 2)
4. A machine leaves Follow library and comes back. It gets what changed meanwhile, and a skill it had from Core is brought to the library's version. (Task 1)
5. Forty skills would be replaced, or a name is 120 characters long. The list stays readable at 390 px and the save button is reachable. (Task 2)

---

### Task 1: The server lets a machine follow the library, and says what that would change

**Files:**
- Modify: `internal/store/store_machine_skill_policy.go`, `internal/store/store_skill_compare.go`
- Test: `internal/store/store_machine_skill_policy_test.go`, `internal/store/store_skill_compare_test.go`, `internal/api/machine_skill_policy_test.go`, `internal/scan/reconcile_e2e_test.go`
- Check for callers: `grep -rn "CompareSharedSkillFilesFor\|SetMachineSkillPolicyFor\|ErrSkillPolicy\b" internal`

**Interfaces:**
- Consumes: `desiredSkills(q, uid, at)`, `comparableObservation`, `validSharedSkillDigest`, `skillNameFold`, tables `content_observation_scopes` and `content_observation_grants` (its `receipt` is the machine's last whole report as JSON).
- Produces: `SetMachineSkillPolicyFor` accepts `SkillPolicyLegacy`. `SharedSkillComparison` gains

```go
// LibraryFollow is what following the library would change on one machine, from its last whole report.
type LibraryFollow struct {
	State      string                 `json:"state"` // compared | not_reported | incomplete | stale | paused
	ReportedAt int64                  `json:"reportedAt,omitempty"`
	Add        []string               `json:"add"`
	Replace    []string               `json:"replace"`
	Remove     []LibraryFollowRemoval `json:"remove"`
	Leave      int                    `json:"leave"`
}
type LibraryFollowRemoval struct {
	Name   string `json:"name"`
	Reason string `json:"reason"` // archived | deleted, as DesiredRemoval says it
}
```

as `Library LibraryFollow` with `json:"library"`. The lists are never null and are sorted by `skillNameFold`. Unless `State` is `compared` they are empty and `Leave` is 0.

**Rules for the lists** (they mirror `activeSkill` and the removals in `internal/scan/reconcile.go`; read those first):
- The folders are the four in `managedFolders`: scopes `agents`, `claude`, `cursor`, `opencode` with project `''`. Nothing else counts: not projects, not `codex`, not an agent's own folder.
- A folder with no scope in a report that did arrive is empty. A report arrived when the grant's `receipt` is set or any scope row of this machine exists.
- `State`: `paused` when the machine is paused; when no report arrived, or a present scope's inventory was superseded (`inventory_revision` differs), `incomplete` if the newest inventory of any home folder of this machine is not complete (a broken link in one, Codex's too, stops the connector sending the report until it is mended), else `not_reported`; `stale` past `contentobs.FreshMillis`; `incomplete` when the names in one of the four present folders may be missing: its inventory is not complete, or its scope is not complete for any other reason than a skill in it that could not be read; else `compared`. (A skill that could not be read is named in the report, so it is listed by the rules below. One linked to a folder elsewhere is common, and must not keep a machine from following for good. 512 skills in the report, `contentobs.MaxSkills`, count as names missing.)
- `Replace`: an Active skill, with content, of which one of the folders holds a copy that is not exactly its digest (an unreadable copy counts, though the pass leaves one alone that turns out to match: too many names here, never too few), or holds two copies whose names differ only in case. Never for `synced` in the `claude` folder.
- `Add`: an Active skill, with content, that is not in `Replace` and that a folder the pass would write to does not hold: always `agents`; `claude` and `opencode` when the report has that scope (their agent is there, see `agentHome` in `reconcile_roots.go`); `cursor` when its scope holds at least one skill (the pass never makes that folder, and an empty scope may mean it does not exist). Never for `synced` in the `claude` folder.
- `Remove`: a name in the desired state's removals that any of the folders holds.
- `Leave`: names (folded, each once) in the folders that neither the Active list nor the removals speak for.

- [ ] **Step 1: Write the failing tests**
  - `store_machine_skill_policy_test.go`, `TestAMachineCanBeSetToFollowTheLibraryAgain`: scan-only to legacy is accepted; legacy, scan-only, legacy again too; a VM is refused with `ErrVMSetting` and follows its host; from follow-core, waiting Core grants become `changed`; a stale `expected` is `ErrSkillPolicyChanged`. Change the existing assertion that legacy is refused; an unknown value is still `ErrSkillPolicy`, whose words become "Choose Scan only, Backup only, Follow Core or Follow library."
  - `store_skill_compare_test.go`, `TestLibraryFollowNamesWhatWouldChange`: one table case per rule above, Review Focus 1 and 2 among them, and the empty lists as `[]` in JSON.
  - `machine_skill_policy_test.go`: `PATCH /api/v2/sync/skills/policy` with `legacy` answers 200 `{"policy":"legacy"}` and the machine's next poll carries `desired`; another account's machine is 404.
  - `reconcile_e2e_test.go`, `TestAScanOnlyMachineFollowsTheLibraryOnceChosen`, with the file's real server and agent: the machine holds one skill with other files than the library's, one Archived in reet, one reet does not know. Before: nothing changes over two cycles, and `library` names them (add 1, replace 1, remove 1, leave 1). After the PATCH and one cycle: the Active ones are the library's, the Archived one is gone, the unknown one is byte for byte as it was, and both old copies read back from `.reet-backups`. Then back to scan-only: an edit in reet does not reach the machine. Then legacy again: it does.
- [ ] **Step 2: Run them and see them fail for the right reason.** `go test ./internal/store -run 'Follow|SkillPolicy|Compare' ; go test ./internal/api -run SkillPolicy ; go test ./internal/scan -run FollowsTheLibrary`
- [ ] **Step 3: Implement.** The doc comment "Legacy is preserved but cannot be opted into" goes.
- [ ] **Step 4: Run them, then `go vet ./...` and all of `internal/store`, and `internal/api` and `internal/scan` with `-run 'Skill|Sync|Policy|Reconcile|Core'`.** All pass.
- [ ] **Step 5: Commit** "Let a machine be set to follow the library, and say what that changes"

### Task 2: Follow library on a machine's Skills tab

**Files:**
- Modify: `web/src/lib/sync/MachineSkillPolicy.svelte`, `web/src/lib/sync/MachineSkillsReview.svelte`, `web/src/lib/api.ts` (types only; see the import trap in AGENTS.md)
- Create if the rules need a home: `web/src/lib/sync/followLibrary.ts` with `followLibrary.test.mjs`
- Test: `web/tests/machine-skill-review.e2e.mjs`

**Interfaces:**
- Consumes: Task 1's `library` in `GET /api/v2/sync/skills/compare?agentId=…`, and `PATCH /api/v2/sync/skills/policy` with `{agentId, expected, policy: 'legacy'}`.
- Produces: `export const FOLLOW_LIBRARY = 'Follow library'` is not needed; Task 3 uses the words from Global Constraints.

**What the person sees**
- The select lists Scan only, Backup only, Follow Core, Follow library, for every machine. A machine in `legacy` shows Follow library as its mode.
- Choosing Follow library on a machine in another mode reads the comparison afresh and shows, above the button:
  - heading "What this would do on {host}", with "From its scan {ago}."
  - "Adds {n} skills" · "Replaces {n}" with the names · "Takes off {n}" with each name and "(Archived)" or "(Deleted)" · "Leaves {n} alone". A line whose number is 0 is left out; when Add, Replace and Remove are all 0, one line instead of those three: "No skill there changes now." More than 8 names fold behind a "Show all {n}" disclosure.
  - "Replaced and removed files are kept on {host} for 30 days." When Replace is not 0, before it: "A copy whose files already match is left as it is." (the server can't always tell). Then, always: "This names skills only. A file or folder there without a SKILL.md is moved aside and kept too if it has the name of a skill you have, archived or deleted." (The scan never reports one, but the pass moves it: `skillEntries` in `reconcile.go` against `scan.go`.)
  - "{host} must also let reet change its skills. If it does not yet, run this there:" and `reet agent allow-apply on` with the page's copy button.
- The button says **Follow library** then, and is off (aria-disabled, with the reason beside it) while the comparison is on its way, failed, or not `compared`. The reasons: reading "Looking at what is there…"; failed "Couldn't read what is on {host}. Try again." with a Try again button; `not_reported` "reet hasn't had a full scan of {host} yet, so it can't say what would change. It scans every minute while it is connected."; `incomplete` "reet couldn't read every skills folder on {host}, so it can't say what would change. Look for Incomplete scan under What Reet saw."; `stale` "The last scan of {host} is out of date. This can be saved once it reports again."; `paused` "Sync is paused on {host}. Turn it back on first."
- When the comparison's `preview.access` is `needs-update`, the button is off with "Update reet on {host} first. This version can't follow a library."
- Every reason but `needs-update` and `paused` comes with a **Check again** button that reads the comparison afresh. A connected machine's report reads `not_reported` or `incomplete` for a moment at each scan, between its inventory and its files. A list already shown stays; only a fresh choice, Try again or Check again reads it.
- When the machine hosts VMs, one more line: "Its VMs take this mode too. They are not in this list." (find how the page knows a machine's VMs; a VM itself never shows the form, as today).
- After it is saved: "Saved. {host} follows your library from its next check-in." The other modes keep "Saved. No files changed by this setting."
- Leaving Follow library no longer warns that it can't be chosen again. It says "Saving stops changes from your library at the next check-in. The skills on {host} stay as they are."
- The line at the top, "This does not grant permission to write files on the machine.", stays.
- The focus is never lost: it stays on the button after a save and on Try again's replacement after a retry. What the reading ends in is announced once (`role="status"`), a failure is an alert.

- [ ] **Step 1: Write the failing browser cases** in `machine-skill-review.e2e.mjs`, at 390 and 1440, light and dark: the list with names; nothing would change; each of the five reasons the button is off; Try again; the save and its words; a 409 (existing words "The saved setting could not be confirmed. Reload this page before saving again."); a stale answer that lands after another mode was chosen shows nothing; 40 names and one of 120 characters with no sideways scroll at 390; a viewer sees no form; the focus after each. Any pure rule gets a unit test beside it.
- [ ] **Step 2: Run and see them fail.** `cd web && npm run build`, then the suite as AGENTS.md says, with `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/opt/pw-browsers/chromium`.
- [ ] **Step 3: Implement**, with the page's own classes and tokens.
- [ ] **Step 4: Run** `npm run check`, all unit tests, the build, `go test ./web`, and the suites machine-skill-review, machines-fleet, sync-page, core-skills, machine-import. Take pictures at 390 dark and 1440 light and look at them.
- [ ] **Step 5: Commit** "Offer Follow library on a machine, and name what it would change first"

### Task 3: Say who follows the library, everywhere

**Files:**
- Modify: every place found by `grep -rn "Existing sync"` in `web/src`, `docs` (not `docs/superpowers`, `docs/handoffs`, `docs/research`), `README.md`, `changelog.d`, and the untrue "every machine" sentences below, with the tests that quote them
- Create: `docs/handoffs/log/FOLLOW-LIBRARY-1.md`, `changelog.d/follow-library.md`

**Interfaces:**
- Consumes: the words in Global Constraints; the Skills tab's address on Machines (find how a page links to one machine's Skills tab; if there is no such address, `/machines`).
- Produces: nothing later tasks use.

**The sentences**
- "machines using Existing sync" becomes "machines that follow your library". "Existing sync is up to date." becomes "The machines that follow your library are up to date."; "No machines use Existing sync." becomes "No machine follows your library."
- Skills page's introduction: "Everything Active goes on each machine that follows your library. Archive a skill to keep it here and off your machines. Delete it to remove it from reet."
- `Tools.svelte` "New skills become Active and go on every machine" ends "on machines that follow your library". `Community.svelte`, `addStatus.ts` (all of it), `Account.svelte` and `SkillDetail.svelte` likewise. `MachineSetup.svelte`'s box: "Let reet change skills on this machine", with the line "It starts in Scan only, so nothing changes yet. Choose Follow library on its Skills tab in Machines."
- `OnMachines.svelte`: with `alone` set it says "No machine follows your library yet: new machines start in Scan only. {alone} Machines, then choose Follow library on a machine's Skills tab." The link is "Machines", to `/machines`, still in a new tab. The callers' `alone` words change to fit (read each aloud with the sentence round it).
- `skills_v2.go`, `sync_control.go`, `mcp_tools.json`, `cmd/reet` and `internal/setup` say "every machine" for a removal or in a refusal. Change only what is untrue for a machine in Scan only and is read by a person; removing says "every machine that follows your library". Leave code comments.
- Docs: `sync-skills-between-machines.md` and `controller-sync.md` describe the four modes, what the first pass changes, and that the choice can be made again ("Once you leave Existing sync, it is not offered as a new mode." goes). `docs/skills-single-source.md`, `docs/quick-start.md`, `docs/mcp.md`, `docs/remote-agents-without-a-vpn.md`, `docs/binary-installation.md`, `README.md` where untrue.
- The unreleased fragments `changelog.d/machine-skill-policy.md`, `machine-core-preview.md` and `skill-card-no-machine.md` name the old mode: correct them.

- [ ] **Step 1: Change the tests' expected words first and see them fail** (`skillsPage.test.mjs`, `syncPage.test.mjs`, `addStatus.test.mjs`, and the browser suites that quote a sentence).
- [ ] **Step 2: Change the words**, reading each whole sentence on its page. A line that no longer fits at 390 px is reworded, not squeezed.
- [ ] **Step 3: Check** `grep -rn "Existing sync" web/src web/tests docs README.md changelog.d internal cmd | grep -v "docs/superpowers\|docs/handoffs\|docs/research"` finds only code comments, if any. `npm run check`, unit tests, build, `go vet ./...`, `go test ./web ./cmd/... ./internal/setup`, the changed packages' tests, and the suites write-skill, skill-open, skills-new, skill-card, first-skills, community, lists, chat, terminal-organisation, sync-page, add-machine, first-machine, account-profile, session-board, machine-skill-review.
- [ ] **Step 4: Write the handoff entry and the fragment**, run `bash scripts/check-notes.sh origin/main`.
- [ ] **Step 5: Commit** "Say which machines follow the library, not every machine"

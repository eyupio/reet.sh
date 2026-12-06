# Surface Parity and Retired-Engine Clean-up Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The web app, both MCP surfaces, the CLI and the docs say and do the same thing about skills, sync and machines, and what is left of the retired plan-and-approve engine is gone.

**Architecture:** No new subsystem. Each task either gates a control that cannot work, makes one tool or reply honest, or deletes a retired route, field or sentence. MCP tool definitions are written once in `mcp/src/server.ts` and generated into `internal/api/mcp_tools.json` (`cd mcp && npm run export-tools`); the hosted side reuses existing API routes through `mcpDo`.

**Tech Stack:** Go 1.27 (`internal/api`, `internal/store`, `internal/scan`, `internal/setup`, `internal/cliui`), SQLite, Svelte 5 web app (`web/`), TypeScript MCP package (`mcp/`), mkdocs.

**Spec:** `docs/superpowers/specs/2026-12-05-machines-skills-setups-audit.md` (findings G-3 to G-7, G-9 to G-14, A-6, A-16, B-13, B-18, C-15, D-6 route, F-3, F-14)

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

1. A script that still calls a removed route (`DELETE /api/skill?id=…`, `POST /api/skills/remove`) must be told what replaced it, and the skill must still be there (Task 8, `TestRetiredShelfRoutesSayWhatReplacesThem`).
2. A viewer in accounts mode must see neither the hidden control nor the "needs an account" line; only a token or open sign-in gets the line (Task 1, the `viewer` rows of the three e2e sections).
3. A hosted list change on a list of 200 skills must answer inside the 25,000-character cap; today it reports an error for a change that applied (Task 4, `TestMCPHostedListWritesAnswerShort`).
4. The CLI home screen runs a catalogue entry's `Args` as written: a new entry for a command that flips a consent, a lock or a service (allow-apply, lock, follow-moves, terminal, service, remote) must carry its read-only form (Task 5, `TestNewCatalogueEntriesOnlyRead`).
5. A refused retry or keep must reach the agent as the route's own sentence, not as "HTTP 409; check resource IDs" (Task 3, the two `mcpError` assertions).

---

### Task 1: Controls that need accounts say so on a token or open instance

Closes: G-3. **Depends on decision D6.** If the answer is the other one (those features are opened to every auth mode), this task is dropped and the routes named under Consumes lose their accounts check instead.

**Files:**
- Modify: `web/src/App.svelte:839-843` (Setups page) and `:955-962` (Skills page): pass `accounts={authMode === 'accounts'}`
- Modify: `web/src/lib/skills/SkillsPage.svelte:19,670`, `web/src/lib/skills/SkillRow.svelte:37,103`, `web/src/lib/skills/SkillDetail.svelte:12-33,467`
- Modify: `web/src/lib/EnvironmentSync.svelte:236`
- Modify: `web/src/lib/SetupProfiles.svelte:16-22,76,239-240`
- Test: `web/tests/skill-open.e2e.mjs`, `web/tests/machine-import.e2e.mjs`, `web/tests/setups.e2e.mjs`

**Interfaces:**
- Consumes: plan B retires the `/library` page (D7), so it is not gated here. Plan A opens the skill download to enrolled machines in every mode (G-1). The routes that stay accounts-only: `/api/v2/library-history/*`, `/api/v2/skill-imports`, `/api/v2/setup/fleet/*`.
- Produces: prop `accounts: boolean` on `SkillsPage`, `SkillRow`, `SkillDetail` and `SetupProfiles` (it exists on `EnvironmentSync`, where `canAdd` is `accounts && canWrite`). Copy, following "Prompts need an account." at `web/src/App.svelte:849`: "History needs an account." / "Importing a skill from a machine needs an account." / "Copying a setup to other machines needs an account."

- [ ] **Step 1: Write the failing test**

One new section in each suite; `open`, `openRow`, `base` and `run` are the suites' own helpers.

```js
// web/tests/skill-open.e2e.mjs
if (run('history needs an account')) {
  for (const [what, status, line] of [['open', {mode:'none', user:null}, 1], ['viewer', {user:{...owner, role:'viewer'}}, 0]]) {
    const {context, page, errors, w} = await open({status})
    const detail = await openRow(page, 'seo-cluster')
    await expect(detail.getByRole('button', {name:'Show history'}), what).toHaveCount(0)
    await expect(detail.getByText('History needs an account.'), what).toHaveCount(line)
    expect(w.gets.filter(g => g[0] === 'history'), what).toEqual([])
    expect(errors).toEqual([]); await context.close()
  }
}
// web/tests/setups.e2e.mjs
if (run('copy needs an account')) {
  for (const [what, status, line] of [['open', {mode:'none', user:null}, 1], ['viewer', {user:{id:1, name:'V', email:'v@example.test', role:'viewer'}}, 0]]) {
    const { context, page } = await open({ status })
    await page.goto(`${base}/profiles`)
    await expect(page.getByRole('button', { name: 'Copy to other machines' }), what).toHaveCount(0)
    await expect(page.getByText('Copying a setup to other machines needs an account.'), what).toHaveCount(line)
    await expect(page.getByRole('button', { name: 'Create a setup' }), what).toHaveCount(line)
    await context.close()
  }
}
// web/tests/machine-import.e2e.mjs: add `let openMode=false`; the status route answers
// {mode:'none',user:null} when it is set. After the viewer check at :105:
await expect(page.getByText('Importing a skill from a machine needs an account.')).toHaveCount(0) // viewer
viewer=false;openMode=true;await page.reload()
await expect(page.getByRole('button',{name:'Import a machine skill…',exact:true})).toHaveCount(0)
await expect(page.getByText('Importing a skill from a machine needs an account.')).toBeVisible()
```

- [ ] **Step 2: Run it and see it fail**

Run: `cd web && npm ci && npm run build && npx vite preview --host 127.0.0.1 --port 4291 --strictPort &` then `REET_UI_URL=http://127.0.0.1:4291 REET_E2E_ONLY='history needs an account' node tests/skill-open.e2e.mjs` (stop the preview by its PID).
Expected: FAIL with "expect(locator).toHaveCount(expected)" on the `Show history` button (received 1).

- [ ] **Step 3: Gate the three controls on `accounts`**

`SkillDetail.svelte:467`: `{#if canWrite && accounts}` keeps the History section; `{:else if canWrite}<p class="hint">History needs an account.</p>`. `EnvironmentSync.svelte:236`: the button's condition becomes `canAdd && visibleMachines.length`, followed by `{#if canWrite && !canAdd && visibleMachines.length}<p class="hint">Importing a skill from a machine needs an account.</p>{/if}`. `SetupProfiles.svelte:239`: the copy button is inside `{#if accounts}`; `:76` asks for the active batch only when `canWrite && accounts`; after `</PageHeader>` add `{#if canWrite && !accounts}<p class="muted">Copying a setup to other machines needs an account.</p>{/if}`. Not built: a link to a page about auth modes.

- [ ] **Step 4: Run the tests and see them pass**

Run: the three suites in full against the preview, at 1440 px and 390 px, light and dark (`theme` option of `openWorkspace`).
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/ACCOUNTS-ONLY-CONTROLS-1.md`, changelog fragment `changelog.d/needs-accounts-controls.md`, then:

```bash
git add web/src web/tests docs/handoffs/log/ACCOUNTS-ONLY-CONTROLS-1.md changelog.d/needs-accounts-controls.md
git commit -m "Say which controls need an account on a token or open instance"
```

### Task 2: `reet_forget_machine` says what it ends, counts what is open, and can remove any enrolled machine

Closes: G-4, F-3.

**Files:**
- Modify: `mcp/src/server.ts:355-368`, `mcp/README.md:91`, `internal/api/mcp_tools.json` (generated; entry at `:4688`)
- Modify: `internal/api/mcp_server.go:370-391`
- Test: `internal/api/mcp_test.go` (beside `TestMCPLocalSkillsAndMachineCleanup`, `:443`), `mcp/test/protocol.test.mjs:172-177`

**Interfaces:**
- Consumes: `factoryMCPServer(t)` (`internal/api/mcp_merge_approval_test.go:21`), `operatorMachine(t, s, uid, host)` (`machine_offline_test.go:16`), `mcpManual`, `mcpSession`, `mcpData`, `mcpError`; `s.st.SyncAgentsFor`, `s.st.TerminalSessionsFor` with `State.ReservesQuota()`, `s.st.ListFolderProjectsFor` (the reads `mcpListMachines` uses, `internal/api/mcp_machines.go:13-30`).
- Produces: reply fields `enrolled` (bool), `live_sessions` (number), `projects` (number) beside `dry_run`, `host`, `environments`, `skillCount`, `applied`. The REST bridge (personal token) returns `enrolled` only, from `GET /api/v2/sync`; it cannot read sessions or projects, so it has no open-session refusal. Sentences: "No machine with that name. Use reet_list_machines or reet_list_environments to find its exact name." and "That machine has %d open sessions. Pass force=true to remove it anyway." (singular: "1 open session").

- [ ] **Step 1: Write the failing test**

```go
func TestMCPForgetMachineCountsWhatIsOpenAndFindsEnrolments(t *testing.T) {
	s, ts, owner, user := factoryMCPServer(t)
	token, _ := mcpManual(t, owner, ts, "write")
	session := mcpSession(t, ts, token)
	agent, caps := operatorMachine(t, s, user.ID, "bare-box") // enrolled, never scanned
	dry := mcpData(t, session, "reet_forget_machine", map[string]any{"host": "Bare-Box"})
	if dry["enrolled"] != true || dry["live_sessions"] != float64(0) || dry["projects"] != float64(0) || dry["applied"] != false {
		t.Fatalf("dry run: %+v", dry)
	}
	if _, _, err := s.st.ReserveTerminalCreateFor(user.ID, agent.ID, terminalbroker.ID(), caps.Generation, terminalproto.Create{Title: "Agent run", Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	if text := mcpError(t, session, "reet_forget_machine", map[string]any{"host": "bare-box", "confirm": true}); text != "That machine has 1 open session. Pass force=true to remove it anyway." {
		t.Fatal(text)
	}
	done := mcpData(t, session, "reet_forget_machine", map[string]any{"host": "bare-box", "confirm": true, "force": true})
	if agents, _ := s.st.SyncAgentsFor(user.ID); done["applied"] != true || len(agents) != 0 {
		t.Fatalf("applied: %+v, %d enrolments left", done, len(agents))
	}
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestMCPForgetMachineCountsWhatIsOpenAndFindsEnrolments -count=1`
Expected: FAIL with "reet_forget_machine returned an error: No environments for that host. Use reet_list_environments to find its exact host name."

- [ ] **Step 3: Implement the lookup, the three counts and the refusal in `executeMCPMachines` and in `forget_machine`**

Hosted (`mcp_server.go:370-391`): the host is known when it has reports or an enrolment whose `Host` equals it ignoring case; count open sessions over those enrolments' ids and projects whose `Host` equals it ignoring case; refuse sessions after the skills check, before the `DELETE`. npm: read `agents` from `/api/v2/sync` for `enrolled`. Description (both surfaces): "Remove a machine by exact name (the name in reet_list_machines, or the host in reet_list_environments). This deletes its scan reports and ends its enrolment: it stops receiving skills until it is enrolled again. Dry run by default: returns the reports that would be removed, whether it is enrolled and, on a scoped connection, its open sessions and projects, and changes nothing. Set confirm=true to apply. Refuses a machine whose reports still list skills, or that has open sessions, unless force=true. Files on the machine, library skills, lists and tags are not touched; the name stays aliased so scans cannot bring back duplicates." `host`: "Exact machine name from reet_list_machines, or host from reet_list_environments." `force`: "Allow removing a machine whose reports still list skills or that has open sessions." Update `mcp/README.md:91` to the first two sentences.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd mcp && npm run export-tools && npm test` (change `/No environments/` to `/No machine with that name/` at `mcp/test/protocol.test.mjs:177`), then `go test ./internal/api -run 'TestMCP' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/MCP-FORGET-MACHINE-1.md`, changelog fragment `changelog.d/mcp-forget-machine-honest.md`, then:

```bash
git add mcp internal/api docs/handoffs/log/MCP-FORGET-MACHINE-1.md changelog.d/mcp-forget-machine-honest.md
git commit -m "Make reet_forget_machine say what it ends and refuse open sessions"
```

### Task 3: An agent can read whether a change reached each machine, and retry, keep or archive

Closes: G-5 (the read tool and one write tool).

**Files:**
- Modify: `mcp/src/server.ts` (two tools after `list_machines`, `:304`), `internal/api/mcp_tools.json` (generated), `mcp/README.md` (tools table)
- Modify: `internal/api/mcp_server.go:407-409` (dispatch), new `executeMCPSync` (new) in the same file
- Modify: `internal/api/mcp_access.go:34,43-48` (allow `GET /api/v2/sync/skills`, `GET /api/v2/skills/new`, `POST /api/v2/sync/skills/retry`, `POST /api/v2/skills/new`)
- Modify: `internal/api/skill_reconcile.go:113-121` (three `writeErr` become `writeErrCode`), `internal/api/http_helpers.go:48-60` (`errMachineNotFound = "machine_not_found"` (new))
- Modify: counts `internal/api/mcp_test.go:334,341` (59 to 61, 11 to 12), `mcp/test/oauth.test.mjs:40` and `mcp/test/protocol.test.mjs:12,222` (59 to 61), `:223` (22 to 23), `docs/mcp.md:360-365` ("61", "twenty-three", "sixty-one", "twelve")
- Test: `internal/api/mcp_test.go`, `mcp/test/protocol.test.mjs`

**Interfaces:**
- Consumes: `GET /api/v2/sync/skills` (`{machines, activity, work, active}`), `GET /api/v2/skills/new` (`{newOnMachines}`), `POST /api/v2/sync/skills/retry` (`{agentId, names}`), `POST /api/v2/skills/new` (`{names, action, from}` answering `{items}`); none is accounts-only, so the REST bridge calls them with a personal token.
- Produces: `reet_get_sync_status` (new, read-only, no arguments) returning `{machines, work, active, new_on_machines}`: `machines` and `work` as the route gives them, `activity` left out for size. `reet_sync_action` (new, write, destructive) taking `action: "retry" | "keep" | "archive"`, `names: string[]` (1 to 100), `agent_id?: string`, `from?: string`, returning `{action, agent_id, names}` for retry and `{action, names, items}` otherwise. Sentence when retry has no machine: "retry needs agent_id, the machine to ask." Not built: pause and resume, editing a skill's text, History and Put back, and Skill insights over MCP; setups over MCP is plan C's.

- [ ] **Step 1: Write the failing test**

```go
func TestMCPSyncStatusAndAction(t *testing.T) {
	ts, st, browser, uid := mcpAccounts(t)
	token, _ := mcpManual(t, browser, ts, "write")
	session := mcpSession(t, ts, token)
	a, _, err := st.EnrollSyncAgent(uid, "laptop", "test")
	if err != nil {
		t.Fatal(err)
	}
	status := mcpData(t, session, "reet_get_sync_status", map[string]any{})
	m := status["machines"].([]any)[0].(map[string]any)
	if m["host"] != "laptop" || m["state"] != "needs-update" || status["new_on_machines"] == nil || status["activity"] != nil {
		t.Fatalf("status: %+v", status)
	}
	if text := mcpError(t, session, "reet_sync_action", map[string]any{"action": "retry", "agent_id": a.ID, "names": []string{"demo"}}); !strings.Contains(text, "Update reet on laptop to keep its skills in sync.") {
		t.Fatal(text)
	}
	if text := mcpError(t, session, "reet_sync_action", map[string]any{"action": "keep", "names": []string{"demo"}}); !strings.Contains(text, "demo is not new on any machine.") {
		t.Fatal(text)
	}
	if text := mcpError(t, session, "reet_sync_action", map[string]any{"action": "retry", "names": []string{"demo"}}); text != "retry needs agent_id, the machine to ask." {
		t.Fatal(text)
	}
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestMCPSyncStatusAndAction -count=1`
Expected: FAIL with `reet_get_sync_status: calling "tools/call": sending "tools/call": unknown tool "reet_get_sync_status"`

- [ ] **Step 3: Add the two tools in `mcp/src/server.ts` and `executeMCPSync(ctx, api, access, origin, name string, args map[string]any) (map[string]any, error)` in `internal/api/mcp_server.go`**

Both surfaces make the two reads for status and one write per action through the routes above; the keep and archive body holds only `names`, `action` and, when given, `from` (the route refuses unknown fields), and the hosted side records `mcp-call` as `executeMCPMachines` does (`mcp_server.go:389`). `retrySyncSkills` gives its three refusals a code so both surfaces pass the sentence on: 404 `machine_not_found`, 400 `invalid_argument` with field `names`, 409 `conflict`; the web still reads `error`. Descriptions: `get_sync_status`: "Read whether each enrolled machine has caught up with your library: one row per machine with its state (ok, installing, removing, updating, failed, offline, blocked, paused, needs-update or needs-newer-controller), the skills that failed there with the reason, and those still waiting; plus skills found on a machine that are not in your library yet (new_on_machines). Use it after adding, restoring or archiving a skill to check the change arrived. Does not change anything." `sync_action`: "Act on what reet_get_sync_status shows. action=retry asks one machine (agent_id) to try the named failed skills again on its next poll. action=keep makes skills found on a machine Active library skills, which installs them on every machine. action=archive makes them Archived, which removes them from the machines, with a backup. When machines hold different copies of a name, keep needs from: the agent_id whose copy to keep. Returns the names acted on."

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd mcp && npm run export-tools && npm test`, then `go test ./internal/api -run 'TestMCP|TestSyncSkills' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/MCP-SYNC-STATUS-1.md`, changelog fragment `changelog.d/mcp-sync-status.md`, then:

```bash
git add mcp internal/api docs/mcp.md docs/handoffs/log/MCP-SYNC-STATUS-1.md changelog.d/mcp-sync-status.md
git commit -m "Add MCP tools to read sync status and retry, keep or archive"
```

### Task 4: Hosted list changes answer with the short reply the npm package gives

Closes: G-6.

**Files:**
- Modify: `internal/api/mcp_server.go:559-561`
- Test: `internal/api/mcp_test.go`

**Interfaces:**
- Consumes: `mcpAccounts`, `mcpJSON`, `mcpData`; `st.UpsertFor`, `st.AddListSkill(listID, skillID, note, addedBy)`; `ref.Parse`.
- Produces: hosted `reet_update_list` returns `{id, name, description, skillCount}` and `reet_remove_list_skill` returns `{id, name, skillCount}`, the shapes at `mcp/src/server.ts:402-410,435-440`.

- [ ] **Step 1: Write the failing test**

```go
func TestMCPHostedListWritesAnswerShort(t *testing.T) {
	ts, st, browser, uid := mcpAccounts(t)
	token, _ := mcpManual(t, browser, ts, "write")
	session := mcpSession(t, ts, token)
	id := int64(mcpJSON(t, browser, ts, "POST", "/api/v2/lists", map[string]any{"name": "Big", "visibility": "personal"}, 200)["id"].(float64))
	for i := 0; i < 200; i++ {
		rf, _ := ref.Parse(fmt.Sprintf("demo/skills/s%03d", i))
		if _, err := st.UpsertFor(uid, rf, store.Patch{}); err != nil {
			t.Fatal(err)
		}
		if err := st.AddListSkill(id, rf.ID, "", uid); err != nil {
			t.Fatal(err)
		}
	}
	upd := mcpData(t, session, "reet_update_list", map[string]any{"list_id": id, "description": "x"})
	if len(upd) != 4 || upd["description"] != "x" || upd["skillCount"] != float64(200) {
		t.Fatalf("update: %+v", upd)
	}
	rem := mcpData(t, session, "reet_remove_list_skill", map[string]any{"list_id": id, "id": "demo/skills/s000"})
	if len(rem) != 3 || rem["skillCount"] != float64(199) {
		t.Fatalf("remove: %+v", rem)
	}
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestMCPHostedListWritesAnswerShort -count=1`
Expected: FAIL with "reet_update_list returned an error: the change succeeded, but its response exceeds 25,000 characters; read it with a filtered or paginated tool before making another change"

- [ ] **Step 3: Extend the trim at `internal/api/mcp_server.go:559-561` to the two tools**

A `switch name` beside the existing `reet_add_list_skill` case; no helper.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -run 'TestMCP' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/MCP-LIST-SHAPES-1.md`, changelog fragment `changelog.d/mcp-list-short-replies.md`, then:

```bash
git add internal/api docs/handoffs/log/MCP-LIST-SHAPES-1.md changelog.d/mcp-list-short-replies.md
git commit -m "Answer hosted list changes with the short reply"
```

### Task 5: The CLI says what it does today

Closes: A-6, G-11, C-15 (the sentences a person reads).

**Files:**
- Modify: `internal/scan/agent_apply.go:18,30-32,40,42`, `internal/scan/agent.go:272,412`
- Modify: `internal/setup/components.go:68`, `snapshot.go:116`, `profile.go:304`, `setup_s3.go:189`, `policy.go:314`, `cli.go:34,327,1206`
- Modify: `internal/cliui/commands.go:36-46`, `docs/cli-reference.md` (generated)
- Test: `internal/scan/agent_apply_test.go`, `internal/cliui/home_test.go`

**Interfaces:**
- Consumes: `RunAgent`, `agentConfig`, `writePrivate` (the set-up of the test at `internal/scan/agent_apply_test.go:12-25`); `cliui.Commands()`, `cliui.Reference`.
- Produces: no new function. Catalogue children (new), `Name` / `Args` / `Summary`:
  - agent: `agent run` / same / "Report this machine's skills and follow your library; backgrounds by default"; `agent start`, `agent stop`, `agent restart` / same / "Start the background agent", "Stop the background agent", "Restart the background agent"; `agent allow-apply` / `agent allow-apply status` / "Whether reet may install and remove skills here; on or off changes it"; `agent restore` / `agent restore --list` / "List skill backups kept on this machine; add a name to restore one"; `agent lock` / `agent lock status` / "Whether this machine is locked; agent lock and agent unlock change it"; `agent follow-moves` / `agent follow-moves status` / "Whether this machine follows a moved controller; on or off changes it"; `agent terminal` / `agent terminal status` / "This machine's terminal access; setup, enable or disable changes it"; `agent service` / `agent service status` / "The system service that keeps the agent running; install or uninstall changes it"; `agent set-server` / same / "Press e to add the new controller URL"; `agent skill import` / same / "Press e to add --agent and --name; sends one skill to reet for review".
  - setup: `setup inspect` / same / "Press e to select a snapshot or profile; reads its header"; `setup verify` / same / "Press e to select a snapshot or profile; compares it with this machine"; `setup journals` / same / "List local apply and rollback records"; `setup health` / same / "Local evidence and sign-in guidance for each agent"; `setup fetch` / same / "Press e to add --s3 and a snapshot to download"; `setup remote` / `setup remote list` / "Read the configured S3 snapshot prefix; test, delete and prune manage it"; `setup prune` / same / "Press e to add --keep N; previews old local snapshots to remove"; `setup support` / same / "Per-agent component and restore support".

- [ ] **Step 1: Write the failing test**

```go
// internal/scan/agent_apply_test.go, after the "on" call at :36-44
if !strings.Contains(out.String(), "This machine will follow your library: Active skills are installed, Archived and Deleted ones are removed, with a backup beside the skills folder.") || strings.Contains(out.String(), "approve") {
	t.Fatalf("on: %q", out.String())
}

// internal/cliui/home_test.go
func TestNewCatalogueEntriesOnlyRead(t *testing.T) {
	var ref bytes.Buffer
	Reference(&ref)
	for _, line := range []string{"`reet agent allow-apply status`", "`reet agent restore --list`", "`reet agent lock status`", "`reet agent follow-moves status`",
		"`reet agent terminal status`", "`reet agent service status`", "`reet agent run`", "`reet setup remote list`", "`reet setup verify`", "`reet setup support`"} {
		if !strings.Contains(ref.String(), "- "+line) {
			t.Fatal(line)
		}
	}
	for _, bare := range []string{"`reet agent allow-apply`", "`reet agent lock`", "`reet agent unlock`", "`reet agent service`", "`reet setup remote`"} {
		if strings.Contains(ref.String(), "- "+bare+" ") {
			t.Fatalf("%s would run bare from home", bare)
		}
	}
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/scan -run TestAgentAllowApply -count=1; go test ./internal/cliui -run TestNewCatalogueEntriesOnlyRead -count=1`
Expected: FAIL with `on: "Remote apply enabled locally for fixture. Plans you approve in the web UI can now change this machine's skills; removals are backed up beside the skills folder.\n"` and with "`reet agent allow-apply status`".

- [ ] **Step 3: Replace the sentences and add the catalogue children**

Consent (no logic change; the leads "Remote apply enabled locally" and "Remote apply enabled: %t" stay, tests pin them):
- `agent_apply.go:18` help: usage, then "Allow or refuse reet changing this enrolled machine's skills (off by default).\nWhen it is on, this machine follows your library: Active skills are installed, Archived and Deleted ones are removed, with a backup. Scans work either way. A running agent picks up the change on its next poll."
- `:40`: "Remote apply enabled locally for %s. This machine will follow your library: Active skills are installed, Archived and Deleted ones are removed, with a backup beside the skills folder.\n"
- `:42`: "Remote apply disabled for %s. Scans still work; this machine's skills are left as they are until you turn it on again.\n"
- `:30-32` comment: "that is what stops the controller gaining write access on its own."
- `agent.go:272`: "allow reet to install and remove skills on this machine so it follows your library"
- `agent.go:412`: "Run reet agent run --config %q to report this machine's skills and follow your library."

Setups:
- `components.go:68`: "This report cannot recreate a setup: it holds summaries, not values. Use reet setup backup and reet setup restore for that."
- `snapshot.go:116`: "This is a preview: nothing is written. Run reet setup backup without --preview to write an encrypted snapshot."
- `profile.go:304`: "Profiles are local named snapshot revisions; reet setup profile push sends one to your account and pull brings it to another machine."
- `setup_s3.go:189`: delete the element (`remote test`, `delete` and `prune` exist, `cli.go:59`).
- `policy.go:314`: "Discovered instruction files are selected as whole bounded text; unlisted instruction locations are not inventoried."
- `cli.go:1206`: `"; export policy declared"`.
- `cli.go:34,327`: add ` [--machine NAME]` after `[--project PATH]` (the flag is defined at `:305`).

- [ ] **Step 4: Run the tests and see them pass**

Run: `go run ./cmd/command-reference > docs/cli-reference.md && go test ./internal/scan ./internal/setup ./internal/cliui -count=1`
Expected: PASS (`TestCommandReferenceAndHelpComeFromTheCatalog` checks the regenerated reference)

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/CLI-SAYS-TODAY-1.md`, changelog fragment `changelog.d/cli-says-today.md`, then:

```bash
git add internal/scan internal/setup internal/cliui docs/cli-reference.md docs/handoffs/log/CLI-SAYS-TODAY-1.md changelog.d/cli-says-today.md
git commit -m "Make the CLI describe following the library and list every agent and setup command"
```

### Task 6: The docs describe the product as it is

Closes: G-7, G-12, B-18, F-14, the doc parts of A-16 and C-15. **Depends on decision D2** for one paragraph: if a reviewed import stays Active, the paragraph says it "becomes Active at once and is installed on every machine, as Keep does".

**Files:**
- Modify: `mkdocs.yml:102-116` (add four lines to `exclude_docs`), `:148`, `:171-173` (remove the four nav lines)
- Modify: `docs/index.md:90`, `docs/quick-start.md:46,55,89`, `docs/self-host-mcp-server.md:55,56,58,112`, `docs/mcp.md:428-438`, `mcp/README.md:13,86,193-194`, `docs/environment-sync.md:35,37,84,86,88`, `docs/setup-discovery.md:271-276,356-357,385-386,453-457,519-521`, `docs/remote-agents-without-a-vpn.md:14,53`, `docs/sync-skills-between-machines.md:14` and one new paragraph, `docs/terminal-controller-commands.md:131`, `docs/start-agent-session.md:285`
- Test: `mkdocs build --strict` and `python scripts/check-docs.py` (the docs workflow, `.github/workflows/docs.yml:79`)

**Interfaces:**
- Consumes: the label of the step that makes an imported skill Active, from plan B's B-3 task (written below as **Make Active**). Plan F owns the words about sessions at `docs/environment-sync.md:88`; leave them.
- Produces: `browser-skill-import.md`, `machine-skill-import.md`, `machine-content-observations.md` and `add-machine-in-context.md` stay in the repository and leave the site, as the other stage notes did; their stale introductions (B-18, F-14) are not rewritten, and the public account of importing is the new paragraph below. `README.md:299` links the file on the forge and stays.

- [ ] **Step 1: Write the failing check**

```bash
N='(browser-skill-import|machine-skill-import|machine-content-observations|add-machine-in-context)\.md'
grep -nE "^ +- .*$N" mkdocs.yml
grep -rnE "$N" docs --include=*.md | grep -vE "^docs/($N|handoffs/|superpowers/|research/|design/|ui-verification\.md|agent-usage-review\.md)"
grep -nE "review the exact sync plan|exact plan to review|saved sync plans, lists|unignore entries|environment_has_pins|environment_has_receipts|reference scan|target references|translation remain unimplemented\. Digests|not-implemented error|credential escrow and UI|^verification remain unimplemented|post-restore verification remain|S3 delivery and cross-OS|future rollback command|personal token private|Go 1\.26|plans approved in the web UI|Connecting an empty machine|A reference conflict|rescanned and synced|does not install or execute|execute and install skills" \
  docs/index.md docs/quick-start.md docs/self-host-mcp-server.md docs/mcp.md mcp/README.md docs/environment-sync.md docs/setup-discovery.md docs/remote-agents-without-a-vpn.md
```

- [ ] **Step 2: Run it and see it fail**

Run: the three commands above.
Expected: FAIL: 4 nav lines (`mkdocs.yml:148,171-173`), 5 links (`terminal-controller-commands.md:131`, `sync-skills-between-machines.md:14`, `quick-start.md:55`, `remote-agents-without-a-vpn.md:14`, `start-agent-session.md:285`) and 26 stale lines; no output from any of the three is the pass.

- [ ] **Step 3: Edit the passages**

- `docs/index.md:90`: heading "A library every machine follows"; text "Collect the skills you use and mark each Active or Archived. Every connected machine installs the Active ones and removes the rest, with a backup."
- `docs/quick-start.md:46`: "…run it on the machine you want to connect. It asks for the enrolment code the dialog shows; a code works once, for 15 minutes." `:55`: "[Remote agents without a VPN](remote-agents-without-a-vpn.md) explains enrolment and the machine's local controls." (keep the sentence about terminal access). `:89`: "[Sync skills between machines](sync-skills-between-machines.md): every machine follows your library."
- `docs/self-host-mcp-server.md:55`: "- **Read only** can search your skills and personal notes, tags, inventories, lists you can access, machines and recent activity." `:56`: end at "…create personal lists and add list skills." `:58`: "…or list sharing, or execute skills. A skill it adds or makes Active is installed on every connected machine." `:112`: "- The MCP server reads and manages your library. It does not execute skills; the machines install what the library holds."
- `docs/mcp.md:430-438`: "Environment reports can be deleted or merged by ID. Deletes and merges default to a dry run and need `confirm: true`. A delete refuses a report that still has skills (`environment_has_skills`) unless `force: true`. A merge has no `force`." then the sentence beginning "Owner settings can prune". After `:428` add: "Skill replies still carry `bookmarked` and `used` for the JSON backup; read `status`."
- `mcp/README.md:13`: "Go 1.27". `:86`: "…Defaults to dry run; deletion refuses non-empty reports unless `force`." `:193-194`: drop the two codes.
- `docs/environment-sync.md:35`: "…or count as a complete scan." `:37`: "A machine with no skills yet is connected the same way, from **Machines → Add a machine**. An empty scan registers it." `:84`: "If the merge is refused, reconciliation stops before the scan is imported." `:86`: replace the sentence about rescanning from Machines with "An enrolled machine checks its skills on every poll and needs no rescan; **Machines** gives a rescan command to copy for the others." `:88`: delete " and target references"; "Reference snapshots used by other targets and name aliases remain." becomes "Name aliases remain."
- `docs/setup-discovery.md:271-276`: "This is not a backup or a manifest. Digests cover selected component content only; they are not file digests, repository provenance or proof that a setup can be restored. Run `reet setup backup --preview` to see the selection first; without `--preview` the command writes a passphrase-encrypted snapshot. Cross-OS translation and dependency resolution are not performed." `:356-357`: "`reet setup remote list`, `test`, `delete` and `prune` read, check and manage the remote objects. Credential escrow is not implemented." `:385-386`: delete the sentence. `:453`: "kept for `reet setup rollback`". `:455-457`: "Dependency and version resolution and cross-OS translation are not performed. `reet setup verify` compares the result and `reet setup rollback` reverses it." `:519-521`: "Runtime health checks, dependency and version resolution and cross-OS translation are not performed."
- `docs/remote-agents-without-a-vpn.md:53`: "`--allow-apply` is optional. It lets reet install and remove skills on this machine so it follows your library. Without it, the machine still reports its skills and nothing on it is changed." `:14` and `docs/sync-skills-between-machines.md:14`: remove the `related:` entry. `docs/terminal-controller-commands.md:131`: link `[Sync skills between machines](sync-skills-between-machines.md)` instead. `docs/start-agent-session.md:285`: "**Not listed? Add a machine** opens the Add a machine dialog." (no link).
- New paragraph in `docs/sync-skills-between-machines.md`, at the end of "Review skills found on a machine" (before `:45`): "**Import a machine skill…** on **Machines** brings in one skill from one machine after you review its files. It lands **Archived**: nothing is installed anywhere until you choose **Make Active** on the Skills page. **Keep** under New on a machine is the quick way: the skill becomes Active at once and goes to every machine."

- [ ] **Step 4: Run the checks and see them pass**

Run: the three greps (no output), then `mkdocs build --strict && python scripts/check-docs.py`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/DOCS-MATCH-PRODUCT-1.md`; no changelog fragment (nothing in a running reet changes), then:

```bash
git add docs mcp/README.md mkdocs.yml
git commit -m "Bring the public docs in line with a library every machine follows"
```

### Task 7: Pausing, resuming and revoking a machine appear in Activity

Closes: G-13.

**Files:**
- Modify: `internal/api/sync_control.go:121-134`
- Modify: `web/src/lib/events.ts:110` (label) and `:443` (group `agents`)
- Test: `internal/api/sync_control_test.go`, `web/src/lib/events.test.mjs`

**Interfaces:**
- Consumes: `mcpAccounts`, `mcpJSON`; `st.EnrollSyncAgent`, `st.ListEventsFor(uid, 50, "")`; `s.eventRequest`.
- Produces: event action `sync-agent-control` (new) with detail `{"agent", "host", "action"}`. Labels: "Paused sync on <host>", "Resumed sync on <host>", "Revoked the enrolment of <host>", "Turned automatic updates on for <host>", "Turned automatic updates off for <host>"; without a host, "a machine".

- [ ] **Step 1: Write the failing test**

```go
func TestMachineControlLeavesAnActivityRecord(t *testing.T) {
	ts, st, browser, uid := mcpAccounts(t)
	a, _, err := st.EnrollSyncAgent(uid, "laptop", "test")
	if err != nil {
		t.Fatal(err)
	}
	before, _ := st.ListEventsFor(uid, 50, "")
	mcpJSON(t, browser, ts, "PATCH", "/api/v2/sync/agents", map[string]any{"id": "nope", "action": "pause"}, 200)
	mcpJSON(t, browser, ts, "PATCH", "/api/v2/sync/agents", map[string]any{"id": a.ID, "action": "pause"}, 200)
	after, _ := st.ListEventsFor(uid, 50, "")
	if len(after) != len(before)+1 || after[0].Action != "sync-agent-control" || !strings.Contains(after[0].Detail, `"host":"laptop"`) || !strings.Contains(after[0].Detail, `"action":"pause"`) {
		t.Fatalf("events: %d then %d, newest %+v", len(before), len(after), after[0])
	}
}
```

```js
// web/src/lib/events.test.mjs
test('machine control events name the machine', () => {
  assert.equal(eventLabel(event('sync-agent-control', { host: 'laptop', action: 'pause' })), 'Paused sync on laptop')
  assert.equal(eventLabel(event('sync-agent-control', { host: 'laptop', action: 'revoke' })), 'Revoked the enrolment of laptop')
  assert.equal(eventLabel(event('sync-agent-control', { action: 'auto-update-off' })), 'Turned automatic updates off for a machine')
  assert.equal(eventCategory(event('sync-agent-control', { action: 'resume' })), 'agents')
})
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestMachineControlLeavesAnActivityRecord -count=1`
Expected: FAIL with "events: 9 then 9"

- [ ] **Step 3: Record the event in `controlSyncAgent` and label it in `eventLabel`**

Read the host from `s.st.SyncAgentsFor(uid)` before the change (a revoke deletes the row); write the event only when the id was one of this account's machines and the change succeeded.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -run 'TestMachineControl|TestSyncControls' -count=1 && cd web && node src/lib/events.test.mjs`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/MACHINE-CONTROL-ACTIVITY-1.md`, changelog fragment `changelog.d/machine-control-activity.md`, then:

```bash
git add internal/api web/src/lib/events.ts web/src/lib/events.test.mjs docs/handoffs/log/MACHINE-CONTROL-ACTIVITY-1.md changelog.d/machine-control-activity.md
git commit -m "Record pausing, resuming and revoking a machine in Activity"
```

### Task 8: Retired routes answer plainly and the old engine's remnants are gone

Closes: G-9, A-16 (code), D-6 (the dead route and its client function).

**Files:**
- Modify: `internal/api/api.go:351-353,355,357-358` (six registrations), `internal/api/library_skills.go:381-398,413-499,513-582` (`remove`, `removeShelfSkills`, `refresh`, `resolve`, `installCopy`, `bulkAction`, `patchMany`, `removeMany`), `internal/store/store_users.go:812` (`ResolveFor`, then unused)
- Modify: `internal/api/sync_control.go:26,37-51,112-117,136-148`, `internal/store/store_sync_jobs.go:122-135` (`QueueSyncJob`), `internal/store/store_sync_control.go:26,163,168,270,289-290`, `internal/api/sync.go:53-56`, `internal/scan/agent.go:762,769-770`
- Modify: `internal/api/mcp_access.go:47` (drop `"PATCH /api/tag"`)
- Delete: `internal/api/terminal_skills_install.go`, `internal/api/terminal_skills_install_test.go`; modify `internal/api/terminal.go:57`, `web/src/lib/terminal/api.ts:351-354`, `web/src/lib/terminal/skills.test.mjs:90-101`
- Test: `internal/api/api_test.go` and the tests listed in Step 3

**Interfaces:**
- Consumes: `newSrv`, `do`, `deadFetcher` (`internal/api/api_test.go`); `syncEngineRemoved` (`sync_control.go:56-58`).
- Produces: `shelfRouteRemoved` (new) answering 410 "This route is retired. Delete skills with POST /api/v2/skills/delete, change a status with POST /api/v2/skills/status and change one skill with PATCH /api/skill." for the six shelf routes; `POST /api/v2/sync/jobs` joins the `syncEngineRemoved` list; `POST /api/v2/terminal/sessions/{id}/skills/install` is deleted outright (no client ever called it). `GET /api/v2/sync` no longer carries `runs`, `targets` or `agents[].keepSynced`. The `keep_synced` column stays in `sync_agents` (unread; no migration). Plan D owns the doc for D-6.

- [ ] **Step 1: Write the failing test**

```go
func TestRetiredShelfRoutesSayWhatReplacesThem(t *testing.T) {
	srv := newSrv(t, deadFetcher(t), "")
	do(t, srv, "POST", "/api/skills", `{"input":"a/b/one"}`)
	for _, c := range [][3]string{
		{"DELETE", "/api/skill?id=a/b/one", ""}, {"POST", "/api/skills/remove", `{"ids":["a/b/one"]}`}, {"PATCH", "/api/skills", `{"ids":["a/b/one"],"liked":true}`},
		{"POST", "/api/skill/refresh", `{"id":"a/b/one"}`}, {"POST", "/api/skill/resolve", `{"id":"a/b/one"}`}, {"POST", "/api/skill/install-copy", `{"id":"a/b/one"}`},
	} {
		if code, body := do(t, srv, c[0], c[1], c[2]); code != 410 || !strings.Contains(body, "POST /api/v2/skills/delete") {
			t.Fatalf("%s %s: %d %s", c[0], c[1], code, body)
		}
	}
	if code, body := do(t, srv, "POST", "/api/v2/sync/jobs", `{}`); code != 410 || !strings.Contains(body, "old sync") {
		t.Fatalf("jobs: %d %s", code, body)
	}
	if _, body := do(t, srv, "GET", "/api/skills", ""); !strings.Contains(body, `"a/b/one"`) {
		t.Fatal("the skill was removed by a retired route")
	}
	if _, body := do(t, srv, "GET", "/api/v2/sync", ""); strings.Contains(body, `"runs"`) || strings.Contains(body, `"targets"`) {
		t.Fatal(body)
	}
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestRetiredShelfRoutesSayWhatReplacesThem -count=1`
Expected: FAIL with `DELETE /api/skill?id=a/b/one: 409 {"code":"no-copy",…`

- [ ] **Step 3: Delete the handlers, register the 410s, and move the tests that used them**

- Tests that set up through the removed routes switch to `POST /api/v2/skills/delete` or are deleted with the behaviour: `internal/api/api_test.go:289,299,302,437,504,509,564,568,583,595,598`, `skills_v2_test.go:731,754,763,766,770,787,842,843,948`, `background_workers_test.go:120`, `hosted_test.go:172`.
- `POST /api/v2/sync/jobs`: delete `queueSyncJob` and `QueueSyncJob`; drop the route from the loops at `machine_auth_test.go:109`, `skill_reconcile_test.go:179`, `sync_control_test.go:55`, and the three assertions on `QueueSyncJob` (`skill_reconcile_test.go:794`, `store_sync_updates_test.go:292`, `store_sync_control_test.go:104`).
- Connector: delete `case "scan"` at `internal/scan/agent.go:769-770` (the `default` branch already answers an unknown kind) and reword the comment at `:762` to "one kind of job: a binary update".
- `keep_synced`: remove the enrolment call and `a.KeepSynced = true` (`sync_control.go:112-117`), the field, its place in `agentCols`, both `Scan`s and the `keep-sync-on`/`keep-sync-off` case; `enrol_test.go:108` drops `!got.Agent.KeepSynced`; the storage-fault tests at `sync_control_storage_test.go:48` and `machine_auth_storage_test.go:49` rename `auto_update` instead.
- Web: delete the comment, `SkillAdded`, `withTimeout` and `addSessionSkill` (`web/src/lib/terminal/api.ts:351-354`; `withTimeout` has no other caller) and the test at `skills.test.mjs:90-101`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go build ./... && go vet ./... && go test ./internal/api ./internal/store ./internal/scan -count=1 && cd web && npm test`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RETIRED-ROUTES-1.md`, changelog fragment `changelog.d/retired-shelf-routes.md` (names the six routes and what to call now), then:

```bash
git add internal web/src docs/handoffs/log/RETIRED-ROUTES-1.md changelog.d/retired-shelf-routes.md
git commit -m "Retire six shelf routes and the last pieces of the job-based sync"
```

### Task 9: Exports and the admin overview say Active and Archived, and the old stage flags are refused

Closes: B-13, G-10 (except the two reply fields, see Not planned).

**Files:**
- Modify: `internal/api/export.go:262-272` (Markdown groups), `:302,312-314` (CSV columns)
- Modify: `internal/api/admin_settings.go:49-57,85`, `web/src/lib/AdminOverview.svelte:42-45`, `web/src/lib/api.ts:91-94,917`
- Modify: `internal/api/library_skills.go:304-310` (delete), `:276-290` (`add`), the `patch` handler and `patchEvent` `:359-373`, `internal/api/hosted.go:234-235` (comment)
- Test: `internal/api/api_test.go:230-236,641-655`

**Interfaces:**
- Consumes: `stageLabel(sk store.Skill) string` (`internal/api/library_skills.go:16-30`), `store.LibraryCounts{All, Liked, Active, Archived}` (already in the admin reply as `counts`).
- Produces: Markdown export headings in the order "Active", "Archived", then "In use", "To test", "Parked" only for rows with no library status; CSV header `id,name,stage,source,url,installs,installs_week,liked,notes,tags,environments`; admin reply without `stages`; `PATCH /api/skill` and `POST /api/skills` answer 400 "bookmarked and used are retired. Send status active or archived." when either field is present. `store.Patch`, the `shelf.used` and `shelf.bookmarked` columns and `internal/api/skill_import.go:128-132` are left alone: scans and the JSON backup still write through them.

- [ ] **Step 1: Write the failing test**

```go
// internal/api/api_test.go, in TestFilteredMarkdownAndCSV (:641), replacing the two checks
if code != 200 || !strings.Contains(md, "## Active") || strings.Contains(md, "## Parked") {
	t.Fatalf("markdown: %d %s", code, md)
}
if code != 200 || !strings.Contains(csvOut, "id,name,stage,source,url,installs,installs_week,liked,notes,tags,environments") || !strings.Contains(csvOut, "a/b/one,one,Active,") {
	t.Fatalf("csv: %d %s", code, csvOut)
}
// and a new test
func TestStageFlagsAreRefused(t *testing.T) {
	srv := newSrv(t, deadFetcher(t), "")
	do(t, srv, "POST", "/api/skills", `{"input":"a/b/one"}`)
	for _, c := range [][3]string{{"PATCH", "/api/skill", `{"id":"a/b/one","used":true}`}, {"POST", "/api/skills", `{"input":"a/b/two","bookmarked":true}`}} {
		if code, body := do(t, srv, c[0], c[1], c[2]); code != 400 || !strings.Contains(body, "bookmarked and used are retired. Send status active or archived.") {
			t.Fatalf("%s %s: %d %s", c[0], c[1], code, body)
		}
	}
	if _, body := do(t, srv, "GET", "/api/admin/status", ""); strings.Contains(body, `"stages"`) || !strings.Contains(body, `"active":1`) {
		t.Fatal(body)
	}
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run 'TestFilteredMarkdownAndCSV|TestStageFlagsAreRefused' -count=1`
Expected: FAIL with "markdown: 200 # reet.sh library" followed by "## Parked"

- [ ] **Step 3: Group the exports by `stageLabel`, drop `stages`, refuse the two flags**

`markdown` groups by `stageLabel(s)` in the order given under Produces. `adminStatus` drops the `stages` loop; `AdminOverview.svelte:42-45` shows `status.counts.active` "active" and `status.counts.archived` "archived"; the web `Counts` type becomes `{ all, liked, active, archived }`, `Tab` and `Flags` lose `bookmarked` and `used`. Deleting `library_skills.go:304-310` makes adding a skill from someone's page on this reet keep an Archived skill Archived, as a GitHub skill does. The test at `api_test.go:230-236` sends `"status":"active"` in place of `"bookmarked":true`. Reword the comment at `hosted.go:234-235` to "puts it in the author's library as Active". Not built: removing the `stage` alias on `POST /api/v2/skills/bulk` (`tidy.go:413-441`) and the `stage` query filter; both only map to a status.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -count=1 && cd web && npm test`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/STAGES-AT-THE-EDGE-1.md`, changelog fragment `changelog.d/exports-active-archived.md` (says the CSV loses two columns), then:

```bash
git add internal/api web/src docs/handoffs/log/STAGES-AT-THE-EDGE-1.md changelog.d/exports-active-archived.md
git commit -m "Export and count skills as Active and Archived and refuse the old stage flags"
```

### Task 10: An Active skill's card no longer says "Off every machine" when no machine is following

Closes: G-14.

**Files:**
- Modify: `web/src/lib/skills/skillsPage.ts:39-42,85`, `web/src/lib/api.ts:661`
- Test: `web/src/lib/skills/skillsPage.test.mjs:26,39-41,49`

**Interfaces:**
- Consumes: `healthLine(h: SkillHealth, status?: SkillRow['status'])`; the store gives state `off` with `total: 0` when no unpaused, current machine exists (`internal/store/store_skill_reports.go:546-551`) and never gives a card `needs-update` (`:63`).
- Produces: copy "No machine is following your library yet" (tone `off`) for an Active skill in state `off`; "Off every machine" stays for an Archived one. `HealthState` loses `'needs-update'`; `SyncMachineState` (`api.ts:722`) keeps it.

- [ ] **Step 1: Write the failing test**

```js
// web/src/lib/skills/skillsPage.test.mjs, in 'healthLine words every state'
assert.equal(healthLine(h('off'), 'active').text, 'No machine is following your library yet')
assert.equal(healthLine(h('off'), 'active').tone, 'off')
assert.equal(healthLine(h('off'), 'archived').text, 'Off every machine')
assert.equal(healthLine(h('needs-update')).text, 'Checking')
```

- [ ] **Step 2: Run it and see it fail**

Run: `cd web && npm ci && node src/lib/skills/skillsPage.test.mjs` (the runner is plain node, `web/scripts/run-tests.mjs`)
Expected: FAIL with an AssertionError: 'Off every machine' !== 'No machine is following your library yet'

- [ ] **Step 3: Change the `off` case of `healthLine` and delete its `needs-update` case**

Remove `'needs-update'` from the list in `onMachines` (`:85`) and from `HealthState`; delete the three `needs-update` rows of the test table (`:26,39,40`) and the name from the list at `:49`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `cd web && npm test`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SKILL-CARD-NO-MACHINE-1.md`, changelog fragment `changelog.d/skill-card-no-machine.md`, then:

```bash
git add web/src docs/handoffs/log/SKILL-CARD-NO-MACHINE-1.md changelog.d/skill-card-no-machine.md
git commit -m "Say when no machine is following the library on a skill card"
```

## Not planned

- G-1: plan A's task (decision D6); Task 1 here only hides the other accounts-only controls.
- G-2: handled outside this plan by its owner.
- G-8 and B-17: plan B retires the `/library` page (decision D7).
- G-10, the `bookmarked` and `used` fields on a full skill reply: they are `store.Skill`'s JSON, which the JSON backup reads back (plan B, decision D8); they go with plan B's full export. Task 6 tells agents to read `status`. `SyncJob.targetId` and `plan` in `web/src/lib/api.ts:1624` mirror fields an update job still carries.
- C-15, the values `backup: not_implemented`, `restore: not_implemented` and `declared_not_implemented` in `reet setup scan --json` (`internal/setup/discovery.go:119`, `policy.go:63`, `docs/setup-discovery.md:82-86`): a versioned report that three tests pin; new values need a schema decision that belongs with plan C's setup work.
- `mcp/evaluations/README.md:35-44` (G-10 evidence): the titles name evaluation tasks as they were run; they change when the evaluation is run again.
- The `keep_synced` column: left in the table, unread, to avoid a migration for a dead column.
- Pause and resume, skill text, History and Skill insights over MCP (G-5): not asked for; setups over MCP is plan C's. The doc for D-6 is plan D's.

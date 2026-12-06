# Machines Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A machine keeps one identity that only its owner can change, chats on it carry everything the controller asks for, removing it does what the dialog says, and every surface (web, CLI, MCP, docs) tells the same story about it.

**Architecture:** Nothing new is introduced: the enrolment row (`sync_agents`), inventory (`environments`), aliases and the terminal broker stay as they are. Each task closes one hole in how those are joined: a feature list that was not passed on, a name that could be taken over, a removal that left work running, lists of agents that drifted apart. Where two places need one fact, the fact gets one exported name and a test that fails when a copy drifts.

**Tech Stack:** Go 1.27 (controller `internal/api`, `internal/store`, `internal/terminalbroker`; connector `internal/scan`, `internal/agenthealth`), SQLite, Svelte 5 web app, TypeScript MCP package (`mcp/`), POSIX shell installer (`scripts/install.sh`).

**Spec:** `docs/superpowers/specs/2026-12-05-machines-skills-setups-audit.md` (findings F-1, F-2, F-5, F-6, F-7, F-9, F-10, F-11, F-13, F-15, L-1)

Paths, lines and names were checked at `c631c63` (`61002e2` plus the spec commit and one merge; no file named below
changed between the two; `a21a387`, the head when this plan was finished, adds only the other plans). Scratch versions of the tests in Tasks 1, 3, 4, 5, 6 and 9 were run through `-overlay` and
fail today with the messages quoted.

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

1. A connector built before Task 2 runs `reet agent enroll --again` against an updated controller: it sends no
   `replaces`, so it must be refused with the sentence that says to update, and the code must still work afterwards
   (test in Task 2, `TestAnOlderEnrolAgainIsRefusedAndKeepsTheCode`).
2. Remove machine pressed while the machine is switched off: the request must return at once, remove every row and
   never wait on a machine that cannot answer (test in Task 3, `TestRemovingAnOfflineMachineStillRemovesIt`).
3. A machine's own `reet scan --env NAME --reconcile`, run again from cron every day, must keep succeeding after
   Task 5 refuses the cross-machine case (last two assertions of the test in Task 5).
4. An administrator who had set "0" for server reports before Task 4 keeps pruning off, and a server report that
   still lists skills is never pruned (cases `"0"` and `busy` in the test in Task 4).
5. `reet agent enroll --again` on a renamed machine with a mistyped code: nothing may change, the recorded hostname
   included, and the next try with a good code must work (middle of the test in Task 6).

---

### Task 1: Chats show tool details, token usage, the whole model list and background work

Closes: F-1.

**Files:**
- Modify: `internal/agenthealth/agent.go:104-106` (four fields beside `acpProvider`), `:1140-1142`
  (`negotiateFeatures`), `:1278-1289` (`terminalFeatures`)
- Test: `internal/agenthealth/features_passed_on_test.go` (new)

**Interfaces:**
- Consumes: none. The four feature names are already advertised by `agreedControlFeatures`
  (`internal/api/private_control.go:18-24`) and read by the dispatcher (`internal/terminalagent/conn.go:104-112`).
- Produces: `AgentConfig.acpToolDetails`, `.acpModelCatalogue`, `.acpUsage`, `.acpBackground` (new, unexported
  `bool`). No protocol change.

- [ ] **Step 1: Write the failing tests**

```go
// The dispatcher sees only the list terminalFeatures builds: a feature it reads and that list cannot carry is dead.
func TestEveryFeatureTheDispatcherReadsIsPassedOn(t *testing.T) {
	files, _ := filepath.Glob("../terminalagent/*.go")
	name := regexp.MustCompile(`terminalproto\.([A-Za-z0-9]+Feature)\b`)
	read := map[string]bool{} // every match in the non-test files
	// ... fill read; body := the text of func terminalFeatures( in agent.go, up to the next "\nfunc "
	var missing []string // every read name with no "terminalproto."+name in body, sorted
	if len(missing) != 0 {
		t.Errorf("the dispatcher reads features the connector never passes on: %v", missing)
	}
}

func TestTheFourChatFeaturesFollowTheControllerAdvertisement(t *testing.T) {
	four := []string{terminalproto.ACPToolDetailsFeature, terminalproto.ACPModelCatalogueFeature, terminalproto.ACPUsageFeature, terminalproto.ACPBackgroundFeature}
	for _, advertised := range []string{strings.Join(four, ","), ""} {
		cfg := AgentConfig{}
		negotiateFeatures(&cfg, advertised)
		got := terminalproto.ParseFeatures(terminalFeatures(cfg))
		for _, f := range four {
			if got.Has(f) != (advertised != "") {
				t.Errorf("advertised %q: %s passed on = %v", advertised, f, got.Has(f))
			}
		}
	}
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/agenthealth -run 'TestEveryFeatureTheDispatcherReadsIsPassedOn|TestTheFourChatFeaturesFollowTheControllerAdvertisement' -count=1`
Expected: FAIL with "the dispatcher reads features the connector never passes on: [ACPBackgroundFeature
ACPModelCatalogueFeature ACPToolDetailsFeature ACPUsageFeature]" and four lines "acp-…-v1 passed on = false".

- [ ] **Step 3: Negotiate the four and pass them on in `internal/agenthealth/agent.go`**

In `negotiateFeatures`, beside `cfg.acpPreviews = …` (line 1142), set each field with
`features.Has(terminalproto.ACP…Feature)` (`features` is parsed at line 1129). In `terminalFeatures`, beside the
`cfg.acpPreviews` block (line 1278), append each constant when its field is set. No `Supports…` helpers are added.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/agenthealth ./internal/terminalagent -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/CHAT-FEATURES-PASSED-ON-1.md`, changelog fragment `changelog.d/chat-features-passed-on.md`
(`- **Chats show what tools did and count tokens**:` tool rows carry command, path and diff, token usage and context
left fill in, model lists are whole, background work is counted; each machine needs the new reet), then:

```bash
git add internal/agenthealth docs/handoffs/log/CHAT-FEATURES-PASSED-ON-1.md changelog.d/chat-features-passed-on.md
git commit -m "Pass the four chat features on to the terminal dispatcher"
```

### Task 2: An enrolment code can no longer take over a machine that is already enrolled

Closes: F-2.

**Files:**
- Modify: `internal/store/store_enrol.go:36-99` (comment, signature, refusal), `internal/api/sync_control.go:75-90`
  (input field, argument), `internal/scan/agent_enrol_again.go:38` (send `replaces`), `internal/scan/agent.go:385-394`
  (print a 409's sentence by itself), `docs/controller-sync.md:26`
- Test: `internal/store/store_enrol_test.go` (rewrite `TestEnrolCodeReplacesAMachineOfTheSameName`, lines 71-108),
  `internal/api/enrol_test.go`; the new argument at `store_enrol_test.go:33,62,88,104,126`,
  `store_enrol_atomic_test.go:21,27,45`, `store_unauthenticated_reads_test.go:41` (pass `""`)

**Interfaces:**
- Consumes: none.
- Produces: `func (s *Store) EnrolWithCode(hash, host, version, commit, replaces string) (uid int64, a SyncAgent,
  secret string, replaced bool, err error)`; `type EnrolNameTaken string` (new, with `Error() string`, the pattern of
  `SkillRetryRefused` in `store_sync_machines.go:65-67`); request field `"replaces"` (an enrolment id) on
  `POST /api/v2/sync/agents`.

- [ ] **Step 1: Write the failing tests**

```go
// internal/store/store_enrol_test.go (package store_test; storetest.Open as its neighbours)
func TestEnrolCodeUnderATakenNameIsRefusedAndKeepsTheCode(t *testing.T) {
	st, _ := storetest.Open(t)
	defer st.Close()
	uid, _ := st.DefaultOwner()
	desk, deskSecret, _ := st.EnrollSyncAgent(uid, "desktop", "test")
	_ = st.TouchEnvironmentFor(uid, "old-laptop", "claude", "", "")
	_ = st.MergeMachinesFor(uid, "old-laptop", "desktop") // old-laptop is now another name for desktop
	_ = st.CreateEnrolCode(uid, "code", time.Now().Add(time.Minute).UnixMilli(), 20)
	for name, want := range map[string]string{
		"Desktop":    "A machine called desktop is already enrolled. Choose another name, or remove desktop under Machines first. If this is that machine, run reet agent enroll --again on it with an up-to-date reet.",
		"old-laptop": "old-laptop is another name for desktop, which is already enrolled. Choose another name.",
	} {
		_, _, _, _, err := st.EnrolWithCode("code", name, "test", "", "")
		var taken store.EnrolNameTaken
		if !errors.As(err, &taken) || string(taken) != want {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, _, err := st.AuthenticateRemoteAgent(desk.ID, deskSecret, "test"); err != nil {
		t.Fatal("the real machine was locked out")
	}
	// The refusals did not spend the code; --again's request (it names the id) still replaces in place.
	if _, a, _, replaced, err := st.EnrolWithCode("code", "desktop", "test", "", desk.ID); err != nil || !replaced || a.ID != desk.ID {
		t.Fatalf("again: %+v %v %v", a, replaced, err)
	}
}

// internal/api/enrol_test.go (newEnrolAccounts, e.enrol, e.newCode, do)
func TestAnOlderEnrolAgainIsRefusedAndKeepsTheCode(t *testing.T) {
	e := newEnrolAccounts(t)
	if status, body := e.enrol(t, "studio", "X-Reet-Token", e.token); status != 201 {
		t.Fatal(status, body)
	}
	code := e.newCode(t)
	status, body := e.enrol(t, "studio", "X-Reet-Token", code) // no "replaces": what an older connector sends
	if status != 409 || !strings.Contains(body, "run reet agent enroll --again on it with an up-to-date reet") {
		t.Fatalf("%d %s", status, body)
	}
	if status, body = e.enrol(t, "studio-2", "X-Reet-Token", code); status != 201 {
		t.Fatalf("the refusal spent the code: %d %s", status, body)
	}
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/store -run TestEnrolCodeUnderATakenNameIsRefusedAndKeepsTheCode -count=1`
Expected: FAIL to build with "too many arguments in call to st.EnrolWithCode".
Run: `go test ./internal/api -run TestAnOlderEnrolAgainIsRefusedAndKeepsTheCode -count=1`
Expected: FAIL with "201 {"agent":…" (the machine was replaced in place).

- [ ] **Step 3: Refuse in `EnrolWithCode`, name the machine in `enrolAgain`**

In the transaction, after `existing` is found (`store_enrol.go:79`): replace in place only when
`replaces == existing.ID`; otherwise `return EnrolNameTaken(...)` with the first sentence, or the second when
`!strings.EqualFold(host, canonical)`. Returning from inside `withTx` rolls the claim back, so the code is not spent.
`replaces` with no machine of that name inserts a new one, as today. The handler adds
``Replaces string `json:"replaces"` `` and passes it; it already answers 409 with the error text. `enrolAgain` adds
`"replaces": c.ID` to its request body. `agent.go:385-394`: a 409 returns `errors.New(refused.Message)` so the person
reads the sentence without "controller 409 Conflict:". Rewrite the comment at `store_enrol.go:36-45` (it says the code
is spent on every decision) and the first sentence of `docs/controller-sync.md:26`: "With `--again` it is enrolled
again in place: … Without `--again`, a code never replaces a machine that is already enrolled; choose another name
or remove the old machine first." Rewrite `TestEnrolCodeReplacesAMachineOfTheSameName` to pass `old.ID` and keep
its other assertions.

Not built: taking the place of a machine that is gone for good while keeping its history (remove it, then enrol), and
binding a code to one machine when it is made.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api ./internal/scan -run 'Enrol' -count=1`
Expected: PASS (`TestEnrolAgainKeepsEveryLocalSetting` in `internal/scan` proves the new field end to end)

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/ENROL-NAME-TAKEN-1.md`, changelog fragment `changelog.d/enrol-name-taken.md`
(`- **A code no longer replaces an enrolled machine by name**:` says the refusal, and that `--again` needs the new
reet on the machine), then:

```bash
git add internal/store internal/api internal/scan docs/controller-sync.md docs/handoffs/log/ENROL-NAME-TAKEN-1.md changelog.d/enrol-name-taken.md
git commit -m "Refuse a code enrolment under a name that belongs to an enrolled machine"
```

### Task 3: Remove machine ends the sessions running on it, clears their transcripts and says what stays

Closes: F-5.

**Files:**
- Modify: `internal/api/sync.go:91-101` (`forgetMachine`), `internal/store/store_machines.go:195-211` (query moved
  into a helper), `internal/store/store_sync_control.go:308-317` (`revokeSyncAgentTx`), `web/src/lib/machines.ts`,
  `web/src/lib/MachineFleet.svelte:310`, `web/src/lib/sync/SyncPage.svelte:226`,
  `web/src/lib/MachineSettings.svelte:425`, `web/src/lib/EnvironmentSync.svelte:115,309`,
  `docs/environment-sync.md:88`
- Test: `internal/store/store_machines_test.go`, `internal/api/machines_test.go`, `web/src/lib/machines.test.mjs`

**Interfaces:**
- Consumes: `(*terminalbroker.Broker).End(ctx, uid, session, request string, removeHistory ...bool)`
  (`broker.go:1516`), `terminalbroker.ID()`, `(*Store).TerminalSessionsFor(uid)`, `TerminalState.ReservesQuota()`.
- Produces: `func (s *Store) MachineAgentIDsFor(userID int64, host string) ([]string, error)` (new: the enrolment ids
  `ForgetMachineFor` would end, aliases resolved); `func (s *server) endMachineSessions(ctx context.Context,
  uid int64, agents []string)` (new, in `sync.go`); web constant `REMOVE_MACHINE_BODY` (new, in `machines.ts`).

- [ ] **Step 1: Write the failing tests**

```go
// internal/store/store_machines_test.go (package store; terminalFixture and createTerminal from store_terminal_test.go)
func TestRemovingAMachineRemovesItsTranscripts(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	sess := createTerminal(t, s, uid, a, c)
	_ = s.AppendTerminalChatEventFor(uid, sess.ID, 1, 1, []byte(`{"kind":"user","text":"hello"}`))
	if ids, err := s.MachineAgentIDsFor(uid, "laptop"); err != nil || len(ids) != 1 || ids[0] != a.ID {
		t.Fatal(ids, err)
	}
	if err := s.ForgetMachineFor(uid, "laptop"); err != nil {
		t.Fatal(err)
	}
	var events int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM terminal_chat_events WHERE user_id=?`, uid).Scan(&events)
	if events != 0 {
		t.Fatalf("transcript rows left behind: %d", events)
	}
}

// internal/api/machines_test.go (privateFixture, terminalLogin, worktreeCaps as terminal_close_test.go uses them)
func TestRemovingAMachineEndsItsLiveSessionsFirst(t *testing.T) {
	srv, st, agent, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	srv.s.publicURL = "https://reet.example"
	record, _ := st.BeginRemoteConnectionFor(uid, agent.ID, terminalbroker.ID(), worktreeCaps("claude"))
	var ended []string
	var p *terminalbroker.Peer
	p, _ = srv.s.terminals.Connect(uid, agent.ID, record.Generation, true, func(_ context.Context, m terminalproto.Message) error {
		if _, ok := m.Body.(terminalproto.End); ok { // the machine hears the end and answers it
			ended = append(ended, m.SessionID)
			go p.Receive(terminalproto.Message{Version: terminalproto.Version, Generation: m.Generation, RequestID: m.RequestID, SessionID: m.SessionID, Body: &terminalproto.SessionChanged{State: terminalproto.Ended}})
		}
		return nil
	})
	session, _, _ := st.ReserveTerminalCreateFor(uid, agent.ID, terminalbroker.ID(), record.Generation, terminalproto.Create{Title: "Live", Cols: 80, Rows: 24})
	r := httptest.NewRequest("DELETE", "/api/v2/machines?host="+agent.Host, nil)
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	if agents, _ := st.SyncAgentsFor(uid); w.Code != 200 || len(agents) != 0 || len(ended) != 1 || ended[0] != session.ID {
		t.Fatalf("%d, enrolments left %d, ended %v", w.Code, len(agents), ended)
	}
}

// Same file: the same fixture, session and DELETE with no Connect call (the machine is switched off).
func TestRemovingAnOfflineMachineStillRemovesIt(t *testing.T) {
	// start := time.Now() before the DELETE; then:
	// w.Code == 200, len(SyncAgentsFor(uid)) == 0, time.Since(start) < 2*time.Second
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/store -run TestRemovingAMachineRemovesItsTranscripts -count=1`
Expected: FAIL to build with "s.MachineAgentIDsFor undefined" (with that line out: "transcript rows left behind: 1").
Run: `go test ./internal/api -run TestRemovingAMachineEndsItsLiveSessionsFirst -count=1`
Expected: FAIL with "200, enrolments left 0, ended []".

- [ ] **Step 3: End, then delete; one sentence for every dialog**

Store: move the query at `store_machines.go:196-211` into
`machineAgentIDs(q interface{ Query(string, ...any) (*sql.Rows, error) }, userID int64, host string) ([]string, error)`
(new), used by `ForgetMachineFor` in its transaction and by `MachineAgentIDsFor` (which resolves the host first, as
`ForgetMachineFor` does). In `revokeSyncAgentTx`, before the `DELETE FROM sync_agents`, run
`DELETE FROM terminal_chat_events WHERE user_id=? AND session_id IN (SELECT id FROM terminal_sessions WHERE user_id=? AND agent_id=?)`;
this also covers Revoke. Usage rows are left as they are.

Handler: before taking `s.importMu`, read the ids and call `endMachineSessions`. It returns at once when
`s.terminals == nil` or there are no ids; otherwise, under one `context.WithTimeout(ctx, 15*time.Second)`, it calls
`s.terminals.End(ctx, uid, t.ID, terminalbroker.ID())` for each session of those enrolments whose state
`ReservesQuota()`, ignoring errors. Then the removal runs as today. A machine that is offline is not waited for
(`End` finds no peer); what did not answer in 15 seconds is removed anyway.

Web: `export const REMOVE_MACHINE_BODY` in `machines.ts`, used as the confirm body at `MachineFleet.svelte:310`,
`SyncPage.svelte:226` and the forget branch of `EnvironmentSync.svelte:309` (whose title becomes
`` `Remove ${machineChange.from}?` ``, label `Remove machine`, and whose notice at line 115 becomes
`` `Removed ${change.from}. Files on the machine are unchanged.` ``):

> This removes its inventory reports, its enrolment and its session history here. reet first ends the sessions
> running on it; if the machine is offline or does not answer, they keep running there until you stop them on the
> machine. Files and worktrees on the machine stay. Enrolling it again adds it as a new machine, and its projects
> then need that machine chosen again.

`MachineSettings.svelte:425`: "Remove its inventory reports, its enrolment and its session history, after ending the
sessions running on it. Files on the machine stay. Enrolling it again adds it as a new machine."
`docs/environment-sync.md:88`: replace "and its sessions here end; … Enrol the machine again to bring it back." with
the same facts in the doc's voice (plan G's Task 6 changes the words about references in the same paragraph and
leaves these). `machines.test.mjs`: `REMOVE_MACHINE_BODY` contains "keep running there" and not
"bring it back", and the three component sources contain `REMOVE_MACHINE_BODY`. States to check by eye: the confirm
dialog on Machines and on Sync, light and dark, 390 px (the longer text must not push the buttons off the sheet).

Not built: pointing a removed machine's projects at its new enrolment by themselves (a project keeps only the
enrolment id, `folder_projects.host`, so the name is gone once the machine is; it would need a new column), and
cleaning worktrees of sessions ended this way.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api -run 'Removing|Forget|Machine' -count=1 && (cd web && node src/lib/machines.test.mjs)`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/REMOVE-MACHINE-2.md`, changelog fragment `changelog.d/remove-machine-ends-sessions.md`
(`- **Removing a machine ends what runs on it**:`), then:

```bash
git add internal/api internal/store web/src/lib docs/environment-sync.md docs/handoffs/log/REMOVE-MACHINE-2.md changelog.d/remove-machine-ends-sessions.md
git commit -m "End a machine's sessions and clear their transcripts when it is removed"
```

### Task 4: Old `reet-server` reports stop piling up after container restarts

Closes: L-1.

**Files:**
- Modify: `internal/store/store_tidy.go:130-140` (`autoPruneServerEnvironments`), `internal/api/admin_settings.go:75-76`,
  `web/src/lib/AdminSettings.svelte:146`, `docs/mcp.md:438`
- Test: `internal/store/store_tidy_test.go`

**Interfaces:**
- Consumes: `(*Store).GetSetting` (returns `""` and no error for a key never set), `PruneEmptyServerEnvironmentsFor`.
- Produces: `func (s *Store) ServerPruneDays() int` (new): the stored `prune_server_environments_days`, or `1` when it
  was never set; a stored `0` stays `0` (off).

- [ ] **Step 1: Write the failing test**

```go
// internal/store/store_tidy_test.go (package store; newStore as its neighbour)
func TestServerReportsArePrunedAfterADayUnlessTurnedOff(t *testing.T) {
	for _, tc := range []struct {
		setting string
		want    []string
	}{{"", []string{"busy", "live"}}, {"0", []string{"busy", "live", "old-container"}}, {"7", []string{"busy", "live", "old-container"}}} {
		s := newStore(t)
		owner, _ := s.DefaultOwner()
		for _, host := range []string{"old-container", "busy"} { // both last seen two days ago; busy still lists a skill
			_ = s.TouchEnvironmentFor(owner, host, "reet-server", "", "")
			_, _ = s.db.Exec(`UPDATE environments SET last_seen=? WHERE id=?`, now()-2*24*60*60*1000, EnvironmentIDFor(owner, host, "reet-server", ""))
		}
		_, _ = s.UpsertLocalFor(owner, "installed", Patch{})
		_ = s.RecordEnvironmentFor(owner, "local/installed", "busy", "reet-server", "", "", "")
		if tc.setting != "" {
			_ = s.SetSetting("prune_server_environments_days", tc.setting)
		}
		_ = s.RegisterMachineFor(owner, MachineInfo{Host: "live", Server: true})
		// got := the sorted hosts of ListEnvironmentsFor(owner) whose Agent is "reet-server"
		if !slices.Equal(got, tc.want) {
			t.Errorf("setting %q: server reports %v, want %v", tc.setting, got, tc.want)
		}
	}
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/store -run TestServerReportsArePrunedAfterADayUnlessTurnedOff -count=1`
Expected: FAIL with `setting "": server reports [busy live old-container], want [busy live]`

- [ ] **Step 3: Implement `ServerPruneDays() int` in `internal/store/store_tidy.go`**

`autoPruneServerEnvironments` calls `PruneEmptyServerEnvironmentsFor(userID, s.ServerPruneDays())`; the admin read at
`admin_settings.go:75-76` returns `s.st.ServerPruneDays()`, so the form shows `1` until someone changes it. The
server reports once a minute (`cmd/reet/main.go:541`), so a day never removes a live row. Label at
`AdminSettings.svelte:146`: "Prune empty reet-server reports older than (days; 1 unless changed, 0 keeps them)".
`docs/mcp.md:438`: "… prunes empty `reet-server` reports after one day unless an administrator sets another number
of days, or 0 to keep them."

Not built: a stable name for the server's own row (it would leave the rows that already exist; `REET_ENV` remains
the way to pin the name).

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api -run 'Prune|AdminSettings' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SERVER-ROW-PRUNE-1.md`, changelog fragment `changelog.d/server-reports-pruned.md`
(`- **Old server reports clear themselves**:` after a day by default; 0 in Admin keeps them), then:

```bash
git add internal/store internal/api web/src/lib/AdminSettings.svelte docs/mcp.md docs/handoffs/log/SERVER-ROW-PRUNE-1.md changelog.d/server-reports-pruned.md
git commit -m "Prune empty server reports after a day unless an administrator says otherwise"
```

### Task 5: `reet scan --reconcile` can no longer rename another enrolled machine that shares its hostname

Closes: F-6.

**Files:**
- Modify: `internal/store/store_machines.go:12-15` (new error type), `:60-79` (`MergeMachinesFor`),
  `internal/api/sync.go:78-84` (409), `docs/environment-sync.md:76`
- Test: `internal/store/store_machines_merge_test.go`, `internal/api/sync_merge_test.go`

**Interfaces:**
- Consumes: none.
- Produces: `type MergeRefused string` (new, with `Error() string`); `POST /api/v2/machines/merge` answers 409 with
  its text. `internal/scan/report.go:157` already prints the controller's text after "machine reconciliation failed".

- [ ] **Step 1: Write the failing test**

```go
// internal/store/store_machines_merge_test.go (package store; newStore)
func TestReconcileThroughAnAliasCannotRenameAnEnrolledMachine(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	_, _, _ = s.EnrollSyncAgent(uid, "A", "test")
	_ = s.MergeMachinesFor(uid, "ubuntu", "A") // machine A: reet scan --env A --reconcile, OS hostname ubuntu
	err := s.MergeMachinesFor(uid, "ubuntu", "B") // machine B has the same OS hostname
	agents, _ := s.SyncAgentsFor(uid)
	var refused MergeRefused
	if !errors.As(err, &refused) || agents[0].Host != "A" || string(refused) != "ubuntu is another name for A, an enrolled machine, so nothing was renamed. To report this machine as B, run the scan without --reconcile. To rename A, use Machines." {
		t.Fatalf("second machine's reconcile: err=%v, enrolment is now %q", err, agents[0].Host)
	}
	if err := s.MergeMachinesFor(uid, "ubuntu", "A"); err != nil {
		t.Fatalf("the machine's own reconcile, run again: %v", err)
	}
	if err := s.MergeMachinesFor(uid, "A", "Studio"); err != nil {
		t.Fatalf("a rename by its own name: %v", err)
	}
}
```

In `sync_merge_test.go`, beside `TestMergingTwoEnrolledMachinesAnswers409`: the same three merges over
`POST /api/v2/machines/merge` answer 409 (body contains "nothing was renamed"), 200, 200.

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/store -run TestReconcileThroughAnAliasCannotRenameAnEnrolledMachine -count=1`
Expected: FAIL to build with "undefined: MergeRefused" (with a plain `err == nil` check:
`second machine's reconcile: err=<nil>, enrolment is now "B"`).

- [ ] **Step 3: Refuse in `MergeMachinesFor`**

After both names are resolved and before the override at line 68: when `from` reached `source` only through an alias
(`!strings.EqualFold(from, source)`), `destination` is a different machine (`!strings.EqualFold(destination, source)`)
and `source` has an enrolment (one `SELECT COUNT(*) FROM sync_agents WHERE user_id=? AND host=? COLLATE NOCASE`),
return `MergeRefused` with the sentence above (`from`, `source`, `to` filled in). The browser's rename sends the
machine's own name as `from`, so it is not affected. `mergeMachines` maps `MergeRefused` to 409 as it does
`ErrMergeTwoAgents`. `docs/environment-sync.md:76`: add after its last sentence "A reconcile whose hostname already
belongs to a different, enrolled machine is refused and changes nothing."

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api ./internal/scan -run 'Merg|Reconcile' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/RECONCILE-OTHER-MACHINE-1.md`, changelog fragment `changelog.d/reconcile-other-machine.md`
(`- **A scan can no longer rename someone else's machine**:`), then:

```bash
git add internal/store internal/api docs/environment-sync.md docs/handoffs/log/RECONCILE-OTHER-MACHINE-1.md changelog.d/reconcile-other-machine.md
git commit -m "Refuse a reconcile whose hostname belongs to another enrolled machine"
```

### Task 6: A machine whose hostname changed is told how to recover, and `reet agent enroll --again` does it

Closes: F-7.

**Files:**
- Modify: `internal/scan/agent.go:108-126` (`loadAgentConfig`), `internal/scan/agent_config_edit.go:27-57`
  (`editAgentConfig`), `internal/scan/agent_enrol_again.go:22-48` (`enrolAgain`), `docs/controller-sync.md:26`
- Test: `internal/scan/agent_enrol_again_test.go`

**Interfaces:**
- Consumes: `"replaces"` from Task 2 (same request).
- Produces: `readAgentConfig(path string) (agentConfig, error)` (new: `loadAgentConfig` without the hostname and
  home comparison); `editAgentConfigFrom(config string, load func(string) (agentConfig, error), edit func(*agentConfig) error) error`
  (new; `editAgentConfig` becomes `editAgentConfigFrom(config, loadAgentConfig, edit)`).

- [ ] **Step 1: Write the failing test**

```go
// internal/scan/agent_enrol_again_test.go (newCodeController, tokenEnrolled, c.code as its neighbours)
func TestEnrolAgainKeepsARenamedMachine(t *testing.T) {
	c := newCodeController(t)
	config, _ := tokenEnrolled(t, c, true)
	before, _ := loadAgentConfig(config)
	renamed := before
	renamed.Hostname = "old-name.local"
	_ = writePrivate(config, renamed)
	if _, err := loadAgentConfig(config); err == nil || !strings.Contains(err.Error(), "reet agent enroll --again") {
		t.Fatalf("the refusal does not name the way out: %v", err)
	}
	// A refused code changes nothing, the recorded hostname included.
	if err := RunAgentInput([]string{"enroll", "--again", "--code", "reet_enrol_wrong", "--config", config}, strings.NewReader(""), &bytes.Buffer{}, "test"); err == nil {
		t.Fatal("a wrong code was accepted")
	}
	if raw, _ := os.ReadFile(config); !strings.Contains(string(raw), "old-name.local") {
		t.Fatal("a refused code rewrote the hostname")
	}
	var out bytes.Buffer
	if err := RunAgentInput([]string{"enroll", "--again", "--code", c.code(t), "--config", config}, strings.NewReader(""), &out, "test"); err != nil {
		t.Fatal(err)
	}
	after, err := loadAgentConfig(config)
	if err != nil || after.ID != before.ID || after.Hostname != before.Hostname || !after.AllowApply || !after.TerminalEnabled {
		t.Fatalf("after: %+v %v", after, err)
	}
	if !strings.Contains(out.String(), "This machine was called old-name.local when it was enrolled") {
		t.Fatalf("output: %s", out.String())
	}
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/scan -run TestEnrolAgainKeepsARenamedMachine -count=1`
Expected: FAIL with "the refusal does not name the way out: enrollment belongs to another local machine or user;
enroll this installation separately"

- [ ] **Step 3: Split the loader and let `--again` rebind**

`loadAgentConfig` = `readAgentConfig` plus the comparison. When only the hostname differs its error becomes:
"this enrolment was made when the machine was called <old>, and it is now <new>. If the machine was renamed, run
reet agent enroll --again to keep it. If this is a copy of another machine, remove <path> and enrol it with reet
agent enroll". When the home differs the sentence stays as it is, and `--again` still refuses. `enrolAgain` reads
with `readAgentConfig`, checks the home itself, and on success writes through
`editAgentConfigFrom(config, readAgentConfig, …)` setting `s.Hostname` to the current hostname with the new id and
secret; nothing is written before the controller accepts the code. When the hostname changed it prints, before its
"Enrolled … again" line: "This machine was called <old> when it was enrolled; the enrolment now belongs to <new>."
Add to `docs/controller-sync.md:26`: "If the machine's hostname has changed since it was enrolled, the same command
keeps the enrolment and records the new hostname."

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/scan -run 'EnrolAgain|AgentConfig|Lock' -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/HOSTNAME-CHANGE-1.md`, changelog fragment `changelog.d/hostname-change.md`
(`- **A renamed machine can keep its enrolment**:`), then:

```bash
git add internal/scan docs/controller-sync.md docs/handoffs/log/HOSTNAME-CHANGE-1.md changelog.d/hostname-change.md
git commit -m "Let enroll --again keep a machine whose hostname changed"
```

### Task 7: Antigravity can be chosen for Factory work over MCP, and the list of chat agents has one source per language

Closes: F-10 (item 1, and the shared list; items 2 to 6 are under Not planned).

**Files:**
- Modify: `internal/terminalproto/acp_agents.go:158-177` (`ReviewedChatTool`, `chatAdapter`),
  `internal/gaffer/context.go:341`, `mcp/src/server.ts:153,180`, `internal/api/mcp_tools.json` (generated),
  `web/src/lib/catalogue.ts`, `web/src/lib/GafferOutcome.svelte:56`, `web/src/lib/GafferCrewSettings.svelte:19`,
  `web/src/lib/factory/AddPipelines.svelte:23`, `web/src/lib/factory/StagePanel.svelte:29`,
  `web/src/lib/factory/pathways/StageInspector.svelte:29`
- Test: `internal/terminalproto/acp_agents_test.go`, `internal/api/mcp_test.go`

**Interfaces:**
- Consumes: which folders each agent's client reads and which reet writes come from plan A (its Tasks 3 to 5 and 10,
  decision D3); nothing here depends on the answer to D3.
- Produces: `func ReviewedChatTools() []string` (new, in `terminalproto`): `claude, codex, opencode, cline,
  antigravity`, in that order; `export const CHAT_AGENTS` (new, in `web/src/lib/catalogue.ts`), the same five.

- [ ] **Step 1: Write the failing tests**

```go
// internal/terminalproto/acp_agents_test.go
func TestReviewedChatToolsIsTheOneList(t *testing.T) {
	want := []string{"claude", "codex", "opencode", "cline", "antigravity"}
	if got := ReviewedChatTools(); !slices.Equal(got, want) {
		t.Fatalf("chat agents: %v", got)
	}
	for _, tool := range want {
		if !ReviewedChatTool(tool) {
			t.Fatalf("%s has no adapter", tool)
		}
	}
	src, _ := os.ReadFile("../../web/src/lib/catalogue.ts")
	if line := "export const CHAT_AGENTS = ['" + strings.Join(want, "', '") + "']"; !strings.Contains(string(src), line) {
		t.Fatalf("web/src/lib/catalogue.ts lacks %q", line)
	}
	opts, _ := os.ReadFile("../../web/src/lib/draftOptions.ts") // loaded by its test without imports: keeps its own copy
	for _, tool := range want {
		if !strings.Contains(string(opts), "'"+tool+"'") {
			t.Fatalf("draftOptions.ts does not know %s", tool)
		}
	}
}

// internal/api/mcp_test.go
func TestMCPAgentChoicesAreTheChatAgents(t *testing.T) {
	var tools []struct {
		Name        string `json:"name"`
		InputSchema struct {
			Properties map[string]struct{ Enum []string `json:"enum"` } `json:"properties"`
		} `json:"inputSchema"`
	}
	if err := json.Unmarshal(mcpToolJSON, &tools); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, tool := range tools {
		if tool.Name == "reet_check_work_order" || tool.Name == "reet_start_outcome" || tool.Name == "reet_set_pipeline_stage" {
			seen++
			if got := tool.InputSchema.Properties["agent"].Enum; !slices.Equal(got, terminalproto.ReviewedChatTools()) {
				t.Errorf("%s offers %v", tool.Name, got)
			}
		}
	}
	if seen != 3 {
		t.Fatalf("tools found: %d", seen)
	}
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/terminalproto -run TestReviewedChatToolsIsTheOneList -count=1`
Expected: FAIL to build with "undefined: ReviewedChatTools". After Step 3's Go part alone, the second test fails
with "reet_check_work_order offers [claude codex opencode cline]".

- [ ] **Step 3: One ordered table in Go, one constant in the web, five ids in the MCP schemas**

Go: replace the `switch` in `chatAdapter` with a lookup in an ordered slice of `{tool, adapter}` pairs (new,
unexported `chatAdapters`); `ReviewedChatTools` returns its tools. `internal/gaffer/context.go:341`: the `case` list
becomes `if !terminalproto.ReviewedChatTool(worker) { worker = "unknown" }`. MCP: add `'antigravity'` to the two
`z.enum` lists at `mcp/src/server.ts:153,180`, then `cd mcp && npm ci && npm run export-tools` (writes
`internal/api/mcp_tools.json`; `npm test` there checks the file is current). Web: the five Svelte files import
`CHAT_AGENTS` from `catalogue.ts` and drop their own array; `draftOptions.ts:40` stays (its test loads the file
without imports).

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/terminalproto ./internal/api ./internal/gaffer -run 'ChatTool|MCPAgentChoices|Context' -count=1 && (cd mcp && npm test) && (cd web && npm ci && node src/lib/catalogue.test.mjs src/lib/draftOptions.test.mjs)`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/CHAT-AGENT-LIST-1.md`, changelog fragment `changelog.d/antigravity-over-mcp.md`
(`- **Antigravity over MCP**:` the Factory tools accept it as an agent, as the web already did), then:

```bash
git add internal/terminalproto internal/gaffer internal/api mcp/src web/src/lib docs/handoffs/log/CHAT-AGENT-LIST-1.md changelog.d/antigravity-over-mcp.md
git commit -m "Offer every chat agent over MCP from one list"
```

### Task 8: The one paste can also allow sessions, and Add a machine says what is still to do

Closes: F-9.

**Files:**
- Modify: `scripts/install.sh:5-19` (usage), `:45-52` (options), `:164-173` (`connect_machine`),
  `web/src/lib/machineJoin.ts:32-36` (`joinCommands`), `web/src/lib/AddMachineDialog.svelte:93` and the command
  section of its markup
- Test: `scripts/install_test.go`, `web/src/lib/machineJoin.test.mjs`, `web/tests/add-machine.e2e.mjs`

**Interfaces:**
- Consumes: `reet agent terminal enable` and `reet agent service install` (the pair
  `internal/scan/agent_terminal.go:122` names for automation).
- Produces: installer option `--terminal` (new); `joinCommands(site: string, name: string, channel: ReleaseChannel,
  terminal = false): string`; `nextSteps(terminal: boolean): string` (new, in `machineJoin.ts`).

- [ ] **Step 1: Write the failing tests**

```go
// scripts/install_test.go: one more row in the table of TestInstallRelease, with a new field `terminal bool`
{name: "connect with sessions", system: "Linux", arch: "x86_64", version: "latest", connect: true, terminal: true},
// args gets "--terminal" when tc.terminal; the expected commands for that row end:
//   "<agent><enroll>…<--skip-terminal-setup>\n<agent><terminal><enable>\n<agent><service><install>\n"
// A second row with REET_TERMINAL_FAIL=true (the fixture binary exits 17 when $2 is "terminal", as it does for
// "service" with REET_SERVICE_FAIL) ends "<agent><terminal><enable>\n<agent><service><install><--sync-only>\n"
// and its output contains "Sessions were not turned on".
```

```js
// web/src/lib/machineJoin.test.mjs
test('the one paste can also allow sessions', () => {
  assert.equal(joinCommands(site, 'studio', 'stable', true), joinCommands(site, 'studio', 'stable') + ' --terminal')
  assert.equal(nextSteps(true), 'Sessions are allowed on this machine. Install your agents there and sign in to them.')
  assert.equal(nextSteps(false), 'To start sessions on this machine later, run reet agent terminal setup on it.')
})
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./scripts -run TestInstallRelease -count=1`
Expected: FAIL in the two new rows: the installer stops with "reet: unknown option: --terminal (use --help)".

- [ ] **Step 3: The flag, the tick box and the two sentences**

`install.sh`: `--terminal` sets `with_terminal=true` (usage line: "--terminal  Also let this site start sessions on
this machine (needs tmux 3.2 or newer)"; refused without `--server`). In `connect_machine`, after the enrol: when
set and `reet agent terminal enable` succeeds, run `reet agent service install` without `--sync-only`; when it
fails print "Sessions were not turned on: reet needs tmux 3.2 or newer. Install it, then run reet agent terminal
setup." and carry on with `--sync-only`. The existing fallback for a failed service install is unchanged.

`AddMachineDialog.svelte`: under the command, a tick box (off by default) "Also let reet start sessions on this
machine" with the hint "reet can then open terminals there as the user who runs the command. Needs tmux 3.2 or
newer. Turn it off on the machine with reet agent terminal disable." It feeds `joinCommands(site, host, channel,
terminal)`. When the status reaches `ready`, show `nextSteps(terminal)` under the status detail. States to check
(`add-machine.e2e.mjs`): box off (command as today), box on (command ends `--terminal`), ready with each sentence;
390 px and desktop, light and dark; the box and its label are a 44 px target on a coarse pointer.

Not built: installing agent clients, chat adapters or sign-ins from the controller, and a list driven by what the
machine reports (the two sentences cover what the dialog knows).

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./scripts -count=1 && (cd web && node src/lib/machineJoin.test.mjs)`; then the browser suite as
AGENTS.md describes (`REET_UI_URL=… node tests/add-machine.e2e.mjs`).
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/INSTALL-TERMINAL-1.md`, changelog fragment `changelog.d/install-with-sessions.md`
(`- **One paste can allow sessions too**:`), then:

```bash
git add scripts web/src/lib web/tests docs/handoffs/log/INSTALL-TERMINAL-1.md changelog.d/install-with-sessions.md
git commit -m "Let the install command allow sessions and say what is left to do"
```

### Task 9: Machines and Sync agree on who is online, one name is one card, and forgetting a report says it comes back

Closes: F-11 (web part), F-15.

**Files:**
- Modify: `web/src/lib/machines.ts`, `web/src/lib/MachineFleet.svelte:191,198,319`,
  `web/src/lib/home/Home.svelte:280`, `web/src/lib/MachineSettings.svelte:433`,
  `internal/store/store_sync.go:249-268` (`GroupMachines`)
- Test: `web/src/lib/machines.test.mjs`, `internal/store/store_sync_test.go`

**Interfaces:**
- Consumes: the five-minute rule `skillOfflineAfter` (`internal/store/store_skill_reports.go:15`), which Sync
  already shows through `SyncMachine.Online`.
- Produces: `export const OFFLINE_AFTER_MS = 5 * 60_000` and
  `export function agentOnline(agent: Pick<SyncAgent, 'lastSeen'>, now: number): boolean` (new, in `machines.ts`).

- [ ] **Step 1: Write the failing tests**

```go
// internal/store/store_sync_test.go (package store; newStore)
func TestOneCardForOneNameWhateverItsCase(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	_ = s.TouchEnvironmentFor(uid, "Laptop", "claude", "", "")
	_ = s.TouchEnvironmentFor(uid, "laptop", "agents", "", "")
	envs, _ := s.SyncEnvironmentsFor(uid)
	m, err := s.GroupMachinesFor(uid, envs)
	if err != nil || len(m) != 1 || len(m[0].Groups) != 2 {
		t.Fatalf("cards: %d %v", len(m), err)
	}
}
```

```js
// web/src/lib/machines.test.mjs
test('a sync agent is online for five minutes after its last poll, as on Sync', () => {
  assert.equal(agentOnline({ lastSeen: now - 4 * 60_000 }, now), true)
  assert.equal(agentOnline({ lastSeen: now - 6 * 60_000 }, now), false)
})
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/store -run TestOneCardForOneNameWhateverItsCase -count=1`
Expected: FAIL with "cards: 2 <nil>"

- [ ] **Step 3: One rule, one key, one honest sentence**

`GroupMachines`: key `index` and `seen` by `strings.ToLower(env.Host)`; the card keeps the first spelling.
`MachineFleet.svelte:191,198` and `Home.svelte:280` call `agentOnline(agent, now)` in place of the 90-second
comparisons. `MachineFleet.svelte:319` body: "This removes this agent report and its saved sync reference.
Installed files and library entries stay. A machine that is still connected reports it again at its next scan,
within about a minute." `MachineSettings.svelte:433`: "Remove one install location's inventory report. Installed
files and library entries stay; a connected machine reports it again within about a minute."

Not built: a shorter "inventory current" window than 14 days for an enrolled machine; with this task the card says
"Sync agent offline" five minutes after the last poll, next to the inventory line.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api -run 'Machine|Sync' -count=1 && (cd web && node src/lib/machines.test.mjs)`;
then `tests/machines-fleet.e2e.mjs` against a built UI.
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/MACHINES-ONLINE-RULE-1.md`, changelog fragment `changelog.d/machines-online-rule.md`
(`- **Machines and Sync agree on online**:`), then:

```bash
git add internal/store web/src/lib docs/handoffs/log/MACHINES-ONLINE-RULE-1.md changelog.d/machines-online-rule.md
git commit -m "Use one online rule for sync agents and one card per machine name"
```

### Task 10: An agent using MCP can read a machine's aliases, sync state and agents, and can rename a machine

Closes: F-13, F-11 (MCP part).

**Files:**
- Modify: `internal/api/mcp_machines.go:13-34` (`mcpListMachines`), `internal/api/mcp_server.go:350-368`
  (`reet_merge_machines`), `mcp/src/server.ts:304` (description), `:370-381` (the package's own copy of the merge
  tool), `internal/api/mcp_tools.json` (generated)
- Test: `internal/api/mcp_operator_test.go`, `internal/api/mcp_test.go`

**Interfaces:**
- Consumes: `(*Store).SyncMachinesFor(uid, now)` (`store_sync_machines.go:76`), `(*Store).MachineAliasesFor(uid)`,
  `SyncAgent.EnrolledVia`, `Capabilities.Tools`, `Capabilities.ACPAgents`; `MergeRefused` from Task 5 (the rename is
  safe to offer only with that refusal in place). `reet_forget_machine` is rewritten by plan G (G-4): not touched.
- Produces: per row of `reet_list_machines`: `aliases` (array of names), `enrolled_via` (`code`, `session`, `token`
  or `open`), `sync` (`{"online": bool, "state": string, "failed": number}`; `online` is the Sync page's five-minute
  rule), `tools` (agent ids found on the machine), `chat_tools` (those whose chat adapter is `available`). The
  existing `online` keeps its meaning (connected to this controller now). `reet_merge_machines` accepts a `to` that
  is a new name and answers `"rename": true` for it.

- [ ] **Step 1: Write the failing tests**

```go
// internal/api/mcp_operator_test.go, beside TestMCPListMachinesSaysWhichMachinesAreUp (factoryMCPServer, mcpManual, mcpSession, mcpData, launchCaps)
func TestMCPListMachinesSaysWhatAMachineIsAndCanRun(t *testing.T) {
	s, srv, owner, user := factoryMCPServer(t)
	agent, _, _ := s.st.EnrollSyncAgent(user.ID, "studio", "1.0.0")
	_, _ = s.st.BeginRemoteConnectionFor(user.ID, agent.ID, terminalbroker.ID(), launchCaps("claude", "codex"))
	_ = s.st.TouchEnvironmentFor(user.ID, "old-name", "claude", "", "")
	_ = s.st.MergeMachinesFor(user.ID, "old-name", "studio")
	token, _ := mcpManual(t, owner, srv, "read")
	row := mcpData(t, mcpSession(t, srv, token), "reet_list_machines", map[string]any{})["items"].([]any)[0].(map[string]any)
	sync, _ := row["sync"].(map[string]any)
	if fmt.Sprint(row["aliases"]) != "[old-name]" || row["enrolled_via"] != "token" || fmt.Sprint(row["tools"]) != "[claude codex]" ||
		fmt.Sprint(row["chat_tools"]) != "[]" || sync["online"] != true || row["online"] != false {
		t.Fatalf("row: %v", row)
	}
}
```

In `mcp_test.go`, inside `TestMCPLocalSkillsAndMachineCleanup`: `reet_merge_machines` with `to` a name no report
has answers `{"dry_run": true, "rename": true, "applied": false}`, and with `confirm` true `"applied": true`; an
unknown `from` still errors with "No machine or report is called <from>. Use reet_list_machines or
reet_list_environments to find exact names."

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestMCPListMachinesSaysWhatAMachineIsAndCanRun -count=1`
Expected: FAIL with "row: map[…]" lacking `aliases`, `enrolled_via`, `sync`, `tools` and `chat_tools`.

- [ ] **Step 3: Add the five fields and the rename**

`mcpListMachines`: read `SyncMachinesFor(uid, time.Now())` and `MachineAliasesFor(uid)` once before the loop and fill
the five fields per row (empty arrays, never null). `executeMCPMachines` and the same check at
`mcp/src/server.ts:375-376`: for `reet_merge_machines` only `from` must be a known host; `rename` is true when `to`
is not one. Descriptions in `mcp/src/server.ts`: line 304 names the new fields and says `online` is the control
connection while `sync.online` is "polled in the last five minutes"; line 370 becomes "Merge one machine name into another, or rename a machine by giving a new name as `to` (the answer then
has rename: true). …" Then `cd mcp && npm run export-tools`.

Not built: one confirm style for the four destructive machine and environment tools. Changing parameters breaks
callers for a consistency gain, and plan G rewrites `reet_forget_machine` (G-4), which is where a style would be set.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -run 'MCP' -count=1 && (cd mcp && npm test)`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/MCP-MACHINE-FACTS-1.md`, changelog fragment `changelog.d/mcp-machine-facts.md`
(`- **More about machines over MCP**:`), then:

```bash
git add internal/api mcp/src docs/handoffs/log/MCP-MACHINE-FACTS-1.md changelog.d/mcp-machine-facts.md
git commit -m "Tell MCP clients a machine's aliases, sync state and agents"
```

## Not planned

- F-3 (the MCP tool `reet_forget_machine`): the same finding as G-4; plan G owns it, with the extras from this audit
  (live sessions and projects in the dry run, a refusal without `force`, hosts found from enrolments).
- F-10 item 2 (setup copy covers Pi, which cannot be started, and not Cline, Antigravity or Copilot): each needs a
  reviewed adapter (which files, which secrets to leave out); that is a feature for plan C's area, not a correction.
  Pi's adapter is harmless and stays.
- F-10 items 3 and 4 (skill folders per agent, `~/.codex/skills`): plan A's decision D3 tasks own them. The client
  facts in the audit's agent table say every launchable agent reads `~/.agents/skills` in a default set-up, so no new
  folder is written from this plan.
- F-10 item 5 ("waiting for you" on screen for Cline, Antigravity and Copilot terminal sessions): the rules in
  `internal/terminalhost/agent_prompt.go:63-83` are written from recorded screens of each client; none was recorded
  in this audit, and guessed patterns would raise false alerts.
- F-10 item 6 (`agy` as the application id of library agent definitions,
  `internal/store/store_library_content.go:30`): it is stored in rows; renaming it needs a migration for no visible
  change.
- F-10, one table read by everything: only the chat-agent list is given one source (Task 7), because it is the one
  that had drifted where a person could see it. The launch, setup and scan lists stay where they are.
- Deleting an alias (F-2 and F-6 note that a merged name belongs to its machine for ever): after Tasks 2 and 5 an
  alias can no longer hand a machine to someone else; the cost left is that a retired name cannot be given to a new
  machine. It would need a store function, a route and a control beside "Also known as"; not built until someone
  asks for a name back.
- F-11, the 14-day "inventory current" window and the health strip's own rule: named under Task 9.
- F-13, one confirm style over MCP: named under Task 10.
- F-14 (stale machine docs and help text): the audit gives it to plan G, whose Task 6 takes
  `docs/add-machine-in-context.md` off the site and rewrites `docs/quick-start.md:46,89`, and whose command-line task
  rewrites the allow-apply and enrol help. Only the two doc sentences about behaviour this plan changes are edited
  here: `docs/environment-sync.md:88` (Task 3) and `:76` (Task 5).

## Self-review

- Findings to tasks: F-1 → 1; F-2 → 2; F-5 → 3; L-1 → 4; F-6 → 5; F-7 → 6; F-10 → 7 and Not planned; F-9 → 8;
  F-11 → 9 and 10; F-15 → 9; F-13 → 10. F-3 and F-14 are in plan G.
- Names between tasks: `"replaces"` (Task 2) is the field Task 6's request keeps sending; `MergeRefused` (Task 5) is
  what Task 10 relies on; `agentOnline` (Task 9) and `sync.online` (Task 10) are both the five-minute rule.
- Review Focus: line 1 → Task 2's API test; line 2 → Task 3's offline test; line 3 → Task 5's last two assertions;
  line 4 → Task 4's `"0"` and `busy` cases; line 5 → Task 6's wrong-code step.
- Not run: the tests in Tasks 2, 7, 8 and 10 cannot compile or pass before their change and were not run in full;
  their helpers and fixtures were checked by name, and the broker fixture in Task 3 was run as a scratch test. The
  web changes were read, not built (`web/node_modules` was absent during the audit).

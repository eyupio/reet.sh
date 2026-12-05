# Skills in Sessions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** In a terminal session, a chat or a desk, reet only offers a skill the session's agent can really load, says what is missing or changed, and lets a person add, re-add and remove skill guidance without dead ends.

**Architecture:** The session picker stays the one list of what an agent can load on a machine; it gains a per-agent table of the folders that agent reads, and the same builder answers for a machine before a session exists. The Suggested skills panel keeps its receipts, and gains a way out of every state. Matching stays a pure function in `internal/skillbuddy`.

**Tech Stack:** Go 1.27, SQLite, Svelte 5 web app.

**Spec:** `docs/superpowers/specs/2026-12-05-machines-skills-setups-audit.md` (findings D-1 to D-22)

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

1. A machine whose connector sends neither plan A's reach report nor an agent version (every machine until it
   updates): shared-folder skills must stay insertable for Codex, Cline and Copilot. Test: Task 1,
   `TestSessionReadsFollowsWhatEachAgentLoads` (codex and cline rows) and the unchanged endpoint tests.
2. An OpenCode chat and an OpenCode terminal on one machine, or one session swapped between the two: the list must
   follow the row's `Structured` flag on every request. Test: Task 1,
   `TestTerminalSessionSkillsTellsAnOpenCodeChatFromItsTerminal`.
3. A prompt that names a skill whose name starts another's (`pdf`, `pdf-forms`) or is typed in another case. Test:
   Task 3, `missingSkills` cases in `web/src/lib/terminal/skills.test.mjs`.
4. A pin save from a second tab after the first tab's save dropped a dead pin: it must get the existing 409 and drop
   nothing. Test: Task 5, last assertion of `TestADeadPinDoesNotBlockSavingAndIsDropped`.
5. A draft that still holds a skill's old guidance after that skill's text changed: the old text must still be
   ignored when matching. Test: Task 6, `TestGuidanceAlreadyInTheDraftDoesNotSteerSuggestions`.

Agent facts used below come from the audit's section "What each agent reads, and what reet writes". They are from published
client packages, not from running the agents.

---

### Task 1: The Skills picker offers a skill for insertion only when this session's agent can load it

Closes: D-1, D-2, D-16, D-19, and the picker part of D-22. **Depends on decision D3.** If the answer is the other one
(reet writes only folders that exist), add one more note in Step 3: for a `claude` session with no `claude` folder row
on the machine, "Claude Code loads only ~/.claude/skills. Create that folder on this machine and reet will fill it."

**Files:**
- Modify: `internal/api/terminal_skills.go:38-62` (types, `skillInvocation`), `:133-135` (`buildSessionSkills`),
  `:250-281` (`terminalSessionSkills`)
- Modify: `internal/store/store_users.go:420-423` (`InstalledSkillsFor` query)
- Modify: `web/src/lib/terminal/skills.ts:7,57-69`, `web/src/lib/terminal/SkillPicker.svelte:181-185`
- Test: `internal/api/terminal_skills_test.go`, `web/src/lib/terminal/skills.test.mjs`

**Interfaces:**
- Consumes: from plan A Task 4 (decision D3), where it has landed: `store.SkillFoldersReadBy(tool string) []string`
  (home folders, turned into labels through `newSkillFolderAgents`, `terminal_skills.go:117-122`) and
  `SyncMachine.Reach []SkillReach` (`Tool`, `State`, `Note`). Until then the table in Step 3 is the whole rule, and it
  stays as the fallback for a machine that reports no reach. `agentupdate.VersionLess(a, b string) bool`
  (`internal/agentupdate/releases.go:228`). `(*store.Store).MachineModelsFor(uid int64, agentID, tool string)
  (store.MachineModels, bool, error)` (`internal/store/store_models.go:146`); the Antigravity version is its
  `AgentVersion` for tool `antigravity`, `""` when there is no row (the source plan A uses too).
- Produces: `sessionReads(tool string, structured bool, agyVersion string) (reads []string, note string)` (new);
  `buildSessionSkills(reads []string, host, dir, agentID string, skills []store.Skill, news []store.NewSkill,
  projects ...store.ObservedProjectSkill) SessionSkills` (first parameter was `tool string`);
  `skillInvocation(name, description string) string` (the unused `agent` parameter goes);
  `SessionSkills.Note string` with JSON `note,omitempty`; web type field `note?: string`.

- [ ] **Step 1: Write the failing tests**

```go
func TestSessionReadsFollowsWhatEachAgentLoads(t *testing.T) {
	for _, c := range []struct {
		tool string
		chat bool
		agy  string
		want []string
		note bool
	}{
		{"claude", false, "", []string{"claude"}, false},
		{"codex", false, "", []string{"codex", "agents"}, false},
		{"cline", false, "", []string{"cline", "agents"}, false},
		{"opencode", false, "", []string{"opencode", "agents", "claude"}, false},
		{"opencode", true, "", []string{"opencode"}, true},
		{"antigravity", false, "1.5.25", []string{"antigravity", "agents"}, false},
		{"antigravity", false, "1.5.0", []string{"antigravity"}, true},
		{"antigravity", false, "", []string{"antigravity", "agents"}, true},
	} {
		reads, note := sessionReads(c.tool, c.chat, c.agy)
		if !slices.Equal(reads, c.want) || (note != "") != c.note {
			t.Errorf("%s chat=%v agy=%q: %v %q", c.tool, c.chat, c.agy, reads, note)
		}
	}
}

func TestBuildSessionSkillsCallsASkillNativeOnlyWhereTheAgentReads(t *testing.T) {
	skills := []store.Skill{tsSkill("s1", "alpha", "alpha", tsEnv("box", "agents", 20)),
		tsSkill("s2", "beta", "beta", tsEnv("box", "claude", 20)), tsSkill("s3", "gamma", "gamma", tsEnv("box", "opencode", 20))}
	native := func(reads ...string) (out []string) {
		for _, s := range buildSessionSkills(reads, "box", "", "a1", skills, nil).Skills {
			if s.Native && s.Invocation != "" {
				out = append(out, s.Name)
			}
		}
		return
	}
	if got := native("claude"); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("claude: %v", got)
	}
	if got := native("opencode"); !slices.Equal(got, []string{"gamma"}) {
		t.Fatalf("opencode chat: %v", got)
	}
	if got := native("codex", "agents"); !slices.Equal(got, []string{"alpha"}) {
		t.Fatalf("codex: %v", got)
	}
}

func TestTerminalSessionSkillsDoesNotOfferADeletedSkill(t *testing.T) {
	call, importSkill, st, uid, agent, session, cookie := skillsEndpointFixture(t)
	importSkill(agent.Host, "claude", "pdf")
	items, _ := st.LibraryFor(uid)
	if err := st.DeleteSkillsFor(uid, []string{items[0].ID}, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if code, got := call(cookie, session); code != 200 || len(got.Skills) != 0 {
		t.Fatalf("a deleted skill is still offered: %d %+v", code, got.Skills)
	}
}

func TestTerminalSessionSkillsTellsAnOpenCodeChatFromItsTerminal(t *testing.T) {
	note := func(caps terminalproto.Capabilities, body map[string]any) any {
		f := launchAPIFixture(t, caps)
		_, session, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), body))
		_, out, _ := f.do(t, f.cookie, "GET", "/api/v2/terminal/sessions/"+session["id"].(string)+"/skills", nil)
		return out["note"]
	}
	chat := map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Chat"}
	if got := note(chatCaps(), chat); got != "In a chat OpenCode loads only its own skills folder. Skills listed for other agents work in this session's terminal." {
		t.Fatalf("chat note %v", got)
	}
	if got := note(launchCaps("opencode"), map[string]any{"tool": "opencode", "dir": "/tmp", "title": "Terminal"}); got != nil {
		t.Fatalf("terminal note %v", got)
	}
}
```

In `web/src/lib/terminal/skills.test.mjs` replace the body of the test at `:121` and extend the one at `:127`: a skill
`{name: 'Review', invocation: 'Use the Review skill.'}` is hidden by `withoutAnnounced` when a command named `review`
is announced, and `unknownCommand('/review now', [{name: 'plan', …}], [thatSkill])` is `null`.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run 'TestSessionReads|TestBuildSessionSkills|TestTerminalSessionSkills' -count=1`
Expected: FAIL to build with "undefined: sessionReads". (The deleted-skill test alone fails today with "a deleted
skill is still offered: 200 [{ID:a/b/pdf …}]"; it was run that way against `61002e2`.)
Run: `cd web && node --test src/lib/terminal/skills.test.mjs`. Expected: FAIL in the two edited tests.

- [ ] **Step 3: Implement**

`sessionReads` in `internal/api/terminal_skills.go`: the agent's own label first, then what the audit's agent table
confirms. `claude`: own only. `opencode`: own, `agents`, `claude`; in a chat (`structured`) own only, with the note in
the test above. `antigravity`: own and `agents`; when `agyVersion != ""` and `agentupdate.VersionLess(agyVersion,
"1.5.16")` own only with the note "Antigravity <version> does not read reet's skills folder. Update it to 1.5.16 or
newer."; when `agyVersion == ""` the note "reet cannot tell which Antigravity version this machine runs. Skills need
1.5.16 or newer." Every other tool: own and `agents`.

`buildSessionSkills`: `isNative` becomes `slices.Contains(reads, agent)`; nothing else in the body changes.
`terminalSessionSkills` passes `session.Structured` and, for an `antigravity` session, the stored version;
`out.Note = note`. With plan A's Task 4 landed: `sessionReads` takes a tool's folders from
`store.SkillFoldersReadBy` (plus `claude` for an OpenCode terminal, which that client also reads; an OpenCode chat
still keeps only `opencode`), and when the machine's `Reach` entry for the session's tool has a `Note`, that note is
shown in place of the Antigravity sentences. Update the eleven existing `buildSessionSkills(` calls in the test file: a tool
`"x"` becomes `[]string{"x", "agents"}`, today's rule, so their assertions stand.

`InstalledSkillsFor`: add to the `WHERE`, before `ORDER BY`:

```sql
AND NOT EXISTS (SELECT 1 FROM library_aliases a JOIN library_items i ON i.user_id=a.user_id AND i.id=a.item_id
	WHERE a.user_id=sh.user_id AND a.kind='shelf' AND a.reference=s.id AND i.deleted_at<>0)
```

(Tried through `-overlay`: the new test passes and the existing picker tests stay green.)

Web: `withoutAnnounced` and `unknownCommand` compare `skill.name.toLowerCase()` with the command name in lower case,
not `invocation`. `SkillPicker.svelte` shows `data.note`, when set, as `<p class="note" role="status">` above the
"were read" line.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api ./internal/store -run 'Skills|InstalledSkills' -count=1` and
`cd web && node --test src/lib/terminal/skills.test.mjs`. Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SESSION-SKILLS-1.md`, changelog fragment `changelog.d/session-skills-per-agent.md`
(`- **Skills in a session**: the list now marks a skill for insertion only when the session's agent loads its folder.`), then:

```bash
git add internal/api/terminal_skills.go internal/api/terminal_skills_test.go internal/store/store_users.go web/src/lib/terminal docs/handoffs/log/SESSION-SKILLS-1.md changelog.d/session-skills-per-agent.md
git commit -m "Offer a session skill only where the agent can load it"
```

Not built: project-folder rows keep the same table, so a project `.claude/skills` skill stays "not native" for Cline
and Copilot, which do read it there. No behaviour is lost against today.

### Task 2: A changed skill can be reviewed and added again in a session, and a session draft can be removed

Closes: D-4 (session side), D-17, the "no way to withdraw a draft" part of D-13.

**Files:**
- Modify: `web/src/lib/SkillBuddy.svelte:28-52,76,83-90`, `web/src/lib/skillBuddy.ts:10`
- Modify: `web/src/lib/terminal/TerminalPane.svelte:166-169,682`
- Test: `internal/api/skill_buddy_test.go`, `web/tests/terminal-workspace.e2e.mjs`

**Interfaces:**
- Consumes: from plan E, `POST /api/v2/skill-buddy/choose` with `action: "inspect"` answers the current text and
  revision, with `"changed": true` when a stored `selected`, `prepared` or `drafted` record holds another revision.
  This task needs plan E's task merged first.
- Produces: `chooseSkill(...)` result type gains `changed?: boolean`; `insertPrompt(text: string): Promise<boolean>`
  in `TerminalPane.svelte`; UI copy below.

- [ ] **Step 1: Write the failing tests**

```go
func TestASessionCanAddASkillAgainAfterItsGuidanceChanges(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	_, session, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Review security"}))
	choose := func(action, revision string) (int, map[string]any) {
		code, out, _ := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"sessionId": session["id"], "skillId": "builtin:review", "action": action, "revision": revision})
		return code, out
	}
	choose("drafted", "1")
	_, admin, _ := f.do(t, f.cookie, "GET", "/api/v2/admin/system-skills", nil)
	// sk := the builtin:review entry of skillbuddy.Builtins(), with Instructions "NEW ADMIN TEXT for review."
	f.do(t, f.cookie, "PUT", "/api/v2/admin/system-skills", map[string]any{"version": admin["version"], "skill": sk})
	code, out := choose("inspect", "")
	skill := out["skill"].(map[string]any)
	if code != 200 || out["changed"] != true || skill["revision"] == "1" || !strings.Contains(out["text"].(string), "NEW ADMIN TEXT") {
		t.Fatalf("inspect %d %v", code, out)
	}
	if code, out = choose("drafted", skill["revision"].(string)); code != 200 {
		t.Fatalf("add again %d %v", code, out)
	}
}
```

In `web/tests/terminal-workspace.e2e.mjs`, beside the route at `:37`, answer
`/api/v2/skill-buddy/choose`: `inspect` with `{text: 'Skill guidance v2', skill: {…, revision: '2'}, changed: true}`,
other actions with `{text: 'Skill guidance v2', skill}` while keeping each posted body. After the block at `:294`:
Review skill shows "This skill changed since you added it. This is its current guidance."; Add to message posts
`revision: '2'`; with the recommendation's `state: 'drafted'` a Remove button posts `action: 'dismissed'` and the note
reads "Removed from this session's list. Text already in your message stays there."

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run TestASessionCanAddASkillAgain -count=1`
Expected: FAIL with "inspect 200" and `revision:1` before plan E's task; PASS after it. The browser suite fails on the
missing sentence and the missing Remove button.

- [ ] **Step 3: Implement**

`SkillBuddy.svelte`: `inspect` keeps `out.changed` in `preview`; the preview shows the sentence above when it is set.
The row condition at `:76` also holds for `skill.state === 'drafted' && !context.outcomeId`, so a session draft gets
Read guidance and Remove; the note after a session removal is the sentence above. In `choose`, when `oninsert`
answers false: post `dismissed` for that skill (so no receipt stays), then show `noRoom` when the caller gave `fits`,
else "Nothing was inserted. Check the session, then add the skill again."; delete the `shortcut:` comment at `:45`.
`TerminalPane.svelte`: `insertPrompt` returns `false` on its early return and `true` after the paste; `:682` passes
`oninsert={insertPrompt}`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -run 'SkillBuddy|TestASessionCanAdd' -count=1`; build the UI and run
`REET_UI_URL=http://127.0.0.1:N node tests/terminal-workspace.e2e.mjs` and `node tests/chat.e2e.mjs`. Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SESSION-SKILLS-2.md`, changelog fragment `changelog.d/suggested-skills-changed.md`
(`- **Suggested skills**: a skill whose guidance changed can be reviewed and added again, and a draft can be removed.`), then:

```bash
git add web/src/lib/SkillBuddy.svelte web/src/lib/skillBuddy.ts web/src/lib/terminal/TerminalPane.svelte web/tests/terminal-workspace.e2e.mjs internal/api/skill_buddy_test.go docs/handoffs/log/SESSION-SKILLS-2.md changelog.d/suggested-skills-changed.md
git commit -m "Let a session review, re-add and remove changed skill guidance"
```

### Task 3: The start dialog shows which skills the chosen machine and agent do not have

Closes: D-3, B-12.

**Files:**
- Modify: `internal/api/terminal.go:56` (route), `internal/api/terminal_skills.go:250-321`
- Modify: `web/src/lib/terminal/api.ts:355`, `web/src/lib/terminal/skills.ts`, `web/src/lib/install.ts:89-91` (comment)
- Modify: `web/src/lib/home/SkillPromptPicker.svelte:7-16,26-38`, `web/src/lib/StartAgentDialog.svelte:457-465,997`,
  `web/src/lib/home/SessionComposer.svelte:338`
- Test: `internal/api/terminal_skills_test.go`, `web/src/lib/terminal/skills.test.mjs`, `web/tests/start-agent.e2e.mjs`

**Interfaces:**
- Consumes: Task 1 (`sessionReads`, `buildSessionSkills`).
- Produces: `GET /api/v2/machines/{agentId}/skills?tool=<agent>&chat=1&dir=<folder>` (new), registered as
  `s.terminal(s.sameOriginRead(s.machineSkills))`, answering `SessionSkills`;
  `(s *server) machineHost(uid int64, agentID string) (string, error)` (new, the body of `sessionMachine` at
  `:304-320`); `(s *server) sessionSkillsFor(uid int64, tool string, structured bool, agentID, host, dir string)
  (SessionSkills, error)` (new, what both handlers call); `SessionSkills.Missing []string` with JSON
  `missing,omitempty`: names of Active library skills (`DesiredSkillsFor(uid, time.Now()).Active`) with no native
  machine row, sorted by lower-cased name; web `machineSkills(agentId: string, tool: string, chat: boolean, signal?:
  AbortSignal): Promise<SessionSkills>` (new); `missingSkills(prompt: string, missing: string[]): string[]` (new, in
  `skills.ts`); `SkillPromptPicker` props `missing?: string[]` and `where?: string`.

- [ ] **Step 1: Write the failing tests**

```go
func TestMachineSkillsNamesActiveSkillsTheAgentCannotLoadThere(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	base := ""
	if _, err := f.st.SaveLibraryContentFor(f.uid, "", storeWrite("alpha", skillbundle.ContentFile{Path: "SKILL.md", Data: []byte("---\nname: alpha\ndescription: about alpha\n---\nDo it.\n")}, &base)); err != nil {
		t.Fatal(err)
	}
	code, out, raw := f.do(t, f.cookie, "GET", "/api/v2/machines/"+f.agent.ID+"/skills?tool=claude", nil)
	if code != 200 || fmt.Sprint(out["missing"]) != "[alpha]" || out["host"] != f.agent.Host {
		t.Fatalf("%d %s", code, raw)
	}
	if code, _, _ = f.do(t, "", "GET", "/api/v2/machines/"+f.agent.ID+"/skills?tool=claude", nil); code == 200 {
		t.Fatal("answered without a login")
	}
}
```

`skills.test.mjs`: `missingSkills('Use the pdf-forms skill. Then use the PDF skill: fill it.', ['pdf', 'review'])`
is `['pdf']`; `missingSkills('Use the pdf-forms skill.', ['pdf'])` is `[]`; an empty `missing` gives `[]`.
`start-agent.e2e.mjs`: answer the new route with `{skills: [], missing: ['pdf'], host: 'box', machineSeen: 1}`; typing
"Use the pdf skill." in the prompt shows the line in Step 3; in Use a skill the `pdf` row is disabled with its reason.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run TestMachineSkillsNames -count=1`
Expected: FAIL with "404" in the message (no such route).

- [ ] **Step 3: Implement**

Move the body of `terminalSessionSkills` after `sessionMachine` into `sessionSkillsFor`, add `Missing`, and call it
from both handlers. `machineSkills` refuses a `tool` that is not a launch agent with 400 "Choose an agent.".
`missingSkills` matches, case-insensitively, the sentence `useSkillPrompt` writes: `Use the <name> skill` followed by
`.` or `:`. `SkillPromptPicker`: a row whose name is in `missing` goes to a last group "Not on this machine", is
disabled, with the reason "Not on <where> yet." `StartAgentDialog` and `SessionComposer` read `machineSkills` when
the machine, agent or chat choice changes, pass `missing` and `where` (`<host> for <agent name>`), and show under the
prompt field, `role="status"`, when `missingSkills(prompt, missing)` is not empty:
"<host> does not have these skills for <agent name> yet: pdf, review. The agent will not find them."
A failed read shows nothing and blocks nothing. Rewrite the two comments that say every Active skill is on every
machine (`install.ts:89-91`, `SkillPromptPicker.svelte:7-10`).

B-12, the list itself: `SkillQuery` and `listSkills` (`web/src/lib/api.ts:641-648`) gain `library?: boolean`, sent
as `library=1`. The server already answers it by adding the skills that have no shelf row, which are the ones written
and never published (`internal/api/library_skills.go:81,164-213`; `reet_list_skills` uses it,
`internal/api/mcp_server.go:434`). `SkillPromptPicker` and `readPromptLibrary` (`web/src/lib/prompts/library.ts:13`)
pass it, so such a skill is listed and its `{{skill:}}` token resolves, with the same `Skill` shape every caller
reads today. A skill reet holds no copy of is due on no machine, so `DesiredSkillsFor` leaves it out:
`sessionSkillsFor` also adds to `Missing` the names of the `SkillsPageFor(uid, "active", now)` rows whose `HasCopy`
is false, and its row is disabled in the two dialogs like any other missing one. Tests: in
`TestMachineSkillsNamesActiveSkillsTheAgentCannotLoadThere`, an Active item without content (made by
`RestoreSnapshotFor` with a one-skill snapshot) is in `missing` too; in `start-agent.e2e.mjs`, answer `/api/skills`
with a second skill only when the request carries `library=1`, and Use a skill lists it. Not built: the prompts page
has no machine, so it still offers a skill reet holds no copy of.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -run 'MachineSkills|TerminalSessionSkills' -count=1`,
`cd web && node --test src/lib/terminal/skills.test.mjs`, then the `start-agent` browser suite. Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SESSION-SKILLS-3.md`, changelog fragment `changelog.d/start-dialog-missing-skills.md`
(`- **Starting a session**: the dialog now says when a skill named in the prompt is not on the chosen machine for the chosen agent.`), then:

```bash
git add internal/api/terminal.go internal/api/terminal_skills.go internal/api/terminal_skills_test.go web/src/lib web/tests/start-agent.e2e.mjs docs/handoffs/log/SESSION-SKILLS-3.md changelog.d/start-dialog-missing-skills.md
git commit -m "Warn when a prompt names a skill the chosen machine lacks"
```

Not built: the launch bar and the prompts page have no machine at hand and stay as they are; `{{skill:}}` tokens are
not filtered, because the warning reads the final prompt text whatever put the sentence there.

### Task 4: The picker says what has not arrived and what changed since the session started

Closes: D-5, D-12.

**Files:**
- Modify: `internal/api/terminal_skills.go` (`SessionSkills`, `sessionSkillsFor`, `terminalSessionSkills`)
- Modify: `internal/store/store_skill_reports.go` (after `SkillActivityFor`, `:770`)
- Modify: `web/src/lib/terminal/skills.ts`, `web/src/lib/terminal/SkillPicker.svelte:181-185`
- Test: `internal/store/store_skill_reports_test.go`, `internal/api/terminal_skills_test.go`,
  `web/src/lib/terminal/skills.test.mjs`

**Interfaces:**
- Consumes: Task 3 (`sessionSkillsFor`, `Missing`); `(*store.Store).SyncMachinesFor(uid int64, now time.Time)
  ([]store.SyncMachine, error)` (`internal/store/store_sync_machines.go:76`).
- Produces: `(*store.Store).SkillsChangedOnMachineSince(uid int64, agentID string, since int64) ([]string, error)`
  (new): distinct `machine_skills.name` for that machine with `at > since` and state `installed` or `removed`, by
  lower-cased name; `reloadNote(tool string) string` (new); `SessionSkills` fields `SyncState string`
  (`syncState,omitempty`), `Changed []string` (`changed,omitempty`), `Reload string` (`reload,omitempty`); web
  `pendingLine(missing: string[], host: string, agent: string, state: string): string` (new) and
  `changedLine(changed: string[], host: string, reload: string): string` (new).

- [ ] **Step 1: Write the failing tests**

```go
func TestSkillsChangedOnMachineSinceListsInstallsAndRemovalsAfterATime(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	agent, folder := reportAgent(t, s, uid, "box"), "~/.agents/skills"
	reportOf(t, s, uid, agent, time.UnixMilli(1_000), SkillReportEntry{Folder: folder, Name: "old", State: "installed"})
	reportOf(t, s, uid, agent, time.UnixMilli(9_000), SkillReportEntry{Folder: folder, Name: "old", State: "installed"},
		SkillReportEntry{Folder: folder, Name: "New", State: "installed"}, SkillReportEntry{Folder: folder, Name: "gone", State: "removed"},
		SkillReportEntry{Folder: folder, Name: "bad", State: "failed"})
	got, err := s.SkillsChangedOnMachineSince(uid, agent, 5_000)
	if err != nil || !slices.Equal(got, []string{"gone", "New"}) {
		t.Fatal(got, err)
	}
}

func TestReloadNoteIsPerAgent(t *testing.T) {
	for tool, want := range map[string]string{"claude": "", "codex": "", "cline": "",
		"opencode": "Restart this session to pick up changes.", "copilot": "Run /skills reload in this session to pick up changes.",
		"antigravity": "Run /skills reload in this session to pick up changes.", "pi": "Run /reload in this session to pick up changes."} {
		if got := reloadNote(tool); got != want {
			t.Errorf("%s: %q", tool, got)
		}
	}
}
```

Extend `TestMachineSkillsNamesActiveSkillsTheAgentCannotLoadThere` (Task 3): `out["syncState"] == "needs-update"`
(what that fixture's machine reports; checked against `61002e2`). `skills.test.mjs`: the sentences in Step 3.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/store -run TestSkillsChangedOnMachineSince -count=1`
Expected: FAIL to build with "s.SkillsChangedOnMachineSince undefined".

- [ ] **Step 3: Implement**

`sessionSkillsFor` sets `SyncState` from the machine's row in `SyncMachinesFor`. `terminalSessionSkills` alone sets
`Changed` (since `session.CreatedAt`) and, when it is not empty, `Reload = reloadNote(session.Tool)`.
`pendingLine` is `''` for no missing skill, else "3 Active skills are not on box for Claude Code yet." ("1 Active
skill is not …") followed by one sentence by state: `installing`, `updating`: " They are being installed.";
`offline`: " They arrive when the machine is back."; `blocked`: " This machine has not allowed reet to write
skills."; `paused`: " Skill sync is paused for this machine."; `failed`: " Skill sync failed there.";
`needs-update`: " Update reet on this machine."; `needs-newer-controller`: " Update this controller."; anything
else: " They are installed, but not in a folder Claude Code reads." `changedLine` is `''` for no change, else
"2 skills changed on box since this session started." plus a space and `reload` when set. `SkillPicker.svelte`
shows both as `<p class="note" role="status">` above the "were read" line, the first ending in
`<a href="/sync" target="_blank" rel="noopener">Open Sync</a>`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api -run 'SkillsChangedOnMachine|ReloadNote|MachineSkills' -count=1` and
`cd web && node --test src/lib/terminal/skills.test.mjs`. Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SESSION-SKILLS-4.md`, changelog fragment `changelog.d/session-skills-pending-changed.md`
(`- **Skills in a session**: the list says which Active skills have not reached the machine and what an agent must do to see changes.`), then:

```bash
git add internal/api/terminal_skills.go internal/api/terminal_skills_test.go internal/store/store_skill_reports.go internal/store/store_skill_reports_test.go web/src/lib/terminal docs/handoffs/log/SESSION-SKILLS-4.md changelog.d/session-skills-pending-changed.md
git commit -m "Say in the picker what is pending and what changed"
```

### Task 5: A pin whose skill left the library no longer blocks saving

Closes: D-8, and its part of D-22.

**Files:**
- Modify: `internal/api/skill_preferences.go:42-48`
- Test: `internal/api/skill_preferences_test.go`

**Interfaces:**
- Consumes: `(*store.Store).SkillPreferencesFor`, `LibraryItemFor`, `SaveSkillPreferencesFor` (existing).
- Produces: no new name. A stored pin is kept without the load check while its item is an Active skill, and left
  out of what is saved otherwise; a new pin keeps today's check and sentence.

- [ ] **Step 1: Write the failing test**

```go
func TestADeadPinDoesNotBlockSavingAndIsDropped(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	// alpha and beta saved as Task 3's test saves alpha; items, _ := f.st.LibraryFor(f.uid); a, b := items[0], items[1]
	path := "/api/v2/profile/skill-preferences"
	pinA := map[string]any{"skillId": "library:" + a.ID, "stage": "code"}
	pinB := map[string]any{"skillId": "library:" + b.ID, "stage": "review"}
	_, first, _ := f.do(t, f.cookie, "PUT", path, map[string]any{"version": 0, "pins": []map[string]any{pinA}})
	f.st.SetSkillStatusFor(f.uid, []string{a.ID}, store.SkillArchived, time.Now())
	code, out, raw := f.do(t, f.cookie, "PUT", path, map[string]any{"version": first["version"], "pins": []map[string]any{pinA, pinB}})
	if pins, _ := out["pins"].([]any); code != 200 || len(pins) != 1 || pins[0].(map[string]any)["skillId"] != "library:"+b.ID {
		t.Fatalf("save with a dead pin: %d %s", code, raw)
	}
	if code, _, raw = f.do(t, f.cookie, "PUT", path, map[string]any{"version": out["version"], "pins": []map[string]any{pinB, pinA}}); code != 422 {
		t.Fatalf("a new pin for an Archived skill: %d %s", code, raw)
	}
	if code, _, raw = f.do(t, f.cookie, "PUT", path, map[string]any{"version": first["version"], "pins": []map[string]any{pinB}}); code != 409 {
		t.Fatalf("a stale form: %d %s", code, raw)
	}
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestADeadPinDoesNotBlock -count=1`
Expected: FAIL with `save with a dead pin: 422 {"error":"A pinned skill must be an Active skill in your library."}`

- [ ] **Step 3: Implement the check in `skillPreferencesPut`**

Read the stored preferences once. For each pin in the body: when its `skillId` is among the stored pins, keep it only
if `LibraryItemFor(uid, id without "library:")` returns an Active skill item (no size check, so a pinned skill that
grew stays pinned), else leave it out; otherwise run today's `buddyLoad` check with today's 422 sentence.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -run 'SkillPreferences|DeadPin' -count=1`. Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SESSION-SKILLS-5.md`, changelog fragment `changelog.d/dead-skill-pins.md`
(`- **Skill pins**: a pin for a skill you archived or deleted no longer stops other pins from saving; it is cleared on the next save.`), then:

```bash
git add internal/api/skill_preferences.go internal/api/skill_preferences_test.go docs/handoffs/log/SESSION-SKILLS-5.md changelog.d/dead-skill-pins.md
git commit -m "Drop a dead skill pin instead of refusing every save"
```

### Task 6: Every pin and tag the page offers can match, and preferences lead the suggestions instead of replacing them

Closes: D-9, D-10, D-18, and their part of D-22.

**Files:**
- Modify: `internal/skillbuddy/resolve.go:10-25,27-52,124-131,153-159,180-196`,
  `internal/skillbuddy/recommend.go:70-76`
- Modify: `internal/api/skill_buddy.go:44-47` (session task), `:236-237`, `internal/api/skill_buddy_mcp.go:37-38`
- Test: `internal/skillbuddy/resolve_test.go`, `internal/skillbuddy/recommend_test.go`,
  `internal/api/skill_buddy_test.go`

**Interfaces:**
- Consumes: `stageForms` (`recommend.go:89`), `(*store.Store).SkillBuddyRecordsFor` (existing).
- Produces: `phraseFields` entries `{field, word, value string}`; `stageFromTask(task string) string` (new): the one
  stage the task's words name, `""` for none or for two different ones; `Resolution.Fill []Skill` (new): the text
  matches not already in `Skills`, in rank order; `func (r Resolution) Shown() []Skill` (new): `Skills` then `Fill`,
  at most four; `goVerbNext` (new, in `recommend.go`). Factory keeps reading `Resolution.Skills` and does not change.

- [ ] **Step 1: Write the failing tests** (the first four were run against `61002e2` and fail as Step 2 says)

```go
func TestAStagePinAppliesInAChatThatNamesTheStage(t *testing.T) {
	prefs := SkillPreferences{Pins: []SkillPin{{SkillID: "library:rev", Stage: "review"}}}
	got := Resolve(MatchContext{Task: "please review this change"}, []Skill{{ID: "library:rev", Source: "personal"}}, prefs)
	if got.UsedDefault || !equal(ids(got.Skills), []string{"library:rev"}) {
		t.Fatalf("got %v usedDefault=%v", ids(got.Skills), got.UsedDefault)
	}
}

func TestEverySelectorThePageOffersCanBeInferred(t *testing.T) {
	for _, c := range []struct {
		task string
		pin  SkillPin
	}{
		{"add a feature to the importer", SkillPin{Scenario: "feature"}}, {"refactor the importer", SkillPin{Scenario: "refactor"}},
		{"update the documentation", SkillPin{Scenario: "documentation"}}, {"design the database schema", SkillPin{DesignType: "data"}},
		{"fix a concurrency fault", SkillPin{DesignType: "concurrency"}}, {"harden security", SkillPin{DesignType: "security"}},
		{"improve reliability", SkillPin{DesignType: "reliability"}}, {"polish the frontend", SkillPin{DesignType: "frontend"}},
		{"write an integration test", SkillPin{TestType: "integration"}}, {"an end-to-end run", SkillPin{TestType: "end-to-end"}},
		{"measure performance", SkillPin{TestType: "performance"}}, {"check accessibility of the form", SkillPin{TestType: "accessibility"}},
	} {
		c.pin.SkillID = "library:x"
		got := Resolve(MatchContext{Task: c.task}, []Skill{{ID: "library:x", Source: "personal"}}, SkillPreferences{Pins: []SkillPin{c.pin}})
		if got.UsedDefault || len(got.Skills) != 1 {
			t.Errorf("%q: pin %+v did not apply", c.task, c.pin)
		}
	}
}

func TestPreferencesLeadAndTextMatchesFill(t *testing.T) {
	catalogue := append([]Skill{{ID: "library:any", Source: "personal", Tags: []string{"match:any"}},
		{ID: "library:fav", Source: "personal", Favourite: true, Tags: []string{"match:any"}}}, Builtins()...)
	res := Resolve(MatchContext{Task: "review the security of the login form"}, catalogue, SkillPreferences{})
	if !equal(ids(res.Skills), []string{"library:fav", "library:any"}) ||
		!equal(ids(res.Shown()), []string{"library:fav", "library:any", "builtin:review", "builtin:upstream-security-diff"}) {
		t.Fatalf("skills %v shown %v", ids(res.Skills), ids(res.Shown()))
	}
}

func TestTheVerbGoNamesNoTopic(t *testing.T) {
	has := func(task string) bool {
		for _, sk := range Recommend(task, "", Builtins()) {
			if sk.ID == "builtin:go" {
				return true
			}
		}
		return false
	}
	for _, task := range []string{"go ahead and tidy the readme", "let us go through the docs and update the changelog", "when I go to settings the page is blank"} {
		if has(task) {
			t.Errorf("%q suggested builtin:go", task)
		}
	}
	for _, task := range []string{"port the parser to go", "add a go benchmark for the parser"} {
		if !has(task) {
			t.Errorf("%q no longer suggests builtin:go", task)
		}
	}
}
```

In `internal/api/skill_buddy_test.go`, `TestGuidanceAlreadyInTheDraftDoesNotSteerSuggestions`: a chat session as in
Task 2; ask `/api/v2/skill-buddy/recommendations` with `task: "tidy the notes"` and keep the ids; inspect and draft
`builtin:code`; change that skill's text through the admin route; ask again with `task: "tidy the notes\n\n" +` the
drafted text; the ids, leaving out `builtin:code` itself, equal the first answer's.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/skillbuddy -run 'TestAStagePin|TestEverySelector|TestPreferencesLead|TestTheVerbGo' -count=1`
Expected: FAIL with "got [] usedDefault=true", twelve "did not apply" lines, `res.Shown undefined` (build), and three
"suggested builtin:go" lines.

- [ ] **Step 3: Implement**

`phraseFields` keeps its four entries first and gains one or two words per remaining value (scenario: `feature`,
`refactor`, `refactoring`, `documentation`, `docs`; design: `schema`, `database` for `data`, `concurrency`,
`security`, `reliability`, `frontend`; test: `integration`, `end to end`, `e2e`, `performance`, `accessibility`,
`security`); `inferred` sets the field to the entry's `value` when it is empty. In `Resolve`, after `inferred`, an
empty `c.Stage` becomes `stageFromTask(c.Task)` for pins and tags only; `Recommend` still gets `ctx.Stage`. A skill
matched by `match:any` alone gets class 3 when it is a favourite and class 4 when it is not, with the reason "Tagged
for any work." `Fill` is `recommended` without the ids already in `Skills`; `UsedDefault` and the existing fallback
stay. `words()` skips `go` when the next token is in `goVerbNext`: `ahead`, `through`, `to`, `on`, `back`, `over`,
`into`. `buddyRecommendations` and `executeMCPBuddy` use `resolved.Shown()`. In the session branch of `buddyScope`,
remove from `in.Task` the text `skillbuddy.Prompt(rec.Skill)` of every `drafted` record of that scope that still
holds instructions, before it is joined to the title.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/skillbuddy ./internal/api -run 'Resolve|Recommend|Pin|Selector|Preferences|Go|SkillBuddy|Guidance|Factory' -count=1`
Expected: PASS, including `TestFactoryApprovalAddsOnlyPinnedSkills`.

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SESSION-SKILLS-6.md`, changelog fragment `changelog.d/skill-suggestions-reach.md`
(`- **Suggested skills**: every pin and tag choice can now match, and your own skills lead the list with system skills after them.`), then:

```bash
git add internal/skillbuddy internal/api/skill_buddy.go internal/api/skill_buddy_mcp.go internal/api/skill_buddy_test.go docs/handoffs/log/SESSION-SKILLS-6.md changelog.d/skill-suggestions-reach.md
git commit -m "Make every skill selector reachable and keep system suggestions"
```

### Task 7: A skill too long for a message is offered by its name when this machine has it

Closes: D-7. **Depends on decision D4.** If the answer is the other one (limits are raised), only the two hint
sentences of Step 3 are kept and the Insert its name button is not built.

**Files:**
- Modify: `internal/skillbuddy/recommend.go` (`Skill` struct), `internal/api/skill_buddy.go:216-268,293-301,363-365`
- Modify: `web/src/lib/skillBuddy.ts:3,10`, `web/src/lib/SkillBuddy.svelte:36-52,74-77,83-90`
- Test: `internal/api/skill_buddy_test.go`, `web/tests/chat.e2e.mjs`

**Interfaces:**
- Consumes: Task 3 (`sessionSkillsFor`), Task 1 (`skillInvocation`), `sessionMachine`. From plan E Task 9 (decision D4):
  `skillbuddy.Skill.Files int` (JSON `files`) and `Skill.Mode string` (JSON `mode`), which `buddyLoad` sets; if that
  task has not landed, add `Files int` with JSON `files` to `skillbuddy.Skill`, set at `skill_buddy.go:198` to
  `len(rev.Files)`, and plan E reuses it.
- Produces: `skillbuddy.Skill.Reference string` with JSON `reference,omitempty` (new): the picker's sentence for that
  skill, set only for a personal skill that has a native row on the session's machine;
  `referencesFor(rows []SessionSkill, skills []skillbuddy.Skill)` (new, pure) and
  `(s *server) buddyReferences(uid int64, sessionID string, skills []skillbuddy.Skill)` (new, calls it); body field
  `reference bool` on `POST /api/v2/skill-buddy/choose`; web `chooseSkill(context, skillId, action, revision = '',
  reference = false)`.

- [ ] **Step 1: Write the failing test**

```go
func TestReferencesForNamesOnlyAPersonalSkillWithANativeRow(t *testing.T) {
	rows := []SessionSkill{{Name: "Long", Native: true, Invocation: "Use the Long skill."}, {Name: "other"}}
	skills := []skillbuddy.Skill{{ID: "library:1", Name: "long", Source: "personal"}, {ID: "library:2", Name: "other", Source: "personal"},
		{ID: "builtin:x", Name: "Long", Source: "builtin"}}
	referencesFor(rows, skills)
	if skills[0].Reference != "Use the Long skill." || skills[1].Reference != "" || skills[2].Reference != "" {
		t.Fatalf("%+v", skills)
	}
}
```

And `TestATooLongSkillNotOnTheMachineIsRefusedByName` in `internal/api/skill_buddy_test.go`: a chat session as in
Task 2; a library skill `long` whose `SKILL.md` body is 3,000 bytes, saved with `storeWrite` (no machine row).
Inspect answers `tooLong: true` and no `reference` in `skill`; `drafted` with `reference: true` answers 409 "This
skill is not on this session's machine for this agent."; `drafted` without `reference` keeps today's 400.

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run 'TestReferencesFor|TestATooLongSkill' -count=1`
Expected: FAIL to build with "undefined: referencesFor".

- [ ] **Step 3: Implement**

`referencesFor` sets `Reference` to the row's `Invocation` on each personal skill whose name equals, without regard
to case, a native row's; `buddyReferences` builds the session's list once with `sessionSkillsFor` and calls it. Call it in `buddyRecommendations` after
`buddyFlagUnloadable` and in the inspect branch, for a session only. In `buddyApply`, a session `drafted` with
`reference` returns the reference as the text and skips the 1,500-byte check; with no reference it answers the 409
above. A skill over 12,000 bytes cannot be loaded at all, so for it the web sends `reference` from the row.
`SkillBuddy.svelte`: a row with `cannotLoad` and `reference` gets a button "Insert its name"; the preview, when
`tooLong`, shows "This skill is too long to add as text." and, with a reference, the same button and "Its name asks
the agent to use the copy installed on this machine."; without one, "It is not installed on this machine for this
agent." The sentence about typing "/" goes. When the skill has files beside `SKILL.md` and is added as text, show
"Only this text is added. The skill's other files stay on the machine."

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -run 'SkillBuddy|TooLong' -count=1` and the `chat` browser suite (add: a row with
`cannotLoad` and `reference` shows Insert its name, and the click puts the sentence in the composer). Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SESSION-SKILLS-7.md`, changelog fragment `changelog.d/long-skill-by-name.md`
(`- **Suggested skills**: a skill too long to add as text can be added by name when the session's machine has it.`), then:

```bash
git add internal/skillbuddy/recommend.go internal/api/skill_buddy.go internal/api/skill_buddy_test.go web/src/lib/SkillBuddy.svelte web/src/lib/skillBuddy.ts web/tests/chat.e2e.mjs docs/handoffs/log/SESSION-SKILLS-7.md changelog.d/long-skill-by-name.md
git commit -m "Add a long skill to a session by name"
```

### Task 8: Suggested skills on a desk, and a task line where there is no draft

Closes: D-11.

**Files:**
- Modify: `web/src/lib/terminal/TerminalPane.svelte:4-8` (`TerminalActions`), `:41`, `:486-494`, `:682`
- Modify: `web/src/lib/desks/DeskToolbar.svelte:45`
- Test: `web/tests/desks.e2e.mjs`, `web/tests/terminal-workspace.e2e.mjs`

**Interfaces:**
- Consumes: `SkillBuddy` prop `context.task` (existing; the panel already asks again when the task changes).
- Produces: `TerminalActions.canSuggest: boolean` (new, true for an agent's pane) and
  `TerminalActions.suggestSkills: () => void` (new); a text field labelled "What are you working on?".

- [ ] **Step 1: Write the failing tests**

`desks.e2e.mjs`: with an agent's pane focused, the toolbar has a button named "Suggested skills"; a click opens the
dialog "Suggested skills"; with a shell pane focused the button is disabled. `terminal-workspace.e2e.mjs`, after
`:294`: typing "review the login form" into "What are you working on?" makes the next
`/api/v2/skill-buddy/recommendations` request carry `task: 'review the login form'`.

- [ ] **Step 2: Run them and see them fail**

Run: build the UI, then `REET_UI_URL=http://127.0.0.1:N node tests/desks.e2e.mjs`
Expected: FAIL: no button named "Suggested skills" in the desk toolbar.

- [ ] **Step 3: Implement**

Add the two members to `TerminalActions` and to the object at `:488` (`suggestSkills` sets `buddyOpen = true`).
`DeskToolbar.svelte`: after the Skills button, a button "Suggested skills" with the title "Suggested system and
personal skills for this task", disabled when `off || !a?.canSuggest`. In the dialog at `:682`, above the panel, a
labelled text input bound to a new `buddyTask` state, 200 characters at most, passed as
`context={{ sessionId: session.id, task: buddyTask }}`.

- [ ] **Step 4: Run the tests and see them pass**

Run: the `desks`, `desks-phone` and `terminal-workspace` browser suites. Check 390 px and desktop, light and dark.
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SESSION-SKILLS-8.md`, changelog fragment `changelog.d/suggested-skills-desks.md`
(`- **Desks**: Suggested skills is in the desk toolbar, and a terminal session can say what it is working on.`), then:

```bash
git add web/src/lib/terminal/TerminalPane.svelte web/src/lib/desks/DeskToolbar.svelte web/tests docs/handoffs/log/SESSION-SKILLS-8.md changelog.d/suggested-skills-desks.md
git commit -m "Open Suggested skills from a desk"
```

### Task 9: A skill used through the picker is recorded, and skills used in a project lead the next session there

Closes: D-13 (the rest), D-14.

**Files:**
- Modify: `internal/api/terminal.go:56`, `internal/api/terminal_skills.go` (`SessionSkill`, builder line 184),
  `internal/api/skill_buddy.go:236-240`, `internal/store/store_skill_buddy.go`
- Modify: `web/src/lib/terminal/api.ts`, the picker's pick handlers in `web/src/lib/terminal/TerminalPane.svelte:171-188`
  and `web/src/lib/terminal/ChatPane.svelte:337-352`
- Test: `internal/store/store_skill_buddy_test.go`, `internal/api/terminal_skills_test.go`

**Interfaces:**
- Consumes: Task 3 (`sessionSkillsFor`), Task 6 (`Shown`), `(*store.Store).RecordSkillBuddyFor(uid int64, scope,
  session, stage string, sk skillbuddy.Skill) error` (`store_skill_buddy.go:59`), `LibraryItemFor`.
- Produces: `SessionSkill.LibraryItem string` with JSON `libraryItem,omitempty` (new, from
  `store.Skill.LibraryItemID`); `POST /api/v2/terminal/sessions/{id}/skills/used` with body `{"skillId": "<row id>"}`
  (new, handler `terminalSkillUsed`, answers 204); `(*store.Store).SkillBuddyProjectSkillsFor(uid int64, projectID,
  exceptSession string) ([]string, error)` (new): skill ids with state `drafted`, `selected` or `prepared` in other
  sessions of that project, newest first, ten at most; web `skillUsed(sessionId: string, skillId: string):
  Promise<void>` (new).

- [ ] **Step 1: Write the failing tests**

```go
func TestSkillBuddyProjectSkillsForListsWhatOtherSessionsOfTheProjectUsed(t *testing.T) {
	// a project (CreateFolderProjectFor) and three sessions (ReserveTerminalCreateFor, as store_terminal_test.go:489):
	// one and two in the project, three outside it
	s.RecordSkillBuddyFor(uid, "session:"+one, one, "", skillbuddy.Skill{ID: "library:a", Name: "a", Source: "personal", State: "drafted"})
	s.RecordSkillBuddyFor(uid, "session:"+one, one, "", skillbuddy.Skill{ID: "builtin:review", Name: "r", Source: "builtin", State: "dismissed"})
	s.RecordSkillBuddyFor(uid, "session:"+three, three, "", skillbuddy.Skill{ID: "library:c", Name: "c", Source: "personal", State: "drafted"})
	got, err := s.SkillBuddyProjectSkillsFor(uid, project, two)
	if err != nil || !slices.Equal(got, []string{"library:a"}) {
		t.Fatal(got, err)
	}
}
```

`terminal_skills_test.go`, `TestUsingAPickerSkillLeavesAReceipt`: `skillsEndpointFixture`, `importSkill(agent.Host,
"claude", "pdf")`, POST the new route with the row's id and the session cookie: 204, and
`st.SkillBuddyRecordsFor(uid, "session:"+session)` holds one record with id `library:<item id>`, state `drafted`,
the item's revision and the reason "Inserted from Skills."; a row id that is not in the list answers 404; no cookie
answers as the picker route does.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/store -run TestSkillBuddyProjectSkillsFor -count=1`
Expected: FAIL to build with "s.SkillBuddyProjectSkillsFor undefined".

- [ ] **Step 3: Implement**

The store query joins `skill_buddy_choices` to `terminal_sessions` on `session_id` and `user_id`, filters
`project_id`, groups by `skill_id` and orders by the newest `at`. `terminalSkillUsed` rebuilds the session's list,
finds the native row, and for a row with a library item records the receipt above; other rows answer 204 with no
receipt. `buddyRecommendations`, for a session whose row has a project: the catalogue skills with those ids that are
not yet listed go first, two at most, with the reason "Used in this project before."; the list stays at four. The two
pick handlers call `skillUsed` after a successful insert and ignore its failure.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/store ./internal/api -run 'SkillBuddy|PickerSkill|TerminalSessionSkills' -count=1`. Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SESSION-SKILLS-9.md`, changelog fragment `changelog.d/skills-used-in-project.md`
(`- **Skill insights**: skills inserted from a session's Skills list are recorded, and skills used in a project are suggested first in its next session.`), then:

```bash
git add internal/api internal/store/store_skill_buddy.go internal/store/store_skill_buddy_test.go web/src/lib/terminal docs/handoffs/log/SESSION-SKILLS-9.md changelog.d/skills-used-in-project.md
git commit -m "Record picker skill use and suggest a project's skills first"
```

Not built: receipts for the start dialog's skill line (no session exists yet) and for MCP loads (a connection is not
tied to a session, decision D5); a skill field on backlog items and saved prompts; a per-browser Pause that follows
the account.

### Task 10: System skills: a custom skill can be deleted, a switched-off one says so, and a default cannot change unnoticed

Closes: D-15, and its part of D-22.

**Files:**
- Modify: `internal/api/skill_buddy.go:169-176`, `web/src/lib/AdminSystemSkills.svelte:22-28,58`
- Create: `internal/skillbuddy/testdata/default_revisions.json` (new)
- Test: `internal/api/skill_buddy_test.go`, `internal/skillbuddy/recommend_test.go`,
  `web/tests/admin-system-skills.e2e.mjs`

**Interfaces:**
- Consumes: `PUT /api/v2/admin/system-skills` with `reset: true` (existing; it already removes any override).
- Produces: the 400 sentence "An administrator switched this system skill off."; the button "Delete skill"; the note
  "Skill deleted. Work that already chose it keeps its text."

- [ ] **Step 1: Write the failing tests**

`TestADisabledSystemSkillSaysItIsSwitchedOff` in `internal/api/skill_buddy_test.go`: a chat session as in Task 2;
PUT `builtin:review` with `disabled: true` through the admin route; `inspect` answers 400 with the sentence above.
`TestADefaultsTextCannotChangeWithoutANewRevision` in `internal/skillbuddy/recommend_test.go`: for every entry of
`Builtins()`, `testdata/default_revisions.json` holds its revision and the SHA-256 of its instructions; a changed
hash under an unchanged revision fails with "<id> changed its instructions without a new revision: change the
revision in defaults.json, then update testdata/default_revisions.json". The browser suite: a custom skill shows
Delete skill and no Restore repo default; the click sends `reset: true`.

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run TestADisabledSystemSkill -count=1`
Expected: FAIL with "Add community skills to your library before using them."

- [ ] **Step 3: Implement**

In `buddyLoad`, before the prefix check, a system skill of that id that is disabled returns `skillCannotLoad` with
the new sentence. In `AdminSystemSkills.svelte`, a chosen skill whose id is not among `answer.defaults` gets the
Delete skill button calling `save(true)`, and `save` shows the note above for it. Generate the JSON file once from
`Builtins()`.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api ./internal/skillbuddy -run 'SystemSkill|Defaults' -count=1` and the
`admin-system-skills` browser suite. Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SESSION-SKILLS-10.md`, changelog fragment `changelog.d/system-skills-delete.md`
(`- **System skills**: an administrator can delete a skill they added, and a switched-off skill says so when opened.`), then:

```bash
git add internal/api/skill_buddy.go internal/api/skill_buddy_test.go internal/skillbuddy web/src/lib/AdminSystemSkills.svelte web/tests/admin-system-skills.e2e.mjs docs/handoffs/log/SESSION-SKILLS-10.md changelog.d/system-skills-delete.md
git commit -m "Let an administrator delete a system skill they added"
```

Not built: a "repository default changed" mark on an edited default. It needs the default's revision stored with the
override; Restore repo default already shows the current default.

### Task 11: The docs describe the picker and sessions as they are

Closes: D-6 (the doc; plan G deletes the route and `addSessionSkill`), D-21 (**Depends on decision D5.** If the
answer is the other one, the sentence below is replaced by a description of the per-session entry), the doc part of
D-12.

**Files:**
- Modify: `docs/terminal-workspace.md:353-430`, `docs/skill-buddy.md:70-94`, `docs/structured-sessions.md:432-433`,
  `docs/start-agent-session.md:57-62`

**Interfaces:**
- Consumes: the copy of Tasks 1, 3 and 4. Produces: none.

- [ ] **Step 1: Write the check**

```bash
grep -n "Approve and install\|not installed on the machine: a private draft" docs/terminal-workspace.md
```

- [ ] **Step 2: Run it and see it fail**

Expected today: matching lines from the "Skills in a session" and "Installing a written or published skill"
sections.

- [ ] **Step 3: Rewrite the sections**

`docs/terminal-workspace.md`: three groups (for this agent, for other agents, New on this machine with Keep); which
folders count for which agent (Task 1's table, in words); the pending, changed and note lines; a table "After a
change: Claude Code, Codex and Cline pick it up while running; OpenCode needs the session restarted; Copilot and
Antigravity need `/skills reload`". Delete the install section. `docs/structured-sessions.md`: in a chat OpenCode
loads only its own skills folder, and the picker marks only those for insertion. `docs/skill-buddy.md`: "reet does
not connect the sessions it starts to its MCP server. A chat is started with no MCP servers from reet; a terminal
session uses what the agent's own configuration lists." `docs/start-agent-session.md`: the dialog's warning line.

- [ ] **Step 4: Run the check and see it pass**

Run the `grep` again: no output. `mkdocs build --strict` if the docs toolchain is installed.

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/SESSION-SKILLS-11.md`; no changelog fragment (docs only), then:

```bash
git add docs/terminal-workspace.md docs/skill-buddy.md docs/structured-sessions.md docs/start-agent-session.md docs/handoffs/log/SESSION-SKILLS-11.md
git commit -m "Describe session skills as the picker now works"
```

## Not planned

- D-20: no defect a person meets. The panel calls its entries "Reet built-in" consistently in the UI and the docs; a
  place to browse the fifteen skills reet serves at `/eyupio/<slug>` is a shelf page, which belongs to plan B.
- D-21, the build: decision D5 says not now. The optional per-session MCP entry is one piece of work for Factory
  stages and chats alike, so it is left to plan E's last task (E-11); the chat side it needs is the `mcpServers` value
  in `sessionRequest` (`internal/acpagent/spec.go:196`).
- D-22, the browser suites running against a mocked API: that is how every browser suite here works; the handler
  tests in Tasks 1 to 7, 9 and 10 cover the real routes.
- D-6, the dead install route, its handler, its test file and `addSessionSkill`: plan G. Tasks here use
  `skillsEndpointFixture` and `launchAPIFixture`, not `installFixture`, so that deletion breaks none of them.

# Factory Stage Skills Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Factory stage's skills are what its page shows, what its worker is sent whole, and what a person can still change, and every refusal says why in plain words.

**Architecture:** The stored stage's `SkillGuidance` stays the one record of what a stage holds; receipts, the Skills panel and the opening prompt are made to follow it. The opening prompt reserves room for guidance first, and a stage that cannot fit is not started and says so. A skill that cannot be pasted is held by reference to the machine's installed copy (decision D4), judged for the agent that starts the stage.

**Tech Stack:** Go 1.27, SQLite, Svelte 5 web app; the MCP tool list, written in `mcp/src/server.ts` and generated into `internal/api/mcp_tools.json` by `cd mcp && npm run export-tools` (`npm test` there fails when the two differ).

**Spec:** `docs/superpowers/specs/2026-12-05-machines-skills-setups-audit.md` (findings E-1 to E-18)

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

1. An outcome made before this work: its stages hold skills and have no receipt (or one purged after 90 days). Test in Task 1.
2. Two full skills (6,000 bytes) on a stage of a pipeline with ten long acceptance criteria. Test in Task 2.
3. A skill edited between **Read guidance** and **Use for this stage** on a stage that was sent back: the choice must replace the held copy, not add a second. Test in Task 1.
4. A stage whose agent changed after a skill was attached by reference (usage failover, or a stage edit): reach is judged for the agent that starts. Test in Task 9.
5. A split stage: two parts share one name, each with its own skills and a brief of up to 1,200 bytes. Tests in Tasks 2 and 5.

---

### Task 1: A stage's Skills panel shows what the worker gets, with Remove and "Use the current version"

Closes: E-1, E-5, E-17, part of E-18, and the shared "skill changed" fix that D-4 needs.

**Files:**
- Modify: `internal/api/gaffer_templates.go:152-159`; its callers `internal/api/gaffer_outcomes.go:156,675`, `internal/api/gaffer_factory_mcp.go:827,852`
- Modify: `internal/api/skill_buddy.go:34-91` (`buddyScope`), `:216-268` (`buddyRecommendations`), `:281-301` (inspect in `buddyChoose`); `internal/api/gaffer_factory_mcp.go:1163` (third caller of `buddyScope`)
- Modify: `internal/api/gaffer_outcomes.go:856-863` (`StartOutcomeSession`)
- Modify: `web/src/lib/skillBuddy.ts:9`, `web/src/lib/SkillBuddy.svelte:7,31,76,86`; `docs/skill-buddy.md:24-35`
- Test: `internal/api/skill_buddy_stage_test.go` (new), `web/tests/skill-buddy.e2e.mjs`

**Interfaces:**
- Consumes: none.
- Produces:
  - `type buddyPlace struct { scope, stage, task string; editable bool; held []skillbuddy.Skill; own int; criteria []string }` (new) and `func (s *server) buddyScope(uid int64, in buddyContext) (buddyPlace, error)`. `held` is the stored Factory stage's `SkillGuidance`, `own` is `len(st.Prompt)+len(st.Brief)`, `criteria` the pipeline's criterion texts; all three are empty for a session.
  - `func (s *server) recordAddedSkills(uid int64, o store.GafferOutcome, added int)` (new name for `recordPathwaySkills`).
  - `POST /api/v2/skill-buddy/choose` with `"action":"inspect"` answers `{"text","skill","changed":true}` with the **current** text and revision when a `selected`, `prepared` or `drafted` receipt holds another revision and a choice can still be made (`editable`). Not editable, or the skill no longer loads: the stored text, as today. Plan D's D-4 task adds only the session wording for `changed`.
  - Test helper `stageLibrarySkill(t *testing.T, st *store.Store, name, body string) string` (new), returning `library:<item id>`.

- [ ] **Step 1: Write the failing tests**

```go
func TestSkillsAttachedAtApprovalLeaveReceipts(t *testing.T) {
	st, srv, owner, project, _ := pathwayStart(t)
	id := stageLibrarySkill(t, st, "pinned-review", "Check the tenant boundary.")
	// st.SaveSkillPreferencesFor(1, pins: {SkillID: id, Stage: "review"}); gafferClient POST /api/v2/gaffer/outcomes,
	// no pathway, stages code, review, pr; o and key from the 201 answer.
	if !stageSkillShown(t, st, o.ID, key, 1, id) {
		t.Fatal("no receipt for the pinned skill on the review stage")
	}
	// POST /api/v2/skill-buddy/recommendations {"outcomeId","pipeline","stage":1}: the row for id has state "selected"; "editable" is true.
}

func TestAStageWithNoReceiptStillShowsItsSkills(t *testing.T) { // Review Focus 1
	// launchAPIFixture(t, chatCaps()); f.st.CreateGafferOutcomeFor as skill_buddy_test.go:211 does, with
	// Stages[1].SkillGuidance = []skillbuddy.Skill{reviewBuiltin()} and no receipt.
	// recommendations for stage 1: builtin:review has state "selected". action "dismissed": 200, and the stage holds 0 skills.
}

func TestInspectGivesTheCurrentTextOfAChangedSkill(t *testing.T) { // Review Focus 3
	// same fixture; choose builtin:review at revision "1" for stage 1; save the override skill_buddy_test.go:229-235 saves
	// (revision "2", "Different future guidance.").
	// inspect: "changed" true, skill.revision "2", text contains "Different future guidance."
	// choose "selected" with revision "2": 200; Stages[1].SkillGuidance has length 1, at revision "2".
}

func TestAReaskedLaunchStillMarksSkillsPrepared(t *testing.T) {
	// starter and launch as gaffer_outcomes_test.go:101-116, with SkillScope "factory:<outcome>:a:0" and a selected receipt there.
	// Start; put the receipt back to selected with f.st.RecordSkillBuddyFor; start again with the same RequestID.
	// want: the receipt's state is "prepared" and its session is the one returned.
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run 'TestSkillsAttachedAtApprovalLeaveReceipts|TestAStageWithNoReceiptStillShowsItsSkills|TestInspectGivesTheCurrentTextOfAChangedSkill|TestAReaskedLaunchStillMarksSkillsPrepared' -count=1`
Expected: FAIL with "no receipt for the pinned skill on the review stage", and the three others on their first assertion.

- [ ] **Step 3: Implement**

1. `recordAddedSkills`: drop the `pathway` parameter and the `pathway != ""` half of the condition; update the four callers. Every pipeline that is created or added now leaves `selected` receipts for its stages' skills.
2. `buddyScope` returns `buddyPlace`; the three callers read its fields. No rule changes here.
3. `buddyRecommendations`, Factory scope only: a row is chosen exactly when the stage holds the skill. A held skill is listed with its receipt's state when that is `selected` or `prepared`, otherwise `selected`, and is appended when the resolver did not suggest it. A `selected` or `prepared` receipt for a skill the stage does not hold is not appended, and a suggested row with such a receipt shows as `suggested`.
4. Inspect (`skill_buddy.go:288`): when the receipt matches, also call `buddyLoad`; answer as Produces says.
5. `StartOutcomeSession`: call `SkillBuddyPreparedFor` whenever a session comes back and `in.SkillScope != ""`, not only `if started`. `auditTerminalLaunch` stays inside `if started`.
6. Web. `SkillBuddy.svelte:76`: show **Read guidance** and **Remove** when `selected(skill) && context.outcomeId && answer?.editable`. `chooseSkill`'s answer and `preview` gain `changed?: boolean`. In the preview (`:86`), when `preview.changed`: the hint `This skill has changed since it was chosen. This is its current guidance.` and the button `Use the current version` (calls `choose(preview.skill)`); otherwise the existing hint, shown for `selected(preview.skill)`.
7. `docs/skill-buddy.md`: the panel lists what the stage holds, however it was attached; **Remove** works until the stage is done.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -count=1`, then `web/tests/skill-buddy.e2e.mjs` as the browser-suite trap in `AGENTS.md` describes, with a new case: a prepared skill on a stage sent back shows **Remove**; 390 px and desktop, light and dark.
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/STAGE-RECEIPTS-1.md`, changelog fragment `changelog.d/stage-skill-receipts.md`, then:

```bash
git add internal/api web/src/lib/SkillBuddy.svelte web/src/lib/skillBuddy.ts web/tests/skill-buddy.e2e.mjs docs changelog.d
git commit -m "Show the skills a stage holds in its Skills panel"
```

### Task 2: A stage's opening prompt carries its skills whole, or the stage says why it did not start

Closes: E-2, part of E-18.

**Files:**
- Modify: `internal/gaffer/outcome_runs.go:364-451` (`stagePrompt`), `:1732` (its only caller)
- Modify: `internal/gaffer/pathways.go:18-27` (constant, new function), `:196-200` (pathway check)
- Modify: `internal/api/skill_buddy.go:375-415` (`buddyApply`), `internal/api/skill_buddy_factory.go:16-80`
- Test: `internal/gaffer/skill_buddy_test.go`, `internal/api/skill_buddy_stage_test.go`

**Interfaces:**
- Consumes: none.
- Produces:
  - `func stagePrompt(o store.GafferOutcome, item store.GafferOutcomeSession, n int) (string, bool)`: false when reet's own sentences, the stage's own prompt and brief, the criteria and the guidance do not fit in `MaxOutcomePromptBytes` even with no handover and no brief.
  - `const stageFixedBytes = 1600` (new) and `func GuidanceFits(own int, criteria []string, guidance int) bool` (new) in `internal/gaffer/pathways.go`: `guidance <= MaxStageGuidanceBytes && own+len(criteria as criteriaPrompt writes them)+guidance+stageFixedBytes <= MaxOutcomePromptBytes`.
  - In `buddyApply`, a `why string` set inside the update function; when set it is the 409's text.
  - Test helper `twoFullSkills(t *testing.T) []skillbuddy.Skill` (new, package `gaffer`): two skills whose `skillbuddy.Prompt` lengths sum to `MaxStageGuidanceBytes`.

- [ ] **Step 1: Write the failing tests**

```go
func TestStagePromptSendsGuidanceWhole(t *testing.T) {
	skills := twoFullSkills(t)
	later := store.GafferOutcomeSession{Prompt: "BRIEF-MARKER build it", Stages: []store.GafferOutcomeStage{
		{Kind: "code", State: "done", Summary: strings.Repeat("h", maxHandoverBytes)}, {Kind: "review", SkillGuidance: skills}, {Kind: "test"}}}
	prompt, ok := stagePrompt(store.GafferOutcome{}, later, 1)
	// want: ok; len(prompt) <= MaxOutcomePromptBytes; both skills' Instructions are in prompt; "BRIEF-MARKER" is in prompt;
	// strings.HasSuffix(prompt, "Do not merge."); a first stage with a 6,000-byte brief is ok with both skills whole.
}

func TestAStageThatCannotFitIsNotStarted(t *testing.T) { // Review Focus 2
	// the same skills on a review stage whose pipeline has ten criteria of 300 bytes: ok is false
	// a custom stage with a MaxStagePromptBytes prompt and the same skills: ok is false
}

func TestGuidanceFits(t *testing.T) { // Review Focus 5 (the part's brief)
	// GuidanceFits(0, nil, MaxStageGuidanceBytes) is true; GuidanceFits(MaxStagePromptBytes, nil, MaxStageGuidanceBytes) is false
	// GuidanceFits(maxPartBriefBytes, nil, MaxStageGuidanceBytes) is false; GuidanceFits(0, ten 300-byte criteria, 3000) is true
}

func TestTheStageReserveCoversReetsOwnSentences(t *testing.T) {
	// every built-in kind and a custom stage, every other kind after it, no brief, skills or criteria, UsageFailover set and a
	// 400-byte SentBack: len(prompt)-400 <= stageFixedBytes. If it fails, raise the constant to the measured maximum
	// rounded up to the next 100; do not change the test.
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/gaffer -run 'TestStagePromptSendsGuidanceWhole|TestAStageThatCannotFitIsNotStarted|TestGuidanceFits|TestTheStageReserveCoversReetsOwnSentences' -count=1`
Expected: FAIL to build ("assignment mismatch: 2 variables but stagePrompt returns 1 value", "undefined: GuidanceFits")

- [ ] **Step 3: Implement**

1. `stagePrompt`: build the guidance apart from `text`, as `end` already is. Reserve, in this order: the instruction with a part's lines, the sent-back and usage-limit sentences, the guidance (every `skillbuddy.Prompt`, never clipped), `lead`, `end`, the images line and `2*len("…")`. If that alone passes the limit, first clip `stage.SentBack` with `clipBytes(…, 400)`; if it still does, return `"", false`. The handover text and the brief share what is left: each is clipped with `clipTo` to `max(room/2, room-len(the other))`, so a short one is kept whole and neither starves the other.
2. Caller (`:1732`): when false, `return fail(…)` with the state and note shape the refused-start branch uses (`:1956-1959`). First stage, state `failed`: `Not started: the <label> stage's skills, instructions and acceptance criteria do not fit in one opening prompt. Remove a skill from the stage or shorten the criteria, then try again.` Later stage, state `unfollowed`: `The <label> stage was not started: its skills, instructions and acceptance criteria do not fit in one opening prompt. Remove a skill from the stage or shorten the criteria, then try again.`
3. `buddyApply`: before appending, `!gaffer.GuidanceFits(len(st.Prompt)+len(st.Brief), <p's criterion texts>, size+len(text))` sets `why` to `<Name> does not fit on this stage: its skills, its own instructions and the pipeline's acceptance criteria share one opening prompt. Remove a skill, or choose a shorter one.`
4. `addStageSkill` gains `own int, criteria []string` and skips a skill that fails `GuidanceFits`; `resolveStageSkills` passes `len(st.Prompt)+len(st.Brief)` and `sessions[i].Criteria`.
5. `pathwayStages`: after the 6,000-byte check, `!GuidanceFits(len(st.Prompt), nil, size)` adds `The <pathway> pathway's <stage> stage has more instructions and guidance than fit in one opening prompt, with the skill <id>. Shorten the stage's prompt or use shorter skills.`

6. Update the tests that call `stagePrompt` for its second result: `grep -rn 'stagePrompt(' internal/gaffer/*_test.go` (four files).

Not built: a larger opening prompt (the 8,000 bytes are `terminalproto.MaxPromptBytes`, a protocol change) and guidance sent as a second message.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/gaffer ./internal/api -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/STAGE-PROMPT-ROOM-1.md`; changelog fragment `changelog.d/stage-prompt-room.md` (say that a stage which used to start with a cut skill now stops with a note); then:

```bash
git add internal/gaffer internal/api docs changelog.d
git commit -m "Send a stage's skills whole or say why the stage did not start"
```

### Task 3: A skill that cannot be used on a stage says why, by name

Closes: E-9, E-15 (the wording; Task 4 adds the names), part of E-18.

**Files:**
- Modify: `internal/api/skill_buddy.go:164-176` (`buddyLoad`), `:205-214` (`buddyFlagUnloadable`), `:258` (its call), `:413-415` (the 409)
- Modify: `internal/api/skill_preferences.go:42-48`, `internal/api/gaffer_templates.go:52-54` (`templateSkills`)
- Modify: `mcp/src/server.ts:186` (`choose_stage_skill` description; then `cd mcp && npm run export-tools` rewrites `internal/api/mcp_tools.json`, entry from line 1880), `docs/mcp.md:261`
- Test: `internal/api/skill_buddy_stage_test.go`, `internal/api/gaffer_pathways_test.go`, `internal/api/skill_preferences_test.go`

**Interfaces:**
- Consumes: `buddyPlace` (Task 1); `why` and `gaffer.GuidanceFits` (Task 2).
- Produces: `func (s *server) buddyFlagUnloadable(uid int64, skills []skillbuddy.Skill, at buddyPlace)`; the sentences below.

- [ ] **Step 1: Write the failing tests**

```go
func TestAStageSkillThatDoesNotFitSaysSo(t *testing.T) {
	st, srv, owner, project, _ := pathwayStart(t)
	a := stageLibrarySkill(t, st, "long-a", strings.Repeat("a", 3500))
	b := stageLibrarySkill(t, st, "long-b", strings.Repeat("b", 3500))
	// pin a then b on review; start an outcome as Task 1's first test does: the review stage holds a only.
	// recommendations for it: the row for b has cannotLoad "Does not fit on this stage beside its instructions and other skills."
	// choose b: 409 "long-b does not fit: a stage's skills hold 6,000 bytes of guidance together. Remove a skill, or choose a shorter one."
}

func TestAFullStageSaysItHasTwoSkills(t *testing.T) {
	// a stage holding builtin:review and one small library skill; choose a third:
	// 409 "This stage already has two skills. Remove one, then choose <Name>."
}

func TestPathwayProblemsUseAPersonsWords(t *testing.T) {
	// save a pathway whose code stage uses a library skill (POST /api/v2/gaffer/pathways), then archive the skill with
	// st.SetLibraryStatusFor(1, itemID, store.SkillArchived, item.Version). GET the pathway:
	// no problem contains "private skill unavailable"; one ends "This skill needs an Active saved copy in your library first."
	// buddyLoad of "builtin:no-such" refuses with "That built-in skill is switched off or no longer exists."
}

func TestAPinRefusalGivesTheLoadsOwnReason(t *testing.T) {
	// PUT /api/v2/profile/skill-preferences pinning an Archived library skill:
	// 422 "This skill needs an Active saved copy in your library first."
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run 'TestAStageSkillThatDoesNotFitSaysSo|TestAFullStageSaysItHasTwoSkills|TestPathwayProblemsUseAPersonsWords|TestAPinRefusalGivesTheLoadsOwnReason' -count=1`
Expected: FAIL: `cannotLoad` is empty; the 409 reads "The stage changed, or its guidance exceeds two skills / 6,000 bytes. Refresh and choose again."; the pin answers "A pinned skill must be an Active skill in your library."

- [ ] **Step 3: Implement**

1. `buddyApply` sets `why` for each refusal it can name, checked in this order (two skills, 6,000 bytes, then Task 2's fit): two skills already, `This stage already has two skills. Remove one, then choose <Name>.`; over 6,000 bytes, `<Name> does not fit: a stage's skills hold 6,000 bytes of guidance together. Remove a skill, or choose a shorter one.` With no `why`, the 409 is `The stage changed while you were choosing. Refresh and choose again.`
2. `buddyFlagUnloadable`, for a Factory scope and a row the stage does not hold: `This stage already has two skills. Remove one to use this.` when `len(at.held) >= gaffer.MaxStageSkills`; `Does not fit on this stage beside its instructions and other skills.` when the skill loads and fails `GuidanceFits` with the held skills. Its load refusals are unchanged.
3. `buddyLoad`: a `builtin:` id that is not an enabled built-in answers `That built-in skill is switched off or no longer exists.`; a `community:` id keeps its sentence.
4. `templateSkills(uid)`: on an error, return `errors.New(problem)` with `buddyLoadProblem`'s sentence, so a pathway or template problem never carries a storage error.
5. `skill_preferences.go`: when the load error is a `skillCannotLoad`, answer 422 with its own sentence; keep the present sentence for a skill that is not personal.
6. The tool description and `docs/mcp.md` name the three refusals. Update the test that quotes the old sentence (`internal/api/gaffer_factory_mcp_stage_skill_test.go`).

Not built: a list of skipped pins in the create answer. The stage's panel and `reet_recommend_skills` say why on the row.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/STAGE-SKILL-REASONS-1.md`, changelog fragment `changelog.d/stage-skill-reasons.md`, then:

```bash
git add internal/api docs changelog.d
git commit -m "Say why a skill cannot be used on a stage"
```

### Task 4: A pin for the verify stage reaches it, and a skill is checked when a pathway or crew is saved

Closes: E-6, E-8, the rest of E-15, part of E-18.

**Files:**
- Modify: `internal/api/skill_buddy_factory.go:8-29`
- Modify: `internal/api/gaffer_settings.go:63-84` (crew save), `internal/api/gaffer_pathways.go:82-117` (pathway create and edit)
- Modify: `internal/store/store_gaffer_pathways.go:20-27`, `internal/gaffer/pathways.go:188-193`, `web/src/lib/factory/pathways.ts:126`, `web/src/lib/api.ts` (the pathway stage type)
- Modify: `docs/skill-buddy.md` (new table after line 35), `docs/factory.md:367-369`
- Test: `internal/api/skill_preferences_test.go`, `internal/api/gaffer_pathways_test.go`, `internal/api/gaffer_templates_test.go`, `web/src/lib/factory/pathways.test.mjs`

**Interfaces:**
- Consumes: `templateSkills(uid)` with a person's sentences (Task 3).
- Produces: `GafferPathwayStage.SkillNames map[string]string` with JSON `skillNames` (new): each skill's name when the pathway was last saved, set by the server; the order below, written into the docs.

The one order, for a stage with no skills of its own: (1) what the plan, pathway or template gave the stage; (2) for a verify stage, the crew's verify skills; (3) pins, then tag matches. A template starts exactly what it saved, and a stage added later starts empty with its pin offered in the panel: both are stated in the docs table, not changed.

- [ ] **Step 1: Write the failing tests**

```go
func TestAVerifyPinReachesTheVerifyStage(t *testing.T) {
	st, srv, owner, project, _ := pathwayStart(t)
	id := stageLibrarySkill(t, st, "verify-evidence", "Give evidence for every criterion.")
	// pin id on verify; POST /api/v2/gaffer/outcomes with "criteria":["It exports."] and stages code, pr, merge.
	// want: the verify stage (index 2) holds id only, and stageSkillShown is true for it.
	// PUT /api/v2/gaffer/crew {"verifySkills":[crewID]} and start again: the verify stage holds crewID only.
}

func TestASkillIsCheckedWhenAPathwayOrCrewIsSaved(t *testing.T) {
	// POST /api/v2/gaffer/pathways with a code stage naming "library:0123456789abcdef":
	// 422 "The code stage's skill cannot be used: That skill is no longer in your library. Remove it from the stage."
	// PUT /api/v2/gaffer/crew {"verifySkills":["builtin:no-such"]}:
	// 422 "A verify skill cannot be used: That built-in skill is switched off or no longer exists."
	// a saved pathway answers "skillNames": {"<id>": "<name>"}; after the skill is archived its problem names it by that name.
}

func TestATemplateStartsOnlyTheSkillsItSaved(t *testing.T) {
	// a template with a review stage and no skills, and a pin on review: the launched review stage holds 0 skills.
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run 'TestAVerifyPinReachesTheVerifyStage|TestASkillIsCheckedWhenAPathwayOrCrewIsSaved' -count=1`
Expected: FAIL with "verify stage holds 0 skills", and 201 where 422 is wanted. The template test passes already: it pins the documented behaviour.

- [ ] **Step 3: Implement**

1. `resolveStageSkills`: call `gaffer.WithVerifyStage` for every session, before anything else, not only when the crew has verify skills. The rest of the function keeps its order.
2. Crew save: load each verify skill with `templateSkills(uid)`; refuse with `A verify skill cannot be used: <its sentence>`.
3. Pathway create and edit: load each stage's skills the same way; refuse with `The <label> stage's skill cannot be used: <its sentence> Remove it from the stage.`; set `SkillNames` from what loaded, replacing anything the client sent.
4. `pathwayStages` and `pathways.ts:126` print `SkillNames[id]` where it is set, the id otherwise.
5. Docs: a table of the five holders (stage choice, pathway, template, pin or tag, crew verify skills) with when the text is fixed and what a missing skill does. The new handoff entry says `SKILL-MCP-1`'s claim about a verify pin is true from this change.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api ./internal/gaffer ./internal/store -count=1` and `cd web && npm test`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/STAGE-SKILL-ORDER-1.md`, changelog fragment `changelog.d/verify-pins.md`, then:

```bash
git add internal web/src/lib docs changelog.d
git commit -m "Give a verify pin its stage and check skills when a pathway or crew is saved"
```

### Task 5: The stage in hand can change its skills, a running worker can be sent one, and a part can be named over MCP

Closes: E-4 (first half), E-10, E-13 (parts).

**Files:**
- Modify: `internal/api/skill_buddy.go:14-23` (`buddyContext`), `:85`, `:270-325`, `:385-391`
- Modify: `internal/store/store_skill_buddy.go:138-141` and a new function beside it
- Modify: `internal/api/gaffer_factory_mcp.go:1140-1166`, `mcp/src/server.ts:186` (description and the new `part` argument; then `cd mcp && npm run export-tools` rewrites `internal/api/mcp_tools.json`, entry from line 1880), `docs/mcp.md:261`, `docs/skill-buddy.md:33-35`
- Modify: `web/src/lib/skillBuddy.ts:4-17`, `web/src/lib/SkillBuddy.svelte:11,48,83-90`
- Test: `internal/api/skill_buddy_stage_test.go`, `internal/api/gaffer_factory_mcp_stage_skill_test.go`, `web/tests/skill-buddy.e2e.mjs`

**Interfaces:**
- Consumes: `buddyPlace`, the stage-is-truth panel (Task 1); `why` (Tasks 2 and 3).
- Produces:
  - `buddyPlace.nextStart, live bool` (new) and the same two fields in the recommendations answer. `nextStart`: the stage is the one in hand and not pending. `live`: it is also `running` and the pipeline has a session.
  - Editable rule: `o.ArchivedAt == 0 && p.ArchivedAt == 0 && st.State != "done" && in.Stage >= p.Stage`.
  - Action `"sent"` on `POST /api/v2/skill-buddy/choose`, with `requestId` (32 hex) in the body.
  - Receipt state `sent` and `func (s *Store) SkillBuddySentFor(uid int64, scope, skill, session string) error` (new).
  - `reet_choose_stage_skill` argument `part` (string, optional).

- [ ] **Step 1: Write the failing tests**

```go
func TestTheStageInHandTakesASkillForItsNextStart(t *testing.T) {
	// fixture as skill_buddy_test.go:209, pipeline at stage 0 with Stages[0].State "pending": choose builtin:review for stage 0: 200.
	// Stages[0].State "running": 200, and recommendations answer "nextStart": true.
	// Stages[0].State "done": 409 "This stage is done, so its skills cannot be changed."
	// pipeline ArchivedAt set: 409 "This pipeline is archived. Bring it back before changing its skills."
}

func TestASkillSentToTheRunningSessionIsKeptOnTheStage(t *testing.T) {
	// a running stage in hand with a live session, built with steerOutcome (gaffer_workorder_steer_test.go:15); action "sent":
	// the worker message's text is skillbuddy.Prompt(sk); the stage holds the skill; the receipt's state is "sent" with the
	// session's id; an event "gaffer-pipeline-agent-told" carries "skill": the id.
}

func TestChooseStageSkillByPart(t *testing.T) { // Review Focus 5
	// stagePipeline with a code stage split into parts "api" and "web" (helpers in gaffer_factory_mcp_stage_skill_test.go).
	// without part: "More than one stage of that pipeline is called “code”. Pass part, one of: api, web. Nothing was changed."
	// with part "web": the web part holds the skill, the api part holds none.
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run 'TestTheStageInHandTakesASkillForItsNextStart|TestASkillSentToTheRunningSessionIsKeptOnTheStage|TestChooseStageSkillByPart' -count=1`
Expected: FAIL with 409 "This stage has already started. Open its session to add guidance.", 400 "Choose or dismiss a skill.", and the present parts sentence.

- [ ] **Step 3: Implement**

1. `buddyScope:85` takes the editable rule above. `buddyApply`: `in.Stage <= p.Stage` becomes `in.Stage < p.Stage`, `st.State != "pending"` becomes `st.State == "done"`. The not-editable 409 for a Factory stage is one of the two sentences in the first test.
2. Action `sent`, accepted only when the place is `live`: apply the choice as `selected` does (same limits and `why`), then `s.gafferProviders.TellPipelineAgentAsSeen(ctx, uid, outcome, key, in.RequestID, skillbuddy.Prompt(sk), &gaffer.StageSeen{…})` for the stage chosen, then `SkillBuddySentFor`, then the event the tell route writes (`gaffer_outcomes.go:487`) with `"skill"` added. If the tell fails, answer its status with `<Name> is kept for this stage's next start, but could not be sent to the running session: <reason>`.
3. `sent` is treated like `prepared` where code lists states: the `IN` list of `SkillBuddyPreparedFor`, the inspect list (`skill_buddy.go:288`), Task 1's panel rule, `selected()` in `SkillBuddy.svelte:11`, `buddyTotals` and `receiptName` (`Sent to the running session`).
4. Web: after a choice with `answer.nextStart`, the note is `Selected. Used when this stage starts again; a session that is already running keeps what it started with.` When `answer.live`, the preview has a second button `Send to the running session`; its note is `Sent to the running session, and kept for this stage if it starts again.`
5. `mcpChooseStageSkill:1140-1151`: with more than one stage of that name, match `st.Part == str("part")`; without a match answer the sentence in the third test. The tool's description says the stage in hand takes the change for its next start, as `reet_set_pipeline_stage` says.
6. Update what asserts the old rule: `TestSkillBuddyFutureStagePinsReviewedGuidanceAndRefusesRunningStage` (`internal/api/skill_buddy_test.go:209`), the cases in `gaffer_factory_mcp_stage_skill_test.go`, and the hint `This stage has already started.` in `SkillBuddy.svelte:89`, which becomes `This stage is done.`

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api ./internal/store -count=1`, then `web/tests/skill-buddy.e2e.mjs` with a case for each of the two notes.
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/STAGE-IN-HAND-SKILLS-1.md`, changelog fragment `changelog.d/stage-in-hand-skills.md`, then:

```bash
git add internal web/src/lib web/tests docs changelog.d
git commit -m "Let the stage in hand change its skills and send one to a running worker"
```

### Task 6: The plan step lists the skills each stage will carry before you approve

Closes: E-4 (second half), E-13 (what `reet_check_work_order` already tells a connected agent).

**Files:**
- Modify: `internal/api/gaffer_outcomes.go:31` (route), `:116-160` (share the steps of `gafferOutcomeCreate`)
- Create: `web/src/lib/factory/PlanSkills.svelte` (new)
- Modify: `web/src/lib/api.ts` (beside `createGafferOutcome`, line 429), `web/src/lib/GafferOutcome.svelte:856-870,1108`
- Test: `internal/api/gaffer_outcomes_test.go`, `web/tests/gaffer-factory.e2e.mjs`

**Interfaces:**
- Consumes: Task 4's order (the list shows its result).
- Produces: `POST /api/v2/gaffer/outcomes/check` (new), same body as the create route without `requestId`, saving nothing: `{"pipelines":[{"title":"…","stages":[{"stage":"review","skills":[{"id":"…","name":"…"}]}]}]}`, or the create route's own refusal. `checkGafferOutcome(input: GafferOutcomeInput, signal?: AbortSignal)` (new) in `api.ts`. `planBody()` (new) in `GafferOutcome.svelte`.

- [ ] **Step 1: Write the failing test**

```go
func TestThePlanCheckListsEachStagesSkills(t *testing.T) {
	st, srv, owner, project, _ := pathwayStart(t)
	id := stageLibrarySkill(t, st, "pinned-review", "Check the tenant boundary.")
	// pin id on review; POST /api/v2/gaffer/outcomes/check with the body Task 1's first test sends.
	// want 200; pipelines[0].stages[1] is {"stage":"review","skills":[{"id":id,"name":"pinned-review"}]}; stages[0].skills is empty.
	// want GET /api/v2/gaffer/outcomes to list no outcome.
}
```

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./internal/api -run TestThePlanCheckListsEachStagesSkills -count=1`
Expected: FAIL with 404 or 405 for the new route

- [ ] **Step 3: Implement `gafferOutcomeCheck` (new) and `PlanSkills.svelte`**

The handler runs the create handler's steps up to `CreateOutcome` (decode, YOLO and trust gates, `usePathway` at `:146`, `resolveStageSkills` at `:150`), then `s.gafferProviders.DryRunOutcome(uid, in)` and maps each stage to its `Label()` and the id and name of its `SkillGuidance`. Move the shared steps into one function both handlers call; do not copy them.

Web: move the body `approve()` builds (`:862-866`) into `planBody()`. `PlanSkills` takes that body, calls `checkGafferOutcome` 650 ms after it last changed (the delay `SkillBuddy.svelte:18` uses), and renders above the approve button (`:1108`): the heading `Skills each stage will carry`, then one line per stage that has any, `<pipeline title> · <stage>: <names>`. No stage has one: `No stage carries a skill.` Below: `These come from the pathway, your pins and your crew's verify skills. Change a stage's skills on its pipeline once the work has started.` While reading: `Reading the skills each stage will carry…`. A refusal shows nothing: the approve button's own blocker says it.

Not built: choosing a stage's skills in the plan step. See Not planned.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -count=1`, `cd web && npm run check`, then `web/tests/gaffer-factory.e2e.mjs` with a case for a pinned skill and the empty line; 390 px and desktop, light and dark.
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/PLAN-SKILLS-1.md`, changelog fragment `changelog.d/plan-step-skills.md`, then:

```bash
git add internal/api web/src/lib web/tests docs changelog.d
git commit -m "List the skills each stage will carry before approval"
```

### Task 7: A template can move its skills to their current version

Closes: E-7.

**Files:**
- Modify: `internal/gaffer/templates.go:87-95` (`TemplateSkillGap`), `:474-475` (`templateSkills`)
- Modify: `web/src/lib/api.ts:464`, `web/src/lib/factory/templates.ts`, `web/src/lib/factory/Templates.svelte:60-71,125`, `web/src/lib/GafferOutcome.svelte:1009`, `docs/factory.md:683-738`
- Test: `internal/gaffer/templates_test.go`, `web/src/lib/factory/templates.test.mjs`, `web/tests/factory-templates.e2e.mjs`

**Interfaces:**
- Consumes: none.
- Produces: `TemplateSkillGap.Current string` with JSON `current` (new): the skill's revision now, set when `Status` is `changed`. `withCurrentSkills(content: TemplateContent, gaps: TemplateSkillGap[]): TemplateContent` (new) in `templates.ts`.

- [ ] **Step 1: Write the failing tests**

```go
func TestAChangedTemplateSkillNamesItsCurrentRevision(t *testing.T) {
	// the fixture templates_test.go:238 uses for a "changed" gap (a loader that answers another revision than the one saved):
	// want SkillGaps[0].Status "changed" and SkillGaps[0].Current equal to the loader's revision; an "unavailable" gap has Current "".
}
```

```js
// templates.test.mjs: withCurrentSkills replaces revision "1" with "2" for the gap's pipeline, stage and id only,
// leaves an unavailable gap's skill as it is, and returns a new object (the input is not changed).
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/gaffer -run TestAChangedTemplateSkillNamesItsCurrentRevision -count=1` and `cd web && npm test`
Expected: FAIL to build ("unknown field Current"); the web test fails on the missing export

- [ ] **Step 3: Implement**

`templateSkills` sets `Current: sk.Revision` on a `changed` gap. On the template page (`Templates.svelte`), when `current.skillGaps` has a changed gap, show the button `Use the current version of these skills`: it calls `editGafferTemplate` with `withCurrentSkills(one.content, one.skillGaps)`, the request id pattern `saveEdit` uses (`:63-70`), then says `Saved as version <n>. It now uses the current version of <names>.` In the start dialog (`GafferOutcome.svelte:1009`), add after the consent line, when a gap is `changed`: `To keep a changed skill, open the template and choose Use the current version of these skills.`

Not built: a check at save that a reference loads at its revision. A wrong revision shows as a changed gap on the next read.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/gaffer ./internal/api -count=1`, `cd web && npm run check`, then `web/tests/factory-templates.e2e.mjs` with a case for the button.
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/TEMPLATE-SKILL-CURRENT-1.md`, changelog fragment `changelog.d/template-current-skills.md`, then:

```bash
git add internal/gaffer web/src/lib web/tests docs changelog.d
git commit -m "Let a template move its skills to their current version"
```

### Task 8: A held skill that is no longer available is marked, and two small untruths go

Closes: E-12, E-14, E-16.

**Files:**
- Modify: `internal/api/skill_buddy.go:216-268`, `web/src/lib/SkillBuddy.svelte:74`, `docs/skill-buddy.md:31,111`
- Modify: `internal/api/gaffer_tools.go:47-49`, `web/src/lib/AdminSystemSkills.svelte:46`
- Test: `internal/api/skill_buddy_stage_test.go`, `internal/api/gaffer_tools_test.go`

**Interfaces:**
- Consumes: Task 1's panel rule (held rows).
- Produces: `cannotLoad` on a held row; `gafferToolOffered` leaves out the tools in `mcpCrewChanges`.

- [ ] **Step 1: Write the failing tests**

```go
func TestAHeldSkillThatIsSwitchedOffIsMarked(t *testing.T) {
	// fixture as skill_buddy_test.go:229-240 (a selected built-in, then disabled through buddySystemConfig): the held row has
	// cannotLoad "Switched off since it was chosen. The stage still holds its copy; remove it if it should not be sent."
	// a held library skill, then archived: "No longer Active in your library. The stage still holds its copy; remove it if it should not be sent."
}

func TestGafferIsNotOfferedToolsItIsAlwaysRefused(t *testing.T) {
	// f.srv.s.gafferToolViews(f.uid) lists neither reet_set_pipeline_stage nor reet_choose_stage_skill.
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run 'TestAHeldSkillThatIsSwitchedOffIsMarked|TestGafferIsNotOfferedToolsItIsAlwaysRefused' -count=1`
Expected: FAIL: `cannotLoad` is empty; both tools are listed

- [ ] **Step 3: Implement**

1. `buddyRecommendations`: for each held row, `buddyLoad`; on an error set `CannotLoad` to the first sentence for a `builtin:` id, the second otherwise. `SkillBuddy.svelte:74` shows `cannotLoad` on a chosen row too. The stage still sends its copy: `docs/skill-buddy.md:31` says so, and that **Remove** takes it off.
2. `gafferToolOffered` adds `&& mcpCrewChanges[name] == ""`.
3. `AdminSystemSkills.svelte:46`: the label `Factory stage` becomes `Suggest for stage`. `docs/skill-buddy.md:111`: "choose its Factory stages" becomes "choose the Factory stages it is suggested for; it can still be chosen for any stage".

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api -count=1` and `cd web && npm run check`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/STAGE-SKILL-TRUTHS-1.md`, changelog fragment `changelog.d/stage-skill-marks.md`, then:

```bash
git add internal/api web/src/lib docs changelog.d
git commit -m "Mark a held skill that is no longer available"
```

### Task 9: A large or multi-file skill is used on a stage through the machine's installed copy

Closes: E-3. **Depends on decision D4.** If the answer is the other one, this task is dropped: the limits in `internal/gaffer/pathways.go:24-26` and `buddyLoad`'s 12,000 bytes are raised instead, supporting files stay behind, and the docs say so.

**Files:**
- Modify: `internal/skillbuddy/recommend.go:12-35` (two fields), `:197-203` (`Prompt`)
- Modify: `internal/api/skill_buddy.go:192-199` (`buddyLoad`), `:341` (`buddyApply`'s load), `internal/api/skill_buddy_factory.go:65-80`, `internal/api/gaffer_templates.go:52-54`, `internal/api/skill_preferences.go:42-48`
- Create: `internal/api/skill_buddy_reach.go` (new)
- Modify: `internal/gaffer/outcome_runs.go:26` (`OutcomeLaunch`), `:1731-1732`; `internal/api/gaffer_outcomes.go:807-812`
- Modify: `web/src/lib/skillBuddy.ts:3`, `web/src/lib/SkillBuddy.svelte:83-90`, `docs/skill-buddy.md:24-35`, `docs/factory.md:739-782`
- Test: `internal/skillbuddy/recommend_test.go`, `internal/api/skill_buddy_reach_test.go` (new), `internal/api/gaffer_outcomes_test.go`

**Interfaces:**
- Consumes: `buddyFlagUnloadable(uid, skills, at)` (Task 3); `why` (Task 2). From plan A (decision D3) nothing is needed in code: where reet creates an agent's skills folder the check passes more often. `workerSkillRoot` below must agree with the Reads column of plan A Task 4's table; if plan A's `store.SkillFoldersReadBy(tool string) []string` has landed, derive the root from it and keep no second list. From plan B (L-2) nothing: the match below is by name on the machine.
- Produces:
  - `skillbuddy.Skill.Mode string` (JSON `mode`: empty for pasted guidance as today, `installed`) and `Skill.Files int` (JSON `files`) (both new). Plan D's D-7 task reads `files` and `mode` from `buddyLoad`'s answer and adds no reader of its own.
  - `skillbuddy.Prompt` for `Mode == "installed"`: `Skill guidance — <name> (<source>, revision <rev>): use the <name> skill, which is installed on this machine. Read its SKILL.md and the files beside it before you start.` then the closing line every skill has.
  - `func (s *server) stageSkill(uid int64, id string) (skillbuddy.Skill, error)` (new): `buddyLoad`, then `Mode = "installed"` and no `Instructions` when the bundle has more than one file or `len(skillbuddy.Prompt(sk)) > gaffer.MaxStageGuidanceBytes`.
  - `func workerSkillRoot(tool string) string` (new): `claude` gives `claude`, `codex` and `cline` give `agents`, `opencode` gives `opencode`, anything else gives `""`. These are the inventory's agent names (`internal/scan/scan.go:42-48`).
  - `func (s *server) stageSkillReach(uid int64, agentID, tool, name string) string` (new): empty when that agent on that machine reads an installed skill of that name, else the sentence to show.
  - `OutcomeLaunch.InstalledSkills []string` (new): the names of the stage's skills held by reference.

- [ ] **Step 1: Write the failing tests**

```go
func TestALargeSkillIsHeldByReference(t *testing.T) {
	// stageLibrarySkill with a 13,000-byte body: f.srv.s.stageSkill answers Mode "installed", Instructions "", Files 1.
	// a 100-byte SKILL.md saved with a second file "notes.md": Mode "installed", Files 2. A 100-byte one alone: Mode "".
	// skillbuddy.Prompt of the first is under 400 bytes and contains "use the <name> skill, which is installed on this machine".
}

func TestStageSkillReach(t *testing.T) { // Review Focus 4
	// a machine whose inventory holds the skill under agent "claude" only (importSkill(host, "claude", name) from skillsEndpointFixture, terminal_skills_test.go:141):
	// stageSkillReach(uid, agent, "claude", name) == ""
	// stageSkillReach(uid, agent, "opencode", name) == "<name> is not installed for OpenCode on <host> yet. Open Skills to see that machine's progress, then try again."
	// stageSkillReach(uid, agent, "antigravity", name) == "<name> is too large to paste into a prompt, and reet does not yet check where Google Antigravity reads installed skills. Choose a stage run by Claude Code, Codex, Cline or OpenCode, or a shorter skill."
	// StartOutcomeSession with InstalledSkills [name] and Tool "opencode": the error is the second sentence, and nothing is sent to the machine (f.sent() is empty).
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api -run 'TestALargeSkillIsHeldByReference|TestStageSkillReach' -count=1`
Expected: FAIL to build ("undefined: stageSkill", "undefined: stageSkillReach", "unknown field InstalledSkills")

- [ ] **Step 3: Implement**

1. `buddyLoad` sets `Files: len(rev.Files)`. For a SKILL.md over 12,000 bytes it still returns its refusal, and beside it the skill with `Mode: "installed"`, so every caller that checks the error first behaves as today. `stageSkill` takes that skill and drops the error.
2. The stage paths call `stageSkill` in place of `buddyLoad`: `addStageSkill`, `buddyApply` when `in.OutcomeID != ""`, the `templateSkills(uid)` loader, and the pin check in `skill_preferences.go` (so a large skill can be pinned). Sessions, `reet_load_skill` and the pathway shelf keep `buddyLoad`.
3. `stageSkillReach`: the machine's host as `sessionMachine` finds it (`internal/api/terminal_skills.go:304-320`), `s.st.InstalledSkillsFor(uid, host)` through `activeOnly`, then a skill whose name matches without regard to case with an environment on that host whose `Agent` is `workerSkillRoot(tool)` and whose `Project` is empty. Agent names in sentences come from `terminalproto.ToolName`. A machine that is not the account's: `<name> needs its installed copy, and this outcome's machine is not one of your machines.`
4. Attach: `buddyApply` refuses a `Mode == "installed"` skill whose reach sentence is not empty, with that sentence as `why` (it has the stored stage's `Tool` and the outcome's `AgentID`). `buddyFlagUnloadable` puts the same sentence on the row. A pin is attached at approval without this check, because the stage's agent is chosen later; the launch check covers it.
5. Launch: `runOutcomeSession` sets `launch.InstalledSkills`; `StartOutcomeSession` calls `stageSkillReach` for each with `in.Tool` before `CreateSession` and returns the sentence as its error, which the caller already writes as "Not started: …" or "The <stage> stage was not started: …". Try again works once Skills has installed the copy.
6. Web: the preview of a `mode: 'installed'` skill shows, in place of the text, `This skill is used through its installed copy on the stage's machine: it is too large to paste, or it has files beside its SKILL.md.` and the same **Use for this stage** button.

Not built: Antigravity (it reads the shared folder only from version 1.5.16 and reet accepts 1.5.0; needs a version check first); comparing the installed copy's digest with the library's revision (Skills already shows a machine that is behind); a new connector report.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/skillbuddy ./internal/api ./internal/gaffer -count=1` and `cd web && npm run check`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/STAGE-SKILL-INSTALLED-1.md`, changelog fragment `changelog.d/installed-stage-skills.md`, then:

```bash
git add internal web/src/lib docs changelog.d
git commit -m "Use a large skill on a stage through its installed copy"
```

### Task 10: The docs say a session reet starts has no reet tools

Closes: E-11 (now). **Depends on decision D5.** If the answer is the other one, this task is one sentence shorter and Task 11 is done straight after it, not left optional.

**Files:**
- Modify: `docs/factory.md:803-804`, `docs/mcp.md:53-56`, `docs/skill-buddy.md:68-95`
- Test: none (docs only); the `notes` check still needs the handoff entry

**Interfaces:**
- Consumes: none.
- Produces: the paragraph below, the same words in all three places.

- [ ] **Step 1: Write the paragraph**

`A session reet starts for a Factory stage, or as a chat, is given no reet tools: reet passes it no MCP server. A worker cannot look up or load a skill by itself. It gets the skills its stage holds, in its opening prompt, and the skills installed on its machine for its agent. An agent you connect yourself under Account → MCP access is separate and has the tools that connection allows.`

- [ ] **Step 2: Check it against the code**

Run: `grep -n '"mcpServers"' internal/acpagent/spec.go`
Expected: one line, `"mcpServers": []any{}` (line 196). If Task 11 has landed, write its two tools into the paragraph instead.

- [ ] **Step 3: Place it**

In `docs/factory.md` after the MCP paragraph at lines 803-804; in `docs/mcp.md` after the connection table that ends at line 56; in `docs/skill-buddy.md` at the end of the lookup section (lines 68-95).

- [ ] **Step 4: Build the docs check the repository has**

Run: `go build ./... && go vet ./...`
Expected: clean (nothing but docs changed)

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/WORKER-MCP-DOCS-1.md`; no changelog fragment (nothing a running reet does changes); then:

```bash
git add docs
git commit -m "Say that a session reet starts has no reet tools"
```

### Task 11 (optional, last): A stage's worker can look up and load a skill through two read-only tools

Closes: E-11 (later). **Depends on decision D5.** Under the default this waits for the person's word after Tasks 1 to 10; under the other answer it follows Task 10 at once.

**Files:**
- Modify: `internal/terminalproto/protocol.go:667` (`Create`), `internal/api/private_control.go:17-24` and the worktree test that lists the features
- Modify: `internal/acpagent/spec.go:195-197` (`sessionRequest`), `internal/acpagent/session.go:338` (read the `initialize` answer)
- Modify: `internal/api/gaffer_outcomes.go:807-866`, `internal/api/mcp_server.go:87-92`, `internal/store/store_mcp.go:83`
- Modify: `docs/mcp.md`, `docs/factory.md`, `docs/skill-buddy.md` (the paragraph of Task 10)
- Test: `internal/acpagent/spec_test.go`, `internal/api/mcp_session_test.go` (new)

**Interfaces:**
- Consumes: Task 10's paragraph.
- Produces: terminal feature `session-mcp` (new); `terminalproto.Create.MCP *SessionMCP` with `URL, Token string` (new); MCP connection kind `session` (new), read scope, limited to `reet_recommend_skills` and `reet_load_skill`, ending when its session ends or after 24 hours.

- [ ] **Step 1: Write the failing tests**

```go
func TestASessionConnectionSeesTwoTools(t *testing.T) {
	// a connection of kind "session": tools/list answers exactly reet_recommend_skills and reet_load_skill;
	// tools/call reet_list_skills is refused; after its session ends the token answers 401.
}

func TestSessionRequestPassesTheEntryOnlyWhenAsked(t *testing.T) {
	// sessionRequest with no entry: "mcpServers" is an empty list, as today.
	// with an entry and an agent that answered mcpCapabilities.http true: one entry of type "http", name "reet", the URL and an
	// Authorization header. The same entry with an agent that did not: an empty list.
}
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./internal/api ./internal/acpagent -run 'TestASessionConnectionSeesTwoTools|TestSessionRequestPassesTheEntryOnlyWhenAsked' -count=1`
Expected: FAIL to build (the new kind and field do not exist)

- [ ] **Step 3: Implement**

`StartOutcomeSession` mints a `session` connection with `CreateMCPConnection` (a new `kind` argument) only for a machine that negotiated `session-mcp`, puts its URL (`s.publicOrigin()`, `internal/api/api.go:189`, + `/mcp`) and token in `Create.MCP`, and revokes it with `RevokeMCPConnection` when the session ends. The feature is stripped for older peers by its name in `agreedControlFeatures`. The tool loop in `mcp_server.go` lists and runs only the two tools for that kind. The connector passes the entry in `sessionRequest` only when the agent's `initialize` answer has `agentCapabilities.mcpCapabilities.http` true. The token is never logged and never written to the session's stored launch.

- [ ] **Step 4: Run the tests and see them pass**

Run: `go test ./internal/api ./internal/acpagent ./internal/terminalproto ./internal/store -count=1`
Expected: PASS

- [ ] **Step 5: Notes and commit**

Handoff `docs/handoffs/log/WORKER-SKILL-TOOLS-1.md`, changelog fragment `changelog.d/worker-skill-tools.md`, then:

```bash
git add internal docs changelog.d
git commit -m "Give a stage's worker two read-only skill tools"
```

## Not planned

- E-13, the rest: MCP tools for templates, pins, the crew and pathway edits, and export or sharing of pathways and templates. New surface, not a defect; for the person to ask for.
- E-8, the rest: applying pins, tags and the crew's verify skills to a template start and to a stage added later. Kept as stated exceptions (Task 4's table): a template is a saved plan, and an added stage's panel offers the pin in one step.
- E-4, the rest: choosing a stage's skills in the plan step. Task 6 shows them; an editor needs a client-set skills list on the create route, which is a feature.
- E-12, the rest: taking a switched-off skill out of stages that already hold it. The stage's record is what the person approved; Task 8 marks it and Remove takes it off.
- E-16, enforcement: refusing a system skill on a stage it is not set for. The setting is advice; Task 8 says so.
- E-17, retention: receipts are still purged after 90 days. After Task 1 the stage, not the receipt, decides what the panel shows.
- E-18 has no task of its own: its six missing tests are the failing tests of Tasks 1 to 4.

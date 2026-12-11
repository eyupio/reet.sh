# Factory outcomes controlled by your own agent: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An MCP connection the person allowed can start a Factory outcome as its controller, taking Gaffer's seat: no Gaffer model calls, the agent steers every stage with the existing tools, and reet shows who controls it.

**Architecture:** The outcome (a JSON record in `store.GafferOutcome`) gains the controlling connection's id. `reviewGoal` in `internal/gaffer/goals.go` stops at the one point where it would start a Gaffer turn, and for every `needs_user` it would record, and instead marks the pipeline as waiting on the controller and posts a `gaffer-goal-controller` event. After 30 quiet minutes the goal goes to `needs_user` as today. The Factory MCP handler touches the controller's last-seen time and clears the wait when it acts. "Take control" reuses `POST /api/v2/gaffer/outcomes/{id}/automation`.

**Tech Stack:** Go 1.27 (SQLite store), Svelte 5 + TypeScript web client, embedded hosted skills.

**Spec:** `docs/superpowers/specs/2026-12-11-factory-agent-controller-design.md`

## Global Constraints

- British spelling, plain words, no em dashes in UI copy; commit subjects are an imperative sentence with no prefix.
- UI colours only from tokens in `web/src/app.css`; sizes in px; marks ✓ ! ✕ · …; 44 px touch targets on coarse pointers; check light, dark, 390 px and desktop. Use the impeccable skill for the UI tasks.
- An agent-controlled outcome starts exactly as an MCP start does now: ordinary approvals, no YOLO, no folder trust, every pipeline stops at Ready to merge, 12 reviews over 24 hours.
- A controlled outcome still needs an enabled default Gaffer provider; it is never called while controlled.
- Merge approval (`ApproveMerges`) and delivery/answer decisions (`FactoryDecisions`) keep their own switches; controlling grants neither.
- Quiet threshold: a constant, 30 minutes.
- Move-on `summary`: up to 600 bytes (`clipBytes(note, 600)` as now).
- Every change adds `docs/handoffs/log/<ID>.md` and a `changelog.d/<name>.md` fragment; never edit `CHANGELOG.md` or `handoff.md`.
- `web/node_modules` must exist (`cd web && npm ci`) before Go tests that transpile the client.

## Review Focus

1. The controlling connection is revoked, paused, expired or made read-only while a stage waits on it: the outcome falls back to "you decide" and the waiting pipeline shows in Waiting for you, not "With your agent" forever. (Task 3 test.)
2. A connection without the switch passes `control: true`: refused, nothing started, the refusal names the switch. (Task 2 test.)
3. Another connection (not the controller) calls `reet_move_pipeline_on` on a controlled outcome: allowed under today's rules, but it does not touch `ControllerSeenAt` and the handover wording is the person's, not the controller's. (Task 4 test.)
4. The controller only reads (watching) for an hour while a stage waits: not flagged quiet, because reads count as acting. (Task 3 test.)
5. Take control while a stage waits on the controller: the wait is cleared and the goal is woken, so Gaffer (or the person) picks it up at once. (Task 5 test.)

---

### Task 1: The "May control Factory outcomes" switch

**Files:**
- Modify: `internal/store/store_mcp.go` (struct field, column in `CREATE` and the added-columns list, both `SELECT`/`Scan` sites at ~135/143 and ~216/220, new setter, new single-connection read)
- Modify: `internal/api/mcp_access.go:300-390` (PATCH input `ControlFactory *bool`, read-only clears it, setter call, event field)
- Modify: `web/src/lib/api.ts` (`MCPConnection.controlFactory: boolean`), `web/src/lib/MCPAccess.svelte:105-205` (fourth checkbox beside the other three, same markup and hint pattern)
- Test: the existing store and API tests that cover `FactoryDecisions` (find with `grep -rn FactoryDecisions internal --include=*_test.go`); add the same cases for the new field next to them.

**Interfaces:**
- Produces: `store.MCPConnection.ControlFactory bool` (json `controlFactory`); `(*Store).SetMCPConnectionControlFactory(userID, id int64, allowed bool) error`; `(*Store).MCPConnectionFor(userID, id int64) (MCPConnection, error)`: any of the user's connections by id, revoked ones included, with `RevokedAt int64` filled (add the field to the struct if absent) so Task 3 can tell revoked from live.

- [ ] **Step 1: Write failing tests**: setting `controlFactory: true` via PATCH reads back true from `MCPConnections`; PATCH to `scope: "read"` turns it off along with the other three; a `session`-kind connection cannot be set (setter returns `ErrNotFound`, as the other setters do).
- [ ] **Step 2: Run** `go test ./internal/store ./internal/api -run 'MCP.*(Control|Decisions)'`. Expected: FAIL (unknown field).
- [ ] **Step 3: Implement** column `control_factory INTEGER NOT NULL DEFAULT 0`, the field, the setter (copy of `SetMCPConnectionFactoryDecisions`), `MCPConnectionFor`, and the API and UI wiring. Checkbox label: **May control Factory outcomes**. Hint: "Lets this agent start Factory outcomes it then runs in Gaffer's place: it decides when each stage is done, sends work back and tells the working agent. Work still runs on your machines with your crew. Merges and delivery decisions keep their own switches. Give it a connection of its own: an agent on your machines that shares this connection could steer its own stage."
- [ ] **Step 4: Run** the same tests plus `cd web && node --test src/lib/theme.test.mjs`. Expected: PASS.
- [ ] **Step 5: Commit** "Add a connection switch for controlling Factory outcomes".

### Task 2: Starting an outcome as its controller

**Files:**
- Modify: `internal/store/store_gaffer_outcomes.go` (`GafferOutcome` near `Automation` ~378; `GafferOutcomeSession` ~209)
- Modify: `internal/gaffer/outcome_runs.go` (`OutcomeInput` ~127: `ControllerID`; copy it onto the saved outcome where `Automation` is copied; refuse `ControllerID != 0 && (Automation || AutoReport || Yolo)`)
- Modify: `internal/api/gaffer_factory_mcp.go` (`mcpStartInput` ~1308: read `control`; tool schema for `reet_start_outcome` and `reet_check_work_order`'s dry run; the `confirm` refusal text at ~737)
- Test: `internal/api/gaffer_factory_mcp_controller_test.go` (new)

**Interfaces:**
- Consumes: `MCPConnection.ControlFactory` (Task 1); `access.Connection` in `mcpStartInput`.
- Produces: `store.GafferOutcome.ControllerID int64` (json `controllerId,omitempty`), `store.GafferOutcome.ControllerSeenAt int64` (`controllerSeenAt,omitempty`); `store.GafferOutcomeSession.ControllerWait int64` (`controllerWait,omitempty`, epoch ms the pipeline began waiting on the controller, 0 = not waiting) and `ControllerNote string` (`controllerNote,omitempty`); `gaffer.OutcomeInput.ControllerID int64` (json `-`); `const gaffer.ControllerQuiet = 30 * time.Minute`.

- [ ] **Step 1: Write failing tests** in the new file, using the harness in `gaffer_factory_mcp_test.go`:
  - `TestStartWithControlNeedsTheSwitch`: `reet_start_outcome` with `control: true` from a write connection without `ControlFactory` errors with a message containing "May control Factory outcomes", and `reet_list_factory` lists no outcome.
  - `TestStartWithControlRecordsTheController`: with the switch on, the start succeeds; the stored outcome has `ControllerID == conn.ID`, `Automation == false`; `reet_get_factory_outcome` answers `decisions_by: "agent"`.
  - `TestStartWithControlRefusesReportsByItself`: `control: true` with `reports_by_itself: true` is refused, nothing started.
- [ ] **Step 2: Run** `go test ./internal/api -run 'StartWithControl'`. Expected: FAIL.
- [ ] **Step 3: Implement.** In `mcpStartInput`, `args["control"] == true` requires `access.Connection.ID != 0 && access.Connection.Scope == "write" && access.Connection.ControlFactory`, else `errors.New("This connection may not control Factory outcomes. The account's owner can allow it under Account → MCP access: May control Factory outcomes. Nothing was started.")`; set `in.ControllerID = access.Connection.ID`. Change the confirm refusal to "Pass confirm=true only when the user has asked for exactly this, or to steer an outcome this connection controls. Nothing was changed." Add `control` (boolean) to the start tool's input schema with description "Start the outcome with this connection as its controller, in Gaffer's place. Needs May control Factory outcomes."
- [ ] **Step 4: Run** the same tests and `go test ./internal/gaffer ./internal/api`. Expected: PASS.
- [ ] **Step 5: Commit** "Start a Factory outcome with an MCP connection as its controller".

### Task 3: Stages wait on the controller instead of Gaffer

**Files:**
- Modify: `internal/gaffer/goals.go` (`reviewGoal` 481-658)
- Create: `internal/gaffer/outcome_controller.go`
- Modify: `internal/gaffer/audit.go` (new action name)
- Modify: `internal/gaffer/outcome_decide.go` (`stageAutomation` returns false when `o.ControllerID != 0`)
- Test: `internal/gaffer/outcome_controller_test.go` (new, using the fakes in `testsupport_test.go` and the patterns in `goal_stuck_test.go`)

**Interfaces:**
- Consumes: Task 1 `MCPConnectionFor`; Task 2 fields.
- Produces, in `outcome_controller.go`:
  - `func (s *Service) controlledStage(uid int64, conversation string) (o store.GafferOutcome, key string, ok bool)`: the outcome and pipeline key whose stage in hand this conversation follows, `ok` only when `o.ControllerID != 0`. Built on `followedStage`.
  - `func (s *Service) controllerLive(uid int64, o store.GafferOutcome) (name string, live bool)`: the connection's name, and `live` false when it is revoked, paused (`!Enabled`), expired (`ExpiresAt != 0 && ExpiresAt <= now`), read-only (`Scope != "write"`) or no longer has `ControlFactory`.
  - `func (s *Service) awaitController(g store.GafferGoal, o store.GafferOutcome, key, name, reason string)`: one `outcomeStep` that sets `ControllerWait` (only if 0) and `ControllerNote = name + " is up: " + reason`, records `s.auditGoal(g, "gaffer-goal-controller", note)` only when `ControllerWait` went from 0, then `ObserveGafferGoal(g, "active", note, now+1min)`. When `now - max(ControllerWait, o.ControllerSeenAt) >= ControllerQuiet`, it instead records `ObserveGafferGoal(g, "needs_user", name+" has not acted for 30 minutes. Take control, or wake your agent with the controller prompt.", now+1min)`.
  - `func (s *Service) dropController(uid int64, id string, why string) error`: clears `ControllerID` and every `ControllerWait`/`ControllerNote`, audits `gaffer-outcome-controller-lost` with `why`, calls `s.wakeGoals()`.

- [ ] **Step 1: Write failing tests:**
  - `TestControlledStageMakesNoGafferTurn`: a controlled outcome's stage with new worker progress and an idle worker: after `reviewGoal`, the fake provider saw zero requests, the pipeline has `ControllerWait > 0`, and one `gaffer-goal-controller` audit row exists; a second `reviewGoal` adds no second row.
  - `TestControlledStageStopGoesToController`: the worker halted (the case that today records "The working model stopped or failed…"): goal stays `active`, pipeline `ControllerNote` contains "stopped or failed".
  - `TestQuietControllerFlagsThePerson`: `ControllerWait` and `ControllerSeenAt` both 31 minutes ago: goal becomes `needs_user` with the quiet note; with `ControllerSeenAt` 1 minute ago it stays `active` (Review Focus 4).
  - `TestLostControllerFallsBackToYou`: connection revoked (then separately: `Enabled=false`, expired, `Scope="read"`): `reviewGoal` clears `ControllerID`, and the stage's next review records `needs_user` as an uncontrolled outcome would (Review Focus 1).
  - `TestControlledOutcomeTakesNoAutoDecision`: `stageAutomation` is false on a controlled outcome even with a stage mode that would say yes.
- [ ] **Step 2: Run** `go test ./internal/gaffer -run 'Controll'`. Expected: FAIL.
- [ ] **Step 3: Implement.** At the top of `reviewGoal` (after the `ActiveTurnID` check) resolve `o, key, controlled := s.controlledStage(...)`; if controlled and `!controllerLive`, call `dropController` and carry on as uncontrolled. Wrap the `observe` closure: when controlled and `state == "needs_user"`, call `awaitController(g, o, key, name, note)` instead. Replace the `s.startTurn(...)` block, when controlled, with `awaitController(g, o, key, name, "the working agent has stopped with new progress.")`. Leave `hold()`, `limit` and every `active` observe untouched.
- [ ] **Step 4: Run** `go test ./internal/gaffer`. Expected: PASS (whole package: the interception must not change uncontrolled behaviour).
- [ ] **Step 5: Commit** "Have a controlled outcome's stages wait on its agent, not Gaffer".

### Task 4: The controller's tools: seen, cleared and a handover summary

**Files:**
- Modify: `internal/api/gaffer_factory_mcp.go` (dispatch ~700-860; `mcpOutcome` ~430-460; `reet_move_pipeline_on` schema and call ~781)
- Modify: `internal/gaffer/outcome_manage.go` (`MovePipelinePartOn` gains `summary`, `movePipelineOn` gains `by == "controller"`)
- Modify: `internal/gaffer/outcome_controller.go` (two helpers below)
- Modify: every caller of `MovePipelinePartOn` (`grep -rn MovePipelinePartOn internal`) and `testsupport_test.go:11`
- Test: `internal/api/gaffer_factory_mcp_controller_test.go`

**Interfaces:**
- Consumes: Task 2 and 3 fields and helpers.
- Produces: `func (s *Service) ControllerSeen(uid int64, id string, connID int64)`, which sets `ControllerSeenAt = now` only when `o.ControllerID == connID`; `func (s *Service) ControllerActed(uid int64, id, key string, connID int64)`, which clears that pipeline's `ControllerWait`/`ControllerNote` and calls `ControllerSeen`; `MovePipelinePartOn(uid int64, id, key, stage, part, summary string, controllerID int64)`.

- [ ] **Step 1: Write failing tests:**
  - `TestControllerReadMarksSeen`: the controlling connection calls `reet_get_factory_outcome`; `ControllerSeenAt` moves. A different connection's read leaves it alone.
  - `TestControllerMoveOnSummaryIsTheHandover`: the controller calls `reet_move_pipeline_on` with `summary: "Tests pass; PR next."`; the next stage's handover contains "controlling this outcome, moved it on. Its handover: Tests pass; PR next." and the pipeline's `ControllerWait` is 0.
  - `TestOtherConnectionMoveOnIsThePersons` (Review Focus 3): another write connection moves it on with a summary; the handover reads "The person moved this pipeline on…" and `ControllerSeenAt` is unchanged.
  - `TestReadShowsTheController`: `reet_get_factory_outcome` has `decisions_by: "agent"`, `controller: {name, last_acted_at}`, and the waiting pipeline has `needs_controller` equal to its `ControllerNote`; `reet_list_factory` rows carry `needs_controller` too.
- [ ] **Step 2: Run** `go test ./internal/api -run 'Controller'`. Expected: FAIL.
- [ ] **Step 3: Implement.** In the Factory dispatch, after resolving `id`, call `ControllerSeen` for every Factory tool and `ControllerActed` (with the pipeline key) after a successful move on, send back, tell, answer, decide delivery, retry or set stage. Pass `summary` and `access.Connection.ID` into `MovePipelinePartOn`; in `movePipelineOn` with `by == "controller"` the summary is `name + ", controlling this outcome, moved it on. Its handover: " + clipBytes(note, 600)`. Add `summary` (string, maxLength 600) to the move-on schema. In `mcpOutcome`, `decisions_by` is `"agent"` when `o.ControllerID != 0`, and add `controller` and `needs_controller`.
- [ ] **Step 4: Run** `go test ./internal/api ./internal/gaffer`. Expected: PASS.
- [ ] **Step 5: Commit** "Let the controlling agent hand a stage over with its own summary".

### Task 5: Taking control back

**Files:**
- Modify: `internal/gaffer/outcome_decide.go:481` (`SetOutcomeAutomation`)
- Modify: `internal/api/gaffer_outcomes.go:280-300` (event field), and refuse a stage's Gaffer-decides/YOLO mode change while `ControllerID != 0` where that endpoint lives (`grep -n stageAutomation\|"mode" internal/api/gaffer_outcomes.go`)
- Test: `internal/gaffer/outcome_controller_test.go`

**Interfaces:**
- Consumes: `dropController` (Task 3).
- Produces: `SetOutcomeAutomation(uid, id, revision, on)` now also clears the controller (via the same fields `dropController` clears, inside its own `outcomeStep`) and audits `gaffer-outcome-controller-taken` naming who took it; signature unchanged.

- [ ] **Step 1: Write failing tests:** `TestTakeControlClearsTheWait` (Review Focus 5): on a controlled outcome with a pipeline waiting on the controller, `SetOutcomeAutomation(..., false)` leaves `ControllerID == 0`, `ControllerWait == 0`, and the stage's goal is due now; with `true`, `Automation` is set too. `TestStageModeRefusedWhileControlled`: the stage-mode change endpoint answers 409 "Take control first: your agent controls this outcome."
- [ ] **Step 2: Run** `go test ./internal/gaffer ./internal/api -run 'TakeControl|StageModeRefused'`. Expected: FAIL.
- [ ] **Step 3: Implement** as above.
- [ ] **Step 4: Run** `go test ./internal/gaffer ./internal/api`. Expected: PASS.
- [ ] **Step 5: Commit** "Let the person take an outcome back from its agent".

### Task 6: The `factory-controller` skill

**Files:**
- Create: `internal/api/builtin_skills/factory-controller/SKILL.md`, `.../loop.md`
- Modify: `internal/api/builtin_skills_test.go`

**Interfaces:**
- Produces: the skill served at `/eyupio/factory-controller` (automatic via `builtinSkill`).

- [ ] **Step 1: Write the failing test** in `builtin_skills_test.go`: `GET /eyupio/factory-controller/SKILL.md` answers 200 with front matter `name: factory-controller`, and the body mentions `control: true`, `reet_list_events` and `gaffer-goal-controller`; every relative link in it resolves to a served file (reuse the link check the file already has for `factory-contract`, if it has one).
- [ ] **Step 2: Run** `go test ./internal/api -run BuiltinSkill`. Expected: FAIL (404).
- [ ] **Step 3: Write the skill.** `description:` "Run a reet Factory outcome in Gaffer's place: start it as its controller, then decide when each stage is done, send work back and tell the working agents, over MCP. Use when asked to run, drive or control Factory work." Body covers, in plain words: you do no work yourself; write the work order with the `factory-contract` skill (link `/eyupio/factory-contract`, never copy it); `reet_check_work_order`, then `reet_start_outcome` with `work_order`, `control: true`, `confirm: true`, a `request_id`; if refused for the switch, tell the person where to turn it on and stop; the loop (in `loop.md`): call `reet_list_events` `source=gaffer` with the `after` cursor, never poll outcomes; on `gaffer-goal-controller` read the pipeline (`reet_get_factory_outcome` with `pipeline`, then `handover_stage`), then exactly one of move on with a `summary` the next stage can start from, send back with a reason, or tell the working agent; pass `confirm: true` for steering this outcome only; answer approvals or decide deliveries only if allowed, otherwise leave them to the person; never approve a merge the person has not asked for; stay until every pipeline is finished or stopped or the person takes control (`decisions_by` no longer `agent`), then report to the person with `reet_get_work_report`. The empty **Task:** convention matches `factory-contract`.
- [ ] **Step 4: Run** `go test ./internal/api -run BuiltinSkill`. Expected: PASS.
- [ ] **Step 5: Commit** "Add the factory-controller skill".

### Task 7: The Factory page and the kick-off (impeccable)

**Files:**
- Modify: `web/src/lib/api.ts` (outcome type: `controllerId?`, `controllerSeenAt?`, `controllerName?`; session: `controllerWait?`, `controllerNote?`)
- Modify: `internal/gaffer/outcome_runs.go:969` (`outcomeView` fills `ControllerName` via `MCPConnectionFor`; add `ControllerName string \`json:"controllerName,omitempty"\`` to `GafferOutcome`, never saved: blank it before save in `outcomeStep`)
- Modify: `web/src/lib/factory/factoryList.ts` (+ its test), `WaitingItem.svelte`, `PipelineDetail.svelte`, `StageGlance.svelte`
- Modify: `web/src/lib/gafferOutcome.ts:950-1000` (controller prompt builder beside the work-order one) and the New Factory outcome dialog that hosts **Bring a plan from your agent** (`grep -rln "Bring a plan from your agent" web/src`)
- Test: `web/src/lib/factory/factoryList.test.mjs`, a new case in the `gafferOutcome` test file, and one browser check per AGENTS.md

**Interfaces:**
- Consumes: Tasks 2–5 JSON fields; `POST /api/v2/gaffer/outcomes/{id}/automation` with `{revision, on}`.
- Produces: `export function controllerPrompt(origin: string, ctx: PromptContext): string` in `gafferOutcome.ts`, same shape as the work-order prompt with the use line pointing at `/eyupio/factory-controller` and the second line "Run this outcome as its controller, for the task at the end of this prompt. Ask me for the task if it is empty."; `export function withController(session): boolean` in `factoryList.ts` (`controllerWait > 0` and the goal not `needs_user`).

- [ ] **Step 1: Write failing tests:** `factoryList.test.mjs`: a pipeline with `controllerWait > 0` on a controlled outcome is in **Working** with status label "With your agent", not in **Waiting for you**; once its goal is `needs_user` (quiet) it is in Waiting for you. `gafferOutcome` test: `controllerPrompt` contains `/eyupio/factory-controller`, the Context block, and ends with `Task:`.
- [ ] **Step 2: Run** `cd web && node --test src/lib/factory/factoryList.test.mjs src/lib/gafferOutcome*.test.mjs`. Expected: FAIL.
- [ ] **Step 3: Design and build with the impeccable skill**, inside the existing Factory look. What must be there (the spec's "Factory page" and "skill and kick-off" sections): list chip **With your agent** in a working (not attention) colour with caption "<Stage> · waiting on <name>"; detail line **Controlled by <name>** with "last acted <ago>" (use `ago` from `web/src/lib/sync`) and a **Take control** button opening a two-choice confirm (**I'll decide** / **Gaffer decides**, the latter disabled with the reason when the outcome's provider is not enabled); **What Gaffer decided** row titled **What <name> did** on a controlled outcome, listing History entries whose actor is the connection; the quiet item in Waiting for you with **Take control** filled and **Copy controller prompt** as a link; the **Let your agent run it** route in New Factory outcome showing the prompt to copy, and a line linking to Account → MCP access when `mcpConnections` has none with `controlFactory`.
- [ ] **Step 4: Run** the tests above, `node --test src/lib/theme.test.mjs`, `npm run build`, then the browser check per AGENTS.md (preview on a free port, stop it by PID) at 390 px and desktop, light and dark. Expected: PASS and screenshots look right.
- [ ] **Step 5: Commit** "Show who controls a Factory outcome and let the person take it back".

### Task 8: Docs, handoff and changelog

**Files:**
- Modify: `docs/factory.md` (new section "Let your own agent run it" after "Work orders from another agent"), `docs/mcp.md` (switch row in the access table; `control` on start; `summary` on move on; `decisions_by: agent`, `controller`, `needs_controller` in the read; confirm rule's exception)
- Create: `docs/handoffs/log/FACTORY-AGENT-CONTROLLER-1.md`, `changelog.d/factory-agent-controller.md`

- [ ] **Step 1: Write** the docs in the house voice (`docs/voice-and-copy.md`), stating what stays the person's (YOLO, folder trust, merging, delivery decisions without the switch) and the shared-connection warning.
- [ ] **Step 2: Run** `go test ./...` once, whole suite. Expected: PASS.
- [ ] **Step 3: Commit** "Document Factory outcomes run by your own agent".

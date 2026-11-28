# Work Order Crew Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A work order's crew suggestion is one the machine can run, keeps the person's backups, can be applied over
MCP by a permitted connection, and the work report says what ran.

**Architecture:** The parser grows two small pieces of grammar (backups after `>`, a reason in brackets). One function
builds "crew options" for a project's machine from data reet already stores; the dialog and a new MCP read both use it,
and the MCP start uses the same data to validate a crew before applying it. The work report prints fields the outcome
already stores.

**Tech Stack:** Go standard library, SQLite migration in `internal/store`, Svelte 5 + TypeScript, the `mcp/` package.

**Spec:** `docs/superpowers/specs/2026-11-28-work-order-crew-design.md` (and the parent
`2026-11-28-factory-work-orders-design.md`).

## Global Constraints

- Read `AGENTS.md` and `CONTRIBUTING.md` first; they bind every task.
- British spelling, plain words, no em dashes in UI copy, tool descriptions or docs. Name no other product.
- UI colours from tokens in `web/src/app.css`; sizes in px; reet's marks (✓ ! ✕ · …); 44 px targets on coarse
  pointers; check light and dark, 390 px and desktop.
- `web/src/lib/api.ts` imports only `./inflight`.
- A work order never changes the saved crew, on any route. It has no field for YOLO, folder trust, auto-merge,
  decisions or limits.
- Parsing stays strict: an unknown agent, a tier twice, more backups than `MAX_BACKUPS` allows, an unclosed bracket or
  an over-long reason is a problem with its line, never dropped.
- Nothing about plan usage or which account is signed in goes into crew options.
- With the connection switch off, MCP behaviour is exactly as before this change.
- Do not skip, retry or lengthen a timeout to get green. The pull request adds `changelog.d/work-order-crew.md` and
  `docs/handoffs/log/WORK-ORDERS-3.md`; it does not edit `CHANGELOG.md` or `handoff.md`.
- Every `REET_*` setting rule and the terminal-protocol feature rule in `AGENTS.md` apply if touched (none is
  expected).

## Review Focus

1. **A crew naming an agent that is on the machine but signed out, over MCP with the switch on.** Expected: the start
   is refused naming the agent, nothing started. Pinned in Task 2.
2. **A machine that has never listed its models.** Expected: crew options list the agent with no models and say so; a
   model named in a crew for it is not refused for being unknown (there is no list to check against), matching Launch
   readiness. Pinned in Task 2.
3. **A work order whose named backup repeats the first choice, or a saved backup that equals the suggested first
   choice.** Expected: dropped as "no backup", as `stagePlan` already does. Pinned in Tasks 1 and 3.
4. **A reason containing a comma or a closing bracket.** Expected: commas inside brackets do not split tiers; a `)` in
   the reason is a problem with its line. Pinned in Task 1.
5. **A connection with the switch on and a `crew` on `reet_add_pipelines`.** Expected: refused as on paste, saying to
   use tiers. Pinned in Task 2.

---

### Task 1: Grammar and report (Go, `internal/gaffer`)

**Files:** Modify `workorder.go`, `workorder_test.go`, `workreport.go`, `workreport_test.go`,
`testdata/workreport_golden.md`. Do not change `testdata/workorder_example.md`.

**Interfaces — Produces:**

```go
type WorkOrderMember struct {
	Tool    string            `json:"tool"`
	Model   string            `json:"model,omitempty"`
	Effort  string            `json:"effort,omitempty"`
	Backups []WorkOrderMember `json:"backups,omitempty"` // never nested further
}
// MaxWorkOrderBackups is how many backups one tier may name; WorkOrderLimits gains "backups" and "tier_why_bytes".
```

Stages built by the parser carry `TierWhy` from a bracketed reason.

- [ ] Tests first: `crew: heavy=claude/opus/high > codex > opencode/x` parses to a member with two backups;
  a backup equal to the first choice is dropped; more than the limit, an unknown agent in a backup, `>` with nothing
  after it, and backups given with `continues:` are problems with their line; `tiers: code=heavy (parses untrusted
  input, twice), review=standard` gives `TierWhy` on code and does not split on the inner comma; `tier: heavy (why)`
  under a part; an unclosed `(`, a `)` inside the reason, a reason over the existing tier-why limit (find it in
  `outcomePieces`: 300 bytes) are problems; the `crew` with `continues` refusal now says to use tiers.
- [ ] Report tests: golden gains stage lines in the spec's three forms (applied; not as chosen with the note; pending
  with only the agent) and a stage that started on its backup; a stage with no tool prints as before. Names are the
  display names the Factory uses (find how the API or web names tools, e.g. `Claude Code`; if the name lives only in
  the web client, print the tool id and say so in your report).
- [ ] Implement; `go test ./internal/gaffer -run 'WorkOrder|WorkReport'` then the whole package.
- [ ] Commit: `Let a work order name backups and reasons, and report what each stage ran on`.

### Task 2: Crew options, the connection switch, and crew over MCP (Go, `internal/store`, `internal/api`, `mcp/`)

**Files:** `internal/store/store_mcp.go` (+ its migration and tests, following `ApproveMerges` exactly),
`internal/api/mcp_access.go`, new `internal/api/gaffer_crew_options.go` (+ test), `internal/api/gaffer_outcomes.go`
(route), `internal/api/gaffer_factory_mcp.go`, `internal/api/gaffer_tools.go`, `internal/api/gaffer_workorder.go`,
`mcp/src/server.ts`, regenerated `internal/api/mcp_tools.json`, `docs/mcp.md`.

**Interfaces — Produces:**

- Store: `MCPConnection.ChooseCrew bool` (`json:"chooseCrew"`), `SetMCPConnectionChooseCrew(userID, id int64, allowed bool) error`.
- `type crewOption struct{ Tool, Name string; Models []string; MoreModels int; Efforts []string; ModelsListed bool }`
  and `func (s *server) crewOptions(uid int64, projectID string) (options []crewOption, savedTiers []string, note string, err error)`.
- `GET /api/v2/gaffer/crew-options?project=<id>` → `{agents: [...], savedTiers: [...], note: ""}`, same access as the
  outcome reads.
- MCP read `reet_list_crew_options {project_id}`; `reet_check_work_order` takes optional `project_id` and answers
  `crew: {allowed: bool, problems: []}`; `reet_start_outcome` applies a work order's crew when the connection has
  `ChooseCrew`, after validating every first choice and backup against `crewOptions`.

- [ ] Tests first, each named for the behaviour: the five Review Focus items that belong here; switch off → byte-for-
  byte the old answer plus the one added sentence; switch on → stages of the named tiers carry the suggested tool,
  model, effort and backups, other tiers the saved crew, the saved crew row unchanged, an Activity event recorded with
  the connection's name; an effort the agent does not offer is refused; `crewOptions` leaves out signed-out agents,
  caps models at 12 with `MoreModels`, includes no usage or account field (assert the JSON keys); a viewer connection
  cannot read crew options if it cannot read the Factory.
- [ ] Implement. Reuse how Launch readiness's data is read server-side (`RemoteCapabilitiesFor`, the stored model
  lists, machine accounts); do not add a machine round trip.
- [ ] `mcp/src/server.ts` schemas and descriptions, regenerate `mcp_tools.json`, update tool counts wherever tests and
  `docs/mcp.md` state them (grep `reet_get_work_report`).
- [ ] `go vet ./internal/...`, `go test ./internal/store ./internal/api`, `cd mcp && npm test`.
- [ ] Commit: `List the crew a machine can run, and let a permitted connection choose it`.

### Task 3: Web

**Files:** `web/src/lib/api.ts`, `web/src/lib/gafferOutcome.ts` (+ `gafferOutcome.workorder.test.mjs`),
`web/src/lib/GafferOutcome.svelte`, the MCP access page (find **May approve Factory merges**),
`web/tests/work-order.e2e.mjs`, the MCP access page's suite.

- [ ] `outsideAgentPrompt` gains the **Crew you can suggest** block from `GET …/crew-options` for the chosen project;
  one line when the machine has not answered. Unit test the text; e2e copies it.
- [ ] `workOrderCrew` keeps a suggested tier's saved backups (minus any equal to the suggested first choice) unless
  the work order names its own; unit tests for both and for Review Focus 3.
- [ ] The plan review shows a suggested tier's backups under the existing **Backups** line as the work order's, and a
  work order's tier reason where Gaffer's reason is shown, worded as the work order's. e2e at 390 and 1440, light and
  dark, with screenshots looked at.
- [ ] MCP access: the switch **May choose the crew for Factory work** with one sentence of what it allows, built as
  the merge switch is. e2e for on and off.
- [ ] `npm run check`, the suites, and `impeccable detect --json --changed` once.
- [ ] Commit: `Show the crew a work order may suggest, keep saved backups, and add the connection switch`.

### Task 4: Words

- [ ] Skill topics `tiers-and-crew.md`, `work-order.md`, `work-report.md`, `mcp.md`, `SKILL.md` (still under 120
  lines) to match the parser, the report and the tools as built; their tests green.
- [ ] `docs/factory.md` and `docs/mcp.md`; `changelog.d/work-order-crew.md`; `docs/handoffs/log/WORK-ORDERS-3.md`.
- [ ] `go test ./...`, `cd web && npm run check`, `cd mcp && npm test`, hooks tests, `python3 scripts/check-docs.py`,
  the work-order and MCP access browser suites.
- [ ] Commit: `Document the crew a work order can suggest`.

# Making the Factory testable over MCP

3 December 2026. Three changes, in the order they will be built. Each is its own commit and can ship alone. The
findings behind them, with evidence, are in `docs/research/factory-mcp-testing-gaps.md` (gaps 1, 2 and 5).

## Why

A client connected over MCP can check any work order for free and, after a start, read back which agent, model and effort
each stage ran on. It cannot yet run a test safely or predict one:

- A finished test outcome cannot be put away, and a stopped one leaves its sessions running, so a harness leaves clutter
  behind.
- The dry run (`reet_check_work_order`) never says who would do the work, and does not apply the checks a start does, so
  the first sign of a wrong crew is a started run.
- A stage's skills are chosen automatically and shown nowhere, so skill selection cannot be tested or asserted.

## Goals

1. A test can finish cleanly: stop, then archive, over MCP.
2. A dry run answers "who would run each stage, and would a start be refused?" with the same code a start uses.
3. A stage's skills can be read after a start and previewed before one.

Not goals: a tool that creates projects; naming skills in a work order; a pins tool; an `effort` argument on start; a
template tool; a Gaffer planning tool; changing what an MCP start may do (no YOLO, no folder trust, every pipeline stops
at Ready to merge). Each of those widens what a client can do and is a separate decision (research doc, section 6).

Would make this a failure: a dry run that writes anything; a check and a start that disagree about a refusal; a skill's
text, or any session text, appearing in a read.

## 1. Archive an outcome over MCP

**Problem.** `ArchiveOutcome` exists and the browser route uses it (`internal/api/gaffer_outcomes.go:278-297`). The MCP
has no way to call it, so test outcomes stay in `reet_list_factory` for good.

**Change.** One new tool, `reet_archive_outcome`, in `mcp/src/server.ts` (then `npm run export-tools` in `mcp/` to
regenerate `internal/api/mcp_tools.json`):

- Arguments: `outcome_id`, `archive` (default true; false brings it back) and `confirm: true`. There is no `revision`:
  like `reet_stop_outcome` it acts on the outcome as it now stands, retrying if a pipeline stepped in between, because
  putting a finished outcome away is safe to repeat and a stale revision would only make a harness read again.
- Needs management scope and a writer account, as `reet_stop_outcome` does. Gaffer is offered it like the other Factory
  controls, under "Factory: control", off until the person turns it on.
- Calls `gafferProviders.ArchiveOutcome`, so the page's guards hold unchanged: only a finished outcome goes. It answers
  the outcome's row (with `archived_at`) and `applied`; a repeat answers `applied: false`. An outcome still moving is
  refused with the page's own sentence, plus where to stop it.
- Works with remote sessions off, as stop does: it starts nothing.
- Records an event with `source=mcp`, as the other write tools do.

**Stop, then archive.** `reet_stop_outcome` sets running pipelines to `unfollowed`
(`internal/gaffer/outcome_orphans.go:145-163`). `Finished()` is false only while a pipeline is following, starting,
advancing, waiting, in delivery review or at Ready to merge (`internal/store/store_gaffer_outcomes.go:443-454`), and
`ArchiveOutcome` settles a stopped outcome before it asks (`internal/gaffer/outcome_runs.go:969-994`). So a stopped outcome
can be archived, and a harness's cleanup is stop then archive. An outcome that is still running, at Ready to merge or in
delivery review is refused with `ErrGafferOutcomeActive`: stop it first.

**Stop does not close sessions.** `reet_stop_outcome` leaves started sessions running. That stays true here; the tool
description and `docs/mcp.md` say so, and a harness must not assume a stopped outcome has no live agent. Closing sessions
is a separate, larger decision.

**Tests.** In `internal/api/gaffer_factory_mcp_test.go` style, with the fake machine: archives a finished outcome;
refuses a running one with the page's sentence; refuses a stale `revision`; needs `confirm`; refused for a read-only
account and a connection without management scope; restore with `archive: false`; the same call twice answers
`applied: false`; `reet_list_factory` omits it unless `include_archived`. Update the tool count wherever it is asserted
or stated (`docs/mcp.md`, the contract test in `mcp/`).

**Docs.** A row in `docs/mcp.md` and a line in `internal/api/builtin_skills/factory-contract/mcp.md` under the tools
that are the person's controls.

## 2. The dry run resolves the crew and reports what a start would refuse

**Problem.** `mcpCheckWorkOrder` returns each stage's `kind`, `name`, `part` and `tier` only
(`internal/api/gaffer_factory_mcp.go:1190-1207`). A start also resolves each stage's agent, model, effort and backup from
the saved crew, then refuses on trust, YOLO, goal room and the crew (`internal/gaffer/outcome_runs.go:560-619`). The
check applies none of that, and says `ok: true` even with `crew.problems`.

**Change.** Reuse the start's own code so the two cannot drift.

1. Split `CreateOutcome` into the part that judges the plan and builds the outcome, and the part that stores it
   (`planOutcome` in `internal/gaffer/outcome_runs.go`). `CreateOutcome` runs both; the new `DryRunOutcome` runs the
   first only and stores nothing. It already includes `outcomePieces`, the trust and YOLO checks, `goalRoom` and the
   balance check.
2. Move what `reet_start_outcome` does before saving (pipelines of the work order, the crew a connection may choose,
   the pathway, skills, the machine checks) into `mcpStartInput`, which a start and the check both call.
3. `reet_check_work_order` gains optional `agent` and `model`, the same two arguments `reet_start_outcome` takes. With
   `project_id` and `agent` given, and a work order that does not continue an outcome, it runs `mcpStartInput` then
   `DryRunOutcome`.
4. The answer then replaces each plan pipeline's `stages` with the planned ones, each with `agent`, `model`, `effort`
   and `backup_agent` (the same `mcpStageWho` the outcome read uses), and adds two top-level fields: `would_start`
   (boolean) and, when false, `start_refusal` (the sentence a start would return).

`ok` keeps its meaning: the order reads. `would_start` is separate so that a client that cannot choose the crew is not
told `ok: false` for a crew that is ignored anyway; for such a connection a crew problem stays informational and
`would_start` stays true.

**What it must not do.** Write anything: no outcome row, no request id, no chat id kept. It reads the saved crew, the
project, pathways and the goal count, as a start does.

**What it will now catch** (read from code, to be confirmed by the tests): a stage resolving to Antigravity without folder
trust (`outcome_runs.go:600`), so the crew list's offer of it is no longer a trap; an account with no room for the
pipelines; a model or effort the machine cannot take, for a connection allowed to choose the crew.

**Tests.** A table test that runs the same input through the check and through a start against the fake machine and
asserts every stage's `agent`, `model`, `effort` and `backup_agent` in the check equal those on the started outcome, for:
standard stages, tiers, parts, a pathway, a crew-allowed connection with a crew line, and a connection that is not
allowed. Then: a saved crew resolving to Antigravity gives `would_start: false` with the trust sentence; `ok` is still
true in probe B's case for a connection not allowed to choose the crew; the check leaves the outcome count and goal count
unchanged.

**Docs.** The tool description in `mcp/src/server.ts` (then `npm run export-tools`), "What the check answers" in
`internal/api/builtin_skills/factory-contract/mcp.md`, and the check's row in `docs/mcp.md`.

## 3. A stage's skills are visible

**Problem.** `resolveStageSkills` attaches up to two personal skills to a stage from the account's pins and tagged
favourites (`internal/api/skill_buddy_factory.go:12-55`), stores them as the stage's `SkillGuidance`
(`internal/store/store_gaffer_outcomes.go:42`), and nothing returns them. `reet_recommend_skills` is not a preview of this:
when nothing is pinned or tag-matched it returns plain recommendations with `usedDefault: true`, and the Factory then
attaches nothing (`internal/skillbuddy/resolve.go:153-156`).

**Change.**

1. `mcpStageWho`, the one function that builds a stage's `agent`, `model`, `effort`, `tier` and `backup_agent` for both the
   outcome read and the dry run, also gives `skills`: a list of `{id, name, revision}` from `SkillGuidance` (always
   present, empty when none). Ids, names and revisions only. Never a skill's text. Shown to any connection that can
   read the outcome, as `agent` and `model` are.
2. The dry run needs nothing more: `mcpStartInput` already runs `resolveStageSkills` on the pipelines the check plans,
   so the plan's stages carry what a start would attach, pathway stages included.
3. The `reet_recommend_skills` description says that `usedDefault: true` means no pin or tagged favourite matched, so a
   Factory stage would get none from it.

**Tests.** A stage started with a matching pin shows its skill on the outcome read and in the dry run, and the two agree;
no preference gives `skills: []` in both; a read shows no skill text; a pathway stage shows the skill the pathway gave
it. An archived skill's absence is not tested separately: a skill that cannot be loaded is skipped by
`resolveStageSkills`, which is its existing behaviour.

**Docs.** `docs/mcp.md` (outcome read fields), `factory-contract/mcp.md`, and the tool descriptions.

## Order, size and risk

| Order | Change | Size | Main risk |
| --- | --- | --- | --- |
| 1 | Archive tool | Small | A harness that forgets to stop first is refused for an outcome at Ready to merge or in delivery review |
| 2 | Dry-run crew | Medium | Extracting from `CreateOutcome` must not change a start's behaviour; the table test above is the guard |
| 3 | Skills visible | Small to medium | The dry run must show what the start will attach, so both go through `resolveStageSkills` |

Archive first because it makes any live test safe to run. The dry run second because it makes the free tier predict
the live one. Skills last because they need the first two to be tested end to end.

## Decisions

Settled on 3 December 2026:

1. **A scratch project is a convention, not a tool.** The owner creates one throwaway git project in the browser, and
   the harness refuses to start unless a project of that name is chosen. No MCP tool creates projects: it would let a
   client name a folder on the person's machine, which no MCP tool does today (`reet_list_machines` deliberately
   includes "no file path").
2. **`would_start` sits beside `ok`.** `ok` stays about the order and existing clients keep working. A refused start is
   `would_start: false` with `start_refusal`.

Still the owner's, and not code:

3. **Whether the test connection may choose the crew** (Account → MCP access, **May choose the crew for Factory work**).
   Needed for any agent, model or effort matrix; without it only the saved crew is tested.

## What is not decided here

Closing sessions on stop; an `effort` argument; naming skills in a work order; a pins tool; a template tool; a Gaffer
planning tool; pathway authoring over MCP; why OpenCode is missing from the crew list while it runs stages (research doc,
gap 4). They are listed in the research doc with the reason each is separate.

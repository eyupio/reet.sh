# Testing the Factory over MCP: what works and what is missing

Date: 3 December 2026. Scope: whether an AI client connected to dev.reet.sh over MCP can test the Factory across its
combinations (stages, parts, tiers, criteria, pathways, templates, skills, agents, models, efforts), and what the MCP
lacks for that. Evidence is the live controller (build `311413806ff8`, one machine, four projects) read with
read-only and dry-run tools only, plus the code on `main` at `3114138`. No outcome was started, so nothing here is a
run observation. Method and limits are in section 5.

**Bottom line.** The MCP can already check every shape of work order for free and can read back, after a start, which
agent, model and effort each stage really ran on. That is enough for a cheap regression grid. It is not enough for an
end-to-end matrix: the dry run never says who would do the work, skills cannot be named or seen, templates and
Gaffer's planning have no tool, and there is no safe place to run or clean up after a run. Gaps 1 to 3 below block a
live matrix; the rest limit what it can cover. The three that matter most are specified in
`docs/superpowers/specs/2026-12-03-factory-mcp-testability-design.md`.

## 1. What can be tested today

| Dimension | Reachable over MCP | How a test asserts it |
| --- | --- | --- |
| Stages | Any ordered subset of the eight built-ins, per pipeline | Dry run: `plan[].stages`. Live: `stages[].kind` and `state` |
| Parts | Two to four parts of plan, design, code, review or test | Dry run: `part`. Live: `part_in_hand` |
| Tiers and reasons | light, standard, heavy per stage or part | Dry run: `tier`. Live: `tier` |
| Criteria | Up to ten per pipeline | Dry run: `criteria` count. Live: `delivery_review` |
| Pathways | Start on any of the account's enabled pathways (three today) | Dry run: `pathway_id` and stage names. Live: `pathway` |
| Agents | `claude`, `codex`, `opencode`, `cline` as the outcome's agent; per stage only through the saved crew, or a work order's `crew:` if the connection may choose it | Live: `agent`, `backup_agent`, `choice` |
| Models and efforts | `model` on start (every stage); per tier only through `crew:` | Live: `applied_model`, `applied_effort`, `effort_not_offered` |
| Skills | Automatic only (section 3, gap 5) | Not observable |
| Templates | No tool | None |

The observation fields on `reet_get_factory_outcome` are the best part of the surface. `choice` is `applied`,
`mismatch` or `unchecked` after the stage's session is read back, so a test can assert the effort it asked for was the
effort that ran, and `effort_not_offered` says when an agent did not offer it (`docs/mcp.md:212-218`).

### A three-tier harness that fits today's tools

1. **Tier 0, free.** A table of work orders, each with an expected `ok`, `problems`, `plan` and `crew.problems`, run
   through `reet_check_work_order`, plus a table of tasks run through `reet_recommend_skills`. It starts nothing and can
   run on every build. The four probes in section 4 are its first rows.
2. **Tier 1, cheap and live.** One tiny outcome per case on a scratch project, light tiers, one pipeline, started with
   a fixed `request_id`, read back with `reet_get_factory_outcome`, then stopped. Needs gaps 1 and 2 closed to be safe.
3. **Tier 2, crew matrix.** The same, with a `crew:` line per agent and effort the machine offers. Needs the account
   owner to switch on **May choose the crew for Factory work** for the connection (a setting, not code).

## 2. Live state at the time of the read

- One machine, `PROD_Snicket`, online, 4 live sessions.
- Projects: `zoomies-platform`, `zoomies`, `reet`, `reet-platform`. All are real repositories.
- Two outcomes running, both on `reet`, both on OpenCode with `ollama-cloud/deepseek-v4.1-flash`.
- Crew options for `reet`: Codex (efforts low to ultra, models not listed), Cline (no efforts or models listed),
  Google Antigravity (efforts low, medium, high, models not listed). Saved tiers: light, standard, heavy.
- Pathways: "BIG Design, Code, Review, PR, Babysit,Merge copy", "Design, Code, Review, PR, Babysit,Merge" (both
  design, code, review, pr, babysit, merge) and "impeccable setup" (three custom stages, empty description).
- This connection: `crew.allowed` is `false`.

## 3. Gaps

Each gap says what was seen, where the code is, and what it stops a test doing.

### Gap 1. There is no safe place to run, and no clean way to finish

- Every project on the only machine is real. No MCP tool creates a project (`reet_list_factory_projects` lists them),
  and there is no stub agent.
- A start always uses ordinary approvals (`docs/mcp.md`, `reet_start_outcome`), so every stage waits for someone to
  answer it with `reet_answer_pipeline_agent`, which needs the **May answer stage agents and decide deliveries**
  permission. Every pipeline then stops at Ready to merge.
- `reet_stop_outcome` marks pipelines `unfollowed` and leaves started sessions running
  (`internal/gaffer/outcome_orphans.go:145-163`).
- The browser can archive a finished outcome (`internal/api/gaffer_outcomes.go:278-297`, `ArchiveOutcome`); no MCP tool
  can. Test outcomes therefore accumulate in `reet_list_factory`, and there are ten pipelines per outcome and a limit
  on active goals to run into.

Stops: any live test that is not a one-off.

### Gap 2. The dry run does not say who would do the work

- `mcpCheckWorkOrder` builds each plan stage from `kind`, `name`, `part` and `tier` only
  (`internal/api/gaffer_factory_mcp.go:1190-1207`). The agent, model and effort a stage would get from the saved crew
  are first visible after a start. For a pathway the plan lists stage names and nothing else.
- Start validates more than the check does. `CreateOutcome` refuses an Antigravity stage without folder trust and a
  YOLO outcome whose agents cannot take it (`internal/gaffer/outcome_runs.go:597-605`), and an account with no goal
  room (`goalRoom`). The check applies none of these.
- `ok` means only that the order reads. In probe B it was `true` with three `crew.problems`, which would refuse a
  start for a connection allowed to choose the crew.

Stops: Tier 0 cannot predict a Tier 1 outcome, so a wrong crew costs a run to discover.

### Gap 3. Efforts, models and the crew line cannot be exercised

- `crew.allowed` is `false` here, so a `crew:` line is ignored and only the saved crew decides. This is a setting
  the account owner controls.
- `reet_start_outcome` has `model` (every stage) but no `effort`, and a work order has no `effort` or `agent` key
  (probe D: "The header has no “effort” key").
- No agent lists its models on this machine (`models_listed: false` for all three), so the model axis cannot be
  enumerated, only tried.

Stops: the agent, model and effort axes beyond whatever the saved crew happens to hold.

### Gap 4. The agent lists disagree

- `antigravity` is not in `reet_start_outcome`'s `agent` list. That is deliberate
  (`docs/handoffs/log/FACTORY-AUDIT-1.md`, section F), because an MCP start never grants folder trust. But
  `reet_list_crew_options` still offers it, and probe A accepted `light=antigravity/gemini/high` with no problem, though
  a start that put a stage on it would be refused (`internal/gaffer/outcome_runs.go:600`). The refusal is read from
  code, not observed.
- `claude` and `opencode` are in the start tool's agent list, yet probe B said they are "not an agent this project's
  machine can run as a Factory chat now, or the machine reports it signed out", and `reet_list_crew_options` omits both.
  Outcome `bb8ba291…` was running OpenCode stages on that machine at the same moment. Either the crew list is wrong for
  OpenCode, or its sign-in state changed between the calls. Not resolved here.

Stops: trusting the crew list as the set of agents a test can use.

### Gap 5. Skills are a black box

- A work order and a pipeline cannot name skills. `resolveStageSkills` fills a stage that has none from the account's
  preferences: a pin, or a favourite whose tags match the task. At most two personal skills per stage, within a size cap
  (`internal/api/skill_buddy_factory.go:12-55`).
- On this account nothing would attach. The favourites are untagged, so `skillbuddy.Resolve` reports `UsedDefault`
  and the resolver skips the stage (`internal/skillbuddy/resolve.go:153-156`, `skill_buddy_factory.go:33`). That is why
  `reet_recommend_skills` showed two favourited Go skills with `usedDefault: true`: the preview falls back to plain
  recommendations, the Factory does not.
- A stage's chosen skills are stored (`SkillGuidance`, `internal/store/store_gaffer_outcomes.go:42`) but the outcome
  read does not return them (`internal/api/gaffer_factory_mcp.go:296-330`).
- Pins have no MCP tool. Tags do (`reet_create_tag`, `reet_tag_skill`), so tags are the only preference a client can
  set.
- Pathway stages can carry up to two skills each, but a pathway cannot be created or edited over MCP (gap 7).

Stops: any test of skill selection or use, and any assertion about it.

### Gap 6. Templates and Gaffer's planning cannot be reached

- No template tool: `docs/factory.md:635` says so, and none of the 56 tools is one. This is finding T3 of
  `docs/research/factory-pathways-and-templates-audit.md`, still open.
- Gaffer's suggestion of a pathway happens only while planning an outcome in the browser. The one Gaffer call over MCP,
  `reet_report_outcome`, runs after a start.

Stops: testing template launch, version pinning, and "does Gaffer pick the right pathway".

### Gap 7. Pathway authoring is browser-only

A client cannot create, edit, enable or delete a pathway, so a pathway test is limited to the three that exist. The
list tool shows stage names but not each stage's tier, agent or skills (`reet_list_pathways` description: "A stage's own
instructions are not included"), so a client cannot tell what a pathway would run on without starting it.

### Smaller points

- `reet_check_work_order` takes no `agent` or `model`, so it cannot mirror a start that passes them.
- The outcome read does not return the stage's own prompt or the skills text, which is deliberate for session text;
  skill ids and names are not session text and could be shown.
- `docs/handoffs/log/FACTORY-AUDIT-1.md` counts 54 tools; there are now 56. Any test that pins the count needs
  updating with the next tool.

## 4. Probes that were run

All through `reet_check_work_order` with `project_id` of `reet`, so nothing started. They are the first rows of Tier 0.

| Probe | Input | Result |
| --- | --- | --- |
| A | All eight stages, `tiers: plan=light, code=heavy (probe), review=standard`, two code parts (one `tier: light`), one criterion, `crew:` of codex and antigravity entries | `ok: true`; plan lists each stage with tier only where given, parts in order, `criteria: 1`; `crew.allowed: false`, no crew problems |
| B | `crew:` naming `claude/opus/high > opencode/…/max`, `antigravity/gemini/xhigh`, `cline/some-model/high` | `ok: true`; three `crew.problems` (Antigravity has no xhigh; Claude and OpenCode not runnable) |
| C | `pathway: Design, Code, Review, PR, Babysit,Merge` | `ok: true`; `pathway_id` set; stages are names only |
| D | Header keys `skills`, `template`, `agent`, `effort` and a `skills:` line in a pipeline | `ok: false`; each header key refused with "The header has no “<key>” key" |

## 5. What was checked and what was not

**Checked:** the tool descriptions and schemas for the Factory, skills and machine tools; the live reads and probes
above; the code at the lines cited; `docs/mcp.md`, `docs/factory.md`, and the factory-contract skill pages.

**Not checked:** any started outcome, so `choice`, `applied_effort` and `effort_not_offered` are read from the docs and
from two running outcomes, not from a test of mine; the Antigravity start refusal end to end; why OpenCode is absent
from the crew list; the archive behaviour at runtime (read from code: stop sets pipelines to `unfollowed`, which
`Finished()` treats as finished, so stop then archive should work); the `mcp/` client wrapper (`mcp/src/server.ts`)
beyond knowing it generates `internal/api/mcp_tools.json`; Gaffer-side planning tests.

## 6. Recommendations, in order

1. **Close gaps 1 and 2 first.** Add an archive tool, and make the dry run resolve the crew and report what a start
   would refuse. Both are small, ship alone, and make Tier 1 safe and Tier 0 meaningful.
2. **Make skills visible** (gap 5): show a stage's skills on the outcome read and in the dry-run plan, and say in the
   tool description what `usedDefault` means for a Factory stage.
3. **Then decide** whether naming skills in a work order, a pins tool, an `effort` argument, a template tool and a
   Gaffer planning tool are wanted. Each widens what a client can do, so each is a product decision, not a test fix.
4. **Investigate gap 4** (OpenCode missing from the crew list; Antigravity offered but not startable over MCP) before
   building a harness that trusts the crew list.
5. **Owner actions, no code:** create one throwaway git project as the scratch project, and switch on the crew
   permission for the test connection when Tier 2 is wanted.

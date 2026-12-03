## FACTORY-MCP-TESTING-1: a connected client can test the Factory more safely: archive, a dry run that says who runs each stage, and a stage's skills (3 December 2026)

Why. A client connected to dev.reet.sh was asked how it could test the Factory across stages, tiers, pathways, templates,
skills, agents and efforts, and what the MCP lacks for that. The gaps are written down, and the three that matter most
are built, each in its own commit.

What changed.

- Documents. `docs/research/factory-mcp-testing-gaps.md` (what can be tested today, a three-tier harness, seven gaps with
  the code for each, four probes that were run, what was not checked) and
  `docs/superpowers/specs/2026-12-03-factory-mcp-testability-design.md` (the three changes and the decisions made).
- **`reet_archive_outcome`** (`internal/api/gaffer_factory_mcp.go`, `mcp/src/server.ts`). Archives a finished outcome, or
  brings it back with `archive: false`, through `ArchiveOutcome`, so the page's guards hold: an outcome still moving is
  refused with the page's sentence. Stop it first with `reet_stop_outcome`; a stopped outcome counts as finished. Needs
  management scope, a writer account and `confirm: true`; works with remote sessions off; offered to Gaffer under
  "Factory: control". It does not close sessions. The tool count in the pinned tests went from 56 to 57.
- **The dry run resolves the crew and says whether a start would be refused.** `reet_check_work_order` takes `agent` and
  `model`, as a start does. With a project and an agent it runs `mcpStartInput` (everything a start settles before
  saving: pipelines, crew for a connection allowed to choose one, pathway, skills, machine checks), then
  `gaffer.Service.DryRunOutcome`. `CreateOutcome` is now `planOutcome` (judges and builds) plus the store step, so the
  check and a start cannot drift. Each planned stage says `agent`, `model`, `effort`, `backup_agent`; the answer adds
  `would_start` and, when false, `start_refusal` in the start's own words. `ok` still means only that the order reads. A
  work order that continues an outcome gets no `would_start` (it is for `reet_add_pipelines`). `mcpStartGate` runs first
  and gives the sentence for what stops a start before it is planned: a connection without management access, a fenced
  controller, remote sessions off. A review found the check returned before those gates, so it said `would_start: true`
  for a start that would be refused.
- **A stage's skills are visible.** `mcpStageWho` is the one function that builds a stage's who-runs-it fields for the
  outcome read and the dry run; it now also gives `skills` (`id`, `name`, `revision`, never the text). The
  `reet_recommend_skills` description says `usedDefault: true` means a Factory stage would be given none.

Findings worth knowing.

- A saved crew that puts a stage on Antigravity is refused by a start for want of folder trust, which an MCP start can
  never give. `reet_list_crew_options` still offers Antigravity; the dry run now says the start would be refused.
- A connection not allowed to choose the crew has a work order's crew ignored by a start, so the check does not make
  `would_start` false for it.
- Skills cannot be named over MCP. On this account nothing would attach: the favourites are untagged, so the resolver
  falls back (`usedDefault`).
- OpenCode and Claude are reported not runnable on a machine that is running OpenCode stages. Not explained.
- There is still no template tool, no Gaffer planning tool, no pathway authoring and no tool that closes sessions.

Checked.

- New Go tests in `gaffer_factory_mcp_archive_test.go` and `gaffer_factory_mcp_dryrun_test.go`. The dry run's stages and
  refusals are compared with a real start on the fake machine, for the saved crew, a crew the connection may and may not
  choose, a pathway, a crew the machine cannot run, a model no agent accepts and an Antigravity crew. The dry run saves
  no outcome. Skills are compared the same way and no skill text appears.
- The suites below passed on the merged tree. See the pull request for the run.

Not checked.

- No outcome was started on the live controller, so `choice`, `applied_effort` and `effort_not_offered` are still not
  observed end to end, and the new tools are not tried against dev.reet.sh.
- An archived skill's absence from a stage's skills is not tested separately (a skill that cannot be loaded is skipped,
  as before).
- Why OpenCode is missing from the crew list.

Left for later.

- Whether the test connection may choose the crew is still the owner's, in Account → MCP access. A scratch project is a
  convention (one throwaway git project the owner creates), not a tool. Not built: closing sessions on stop, an `effort`
  argument on start, naming skills in a work order, a pins tool, a template tool, pathway authoring.

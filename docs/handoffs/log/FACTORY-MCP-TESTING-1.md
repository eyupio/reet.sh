## FACTORY-MCP-TESTING-1: what is missing for testing the Factory over MCP is written down, and the three fixes that matter most are specified (3 December 2026)

Why. A client connected to dev.reet.sh was asked how it could test the Factory across stages, tiers, pathways,
templates, skills, agents and efforts, and what the MCP lacks for that. The answer is two documents; no code changed.

What changed.

- `docs/research/factory-mcp-testing-gaps.md`: what can be tested today (a table of dimensions and how each is asserted),
  a three-tier harness that fits the current tools, seven gaps with the code for each, four probes that were run, and
  what was not checked.
- `docs/superpowers/specs/2026-12-03-factory-mcp-testability-design.md`: three changes in build order (an archive tool;
  a dry run that resolves the crew and reports what a start would refuse, by reusing the start's own code; a stage's
  skills on the outcome read and in the dry run), with tests, docs to update and three open decisions.

Findings worth knowing.

- `reet_check_work_order` never says which agent, model or effort a stage would get, and `ok` is true while
  `crew.problems` is not empty. A start also refuses on trust, YOLO and goal room, which the check does not apply.
- Skills cannot be named over MCP, and a stage's skills are not returned by any read. On this account nothing would
  attach: the favourites are untagged, so the resolver falls back (`usedDefault`).
- `reet_list_crew_options` and `reet_check_work_order` still offer Antigravity, which an MCP start cannot run for want of
  folder trust. Its removal from the start tool's agent list was deliberate (FACTORY-AUDIT-1, F); this is the part left.
- OpenCode and Claude are reported not runnable on a machine that is running OpenCode stages. Not explained.
- There is no template tool, no Gaffer planning tool, no pathway authoring and no archive tool over MCP.

Checked.

- Read-only reads of the live controller (projects, machines, pathways, crew options, outcomes, skills, recommendations)
  and four `reet_check_work_order` probes, none of which starts anything.
- The code at the lines each document cites.

Not checked.

- No outcome was started, so `choice`, `applied_effort` and `effort_not_offered` are not observed by this work.
- The Antigravity refusal end to end; why OpenCode is missing from the crew list. That a stopped outcome can be archived
  is read from `Finished()` and `ArchiveOutcome`, not run.
- No Go test, web test or browser suite was run: nothing but documents changed.

Left for later.

- The three changes in the spec. Two decisions are settled (3 December 2026): a scratch project is a convention, not an
  MCP tool, and the dry run reports a refused start in `would_start` beside `ok`. Whether the test connection may choose
  the crew is still the owner's, in Account → MCP access.

## STAGE-AMEND-MCP-1: a connected client can change who does a Factory stage (4 December 2026)

Why. The Factory page lets a person change the agent, model and effort of a stage that has not started (and of the
stage in hand, for its next start) with `Service.SetPipelineStage`. Over MCP a client could set efforts only at the
start, through a work order's crew line, and never change a stage afterwards.

What changed.

- **`reet_set_pipeline_stage`** (`internal/api/gaffer_factory_mcp.go`, `mcpSetPipelineStage`). Inputs: `outcome_id`,
  `pipeline`, `stage` (the stage's name as the outcome read lists it), `agent`, optional `model` and `effort`,
  `seen_updated_at` and `confirm: true`. It is a management-scope write tool on a writer account, in `mcpFactoryWrites`,
  and needs `confirm`.
- **Permission.** Only a connection with `ChooseCrew` (**May choose the crew for Factory work**) may call it; no new
  switch. Any other connection, Gaffer's own tools and Browser WebMCP included, is refused in `executeMCPFactory`, with
  `workOrderCrewAllowNote` (Account → MCP access) added only where `crewSwitchable` says the owner could grant it.
- **Machine check.** `crewProblems` is split: its loop body is now `crewMemberProblems(member, place, options)`, which the
  new tool calls with place "this stage". The sentences are the crew line's ("… reet_list_crew_options lists what this
  machine can run. Nothing was changed."). An outcome whose project machine has reported no agents is refused with its own
  sentence, because the crew line's "leave crew out" does not fit a stage. No behaviour of the crew line changed.
- **Same rules as the page.** The pipeline is checked with `mcpPipelineSeen` (as `reet_send_pipeline_back` does), so a
  stale or missing `seen_updated_at` changes nothing, and so does the same call asked twice, since the service bumps the
  pipeline's `updated_at`. A YOLO outcome is refused with the other tools' sentence. A stage name the pipeline lacks is
  refused with the names it has. The stage index comes from the name; a split stage is left to the service, which
  refuses it. The service's own refusals (pathway, custom, split, done, archived) get " Nothing was changed." added.
  `latest` tries again when the outcome moved under it. It needs remote sessions on, like the other writes except
  stop, archive and the merge setting.
- **Answer.** The outcome in short, `applied`, a `note` and `stage`: the stage as `reet_get_factory_outcome` shows it
  (`name`, `agent`, `model`, `effort`, `tier`, `skills`, `state`, `in_hand` for the stage in hand) with
  `effort_not_offered` when the service dropped an effort the agent does not report. The note says so, and that the stage
  in hand takes the change when it next starts. The read already carried `effort_not_offered`, `choice`,
  `applied_effort` and the rest, so it was not changed.
- **Audit.** The existing `mcp-factory-control` event already names the tool; it now also carries `stage`, `agent`, `model`
  and `effort` for this tool. `web/src/lib/events.ts` labels it "changed who does a pipeline's stage".
- **Tool contract.** `mcp/src/server.ts` defines it and `internal/api/mcp_tools.json` was regenerated with
  `npm run export-tools`. There are now 58 tools. Tool counts in `internal/api/mcp_test.go`,
  `mcp/test/protocol.test.mjs` and `mcp/test/oauth.test.mjs` went from 57 to 58, and `docs/mcp.md` now says 58, with
  21 Factory tools (7 reads and 14 controls); its counts were already stale before this.
- **Wording of the crew switch.** The switch now also covers this tool, so its note in `web/src/lib/MCPAccess.svelte`,
  `docs/mcp.md`, `docs/factory.md` and the `chooseCrew` comment in `web/src/lib/api.ts` say so, and
  `web/tests/account-mcp.e2e.mjs` asserts the new note. Docs: tool tables in `docs/mcp.md` and `mcp/README.md`, the
  tools list and the crew section of `docs/factory.md`, and the YOLO paragraph.
- **A fix found while taking screenshots.** The stage panel's Agent line read "Claude Code· sonnet": Svelte trims the
  space at the start of an `{#if}` block. `StagePanel.svelte` now builds the string, so it reads "Claude Code · sonnet".

Checked.

- New tests in `internal/api/gaffer_factory_mcp_stage_test.go`, run before the change (the run failed, and stopped at
  a panic in one of them) and again with the permission check removed (that test failed): refused without the
  crew permission (and the Gaffer sentence names no switch); refused for no or an older `seen_updated_at` and for the
  same call twice, and without `confirm`; refused for an agent, model and effort the machine cannot take, with no change;
  a pending stage changes agent, model and effort and nothing else (the other stages, the pipeline, the saved crew are
  as they were) and Activity names the tool; the stage in hand keeps its running session, conversation and place;
  `effort_not_offered` is returned and recorded when the machine lists no efforts for the agent; refusals for a done
  stage, a stage the pipeline lacks, YOLO, a pathway, a split stage, an archived outcome, a done pipeline and no stage.
  `web/src/lib/events.test.mjs` has the audit label.
- `gofmt -l internal` is empty; `go vet ./internal/api/... ./internal/gaffer/...`, `go test ./internal/gaffer/...`
  and `go test ./internal/api/... -run 'MCP|Factory|Stage|Crew|WorkOrder'` pass; `cd mcp && npm test` passes (18 tests
  and the contract check); the web unit suite (including `theme.test.mjs`) and `svelte-check` pass; the
  `stage-edit` and `account-mcp` browser suites pass.

Not checked.

- No real MCP client, machine or Gaffer provider was used: the tests call the executor with fixture machines.
- Browser WebMCP and Gaffer's own tools list the tool but are always refused it (neither has the crew switch); they
  change a stage on the Factory page.
- The tool takes no Cline billing source (`provider`): a stage moved by it takes none, as the service sets it empty.
- `internal/api/builtin_skills/factory-contract` does not mention the tool; it is about work orders.

Left for later. Whether the tool should work with remote sessions off, as archive and the merge setting do, since it
starts nothing.

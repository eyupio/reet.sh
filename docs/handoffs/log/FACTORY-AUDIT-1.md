## FACTORY-AUDIT-1: the Factory's MCP tools are safe to retry, and a client the person allows can finish a pipeline (28 November 2026)

Why. An audit of the Factory and its MCP tools found six things: a merge approval that outlived a merge which failed to
start or was stopped; a move asked twice closing the next part of a split stage; three write tools that acted twice
when called twice; an agent at Ready to merge being told things by any management connection; no way for an MCP-only
operator to answer a stage agent or decide a delivery review, so work with criteria started over MCP stopped for good
in delivery review; and a list tool that read what it then threw away.

What changed.

- **Merge approval (A).** `internal/gaffer/outcome_orphans.go`: `StopFollowingOutcome` clears `MergeApproved` on every
  pipeline it stops. `internal/gaffer/outcome_runs.go`: a merge stage whose launch failed and is known to have started
  nothing clears it too. A launch that may have started (`UnsureRequest`) keeps it, so the session it started is still
  taken up as the existing tests expect. `retryPipeline` (`outcome_manage.go`) clears it by the same rule when the merge
  session a followed pipeline was in has ended. Tried again, the pipeline is back at Ready to merge.
- **Split stages (B).** `MovePipelinePartOn` in `internal/gaffer/outcome_manage.go` is `MovePipelineOn` with the part
  that was in hand; `MovePipelineOn` calls it with none. The page sends the part it showed (`moveGafferPipelineOn`
  in `web/src/lib/api.ts`, `PipelineChoices.svelte`) and its route passes it on; an older page that sends none still
  works. Over MCP, `reet_move_pipeline_on` takes `part` and is refused without it when the stage in hand is a part.
  Both reads give `part_in_hand`.
- **Retries (C).** `reet_start_outcome` requires `request_id`, in the schema and in the handler, and looks the request
  up before it reads the work order or asks whether the machine is online. `reet_send_pipeline_back` requires
  `seen_updated_at`, checked by `mcpPipelineSeen`, which `reet_approve_pipeline_merge` and the answer tool share.
  `addPipelinesOnce` says a title is already in the outcome instead of calling it a bad title (the page gets the same
  sentence).
- **Tell (D).** `reet_tell_pipeline_agent` is refused for a stored connection while the pipeline is in
  `ready_to_merge` or `delivery_review`. Gaffer's own tools and Browser WebMCP are not held back
  (`mcpAccess.inApp`, the rule the merge approval already used).
- **Decisions (E).** A new per-connection permission, `FactoryDecisions` (`factory_decisions` on `mcp_connections`,
  `factoryDecisions` in the API, **May answer stage agents and decide deliveries** in `web/src/lib/MCPAccess.svelte`),
  stored, shown and checked as `ApproveMerges` is: off by default, set only by `PATCH /api/v2/mcp/connections/{id}`
  from a signed-in browser, dropped when the connection is made read-only. Two tools need it:
    - `reet_answer_pipeline_agent` answers the approval or question first in line for the pipeline's stage agent,
      through `terminals.PermissionChat` and `terminals.AnswerQuestionChat`, the calls the session page's routes make.
      It answers only the id the read shows (`mcpWaiting`, which is `ApplyChatAttention` and `PendingQuestionChat`),
      never "for the session", and refuses to allow an approval the read marks truncated. Errors are worded by
      `terminalChatError`.
    - `reet_decide_delivery` calls `DecideDelivery`, the review card's own call, with the criteria revision, review
      revision, commit and statuses the client read, so every guard and the request-id replay are the page's.
  `reet_get_factory_outcome` gives a management connection `waiting` and `delivery_review`. `reet_check_work_order`,
  `reet_start_outcome` and `reet_add_pipelines` say in their note when criteria mean a delivery review.
  Gaffer is not offered either tool (`gafferToolOffered`) and is refused if it calls one.
- **List and schema (F).** `OutcomesInShort` reads outcomes without agent usage; `Outcomes` adds the usage to it.
  `reet_list_factory` uses the short read, filters by `outcome_id` and `state` before it pages, and both read tools
  point at `reet_list_events` with `source=gaffer` for watching. `antigravity` is gone from the start tool's agents.
  An approval asked again answers `applied: false`; an unknown pipeline key is named with the keys there are.
- `mcp/src/server.ts` holds the tool definitions; `internal/api/mcp_tools.json` is generated from it
  (`npm run export-tools` in `mcp/`). There are now 54 tools.

Decisions worth knowing.

- `reet_decide_delivery` has no `seen_updated_at`. Recording a decision changes `updated_at`, so that guard would turn
  an honest retry into "read it again" and defeat the request-id replay. Its guard is the revisions, commit and
  statuses.
- The state filter matches an outcome's own state or any of its pipelines' states.
- Browser WebMCP needs no switch for the two new tools, as for merges. Gaffer is kept out: its path to a decision is
  the outcome's **decisions by Gaffer** setting.

Checked.

- `go build ./...`, `go vet ./...`, and `go test ./internal/gaffer/... ./internal/api/... ./internal/store/...`: all
  pass.
- New tests: `TestAMergeApprovalDoesNotOutliveARefusedOrStoppedMerge` and
  `TestRetryingAMergeWhoseSessionEndedWaitsForApprovalAgain` (each fails without its clear),
  `TestMovingAPartOnTwiceDoesNotCloseTheNextPart`, `TestMoveOnFromThePageNamesThePart`, and in `internal/api/gaffer_factory_mcp_decide_test.go` the start
  request id and replay with the machine gone, the list filters, writes asked twice, the part needed to move on, tell
  refused while a decision waits, the permission and its switch, a delivery decision refused on an older review, and
  an approval and a question read and answered against a fake machine.
- `cd mcp && npm test` (contract matches, 18 tests) and `cd web && npm run check`.
- `web/tests/account-mcp.e2e.mjs` against a built UI, with a new case for the switch (off by default, switched by
  keyboard, a failed save not left looking made, its own permission) and its height at 390 and 320 px. With
  `REET_E2E_SHOTS=<folder>` the suite also saves the section at 1440x900 light and 390x844 dark; both were looked at.

Not checked.

- The other browser suites, and the page's Move on in a browser.
- An accepted delivery over MCP end to end. The API tests have no machine that reports a commit, so the test stops at
  the review-revision guard; acceptance itself is `DecideDelivery`, covered in `internal/gaffer`.
- No real agent and no real MCP client were used.

Left for later.

- A client sees 240 characters of an approval's command. Showing more would let it allow longer ones.

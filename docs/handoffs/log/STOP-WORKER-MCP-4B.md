## STOP-WORKER-MCP-4B: MCP stops the worker of a pipeline nothing follows (21 December 2026)

A follow-up to NOT-FOLLOWED-4B in [stage-4.md](../stage-4.md), chosen by the person on 21 December 2026, closing that
entry's last gap. The page shows a pipeline nothing follows whose session still runs as "Not followed", with **Follow
again** and **Stop the worker…**. MCP could follow it again (`reet_retry_pipeline`) but not stop the worker, and its reads
did not say whether a pipeline's session still ran, so a client could not tell "Not followed" from "Stopped".

- `reet_stop_pipeline_worker` (defined in `mcp/src/server.ts`, generated into `internal/api/mcp_tools.json`, run by
  `mcpStopPipelineWorker` in `internal/api/gaffer_factory_mcp_stop.go`) is the page's **Stop the worker**: it ends the
  session with the same `Broker.End` the sessions list and the page use (history kept, `removeHistory` false) and
  changes nothing else. The outcome is not touched.
- Its rule is a new account switch, **May stop Factory workers**, under Account → MCP access, Factory access, beside
  **May approve Factory merges** and off until the person turns it on (the person's choice). It is `stop_workers` on
  `mcp_access`, read into each management connection as `StopWorkers` and cleared on a read only or session connection
  as the other Factory switches are. Its migration adds the column off and, unlike the four older switches, copies
  nothing from the connections, which never had it. Backups copy the database, and the `REET_*` checklist does not apply.
- The tool also needs management scope, a writer account and `confirm=true`, and a `request_id` (32 lowercase hex,
  required). The same `request_id` asked again after its answer was lost answers `applied: false` with `session_id`
  and `terminal_state` (the session row's own state): it is read before the pipeline's state, since a stopped worker is
  no longer "Not followed", and it is found for any of the pipeline's sessions, on the outcome's machine or the one its
  session runs on. The end is sent again only while the machine has not answered it, as the broker's own retry does,
  so a late replay does not close views of a session that came back (a review finding). A `request_id` used for
  another session's end on the same machine is refused.
- Only a pipeline that is `unfollowed`, with a session whose state is running and no uncertain launch, is stopped (the
  page's `unwatched`). A followed pipeline, one not sure it started (pointed to `reet_check_pipeline_launch`) and one
  whose session has ended or gone are refused with nothing stopped (the person's choice for the ended case).
- Person's choices: it is allowed on a YOLO outcome, since it starts and approves nothing, as `reet_stop_outcome` is;
  Browser WebMCP needs no switch, as for merges; Gaffer is not offered the tool (`gafferToolOffered`).
- `reet_get_factory_outcome` now gives each pipeline with a session `session_state` (`running`, `ended` or `gone`),
  which that read already worked out. `needs`, `needs_you` and `progress` are unchanged, and the list has no
  `session_state`, since it does not read each session (the person's choice).
- A stop is recorded in Activity as an `mcp-factory-control` event, worded "stopped a pipeline's worker".
- Account → MCP access shows the switch with a hint, saved with the others as they are.
- `docs/mcp.md` (eighteen controls, five Factory switches), `docs/factory.md`, `docs/roadmap.md` and the
  factory-controller skill say so.

Tests: `TestFactoryMCPStopsTheWorkerOfAPipelineNothingFollows` in `internal/api/gaffer_factory_mcp_stop_test.go`. It
reads `session_state`, is refused with the switch off, without `confirm` and without a `request_id`, refused for a
followed pipeline (over Browser WebMCP, with no switch) and for a launch not sure it started, with both sessions still
running; then stops the worker on a YOLO outcome (end requested under that `request_id`, the other session untouched,
the outcome's revision unchanged, the Activity event recorded once); the same `request_id` again answers
`applied: false` and records nothing more; the same `request_id` for another worker is refused, leaving it running;
a new one is refused as already ended and asks the machine nothing; Gaffer is not offered the tool. Without the change
it fails at each of: the tool not dispatched, the switch check, `confirm`, `session_state`, the lost-answer replay and
the "Not followed" check (each taken out in turn). The store tests now cover the fifth switch, and the migration tests
fail without the migration leaving `stop_workers` out of the copy ("no such column: c.stop_workers"). The
`account-mcp` browser suite checks the switch at 1440 light and 390 dark (unchecked, its description, saved with the
others, 44 px on the phone). The tool counts in `internal/api/mcp_test.go` and `mcp/test` are now 68.

An independent reviewer (Codex was at its usage limit) found no permission weakening. Fixed from it: the late
replay above, a replay after the pipeline moved to another session, and the answer's state field renamed from
`session_state` to `terminal_state`, since it holds the session row's state, not the read's running, ended or gone.
Answered, not changed: a page loaded before this change that saves another Factory switch turns this one off, which
fails closed, as when the earlier switches were added.

**Not done:** No real machine: the end is checked to be requested and recorded, not delivered to a peer (the broker's
own tests cover that). Between the check and the end, a pipeline could be followed again; the page has the same window.
No microVM code changed.

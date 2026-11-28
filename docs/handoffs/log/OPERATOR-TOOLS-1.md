## OPERATOR-TOOLS-1: an MCP client can see which machines are up and what needs the person (28 November 2026)

Why. An agent working only through reet's MCP tools, during an incident, could not see which machines were up, missed
that a pipeline needed the person, could not read a whole handover, and was offered skills for the word "find".
Everything added to MCP here reads. Nothing starts, runs, changes or approves anything on a machine. It builds on
FACTORY-AUDIT-1.

What changed.

- **Machines.** `reet_list_machines` (`internal/api/mcp_machines.go`) lists the account's enrolled machines from what
  the Machines page reads: `SyncAgentsFor`, the capabilities each last reported (`RemoteCapabilitiesFor`) and the health
  hub (`healthHub.Status`, the source of `GET /api/v2/machines/health`). A row has `online`, `locked`, `paused`,
  `terminal_access`, the build, `last_seen`, `live_sessions` and, when the hub holds a report, `health`. It is offered
  to every connection, a read-only account included, as the page is. `live_sessions` comes from `TerminalSessionsFor`,
  which gives a read-only account none.
- **Needs you.** `mcpNeeds` in `internal/api/gaffer_factory_mcp.go` says in a few words why a pipeline waits:
  `ready_to_merge`, `delivery_review`, `failed` (with the pipeline's note), a goal in `needs_user` or `limit` (with its note), a goal waiting on its agent,
  or a decision Gaffer failed to take for the stage in hand. `reet_list_factory` puts it on each pipeline as `needs`
  and sets `needs_you` on the outcome. The list reads every goal in one query (`GafferGoalsFor`, in `mcpGoals`), so it
  makes no read per pipeline. `reet_get_factory_outcome` says the same, and also when `waiting` holds an approval or a
  question the goal has not yet been marked for.
- **Progress.** `mcpProgress` gives `working`, `waiting_for_you`, `finished` or `stopped` from the pipelines' states,
  on list rows, on the outcome's read and on the short outcome a control answers with. The stored `state` is not
  renamed; both tool descriptions say what `settled` means.
- **Whole handover.** `reet_get_factory_outcome` takes `handover_stage` with `pipeline` and answers with `handovers`,
  the whole note of that stage (or of each part of a split stage), cut only at the response limit with `truncated`.
  A read-only connection is refused, by the rule the clipped note already had (`full`).
- **Time and size.** Every Factory read carries `read_at`, added once in `executeMCPFactory`; `reet_list_machines`
  carries it too. The outcome's read clips `objective` to the list's 200 bytes unless `full_objective` is true.
- **Environments.** `reet_list_environments` sorts most recently seen first, takes `seen_within_days`, and with
  `compact` gives `content.skillCount` for `content.skills`. Both servers do it: `internal/api/mcp_server.go` and the
  stdio one in `mcp/src/server.ts`. Nothing is deleted.
- **Skill recommendations.** `internal/skillbuddy/recommend.go`: a short list of task words that name no topic
  ("find", "check", "write" and the like) is ignored, and each shared word scores two (three in the name), so a skill
  sharing several words ranks above one sharing a single word; one word outside the name is still not enough.
  `buddyCatalogue` (`internal/api/skill_buddy.go`) reads `LibraryViewFor`, the Skills page's one copy per name, in
  place of `LibraryFor`, so a machine's copy of a linked skill is not recommended beside it.
- **Machine offline.** A new kind, `machine_offline`, in `internal/notify/notify.go`, with `TplMachineOffline` in
  `internal/mail/templates.go`. `privateControl` calls `machineDisconnected` when a machine's connection ends
  (`internal/api/machine_offline.go`), which looks again after ten minutes: `machineStillOffline` tells the owner
  unless the machine is connected again, paused, removed or had terminal access off, a later disconnection replaced
  this one, or the owner was told about this machine within the hour.
- There are now 56 tools (55 when this was written; `reet_list_crew_options` landed on main beside it). `mcp/src/server.ts` holds the definitions and `internal/api/mcp_tools.json` is generated
  from it (`npm run export-tools` in `mcp/`).

Decisions worth knowing.

- `needs` does not name a stage whose session has ended. The page works that out from each session's state, which is
  the per-pipeline read FACTORY-AUDIT-1 took out of the list. The pipeline's own `state` and `note` still say it in
  `reet_get_factory_outcome`.
- A failed pipeline has `needs` (`failed: ` and its note), as the page lists it under what waits, so its outcome
  reads `waiting_for_you`, also while other pipelines run and for as long as it stays failed: a person tries it
  again or stops following. `stopped` is left for outcomes whose unfinished pipelines were stopped or cancelled.
- A failed Gaffer decision is named only while the goal still needs the person: the decision stays in the record
  after the person has dealt with it.
- The environment order changed for every caller of the tool, with no `sort` argument. No test relied on the old
  order (by name).
- The offline timer and the "told within the hour" record are in memory. A controller restart forgets them, which is
  also what keeps a machine that was offline before the restart from being reported until it has connected again.
- `reet_list_machines` is hosted only. The stdio server run against a plain API token says it needs a scoped
  connection, as the Factory tools do.
- The matcher still does not stem words: "systems" does not match "system".

Checked.

- `go build ./...`, `go vet ./...` and
  `go test ./internal/gaffer/... ./internal/api/... ./internal/store/... ./internal/skillbuddy/... ./internal/notify/... ./internal/mail/...`:
  all pass.
- `cd mcp && npm test`: the contract matches and 18 tests pass.
- New tests, each failing without its change: `TestMCPListMachinesSaysWhichMachinesAreUp` (over a real read-only
  connection), `TestMCPListEnvironmentsNewestFirstRecentAndCompact`, in
  `internal/api/gaffer_factory_mcp_needs_test.go` the needs, progress, whole handover and read time with clipped
  objective, `TestSkillBuddyRecommendsOneCopyOfASkillHeldTwice`, `TestAMachineLeftOfflineIsReportedToItsOwnerOnce`,
  and in `internal/skillbuddy` `TestAnIncidentTaskIsMatchedOnItsTopicNotOnTheWordFind`, with the incident sentence.

Not checked.

- No real MCP client, machine or mail server was used. The offline notice was tested by calling the check directly,
  not by waiting ten minutes on a dropped connection.
- The web UI was not touched or run. The Notifications page builds its groups from the catalogue, so the new kind
  should appear under **Machines**; nobody looked.
- The browser suites.

Left for later.

- A count of open sessions in SQL: `live_sessions` reads the 100 sessions the Sessions page lists.

**A test that failed at random, found while this was being landed**

`TestAWorktreeAFactoryPipelineWorksInIsNotRemoved` (`internal/api/terminal_worktree_test.go`) failed about one loaded
run in eight with "That outcome changed. Reload it before trying again", and never alone in 60 runs. It puts an outcome
straight into the store and later writes it on the revision it was created with. The outcome supervisor
(`startOutcomeSupervisor`, `internal/gaffer/outcome_runs.go`) runs its first pass when the test's server starts and can
write the same outcome in between, which moves the revision. A request also wakes the supervisor, so reading the
revision once just before the write was not enough: that version failed again on the second loaded run. That is the
controller doing its job, so the test now does what any writer of an outcome does when it loses: it reads the outcome
again and tries again (up to 20 times, and fails on any other error). This is the failure seen once, unnamed, while
ACCESS-AUDIT-1 was being written.

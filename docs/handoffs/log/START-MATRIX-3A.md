## START-MATRIX-3A: Replay the same start through every route and record where they differ (19 December 2026)

This is the first item of stage 3A in [the roadmap](../../roadmap.md). It records behaviour and changes none.

`internal/api/start_matrix_test.go` sends three requests through each route that can start them:

- a direct session, through Start an agent and Gaffer's own tool;
- a two-stage delivery with criteria and a crew line, through New Factory outcome's HTTP routes and the MCP check and start, with the
  connection's crew switch off and on;
- a continuation, through New Factory outcome's add and `reet_add_pipelines`.

For each route the test compares what was saved, what the Factory loop asked the starter for, and the create the machine received. The
fixture behind this is `launchAPIPeer`, split out of `launchAPIFixture`. It attaches the recording peer to a server that also has
Gaffer's providers, so an outcome's first stage really launches through the loop and the broker. The tests found no difference that
was not already known.

The findings are in [start-matrix.md](../start-matrix.md):

- The direct and Factory launches matched.
- Every route that takes a request ID answered a retry with what it had already started.
- Eleven differences are pinned in the tests or found by reading the code. The main ones: Gaffer's tool launches twice on a retry and
  ignores the starred default; MCP starts take fixed limits of 12 reviews and 24 hours; MCP ignores a pasted crew without the switch;
  New Factory outcome's check shows only skills; its create skips the agent check the MCP start makes; and the MCP check says `ok`
  for Tell and Send back sections that every MCP start refuses.

Each finding names the slice that should resolve it: 3A-2, 3A-3 or 3B.

**Checked:** `go vet ./internal/api`, and `go test -race` of the matrix and the start tests around it, three times.

**Not done:** no real agents, machines, providers or VMs were used. Browser-only resolution is described from the code, not run.
Templates, pathways and Desk panes were not replayed. Checkpoint B's failure cases are not run. No microVM code was touched. 1A's and
1B's reader checks, stage 2's fourth item and checkpoint A stay open.

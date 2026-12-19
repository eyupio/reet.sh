## RESOLVE-DIRECT-3B: Move Start an agent onto the shared session resolution (19 December 2026)

The second route of stage 3B in [the roadmap](../../roadmap.md). `terminalCreate` (`POST /api/v2/terminal/sessions`) now resolves
its start through `resolveSessionStart`, as Gaffer's tool does since RESOLVE-GAFFER-3B. The handler's own copies of the steps are
gone: the destroyed-VM refusal, the project check (skipped for a resend already recorded) and the worktree. Nothing it answers changes:

- a destroyed VM is still `409 vm_destroyed`;
- a project refusal still goes through `terminalCreateError`;
- the route still asks for no starred default, because the browser shows the star and sends what the person left on screen.

The steps only this route has stay in the handler, after the shared resolution and before the VM is woken: other projects (`with`) and
the desk pane.

The comparison that came first is `TestStartMatrixDirectSession`. Before the move, the shared resolution of Start an agent's request
already matched the create the route sent. It still does, and the route's own tests are unchanged.

**Checked:** `go vet ./internal/api`. `go test -race` of the api tests for terminal starts, projects, VMs, worktrees, desks, the backlog,
selection runs, Gaffer and the matrix.

**Not done:** Factory and MCP routes are not moved. No microVM code was touched. No real agent or machine was used.

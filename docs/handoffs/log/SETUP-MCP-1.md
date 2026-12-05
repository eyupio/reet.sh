## SETUP-MCP-1: agents can list saved setups, compare one with machines and read a setup copy over MCP (5 December 2026)

Why. Saved setups, their comparison and copies could only be seen on the Setups page. An agent asked about drift between
machines had nothing to read. Three read tools now answer it, without the text of any file.

What changed.

- `internal/api/mcp_setups.go` (new): `reet_list_setups` (saved setups with files, how each machine stood, machines never
  compared, and the profiles), `reet_compare_setup` and `reet_get_setup_copy`.
  - Compare calls `reviewSetup` on the whole saved setup, so it records the answer with `SetSavedSetupMachinesFor`, as the
    Setups page does for a review of every file. It puts nothing in `setupReads`, so no copy can be started from it.
  - It answers machine id, name, state (`same`, `differs`, `left_out`), code and reason, and each file's agent, kind,
    name, state and field names. No diff line, fingerprint, destination path or text. More than 100 `machine_ids` is
    refused. Another person's setup or copy answers "doesn't exist".
  - Get copy answers the newest copy or one by `copy_id`: source host, state, and each member's state, code and whether
    it was undone. No journal, fingerprint or text. `copy: null` when there has been none.
- `mcp/src/server.ts`: the three tools, declared read-only like `list_machines` and answering "needs a scoped
  connection" on the stdio package without a reet server. `internal/api/mcp_tools.json` regenerated with
  `npm run export-tools`. `internal/api/mcp_server.go` routes them and hides them from viewers, as the terminal is.
- `internal/api/gaffer_tools.go`: Gaffer groups them with the machine reads.
- Tool count 59 to 62 (read-only connections 22 to 25; viewers still 11) in `mcp_test.go`, `protocol.test.mjs`,
  `oauth.test.mjs` and `docs/mcp.md`, which also has a Setups section. `mcp/README.md` has the table row.

Checked.

- New tests in `internal/api/mcp_operator_test.go` and `internal/api/mcp_setups_test.go` failed first with `unknown tool`,
  and pass now: list without text or paths, compare (states, fields, the answers carry no text, path, diff line or fingerprint, no held read, rows recorded, narrowing,
  another person's setup, 101 machines), copy (newest, by id, another person's).
- `go build ./... && go vet ./...`, `go test ./internal/api -count=1`, `go build -o /dev/null ./mcp/test/fixture` and
  `cd mcp && npm test`.

Not checked.

- Compare was tried against test peers only, not between real machines.
- A compare of many slow machines waits up to the plan timeout for each (eight at a time), and an MCP client may time
  out before it answers; the rows are still recorded for the machines that answered.
- The tool answers are not declared in `mcp/src/output.ts`, so a client gets a loose object schema for them.

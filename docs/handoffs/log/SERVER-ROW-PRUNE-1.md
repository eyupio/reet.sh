## SERVER-ROW-PRUNE-1: empty `reet-server` reports are pruned after a day unless an administrator says otherwise (5 December 2026)

Why. A server in a container names its report after the container's hostname, which changes on every restart, so each
restart left a new empty `reet-server` row behind. The prune that clears them only ran once an administrator had set
`prune_server_environments_days`, and nothing set it, so the rows piled up.

What changed.

- `(*Store).ServerPruneDays` (`internal/store/store_tidy.go`) returns the stored days, or 1 when the setting was never
  set. A stored `0` stays `0` (off), so an administrator who had turned pruning off keeps it off. `autoPruneServerEnvironments`
  uses it, so each heartbeat prunes empty reports last seen over a day ago.
- A report that still lists a skill is never pruned (unchanged). The server reports once a minute, so a day never
  removes a live row.
- An instance whose Admin settings were saved before this change has `0` stored (the form sent 0 with every save), so
  it keeps its reports until an administrator sets a number of days.
- The admin status read (`internal/api/admin_settings.go`) returns the same value, so the form shows 1 until someone
  changes it. The field's label and placeholder in `AdminSettings.svelte` and `docs/mcp.md` say the new default and that
  0 keeps the reports.
- No other reader of the setting assumed "unset means off"; no MCP tool, test or other doc stated the old default.

Checked.

- `TestServerReportsArePrunedAfterADayUnlessTurnedOff` (unset, `0`, `7`; a busy report with a skill in each) failed
  with the old row left behind for the unset case, and passes. The whole `internal/store` package and
  `go test ./internal/api -run 'Prune|AdminSettings|Admin'` pass.

Not checked.

- Not tried against a real container restart.
- Rows that already exist are pruned on the next heartbeat after the upgrade; a stable name for the server's own row
  was not built (`REET_ENV` still pins the name).

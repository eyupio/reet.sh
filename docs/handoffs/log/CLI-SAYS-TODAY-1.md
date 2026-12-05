## CLI-SAYS-TODAY-1: the CLI describes following the library and lists every agent and setup command (5 December 2026)

Why. The CLI still described the retired plan-and-approve engine: turning on `reet agent allow-apply` said "Plans you
approve in the web UI can now change this machine's skills", though a connected machine now follows the library. Several
`reet setup` sentences said backup, restore, profile sync and remote deletion were not implemented, when all exist. The
home screen and `docs/cli-reference.md` listed only a few of the agent and setup commands, so most could not be found
there.

What changed.

- `internal/scan/agent_apply.go` and `agent.go`: the allow-apply help, its on and off replies, the `--allow-apply` flag
  text and the enrol hint now say the machine follows your library (Active skills installed, Archived and Deleted ones
  removed, with a backup). The leads "Remote apply enabled locally" and "Remote apply enabled: %t" are unchanged.
- `internal/setup`: the component, snapshot, profile, remote, policy and inventory sentences no longer say a working
  feature is missing. `reet setup verify` usage now shows `--machine NAME`, which it already accepted.
- `internal/cliui/commands.go`: new children for `agent` (run, start, stop, restart, allow-apply, restore, lock,
  follow-moves, terminal, service, set-server, skill import) and `setup` (inspect, verify, journals, health, fetch,
  remote, prune, support). Entries that could change a consent, lock, service or remote carry their read-only form in
  `Args` (`status`, `--list`, `remote list`), because home runs `Args` as written.
- `docs/cli-reference.md` regenerated.

Checked.

- `TestAgentAllowApplyToggle` and `TestNewCatalogueEntriesOnlyRead` failed first, and pass.
- `go build ./...`, `go vet ./...`, and `go test ./internal/scan ./internal/setup ./internal/cliui -count=1` pass.
- Each listed command and flag was read in its parser: `agent restore --list`, `agent lock status`,
  `agent follow-moves status`, `agent terminal status`, `agent service status|install|uninstall`,
  `agent allow-apply on|off|status` and `setup remote list|test|delete|prune` all exist.

Not checked.

- `reet setup restore` usage is untouched (another change edits it); it also lacks `--machine NAME`.
- Other sentences in README.md ("not synced to an account") and `cli.go` ("declared only, no export implemented") are
  left for the docs task.

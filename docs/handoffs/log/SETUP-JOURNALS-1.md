## SETUP-JOURNALS-1: a half-finished setup undo can be finished, and old restore journals are cleared (5 December 2026)

Why. An undo that failed part way left its journal in `rollback_failed`, and the next undo refused with "the restore
journal is rollback_failed", so files stayed half put back with no way to finish. Journals and their `.bak` copies were
also never removed.

What changed.

- `internal/setup/rollback.go`: `rollbackJournal` accepts a `rollback_failed` journal and skips actions already
  `rolled_back`, in its checks and in its loop. `rollbackFailure` keeps the failed action's own state (`created` or
  `replaced`) and records only its error and the journal state.
- `internal/setup/prune.go`: new `PruneRestoreJournals(dir, olderThan, apply)` removes journals in `rolled_back`, and
  `completed` or `failed` ones that finished more than `olderThan` ago, each with its `.bak` copies. A
  `rollback_failed` journal is never removed. The prune result gains a `journals` list.
- `internal/setup/cli.go`: `reet setup prune --journals-older-than DAYS` (0, the default, leaves journals alone);
  `--keep` is optional when it is given.
- `internal/terminalagent/conn_setup.go`: after a successful `apply` the machine calls
  `PruneRestoreJournals(journals, 90*24*time.Hour, true)` and ignores its error.
- `internal/api/setup_fleet.go`, `web/src/lib/fleetSetup.ts`: an undo answered `write_failed` or `damaged` becomes
  `502 setup_undo_incomplete`: "Some files on that machine could not be put back. Press Undo again to finish. If it
  keeps failing, run reet setup journals there."

Checked.

- New `TestRollbackCanBeFinishedAfterItFailedPartWay`, `TestPruneRestoreJournalsRemovesUndoneAndOldOnes` and
  `TestSetupFleetUndoThatStopsPartWayCanBePressedAgain`; all three failed before the change and pass now. The web
  error-code test gains the new code.
- `go test ./internal/setup ./internal/terminalagent ./internal/api`, `go build ./...`, `go vet`, `npm run check`.

Not checked.

- The write failure in the rollback test is a symlinked directory, not a read-only one, because the suite may run as
  root. Other causes of a failed write were not tried.
- A journal written by an older release whose failed action is already `rollback_failed` still refuses to undo; only
  journals written from now on can be finished.
- The connector's housekeeping after an apply has no test of its own.
- No real machine was undone through the web page.

## SETUP-REVIEW-1: fixes from the review of the setups work (5 December 2026)

Why. A review of the whole setups branch found places where the product did not do what it says. This entry fixes them
in one change. One finding is left as it is on purpose: the controller does not compare again by itself after a copy
from a saved setup.

What changed.

- Undo after a merged restore (`internal/setup/restore_apply.go`, `rollback.go`). A journal action now records
  `merged`. `RollbackRestore` no longer compares a merged action with the snapshot's own content, which a merged file
  never equals; the journal's digests still guard it. `reet setup rollback --last SNAPSHOT` and `--journal FILE
  SNAPSHOT` work after `--on-conflict merge`.
- Two items, one file (`internal/setup/fleet.go`). An item takes the file of the other extension (`opencode.json` or
  `opencode.jsonc`) only when no other item of the copy names that file exactly, so a copy that carries both writes
  each to its own name. Should two items still resolve to one file, the later one is `blocked` with reason
  `no_location` rather than dropped. No protocol feature was added.
- A merged MCP server keeps its own fields (`mergeConflict`). For a server on both sides the destination's declaration
  is the base and the saved fields go over it.
- A machine's housekeeping after a copy (`internal/setup/prune.go`, `internal/terminalagent/conn_setup.go`).
  `PruneRestoreJournals` takes a label prefix; the connector passes `fleet-`, so the journals of `reet setup restore`
  in the same folder stay. `reet setup prune --journals-older-than` passes none and covers all journals as before. A
  `failed` journal with an action in `rollback_failed` is never removed, by either caller. `docs/fleet-setup.md` says a
  machine keeps a copy's undo files for 90 days, and the `setup_no_journal` sentence (API and web) says so too.
- A read with nothing but files too large to send is refused as `too_large` again (`413 setup_too_large`); `nothing`
  with a file name is for a read where a file could not be read or followed.
- Abandon and the 24-hour expiry keep a failed member's `connection_lost` or `timed_out` code
  (`internal/store/store_setup_batches.go`). The member is `skipped`, and the web's note for a skipped member with
  those codes tells the person to look for the journal on the machine.
- The undo carries on from a stop between a file write and the journal write (`rollback.go`): a `replaced` action
  whose file already hashes to its rollback copy, or a `created` action whose file is already gone, is marked
  `rolled_back`. `reet setup rollback --last` also finds a `rollback_failed` journal (`journal_list.go`).
- `web/src/lib/FleetSetup.svelte`: changing **Copy from** clears the machines the dialog was opened for, so the next
  review covers every machine. With one machine and no saved setup the dialog now shows **Copy from** and **Read
  setup**, so that machine's setup can be read and saved; the review says `Connect another machine to copy this setup
  to it. You can still save it.` With no machine it says `Connect a machine to read its setup.`
- An account keeps up to 50 saved setups (`store.SavedSetupMax`, `ErrSavedSetupLimit`, `409 setup_saved_limit`, "You
  have 50 saved setups. Delete one to save another."). Saving over an existing one is always allowed.
- A Skip that finds the copy had finished on the machine is audited as `setup-batch-landed`, with the same fields.
- Wording: the changelog fragment on key order says what is true (objects inside a list are still written with sorted
  keys); the note on `fleetLooksLikeCredential`; `SETUP-MCP-1.md`; a test variable in `mcp_setups_test.go`.

Checked.

- Each fix has a test that failed before it: `TestRollbackRestoreUndoesAMergedRestore`,
  `TestPlanFleetGivesTwoItemsTwoDestinations`, `TestPlanFleetBlocksAnItemWhoseDestinationIsTaken`,
  `TestApplyRestorePlanMergeKeepsAServersOwnFields`, `TestPruneRestoreJournalsKeepsOtherLabelsAndUnfinishedFailures`,
  `TestSetupFleetApplyClearsOnlyOldFleetJournals`, `TestSetupFleetReadWithOnlyALargeFileRefusesAsTooLarge`,
  `TestEndingASetupBatchKeepsACodeThatSaysTheCopyMayHaveLanded`, `TestRollbackCarriesOnWhenAFileIsAlreadyPutBack`,
  `TestRollbackLastFindsAnUndoThatStoppedPartWay`, `TestSavedSetupsAreCappedPerAccount`,
  `TestSetupSavedRefusesANewSetupPastFifty`, `TestSetupFleetSkipThatFindsALandedCopyIsAuditedAsLanded`, two sentences
  in `web/src/lib/fleetSetup.test.mjs`, and browser checks in `web/tests/setups.e2e.mjs` (source change) and
  `web/tests/fleet-setup.e2e.mjs` (`one machine`, 390 px and desktop).
- `go build ./...`, `go vet ./...`, `go test ./internal/setup ./internal/store ./internal/terminalagent
  ./internal/terminalproto ./internal/setuprun`, `go test ./internal/api` (whole, once), `npm run check`, and the
  browser suites `fleet-setup`, `setups` and `phone-zoom` against a built UI.

Not checked.

- Nothing was tried between real machines or with an installed agent. Whether OpenCode reads `opencode.json` beside
  `opencode.jsonc` the way the source machine's pair was read is not known here.
- The `blocked` path for two items on one file is tested on the helper only; no arrangement of real locations that
  reaches it was found.
- The one-machine check ran in the light theme only; dark was not opened.
- The resumed apply (`--resume`) of a journal with a merged action was not looked at.

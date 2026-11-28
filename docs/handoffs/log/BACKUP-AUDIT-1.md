## BACKUP-AUDIT-1: A backup that reached nowhere is a failure somebody hears about, and an off-site restore has time to finish (2026-11-28)

Stage 1 of the fixes from the whole-repo audit of 28 November 2026: backups and data safety.

**What changed**

- `internal/backup/service.go`: a run whose copy reached no destination that was meant to take it is recorded as
  `failed` with the reason, not `succeeded`. The copy is still kept here and returned. `OnScheduledFailure` is told of
  every scheduled run that fails this way or any other; `cmd/reet/main.go` turns that into the new staff notification
  `staff_backup_failed` (`internal/notify`, mail template `backup_failed`), keyed by day so a failing schedule sends
  one a day. A person's own shelf copy does not notify: its failure shows on their Backups page.
- The next scheduled run is written before a run starts (`store.SetBackupNextAt`), so a run that kills the process is
  not run again at every start.
- `internal/backup/remote_object.go`: a fetch from a destination gets `uploadTimeout` of the object's size, not a flat
  60 seconds, and a destination that could not be listed or did not hand the copy over is returned as that error, by
  name. `os.ErrNotExist` is now only "no destination has it". `RestoreInstance` no longer wraps the download in its
  one-minute limit; the minute now covers the checks after it.
- `internal/store/store.go`: `Open` refuses a database whose `user_version` is above `SchemaVersion`, the check restore
  and import already made for copies.
- `cmd/reet/main.go`: `serve` waits for `Shutdown` to return, so the store is not closed under requests in flight.
- `internal/lifecycle/backup.go`: `reet upgrade` keeps the newest three pre-upgrade database copies.

**Checked**

- New tests: `TestAScheduledCopyThatReachesNoDestinationIsAFailureSomebodyIsToldOf`,
  `TestACopyADestinationHoldsButCannotGiveIsNotCalledMissing`, `TestOpenRefusesADatabaseANewerReleaseWrote`,
  `TestAnUpgradeKeepsOnlyTheNewestFewDatabaseCopies`. The store test fails without the change; the others do not
  compile without it.
- `go build ./...`, `go vet` on the touched packages, and `go test` for `internal/backup`, `internal/lifecycle`,
  `internal/notify`, `internal/mail`, `internal/store`, `internal/api` and `cmd`.

**Not checked, and left on purpose**

- No run against a real object store or a slow line; the allowance is the upload's, which was sized for 1 Mbit/s.
- The 512 MiB ceiling on one copy stands (`internal/sealed/archive.go`). Sealing from file to file is the real fix and
  is not in this change; what changed is that hitting the ceiling is now a failure the administrators are told of.
- `reet.db.before-restore-*` and `reet.db.before-import-*` are not pruned: each is the database a person chose to
  replace, and removing it is their call.
- The shutdown wait has no test; it is three lines around `http.Server.Shutdown`.
- The notification's wiring in `cmd/reet/main.go` is not driven by a test; the hook and the catalogue entry are.

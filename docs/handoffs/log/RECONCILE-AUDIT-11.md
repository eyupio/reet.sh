## RECONCILE-AUDIT-11: an update of reet's own unedited copy leaves no backup behind (5 December 2026)

Why. Every update of a skill moved the copy reet had installed, unchanged, into a dated folder under `.reet-backups`, so
a machine whose library changes often gathered one backup per update of copies the library already holds (A-10).

What changed.

- `activeSkill` (`internal/scan/reconcile.go`): when a new copy is staged and the copy present reads as the revision reet
  last installed there (`hadPrev && was.is(prev)`), it is not backed up. After the folder and `movable` checks it is
  moved with `moveEntry` into a new `.reet-private-old-*` folder beside the staging folder and recorded in `moved` with
  `own: true`. Once the install succeeds that folder is removed. An edited, unreadable or unknown copy, and any copy in
  a linked folder, is backed up exactly as before.
- `movedCopy.own` is new. `firstBackup` skips own copies, so the entry names no backup for them.
- `failInstall` puts an own copy back as it does a backup and then removes its empty private folder. If it cannot be put
  back (the path was taken, or the folder moved), the private folder is removed and the detail says reet's copy is
  installed again next time: it holds no one's work.
- `movable(p, name)` is the "holds a managed folder" guard taken out of `backup`, now used by `backup` and the set-aside.
- If removing the private folder after the install fails (`removeSetAside`, a variable tests replace), the install still
  counts and nothing is reported. If reet stops between the set-aside and the install, the next pass's `clearStaging`
  removes the `.reet-private-old-*` folder (it removes every `.reet-private-*` beside a managed folder) and the skill,
  now missing, is installed again.
- `TestReconcileReplacesEditedCopy`: the update of beta, reet's own older revision, now expects no backup
  (`update.Backup != ""` fails it) instead of `~/.agents/.reet-backups/2026-11-18/.agents-beta`.

Checked.

- New `TestReconcileUpdateLeavesNoBackupOfReetsOwnCopy` and `TestReconcileUpdateStandsWhenReetsSetAsideCopyStays` failed
  with Backup `~/.agents/.reet-backups/2026-11-18/.agents-beta` before the change and pass after.
  `TestReconcileInstallsAgainAfterStoppingWithReetsCopySetAside` passed before and after (`clearStaging` already
  covered it); it stays as a guard.
- `TestReconcilePutsTheCopyBackWhenTheInstallFails` (whose copy is reet's own, so it now takes the set-aside path) and
  `TestReconcilePutBackNeverReplacesWhatAppearsAtTheOriginalPath` pass unchanged.
- `go build ./... && go vet ./...`, `gofmt -l internal/scan`,
  `go test ./internal/scan -run 'Reconcile|AgentCycle|SkillsEndToEnd' -count=1` and `go test ./internal/scan -count=1`.

Not checked.

- A copy that matches reet's revision apart from files the digest ignores (`.DS_Store`, `__pycache__`) counts as reet's
  own, so those files go with it rather than into a backup.
- The copy is read once before it is moved, as before; an edit saved in the moment between the read and the move is not
  kept.
- With no room to report a backup, an update still waits as before, though an own copy no longer makes a backup.

Follow-up in the same pull request. The "reet's own, unedited" decision used the digest read when the folder was
listed, before the bundle was fetched, so a change made during the fetch was set aside and deleted with no backup.
After `setAside` moves the copy, `activeSkill` now reads the moved copy afresh (`readAgain`, no cache). A copy that no
longer reads as the previous revision is moved into the normal dated backup with `backupSkillFrom` (the place, name and
index record `backup` would have used) and reported `edited` with it, exactly as an edited copy is; if that backup
cannot be made, the copy is put back and the install fails as for any failed backup. A copy that still reads as reet's
(or a link, which holds no one's files) keeps the no-backup path. The "Not checked" point about an edit saved between
the read and the move no longer stands. `TestReconcileBacksUpAnEditMadeWhileTheUpdateWasFetched` failed first
(`installed`, no backup) and passes; `TestReconcilePutsBackAnEditMadeDuringTheFetchThatCannotBeBackedUp` failed first
(`installed`) and passes.

Second follow-up. When an edit made during the fetch can go neither into a backup nor back where it was (the backups
folder cannot be made and the name was taken meanwhile), the private folder that holds it is renamed from
`.reet-private-old-*` to `.reet-kept-*` before the put-back is tried, so the next pass's clean-up of `.reet-private-*`
does not remove someone's work; the failure names that folder. `TestReconcileKeepsAnEditThatCanGoNowhere` covers it.

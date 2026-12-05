## BACKUP-KEEPS-STATUS-1: a JSON restore keeps Archived skills Archived and says what it leaves out (5 December 2026)

Why. The JSON backup wrote each skill's status but a restore ignored it, so every Archived skill came back Active. It
also let in a second skill of a name the library already had, which made a twin item, and the Tools page called the file
a "personal library backup" although it holds no skill files.

What changed.

- `RestoreSnapshotFor` (`internal/store/store_users.go`) now returns the ids it left out. A skill whose name the library
  already holds under another source is skipped (`linkedSkillNameFree`, the check Add uses); one already on the shelf is
  the same skill and goes through. A status of `active` or `archived` is applied through `shelfStageStatusTx`, dated
  `SkillGrace` ago so the undo window does not show a restored Archived skill as Active. A missing or unknown status
  leaves the library's own alone, so a backup written before this change cannot reactivate anything.
- `POST /api/restore` answers `{"restored": n, "skipped": [...]}`; the backup service's restore counts the same way.
- The Tools page says `Restored N skills` and names any it left out, and describes the JSON export as a list of skills
  without files (`web/src/lib/restoreNotice.ts`). README's sentence about it follows.

Checked. New tests in `internal/store/store_users_restore_test.go`, `TestRestoreSaysWhichSkillsItLeftOut` and
`web/src/lib/restoreNotice.test.mjs`; each failed first for the reasons above.

Not checked. Not a backup with files: a later change adds an export that holds them.

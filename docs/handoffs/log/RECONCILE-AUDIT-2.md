## RECONCILE-AUDIT-2: Keep a second time takes the new copy, and finished file requests stop blocking new ones (5 December 2026)

Why. Keeping a skill found on a machine, deleting it, and keeping a different skill of the same name never got the new
files: the earlier `completed` capture of that name still counted as a running one, so no new request was made. Separately,
every file request ever made counted against the 128 (1,024 for skill copies) caps, so a long history stopped new
requests with a message that told the person to dismiss history they had no way to dismiss.

What changed.

- `RequestSkillCaptureFor` (`internal/store/store_skill_content.go`): an item with no content has no use for a completed
  capture of its name, which belongs to an item kept earlier, so those rows are deleted and `completed` no longer counts as
  active. `failed`, `expired` and `cancelled` rows are kept and still count towards the attempts limit.
- `CreateRemoteImportFor` (`internal/store/store_remote_import.go`): before the cap check it deletes the user's finished
  requests (`completed`, `failed`, `expired`, `cancelled`) older than 30 days, and the caps now count unfinished requests only.
- The capacity message (`internal/api/remote_import.go`) now reads "Too many file requests are still waiting on your
  machines. Wait for them to finish or cancel some, then try again."

Checked.

- `TestKeepAgainAfterDeleteTakesTheNewCopy` (fails with "the second Keep never got the machine's files"),
  `TestCaptureIgnoresFinishedRequestsOfAnEarlierItem` (a database with a failed and a completed row for one name: one
  queued row, the completed one gone, the failed one kept) and `TestFinishedFileRequestsDoNotCountAgainstTheCap` (was
  `ErrRemoteImportCapacity`) all fail before the change and pass after.
- `go test ./internal/store -run 'Capture|RemoteImport|Copy'` and
  `go test ./internal/scan -run 'TestKeepAgain|TestSkillsEndToEnd|RemoteImport'` pass.

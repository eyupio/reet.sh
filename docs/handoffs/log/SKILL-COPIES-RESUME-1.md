## SKILL-COPIES-RESUME-1: skills waiting for their files are copied again after a restart, a scan, an import or a restore (5 December 2026)

Why. The worker that copies a skill's files into reet runs only when something kicks it. A restart, a machine scan, a
list or text import and a restore of a JSON or a stored backup all wrote skills that had no files yet and never kicked
it, so those skills stayed on "getting" until the person did something else that happened to kick it.

What changed.

- `(*Server).ResumeSkillCopies` (`internal/api/skill_copies.go`) kicks the worker for every account that has a skill
  with no content and no recorded reason. `cmd/reet/main.go` calls it after `ResumeSetupBatches`. It starts the runs in
  the background, so start-up does not wait, and it does nothing while the controller is fenced, as
  `ResumeSetupBatches` does.
- `(*Store).AccountsWithPendingSkillCopies` is the query behind it.
- `POST /api/import` (machine scans and imports), `POST /api/restore` and the stored-backup restore now kick the worker
  after a successful write.

Checked.

- `TestCopiesLeftWaitingResumeAtStart`, `TestARestoreLeavesItsSkillsToBeCopied` and `TestAScanLeavesItsSkillsToBeCopied`
  failed first (nothing was copied, and the pending query returned no accounts), and pass.
- `TestResumeOfSkillCopiesWaitsWhileFenced` fails if the fence check is removed.

Not checked.

- The stored-backup restore route is not driven by a test; it makes the same one-line call as the JSON restore.
- Every scan now kicks the worker; a run with nothing waiting does a plan and returns, which was not measured.

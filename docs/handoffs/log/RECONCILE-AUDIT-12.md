## RECONCILE-AUDIT-12: a handled file request no longer ends the sync cycle, skill names fold by Unicode form, and a read-only account is named (5 December 2026)

Why. Three rough edges in the library-to-machine loop. A cycle that handled a file request step (a preview or a transfer)
returned before it polled, so a machine with a file request open every few seconds never took its library's changes.
The controller compared skill names by lower case only, while the connector also composes Unicode (`skillKey`), so
"café" typed two ways was two skills to the controller and one folder to the machine. And `reet agent status` told an
enrolled account that had become read-only to enrol again, which does not help.

What changed.

- `agentCycle` (`internal/scan/agent.go`): after `processRemoteImport` handled a step, the cycle returns only when the
  step returned an error; otherwise it goes on to poll and reconcile. The step is finished before the poll and each cycle
  asks for work once, so a step cannot run twice in a cycle and the cycle cannot loop.
- `skillNameTakenTx` and the name map in `desiredSkills` (`internal/store`) compare `strings.ToLower(norm.NFC.String(name))`,
  the same fold as the connector's `skillKey`, and the desired list is sorted by it. Controller and connector now agree.
- `waitKey`, `forgetWaits` and `endWaits` (`internal/scan/reconcile_backoff.go`) use `skillKey`. `editReplaced` is keyed
  by `waitKey`, so it follows the same rule, and `dropWaits` clears both maps by the folded name.
- `AgentStatus.Problems` names a read-only account before the 401 and 403 case and does not suggest `reet agent enroll`.

Checked.

- `TestAgentCyclePollsAfterAFileRequestStep` (0 polls, want 1), `TestAgentStatusProblemsNameTheCause` (read-only not named)
  and `TestSkillNamesDifferingOnlyInUnicodeFormAreOne` (not taken) failed first and pass. `TestWaitsFoldNamesByCaseAndUnicodeForm`
  fails without the `skillKey` change in `reconcile_backoff.go` and passes with it.
- `go test ./internal/scan ./internal/store -count=1`.

Not checked.

- Report-side name maps in `internal/store/store_skill_reports.go` and `store_skills_page.go` still lower-case only, as
  before; a machine reports the folder name as it is on disk.

## SKILL-CAPTURE-RULE-1: One rule decides whether a skill reet can copy, and a refused copy says why (5 December 2026)

Why. Keep on a skill from a machine failed when its folder name was loose (`pdf_tools`, or a SKILL.md called "Frontend
Design"), because the connector and the CLI checked it with the strict hosted rule while the store accepted it. A copy
reet refused (an unreadable SKILL.md, or a file it will not hold) also showed no reason on the Skills page.

What changed.

- `ValidateLibrarySkillCopy` (`internal/store/store_hosted.go`) is the one rule for reet's copy of a skill. The
  connector (`internal/scan/remote_import.go`), the CLI import (`internal/scan/skill_import.go`) and the library-copy
  branch of `validatePrivateSkill` all call it. A skill a person writes, forks or edits keeps the strict rule.
- `RecordRemotePreviewFor` writes the reason onto the library skill a capture was for. A SKILL.md the machine cannot
  vouch for fails the capture at once and says to update reet on that machine (an older reet answers the same). A file
  reet will not copy leaves the capture in review, so a person can still leave it out, and names the file, with "and
  n more" when there are several.
- `RetrySkillCopiesFor` also forgets a capture waiting in review, so Retry asks the machine again at once.
- Both apply only to captures reet asked for itself (request key `capture_…`, `ownLibraryCapture`). A person's own
  import of a waiting skill also fills that skill, but reaches their review as it is: not failed, not approved with
  files left out, no copy problem written, and Retry or Copy without it leaves it in place.
- `skillCopyProblem` (`internal/api/skill_copies.go`) says which file a fetch refused. `healthLine` shows the reason of
  a `fetch-failed` skill instead of a fixed sentence.

Checked.

- `TestLibraryCopyRuleIsTheOneTheSaveUses`, `TestACaptureTheMachineCannotReadFailsAtOnceAndSaysWhy`,
  `TestACaptureWithARefusedFileNamesTheFile`, `TestAFetchWithARefusedFileNamesTheFile`,
  `TestAPersonsOwnImportOfAWaitingSkillKeepsItsReview` and the new `healthLine` row.

Not checked.

- The controller cannot tell an old connector from a SKILL.md that is really wrong (a preview carries no file text), so
  one sentence covers both. No screen was looked at in a browser; the change is one line of text.

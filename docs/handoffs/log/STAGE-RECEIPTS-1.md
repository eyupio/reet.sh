## STAGE-RECEIPTS-1: a stage's Skills panel shows the skills the stage holds, with Remove and Use the current version (5 December 2026)

Why. A pipeline's stage could hold a skill (from a pin, a tag, the crew's verify skills, or an outcome made before
receipts) that its Skills panel did not show as chosen and could not remove. A skill edited after it was chosen could
only be chosen again blind. The "skill changed" fix is shared: a later plan reads the same inspect answer.

What changed.

- `recordPathwaySkills` is now `recordAddedSkills` (`internal/api/gaffer_templates.go`): it no longer needs a pathway,
  so every pipeline that is created or added leaves `selected` receipts for its stages' skills. Four callers updated.
- `buddyScope` returns a `buddyPlace` (scope, stage, task, editable, and for a Factory stage `held`, `own`, `criteria`).
  No rule changed: a stage is editable exactly as before.
- `buddyRecommendations`, Factory scope: a row is chosen exactly when the stage holds the skill, from the stored stage and
  not from receipts. A held skill shows its receipt's state when that is `selected` or `prepared`, else `selected`, and is
  listed even when the resolver did not suggest it. A receipt for a skill the stage does not hold is not listed, and a
  suggested row with one reads `suggested`. Sessions are unchanged.
- `POST /api/v2/skill-buddy/choose` `inspect` answers `{"text","skill","changed":true}` with the current text and revision
  when a `selected`, `prepared` or `drafted` receipt holds another revision and the place is editable. Otherwise the stored
  text as before, with no `changed` key.
- `StartOutcomeSession` marks the receipts prepared whenever a session comes back for a scope, not only when it was just
  started, so a launch asked for again after a lost answer still marks them. The launch audit stays inside `started`.
- Web: **Read guidance** and **Remove** show for any chosen skill on an editable Factory stage. A changed skill's preview
  says `This skill has changed since it was chosen. This is its current guidance.` and offers **Use the current version**.
- `docs/skill-buddy.md` says the panel lists what the stage holds.

Checked.

- `TestSkillsAttachedAtApprovalLeaveReceipts`, `TestAStageWithNoReceiptStillShowsItsSkills`,
  `TestAReceiptForASkillTheStageDoesNotHoldIsNotChosen`, `TestInspectGivesTheCurrentTextOfAChangedSkill` and
  `TestAReaskedLaunchStillMarksSkillsPrepared` failed on their first assertion and pass.
- `web/tests/skill-buddy.e2e.mjs` gains a prepared skill on a stage sent back (Remove, Read guidance, Use the current
  version); it passes at 1440 px light and 390 px dark.
- Review fixes: on a Factory stage, **Remove** also finds the skill in the stage's held list, so a held skill with no
  receipt whose library skill was since deleted or archived can still be taken off. `inspect` prefers the stage's held
  copy to a receipt (receipts stay the fallback, and sessions are unchanged), compares its revision for `changed`, and
  answers the held text when the skill no longer loads.

Not changed.

- Who may change a stage: still a pending stage after the one in hand. The wording "Remove works until the stage is done"
  waits for the later task that lets the stage in hand take a change.
- Receipts are still purged after 90 days; the stage, not the receipt, decides what the panel shows.

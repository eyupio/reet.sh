## SKILL-SAVE-FILE-CHECK-1: Saving a skill names a file reet will not hold (5 December 2026)

Why. reet does not hold a settings, credentials or key file in a skill. A save that meets one is refused, and the
person needs to know which file to rename or take out. One sentence per kind of file now says so, wherever the skill is
saved.

What changed.

- `validatePrivateSkill` (`internal/store/store_private_skills.go`) runs `privateSkillFileCheck`, which is
  `skillimport.BlockedReason`, over every file of a skill revision, whatever its origin. A refused file returns an error
  that carries the file's path and reason and still matches `ErrPrivateSkillInvalid`, so callers that map only that error
  answer as they did.
- `ValidateHostedSkill` (`internal/store/store_hosted.go`) runs the same check over SKILL.md and the supporting files of
  a page.
- `store.RefusedFileSentence` holds the three sentences (file name, key file type, text that looks like a key or token).
  The editor save (`skillContentSave`) and the bundle routes (`privateSkillError`) answer 400 with it.

Checked.

- `TestASavedSkillRefusesTheFilesACopyRefuses`, `TestASaveOverAnOlderRefusedFileNamesIt`,
  `TestPutBackOfARefusedFileIsRefused`, `TestAPageRefusesTheFilesACopyRefuses`, and the editor and upload answers in
  `internal/api`.

Not checked.

- The wording shown by the editor was not looked at in a browser.

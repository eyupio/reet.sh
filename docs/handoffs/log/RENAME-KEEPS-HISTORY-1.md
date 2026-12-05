## RENAME-KEEPS-HISTORY-1: renaming a written skill keeps its History and ships the renamed files at once (5 December 2026)

Why. A rename of a written skill binds it to a fresh private bundle (a bundle's name is immutable). Two things followed.
Until the library was next listed, machines were told to install the new folder name with the old content (the old
`name: demo` frontmatter), and the skill's History showed only the versions saved after the rename, because it read the
head bundle alone.

What changed.

- `RenameHostedSkill` (`internal/store/store_hosted.go`): after the transaction, when the name changed, it makes the
  private copy of the renamed skill as a save does (`hostedPrivateSource`), and records a failure on the item the same
  way a save does.
- `SkillHistoryFor` and `RestoreSkillRevisionFor` (`internal/store/store_skill_history.go`): the history is read from
  every bundle tied to the item by a `bundle` alias, the current bundle first, older ones after it, newest first.
- Putting back a version that was saved under an earlier name passes its SKILL.md through `renameHostedContent` with the
  skill's current name, so the new head keeps the new name.

Checked.

- `TestRenameKeepsHistoryAndShipsTheRenamedFiles` failed with machines getting `renamed` with `name: demo`, then with
  `history = 1, want 3`, and passes.
- `TestPutBackAcrossARenameKeepsTheNewName` failed at the history length and passes: the head's SKILL.md says
  `name: renamed` and holds the first version's text.
- `TestHistoryAcrossTwoRenamesAndAPutBackOfTheOldest` passed at once, as the rename code is not specific to one rename: four
  versions are listed, and a put back of the oldest keeps the newest name in SKILL.md and on the library item.

Not checked.

- Only SKILL.md is rewritten on a put back. A skill's other files carry no name.
- A skill renamed more than once (one bundle per name) was not tried; the tests rename once.

## SESSION-SKILLS-10: an administrator can delete a system skill they added, and a switched-off one says so (5 December 2026)

Why. Admin > System skills showed Restore repo default only for a built-in default, so a skill an administrator had added
could never be removed. Opening a system skill that had been switched off in a session answered "Add community skills to
your library before using them.", which blamed the wrong thing. Nothing stopped a default's text being edited in
`defaults.json` without a new revision, so work that had pinned the old text could not tell it had changed.

What changed.

- `buddyLoad` (`internal/api/skill_buddy.go`): a system skill that is switched off now answers 400 "An administrator
  switched this system skill off." before the prefix check.
- `AdminSystemSkills.svelte`: a chosen skill that is saved but not among the repository defaults shows **Delete skill**,
  which sends the existing `reset: true` save (that already removes any override). Its note is "Skill deleted. Work that
  already chose it keeps its text." A default keeps Restore repo default and its old note. Action buttons are 44 px on
  coarse pointers; Delete skill uses `--bad` only.
- `internal/skillbuddy/testdata/default_revisions.json` holds each default's id, revision and SHA-256 of its
  instructions, generated once from `Builtins()`. `TestADefaultsTextCannotChangeWithoutANewRevision` fails when the text
  changes under the same revision, when a default is added or removed, and when a revision changes without the file.

Checked.

- `TestADisabledSystemSkillSaysItIsSwitchedOff` failed with the community-skills sentence and passes. The revision test
  failed with the plan's sentence when a default's text was edited, then passed with the file restored.
- `admin-system-skills` browser suite, new case "a custom skill can be deleted": desktop light and 390 px dark with touch;
  no Restore on a custom skill, no Delete on a default, `reset: true` sent, note shown, 44 px target. Looked at both.

Not checked.

- No "repository default changed" mark on an edited default: it needs the default's revision stored with the override.
- Not tried against a running instance.

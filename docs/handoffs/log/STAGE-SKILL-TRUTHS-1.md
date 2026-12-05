## STAGE-SKILL-TRUTHS-1: a held skill that is no longer available is marked, and two small untruths go (5 December 2026)

Why. A stage keeps the copy of a skill it was given, so a built-in skill switched off, or a library skill archived,
since it was chosen still goes to the worker. The panel said nothing, because held rows skipped the unloadable check.
Two lines of copy also said more than was true.

What changed.

- `buddyRecommendations` calls the new `buddyMarkHeld` for each held row, whether the resolver suggested it or it is
  listed from the stage. When `buddyLoad` fails, `cannotLoad` is `Switched off since it was chosen. The stage still
  holds its copy; remove it if it should not be sent.` for a `builtin:` id, and `No longer Active in your library. The
  stage still holds its copy; remove it if it should not be sent.` for any other. A skill that is only too large to
  paste is not marked: the stage holds it and it is not gone. A held row that loads has no mark.
- `SkillBuddy.svelte` shows `cannotLoad` on a chosen row too; **Read guidance** and **Remove** stay.
- `gafferToolOffered` leaves out the tools in `mcpCrewChanges` (`reet_set_pipeline_stage`,
  `reet_choose_stage_skill`): a Gaffer connection never holds the crew permission, so they were always refused. No
  doc or test quoted the offered-tools count (the list test only asks for at least 30).
- `AdminSystemSkills.svelte` labels the stage field `Suggest for stage`; `docs/skill-buddy.md` says a system skill
  can still be chosen for any stage, and describes the mark.

Not built. Taking a switched-off skill out of stages that already hold it: the stage's record is what the person
approved, and **Remove** takes it off. Refusing a system skill on a stage it is not set for: the setting is advice.

Tests. `TestAHeldSkillThatIsSwitchedOffIsMarked`, `TestGafferIsNotOfferedToolsItIsAlwaysRefused`; the review stage
row in `web/tests/skill-buddy.e2e.mjs` carries the mark (390 px dark, 1440 px light).

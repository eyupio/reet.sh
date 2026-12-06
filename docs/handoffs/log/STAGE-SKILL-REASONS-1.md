## STAGE-SKILL-REASONS-1: a skill that cannot be used on a stage says why, by name, in a person's words (5 December 2026)

Why. Choosing a skill for a stage could fail with one sentence that guessed at three causes ("the stage changed, or its
guidance exceeds two skills / 6,000 bytes"), a row could look usable and then be refused, and a pathway or pin could
quote a storage error ("private skill unavailable").

What changed.

- `buddyApply` names each refusal it can, in this order: two skills already (`This stage already has two skills. Remove
  one, then choose <Name>.`), over 6,000 bytes (`<Name> does not fit: a stage's skills hold 6,000 bytes of guidance
  together. Remove a skill, or choose a shorter one.`), then Task 2's fit sentence. With none of them the 409 reads `The
  stage changed while you were choosing. Refresh and choose again.`
- `buddyFlagUnloadable(uid, skills, at)` also takes the place. On a Factory stage, a row the stage does not hold says
  `This stage already has two skills. Remove one to use this.` or `Does not fit on this stage beside its instructions and
  other skills.` in `cannotLoad` (load refusals are unchanged and come first). `reet_recommend_skills` passes an empty
  place, so it flags loads only.
- `buddyLoad`: a `builtin:` id that is off or gone answers `That built-in skill is switched off or no longer exists.`
- `templateSkills` turns any load error into `buddyLoadProblem`'s sentence, so a pathway or template problem never carries
  a storage error. A pin on a library skill that cannot load answers 422 with the load's own sentence; other pins keep
  `A pinned skill must be an Active skill in your library.`
- `reet_choose_stage_skill`'s description (`mcp/src/server.ts`, regenerated into `mcp_tools.json`) and `docs/mcp.md` name
  the three refusals.

Checked.

- `TestAStageSkillThatDoesNotFitSaysSo`, `TestAFullStageSaysItHasTwoSkills`, `TestABuiltInSkillThatIsGoneSaysSo` and
  `TestAPinRefusalGivesTheLoadsOwnReason` failed on the old sentences and pass; `TestPathwayProblemsUseAPersonsWords`
  pins the pathway wording (an archived skill already read well; the deleted-skill path is the one `templateSkills` fixes).
  The MCP third-skill test now expects the new sentence.

Not changed.

- No list of skipped pins in the create answer: the stage's panel and `reet_recommend_skills` say why on the row.

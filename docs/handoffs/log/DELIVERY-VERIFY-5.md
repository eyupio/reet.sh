## DELIVERY-VERIFY-5: the person's default verify skills (2026-12-03)

Why. Piece 4 of `docs/superpowers/specs/2026-12-03-automatic-delivery-verify-design.md`. The owner chose that the
verify agent runs a chosen skill, set at three levels: the pipeline's own, the pathway's, the person's overall default.

What changed.

- `store.GafferCrew.VerifySkills` (skill ids, up to `MaxStageSkills`, each named once; checked in `SaveCrew`), taken
  by `PUT /api/v2/gaffer/crew`. Ids are not checked against the person's skills when saved, as with a pathway's: a
  skill that cannot be loaded later is skipped.
- `resolveStageSkills` (`internal/api/skill_buddy_factory.go`) now gives a pipeline with criteria its verify stage
  (`gaffer.WithVerifyStage`, exported) and fills a verify stage that has no skills with the crew's, loaded as approved
  now, within the stage's skill and guidance limits (`addStageSkill`, shared with the pin path). It runs after the
  pathway is applied, so a pathway's verify skills and a pipeline's own win. HTTP and MCP create and add-pipelines all
  pass through it.
- **Verify skills** on `/account/gaffer` (`GafferCrewSettings.svelte`), from the same shelf as the pathway editor.
  Sent only when one is chosen; nothing sent clears them.
- The pathway palette already offered Verify (piece 1), with skills like any stage.

Tests. `TestTheCrewsVerifySkillsReachAVerifyStageThatChoseNone` (API); the Gaffer settings browser suite chooses a
verify skill and checks the saved crew.

Not done. Piece 5 (notification, review banner, disabled Accept). A pipeline launched from a template does not pass
through `resolveStageSkills`, so its verify stage gets no crew skills (nor pins, as before).

Merged with main's stage editing (STAGE-EDIT-1), which offers every kind in `STAGES`: Verify is offered and accepted
only for a pipeline with acceptance criteria (`addableStages` in `web/src/lib/factory/stageEdit.ts`,
`addableStageRefusal` in `internal/gaffer/outcome_stage_edit.go`). A verify stage can still be removed by hand while
pending; the delivery then waits for the person, as before verify.

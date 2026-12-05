## STAGE-SKILL-ORDER-1: a pin for the verify stage reaches it, and a skill is checked when a pathway or crew is saved (5 December 2026)

Why. A pipeline's verify stage was added only when the crew had verify skills, so a pin or a `stage:verify` tag never
met it, and a pathway or the crew could be saved naming a skill that could not be used, which only showed at a start.
A pathway problem named a skill by its id once it had gone.

What changed.

- `resolveStageSkills` (`internal/api/skill_buddy_factory.go`) gives every pipeline with criteria its verify stage
  first, whatever the crew holds. The order for a stage with no skills of its own is now one rule: what the plan,
  pathway or template gave it; for a verify stage, the crew's verify skills; then pins, then tag matches. A verify pin
  therefore reaches the verify stage, and the crew's verify skills still win over it.
- `SKILL-MCP-1` said a pin or tag reaches the verify stage. That was not true of a crew with no verify skills; it is
  true from this change.
- Saving the crew loads each verify skill the way a start does and refuses one that cannot be used: `A verify skill
  cannot be used: <the sentence>` (422). Creating or editing a pathway does the same for every stage's skills: `The
  <label> stage's skill cannot be used: <the sentence> Remove it from the stage.` (422).
- `GafferPathwayStage.SkillNames` (JSON `skillNames`, new) is each skill's name when the pathway was last saved. The
  server sets it and replaces anything the client sent. `pathwayStages` and `pathways.ts` name a gone skill by it, and
  by its id when none is kept.
- `docs/skill-buddy.md` has a table of the five holders (stage choice, pathway, template, pin or tag, crew verify
  skills), when each one's text is fixed and what a missing skill does; `docs/factory.md` lists the pin after the crew.

Stated, not changed. A template starts exactly what it saved (a pin made since does not reach it:
`TestATemplateStartsOnlyTheSkillsItSaved`), and a stage added later starts empty, with its pin offered in the panel.

Review fix. Saving a pathway or the crew checks only the skills that are new to it: on an edit, an id the stored
pathway already holds on any stage is kept (with the name it was saved under) even if it no longer loads, and for the
crew an id already in the saved verify skills is not loaded again, so switching a pathway off or changing a tier no
longer fails on a skill that has since been archived. A create, which includes duplicating a pathway, still checks every
skill; blank, repeated or too many skills are left to the save's own sentences before anything is loaded, and a stage
with neither kind nor name is called "unnamed" in the sentence. The pathway list shows the server's sentence when a
switch is refused.

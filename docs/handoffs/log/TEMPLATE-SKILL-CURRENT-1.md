## TEMPLATE-SKILL-CURRENT-1: a template can move its changed skills to their current version (5 December 2026)

Why. A template keeps the revision of each skill it was saved with and never swaps in another, so once a skill was
edited the only choices were to start without it or to rebuild the template from a new outcome.

What changed.

- `TemplateSkillGap.Current` (JSON `current`, new, omitted when empty) is the revision approved now, set only when the
  gap's `status` is `changed` (`templateSkills`, `internal/gaffer/templates.go`). An `unavailable` gap has none.
- `withCurrentSkills(content, gaps)` in `web/src/lib/factory/templates.ts` returns a new content with each changed
  gap's skill (matched by pipeline, stage and id) on its `current` revision and everything else as it was; the input is
  not changed. `changedSkillNames` and `movedWords` give the names and the sentence. `current` was added to the
  `TemplateSkillGap` type in `api.ts`; no import was added there.
- The template page (`Templates.svelte`) shows **Use the current version of these skills** on the latest version when a
  gap is changed. It saves through `editGafferTemplate` (the same route as a rename, so a new version with the same plan)
  with the request id kept while the same move is tried again, and says `Saved as version <n>. It now uses the current
  version of <names>.` A `template_changed` refusal reads the template again and asks the person to check and retry.
- The start dialog (`GafferOutcome.svelte`) adds `To keep a changed skill, open the template and choose Use the current
  version of these skills.` under the consent line when a gap is changed.

Not built. A check at save that a reference loads at its revision: a wrong revision shows as a changed gap on the next
read. The button is not offered on an older version; that version says `Open the latest version to use the current
version of these skills.` instead.

Tests. `TestAChangedTemplateSkillNamesItsCurrentRevision`; `templates.test.mjs` (`withCurrentSkills`); cases 6b and 6c
of `web/tests/factory-templates.e2e.mjs`.

Review fixes. The server leaves out `skills` for a stage that holds none (`GafferTemplateStage.Skills` is `omitempty`), so
`withCurrentSkills` called `.map` on nothing and threw, and the button stayed on `Saving…` because the body was built
before the `try`. A stage with no `skills` key is now kept as it is, the body is built inside the `try`, `TemplateStage.skills`
is optional in `api.ts`, and `TemplatePlan.svelte` reads `stage.skills ?? []`. `templates.test.mjs` has a stage with no
`skills` key, and the stages without skills in the `factory-templates.e2e.mjs` fixture now leave the key out as the
server does.

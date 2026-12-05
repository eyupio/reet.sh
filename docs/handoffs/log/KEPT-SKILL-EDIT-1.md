## KEPT-SKILL-EDIT-1: a kept or imported skill with a capital or underscore in its name can be edited (5 December 2026)

Why. A skill kept from a machine or imported under a loose name such as `pdf_tools` was saved under the copy rule, but
every later edit was checked under the strict hosted rule, so saving an edit failed with "invalid private skill
revision" and the skill could not be changed in reet.

What changed.

- `PrivateSkillWrite` has an unexported `copyRule` field, so a request body cannot set it.
- `setSkillContent` reads the origin kind of the skill's first revision. When that is `import`, `original`, `capture`,
  `use-version` or `restore`, an `edit` write sets `copyRule`, and `validatePrivateSkill` checks it under the same
  loose name rule as the copy (`ValidateLibrarySkillCopy`).
- A written or forked skill, and an `edit` that arrives any other way, keep the strict rule. The per-file check still
  runs for every origin. Publishing keeps its own check and sentence.

Checked.

- `TestAnEditOfALibraryCopyKeepsTheCopyRule` failed with `invalid private skill revision` and passes.
  `TestAnEditOfAWrittenSkillKeepsTheStrictRule` and `TestAnEditOverACopyStillRefusesAFileACopyRefuses` pin what must not
  loosen.

Not checked.

- Not tried in the browser.

## SKILL-FAVOURITES-1: a liked skill with no match tags is a favourite for any work (7 December 2026)

Why. A liked skill reached the resolver as `Favourite`, but `skillbuddy.Resolve` only let a favourite in
through a match tag (`match:any` or a real stage, scenario, design or test tag). An untagged favourite, which
is how most liked skills are, never applied: the resolver fell back to plain text matches, so a session did
not suggest it and a Factory stage was given none. This is the gap recorded in
`docs/research/factory-mcp-testing-gaps.md` (Gap 5): the account's favourited Go skills came back with
`usedDefault: true`.

What changed.

- `skillTags.selectors` (`internal/skillbuddy/taxonomy.go`) counts the stage, scenario, design and test tags
  a skill carries, not counting `match:any`.
- `Resolve` (`internal/skillbuddy/resolve.go`) now treats an eligible favourite with no match tags as
  "Favourite for any work." (class 3), instead of skipping it. A favourite whose match tags name other work
  is still left out until the work matches them, and a non-favourite with no match tags is still skipped.
- The docs for `reet_recommend_skills` and `reet_get_factory_outcome` say that an untagged favourite counts
  for any work.

Checked.

- `TestAnUntaggedFavouriteIsPreferredForAnyWork` and `TestAFavouriteTaggedForOtherWorkWaitsForThatWork`
  failed before the change and pass, with the rest of `internal/skillbuddy`.
- `go test ./internal/api -run 'Skill|Factory|Resolve|Recommend|Preference|Pin'` passes, including
  `TestFactoryApprovalAddsOnlyPinnedSkills` and the Factory approval and stage-skill tests.

Not checked.

- Not tried in the browser or against a real liked skill. The resolver tests build the catalogue directly; the
  API test that reads likes into `Favourite` is unchanged.
- An untagged favourite now reaches every Factory stage that has room, as a `match:any` favourite already did.
  That follows from calling it a favourite for any work, but no real Factory run was watched with one.

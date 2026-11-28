## SKILL-PREFERENCES-1: a person's pins pick skills for matching work (28 November 2026)

Skill selection had no explicit preference: chat and Factory only ranked skill text, so a favourite or a
"use this for bugfixes" note could not win. This adds a single taxonomy and a pure resolver, stored pins, and
two small ways to see them.

- **One taxonomy.** `internal/skillbuddy/taxonomy.go` owns the stage, scenario, design and test values and the
  reserved tag namespaces (`stage:`, `scenario:`, `design-type:`, `test-type:`, `match:any`). `gaffer.StageKinds`
  is now an alias for `skillbuddy.Stages`; there is no second list in Gaffer. Plain user tags still feed text
  recommendations only.
- **Pins.** `SkillPreferences` and `SkillPin` live in skillbuddy. SQLite keeps up to 100 pins per account, unique
  over the skill and four selectors, behind `GET`/`PUT /api/v2/profile/skill-preferences` (96 KB body). A PUT
  replaces the whole set only at the version the form read; a stale form is 409 and changes nothing. Unknown
  taxonomy values and skills that are not Active personal skills are refused.
- **Resolver.** `Resolve` is pure and ordered: a matching pin, then an eligible favourite, then other tag matches,
  then an unchanged `Recommend` fallback with `UsedDefault`. More matching selectors, then score, then ID break ties;
  `match:any` loses to a specific match; results cap at four. A small phrase map fills only an empty scenario,
  design or test field from the task, never a stage.
- **Wiring.** Chat and MCP build a `MatchContext` and show warnings. Factory approval resolves only stages with no
  chosen skills, adds at most two Active personal skills with real preference evidence, and still persists their
  instructions and revisions in `SkillGuidance`. A stage with a direct choice is never replaced; an account with no
  pins, favourites or matching tags gets exactly the stages it approved.
- **Skills page.** The opened skill shows its pins, can add or remove one with native labelled selects, and has a
  Like button; the row's existing heart is unchanged.

Checked: `go test ./internal/skillbuddy ./internal/store ./internal/gaffer`, the skill-buddy, preference and
Factory-approval API tests, and `go vet` on the touched packages. `web/node_modules` was absent, so svelte-check and
the browser suites were not run here.

Not changed: a pin never overrides a Factory, pathway or template choice; pinning does not edit a skill's content or
its tags.

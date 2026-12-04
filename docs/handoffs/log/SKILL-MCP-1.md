## SKILL-MCP-1: Skills over MCP: the verify stage, and an honest load error (2026-12-04)

Found by testing the skills a Factory stage runs with, over MCP on dev.reet.sh, on a read-only run in `factory-scratch`.

**What was seen**

- `reet_recommend_skills` took `plan, design, code, review, test, pr, babysit, merge` for its stage. The verify stage
  is a real stage that takes skills (a pin or a `stage:verify` tag reaches it, and so do the crew's Verify skills), and
  the server already accepted it (`skillbuddy.ValidStage`). A client could not ask what a verify stage would be given.
- `reet_load_skill` with `local/ponytail-help`, the id `reet_list_skills` gives for a skill that is in the library,
  answered "Add community skills to your library before using them.". So did an id that does not exist. Neither is a
  community skill. The tool only loads `library:…` and `builtin:…` ids, and nothing in the answer said so.

**What changed**

- `mcp/src/server.ts`: `verify` joins the stage list of `recommend_skills`; `internal/api/mcp_tools.json` regenerated
  with `npm run export-tools`.
- `internal/api/skill_buddy.go`, `buddyLoad`: an id with no `library:`, `builtin:` or `community:` prefix is refused
  with the ids a load takes and where to find them (`reet_get_skill` shows a shelf skill's `libraryItemId`, which
  follows `library:`). A `builtin:` or `community:` id that cannot be loaded keeps the old sentence, which is right for
  a curated or community suggestion.

- `web/src/lib/SkillBuddy.svelte`: the picker's origin line for a chosen skill read "Reet built-in· Selected for
  stage", with no space before the dot. Svelte trims the space at the start of an `{#if}`, so the text is now built in
  one expression. Seen on the Factory page at 1440 px and 390 px while checking what a person sees for a stage's skills.

**Checked**

- `TestSkillLoadSaysWhichIdsItTakes` failed with the old code (the unknown id got the community sentence) and passes.
- `web/tests/skill-buddy.e2e.mjs` now asserts the origin line reads "Reet built-in · Selected for stage". It failed
  against the old build ("Reet built-in· Selected for stage") and passes with the change, at both widths. `npm run
  check` and `theme.test.mjs` pass.
- `mcp/test/protocol.test.mjs` asserts `verify` is in the stage list of `reet_recommend_skills`.

**Seen, not changed**

- A stage keeps the skills it was approved with: removing the tag that matched them after the outcome started left the
  pending review stage with its skill. That is the documented behaviour (a template keeps the revision it was approved
  with), and it is what a person sees on the page.
- No MCP tool chooses or removes a skill on a stage of a running outcome. The page does (`POST
  /api/v2/skill-buddy/choose`, for a stage that has not started). Separate change.
- No MCP tool sets a pin. A stage tag (`stage:review`, created with `reet_create_tag`, added with `reet_tag_skill`)
  works and was used for this test; the tag was removed and deleted afterwards.
- `reet_load_skill` returns the instruction text twice, as `guidance` and as `skill.instructions`.
- Whether the guidance reached the stage's agent could not be read over MCP: the session is not under Session access.

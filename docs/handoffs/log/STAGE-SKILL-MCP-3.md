## STAGE-SKILL-MCP-3: a recommended skill that cannot be loaded says so (4 December 2026)

Found by retesting `reet_choose_stage_skill` on dev.reet.sh after #1055 was deployed. A third skill for a stage with two was refused as expected, but my first try, the personal skill `improve` (a favourite, recommended first for a review stage), was refused with "This skill is too large for inline guidance. Use its installed version through Skills." `buddyLoad` refuses a personal skill whose SKILL.md is over 12,000 bytes, and also one with no SKILL.md or no Active copy. `reet_recommend_skills` and the page's recommendations listed such a skill like any other, so a client or a person found out only on trying.

What was seen.

- Over MCP, `reet_recommend_skills` gave no sign that `reet_load_skill` and `reet_choose_stage_skill` would refuse a skill. Two of the user's favourite personal skills were in this state.
- On the page, "Review skill" opened the skill through `inspect`, which calls `buddyLoad`, so the person got an error banner after the click and never reached "Use for this stage". It was not offered then refused at the choice, but it was offered.

What changed.

- `skillbuddy.Skill` has a `CannotLoad` string (`cannotLoad` in JSON). `buddyFlagUnloadable` (`internal/api/skill_buddy.go`) calls `buddyLoad` for each personal skill in the recommendation and, when the load is refused for the skill itself (`skillCannotLoad`: too large, no SKILL.md, not Active), sets `CannotLoad` to that same sentence. A storage error sets nothing. It runs after the suggestions are recorded, so the receipts do not carry the field. Both `buddyRecommendations` (the page) and `executeMCPBuddy` (`reet_recommend_skills`) call it, so the two cannot differ.
- `web/src/lib/SkillBuddy.svelte`: a skill with `cannotLoad` that is not already selected shows the reason under its own reason line, in place of the "Review skill" button. A skill already selected on the stage keeps "Read guidance" and "Remove" whatever the library has become. `BuddySkill` in `web/src/lib/skillBuddy.ts` gains `cannotLoad?`.
- `mcp/src/server.ts`: the description of `reet_recommend_skills` says what `cannotLoad` means; `internal/api/mcp_tools.json` regenerated with `npm run export-tools`. `docs/skill-buddy.md` says the same.

Checked.

- `TestRecommendationsSayWhyASavedSkillCannotBeLoaded` (`internal/api/skill_buddy_test.go`) saves two library skills named for the task's words, one 500 bytes and one 13,000, and reads the recommendations over MCP and over the page's route. It failed first (both recommended, the large one with no reason) and passes: only the large one carries "too large for inline guidance".
- `web/tests/skill-buddy.e2e.mjs`: a recommended personal skill with `cannotLoad` shows its reason and has no "Review skill" button, while the other skill's button is still there (one button). It failed first (the reason was not on the page) and passes at desktop and 390 px, light and dark. I looked at the phone and desktop screenshots: the reason lines up with the skill's other text.

Not checked.

- Not retested live: it needs a deploy. A personal skill is read once per recommendation to decide this (each recommendation holds at most four skills, and builtin and community ones are not read), so a library with several very large recommended skills pays that read each time the picker refreshes.
- A skill with `cannotLoad` still ranks where it did; only the list says it cannot be used. Dropping it, or ranking it lower, was not done.
- The compact "Suggested: <name>" line still names the first match even if it cannot be loaded.

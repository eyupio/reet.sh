## STAGE-SKILL-MCP-1: a connected client can choose a Factory stage's skills (4 December 2026)

Why. The Factory page lets a person give a stage that has not started a skill ("Use for this stage") or take one off,
through `POST /api/v2/skill-buddy/choose`. Over MCP the skill tools (`reet_recommend_skills`, `reet_load_skill`,
`reet_list_skills`, `reet_get_skill`) take no outcome or stage, so a client could not change a stage's skills once an
outcome had started.

What changed.

- **`reet_choose_stage_skill`** (`internal/api/gaffer_factory_mcp.go`, `mcpChooseStageSkill`). Inputs: `outcome_id`,
  `pipeline`, `stage` (the stage's name as the outcome read lists it), `skill_id` (`library:` or `builtin:` id from
  `reet_recommend_skills`), `action` (`use` or `remove`), optional `revision`, `seen_updated_at` and `confirm: true`. It
  is a management-scope write tool on a writer account, in `mcpFactoryWrites`, and needs `confirm`. It needs remote
  sessions on, as the other writes (and the page's route) do.
- **Permission.** The same switch as the crew and `reet_set_pipeline_stage`: only a connection with `ChooseCrew` (**May
  choose the crew for Factory work**) may call it; no new switch. Any other connection, Gaffer's own tools and Browser
  WebMCP included, is refused in `executeMCPFactory` with `workOrderCrewAllowNote` added only where `crewSwitchable`
  says the owner could grant it. The two tools now share one table, `mcpCrewChanges` (tool to what it may not do), which
  also drives `needsConfirm` and the YOLO check. The sentence for `reet_set_pipeline_stage` did not change.
- **One choice, two callers.** The part of `buddyChoose` after the editable check (load the skill, with the dismissal
  fallback to the recorded copy, check the revision, pin the skill to a stage that has not started with the busy retry,
  record the receipt) moved unchanged into `buddyApply` (`internal/api/skill_buddy.go`), which returns a `buddyRefusal`
  (status, sentence). The handler writes that status and sentence, so the HTTP answers are the same; `2` in the limit
  check is now `gaffer.MaxStageSkills` (also 2). The tool calls `buddyScope` for the stage's kind and whether it is
  editable, then `buddyApply`, so it records the same receipt the page does.
- **Same rules as the page.** A stage that has started, or is the stage in hand (the page's `in.Stage > p.Stage` and
  `pending`), is refused with a sentence that says which, and an archived outcome with its own. At most two skills a
  stage and 6,000 bytes of guidance, with the page's sentence ("The stage changed, or its guidance exceeds two skills /
  6,000 bytes. Refresh and choose again.") plus "Nothing was changed.". A skill that cannot be loaded gets the load
  error as `buddyLoad` words it ("Add community skills to your library before using them." for a `builtin:` or
  `community:` id that cannot be loaded, and the sentence that names the ids a load takes for an id with no prefix at
  all, as changed in #1051); `buddyLoad` was not touched. A revision that no longer matches is refused ("This skill
  changed. …"). `remove` ignores the revision and can remove a skill that can no longer be loaded, as on the page.
- **Same rules as `reet_set_pipeline_stage`.** The pipeline is checked with `mcpPipelineSeen`, so a stale or missing
  `seen_updated_at` changes nothing; a YOLO outcome is refused with the shared sentence (it now says "changing a stage's
  agent or skills"); an unknown stage name is refused with the names the pipeline has. The parts of a split stage share a
  name, so a name that two stages carry is refused (the page can choose per part; a client cannot name one).
- **No bump of `updated_at`.** The page's route does not change the pipeline's `updated_at` (the service's agent change
  does), and the HTTP behaviour was to stay as it is, so neither does this. A choice made twice is the same choice: `use`
  replaces the copy already there, `remove` of a skill that is not there leaves the stage as it is.
- **Answer.** The outcome in short, `applied`, a `note` (the skill is pinned as it is now, or was taken off) and `stage`:
  the stage as `reet_get_factory_outcome` shows it (`name`, `kind`, `agent`, `tier`, `state`, `skills` as id, name and
  revision, never instructions). If the choice was made but its receipt could not be saved the tool says so rather than
  "Nothing was changed.".
- **Audit.** The existing `mcp-factory-control` event also carries `stage`, `skill` and `action` for this tool.
  `web/src/lib/events.ts` labels it "changed the skills of a pipeline's stage". The sibling's label line also lost a
  missing space after a comma.
- **Tool contract.** `mcp/src/server.ts` defines it and `internal/api/mcp_tools.json` was regenerated with
  `npm run export-tools`. `reet_recommend_skills`' description points at it. There are now 59 tools; counts in
  `internal/api/mcp_test.go`, `mcp/test/protocol.test.mjs` and `mcp/test/oauth.test.mjs` went from 58 to 59, and
  `docs/mcp.md` says 59 (22 Factory tools: 7 reads, 15 controls).
- **Wording of the crew switch.** Its note in `web/src/lib/MCPAccess.svelte` (and the assertion in
  `web/tests/account-mcp.e2e.mjs`), the comment in `web/src/lib/api.ts`, `docs/mcp.md`, `docs/factory.md` and
  `mcp/README.md` now say it also covers choosing a stage's skills.

Checked.

- New tests in `internal/api/gaffer_factory_mcp_stage_skill_test.go`, run before the change (every one failed, as the
  tool did not exist and was accepted as a no-op or panicked on the missing answer) and again with the permission check
  removed (this tool's permission test and `reet_set_pipeline_stage`'s both failed): refused without the crew
  permission, for Gaffer and the browser (no switch named), and for a read-only connection; use then remove on a
  future stage (the outcome read shows the skill, then not; pinned guidance and receipt in the record; no other stage,
  worker or pipeline field changes; Activity names the stage, skill and action); a second use is one copy; a third skill
  refused and one removed makes room; stale, missing and unconfirmed calls, an unknown pipeline, a changed revision, an id
  with no prefix, a community id, a skill that is gone, no skill and no action refused; a started stage, the stage in
  hand, an unknown stage name, no stage, YOLO, a split stage, an archived outcome and a finished stage refused. Each
  leaves the record's revision as it was.
- `TestSkillBuddyFutureStagePinsReviewedGuidanceAndRefusesRunningStage` and the other skill buddy tests still pass.
- `gofmt -l internal` is empty; `go vet ./internal/api/... ./internal/gaffer/...` is clean; `go test ./internal/api/
  ./internal/gaffer/ -count=1` (whole packages) passes; `cd mcp && npm test` passes (18 tests and the contract check,
  after `go build -o /dev/null ./mcp/test/fixture`); the web unit suite (including `theme.test.mjs` and
  `events.test.mjs`) and `svelte-check` pass; the `account-mcp` browser suite passes against a built UI.

Not checked.

- No real MCP client or machine: the tests call the executor with the fixture machine.
- The 2-skill and 6,000-byte limits are tested by count only; no test builds a skill large enough to hit the byte limit.
- A stage of a split stage, or one named the same as another, is refused here and chosen per part on the Factory page.
- Browser WebMCP and Gaffer's own tools list the tool but are always refused it (neither has the crew switch).

Left for later. Whether the tool should bump the pipeline's `updated_at` (so a client's second call needs a fresh
read) and whether it should be able to name one part of a split stage.

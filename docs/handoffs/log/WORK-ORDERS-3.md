## WORK-ORDERS-3: A work order's crew is one the machine can run, keeps the backups, and says what ran (2026-11-28)

A work order could suggest a crew (`crew:` per tier), but the outside agent suggested blind, never learnt what ran,
cost the person their saved backups, and could not suggest at all over MCP. This makes the crew part of the contract
work both ways without taking the choice from the person. Design: `docs/superpowers/specs/2026-11-28-work-order-crew-design.md`;
plan: `docs/superpowers/plans/2026-11-28-work-order-crew.md`.

**Grammar and report (`internal/gaffer`)**

- `crew: heavy=claude/opus/high > codex > opencode`: up to 3 backups per tier after `>`. A backup equal to the first
  choice, or named twice, is dropped. Too many, an unknown agent or an empty `>` is a problem with its line.
- Slashes in a member: the first part is the agent; with three or more parts the last is the effort only when it is
  an effort word (`terminalproto.CrewEffortWord`: the CLI levels low, medium, high, xhigh, max and the chat-only
  `ultra` Codex offers; an `internal/acpagent` test fails if a built-in agent advertises one it lacks; `default` is
  never one, so the agent's default is an effort left out) and everything between is the
  model, slashes kept (`opencode/anthropic/claude-sonnet-4-5/high`); otherwise everything after the agent is the
  model. Two parts are always agent and model (`claude/high` is a model called high). An empty part is refused.
- A tier's reason in brackets: `tiers: code=heavy (parses untrusted input, twice)`, and `tier: heavy (why)` under a
  part. Commas inside the brackets do not split; an unclosed bracket, a bracket inside, text after it, an empty or an
  over-300-byte reason are problems with their line.
- Each stage line of the work report adds what was chosen and whether it was applied, in the Factory page's words:
  `- code: done (heavy) · Claude Code · opus · high effort · applied`, `· on its backup: <why>`.

**Crew options and the connection switch (`internal/api`, `internal/store`, `mcp/`)**

- `GET /api/v2/gaffer/crew-options?project=` and the MCP read `reet_list_crew_options`: the agents the project's
  machine can run as a Factory chat and has not reported signed out, up to 12 listed models each (favourites first,
  `and N more`) and the efforts offered, from what the controller already keeps. Nothing about plans or accounts.
- **May choose the crew for Factory work** (`mcp_connections.choose_crew`, off by default, owner-only from a signed-in
  browser, cleared when a connection is made read-only). With it on, `reet_start_outcome` applies a work order's crew
  to the stages of the tiers it names after checking every first choice, backup, model and effort against the
  options, refusing the whole start otherwise; Activity records `chose_crew`. With it off, behaviour is as before plus
  one sentence in the note. `reet_add_pipelines` refuses a crew on such a connection; `reet_check_work_order` takes
  `project_id` and answers `crew: {allowed, problems}`.

**Where the reason comes from (`internal/gaffer`, `internal/store`)**

- A stage stores `tierWhyFrom: "work-order"` when its `tierWhy` is a work order's (set by the parser on the MCP route
  and sent by the dialog on paste), so the Factory page says **The work order's reason** instead of **Gaffer's
  assessment**. The start request takes only that value or none; it is kept only with a reason, cleared when a sent-back
  stage is moved up a tier, copied when a stage is restarted, and kept in a template saved from the outcome. Outcomes
  stored before it read as Gaffer's, as they did. `reet_get_factory_outcome` does not return tier reasons, so it had
  nothing to relabel.

**Web (`web/src/lib`)**

- **Copy prompt for an outside agent** starts the clipboard write inside the click (`copyLater` in `clipboard.ts`:
  `navigator.clipboard.write` with a `ClipboardItem` whose text is a promise), so a browser that copies only during the
  click takes it; the crew options are read meanwhile. Without `ClipboardItem`, or if that write fails, it waits for the
  text and copies as before, then falls back to the copy-by-hand screen. The prompt ends with a **Crew you can suggest** block read from crew options:
  one line per agent, `- Claude Code (`claude`): models opus, sonnet and 3 more; efforts low, medium, high`,
  `models: any the agent accepts` where the machine keeps no list, then a line to suggest only from it. No project, or
  a machine that has not answered, is one line telling the agent to leave crew out.
- A suggested tier keeps the saved backups (minus one equal to the suggested first choice) unless the order names its
  own. The crew editor's Backup line says **Backups named by the work order, for this outcome only.** or **Your saved
  backups for this tier are kept.**; changing a backup takes the label off.
- The summary line adds `, with backups for Heavy`. A work order's reason shows beside its stage, and its parts, as
  **Suggested by the work order.**, also on a stage left on its default tier (where it had been hidden).
- Account → MCP access has the switch beside the merge one, with one sentence of what it allows. Activity says
  "… started an outcome and chose its crew".

**Checked.**

- `go vet ./internal/...`: clean. `go test ./internal/gaffer ./internal/store ./internal/api`: `ok internal/gaffer
  136s`, `ok internal/store 55s`, `ok internal/api 277s` (new: `TestAWorkOrdersTierReasonIsKeptAsTheWorkOrders`,
  `TestIntegrationSkillEveryCrewAndTierExampleParses`, a `tierWhyFrom` assertion in `TestMCPCrewIsAppliedWithTheSwitchOn`).
- `cd mcp && npm test`: 18 of 18. `cd web && npm run check`: exit 0, svelte-check 0 errors (new unit tests in
  `gafferOutcome.workorder.test.mjs` and `events.test.mjs`).
- Browser suites against a built UI: `work-order` (17 cases, new: backups and reasons at 390 px dark and 1440 px light,
  a changed backup losing its label, kept saved backups, the crew block in the copied prompt), `account-mcp` (new: the
  crew switch on and off, a failed save, 390 px dark and 1440 px light), `gaffer-outcome`, `gaffer-factory`,
  `factory-pieces`, `pathways-choice`: all exit 0. Screenshots of the plan review and the switch were looked at.
- Hooks tests: `Ran 31 tests … OK`. `mkdocs build --strict` and `python3 scripts/check-docs.py`: `Docs checks passed:
  77 pages`.
- The design detector on the changed files found one thing, the older connect-card stripe noted below.

**After the automated review.** The effort words first followed `ValidEffort` alone, so `codex/gpt-5/ultra` read as model
`gpt-5/ultra`; they now include every level a built-in chat agent offers (see above), and a crew naming `ultra` is
applied over MCP where the machine lists it.

**Fix wave after review.** Slashed models (above); the clipboard write inside the click (above); a model list the
machine marks partial is reported as `modelsPartial` and the note says such a model is checked when the stage starts;
an agent with no efforts named reads as `efforts_listed: false` rather than "no effort setting", so a valid effort is
not refused over MCP; Gaffer's own tools and Browser WebMCP are no longer told the owner can allow the crew switch; the
`work_order` tool description says what happens with the switch on and off; and a stage another model took over after
a usage limit reads `another model took over after a usage limit: <why>` in the report and on the Factory page,
instead of "on its backup" and "Balanced".

**Not checked.** A live run on a controller with a real machine and agents signed in, and a real MCP client starting
an outcome with the switch on. A screen reader. Safari and iOS were not run: the in-click write is checked in Chromium
with a stubbed clipboard that records it was called during the click before the crew list arrived.

**Known limits.**

- The crew list is what the controller last stored for the machine; a model added since its last list is refused over
  MCP until the list is read again (the person's own dialog reads it).
- The prompt names models, which earlier versions of the prompt left out on purpose. They come from the machine's own
  list, not from any account.
- `MCPAccess.svelte` keeps an older inset stripe on its connect card, which the design detector flags; it is not part
  of this change and was left as it looks.

**After merging main (28 November 2026).** Main's FACTORY-LIST-ACTIONS-1 hung the outcome's ⋯ menu from its button's
left edge under 600 px, which is right only when the session link wraps the header's actions onto a line of their own.
With no session link the button stays at the header's right and the menu ran off the right edge, so `work-order`'s
"Copy for your agent" could not be tapped (the suite failed on main too). On a phone the menu now hangs under the whole
header, across its width, in both layouts. `factory-pieces` checks both layouts at 390 px and `work-order` its own:
every item is on the screen and is what a tap at its centre reaches. Looked at in light and dark at 390 px.

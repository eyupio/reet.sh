## EFFECTIVE-PLAN-3A: Show what each Factory stage starts on before the start (19 December 2026)

This is the third item of stage 3A in [the roadmap](../../roadmap.md). It resolves findings 4 and 5 of
[start-matrix.md](../start-matrix.md) and shows finding 3. The scope was chosen by the owner: server checks, the MCP check, and
New Factory outcome's Confirm launch.

- **New Factory outcome's check** (`POST /api/v2/gaffer/outcomes/check`) now returns more than skills:
  - for each stage, the agent, model, effort and backups it will start on, with the starred defaults filled in;
  - the `limits` and `environment` (project, folder, microVM, YOLO and trust) the start takes.

  These are the values the start saves. `TestStartMatrixDelivery` compares them with the saved outcome.
- **Confirm launch** shows the checked values on each stage row:
  - a model or effort left blank shows the default it starts on, marked "(your default)";
  - a choice the controller answers differently gets a line, `Check · Starts on sonnet instead of opus.`

  The helper is `startsOn` in `gafferOutcome.ts`. A controller that does not send the new fields leaves the rows as they were.
- **The MCP check**, with `agent` and `project_id`, marks a stage whose tier the work order's crew named when that crew is not
  applied. It adds `requested`, which is what the crew asked for, and `changed`, which says why the stage runs on something else.
  It also answers `limits` and `environment`. `factory-contract/mcp.md` and the tool description say so.

Blocking an unmet hard requirement was already in place on both routes. The MCP check names it in `start_refusal`. Confirm launch
marks it "Cannot start" and keeps Approve off. Neither changed here.

Review fixes:

- Confirm launch shows a substitution only from a check of the plan on screen (`planSkillsFor`). After a change, it shows what was
  chosen until the next check answers.
- The MCP check also marks a stage whose crew line names other backups than the ones it will run with, and lists them under
  `requested.backups`.

**Checked:**

- `go test -race` of the start matrix and the work order tests;
- `go vet`, `npm test` and `svelte-check` in `web/`, and `npm test` in `mcp/`;
- the `work-order` browser suite against a fresh build, which includes a new block for Confirm launch, at 390 and 1440 in light
  and dark;
- before and after screenshots of the same Confirm launch;
- for the review fixes, `TestACrewLineWithOtherBackupsIsMarkedWhenNotApplied` and a `work-order` case for a check of an earlier
  plan. Each fails without its fix.

**Not done:** Start an agent shows no server check, since the matrix found no difference on the direct routes. Where the limits
should come from (finding 3) is for 3B. No microVM code was touched.

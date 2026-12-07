## STAGE-EFFORT-LIVE-1: A running stage's effort can be changed to the levels its own session reports (2026-12-07)

Why. The stage panel took its effort choices only from the machines' cached capability reports. When a machine's report
describes an agent but lists no thinking level for it (as it can for an OpenCode chat), the panel said "No effort
setting" and disabled the select, even though the running session showed levels such as max and the person could pick
one when they opened that session. So the stage's effort could not be changed for its next start.

What changed.

- `web/src/lib/crewChoices.ts` adds `offeredEfforts`: the machines' reported levels plus the levels a running session
  reports and the level it is on. With no live levels it returns the report unchanged. A small test covers the union
  and the unchanged cases.
- `web/src/lib/factory/StagePanel.svelte` reads the selected stage's live controls (`chatControls`) when that stage is
  the one in hand, once per session, and offers those `thought_level` values alongside the machine's report. The
  applied effort is offered too, so a failed live read still leaves the running level selectable instead of the
  disabled "No effort setting". The live values are used only while the chosen agent is the stage's own agent.

PR. [#1093](https://github.com/eyupio/reet.sh/pull/1093), branch
`reet/reet-d73c0c72a65f2db50bed30145c31b82f`.

Checked. `npm test` (147 files), `npx svelte-check` and `npm run build` pass. No Go code changed.

Not checked. The `stage-edit` and `gaffer-factory` browser suites were not run. Nothing ran against a real OpenCode
session whose descriptor omits the thinking levels; the live read is the path that fixes that report.

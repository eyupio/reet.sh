## EFFORT-VERIFY-1: model effort selection for starts and Factory outcomes was re-checked on main (5 December 2026)

Why. The effort selector for starting an agent and for Factory outcome runs is already on main. It arrived with the
model and effort work in PR #493 (agent starts) and PR #722 (Factory), then grew per-agent thinking levels and saved
defaults. A later test pass re-ran the feature's checks against main to confirm it still behaves; this entry records
what was run and what is still open, so the next person does not repeat it.

What changed. No application code. This branch held no unique commits because the feature is already merged, so this
entry is the record.

Surfaces confirmed at HEAD.

- Shared source: `web/src/lib/terminal/launchOptions.ts` (`launchEfforts`, `reportedEfforts`, `effortHelp`) and the
  effort vocabulary in `web/src/lib/models.ts`.
- Start agent: `web/src/lib/StartAgentDialog.svelte`, `web/src/lib/home/SessionComposer.svelte`,
  `web/src/lib/launch/LaunchBar.svelte` and `web/src/lib/launchBar.ts`.
- Factory outcomes: `web/src/lib/GafferOutcome.svelte`, `web/src/lib/GafferCrewSettings.svelte`,
  `web/src/lib/factory/StagePanel.svelte`, `web/src/lib/factory/AddPipelines.svelte` and
  `web/src/lib/factory/pathways/PathwayEditor.svelte`.
- Go: `internal/gaffer/outcome_effort.go`, `internal/gaffer/outcome_runs.go`,
  `internal/terminalbroker/chat_controls.go`, `internal/terminalproto/*` and the API wiring.

The behaviour that was confirmed.

- Levels come from each agent's own descriptor (`thought_level` values). When a descriptor names none, a start falls
  back to `START_EFFORTS` (low, medium, high); an empty value means the agent default, which preserves the old
  behaviour when nobody chooses.
- A provider that reports no effort support hides or disables the selector: `launchEfforts` returns only the empty
  value without `acpStartOptions`, and the help text asks the person to update reet on the machine. A Factory stage
  sent a level the machine does not report is dropped by the controller, which runs the agent default and records why.

What was checked.

- `web`: `npm run check` passes, svelte-check clean, 144 test files. Includes `models.test.mjs` effort cases
  (`launchEfforts`, `reportedEfforts`) and the launch, crew and Factory suites.
- `mcp`: `npm test` passes (18 tests).
- `go vet ./...` passes. `go test -race` passes in the store, api-1 and gaffer-2 shards, including the effort tests in
  `outcome_effort_test.go`, `effort_levels_test.go`, `chat_effort_refusal_test.go`, the outcome-start cases in
  `api/gaffer_outcomes_test.go`, `terminal_chat_test.go` and the terminalproto effort tests.
- Browser: `web/tests/start-agent.e2e.mjs` passes (exit 0) against a built preview. It covered the opencode chat effort
  combobox with and without machine start options, GitHub Copilot medium, AGY high, a prompt-driven effort surviving an
  agent change, clearing a stale or unsupported effort, and a project default carried into the launch body.

Not checked / open.

- The browser suite used the Playwright-cached Chromium because this machine has no system Chrome. CI installs Google
  Chrome, so the start-agent suite still needs confirming there.
- `TestMCPSetPipelineStageInHandTakesItForTheNextStartOnly` (api-2) is load-sensitive on this machine (updated_at
  conflict) and passes alone. `TestDoctorIsReadOnlyAndRedactsCredentials` and
  `TestPromptsAreBoundedAndDoNotConsumeLaterConfirmation` pass with an isolated `XDG_CONFIG_HOME`; they read this
  machine's `/root/.config/reet/token`.
- The gaffer-1 delivery race seen in the test pass has since been fixed by GAFFER-DELIVERY-TEST-RACE-1.

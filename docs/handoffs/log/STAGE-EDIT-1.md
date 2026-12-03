## STAGE-EDIT-1: change a running pipeline's stages from the Factory (3 December 2026)

Why. A pipeline's stages were fixed once its outcome started: the stages line and the stage list only printed the
agent, model and effort. The person can now open a stage and change what it runs on.

What changed.

- `web/src/lib/api.ts` adds `changeGafferPipelineStage`, `addGafferPipelineStage` and `removeGafferPipelineStage`,
  matching the server actions and routes added by the server part of this stage.
- `web/src/lib/factory/stageEdit.ts` is the pure rule set the panel offers: can a stage be changed, can it be
  removed (not the stage in hand, not done or started, not a pathway or split), and which missing stages can be
  added in pipeline order once one has started. The server still decides and its refusal is shown.
- `web/src/lib/factory/StagePanel.svelte` is the panel: a dialog that is a bottom sheet below 560 px. It shows the
  stage's agent, model, effort, tier and reason, and what the session was read back to be running (through
  `stageChoice`). It reuses `GafferModelSelect`, `crewEffortChoices`, `crewModelNote`, `agentOptionLabel` and
  `ClineSourceSelect`, and offers a restart for the stage in hand. Add and Remove keep pipeline order.
- `StagePipeline.svelte` now opens a stage at every size, including the dots the compact Factory list draws.
  `PipelineDetail.svelte` draws the panel in place on a wide screen, as the pathway inspector does, and as a sheet
  on a phone. `Factory.svelte` opens it from a list item's stages line through a new `onselectstage` on
  `WaitingItem.svelte`; the compact item's title is still the one button that opens the detail, so no buttons nest.
- Escape closes the panel. Controls are 44 px on coarse pointers; colours are the app's tokens.

Tests. `web/src/lib/factory/stageEdit.test.mjs` covers the change, remove and add rules. `web/tests/stage-edit.e2e.mjs`
opens a stage from the stages line at 1280 px and from the phone's bottom sheet at 390 px in light and dark,
changes its effort, sees it saved and closes with Escape.
The web suite, `svelte-check`, the build and the browser test pass. `go test ./internal/gaffer ./internal/api -run
'Stage|PipelineStage'` passes for the server part already on the branch.

Not done. The whole `internal/api` suite was not run to completion here, as its own part reported; the merge stage
should run it. Splitting a stage into parts is out of scope.

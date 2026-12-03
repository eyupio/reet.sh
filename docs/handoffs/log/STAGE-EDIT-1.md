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

## Review (same day)

Fixed in `ff162647`.

- The wide-screen panel is drawn in place, not as a dialog, so it had no Escape handler. It now listens for Escape
  and closes, but leaves Escape to a dialog or popover opened above it, so closing Plan limits over the panel still
  works. The browser suite caught that interaction while this review ran.
- After a save the page only updated its outcome list on the next read, which arrives later. Pressing Restart in the
  panel before that read was refused as stale. The panel's fresh outcome is now written into the page's list at once,
  then the read follows.
- The "this stage is in hand" note appeared for the first stage of a pipeline that had not started. It now needs a
  running stage, so a stage still to come says its change starts with it.

Checked in review. The whole `go test ./internal/gaffer` and `go test ./internal/api` suites, the web unit suite,
`svelte-check`, the web build, and the `stage-edit` and `gaffer-factory` browser suites all pass. `go test ./...` was
not run; no other package is touched by this change.

Left for a decision.

- A pipeline that has not started keeps its first stage: the server and the panel both treat stage 0 as the stage in
  hand. Removing it would leave an empty pipeline, but if the person expects to swap it out they cannot.
- A pipeline whose last stage is done but which is not yet marked done can still be offered an Add by the web helper,
  while the server refuses it because the insert would not fall after the stage in hand. The refusal is shown. This
  window is a transition state and was not changed.
- Changing a stage's worker leaves its configured backup and any earlier balancing history alone. Those describe the
  stage's own second choice, not the crew that chose the worker, so they were kept.

## Test (same day)

Filled the test gaps the review left open. `web/tests/stage-edit.e2e.mjs` now removes a stage that has not started and
adds one back in pipeline order through the panel, each checked against the request it sends. On a desktop it also
opens the inline panel in the pipeline detail, closes it with Escape while leaving the detail open, saves the stage in
hand, then presses Restart and checks the retry carries the revision the save returned rather than the one the page was
read at.

Checks. `go test ./...` passes except `internal/clientconfig` and `internal/lifecycle`, which fail only because this
machine's `~/.config/reet/client.env` already names a server and token; both pass with an empty `HOME`, and neither
package is touched by this change. `go test ./internal/gaffer -count=1` passes. The web unit suite, `svelte-check` and
the build pass. The `stage-edit` and `gaffer-factory` browser suites pass against the built UI.

## STAGE-EFFORT-KEPT-1: a stage keeps the effort the person saves (11 December 2026)

Why. On the Factory page, choosing an effort for a stage of a running pipeline and pressing **Save change** put the
choice back to **Default effort** straight away. The save ran the effort the machine's cached report did not list
through `effortNotReported` and stored the nearest lower level, or none, on the stage. The dropdown had offered the
level because a not-yet-started stage with an empty machine report is treated as unknown there, so the two disagreed.

What changed. `SetPipelineStage` and `AddPipelineStage` keep the effort as chosen and clear any old
`EffortNotOffered`. A stage still to come starts on it; the launch path already drops an effort the agent does not
offer at that moment and records why, so the drop now happens when the stage starts against the freshest report rather
than at save against a stale one. The model default fill is unchanged.

Checked. `go test ./internal/gaffer ./internal/api` passes, including the updated stage edit and MCP stage tests.

Not checked. Not tried against a live Factory page. The effort is still dropped at start when the machine still does
not offer it, as the note under the field says; only the save no longer pre-empts that.

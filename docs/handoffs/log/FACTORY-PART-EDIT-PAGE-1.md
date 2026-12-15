## FACTORY-PART-EDIT-PAGE-1: change one part of a split stage on the Factory page (15 December 2026)

Why. MCP-MODEL-REFUSAL-PART-EDIT-1 let the server and `reet_set_pipeline_stage` change one part of a split stage, but
the stage panel still said "A stage split into parts cannot be changed one part at a time", so a person had to use
the MCP tool or send a whole stage back.

What changed.

- `web/src/lib/factory/stageEdit.ts`: `stageChangeBlocker` no longer refuses a part. The panel already sends the
  stage's index in the pipeline's flat stage list, which the server reads the same way, so nothing else moved.
  Removing a part is still refused, here and on the server.
- `web/src/lib/factory/stageEdit.test.mjs`: a part is changeable; a done part is not.
- `docs/factory.md`: the `reet_set_pipeline_stage` row no longer lists split stages among the refusals.

Not run: the panel in a browser. The server side of the same change is covered by
`TestSetPipelineStageChangesOnePartOfASplitStage`.

Check. `cd web && node --test src/lib/factory/stageEdit.test.mjs`.

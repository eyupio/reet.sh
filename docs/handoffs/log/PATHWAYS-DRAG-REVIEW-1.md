## PATHWAYS-DRAG-REVIEW-1: a pathway drop is accepted on the line, not the whole canvas (29 November 2026)

**What:** the review of the pathway editor's drag and drop found one defect and fixed it in `e9cbc51a`.
`aim()` in `web/src/lib/factory/pathways/PathwayEditor.svelte` passed the dotted canvas's rectangle to `targetAt`, so on
a window taller than the line a stage released 20 px above the line still counted as a drop: it was added and the hint
said "Drop to add Design at place 2." The line's own rectangle is now passed instead, so above and below the line is no
drop. The `editorHintAbovePointer` browser test now asserts the hint says "Drop on the line to add Design." and that
releasing there leaves the pathway as it was.

**Why:** the hint, the function comment and the existing "outside the line nothing is offered" test all describe a drop
on the line. The whole-canvas behaviour contradicted all three and surprised the user on a tall window.

**Checked:** the drag was reproduced at 900×500 in `pathways.e2e.mjs` before the fix. After it, `npm test` (138 files),
`npm run check` (no errors or warnings), `npm run build` and `pathways.e2e.mjs` against the built UI all passed. The
changed `editorHintAbovePointer` test fails against the old `aim()` and passes with the fix.

**Not done:** touch was checked in Chromium emulation only; no real phone or tablet, and no iOS Safari, so hold-to-drag
timing and scrolling are unverified on hardware. Phone behaviour is unchanged: palette drag is disabled below 700 px
(tap to add or apply) and only existing cards can be hold-dragged to reorder.

**Decision left with the owner:** if the whole dotted canvas should accept a drop, revert `e9cbc51a`.

## FACTORY-STAGE-PANEL-1: A stage opened on a pipeline's detail comes into view (9 December 2026)

On a wide screen, choosing a stage in a pipeline's stages line opens `StagePanel` in place at the foot of the detail,
after the outcome's rows. The detail is a long scrolling pane, so the panel was drawn below the fold and the sticky
"What do you want to do?" bar covered its lower part. A person had to know to scroll, and the effort control and
save button were out of sight: the Plan section looked cut off and could not be changed.

What changed.

- `StagePanel.svelte`: the inline panel now scrolls itself into view once it is mounted (`scrollIntoView({block:
  'start'})` after a `tick`), with `scroll-margin-block-start: 8px` so it does not sit flush against the pane's top
  edge. The bottom of a tall panel still scrolls under the bar, but the fields and Save change are now in view. The
  modal sheet (narrow screens, and opening a stage from the list) is unchanged.
- `stage-edit.e2e.mjs`: asserts that after opening the inline panel its top is inside the pane, rather than below it.

Checked.

- `svelte-check`: 0 errors, 0 warnings.
- Browser, against a built UI: `stage-edit` passes at 1280 (inline panel), 390 light and 390 dark (modal sheet).

Not checked.

- No manual check at every zoom level; the browser suite covers the wide inline panel and the phone sheet.

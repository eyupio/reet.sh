## PATHWAYS-DRAG-VERIFY-1: The pathway editor's drag and drop was already built, so the code stage only checked it (29 November 2026)

**What:** no code changed. The work item assumed the pathway editor had no drag and drop, but the feature is already on
this branch and was shipped in PATHWAYS-2 and PATHWAYS-3. `web/src/lib/factory/pathways/drag.ts` holds `targetAt` and the
`draggable` action; `PathwayPalette.svelte`, `StageCard.svelte` and `PathwayEditor.svelte` use them for palette to
canvas, canvas to canvas, cancel, ghost, drop bar, cards rings and edge scrolling. `drag.test.mjs` covers slots, cards,
outside the canvas, vertical mode and empty lines; `pathways.e2e.mjs` covers palette drops, card moves, Escape, focus
loss, order refusals and touch hold versus swipe.

**Why:** writing the feature again would have duplicated the existing editor and risked regressing it.

**Checked:** `cd web && npm ci`, `npm test` (138 files), `npm run check` (no errors or warnings), `npm run build`, and
`pathways.e2e.mjs` against the built UI on port 4173. All passed. Nothing was found that needed a fix, so no regression
was added.

**Not done:** a free 2D canvas with pan and zoom is not this editor and is not covered by this feature.

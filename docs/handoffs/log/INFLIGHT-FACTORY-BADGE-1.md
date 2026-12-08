## INFLIGHT-FACTORY-BADGE-1: A long Factory badge wraps under the session name instead of running over the state word (2026-12-08)

On a phone, Continue working shows a session's name, its Chat and YOLO marks and a Factory badge (`Factory · Review 3
of 6`) on one line beside the state word (`Working`, `Connection lost`). The name was the only item allowed to shrink,
so it collapsed to nothing and the fixed-width Factory badge spilled out of the row and drew over the state word.

**Web (`web/src/lib/home/InFlight.svelte`)**

- `.name` now wraps (`flex-wrap: wrap` and a 2 px row gap), so the Factory badge drops to the next line when the row is
  too narrow rather than overflowing it. The name keeps its space and clips with an ellipsis as before.
- `.badge.factory` is capped at `max-width: 100%` and ellipsizes, so an unusually long badge still cannot leave the
  row.

**Checked**

- `web/tests/home-followups.e2e.mjs`: the Continue working row with a Factory session at 390 px keeps the badge's right
  edge clear of the state word and gives the title a non-zero width.
- Rendered the Continue working row at 390, 360 and 320 px: no badge/state overlap, no page sideways scroll.
- `web/tests/home.e2e.mjs` (Continue working and the width/theme/target matrix) and `home-followups.e2e.mjs` pass;
  `npm test` (147 files) and `svelte-check` are clean.

**Not checked / left**

- The machine strip still scrolls sideways on a phone, so the Add a machine tile peeks in from the right edge. That is
  the strip's existing side-scroll affordance, not a layout overflow, and is unchanged.

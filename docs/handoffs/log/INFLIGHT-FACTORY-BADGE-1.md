## INFLIGHT-FACTORY-BADGE-1: A long Factory badge wraps under the session name instead of running over the state word (2026-12-08)

On a phone, Continue working shows a session's name, its Chat and YOLO marks and a Factory badge (`Factory · Review 3
of 6`) on one line beside the state word (`Working`, `Connection lost`). The name was the only item allowed to shrink,
so it collapsed to nothing and the fixed-width Factory badge spilled out of the row and drew over the state word.

**Web (`web/src/lib/home/InFlight.svelte`)**

- The name, its Chat/Terminal mark and YOLO mark are one `.headline` item; the Factory badge is a sibling. `.name` wraps
  (with a 2 px row gap), so when the row is too narrow the Factory badge drops to the next line while the mark stays
  beside the clipped name. The name keeps its space and clips with an ellipsis as before.
- `.badge.factory` is capped at `max-width: 100%` and ellipsizes, so an unusually long badge still cannot leave the
  row.

**Checked**

- `web/tests/home-followups.e2e.mjs`: the Continue working row with a Factory session at 390 px keeps the badge's right
  edge clear of the state word and gives the title a non-zero width.
- `web/tests/sessions.e2e.mjs` ("every list says whether a session is a chat or a terminal"): the Chat mark still sits
  beside the clipped name at 1280 and 390 px.
- Rendered the Continue working row at 390, 360 and 320 px: no badge/state overlap, no page sideways scroll.
- `web/tests/home.e2e.mjs` (Continue working and the width/theme/target matrix) and `home-followups.e2e.mjs` pass;
  `npm test` (147 files) and `svelte-check` are clean.

**Not checked / left**

- The machine strip still scrolls sideways on a phone, so the Add a machine tile peeks in from the right edge. That is
  the strip's existing side-scroll affordance, not a layout overflow, and is unchanged.

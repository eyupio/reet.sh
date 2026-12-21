## OUTCOME-BLOCKER-FOOT-1: what holds Approve is said beside the button (21 December 2026)

Why. In New Factory outcome the line that says why **Review** or **Approve** is disabled sat at the end of the side
panel, which scrolls by itself on a wide screen, so it was below the fold: the button was dead and nothing in view said
why. On **Confirm launch** a start the controller refused wrote its error into the plan underneath, which is hidden
while confirming, unless an MCP connection was chosen. The person saw nothing at all.

What changed.

- `GafferOutcome.svelte`: the status line (`.status`), the limits warning and the start error moved out of
  `.work-side` into `.work-foot`, the sticky row that holds the buttons, in the full plan, the template plan and
  Confirm launch. Confirm launch now shows a start error there when no MCP connection is chosen (with one, it is still
  said under the connection). A paragraph in the foot takes a line of its own. Ids and `aria-describedby` are unchanged.
- `docs/design/factory-outcome/layouts.html`: three layouts for the whole flow (one column, checklist, summary sheet),
  each the same frame for a Gaffer plan, a work order and an agent through MCP. A mock to choose from; none is built.

No Go or API change.

Tests. `gaffer-outcome.e2e.mjs` checks the status line is in the foot with the button it describes.

Not checked. The side panel still scrolls by itself; that goes with whichever layout is chosen. No live machine.

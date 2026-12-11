## CHAT-MODEL-WIDTH-1: the Chat model value no longer collapses to an empty-looking chip (11 December 2026)

Why. In a live chat the composer toolbar's keyboard hint (`.hint`) is `flex: none` and kept its full width, while
`.model-controls` was the only item allowed to shrink (`min-width: 0`). On panes a little wider than the 900 px
container breakpoint the hint's ~270 px squeezed the model picker to its padding and chevron, so its `.value` span
had zero width and the **Chat model** control looked empty even though the selected model was in the DOM.

What changed.

- `web/src/lib/terminal/ChatPane.svelte`: a new `@container chat-pane (max-width: 1040px)` rule hides the keyboard
  hint first, before it can crowd the model. The existing 900 px rule still drops the hint and the star's word and
  lets the toolbar wrap. 1040 px is the smallest pane where the value still reads once the hint stays, which also
  keeps the hint (and so the star's place) at 1360 px so a corner toast does not sit over the star. The model's value is left alone, so it stays readable down to the narrow-pane layouts.

Tests. `web/tests/chat.e2e.mjs` now sets a 1300 × 900 touch viewport and checks `.model-picker .value` is visible, the
width where the hint used to squeeze it to nothing. `chat.e2e.mjs` and `chat-controls.e2e.mjs` pass, as do the web unit
tests.

Not checked. No live machines. The exact 1040 px cutoff was checked by measuring the rendered pane and value between 620 and
1600 px, at a mouse and a coarse pointer, rather than on physical hardware.

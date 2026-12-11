## HOME-INSTANCE-1: the home page's fork lets a reader move the instance, not a divider (10 December 2026)

Why. The divider between "Run it yourself" and "Have reet cloud run it" could only be dragged between 38 and 62 percent,
and all it did was reflow the two doors, so on a tablet it read as broken and proved nothing about the choice.

What changed.

- `docs/index.md`: the fork is now a stage. Each door ends in a dock, the reet.sh instance sits in the self-hosted dock,
  the You/Us ledger stands between the doors as one list, and four example machines run along the bottom. "Yours
  either way" became the caption under the machines. All the doors' copy, the install command and the
  `<!-- hosted-price -->` marker are unchanged.
- `docs/assets/javascripts/hosted.js`: the instance can be dragged to either dock, pressed, or moved with the arrow keys,
  and an empty dock is clickable. It lands on a light spring; the ledger's three pills wipe from You to Us in turn,
  the filled button follows it, and the script draws a wire from each machine to the instance with a dot climbing it to
  show the machines dial out. The dots stop off screen and under reduced motion. A live region says who now looks after
  what.
- `docs/assets/stylesheets/hosted.css`: the divider, puck and shared-row rules are gone; the stage, docks, instance,
  ledger, wires and machines replace them, from the site tokens only. At 1100 px the ledger moves under the machines;
  at 860 px everything stacks, the wires go and a tap moves the instance.
- Without the script the instance is drawn in the self-hosted dock and no wires are drawn.

Checked.

- `mkdocs build --strict` is clean, and `python -m unittest discover -s hooks -p '*_test.py'` passes (52 tests).
- In Chromium at 1440 by 900 (light and dark), 1024 and 390 wide: dragging to the cloud dock, the arrow keys back and a
  tap on a phone each changed `data-side`, the pills, the filled button and the live status, with no page errors.

Not checked.

- A real touch device, and Firefox or Safari.
- `scripts/capture-docs-workspace.mjs` was not rerun; the hero holds no product screenshots.

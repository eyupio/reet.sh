## DESK-MENU-VIEWPORT-1: DeskMenu measures itself to stay on screen and scrolls when taller than the viewport (29 November 2026)

Opening the `⋮` pane menu on a lower split pane (especially on a tablet or touch device with 44 px menu items and the
wrapped colour swatch row) clipped the bottom items (`Open in Sessions`, `Close` and the colour swatches) below the
viewport with no way to scroll to them. `DeskMenu` clamped `top` against a fixed `320` px estimate rather than its
actual rendered height, and `.desk-menu` had no `max-height` or `overflow-y: auto`.

What changed.

- `web/src/lib/desks/DeskMenu.svelte`: measures the menu's actual `offsetWidth` and `offsetHeight` (via `$effect` and
  `ResizeObserver`) and tracks window resizes. When the menu will not fit below `y`, it flips above `opener` if there is
  room there, otherwise clamps inside the 8 px viewport margin. `.desk-menu` now sets `box-sizing: border-box`,
  `max-width: min(280px, calc(100vw - 16px))`, `max-height: calc(100dvh - 16px)`, `overflow-y: auto` and
  `overscroll-behavior: contain`, with `flex-shrink: 0` on direct children so items never collapse when scrolling.
- `web/tests/desks-phone.e2e.mjs` and `web/tests/desks.e2e.mjs`: added checks that opening a lower split pane's menu
  keeps it within the 8 px viewport bounds with `Close` and `No colour` in view, and that shrinking the viewport shorter
  than the menu keeps it inside the viewport and scrollable to `Close`.
- `changelog.d/desk-menu-viewport.md`: added the user-facing changelog fragment.

Checked: `cd web && npm run check` (138 test files and `svelte-check`), `cd web && npm run build`, `go vet ./...`,
`web/tests/desks-phone.e2e.mjs`, `web/tests/pathways.e2e.mjs`, and `web/tests/desks.e2e.mjs`.

Not checked: a physical tablet browser (Android Chrome / iPadOS Safari).

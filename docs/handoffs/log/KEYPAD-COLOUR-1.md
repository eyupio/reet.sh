## KEYPAD-COLOUR-1: The on-screen terminal keyboard tints the action keys (25 December 2026)

The session and desk keyboards drew every keycap alike, so Enter, Esc and Ctrl+C were easy to miss among the typing
keys. They now carry a light pastel wash: green for Enter, amber for Esc and red for Ctrl+C.

**Web (`web/src/lib/terminal/TerminalPane.svelte`)**

- `keycap` adds `key-enter` and `key-escape` classes beside the existing `key-interrupt`, keyed off the values they
  send (`\r`, `\x1b`, `\x03`).
- Each class mixes the matching status token (`--good`, `--warn`, `--bad`) into the card colour with `color-mix`, so
  light and dark palettes take their own pastel without literal colours. Text stays on the status token and passes AA
  on the mixed background in both palettes. Hover keeps the wash and colours the border.

**Checked**

- Contrast calculated for both palettes: all three key tones meet 4.5:1 against their pastel background (lowest
  4.66:1 for Enter in light, 4.57:1 for Ctrl+C in dark).
- `cd web && npm ci && npm run check`: 175 test files passed and `svelte-check` found 0 errors and 0 warnings.

**Not checked**

- Not yet looked at in a browser by eye; CI browser suites cover the terminal UI.

**Review fix**

- The four added selectors use `.tools >` direct-child combinators, matching the AGENTS.md trap about expensive selector
  compilation in components with many snippets.

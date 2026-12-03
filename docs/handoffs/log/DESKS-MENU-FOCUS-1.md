## DESKS-MENU-FOCUS-1: The terminal actions menu keeps the keyboard when its focused item is disabled (2026-12-03)

The `desks` browser suite failed once in CI (`desks.e2e.mjs`, Escape left the terminal actions menu open) and was
listed in `flaky-tests.md`. The cause was a real bug, not the runner.

**Cause.** The menu focuses its first enabled item. When a selection exists that is **Copy selection**, whose
`disabled` follows `hasSelection`. A selection that clears while the menu is open (the search's selected match, or new
output) disables that button under the focus; the browser drops focus to the page, and Escape, Tab and the arrows no
longer reach the menu. In CI the search's leftover selection sometimes outlived the opening of the menu; locally it
was always gone first, so it never reproduced.

**What changed.** `TerminalPane.svelte`: while the menu is open, if focus is on the page body or on one of its items
that became disabled, the first enabled item takes it. The entry is gone from `flaky-tests.md`.

**Checked**

- A new step in `desks.e2e.mjs` selects a word by double click, opens the menu with Shift+F10 (Copy selection
  focused), clears the selection with the alternate screen, and presses Escape. It fails without the fix (focus lost,
  line 1465) and passes with it, 3 of 3. The step selects by double click because the search's selection clears at a
  moment that varies, which is the same race.
- `terminal-focus`, `terminal-lifecycle`, `session-workspace`, `terminal-phone` pass; `svelte-check` 0 errors.

**Not done**

- Two leads from the earlier entry were not the cause and were left alone: `terminalShortcut` also answers the key
  release of Shift+F10 (harmless: it reopens an open menu in place), and the browser's own `contextmenu` event (none
  was seen after Shift+F10 in the traces).

## TERMINAL-KEYS-1: Terminal search, the actions menu, earlier output and tab chords all work from the keyboard (2026-11-30)

The terminal's keyboard paths were the gap: search had no result count or Escape, the actions menu
needed a mouse, and earlier output had no keyboard exit. This closes those without new terminal
features, dependencies or protocol changes.

**What was built**

- Live search behaves like a terminal search. `Ctrl+Shift+F` / `Cmd+Shift+F` opens it (not
  `Ctrl/Cmd+F`, which stays the browser's find). Matches are decorated, and the status shows
  `current / total`, `N matches` when xterm declines to select above its highlight limit, or
  `No matches`. `Enter` and `Shift+Enter` move next and previous, `Escape` clears decorations and
  returns focus. Empty queries clear the decorations and the status; the arrows are disabled with
  no query or no matches. Search reads the local buffer only, so it still works while disconnected.
- The terminal actions menu opens from `Shift+F10` and the `ContextMenu` key, clamped by the same
  viewport rules as a pointer menu. The first enabled item takes focus, existing arrow/Home/End and
  Escape behaviour is kept, and `Shift+right-click` still reaches the browser menu.
- `Escape` anywhere in the read-only earlier-output overlay closes it and restores terminal focus,
  from the output region and its search field, in every loading/empty/failed/previous-snapshot
  state. `Shift+PageUp` remains the documented entry point.
- `Alt+Shift+[` / `]` / `1…9` now leave focus in the selected tab's active terminal, or its pane
  menu when there is none. Pointer and arrow-key tab selection keep their current focus behaviour.
- The desk's Keys dialog gains a **Terminal** section from `TERMINAL_KEYS`, listing search,
  next/previous match, Escape, earlier output, the actions menu, copy and paste. Shortcut tooltips
  were added to New tab, Split, Zoom, Close and Search.

Deliberately unchanged: paste review, copy-on-select and `Ctrl+C` interrupt without a selection,
OSC 8 links staying off, appearance and scrollback defaults, the read-only earlier-output snapshot,
the Alt+Shift keymap, the nine-pane limit and split sizing.

**Checked**

- `web/src/lib/desks/keys.test.mjs`: unique `TERMINAL_KEYS` entries covering every new route.
- `web/tests/terminal.test.mjs`: `ContextMenu` / `Shift+F10` classify as `context-menu`, and
  Ctrl/Meta/Alt variants stay terminal input.
- `web/tests/desks.e2e.mjs`: keyboard search with match position, Enter, Shift+Enter, empty query,
  no matches, the `N matches` count above xterm's highlight limit, and Escape from the field and the
  search controls; the actions menu by both keys including viewport clamping and first-item focus;
  Escape from both earlier-output states; and focus following tab chords.
- `web/tests/terminal-workspace.e2e.mjs`: the same keyboard search, actions menu and earlier-output
  Escape through the normal, non-shared toolbar; search of the local buffer while disconnected
  sending no input; and Escape while earlier output is loading, empty, showing a previous snapshot
  after a failed refresh, and loaded.
- `cd web && npm test` (138 files), `npx svelte-check` (0 errors), `npm run build`, and both e2e
  files above against a preview server all passed.

**Not checked.** No full Termius/iTerm2/WezTerm comparison: the expected audit document is not on
this branch, so this is the agreed keyboard slice rather than a gap analysis.

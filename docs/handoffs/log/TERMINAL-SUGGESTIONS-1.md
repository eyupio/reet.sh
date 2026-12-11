## TERMINAL-SUGGESTIONS-1: Suggestions while typing in a shell pane (2026-12-11)

A plain shell pane suggests commands where the person is typing. The list is drawn beside the cursor from three
sources reet already has, plus the controller command reference: lines typed and submitted in this pane (newest
first, 50), the account's saved commands, and the shell's saved Bash/Zsh history (first 200) when the machine
supports it. Agent panes keep their own input and are unchanged.

**What was built**

- `web/src/lib/terminal/suggest.ts` holds the tested helpers: `suggestCommands` (fixed source order pane, saved,
  history, reference; prefix match; no repeats; the typed line itself and lines with control characters excluded;
  8 rows), `lineAfterInput` (printable input, Backspace, Ctrl+U, Ctrl+C, Enter, Tab and escape sequences) and
  `echoMatches` (the typed line is on the ordinary screen at the cursor, so a hidden password prompt or an
  alternate-screen program such as vim shows nothing).
- `TerminalPane.svelte` tracks the typed line in the existing `onData` handler, pushes submitted lines to a pane
  cache, and opens the list after a 200 ms pause with at least two characters. It only opens on the normal screen,
  while live, with no scrollback, search, paste review, context menu or dialog open. Sources load once per session
  on the first eligible keystroke, one `AbortController`, and a failed read is swallowed.
- `CommandSuggestions.svelte` is a fixed-position listbox near the cursor with 44 px rows on coarse pointers.
  Down and Up move through it only while it is open; Tab (or Enter on a highlighted row) accepts without sending
  Enter; Escape or a click elsewhere dismisses. Accepting appends only the missing part of the command at the
  cursor, so the shell sees one edited line and nothing runs.
- Appearance gains **Suggest commands as I type**, on by default, stored in this browser as
  `reet-terminal-suggest`.

**Checked**

- `web/src/lib/terminal/suggest.test.mjs`: source order, dedupe, caps, typed-line exclusion, hidden characters,
  line editing and echo/alternate-screen cases.
- `web/tests/terminal-suggestions.e2e.mjs`: saved and history rows at the cursor, arrow keys, Tab completing the
  line with no Enter, Escape sending nothing, arrows returning to the shell when closed, the Appearance switch,
  and 44 px rows on a 390 px phone.
- `cd web && npm test` (148 files), `npx svelte-check` (0 errors), `npm run build`, and the new browser suite
  against a preview server.

**Not checked.** The suggestion list is not drawn against a real password prompt or a real alternate-screen
program beyond the buffer checks above; a prompt hidden by a program that still echoes (for example `read -s` on
some shells) is left to `echoMatches`.

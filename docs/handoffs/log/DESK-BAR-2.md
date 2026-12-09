## DESK-BAR-2: the Desk command bar and its Gaffer hand-off after review (9 December 2026)

A review of the command bar's completion and its hand-off to Gaffer found seven things worth changing. None was a crash;
each was a wrong or lost answer at a common moment. Six are changed here; the seventh is recorded below rather than
built.

What changed.

- `CommandBar.svelte`: a `~` path typed before the home folder is known now asks the machine for the shell's own folder
  instead of asking for nothing. That listing teaches the home folder, so `cd ~/w` completes rather than falling through
  to the Gaffer row. Before this, anyone who typed faster than the empty field's 200 ms pause saw **Ask Gaffer to do
  this** offered for a plain shell command.
- `CommandBar.svelte`: the Gaffer button and row now need the chat's session scope to be this pane's session
  (`askable`), because the words become that session's draft and are dropped when the scope is anything else. The desk
  publishes the scope in an effect, so for one frame after a pane change the button used to be pressable and cleared the
  line into nothing.
- `CommandBar.svelte`: Enter takes the row the arrows chose, and with no row chosen it runs the line as before. Tab still
  inserts, so the shell habit is unchanged. No row is drawn as chosen and no `aria-activedescendant` is set until an
  arrow chooses one, so nothing on screen promises Enter will insert. The field announces itself as a combobox with a
  list, whose pattern takes a chosen row with Enter; the app's other two suggestion fields already work that way.
- `CommandBar.svelte`: **Gaffer** opens the chat with nothing typed. An open desk hides the floating button and a desk
  pane has none of the other screens' avatar buttons, so this was the only entry point and it needed a line first.
- `CommandBar.svelte`: the button's reason for being off is one `gafferTitle`, not a nested ternary in the markup.
- `GafferChatWidget.svelte`: `entry` opens this session's chat (`mode = 'session'`) whether or not it carries words, so an
  empty hand-off is not left showing a general chat. The "Commands are off" sentence is set only after this chat's own
  permission is read, so a chat looked at before cannot be quoted at you.
- `commandBar.ts`: a `shortcut:` comment names the two limits (folders only, command names from what was run or saved) so
  the next person knows what to widen and why it is narrow; `const limit = max` is gone.
- `docs/desks.md` and `docs/gaffer-ai.md` say that Enter takes a chosen row and that Gaffer opens an empty chat.

Checked.

- `node src/lib/desks/commandBar.test.mjs`: 16 pass.
- `cd web && npm test`: the whole suite, 1604 tests in 147 files, all pass.
- `cd web && ./node_modules/.bin/svelte-check --tsconfig ./tsconfig.json`: 0 errors, 0 warnings.
- `npm run build`, then `node tests/desks.e2e.mjs` with a preview: the whole Desks suite passes, and with
  `REET_DESKS_ONLY=command-bar` the bar's next actions, completion, Tab, Enter on a chosen row, the hand-off into the
  chat's draft, focus back in the bar after the panel closes, and the Gaffer button enabled with nothing typed.
- `node tests/gaffer-chat.e2e.mjs` with the same preview: passed, so the entry point's other callers are unaffected.

Not done, not checked.

- **A line is still lost when the focus moves pane.** The review asked for it to be kept. The bar is drawn inside
  whichever pane holds the focus, so moving the focus or tab builds a new bar and any state inside the component goes
  with it: the browser run showed that. Keeping it means page-wide state or storage for a command line, which can hold a
  secret, so it was left alone rather than built. The browser run now pins what happens instead, so a later change to it
  is a deliberate one.
- Not opened against a real machine and a live Gaffer provider: the chat's routes are the test's synthetic answers, so
  what Gaffer does with a handed-over line is still unchecked end to end.
- The `~` fix is read from the code and covered by the browse stub only in the shape of the request; no browser run types
  a `~` path faster than the pause.
- Files and command names from the machine's `PATH` still complete nothing. That is written down as a `shortcut:` rather
  than built.

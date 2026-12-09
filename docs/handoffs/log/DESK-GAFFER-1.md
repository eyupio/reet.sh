## DESK-GAFFER-1: the Desk command bar hands a typed line to Gaffer (9 December 2026)

The Desk command bar completed folders, recent commands and saved commands, but a plain-English request had nowhere to
go: pressing Run sent it to the shell. Gaffer already had a chat for a raw terminal session, with terminal tools that
propose or run commands under an explicit per-session permission. This connects the two rather than adding a second
model path.

What changed.

- `CommandBar.svelte` gains **Gaffer** beside **Run** and an **Ask Gaffer to do this** row when the shell has nothing
  to complete, which is what a plain-English line looks like. Either hands the trimmed line to Gaffer's entry point and
  opens the chat scoped to the focused pane's shell. The row is offered for a non-empty line with no hidden character
  while Gaffer's widget is mounted; the button is off for a pane with no live shell or saved session, and says so when
  Gaffer is not available.
- `commandBar.ts` gains `askGaffer`, a pure row builder tested in `commandBar.test.mjs`. Keeping the row to an empty
  completion list leaves folder and command completion exactly as it was.
- `gafferContext.ts` widens the chat entry point with an optional `ask`; `GafferChatWidget.svelte` puts it in that
  session's draft and leaves it ready to send. It does not send by itself and does not change the terminal permission:
  when **Commands** is off it says how to set **Ask first** instead of granting anything.
- `DeskScreen.svelte` publishes the focused raw terminal as Gaffer's session scope, and clears it when the pane is not
  a raw terminal. A desk pane open as an agent chat therefore has no Gaffer scope.
- `App.svelte` now mounts `GafferChatWidget` on an open desk too, with `hideLauncher`. The desktop rule that kept the
  floating button off a desk still holds; the panel can only be opened from the command bar there. The widget removes
  the anchor padding while it is hidden so no strip is reserved beside a terminal.
- `docs/desks.md` and `docs/gaffer-ai.md` say where the hand-off is and what **Commands** means.

Checked.

- `cd web && npm run check`: all 147 test files pass and `svelte-check` reports 0 errors and 0 warnings.
- `node src/lib/desks/commandBar.test.mjs`: the new row for a plain line, a blank line and a line with a hidden
  character.
- `npm run build`, then `REET_UI_URL=… REET_DESKS_ONLY=command-bar node tests/desks.e2e.mjs` against a preview: the
  command bar still completes folders and runs only on Enter, a plain line offers **Ask Gaffer to do this**, and the
  **Gaffer** button is enabled on a live pane.

Review fix. Codex found that the Gaffer button was passed as the panel's return-focus opener, then disabled when the bar cleared
the line, so closing the panel could not return focus to the bar. The command input, which stays enabled, is the opener
now.

Not done, not checked.

- Not opened in a browser against a real desk and a live Gaffer provider. The chat's provider, approval and streaming
  paths are the existing ones; only the entry point and the pre-filled draft are new.
- The hand-off pre-fills the chat instead of sending. A person still sends it, so they can read it and choose the
  terminal permission in the chat first.
- The command bar's Enter still runs the typed line in the shell; the Gaffer row is chosen with Tab, the arrows or a
  tap, as the bar's other suggestions are.

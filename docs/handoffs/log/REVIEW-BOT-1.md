## REVIEW-BOT-1: a late favourite default, a saved Cline chat's source and a TUI-ended chat's Continue are fixed (2026-12-06)

The commits "Apply a favourite default that arrives after a new backlog item opens", "Keep a saved Cline chat's billing
source when its backlog item is edited" and "Offer Continue with history to a chat that ended in its TUI" fix three
findings the automated code review left on the pull request. Each was found by the review bot, was read against the code
at HEAD before it was fixed (all three still held), and has a test that was seen to fail first.

What changed.

- **A favourite default arrives late** (`web/src/lib/home/SessionComposer.svelte`). The composer asked for the favourite
  models without waiting and set the agent, model and effort at once, so a favourite marked as an agent's default
  showed only after the person changed project or agent. `defaults()` now records what it set, and for a new item,
  when the favourites read lands (`load()` true), it runs again only while the agent, model and effort are still those
  values. A choice made first is kept, a saved item is never re-defaulted, and the dialog's "unsaved changes" snapshot
  is moved with the default when nothing else was edited, so Cancel does not ask to discard a default the person never
  touched.
- **An edit changed the billing source** (same file, `save`). The saved request always carried the account's current
  default Cline source, or none when the machine's capabilities were unknown, so a title edit changed or cleared the
  item's own source while its model stayed source-specific. The composer has no control for the source, so an edit now
  sends the item's own `provider` while the agent is unchanged and it is still a Gaffer chat. A new item, or one whose
  agent or Gaffer/TUI choice changed, takes the account default through `launchSource`, as before (the backlog API
  refuses a source on anything but a Cline chat).
- **A chat that ended in its TUI had no Continue with history** (`web/src/lib/sessions.ts`,
  `web/src/lib/terminal/TerminalWorkspace.svelte`, `web/src/lib/sessions/SessionScreen.svelte`). The launch helper took a
  row that is no longer `structured` but still holds its `acpSessionId`, but the launch and the session screen's
  button still chose by `structured`. `continuationFor(session, machine, projects)` returns `{ launch, chat }`: the
  chat launch when `canContinueChat` holds (a structured row, or one holding a conversation id), else the terminal
  resume (`canContinue`) for a row that is not a chat. Both call sites and the chat pane's Continue use it, and the
  screen's button reads "Continue with history" when it reopens a chat and "Continue session" otherwise. A row that is
  still a chat is never turned into a terminal resume, as before.

Checked.

- Written first and seen to fail, for the stated reason: `session-board.e2e.mjs` (a favourite default delivered after
  the composer opened was not shown: the model stayed "Agent default"; an edit of a saved Cline chat sent the account's
  source on a machine that offers sources and no source on one whose capabilities are unknown), `sessions.test.mjs`
  (`continuationFor` did not exist) and `chat-recovery.e2e.mjs` (a TUI-ended chat row had no Continue with history).
  The guards beside them pass before and after: a model picked before the list arrived is kept, a new Cline chat takes
  the account default, a TUI choice sends no source, a Claude TUI row and a plain terminal row still get the terminal
  resume, and a row that is still a chat gets no terminal resume.
- `npm run check` in `web/`; the browser suites `session-board`, `chat-recovery`, `chat`, `chat-antigravity`,
  `chat-cline`, `chat-codex`, `launch-options`, `home`, `terminal-workspace`, `sessions` and `session-workspace`.

Not checked.

- The fixes were exercised in the mocked browser suites and unit tests, not against a real machine with a real Cline
  source or a real ended TUI chat.
- The Desks panes (`DeskScreen.svelte`) still offer only the terminal resume (`canContinue`, `continueLaunch`) for an
  ended agent pane, so a chat that ended in its TUI is not offered Continue with history there. The review did not name
  it and it was not changed.

## REVIEW-BOT-1: a late favourite default, a saved Cline chat's source and a TUI-ended chat's Continue are fixed (2026-12-06)

The commits "Apply a favourite default that arrives after a new backlog item opens", "Keep a saved Cline chat's billing
source when its backlog item is edited" and "Offer Continue with history to a chat that ended in its TUI" fix three
findings the automated code review left on the pull request. Each was found by the review bot, was read against the code
at HEAD before it was fixed (all three still held), and has a test that was seen to fail first. A review of those fixes
found two more problems and some gaps in the tests; the commits after those three close them, and what follows describes
the result.

What changed.

- **A favourite default arrives late** (`web/src/lib/home/SessionComposer.svelte`). The composer asked for the favourite
  models without waiting and set the agent, model and effort at once, so a favourite marked as an agent's default
  showed only after the person changed project or agent. `defaults()` now records what it set (`applied`, empty until it
  has run), and for a new item, when the favourites read lands (`load()` true), it runs again only if `applied` was set
  and the agent, model and effort are still those values. A choice made first is kept (an agent chosen first gets that
  agent's favourite, a model or effort chosen first is left alone), a saved item is never re-defaulted, and a composer
  whose project could not be found, so that no default was ever set, is left blank rather than given a silent agent and
  model. The dialog's "unsaved changes" snapshot is moved with the default only when nothing else was edited, so Cancel
  does not ask to discard a default the person never touched but still asks after a typed prompt or a chosen agent.
- **An edit changed the billing source** (same file, `save`). The saved request always carried the account's current
  default Cline source, or none when the machine's capabilities were unknown, so a title edit changed or cleared the
  item's own source while its model stayed source-specific. The composer has no control for the source, so an edit now
  sends the item's own `provider` while the machine and the agent are unchanged and it is still a Gaffer chat. A new
  item, or one whose machine, agent or Gaffer/TUI choice changed, takes `launchSource`: the account default on a
  machine that negotiated sources, none on one that did not (the backlog API refuses a source on anything but a Cline
  chat, and starting an item that carried a source to a machine without the feature is refused with 409).
- **A chat that ended in its TUI had no Continue with history** (`web/src/lib/sessions.ts`,
  `web/src/lib/terminal/TerminalWorkspace.svelte`, `web/src/lib/sessions/SessionScreen.svelte`,
  `web/src/lib/desks/DeskScreen.svelte`, `DeskPane.svelte`, `paneState.ts`). The launch helper took a row that is no
  longer `structured` but still holds its `acpSessionId`, but the launch and the session screen's button still chose by
  `structured`. `continuationFor(session, machine, projects)` returns `{ launch, chat }`: the chat launch when
  `canContinueChat` holds (a structured row, or one holding a conversation id, on a machine that keeps the agent's
  history), else the terminal resume (`canContinue`) for a row that is not a chat. A chat that ended in its TUI is now
  offered Continue with history in place of the terminal resume it was offered before, when its machine keeps the
  history; where it does not, the terminal resume is still offered, and Cline and Antigravity, which have none, are offered
  nothing as before. Both call sites on the session screen and the chat pane's Continue use it, and the screen's button
  reads "Continue with history" when it reopens a chat and "Continue session" otherwise. A row that is still a chat is
  never turned into a terminal resume, as before. A desk pane uses it for its card and its launch too: a chat
  continuation creates the session and then says "It is in Sessions." without binding it into the pane, because a pane
  cannot show a chat (the same notice an agent started as a chat gets); a terminal resume is bound as before. If the
  machine refuses the continuation because that conversation is already open as a chat, the controller answers with a
  closed row and status 200, so the pane shows "That conversation is already open as a chat." and not the notice. Its
  request id for the retry is kept after an uncertain failure (a timeout) and dropped after a stated refusal (400, 401,
  403, 409, 422), as the Sessions screen does, for the chat continuation and the terminal resume alike.

In a desk pane, a chat that ended in its TUI on a machine that keeps the agent's history is now offered "Continue with
history" in place of the terminal resume that used to bind into the pane; the only pane-bound action left for it is
"Start a shell here". That is intended, and the Sessions screen offers the same.

Checked.

- Written first and seen to fail, for the stated reason: `session-board.e2e.mjs` (a favourite default delivered after
  the composer opened was not shown: the model stayed "Agent default"; an edit of a saved Cline chat sent the account's
  source on a machine that offers sources and no source on one whose capabilities were unknown; moving a saved Cline chat
  to a machine that takes no source kept its source; a late favourite filled an agent and model into a composer whose
  project was not found), `sessions.test.mjs` (`continuationFor` did not exist), `chat-recovery.e2e.mjs` (a TUI-ended chat
  row had no Continue with history) and `desks.e2e.mjs` (an ended Cline pane offered only "Start a shell here"; a chat
  continuation the machine refused with a closed row still said "It is in Sessions."). A chat continuation on a pane whose session has a project while the
  project list cannot be read still starts, because the chat launch carries the project itself, and a refused one asks
  afresh next time; the existing desk test that a pressed-again resume repeats one request id now expects a new id
  after a 409 limit refusal and the same id after a timeout.
  The guards beside them pass before and after: a model picked before the list arrived is kept, a prompt typed or an
  agent chosen before it arrived still makes Cancel ask, an agent chosen first gets its own favourite, a new Cline chat
  takes the account default, a TUI choice sends no source, a Claude TUI row and a plain terminal row (on the session
  screen and in a desk pane) still get the terminal resume, and a row that is still a chat gets no terminal resume.
- `npm run check` in `web/`; the browser suites `session-board`, `desks`, `desks-phone`, `chat-recovery`, `chat-cline`,
  `launch-options`, `home`, `terminal-workspace`, `sessions` and `session-workspace`. `chat`, `chat-antigravity` and
  `chat-codex` passed on the first version of these fixes and were not rerun after the later commits.

Not checked.

- The fixes were exercised in the mocked browser suites and unit tests, not against a real machine with a real Cline
  source or a real ended TUI chat in a real desk pane.
- `loading-workspace.e2e.mjs` was not run for this change: it fails at "/sessions 390: toolbar moved horizontally" on the
  commit these fixes sit on, before any of them.
- The desks suite failed once in the block "the desk asks the browser to resize for the keyboard and fills the page it is
  given" (`web/tests/desks.e2e.mjs`, about line 1110: `meta[name="viewport"]` still had `interactive-widget` after
  going from a desk to `/desks`) on a first run against a freshly started preview, and passed on the next run and on the
  unchanged suite. Its cause was not found. An untested candidate: `resizeForKeyboard` (`web/src/lib/terminal/sizing.ts`,
  lines 159 to 163, called from `DeskScreen.svelte` at about line 138) restores the viewport meta it read when it ran, so
  desk screens that overlap or remount can run their restores out of order and leave `interactive-widget` set. That
  code was there before these fixes and nothing here touches it.
- Keeping the item's old source when a new model is chosen in the same edit is new behaviour from the second fix (before
  it, an edit sent the account default). A source that does not match a newly chosen model was possible before and still
  is. It is a known limit of the fix: the composer has no control for the source, so it is not resolved here.

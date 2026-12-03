## GRANT-DIALOG-1: one Session access dialog per connection (3 December 2026)

Why. Giving a connected client access to a session took two dialogs on Account → MCP access (Context access to read it,
Worker access to message it), each with its own session list, and nothing said that both were needed or which one a refusal
meant. In testing, a client held only a read grant and could not message the session, and the person could not tell why.

What changed.

- Each connection has one **Session access** button (the browser row has **Browser session access**). The dialog has one
  Session choice, with the first running session chosen, and two parts under it: **Read it** (the existing sharing choices,
  preview and save) and **Send it messages** (the existing worker permission and receipts). They stay separate
  permissions and are saved separately.
- Choosing "No session" shows account activity counts under Read it and a hint under Send it messages, since a message goes
  to one session.
- An ended session can be chosen to read. Send it messages says it has ended and offers no permission to give; an existing
  grant on it can still be stopped. This replaces the rule in GRANT-SESSIONS-1 that kept ended sessions out of the worker
  list.
- `ContextSharing.svelte` and `WorkerMessaging.svelte` take the session from the caller. Their own session pickers were
  only used by the two old dialogs and are removed; the Gaffer chat still uses both without a picker, as before.
- The messages from GRANT-HINTS-1 and `docs/mcp.md` now name the Session access dialog.

Checked.

- `npm run check` (143 test files, no type errors); `gaffer-worker.e2e.mjs` (running session chosen first, ended one
  marked and blocked, no session shows the hint, per-client and browser grants separate) and `gaffer-context.e2e.mjs`
  pass against a built UI.
- The dialog was captured at 1440 and 390 px in light and dark (running and ended session); no horizontal overflow.
- Go: `internal/gaffer`, `internal/store`, `internal/api` pass.

Not checked.

- Not seen on dev.reet.sh, and not with a real controller. The browser suites use a mocked API.
- Account activity counts and a session grant are still two saves; there is no single Save for both parts.

Left for later. The Gaffer chat's own Context sharing and Worker messages dialogs are separate and unchanged.

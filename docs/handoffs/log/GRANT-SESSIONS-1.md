## GRANT-SESSIONS-1: the grant dialogs list running sessions first and mark the rest (3 December 2026)

Why. The Context access and Worker access dialogs on Account → MCP access offered the 100 newest structured sessions in
one list, newest first, with nothing to say which were still running. In testing, the person granted access to ended
Factory sessions, one of which cannot take a message at all, and the session they meant sat among them.

What changed.

- `ContextSessionChoicesFor` (`internal/store/store_context.go`) returns each session's `state` and lists running sessions
  first, then by last update. Both dialogs and both MCP lists read it.
- Both dialogs label a session that is not running, for example "Old release (ended)" (`sessionChoiceLabel` in
  `web/src/lib/api.ts`).
- The Worker access dialog does not let an ended session be chosen, since it cannot take a message, unless it already has a
  grant, which stays selectable so it can be stopped. The dialog says only a running session can take a message.

Checked.

- `TestContextSessionChoicesListRunningSessionsFirstWithTheirState` fails without the ordering (the ended, more recently
  updated session came first) and passes with it.
- `npm run check` (143 test files, no type errors); `gaffer-worker.e2e.mjs` (running first, ended marked and disabled) and
  `gaffer-context.e2e.mjs` pass against a built UI.

Not checked.

- Not seen on dev.reet.sh. The open dropdown list of a native select was not captured in the light, dark and 390 px
  screenshots; only the closed dialog is.
- An old controller sends no `state`: the dialogs then show every session as before.

Left for later. One dialog that grants reading and messaging for a session together; there are still two, each with its
own session list.

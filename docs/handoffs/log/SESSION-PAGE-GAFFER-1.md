## SESSION-PAGE-GAFFER-1: "Look after this session" from a session page reaches Gaffer with that session in scope (2026-12-11)

Reported from a session page window: choosing "Look after this session" made Gaffer answer as if in general chat, with
no selected session, no worker history and no controller status, and decline the job. The session context was not
missing. `GafferChatWidget` read the rendered session via `$gafferSessionContext` but only used it as the scope when a
remembered widget-wide `mode` flag was `'session'`. Choosing "General Gaffer chat" once set that flag and it survived
navigation, so on another session page the widget still treated itself as general, resolved the scope to `''`, and the
action sent an empty session id into a general turn.

- `web/src/lib/gafferScope.ts`: new `gafferScope(contextId, generalFor)` derives the scope from the rendered session; a
  deliberate general choice applies only to the session it was made on.
- `web/src/lib/GafferChatWidget.svelte`: replaces the remembered `mode` with `generalFor`, so moving to another session
  page restores that session's identity. Every previous mode transition (handoff, typed line, goal prefill, history
  select, followed-session select) sets `generalFor` to match.
- Tests: `gafferScope.test.mjs` (reported path and null context) and a `gaffer-chat.e2e.mjs` block that goes general on
  session A and then runs the action on session B, which fails on the old code.

The reply from this path still runs the existing bounded, review-driven supervision (grants, goal, review budget,
expiry); nothing about polling or merge approval changed.

Not done: no live check results were read from the PR before this handoff was written; the merge stage confirms CI.

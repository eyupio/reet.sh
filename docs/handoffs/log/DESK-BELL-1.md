## DESK-BELL-1: A desk pane's Waiting word clears when its tab is in view (2026-12-07)

A shell that rang its bell said **Waiting** in its desk pane header and never changed, even after the person opened the
desk, because nothing on the desk screen marked a waiting session seen. The controller already derived waiting from
`bellAt > seenAt` and the `/api/v2/terminal/sessions/{id}/seen` route already cleared a plain bell; the desk just never
called it.

**What changed (`web/src/lib`)**

- `attention.ts` adds `clearedOnView`: true for a waiting terminal with nothing held open. A pending approval, question
  or terminal dialog keeps it waiting. A structured chat is excluded too: a desk pane shows only its **Chat** card, so
  opening the tab has not shown the conversation.
- `DeskScreen.svelte` marks those sessions seen while their tab is active and the browser tab is visible, once per
  session and bell (so a refresh cannot post twice), then refreshes the sessions and signals the other needs-you
  surfaces. A background browser tab marks nothing; a failed mark is retried when the sessions are next read.
- Unit tests cover bell-only, approval, question, terminal dialog, chat, working and quiet.

**Why this and not removing the word**

The word is not vestigial: waiting is a real controller state from a terminal bell or a held approval, and Home and the
session screen already surface it. The missing piece was the desk's path to `seen`.

**Checked**

- `npm --prefix web test`: 147 files passed, including `attention.test.mjs`.
- `svelte-check --tsconfig ./tsconfig.json`: 0 errors, 0 warnings.
- `npm --prefix web run build`.
- `REET_DESKS_ONLY=seen node tests/desks.e2e.mjs` against a preview build: the header goes **Waiting** then
  **Running**, with exactly one POST to `/seen`. The case fails without the change.

**Not checked**

- A live run on a real machine, confirming a real tmux `window_bell_flag` clears through the controller rather than
  only the store's `seenAt` comparison. The store compares `bellAt` against `seenAt`, and the peer's bell timestamp is
  monotonic, so re-reporting the same bell should not resurrect it; this was reasoned from the code, not observed.

**Known limits**

- The tab is the unit: every pane on the active tab is marked seen, including panes hidden by zoom or, on a phone, by
  the one-pane layout. A bell in a hidden pane of the visible tab therefore clears too.
- The word still says **Waiting** for a held approval or question while the person looks at it, by design.
- An older `word[data-status='waiting']` colour rule is overridden by the following `word[data-status]` rule; it is
  outside this change and left as it looks.

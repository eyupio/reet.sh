## DESK-WAITING-OFF-HOME-1: a desk session never waits for you on Home or in the bell (5 December 2026)

The owner, looking at dev.reet.sh, still saw desk sessions in Home's Waiting for you (five "Waiting" rows on a desk
named "Desk") and in the bell, and said they should not show in any status: the notifications were false positives, as
the desk sessions were fine and recover themselves.

### Why they were there

This was the design, not a stale deploy. DESK-HOME-1 (18 November) took desk sessions off Home's lists but, on the
owner's answer "Yes, only when it needs you", kept one that needed the person in Waiting for you and the bell, marked
"Desk <name>" and opening on the desk. A shell on a desk that is idle at a prompt counts as waiting, so every such
session did. The owner has now withdrawn that answer.

### What changed

- `whatWaits` (`web/src/lib/home/whatWaits.ts`) filters `sessions` through `offDesks`, keeping only a Factory
  pipeline's session, before it builds cards, and drops a Gaffer goal on a desk session. Home, the bell (`loadAttention`
  in `App.svelte`) and the tab title all use it, so one change covers all three. Its `desks` argument is now the desk
  list, not `{ desks, panes }`.
- The desk marking has no use now and is gone: `deskOf`, `deskHref`, `deskPaneReader` and the types around them, the
  `desk` field on `WaitingEntry`, the `desk` prop of `SessionWaitingItem`, the " · Desk <name>" in the bell, and the pane
  reads Home and the bell made after each poll. `deskSessions.ts` keeps `DeskRef` and `offDesks`, which the Sessions
  page and the session sidebar still use.
- `deskSessions.test.mjs` and `whatWaits.test.mjs` assert that no desk session, in any state, makes an entry or a card,
  that a template desk hides nothing, that no desks read hides nothing, and that a pipeline's session on a desk stays
  its Factory item. The desk blocks of `web/tests/home-waiting.e2e.mjs` now expect five entries, `(5)` in the title and
  the bell, and no desk link in the bell or on a phone.
- `docs/desks.md` and `docs/session-board.md` say desk sessions are never on Home.

### Left as they were

- The Sessions page and the session sidebar still list a desk session that needs the person, with its desk chip
  (DESK-SESSIONS-1). The owner spoke of Home and notifications; say so if they want that gone too.
- A Factory pipeline's session on a desk is still its pipeline's item on Home (a decision, an approval or a merge), as
  it was.
- With no desk list read yet (a failed first read, a non-writer), no session counts as a desk session, so they can show
  until a read succeeds; a later failed read keeps the last list.

### Checked

`npm test` in `web/` (144 files), `svelte-check` (0 errors, 0 warnings), `npm run build`, and
`node tests/home-waiting.e2e.mjs` against that build (Chromium from `/opt/pw-browsers`) all pass.

Not checked: the full browser suites other than Home waiting, the Go suite, and the page on dev.reet.sh itself.

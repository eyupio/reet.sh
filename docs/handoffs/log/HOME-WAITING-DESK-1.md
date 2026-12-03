## HOME-WAITING-DESK-1: the Home waiting suite answers its desk's attachments (2026-12-03)

Why. `gaffer-settings (2)` failed on pull request 1036 in `web/tests/home-waiting.e2e.mjs`: its last step opens
`/desks/desk1`, whose three panes ask `POST /api/v2/terminal/sessions/<id>/attachments` for a ticket. The suite did not
answer them, so whether they counted as unexpected depended on whether they were sent before its final check (they
were on CI, not locally).

What changed. The suite answers those three with a ticket, as `desks.e2e.mjs` and `desks-phone.e2e.mjs` do.

Tests. The suite passes locally.

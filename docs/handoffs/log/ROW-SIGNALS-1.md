## ROW-SIGNALS-1: a session's row says its changed files and pull request (31 December 2026)

- **The gap:** the marks for changed files and the pull request sit inside the row's button in the session list. The button
  has an `aria-label`, which replaces everything inside it, so the marks' own labels were never read. The pull request's
  state was otherwise only a colour and a hover.
- **The change:** `signalWords` in `web/src/lib/sessionInsights.ts` puts both in words and `SessionSidebar.svelte` ends the
  row's name with them. `pullWord` is the one copy of the order (conflicts, changes requested, failing, running, state);
  the hover uses it too. The labels nobody could hear are gone. Nothing changes on screen.
- **Checked:** `sessionInsights.test.mjs` and `session-workspace.e2e.mjs`.

**MicroVM code touched:** none.

**Not checked:** a real screen reader.

**Known gaps:** the row says "last known" for old changed files but not for an old pull request read, as the marks did.

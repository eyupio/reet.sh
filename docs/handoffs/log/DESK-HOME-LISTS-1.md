## DESK-HOME-LISTS-1: a desk session stays off Home's lists even while its Factory pipeline works (1 December 2026)

### The leak

Home lists its sessions from `listed` in `web/src/lib/home/Home.svelte`. It filtered desk sessions with
`offDesks(sessions, desks, new Set(factory.keys()))`, the shared helper introduced for this purpose. `offDesks` keeps
any session whose id is in the `keep` set, and Home passed every session that belongs to a Factory pipeline. A session
on a desk whose pipeline was working therefore skipped the desk filter, and showed again in Continue working, the
Planning board, the head's open-session count and the Projects running count. That is why desk sessions came back even
though the earlier change made them appear only in the Desk section.

Home already shows a working pipeline as its own Factory item (`factoryRecords` through `whatWaits`), so the session
itself never needed to stay. The fix drops the `keep` set from Home only:

```svelte
const listed = $derived(sessions && offFinishedFactory(offDesks(sessions, desks), factory))
```

No second predicate was added; the shared `offDesks` still defines what a desk session is.

### Surfaces checked

- `web/src/lib/home/Home.svelte` — Continue working, the Planning board, the open-session count and the Projects
  running count all read `listed`, so all four are fixed by the one call.
- `web/src/lib/sessions/SessionsPage.svelte:129` and `web/src/lib/terminal/TerminalWorkspace.svelte:212` — both still
  pass `needing` as the keep set, deliberately: a session that needs the person stays listed there. The `keep`
  parameter is therefore still in use and its signature is unchanged.
- The Desk page and `/api/v2/desks` were not touched, so what counts as a desk session and the Desk section's listing
  are as before.

### What was checked

- `npm test` in `web/`: 142 files pass.
- `npx svelte-check`: 0 errors, 0 warnings.
- `npm run build`: succeeds.
- `REET_UI_URL=... node tests/home-waiting.e2e.mjs` against a fresh build: passes, including the desktop Desk
  assertions, the Factory section and the `/desks/desk1` check.

Not checked: the full browser suite, and a CI run with the default `/usr/bin/chromium` (that binary is absent on the
machine used; the Playwright cache was used instead).

### Left alone

`fleetCards` in `web/src/lib/home.ts:157` still counts a machine's running sessions including desk sessions, while the
Home headings now leave them out. That count is a machine-level figure and predates this change, so it was not touched.
Whether the two counts must agree is still an open decision for the person.

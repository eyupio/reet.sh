## START-PAGE-2: A start has a page (24 December 2026)

Follows [START-PAGE-1](START-PAGE-1.md), from the same [plan](../../superpowers/plans/2026-12-24-session-start-page.md), tasks 3 to 6.
Being built: this entry is finished with task 6. No page posts a start yet; that comes with task 7.

What changed.

- `web/src/lib/terminal/starts.ts` has every word, time and rule of a start; `watchStart.ts` reads one until it has ended.
- `StartSteps.svelte` draws the steps, as a card and in a terminal's frame, from the same rows.
- `start=<request id>` in the address opens a start on its session's page: `SessionScreen` with `starting`, and `StartView` and
  `StartDetails` where the chat and the context panel will be. Its row is in the sidebar, in the place of its session's.
- `UserBubble.svelte` is the chat's own message, moved out of `ChatPane` so that a start's prompt is drawn by the same code.
- The server archives the session of a create that its machine refused, just before the start fails (`archiveRefused`).
- A start in a new microVM names the saved project that it was asked for, as `askedProjectId`, until it has its own.

Worth knowing.

- Every time on the page is the server's. The page keeps how far its own clock is from `now` in each read, and `stepTime` and
  `clock` are given the server's time.
- Only `GET …/starts/{id}` carries `launch`, `images` and `messages`. The page keeps them from the view before when the answer to a
  press has none.
- A row is as high as the tallest sentence it can have, so that none moves while a start goes on. A new stage in `stepText` must
  also be named in `StartSteps`.
- `web/tests/helpers/starts.mjs` answers the routes of a start as the server does. A change to a route's answer changes both.
- 'Change the setup' is drawn and does nothing until task 8. A start that has become ready keeps the pill "Starting" until
  task 6 opens its session.
- `startRows` decides which of a start and its session has the row. A failed start, certain or not, gives way once its session is
  listed as anything but `creating` or `lost`, because the server settles neither.
- In `TerminalWorkspace` a derived value that chooses between the session and the start reads both every time. While a session's
  components go, Svelte runs it once more with the old session; a start that was not read then no longer updates it, and the
  title stays that of the start before.
- A start has no project in the listing until its code is there, and a new one in a microVM is not among the projects for up to
  15 s after that. `projectName` takes the first that is found: its own, the one it was asked for (`askedProjectId`), then the
  repository. The sidebar has the row under that name, and in its own project's group once that is listed.
- The id of a Try again is kept (`retries` in `TerminalWorkspace`). When its answer is lost and the old start is gone, the page
  reads that id, or finds it in the listing, before it says that reet no longer holds the start.
- A create on record as `failed` with the code `not_found` was not refused: that is what an observed `lost` or `ended` writes. Its
  session stays listed, as it can come back, and the failed start goes on naming it (`askedSession`), for the page to show one row.
  So a session that a start names need not run: only `started` says that it did.
- An agent's start may ask twice, the second time without the starred effort. The first, refused, is archived too when the second
  starts.
- The clean-up of microVMs counts every session on one as use of it, also those out of history (`newestSessionOn`).

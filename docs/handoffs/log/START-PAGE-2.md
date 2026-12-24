## START-PAGE-2: The words and the steps of a start (24 December 2026)

Follows [START-PAGE-1](START-PAGE-1.md), from the same [plan](../../superpowers/plans/2026-12-24-session-start-page.md), tasks 3 and 4.
It goes on in [START-PAGE-3](START-PAGE-3.md).

What changed.

- `web/src/lib/terminal/starts.ts` has every word, time and rule of a start; `watchStart.ts` reads one until it has ended.
- `StartSteps.svelte` draws the steps, as a card and in a terminal's frame, from the same rows.

Worth knowing.

- Every time on the page is the server's. The page keeps how far its own clock is from `now` in each read, and `stepTime` and
  `clock` are given the server's time.
- Only `GET …/starts/{id}` carries `launch`, `images` and `messages`. The page keeps them from the view before when the answer to a
  press has none.
- A row is as high as the tallest sentence it can have, so that none moves while a start goes on. A new stage in `stepText` must
  also be named in `StartSteps`.
- `web/tests/helpers/starts.mjs` answers the routes of a start as the server does. A change to a route's answer changes both.

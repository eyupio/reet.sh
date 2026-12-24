## START-PAGE-2: A start has a page (24 December 2026)

Follows [START-PAGE-1](START-PAGE-1.md), from the same [plan](../../superpowers/plans/2026-12-24-session-start-page.md), tasks 3 to 6.
No page posts a start yet; that comes with task 7.

What changed.

- `web/src/lib/terminal/starts.ts` has every word, time and rule of a start; `watchStart.ts` reads one until it has ended.
- `StartSteps.svelte` draws the steps, as a card and in a terminal's frame, from the same rows.
- `start=<request id>` in the address opens a start on its session's page: `SessionScreen` with `starting`, and `StartView` and
  `StartDetails` where the chat and the context panel will be. Its row is in the sidebar, in the place of its session's.
- `UserBubble.svelte` is the chat's own message, moved out of `ChatPane` so that a start's prompt is drawn by the same code.
- `ChatComposer.svelte` is the chat's own message box, moved out of `ChatPane` in the same way, for writing to a start.
- A start that has started becomes its session on the same page: `becomeSession` in `TerminalWorkspace`. `StartReady.svelte` is the
  line that is left of it in the chat, by the `opening` prop of `ChatPane`.
- The server archives the session of a create that its machine refused, just before the start fails (`unlistRefused`).
- A start in a new microVM names the saved project that it was asked for, as `askedProjectId`, until it has its own.

Worth knowing.

- Every time on the page is the server's. The page keeps how far its own clock is from `now` in each read, and `stepTime` and
  `clock` are given the server's time.
- Only `GET …/starts/{id}` carries `launch`, `images` and `messages`. The page keeps them from the view before when the answer to a
  press has none.
- A row is as high as the tallest sentence it can have, so that none moves while a start goes on. A new stage in `stepText` must
  also be named in `StartSteps`.
- `web/tests/helpers/starts.mjs` answers the routes of a start as the server does. A change to a route's answer changes both.
- 'Change the setup' is drawn and does nothing until task 8.
- The page goes on to the session once the session is listed and no message is on its way. With an answer still out it is not
  known whether the text belongs to the start or in the chat's box. If that answer is lost, the page sends the message once more
  under its id (`unsettled` in `TerminalWorkspace`): the start says 200 if it ever had it, and `start_ended` if not. Only then
  does the text go over.
- If the second answer is lost too, nobody knows whether the agent has the message. The text goes over with its id, so the chat's
  queue does not take it twice as long as that chat stays open and the text is sent as it is. Edited, or after a reload or a look
  at another session, it is a new message, and the agent may then get it twice.
- What was typed goes over with its cursor and focus. `StartLeft` has all of it, and only the chat that opens at that moment gets
  it. A draft that the chat had comes first, then an empty line, then what was typed.
- Nothing may move when the page turns: the header, the strip under it, the prompt and the box are as high for a start as for a
  chat. A change to the height of one of them in `SessionScreen`, `ChatPane` or `StartView` needs the same in the other;
  `start-page.e2e.mjs` measures every frame. The chat that follows a start begins at the top (`.log.still`), any other at the end.
- The prompt is one row that never goes: it stands in for the first message until that is read (`first` in `ChatPane`).
- A listing names a start that has started only when it asks for its session. `refresh` keeps one that it knows until such a
  listing does not have it, or its line would come and go. In a session that is opened by its row, from a start that the page
  did not see through, the line comes with the next listing, up to 15 s later.
- Only a read says which messages the chat did not take, so the page reads the start of an open session once (`startsRead`).
- A chat's queue knows an id for as long as its session is there, so a message can be sent again under its id. The page has that
  id only as said above: a chat's draft is kept without one.
- A box takes 8,000 bytes for a start and 2,000 for a chat. A longer text that goes over stays in the box, and the chat says so.
- What is typed on a start's page is kept as every chat's draft is, by `drafts.ts`, under the start's request id. So it is still
  there after another session, after a reload, and after Home, the Factory and the Sessions list, which each load a new document.
  Try again takes it along to the new id, and Dismiss removes it.
- Once the start's session is there the text goes to that chat, once: into its box, or into its draft while the chat is not open.
  A document that did not open the start's page leaves the text where it is until the chat is opened, for the page may be open in
  another tab. It then comes with the listing that names the start, up to 15 s later.
- What is still lost: text for a start that the server had let go of before anything showed its session again.
- What became of a message is in memory alone (`writings` in `TerminalWorkspace`). A reload while its answer is out, or after that
  was lost, leaves the text in the box without its id. If the start has the message it is among the queued ones too, and sent
  again from the box the agent gets it twice.
- The page says that reet restarted only when it last read the start less than ten minutes before. After that the start may have
  begun its session and been let go of.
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
  An answer that comes after the listing is older than what the page has, so `goOn` keeps the newer of the two.
- A start names the session it asked for whatever became of it, unless its machine refused (`askedSession`), for the page to show
  one row. So a session that is named need not run: only `started` says that it did. A create on record as `failed` with
  `not_found` was not refused: that is what an observed `lost` or `ended` writes, and its session stays listed.
- An agent's start may ask twice, the second time without the starred effort. The first leaves the list as the second is asked
  for, and `plan.again` is then the second, which the start names and is uncertain about.
- An agent, Gaffer or a machine is told that a session did not start when its machine answered with a refusal the broker has no
  error for, or with a lost session: such a start counted as started before. When the create was never answered they are told that
  the agent may have started, or they would ask for a second one.
- The clean-up of microVMs counts every session on one as use of it, also those out of history (`NewestTerminalSessionOn`), and
  keeps a microVM whose sessions cannot be read.

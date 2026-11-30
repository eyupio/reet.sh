## DESK-SESSION-UX-1: Desk says what happened to a shell, and finds a running one (30 November 2026)

Desk's connection and session-management copy was tightened without changing the saved desk shape, the terminal
connection, or any API route. Desk connects to enrolled reet machines, not arbitrary SSH hosts.

What changed.

- `web/src/lib/desks/paneState.ts`: a browser-only `machineOffline` state separates a machine that is not reporting
  from an attachment that dropped. A running pane on an offline machine, and a reopen refused with `offline`, now show
  `machineOffline`. A dropped attachment on an online machine, and a live pane whose connection dropped, stay
  `reconnecting`. Both cards keep the terminal mounted, offer Retry now, and say that typed input is not resent. Their
  words differ: the machine card says the machine is not reporting and the shell may still run; the attachment card
  says the connection was interrupted and reet keeps trying.
- `web/src/lib/desks/DeskPane.svelte`: `machineOffline` keeps its terminal mounted like `reconnecting`, and has a
  header word.
- `web/src/lib/desks/NewTabDialog.svelte`: the dialog is New shell by default. A bad folder is a local field error:
  the folder field takes focus, is marked invalid, and its message is associated with it; no request is sent. A failed
  start keeps the machine and folder, and the submit becomes Try again. With no machine that can open a terminal the
  dialog says so, offers Connect a machine to `/machines#connect-machine`, and sends nothing.
- `web/src/lib/desks/DeskScreen.svelte`: the empty-desk button is New shell…; the empty-desk copy says desks are saved
  to the account and show in another browser. A create that gets no usable answer (timeout, network failure or a 5xx
  other than the 503 machine message) says no answer came back and that retrying will not start a second shell.
- `web/src/lib/desks/addSession.ts` and `AddSessionDialog.svelte`: with more than six sessions on offer, Find a
  running session filters them by title, machine or the desk they are on, ignoring case and surrounding spaces. The
  recency order is kept. A hidden selected session is replaced by the first visible one or none; no match offers
  Clear search, with Add/Move disabled. The search lives only in the dialog.
- `web/src/lib/desks/paneState.test.mjs`, `addSession.test.mjs` and `web/tests/desks.e2e.mjs`: cover both pane cards,
  every state, the search helper, the folder error, a retained failed start with Try again, the no-machine
  Connect-a-machine path, the no-answer sentence, and a pane on an offline machine.

Checked: `npm run test` (138 files), `svelte-check`, `npm run build`, `web/tests/desks.e2e.mjs` and
`web/tests/desks-phone.e2e.mjs` against a preview.

Not checked: a real phone and a real machine going offline mid-session; the browser suite simulates both.

## HOME-RESUME-DESK-1: Home resumes a Desk and shows what waits in Desk shells (10 December 2026)

Why. Stage 2 of the Reet usability plan. On main (`abac4c1`) Home and the bell hid every Desk session, so a Desk shell
waiting on an approval was invisible outside the Desk (`home-waiting.e2e.mjs`: 5 entries where 6 were due). With only
Desk shells live, Home said "No sessions running." There was no way back to a Desk from Home, a Desk deep link to a gone
pane failed silently, and Reopen said "Reopened" for what is a new shell.

What changed.

- `home/whatWaits.ts`: a Desk session joins the one shared attention record only while it holds something that a look
  cannot clear (a waiting card that is not `markSeen`: a pending permission, question or terminal question). It appears
  once, its href is `/desks/{desk}#{session}` and its line names the Desk. Off-Desk sessions and Factory folding are as
  before, so a Factory-owned decision is still one Factory item. Opening the pane changes no permission state.
- `desks/DeskScreen.svelte`: `#{x}` matches a pane id or a pane's session id, rings the pane briefly (no motion with
  reduced motion), and when nothing matches says "That shell is no longer on this desk..." instead of nothing.
- `home/Home.svelte`: "Resume desk {name}" when the Desk last opened in this browser (`reet.desks.last.{user}`, written
  by the Desks page) still exists, otherwise "Open Desks"; on phones it sits above Waiting for you. Not called "last
  used". The summary counts "N shells on Desks", marked "(last known)" when the Desk read failed. Continue working gains
  "On your Desks" (up to three live Desks, then "All N desks"). `StartWorkbench` and `InFlight` say "Nothing running
  outside your Desks." when Desk shells are live. A failed Desk read is said as such; its shells then list as ordinary
  sessions, as before.
- `desks/DeskPane.svelte`: "Reconnected to the same shell." after the same session id goes reconnecting and comes back
  live (a retry passes through connecting and resynchronising, so the pane remembers which session dropped). A new
  session id never says it. Reopen says "Opened a new shell in {folder}."; Reopen all "Opened N new shells.".

Tests. `whatWaits.test.mjs` (a Desk session waits only with something to answer, once, at its pane). In
`home-waiting.e2e.mjs`, Desk scenarios at 1440, 390 light/dark and 834 dark cover:
- one card plus title and bell at 6;
- the deep link focusing the pane, and a gone pane explained;
- Resume desk after a visit, and Open Desks above Waiting with 44 px on touch and no sideways scroll;
- only Desk shells, and a failed Desk read.

In `desks.e2e.mjs`:
- a pane retried after a dropped socket says it reconnected and its neighbours do not;
- Reopen says "Opened a new shell in ~/PROD_reet." and not reconnected;
- the Reopen all wording.

Not checked. Fixture APIs only: no live machines, no physical phone or tablet (Chromium emulation). Viewer access was
not exercised separately: a viewer sees the same cards the existing permission rules allow. Resume desk is per browser,
not per account. The reconnect line relies on the client's connection states; it cannot prove a process inside the
shell survived, only that the session is the same one.

Next. Stage 3 of the plan.

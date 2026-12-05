## NEEDS-YOU-SEEN-1: waiting sessions can be marked seen, one at a time or all at once (5 December 2026)

Why. A person with several terminals that had rung the bell could only clear their Needs you entries by opening each
session: the bell and Home's Waiting for you gave a plain "Waiting for you" entry no Mark seen (only failed, to review and
stopped entries had one), and nothing cleared several at once.

What changed.

- `needsYou` (`web/src/lib/home.ts`): a waiting card's `markSeen` is `!hasPending(s)`. A bell with nothing held open is
  cleared by the seen route (the server derives waiting from `bell_at > seen_at`); an approval, a question or a terminal
  dialog keeps `markSeen` false, as the attention contract keeps them counted until answered.
- `seenable` (`homeWaiting.ts`) names the sessions in a list that a look clears. Factory items, Gaffer goals and new
  skills have no seen state and are never in it.
- `MarkAllSeen.svelte` (shell) is the one button, used by the bell (in a sticky header, so it stays in reach while a
  long list scrolls) and Home's Waiting for you. It shows from two clearable entries up, says "Mark all seen" when that is
  every entry and "Mark N seen" otherwise (with a title saying the rest need an answer).
- `onseen` now takes any number of ids (`Bell`, `AppShell`, `App.svelte`, `Home.svelte`); a bulk press sends one seen
  request per session and reads the lists once. Focus goes to the first entry left, else the bell or section head.
- The bell shows the question line of a terminal dialog, as Home does; before, such an entry said only "Waiting for you".

Checked. `home.test.mjs` (a bell is markable, an approval, a question and a dialog are not), `homeWaiting.test.mjs`
(`seenable`), `home.e2e.mjs` "Mark all seen clears what only needs a look and leaves what asks" at 1440 light and 390 dark
(bell and Home, the approval untouched, focus not on the body), `svelte-check`, and the renders at both sizes.

Not done. Nothing dismisses a Factory decision, a Gaffer goal or a new-skills entry: they have no seen state, and hiding
them would break "bell count = Home count". There is no bulk route: it is one request per session, at most the 100 the
list carries. The Sessions page and its sidebar badge still clear only by opening a session.

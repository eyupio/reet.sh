## START-TERMINAL-1: A plain terminal starts as an agent does (25 December 2026)

Follows [START-TERMINAL-0](START-TERMINAL-0.md): part 4 of
[the design for starting a session](../../superpowers/specs/2026-12-23-starting-a-session-design.md), whole.

What changed.

- **New terminal** in Sessions (`TerminalForm.svelte`, which was in `TerminalWorkspace`) and on Home posts one start with no agent, and goes
  to its page. The server makes the microVM and opens the shell. The page's own wait for a microVM is only a desk's now (`vmForTerminal`).
- The page draws the steps in the terminal's frame, and the shell comes under them without a reload. They stay over a terminal, an agent's
  too, until they are put away: `StartReady` with `terminal`, `showsSteps`, and `readStarted` in `TerminalWorkspace`, which holds a start
  whose session is there.
- 'Change the setup' of a terminal opens the terminal's form filled in, and the microVM from before is used while it is there.
- A quick shell asks again by itself after a lost answer (`unheard` in `TerminalWorkspace`, for each machine): the form no longer does it.
- After a restart, whoever started a plain terminal is no longer told that its prompt was not kept: it has none.
- The page of a failed start said that its microVM "is kept too", next to 24 hours. It says now that it stays for about half an hour, or a few
  minutes when the start itself took longer than that, for agents as well.
- The help pages say all this: [A plain terminal](../../start-agent-session.md#a-plain-terminal).

For part 5 (the Factory).

- `postStart` and `startHref` are all that a page needs to post a start and show it. `terminalAsk` makes the post of a shell, with `empty` for
  a microVM without code, and `terminalFailure` says what a refusal means: `lost` keeps the request, anything `definite` lets go of it.
- `TerminalRuns` takes `was`, `line` and `chosen`, for a form that is filled in from a start.
- `StartReady` with `terminal` is a band over something that is running, in the colours of that terminal (`terminalPaint` in `appearance.ts`).
- In the tests, `serveStarts` and `terminalStarts` (`web/tests/helpers/starts.mjs`) answer as the server does.

Worth knowing.

- A shell's screen is drawn whole when a browser joins it, so nothing can be written into it: the steps stand above it, and the shell gets the
  rows that are left. Putting them away changes its size.
- A shell on the machine itself with no code has no band, as nothing was waited for. The rule is `showsSteps` and nothing else.
- `definite` is the one rule for whether a refusal is certain: under 500, or with a code. A new refusal of the server needs a code.
- The 30 minutes are `temporaryGrace` on the server and `VM_LEFT_MS` in `StartSteps.svelte`. Change them together.
- A microVM with a copied folder goes at the same time as the others, once its work is back beside the folder.

Still open, for a person who uses reet.

- **Open terminal** on Machines (`?new=shell`) asks with a new id at each load, so a lost answer and then a reload can make a second shell.
- A machine that was full when a lost press reached it refuses that press for good, so pressing it again stays refused until a reload. For
  the older address `?open=1` that lasts until the tab is closed. The refusal needs a code to tell it by.
- On Home a second press in the moment before the next page comes posts a second start.
- In a form filled in from a start, a project that was deleted meanwhile leaves the folder empty without a word. A new microVM in place of the
  one from before takes **Cancel** and a new form.
- When the machine of the old start is not listed, **Runs** and **Code** are still filled in from it for whichever machine is chosen.
- No test covers a lost answer while the form asks whether the shell may open on the machine itself, or a project that is moved or deleted
  while the form is open.

Checked: the server's 165 tests of starts with `-race` (the whole Go suite is left to CI), the web client's unit tests and type check, and 29
browser suites on one build, `start-page`, `vm-start`, `terminal-start`, `home`, `desks` and `terminal` among them. By hand, in Chromium against a
real server, machine and tmux: a terminal in the home folder, in a folder, and in one that is not there and then set up again; one started from
Home, its page closed and found again in the panel; a reload while one starts; ✕ and then a reload; `exit` with the steps over the shell; an
agent in a terminal; and a machine that stopped answering, where **Try again** found the shell that it had made. Light and dark, at 390 px
and 1440 px, and with reduced motion.

Not checked: real microVMs, as that machine offers none, so nothing here has seen a real one made, left or used again. For a person with one:
an empty one, one with a project's code, and a page that is closed while they start. Nor a restart of reet while a terminal's microVM is
made, Safari, Firefox, a phone in the hand, and a screen reader. The tests simulate a phone's keyboard, and that the focus leaves the steps as
they are hidden is tested for theatre view alone.

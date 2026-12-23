## START-SERVER-3: A failed start the server carries can be tried again or dismissed (23 December 2026)

Follows [START-SERVER-2](START-SERVER-2.md), from the same [plan](../../superpowers/plans/2026-12-23-server-start.md).
Server only: no page uses it yet, and nothing under `web/src` changed. In progress: this entry covers the plan's task 6
and grows with the rest.

What changed.

- `POST …/starts/{id}/retry` goes on from where a failed start got to. Code that is in place is used where it is; a VM
  that has gone is made again, and the start says so (`vmRemade`). Skills are looked at again, and YOLO that its person let
  go of stays off.
- When the machine was asked for the session and never said what became of it, the start says `uncertain`, and Try again
  sends that very create under its own id. So there is one agent, whichever way it had gone.
- A start that could not get a project from GitHub into its VM says whether the project's folder can be copied instead
  (`canCopy`), and Try again takes `from: "folder"`.
- `POST …/starts/{id}/dismiss` lets go of a start that has ended.

Worth knowing.

- The new start takes the old one's place only once it is held (`takeOver` in `start_again.go`). A retry that is refused
  leaves the old start as it was.
- `uncertain` is read from the create's record, not from the error (`TerminalCreateOpenFor`), and does not look at whether
  the account is active: one that was switched off while its create was out made a second agent in a test.
- After a lost reply that came to nothing, Try again takes two presses: one hears that, the next starts the agent.
- Only a browser's start can be tried again. Dismissing one from MCP, Gaffer or `reet agent session start` hides it here,
  and its caller can read how it ended for ten minutes.
- Not checked on a real machine or microVM; the tests use the fixtures.

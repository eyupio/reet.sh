## APPROVE-LONG-1: A long command can be read and allowed on the Factory page (22 December 2026)

Found in checkpoint C's trial: the agent asked to push and open its pull request in one command, longer than the 240
characters the session list holds. The card said "Too long to show here" and turned **Allow once** off, so the person had to
find the session's chat, though the controller held the whole command.

- **Controller.** `GET /api/v2/terminal/sessions/{id}/chat/permissions/{permissionId}` gives the whole command of an approval
  that still waits, and whether the machine itself cut it short. It has the same access checks as answering one. The list
  stays at 240 characters, so what every page polls does not grow.
- **Card.** `web/src/lib/shell/Approval.svelte`, shared by the Factory, Home and the bell, reads the rest when the list's copy
  is cut, shows it and only then offers **Allow once** and **Switch to YOLO…**. When the read fails, or the machine cut the
  command, it stays deny only, as before.
- **Hidden lines.** The box showed about three lines and hid the rest with nothing to say so, with **Allow once** on, for any
  command of up to 240 characters with several lines. It is taller now, scrolls, and the keyboard can reach it.

The answer over MCP is unchanged: a client is shown 240 characters and can only deny a longer command.

Tests: `TestStructuredChatPermissionResolvedRestoresWorkingAttention` reads the whole command, one cut by the machine and one
that is not held; `factory-pieces` allows a long command at 1280 and 390 px and refuses one the machine cut short. All fail
without the change. `home`'s fixture answers the new read.

**Not done:** an approval to edit a file still shows its title and path here, not the change; the chat shows the change.

Also recorded: `phone-zoom` failed once on `main` ([flaky-tests.md](../flaky-tests.md)).

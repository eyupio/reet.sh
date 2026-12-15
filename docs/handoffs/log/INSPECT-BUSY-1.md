## INSPECT-BUSY-1: an inspect asks a busy machine again (15 December 2026)

Why. The machine allows one inspect per view at a time. Background GitHub reads for sessions on the same machine, and
the folder-origin worker's status read, could hold the slot while the session panel or its GitHub tab asked, so the
panel showed "The machine is checking another workspace. Try again in a moment." instead of its status or pull request.

What changed.

- `askInspect` (`internal/terminalbroker/inspect.go`) asks a machine that answers `busy` again after
  `inspectBusyWait` (200 ms), up to `inspectBusyBudget` (20 s, long enough for the machine's 14 s GitHub inspect to
  end), and returns the last busy answer if the wait runs out. `InspectSession` uses it for the session panel's views;
  `InspectFolderView` still returns `busy` at once because its callers already retry later (the folder-origin worker)
  or have their own retry (delivery review).
- `inspectSession` (`web/src/lib/terminal/api.ts`) also asks again up to three times, 250 ms apart, when the server
  answers with reason `busy`, so a transient busy answer does not replace the panel's workspace or GitHub view.

Tests. `TestInspectAsksAgainWhileTheMachineIsBusy` (broker: busy twice, then the real answer) and
`web/src/lib/terminal/inspectSession.test.mjs` (panel API: busy once then success; busy three times returns busy).
`TestFolderRepoRemoteWaitsForAnAnswer` still passes unchanged, since folder-origin reads keep answering `busy` at once.

Not done. `timed_out` is still not retried; the machine bounds its own work, and another read holding the slot is what
`busy` means.

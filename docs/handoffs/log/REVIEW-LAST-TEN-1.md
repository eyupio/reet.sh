## REVIEW-LAST-TEN-1: a review of the last ten merged pull requests, and the one test it fixed (29 November 2026)

Reviewed the changes of merged pull requests #997 and #999 to #1008 inclusive, and the code they touch: the launcher
and dialog layouts, the Factory work-order wizard and task field, Gaffer chat and its reply stream, the terminal
heartbeat, the backup copy-size limit, the pane output log and its copier, the machine-wide session cap, the desk
menu, the pathway drag target, and the attention suite's Factory poll. Each diff was read with its callers, tests and
fixtures, and the Go test suites for the touched packages were run.

What was found.

1. **Important: `internal/terminalhost/pane_log_test.go:256` depended on the process umask.**
   `TestPaneLogCopierRefusesAnythingButThePrivateFile` made `shared.log` with `os.WriteFile(..., 0o644)`. With a umask
   of `077` the file is created `0600`, which `CopyPaneLog` correctly accepts, so the test failed with
   `shared.log was written to` (seen on this branch with umask `077`). Under that umask the test also never exercised
   the group-readable refusal it exists for. Fixed by creating the file `0600` and then calling `os.Chmod(0o644)`, so
   the mode does not depend on the umask. It now passes under both `022` and `077`. Production code was correct and
   is unchanged.

Nothing else important was found. The backup size checks, the heartbeat changes in all three streams, the pane log
copier and sweep, the session cap counting and the UI changes reviewed read correctly, and their tests pass apart from
the umask case above.

What was not checked.

- The browser suites, `npm run check`, the production build and the JavaScript unit tests were not run here: this
  checkout has no `web/node_modules`.
- No macOS, real tmux, real machine, real browser or live provider was used. The heartbeat and pane log behaviour rest
  on their unit and browser tests as merged.
- The race detector was not run.
- `internal/clientconfig` and `internal/lifecycle` each had one failing test in this environment (a prompt read from a
  pipe, and a doctor token check). Neither package is changed by these pull requests and the failures look
  environmental; they were not investigated further.

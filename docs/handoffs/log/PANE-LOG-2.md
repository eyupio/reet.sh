## PANE-LOG-2: reet copies a pane's log itself, and old log files are removed (29 November 2026)

The two limits PANE-LOG-1 left open in "Log a pane's output to a file". Both are in
`internal/terminalhost/pane_log.go`; nothing in the protocol, the controller or the page changed.

### 1. reet's own binary is the pipe command

What changed.

- **A hidden subcommand, `reet pane-log-copy <cap> <file>`** (`terminalhost.CopyPaneLog`, a `case` in
  `cmd/reet/main.go`, in neither the help nor the usage line, as `configure` and `agent` are not in the usage line
  either). It opens the file itself with `O_WRONLY|O_APPEND|O_NOFOLLOW` and no `O_CREAT` (reet already made the file),
  checks with `fstat` on that descriptor that it is a plain file, mode exactly 0600, owned by the user it runs as, and
  then appends its standard input until the file holds `<cap>` bytes or the input ends. It counts from the size the
  file already has, so the cap is the file's size, which is what `lastPaneLog` reads for "Log full". Each read is
  written at once, so the file is never behind the pane. The open is non-blocking so that a path swapped for a FIFO
  fails instead of waiting for a reader.
- **The pipe command** is now `exec '<running binary>' pane-log-copy <cap> '<file>'`: the path from `os.Executable`,
  fixed words, the cap and the file's path, both paths quoted with `shellQuoteLiteral`, and `#` and `%` doubled for
  tmux as before. Still nothing a controller sent. The shell's `test -f`, `test ! -L`, `ulimit -f` and the probe file
  that measured its block size are gone, and `TestPaneLogCommandCapsUnderEitherBlockSize` with them.
- **No fallback.** If `os.Executable` fails, or the path it gives is not a plain file any more, the log is refused
  (the page shows its usual "could not log" line), the file just made is removed and the pane is not piped.
- **A reet update while a log runs.** The running copier is a process of its own and keeps the old binary open, so it
  carries on. The next log asks `os.Executable` again: an update replaces the binary at the same path, and on Linux Go
  drops the " (deleted)" the kernel adds to a replaced binary's path, so a log started by an agent that has not
  restarted yet runs the new binary. That was reasoned from the code, not run.

Tests, in `internal/terminalhost/pane_log_test.go`.

- `TestPaneLogCommandStartsTheBinaryItRunsAs`: the command, run by `sh` as tmux would, starts a copy of the binary
  kept at a path with a space, a quote, `"`, `#{x}`, `%d` and `$HOME` in it, and a file that already held 4 bytes ends
  at exactly the cap with those bytes first.
- `TestPaneLogCopierRefusesAnythingButThePrivateFile`: a link, a 0644 file, a FIFO, a folder and a missing file are
  refused and nothing is written or made; bad arguments are refused; a private file gets exactly the cap.
- `TestPaneLogIsRefusedWithoutTheRunningBinary`: with no binary path, or one that is gone, turning a log on fails,
  leaves no file and no pipe (real tmux).
- The four tests PANE-LOG-1 left now run through the copier unchanged, `TestPaneLogStopsAtItsCap` included.
- **How tests get a reet binary.** Under `go test`, `os.Executable` is the test binary, and tmux starts it with
  `pane-log-copy …` as its arguments. The repository's usual helper pattern (run the test binary again with
  `-test.run=^TestX$` and an environment variable, as `TestManagerProcessDeathRecoversSameShell` does) cannot be used:
  the command has to be the one production builds, and tmux does not pass the test's environment on. So `TestMain` in
  `internal/terminalhost` (new, in `pane_log_test.go`) and in `internal/terminalagent` (`leak_test.go`, before the
  leak check) answers those arguments with `CopyPaneLog`. Any other package whose tests turn a log on through a real
  tmux needs the same four lines, or its test binary would run its whole suite as the copier; today only these two do.

### 2. Finished log files are removed after 30 days

What changed.

- **`sweepPaneLogs`**, called from `Manager.PaneLog` when a log is turned on, just after `newPaneLog` has checked the
  folders. A status read or switching off removes nothing. It removes a file in `~/.reet/desks/logs/` only when all of
  this holds: its name is `<valid session id>-<UTC time>.log` as `newPaneLog` writes it; it is a plain file (`lstat`,
  so a link is neither removed nor followed) owned by the current user; that session is not running in this
  manager's registry; and it has not changed for `paneLogKeep`.
- **Why 30 days, and a constant.** A pane's history file is kept 90 days (`deskHistoryKeep`), but a log holds
  everything a terminal printed, secrets included, and up to 64 MiB a file, so it should go sooner; a month is long
  enough to come back for a log after the work it recorded. There is no retention setting on the machine side to
  reuse (the other ages there are constants too), and a new `REET_*` setting would have to go in the backup checklist
  for a number nobody has asked to change.
- **A log still being written.** Its session is running, so its files are skipped whatever their age (a log can be on
  for a pane that printed nothing for a month). For a writer this manager does not know (another tmux server using the
  same home), the modification time is the only protection.

Test: `TestTurningALogOnRemovesOnlyOldFinishedLogs` makes real files with real times and turns a log on with real
tmux. The old finished log goes; kept are one an hour short of 30 days, the running session's own old log, a link with
an old target (and the target), a folder with a log's name, and four names reet would not write. A status read before
it removes nothing.

### Docs

`SECURITY.md` (the pane log paragraph), `docs/desks.md` (how long a file is kept, the limits table, "what it does not
do" and the not-verified list), and three changelog fragments: `pane-output-log-copier.md`,
`pane-output-log-retention.md`, and `pane-output-log.md` from PANE-LOG-1, which said "reet never deletes it". The
page's own text (`DeskPane.svelte`) never said files are kept for ever, so no UI copy changed and `npm run check` was
not needed.

### Checked

`go build ./...`, `go vet ./...`, `GOOS=darwin go vet` for `internal/terminalhost`, `internal/terminalagent` and
`cmd/reet`, `go test -race` for `internal/terminalhost`, `internal/terminalagent` and `internal/agenthealth`, and
`go test ./cmd/...`. Local tmux was 3.4, Linux. With `O_NOFOLLOW`, the mode check, the running-session skip and the
age check taken out together, the copier test and the sweep test failed.

### Not checked, and known limits

- **Nothing ran on a real machine, on macOS or on tmux 3.2.** macOS was only compiled (`go vet`). The real `reet`
  binary was never started by tmux: the tests start the test binary, and `cmd/reet`'s seven-line `case` has no test of
  its own.
- **The update case was not run** (see above). A downgrade to a reet without the subcommand, with the agent not yet
  restarted, would start a copier that exits at once; the page would show a log that is on and stays empty until the
  pane's next output.
- **tmux still runs a shell to start the copier**, the machine user's default shell when tmux's `default-shell` names
  one. The line is `exec`, two quoted words and two plain ones. It was run under `sh` only.
- **Hard links are not refused** by the copier: a second name for the same private file of the same user changes
  nothing about who can read it.
- **The sweep runs only when a log is turned on.** A machine where nobody turns one on again keeps its old files.
  Files of a session that is still running are kept even when they are finished logs; they go after it ends.
- **The same-user limit is narrower, not gone**: someone running as the machine's user can read the logs and replace
  reet's binary.
- **`internal/terminalhost` does not compile for Windows**, before this change and after; no stub was added.

**After a review of the pull request (the automated one did not run), four fixes**

- A path that holds `#[` is refused: tmux keeps `##[` as it is, so the shell was given a different path and the log
  said on while recording nothing (`TestPaneLogCommandRefusesAPathTmuxWouldChange`).
- The copier holds a lock on its file while it lives, and the sweep removes only a file it can lock. A quiet log
  written under another enrollment in the same home is no longer taken for a finished one
  (`TestTheSweepKeepsALogACopierStillHolds`).
- A chat is refused as busy when the terminals could not be counted within five seconds, where it used to be let
  past the cap uncounted.
- `off` no longer says where a log is or how much it holds on a machine whose terminal access is off; before, only a
  locked machine kept that back.

Left from that review: in a tab hidden for a long time the browser slows timers, so a dead chat stream may be noticed
only once the tab is shown again.

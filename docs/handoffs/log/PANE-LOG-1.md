## PANE-LOG-1: a machine's cap of 32 live sessions counts chats, and a desk pane can log its output to a file on its machine (29 November 2026)

Two changes in the terminal path. The first closes a limit TERMINAL-AUDIT-1 left: chats were not counted in the
machine's cap. The second is new: a per-pane switch, off by default, that copies a terminal's output to a file on the
pane's own machine.

### 1. One cap for terminals and chats

What changed.

- **The cap is one number** (`terminalhost.MaxLiveSessions`, 32, exported from `registry.go`). A terminal create asks
  the chats (`ManagerOptions.OtherLive`, read in `Manager.full`), and a chat start asks the terminals
  (`chatHost.shells`, which calls the new `Manager.LiveSessions`). `newAgentConn` (`internal/terminalagent/conn.go`)
  wires the two together, as the agent is the one place that sees both. A new terminal or chat is refused with the
  existing `ErrSessionCapacity` (`capacity` on the wire) when the two total 32.
- **Order of locks.** A terminal create reads the chat count under the manager's lock, so the chat side never calls
  the manager while it holds the supervisor's lock. `openChat` puts its own session in the supervisor first (it counts
  from then on), releases the lock, and only then reads the terminals; a terminal create racing it sees the chat. Two
  chats started at the same moment into the last free slot can both be refused; a retry starts one.
- **What is not refused.** A session changing kind (the mode swap) keeps the slot it had: both sides read the
  supervisor's swap mark, so a swap and its restore are never held to the cap. Chats resumed after an agent restart
  (`resumePersisted`) do not pass through `openChat`'s cap either. A machine already past 32 keeps everything and
  refuses only new starts; TERMINAL-AUDIT-1's incomplete snapshot still covers it. A chat reattach is a new start and
  is counted.
- **What the person reads.** The controller used to record a `capacity` refusal as a lost session and answer 200, so
  the page said "That machine didn't start the agent. Check its terminal settings…". `CreateSessionReserved`
  (`internal/terminalbroker/broker.go`) now returns `store.ErrTerminalCapacity` for it, on the first answer and on a
  replay, so the API answers 409 "terminal session limit reached", a desk pane shows its limit card, and a run member
  is `session_limit` as before. The sentence is now "That machine is at its limit of live terminals and chats. End one
  and try again." (`web/src/lib/agentLaunch.ts`, `internal/api/projects.go`, and the two docs that quote it).

Tests, each failing without its change: `TestCreateCountsLiveSessionsKeptOutsideTheManager` (`internal/terminalhost`),
`TestAChatIsRefusedWhenTerminalsAndChatsFillTheMachine` (`internal/terminalagent`),
`TestCreateOnAFullMachineSaysTheSessionLimit` (`internal/api`). Two tests were changed because what they pinned
changed on purpose: `TestLaunchFailedIsReportedOnFirstAttemptAndReplay` (`internal/terminalbroker`) expected a capacity refusal
to be a lost session with no error (it now expects the session limit, and keeps the old expectation for `denied`), and
`TestCreateGenericMachineRefusalIsNotAudited` used `capacity` as its example of a generic refusal (it now uses
`denied`).

### 2. Log a pane's output to a file

What changed.

- **Protocol** (`internal/terminalproto/pane_log.go`): feature `pane-log-v1`, request `pane_log` with an action (`on`,
  `off`, `status`) and nothing else, answer `pane_log_state` (on, path, bytes, full). The feature is in
  `agreedControlFeatures` (`internal/api/private_control.go`), the pinned list in `terminal_worktree_test.go`, the
  machine's negotiation and its `paneLog` capability (`internal/agenthealth/agent.go`, sent only when negotiated, with
  terminal control and terminal access on). The answer is in `isPeerReply` and in the broker's list of late answers.
  An older machine never claims the capability, so the broker never asks it; an older controller never advertises the
  feature, so the machine never sends the field.
- **On the machine** (`internal/terminalhost/pane_log.go`, `Manager.PaneLog`). tmux `pipe-pane` copies the pane's
  output. Nothing is stored about it: whether a log runs is tmux's `#{pane_pipe}`, and which file is the newest
  `<session id>-<UTC time>.log` in `~/.reet/desks/logs/`. So it survives an agent restart for free. reet makes the
  file itself (`O_CREAT|O_EXCL|O_NOFOLLOW`, 0600) in folders made by the same helper the pane history uses
  (`privateDeskDirs`, split out of `prepareDeskShell`): a link or another user's folder is refused.
- **`pipe-pane` takes one shell command, and only that.** There is no argument-vector form, so a shell string is
  unavoidable. It is built on the machine from fixed words and the file's own path, quoted with the existing
  `shellQuoteLiteral`; nothing a controller sent is in it. tmux also expands formats and `strftime` sequences in that
  string first, so `#` and `%` are doubled (a home folder named `it's #{pane_id} %d $HOME` is the test's fixture).
  The command is `test -f P && test ! -L P && ulimit -f <blocks> && exec cat >> P`. The cap is the kernel's file size
  limit: `cat` writes each read at once and the file stops at exactly 64 MiB. `head -c` was tried first and held
  output back in its buffer, so the file looked empty while logging.
- **The lock.** `lockAllows` serves a `pane_log` only when its action is `off`; `Manager.PaneLog` checks the lock
  again for `on` and `status`, and leaves the path out of an `off` answer while locked.
- **Controller** (`internal/terminalbroker/pane_log.go`, `internal/api/terminal_pane_log.go`):
  `POST /api/v2/terminal/sessions/{id}/log` under `s.terminal`, so the account, role, cookie-only and origin checks are
  the terminal routes'. On and off are recorded with `eventRequest` as `terminal-log-on` and `terminal-log-off`
  (session, machine, host, path). A status read is not recorded.
- **Page** (`web/src/lib/desks/DeskPane.svelte`): a `menuitemcheckbox` with the product's tick, a sentence under it
  (the file while on, "too old" for a machine without the capability, the lock's sentence for a locked one), a
  first-time dialog (remembered in `localStorage` only after **Start logging**), **Logging** or **Log full** in the
  header beside the status, and a line in the pane when the log stopped at its cap or a request was refused. The page
  asks for the state once when a pane attaches and every 30 seconds while a log runs.
- **A menu fix that came with it.** `DeskMenu.svelte`'s rule for a disabled item lost to the rule before it, so a
  disabled item was drawn as an enabled one (Zoom and Swap with… in a one-pane tab too). The rule is now as specific as
  the one it has to beat. The browser case checks the disabled switch is not drawn in an enabled item's colour.

Tests, each failing without its change: `TestPaneLogMessages` (`internal/terminalproto`);
`TestPaneLogFollowsTheControllerAdvertisementAndTerminalAccess` and `TestALockedMachineOnlyStopsAPaneLog`, with the
two new rows of the lock table (`internal/agenthealth`); `TestPaneLogCopiesOutputToAPrivateFileOnlyWhenOn`,
`TestPaneLogStopsAtItsCap`, `TestALockedMachineOnlyStopsAPaneLog` and
`TestPaneLogFollowsNoLinkAndNeedsARunningSession`, all on a real tmux server (`internal/terminalhost`);
`TestPaneLogNeedsFeature` and `TestPaneLogIsAnsweredWithItsState` (`internal/terminalagent`);
`TestTerminalPaneLogRoute`, `TestTerminalPaneLogRefusals` and `TestTerminalPaneLogNeedsAMachineThatOffersIt`
(`internal/api`), with `pane_log_state` added to `TestPrivateControlKeepsTheLinkForEveryMachineAnswer`; and three
cases in `web/tests/desks.e2e.mjs` (the switch, dialog, header word, refusal and full log; an old machine; a phone).

### Checked

`go build ./...`, `go vet ./...`, `go test -race` for `internal/terminalhost`, `terminalagent`, `terminalbroker`,
`terminalproto` and `agenthealth`, `go test` for `internal/api` and `internal/store`, `npm run check` in `web/`, and
`web/tests/desks.e2e.mjs` against a built UI in Chromium, with screenshots of the menu, the dialog, the header and the
full log at 1440 px light and the header and menu at 390 px dark, looked at. Local tmux was 3.4.

### Not checked, and known limits

- **Nothing ran on a real machine, a real controller or macOS.** No log was made through a real browser, and no
  session with 32 live sessions was started for real.
- **tmux 3.2 was not run locally** (no container runtime here). `pipe-pane`, `#{pane_pipe}`, the format and date
  expansion of its command and `display-message -p` are all older than 3.2, and the "tmux minimum (3.2)" job runs the
  `internal/terminalhost` tests, these included, when a pull request is opened.
- **Two findings from the pull request's review, both fixed.** A log running on a machine that was then locked (or
  whose terminal access was switched off) could not be stopped from the controller: the broker asked for a ready
  machine and the machine withdrew the capability. The capability now follows terminal control alone, and the broker
  sends `off` to a connected machine whatever its access; `on` and `status` still need a ready one
  (`TestALockedMachineStillStopsAPaneLog`). And a session changing kind was, for a moment, live on neither side, so
  another start could take its slot and the machine ran 33: both sides now count such a session
  (`movingLocked`, `liveSessions`).
- **The cap no longer assumes how the shell counts `ulimit -f`.** The first pull request run failed on macOS
  (`TestPaneLogStopsAtItsCap`): its `sh` is an older bash that counts 1,024-byte blocks where a POSIX `sh` counts 512,
  so the file passed its cap. The command now measures the block first, with a probe file beside the log written
  under a limit of one block and removed at once. `TestPaneLogCommandCapsUnderEitherBlockSize` runs the command under
  `sh` and under `bash`, which counts 1,024.
- **"Never following a symlink" holds for making the file, not for every later write.** tmux's helper opens the file
  by path after reet made it, behind a check that it is still a plain file. Someone already running as the same user
  could swap it in that moment. A helper that keeps the descriptor would need reet's own binary as the pipe command;
  that was left out as more than the smallest change.
- **Log files are never deleted** by reet, and there is no sweep. A session that logs, is switched off and on many
  times, leaves one file each time.
- **On a locked machine the page cannot read the state**, so a page opened after the lock cannot offer to stop a
  running log. The request itself is allowed.
- **A late answer to on or off** (the call gave up first) is dropped like other late answers: the machine did it, and
  no Activity row is written.
- **The two-chats-at-once refusal** described above, and the browser's own limits of 24 a machine and 64 an account,
  which are unchanged and still the browser's only.
- **Other browser suites were not run**: `start-agent`, `launch` and `phone-zoom` had the limit sentence replaced in
  their fixtures and expectations and were not run here.

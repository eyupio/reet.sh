## TERMINAL-AUDIT-1: eight audit findings in the terminal path, the agent update and the machine lock are fixed (28 November 2026)

An audit of the Go backend listed faults in how a machine keeps its sessions, how the controller hears about them, the
agent's self-update and the machine lock. Each was checked against the code first. One was already fixed on `main`.

What changed.

- **The machine's session registry is pruned** (`internal/terminalhost/registry.go`, `pruneRegistry`, called from
  `saveRegistry`). A session that no longer reserves quota and last changed more than seven days ago (`registryKeep`)
  is dropped on the next save, with every receipt that names it. Before, nothing but a mode swap removed a session, and
  the registry refuses to load or save past 4,096 sessions, so the machine could start no more. A session inside the
  seven days keeps its receipts, so a retried create or end of it is answered as before. After the seven days its id
  is unknown again: a create retried that late would start a new session. A replayed create whose own session is pruned
  by the save it triggers still answers with that session.
- **A machine refuses a create past 32 live terminals** (`Manager.Create`, `maxLiveSessions`) with
  `ErrSessionCapacity`, which the connector already maps to `capacity`. The controller reads a snapshot of at most 32
  sessions and calls an omitted live one lost; a plain shell cannot leave lost. Chats are not counted in that cap
  and a machine may already be over it, so there is a second guard, negotiated as `reconcile-partial-v1`: when a live
  session has to be cut, `reconcileSnapshot` (`internal/terminalagent/agent.go`) sends the 32 that fit, live first,
  with `Complete: false` (history alone is still cut as before, and the chat list no longer cuts itself to 32 first).
  The controller (`Peer.Synchronize`) applies the sessions an incomplete snapshot lists, calls none it does not see
  lost, and keeps the connection. `Reconcile.valid` allows the incomplete list, and the feature is in
  `agreedControlFeatures` and the machine's own negotiation (`internal/agenthealth/agent.go`). A controller without
  the feature would refuse the message and drop the machine, so `agentSwitch.reconcile` sends it the cut list as
  complete, which is what it got before this change: one live session is called lost there, as on `main`.
- **Git for a worktree runs without the manager lock** (`Manager.Create`, `Manager.WorktreeRemove`). A new
  `worktreeMu` is held for the whole of a worktree create and a worktree remove, and is always taken before `m.mu`.
  A worktree create does its checks under `m.mu` and the registry lock, releases both for `git worktree add`, takes
  them again, reads the registry afresh and repeats the checks (lock and consent, the session id and request id not
  taken meanwhile, capacity) before it saves its intent. The undo of a worktree after a failed start also runs without
  `m.mu`. Before, one slow `git worktree add` (60 s budget) held `m.mu`, the lease renewal every attachment needs
  every 5 s waited on it, and every terminal on the machine dropped after its 15 s lease.
- **A failed update is put back even when the new build crashes at start** (`internal/scan/agent_update_state.go`,
  `noteAgentStart`, called in `runAgentInput` once the enrolment lock is held and before anything else). The pending
  marker has a `starts` count. The second start that finds the marker restores `<binary>.previous`, reports
  `rolled_back` and re-execs. Rollback used to run only inside the new build's first cycle. A restart by hand inside
  the five minute health window, while the controller cannot be reached, now rolls back too. `undoPendingUpdate`
  restores `<binary>.previous` beside the target whether or not there is a marker, so "the previous binary is in
  place" is true for a target too old to read one. `docs/remote-machine-operations.md` says so.
- **Activity reports cost one commit, not two, and a full queue no longer drops the machine**
  (`internal/store/store_terminal.go`, `internal/terminalbroker/broker.go`). `ObserveTerminalStateFor` first reads
  whether the session is already running on the current generation with no pending operation; if so it writes nothing
  (the full path took a write lock and moved `updated_at`). The observation queue is a slice of 64 under `p.mu` in
  place of a channel. Each session change is marked a repeat when its state, exit code and question are those of the
  session's last observation on the connection and it carries no folder, worktree or chat id. A full queue drops the
  oldest repeat; with none to drop, an incoming repeat is dropped; only a state change with no room still ends the
  connection. State changes are never dropped or reordered.
- **A slow browser holds its own stream back** (`internal/terminalbroker/bridge.go`, `outputQueue.push`). At 256 KiB
  or 1,024 queued frames the reader of the machine's stream waits for the browser's writer instead of closing the
  bridge. Every attachment has a reverse stream of its own, so this slows that attachment only, not another session
  and not the control connection. A browser that takes nothing for 5 s is still closed by the write limit, and the
  machine closes a stream it cannot write to for 5 s.
- **A locked machine refuses worktree status** (`internal/agenthealth/agent.go` `lockAllows`,
  `Manager.WorktreeStatus` now uses `open()`). The answer carries the branch and the names of changed files, and the
  protocol's `worktree_state` is not valid without a path and a branch, so counts alone could not be sent to an older
  controller: it is refused instead, and the controller already turns the refusal into "machine locked".
  `SECURITY.md` lists it and says what a locked machine still answers.
- **Branch clean-up fails closed** (`internal/terminalhost/branch_prune.go`). A failed `git worktree list` now
  refuses the plan with `git_failed`; before, the checked-out guard was skipped and a branch a worktree had checked
  out could be deleted.

Already fixed on `main`, nothing changed: the cap of 16 reverse streams. `Broker.Bind` removes the entry from
`p.streams` when the stream is bound, so the cap counts handshakes in flight only.

Tests, each failing without its change: `TestRegistryDropsOldEndedSessionsAndKeepsRecentReceipts`,
`TestCreateIsRefusedAtSessionCapacity`, `TestWorktreeGitRunsWithoutTheManagerLock` (List and a lease renewal answer
while `git worktree add` is held; a remove of the same worktree waits), `TestALockedMachineRefusesWorktreeStatus`,
`TestPruneBranchesDeletesNothingWhenWorktreesCannotBeListed` (`internal/terminalhost`);
`TestReconcileSnapshotIsIncompleteWhenLiveSessionsDoNotFit` and
`TestAnIncompleteSnapshotIsSentOnlyToAControllerThatTakesIt` (`internal/terminalagent`);
`TestAMachineWithThirtyThreeLiveSessionsStaysConnectedAndLosesNone` (`internal/terminalbroker`: a machine with 33
live sessions connects afresh, the connection stays usable and all 33 rows stay running);
`TestASecondStartThatNeverConfirmedRestoresThePreviousBinary` and the marker-less case added to
`TestUndoPutThePreviousBinaryBackAndForgotTheMarker` (`internal/scan`);
`TestAnUnchangedRunningObservationWritesNothing` (`internal/store`);
`TestAFullObservationQueueDropsRepeatsAndNeverAStateChange` (`internal/terminalbroker`). Two existing tests were
changed because the behaviour they pinned changed on purpose: `TestOutputQueueCountsBytesNotFrames` now expects a
full queue to wait and then take the frame, and the lock table in `internal/agenthealth/lock_test.go` lists
`worktree_status` as refused.

Checked: `go build ./...`, `go vet ./...`, `go test -race` for `internal/terminalhost`, `terminalagent`,
`terminalbroker`, `terminalproto`, `scan` and `agenthealth`, and `go test` for `internal/store` and `internal/api`,
each run once.

Not checked, and known limits.

- Nothing was run against a real machine, a real controller or a real browser: no update that crashes at start, no
  slow repository, no slow browser, no machine with thousands of old sessions.
- Chats are not counted in the machine's capacity, and nothing caps live chats. Past 32 live sessions the machine
  stays reachable and nothing is called lost, but a session the snapshot leaves out is not reconciled: if it ended
  while the machine was disconnected, the controller keeps showing it as running until fewer than 33 are live. Its
  changes while connected still arrive one by one. With a controller older than `reconcile-partial-v1` the 33rd live
  session is still called lost.
- An update's second start rolls back whoever caused it. A background agent that crashes at start and is not started
  again (no service manager) stays on the new build until someone starts it.
- Activity still costs one commit a second per busy session (`ObserveTerminalAttentionFor`). Only the state write was
  removed.
- `Manager.End`, `Forget` and the reconcile sweep still run tmux commands under `m.mu`; only the git work moved out.
- The registry keeps ended sessions for seven days whatever their number. A machine that ends more than 4,096
  sessions inside a week would still fill it.

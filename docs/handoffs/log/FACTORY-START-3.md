## FACTORY-START-3: A worktree whose folder was lost is never taken for the project's own folder (26 December 2026)

The fault left open in [FACTORY-START-2](FACTORY-START-2.md). Found by reading, then shown with tests. Nobody has reported it.

Cause. A machine named the worktree of a structured chat twice, both as it started: to the connection it had then, and in its answer. Both are lost
with a connection that drops in that moment, and the list of sessions it sends when it reconnects has no folder. The session's row then has no worktree,
and everything that asks where it works is told the folder the launch named, which is the project's own.

What that did.

- A pipeline. Its launch's request is kept, so Check the machine took the session up, and `StartOutcomeSession` in `internal/api/gaffer_outcomes.go`
  recorded the project's folder as the place it works in. That is recorded once. A later stage is sent there with no project named, so
  `isolateWorktree` gives it a new worktree from the base: it starts without the first stage's work. The delivery checks read the person's checkout.
  Later stages worked in the checkout itself only where the project had been removed since, or was no longer marked as a repository. FACTORY-START-2
  says they always did: that is wrong.
- A session. Reconnecting its chat in place, and switching it to the agent's TUI, sent the project's folder to the machine, and the agent did work in
  the checkout.

What changed.

- The machine (`attach` in `internal/terminalagent/chat.go`) tells each new connection of every running chat with a worktree, before what waited for
  it. It is the report a chat already sends as it starts, so nothing is negotiated and an older controller takes it too. The controller records a
  folder once and refuses one that is not this run's. A chat that ends while another is being told is not told as running.
- A pipeline no longer guesses. A session that was given a worktree whose folder is not on record is "Not sure it started", with Check the machine,
  and is taken up once the folder is known. This holds on both ways a launch is taken up: the request asked again, and the launch's record where that
  request is refused (`runOutcomeSession`). Both say to end the session if it stays so. One that has closed by then can be started afresh.
- Reconnecting and switching are refused for such a session (`unplaced` in `internal/terminalbroker/session_mode.go`), with
  `chat_reattach_folder_unknown` and `session_mode_folder_unknown`.

Worth knowing.

- A pipeline that recorded the project's folder before this change keeps it: the record does not tell it from a project without Git. It has to be
  started again.
- A machine with an older reet says it only as the chat starts, as every reet that can start such a chat has done. Where that was lost, or the folder it
  names is not this run's, its pipeline stays at Check the machine until the person ends the session, and is then started afresh.
- A plain terminal session with a worktree has the same gap in its report. No pipeline runs in one, so what is lost is the link from the session to
  its worktree. Not changed here.
- `InspectSession` still shows the project's folder as the files of such a session. It only reads.
- A chat that ends in the very moment it is being told can still be told as running. The reconcile that follows says that it ended. As before, that
  can be read first, and the row then shows it running until the next one, or until the person ends it.
- **Continue with history is broken for a chat whose worktree is known, and not fixed here.** The page sends the worktree's folder and
  `CanResumeACPToolSessionFor` compares it with the folder the launch named, so it answers "That reet session's history is no longer available on that
  machine." Where the worktree is not on record the two agree, and the continued chat starts in the project's own folder. Both were seen in a throwaway
  test through the route. One fix covers them: compare with the folder the session worked in, and refuse one that is not on record.
- `TestGafferOutcomeLaunchCarriesTheProjectsBase` and `TestStartMatrixContinuation` had a machine that named no folder for a worktree, which no real one
  does. It names it now. A new test of a pipeline in a repository needs the same (`reportsItsWorktree`).

Checked.

- Each of these failed before its part of the change: `TestAReconnectTellsTheFolderAChatWorksIn`,
  `TestAnOutcomeStartNeverTakesTheProjectsFolderForAnUnknownWorktree` and `TestASessionTakenUpAfterAChangeNeedsItsFolder` (the last two came to the
  project's own folder), `TestAChatThatEndsAsAConnectionIsToldIsNotToldAsRunning`, and the "folder unknown" cases of `TestReattachRouteErrorCodes` and
  `TestSessionModeEndpointMapsRefusals` (the machine was asked to start the agent). `TestWorktreeFolderToldOnTheNextConnectionIsRecorded` holds the
  controller to what the first relies on.
- With `-race`, all of `internal/gaffer`, `internal/terminalbroker` and `internal/terminalagent` passed on the first version of this change. What a review
  added after that (reconnecting, switching, the chat that ends while another is told) passed its own tests here, and the whole suite is left to the
  pull request's runs.
- Not checked: a real machine whose connection drops, and the page.

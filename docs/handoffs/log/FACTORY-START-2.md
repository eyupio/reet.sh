## FACTORY-START-2: A Factory launch that failed after its agent started is not started twice (26 December 2026)

Found by reading in the review of [FACTORY-START-1](FACTORY-START-1.md), then shown with a test. Nobody has reported it.

Cause. `runOutcomeSession` in `internal/gaffer/outcome_runs.go` kept a launch's request as unanswered (`UnsureRequest`) only for the errors that mean
"no answer from the machine". Any other error counted as "nothing started", so the pipeline said "Not started" and forgot the request, and Try again
sent a new one. Such an error can come after the agent is up:

- the machine reports a folder that is not this run's (`ErrWorktreeMismatch`),
- it reconnects, or the database refuses a write, while its answer is being recorded,
- reet restarted during the launch and asks again under the same request, and that is refused, for example because YOLO is not allowed any more.

What changed.

- After such an error the launch's own record decides, with `TerminalCreateOpenFor`, as it does for a session's start
  (`internal/api/start_again.go`) and for a request asked again. On record with its session not closed: the pipeline is "Not sure it started" and
  offers Check the machine, which takes that session up. Refused by the machine, or its session closed by then: "Not started" and Try again, as before.
- So the record has to be right when nothing started. `CreateSessionReserved` in `internal/terminalbroker/broker.go` left a create open until the next
  reconcile when the machine refused it as locked, or when the connection had 32 requests in flight and it never left. Both close it now, for every
  kind of start: a session's start asked for by something other than the browser no longer says that a locked machine's refusal may have started one.
- `launchSent` no longer reads a record that is hidden from its account as "never sent". A person made a viewer while Try again asked for an
  unanswered launch again lost its request, and could start a second agent once they were a member again.

Worth knowing.

- It does not take the session up by itself. The error says that something was wrong, so the person sees it first, at the price of one press.
- A followed pipeline can have the wrong folder. The machine says where a session works when the agent is up, to the connection it has then, and in its
  answer; a later snapshot does not say it. Where neither was kept (both lost with a connection that had gone, or a folder that does not match), the
  pipeline takes the folder it was sent to, which for a project is the project's own, and its later stages work there. That was so after a lost
  answer before this change too, and is not fixed here. Saying it again on a new connection (`unannounced` in `internal/terminalagent/chat.go`) looks
  like the way.

Checked.

- `TestALaunchWhoseReplyWasLostIsNotStartedTwiceWhenTriedAgain` has the new case. Before the change its pipeline said "Not started", and with that
  check left out Try again came to two sessions. `TestALaunchThatFailedWithItsSessionEndedIsStartedAfreshWhenTriedAgain` keeps the ordinary failure.
  `TestWorktreeAnswersMustMatchTheRequest` now also says that the agent is on record as running.
- `TestACreateThatStartedNothingIsNotLeftOpen`, `TestAnOutcomeStartRefusedByALockedMachineIsOnRecordAsRefused` and
  `TestAnUncertainLaunchIsKeptWhileItsPersonMayNotStartSessions` failed before their part of the change.
- The restart with a probe that is not kept: a second launch before the change, the first session followed after it.
- With `-race`: all of `internal/gaffer`, `internal/terminalbroker` and `internal/projectrun`, and the tests of `internal/api` with Outcome,
  Pipeline, Factory, VM, Start, Lock, Create or Launch in their name.

Not checked: a real machine that meets one of these errors, and the page in a browser. No web code changed, and its suites have the state "Not sure
it started" already.

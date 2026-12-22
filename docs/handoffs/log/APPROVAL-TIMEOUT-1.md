## APPROVAL-TIMEOUT-1: A chat stopped by an unanswered request no longer says it still waits (22 December 2026)

Seen in checkpoint C's trial: a request nobody answered within five minutes was closed and the agent stopped, as intended, but
the Factory went on saying the agent waited for an approval for five more minutes, with nothing to answer.

An agent told to stop can still ask for one more thing. After **Stop**, reet refuses that request. After a timeout it only sent
the cancel and did not mark the turn as over, so the request was taken: its card was dropped by the controller when the turn
ended, while the machine held it for its own five minutes and reported the chat as waiting.

A timed out approval or question now ends the turn as any other stop does (`stopTurn` in `internal/acpagent/session.go`). As
after **Stop**, an agent that ignores it for 15 seconds has its chat ended.

`TestAPermissionTimeoutRefusesWhatTheStoppingAgentAsksNext` fails without the change. The trial's session was not read, so
that this is what happened there rests on the times (10:33:31, 10:38:31, 10:43:31) and the code.

**Not done:** the card does not say that it closes after five minutes.

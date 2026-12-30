## ISSUES-GATE-5B: One issue becomes one outcome through every failure of the intake (27 December 2026)

The fourth slice of GitHub intake ([stage 5](../stage-5.md#5b--github-issues-from-one-repository)). Each rule was tested on
its own; nothing chained them.

`TestOneIssueBecomesOneOutcomeThroughEveryFailureOfTheIntake` (`internal/api/gaffer_issue_gate_test.go`) runs the server's own
issue reads, page routes and pipeline launches against a machine and a GitHub that are fakes. One labelled issue meets, in
order: a repeated read and a restart; a start while the queue is paused, and a second start, which is refused; an edit and
another restart, still paused; its label removed and put back; the machine going away between two stages and coming back; and
a third restart. It ends as one outcome with one pipeline. Its three stages start one session each, one agent is told to
raise a pull request that closes the issue, and the issue is not offered again when the work is done.

With each of these switched off in turn (`go test -overlay`) it fails: one outcome for an issue, a started issue leaving the
list, one record for an issue read again, the pause, the wait for a machine that is away, the edit being said, what was said
being kept when a read fails, and "Closes" in the pull request stage.

It waits twice for the queue's own ten-second recheck, so it runs beside the package's other parallel tests.

**Not done:** this is the fixture half. The person moves each stage on in the test; no agent runs and no pull request is
raised. Acceptance and the merge are SHIP-GATE-4A's, not repeated here. The supervised half is one real issue taken to a
reviewed pull request by the person, and stays open. No product code changed, and no microVM code.

Also here: `TestAnIssueIsReadWholeBeforeItsOutcome` and `TestAStartedIssueThatChangedIsSaid` changed their fake issue while the
server read it by itself in the background, which it does after a refusal and when a label is set. With `-race` they failed 3
times in 72 runs. They hold a lock or wait for that read now: 0 in 72.

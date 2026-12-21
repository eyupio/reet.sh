## CHECK-CAP-4C: a required check past the machine's first 40 is found (21 December 2026)

A follow-up recorded in [stage-4.md](../stage-4.md) (item 4) since DELIVERY-POLICY-4C, chosen by the person on 21
December 2026. A machine's GitHub read keeps at most 40 checks (failing first, then running, then passing), so on a
pull request with more, a passing check the project names could be cut. Every gate then read it as not reported and the
merge waited; nothing merged on it, but nothing would end the wait either.

- A new terminal feature, `inspect-required-v1` (`terminalproto.InspectRequiredFeature`), lets the controller name
  checks on a GitHub inspect: `Inspect.Required`, at most 20 plain names of up to 100 bytes
  (`MaxInspectRequired`, the same as `store.MaxRequiredChecks`), on the GitHub view only. The controller offers it in
  `agreedControlFeatures` (`internal/api/private_control.go`); a machine claims it only with `session-inspect-v1`
  (`agenthealth`, reported as `Capabilities.InspectRequired`), and its dispatcher refuses a request that names checks
  on a connection that did not negotiate it (`terminalagent`).
- The machine (`inspectGitHub`, `internal/terminalhost/inspect.go`) puts the named checks first, then failing,
  running and passing as before, so the cap of 40 (`terminalproto.MaxInspectChecks`, unchanged by the person's choice)
  and the 12 KiB answer limit drop unnamed checks first. Its answer says so with `InspectPull.RequiredFirst`, set only
  in answer to a request that named checks, so an older controller never sees it.
- Every gate's GitHub read (`readDeliveryHead`) sends the project's named checks with each inspection, the person's
  choice over negotiating them once: a policy edit counts on the next read, and the session page's own read names
  none. A project that names none sends none. `Broker.InspectFolderView` drops the names for a machine that has not
  reported the capability, so an older machine is asked exactly as before.
- An older machine keeps today's behaviour: the merge waits on a named check it did not report. Where its list was cut
  (`More`) without `RequiredFirst`, the wait's note adds "This machine reports only its first 40 checks, so a required
  check may be past them. Update reet on the machine." (`policyFacts.capped`, the person's choice). A newer machine that
  does not report a named check gets no such note, since missing then means not reported.

Tests: `TestARequiredCheckPastTheMachinesCapIsFound` (`internal/gaffer/outcome_check_cap_test.go`) runs a pipeline
without criteria to its merge over a pull request of 45 checks, "deploy" the last: on a machine that puts named checks
first the merge starts; on an older one it waits with the cap note and the approval standing; a project with no named
checks sends none. `TestTheCapNoteNeedsACutListFromAnOlderMachine` covers the note on the criteria gate
(`mergeGateHolds`). `TestAPipelinesGitHubReadNamesRequiredChecksOnlyToAMachineThatKnowsThem` (`internal/api`) checks
the frame sent to an older machine, a newer one, a status read and a project naming none.
`TestNamedChecksAreReportedBeforeTheCap` (`terminalhost`) reads a fake `gh` with 46 checks with and without names.
`TestInspectNamingRequiredChecksNeedsItsFeature` (`terminalagent`), `TestRequiredChecksAreClaimedOnlyWithInspection`
(`agenthealth`) and `TestInspectRequiredChecksBoundaries` (`terminalproto`) cover the negotiation and the bounds. Each
fails with its part of the change taken out in turn (shown with `go test -overlay`): the machine's order, the broker
dropping the names, the dispatcher's refusal, the gate sending the names, the note, and claiming the feature without
inspection. `TestAPipelineWithoutCriteriaNeverStopsForADeliveryReview` and
`TestAPullRequestMergedAtAnEarlierCommitDoesNotStopTheMerge` pass unchanged.

An independent reviewer (Codex was at its usage limit) found nothing that weakens the gate. Fixed from it: a named
check that ran many times (a re-run matrix) could push another named check past the cap, so among the named checks
each name's first, worst entry now comes before its repeats (`TestEveryNamedCheckFitsUnderTheCapHoweverOftenItRan`
fails without it); the policy is no longer read for a status-only read; the test fake records names only for a GitHub
read; and `internal/api` asserts that `outcomeStarter` is a `gaffer.DeliveryInspector`. Answered, not changed: check
names are matched exactly, as before; and a pipeline whose machine reports no `HeadOID` (older than that field) is not
held on its checks, the documented rule of `policyFor` from before this change.

**Not done:** No real machine or GitHub: the order is checked against a fake `gh`, and the frame against the broker's
test peer. A named check can still be cut by the 12 KiB answer limit when the named checks alone fill it (each with a
link of up to 2 KiB); it then waits as not reported, without the cap note. The cap itself stays 40. No microVM code
changed.

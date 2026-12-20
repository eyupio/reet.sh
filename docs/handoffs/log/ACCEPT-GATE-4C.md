## ACCEPT-GATE-4C: Accepting a delivery is held to the merge gate's policy (20 December 2026)

Stage 4C, slice 4C-1c, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md). The gate just before a merge
(MERGE-GATE-4A, MERGE-GATE-NAMES-4C) held the project's delivery policy, but a person, or an MCP connection allowed to
decide deliveries, could still accept a delivery whose pull request had a failing check, an open review thread or a change
request. The merge gate then sent it straight back to review, after the acceptance had been recorded.

- `DecideDelivery` (`internal/gaffer/outcome_delivery.go`), which the delivery card and `reet_decide_delivery` both call,
  now refuses an acceptance with the conflict `delivery_policy` while anything the merge gate holds against the merge
  stands: GitHub could not be asked about the pull request, the pull request is at another commit, a check on it fails, a
  review thread is open or a reviewer asked for changes. Every piece is named in one message ("This delivery cannot be
  accepted yet: the checks “lint” and “test” fail on the commit you reviewed, the pull request has 2 review threads open
  and a reviewer asked for changes on the pull request. …"), and nothing is recorded. Sending back is not affected.
- A check still running does not refuse the acceptance, because the merge gate waits for it. The person chose this on
  20 December 2026.
- The policy lives in one place, `deliveryAgainst`, which `mergeGateHolds` and the new `acceptGateRefuses` share, so 4C-2
  has one function to make read the project's stored policy. The merge gate's notes are unchanged in meaning; two lose a
  few words ("just before the merge", and the advice on another commit now reads "push that commit, or review what is
  there").
- The delivery card shows the server's message for a code it has no words of its own for, so it needed no change. The MCP
  description of `reet_decide_delivery` (`mcp/src/server.ts`, `internal/api/mcp_tools.json`), `docs/mcp.md` and
  `docs/factory.md` say so.

Tests: `TestAcceptingADeliveryIsHeldToTheMergeGatesPolicy` accepts with nothing against it and with a check still running,
and is refused, with each piece named and nothing recorded, for a failing check, an open thread, a change request, all of
them together and a pull request at another commit; sending back stays open. Its five refusing cases fail without the
change (each accepts). The merge gate's own table, `TestThePullRequestIsCheckedOnGitHubJustBeforeTheMerge`, passes
unchanged.

**Not done:** the policy is not stored or editable per project yet (4C-2). The MCP route is covered through
`DecideDelivery`, which it calls with the same input; there is no API-level MCP test with a pull request, since the API
fixture has no machine that reports one. No microVM code changed.

## SEND-BACK-LIMIT-4D: One limit on sending a pipeline back (20 December 2026)

Stage 4D, slice 4D-1, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md).

- `store.GafferOutcomeSession` gains `SendBacks` (every send-back, by anyone) and `SendBackLog` (the latest 6, newest
  last: `by` person, mcp, gaffer or gate, the stage, the reason clipped to 240 bytes, when). No migration: both are new
  JSON fields of the pipeline.
- `sendPipelineBack` (`internal/gaffer/outcome_manage.go`) takes who sends it back, counts and logs every send-back, and
  past `maxSendBacks` (3) refuses anyone but the person with the conflict `send_back_limit`, which lists what was tried.
  The person's decisions (20 December 2026): the limit stops only automatic senders (Gaffer, MCP, and the merge gate from
  4D-2), the person can always send back; and the limit is a fixed 3.
- MCP is told apart from the person by the entry point, never by the request: `SendPipelineBackByMCP`, and
  `DeliveryDecisionInput.ByMCP` (`json:"-"`) set by the MCP handler.
- Gaffer's verify rounds (`maxVerifyRounds`, 2) count towards it. A verify that finds work at the limit leaves the
  delivery to the person with a note naming each send-back. The delivery review is already the attention item (Home's
  **Review delivery**), so no new kind of item was added.
- The MCP descriptions of `reet_send_pipeline_back` and `reet_decide_delivery`, `docs/mcp.md` and `docs/factory.md` say so.

Tests: `TestOnlyThePersonSendsAPipelineBackPastTheLimit` and `TestTheVerifyStageStopsAtTheSendBackLimit` fail without the
limit (MCP's fourth send-back goes through; the verify note never says so).

**Review fix (Codex on #1273):** the limit was checked before the delivery decision's own `check`, which recognises a
replay. Two overlapping MCP calls with one request ID at the third send-back could both pass the first replay lookup;
the second then got `send_back_limit` although its decision had been recorded. Both limit checks in
`sendPipelineBack` now come after `check` and still before any change. `TestASendBackReplayedAtTheLimitIsTheRecordedDecision`
fails without it.

**Not done:** the failed merge gate sending the pipeline back (4D-2) and keeping accepted evidence past the history trim
(4D-3). No microVM code changed.

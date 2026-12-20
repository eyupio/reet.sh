## ACCEPTANCE-KEPT-4D: An acceptance and its evidence outlive the history trim (20 December 2026)

Stage 4D, slice 4D-3, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md). It follows GATE-SENDS-BACK-4D.

- `trimDeliveries` (`internal/gaffer/outcome_delivery.go`) is now the one trim of a pipeline's decisions (the person's
  and MCP's decision, Gaffer's verify and the merge gate each had a copy). It keeps `store.MaxGafferDeliveries` (20),
  dropping the oldest decision that is not an acceptance first; acceptances go, oldest first, only when they alone are
  over the limit. A request sent again (`sameDecision`) and an audit still find what was accepted.
- `addEvidence` no longer drops the evidence of the commit last accepted to make room, as it already kept that of the
  commit being added. With no room left it refuses, as before ("This review holds as much evidence for this commit as it
  can"). Only the latest accepted commit is kept whole, so evidence cannot be locked up by every acceptance ever made.
- The decisions and evidence live on the pipeline's record, which is kept when its sessions end, so nothing else needed
  changing for the record to outlive the session.

Tests: `TestAnAcceptanceAndItsEvidenceOutliveTheTrim` fails without each half (the acceptance is the first trimmed; one of
the accepted commit's evidence is dropped).

**Own review fix:** as first written, a decision recorded after a run of acceptances was itself the one trimmed, so it
vanished as soon as it was saved. The trim now never drops the newest entry. The test's third case fails without this.

**Not done:** nothing further is planned for 4D. No microVM code changed.

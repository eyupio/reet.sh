## SHIP-GATE-4A: One delivery through every failure of the stage 4 ship gate (20 December 2026)

Stage 4A, fourth slice, in [the roadmap](../../roadmap.md). The roadmap's ship gate for stage 4 asks for a fixture that survives a
controller restart, a worker disconnect, a failed check, a changed pull request head and a lost approval response, produces one
delivery, refuses outdated evidence and never merges twice. Each failure was tested on its own; nothing chained them, and "merges
once" could only be counted as merge launches, because the test machine had no pull request that could be merged.

`TestADeliveryThroughEveryFailureOfTheShipGateMergesOnce` (`internal/gaffer/outcome_ship_gate_test.go`) gives the test machine a
pull request that can be merged and counts every merge made of it (`shipPull`). One delivery then meets, in order:

- a controller restart while it waits for its review;
- a check failing after acceptance (the merge is held back and nothing starts);
- a pushed fix that changes the pull request's head (the decision on what was reviewed before is refused; the new commit is
  accepted);
- a lost answer to the merge approval (the same approval again is the one recorded);
- the merge session merging, its machine dropping, the session ending before it hands over and the controller restarting (tried
  again and approved again, nothing merges a second time).

It ends with one merge of the pull request, one merge session, the pipeline done and accepted at the fixed commit, and one
pipeline. With MERGED-ONCE-4A, MERGE-GATE-4A or MERGE-APPROVAL-ONCE-4A switched off in turn, it fails at that step.

**Checked:** `go vet ./internal/gaffer`; `go test -race -count=3` on the new test.

**Not done:** this is the fixture half of the ship gate. The supervised trial on a disposable repository, with a real machine,
agent and GitHub, needs authorisation and stays open. No product code changed.

## FLAKY-TESTS-10: four unstable tests with a known cause (28 December 2026)

Tests only; no product code changed. Their rows are gone from [the list](../flaky-tests.md).

- `TestAKeptVMThatHasNotConnectedYetIsStillKept` gave its request 50 ms, which could be gone before the host was asked. The
  request now ends as the host is asked. The list had suggested changing `wakeKeptVM`; that would make a request that has
  already ended start a VM, so it was left as it is.
- `TestAVMDestroyedWhileItsStartWaits/then_stopped`: with its VM gone there is nothing to remove, so the start can have
  stopped before it answers. The test takes `stopping` or `stopped`, and still requires `stopped` at the end.
  `TestAStopWhoseVMIsAlreadyGoneAsksNothing` had the same gap and was not on the list.
- `TestAMachineLeftOfflineIsReportedToItsOwnerOnce` and `TestGafferAcceptingADeliveryTellsThePersonOnce` set the notifier
  after the storage monitor that reads it had started. They now give it as the server is built, and so does
  `TestARemovedMachineIsNotReportedOffline`, which was not on the list. `cmd/reet` always did.
- The `phone-chat` toast over **Clear** needed no change: until #1345 a toast that came in under a resting pointer never
  left. That this was the cause is read from the code; the failure was not reproduced.
- Three project run tests, found when one failed on this pull request: a run counts as finished when its last member is
  stored as started, just before that start is audited, and they read the audit in between. They now wait for the run's
  driver to finish, as the selection run test did. With the audit slowed by 300 ms the old tests fail and these pass.

**Not done:** the other rows have no known cause, and several are past their date with no owner.

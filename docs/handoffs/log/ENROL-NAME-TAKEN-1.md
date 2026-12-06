## ENROL-NAME-TAKEN-1: an enrolment code no longer replaces a machine that is already enrolled (5 December 2026)

Why. A code enrolled a machine under any name, and when that name belonged to an enrolled machine it silently enrolled that
machine again: same id, new secret, the old secret dead. Anyone holding a code could take over a machine by naming it, and
the code was spent either way. Only `reet agent enroll --again` meant to do that.

What changed.

- `Store.EnrolWithCode` (`internal/store/store_enrol.go`) takes a `replaces` machine id. A code replaces an enrolled machine
  in place only when `replaces` is that machine's id. Otherwise it returns the new `EnrolNameTaken`, with one sentence for a
  name that is the machine's own name and another for a name that is another name of it (a merged alias). The refusal rolls
  the claim back, so the code is not spent. `replaces` with no machine of that name inserts a new machine, as before.
- `POST /api/v2/sync/agents` (`internal/api/sync_control.go`) reads a `replaces` field and answers a refusal with 409 and
  the sentence.
- `reet agent enroll --again` (`internal/scan/agent_enrol_again.go`) sends its own machine id as `replaces`. Both it and
  `reet agent enroll` print a 409's sentence by itself, without "controller 409 Conflict:".
- `docs/controller-sync.md` says a code never replaces an enrolled machine without `--again`.
- Every caller of `EnrolWithCode` in the store tests passes `""`; `TestEnrollingAgainWithACodeClearsTheMark` now sends the id.

Checked.

- `TestEnrolCodeUnderATakenNameIsRefusedAndKeepsTheCode` failed to build, and passes: both sentences, the real machine still
  authenticates, the code is still good and `--again`'s request replaces in place.
- `TestAnOlderEnrolAgainIsRefusedAndKeepsTheCode` got a 201 (the machine replaced) and now gets 409 with the code kept.
- `go test ./internal/store ./internal/scan`, `go test ./internal/api -run 'Enrol|Machine|Private'`, `go build ./...` and
  `go vet` on the three packages pass.

Not checked.

- Not tried against a running controller with a real `reet agent enroll --again`; `TestEnrolAgainKeepsEveryLocalSetting`
  covers the request end to end.
- A machine that is gone for good cannot be taken over while keeping its history: remove it, then enrol. A code is not bound
  to one machine when it is made.

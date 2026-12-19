## OPERATOR-LOG-RACE: Read the operator tests' captured log under a lock (19 December 2026)

`TestEveryOperatorCallIsInTheActivityLogUnderTheTokenNameAndNeverItsValue` failed in CI with "race detected during
execution of test" (seen on #1237's `go (api-1)` shard, a pull request with no Go change). `newOperatorEnv` pointed the
global logger at a plain `bytes.Buffer` and the test read it at the end, while a server an earlier test had left running
(its setup-batch purge loop, `setup_fleet.go`) could still write `setup batches: purge: sql: database is closed` through
`log.Printf`.

- `newOperatorEnv` now uses the existing `captureLog(t)` (`api_test.go`), whose writer and reader share a lock, and the
  package-level `testLogOutput` it no longer needs is gone.

Checked: `go vet ./internal/api`; the operator tests and `TestFactoryControllerSkillIsServed` under `-race`; and a
throwaway test that logs from another goroutine while reading `e.logs`, which reported a data race on `main` and
passed with this change (not committed).

Not changed: test servers made by `newSrv` and `newAccountsSrvStore` are closed with `httptest.Server.Close` only, so
their background loops (setup-batch purge among them) outlive the test and log against a closed store. Closing the API
`Server` in those helpers would stop that, but touches every test that uses them; left for whoever owns the test helpers.

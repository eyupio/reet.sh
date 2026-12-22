## BUSY-REPORT-RACE-1: The busy provider test makes the provider busy first (22 December 2026)

`TestABusyProviderDoesNotUseUpAnAutomaticReport` (`internal/gaffer/outcome_runs_test.go`) failed once in a local run of the
whole package under the race detector: "a refused report was counted or made". It fails about 5 times in 100 by itself, on
`main` and on the code before stage 5A alike (9 in 100 there).

**Cause.** The test let the outcome settle and only then made the provider busy. The outcome supervisor asks for the report
as soon as the outcome settles, so it sometimes got the report first. The product did nothing wrong.

**Fix.** The provider is busy before the outcome is made. No time limit changed. None in 200 runs failed, and the test still
fails when a refused report is not given back (`go test -overlay`).

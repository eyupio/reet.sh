## CI-RELEASE-VERIFY-SHARDS-2: the browser suite runner's test no longer races node's first start (13 December 2026)

Why. The first `binary release` run with six `verify` shards (49147945406, commit `095d21eff`) passed `store`,
`api-1`, `gaffer-1` and `gaffer-2` in 11 to 22 minutes and failed `rest` on one test,
`TestAHungBrowserSuiteIsStoppedByNameAndTheRestStillRun` in `scripts`: "output lacks \"started\"". So `publish` was
skipped again and the dev binaries stayed at the build of 12 December.

What was wrong. The test gives each of three stand-in suites one second (`REET_SUITE_SECONDS=1`) and expects the
hung one to have written `started` before it is stopped. In the failed run the first suite wrote nothing in its
second, the second (which only prints and exits) was stopped at one second too, and the third ran at once: the test
took 2.27 s. Nothing had run `node` in that job before the tests, because CI-RELEASE-VERIFY-SHARDS-1 left the package
installs out; in `image.yml` `npm ci` has run it twice by then. So the test was timing node's first start on a fresh
runner, not the script. That the cause is the first start is read from those timings, not measured on the runner.

What changed. The test starts `node` once before it runs the script, and fails with node's own output if that does
not work. The one second limit is as it was.

Checked. With a stand-in `node` on the PATH whose first start takes two seconds, the test failed before the change
with the message above and passes after. It also passes as it did with the real one. `go vet ./scripts/` passes.

Not checked. The `rest` shard on a GitHub runner with this change: `verify` does not run on pull requests, so the next
run on main is the check.

Next. Watch that run's `verify (rest)` and `publish`. If `rest` fails again on this test, node's first start is not
the cause and the shard's log is where to look.

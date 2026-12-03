## SUITE-LIMIT-1: A hung browser suite fails by name, and a missing mirror no longer fails the browser jobs (2026-12-03)

A review of `flaky-tests.md` against the last 300 `terminal browser` runs (25 November to 3 December) found two
problems the list understated.

**Hangs.** 14 browser jobs on main ran to their 20 minute limit and were cancelled, silently, with no failure shown:
`phone-dialogs` 11 times (29 November to 1 December) and `phone-home` 3 times (1 and 2 December). The hung suite was
`launch` twice, `add-project-github` twice and `terminal-upload` once in the five logs read; none printed anything. The
trace added on 1 December for a cancelled suite never ran: the runner kills `run-browser-suites.sh` outright ("Terminate
orphan process") rather than signalling it.

`scripts/run-browser-suites.sh` now runs each suite under `timeout` (600 s, `REET_SUITE_SECONDS` to change it, none
where `timeout` is missing, as on a stock Mac). A suite past its limit is stopped, named as timed out with what it had
written, and the remaining suites run. 600 s is above the slowest passing suite in 1,822 timed runs (`session-workspace`,
451 s) and leaves a 20 minute job room for the rest. The hangs themselves are not fixed; the entry in `flaky-tests.md`
now covers all three suites.

**Setup.** On 29 November between 08:00 and 08:28 Prepare Chromium failed on five jobs on five runners at once
(`playwright install --with-deps`, apt exit 100): an Ubuntu mirror outage. Both browser workflows now try the install
three times with a pause, as `gaffer-offline.yml` already did. The `phone-dialogs` setup entry is removed.

**Checked**

- `TestAHungBrowserSuiteIsStoppedByNameAndTheRestStillRun` (`scripts/`): a hanging, a failing and a passing fake suite;
  the hang is stopped at a 1 s limit and named, the failure is named as a failure, the passing one still runs. Without
  the change the test hangs until Go's own limit. `go vet` clean; both workflows parse as YAML.

**Not done**

- The other entries were left as they are: `terminal-phone`, `navigation` (its "Browser has been closed") and
  `terminal-compose` did not recur in those 300 runs; they can go at their fix-by date if that holds.
- `session-end-gaffer` failed 14 times on main up to 1 December; 348fdd4 fixed it that day and every run since passed.

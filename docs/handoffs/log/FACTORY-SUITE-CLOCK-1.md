## FACTORY-SUITE-CLOCK-1: The Factory browser suite no longer fails when a run takes over a minute (2026-11-28)

`web/tests/gaffer-factory.e2e.mjs` builds its fixtures from `now`, read once when the script starts, and then asserts
durations the page works out from its own clock ("42 min", "last active 20 min ago"). A run that reached those lines
more than a minute after it started read "43 min" and failed. That happened on #979 in `gaffer-settings (3)`, a pull
request that does not touch the suite.

**What changed.** The first block of cases, the only one that asserts minutes, fixes the page's clock at `now` straight
after the workspace opens (`page.clock.setFixedTime`, which leaves timers running). Two lines, test only.

**Checked.** With `now` set 61 seconds back to stand in for a slow run, the suite failed before the change ("31 min"
for "30 min") and passes after it. It also passes unchanged, against a built UI of `aa00a2e`.

**Not checked.** The other browser suites were not searched for the same pattern. The looser match a few lines up
(`2\d min ago`) was left as it is.

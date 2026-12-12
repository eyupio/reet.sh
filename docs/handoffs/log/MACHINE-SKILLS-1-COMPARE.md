# MACHINE-SKILLS-1-COMPARE: compare the shared home skill folder

Next step from [MACHINE-SKILLS-1](MACHINE-SKILLS-1.md). The machine review now
lazily compares its most recent complete shared home-folder observation with
the current effective active sync set. A digest represents canonical relative
paths, contents and executable bits. A matching folder name on its own proves
nothing. Case or normalisation collisions, incompatible evidence, and partial
reads do not count as a match. Stale, superseded or missing observations make
no absence claims. Only current-enrolment and account-owned data is read.
Other agent folders and projects are explicitly outside the comparison.

A GET returns names and classifications, not hashes or bytes. Opening or
refreshing does not request a scan, queue a job, upload files, enable writes
or change sync policy. Existing import remains separate. The next change
should verify recovery of exact approved bytes from a private copy on another
disposable machine, before adding opt-in Core policy controls.

Verification: store/API tests cover exact hash matches, same-name differing
files, case collisions, stale, paused and incomplete observations, scan
invalidation and account ownership. In the browser, comparison loads only
when opened, uses the selected connector, and drops absence claims after a
stale refresh, without a write request. Impeccable Operate context and its
detector were applied, with 320, 390 and 1440 px fixture renders inspected
in light and dark. No production fleet or physical handset was used.

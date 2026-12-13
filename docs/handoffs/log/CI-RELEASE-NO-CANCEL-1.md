## CI-RELEASE-NO-CANCEL-1: a push to main no longer cancels the `binary release` run in progress (13 December 2026)

Why. The micro VM spike's guest installs the `dev` binaries, and it kept installing the build of 12 December
(`2361a042d`) after the fix it needed (#1158) had merged. Every `binary release` run on main on 13 December was
cancelled by the next merge before `publish`: fourteen in a row between 09:25 and 14:54 UTC, the last two by #1154 and
#1159. A run that publishes took 75 to 135 minutes on 10 to 12 December and merges came 20 to 50 minutes apart.

What was wrong. `release.yml` has one concurrency group per ref for pushes, with `cancel-in-progress: true`.
CI-MAIN-NO-CANCEL-1 (#1066) fixed the same thing for `image.yml` and left this workflow as it was.

What changed. `cancel-in-progress` is now true for pull requests only, the same expression as `image.yml`. On main one
run waits behind the one running and a newer waiting run replaces it, so the newest commit always publishes; the dev
binaries can lag one run behind the newest merge. A tag push has its own ref and group, as before.

Checked. The line is the one `image.yml` has carried since 5 December. The workflow file still parses
(`python3 -c 'import yaml'` load).

Not checked. The behaviour itself: it shows only on main, on the first merge made while a run is in progress. Merging
this cancels the run in progress once more, because that run started under the old rule.

Next. After the merge, see that the next merge leaves the running `binary release` in progress and its own run
`pending`. If dev binaries still lag badly, the cause is the run's length (`verify` reruns the whole suite on one
runner), not cancelling.

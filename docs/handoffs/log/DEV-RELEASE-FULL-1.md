## DEV-RELEASE-FULL-1: old dev builds are kept for 7 days, because the release was full (28 December 2026)

`binary release` on `0dfdae0` (#1414) passed its tests and builds, then `publish` failed:
`HTTP 422: file_count limited to 1000 assets per release`. Each merge adds five files to the rolling `dev` release, and the
daily cleanup kept 14 days of them. It held 199 builds. The cleanup of 27 December had also deleted nothing, because a
release was running for the whole ten minutes that it waits.

Installs were not affected: `dev-build.txt` moves last, so it still named the build before.

- `KEEP_DAYS` is 7 by default, the person's choice, in `release-prune-dev.sh` and `cleanup-releases.yml`. The 20 newest
  builds and the one that `dev` points at are kept whatever their age.
- The person approved both of these: one cleanup run by hand with 7 days, which deleted 101 builds and left 495 files, and
  one re-run of the failed `publish`, which passed.

Known limits: the busiest week so far added about 600 files, so 7 days fits with room for a few missed cleanups. Nothing
warns before the release is full. The cleanup's own test runs only in its workflow, not on a pull request.

Tests: `release-prune-dev-test.sh` now checks the default age; it fails with 14.

## POOL-CHROME-2: The docs browser check uses Google Chrome stable too (2026-12-03)

Follows POOL-CHROME-1, which moved the browser suites to Google Chrome stable and left `docs.yml` on Playwright's own
Chromium. The docs smoke test (`scripts/check-docs-browser.py`) now runs in `google-chrome`, installed with
`python -m playwright install --with-deps chrome` when the runner has none, so every browser job on both kinds of
runner uses the same browser.

**First pool run on Chrome 158.** The push to `main` at 6278c483 ran every phone and terminal UI job on the pool with
Google Chrome 158.0.8127.107; all passed, none hung (phone-home 11.3 minutes, the slowest terminal UI shard 18.9).

**Why those jobs waited up to 70 minutes to start.** The controller put 93% of the pool's queue wait between 18:30
and 20:10 UTC down to runners failing to start: host `zoomies-8vcpu-31gb-dev` failed 59 of 59 starts from 18:41,
because Docker could not create volumes (`/var/lib/docker/volumes`: read-only file system). That is the host, not this
repository; cordoning it and checking its disk is an operator's job.

**Checked**

- `docs.yml` parses as YAML; the pull request's docs job runs the check on the pool.

## POOL-CHROME-1: The self-hosted pool runs the browser suites in Google Chrome stable (2026-12-03)

Follows SUITE-HANG-1, whose "Not done" said the pool used Chrome for Testing 156 (build 1248) where GitHub's runners
use Google Chrome 158.

**Change.** Every Prepare Chromium step (`terminal-browser.yml` three times, `gaffer-settings.yml`,
`gaffer-offline.yml`) now uses `google-chrome`, and when a runner has none, installs it with
`npx playwright install --with-deps chrome` (Google's stable channel, from Google's apt repository), keeping the three
tries. GitHub's runners already have it, so nothing changes there; the pool's runners now get the same browser.
A runner that has only `chromium` and no `google-chrome` now installs Chrome instead of using it.

**Checked**

- The three workflows parse as YAML.
- `gaffer-settings` always runs on the pool, so the pull request ran it there; its Prepare Chromium log shows the
  Chrome version installed.

**Not done**

- `docs.yml` (also on the pool) still installs Playwright's Chromium through Python for its docs smoke test. It stubs
  no routes and has not hung.
- The `unrouteAll` guard from SUITE-HANG-1 stays: it is cheap and holds for any browser.

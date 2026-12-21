## KENNEL-CI-PINS-1: workflow actions are pinned to commits, jobs have timeouts, and CODEOWNERS exists (21 December 2026)

Why. Kennel Club reported `ci.action_not_pinned` in fifteen workflows, `ci.no_timeout` in `image.yml`, `release.yml`
and `docs.yml`, and `setup.codeowners`.

- Every external action in `.github/workflows/` is pinned to the full commit SHA its tag pointed at on 21 December
  2026, with the tag kept as a trailing comment (`@<sha> # v7`). `.github/dependabot.yml` had an empty
  `package-ecosystem`, so nothing would have moved the pins; it now updates `github-actions` weekly, in one group.
- Timeouts, about twice each job's observed p95 on the fleet over the last 90 days: `image.yml` publish 70 (p95 35
  minutes), `release.yml` source 10, web 15, build 20 (the slowest platform's p95 is about 8), publish 10, and
  `docs.yml` deploy 10.
- `.github/CODEOWNERS` routes every file to @jnnngs. Requiring code owner review is a branch protection setting and is
  not changed here.

Checked: actionlint reports nothing new on the changed workflows; every `uses:` outside `./` is a 40-character SHA.

**Not done:** the `ci.label_unserved` findings (`notes.yml`, `gaffer-settings.yml`, `image.yml`, `terminal-browser.yml`,
`release.yml`) name `ubuntu-latest`, which GitHub's own runners serve. Those jobs are on GitHub's runners on purpose
(see the comments on `go` in `image.yml` and `verify` in `release.yml`), so the findings are for waiving in Kennel Club,
not for a change here.

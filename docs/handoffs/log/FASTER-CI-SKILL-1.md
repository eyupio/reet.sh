## FASTER-CI-SKILL-1: Add a built-in skill for faster GitHub Actions checks (27 December 2026)

**Why.** This repository and `eyupio/zoomies` have just made their pull request checks much faster. The method and its
traps were spread over handoff entries, workflow comments and commit messages, so nobody else could use them.

**What changed.** `reet-faster-ci` measures first (waiting apart from running, along the longest chain of jobs), then works
in order: stop needless runs, break false dependencies, run only what a change can affect, make slow set-up cheap, reuse,
and split last. It makes the change when asked to, and only reports when asked for an audit. `recipes.md` holds the
workflow and shell to adapt, `stacks.md` the commands for each language and build tool, `runners.md` the sizes, limits and
prices of GitHub-hosted runners and advice for self-hosted ones. `ci-timings.py` reads the timings through `gh api`.

**What was learned while testing it.** Agents tried it on sample repositories (Node with Python on a self-hosted pool,
Rails with a merge queue, Android with Rust on billed minutes), and three rules in the first draft were wrong:

- Handling `closed` inside the main workflow leaves a skipped required check on the commit, and GitHub counts skipped as
  passed. It now has a workflow of its own.
- "Publish only if this is the newest commit" never publishes on a branch that moves faster than its checks. It now refuses
  only to go back.
- A scoped default branch must compare with the last run that passed, not the last that finished, or a later push can go
  green over a fault.

An audit trial on a snapshot of `eyupio/zoomies` from before its speed-up picked the same two largest changes that repository
made (splitting the browser suite and leaving the SQLite library out of the race detector), and changed nothing.

**Checked.** `scripts/faster_ci_skill_test.go` runs the scripts in `recipes.md` as they stand, and checks the figures of
`ci-timings.py`. The built-in skill tests and the docs hook tests pass. `actionlint` and `shellcheck` accept the recipes,
except `queue: max`, which actionlint 1.7.12 does not know yet. The sharing card was rendered with
`scripts/capture-skill-cards.mjs`.

**Not checked.** No recipe has run on GitHub itself, and the time savings in the trials are estimates. Prices, limits and
tool versions were read in December 2026 and will age.

## CI-FASTER-3: `main`'s browser tests run on GitHub's runners (22 December 2026)

Why. On pull requests `terminal browser` ran on GitHub's runners, and on `main` on the self-hosted pool. In the last 100
runs (21 December 09:54 to 22 December 10:10 UTC) every job took about 1.8 to 3.3 times as long on the pool, by its median,
and 9 of 164 finished jobs failed there against 10 of 469 on GitHub's runners. `terminal ui (1)` failed 4 of 15 times on the
pool and 0 of 43 on GitHub's.

What changed. The three `runs-on` lines in `.github/workflows/terminal-browser.yml` say `ubuntu-latest` for every event. The
repository is public, so GitHub does not charge for these runners.

Checked. The file parses, and nothing but those three values differs from `main`. The jobs already pass on `ubuntu-latest`
on pull requests. The change itself can only be seen on `main`, on the first push after the merge.

Left as it was. The steps that install Chrome, tmux and the font when a runner lacks them, and the time limits, which were
set for the pool. The runner does not explain every failure: `phone-zoom` failed on both kinds (1 of 19 and 4 of 49). #1316
settles that suite and `desks`, and stops a merge cancelling the run before it.

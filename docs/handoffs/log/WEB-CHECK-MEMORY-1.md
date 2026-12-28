## WEB-CHECK-MEMORY-1: the web check has the memory it needs on the fleet's runners (27 December 2026)

**Why.** The binary release for `d15886d8` failed with every web test passing: `svelte-check` ran out of heap, so nothing
was published and machines did not update. Node takes half of the memory a runner has. The x1 and mach runners give a job
1956 MB, so a heap of 978 MB, and `svelte-check` fails at 960 and passes at 1024. No one change caused it: the last commit
that did publish fails at 960 too. Pull requests never see it, as they run on GitHub's larger runners.

**What.** `release.yml` (`web`) and `image.yml` (`checks`) set `NODE_OPTIONS=--max-old-space-size=1536` for the step that
runs `npm run check`. It is not in `package.json`, where it would lower the limit on a developer's machine.

**Checked.** Peak memory of `svelte-check` here: 1191 MB at a limit of 1024, 1408 MB at 1536 and 1689 MB at 2048, which
is too near the 1956 MB of the smallest runner. `npm run check` and the build pass at 1536.

**Not checked.** A fleet runner: only a push to `main` runs there. When `svelte-check` nears 1536 MB, give the runners
more memory rather than raise this again.

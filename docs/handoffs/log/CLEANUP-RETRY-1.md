## CLEANUP-RETRY-1: the two scheduled cleanup jobs try a GitHub call again when the pool's connection to it drops, and the artifact cleanup gets 30 minutes (2 December 2026)

Cleanup Old Container Images and Cleanup Old Artifacts run daily on the self-hosted pool, and both kept failing on main: the
images job on 4 of its last 8 runs (25, 27 and 30 November, 1 December) and the artifacts job on 2 of 8 (30 November,
1 December). Every failure read is the pool's call to api.github.com failing. Five of the six are `dial tcp
20.26.156.210:443: i/o timeout` after 30 s, always the same address (it is not in the ranges `gh api meta` lists for the API,
web, actions or git; what that means for the pool's network is not known), and the sixth is `gh: Server Error (HTTP 502)`.
The images job failed twice at its check that no image is being published and twice at a delete; the artifacts job failed at
a delete each time. None of the scripts tried a call again, so the first failure ended the job, the rest of that day's work
was left for the next run, and the red mark stayed on main. After the last two failures the dry run below found 785
artifacts waiting to be deleted.

Items 1 to 3 merged in #1021 on 2 December without this entry, which is why it arrives with item 4.

What changed.

1. **`.github/scripts/gh-retry.sh`** (new), sourced by `artifacts-prune.sh`, `ghcr-prune.sh` and `ghcr-prune-tags.sh`. It
   defines `gh` as a wrapper, so every `gh api` call in those scripts is covered, and so is one added later.
   - A call that failed with a timeout, a reset or refused connection, a failed lookup, or HTTP 429 or 5xx is tried again:
     four tries, with pauses of 5, 10 and 20 s (`GH_TRIES`, `GH_PAUSE`). Any other failure (not found, forbidden, a bad
     request, no login) is final at once, as before, so a real fault still stops the job and still shows red.
   - A failed try leaves no output behind, so a paginated list is never printed twice.
   - A DELETE that finds its target already gone (404) counts as done: the try before it may have gone through with its
     reply lost.
2. **Tests.** `gh-retry-test.sh` runs the wrapper against a fake `gh` that fails the way the real one does (a dial timeout, a
   502, a 404, half a page and then a timeout): 8 cases. Each of the three scripts' own tests gained a case in which every
   call to GitHub times out the first time, using the script's own functions. Run against the old scripts, those three cases
   fail ("a call that timed out the first time was not tried again", and in the tag prune "the prune stopped at a call that
   timed out the first time"); they pass now. Three deliberate breakages of the wrapper (no retries, output not held back,
   a delete's 404 not accepted) each fail `gh-retry-test.sh`.
3. **The workflows** run `gh-retry-test.sh` first, and say in their header comments what the retry is for.
4. **The artifact cleanup's time limit goes from 15 to 30 minutes** (`cleanup-artifacts.yml`; the image cleanup has 30). A
   real run costs about 1.6 s an artifact, the lookup of its run and then the delete: 435 artifacts took 11.6 minutes on
   24 November and 121 took 3.2 minutes on 1 December. So the 785 waiting would take about 21 minutes, a normal day's 435
   about 12, and the limit of 15 would have cut off each of the next two or three scheduled runs, which would delete what
   they reached and show red. Thirty minutes covers about 1,100 artifacts a run. The limit has no test: the dry run does
   not delete, so it cannot show the time of a real run.

What stays.

- The cause. The retry works around the pool's connection to api.github.com dropping now and then; it does not fix it, and
  the cause is outside this repository. Other failures on the pool in the last days look like the same kind of fault (an
  action that could not be downloaded from codeload.github.com, a `Failed to CreateArtifact: ECONNRESET` in the docs
  workflow), so the pool's network may deserve a look by whoever runs it.
- The cost of a call that keeps failing is up to about two and a half minutes (four tries of up to 30 s to connect, and the
  pauses), after which the job fails as before.
- Cleanup Old Dev Release Assets (`release-prune-dev.sh`) makes the same unretried calls and passed its last 10 runs, so it
  was not changed. The `curl` calls to ghcr.io and the `docker` calls in `ghcr-check-tags.sh` are not retried either; no
  failure of either was seen.
- The tests only run inside the cleanup workflows (as before), so a pull request does not run them.

What was checked.

- The four script tests pass here under `dash` (this container's `sh`) and `bash`, and both workflow files parse.
- The fails-first results above. The pool's failure itself cannot be had on demand, so the fake `gh` stands in for it.
- Both workflows were dispatched as dry runs from the branch of #1021 on the pool and passed. Cleanup Old Container Images
  took 2 min 20 s: all three test steps, and both real prune steps in dry-run mode (8 per-commit tagged versions and 27
  untagged ones would be deleted). Cleanup Old Artifacts took 7 min: both test steps and the real prune in dry-run mode
  (785 artifacts would be deleted). The tests ran there under the pool's own `sh` and `bash`.
- The per-artifact time in item 4 is read from the logs of the scheduled runs of 24 November and 1 December.

What was not checked.

- A retry against a real timeout from the pool.
- A real run over the backlog: the first scheduled run after this lands is the test of the 30 minutes.
- `shellcheck` and `actionlint`, which are not installed here.

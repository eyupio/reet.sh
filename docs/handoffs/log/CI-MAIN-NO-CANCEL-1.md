## CI-MAIN-NO-CANCEL-1: a push to main no longer cancels the `image` run in progress (5 December 2026)

Why. After #1059 made the Go shards fast enough to pass on pushes (9 to 20 minutes, `publish` 27), the dev image still did not publish. On 5 December three runs in a row were cancelled by the next merge before `publish` finished: the #1061 merge `ac8b8c6c4` (cancelled by #1062's), the #1062 merge `036820a00` (cancelled at 11:17 by #1060's merge `105108364`) and `105108364` itself (its `publish` was cancelled at 11:46:58, five minutes in, by #1063's merge `ae2767f7e`). Merges to main came 30 to 60 minutes apart and a whole run takes about 45.

What was seen.

- `image.yml` has one concurrency group per ref for pushes, with `cancel-in-progress: true`, so a new push cancels the older run, `publish` included. That is right for a pull request, where only its newest head matters, and wrong for main, where each run publishes the dev image.
- Merges to main on that day: 08:37, 08:46, 10:22, 11:05, 11:16, 11:46 (UTC).

What changed.

- `.github/workflows/image.yml`: `cancel-in-progress: ${{ github.event_name == 'pull_request' }}`, with a comment saying why. A run for a push (and a manual run) is no longer cancelled by a newer push. GitHub keeps at most one run waiting in a group, and a newer one replaces the older waiting one, so while a run is going, merges queue as one waiting run for the newest commit. That run then tests and publishes it. The commits skipped in between are not tested on their own as pushes; each was tested as a pull request.
- Pull request runs behave as before. The group name is unchanged.

Checked.

- The workflow still parses (`yaml.safe_load`) and the expression is the only change to the concurrency block. Nothing in the repo tests this block.
- This pull request's own run is a pull request run, so it shows nothing of the new behaviour. The real test is two merges to main close together: the first run should finish and publish, and the second should wait, then run.

Not checked / costs.

- A tag push (`v*`) is in its own group (the group includes the ref), so it is not affected either way.
- The main run that is going when this merges (`ae2767f7e`, run 47516182360) was started under the old rule. This merge should not cancel it, because the run this merge starts has `cancel-in-progress` false (GitHub reads that from the newer run; not observed yet), but a merge that lands before this one, under the old rule, still would.
- More Go shard minutes are spent on pushes, because runs that used to be cancelled now finish (each run's whole matrix, about 6 shards for 10 to 20 minutes).
- `binary release` (`release.yml`) is separate and was not changed.

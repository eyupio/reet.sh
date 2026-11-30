## FACTORY-PIPELINE-PUT-AWAY-1: a finished pipeline, and a stray stage goal, leave the Factory floor (30 November 2026)

**Why.** A finished pipeline could only be put away with its whole outcome, so an outcome still working held its
finished pipelines on the floor until every other pipeline ended. The Factory page's Other sessions also listed old
stage goals whose outcome was deleted or older than the page reads, with no easy way to clear them.

**What changed.**

- `store.GafferOutcomeSession` has `ArchivedAt`. `ArchivePipeline` and `DeletePipeline` in
  `internal/gaffer/outcome_runs.go` put one finished pipeline away, bring it back, or remove it. Deleting the last
  pipeline removes the now-empty outcome. Sessions and pull requests are not touched.
- The outcome keeps `UsedKeys`, the pipeline keys it has handed out. Adding pipelines takes keys no pipeline has used,
  deleted ones included, so removing one pipeline cannot give new work an identity its page, links or history still
  name.
- New routes: `POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/archive`, `.../restore` and
  `DELETE /api/v2/gaffer/outcomes/{id}/sessions/{key}`.
- The pipeline detail's bar and menu offer **Archive pipeline**, **Delete pipeline…** and **Restore pipeline** while
  its outcome stays on the floor; the list card offers the same on a tablet or phone. `Show archived` counts archived
  pipelines as well as archived outcomes.
- `Factory.svelte` and the inline `GafferFollowedSessions` leave a stray stage goal (its goal names an outcome, but
  the page no longer draws that outcome) out of Other sessions unless it needs the person. The goal is only the marker
  that hides its session from the other lists, and the controller clears it as the session ends.
- Tests: service tests for archiving, restoring and deleting pipelines while the outcome works and for collision-free
  keys after a delete; list-model and finished-watch tests for per-pipeline archive; a `strayStageGoal` unit test. The Factory browser fixture now writes
  an ordinary followed session's goal without an outcome line.

**Checked.** `go build ./...`, `go vet` on the touched packages, focused `go test ./internal/gaffer/`, the web unit
tests for the outcome/list/finished models, and `svelte-check` for the touched Svelte and TypeScript files. The
Factory browser suite was not run (no browser run in this worktree).

**Not checked.** The full Go suite and the browser suites. A pipeline archived while its outcome later archives (and
a restore of the outcome) was not exercised against a real controller. Archived pipelines are read-only in the UI, but
the other service methods do not refuse them server-side.

**Next.** Watch CI, resolve review threads, keep the branch current with `main`, then merge.

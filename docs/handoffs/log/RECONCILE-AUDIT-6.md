## RECONCILE-AUDIT-6: an edited copy is replaced once it has been still for a minute, and one changed again after reet replaced it waits for Retry (5 December 2026)

Why. A machine's pass backed up and replaced an edited copy the moment it saw it, even while the edit was still being
written, and a tool that writes into a skill's folder (output files, a cache) made reet back the copy up and replace it
on every pass, filling the backups (A-4, A-18 in part).

What changed.

- `editSettle = time.Minute` and `newestChange(dir)` (`internal/scan/reconcile_backoff.go`): the newest modification
  time of a copy and everything in it, links not followed (a link counts by its own time), what cannot be read adding
  nothing.
- `editReplaced` (same file): per `waitKey` (home, folder, lower-case name), the digest reet put back over an edit. It
  lives in memory like `installBackoffs` and is cleared by the same two paths through a shared `dropWaits`: `endWaits`
  (a Retry from the controller, reached from `reconcileAgentSkills` with the poll reply's `retry` names) and
  `forgetWaits` (a skill no longer Active). Keys carry the home, so homes never share an entry, and the map holds at
  most one entry per Active skill and managed folder.
- `(r *reconciler) editWait(f, a, name)`: the "changed again" sentence when `editReplaced` holds `a.Digest` for the
  key, else the "less than a minute ago" sentence when `0 <= now - newestChange < editSettle`. A copy dated after now
  never waits (Review Focus 4).
- `activeSkill` (`internal/scan/reconcile.go`) checks every copy that is an edit (the same test as before, now one
  closure `edited` used in both places) before staging, so nothing is fetched, moved or backed up while it waits; the
  skill is `failed` with the sentence, keeping what reet last installed (or reet's copy, when it is in place beside an
  edited case variant). An install that replaced an edit records `editReplaced`.
- `docs/sync-skills-between-machines.md` gains the two rules, one sentence each.

RULING. The plan lists the "less than a minute" sentence first; `editWait` checks `editReplaced` first, since a copy
changed again after reet replaced it is not replaced after a minute, so the first sentence would be untrue for it.

RULING. Six existing tests that drive the agent (`time.Now()` is the pass's clock) edited a copy just before the cycle,
so the edit now waited a minute: `TestAgentCycleReportsAnEditWhenStoppedBeforeTheInstall`,
`...AnEditWhoseCopyCouldNotGoBack`, `...AnEditWhenAnotherCopyCannotMove`, `TestAgentCycleKeepsUnsentNewsUntilItIsReported`,
`TestAgentCycleReportsEveryCopyThatWasNotReets` and step 5b of `TestSkillsEndToEnd`. Their edits are now dated two
minutes back with a new test helper `dateTree` (`internal/scan/reconcile_times_test.go`, unix only, as it dates a
link itself with `Lutimes`); the rule is unchanged. Tests at the fixed `reconcileNow` needed nothing: their files are
dated after it.

Checked.

- `TestReconcileLeavesACopyThatKeepsChanging` (three changes: edited, then failed twice with the second sentence and the
  change left in place, one backup; Retry through `endWaits`; edited again, two backups; nothing remembered once the
  skill is no longer Active) and `TestReconcileWaitsForAnEditToSettle` (a change 10 s old waits with the first sentence
  and no backup, and is replaced two minutes on; a change dated a day ahead is replaced at once) failed first (`edited`
  where `failed` was wanted) and pass.
- `TestAgentCycleRetryReplacesACopyThatKeepsChanging` drives the same through the agent cycle and a controller's
  `retry` reply. With `dropWaits` leaving `editReplaced` alone, it and the first test fail after the Retry.
- `go build ./...`, `go vet ./...`, `gofmt -l internal/scan`, `go test ./internal/scan -count=1`: clean and passing.

Not checked.

- Not tried on a real machine. A copy whose folder cannot be walked counts as still and is replaced at once.

Follow-up in the same pull request. `editReplaced` never expired, so one replaced edit made every later change of that
skill wait for Retry for as long as the connector ran. It now keeps the time beside the digest (`replacedAt`) and
`editWait` forgets the entry `editReplacedFor` (one hour, on the pass's clock `r.now`) after the replacement.
`TestReconcileForgetsAReplacedEditAfterAnHour` (waits at 59 minutes, replaced again at 61) failed first and passes. The
sync doc and `changelog.d/edited-copy-settles-before-replace.md` now say "within an hour", as the old words would no
longer be true.

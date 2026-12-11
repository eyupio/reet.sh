# MACHINE-DISK-3: opt-in local housekeeping

Stage 3 is local-only on Linux x64. It inherits Stage 2's single removal category: expired Reet-owned fragments
of incomplete managed OpenCode downloads. It does not remove Go build or module caches, installed packages,
repositories, worktrees, user files or backups. It adds no browser or controller write route, and needs no
new remote capability. Machine lock pauses scheduled runs; the local agent's normal foreground/background
daemon drives the timer. `agent run --once` does not run housekeeping.

The policy is absent (off) by default. `reet agent disk-housekeeping report --keep-days 7` starts a local
read-only review; 1–365 days are allowed and the age never drops below Stage 2's existing 24-hour expiry.
Review `reet agent disk-housekeeping status`. Only a successful report for that policy in the past 48 hours
plus `reet agent disk-housekeeping apply --confirm` enables scheduled removal. To change retention, go back
to report-only and confirm again. `off` revokes consent and no subsequent run starts; an unlink already in
flight cannot be recalled.

An updated policy is picked up by a running agent within about a minute. One run per day per revision is
kept across restarts; temporary busy/unavailable/changed checks retry no sooner than an hour. Each removal
uses Stage 2's exact permit, private staging-directory checks and shared installer lock, and re-reads policy,
identity and lock before unlink. It never scans Go caches as part of automatic housekeeping.

The last 32 local receipts record reviewed candidates and confirmed removals (`status --history`). Before
an apply, Reet writes and syncs a pending receipt. If the agent stops before saving the result, it reports
unknown rather than replaying it: switch to report-only to inspect again. An unreadable journal fails closed.
On-disk state is adjacent to the private enrollment; it is not a controller-wide reporting service.

Optional later Stage 4: a distinct, manually confirmed Go build-cache clear. It would require separate UX and
target validation, and is not part of this change.

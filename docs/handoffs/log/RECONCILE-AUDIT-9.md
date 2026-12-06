## RECONCILE-AUDIT-9: content checks follow reet's own links between the home skills folders and stop charging for unopened ones (5 December 2026)

Why. reet links a skill from one agent's folder to its copy in another (for example `~/.claude/skills/alpha` to
`~/.agents/skills/alpha`). The content check refused to open any link, so those skills showed no digest, and each
refusal still took a full share of the scan budget, so enough of them made later real skills read as `scan_limit`.

What changed.

- `collectContentObservations` (`internal/scan/content_observations.go`): when a skill's folder is a link, it is
  resolved with `filepath.EvalSymlinks` and read only if the result lies inside one of the home skills folders in
  `homeDirs` (those folders are resolved too, so a home behind a link works) and is not such a folder itself. A link that
  leads anywhere else, a broken link and a looping link keep `root_not_regular_directory` or their own issue and are
  never read; none of them fails the collection.
- A scan that ended at the root without opening a file (only issue `.` with `root_not_regular_directory`,
  `root_unavailable`, `root_missing` or `platform_unsupported`) now gives back its whole reservation. Other failed
  scans keep their charge.

Checked.

- `TestObservationFollowsReetsOwnLinksAndChargesNothingForAnUnopenedRoot` failed first (the link to reet's copy had
  `root_not_regular_directory`, and the real skill after nine unread links had `scan_limit`). Beside it:
  `TestObservationNeverReadsALinkOutOfTheSkillsFolders` (direct and chained links out),
  `TestObservationBrokenAndLoopingLinksDoNotFailTheCollection` and
  `TestObservationFollowsALinkWhenTheHomeItselfIsBehindALink`. All pass.
- `go build ./... && go vet ./...`, `gofmt -l internal/scan`, `go test ./internal/scan -count=1`.

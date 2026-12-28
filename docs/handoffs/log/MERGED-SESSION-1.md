## MERGED-SESSION-1: a session whose pull request merged ends instead of running on (28 December 2026)

Why. An agent could keep following, reviewing or babysitting a pull request after GitHub had already merged it,
often by someone else. `gh pr view <branch>` stopped finding the pull request once GitHub deleted the branch, and
the outcome supervisor only reconciled sessions waiting to start or advance, never an active following session.

What changed.

- **Immutable pull request identity.** A pipeline keeps the pull request number and address GitHub first reports.
  A GitHub inspect names that number on machines that negotiated `inspect-pull-v1`, and reads it by number. A
  machine without the number falls back to `gh pr list --head <branch> --state all` and then reads the newest
  matching pull request by number, so a merged pull request is still found after its branch is deleted. A closed
  pull request is returned as closed, never merged; a failed read stays unreadable.
- **Reconciliation of active sessions.** Every outcome supervisor cycle now reads GitHub for each following
  pipeline. When GitHub confirms the pull request merged at the commit the folder is at, the pipeline's following
  session is ended, its Gaffer goal is stopped, and the stage is recorded done by `github`. Any stages planned up
  to and including the merge stage are closed; the pipeline then advances normally. A merge of a delivery nobody
  accepted still stops at delivery review, as before.
- **No duplicate completion.** The transition is written only from the same following session, so repeated or
  concurrent reconciliation does nothing twice. Once a pipeline is done it is no longer read from GitHub, and an
  ended session is never restarted.

Tests.

- `internal/terminalhost/inspect_merge_test.go`: merged pull after branch deletion via the list fallback, reads by
  known number, closed unmerged pull, and failed GitHub read.
- `internal/terminalproto/inspect_test.go`, `internal/terminalagent/inspect_test.go`: pull number validation and
  `inspect-pull-v1` negotiation.
- `internal/gaffer/outcome_merge_test.go`: active session ends and goal stops on reconciliation, remembered pull
  number is passed on later reads, closed/unreadable/unconfirmed merges never complete, babysitting merge finishes
  without starting a merge session and leaves another pipeline alone, merge-stage merge recovery, stuck ended
  session recovery, unaccepted delivery stops at review, and a repeated reconciliation does nothing more.

Checked. `go vet` on the touched packages; targeted `go test` for terminalprotocol, terminalhost, terminalagent,
terminalbroker, agenthealth, api outcome/inspect/folder/merge tests, and gaffer merge/delivery/orphan/session/stage
groups; the new regression tests fail on the old behaviour (branch-deleted lookup, following session not ended).

Not done. No real machine, GitHub account or browser suite was run. A pipeline whose outcome was explicitly
stopped is left alone, because the person chose to stop supervising it. The machine fallback assumes GitHub still
lists a deleted branch's pull request under its old head branch name with `--state all`.

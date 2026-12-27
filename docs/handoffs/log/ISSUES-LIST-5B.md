## ISSUES-LIST-5B: labelled issues wait on the Factory page (27 December 2026)

The second slice of GitHub intake ([stage 5](../stage-5.md#5b--github-issues-from-one-repository)), on ISSUES-READ-5B.

- **The setting** is `issue_label` on `folder_projects`, "" for off. One project of an account can have one, checked in
  the same transaction as the save (`ErrIssueIntakeTaken`).
- **The read** is a worker of its own (`internal/api/gaffer_issues.go`), every two minutes and at once when a label is set.
  How the last read went is kept in memory only. A read that fails keeps the list and says why.
- **The records** are `github_issues`, one row for a repository and issue number. A listing replaces the list; a row
  outlives it only while the person has hidden that issue.
- **Which issues were started** is read from the outcomes (`GafferOutcome.Issue`), not stored twice. The outcome's own
  create transaction refuses a second one for the same issue, so two tabs cannot start it twice. Deleting the outcome
  brings the issue back.
- **The page** gets the list with `GET /api/v2/gaffer/outcomes`, so it makes no request of its own.
- **An issue's text is not reet's to obey.** The outcome form reads a pasted work order wherever it stands in the text, so
  an issue holding one would have become a plan written by its author. `issueObjective` quotes such a line.

Left out: a pause of its own (clear the label; Pause queue still holds what starts), a Read now button, a badge or a
notification for new issues, and an outcome started from a template is not linked to the issue.

Not checked: a real machine with real issues from end to end. That is 5B-4, with the person.

Tests: `store_github_issues_test.go`, `gaffer_issues_test.go`, `outcome_issue_test.go`, `issues.test.mjs`, the new browser
suite `factory-issues` and a step in `add-project-edit`. No microVM code is changed.

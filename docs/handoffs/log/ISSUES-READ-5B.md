## ISSUES-READ-5B: a machine reads a repository's labelled issues (27 December 2026)

The first slice of GitHub intake ([stage 5](../stage-5.md#5b--github-issues-from-one-repository)). A machine answers a new
message, `repo_issues`, with its own `gh` sign-in. The server never sees a GitHub token. Nothing sends the message yet, so
nothing changes for a person: the next slice adds the setting and the list. Machines updated meanwhile are ready for it.

- **A listing** is the open issues of one repository with one label, most recently updated first, at most 50. It holds
  titles only, cut at 120 characters, because an answer has to fit in 64 KiB whatever people wrote. `more` says that some
  were left out. Pull requests, which are issues to GitHub's API, are left out.
- **One issue** is read by its number, open or not and labelled or not, with up to 8,000 bytes of its text. `cut` says that
  there was more. This is what tells a closed, edited or unlabelled issue apart later, without guessing from a listing.
- The label may not hold a comma: GitHub's listing separates labels with them.
- Text is kept to plain characters, tabs and line breaks on the machine, so no terminal codes or hidden characters pass.
- The sign-in is checked only after a read fails, to say why. A listing that is repeated makes one request, not two.
- An issue that was deleted reads as `failed`, the same as GitHub not answering: `gh`'s reason is not passed on.

The feature is `repo-issues-v1`, offered where `repo-list-v1` is: `gh` on the machine and terminal access on. An older
machine is never asked and the broker answers `ErrRepoIssuesUnsupported`. It has a slot of its own on the machine, so
someone adding a project from GitHub does not find the machine busy with issues.

Tests: `repo_issues_test.go` in `terminalproto`, `terminalhost`, `terminalbroker`, `terminalagent` and `agenthealth`. The
two `gh` queries were also run by hand against this repository.

No microVM code is changed. An agent inside a microVM is a machine like any other and gains the same message.

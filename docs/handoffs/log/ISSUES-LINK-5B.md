## ISSUES-LINK-5B: the pull request names its issue, and a changed issue is said (27 December 2026)

The third slice of GitHub intake ([stage 5](../stage-5.md#5b--github-issues-from-one-repository)), on ISSUES-LIST-5B.

- **The pull request.** `issueLink` adds a sentence to the `pr` stage's prompt, in the part that is never clipped: "Closes
  owner/name#9" when the outcome has one pipeline, "For owner/name#9" when it has more. The repository is named so that a
  pull request raised on another repository (a fork's parent) never closes that one's own #9.
- **What changed.** The outcome keeps `issue.revision`, a hash of the title and text the person started from. After each
  listing, `readStartedIssues` reads the issue of every outcome still at work whole and says `edited`, `unlabelled` or
  `closed`. One listed with the time it was last read at is not read again.
- It is kept in memory beside the last read, since it is worked out from the outcome and GitHub each time. A restarted
  server says it again after its first read.
- The merge stage of an outcome's only pipeline closes the issue itself, so closed is not said then.

Known limits: a pipeline added after the first has raised its pull request leaves that one's "Closes" as it is. An edit past
the 8,000 bytes of text a machine sends is not noticed. Nothing is said while the label is cleared, or once the outcome has
finished. An issue that was deleted or moved keeps what was last said of it.

Tests: `TestThePullRequestNamesItsGitHubIssue`, `TestAStartedIssueThatChangedIsSaid`, `issues.test.mjs` and the browser
suite `factory-issues`. No microVM code is changed.

Also here: `terminal ui (real)` failed once on this pull request. `terminal.e2e.mjs` opened Earlier output, which is read
once, without waiting for the loop it had just typed to print its lines. It waits for the last line now. With the loop
slowed by two seconds it failed the same way before, and passes after.

And `binary release` failed on `main` at `d15886d`: `svelte-check` ran out of memory in its `web` job, on a runner where
Node's default limit was about 950 MB. The check needs between 1,000 and 1,100 MB now and has grown there bit by bit. The
two steps that run it on the fleet's runners (`release.yml` and `image.yml`) have a limit of 2 GB.

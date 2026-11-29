## SMALL-FIXES-1: a changelog fragment that stopped the release script, the bell's reads, and the backup size limit (29 November 2026)

Three small, unrelated fixes, one commit each.

### A fragment that was not a bullet

`python3 scripts/changelog_collect.py` stopped with
`changelog.d/skill-preferences.md: a fragment is one bullet and must start with '- '`. The fragment was two plain
lines. It is now one bullet with a bold lead and the same meaning.

Nothing in CI read a fragment: `scripts/check-notes.sh` only counted new files. It now runs the release script without
`--write` first, so the same parser that cuts a release reads every fragment on every pull request, and a malformed one
fails the `notes` check with the file's name. `scripts/check_notes_test.go` runs the real two scripts in a scratch
repository: a one-bullet fragment passes, a plain-text one fails and is named. The second test fails without the new
line in `check-notes.sh`.

Checked: the script without `--write` reads all 93 fragments and exits 0. Not checked: the workflow's own run on
GitHub (the runner image has `python3`; the first pull request after this one is the first real run). Because the
check reads every fragment and not only the pull request's own, a bad fragment that reached `main` some other way
would fail every pull request until it is fixed; that is the point, but it is worth knowing.

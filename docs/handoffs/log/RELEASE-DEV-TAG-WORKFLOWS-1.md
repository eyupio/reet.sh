## RELEASE-DEV-TAG-WORKFLOWS-1: a dev build that changes a workflow is still published (21 December 2026)

Why. The binary release for `896b0e1` (the #1290 merge) passed verify and every build, then `publish` failed in 20
seconds with `gh: Resource not accessible by integration (HTTP 403)`. GitHub never lets the workflow token point a ref at
a commit that itself changes a file in `.github/workflows/`, and no `permissions:` entry can grant that. Every dev
publish that succeeded was of a commit that changes no workflow itself (`f2f9c80`, `2adfea0`, `e6b9185`); `896b0e1`
changes 15 and `98d7b4c` (#1293) changes 14. With Dependabot now bumping actions weekly (KENNEL-CI-PINS-1), this
would recur every week.

- `scripts/publish-release.sh`: when GitHub refuses to move the `dev` tag with HTTP 403 and the commit changes a
  workflow, the build is published anyway (commit-named assets, the rolling names and `dev-build.txt`), the tag stays
  on the previous build, and the job logs a warning. Any other refusal still fails the job before anything is uploaded.
- Nothing reads the tag to choose a build: `install.sh`, `internal/agentupdate` and `internal/lifecycle` follow
  `dev-build.txt`. `release-prune-dev.sh` keeps the 20 newest builds whatever the tag says, so a tag one merge behind
  deletes nothing that is wanted. The tag catches up at the next merge that changes no workflow.

Checked: `go test ./scripts` and `go vet ./scripts`. The new case "dev commit that changes a workflow" fails without the
change with the same 403 the job printed.

**Not done:** giving the publish job a token that may move the tag (a GitHub App or a token with the workflows
permission, saved as a secret) would keep the tag exact; that needs a secret the owner creates.

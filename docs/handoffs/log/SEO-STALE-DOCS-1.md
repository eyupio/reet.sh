## SEO-STALE-DOCS-1: the worktree guide matches what reet does, and three internal reviews leave the public site (31 December 2026)

Why. A staleness check of the public guides against the code found two wrong statements in the worktree guide and three
internal reviews that were published, indexable and listed in the sitemap.

What changed.

- `docs/parallel-coding-agents-git-worktrees.md` said reet never removes worktrees automatically. It does: with the
  session's removal from history and in the scheduled clean-up, which is on by default (`internal/api/maintenance.go`).
- The same guide said a Gaffer chat runs in the project folder with no worktree, and `docs/start-agent-session.md` said
  so too. `isolateWorktree` (`internal/api/session_isolation.go`) gives every new agent start in a saved repository its
  own worktree, and the broker refuses a chat on a machine that cannot make one (`ErrACPWorktreeUnsupported`).
- `mkdocs.yml` excludes `agent-usage-review.md`, `factory-pipeline-review.md` and `ux-review.md`. No page links to them.
  The files stay in the repository. Their old addresses answer 404 once this is deployed.
- `AGENTS.md` lets a published comparison page, and the lines that list or link to it, name other products. Four such
  pages already did, against the rule as written. The owner approved this for published comparisons only.

Checked. `mkdocs build --strict`, `scripts/check-docs.py` and the hooks' tests. No Go or web test was run (docs only).

Left. `docs/device-checks.md` also reads as an internal ledger, but it is in the navigation on purpose.

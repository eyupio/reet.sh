## DISK-REVIEW-1: Review storage pressure and plan Ubuntu cleanup (2026-12-12)

Machines reuses current filesystem readings in the download review. Desk links show free bytes or inodes
for a critical filesystem first. The Ubuntu planner only copies selected commands. The existing download
permit is still the only remote removal action.

The standalone scripts/ubuntu-cleanup.sh adapts the linked Gist for narrow terminals. It requires explicit
--yes without a terminal and defaults interactive plan confirmation to no. Preview with --dry-run.
The upstream Gist is unchanged.

Checked the web build, cleanup and Desk terminal-target browser cases, Bash syntax and cancellation in
pseudo-terminals from 40 to 120 columns. No privileged cleanup or live machine testing.

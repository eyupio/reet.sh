# MACHINE-DISK-2: Review disk space

Stage 2 is deliberately limited to one known Reet-owned category: fragments of unfinished managed OpenCode archives
in `~/.reet/software/opencode/tmp` on Linux x64. It is not an explanation of everything on a disk. It reports recent
download bytes separately and keeps those downloads. A file is eligible only after the existing 24-hour retry period.
This adds no scheduled pruning. An existing software install may still expire old fragments as part of its normal download.

Machines opens a read-only preview for that machine and the download filesystem. An explicit second step confirms
the exact files shown. The connector signs the candidate set and directory identity against a five-minute permit:
no user-supplied paths or commands. Apply re-reads candidates before it starts and rechecks identity and consent at
each deletion. It rejects a changed or expired plan instead of applying a different one. The same process gate and
Linux staging-directory lock protect cleanup and managed downloads. The review does not follow staging symlinks,
remove linked or unknown files, or change installed agents, backups, worktrees, project files or histories.

The receipt shows file count and bytes removed, and available space before and after when measured. These are separate
numbers because parallel activity can change a filesystem. A partial result names the number actually removed; if
the connector did not confirm the result, a new review is required rather than automatically retrying. Audit records
the request separately from the result. Both operations require a ready connector, a signed-in Reet account with
terminal access and an unlocked, locally consented machine. Older connectors don't advertise the control.

No cross-project or fleet integration. No broad scans or automatic cleanup policies. Future categories require a
separate ownership rule, preview and verification against their own in-use state.

The preview also measures the connector account's Go build cache and module cache separately, without invoking Go or
reading any project files. It honours that process's cache overrides and Go env file; a login shell can differ. Work
is bounded, does not follow symlinks inside the cache, and labels incomplete readings as lower bounds. These two
observations are never part of an apply permit and are not deleted.

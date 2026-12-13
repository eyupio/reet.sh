# Review one Core update on one machine

Machines → Review skills on this machine → Core preview now lists updates only
where a recent complete scan matches a confirmed Reet install from the same
skill bundle. Open Review update to see the machine, shared folder and exact
current and pinned revisions. Keep local closes the review with no write.
Confirm update queues one change, not a standing authorisation.

The agent must explicitly support reviewed updates and have local writes on.
The controller checks the exact pin and eligibility again at claim and before
placement. The connector stages the verified revision, verifies the current
folder again, then moves the original aside on the same filesystem before
installing at the now-empty name. If displaced files differ, it puts them back
without replacing anything. If another process occupies the path, the original
stays in the backup. Reet never runs any of the skill files.

Backups stay under `~/.agents/skills/.reet-core-backups/<receipt-id>/previous`
on the destination. Nothing prunes them. If a connector stops during the move,
check the live folder and that path before retrying. The folder retains the
original contents and executable bits. To recover manually, copy it to a new
folder first and compare, rather than overwriting another edit. A saved Core
revision can also be downloaded from Skills history independently. A running
agent may need to reload its skills.

No automatic updates, removals of whole skills, permanent per-machine override,
or migration of unknown local copies into managed state. Existing sync and
older connectors' add-only flow are unchanged.

The disposable connector pilot ran on Linux with two separately enrolled
processes, different OS hostnames and separate homes on the same kernel.
The batch skipped a late-occupied path and did not touch the other enrolment.
The update acceptance test confirmed the exact new files and old backup, and
refused a local edit made after approval. The filesystem tests also exercise
a lock and an occupied path during placement. This is not a physical
two-host or Android-handset run; no live machines were enrolled or changed.

The controller keeps the last confirmed Core revision for each machine skill
through storage reclamation, even after Core is repinned. A later confirmed
install releases the previous receipt’s hold on that revision.

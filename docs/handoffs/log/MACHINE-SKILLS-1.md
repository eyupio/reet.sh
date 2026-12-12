# MACHINE-SKILLS-1: make backup and skill sync understandable across machines

## Product contract

Machines answers what was seen on this machine and what Reet will do there. Skills owns versions and membership in the shared set. Sync is the fleet's activity log. Backups owns recovery evidence. Desk stays terminal-first and Sessions stays agent-led. The default posture for the proposed workflow is inspect, protect, then opt in to changes. Existing enrolments and their current policy are not migrated by this work.

Use Impeccable for Operate-mode UX: critique the existing second-machine journey, use the incumbent shell and tokens, name the machine before the action, and verify the phone and desktop states in light and dark. No new design system, fleet policy grid, full-machine cloning, bulk deletion, or settings-navigation redesign.

## Build order and acceptance

1. **Know what Reet knows.** First PR: open a machine's skill review in place. Separate scan and reconciliation evidence from recovery. Show source, timestamps, queued skills, failure reasons, and what is not confirmed. A completed scan does not mean in sync, a reconciled skill does not mean backed up, and a stale or partial scan does not prove absence. No API writes, jobs, policy changes, or file uploads. Next PR: provide a read-only difference against the shared set using canonical identity plus comparable complete digests; never classify a same-name collision as equal without content evidence. Legacy, absent, duplicate and changed observations stay unknown or need review.
2. **Make the first recovery real.** Reuse the reviewed private import and immutable revisions for one machine skill first, then consider bounded multi-skill capture. Keep the machine, source, capture time, exclusions, manifest and recovery route in a receipt. Recovery must be possible on a different disposable machine without the original being online. Demonstrate exact approved files restored; refuse unknown data, unreviewed secrets, links and stale previews. Distinguish a verified copy, a local backup, and a recoverable off-machine copy. Saving a private copy does not add it to the shared set or enable writes.
3. **Review the first sync and name its policy.** New enrolments should be able to remain scan-only before choosing Backup only or Follow Core. Keep the existing policy for enrolled machines unless explicitly switched. One Core set first; local exceptions are explicit. Preview exact machine, path and revision with actions such as already matches, add, leave alone and needs a decision. Recheck the plan before apply; if the revision, source, enrolment, consent or target changed, stop and refresh it. Default to no removals; validate locked, offline, duplicate-home and old connector cases.
4. **Maintain consistency without hiding drift.** Apply routine updates only to unmodified managed copies on opted-in machines. Local edits and removals need a decision. Reuse revision history and activity receipts; distinguish files applied from agent reload or unknown. Introduce version pins only where real mixed-version use justifies them.

## First two-machine fixture

Studio follows the current library. Laptop has one local skill, one same-name skill with different contents, a scan-only scope and a blocked or missing sync report. Opening Laptop's review must not queue work or alter either machine. It must not present Studio's results even if their display names are similar. Confirm phone navigation and wrapping at 320 and 390 px, desktop at 1440 px, focus and keyboard, non-colour labels, and no horizontal overflow. A later disposable-host test must demonstrate preserving the divergent copy and restoring bytes without the original machine. Fixture coverage is not proof of live-agent behaviour.

## Continuation prompt

Work in eyupio/reet.sh. Read AGENTS.md, PRODUCT.md and .impeccable/, this handoff, docs/sync-skills-between-machines.md and docs/controller-sync.md. Check main and open PRs before coding. Continue the first unfinished acceptance case, not an entire new sync engine. Use Impeccable for the UX and UI; preserve existing enrolment policy and do not touch a real fleet. Reuse content observation, private import and revisions where they fit. Include before and after phone/desktop evidence, explicit no-write checks, what remains unverified and the next bounded step in the PR.

## First PR implementation notes

The machine card opens an inline review, not another global Sync screen. It keeps the fleet summary quiet and shows the detailed failure only where it is actionable. Both the card and review use the exact connector ID, not merely the hostname. For an eligible source, choosing a skill to copy opens the existing private import with that location selected; the review itself and opening that dialog send no writes. The import still requires its own preview and approval. The read-only report cannot verify backup or prove that a running agent loaded a skill.

Impeccable was used from the upstream skill with project context loaded directly: the launcher could not initialise its engine. The first pass used the existing card visual language, added inline disclosure rather than a new modal, checked keyboard and touch targets, and moved detailed failures out of the collapsed card after inspecting fixture screenshots. No live machines were accessed.
